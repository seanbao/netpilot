//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	nativeconfig "github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	nativeDNS "github.com/metacubex/mihomo/dns"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
	D "github.com/miekg/dns"
	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"github.com/seanbao/netpilot/internal/runtimecatalog"
	"google.golang.org/protobuf/proto"
)

// Opt-in Linux socket lab. A separate user/network namespace provides actual
// native DIRECT sockets to a documentation address without touching host routes,
// borrowing a local-target exemption, replacing adapters, or using public traffic.
// This proves a host data-plane chain, not Android TUN performance or E4e's full matrix.
func TestDefaultTransferNativeMeasuredDownload(t *testing.T) {
	if direction := os.Getenv("NETPILOT_TRANSFER_LAB_CHILD"); direction != "" {
		runScopedMeasuredTransferLab(t, direction)
		return
	}
	for _, direction := range []string{"proxy_to_direct", "direct_to_proxy", "proxy_to_direct_metered", "direct_to_proxy_metered", "proxy_to_direct_degraded", "direct_to_proxy_degraded", "proxy_to_direct_progress_budget", "direct_to_proxy_progress_budget"} {
		t.Run(direction, func(t *testing.T) {
			t.Parallel()
			executable, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, "unshare", "-Urn", "sh", "-eu", "-c",
				`ip link set lo up
ip addr add 198.51.100.10/32 dev lo
ip addr add 198.51.100.11/32 dev lo
ip addr add 198.51.100.20/32 dev lo
ip addr add 198.51.100.21/32 dev lo
ip addr add 198.51.100.53/32 dev lo
exec "$@"`, "netpilot-transfer-lab", executable, "-test.run=^TestDefaultTransferNativeMeasuredDownload$", "-test.v")
			if dir := os.Getenv("NETPILOT_TRANSFER_LAB_DIR"); dir != "" {
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
			}
			cmd.Env = append(os.Environ(), "NETPILOT_TRANSFER_LAB_CHILD="+direction)
			output, err := cmd.CombinedOutput()
			if dir := os.Getenv("NETPILOT_TRANSFER_LAB_DIR"); dir != "" {
				if e := os.MkdirAll(dir, 0755); e != nil {
					t.Fatal(e)
				}
				if e := os.WriteFile(filepath.Join(dir, direction+".log"), output, 0644); e != nil {
					t.Fatal(e)
				}
			}
			if err != nil {
				t.Fatalf("isolated socket lab: %v\n%s", err, output)
			}
			t.Logf("%s", output)
		})
	}
}

type measuredTransferReceipt struct {
	ID             string `json:"id"`
	Host           string `json:"host"`
	Path           string `json:"path"`
	Origin         string `json:"origin"`
	Bytes          int    `json:"bytes"`
	SHA256         string `json:"sha256"`
	ElapsedMS      int64  `json:"elapsed_ms"`
	ReadPauseCount int    `json:"application_read_pause_count,omitempty"`
	ReadPauseNS    int64  `json:"application_read_pause_ns,omitempty"`
}

// Uniform, passive socket observations for every independent engine arm.
// Source path/HTTP/body receipts remain separate; requested addresses are not
// substituted for these actual accepted/dialed socket tuples.
type measuredTransferSourceSocketReceipt struct {
	ID, Host, Path, ObservedPeer, ObservedLocal string
	StartedUnixNS, FinishedUnixNS               int64
}

type measuredTransferProxySocketReceipt struct {
	ID, Authority, ClientLocal, ClientRemote, UpstreamLocal, UpstreamRemote string
	ObservedUnixNS                                                          int64
}

type measuredTransferLab struct {
	releaseHeld        chan struct{}
	heldOnce           sync.Once
	sessionStartMS     int64
	svc                *appservice.Service
	profile            string
	artifact           *model.PrepareTunnelArtifactResult
	owner              string
	events             chan tunnel.RouteAttemptObservation
	network            *model.RuntimeNetworkContextObservation
	receipts           []measuredTransferReceipt
	sourceSockets      []measuredTransferSourceSocketReceipt
	proxySockets       []measuredTransferProxySocketReceipt
	e4eEvidenceEnabled bool
	clientEvidence     []scopedE4EClientEvidence
	receiptReady       chan measuredTransferReceipt
	clients            []measuredTransferReceipt
	mu                 sync.Mutex
	roots              *x509.CertPool
	body               []byte
	fastPath           string
	accepted           []appservice.RuntimeTargetEvent
	changedDNS         atomic.Bool
	degradedPath       atomic.Bool
	reviewPhase        atomic.Uint32
	repeatedReview     bool
	transferReports    map[string]model.RuntimeObservation
	autoGroup          bool
	healthFastB        atomic.Bool
	dnsReplies         []measuredDNSReply
	// Immutable before listeners start; only the independent negative controls set these.
	sourceBodyDelay       *time.Duration
	clientBodyDelay       time.Duration
	progressBudget        bool
	scopedProgress        bool
	progressRelease       chan struct{}
	progressReleaseOnce   sync.Once
	progressStopPublished bool
	groupTransition       bool
	scoped                *scopedRepeatedResourceLab
	lateCohort            *nativeLateCohortProgress
}

type measuredDNSReply struct {
	Name    string `json:"name"`
	Address string `json:"address"`
}

