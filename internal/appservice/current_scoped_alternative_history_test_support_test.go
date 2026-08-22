package appservice

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Public exact-rule/group consent and real Core opaque factories over retained
// trusted Native-port controls. This proves Core provenance/storage contracts,
// not real Native sockets, resolver behavior or Android/application success.
type alternativeHistoryFixture struct {
	f      *defaultScopedTransferFixture
	scopes []*alternativeHistoryScope
	wants  map[string][]RuntimeEnhancementTargetTransferAdoption
	actors []*alternativeHistoryOutcome
}

type alternativeHistoryScope struct {
	fixture *alternativeHistoryFixture
	lease   *RuntimeEnhancementExecutionLease
	query   RuntimeEnhancementTargetQuery
	chains  map[string]*scopedChainTestCustody
	retired atomic.Bool
}

func (s *alternativeHistoryScope) nativeCurrent() bool {
	r := s.fixture.f.reader
	if s.retired.Load() || !r.valid || !r.graphValid || r.sourceErr != nil || r.graph.Publication != s.lease.Binding().Publication {
		return false
	}
	for _, actor := range s.chains {
		if !actor.NativeCurrent() {
			return false
		}
	}
	return true
}

type alternativeHistorySelection struct{ scope *alternativeHistoryScope }

func (w *alternativeHistorySelection) NativeCurrent() bool { return w.scope.nativeCurrent() }
func (w *alternativeHistorySelection) Lease() *RuntimeEnhancementExecutionLease {
	return w.scope.lease
}
func (w *alternativeHistorySelection) Facts() RuntimeEnhancementTargetSelectionAdmissionFacts {
	f := RuntimeEnhancementTargetSelectionAdmissionFacts{Query: cloneScopedTransferFacts(RuntimeEnhancementTargetOutcome{Query: w.scope.query}).Query}
	for _, candidate := range f.Query.Candidates {
		f.CandidateChains = append(f.CandidateChains, RuntimeEnhancementTargetSelectionCandidate{CandidateIdentity: candidate.Identity, NativeChain: w.scope.chains[candidate.Identity]})
	}
	return f
}

// The producer retains the ORIGINAL private ticket/lease/occurrence/actor.
// Copying or altering descriptive fields cannot lend another scope's custody.
type alternativeHistoryOutcome struct {
	scope       *alternativeHistoryScope
	lease       *RuntimeEnhancementExecutionLease
	ticket      *RuntimeEnhancementTargetSelectionTicket
	actor       *scopedChainTestCustody
	publication RuntimeCatalogPublication
	facts       RuntimeEnhancementTargetOutcome
}

func (w *alternativeHistoryOutcome) Current() bool {
	return w != nil && w.scope != nil && w.ticket != nil && w.lease == w.scope.lease &&
		w.ticket.private.lease == w.lease && w.ticket.Current() && w.scope.nativeCurrent() &&
		w.publication == w.lease.Binding().Publication && reflect.DeepEqual(w.facts.Query, w.scope.query) &&
		w.facts.CandidateIdentity == w.scope.query.Candidates[1].Identity && w.actor == w.scope.chains[w.facts.CandidateIdentity] &&
		w.facts.NativeChain == w.actor && slices.Equal(w.facts.AdapterChain, w.actor.Metadata().AdapterChain)
}
func (w *alternativeHistoryOutcome) Lease() *RuntimeEnhancementExecutionLease { return w.lease }
func (w *alternativeHistoryOutcome) Facts() RuntimeEnhancementTargetOutcome {
	return cloneScopedTransferFacts(w.facts)
}

