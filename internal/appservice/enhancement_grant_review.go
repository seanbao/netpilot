package appservice

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

const enhancementGrantReviewLimit = 4

var ErrEnhancementGrantReview = errors.New("enhancement grant: review unavailable, changed or expired")

// Intent carries only explicit choices, not native hashes, members, records or
// an assertion that a target matched a particular rule. Missing is not denial.
type EnhancementGrantPermissionIntent struct {
	WithinOriginalGroup *bool    `json:"within_original_group"`
	OtherGroupNames     []string `json:"other_group_names"`
	DirectToProxy       *bool    `json:"direct_to_proxy"`
	ProxyToDirect       *bool    `json:"proxy_to_direct"`
	ActiveProbe         *bool    `json:"active_probe"`
	Hedge               *bool    `json:"hedge"`
	BackgroundHandshake bool     `json:"background_handshake,omitempty"`
}

// Only a current, Core-admitted catalog can supply the group reference.
type EnhancementGroupGrantReviewRequest struct {
	ProfileID                     string
	ExpectedStateVersion          model.StateVersion
	ExpectedConfigurationRevision string
	CatalogIdentitySHA256         string
	GroupName                     string
	Permissions                   EnhancementGrantPermissionIntent
}

// The ordinal selects an actual native output occurrence, not an imported YAML
// row or caller-supplied rule facts. It does not assert any target matched it.
type EnhancementRuleGrantReviewRequest struct {
	ProfileID                     string
	ExpectedStateVersion          model.StateVersion
	ExpectedConfigurationRevision string
	CatalogIdentitySHA256         string
	BindingOrdinal                uint32
	Permissions                   EnhancementGrantPermissionIntent
}

type enhancementGrantReviewRequest struct {
	ProfileID                     string
	ExpectedStateVersion          model.StateVersion
	ExpectedConfigurationRevision string
	CatalogIdentitySHA256         string
	Kind                          string
	GroupName                     string
	BindingOrdinal                uint32
	ObservationReference          string
	Target                        routing.TargetIdentity
	Permissions                   EnhancementGrantPermissionIntent
}

type EnhancementGrantOriginalGroup struct {
	Name                 string `json:"name"`
	Kind                 string `json:"kind"`
	Strategy             string `json:"strategy"`
	SelectionMode        string `json:"selection_mode"`
	RawSelected          string `json:"raw_selected"`
	EffectiveMemberCount uint32 `json:"effective_member_count"`
}

// This is a review of desired permission, NOT a runtime execution receipt.
// Nested manual selections, hard rejects and independent direction permission
// still constrain any future executor consuming the confirmed desired record.
type EnhancementGrantReview struct {
	ProfileID              string                            `json:"profile_id"`
	ReviewID               string                            `json:"review_id"`
	ReviewSHA256           string                            `json:"review_sha256"`
	ConfigurationRevision  string                            `json:"configuration_revision"`
	CollectionRevision     string                            `json:"collection_revision"`
	SlotRevision           string                            `json:"slot_revision"`
	ScopeSHA256            string                            `json:"scope_sha256"`
	ValidUntilUnixMS       int64                             `json:"valid_until_unix_ms"`
	Scope                  model.EnhancementGrantScope       `json:"scope"`
	Permissions            model.EnhancementGrantPermissions `json:"permissions"`
	OriginalGroup          EnhancementGrantOriginalGroup     `json:"original_group"`
	ReplacesRecordID       string                            `json:"replaces_record_id"`
	ReplacesRecordRevision uint64                            `json:"replaces_record_revision"`
	ReplacesState          string                            `json:"replaces_state"`
}

// The exact trusted reader and native capture remain private and ephemeral.
// An opaque review cannot be restored or renewed after process replacement.
type enhancementGrantReviewLease struct {
	Review        EnhancementGrantReview
	SourceVersion model.StateVersion
	Reader        RuntimeCatalogReader
	Capture       RuntimeEnhancementCapture
	NativeRule    *RuntimeCatalogNativeRule
	TargetCapture *RuntimeEnhancementTargetCapture
	Scope         model.EnhancementGrantScope
	Permissions   model.EnhancementGrantPermissions
	Created       time.Time
	Deadline      time.Time
}

type EnhancementGrantReadResult struct {
	ProfileID             string
	SourceStateVersion    model.StateVersion
	ConfigurationRevision string
	CollectionRevision    string
	Slots                 []model.EnhancementGrantSlot
	SlotRevisions         map[string]string
}

