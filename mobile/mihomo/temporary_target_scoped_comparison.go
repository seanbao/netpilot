package mihomo

import (
	"context"
	"errors"
	"net"
	"reflect"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/common/ruleauthority"
	"github.com/metacubex/mihomo/component/resolver"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/targetverify"
)

// This object is minted only by an independently admitted manual Begin in the
// existing diagnostic ledger. Neither a content hash nor an enhancement grant
// admits diagnostics. The retained objects are the exact prepared actors.
type nativeScopedTargetManualAuthorization struct {
	job                *targetVerificationJob
	prepared           *nativeTemporaryScopedPreparation
	original, selected *tunnel.RouteScopedExecution
	reference          string
}

func validScopedTargetVerificationRequest(r targetVerificationBegin) bool {
	return len(r.ScopedCaptureReference) > 0 && len(r.ScopedCaptureReference) <= 256 &&
		len(r.ScopedSelectedCandidateReference) > 0 && len(r.ScopedSelectedCandidateReference) <= 256 &&
		r.Ticket.RouteSnapshotSHA256 == "" && r.Ticket.RouteSnapshotGeneration == 0 && len(r.CandidateTags) == 0 &&
		!r.UseRulePaths && r.FixedDestinationIP == "" && r.Target.Kind == routing.TargetDomain && r.Target.Protocol == routing.TargetTCP
}

// operations is held. Lookup does not prepare, renew, resolve or infer actors.
func scopedTargetVerificationAdmissionCurrentLocked(r targetVerificationBegin, p *nativeTemporaryScopedPreparation, now int64) bool {
	return p != nil && lookupNativeTemporaryScopedPreparation(r.ScopedCaptureReference) == p && scopedTargetVerificationSourceCurrentLocked(r, p, now)
}

// A later Core preparation may issue another opaque lease for the same actual
// source. It cannot replace this job's original private actors or authorization.
func scopedTargetVerificationSourceCurrentLocked(r targetVerificationBegin, p *nativeTemporaryScopedPreparation, now int64) bool {
	if p == nil || p.comparison != nil || p.grant == nil || p.permit == nil || p.attempt == nil || p.observed == nil || p.observed.native == nil || p.observed.owner == nil ||
		p.observed.dns == nil || p.observed.dns != dnsCapture || p.observed.dns.revoked.Load() || dnsCapture.source != r.Ticket.Source ||
		p.observed.owner != currentRouteAuthorityOwner.Load() || !p.observed.owner.currentLocked() ||
		dnsLoadedArtifactSHA256 != r.Ticket.Source.ArtifactSHA256 || p.facts.Target.Identity != r.Target ||
		p.permit.binding.ProfileID != r.ProfileID || now < p.facts.IssuedAtUnixMS || now >= p.facts.ValidUntilUnixMS ||
		p.facts.Observation.SettledAtUnixMS > now || p.facts.Observation.DestinationIsFakeIP ||
		r.ScopedSelectedCandidateReference == p.facts.OriginalCandidateReference {
		return false
	}
	address, public := routing.PublicTargetAddress(p.facts.Observation.DestinationIP)
	if !public || p.observed.native.SettledTCPAttempt() != p.attempt || !p.attempt.NativeCurrent() || !p.attempt.NativeChainCurrent() ||
		r.Target.Family == routing.TargetFamilyIPv4 && !address.Is4() || r.Target.Family == routing.TargetFamilyIPv6 && !address.Is6() ||
		resolver.DefaultHostMapper != nil && resolver.DefaultHostMapper.IsFakeIP(address) {
		return false
	}
	original, selected := p.branches[p.facts.OriginalCandidateReference], p.branches[r.ScopedSelectedCandidateReference]
	return original != nil && selected != nil && original.NativeCurrent() && selected.NativeCurrent()
}

func newNativeScopedTargetManualAuthorization(job *targetVerificationJob, p *nativeTemporaryScopedPreparation) *nativeScopedTargetManualAuthorization {
	return &nativeScopedTargetManualAuthorization{job: job, prepared: p, original: p.branches[p.facts.OriginalCandidateReference],
		selected: p.branches[job.request.ScopedSelectedCandidateReference], reference: "native-manual-target-verification-v1:" + job.request.Ticket.VerificationID}
}

