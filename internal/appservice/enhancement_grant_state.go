package appservice

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strings"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

const (
	enhancementGrantSchema             uint32 = 1
	maxEnhancementGrantCurrent                = 64
	maxEnhancementGrantTerminal               = 128
	maxEnhancementGrantGroups                 = 16
	maxEnhancementGrantRecordBytes            = 16 << 10
	maxEnhancementGrantCollectionBytes        = 4 << 20
)

var ErrEnhancementGrantState = errors.New("enhancement grant: invalid desired state")

func cloneEnhancementGrants(value *model.EnhancementGrantCollection) *model.EnhancementGrantCollection {
	if value == nil {
		return nil
	}
	cloned := *value
	cloned.Migration = cloneStateMap(value.Migration)
	cloned.Slots = cloneStateSlice(value.Slots)
	for i := range cloned.Slots {
		if value.Slots[i].Record != nil {
			r := cloneEnhancementGrantRecord(*value.Slots[i].Record)
			cloned.Slots[i].Record = &r
		}
	}
	return &cloned
}

func cloneEnhancementGrantRecord(r model.EnhancementGrantRecord) model.EnhancementGrantRecord {
	if r.Scope.Rule != nil {
		v := cloneEnhancementGrantRule(*r.Scope.Rule)
		r.Scope.Rule = &v
	}
	if r.Scope.Target != nil {
		v := *r.Scope.Target
		v.Rule = cloneEnhancementGrantRule(v.Rule)
		r.Scope.Target = &v
	}
	if r.Scope.Group != nil {
		v := *r.Scope.Group
		r.Scope.Group = &v
	}
	r.Permissions.OtherGroups = cloneStateSlice(r.Permissions.OtherGroups)
	for _, p := range []**bool{&r.Permissions.WithinOriginalGroup, &r.Permissions.DirectToProxy, &r.Permissions.ProxyToDirect, &r.Permissions.ActiveProbe, &r.Permissions.Hedge} {
		if *p != nil {
			v := **p
			*p = &v
		}
	}
	return r
}

func cloneEnhancementGrantRule(r model.EnhancementGrantRuleBinding) model.EnhancementGrantRuleBinding {
	if r.OriginalGroup != nil {
		v := *r.OriginalGroup
		r.OriginalGroup = &v
	}
	return r
}

// Only initialization or an explicitly identified old-format migration may
// materialize missing metadata. Schema28 loads must reject missing collections.
func materializeEnhancementGrantState(state *stateFile) {
	if state.EnhancementGrants != nil {
		return
	}
	v := &model.EnhancementGrantCollection{SchemaVersion: enhancementGrantSchema, Epoch: 1,
		Migration: map[string]model.EnhancementMigrationReview{}, Slots: []model.EnhancementGrantSlot{}}
	for id := range state.Profiles {
		v.Migration[id] = model.EnhancementMigrationReview{State: model.EnhancementMigrationPendingReview, Reason: "legacy_intent_requires_explicit_scope_review"}
	}
	state.EnhancementGrants = v
}

func enhancementGrantScopeSHA256(scope model.EnhancementGrantScope) string {
	b, _ := json.Marshal(struct {
		Domain string                      `json:"domain"`
		Scope  model.EnhancementGrantScope `json:"scope"`
	}{"netpilot-enhancement-scope-v1", scope})
	return "sha256:" + sha256Hex(b)
}

func enhancementGrantRecordSHA256(record model.EnhancementGrantRecord) string {
	record.IdentitySHA256 = ""
	b, _ := json.Marshal(struct {
		Domain string                       `json:"domain"`
		Record model.EnhancementGrantRecord `json:"record"`
	}{"netpilot-enhancement-record-v1", record})
	return "sha256:" + sha256Hex(b)
}

func validateEnhancementGrantGroup(g model.EnhancementGrantGroupBinding) bool {
	return runtimeCatalogBoundedText(g.Name, 256) && validConfigurationRevision(g.SemanticSHA256) && validConfigurationRevision(g.MemberSetSHA256)
}

