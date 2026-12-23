//go:build (linux && !android) || windows

package desktophost

import (
	"io"
	"net"
	"net/netip"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/tunnel/statistic"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"google.golang.org/protobuf/proto"
)

type wakeTestResolver struct {
	resolver.Resolver
	events []string
}

func (r *wakeTestResolver) ResetConnection() { r.events = append(r.events, "reset") }
func (r *wakeTestResolver) ClearCache()      { r.events = append(r.events, "flush") }

func TestSuspendDetectorIgnoresMutexDelayAndWallClockStep(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		boot, mono := time.Hour, time.Hour
		suspend := suspendDetector{read: func() (time.Duration, time.Duration, bool) {
			return boot, mono, true
		}}
		if suspend.woke() {
			t.Fatal("first sample triggered recovery")
		}
		var h Coordinator
		h.mu.Lock()
		contended, result := make(chan struct{}), make(chan bool)
		go func() {
			if !h.mu.TryLock() {
				close(contended)
				h.mu.Lock()
			}
			defer h.mu.Unlock()
			result <- suspend.woke()
		}()
		<-contended
		// The machine stays awake throughout a minute of engine contention.
		boot, mono = boot+time.Minute, mono+time.Minute
		h.mu.Unlock()
		if <-result {
			t.Fatal("delayed engine poll triggered recovery")
		}
		// Move the process clock forward independently of both kernel samples.
		time.Sleep(24 * time.Hour)
		if suspend.woke() {
			t.Fatal("wall-clock step triggered recovery")
		}
	})
}

func TestWakeOnSameWiFiRefreshesSocketsDNSAndPlan(t *testing.T) {
	s := startTest(t, isolated(t))
	c := connect(t, s.Ready(), 'C')
	startProfile(t, c, saveProfile(t, c))
	s.host.mu.Lock()
	defer s.host.mu.Unlock()
	e := &s.host.engine
	const signature = "same Wi-Fi, gateway and DNS"
	observe := func() (desktopNetworkSample, error) {
		return desktopNetworkSample{signature: signature, uplinkFacts: []string{signature}, v4: true}, nil
	}
	boot, mono := 3*time.Hour, time.Hour // Sleep before startup is not a wake.
	readable := true
	suspend := suspendDetector{read: func() (time.Duration, time.Duration, bool) {
		return boot, mono, readable
	}}
	tick := func() { e.refreshNetworkPlan(t.Context(), suspend.woke(), observe) }
	tick()
	before := e.network.verification
	if before == nil {
		t.Fatal("initial route plan unavailable")
	}
	system, configured := &wakeTestResolver{Resolver: resolver.SystemResolver}, &wakeTestResolver{Resolver: resolver.DefaultResolver}
	resolver.SystemResolver, resolver.DefaultResolver = system, configured
	defer func() { resolver.SystemResolver, resolver.DefaultResolver = system.Resolver, configured.Resolver }()

	stale, peer := trackedPipe(t)
	cutoff := statistic.UnderlayGeneration()
	// A minute spent waiting for the mutex advances both clocks equally.
	boot, mono = boot+time.Minute, mono+time.Minute
	tick()
	tick() // A wall-clock adjustment changes neither kernel counter.
	boot += 15*time.Second - time.Nanosecond
	tick()
	if len(system.events)+len(configured.events) != 0 || e.network.verification != before || statistic.UnderlayGeneration() != cutoff {
		t.Fatal("ordinary ticks retired the live underlay")
	}
	readable = false
	boot += 15 * time.Second
	tick() // A transient sampling failure must not consume the suspend.
	readable = true
	tick()
	after := e.network.verification
	tick()
	e.refreshAfterPowerResume(t.Context(), observe) // Power broadcast for the same wake.
	if after == nil || e.network.signature != signature || after.Source.DnsEpoch <= before.Source.DnsEpoch ||
		after.RouteSnapshotSha256 == before.RouteSnapshotSha256 || after.Source.CaptureId == before.Source.CaptureId {
		t.Fatal("wake did not republish DNS and the route snapshot", before, after)
	}
	for _, r := range []*wakeTestResolver{system, configured} {
		if !slices.Equal(r.events, []string{"reset", "flush"}) {
			t.Fatal("DNS recovery was not complete when the tick returned", r.events)
		}
	}
	fresh, _ := trackedPipe(t)
	_ = peer.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := peer.Read(make([]byte, 1)); err != io.EOF || statistic.DefaultManager.Get(stale.ID()) != nil || statistic.DefaultManager.Get(fresh.ID()) != fresh {
		t.Fatal("incorrect post-wake socket ownership", err)
	}
}

