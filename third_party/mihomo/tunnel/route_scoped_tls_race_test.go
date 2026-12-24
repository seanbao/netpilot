package tunnel_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	G "github.com/metacubex/mihomo/adapter/outboundgroup"
	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	. "github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/mihomo/tunnel/statistic"
	vlesswire "github.com/metacubex/sing-vmess/vless"
	"golang.org/x/crypto/hkdf"
)

// Only the Core issuer is substituted in the nested module. Matching,
// inspection, HTTP CONNECT, socket cleanup, flow promotion and relay all use
// the production handler. Core grant/Rank/StrongL1 are tested in appservice.
type helloTestTicket struct {
	live    atomic.Bool
	claimed atomic.Bool
	nonTLS  atomic.Int32
}

func (p *helloTestTicket) Current() bool      { return p.live.Load() }
func (p *helloTestTicket) NoteNonTLSOpening() { p.nonTLS.Add(1) }

type helloTestPermit struct {
	scopedTestPermit
	delay         time.Duration
	warm          bool
	ticket        *helloTestTicket
	receipts      chan *RouteScopedTLSHelloReceipt
	outcome       atomic.Pointer[RouteScopedTCPOutcome]
	flows         chan *RouteScopedTCPFlow
	ids           []string
	wrap          func(context.Context, C.Conn) C.Conn
	wrapCandidate func(C.Conn) C.Conn
}

func (p *helloTestPermit) ClaimRouteScopedTLSHelloRace(ctx context.Context, t RouteScopedTCPSelectionTicket, candidates []RouteScopedTLSHelloCandidate) (time.Duration, func(context.Context) bool, string) {
	if p.warm || t != p.ticket || !p.ticket.Current() || len(candidates) < 2 || len(candidates) > len(p.ids) {
		return 0, nil, ""
	}
	for i, c := range candidates {
		if c.Identity != p.ids[i] || c.Custody == nil || slices.ContainsFunc(candidates[:i], func(other RouteScopedTLSHelloCandidate) bool { return other.Custody == c.Custody }) {
			return 0, nil, ""
		}
	}
	if !p.ticket.claimed.CompareAndSwap(false, true) {
		return 0, nil, ""
	}
	return p.delay, func(ctx context.Context) bool { return ctx.Err() == nil && p.ticket.Current() }, ""
}
func (p *helloTestPermit) ObserveRouteScopedTLSHello(r *RouteScopedTLSHelloReceipt) { p.receipts <- r }
func (p *helloTestPermit) RetainRouteScopedTCPPrebusinessOutcomes() bool            { return false }
func (p *helloTestPermit) AdmitRouteScopedTCPFlow(f *RouteScopedTCPFlow) bool {
	p.flows <- f
	return true
}
func (p *helloTestPermit) ObserveRouteScopedTCPFlowOutcome(o *RouteScopedTCPOutcome) {
	p.outcome.Store(o)
}

type helloTestProxy struct {
	port     int
	protocol string
	tfo      bool
	accepts  atomic.Int32
}
type helloProxyHandler func(net.Conn, *bufio.Reader)

func testHelloProxy(t *testing.T, serve helloProxyHandler) *helloTestProxy {
	t.Helper()
	return testHelloProxyProtocol(t, "http", serve)
}

func testHelloProxyProtocol(t *testing.T, protocol string, serve helloProxyHandler) *helloTestProxy {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &helloTestProxy{port: ln.Addr().(*net.TCPAddr).Port, protocol: protocol}
	var workers sync.WaitGroup
	workers.Add(1)
	go func() {
		defer workers.Done()
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			p.accepts.Add(1)
			workers.Add(1)
			go func() {
				defer workers.Done()
				defer c.Close()
				c.SetDeadline(time.Now().Add(6 * time.Second))
				b := bufio.NewReader(c)
				if protocol == "vless" {
					req, err := vlesswire.ReadRequest(b)
					if err == nil && req.Command == 1 && req.UUID == [16]byte{15: 1} {
						if _, err = c.Write([]byte{0, 0}); err == nil {
							serve(c, b)
						}
					}
					return
				}
				req, err := http.ReadRequest(b)
				if err != nil || req.Method != "CONNECT" {
					return
				}
				if _, err = io.WriteString(c, "HTTP/1.1 200 Connection established\r\n\r\n"); err == nil {
					serve(c, b)
				}
			}()
		}
	}()
	t.Cleanup(func() { ln.Close(); workers.Wait() })
	return p
}