func validateEnhancementGrantRule(r model.EnhancementGrantRuleBinding) bool {
	if r.RuleProviderSemanticSHA256 != "" && !validConfigurationRevision(r.RuleProviderSemanticSHA256) {
		return false
	}
	if !runtimeCatalogBoundedText(r.RuleSpace, 256) || r.BindingOrdinal >= routing.MaxRouteCatalogBindings || !validConfigurationRevision(r.RuleFingerprint) ||
		!runtimeCatalogBoundedText(r.Kind, 64) || r.Value != "" && !runtimeCatalogBoundedText(r.Value, 1024) || !validConfigurationRevision(r.OriginalAdapterSHA256) {
		return false
	}
	switch r.OriginalAdapterType {
	case "direct":
		return r.OriginalAdapter == "DIRECT" && r.OriginalGroup == nil
	case "node":
		return runtimeCatalogBoundedText(r.OriginalAdapter, 256) && r.OriginalGroup == nil
	case "group":
		return runtimeCatalogBoundedText(r.OriginalAdapter, 256) && r.OriginalGroup != nil && r.OriginalGroup.Name == r.OriginalAdapter && validateEnhancementGrantGroup(*r.OriginalGroup)
	default:
		return false
	}
}

// The legacy field alone remains a stored intent, even on an otherwise
// eligible rule. Check the *origin* as well as the direction of consent.
func backgroundGrantMatches(s model.EnhancementGrantScope, p model.EnhancementGrantPermissions) bool {
	if !p.BackgroundHandshake {
		return true
	}
	if !p.AllowsBackgroundHandshake() {
		return false
	}
	if s.Kind == "group" {
		return s.Group != nil && p.ProxyToDirect != nil && *p.ProxyToDirect
	}
	rule := enhancementScopeRule(s)
	if rule == nil || !strings.EqualFold(rule.Kind, "MATCH") || rule.Value != "" || rule.RuleSpace != "main" {
		return false
	}
	if s.Kind == "target" && (s.Target.Protocol != "tcp" || s.Target.Kind != "domain") {
		return false
	}
	if rule.OriginalAdapterType == "direct" {
		return rule.OriginalAdapter == "DIRECT" && p.DirectToProxy != nil && *p.DirectToProxy && len(p.OtherGroups) == 1
	}
	return rule.OriginalAdapterType == "group" && rule.OriginalGroup != nil && p.ProxyToDirect != nil && *p.ProxyToDirect
}

