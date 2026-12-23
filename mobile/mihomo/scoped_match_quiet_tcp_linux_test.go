//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"bytes"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/fakeip"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/dns"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/routing"
)

// Real TCP sockets on the private namespace's loopback. Each application
// connection sends a distinct opaque request exactly once. The original
// path closes without sending any bytes. A control case holds everything
// else constant and also closes the alternative without a reply.
func TestScopedMatchRepeatedQuietTCPUsesNextNaturalConnection(t *testing.T) {
	quietTCPCase{}.run(t)
}

// Some clients abandon an HTTP fetch after about three seconds. The
// first two requests must stay distinct and reach only the original.
// Only the third natural request can try the authorized alternative.
func TestScopedMatchShortHTTPReadWait(t *testing.T) {
	quietTCPCase{fetch: true, refresh: true}.run(t)
}

func TestScopedDirectShortHTTPReadWait(t *testing.T) {
	quietTCPCase{fetch: true, refresh: true, direct: true}.run(t)
}

func TestScopedMatchRepeatedQuietTCPAcrossRefresh(t *testing.T) {
	quietTCPCase{refresh: true}.run(t)
}

func TestScopedMatchRepeatedQuietTCPEmptyComparison(t *testing.T) {
	quietTCPCase{empty: true}.run(t)
}

func TestScopedMatchRepeatedQuietTCPDirectToBackup(t *testing.T) {
	quietTCPCase{direct: true}.run(t)
}

func TestScopedMatchRepeatedQuietTCPDirectToBackupAcrossRefresh(t *testing.T) {
	quietTCPCase{direct: true, refresh: true}.run(t)
}

func TestScopedMatchRepeatedQuietTCPDirectEmptyComparison(t *testing.T) {
	quietTCPCase{direct: true, empty: true}.run(t)
}

func TestScopedMatchRepeatedQuietTCPSplitClient(t *testing.T) {
	quietTCPCase{refresh: true, split: true, caller: true}.run(t)
}

func TestScopedMatchRepeatedQuietTCPSplitPeer(t *testing.T) {
	quietTCPCase{refresh: true, split: true}.run(t)
}

func TestScopedMatchRepeatedQuietTCPPeerFinishHysteria2(t *testing.T) {
	quietTCPCase{refresh: true, split: true, quic: true}.run(t)
}

func TestScopedMatchDelayedHysteria2RefusalUsesOnlyNextNaturalConnection(t *testing.T) {
	quietTCPCase{refresh: true, split: true, quic: true, refuse: true}.run(t)
}

func TestScopedMatchDirectFirstBackupAlsoQuiet(t *testing.T) {
	quietTCPCase{direct: true, refresh: true, sibling: true}.run(t)
}

func TestScopedMatchPreviouslyResponsiveDirectGoesQuiet(t *testing.T) {
	quietTCPCase{direct: true, refresh: true, warm: true}.run(t)
}

func TestScopedDirectQuietThenBackupRefused(t *testing.T) {
	quietTCPCase{direct: true, refresh: true, refuseBackup: true}.run(t)
}

func TestScopedDirectLostAfterRegularComparison(t *testing.T) {
	quietTCPCase{direct: true, refresh: true, compared: true}.run(t)
}

func TestScopedRepeatSilentFetch(t *testing.T) {
	quietTCPCase{fetch: true, repeat: true, hedge: true}.run(t)
}

func TestScopedRepeatSilentFetchAcrossRenewal(t *testing.T) {
	quietTCPCase{fetch: true, repeat: true, hedge: true, refresh: true}.run(t)
}

func TestScopedRepeatSilentFetchReplyAcrossRenewal(t *testing.T) {
	quietTCPCase{fetch: true, repeat: true, hedge: true, renewReply: true}.run(t)
}

func TestScopedRepeatSilentFetchWithoutOverlapPermission(t *testing.T) {
	quietTCPCase{fetch: true, repeat: true}.run(t)
}

func TestScopedRepeatSilentFetchWithoutDirectPermission(t *testing.T) {
	quietTCPCase{fetch: true, repeat: true, hedge: true, groupOnly: true}.run(t)
}