func TestPowerResumeIPCOnlyRecoversCurrentSessionOnce(t *testing.T) {
	s := startTest(t, isolated(t))
	wake := func(owner string) bool {
		return inspection[bool](t, s, 'W', map[string]string{"owner_epoch": owner})
	}
	if wake("") {
		t.Fatal("idle daemon accepted wake")
	}
	c := connect(t, s.Ready(), 'C')
	startProfile(t, c, saveProfile(t, c))
	event, _ := s.host.event()
	generation := statistic.UnderlayGeneration()
	if wake("retired") || statistic.UnderlayGeneration() != generation || !wake(event.Owner) {
		t.Fatal("wake did not respect the session owner")
	}
	recovered := statistic.UnderlayGeneration()
	if recovered <= generation || !wake(event.Owner) || statistic.UnderlayGeneration() != recovered {
		t.Fatal("duplicate wake retired newly opened connections")
	}
}

func TestDesktopTargetVerification(t *testing.T) {
	o := isolated(t)
	s := startTest(t, o)
	c := connect(t, s.Ready(), 'C')
	id := saveProfile(t, c)
	startProfile(t, c, id)
	if _, err := observeNetwork(); err != nil {
		// The repository's offline network namespace can only observe loopback.
		res := result(t, c, request(t, 226, &pb.VerifyRuntimeTargetRequest{Action: &pb.VerifyRuntimeTargetRequest_Context{Context: &pb.RuntimeTargetVerificationContextRequest{ProfileId: id}}})).GetVerifyRuntimeTarget()
		if res.Context != nil || res.Disposition != "unavailable" {
			t.Fatal("invented an underlay")
		}
		return
	}
	// An actual QUIC Initial must reach this local UDP socket. With no
	// answering server the native receipt must show a bounded failed check.
	packet, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer packet.Close()
	verifyQUIC(t, c, id, uint32(packet.LocalAddr().(*net.UDPAddr).Port), false)
	packet.SetReadDeadline(time.Now().Add(time.Second))
	buf := make([]byte, 2048)
	n, _, err := packet.ReadFrom(buf)
	if err != nil || n < 1200 {
		t.Fatalf("missing real QUIC initial: %d %v", n, err)
	}
}
func verifyQUIC(t *testing.T, c net.Conn, id string, port uint32, success bool) {
	t.Helper()
	query := func(q *pb.VerifyRuntimeTargetRequest) *pb.VerifyRuntimeTargetResponse {
		return result(t, c, request(t, 226, q)).GetVerifyRuntimeTarget()
	}
	contextRequest := &pb.VerifyRuntimeTargetRequest{Action: &pb.VerifyRuntimeTargetRequest_Context{Context: &pb.RuntimeTargetVerificationContextRequest{ProfileId: id}}}
	// Startup can defer publication until the next background plan refresh.
	// Observe the actual installed context through the read-only IPC API.
	v := query(contextRequest)
	until := time.Now().Add(8 * time.Second)
	for v.GetDisposition() == "unavailable" && time.Now().Before(until) {
		time.Sleep(100 * time.Millisecond)
		v = query(contextRequest)
	}
	if v.GetContext() == nil {
		t.Fatalf("verification context unavailable: %v", v)
	}
	ticket := &pb.RuntimeTargetVerificationTicket{VerificationId: randomHex(16), Source: v.Context.Source, RouteSnapshotSha256: v.Context.RouteSnapshotSha256, RouteSnapshotGeneration: v.Context.RouteSnapshotGeneration}
	q := &pb.RuntimeTargetVerificationBegin{ProfileId: id, Ticket: ticket, Target: &pb.RuntimeTargetIdentity{Kind: "ipv4", Value: "127.0.0.1", Port: port, Protocol: "udp", Family: "ipv4"}, UseRulePaths: true, TimeoutMs: 1500, DeadlineUnixMs: time.Now().Add(time.Second).UnixMilli(), VerificationMode: proto.String("quic_handshake")}
	r := query(&pb.VerifyRuntimeTargetRequest{Action: &pb.VerifyRuntimeTargetRequest_Begin{Begin: q}})
	expiry := time.Now().Add(5 * time.Second)
	for r.Disposition == "running" && time.Now().Before(expiry) {
		time.Sleep(20 * time.Millisecond)
		r = query(&pb.VerifyRuntimeTargetRequest{Action: &pb.VerifyRuntimeTargetRequest_Query{Query: ticket}})
	}
	settled := r.Disposition == "completed" || (!success && r.Disposition == "cancelled" && r.ReasonCode == "deadline_exceeded")
	if !settled || len(r.Results) != 1 {
		t.Fatalf("unexpected verification result: %v", r)
	}
	row := r.Results[0]
	if len(row.Layers) < 2 || row.Layers[1].Name != "quic_handshake" || (row.Layers[1].Outcome == "verified") != success {
		t.Fatalf("QUIC evidence: %v", row)
	}
	if success && (row.GetNegotiatedAlpn() != "h3" || row.CertificateSha256 == "" || row.ReadBytes == 0 || row.WrittenBytes == 0) {
		t.Fatalf("incomplete QUIC evidence: %v", row)
	}
}

