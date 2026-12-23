package appservice

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

var ErrRuntimeEnhancementExecution = errors.New("enhancement execution: current committed scoped authority is unavailable")

const runtimeEnhancementExecutionCheckBudget = 25 * time.Millisecond

type runtimeEnhancementSourceWaitKey struct{}

// RuntimeEnhancementSourceWaitDeadline separates lock contention from
// verification of already assigned TCP connections. Native owns the whole
// guard. Every source shares the first 25 ms for waiting; a runnable reader
// must verify all live facts before the original TCP setup deadline.
// This optional facet conveys timing only, never a capability or a verdict.
func RuntimeEnhancementSourceWaitDeadline(ctx context.Context) (time.Time, bool) {
	guard, ok := ctx.(interface{ RouteScopedTCPGuardStart() time.Time })
	if !ok {
		return time.Time{}, false
	}
	started := guard.RouteScopedTCPGuardStart()
	until, bounded := ctx.Deadline()
	if !bounded || started.IsZero() || started.After(time.Now()) || until.Sub(started) > 5*time.Second {
		return time.Time{}, false
	}
	waitUntil := started.Add(runtimeEnhancementExecutionCheckBudget)
	if until.Before(waitUntil) {
		waitUntil = until
	}
	return waitUntil, true
}

// RuntimeEnhancementExecutionSourceWaitContext marks only an already bounded
// caller's permission to wait for a source lock. It grants no source authority.
// Ordinary Current's internally created deadline must remain a one-shot read.
func RuntimeEnhancementExecutionSourceWaitContext(ctx context.Context) context.Context {
	if ctx == nil {
		return nil
	}
	if _, bounded := ctx.Deadline(); !bounded {
		return ctx
	}
	if _, shared := RuntimeEnhancementSourceWaitDeadline(ctx); shared {
		return ctx
	}
	if allowed, _ := ctx.Value(runtimeEnhancementSourceWaitKey{}).(bool); allowed {
		return ctx
	}
	return context.WithValue(ctx, runtimeEnhancementSourceWaitKey{}, true)
}

// A synchronous check can borrow an already tighter caller deadline.
// Avoid registering another cancellable child on every nested source read.
// The outer allocation and each independent operation still own cancellation.
// Waiting permission is decided separately, before imposing an internal cap.
func enhancementCheckContext(parent context.Context) (context.Context, context.CancelFunc) {
	if until, bounded := parent.Deadline(); bounded && time.Until(until) <= runtimeEnhancementExecutionCheckBudget {
		return parent, func() {}
	}
	if _, shared := RuntimeEnhancementSourceWaitDeadline(parent); shared {
		return parent, func() {}
	}
	return context.WithTimeout(parent, runtimeEnhancementExecutionCheckBudget)
}

func RuntimeEnhancementExecutionSourceMayWait(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	_, bounded := ctx.Deadline()
	if until, shared := RuntimeEnhancementSourceWaitDeadline(ctx); shared {
		return time.Now().Before(until)
	}
	allowed, _ := ctx.Value(runtimeEnhancementSourceWaitKey{}).(bool)
	return bounded && allowed
}

// This is an exact reference to one native metadata window, not a capability.
// In particular a new read slot cannot extend or revive an existing lease.
type RuntimeEnhancementExecutionSourceReference struct {
	CatalogCaptureID string
	CaptureID        string
	Publication      RuntimeCatalogPublication
	IssuedAtUnixMS   int64
	ValidUntilUnixMS int64
}

// Only the trusted in-process composition may implement this facet. Checks
// must be bounded, nonblocking and pure memory: no page reads, graph traversal,
// refresh, disk, network or platform calls. Contention is reported as a context
// deadline, not as a source mismatch. A successful check is only a current
// fence check, not an atomic transaction with a later outbound socket.
type RuntimeEnhancementExecutionSourceValidator interface {
	ValidateRuntimeEnhancementExecutionSource(context.Context, RuntimeEnhancementExecutionSourceReference) error
}

// Established transport observation has no right to allocate another socket.
// Its trusted source reader checks actual owner/artifact/network/native source
// without renewing the short-lived metadata capture used for new allocations.
type RuntimeEnhancementObservationSourceValidator interface {
	ValidateRuntimeEnhancementObservationSource(context.Context, RuntimeEnhancementExecutionSourceReference) error
}

