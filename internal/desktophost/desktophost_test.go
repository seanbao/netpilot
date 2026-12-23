//go:build (linux && !android) || windows

package desktophost

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/transport/socks5"
	"github.com/metacubex/mihomo/tunnel"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/controlv1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"golang.org/x/net/proxy"
	"golang.org/x/sync/errgroup"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func isolated(t *testing.T) Options {
	t.Helper()
	base, err := os.MkdirTemp("", "np6-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(base) })
	return Options{DataDir: filepath.Join(base, "data"), RuntimeDir: filepath.Join(base, "run")}
}
func privateTestDir(t *testing.T) string {
	t.Helper()
	dir := isolated(t).DataDir
	if err := privateDirectory(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}
func startTest(t *testing.T, o Options) *Server {
	t.Helper()
	s, err := Start(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}
func connect(t *testing.T, r Ready, mode byte) net.Conn {
	t.Helper()
	c, err := net.DialTimeout(r.Transport, r.Address, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	if r.TokenFile != "" {
		b, err := os.ReadFile(r.TokenFile)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = c.Write(b); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = c.Write([]byte{mode}); err != nil {
		t.Fatal(err)
	}
	return c
}
func envelope() *pb.RequestEnvelope {
	return &pb.RequestEnvelope{ProtocolVersion: proto.Uint32(pb.ProtocolVersion), SchemaFingerprint: proto.String(pb.SchemaFingerprint), RequestId: proto.String(randomHex(8)), DeadlineUnixMs: proto.Int64(time.Now().Add(time.Minute).UnixMilli())}
}
func request(t *testing.T, op pb.Operation, payload proto.Message) *pb.RequestEnvelope {
	t.Helper()
	e := new(pb.ExecuteRequest)
	m := e.ProtoReflect()
	f := m.Descriptor().Fields().ByNumber(protoreflect.FieldNumber(op))
	m.Set(f, protoreflect.ValueOfMessage(payload.ProtoReflect()))
	r := envelope()
	r.Request = &pb.RequestEnvelope_Execute{Execute: e}
	if requiresRef(op) {
		b, err := controlv1.CanonicalMutationPayload(payload)
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now().UnixMilli()
		end := start + 600000
		r.MutationRef = &pb.MutationRef{LogicalId: fmt.Sprintf("m1:%d:%d:%s", start, end, randomHex(16)), Operation: op, PayloadFingerprint: digest(b), CreatedUnixMs: start, ExpiresUnixMs: end}
	}
	return r
}
func framedExchange(c net.Conn, r *pb.RequestEnvelope) (*pb.ResponseEnvelope, error) {
	b, err := proto.Marshal(r)
	if err != nil {
		return nil, err
	}
	c.SetDeadline(time.Now().Add(time.Minute))
	if err := writeFrame(c, b); err != nil {
		return nil, err
	}
	b, err = readFrame(c, maxResponse)
	if err != nil {
		return nil, err
	}
	out := new(pb.ResponseEnvelope)
	if err := proto.Unmarshal(b, out); err != nil {
		return nil, err
	}
	if out.GetRequestId() != r.GetRequestId() || out.GetSchemaFingerprint() != pb.SchemaFingerprint || out.GetCompletedUnixMs() <= 0 {
		return nil, errors.New("invalid response correlation")
	}
	return out, nil
}
func exchange(t *testing.T, c net.Conn, r *pb.RequestEnvelope) *pb.ResponseEnvelope {
	t.Helper()
	out, err := framedExchange(c, r)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
func result(t *testing.T, c net.Conn, r *pb.RequestEnvelope) *pb.ExecuteResponse {
	t.Helper()
	out := exchange(t, c, r)
	if out.GetError() != nil || out.GetExecute() == nil {
		op, _ := operation(r.GetExecute())
		t.Fatalf("OP%d failed: %v", op, out.GetError())
	}
	return out.GetExecute()
}
func saveProfile(t *testing.T, c net.Conn) string {
	t.Helper()
	return saveProfileContent(t, c, []byte("mode: rule\nallow-lan: true\nmixed-port: 23155\nprofile: {store-selected: true}\nproxy-groups:\n  - name: Choice\n    type: select\n    proxies: [DIRECT, REJECT]\nrules:\n  - MATCH,Choice\n"), false)
}

func saveProfileContent(t *testing.T, c net.Conn, data []byte, adopted bool) string {
	t.Helper()
	now := time.Now()
	l := &pb.ProfileContentLease{OpaqueToken: proto.String(randomHex(32)), Descriptor_: &pb.ProfileContentDescriptor{ContentSizeBytes: proto.Uint64(uint64(len(data))), ContentSha256: proto.String(digest(data))}, CreatedUnixMs: proto.Int64(now.UnixMilli()), ExpiresUnixMs: proto.Int64(now.Add(time.Minute).UnixMilli())}
	for _, p := range []*pb.PutProfileContentRequest{
		{Action: &pb.PutProfileContentRequest_Begin{Begin: &pb.BeginPutProfileContentRequest{Lease: l}}},
		{Action: &pb.PutProfileContentRequest_Append{Append: &pb.AppendPutProfileContentRequest{Lease: l, Chunk: data, OffsetBytes: proto.Uint64(0), ChunkSha256: l.Descriptor_.ContentSha256}}},
		{Action: &pb.PutProfileContentRequest_Finalize{Finalize: &pb.FinalizePutProfileContentRequest{Lease: l}}},
	} {
		result(t, c, request(t, 125, p))
	}
	preview := request(t, 103, &pb.ImportProfileRequest{SourceName: "local.yaml", ContentDescriptor: l.Descriptor_})
	preview.ProfileContentLease = l
	if result(t, c, preview).GetImportProfile().Profile == nil {
		t.Fatal("import missing profile")
	}
	q := &pb.SaveProfileRequest{SourceName: "local.yaml", ContentDescriptor: l.Descriptor_}
	if adopted {
		q.InitialRoutingPolicy = &pb.InitialRoutingPolicySelection{Selection: &pb.InitialRoutingPolicySelection_BuiltIn{BuiltIn: &pb.SelectBuiltInPolicyCommand{
			Ref: &pb.BuiltInPolicyRef{Id: "smart-balanced-v1", Version: 2}, ExpectedProfileContentSha256: digest(data),
		}}}
	}
	save := request(t, 104, q)
	save.ProfileContentLease = l
	id := result(t, c, save).GetSaveProfile().ProfileId
	result(t, c, request(t, 106, &pb.ActivateProfileRequest{ProfileId: id}))
	return id
}
func startProfile(t *testing.T, c net.Conn, id string) *pb.TunnelStatusResponse {
	t.Helper()
	return startProfileWithPolicy(t, c, id, "")
}
func startProfileWithPolicy(t *testing.T, c net.Conn, id, policy string) *pb.TunnelStatusResponse {
	t.Helper()
	host := result(t, c, request(t, 219, &pb.HostSnapshotRequest{})).GetGetHostSnapshot()
	r := request(t, 212, &pb.StartTunnelRequest{ProfileId: id, SmartRouting: proto.Bool(false), ExpectedRoutingPolicySha256: policy, ExpectedTunnel: host.Durable.TunnelLifecycle.Session, ExpectedHostStateVersion: host.Durable.HostStateVersion})
	started := result(t, c, r).GetStartTunnel()
	replay := result(t, c, r).GetStartTunnel()
	if !replay.Command.Replayed || !proto.Equal(replay.Tunnel.Lifecycle, started.Tunnel.Lifecycle) {
		t.Fatal("start replay changed tunnel")
	}
	return started.Tunnel
}
func stopProfile(t *testing.T, c net.Conn, s *pb.TunnelStatusResponse) {
	t.Helper()
	r := request(t, 213, &pb.StopTunnelRequest{Reason: pb.TunnelStopReason_TUNNEL_STOP_REASON_USER, ExpectedTunnel: s.Lifecycle.Session.GetSession(), ExpectedHostStateVersion: s.Lifecycle.HostStateVersion})
	if result(t, c, r).GetStopTunnel().Tunnel.Runtime.GetIngressActive() {
		t.Fatal("stop left ingress active")
	}
}
func nextEvent(t *testing.T, c net.Conn, running bool) desktopEvent {
	t.Helper()
	c.SetDeadline(time.Now().Add(6 * time.Second))
	for {
		data, err := readFrame(c, maxResponse)
		if err != nil {
			t.Fatal(err)
		}
		var e desktopEvent
		if err = json.Unmarshal(data, &e); err != nil {
			t.Fatal(err)
		}
		if (e.Mixed != "") == running {
			return e
		}
	}
}
func httpThrough(address, endpoint string) (string, error) {
	u, _ := url.Parse("http://" + address)
	tr := &http.Transport{Proxy: http.ProxyURL(u), DisableKeepAlives: true}
	defer tr.CloseIdleConnections()
	res, err := (&http.Client{Transport: tr, Timeout: 3 * time.Second}).Get(endpoint)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	return string(b), err
}

type memoryProxy struct{ values map[string]proxyValue }

func (m memoryProxy) read(_ context.Context, k string) (proxyValue, error) {
	value := m.values[k]
	value.Key = k
	return value, nil
}
func (m memoryProxy) write(_ context.Context, v proxyValue) error { m.values[v.Key] = v; return nil }
func (m memoryProxy) settings(a *net.TCPAddr) []proxyValue {
	return []proxyValue{{Key: "server", Value: a.String(), Present: true}, {Key: "enable", Value: "1", Present: true}}
}
func (memoryProxy) notify() error { return nil }
func TestOverBudgetCompiledReloadPreservesServingSession(t *testing.T) {
	if routing.MaxRouteCatalogRules != tunnel.MaxRouteAuthorityRules || tunnel.MaxRouteAuthorityRules != model.MaxProfileRuleItems+1024 {
		t.Fatal("compiled catalog limits disagree with user capacity and overlay headroom")
	}
	s := startTest(t, isolated(t))
	c := connect(t, s.Ready(), 'C')
	id := saveProfile(t, c)
	status := startProfile(t, c, id)
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "serving") }))
	defer origin.Close()
	s.host.mu.Lock()
	address := s.host.engine.in.listener.Address()
	s.host.mu.Unlock()
	checkProxy := func() {
		t.Helper()
		if body, err := httpThrough(address, origin.URL); err != nil || body != "serving" {
			t.Fatalf("active mixed listener returned %q, %v", body, err)
		}
	}
	checkProxy()
	candidate := &pb.PrepareTunnelArtifactResponse{ConfigYaml: "mode: rule\nprofile: {store-selected: false}\nrules: ['SUB-RULE,(NETWORK,TCP),nested']\nsub-rules:\n  nested:\n" +
		strings.Repeat("    - MATCH,REJECT\n", tunnel.MaxRouteAuthorityRules)}
	s.host.mu.Lock()
	before := s.host.engine.in
	err := s.host.applyDesktopArtifact(context.Background(), id, nil, "", "rejected-reload", &model.RuntimeConfig{}, candidate)
	sameListener := before == s.host.engine.in
	s.host.mu.Unlock()
	if !errors.Is(err, tunnel.ErrRouteAuthorityCapacity) || !sameListener {
		t.Fatalf("reload error %v, same listener %t", err, sameListener)
	}
	current := result(t, c, request(t, 214, &pb.TunnelStatusRequest{})).GetGetTunnelStatus()
	if !proto.Equal(status.Lifecycle.Session, current.Lifecycle.Session) || !current.Runtime.GetIngressActive() {
		t.Fatal("rejected candidate changed the running session")
	}
	checkProxy()
	stopProfile(t, c, current)
}

func TestBinaryDesktopLifecycle(t *testing.T) {
	o := isolated(t)
	s := startTest(t, o)
	c := connect(t, s.Ready(), 'C')
	events := connect(t, s.Ready(), 'E')
	nextEvent(t, events, false)
	fake := memoryProxy{map[string]proxyValue{"server": {Key: "server", Value: "previous.example:3128", Present: true}, "enable": {Key: "enable", Value: "0", Present: true}}}
	s.host.mu.Lock()
	s.host.engine.proxy = systemProxy{backend: fake, journal: filepath.Join(o.DataDir, "test-proxy.json")}
	s.host.engine.options.SystemProxy = true
	s.host.mu.Unlock()
	n := envelope()
	n.DeadlineUnixMs = nil
	n.Request = &pb.RequestEnvelope_Negotiate{Negotiate: &pb.NegotiateRequest{SupportedProtocolVersions: []uint32{1}, SchemaFingerprint: proto.String(pb.SchemaFingerprint), ClientName: "desktop-test", ClientVersion: "1", Platform: platformID()}}
	if negotiated := exchange(t, c, n).GetNegotiate(); negotiated == nil || negotiated.GetPlatform() != platformID() {
		t.Fatal("desktop negotiation failed")
	}
	id := saveProfile(t, c)
	status := startProfile(t, c, id)
	if !status.Runtime.GetIngressActive() || status.Lifecycle.State != pb.TunnelLifecycleState_TUNNEL_LIFECYCLE_STATE_RUNNING {
		t.Fatal(status)
	}
	address := nextEvent(t, events, true).Mixed
	host, _, _ := net.SplitHostPort(address)
	if host != "127.0.0.1" || fake.values["server"].Value != address {
		t.Fatalf("wrong proxy binding %q", address)
	}
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "proxy-reached-origin") }))
	defer origin.Close()
	if b, err := httpThrough(address, origin.URL); err != nil || b != "proxy-reached-origin" {
		t.Fatalf("HTTP mixed proxy: %q, %v", b, err)
	}
	checkSOCKSDatagram(t, address)
	d, err := proxy.SOCKS5("tcp", address, nil, proxy.Direct)
	if err != nil {
		t.Fatal(err)
	}
	stream, err := d.Dial("tcp", strings.TrimPrefix(origin.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	deadline := time.Now().Add(6 * time.Second)
	for {
		event := nextEvent(t, events, true)
		if event.Upload > 0 && event.Download > 0 && event.ConnectionCount > 0 && len(event.Connections) > 0 && event.Connections[0].ID != "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("event stream did not observe actual traffic and active connection IDs")
		}
	}
	read := func() *pb.ReadLiveSelectorGroupsResponse {
		return result(t, c, request(t, 167, &pb.ReadLiveSelectorGroupsRequest{ProfileId: &id})).GetReadLiveSelectorGroups()
	}
	check := func(member string) {
		t.Helper()
		for _, g := range read().Groups {
			if g.GroupName == "Choice" && g.Now == member {
				return
			}
		}
		t.Fatalf("live selector missing %s", member)
	}
	check("DIRECT")
	cfg := result(t, c, request(t, 110, &pb.RuntimeConfigRequest{ProfileId: id})).GetGetRuntimeConfig()
	selectReq := request(t, 166, &pb.SetSelectorGroupSelectionRequest{ProfileId: id, ExpectedConfigurationRevision: cfg.ConfigurationRevision, ExpectedControlRevision: proto.Uint64(cfg.GetSelectorOverrides().GetControlRevision()), CloseExistingConnections: proto.Bool(false), Action: &pb.SetSelectorGroupSelectionRequest_Select{Select: &pb.SelectGroupMember{GroupName: "Choice", MemberName: "REJECT"}}})
	if result(t, c, selectReq).GetSetSelectorGroupSelection().ControlRevision != 1 {
		t.Fatal("missing durable selector receipt")
	}
	check("REJECT")
	if b, _ := httpThrough(address, origin.URL); b == "proxy-reached-origin" {
		t.Fatal("new HTTP request ignored REJECT")
	}
	// This SOCKS connection predates OP166. Its first business byte goes
	// through the original DIRECT selection after the switch.
	stream.SetDeadline(time.Now().Add(3 * time.Second))
	fmt.Fprintf(stream, "GET / HTTP/1.0\r\nHost: localhost\r\n\r\n")
	b, err := io.ReadAll(stream)
	if err != nil || !strings.HasSuffix(string(b), "proxy-reached-origin") {
		t.Fatalf("live switch dropped SOCKS stream: %q %v", b, err)
	}
	current := result(t, c, request(t, 214, &pb.TunnelStatusRequest{})).GetGetTunnelStatus()
	if !proto.Equal(current.Lifecycle.Session, status.Lifecycle.Session) {
		t.Fatal("selector switch replaced the session")
	}
	// Reload the current Core artifact through the existing v1 preference command.
	snap := result(t, c, request(t, 219, &pb.HostSnapshotRequest{})).GetGetHostSnapshot().Durable
	apply := request(t, 205, &pb.ApplyTunnelPreferencesRequest{SmartRouting: proto.Bool(false), ExpectedPreferencesGeneration: snap.Preferences.Generation, ExpectedTunnel: snap.TunnelLifecycle.Session, ExpectedHostStateVersion: snap.HostStateVersion})
	current = result(t, c, apply).GetApplyTunnelPreferences().Tunnel
	check("REJECT")
	if addr := nextEvent(t, events, true).Mixed; addr != address {
		t.Fatalf("reload moved mixed listener to %s", addr)
	}
	idle, err := net.Dial("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	defer idle.Close()
	idle.Write([]byte{5})
	stopProfile(t, c, current)
	nextEvent(t, events, false)
	if fake.values["server"].Value != "previous.example:3128" || fake.values["enable"].Value != "0" {
		t.Fatal("prior proxy settings were not restored")
	}
	if leaked, err := net.DialTimeout("tcp", address, 300*time.Millisecond); err == nil {
		leaked.Close()
		t.Fatal("mixed port still listening")
	}
	rebound, err := net.ListenPacket("udp4", address)
	if err != nil {
		t.Fatalf("SOCKS5 UDP port survived Stop: %v", err)
	}
	rebound.Close()
	idle.SetReadDeadline(time.Now().Add(time.Second))
	var one [1]byte
	_, err = idle.Read(one[:])
	var ne net.Error
	if err == nil || errors.As(err, &ne) && ne.Timeout() {
		t.Fatal("untracked partial SOCKS handshake survived Stop")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s2 := startTest(t, o)
	c = connect(t, s2.Ready(), 'C')
	again := startProfile(t, c, id)
	check("REJECT")
	stopProfile(t, c, again)
}

func TestIPCAuthenticationAndFrameLimits(t *testing.T) {
	o := isolated(t)
	o.RuntimeDir = o.DataDir
	o.Listen = "127.0.0.1:0"
	o.TokenFile = "session.token"
	s := startTest(t, o)
	r := s.Ready()
	if runtime.GOOS != "windows" {
		for p, want := range map[string]os.FileMode{o.RuntimeDir: 0700, r.TokenFile: 0600} {
			st, err := os.Stat(p)
			if err != nil || st.Mode().Perm() != want {
				t.Fatalf("incorrect mode for %s", p)
			}
		}
	}
	token, err := os.ReadFile(r.TokenFile)
	if err != nil || len(token) != 65 {
		t.Fatal("invalid 256-bit token file")
	}
	for _, proof := range [][]byte{[]byte(strings.Repeat("0", 64) + "\n"), nil} {
		for _, channel := range []byte{'C', 'T'} {
			c, err := net.Dial("tcp", r.Address)
			if err != nil {
				t.Fatal(err)
			}
			c.SetDeadline(time.Now().Add(time.Second))
			c.Write(append(proof, channel))
			writeFrame(c, []byte(`{"enabled":true}`+strings.Repeat(" ", 80)))
			c.(*net.TCPConn).CloseWrite()
			if b, _ := io.ReadAll(c); len(b) != 0 {
				t.Fatalf("unauthenticated %c response", channel)
			}
			c.Close()
		}
	}
	for _, n := range []uint32{0, maxRequest + 1, ^uint32(0)} {
		c := connect(t, r, 'C')
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], n)
		c.Write(b[:])
		c.SetReadDeadline(time.Now().Add(time.Second))
		_, err = c.Read(b[:1])
		if !errors.Is(err, io.EOF) {
			t.Fatalf("frame %d: %v", n, err)
		}
	}
	c := connect(t, r, 'C')
	status := result(t, c, request(t, 206, &pb.NotificationPermissionStatusRequest{})).GetGetNotificationPermissionStatus()
	if status.GetRequired() || status.GetGranted() {
		t.Fatal("invented notification grant")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(r.TokenFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("retained token")
	}
	next := startTest(t, o)
	replaced, _ := os.ReadFile(next.Ready().TokenFile)
	if string(token) == string(replaced) {
		t.Fatal("token reused across launches")
	}
	connect(t, next.Ready(), 'Q')
	select {
	case <-next.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("authenticated supervisor shutdown was ignored")
	}
}

func TestConcurrentControlAndEventStreamsAcrossReloadAndStop(t *testing.T) {
	s := startTest(t, isolated(t))
	c := connect(t, s.Ready(), 'C')
	startProfile(t, c, saveProfile(t, c))
	var clients errgroup.Group
	for range 3 {
		events := connect(t, s.Ready(), 'E')
		nextEvent(t, events, true)
		clients.Go(func() error {
			for {
				b, err := readFrame(events, maxResponse)
				if err != nil {
					return err
				}
				var e desktopEvent
				if err := json.Unmarshal(b, &e); err != nil || e.Type != "snapshot" {
					return errors.New("invalid subscriber frame")
				}
				if e.Mixed == "" {
					if e.Owner != "" || e.SystemProxy {
						return errors.New("subscriber retained a stopped session")
					}
					return nil
				}
			}
		})
	}
	for range 4 {
		client := connect(t, s.Ready(), 'C')
		req := request(t, 214, &pb.TunnelStatusRequest{})
		clients.Go(func() error {
			for range 24 {
				req.RequestId = proto.String(randomHex(8))
				out, err := framedExchange(client, req)
				if err != nil {
					return err
				}
				status := out.GetExecute().GetGetTunnelStatus()
				if status.GetLifecycle() == nil || status.Runtime.GetIngressActive() != (status.Lifecycle.State == pb.TunnelLifecycleState_TUNNEL_LIFECYCLE_STATE_RUNNING) {
					return errors.New("inconsistent session state")
				}
			}
			return nil
		})
	}
	snap := result(t, c, request(t, 219, &pb.HostSnapshotRequest{})).GetGetHostSnapshot().Durable
	reload := request(t, 205, &pb.ApplyTunnelPreferencesRequest{SmartRouting: proto.Bool(false), ExpectedPreferencesGeneration: snap.Preferences.Generation,
		ExpectedTunnel: snap.TunnelLifecycle.Session, ExpectedHostStateVersion: snap.HostStateVersion})
	current := result(t, c, reload).GetApplyTunnelPreferences().Tunnel
	if !current.Runtime.GetIngressActive() || current.Lifecycle.Session.GetSession().Revision <= snap.TunnelLifecycle.Session.GetSession().Revision {
		t.Fatal("reload did not publish the new running revision")
	}
	// Simultaneous mutations with the same revision fence must have one winner.
	snap = result(t, c, request(t, 219, &pb.HostSnapshotRequest{})).GetGetHostSnapshot().Durable
	requests := []*pb.RequestEnvelope{
		request(t, 205, &pb.ApplyTunnelPreferencesRequest{SmartRouting: proto.Bool(false), ExpectedPreferencesGeneration: snap.Preferences.Generation,
			ExpectedTunnel: snap.TunnelLifecycle.Session, ExpectedHostStateVersion: snap.HostStateVersion}),
		request(t, 213, &pb.StopTunnelRequest{Reason: pb.TunnelStopReason_TUNNEL_STOP_REASON_USER,
			ExpectedTunnel: snap.TunnelLifecycle.Session.GetSession(), ExpectedHostStateVersion: snap.HostStateVersion}),
	}
	var writers errgroup.Group
	var replies [2]*pb.ResponseEnvelope
	start := make(chan struct{})
	for i, req := range requests {
		client := connect(t, s.Ready(), 'C')
		writers.Go(func() error {
			<-start
			reply, err := framedExchange(client, req)
			replies[i] = reply
			return err
		})
	}
	close(start)
	if err := writers.Wait(); err != nil {
		t.Fatal(err)
	}
	commits, conflicts := 0, 0
	for _, reply := range replies {
		if reply.GetExecute() != nil {
			commits++
		} else if reply.GetError().GetCode() == pb.ErrorCode_ERROR_CODE_CONFLICT {
			conflicts++
		}
	}
	if commits != 1 || conflicts != 1 {
		t.Fatalf("concurrent stop/reload returned %d commits and %d conflicts", commits, conflicts)
	}
	if reloaded := replies[0].GetExecute().GetApplyTunnelPreferences(); reloaded != nil {
		stopProfile(t, c, reloaded.Tunnel)
	}
	if err := clients.Wait(); err != nil {
		t.Fatal(err)
	}
}

func checkSOCKSDatagram(t *testing.T, proxy string) {
	t.Helper()
	origin, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer origin.Close()
	control, err := net.Dial("tcp", proxy)
	if err != nil {
		t.Fatal(err)
	}
	defer control.Close()
	control.SetDeadline(time.Now().Add(3 * time.Second))
	bound, err := socks5.ClientHandshake(control, socks5.ParseAddr("0.0.0.0:0"), socks5.CmdUDPAssociate, nil)
	if err != nil || bound.String() != proxy {
		t.Fatalf("SOCKS5 UDP association: %v, %v", bound, err)
	}
	client, err := net.Dial("udp4", bound.String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	client.SetDeadline(time.Now().Add(3 * time.Second))
	origin.SetDeadline(time.Now().Add(3 * time.Second))
	wire, err := socks5.EncodeUDPPacket(socks5.ParseAddr(origin.LocalAddr().String()), []byte("ping"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = client.Write(wire); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 256)
	n, peer, err := origin.ReadFrom(buf)
	if err != nil || string(buf[:n]) != "ping" {
		t.Fatalf("UDP origin: %q, %v", buf[:n], err)
	}
	if _, err = origin.WriteTo([]byte("pong"), peer); err != nil {
		t.Fatal(err)
	}
	n, err = client.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	addr, payload, err := socks5.DecodeUDPPacket(buf[:n])
	if err != nil || addr.String() != origin.LocalAddr().String() || string(payload) != "pong" {
		t.Fatalf("UDP client: %v %q %v", addr, payload, err)
	}
}
