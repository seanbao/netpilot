package appservice

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

var ErrRuntimeEnhancementBinding = errors.New("enhancement binding: committed native provenance is unavailable or changed")

const maxEnhancementCaptureLifetimeMS = 30_000

// One original root, independently named group roots and an independently
// permitted actual DIRECT root. This is a retained-source bound, not a global
// candidate pool or permission inferred from a group containing DIRECT.
const maxEnhancementRuntimeRoots = maxEnhancementGrantGroups + 2

// The request contains references and CAS fences only, never native facts or
// an assertion that a target matched a rule.
type RuntimeEnhancementBindingRequest struct {
	ProfileID                     string
	RecordID                      string
	ExpectedStateVersion          model.StateVersion
	ExpectedConfigurationRevision string
	CatalogIdentitySHA256         string
}

// These are current read metadata, NOT a dial handle or execution capability.
// A future per-scope executor still needs an independently fenced native
// admission; publishing this object cannot enable shared catalog templates.
type RuntimeEnhancementBinding struct {
	ProfileID             string
	ProfileContentSHA256  string
	RecordID              string
	RecordRevision        uint64
	RecordSHA256          string
	CollectionRevision    string
	SlotRevision          string
	ScopeSHA256           string
	ConfigurationRevision string
	CatalogIdentitySHA256 string
	Publication           RuntimeCatalogPublication
	CatalogCaptureID      string
	CaptureID             string
	IssuedAtUnixMS        int64
	ValidUntilUnixMS      int64
	Scope                 model.EnhancementGrantScope
	Permissions           model.EnhancementGrantPermissions
	Roots                 []RuntimeEnhancementRootBinding
}

// Race authority belongs to this exact committed grant and canonical policy.
func (b RuntimeEnhancementBinding) allowsTLSHelloRace(policy routing.CanonicalPolicySpec) bool {
	return b.Permissions.Hedge != nil && *b.Permissions.Hedge &&
		policy.MaxParallelAttempts == 2 && policy.FallbackPermissions.AllowHedge
}

type RuntimeEnhancementRootBinding struct {
	Name                    string
	Kind                    string
	RuntimeIdentity         string
	SemanticSHA256          string
	MemberSetSHA256         string
	ReachableIdentitySHA256 string
}

// Only the successful non-replay terminal commit creates this process-local
// anchor. It retains at most 18 compact roots, never one full graph per slot.
// Native source epochs and UUIDs, not equal desired/semantic hashes, fence ABA.
type enhancementGrantCommittedAnchor struct {
	ProfileID, RecordID, RecordSHA256, ScopeSHA256 string
	Lineage, ConfigurationRevision, ContentSHA256  string
	SlotRevision, CatalogIdentitySHA256            string
	RecordRevision                                 uint64
	Publication                                    RuntimeCatalogPublication
	NativeRuleSHA256                               string
	Roots                                          []RuntimeEnhancementRootBinding
	TerminalValidated                              time.Time // Pre-disk validation time, not post-disk native attestation.
	ResumedConsent                                 bool      // Fresh semantic validation; never restores old receipt/trial custody.
}

type enhancementGrantResumeCandidate struct {
	ProfileID, OwnerEpoch, Lineage, ConfigurationRevision, RecordSHA256, SlotRevision string
	// A same-session change may recheck consent only against the exact
	// successor returned by the selector. An external change is not eligible.
	SelectorPublication RuntimeCatalogPublication
}

const maxEnhancementConsentOwners = 256

// Keep the durable user's intent separate from the old native execution
// handles. Never scan saved grants to recreate a lost, revoked or blocked
// anchor. Reuse the normal consent checks after a fresh catalog admission.
func prepareSelectorConsentRecheckLocked(store *stateStore, accepted *runtimeCatalogAccepted, previous, next RuntimeCatalogPublication) {
	reconcileRuntimeEnhancementAuthorityPoisonLocked(store)
	valid := !store.durabilityUncertain && store.runtimeAuthority != nil && !store.runtimeAuthority.exhausted.Load() &&
		previous.OwnerEpoch != "" && next.OwnerEpoch == previous.OwnerEpoch && next.ArtifactSHA256 == previous.ArtifactSHA256 &&
		next.NativeEpoch > previous.NativeEpoch && next.RuleRevision == previous.RuleRevision &&
		next.ProxyRevision != "" && next.ProxyRevision != previous.ProxyRevision
	// Two choices can arrive before the first replacement catalog is built.
	// Carry only an unbroken sequence of observed native changes.
	for id, pending := range store.enhancementGrantResume {
		if pending.OwnerEpoch != previous.OwnerEpoch {
			continue
		}
		if !valid || pending.SelectorPublication.NativeEpoch != 0 && pending.SelectorPublication != previous {
			delete(store.enhancementGrantResume, id)
			continue
		}
		pending.SelectorPublication = next
		store.enhancementGrantResume[id] = pending
	}
	if !valid || accepted == nil || accepted.admittedStore != store {
		return
	}
	for id, anchor := range store.enhancementGrantCommitted {
		if anchor.Publication != previous || anchor.ProfileID != accepted.Catalog.Source.Profile.ID ||
			anchor.CatalogIdentitySHA256 != accepted.Catalog.IdentitySHA256 || id != anchor.RecordID {
			continue
		}
		if _, blocked := store.enhancementGrantResumeBlocked[id]; blocked {
			continue
		}
		if _, current := enhancementRuntimeAnchorCurrentLocked(store, anchor); !current {
			continue
		}
		if store.enhancementGrantResume == nil {
			store.enhancementGrantResume = make(map[string]enhancementGrantResumeCandidate)
		}
		store.enhancementGrantResume[id] = enhancementGrantResumeCandidate{
			ProfileID: anchor.ProfileID, OwnerEpoch: previous.OwnerEpoch, Lineage: anchor.Lineage,
			ConfigurationRevision: anchor.ConfigurationRevision, RecordSHA256: anchor.RecordSHA256,
			SlotRevision: anchor.SlotRevision, SelectorPublication: next,
		}
	}
}

