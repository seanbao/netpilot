package appservice

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"sync/atomic"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

const runtimeEnhancementCollectionBudget = 2 * time.Second

// ErrRuntimeEnhancementCollectionStateAdvanced signals a lost preparation CAS
// before any lease was issued. The caller must plan again from a fresh read.
var ErrRuntimeEnhancementCollectionStateAdvanced = fmt.Errorf("%w: collection state advanced", ErrRuntimeEnhancementExecution)

// Only references, CAS and the trusted Host's observed network are inputs.
// There is no caller-supplied record subset, native graph or permission.
type RuntimeEnhancementExecutionCollectionRequest struct {
	ProfileID                     string
	ExpectedStateVersion          model.StateVersion
	ExpectedConfigurationRevision string
	CatalogIdentitySHA256         string
	NetworkContext                *model.RuntimeNetworkContextObservation
	// Private composition hint for a new installation, never a user grant.
	// It can only require fresher native metadata, not extend an expiry.
	AdmissionReserve time.Duration `json:"-"`
}

type RuntimeEnhancementExecutionPlanningContext struct {
	Profile    routing.ProfileIdentity
	Generation uint64
	Behavior   routing.CanonicalPolicySpec
	Network    routing.NetworkContext
}

// Binding is detached metadata, not an installer or current-network receipt.
// Actual native/network/DNS fences are still independently checked by mobile.
type RuntimeEnhancementExecutionCollectionBinding struct {
	ProfileID, ProfileContentSHA256, ConfigurationRevision string
	CatalogIdentitySHA256, CollectionRevision              string
	SourceStateVersion                                     model.StateVersion
	Publication                                            RuntimeCatalogPublication
	CatalogCaptureID, CaptureID                            string
	IssuedAtUnixMS, ValidUntilUnixMS                       int64
}

// A complete process-local cohort; neither JSON nor a caller-selected subset
// can reconstruct it. Empty coherent cohorts allow an exact previous-handle
// clear in the trusted controller, never automatic consent after restart.
type RuntimeEnhancementExecutionCollection struct {
	private *runtimeEnhancementExecutionCollection
}

type runtimeEnhancementExecutionCollection struct {
	store *stateStore
	// The store-owned cache is initialized once. A subsequent cohort may
	// share its address, never a mutable view or a previous credential.
	learning         *runtimeEnhancementTargetLearningStore
	networkInput     model.RuntimeNetworkContextObservation
	catalog          *runtimeCatalogAccepted
	collectionEpoch  uint64
	lastGeneration   atomic.Uint64
	clockIncarnation uint64
	binding          RuntimeEnhancementExecutionCollectionBinding
	planning         RuntimeEnhancementExecutionPlanningContext
	leases           []*RuntimeEnhancementExecutionLease
	source           RuntimeEnhancementExecutionSourceReference
	validator        RuntimeEnhancementExecutionSourceValidator
	clock            func() time.Time
	issued, deadline time.Time
	retired          atomic.Bool
}

func (RuntimeEnhancementExecutionCollection) MarshalJSON() ([]byte, error) {
	return nil, ErrRuntimeEnhancementExecution
}

func (*RuntimeEnhancementExecutionCollection) UnmarshalJSON([]byte) error {
	return ErrRuntimeEnhancementExecution
}

func (c *RuntimeEnhancementExecutionCollection) Binding() RuntimeEnhancementExecutionCollectionBinding {
	if c == nil || c.private == nil {
		return RuntimeEnhancementExecutionCollectionBinding{}
	}
	return c.private.binding
}

func (c *RuntimeEnhancementExecutionCollection) Leases() []*RuntimeEnhancementExecutionLease {
	if c == nil || c.private == nil {
		return nil
	}
	return append([]*RuntimeEnhancementExecutionLease{}, c.private.leases...)
}

// ContainsLease checks the original opaque pointer, never detached binding
// fields. Membership alone gives no authority. Current validates every member
// of this immutable set against the same committed head and exact source.
func (c *RuntimeEnhancementExecutionCollection) ContainsLease(l *RuntimeEnhancementExecutionLease) bool {
	return c != nil && c.private != nil && l != nil && l.private != nil &&
		len(c.private.leases) <= maxEnhancementGrantCurrent && slices.Contains(c.private.leases, l)
}

