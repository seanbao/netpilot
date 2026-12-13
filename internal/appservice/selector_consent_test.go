package appservice

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Re-admit a real trusted-reader fixture under the same VPN owner. A different
// capture is required even if the new default resolves to the same member.
func admitSelectorSuccessor(t *testing.T, svc *Service, profile string, reader *enhancementExecutionTestReader, next RuntimeCatalogPublication, now time.Time) {
	t.Helper()
	reader.capture.Publication, reader.graph.Publication = next, next
	reader.capture.CaptureID = strings.Repeat("7", 32)
	reader.graph.CatalogCaptureID = reader.capture.CaptureID
	reader.graph.CaptureID = strings.Repeat("8", 32)
	reader.graph.Objects[0].RawSelected = ""
	config := runtimeConfigForMutationTest(t, svc, profile)
	if _, err := svc.AdmitRuntimeRouteCatalog(t.Context(), RuntimeCatalogAdmissionRequest{
		ProfileID: profile, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedOwnerEpoch: next.OwnerEpoch, ExpectedArtifactSHA256: next.ArtifactSHA256, NowUnixMS: now.UnixMilli(),
	}, reader); err != nil {
		t.Fatal(err)
	}
}

func selectorSuccessor(p RuntimeCatalogPublication, digit string) RuntimeCatalogPublication {
	p.NativeEpoch += 2
	p.ProxyRevision = "sha256:" + strings.Repeat(digit, 64)
	return p
}

func TestSelectorRechecksBothRuleAndGroupWithoutRenewingConsent(t *testing.T) {
	for _, rapid := range []bool{false, true} {
		t.Run(map[bool]string{false: "single", true: "rapid"}[rapid], func(t *testing.T) {
			svc, q, reader, now := enhancementCollectionTwoScopes(t)
			store := svc.stateStore()
			before := cloneEnhancementGrants(store.state.EnhancementGrants)
			now = now.Add(time.Second)
			clock := func() time.Time { return now }
			old := enhancementCollectionPrepare(t, svc, q.ProfileID, clock)
			previous := reader.capture.Publication
			next := selectorSuccessor(previous, "e")
			apply := func() (RuntimeCatalogPublication, RuntimeCatalogPublication, error) { return previous, next, nil }
			if err := svc.ApplyRuntimeSelectorChange(apply); err != nil {
				t.Fatal(err)
			}
			if rapid {
				previous, next = next, selectorSuccessor(next, "f")
				if err := svc.ApplyRuntimeSelectorChange(apply); err != nil {
					t.Fatal(err)
				}
			}
			if old.Current() || len(store.enhancementGrantCommitted) != 0 || len(store.enhancementGrantResume) != 2 || store.runtimeCatalogAccepted != nil {
				t.Fatal("selector retained stale authority or lost eligible grants", len(store.enhancementGrantResume))
			}
			admitSelectorSuccessor(t, svc, q.ProfileID, reader, next, now)
			fresh := enhancementCollectionPrepare(t, svc, q.ProfileID, clock)
			if old.Current() || len(fresh.Leases()) != 2 || len(store.enhancementGrantResume) != 0 ||
				!reflect.DeepEqual(before, store.state.EnhancementGrants) {
				t.Fatal("lost a scope, renewed a grant or revived the old snapshot")
			}
			for i, lease := range fresh.Leases() {
				original, current := old.Leases()[i].Binding(), lease.Binding()
				if old.Leases()[i].Current() || !lease.Current() || current.Publication != next ||
					current.RecordID != original.RecordID || current.RecordSHA256 != original.RecordSHA256 ||
					!reflect.DeepEqual(current.Permissions, original.Permissions) || current.CaptureID == original.CaptureID {
					t.Fatal("did not bind the same exact authority to a fresh execution handle")
				}
			}
		})
	}
}