func installHelloPair(t *testing.T, peers []*helloTestProxy, hedge, automatic bool) *helloTestPermit {
	t.Helper()
	scopedTestConfig(t)
	oldStatus := Status()
	OnInnerLoading()
	t.Cleanup(func() {
		switch oldStatus {
		case Running:
			OnRunning()
		case Inner:
			OnInnerLoading()
		default:
			OnSuspend()
		}
	})
	p := &helloTestPermit{ticket: new(helloTestTicket), delay: 60 * time.Millisecond, receipts: make(chan *RouteScopedTLSHelloReceipt, 2), flows: make(chan *RouteScopedTCPFlow, 4)}
	p.live.Store(true)
	p.ticket.live.Store(true)
	direct := adapter.NewProxy(outbound.NewDirect())
	proxies := map[string]C.Proxy{"DIRECT": direct}
	var members []C.Proxy
	for i, peer := range peers {
		name := fmt.Sprintf("path-%d", i)
		options := map[string]any{"type": peer.protocol, "name": name, "server": "127.0.0.1", "port": peer.port, "tfo": peer.tfo}
		if peer.protocol == "vless" {
			options["uuid"] = "00000000-0000-0000-0000-000000000001"
		}
		leaf, err := adapter.ParseProxy(options)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { leaf.Close() })
		members = append(members, leaf)
		proxies[name] = leaf
	}
	if automatic {
		proxies["root"], _ = nativeBindingGroup(t, G.GroupCommonOption{Name: "root"}, direct, members, true)
	} else {
		_, proxies["root"] = nativeInspectionSelector(t, "root", "path-0", direct, members)
	}
	UpdateProxies(proxies, nil)
	UpdateRules([]C.Rule{RC.NewMatch("root")}, nil, nil)
	if _, err := CaptureRouteAuthorityCatalog(); err != nil {
		t.Fatal(err)
	}
	capture, rows := nativeBindingCapture(t)
	root := nativeInspectionNamed(t, rows, "root")
	p.facts = scopedTestFacts(capture, root)
	p.facts.Hedge = hedge
	var candidates []*RouteScopedExecution
	for _, member := range members {
		object := nativeInspectionNamed(t, rows, member.Name())
		e, err := PrepareRouteScopedExecution(context.Background(), p, capture, RouteScopedExecutionRequest{RootObjectID: root.ObjectID, RootMemberObjectID: object.ObjectID, Network: C.TCP, AddressFamily: "any"})
		if err != nil {
			t.Fatal(err)
		}
		candidates = append(candidates, e)
	}
	SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
		ctx := context.Background()
		var selections []*RouteScopedSelection
		p.ids = make([]string, len(candidates))
		for i, e := range candidates {
			s := e.Select(r)
			if s == nil || !s.BindObservationCustody(s.NativeChain()) {
				return RouteResolutionSelection{}
			}
			selections = append(selections, s)
			p.ids[i] = s.CandidateIdentity()
			if p.wrapCandidate != nil {
				ScopedTLSRaceTestWrapLeaf(s, func(_ context.Context, c C.Conn) C.Conn { return p.wrapCandidate(c) })
			}
		}
		first := PrepareRouteScopedTCPSequence(ctx, selections)
		if !BindRouteScopedCandidateSet(ctx, selections) || !BindRouteScopedTCPSelectionFacts(ctx, first, RouteScopedTCPSelectionFacts{RankBasis: "original_rule_preferred", RankSelectedCandidateIdentity: p.ids[0]}) ||
			!BindRouteScopedTCPSelectionTicket(ctx, first, p.ticket) {
			return RouteResolutionSelection{}
		}
		if p.wrap != nil {
			ScopedTLSRaceTestWrapLeaf(first, p.wrap)
		}
		return RouteResolutionSelection{ScopedExecution: first}
	})
	return p
}

type helloClientPublication struct {
	net.Conn
	upload, download atomic.Int64
	once             sync.Once
	first            time.Time
	onFirst          func()
}

func (c *helloClientPublication) Read(data []byte) (int, error) {
	n, err := c.Conn.Read(data)
	c.upload.Add(int64(n))
	return n, err
}

func (c *helloClientPublication) Write(data []byte) (int, error) {
	c.once.Do(func() {
		c.first = time.Now()
		if c.onFirst != nil {
			c.onFirst()
		}
	})
	n, err := c.Conn.Write(data)
	c.download.Add(int64(n))
	return n, err
}

type helloTestIngress struct {
	client   net.Conn
	inbound  *helloClientPublication
	metadata *C.Metadata
	done     chan struct{}
	cancel   context.CancelFunc
}

func openHelloIngress(t *testing.T, onFirst func()) *helloTestIngress {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	client, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	in, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	f := &helloTestIngress{client: client, inbound: &helloClientPublication{Conn: in, onFirst: onFirst}, metadata: scopedTestMetadata(C.TCP), done: make(chan struct{}), cancel: cancel}
	f.metadata.Host = "example.com"
	f.metadata.SrcPort = uint16(client.LocalAddr().(*net.TCPAddr).Port)
	client.SetDeadline(time.Now().Add(6 * time.Second))
	go func() { defer close(f.done); Tunnel.HandleTCPConnContext(ctx, f.inbound, f.metadata) }()
	t.Cleanup(func() { cancel(); client.Close(); awaitHelloTest(t, f.done) })
	return f
}
func awaitHelloTest[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for socket lifecycle")
	}
	var zero T
	return zero
}
func readHelloTestRecord(r io.Reader) ([]byte, error) {
	b := make([]byte, 5)
	if _, err := io.ReadFull(r, b); err != nil {
		return nil, err
	}
	b = append(b, make([]byte, binary.BigEndian.Uint16(b[3:]))...)
	_, err := io.ReadFull(r, b[5:])
	return b, err
}

type helloCountingClose struct {
	C.Conn
	closed *atomic.Int32
	fail   bool
}

type helloRefusedWrite struct{ C.Conn }

func (helloRefusedWrite) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func (c *helloCountingClose) Close() error {
	err := c.Conn.Close()
	c.closed.Add(1)
	if c.fail {
		return errors.New("local close acknowledgement failed")
	}
	return err
}

