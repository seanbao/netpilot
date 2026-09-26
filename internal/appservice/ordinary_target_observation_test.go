package appservice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// Trusted private composition test ports with real public Profile/prepare and
// SQLite storage. No hand-seeded grant/lease, Native socket or device proof.
type ordinaryObservationTestWitness struct {
	source      RuntimeOrdinaryTargetObservationSource
	facts       RuntimeOrdinaryTargetObservationFacts
	live        bool
	reads       int
	changeAfter int
}

func TestOrdinaryTargetObservationPublicClearJournalAtomicRetryReplayQueryAndReopen(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, w, now := newOrdinaryObservationFixture(t, store)
	got, err := svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{w}, time.UnixMilli(now))
	if err != nil || got.AcceptedCount != 1 {
		t.Fatal(got, err)
	}
	target, _ := runtimeTargetDescriptor(w.facts.Event)
	page, err := svc.ListRuntimeTargetEvidencePage(t.Context(), RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{ProfileID: w.source.Profile.ID, Target: &target.Identity}}, time.UnixMilli(now+1))
	if err != nil || len(page.Items) != 1 {
		t.Fatal(page, err)
	}
	payload := clearRuntimeTargetMutationPayload{ObservationOnly: true, ProfileID: w.source.Profile.ID, ExpectedConfigurationRevision: page.ConfigurationRevision,
		ExpectedObservationSourceSHA256: page.Items[0].ObservationSourceSHA256, ExpectedStateVersion: &runtimeTargetMutationStateVersion{Generation: page.SourceStateVersion.Generation, Lineage: page.SourceStateVersion.Lineage},
		Target: runtimeTargetMutationIdentity{Family: string(target.Identity.Family), Kind: string(target.Identity.Kind), Port: target.Identity.Port, Protocol: string(target.Identity.Protocol), Value: target.Identity.Value}}
	command := mutationRequestForTest(t, time.UnixMilli(now+2), 996901, CoreMutationClearRuntimeTargetEvidence, payload)
	original := cloneRuntimeTargetLearning(store.state.RuntimeTargetLearning)
	db := store.coreState.history.db
	if _, err := db.Exec(`CREATE TRIGGER fail_ordinary_clear_terminal BEFORE INSERT ON core_mutation_journal WHEN NEW.state='committed' AND NEW.operation='clear_runtime_target_evidence' BEGIN SELECT RAISE(ABORT,'ordinary terminal abort'); END`); err != nil {
		t.Fatal(err)
	}
	out, err := svc.executeCoreMutationAt(t.Context(), command, time.UnixMilli(now+2))
	if err != nil || out.State != MutationStateReserved || out.ErrorCode != "persistence_failed" || out.TargetClear != nil || !reflect.DeepEqual(original, store.state.RuntimeTargetLearning) {
		t.Fatal("failed terminal clear published ordinary deletion/receipt", out, err)
	}
	if _, err := db.Exec("DROP TRIGGER fail_ordinary_clear_terminal"); err != nil {
		t.Fatal(err)
	}
	out, err = svc.executeCoreMutationAt(t.Context(), command, time.UnixMilli(now+3))
	if err != nil || out.State != MutationStateCommitted || out.TargetClear == nil || !out.TargetClear.ObservationOnly || out.TargetClear.TargetEpoch != 0 || out.TargetClear.ScopeEpoch != 0 || out.TargetClear.AppliesToNewConnections ||
		out.TargetClear.ObservationSourceSHA256 != ordinaryObservationSubject(store.state.RuntimeTargetLearning, w.source.Profile.ID, &target.Identity) || len(store.state.RuntimeTargetLearning.RecentEvents) != 0 {
		t.Fatal("public ordinary clear did not commit exact diagnostic-only receipt", out, err)
	}
	after := cloneRuntimeTargetLearning(store.state.RuntimeTargetLearning)
	replay, err := svc.executeCoreMutationAt(t.Context(), command, time.UnixMilli(now+4))
	if err != nil || !replay.Replayed || !reflect.DeepEqual(out.TargetClear, replay.TargetClear) || !reflect.DeepEqual(after, store.state.RuntimeTargetLearning) {
		t.Fatal("immutable ordinary clear replay changed history/receipt", replay, err)
	}
	query, err := svc.QueryCoreMutation(t.Context(), CoreMutationQueryRequest{LogicalID: command.LogicalID})
	if err != nil || query.State != MutationStateCommitted || !reflect.DeepEqual(out.TargetClear, query.TargetClear) {
		t.Fatal("public query lost typed ordinary clear", query, err)
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	loaded, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	fresh := newServiceWithStore(loaded)
	t.Cleanup(func() { _ = fresh.Close() })
	query, err = fresh.QueryCoreMutation(t.Context(), CoreMutationQueryRequest{LogicalID: command.LogicalID})
	if err != nil || !reflect.DeepEqual(out.TargetClear, query.TargetClear) || !reflect.DeepEqual(after, loaded.state.RuntimeTargetLearning) || len(loaded.runtimeArtifactIssued) != 0 {
		t.Fatal("SQLite restore changed terminal receipt or revived source", query, err)
	}
	// New command must not borrow an old source/state CAS or combine ordinary
	// and executable epochs, even if the public target names are unchanged.
	for _, bad := range []clearRuntimeTargetMutationPayload{
		payload,
		{ObservationOnly: true, ProfileID: payload.ProfileID, ExpectedConfigurationRevision: payload.ExpectedConfigurationRevision, ExpectedObservationSourceSHA256: payload.ExpectedObservationSourceSHA256, ExpectedStateVersion: payload.ExpectedStateVersion, ExpectedTargetEpoch: 1, Target: payload.Target},
		{ProfileID: payload.ProfileID, ExpectedConfigurationRevision: payload.ExpectedConfigurationRevision, ExpectedObservationSourceSHA256: payload.ExpectedObservationSourceSHA256, Target: payload.Target},
	} {
		if bad.ExpectedTargetEpoch != 0 || !bad.ObservationOnly {
			if validateClearRuntimeTargetMutation(bad) == nil {
				t.Fatal("mixed epochs/source clear payload validated")
			}
			continue
		}
		stale := mutationRequestForTest(t, time.UnixMilli(now+5), 996902, CoreMutationClearRuntimeTargetEvidence, bad)
		staleOut, err := fresh.executeCoreMutationAt(t.Context(), stale, time.UnixMilli(now+5))
		if err != nil || staleOut.State != MutationStateRejectedTerminal || !reflect.DeepEqual(after, loaded.state.RuntimeTargetLearning) {
			t.Fatal("old clear CAS deleted/recreated history", staleOut, err)
		}
	}
}

func TestOrdinaryTargetObservationNearCapacityEvictedDuplicateIsNotAcknowledged(t *testing.T) {
	svc, w, now := newOrdinaryObservationFixture(t, nil)
	var initial []RuntimeOrdinaryTargetObservationWitness
	var oldest *ordinaryObservationTestWitness
	for i := 0; i < 256; i++ {
		copy := &ordinaryObservationTestWitness{source: w.source, facts: cloneOrdinaryFacts(w.facts), live: true}
		copy.facts.Event.AttemptID = fmt.Sprintf("native-capacity:%03d", i)
		initial = append(initial, copy)
		if i == 0 {
			oldest = copy
		}
	}
	got, err := svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), initial, time.UnixMilli(now))
	if err != nil || got.AcceptedCount != 256 {
		t.Fatal("public history capacity control", got, err)
	}
	batch := []RuntimeOrdinaryTargetObservationWitness{oldest}
	for i := 0; i < 128; i++ {
		copy := &ordinaryObservationTestWitness{source: w.source, facts: cloneOrdinaryFacts(w.facts), live: true}
		copy.facts.Event.AttemptID = fmt.Sprintf("native-new:%03d", i)
		batch = append(batch, copy)
	}
	got, err = svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), batch, time.UnixMilli(now+1))
	if err != nil || got.AcceptedCount != 128 || got.DuplicateCount != 0 || got.IgnoredCount != 1 || len(got.Receipts) != 129 || got.Receipts[0].Disposition != "ignored" || got.Receipts[0].ReasonCode != "ordinary_history_retention_lost" || len(svc.stateStore().state.RuntimeTargetLearning.RecentEvents) != 256 {
		t.Fatal("evicted duplicate counted as durable ACK or history cap increased", got, err)
	}
	for _, event := range svc.stateStore().state.RuntimeTargetLearning.RecentEvents {
		if event.AttemptID == oldest.facts.Event.AttemptID {
			t.Fatal("nearcap counterfactual did not evict old exact row")
		}
	}
}

