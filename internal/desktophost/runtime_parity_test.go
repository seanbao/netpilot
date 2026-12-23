//go:build (linux && !android) || windows

package desktophost

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	native "github.com/seanbao/netpilot/mobile/mihomo"
	"google.golang.org/protobuf/proto"
)

func inspection[T any](t *testing.T, s *Server, mode byte, q any) T {
	t.Helper()
	c := connect(t, s.Ready(), mode)
	defer c.Close()
	data, err := json.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}
	if err = writeFrame(c, data); err != nil {
		t.Fatal(err)
	}
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	data, err = readFrame(c, maxResponse)
	if err != nil {
		t.Fatal(err)
	}
	var reply T
	if err := json.Unmarshal(data, &reply); err != nil {
		t.Fatal(err)
	}
	return reply
}

func TestPrivateRuntimeInspectionFrames(t *testing.T) {
	opts := isolated(t)
	opts.Listen = "127.0.0.1:0"
	s := startTest(t, opts)
	for mode, limit := range map[byte]uint32{'S': 32768, 'K': 512, 'U': 512, 'L': 512} {
		for _, authenticated := range []bool{false, true} {
			var c net.Conn
			if authenticated {
				c = connect(t, s.Ready(), mode)
				_ = binary.Write(c, binary.BigEndian, limit+1)
			} else {
				var err error
				c, err = net.Dial("tcp4", s.Ready().Address)
				if err != nil {
					t.Fatal(err)
				}
				_, _ = io.WriteString(c, strings.Repeat("0", 64)+"\n"+string(mode))
				_ = writeFrame(c, []byte(`{"action":"status"}`))
			}
			_ = c.SetReadDeadline(time.Now().Add(time.Second))
			var one [1]byte
			if n, err := c.Read(one[:]); n != 0 || err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
				t.Fatalf("%c auth=%t: %d %v", mode, authenticated, n, err)
			}
			c.Close()
		}
	}
	frame := `{"network_only":true}`
	frame += strings.Repeat(" ", 32768-len(frame))
	c := connect(t, s.Ready(), 'S')
	if err := writeFrame(c, []byte(frame)); err != nil {
		t.Fatal(err)
	}
	if data, err := readFrame(c, 512); err != nil || string(data) != `{"network":""}` {
		t.Fatalf("32 KiB selector frame: %s, %v", data, err)
	}
}