func TestScopedTLSHelloRaceVerifiedDownload(t *testing.T) {
	for _, v := range []struct {
		name                             string
		version                          uint16
		fastPrimary, hrr, fragment, late bool
	}{
		{"TLS12", tls.VersionTLS12, false, false, false, false},
		{"slow_backup_hello", tls.VersionTLS13, false, false, false, false},
		{"TLS12_SCT", tls.VersionTLS12, false, false, false, false},
		{"TLS13", tls.VersionTLS13, false, false, false, false},
		{"lazy_VLESS_primary_times_out", tls.VersionTLS13, false, false, false, false},
		{"automatic_group", tls.VersionTLS13, false, false, false, false},
		{"primary_before_stagger", tls.VersionTLS13, true, false, false, false},
		{"primary_write_failure", tls.VersionTLS13, false, false, false, false},
		{"fragmented_coalesced", tls.VersionTLS12, false, false, true, false},
		{"hello_retry_request", tls.VersionTLS13, false, true, false, false},
		{"late_dial_completion", tls.VersionTLS13, false, false, false, true},
	} {
		t.Run(v.name, func(t *testing.T) {
			writeFailure := v.name == "primary_write_failure"
			lazyTimeout := v.name == "lazy_VLESS_primary_times_out"
			primaryFailed := make(chan struct{})
			file := bytes.Repeat([]byte("authorized download\n"), 8192)
			var requests atomic.Int32
			origin := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.Write(file) }))
			origin.TLS = &tls.Config{MinVersion: v.version, MaxVersion: v.version}
			scts := [][]byte{[]byte("first opaque SCT"), []byte("second opaque SCT")}
			if v.name == "TLS12_SCT" {
				origin.TLS.GetCertificate = func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
					cert := origin.TLS.Certificates[0]
					cert.SignedCertificateTimestamps = scts
					return &cert, nil
				}
			}
			if v.hrr {
				origin.TLS.CurvePreferences = []tls.CurveID{tls.CurveP256}
			}
			origin.StartTLS()
			t.Cleanup(origin.Close)
			blockedEOF := make(chan error, 1)
			var fragmented atomic.Bool
			forward := func(blackhole bool) helloProxyHandler {
				return func(c net.Conn, br *bufio.Reader) {
					up, err := net.Dial("tcp", origin.Listener.Addr().String())
					if err != nil {
						return
					}
					defer up.Close()
					up.SetDeadline(time.Now().Add(5 * time.Second))
					if blackhole {
						// Forward every client byte to the real origin but withhold its flight.
						if !v.late && !writeFailure {
							var initial []byte
							initial, err = readHelloTestRecord(br)
							if err == nil && initial[0] == 22 && initial[5] == 1 {
								_, err = up.Write(initial)
							} else if err == nil {
								err = errors.New("loser received a non-ClientHello record")
							}
						}
						if err == nil {
							var n int64
							n, err = io.Copy(up, br)
							if n != 0 {
								err = fmt.Errorf("loser received %d extra bytes", n)
							}
						}
						blockedEOF <- err
						return
					}
					sent := make(chan struct{})
					go func() { defer close(sent); io.Copy(up, br); up.(*net.TCPConn).CloseWrite() }()
					if lazyTimeout {
						select {
						case <-primaryFailed:
						case <-time.After(RouteScopedTCPOverallBudget):
							return
						}
					}
					if v.name == "slow_backup_hello" {
						time.Sleep(RouteScopedTCPAttemptBudget + 300*time.Millisecond)
					}
					if v.fragment {
						first, err := readHelloTestRecord(up)
						second, nextErr := readHelloTestRecord(up)
						if err == nil && nextErr == nil && first[0] == 22 && second[0] == 22 {
							cut := 2 // even the handshake length spans records
							parts := [][]byte{first[5 : 5+cut], append(first[5+cut:], second[5:]...)}
							for _, part := range parts {
								h := []byte{22, 3, 3, byte(len(part) >> 8), byte(len(part))}
								c.Write(append(h, part...))
							}
							fragmented.Store(true)
						}
					}
					io.Copy(c, up)
					c.Close()
					<-sent
				}
			}
			protocol := "http"
			if lazyTimeout {
				protocol = "vless"
			}
			first := testHelloProxyProtocol(t, protocol, forward(!v.fastPrimary))
			second := testHelloProxy(t, forward(false))
			peers := []*helloTestProxy{first, second}
			if v.name == "TLS13" || v.fastPrimary {
				peers = append(peers, testHelloProxy(t, func(net.Conn, *bufio.Reader) {}))
			}
			p := installHelloPair(t, peers, true, v.name == "automatic_group")
			failures := make(chan RouteScopedTCPOutcomeFacts, 2)
			p.observer = func(o *RouteScopedTCPOutcome) {
				if facts := o.Facts(); facts.Kind == "adapter_error" {
					failures <- facts
					if lazyTimeout && facts.CandidateIdentity == p.ids[0] {
						close(primaryFailed)
					}
				}
			}
			if v.fastPrimary || writeFailure || lazyTimeout {
				p.delay = 700 * time.Millisecond
			}
			var localClose atomic.Int32
			p.wrap = func(ctx context.Context, c C.Conn) C.Conn {
				if writeFailure {
					c = helloRefusedWrite{c}
				}
				if v.late {
					<-ctx.Done()
				}
				return &helloCountingClose{Conn: c, closed: &localClose}
			}
			var premature atomic.Bool
			ingress := openHelloIngress(t, func() {
				if !v.fastPrimary && localClose.Load() != 1 {
					premature.Store(true)
				}
			})
			roots := x509.NewCertPool()
			roots.AddCert(origin.Certificate())
			config := &tls.Config{RootCAs: roots, ServerName: "example.com", MinVersion: v.version, MaxVersion: v.version}
			if v.hrr {
				config.CurvePreferences = []tls.CurveID{tls.X25519, tls.CurveP256}
			}
			client := tls.Client(ingress.client, config)
			handshakeContext := t.Context()
			if v.hrr {
				// The healthy origin needs a second ClientHello before it can
				// answer. The browser's timeout is shorter than the silent
				// peer's four-second attempt budget.
				var cancel context.CancelFunc
				handshakeContext, cancel = context.WithTimeout(handshakeContext, 2*time.Second)
				defer cancel()
			}
			if err := client.HandshakeContext(handshakeContext); err != nil {
				t.Fatal(err)
			}
			if state := client.ConnectionState(); len(state.VerifiedChains) == 0 || state.Version != v.version {
				t.Fatal("client did not verify origin TLS")
			}
			if v.name == "TLS12_SCT" && !slices.EqualFunc(client.ConnectionState().SignedCertificateTimestamps, scts, bytes.Equal) {
				t.Fatal("TLS 1.2 client did not receive the complete SCT list")
			}
			if _, err := io.WriteString(client, "GET /file HTTP/1.1\r\nHost: example.com\r\nConnection: close\r\n\r\n"); err != nil {
				t.Fatal(err)
			}
			response, err := http.ReadResponse(bufio.NewReader(client), nil)
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(response.Body)
			response.Body.Close()
			ingress.client.Close()
			awaitHelloTest(t, ingress.done)
			if got := ingress.metadata.RouteTLSRaceSkip; (got == "primary_ready") != v.fastPrimary || ingress.metadata.RoutePlanHedged && got != "" {
				t.Fatalf("premature or missing skip reason %q, basis %q", got, ingress.metadata.RouteSelectionBasis)
			}
			if err != nil || response.StatusCode != 200 || len(data) != len(file) || sha256.Sum256(data) != sha256.Sum256(file) || requests.Load() != 1 {
				t.Fatal("download integrity/request count", err, len(data), requests.Load())
			}
			var records int
			for _, tracker := range statistic.DefaultManager.SnapshotWithRecentlyClosed(time.Minute).Connections {
				if tracker.Metadata == nil || tracker.Metadata.SrcPort != ingress.metadata.SrcPort || tracker.Start.Before(ingress.inbound.first) {
					continue
				}
				records++
				if tracker.UploadTotal.Load() != ingress.inbound.upload.Load() || tracker.DownloadTotal.Load() != ingress.inbound.download.Load() {
					t.Fatal("wire/relay byte counts", tracker.UploadTotal.Load(), ingress.inbound.upload.Load(), tracker.DownloadTotal.Load(), ingress.inbound.download.Load())
				}
			}
			if records != 1 {
				t.Fatal("expected exactly one tracked socket", records)
			}
			r := awaitHelloTest(t, p.receipts)
			index := 1
			if v.fastPrimary {
				index = 0
			}
			if r.WinnerIdentity() != p.ids[index] || r.CandidateIdentities() != [2]string{p.ids[0], p.ids[1]} || r.DialDuration() <= 0 || r.AttemptID() == "" ||
				r.Hedged() != (!v.fastPrimary && !writeFailure) || ingress.metadata.RoutePlanHedged != r.Hedged() || ingress.metadata.RoutePlanWinnerAdapter != fmt.Sprintf("path-%d", index) {
				t.Fatal("incorrect private winner or hedge attribution", r)
			}
			if (v.hrr || v.fastPrimary || writeFailure) && r.UnansweredLead() != 0 {
				t.Fatal("retry, early failure or serial winner retired a latency", r.UnansweredLead())
			}
			if v.name == "TLS13" && r.UnansweredLead() <= 0 {
				t.Fatal("actual head start missing for a silent peer")
			}
			wait, normal := r.TLSHelloWait()
			if normal == v.hrr || normal && wait <= 0 || !normal && wait != 0 {
				t.Fatal("incorrect ServerHello/HRR timing", wait, normal)
			}
			if (v.hrr || v.fastPrimary || writeFailure || lazyTimeout) && r.PeerWaitLowerBound() != 0 {
				t.Fatal("serial, failed or retry participant created a peer wait")
			}
			if v.name == "TLS13" && r.PeerWaitLowerBound() < r.UnansweredLead()+r.DialDuration()+wait {
				t.Fatal("censored wait did not include original dial, stagger and completed ServerHello")
			}
			if premature.Load() || r.CleanupAcknowledgedAt().After(ingress.inbound.first) || first.accepts.Load() != 1 || int(second.accepts.Load()) != index {
				t.Fatal("cleanup/publication order or accepts", premature.Load(), first.accepts.Load(), second.accepts.Load())
			}
			if len(peers) == 3 && peers[2].accepts.Load() != 0 {
				t.Fatal("third candidate dialed without a transport failure")
			}
			if !v.fastPrimary {
				if err := awaitHelloTest(t, blockedEOF); err != nil {
					t.Fatal("losing peer did not receive EOF", err)
				}
			}
			if v.fragment && !fragmented.Load() {
				t.Fatal("origin handshake was not fragmented/coalesced")
			}
			if len(p.flows) != 1 {
				t.Fatal("expected one promoted flow", len(p.flows))
			}
			if lazyTimeout || writeFailure {
				failure := awaitHelloTest(t, failures)
				want := "hello_transport_error"
				if lazyTimeout {
					want = "dial_timeout"
				}
				if failure.ErrorKind != want || failure.CandidateIdentity != p.ids[0] || failure.AttemptID == r.AttemptID() ||
					failure.DownloadBytes != 0 || failure.UploadBytes != 0 {
					t.Fatal("pre-business failure attribution", failure)
				}
			}
			if len(failures) != 0 {
				t.Fatal("speculative cancellation created an extra failure")
			}
			flow := <-p.flows
			f := flow.Facts()
			participants := p.outcome.Load().TLSHelloParticipation()
			if (participants != nil) != r.Hedged() || participants != nil && participants != r {
				t.Fatal("wrong participating sockets", participants)
			}
			if v.hrr {
				if _, timed := participants.TLSHelloWait(); timed {
					t.Fatal("retry produced a timing")
				}
			}
			report := p.outcome.Load().TLSHelloReceipt()
			if (report != nil) != (!v.fastPrimary && !writeFailure && !v.hrr) || report != nil && report != r {
				t.Fatal("unexpected reportable TLS race", report)
			}
			lane := "rank_selected"
			if r.Hedged() {
				lane = "tls_hello_race"
			} else if r.WinnerIdentity() != p.ids[0] {
				lane = "ordered_prebusiness_fallback"
			}
			if f.CandidateIdentity != r.WinnerIdentity() || f.AttemptID != r.AttemptID() || f.Selection.ActualAttemptLane != lane ||
				f.Selection.SelectedCandidateIdentity != r.WinnerIdentity() || f.Selection.RankSelectedCandidateIdentity != p.ids[0] ||
				f.Selection.TrialIdentitySHA256 != "" || f.Selection.ComparisonIdentitySHA256 != "" {
				t.Fatal("promoted stream lost its actual lane or inherited another path's evidence", f)
			}
			if _, err := json.Marshal(r); err == nil {
				t.Fatal("private receipt serialized")
			}
		})
	}
}

