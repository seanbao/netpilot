package appservice

import (
	"context"
	"slices"
	"sort"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Optional original I/O receipt. Client-observed response-start waiting includes
// read/consumer scheduling and server work; it is not target TCP RTT, proxy ACK,
// TLS/HTTP/application success or permission. Only the trusted native facade
// supplies it, with the original actor/attempt/flow and chain custody.
type RuntimeEnhancementResponseStartTiming struct {
	AttemptID, CandidateIdentity      string
	StartedAtUnixMS, FinishedAtUnixMS int64
	Elapsed, ShortExchangeElapsed     time.Duration
	shortObserved                     int64
	chain                             runtimeScopedNativeChainCapture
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

type runtimeScopedResponseStart struct {
	AttemptID, CandidateIdentity       string
	ObservedAtUnixMS, ValidUntilUnixMS int64
	ElapsedMS, ShortExchangeMS         uint32
	shortObserved                      int64
	chain                              runtimeScopedNativeChainCapture
}

func scopedResponseStartTiming(w RuntimeEnhancementTargetOutcomeWitness, facts RuntimeEnhancementTargetOutcome) (value RuntimeEnhancementResponseStartTiming, ok bool) {
	defer func() {
		if recover() != nil {
			value, ok = RuntimeEnhancementResponseStartTiming{}, false
		}
	}()
	provider, exists := w.(RuntimeEnhancementResponseStartTimingWitness)
	if !exists || facts.Flow == nil || facts.Kind != "transport_progress" && facts.Kind != "transport_closed" || facts.Query.Target.Identity.Protocol != routing.TargetTCP {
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
	if value.ShortExchangeElapsed < value.Elapsed || value.ShortExchangeElapsed > 30*time.Second || value.ShortExchangeElapsed.Milliseconds() > facts.ObservedAtUnixMS-value.StartedAtUnixMS+1 || facts.CloseFailed ||
		!qualifiesShortResponse(value.StartedAtUnixMS, value.FinishedAtUnixMS, facts) {
		value.ShortExchangeElapsed = 0
	} else {
		value.shortObserved = facts.ObservedAtUnixMS
	}
	value.chain, ok = scopedNativeChainCapture(facts.NativeChain)
	return value, ok
}

func retainScopedResponseStart(e runtimeEnhancementTargetLearningEntry, value RuntimeEnhancementResponseStartTiming, lease *RuntimeEnhancementExecutionLease, query RuntimeEnhancementTargetQuery, now int64) runtimeEnhancementTargetLearningEntry {
	until := scopedPassiveFactDeadline(value.FinishedAtUnixMS, e.snapshot.Limits.TTLMS, query.Target.DNSValidUntilUnixMS)
	if until <= now {
		return e
	}
	var next []runtimeScopedResponseStart
	exchangeMS := uint32(value.ShortExchangeElapsed.Milliseconds())
	for i, sample := range e.responseStarts {
		if sample.AttemptID == value.AttemptID && sample.CandidateIdentity == value.CandidateIdentity {
			// A progress receipt can precede the terminal on this same flow.
			// Only enrich the original measurement, never extend its horizon.
			if exchangeMS > 0 && sample.ShortExchangeMS == 0 && sample.ValidUntilUnixMS > now && sample.ObservedAtUnixMS == value.FinishedAtUnixMS {
				e.responseStarts = slices.Clone(e.responseStarts)
				e.responseStarts[i].ShortExchangeMS = exchangeMS
				e.responseStarts[i].shortObserved = value.shortObserved
			}
			return e
		}
		if sample.ValidUntilUnixMS > now {
			next = append(next, sample)
		}
	}
	next = append(next, runtimeScopedResponseStart{AttemptID: value.AttemptID, CandidateIdentity: value.CandidateIdentity, ObservedAtUnixMS: value.FinishedAtUnixMS, ValidUntilUnixMS: until,
		ElapsedMS: uint32(max(int64(1), value.Elapsed.Milliseconds())), ShortExchangeMS: exchangeMS, shortObserved: value.shortObserved, chain: value.chain})
	count := 0
	for i := len(next) - 1; i >= 0; i-- {
		if next[i].CandidateIdentity == value.CandidateIdentity {
			count++
			if count > 16 {
				next = slices.Delete(next, i, i+1)
			}
		}
	}
	e.responseStarts = next
	return e
}

func scopedResponseStartSamples(e runtimeEnhancementTargetLearningEntry, candidate string, now int64, currentOnly bool) []runtimeScopedResponseStart {
	var result []runtimeScopedResponseStart
	for _, sample := range e.responseStarts {
		if sample.CandidateIdentity != candidate || sample.ObservedAtUnixMS > now || currentOnly && (sample.ValidUntilUnixMS <= now || !scopedNativeChainCaptureCurrent(sample.chain)) {
			continue
		}
		result = append(result, sample)
	}
	return result
}

func projectScopedResponseStart(e runtimeEnhancementTargetLearningEntry, target routing.TargetIdentity, now int64, health *RuntimeEnhancementTargetHealth) {
	evidence, err := runtimeEnhancementTargetEvidenceAt(e.snapshot, now)
	if err != nil {
		return
	}
	for i := range health.Health {
		row := &health.Health[i]
		if row.Health.State != routing.PathHealthHealthy || row.Health.EvidenceCount < 3 || scopedTransferCandidateChainWithdrawn(e, row.Identity) {
			continue
		}
		eligible := false
		for index, candidate := range e.candidates {
			if candidate.Identity == row.Identity {
				eligible = scopedProxySetupPathHealthy(evidence, target, e.paths[index], now)
				break
			}
		}
		if !eligible {
			continue
		}
		samples := scopedResponseStartSamples(e, row.Identity, now, true)
		if len(samples) < 3 {
			continue
		}
		var values, exchanges []uint32
		for _, sample := range samples {
			values = append(values, sample.ElapsedMS)
			if sample.ShortExchangeMS > 0 {
				exchanges = append(exchanges, sample.ShortExchangeMS)
			}
			health.ValidUntilUnixMS = min(health.ValidUntilUnixMS, sample.ValidUntilUnixMS)
		}
		sort.Slice(values, func(a, b int) bool { return values[a] < values[b] })
		row.Health.ResponseStartWaitingP50MS, row.Health.ResponseStartSampleCount = values[(len(values)-1)/2], uint32(len(values))
		if len(exchanges) >= 3 {
			slices.Sort(exchanges)
			row.Health.ShortExchangeWaitingP50MS, row.Health.ShortExchangeSampleCount = exchanges[(len(exchanges)-1)/2], uint32(len(exchanges))
		}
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
		samples := scopedResponseStartPageSamples(live, candidate.Identity, now, true, current)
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
			sort.Slice(values, func(a, b int) bool { return values[a] < values[b] })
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
	for _, sample := range e.responseStarts {
		if sample.CandidateIdentity != candidate || sample.ObservedAtUnixMS > now {
			continue
		}
		if currentOnly {
			chain := scopedPageChainCurrent(current, sample.chain)
			if sample.ValidUntilUnixMS <= now || chain != nil && !*chain {
				continue
			}
		}
		result = append(result, sample)
	}
	return result
}
