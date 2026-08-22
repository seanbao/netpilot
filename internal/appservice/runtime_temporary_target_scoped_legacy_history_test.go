package appservice

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// This real Core SQLite/library regression deliberately represents OLD grant
// semantics. It is not a production creation entry, a current scoped grant or
// a native/device witness. Control rejects that creation arm independently.
func TestScopedTemporaryLegacyActiveHistoryRestartNeverPublishesExecutableEntry(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	f, reader, request := temporaryComparisonFixtureWithStore(t, "failed", store)
	preview, err := f.svc.previewRuntimeTemporaryTargetRoute(context.Background(), request, reader, func() time.Time { return time.UnixMilli(f.now) })
	if err != nil {
		t.Fatal(err)
	}
	_, outcome := f.applyTemporary(t, preview, 899030)
	if outcome.State != MutationStateCommitted || outcome.TemporaryTargetRoute == nil {
		t.Fatal(outcome)
	}
	old := cloneRuntimeTemporaryTargetRoutes(store.state.RuntimeTemporaryTargetRoutes)
	if len(old.Records) != 1 || old.Records[0].Scoped != nil || old.Records[0].State != RuntimeTemporaryTargetActive {
		t.Fatal("fixture must contain real old active persisted metadata", old)
	}
	ctx := store.runtimeCatalogIssued[len(store.runtimeCatalogIssued)-1].Context
	ctx.NowUnixMS = f.now
	constraint, err := runtimeCatalogConstraint(ctx, old.Records[0].Record.Authority.Rule.RuleSpace, old.Records[0].Record.Authority.Rule.RuleIndex,
		old.Records[0].Record.Authority.Rule.RuleFingerprint, old.Records[0].Record.Authority.Rule.OriginalPath)
	if err != nil {
		t.Fatal(err)
	}
	legacyCurrent := routing.TemporaryTargetRouteContext{Graph: ctx.Graph, Policy: ctx.Policy, Catalog: ctx.Catalog, Network: ctx.Network, Constraint: constraint, NowUnixMS: f.now}
	if err := routing.ValidateTemporaryTargetRouteRecord(legacyCurrent, old.Records[0].Record); err != nil {
		t.Fatal("old source must be current; owner mismatch must not make this safety test pass", err)
	}
	before, err := buildRuntimeTemporaryTargetProjectionLocked(store, ctx, f.now+10_000)
	if err != nil || len(before.Entries) != 0 || before.Epoch != old.Epoch || !reflect.DeepEqual(old, store.state.RuntimeTemporaryTargetRoutes) {
		t.Fatal("legacy metadata became executable or was deleted", before, err)
	}
	if err := f.svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	next := newServiceWithStore(reopened)
	defer next.Close()
	if !reflect.DeepEqual(old, reopened.state.RuntimeTemporaryTargetRoutes) {
		t.Fatal("restart changed old immutable history")
	}
	if err := routing.ValidateTemporaryTargetRouteRecord(legacyCurrent, reopened.state.RuntimeTemporaryTargetRoutes.Records[0].Record); err != nil {
		t.Fatal("old source unexpectedly became stale", err)
	}
	after, err := buildRuntimeTemporaryTargetProjectionLocked(reopened, ctx, f.now+10_000)
	if err != nil || len(after.Entries) != 0 || after.Epoch != old.Epoch {
		t.Fatal("restart restored old metadata permission", after, err)
	}
	r := old.Records[0]
	revoke := mutationRequestForTest(t, time.UnixMilli(f.now), 899031, CoreMutationRevokeRuntimeTemporaryTargetRoute, revokeRuntimeTemporaryTargetMutationPayload{ProfileID: f.request.ProfileID,
		RecordID: r.Record.RecordID, ExpectedRecordRevision: r.Revision, ExpectedRecordSHA256: r.Record.IdentitySHA256,
		ExpectedSlotRevision: runtimeTemporaryTargetSlotRevision(old, reopened.version.Lineage, f.request.ProfileID, r.SourceObservation.Target)})
	ended, err := next.executeCoreMutationAt(context.Background(), revoke, time.UnixMilli(f.now+1))
	if err != nil || ended.State != MutationStateCommitted || ended.TemporaryTargetRoute.State != RuntimeTemporaryTargetRevoked {
		t.Fatal("inert legacy history lost exact offline revoke", ended, err)
	}
}