func TestOrdinaryTargetObservationSubMillisecondClearNeverReintroducesExactRemovedRow(t *testing.T) {
	for _, journal := range []bool{false, true} {
		t.Run(map[bool]string{false: "direct-millisecond-clock", true: "public-journal-exact-nanosecond"}[journal], func(t *testing.T) {
			svc, w, now := newOrdinaryObservationFixture(t, nil)
			// All three original Native timestamps fall in the same millisecond.
			w.facts.Event.StartedUnixNS = now*1000000 + 750001
			w.facts.Event.EndedUnixNS = now*1000000 + 850001
			w.facts.Event.ObservedUnixNS = now*1000000 + 900001
			w.facts.Event.ElapsedNS = 100000
			got, err := svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{w}, time.UnixMilli(now))
			if err != nil || got.AcceptedCount != 1 {
				t.Fatal(got, err)
			}
			target, _ := runtimeTargetDescriptor(w.facts.Event)
			page, err := svc.ListRuntimeTargetEvidencePage(t.Context(), RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{ProfileID: w.source.Profile.ID, Target: &target.Identity}}, time.UnixMilli(now))
			if err != nil || len(page.Items) != 1 {
				t.Fatal(page, err)
			}
			if journal {
				payload := clearRuntimeTargetMutationPayload{ObservationOnly: true, ProfileID: page.ProfileID, ExpectedConfigurationRevision: page.ConfigurationRevision, ExpectedObservationSourceSHA256: page.Items[0].ObservationSourceSHA256,
					ExpectedStateVersion: &runtimeTargetMutationStateVersion{Generation: page.SourceStateVersion.Generation, Lineage: page.SourceStateVersion.Lineage}, Target: runtimeTargetMutationIdentity{Family: string(target.Identity.Family), Kind: string(target.Identity.Kind), Port: target.Identity.Port, Protocol: string(target.Identity.Protocol), Value: target.Identity.Value}}
				command := mutationRequestForTest(t, time.UnixMilli(now), 996903, CoreMutationClearRuntimeTargetEvidence, payload)
				out := executeMutationForTest(t, svc, command, time.Unix(0, now*1000000+950001))
				if out.State != MutationStateCommitted || out.TargetClear == nil || !out.TargetClear.ObservationOnly {
					t.Fatal("public sub-ms clear did not commit", out)
				}
			} else {
				_, err := svc.ClearRuntimeTargetEvidence(t.Context(), RuntimeTargetClearRequest{ObservationOnly: true, ProfileID: page.ProfileID, ExpectedConfigurationRevision: page.ConfigurationRevision, ExpectedStateVersion: page.SourceStateVersion,
					ExpectedObservationSourceSHA256: page.Items[0].ObservationSourceSHA256, Target: target.Identity, NowUnixMS: now})
				if err != nil {
					t.Fatal(err)
				}
			}
			before := cloneRuntimeTargetLearning(svc.stateStore().state.RuntimeTargetLearning)
			version := svc.stateStore().versionLocked()
			got, err = svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{w}, time.UnixMilli(now))
			if err != nil || got.AcceptedCount != 0 || got.RejectedCount != 1 || got.Receipts[0].ReasonCode != "ordinary_history_cleared" || svc.stateStore().versionLocked() != version || !reflect.DeepEqual(before, svc.stateStore().state.RuntimeTargetLearning) {
				t.Fatal("same-ms original observation crossed committed clear", got, err)
			}
		})
	}
}

func (w *ordinaryObservationTestWitness) CheckCurrent() error {
	if !w.live {
		return ErrRuntimeOrdinaryTargetObservation
	}
	return nil
}
func (w *ordinaryObservationTestWitness) Source() RuntimeOrdinaryTargetObservationSource {
	w.reads++
	source := w.source
	if w.changeAfter != 0 && w.reads > w.changeAfter {
		source.Publication.OwnerEpoch = "another-owner"
	}
	return source
}
func (w *ordinaryObservationTestWitness) Facts() RuntimeOrdinaryTargetObservationFacts {
	return cloneOrdinaryFacts(w.facts)
}

func TestOrdinarySourceProjectionCacheVerifiesEachExactPublicationOnce(t *testing.T) {
	svc, w, now := newOrdinaryObservationFixture(t, nil)
	store := svc.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	cache := make(ordinarySourceConfigCache)
	projections := 0
	verify := func(source RuntimeOrdinaryTargetObservationSource) bool {
		projections++
		return ordinarySourceConfigMatchesLocked(store, source, now)
	}
	for i := range 128 {
		source := w.source
		source.DNSContextID = fmt.Sprintf("native-dns:%d", i)
		if !cache.accepts(source, now, verify) {
			t.Fatalf("row %d lost an issued configuration", i)
		}
	}
	if projections != 1 {
		t.Fatalf("projected configuration %d times for 128 rows", projections)
	}
	expired := w.source
	expired.ValidUntilUnixMS = now
	if cache.accepts(expired, now, verify) || projections != 1 {
		t.Fatalf("cache bypassed exact expiry: %d projections", projections)
	}
	differentHash := "sha256:" + strings.Repeat("d", 64)
	for _, change := range []struct {
		mutate func(*RuntimeOrdinaryTargetObservationSource)
		want   bool
	}{
		{func(s *RuntimeOrdinaryTargetObservationSource) { s.Profile.ID += "-unissued" }, false},
		{func(s *RuntimeOrdinaryTargetObservationSource) { s.Profile.ContentSHA256 = differentHash }, false},
		{func(s *RuntimeOrdinaryTargetObservationSource) { s.ConfigurationRevision = differentHash }, false},
		{func(s *RuntimeOrdinaryTargetObservationSource) { s.Publication.ArtifactSHA256 = differentHash }, false},
		{func(s *RuntimeOrdinaryTargetObservationSource) { s.Publication.OwnerEpoch += "-next" }, true},
		{func(s *RuntimeOrdinaryTargetObservationSource) { s.Publication.NativeEpoch++ }, true},
		{func(s *RuntimeOrdinaryTargetObservationSource) { s.Publication.RuleRevision = differentHash }, true},
		{func(s *RuntimeOrdinaryTargetObservationSource) { s.Publication.ProxyRevision = differentHash }, true},
	} {
		source := w.source
		change.mutate(&source)
		before := projections
		for range 2 {
			if accepted := cache.accepts(source, now, verify); accepted != change.want {
				t.Fatalf("configuration %v accepted=%t, want %t", source, accepted, change.want)
			}
		}
		if projections != before+1 {
			t.Fatalf("exact publication lookup projected %d times", projections-before)
		}
	}
}

func TestOrdinaryTargetObservationMixedBatchPreservesExactReceipts(t *testing.T) {
	svc, valid, now := newOrdinaryObservationFixture(t, nil)
	expired, badNetwork, wrongConfig, wrongFacts, conflict, retired, other := *valid, *valid, *valid, *valid, *valid, *valid, *valid
	expired.source.ValidUntilUnixMS = now
	badNetwork.source.NetworkContext.DNSEpoch = 0
	wrongConfig.source.Publication.ArtifactSHA256 = "sha256:" + strings.Repeat("d", 64)
	wrongFacts.facts.Event.OwnerEpoch = "unbound-owner"
	conflict.facts.SentBytes++
	retired.live = false
	other.source.DNSContextID = "other-original-dns"
	other.facts.Event.AttemptID = "original-native:2"

	type row struct {
		witness     *ordinaryObservationTestWitness
		disposition string
		reason      string
	}
	rows := []row{
		{&wrongConfig, "rejected", "ordinary_source_unavailable"},
		{valid, "accepted", "ordinary_native_history_only"},
		{&expired, "rejected", "ordinary_source_unavailable"},
		{&badNetwork, "rejected", "ordinary_source_unavailable"},
		{&wrongFacts, "rejected", "ordinary_source_unavailable"},
		{&retired, "rejected", "ordinary_source_unavailable"},
		{&other, "accepted", "ordinary_native_history_only"},
		{&conflict, "rejected", "conflicting_duplicate"},
		{valid, "duplicate", "ordinary_already_recorded"},
	}
	var witnesses []RuntimeOrdinaryTargetObservationWitness
	for _, row := range rows {
		witnesses = append(witnesses, row.witness)
	}
	got, err := svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), witnesses, time.UnixMilli(now))
	if err != nil || got.AcceptedCount != 2 || got.RejectedCount != 6 || got.DuplicateCount != 1 ||
		got.ConfigurationRevision != valid.source.ConfigurationRevision || len(got.Receipts) != len(rows) {
		t.Fatalf("mixed report: %+v, %v", got, err)
	}
	for i, want := range rows {
		receipt := got.Receipts[i]
		if receipt.Disposition != want.disposition || receipt.ReasonCode != want.reason || receipt.AcceptedTargetEpoch != 0 {
			t.Errorf("receipt %d: %+v, want %s/%s", i, receipt, want.disposition, want.reason)
		}
		if want.witness.live && (receipt.AttemptID != want.witness.facts.Event.AttemptID || receipt.Stage != "settled") {
			t.Errorf("receipt %d lost attempt identity: %+v", i, receipt)
		}
	}
}