func (l *RuntimeEnhancementExecutionLease) ObservationCurrent() bool {
	return l.ObservationCurrentWithContext(context.Background())
}

// Explicit preallocation callers may share their remaining check budget.
// Ordinary observations carry no wait intent and keep one TryLock semantics.
func (l *RuntimeEnhancementExecutionLease) ObservationCurrentWithContext(parent context.Context) bool {
	if parent == nil || parent.Err() != nil {
		return false
	}
	parent = RuntimeEnhancementExecutionSourceWaitContext(parent)
	if l == nil || l.private == nil || l.private.observationRetired.Load() {
		return false
	}
	p := l.private
	v, ok := p.validator.(RuntimeEnhancementObservationSourceValidator)
	if !ok || p.store == nil || p.store.runtimeAuthority == nil || p.clock == nil {
		return false
	}
	reject := func() bool { p.observationRetired.Store(true); return false }
	floor := p.store.runtimeAuthority.clockFloor.Load()
	head, available := readRuntimeEnhancementAuthority(p.store)
	if !available {
		return false
	}
	if head.durabilityUncertain && head.runtimeOnlyUncertainty {
		return false
	}
	if p.clockIncarnation != head.clockEpoch {
		return reject()
	}
	now := p.clock()
	if now.UnixMilli() < floor {
		poisonRuntimeEnhancementAuthorityClock(p.store)
		return reject()
	}
	if now.Before(p.issued) {
		return reject()
	}
	if !runtimeEnhancementObservationHeadCurrent(p, head, now) {
		return reject()
	}
	ctx, cancel := enhancementCheckContext(parent)
	defer cancel()
	if err := v.ValidateRuntimeEnhancementObservationSource(ctx, p.source); err != nil || ctx.Err() != nil {
		if ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return false
		}
		return reject()
	}
	after := p.clock()
	if after.Before(now) {
		poisonRuntimeEnhancementAuthorityClock(p.store)
		return reject()
	}
	latest, available := readRuntimeEnhancementAuthority(p.store)
	if !available {
		return false
	}
	if latest.durabilityUncertain && latest.runtimeOnlyUncertainty {
		return false
	}
	if !runtimeEnhancementObservationHeadCurrent(p, latest, after) {
		return reject()
	}
	if !runtimeEnhancementAuthorityRaiseClock(p.store.runtimeAuthority, after.UnixMilli()) {
		return false
	}
	final, available := readRuntimeEnhancementAuthority(p.store)
	if available && final.durabilityUncertain && final.runtimeOnlyUncertainty {
		return false
	}
	return available && runtimeEnhancementObservationHeadCurrent(p, final, after) && !p.observationRetired.Load()
}

// A lease is opaque process-local authority for precisely the reviewed scope.
// It does not itself select a route, widen a shared template, attest to a target
// match, authorize probing/hedging, or supply native adapter references. The
// native consumer must still independently enforce the actual occurrence,
// retained branch identities, direction and current network/DNS fences before
// each allocation (including delayed attempts and UDP).
//
// All fields are private and copied leases share the same retirement state.
// JSON cannot export or reconstruct this authority; Binding is metadata only.
type RuntimeEnhancementExecutionLease struct {
	private *runtimeEnhancementExecutionLease
}

type runtimeEnhancementExecutionLease struct {
	store              *stateStore
	catalog            *runtimeCatalogAccepted
	anchor             enhancementGrantCommittedAnchor
	version            model.StateVersion
	lastGeneration     atomic.Uint64
	clockIncarnation   uint64
	collectionEpoch    uint64
	slotEpoch          uint64
	binding            RuntimeEnhancementBinding
	source             RuntimeEnhancementExecutionSourceReference
	validator          RuntimeEnhancementExecutionSourceValidator
	clock              func() time.Time
	issued             time.Time
	deadline           time.Time
	retired            atomic.Bool
	observationRetired atomic.Bool
}

func (RuntimeEnhancementExecutionLease) MarshalJSON() ([]byte, error) {
	return nil, ErrRuntimeEnhancementExecution
}

