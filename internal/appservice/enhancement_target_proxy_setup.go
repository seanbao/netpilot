package appservice

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Detached read-only measurements. SourceCurrent additionally checks the
// sample's actual leaf/generation, so false can narrow a still-current overall
// transfer publication. PermissionCurrent is the same entry's grant. Neither
// these fields nor cursors recreate the private sidecar or routing authority.
type RuntimeEnhancementProxySetupPrior struct {
	IdentityKind, CandidateIdentity, Protocol, RequestedAddress, State string
	SampleCount, WaitingP50MS                                          uint32
	FirstObservedUnixMS, LastObservedUnixMS, ValidUntilUnixMS          int64
	SourceCurrent, PermissionCurrent, EligibleForRank                  *bool
	pageSamples                                                        []runtimeScopedNativeChainCapture
}

// Core read lock is already held. Use the existing bounded independent native
// read facet, never Current()/Rank/probes/renewal/persistence under this lock.
func readScopedProxySetupPriorsLocked(ctx context.Context, store *stateStore, stored runtimeEnhancementTargetCacheStoredEntry, evidence routing.TargetEvidenceSnapshot, transfer *RuntimeEnhancementTargetTransferEvidence, now int64) []RuntimeEnhancementProxySetupPrior {
	if store.scopedEnhancementLearning == nil {
		return nil
	}
	view := store.scopedEnhancementLearning.view.Load()
	if view == nil {
		return nil
	}
	live, ok := view.entries[stored.Key]
	if !ok || !live.nativeAuthenticated || len(live.proxySetups) == 0 {
		return nil
	}
	current := (*RuntimeEnhancementTargetTransferCurrent)(nil)
	if transfer != nil {
		current = transfer.Current
	}
	if current == nil {
		current = readScopedTransferCurrentLocked(ctx, store, stored, now)
	}
	return readScopedProxySetupPriorsSnapshot(live, stored, evidence, current, now)
}

func readScopedProxySetupPriorsSnapshot(live runtimeEnhancementTargetLearningEntry, stored runtimeEnhancementTargetCacheStoredEntry, evidence routing.TargetEvidenceSnapshot, current *RuntimeEnhancementTargetTransferCurrent, now int64) []RuntimeEnhancementProxySetupPrior {
	if !live.nativeAuthenticated || len(live.proxySetups) == 0 {
		return nil
	}
	var result []RuntimeEnhancementProxySetupPrior
	for _, candidate := range stored.Candidates {
		if candidate.Direction != "proxy" {
			continue
		}
		path, err := routing.ScopedNativeCandidatePath(stored.Snapshot.Scope.Profile, stored.Snapshot.Paths[0].GraphGeneration, candidate)
		if err != nil {
			continue
		}
		present := false
		for _, record := range evidence.Records {
			if record.Key.Path != path {
				continue
			}
			present = true
		}
		if !present {
			continue
		} // Never publish an orphan/cross-entry candidate.
		p := RuntimeEnhancementProxySetupPrior{IdentityKind: "scoped_branch", CandidateIdentity: candidate.Identity, State: "observed_only"}
		rows := scopedProxySetupPageSamples(live, candidate.Identity, now, true, current)
		liveSamples := len(rows) != 0
		if !liveSamples {
			rows = scopedProxySetupPageSamples(live, candidate.Identity, now, false, current)
		}
		var samples []uint32
		consistent := true
		var chainCurrent *bool
		known := true
		chainCurrent = &known
		for _, sample := range rows {
			p.pageSamples = append(p.pageSamples, sample.chain)
			chainCurrent = scopedPageMergeCurrent(chainCurrent, scopedPageChainCurrent(current, sample.chain))
			if len(samples) == 0 {
				p.Protocol, p.RequestedAddress = sample.Protocol, sample.RequestedAddress
			} else if p.Protocol != sample.Protocol || p.RequestedAddress != sample.RequestedAddress {
				consistent = false
			}
			samples = append(samples, sample.ElapsedMS)
			if p.FirstObservedUnixMS == 0 || sample.ObservedAtUnixMS < p.FirstObservedUnixMS {
				p.FirstObservedUnixMS = sample.ObservedAtUnixMS
			}
			p.LastObservedUnixMS = max(p.LastObservedUnixMS, sample.ObservedAtUnixMS)
			if p.ValidUntilUnixMS == 0 || sample.ValidUntilUnixMS < p.ValidUntilUnixMS {
				p.ValidUntilUnixMS = sample.ValidUntilUnixMS
			}
		}
		if !consistent || len(samples) == 0 || len(samples) > 16 {
			continue
		}
		sort.Slice(samples, func(a, b int) bool { return samples[a] < samples[b] })
		p.SampleCount, p.WaitingP50MS = uint32(len(samples)), samples[(len(samples)-1)/2]
		copyBool := func(v *bool) *bool {
			if v == nil {
				return nil
			}
			copy := *v
			return &copy
		}
		if current != nil {
			p.SourceCurrent, p.PermissionCurrent = copyBool(current.SourceCurrent), copyBool(current.PermissionCurrent)
		}
		p.SourceCurrent = scopedPageMergeCurrent(p.SourceCurrent, chainCurrent)
		if scopedTransferCandidateChainWithdrawn(live, candidate.Identity) {
			value := false
			p.SourceCurrent = &value
		}
		knownFalse := len(samples) < 3 || !scopedProxySetupPathHealthy(evidence, stored.Key.Target, path, now) || !liveSamples
		retired := p.ValidUntilUnixMS <= now || p.SourceCurrent != nil && !*p.SourceCurrent || p.PermissionCurrent != nil && !*p.PermissionCurrent
		if retired {
			p.State = "historical"
			knownFalse = true
		}
		if knownFalse || retired {
			value := false
			p.EligibleForRank = &value
		} else if p.SourceCurrent != nil && p.PermissionCurrent != nil {
			// Waiting evidence is independent of transfer-only write fences,
			// but never independent of this candidate's original native custody.
			value := *p.SourceCurrent && *p.PermissionCurrent
			p.EligibleForRank = &value
			if value {
				p.State = "waiting_prior_current"
			}
		}
		result = append(result, p)
	}
	return result
}

