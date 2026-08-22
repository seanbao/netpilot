package rulerepair

import (
	"encoding/json"
	"reflect"
	"strings"

	"github.com/seanbao/netpilot/internal/routing"
)

const (
	ScopedPersistentRepairSchema        = 1
	ScopedPersistentNativeRoot          = "native_root"
	ScopedPersistentOriginalGroupMember = "original_group_member"
)

// A role in the actual reviewed configuration, not a global adapter lookup.
// Runtime UUIDs/generations belong to private current binding witnesses only.
type ScopedPersistentRouteRole struct {
	SourceKind          string `json:"source_kind"` // builtin, configured, provider
	Name                string `json:"name"`
	Kind                string `json:"kind"`
	ConfigurationSHA256 string `json:"configuration_sha256,omitempty"`
	SemanticSHA256      string `json:"semantic_sha256"`
	MemberSetSHA256     string `json:"member_set_sha256,omitempty"`
	ProviderName        string `json:"provider_name,omitempty"`
}

// OriginalGroupMember overrides exactly the original group's first edge;
// nested groups retain their native behavior. It never flattens a final leaf.
type ScopedPersistentPathRecipe struct {
	SchemaVersion     uint32                     `json:"schema_version"`
	Kind              string                     `json:"kind"`
	OriginalRoot      ScopedPersistentRouteRole  `json:"original_root"`
	SelectedRoot      ScopedPersistentRouteRole  `json:"selected_root"`
	FirstMember       *ScopedPersistentRouteRole `json:"first_member,omitempty"`
	NestedBehavior    string                     `json:"nested_behavior"` // native
	OriginalDirection string                     `json:"original_direction"`
	SelectedDirection string                     `json:"selected_direction"`
	IdentitySHA256    string                     `json:"identity_sha256"`
}

type ScopedPersistentRuleAnchor struct {
	BindingOrdinal  uint32                     `json:"binding_ordinal"`
	RuleSpace       string                     `json:"rule_space"`
	RuleIndex       uint32                     `json:"rule_index"`
	RuleFingerprint string                     `json:"rule_fingerprint"`
	ResolutionKind  routing.RuleResolutionKind `json:"resolution_kind"`
	OriginalAdapter string                     `json:"original_adapter"`
	Disposition     string                     `json:"disposition"`
}

type ScopedPersistentProviderBinding struct {
	Name            string `json:"name"`
	ContentRevision string `json:"content_revision"`
}

// Full scope inspection is transient review/binding data. Durable records keep
// its stable source binding and dependencies, not one full provider tree each.
type ScopedPersistentRepairSourceFacts struct {
	SchemaVersion                                                               uint32
	CaptureReference                                                            string
	ProfileID, ProfileContentSHA256, ConfigurationRevision, SourceBindingSHA256 string
	Rule                                                                        ScopedPersistentRuleAnchor
	Recipe                                                                      ScopedPersistentPathRecipe
	ScopeSnapshot                                                               SnapshotInput
	ObservationReference, AttemptReference                                      string
	OriginalCandidateReference, SelectedCandidateReference                      string
	IssuedAtUnixMS, ValidUntilUnixMS                                            int64
}

type ScopedPersistentRepairEvidence struct {
	IdentitySHA256                     string                                  `json:"identity_sha256"`
	ComparisonReference                string                                  `json:"comparison_reference"`
	ManualAuthorizationReference       string                                  `json:"manual_authorization_reference"`
	ObservationReference               string                                  `json:"observation_reference"`
	AttemptReference                   string                                  `json:"attempt_reference"`
	OriginalCandidateReference         string                                  `json:"original_candidate_reference"`
	SelectedCandidateReference         string                                  `json:"selected_candidate_reference"`
	Target                             Target                                  `json:"target"`
	Original                           routing.TargetVerificationResult        `json:"original"`
	Selected                           routing.TargetVerificationResult        `json:"selected"`
	HTTP                               *routing.TargetVerificationHTTPContract `json:"http_contract,omitempty"`
	VerifiedAtUnixMS, ValidUntilUnixMS int64
}

// This separately reviewed permission is limited to the ONE selected recipe.
// It contains no automatic probe, hedge, other candidate pool or old grant.
type ScopedPersistentRepairPermissions struct {
	WithinOriginalGroup    bool `json:"within_original_group"`
	AllowSelectedOtherRoot bool `json:"allow_selected_other_root"`
	DirectToProxy          bool `json:"direct_to_proxy"`
	ProxyToDirect          bool `json:"proxy_to_direct"`
}