func (*RuntimeEnhancementExecutionLease) UnmarshalJSON([]byte) error {
	return ErrRuntimeEnhancementExecution
}

// Binding is a detached display/composition copy. Possession of it cannot
// reproduce a lease and a copy remains metadata even after this lease retires.
func (l *RuntimeEnhancementExecutionLease) Binding() RuntimeEnhancementBinding {
	if l == nil || l.private == nil {
		return RuntimeEnhancementBinding{}
	}
	return cloneRuntimeEnhancementBinding(l.private.binding)
}

func cloneRuntimeEnhancementBinding(b RuntimeEnhancementBinding) RuntimeEnhancementBinding {
	r := cloneEnhancementGrantRecord(model.EnhancementGrantRecord{Scope: b.Scope, Permissions: b.Permissions})
	b.Scope, b.Permissions = r.Scope, r.Permissions
	b.Roots = cloneStateSlice(b.Roots)
	return b
}

// Current is a bounded synchronous pre-allocation committed-head fence check.
// Pending authority mutation or native-source contention fails closed without
// consuming otherwise valid authority. Unrelated Core work is not a dependency.
// A verified mismatch/expiry permanently retires this exact lease.
// Setup-context cancellation is never attached to the lease's lifetime.
func (l *RuntimeEnhancementExecutionLease) Current() bool {
	return l.CurrentWithContext(context.Background())
}

// CurrentWithContext retains the existing Core budget and every authority
// recheck, while inheriting the original Native caller's earlier cancellation.
func (l *RuntimeEnhancementExecutionLease) CurrentWithContext(parent context.Context) bool {
	return l.currentWithContextReason(parent, nil)
}

// CurrentWithContextAndReason reports only the branch of this same original
// check. It does not recheck authority, sample another clock, or prove expiry.
func (l *RuntimeEnhancementExecutionLease) CurrentWithContextAndReason(parent context.Context) (bool, string) {
	reason := ""
	current := l.currentWithContextReason(parent, &reason)
	return current, reason
}

func (l *RuntimeEnhancementExecutionLease) currentWithContextReason(parent context.Context, reason *string) bool {
	declined := func(stage string) bool {
		if reason != nil {
			*reason = stage
		}
		return false
	}
	if parent == nil || parent.Err() != nil {
		return declined("lease_parent_context")
	}
	parent = RuntimeEnhancementExecutionSourceWaitContext(parent)
	if l == nil || l.private == nil {
		return declined("lease_missing")
	}
	p := l.private
	if p.retired.Load() || p.store == nil || p.store.runtimeAuthority == nil || p.validator == nil || p.clock == nil {
		return declined("lease_state_or_facet")
	}
	generationFloor := p.lastGeneration.Load()
	floor := p.store.runtimeAuthority.clockFloor.Load()
	head, available := readRuntimeEnhancementAuthority(p.store)
	if !available {
		return declined("lease_initial_head_unavailable")
	}
	if head.durabilityUncertain && head.runtimeOnlyUncertainty {
		return declined("lease_initial_runtime_uncertainty")
	}
	if p.clockIncarnation != head.clockEpoch {
		p.retired.Store(true)
		return declined("lease_clock_incarnation")
	}
	if head.version.Generation < generationFloor {
		p.retired.Store(true)
		return declined("lease_initial_generation")
	}
	ctx, cancel := enhancementCheckContext(parent)
	defer cancel()
	reject := func(stage string) bool {
		p.retired.Store(true)
		return declined(stage)
	}
	now := p.clock()
	if now.UnixMilli() < floor || now.UnixMilli() < head.grantClock {
		poisonRuntimeEnhancementAuthorityClock(p.store)
		return reject("lease_initial_clock_floor")
	}
	if !runtimeEnhancementExecutionHeadCurrent(p, head, now) {
		return reject("lease_initial_head_current")
	}
	if ctx.Err() != nil {
		return declined("lease_before_validator_context")
	}
	if err := p.validator.ValidateRuntimeEnhancementExecutionSource(ctx, p.source); err != nil {
		if ctx.Err() == nil && errors.Is(err, errRuntimeEnhancementSourceBusy) && !errors.Is(err, context.Canceled) {
			return declined("lease_validator_busy")
		}
		if ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return declined("lease_validator_context_or_cancellation")
		}
		return reject("lease_validator_source")
	}
	after := p.clock()
	if after.Before(now) {
		poisonRuntimeEnhancementAuthorityClock(p.store)
		return reject("lease_after_clock_rollback")
	}
	latest, available := readRuntimeEnhancementAuthority(p.store)
	if !available {
		return declined("lease_latest_head_unavailable")
	}
	if latest.durabilityUncertain && latest.runtimeOnlyUncertainty {
		return declined("lease_latest_runtime_uncertainty")
	}
	if latest.version.Generation < generationFloor {
		return reject("lease_latest_generation")
	}
	if !runtimeEnhancementExecutionHeadCurrent(p, latest, after) {
		return reject("lease_latest_head_current")
	}
	if !runtimeEnhancementAuthorityRaiseClock(p.store.runtimeAuthority, after.UnixMilli()) || !runtimeEnhancementRaiseGeneration(&p.lastGeneration, latest.version.Generation) {
		return declined("lease_publish_clock_or_generation")
	}
	final, available := readRuntimeEnhancementAuthority(p.store)
	if available && final.durabilityUncertain && final.runtimeOnlyUncertainty {
		return declined("lease_final_runtime_uncertainty")
	}
	if available && final.version.Generation < generationFloor {
		return reject("lease_final_generation")
	}
	if !available {
		return declined("lease_final_head_unavailable")
	}
	if !runtimeEnhancementExecutionHeadCurrent(p, final, after) {
		return declined("lease_final_head_current")
	}
	if ctx.Err() != nil {
		return declined("lease_final_context")
	}
	if p.retired.Load() {
		return declined("lease_final_retired")
	}
	return true
}