func validateEnhancementGrantRecord(r model.EnhancementGrantRecord) error {
	if r.SchemaVersion != enhancementGrantSchema || !runtimeCatalogBoundedText(r.ID, 128) || r.Revision == 0 ||
		!runtimeCatalogBoundedText(r.Source.ProfileID, 256) || !validConfigurationRevision(r.Source.ContentSHA256) ||
		!validConfigurationRevision(r.Source.ConfigurationRevision) || !validConfigurationRevision(r.ReviewSHA256) ||
		r.CreatedAtUnixMS <= 0 || r.ExpiresAtUnixMS < 0 || r.ExpiresAtUnixMS != 0 && r.ExpiresAtUnixMS <= r.CreatedAtUnixMS ||
		r.Origin != "explicit_review_confirm" {
		return ErrEnhancementGrantState
	}
	arms := 0
	if r.Scope.Rule != nil {
		arms++
	}
	if r.Scope.Target != nil {
		arms++
	}
	if r.Scope.Group != nil {
		arms++
	}
	if arms != 1 {
		return ErrEnhancementGrantState
	}
	var originalGroup *model.EnhancementGrantGroupBinding
	switch r.Scope.Kind {
	case "rule":
		if r.Scope.Rule == nil || !validateEnhancementGrantRule(*r.Scope.Rule) {
			return ErrEnhancementGrantState
		}
		originalGroup = r.Scope.Rule.OriginalGroup
	case "target":
		if r.Scope.Target == nil || !validateEnhancementGrantRule(r.Scope.Target.Rule) {
			return ErrEnhancementGrantState
		}
		t := r.Scope.Target
		if routing.ValidateTargetIdentity(routing.TargetIdentity{Kind: routing.TargetKind(t.Kind), Value: t.Value, Port: t.Port, Protocol: routing.TargetProtocol(t.Protocol), Family: routing.TargetAddressFamily(t.Family)}) != nil {
			return ErrEnhancementGrantState
		}
		originalGroup = t.Rule.OriginalGroup
	case "group":
		if r.Scope.Group == nil || !validateEnhancementGrantGroup(*r.Scope.Group) {
			return ErrEnhancementGrantState
		}
		originalGroup = r.Scope.Group
	default:
		return ErrEnhancementGrantState
	}
	p := r.Permissions
	if p.WithinOriginalGroup == nil || p.DirectToProxy == nil || p.ProxyToDirect == nil || p.ActiveProbe == nil || p.Hedge == nil ||
		p.OtherGroups == nil || len(p.OtherGroups) > maxEnhancementGrantGroups || *p.WithinOriginalGroup && originalGroup == nil ||
		!backgroundGrantMatches(r.Scope, p) {
		return ErrEnhancementGrantState
	}
	seen := map[string]bool{}
	for _, g := range p.OtherGroups {
		if !validateEnhancementGrantGroup(g) || seen[g.Name] || originalGroup != nil && g.Name == originalGroup.Name {
			return ErrEnhancementGrantState
		}
		seen[g.Name] = true
	}
	if r.IdentitySHA256 != enhancementGrantRecordSHA256(r) {
		return ErrEnhancementGrantState
	}
	b, err := json.Marshal(r)
	if err != nil || len(b) > maxEnhancementGrantRecordBytes {
		return ErrEnhancementGrantState
	}
	return nil
}

func validateEnhancementGrantState(state *stateFile) error {
	v := state.EnhancementGrants
	if v == nil || v.SchemaVersion != enhancementGrantSchema || v.Epoch == 0 || v.ClockUnixMS < 0 || v.Migration == nil || v.Slots == nil ||
		len(v.Migration) != len(state.Profiles) || len(v.Migration) > maxProfiles || len(v.Slots) > maxEnhancementGrantCurrent+maxEnhancementGrantTerminal {
		return ErrEnhancementGrantState
	}
	for id := range state.Profiles {
		m, ok := v.Migration[id]
		if !ok || m.State != model.EnhancementMigrationPendingReview || !runtimeCatalogBoundedText(m.Reason, 128) {
			return ErrEnhancementGrantState
		}
	}
	seenSlots, seenRecords := map[string]bool{}, map[string]bool{}
	current, terminal := 0, 0
	for _, slot := range v.Slots {
		key := slot.ProfileID + "\x00" + slot.ScopeSHA256
		if !runtimeCatalogBoundedText(slot.ProfileID, 256) || !validConfigurationRevision(slot.ScopeSHA256) || seenSlots[key] ||
			slot.Revision == 0 || slot.Revision > v.Epoch || slot.ChangedAtUnixMS <= 0 || slot.ChangedAtUnixMS > v.ClockUnixMS || !runtimeCatalogBoundedText(slot.Reason, 128) {
			return ErrEnhancementGrantState
		}
		seenSlots[key] = true
		switch slot.State {
		case model.EnhancementGrantActive, model.EnhancementGrantNeedsReview, model.EnhancementGrantImportedPendingReview:
			current++
			if state.Profiles[slot.ProfileID].Profile == nil || slot.Record == nil {
				return ErrEnhancementGrantState
			}
		case model.EnhancementGrantRevoked, model.EnhancementGrantExpired:
			terminal++
		default:
			return ErrEnhancementGrantState
		}
		if slot.Record != nil {
			r := *slot.Record
			if validateEnhancementGrantRecord(r) != nil || slot.ScopeSHA256 != enhancementGrantScopeSHA256(r.Scope) ||
				r.CreatedAtUnixMS > slot.ChangedAtUnixMS || seenRecords[slot.ProfileID+"\x00"+r.ID] {
				return ErrEnhancementGrantState
			}
			seenRecords[slot.ProfileID+"\x00"+r.ID] = true
			if slot.State == model.EnhancementGrantActive && (r.Revision > slot.Revision || r.Source.ProfileID != slot.ProfileID || r.Source.ContentSHA256 != state.Profiles[slot.ProfileID].ContentRef.ContentSHA256) {
				return ErrEnhancementGrantState
			}
		}
	}
	if current > maxEnhancementGrantCurrent || terminal > maxEnhancementGrantTerminal {
		return ErrEnhancementGrantState
	}
	b, err := json.Marshal(v)
	if err != nil || len(b) > maxEnhancementGrantCollectionBytes {
		return ErrEnhancementGrantState
	}
	return nil
}

