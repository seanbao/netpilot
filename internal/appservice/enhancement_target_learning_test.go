package appservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Trusted-port Core tests. The separate native socket tests must establish
// actual actor/leaf/occurrence provenance; this helper cannot prove that layer.
type enhancementLearningTestWitness struct {
	lease     *RuntimeEnhancementExecutionLease
	facts     RuntimeEnhancementTargetOutcome
	current   bool
	onCurrent func()
}

func (w *enhancementLearningTestWitness) Current() bool {
	if w.onCurrent != nil {
		w.onCurrent()
	}
	return w.current
}
func (w *enhancementLearningTestWitness) Lease() *RuntimeEnhancementExecutionLease { return w.lease }
func (w *enhancementLearningTestWitness) Facts() RuntimeEnhancementTargetOutcome   { return w.facts }

func enhancementLearningFixture(t *testing.T) (*Service, *RuntimeEnhancementTargetLearner, *RuntimeEnhancementExecutionLease, RuntimeEnhancementTargetQuery, *enhancementExecutionTestReader, *atomic.Int64) {
	return enhancementLearningFixtureWithStore(t, nil)
}
func enhancementLearningFixtureWithStore(t *testing.T, store *stateStore) (*Service, *RuntimeEnhancementTargetLearner, *RuntimeEnhancementExecutionLease, RuntimeEnhancementTargetQuery, *enhancementExecutionTestReader, *atomic.Int64) {
	t.Helper()
	svc, q, reader, now := enhancementExecutionFixture(t, store)
	enhancementRuntimeTestConfirm(t, svc, q, now, 862500)
	clock := &atomic.Int64{}
	clock.Store(now.Add(5 * time.Millisecond).UnixMilli())
	c := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return time.UnixMilli(clock.Load()) })
	l, err := svc.PrepareRuntimeEnhancementTargetLearning(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	query := RuntimeEnhancementTargetQuery{Target: routing.TargetDescriptor{Identity: routing.TargetIdentity{Kind: routing.TargetDomain, Value: "same.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}, Source: routing.TargetSourceExplicit, Confidence: routing.TargetConfidenceObserved},
		DNSContextID: "native-dns-context-1", RuleSpace: "main", RuleFingerprint: "sha256:" + strings.Repeat("a", 64), OriginalAdapter: "AUTO", BindingOrdinal: 1,
		Candidates: []routing.ScopedNativeRankCandidate{{Identity: "actual-root/actual-original", Direction: "proxy"}, {Identity: "actual-root/actual-alternate", Direction: "proxy"}}}
	return svc, l, c.Leases()[0], query, reader, clock
}

func enhancementLearningIngest(t *testing.T, l *RuntimeEnhancementTargetLearner, lease *RuntimeEnhancementExecutionLease, q RuntimeEnhancementTargetQuery, clock *atomic.Int64, id, branch, kind, errKind string) {
	t.Helper()
	clock.Add(10)
	now := clock.Load()
	w := &enhancementLearningTestWitness{lease: lease, current: true, facts: RuntimeEnhancementTargetOutcome{Query: q, CandidateIdentity: branch, AttemptID: id, Kind: kind, ErrorKind: errKind, StartedAtUnixMS: now - 5, ObservedAtUnixMS: now, ElapsedMS: 5}}
	if kind == "two_way" {
		w.facts.Kind = "transport_closed"
		w.facts.UploadBytes, w.facts.DownloadBytes = 7, 11
	}
	got, err := l.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{w})
	if err != nil || got.Accepted != 1 || got.Ignored != 0 {
		t.Fatalf("ingest: %+v %v", got, err)
	}
}

func TestEnhancementTargetLearningColdFailuresAndHotReuseUseExistingRank(t *testing.T) {
	svc, l, lease, q, _, clock := enhancementLearningFixture(t)
	before, version := cloneStateFile(svc.stateStore().state), svc.stateStore().versionLocked()
	if _, ok := l.Read(lease, q, clock.Load()); ok {
		t.Fatal("cold metadata became evidence")
	}
	enhancementLearningIngest(t, l, lease, q, clock, "native:1", q.Candidates[0].Identity, "adapter_error", "connection_refused")
	if one, ok := l.Read(lease, q, clock.Load()); !ok || len(one.Health) != 1 || one.Health[0].Health.State != routing.PathHealthDegraded || one.Health[0].Health.CircuitOpenUntilUnixMS != 0 {
		t.Fatal("one failure should change preference before the circuit opens", one)
	}
	enhancementLearningIngest(t, l, lease, q, clock, "native:2", q.Candidates[0].Identity, "adapter_error", "connection_refused")
	health, ok := l.Read(lease, q, clock.Load())
	if !ok || len(health.Health) != 1 || health.Health[0].Health.State != routing.PathHealthUnhealthy {
		t.Fatal("exact failed target did not cool", health)
	}
	prepared, err := routing.PrepareScopedNativeRank(l.private.profile, l.private.generation, l.private.collection.Planning().Behavior, q.Candidates)
	if err != nil {
		t.Fatal(err)
	}
	input := routing.ScopedNativeRankInput{NowUnixMS: clock.Load(), ValidUntilUnixMS: lease.Binding().ValidUntilUnixMS, Network: l.private.network, MatchKey: routing.RouteMatchKey{Kind: "MATCH"}, Health: health.Health, HealthObservedAtUnixMS: health.ObservedAtUnixMS, HealthValidUntilUnixMS: health.ValidUntilUnixMS}
	plan, err := prepared.Rank(input)
	if err != nil || plan.OrderedCandidateIdentities[0] != q.Candidates[1].Identity {
		t.Fatal("failed original did not lead to permitted alternate", plan, err)
	}
	enhancementLearningIngest(t, l, lease, q, clock, "native:3", q.Candidates[1].Identity, "two_way", "")
	health, ok = l.Read(lease, q, clock.Load())
	if !ok {
		t.Fatal("real two-way transport result not reusable")
	}
	input.NowUnixMS, input.Health, input.HealthObservedAtUnixMS, input.HealthValidUntilUnixMS = clock.Load(), health.Health, health.ObservedAtUnixMS, health.ValidUntilUnixMS
	plan, err = prepared.Rank(input)
	if err != nil || plan.OrderedCandidateIdentities[0] != q.Candidates[1].Identity {
		t.Fatal("subsequent same target lost hot alternate", plan, err)
	}
	before.RuntimeScopedTargetCache = cloneRuntimeEnhancementTargetCacheState(svc.stateStore().state.RuntimeScopedTargetCache)
	if !reflect.DeepEqual(before, svc.stateStore().state) || version.Lineage != svc.stateStore().versionLocked().Lineage || svc.stateStore().versionLocked().Generation < version.Generation {
		t.Fatal("async persisted facts changed unrelated configuration or consent authority")
	}
}

func TestEnhancementTargetLearningDurableFlushDoesNotSilentlyRewriteCallerCatalogCAS(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, learner, lease, query, reader, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	config := runtimeConfigForMutationTest(t, svc, lease.Binding().ProfileID)
	request := RuntimeCatalogAdmissionRequest{ProfileID: config.ProfileID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedOwnerEpoch: reader.capture.Publication.OwnerEpoch, ExpectedArtifactSHA256: reader.capture.Publication.ArtifactSHA256, NowUnixMS: clock.Load()}
	accepted := svc.stateStore().runtimeCatalogAccepted
	enhancementLearningIngest(t, learner, lease, query, clock, "native:pre-admission-flush", query.Candidates[1].Identity, "two_way", "")
	request.NowUnixMS = clock.Load()
	if svc.stateStore().versionLocked().Generation <= request.ExpectedStateVersion.Generation {
		t.Fatal("durable raw evidence write did not advance combined Core generation")
	}
	if _, err := svc.AdmitRuntimeRouteCatalog(context.Background(), request, reader); !errors.Is(err, ErrRuntimeCatalogFence) || EnhancementGrantReadRejectionFieldSuffix(err) != "catalog_admission.state_version" || svc.stateStore().runtimeCatalogAccepted != accepted || request.ExpectedStateVersion != config.StateVersion {
		t.Fatal("pre-admission evidence flush silently rewrote caller CAS or replaced trusted source", err)
	}
	fresh := runtimeConfigForMutationTest(t, svc, config.ProfileID)
	if fresh.ConfigurationRevision != config.ConfigurationRevision {
		t.Fatal("cache-only flush changed profile configuration revision")
	}
	request.ExpectedStateVersion = fresh.StateVersion // explicit caller refresh
	if _, err := svc.AdmitRuntimeRouteCatalog(context.Background(), request, reader); err != nil {
		t.Fatal("explicit complete current-source revalidation failed after CAS refresh", err)
	}
}

func TestEnhancementTargetLearningOneTCPFailureChangesNextSelection(t *testing.T) {
	for _, tc := range []struct {
		name, kind, errorKind, code string
		elapsed                     int64
		level                       routing.TargetEvidenceLevel
		confidence                  uint16
	}{
		{"refused", "adapter_error", "connection_refused", "dial_refused", 10, routing.TargetEvidenceDial, 10000},
		{"rejected", "adapter_error", "proxy_connect_rejected", "proxy_connect_rejected", 10, routing.TargetEvidenceDial, 10000},
		{"timeout", "adapter_error", "dial_timeout", "dial_timeout", 2000, routing.TargetEvidenceDial, 10000},
		{"hello_stream_failure", "adapter_error", "hello_transport_error", "dial_error", 10, routing.TargetEvidenceDial, 10000},
		{"one_way_close", "transport_closed", "", "", 5000, routing.TargetEvidenceBidirectional, 0},
		{"quick_cancel", "transport_closed", "", "", 250, routing.TargetEvidenceBidirectional, 0},
		{"below_threshold", "transport_closed", "", "", 4999, routing.TargetEvidenceBidirectional, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, l, lease, q, _, clock := enhancementLearningFixture(t)
			a, b := q.Candidates[0].Identity, q.Candidates[1].Identity
			ranker, err := routing.PrepareScopedNativeRank(l.private.profile, l.private.generation, l.private.collection.Planning().Behavior, q.Candidates)
			if err != nil {
				t.Fatal(err)
			}
			start := clock.Load()
			input := routing.ScopedNativeRankInput{NowUnixMS: start, ValidUntilUnixMS: lease.Binding().ValidUntilUnixMS, Network: l.private.network,
				MatchKey: routing.RouteMatchKey{Kind: "MATCH"}, ColdOriginalIdentity: a}
			cold, err := ranker.Rank(input)
			if err != nil || cold.OrderedCandidateIdentities[0] != a {
				t.Fatal("cold original", cold, err)
			}
			now := clock.Add(tc.elapsed)
			facts := RuntimeEnhancementTargetOutcome{Query: q, CandidateIdentity: a, AttemptID: "native:one", Kind: tc.kind, ErrorKind: tc.errorKind,
				StartedAtUnixMS: start, ObservedAtUnixMS: now, ElapsedMS: tc.elapsed}
			if tc.kind == "transport_closed" {
				facts.UploadBytes = 64
			}
			r, err := l.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{&enhancementLearningTestWitness{lease: lease, current: true, facts: facts}})
			if err != nil || r.Accepted != 1 {
				t.Fatal("first attempt", r, err)
			}
			wantOutcome := routing.TargetEvidenceFailure
			if tc.code == "" {
				wantOutcome = routing.TargetEvidenceUnknown
			}
			var rows int
			for _, e := range l.private.cache.view.Load().entries {
				for _, record := range e.snapshot.Records {
					for _, event := range record.Events {
						rows++
						if event.Key.Level != tc.level || event.FailureCode != tc.code || event.ConfidenceBPS != tc.confidence || event.Outcome != wantOutcome {
							t.Fatalf("outcome %+v", event)
						}
					}
				}
			}
			health, ok := l.Read(lease, q, now)
			if rows != 1 || ok != (tc.code != "") {
				t.Fatal("rank evidence", rows, health, ok)
			}
			input.NowUnixMS = now
			want := a
			if ok {
				input.PreviousRoutePlan = &cold.Plan
				want, input.ColdOriginalIdentity = b, ""
				input.Health, input.HealthObservedAtUnixMS, input.HealthValidUntilUnixMS = health.Health, health.ObservedAtUnixMS, health.ValidUntilUnixMS
			}
			next, err := ranker.Rank(input)
			if err != nil || len(next.OrderedCandidateIdentities) != 2 || next.OrderedCandidateIdentities[0] != want {
				t.Fatal("next connection", next, err)
			}
			q.Target.Identity.Value = "sibling.example"
			if _, ok := l.Read(lease, q, now); ok {
				t.Fatal("sibling inherited target evidence")
			}
		})
	}
}