func TestDesktopSelectorInspection(t *testing.T) {
	s := startTest(t, isolated(t))
	c := connect(t, s.Ready(), 'C')
	id := saveProfile(t, c)
	status := startProfile(t, c, id)
	epoch := status.Runtime.Monitor.RouteAuthoritySource.OwnerEpoch
	readLive := func() *pb.ReadLiveSelectorGroupsResponse {
		return result(t, c, request(t, 167, &pb.ReadLiveSelectorGroupsRequest{ProfileId: &id})).GetReadLiveSelectorGroups()
	}
	readCore := func() *pb.RuntimeConfigResponse {
		return result(t, c, request(t, 110, &pb.RuntimeConfigRequest{ProfileId: id, ObservationLimit: 32, MetricSampleLimit: 32})).GetGetRuntimeConfig()
	}
	live, core := readLive(), readCore()
	var heads atomic.Int32
	entered := make(chan struct{}, 1)
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead || !r.Close {
			t.Error("probe must send a single-use HEAD")
		}
		heads.Add(1)
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/pass", 302)
		case "/wait":
			entered <- struct{}{}
			<-r.Context().Done()
		default:
			w.WriteHeader(204)
		}
	}))
	defer origin.Close()
	type probeReply struct {
		Owner          string `json:"owner_epoch"`
		Group, Network string
		Results        map[string]int64
	}
	q := selectorProbeRequest{Owner: epoch, Profile: id, Group: "Choice", URL: origin.URL, Expected: "200-204", TimeoutMS: 2000, Members: []string{"DIRECT", "REJECT"}}
	network := inspection[map[string]string](t, s, 'S', map[string]bool{"network_only": true})["network"]
	reply := inspection[*probeReply](t, s, 'S', q)
	if reply == nil || reply.Owner != epoch || reply.Network != network || reply.Group != q.Group || len(reply.Results) != 2 || reply.Results["DIRECT"] < 0 || reply.Results["REJECT"] != -1 {
		t.Fatalf("probe: %+v", reply)
	}
	q.Members = []string{"DIRECT"}
	q.URL += "/redirect"
	if got := inspection[probeReply](t, s, 'S', q); got.Results["DIRECT"] != -1 || heads.Load() != 2 {
		t.Fatal("probe followed redirect or ignored status", got)
	}
	after := readCore()
	if !proto.Equal(live, readLive()) || !proto.Equal(core.StateVersion, after.StateVersion) ||
		len(after.Observations) != len(core.Observations) || len(after.MetricSamples) != len(core.MetricSamples) {
		t.Fatal("manual inspection changed selectors, delay history or Core evidence")
	}
	for _, change := range []func(*selectorProbeRequest){
		func(q *selectorProbeRequest) { q.Owner = "old" }, func(q *selectorProbeRequest) { q.Profile = "other" },
		func(q *selectorProbeRequest) { q.URL = "http://user@localhost/" }, func(q *selectorProbeRequest) { q.Expected = "65740" },
		func(q *selectorProbeRequest) { q.Members = []string{"missing"} }, func(q *selectorProbeRequest) { q.TimeoutMS = 15001 },
		func(q *selectorProbeRequest) { q.Members = make([]string, 257) }, func(q *selectorProbeRequest) { q.Members = []string{"DIRECT", "DIRECT"} },
	} {
		invalid := q
		change(&invalid)
		if inspection[*probeReply](t, s, 'S', invalid) != nil {
			t.Fatal("accepted invalid probe")
		}
	}
	q.URL, q.TimeoutMS = origin.URL+"/wait", 15000
	waitForProbe := func() net.Conn {
		t.Helper()
		waiting := connect(t, s.Ready(), 'S')
		data, _ := json.Marshal(q)
		if err := writeFrame(waiting, data); err != nil {
			t.Fatal(err)
		}
		select {
		case <-entered:
		case <-time.After(3 * time.Second):
			t.Fatal("probe did not dial")
		}
		return waiting
	}
	waitForProbe().Close()
	retry := q
	retry.URL = origin.URL
	deadline := time.Now().Add(2 * time.Second)
	for inspection[*probeReply](t, s, 'S', retry) == nil {
		if time.Now().After(deadline) {
			t.Fatal("disconnected probe blocked the next request")
		}
		time.Sleep(10 * time.Millisecond)
	}
	waiting := waitForProbe()
	stopProfile(t, c, status)
	waiting.SetReadDeadline(time.Now().Add(2 * time.Second))
	data, err := readFrame(waiting, 4096)
	if err != nil || string(data) != "null" {
		t.Fatal("retired probe returned a result", string(data), err)
	}
	if network := inspection[map[string]string](t, s, 'S', map[string]bool{"network_only": true})["network"]; network != "" {
		t.Fatal("retired fingerprint", network)
	}
}

func TestDesktopSelectorDialBudgetAndNetworkFence(t *testing.T) {
	s := startTest(t, isolated(t))
	control := connect(t, s.Ready(), 'C')
	var yaml strings.Builder
	yaml.WriteString("proxy-groups:\n")
	var names []string
	for i := range 24 {
		name := fmt.Sprintf("member-%d", i)
		names = append(names, name)
		fmt.Fprintf(&yaml, "  - {name: %s, type: select, proxies: [DIRECT]}\n", name)
	}
	fmt.Fprintf(&yaml, "  - {name: Batch, type: select, proxies: [%s]}\nrules:\n  - MATCH,Batch\n", strings.Join(names, ", "))
	id := saveProfileContent(t, control, []byte(yaml.String()), false)
	status := startProfile(t, control, id)
	entered := make(chan struct{}, len(names))
	release := make(chan struct{})
	var started atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/waves" {
			if started.Add(1) <= 16 {
				<-r.Context().Done()
			}
			return
		}
		entered <- struct{}{}
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer origin.Close()
	defer close(release)
	q := selectorProbeRequest{Owner: status.Runtime.Monitor.RouteAuthoritySource.OwnerEpoch,
		Profile: id, Group: "Batch", URL: origin.URL, Expected: "200", TimeoutMS: 15000, Members: names}
	waves := q
	waves.URL, waves.TimeoutMS = origin.URL+"/waves", 1000
	reply := inspection[struct{ Results map[string]int64 }](t, s, 'S', waves)
	for i, name := range names {
		if delay, ok := reply.Results[name]; !ok || (delay >= 0) != (i >= 16) {
			t.Fatalf("unexpected per-member timeout for %s: %v", name, reply.Results)
		}
	}
	conn := connect(t, s.Ready(), 'S')
	data, _ := json.Marshal(q)
	if err := writeFrame(conn, data); err != nil {
		t.Fatal(err)
	}
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	for range 16 {
		select {
		case <-entered:
		case <-timer.C:
			t.Fatal("expected sixteen concurrent HEAD requests")
		}
	}
	if inspection[any](t, s, 'S', q) != nil {
		t.Fatal("accepted overlapping probe batch")
	}
	select {
	case <-entered:
		t.Fatal("exceeded sixteen concurrent dials")
	case <-time.After(50 * time.Millisecond):
	}
	h := s.host
	h.mu.Lock()
	err := h.engine.syncObservedNetwork(desktopNetworkSample{signature: "changed-during-probe", uplinkFacts: []string{"changed-during-probe"}, v4: true}, nil)
	h.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	data, err = readFrame(conn, 4096)
	if err != nil || string(data) != "null" {
		t.Fatal("published probe results for a retired network", string(data), err)
	}
}