func BenchmarkOrdinarySourceProjection128Rows(b *testing.B) {
	content, err := os.ReadFile("../../fixtures/mihomo/basic.yaml")
	if err != nil {
		b.Fatal(err)
	}
	beforeMatch, match, _ := strings.Cut(string(content), "  - MATCH,SELECT")
	var yaml strings.Builder
	yaml.WriteString(beforeMatch)
	for i := range 600 {
		fmt.Fprintf(&yaml, "  - DOMAIN,site%d.example.invalid,SELECT\n", i)
	}
	yaml.WriteString("  - MATCH,SELECT" + match)
	store := newMemoryStore()
	svc := newServiceWithStore(store)
	b.Cleanup(func() { _ = svc.Close() })
	profile, err := svc.SaveProfile(b.Context(), model.ImportProfileRequest{SourceName: "ordinary.yaml", Content: yaml.String()})
	if err != nil {
		b.Fatal(err)
	}
	config, err := svc.RuntimeConfig(b.Context(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
	if err != nil {
		b.Fatal(err)
	}
	artifact, err := svc.PrepareTunnelArtifact(b.Context(), model.PrepareTunnelArtifactRequest{
		ProfileID: profile.ID, MinimumStateVersion: config.StateVersion, Target: model.TunnelArtifactTargetMihomo,
		HostExecutionCapability: testTunnelArtifactHostExecutionCapability(), SmartRouting: legacySmartRoutingForTunnelArtifactTest(),
	})
	if err != nil {
		b.Fatal(err)
	}
	now := time.Now().UnixMilli()
	source := RuntimeOrdinaryTargetObservationSource{
		Profile: routing.ProfileIdentity{ID: profile.ID, ContentSHA256: profile.ContentSHA256}, ConfigurationRevision: config.ConfigurationRevision,
		Publication: RuntimeCatalogPublication{OwnerEpoch: "original-owner", ArtifactSHA256: "sha256:" + artifact.ConfigHash, NativeEpoch: 2,
			RuleRevision: "sha256:" + strings.Repeat("a", 64), ProxyRevision: "sha256:" + strings.Repeat("b", 64)},
		NetworkContext: model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 3, Revision: 2, Transport: "wifi", IPv4Available: true, DNSEpoch: 1, RouteEpoch: 1},
		DNSContextID:   "native-dns", IssuedAtUnixMS: now - 10, ValidUntilUnixMS: now + 30_000,
	}
	for _, cached := range []bool{false, true} {
		name := "PerRow"
		if cached {
			name = "PerBatch"
		}
		b.Run(name, func(b *testing.B) {
			const rows = 128
			projections := 0
			verify := func(source RuntimeOrdinaryTargetObservationSource) bool {
				projections++
				return ordinarySourceConfigMatchesLocked(store, source, now)
			}
			store.mu.Lock()
			defer store.mu.Unlock()
			b.ReportAllocs()
			for b.Loop() {
				cache := make(ordinarySourceConfigCache)
				for range rows {
					if !cached {
						clear(cache)
					}
					if !cache.accepts(source, now, verify) {
						b.Fatal("issued configuration rejected")
					}
				}
			}
			b.ReportMetric(float64(projections)/float64(b.N), "projections/batch")
		})
	}
}

func newOrdinaryObservationFixture(t *testing.T, store *stateStore) (*Service, *ordinaryObservationTestWitness, int64) {
	t.Helper()
	if store == nil {
		store = newMemoryStore()
	}
	svc := newServiceWithStore(store)
	t.Cleanup(func() { _ = svc.Close() })
	profile := saveTunnelArtifactProfile(t, svc, readTunnelArtifactFixture(t))
	upsertRuntimePolicyForTest(t, svc, profile.ID, model.RuntimePolicy{Enabled: false, LogLevel: "info"})
	config := runtimeConfigForMutationTest(t, svc, profile.ID)
	if config.RuntimePolicy.Enabled || len(store.state.EnhancementGrants.Slots) != 0 {
		t.Fatal("fixture silently enabled routing or grants")
	}
	artifact := prepareTunnelArtifactForTest(t, svc, config.ProfileID, config.StateVersion)
	base := time.Now().UnixMilli()
	uid := uint32(10001)
	source := RuntimeOrdinaryTargetObservationSource{Profile: routing.ProfileIdentity{ID: profile.ID, ContentSHA256: profile.ContentSHA256}, ConfigurationRevision: config.ConfigurationRevision,
		Publication: RuntimeCatalogPublication{OwnerEpoch: "original-owner", ArtifactSHA256: "sha256:" + artifact.ConfigHash, NativeEpoch: 2,
			RuleRevision: "sha256:" + strings.Repeat("a", 64), ProxyRevision: "sha256:" + strings.Repeat("b", 64)},
		NetworkContext: model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 3, Revision: 2, Transport: "wifi", IPv4Available: true, IPv6Available: true, DNSEpoch: 1, RouteEpoch: 1},
		DNSContextID:   "original-native-dns", IssuedAtUnixMS: base - 10, ValidUntilUnixMS: base + 30000}
	event := RuntimeTargetEvent{SchemaVersion: 1, AttemptID: "original-native:1", Stage: "settled", OwnerEpoch: source.Publication.OwnerEpoch,
		NativeEpoch: source.Publication.NativeEpoch, RuleRevision: source.Publication.RuleRevision, ProxyRevision: source.Publication.ProxyRevision,
		RuleSpace: "main", RuleIndex: 0, RuleIndexKnown: true, RuleFingerprint: "sha256:" + strings.Repeat("c", 64),
		Host: "ordinary.example", HostSource: "explicit", HostConfidence: "observed", OriginalIP: "183.2.172.177", DestinationIP: "183.2.172.177", DestinationPort: 443,
		DNSValidUntilUnixMS: base + 100, Transport: "tcp", InboundType: "TUN", ResolutionKind: "concrete_rule", ResolutionMode: "rule",
		OriginalAdapter: "DIRECT", CandidateAdapter: "DIRECT", ActualAdapter: "DIRECT", AdapterChain: []string{"DIRECT"},
		StartedUnixNS: base * 1_000_000, EndedUnixNS: (base + 5) * 1_000_000, ObservedUnixNS: (base + 6) * 1_000_000, ElapsedNS: 5_000_000,
		DialOutcome: "returned_connection", Disposition: "winner"}
	return svc, &ordinaryObservationTestWitness{source: source, facts: RuntimeOrdinaryTargetObservationFacts{Event: event, UID: &uid, InboundID: "actual-tun-inbound", SentBytes: 7, ReceivedBytes: 11}, live: true}, base + 7
}