type ScopedPersistentRepairPreview struct {
	SchemaVersion                      uint32                            `json:"schema_version"`
	ProfileID                          string                            `json:"profile_id"`
	ProfileContentSHA256               string                            `json:"profile_content_sha256"`
	ConfigurationRevision              string                            `json:"configuration_revision"`
	SourceBindingSHA256                string                            `json:"source_binding_sha256"`
	Rule                               ScopedPersistentRuleAnchor        `json:"rule"`
	Recipe                             ScopedPersistentPathRecipe        `json:"recipe"`
	Scope                              PersistentRepairScope             `json:"scope"`
	ProviderBindings                   []ScopedPersistentProviderBinding `json:"provider_bindings"`
	Permissions                        ScopedPersistentRepairPermissions `json:"permissions"`
	Evidence                           ScopedPersistentRepairEvidence    `json:"evidence"`
	ScopeExpanded                      bool                              `json:"scope_expanded"`
	NewConnectionsOnly                 bool                              `json:"new_connections_only"`
	BusinessCompletion                 string                            `json:"business_completion"`
	CreatedAtUnixMS, ReviewUntilUnixMS int64
	IdentitySHA256                     string `json:"identity_sha256"`
}

// Desired metadata, never an actor/lease. The trusted owner must additionally
// retain the independently confirmed durable transaction and current source.
type ScopedPersistentRepairRecord struct {
	SchemaVersion  uint32                        `json:"schema_version"`
	ID             string                        `json:"id"`
	Revision       uint64                        `json:"revision"`
	SavedAtUnixMS  int64                         `json:"saved_at_unix_ms"`
	Origin         string                        `json:"origin"`
	Reviewed       ScopedPersistentRepairPreview `json:"reviewed"`
	IdentitySHA256 string                        `json:"identity_sha256"`
}

func ScopedPersistentPathRecipeIdentity(v ScopedPersistentPathRecipe) string {
	v.IdentitySHA256 = ""
	return contentHash(struct {
		Domain string
		Recipe ScopedPersistentPathRecipe
	}{"netpilot-scoped-persistent-path-v1", v})
}