func TestEnhancementTargetLearningExactIsolationAndDetachedHealth(t *testing.T) {
	_, l, lease, q, _, clock := enhancementLearningFixture(t)
	enhancementLearningIngest(t, l, lease, q, clock, "native:1", q.Candidates[1].Identity, "two_way", "")
	for name, alter := range map[string]func(*RuntimeEnhancementTargetQuery){
		"target":  func(q *RuntimeEnhancementTargetQuery) { q.Target.Identity.Value = "another.example" },
		"port":    func(q *RuntimeEnhancementTargetQuery) { q.Target.Identity.Port = 8443 },
		"udp":     func(q *RuntimeEnhancementTargetQuery) { q.Target.Identity.Protocol = routing.TargetUDP },
		"family":  func(q *RuntimeEnhancementTargetQuery) { q.Target.Identity.Family = routing.TargetFamilyIPv6 },
		"dns":     func(q *RuntimeEnhancementTargetQuery) { q.DNSContextID = "another-native-dns" },
		"rule":    func(q *RuntimeEnhancementTargetQuery) { q.RuleFingerprint = "sha256:" + strings.Repeat("b", 64) },
		"ordinal": func(q *RuntimeEnhancementTargetQuery) { q.BindingOrdinal++ },
		"root":    func(q *RuntimeEnhancementTargetQuery) { q.OriginalAdapter = "another-group" },
		"candidate": func(q *RuntimeEnhancementTargetQuery) {
			q.Candidates = append([]routing.ScopedNativeRankCandidate{}, q.Candidates...)
			q.Candidates[1].Identity = "same-name-but-another-native-id"
		},
	} {
		t.Run(name, func(t *testing.T) {
			changed := q
			alter(&changed)
			if _, ok := l.Read(lease, changed, clock.Load()); ok {
				t.Fatal("unrelated metadata reused evidence")
			}
		})
	}
	if _, ok := l.Read(&RuntimeEnhancementExecutionLease{}, q, clock.Load()); ok {
		t.Fatal("literal lease borrowed evidence")
	}
	got, ok := l.Read(lease, q, clock.Load())
	if !ok {
		t.Fatal("original scope missing")
	}
	got.Health[0].Identity = "changed"
	got.Health[0].Health.State = routing.PathHealthUnhealthy
	again, ok := l.Read(lease, q, clock.Load())
	if !ok || again.Health[0].Identity == "changed" || again.Health[0].Health.State != routing.PathHealthHealthy {
		t.Fatal("display copy corrupted cache")
	}
	if _, err := json.Marshal(l); err == nil {
		t.Fatal("reader serialized")
	}
	var literal RuntimeEnhancementTargetLearner
	if json.Unmarshal([]byte(`{}`), &literal) == nil || literal.Current() {
		t.Fatal("JSON restored reader")
	}
}