func (c *RuntimeEnhancementExecutionCollection) Planning() RuntimeEnhancementExecutionPlanningContext {
	if c == nil || c.private == nil {
		return RuntimeEnhancementExecutionPlanningContext{}
	}
	p := c.private.planning
	p.Behavior.AllowedPaths = append([]routing.BoundPathRef{}, p.Behavior.AllowedPaths...)
	p.Behavior.ForbiddenPaths = append([]routing.BoundPathRef{}, p.Behavior.ForbiddenPaths...)
	p.Behavior.PreferenceOrder = append([]routing.BoundPathRef{}, p.Behavior.PreferenceOrder...)
	return p
}

// Current checks one coherent source plus compact committed scope fences. It
// never reads disk, renews a window, hashes configuration or asks for a graph.
// Host network observations in Planning are immutable context, not proof that
// a network is still current: mobile must additionally fence its actual owner,
// Android network and DNS capture before each real native allocation.
func (c *RuntimeEnhancementExecutionCollection) Current() bool {
	return c.currentWithReason(nil)
}

// CurrentWithReason performs the same single current check as Current. Its
// closed reason describes only the first failed predicate; it is detached
// diagnostic metadata, not a source receipt or an execution capability.
func (c *RuntimeEnhancementExecutionCollection) CurrentWithReason() (bool, string) {
	var reason string
	current := c.currentWithReason(&reason)
	return current, reason
}

func (c *RuntimeEnhancementExecutionCollection) currentWithReason(reason *string) bool {
	return c.currentWithContext(context.Background(), reason)
}

// CurrentWithContext keeps the existing Core ceiling clamped by the original
// Native caller. Waiting for a source lock cannot outlive caller cancellation.
func (c *RuntimeEnhancementExecutionCollection) CurrentWithContext(parent context.Context) (bool, string) {
	var reason string
	current := c.currentWithContext(RuntimeEnhancementExecutionSourceWaitContext(parent), &reason)
	return current, reason
}

// CurrentWithContextAndObservation records only an error from an existing
// original context check. The unchanged caller/child context owns its deadline.
func (c *RuntimeEnhancementExecutionCollection) CurrentWithContextAndObservation(parent context.Context) (bool, string, string, string, bool, time.Time, time.Time) {
	var observation runtimeCollectionContextObservation
	reason := ""
	current := c.currentWithContextObservation(RuntimeEnhancementExecutionSourceWaitContext(parent), &reason, &observation)
	return current, reason, observation.point, observation.context.errorCode, observation.context.deadlineKnown, observation.context.deadline, observation.context.observedAt
}

type runtimeCollectionContextObservation struct {
	point   string
	context runtimeTicketContextObservation // Same bounded error-observation helper.
}

func observedRuntimeCollectionContextErr(ctx context.Context, point string, observation *runtimeCollectionContextObservation) error {
	if observation == nil {
		return observedRuntimeTicketContextErr(ctx, nil)
	}
	err := observedRuntimeTicketContextErr(ctx, &observation.context)
	if err != nil {
		observation.point = point
	}
	return err
}

func (c *RuntimeEnhancementExecutionCollection) currentWithContext(parent context.Context, reason *string) bool {
	return c.currentWithContextObservation(parent, reason, nil)
}