// A real successful Host/native admission is the only same-process session
// recovery trigger. An unseen current owner is independently bound to loaded
// bytes/TUN by the trusted reader. Old owners and copied metadata grant nothing.
func admitEnhancementConsentOwnerLocked(store *stateStore, accepted *runtimeCatalogAccepted) {
	reconcileRuntimeEnhancementAuthorityPoisonLocked(store)
	if accepted == nil || accepted.admittedStore != store || store.durabilityUncertain || store.runtimeAuthority == nil ||
		store.runtimeAuthority.exhausted.Load() || store.state.EnhancementGrants == nil {
		return
	}
	owner := accepted.Publication.OwnerEpoch
	if owner == "" {
		return
	}
	profile := accepted.Catalog.Source.Profile.ID
	for id, anchor := range store.enhancementGrantCommitted {
		if anchor.ProfileID == profile && anchor.Publication.OwnerEpoch != owner {
			delete(store.enhancementGrantCommitted, id)
		}
	}
	// Retire the prior owner's unconsumed admission as well as its issued
	// anchors, even when a previously retired owner is presented again.
	for id, candidate := range store.enhancementGrantResume {
		if candidate.ProfileID == profile && candidate.OwnerEpoch != owner {
			delete(store.enhancementGrantResume, id)
		}
	}
	if _, seen := store.enhancementGrantResumeOwners[owner]; seen {
		return
	}
	if len(store.enhancementGrantResumeOwners) >= maxEnhancementConsentOwners {
		return
	}
	if store.enhancementGrantResumeOwners == nil {
		store.enhancementGrantResumeOwners = make(map[string]struct{})
	}
	store.enhancementGrantResumeOwners[owner] = struct{}{}
	active := make(map[string]bool)
	for _, slot := range store.state.EnhancementGrants.Slots {
		if slot.State == model.EnhancementGrantActive && slot.Record != nil {
			active[slot.Record.ID] = true
		}
	}
	for id := range store.enhancementGrantResumeBlocked {
		if !active[id] {
			delete(store.enhancementGrantResumeBlocked, id)
		}
	}
	if store.enhancementGrantResume == nil {
		store.enhancementGrantResume = make(map[string]enhancementGrantResumeCandidate)
	}
	for _, slot := range store.state.EnhancementGrants.Slots {
		if slot.ProfileID != profile || slot.State != model.EnhancementGrantActive || slot.Record == nil {
			continue
		}
		if _, blocked := store.enhancementGrantResumeBlocked[slot.Record.ID]; blocked {
			continue
		}
		if validateEnhancementGrantRecord(*slot.Record) != nil || slot.Record.Source.ProfileID != profile {
			continue
		}
		store.enhancementGrantResume[slot.Record.ID] = enhancementGrantResumeCandidate{ProfileID: profile, OwnerEpoch: owner, Lineage: store.version.Lineage,
			ConfigurationRevision: slot.Record.Source.ConfigurationRevision, RecordSHA256: slot.Record.IdentitySHA256,
			SlotRevision: enhancementGrantSlotRevision(store.state.EnhancementGrants, store.version.Lineage, profile, slot.ScopeSHA256)}
	}
}

func blockCurrentEnhancementConsentResumeLocked(store *stateStore) {
	// Retain no historical record IDs beyond the bounded current active slots.
	blocked := make(map[string]struct{})
	if store.state.EnhancementGrants != nil {
		for _, slot := range store.state.EnhancementGrants.Slots {
			if slot.State == model.EnhancementGrantActive && slot.Record != nil {
				blocked[slot.Record.ID] = struct{}{}
			}
		}
	}
	store.enhancementGrantResumeBlocked = blocked
}

// Called only after normal current SQLite load, profile hydration and optional
// normalization succeed. A recovery checkpoint forks lineage and is not eligible.
func retainLoadedEnhancementGrantCandidates(store *stateStore) {
	if store.state.EnhancementGrants == nil || validateEnhancementGrantBindings(&store.state, store.version.Lineage) != nil {
		return
	}
	store.enhancementGrantResume = make(map[string]enhancementGrantResumeCandidate)
	for _, slot := range store.state.EnhancementGrants.Slots {
		if slot.State == model.EnhancementGrantActive && slot.Record != nil {
			store.enhancementGrantResume[slot.Record.ID] = enhancementGrantResumeCandidate{ProfileID: slot.ProfileID, Lineage: store.version.Lineage,
				ConfigurationRevision: slot.Record.Source.ConfigurationRevision,
				RecordSHA256:          slot.Record.IdentitySHA256,
				SlotRevision:          enhancementGrantSlotRevision(store.state.EnhancementGrants, store.version.Lineage, slot.ProfileID, slot.ScopeSHA256)}
		}
	}
}