// ReadEnhancementGrants returns desired metadata while stopped as well as
// running. An active slot is not an attestation of native execution admission.
func (s *Service) ReadEnhancementGrants(ctx context.Context, profileID string) (EnhancementGrantReadResult, error) {
	var zero EnhancementGrantReadResult
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if !runtimeCatalogBoundedText(profileID, 256) {
		return zero, ErrEnhancementGrantState
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	revision, err := profileConfigurationRevision(store.state, profileID, store.version.Lineage)
	if err != nil || store.state.EnhancementGrants == nil {
		return zero, ErrEnhancementGrantState
	}
	result := EnhancementGrantReadResult{ProfileID: profileID, SourceStateVersion: store.versionLocked(), ConfigurationRevision: revision,
		CollectionRevision: enhancementGrantCollectionRevision(store.state.EnhancementGrants, store.version.Lineage),
		Slots:              []model.EnhancementGrantSlot{}, SlotRevisions: map[string]string{}}
	for _, slot := range cloneEnhancementGrants(store.state.EnhancementGrants).Slots {
		if slot.ProfileID == profileID {
			// Recordless terminal tombstones remain in the collection/CAS fence,
			// but have no permission metadata for the management read model.
			if slot.Record == nil && (slot.State == model.EnhancementGrantRevoked || slot.State == model.EnhancementGrantExpired) {
				continue
			}
			result.Slots = append(result.Slots, slot)
			result.SlotRevisions[slot.ScopeSHA256] = enhancementGrantSlotRevision(store.state.EnhancementGrants, store.version.Lineage, profileID, slot.ScopeSHA256)
		}
	}
	return result, nil
}

func (s *Service) PreviewEnhancementGroupGrant(ctx context.Context, req EnhancementGroupGrantReviewRequest) (EnhancementGrantReview, error) {
	return s.previewEnhancementGroupGrant(ctx, req, time.Now)
}

func (s *Service) previewEnhancementGroupGrant(ctx context.Context, req EnhancementGroupGrantReviewRequest, clock func() time.Time) (EnhancementGrantReview, error) {
	return s.previewEnhancementGrant(ctx, enhancementGrantReviewRequest{ProfileID: req.ProfileID,
		ExpectedStateVersion: req.ExpectedStateVersion, ExpectedConfigurationRevision: req.ExpectedConfigurationRevision,
		CatalogIdentitySHA256: req.CatalogIdentitySHA256, Kind: "group", GroupName: req.GroupName, Permissions: req.Permissions}, clock)
}

func (s *Service) PreviewEnhancementRuleGrant(ctx context.Context, req EnhancementRuleGrantReviewRequest) (EnhancementGrantReview, error) {
	return s.previewEnhancementRuleGrant(ctx, req, time.Now)
}

func (s *Service) previewEnhancementRuleGrant(ctx context.Context, req EnhancementRuleGrantReviewRequest, clock func() time.Time) (EnhancementGrantReview, error) {
	return s.previewEnhancementGrant(ctx, enhancementGrantReviewRequest{ProfileID: req.ProfileID,
		ExpectedStateVersion: req.ExpectedStateVersion, ExpectedConfigurationRevision: req.ExpectedConfigurationRevision,
		CatalogIdentitySHA256: req.CatalogIdentitySHA256, Kind: "rule", BindingOrdinal: req.BindingOrdinal, Permissions: req.Permissions}, clock)
}

func (s *Service) previewEnhancementGrant(ctx context.Context, req enhancementGrantReviewRequest, clock func() time.Time) (EnhancementGrantReview, error) {
	var zero EnhancementGrantReview
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if !runtimeCatalogBoundedText(req.ProfileID, 256) || req.Kind != "group" && req.Kind != "rule" && req.Kind != "target" ||
		req.Kind == "group" && !runtimeCatalogBoundedText(req.GroupName, 256) || req.Kind == "rule" && req.BindingOrdinal >= routing.MaxRouteCatalogBindings ||
		req.Kind == "target" && (!runtimeCatalogBoundedText(req.ObservationReference, 256) ||
			routing.ValidateTemporaryTargetMatchScope(routing.TemporaryTargetMatchScope{ExactTarget: &req.Target}) != nil) ||
		req.ExpectedStateVersion.ValidateCommitted() != nil || !validConfigurationRevision(req.ExpectedConfigurationRevision) ||
		!validConfigurationRevision(req.CatalogIdentitySHA256) || !validEnhancementGrantIntent(req.Permissions) {
		return zero, ErrEnhancementGrantReview
	}
	store := s.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	if err := store.ensureWritableLocked(); err != nil {
		return zero, err
	}
	now := clock()
	if store.state.EnhancementGrants == nil {
		store.enhancementGrantPreviews = nil
		return zero, withEnhancementGrantReadRejection(ErrEnhancementGrantReview, "review.state_absent")
	}
	if now.UnixMilli() <= 0 || now.UnixMilli() < store.enhancementGrantReviewClockUnixMS ||
		now.UnixMilli() < store.state.EnhancementGrants.ClockUnixMS {
		store.enhancementGrantPreviews = nil
		return zero, withEnhancementGrantReadRejection(ErrEnhancementGrantReview, "review.clock")
	}
	store.enhancementGrantReviewClockUnixMS = now.UnixMilli()
	for id, lease := range store.enhancementGrantPreviews {
		if !enhancementGrantReviewTimeCurrent(lease, now) {
			delete(store.enhancementGrantPreviews, id)
		}
	}
	if len(store.enhancementGrantPreviews) >= enhancementGrantReviewLimit {
		return zero, withEnhancementGrantReadRejection(ErrEnhancementGrantReview, "review.capacity")
	}
	if store.versionLocked() != req.ExpectedStateVersion {
		return zero, withEnhancementGrantReadRejection(ErrEnhancementGrantReview, "review.state_version")
	}
	config, err := runtimeBindingConfigLocked(store, req.ProfileID, now.UnixMilli())
	if err != nil || config.ConfigurationRevision != req.ExpectedConfigurationRevision {
		return zero, withEnhancementGrantReadRejection(ErrEnhancementGrantReview, "review.configuration")
	}
	accepted, err := runtimeCatalogCurrentLocked(ctx, store, config, req.CatalogIdentitySHA256)
	if err != nil {
		return zero, withEnhancementGrantReadRejection(err, "review.catalog")
	}
	reviewSource := accepted.Reader
	privateReview := false
	if factory, ok := accepted.Reader.(RuntimeEnhancementReviewReaderFactory); ok {
		reviewSource, err = factory.NewRuntimeEnhancementReviewReader(ctx, accepted.CaptureID, accepted.Publication)
		if err != nil {
			return zero, withEnhancementGrantReadRejection(err, "review.native_source")
		}
		privateReview = true
	}
	reader, ok := reviewSource.(RuntimeEnhancementCaptureReader)
	if !ok {
		return zero, withEnhancementGrantReadRejection(ErrRuntimeCatalogSource, "review.native_source")
	}
	capture, err := reader.ReadRuntimeEnhancementCapture(ctx, accepted.CaptureID, accepted.Publication)
	if err != nil && !privateReview && ctx.Err() == nil {
		// This is a new explicit preview, not validation or replay of an old
		// lease. A trusted refresh changes the native capture reference; old
		// previews keep their original fixed lifetime and cannot use this one.
		if refresher, ok := reader.(RuntimeEnhancementCaptureRefresher); ok {
			capture, err = refresher.RefreshRuntimeEnhancementCapture(ctx, accepted.CaptureID, accepted.Publication)
		}
	}
	if err != nil {
		return zero, withEnhancementGrantReadRejection(err, "review.native_source")
	}
	// A first reader call creates the native slot after the request began. Use
	// the actual time AFTER reading, not an earlier request timestamp that
	// would incorrectly reject a perfectly fresh issuance.
	afterRead := clock()
	if afterRead.Before(now) || afterRead.UnixMilli() < now.UnixMilli() ||
		afterRead.UnixMilli() < store.enhancementGrantReviewClockUnixMS || afterRead.UnixMilli() < store.state.EnhancementGrants.ClockUnixMS {
		store.enhancementGrantPreviews = nil
		return zero, withEnhancementGrantReadRejection(ErrEnhancementGrantReview, "review.capture_clock")
	}
	now = afterRead
	store.enhancementGrantReviewClockUnixMS = now.UnixMilli()
	if capture.SchemaVersion != 1 || !capture.Complete {
		return zero, withEnhancementGrantReadRejection(ErrEnhancementGrantReview, "review.capture_shape")
	}
	if capture.CatalogCaptureID != accepted.CaptureID || capture.Publication != accepted.Publication {
		return zero, withEnhancementGrantReadRejection(ErrEnhancementGrantReview, "review.capture_publication")
	}
	if capture.IssuedAtUnixMS <= 0 || capture.ValidUntilUnixMS <= capture.IssuedAtUnixMS || capture.ValidUntilUnixMS-capture.IssuedAtUnixMS > 30_000 {
		return zero, withEnhancementGrantReadRejection(ErrEnhancementGrantReview, "review.capture_shape")
	}
	if now.UnixMilli() < capture.IssuedAtUnixMS {
		return zero, withEnhancementGrantReadRejection(ErrEnhancementGrantReview, "review.capture_clock")
	}
	if now.UnixMilli() >= capture.ValidUntilUnixMS {
		return zero, withEnhancementGrantReadRejection(ErrEnhancementGrantReview, "review.capture_expired")
	}
	var scope model.EnhancementGrantScope
	var nativeRule *RuntimeCatalogNativeRule
	var targetCapture *RuntimeEnhancementTargetCapture
	var originalGroup EnhancementGrantOriginalGroup
	var originalGroupName string
	if req.Kind == "group" {
		group, err := enhancementReviewGroup(store.state, req.ProfileID, capture, req.GroupName)
		if err != nil {
			return zero, withEnhancementGrantReadRejection(err, "review.group_binding")
		}
		scope = model.EnhancementGrantScope{Kind: "group", Group: groupBindingPointer(req.GroupName, group)}
		originalGroup, originalGroupName = enhancementOriginalGroup(req.GroupName, group), req.GroupName
	} else {
		ordinal := req.BindingOrdinal
		if req.Kind == "target" {
			targetReader, ok := reviewSource.(RuntimeEnhancementTargetCaptureReader)
			if !ok {
				return zero, ErrRuntimeCatalogSource
			}
			observed, err := targetReader.ReadRuntimeEnhancementTargetCapture(ctx, RuntimeEnhancementTargetCaptureRequest{
				CatalogCaptureID: accepted.CaptureID, EnhancementCaptureID: capture.CaptureID, Publication: accepted.Publication,
				ObservationReference: req.ObservationReference, Target: req.Target})
			if err != nil {
				return zero, err
			}
			after := clock()
			if after.Before(now) || after.UnixMilli() < store.enhancementGrantReviewClockUnixMS ||
				!enhancementTargetCaptureCurrent(observed, req.Target, req.ObservationReference, capture, after.UnixMilli()) {
				return zero, ErrEnhancementGrantReview
			}
			now = after
			store.enhancementGrantReviewClockUnixMS = now.UnixMilli()
			ordinal, targetCapture = observed.Rule.BindingOrdinal, cloneEnhancementTargetCapture(&observed)
		}
		binding, source, err := enhancementReviewRule(store.state, req.ProfileID, accepted, capture, ordinal)
		if err != nil || binding.OriginalGroup == nil && *req.Permissions.WithinOriginalGroup {
			return zero, ErrEnhancementGrantReview
		}
		scope, nativeRule = model.EnhancementGrantScope{Kind: "rule", Rule: &binding}, cloneEnhancementReviewNativeRule(&source)
		if req.Kind == "target" {
			if targetCapture == nil || !reflect.DeepEqual(targetCapture.Rule, source) {
				return zero, ErrEnhancementGrantReview
			}
			scope = model.EnhancementGrantScope{Kind: "target", Target: enhancementTargetBinding(req.Target, binding)}
		}
		if binding.OriginalGroup != nil {
			group, err := enhancementReviewGroup(store.state, req.ProfileID, capture, binding.OriginalGroup.Name)
			if err != nil {
				return zero, withEnhancementGrantReadRejection(err, "review.group_binding")
			}
			originalGroup, originalGroupName = enhancementOriginalGroup(binding.OriginalGroup.Name, group), binding.OriginalGroup.Name
		}
	}
	permissions := model.EnhancementGrantPermissions{WithinOriginalGroup: copyEnhancementBool(req.Permissions.WithinOriginalGroup),
		OtherGroups: []model.EnhancementGrantGroupBinding{}, DirectToProxy: copyEnhancementBool(req.Permissions.DirectToProxy),
		ProxyToDirect: copyEnhancementBool(req.Permissions.ProxyToDirect), ActiveProbe: copyEnhancementBool(req.Permissions.ActiveProbe),
		Hedge: copyEnhancementBool(req.Permissions.Hedge), BackgroundHandshake: req.Permissions.BackgroundHandshake}
	for _, name := range req.Permissions.OtherGroupNames {
		if name == originalGroupName {
			return zero, withEnhancementGrantReadRejection(ErrEnhancementGrantReview, "review.group_binding")
		}
		other, err := enhancementReviewGroup(store.state, req.ProfileID, capture, name)
		if err != nil {
			return zero, withEnhancementGrantReadRejection(err, "review.group_binding")
		}
		permissions.OtherGroups = append(permissions.OtherGroups, enhancementGroupBinding(name, other))
	}
	if permissions.BackgroundHandshake {
		matched := false
		for _, rule := range accepted.NativeRules {
			if rule.ResolutionKind != routing.RuleResolutionProfileFallback || rule.Disabled || rule.Disposition != routing.RouteCatalogRoute ||
				!rule.RuleDescriptorKnown || rule.RuleSpace != "main" || !strings.EqualFold(rule.RuleKind, "MATCH") || rule.RuleValue != "" {
				continue
			}
			if nativeRule != nil && nativeRule.BindingOrdinal == rule.BindingOrdinal || scope.Group != nil && rule.AdapterIsGroup && rule.OriginalAdapter == scope.Group.Name {
				matched = true
				break
			}
		}
		if !matched || !backgroundGrantMatches(scope, permissions) {
			return zero, withEnhancementGrantReadRejection(ErrEnhancementGrantReview, "review.background_scope")
		}
	}
	scopeSHA := enhancementGrantScopeSHA256(scope)
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return zero, err
	}
	deadline := now.Add(time.Duration(min(int64(30_000), capture.ValidUntilUnixMS-now.UnixMilli())) * time.Millisecond)
	if targetCapture != nil {
		deadline = now.Add(time.Duration(min(deadline.UnixMilli(), targetCapture.ValidUntilUnixMS)-now.UnixMilli()) * time.Millisecond)
	}
	review := EnhancementGrantReview{ProfileID: req.ProfileID, ReviewID: "egrp1:" + hex.EncodeToString(nonce[:]),
		ConfigurationRevision: config.ConfigurationRevision, CollectionRevision: enhancementGrantCollectionRevision(store.state.EnhancementGrants, store.version.Lineage),
		SlotRevision: enhancementGrantSlotRevision(store.state.EnhancementGrants, store.version.Lineage, req.ProfileID, scopeSHA),
		ScopeSHA256:  scopeSHA, ValidUntilUnixMS: min(deadline.UnixMilli(), capture.ValidUntilUnixMS), Scope: scope, Permissions: permissions,
		OriginalGroup: originalGroup}
	for _, slot := range store.state.EnhancementGrants.Slots {
		if slot.ProfileID == req.ProfileID && slot.ScopeSHA256 == scopeSHA && slot.Record != nil {
			if slot.State == model.EnhancementGrantImportedPendingReview {
				return zero, withEnhancementGrantReadRejection(ErrEnhancementGrantReview, "review.imported_pending")
			}
			review.ReplacesRecordID, review.ReplacesRecordRevision, review.ReplacesState = slot.Record.ID, slot.Record.Revision, slot.State
		}
	}
	lease := enhancementGrantReviewLease{Review: review, SourceVersion: store.versionLocked(), Reader: reviewSource,
		Capture: cloneEnhancementReviewCapture(capture), NativeRule: nativeRule, TargetCapture: targetCapture, Scope: scope, Permissions: permissions, Created: now, Deadline: deadline}
	lease.Review.ReviewSHA256 = enhancementGrantReviewSHA256(lease)
	if store.enhancementGrantPreviews == nil {
		store.enhancementGrantPreviews = make(map[string]enhancementGrantReviewLease)
	}
	store.enhancementGrantPreviews[review.ReviewID] = lease
	if err := validateEnhancementGrantReviewLeasePhaseLocked(ctx, store, lease, clock(), "preview"); err != nil {
		return zero, err
	}
	return cloneEnhancementGrantReview(lease.Review), nil
}

