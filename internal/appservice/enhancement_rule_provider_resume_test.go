package appservice

import (
	"crypto/sha256"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// Core trust-boundary fixture: the separate Native tests authenticate actual
// provider content. No HTTP provider is fetched by this unit test.
func enhancementRuleProviderResumeFixture(t *testing.T) (*Service, EnhancementRuleGrantReviewRequest, *enhancementExecutionTestReader, time.Time, string) {
	t.Helper()
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, group, reader, now := enhancementExecutionFixture(t, store)
	content := strings.Split(readTunnelArtifactFixture(t), "\nrules:\n")[0] + `
rule-providers:
  resume-rules:
    type: http
    behavior: domain
    url: https://rules.example/controlled.yaml
    path: ./providers/resume-rules.yaml
    interval: 3600
rules:
  - RULE-SET,resume-rules,AUTO
  - MATCH,REJECT
`
	profile := saveTunnelArtifactProfile(t, svc, content)
	upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{Enabled: true, Strategy: "balanced",
		CandidatePaths: []model.PathRef{{Type: "direct"}, {Type: "proxy_group", Name: "AUTO"}}})
	config := runtimeConfigForMutationTest(t, svc, profile.ID)
	artifact := prepareTunnelArtifactForTest(t, svc, profile.ID, config.StateVersion)
	proof := "sha256:" + strings.Repeat("e", 64)
	// Actual post-match vocabulary; the offline repair helper deliberately
	// supports fewer rule kinds and is not a trusted Native capture producer.
	fingerprint := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte("concrete_rule\x00rule\x00RuleSet\x00resume-rules\x00AUTO\x00AUTO\x00\x00")))
	row := reader.capture.Rules[0]
	row.BindingOrdinal, row.RuleDescriptorKnown = 0, true
	row.RuleKind, row.RuleValue, row.RuleFingerprint = "RuleSet", "resume-rules", fingerprint
	row.RuleProviderSemanticSHA256 = proof
	row.Dependencies = append(row.Dependencies, routing.RouteCatalogDependency{Kind: routing.RouteDependencyRuleProvider, Name: "resume-rules",
		Revision: reader.capture.Publication.RuleRevision, Available: true})
	last := reader.capture.Rules[3]
	last.BindingOrdinal, last.RuleIndex, last.RuleDescriptorKnown, last.RuleKind, last.RuleValue = 1, 1, true, "Match", ""
	reader.capture.RuleObjectCount, reader.capture.Rules = 2, []RuntimeCatalogNativeRule{row, last}
	reader.capture.Publication.OwnerEpoch = "rm1:" + strings.Repeat("6",32) + ":1"
	reader.capture.Publication.NativeEpoch += 2
	reader.capture.Publication.ArtifactSHA256 = "sha256:" + artifact.ConfigHash
	reader.graph.Publication = reader.capture.Publication
	admitted, err := svc.AdmitRuntimeRouteCatalog(t.Context(), RuntimeCatalogAdmissionRequest{ProfileID: profile.ID, ExpectedStateVersion: config.StateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, ExpectedOwnerEpoch: reader.capture.Publication.OwnerEpoch,
		ExpectedArtifactSHA256: reader.capture.Publication.ArtifactSHA256, NowUnixMS: now.UnixMilli()}, reader)
	if err != nil {
		t.Fatal(err)
	}
	return svc, EnhancementRuleGrantReviewRequest{ProfileID: profile.ID, ExpectedStateVersion: admitted.SourceStateVersion,
		ExpectedConfigurationRevision: config.ConfigurationRevision, CatalogIdentitySHA256: admitted.Catalog.IdentitySHA256,
		BindingOrdinal: 0, Permissions: group.Permissions}, reader, now, dir
}