func newAlternativeHistoryFixture(t *testing.T, count int, outcome string, dualScope bool) *alternativeHistoryFixture {
	t.Helper()
	f := newDefaultScopedTransfer(t, nil, 0, false)
	if dualScope {
		if wait := time.Until(time.UnixMilli(f.clock.Load())); wait > 0 {
			time.Sleep(wait + time.Millisecond)
		}
		config := runtimeConfigForMutationTest(t, f.svc, f.lease.Binding().ProfileID)
		yes, no := true, false
		review, err := f.svc.PreviewEnhancementGroupGrant(t.Context(), EnhancementGroupGrantReviewRequest{ProfileID: config.ProfileID,
			ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
			CatalogIdentitySHA256: f.lease.Binding().CatalogIdentitySHA256, GroupName: "AUTO",
			Permissions: EnhancementGrantPermissionIntent{WithinOriginalGroup: &yes, OtherGroupNames: []string{}, DirectToProxy: &no,
				ProxyToDirect: &yes, ActiveProbe: &no, Hedge: &no}})
		if err != nil || review.Scope.Kind != "group" {
			t.Fatal("independent original group review", err)
		}
		command := mutationRequestForTest(t, time.Now(), 987601, CoreMutationConfirmEnhancementGrant, confirmEnhancementGrantMutationPayload{
			ProfileID: config.ProfileID, ReviewID: review.ReviewID, ReviewSHA256: review.ReviewSHA256,
			ExpectedCollectionRevision: review.CollectionRevision, ExpectedSlotRevision: review.SlotRevision})
		result, err := f.svc.ExecuteCoreMutation(t.Context(), command)
		if err != nil || result.State != MutationStateCommitted || result.Replayed {
			t.Fatal("independent group confirmation", result, err)
		}
		f.clock.Store(time.Now().Add(time.Millisecond).UnixMilli())
		f.prepare(t, config.ProfileID)
	}
	x := &alternativeHistoryFixture{f: f, wants: map[string][]RuntimeEnhancementTargetTransferAdoption{}}
	q := cloneScopedTransferFacts(RuntimeEnhancementTargetOutcome{Query: f.query}).Query
	q.Target.Source, q.Target.Confidence = routing.TargetSourceHosts, routing.TargetConfidenceCorroborated
	q.Target.DNSValidUntilUnixMS = f.clock.Load() + 1000
	for _, lease := range f.collection.Leases() {
		b := lease.Binding()
		if b.Scope.Kind != "rule" && b.Scope.Kind != "group" {
			t.Fatal("unexpected authorized scope", b.Scope)
		}
		if !*b.Permissions.ProxyToDirect || *b.Permissions.DirectToProxy || *b.Permissions.ActiveProbe || *b.Permissions.Hedge || len(b.Permissions.OtherGroups) != 0 {
			t.Fatal("alternative permission was inferred or expanded", b.Permissions)
		}
		s := &alternativeHistoryScope{fixture: x, lease: lease, query: cloneScopedTransferFacts(RuntimeEnhancementTargetOutcome{Query: q}).Query,
			chains: map[string]*scopedChainTestCustody{}}
		for i, candidate := range q.Candidates {
			actor := &scopedChainTestCustody{}
			if i == 0 {
				actor.metadata = RuntimeEnhancementTargetNativeChainMetadata{AdapterChain: []string{"demo-ss-1", "AUTO"},
					Generations: []RuntimeEnhancementNativeChainGeneration{{ObjectIdentity: f.reader.graph.Objects[0].RuntimeIdentity,
						ChildIdentity: f.reader.graph.Objects[2].RuntimeIdentity, Generation: 1}}}
			} else {
				// A genuine DIRECT leaf has no invented group-selection edge.
				actor.metadata = RuntimeEnhancementTargetNativeChainMetadata{AdapterChain: []string{"DIRECT"}}
			}
			actor.current.Store(true)
			s.chains[candidate.Identity] = actor
		}
		x.scopes = append(x.scopes, s)
	}
	if len(x.scopes) != 1 && !dualScope || dualScope && (len(x.scopes) != 2 || x.scopes[0].lease == x.scopes[1].lease ||
		x.scopes[0].lease.Binding().RecordID == x.scopes[1].lease.Binding().RecordID) {
		t.Fatal("independent scopes were flattened", len(x.scopes))
	}
	// Preallocate DISTINCT actual tickets before any failure changes Rank. This
	// does not claim a later cooldown-filtered Rank still permits that branch.
	var pending []*alternativeHistoryOutcome
	for _, s := range x.scopes {
		for i := 0; i < count; i++ {
			rank, ticket, err := f.learner.PrepareSelection(t.Context(), &alternativeHistorySelection{scope: s})
			if err != nil || ticket == nil || !ticket.Current() || len(rank.OrderedCandidateIdentities) != 2 ||
				rank.OrderedCandidateIdentities[0] != q.Candidates[0].Identity || rank.OrderedCandidateIdentities[1] != q.Candidates[1].Identity {
				t.Fatal("actual original/alternative ordered ticket unavailable", rank, err)
			}
			w := &alternativeHistoryOutcome{scope: s, lease: s.lease, ticket: ticket, actor: s.chains[q.Candidates[1].Identity], publication: s.lease.Binding().Publication}
			attempt := fmt.Sprintf("diagnostic:%d", i)
			if s.lease.Binding().Scope.Kind == "group" {
				attempt = fmt.Sprintf("diagnostic:group:%d", i)
			}
			w.facts = RuntimeEnhancementTargetOutcome{Query: s.query, CandidateIdentity: q.Candidates[1].Identity,
				AttemptID: attempt, Kind: "adapter_return", NativeChain: w.actor, AdapterChain: w.actor.Metadata().AdapterChain,
				Selection: &RuntimeEnhancementTargetSelectionFacts{RankBasis: string(rank.Plan.ReasonCode), ActualAttemptLane: "ordered_prebusiness_fallback",
					SelectedCandidateIdentity: rank.OrderedCandidateIdentities[0]}}
			if outcome == "failed" {
				w.facts.Kind, w.facts.ErrorKind = "adapter_error", "connection_refused"
			}
			pending = append(pending, w)
		}
	}
	for _, w := range pending {
		at := f.clock.Add(10)
		w.facts.StartedAtUnixMS, w.facts.ObservedAtUnixMS = at-5, at
		got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
		if err != nil || got.Accepted != 1 || got.Ignored != 0 {
			t.Fatal("retained actual alternative outcome was not admitted", got, err)
		}
		id := w.lease.Binding().RecordID
		x.wants[id] = append(x.wants[id], RuntimeEnhancementTargetTransferAdoption{AttemptID: w.facts.AttemptID, Stage: w.facts.Kind,
			CandidateIdentity: w.facts.CandidateIdentity, ObservedAtUnixMS: at, Selection: *w.facts.Selection,
			AdapterChain: slices.Clone(w.facts.AdapterChain), UploadBytes: w.facts.UploadBytes, DownloadBytes: w.facts.DownloadBytes})
		x.actors = append(x.actors, w)
	}
	return x
}

