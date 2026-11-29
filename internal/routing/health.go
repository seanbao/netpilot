package routing

import (
	"cmp"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	MaxFlowAttempts        = 4_096
	MaxFlowAttemptsPerPath = 64
	MaxOpaqueFlowIDBytes   = 128
)

var (
	ErrInvalidFlowAttempt = errors.New("adaptive routing: FlowAttempt is invalid")
	ErrHealthCapacity     = errors.New("adaptive routing: health capacity exceeded")
	ErrHealthContextFence = errors.New("adaptive routing: health context fence mismatch")
)

type FlowAttemptSource string

const (
	FlowAttemptSourcePassive       FlowAttemptSource = "passive"
	FlowAttemptSourceWarmProbe     FlowAttemptSource = "warm_probe"
	FlowAttemptSourceReactiveProbe FlowAttemptSource = "reactive_probe"
	FlowAttemptSourceHalfOpen      FlowAttemptSource = "half_open"
)

type FlowAttemptPhase string

const (
	FlowAttemptPhaseAdmitted   FlowAttemptPhase = "admitted"
	FlowAttemptPhaseConnecting FlowAttemptPhase = "connecting"
	FlowAttemptPhaseConnected  FlowAttemptPhase = "connected"
	FlowAttemptPhaseFirstByte  FlowAttemptPhase = "first_byte"
	FlowAttemptPhaseTerminal   FlowAttemptPhase = "terminal"
)

type FlowOutcome string

const (
	FlowOutcomeConnected         FlowOutcome = "connected"
	FlowOutcomePreConnectFailure FlowOutcome = "pre_connect_failure"
	FlowOutcomeTimeout           FlowOutcome = "timeout"
	FlowOutcomeCancelled         FlowOutcome = "cancelled"
)

type FlowAttempt struct {
	BytesReceived       uint64            `json:"bytes_received"`
	BytesSent           uint64            `json:"bytes_sent"`
	ConnectLatencyMS    uint32            `json:"connect_latency_ms"`
	ContextID           string            `json:"context_id"`
	MatchKey            RouteMatchKey     `json:"match_key"`
	OpaqueFlowID        string            `json:"opaque_flow_id"`
	Outcome             FlowOutcome       `json:"outcome"`
	Path                BoundPathRef      `json:"path_ref"`
	Phase               FlowAttemptPhase  `json:"phase"`
	RoutePlanGeneration uint64            `json:"route_plan_generation"`
	Source              FlowAttemptSource `json:"source"`
	// SourceSequence orders receipts with the same reported time when the
	// producer supplies an ordered history. Zero means no sequence is known.
	SourceSequence uint64 `json:"-"`
	TerminalUnixMS int64  `json:"terminal_unix_ms"`
	ThroughputBPS  uint64 `json:"throughput_bps"`
}

type ReducePathHealthInput struct {
	Attempts         []FlowAttempt
	CircuitOpenForMS int64
	ContextID        string
	FailureThreshold uint16
	MinimumHealthBPS uint16
	NowUnixMS        int64
	Paths            []BoundPathRef
	Previous         *PathHealthSnapshot
}