func TestEnhancementTargetLearningControlErrorsAndNormalCloseNeverBusinessFailure(t *testing.T) {
	_, l, lease, q, _, clock := enhancementLearningFixture(t)
	for _, kind := range []string{"cancelled", "no_attempt", "revoked", "diagnostic", "probe"} {
		clock.Add(10)
		now := clock.Load()
		w := &enhancementLearningTestWitness{lease: lease, current: true, facts: RuntimeEnhancementTargetOutcome{Query: q, CandidateIdentity: q.Candidates[0].Identity, AttemptID: "native:" + kind, Kind: kind, ErrorKind: "connection_refused", StartedAtUnixMS: now - 5, ObservedAtUnixMS: now}}
		got, err := l.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{w})
		if err != nil || got.Accepted != 0 || got.Ignored != 1 {
			t.Fatal("control-only fact became evidence", got, err)
		}
	}
	enhancementLearningIngest(t, l, lease, q, clock, "native:unknown", q.Candidates[0].Identity, "adapter_error", "dial_error")
	enhancementLearningIngest(t, l, lease, q, clock, "native:close", q.Candidates[0].Identity, "transport_closed", "")
	if _, ok := l.Read(lease, q, clock.Load()); ok {
		t.Fatal("unknown error or normal close became target failure")
	}
	view := l.private.cache.view.Load()
	for _, entry := range view.entries {
		for _, r := range entry.snapshot.Records {
			if r.Summary.FailureCount != 0 || r.Summary.SuccessCount != 0 {
				t.Fatal("unconfirmed close promoted", r)
			}
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := l.Ingest(ctx, nil); err == nil {
		t.Fatal("cancelled ingestion accepted")
	}
}

func TestInconclusiveCloseCannotRefreshAnOlderSuccessOverFreshTimeout(t *testing.T) {
	_, l, lease, q, _, clock := enhancementLearningFixture(t)
	original := q.Candidates[0].Identity
	enhancementLearningIngest(t, l, lease, q, clock, "old-success", original, "two_way", "")
	enhancementLearningIngest(t, l, lease, q, clock, "new-failure", original, "adapter_error", "dial_timeout")
	failedAt := clock.Load()
	enhancementLearningIngest(t, l, lease, q, clock, "neutral", original, "transport_closed", "")
	health, ok := l.Read(lease, q, clock.Load())
	if !ok || len(health.Health) != 1 || health.Health[0].Health.State != routing.PathHealthDegraded || health.Health[0].Health.LastObservedUnixMS != failedAt {
		t.Fatal("neutral close hid the more recent definite failure", health)
	}
	enhancementLearningIngest(t, l, lease, q, clock, "recovery", original, "two_way", "")
	health, ok = l.Read(lease, q, clock.Load())
	if !ok || len(health.Health) != 1 || health.Health[0].Health.State != routing.PathHealthHealthy {
		t.Fatal("fresh recovery did not restore path", health)
	}
}

func TestEnhancementTargetLearningAdapterReturnWithoutExchangeIsNotAvailable(t *testing.T) {
	_, l, lease, q, _, clock := enhancementLearningFixture(t)
	enhancementLearningIngest(t, l, lease, q, clock, "native:lazy-return", q.Candidates[1].Identity, "adapter_return", "")
	if health, ok := l.Read(lease, q, clock.Load()); ok || len(health.Health) != 0 {
		t.Fatal("lazy adapter return was promoted to target availability", health)
	}
	key, _ := l.private.key(lease, q, clock.Load())
	entry := l.private.cache.view.Load().entries[key]
	if len(entry.snapshot.Records) != 1 || entry.snapshot.Records[0].Key.Level != routing.TargetEvidenceDial ||
		entry.snapshot.Records[0].Summary.State != routing.TargetEvidenceUnconfirmed || entry.snapshot.Records[0].Summary.SuccessCount != 0 {
		t.Fatal("adapter-return prior became confirmed dial fact", entry.snapshot.Records)
	}
	enhancementLearningIngest(t, l, lease, q, clock, "native:actual-exchange", q.Candidates[1].Identity, "two_way", "")
	health, ok := l.Read(lease, q, clock.Load())
	if !ok || len(health.Health) != 1 || health.Health[0].Health.ConnectLatencyP50MS != 0 || health.Health[0].Health.ConnectLatencyP95MS != 0 {
		t.Fatal("actual exchange missing or connection lifetime became dial latency", health)
	}
	entry = l.private.cache.view.Load().entries[key]
	for _, record := range entry.snapshot.Records {
		if record.Summary.SuccessCount > 0 && record.Key.Level != routing.TargetEvidenceBidirectional {
			t.Fatal("two-way receipt was relabelled as handshake/application evidence", record)
		}
	}
}

func TestEnhancementTargetLearningOlderBidirectionalSuccessCannotOverrideNewDialCooling(t *testing.T) {
	_, l, lease, q, _, clock := enhancementLearningFixture(t)
	enhancementLearningIngest(t, l, lease, q, clock, "native:old-exchange", q.Candidates[0].Identity, "two_way", "")
	enhancementLearningIngest(t, l, lease, q, clock, "native:new-refusal-1", q.Candidates[0].Identity, "adapter_error", "connection_refused")
	enhancementLearningIngest(t, l, lease, q, clock, "native:new-refusal-2", q.Candidates[0].Identity, "adapter_error", "connection_refused")
	health, ok := l.Read(lease, q, clock.Load())
	if !ok || len(health.Health) != 1 || health.Health[0].Health.State != routing.PathHealthUnhealthy || health.Health[0].Health.ConsecutiveFailures != 2 || health.Health[0].Health.CircuitOpenUntilUnixMS <= clock.Load() {
		t.Fatal("older two-way success erased current hard cooldown", health)
	}
	prepared, err := routing.PrepareScopedNativeRank(l.private.profile, l.private.generation, l.private.collection.Planning().Behavior, q.Candidates)
	if err != nil {
		t.Fatal(err)
	}
	ranked, err := prepared.Rank(routing.ScopedNativeRankInput{NowUnixMS: clock.Load(), ValidUntilUnixMS: lease.Binding().ValidUntilUnixMS, Network: l.private.network, MatchKey: routing.RouteMatchKey{Kind: "MATCH"}, Health: health.Health, HealthObservedAtUnixMS: health.ObservedAtUnixMS, HealthValidUntilUnixMS: health.ValidUntilUnixMS})
	if err != nil || len(ranked.OrderedCandidateIdentities) != 1 || ranked.OrderedCandidateIdentities[0] != q.Candidates[1].Identity {
		t.Fatal("existing Rank hard filter ignored target cooldown", ranked, err)
	}
}

// Normal public confirmation and two independently captured current leases are
// used here; the trusted-port witnesses still do not prove a native socket.
func enhancementLearningMixedDeadlineCoolingFixture(t *testing.T) (*Service, *RuntimeEnhancementTargetLearner, *RuntimeEnhancementExecutionLease, RuntimeEnhancementTargetQuery, *atomic.Int64) {
	t.Helper()
	svc, old, oldLease, query, reader, clock := enhancementLearningFixture(t)
	// A real original DNS ceiling gives the unknown observation its own short
	// deadline; an execution capture is not a passive fact's lifetime.
	query.Target.DNSValidUntilUnixMS = clock.Load() + 1_000
	enhancementLearningIngest(t, old, oldLease, query, clock, "native:short-unknown", query.Candidates[0].Identity, "adapter_return", "")
	oldUntil := query.Target.DNSValidUntilUnixMS
	clock.Add(250)
	query.Target.DNSValidUntilUnixMS = 0
	reader.graph.CaptureID = strings.Repeat("9", 32)
	reader.graph.IssuedAtUnixMS = clock.Load()
	reader.graph.ValidUntilUnixMS = clock.Load() + 29_000
	if oldLease.Current() {
		t.Fatal("reissued capture did not retire the original exact lease")
	}
	collection := enhancementCollectionPrepare(t, svc, oldLease.Binding().ProfileID, func() time.Time { return time.UnixMilli(clock.Load()) })
	fresh, err := svc.PrepareRuntimeEnhancementTargetLearning(context.Background(), collection)
	if err != nil {
		t.Fatal(err)
	}
	lease := collection.Leases()[0]
	if lease.Binding().ValidUntilUnixMS <= oldUntil {
		t.Fatal("fixture does not have distinct original sample deadlines")
	}
	enhancementLearningIngest(t, fresh, lease, query, clock, "native:new-exchange", query.Candidates[0].Identity, "two_way", "")
	enhancementLearningIngest(t, fresh, lease, query, clock, "native:new-refusal-1", query.Candidates[0].Identity, "adapter_error", "connection_refused")
	enhancementLearningIngest(t, fresh, lease, query, clock, "native:new-refusal-2", query.Candidates[0].Identity, "adapter_error", "connection_refused")
	health, ok := fresh.Read(lease, query, clock.Load())
	if !ok || len(health.Health) != 1 || health.Health[0].Health.State != routing.PathHealthUnhealthy {
		t.Fatal("new actual refusals did not create the existing reducer cooldown", health)
	}
	clock.Store(oldUntil)
	if !fresh.Current() {
		t.Fatal("independent new capture expired with the old unknown sample")
	}
	return svc, fresh, lease, query, clock
}

func TestEnhancementTargetLearningReadReducesMixedDeadlinesWithoutClearingLiveDialCooldown(t *testing.T) {
	svc, learner, lease, query, clock := enhancementLearningMixedDeadlineCoolingFixture(t)
	before := cloneStateFile(svc.stateStore().state)
	version := svc.stateStore().versionLocked()
	health, ok := learner.Read(lease, query, clock.Load())
	if !ok || len(health.Health) != 1 || health.Health[0].Health.State != routing.PathHealthUnhealthy || health.Health[0].Health.ConsecutiveFailures != 2 || health.Health[0].Health.CircuitOpenUntilUnixMS <= clock.Load() {
		t.Fatal("expired older unknown erased still-current dial cooldown or promoted bidirectional success", health)
	}
	if health.ValidUntilUnixMS != health.Health[0].Health.CircuitOpenUntilUnixMS {
		t.Fatal("read did not preserve the newer failures' original deadline", health)
	}
	prepared, err := routing.PrepareScopedNativeRank(learner.private.profile, learner.private.generation, learner.private.collection.Planning().Behavior, query.Candidates)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := prepared.Rank(routing.ScopedNativeRankInput{NowUnixMS: clock.Load(), ValidUntilUnixMS: lease.Binding().ValidUntilUnixMS, Network: learner.private.network, MatchKey: routing.RouteMatchKey{Kind: "MATCH"}, Health: health.Health, HealthObservedAtUnixMS: health.ObservedAtUnixMS, HealthValidUntilUnixMS: health.ValidUntilUnixMS})
	if err != nil || len(plan.OrderedCandidateIdentities) != 1 || plan.OrderedCandidateIdentities[0] != query.Candidates[1].Identity {
		t.Fatal("existing Rank did not retain the cooling path hard filter", plan, err)
	}
	if !reflect.DeepEqual(before, svc.stateStore().state) || version != svc.stateStore().versionLocked() {
		t.Fatal("read changed original samples, cache revision, permissions or durable Core generation")
	}
}

func TestEnhancementTargetLearningLateOldFlowCloseCannotClearNewConnectCooldown(t *testing.T) {
	_, l, lease, q, _, clock := enhancementLearningFixture(t)
	q.CandidateWindow = 1
	oldStart := clock.Load()
	enhancementLearningIngest(t, l, lease, q, clock, "native:refusal-1", q.Candidates[0].Identity, "adapter_error", "connection_refused")
	enhancementLearningIngest(t, l, lease, q, clock, "native:refusal-2", q.Candidates[0].Identity, "adapter_error", "connection_refused")
	clock.Add(10)
	now := clock.Load()
	w := &enhancementLearningTestWitness{lease: lease, current: true, facts: RuntimeEnhancementTargetOutcome{Query: q, CandidateIdentity: q.Candidates[0].Identity, AttemptID: "native:older-established-close", Kind: "transport_closed", StartedAtUnixMS: oldStart, ObservedAtUnixMS: now, ElapsedMS: now - oldStart, UploadBytes: 7, DownloadBytes: 11}}
	result, err := l.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{w})
	if err != nil || result.Accepted != 1 {
		t.Fatal("true old-flow bytes should remain separate evidence", result, err)
	}
	health, ok := l.Read(lease, q, now)
	if !ok || len(health.Health) != 1 || health.Health[0].Health.State != routing.PathHealthUnhealthy || health.Health[0].Health.ConsecutiveFailures != 2 || health.Health[0].Health.CircuitOpenUntilUnixMS <= now {
		t.Fatal("late old-flow close erased current new-connect hard cooldown", health)
	}
	key, _ := l.private.key(lease, q, now)
	records := l.private.cache.view.Load().entries[key].snapshot.Records
	found := false
	for _, record := range records {
		if record.Key.Level == routing.TargetEvidenceBidirectional && record.Summary.SuccessCount == 1 {
			found = true
		}
	}
	if !found {
		t.Fatal("availability safeguard discarded truthful older-flow bidirectional layer")
	}
	if window := l.CandidateWindow(lease, q, 3, nil); window != 2 {
		t.Fatal("late close selected a cooling window instead of exploring", window)
	}
	q.CandidateWindow = 3
	enhancementLearningIngest(t, l, lease, q, clock, "later-window-success", q.Candidates[1].Identity, "two_way", "")
	if window := l.CandidateWindow(lease, q, 3, nil); window != 3 {
		t.Fatal("cooling window displaced a live backup window", window)
	}
}

