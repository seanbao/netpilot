package rulerepair

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"

	"github.com/seanbao/netpilot/internal/routing"
)

const (
	PersistentRepairSchemaVersion = 1
	MaxPersistentRepairBytes      = 32 * 1024
)

var ErrPersistentRepairNeedsReview = errors.New("persistent repair: original configuration or rules changed; review again")

// PersistentRepairPreview keeps the long-term directive separate from the
// short review lease and from the historical verification's validity.
type PersistentRepairPreview struct {
	Scope                   PersistentRepairScope `json:"scope"`
	SourceProposalIdentity  string                `json:"source_proposal_identity"`
	SourceBindingSHA256     string                `json:"source_binding_sha256"`
	ConfigurationRevision   string                `json:"configuration_revision"`
	Target                  Target                `json:"verified_target"`
	ProfileID               string                `json:"profile_id"`
	Path                    string                `json:"path"`
	OriginalRuleIndex       int                   `json:"original_rule_index"`
	OriginalRuleFingerprint string                `json:"original_rule_fingerprint"`
	FailureIdentity         string                `json:"failure_identity"`
	ComparisonIdentity      string                `json:"comparison_identity"`
	EvidenceKind            string                `json:"evidence_kind"`
	VerifiedLayer           string                `json:"verified_layer"`
	VerifiedAtUnixMS        int64                 `json:"verified_at_unix_ms"`
	CreatedAtUnixMS         int64                 `json:"created_at_unix_ms"`
	ReviewUntilUnixMS       int64                 `json:"review_until_unix_ms"`
	ScopeExpanded           bool                  `json:"scope_expanded"`
	NewConnectionsOnly      bool                  `json:"new_connections_only"`
	BusinessCompletion      string                `json:"business_completion"`
	IdentitySHA256          string                `json:"identity_sha256"`
}

type PersistentRepairProposal struct {
	view       PersistentRepairPreview
	revalidate func(*Snapshot, RepairAuthority, int64) error
}

func PreviewPersistentRepair(s *Snapshot, source *Proposal, authority RepairAuthority, requested PersistentRepairScope, nowMS int64) (*PersistentRepairProposal, error) {
	if source == nil {
		return nil, ErrEvidence
	}
	base, err := source.ValidateForApply(s, authority.Context, authority, source.view.Identity, nowMS)
	if err != nil {
		return nil, err
	}
	p, err := buildPersistentRepairPreview(s, base, requested, "observed_failure_comparison", nowMS,
		max(source.comparison.input.Original.FinishedUnixMS, source.comparison.input.Alternative.FinishedUnixMS),
		min(base.ExpiresUnixMS, source.comparison.input.Grant.ExpiresUnixMS, source.failure.input.ObservedUnixMS+EvidenceLifetimeMS))
	if err != nil {
		return nil, err
	}
	p.revalidate = func(current *Snapshot, currentAuthority RepairAuthority, now int64) error {
		_, err := source.ValidateForApply(current, currentAuthority.Context, currentAuthority, base.Identity, now)
		return err
	}
	return p, nil
}

func buildPersistentRepairPreview(s *Snapshot, base ProposalView, requested PersistentRepairScope, evidenceKind string, nowMS, verifiedAt, reviewUntil int64) (*PersistentRepairProposal, error) {
	exact, err := ExactPersistentRepairScope(base.Target)
	if err != nil {
		return nil, err
	}
	scope, err := canonicalRepairScope(requested)
	if err != nil {
		return nil, err
	}
	if _, err := scopePredicate(s, scope, base.Target); err != nil {
		return nil, err
	}
	view := PersistentRepairPreview{Scope: scope, SourceProposalIdentity: base.Identity, SourceBindingSHA256: persistentSourceBinding(s), ConfigurationRevision: base.ConfigurationRevision,
		Target: base.Target, ProfileID: base.ProfileID, Path: base.Path, OriginalRuleIndex: base.InsertBeforeIndex,
		OriginalRuleFingerprint: base.InsertBeforeFingerprint, FailureIdentity: base.FailureIdentity, ComparisonIdentity: base.ComparisonIdentity,
		EvidenceKind: evidenceKind, VerifiedLayer: base.VerifiedLayer, VerifiedAtUnixMS: verifiedAt,
		CreatedAtUnixMS: nowMS, ReviewUntilUnixMS: reviewUntil,
		ScopeExpanded: !samePersistentScope(scope, exact), NewConnectionsOnly: true, BusinessCompletion: "unconfirmed"}
	view.IdentitySHA256 = persistentPreviewIdentity(view)
	return &PersistentRepairProposal{view: view}, nil
}