// Called only outside operations/Core locks. Job execution independently checks
// the confirmed grant; comparison witness reads below are native-only.
func (a *nativeScopedTargetManualAuthorization) current() bool {
	if a == nil || a.job == nil || a.prepared == nil {
		return false
	}
	// Independent path workers share the same bounded allocation read. Native
	// and Core TryLock fences must not interpret our own parallel reads as a
	// publication change. This lock never surrounds socket/TLS/body operations.
	a.prepared.grantMu.Lock()
	defer a.prepared.grantMu.Unlock()
	if a.original != a.prepared.branches[a.prepared.facts.OriginalCandidateReference] ||
		a.selected != a.prepared.branches[a.job.request.ScopedSelectedCandidateReference] {
		return false
	}
	// Native/Core source reads explicitly fail closed on transient lock
	// contention without retiring an otherwise healthy opaque grant. Outside
	// Core, allow bounded rereads of this SAME custody; it prepares/renews
	// nothing and never retries any socket or verification work.
	deadline := time.Now().Add(tunnel.MaxRouteScopedValidationDuration)
	for {
		if a.prepared.NativeCurrent() && a.prepared.grant.Current() {
			operations.Lock()
			current := scopedTargetVerificationSourceCurrentLocked(a.job.request, a.prepared, time.Now().UnixMilli()) &&
				dnsCapture == a.job.capture && targetComparisonMapperCurrent(a.job)
			operations.Unlock()
			if current {
				return true
			}
		}
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(time.Millisecond)
	}
}

