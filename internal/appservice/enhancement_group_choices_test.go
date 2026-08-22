package appservice

import (
	"context"
	"reflect"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
)

func TestEnhancementGroupChoicesExactTrustedSourceNoConsent(t *testing.T) {
	svc, q, reader, _ := enhancementReviewTestFixture(t, nil)
	store := svc.stateStore()
	before, version := cloneStateFile(store.state), store.versionLocked()
	req := EnhancementGroupChoicesRequest{ProfileID: q.ProfileID, ExpectedStateVersion: q.ExpectedStateVersion,
		ExpectedConfigurationRevision: q.ExpectedConfigurationRevision, CatalogIdentitySHA256: q.CatalogIdentitySHA256, Limit: 1}
	got, err := svc.ReadEnhancementGroupChoices(context.Background(), req)
	if err != nil || got.TotalGroups != 1 || got.NextOffset != 1 || len(got.Choices) != 1 || got.Choices[0].Name != "AUTO" ||
		got.Choices[0].Kind != "Selector" || got.Choices[0].RawSelected != "DIRECT" || reader.graphReads != 1 || reader.graphValidations == 0 {
		t.Fatalf("choices: %+v %v", got, err)
	}
	got.Choices[0].Name = "caller mutation"
	req.Offset = 1
	last, err := svc.ReadEnhancementGroupChoices(context.Background(), req)
	if err != nil || len(last.Choices) != 0 || last.NextOffset != 1 || last.TotalGroups != 1 {
		t.Fatal(last, err)
	}
	if len(store.enhancementGrantPreviews) != 0 || len(store.enhancementGrantCommitted) != 0 || store.versionLocked() != version || !reflect.DeepEqual(before, store.state) {
		t.Fatal("metadata read created consent, mutated desired state or changed its version")
	}
}

func TestEnhancementGroupChoicesBoundedAndChangedCaptureRejects(t *testing.T) {
	for name, alter := range map[string]func(*EnhancementGroupChoicesRequest, *enhancementReviewTestReader){
		"missing limit":  func(q *EnhancementGroupChoicesRequest, _ *enhancementReviewTestReader) { q.Limit = 0 },
		"oversized page": func(q *EnhancementGroupChoicesRequest, _ *enhancementReviewTestReader) { q.Limit = 129 },
		"offset":         func(q *EnhancementGroupChoicesRequest, _ *enhancementReviewTestReader) { q.Offset = 2 },
		"stale version": func(q *EnhancementGroupChoicesRequest, _ *enhancementReviewTestReader) {
			q.ExpectedStateVersion.Generation++
		},
		"wrong parent": func(_ *EnhancementGroupChoicesRequest, r *enhancementReviewTestReader) {
			r.graph.CatalogCaptureID = "wrong"
		},
		"expired": func(_ *EnhancementGroupChoicesRequest, r *enhancementReviewTestReader) {
			r.graph.ValidUntilUnixMS = r.graph.IssuedAtUnixMS + 1
		},
		"incomplete":   func(_ *EnhancementGroupChoicesRequest, r *enhancementReviewTestReader) { r.graph.Complete = false },
		"object count": func(_ *EnhancementGroupChoicesRequest, r *enhancementReviewTestReader) { r.graph.ObjectCount++ },
		"duplicate root": func(_ *EnhancementGroupChoicesRequest, r *enhancementReviewTestReader) {
			r.graph.Roots = append(r.graph.Roots, r.graph.Roots[0])
		},
		"post read source": func(_ *EnhancementGroupChoicesRequest, r *enhancementReviewTestReader) { r.graphChangeAt = 1 },
	} {
		t.Run(name, func(t *testing.T) {
			svc, q, r, _ := enhancementReviewTestFixture(t, nil)
			req := EnhancementGroupChoicesRequest{ProfileID: q.ProfileID, ExpectedStateVersion: q.ExpectedStateVersion,
				ExpectedConfigurationRevision: q.ExpectedConfigurationRevision, CatalogIdentitySHA256: q.CatalogIdentitySHA256, Limit: 1}
			alter(&req, r)
			got, err := svc.ReadEnhancementGroupChoices(context.Background(), req)
			if err == nil || len(got.Choices) != 0 || len(svc.stateStore().enhancementGrantPreviews) != 0 || len(svc.stateStore().enhancementGrantCommitted) != 0 {
				t.Fatal("bad metadata source created choice or consent", got, err)
			}
		})
	}
}

func TestEnhancementGroupChoicesCannotRestoreImportedPendingConsent(t *testing.T) {
	svc, q, _, _ := enhancementReviewTestFixture(t, nil)
	store := svc.stateStore()
	store.state.EnhancementGrants.Slots = []model.EnhancementGrantSlot{{ProfileID: q.ProfileID, ScopeSHA256: "pending", State: model.EnhancementGrantImportedPendingReview}}
	req := EnhancementGroupChoicesRequest{ProfileID: q.ProfileID, ExpectedStateVersion: q.ExpectedStateVersion,
		ExpectedConfigurationRevision: q.ExpectedConfigurationRevision, CatalogIdentitySHA256: q.CatalogIdentitySHA256, Limit: 1}
	if _, err := svc.ReadEnhancementGroupChoices(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if len(store.enhancementGrantPreviews) != 0 || len(store.enhancementGrantCommitted) != 0 || store.state.EnhancementGrants.Slots[0].State != model.EnhancementGrantImportedPendingReview {
		t.Fatal("choice enumeration promoted pending data")
	}
}
