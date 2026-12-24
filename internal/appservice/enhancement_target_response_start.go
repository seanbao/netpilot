package appservice

import (
	"context"
	"slices"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Optional original I/O receipt. Client-observed response-start waiting includes
// read/consumer scheduling and server work; it is not target TCP RTT, proxy ACK,
// TLS/HTTP/application success or permission. Only the trusted native facade
// supplies it, with the original actor/attempt/flow and chain custody.
type RuntimeEnhancementResponseStartTiming struct {
	lateInteraction                                                   bool // All short gates passed except the prompt first-byte-to-close interval.
	mappedAddress                                                     string
	mappedName                                                        bool
	burst                                                             deliveryBurst
	tail                                                              deliveryTail
	interactionEnd, delayedClose                                      int64
	explored                                                          bool
	AttemptID, CandidateIdentity                                      string
	StartedAtUnixMS, FinishedAtUnixMS                                 int64
	Elapsed, ShortExchangeElapsed, InitialDataElapsed, PayloadElapsed time.Duration
	shortObserved, postHelloClosed                                    int64
	postHelloCancel                                                   <-chan struct{}
	postHelloBlocked                                                  time.Duration
	chain                                                             runtimeScopedNativeChainCapture
}

type RuntimeEnhancementResponseStartTimingWitness interface {
	ResponseStartTiming() (RuntimeEnhancementResponseStartTiming, bool)
}

type RuntimeEnhancementResponseStartPrior struct {
	IdentityKind, CandidateIdentity, MeasurementKind, State   string
	SampleCount, WaitingP50MS                                 uint32
	FirstObservedUnixMS, LastObservedUnixMS, ValidUntilUnixMS int64
	SourceCurrent, PermissionCurrent, EligibleForRank         *bool
	pageSamples                                               []runtimeScopedNativeChainCapture
}

const maxResponseStartsPerCandidate = 16

type runtimeScopedResponseStart struct {
	mappedAddress string
	mappedName    bool
	burst         deliveryBurst
	tail          deliveryTail
	// Clean terminal of the same small, two-way stream. This bounds
	// delivery from above even for opaque non-TLS protocols. Never use
	// a first byte, close timeout or idle period as an exchange measurement.
	interactionEnd int64
	// Later clean EOF proves the original was no longer in flight.
	// It can corroborate its slow first byte, never a delivery time.
	delayedClose                                             int64
	interactionOriginal, interactionFamily, interactionAlias string
	interactionDNSUntil                                      int64
	explored                                                 bool
	AttemptID, CandidateIdentity                             string
	StartedAtUnixMS, ObservedAtUnixMS, ValidUntilUnixMS      int64
	ElapsedMS, ShortExchangeMS, InitialDataMS, PayloadMS     uint32
	shortObserved, postHelloClosed                           int64
	// Set only for a local FIN without a terminal. Detached cancellation
	// state cannot retain the socket, create success or renew the offer.
	postHelloCancel  <-chan struct{}
	postHelloBlocked time.Duration
	chain            runtimeScopedNativeChainCapture
}

// originalEnd bounds overlap for a comparison against a slow original.
// A delayed FIN cannot raise the measured gain. Use only ElapsedMS for
// that lower bound. Keep interactionEnd strict for winners and history.
func (s *runtimeScopedResponseStart) originalEnd() int64 {
	if s.interactionEnd > 0 {
		return s.interactionEnd
	}
	if !s.explored && s.CandidateIdentity == s.interactionOriginal && s.delayedClose >= s.ObservedAtUnixMS &&
		s.delayedClose-s.ObservedAtUnixMS <= 3000 && s.ElapsedMS >= 2*promptExchangeMS {
		return s.delayedClose
	}
	return 0
}

// In a bidirectional record RequestID identifies the original socket.
// Each progress/close window has a distinct AttemptID. Only a delivery
// from the exact socket and dial start can corroborate its first reply.
// Callers select the authorized target/path and the applicable time span.
func (s *runtimeScopedResponseStart) deliveredBy(event *routing.TargetObservation, now int64) bool {
	return s.AttemptID != "" && event.RequestID == s.AttemptID && event.StartedAtUnixMS == s.StartedAtUnixMS &&
		event.Outcome == routing.TargetEvidenceSuccess && event.ValidUntilUnixMS > now &&
		event.ObservedAtUnixMS >= s.ObservedAtUnixMS && event.ObservedAtUnixMS <= now
}

func scopedResponseStartTiming(w RuntimeEnhancementTargetOutcomeWitness, facts RuntimeEnhancementTargetOutcome) (value RuntimeEnhancementResponseStartTiming, ok bool) {
	return scopedResponseWithTransport(w, facts, transportReceipt(w, facts))
}

func scopedResponseWithTransport(w RuntimeEnhancementTargetOutcomeWitness, facts RuntimeEnhancementTargetOutcome, receipt RuntimeTransportObservation) (value RuntimeEnhancementResponseStartTiming, ok bool) {
	defer func() {
		if recover() != nil {
			value, ok = RuntimeEnhancementResponseStartTiming{}, false
		}
	}()
	provider, exists := w.(RuntimeEnhancementResponseStartTimingWitness)
	if !exists || facts.TLSReplyExcluded || facts.Flow == nil || facts.Kind != "transport_progress" && facts.Kind != "transport_closed" || facts.Query.Target.Identity.Protocol != routing.TargetTCP {
		return value, false
	}
	value, ok = provider.ResponseStartTiming()
	if !ok || value.AttemptID != facts.AttemptID || value.CandidateIdentity != facts.CandidateIdentity || value.Elapsed <= 0 || value.Elapsed > 120*time.Second ||
		value.StartedAtUnixMS <= 0 || value.FinishedAtUnixMS < value.StartedAtUnixMS || value.FinishedAtUnixMS > facts.ObservedAtUnixMS {
		return RuntimeEnhancementResponseStartTiming{}, false
	}
	flow := facts.Flow.private
	up, down := facts.UploadBytes > 0, facts.DownloadBytes > 0
	for _, window := range facts.Windows {
		up, down = up || window.UploadEndBytes > 0, down || window.DownloadEndBytes > 0
	}
	if flow == nil || flow.lease != w.Lease() || flow.facts.AttemptID != value.AttemptID || flow.facts.CandidateIdentity != value.CandidateIdentity ||
		value.StartedAtUnixMS < flow.lease.private.binding.IssuedAtUnixMS || value.FinishedAtUnixMS > facts.ObservedAtUnixMS || value.StartedAtUnixMS > flow.facts.ObservedAtUnixMS ||
		flow.facts.Query.Target.Identity != facts.Query.Target.Identity || !sameScopedNativeChainCustodyOrNil(flow.facts.NativeChain, facts.NativeChain) || !up || !down {
		return RuntimeEnhancementResponseStartTiming{}, false
	}
	// A first-byte receipt cannot vouch for a later byte crossing. Require
	// the same original timing and counters in the current progress/close.
	if value.InitialDataElapsed < value.Elapsed || value.InitialDataElapsed > 30*time.Second ||
		value.InitialDataElapsed-value.Elapsed > 3*time.Second || value.InitialDataElapsed.Milliseconds() > facts.ObservedAtUnixMS-value.StartedAtUnixMS+1 ||
		facts.DownloadBytes < 64<<10 || facts.CloseFailed {
		value.InitialDataElapsed = 0
	}
	// Fixed-size response timing is neither a speed estimate nor a
	// completed-download claim. Count only a clean, bounded reply with
	// both crossings, on the same original attempt and clock. An existing
	// sustained transfer retains its own measurement and trial policy.
	if value.InitialDataElapsed < time.Millisecond || value.PayloadElapsed <= value.InitialDataElapsed ||
		value.PayloadElapsed > 30*time.Second || value.PayloadElapsed-value.Elapsed > 3*time.Second ||
		value.PayloadElapsed.Milliseconds() > facts.ObservedAtUnixMS-value.StartedAtUnixMS+1 ||
		facts.Kind != "transport_closed" || facts.DownloadBytes < 512<<10 || !responseMeasurementAllowed(facts) {
		value.PayloadElapsed = 0
	}
	if value.ShortExchangeElapsed < value.Elapsed || value.ShortExchangeElapsed > 30*time.Second || value.ShortExchangeElapsed.Milliseconds() > facts.ObservedAtUnixMS-value.StartedAtUnixMS+1 || facts.CloseFailed ||
		!qualifiesShortResponse(value.StartedAtUnixMS, value.FinishedAtUnixMS, facts) {
		value.ShortExchangeElapsed = 0
	} else {
		value.shortObserved = facts.ObservedAtUnixMS
	}
	value.burst = receiptBurst(w, facts, value)
	value.postHelloClosed, value.postHelloCancel, value.postHelloBlocked = 0, nil, 0
	if !facts.CloseFailed && value.ShortExchangeElapsed == 0 && facts.ObservedAtUnixMS-value.FinishedAtUnixMS >= postHelloWatchMin.Milliseconds() &&
		facts.UploadBytes <= 4096 && facts.DownloadBytes <= 16<<10 {
		if d, retract := postHelloInterval(w, facts, flow); d >= postHelloWatchMin && d <= postHelloWaitMax && (d >= postHelloWaitMin || retract != nil) &&
			d.Milliseconds() <= facts.ObservedAtUnixMS-value.FinishedAtUnixMS+1 {
			value.postHelloClosed, value.postHelloCancel, value.postHelloBlocked = facts.ObservedAtUnixMS, retract, d
		}
	}
	s := facts.Selection
	value.mappedAddress, value.mappedName = "", false
	value.interactionEnd, value.delayedClose, value.lateInteraction = 0, 0, false
	if s != nil && (s.ActualAttemptLane == "rank_selected" || s.ActualAttemptLane == "tls_hello_race" || s.ActualAttemptLane == "tcp_connect_race") &&
		facts.Trial == nil && s.TrialIdentitySHA256 == "" && s.ComparisonIdentitySHA256 == "" &&
		facts.UploadBytes < 64<<10 && facts.DownloadBytes < 64<<10 &&
		receipt.interactionAllowed(facts) && qualifiesShortResponse(value.StartedAtUnixMS, value.FinishedAtUnixMS, facts) {
		value.lateInteraction = facts.ObservedAtUnixMS-value.FinishedAtUnixMS > promptExchangeMS
		if !value.lateInteraction {
			value.interactionEnd = facts.ObservedAtUnixMS
			if s.ActualAttemptLane == "rank_selected" && facts.DestinationIsFakeIP && facts.OriginAddress == "" &&
				s.SelectedCandidateIdentity == value.CandidateIdentity && currentMappedName(facts.Query) {
				// Preserve only the type of evidence. A synthetic address is
				// never the origin or a source for a later connection.
				value.mappedName = true
			} else if s.ActualAttemptLane == "rank_selected" && !facts.DestinationIsFakeIP &&
				facts.RequestedAddress == facts.Query.SpeedDestination.OriginAddress {
				value.mappedAddress = mappedInteractionAddress(facts.Query, facts.ObservedAtUnixMS)
			}
		} else if s.ActualAttemptLane == "rank_selected" && s.SelectedCandidateIdentity == value.CandidateIdentity &&
			value.CandidateIdentity == facts.Query.OriginalCandidateIdentity && s.RankBasis != string(routing.RoutePlanReasonShortExploration) {
			value.delayedClose = facts.ObservedAtUnixMS
		}
	}
	value.explored = s != nil && s.ActualAttemptLane == "rank_selected" && s.SelectedCandidateIdentity == value.CandidateIdentity && s.RankBasis == string(routing.RoutePlanReasonShortExploration)
	value.chain, ok = scopedNativeChainCapture(facts.NativeChain)
	return value, ok
}

// Record only the first occurrence of each phase on this attempt.
// A later packet, duplicate close or delayed reader cannot refresh a deadline.
func (e *runtimeEnhancementTargetLearningEntry) retainResponseStart(value RuntimeEnhancementResponseStartTiming, query RuntimeEnhancementTargetQuery, now int64) responseMeasurement {
	until := scopedPassiveFactDeadline(value.FinishedAtUnixMS, e.snapshot.Limits.TTLMS, query.Target.DNSValidUntilUnixMS)
	if until <= now {
		return measureNone
	}
	// New evidence from the waiting path, or another unanswered upload on
	// the measured alternative, invalidates only this transient preference.
	if o := e.shortOffer; o != nil && o.postHello && value.StartedAtUnixMS >= o.issued &&
		(value.CandidateIdentity == o.source || value.CandidateIdentity == o.candidate && value.postHelloClosed != 0) {
		// A late arrival cannot claim the expired first-retry opportunity.
		// Keep its debit reference solely to let a second independent wait
		// supersede it. A consumed or withdrawn allowance stays consumed.
		if !o.retryOnly || o.claimedAt.Load() != 0 || value.CandidateIdentity != o.source || value.StartedAtUnixMS-o.issued <= observationFreshnessMS {
			e.shortOffer = nil
		}
	}
	exchangeMS := uint32(value.ShortExchangeElapsed.Milliseconds())
	dataMS := uint32(value.InitialDataElapsed.Milliseconds())
	payloadMS := uint32(value.PayloadElapsed.Milliseconds())
	elapsedMS := uint32(max(int64(1), value.Elapsed.Milliseconds()))
	observed := measureFirstReply
	if payloadMS > 0 {
		observed = measurePayload
	} else if dataMS > 0 {
		observed = measureInitialData
	}
	for i, sample := range e.responseStarts {
		if sample.AttemptID != value.AttemptID || sample.CandidateIdentity != value.CandidateIdentity {
			continue
		}
		if sample.ValidUntilUnixMS <= now || sample.ObservedAtUnixMS != value.FinishedAtUnixMS || sample.StartedAtUnixMS != value.StartedAtUnixMS || sample.ElapsedMS != elapsedMS {
			return measureNone
		}
		enrichBlock := dataMS > 0 && sample.InitialDataMS == 0
		enrichPayload := payloadMS > 0 && sample.PayloadMS == 0 && (enrichBlock || sample.InitialDataMS == dataMS)
		enrichExchange := exchangeMS > 0 && sample.ShortExchangeMS == 0 && sample.postHelloClosed == 0
		enrichWait := value.postHelloClosed > 0 && sample.postHelloClosed == 0 && sample.ShortExchangeMS == 0
		enrichTerminal := (value.interactionEnd > 0 || value.delayedClose > 0) && sample.interactionEnd == 0 && sample.delayedClose == 0
		enrichTail := value.tail.closedMS > 0 && sample.tail.closedMS == 0
		enrichBurst := value.burst.ms != 0 && sample.burst.ms == 0
		if !enrichBurst && !enrichBlock && !enrichPayload && !enrichExchange && !enrichWait && !enrichTerminal && !enrichTail {
			return measureNone
		}
		next := slices.Clone(e.responseStarts)
		if enrichBurst {
			next[i].burst = value.burst
		}
		if enrichTerminal {
			next[i].interactionEnd, next[i].delayedClose = value.interactionEnd, value.delayedClose
			next[i].mappedAddress, next[i].mappedName = value.mappedAddress, value.mappedName
		}
		if enrichWait {
			next[i].postHelloClosed, next[i].postHelloCancel, next[i].postHelloBlocked = value.postHelloClosed, value.postHelloCancel, value.postHelloBlocked
		}
		if enrichExchange {
			next[i].ShortExchangeMS = exchangeMS
			next[i].shortObserved = value.shortObserved
		}
		if enrichBlock {
			next[i].InitialDataMS = dataMS
		}
		if enrichPayload {
			next[i].PayloadMS = payloadMS
		}
		if enrichTail {
			next[i].tail = value.tail
		}
		e.retirePrefix(&next[i])
		e.responseStarts = next
		if enrichPayload {
			return measurePayload
		}
		if enrichBlock {
			return measureInitialData
		}
		return measureNone
	}
	next := make([]runtimeScopedResponseStart, 0, len(e.responseStarts)+1)
	for _, sample := range e.responseStarts {
		if sample.ValidUntilUnixMS > now {
			next = append(next, sample)
		}
	}
	next = append(next, runtimeScopedResponseStart{
		mappedAddress: value.mappedAddress, mappedName: value.mappedName,
		burst: value.burst, tail: value.tail, interactionEnd: value.interactionEnd, delayedClose: value.delayedClose, interactionDNSUntil: query.Target.DNSValidUntilUnixMS, interactionOriginal: query.OriginalCandidateIdentity, interactionFamily: query.SpeedDestination.Family, interactionAlias: query.SpeedDestination.TerminalCNAME,
		AttemptID: value.AttemptID, CandidateIdentity: value.CandidateIdentity,
		StartedAtUnixMS: value.StartedAtUnixMS, ObservedAtUnixMS: value.FinishedAtUnixMS, ValidUntilUnixMS: until,
		explored:  value.explored,
		ElapsedMS: elapsedMS, InitialDataMS: dataMS, PayloadMS: payloadMS, ShortExchangeMS: exchangeMS, shortObserved: value.shortObserved, postHelloClosed: value.postHelloClosed, postHelloCancel: value.postHelloCancel, postHelloBlocked: value.postHelloBlocked, chain: value.chain})
	count := 0
	for i := len(next) - 1; i >= 0; i-- {
		if next[i].CandidateIdentity == value.CandidateIdentity {
			count++
			if count > maxResponseStartsPerCandidate {
				e.retainDeliveryAnchor(next[i], now)
				e.displaceReply(&next[i], now)
				next = slices.Delete(next, i, i+1)
			}
		}
	}
	e.responseStarts = next
	return observed
}

func scopedResponseStartSamples(e runtimeEnhancementTargetLearningEntry, candidate string, now int64, currentOnly bool) []runtimeScopedResponseStart {
	return e.appendResponseStarts(nil, candidate, now, now, currentOnly)
}

// Store only detached copies. The hot Rank path supplies bounded local
// storage and skips facts that would expire before setup finishes.
func (e *runtimeEnhancementTargetLearningEntry) appendResponseStarts(result []runtimeScopedResponseStart, candidate string, now, through int64, currentOnly bool) []runtimeScopedResponseStart {
	cut := e.responseCut(candidate)
	for i := range e.responseStarts {
		sample := &e.responseStarts[i]
		if sample.CandidateIdentity != candidate || sample.ObservedAtUnixMS > now || currentOnly && (sample.StartedAtUnixMS < cut || sample.ValidUntilUnixMS <= through || !scopedNativeChainCaptureCurrent(sample.chain)) {
			continue
		}
		result = append(result, *sample)
	}
	return result
}

// Only the current, already reduced health rows are eligible. Check the
// distinct bidirectional record once for both timing phases rather than
// rebuilding the full health snapshot for every candidate and phase.
func projectScopedTimings(e runtimeEnhancementTargetLearningEntry, target routing.TargetIdentity, evidence routing.TargetEvidenceSnapshot, health *RuntimeEnhancementTargetHealth, through int64) {
	now := evidence.ObservedAtUnixMS
	for i := range health.Health {
		row := &health.Health[i]
		if row.Health.State != routing.PathHealthHealthy || row.Health.EvidenceCount < 3 || scopedTransferCandidateChainWithdrawn(e, row.Identity) {
			continue
		}
		eligible := false
		for index, candidate := range e.candidates {
			if candidate.Identity == row.Identity {
				eligible = hasBidirectionalSamples(evidence, target, e.paths[index], now)
				break
			}
		}
		if !eligible {
			continue
		}
		if len(e.proxySetups) >= shortExplorationSamples {
			projectProxyTiming(e, now, through, row, health)
		}
		if len(e.responseStarts) >= shortExplorationSamples {
			projectResponseTiming(e, now, through, row, health)
		}
	}
}

func projectResponseTiming(e runtimeEnhancementTargetLearningEntry, now, through int64, row *routing.ScopedNativeRankHealth, health *RuntimeEnhancementTargetHealth) {
	var buffer [maxResponseStartsPerCandidate]runtimeScopedResponseStart
	samples := e.appendResponseStarts(buffer[:0], row.Identity, now, max(now, through), true)
	samples = currentResponseTimings(samples)
	if len(samples) < 3 {
		return
	}
	var timings [4][maxResponseStartsPerCandidate]uint32
	values, exchanges := timings[0][:0], timings[1][:0]
	blocks, payloads := timings[2][:0], timings[3][:0]
	for _, sample := range samples {
		values = append(values, sample.ElapsedMS)
		if sample.InitialDataMS > 0 {
			blocks = append(blocks, sample.InitialDataMS)
			if sample.PayloadMS > 0 {
				payloads = append(payloads, sample.PayloadMS)
			}
		}
		if sample.ShortExchangeMS > 0 {
			exchanges = append(exchanges, sample.ShortExchangeMS)
		}
		health.ValidUntilUnixMS = min(health.ValidUntilUnixMS, sample.ValidUntilUnixMS)
	}
	slices.Sort(values)
	row.Health.ResponseStartWaitingP50MS, row.Health.ResponseStartSampleCount = values[(len(values)-1)/2], uint32(len(values))
	if len(blocks) >= shortExplorationSamples && independentInitialData(samples) {
		slices.Sort(blocks)
		row.Health.Initial64KiBWaitingP50MS, row.Health.Initial64KiBSampleCount = blocks[(len(blocks)-1)/2], uint32(len(blocks))
		if len(payloads) >= shortExplorationSamples && measurePayload.independent(samples) {
			slices.Sort(payloads)
			row.Health.Initial512KiBWaitingP50MS, row.Health.Initial512KiBSampleCount = payloads[(len(payloads)-1)/2], uint32(len(payloads))
		}
	}
	if len(exchanges) >= 3 {
		slices.Sort(exchanges)
		row.Health.ShortExchangeWaitingP50MS, row.Health.ShortExchangeSampleCount = exchanges[(len(exchanges)-1)/2], uint32(len(exchanges))
	}
}

func readScopedResponseStartPriorsLocked(ctx context.Context, store *stateStore, stored runtimeEnhancementTargetCacheStoredEntry, evidence routing.TargetEvidenceSnapshot, transfer *RuntimeEnhancementTargetTransferEvidence, now int64) []RuntimeEnhancementResponseStartPrior {
	if store.scopedEnhancementLearning == nil {
		return nil
	}
	view := store.scopedEnhancementLearning.view.Load()
	if view == nil {
		return nil
	}
	live, exists := view.entries[stored.Key]
	if !exists || !live.nativeAuthenticated || len(live.responseStarts) == 0 {
		return nil
	}
	var current *RuntimeEnhancementTargetTransferCurrent
	if transfer != nil {
		current = transfer.Current
	}
	if current == nil {
		current = readScopedTransferCurrentLocked(ctx, store, stored, now)
	}
	return readScopedResponseStartPriorsSnapshot(live, stored, evidence, current, now)
}

func readScopedResponseStartPriorsSnapshot(live runtimeEnhancementTargetLearningEntry, stored runtimeEnhancementTargetCacheStoredEntry, evidence routing.TargetEvidenceSnapshot, current *RuntimeEnhancementTargetTransferCurrent, now int64) []RuntimeEnhancementResponseStartPrior {
	if !live.nativeAuthenticated || len(live.responseStarts) == 0 {
		return nil
	}
	var result []RuntimeEnhancementResponseStartPrior
	copyBool := func(value *bool) *bool {
		if value == nil {
			return nil
		}
		v := *value
		return &v
	}
	for index, candidate := range live.candidates {
		path := live.paths[index]
		if !slices.ContainsFunc(evidence.Records, func(record routing.TargetEvidenceRecord) bool { return record.Key.Path == path }) {
			continue
		}
		samples := currentResponseTimings(scopedResponseStartPageSamples(live, candidate.Identity, now, true, current))
		liveSamples := len(samples) > 0
		if !liveSamples {
			samples = scopedResponseStartPageSamples(live, candidate.Identity, now, false, current)
		}
		if len(samples) == 0 || len(samples) > 16 {
			continue
		}
		healthy := liveSamples && scopedProxySetupPathHealthy(evidence, stored.Key.Target, path, now)
		makePrior := func(kind string, samples []runtimeScopedResponseStart) RuntimeEnhancementResponseStartPrior {
			prior := RuntimeEnhancementResponseStartPrior{IdentityKind: "scoped_branch", CandidateIdentity: candidate.Identity, MeasurementKind: kind, State: "observed_only", SampleCount: uint32(len(samples))}
			var values []uint32
			known := true
			chainCurrent := &known
			for _, sample := range samples {
				values = append(values, sample.ElapsedMS)
				if prior.FirstObservedUnixMS == 0 || sample.ObservedAtUnixMS < prior.FirstObservedUnixMS {
					prior.FirstObservedUnixMS = sample.ObservedAtUnixMS
				}
				prior.LastObservedUnixMS = max(prior.LastObservedUnixMS, sample.ObservedAtUnixMS)
				if prior.ValidUntilUnixMS == 0 || sample.ValidUntilUnixMS < prior.ValidUntilUnixMS {
					prior.ValidUntilUnixMS = sample.ValidUntilUnixMS
				}
				chainCurrent = scopedPageMergeCurrent(chainCurrent, scopedPageChainCurrent(current, sample.chain))
				prior.pageSamples = append(prior.pageSamples, sample.chain)
			}
			slices.Sort(values)
			prior.WaitingP50MS = values[(len(values)-1)/2]
			if current != nil {
				prior.SourceCurrent, prior.PermissionCurrent = copyBool(current.SourceCurrent), copyBool(current.PermissionCurrent)
			}
			prior.SourceCurrent = scopedPageMergeCurrent(prior.SourceCurrent, chainCurrent)
			if scopedTransferCandidateChainWithdrawn(live, candidate.Identity) {
				value := false
				prior.SourceCurrent = &value
			}
			retired := prior.ValidUntilUnixMS <= now || prior.SourceCurrent != nil && !*prior.SourceCurrent || prior.PermissionCurrent != nil && !*prior.PermissionCurrent
			if retired {
				prior.State = "historical"
			}
			if retired || !liveSamples || len(samples) < 3 || !healthy {
				value := false
				prior.EligibleForRank = &value
			} else if prior.SourceCurrent != nil && prior.PermissionCurrent != nil {
				value := *prior.SourceCurrent && *prior.PermissionCurrent
				prior.EligibleForRank = &value
				if value {
					prior.State = "waiting_prior_current"
				}
			}
			return prior
		}
		result = append(result, makePrior("dial_to_first_down", samples))
		var exchanges []runtimeScopedResponseStart
		for _, sample := range samples {
			if sample.ShortExchangeMS == 0 || sample.shortObserved <= 0 || sample.shortObserved >= sample.ValidUntilUnixMS {
				continue
			}
			sample.ElapsedMS, sample.ObservedAtUnixMS = sample.ShortExchangeMS, sample.shortObserved
			exchanges = append(exchanges, sample)
		}
		if len(exchanges) > 0 {
			result = append(result, makePrior("short_exchange_waiting", exchanges))
		}
	}
	return result
}

func scopedResponseStartPageSamples(e runtimeEnhancementTargetLearningEntry, candidate string, now int64, currentOnly bool, current *RuntimeEnhancementTargetTransferCurrent) []runtimeScopedResponseStart {
	var result []runtimeScopedResponseStart
	cut := e.responseCut(candidate)
	for _, sample := range e.responseStarts {
		if sample.CandidateIdentity != candidate || sample.ObservedAtUnixMS > now {
			continue
		}
		if currentOnly {
			chain := scopedPageChainCurrent(current, sample.chain)
			if sample.StartedAtUnixMS < cut || sample.ValidUntilUnixMS <= now || chain != nil && !*chain {
				continue
			}
		}
		result = append(result, sample)
	}
	return result
}