func (ledger *targetVerificationLedger) runScoped(job *targetVerificationJob) {
	defer job.cancel()
	// Begin starts this worker while it owns operations. Wait for that actual
	// admission to publish before native-only TryLock readers can run.
	operations.Lock()
	operations.Unlock()
	manual := job.scopedManual
	var revoked atomic.Bool
	stop := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(25 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				if !manual.current() {
					revoked.Store(true)
					job.cancel()
					return
				}
			}
		}
	}()
	var stopOnce sync.Once
	stopMonitor := func() {
		stopOnce.Do(func() { close(stop); <-stopped })
	}
	defer stopMonitor()
	finish := func(disposition, reason string, proof *nativeTemporaryScopedComparison) {
		// Completion also settles the bounded private source monitor. It must
		// not contend with a later Core preview/install or ordinary allocation
		// after this ledger publishes completed and releases the process slot.
		stopMonitor()
		operations.Lock()
		defer operations.Unlock()
		if revoked.Load() {
			disposition, reason, proof = "cancelled", "context_changed", nil
		} else if job.ctx.Err() != nil {
			disposition, reason, proof = "cancelled", resolver.DNSFailureKind(job.ctx.Err()), nil
		}
		job.receipt.Disposition, job.receipt.ReasonCode, job.receipt.EndedUnixNS = disposition, reason, time.Now().UnixNano()
		job.receipt.NativeCallsPending = false
		if disposition == "completed" && proof != nil {
			job.scopedComparison = proof
			job.receipt.ComparisonIdentitySHA256 = proof.facts.IdentitySHA256
		}
		if ledger.active == job {
			ledger.active = nil
		}
		if disposition == "completed" && job.scopedComparison != nil {
			retainTargetRuleExplanationLocked(job)
		}
	}
	if !manual.current() {
		finish("rejected", "source_revoked", nil)
		return
	}
	fixed, valid := routing.PublicTargetAddress(manual.prepared.facts.Observation.DestinationIP)
	if !valid || job.isFakeIP(fixed) {
		finish("rejected", "synthetic_destination", nil)
		return
	}
	paths := []string{manual.prepared.facts.OriginalCandidateReference, job.request.ScopedSelectedCandidateReference}
	actors := map[string]*tunnel.RouteScopedExecution{paths[0]: manual.original, paths[1]: manual.selected}
	var mu sync.Mutex
	chains := make(map[string][]string, 2)
	guardDenied := make(map[string]bool, 2)
	dial := func(ctx context.Context, reference string, _ routing.TargetIdentity) (net.Conn, error) {
		actor := actors[reference]
		if actor == nil || !manual.current() {
			return nil, context.Canceled
		}
		conn, err := manual.prepared.observed.native.DialPreparedScopedDiagnostic(ctx, actor, fixed)
		if conn != nil || errors.Is(err, C.ErrScopedExecutionRevoked) || errors.Is(err, tunnel.ErrRouteAuthorityChanged) || errors.Is(err, tunnel.ErrRouteAuthorityUnknown) {
			mu.Lock()
			if conn != nil {
				chains[reference] = append([]string(nil), conn.Chains()...)
			}
			guardDenied[reference] = errors.Is(err, C.ErrScopedExecutionRevoked) || errors.Is(err, tunnel.ErrRouteAuthorityChanged) || errors.Is(err, tunnel.ErrRouteAuthorityUnknown)
			mu.Unlock()
		}
		return conn, err
	}
	remaining := time.Until(time.UnixMilli(job.request.DeadlineUnixMS))
	if remaining < 100*time.Millisecond {
		finish("rejected", "deadline_elapsed", nil)
		return
	}
	results, err := ledger.engine.Verify(job.ctx, targetverify.Request{Target: job.request.Target, Paths: paths, Timeout: remaining, HTTP: job.request.HTTP}, dial, manual.current)
	// The engine's generic net.Conn port cannot classify native authority
	// errors. Preserve this actual private dial error as unknown allocation
	// authority rather than treating a later-recovered read as path failure.
	mu.Lock()
	for i := range results {
		if guardDenied[results[i].Path] {
			for j, layer := range results[i].Layers {
				if layer.Name == "adapter" && layer.Outcome == "failed" && layer.Failure == "transport_failed" {
					results[i].Layers[j].Outcome, results[i].Layers[j].Failure = "unknown", "native_authority_unavailable"
				}
			}
		}
	}
	mu.Unlock()
	operations.Lock()
	job.receipt.RuleFingerprint, job.receipt.OriginalAdapter, job.receipt.ConstraintClass = manual.prepared.facts.Rule.RuleFingerprint, manual.prepared.facts.Rule.OriginalAdapter, "scoped"
	for _, result := range results {
		mu.Lock()
		chain := append([]string{}, chains[result.Path]...)
		mu.Unlock()
		root := ""
		for _, candidate := range manual.prepared.facts.Candidates {
			if candidate.CandidateReference == result.Path {
				root = candidate.RootName
			}
		}
		job.receipt.Results = append(job.receipt.Results, targetVerificationResult{Result: result, ActualAdapter: root, ActualChain: chain})
	}
	operations.Unlock()
	for ledger.engine.InFlightCalls() > 0 {
		operations.Lock()
		job.receipt.ReasonCode, job.receipt.NativeCallsPending = "cleanup_pending", true
		operations.Unlock()
		time.Sleep(25 * time.Millisecond)
	}
	if !manual.current() {
		revoked.Store(true)
		finish("cancelled", "context_changed", nil)
		return
	}
	if err != nil {
		finish("rejected", manualTargetError(err), nil)
		return
	}
	finish("completed", "checks_finished", completedNativeScopedComparison(ledger, job, results, chains))
}

type nativeTemporaryScopedComparison struct {
	ledger             *targetVerificationLedger
	manual             *nativeScopedTargetManualAuthorization
	facts              appservice.RuntimeTemporaryTargetScopedComparisonFacts
	verified, deadline time.Time
}

func (*nativeTemporaryScopedComparison) MarshalJSON() ([]byte, error) {
	return nil, appservice.ErrRuntimeTemporaryTargetRouteObservation
}
func (*nativeTemporaryScopedComparison) UnmarshalJSON([]byte) error {
	return appservice.ErrRuntimeTemporaryTargetRouteObservation
}

