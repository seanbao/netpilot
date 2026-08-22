//go:build linux && netpilot_datagram_lab && netpilot_historical_datagram_lab

package mihomo

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	nativeconfig "github.com/metacubex/mihomo/config"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/runtimecatalog"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// Historical capture generator for the pre-authorization learning model.
// Current lab coverage uses the ordinary and scoped exporters.
// The subprocess has no external interface. Documentation addresses permit
// real native sockets and Core catalog admission without bypassing LAN rules.
// Only the TUN lifecycle object is a fixture: this is not Android VPN evidence.
func TestDatagramNativeCatalogLearning(t *testing.T) {
	if os.Getenv("NETPILOT_DATAGRAM_LAB_CHILD") == "1" {
		runDatagramNativeLab(t)
		return
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "unshare", "-Urn", "sh", "-eu", "-c", `ip link set lo up
ip addr add 198.51.100.10/32 dev lo
ip -6 addr add 2001:db8::10/128 dev lo nodad
exec "$@"`, "netpilot-datagram-lab", executable, "-test.run=^TestDatagramNativeCatalogLearning$", "-test.v", "-test.timeout=75s")
	cmd.Env = append(os.Environ(), "NETPILOT_DATAGRAM_LAB_CHILD=1")
	if dir := os.Getenv("NETPILOT_DATAGRAM_LAB_DIR"); dir != "" {
		if e := os.MkdirAll(dir, 0755); e != nil {
			t.Fatal(e)
		}
	}
	output, err := cmd.CombinedOutput()
	if dir := os.Getenv("NETPILOT_DATAGRAM_LAB_DIR"); dir != "" {
		if e := os.WriteFile(filepath.Join(dir, "native.log"), output, 0644); e != nil {
			t.Fatal(e)
		}
	}
	if err != nil {
		t.Fatalf("isolated datagram lab: %v\n%s", err, output)
	}
	t.Logf("%s", output)
}

type datagramNativeLab struct {
	svc         *appservice.Service
	profile     string
	artifact    *model.PrepareTunnelArtifactResult
	owner       string
	network     *contractv1.RuntimeNetworkContextSnapshot
	provenance  *contractv1.RuntimeEvidenceProvenance
	executor    *controlv1.Executor
	sequence    int
	events      []*contractv1.RuntimeTargetEvent
	lastRequest *contractv1.ReportRuntimeTargetEvidenceRequest
}

