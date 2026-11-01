package mihomo

import (
	"context"
	"net"
	"net/netip"
	"os"
	"reflect"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/routing"
)

// This opt-in host test makes one real, zero-application-byte TCP connection
// to the stated public endpoint. It neither redirects a public address to a
// local server nor relaxes production destination guards. Only the existing
// retained TUN lifecycle is simulated; this is not Android VPN/device evidence,
// TLS/HTTP success, packet RTT, a download benchmark or an application replay.
// Run explicitly with NETPILOT_SCOPED_DIRECT_TIMING_PUBLIC_PEER=1.1.1.1:443.
func TestScopedDirectConnectTimingRealPublicSocket(t *testing.T) {
	const peer = "1.1.1.1:443"
	if configured := os.Getenv("NETPILOT_SCOPED_DIRECT_TIMING_PUBLIC_PEER"); configured == "" {
		t.Skip("requires explicit zero-business-byte public TCP peer consent: " + peer)
	} else if configured != peer {
		t.Fatal("this bounded live test permits only its stated peer", peer)
	}
	drainScopedTCPQueueForTest()
	address := netip.MustParseAddr("1.1.1.1")
	if !address.IsGlobalUnicast() || address.IsPrivate() || address.IsLoopback() {
		t.Fatal("live target is not an actual public address")
	}
	content := `mode: rule
proxies:
  - {name: local-proxy, type: socks5, server: 127.0.0.1, port: 9, udp: true}
proxy-groups:
  - {name: Inner, type: select, proxies: [DIRECT]}
  - {name: Review, type: select, proxies: [DIRECT]}
rules:
  - IP-CIDR,1.1.1.1/32,Review,no-resolve
  - MATCH,REJECT
`
	f := newEnhancementGrantNativeFixtureWithYAML(t, content,
		map[string]string{"Review": "DIRECT", "Inner": "DIRECT"})
	planning := scopedEnhancementDNSPlanning(t, f)
	config := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	allow, deny := true, false
	review, err := f.service.PreviewEnhancementRuleGrant(context.Background(), appservice.EnhancementRuleGrantReviewRequest{
		ProfileID: f.profile.ID, ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		CatalogIdentitySHA256: f.catalog.Catalog.IdentitySHA256, BindingOrdinal: 0,
		Permissions: appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &allow, OtherGroupNames: []string{},
			DirectToProxy: &deny, ProxyToDirect: &deny, ActiveProbe: &deny, Hedge: &deny}})
	if err != nil || review.Scope.Kind != "rule" || review.Scope.Rule == nil || review.Scope.Rule.BindingOrdinal != 0 ||
		review.OriginalGroup.Name != "Review" || review.OriginalGroup.RawSelected != "DIRECT" {
		t.Fatal("public exact-IP original-DIRECT review", err, review)
	}
	_ = scopedEnhancementIssue(t, f, review, 51002001)
	native, learner := scopedMigrationRefresh(t, f, planning, nil)
	if native.Len() != 1 || !native.Current() || len(native.private.set.sessions) != 1 {
		t.Fatal("actual independent opaque collection/session unavailable")
	}
	session := native.private.set.sessions[0]
	before := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	oldStatus := tunnel.Status()
	tunnel.OnInnerLoading()
	tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)
	t.Cleanup(func() {
		tunnel.ClearRouteResolutionSelector()
		if oldStatus == tunnel.Running {
			tunnel.OnRunning()
		} else if oldStatus == tunnel.Inner {
			tunnel.OnInnerLoading()
		} else {
			tunnel.OnSuspend()
		}
	})
	client, ingress := net.Pipe()
	t.Cleanup(func() { _ = client.Close(); _ = ingress.Close() })
	metadata := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DstIP: address, DstPort: 443,
		SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: 32177}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { tunnel.Tunnel.HandleTCPConnContext(ctx, ingress, metadata); close(done) }()
	// Wait on the actual admission map populated only by Native's returned
	// socket constructor. Reading it supplies no witness, source or health.
	admitted := false
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if session.flowMu.TryLock() {
			for _, flow := range session.flows {
				facts := flow.native.Facts()
				if facts.Kind == "transport_opened" && facts.RequestedAddress == address.String() &&
					facts.Resolution.DestinationPort == 443 && facts.Resolution.RuleIndexKnown && facts.Resolution.RuleIndex == 0 &&
					flow.native.NativeCurrent() {
					admitted = true
				}
			}
			session.flowMu.Unlock()
		}
		if admitted {
			break
		}
		select {
		case <-done:
			deadline = time.Time{}
		default:
			time.Sleep(5 * time.Millisecond)
		}
	}
	_ = client.Close() // No Write/GET/TLS/probe payload was sent.
	cancel()           // The public peer may keep its half of the socket open.
	select {
	case <-done:
	case <-time.After(4 * time.Second):
		t.Fatal("actual zero-byte ingress did not settle")
	}
	if !admitted || metadata.RouteScopedExecution == nil || metadata.DstIP != address || metadata.RouteOriginalAdapter != "Review" {
		t.Fatal("real public DIRECT socket was not admitted by the original scoped rule", admitted, metadata)
	}
	rows := DrainScopedEnhancementTCPOutcomes(64)
	var connected appservice.RuntimeEnhancementTargetOutcomeWitness
	var measured appservice.RuntimeEnhancementTargetConnectTiming
	stages := map[string]int{}
	for _, row := range rows {
		facts := row.Facts()
		stages[facts.Kind]++
		if facts.Query.Target.Identity.Kind != routing.TargetIPv4 || facts.Query.Target.Identity.Value != address.String() ||
			facts.Query.Target.Identity.Port != 443 || facts.Query.Target.Identity.Protocol != routing.TargetTCP ||
			facts.Query.BindingOrdinal != 0 || facts.Query.OriginalAdapter != "Review" || facts.Query.RuleFingerprint != metadata.RouteRuleFingerprint ||
			facts.UploadBytes != 0 || facts.DownloadBytes != 0 || len(facts.AdapterChain) == 0 || facts.AdapterChain[0] != "DIRECT" {
			t.Fatal("actual queue lost peer/rule/leaf or sent application bytes", facts)
		}
		if facts.Kind == "target_tcp_connected" {
			timed, ok := row.(appservice.RuntimeEnhancementTargetConnectTimingWitness)
			if !ok || connected != nil || !row.Current() {
				t.Fatal("missing or duplicated genuine Native timing witness")
			}
			measured, ok = timed.TargetTCPConnectTiming()
			if !ok || measured.AttemptID != facts.AttemptID || measured.CandidateIdentity != facts.CandidateIdentity ||
				measured.StartedAtUnixMS != facts.StartedAtUnixMS || measured.FinishedAtUnixMS != facts.ObservedAtUnixMS || measured.Elapsed < 0 {
				t.Fatal("actual socket receipt/actor/attempt/time join failed", measured, facts)
			}
			connected = row
		}
	}
	if connected == nil {
		t.Fatal("actual public socket did not publish private target_tcp_connected", rows)
	}
	if len(rows) != 3 || stages["target_tcp_connected"] != 1 || stages["adapter_return"] != 1 || stages["transport_closed"] != 1 {
		t.Fatal("actual native stages were missing or duplicated", stages)
	}
	for _, row := range rows {
		if row.Facts().AttemptID != measured.AttemptID || row.Facts().CandidateIdentity != measured.CandidateIdentity {
			t.Fatal("another attempt or branch borrowed the connected socket", row.Facts())
		}
	}
	result, err := learner.Ingest(context.Background(), rows)
	// The verified connect, lazy adapter return and zero-byte close are
	// distinct facts about the same physical attempt.
	if err != nil || result.Accepted != 3 || result.Ignored != 0 {
		t.Fatal("actual Native queue/mobile witness was not accepted by Core", result, err)
	}
	target := connected.Facts().Query.Target.Identity
	read, err := f.service.ReadRuntimeEnhancementTargetCache(context.Background(), appservice.RuntimeEnhancementTargetCacheRequest{
		ProfileID: f.profile.ID, Target: &target, NowUnixMS: time.Now().UnixMilli()})
	if err != nil || len(read.Entries) != 1 {
		t.Fatal("actual timing facts unavailable in the detached public history", err, read)
	}
	want := uint32(max(int64(1), measured.Elapsed.Milliseconds()))
	dials, closes := 0, 0
	for _, record := range read.Entries[0].Evidence.Records {
		if record.Key.Level == routing.TargetEvidenceDial {
			dials++
			events := make(map[string]routing.TargetObservation)
			for _, event := range record.Events {
				events[event.RequestID] = event
			}
			event := events[measured.AttemptID+":target_tcp_connected"]
			prior := events[measured.AttemptID]
			if len(record.Events) != 2 || prior.AttemptID != measured.AttemptID || prior.Outcome != routing.TargetEvidenceUnknown ||
				record.Summary.UnknownCount != 1 || record.Summary.SuccessCount != 1 {
				t.Fatal("lazy adapter return lost its separate unknown fact", record)
			}
			if event.AttemptID != measured.AttemptID || event.Outcome != routing.TargetEvidenceSuccess || event.LatencyMS != want ||
				event.StartedAtUnixMS != measured.StartedAtUnixMS || event.ObservedAtUnixMS != measured.FinishedAtUnixMS {
				t.Fatal("the accepted dial was not the exact independently measured socket", event, measured)
			}
		} else if record.Key.Level == routing.TargetEvidenceBidirectional {
			closes++
			if len(record.Events) != 1 || record.Events[0].RequestID != measured.AttemptID || record.Events[0].AttemptID != measured.AttemptID+":1" ||
				record.Events[0].Outcome != routing.TargetEvidenceUnknown || record.Summary.SuccessCount != 0 {
				t.Fatal("zero-byte close became bidirectional/application success", record)
			}
		} else {
			t.Fatal("zero-business TCP socket invented a stronger result layer", record.Key)
		}
	}
	if dials != 1 || closes != 1 {
		t.Fatal("independent actual connect and unknown close facts missing", dials, closes)
	}
	health, ok := learner.Read(connected.Lease(), connected.Facts().Query, time.Now().UnixMilli())
	if !ok || len(health.Health) != 1 || health.Health[0].Identity != measured.CandidateIdentity ||
		health.Health[0].Health.ConnectLatencyP50MS != want || health.Health[0].Health.ConnectLatencyP95MS != 0 {
		t.Fatal("Core P50 did not come from the actual DIRECT receipt, or invented a P95", measured, health)
	}
	for _, row := range rows {
		if terminal, ok := row.(*ScopedEnhancementTCPOutcome); ok && row.Facts().Kind == "transport_closed" {
			terminal.AcknowledgeSettledTargetOutcome()
		}
	}
	literal := &ScopedEnhancementTCPOutcome{facts: appservice.RuntimeEnhancementTargetOutcome{Kind: "target_tcp_connected", ElapsedMS: 1}}
	if _, valid := literal.TargetTCPConnectTiming(); valid || literal.Current() {
		t.Fatal("DTO kind/duration minted an actual connected socket")
	}
	if rejected, err := learner.Ingest(context.Background(), []appservice.RuntimeEnhancementTargetOutcomeWitness{literal}); err != nil || rejected.Accepted != 0 || rejected.Ignored != 1 {
		t.Fatal("literal metadata acquired native timing health", rejected, err)
	}
	after := enhancementGrantNativeConfig(t, f.service, f.profile.ID)
	if before.ConfigurationRevision != after.ConfigurationRevision || !reflect.DeepEqual(before.RuntimePolicy, after.RuntimePolicy) ||
		!reflect.DeepEqual(before.RuleOverlays, after.RuleOverlays) || f.outer.Now() != "DIRECT" || f.inner.Now() != "DIRECT" {
		t.Fatal("connection observation changed configuration or original manual choices")
	}
	ClearRouteAuthorityOwner(f.catalog.Catalog.Source.OwnerEpoch)
	if connected.Current() {
		t.Fatal("old real connect receipt survived loss of its actual source")
	}
	if _, valid := connected.(appservice.RuntimeEnhancementTargetConnectTimingWitness).TargetTCPConnectTiming(); valid {
		t.Fatal("retired original source exposed current socket timing")
	}
	if _, valid := learner.Read(connected.Lease(), connected.Facts().Query, time.Now().UnixMilli()); valid {
		t.Fatal("old source resurrected executable target health")
	}
	t.Logf("public peer=%s actual DIRECT native attempt=%s normal-connect=%s CoreP50=%dms P95=unknown application-bytes=0; host fixture TUN only, no TLS/HTTP/device claim",
		peer, measured.AttemptID, measured.Elapsed, want)
}