// A loaded desired record is only a candidate. Rejoin every persisted semantic
// binding to a NEW trusted current capture before minting fresh runtime UUIDs.
// Missing/busy sources leave the candidate pending; actual desired/semantic
// changes consume it. No Confirm, disk write, old anchor or learning mutation.
func resumeLoadedEnhancementGrantLocked(ctx context.Context, store *stateStore, req RuntimeEnhancementBindingRequest, now time.Time, clock func() time.Time) error {
	pending, ok := store.enhancementGrantResume[req.RecordID]
	if !ok || store.runtimeAuthority == nil {
		return ErrRuntimeEnhancementBinding
	}
	clockEpoch := store.runtimeAuthority.clockEpoch.Load()
	if req.ExpectedStateVersion != store.versionLocked() || req.ProfileID != pending.ProfileID ||
		req.ExpectedConfigurationRevision != pending.ConfigurationRevision || store.durabilityUncertain || ctx.Err() != nil {
		return ErrRuntimeEnhancementBinding
	}
	accepted := store.runtimeCatalogAccepted
	if accepted == nil || accepted.admittedStore != store || accepted.Publication.OwnerEpoch != pending.OwnerEpoch || accepted.Catalog.IdentitySHA256 != req.CatalogIdentitySHA256 {
		return ErrRuntimeEnhancementBinding // An absent/newly pending source is not changed consent.
	}
	if pending.SelectorPublication.NativeEpoch != 0 && accepted.Publication != pending.SelectorPublication {
		delete(store.enhancementGrantResume, req.RecordID)
		return ErrRuntimeEnhancementBinding
	}
	reject := func() error {
		delete(store.enhancementGrantResume, req.RecordID)
		if store.enhancementGrantResumeBlocked == nil {
			store.enhancementGrantResumeBlocked = make(map[string]struct{})
		}
		store.enhancementGrantResumeBlocked[req.RecordID] = struct{}{}
		return ErrRuntimeEnhancementBinding
	}
	slot, valid := enhancementRuntimeSlotLocked(store, req.ProfileID, req.RecordID)
	if !valid || pending.Lineage != store.version.Lineage || validateEnhancementGrantRecord(*slot.Record) != nil ||
		slot.Record.IdentitySHA256 != pending.RecordSHA256 || slot.ScopeSHA256 != enhancementGrantScopeSHA256(slot.Record.Scope) ||
		enhancementGrantSlotRevision(store.state.EnhancementGrants, store.version.Lineage, req.ProfileID, slot.ScopeSHA256) != pending.SlotRevision ||
		slot.Record.Source.ProfileID != req.ProfileID || now.UnixMilli() < slot.Record.CreatedAtUnixMS ||
		slot.Record.ExpiresAtUnixMS != 0 && now.UnixMilli() >= slot.Record.ExpiresAtUnixMS {
		return reject()
	}
	config, err := runtimeBindingConfigLocked(store, req.ProfileID, now.UnixMilli())
	if err != nil || config.ConfigurationRevision != slot.Record.Source.ConfigurationRevision ||
		config.Profile.ContentSHA256 != slot.Record.Source.ContentSHA256 || req.ExpectedConfigurationRevision != config.ConfigurationRevision {
		return reject()
	}
	accepted, err = runtimeCatalogCurrentLocked(ctx, store, config, req.CatalogIdentitySHA256)
	if err != nil {
		return err // No source/timeout may be promoted to a semantic mismatch.
	}
	reader, ok := accepted.Reader.(RuntimeEnhancementCaptureReader)
	if !ok {
		return ErrRuntimeEnhancementBinding
	}
	capture, err := reader.ReadRuntimeEnhancementCapture(ctx, accepted.CaptureID, accepted.Publication)
	if err != nil && ctx.Err() == nil {
		if refresher, ok := accepted.Reader.(RuntimeEnhancementCaptureRefresher); ok {
			capture, err = refresher.RefreshRuntimeEnhancementCapture(ctx, accepted.CaptureID, accepted.Publication)
		}
	}
	if err != nil {
		return err
	}
	after := clock()
	if after.Before(now) || after.UnixMilli() < runtimeEnhancementAuthorityClockFloorLocked(store) ||
		after.UnixMilli() < store.state.EnhancementGrants.ClockUnixMS {
		poisonRuntimeEnhancementAuthorityClock(store)
		reconcileRuntimeEnhancementAuthorityPoisonLocked(store)
		return ErrRuntimeEnhancementBinding
	}
	if ctx.Err() != nil || capture.SchemaVersion != 1 || !capture.Complete || capture.CatalogCaptureID != accepted.CaptureID ||
		capture.Publication != accepted.Publication || capture.IssuedAtUnixMS <= 0 || capture.ValidUntilUnixMS <= capture.IssuedAtUnixMS ||
		capture.ValidUntilUnixMS-capture.IssuedAtUnixMS > maxEnhancementCaptureLifetimeMS || after.UnixMilli() < capture.IssuedAtUnixMS || after.UnixMilli() >= capture.ValidUntilUnixMS {
		return ErrRuntimeEnhancementBinding
	}
	nativeRule := ""
	if rule := enhancementScopeRule(slot.Record.Scope); rule != nil {
		binding, native, err := enhancementReviewRule(store.state, req.ProfileID, accepted, capture, rule.BindingOrdinal)
		if err != nil {
			return err
		}
		for _, dependency := range native.Dependencies {
			if dependency.Kind == routing.RouteDependencyRuleProvider {
				if binding.RuleProviderSemanticSHA256 == "" {
					return ErrRuntimeEnhancementBinding // Current provider proof is not ready; keep original consent pending.
				}
				if rule.RuleProviderSemanticSHA256 == "" {
					return reject() // Legacy permission cannot be upgraded by a matching provider name.
				}
			}
		}
		if !reflect.DeepEqual(binding, *rule) {
			return reject()
		}
		nativeRule = enhancementRuntimeNativeRuleSHA256(&native)
	} else {
		group, err := enhancementReviewGroup(store.state, req.ProfileID, capture, slot.Record.Scope.Group.Name)
		if err != nil {
			return err
		}
		if enhancementGroupBinding(group.Name, group) != *slot.Record.Scope.Group {
			return reject()
		}
	}
	for _, expected := range slot.Record.Permissions.OtherGroups {
		group, err := enhancementReviewGroup(store.state, req.ProfileID, capture, expected.Name)
		if err != nil {
			return err
		}
		if enhancementGroupBinding(group.Name, group) != expected {
			return reject()
		}
	}
	roots, err := enhancementRuntimeRoots(ctx, capture, *slot.Record)
	if err != nil {
		return err
	}
	if err := accepted.Reader.ValidateRuntimeRouteCatalog(ctx, accepted.CaptureID, accepted.Publication); err != nil {
		return err
	}
	if err := validateRuntimeEnhancementBindingCapture(ctx, accepted.Reader, reader, capture); err != nil {
		return err
	}
	completed := clock()
	if completed.Before(after) || completed.UnixMilli() < runtimeEnhancementAuthorityClockFloorLocked(store) {
		poisonRuntimeEnhancementAuthorityClock(store)
		reconcileRuntimeEnhancementAuthorityPoisonLocked(store)
		return ErrRuntimeEnhancementBinding
	}
	if ctx.Err() != nil || completed.UnixMilli() >= capture.ValidUntilUnixMS ||
		slot.Record.ExpiresAtUnixMS != 0 && completed.UnixMilli() >= slot.Record.ExpiresAtUnixMS {
		return ErrRuntimeEnhancementBinding
	}
	if err := accepted.Reader.ValidateRuntimeRouteCatalog(ctx, accepted.CaptureID, accepted.Publication); err != nil {
		return err
	}
	if store.runtimeAuthority.clockEpoch.Load() != clockEpoch || store.enhancementGrantResume[req.RecordID] != pending {
		reconcileRuntimeEnhancementAuthorityPoisonLocked(store)
		return ErrRuntimeEnhancementBinding
	}
	authorityMutation := beginRuntimeEnhancementAuthorityMutationLocked(store)
	defer endRuntimeEnhancementAuthorityMutationLocked(store, authorityMutation)
	if store.enhancementGrantCommitted == nil {
		store.enhancementGrantCommitted = make(map[string]enhancementGrantCommittedAnchor)
	}
	store.enhancementGrantCommitted[req.RecordID] = enhancementGrantCommittedAnchor{ProfileID: req.ProfileID, RecordID: req.RecordID,
		RecordSHA256: pending.RecordSHA256, RecordRevision: slot.Record.Revision, ScopeSHA256: slot.ScopeSHA256,
		Lineage: pending.Lineage, ConfigurationRevision: config.ConfigurationRevision, ContentSHA256: config.Profile.ContentSHA256,
		SlotRevision: pending.SlotRevision, CatalogIdentitySHA256: req.CatalogIdentitySHA256, Publication: accepted.Publication,
		NativeRuleSHA256: nativeRule, Roots: roots, TerminalValidated: completed, ResumedConsent: true}
	delete(store.enhancementGrantResume, req.RecordID)
	return nil
}