func validEnhancementGrantIntent(p EnhancementGrantPermissionIntent) bool {
	if p.WithinOriginalGroup == nil || p.DirectToProxy == nil || p.ProxyToDirect == nil || p.ActiveProbe == nil || p.Hedge == nil ||
		p.OtherGroupNames == nil || len(p.OtherGroupNames) > maxEnhancementGrantGroups ||
		p.BackgroundHandshake && (!*p.ActiveProbe || !*p.ProxyToDirect && !(*p.DirectToProxy && len(p.OtherGroupNames) == 1)) {
		return false
	}
	seen := map[string]bool{}
	for _, name := range p.OtherGroupNames {
		if !runtimeCatalogBoundedText(name, 256) || seen[name] {
			return false
		}
		seen[name] = true
	}
	return *p.WithinOriginalGroup || len(p.OtherGroupNames) != 0 || *p.DirectToProxy || *p.ProxyToDirect || *p.ActiveProbe || *p.Hedge
}

func copyEnhancementBool(p *bool) *bool { v := *p; return &v }

func enhancementGroupBinding(name string, group RuntimeEnhancementObject) model.EnhancementGrantGroupBinding {
	return model.EnhancementGrantGroupBinding{Name: name, SemanticSHA256: group.SemanticSHA256, MemberSetSHA256: group.MemberSetSHA256}
}