func TestOrdinaryTargetObservationDisabledHistoryNeverCreatesExecution(t *testing.T) {
	svc, w, now := newOrdinaryObservationFixture(t, nil)
	store := svc.stateStore()
	before := cloneStateFile(store.state)
	got, err := svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{w}, time.UnixMilli(now))
	if err != nil || got.AcceptedCount != 1 || got.Receipts[0].AcceptedTargetEpoch != 0 || got.ScopeEpoch != 0 || got.ScopeIdentitySHA256 != "" {
		t.Fatal(got, err)
	}
	value := store.state.RuntimeTargetLearning
	if value == nil || !value.ObservationOnly || value.Snapshot != nil || len(value.ObservedBindings) != 0 || len(value.TransferDecisions) != 0 || len(store.runtimeTargetIssued) != 0 || len(store.runtimeCatalogIssued) != 0 ||
		!reflect.DeepEqual(before.EnhancementGrants, store.state.EnhancementGrants) || !reflect.DeepEqual(before.RuntimeScopedTargetCache, store.state.RuntimeScopedTargetCache) {
		t.Fatal("ordinary observation minted scope/grant/trial", value)
	}
	read, err := svc.ReadRuntimeTargetEvidence(t.Context(), RuntimeTargetReadRequest{ProfileID: w.source.Profile.ID, NowUnixMS: now})
	if err != nil || !read.ObservationOnly || read.Learning != nil || read.ScopeEpoch != 0 || len(read.RecentEvents) != 1 {
		t.Fatal(read, err)
	}
	meta := read.RecentEvents[0].OrdinaryObservation
	if meta == nil || meta.Source.IdentitySHA256 != ordinarySourceIdentity(w.source) || meta.DiagnosticUntilUnixMS != w.facts.Event.ObservedUnixNS/1_000_000+300000 || meta.Source.ValidUntilUnixMS != w.source.ValidUntilUnixMS {
		t.Fatal("original metadata/deadlines changed", meta)
	}
	read.RecentEvents[0].AdapterChain[0] = "caller-mutated"
	*meta.UID = 99
	if store.state.RuntimeTargetLearning.RecentEvents[0].AdapterChain[0] != "DIRECT" || *store.state.RuntimeTargetLearning.RecentEvents[0].OrdinaryObservation.UID != 10001 {
		t.Fatal("detached read mutated original history")
	}
	if _, err := svc.BuildTargetAwareRuntimeRoutePlanSnapshot(t.Context(), RuntimeTargetPlanRequest{ProfileID: w.source.Profile.ID, NetworkContext: &w.source.NetworkContext, ArtifactSHA256: w.source.Publication.ArtifactSHA256, NowUnixMS: now}); err == nil {
		t.Fatal("raw-only state issued a legacy executable learning scope")
	}
	if _, _, err := runtimeTemporaryTargetObservedPair(value, RuntimeTemporaryTargetRouteObservationRef{AttemptID: w.facts.Event.AttemptID, Stage: "settled"}, now); err == nil {
		t.Fatal("ordinary history became temporary authorization")
	}
	publicEvent := value.RecentEvents[0]
	_, err = svc.ReportRuntimeTargetEvidence(t.Context(), RuntimeTargetReportRequest{ProfileID: w.source.Profile.ID, NetworkContext: &w.source.NetworkContext, ArtifactSHA256: w.source.Publication.ArtifactSHA256, NowUnixMS: now, Events: []RuntimeTargetEvent{publicEvent}})
	if err == nil {
		t.Fatal("serialized public ordinary event entered old execution report")
	}
	version := store.versionLocked()
	got, err = svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{w}, time.UnixMilli(now+1))
	if err != nil || got.DuplicateCount != 1 || got.AcceptedCount != 0 || store.versionLocked() != version {
		t.Fatal("exact duplicate renewed history", got, err)
	}
	late, err := svc.ReadRuntimeTargetEvidence(t.Context(), RuntimeTargetReadRequest{ProfileID: w.source.Profile.ID, NowUnixMS: meta.DiagnosticUntilUnixMS})
	if err != nil || len(late.RecentEvents) != 0 || store.versionLocked() != version {
		t.Fatal("read extended diagnostic/native/DNS deadlines", late, err)
	}
}

func TestOrdinaryTargetObservationMixedLegacyCoexistenceAndSourceHistoryIsolation(t *testing.T) {
	svc, req, _, _ := runtimeCatalogTestFixture(t)
	plans := runtimeCatalogTestBuild(t, svc, req)
	store := svc.stateStore()
	config := runtimeConfigForMutationTest(t, svc, req.ProfileID)
	now := time.Now().UnixMilli()
	source := RuntimeOrdinaryTargetObservationSource{Profile: routing.ProfileIdentity{ID: config.ProfileID, ContentSHA256: config.Profile.ContentSHA256}, ConfigurationRevision: config.ConfigurationRevision,
		Publication: store.runtimeCatalogAccepted.Publication, NetworkContext: *req.NetworkContext, DNSContextID: "actual-original-dns", IssuedAtUnixMS: now - 10, ValidUntilUnixMS: now + 30000}
	event := RuntimeTargetEvent{SchemaVersion: 1, AttemptID: "mixed-native:1", Stage: "settled", OwnerEpoch: source.Publication.OwnerEpoch, NativeEpoch: source.Publication.NativeEpoch, RuleRevision: source.Publication.RuleRevision, ProxyRevision: source.Publication.ProxyRevision,
		RuleSpace: "main", RuleIndex: 1, RuleIndexKnown: true, RuleFingerprint: "sha256:" + strings.Repeat("c", 64), Host: "ordinary.example", HostSource: "explicit", HostConfidence: "observed", DestinationIP: "183.2.172.177", OriginalIP: "183.2.172.177", DestinationPort: 443,
		Transport: "tcp", InboundType: "TUN", ResolutionKind: "concrete_rule", ResolutionMode: "rule", OriginalAdapter: "DIRECT", CandidateAdapter: "DIRECT", ActualAdapter: "DIRECT", AdapterChain: []string{"DIRECT"},
		StartedUnixNS: now * 1000000, ObservedUnixNS: (now + 1) * 1000000, EndedUnixNS: (now + 1) * 1000000, DialOutcome: "returned_connection", Disposition: "winner"}
	w := &ordinaryObservationTestWitness{source: source, facts: RuntimeOrdinaryTargetObservationFacts{Event: event, InboundID: "actual-native-inbound"}, live: true}
	before := cloneRuntimeTargetLearning(store.state.RuntimeTargetLearning)
	got, err := svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{w}, time.UnixMilli(now+2))
	if err != nil || got.AcceptedCount != 1 {
		t.Fatal(got, err)
	}
	after := store.state.RuntimeTargetLearning
	if after.ObservationOnly || !reflect.DeepEqual(before.Snapshot, after.Snapshot) || !reflect.DeepEqual(before.ObservedBindings, after.ObservedBindings) || !reflect.DeepEqual(before.TransferDecisions, after.TransferDecisions) || !reflect.DeepEqual(before.TargetColdFloors, after.TargetColdFloors) {
		t.Fatal("ordinary append changed existing lease/snapshot/decision/quota")
	}
	target, _ := runtimeTargetDescriptor(event)
	page, err := svc.ListRuntimeTargetEvidencePage(t.Context(), RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{ProfileID: config.ProfileID, Target: &target.Identity}}, time.UnixMilli(now+2))
	if err != nil || page.ObservationOnly || len(page.Items) != 1 || !page.Items[0].ObservationOnly || page.Items[0].Lease.Epoch != 0 || page.Items[0].Observation != nil || page.Items[0].Record != nil {
		t.Fatal("mixed page hid/misattributed original raw-only row", page, err)
	}
	_, err = svc.ClearRuntimeTargetEvidence(t.Context(), RuntimeTargetClearRequest{ObservationOnly: true, ProfileID: config.ProfileID, Target: target.Identity,
		ExpectedConfigurationRevision: page.ConfigurationRevision, ExpectedStateVersion: page.SourceStateVersion, ExpectedObservationSourceSHA256: page.Items[0].ObservationSourceSHA256, NowUnixMS: now + 3})
	if err != nil || !reflect.DeepEqual(before.Snapshot, store.state.RuntimeTargetLearning.Snapshot) || !reflect.DeepEqual(before.TransferDecisions, store.state.RuntimeTargetLearning.TransferDecisions) {
		t.Fatal("ordinary clear erased unrelated legacy execution evidence", err)
	}
	// Unknown actual rule is retained as unknown, never assigned a fabricated
	// ordinal/fingerprint/target epoch. A new source keeps its original owner.
	w2 := &ordinaryObservationTestWitness{source: source, facts: cloneOrdinaryFacts(w.facts), live: true}
	w2.source.Publication.OwnerEpoch = "new-actual-owner"
	w2.facts.Event.OwnerEpoch = w2.source.Publication.OwnerEpoch
	w2.facts.Event.AttemptID = "new-native:1"
	w2.facts.Event.Host = "new-source.example"
	w2.facts.Event.RuleIndexKnown = false
	w2.facts.Event.RuleFingerprint = ""
	w2.facts.Event.ResolutionKind = "unmatched"
	w2.facts.Event.StartedUnixNS = (now + 4) * 1000000
	w2.facts.Event.ObservedUnixNS = (now + 5) * 1000000
	w2.facts.Event.EndedUnixNS = (now + 5) * 1000000
	got, err = svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{w2}, time.UnixMilli(now+6))
	if err != nil || got.AcceptedCount != 1 {
		t.Fatal("private current new-source unknown-rule history not admitted", got, err)
	}
	if store.state.RuntimeTargetLearning.RecentEvents[0].OrdinaryObservation.Source.Publication.OwnerEpoch != w2.source.Publication.OwnerEpoch || len(store.runtimeTargetIssued) != 0 || len(store.runtimeCatalogIssued) != 1 || plans.Catalog.IdentitySHA256 != req.CatalogIdentitySHA256 {
		t.Fatal("history rebound owner or issued new capabilities")
	}
}

