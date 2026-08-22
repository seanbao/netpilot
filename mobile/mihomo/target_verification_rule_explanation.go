package mihomo

import (
	"time"

	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/rulerepair"
)

const maxTargetExplanationRows = 16

// A read-only explanation of the same native match as the fixed-address
// comparison. It is deliberately outside the repair-authorizing comparison.
type targetRuleExplanation struct {
	Status                string                `json:"status"`
	ReasonCode            string                `json:"reason_code"`
	SnapshotSHA256        string                `json:"snapshot_sha256,omitempty"`
	ConfigurationRevision string                `json:"configuration_revision,omitempty"`
	NativeRevision        string                `json:"native_revision,omitempty"`
	MatchedIndex          uint32                `json:"matched_index"`
	MatchedFingerprint    string                `json:"matched_fingerprint,omitempty"`
	OriginalPath          string                `json:"original_path,omitempty"`
	Later                 []targetRuleShadowRow `json:"later"`
	TotalRules            uint32                `json:"total_rules"`
	Complete              bool                  `json:"complete"`
	RowsTruncated         bool                  `json:"rows_truncated"`
	CapturedAtUnixMS      int64                 `json:"captured_at_unix_ms"`
	ValidUntilUnixMS      int64                 `json:"valid_until_unix_ms"`
}

type targetRuleShadowRow struct {
	Index           uint32 `json:"index"`
	Fingerprint     string `json:"fingerprint"`
	Path            string `json:"path"`
	PredicateResult string `json:"predicate_result"`
}

func unavailableTargetRuleExplanation(reason string) *targetRuleExplanation {
	return &targetRuleExplanation{Status: "unavailable", ReasonCode: reason, Later: []targetRuleShadowRow{}}
}

func retainTargetRuleExplanationLocked(job *targetVerificationJob) {
	if job.scopedComparison != nil {
		retainScopedTargetRuleExplanationLocked(job)
		return
	}
	proof := job.comparison
	if proof == nil {
		return
	}
	job.receipt.RuleExplanation = unavailableTargetRuleExplanation("rule_context_unavailable")
	if proof.Rule.RuleSpace != "main" || !proof.Rule.RuleIndexKnown {
		return
	}
	before, err := temporaryTargetAuthorityLocked(time.Now().UnixMilli())
	if err != nil || before != job.comparisonAuthority {
		return
	}
	projection, err := captureRuleRepairProjection(proof.Source.Profile.ID, proof.Source.ConfigurationRevision, proof.Source.ArtifactSHA256)
	if err != nil {
		return
	}
	value := targetRuleExplanationForProjection(projection, rulerepair.Context{SnapshotIdentity: projection.snapshot.Identity(), OwnerEpoch: proof.Source.OwnerEpoch,
		NetworkContextID: proof.DNSCapture.NetworkContextID, DNSContextID: proof.DNSCapture.DNSContextID},
		rulerepair.Target{Identity: proof.Target, Address: proof.DestinationIP}, proof.Rule.RuleIndex, proof.Rule.RuleFingerprint, proof.Original.Path, proof.ValidUntilUnixMS)
	if value == nil {
		return
	}
	after, err := temporaryTargetAuthorityLocked(time.Now().UnixMilli())
	if err != nil || after != before || !projection.native.Current() || value.CapturedAtUnixMS >= value.ValidUntilUnixMS {
		return
	}
	job.ruleProjection, job.receipt.RuleExplanation = projection, value
}

// The completed scoped ledger supplies the exact observed rule and address.
// This read-only projection does not mint a legacy comparison or a new grant.
func retainScopedTargetRuleExplanationLocked(job *targetVerificationJob) {
	job.receipt.RuleExplanation = unavailableTargetRuleExplanation("rule_context_unavailable")
	if !scopedTargetRuleExplanationSourceCurrentLocked(job, time.Now().UnixMilli()) {
		return
	}
	proof := job.scopedComparison
	p := proof.manual.prepared
	b := p.permit.binding
	if proof.facts.Rule.RuleSpace != "main" {
		return
	}
	projection, err := captureRuleRepairProjection(b.ProfileID, b.ConfigurationRevision, b.Publication.ArtifactSHA256)
	if err != nil {
		return
	}
	value := targetRuleExplanationForProjection(projection, rulerepair.Context{SnapshotIdentity: projection.snapshot.Identity(), OwnerEpoch: b.Publication.OwnerEpoch,
		NetworkContextID: proof.facts.NetworkContextID, DNSContextID: proof.facts.DNSContextID},
		rulerepair.Target{Identity: proof.facts.Target, Address: proof.facts.DestinationIP}, proof.facts.Rule.RuleIndex,
		proof.facts.Rule.RuleFingerprint, proof.facts.Rule.OriginalAdapter, proof.facts.ValidUntilUnixMS)
	if value == nil || !scopedTargetRuleExplanationSourceCurrentLocked(job, time.Now().UnixMilli()) || !projection.native.Current() {
		return
	}
	job.ruleProjection, job.receipt.RuleExplanation = projection, value
}