func TestCandidateWindowLegacyUploadOnlyCannotMoveOrRefreshRetry(t *testing.T) {
	_, learner, lease, q, _, clock := enhancementLearningFixture(t)
	enhancementLearningIngest(t, learner, lease, q, clock, "legacy", q.Candidates[0].Identity, "two_way", "")
	now := clock.Load()
	key, _ := learner.private.key(lease, q, now)
	entry := learner.private.cache.view.Load().entries[key]
	// Work on detached records only. A persisted upload-only receipt was
	// marked as a failure, but it may not refresh or reorder today's retries.
	snapshot, err := runtimeEnhancementTargetEvidenceAt(entry.snapshot, now)
	if err != nil || len(snapshot.Records) != 1 {
		t.Fatal("missing original observation", err)
	}
	entry.snapshot = snapshot
	old := &snapshot.Records[0].Events[0]
	old.Outcome, old.FailureCode = routing.TargetEvidenceFailure, routing.TargetFailureZeroDownloadStall
	if healthy, failedAt := entry.candidateWindowEvidence(q, now); healthy || failedAt != 0 {
		t.Fatal("legacy event moved retry window", healthy, failedAt)
	}
	real := *old
	real.RequestID, real.AttemptID = "confirmed", "confirmed:1"
	real.FailureCode = routing.TargetFailureTCPResponseTimeout
	real.ObservedAtUnixMS--
	record := routing.TargetEvidenceRecord{Events: []routing.TargetObservation{real, *old}, Summary: routing.TargetEvidenceSummary{UnknownCount: 1, FailureCount: 1, LastObservedUnixMS: now}}
	if got := targetRankSummary(record, now).LastObservedUnixMS; got != real.ObservedAtUnixMS {
		t.Fatal("legacy event refreshed failure", got)
	}
}