func newDatagramNativeLab(t *testing.T) *datagramNativeLab {
	t.Helper()
	catalogReadFixture(t, 0)
	isolateTemporaryTargetNativeFence(t)
	l := &datagramNativeLab{svc: appservice.New(), owner: "rm1:" + strings.Repeat("c", 32) + ":1",
		network: &contractv1.RuntimeNetworkContextSnapshot{AndroidNetworkGeneration: 7, Revision: 3, Transport: contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_WIFI, Ipv4Available: true, Ipv6Available: true, DnsEpoch: 3, RouteEpoch: 3}}
	t.Cleanup(func() { _ = l.svc.Close() })
	yaml := strings.Replace(catalogPipelineYAML, "  - DOMAIN,a.example,AUTO", `  - DOMAIN,echo4.example,DIRECT
  - DOMAIN,echo6.example,DIRECT
  - DOMAIN,quic.example,DIRECT
  - DOMAIN,quic-invalid.example,DIRECT
  - DOMAIN,silent.example,DIRECT`, 1)
	profile, err := l.svc.SaveProfile(context.Background(), model.ImportProfileRequest{SourceName: "datagram-native.yaml", Content: yaml})
	if err != nil {
		t.Fatal(err)
	}
	l.profile = profile.ID
	config, err := l.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: l.profile})
	if err != nil {
		t.Fatal(err)
	}
	truth := true
	l.artifact, err = l.svc.PrepareTunnelArtifact(context.Background(), model.PrepareTunnelArtifactRequest{ProfileID: l.profile, MinimumStateVersion: config.StateVersion, Target: model.TunnelArtifactTargetMihomo, SmartRouting: &truth,
		HostExecutionCapability: &model.TunnelArtifactHostExecutionCapability{CapabilityID: "netpilot.android.mihomo", Revision: 1, Platform: model.HostPlatformAndroid, IngressMode: model.TunnelArtifactIngressModeTun,
			Tun: &model.TunnelArtifactTunExecutionCapability{Addresses: []string{"172.19.0.1/30"}, MTU: 9000, DNSCaptureMode: model.TunnelArtifactDNSCaptureModeHijack, DNSAddresses: []string{"172.19.0.2"}, AutoRoute: &truth, StrictRoute: &truth, Stack: "system"}, RouteAutoDetectInterface: &truth, RuleSetPolicy: model.TunnelArtifactRuleSetPolicyEngineManagedRemote, OwnerRuleResolution: model.TunnelArtifactOwnerRuleResolutionUnavailable}})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := nativeconfig.Parse([]byte(l.artifact.ConfigYAML))
	if err != nil {
		t.Fatal(err)
	}
	oldHosts, oldSystemHosts := resolver.DefaultHosts, resolver.UseSystemHosts
	resolver.DefaultHosts, resolver.UseSystemHosts = resolver.NewHosts(parsed.Hosts), false
	t.Cleanup(func() { resolver.DefaultHosts, resolver.UseSystemHosts = oldHosts, oldSystemHosts })
	tunnel.UpdateProxies(parsed.Proxies, parsed.Providers)
	tunnel.UpdateRules(parsed.Rules, parsed.SubRules, parsed.RuleProviders)
	operations.Lock()
	noteDNSLoadedArtifact(l.artifact.ConfigYAML)
	operations.Unlock()
	if _, err := BindRouteAuthorityOwnerJSON(l.owner, "sha256:"+l.artifact.ConfigHash); err != nil {
		t.Fatal(err)
	}
	l.executor = controlv1.NewExecutor(l.svc)
	l.executor.RuntimeCatalogReader = runtimecatalog.NewReader(runtimecatalog.NativePort{Owner: RouteAuthorityOwnerJSON, Begin: BeginRouteAuthorityCatalogReadJSON, Page: ReadRouteAuthorityCatalogPageJSON, Validate: ValidateRouteAuthorityCatalogReadJSON})
	l.provenance = &contractv1.RuntimeEvidenceProvenance{ProfileId: l.profile, TunnelSession: &contractv1.TunnelSessionCursor{Ref: &contractv1.TunnelSessionRef{OpaqueId: strings.Repeat("a", 64), Generation: 1}, Revision: 1, UpdatedUnixMs: time.Now().UnixMilli()},
		TunnelArtifact: &contractv1.TunnelArtifactIdentity{ConfigSha256: l.artifact.ConfigHash, SourceStateVersion: &contractv1.StateVersion{Lineage: l.artifact.SourceStateVersion.Lineage, Generation: l.artifact.SourceStateVersion.Generation}, SmartRouting: &truth},
		Producer:       &contractv1.RuntimeEvidenceProducerRef{OpaqueId: strings.TrimSuffix(l.owner, ":1"), Generation: 1, Kind: contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR}}
	l.build(t)
	tunnel.OnInnerLoading()
	tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)
	t.Cleanup(func() {
		statistic.DefaultManager.Range(func(c statistic.Tracker) bool { _ = c.Close(); return true })
		tunnel.OnSuspend()
		tunnel.ClearRouteResolutionSelector()
	})
	return l
}