func (c *RuntimeEnhancementExecutionCollection) currentWithContextObservation(parent context.Context, reason *string, observation *runtimeCollectionContextObservation) bool {
	decline := func(stage string) bool {
		if reason != nil {
			*reason = stage
		}
		return false
	}
	if parent == nil || observedRuntimeCollectionContextErr(parent, "parent", observation) != nil {
		return decline("scoped_cohort_current_validator_context")
	}
	if c == nil || c.private == nil {
		return decline("scoped_cohort_current_nil")
	}
	p := c.private
	if p.retired.Load() {
		return decline("scoped_cohort_current_retired")
	}
	if p.store == nil {
		return decline("scoped_cohort_current_store_nil")
	}
	if p.clock == nil {
		return decline("scoped_cohort_current_clock_nil")
	}
	if p.validator == nil {
		return decline("scoped_cohort_current_validator_nil")
	}
	if p.store.runtimeAuthority == nil {
		return decline("scoped_cohort_current_authority_unavailable")
	}
	generationFloor := p.lastGeneration.Load()
	var leaseGenerationFloors [maxEnhancementGrantCurrent]uint64
	if len(p.leases) <= maxEnhancementGrantCurrent {
		for index, lease := range p.leases {
			if lease != nil && lease.private != nil {
				leaseGenerationFloors[index] = lease.private.lastGeneration.Load()
			}
		}
	}
	floor := p.store.runtimeAuthority.clockFloor.Load()
	head, available := readRuntimeEnhancementAuthority(p.store)
	if !available {
		return decline("scoped_cohort_current_authority_unavailable")
	}
	if head.durabilityUncertain && head.runtimeOnlyUncertainty {
		return decline("scoped_cohort_current_durability")
	}
	ctx, cancel := enhancementCheckContext(parent)
	defer cancel()
	reject := func(stage string) bool { p.retired.Store(true); return decline(stage) }
	store := p.store
	now := p.clock()
	if p.clockIncarnation != head.clockEpoch {
		return reject("scoped_cohort_current_runtime_clock_rollback")
	}
	if now.UnixMilli() < floor {
		poisonRuntimeEnhancementAuthorityClock(store)
		return reject("scoped_cohort_current_runtime_clock_rollback")
	}
	if head.grantExists && now.UnixMilli() < head.grantClock {
		poisonRuntimeEnhancementAuthorityClock(store)
		return reject("scoped_cohort_current_grant_clock_rollback")
	}
	version := head.version
	if now.Before(p.issued) {
		return reject("scoped_cohort_current_before_issued")
	}
	if !now.Before(p.deadline) {
		return reject("scoped_cohort_current_deadline")
	}
	if now.UnixMilli() >= p.binding.ValidUntilUnixMS {
		return reject("scoped_cohort_current_binding_deadline")
	}
	if head.lifecycle != stateLifecycleOpen {
		return reject("scoped_cohort_current_lifecycle")
	}
	if head.durabilityUncertain {
		return reject("scoped_cohort_current_durability")
	}
	if !head.grantExists {
		return reject("scoped_cohort_current_collection_nil")
	}
	if version.Lineage != p.binding.SourceStateVersion.Lineage {
		return reject("scoped_cohort_current_lineage")
	}
	if version.Generation < generationFloor {
		return reject("scoped_cohort_current_generation")
	}
	if head.grantEpoch != p.collectionEpoch {
		return reject("scoped_cohort_current_collection_epoch")
	}
	if len(p.leases) > maxEnhancementGrantCurrent {
		return reject("scoped_cohort_current_lease_capacity")
	}
	if head.slotCount > maxEnhancementGrantCurrent+maxEnhancementGrantTerminal {
		return reject("scoped_cohort_current_slot_capacity")
	}
	if head.committedCount > maxEnhancementGrantCurrent {
		return reject("scoped_cohort_current_committed_capacity")
	}
	if head.catalog != p.catalog {
		return reject("scoped_cohort_current_catalog_pointer")
	}
	if head.catalog == nil {
		return reject("scoped_cohort_current_catalog_nil")
	}
	if head.publication != p.binding.Publication {
		return reject("scoped_cohort_current_publication")
	}
	if head.catalogCaptureID != p.binding.CatalogCaptureID {
		return reject("scoped_cohort_current_catalog_capture")
	}
	if head.catalogIdentity != p.binding.CatalogIdentitySHA256 {
		return reject("scoped_cohort_current_catalog_identity")
	}
	profile, ok := head.profiles[p.binding.ProfileID]
	if !ok {
		return reject("scoped_cohort_current_profile_missing")
	}
	if !profile.profilePresent {
		return reject("scoped_cohort_current_profile_nil")
	}
	if profile.contentHash != p.binding.ProfileContentSHA256 {
		return reject("scoped_cohort_current_profile_hash")
	}
	if profile.referenceHash != p.binding.ProfileContentSHA256 {
		return reject("scoped_cohort_current_profile_ref_hash")
	}
	for _, lease := range p.leases {
		if observedRuntimeCollectionContextErr(ctx, "lease_loop", observation) != nil {
			return decline("scoped_cohort_current_lease_context")
		}
		if lease == nil {
			return reject("scoped_cohort_current_lease_nil")
		}
		if lease.private == nil {
			return reject("scoped_cohort_current_lease_private_nil")
		}
		if lease.private.retired.Load() {
			return reject("scoped_cohort_current_lease_retired")
		}
		if lease.private.store != store || lease.private.source != p.source ||
			!runtimeEnhancementExecutionHeadCurrent(lease.private, head, now) {
			return reject("scoped_cohort_current_lease_core_current")
		}
	}
	if err := p.validator.ValidateRuntimeEnhancementExecutionSource(ctx, p.source); err != nil {
		if observedRuntimeCollectionContextErr(ctx, "validator_error", observation) != nil {
			return decline("scoped_cohort_current_validator_context")
		}
		if errors.Is(err, errRuntimeEnhancementSourceBusy) && !errors.Is(err, context.Canceled) {
			return decline("scoped_cohort_current_validator_busy")
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return decline("scoped_cohort_current_validator_transient")
		}
		return reject("scoped_cohort_current_validator_source")
	}
	after := p.clock()
	if after.Before(now) {
		poisonRuntimeEnhancementAuthorityClock(store)
		return reject("scoped_cohort_current_after_clock_rollback")
	}
	// Another valid concurrent check may advance the shared floor after this
	// call's first sample. Only this call's own backwards sample is rollback.
	if !after.Before(p.deadline) {
		return reject("scoped_cohort_current_after_deadline")
	}
	if after.UnixMilli() >= p.binding.ValidUntilUnixMS {
		return reject("scoped_cohort_current_after_binding_deadline")
	}
	latest, available := readRuntimeEnhancementAuthority(store)
	if !available {
		return decline("scoped_cohort_current_authority_unavailable")
	}
	if latest.durabilityUncertain && latest.runtimeOnlyUncertainty {
		return decline("scoped_cohort_current_durability")
	}
	if latest.clockEpoch != p.clockIncarnation {
		return reject("scoped_cohort_current_runtime_clock_rollback")
	}
	if latest.version.Generation < generationFloor {
		return reject("scoped_cohort_current_generation")
	}
	if !runtimeEnhancementCollectionHeadCurrent(p, latest) {
		return reject("scoped_cohort_current_lease_core_current")
	}
	for index, lease := range p.leases {
		if latest.version.Generation < leaseGenerationFloors[index] || !runtimeEnhancementExecutionHeadCurrent(lease.private, latest, after) {
			return reject("scoped_cohort_current_lease_core_current")
		}
	}
	if !runtimeEnhancementAuthorityRaiseClock(store.runtimeAuthority, after.UnixMilli()) || !runtimeEnhancementRaiseGeneration(&p.lastGeneration, latest.version.Generation) {
		return decline("scoped_cohort_current_authority_unavailable")
	}
	for _, lease := range p.leases {
		if !runtimeEnhancementRaiseGeneration(&lease.private.lastGeneration, latest.version.Generation) {
			return decline("scoped_cohort_current_authority_unavailable")
		}
	}
	final, available := readRuntimeEnhancementAuthority(store)
	if !available {
		return decline("scoped_cohort_current_authority_unavailable")
	}
	if final.durabilityUncertain && final.runtimeOnlyUncertainty {
		return decline("scoped_cohort_current_durability")
	}
	if final.version.Generation < generationFloor {
		return reject("scoped_cohort_current_generation")
	}
	if !runtimeEnhancementCollectionHeadCurrent(p, final) {
		return reject("scoped_cohort_current_lease_core_current")
	}
	for index, lease := range p.leases {
		if lease.private.retired.Load() || final.version.Generation < leaseGenerationFloors[index] || !runtimeEnhancementExecutionHeadCurrent(lease.private, final, after) {
			return reject("scoped_cohort_current_lease_core_current")
		}
	}
	if observedRuntimeCollectionContextErr(ctx, "final", observation) != nil {
		return decline("scoped_cohort_current_final_context")
	}
	if p.retired.Load() {
		return decline("scoped_cohort_current_final_retired")
	}
	if reason != nil {
		*reason = "scoped_cohort_current_current"
	}
	return true
}

