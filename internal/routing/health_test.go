package routing

import (
	"errors"
	"reflect"
	"strconv"
	"testing"
)

func TestReducePathHealthUnifiesPassiveAndActiveEvidence(t *testing.T) {
	graph, spec := rankFixture(t, "balanced", 201)
	paths := spec.AllowedPaths[:2]
	input := ReducePathHealthInput{
		ContextID:        "context:health-a",
		Paths:            paths,
		NowUnixMS:        20_000,
		FailureThreshold: 2,
		MinimumHealthBPS: 6_000,
		CircuitOpenForMS: 30_000,
		Attempts: []FlowAttempt{
			flowAttempt(paths[0], "context:health-a", FlowAttemptSourcePassive, FlowOutcomeConnected, 30, 1_000),
			flowAttempt(paths[0], "context:health-a", FlowAttemptSourceWarmProbe, FlowOutcomeConnected, 50, 2_000),
			flowAttempt(paths[0], "context:health-a", FlowAttemptSourceReactiveProbe, FlowOutcomePreConnectFailure, 0, 3_000),
			flowAttempt(paths[1], "context:health-a", FlowAttemptSourcePassive, FlowOutcomeConnected, 100, 4_000),
		},
	}
	snapshot, err := ReducePathHealth(input)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.ContextID != input.ContextID || snapshot.ObservedAtUnixMS != input.NowUnixMS || len(snapshot.Paths) != 2 {
		t.Fatalf("health snapshot = %#v", snapshot)
	}
	first := findPathHealth(t, snapshot, paths[0])
	if first.State != PathHealthHealthy || first.AvailabilityConfidenceBPS != 6_666 ||
		first.ConnectLatencyP50MS != 30 || first.ConnectLatencyP95MS != 50 ||
		first.EvidenceCount != 3 || first.ConsecutiveFailures != 1 {
		t.Fatalf("combined passive/active health = %#v", first)
	}
	second := findPathHealth(t, snapshot, paths[1])
	if second.State != PathHealthWarming || second.EvidenceCount != 1 {
		t.Fatalf("warming health = %#v", second)
	}
	if err := ValidatePathHealthSnapshot(graph, input.ContextID, input.NowUnixMS, snapshot); err != nil {
		t.Fatal(err)
	}
}