func completedNativeScopedComparison(ledger *targetVerificationLedger, job *targetVerificationJob, results []targetverify.Result, chains map[string][]string) *nativeTemporaryScopedComparison {
	a := job.scopedManual
	if a == nil || len(results) != 2 || !results[0].ContextValid || !results[1].ContextValid ||
		results[0].Path != a.prepared.facts.OriginalCandidateReference || results[1].Path != job.request.ScopedSelectedCandidateReference ||
		len(results[0].Layers) == 0 || results[0].Layers[len(results[0].Layers)-1].Outcome != "failed" ||
		len(results[1].Layers) < 2 || results[1].CertificateSHA256 == "" ||
		!reflect.DeepEqual(chains[results[1].Path], a.selected.NativeChainMetadata().AdapterChain) {
		return nil
	}
	for i, layer := range results[1].Layers {
		if i > 2 || layer != (routing.TargetVerificationLayer{Name: []string{"adapter", "tls", "http"}[i], Outcome: []string{"returned_connection", "verified", "verified"}[i]}) {
			return nil
		}
	}
	if job.request.HTTP != nil && (!results[1].BodyComplete || results[1].BodySHA256 != job.request.HTTP.BodySHA256) {
		return nil
	}
	p, b := a.prepared.facts, a.prepared.grant.Binding()
	verifiedAt := time.Now()
	verified := verifiedAt.UnixMilli()
	// Mint only while the original independently admitted work is current.
	// The completed fact gets its own reading lifetime; none of these original
	// observation/DNS/actor times is rewritten or renewed.
	if verified < job.receipt.StartedUnixNS/1_000_000 || verified >= p.ValidUntilUnixMS ||
		verified >= p.ObservationValidUntilUnixMS || verified >= job.request.DeadlineUnixMS || !a.current() {
		return nil
	}
	f := appservice.RuntimeTemporaryTargetScopedComparisonFacts{ComparisonReference: job.request.Ticket.VerificationID, ManualAuthorizationReference: a.reference,
		ObservationReference: p.ObservationReference, AttemptReference: p.Observation.AttemptReference, GrantRecordID: b.RecordID,
		GrantRecordSHA256: b.RecordSHA256, GrantSlotRevision: b.SlotRevision, Publication: p.Publication, Target: job.request.Target, Rule: p.Rule,
		NetworkContextID: p.NetworkContextID, DNSContextID: p.DNSContextID, OriginalCandidateReference: p.OriginalCandidateReference,
		SelectedCandidateReference: job.request.ScopedSelectedCandidateReference, DestinationIP: p.Observation.DestinationIP,
		Original: results[0], Selected: results[1], HTTP: job.request.HTTP, StartedAtUnixMS: job.receipt.StartedUnixNS / 1_000_000,
		VerifiedAtUnixMS: verified, ValidUntilUnixMS: verified + 120_000}
	var err error
	f.IdentitySHA256, err = appservice.RuntimeTemporaryTargetScopedComparisonIdentity(f)
	if err != nil || f.ValidUntilUnixMS <= verified {
		return nil
	}
	return &nativeTemporaryScopedComparison{ledger: ledger, manual: a, facts: f, verified: verifiedAt, deadline: verifiedAt.Add(120 * time.Second)}
}

// operations is held. This authenticates retained completed source custody,
// never an allocation permit or the expired observation/read-capture lease.
func (w *nativeTemporaryScopedComparison) sourceCurrentLocked(now int64) bool {
	if w == nil || w.manual == nil || w.manual.job == nil || w.manual.prepared == nil {
		return false
	}
	a, p := w.manual, w.manual.prepared
	job := a.job
	if p.permit == nil || p.observed == nil || p.observed.native == nil || p.observed.owner == nil || p.observed.dns == nil || p.attempt == nil ||
		now < w.facts.VerifiedAtUnixMS || job.scopedManual != a || job.scopedComparison != w ||
		job.receipt.Disposition != "completed" || job.receipt.ReasonCode != "checks_finished" || job.receipt.NativeCallsPending ||
		job.receipt.DNSExchanges != 0 || job.receipt.ComparisonIdentitySHA256 != w.facts.IdentitySHA256 ||
		p.observed.owner != currentRouteAuthorityOwner.Load() || !p.observed.owner.currentLocked() || p.observed.dns != dnsCapture || p.observed.dns.revoked.Load() ||
		dnsCapture != job.capture || dnsCapture.source != job.request.Ticket.Source || !targetComparisonMapperCurrent(job) ||
		p.observed.owner.RuntimeToken != dnsRuntimeToken || p.observed.owner.ArtifactSHA256 != dnsLoadedArtifactSHA256 ||
		!ruleauthority.IsCurrent(p.permit.facts.Source) || p.observed.native.SettledTCPAttempt() != p.attempt ||
		a.original != p.branches[w.facts.OriginalCandidateReference] || a.selected != p.branches[w.facts.SelectedCandidateReference] ||
		!p.attempt.NativeSourceCurrent() || !p.attempt.NativeChainCurrent() {
		return false
	}
	address, public := routing.PublicTargetAddress(w.facts.DestinationIP)
	if !public || job.isFakeIP(address) || w.facts.Target != p.facts.Target.Identity || w.facts.Publication != p.facts.Publication ||
		w.facts.ObservationReference != p.facts.ObservationReference || w.facts.AttemptReference != p.facts.Observation.AttemptReference {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), tunnel.MaxRouteScopedValidationDuration)
	defer cancel()
	return a.original != nil && a.selected != nil && a.original.ReadObservationSource(ctx) == nil && a.selected.ReadObservationSource(ctx) == nil
}

