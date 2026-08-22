package controlv1

import (
	"context"
	"testing"
	"time"

	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

func TestScopedCacheBinaryRetiredPagingFieldsCannotAccompanyCurrentSelector(t *testing.T) {
	f := newEnhancementControlFixture(t, true)
	before, err := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	for field := protowire.Number(1); field <= 6; field++ {
		q := &pb.ReadRuntimeEnhancementTargetCacheRequest{Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{
			First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: f.profile, PageSize: 1},
		}}
		q.ProtoReflect().SetUnknown(protowire.AppendVarint(protowire.AppendTag(nil, field, protowire.VarintType), 1))
		response := readScopedCacheForTest(t, f, q)
		if response.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT || response.GetExecute() != nil {
			t.Fatal("retired paging field bypassed strict binary admission", field, response)
		}
	}
	after, err := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil || before.StateVersion != after.StateVersion || len(f.read(t).Slots) != 0 {
		t.Fatal("retired request changed storage or created consent", err)
	}
}

// This is the production binary executor, original public confirmation and
// real SQLite journal. The witness is a trusted in-process native test port,
// not proof of Native sockets, Android, business completion or read authority.
func TestScopedCacheBinaryFrozenContinuationSurvivesClearAndEvidenceExpiry(t *testing.T) {
	f := newEnhancementControlFixture(t, true)
	seed := seedScopedRuntimeLearningForExecutorTest(t, f, "frozen-a.example", 0, 893301)
	for _, host := range []string{"frozen-b.example", "frozen-c.example"} {
		other := seed
		other.query = seed.query
		other.query.Target.Identity.Value = host
		ingestScopedRuntimeOutcomeForExecutorTest(t, other, "trusted-control:"+host)
	}
	captured := time.Now()
	f.e.Now = func() time.Time { return captured }
	configBefore, err := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	first := scopedRuntimeCacheReadForExecutorTest(t, f, "frozen-first", &pb.ReadRuntimeEnhancementTargetCacheRequest{
		Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: f.profile, PageSize: 1}},
	})
	if first.TotalEntries != 3 || len(first.Entries) != 1 || first.Offset != 0 || first.NextOffset != 1 || first.Complete || first.NextPageToken == "" || first.SnapshotUnixMs != captured.UnixMilli() {
		t.Fatal("first page did not freeze original three-target scope", first)
	}
	secondRequest := &pb.ReadRuntimeEnhancementTargetCacheRequest{Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_PageToken{PageToken: first.NextPageToken}}
	second := scopedRuntimeCacheReadForExecutorTest(t, f, "frozen-second", secondRequest)
	thirdRequest := &pb.ReadRuntimeEnhancementTargetCacheRequest{Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_PageToken{PageToken: second.NextPageToken}}
	third := scopedRuntimeCacheReadForExecutorTest(t, f, "frozen-third", thirdRequest)
	if second.Offset != 1 || second.NextOffset != 2 || second.Complete || third.Offset != 2 || third.NextOffset != 3 || !third.Complete || third.NextPageToken != "" {
		t.Fatal("frozen slices are not exact and complete", second, third)
	}
	ids := map[string]bool{}
	for _, page := range []*pb.ReadRuntimeEnhancementTargetCacheResponse{first, second, third} {
		if page.SnapshotId != first.SnapshotId || page.SnapshotUnixMs != first.SnapshotUnixMs || page.ReadRevision != first.ReadRevision || page.CacheRevision != first.CacheRevision || !proto.Equal(page.SourceStateVersion, first.SourceStateVersion) || len(page.Entries) != 1 || ids[page.Entries[0].Id] {
			t.Fatal("continuation changed snapshot/source/revision or duplicated a row", page)
		}
		ids[page.Entries[0].Id] = true
	}
	clear := &pb.ClearRuntimeEnhancementTargetCacheRequest{ProfileId: f.profile, ExpectedCacheRevision: first.CacheRevision,
		Scope: &pb.ClearRuntimeEnhancementTargetCacheRequest_All{All: &pb.ClearAllEnhancementTargetCache{}}}
	cleared := executeEnvelopeForTest(t, f.e, runtimeMutationEnvelopeForTest(t, time.Now(), "frozen-clear", pb.Operation_OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE, clear, 893302))
	if cleared.GetError() != nil || cleared.GetExecute().GetClearRuntimeEnhancementTargetCache().GetResult().GetAffectedTargets() != 3 {
		t.Fatal("real clear did not remove all current targets", cleared)
	}
	// The current source/health deadline has passed, while the original read
	// cursor remains within its own two-minute TTL. No current source is read.
	captured = captured.Add(31 * time.Second)
	catalogReads, graphReads := f.reader.catalogReads, f.reader.graphReads
	repeated := scopedRuntimeCacheReadForExecutorTest(t, f, "frozen-second-after-clear-expiry", secondRequest)
	last := scopedRuntimeCacheReadForExecutorTest(t, f, "frozen-third-after-clear-expiry", thirdRequest)
	if !proto.Equal(second, repeated) || !proto.Equal(third, last) || f.reader.catalogReads != catalogReads || f.reader.graphReads != graphReads {
		t.Fatal("old read snapshot was refreshed, renewed or altered by clear/expiry", repeated, last)
	}
	fresh := scopedRuntimeCacheReadForExecutorTest(t, f, "frozen-new-empty-first", &pb.ReadRuntimeEnhancementTargetCacheRequest{
		Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: f.profile, PageSize: 1}},
	})
	if len(fresh.Entries) != 0 || !fresh.Complete || fresh.TotalEntries != 0 || fresh.CacheRevision == first.CacheRevision || fresh.SnapshotId == first.SnapshotId || fresh.ReadRevision == first.ReadRevision {
		t.Fatal("fresh read reused removed current data or old snapshot", fresh)
	}
	configAfter, err := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil || configAfter.ConfigurationRevision != configBefore.ConfigurationRevision {
		t.Fatal("read/clear rewrote original configuration", err)
	}
	version := configAfter.StateVersion
	captured = captured.Add(2 * time.Minute)
	expired := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(captured, "frozen-expired-cursor", &pb.ExecuteRequest{
		Operation: &pb.ExecuteRequest_ReadRuntimeEnhancementTargetCache{ReadRuntimeEnhancementTargetCache: secondRequest},
	}))
	if expired.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_FAILED_PRECONDITION || expired.GetExecute() != nil {
		t.Fatal("expired cursor silently reopened a new snapshot", expired)
	}
	configFinal, err := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil || configFinal.StateVersion != version {
		t.Fatal("expired continuation changed current storage", err)
	}
}
