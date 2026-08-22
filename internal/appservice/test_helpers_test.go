package appservice

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

const (
	runtimeEvidenceSessionIDForTest  = "1111111111111111111111111111111111111111111111111111111111111111"
	runtimeEvidenceArtifactForTest   = "2222222222222222222222222222222222222222222222222222222222222222"
	runtimeEvidenceProducerIDForTest = "33333333333333333333333333333333"
)

func runtimeEvidenceProfileIDForTest(svc *Service, profileID string) string {
	if profileID != "" {
		return profileID
	}
	store := svc.stateStore()
	store.mu.Lock()
	defer store.mu.Unlock()
	return store.state.LastProfileID
}

func runtimeEvidenceProvenanceForAppserviceTest(
	svc *Service,
	profileID string,
	kind model.RuntimeEvidenceProducerKind,
) *model.RuntimeEvidenceProvenance {
	profileID = runtimeEvidenceProfileIDForTest(svc, profileID)
	store := svc.stateStore()
	store.mu.Lock()
	version := store.versionLocked()
	store.mu.Unlock()
	return runtimeEvidenceProvenanceForVersionTest(profileID, version, kind)
}

func runtimeEvidenceProvenanceForVersionTest(
	profileID string,
	version model.StateVersion,
	kind model.RuntimeEvidenceProducerKind,
) *model.RuntimeEvidenceProvenance {
	prefix := map[model.RuntimeEvidenceProducerKind]string{
		model.RuntimeEvidenceProducerConnectionMonitor: "rm1",
		model.RuntimeEvidenceProducerAutomaticProbe:    "ap1",
		model.RuntimeEvidenceProducerManualProbe:       "mp1",
		model.RuntimeEvidenceProducerStartupSelfTest:   "sp1",
	}[kind]
	return &model.RuntimeEvidenceProvenance{
		ProfileID: profileID,
		TunnelSession: model.RuntimeEvidenceTunnelSession{
			OpaqueID:      runtimeEvidenceSessionIDForTest,
			Generation:    1,
			Revision:      1,
			UpdatedUnixMS: 1,
		},
		TunnelArtifact: model.RuntimeEvidenceTunnelArtifact{
			ConfigSHA256: runtimeEvidenceArtifactForTest,
			SourceStateVersion: model.StateVersion{
				Lineage:    version.Lineage,
				Generation: 1,
			},
			SmartRouting: true,
		},
		Producer: model.RuntimeEvidenceProducerRef{
			OpaqueID:   prefix + ":" + runtimeEvidenceProducerIDForTest,
			Generation: 1,
			Kind:       kind,
		},
	}
}

func storedMetricSamplesForTest(
	profileID string,
	version model.StateVersion,
	samples []model.MetricSample,
) []model.MetricSample {
	stored := cloneMetricSamples(samples)
	for index := range stored {
		if stored[index].ID == "" {
			stored[index].ID = fmt.Sprintf("test-state-metric-%d", index+1)
		}
		stored[index].ProfileID = profileID
		if stored[index].Provenance == nil {
			// The default models a real user-requested endpoint diagnostic. It has
			// no all-target learning authority. Tests of historical cache state or
			// low-level ranking must seed that state or call the reducer directly.
			stored[index].Provenance = runtimeEvidenceProvenanceForVersionTest(
				profileID,
				version,
				model.RuntimeEvidenceProducerManualProbe,
			)
		}
	}
	return stored
}

func storedRuntimeObservationsForTest(
	profileID string,
	version model.StateVersion,
	observations []model.RuntimeObservation,
) []model.RuntimeObservation {
	stored := cloneRuntimeObservations(observations)
	for index := range stored {
		if stored[index].ID == "" {
			stored[index].ID = fmt.Sprintf("test-state-observation-%d", index+1)
		}
		stored[index].ProfileID = profileID
		stored[index].Provenance = runtimeEvidenceProvenanceForVersionTest(
			profileID,
			version,
			model.RuntimeEvidenceProducerConnectionMonitor,
		)
	}
	return stored
}