func (w *nativeTemporaryScopedComparison) currentLocked(now int64) bool {
	if w == nil || w.manual == nil {
		return false
	}
	job := w.manual.job
	current := time.Now()
	return job != nil && !current.Before(w.verified) && current.Before(w.deadline) && targetVerifications == w.ledger && w.ledger.jobs[w.facts.ComparisonReference] == job &&
		w.ledger.active != job && job.receipt.Disposition == "completed" && job.receipt.ReasonCode == "checks_finished" && !job.receipt.NativeCallsPending &&
		job.receipt.DNSExchanges == 0 && job.receipt.ComparisonIdentitySHA256 == w.facts.IdentitySHA256 && now >= w.facts.VerifiedAtUnixMS && now < w.facts.ValidUntilUnixMS &&
		now < job.retainUntil && w.sourceCurrentLocked(now)
}

// NativeCurrent may run below Core's mutex. It reads only completed native
// custody: no grant callback, new preparation, DNS request, probe or selection.
func (w *nativeTemporaryScopedComparison) NativeCurrent() bool {
	if !operations.TryLock() {
		return false
	}
	defer operations.Unlock()
	return w.currentLocked(time.Now().UnixMilli())
}

func (w *nativeTemporaryScopedComparison) Facts() appservice.RuntimeTemporaryTargetScopedComparisonFacts {
	if w == nil {
		return appservice.RuntimeTemporaryTargetScopedComparisonFacts{}
	}
	f := w.facts
	if f.Rule.Dependencies != nil {
		f.Rule.Dependencies = append([]routing.RouteCatalogDependency{}, f.Rule.Dependencies...)
	}
	f.Original.Layers = append([]routing.TargetVerificationLayer(nil), f.Original.Layers...)
	f.Selected.Layers = append([]routing.TargetVerificationLayer(nil), f.Selected.Layers...)
	if f.HTTP != nil {
		contract := *f.HTTP
		f.HTTP = &contract
	}
	return f
}

// PUBLIC ticket.verification_id is the only lookup key. This reads a completed
// job in the existing ledger; identities and caller DTOs cannot create proof.
func ReadRuntimeTemporaryTargetScopedComparison(ctx context.Context, reference string) (appservice.RuntimeTemporaryTargetScopedComparisonWitness, error) {
	if ctx == nil || ctx.Err() != nil || !dnsRecoveryIDPattern.MatchString(reference) || !operations.TryLock() {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteObservation
	}
	job := targetVerifications.jobs[reference]
	var witness *nativeTemporaryScopedComparison
	if job != nil {
		witness = job.scopedComparison
	}
	operations.Unlock()
	if witness == nil || !witness.NativeCurrent() || ctx.Err() != nil {
		return nil, appservice.ErrRuntimeTemporaryTargetRouteSource
	}
	return witness, nil
}

var _ appservice.RuntimeTemporaryTargetScopedComparisonWitness = (*nativeTemporaryScopedComparison)(nil)