func (l *datagramNativeLab) execute(t *testing.T, label string, op *contractv1.ExecuteRequest) *contractv1.ExecuteResponse {
	t.Helper()
	l.sequence++
	version, fingerprint, id, deadline := contractv1.ProtocolVersion, contractv1.SchemaFingerprint, fmt.Sprintf("datagram:%d", l.sequence), time.Now().Add(time.Minute).UnixMilli()
	input, err := proto.Marshal(&contractv1.RequestEnvelope{ProtocolVersion: &version, SchemaFingerprint: &fingerprint, RequestId: &id, DeadlineUnixMs: &deadline, Request: &contractv1.RequestEnvelope_Execute{Execute: op}})
	if err != nil {
		t.Fatal(err)
	}
	output := l.executor.Execute(context.Background(), input)
	var result contractv1.ResponseEnvelope
	if err := proto.Unmarshal(output, &result); err != nil || result.GetError() != nil {
		t.Fatalf("%s: %v %v", label, err, result.GetError())
	}
	if dir := os.Getenv("NETPILOT_DATAGRAM_LAB_DIR"); dir != "" {
		for suffix, data := range map[string][]byte{"request.pb": input, "response.pb": output} {
			if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%02d-%s.%s", l.sequence, label, suffix)), data, 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
	return result.GetExecute()
}

func (l *datagramNativeLab) build(t *testing.T) routing.RoutePlanSnapshot {
	t.Helper()
	config, err := l.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: l.profile})
	if err != nil {
		t.Fatal(err)
	}
	op := &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_BuildRoutePlanSnapshot{BuildRoutePlanSnapshot: &contractv1.BuildRoutePlanSnapshotRequest{ArtifactSha256: "sha256:" + l.artifact.ConfigHash, Context: &contractv1.RuntimePathPlanningContext{ProfileId: l.profile, ExpectedStateVersion: &contractv1.StateVersion{Lineage: config.StateVersion.Lineage, Generation: config.StateVersion.Generation}, NetworkContext: l.network}}}}
	canonical := l.execute(t, "plan", op).GetBuildRoutePlanSnapshot().GetCanonicalSnapshotJson()
	snapshot, err := routing.ParseCanonicalRoutePlanSnapshot(canonical)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InstallRoutePlanSnapshotForOwnerJSON(string(canonical), l.owner); err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func (l *datagramNativeLab) pump(t *testing.T) *contractv1.ReportRuntimeTargetEvidenceResponse {
	t.Helper()
	raw, err := ReadRouteAttemptObservationsJSON(128)
	if err != nil {
		t.Fatal(err)
	}
	var batch routeAttemptBatch
	if err := json.Unmarshal([]byte(raw), &batch); err != nil {
		t.Fatal(err)
	}
	if len(batch.Entries) == 0 {
		t.Fatal("native observation batch is empty")
	}
	events := make([]*contractv1.RuntimeTargetEvent, 0, len(batch.Entries))
	for _, e := range batch.Entries {
		wire, err := json.Marshal(e.Observation)
		if err != nil {
			t.Fatal(err)
		}
		v := new(contractv1.RuntimeTargetEvent)
		if err := protojson.Unmarshal(wire, v); err != nil {
			t.Fatal(err)
		}
		events = append(events, v)
		l.events = append(l.events, v)
	}
	l.lastRequest = &contractv1.ReportRuntimeTargetEvidenceRequest{ProfileId: l.profile, EvidenceBatchId: fmt.Sprintf("datagram-batch:%d", l.sequence+1), Provenance: l.provenance, NetworkContext: l.network, Events: events}
	op := &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ReportRuntimeTargetEvidence{ReportRuntimeTargetEvidence: l.lastRequest}}
	result := l.execute(t, "report", op).GetReportRuntimeTargetEvidence()
	if result.RejectedCount != 0 {
		t.Fatalf("native datagrams rejected: %v; events=%v", result, events)
	}
	ack, _ := json.Marshal(routeAttemptAcknowledgement{BufferEpoch: batch.BufferEpoch, BatchToken: batch.BatchToken, LastSequence: batch.LastSequence})
	if _, err := AckRouteAttemptObservationsJSON(string(ack)); err != nil {
		t.Fatal(err)
	}
	if dir := os.Getenv("NETPILOT_DATAGRAM_LAB_DIR"); dir != "" {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%02d-native.json", l.sequence)), []byte(raw), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return result
}

