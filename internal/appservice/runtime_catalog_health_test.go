package appservice

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func runtimeCatalogHealthInputs(t *testing.T, config *model.RuntimeConfig, observation *model.RuntimeNetworkContextObservation) (routing.CanonicalPolicySpec, routing.NetworkContext) {
	t.Helper()
	graph, err := routing.BuildPathGraph(config.Profile, runtimeProfileGraphGeneration(config.Profile.ContentSHA256))
	if err != nil {
		t.Fatal(err)
	}
	policy, err := runtimeCanonicalPolicy(config.Profile, graph, config.RuntimePolicy, nil)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := routing.CanonicalPolicySHA256(policy)
	if err != nil {
		t.Fatal(err)
	}
	network, err := runtimeRankNetworkContext(config, identity, observation)
	if err != nil {
		t.Fatal(err)
	}
	return policy, network
}

func runtimeCatalogHealthSample(t *testing.T, svc *Service, config *model.RuntimeConfig, source routing.RouteCatalogSource, network routing.NetworkContext) model.MetricSample {
	t.Helper()
	p := runtimeEvidenceProvenanceForAppserviceTest(svc, config.ProfileID, model.RuntimeEvidenceProducerConnectionMonitor)
	p.Producer.OpaqueID = strings.TrimSuffix(source.OwnerEpoch, ":1")
	p.Producer.Generation = 1
	p.TunnelArtifact.ConfigSHA256 = strings.TrimPrefix(source.ArtifactSHA256, "sha256:")
	return model.MetricSample{ID: "passive-owned-latency", ProfileID: config.ProfileID, MatchKind: "DOMAIN", MatchValue: "a.example",
		Path: model.PathRef{Type: "proxy_group", Name: "AUTO"}, Success: true, LatencyMS: 17, TransferBytes: 128,
		RecordedAt: 1_000, AttemptSource: "passive", NetworkContextID: network.OpaqueID,
		RoutePlanGeneration: config.StateVersion.Generation, Provenance: p}
}

func TestCatalogHealthRequiresExactNativeOwnerProfileAndArtifact(t *testing.T) {
	svc, req, _, _ := runtimeCatalogTestFixture(t)
	plans := runtimeCatalogTestBuild(t, svc, req)
	config := runtimeConfigForMutationTest(t, svc, req.ProfileID)
	policy, network := runtimeCatalogHealthInputs(t, config, req.NetworkContext)
	sample := runtimeCatalogHealthSample(t, svc, config, plans.Catalog.Source, network)
	baseline, err := runtimeCatalogPathHealthSnapshot(policy, network, plans.Catalog.Source, nil, req.NowUnixMS+1)
	if err != nil {
		t.Fatal(err)
	}
	owned, err := runtimeCatalogPathHealthSnapshot(policy, network, plans.Catalog.Source, []model.MetricSample{sample}, req.NowUnixMS+1)
	if err != nil || reflect.DeepEqual(baseline, owned) || owned.ValidUntilUnixMS == 0 {
		t.Fatalf("exact current-owner passive evidence was lost: %+v %v", owned, err)
	}
	for name, mutate := range map[string]func(*model.MetricSample){
		"previous_process_same_generation": func(s *model.MetricSample) { s.Provenance.Producer.OpaqueID = "rm1:" + strings.Repeat("2", 32) },
		"previous_monitor_generation":      func(s *model.MetricSample) { s.Provenance.Producer.Generation = 2 },
		"previous_artifact":                func(s *model.MetricSample) { s.Provenance.TunnelArtifact.ConfigSHA256 = strings.Repeat("3", 64) },
		"different_profile":                func(s *model.MetricSample) { s.ProfileID += "-other" },
		"different_provenance_profile":     func(s *model.MetricSample) { s.Provenance.ProfileID += "-other" },
		"missing_provenance":               func(s *model.MetricSample) { s.Provenance = nil },
		"invalid_session":                  func(s *model.MetricSample) { s.Provenance.TunnelSession.OpaqueID = "" },
		"invalid_artifact_source_version":  func(s *model.MetricSample) { s.Provenance.TunnelArtifact.SourceStateVersion = model.StateVersion{} },
		"manual_cannot_claim_monitor":      func(s *model.MetricSample) { s.Provenance.Producer.Kind = model.RuntimeEvidenceProducerManualProbe },
		"reactive_source":                  func(s *model.MetricSample) { s.AttemptSource = "reactive_probe" },
		"warm_source":                      func(s *model.MetricSample) { s.AttemptSource = "warm_probe" },
	} {
		t.Run(name, func(t *testing.T) {
			changed := sample
			provenance := *sample.Provenance
			changed.Provenance = &provenance
			mutate(&changed)
			samples := []model.MetricSample{changed}
			before := cloneMetricSamples(samples)
			got, err := runtimeCatalogPathHealthSnapshot(policy, network, plans.Catalog.Source, samples, req.NowUnixMS+1)
			if err != nil || !reflect.DeepEqual(got, baseline) || !reflect.DeepEqual(samples, before) {
				t.Fatalf("unowned diagnostic changed health or was rewritten: %+v %v", got, err)
			}
		})
	}
	invalidSource := plans.Catalog.Source
	invalidSource.OwnerEpoch = ""
	if _, err := runtimeCatalogPathHealthSnapshot(policy, network, invalidSource, []model.MetricSample{sample}, req.NowUnixMS+1); err == nil {
		t.Fatal("caller labels without a valid native source supplied health authority")
	}
}