func TestScopedTLSHelloFallbackCompletesHTTPS(t *testing.T) {
	for _, tc := range []struct {
		name                        string
		serialTail, dropAfterUpload bool
	}{
		{name: "fatal_alert_before_hedge"},
		{name: "unavailable_proxies_then_serial_TFO", serialTail: true},
		{name: "winner_closes_after_POST_with_serial_backup", dropAfterUpload: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				requests.Add(1)
				if tc.dropAfterUpload {
					body, err := io.ReadAll(req.Body)
					if err != nil || req.Method != "POST" || string(body) != "ONCE" {
						t.Error("origin did not receive the original upload", string(body), err)
					}
					conn, _, err := w.(http.Hijacker).Hijack()
					if err != nil {
						t.Error(err)
						return
					}
					conn.Close()
					return
				}
				io.WriteString(w, "healthy backup")
			}))
			t.Cleanup(origin.Close)
			healthy := testHelloProxy(t, func(c net.Conn, b *bufio.Reader) {
				up, err := net.Dial("tcp", origin.Listener.Addr().String())
				if err != nil {
					t.Error(err)
					return
				}
				defer up.Close()
				done := make(chan struct{})
				go func() { defer close(done); io.Copy(up, b) }()
				io.Copy(c, up)
				c.Close()
				<-done
			})
			var peers []*helloTestProxy
			if tc.serialTail {
				// These listeners receive actual CONNECT requests and refuse
				// them before either path can carry a ClientHello.
				for i := 0; i < 2; i++ {
					peer := &helloTestProxy{protocol: "http"}
					reject := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						if r.Method != http.MethodConnect {
							t.Error("unexpected proxy request", r.Method)
						}
						peer.accepts.Add(1)
						w.WriteHeader(http.StatusBadGateway)
					}))
					t.Cleanup(reject.Close)
					peer.port = reject.Listener.Addr().(*net.TCPAddr).Port
					peers = append(peers, peer)
				}
				healthy.tfo = true
			} else {
				peers = append(peers, testHelloProxy(t, func(c net.Conn, b *bufio.Reader) {
					record, err := readHelloTestRecord(b)
					if err != nil || record[0] != 22 || record[5] != 1 {
						t.Error("expected ClientHello", err)
						return
					}
					c.Write([]byte{21, 3, 3, 0, 2, 2, 40}) // fatal handshake_failure
				}))
			}
			peers = append(peers, healthy)
			winner := len(peers) - 1
			if tc.dropAfterUpload {
				tail := testHelloProxy(t, func(net.Conn, *bufio.Reader) { t.Error("established stream retried on a third path") })
				tail.tfo = true
				peers = append(peers, tail)
			}
			p := installHelloPair(t, peers, true, false)
			p.delay = time.Second
			f := openHelloIngress(t, nil)
			roots := x509.NewCertPool()
			roots.AddCert(origin.Certificate())
			client := tls.Client(f.client, &tls.Config{RootCAs: roots, ServerName: "example.com", MinVersion: tls.VersionTLS13})
			if err := client.Handshake(); err != nil {
				t.Fatal(err)
			}
			request := "GET / HTTP/1.1\r\nHost: example.com\r\nConnection: close\r\n\r\n"
			if tc.dropAfterUpload {
				request = "POST / HTTP/1.1\r\nHost: example.com\r\nContent-Length: 4\r\n\r\nONCE"
			}
			if _, err := io.WriteString(client, request); err != nil {
				t.Fatal(err)
			}
			resp, err := http.ReadResponse(bufio.NewReader(client), nil)
			if tc.dropAfterUpload {
				if !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
					t.Fatal("expected an interrupted response after POST", err)
				}
			} else if err != nil {
				t.Fatal(err)
			} else {
				body, err := io.ReadAll(resp.Body)
				resp.Body.Close()
				if err != nil || resp.StatusCode != http.StatusOK || string(body) != "healthy backup" {
					t.Fatal("incomplete TLS response", resp.StatusCode, string(body), err)
				}
			}
			f.client.Close()
			awaitHelloTest(t, f.done)
			if requests.Load() != 1 || !p.ticket.claimed.Load() {
				t.Fatal("TLS fallback failed to deliver one request", requests.Load())
			}
			for i, peer := range peers {
				want := int32(1)
				if i > winner {
					want = 0
				}
				if peer.accepts.Load() != want {
					t.Fatalf("path %d received %d connections", i, peer.accepts.Load())
				}
			}
			flow := awaitHelloTest(t, p.flows).Facts()
			if flow.CandidateIdentity != p.ids[winner] {
				t.Fatal("wrong winner", flow.CandidateIdentity)
			}
			if tc.serialTail {
				if flow.Selection.ActualAttemptLane != "ordered_prebusiness_fallback" || len(p.receipts) != 0 {
					t.Fatal("serial tail was attributed to the TLS race", flow.Selection)
				}
			} else if receipt := awaitHelloTest(t, p.receipts); receipt.Hedged() || receipt.WinnerIdentity() != flow.CandidateIdentity {
				t.Fatal("early alert led to unexpected race attribution", receipt)
			}
		})
	}
}

