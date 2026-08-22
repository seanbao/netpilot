package mihomo

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/netip"
	"strings"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// The surrounding pipeline supplies real Core/native catalog permission and
// observed hot plans. This explicitly issued trial tests the capability path,
// not default transfer qualification or a real downloaded-file improvement.
func testTransferTrialNativePublication(t *testing.T, snapshot routing.RoutePlanSnapshot, resolution tunnel.RouteResolution) {
	t.Helper()
	hot := &snapshot.CatalogExecution.TargetPlans[0]
	if len(hot.Plan.OrderedCandidates) < 2 {
		t.Fatal("both paths must be eligible in this trial contract fixture")
	}
	candidate := hot.Plan.OrderedCandidates[1]
	now := time.Now().UnixMilli()
	trial, err := routing.BuildRouteTransferTrial(*hot, candidate, now, now+20_000, 2, 1, 500)
	if err != nil {
		t.Fatal(err)
	}
	hot.TransferTrial = &trial
	// This fixture explicitly constructs a capability (it does not claim
	// admitted transfer evidence). Keep its restriction on the actual baseline.
	bindingID, err := routing.RouteObservedBindingSHA256(hot.Binding)
	if err != nil {
		t.Fatal(err)
	}
	chain, ok := tunnel.RouteTransferPathChain(routePlanPathTag(hot.Plan.Primary), &C.Metadata{NetWork: C.TCP, Host: resolution.Host, DstPort: resolution.DestinationPort})
	if !ok {
		t.Fatal("fixture baseline chain unavailable")
	}
	hot.TransferPathGuard = &routing.RouteTransferPathGuard{SchemaVersion: 1, CohortIdentitySHA256: trial.IdentitySHA256,
		BindingIdentitySHA256: bindingID, CreatedAtUnixMS: now, ValidUntilUnixMS: now + 20_000,
		Paths: []routing.RouteTransferPathChain{{Path: hot.Plan.Primary, AdapterChain: chain}}}
	hot.TransferPathGuard.IdentitySHA256 = routing.RouteTransferPathGuardSHA256(*hot.TransferPathGuard)
	hot.PlanIdentitySHA256, err = routing.RouteCatalogTargetPlanIdentitySHA256(*hot)
	if err != nil {
		t.Fatal(err)
	}
	snapshot.ContentSHA256 = ""
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(encoded)
	snapshot.ContentSHA256 = "sha256:" + hex.EncodeToString(digest[:])
	// An isolated control publication allows a new contract with the same
	// source generation; subsequent installs use the real idempotent path.
	installedRoutePlanSnapshot.Store(nil)
	assertNativeTransferTrialBudget(t, snapshot, resolution, true)
}