// Stable CONTENT identity; Native must authenticate this actual inspection.
// Comparison IDs, process captures, UUIDs, network and clocks are excluded.
func ScopedPersistentRepairSourceBinding(v ScopedPersistentRepairSourceFacts) string {
	snapshot := clone(v.ScopeSnapshot)
	snapshot.ArtifactSHA256 = ""
	return contentHash(struct {
		Domain, ProfileID, ProfileContentSHA256, ConfigurationRevision string
		Rule                                                           ScopedPersistentRuleAnchor
		Recipe                                                         ScopedPersistentPathRecipe
		Inspection                                                     SnapshotInput
	}{
		"netpilot-scoped-persistent-source-v1", v.ProfileID, v.ProfileContentSHA256, v.ConfigurationRevision, v.Rule, v.Recipe, snapshot})
}
func scopedPersistentRoleValid(r ScopedPersistentRouteRole) bool {
	if !safePath(r.Name) || !token(r.Kind, 64) || !validHash(r.SemanticSHA256) || r.ConfigurationSHA256 != "" && !validHash(r.ConfigurationSHA256) || r.MemberSetSHA256 != "" && !validHash(r.MemberSetSHA256) {
		return false
	}
	switch r.SourceKind {
	case "builtin":
		return r.ProviderName == "" && r.Name == "DIRECT"
	case "configured":
		return r.ProviderName == ""
	case "provider":
		return token(r.ProviderName, 256) && r.ConfigurationSHA256 != ""
	}
	return false
}
func ValidateScopedPersistentPathRecipe(v ScopedPersistentPathRecipe) error {
	if v.SchemaVersion != ScopedPersistentRepairSchema || !scopedPersistentRoleValid(v.OriginalRoot) || !scopedPersistentRoleValid(v.SelectedRoot) ||
		v.NestedBehavior != "native" || v.OriginalDirection != "direct" && v.OriginalDirection != "proxy" || v.SelectedDirection != "direct" && v.SelectedDirection != "proxy" || v.IdentitySHA256 != ScopedPersistentPathRecipeIdentity(v) {
		return ErrInput
	}
	switch v.Kind {
	case ScopedPersistentNativeRoot:
		if v.FirstMember != nil || reflect.DeepEqual(v.OriginalRoot, v.SelectedRoot) {
			return ErrDenied
		}
	case ScopedPersistentOriginalGroupMember:
		if v.FirstMember == nil || !scopedPersistentRoleValid(*v.FirstMember) || v.OriginalRoot.MemberSetSHA256 == "" || !reflect.DeepEqual(v.OriginalRoot, v.SelectedRoot) {
			return ErrDenied
		}
	default:
		return ErrInput
	}
	return nil
}
func ScopedPersistentRequiredPermissions(v ScopedPersistentPathRecipe) ScopedPersistentRepairPermissions {
	return ScopedPersistentRepairPermissions{WithinOriginalGroup: v.Kind == ScopedPersistentOriginalGroupMember,
		AllowSelectedOtherRoot: v.Kind == ScopedPersistentNativeRoot,
		DirectToProxy:          v.OriginalDirection == "direct" && v.SelectedDirection == "proxy", ProxyToDirect: v.OriginalDirection == "proxy" && v.SelectedDirection == "direct"}
}
func scopedPersistentRuleValid(r ScopedPersistentRuleAnchor) bool {
	return token(r.RuleSpace, 128) && validHash(r.RuleFingerprint) && safePath(r.OriginalAdapter) && r.Disposition == "route" &&
		(r.ResolutionKind == routing.RuleResolutionConcreteRule || r.ResolutionKind == routing.RuleResolutionProfileFallback)
}
func ValidateScopedPersistentRepairSource(v ScopedPersistentRepairSourceFacts) (*Snapshot, error) {
	if v.SchemaVersion != ScopedPersistentRepairSchema || !token(v.CaptureReference, 256) || !token(v.ProfileID, 128) || !validHash(v.ProfileContentSHA256) || !validHash(v.ConfigurationRevision) || !validHash(v.SourceBindingSHA256) || !scopedPersistentRuleValid(v.Rule) ||
		ValidateScopedPersistentPathRecipe(v.Recipe) != nil || v.Rule.OriginalAdapter != v.Recipe.OriginalRoot.Name || v.ScopeSnapshot.ProfileID != v.ProfileID || v.ScopeSnapshot.ConfigurationRevision != v.ConfigurationRevision ||
		!token(v.ObservationReference, 256) || !token(v.AttemptReference, 256) || !token(v.OriginalCandidateReference, 256) || !token(v.SelectedCandidateReference, 256) || v.OriginalCandidateReference == v.SelectedCandidateReference || v.IssuedAtUnixMS <= 0 || v.ValidUntilUnixMS <= v.IssuedAtUnixMS {
		return nil, ErrFence
	}
	s, err := FreezeSnapshot(v.ScopeSnapshot)
	if err != nil {
		return nil, err
	}
	if v.SourceBindingSHA256 != ScopedPersistentRepairSourceBinding(v) {
		return nil, ErrFence
	}
	return s, nil
}