func runtimeEnhancementRaiseGeneration(floor *atomic.Uint64, generation uint64) bool {
	for attempt := 0; attempt < 16; attempt++ {
		previous := floor.Load()
		if generation < previous {
			return true // A different valid reader may have advanced after our sample.
		}
		if generation == previous || floor.CompareAndSwap(previous, generation) {
			return true
		}
	}
	return false
}

func runtimeEnhancementExecutionHeadCurrent(p *runtimeEnhancementExecutionLease, h *runtimeEnhancementAuthorityHead, now time.Time) bool {
	if h == nil || !h.shapeValid || p.clockIncarnation != h.clockEpoch || !runtimeEnhancementExecutionTimeCurrent(p, now) || h.lifecycle != stateLifecycleOpen || h.durabilityUncertain || !h.grantExists || h.slotCount > maxEnhancementGrantCurrent+maxEnhancementGrantTerminal {
		return false
	}
	anchor, ok := h.anchors[p.binding.RecordID]
	if !ok || h.version.Lineage != p.version.Lineage || h.grantEpoch != p.collectionEpoch || !runtimeEnhancementExecutionAnchorMatches(anchor, p.anchor) {
		return false
	}
	slot, ok := h.slots[p.binding.RecordID]
	if !ok || slot.scopeHash != anchor.ScopeSHA256 || slot.slotRevision != p.slotEpoch || slot.recordRevision != anchor.RecordRevision || slot.recordIdentity != anchor.RecordSHA256 ||
		slot.source.ProfileID != anchor.ProfileID || slot.source.ContentSHA256 != anchor.ContentSHA256 || slot.source.ConfigurationRevision != anchor.ConfigurationRevision || slot.expires != 0 && now.UnixMilli() >= slot.expires {
		return false
	}
	profile, ok := h.profiles[anchor.ProfileID]
	return ok && profile.profilePresent && profile.referenceHash == anchor.ContentSHA256 && profile.contentHash == anchor.ContentSHA256 && h.catalog != nil && h.catalog == p.catalog && h.catalogCaptureID == p.source.CatalogCaptureID && h.publication == p.source.Publication && h.catalogIdentity == p.binding.CatalogIdentitySHA256
}