// operations is held. Never call a Core grant or a NativeCurrent reader that
// itself takes operations. A Query only suppresses stale retained explanation.
func scopedTargetRuleExplanationSourceCurrentLocked(job *targetVerificationJob, now int64) bool {
	if job == nil || job.scopedManual == nil || job.scopedComparison == nil {
		return false
	}
	return job.scopedComparison.manual == job.scopedManual && job.scopedManual.job == job && job.scopedComparison.currentLocked(now)
}

func targetRuleExplanationForProjection(projection *ruleRepairProjection, context rulerepair.Context, target rulerepair.Target, index uint32, fingerprint, original string, validUntil int64) *targetRuleExplanation {
	if projection == nil || !projection.native.Current() || int(index) >= len(projection.native.Rules) {
		return nil
	}
	matched := projection.native.Rules[index]
	if matched.Fingerprint != fingerprint || matched.OriginalAdapter != original || matched.AdapterDisposition != "route" {
		return nil
	}
	analysis, err := projection.snapshot.AnalyzePriority(context, target, int(index), fingerprint)
	if err != nil {
		return nil
	}
	value := &targetRuleExplanation{Status: "available", ReasonCode: "same_match_snapshot", SnapshotSHA256: projection.snapshot.Identity(),
		ConfigurationRevision: projection.snapshot.Input().ConfigurationRevision, NativeRevision: projection.nativeRevision, MatchedIndex: index,
		MatchedFingerprint: fingerprint, OriginalPath: original, TotalRules: uint32(len(projection.native.Rules)),
		Complete: analysis.Complete, RowsTruncated: len(analysis.Later) > maxTargetExplanationRows, Later: []targetRuleShadowRow{},
		CapturedAtUnixMS: time.Now().UnixMilli(), ValidUntilUnixMS: validUntil}
	for _, row := range analysis.Later[:min(len(analysis.Later), maxTargetExplanationRows)] {
		value.Later = append(value.Later, targetRuleShadowRow{Index: uint32(row.Index), Fingerprint: row.Fingerprint, Path: row.Path, PredicateResult: string(row.PredicateResult)})
	}
	if value.CapturedAtUnixMS >= value.ValidUntilUnixMS {
		return nil
	}
	return value
}

// Querying does not recapture, recompute, renew or alter the historical
// verification. Source changes suppress the explanation independently of the
// retained layer facts and comparison reference.
func encodeTargetVerificationReceiptLocked(job *targetVerificationJob) (string, error) {
	view := job.receipt
	if value := view.RuleExplanation; value != nil && value.Status == "available" {
		if job.scopedComparison != nil {
			now := time.Now().UnixMilli()
			if now < value.CapturedAtUnixMS || now >= value.ValidUntilUnixMS || !scopedTargetRuleExplanationSourceCurrentLocked(job, now) || job.ruleProjection == nil || !job.ruleProjection.native.Current() {
				view.RuleExplanation = unavailableTargetRuleExplanation("source_changed_or_expired")
			}
			return encodeDNSRecovery(view)
		}
		now := time.Now().UnixMilli()
		current, err := temporaryTargetAuthorityLocked(now)
		expected := job.comparisonAuthority
		current.SnapshotIdentitySHA256, expected.SnapshotIdentitySHA256 = "", ""
		current.SnapshotGeneration, expected.SnapshotGeneration = 0, 0
		address, public := routing.PublicTargetAddress(job.request.FixedDestinationIP)
		if err != nil || current != expected || now < value.CapturedAtUnixMS || now >= value.ValidUntilUnixMS ||
			job.ruleProjection == nil || !job.ruleProjection.native.Current() || dnsCapture != job.capture ||
			!targetComparisonMapperCurrent(job) || !public || job.isFakeIP(address) {
			view.RuleExplanation = unavailableTargetRuleExplanation("source_changed_or_expired")
		} else {
			after, afterErr := temporaryTargetAuthorityLocked(time.Now().UnixMilli())
			after.SnapshotIdentitySHA256, after.SnapshotGeneration = "", 0
			if afterErr != nil || after != current || !job.ruleProjection.native.Current() {
				view.RuleExplanation = unavailableTargetRuleExplanation("source_changed_or_expired")
			}
		}
	}
	return encodeDNSRecovery(view)
}
