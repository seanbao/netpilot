package appservice

import (
	"reflect"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

// Current public rule confirmation, opaque Core learner/selection, and trusted
// private Native exchange port. This proves Core semantics, not actual socket,
// IPv6/QUIC/Android execution (the independent Native gates prove those layers).
func currentScopedDatagramCatalogPositive(t *testing.T) {
	t.Helper()
	f, w := scopedDatagramTest(t, true)
	before := cloneStateFile(f.svc.stateStore().state)
	got, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
	if err != nil || got.Accepted != 1 || got.Ignored != 0 || w.ack == nil {
		t.Fatal("current private matched UDP exchange rejected", got, err)
	}
	entry := f.entry(t)
	if len(entry.snapshot.Records) != 1 {
		t.Fatal("unexpected target scoped records", entry.snapshot)
	}
	record := entry.snapshot.Records[0]
	if record.Key.Target.Protocol != routing.TargetUDP || record.Key.Level != routing.TargetEvidenceBidirectional || record.Key.VerificationID != "" || record.Summary.State != routing.TargetEvidenceAvailable || record.Summary.LatencyP50MS != 0 {
		t.Fatal("UDP/443 became another protocol or measured TCP latency", record)
	}
	state := f.svc.stateStore().state
	if !reflect.DeepEqual(before.MetricSamples, state.MetricSamples) || !reflect.DeepEqual(before.DecisionCache, state.DecisionCache) {
		t.Fatal("UDP receipt changed global evidence")
	}
	if err := validateRuntimeEnhancementTargetCacheState(&state); err != nil {
		t.Fatal(err)
	}
	priorLatency := routing.PathHealthSnapshot{ContextID: "network", Paths: []routing.PathHealth{{Path: record.Key.Path, State: routing.PathHealthUnknown, ConnectLatencyP50MS: 70}}}
	projected := runtimeTargetRankHealth(priorLatency, entry.snapshot, record.Key.Target, f.clock.Load())
	if len(projected.Paths) != 1 || projected.Paths[0].State != routing.PathHealthHealthy || projected.Paths[0].ConnectLatencyP50MS != 70 {
		t.Fatal("UDP reply changed independent prior connect latency", projected)
	}
	health := f.health(t)
	if len(health.Health) != 1 || health.Health[0].Health.State != routing.PathHealthHealthy || health.Health[0].Health.ConnectLatencyP50MS != 0 {
		t.Fatal("matched UDP availability lost or mislabeled TCP latency", health)
	}
	tcp := f.query
	tcp.Target.Identity.Protocol = routing.TargetTCP
	if _, hot := f.learner.Read(f.lease, tcp, f.clock.Load()); hot {
		t.Fatal("UDP443 target evidence contaminated TCP443")
	}
	version := f.svc.stateStore().versionLocked()
	got, err = f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
	if err != nil || got.Accepted != 0 || got.Ignored != 1 || f.svc.stateStore().versionLocked() != version {
		t.Fatal("original association reply replay renewed learning", got, err)
	}
	admission := &selectionTestAdmission{lease: f.lease, facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: f.query}}
	admission.current.Store(true)
	for _, candidate := range f.query.Candidates {
		admission.facts.CandidateChains = append(admission.facts.CandidateChains, RuntimeEnhancementTargetSelectionCandidate{CandidateIdentity: candidate.Identity, NativeChain: scopedChainCustodyForTest(candidate.Identity, 1)})
	}
	ranked, ticket, err := f.learner.PrepareSelection(t.Context(), admission)
	if err != nil || ticket == nil || !ticket.Current() || ranked.OrderedCandidateIdentities[0] != w.facts.CandidateIdentity || ticket.Health().Trial != nil || ticket.Health().TransferComparison != nil {
		t.Fatal("current UDP private source not used by sole real Core target decision", ranked, err)
	}
	f.clock.Store(record.Summary.ValidUntilUnixMS)
	if ticket.Current() {
		t.Fatal("expired UDP source kept actual selection ticket")
	}
	if _, hot := f.learner.Read(f.lease, f.query, f.clock.Load()); hot {
		t.Fatal("expired UDP exchange retained availability")
	}
}
