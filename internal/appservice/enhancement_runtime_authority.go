package appservice

import (
	"math"
	"reflect"
	"slices"
	"sync/atomic"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// Process-local committed authority, never serialized or caller supplied.
// Writers own depth/reconciledEpoch under stateStore.mu; readers use atomics.
type runtimeEnhancementAuthority struct {
	head                   atomic.Pointer[runtimeEnhancementAuthorityHead]
	fence                  atomic.Uint64
	clockEpoch             atomic.Uint64
	clockFloor             atomic.Int64
	exhausted              atomic.Bool
	depth                  uint32
	reconciledEpoch        uint64
	runtimeEvidenceDepth   uint32
	runtimeEvidenceHead    *runtimeEnhancementAuthorityHead
	runtimeOnlyUncertainty bool
}

type runtimeEnhancementAuthorityHead struct {
	repairs                                             *runtimeRepairAuthority
	version                                             model.StateVersion
	lifecycle                                           stateLifecycle
	durabilityUncertain                                 bool
	runtimeOnlyUncertainty                              bool
	grantExists                                         bool
	grantEpoch                                          uint64
	grantClock                                          int64
	slotCount, committedCount                           int
	catalog                                             *runtimeCatalogAccepted
	catalogCaptureID, catalogIdentity, catalogProfileID string
	publication                                         RuntimeCatalogPublication
	profiles                                            map[string]runtimeEnhancementAuthorityProfile
	slots                                               map[string]runtimeEnhancementAuthoritySlot
	anchors                                             map[string]enhancementGrantCommittedAnchor
	clockEpoch                                          uint64
	shapeValid                                          bool
}

type runtimeEnhancementAuthorityProfile struct {
	contentHash, referenceHash string
	profilePresent             bool
	controlRevision            uint64
	paused                     []routing.TargetIdentity
}
type runtimeEnhancementAuthoritySlot struct {
	profileID, scopeHash string
	slotRevision         uint64
	recordID             string
	recordRevision       uint64
	recordIdentity       string
	source               model.EnhancementGrantSource
	expires              int64
}

type runtimeEnhancementAuthorityMutation struct {
	authority *runtimeEnhancementAuthority
	previous  *runtimeEnhancementAuthorityHead
	outer     bool
}

type runtimeEnhancementAuthorityRuntimeEvidenceMutation struct {
	authority *runtimeEnhancementAuthority
	outer     bool
}

type runtimeEnhancementControlClockSample struct {
	at    time.Time
	floor int64
	epoch uint64
}

func (runtimeEnhancementControlClockSample) MarshalJSON() ([]byte, error) {
	return nil, ErrRuntimeEnhancementExecution
}
func (*runtimeEnhancementControlClockSample) UnmarshalJSON([]byte) error {
	return ErrRuntimeEnhancementExecution
}

func sampleRuntimeEnhancementControlClockLocked(store *stateStore, clock func() time.Time) runtimeEnhancementControlClockSample {
	sample := runtimeEnhancementControlClockSample{floor: runtimeEnhancementAuthorityClockFloorLocked(store)}
	sample.epoch = runtimeEnhancementAuthorityClockEpochLocked(store)
	if clock == nil {
		return sample
	}
	sample.at = clock()
	return sample
}

func beginRuntimeEnhancementAuthorityRuntimeEvidenceMutationLocked(store *stateStore) runtimeEnhancementAuthorityRuntimeEvidenceMutation {
	if store == nil || store.runtimeAuthority == nil {
		return runtimeEnhancementAuthorityRuntimeEvidenceMutation{}
	}
	a := store.runtimeAuthority
	guard := runtimeEnhancementAuthorityRuntimeEvidenceMutation{authority: a, outer: a.runtimeEvidenceDepth == 0}
	if guard.outer {
		if store.durabilityUncertain {
			// A later typed read/write cannot reclassify an already unknown
			// installed error. Preserve only the original known episode's stamp.
			if !a.runtimeOnlyUncertainty {
				a.runtimeEvidenceHead = nil
			}
		} else {
			a.runtimeEvidenceHead = a.head.Load()
		}
	}
	a.runtimeEvidenceDepth++
	return guard
}

func endRuntimeEnhancementAuthorityRuntimeEvidenceMutationLocked(store *stateStore, guard runtimeEnhancementAuthorityRuntimeEvidenceMutation) {
	if store == nil || guard.authority == nil || store.runtimeAuthority != guard.authority {
		return
	}
	a := guard.authority
	if a.runtimeEvidenceDepth == 0 {
		a.runtimeOnlyUncertainty = false
		a.runtimeEvidenceHead = nil
		publishRuntimeEnhancementAuthorityLocked(store)
		return
	}
	// The final writer state, including its existing inert private view, is
	// complete before this outer evidence scope ends.
	publishRuntimeEnhancementAuthorityLocked(store)
	a.runtimeEvidenceDepth--
	if guard.outer && !store.durabilityUncertain {
		a.runtimeEvidenceHead = nil
	}
}

func newRuntimeEnhancementAuthority() *runtimeEnhancementAuthority {
	a := &runtimeEnhancementAuthority{}
	a.clockEpoch.Store(1)
	a.reconciledEpoch = 1
	return a
}

func runtimeEnhancementAuthorityClockFloorLocked(store *stateStore) int64 {
	if store == nil {
		return 0
	}
	floor := store.enhancementRuntimeClockUnixMS
	if store.runtimeAuthority != nil {
		floor = max(floor, store.runtimeAuthority.clockFloor.Load())
	}
	return floor
}

func runtimeEnhancementAuthorityClockEpochLocked(store *stateStore) uint64 {
	if store == nil || store.runtimeAuthority == nil {
		return 0
	}
	return store.runtimeAuthority.clockEpoch.Load()
}

func syncRuntimeEnhancementAuthorityClockLocked(store *stateStore) bool {
	if store == nil || store.runtimeAuthority == nil {
		return false
	}
	return runtimeEnhancementAuthorityRaiseClock(store.runtimeAuthority, store.enhancementRuntimeClockUnixMS)
}

// bounded CAS, no mutex or I/O. A concurrent later successful sample is not a
// rollback of this caller's earlier valid sample and therefore never poisons.
func runtimeEnhancementAuthorityRaiseClock(a *runtimeEnhancementAuthority, sample int64) bool {
	for attempt := 0; attempt < 16; attempt++ {
		floor := a.clockFloor.Load()
		if sample <= floor {
			return true
		}
		if a.clockFloor.CompareAndSwap(floor, sample) {
			return true
		}
	}
	return false
}

func poisonRuntimeEnhancementAuthorityClock(store *stateStore) {
	if store == nil || store.runtimeAuthority == nil {
		return
	}
	a := store.runtimeAuthority
	for attempt := 0; attempt < 16; attempt++ {
		epoch := a.clockEpoch.Load()
		if epoch == math.MaxUint64 {
			a.exhausted.Store(true)
			a.head.Store(nil)
			return
		}
		if a.clockEpoch.CompareAndSwap(epoch, epoch+1) {
			a.head.Store(nil)
			return
		}
	}
	a.exhausted.Store(true)
	a.head.Store(nil)
}

func reconcileRuntimeEnhancementAuthorityPoisonLocked(store *stateStore) {
	if store == nil || store.runtimeAuthority == nil {
		return
	}
	a := store.runtimeAuthority
	epoch := a.clockEpoch.Load()
	if a.reconciledEpoch != epoch {
		blockCurrentEnhancementConsentResumeLocked(store)
		store.enhancementGrantCommitted = nil
		store.enhancementGrantResume = nil
		a.reconciledEpoch = epoch
	}
}

func beginRuntimeEnhancementAuthorityMutationLocked(store *stateStore) runtimeEnhancementAuthorityMutation {
	if store == nil || store.runtimeAuthority == nil {
		return runtimeEnhancementAuthorityMutation{}
	}
	a := store.runtimeAuthority
	guard := runtimeEnhancementAuthorityMutation{authority: a, outer: a.depth == 0}
	if guard.outer {
		guard.previous = a.head.Load()
		fence := a.fence.Load()
		if fence >= math.MaxUint64-1 {
			a.exhausted.Store(true)
			a.head.Store(nil)
			return runtimeEnhancementAuthorityMutation{}
		}
		a.fence.Store(fence + 1)
	}
	a.depth++
	return guard
}

func beginRuntimeEnhancementAuthorityCandidateMutationLocked(store *stateStore) runtimeEnhancementAuthorityMutation {
	if store == nil || store.runtimeAuthority == nil {
		return runtimeEnhancementAuthorityMutation{}
	}
	a := store.runtimeAuthority
	if a.depth != 0 {
		return beginRuntimeEnhancementAuthorityMutationLocked(store)
	}
	next := buildRuntimeEnhancementAuthorityHeadForStateLocked(store, store.state)
	if runtimeEnhancementAuthorityFactsEqual(a.head.Load(), next) {
		return runtimeEnhancementAuthorityMutation{}
	}
	return beginRuntimeEnhancementAuthorityMutationLocked(store)
}

func endRuntimeEnhancementAuthorityMutationLocked(store *stateStore, guard runtimeEnhancementAuthorityMutation) {
	if guard.authority == nil || store == nil || store.runtimeAuthority != guard.authority {
		return
	}
	a := guard.authority
	if a.depth == 0 {
		a.head.Store(nil)
		return
	}
	a.depth--
	if !guard.outer {
		return
	}
	if a.depth != 0 {
		a.head.Store(nil)
		return
	}
	publishRuntimeEnhancementAuthorityLocked(store)
	fence := a.fence.Load()
	if fence&1 == 1 && fence < math.MaxUint64 {
		a.fence.Store(fence + 1)
	}
}

func publishRuntimeEnhancementAuthorityLocked(store *stateStore) {
	if store == nil || store.runtimeAuthority == nil {
		return
	}
	if store.runtimeAuthority.exhausted.Load() {
		store.runtimeAuthority.head.Store(nil)
		return
	}
	reconcileRuntimeEnhancementAuthorityPoisonLocked(store)
	a := store.runtimeAuthority
	if store.durabilityUncertain {
		candidate := buildRuntimeEnhancementAuthorityHeadForStateLocked(store, store.state)
		knownRuntimeOnly := (a.runtimeEvidenceDepth != 0 || a.runtimeOnlyUncertainty) && a.depth == 0 && runtimeEnhancementAuthorityEvidenceFactsEqual(a.runtimeEvidenceHead, candidate)
		a.runtimeOnlyUncertainty = knownRuntimeOnly
		if !knownRuntimeOnly {
			blockCurrentEnhancementConsentResumeLocked(store)
			store.enhancementGrantCommitted = nil
			store.enhancementGrantResume = nil
			a.runtimeEvidenceHead = nil
		}
	} else {
		a.runtimeOnlyUncertainty = false
		if a.runtimeEvidenceDepth == 0 {
			a.runtimeEvidenceHead = nil
		}
	}
	if !syncRuntimeEnhancementAuthorityClockLocked(store) {
		store.runtimeAuthority.head.Store(nil)
		return
	}
	if store.runtimeAuthority.depth != 0 {
		return
	}
	head := buildRuntimeEnhancementAuthorityHeadLocked(store)
	store.runtimeAuthority.head.Store(head)
}

func buildRuntimeEnhancementAuthorityHeadLocked(store *stateStore) *runtimeEnhancementAuthorityHead {
	state := store.state
	if store.runtimeSavePending && store.runtimeSaveBaseline != nil {
		state = *store.runtimeSaveBaseline
	}
	return buildRuntimeEnhancementAuthorityHeadForStateLocked(store, state)
}

func buildRuntimeEnhancementAuthorityHeadForStateLocked(store *stateStore, state stateFile) *runtimeEnhancementAuthorityHead {
	a := store.runtimeAuthority
	if a == nil {
		return nil
	}
	if a.exhausted.Load() {
		return nil
	}
	h := &runtimeEnhancementAuthorityHead{version: store.versionLocked(), lifecycle: store.lifecycle, durabilityUncertain: store.durabilityUncertain,
		runtimeOnlyUncertainty: a.runtimeOnlyUncertainty,
		catalog:                store.runtimeCatalogAccepted, profiles: map[string]runtimeEnhancementAuthorityProfile{}, slots: map[string]runtimeEnhancementAuthoritySlot{},
		anchors: map[string]enhancementGrantCommittedAnchor{}, clockEpoch: a.clockEpoch.Load(), shapeValid: true, committedCount: len(store.enhancementGrantCommitted)}
	if state.EnhancementGrants != nil {
		h.grantExists = true
		h.grantEpoch = state.EnhancementGrants.Epoch
		h.grantClock = state.EnhancementGrants.ClockUnixMS
		h.slotCount = len(state.EnhancementGrants.Slots)
	}
	if h.committedCount > maxEnhancementGrantCurrent || h.slotCount > maxEnhancementGrantCurrent+maxEnhancementGrantTerminal {
		h.shapeValid = false
		return h
	}
	if h.catalog != nil {
		h.catalogCaptureID = h.catalog.CaptureID
		h.catalogIdentity = h.catalog.Catalog.IdentitySHA256
		h.catalogProfileID = h.catalog.Catalog.Source.Profile.ID
		h.publication = h.catalog.Publication
	}
	profiles := map[string]bool{}
	if h.catalogProfileID != "" {
		profiles[h.catalogProfileID] = true
		h.repairs = committedRepairAuthority(state, h.catalogProfileID, h.version.Lineage)
	}
	for id, anchor := range store.enhancementGrantCommitted {
		if len(anchor.Roots) > maxEnhancementRuntimeRoots {
			h.shapeValid = false
			return h
		}
		anchor.Roots = slices.Clone(anchor.Roots)
		h.anchors[id] = anchor
		profiles[anchor.ProfileID] = true
	}
	// Scan the slots once per publication, not once per committed record.
	if state.EnhancementGrants != nil && len(h.anchors) > 0 {
		for _, slot := range state.EnhancementGrants.Slots {
			if slot.Record == nil || slot.State != model.EnhancementGrantActive {
				continue
			}
			id := slot.Record.ID
			if _, active := h.anchors[id]; !active {
				continue
			}
			if _, duplicate := h.slots[id]; duplicate {
				h.shapeValid = false
				return h
			}
			h.slots[id] = runtimeEnhancementAuthoritySlot{profileID: slot.ProfileID, scopeHash: slot.ScopeSHA256, slotRevision: slot.Revision, recordID: id,
				recordRevision: slot.Record.Revision, recordIdentity: slot.Record.IdentitySHA256, source: slot.Record.Source, expires: slot.Record.ExpiresAtUnixMS}
		}
	}
	if len(profiles) > maxEnhancementGrantCurrent+1 {
		h.shapeValid = false
		return h
	}
	for id := range profiles {
		stored, ok := state.Profiles[id]
		if !ok {
			continue
		}
		p := runtimeEnhancementAuthorityProfile{referenceHash: stored.ContentRef.ContentSHA256, profilePresent: ok && stored.Profile != nil}
		if stored.Profile != nil {
			p.contentHash = stored.Profile.ContentSHA256
		}
		if stored.TransferControls != nil {
			if len(stored.TransferControls.Paused) > maxPausedTransferTargetsPerProfile {
				h.shapeValid = false
				return h
			}
			p.controlRevision = stored.TransferControls.Revision
			p.paused = slices.Clone(stored.TransferControls.Paused)
		}
		h.profiles[id] = p
	}
	return h
}

func runtimeEnhancementAuthorityFactsEqual(a, b *runtimeEnhancementAuthorityHead) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.catalog != b.catalog {
		return false
	}
	x, y := *a, *b
	x.version.Generation, y.version.Generation = 0, 0
	x.grantClock, y.grantClock = 0, 0
	return reflect.DeepEqual(x, y)
}

func runtimeEnhancementAuthorityEvidenceFactsEqual(a, b *runtimeEnhancementAuthorityHead) bool {
	if a == nil || b == nil {
		return false
	}
	if a.catalog != b.catalog {
		return false
	}
	x, y := *a, *b
	x.version.Generation, y.version.Generation = 0, 0
	x.grantClock, y.grantClock = 0, 0
	x.durabilityUncertain, y.durabilityUncertain = false, false
	x.runtimeOnlyUncertainty, y.runtimeOnlyUncertainty = false, false
	return reflect.DeepEqual(x, y)
}

func readRuntimeEnhancementAuthority(store *stateStore) (*runtimeEnhancementAuthorityHead, bool) {
	if store == nil || store.runtimeAuthority == nil {
		return nil, false
	}
	a := store.runtimeAuthority
	if a.exhausted.Load() {
		return nil, false
	}
	fence := a.fence.Load()
	if fence&1 != 0 {
		return nil, false
	}
	head := a.head.Load()
	return head, head != nil && head.clockEpoch == a.clockEpoch.Load() && fence == a.fence.Load()
}