func runDatagramNativeLab(t *testing.T) {
	l := newDatagramNativeLab(t)
	for _, tc := range []struct{ host, network, address string }{{"echo4.example", "udp4", "198.51.100.10:0"}, {"echo6.example", "udp6", "[2001:db8::10]:0"}} {
		server, err := net.ListenPacket(tc.network, tc.address)
		if err != nil {
			t.Fatal(err)
		}
		defer server.Close()
		_ = server.SetDeadline(time.Now().Add(5 * time.Second))
		served := make(chan string, 2)
		go func() {
			for i := 0; i < 2; i++ {
				b := make([]byte, 128)
				n, from, err := server.ReadFrom(b)
				if err != nil {
					served <- "error:" + err.Error()
					return
				}
				served <- string(b[:n])
				_, _ = server.WriteTo(b[:n], from)
			}
		}()
		peer := server.LocalAddr().(*net.UDPAddr).AddrPort()
		front := datagramIngress(t, tc.host, peer)
		for i, label := range []string{"cold", "warm"} {
			client, err := net.Dial("udp4", front.LocalAddr().String())
			if err != nil {
				t.Fatal(err)
			}
			_ = client.SetDeadline(time.Now().Add(3 * time.Second))
			message := tc.host + ":" + label
			if _, err := client.Write([]byte(message)); err != nil {
				t.Fatal(err)
			}
			b := make([]byte, 128)
			n, err := client.Read(b)
			defer client.Close() // Keep source ports reserved until every association check completes.
			if err != nil || string(b[:n]) != message || <-served != message {
				t.Fatalf("complete UDP response %s: %v", message, err)
			}
			result := l.pump(t)
			if result.AcceptedCount != 1 {
				t.Fatalf("one actual exchange did not create one sample: %v", result)
			}
			var settled *contractv1.RuntimeTargetEvent
			for _, e := range l.lastRequest.Events {
				if e.Stage == "settled" {
					settled = e
				}
			}
			if settled == nil || settled.Disposition != "bidirectional_datagram" || settled.ActualAdapter != "DIRECT" || settled.DestinationIp != peer.Addr().String() || (settled.TargetEpoch == 0) != (i == 0) {
				t.Fatalf("wrong executed plan/target: %v", settled)
			}
			if i == 0 {
				snapshot := l.build(t)
				found := false
				for _, p := range snapshot.CatalogExecution.TargetPlans {
					if p.Binding.TargetIdentity.Value == tc.host && p.Binding.TargetIdentity.Protocol == routing.TargetUDP && p.Binding.TargetEpoch > 0 {
						found = true
					}
				}
				if !found {
					t.Fatal("actual UDP exchange did not publish a hot plan")
				}
			}
		}
	}
	duplicate := l.execute(t, "duplicate", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ReportRuntimeTargetEvidence{ReportRuntimeTargetEvidence: l.lastRequest}}).GetReportRuntimeTargetEvidence()
	if duplicate.AcceptedCount != 0 || duplicate.DuplicateCount != 1 {
		t.Fatalf("UDP replay renewed learning: %v", duplicate)
	}
	for _, host := range []string{"echo4.example", "echo6.example"} {
		var target *contractv1.RuntimeTargetIdentity
		for _, receipt := range duplicate.Receipts {
			if receipt.Target != nil && receipt.Target.Value == host {
				target = receipt.Target
			}
		}
		if target == nil {
			for _, e := range l.events {
				if e.Host == host {
					target = &contractv1.RuntimeTargetIdentity{Kind: "domain", Value: host, Port: e.DestinationPort, Protocol: "udp", Family: "any"}
					break
				}
			}
		}
		page := l.execute(t, "detail", &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ReadRuntimeTargetEvidence{ReadRuntimeTargetEvidence: &contractv1.ReadRuntimeTargetEvidenceRequest{Selector: &contractv1.ReadRuntimeTargetEvidenceRequest_FirstPage{FirstPage: &contractv1.RuntimeTargetEvidenceFirstPage{ProfileId: l.profile, Target: target, PageSize: 2}}}}}).GetReadRuntimeTargetEvidence()
		if len(page.Items) == 0 {
			t.Fatal("UDP target read empty")
		}
		for _, row := range page.Items {
			if row.Detail == nil || row.Detail.Level != "bidirectional" {
				t.Fatalf("UDP escaped its evidence layer: %v", row)
			}
		}
	}
	runDatagramQUICProof(t, l)
	t.Log("actual Core catalog -> native IPv4/IPv6 UDP -> bounded batch -> binary report -> hot plan -> native warm association -> binary detail passed")
}
