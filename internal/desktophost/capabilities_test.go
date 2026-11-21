//go:build (linux && !android) || windows

package desktophost

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	LC "github.com/metacubex/mihomo/listener/config"
	singtun "github.com/metacubex/sing-tun"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	core "github.com/seanbao/netpilot/mobile/netpilot"
	"google.golang.org/protobuf/proto"
)

type unavailableTun struct{ t *testing.T }

func TestStrictRoutingOnlyForWindowsDesktopTUN(t *testing.T) {
	for _, platform := range []pb.Platform{pb.Platform_PLATFORM_WINDOWS, pb.Platform_PLATFORM_LINUX} {
		c := buildCapabilityFor(platform)
		if c.Platform != platform || c.Tun.StrictRoute == nil || c.Tun.GetStrictRoute() != (platform == pb.Platform_PLATFORM_WINDOWS) ||
			!c.Tun.GetAutoRoute() || !c.GetRouteAutoDetectInterface() ||
			!slices.Equal(c.Tun.DnsAddresses, []string{"198.18.0.2", "fdfe:dcba:9876::2"}) {
			t.Fatal("unexpected desktop TUN policy", c)
		}
	}
}

func TestWindowsTUNReadinessDoesNotRetryRejectedDLL(t *testing.T) {
	calls := 0
	probe := newWindowsTUNProbe(func() error {
		calls++
		return os.ErrPermission
	})
	if got := probe(6, true); got.TUNReason != "unsupported_platform" {
		t.Fatal(got)
	}
	if got := probe(10, false); got.TUNReason != "requires_elevation" || calls != 0 {
		t.Fatalf("ineligible probe = %+v, DLL checks = %d", got, calls)
	}
	for range 3 {
		if got := probe(10, true); got != (tunCapability{TUNReason: "driver_unavailable"}) {
			t.Fatal(got)
		}
	}
	if calls != 1 {
		t.Fatalf("DLL checks after repeated snapshots = %d", calls)
	}
}

func (unavailableTun) Readiness() tunCapability {
	return tunCapability{TUNReason: "requires_elevation"}
}
func (u unavailableTun) Open(context.Context, LC.Tun) (*tunDevice, error) {
	u.t.Fatal("attempted to open a privileged adapter despite missing capabilities")
	return nil, nil
}

func TestDesktopTUNStatusUsesAdapterProbe(t *testing.T) {
	s := startTest(t, isolated(t))
	events := connect(t, s.Ready(), 'E')
	first := nextEvent(t, events, false)
	if first.tunCapability != (nativeTun{}).Readiness() || first.tunCapability != s.Ready().tunCapability || first.TUN {
		t.Fatalf("unexpected idle TUN status: %+v", first)
	}
	s.host.mu.Lock()
	s.host.engine.tunAdapter = unavailableTun{t}
	s.host.mu.Unlock()
	changed, _ := s.host.event()
	if changed.TUNAvailable || changed.TUNReason != "requires_elevation" || changed.TUN {
		t.Fatalf("snapshot did not use the current adapter: %+v", changed)
	}
}

type testTun struct {
	tunCapability
	configs  []LC.Tun
	closes   int
	fail     bool
	closeErr error
	dns      tunDNSStatus
}

type openingTun struct {
	testTun
	opened  chan struct{}
	release chan struct{}
	routed  bool
}

func (d *openingTun) Open(_ context.Context, config LC.Tun) (*tunDevice, error) {
	d.routed = config.AutoRoute
	close(d.opened)
	<-d.release
	return &tunDevice{Closer: d, dns: d.dns}, nil
}

func (d *openingTun) Close() error {
	d.routed = false
	return d.testTun.Close()
}

