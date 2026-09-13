package controlv1

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"google.golang.org/protobuf/proto"
)

func readScopedCacheForTest(t *testing.T, f *enhancementControlFixture, request *pb.ReadRuntimeEnhancementTargetCacheRequest) *pb.ResponseEnvelope {
	t.Helper()
	return executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "scoped-cache-read", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_ReadRuntimeEnhancementTargetCache{ReadRuntimeEnhancementTargetCache: request}}))
}

func TestScopedCacheBinaryReadClearReplayQueryPreserveOriginalProfileAndNoConsent(t *testing.T) {
	// This tests the strict binary executor and real Core journal. It does not
	// manufacture a native receipt or claim an actual Android cache restore.
	f := newEnhancementControlFixture(t, true)
	ctx := context.Background()
	before, err := f.svc.RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	read := readScopedCacheForTest(t, f, &pb.ReadRuntimeEnhancementTargetCacheRequest{Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: f.profile, PageSize: 8}}})
	cache := read.GetExecute().GetReadRuntimeEnhancementTargetCache()
	if read.GetError() != nil || cache == nil || !contentSHA256Pattern.MatchString(cache.CacheRevision) || !contentSHA256Pattern.MatchString(cache.ReadRevision) || len(cache.Entries) != 0 || cache.TotalEntries != 0 || cache.NextOffset != 0 {
		t.Fatal("bounded inert empty read failed", read)
	}
	catalogReads, graphReads := f.reader.catalogReads, f.reader.graphReads
	q := &pb.ClearRuntimeEnhancementTargetCacheRequest{ProfileId: f.profile, ExpectedCacheRevision: cache.CacheRevision, Scope: &pb.ClearRuntimeEnhancementTargetCacheRequest_All{All: &pb.ClearAllEnhancementTargetCache{}}}
	envelope := runtimeMutationEnvelopeForTest(t, time.Now(), "scoped-cache-clear", pb.Operation_OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE, q, 863100)
	result := executeEnvelopeForTest(t, f.e, envelope)
	clear := result.GetExecute().GetClearRuntimeEnhancementTargetCache()
	if result.GetError() != nil || clear == nil || clear.Result.ProfileId != f.profile || clear.Result.AffectedTargets != 0 || clear.Result.SnapshotId != "" || clear.Mutation.State != pb.MutationState_MUTATION_STATE_COMMITTED {
		t.Fatal("normal journal clear failed", result)
	}
	replayed := executeEnvelopeForTest(t, f.e, envelope).GetExecute().GetClearRuntimeEnhancementTargetCache()
	if !proto.Equal(clear, replayed) {
		t.Fatal("terminal replay changed snapshot or renewed a command", replayed)
	}
	queried := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "scoped-cache-query", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_QueryMutation{QueryMutation: &pb.QueryMutationRequest{Ref: envelope.MutationRef}}})).GetExecute().GetQueryMutation()
	if queried == nil || queried.Receipt.State != pb.MutationState_MUTATION_STATE_COMMITTED || queried.GetCommittedProfileId() != f.profile || !proto.Equal(queried.EnhancementTargetCache, clear.Result) || queried.EnhancementGrant != nil {
		t.Fatal("query lost the typed cache receipt or gained a grant", queried)
	}
	after, err := f.svc.RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: f.profile})
	grants := f.read(t)
	if err != nil || after.ConfigurationRevision != before.ConfigurationRevision || len(grants.Slots) != 0 || f.reader.catalogReads != catalogReads || f.reader.graphReads != graphReads {
		t.Fatal("clear/replay/query rewrote original configuration, probed source or created consent")
	}
	// The first read's cache revision is no longer current after the clear barrier.
	fresh := readScopedCacheForTest(t, f, &pb.ReadRuntimeEnhancementTargetCacheRequest{Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: f.profile, PageSize: 8}}})
	if fresh.GetError() != nil || fresh.GetExecute().GetReadRuntimeEnhancementTargetCache().CacheRevision == cache.CacheRevision {
		t.Fatal("fresh capture reused the pre-clear mutation CAS", fresh)
	}
}