func newMeasuredTransferLab(t *testing.T, direction string, scoped bool) (*measuredTransferLab, string, map[string]C.Proxy) {
	t.Helper()
	catalogReadFixture(t, 0)
	isolateTemporaryTargetNativeFence(t)
	original, fast := "AUTO", "DIRECT"
	metered := strings.HasSuffix(direction, "_metered")
	autoGroup := strings.HasSuffix(direction, "_autogroup")
	repeatedReview := strings.HasSuffix(direction, "_repeated")
	progressBudget := strings.HasSuffix(direction, "_progress_budget")
	baseDirection := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(direction, "_metered"), "_degraded"), "_autogroup"), "_repeated"), "_progress_budget")
	baseDirection = strings.TrimSuffix(strings.TrimSuffix(baseDirection, "_late_cohort"), "_late_collect")
	if baseDirection != "proxy_to_direct" && baseDirection != "direct_to_proxy" {
		t.Fatal("unknown transfer lab direction", direction)
	}
	if baseDirection == "direct_to_proxy" {
		original, fast = "DIRECT", "AUTO"
	}
	lab := &measuredTransferLab{releaseHeld: make(chan struct{}), receiptReady: make(chan measuredTransferReceipt, 64), sessionStartMS: time.Now().UnixMilli(), svc: appservice.New(), owner: "rm1:" + strings.Repeat("c", 32) + ":1", events: make(chan tunnel.RouteAttemptObservation, 512),
		network: &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 7, Revision: 3, Transport: "wifi", IPv4Available: true, DNSEpoch: 3, RouteEpoch: 3},
		body:    bytes.Repeat([]byte("actual measured download content\n"), 32768), fastPath: fast, autoGroup: autoGroup, repeatedReview: repeatedReview,
		progressBudget: progressBudget, scopedProgress: scoped && progressBudget, progressRelease: make(chan struct{})}
	if strings.HasSuffix(direction, "_late_cohort") || strings.HasSuffix(direction, "_late_collect") {
		lab.lateCohort = &nativeLateCohortProgress{CompletedComparison: strings.HasSuffix(direction, "_late_cohort")}
		lab.body = bytes.Repeat(lab.body, 2)
	}
	if metered {
		lab.network.Transport, lab.network.Metered = "cellular", true
	}
	t.Cleanup(func() { _ = lab.svc.Close() })
	lab.startDNS(t)
	lab.startServers(t)
	t.Cleanup(func() { lab.heldOnce.Do(func() { close(lab.releaseHeld) }) })
	t.Cleanup(func() { lab.progressReleaseOnce.Do(func() { close(lab.progressRelease) }) })
	yaml := fmt.Sprintf(`mode: rule
dns:
  enable: true
  ipv6: false
  nameserver: [udp://198.51.100.53:53]
  default-nameserver: [198.51.100.53]
proxies:
  - name: test-node
    type: http
    server: 198.51.100.20
    port: 3128
proxy-groups:
  - name: AUTO
    type: select
    proxies: [test-node]
rules:
  - DOMAIN,download.example,%s
  - DOMAIN,proxy-only.example,AUTO
  - MATCH,REJECT
`, original)
	if autoGroup {
		yaml = strings.Replace(yaml, "proxy-groups:", "  - name: test-node-b\n    type: http\n    server: 198.51.100.20\n    port: 3129\nproxy-groups:", 1)
		yaml = strings.Replace(yaml, "    type: select\n    proxies: [test-node]", "    type: url-test\n    url: http://198.51.100.20:8080/health\n    interval: 0\n    tolerance: 0\n    proxies: [test-node, test-node-b]", 1)
	}
	if scoped || repeatedReview || progressBudget || lab.lateCohort != nil {
		e4ePrepareBuiltin(t, lab, yaml)
	} else {
		profile, err := lab.svc.SaveProfile(context.Background(), model.ImportProfileRequest{SourceName: "default-download.yaml", Content: yaml})
		if err != nil {
			t.Fatal(err)
		}
		lab.profile = profile.ID
		config, err := lab.svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profile.ID})
		if err != nil {
			t.Fatal(err)
		}
		truth := true
		lab.artifact, err = lab.svc.PrepareTunnelArtifact(context.Background(), model.PrepareTunnelArtifactRequest{ProfileID: profile.ID, MinimumStateVersion: config.StateVersion, Target: model.TunnelArtifactTargetMihomo, SmartRouting: &truth,
			HostExecutionCapability: &model.TunnelArtifactHostExecutionCapability{CapabilityID: "netpilot.android.mihomo", Revision: 1, Platform: model.HostPlatformAndroid, IngressMode: model.TunnelArtifactIngressModeTun,
				Tun: &model.TunnelArtifactTunExecutionCapability{Addresses: []string{"172.19.0.1/30"}, MTU: 9000, DNSCaptureMode: model.TunnelArtifactDNSCaptureModeHijack, DNSAddresses: []string{"172.19.0.2"}, AutoRoute: &truth, StrictRoute: &truth, Stack: "system"}, RouteAutoDetectInterface: &truth, RuleSetPolicy: model.TunnelArtifactRuleSetPolicyEngineManagedRemote, OwnerRuleResolution: model.TunnelArtifactOwnerRuleResolutionUnavailable}})
		if err != nil {
			t.Fatal(err)
		}
	}
	parsed, err := nativeconfig.Parse([]byte(lab.artifact.ConfigYAML))
	if err != nil {
		t.Fatal(err)
	}
	resolver.DefaultHosts = resolver.NewHosts(parsed.Hosts)
	dns := nativeDNS.NewResolver(nativeDNS.Config{Main: parsed.DNS.NameServer, Default: parsed.DNS.DefaultNameserver})
	previousResolver, previousDirect := resolver.DefaultResolver, resolver.DirectHostResolver
	resolver.DefaultResolver, resolver.DirectHostResolver = dns.Resolver, dns.Resolver
	t.Cleanup(func() {
		dns.ResetConnection()
		resolver.DefaultResolver, resolver.DirectHostResolver = previousResolver, previousDirect
	})
	tunnel.UpdateProxies(parsed.Proxies, parsed.Providers)
	tunnel.UpdateRules(parsed.Rules, parsed.SubRules, parsed.RuleProviders)
	if autoGroup {
		lab.probeAutomaticGroup(t, parsed.Proxies, false)
	}
	operations.Lock()
	noteDNSLoadedArtifact(lab.artifact.ConfigYAML)
	operations.Unlock()
	if _, err := BindRouteAuthorityOwnerJSON(lab.owner, "sha256:"+lab.artifact.ConfigHash); err != nil {
		t.Fatal(err)
	}
	return lab, original, parsed.Proxies
}