func reportMetricSamplesForTest(
	svc *Service,
	ctx context.Context,
	req model.ReportMetricSampleRequest,
) (*model.RuntimeConfig, error) {
	req = withMetricReportProvenanceForTest(svc, req)
	return svc.ReportMetricSamples(ctx, req)
}

func reportMetricSamplesWithEvidenceForTest(
	svc *Service,
	ctx context.Context,
	req model.ReportMetricSampleRequest,
) (*model.ReportMetricSamplesResult, error) {
	req = withMetricReportProvenanceForTest(svc, req)
	return svc.ReportMetricSamplesWithEvidence(ctx, req)
}

func reportMetricSamplesWithEvidenceAtForTest(
	svc *Service,
	ctx context.Context,
	req model.ReportMetricSampleRequest,
	now time.Time,
) (*model.ReportMetricSamplesResult, error) {
	req = withMetricReportProvenanceForTest(svc, req)
	return svc.reportMetricSamplesWithEvidenceAt(ctx, req, now)
}

func reportMetricSamplesWithEvidenceAtHookForTest(
	svc *Service,
	ctx context.Context,
	req model.ReportMetricSampleRequest,
	now time.Time,
	afterCapture func(),
) (*model.ReportMetricSamplesResult, error) {
	req = withMetricReportProvenanceForTest(svc, req)
	return svc.reportMetricSamplesWithEvidenceAtHook(ctx, req, now, afterCapture)
}

func withMetricReportProvenanceForTest(
	svc *Service,
	req model.ReportMetricSampleRequest,
) model.ReportMetricSampleRequest {
	req.ProfileID = runtimeEvidenceProfileIDForTest(svc, req.ProfileID)
	if req.Provenance == nil {
		// The default is a real user-requested endpoint diagnostic, not a
		// global-health producer. Both ManualProbe and AutomaticProbe receipts
		// remain queryable but cannot manufacture a learned cache.
		req.Provenance = runtimeEvidenceProvenanceForAppserviceTest(
			svc,
			req.ProfileID,
			model.RuntimeEvidenceProducerManualProbe,
		)
	}
	for index := range req.Samples {
		if req.Samples[index].ProfileID == "" {
			req.Samples[index].ProfileID = req.ProfileID
		}
	}
	return req
}

func reportRuntimeObservationsForTest(
	svc *Service,
	ctx context.Context,
	req model.ReportRuntimeObservationRequest,
) (*model.RuntimeConfig, error) {
	req = withRuntimeObservationReportProvenanceForTest(svc, req)
	return svc.ReportRuntimeObservations(ctx, req)
}

func reportRuntimeObservationsWithEvidenceForTest(
	svc *Service,
	ctx context.Context,
	req model.ReportRuntimeObservationRequest,
) (*model.ReportRuntimeObservationsResult, error) {
	req = withRuntimeObservationReportProvenanceForTest(svc, req)
	return svc.ReportRuntimeObservationsWithEvidence(ctx, req)
}

func withRuntimeObservationReportProvenanceForTest(
	svc *Service,
	req model.ReportRuntimeObservationRequest,
) model.ReportRuntimeObservationRequest {
	req.ProfileID = runtimeEvidenceProfileIDForTest(svc, req.ProfileID)
	if req.Provenance == nil {
		req.Provenance = runtimeEvidenceProvenanceForAppserviceTest(
			svc,
			req.ProfileID,
			model.RuntimeEvidenceProducerConnectionMonitor,
		)
	}
	for index := range req.Observations {
		if req.Observations[index].ProfileID == "" {
			req.Observations[index].ProfileID = req.ProfileID
		}
	}
	return req
}