func TestScopedCacheBinaryRejectsMissingScopeMalformedTargetAndUnfencedPageBeforeJournal(t *testing.T) {
	f := newEnhancementControlFixture(t, false)
	revision := "sha256:" + strings.Repeat("a", 64)
	for i, q := range []*pb.ClearRuntimeEnhancementTargetCacheRequest{
		{ProfileId: f.profile, ExpectedCacheRevision: revision},
		{ProfileId: f.profile, ExpectedCacheRevision: revision, Scope: &pb.ClearRuntimeEnhancementTargetCacheRequest_Target{Target: &pb.RuntimeTargetIdentity{Kind: "domain", Value: "cache.example", Port: 65536, Protocol: "tcp", Family: "any"}}},
		{ProfileId: f.profile, ExpectedCacheRevision: "not-a-cache-revision", Scope: &pb.ClearRuntimeEnhancementTargetCacheRequest_All{All: &pb.ClearAllEnhancementTargetCache{}}},
	} {
		r := executeEnvelopeForTest(t, f.e, runtimeMutationEnvelopeForTest(t, time.Now(), "scoped-cache-invalid", pb.Operation_OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE, q, 863200+i))
		if r.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT || r.GetExecute() != nil {
			t.Fatal("invalid clear reached Core journal", r)
		}
	}
	for _, q := range []*pb.ReadRuntimeEnhancementTargetCacheRequest{
		{}, {Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{}},
		{Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: f.profile, PageSize: 9}}},
	} {
		if r := readScopedCacheForTest(t, f, q); r.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT || r.GetExecute() != nil {
			t.Fatal("unbounded or unfenced page was accepted", r)
		}
	}
	badCursor := readScopedCacheForTest(t, f, &pb.ReadRuntimeEnhancementTargetCacheRequest{Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_PageToken{PageToken: "bad"}})
	if badCursor.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_FAILED_PRECONDITION || badCursor.GetExecute() != nil {
		t.Fatal("malformed frozen cursor did not fail closed", badCursor)
	}
}

func TestScopedCacheReadFenceBindsVisibleExpiryAndScopeWithoutClockChurn(t *testing.T) {
	// Pure read-projection unit: no manufactured witness or execution claim.
	q := &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: "profile-read", PageSize: 1}
	target := routing.TargetIdentity{Kind: routing.TargetDomain, Value: "example.com", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}
	r := appservice.RuntimeEnhancementTargetCacheReadResult{SourceStateVersion: model.StateVersion{Lineage: "s1:" + strings.Repeat("a", 32), Generation: 1}, CacheRevision: "sha256:" + strings.Repeat("b", 64),
		Entries: []appservice.RuntimeEnhancementTargetCacheEntry{{ID: "sha256:" + strings.Repeat("c", 64), RecordID: "egr1:" + strings.Repeat("d", 32), Target: target, ObservedAtUnixMS: 1000, ValidUntilUnixMS: 4000,
			Evidence: routing.TargetEvidenceSnapshot{ObservedAtUnixMS: 1100}}}}
	first, err := enhancementTargetCacheReadRevision(q, r)
	if err != nil {
		t.Fatal(err)
	}
	r.Entries[0].Evidence.ObservedAtUnixMS = 2000
	q.PageSize = 8
	later, err := enhancementTargetCacheReadRevision(q, r)
	if err != nil || later != first {
		t.Fatal("unchanged visible summary or page size changed the read fence", err)
	}
	r.Entries = nil // Same raw CAS, but expiry removed the visible row.
	expired, err := enhancementTargetCacheReadRevision(q, r)
	if err != nil || expired == first {
		t.Fatal("expiry row removal reused the old pagination fence", err)
	}
	r.SavedSnapshotID, r.RestoreValidUntilUnixMS = "sha256:"+strings.Repeat("e", 64), 4000
	r.SavedTargets = []routing.TargetIdentity{target}
	saved, err := enhancementTargetCacheReadRevision(q, r)
	if err != nil || saved == expired {
		t.Fatal("actual saved scope was not fenced", err)
	}
	q.Target = runtimeTargetIdentityMessage(target)
	filtered, err := enhancementTargetCacheReadRevision(q, r)
	if err != nil || filtered == saved {
		t.Fatal("different target filter reused the read fence", err)
	}
}