func TestCandidateWindowUsesEachWindowsCurrentAutomaticGroup(t *testing.T) {
	_, learner, lease, q, _, clock := enhancementLearningFixture(t)
	a := "sha256:" + strings.Repeat("a", 64)
	b := "sha256:" + strings.Repeat("b", 64)
	current := []string{a, b}
	for i, group := range current {
		q.CandidateWindow, q.AutomaticGroupSHA256 = uint16(i+1), group
		enhancementLearningIngest(t, learner, lease, q, clock, fmt.Sprintf("window-%d", i), q.Candidates[1].Identity, "two_way", "")
	}
	hint := q
	hint.Candidates = q.Candidates[:1]
	hint.AutomaticGroupSHA256 = ""
	version := func(window uint16) string { return current[window-1] }
	if got := learner.CandidateWindow(lease, hint, len(current), version); got != 1 {
		t.Fatal("initial healthy window missing", got)
	}
	current[0] = "sha256:" + strings.Repeat("c", 64)
	if got := learner.CandidateWindow(lease, hint, len(current), version); got != 2 {
		t.Fatal("changed automatic group borrowed its previous healthy window", got)
	}
}

func TestCandidateWindowConcurrentPublicationAndRevokedEvidence(t *testing.T) {
	_, l, lease, q, _, clock := enhancementLearningFixture(t)
	q.CandidateWindow = 3
	id := q.Candidates[1].Identity
	enhancementLearningIngest(t, l, lease, q, clock, "window-3-success", id, "two_way", "")
	key, _ := l.private.key(lease, q, clock.Load())
	original := l.private.cache.view.Load()
	previousClock := l.private.clock
	l.private.clock = func() time.Time {
		l.private.clock = previousClock
		sampled := previousClock()
		next := *original
		next.observedAt = clock.Add(1)
		l.private.cache.view.Store(&next)
		return sampled
	}
	if got := l.CandidateWindow(lease, q, 3, nil); got != 3 {
		t.Fatal("forward publication discarded a live learned window", got)
	}
	for _, state := range []string{"clock_rollback", "chain_retired", "chain_changed", "raw_load"} {
		t.Run(state, func(t *testing.T) {
			next := *original
			entry := next.entries[key]
			switch state {
			case "clock_rollback":
				next.observedAt = clock.Load() + 1
			case "chain_retired":
				entry.chainFence = &runtimeScopedTransferChainFence{}
				for i, candidate := range entry.candidates {
					if candidate.Identity == id {
						entry.chainFence.retired.Store(1 << uint(i))
					}
				}
			case "chain_changed":
				entry.chainCaptures = map[string]runtimeScopedNativeChainCapture{id: {custody: &scopedChainTestCustody{}}}
			case "raw_load":
				entry.nativeAuthenticated = false
			}
			next.entries = map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: entry}
			l.private.cache.view.Store(&next)
			if got := l.CandidateWindow(lease, q, 3, nil); got != 1 {
				t.Fatal("invalid evidence kept a later window", got)
			}
		})
	}
}

func TestEnhancementTargetLearningWindowAndCurrentSourceABACannotRevive(t *testing.T) {
	_, l, lease, q, reader, clock := enhancementLearningFixture(t)
	enhancementLearningIngest(t, l, lease, q, clock, "native:1", q.Candidates[1].Identity, "two_way", "")
	reader.sourceErr = ErrRuntimeCatalogSource
	if _, ok := l.Read(lease, q, clock.Load()); ok {
		t.Fatal("changed source read old facts")
	}
	reader.sourceErr = nil
	if _, ok := l.Read(lease, q, clock.Load()); ok || l.Current() {
		t.Fatal("source ABA restored retired cohort")
	}
	_, fresh, freshLease, freshQuery, _, freshClock := enhancementLearningFixture(t)
	enhancementLearningIngest(t, fresh, freshLease, freshQuery, freshClock, "native:2", freshQuery.Candidates[1].Identity, "two_way", "")
	freshClock.Store(freshLease.Binding().ValidUntilUnixMS)
	if _, ok := fresh.Read(freshLease, freshQuery, freshClock.Load()); ok {
		t.Fatal("expired source read evidence")
	}
	freshClock.Add(-1)
	if fresh.Current() {
		t.Fatal("clock rollback revived expired cohort")
	}
}

