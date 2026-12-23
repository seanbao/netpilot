package appservice

import (
	"context"
	"errors"
	"sort"
	"sync/atomic"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// Only a failed collection-admission Store TryLock can issue this identity.
// No Core reconciliation, Native read or authority issuance has begun. Keep
// DeadlineExceeded compatibility without treating every deadline as retryable.
type runtimeTemporaryTargetScopedCollectionAdmissionBusyError struct{ identity byte }

func (*runtimeTemporaryTargetScopedCollectionAdmissionBusyError) Error() string {
	return "runtime temporary target: collection admission Store is busy"
}
func (*runtimeTemporaryTargetScopedCollectionAdmissionBusyError) Unwrap() error {
	return context.DeadlineExceeded
}

var errRuntimeTemporaryTargetScopedCollectionAdmissionBusy = &runtimeTemporaryTargetScopedCollectionAdmissionBusyError{identity: 1}

// IsRuntimeTemporaryTargetScopedCollectionAdmissionBusy distinguishes the
// original pre-work Store collision from source, CAS and actual deadline errors.
func IsRuntimeTemporaryTargetScopedCollectionAdmissionBusy(err error) bool {
	var busy *runtimeTemporaryTargetScopedCollectionAdmissionBusyError
	return errors.As(err, &busy) && busy == errRuntimeTemporaryTargetScopedCollectionAdmissionBusy
}

// PreparedLeases are process-local capabilities, not desired records. Core
// independently requires the complete current executable cohort, including
// proof of its absence before issuing an empty installation authority.
type RuntimeTemporaryTargetScopedExecutionCollectionRequest struct {
	ProfileID                     string
	ExpectedStateVersion          model.StateVersion
	ExpectedConfigurationRevision string
	CatalogIdentitySHA256         string
	ExpectedCollectionEpoch       uint64
	PreparedLeases                []*RuntimeTemporaryTargetScopedExecutionLease
}

type RuntimeTemporaryTargetScopedExecutionCollectionBinding struct {
	ProfileID, ConfigurationRevision, CatalogIdentitySHA256 string
	SourceStateVersion                                      model.StateVersion
	Publication                                             RuntimeCatalogPublication
	CollectionEpoch                                         uint64
	CatalogCaptureID, CaptureID                             string
	IssuedAtUnixMS, ValidUntilUnixMS                        int64
}

type RuntimeTemporaryTargetScopedExecutionCollection struct {
	private *runtimeTemporaryTargetScopedExecutionCollection
}

// A complete current STATE directory may include explicitly pending slots.
// Its directory is not execution authority: only the original opaque Leases
// authorize their own slots. Pending slots cannot prove an empty installation.
// Keep this type distinct from the strict all-executable collection above.
type RuntimeTemporaryTargetScopedStateCollection struct {
	private *runtimeTemporaryTargetScopedExecutionCollection
}

type RuntimeTemporaryTargetScopedStateSlot struct {
	RecordID, RecordSHA256, SlotRevision string
	RecordRevision                       uint64
	Target                               routing.TargetIdentity
	ExpiresAtUnixMS                      int64
	Prepared                             bool
}

type runtimeTemporaryTargetScopedExecutionCollection struct {
	store          *stateStore
	catalog        *runtimeCatalogAccepted
	binding        RuntimeTemporaryTargetScopedExecutionCollectionBinding
	contentSHA256  string
	grantEpoch     uint64
	lastGeneration uint64
	leases         []*RuntimeTemporaryTargetScopedExecutionLease
	source         RuntimeEnhancementExecutionSourceReference
	validator      RuntimeEnhancementExecutionSourceValidator
	clock          func() time.Time
	issued         time.Time
	retired        atomic.Bool
	allowPending   bool
	slots          []RuntimeTemporaryTargetScopedStateSlot
}

func (RuntimeTemporaryTargetScopedStateCollection) MarshalJSON() ([]byte, error) {
	return nil, ErrRuntimeTemporaryTargetRouteSource
}
func (*RuntimeTemporaryTargetScopedStateCollection) UnmarshalJSON([]byte) error {
	return ErrRuntimeTemporaryTargetRouteSource
}
func (c *RuntimeTemporaryTargetScopedStateCollection) Binding() RuntimeTemporaryTargetScopedExecutionCollectionBinding {
	if c == nil || c.private == nil {
		return RuntimeTemporaryTargetScopedExecutionCollectionBinding{}
	}
	return c.private.binding
}
func (c *RuntimeTemporaryTargetScopedStateCollection) Leases() []*RuntimeTemporaryTargetScopedExecutionLease {
	if c == nil || c.private == nil {
		return nil
	}
	return append([]*RuntimeTemporaryTargetScopedExecutionLease{}, c.private.leases...)
}
func (c *RuntimeTemporaryTargetScopedStateCollection) Slots() []RuntimeTemporaryTargetScopedStateSlot {
	if c == nil || c.private == nil {
		return nil
	}
	return append([]RuntimeTemporaryTargetScopedStateSlot{}, c.private.slots...)
}
func (c *RuntimeTemporaryTargetScopedStateCollection) Current() bool {
	return c != nil && c.private != nil && (&RuntimeTemporaryTargetScopedExecutionCollection{private: c.private}).Current()
}

func (RuntimeTemporaryTargetScopedExecutionCollection) MarshalJSON() ([]byte, error) {
	return nil, ErrRuntimeTemporaryTargetRouteSource
}

func (*RuntimeTemporaryTargetScopedExecutionCollection) UnmarshalJSON([]byte) error {
	return ErrRuntimeTemporaryTargetRouteSource
}

func (c *RuntimeTemporaryTargetScopedExecutionCollection) Binding() RuntimeTemporaryTargetScopedExecutionCollectionBinding {
	if c == nil || c.private == nil {
		return RuntimeTemporaryTargetScopedExecutionCollectionBinding{}
	}
	return c.private.binding
}

func (c *RuntimeTemporaryTargetScopedExecutionCollection) Leases() []*RuntimeTemporaryTargetScopedExecutionLease {
	if c == nil || c.private == nil {
		return nil
	}
	return append([]*RuntimeTemporaryTargetScopedExecutionLease{}, c.private.leases...)
}

func temporaryScopedCollectionEpochLocked(store *stateStore) uint64 {
	if store.state.RuntimeTemporaryTargetRoutes == nil {
		return 1
	}
	return store.state.RuntimeTemporaryTargetRoutes.Epoch
}

// No Core re-entry occurs here: native witness checks are pure Native-only.
// The bounded scan proves completeness, not just validity of a chosen subset.
func temporaryScopedCollectionCoreCurrentLocked(p *runtimeTemporaryTargetScopedExecutionCollection, now time.Time) bool {
	return temporaryScopedCollectionCoreCurrentWithFloorLocked(p, now, p.store.enhancementRuntimeClockUnixMS, runtimeEnhancementAuthorityClockEpochLocked(p.store))
}

func temporaryScopedCollectionCoreCurrentWithFloorLocked(p *runtimeTemporaryTargetScopedExecutionCollection, now time.Time, observedClockFloor int64, observedClockEpoch uint64) bool {
	s := p.store
	v := s.versionLocked()
	if s.lifecycle != stateLifecycleOpen || s.durabilityUncertain || s.state.EnhancementGrants == nil ||
		v.Lineage != p.binding.SourceStateVersion.Lineage || v.Generation < p.lastGeneration ||
		s.state.EnhancementGrants.Epoch != p.grantEpoch || temporaryScopedCollectionEpochLocked(s) != p.binding.CollectionEpoch ||
		s.runtimeCatalogAccepted != p.catalog || p.catalog == nil || p.catalog.Publication != p.binding.Publication ||
		p.catalog.CaptureID != p.binding.CatalogCaptureID || p.catalog.Catalog.IdentitySHA256 != p.binding.CatalogIdentitySHA256 ||
		now.Before(p.issued) || now.UnixMilli() >= p.binding.ValidUntilUnixMS || now.UnixMilli() < s.runtimeTemporaryTargetClockUnixMS.Load() ||
		now.UnixMilli() < observedClockFloor || now.UnixMilli() < s.state.EnhancementGrants.ClockUnixMS {
		return false
	}
	profile, ok := s.state.Profiles[p.binding.ProfileID]
	if !ok || profile.Profile == nil || profile.Profile.ContentSHA256 != p.contentSHA256 || profile.ContentRef.ContentSHA256 != p.contentSHA256 {
		return false
	}
	index := make(map[string]*RuntimeTemporaryTargetScopedExecutionLease, len(p.leases))
	for _, lease := range p.leases {
		if lease == nil || lease.private == nil || lease.private.store != s || lease.private.lineage != v.Lineage ||
			lease.private.stored.Scoped == nil || lease.private.retired.Load() {
			return false
		}
		l := lease.private
		id := l.stored.Scoped.RecordID
		if index[id] != nil || l.stored.Scoped.ProfileID != p.binding.ProfileID || l.source.Publication != p.binding.Publication ||
			l.custody == nil || l.custody.Grant == nil || l.custody.Grant.private == nil || l.custody.Grant.private.source != p.source ||
			now.Before(l.issued) || now.UnixMilli() >= l.validUntil ||
			!temporaryScopedRecordStillCurrentLocked(s, l.stored, l.slotRevision, now.UnixMilli()) ||
			!temporaryScopedGrantCoreCurrentWithFloorLocked(s, l.custody, now, observedClockFloor, observedClockEpoch) || !temporaryScopedNativeCurrent(l.custody.Witness) {
			return false
		}
		index[id] = lease
	}
	active := 0
	slots := make(map[string]RuntimeTemporaryTargetScopedStateSlot, len(p.slots))
	for _, slot := range p.slots {
		slots[slot.RecordID] = slot
	}
	if routes := s.state.RuntimeTemporaryTargetRoutes; routes != nil {
		if len(routes.Records) > runtimeTemporaryTargetActiveLimit+runtimeTemporaryTargetTerminalLimit {
			return false
		}
		for _, r := range routes.Records {
			if r.Scoped == nil || r.Scoped.ProfileID != p.binding.ProfileID || r.State != RuntimeTemporaryTargetActive {
				continue // Legacy provenance has no execution authority in this version.
			}
			active++
			if active > runtimeTemporaryTargetActiveLimit || !p.allowPending && index[r.Scoped.RecordID] == nil {
				return false
			}
			if p.allowPending {
				slot, present := slots[r.Scoped.RecordID]
				if !present || slot.RecordRevision != r.Scoped.Revision || slot.RecordSHA256 != r.Scoped.IdentitySHA256 ||
					slot.Target != temporaryStoredTarget(r) || slot.ExpiresAtUnixMS != r.Scoped.ExpiresAtUnixMS || now.UnixMilli() >= slot.ExpiresAtUnixMS ||
					slot.SlotRevision != runtimeTemporaryTargetSlotRevision(s.state.RuntimeTemporaryTargetRoutes, s.version.Lineage, r.Scoped.ProfileID, slot.Target) ||
					slot.Prepared != (index[r.Scoped.RecordID] != nil) {
					return false
				}
			}
		}
	}
	return active == len(index) || p.allowPending && active == len(slots)
}

// Current performs bounded in-memory fences only. Lock/source contention is
// unknown, not a permanent source change. Verified changes consume custody;
// returning to old metadata cannot revive an old holder or empty ACK.
func (c *RuntimeTemporaryTargetScopedExecutionCollection) Current() (ok bool) {
	if c == nil || c.private == nil {
		return false
	}
	p := c.private
	defer func() {
		if recover() != nil {
			p.retired.Store(true)
			ok = false
		}
	}()
	if p.retired.Load() || p.store == nil || p.validator == nil || p.clock == nil || !p.store.mu.TryLock() {
		return false
	}
	defer p.store.mu.Unlock()
	reject := func() bool { p.retired.Store(true); return false }
	beforeClockFloor := runtimeEnhancementAuthorityClockFloorLocked(p.store)
	beforeClockEpoch := runtimeEnhancementAuthorityClockEpochLocked(p.store)
	now := p.clock()
	if !temporaryScopedCollectionCoreCurrentWithFloorLocked(p, now, beforeClockFloor, beforeClockEpoch) {
		return reject()
	}
	ctx, cancel := context.WithTimeout(context.Background(), runtimeEnhancementExecutionCheckBudget)
	defer cancel()
	if err := p.validator.ValidateRuntimeEnhancementExecutionSource(ctx, p.source); err != nil {
		if ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return false
		}
		return reject()
	}
	beforeAfterClockFloor := runtimeEnhancementAuthorityClockFloorLocked(p.store)
	beforeAfterClockEpoch := runtimeEnhancementAuthorityClockEpochLocked(p.store)
	after := p.clock()
	if after.Before(now) || !temporaryScopedCollectionCoreCurrentWithFloorLocked(p, after, beforeAfterClockFloor, beforeAfterClockEpoch) {
		return reject()
	}
	if ctx.Err() != nil {
		return false
	}
	p.lastGeneration = p.store.versionLocked().Generation
	return true
}