// Optional private protocol-ACK facet. This is proxy command waiting, not
// relay/target TCP RTT, TLS/HTTP/application success or execution permission.
type RuntimeEnhancementProxySetupTimingWitness interface {
	ProxySetupTiming() (RuntimeEnhancementProxySetupTiming, bool)
}

type RuntimeEnhancementProxySetupTiming struct {
	AttemptID, CandidateIdentity, Protocol, RequestedAddress string
	StartedAtUnixMS, FinishedAtUnixMS                        int64
	Elapsed                                                  time.Duration
	chain                                                    runtimeScopedNativeChainCapture
}

// Process-local only. Serialized observations/cache/DTOs cannot restore this
// sidecar; its key is the same exact authorized target/network/source entry.
type runtimeScopedProxySetup struct {
	AttemptID, CandidateIdentity, Protocol, RequestedAddress string
	ObservedAtUnixMS, ValidUntilUnixMS                       int64
	ElapsedMS                                                uint32
	chain                                                    runtimeScopedNativeChainCapture
}

const maxScopedProxySetupSamplesPerCandidate = 16

func scopedProxySetupTiming(w RuntimeEnhancementTargetOutcomeWitness, facts RuntimeEnhancementTargetOutcome) (value RuntimeEnhancementProxySetupTiming, ok bool) {
	defer func() {
		if recover() != nil {
			value, ok = RuntimeEnhancementProxySetupTiming{}, false
		}
	}()
	provider, valid := w.(RuntimeEnhancementProxySetupTimingWitness)
	if !valid || facts.Kind != "adapter_return" && facts.Kind != "transport_progress" && facts.Kind != "transport_closed" || facts.ErrorKind != "" || facts.Query.Target.Identity.Protocol != routing.TargetTCP {
		return value, false
	}
	value, ok = provider.ProxySetupTiming()
	value.chain, valid = scopedNativeChainCapture(facts.NativeChain)
	if !valid {
		return RuntimeEnhancementProxySetupTiming{}, false
	}
	if !ok || value.AttemptID != facts.AttemptID || value.CandidateIdentity != facts.CandidateIdentity || value.Elapsed <= 0 || value.Elapsed > 120*time.Second ||
		value.FinishedAtUnixMS < value.StartedAtUnixMS || value.FinishedAtUnixMS > facts.ObservedAtUnixMS ||
		!runtimeCatalogBoundedText(value.RequestedAddress, 320) || value.Protocol != "socks5_connect" && value.Protocol != "http_connect" {
		return RuntimeEnhancementProxySetupTiming{}, false
	}
	if facts.Flow == nil {
		if facts.Kind != "adapter_return" || value.StartedAtUnixMS < facts.StartedAtUnixMS {
			return RuntimeEnhancementProxySetupTiming{}, false
		}
	} else {
		p := facts.Flow.private
		if p == nil || p.lease != w.Lease() || facts.AttemptID != p.facts.AttemptID || facts.CandidateIdentity != p.facts.CandidateIdentity ||
			value.StartedAtUnixMS < p.lease.private.binding.IssuedAtUnixMS || value.FinishedAtUnixMS > p.facts.ObservedAtUnixMS {
			return RuntimeEnhancementProxySetupTiming{}, false
		}
	}
	host, port, err := net.SplitHostPort(value.RequestedAddress)
	p, portErr := strconv.ParseUint(port, 10, 16)
	if err != nil || portErr != nil || uint16(p) != facts.Query.Target.Identity.Port || host == "" {
		return RuntimeEnhancementProxySetupTiming{}, false
	}
	if ip, ipErr := netip.ParseAddr(host); ipErr == nil {
		if ip.Zone() != "" || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
			return RuntimeEnhancementProxySetupTiming{}, false
		}
		if literal := ip.Unmap(); literal.Is4() && literal.As4()[0] == 0 {
			return RuntimeEnhancementProxySetupTiming{}, false
		}
		if facts.Query.Target.Identity.Kind != routing.TargetDomain && ip.Unmap().String() != facts.Query.Target.Identity.Value {
			return RuntimeEnhancementProxySetupTiming{}, false
		}
	} else if facts.Query.Target.Identity.Kind != routing.TargetDomain || !strings.EqualFold(strings.TrimSuffix(host, "."), facts.Query.Target.Identity.Value) {
		return RuntimeEnhancementProxySetupTiming{}, false
	}
	for _, candidate := range facts.Query.Candidates {
		if candidate.Identity == facts.CandidateIdentity && candidate.Direction == "proxy" {
			return value, true
		}
	}
	return RuntimeEnhancementProxySetupTiming{}, false
}