func (x *alternativeHistoryFixture) read(t *testing.T) RuntimeEnhancementTargetCacheReadResult {
	t.Helper()
	result, err := x.f.svc.ReadRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{
		ProfileID: x.f.lease.Binding().ProfileID, Target: &x.scopes[0].query.Target.Identity, NowUnixMS: x.f.clock.Load()})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func (x *alternativeHistoryFixture) expire() {
	x.f.clock.Store(x.scopes[0].query.Target.DNSValidUntilUnixMS + 1)
}

func (x *alternativeHistoryFixture) assertExpired(t *testing.T, result RuntimeEnhancementTargetCacheReadResult) {
	t.Helper()
	if len(result.Entries) != len(x.scopes) {
		t.Fatal("expired alternative history missing", len(result.Entries))
	}
	for _, row := range result.Entries {
		want := x.wants[row.RecordID]
		if len(want) > 16 {
			want = want[len(want)-16:]
		}
		if row.Target != x.scopes[0].query.Target.Identity || row.Transfer == nil || !row.Transfer.HistoricalOnly ||
			!reflect.DeepEqual(want, row.Transfer.Adoptions) || row.Transfer.Trial != nil || row.Transfer.ComparisonIdentitySHA256 != "" ||
			row.Source.NetworkContextID != x.f.collection.Planning().Network.OpaqueID || row.Source.Publication != x.f.lease.Binding().Publication ||
			row.ValidUntilUnixMS != want[len(want)-1].ObservedAtUnixMS+routing.DefaultTargetEvidenceLimits().TTLMS {
			t.Fatal("producer adoption/source changed or renewed as execution", row)
		}
		for _, record := range row.Evidence.Records {
			if len(record.Events) != 0 || record.Summary.SuccessCount != 0 || record.Summary.FailureCount != 0 || record.Summary.ValidUntilUnixMS != 0 {
				t.Fatal("history recreated expired target health", record)
			}
		}
	}
	for _, s := range x.scopes {
		if _, hot := x.f.learner.Read(s.lease, s.query, x.f.clock.Load()); hot {
			t.Fatal("expired occurrence became executable health")
		}
	}
}