func (s *Service) PrepareRuntimeTemporaryTargetScopedCollection(ctx context.Context, req RuntimeTemporaryTargetScopedExecutionCollectionRequest) (*RuntimeTemporaryTargetScopedExecutionCollection, error) {
	return s.prepareRuntimeTemporaryTargetScopedCollection(ctx, req, time.Now)
}

func (s *Service) prepareRuntimeTemporaryTargetScopedCollection(ctx context.Context, req RuntimeTemporaryTargetScopedExecutionCollectionRequest, clock func() time.Time) (*RuntimeTemporaryTargetScopedExecutionCollection, error) {
	return s.prepareRuntimeTemporaryTargetScopedCollectionWithPending(ctx, req, clock, false)
}

func (s *Service) PrepareRuntimeTemporaryTargetScopedStateCollection(ctx context.Context, req RuntimeTemporaryTargetScopedExecutionCollectionRequest) (*RuntimeTemporaryTargetScopedStateCollection, error) {
	return s.prepareRuntimeTemporaryTargetScopedStateCollection(ctx, req, time.Now)
}
func (s *Service) prepareRuntimeTemporaryTargetScopedStateCollection(ctx context.Context, req RuntimeTemporaryTargetScopedExecutionCollectionRequest, clock func() time.Time) (*RuntimeTemporaryTargetScopedStateCollection, error) {
	collection, err := s.prepareRuntimeTemporaryTargetScopedCollectionWithPending(ctx, req, clock, true)
	if err != nil {
		return nil, err
	}
	return &RuntimeTemporaryTargetScopedStateCollection{private: collection.private}, nil
}