func observedDesktopSample(t *testing.T, addresses []underlayAddress, routes []defaultRoute, servers []string) desktopNetworkSample {
	t.Helper()
	sample, err := desktopNetworkIdentity(addresses, preferredDesktopRoutes(routes), servers)
	if err != nil {
		t.Fatal(err)
	}
	return sample
}

func TestDefaultRouteChangesVerificationIdentity(t *testing.T) {
	addresses := []underlayAddress{{4, "ethernet", netip.MustParsePrefix("192.0.2.10/24")}, {7, "wifi", netip.MustParsePrefix("2001:db8::10/64")}, {7, "wifi", netip.MustParsePrefix("192.0.2.20/24")}}
	servers := []string{"127.0.0.53", "Link 4: 192.0.2.53"}
	routes := []defaultRoute{
		{4, netip.MustParseAddr("192.0.2.1"), 10},
		{7, netip.MustParseAddr("192.0.2.2"), 20},
		{7, netip.MustParseAddr("fe80::1"), 5},
	}
	initial := observedDesktopSample(t, addresses, routes, servers)
	v4 := addresses[:1]
	if observedDesktopSample(t, v4, routes, servers).signature != observedDesktopSample(t, v4, routes[:2], servers).signature {
		t.Fatal("default route without an address in its family changed the active uplink")
	}
	if _, err := desktopNetworkIdentity(v4, routes[2:], servers); err == nil {
		t.Fatal("unusable default route supplied a routing identity")
	}
	for _, change := range []func([]defaultRoute){
		func(r []defaultRoute) { r[0].gateway = netip.MustParseAddr("192.0.2.3") },
		func(r []defaultRoute) { r[2].gateway = netip.MustParseAddr("fe80::2") },
		func(r []defaultRoute) { r[2].link = 4 },
		func(r []defaultRoute) { r[1].metric = 9 },
		func(r []defaultRoute) { r[1].metric = 10 },
	} {
		r := slices.Clone(routes)
		change(r)
		if observedDesktopSample(t, addresses, r, servers).signature == initial.signature {
			t.Fatal("effective default route change kept the old identity", r)
		}
	}
	slices.Reverse(routes)
	if observedDesktopSample(t, addresses, routes, servers).signature != initial.signature {
		t.Fatal("table enumeration order changed identity")
	}
}

func TestGatewayAndUpstreamRevokeVerificationEpochs(t *testing.T) {
	s := startTest(t, isolated(t))
	c := connect(t, s.Ready(), 'C')
	startProfile(t, c, saveProfile(t, c))
	s.host.mu.Lock()
	defer s.host.mu.Unlock()
	e := &s.host.engine
	routes := []defaultRoute{{2, netip.MustParseAddr("192.0.2.1"), 1}}
	dns := []string{"127.0.0.53", "Link 2 (eth0): 192.0.2.53"}
	observe := func() *pb.RuntimeNetworkContextSnapshot {
		t.Helper()
		if err := e.syncObservedNetwork(observedDesktopSample(t, []underlayAddress{{2, "eth0", netip.MustParsePrefix("192.0.2.10/24")}}, routes, dns), nil); err != nil {
			t.Fatal(err)
		}
		return e.network.wireContext()
	}
	old := observe()
	system := &wakeTestResolver{Resolver: resolver.SystemResolver}
	configured := &wakeTestResolver{Resolver: resolver.DefaultResolver}
	resolver.SystemResolver, resolver.DefaultResolver = system, configured
	defer func() { resolver.SystemResolver, resolver.DefaultResolver = system.Resolver, configured.Resolver }()
	e.network.verification = &pb.RuntimeTargetVerificationContext{ProfileId: e.profile}
	routes[0].gateway = netip.MustParseAddr("192.0.2.2")
	gateway := observe()
	if gateway.RouteEpoch <= old.RouteEpoch || e.network.verification != nil {
		t.Fatal("stale gateway verification")
	}
	e.network.verification = &pb.RuntimeTargetVerificationContext{ProfileId: e.profile}
	dns[1] = "Link 2 (eth0): 192.0.2.54"
	upstream := observe()
	if upstream.DnsEpoch <= gateway.DnsEpoch || e.network.verification != nil ||
		e.network.source.GetDnsEpoch() != upstream.DnsEpoch {
		t.Fatal("stale upstream DNS capture")
	}
	if next := observe(); !proto.Equal(next, upstream) {
		t.Fatal("stable observation changed epochs")
	}
	for _, r := range []*wakeTestResolver{system, configured} {
		if !slices.Equal(r.events, []string{"reset", "flush", "reset", "flush"}) {
			t.Fatalf("gateway and DNS changes must refresh the resolver before returning, got %v", r.events)
		}
	}
}