func (p *PersistentRepairProposal) View() PersistentRepairPreview {
	if p == nil {
		return PersistentRepairPreview{}
	}
	return clone(p.view)
}

// PersistentRepairRecord is immutable business data. It deliberately has no
// expires_at: the owner controls enabled/revoked state separately. Publication
// still requires current source/constraint checks and a short execution lease.
// Content hashes are identities, not proof of a trusted commit or permission.
type PersistentRepairRecord struct {
	SchemaVersion  uint32                  `json:"schema_version"`
	ID             string                  `json:"id"`
	Revision       uint64                  `json:"revision"`
	SavedAtUnixMS  int64                   `json:"saved_at_unix_ms"`
	Reviewed       PersistentRepairPreview `json:"reviewed"`
	IdentitySHA256 string                  `json:"identity_sha256"`
}

// Commit must run in the owner's serialized durable transaction, after its
// record-slot CAS and exact native authority check. This function does no I/O.
// Widening requires the same displayed preview AND an explicit acknowledgement.
func (p *PersistentRepairProposal) Commit(s *Snapshot, authority RepairAuthority, reviewedIdentity, recordID string, revision uint64, acknowledgeExpanded bool, nowMS int64) (PersistentRepairRecord, error) {
	if p == nil || p.revalidate == nil || reviewedIdentity != p.view.IdentitySHA256 || persistentPreviewIdentity(p.view) != reviewedIdentity ||
		!validPersistentRepairID(recordID) || revision == 0 {
		return PersistentRepairRecord{}, ErrFence
	}
	if nowMS < p.view.CreatedAtUnixMS || nowMS >= p.view.ReviewUntilUnixMS {
		return PersistentRepairRecord{}, ErrExpired
	}
	if p.view.ScopeExpanded && !acknowledgeExpanded {
		return PersistentRepairRecord{}, ErrDenied
	}
	if err := p.revalidate(s, authority, nowMS); err != nil {
		return PersistentRepairRecord{}, err
	}
	if persistentSourceBinding(s) != p.view.SourceBindingSHA256 {
		return PersistentRepairRecord{}, ErrPersistentRepairNeedsReview
	}
	record := PersistentRepairRecord{SchemaVersion: PersistentRepairSchemaVersion, ID: recordID, Revision: revision, SavedAtUnixMS: nowMS, Reviewed: p.View()}
	record.IdentitySHA256 = persistentRecordIdentity(record)
	return record, nil
}

func validPersistentRepairID(id string) bool {
	return strings.HasPrefix(id, "prr1:") && len(id) == 37 && validHash("sha256:"+strings.TrimPrefix(id, "prr1:")+strings.Repeat("0", 32))
}

// A source binding survives an unchanged runtime restart. Artifact/owner/DNS
// handles are deliberately NOT durable authority. It includes the complete
// configuration revision, native rule definitions/order, provider CONTENT and
// opaque-rule revision; changing any of these requires a new reviewed preview.
func persistentSourceBinding(s *Snapshot) string {
	if s == nil {
		return ""
	}
	return s.persistentBinding
}

func persistentSourceBindingFromInput(input SnapshotInput) string {
	input.ArtifactSHA256 = ""
	return contentHash(struct {
		Domain string
		Source SnapshotInput
	}{"netpilot-persistent-repair-source-v1", input})
}

func persistentPreviewIdentity(v PersistentRepairPreview) string {
	v.IdentitySHA256 = ""
	return contentHash(struct {
		Domain string
		View   PersistentRepairPreview
	}{"netpilot-persistent-repair-review-v1", v})
}
func persistentRecordIdentity(v PersistentRepairRecord) string {
	v.IdentitySHA256 = ""
	return contentHash(struct {
		Domain string
		Record PersistentRepairRecord
	}{"netpilot-persistent-repair-record-v1", v})
}