func TestReducePathHealthOpensCircuitAndHalfOpensAfterBoundedDeadline(t *testing.T) {
	_, spec := rankFixture(t, "balanced", 202)
	path := spec.AllowedPaths[0]
	failed, err := ReducePathHealth(ReducePathHealthInput{
		ContextID: "context:circuit", Paths: []BoundPathRef{path}, NowUnixMS: 10_000,
		FailureThreshold: 2, MinimumHealthBPS: 6_000, CircuitOpenForMS: 30_000,
		Attempts: []FlowAttempt{
			flowAttempt(path, "context:circuit", FlowAttemptSourcePassive, FlowOutcomePreConnectFailure, 0, 8_000),
			flowAttempt(path, "context:circuit", FlowAttemptSourceReactiveProbe, FlowOutcomeTimeout, 0, 9_000),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	health := failed.Paths[0]
	if health.State != PathHealthUnhealthy || health.ConsecutiveFailures != 2 ||
		health.CircuitOpenUntilUnixMS != 39_000 {
		t.Fatalf("open circuit health = %#v", health)
	}

	retained, err := ReducePathHealth(ReducePathHealthInput{
		ContextID: "context:circuit", Paths: []BoundPathRef{path}, NowUnixMS: 20_000,
		FailureThreshold: 2, MinimumHealthBPS: 6_000, CircuitOpenForMS: 30_000,
		Previous: &failed,
	})
	if err != nil || retained.Paths[0].State != PathHealthUnhealthy ||
		retained.Paths[0].CircuitOpenUntilUnixMS != 39_000 {
		t.Fatalf("retained circuit = %#v err=%v", retained, err)
	}

	halfOpen, err := ReducePathHealth(ReducePathHealthInput{
		ContextID: "context:circuit", Paths: []BoundPathRef{path}, NowUnixMS: 39_000,
		FailureThreshold: 2, MinimumHealthBPS: 6_000, CircuitOpenForMS: 30_000,
		Previous: &retained,
	})
	if err != nil || halfOpen.Paths[0].State != PathHealthWarming ||
		halfOpen.Paths[0].CircuitOpenUntilUnixMS != 0 || halfOpen.Paths[0].EvidenceCount != 0 {
		t.Fatalf("half-open health = %#v err=%v", halfOpen, err)
	}
}

func TestReducePathHealthNeverReusesAnotherNetworkContext(t *testing.T) {
	_, spec := rankFixture(t, "balanced", 203)
	path := spec.AllowedPaths[0]
	previous, err := ReducePathHealth(ReducePathHealthInput{
		ContextID: "context:old", Paths: []BoundPathRef{path}, NowUnixMS: 10_000,
		FailureThreshold: 2, MinimumHealthBPS: 6_000, CircuitOpenForMS: 30_000,
		Attempts: []FlowAttempt{
			flowAttempt(path, "context:old", FlowAttemptSourcePassive, FlowOutcomeConnected, 10, 9_000),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = ReducePathHealth(ReducePathHealthInput{
		ContextID: "context:new", Paths: []BoundPathRef{path}, NowUnixMS: 11_000,
		FailureThreshold: 2, MinimumHealthBPS: 6_000, CircuitOpenForMS: 30_000,
		Previous: &previous,
	})
	if !errors.Is(err, ErrHealthContextFence) {
		t.Fatalf("context reuse error = %v, want ErrHealthContextFence", err)
	}

	newContext, err := ReducePathHealth(ReducePathHealthInput{
		ContextID: "context:new", Paths: []BoundPathRef{path}, NowUnixMS: 11_000,
		FailureThreshold: 2, MinimumHealthBPS: 6_000, CircuitOpenForMS: 30_000,
	})
	if err != nil || newContext.Paths[0].State != PathHealthUnknown || newContext.Paths[0].EvidenceCount != 0 {
		t.Fatalf("fresh context health = %#v err=%v", newContext, err)
	}
}

func TestReducePathHealthIsBoundedCanonicalAndDeterministic(t *testing.T) {
	_, spec := rankFixture(t, "balanced", 204)
	path := spec.AllowedPaths[0]
	attempts := make([]FlowAttempt, MaxFlowAttemptsPerPath+20)
	for index := range attempts {
		attempts[index] = flowAttempt(
			path,
			"context:bounded",
			FlowAttemptSourcePassive,
			FlowOutcomeConnected,
			uint32(index+1),
			int64(index+1),
		)
		attempts[index].OpaqueFlowID = "flow-" + fixedWidthIndex(index)
	}
	input := ReducePathHealthInput{
		ContextID: "context:bounded", Paths: []BoundPathRef{path}, NowUnixMS: 100_000,
		FailureThreshold: 2, MinimumHealthBPS: 6_000, CircuitOpenForMS: 30_000,
		Attempts: attempts,
	}
	first, err := ReducePathHealth(input)
	if err != nil {
		t.Fatal(err)
	}
	reversed := append([]FlowAttempt(nil), attempts...)
	for left, right := 0, len(reversed)-1; left < right; left, right = left+1, right-1 {
		reversed[left], reversed[right] = reversed[right], reversed[left]
	}
	input.Attempts = reversed
	second, err := ReducePathHealth(input)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) || first.Paths[0].EvidenceCount != MaxFlowAttemptsPerPath {
		t.Fatalf("bounded deterministic health differs: %#v %#v", first, second)
	}
}

func TestReducePathHealthRejectsInvalidAttemptsAndCapacity(t *testing.T) {
	_, spec := rankFixture(t, "balanced", 205)
	path := spec.AllowedPaths[0]
	base := ReducePathHealthInput{
		ContextID: "context:invalid", Paths: []BoundPathRef{path}, NowUnixMS: 10_000,
		FailureThreshold: 2, MinimumHealthBPS: 6_000, CircuitOpenForMS: 30_000,
	}
	invalid := flowAttempt(path, base.ContextID, FlowAttemptSourcePassive, FlowOutcomeConnected, 10, 9_000)
	invalid.BytesSent = 1
	invalid.Phase = FlowAttemptPhaseConnecting
	base.Attempts = []FlowAttempt{invalid}
	if _, err := ReducePathHealth(base); !errors.Is(err, ErrInvalidFlowAttempt) {
		t.Fatalf("invalid attempt error = %v", err)
	}

	base.Attempts = make([]FlowAttempt, MaxFlowAttempts+1)
	if _, err := ReducePathHealth(base); !errors.Is(err, ErrHealthCapacity) {
		t.Fatalf("capacity error = %v", err)
	}
}

func TestReducePathHealthSameTimestampUsesSequenceAndIgnoresOpaqueIDs(t *testing.T) {
	_, spec := rankFixture(t, "balanced", 205)
	path := spec.AllowedPaths[0]
	input := ReducePathHealthInput{Paths: []BoundPathRef{path}, ContextID: "context:tie", NowUnixMS: 1000,
		FailureThreshold: 2, MinimumHealthBPS: 6000, CircuitOpenForMS: 30000}
	for _, tc := range []struct {
		name     string
		sequence [3]uint64
		failures uint16
	}{
		{"unordered_batch", [3]uint64{}, 0},
		{"success_last", [3]uint64{3, 1, 2}, 0},
		{"failures_last", [3]uint64{1, 2, 3}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			attempts := []FlowAttempt{
				flowAttempt(path, input.ContextID, FlowAttemptSourcePassive, FlowOutcomeConnected, 10, 1000),
				flowAttempt(path, input.ContextID, FlowAttemptSourcePassive, FlowOutcomeTimeout, 0, 1000),
				flowAttempt(path, input.ContextID, FlowAttemptSourcePassive, FlowOutcomePreConnectFailure, 0, 1000),
			}
			var first *PathHealth
			for _, labels := range [][3]string{{"opaque-a", "opaque-b", "opaque-c"}, {"opaque-c", "opaque-b", "opaque-a"}} {
				for i := range attempts {
					attempts[i].OpaqueFlowID, attempts[i].SourceSequence = labels[i], tc.sequence[i]
				}
				for _, order := range [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 2, 0}, {1, 0, 2}, {2, 0, 1}, {2, 1, 0}} {
					input.Attempts = []FlowAttempt{attempts[order[0]], attempts[order[1]], attempts[order[2]]}
					got, err := ReducePathHealth(input)
					if err != nil {
						t.Fatal(err)
					}
					h := got.Paths[0]
					if h.ConsecutiveFailures != tc.failures || (h.CircuitOpenUntilUnixMS > 0) != (tc.failures == 2) || first != nil && h != *first {
						t.Fatalf("order %v labels %v: %+v", order, labels, h)
					}
					first = &h
				}
			}
		})
	}
}

func flowAttempt(
	path BoundPathRef,
	contextID string,
	source FlowAttemptSource,
	outcome FlowOutcome,
	latencyMS uint32,
	terminalUnixMS int64,
) FlowAttempt {
	return FlowAttempt{
		OpaqueFlowID:        "flow-" + string(source) + "-" + strconv.FormatInt(terminalUnixMS, 10),
		RoutePlanGeneration: 1,
		ContextID:           contextID,
		MatchKey:            RouteMatchKey{Kind: "DOMAIN", Value: "example.com"},
		Path:                path,
		Source:              source,
		Phase:               FlowAttemptPhaseTerminal,
		Outcome:             outcome,
		ConnectLatencyMS:    latencyMS,
		TerminalUnixMS:      terminalUnixMS,
	}
}

func findPathHealth(t testing.TB, snapshot PathHealthSnapshot, path BoundPathRef) PathHealth {
	t.Helper()
	for _, health := range snapshot.Paths {
		if health.Path == path {
			return health
		}
	}
	t.Fatalf("health for %#v is missing", path)
	return PathHealth{}
}