// Native/Core independently authenticate the completed ledger witness. This
// validator checks its detached bounded facts without granting permissions.
func validateScopedPersistentEvidence(v ScopedPersistentRepairEvidence) error {
	if !validHash(v.IdentitySHA256) || !token(v.ComparisonReference, 256) || !token(v.ManualAuthorizationReference, 256) || !token(v.ObservationReference, 256) || !token(v.AttemptReference, 256) ||
		!token(v.OriginalCandidateReference, 256) || !token(v.SelectedCandidateReference, 256) || v.OriginalCandidateReference == v.SelectedCandidateReference || v.Target.Identity.Kind != routing.TargetDomain || v.Target.Identity.Protocol != routing.TargetTCP ||
		v.VerifiedAtUnixMS <= 0 || v.ValidUntilUnixMS <= v.VerifiedAtUnixMS || v.ValidUntilUnixMS-v.VerifiedAtUnixMS > 120000 || v.Original.Path != v.OriginalCandidateReference || v.Selected.Path != v.SelectedCandidateReference || v.Original.Target != v.Target.Identity || v.Selected.Target != v.Target.Identity || !v.Original.ContextValid || !v.Selected.ContextValid {
		return ErrEvidence
	}
	if _, err := ExactPersistentRepairScope(v.Target); err != nil {
		return err
	}
	failed := v.Original.Layers
	if len(failed) < 1 || len(failed) > 3 || failed[len(failed)-1].Outcome != "failed" {
		return ErrEvidence
	}
	last := failed[len(failed)-1]
	if last.Failure != "transport_failed" && !(last.Name == "tls" && last.Failure == "certificate_invalid") && !(last.Name == "http" && last.Failure == "contract_mismatch") {
		return ErrEvidence
	}
	for i, l := range failed {
		if l.Name != []string{"adapter", "tls", "http"}[i] || i < len(failed)-1 && l != scopedPersistentSuccessLayer(i) {
			return ErrEvidence
		}
	}
	count := 2
	if v.HTTP != nil {
		count = 3
		if routing.ValidateTargetVerificationContract(v.Target.Identity, *v.HTTP) != nil || v.Selected.HTTPContractID != v.HTTP.ID || !v.Selected.BodyComplete || v.Selected.BodySHA256 != v.HTTP.BodySHA256 || v.Selected.HTTPStatus != v.HTTP.StatusCode || v.Selected.BodyBytes > v.HTTP.BodyLimit {
			return ErrEvidence
		}
	}
	if len(v.Selected.Layers) != count || len(v.Selected.CertificateSHA256) != 64 || !validHash("sha256:"+v.Selected.CertificateSHA256) {
		return ErrEvidence
	}
	for i, l := range v.Selected.Layers {
		if l != scopedPersistentSuccessLayer(i) {
			return ErrEvidence
		}
	}
	for _, r := range []routing.TargetVerificationResult{v.Original, v.Selected} {
		if r.ElapsedMS < 0 || r.ElapsedMS > 15000 || r.ReadBytes < 0 || r.ReadBytes > routing.TargetVerificationMaxReadBytes || r.WrittenBytes < 0 || r.WrittenBytes > routing.TargetVerificationMaxWriteBytes || r.BodyBytes < 0 || r.BodyBytes > routing.TargetVerificationMaxBodyBytes+1 {
			return ErrEvidence
		}
	}
	return nil
}
func scopedPersistentSuccessLayer(i int) routing.TargetVerificationLayer {
	if i == 0 {
		return routing.TargetVerificationLayer{Name: "adapter", Outcome: "returned_connection"}
	}
	return routing.TargetVerificationLayer{Name: []string{"adapter", "tls", "http"}[i], Outcome: "verified"}
}

func ScopedPersistentRepairPreviewIdentity(v ScopedPersistentRepairPreview) string {
	v.IdentitySHA256 = ""
	return contentHash(struct {
		Domain  string
		Preview ScopedPersistentRepairPreview
	}{"netpilot-scoped-persistent-review-v1", v})
}
func ScopedPersistentRepairRecordIdentity(v ScopedPersistentRepairRecord) string {
	v.IdentitySHA256 = ""
	return contentHash(struct {
		Domain string
		Record ScopedPersistentRepairRecord
	}{"netpilot-scoped-persistent-record-v1", v})
}