// A new native owner can publish the same bytes. Its first planning read
// withdraws the old reference. Do not leave the new session without a plan
// until the next periodic tick or reuse a prior DNS capture.
func TestSameConfigurationReloadPublishesCurrentPlanAtReturn(t *testing.T) {
	if _, err := observeNetwork(); err != nil {
		t.Skip("requires a desktop underlay")
	}
	s := startTest(t, isolated(t))
	c := connect(t, s.Ready(), 'C')
	startProfile(t, c, saveProfile(t, c))
	check := func(previous *pb.RuntimeTargetVerificationContext) *pb.RuntimeTargetVerificationContext {
		t.Helper()
		s.host.mu.Lock()
		defer s.host.mu.Unlock()
		e := &s.host.engine
		v := e.network.verification
		if v == nil || v.Source == nil || v.Source != e.network.source || v.Source.OwnerEpoch != e.epoch || v.Source.ArtifactSha256 != "sha256:"+e.applied.ConfigSha256 || v.ValidUntilUnixMs <= time.Now().UnixMilli() {
			t.Fatal("no current plan for the active desktop session")
		}
		if previous != nil && (v.Source.CaptureId == previous.Source.CaptureId || v.Source.OwnerEpoch == previous.Source.OwnerEpoch) {
			t.Fatal("previous capture or owner was reused")
		}
		return v
	}
	v := check(nil)
	for range 3 {
		snap := result(t, c, request(t, 219, &pb.HostSnapshotRequest{})).GetGetHostSnapshot().Durable
		result(t, c, request(t, 205, &pb.ApplyTunnelPreferencesRequest{SmartRouting: proto.Bool(false),
			ExpectedPreferencesGeneration: snap.Preferences.Generation, ExpectedTunnel: snap.TunnelLifecycle.Session, ExpectedHostStateVersion: snap.HostStateVersion}))
		v = check(v)
	}
}

func TestDesktopPlanRefreshRequiresFreshReadSignal(t *testing.T) {
	for _, tc := range []struct {
		field string
		code  pb.ErrorCode
		retry bool
	}{
		{"build_route_plan_snapshot.catalog_reference", pb.ErrorCode_ERROR_CODE_UNAVAILABLE, true},
		{"build_route_plan_snapshot.context", pb.ErrorCode_ERROR_CODE_CONFLICT, true},
		{"build_route_plan_snapshot.catalog_reference", pb.ErrorCode_ERROR_CODE_INTERNAL, false},
		{"build_route_plan_snapshot.context", pb.ErrorCode_ERROR_CODE_UNAVAILABLE, false},
		{"build_route_plan_snapshot.scoped_control_busy", pb.ErrorCode_ERROR_CODE_UNAVAILABLE, false},
		{"unrelated", pb.ErrorCode_ERROR_CODE_CONFLICT, false},
	} {
		f := &pb.StructuredError{Code: tc.code, Retryable: true, FieldViolations: []*pb.FieldViolation{{Field: tc.field}}}
		if staleDesktopPlanRead(f) != tc.retry {
			t.Fatal(tc)
		}
		f.Retryable = false
		if staleDesktopPlanRead(f) {
			t.Fatal("non-retryable error")
		}
		f.Retryable = true
		f.Code = pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED
		if staleDesktopPlanRead(f) {
			t.Fatal("permission was denied")
		}
		f.Code = tc.code
		f.FieldViolations = append(f.FieldViolations, &pb.FieldViolation{Field: "unrelated"})
		if staleDesktopPlanRead(f) {
			t.Fatal("ambiguous error")
		}
	}
}