func TestScopedTLSHelloMixedFallbackSharesOriginalDeadline(t *testing.T) {
	waitForClose := func(_ net.Conn, b *bufio.Reader) {
		_, _ = io.Copy(io.Discard, b)
	}
	first, second := testHelloProxy(t, waitForClose), testHelloProxy(t, waitForClose)
	tail := &helloTestProxy{protocol: "http", tfo: true}
	serialStarted := make(chan time.Time, 1)
	finish := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tail.accepts.Add(1)
		serialStarted <- time.Now()
		select {
		case <-r.Context().Done():
		case <-finish:
		}
	}))
	t.Cleanup(func() { close(finish); server.Close() })
	tail.port = server.Listener.Addr().(*net.TCPAddr).Port
	p := installHelloPair(t, []*helloTestProxy{first, second, tail}, true, false)
	// The second peer consumes its four-second hello budget after the hedge
	// delay. The original ingress timeout is tighter than the scoped budget
	// and leaves roughly half a second for the last serial CONNECT.
	p.delay = 500 * time.Millisecond
	f := openHelloIngress(t, nil)
	f.client.SetDeadline(time.Now().Add(9 * time.Second))
	if _, err := f.client.Write(helloClientRecord(t)); err != nil {
		t.Fatal(err)
	}
	var buf [1]byte
	if n, err := f.client.Read(buf[:]); n != 0 || err == nil {
		t.Fatal("unexpected publication after three failed paths", n, err)
	}
	awaitHelloTest(t, f.done)
	tailElapsed := time.Since(awaitHelloTest(t, serialStarted))
	if tailElapsed >= 1500*time.Millisecond || first.accepts.Load() != 1 || second.accepts.Load() != 1 ||
		tail.accepts.Load() != 1 || len(p.flows) != 0 || len(p.receipts) != 0 {
		t.Fatal("serial tail renewed the shared budget or published a failed connection", tailElapsed)
	}
}