func TestScopedCacheBinaryReadFenceConflictDoesNotChangeRawCASOrConsent(t *testing.T) {
	f := newEnhancementControlFixture(t, true)
	first := readScopedCacheForTest(t, f, &pb.ReadRuntimeEnhancementTargetCacheRequest{Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: f.profile, PageSize: 1}}}).GetExecute().GetReadRuntimeEnhancementTargetCache()
	before, err := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil {
		t.Fatal(err)
	}
	q := &pb.ReadRuntimeEnhancementTargetCacheRequest{Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: f.profile, PageSize: 8}}}
	ok := readScopedCacheForTest(t, f, q)
	if ok.GetError() != nil || ok.GetExecute().GetReadRuntimeEnhancementTargetCache().CacheRevision != first.CacheRevision {
		t.Fatal("fresh immutable capture changed the raw cache", ok)
	}
	q.Selector = &pb.ReadRuntimeEnhancementTargetCacheRequest_PageToken{PageToken: "recpc1_" + strings.Repeat("f", 32)}
	conflict := readScopedCacheForTest(t, f, q)
	if conflict.GetError() == nil || conflict.GetExecute() != nil {
		t.Fatal("foreign read projection silently resumed", conflict)
	}
	after, err := f.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
	if err != nil || after.StateVersion != before.StateVersion || len(f.read(t).Slots) != 0 {
		t.Fatal("read fence changed raw storage, generation or consent", err)
	}
	last := readScopedCacheForTest(t, f, &pb.ReadRuntimeEnhancementTargetCacheRequest{Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: f.profile, PageSize: 1}}}).GetExecute().GetReadRuntimeEnhancementTargetCache()
	if last.CacheRevision != first.CacheRevision || last.SnapshotId == first.SnapshotId {
		t.Fatal("read-only conflict changed its own CAS")
	}
}

func TestScopedCacheBinaryCanonicalAllIsNotMissingAndRestoreContainsNoEvidence(t *testing.T) {
	revision, snapshot := "sha256:"+strings.Repeat("a", 64), "sha256:"+strings.Repeat("b", 64)
	clear := &pb.ClearRuntimeEnhancementTargetCacheRequest{ProfileId: "profile-1", ExpectedCacheRevision: revision, Scope: &pb.ClearRuntimeEnhancementTargetCacheRequest_All{All: &pb.ClearAllEnhancementTargetCache{}}}
	raw, err := CanonicalMutationPayload(clear)
	if err != nil || string(raw) != `{"all":{},"expected_cache_revision":"`+revision+`","profile_id":"profile-1"}` {
		t.Fatal("all presence changed the cross-language fingerprint", string(raw), err)
	}
	restore := &pb.RestoreRuntimeEnhancementTargetCacheRequest{ProfileId: "profile-1", ExpectedCacheRevision: revision, SnapshotId: snapshot}
	raw, err = CanonicalMutationPayload(restore)
	if err != nil || string(raw) != `{"expected_cache_revision":"`+revision+`","profile_id":"profile-1","snapshot_id":"`+snapshot+`"}` {
		t.Fatal("restore contains more than current Core-owned references", string(raw), err)
	}
}