// The default-policy caller passes the exact canonical Core response, without
// editing its plan, trial descriptor, identity, hash or native generation.
func assertNativeTransferTrialBudget(t *testing.T, snapshot routing.RoutePlanSnapshot, resolution tunnel.RouteResolution, retireAfterFirst bool) {
	t.Helper()
	hot := snapshot.CatalogExecution.TargetPlans[0]
	trial := hot.TransferTrial
	if trial == nil || trial.MaxNewConnections < 2 || trial.MaxConcurrentConnections != 1 {
		t.Fatal("fixture requires finite sequential credit")
	}
	baseline := routePlanPathTag(hot.Plan.Primary)
	data, err := routing.CanonicalRoutePlanSnapshotBytes(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	owner := snapshot.CatalogExecution.Source.OwnerEpoch
	install := func() {
		t.Helper()
		if _, err := InstallRoutePlanSnapshotForOwnerJSON(string(data), owner); err != nil {
			t.Fatal(err)
		}
	}
	install()
	begin := func(change func(*C.Metadata)) C.TransferTrialReservation {
		t.Helper()
		s := selectInstalledRoutePlan(resolution)
		if s.Adapter != baseline || s.TransferTrialAdmission == nil {
			t.Fatal("trial replaced baseline or lost finite capability")
		}
		m := nativeTransferTestMetadata(resolution, s)
		if change != nil {
			change(m)
		}
		reservation := s.TransferTrialAdmission.Begin(m)
		if duplicate := s.TransferTrialAdmission.Begin(m); duplicate.Release != nil {
			t.Fatal("same flow reserved twice")
		}
		return reservation
	}
	if wrong := begin(func(m *C.Metadata) { m.Host = "other.example" }); wrong.Release != nil {
		t.Fatal("shared address borrowed another target trial")
	}
	first := begin(nil)
	if first.Release == nil || first.Retire == nil || first.Candidate != routePlanPathTag(trial.Candidate) || first.IdentitySHA256 != trial.IdentitySHA256 {
		t.Fatal("valid first flow lacked trial credit")
	}
	if second := begin(nil); second.Release != nil {
		t.Fatal("active connection cap exceeded")
	}
	install()
	if second := begin(nil); second.Release != nil {
		t.Fatal("republish reset active quota")
	}
	if retireAfterFirst {
		first.Retire()
		first.Retire()
	}
	first.Release()
	first.Release()
	if _, err := BindRouteAuthorityOwnerJSON(owner, snapshot.CatalogExecution.Source.ArtifactSHA256); err != nil {
		t.Fatal(err)
	}
	for used := uint32(1); used < trial.MaxNewConnections; used++ {
		next := begin(nil)
		if retireAfterFirst {
			if next.Release != nil {
				t.Fatal("failed trial regained allowance after owner bind")
			}
			break
		}
		if next.Release == nil || next.IdentitySHA256 != trial.IdentitySHA256 {
			t.Fatal("remaining credit lost on idempotent owner bind")
		}
		next.Release()
	}
	ClearRouteAuthorityOwner(owner)
	if _, err := BindRouteAuthorityOwnerJSON(owner, snapshot.CatalogExecution.Source.ArtifactSHA256); err != nil {
		t.Fatal(err)
	}
	install()
	if third := begin(nil); third.Release != nil {
		t.Fatal("same runtime owner rebind reset total credit")
	}
}

// Controlled native-shaped telemetry verifies the live Core/default publisher
// seam. It is not a full-resource download or measured performance comparison.
func testDefaultTransferSamples(t *testing.T, svc *appservice.Service, profile, artifact string, source model.StateVersion, events []appservice.RuntimeTargetEvent) {
	t.Helper()
	for _, event := range events {
		if event.CandidateAdapter != "AUTO" {
			continue
		}
		start := event.EndedUnixNS + 1_000_000
		observation := model.RuntimeObservation{
			ID: "transfer-" + event.AttemptID, ProfileID: profile, State: "active", Network: "tcp", Host: event.Host,
			Destination: event.DestinationIP + ":443", Rule: "DOMAIN", Outbound: "AUTO", Chain: event.AdapterChain,
			CreatedAt: start / 1_000_000_000, ObservedAt: (start + 3_000_000_000) / 1_000_000_000, DownloadBytes: 768_000,
			Transfer: &model.RuntimeTransferObservation{NativeOwnerEpoch: event.OwnerEpoch, AttemptID: event.AttemptID},
		}
		for i := int64(0); i < 3; i++ {
			observation.Transfer.Windows = append(observation.Transfer.Windows, model.RuntimeTransferWindow{
				Sequence: i + 1, StartedUnixNS: start + i*1_000_000_000, ObservedUnixNS: start + (i+1)*1_000_000_000, ElapsedNS: 1_000_000_000,
				DownloadStartBytes: i * 256_000, DownloadEndBytes: (i + 1) * 256_000,
			})
		}
		result, err := svc.ReportRuntimeObservationsWithEvidence(context.Background(), model.ReportRuntimeObservationRequest{
			ProfileID: profile, Observations: []model.RuntimeObservation{observation},
			Provenance: &model.RuntimeEvidenceProvenance{
				ProfileID:      profile,
				TunnelSession:  model.RuntimeEvidenceTunnelSession{OpaqueID: strings.Repeat("a", 64), Generation: 1, Revision: 1, UpdatedUnixMS: start / 1_000_000},
				TunnelArtifact: model.RuntimeEvidenceTunnelArtifact{ConfigSHA256: artifact, SourceStateVersion: source},
				Producer:       model.RuntimeEvidenceProducerRef{Kind: model.RuntimeEvidenceProducerConnectionMonitor, OpaqueID: strings.TrimSuffix(event.OwnerEpoch, ":1"), Generation: 1},
			},
		})
		if err != nil || result.AcceptedCount != 1 {
			t.Fatalf("transfer report: %+v %v", result, err)
		}
	}
}

func nativeTransferTestMetadata(resolution tunnel.RouteResolution, s tunnel.RouteResolutionSelection) *C.Metadata {
	address, _ := netip.ParseAddr(resolution.DestinationIP)
	return &C.Metadata{Host: resolution.Host, DstIP: address, DstPort: resolution.DestinationPort, NetWork: C.TCP,
		RouteTargetHostSource: resolution.HostSource, RouteTargetHostConfidence: resolution.HostConfidence, RouteTargetOriginalIP: resolution.OriginalDestinationIP,
		RouteTargetDNSValidUntilUnixMS: resolution.DNSValidUntilUnixMS, RouteTargetDestinationIsFakeIP: resolution.DestinationIsFakeIP,
		RouteOwnerEpoch: s.OwnerEpoch, RouteCatalogIdentitySHA256: s.CatalogIdentitySHA256, RouteTemplateIdentitySHA256: s.TemplateIdentitySHA256,
		RoutePlanEnforced: true, RoutePlanIdentity: s.PlanIdentitySHA256, RoutePlanGeneration: s.SnapshotGeneration, RoutePlanValidUntilUnixMS: s.ValidUntilUnixMS,
		RouteTargetScopeIdentity: s.TargetScopeIdentity, RouteTargetScopeEpoch: s.TargetScopeEpoch, RouteTargetEpoch: s.TargetEpoch,
		RouteRuleSpace: s.RuleSpace, RouteRuleIndex: s.RuleIndex, RouteRuleIndexKnown: s.RuleIndexKnown, RouteRuleFingerprint: resolution.RuleFingerprint,
		RouteOriginalAdapter: resolution.OriginalAdapter, RouteResolutionKind: string(resolution.Kind), RouteResolutionMode: "rule",
		RouteAuthorityEpoch: s.NativeEpoch, RouteAuthorityRuleRevision: s.RuleRevision, RouteAuthorityProxyRevision: s.ProxyRevision}
}