func TestSelectorRecheckCannotRestoreInterveningRevoke(t *testing.T) {
	svc, q, reader, now := enhancementExecutionFixture(t, nil)
	command, outcome := enhancementRuntimeTestConfirm(t, svc, q, now, 866110)
	store := svc.stateStore()
	clock := func() time.Time { return now.Add(time.Second) }
	lease := enhancementExecutionIssue(t, svc, q, outcome.EnhancementGrant.RecordID, clock)
	record := cloneEnhancementGrantRecord(*store.state.EnhancementGrants.Slots[0].Record)
	revoke := mutationRequestForTest(t, now, 866111, CoreMutationRevokeEnhancementGrant,
		revokeEnhancementGrantMutationPayload{ProfileID: q.ProfileID, RecordID: record.ID, ExpectedRecordRevision: record.Revision,
			ExpectedRecordSHA256: record.IdentitySHA256, ExpectedCollectionRevision: lease.Binding().CollectionRevision,
			ExpectedSlotRevision: lease.Binding().SlotRevision})
	previous := reader.capture.Publication
	next := selectorSuccessor(previous, "e")
	if err := svc.ApplyRuntimeSelectorChange(func() (RuntimeCatalogPublication, RuntimeCatalogPublication, error) {
		return previous, next, nil
	}); err != nil || lease.Current() || len(store.enhancementGrantResume) != 1 {
		t.Fatal("expected pending recheck after switching", err)
	}
	if ended, err := svc.executeCoreMutationAt(t.Context(), revoke, clock()); err != nil || ended.State != MutationStateCommitted {
		t.Fatal("revoke while awaiting refreshed catalog failed", err, ended)
	}
	admitSelectorSuccessor(t, svc, q.ProfileID, reader, next, clock())
	if replay, err := svc.executeCoreMutationAt(t.Context(), command, clock()); err != nil || !replay.Replayed {
		t.Fatal("expected journal replay", err)
	}
	q.CatalogIdentitySHA256 = store.runtimeCatalogAccepted.Catalog.IdentitySHA256
	req := enhancementRuntimeTestRequest(t, svc, q, record.ID)
	if fresh, err := svc.issueRuntimeEnhancementExecution(t.Context(), req, clock); err == nil || fresh != nil ||
		len(store.enhancementGrantCommitted) != 0 || lease.Current() {
		t.Fatal("recheck or journal replay restored revoked authority")
	}
}

func TestSelectorRecheckRejectsUnrelatedChanges(t *testing.T) {
	for _, mode := range []string{"failed", "overlapping_write", "rule_change", "unexpected_source", "external_aba", "changed_members", "missing_anchor"} {
		t.Run(mode, func(t *testing.T) {
			svc, q, reader, now := enhancementExecutionFixture(t, nil)
			_, outcome := enhancementRuntimeTestConfirm(t, svc, q, now, 866101)
			id := outcome.EnhancementGrant.RecordID
			store := svc.stateStore()
			before := cloneEnhancementGrants(store.state.EnhancementGrants)
			now = now.Add(time.Second)
			previous := reader.capture.Publication
			next := selectorSuccessor(previous, "e")
			var failure error
			switch mode {
			case "failed":
				failure = errors.New("member unavailable")
			case "overlapping_write":
				next = RuntimeCatalogPublication{}
			case "rule_change":
				next.RuleRevision = "sha256:" + strings.Repeat("a", 64)
			case "missing_anchor":
				delete(store.enhancementGrantCommitted, id)
			}
			err := svc.ApplyRuntimeSelectorChange(func() (RuntimeCatalogPublication, RuntimeCatalogPublication, error) {
				return previous, next, failure
			})
			if !errors.Is(err, failure) {
				t.Fatal(err)
			}
			if failure != nil {
				if store.runtimeCatalogAccepted == nil || len(store.enhancementGrantCommitted) != 1 || len(store.enhancementGrantResume) != 0 {
					t.Fatal("failed choice displaced live authority")
				}
				return
			}
			switch mode {
			case "overlapping_write", "rule_change", "missing_anchor":
				if len(store.enhancementGrantResume) != 0 || len(store.enhancementGrantCommitted) != 0 {
					t.Fatal("accepted an unverified change or reconstructed a lost anchor")
				}
				return
			case "unexpected_source":
				next = selectorSuccessor(next, "f")
			case "external_aba":
				next = selectorSuccessor(selectorSuccessor(next, "f"), "e")
			case "changed_members":
				reader.graph.Objects[0].MemberSetSHA256 = "sha256:" + strings.Repeat("b", 64)
			}
			admitSelectorSuccessor(t, svc, q.ProfileID, reader, next, now)
			q.CatalogIdentitySHA256 = store.runtimeCatalogAccepted.Catalog.IdentitySHA256
			req := enhancementRuntimeTestRequest(t, svc, q, id)
			if _, err := svc.prepareRuntimeEnhancementBinding(t.Context(), req, func() time.Time { return now }); err == nil ||
				len(store.enhancementGrantCommitted) != 0 || len(store.enhancementGrantResume) != 0 ||
				!reflect.DeepEqual(before, store.state.EnhancementGrants) {
				t.Fatal("selector change was used to authorize a different source or rewrite consent")
			}
		})
	}
}