// SQLite reopening and the production catalog/health composition are real;
// the trusted native catalog reader is explicitly an in-process test port.
// This does not prove Android process death, TUN replacement, or subway use.
func TestCatalogHealthSQLiteNewOwnerDoesNotReuseRepeatedNetworkCounters(t *testing.T) {
	directory := t.TempDir()
	store, err := newFileStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	svc, req, reader, _ := runtimeCatalogTestFixtureWithStore(t, store)
	req.NetworkContext = &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 1, Revision: 1, Transport: "wifi", IPv4Available: true, DNSEpoch: 1, RouteEpoch: 1}
	old := runtimeCatalogTestBuild(t, svc, req)
	config := runtimeConfigForMutationTest(t, svc, req.ProfileID)
	policy, network := runtimeCatalogHealthInputs(t, config, req.NetworkContext)
	sample := runtimeCatalogHealthSample(t, svc, config, old.Catalog.Source, network)
	batchProvenance := sample.Provenance
	sample.Provenance = nil // OP117 accepts provenance only at the batch boundary.
	report, err := svc.reportMetricSamplesWithEvidenceAt(context.Background(), model.ReportMetricSampleRequest{ProfileID: req.ProfileID,
		Provenance: batchProvenance, Samples: []model.MetricSample{sample}}, time.Unix(1_000, 0))
	if err != nil || report.AcceptedCount != 1 {
		t.Fatalf("passive diagnostic admission failed: %+v %v", report, err)
	}
	retained := cloneMetricSamples(store.state.MetricSamples[req.ProfileID])
	if len(retained) != 1 {
		t.Fatal("sample was not actually persisted")
	}
	oldHealth, err := runtimeCatalogPathHealthSnapshot(policy, network, old.Catalog.Source, retained, req.NowUnixMS+1)
	if err != nil || oldHealth.ValidUntilUnixMS == 0 {
		t.Fatalf("old current-owner health control failed: %+v %v", oldHealth, err)
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(directory)
	if err != nil {
		t.Fatal(err)
	}
	resumed := newServiceWithStore(reopened)
	t.Cleanup(func() { _ = resumed.Close() })
	loaded := runtimeConfigForMutationTest(t, resumed, req.ProfileID)
	newArtifact := prepareTunnelArtifactForTest(t, resumed, req.ProfileID, loaded.StateVersion)
	if "sha256:"+newArtifact.ConfigHash != old.Catalog.Source.ArtifactSHA256 {
		t.Fatal("test changed artifact rather than owner")
	}
	newReader := &runtimeCatalogTestReader{valid: true, capture: reader.capture}
	newReader.capture.Publication.OwnerEpoch = "rm1:" + strings.Repeat("2", 32) + ":1"
	newReader.capture.Publication.NativeEpoch = 1
	accepted, err := resumed.AdmitRuntimeRouteCatalog(context.Background(), RuntimeCatalogAdmissionRequest{ProfileID: req.ProfileID,
		ExpectedStateVersion: loaded.StateVersion, ExpectedConfigurationRevision: loaded.ConfigurationRevision,
		ExpectedOwnerEpoch: newReader.capture.Publication.OwnerEpoch, ExpectedArtifactSHA256: "sha256:" + newArtifact.ConfigHash,
		NowUnixMS: req.NowUnixMS + 1}, newReader)
	if err != nil {
		t.Fatal(err)
	}
	req.CatalogIdentitySHA256 = accepted.Catalog.IdentitySHA256
	req.NowUnixMS += 2
	newPlans := runtimeCatalogTestBuild(t, resumed, req)
	current, err := resumed.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: req.ProfileID, IncludeHealthEvidence: true})
	if err != nil {
		t.Fatal(err)
	}
	newPolicy, newNetwork := runtimeCatalogHealthInputs(t, current, req.NetworkContext)
	if newNetwork.OpaqueID != network.OpaqueID || newPlans.Catalog.Source.OwnerEpoch == old.Catalog.Source.OwnerEpoch {
		t.Fatal("test did not repeat network counters with a fresh runtime owner")
	}
	baseline, err := runtimeCatalogPathHealthSnapshot(newPolicy, newNetwork, newPlans.Catalog.Source, nil, req.NowUnixMS)
	if err != nil {
		t.Fatal(err)
	}
	currentHealth, err := runtimeCatalogPathHealthSnapshot(newPolicy, newNetwork, newPlans.Catalog.Source, current.MetricSamples, req.NowUnixMS)
	if err != nil || !reflect.DeepEqual(currentHealth, baseline) {
		t.Fatalf("old process health survived current native owner fence: %+v %v", currentHealth, err)
	}
	if !reflect.DeepEqual(retained, reopened.state.MetricSamples[req.ProfileID]) || !reflect.DeepEqual(retained, current.MetricSamples) {
		t.Fatal("owner revalidation deleted or relabeled persisted diagnostics")
	}
}