func runMeasuredTransferLab(t *testing.T, direction string) {
	lab, original, proxies := newMeasuredTransferLab(t, direction, false)
	fast := lab.fastPath
	degradation := strings.HasSuffix(direction, "_degraded")
	tunnel.OnInnerLoading()
	defer tunnel.OnSuspend()
	tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)
	defer tunnel.ClearRouteResolutionSelector()
	if err := tunnel.SetRouteAttemptObserver(func(e tunnel.RouteAttemptObservation) { lab.events <- e }); err != nil {
		t.Fatal(err)
	}
	defer tunnel.SetRouteAttemptObserver(routeAttemptObservations.offer)
	lab.build(t)
	finishHeld := lab.openHeld(t, original)
	var baseline []measuredTransferReceipt
	for i := 0; i < 3; i++ {
		r := lab.download(t, "download.example", fmt.Sprintf("baseline-%d", i), true)
		if r.Path != original {
			t.Fatalf("baseline %d changed early: %+v", i, r)
		}
		baseline = append(baseline, r)
		next := lab.build(t)
		if i < 2 && len(next.CatalogExecution.TargetPlans) > 0 && next.CatalogExecution.TargetPlans[0].TransferTrial != nil {
			t.Fatal("issued before three real samples")
		}
	}
	trialSnapshot := lab.build(t)
	hot := lab.targetPlan(t, trialSnapshot)
	if hot.TransferTrial == nil || routePlanPathTag(hot.TransferTrial.Candidate) != fast {
		t.Fatalf("real measured baseline did not issue default trial: %+v", hot)
	}
	if hot.TransferTrial.MaxNewConnections != 3 || hot.TransferTrial.MaxConcurrentConnections != 1 {
		t.Fatalf("default trial cannot collect the required three independent samples: %+v", hot.TransferTrial)
	}
	trialID := hot.TransferTrial.IdentitySHA256
	if lab.lateCohort != nil {
		lab.checkLateCohortProgress(t, direction, original, fast, hot, finishHeld)
		return
	}
	if lab.progressBudget {
		lab.checkTrialProgressBudget(t, direction, original, fast, *hot.TransferTrial, finishHeld)
		return
	}
	for i := 0; i < 3; i++ {
		r := lab.download(t, "download.example", fmt.Sprintf("trial-%d", i), true)
		if r.Path != fast {
			t.Fatalf("actual trial did not use candidate: %+v", r)
		}
		last := lab.accepted[len(lab.accepted)-1]
		if last.TransferTrialIdentitySHA256 != trialID {
			t.Fatal("real trial event lost admission marker", last)
		}
		next := lab.build(t)
		hot = lab.targetPlan(t, next)
		if i < 2 && routePlanPathTag(hot.Plan.Primary) != original {
			t.Fatalf("partial comparison changed primary after trial %d: %+v", i, hot)
		}
	}
	if routePlanPathTag(hot.Plan.Primary) != fast || hot.Plan.ReasonCode != routing.RoutePlanReasonTargetTransfer || hot.TransferTrial != nil {
		t.Fatalf("measured samples failed comparative promotion: %+v", hot)
	}
	if lab.repeatedReview {
		lab.checkRepeatedTransferReview(t, direction, original, fast, finishHeld)
		return
	}
	if lab.autoGroup {
		guard := hot.TransferPathGuard
		lab.checkAutomaticGroupBeforeDial(t, direction, proxies, finishHeld)
		if os.Getenv("NETPILOT_RELEARN_LAB_CHILD") != "" {
			if guard == nil {
				t.Fatal("missing original cohort guard")
			}
			lab.checkFreshTransferCohort(t, direction, *guard, original, fast)
		}
		return
	}
	var warm []measuredTransferReceipt
	for i := 0; i < 20; i++ {
		r := lab.download(t, "download.example", fmt.Sprintf("adopted-%d", i), true)
		if r.Path != fast {
			t.Fatal("canonical preference not adopted by actual socket", r)
		}
		last := lab.accepted[len(lab.accepted)-1]
		if last.TransferTrialIdentitySHA256 != "" {
			t.Fatal("adopted flow still consumed trial credit")
		}
		warm = append(warm, r)
		other := lab.download(t, "proxy-only.example", fmt.Sprintf("other-%d", i), false)
		if other.Path != "AUTO" {
			t.Fatal("unrelated proxy target was rerouted", other)
		}
		lab.build(t)
	}
	expectedReceipts := 47
	var rateChange map[string]any
	if degradation {
		before := lab.targetPlan(t, lab.build(t))
		lab.degradedPath.Store(true)
		slow := []measuredTransferReceipt{}
		for i := 0; i < 3; i++ {
			r := lab.download(t, "download.example", fmt.Sprintf("same-path-slow-%d", i), true)
			if r.Path != fast || r.ElapsedMS <= baseline[0].ElapsedMS {
				t.Fatalf("controlled same-path degradation did not occur: %+v", r)
			}
			slow = append(slow, r)
			after := lab.targetPlan(t, lab.build(t))
			if !reflect.DeepEqual(before.Binding, after.Binding) {
				t.Fatal("same-node speed change unexpectedly changed target or rule binding")
			}
			if i < 2 && after.Plan.Primary != before.Plan.Primary {
				t.Fatal("one or two changed-rate samples triggered a route change")
			}
			if i == 2 && after.Plan.Primary == before.Plan.Primary {
				t.Fatalf("three slower complete downloads on the same real path left the stale preference active: %+v", slow)
			}
			if after.TransferTrial != nil {
				t.Fatal("speed review refilled the existing trial allowance")
			}
		}
		rateChange = map[string]any{"same_binding": true, "same_node_and_destination": true, "slow_downloads": slow, "stale_preference_retired": true}
		expectedReceipts += 3
		after := lab.download(t, "download.example", "after-rate-review", true)
		if after.Path != baseline[0].Path || after.ElapsedMS >= slow[0].ElapsedMS {
			t.Fatalf("new complete download did not return to the better original path: %+v", after)
		}
		rateChange["after_review_download"] = after
		expectedReceipts++
		lab.checkRetiredTransferRead(t, direction)
	}
	var addressChange map[string]any
	if fast == "DIRECT" && !degradation {
		before := lab.targetPlan(t, lab.build(t))
		if before.Plan.ReasonCode != routing.RoutePlanReasonTargetTransfer {
			t.Fatal("comparison expired before address-change experiment")
		}
		// This is a real socket to a second namespace address, with the same
		// domain, rule, catalog and body. No configuration reload or fabricated
		// native event retires the comparison. The real UDP resolver returns a
		// new zero-TTL answer; neither resolver nor its cache is replaced here.
		lab.changedDNS.Store(true)
		changed := lab.downloadAt(t, "download.example", "new-address", true, "198.51.100.11")
		last := lab.accepted[len(lab.accepted)-1]
		if changed.Path != "DIRECT" || changed.Origin != "198.51.100.11:443" || last.DestinationIP != "198.51.100.11" || last.TransferTrialIdentitySHA256 != "" {
			t.Fatalf("new requested/actual address not proven: receipt=%+v event=%+v", changed, last)
		}
		after := lab.targetPlan(t, lab.build(t))
		if !reflect.DeepEqual(before.Binding, after.Binding) || after.Plan.ReasonCode == routing.RoutePlanReasonTargetTransfer || after.TransferTrial != nil {
			t.Fatalf("actual address change did not retire comparison under the same binding: %+v", after)
		}
		other := lab.download(t, "proxy-only.example", "other-after-address-change", false)
		if other.Path != "AUTO" {
			t.Fatal("address retirement changed an unrelated target", other)
		}
		addressChange = map[string]any{"client_receipt": changed, "same_observed_binding": true,
			"comparison_retired": true, "new_trial_published": false, "after_reason": after.Plan.ReasonCode}
		expectedReceipts += 2
	}
	finishHeld()
	lab.verifyMeasuredResources(t, direction, baseline, warm, expectedReceipts, addressChange, rateChange)
}