func TestEnhancementTargetLearningReissuePreservesDeadlineButNetworkDoesNotReuse(t *testing.T) {
	svc, l, lease, q, reader, clock := enhancementLearningFixture(t)
	q.Target.DNSValidUntilUnixMS = clock.Load() + 1_000
	enhancementLearningIngest(t, l, lease, q, clock, "native:1", q.Candidates[1].Identity, "two_way", "")
	health, _ := l.Read(lease, q, clock.Load())
	// A real fresh read slot of the same native publication is not a renewed
	// sample. The old exact lease retires, while its unexpired source-matched
	// evidence can constrain an independently issued current lease.
	reader.graph.CaptureID = strings.Repeat("9", 32)
	reader.graph.IssuedAtUnixMS = clock.Load()
	reader.graph.ValidUntilUnixMS = clock.Load() + 29_000
	if lease.Current() {
		t.Fatal("old exact source slot stayed executable")
	}
	request := enhancementCollectionRequest(t, svc, lease.Binding().ProfileID)
	c := enhancementCollectionPrepare(t, svc, request.ProfileID, func() time.Time { return time.UnixMilli(clock.Load()) })
	fresh, err := svc.PrepareRuntimeEnhancementTargetLearning(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := fresh.Read(c.Leases()[0], q, clock.Load())
	if !ok || got.ValidUntilUnixMS != health.ValidUntilUnixMS || got.ObservedAtUnixMS != health.ObservedAtUnixMS {
		t.Fatal("same-source reissue extended or lost sample", got, health)
	}
	request.NetworkContext.Revision++
	changed, err := svc.prepareRuntimeEnhancementExecutionCollection(context.Background(), request, func() time.Time { return time.UnixMilli(clock.Load()) })
	if err != nil {
		t.Fatal(err)
	}
	another, err := svc.PrepareRuntimeEnhancementTargetLearning(context.Background(), changed)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := another.Read(changed.Leases()[0], q, clock.Load()); ok {
		t.Fatal("network generation borrowed old evidence")
	}
	clock.Store(health.ValidUntilUnixMS)
	if !fresh.Current() {
		t.Fatal("new unexpired source slot was coupled to old sample deadline")
	}
	if _, ok := fresh.Read(c.Leases()[0], q, clock.Load()); ok {
		t.Fatal("fresh source slot renewed original expired evidence")
	}
}

func TestEnhancementTargetLearningConcurrentReaderIsBoundedAndNeverTakesWriterLock(t *testing.T) {
	_, l, lease, q, _, clock := enhancementLearningFixture(t)
	enhancementLearningIngest(t, l, lease, q, clock, "native:1", q.Candidates[1].Identity, "two_way", "")
	l.private.cache.mu.Lock()
	if _, ok := l.Read(lease, q, clock.Load()); !ok {
		t.Fatal("pure reader blocked on async writer lock")
	}
	l.private.cache.mu.Unlock()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				l.Read(lease, q, clock.Load())
			}
		}()
	}
	wg.Wait()
}

func TestEnhancementTargetLearningRecordAndCollectionEpochIsolation(t *testing.T) {
	svc, q, _, now := enhancementCollectionTwoScopes(t)
	clock := &atomic.Int64{}
	clock.Store(now.Add(5 * time.Millisecond).UnixMilli())
	c := enhancementCollectionPrepare(t, svc, q.ProfileID, func() time.Time { return time.UnixMilli(clock.Load()) })
	l, err := svc.PrepareRuntimeEnhancementTargetLearning(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	var group, rule *RuntimeEnhancementExecutionLease
	for _, lease := range c.Leases() {
		if lease.Binding().Scope.Kind == "group" {
			group = lease
		} else {
			rule = lease
		}
	}
	rb := rule.Binding().Scope.Rule
	query := RuntimeEnhancementTargetQuery{Target: routing.TargetDescriptor{Identity: routing.TargetIdentity{Kind: routing.TargetDomain, Value: "same.example", Port: 443, Protocol: routing.TargetTCP, Family: routing.TargetFamilyAny}, Source: routing.TargetSourceExplicit, Confidence: routing.TargetConfidenceObserved}, DNSContextID: "actual-dns", RuleSpace: rb.RuleSpace, RuleFingerprint: rb.RuleFingerprint, OriginalAdapter: rb.OriginalAdapter, BindingOrdinal: rb.BindingOrdinal, Candidates: []routing.ScopedNativeRankCandidate{{Identity: "root/original", Direction: "proxy"}, {Identity: "root/alternate", Direction: "proxy"}}}
	enhancementLearningIngest(t, l, group, query, clock, "native:1", query.Candidates[1].Identity, "two_way", "")
	if _, ok := l.Read(rule, query, clock.Load()); ok {
		t.Fatal("rule borrowed separately authorized group learning")
	}
	key, _ := l.private.key(group, query, clock.Load())
	saved := l.private.keys[group]
	changed := saved
	changed.CollectionEpoch++
	l.private.keys[group] = changed
	if _, ok := l.Read(group, query, clock.Load()); ok {
		t.Fatal("another private collection epoch borrowed sample")
	}
	l.private.keys[group] = saved
	if _, ok := l.private.cache.view.Load().entries[key]; !ok {
		t.Fatal("negative read modified original cache")
	}
}

func TestEnhancementTargetLearningCapacityAndHistoryRemainBounded(t *testing.T) {
	_, l, lease, q, _, clock := enhancementLearningFixture(t)
	for i := 0; i < 260; i++ {
		next := q
		next.Target.Identity.Value = fmt.Sprintf("target-%03d.example", i)
		if i%2 == 1 {
			next.Target.Identity.Value = "rotating.example"
			next.AutomaticGroupSHA256 = fmt.Sprintf("sha256:%064x", i)
		}
		enhancementLearningIngest(t, l, lease, next, clock, fmt.Sprintf("native:%d", i), next.Candidates[1].Identity, "two_way", "")
	}
	view := l.private.cache.view.Load()
	pairs := 0
	for _, entry := range view.entries {
		seen := map[routing.BoundPathRef]bool{}
		for _, record := range entry.snapshot.Records {
			seen[record.Key.Path] = true
		}
		pairs += len(seen)
	}
	if pairs > 256 || len(view.entries) > 256 || view.discardThrough == 0 {
		t.Fatal("capacity or replay fence absent", pairs, len(view.entries))
	}
	old := q
	old.Target.Identity.Value = "target-000.example"
	if _, ok := l.Read(lease, old, clock.Load()); ok {
		t.Fatal("least-recently observed target survived eviction")
	}
	rotating := q
	rotating.Target.Identity.Value = "rotating.example"
	rotating.AutomaticGroupSHA256 = fmt.Sprintf("sha256:%064x", 1)
	if _, ok := l.Read(lease, rotating, clock.Load()); ok {
		t.Fatal("retired automatic generations bypassed the common eviction limit")
	}
	rotating.AutomaticGroupSHA256 = fmt.Sprintf("sha256:%064x", 259)
	if _, ok := l.Read(lease, rotating, clock.Load()); !ok {
		t.Fatal("current generation was evicted before the oldest")
	}
	stale := &enhancementLearningTestWitness{lease: lease, current: true, facts: RuntimeEnhancementTargetOutcome{Query: old, CandidateIdentity: old.Candidates[1].Identity, AttemptID: "native:0", Kind: "adapter_return", StartedAtUnixMS: view.discardThrough - 5, ObservedAtUnixMS: view.discardThrough}}
	got, err := l.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{stale})
	if err != nil || got.Accepted != 0 || got.Ignored != 1 {
		t.Fatal("evicted late receipt restored target", got, err)
	}
	for i := 0; i < 24; i++ {
		enhancementLearningIngest(t, l, lease, q, clock, fmt.Sprintf("native:new-%d", i), q.Candidates[1].Identity, "two_way", "")
	}
	key, _ := l.private.key(lease, q, clock.Load())
	entry := l.private.cache.view.Load().entries[key]
	if len(entry.snapshot.Records) != 1 || len(entry.snapshot.Records[0].Events) != 16 {
		t.Fatal("per target/path raw history not bounded16", entry.snapshot.Records)
	}
}