func retainCommittedEnhancementGrantLocked(store *stateStore, validated validatedCoreMutation, committed time.Time, observedClockFloor int64, observedClockEpoch uint64) {
	reconcileRuntimeEnhancementAuthorityPoisonLocked(store)
	defer publishRuntimeEnhancementAuthorityLocked(store)
	if validated.request.Operation != CoreMutationConfirmEnhancementGrant || store.durabilityUncertain {
		return
	}
	if store.runtimeAuthority == nil || observedClockEpoch != store.runtimeAuthority.clockEpoch.Load() {
		return // A pre-rollback review cannot mint the replacement clock incarnation.
	}
	p, ok := validated.typedPayload.(confirmEnhancementGrantMutationPayload)
	if !ok {
		return
	}
	lease, ok := store.enhancementGrantPreviews[p.ReviewID]
	if !ok || lease.Review.ReviewSHA256 != p.ReviewSHA256 || !enhancementGrantReviewTimeCurrent(lease, committed) ||
		store.runtimeCatalogAccepted == nil || store.runtimeCatalogAccepted.Publication != lease.Capture.Publication ||
		committed.UnixMilli() < observedClockFloor {
		return
	}
	journal := store.state.MutationJournal[validated.request.LogicalID]
	if journal.State != MutationStateCommitted || journal.Operation != CoreMutationConfirmEnhancementGrant {
		return
	}
	receipt, err := decodeEnhancementGrantMutationReceipt(journal.Result)
	if err != nil || receipt.State != model.EnhancementGrantActive {
		return
	}
	slot, ok := enhancementRuntimeSlotLocked(store, p.ProfileID, receipt.RecordID)
	if !ok || slot.Record.IdentitySHA256 != receipt.RecordSHA256 || slot.Record.Revision != receipt.Revision ||
		slot.Record.ReviewSHA256 != p.ReviewSHA256 || !reflect.DeepEqual(slot.Record.Scope, lease.Scope) ||
		!reflect.DeepEqual(slot.Record.Permissions, lease.Permissions) || lease.SourceVersion.Lineage != store.version.Lineage {
		return
	}
	roots, err := enhancementRuntimeRoots(context.Background(), lease.Capture, *slot.Record)
	if err != nil {
		return // Desired commit remains complete; unknown native provenance grants nothing.
	}
	pruneCommittedEnhancementGrantsLocked(store)
	if store.enhancementGrantCommitted == nil {
		store.enhancementGrantCommitted = make(map[string]enhancementGrantCommittedAnchor)
	}
	if len(store.enhancementGrantCommitted) >= maxEnhancementGrantCurrent {
		return
	}
	authorityMutation := beginRuntimeEnhancementAuthorityMutationLocked(store)
	defer endRuntimeEnhancementAuthorityMutationLocked(store, authorityMutation)
	store.enhancementGrantCommitted[receipt.RecordID] = enhancementGrantCommittedAnchor{
		ProfileID: p.ProfileID, RecordID: receipt.RecordID, RecordRevision: receipt.Revision, RecordSHA256: receipt.RecordSHA256,
		ScopeSHA256: slot.ScopeSHA256, Lineage: store.version.Lineage, ConfigurationRevision: slot.Record.Source.ConfigurationRevision,
		ContentSHA256: slot.Record.Source.ContentSHA256, SlotRevision: receipt.SlotRevision,
		CatalogIdentitySHA256: store.runtimeCatalogAccepted.Catalog.IdentitySHA256, Publication: lease.Capture.Publication,
		NativeRuleSHA256: enhancementRuntimeNativeRuleSHA256(lease.NativeRule), Roots: roots, TerminalValidated: committed,
	}
	store.enhancementRuntimeClockUnixMS = committed.UnixMilli()
	syncRuntimeEnhancementAuthorityClockLocked(store)
}

