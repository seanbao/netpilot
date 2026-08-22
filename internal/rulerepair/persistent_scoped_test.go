package rulerepair

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func scopedPersistentModelFixture(t *testing.T) (ScopedPersistentRepairSourceFacts, ScopedPersistentRepairEvidence) {
	t.Helper()
	h := func(s string) string { return "sha256:" + strings.Repeat(s, 64) }
	root := ScopedPersistentRouteRole{SourceKind: "configured", Name: "Review", Kind: "Selector", SemanticSHA256: h("a"), MemberSetSHA256: h("b")}
	member := ScopedPersistentRouteRole{SourceKind: "provider", Name: "healthy-alt", Kind: "Shadowsocks", ConfigurationSHA256: h("c"), SemanticSHA256: h("d"), ProviderName: "actual-provider"}
	recipe := ScopedPersistentPathRecipe{SchemaVersion: 1, Kind: ScopedPersistentOriginalGroupMember, OriginalRoot: root, SelectedRoot: root, FirstMember: &member, NestedBehavior: "native", OriginalDirection: "proxy", SelectedDirection: "proxy"}
	recipe.IdentitySHA256 = ScopedPersistentPathRecipeIdentity(recipe)
	target := routing.TargetIdentity{Kind: routing.TargetDomain, Value: "a.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}
	e := ScopedPersistentRepairEvidence{IdentitySHA256: h("e"), ComparisonReference: "verify:model", ManualAuthorizationReference: "manual:model", ObservationReference: "observed:model", AttemptReference: "attempt:model", OriginalCandidateReference: "branch:original", SelectedCandidateReference: "branch:selected", Target: Target{Identity: target, Address: "8.8.8.8"}, VerifiedAtUnixMS: 1000, ValidUntilUnixMS: 31000,
		Original: routing.TargetVerificationResult{Path: "branch:original", Target: target, ContextValid: true, Layers: []routing.TargetVerificationLayer{{Name: "adapter", Outcome: "failed", Failure: "transport_failed"}}}, Selected: routing.TargetVerificationResult{Path: "branch:selected", Target: target, ContextValid: true, CertificateSHA256: strings.Repeat("f", 64), Layers: []routing.TargetVerificationLayer{scopedPersistentSuccessLayer(0), scopedPersistentSuccessLayer(1)}}}
	s := ScopedPersistentRepairSourceFacts{SchemaVersion: 1, CaptureReference: "capture:model", ProfileID: "profile:model", ProfileContentSHA256: h("1"), ConfigurationRevision: h("2"), Rule: ScopedPersistentRuleAnchor{BindingOrdinal: 1, RuleSpace: "uid-subrule", RuleIndex: 0, RuleFingerprint: h("3"), ResolutionKind: routing.RuleResolutionConcreteRule, OriginalAdapter: "Review", Disposition: "route"}, Recipe: recipe,
		ScopeSnapshot: SnapshotInput{ProfileID: "profile:model", ConfigurationRevision: h("2"), ArtifactSHA256: h("4"), CapturedRulesRevision: h("5"), Rules: []Rule{{Fingerprint: h("3"), Source: "actual-native", Path: "Review", Disposition: "route", Predicate: Predicate{Kind: "opaque"}}}, Providers: []Provider{{Name: "actual-address-set", ContentRevision: h("6"), Predicate: Predicate{Kind: "ip_cidr", Value: "8.8.8.0/24"}}}}, ObservationReference: e.ObservationReference, AttemptReference: e.AttemptReference, OriginalCandidateReference: e.OriginalCandidateReference, SelectedCandidateReference: e.SelectedCandidateReference, IssuedAtUnixMS: 1000, ValidUntilUnixMS: 31000}
	s.SourceBindingSHA256 = ScopedPersistentRepairSourceBinding(s)
	return s, e
}

func TestScopedPersistentRecipePreservesActualFirstEdgeAndNativeNestedBehavior(t *testing.T) {
	s, _ := scopedPersistentModelFixture(t)
	if ValidateScopedPersistentPathRecipe(s.Recipe) != nil {
		t.Fatal("valid provider-member recipe")
	}
	for _, reason := range []string{"flatten-leaf", "missing-edge", "alias-root", "unknown-provider", "nested-override", "direction-broadening"} {
		t.Run(reason, func(t *testing.T) {
			r := clone(s.Recipe)
			switch reason {
			case "flatten-leaf":
				r.SelectedRoot = *r.FirstMember
			case "missing-edge":
				r.FirstMember = nil
			case "alias-root":
				r.SelectedRoot.Name = "global-same-name"
			case "unknown-provider":
				r.FirstMember.ProviderName = ""
			case "nested-override":
				r.NestedBehavior = "flatten_to_global_leaf"
			case "direction-broadening":
				r.SelectedDirection = "unknown"
			}
			r.IdentitySHA256 = ScopedPersistentPathRecipeIdentity(r)
			if ValidateScopedPersistentPathRecipe(r) == nil {
				t.Fatal("invalid stable config relationship accepted")
			}
		})
	}
}

func TestScopedPersistentModelRequiresIndependentConsentAndPreservesConjunctionProviderReview(t *testing.T) {
	s, e := scopedPersistentModelFixture(t)
	scope, _ := ExactPersistentRepairScope(e.Target)
	view, err := BuildScopedPersistentRepairPreview(s, e, scope, ScopedPersistentRequiredPermissions(s.Recipe), 1001)
	if err != nil {
		t.Fatal(err)
	}
	id := "prr1:" + strings.Repeat("1", 32)
	if _, err := CommitScopedPersistentRepair(view, id, 2, false, false, 1002); err == nil {
		t.Fatal("temporary/manual authority silently became persistent")
	}
	r, err := CommitScopedPersistentRepair(view, id, 2, true, false, 1002)
	if err != nil || ValidateScopedPersistentRepairRecord(r) != nil {
		t.Fatal(err)
	}
	p, err := PrepareScopedPersistentRepairScope(s.ScopeSnapshot, r)
	if err != nil {
		t.Fatal(err)
	}
	if p.Match(e.Target.Identity, "8.8.8.8", false) != Matches {
		t.Fatal("exact conjunction declined")
	}
	other := e.Target.Identity
	other.Value = "other.example"
	if p.Match(other, "8.8.8.8", false) != DoesNotMatch || p.Match(e.Target.Identity, "1.1.1.1", false) != DoesNotMatch || p.Match(e.Target.Identity, "8.8.8.8", true) != DoesNotMatch {
		t.Fatal("domain/address/fake boundary widened")
	}
	expanded := scope
	expanded.Domains = []string{}
	expanded.DomainSuffixes = []string{"example"}
	expanded.AddressPrefixes = []string{}
	expanded.AddressProviders = []string{"actual-address-set"}
	// Suffix syntax deliberately requires a dotted suffix; use verified name.
	expanded.DomainSuffixes = []string{"a.example"}
	v, err := BuildScopedPersistentRepairPreview(s, e, expanded, ScopedPersistentRequiredPermissions(s.Recipe), 1001)
	if err != nil || !v.ScopeExpanded {
		t.Fatal("address-provider expansion", err)
	}
	if _, err := CommitScopedPersistentRepair(v, id, 2, true, false, 1002); err == nil {
		t.Fatal("expanded scope not explicitly acknowledged")
	}
	if _, err := CommitScopedPersistentRepair(v, id, 2, true, true, 1002); err != nil {
		t.Fatal(err)
	}
	s.ScopeSnapshot.Providers = nil
	s.SourceBindingSHA256 = ScopedPersistentRepairSourceBinding(s)
	if _, err := BuildScopedPersistentRepairPreview(s, e, expanded, ScopedPersistentRequiredPermissions(s.Recipe), 1001); err == nil {
		t.Fatal("missing provider became empty or assumed set")
	}
}

func TestScopedPersistentContentIdentityNeverRenewsEvidenceOrPortableAuthority(t *testing.T) {
	s, e := scopedPersistentModelFixture(t)
	scope, _ := ExactPersistentRepairScope(e.Target)
	v, err := BuildScopedPersistentRepairPreview(s, e, scope, ScopedPersistentRequiredPermissions(s.Recipe), 1001)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CommitScopedPersistentRepair(v, "prr1:"+strings.Repeat("2", 32), 2, true, true, 31000); err == nil {
		t.Fatal("expired review renewed")
	}
	r, _ := CommitScopedPersistentRepair(v, "prr1:"+strings.Repeat("2", 32), 2, true, true, 1002)
	input, err := NewScopedPersistentRepairInput(r, "enabled")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(input)
	for _, permission := range []string{"comparison_reference", "manual_authorization_reference", "record_id", "permissions", "origin", "verified_at"} {
		if strings.Contains(string(raw), "\""+permission+"\"") {
			t.Fatal("portable input carried execution/probe permission", permission)
		}
	}
	if ValidateScopedPersistentRepairInput(input) != nil {
		t.Fatal("portable recipe discarded")
	}
	altered := clone(s)
	altered.ScopeSnapshot.ArtifactSHA256 = "sha256:" + strings.Repeat("9", 64)
	if ScopedPersistentRepairSourceBinding(altered) != s.SourceBindingSHA256 {
		t.Fatal("restart artifact mistaken for durable configuration change")
	}
	altered.Recipe.FirstMember.ProviderName = "replaced-provider"
	altered.Recipe.IdentitySHA256 = ScopedPersistentPathRecipeIdentity(altered.Recipe)
	if ScopedPersistentRepairSourceBinding(altered) == s.SourceBindingSHA256 {
		t.Fatal("provider role change missed")
	}
}
