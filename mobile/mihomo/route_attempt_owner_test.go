package mihomo

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestRouteSnapshotSamePayloadTransfersCaptureOwnerAtomically(t *testing.T) {
	clearInstalledRoutePlanSnapshot()
	t.Cleanup(clearInstalledRoutePlanSnapshot)
	payload := mobileRoutePlanSnapshotPayload(t, mobileSelectorSnapshot(t, 1, routing.RouteEnforcementEnforce))
	oldOwner, newOwner := "rm1:"+strings.Repeat("a", 32)+":1", "rm1:"+strings.Repeat("b", 32)+":2"
	if !validRouteObservationOwnerEpoch(oldOwner) {
		t.Fatal("valid owner rejected")
	}
	first, err := installRoutePlanSnapshotForOwnerAt(payload, oldOwner, time.Now().UnixMilli())
	if err != nil || first.OwnerEpoch != oldOwner {
		t.Fatalf("first: %+v %v", first, err)
	}
	// Snapshot capture ownership is immutable metadata, not a global grant.
	// Retain the exact old installed pointer to prove same-byte atomic owner
	// transfer without reintroducing the retired implicit execution contract.
	prior := installedRoutePlanSnapshot.Load()
	second, err := installRoutePlanSnapshotForOwnerAt(payload, newOwner, time.Now().UnixMilli())
	if err != nil || second.Disposition != RoutePlanSnapshotIdempotent || second.OwnerEpoch != newOwner {
		t.Fatalf("same bytes did not transfer owner: %+v %v", second, err)
	}
	next := installedRoutePlanSnapshot.Load()
	if prior.ownerEpoch != oldOwner || next.ownerEpoch != newOwner || prior.snapshot.ContentSHA256 != next.snapshot.ContentSHA256 || prior == next {
		t.Fatalf("captured owner changed or plan rewritten: before=%+v after=%+v", prior, next)
	}
	raw, err := RoutePlanSnapshotStatusJSON()
	if err != nil {
		t.Fatal(err)
	}
	var status RoutePlanSnapshotStatus
	_ = json.Unmarshal([]byte(raw), &status)
	if status.OwnerEpoch != newOwner {
		t.Fatalf("status omitted installed owner: %s", raw)
	}
	for _, bad := range []string{"", "rm1:" + strings.Repeat("0", 32) + ":1", "rm1:" + strings.Repeat("a", 32) + ":9223372036854775808", "rm1:" + strings.Repeat("a", 32) + ":01"} {
		if _, err := InstallRoutePlanSnapshotForOwnerJSON(payload, bad); err == nil {
			t.Fatalf("invalid owner accepted: %s", bad)
		}
	}
	// Execution ownership is tested independently with normal Review/Confirm,
	// actual native matching, refused original and a complete allowed socket.
	// Detached snapshot labels cannot supply any of this custody.
	drainScopedTCPQueueForTest()
	f, socks, planning := scopedSocketFixture(t)
	lease := scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 46910)
	if err := InstallScopedEnhancementExecution(context.Background(), lease, planning); err != nil {
		t.Fatal(err)
	}
	body, _, err := scopedTCPExchange(t, "scope.example")
	if err != nil || sha256.Sum256(body) != sha256.Sum256(socks.body) {
		t.Fatal("actual owner-bound complete socket", err)
	}
	rows := DrainScopedEnhancementTCPOutcomes(64)
	if len(rows) != 3 {
		t.Fatal("actual owner custody absent", len(rows))
	}
	for _, row := range rows {
		if !row.Current() || row.Lease() != lease || row.Lease().Binding().Publication.OwnerEpoch != f.catalog.Catalog.Source.OwnerEpoch || row.Facts().Query.Target.Identity.Value != "scope.example" {
			t.Fatal("actual captured owner lost during socket/queue handoff")
		}
	}
	if _, err := BindRouteAuthorityOwnerJSON(newOwner, f.catalog.Catalog.Source.ArtifactSHA256); err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.Current() {
			t.Fatal("old actual receipt survived an independent native owner transfer")
		}
	}
}

func TestRouteAttemptOwnerSurvivesBoundedMobileBuffer(t *testing.T) {
	b := testRouteAttemptBuffer(t, 2)
	o := testRouteAttemptEvent("owner")
	o.OwnerEpoch = "rm1:" + strings.Repeat("a", 32) + ":1"
	b.offer(o)
	bad := o
	bad.OwnerEpoch = strings.Repeat("x", 65)
	b.offer(bad)
	batch, err := b.read(2)
	if err != nil || len(batch.Entries) != 1 || batch.Entries[0].Observation.OwnerEpoch != o.OwnerEpoch || batch.Status.Dropped.Invalid != 1 {
		t.Fatalf("owner lost/unbounded: %+v %v", batch, err)
	}
}