func TestScopedCacheBinaryExactTargetCanonicalClearUsesNormalJournal(t *testing.T) {
	f := newEnhancementControlFixture(t, true)
	cache := readScopedCacheForTest(t, f, &pb.ReadRuntimeEnhancementTargetCacheRequest{Selector: &pb.ReadRuntimeEnhancementTargetCacheRequest_First{First: &pb.RuntimeEnhancementTargetCachePageFirst{ProfileId: f.profile, PageSize: 8}}}).GetExecute().GetReadRuntimeEnhancementTargetCache()
	target := &pb.RuntimeTargetIdentity{Kind: "domain", Value: "cache.example", Port: 443, Protocol: "tcp", Family: "any"}
	request := &pb.ClearRuntimeEnhancementTargetCacheRequest{ProfileId: f.profile, ExpectedCacheRevision: cache.CacheRevision, Scope: &pb.ClearRuntimeEnhancementTargetCacheRequest_Target{Target: target}}
	canonical, err := CanonicalMutationPayload(request)
	if err != nil || !strings.Contains(string(canonical), `"target":{"family":"any","kind":"domain","port":443,"protocol":"tcp","value":"cache.example"}`) {
		t.Fatal("nested target lost the cross-language lexical contract", string(canonical), err)
	}
	// Empty history is deliberate: admission must still accept the real typed
	// target command, not only the All oneof. Positive two-target preservation
	// uses actual opaque witnesses in the Core cache suite, never fake rows here.
	envelope := runtimeMutationEnvelopeForTest(t, time.Now(), "exact-target-cache-clear", pb.Operation_OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE, request, 863401)
	response := executeEnvelopeForTest(t, f.e, envelope)
	result := response.GetExecute().GetClearRuntimeEnhancementTargetCache()
	if response.GetError() != nil || result == nil || result.Mutation.State != pb.MutationState_MUTATION_STATE_COMMITTED || result.Result.ProfileId != f.profile || result.Result.AffectedTargets != 0 || result.Result.SnapshotId != "" {
		t.Fatal("normal typed exact-target clear failed canonical journal admission", response)
	}
	if len(f.read(t).Slots) != 0 {
		t.Fatal("clearing an exact target inferred consent")
	}
	query := executeEnvelopeForTest(t, f.e, coreReadEnvelopeForTest(time.Now(), "exact-target-cache-query", &pb.ExecuteRequest{Operation: &pb.ExecuteRequest_QueryMutation{QueryMutation: &pb.QueryMutationRequest{Ref: envelope.MutationRef}}}))
	if query.GetError() != nil || !proto.Equal(query.GetExecute().GetQueryMutation().EnhancementTargetCache, result.Result) {
		t.Fatal("exact original target-clear ref lost its typed receipt", query)
	}
}

func TestScopedCacheField14IsOptionalDetachedTLSObservation(t *testing.T) {
	fact := appservice.RuntimeEnhancementTLSHelloRace{PrimaryCandidateIdentity: "primary", SecondaryCandidateIdentity: "secondary", WinnerCandidateIdentity: "secondary", WinnerAttemptID: "attempt-2", ClientHelloToServerHelloUS: 1251, ObservedAtUnixMS: 53165}
	entry := appservice.RuntimeEnhancementTargetCacheEntry{}
	empty := enhancementTargetCacheEntryMessage(entry)
	field := empty.ProtoReflect().Descriptor().Fields().ByNumber(14)
	if field == nil || field.Name() != "last_tls_hello_race" || !field.HasPresence() || empty.ProtoReflect().Has(field) {
		t.Fatal("optional wire field 14")
	}
	entry.LastTLSHelloRace = &fact
	projected := enhancementTargetCacheEntryMessage(entry)
	fact.PrimaryCandidateIdentity = "changed"
	wire, e := proto.Marshal(projected)
	if e != nil {
		t.Fatal(e)
	}
	got := new(pb.RuntimeEnhancementTargetCacheEntry)
	if e = proto.Unmarshal(wire, got); e != nil {
		t.Fatal(e)
	}
	r := got.LastTlsHelloRace
	if !got.ProtoReflect().Has(field) || r.PrimaryCandidateIdentity != "primary" || r.SecondaryCandidateIdentity != "secondary" || r.WinnerCandidateIdentity != "secondary" || r.WinnerAttemptId != "attempt-2" || r.ClientHelloToServerHelloUs != 1251 || r.ObservedAtUnixMs != 53165 {
		t.Fatal(r)
	}
}
