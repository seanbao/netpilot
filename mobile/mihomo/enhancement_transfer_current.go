package mihomo

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

// RuntimeEnhancementTransferCurrentDiagnostic describes only checks that the
// original status read actually performed. It carries no capability, source
// validation, target name, proxy name, configuration body or budget pointers.
type RuntimeEnhancementTransferCurrentDiagnostic struct {
	Stage, SourcePhase, SourceGuard                                       string
	ContextPhase, BranchNetwork                                           string
	SourceChecked, SourceKnown, SourceCurrent                             bool
	OperationsChecked, OperationsAcquired, StateChecked, StateAcquired    bool
	ParentContextChecked                                                  bool
	ParentContextErrorKind                                                string
	ContextChecked                                                        bool
	ContextErrorKind                                                      string
	BranchIndex                                                           int
	BranchErrorKind                                                       string
	SessionMatches                                                        uint32
	TrialMetadataChecked, BudgetLockChecked, BudgetLockAcquired           bool
	AccountChecked, AccountFound, AccountIdentityChecked, AccountMatches  bool
	ProfileID, RecordID, RecordSHA256, ScopeSHA256, CatalogIdentitySHA256 string
	OwnerEpoch, NetworkContextID, DNSContextID, TrialIdentitySHA256       string
	BindingOrdinal                                                        uint32
}

type transferCurrentDiagnosticObserver struct {
	observe  func(RuntimeEnhancementTransferCurrentDiagnostic)
	previous *transferCurrentDiagnosticObserver
	retired  atomic.Bool
}

var installedTransferCurrentDiagnosticObserver atomic.Pointer[transferCurrentDiagnosticObserver]

// Optional callbacks must be bounded memory-only observers. They must not call
// Current, source/budget reads, reserve, lock or change routing state. Registration
// cleanup retires this node and cannot restore an already retired predecessor.
func SetRuntimeEnhancementTransferCurrentDiagnosticObserver(observe func(RuntimeEnhancementTransferCurrentDiagnostic)) func() {
	next := &transferCurrentDiagnosticObserver{observe: observe}
	for {
		next.previous = installedTransferCurrentDiagnosticObserver.Load()
		if installedTransferCurrentDiagnosticObserver.CompareAndSwap(next.previous, next) {
			break
		}
	}
	return func() {
		next.retired.Store(true)
		for {
			head := installedTransferCurrentDiagnosticObserver.Load()
			if head == nil || !head.retired.Load() {
				return
			}
			previous := head.previous
			for previous != nil && previous.retired.Load() {
				previous = previous.previous
			}
			if installedTransferCurrentDiagnosticObserver.CompareAndSwap(head, previous) {
				return
			}
		}
	}
}

func transferCurrentDiagnosticErrorKind(err error) (kind string) {
	kind = "other"
	defer func() { _ = recover() }()
	if err == nil {
		return "none"
	}
	switch {
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline"
	case errors.Is(err, tunnel.ErrRouteAuthorityChanged):
		return "authority_changed"
	case errors.Is(err, tunnel.ErrRouteAuthorityUnknown):
		return "authority_unknown"
	default:
		return "other"
	}
}

func transferCurrentDiagnosticContext(d *RuntimeEnhancementTransferCurrentDiagnostic, err error) {
	if d != nil {
		d.ContextChecked, d.ContextErrorKind = true, transferCurrentDiagnosticErrorKind(err)
	}
}