func ReducePathHealth(input ReducePathHealthInput) (PathHealthSnapshot, error) {
	if !validOpaqueContextID(input.ContextID) || input.NowUnixMS <= 0 ||
		input.FailureThreshold == 0 || input.FailureThreshold > MaxPolicyFailureThreshold ||
		input.MinimumHealthBPS > PolicyWeightScale || input.CircuitOpenForMS <= 0 ||
		input.CircuitOpenForMS > 24*60*60*1_000 {
		return PathHealthSnapshot{}, fmt.Errorf("%w: reducer bounds are invalid", ErrInvalidFlowAttempt)
	}
	if len(input.Paths) == 0 || len(input.Paths) > MaxPolicyPaths || len(input.Attempts) > MaxFlowAttempts {
		return PathHealthSnapshot{}, ErrHealthCapacity
	}
	paths := append([]BoundPathRef(nil), input.Paths...)
	sort.Slice(paths, func(i, j int) bool { return compareBoundPath(paths[i], paths[j]) < 0 })
	pathIndex := make(map[pathIdentity]BoundPathRef, len(paths))
	for index, path := range paths {
		if index > 0 && compareBoundPath(paths[index-1], path) == 0 {
			return PathHealthSnapshot{}, fmt.Errorf("%w: duplicate path", ErrInvalidFlowAttempt)
		}
		pathIndex[pathIdentityOf(path)] = path
	}
	previousByPath := make(map[pathIdentity]PathHealth)
	if input.Previous != nil {
		if input.Previous.ContextID != input.ContextID {
			return PathHealthSnapshot{}, ErrHealthContextFence
		}
		for _, health := range input.Previous.Paths {
			if _, exists := pathIndex[pathIdentityOf(health.Path)]; exists {
				previousByPath[pathIdentityOf(health.Path)] = health
			}
		}
	}
	grouped := make(map[pathIdentity][]FlowAttempt, len(paths))
	seenAttempts := make(map[string]struct{}, len(input.Attempts))
	for _, attempt := range input.Attempts {
		if err := validateFlowAttempt(input, pathIndex, attempt); err != nil {
			return PathHealthSnapshot{}, err
		}
		if _, duplicate := seenAttempts[attempt.OpaqueFlowID]; duplicate {
			return PathHealthSnapshot{}, fmt.Errorf("%w: duplicate opaque flow ID", ErrInvalidFlowAttempt)
		}
		seenAttempts[attempt.OpaqueFlowID] = struct{}{}
		if attempt.Outcome == FlowOutcomeCancelled {
			continue
		}
		identity := pathIdentityOf(attempt.Path)
		grouped[identity] = append(grouped[identity], attempt)
	}
	result := PathHealthSnapshot{
		ContextID:        input.ContextID,
		ObservedAtUnixMS: input.NowUnixMS,
		Paths:            make([]PathHealth, 0, len(paths)),
	}
	for _, path := range paths {
		identity := pathIdentityOf(path)
		attempts := grouped[identity]
		sort.Slice(attempts, func(i, j int) bool {
			a, b := attempts[i], attempts[j]
			// At an indistinguishable instant a successful connection breaks
			// the streak. Order simultaneous measurements by their values so
			// truncation, jitter and EWMA are independent of opaque IDs too.
			if order := cmp.Or(cmp.Compare(a.TerminalUnixMS, b.TerminalUnixMS), cmp.Compare(a.SourceSequence, b.SourceSequence)); order != 0 {
				return order < 0
			}
			if (a.Outcome == FlowOutcomeConnected) != (b.Outcome == FlowOutcomeConnected) {
				return b.Outcome == FlowOutcomeConnected
			}
			return cmp.Or(cmp.Compare(a.ConnectLatencyMS, b.ConnectLatencyMS), cmp.Compare(a.ThroughputBPS, b.ThroughputBPS)) < 0
		})
		if len(attempts) > MaxFlowAttemptsPerPath {
			attempts = attempts[len(attempts)-MaxFlowAttemptsPerPath:]
		}
		if len(attempts) == 0 {
			health, exists := previousByPath[identity]
			if !exists {
				health = PathHealth{Path: path, ContextID: input.ContextID, State: PathHealthUnknown}
			} else if health.CircuitOpenUntilUnixMS > 0 && health.CircuitOpenUntilUnixMS <= input.NowUnixMS {
				health = warmingPathHealth(path, input.ContextID, health.LastObservedUnixMS)
			}
			result.Paths = append(result.Paths, health)
			continue
		}
		result.Paths = append(result.Paths, reduceOnePathHealth(input, path, attempts, previousByPath[identity]))
	}
	return result, nil
}