type quietTCPCase struct {
	groupOnly                   bool
	repeat, hedge, renewReply   bool
	fetch                       bool
	compared                    bool
	warm, sibling, refuseBackup bool
	refuse                      bool
	quic                        bool
	direct, refresh, empty      bool
	split, caller               bool
}

// Each case owns a separate test binary and network namespace. Avoid
// synchronizing all race-instrumented children on the same I/O boundaries.
// The real selector and the Core source checks keep production deadlines.
var quietTCPTestSlots = make(chan struct{}, 2)

func (s quietTCPCase) run(t *testing.T) {
	t.Helper()
	t.Parallel()
	quietTCPTestSlots <- struct{}{}
	defer func() { <-quietTCPTestSlots }()
	inScopedDirectNamespace(t, s.check)
}

func (s quietTCPCase) check(t *testing.T) {
	drainScopedTCPQueueForTest()
	const host = "quiet.example"
	ip := netip.MustParseAddr("8.8.8.8")
	origin, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: ip.AsSlice()})
	if err != nil {
		t.Fatal(err)
	}
	defer origin.Close()
	port := uint16(origin.Addr().(*net.TCPAddr).Port)
	hk := shortRequestProxyPort(t, origin.Addr().String(), "HK", "127.0.0.2", 0)

	original, baseline, alternate := "Review", "US", "DIRECT"
	if s.direct {
		original, baseline, alternate = "DIRECT", "DIRECT", "US"
	}
	var f enhancementGrantNativeFixture
	if s.refuseBackup {
		a := newScopedSOCKSFixture(t)
		a.refuseTCP.Store(true)
		a.mu.Lock()
		a.allowedTCP = map[string]bool{origin.Addr().String(): true, net.JoinHostPort(host, strconv.Itoa(int(port))): true}
		a.mu.Unlock()
		f = shortRequestMatchFixture(t, original, hk, a.listener.Addr().(*net.TCPAddr).AddrPort().Port())
	} else if s.quic {
		f = quietQUICFixture(t, origin.Addr().String(), hk, s.refuse)
	} else {
		us := shortRequestProxyPort(t, origin.Addr().String(), "US", "127.0.0.3", 0)
		f = shortRequestMatchFixture(t, original, hk, us)
	}
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	destination := ip
	if s.split {
		// The same lookup path as a TUN request for a synthetic address.
		// Only test-owned loopback sockets are used in this namespace.
		pool, err := fakeip.New(fakeip.Options{IPNet: netip.MustParsePrefix("198.18.0.0/16"), Size: 16})
		if err != nil {
			t.Fatal(err)
		}
		old := resolver.DefaultHostMapper
		resolver.DefaultHostMapper = dns.NewEnhancer(dns.EnhancerConfig{EnhancedMode: C.DNSFakeIP, FakeIPPool: pool})
		t.Cleanup(func() { resolver.DefaultHostMapper = old })
		destination = pool.Lookup(host)
		tunnel.OnRunning()
	}
	originalHosts := resolver.DefaultHosts
	resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
	t.Cleanup(func() { resolver.DefaultHosts = originalHosts })
	if err := resolver.DefaultHosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{ip}}); err != nil {
		t.Fatal(err)
	}
	if s.direct {
		issueShortBackupPermission(t, f, false)
	} else {
		issueProxyRulePermissions(t, f, 0, true, !s.groupOnly, s.hedge)
	}
	collection, learner := scopedMigrationRefresh(t, f, planning, nil)
	assertNoReplay := func() {
		t.Helper()
		if err := origin.SetDeadline(time.Now().Add(100 * time.Millisecond)); err != nil {
			t.Fatal(err)
		}
		if extra, err := origin.AcceptTCP(); !errors.Is(err, os.ErrDeadlineExceeded) {
			if extra != nil {
				extra.Close()
			}
			t.Fatal("unexpected extra connection or listener error", err)
		}
	}
	if s.repeat {
		old := time.UnixMilli(collection.RenewalDeadlineUnixMS())
		switch {
		case s.refresh:
			// The old plan is still current at request #3 but cannot
			// cover its five-second setup. Request #2 has a new ticket.
			time.Sleep(time.Until(old.Add(-11 * time.Second)))
		case s.renewReply:
			// Let #3 complete on the first allocation, then let it
			// expire before deciding #4 on a fresh allocation.
			time.Sleep(time.Until(old.Add(-17 * time.Second)))
		}
		renew := func() {
			t.Helper()
			ref, err := collection.ReadContextForRenewal(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if err = f.service.RefreshRuntimeScopedExecutionMetadata(t.Context(), f.profile.ID, ref.CatalogCaptureID, ref.Publication); err != nil {
				t.Fatal(err)
			}
			collection, learner = scopedMigrationRefresh(t, f, planning, collection)
			if collection.RenewalDeadlineUnixMS() <= old.UnixMilli() {
				t.Fatal("expected a fresh allocation for this grant")
			}
			if s.renewReply {
				time.Sleep(time.Until(old.Add(time.Millisecond)))
			}
		}
		s.repeatFetch(t, origin, host, port, ip, renew, func() {
			scopedTransferIngestLiveOriginalRows(t, learner, DrainScopedEnhancementTCPOutcomes(64))
			assertNoReplay()
		})
		return
	}
	if s.compared {
		measured := make(map[string]bool)
		for n := 0; n < 9; n++ {
			leaf := s.exchange(t, origin, host, port, destination, bytes.Repeat([]byte{byte('M' + n)}, 392), original, "")
			measured[leaf] = true
			scopedTransferIngestLiveOriginalRows(t, learner, DrainScopedEnhancementTCPOutcomes(64))
			assertNoReplay()
		}
		if !measured["US"] && !measured["HK"] {
			t.Fatal("expected an earlier ordinary proxy comparison")
		}
	} else if s.warm {
		// The address and network are unchanged. An older success must not
		// be confused with a response to either of the new requests.
		leaf := s.exchange(t, origin, host, port, destination, bytes.Repeat([]byte{'z'}, 392), original, "")
		if leaf != baseline {
			t.Fatal("missing baseline success")
		}
		scopedTransferIngestLiveOriginalRows(t, learner, DrainScopedEnhancementTCPOutcomes(64))
		// The first silence must begin strictly after the old reply. Tied
		// millisecond clocks are covered separately as inconclusive.
		assertNoReplay()
	}
	// Cross both 16-row histories. Evicting the initial comparison from
	// the diagnostic lists must not forget subsequent authenticated replies.
	visits := 22
	if s.sibling || s.warm || s.refuseBackup || s.compared {
		visits = 6
	} else if s.empty || s.split || s.fetch {
		visits = 4
	}
	explorations := map[string]int{}
	wantComparisons, wantReplies := observedRoutes.quietComparisons.Load(), observedRoutes.quietReplies.Load()
	var review = make(map[string]int64)
	tunnel.AppendSelectionReviewCounts(review)
	initialRefusals := review["closeProxyRefusal"]
	for visit := range visits {
		wanted := alternate
		if visit < 2 || s.empty && visit > 2 {
			wanted = baseline
		}
		if (s.sibling && visit >= 3) || (s.refuseBackup && visit >= 2) {
			wanted = "HK"
		}
		if s.refresh && visit != 0 {
			// Renew the native read between visits, keeping the same grant,
			// rule, DNS and underlay. No synthetic timestamps or restored facts.
			old := collection.private.core.Binding()
			if _, err := BeginRouteNativeInspectionReadJSON(old.CatalogCaptureID); err != nil {
				t.Fatal(err)
			}
			collection, learner = scopedMigrationRefresh(t, f, planning, collection)
			current := collection.private.core.Binding()
			if current.CaptureID == old.CaptureID || current.Publication != old.Publication ||
				current.CollectionRevision != old.CollectionRevision {
				t.Fatal("expected a fresh read under the unchanged publication and grant")
			}
		}
		request := bytes.Repeat([]byte{byte('a' + visit)}, 392)
		if s.fetch {
			request = []byte("GET /segment/" + strconv.Itoa(visit) + " HTTP/1.1\r\nHost: " + host + "\r\nConnection: close\r\n\r\n")
		}
		leaf := s.exchange(t, origin, host, port, destination, request, original, baseline)
		// The fourth visit proves reuse of the answered comparison.
		// Later visits may sample the other explicitly granted member.
		backupGroup := s.direct && !s.empty && visit >= 4
		if (backupGroup || s.compared && visit >= 2) && leaf == "HK" {
			wanted = leaf
		}
		rows := DrainScopedEnhancementTCPOutcomes(64)
		var terminal *ScopedEnhancementTCPOutcome
		lane := "rank_selected"
		if s.refuseBackup && visit == 2 {
			lane = "ordered_prebusiness_fallback"
		}
		refused := 0
		for _, row := range rows {
			facts := row.Facts()
			if facts.Kind == "adapter_error" && facts.ErrorKind == "proxy_connect_rejected" {
				refused++
			}
			if facts.Kind != "transport_closed" {
				continue
			}
			if terminal != nil || len(facts.AdapterChain) == 0 || facts.AdapterChain[0] != leaf ||
				facts.Query.Target.Identity.Value != host || facts.Query.Target.Identity.Port != port ||
				row.Lease() != collection.private.set.sessions[0].lease || facts.CloseFailed != (s.quic && leaf == baseline) ||
				facts.NativeChain == nil || facts.Flow == nil || facts.Selection == nil ||
				facts.Selection.ActualAttemptLane != lane || facts.UploadBytes != uint64(len(request)) {
				t.Fatalf("unexpected terminal for visit %d: leaf=%s chain=%v close_failed=%v selection=%+v upload=%d download=%d", visit+1, leaf, facts.AdapterChain, facts.CloseFailed, facts.Selection, facts.UploadBytes, facts.DownloadBytes)
			}
			terminal = row.(*ScopedEnhancementTCPOutcome)
			if _, ok := terminal.TargetTCPResponseTimeout(); ok {
				t.Fatal("peer EOF classified as a kernel timeout")
			}
			wait, quiet := terminal.TargetTCPQuietWait()
			if facts.CloseFailed {
				if quiet || facts.ClosedBulkProgress || facts.ClosedDownloadActivity {
					t.Fatal("peer stop cleared the failed close or granted throughput evidence")
				}
				wait, quiet = terminal.TargetTCPPeerQuietWait()
			}
			explored := facts.Selection.RankBasis == string(routing.RoutePlanReasonShortExploration)
			t.Logf("visit=%d leaf=%s basis=%s quietWait=%v", visit+1, leaf, facts.Selection.RankBasis, wait)
			if explored {
				explorations[leaf]++
			}
			waiting := leaf == baseline || s.sibling && leaf == "US"
			minimum := 6 * time.Second
			if s.fetch {
				minimum = 2 * time.Second
			}
			if !backupGroup && explored != (visit == 2 || s.sibling && visit == 3) || explorations[leaf] > 3 ||
				waiting && (!quiet || wait < minimum || facts.DownloadBytes != 0) ||
				!waiting && (quiet && wait >= minimum || (facts.DownloadBytes == 0) != s.empty) {
				t.Fatal("wrong wait, response, or exploration receipt")
			}
		}
		if s.refuseBackup && ((refused == 1) != (visit == 2) || refused > 1) {
			t.Fatal("unexpected backup refusal count", visit+1, refused)
		}
		if terminal == nil || leaf != wanted || f.outer.Now() != "US" {
			t.Fatalf("visit %d: terminal=%t path=%s want=%s group=%s", visit+1, terminal != nil, leaf, wanted, f.outer.Now())
		}
		scopedTransferIngestLiveOriginalRows(t, learner, rows)
		if !terminal.Facts().Flow.TerminalSettled() {
			t.Fatal("missing durable terminal receipt")
		}
		// Repeat the controller ACK to prove only the settled quiet
		// comparison counts, including when the other member is sampled.
		terminal.AcknowledgeSettledTargetOutcome()
		terminal.AcknowledgeSettledTargetOutcome()
		if visit == 2 || s.sibling && visit == 3 {
			wantComparisons++
			if !s.empty && (!s.sibling || visit == 3) {
				wantReplies++
			}
		}
		if attempts, answered := observedRoutes.quietComparisons.Load(), observedRoutes.quietReplies.Load(); attempts != wantComparisons || answered != wantReplies {
			t.Fatalf("visit %d: comparison/reply counters %d/%d, want %d/%d", visit+1, attempts, answered, wantComparisons, wantReplies)
		}
		if s.quic {
			tunnel.AppendSelectionReviewCounts(review)
			want := int64(0)
			if s.refuse {
				want = int64(min(visit+1, 2))
			}
			if got := review["closeProxyRefusal"] - initialRefusals; got != want {
				t.Fatalf("bound proxy refusals %d, want %d", got, want)
			}
		}
		// Check both the gap before each visit and after the last one.
		assertNoReplay()
	}
}