func groupBindingPointer(name string, group RuntimeEnhancementObject) *model.EnhancementGrantGroupBinding {
	v := enhancementGroupBinding(name, group)
	return &v
}

func enhancementOriginalGroup(name string, group RuntimeEnhancementObject) EnhancementGrantOriginalGroup {
	return EnhancementGrantOriginalGroup{Name: name, Kind: group.Kind, Strategy: group.Strategy,
		SelectionMode: group.SelectionMode, RawSelected: group.RawSelected, EffectiveMemberCount: uint32(len(group.EffectiveMembers))}
}

// This lookup uses only the private accepted row. BindingOrdinal is the
// occurrence in that capture, not RuleIndex (which may have multiple outputs).
func enhancementReviewRule(state stateFile, profileID string, accepted *runtimeCatalogAccepted, capture RuntimeEnhancementCapture, ordinal uint32) (model.EnhancementGrantRuleBinding, RuntimeCatalogNativeRule, error) {
	var zero model.EnhancementGrantRuleBinding
	var source RuntimeCatalogNativeRule
	if accepted == nil || ordinal >= routing.MaxRouteCatalogBindings || state.Profiles[profileID].Profile == nil {
		return zero, source, ErrEnhancementGrantReview
	}
	found := false
	for _, row := range accepted.NativeRules {
		if row.BindingOrdinal == ordinal {
			if found {
				return zero, source, ErrEnhancementGrantReview
			}
			source, found = row, true
		}
	}
	if !found || !source.RuleDescriptorKnown || source.Disabled || source.Disposition != routing.RouteCatalogRoute ||
		(source.ResolutionKind != routing.RuleResolutionConcreteRule && source.ResolutionKind != routing.RuleResolutionProfileFallback) ||
		!runtimeCatalogBoundedText(source.RuleSpace, 256) || !validConfigurationRevision(source.RuleFingerprint) ||
		!validEnhancementReviewRuleDescriptor(source.RuleKind, source.RuleValue) {
		return zero, source, ErrEnhancementGrantReview
	}
	// Core must also have bound this exact actual output into the current
	// catalog graph. A complete native-looking object is insufficient alone.
	var bound *routing.RouteCatalogRule
	for i := range accepted.Catalog.Rules {
		row := &accepted.Catalog.Rules[i]
		if row.RuleSpace == source.RuleSpace && row.RuleIndex == source.RuleIndex && row.RuleFingerprint == source.RuleFingerprint && row.ActualAdapter == source.OriginalAdapter {
			if bound != nil {
				return zero, source, ErrEnhancementGrantReview
			}
			bound = row
		}
	}
	if bound == nil || !runtimeCatalogBindable(*bound) || bound.ResolutionKind != source.ResolutionKind {
		return zero, source, ErrEnhancementGrantReview
	}
	for _, dependency := range source.Dependencies {
		if !dependency.Available {
			return zero, source, ErrEnhancementGrantReview
		}
	}
	hasRuleProvider := false
	for _, dependency := range source.Dependencies {
		hasRuleProvider = hasRuleProvider || dependency.Kind == routing.RouteDependencyRuleProvider
	}
	if source.RuleProviderSemanticSHA256 != "" && !validConfigurationRevision(source.RuleProviderSemanticSHA256) ||
		!hasRuleProvider && source.RuleProviderSemanticSHA256 != "" {
		return zero, source, ErrEnhancementGrantReview
	}
	object, err := enhancementReviewRoot(capture, source.OriginalAdapter)
	if err != nil || object.Kind != source.AdapterKind || object.IsGroup != source.AdapterIsGroup {
		return zero, source, ErrEnhancementGrantReview
	}
	binding := model.EnhancementGrantRuleBinding{RuleSpace: source.RuleSpace, BindingOrdinal: ordinal, RuleFingerprint: source.RuleFingerprint,
		Kind: source.RuleKind, Value: source.RuleValue, OriginalAdapter: source.OriginalAdapter, OriginalAdapterSHA256: object.SemanticSHA256,
		RuleProviderSemanticSHA256: source.RuleProviderSemanticSHA256}
	if source.AdapterIsGroup {
		group, err := enhancementReviewGroup(state, profileID, capture, source.OriginalAdapter)
		if err != nil || bound.OriginalPath.Type != routing.PathTypeProxyGroup || bound.OriginalPath.Name != source.OriginalAdapter {
			return zero, source, ErrEnhancementGrantReview
		}
		binding.OriginalAdapterType, binding.OriginalGroup = "group", groupBindingPointer(source.OriginalAdapter, group)
	} else if source.OriginalAdapter == "DIRECT" {
		if object.Kind != "Direct" || object.Direction != "direct" || bound.OriginalPath.Type != routing.PathTypeDirect {
			return zero, source, ErrEnhancementGrantReview
		}
		binding.OriginalAdapterType = "direct"
	} else {
		if !enhancementReviewNodeKind(object.Kind) || bound.OriginalPath.Type != routing.PathTypeNode || bound.OriginalPath.Name != source.OriginalAdapter {
			return zero, source, ErrEnhancementGrantReview
		}
		binding.OriginalAdapterType = "node"
	}
	if !validateEnhancementGrantRule(binding) {
		return zero, source, ErrEnhancementGrantReview
	}
	return binding, source, nil
}