func TestOrdinaryTargetObservationPrivateSourceMismatchDTOAndFinalGuard(t *testing.T) {
	for _, scenario := range []string{"nil", "typed-nil", "stale", "owner", "artifact", "config", "profile", "rule", "network", "expired", "DTO", "private-facet-changed"} {
		t.Run(scenario, func(t *testing.T) {
			svc, w, now := newOrdinaryObservationFixture(t, nil)
			var witness RuntimeOrdinaryTargetObservationWitness = w
			switch scenario {
			case "nil":
				witness = nil
			case "typed-nil":
				witness = (*ordinaryObservationTestWitness)(nil)
			case "stale":
				w.live = false
			case "owner":
				w.facts.Event.OwnerEpoch = "replacement-owner"
			case "artifact":
				w.source.Publication.ArtifactSHA256 = "sha256:" + strings.Repeat("e", 64)
			case "config":
				w.source.ConfigurationRevision = "sha256:" + strings.Repeat("e", 64)
			case "profile":
				w.source.Profile.ID = "caller-wanted-profile"
			case "rule":
				w.facts.Event.RuleRevision = "sha256:" + strings.Repeat("e", 64)
			case "network":
				w.source.NetworkContext.DNSEpoch = 0
			case "expired":
				w.source.ValidUntilUnixMS = now
			case "DTO":
				wire, _ := json.Marshal(w.facts)
				var literal RuntimeOrdinaryTargetObservationFacts
				if json.Unmarshal(wire, &literal) != nil {
					t.Fatal("test raw decode")
				}
				if _, ok := any(literal).(RuntimeOrdinaryTargetObservationWitness); ok {
					t.Fatal("DTO implements private source interface")
				}
				witness = nil
			case "private-facet-changed":
				w.changeAfter = 1
			}
			before := cloneStateFile(svc.stateStore().state)
			version := svc.stateStore().versionLocked()
			got, err := svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{witness}, time.UnixMilli(now))
			if scenario == "private-facet-changed" && !errors.Is(err, ErrRuntimeOrdinaryTargetObservation) {
				t.Fatalf("changed authenticated source must fail the final check: %v", err)
			}
			if got.AcceptedCount != 0 || svc.stateStore().versionLocked() != version || !reflect.DeepEqual(before, svc.stateStore().state) {
				t.Fatal("unverified source minted ordinary history", got, err)
			}
		})
	}
}

func TestOrdinaryTargetObservationUDPPrivateMatchedCountersAreHistoryNotSuccess(t *testing.T) {
	for _, scenario := range []string{"matched", "unmatched-claim", "association-only", "wrong-peer", "zero-reply"} {
		t.Run(scenario, func(t *testing.T) {
			svc, w, now := newOrdinaryObservationFixture(t, nil)
			w.facts.Event.Transport = "udp"
			w.facts.Event.DialOutcome = "returned_packet_conn"
			w.facts.Event.Disposition = "bidirectional_datagram"
			w.facts.MatchedDatagram = true
			w.facts.PeerIP = "183.2.172.177"
			w.facts.PeerPort = 443
			w.facts.SentBytes = math.MaxUint64
			w.facts.ReceivedBytes = math.MaxUint64 - 1
			switch scenario {
			case "unmatched-claim":
				w.facts.MatchedDatagram = false
			case "association-only":
				w.facts.MatchedDatagram = false
				w.facts.PeerIP = ""
				w.facts.PeerPort = 0
				w.facts.SentBytes = 0
				w.facts.ReceivedBytes = 0
				w.facts.Event.Disposition = "association_created"
			case "wrong-peer":
				w.facts.Event.Host = ""
				w.facts.Event.HostSource = "ip"
				w.facts.Event.HostConfidence = ""
				w.facts.Event.DNSValidUntilUnixMS = 0
				w.facts.PeerIP = "183.2.172.178"
			case "zero-reply":
				w.facts.ReceivedBytes = 0
			}
			got, err := svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{w}, time.UnixMilli(now))
			positive := scenario == "matched" || scenario == "association-only"
			if err != nil || positive && got.AcceptedCount != 1 || !positive && (got.AcceptedCount != 0 || got.RejectedCount != 1) {
				t.Fatal("UDP ordinary private match classification", got, err)
			}
			if positive {
				value := svc.stateStore().state.RuntimeTargetLearning
				if value.Snapshot != nil || len(value.TransferDecisions) != 0 || got.Receipts[0].AcceptedTargetEpoch != 0 {
					t.Fatal("UDP diagnostics became reachability/TLS/app/transfer")
				}
				meta := value.RecentEvents[0].OrdinaryObservation
				if scenario == "matched" && (meta.SentBytes != math.MaxUint64 || meta.ReceivedBytes != math.MaxUint64-1 || !meta.MatchedDatagram) {
					t.Fatal("unsigned matched facts lost", meta)
				}
			}
		})
	}
}