func retainScopedProxySetup(e runtimeEnhancementTargetLearningEntry, value RuntimeEnhancementProxySetupTiming, lease *RuntimeEnhancementExecutionLease, q RuntimeEnhancementTargetQuery, now int64) runtimeEnhancementTargetLearningEntry {
	until := scopedPassiveFactDeadline(value.FinishedAtUnixMS, e.snapshot.Limits.TTLMS, q.Target.DNSValidUntilUnixMS)
	if until <= now {
		return e
	}
	next := make([]runtimeScopedProxySetup, 0, len(e.proxySetups)+1)
	for _, sample := range e.proxySetups {
		if sample.AttemptID == value.AttemptID && sample.CandidateIdentity == value.CandidateIdentity {
			return e
		} // Original time never rebased on replay.
		if sample.ValidUntilUnixMS > now {
			next = append(next, sample)
		}
	}
	next = append(next, runtimeScopedProxySetup{AttemptID: value.AttemptID, CandidateIdentity: value.CandidateIdentity, Protocol: value.Protocol, RequestedAddress: value.RequestedAddress,
		ObservedAtUnixMS: value.FinishedAtUnixMS, ValidUntilUnixMS: until, ElapsedMS: uint32(max(int64(1), value.Elapsed.Milliseconds())), chain: value.chain})
	count := 0
	for i := len(next) - 1; i >= 0; i-- {
		if next[i].CandidateIdentity == value.CandidateIdentity {
			count++
			if count > maxScopedProxySetupSamplesPerCandidate {
				next = slices.Delete(next, i, i+1)
			}
		}
	}
	e.proxySetups = next
	return e
}