// A valid record digest proves only immutable desired input integrity. Current
// review status additionally belongs to this exact configuration and lineage.
// Neither check establishes native capture or an executable capability.
func validateEnhancementGrantBindings(state *stateFile, lineage string) error {
	if err := validateEnhancementGrantState(state); err != nil {
		return err
	}
	for _, slot := range state.EnhancementGrants.Slots {
		if slot.State != model.EnhancementGrantActive {
			continue
		}
		current, err := profileConfigurationRevision(*state, slot.ProfileID, lineage)
		if err != nil || slot.Record.Source.ConfigurationRevision != current {
			return ErrEnhancementGrantState
		}
	}
	return nil
}

func nextEnhancementGrantEpoch(v *model.EnhancementGrantCollection) (uint64, error) {
	if v.Epoch == math.MaxUint64 {
		return 0, ErrEnhancementGrantState
	}
	v.Epoch++
	return v.Epoch, nil
}

// Private desired-state reducer only; there is no transport confirmation or
// activation API in this slice. In particular this reducer cannot reactivate.
func transitionEnhancementGrantSlot(state *stateFile, lineage, expectedCollection, expectedSlot, profileID, scopeSHA, desiredState, reason string, nowUnixMS int64) error {
	v := cloneEnhancementGrants(state.EnhancementGrants)
	if v == nil || lineage == "" || expectedCollection != enhancementGrantCollectionRevision(v, lineage) ||
		expectedSlot != enhancementGrantSlotRevision(v, lineage, profileID, scopeSHA) || nowUnixMS < v.ClockUnixMS || nowUnixMS <= 0 || !runtimeCatalogBoundedText(reason, 128) {
		return ErrEnhancementGrantState
	}
	if desiredState != model.EnhancementGrantRevoked && desiredState != model.EnhancementGrantExpired && desiredState != model.EnhancementGrantNeedsReview {
		return ErrEnhancementGrantState
	}
	found := false
	for i := range v.Slots {
		slot := &v.Slots[i]
		if slot.ProfileID != profileID || slot.ScopeSHA256 != scopeSHA {
			continue
		}
		if slot.State == model.EnhancementGrantRevoked || slot.State == model.EnhancementGrantExpired {
			return ErrEnhancementGrantState
		}
		epoch, err := nextEnhancementGrantEpoch(v)
		if err != nil {
			return err
		}
		slot.State, slot.Reason, slot.Revision, slot.ChangedAtUnixMS = desiredState, reason, epoch, nowUnixMS
		v.ClockUnixMS = nowUnixMS
		found = true
		break
	}
	if !found {
		return ErrEnhancementGrantState
	}
	if err := pruneEnhancementGrantHistory(v); err != nil {
		return err
	}
	check := *state
	check.EnhancementGrants = v
	if err := validateEnhancementGrantState(&check); err != nil {
		return err
	}
	state.EnhancementGrants = v
	return nil
}

func enhancementGrantCollectionRevision(v *model.EnhancementGrantCollection, lineage string) string {
	epoch := uint64(1)
	if v != nil {
		epoch = v.Epoch
	}
	b, _ := json.Marshal(struct {
		Domain, Lineage string
		Epoch           uint64
	}{"netpilot-enhancement-collection-v1", lineage, epoch})
	return "sha256:" + sha256Hex(b)
}