func BuildScopedPersistentRepairPreview(source ScopedPersistentRepairSourceFacts, evidence ScopedPersistentRepairEvidence, scope PersistentRepairScope, permissions ScopedPersistentRepairPermissions, now int64) (ScopedPersistentRepairPreview, error) {
	s, err := ValidateScopedPersistentRepairSource(source)
	if err != nil {
		return ScopedPersistentRepairPreview{}, err
	}
	if validateScopedPersistentEvidence(evidence) != nil || source.ObservationReference != evidence.ObservationReference || source.AttemptReference != evidence.AttemptReference || source.OriginalCandidateReference != evidence.OriginalCandidateReference || source.SelectedCandidateReference != evidence.SelectedCandidateReference ||
		permissions != ScopedPersistentRequiredPermissions(source.Recipe) || now < source.IssuedAtUnixMS || now < evidence.VerifiedAtUnixMS || now >= source.ValidUntilUnixMS || now >= evidence.ValidUntilUnixMS {
		return ScopedPersistentRepairPreview{}, ErrFence
	}
	scope, err = canonicalRepairScope(scope)
	if err != nil {
		return ScopedPersistentRepairPreview{}, err
	}
	if _, err = scopePredicate(s, scope, evidence.Target); err != nil {
		return ScopedPersistentRepairPreview{}, err
	}
	exact, _ := ExactPersistentRepairScope(evidence.Target)
	v := ScopedPersistentRepairPreview{SchemaVersion: ScopedPersistentRepairSchema, ProfileID: source.ProfileID, ProfileContentSHA256: source.ProfileContentSHA256, ConfigurationRevision: source.ConfigurationRevision, SourceBindingSHA256: source.SourceBindingSHA256, Rule: source.Rule, Recipe: clone(source.Recipe), Scope: scope, ProviderBindings: []ScopedPersistentProviderBinding{}, Permissions: permissions, Evidence: clone(evidence), ScopeExpanded: !samePersistentScope(scope, exact), NewConnectionsOnly: true, BusinessCompletion: "unconfirmed", CreatedAtUnixMS: now, ReviewUntilUnixMS: min(now+30000, source.ValidUntilUnixMS, evidence.ValidUntilUnixMS)}
	for _, name := range scope.AddressProviders {
		p := s.providers[name]
		v.ProviderBindings = append(v.ProviderBindings, ScopedPersistentProviderBinding{Name: name, ContentRevision: p.ContentRevision})
	}
	v.IdentitySHA256 = ScopedPersistentRepairPreviewIdentity(v)
	return v, nil
}
func CommitScopedPersistentRepair(v ScopedPersistentRepairPreview, id string, revision uint64, acknowledgePersistent, acknowledgeExpanded bool, now int64) (ScopedPersistentRepairRecord, error) {
	if !acknowledgePersistent || v.ScopeExpanded && !acknowledgeExpanded {
		return ScopedPersistentRepairRecord{}, ErrDenied
	}
	if err := ValidateScopedPersistentRepairPreview(v); err != nil {
		return ScopedPersistentRepairRecord{}, err
	}
	if !validPersistentRepairID(id) || revision == 0 || now < v.CreatedAtUnixMS || now >= v.ReviewUntilUnixMS {
		return ScopedPersistentRepairRecord{}, ErrExpired
	}
	r := ScopedPersistentRepairRecord{SchemaVersion: ScopedPersistentRepairSchema, ID: id, Revision: revision, SavedAtUnixMS: now, Origin: "explicit_persistent_review_confirm", Reviewed: clone(v)}
	r.IdentitySHA256 = ScopedPersistentRepairRecordIdentity(r)
	return r, nil
}
func ValidateScopedPersistentRepairPreview(v ScopedPersistentRepairPreview) error {
	if v.SchemaVersion != ScopedPersistentRepairSchema || !token(v.ProfileID, 128) || !validHash(v.ProfileContentSHA256) || !validHash(v.ConfigurationRevision) || !validHash(v.SourceBindingSHA256) || !scopedPersistentRuleValid(v.Rule) || ValidateScopedPersistentPathRecipe(v.Recipe) != nil || v.Rule.OriginalAdapter != v.Recipe.OriginalRoot.Name ||
		v.Permissions != ScopedPersistentRequiredPermissions(v.Recipe) || validateScopedPersistentEvidence(v.Evidence) != nil || !v.NewConnectionsOnly || v.BusinessCompletion != "unconfirmed" || v.CreatedAtUnixMS < v.Evidence.VerifiedAtUnixMS || v.ReviewUntilUnixMS <= v.CreatedAtUnixMS || v.ReviewUntilUnixMS > v.Evidence.ValidUntilUnixMS || v.ReviewUntilUnixMS-v.CreatedAtUnixMS > 30000 || v.IdentitySHA256 != ScopedPersistentRepairPreviewIdentity(v) {
		return ErrFence
	}
	scope, err := canonicalRepairScope(v.Scope)
	if err != nil || !samePersistentScope(scope, v.Scope) {
		return ErrInput
	}
	exact, err := ExactPersistentRepairScope(v.Evidence.Target)
	if err != nil || v.ScopeExpanded == samePersistentScope(exact, scope) {
		return ErrInput
	}
	if len(v.ProviderBindings) != len(scope.AddressProviders) {
		return ErrFence
	}
	for i, p := range v.ProviderBindings {
		if p.Name != scope.AddressProviders[i] || !validHash(p.ContentRevision) {
			return ErrFence
		}
	}
	encoded, err := json.Marshal(v)
	if err != nil || len(encoded) > MaxPersistentRepairBytes {
		return ErrInput
	}
	return nil
}
func ValidateScopedPersistentRepairRecord(v ScopedPersistentRepairRecord) error {
	if v.SchemaVersion != ScopedPersistentRepairSchema || !validPersistentRepairID(v.ID) || v.Revision == 0 || v.Origin != "explicit_persistent_review_confirm" || ValidateScopedPersistentRepairPreview(v.Reviewed) != nil || v.SavedAtUnixMS < v.Reviewed.CreatedAtUnixMS || v.SavedAtUnixMS >= v.Reviewed.ReviewUntilUnixMS || v.IdentitySHA256 != ScopedPersistentRepairRecordIdentity(v) {
		return ErrFence
	}
	return nil
}