func (x *alternativeHistoryFixture) clear(t *testing.T, nonce int) {
	t.Helper()
	read := x.read(t)
	target := x.scopes[0].query.Target.Identity
	command := mutationRequestForTest(t, time.UnixMilli(x.f.clock.Load()), nonce, CoreMutationClearEnhancementTargetCache,
		map[string]any{"profile_id": x.f.lease.Binding().ProfileID, "expected_cache_revision": read.CacheRevision,
			"target": map[string]any{"kind": target.Kind, "value": target.Value, "port": target.Port, "protocol": target.Protocol, "family": target.Family}})
	result := executeMutationForTest(t, x.f.svc, command, time.UnixMilli(x.f.clock.Load()))
	receipt, err := DecodeRuntimeEnhancementTargetCacheMutationResult(result.Result)
	if err != nil || result.State != MutationStateCommitted || receipt.AffectedTargets != 1 || receipt.SnapshotID == "" || len(x.read(t).Entries) != 0 {
		t.Fatal("actual target clear did not commit exact receipt", result, err)
	}
}

func currentAlternativeHistoryExpiry(t *testing.T) {
	for _, outcome := range []string{"returned_connection", "failed"} {
		t.Run(outcome, func(t *testing.T) {
			x := newAlternativeHistoryFixture(t, 1, outcome, false)
			s := x.scopes[0]
			beforeExpiry := x.read(t)
			for _, record := range beforeExpiry.Entries[0].Evidence.Records {
				if outcome == "returned_connection" && record.Summary.SuccessCount != 0 {
					t.Fatal("returned adapter was promoted to target TCP/application success")
				}
			}
			x.expire()
			store := x.f.svc.stateStore()
			state, version := cloneStateFile(store.state), store.versionLocked()
			snapshot := slices.Clone(store.committedSnapshot)
			x.assertExpired(t, x.read(t))
			if !reflect.DeepEqual(state, store.state) || version != store.versionLocked() || !slices.Equal(snapshot, store.committedSnapshot) {
				t.Fatal("reading historical alternative mutated storage/version or DNS TTL")
			}
			x.f.clock.Store(x.wants[s.lease.Binding().RecordID][0].ObservedAtUnixMS + routing.DefaultTargetEvidenceLimits().TTLMS)
			if len(x.read(t).Entries) != 0 {
				t.Fatal("alternative receipt outlived original diagnostic retention")
			}
		})
	}
}