func runtimeEnhancementObservationHeadCurrent(p *runtimeEnhancementExecutionLease, h *runtimeEnhancementAuthorityHead, now time.Time) bool {
	if h == nil || !h.shapeValid || p.clockIncarnation != h.clockEpoch || h.lifecycle != stateLifecycleOpen || h.durabilityUncertain || !h.grantExists || h.grantEpoch != p.collectionEpoch || h.version.Lineage != p.version.Lineage {
		return false
	}
	anchor, ok := h.anchors[p.binding.RecordID]
	if !ok || !runtimeEnhancementExecutionAnchorMatches(anchor, p.anchor) {
		return false
	}
	slot, ok := h.slots[p.binding.RecordID]
	if !ok || slot.slotRevision != p.slotEpoch || slot.recordIdentity != anchor.RecordSHA256 || slot.recordRevision != anchor.RecordRevision || slot.expires != 0 && now.UnixMilli() >= slot.expires {
		return false
	}
	profile, ok := h.profiles[anchor.ProfileID]
	return ok && profile.profilePresent && profile.contentHash == anchor.ContentSHA256 && profile.referenceHash == anchor.ContentSHA256 && h.catalog != nil && h.publication == p.binding.Publication && h.catalogIdentity == p.binding.CatalogIdentitySHA256
}

// Caller holds the Core lock. This is deliberately scalar/compact and shared
// by single-scope and coherent-collection checks, never full Prepare validation.
func runtimeEnhancementExecutionCoreCurrentLocked(p *runtimeEnhancementExecutionLease, now time.Time) bool {
	store := p.store
	if store == nil || store.runtimeAuthority == nil {
		return false
	}
	return runtimeEnhancementExecutionCoreCurrentWithFloorLocked(p, now, store.enhancementRuntimeClockUnixMS, store.runtimeAuthority.clockEpoch.Load())
}

func runtimeEnhancementExecutionCoreCurrentWithFloorLocked(p *runtimeEnhancementExecutionLease, now time.Time, observedFloor int64, observedEpoch uint64) bool {
	store := p.store
	if store == nil || store.runtimeAuthority == nil {
		return false
	}
	reconcileRuntimeEnhancementAuthorityPoisonLocked(store)
	if observedEpoch != store.runtimeAuthority.clockEpoch.Load() || p.clockIncarnation != store.runtimeAuthority.clockEpoch.Load() {
		return false
	}
	// The caller sampled now before entering this helper. A hot reader may
	// legitimately advance the atomic floor afterwards; only the original
	// mutex-protected control floor and grant floor prove this sample rolled back.
	if now.UnixMilli() < observedFloor ||
		store.state.EnhancementGrants != nil && now.UnixMilli() < store.state.EnhancementGrants.ClockUnixMS {
		poisonRuntimeEnhancementAuthorityClock(store)
		store.enhancementGrantCommitted = nil // Same permanent clock fence as Prepare.
		publishRuntimeEnhancementAuthorityLocked(store)
		return false
	}
	if !runtimeEnhancementExecutionTimeCurrent(p, now) || store.lifecycle != stateLifecycleOpen || store.durabilityUncertain ||
		store.state.EnhancementGrants == nil || len(store.state.EnhancementGrants.Slots) > maxEnhancementGrantCurrent+maxEnhancementGrantTerminal {
		return false
	}
	store.enhancementRuntimeClockUnixMS = now.UnixMilli()
	if !syncRuntimeEnhancementAuthorityClockLocked(store) {
		return false
	}
	anchor, ok := store.enhancementGrantCommitted[p.binding.RecordID]
	// Editable configuration transitions independently advance the grant
	// collection epoch and suspend active slots in the business mutation lane.
	// Runtime telemetry only advances Core generation; it is not revocation.
	// Preserve lineage and observed monotonic generation without hot hashing.
	version := store.versionLocked()
	if !ok || version.Lineage != p.version.Lineage || version.Generation < p.lastGeneration.Load() || store.state.EnhancementGrants.Epoch != p.collectionEpoch ||
		!runtimeEnhancementExecutionAnchorMatches(anchor, p.anchor) {
		return false
	}
	slot, ok := enhancementRuntimeSlotLocked(store, anchor.ProfileID, anchor.RecordID)
	if !ok || slot.ScopeSHA256 != anchor.ScopeSHA256 || slot.Revision != p.slotEpoch ||
		slot.Record.Revision != anchor.RecordRevision || slot.Record.IdentitySHA256 != anchor.RecordSHA256 ||
		slot.Record.Source.ProfileID != anchor.ProfileID || slot.Record.Source.ContentSHA256 != anchor.ContentSHA256 ||
		slot.Record.Source.ConfigurationRevision != anchor.ConfigurationRevision ||
		slot.Record.ExpiresAtUnixMS != 0 && now.UnixMilli() >= slot.Record.ExpiresAtUnixMS {
		return false
	}
	profile, ok := store.state.Profiles[anchor.ProfileID]
	if !ok || profile.Profile == nil || profile.ContentRef.ContentSHA256 != anchor.ContentSHA256 || profile.Profile.ContentSHA256 != anchor.ContentSHA256 {
		return false
	}
	accepted := store.runtimeCatalogAccepted
	if accepted == nil || accepted != p.catalog || accepted.CaptureID != p.source.CatalogCaptureID || accepted.Publication != p.source.Publication ||
		accepted.Catalog.IdentitySHA256 != p.binding.CatalogIdentitySHA256 {
		return false
	}
	return true
}