// Native matches the actual original rule/UID/subrule before this pure scope
// evaluator runs. Unknown/missing address providers never become empty sets.
func PrepareScopedPersistentRepairScope(input SnapshotInput, record ScopedPersistentRepairRecord) (*PreparedScopedPersistentRepairScope, error) {
	if ValidateScopedPersistentRepairRecord(record) != nil || input.ProfileID != record.Reviewed.ProfileID || input.ConfigurationRevision != record.Reviewed.ConfigurationRevision {
		return nil, ErrFence
	}
	s, err := FreezeSnapshot(input)
	if err != nil {
		return nil, err
	}
	for _, b := range record.Reviewed.ProviderBindings {
		p, ok := s.providers[b.Name]
		if !ok || p.ContentRevision != b.ContentRevision {
			return nil, ErrPersistentRepairNeedsReview
		}
	}
	p, err := scopePredicate(s, record.Reviewed.Scope, record.Reviewed.Evidence.Target)
	if err != nil {
		return nil, err
	}
	return &PreparedScopedPersistentRepairScope{snapshot: s, predicate: p, target: record.Reviewed.Evidence.Target.Identity}, nil
}

type PreparedScopedPersistentRepairScope struct {
	snapshot  *Snapshot
	predicate Predicate
	target    routing.TargetIdentity
}

func (p *PreparedScopedPersistentRepairScope) Match(target routing.TargetIdentity, address string, fake bool) Truth {
	if p == nil || p.snapshot == nil || fake || target.Port != p.target.Port || target.Protocol != p.target.Protocol || target.Kind != routing.TargetDomain || localRepairDomain(target.Value) {
		return DoesNotMatch
	}
	if _, ok := routing.PublicTargetAddress(address); !ok {
		return DoesNotMatch
	}
	t := Target{Identity: target, Address: address}
	if !t.valid() {
		return DoesNotMatch
	}
	return p.snapshot.evaluate(p.predicate, t)
}

// Portable desired input intentionally carries neither evidence nor authority.
type ScopedPersistentRepairInput struct {
	SchemaVersion  uint32                     `json:"schema_version"`
	Target         Target                     `json:"target"`
	Scope          PersistentRepairScope      `json:"scope"`
	Recipe         ScopedPersistentPathRecipe `json:"recipe"`
	PreviousState  string                     `json:"previous_state"`
	IdentitySHA256 string                     `json:"identity_sha256"`
}

func NewScopedPersistentRepairInput(v ScopedPersistentRepairRecord, state string) (ScopedPersistentRepairInput, error) {
	if ValidateScopedPersistentRepairRecord(v) != nil {
		return ScopedPersistentRepairInput{}, ErrInput
	}
	r := ScopedPersistentRepairInput{SchemaVersion: 1, Target: v.Reviewed.Evidence.Target, Scope: clone(v.Reviewed.Scope), Recipe: clone(v.Reviewed.Recipe), PreviousState: state}
	r.IdentitySHA256 = ScopedPersistentRepairInputIdentity(r)
	return r, ValidateScopedPersistentRepairInput(r)
}
func ScopedPersistentRepairInputIdentity(v ScopedPersistentRepairInput) string {
	v.IdentitySHA256 = ""
	return contentHash(struct {
		Domain string
		Input  ScopedPersistentRepairInput
	}{"netpilot-scoped-portable-repair-input-v1", v})
}
func ValidateScopedPersistentRepairInput(v ScopedPersistentRepairInput) error {
	scope, err := canonicalRepairScope(v.Scope)
	if err != nil || !samePersistentScope(scope, v.Scope) || v.SchemaVersion != 1 || ValidateScopedPersistentPathRecipe(v.Recipe) != nil || v.IdentitySHA256 != ScopedPersistentRepairInputIdentity(v) || !strings.Contains("|enabled|disabled|needs_review|", "|"+v.PreviousState+"|") {
		return ErrInput
	}
	_, err = ExactPersistentRepairScope(v.Target)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(v)
	if err != nil || len(encoded) > MaxPersistentRepairBytes {
		return ErrInput
	}
	return nil
}