func validEnhancementReviewRuleDescriptor(kind, value string) bool {
	if value != "" && !runtimeCatalogBoundedText(value, 1024) {
		return false
	}
	switch kind {
	case "Domain", "DomainSuffix", "DomainKeyword", "DomainRegex", "DomainWildcard", "GeoSite", "GeoIP", "SrcGeoIP",
		"IPASN", "SrcIPASN", "IPCIDR", "SrcIPCIDR", "IPSuffix", "SrcIPSuffix", "SrcPort", "DstPort", "InPort", "DSCP",
		"InUser", "InName", "InType", "ProcessName", "ProcessPath", "ProcessNameRegex", "ProcessPathRegex", "ProcessNameWildcard",
		"ProcessPathWildcard", "RematchName", "RuleSet", "Network", "Uid", "SubRules", "AND", "OR", "NOT":
		return value != ""
	case "Match":
		return value == ""
	default:
		return false
	}
}

func enhancementReviewNodeKind(kind string) bool {
	switch kind {
	case "Direct", "Compatible", "Shadowsocks", "ShadowsocksR", "Snell", "Socks5", "Http", "Vmess", "Vless", "Trojan",
		"Hysteria", "Hysteria2", "WireGuard", "Tuic", "Ssh", "Mieru", "AnyTLS", "Sudoku", "Masque", "TrustTunnel", "OpenVPN", "Tailscale", "GostRelay":
		return true
	default:
		return false // REJECT and engine-control objects cannot supply consent.
	}
}