func testTunnelArtifactHostExecutionCapability() *model.TunnelArtifactHostExecutionCapability {
	autoRoute := true
	strictRoute := true
	autoDetectInterface := true
	return &model.TunnelArtifactHostExecutionCapability{
		CapabilityID: "netpilot.android.mihomo",
		Revision:     1,
		Platform:     model.HostPlatformAndroid,
		IngressMode:  model.TunnelArtifactIngressModeTun,
		Tun: &model.TunnelArtifactTunExecutionCapability{
			Addresses:      []string{"172.19.0.1/30"},
			MTU:            9000,
			DNSCaptureMode: model.TunnelArtifactDNSCaptureModeHijack,
			DNSAddresses:   []string{"172.19.0.2"},
			AutoRoute:      &autoRoute,
			StrictRoute:    &strictRoute,
			Stack:          "system",
		},
		RouteAutoDetectInterface: &autoDetectInterface,
		RuleSetPolicy:            model.TunnelArtifactRuleSetPolicyEngineManagedRemote,
		OwnerRuleResolution:      model.TunnelArtifactOwnerRuleResolutionUnavailable,
	}
}

func findCacheForSamples(t *testing.T, caches []model.DecisionCache, samples []model.MetricSample) model.DecisionCache {
	t.Helper()
	if len(samples) == 0 {
		t.Fatalf("scenario has no samples")
	}
	kind := samples[0].MatchKind
	value := samples[0].MatchValue
	for _, cache := range caches {
		if cache.MatchKind == kind && cache.MatchValue == value {
			return cache
		}
	}
	t.Fatalf("cache for %s %s not found in %#v", kind, value, caches)
	return model.DecisionCache{}
}

func observationHosts(observations []model.RuntimeObservation) []string {
	hosts := make([]string, 0, len(observations))
	for _, observation := range observations {
		hosts = append(hosts, observation.Host)
	}
	return hosts
}

func metricSampleMatches(samples []model.MetricSample) []string {
	matches := make([]string, 0, len(samples))
	for _, sample := range samples {
		matches = append(matches, sample.MatchValue)
	}
	return matches
}

func hasRuntimeChange(changes []model.RuntimeChange, kind string, action string) bool {
	return findRuntimeChange(changes, kind, action).Kind != ""
}

func findRuntimeChange(changes []model.RuntimeChange, kind string, action string) model.RuntimeChange {
	for _, change := range changes {
		if change.Kind == kind && change.Action == action {
			return change
		}
	}
	return model.RuntimeChange{}
}

func pathOutboundForTest(path model.PathRef) string {
	if path.Type == "direct" {
		return ",DIRECT"
	}
	return "," + path.Name
}

func routeRuleIndex(rules []any, field string, value string, outbound string) int {
	wantKind := map[string]string{
		"domain":         "DOMAIN",
		"domain_suffix":  "DOMAIN-SUFFIX",
		"domain_keyword": "DOMAIN-KEYWORD",
		"ip_cidr":        "IP-CIDR",
	}[field]
	if outbound == "direct" {
		outbound = "DIRECT"
	}
	if wantKind == "DOMAIN-SUFFIX" {
		value = strings.TrimPrefix(value, ".")
	}
	for index, raw := range rules {
		rule, ok := raw.(string)
		if !ok {
			continue
		}
		parts := strings.Split(rule, ",")
		if len(parts) >= 3 && parts[0] == wantKind && parts[1] == value && parts[2] == outbound {
			return index
		}
	}
	return -1
}

func routeNetworkRuleIndex(rules []any, outbound string) int {
	if outbound == "direct" {
		outbound = "DIRECT"
	}
	for index, raw := range rules {
		rule, ok := raw.(string)
		if ok && rule == "MATCH,"+outbound {
			return index
		}
	}
	return -1
}

func hasStringItem(raw any, value string) bool {
	items, ok := raw.([]any)
	if !ok {
		return false
	}
	for _, item := range items {
		if item == value {
			return true
		}
	}
	return false
}