func currentAlternativeHistoryFences(t *testing.T) {
	for _, scenario := range []string{"clear", "scope", "target_epoch", "rule", "catalog", "different_path"} {
		t.Run(scenario, func(t *testing.T) {
			x := newAlternativeHistoryFixture(t, 1, "failed", false)
			s := x.scopes[0]
			rank, ticket, err := x.f.learner.PrepareSelection(t.Context(), &alternativeHistorySelection{scope: s})
			if err != nil || ticket == nil || !ticket.Current() || len(rank.OrderedCandidateIdentities) == 0 {
				t.Fatal("positive current source ticket missing", err)
			}
			// Corrupt a DETACHED producer carrier while retaining its original
			// private actors. New strings or a literal lease must not mint a
			// current receipt, nor mutate the already admitted original history.
			bad := *x.actors[0]
			bad.facts = cloneScopedTransferFacts(bad.facts)
			bad.facts.AttemptID = "diagnostic:forged-source"
			switch scenario {
			case "clear":
				bad.ticket = nil
			case "scope":
				bad.lease = &RuntimeEnhancementExecutionLease{}
			case "target_epoch":
				bad.facts.Query.DNSContextID += ":other-occurrence"
			case "rule":
				bad.facts.Query.RuleFingerprint = "sha256:" + strings.Repeat("e", 64)
			case "catalog":
				bad.publication.RuleRevision = "sha256:" + strings.Repeat("e", 64)
			case "different_path":
				bad.facts.CandidateIdentity = s.query.Candidates[0].Identity
			}
			store := x.f.svc.stateStore()
			before, version := cloneStateFile(store.state), store.versionLocked()
			if bad.Current() {
				t.Fatal("altered descriptive source borrowed original private actor")
			}
			if got, err := x.f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{&bad}); err != nil || got.Accepted != 0 || got.Ignored != 1 ||
				version != store.versionLocked() || !reflect.DeepEqual(before, store.state) {
				t.Fatal("invalid source/carrier was not rejected atomically", got, err)
			}
			if scenario == "clear" {
				x.clear(t, 987602)
			} else {
				switch scenario {
				case "scope":
					b := s.lease.Binding()
					command := mutationRequestForTest(t, time.UnixMilli(x.f.clock.Load()), 987603, CoreMutationRevokeEnhancementGrant,
						revokeEnhancementGrantMutationPayload{ProfileID: b.ProfileID, RecordID: b.RecordID, ExpectedRecordRevision: b.RecordRevision,
							ExpectedRecordSHA256: b.RecordSHA256, ExpectedCollectionRevision: b.CollectionRevision, ExpectedSlotRevision: b.SlotRevision})
					if result := executeMutationForTest(t, x.f.svc, command, time.UnixMilli(x.f.clock.Load())); result.State != MutationStateCommitted {
						t.Fatal("actual independent grant revoke failed", result)
					}
				case "target_epoch":
					s.retired.Store(true) // Original immutable Native occurrence retired.
				case "rule":
					x.f.reader.graph.Publication.RuleRevision = "sha256:" + strings.Repeat("e", 64)
				case "catalog":
					x.f.reader.graph.CatalogCaptureID = strings.Repeat("e", 32)
				case "different_path":
					s.chains[s.query.Candidates[1].Identity].current.Store(false)
				}
				// Legitimate retired-source facts remain INERT, never erased into
				// a fake success or rebound to a new current named path.
				read := x.read(t)
				if len(read.Entries) != 1 || !reflect.DeepEqual(read.Entries[0].Transfer.Adoptions, x.wants[s.lease.Binding().RecordID]) {
					t.Fatal("source retirement altered original bounded producer facts")
				}
			}
			if ticket.Current() {
				t.Fatal("cleared/retired source retained private allocation ticket")
			}
			if scenario == "target_epoch" || scenario == "different_path" {
				if s.nativeCurrent() {
					t.Fatal("old Native occurrence/actual actor remained current")
				}
			} else if scenario != "clear" && s.lease.Current() {
				t.Fatal("old scope/catalog/rule lease remained current")
			}
		})
	}
}