func ValidatePathHealthSnapshot(
	graph PathGraph,
	contextID string,
	nowUnixMS int64,
	snapshot PathHealthSnapshot,
) error {
	if err := validatePathGraph(graph); err != nil {
		return err
	}
	if snapshot.ContextID != contextID || !validOpaqueContextID(contextID) ||
		snapshot.ObservedAtUnixMS < 0 || snapshot.ObservedAtUnixMS > nowUnixMS ||
		snapshot.ValidUntilUnixMS < 0 || snapshot.ValidUntilUnixMS > 0 && snapshot.ValidUntilUnixMS <= nowUnixMS ||
		len(snapshot.Paths) > MaxPolicyPaths || snapshot.Paths == nil {
		return ErrHealthContextFence
	}
	graphPaths := make(map[pathIdentity]struct{})
	for _, root := range graph.Roots {
		graphPaths[pathIdentityOf(root.Path)] = struct{}{}
		for _, member := range root.Members {
			graphPaths[pathIdentityOf(member)] = struct{}{}
		}
	}
	previous := BoundPathRef{}
	for index, health := range snapshot.Paths {
		if health.ContextID != contextID || health.LastObservedUnixMS < 0 ||
			health.LastObservedUnixMS > nowUnixMS || health.CircuitOpenUntilUnixMS < 0 ||
			health.AvailabilityConfidenceBPS > PolicyWeightScale ||
			health.LossRateBPS > PolicyWeightScale || health.MeteredCostBPS > PolicyWeightScale ||
			health.ThroughputEWMABPS > MaxHealthThroughputBPS ||
			health.ConnectLatencyP95MS > 0 && health.ConnectLatencyP50MS > health.ConnectLatencyP95MS {
			return ErrInvalidFlowAttempt
		}
		if err := validateBoundPath(graph, health.Path); err != nil {
			return err
		}
		if _, exists := graphPaths[pathIdentityOf(health.Path)]; !exists {
			return ErrGraphFence
		}
		if index > 0 && compareBoundPath(previous, health.Path) >= 0 {
			return ErrInvalidFlowAttempt
		}
		previous = health.Path
	}
	return nil
}

func reduceOnePathHealth(
	input ReducePathHealthInput,
	path BoundPathRef,
	attempts []FlowAttempt,
	previous PathHealth,
) PathHealth {
	// Rebuilding retained history must preserve the original circuit timeline.
	lastEvent := attempts[len(attempts)-1].TerminalUnixMS
	attempts, reset := currentHealthEpisode(input, attempts)
	if len(attempts) == 0 {
		return warmingPathHealth(path, input.ContextID, lastEvent)
	}
	if reset {
		previous = PathHealth{}
	}
	successes := 0
	failures := 0
	consecutiveFailures := 0
	latencies := make([]uint32, 0, len(attempts))
	temporalLatencies := make([]uint32, 0, len(attempts))
	throughput := previous.ThroughputEWMABPS
	lastObserved := int64(0)
	for _, attempt := range attempts {
		lastObserved = max(lastObserved, attempt.TerminalUnixMS)
		switch attempt.Outcome {
		case FlowOutcomeConnected:
			successes++
			consecutiveFailures = 0
			if attempt.ConnectLatencyMS > 0 {
				latencies = append(latencies, attempt.ConnectLatencyMS)
				temporalLatencies = append(temporalLatencies, attempt.ConnectLatencyMS)
			}
			if attempt.ThroughputBPS > 0 {
				if throughput == 0 {
					throughput = attempt.ThroughputBPS
				} else {
					throughput = (throughput*3 + attempt.ThroughputBPS) / 4
				}
			}
		case FlowOutcomePreConnectFailure, FlowOutcomeTimeout:
			failures++
			consecutiveFailures++
		}
	}
	evidence := successes + failures
	availability := ratioToBPS(successes, evidence)
	loss := ratioToBPS(failures, evidence)
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	p50 := quantileUint32(latencies, 50)
	p95 := quantileUint32(latencies, 95)
	jitter := averageJitter(temporalLatencies)
	state := PathHealthDegraded
	circuitOpenUntil := int64(0)
	if consecutiveFailures >= int(input.FailureThreshold) {
		state = PathHealthUnhealthy
		circuitOpenUntil = saturatedAddInt64(lastObserved, input.CircuitOpenForMS)
	} else if evidence < 3 {
		state = PathHealthWarming
	} else if availability >= input.MinimumHealthBPS {
		state = PathHealthHealthy
	}
	return PathHealth{
		AvailabilityConfidenceBPS: availability,
		CircuitOpenUntilUnixMS:    circuitOpenUntil,
		ConnectLatencyP50MS:       p50,
		ConnectLatencyP95MS:       p95,
		ConsecutiveFailures:       uint16(consecutiveFailures),
		ContextID:                 input.ContextID,
		EvidenceCount:             uint32(evidence),
		JitterMS:                  jitter,
		LastObservedUnixMS:        lastObserved,
		LossRateBPS:               loss,
		MeteredCostBPS:            previous.MeteredCostBPS,
		Path:                      path,
		State:                     state,
		ThroughputEWMABPS:         min(throughput, uint64(MaxHealthThroughputBPS)),
	}
}