func enhancementRuntimeSlotLocked(store *stateStore, profileID, recordID string) (model.EnhancementGrantSlot, bool) {
	if store.state.EnhancementGrants == nil {
		return model.EnhancementGrantSlot{}, false
	}
	for _, slot := range store.state.EnhancementGrants.Slots {
		if slot.ProfileID == profileID && slot.Record != nil && slot.Record.ID == recordID && slot.State == model.EnhancementGrantActive {
			return slot, true
		}
	}
	return model.EnhancementGrantSlot{}, false
}

func enhancementRuntimeAnchorCurrentLocked(store *stateStore, a enhancementGrantCommittedAnchor) (model.EnhancementGrantSlot, bool) {
	slot, ok := enhancementRuntimeSlotLocked(store, a.ProfileID, a.RecordID)
	if !ok || store.lifecycle != stateLifecycleOpen || store.version.Lineage != a.Lineage ||
		slot.ScopeSHA256 != a.ScopeSHA256 || slot.Record.Revision != a.RecordRevision || slot.Record.IdentitySHA256 != a.RecordSHA256 ||
		validateEnhancementGrantRecord(*slot.Record) != nil ||
		enhancementGrantSlotRevision(store.state.EnhancementGrants, store.version.Lineage, a.ProfileID, a.ScopeSHA256) != a.SlotRevision {
		return model.EnhancementGrantSlot{}, false
	}
	configuration, err := profileConfigurationRevision(store.state, a.ProfileID, store.version.Lineage)
	return slot, err == nil && configuration == a.ConfigurationRevision && slot.Record.Source.ConfigurationRevision == configuration &&
		slot.Record.Source.ContentSHA256 == a.ContentSHA256 && store.state.Profiles[a.ProfileID].ContentRef.ContentSHA256 == a.ContentSHA256
}

func pruneCommittedEnhancementGrantsLocked(store *stateStore) {
	var authorityMutation runtimeEnhancementAuthorityMutation
	for id, a := range store.enhancementGrantCommitted {
		if _, ok := enhancementRuntimeAnchorCurrentLocked(store, a); !ok {
			if authorityMutation.authority == nil {
				authorityMutation = beginRuntimeEnhancementAuthorityMutationLocked(store)
				defer endRuntimeEnhancementAuthorityMutationLocked(store, authorityMutation)
			}
			delete(store.enhancementGrantCommitted, id)
		}
	}
}