type helloSlotConn struct {
	C.Conn
	live *atomic.Int32
	once sync.Once
}

func (c *helloSlotConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(func() { c.live.Add(-1) })
	return err
}

func TestScopedTLSHelloThirdReplacesOnlyClosedTransport(t *testing.T) {
	for _, tc := range []struct {
		name          string
		failed        int
		beforeStagger bool
	}{
		{"primary_refused_before_stagger", 0, true},
		{"primary_failed_while_secondary_pending", 0, false},
		{"secondary_failed_while_primary_pending", 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var live, peak, requests atomic.Int32
			origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				requests.Add(1)
				w.WriteHeader(http.StatusNoContent)
			}))
			t.Cleanup(origin.Close)
			held := make(chan struct{})
			loserEOF := make(chan error, 1)
			var peers []*helloTestProxy
			for i := 0; i < 2; i++ {
				refuse := i == tc.failed
				peers = append(peers, testHelloProxy(t, func(_ net.Conn, b *bufio.Reader) {
					record, err := readHelloTestRecord(b)
					if err != nil || record[0] != 22 || record[5] != 1 {
						t.Errorf("expected a sealed ClientHello, got %x, %v", record, err)
						return
					}
					if refuse {
						if !tc.beforeStagger {
							select {
							case <-held:
							case <-time.After(RouteScopedTCPOverallBudget):
								t.Error("other peer did not start")
							}
						}
						return // A confirmed transport EOF.
					}
					close(held)
					n, err := io.Copy(io.Discard, b)
					if n != 0 {
						err = fmt.Errorf("loser received %d bytes after ClientHello", n)
					}
					loserEOF <- err
				}))
			}
			peers = append(peers, testHelloProxy(t, func(c net.Conn, b *bufio.Reader) {
				if tc.beforeStagger {
					select {
					case <-held:
					case <-time.After(RouteScopedTCPOverallBudget):
						t.Error("secondary never received a ClientHello")
						return
					}
				}
				up, err := net.DialTimeout("tcp", origin.Listener.Addr().String(), time.Second)
				if err != nil {
					t.Error(err)
					return
				}
				defer up.Close()
				sent := make(chan struct{})
				go func() { defer close(sent); io.Copy(up, b); up.(*net.TCPConn).CloseWrite() }()
				io.Copy(c, up)
				c.Close()
				<-sent
			}))
			p := installHelloPair(t, peers, true, false)
			requestBudget := RouteScopedTCPOverallBudget
			if tc.beforeStagger {
				p.delay = 2 * time.Second
				requestBudget = 1500 * time.Millisecond // The third must start before the stagger fires.
			}
			p.wrapCandidate = func(c C.Conn) C.Conn {
				n := live.Add(1)
				for old := peak.Load(); n > old && !peak.CompareAndSwap(old, n); old = peak.Load() {
				}
				return &helloSlotConn{Conn: c, live: &live}
			}
			failures := make(chan RouteScopedTCPOutcomeFacts, 3)
			p.observer = func(o *RouteScopedTCPOutcome) {
				if f := o.Facts(); f.Kind == "adapter_error" {
					failures <- f
				}
			}
			f := openHelloIngress(t, func() {
				if live.Load() != 1 {
					t.Errorf("published ServerHello with %d local sockets", live.Load())
				}
			})
			tr := origin.Client().Transport.(*http.Transport).Clone()
			tr.DisableKeepAlives = true
			tr.DialContext = func(context.Context, string, string) (net.Conn, error) { return f.client, nil }
			defer tr.CloseIdleConnections()
			resp, err := (&http.Client{Transport: tr, Timeout: requestBudget}).Get("https://example.com/")
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			awaitHelloTest(t, f.done)
			r := awaitHelloTest(t, p.receipts)
			if r.UnansweredLead() != 0 || r.PeerWaitLowerBound() != 0 {
				t.Fatal("replacement was treated as a delayed normal pair")
			}
			if resp.StatusCode != http.StatusNoContent || len(resp.TLS.VerifiedChains) == 0 || requests.Load() != 1 ||
				peak.Load() != 2 || live.Load() != 0 || len(p.flows) != 1 || !r.Hedged() || r.WinnerIdentity() != p.ids[2] ||
				r.CandidateIdentities() != [2]string{p.ids[1-tc.failed], p.ids[2]} || f.metadata.RoutePlanWinnerAdapter != "path-2" {
				t.Fatalf("HTTP %d, requests %d, peak/live %d/%d, winner %q, pair %v", resp.StatusCode, requests.Load(), peak.Load(), live.Load(), r.WinnerIdentity(), r.CandidateIdentities())
			}
			failure := awaitHelloTest(t, failures)
			if failure.CandidateIdentity != p.ids[tc.failed] || failure.ErrorKind != "hello_transport_error" || len(failures) != 0 ||
				failure.AttemptID == r.AttemptID() || failure.UploadBytes != 0 || failure.DownloadBytes != 0 {
				t.Fatalf("incorrect pre-business transport failure: %+v", failure)
			}
			if err := awaitHelloTest(t, loserEOF); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func helloClientRecord(t *testing.T) []byte {
	t.Helper()
	client, peer := net.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer client.Close()
		tls.Client(client, &tls.Config{ServerName: "example.com", MinVersion: tls.VersionTLS12, ClientSessionCache: tls.NewLRUClientSessionCache(1)}).Handshake()
	}()
	record, err := readHelloTestRecord(peer)
	peer.Close()
	awaitHelloTest(t, done)
	if err != nil {
		t.Fatal(err)
	}
	return record
}
func withHelloExtension(record []byte, typ uint16, data []byte) []byte {
	b := bytes.Clone(record)
	i := 43 + int(b[43]) + 1 // session id
	i += 2 + int(binary.BigEndian.Uint16(b[i:]))
	i += 1 + int(b[i])
	b = append(b, byte(typ>>8), byte(typ), byte(len(data)>>8), byte(len(data)))
	b = append(b, data...)
	binary.BigEndian.PutUint16(b[i:], uint16(len(b)-i-2))
	n := len(b) - 9
	b[6], b[7], b[8] = byte(n>>16), byte(n>>8), byte(n)
	binary.BigEndian.PutUint16(b[3:], uint16(len(b)-5))
	return b
}

