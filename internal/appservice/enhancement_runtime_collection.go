package appservice

import (
	"context"
	"errors"
	"fmt"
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
	store            *stateStore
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
	ctx, cancel := context.WithTimeout(parent, runtimeEnhancementExecutionCheckBudget)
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
		if !runtimeEnhancementExecutionHeadCurrent(lease.private, head, now) {
			return reject("scoped_cohort_current_lease_core_current")
		}
	}
	if err := p.validator.ValidateRuntimeEnhancementExecutionSource(ctx, p.source); err != nil {
		if observedRuntimeCollectionContextErr(ctx, "validator_error", observation) != nil {
			return decline("scoped_cohort_current_validator_context")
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
		if final.version.Generation < leaseGenerationFloors[index] || !runtimeEnhancementExecutionHeadCurrent(lease.private, final, after) {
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
		return nil, context.DeadlineExceeded
	}
	defer store.mu.Unlock()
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
	beforeFloor := runtimeEnhancementAuthorityClockFloorLocked(store)
	now := clock()
	if now.UnixMilli() <= 0 || now.UnixMilli() < beforeFloor || now.UnixMilli() < store.state.EnhancementGrants.ClockUnixMS {
		store.enhancementGrantCommitted = nil
		store.enhancementGrantResume = nil
		return nil, ErrRuntimeEnhancementExecution
	}
	config, err := runtimeTargetConfigLocked(store, req.ProfileID, now.UnixMilli())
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
	graph, err := routing.BuildPathGraph(config.Profile, runtimeProfileGraphGeneration(config.Profile.ContentSHA256))
	if err != nil {
		return nil, err
	}
	behavior, err := runtimeCanonicalPolicy(config.Profile, graph, config.RuntimePolicy, nil)
	if err != nil {
		return nil, err
	}
	policyID, err := routing.CanonicalPolicySHA256(behavior)
	if err != nil {
		return nil, err
	}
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
	capture, err := reader.ReadRuntimeEnhancementCapture(ctx, accepted.CaptureID, accepted.Publication)
	if err != nil && ctx.Err() == nil {
		// Explicit preparation also needs current metadata to clear a revoked
		// empty cohort. A fresh child read cannot mint anchors or renew old
		// previews; the refresher still validates the original catalog parent.
		if refresher, ok := accepted.Reader.(RuntimeEnhancementCaptureRefresher); ok {
			capture, err = refresher.RefreshRuntimeEnhancementCapture(ctx, accepted.CaptureID, accepted.Publication)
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
		capturedAt.UnixMilli() < capture.IssuedAtUnixMS || capturedAt.UnixMilli() >= capture.ValidUntilUnixMS {
		return nil, ErrRuntimeEnhancementExecution
	}
	store.enhancementRuntimeClockUnixMS = capturedAt.UnixMilli()
	ref := RuntimeEnhancementExecutionSourceReference{CatalogCaptureID: capture.CatalogCaptureID, CaptureID: capture.CaptureID, Publication: capture.Publication,
		IssuedAtUnixMS: capture.IssuedAtUnixMS, ValidUntilUnixMS: capture.ValidUntilUnixMS}
	leases := make([]*RuntimeEnhancementExecutionLease, 0, len(ids))
	complete := false
	defer func() {
		if !complete {
			for _, lease := range leases {
				lease.private.retired.Store(true)
			}
		}
	}()
	deadline := capture.ValidUntilUnixMS
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		lease, err := issueRuntimeEnhancementExecutionLocked(ctx, store, RuntimeEnhancementBindingRequest{ProfileID: req.ProfileID, RecordID: id,
			ExpectedStateVersion: req.ExpectedStateVersion, ExpectedConfigurationRevision: req.ExpectedConfigurationRevision, CatalogIdentitySHA256: req.CatalogIdentitySHA256}, clock)
		if err != nil {
			return nil, err
		}
		leases = append(leases, lease)
		if lease.private.source != ref {
			return nil, ErrRuntimeEnhancementExecution
		}
		if lease.private.binding.ValidUntilUnixMS < deadline {
			deadline = lease.private.binding.ValidUntilUnixMS
		}
	}
	if err := validateRuntimeEnhancementBindingCapture(ctx, accepted.Reader, reader, capture); err != nil {
		return nil, err
	}
	if err := accepted.Reader.ValidateRuntimeRouteCatalog(ctx, accepted.CaptureID, accepted.Publication); err != nil {
		return nil, err
	}
	if err := validator.ValidateRuntimeEnhancementExecutionSource(ctx, ref); err != nil {
		return nil, err
	}
	afterFloor := runtimeEnhancementAuthorityClockFloorLocked(store)
	after := clock()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if store.runtimeCatalogAccepted != accepted || store.versionLocked() != req.ExpectedStateVersion || after.Before(now) ||
		after.UnixMilli() < afterFloor || after.UnixMilli() >= deadline {
		return nil, ErrRuntimeEnhancementExecution
	}
	store.enhancementRuntimeClockUnixMS = after.UnixMilli()
	binding := RuntimeEnhancementExecutionCollectionBinding{ProfileID: req.ProfileID, ProfileContentSHA256: config.Profile.ContentSHA256,
		ConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: accepted.Catalog.IdentitySHA256,
		CollectionRevision: enhancementGrantCollectionRevision(store.state.EnhancementGrants, store.version.Lineage), SourceStateVersion: store.versionLocked(),
		Publication: accepted.Publication, CatalogCaptureID: capture.CatalogCaptureID, CaptureID: capture.CaptureID,
		IssuedAtUnixMS: capture.IssuedAtUnixMS, ValidUntilUnixMS: deadline}
	complete = true
	publishRuntimeEnhancementAuthorityLocked(store)
	head, available := readRuntimeEnhancementAuthority(store)
	if !available {
		return nil, ErrRuntimeEnhancementExecution
	}
	private := &runtimeEnhancementExecutionCollection{store: store, catalog: accepted,
		collectionEpoch: store.state.EnhancementGrants.Epoch, clockIncarnation: head.clockEpoch, binding: binding,
		planning: RuntimeEnhancementExecutionPlanningContext{Profile: graph.ProfileIdentity, Generation: graph.Generation, Behavior: behavior, Network: network},
		leases:   leases, source: ref, validator: validator, clock: clock, issued: after,
		deadline: after.Add(time.Duration(deadline-after.UnixMilli()) * time.Millisecond)}
	private.lastGeneration.Store(store.version.Generation)
	return &RuntimeEnhancementExecutionCollection{private: private}, nil
}