func enhancementGrantSlotRevision(v *model.EnhancementGrantCollection, lineage, profileID, scopeSHA string) string {
	epoch := uint64(1)
	if v != nil {
		epoch = v.Epoch
		for _, slot := range v.Slots {
			if slot.ProfileID == profileID && slot.ScopeSHA256 == scopeSHA {
				epoch = slot.Revision
				break
			}
		}
	}
	b, _ := json.Marshal(struct {
		Domain, Lineage, Profile, Scope string
		Epoch                           uint64
	}{"netpilot-enhancement-slot-v1", lineage, profileID, scopeSHA, epoch})
	return "sha256:" + sha256Hex(b)
}

// Only an active daily rule on the same subscription can retain consent across
// a proven equivalent edit. Suspended records never revive. Native execution
// still requires a fresh capture of the exact reviewed rule and outbound graph.
func reconcileEnhancementGrantLifecycle(before stateFile, after *stateFile, lineage string) error {
	if after.EnhancementGrants == nil {
		return nil
	} // legacy JSON migration boundary
	v := cloneEnhancementGrants(after.EnhancementGrants)
	changed := false
	for id := range after.Profiles {
		if _, ok := v.Migration[id]; !ok {
			v.Migration[id] = model.EnhancementMigrationReview{State: model.EnhancementMigrationPendingReview, Reason: "explicit_scope_review_required"}
			changed = true
		}
		// A review can belong to an empty slot. Content-addressed A->B->A
		// revisions alone cannot retire that outstanding review, so every actual
		// configuration transition advances the independent collection fence.
		old, oldErr := profileConfigurationRevision(before, id, lineage)
		current, currentErr := profileConfigurationRevision(*after, id, lineage)
		if oldErr != nil || currentErr != nil || old != current {
			changed = true
		}
	}
	for id := range v.Migration {
		if _, ok := after.Profiles[id]; !ok {
			delete(v.Migration, id)
			changed = true
		}
	}
	proofs := make(map[string]*ordinarySubscriptionProof)
	for i := range v.Slots {
		s := &v.Slots[i]
		if s.State == model.EnhancementGrantRevoked || s.State == model.EnhancementGrantExpired {
			continue
		}
		if after.Profiles[s.ProfileID].Profile == nil {
			s.State, s.Reason = model.EnhancementGrantRevoked, "profile_deleted"
		} else {
			old, oldErr := profileConfigurationRevision(before, s.ProfileID, lineage)
			current, err := profileConfigurationRevision(*after, s.ProfileID, lineage)
			if oldErr == nil && err == nil && old == current || s.State != model.EnhancementGrantActive {
				continue
			}
			if oldErr == nil && err == nil && s.Record != nil && s.Record.Source.ConfigurationRevision == old &&
				s.Record.Source.ContentSHA256 == before.Profiles[s.ProfileID].ContentRef.ContentSHA256 {
				proof, ok := proofs[s.ProfileID]
				if !ok {
					proof = newOrdinarySubscriptionProof(&before, after, s.ProfileID)
					proofs[s.ProfileID] = proof
				}
				if proof.matches(s.Record) {
					epoch, err := nextEnhancementGrantEpoch(v)
					if err != nil {
						return err
					}
					record := cloneEnhancementGrantRecord(*s.Record)
					record.Source.ConfigurationRevision = current
					record.Source.ContentSHA256 = after.Profiles[s.ProfileID].ContentRef.ContentSHA256
					record.Revision = epoch
					record.IdentitySHA256 = enhancementGrantRecordSHA256(record)
					s.Record, s.Revision, s.Reason = &record, epoch, "equivalent_subscription_update"
					changed = true
					continue
				}
			}
			s.State, s.Reason = model.EnhancementGrantNeedsReview, "configuration_changed"
		}
		epoch, err := nextEnhancementGrantEpoch(v)
		if err != nil {
			return err
		}
		s.Revision = epoch
		changed = true
	}
	if changed {
		// A metadata-only profile transition must also retire previous empty-slot
		// reviews. Record timestamps are not rewritten by suspension.
		if _, err := nextEnhancementGrantEpoch(v); err != nil {
			return err
		}
	}
	if err := pruneEnhancementGrantHistory(v); err != nil {
		return err
	}
	after.EnhancementGrants = v
	return validateEnhancementGrantBindings(after, lineage)
}