func TestAbandonedTUNRollsBackAfterOpen(t *testing.T) {
	for _, reason := range []string{"disconnect", "deadline"} {
		t.Run(reason, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				server, peer := net.Pipe()
				defer server.Close()
				defer peer.Close()
				parent, stop := context.WithTimeout(t.Context(), time.Minute)
				defer stop()
				ctx, cancel := singleRequestContext(parent, server)
				defer cancel()
				d := &openingTun{testTun: testTun{tunCapability: tunCapability{true, "ready"}},
					opened: make(chan struct{}), release: make(chan struct{})}
				h := &Coordinator{engine: engine{in: &ingress{}, tunAdapter: d}, changed: make(chan struct{})}
				done := make(chan error, 1)
				go func() {
					_, err := h.setTUNEnabled(ctx, true)
					done <- err
				}()
				<-d.opened
				if !d.routed {
					t.Fatal("fixture did not acquire the requested routes")
				}
				if reason == "disconnect" {
					peer.Close()
				}
				<-ctx.Done()
				close(d.release)
				if err := <-done; !errors.Is(err, ctx.Err()) || d.closes != 1 || d.routed ||
					h.engine.tun != nil || h.engine.options.TUN {
					t.Fatalf("abandoned open: err=%v closes=%d routed=%t engine=%v enabled=%t",
						err, d.closes, d.routed, h.engine.tun, h.engine.options.TUN)
				}
			})
		})
	}
}

func (t *testTun) Readiness() tunCapability { return t.tunCapability }
func (t *testTun) Close() error             { t.closes++; return t.closeErr }
func (t *testTun) Open(_ context.Context, config LC.Tun) (*tunDevice, error) {
	t.configs = append(t.configs, config)
	if t.fail {
		return nil, errors.New("fixture open error")
	}
	return &tunDevice{Closer: t, dns: t.dns}, nil
}

func TestAbandonedTUNRequestCannotChangeRoutes(t *testing.T) {
	for _, reason := range []string{"disconnect", "deadline"} {
		t.Run(reason, func(t *testing.T) {
			server, peer := net.Pipe()
			defer server.Close()
			defer peer.Close()
			timeout := time.Minute
			if reason == "deadline" {
				timeout = 10 * time.Millisecond
			}
			parent, stop := context.WithTimeout(t.Context(), timeout)
			defer stop()
			ctx, cancel := singleRequestContext(parent, server)
			defer cancel()
			device := &testTun{tunCapability: tunCapability{true, "ready"}}
			h := &Coordinator{engine: engine{in: &ingress{}, tunAdapter: device}, changed: make(chan struct{})}
			h.mu.Lock()
			done := make(chan error, 1)
			go func() {
				_, err := h.setTUNEnabled(ctx, true)
				done <- err
			}()
			if reason == "disconnect" {
				peer.Close()
			}
			<-ctx.Done()
			h.mu.Unlock()
			if err := <-done; !errors.Is(err, ctx.Err()) || len(device.configs) != 0 || h.engine.options.TUN {
				t.Fatalf("abandoned request changed the TUN: %v", err)
			}
		})
	}
}