func (lab *measuredTransferLab) verifyMeasuredResources(t *testing.T, direction string, baseline, warm []measuredTransferReceipt, expectedReceipts int, addressChange, rateChange map[string]any) {
	t.Helper()
	for _, b := range baseline {
		for _, w := range warm {
			if w.ElapsedMS*100 >= b.ElapsedMS*75 {
				t.Fatalf("complete-resource gain below 25%%: baseline=%dms warm=%dms", b.ElapsedMS, w.ElapsedMS)
			}
		}
	}
	lab.mu.Lock()
	receipts := append([]measuredTransferReceipt(nil), lab.receipts...)
	dnsReplies := append([]measuredDNSReply(nil), lab.dnsReplies...)
	lab.mu.Unlock()
	if addressChange != nil {
		observedNewAnswer := false
		for _, reply := range dnsReplies {
			observedNewAnswer = observedNewAnswer || reply.Name == "download.example." && reply.Address == "198.51.100.11"
		}
		if !observedNewAnswer {
			t.Fatal("address changed without a real resolver answer")
		}
	}
	if len(receipts) != expectedReceipts {
		t.Fatalf("unexpected request count: %d; possible replay or missing request", len(receipts))
	}
	byID := map[string]measuredTransferReceipt{}
	for _, r := range receipts {
		if _, exists := byID[r.ID]; exists {
			t.Fatal("business request replayed", r.ID)
		}
		byID[r.ID] = r
	}
	if len(lab.clients) != len(receipts) {
		t.Fatalf("unmatched client/server completions: %d/%d", len(lab.clients), len(receipts))
	}
	for _, r := range lab.clients {
		server, ok := byID[r.ID]
		if !ok || server.Host != r.Host || server.Path != r.Path || server.Origin != r.Origin || server.Bytes != r.Bytes || server.SHA256 != r.SHA256 {
			t.Fatalf("server/client disagreement: %+v %+v", server, r)
		}
	}
	t.Logf("actual socket comparison %s: baseline=%+v adopted=%+v", direction, baseline, warm)
	if dir := os.Getenv("NETPILOT_TRANSFER_LAB_DIR"); dir != "" {
		data, err := json.MarshalIndent(map[string]any{"direction": direction, "network_context": lab.network, "body_sha256": fmt.Sprintf("%x", sha256.Sum256(lab.body)), "baseline": baseline, "adopted": warm, "address_change": addressChange, "rate_change": rateChange, "dns_replies": dnsReplies, "client_receipts": lab.clients, "server_receipts": receipts, "evidence": "isolated Linux native TCP/TLS/HTTP with supplied network context; not Android TUN, real cellular traffic or full E4e matrix"}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, direction+".json"), data, 0644); err != nil {
			t.Fatal(err)
		}
	}
}