func TestOrdinaryTargetObservationSQLiteAbortRetryClearFrozenPagesAndReopen(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, w, now := newOrdinaryObservationFixture(t, store)
	db := store.coreState.history.db
	version := store.versionLocked()
	if _, err := db.Exec("CREATE TRIGGER fail_ordinary_observation BEFORE UPDATE ON core_business_state BEGIN SELECT RAISE(ABORT,'ordinary abort'); END"); err != nil {
		t.Fatal(err)
	}
	got, err := svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{w}, time.UnixMilli(now))
	if err == nil || got.AcceptedCount != 0 || store.versionLocked() != version || store.state.RuntimeTargetLearning != nil {
		t.Fatal("SQL abort published partial ordinary history", got, err)
	}
	if _, err := db.Exec("DROP TRIGGER fail_ordinary_observation"); err != nil {
		t.Fatal(err)
	}
	got, err = svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{w}, time.UnixMilli(now))
	if err != nil || got.AcceptedCount != 1 {
		t.Fatal("same original retry failed", got, err)
	}
	w2 := &ordinaryObservationTestWitness{source: w.source, facts: cloneOrdinaryFacts(w.facts), live: true}
	w2.facts.Event.AttemptID = "original-native:2"
	w2.facts.Event.Host = "another.example"
	w2.facts.Event.StartedUnixNS += 1000000
	w2.facts.Event.ObservedUnixNS += 1000000
	w2.facts.Event.EndedUnixNS += 1000000
	got, err = svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{w2}, time.UnixMilli(now+1))
	if err != nil || got.AcceptedCount != 1 {
		t.Fatal(got, err)
	}
	page, err := svc.ListRuntimeTargetEvidencePage(t.Context(), RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{ProfileID: w.source.Profile.ID, PageSize: 1}}, time.UnixMilli(now+2))
	if err != nil || !page.ObservationOnly || page.CurrentNetworkVerified || page.Scope != nil || page.ScopeStatus != "native_observation" || page.Complete || page.TotalRetainedItems != 2 {
		t.Fatal("raw-only frozen list lacks honest mode", page, err)
	}
	target, _ := runtimeTargetDescriptor(w.facts.Event)
	address := routing.TargetAddressFilter{Kind: routing.TargetDomain, Value: w2.facts.Event.Host}
	filtered, err := svc.ListRuntimeTargetEvidencePage(t.Context(), RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{
		ProfileID: w.source.Profile.ID, Address: &address,
	}}, time.UnixMilli(now+2))
	if err != nil || !filtered.Complete || len(filtered.Items) != 1 || !filtered.Items[0].ObservationOnly ||
		!address.Matches(filtered.Items[0].Lease.Target) || filtered.Items[0].RawEvent != nil {
		t.Fatal("address lookup did not return the matching raw summary", filtered, err)
	}
	detail, err := svc.ListRuntimeTargetEvidencePage(t.Context(), RuntimeTargetPageRequest{First: &RuntimeTargetPageFirst{ProfileID: w.source.Profile.ID, Target: &target.Identity}}, time.UnixMilli(now+2))
	if err != nil || len(detail.Items) != 1 || !detail.Items[0].ObservationOnly || detail.Items[0].Lease.Epoch != 0 || detail.Items[0].Observation != nil || detail.Items[0].Record != nil || detail.Items[0].RawEvent == nil {
		t.Fatal("raw detail faked target lease/health", detail, err)
	}
	clear := RuntimeTargetClearRequest{ObservationOnly: true, ProfileID: w.source.Profile.ID, ExpectedConfigurationRevision: detail.ConfigurationRevision,
		ExpectedObservationSourceSHA256: detail.Items[0].ObservationSourceSHA256, ExpectedStateVersion: detail.SourceStateVersion, Target: target.Identity, NowUnixMS: now + 3}
	cleared, err := svc.ClearRuntimeTargetEvidence(t.Context(), clear)
	if err != nil || !cleared.ObservationOnly || len(cleared.RecentEvents) != 1 {
		t.Fatal("explicit ordinary clear changed unrelated target", cleared, err)
	}
	next, err := svc.ListRuntimeTargetEvidencePage(t.Context(), RuntimeTargetPageRequest{PageToken: page.NextPageToken}, time.UnixMilli(now+4))
	if err != nil || next.SnapshotID != page.SnapshotID || next.SourceStateVersion != page.SourceStateVersion || next.TotalRetainedItems != 2 || !next.Items[0].ObservationOnly {
		t.Fatal("continuation refreshed cleared source", next, err)
	}
	if _, err := svc.ClearRuntimeTargetEvidence(t.Context(), clear); err == nil {
		t.Fatal("old subject/StateVersion clear replay crossed CAS")
	}
	got, err = svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{w}, time.UnixMilli(now+4))
	if err != nil || got.AcceptedCount != 0 || got.RejectedCount != 1 {
		t.Fatal("late original observation crossed clear barrier", got, err)
	}
	original := cloneRuntimeTargetLearning(store.state.RuntimeTargetLearning)
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	loaded, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	fresh := newServiceWithStore(loaded)
	t.Cleanup(func() { _ = fresh.Close() })
	read, err := fresh.ReadRuntimeTargetEvidence(context.Background(), RuntimeTargetReadRequest{ProfileID: w.source.Profile.ID, NowUnixMS: now + 5})
	if err != nil || !read.ObservationOnly || len(read.RecentEvents) != 1 || !reflect.DeepEqual(original, loaded.state.RuntimeTargetLearning) || len(loaded.runtimeArtifactIssued) != 0 || len(loaded.enhancementGrantCommitted) != 0 {
		t.Fatal("reopen lost inert history or revived private source", read, err)
	}
	got, err = fresh.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{w2}, time.UnixMilli(now+5))
	if err != nil || got.AcceptedCount != 0 || got.DuplicateCount != 0 || got.RejectedCount != 1 {
		t.Fatal("old witness/history restored compile/apply source custody", got, err)
	}
}

func TestOrdinaryTargetObservationHistoricalRuleAndConfigurationOriginFrozenAcrossEditAndReopen(t *testing.T) {
	for _, subscription := range []bool{false, true} {
		t.Run(fmt.Sprintf("subscription=%t", subscription), func(t *testing.T) {
			dir := t.TempDir()
			store, err := newFileStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			svc, w, now := newOrdinaryObservationFixture(t, store)
			originalName := store.state.Profiles[w.source.Profile.ID].Profile.SourceName
			remote := "https://example.com/private/feed?token=original-only-secret"
			if subscription {
				command := mutationRequestForTest(t, time.UnixMilli(now), 996920, CoreMutationUpdateProfileSubscription,
					model.UpdateProfileSubscriptionRequest{ProfileID: w.source.Profile.ID, ExpectedConfigurationRevision: w.source.ConfigurationRevision, URL: &remote})
				result := executeMutationForTest(t, svc, command, time.UnixMilli(now))
				if result.State != MutationStateCommitted {
					t.Fatal("set actual subscription", result)
				}
				content := []byte(readTunnelArtifactFixture(t) + "\n# actual subscription application\n")
				applyOrdinaryObservationYAMLForTest(t, svc, w.source.Profile.ID, content, lifecycleForTest(t, svc, w.source.Profile.ID).Subscription.URLSHA256, 996923, now)
				config := runtimeConfigForMutationTest(t, svc, w.source.Profile.ID)
				artifact := prepareTunnelArtifactForTest(t, svc, config.ProfileID, config.StateVersion)
				w.source.Profile.ContentSHA256 = config.Profile.ContentSHA256
				w.source.ConfigurationRevision = config.ConfigurationRevision
				w.source.Publication.ArtifactSHA256 = "sha256:" + artifact.ConfigHash
			}
			w.facts.Event.RuleType = "RuleSet"
			w.facts.Event.RuleProviderName = "original-provider"
			// The original producer has no provider content revision. A rule
			// catalogue revision must never be substituted for that fact.
			sourceIdentity := ordinarySourceIdentity(w.source)
			beforeGrants := cloneStateFile(store.state).EnhancementGrants
			got, err := svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{w}, time.UnixMilli(now))
			if err != nil || got.AcceptedCount != 1 {
				t.Fatal(got, err)
			}
			if !reflect.DeepEqual(beforeGrants, store.state.EnhancementGrants) {
				t.Fatal("diagnostic metadata admission changed grant authority")
			}
			original := cloneRuntimeTargetLearning(store.state.RuntimeTargetLearning)
			event := original.RecentEvents[0]
			meta := event.OrdinaryObservation
			if event.RuleType != "RuleSet" || event.RuleProviderName != "original-provider" || event.RuleProviderRevision != "" || meta.Source.IdentitySHA256 != sourceIdentity {
				t.Fatal("original Native fields or source identity changed", event)
			}
			if subscription {
				if meta.ConfigurationSourceKind != "subscription" || meta.ConfigurationSourceName != "" || meta.SubscriptionURLSHA256 != "sha256:"+sha256Hex([]byte(remote)) {
					t.Fatal("actual subscription was not frozen as a digest", meta)
				}
			} else if meta.ConfigurationSourceKind != "file" || meta.ConfigurationSourceName != originalName || meta.SubscriptionURLSHA256 != "" {
				t.Fatal("actual file source was not frozen", meta)
			}
			encoded, err := json.Marshal(original)
			if err != nil || strings.Contains(string(encoded), "original-only-secret") || strings.Contains(string(encoded), "https://") || strings.Contains(string(encoded), "/private/") {
				t.Fatal("history leaked subscription URL or token", err)
			}
			command := mutationRequestForTest(t, time.UnixMilli(now+1), 996921, CoreMutationRenameProfile,
				model.RenameProfileRequest{ProfileID: w.source.Profile.ID, SourceName: "renamed-after-observation.yaml", Owner: profileCatalogMutationOwnerForTest(t, svc, w.source.Profile.ID)})
			result := executeMutationForTest(t, svc, command, time.UnixMilli(now+1))
			if result.State != MutationStateCommitted {
				t.Fatal("rename actual profile", result)
			}
			if subscription {
				newRemote := "https://example.net/changed/feed?token=later-only-secret"
				current := runtimeConfigForMutationTest(t, svc, w.source.Profile.ID)
				change := mutationRequestForTest(t, time.UnixMilli(now+2), 996922, CoreMutationUpdateProfileSubscription,
					model.UpdateProfileSubscriptionRequest{ProfileID: w.source.Profile.ID, ExpectedConfigurationRevision: current.ConfigurationRevision, URL: &newRemote})
				if result := executeMutationForTest(t, svc, change, time.UnixMilli(now+2)); result.State != MutationStateCommitted {
					t.Fatal("change actual subscription", result)
				}
			}
			// Explicit configuration mutations may update the grant projection's
			// configuration fence; reading old diagnostics must not change it.
			beforeReadGrants := cloneStateFile(store.state).EnhancementGrants
			read, err := svc.ReadRuntimeTargetEvidence(t.Context(), RuntimeTargetReadRequest{ProfileID: w.source.Profile.ID, NowUnixMS: now + 3})
			if err != nil || !reflect.DeepEqual(read.RecentEvents, original.RecentEvents) || !reflect.DeepEqual(beforeReadGrants, store.state.EnhancementGrants) {
				t.Fatal("read rebound historical rule/origin or granted authority", read, err)
			}
			got, err = svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{w}, time.UnixMilli(now+4))
			if err != nil || got.RejectedCount != 1 || got.AcceptedCount != 0 || got.DuplicateCount != 0 {
				t.Fatal("historical metadata authorized an old config source", got, err)
			}
			if err := svc.Close(); err != nil {
				t.Fatal(err)
			}
			loaded, err := newFileStore(dir)
			if err != nil {
				t.Fatal(err)
			}
			fresh := newServiceWithStore(loaded)
			t.Cleanup(func() { _ = fresh.Close() })
			read, err = fresh.ReadRuntimeTargetEvidence(t.Context(), RuntimeTargetReadRequest{ProfileID: w.source.Profile.ID, NowUnixMS: now + 5})
			if err != nil || !reflect.DeepEqual(read.RecentEvents, original.RecentEvents) || len(loaded.runtimeArtifactIssued) != 0 || loaded.state.RuntimeTargetLearning.Snapshot != nil {
				t.Fatal("SQLite reopened history rebound origin or minted source", read, err)
			}
		})
	}
}