func (s *Service) prepareRuntimeTemporaryTargetScopedCollectionWithPending(ctx context.Context, req RuntimeTemporaryTargetScopedExecutionCollectionRequest, clock func() time.Time, allowPending bool) (*RuntimeTemporaryTargetScopedExecutionCollection, error) {
	if ctx == nil || clock == nil {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !runtimeCatalogBoundedText(req.ProfileID, 128) || req.ExpectedStateVersion.ValidateCommitted() != nil ||
		!validConfigurationRevision(req.ExpectedConfigurationRevision) || !validConfigurationRevision(req.CatalogIdentitySHA256) ||
		req.ExpectedCollectionEpoch == 0 || len(req.PreparedLeases) > runtimeTemporaryTargetActiveLimit {
		return nil, ErrRuntimeTemporaryTargetRouteObservation
	}
	leases := append([]*RuntimeTemporaryTargetScopedExecutionLease{}, req.PreparedLeases...)
	ctx, cancel := context.WithTimeout(ctx, runtimeEnhancementCollectionBudget)
	defer cancel()
	store := s.stateStore()
	if !store.mu.TryLock() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return nil, errRuntimeTemporaryTargetScopedCollectionAdmissionBusy
	}
	defer store.mu.Unlock()
	now := clock()
	if err := runtimeTemporaryTargetClockLocked(store, now.UnixMilli()); err != nil {
		return nil, err
	}
	if err := reconcileRuntimeTemporaryTargetExpiryLocked(store, now.UnixMilli()); err != nil {
		return nil, err
	}
	if err := reconcileRuntimeTemporaryTargetScopedGrantStateLocked(store, now.UnixMilli()); err != nil {
		return nil, err
	}
	if req.ExpectedStateVersion != store.versionLocked() || req.ExpectedCollectionEpoch != temporaryScopedCollectionEpochLocked(store) ||
		store.state.EnhancementGrants == nil || store.durabilityUncertain {
		return nil, ErrRuntimeTemporaryTargetRouteConflict
	}
	config, err := runtimeBindingConfigLocked(store, req.ProfileID, now.UnixMilli())
	if err != nil || config.ConfigurationRevision != req.ExpectedConfigurationRevision {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	accepted, err := runtimeCatalogCurrentLocked(ctx, store, config, req.CatalogIdentitySHA256)
	if err != nil {
		return nil, err
	}
	reader, hasReader := accepted.Reader.(RuntimeEnhancementCaptureReader)
	validator, hasValidator := accepted.Reader.(RuntimeEnhancementExecutionSourceValidator)
	if !hasReader || !hasValidator {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	capture, err := reader.ReadRuntimeEnhancementCapture(ctx, accepted.CaptureID, accepted.Publication)
	if err != nil {
		return nil, err
	}
	// The first native read may issue this capture during the call. Validate
	// its original window at the actual post-read clock, not the earlier start.
	// This neither refreshes a source nor extends any lease/record deadline.
	capturedClockFloor := runtimeEnhancementAuthorityClockFloorLocked(store)
	capturedClockEpoch := runtimeEnhancementAuthorityClockEpochLocked(store)
	capturedAt := clock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if capture.SchemaVersion != 1 || !capture.Complete || capture.CatalogCaptureID != accepted.CaptureID || capture.Publication != accepted.Publication ||
		!runtimeCatalogBoundedText(capture.CaptureID, 256) || capture.IssuedAtUnixMS <= 0 || capture.ValidUntilUnixMS <= capture.IssuedAtUnixMS ||
		capture.ValidUntilUnixMS-capture.IssuedAtUnixMS > 30_000 || capturedAt.Before(now) ||
		capturedAt.UnixMilli() < capture.IssuedAtUnixMS || capturedAt.UnixMilli() >= capture.ValidUntilUnixMS ||
		capturedAt.UnixMilli() < capturedClockFloor || capturedAt.UnixMilli() < store.state.EnhancementGrants.ClockUnixMS {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	if err := runtimeTemporaryTargetClockLocked(store, capturedAt.UnixMilli()); err != nil {
		return nil, err
	}
	source := RuntimeEnhancementExecutionSourceReference{CatalogCaptureID: capture.CatalogCaptureID, CaptureID: capture.CaptureID,
		Publication: capture.Publication, IssuedAtUnixMS: capture.IssuedAtUnixMS, ValidUntilUnixMS: capture.ValidUntilUnixMS}
	deadline := capture.ValidUntilUnixMS
	for _, lease := range leases {
		if lease == nil || lease.private == nil {
			return nil, ErrRuntimeTemporaryTargetRouteSource
		}
		deadline = min(deadline, lease.private.validUntil)
	}
	p := &runtimeTemporaryTargetScopedExecutionCollection{store: store, catalog: accepted, contentSHA256: config.Profile.ContentSHA256,
		allowPending: allowPending,
		grantEpoch:   store.state.EnhancementGrants.Epoch, lastGeneration: store.versionLocked().Generation, leases: leases,
		source: source, validator: validator, clock: clock, issued: capturedAt,
		binding: RuntimeTemporaryTargetScopedExecutionCollectionBinding{ProfileID: req.ProfileID, ConfigurationRevision: req.ExpectedConfigurationRevision,
			CatalogIdentitySHA256: req.CatalogIdentitySHA256, SourceStateVersion: store.versionLocked(), Publication: accepted.Publication,
			CollectionEpoch: req.ExpectedCollectionEpoch, CatalogCaptureID: accepted.CaptureID, CaptureID: capture.CaptureID,
			IssuedAtUnixMS: capturedAt.UnixMilli(), ValidUntilUnixMS: deadline}}
	if allowPending && store.state.RuntimeTemporaryTargetRoutes != nil {
		prepared := make(map[string]bool, len(leases))
		for _, lease := range leases {
			if lease.private.stored.Scoped != nil {
				prepared[lease.private.stored.Scoped.RecordID] = true
			}
		}
		for _, r := range store.state.RuntimeTemporaryTargetRoutes.Records {
			if r.Scoped == nil || r.Scoped.ProfileID != req.ProfileID || r.State != RuntimeTemporaryTargetActive {
				continue
			}
			p.slots = append(p.slots, RuntimeTemporaryTargetScopedStateSlot{RecordID: r.Scoped.RecordID, RecordRevision: r.Scoped.Revision,
				RecordSHA256: r.Scoped.IdentitySHA256, Target: temporaryStoredTarget(r), ExpiresAtUnixMS: r.Scoped.ExpiresAtUnixMS,
				SlotRevision: runtimeTemporaryTargetSlotRevision(store.state.RuntimeTemporaryTargetRoutes, store.version.Lineage, req.ProfileID, temporaryStoredTarget(r)),
				Prepared:     prepared[r.Scoped.RecordID]})
		}
	}
	if !temporaryScopedCollectionCoreCurrentWithFloorLocked(p, capturedAt, capturedClockFloor, capturedClockEpoch) {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	if err := validator.ValidateRuntimeEnhancementExecutionSource(ctx, source); err != nil {
		return nil, err
	}
	afterClockFloor := runtimeEnhancementAuthorityClockFloorLocked(store)
	afterClockEpoch := runtimeEnhancementAuthorityClockEpochLocked(store)
	after := clock()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if after.Before(capturedAt) || store.versionLocked() != req.ExpectedStateVersion || !temporaryScopedCollectionCoreCurrentWithFloorLocked(p, after, afterClockFloor, afterClockEpoch) {
		return nil, ErrRuntimeTemporaryTargetRouteSource
	}
	sort.Slice(leases, func(i, j int) bool {
		return leases[i].private.stored.Scoped.RecordID < leases[j].private.stored.Scoped.RecordID
	})
	return &RuntimeTemporaryTargetScopedExecutionCollection{private: p}, nil
}