func TestRuntimeTUNPreferenceAndLiveIngress(t *testing.T) {
	s := startTest(t, isolated(t))
	device := &testTun{tunCapability: tunCapability{true, "ready"}}
	s.host.mu.Lock()
	s.host.engine.tunAdapter = device
	s.host.mu.Unlock()
	toggle := func(request string, want map[string]any) {
		t.Helper()
		c := connect(t, s.Ready(), 'T')
		defer c.Close()
		if err := writeFrame(c, []byte(request)); err != nil {
			t.Fatal(err)
		}
		b, err := readFrame(c, 256)
		var got map[string]any
		if err != nil || json.Unmarshal(b, &got) != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("T %s = %s, %v; want %v", request, b, err, want)
		}
	}
	ok := func(enabled, active bool) map[string]any {
		return map[string]any{"ok": true, "tun_enabled": enabled, "tun_active": active, "restart_required": false}
	}
	for _, bad := range []string{`{}`, `{"enabled":null}`, `{"enabled":"true"}`, `false`,
		`{"enabled":false,"enabled":true}`, `{"enabled":true,"other":1}`, `{"enabled":true}{}`} {
		toggle(bad, map[string]any{"ok": false, "reason": "invalid_request"})
	}
	c := connect(t, s.Ready(), 'T')
	// The server may close as soon as it reads the oversized length.
	// Send the complete frame in one write so the assertion observes that close.
	frame := make([]byte, 4+257)
	binary.BigEndian.PutUint32(frame, 257)
	if _, err := c.Write(frame); err != nil {
		t.Fatal(err)
	}
	if _, err := readFrame(c, 256); err == nil {
		t.Fatal("oversized TUN request was admitted")
	}
	c.Close()
	_, changed := s.host.event()
	toggle(`{"enabled":true}`, ok(true, false))
	select {
	case <-changed:
	default:
		t.Fatal("preference change did not notify watchers")
	}
	control := connect(t, s.Ready(), 'C')
	id := saveProfile(t, control)
	session := startProfile(t, control, id)
	started, _ := s.host.event()
	if !started.TUN || !started.TUNEnabled || len(device.configs) != 1 {
		t.Fatalf("start did not apply the idle preference: %+v", started)
	}
	config := device.configs[0]
	if !reflect.DeepEqual(config.Inet4Address, []netip.Prefix{netip.MustParsePrefix("198.18.0.1/30")}) ||
		!reflect.DeepEqual(config.Inet6Address, []netip.Prefix{netip.MustParsePrefix("fdfe:dcba:9876::1/126")}) || !config.AutoRoute ||
		config.StrictRoute != (platformID() == pb.Platform_PLATFORM_WINDOWS) || !slices.Equal(config.DNSHijack, []string{"any:53"}) {
		t.Fatal("missing dual-stack TUN auto-route", config)
	}
	// The adapter installs only default routes. More-specific on-link LAN
	// and loopback routes keep precedence when Windows enables its DNS filters.
	routes, err := (&singtun.Options{AutoRoute: config.AutoRoute, StrictRoute: config.StrictRoute,
		Inet4Address: config.Inet4Address, Inet6Address: config.Inet6Address,
		Inet4RouteAddress: config.Inet4RouteAddress, Inet6RouteAddress: config.Inet6RouteAddress,
		Inet4RouteExcludeAddress: config.Inet4RouteExcludeAddress, Inet6RouteExcludeAddress: config.Inet6RouteExcludeAddress,
	}).BuildAutoRouteRanges(false)
	if err != nil || !slices.Equal(routes, []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0"), netip.MustParsePrefix("::/0")}) {
		t.Fatal("TUN unexpectedly competes with local routes", routes, err)
	}
	toggle(`{"enabled":true}`, ok(true, true))
	s.host.mu.Lock()
	device.tunCapability = tunCapability{TUNReason: "requires_elevation"}
	s.host.mu.Unlock()
	toggle(`{"enabled":true}`, map[string]any{"ok": false, "reason": "requires_elevation"})
	toggle(`{"enabled":false}`, ok(false, false))
	toggle(`{"enabled":false}`, ok(false, false))
	for _, reason := range []string{"requires_elevation", "driver_unavailable", "device_unavailable", "unsupported_platform"} {
		s.host.mu.Lock()
		device.tunCapability = tunCapability{TUNReason: reason}
		s.host.mu.Unlock()
		toggle(`{"enabled":true}`, map[string]any{"ok": false, "reason": reason})
	}
	s.host.mu.Lock()
	device.tunCapability = tunCapability{true, "ready"}
	device.fail = true
	s.host.mu.Unlock()
	toggle(`{"enabled":true}`, map[string]any{"ok": false, "reason": "open_failed"})
	failed, _ := s.host.event()
	if failed.TUN || failed.TUNEnabled || failed.Owner != started.Owner || failed.Mixed != started.Mixed {
		t.Fatal("failed live open disturbed the proxy session or preference")
	}
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "ok") }))
	defer origin.Close()
	if got, err := httpThrough(started.Mixed, origin.URL); err != nil || got != "ok" {
		t.Fatal("mixed listener stopped forwarding after failed TUN open", got, err)
	}
	s.host.mu.Lock()
	device.fail = false
	s.host.mu.Unlock()
	toggle(`{"enabled":true}`, ok(true, true))
	live, _ := s.host.event()
	if !live.TUN || !live.TUNEnabled || live.Owner != started.Owner || live.Mixed != started.Mixed ||
		len(device.configs) != 3 || !reflect.DeepEqual(device.configs[0], device.configs[2]) || device.closes != 1 {
		t.Fatal("live toggle replaced the running session or used a different TUN configuration")
	}
	s.host.mu.Lock()
	device.closeErr = errors.New("fixture cleanup error")
	s.host.mu.Unlock()
	toggle(`{"enabled":false}`, map[string]any{"ok": false, "reason": "close_failed"})
	retired, _ := s.host.event()
	if retired.TUN || retired.TUNEnabled || retired.Mixed != started.Mixed {
		t.Fatal("cleanup error left a retired TUN active or disturbed local ingress")
	}
	toggle(`{"enabled":false}`, ok(false, false))
	s.host.mu.Lock()
	device.closeErr = nil
	s.host.mu.Unlock()
	toggle(`{"enabled":true}`, ok(true, true))
	stopProfile(t, control, session)
	stopped, _ := s.host.event()
	if stopped.TUN || !stopped.TUNEnabled || device.closes != 3 {
		t.Fatal("stop did not release TUN and retain the preference")
	}
	s.host.mu.Lock()
	device.tunCapability = tunCapability{TUNReason: "device_unavailable"}
	s.host.mu.Unlock()
	toggle(`{"enabled":false}`, ok(false, false))
}