func applyOrdinaryObservationYAMLForTest(t *testing.T, svc *Service, profileID string, body []byte, subscriptionSHA string, nonce int, now int64) {
	t.Helper()
	when := time.UnixMilli(now)
	lease := stageLifecycleBody(t, svc, body, when, fmt.Sprintf("ordinary-subscription-%d", nonce))
	command := model.ProfileUpdateCommand{ProfileID: &profileID, ExpectedConfigurationRevision: lifecycleForTest(t, svc, profileID).ConfigurationRevision,
		Kind: model.ProfileUpdateYAML, ContentDescriptor: &lease.Descriptor, SubscriptionURLSHA256: subscriptionSHA}
	apply := mutationRequestForTest(t, when, nonce, CoreMutationApplyProfileUpdate, model.ApplyProfileUpdateRequest{Command: command})
	apply.ProfileContentLease = &lease
	if got := executeMutationForTest(t, svc, apply, when); got.State != MutationStateCommitted {
		t.Fatal("apply actual staged YAML", got)
	}
}

func TestOrdinaryTargetObservationLinkedURLIsNotCurrentContentOrigin(t *testing.T) {
	for _, scenario := range []string{"link-only", "manual-different-yaml", "restored-different-backup", "changed-url"} {
		t.Run(scenario, func(t *testing.T) {
			svc, w, now := newOrdinaryObservationFixture(t, nil)
			id := w.source.Profile.ID
			backup := currentBackupForTest(t, svc, id)
			remote := "https://example.com/private/feed?token=attached-only-secret"
			attach := mutationRequestForTest(t, time.UnixMilli(now), 996930, CoreMutationUpdateProfileSubscription,
				model.UpdateProfileSubscriptionRequest{ProfileID: id, ExpectedConfigurationRevision: w.source.ConfigurationRevision, URL: &remote})
			if got := executeMutationForTest(t, svc, attach, time.UnixMilli(now)); got.State != MutationStateCommitted {
				t.Fatal("attach actual URL", got)
			}
			if scenario != "link-only" {
				subscription := lifecycleForTest(t, svc, id).Subscription
				applyOrdinaryObservationYAMLForTest(t, svc, id, []byte(readTunnelArtifactFixture(t)+"\n# applied subscription body\n"), subscription.URLSHA256, 996931, now)
				applied := lifecycleForTest(t, svc, id).Subscription
				if applied.LastAppliedUnixSeconds <= 0 || applied.LastContentSHA256 == "" || applied.LastContentSHA256 != svc.stateStore().state.Profiles[id].ContentRef.ContentSHA256 {
					t.Fatal("test positive was not established by actual subscription apply", applied)
				}
			}
			switch scenario {
			case "manual-different-yaml":
				applyOrdinaryObservationYAMLForTest(t, svc, id, []byte(readTunnelArtifactFixture(t)+"\n# manually replaced body\n"), "", 996932, now)
			case "restored-different-backup":
				lease := stageLifecycleBody(t, svc, backup, time.UnixMilli(now), "ordinary-source-old-backup")
				command := model.ProfileUpdateCommand{ProfileID: &id, ExpectedConfigurationRevision: lifecycleForTest(t, svc, id).ConfigurationRevision,
					Kind: model.ProfileUpdateBackup, ContentDescriptor: &lease.Descriptor}
				apply := mutationRequestForTest(t, time.UnixMilli(now), 996933, CoreMutationApplyProfileUpdate, model.ApplyProfileUpdateRequest{Command: command})
				apply.ProfileContentLease = &lease
				if got := executeMutationForTest(t, svc, apply, time.UnixMilli(now)); got.State != MutationStateCommitted {
					t.Fatal("restore actual staged backup", got)
				}
			case "changed-url":
				changed := "https://example.net/changed/feed?token=different-only-secret"
				change := mutationRequestForTest(t, time.UnixMilli(now), 996934, CoreMutationUpdateProfileSubscription,
					model.UpdateProfileSubscriptionRequest{ProfileID: id, ExpectedConfigurationRevision: lifecycleForTest(t, svc, id).ConfigurationRevision, URL: &changed})
				if got := executeMutationForTest(t, svc, change, time.UnixMilli(now)); got.State != MutationStateCommitted {
					t.Fatal("change actual URL", got)
				}
			}
			stored := svc.stateStore().state.Profiles[id]
			if stored.Subscription == nil {
				t.Fatal("test lost the old association instead of checking ambiguous origin")
			}
			config := runtimeConfigForMutationTest(t, svc, id)
			artifact := prepareTunnelArtifactForTest(t, svc, id, config.StateVersion)
			w.source.Profile.ContentSHA256, w.source.ConfigurationRevision = config.Profile.ContentSHA256, config.ConfigurationRevision
			w.source.Publication.ArtifactSHA256 = "sha256:" + artifact.ConfigHash
			got, err := svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{w}, time.UnixMilli(now))
			if err != nil || got.AcceptedCount != 1 {
				t.Fatal(got, err)
			}
			meta := svc.stateStore().state.RuntimeTargetLearning.RecentEvents[0].OrdinaryObservation
			if meta.ConfigurationSourceKind != "unknown" || meta.ConfigurationSourceName != "" || meta.SubscriptionURLSHA256 != "" {
				t.Fatal("URL association or old application was mislabelled as current subscription origin", meta)
			}
		})
	}
}

func TestOrdinaryTargetObservationLegacyUnrecordedMetadataNeverBackfilled(t *testing.T) {
	dir := t.TempDir()
	store, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, w, now := newOrdinaryObservationFixture(t, store)
	got, err := svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{w}, time.UnixMilli(now))
	if err != nil || got.AcceptedCount != 1 {
		t.Fatal(got, err)
	}
	// Represent the existing on-disk shape: omitted metadata keys, not an
	// alternate production admission path or a fabricated source capability.
	store.mu.Lock()
	err = store.mutateAndSaveLocked(func() {
		meta := store.state.RuntimeTargetLearning.RecentEvents[0].OrdinaryObservation
		meta.ConfigurationSourceKind, meta.ConfigurationSourceName, meta.SubscriptionURLSHA256 = "", "", ""
	})
	store.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	original := cloneRuntimeTargetLearning(store.state.RuntimeTargetLearning)
	body, _ := json.Marshal(original)
	for _, key := range []string{"rule_type", "rule_provider_name", "rule_provider_revision", "configuration_source_kind", "configuration_source_name", "subscription_url_sha256"} {
		if strings.Contains(string(body), `"`+key+`"`) {
			t.Fatal("legacy omitted field was serialized", key)
		}
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	loaded, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	fresh := newServiceWithStore(loaded)
	t.Cleanup(func() { _ = fresh.Close() })
	read, err := fresh.ReadRuntimeTargetEvidence(t.Context(), RuntimeTargetReadRequest{ProfileID: w.source.Profile.ID, NowUnixMS: now + 1})
	if err != nil || !reflect.DeepEqual(read.RecentEvents, original.RecentEvents) {
		t.Fatal("legacy empty fields inferred from current profile/rules", read, err)
	}
	if read.RecentEvents[0].OrdinaryObservation.Source.IdentitySHA256 != ordinarySourceIdentity(w.source) {
		t.Fatal("optional diagnostic fields changed source identity")
	}
}