// Export the actual Core response reached by the complete-resource experiment,
// so the UI test reads the same retirement facts instead of relabeling a sample.
func (lab *measuredTransferLab) checkRetiredTransferRead(t *testing.T, direction string) {
	t.Helper()
	version, fingerprint, id, deadline := contractv1.ProtocolVersion, contractv1.SchemaFingerprint, "actual-rate-review-read", time.Now().Add(time.Minute).UnixMilli()
	operation := &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_ReadRuntimeTargetEvidence{ReadRuntimeTargetEvidence: &contractv1.ReadRuntimeTargetEvidenceRequest{
		Selector: &contractv1.ReadRuntimeTargetEvidenceRequest_FirstPage{FirstPage: &contractv1.RuntimeTargetEvidenceFirstPage{ProfileId: lab.profile, PageSize: 1,
			Target: &contractv1.RuntimeTargetIdentity{Kind: "domain", Value: "download.example", Port: 443, Protocol: "tcp", Family: "any"}}}}}}
	input, err := proto.Marshal(&contractv1.RequestEnvelope{ProtocolVersion: &version, SchemaFingerprint: &fingerprint, RequestId: &id, DeadlineUnixMs: &deadline, Request: &contractv1.RequestEnvelope_Execute{Execute: operation}})
	if err != nil {
		t.Fatal(err)
	}
	output := controlv1.NewExecutor(lab.svc).Execute(context.Background(), input)
	var response contractv1.ResponseEnvelope
	if err := proto.Unmarshal(output, &response); err != nil || response.GetError() != nil {
		t.Fatal("review read", err, response.GetError())
	}
	page := response.GetExecute().GetReadRuntimeTargetEvidence()
	if len(page.GetItems()) != 1 {
		t.Fatal("review read row missing", page)
	}
	v := page.Items[0].Transfer
	if v == nil || v.State != "preference_retired" || len(v.ReviewPaths) != 1 || v.ReviewPaths[0].SampleCount != 3 || v.ReviewPaths[0].TrialSampleCount != 0 || len(v.Paths) != 2 {
		t.Fatal("real review read lost original and follow-up cohorts", v)
	}
	if dir := os.Getenv("NETPILOT_TRANSFER_REVIEW_FIXTURE_DIR"); dir != "" && direction == "proxy_to_direct_degraded" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		for suffix, data := range map[string][]byte{"request": input, "response": output} {
			if err := os.WriteFile(filepath.Join(dir, "retired."+suffix+".pb"), data, 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func (lab *measuredTransferLab) startDNS(t *testing.T) {
	t.Helper()
	conn, err := net.ListenPacket("udp4", "198.51.100.53:53")
	if err != nil {
		t.Fatal(err)
	}
	ready, done := make(chan struct{}), make(chan error, 1)
	server := &D.Server{PacketConn: conn, NotifyStartedFunc: func() { close(ready) }, Handler: D.HandlerFunc(func(w D.ResponseWriter, query *D.Msg) {
		reply := new(D.Msg)
		reply.SetReply(query)
		for _, question := range query.Question {
			if question.Qtype != D.TypeA {
				continue
			}
			if question.Name != "download.example." && question.Name != "proxy-only.example." {
				reply.Rcode = D.RcodeNameError
				continue
			}
			address := "198.51.100.10"
			if question.Name == "download.example." && lab.changedDNS.Load() {
				address = "198.51.100.11"
			}
			// TTL0 intentionally excludes cached-answer timing from this cohort
			// experiment. Cache expiry and stale DNS recovery have separate tests.
			reply.Answer = append(reply.Answer, &D.A{Hdr: D.RR_Header{Name: question.Name, Rrtype: D.TypeA, Class: D.ClassINET, Ttl: 0}, A: net.ParseIP(address)})
			lab.mu.Lock()
			lab.dnsReplies = append(lab.dnsReplies, measuredDNSReply{Name: question.Name, Address: address})
			lab.mu.Unlock()
		}
		_ = w.WriteMsg(reply)
	})}
	go func() { done <- server.ActivateAndServe() }()
	select {
	case <-ready:
	case err := <-done:
		t.Fatalf("DNS server startup: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("DNS server did not start")
	}
	t.Cleanup(func() {
		_ = server.Shutdown()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("DNS server did not stop")
		}
	})
}

func (lab *measuredTransferLab) startServers(t *testing.T) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "NetPilot isolated transfer lab"}, DNSNames: []string{"download.example", "proxy-only.example"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	lab.roots = x509.NewCertPool()
	lab.roots.AddCert(parsed)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Context().Value(http.LocalAddrContextKey).(net.Addr).String()
		path := "DIRECT"
		if strings.HasPrefix(r.RemoteAddr, "198.51.100.20:") || strings.HasPrefix(r.RemoteAddr, "198.51.100.21:") {
			path = "AUTO"
		}
		body := lab.body
		host := strings.Split(r.Host, ":")[0]
		if host == "proxy-only.example" {
			if path != "AUTO" {
				http.Error(w, "proxy required", 403)
				return
			}
			body = []byte("proxy-only target content")
		}
		held := r.URL.Path == "/held"
		if held {
			body = []byte("held original connection content")
		}
		start := time.Now()
		if lab.progressBudget && r.Header.Get("X-Lab-Request") == "progress-budget" && !lab.scopedProgress {
			// The request is received on the trial socket, but no HTTP headers
			// are sent until Core withdraws its remaining trial allowance.
			select {
			case <-lab.progressRelease:
			case <-r.Context().Done():
				return
			}
		}
		w.Header().Set("Content-Length", fmt.Sprint(len(body)))
		w.Header().Set("X-Lab-Path", path)
		w.Header().Set("X-Lab-Origin", origin)
		delay := 62500 * time.Microsecond
		if path != lab.fastPath {
			delay *= 2
		} else if lab.degradedPath.Load() {
			// A 2x reversal clears the existing conservative Rank margin even
			// with phase differences in the initial three active windows.
			delay *= 4
		}
		if phase := lab.reviewPhase.Load(); phase != 0 {
			delay = 62500 * time.Microsecond
			if path == lab.fastPath {
				delay *= 4
			} else if phase >= 2 {
				delay *= 8
			} else {
				delay *= 2
			}
		}
		if lab.sourceBodyDelay != nil {
			delay = *lab.sourceBodyDelay
		}
		if held {
			if _, err := w.Write(body[:1]); err != nil {
				return
			}
			w.(http.Flusher).Flush()
			select {
			case <-lab.releaseHeld:
			case <-r.Context().Done():
				return
			}
			if _, err := w.Write(body[1:]); err != nil {
				return
			}
			w.(http.Flusher).Flush()
		}
		offset := 0
		if lab.scopedProgress && r.Header.Get("X-Lab-Request") == "progress-budget" {
			// Tiny writes keep native progress observable while the same TLS request stalls.
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
			ticker := time.NewTicker(4 * time.Second)
			defer ticker.Stop()
		waitForStop:
			for {
				select {
				case <-lab.progressRelease:
					break waitForStop
				case <-r.Context().Done():
					return
				case <-ticker.C:
					if _, err := w.Write(body[offset : offset+1]); err != nil {
						return
					}
					offset++
					w.(http.Flusher).Flush()
				}
			}
		}
		for ; !held && offset < len(body); offset += 16384 {
			if offset > 0 && host != "proxy-only.example" {
				chunkDelay := delay
				if lab.lateCohort != nil && r.Header.Get("X-Lab-Request") == "late-cohort" && offset >= 1<<20 {
					chunkDelay = 500 * time.Millisecond
				}
				time.Sleep(chunkDelay)
			}
			end := offset + 16384
			if end > len(body) {
				end = len(body)
			}
			if _, err := w.Write(body[offset:end]); err != nil {
				return
			}
			w.(http.Flusher).Flush()
		}
		receipt := measuredTransferReceipt{ID: r.Header.Get("X-Lab-Request"), Host: host, Path: path, Origin: origin, Bytes: len(body), SHA256: fmt.Sprintf("%x", sha256.Sum256(body)), ElapsedMS: time.Since(start).Milliseconds()}
		lab.mu.Lock()
		lab.receipts = append(lab.receipts, receipt)
		lab.sourceSockets = append(lab.sourceSockets, measuredTransferSourceSocketReceipt{ID: receipt.ID, Host: host, Path: path,
			ObservedPeer: r.RemoteAddr, ObservedLocal: origin, StartedUnixNS: start.UnixNano(), FinishedUnixNS: time.Now().UnixNano()})
		lab.mu.Unlock()
		lab.receiptReady <- receipt
	})}
	t.Cleanup(func() { server.Close() })
	for _, address := range []string{"198.51.100.10:443", "198.51.100.11:443"} {
		listener, err := tls.Listen("tcp4", address, &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS12})
		if err != nil {
			t.Fatal(err)
		}
		go server.Serve(listener)
	}
	ports := []int{3128}
	if lab.autoGroup {
		ports = append(ports, 3129)
		lab.startGroupHealthServer(t)
	}
	for index, port := range ports {
		proxyListener, err := net.Listen("tcp4", fmt.Sprintf("198.51.100.20:%d", port))
		if err != nil {
			t.Fatal(err)
		}
		proxy := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			health := lab.autoGroup && r.Host == "198.51.100.20:8080"
			if r.Method != "CONNECT" || (!health && r.Host != "download.example:443" && r.Host != "proxy-only.example:443" && r.Host != "198.51.100.10:443") {
				http.Error(w, "unexpected authority", 403)
				return
			}
			local, destination := "198.51.100.20", "198.51.100.10:443"
			if index == 1 {
				local = "198.51.100.21"
			}
			if health {
				destination = "198.51.100.20:8080"
			}
			dialer := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(local)}, Timeout: time.Second}
			upstream, err := dialer.Dial("tcp4", destination)
			if err != nil {
				http.Error(w, "unavailable", 502)
				return
			}
			defer upstream.Close()
			client, rw, err := w.(http.Hijacker).Hijack()
			if err != nil {
				return
			}
			defer client.Close()
			lab.mu.Lock()
			lab.proxySockets = append(lab.proxySockets, measuredTransferProxySocketReceipt{ID: fmt.Sprintf("connect-%d", len(lab.proxySockets)+1), Authority: r.Host,
				ClientLocal: client.LocalAddr().String(), ClientRemote: client.RemoteAddr().String(),
				UpstreamLocal: upstream.LocalAddr().String(), UpstreamRemote: upstream.RemoteAddr().String(), ObservedUnixNS: time.Now().UnixNano()})
			lab.mu.Unlock()
			_ = client.SetDeadline(time.Now().Add(5 * time.Minute))
			_ = upstream.SetDeadline(time.Now().Add(5 * time.Minute))
			_, _ = rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
			_ = rw.Flush()
			done := make(chan struct{})
			go func() { _, _ = io.Copy(upstream, rw); _ = upstream.Close(); close(done) }()
			_, _ = io.Copy(client, upstream)
			_ = client.Close()
			<-done
		})}
		go proxy.Serve(proxyListener)
		t.Cleanup(func() { proxy.Close() })
	}
}