func runtimeEnhancementCollectionHeadCurrent(p *runtimeEnhancementExecutionCollection, h *runtimeEnhancementAuthorityHead) bool {
	if h == nil || !h.shapeValid || h.clockEpoch != p.clockIncarnation || h.lifecycle != stateLifecycleOpen || h.durabilityUncertain || !h.grantExists || h.grantEpoch != p.collectionEpoch || h.catalog != p.catalog || h.version.Lineage != p.binding.SourceStateVersion.Lineage || h.catalogCaptureID != p.binding.CatalogCaptureID || h.catalogIdentity != p.binding.CatalogIdentitySHA256 || h.publication != p.binding.Publication {
		return false
	}
	profile, ok := h.profiles[p.binding.ProfileID]
	return ok && profile.profilePresent && profile.contentHash == p.binding.ProfileContentSHA256 && profile.referenceHash == p.binding.ProfileContentSHA256
}

func (s *Service) PrepareRuntimeEnhancementExecutionCollection(ctx context.Context, req RuntimeEnhancementExecutionCollectionRequest) (*RuntimeEnhancementExecutionCollection, error) {
	return s.prepareRuntimeEnhancementExecutionCollection(ctx, req, time.Now)
}

func (s *Service) prepareRuntimeEnhancementExecutionCollection(ctx context.Context, req RuntimeEnhancementExecutionCollectionRequest, clock func() time.Time) (*RuntimeEnhancementExecutionCollection, error) {
	if ctx == nil {
		return nil, context.Canceled
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if req.AdmissionReserve < 0 || req.AdmissionReserve >= maxEnhancementCaptureLifetimeMS*time.Millisecond {
		return nil, ErrRuntimeEnhancementExecution
	}
	if !runtimeCatalogBoundedText(req.ProfileID, 256) || req.ExpectedStateVersion.ValidateCommitted() != nil ||
		!validConfigurationRevision(req.ExpectedConfigurationRevision) || !validConfigurationRevision(req.CatalogIdentitySHA256) || req.NetworkContext == nil {
		return nil, ErrRuntimeEnhancementExecution
	}
	// Copy scalar observed context before taking custody of any source. It can
	// constrain planning but cannot mint a committed record or native identity.
	networkObservation := *req.NetworkContext
	ctx, cancel := context.WithTimeout(ctx, runtimeEnhancementCollectionBudget)
	defer cancel()
	store := s.stateStore()
	if !store.mu.TryLock() {
		return nil, scopedWriterContention(ctx)
	}
	defer store.mu.Unlock()
	return issueExecutionCollectionLocked(ctx, store, req, networkObservation, clock)
}

// Both OP133 and scheduled renewal use the same exact version, native
// reader, grant and final authority checks. Callers already own store.mu.
func issueExecutionCollectionLocked(ctx context.Context, store *stateStore, req RuntimeEnhancementExecutionCollectionRequest, networkObservation model.RuntimeNetworkContextObservation, clock func() time.Time) (*RuntimeEnhancementExecutionCollection, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := store.ensureWritableLocked(); err != nil {
		return nil, err
	}
	if store.durabilityUncertain || store.state.EnhancementGrants == nil ||
		len(store.enhancementGrantCommitted) > maxEnhancementGrantCurrent || len(store.state.EnhancementGrants.Slots) > maxEnhancementGrantCurrent+maxEnhancementGrantTerminal {
		return nil, ErrRuntimeEnhancementExecution
	}
	if current := store.versionLocked(); current != req.ExpectedStateVersion {
		// A commit may land between the completed plan and this lock. Identify
		// only forward movement against the same profile, configuration and
		// catalog. Never substitute the new version or extend a prior lease.
		accepted := store.runtimeCatalogAccepted
		if current.Covers(req.ExpectedStateVersion) && accepted != nil &&
			accepted.Catalog.IdentitySHA256 == req.CatalogIdentitySHA256 &&
			accepted.Catalog.Source.Profile.ID == req.ProfileID &&
			accepted.Catalog.Source.ConfigurationRevision == req.ExpectedConfigurationRevision &&
			configurationRevisionMatches(store, req.ProfileID, req.ExpectedConfigurationRevision) {
			return nil, ErrRuntimeEnhancementCollectionStateAdvanced
		}
		return nil, ErrRuntimeEnhancementExecution
	}
	reconcileRuntimeEnhancementAuthorityPoisonLocked(store)
	clockEpoch := runtimeEnhancementAuthorityClockEpochLocked(store)
	beforeFloor := runtimeEnhancementAuthorityClockFloorLocked(store)
	now := clock()
	if now.UnixMilli() <= 0 || now.UnixMilli() < beforeFloor || now.UnixMilli() < store.state.EnhancementGrants.ClockUnixMS {
		store.enhancementGrantCommitted = nil
		store.enhancementGrantResume = nil
		return nil, ErrRuntimeEnhancementExecution
	}
	config, static, err := runtimeBindingInputsLocked(store, req.ProfileID, now.UnixMilli())
	if err != nil || config.ConfigurationRevision != req.ExpectedConfigurationRevision {
		return nil, ErrRuntimeEnhancementExecution
	}
	accepted, err := runtimeCatalogCurrentLocked(ctx, store, config, req.CatalogIdentitySHA256)
	if err != nil {
		return nil, err
	}
	validator, ok := accepted.Reader.(RuntimeEnhancementExecutionSourceValidator)
	if !ok {
		return nil, ErrRuntimeEnhancementExecution
	}
	compiled, err := static.compiled()
	if err != nil {
		return nil, err
	}
	graph, behavior, policyID := compiled.graph, compiled.policy, compiled.policyID
	network, err := runtimeRankNetworkContext(config, policyID, &networkObservation)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	pruneCommittedEnhancementGrantsLocked(store)
	ids := []string{}
	for id, anchor := range store.enhancementGrantCommitted {
		if anchor.ProfileID == req.ProfileID {
			ids = append(ids, id)
		}
	}
	for id := range store.enhancementGrantResume {
		if accepted.admittedStore != store {
			break
		}
		if _, present := store.enhancementGrantCommitted[id]; present {
			continue
		}
		if slot, active := enhancementRuntimeSlotLocked(store, req.ProfileID, id); active && slot.Record != nil {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	reader, ok := accepted.Reader.(RuntimeEnhancementCaptureReader)
	if !ok {
		return nil, ErrRuntimeEnhancementExecution
	}
	var capture RuntimeEnhancementCapture
	var replacedShortCapture bool
	if admission, ok := reader.(RuntimeEnhancementAdmissionCaptureReader); ok && len(ids) > 0 && req.AdmissionReserve > 0 {
		capture, replacedShortCapture, err = admission.ReadRuntimeEnhancementAdmissionCapture(ctx, accepted.CaptureID, accepted.Publication, req.AdmissionReserve)
	} else {
		capture, err = reader.ReadRuntimeEnhancementCapture(ctx, accepted.CaptureID, accepted.Publication)
		if err != nil && ctx.Err() == nil {
			// Explicit preparation also needs current metadata to clear a revoked
			// empty cohort. A fresh child read cannot mint anchors or renew old
			// previews; the refresher still validates the original catalog parent.
			if refresher, ok := accepted.Reader.(RuntimeEnhancementCaptureRefresher); ok {
				capture, err = refresher.RefreshRuntimeEnhancementCapture(ctx, accepted.CaptureID, accepted.Publication)
			}
		}
	}
	if err != nil {
		return nil, err
	}
	capturedFloor := runtimeEnhancementAuthorityClockFloorLocked(store)
	capturedAt := clock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if capture.SchemaVersion != 1 || !capture.Complete || capture.CatalogCaptureID != accepted.CaptureID || capture.Publication != accepted.Publication ||
		!runtimeCatalogBoundedText(capture.CaptureID, 256) || capture.IssuedAtUnixMS <= 0 || capture.ValidUntilUnixMS <= capture.IssuedAtUnixMS ||
		capture.ValidUntilUnixMS-capture.IssuedAtUnixMS > maxEnhancementCaptureLifetimeMS || capturedAt.Before(now) || capturedAt.UnixMilli() < capturedFloor ||
		capturedAt.UnixMilli() < capture.IssuedAtUnixMS || capturedAt.UnixMilli() >= capture.ValidUntilUnixMS ||
		len(ids) > 0 && req.AdmissionReserve > 0 && now.Add(req.AdmissionReserve).UnixMilli() >= capture.ValidUntilUnixMS {
		return nil, ErrRuntimeEnhancementExecution
	}
	store.enhancementRuntimeClockUnixMS = capturedAt.UnixMilli()
	ref := RuntimeEnhancementExecutionSourceReference{CatalogCaptureID: capture.CatalogCaptureID, CaptureID: capture.CaptureID, Publication: capture.Publication,
		IssuedAtUnixMS: capture.IssuedAtUnixMS, ValidUntilUnixMS: capture.ValidUntilUnixMS}
	// Every committed member belongs to this one immutable parent/child
	// pair. Stage all per-record checks before issuing any opaque handle.
	// Restored consent still requires its own independent semantic review.
	revision := enhancementGrantCollectionRevision(store.state.EnhancementGrants, store.version.Lineage)
	pending := make([]pendingEnhancementLease, 0, len(ids))
	deadline := capture.ValidUntilUnixMS
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		input, err := stageEnhancementLease(ctx, store, req, accepted, capture, revision, id, capturedAt, clock)
		if err != nil {
			return nil, err
		}
		pending = append(pending, input)
		deadline = min(deadline, input.binding.ValidUntilUnixMS)
	}
	// Bracket the exact child with parent checks. A retired child alone
	// rejects the batch but cannot revoke an unchanged committed permission.
	if _, err := runtimeCatalogCurrentLocked(ctx, store, config, req.CatalogIdentitySHA256); err != nil {
		return nil, err
	}
	metadataErr := validateRuntimeEnhancementBindingCapture(ctx, accepted.Reader, reader, capture)
	if _, err := runtimeCatalogCurrentLocked(ctx, store, config, req.CatalogIdentitySHA256); err != nil {
		return nil, err
	}
	if metadataErr != nil {
		return nil, metadataErr
	}
	if err := validator.ValidateRuntimeEnhancementExecutionSource(ctx, ref); err != nil {
		return nil, err
	}
	afterFloor := runtimeEnhancementAuthorityClockFloorLocked(store)
	after := clock()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if after.Before(capturedAt) || after.UnixMilli() < afterFloor {
		poisonRuntimeEnhancementAuthorityClock(store)
		reconcileRuntimeEnhancementAuthorityPoisonLocked(store)
		return nil, ErrRuntimeEnhancementExecution
	}
	if store.runtimeCatalogAccepted != accepted || store.versionLocked() != req.ExpectedStateVersion ||
		runtimeEnhancementAuthorityClockEpochLocked(store) != clockEpoch || after.UnixMilli() >= deadline {
		return nil, ErrRuntimeEnhancementExecution
	}
	store.enhancementRuntimeClockUnixMS = after.UnixMilli()
	binding := RuntimeEnhancementExecutionCollectionBinding{ProfileID: req.ProfileID, ProfileContentSHA256: config.Profile.ContentSHA256,
		ConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: accepted.Catalog.IdentitySHA256,
		CollectionRevision: revision, SourceStateVersion: store.versionLocked(),
		Publication: accepted.Publication, CatalogCaptureID: capture.CatalogCaptureID, CaptureID: capture.CaptureID,
		IssuedAtUnixMS: capture.IssuedAtUnixMS, ValidUntilUnixMS: deadline}
	publishRuntimeEnhancementAuthorityLocked(store)
	head, available := readRuntimeEnhancementAuthority(store)
	if !available || head.catalog != accepted || !head.shapeValid || head.clockEpoch != clockEpoch || head.durabilityUncertain || head.lifecycle != stateLifecycleOpen || !head.grantExists {
		return nil, ErrRuntimeEnhancementExecution
	}
	count := 0
	for _, a := range head.anchors {
		if a.ProfileID == req.ProfileID {
			count++
		}
	}
	if count != len(pending) {
		return nil, ErrRuntimeEnhancementExecution
	}
	leases := make([]*RuntimeEnhancementExecutionLease, 0, len(pending))
	for _, in := range pending {
		lease, err := issueBoundLease(store, head, validator, ref, in.binding, in.anchor, in.slotEpoch, after, clock)
		if err != nil {
			return nil, err
		}
		leases = append(leases, lease)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	private := &runtimeEnhancementExecutionCollection{store: store, learning: store.scopedEnhancementLearning, networkInput: networkObservation, catalog: accepted,
		collectionEpoch: store.state.EnhancementGrants.Epoch, clockIncarnation: head.clockEpoch, binding: binding,
		planning: RuntimeEnhancementExecutionPlanningContext{Profile: graph.ProfileIdentity, Generation: graph.Generation, Behavior: behavior, Network: network},
		leases:   leases, source: ref, validator: validator, clock: clock, issued: after,
		deadline: after.Add(time.Duration(deadline-after.UnixMilli()) * time.Millisecond)}
	private.lastGeneration.Store(store.version.Generation)
	if replacedShortCapture {
		learningCounts.admissionRefreshed.Add(1)
	}
	return &RuntimeEnhancementExecutionCollection{private: private}, nil
}

// Values below are local to one locked issuance. None can be passed back by
// a user, a serialized request or another preparation.
type pendingEnhancementLease struct {
	binding   RuntimeEnhancementBinding
	anchor    enhancementGrantCommittedAnchor
	slotEpoch uint64
}

func stageEnhancementLease(ctx context.Context, store *stateStore, req RuntimeEnhancementExecutionCollectionRequest, accepted *runtimeCatalogAccepted,
	capture RuntimeEnhancementCapture, revision, id string, capturedAt time.Time, clock func() time.Time) (pendingEnhancementLease, error) {
	var zero pendingEnhancementLease
	a, ok := store.enhancementGrantCommitted[id]
	if !ok {
		if err := resumeLoadedEnhancementGrantLocked(ctx, store, RuntimeEnhancementBindingRequest{ProfileID: req.ProfileID, RecordID: id,
			ExpectedStateVersion: req.ExpectedStateVersion, ExpectedConfigurationRevision: req.ExpectedConfigurationRevision, CatalogIdentitySHA256: req.CatalogIdentitySHA256}, capturedAt, clock); err != nil {
			return zero, err
		}
		a, ok = store.enhancementGrantCommitted[id]
		capturedAt = clock()
	}
	if !ok || a.RecordID != id || a.ProfileID != req.ProfileID || a.ConfigurationRevision != req.ExpectedConfigurationRevision || a.CatalogIdentitySHA256 != req.CatalogIdentitySHA256 ||
		capturedAt.Before(a.TerminalValidated) || capturedAt.UnixMilli() < a.TerminalValidated.UnixMilli() || store.durabilityUncertain {
		return zero, ErrRuntimeEnhancementBinding
	}
	// The locked prune checked the complete record and all profile/slot
	// revisions once. A resumed slot was checked by the independent review.
	slot, current := enhancementRuntimeSlotLocked(store, a.ProfileID, id)
	if !current || a.Publication != accepted.Publication || slot.Record.IdentitySHA256 != a.RecordSHA256 ||
		slot.Record.ExpiresAtUnixMS != 0 && capturedAt.UnixMilli() >= slot.Record.ExpiresAtUnixMS {
		retireEnhancementAnchorLocked(store, id)
		return zero, ErrRuntimeEnhancementBinding
	}
	b, err := bindEnhancementScope(ctx, store, accepted, capture, a, slot, revision)
	if err != nil {
		if ctx.Err() == nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, ErrRuntimeCatalogReadUnavailable) {
			retireEnhancementAnchorLocked(store, id)
		}
		return zero, err
	}
	if !enhancementReviewScopeSupported(b.Scope) {
		return zero, ErrRuntimeEnhancementExecution
	}
	if expiry := slot.Record.ExpiresAtUnixMS; expiry != 0 {
		b.ValidUntilUnixMS = min(expiry, b.ValidUntilUnixMS)
	}
	return pendingEnhancementLease{binding: b, anchor: a, slotEpoch: slot.Revision}, nil
}