func trackedPipe(t *testing.T) (statistic.Tracker, net.Conn) {
	t.Helper()
	conn, peer := net.Pipe()
	return trackTestConnection(t, conn, peer), peer
}

func trackTestConnection(t *testing.T, conn, peer net.Conn) statistic.Tracker {
	t.Helper()
	tracker := statistic.NewTCPTracker(outbound.NewConn(conn, outbound.NewDirect()), statistic.DefaultManager, &C.Metadata{UnderlayGeneration: statistic.UnderlayGeneration()}, nil, 0, 0, false)
	t.Cleanup(func() {
		peer.Close()
		if statistic.DefaultManager.Get(tracker.ID()) != nil {
			tracker.Close()
		}
	})
	return tracker
}

func TestDesktopMixedPortReservesBothProtocols(t *testing.T) {
	// Occupy only UDP on the first ephemeral TCP address, just before bind.
	// This exercises a real conflict without knowing the OS port range.
	var other net.PacketConn
	lc := net.ListenConfig{Control: func(network, address string, _ syscall.RawConn) error {
		if network == "udp4" && other == nil {
			var err error
			other, err = net.ListenPacket("udp4", address)
			return err
		}
		return nil
	}}
	i, err := newIngressWithConfig("127.0.0.1:0", lc)
	if other != nil {
		defer other.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	defer i.Close()
	addr := i.listener.Address()
	if other == nil || addr == other.LocalAddr().String() || i.reserved == nil || i.reserved.LocalAddr().String() != addr {
		t.Fatal("auto port did not reserve a fresh TCP/UDP pair")
	}
	// An explicit port must fail without publishing a different listener.
	if fixed, err := newIngress(other.LocalAddr().String()); fixed != nil || !errors.Is(err, ingressAddressInUse) {
		if fixed != nil {
			fixed.Close()
		}
		t.Fatal("fixed port ignored an occupied UDP socket", err)
	}
	rebound, err := net.Listen("tcp4", other.LocalAddr().String())
	if err != nil {
		t.Fatal("conflict leaked the TCP listener", err)
	}
	rebound.Close()
	if err := i.openUDP(); err != nil || i.udp.Address() != addr || i.reserved != nil {
		t.Fatal("SOCKS did not adopt the reserved socket", err)
	}
	if err := i.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestDesktopMixedPortReservationRollback(t *testing.T) {
	i, err := newIngress("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := i.listener.Address()
	// Simulate a failed configuration before the UDP handler is installed.
	if err := i.Close(); err != nil {
		t.Fatal(err)
	}
	if err := i.openUDP(); !errors.Is(err, net.ErrClosed) {
		t.Fatal("closed ingress reopened", err)
	}
	next, err := newIngress(addr)
	if err != nil {
		t.Fatal("pre-publication cleanup left a bound socket", err)
	}
	next.Close()
}

func TestDesktopMixedPortRetriesOnlyConflicts(t *testing.T) {
	for _, tc := range []struct {
		cause error
		want  int
	}{{ingressAddressInUse, 8}, {errors.New("denied"), 1}} {
		calls := 0
		lc := net.ListenConfig{Control: func(network, _ string, _ syscall.RawConn) error {
			if network == "udp4" {
				calls++
				return tc.cause
			}
			return nil
		}}
		i, err := newIngressWithConfig("127.0.0.1:0", lc)
		if i != nil {
			i.Close()
			t.Fatal("unexpected listener")
		}
		if !errors.Is(err, tc.cause) || calls != tc.want {
			t.Fatalf("bind %v returned %v after %d attempts, want %d", tc.cause, err, calls, tc.want)
		}
	}
}

func TestDesktopCloseConnectionInspection(t *testing.T) {
	s := startTest(t, isolated(t))
	c := connect(t, s.Ready(), 'C')
	profile := saveProfile(t, c)
	status := startProfile(t, c, profile)
	epoch := status.Runtime.Monitor.RouteAuthoritySource.OwnerEpoch
	tracker, peer := trackedPipe(t)
	closeID := func(owner, id string) string {
		return inspection[map[string]string](t, s, 'K', map[string]string{"owner_epoch": owner, "profile_id": profile, "id": id})["status"]
	}
	if closeID("retired", tracker.ID()) != "error" || closeID(epoch, "bad-id") != "error" || statistic.DefaultManager.Get(tracker.ID()) != tracker {
		t.Fatal("missing tracker fence")
	}
	if closeID(epoch, tracker.ID()) != "closed" || closeID(epoch, tracker.ID()) != "not_found" {
		t.Fatal("wrong close result")
	}
	peer.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := peer.Read(make([]byte, 1)); err != io.EOF {
		t.Fatal("socket still open", err)
	}
}

func TestDesktopCloseAllConnectionsInspection(t *testing.T) {
	s := startTest(t, isolated(t))
	c := connect(t, s.Ready(), 'C')
	closeAll := func(owner string) (string, int) {
		reply := inspection[struct {
			Status string
			Count  int `json:"closed_count"`
		}](t, s, 'K', map[string]any{"owner_epoch": owner, "all": true})
		return reply.Status, reply.Count
	}
	status := startProfile(t, c, saveProfile(t, c))
	epoch := status.Runtime.Monitor.RouteAuthoritySource.OwnerEpoch
	first, a := trackedPipe(t)
	second, b := trackedPipe(t)
	if result, _ := closeAll("retired"); result != "error" ||
		statistic.DefaultManager.Get(first.ID()) != first || statistic.DefaultManager.Get(second.ID()) != second {
		t.Fatal("retired owner affected current trackers")
	}
	if result, n := closeAll(epoch); result != "closed" || n != 2 {
		t.Fatal(result, n)
	}
	for _, peer := range []net.Conn{a, b} {
		peer.SetReadDeadline(time.Now().Add(time.Second))
		if _, err := peer.Read(make([]byte, 1)); err != io.EOF {
			t.Fatal("socket still open", err)
		}
	}
	if result, n := closeAll(epoch); result != "closed" || n != 0 {
		t.Fatal(result, n)
	}
	stopProfile(t, c, status)
	if result, _ := closeAll(epoch); result != "error" {
		t.Fatal("inactive runtime accepted close all")
	}
}

func TestDesktopUnderlayCutoff(t *testing.T) {
	s := startTest(t, isolated(t))
	c := connect(t, s.Ready(), 'C')
	startProfile(t, c, saveProfile(t, c))
	h := s.host
	h.mu.Lock()
	defer h.mu.Unlock()
	e := &h.engine
	e.network.desktopNetworkSample = desktopNetworkSample{}
	before := statistic.UnderlayGeneration()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	conn, err := net.DialTimeout("tcp4", listener.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	peer, err := listener.Accept()
	if err != nil {
		conn.Close()
		t.Fatal(err)
	}
	old := trackTestConnection(t, conn, peer)
	transfer := func(message string) {
		t.Helper()
		if err := conn.SetWriteDeadline(time.Now().Add(time.Second)); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(conn, message); err != nil {
			t.Fatal(err)
		}
		peer.SetReadDeadline(time.Now().Add(time.Second))
		buf := make([]byte, len(message))
		if _, err := io.ReadFull(peer, buf); err != nil || string(buf) != message {
			t.Fatalf("transfer %q: received %q, %v", message, buf, err)
		}
	}
	addresses := []underlayAddress{{4, "ethernet", netip.MustParsePrefix("192.168.1.5/24")}}
	servers := []string{"192.168.1.1"}
	var ipv6Routes []defaultRoute
	sig := func(gw string) desktopNetworkSample {
		return observedDesktopSample(t, addresses, append([]defaultRoute{{4, netip.MustParseAddr(gw), 10}}, ipv6Routes...), servers)
	}
	if err := e.syncObservedNetwork(sig("192.168.1.1"), nil); err != nil {
		t.Fatal(err)
	}
	if statistic.UnderlayGeneration() != before || statistic.DefaultManager.Get(old.ID()) != old {
		t.Fatal("initial observation cut live sockets")
	}
	first := e.networkFingerprint()
	addresses = append(addresses, underlayAddress{8, "docker0", netip.MustParsePrefix("172.17.0.1/16")})
	if err := e.syncObservedNetwork(sig("192.168.1.1"), nil); err != nil || e.networkFingerprint() != first {
		t.Fatal("unrelated bridge changed uplink", err)
	}
	// Router advertisements and privacy addresses can arrive after IPv4 has
	// already carried application traffic on this interface.
	addresses = append(addresses, underlayAddress{4, "ethernet", netip.MustParsePrefix("2001:db8::5/64")})
	ipv6Routes = []defaultRoute{{4, netip.MustParseAddr("fe80::1"), 10}}
	if err := e.syncObservedNetwork(sig("192.168.1.1"), nil); err != nil || !e.network.v6 ||
		e.networkFingerprint() == first || statistic.UnderlayGeneration() != before {
		t.Fatal("IPv6 arrival must refresh planning and preserve the IPv4 stream", err)
	}
	transfer("IPv4 download after IPv6 arrived")
	dualStack := e.networkFingerprint()
	addresses = append(addresses, underlayAddress{4, "ethernet", netip.MustParsePrefix("2001:db8::7/64")})
	if err := e.syncObservedNetwork(sig("192.168.1.1"), nil); err != nil ||
		e.networkFingerprint() == dualStack || statistic.UnderlayGeneration() != before {
		t.Fatal("adding a privacy address cut an existing stream", err)
	}
	transfer("download after privacy address arrived")
	beforeDNS := e.networkFingerprint()
	servers = []string{"192.168.1.53"}
	if err := e.syncObservedNetwork(sig("192.168.1.1"), nil); err != nil || e.networkFingerprint() == beforeDNS || statistic.UnderlayGeneration() != before {
		t.Fatal("DNS change must renew routing authority and preserve the stream", err)
	}
	transfer("after bridge and DNS change")
	samplingErr := errors.New("temporary observation failure")
	generation := e.network.generation
	if err := e.syncObservedNetwork(desktopNetworkIdentity(addresses, nil, servers)); err == nil || e.networkFingerprint() != "" {
		t.Fatal("missing default route retained authority")
	}
	for range 2 {
		if err := e.syncObservedNetwork(desktopNetworkSample{}, samplingErr); err != samplingErr || e.networkFingerprint() != "" || e.network.generation != generation+1 {
			t.Fatal("failed sample retained routing authority", err)
		}
	}
	transfer("during sampling failure")
	if statistic.UnderlayGeneration() != before || statistic.DefaultManager.Get(old.ID()) != old {
		t.Fatal("failed observation or bridge closed a live stream")
	}
	if err := e.syncObservedNetwork(sig("192.168.1.1"), nil); err != nil ||
		e.networkFingerprint() == "" || e.network.generation != generation+1 || statistic.UnderlayGeneration() != before {
		t.Fatal("return to same uplink must resume planning and preserve streams", err)
	}
	transfer("same uplink restored")
	_ = e.syncObservedNetwork(desktopNetworkSample{}, samplingErr)
	if err := e.syncObservedNetwork(sig("192.168.1.2"), nil); err != nil {
		t.Fatal(err)
	}
	if e.networkFingerprint() == "" || first == e.networkFingerprint() {
		t.Fatal("network fingerprint did not change")
	}
	fresh, _ := trackedPipe(t)
	peer.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := peer.Read(make([]byte, 1)); err != io.EOF || statistic.DefaultManager.Get(fresh.ID()) != fresh {
		t.Fatal("underlay cutoff crossed generations", err)
	}
}

func TestDesktopLanRequiresCompleteAddressInventory(t *testing.T) {
	const active = net.FlagUp | net.FlagRunning
	physical := net.Interface{Name: "eth0", Index: 2, Flags: active}
	virtual := net.Interface{Name: "docker0", Index: 3, Flags: active}
	_, addr, _ := net.ParseCIDR("192.168.1.42/32")
	addresses := func(i *net.Interface) ([]net.Addr, error) {
		if i.Index == 4 {
			return nil, errors.New("address lookup failed")
		}
		return []net.Addr{addr}, nil
	}
	if got := desktopLanInterfaces([]net.Interface{physical, virtual}, addresses); len(got) != 0 {
		t.Fatal("duplicate IP on a virtual link was offered", got)
	}
	other := net.Interface{Name: "eth1", Index: 4, Flags: net.FlagUp}
	if got := desktopLanInterfaces([]net.Interface{physical, other}, addresses); len(got) != 0 {
		t.Fatal("incomplete inventory was offered", got)
	}
	other.Flags |= net.FlagLoopback
	if got := desktopLanInterfaces([]net.Interface{physical, other}, addresses); len(got) != 1 || got[0].name != physical.Name {
		t.Fatal("loopback prevented physical link discovery", got)
	}
}

func TestDesktopLanConsent(t *testing.T) {
	s := startTest(t, isolated(t))
	control := connect(t, s.Ready(), 'C')
	call := func(q lanRequest) lanStatus { return inspection[lanStatus](t, s, 'L', q) }
	enable := lanRequest{Action: "set", Enabled: proto.Bool(true)}
	optIn := func() lanStatus {
		current := call(lanRequest{Action: "status"})
		return call(lanRequest{Action: "set", Enabled: proto.Bool(true), Consent: &current.Consent})
	}
	if initial := call(lanRequest{Action: "status"}); initial.Enabled || initial.Active || initial.Reason != "off" {
		t.Fatal(initial)
	}
	if stopped := optIn(); stopped.Enabled || stopped.Reason != "vpn_inactive" {
		t.Fatal(stopped)
	}
	id := saveProfile(t, control)
	startProfile(t, control, id)
	h := s.host
	links := detectDesktopLanInterfaces()
	h.mu.Lock()
	h.engine.lanInterfaces = func() []lanInterface { return nil }
	h.mu.Unlock()
	if got := optIn(); got.Reason != "no_lan_interface" || got.Active {
		t.Fatal(got)
	}
	if len(links) == 0 {
		t.Skip("no private LAN interface available for a real listener")
	}
	h.mu.Lock()
	h.engine.lanInterfaces = func() []lanInterface { return links }
	h.mu.Unlock()
	// Whether this test or an existing listener holds 7890, sharing must
	// still bind an ephemeral port on the exact consented private address.
	busy, err := net.Listen("tcp4", net.JoinHostPort(links[0].ip.String(), "7890"))
	if err == nil {
		defer busy.Close()
	}
	active := optIn()
	if !active.Enabled || !active.Active || active.Reason != "active" || active.Interface != links[0].name || active.Address != links[0].ip.String() || active.Port <= 0 || active.Port == 7890 {
		t.Fatal(active)
	}
	addr := net.JoinHostPort(active.Address, fmt.Sprint(active.Port))
	client, err := net.DialTimeout("tcp4", addr, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	h.mu.Lock()
	h.engine.lanInterfaces = func() []lanInterface {
		return []lanInterface{{name: "other-link", ip: links[0].ip, link: links[0].link + 1}}
	}
	err = h.engine.syncObservedNetwork(desktopNetworkSample{signature: "replacement", uplinkFacts: []string{"replacement"}, v4: true}, nil)
	h.mu.Unlock()
	if revoked := call(lanRequest{Action: "status"}); err != nil || native.LanProxyStatus().Active || revoked.Enabled || revoked.Reason != "link_changed" {
		t.Fatal("interface replacement kept consent", err)
	}
	enable.Consent = &active.Consent
	if got := call(enable); got.Active || got.Reason != "link_changed" {
		t.Fatal("stale consent rebound to another interface")
	}
	client.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := client.Read(make([]byte, 1)); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal("network change left accepted socket open", err)
	}
	h.mu.Lock()
	h.engine.lanInterfaces = func() []lanInterface { return links }
	h.mu.Unlock()
	if got := call(lanRequest{Action: "set", Enabled: proto.Bool(false), Consent: &active.Consent}); got.Reason != "off" || call(lanRequest{Action: "status"}).Reason != "off" {
		t.Fatal("explicit disable retained the revocation reason", got)
	}
	if !optIn().Active {
		t.Fatal("fresh opt-in failed")
	}
	snapshot := result(t, control, request(t, 219, &pb.HostSnapshotRequest{})).GetGetHostSnapshot()
	prefs := &pb.ApplyTunnelPreferencesRequest{SmartRouting: proto.Bool(false), ExpectedPreferencesGeneration: snapshot.Durable.Preferences.Generation, ExpectedTunnel: snapshot.Durable.TunnelLifecycle.Session, ExpectedHostStateVersion: snapshot.Durable.HostStateVersion}
	result(t, control, request(t, 205, prefs))
	if call(lanRequest{Action: "status"}).Active || native.LanProxyStatus().Active {
		t.Fatal("reload kept consent")
	}
	if !optIn().Active {
		t.Fatal("fresh opt-in after reload failed")
	}
	status := result(t, control, request(t, 214, &pb.TunnelStatusRequest{})).GetGetTunnelStatus()
	stopProfile(t, control, status)
	if stopped := call(lanRequest{Action: "status"}); native.LanProxySessionID() != 0 || native.LanProxyStatus().Active || stopped.Enabled || stopped.Reason != "off" {
		t.Fatal("stop kept LAN sharing")
	}
}

func TestDesktopLanRejectsMissingOrStaleConsent(t *testing.T) {
	s := startTest(t, isolated(t))
	control := connect(t, s.Ready(), 'C')
	startProfile(t, control, saveProfile(t, control))
	h := s.host
	h.mu.Lock()
	defer h.mu.Unlock()
	e := &h.engine
	e.lanInterfaces = func() []lanInterface {
		return []lanInterface{{"Ethernet", netip.MustParseAddr("192.168.1.23"), 2}}
	}
	current := e.lanSharing(lanRequest{Action: "status"}).Consent
	check := func(consent *lanConsent, reason string) {
		t.Helper()
		got := e.lanSharing(lanRequest{Action: "set", Enabled: proto.Bool(true), Consent: consent})
		if got.Enabled || got.Active || native.LanProxyStatus().Active || got.Reason != reason || got.Consent != current {
			t.Fatalf("invalid consent %+v: %+v", consent, got)
		}
	}
	check(nil, "off")
	check(&lanConsent{}, "link_changed")
	for _, change := range []func(*lanConsent){
		func(c *lanConsent) { c.Owner += "-old" }, func(c *lanConsent) { c.Profile += "-old" },
		func(c *lanConsent) { c.Generation++ }, func(c *lanConsent) { c.Interface += "-old" },
		func(c *lanConsent) { c.Address = "192.168.1.24" },
	} {
		stale := current
		change(&stale)
		check(&stale, "link_changed")
	}
}

func TestDesktopSubscriptionQuotaLifecycle(t *testing.T) {
	opts := isolated(t)
	s := startTest(t, opts)
	control := connect(t, s.Ready(), 'C')
	const url = "https://example.com/profile"
	const header = "UPLOAD=48; Download=52; total=89765432123456; ExPiRe=2134567890"
	var responseHeader atomic.Value
	responseHeader.Store(header)
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Subscription-UserInfo", responseHeader.Load().(string))
		io.WriteString(w, "mode: rule\nrules:\n  - MATCH,DIRECT\n")
	}))
	defer origin.Close()
	transport := origin.Client().Transport.(*http.Transport).Clone()
	transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, network, origin.Listener.Addr().String())
	}
	s.host.mu.Lock()
	s.host.subscriptionClient = func(bool) *http.Client { return &http.Client{Transport: transport} }
	s.host.mu.Unlock()
	fetch := func() *pb.FetchProfileSubscriptionResponse {
		return result(t, control, request(t, 224, &pb.FetchProfileSubscriptionRequest{Url: url, ExpectedUrlSha256: digest([]byte(url))})).GetFetchProfileSubscription()
	}
	f := fetch()
	cmd := &pb.ProfileUpdateCommand{Kind: pb.ProfileUpdateKind_PROFILE_UPDATE_KIND_YAML, SourceName: "subscription", NewSubscriptionUrl: url, SubscriptionUrlSha256: f.SourceUrlSha256, ContentDescriptor: f.Lease.Descriptor_}
	preview := func() {
		q := request(t, 136, &pb.PreviewProfileUpdateRequest{Command: cmd})
		q.ProfileContentLease = f.Lease
		result(t, control, q)
	}
	preview()
	apply := func() string {
		q := request(t, 137, &pb.ApplyProfileUpdateRequest{Command: cmd})
		q.ProfileContentLease = f.Lease
		return result(t, control, q).GetApplyProfileUpdate().ProfileId
	}
	id := apply()
	life := result(t, control, request(t, 134, &pb.GetProfileLifecycleRequest{ProfileId: id})).GetGetProfileLifecycle()
	source := life.Subscription.SourceId
	query := func(action, id, source string) map[string]string {
		return map[string]string{"action": action, "profile_id": id, "source_url_sha256": source}
	}
	read := func(id, source string) *subscriptionQuota {
		return inspection[*subscriptionQuota](t, s, 'U', query("read", id, source))
	}
	check := func() {
		t.Helper()
		for _, key := range []string{source, f.SourceUrlSha256} {
			got := read(id, key)
			if got == nil || got.CapturedMS <= 0 || got.Remaining == nil || *got.Remaining != 89765432123356 || *got.Total != 89765432123456 || *got.Expire != 2134567890 {
				t.Fatalf("quota read: %+v", got)
			}
		}
		if read("other", source) != nil || read(id, digest([]byte("retired source"))) != nil {
			t.Fatal("cross-profile or cross-source quota")
		}
	}
	check()
	if err := filepath.WalkDir(opts.DataDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, marker := range []string{"89765432123456", "2134567890", "capturedMs", "Subscription-Userinfo"} {
			if bytes.Contains(data, []byte(marker)) {
				t.Fatalf("quota persisted in %s", entry.Name())
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	cmd.ProfileId = &id
	cmd.ExpectedConfigurationRevision = life.ConfigurationRevision
	cmd.ExpectedSubscriptionSourceId = source
	cmd.NewSubscriptionUrl = ""
	refresh := func() { f = fetch(); cmd.ContentDescriptor = f.Lease.Descriptor_; preview() }
	responseHeader.Store("upload=10;download=40;total=100;expire=2000000000")
	refresh()
	result(t, control, request(t, 125, &pb.PutProfileContentRequest{Action: &pb.PutProfileContentRequest_Release{
		Release: &pb.ReleasePutProfileContentRequest{Lease: f.Lease},
	}}))
	if got := read(id, source); got == nil || got.Remaining == nil || *got.Remaining != 50 ||
		got.Expire == nil || *got.Expire != 2000000000 {
		t.Fatalf("unchanged subscription lost fresh header on release: %+v", got)
	}
	responseHeader.Store(header)
	refresh()
	responseHeader.Store("upload=1;download=-1;total=100")
	for _, name := range []string{"subscription", "changed"} {
		cmd.SourceName = name
		refresh()
		check()
		result(t, control, request(t, 125, &pb.PutProfileContentRequest{Action: &pb.PutProfileContentRequest_Release{
			Release: &pb.ReleasePutProfileContentRequest{Lease: f.Lease},
		}}))
		check()
	}
	refresh()
	apply()
	if read(id, source) != nil {
		t.Fatal("applied invalid header kept previous quota")
	}
	life = result(t, control, request(t, 134, &pb.GetProfileLifecycleRequest{ProfileId: id})).GetGetProfileLifecycle()
	cmd.ExpectedConfigurationRevision = life.ConfigurationRevision
	responseHeader.Store(header)
	refresh()
	apply()
	check()
	if !inspection[bool](t, s, 'U', query("clear", id, source)) || read(id, source) != nil {
		t.Fatal("quota clear failed")
	}
	life = result(t, control, request(t, 134, &pb.GetProfileLifecycleRequest{ProfileId: id})).GetGetProfileLifecycle()
	cmd.ExpectedConfigurationRevision = life.ConfigurationRevision
	refresh()
	apply()
	check()
	catalog := result(t, control, request(t, 105, &pb.ListProfilesRequest{PageSize: 32})).GetListProfiles()
	result(t, control, request(t, 108, &pb.DeleteProfileRequest{ProfileId: id, Owner: &pb.ProfileCatalogMutationOwner{CatalogStateVersion: catalog.StateVersion, CatalogActiveProfileId: catalog.ActiveProfileId, Summary: catalog.Profiles[0]}}))
	if read(id, source) != nil {
		t.Fatal("deleted profile kept quota")
	}
}

func TestDesktopSubscriptionQuotaBounds(t *testing.T) {
	for _, header := range []string{"", strings.Repeat("a", 4097), "upload=0;download=0;total=9223372036854775808", "expire=8640000000001", "expire=1;EXPIRE=1", "expire=+1", "expire=", "total=7", "upload=-0;expire=3"} {
		if parseSubscriptionQuota(header, 1) != nil {
			t.Fatalf("accepted %q", header)
		}
	}
	q := parseSubscriptionQuota("total=9223372036854775807;upload=9223372036854775807;download=9223372036854775807;expire=8640000000001", 1)
	if q == nil || *q.Remaining != 0 || q.Expire != nil {
		t.Fatal("overflow or invalid expiry", q)
	}
	q = parseSubscriptionQuota("future=x;expire=8640000000000", 1)
	if q == nil || q.Remaining != nil || *q.Expire != 8640000000000 {
		t.Fatal("expiry-only header", q)
	}
	captures := subscriptionQuotas{"committed": {created: 0, quota: q}}
	for i := int64(1); i <= 70; i++ {
		captures.stage(&pb.ProfileContentLease{OpaqueToken: proto.String(fmt.Sprint(i)), CreatedUnixMs: &i, ExpiresUnixMs: proto.Int64(100)}, "hash", q)
	}
	if len(captures) != 64 || captures["committed"] == nil || captures["7"] != nil || captures["8"] == nil || captures["70"] == nil {
		t.Fatal("expected the oldest staged lease to be evicted first")
	}
}