func ValidatePersistentRepairRecord(record PersistentRepairRecord) error {
	view := record.Reviewed
	scope, err := canonicalRepairScope(view.Scope)
	if err != nil || !samePersistentScope(scope, view.Scope) || record.SchemaVersion != PersistentRepairSchemaVersion || !validPersistentRepairID(record.ID) || record.Revision == 0 ||
		view.CreatedAtUnixMS < view.VerifiedAtUnixMS || view.VerifiedAtUnixMS <= 0 || view.ReviewUntilUnixMS <= view.CreatedAtUnixMS ||
		view.ReviewUntilUnixMS-view.VerifiedAtUnixMS > EvidenceLifetimeMS ||
		record.SavedAtUnixMS < view.CreatedAtUnixMS || record.SavedAtUnixMS >= view.ReviewUntilUnixMS || !view.NewConnectionsOnly || view.BusinessCompletion != "unconfirmed" ||
		!token(view.ProfileID, 256) || !safePath(view.Path) || view.OriginalRuleIndex < 0 || view.OriginalRuleIndex >= MaxRules ||
		(view.VerifiedLayer != "tls" && view.VerifiedLayer != "http") {
		return ErrInput
	}
	if view.EvidenceKind != "observed_failure_comparison" && view.EvidenceKind != "native_fixed_address_comparison" {
		return ErrInput
	}
	exact, err := ExactPersistentRepairScope(view.Target)
	if err != nil || view.ScopeExpanded == samePersistentScope(exact, view.Scope) {
		return ErrInput
	}
	for _, hash := range []string{view.SourceProposalIdentity, view.SourceBindingSHA256, view.ConfigurationRevision, view.OriginalRuleFingerprint, view.FailureIdentity, view.ComparisonIdentity, view.IdentitySHA256, record.IdentitySHA256} {
		if !validHash(hash) {
			return ErrInput
		}
	}
	encoded, err := json.Marshal(record)
	if err != nil || len(encoded) > MaxPersistentRepairBytes || view.IdentitySHA256 != persistentPreviewIdentity(view) || record.IdentitySHA256 != persistentRecordIdentity(record) {
		return ErrFence
	}
	return nil
}

func DecodePersistentRepairRecord(encoded []byte) (PersistentRepairRecord, error) {
	if len(encoded) == 0 || len(encoded) > MaxPersistentRepairBytes {
		return PersistentRepairRecord{}, ErrInput
	}
	var record PersistentRepairRecord
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&record); err != nil || ValidatePersistentRepairRecord(record) != nil {
		return PersistentRepairRecord{}, ErrInput
	}
	canonical, _ := json.Marshal(record)
	if !bytes.Equal(canonical, encoded) {
		return PersistentRepairRecord{}, ErrInput // includes duplicate fields/trailing data
	}
	return record, nil
}

type PersistentRepairMatchInput struct {
	// The actual original native match; a later matching row grants no override.
	RuleIndex           int
	RuleFingerprint     string
	OriginalPath        string
	Target              routing.TargetInput
	ActualAddressIsFake bool
	Authority           RepairAuthority
}

// MatchPersistentRepair cannot install or dial. The runtime owner supplies an
// active committed record and CURRENT rule match, DNS provenance and policy.
// It must also validate the retained native snapshot before using the result.
func MatchPersistentRepair(record PersistentRepairRecord, s *Snapshot, input PersistentRepairMatchInput) (Truth, error) {
	if err := ValidatePersistentRepairRecord(record); err != nil {
		return Unknown, err
	}
	if s == nil || persistentSourceBinding(s) != record.Reviewed.SourceBindingSHA256 {
		return Unknown, ErrPersistentRepairNeedsReview
	}
	if !input.Authority.Context.valid() || input.Authority.Context.SnapshotIdentity != s.identity || input.Target.NowUnixMS < record.SavedAtUnixMS {
		return Unknown, ErrFence
	}
	if input.RuleIndex != record.Reviewed.OriginalRuleIndex || input.RuleFingerprint != record.Reviewed.OriginalRuleFingerprint || input.RuleIndex >= len(s.input.Rules) {
		return DoesNotMatch, nil
	}
	row := s.input.Rules[input.RuleIndex]
	if row.Fingerprint != input.RuleFingerprint || row.Path != input.OriginalPath {
		return Unknown, ErrFence
	}
	if input.ActualAddressIsFake {
		return DoesNotMatch, nil
	}
	if _, public := routing.PublicTargetAddress(input.Target.DestinationIP); !public {
		return DoesNotMatch, nil
	}
	// DestinationIP is the currently resolved real address. Fake inbound flags
	// describe provenance only and must never excuse a private actual address.
	target, err := routing.NormalizeTarget(input.Target)
	if err != nil {
		return Unknown, err
	}
	actual := Target{Identity: target.Identity, Address: input.Target.DestinationIP}
	if !actual.valid() || localRepairDomain(actual.Identity.Value) || !canRepair(s, FailureInput{Target: actual, RuleIndex: input.RuleIndex}, record.Reviewed.Path, input.Authority) {
		return DoesNotMatch, nil
	}
	predicate, err := scopePredicate(s, record.Reviewed.Scope, record.Reviewed.Target)
	if err != nil {
		return Unknown, err
	}
	return s.evaluate(predicate, actual), nil
}