func (lab *measuredTransferLab) build(t *testing.T) routing.RoutePlanSnapshot {
	t.Helper()
	ctx := context.Background()
	config, err := lab.svc.RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: lab.profile})
	if err != nil {
		t.Fatal(err)
	}
	executor := controlv1.NewExecutor(lab.svc)
	executor.RuntimeCatalogReader = runtimecatalog.NewReader(runtimecatalog.NativePort{TransferPathRetirements: ReadRuntimeTransferPathRetirementsJSON, Owner: RouteAuthorityOwnerJSON, Begin: BeginRouteAuthorityCatalogReadJSON, Page: ReadRouteAuthorityCatalogPageJSON, Validate: ValidateRouteAuthorityCatalogReadJSON})
	transport := contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_WIFI
	if lab.network.Metered {
		transport = contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_CELLULAR
	}
	operation := &contractv1.ExecuteRequest{Operation: &contractv1.ExecuteRequest_BuildRoutePlanSnapshot{BuildRoutePlanSnapshot: &contractv1.BuildRoutePlanSnapshotRequest{ArtifactSha256: "sha256:" + lab.artifact.ConfigHash, Context: &contractv1.RuntimePathPlanningContext{ProfileId: lab.profile, ExpectedStateVersion: &contractv1.StateVersion{Lineage: config.StateVersion.Lineage, Generation: config.StateVersion.Generation}, NetworkContext: &contractv1.RuntimeNetworkContextSnapshot{AndroidNetworkGeneration: 7, Revision: 3, Transport: transport, Metered: lab.network.Metered, Ipv4Available: true, DnsEpoch: 3, RouteEpoch: 3}}}}}
	version, fingerprint, id, deadline := contractv1.ProtocolVersion, contractv1.SchemaFingerprint, "actual-download-plan", time.Now().Add(time.Minute).UnixMilli()
	input, _ := proto.Marshal(&contractv1.RequestEnvelope{ProtocolVersion: &version, SchemaFingerprint: &fingerprint, RequestId: &id, DeadlineUnixMs: &deadline, Request: &contractv1.RequestEnvelope_Execute{Execute: operation}})
	var output contractv1.ResponseEnvelope
	if err := proto.Unmarshal(executor.Execute(ctx, input), &output); err != nil || output.GetError() != nil {
		t.Fatal("actual Core plan failed", err, output.GetError())
	}
	canonical := output.GetExecute().GetBuildRoutePlanSnapshot().GetCanonicalSnapshotJson()
	snapshot, err := routing.ParseCanonicalRoutePlanSnapshot(canonical)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InstallRoutePlanSnapshotForOwnerJSON(string(canonical), lab.owner); err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func (lab *measuredTransferLab) targetPlan(t *testing.T, s routing.RoutePlanSnapshot) routing.RouteCatalogTargetPlan {
	t.Helper()
	for _, p := range s.CatalogExecution.TargetPlans {
		if p.Binding.TargetIdentity.Value == "download.example" {
			return p
		}
	}
	t.Fatal("no actual target plan")
	return routing.RouteCatalogTargetPlan{}
}