func scopedTransferCurrentSessionMatches(s *ScopedEnhancementExecution, req appservice.RuntimeEnhancementTargetTransferCurrentRequest) bool {
	if s == nil {
		return false
	}
	b := s.binding
	if b.ProfileID != req.ProfileID || b.RecordID != req.RecordID || b.RecordSHA256 != req.RecordSHA256 || b.ScopeSHA256 != req.ScopeSHA256 ||
		b.CatalogIdentitySHA256 != req.CatalogIdentitySHA256 || b.Publication != req.Publication ||
		s.context.Network.OpaqueID != req.NetworkContextID || s.dnsContextID != req.DNSContextID || s.facts.OriginalRootName != req.OriginalAdapter {
		return false
	}
	if s.facts.ScopeKind == "rule" || s.facts.ScopeKind == "target" {
		if s.facts.ScopeBindingOrdinal != req.BindingOrdinal || s.facts.RuleSpace != req.RuleSpace || s.facts.RuleFingerprint != req.RuleFingerprint {
			return false
		}
	}
	if s.facts.ScopeKind == "target" {
		i := req.Target
		return s.facts.Target.Kind == string(i.Kind) && s.facts.Target.Value == i.Value && s.facts.Target.Port == i.Port &&
			s.facts.Target.Protocol == string(i.Protocol) && s.facts.Target.Family == string(i.Family)
	}
	return s.facts.ScopeKind == "rule" || s.facts.ScopeKind == "group"
}

// This source-only read deliberately does not invoke Current(): reading a
// status page must not mutate read-token clocks, retire custody or reserve any
// connection. Exact retained native branches are separately inspected below.
func scopedTransferSourceRead(s *ScopedEnhancementExecution, diagnostic *RuntimeEnhancementTransferCurrentDiagnostic) (known, current bool) {
	if diagnostic != nil {
		diagnostic.SourceChecked = true
		diagnostic.SourceKnown, diagnostic.SourceCurrent = false, false
		diagnostic.OperationsChecked, diagnostic.OperationsAcquired, diagnostic.StateChecked, diagnostic.StateAcquired = false, false, false, false
	}
	if s == nil || s.owner == nil || s.dns == nil {
		if diagnostic != nil {
			diagnostic.SourceGuard = "session_owner_dns_missing"
		}
		return false, false
	}
	acquired := operations.TryRLock()
	if diagnostic != nil {
		diagnostic.OperationsChecked, diagnostic.OperationsAcquired = true, acquired
	}
	if !acquired {
		if diagnostic != nil {
			diagnostic.SourceGuard = "operations_unavailable"
		}
		return false, false
	}
	defer operations.RUnlock()
	owner, dns := currentRouteAuthorityOwner.Load(), dnsCapture
	if owner != s.owner || dns != s.dns || dns == nil || dns.revoked.Load() ||
		owner == nil || owner.RuntimeToken != dnsRuntimeToken || owner.ArtifactSHA256 != dnsLoadedArtifactSHA256 ||
		!ruleauthority.IsCurrent(s.facts.Source) {
		if diagnostic != nil {
			diagnostic.SourceKnown, diagnostic.SourceGuard = true, "identity_or_publication_changed"
		}
		return true, false
	}
	acquired = state.mu.TryRLock()
	if diagnostic != nil {
		diagnostic.StateChecked, diagnostic.StateAcquired = true, acquired
	}
	if !acquired {
		if diagnostic != nil {
			diagnostic.SourceGuard = "state_unavailable"
		}
		return false, false
	}
	current = state.initialized && state.configLoaded && state.tun == owner.tun &&
		dns.source.NetworkContextID == s.dnsNetworkContextID && dns.source.DNSContextID == s.dnsContextID &&
		dns.source.AndroidNetworkGeneration == s.context.Network.AndroidNetworkGeneration && dns.source.NetworkGeneration == s.context.Network.Generation && dns.source.DNSEpoch == s.context.Network.DNSEpoch
	state.mu.RUnlock()
	if diagnostic != nil {
		diagnostic.SourceKnown, diagnostic.SourceCurrent, diagnostic.SourceGuard = true, current, "state_network_checked"
	}
	return true, current
}