func enhancementReviewRoot(capture RuntimeEnhancementCapture, name string) (RuntimeEnhancementObject, error) {
	var zero RuntimeEnhancementObject
	if !runtimeCatalogBoundedText(name, 256) {
		return zero, ErrEnhancementGrantReview
	}
	var objectID string
	for _, root := range capture.Roots {
		if root.Name == name {
			if objectID != "" || root.ObjectID == "" {
				return zero, ErrEnhancementGrantReview
			}
			objectID = root.ObjectID
		}
	}
	var object RuntimeEnhancementObject
	found := false
	for _, candidate := range capture.Objects {
		if candidate.ObjectID == objectID {
			if found || objectID == "" || candidate.Name != name || !candidate.Complete || !validConfigurationRevision(candidate.SemanticSHA256) {
				return zero, ErrEnhancementGrantReview
			}
			object, found = candidate, true
		}
	}
	if !found {
		return zero, ErrEnhancementGrantReview
	}
	return object, nil
}

func enhancementReviewProfile(state stateFile, id string) *model.Profile {
	stored := state.Profiles[id]
	profile := stored.Profile
	if profile != nil && len(profile.Rules) == 0 && len(profile.ProxyGroups) == 0 && len(profile.Nodes) > 0 {
		return projectProfileReadModel(profile, stored.Content)
	}
	return profile
}

func enhancementReviewGroup(state stateFile, profileID string, capture RuntimeEnhancementCapture, name string) (RuntimeEnhancementObject, error) {
	if profile := enhancementReviewProfile(state, profileID); profile != nil {
		for _, group := range profile.ProxyGroups {
			if group.Name == name {
				return enhancementReviewListedGroup(capture, name)
			}
		}
	}
	return RuntimeEnhancementObject{}, ErrEnhancementGrantReview
}

func enhancementReviewListedGroup(capture RuntimeEnhancementCapture, name string) (RuntimeEnhancementObject, error) {
	var zero RuntimeEnhancementObject
	object, err := enhancementReviewRoot(capture, name)
	if err == nil && object.IsGroup && validConfigurationRevision(object.MemberSetSHA256) {
		switch object.Kind {
		case "Selector", "URLTest", "Fallback", "LoadBalance":
			return object, nil
		}
	}
	return zero, ErrEnhancementGrantReview
}