func (lab *measuredTransferLab) pump(t *testing.T) {
	if lab.groupTransition {
		lab.pumpGroupTransition(t)
		return
	}
	if lab.scoped != nil {
		lab.scoped.pump(t, false)
		return
	}
	t.Helper()
	var events []appservice.RuntimeTargetEvent
	for len(lab.events) > 0 {
		e := <-lab.events
		if e.Stage != "settled" {
			continue
		}
		wire, _ := json.Marshal(e)
		var value appservice.RuntimeTargetEvent
		if err := json.Unmarshal(wire, &value); err != nil {
			t.Fatal(err)
		}
		events = append(events, value)
	}
	if len(events) > 0 {
		report, err := lab.svc.ReportRuntimeTargetEvidence(context.Background(), appservice.RuntimeTargetReportRequest{ExpectedOwnerEpoch: lab.owner, ProfileID: lab.profile, ArtifactSHA256: "sha256:" + lab.artifact.ConfigHash, NowUnixMS: time.Now().UnixMilli(), Events: events, NetworkContext: lab.network})
		if err != nil || report.AcceptedCount != uint32(len(events)) {
			t.Fatalf("actual events rejected: %+v %v events=%+v", report, err, events)
		}
		lab.accepted = append(lab.accepted, events...)
	}
	raw, err := ConnectionsJSON()
	if err != nil {
		t.Fatal(err)
	}
	var snapshot struct {
		Connections []struct {
			ID       string `json:"id"`
			Metadata struct {
				Host                   string `json:"host"`
				DestinationIP          string `json:"destinationIP"`
				DestinationPort        string `json:"destinationPort"`
				RouteAttemptOwnerEpoch string `json:"routeAttemptOwnerEpoch"`
				RouteAttemptID         string `json:"routeAttemptId"`
			} `json:"metadata"`
			Upload          int64                      `json:"upload"`
			Download        int64                      `json:"download"`
			Start           time.Time                  `json:"start"`
			ClosedAt        *time.Time                 `json:"closedAt"`
			Chain           []string                   `json:"chains"`
			Rule            string                     `json:"rule"`
			TransferWindows []statistic.TransferWindow `json:"transferWindows"`
		} `json:"connections"`
	}
	if err := json.Unmarshal([]byte(raw), &snapshot); err != nil {
		t.Fatal(err)
	}
	for _, info := range snapshot.Connections {
		m := info.Metadata
		if m.RouteAttemptOwnerEpoch != lab.owner || len(info.TransferWindows) == 0 {
			continue
		}
		destination := m.DestinationIP
		if destination == "" {
			destination = m.Host
		}
		observation := model.RuntimeObservation{ID: info.ID, ProfileID: lab.profile, State: "active", Network: "tcp", Host: m.Host, Destination: net.JoinHostPort(destination, m.DestinationPort), Rule: info.Rule, Chain: append([]string(nil), info.Chain...), CreatedAt: info.Start.Unix(), ObservedAt: time.Now().Unix(), UploadBytes: info.Upload, DownloadBytes: info.Download, Transfer: &model.RuntimeTransferObservation{NativeOwnerEpoch: m.RouteAttemptOwnerEpoch, AttemptID: m.RouteAttemptID}}
		if len(info.Chain) > 0 {
			observation.Outbound = info.Chain[len(info.Chain)-1]
		}
		if info.ClosedAt != nil {
			observation.State = "closed"
			observation.ClosedAt = info.ClosedAt.Unix()
		}
		for _, w := range info.TransferWindows {
			observation.Transfer.Windows = append(observation.Transfer.Windows, model.RuntimeTransferWindow{Sequence: int64(w.Sequence), StartedUnixNS: w.StartedUnixNS, ObservedUnixNS: w.ObservedUnixNS, ElapsedNS: w.ElapsedNS, UploadStartBytes: w.UploadStartBytes, UploadEndBytes: w.UploadEndBytes, DownloadStartBytes: w.DownloadStartBytes, DownloadEndBytes: w.DownloadEndBytes, Terminal: w.Terminal})
		}
		if lab.repeatedReview {
			if lab.transferReports == nil {
				lab.transferReports = make(map[string]model.RuntimeObservation)
			}
			lab.transferReports[m.RouteAttemptID] = observation
		}
		report, err := lab.svc.ReportRuntimeObservationsWithEvidence(context.Background(), model.ReportRuntimeObservationRequest{ProfileID: lab.profile, Observations: []model.RuntimeObservation{observation}, Provenance: &model.RuntimeEvidenceProvenance{ProfileID: lab.profile, TunnelSession: model.RuntimeEvidenceTunnelSession{OpaqueID: strings.Repeat("a", 64), Generation: 1, Revision: 1, UpdatedUnixMS: lab.sessionStartMS}, TunnelArtifact: model.RuntimeEvidenceTunnelArtifact{ConfigSHA256: lab.artifact.ConfigHash, SourceStateVersion: lab.artifact.SourceStateVersion}, Producer: model.RuntimeEvidenceProducerRef{Kind: model.RuntimeEvidenceProducerConnectionMonitor, OpaqueID: strings.TrimSuffix(lab.owner, ":1"), Generation: 1}}})
		if err != nil || report.AcceptedCount+report.DuplicateCount != 1 {
			t.Fatalf("actual tracker report rejected: %+v %v observation=%+v", report, err, observation)
		}
	}
}

func (lab *measuredTransferLab) download(t *testing.T, host, id string, large bool) measuredTransferReceipt {
	return lab.downloadAt(t, host, id, large, "198.51.100.10")
}