func projectScopedProxySetup(e runtimeEnhancementTargetLearningEntry, target routing.TargetIdentity, now int64, health *RuntimeEnhancementTargetHealth) {
	evidence, err := runtimeEnhancementTargetEvidenceAt(e.snapshot, now)
	if err != nil {
		return
	}
	for i := range health.Health {
		row := &health.Health[i]
		// A successful proxy ACK alone never makes the target healthy. Require
		// independent current bidirectional availability and three ACK attempts.
		if row.Health.State != routing.PathHealthHealthy || row.Health.EvidenceCount < 3 {
			continue
		}
		eligible := false
		for index, candidate := range e.candidates {
			if candidate.Identity == row.Identity && !scopedTransferCandidateChainWithdrawn(e, row.Identity) {
				eligible = scopedProxySetupPathHealthy(evidence, target, e.paths[index], now)
				break
			}
		}
		if !eligible {
			continue
		}
		var samples []uint32
		var protocol, requested string
		until := int64(0)
		consistent := true
		for _, sample := range scopedProxySetupSamples(e, row.Identity, now, true) {
			if len(samples) == 0 {
				protocol, requested = sample.Protocol, sample.RequestedAddress
			} else if protocol != sample.Protocol || requested != sample.RequestedAddress {
				consistent = false
			}
			samples = append(samples, sample.ElapsedMS)
			if until == 0 || sample.ValidUntilUnixMS < until {
				until = sample.ValidUntilUnixMS
			}
		}
		if !consistent || len(samples) < 3 {
			continue
		}
		sort.Slice(samples, func(a, b int) bool { return samples[a] < samples[b] })
		row.Health.ProxySetupLatencyP50MS, row.Health.ProxySetupSampleCount = samples[(len(samples)-1)/2], uint32(len(samples))
		if health.ValidUntilUnixMS == 0 || until < health.ValidUntilUnixMS {
			health.ValidUntilUnixMS = until
		}
	}
}

// Shared by Rank and public diagnostics: old deadlines and changed native
// generations never contribute to a current median. Pure bounded memory only.
func scopedProxySetupSamples(e runtimeEnhancementTargetLearningEntry, candidate string, now int64, currentOnly bool) []runtimeScopedProxySetup {
	var samples []runtimeScopedProxySetup
	for _, sample := range e.proxySetups {
		if sample.CandidateIdentity != candidate || sample.ObservedAtUnixMS > now || currentOnly &&
			(sample.ValidUntilUnixMS <= now || !scopedNativeChainCaptureCurrent(sample.chain)) {
			continue
		}
		samples = append(samples, sample)
	}
	return samples
}

// PAGE projection consumes only this callback's opaque observations. Rank's
// original full NativeCurrent selector above is intentionally unchanged.
func scopedProxySetupPageSamples(e runtimeEnhancementTargetLearningEntry, candidate string, now int64, currentOnly bool, current *RuntimeEnhancementTargetTransferCurrent) []runtimeScopedProxySetup {
	var result []runtimeScopedProxySetup
	for _, sample := range e.proxySetups {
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

func scopedProxySetupPathHealthy(evidence routing.TargetEvidenceSnapshot, target routing.TargetIdentity, path routing.BoundPathRef, now int64) bool {
	bidi := false
	for _, record := range evidence.Records {
		if record.Key.Path == path && record.Key.Target == target && record.Key.Level == routing.TargetEvidenceBidirectional && record.Key.VerificationID == "" &&
			record.Summary.State == routing.TargetEvidenceAvailable && record.Summary.SuccessCount >= 3 && record.Summary.ValidUntilUnixMS > now && record.Summary.CooldownUntilUnixMS <= now {
			bidi = true
		}
	}
	if !bidi {
		return false
	}
	projected := runtimeEnhancementTargetRankHealth(routing.PathHealthSnapshot{}, evidence, target, now)
	for _, row := range projected.Paths {
		if row.Path == path {
			return row.State == routing.PathHealthHealthy && row.EvidenceCount >= 3
		}
	}
	return false
}