// currentHealthEpisode excludes observations belonging to an elapsed circuit.
// Event-time deadlines prevent a query from postponing recovery indefinitely.
func currentHealthEpisode(input ReducePathHealthInput, attempts []FlowAttempt) ([]FlowAttempt, bool) {
	start, failures := 0, 0
	deadline := int64(0)
	for index, attempt := range attempts {
		if deadline > 0 && attempt.TerminalUnixMS >= deadline {
			start, failures, deadline = index, 0, 0
		}
		switch attempt.Outcome {
		case FlowOutcomeConnected:
			failures, deadline = 0, 0
		case FlowOutcomePreConnectFailure, FlowOutcomeTimeout:
			failures++
			if failures >= int(input.FailureThreshold) {
				deadline = saturatedAddInt64(attempt.TerminalUnixMS, input.CircuitOpenForMS)
			}
		}
	}
	if deadline > 0 && deadline <= input.NowUnixMS {
		return nil, true
	}
	return attempts[start:], start > 0
}

func warmingPathHealth(path BoundPathRef, contextID string, lastObserved int64) PathHealth {
	return PathHealth{Path: path, ContextID: contextID, State: PathHealthWarming, LastObservedUnixMS: lastObserved}
}

func validateFlowAttempt(
	input ReducePathHealthInput,
	paths map[pathIdentity]BoundPathRef,
	attempt FlowAttempt,
) error {
	if attempt.OpaqueFlowID == "" || attempt.OpaqueFlowID != strings.TrimSpace(attempt.OpaqueFlowID) ||
		len(attempt.OpaqueFlowID) > MaxOpaqueFlowIDBytes || !utf8.ValidString(attempt.OpaqueFlowID) ||
		attempt.RoutePlanGeneration == 0 || attempt.ContextID != input.ContextID ||
		attempt.Phase != FlowAttemptPhaseTerminal || attempt.TerminalUnixMS <= 0 ||
		attempt.TerminalUnixMS > input.NowUnixMS || !validRouteMatchKey(attempt.MatchKey) ||
		attempt.ThroughputBPS > MaxHealthThroughputBPS {
		return ErrInvalidFlowAttempt
	}
	if _, exists := paths[pathIdentityOf(attempt.Path)]; !exists {
		return ErrGraphFence
	}
	switch attempt.Source {
	case FlowAttemptSourcePassive, FlowAttemptSourceWarmProbe,
		FlowAttemptSourceReactiveProbe, FlowAttemptSourceHalfOpen:
	default:
		return ErrInvalidFlowAttempt
	}
	switch attempt.Outcome {
	case FlowOutcomeConnected:
	case FlowOutcomePreConnectFailure, FlowOutcomeTimeout:
		if attempt.BytesSent != 0 || attempt.BytesReceived != 0 {
			return ErrInvalidFlowAttempt
		}
	case FlowOutcomeCancelled:
		if attempt.BytesSent != 0 || attempt.BytesReceived != 0 || attempt.ConnectLatencyMS != 0 {
			return ErrInvalidFlowAttempt
		}
	default:
		return ErrInvalidFlowAttempt
	}
	return nil
}

func validOpaqueContextID(value string) bool {
	if value == "" || value != strings.TrimSpace(value) || len(value) > 256 || !utf8.ValidString(value) {
		return false
	}
	for _, character := range value {
		if character < 0x21 || character > 0x7e {
			return false
		}
	}
	return true
}

func ratioToBPS(numerator int, denominator int) uint16 {
	if numerator <= 0 || denominator <= 0 {
		return 0
	}
	if numerator >= denominator {
		return PolicyWeightScale
	}
	return uint16(numerator * PolicyWeightScale / denominator)
}

func quantileUint32(sortedValues []uint32, percentile int) uint32 {
	if len(sortedValues) == 0 {
		return 0
	}
	index := (len(sortedValues)*percentile+99)/100 - 1
	return sortedValues[index]
}

func averageJitter(values []uint32) uint32 {
	if len(values) < 2 {
		return 0
	}
	var total uint64
	for index := 1; index < len(values); index++ {
		left, right := values[index-1], values[index]
		if left > right {
			total += uint64(left - right)
		} else {
			total += uint64(right - left)
		}
	}
	return uint32(total / uint64(len(values)-1))
}

func saturatedAddInt64(left int64, right int64) int64 {
	if right > 0 && left > int64(^uint64(0)>>1)-right {
		return int64(^uint64(0) >> 1)
	}
	return left + right
}