func TestTUNAndAdoptedPolicyAdmission(t *testing.T) {
	s := startTest(t, isolated(t))
	c := connect(t, s.Ready(), 'C')
	id := saveProfile(t, c)
	s.host.mu.Lock()
	s.host.engine.options.TUN = true
	if s.host.engine.tunAdapter.Readiness().TUNAvailable {
		s.host.engine.tunAdapter = unavailableTun{t}
	}
	s.host.mu.Unlock()
	snapshot := func() *pb.HostDurableSnapshot {
		return result(t, c, request(t, 219, &pb.HostSnapshotRequest{})).GetGetHostSnapshot().Durable
	}
	start := func(policy string) *pb.ResponseEnvelope {
		snap := snapshot()
		return exchange(t, c, request(t, 212, &pb.StartTunnelRequest{ProfileId: id, SmartRouting: proto.Bool(false),
			ExpectedRoutingPolicySha256: policy, ExpectedHostStateVersion: snap.HostStateVersion, ExpectedTunnel: snap.TunnelLifecycle.Session}))
	}
	if r := start(""); r.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_PERMISSION_DENIED || snapshot().TunnelLifecycle.Session.GetSession() != nil {
		t.Fatalf("unprivileged TUN was admitted: %v", r.GetError())
	}
	s.host.mu.Lock()
	s.host.engine.options.TUN = false
	s.host.mu.Unlock()
	cfg := func() *pb.RuntimeConfigResponse {
		return result(t, c, request(t, 110, &pb.RuntimeConfigRequest{ProfileId: id})).GetGetRuntimeConfig()
	}
	snap := snapshot()
	adopt := request(t, 132, &pb.AdoptLegacyRoutingPolicyAuthorityRequest{ExpectedCatalogStateVersion: cfg().StateVersion,
		LegacySmartRouting: proto.Bool(true), LegacyPreferencesGeneration: snap.Preferences.Generation, LegacyHostStateVersion: snap.HostStateVersion})
	if exchange(t, c, adopt).GetError().GetCode() != pb.ErrorCode_ERROR_CODE_UNSUPPORTED_OPERATION {
		t.Fatal("public IPC admitted a host-internal migration witness")
	}
	// Emulate opening an existing Core store with adopted policy authority.
	b, err := proto.Marshal(adopt)
	if err != nil {
		t.Fatal(err)
	}
	var migrated pb.ResponseEnvelope
	if err := proto.Unmarshal(core.DesktopExecutor().Execute(t.Context(), b), &migrated); err != nil || migrated.GetError() != nil {
		t.Fatalf("creating adopted Core state: %v %v", err, migrated.GetError())
	}
	hash := cfg().GetRoutingPolicy().GetPolicySha256()
	if hash == "" || start(digest([]byte("stale"))).GetError().GetCode() != pb.ErrorCode_ERROR_CODE_CONFLICT {
		t.Fatal("adopted policy did not enforce the original Start expectation")
	}
	r := start(hash)
	if err := r.GetError(); err != nil {
		t.Fatal(err)
	}
	applied := r.GetExecute().GetStartTunnel().Tunnel.Lifecycle.ArtifactApply.AppliedArtifact
	if applied.GetRoutingPolicySha256() != hash || !applied.GetSmartRouting() {
		t.Fatal("start did not apply Core's adopted policy")
	}
	snap = snapshot()
	reload := result(t, c, request(t, 205, &pb.ApplyTunnelPreferencesRequest{SmartRouting: proto.Bool(false),
		ExpectedHostStateVersion: snap.HostStateVersion, ExpectedPreferencesGeneration: snap.Preferences.Generation, ExpectedTunnel: snap.TunnelLifecycle.Session})).GetApplyTunnelPreferences()
	if reload.Tunnel.Lifecycle.ArtifactApply.AppliedArtifact.GetRoutingPolicySha256() != hash {
		t.Fatal("reload lost Core policy authority")
	}
	stopProfile(t, c, reload.Tunnel)
}

