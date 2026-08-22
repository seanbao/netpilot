package mihomo

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

func isolateTemporaryTargetNativeFence(t *testing.T) {
	t.Helper()
	routePlanSnapshotInstallMu.Lock()
	previous := retainedTemporaryTargetFence
	previousPersistent := retainedPersistentTargetFence
	retainedTemporaryTargetFence = nil
	retainedPersistentTargetFence = nil
	routePlanSnapshotInstallMu.Unlock()
	t.Cleanup(func() {
		routePlanSnapshotInstallMu.Lock()
		defer routePlanSnapshotInstallMu.Unlock()
		retainedTemporaryTargetFence = previous
		retainedPersistentTargetFence = previousPersistent
	})
}

// Model-built publications use a context resolved through the real Core/native
// pipeline. These tests exercise native install/expiry guards, not socket calls
// or an end-to-end temporary-route product workflow.
func testTemporaryTargetNativeExecutionFences(t *testing.T, resolved appservice.RuntimeTemporaryTargetRouteContextResult, snapshot routing.RoutePlanSnapshot) {
	t.Helper()
	steady := time.Now()
	now := steady.UnixMilli()
	ctx := resolved.Context
	ctx.NowUnixMS = now
	input := routing.TemporaryTargetRouteBuildInput{Context: ctx, RecordID: "ttr1:" + strings.Repeat("3", 32), Revision: 2,
		Rule: resolved.Rule, MatchScope: resolved.MatchScope, SelectedPath: resolved.AllowedCandidates[0], DurationSeconds: 300}
	record, err := routing.BuildTemporaryTargetRouteRecord(input)
	if err != nil {
		t.Fatal(err)
	}
	collection := func(epoch uint64, at, until int64, records ...routing.TemporaryTargetRouteRecord) routing.TemporaryTargetRouteCollection {
		t.Helper()
		entries := []routing.TemporaryTargetRouteExecution{}
		for _, r := range records {
			e, err := routing.BuildTemporaryTargetRouteExecution(r, at, until)
			if err != nil {
				t.Fatal(err)
			}
			entries = append(entries, e)
		}
		value, err := routing.BuildTemporaryTargetRouteCollection(routing.TemporaryTargetRouteCollectionInput{Epoch: epoch, Source: record.Authority.Source,
			CatalogIdentitySHA256: record.Authority.CatalogIdentitySHA256, Network: record.Authority.Network, Entries: entries})
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	flow := func(at int64) routing.TemporaryTargetRouteMatchInput {
		target := *record.MatchScope.ExactTarget
		return routing.TemporaryTargetRouteMatchInput{Authority: record.Authority, NowUnixMS: at,
			OriginalDestinationIP: "183.2.172.177", Target: routing.TargetInput{Hostname: target.Value, DestinationIP: "183.2.172.177",
				Port: target.Port, Protocol: target.Protocol, Family: target.Family, Source: routing.TargetSourceExplicit, Confidence: routing.TargetConfidenceObserved, NowUnixMS: at}}
	}
	prepare := func(raw routing.TemporaryTargetRouteCollection, prior *nativeTemporaryTargetCollection, capture *dnsCaptureState, at int64, mono time.Time, deadline int64) *nativeTemporaryTargetCollection {
		t.Helper()
		value, err := prepareNativeTemporaryTargetCollection(raw, prior, capture, at, mono, deadline)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	t.Run("temporary-native-refresh-preserves-saved-deadline", func(t *testing.T) {
		capture := &dnsCaptureState{}
		first := prepare(collection(2, now, now+10_000, record), nil, capture, now, steady, now+10_000)
		saved, ok := first.selectRoute(flow(now), steady)
		if !ok {
			t.Fatal("current record did not select")
		}
		next := prepare(collection(2, now+4_000, now+14_000, record), first, capture, now+4_000, steady.Add(4*time.Second), now+14_000)
		if !next.allows(saved, flow(now+4_000), steady.Add(4*time.Second)) {
			t.Fatal("same record refresh revoked live saved execution")
		}
		if next.allows(saved, flow(now+10_000), steady.Add(10*time.Second)) {
			t.Fatal("refresh extended saved deadline")
		}
		if _, ok := next.selectRoute(flow(now+10_000), steady.Add(10*time.Second)); !ok {
			t.Fatal("valid fresh execution could not select")
		}
	})
	t.Run("temporary-native-revoke-and-replay", func(t *testing.T) {
		capture := &dnsCaptureState{}
		first := prepare(collection(2, now, now+10_000, record), nil, capture, now, steady, now+10_000)
		saved, ok := first.selectRoute(flow(now), steady)
		if !ok {
			t.Fatal("missing saved execution")
		}
		empty := prepare(collection(3, now+1, now+10_000), first, capture, now+1, steady.Add(time.Millisecond), now+10_000)
		if empty.allows(saved, flow(now+1), steady.Add(time.Millisecond)) {
			t.Fatal("revoked record remained in current collection")
		}
		for _, epoch := range []uint64{2, 3, 4} {
			if _, err := prepareNativeTemporaryTargetCollection(collection(epoch, now+2, now+10_000, record), empty, capture, now+2, steady.Add(2*time.Millisecond), now+10_000); err == nil {
				t.Fatalf("old immutable record replayed under epoch %d", epoch)
			}
		}
		freshInput := input
		freshInput.RecordID, freshInput.Revision = "ttr1:"+strings.Repeat("4", 32), 4
		fresh, err := routing.BuildTemporaryTargetRouteRecord(freshInput)
		if err != nil {
			t.Fatal(err)
		}
		replacement := prepare(collection(4, now+2, now+10_000, fresh), empty, capture, now+2, steady.Add(2*time.Millisecond), now+10_000)
		if replacement.allows(saved, flow(now+2), steady.Add(2*time.Millisecond)) {
			t.Fatal("replacement revived old execution handle")
		}
	})
	t.Run("temporary-native-wall-and-monotonic-expiry", func(t *testing.T) {
		capture := &dnsCaptureState{}
		first := prepare(collection(2, now, record.ExpiresAtUnixMS, record), nil, capture, now, steady, record.ExpiresAtUnixMS)
		saved, ok := first.selectRoute(flow(now), steady)
		if !ok || !first.allows(saved, flow(now+1_000), steady.Add(time.Second)) {
			t.Fatal("live record rejected")
		}
		if first.allows(saved, flow(now), steady.Add(2*time.Second)) {
			t.Fatal("wall rollback admitted saved handle")
		}
		if first.allows(saved, flow(now+1_000), steady.Add(5*time.Minute)) {
			t.Fatal("stopped wall clock extended real elapsed validity")
		}
		if _, err := prepareNativeTemporaryTargetCollection(collection(2, now+1_000, record.ExpiresAtUnixMS, record), first, capture, now+1_000, steady.Add(5*time.Minute), record.ExpiresAtUnixMS); err == nil {
			t.Fatal("refresh revived monotonic record expiry")
		}
		capture.revoked.Store(true)
		if first.allows(saved, flow(now+1_001), steady.Add(2*time.Second)) {
			t.Fatal("retired DNS capture allowed old handle")
		}
	})
	t.Run("temporary-native-real-install-retains-empty-fence", func(t *testing.T) {
		operations.Lock()
		defer operations.Unlock()
		previousSnapshot := installedRoutePlanSnapshot.Load()
		previousFence := retainedTemporaryTargetFence
		defer func() {
			routePlanSnapshotInstallMu.Lock()
			defer routePlanSnapshotInstallMu.Unlock()
			installedRoutePlanSnapshot.Store(previousSnapshot)
			retainedTemporaryTargetFence = previousFence
		}()
		build := func(raw *routing.TemporaryTargetRouteCollection, generation uint64) string {
			t.Helper()
			// No automatic candidate is required to represent a user choice.
			value, err := routing.BuildRouteCatalogOnlySnapshot(routing.RoutePlanSnapshotBuildInput{Graph: ctx.Graph, Policy: ctx.Policy, Network: ctx.Network,
				Generation: generation, LearningScope: snapshot.LearningScope, Entries: []routing.RoutePlanSnapshotEntry{}}, ctx.Catalog,
				routing.RouteCatalogExecution{Source: ctx.Catalog.Source, CatalogIdentitySHA256: ctx.Catalog.IdentitySHA256, EnforcementMode: routing.RouteEnforcementEnforce,
					ValidUntilUnixMS: now + 10_000, Templates: []routing.RouteColdTemplate{}, ExcludedBindings: []routing.RouteCatalogExcludedBinding{}, TargetPlans: []routing.RouteCatalogTargetPlan{}, TemporaryTargetRoutes: raw,
					PersistentTargetRoutes: snapshot.CatalogExecution.PersistentTargetRoutes})
			if err != nil {
				t.Fatal(err)
			}
			if err := routing.ValidateRoutePlanSnapshot(ctx.Graph, ctx.Policy, ctx.Network, value); err != nil {
				t.Fatal(err)
			}
			encoded, err := routing.CanonicalRoutePlanSnapshotBytes(value)
			if err != nil {
				t.Fatal(err)
			}
			return string(encoded)
		}
		// A later baseline publication must still wake the host at the earlier
		// temporary execution deadline, so expiry can publish an empty collection.
		active := collection(2, now, now+5_000, record)
		payload := build(&active, snapshot.Generation+1)
		capture := dnsCapture
		dnsCapture = nil
		_, err := installRoutePlanSnapshotForOwnerAt(payload, record.Authority.Source.OwnerEpoch, now)
		dnsCapture = capture
		if err == nil || installedRoutePlanSnapshot.Load() != previousSnapshot || retainedTemporaryTargetFence != previousFence {
			t.Fatal("missing real DNS source partially published active collection")
		}
		if _, err := installRoutePlanSnapshotForOwnerAt(payload, record.Authority.Source.OwnerEpoch, now); err != nil {
			t.Fatal(err)
		}
		installed := installedRoutePlanSnapshot.Load()
		if installed.temporary == nil || installed.temporary.prepared.RecordCount() != 1 {
			t.Fatal("atomic snapshot omitted native prepared records")
		}
		statusJSON, err := RoutePlanSnapshotStatusJSON()
		if err != nil {
			t.Fatal(err)
		}
		var status RoutePlanSnapshotStatus
		if err := json.Unmarshal([]byte(statusJSON), &status); err != nil {
			t.Fatal(err)
		}
		if got := status.ValidUntilUnixMS; got != now+5_000 {
			t.Fatalf("host refresh deadline %d, want temporary deadline %d", got, now+5_000)
		}
		assertRetired := testInstalledTemporaryTargetSelection(t, record)
		revokedAt := max(now+1, time.Now().UnixMilli())
		empty := collection(3, revokedAt, now+10_000)
		if _, err := installRoutePlanSnapshotForOwnerAt(build(&empty, snapshot.Generation+2), record.Authority.Source.OwnerEpoch, revokedAt); err != nil {
			t.Fatal(err)
		}
		assertRetired()
		clearInstalledRoutePlanSnapshot()
		if installedRoutePlanSnapshot.Load() != nil || retainedTemporaryTargetFence.prepared.Epoch() != 3 {
			t.Fatal("clear erased revocation floor")
		}
		for _, stale := range []string{payload, build(nil, snapshot.Generation+3)} {
			if _, err := installRoutePlanSnapshotForOwnerAt(stale, record.Authority.Source.OwnerEpoch, now+2); err == nil {
				t.Fatal("clear allowed old or omitted collection replay")
			}
			if installedRoutePlanSnapshot.Load() != nil {
				t.Fatal("rejected replay partially installed snapshot")
			}
		}
	})
}