func TestEnhancementRuleProviderResumeStrongContentsPersistAndRevalidateWithoutNewConfirm(t *testing.T) {
	for _, reason := range []string{"same_contents", "changed_contents", "legacy_missing_proof", "current_unknown_proof"} {
		t.Run(reason, func(t *testing.T) {
			svc, q, reader, now, dir := enhancementRuleProviderResumeFixture(t)
			review, err := svc.previewEnhancementRuleGrant(t.Context(), q, func() time.Time { return now })
			if err != nil || review.Scope.Rule.RuleProviderSemanticSHA256 != reader.capture.Rules[0].RuleProviderSemanticSHA256 {
				t.Fatal("new explicit review did not capture complete trusted provider semantics", err)
			}
			command := mutationRequestForTest(t, now, 864210, CoreMutationConfirmEnhancementGrant, confirmEnhancementGrantMutationPayload{ProfileID: q.ProfileID,
				ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256, ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
			confirmed, err := svc.executeCoreMutationAt(t.Context(), command, now.Add(time.Millisecond))
			if err != nil || confirmed.State != MutationStateCommitted {
				t.Fatal(err)
			}
			if reason == "legacy_missing_proof" {
				store := svc.stateStore()
				store.mu.Lock()
				err = store.mutateAndSaveLocked(func() {
					slot := &store.state.EnhancementGrants.Slots[0]
					slot.Record.Scope.Rule.RuleProviderSemanticSHA256 = ""
					slot.ScopeSHA256 = enhancementGrantScopeSHA256(slot.Record.Scope)
					slot.Record.IdentitySHA256 = enhancementGrantRecordSHA256(*slot.Record)
				})
				store.mu.Unlock()
				if err != nil {
					t.Fatal(err)
				}
			}
			want := cloneEnhancementGrants(svc.stateStore().state.EnhancementGrants)
			if err := svc.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := newFileStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			fresh := newServiceWithStore(reopened)
			t.Cleanup(func() { _ = fresh.Close() })
			if reason == "changed_contents" {
				reader.capture.Rules[0].RuleProviderSemanticSHA256 = "sha256:" + strings.Repeat("f", 64)
			}
			if reason == "current_unknown_proof" {
				reader.capture.Rules[0].RuleProviderSemanticSHA256 = ""
			}
			// Publication revision rotates on a real restart independently of content.
			reader.capture.Publication.RuleRevision = "sha256:" + strings.Repeat("9", 64)
			reader.capture.Rules[0].Dependencies[0].Revision = reader.capture.Publication.RuleRevision
			current := now.Add(time.Second)
			enhancementResumeAdmit(t, fresh, q.ProfileID, reader, current)
			result, err := fresh.prepareRuntimeEnhancementExecutionCollection(t.Context(), enhancementCollectionRequest(t, fresh, q.ProfileID), func() time.Time { return current })
			if reason == "same_contents" {
				if err != nil || result == nil || len(result.Leases()) != 1 || !result.Current() || result.Leases()[0].Binding().RecordID != confirmed.EnhancementGrant.RecordID {
					t.Fatal("unchanged actual provider contents required a new user review", err)
				}
			} else if err == nil && result != nil && len(result.Leases()) != 0 {
				t.Fatal("changed, unknown or legacy-unproven provider contents silently restored permission")
			}
			if !reflect.DeepEqual(want, reopened.state.EnhancementGrants) || len(reopened.enhancementGrantPreviews) != 0 {
				t.Fatal("provider revalidation changed original user consent or manufactured a review")
			}
		})
	}
}

func TestEnhancementRuleProviderReviewUnknownCompleteIdentityCannotMintProof(t *testing.T) {
	svc, q, _, now, _ := enhancementRuleProviderResumeFixture(t)
	svc.stateStore().runtimeCatalogAccepted.NativeRules[0].RuleProviderSemanticSHA256 = ""
	review, err := svc.previewEnhancementRuleGrant(t.Context(), q, func() time.Time { return now })
	if err != nil || review.Scope.Rule.RuleProviderSemanticSHA256 != "" || len(svc.stateStore().state.EnhancementGrants.Slots) != 0 {
		t.Fatal("explicit current review lost compatibility or invented a stable provider proof",err)
	}
}