// An RFC 8446 external PSK offer with early_data after SNI. The PSK
// extension must be last and its binder covers the truncated ClientHello.
func helloWithEarlyData(t *testing.T, record []byte) []byte {
	t.Helper()
	wire := withHelloExtension(record, 42, nil)
	identity := []byte{0, 7, 0, 1, 1, 0, 0, 0, 0}
	binders := append([]byte{0, 33, 32}, make([]byte, sha256.Size)...)
	wire = withHelloExtension(wire, 41, append(identity, binders...))
	expand := func(secret []byte, label string, context []byte) []byte {
		label = "tls13 " + label
		info := append([]byte{0, sha256.Size, byte(len(label))}, label...)
		info = append(info, byte(len(context)))
		info = append(info, context...)
		key := make([]byte, sha256.Size)
		if _, err := io.ReadFull(hkdf.Expand(sha256.New, secret, info), key); err != nil {
			t.Fatal(err)
		}
		return key
	}
	psk := bytes.Repeat([]byte{0xa1}, sha256.Size)
	emptyHash := sha256.Sum256(nil)
	binderKey := expand(hkdf.Extract(sha256.New, psk, nil), "ext binder", emptyHash[:])
	binder := hmac.New(sha256.New, expand(binderKey, "finished", nil))
	transcript := sha256.Sum256(wire[5 : len(wire)-len(binders)])
	binder.Write(transcript[:])
	copy(wire[len(wire)-sha256.Size:], binder.Sum(nil))
	return wire
}

func TestScopedTLSHelloRaceSerialWire(t *testing.T) {
	record := helloClientRecord(t)
	early := helloWithEarlyData(t, record)
	oversized := withHelloExtension(record, 21, make([]byte, 4097-len(record)-4))
	fullReader := withHelloExtension(record, 21, make([]byte, 4096-len(record)-4))
	for _, v := range []struct {
		name          string
		data          []byte
		noHedge, warm bool
	}{
		{"early_data_after_sni", early, false, false},
		{"encrypted_client_hello", withHelloExtension(record, 0xfe0d, append([]byte{0, 0, 1, 0, 1, 1, 0, 0, 0, 16}, make([]byte, 16)...)), false, false},
		{"plaintext_post", []byte("POST / HTTP/1.1\r\nHost: example.com\r\nContent-Length: 4\r\n\r\nbody"), false, false},
		{"hedge_false", record, true, false},
		{"trailing_byte", append(bytes.Clone(record), 22), false, false},
		{"full_reader", fullReader, false, false},
		{"trailing_ccs", append(bytes.Clone(record), 20, 3, 3, 0, 1, 1), false, false},
		{"incomplete", record[:len(record)-3], false, false},
		{"oversized", oversized, false, false},
		{"duplicate_sni", withHelloExtension(record, 0, []byte{0, 4, 0, 0, 1, 'x'}), false, false},
		{"malformed_alpn", withHelloExtension(record, 16, []byte{0, 4, 5, 'a'}), false, false},
		{"strong_L1", record, false, true},
	} {
		t.Run(v.name, func(t *testing.T) {
			delivered := make(chan []byte, 1)
			first := testHelloProxy(t, func(c net.Conn, r *bufio.Reader) {
				buf := make([]byte, len(v.data))
				n, _ := io.ReadFull(r, buf)
				c.Write([]byte("OK"))
				tail, _ := io.ReadAll(r)
				delivered <- append(buf[:n], tail...)
			})
			second := testHelloProxy(t, func(net.Conn, *bufio.Reader) {})
			p := installHelloPair(t, []*helloTestProxy{first, second}, !v.noHedge, false)
			p.warm = v.warm
			f := openHelloIngress(t, nil)
			if _, err := f.client.Write(v.data); err != nil {
				t.Fatal(err)
			}
			var ack [2]byte
			_, err := io.ReadFull(f.client, ack[:])
			f.client.Close()
			awaitHelloTest(t, f.done)
			if err != nil || string(ack[:]) != "OK" || !bytes.Equal(awaitHelloTest(t, delivered), v.data) || first.accepts.Load() != 1 ||
				second.accepts.Load() != 0 || len(p.receipts) != 0 || f.metadata.RoutePlanHedged || f.metadata.RouteScopedExecution == nil {
				t.Fatal("serial bytes or admission", err, first.accepts.Load(), second.accepts.Load())
			}
			if p.ticket.claimed.Load() == (v.noHedge || v.warm) {
				t.Fatal("fixture did not exercise intended wire/authority gate")
			}
			want := map[string]string{
				"plaintext_post": "non_tls", "hedge_false": "disabled",
				"trailing_byte": "trailing_data", "trailing_ccs": "trailing_data",
				"incomplete": "incomplete", "strong_L1": "",
			}
			why, ok := want[v.name]
			if !ok {
				why = "unsupported_hello"
			}
			if f.metadata.RouteTLSRaceSkip != why || p.ticket.nonTLS.Load() > 1 || (p.ticket.nonTLS.Load() == 1) != (why == "non_tls") {
				t.Fatalf("TCP selection evidence skip=%q want=%q opening=%d basis=%q", f.metadata.RouteTLSRaceSkip, why, p.ticket.nonTLS.Load(), f.metadata.RouteSelectionBasis)
			}
		})
	}
}