func (lab *measuredTransferLab) downloadAt(t *testing.T, host, id string, large bool, address string) measuredTransferReceipt {
	t.Helper()
	start := time.Now()
	client, ingress := net.Pipe()
	done := make(chan struct{})
	metadata := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: host, DstIP: netip.MustParseAddr(address), DstPort: 443, SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: 33001}
	if lab.scoped != nil {
		lab.scoped.ensureSource(t)
		metadata.DNSMode = C.DNSNormal
		lab.scoped.metadataByID[id] = metadata
	}
	go func() {
		tunnel.Tunnel.HandleTCPConn(ingress, metadata)
		close(done)
	}()
	defer client.Close()
	// The controlled reversal resource takes about 16 seconds by design.
	// Keep the experiment bounded while allowing its complete body to arrive.
	budget := 24 * time.Second
	if lab.repeatedReview {
		budget = 40 * time.Second // separate recurring-review contract includes a 32s resource
	}
	if lab.lateCohort != nil {
		budget = 48 * time.Second // real 2 MiB resource: fast first MiB, 32 KiB/s remainder
	}
	_ = client.SetDeadline(time.Now().Add(budget))
	type result struct {
		body                                []byte
		path                                string
		origin                              string
		err                                 error
		pauses                              int
		pauseNS                             int64
		tlsState                            tls.ConnectionState
		applicationLocal, applicationRemote string
		status                              int
		contentLength                       int64
	}
	completed := make(chan result, 1)
	go func() {
		conn := tls.Client(client, &tls.Config{RootCAs: lab.roots, ServerName: host, MinVersion: tls.VersionTLS12})
		defer conn.Close()
		if err := conn.Handshake(); err != nil {
			completed <- result{err: err}
			return
		}
		if _, err := fmt.Fprintf(conn, "GET /resource HTTP/1.1\r\nHost: %s:443\r\nX-Lab-Request: %s\r\nConnection: close\r\n\r\n", host, id); err != nil {
			completed <- result{err: err}
			return
		}
		response, err := http.ReadResponse(bufio.NewReader(conn), nil)
		if err != nil {
			completed <- result{err: err}
			return
		}
		defer response.Body.Close()
		body, pauses, pauseNS, err := lab.readTransferBody(io.LimitReader(response.Body, int64(len(lab.body)+1)), large)
		if response.StatusCode != 200 {
			err = fmt.Errorf("unexpected status %d", response.StatusCode)
		}
		completed <- result{body: body, path: response.Header.Get("X-Lab-Path"), origin: response.Header.Get("X-Lab-Origin"), err: err, pauses: pauses, pauseNS: pauseNS,
			tlsState: conn.ConnectionState(), applicationLocal: conn.LocalAddr().String(), applicationRemote: conn.RemoteAddr().String(), status: response.StatusCode, contentLength: response.ContentLength}
	}()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	nextBudgetReview := start.Add(10 * time.Second)
	nextCohortReview := start.Add(time.Second)
	for {
		select {
		case <-ticker.C:
			lab.pump(t)
			if lab.lateCohort != nil && id == "late-cohort" && !time.Now().Before(nextCohortReview) {
				nextCohortReview = time.Now().Add(time.Second)
				lab.observeLateCohortProgress(t)
			}
			if lab.progressBudget && id == "progress-budget" && !lab.progressStopPublished && !time.Now().Before(nextBudgetReview) {
				nextBudgetReview = time.Now().Add(time.Second)
				if lab.transferProgressStopped(t) {
					lab.progressStopPublished = true
					lab.progressReleaseOnce.Do(func() { close(lab.progressRelease) })
				}
			}
		case r := <-completed:
			if r.err != nil {
				t.Fatalf("actual TLS/HTTP %s: %v", id, r.err)
			}
			_ = client.Close()
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("native handler not closed")
			}
			lab.pump(t)
			want := lab.body
			if !large {
				want = []byte("proxy-only target content")
			}
			if !bytes.Equal(r.body, want) {
				t.Fatal("full body hash mismatch", id)
			}
			finished := time.Now()
			receipt := measuredTransferReceipt{ID: id, Host: host, Path: r.path, Origin: r.origin, Bytes: len(r.body), SHA256: fmt.Sprintf("%x", sha256.Sum256(r.body)), ElapsedMS: finished.Sub(start).Milliseconds(), ReadPauseCount: r.pauses, ReadPauseNS: r.pauseNS}
			lab.observeE4EClientBody(id, host, r.body, r.tlsState, r.applicationLocal, r.applicationRemote, r.status, r.contentLength, start, finished, start.Add(budget), r.err == nil)
			lab.confirmServerReceipt(t, receipt)
			t.Logf("full resource %s: %+v", id, receipt)
			return receipt
		}
	}
}

func (lab *measuredTransferLab) transferProgressStopped(t *testing.T) bool {
	t.Helper()
	if lab.scoped != nil {
		return lab.scoped.export(t, "progress-review").State == "trial_stopped"
	}
	hot := lab.targetPlan(t, lab.build(t))
	return hot.TransferTrial == nil && hot.Plan.ReasonCode == routing.RoutePlanReasonTransferTrialEnded
}

// Keep a pre-learning TLS stream open through every subsequent publication.
// Only the original client resumes it; no request is reissued or copied.
func (lab *measuredTransferLab) openHeld(t *testing.T, original string) func() {
	t.Helper()
	start := time.Now()
	client, ingress := net.Pipe()
	done := make(chan struct{})
	go func() {
		tunnel.Tunnel.HandleTCPConn(ingress, &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: "download.example", DstIP: netip.MustParseAddr("198.51.100.10"), DstPort: 443, SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: 33002})
		close(done)
	}()
	t.Cleanup(func() { client.Close() })
	_ = client.SetDeadline(time.Now().Add(4 * time.Minute))
	conn := tls.Client(client, &tls.Config{RootCAs: lab.roots, ServerName: "download.example", MinVersion: tls.VersionTLS12})
	if err := conn.Handshake(); err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fprint(conn, "GET /held HTTP/1.1\r\nHost: download.example:443\r\nX-Lab-Request: held-original\r\nConnection: close\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	first := make([]byte, 1)
	if _, err := io.ReadFull(response.Body, first); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != 200 || response.Header.Get("X-Lab-Path") != original {
		t.Fatal("held stream did not start on the original path")
	}
	return func() {
		lab.heldOnce.Do(func() { close(lab.releaseHeld) })
		rest, err := io.ReadAll(response.Body)
		_ = response.Body.Close()
		_ = conn.Close()
		if err != nil || string(append(first, rest...)) != "held original connection content" {
			t.Fatal("path change interrupted or replaced original stream", err)
		}
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("held native handler did not settle")
		}
		lab.pump(t)
		body := append(first, rest...)
		finished := time.Now()
		receipt := measuredTransferReceipt{ID: "held-original", Host: "download.example", Path: original, Origin: response.Header.Get("X-Lab-Origin"), Bytes: len(body), SHA256: fmt.Sprintf("%x", sha256.Sum256(body)), ElapsedMS: finished.Sub(start).Milliseconds()}
		lab.observeE4EClientBody("held-original", "download.example", body, conn.ConnectionState(), conn.LocalAddr().String(), conn.RemoteAddr().String(), response.StatusCode, response.ContentLength, start, finished, start.Add(4*time.Minute), err == nil)
		lab.confirmServerReceipt(t, receipt)
	}
}

// A client may finish reading just before the server records its last write.
// Synchronize on that receipt instead of assuming goroutine scheduling order.
func (lab *measuredTransferLab) confirmServerReceipt(t *testing.T, client measuredTransferReceipt) {
	t.Helper()
	select {
	case server := <-lab.receiptReady:
		if server.ID != client.ID || server.Host != client.Host || server.Path != client.Path || server.Origin != client.Origin || server.Bytes != client.Bytes || server.SHA256 != client.SHA256 {
			t.Fatalf("server/client completion disagreement: %+v %+v", server, client)
		}
		lab.clients = append(lab.clients, client)
	case <-time.After(5 * time.Second):
		t.Fatal("server did not confirm the completed resource", client.ID)
	}
}