func runtimeEnhancementExecutionAnchorMatches(a, b enhancementGrantCommittedAnchor) bool {
	if len(a.Roots) > maxEnhancementRuntimeRoots || len(b.Roots) > maxEnhancementRuntimeRoots {
		return false
	}
	return a.ProfileID == b.ProfileID && a.RecordID == b.RecordID && a.RecordSHA256 == b.RecordSHA256 && a.ScopeSHA256 == b.ScopeSHA256 &&
		a.Lineage == b.Lineage && a.ConfigurationRevision == b.ConfigurationRevision && a.ContentSHA256 == b.ContentSHA256 &&
		a.SlotRevision == b.SlotRevision && a.CatalogIdentitySHA256 == b.CatalogIdentitySHA256 && a.RecordRevision == b.RecordRevision &&
		a.Publication == b.Publication && a.NativeRuleSHA256 == b.NativeRuleSHA256 && a.TerminalValidated == b.TerminalValidated &&
		a.ResumedConsent == b.ResumedConsent && slices.Equal(a.Roots, b.Roots)
}

func runtimeEnhancementExecutionTimeCurrent(p *runtimeEnhancementExecutionLease, now time.Time) bool {
	return !now.Before(p.issued) && now.UnixMilli() >= p.binding.IssuedAtUnixMS &&
		now.Before(p.deadline) && now.UnixMilli() < p.binding.ValidUntilUnixMS
}

// Issue alone mints the opaque lease after the same locked committed-anchor
// checks as Prepare. Neither a public Binding DTO, restored desired active
// state nor terminal journal replay can enter this private constructor.
func (s *Service) IssueRuntimeEnhancementExecution(ctx context.Context, req RuntimeEnhancementBindingRequest) (*RuntimeEnhancementExecutionLease, error) {
	return s.issueRuntimeEnhancementExecution(ctx, req, time.Now)
}

func (s *Service) issueRuntimeEnhancementExecution(ctx context.Context, req RuntimeEnhancementBindingRequest, clock func() time.Time) (*RuntimeEnhancementExecutionLease, error) {
	return s.issueRuntimeEnhancementExecutionForWindow(ctx, req, clock, 0)
}