func TestEnhancementTargetLearningFinalWitnessGuardAndFalseWitnessDoNotPublish(t *testing.T) {
	_, l, lease, q, _, clock := enhancementLearningFixture(t)
	clock.Add(10)
	now := clock.Load()
	w := &enhancementLearningTestWitness{lease: lease, current: true, facts: RuntimeEnhancementTargetOutcome{Query: q, CandidateIdentity: q.Candidates[1].Identity, AttemptID: "native:final", Kind: "adapter_return", StartedAtUnixMS: now - 5, ObservedAtUnixMS: now}}
	calls := 0
	w.onCurrent = func() {
		calls++
		if calls == 2 {
			w.current = false
		}
	}
	got, err := l.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{w, nil, (*enhancementLearningTestWitness)(nil)})
	if err != nil || got.Accepted != 0 || got.Ignored != 3 {
		t.Fatal("final native witness revocation published", got, err)
	}
	if _, ok := l.Read(lease, q, now); ok {
		t.Fatal("cancelled allocation minted target availability")
	}
}

func TestEnhancementTargetLearningCancelledBatchCannotPartiallyPublish(t *testing.T) {
	_, l, lease, q, _, clock := enhancementLearningFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	clock.Add(10)
	now := clock.Load()
	w := &enhancementLearningTestWitness{lease: lease, current: true, facts: RuntimeEnhancementTargetOutcome{Query: q, CandidateIdentity: q.Candidates[1].Identity, AttemptID: "native:cancel-final", Kind: "adapter_return", StartedAtUnixMS: now - 5, ObservedAtUnixMS: now}}
	calls := 0
	w.onCurrent = func() {
		calls++
		if calls == 2 {
			cancel()
		}
	}
	result, err := l.Ingest(ctx, []RuntimeEnhancementTargetOutcomeWitness{w})
	if err == nil || result.Accepted != 0 || l.private.cache.view.Load() != nil {
		t.Fatal("cancelled batch published staged facts", result, err)
	}
}

func TestEnhancementTargetLearningPostPersistWitnessRevocationPreservesPriorSameKeyAuthority(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, learner, lease, query, reader, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	enhancementLearningIngest(t, learner, lease, query, clock, "native:same-key-A", query.Candidates[1].Identity, "two_way", "")
	now := clock.Add(10)
	key, valid := learner.private.key(lease, query, now)
	prior, found := learner.private.cache.view.Load().entries[key]
	priorRaw := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	priorBinding, priorSource := lease.Binding(), reader.capture
	priorConfig := runtimeConfigForMutationTest(t, svc, priorBinding.ProfileID)
	health, usable := learner.Read(lease, query, now)
	if !valid || !found || !prior.nativeAuthenticated || !usable {
		t.Fatal("accepted original same-key A did not establish authenticated health")
	}
	prepared, err := routing.PrepareScopedNativeRank(learner.private.profile, learner.private.generation, learner.private.collection.Planning().Behavior, query.Candidates)
	if err != nil {
		t.Fatal(err)
	}
	input := routing.ScopedNativeRankInput{NowUnixMS: now, ValidUntilUnixMS: lease.Binding().ValidUntilUnixMS,
		Network: learner.private.network, MatchKey: routing.RouteMatchKey{Kind: "MATCH"}, Health: health.Health,
		HealthObservedAtUnixMS: health.ObservedAtUnixMS, HealthValidUntilUnixMS: health.ValidUntilUnixMS}
	priorRank, err := prepared.Rank(input)
	if err != nil || len(priorRank.OrderedCandidateIdentities) == 0 {
		t.Fatal("original authenticated A did not reach production next Rank", priorRank, err)
	}
	facts := enhancementNonFlowSettlementFacts(lease, query, now, "native:same-key-B-postpersist")
	witness := &enhancementNonFlowSettlementWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}}
	postPersistObserved := false
	witness.onCurrent = func() {
		if events, adoptions := enhancementNonFlowRetainedCounts(store, facts.AttemptID); events == 1 && adoptions == 1 {
			postPersistObserved = true
			witness.current = false // Withdraw only this original B after its actual SQLite retention.
		}
	}
	result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness})
	events, adoptions := enhancementNonFlowRetainedCounts(store, facts.AttemptID)
	if !postPersistObserved || err != ErrRuntimeEnhancementTargetLearning || result.Accepted != 0 || events != 1 || adoptions != 1 || witness.acknowledgements != 0 || store.durabilityUncertain {
		t.Fatal("same-key withdrawn B lost raw facts or gained ACK/authority", result, err, events, adoptions, witness.acknowledgements)
	}
	if !lease.Current() || !learner.Current() || !reflect.DeepEqual(priorBinding, lease.Binding()) || !reflect.DeepEqual(priorSource, reader.capture) ||
		priorConfig.ConfigurationRevision != runtimeConfigForMutationTest(t, svc, priorBinding.ProfileID).ConfigurationRevision {
		t.Fatal("only B witness withdrawal changed live permission/source/configuration")
	}
	for _, before := range priorRaw.Entries[0].Snapshot.Records {
		kept := false
		for _, entry := range store.state.RuntimeScopedTargetCache.Entries {
			if entry.Key == key {
				for _, record := range entry.Snapshot.Records {
					kept = kept || reflect.DeepEqual(before, record)
				}
			}
		}
		if !kept {
			t.Fatal("withdrawn same-key B changed original A durable raw timestamps/history")
		}
	}
	view := learner.private.cache.view.Load()
	if view == nil {
		t.Fatal("lost published view")
	}
	retained := view.entries[key]
	if retained.history == nil || retained.rawAdoptions == nil ||
		!reflect.DeepEqual(retained.stored(key), store.state.RuntimeScopedTargetCache.Entries[0]) {
		t.Fatal("unconfirmed B must survive as the exact durable diagnostic on the next unrelated write")
	}
	// The complete private projection remains bit-for-bit A, including
	// its original observation clock and last successful use.
	retained.history, retained.rawAdoptions = nil, nil
	if !reflect.DeepEqual(prior, retained) {
		t.Fatal("withdrawn same-key B erased or renewed original A private authenticated entry/adoptions")
	}
	current, usable := learner.Read(lease, query, now)
	if !usable || !reflect.DeepEqual(health, current) {
		t.Fatal("withdrawn same-key B replaced original A current read with new B raw evidence", current)
	}
	input.Health, input.HealthObservedAtUnixMS, input.HealthValidUntilUnixMS = current.Health, current.ObservedAtUnixMS, current.ValidUntilUnixMS
	nextRank, err := prepared.Rank(input)
	if err != nil || !reflect.DeepEqual(priorRank, nextRank) {
		t.Fatal("withdrawn same-key B changed previously authenticated next Rank", nextRank, err)
	}
}

