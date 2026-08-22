package appservice

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestEnhancementConsentNormalSessionStopStartResumesOriginalPermission(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, q, reader, now := enhancementExecutionFixture(t, store)
	enhancementRuntimeTestConfirm(t, svc, q, now, 864300)
	old := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return now.Add(2 * time.Millisecond) })
	want := cloneEnhancementGrants(store.state.EnhancementGrants)
	request := enhancementCollectionRequest(t, svc, q.ProfileID)
	reader.valid = false // Real Stop retires this private native/TUN source.
	if c, err := svc.prepareRuntimeEnhancementExecutionCollection(t.Context(), request, func() time.Time { return now.Add(3 * time.Millisecond) }); err == nil || c != nil || old.Current() {
		t.Fatal("stopped original source still supplied runtime authority")
	}
	current := now.Add(time.Second)
	enhancementResumeAdmit(t, svc, q.ProfileID, reader, current) // Actual trusted new Host owner/native admission.
	resumed := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return current })
	if len(resumed.Leases()) != 1 || resumed.Leases()[0].Binding().RecordID != want.Slots[0].Record.ID || old.Leases()[0].Current() {
		t.Fatal("normal same-process Stop/Start lost the original valid user permission or revived its old runtime lease")
	}
	if !reflect.DeepEqual(want, store.state.EnhancementGrants) || len(store.enhancementGrantPreviews) != 0 {
		t.Fatal("normal session recovery wrote new consent or changed its original expiry")
	}
}

func TestEnhancementConsentNormalSessionRejectsSeenOwnerAndObservedMaterialABA(t *testing.T) {
	for _, reason := range []string{"same_owner", "old_owner_return", "semantic_return", "clock_poison", "durability_uncertain"} {
		t.Run(reason, func(t *testing.T) {
			store, err := newFileStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			svc, q, reader, now := enhancementExecutionFixture(t, store)
			enhancementRuntimeTestConfirm(t, svc, q, now, 864310)
			old := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return now.Add(2 * time.Millisecond) })
			originalOwner := reader.capture.Publication.OwnerEpoch
			request := enhancementCollectionRequest(t, svc, q.ProfileID)
			reader.valid = false
			_, _ = svc.prepareRuntimeEnhancementExecutionCollection(t.Context(), request, func() time.Time { return now.Add(3 * time.Millisecond) })
			current := now.Add(time.Second)
			if reason == "same_owner" {
				enhancementResumeAdmitOwner(t, svc, q.ProfileID, reader, current, originalOwner)
			} else if reason == "old_owner_return" {
				native := enhancementResumeAdmit(t, svc, q.ProfileID, reader, current)
				if c := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return current }); len(c.Leases()) != 1 {
					t.Fatal("forward owner did not resume")
				}
				native.valid = false
				_, _ = svc.prepareRuntimeEnhancementExecutionCollection(t.Context(), enhancementCollectionRequest(t, svc, q.ProfileID), func() time.Time { return current.Add(time.Millisecond) })
				current = current.Add(time.Second)
				enhancementResumeAdmitOwner(t, svc, q.ProfileID, reader, current, originalOwner)
			} else {
				if reason == "clock_poison" {
					poisonRuntimeEnhancementAuthorityClock(store)
					reconcileRuntimeEnhancementAuthorityPoisonLocked(store)
				}
				if reason == "durability_uncertain" {
					store.durabilityUncertain = true
					publishRuntimeEnhancementAuthorityLocked(store)
					store.durabilityUncertain = false
				}
				native := enhancementResumeAdmit(t, svc, q.ProfileID, reader, current)
				if reason == "semantic_return" {
					native.graph.Objects[0].SemanticSHA256 = "sha256:" + strings.Repeat("f", 64)
					if c, err := svc.prepareRuntimeEnhancementExecutionCollection(t.Context(), enhancementCollectionRequest(t, svc, q.ProfileID), func() time.Time { return current }); err == nil && c != nil && len(c.Leases()) != 0 {
						t.Fatal("changed actual material resumed original permission")
					}
					current = current.Add(time.Second)
					enhancementResumeAdmitOwner(t, svc, q.ProfileID, reader, current, "rm1:"+strings.Repeat("a", 32)+":1")
				}
			}
			c, err := svc.prepareRuntimeEnhancementExecutionCollection(t.Context(), enhancementCollectionRequest(t, svc, q.ProfileID), func() time.Time { return current })
			if err == nil && c != nil && len(c.Leases()) != 0 || old.Current() || old.Leases()[0].Current() {
				t.Fatal("seen owner, observed material ABA or poisoned consent regained execution", reason, err)
			}
		})
	}
}

func TestEnhancementConsentNormalSessionConfigurationABAWithHonestIntermediateRequestStaysRevoked(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, q, reader, now := enhancementExecutionFixture(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	enhancementRuntimeTestConfirm(t, svc, q, now, 864320)
	old := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return now.Add(2 * time.Millisecond) })
	original := store.state.RuntimePolicy[q.ProfileID]
	changed := original
	changed.Strategy = "latency"
	store.mu.Lock()
	err = store.mutateAndSaveLocked(func() { store.state.RuntimePolicy[q.ProfileID] = changed })
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	// This request honestly carries B rather than a stale A CAS. The real state
	// mutation already atomically retired A's saved permission before this call.
	_, _ = svc.prepareRuntimeEnhancementExecutionCollection(t.Context(), enhancementCollectionRequest(t, svc, q.ProfileID), func() time.Time { return now.Add(3 * time.Millisecond) })
	store.mu.Lock()
	err = store.mutateAndSaveLocked(func() { store.state.RuntimePolicy[q.ProfileID] = original })
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	enhancementResumeAdmit(t, svc, q.ProfileID, reader, now.Add(time.Second))
	c := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return now.Add(time.Second) })
	if len(c.Leases()) != 0 || old.Current() || store.state.EnhancementGrants.Slots[0].State != model.EnhancementGrantNeedsReview {
		t.Fatal("real configuration A-B-A revived consent after honest B request/new owner")
	}
}