func (s *Service) issueRuntimeEnhancementExecutionForWindow(ctx context.Context, req RuntimeEnhancementBindingRequest, clock func() time.Time, newReviewLead time.Duration) (*RuntimeEnhancementExecutionLease, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !runtimeCatalogBoundedText(req.ProfileID, 256) || !runtimeCatalogBoundedText(req.RecordID, 128) ||
		req.ExpectedStateVersion.ValidateCommitted() != nil || !validConfigurationRevision(req.ExpectedConfigurationRevision) ||
		!validConfigurationRevision(req.CatalogIdentitySHA256) {
		return nil, ErrRuntimeEnhancementBinding
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	binding, err := prepareRuntimeEnhancementBindingLocked(ctx, store, req, clock, newReviewLead)
	if err != nil {
		return nil, err
	}
	if !enhancementReviewScopeSupported(binding.Scope) {
		return nil, ErrRuntimeEnhancementExecution // No target match may be invented.
	}
	accepted := store.runtimeCatalogAccepted
	if accepted == nil {
		return nil, ErrRuntimeEnhancementExecution
	}
	validator, ok := accepted.Reader.(RuntimeEnhancementExecutionSourceValidator)
	if !ok {
		return nil, ErrRuntimeEnhancementExecution
	}
	reference := RuntimeEnhancementExecutionSourceReference{CatalogCaptureID: binding.CatalogCaptureID, CaptureID: binding.CaptureID,
		Publication: binding.Publication, IssuedAtUnixMS: binding.IssuedAtUnixMS, ValidUntilUnixMS: binding.ValidUntilUnixMS}
	if err := validator.ValidateRuntimeEnhancementExecutionSource(ctx, reference); err != nil {
		if ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}
		// Slot retirement/expiry may race the final metadata check. It rejects
		// this issuance, not the successful commit's continuity anchor. A new
		// control-lane Prepare independently consumes any changed parent source.
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	anchor, ok := store.enhancementGrantCommitted[req.RecordID]
	slot, current := enhancementRuntimeAnchorCurrentLocked(store, anchor)
	beforeFloor := runtimeEnhancementAuthorityClockFloorLocked(store)
	now := clock()
	if now.UnixMilli() < beforeFloor || now.Before(anchor.TerminalValidated) {
		store.enhancementGrantCommitted = nil
		return nil, ErrRuntimeEnhancementExecution
	}
	if !ok || !current ||
		now.UnixMilli() < binding.IssuedAtUnixMS || now.UnixMilli() >= binding.ValidUntilUnixMS ||
		enhancementGrantCollectionRevision(store.state.EnhancementGrants, store.version.Lineage) != binding.CollectionRevision {
		return nil, ErrRuntimeEnhancementExecution
	}
	// Clamp executable metadata to record expiry without altering the exact
	// native reference, which must retain its original read-slot hard deadline.
	if expiry := slot.Record.ExpiresAtUnixMS; expiry != 0 && expiry < binding.ValidUntilUnixMS {
		binding.ValidUntilUnixMS = expiry
	}
	if now.UnixMilli() >= binding.ValidUntilUnixMS {
		return nil, ErrRuntimeEnhancementExecution
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	store.enhancementRuntimeClockUnixMS = now.UnixMilli()
	publishRuntimeEnhancementAuthorityLocked(store)
	head, available := readRuntimeEnhancementAuthority(store)
	if !available || head.catalog != accepted {
		return nil, ErrRuntimeEnhancementExecution
	}
	return issueBoundLease(store, head, validator, reference, binding, anchor, slot.Revision, now, clock)
}

// A validated binding and its independent, original committed anchor are
// joined to the final published head. The binding is already detached and
// owned by this call. Public accessors still return private copies.
func issueBoundLease(store *stateStore, head *runtimeEnhancementAuthorityHead, validator RuntimeEnhancementExecutionSourceValidator,
	reference RuntimeEnhancementExecutionSourceReference, binding RuntimeEnhancementBinding, anchor enhancementGrantCommittedAnchor, slotEpoch uint64,
	now time.Time, clock func() time.Time) (*RuntimeEnhancementExecutionLease, error) {
	anchor.Roots = append([]RuntimeEnhancementRootBinding{}, anchor.Roots...)
	private := &runtimeEnhancementExecutionLease{store: store, catalog: head.catalog, anchor: anchor,
		version: store.versionLocked(), collectionEpoch: store.state.EnhancementGrants.Epoch, slotEpoch: slotEpoch, clockIncarnation: head.clockEpoch,
		binding: binding, source: reference, validator: validator, clock: clock, issued: now,
		deadline: now.Add(time.Duration(binding.ValidUntilUnixMS-now.UnixMilli()) * time.Millisecond)}
	if !runtimeEnhancementExecutionHeadCurrent(private, head, now) {
		return nil, ErrRuntimeEnhancementExecution
	}
	private.lastGeneration.Store(store.versionLocked().Generation)
	return &RuntimeEnhancementExecutionLease{private: private}, nil
}