func enhancementRuntimeNativeRuleSHA256(rule *RuntimeCatalogNativeRule) string {
	if rule == nil {
		return ""
	}
	b, _ := json.Marshal(rule)
	return "sha256:" + sha256Hex(b)
}

func enhancementRuntimeRoots(ctx context.Context, capture RuntimeEnhancementCapture, record model.EnhancementGrantRecord) ([]RuntimeEnhancementRootBinding, error) {
	names := []string{}
	if record.Scope.Group != nil {
		names = append(names, record.Scope.Group.Name)
	} else if rule := enhancementScopeRule(record.Scope); rule != nil {
		names = append(names, rule.OriginalAdapter)
	} else {
		return nil, ErrRuntimeEnhancementBinding
	}
	for _, group := range record.Permissions.OtherGroups {
		names = append(names, group.Name)
	}
	if record.Permissions.ProxyToDirect != nil && *record.Permissions.ProxyToDirect && names[0] != "DIRECT" {
		// The boolean permits this direction only. It does not manufacture the
		// native direct actor: retain the exact complete builtin root now.
		direct, err := enhancementReviewRoot(capture, "DIRECT")
		if err != nil || direct.IsGroup || direct.Kind != "Direct" {
			return nil, ErrRuntimeEnhancementBinding
		}
		names = append(names, "DIRECT")
	}
	if len(names) > maxEnhancementRuntimeRoots {
		return nil, ErrRuntimeEnhancementBinding
	}
	sort.Strings(names)
	identities, err := newEnhancementRuntimeIdentityDigester(ctx, capture)
	if err != nil {
		return nil, err
	}
	roots := make([]RuntimeEnhancementRootBinding, 0, len(names))
	for i, name := range names {
		if i != 0 && name == names[i-1] {
			return nil, ErrRuntimeEnhancementBinding
		}
		row, err := enhancementReviewRoot(capture, name)
		if err != nil || !enhancementRuntimeIdentity(row.RuntimeIdentity) {
			return nil, ErrRuntimeEnhancementBinding
		}
		reachable, _, err := identities.visit(row.ObjectID, 0)
		if err != nil {
			return nil, err
		}
		roots = append(roots, RuntimeEnhancementRootBinding{Name: name, Kind: row.Kind, RuntimeIdentity: row.RuntimeIdentity,
			SemanticSHA256: row.SemanticSHA256, MemberSetSHA256: row.MemberSetSHA256, ReachableIdentitySHA256: reachable})
	}
	return roots, nil
}