func suspendEnhancementGrantsForRecovery(state *stateFile) error {
	if state.EnhancementGrants == nil {
		return nil
	}
	v := cloneEnhancementGrants(state.EnhancementGrants)
	if _, err := nextEnhancementGrantEpoch(v); err != nil {
		return err
	}
	for i := range v.Slots {
		if v.Slots[i].State == model.EnhancementGrantActive {
			v.Slots[i].State, v.Slots[i].Reason = model.EnhancementGrantNeedsReview, "recovered_lineage_requires_review"
			v.Slots[i].Revision = v.Epoch
		}
	}
	state.EnhancementGrants = v
	return validateEnhancementGrantState(state)
}

// Restoring a profile always requires fresh consent, even when the old and
// restored configuration revisions are identical. Keep the record identity
// and terminal history; advance only the destination's active slots.
func suspendProfileEnhancementGrantsForRestore(state *stateFile, id string, nowUnixMS int64) (bool, error) {
	return suspendProfileEnhancementGrants(state, id, "profile_restored", nowUnixMS, nil)
}

func suspendProfileEnhancementGrants(state *stateFile, id, reason string, nowUnixMS int64, scopeMatches func(model.EnhancementGrantScope) bool) (bool, error) {
	if state.EnhancementGrants == nil {
		return false, nil
	}
	var updated *model.EnhancementGrantCollection
	for i, slot := range state.EnhancementGrants.Slots {
		if slot.ProfileID != id || slot.State != model.EnhancementGrantActive {
			continue
		}
		if scopeMatches != nil && (slot.Record == nil || !scopeMatches(slot.Record.Scope)) {
			continue
		}
		if updated == nil {
			if nowUnixMS < state.EnhancementGrants.ClockUnixMS || nowUnixMS <= 0 {
				return false, ErrEnhancementGrantState
			}
			updated = cloneEnhancementGrants(state.EnhancementGrants)
		}
		epoch, err := nextEnhancementGrantEpoch(updated)
		if err != nil {
			return false, err
		}
		suspended := &updated.Slots[i]
		suspended.State = model.EnhancementGrantNeedsReview
		suspended.Reason = reason
		suspended.Revision = epoch
		suspended.ChangedAtUnixMS = nowUnixMS
	}
	if updated == nil {
		return false, nil
	}
	updated.ClockUnixMS = nowUnixMS
	check := *state
	check.EnhancementGrants = updated
	if err := validateEnhancementGrantState(&check); err != nil {
		return false, err
	}
	state.EnhancementGrants = updated
	return true, nil
}

func enhancementInputsForProfile(state stateFile, id string) []model.EnhancementGrantRecord {
	inputs := []model.EnhancementGrantRecord{}
	if state.EnhancementGrants != nil {
		for _, slot := range state.EnhancementGrants.Slots {
			if slot.ProfileID == id && slot.Record != nil {
				inputs = append(inputs, cloneEnhancementGrantRecord(*slot.Record))
			}
		}
	}
	sort.Slice(inputs, func(i, j int) bool { return inputs[i].ID < inputs[j].ID })
	return inputs
}

func validatePortableEnhancementInputs(inputs []model.EnhancementGrantRecord) error {
	if len(inputs) > maxEnhancementGrantCurrent+maxEnhancementGrantTerminal {
		return ErrEnhancementGrantState
	}
	ids, scopes := map[string]bool{}, map[string]bool{}
	for _, r := range inputs {
		key := enhancementGrantScopeSHA256(r.Scope)
		if validateEnhancementGrantRecord(r) != nil || ids[r.ID] || scopes[key] {
			return ErrEnhancementGrantState
		}
		ids[r.ID], scopes[key] = true, true
	}
	return nil
}