func enhancementGrantReviewTimeCurrent(lease enhancementGrantReviewLease, now time.Time) bool {
	return !now.Before(lease.Created) && now.Before(lease.Deadline) && now.UnixMilli() >= lease.Created.UnixMilli() &&
		now.UnixMilli() >= lease.Capture.IssuedAtUnixMS && now.UnixMilli() < lease.Review.ValidUntilUnixMS && now.UnixMilli() < lease.Capture.ValidUntilUnixMS
}

// Called at both execution and terminal commit, under the Core journal lock.
// Failed validation permanently consumes this review, including source ABA.
func validateEnhancementGrantReviewLeaseLocked(ctx context.Context, store *stateStore, lease enhancementGrantReviewLease, now time.Time) error {
	return validateEnhancementGrantReviewLeasePhaseLocked(ctx, store, lease, now, "validation")
}

func validateEnhancementGrantReviewLeasePhaseLocked(ctx context.Context, store *stateStore, lease enhancementGrantReviewLease, now time.Time, phase string) error {
	observer := installedEnhancementGrantReviewDiagnosticObserver.Load()
	stage, acceptedReturn := "", false
	if observer != nil && observer.observe != nil && !observer.retired.Load() {
		started := time.Now()
		defer func() { observer.publish(phase, stage, acceptedReturn, lease, started) }()
	}
	reject := func(rejectedStage string, err error) error {
		stage = rejectedStage
		delete(store.enhancementGrantPreviews, lease.Review.ReviewID)
		return withEnhancementGrantReadRejection(err, "review.lease."+rejectedStage)
	}
	retained, ok := store.enhancementGrantPreviews[lease.Review.ReviewID]
	if !ok {
		return reject("review_absent", ErrEnhancementGrantReview)
	}
	if retained.Review.ReviewSHA256 != lease.Review.ReviewSHA256 {
		return reject("retained_review_changed", ErrEnhancementGrantReview)
	}
	if !enhancementGrantReviewTimeCurrent(lease, now) {
		return reject("review_time_invalid", ErrEnhancementGrantReview)
	}
	if now.UnixMilli() < store.enhancementGrantReviewClockUnixMS {
		return reject("review_clock_rollback", ErrEnhancementGrantReview)
	}
	if store.state.EnhancementGrants == nil {
		return reject("grant_state_absent", ErrEnhancementGrantReview)
	}
	if now.UnixMilli() < store.state.EnhancementGrants.ClockUnixMS {
		return reject("grant_clock_rollback", ErrEnhancementGrantReview)
	}
	if lease.SourceVersion.Lineage != store.version.Lineage {
		return reject("lineage_changed", ErrEnhancementGrantReview)
	}
	if lease.Review.ReviewSHA256 != enhancementGrantReviewSHA256(lease) {
		return reject("review_digest_changed", ErrEnhancementGrantReview)
	}
	if lease.Review.ScopeSHA256 != enhancementGrantScopeSHA256(lease.Scope) {
		return reject("scope_digest_changed", ErrEnhancementGrantReview)
	}
	if !reflect.DeepEqual(lease.Scope, lease.Review.Scope) {
		return reject("scope_changed", ErrEnhancementGrantReview)
	}
	if !reflect.DeepEqual(lease.Permissions, lease.Review.Permissions) {
		return reject("permissions_changed", ErrEnhancementGrantReview)
	}
	if !enhancementReviewScopeSupported(lease.Scope) {
		return reject("scope_unsupported", ErrEnhancementGrantReview)
	}
	accepted := store.runtimeCatalogAccepted
	if lease.Scope.Kind == "group" {
		group, err := enhancementReviewGroup(store.state, lease.Review.ProfileID, lease.Capture, lease.Scope.Group.Name)
		if err != nil {
			return reject("group_lookup_declined", ErrEnhancementGrantReview)
		}
		if lease.NativeRule != nil {
			return reject("group_native_rule_present", ErrEnhancementGrantReview)
		}
		if enhancementGroupBinding(lease.Scope.Group.Name, group) != *lease.Scope.Group {
			return reject("group_binding_changed", ErrEnhancementGrantReview)
		}
	} else {
		rule := enhancementScopeRule(lease.Scope)
		binding, source, err := enhancementReviewRule(store.state, lease.Review.ProfileID, accepted, lease.Capture, rule.BindingOrdinal)
		if err != nil {
			return reject("rule_lookup_declined", ErrEnhancementGrantReview)
		}
		if lease.NativeRule == nil {
			return reject("rule_native_rule_absent", ErrEnhancementGrantReview)
		}
		if !reflect.DeepEqual(binding, *rule) {
			return reject("rule_binding_changed", ErrEnhancementGrantReview)
		}
		if !reflect.DeepEqual(source, *lease.NativeRule) {
			return reject("native_rule_changed", ErrEnhancementGrantReview)
		}
		if lease.Scope.Kind == "target" {
			if err := validateEnhancementTargetReviewLocked(ctx, store, lease, now); err != nil {
				return reject("target_validation_declined", err)
			}
		} else if lease.TargetCapture != nil {
			return reject("target_capture_unexpected", ErrEnhancementGrantReview)
		}
	}
	for _, binding := range lease.Permissions.OtherGroups {
		other, err := enhancementReviewGroup(store.state, lease.Review.ProfileID, lease.Capture, binding.Name)
		if err != nil {
			return reject("other_group_lookup_declined", ErrEnhancementGrantReview)
		}
		if enhancementGroupBinding(binding.Name, other) != binding {
			return reject("other_group_binding_changed", ErrEnhancementGrantReview)
		}
	}
	store.enhancementGrantReviewClockUnixMS = now.UnixMilli()
	rev, err := profileConfigurationRevision(store.state, lease.Review.ProfileID, store.version.Lineage)
	if err != nil {
		return reject("configuration_lookup_declined", ErrEnhancementGrantReview)
	}
	if rev != lease.Review.ConfigurationRevision {
		return reject("configuration_changed", ErrEnhancementGrantReview)
	}
	if lease.Review.CollectionRevision != enhancementGrantCollectionRevision(store.state.EnhancementGrants, store.version.Lineage) {
		return reject("collection_changed", ErrEnhancementGrantReview)
	}
	if lease.Review.SlotRevision != enhancementGrantSlotRevision(store.state.EnhancementGrants, store.version.Lineage, lease.Review.ProfileID, lease.Review.ScopeSHA256) {
		return reject("slot_changed", ErrEnhancementGrantReview)
	}
	if accepted == nil {
		return reject("catalog_absent", ErrEnhancementGrantReview)
	}
	if accepted.CaptureID != lease.Capture.CatalogCaptureID {
		return reject("catalog_capture_changed", ErrEnhancementGrantReview)
	}
	if accepted.Publication != lease.Capture.Publication {
		return reject("catalog_publication_changed", ErrEnhancementGrantReview)
	}
	if err := ctx.Err(); err != nil {
		return reject("context_before_source", err)
	}
	if lease.Reader == nil {
		return reject("reader_absent", ErrRuntimeCatalogSource)
	}
	if err := lease.Reader.ValidateRuntimeRouteCatalog(ctx, lease.Capture.CatalogCaptureID, lease.Capture.Publication); err != nil {
		return reject("route_catalog_validation_declined", err)
	}
	reader, ok := lease.Reader.(RuntimeEnhancementCaptureReader)
	if !ok {
		return reject("enhancement_reader_absent", ErrRuntimeCatalogSource)
	}
	var validationErr error
	validationStage := "capture_validation_declined"
	if validator, ok := reader.(RuntimeEnhancementCaptureBindingValidator); ok {
		validationStage = "capture_binding_validation_declined"
		validationErr = validator.ValidateRuntimeEnhancementCaptureBinding(ctx, lease.Capture)
	} else {
		validationErr = reader.ValidateRuntimeEnhancementCapture(ctx, lease.Capture.CaptureID, lease.Capture.CatalogCaptureID, lease.Capture.Publication)
	}
	if validationErr != nil {
		return reject(validationStage, validationErr)
	}
	if err := ctx.Err(); err != nil {
		return reject("context_after_source", err)
	}
	stage, acceptedReturn = "accepted", true
	return nil
}