// ReadRuntimeEnhancementTargetTransferCurrent is a trusted Go-only composition
// facet. The original opaque Core trial pointer selects its retained native
// account. A textual identity, historical DTO or issued ceiling cannot create
// or replenish an account, and unknown/contended state stays nil, not zero.
func ReadRuntimeEnhancementTargetTransferCurrent(parent context.Context, req appservice.RuntimeEnhancementTargetTransferCurrentRequest) (obs appservice.RuntimeEnhancementTargetTransferCurrentObservation, err error) {
	observer := installedTransferCurrentDiagnosticObserver.Load()
	var diagnostic *RuntimeEnhancementTransferCurrentDiagnostic
	if observer != nil && observer.observe != nil && !observer.retired.Load() {
		diagnostic = &RuntimeEnhancementTransferCurrentDiagnostic{Stage: "invalid_parent", BranchIndex: -1, ContextErrorKind: "not_checked", ParentContextErrorKind: "not_checked",
			ProfileID: req.ProfileID, RecordID: req.RecordID, RecordSHA256: req.RecordSHA256, ScopeSHA256: req.ScopeSHA256, CatalogIdentitySHA256: req.CatalogIdentitySHA256,
			OwnerEpoch: req.Publication.OwnerEpoch, NetworkContextID: req.NetworkContextID, DNSContextID: req.DNSContextID, TrialIdentitySHA256: req.TrialIdentitySHA256, BindingOrdinal: req.BindingOrdinal}
		defer func() { defer func() { _ = recover() }(); observer.observe(*diagnostic) }()
	}
	if parent == nil {
		return obs, ErrScopedEnhancementUnavailable
	}
	err = parent.Err()
	if diagnostic != nil {
		diagnostic.ParentContextChecked, diagnostic.ParentContextErrorKind = true, transferCurrentDiagnosticErrorKind(err)
	}
	if err != nil {
		if diagnostic != nil {
			diagnostic.Stage = "parent_error"
		}
		return obs, err
	}
	if len(req.SampleChains) > appservice.RuntimeEnhancementTargetChainPageLimit {
		return obs, nil // A page cannot request unbounded opaque chain checks.
	}
	ctx, cancel := context.WithTimeout(parent, 25*time.Millisecond)
	defer cancel()
	set := installedScopedEnhancements.Load()
	if set == nil {
		if diagnostic != nil {
			diagnostic.Stage = "installation_missing"
		}
		return obs, nil
	}
	var session *ScopedEnhancementExecution
	for _, s := range set.sessions {
		if scopedTransferCurrentSessionMatches(s, req) {
			if diagnostic != nil {
				diagnostic.SessionMatches++
			}
			if session != nil {
				if diagnostic != nil {
					diagnostic.Stage = "session_ambiguous"
				}
				return obs, nil
			} // Ambiguous same-record installation.
			session = s
		}
	}
	if session == nil {
		if diagnostic != nil {
			diagnostic.Stage = "session_missing"
		}
		return obs, nil
	}
	if diagnostic != nil {
		diagnostic.SourcePhase = "first"
	}
	known, current := scopedTransferSourceRead(session, diagnostic)
	if !known {
		if diagnostic != nil {
			diagnostic.Stage = "first_source_unknown"
		}
		return obs, nil
	}
	if !current {
		if diagnostic != nil {
			diagnostic.Stage = "first_source_changed"
		}
		obs.SourceCurrent = &current
		obs.ObservedAtUnixMS = time.Now().UnixMilli()
		return obs, nil
	}
	branchIndex := 0
	for network, lane := range session.networks {
		branches := lane.branches
		if req.CandidateWindow != 0 && network == string(req.Target.Protocol) {
			if int(req.CandidateWindow) > len(lane.windows) {
				return obs, nil
			}
			branches = lane.windows[req.CandidateWindow-1]
		}
		for _, branch := range branches {
			if err := branch.execution.ReadObservationSource(ctx); err != nil {
				if diagnostic != nil {
					diagnostic.Stage, diagnostic.BranchIndex, diagnostic.BranchNetwork, diagnostic.BranchErrorKind = "branch_source_error", branchIndex, network, transferCurrentDiagnosticErrorKind(err)
				}
				return obs, nil
			}
			branchIndex++
		}
	}
	var sampleChains []appservice.RuntimeEnhancementTargetChainPageObservation
	if len(req.SampleChains) != 0 {
		sampleChains = make([]appservice.RuntimeEnhancementTargetChainPageObservation, 0, len(req.SampleChains))
		for _, sample := range req.SampleChains {
			sampleChains = append(sampleChains, scopedPageSampleChain(ctx, session, req, sample))
		}
	}
	if diagnostic != nil {
		diagnostic.SourcePhase, diagnostic.ContextPhase = "second", "second"
	}
	known, current = scopedTransferSourceRead(session, diagnostic)
	if !known || !current {
		if diagnostic != nil {
			if !known {
				diagnostic.Stage = "second_source_unknown"
			} else {
				diagnostic.Stage = "second_source_changed"
			}
		}
		return obs, nil
	}
	contextErr := ctx.Err()
	transferCurrentDiagnosticContext(diagnostic, contextErr)
	if contextErr != nil {
		if diagnostic != nil {
			diagnostic.Stage = "second_context_error"
		}
		return obs, nil
	}
	obs.SourceCurrent, obs.ObservedAtUnixMS = &current, time.Now().UnixMilli()
	obs.SampleChains = sampleChains // Only after the original second source fence.
	if req.Trial == nil || req.TrialIdentitySHA256 == "" || session.owner.transferTrials == nil {
		if diagnostic != nil {
			diagnostic.Stage = "source_only"
		}
		return obs, nil
	}
	m := req.Trial.Metadata() // Immutable getter only, never Trial.Current().
	if diagnostic != nil {
		diagnostic.TrialMetadataChecked = true
	}
	if m.IdentitySHA256 != req.TrialIdentitySHA256 {
		if diagnostic != nil {
			diagnostic.Stage = "trial_identity_mismatch"
		}
		return obs, nil
	}
	r := session.owner.transferTrials
	acquired := r.mu.TryLock()
	if diagnostic != nil {
		diagnostic.BudgetLockChecked, diagnostic.BudgetLockAcquired = true, acquired
	}
	if !acquired {
		if diagnostic != nil {
			diagnostic.Stage = "budget_unavailable"
		}
		return obs, nil
	}
	b := r.scopedEntries[m.IdentitySHA256]
	if diagnostic != nil {
		diagnostic.AccountChecked, diagnostic.AccountFound = true, b != nil
		diagnostic.AccountIdentityChecked = b != nil
	}
	if b == nil || b.trial != req.Trial || b.metadata != m || b.target != req.Target || b.session == nil || b.session.owner != session.owner ||
		!scopedTransferCurrentSessionMatches(b.session, req) {
		if diagnostic != nil {
			diagnostic.Stage = "account_missing_or_mismatch"
		}
		r.mu.Unlock()
		return obs, nil
	}
	if diagnostic != nil {
		diagnostic.AccountMatches = true
	}
	used, active, retired := b.used, b.active, b.retired
	remaining := uint32(0)
	now := time.Now().UnixMilli()
	if !retired && now >= m.IssuedAtUnixMS && now < m.ValidUntilUnixMS && used < m.MaxNewConnections {
		remaining = m.MaxNewConnections - used
	}
	r.mu.Unlock()
	if diagnostic != nil {
		diagnostic.SourcePhase, diagnostic.ContextPhase = "final", "final"
		diagnostic.ContextChecked, diagnostic.ContextErrorKind = false, "not_checked"
	}
	known, current = scopedTransferSourceRead(session, diagnostic)
	if !known || !current {
		if diagnostic != nil {
			if !known {
				diagnostic.Stage = "final_source_unknown"
			} else {
				diagnostic.Stage = "final_source_changed"
			}
		}
		return appservice.RuntimeEnhancementTargetTransferCurrentObservation{}, nil
	}
	contextErr = ctx.Err()
	transferCurrentDiagnosticContext(diagnostic, contextErr)
	if contextErr != nil {
		if diagnostic != nil {
			diagnostic.Stage = "final_context_error"
		}
		return appservice.RuntimeEnhancementTargetTransferCurrentObservation{}, nil
	}
	obs.ObservedAtUnixMS = now
	obs.Trial = &appservice.RuntimeEnhancementTrialBudgetObservation{IdentitySHA256: m.IdentitySHA256, ObservedAtUnixMS: now,
		UsedConnections: &used, ActiveConnections: &active, RemainingConnections: &remaining, Retired: &retired}
	if diagnostic != nil {
		diagnostic.Stage = "budget_observed"
	}
	return obs, nil
}