func enhancementRuntimeIdentity(id string) bool {
	if !strings.HasPrefix(id, "rn1:") || len(id) != 36 {
		return false
	}
	for _, c := range id[4:] {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func (s *Service) PrepareRuntimeEnhancementBinding(ctx context.Context, req RuntimeEnhancementBindingRequest) (RuntimeEnhancementBinding, error) {
	return s.prepareRuntimeEnhancementBinding(ctx, req, time.Now)
}

func (s *Service) prepareRuntimeEnhancementBinding(ctx context.Context, req RuntimeEnhancementBindingRequest, clock func() time.Time) (RuntimeEnhancementBinding, error) {
	var zero RuntimeEnhancementBinding
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if !runtimeCatalogBoundedText(req.ProfileID, 256) || !runtimeCatalogBoundedText(req.RecordID, 128) ||
		req.ExpectedStateVersion.ValidateCommitted() != nil || !validConfigurationRevision(req.ExpectedConfigurationRevision) ||
		!validConfigurationRevision(req.CatalogIdentitySHA256) {
		return zero, ErrRuntimeEnhancementBinding
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	return prepareRuntimeEnhancementBindingLocked(ctx, store, req, clock, 0)
}

// The execution issuer uses this same validation while holding the Core lock;
// no metadata DTO can be passed back in to manufacture execution provenance.
func prepareRuntimeEnhancementBindingLocked(ctx context.Context, store *stateStore, req RuntimeEnhancementBindingRequest, clock func() time.Time, newReviewLead time.Duration) (RuntimeEnhancementBinding, error) {
	reconcileRuntimeEnhancementAuthorityPoisonLocked(store)
	defer publishRuntimeEnhancementAuthorityLocked(store)
	var zero RuntimeEnhancementBinding
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if err := store.ensureWritableLocked(); err != nil {
		return zero, err
	}
	priorClockFloor := runtimeEnhancementAuthorityClockFloorLocked(store)
	now := clock()
	if now.UnixMilli() <= 0 || now.UnixMilli() < priorClockFloor ||
		store.state.EnhancementGrants == nil || now.UnixMilli() < store.state.EnhancementGrants.ClockUnixMS {
		poisonRuntimeEnhancementAuthorityClock(store)
		store.enhancementGrantCommitted = nil
		return zero, ErrRuntimeEnhancementBinding
	}
	store.enhancementRuntimeClockUnixMS = now.UnixMilli()
	syncRuntimeEnhancementAuthorityClockLocked(store)
	pruneCommittedEnhancementGrantsLocked(store)
	a, ok := store.enhancementGrantCommitted[req.RecordID]
	if !ok {
		if err := resumeLoadedEnhancementGrantLocked(ctx, store, req, now, clock); err != nil {
			return zero, err
		}
		a, ok = store.enhancementGrantCommitted[req.RecordID]
		now = clock()
	}
	if !ok || a.ProfileID != req.ProfileID || now.Before(a.TerminalValidated) || now.UnixMilli() < a.TerminalValidated.UnixMilli() ||
		store.durabilityUncertain || req.ExpectedStateVersion != store.versionLocked() || req.ExpectedConfigurationRevision != a.ConfigurationRevision ||
		req.CatalogIdentitySHA256 != a.CatalogIdentitySHA256 {
		return zero, ErrRuntimeEnhancementBinding
	}
	reject := func(err error) (RuntimeEnhancementBinding, error) {
		if errors.Is(err, ErrRuntimeCatalogReadUnavailable) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return zero, err
		}
		retireEnhancementAnchorLocked(store, req.RecordID)
		return zero, err
	}
	config, err := runtimeBindingConfigLocked(store, req.ProfileID, now.UnixMilli())
	if err != nil {
		return reject(err)
	}
	accepted, err := runtimeCatalogCurrentLocked(ctx, store, config, req.CatalogIdentitySHA256)
	if err != nil && (ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)) {
		return zero, err
	}
	if err != nil {
		return reject(err)
	}
	if accepted.Publication != a.Publication {
		return reject(ErrRuntimeEnhancementBinding)
	}
	reader, ok := accepted.Reader.(RuntimeEnhancementCaptureReader)
	if !ok {
		return reject(ErrRuntimeEnhancementBinding)
	}
	metadataFailure := func(cause error) (RuntimeEnhancementBinding, error) {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		// A graph-slot expiry/replacement may be refreshed, but a simultaneous
		// parent source/owner change permanently consumes the old anchor.
		if err := accepted.Reader.ValidateRuntimeRouteCatalog(ctx, accepted.CaptureID, accepted.Publication); err != nil {
			return reject(err)
		}
		return zero, cause
	}
	capture, err := reader.ReadRuntimeEnhancementCapture(ctx, accepted.CaptureID, accepted.Publication)
	// A new review after a completed comparison has independent proof. Reading
	// an almost-expired metadata slot would leave only milliseconds to confirm.
	// Only this explicit request may roll a still-current inspection forward.
	// Existing previews, stored directives and their evidence keep their clocks.
	if err == nil && newReviewLead > 0 && capture.ValidUntilUnixMS <= now.Add(newReviewLead).UnixMilli() {
		if capture.SchemaVersion != 1 || !capture.Complete || capture.CatalogCaptureID != accepted.CaptureID || capture.Publication != a.Publication ||
			capture.IssuedAtUnixMS <= 0 || capture.ValidUntilUnixMS <= capture.IssuedAtUnixMS || capture.ValidUntilUnixMS-capture.IssuedAtUnixMS > maxEnhancementCaptureLifetimeMS {
			return metadataFailure(ErrRuntimeEnhancementBinding)
		}
		err = ErrRuntimeEnhancementBinding
	}
	if err != nil {
		// Only this explicit committed-anchor lane may request a NEW read
		// window. It never renews an old preview or recreates a lost anchor.
		if refresher, ok := accepted.Reader.(RuntimeEnhancementCaptureRefresher); ok && ctx.Err() == nil {
			capture, err = refresher.RefreshRuntimeEnhancementCapture(ctx, accepted.CaptureID, accepted.Publication)
		}
		if err != nil {
			return metadataFailure(err)
		}
	}
	priorAfterClockFloor := runtimeEnhancementAuthorityClockFloorLocked(store)
	after := clock()
	if after.Before(now) || after.UnixMilli() < priorAfterClockFloor || after.Before(a.TerminalValidated) {
		poisonRuntimeEnhancementAuthorityClock(store)
		store.enhancementGrantCommitted = nil
		return zero, ErrRuntimeEnhancementBinding
	}
	store.enhancementRuntimeClockUnixMS = after.UnixMilli()
	syncRuntimeEnhancementAuthorityClockLocked(store)
	if capture.SchemaVersion != 1 || !capture.Complete || capture.CatalogCaptureID != accepted.CaptureID || capture.Publication != a.Publication ||
		capture.IssuedAtUnixMS <= 0 || capture.ValidUntilUnixMS <= capture.IssuedAtUnixMS || capture.ValidUntilUnixMS-capture.IssuedAtUnixMS > maxEnhancementCaptureLifetimeMS ||
		after.UnixMilli() < capture.IssuedAtUnixMS || after.UnixMilli() >= capture.ValidUntilUnixMS {
		return zero, ErrRuntimeEnhancementBinding
	}
	if newReviewLead > 0 && after.Add(newReviewLead).UnixMilli() >= capture.ValidUntilUnixMS {
		return metadataFailure(ErrRuntimeEnhancementBinding)
	}
	slot, ok := enhancementRuntimeAnchorCurrentLocked(store, a)
	if !ok {
		return reject(ErrRuntimeEnhancementBinding)
	}
	if slot.Record.ExpiresAtUnixMS != 0 && after.UnixMilli() >= slot.Record.ExpiresAtUnixMS {
		return reject(ErrRuntimeEnhancementBinding)
	}
	binding, err := bindEnhancementScope(ctx, store, accepted, capture, a, slot, enhancementGrantCollectionRevision(store.state.EnhancementGrants, store.version.Lineage))
	if err != nil {
		return reject(err)
	}
	if err := accepted.Reader.ValidateRuntimeRouteCatalog(ctx, accepted.CaptureID, accepted.Publication); err != nil {
		return reject(err)
	}
	if err := validateRuntimeEnhancementBindingCapture(ctx, accepted.Reader, reader, capture); err != nil {
		return metadataFailure(err)
	}
	if err := accepted.Reader.ValidateRuntimeRouteCatalog(ctx, accepted.CaptureID, accepted.Publication); err != nil {
		return reject(err)
	}
	priorCompletedClockFloor := runtimeEnhancementAuthorityClockFloorLocked(store)
	completed := clock()
	if completed.Before(after) || completed.UnixMilli() < priorCompletedClockFloor {
		poisonRuntimeEnhancementAuthorityClock(store)
		store.enhancementGrantCommitted = nil
		return zero, ErrRuntimeEnhancementBinding
	}
	store.enhancementRuntimeClockUnixMS = completed.UnixMilli()
	syncRuntimeEnhancementAuthorityClockLocked(store)
	if completed.UnixMilli() >= capture.ValidUntilUnixMS || ctx.Err() != nil {
		return zero, ErrRuntimeEnhancementBinding
	}
	return binding, nil
}

// The same per-record authorization is used by both single and whole-set
// issuance. The private parent and child are frozen by the caller. No record
// may choose a different graph, root, direction or related group.
func bindEnhancementScope(ctx context.Context, store *stateStore, accepted *runtimeCatalogAccepted, capture RuntimeEnhancementCapture, a enhancementGrantCommittedAnchor, slot model.EnhancementGrantSlot, collectionRevision string) (RuntimeEnhancementBinding, error) {
	var zero RuntimeEnhancementBinding
	roots, err := enhancementRuntimeRoots(ctx, capture, *slot.Record)
	if err != nil {
		if cancelled := ctx.Err(); cancelled != nil {
			return zero, cancelled
		}
		return zero, err
	}
	if !reflect.DeepEqual(roots, a.Roots) {
		return zero, ErrRuntimeEnhancementBinding
	}
	if rule := enhancementScopeRule(slot.Record.Scope); rule != nil {
		binding, native, err := enhancementReviewRule(store.state, a.ProfileID, accepted, capture, rule.BindingOrdinal)
		if err != nil || !reflect.DeepEqual(binding, *rule) || enhancementRuntimeNativeRuleSHA256(&native) != a.NativeRuleSHA256 {
			return zero, ErrRuntimeEnhancementBinding
		}
	} else {
		group, err := enhancementReviewGroup(store.state, a.ProfileID, capture, slot.Record.Scope.Group.Name)
		if err != nil || enhancementGroupBinding(slot.Record.Scope.Group.Name, group) != *slot.Record.Scope.Group {
			return zero, ErrRuntimeEnhancementBinding
		}
	}
	for _, expected := range slot.Record.Permissions.OtherGroups {
		group, err := enhancementReviewGroup(store.state, a.ProfileID, capture, expected.Name)
		if err != nil || enhancementGroupBinding(expected.Name, group) != expected {
			return zero, ErrRuntimeEnhancementBinding
		}
	}
	r := cloneEnhancementGrantRecord(*slot.Record)
	return RuntimeEnhancementBinding{ProfileID: a.ProfileID, ProfileContentSHA256: a.ContentSHA256, RecordID: a.RecordID, RecordRevision: a.RecordRevision, RecordSHA256: a.RecordSHA256,
		CollectionRevision: collectionRevision, SlotRevision: a.SlotRevision,
		ScopeSHA256: a.ScopeSHA256, ConfigurationRevision: a.ConfigurationRevision, CatalogIdentitySHA256: a.CatalogIdentitySHA256,
		Publication: a.Publication, CatalogCaptureID: capture.CatalogCaptureID, CaptureID: capture.CaptureID,
		IssuedAtUnixMS: capture.IssuedAtUnixMS, ValidUntilUnixMS: capture.ValidUntilUnixMS, Scope: r.Scope, Permissions: r.Permissions,
		Roots: append([]RuntimeEnhancementRootBinding{}, roots...)}, nil
}

func validateRuntimeEnhancementBindingCapture(ctx context.Context, source RuntimeCatalogReader, reader RuntimeEnhancementCaptureReader, capture RuntimeEnhancementCapture) error {
	if exact, ok := source.(RuntimeEnhancementCaptureBindingValidator); ok {
		return exact.ValidateRuntimeEnhancementCaptureBinding(ctx, capture)
	}
	return reader.ValidateRuntimeEnhancementCapture(ctx, capture.CaptureID, capture.CatalogCaptureID, capture.Publication)
}

func retireEnhancementAnchorLocked(store *stateStore, id string) {
	authorityMutation := beginRuntimeEnhancementAuthorityMutationLocked(store)
	defer endRuntimeEnhancementAuthorityMutationLocked(store, authorityMutation)
	delete(store.enhancementGrantCommitted, id)
}