func enhancementReviewScopeSupported(scope model.EnhancementGrantScope) bool {
	return scope.Kind == "group" && scope.Group != nil && scope.Rule == nil && scope.Target == nil ||
		scope.Kind == "rule" && scope.Rule != nil && scope.Group == nil && scope.Target == nil ||
		scope.Kind == "target" && scope.Target != nil && scope.Group == nil && scope.Rule == nil
}

func cloneEnhancementReviewNativeRule(rule *RuntimeCatalogNativeRule) *RuntimeCatalogNativeRule {
	if rule == nil {
		return nil
	}
	cloned := *rule
	cloned.Dependencies = append([]routing.RouteCatalogDependency{}, rule.Dependencies...)
	return &cloned
}

func cloneEnhancementReviewCapture(capture RuntimeEnhancementCapture) RuntimeEnhancementCapture {
	capture.Roots = append([]RuntimeEnhancementRoot{}, capture.Roots...)
	capture.Objects = append([]RuntimeEnhancementObject{}, capture.Objects...)
	for i := range capture.Objects {
		capture.Objects[i].EffectiveMembers = append([]string{}, capture.Objects[i].EffectiveMembers...)
		capture.Objects[i].Providers = append([]RuntimeEnhancementProvider{}, capture.Objects[i].Providers...)
	}
	return capture
}

func enhancementGrantReviewSHA256(lease enhancementGrantReviewLease) string {
	review := lease.Review
	review.ReviewSHA256 = ""
	b, _ := json.Marshal(struct {
		Domain                                     string
		Review                                     EnhancementGrantReview
		Lineage                                    string
		CatalogCaptureID, CaptureID, CaptureSHA256 string
		Publication                                RuntimeCatalogPublication
		IssuedAtUnixMS, ValidUntilUnixMS           int64
		NativeRule                                 *RuntimeCatalogNativeRule
		TargetCapture                              *RuntimeEnhancementTargetCapture `json:",omitempty"`
	}{"netpilot-enhancement-review-v1", review, lease.SourceVersion.Lineage, lease.Capture.CatalogCaptureID, lease.Capture.CaptureID,
		lease.Capture.SemanticSHA256, lease.Capture.Publication, lease.Capture.IssuedAtUnixMS, lease.Capture.ValidUntilUnixMS, lease.NativeRule, lease.TargetCapture})
	return "sha256:" + sha256Hex(b)
}

func cloneEnhancementGrantReview(review EnhancementGrantReview) EnhancementGrantReview {
	r := cloneEnhancementGrantRecord(model.EnhancementGrantRecord{Scope: review.Scope, Permissions: review.Permissions})
	review.Scope, review.Permissions = r.Scope, r.Permissions
	return review
}