func activityRef(op pb.Operation) *pb.ActivityRequestRef {
	now := time.Now().UnixMilli()
	end := now + 60000
	return &pb.ActivityRequestRef{LogicalId: proto.String(fmt.Sprintf("a1:%d:%d:%d:%s", op, now, end, randomHex(16))),
		Operation: op.Enum(), CreatedUnixMs: &now, ExpiresUnixMs: &end, PayloadFingerprint: proto.String(digest([]byte("{}")))}
}

func TestDesktopContentAndPermissionReceipts(t *testing.T) {
	s := startTest(t, isolated(t))
	c := connect(t, s.Ready(), 'C')
	ref := activityRef(207)
	p := result(t, c, request(t, 207, &pb.EnsureNotificationPermissionRequest{Action: &pb.EnsureNotificationPermissionRequest_Begin{
		Begin: &pb.BeginEnsureNotificationPermissionRequest{Ref: ref}}})).GetEnsureNotificationPermission()
	if p.GetCompleted() == nil || p.GetCompleted().GetRequired() || p.GetCompleted().GetGranted() || p.GetCompleted().GetRequested() {
		t.Fatalf("invalid desktop permission receipt: %v", p)
	}
	content := []byte("mode: rule\nrules:\n  - MATCH,DIRECT\n")
	path := filepath.Join(t.TempDir(), "picked.yaml")
	if err := os.WriteFile(path, content, 0600); err != nil {
		t.Fatal(err)
	}
	s.host.mu.Lock()
	s.host.picker = true
	s.host.pick = func(context.Context) (string, error) { return path, nil }
	s.host.mu.Unlock()
	ref = activityRef(211)
	begin := request(t, 211, &pb.PickProfileFileRequest{Action: &pb.PickProfileFileRequest_Begin{Begin: &pb.BeginPickProfileFileRequest{Ref: ref}}})
	pick := result(t, c, begin).GetPickProfileFile()
	deadline := time.Now().Add(3 * time.Second)
	for pick.GetReceipt().GetState() == pb.ActivityRequestState_ACTIVITY_REQUEST_STATE_PENDING && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
		pick = result(t, c, request(t, 211, &pb.PickProfileFileRequest{Action: &pb.PickProfileFileRequest_Query{Query: &pb.QueryActivityRequest{Ref: ref}}})).GetPickProfileFile()
	}
	file := pick.GetCompleted()
	if file.GetSourceName() != "picked.yaml" || file.GetContentLease().GetDescriptor_().GetContentSha256() != digest(content) {
		t.Fatalf("file picker did not stage the selected file: %v", pick)
	}
	if replay := result(t, c, begin).GetPickProfileFile(); !replay.Receipt.GetReplayed() || !proto.Equal(replay.GetCompleted(), file) {
		t.Fatal("file picker replay lost the existing content lease")
	}
	preview := request(t, 103, &pb.ImportProfileRequest{SourceName: file.GetSourceName(), ContentDescriptor: file.ContentLease.Descriptor_})
	preview.ProfileContentLease = file.ContentLease
	result(t, c, preview)

	const url = "https://example.com/profile.yaml"
	sub := &pb.FetchProfileSubscriptionRequest{Url: url, ExpectedUrlSha256: digest([]byte("unrelated"))}
	if e := exchange(t, c, request(t, 224, sub)).GetError(); e.GetCode() != pb.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatal("subscription accepted wrong fingerprint")
	}
	for _, target := range []string{"127.0.0.1", "169.254.169.254", "::1"} {
		if ip := netip.MustParseAddr(target); permittedAddress(ip, false) || permittedAddress(ip, true) {
			t.Fatalf("subscription allowed %s", target)
		}
	}
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(content) }))
	defer origin.Close()
	// Keep TLS and hostname verification intact while sending the fixture to
	// loopback without modifying DNS, trust roots or the production dial policy.
	transport := origin.Client().Transport.(*http.Transport).Clone()
	transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, network, origin.Listener.Addr().String())
	}
	sub.ExpectedUrlSha256 = digest([]byte(url))
	s.host.mu.Lock()
	s.host.subscriptionClient = func(bool) *http.Client { return &http.Client{Transport: transport} }
	s.host.mu.Unlock()
	fetched := result(t, c, request(t, 224, sub)).GetFetchProfileSubscription()
	if fetched.GetLease().GetDescriptor_().GetContentSha256() != digest(content) || fetched.SourceUrlSha256 != sub.ExpectedUrlSha256 {
		t.Fatalf("subscription staging: %v", fetched)
	}
}