func restoreEnhancementInputs(state *stateFile, id string, inputs []model.EnhancementGrantRecord, nowUnixMS int64) error {
	if len(inputs) == 0 {
		return nil
	}
	if state.EnhancementGrants == nil || nowUnixMS <= 0 || validatePortableEnhancementInputs(inputs) != nil {
		return ErrEnhancementGrantState
	}
	v := cloneEnhancementGrants(state.EnhancementGrants)
	if _, ok := v.Migration[id]; !ok {
		v.Migration[id] = model.EnhancementMigrationReview{State: model.EnhancementMigrationPendingReview, Reason: "portable_metadata_requires_explicit_scope_review"}
	}
	if nowUnixMS < v.ClockUnixMS {
		return ErrEnhancementGrantState
	}
	for _, input := range inputs {
		found := false
		scope := enhancementGrantScopeSHA256(input.Scope)
		for _, slot := range v.Slots {
			if slot.ProfileID != id {
				continue
			}
			if slot.Record != nil && slot.Record.IdentitySHA256 == input.IdentitySHA256 {
				found = true
				break
			}
			if slot.ScopeSHA256 == scope || slot.Record != nil && slot.Record.ID == input.ID {
				return fmt.Errorf("%w: portable input conflicts with retained desired record", ErrEnhancementGrantState)
			}
		}
		if found {
			continue
		}
		epoch, err := nextEnhancementGrantEpoch(v)
		if err != nil {
			return err
		}
		// A foreign provenance revision never becomes our local transition clock.
		r := cloneEnhancementGrantRecord(input)
		changedAt := nowUnixMS
		if r.CreatedAtUnixMS > changedAt {
			return ErrEnhancementGrantState
		}
		v.Slots = append(v.Slots, model.EnhancementGrantSlot{ProfileID: id, ScopeSHA256: scope, Revision: epoch,
			State: model.EnhancementGrantImportedPendingReview, Reason: "portable_provenance_requires_rebind_review", ChangedAtUnixMS: changedAt, Record: &r})
		v.ClockUnixMS = nowUnixMS
	}
	check := *state
	check.EnhancementGrants = v
	if err := validateEnhancementGrantState(&check); err != nil {
		return err
	}
	state.EnhancementGrants = v
	return nil
}

func hasSubstantiveEnhancementGrantState(v *model.EnhancementGrantCollection) bool {
	return v != nil && (v.Epoch != 1 || len(v.Slots) != 0)
}

func enhancementProfileDesiredEqual(a, b stateFile, id string) bool {
	selectSlots := func(s stateFile) []model.EnhancementGrantSlot {
		var slots []model.EnhancementGrantSlot
		if s.EnhancementGrants != nil {
			for _, slot := range s.EnhancementGrants.Slots {
				if slot.ProfileID == id {
					slots = append(slots, slot)
				}
			}
		}
		return slots
	}
	return reflect.DeepEqual(selectSlots(a), selectSlots(b))
}

func pruneEnhancementGrantHistory(v *model.EnhancementGrantCollection) error {
	terminal := 0
	for _, slot := range v.Slots {
		if slot.State == model.EnhancementGrantRevoked || slot.State == model.EnhancementGrantExpired {
			terminal++
		}
	}
	if terminal <= maxEnhancementGrantTerminal {
		return nil
	}
	if _, err := nextEnhancementGrantEpoch(v); err != nil {
		return err
	}
	sort.SliceStable(v.Slots, func(i, j int) bool { return v.Slots[i].Revision > v.Slots[j].Revision })
	kept := v.Slots[:0]
	terminal = 0
	for _, slot := range v.Slots {
		if slot.State == model.EnhancementGrantRevoked || slot.State == model.EnhancementGrantExpired {
			terminal++
			if terminal > maxEnhancementGrantTerminal {
				continue
			}
		}
		kept = append(kept, slot)
	}
	v.Slots = kept
	return nil
}