func TestEnhancementTargetLearningPostPersistWithdrawalCannotOverwriteInterveningInertView(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, learner, lease, query, _, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	enhancementLearningIngest(t, learner, lease, query, clock, "native:CAS-A", query.Candidates[1].Identity, "two_way", "")
	now := clock.Add(10)
	key, valid := learner.private.key(lease, query, now)
	if _, usable := learner.Read(lease, query, now); !valid || !usable {
		t.Fatal("original A did not establish current authenticated health")
	}
	previous := learner.private.cache.view.Load()
	facts := enhancementNonFlowSettlementFacts(lease, query, now, "native:CAS-B-postpersist")
	witness := &enhancementNonFlowSettlementWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: facts}}
	var intervening *runtimeEnhancementTargetLearningView
	witness.onCurrent = func() {
		if events, adoptions := enhancementNonFlowRetainedCounts(store, facts.AttemptID); intervening == nil && events == 1 && adoptions == 1 {
			// Publish the existing production raw-to-inert constructor only
			// after B is actually retained, as a competing global withdrawal.
			intervening = newRuntimeEnhancementTargetLearningStore(store.state.RuntimeScopedTargetCache).view.Load()
			learner.private.cache.view.Store(intervening)
			witness.current = false
		}
	}
	result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness})
	events, adoptions := enhancementNonFlowRetainedCounts(store, facts.AttemptID)
	if intervening == nil || intervening == previous || err != ErrRuntimeEnhancementTargetLearning || result.Accepted != 0 ||
		events != 1 || adoptions != 1 || witness.acknowledgements != 0 || store.durabilityUncertain {
		t.Fatal("actual post-persist competing withdrawal lost raw B or gained ACK", result, err, events, adoptions)
	}
	if learner.private.cache.view.Load() != intervening {
		t.Fatal("failed final B fence overwrote intervening inert view with prior A authority")
	}
	entry, found := intervening.entries[key]
	if !found || entry.nativeAuthenticated || entry.transferAuthenticated || !lease.Current() || !learner.Current() {
		t.Fatal("inert view became authenticated or independent source was changed")
	}
	if _, usable := learner.Read(lease, query, now); usable {
		t.Fatal("original A was resurrected through failed final B CAS")
	}
	rawA := 0
	for _, entry := range store.state.RuntimeScopedTargetCache.Entries {
		for _, record := range entry.Snapshot.Records {
			for _, event := range record.Events {
				if event.AttemptID == "native:CAS-A" {
					rawA++
				}
			}
		}
	}
	if rawA != 1 {
		t.Fatal("competing inert withdrawal erased original A raw diagnostics", rawA)
	}
}

func TestEnhancementTargetLearningPostPersistWitnessRevocationPreservesOtherTargetAuthority(t *testing.T) {
	store, err := newFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, learner, lease, queryA, _, clock := enhancementLearningFixtureWithStore(t, store)
	t.Cleanup(func() { _ = svc.Close() })
	enhancementLearningIngest(t, learner, lease, queryA, clock, "native:isolation-A", queryA.Candidates[1].Identity, "two_way", "")

	now := clock.Add(10)
	keyA, valid := learner.private.key(lease, queryA, now)
	if !valid {
		t.Fatal("independently authorized A key missing")
	}
	priorA, found := learner.private.cache.view.Load().entries[keyA]
	priorRaw := cloneRuntimeEnhancementTargetCacheState(store.state.RuntimeScopedTargetCache)
	priorBinding := lease.Binding()
	priorHealth, usable := learner.Read(lease, queryA, now)
	if !found || !priorA.nativeAuthenticated || !usable {
		t.Fatal("actual accepted A witness did not establish private reusable health")
	}

	queryB := queryA
	queryB.Target.Identity.Value = "postpersist-b.example"
	keyB, valid := learner.private.key(lease, queryB, now)
	if !valid || keyB == keyA {
		t.Fatal("independently authorized B target was not isolated from A")
	}
	facts := enhancementNonFlowSettlementFacts(lease, queryB, now, "native:isolation-B-postpersist")
	witness := &enhancementNonFlowSettlementWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{
		lease: lease, current: true, facts: facts,
	}}
	postPersistObserved := false
	witness.onCurrent = func() {
		// Before persistence, B's unique raw event/adoption do not exist. The
		// first original Current after successful SQLite persistence sees both.
		// No sleep, call-count oracle or production persistence hook is needed.
		events, adoptions := enhancementNonFlowRetainedCounts(store, facts.AttemptID)
		if events == 1 && adoptions == 1 {
			postPersistObserved = true
			witness.current = false
		}
	}
	result, err := learner.Ingest(context.Background(), []RuntimeEnhancementTargetOutcomeWitness{witness})
	events, adoptions := enhancementNonFlowRetainedCounts(store, facts.AttemptID)
	if !postPersistObserved || err != ErrRuntimeEnhancementTargetLearning || result.Accepted != 0 ||
		events != 1 || adoptions != 1 || witness.acknowledgements != 0 || store.durabilityUncertain {
		t.Fatal("post-persist B withdrawal did not retain exact raw facts without authority or ACK", result, err, events, adoptions, witness.acknowledgements)
	}
	if !lease.Current() || !learner.Current() || !reflect.DeepEqual(priorBinding, lease.Binding()) {
		t.Fatal("target-local witness withdrawal changed independent live permission/source")
	}
	view := learner.private.cache.view.Load()
	if view == nil {
		t.Fatal("target-local withdrawal erased the diagnostic view")
	}
	entryB, found := view.entries[keyB]
	if !found || entryB.nativeAuthenticated || entryB.transferAuthenticated {
		t.Fatal("durable withdrawn B facts minted private health or transfer custody")
	}
	if _, usable := learner.Read(lease, queryB, now); usable {
		t.Fatal("withdrawn B witness minted reusable target health")
	}
	for _, before := range priorRaw.Entries {
		if before.Key != keyA {
			continue
		}
		found = false
		for _, after := range store.state.RuntimeScopedTargetCache.Entries {
			if after.Key == keyA {
				found = true
				if !reflect.DeepEqual(before, after) {
					t.Fatal("unrelated A raw history/source/candidates changed")
				}
			}
		}
		if !found {
			t.Fatal("unrelated A raw history disappeared")
		}
	}
	currentA, found := view.entries[keyA]
	if !found || !reflect.DeepEqual(priorA, currentA) {
		t.Fatal("post-persist B withdrawal changed unrelated A private entry")
	}
	health, usable := learner.Read(lease, queryA, now)
	if !usable || !reflect.DeepEqual(priorHealth, health) {
		t.Fatal("post-persist B withdrawal lost unrelated A authenticated health")
	}
}

func TestGrantRecordedTCPStallFallbackRequiresExactRetainedFailureAndAlternate(t *testing.T) {
	_, learner, lease, q, _, clock := enhancementLearningFixture(t)
	a, b := q.Candidates[0].Identity, q.Candidates[1].Identity
	q.OriginalCandidateIdentity = a
	enhancementLearningIngest(t, learner, lease, q, clock, "alternate", b, "two_way", "")
	for _, id := range []string{"stall1", "stall2"} {
		flow := scopedTransferOpened(t, learner, lease, q, clock, id, a, nil)
		facts := scopedTerminalFacts(flow, 5*time.Second)
		facts.UploadBytes = 392
		facts.Windows[0].UploadEndBytes, facts.Windows[0].DownloadEndBytes = 392, 0
		clock.Store(facts.ObservedAtUnixMS)
		w := &testResponseTimeoutWitness{&enhancementLearningTestWitness{lease: lease, current: true, facts: facts}, 5 * time.Second, true}
		got, err := learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
		if err != nil || got.Accepted != 1 {
			t.Fatal(got, err)
		}
	}
	if !learner.RecordedTCPStallFallback(lease, q, a, "stall2", clock.Load()) {
		h, _ := learner.Read(lease, q, clock.Load())
		t.Fatalf("missing latest failure with alternate %v", h.Health)
	}
	for _, which := range [][2]string{{a, "stall1"}, {a, "stall2:1"}, {a, "other"}, {b, "stall2"}} {
		if learner.RecordedTCPStallFallback(lease, q, which[0], which[1], clock.Load()) {
			t.Fatal("unrelated or superseded stall accepted", which)
		}
	}
}