func TestOrdinaryTargetObservationSourceOriginPrivacyAndShapeValidation(t *testing.T) {
	svc, w, now := newOrdinaryObservationFixture(t, nil)
	stored := svc.stateStore().state.Profiles[w.source.Profile.ID]
	for _, test := range []struct{ name, expected string }{
		{"安全 配置-1.yaml", "安全 配置-1.yaml"}, {"home.yaml", "home.yaml"},
		{"/home/user/private.yaml", ""}, {`C:\private\home.yaml`, ""}, {"https://example.com/feed?token=private", ""},
		{"token-private.yaml", ""}, {"apiKey-private.yaml", ""}, {"source=private.yaml", ""}, {"..", ""}, {"name\n.yaml", ""},
		{strings.Repeat("界", 43), ""}, {"invalid\xff.yaml", ""},
		{"\U00011f02.yaml", ""}, {"\U0001e4d0.yaml", ""}, {"\U00011f50.yaml", ""}, {"accent-e\u0301.yaml", ""}, {"é.yaml", ""}, {"😀.yaml", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			copy := cloneStoredProfile(stored)
			copy.Profile.SourceName = test.name
			meta := ordinaryMetadata(copy, w.source, w.facts)
			if meta.ConfigurationSourceKind != "file" || meta.ConfigurationSourceName != test.expected || !validOrdinaryConfigurationMetadata(meta) {
				t.Fatal("unsafe name exposed or format mistaken for origin", meta)
			}
		})
	}
	if got := ordinaryMetadata(storedProfile{}, w.source, w.facts); got.ConfigurationSourceKind != "unknown" || !validOrdinaryConfigurationMetadata(got) {
		t.Fatal("unavailable stored origin was invented", got)
	}
	got, err := svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{w}, time.UnixMilli(now))
	if err != nil || got.AcceptedCount != 1 {
		t.Fatal(got, err)
	}
	for _, mutate := range []func(*RuntimeOrdinaryTargetObservationMetadata){
		func(m *RuntimeOrdinaryTargetObservationMetadata) { m.ConfigurationSourceKind = "mihomo_yaml" },
		func(m *RuntimeOrdinaryTargetObservationMetadata) { m.ConfigurationSourceKind = "" },
		func(m *RuntimeOrdinaryTargetObservationMetadata) { m.ConfigurationSourceName = "/home/private.yaml" },
		func(m *RuntimeOrdinaryTargetObservationMetadata) { m.ConfigurationSourceName = "secret.yaml" },
		func(m *RuntimeOrdinaryTargetObservationMetadata) {
			m.SubscriptionURLSHA256 = "sha256:" + strings.Repeat("a", 64)
		},
		func(m *RuntimeOrdinaryTargetObservationMetadata) {
			m.ConfigurationSourceKind, m.ConfigurationSourceName = "subscription", ""
		},
		func(m *RuntimeOrdinaryTargetObservationMetadata) {
			m.ConfigurationSourceKind, m.ConfigurationSourceName, m.SubscriptionURLSHA256 = "subscription", "", "https://example.com/private"
		},
	} {
		value := cloneRuntimeTargetLearning(svc.stateStore().state.RuntimeTargetLearning)
		mutate(value.RecentEvents[0].OrdinaryObservation)
		if validateRuntimeOrdinaryTargetHistory(&svc.stateStore().state, value) == nil {
			t.Fatal("malformed persisted origin accepted", value.RecentEvents[0].OrdinaryObservation)
		}
	}
}

func TestRuntimeHistoryLabelsUseFixedCrossPlatformWhitespaceAndControl(t *testing.T) {
	for _, label := range []string{"provider", "原始规则-1", "\ufeffprovider", "\U00011f02-provider", "\U0001e4d0-provider", "\U00011f50-provider"} {
		if !safeRuntimeHistoryLabel(label, 256) {
			t.Fatal("safe UTF-8 provider rejected by platform Unicode classification", label)
		}
	}
	for _, space := range []rune{'\t', '\n', '\r', 0x20, 0x85, 0xa0, 0x1680, 0x2000, 0x200a, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000} {
		if safeRuntimeHistoryLabel(string(space)+"provider", 256) || safeRuntimeHistoryLabel("provider"+string(space), 256) {
			t.Fatalf("non-canonical fixed White_Space accepted: U+%04X", space)
		}
	}
	for _, control := range []rune{0x00, 0x1f, 0x7f, 0x80, 0x9f} {
		if safeRuntimeHistoryLabel("pro"+string(control)+"vider", 256) {
			t.Fatalf("fixed C0/C1 control accepted: U+%04X", control)
		}
	}
}

func TestOrdinaryTargetObservationMalformedRuleMetadataRejectedWithoutStateChange(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func(*RuntimeTargetEvent)
	}{
		{"unknown-kind", func(e *RuntimeTargetEvent) { e.RuleType = "DOMAIN" }},
		{"kind-url", func(e *RuntimeTargetEvent) { e.RuleType = "https://private.example" }},
		{"provider-without-type", func(e *RuntimeTargetEvent) { e.RuleProviderName = "provider" }},
		{"logical-dependency-not-match", func(e *RuntimeTargetEvent) { e.RuleType, e.RuleProviderName = "AND", "provider" }},
		{"provider-url", func(e *RuntimeTargetEvent) {
			e.RuleType, e.RuleProviderName = "RuleSet", "https://example.com/feed?token=secret"
		}},
		{"provider-path", func(e *RuntimeTargetEvent) { e.RuleType, e.RuleProviderName = "RuleSet", "/private/rules" }},
		{"provider-control", func(e *RuntimeTargetEvent) { e.RuleType, e.RuleProviderName = "RuleSet", "name\nsecret" }},
		{"provider-capacity", func(e *RuntimeTargetEvent) { e.RuleType, e.RuleProviderName = "RuleSet", strings.Repeat("界", 86) }},
		{"revision-without-provider", func(e *RuntimeTargetEvent) {
			e.RuleType, e.RuleProviderRevision = "RuleSet", "sha256:"+strings.Repeat("a", 64)
		}},
		{"revision-not-digest", func(e *RuntimeTargetEvent) {
			e.RuleType, e.RuleProviderName, e.RuleProviderRevision = "RuleSet", "provider", "v1"
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			svc, w, now := newOrdinaryObservationFixture(t, nil)
			test.edit(&w.facts.Event)
			before := cloneStateFile(svc.stateStore().state)
			version := svc.stateStore().versionLocked()
			got, err := svc.ReportRuntimeOrdinaryTargetObservations(t.Context(), []RuntimeOrdinaryTargetObservationWitness{w}, time.UnixMilli(now))
			if err != nil || got.RejectedCount != 1 || got.AcceptedCount != 0 || svc.stateStore().versionLocked() != version || !reflect.DeepEqual(before, svc.stateStore().state) {
				t.Fatal("malformed diagnostic fact changed authoritative state", got, err)
			}
		})
	}
	// Optional unknown history and original exact Native strings remain legal;
	// these labels provide no routing/permission capability by themselves.
	for _, event := range []RuntimeTargetEvent{{}, {RuleType: "Domain"}, {RuleType: "Match"}, {RuleType: "Unknown"},
		{RuleType: "RuleSet", RuleProviderName: "原始规则-1", RuleProviderRevision: "sha256:" + strings.Repeat("a", 64)}} {
		if !validRuntimeTargetRuleMetadata(event) {
			t.Fatal("valid optional original rule metadata rejected", event)
		}
	}
}