func TestSlowSubscriptionAllowsEventsAndStop(t *testing.T) {
	for _, replaceCore := range []bool{false, true} {
		t.Run(fmt.Sprintf("replace-core-%t", replaceCore), func(t *testing.T) {
			s := startTest(t, isolated(t))
			c := connect(t, s.Ready(), 'C')
			started := startProfile(t, c, saveProfile(t, c))
			events := connect(t, s.Ready(), 'E')
			nextEvent(t, events, true)

			reading, release := make(chan struct{}), make(chan struct{})
			origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, "rules:")
				w.(http.Flusher).Flush()
				close(reading)
				select {
				case <-release:
					fmt.Fprint(w, " [MATCH,DIRECT]")
				case <-r.Context().Done():
				}
			}))
			defer origin.Close()
			finish := sync.OnceFunc(func() { close(release) })
			defer finish()
			tr := origin.Client().Transport.(*http.Transport).Clone()
			tr.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
				return new(net.Dialer).DialContext(ctx, network, origin.Listener.Addr().String())
			}
			s.host.mu.Lock()
			s.host.subscriptionClient = func(bool) *http.Client { return &http.Client{Transport: tr} }
			s.host.mu.Unlock()
			const url = "https://example.com/profile.yaml"
			q := request(t, 224, &pb.FetchProfileSubscriptionRequest{Url: url, ExpectedUrlSha256: digest([]byte(url))})
			conn := connect(t, s.Ready(), 'C')
			replies := make(chan *pb.ResponseEnvelope, 1)
			go func() { reply, _ := framedExchange(conn, q); replies <- reply }()
			select {
			case <-reading:
			case <-time.After(3 * time.Second):
				t.Fatal("download did not enter body read")
			}
			nextEvent(t, events, true) // an independent heartbeat during the blocked read
			stop := request(t, 213, &pb.StopTunnelRequest{Reason: pb.TunnelStopReason_TUNNEL_STOP_REASON_USER,
				ExpectedTunnel: started.Lifecycle.Session.GetSession(), ExpectedHostStateVersion: started.Lifecycle.HostStateVersion})
			stop.DeadlineUnixMs = proto.Int64(time.Now().Add(3 * time.Second).UnixMilli())
			result(t, c, stop)
			nextEvent(t, events, false)
			if replaceCore {
				result(t, c, request(t, 100, &pb.InitializeCoreRequest{DataDir: s.Ready().DataDir}))
			}
			finish()
			reply := <-replies
			if replaceCore {
				if reply.GetError().GetCode() != pb.ErrorCode_ERROR_CODE_UNAVAILABLE {
					t.Fatalf("download staged into a replacement service: %v", reply)
				}
			} else if reply.GetExecute().GetFetchProfileSubscription().GetLease() == nil {
				t.Fatalf("stop invalidated the unchanged Core: %v", reply)
			}
		})
	}
}