func TestScopedTLSHelloRaceTerminalFailures(t *testing.T) {
	for _, mode := range []string{"both_fail", "both_eof", "both_timeout", "malformed_SCT", "ticket_revoked", "cancel", "close_error"} {
		t.Run(mode, func(t *testing.T) {
			started := make(chan struct{}, 2)
			release := make(chan struct{})
			var once sync.Once
			finish := func() { once.Do(func() { close(release) }) }
			defer finish()
			hold := func(c net.Conn, b *bufio.Reader) {
				hello, err := readHelloTestRecord(b)
				if err != nil {
					return
				}
				started <- struct{}{}
				<-release
				if mode == "both_eof" {
					return
				}
				if mode == "both_timeout" {
					io.Copy(io.Discard, b)
					return
				}
				if mode == "close_error" || mode == "ticket_revoked" || mode == "malformed_SCT" {
					body := append([]byte{3, 3}, make([]byte, 32)...)
					body = append(body, 0, 0xc0, 0x2f, 0)
					if mode == "malformed_SCT" {
						// The outer vector fits, but its only SCT is truncated.
						body = append(body, 0, 9, 0, 18, 0, 5, 0, 3, 0, 2, 1)
					}
					msg := append([]byte{2, 0, 0, byte(len(body))}, body...)
					c.Write(append([]byte{22, 3, 3, 0, byte(len(msg))}, msg...))
					if mode == "close_error" {
						io.Copy(io.Discard, b)
					} // both peers remain open until local cleanup
				} else {
					c.Write(hello)
				} // type 01 cannot be a server winner
			}
			first := testHelloProxy(t, hold)
			second := testHelloProxy(t, hold)
			third := testHelloProxy(t, func(net.Conn, *bufio.Reader) {})
			p := installHelloPair(t, []*helloTestProxy{first, second, third}, true, false)
			var live atomic.Int32
			p.wrapCandidate = func(c C.Conn) C.Conn {
				if n := live.Add(1); n > 2 {
					t.Errorf("%d pre-business sockets open", n)
				}
				return &helloSlotConn{Conn: c, live: &live}
			}
			failures := make(chan RouteScopedTCPOutcomeFacts, 3)
			p.observer = func(o *RouteScopedTCPOutcome) {
				if f := o.Facts(); f.Kind == "adapter_error" {
					failures <- f
				}
			}
			var closed atomic.Int32
			p.wrap = func(ctx context.Context, c C.Conn) C.Conn {
				return &helloCountingClose{Conn: c, closed: &closed, fail: mode == "close_error"}
			}
			if mode == "close_error" {
				// Let only the secondary answer; the first close must fail locally.
				// The primary never produces a usable response.
				p.wrap = func(ctx context.Context, c C.Conn) C.Conn {
					return &helloNoReplyConn{helloCountingClose: &helloCountingClose{Conn: c, closed: &closed, fail: true}}
				}
			}
			f := openHelloIngress(t, nil)
			f.client.Write(helloClientRecord(t))
			awaitHelloTest(t, started)
			awaitHelloTest(t, started)
			switch mode {
			case "ticket_revoked":
				p.ticket.live.Store(false)
			case "cancel":
				for i := 0; i < 4; i++ {
					f.cancel()
				}
			}
			finish()
			var one [1]byte
			n, err := f.client.Read(one[:])
			awaitHelloTest(t, f.done)
			wantThird := int32(0)
			if mode == "both_eof" || mode == "both_timeout" {
				wantThird = 1
			}
			if n != 0 || err == nil || len(p.receipts) != 0 || len(p.flows) != 0 || live.Load() != 0 || closed.Load() != 1 || third.accepts.Load() != wantThird {
				t.Fatal("terminal failure leaked bytes, sockets or evidence", n, err, len(p.flows), closed.Load(), third.accepts.Load())
			}
			if mode == "both_eof" || mode == "both_timeout" {
				want := "hello_transport_error"
				if mode == "both_timeout" {
					want = "dial_timeout"
				}
				seen := map[string]bool{}
				for i := 0; i < 3; i++ {
					f := awaitHelloTest(t, failures)
					expected := want
					if f.CandidateIdentity == p.ids[2] {
						expected = "hello_transport_error"
					}
					if f.ErrorKind != expected || f.DownloadBytes != 0 || f.UploadBytes != 0 {
						t.Fatal(f)
					}
					seen[f.CandidateIdentity] = true
				}
				if !seen[p.ids[0]] || !seen[p.ids[1]] || !seen[p.ids[2]] {
					t.Fatal("missing exact candidate", seen)
				}
			} else if len(failures) != 0 {
				t.Fatal("cancelled, revoked or malformed hello became a path failure", <-failures)
			}
		})
	}
}

type helloNoReplyConn struct{ *helloCountingClose }

func (c *helloNoReplyConn) Read(b []byte) (int, error) {
	_, err := io.Copy(io.Discard, c.Conn)
	if err == nil {
		err = io.EOF
	}
	return 0, err
}