func currentAlternativeHistoryFrozenBounds(t *testing.T) {
	for _, change := range []string{"clear", "source"} {
		t.Run(change, func(t *testing.T) {
			x := newAlternativeHistoryFixture(t, 20, "failed", true)
			x.expire()
			store := x.f.svc.stateStore()
			before, version := cloneStateFile(store.state), store.versionLocked()
			whole := x.read(t)
			x.assertExpired(t, whole)
			if whole.Entries[0].ObservedAtUnixMS < whole.Entries[1].ObservedAtUnixMS {
				t.Fatal("exact-target history is not ordered by latest observation")
			}
			allAttempts := map[string]bool{}
			for _, row := range whole.Entries {
				seen := map[string]bool{}
				for _, fact := range row.Transfer.Adoptions {
					if seen[fact.AttemptID] || allAttempts[fact.AttemptID] || fact.Selection.ActualAttemptLane != "ordered_prebusiness_fallback" || fact.CandidateIdentity == fact.Selection.SelectedCandidateIdentity {
						t.Fatal("alternative history duplicated or mislabeled actual fallback")
					}
					seen[fact.AttemptID] = true
					allAttempts[fact.AttemptID] = true
				}
				original := x.wants[row.RecordID]
				if len(seen) != 16 || seen[original[0].AttemptID] || !seen[original[len(original)-1].AttemptID] {
					t.Fatal("same-pair bounded history failed latest sixteen/oldest eviction")
				}
			}
			first, err := x.f.svc.ListRuntimeEnhancementTargetCachePage(t.Context(), RuntimeEnhancementTargetCachePageRequest{First: &RuntimeEnhancementTargetCachePageFirst{
				ProfileID: x.f.lease.Binding().ProfileID, Target: &x.scopes[0].query.Target.Identity, PageSize: 1, MinimumStateVersion: &version}}, time.UnixMilli(x.f.clock.Load()))
			if err != nil || len(first.Read.Entries) != 1 || first.TotalRetainedEntries != 2 || first.NextPageToken == "" || first.Complete || first.Read.SourceStateVersion != version {
				t.Fatal("same-target independent-scope detail pagination missing", first, err)
			}
			tail, err := x.f.svc.ListRuntimeEnhancementTargetCachePage(t.Context(), RuntimeEnhancementTargetCachePageRequest{PageToken: first.NextPageToken}, time.UnixMilli(x.f.clock.Load()+1))
			if err != nil || len(tail.Read.Entries) != 1 || !tail.Complete || tail.Offset != 1 || tail.SnapshotID != first.SnapshotID || tail.SnapshotUnixMS != first.SnapshotUnixMS ||
				first.Read.Entries[0].RecordID == tail.Read.Entries[0].RecordID || !reflect.DeepEqual(whole.Entries[1], tail.Read.Entries[0]) {
				t.Fatal("frozen scope continuation duplicated or omitted original full pair", tail, err)
			}
			if !reflect.DeepEqual(before, store.state) || version != store.versionLocked() {
				t.Fatal("frozen diagnostic read changed learning or permission")
			}
			if change == "clear" {
				x.clear(t, 987604)
			} else {
				x.f.reader.graph.Publication.RuleRevision = "sha256:" + strings.Repeat("e", 64)
				if x.f.collection.Current() {
					t.Fatal("actual source change failed to retire old complete collection")
				}
			}
			continued, err := x.f.svc.ListRuntimeEnhancementTargetCachePage(t.Context(), RuntimeEnhancementTargetCachePageRequest{PageToken: first.NextPageToken}, time.UnixMilli(x.f.clock.Load()+2))
			if err != nil || !reflect.DeepEqual(tail, continued) {
				t.Fatal("clear/source change modified exact historical frozen continuation", continued, err)
			}
			continued.Read.Entries[0].Transfer.Adoptions[0].AdapterChain[0] = "caller mutation"
			again, err := x.f.svc.ListRuntimeEnhancementTargetCachePage(t.Context(), RuntimeEnhancementTargetCachePageRequest{PageToken: first.NextPageToken}, time.UnixMilli(x.f.clock.Load()+3))
			if err != nil || !reflect.DeepEqual(tail, again) {
				t.Fatal("returned history aliased frozen source custody", err)
			}
		})
	}
}