func (s quietTCPCase) exchange(t *testing.T, origin *net.TCPListener, host string, port uint16, ip netip.Addr, request []byte, original, baseline string) string {
	t.Helper()
	diagnostic := make(chan tunnel.RouteSelectionDiagnosticResult, 1)
	defer tunnel.SetRouteSelectionDiagnosticObserver(func(row tunnel.RouteSelectionDiagnosticResult) {
		if row.EventKind == "selection_return" {
			select {
			case diagnostic <- row:
			default:
			}
		}
	})()
	m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: host, DstIP: ip, DstPort: port, SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: 32101}
	var client, ingress net.Conn
	size := len(request)
	if s.split {
		m.Type, m.DNSMode, m.Host = C.TUN, C.DNSNormal, ""
		client, ingress = quietLoopbackPair(t)
		size = 36
	} else {
		client, ingress = net.Pipe()
	}
	defer client.Close()
	defer ingress.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		tunnel.Tunnel.HandleTCPConn(ingress, m)
	}()
	if err := client.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := origin.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Write(request[:size]); err != nil {
		t.Fatal(err)
	}
	conn, err := origin.AcceptTCP()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(request))
	if _, err = io.ReadFull(conn, got[:size]); err != nil {
		t.Fatal(err)
	}
	if s.split {
		// The origin has already received the prefix. TCP cannot coalesce
		// both writes into a single adapter write in this case.
		if _, err := client.Write(request[size:]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = io.ReadFull(conn, got[size:]); err != nil || !bytes.Equal(got, request) {
		t.Fatal("origin did not receive the current request", err)
	}
	var leaf string
	var reply []byte
	switch peer := conn.RemoteAddr().(*net.TCPAddr).AddrPort().Addr(); peer {
	case netip.MustParseAddr("127.0.0.3"):
		leaf = "US"
	case netip.MustParseAddr("127.0.0.2"):
		leaf = "HK"
	case origin.Addr().(*net.TCPAddr).AddrPort().Addr():
		leaf = "DIRECT"
	default:
		t.Fatal("unexpected source", peer)
	}
	if leaf == baseline || s.sibling && leaf == "US" {
		limit := 6250 * time.Millisecond
		if s.fetch {
			limit = 2650 * time.Millisecond
		}
		if err := conn.SetReadDeadline(time.Now().Add(limit)); err != nil {
			t.Fatal(err)
		}
		if n, err := conn.Read(got); n != 0 || !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatal("unexpected replay or early close", n, err)
		}
		if s.caller {
			_ = client.Close()
		}
	} else if !s.empty {
		if s.compared && baseline == "" {
			if leaf == "DIRECT" {
				time.Sleep(140 * time.Millisecond)
			} else {
				time.Sleep(650 * time.Millisecond)
			}
		}
		reply = []byte("received")
		if _, err = conn.Write(reply); err != nil {
			t.Fatal(err)
		}
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(client)
	_ = client.Close()
	if (err != nil && (!s.caller || leaf != baseline || !errors.Is(err, net.ErrClosed))) || !bytes.Equal(body, reply) {
		t.Fatal("unexpected downstream", err, len(body))
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("TCP did not close")
	}
	if m.RouteScopedExecution == nil || m.RouteOriginalAdapter != original || m.RoutePlanHedged || s.split && !m.RouteTargetDestinationIsFakeIP {
		select {
		case d := <-diagnostic:
			t.Fatalf("unscoped or unexpected MATCH path %s: reason=%s plan=%s stage=%s apply=%s elapsed=%s", leaf,
				d.Reason, d.PlanReason, d.PlanStage, d.ApplyStage, time.Duration(d.FinishedUnixNS-d.StartedUnixNS))
		default:
			t.Fatal("not a serial scoped MATCH transfer, missing selection return")
		}
	}
	return leaf
}

func quietLoopbackPair(t *testing.T) (net.Conn, net.Conn) {
	t.Helper()
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	client, err := net.DialTCP("tcp4", nil, listener.Addr().(*net.TCPAddr))
	if err != nil {
		t.Fatal(err)
	}
	ingress, err := listener.AcceptTCP()
	if err != nil {
		client.Close()
		t.Fatal(err)
	}
	return client, ingress
}

// A confirmed unanswered fetch precedes a second, still blocked fetch.
// Cache publication between the two must neither renew the old plan nor
// keep its closed socket in place of the live one.
func (s quietTCPCase) repeatFetch(t *testing.T, origin *net.TCPListener, host string, port uint16, addr netip.Addr, renew, ingest func()) {
	t.Helper()
	request := func(n int) []byte {
		return []byte("HEAD /" + strconv.Itoa(n) + " HTTP/1.1\r\nHost: " + host + "\r\nConnection: close\r\n\r\n")
	}
	if got := s.exchange(t, origin, host, port, addr, request(1), "Review", "US"); got != "US" {
		t.Fatal("first connection moved without evidence", got)
	}
	ingest()
	if s.refresh {
		renew()
	}
	// A new opening, beyond the ordinary three-second batch.
	time.Sleep(3100 * time.Millisecond)
	caller, in := net.Pipe()
	defer caller.Close()
	defer in.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		tunnel.Tunnel.HandleTCPConn(in, &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping,
			Host: host, DstIP: addr, DstPort: port, SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: 32102})
	}()
	if err := caller.SetDeadline(time.Now().Add(8 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := caller.Write(request(2)); err != nil {
		t.Fatal(err)
	}
	if err := origin.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	conn, err := origin.AcceptTCP()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if conn.RemoteAddr().(*net.TCPAddr).AddrPort().Addr() != netip.MustParseAddr("127.0.0.3") {
		t.Fatal("one silent request moved the second")
	}
	if err := conn.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, len(request(2)))
	if _, err := io.ReadFull(conn, b); err != nil || !bytes.Equal(b, request(2)) {
		t.Fatal("wrong business request", err)
	}
	time.Sleep(2250 * time.Millisecond)
	ingest()
	want := "US"
	if s.hedge && !s.groupOnly {
		want = "DIRECT"
	}
	if got := s.exchange(t, origin, host, port, addr, request(3), "Review", ""); got != want {
		t.Fatalf("while second request waits: got %s, want %s", got, want)
	}
	ingest()
	// Finishing the previous silent stream must not erase the reply to #3.
	conn.Close()
	if data, err := io.ReadAll(caller); err != nil || len(data) != 0 {
		t.Fatal("the waiting request was retried or answered", err)
	}
	caller.Close()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("relay did not close")
	}
	ingest()
	if s.renewReply {
		renew()
	}
	// Without overlap permission the third request stayed on the
	// original. Once it has replied, ordinary serial comparison is
	// permitted on #4. Group-only permission never permits DIRECT.
	got := s.exchange(t, origin, host, port, addr, request(4), "Review", "")
	if (got == "DIRECT") == s.groupOnly {
		t.Fatal("unexpected next route after the waiting socket closed", got)
	}
	ingest()
}
