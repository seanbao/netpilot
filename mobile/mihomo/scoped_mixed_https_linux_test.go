//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
)

// One origin, two very different demands. The only variable is which leg
// has extra delay. No names, country codes or synthetic scores enter Rank.
func TestScopedMixedHTTPS(t *testing.T) {
	for _, original := range []string{"proxy-1", "DIRECT"} {
		for _, workload := range []string{"held", "after-download"} {
			t.Run(original+"/"+workload, func(t *testing.T) {
				inScopedDirectNamespaceFor(t, 90*time.Second, func(t *testing.T) {
					mixedHTTPS(t, original, workload)
				})
			})
		}
	}
}

// When two equally fast standbys are authorized the first two in-flight
// connections must cover both, without sending any extra HTTP request.
func TestScopedConcurrentBackupCoverage(t *testing.T) {
	inScopedDirectNamespace(t, func(t *testing.T) { mixedHTTPS(t, "DIRECT", "parallel-members") })
}

// The faster handshake is deliberately on the slower downstream path.
// Each side must be able to earn the original back, even when that path
// has never carried application data after losing the cold TLS race.
func TestScopedPayloadHTTPS(t *testing.T) {
	for _, original := range []string{"proxy-1", "DIRECT"} {
		for _, workload := range []string{"payload", "first-block"} {
			t.Run(original+"/"+workload, func(t *testing.T) {
				inScopedDirectNamespaceFor(t, 90*time.Second, func(t *testing.T) { mixedHTTPS(t, original, workload) })
			})
		}
	}
}

// A one-MiB range can complete promptly even if the first data block
// arrives after the small-response threshold. No full request should be
// spent on unmeasured members just because the body is larger.
func TestScopedPromptRangesKeepWinningExit(t *testing.T) {
	for _, original := range []string{"proxy-1", "DIRECT"} {
		t.Run(original, func(t *testing.T) {
			inScopedDirectNamespaceFor(t, 50*time.Second, func(t *testing.T) { mixedHTTPS(t, original, "ranges") })
		})
	}
}

// A request can spend most of its time waiting for the first block on
// every path. Test the same 1 MiB workload in both directions. Unlike
// TestScopedPayloadHTTPS, delivery is prompt once the response starts.
func TestScopedSetupDominatedRanges(t *testing.T) {
	for _, original := range []string{"proxy-1", "DIRECT"} {
		t.Run(original, func(t *testing.T) {
			inScopedDirectNamespaceFor(t, 55*time.Second, func(t *testing.T) { mixedHTTPS(t, original, "startup-ranges") })
		})
	}
}

// An independent TLS winner delivers 3 x 1 MiB, then a larger 8 MiB
// response. The fixed wait before the first block and a steady payload
// interval are each moderate but their sum exceeds two seconds. The
// encrypted next request does not disclose its size before selection.
func TestScopedProgressingRanges(t *testing.T) {
	for _, original := range []string{"proxy-1", "DIRECT"} {
		t.Run(original, func(t *testing.T) {
			inScopedDirectNamespaceFor(t, 65*time.Second, func(t *testing.T) { mixedHTTPS(t, original, "progressing") })
		})
	}
}

// Small player requests can straddle the 512 KiB boundary. Their first
// blocks cannot license a speculative handoff of the following whole stream.
func TestScopedPlayerRangeTransitions(t *testing.T) {
	for _, original := range []string{"proxy-1", "DIRECT"} {
		t.Run(original, func(t *testing.T) {
			inScopedDirectNamespaceFor(t, 65*time.Second, func(t *testing.T) { mixedHTTPS(t, original, "player") })
		})
	}
}

// The faster TLS endpoint receives exactly one HTTP request but remains
// silent until the client gives up. Compare both directions, and require
// a single intermittent wait to leave normal selection unchanged.
func TestScopedPostHelloWaitUsesOnlyNewConnections(t *testing.T) {
	for _, original := range []string{"proxy-1", "DIRECT"} {
		for _, mode := range []string{"post-hello", "once", "held-post-hello", "held-notify", "held-late", "held-late-after-comparison"} {
			t.Run(original+"/"+mode, func(t *testing.T) {
				t.Parallel()
				inScopedDirectNamespaceFor(t, 80*time.Second, func(t *testing.T) { mixedHTTPS(t, original, mode) })
			})
		}
	}
}

// A long, still open wait does not prove a failure. Only a fresh,
// independently issued request may try the other actual race participant.
// A late reply before that request has an immediate veto.
func TestScopedPostHelloIndependentRetry(t *testing.T) {
	for _, original := range []string{"proxy-1", "DIRECT"} {
		for _, mode := range []string{"held-retry", "held-retry-late", "held-retry-silent"} {
			t.Run(original+"/"+mode, func(t *testing.T) {
				t.Parallel()
				inScopedDirectNamespaceFor(t, 40*time.Second, func(t *testing.T) { mixedHTTPS(t, original, mode) })
			})
		}
	}
}

// Two separate, closely spaced short waits can justify one fresh
// application request. A late byte from either source vetoes it.
func TestScopedPostHelloShortPair(t *testing.T) {
	for _, original := range []string{"proxy-1", "DIRECT"} {
		for _, mode := range []string{"held-short", "held-short-late"} {
			t.Run(original+"/"+mode, func(t *testing.T) {
				t.Parallel()
				inScopedDirectNamespaceFor(t, 30*time.Second, func(t *testing.T) { mixedHTTPS(t, original, mode) })
			})
		}
	}
}

// These pages have equally fast handshakes and equal idle time after
// reading the complete document. Only the delayed body merits a trial.
func TestScopedHTTPSIdleAfterBody(t *testing.T) {
	for _, kind := range []string{"prompt-idle", "delayed-idle", "tiny-prompt-idle", "tiny-delayed-idle"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			inScopedDirectNamespaceFor(t, 40*time.Second, func(t *testing.T) { mixedHTTPS(t, "DIRECT", kind) })
		})
	}
}

func mixedHTTPS(t *testing.T, original string, workload string) {
	idle := strings.HasSuffix(workload, "-idle")
	delayedIdle := strings.HasSuffix(workload, "delayed-idle")
	held, block := workload == "held", workload == "first-block"
	parallel := workload == "parallel-members"
	arrived, release := make(chan struct{}), make(chan struct{})
	var challenges atomic.Int32
	startup := workload == "startup-ranges"
	player := workload == "player"
	progressing := workload == "progressing" || player
	ranges := startup || progressing || workload == "ranges"
	payload := ranges || block || workload == "payload"
	drainScopedTCPQueueForTest()
	const host = "example.com" // httptest certificate
	const lag = 260 * time.Millisecond
	ip := netip.MustParseAddr("8.8.8.8") // assigned to this isolated loopback
	peers := map[netip.Addr]string{ip: "DIRECT"}
	large := bytes.Repeat([]byte{42}, 768<<10)
	if ranges {
		large = bytes.Repeat([]byte{42}, 1<<20)
	}
	bulkBody := large
	if progressing {
		bulkBody = bytes.Repeat([]byte{37}, 8<<20)
	}
	small := large[:6<<10]
	if strings.HasPrefix(workload, "tiny-") {
		small = large[:1536] // Two-way traffic, including TLS, stays well below 8 KiB.
	} else if idle {
		small = large[:48<<10]
	}
	if block {
		large = large[:128<<10]
	}
	rangeBody := func(i int) []byte {
		if !player {
			return large
		}
		kib := [3]int{416, 688, 656}
		return large[:kib[i]*1024]
	}
	var served atomic.Int32
	heldReply := strings.HasPrefix(workload, "held-")
	singleRetry := strings.HasPrefix(workload, "held-retry")
	shortRetry := strings.HasPrefix(workload, "held-short")
	lateAt := 0
	switch workload {
	case "held-retry-late":
		lateAt = 1
	case "held-late", "held-short-late":
		lateAt = 2
	case "held-late-after-comparison":
		lateAt = 3
	}
	lateResponse := make(chan struct{})
	repeatedWait := workload == "post-hello" || heldReply && !singleRetry
	waiting := repeatedWait || workload == "once" || singleRetry
	// A relay forwards FIN on the upload direction. A peer can keep its
	// own direction open for much longer than the application's read timeout.
	uploadEnded, closePeer := make(chan struct{}, 4), make(chan struct{})
	want, members := "DIRECT", 5
	if original == "DIRECT" {
		want, members = "US", 2
	}
	requests := make(chan string, 10)
	site := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		src, err := netip.ParseAddrPort(r.RemoteAddr)
		leaf := peers[src.Addr()]
		if err != nil || leaf == "" || r.Host != host || r.Method != "GET" || r.URL.Path != "/fixture" {
			http.Error(w, "unexpected origin", http.StatusBadRequest)
			return
		}
		visit := served.Add(1)
		if waiting {
			requests <- leaf
			if leaf == want && (repeatedWait && (lateAt == 0 || visit <= 2) || visit == 1 || workload == "held-retry-silent") {
				conn, rw, hijackErr := w.(http.Hijacker).Hijack()
				if hijackErr != nil {
					return
				}
				// Bypass net/http's implicit status and response on return.
				_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
				_, _ = io.Copy(io.Discard, rw)
				if heldReply {
					uploadEnded <- struct{}{}
					if visit == 1 && lateAt != 0 {
						select {
						case <-lateResponse:
							if _, err := io.WriteString(conn, "HTTP/1.1 204 No Content\r\n\r\n"); err != nil {
								t.Errorf("late reply: %v", err)
							}
						case <-closePeer:
						}
						_ = conn.(*tls.Conn).NetConn().Close()
						return
					}
					select {
					case <-closePeer:
					case <-time.After(30 * time.Second):
					}
				}
				_ = conn.(*tls.Conn).NetConn().Close()
				return
			}
			w.Header().Set("Connection", "close")
		}
		body, blocks := small, 1
		if delayedIdle && leaf == "DIRECT" {
			time.Sleep(425 * time.Millisecond)
		}
		gap := 230 * time.Millisecond
		if r.URL.RawQuery == "bulk" {
			body, blocks = bulkBody, 17
		} else if payload {
			body, blocks = large, 12
			// With 128 KiB the first equal-sized block takes about
			// 285 vs 560 ms. That lead is meaningful but below 2x.
			// Rotating all five members before a second measurement
			// leaves no eligible competitor after eighteen visits.
			slow := 126 * time.Millisecond
			if block {
				blocks, slow = 4, 280*time.Millisecond
			}
			gap = 12 * time.Millisecond
			if (leaf == "DIRECT") != (original == "DIRECT") {
				gap = slow
			}
			if player {
				body = rangeBody(int(visit) - 1)
				time.Sleep(650 * time.Millisecond)
				blocks, gap = 12, 35*time.Millisecond
			} else if progressing {
				time.Sleep(1160 * time.Millisecond)
				blocks, gap = 16, 130*time.Millisecond
			} else if startup {
				time.Sleep(480 * time.Millisecond)
				blocks, gap = 16, 43*time.Millisecond
				if leaf != want {
					gap = 110 * time.Millisecond
				}
			} else if ranges {
				time.Sleep(111 * time.Millisecond)
				blocks, gap = 16, 7*time.Millisecond
			}
			w.Header().Set("Connection", "close")
		}
		w.Header().Set("X-Leaf", leaf)
		w.Header().Set("Content-Length", fmt.Sprint(len(body)))
		for i := range blocks {
			if progressing && blocks == 16 && i >= 8 {
				gap = 55 * time.Millisecond
			}
			if i > 0 || payload {
				time.Sleep(gap)
			}
			if _, err := w.Write(body[len(body)*i/blocks : len(body)*(i+1)/blocks]); err != nil {
				return
			}
			w.(http.Flusher).Flush()
		}
	}))
	site.Listener.Close()
	var err error
	site.Listener, err = net.Listen("tcp4", net.JoinHostPort(ip.String(), "443"))
	if err != nil {
		t.Fatal(err)
	}
	if original == "DIRECT" && !idle {
		site.TLS = &tls.Config{GetConfigForClient: func(c *tls.ClientHelloInfo) (*tls.Config, error) {
			if c.Conn.RemoteAddr().(*net.TCPAddr).AddrPort().Addr() == ip {
				time.Sleep(lag)
			} else if parallel {
				switch challenges.Add(1) {
				case 1:
					close(arrived)
					select {
					case <-release:
					case <-time.After(time.Second):
						return nil, errors.New("missing concurrent standby")
					}
				case 2:
					close(release)
				}
			}
			return nil, nil
		}}
	}
	site.StartTLS()
	defer site.Close()
	previous := resolver.DefaultHosts
	resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
	defer func() { resolver.DefaultHosts = previous }()
	if err := resolver.DefaultHosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{ip}}); err != nil {
		t.Fatal(err)
	}
	var ports []netip.AddrPort
	for i := range members {
		src := netip.AddrFrom4([4]byte{127, 0, 0, byte(i + 2)})
		leaf, delay := fmt.Sprintf("proxy-%d", i+1), lag
		if original == "DIRECT" {
			leaf = []string{"US", "HK"}[i]
			if (leaf == want || parallel) && !idle {
				delay = 5 * time.Millisecond
			}
		}
		peers[src] = leaf
		port := shortRequestProxyPort(t, site.Listener.Addr().String(), leaf, src.String(), delay)
		ports = append(ports, netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), port))
	}
	var f enhancementGrantNativeFixture
	if original == "DIRECT" {
		f = shortRequestMatchFixture(t, original, ports[1].Port(), ports[0].Port())
	} else {
		f = proxyMatchFixture(t, ports, original)
	}
	scopedMigrationReadmit(t, &f)
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	if held && original == "DIRECT" {
		// This queue-contention case needs two independent receipts for
		// the same carrier. Review has two members and deliberately rotates
		// them during a burst. Grant only the single-member Inner here.
		issueShortBackupGroup(t, f, "Inner", true)
	} else if original == "DIRECT" {
		issueShortBackupPermission(t, f, parallel || payload || waiting || idle)
	} else {
		issueProxyRuleGrant(t, f, 1, true, true)
	}
	current, learner := scopedMigrationRefresh(t, f, planning, nil)
	type exchange struct {
		leaf string
		err  error
	}
	var pending []func()
	defer func() {
		close(closePeer)
		for _, finish := range pending {
			finish()
		}
		drainScopedTCPQueueForTest()
	}()
	var sent int32
	var mostRecent net.Conn
	open := func(bulk, serial bool) <-chan exchange {
		sent++
		m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: host, DstIP: ip, DstPort: 443, SrcPort: uint16(36000 + sent)}
		client, ingress := net.Pipe()
		mostRecent = client
		done := make(chan struct{})
		go func() { defer close(done); tunnel.Tunnel.HandleTCPConn(ingress, m) }()
		pending = append(pending, func() {
			client.Close()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("relay remained open")
			}
		})
		result := make(chan exchange, 1)
		cfg := site.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
		cfg.ServerName = host
		if waiting {
			cfg.NextProtos = []string{"http/1.1"}
		}
		if serial {
			// A valid larger offer exceeds the bounded race inspection
			// window. The ordinary single connection must still verify TLS.
			cfg.NextProtos = []string{"http/1.1"}
			for i := range 22 {
				cfg.NextProtos = append(cfg.NextProtos, fmt.Sprintf("test-%d-%s", i, strings.Repeat("x", 188)))
			}
		}
		go func() {
			var x exchange
			defer func() { result <- x }()
			deadline := 10 * time.Second
			if waiting {
				deadline = 5500 * time.Millisecond
				if singleRetry {
					deadline = 8700 * time.Millisecond
				} else if shortRetry {
					deadline = 3200 * time.Millisecond
				}
			}
			client.SetDeadline(time.Now().Add(deadline))
			socket := tls.Client(client, cfg)
			body, query := small, ""
			if bulk {
				body, query = bulkBody, "?bulk"
			} else if payload {
				body = rangeBody(int(served.Load()))
			}
			if _, x.err = fmt.Fprintf(socket, "GET /fixture%s HTTP/1.1\r\nHost: %s\r\n\r\n", query, host); x.err != nil {
				return
			}
			res, err := http.ReadResponse(bufio.NewReader(socket), nil)
			if err != nil {
				if workload == "held-notify" {
					// Some clients send a final TLS record just before
					// closing TCP. That write can fill a progress window.
					_ = client.SetWriteDeadline(time.Now().Add(time.Second))
					if closeErr := socket.CloseWrite(); closeErr != nil {
						x.err = fmt.Errorf("send close notification: %w", closeErr)
						return
					}
				}
				x.err = err
				return
			}
			got, err := io.ReadAll(res.Body)
			res.Body.Close()
			if err != nil || res.StatusCode != 200 || !bytes.Equal(body, got) || len(socket.ConnectionState().VerifiedChains) == 0 || m.RouteScopedExecution == nil {
				x.err = fmt.Errorf("invalid scoped response: status=%d size=%d err=%v", res.StatusCode, len(got), err)
				return
			}
			client.SetDeadline(time.Time{})
			x.leaf = res.Header.Get("X-Leaf")
		}()
		return result
	}
	read := func(c <-chan exchange) string {
		x := <-c
		if x.err != nil || x.leaf == "" {
			t.Fatal("exchange", x.err)
		}
		return x.leaf
	}
	if parallel {
		a := open(false, false)
		select {
		case <-arrived:
		case <-time.After(2 * time.Second):
			t.Fatal("no first standby")
		}
		b := open(false, false)
		left, right := read(a), read(b)
		if left != "US" || right != "HK" || challenges.Load() != 2 {
			t.Fatalf("expected both authorized standbys once, got %q, %q, hellos=%d", left, right, challenges.Load())
		}
	} else if idle {
		for visit := 1; visit <= 2; visit++ {
			leaf := read(open(false, true))
			if direct := leaf == "DIRECT"; direct != (visit == 1 || !delayedIdle) {
				t.Fatalf("visit %d used %s", visit, leaf)
			}
			if visit == 1 {
				time.Sleep(3300 * time.Millisecond)
			}
			pending[0]()
			pending = nil
			rows := DrainScopedEnhancementTCPOutcomes(128)
			closed := 0
			for _, row := range rows {
				x := row.Facts()
				if x.Kind != "transport_closed" {
					continue
				}
				closed++
				if x.Selection == nil || x.Selection.ActualAttemptLane == "tls_hello_race" || len(x.AdapterChain) == 0 || x.AdapterChain[0] != leaf {
					t.Fatal("unverified or duplicated document")
				}
				if visit == 1 && strings.HasPrefix(workload, "tiny-") && (x.DownloadBytes == 0 || x.DownloadBytes >= 8<<10) {
					t.Fatal("test must exercise the small response boundary", x.DownloadBytes)
				}
				if visit == 1 && x.ClosedPromptDelivery != !delayedIdle {
					t.Fatal("idle time was counted as delivery or a fast handshake hid slow data")
				}
				if visit == 2 && (x.Selection.RankBasis == "short_connection_exploration") != delayedIdle {
					t.Fatal("unexpected trial decision", x.Selection.RankBasis)
				}
			}
			if closed != 1 {
				t.Fatal("missing terminal document", closed)
			}
			scopedTransferIngestLiveOriginalRows(t, learner, rows)
		}
	} else if waiting {
		for visit := 1; visit <= 7; visit++ {
			if time.Until(installedScopedEnhancements.Load().sessions[0].deadline) < 10*time.Second {
				scopedMigrationReadmit(t, &f)
				current, learner = scopedMigrationRefresh(t, f, planning, current)
			}
			if shortRetry && visit > 3 {
				if served.Load() != 3 || sent != 3 {
					t.Fatal("business send count", served.Load(), sent)
				}
				break
			}
			if singleRetry && visit > 2 {
				if served.Load() != 2 || sent != 2 {
					t.Fatal("business send count", served.Load(), sent)
				}
				break
			}
			waitingOnPeer := heldReply && (visit == 1 || !singleRetry && visit == 2)
			startedAt := time.Now()
			attempt := open(false, false)
			if waitingOnPeer {
				// Drain the early dial/handshake before the client read deadline.
				time.Sleep(time.Second)
				// First progress already includes the authenticated dial. The
				// separate adapter_return for that socket is then redundant.
				var started string
				for _, row := range DrainScopedEnhancementTCPOutcomes(128) {
					fact := row.Facts()
					if fact.Kind == "adapter_return" && started != "" && fact.AttemptID == started {
						continue
					}
					scopedTransferIngestLiveOriginalRows(t, learner, []appservice.RuntimeEnhancementTargetOutcomeWitness{row})
					if fact.Kind == "transport_progress" {
						started = fact.AttemptID
					}
				}
			}
			result := <-attempt
			if heldReply && visit > 2 && result.err != nil {
				t.Fatalf("visit %d still waits after two application half-closes: %v", visit, result.err)
			}
			if waitingOnPeer {
				mostRecent.Close()
				select {
				case <-uploadEnded:
				case <-time.After(2 * time.Second):
					t.Fatal("upload half-close not observed by origin")
				}
				time.Sleep(80 * time.Millisecond)
			} else {
				pending[len(pending)-1]()
				pending = pending[:len(pending)-1]
			}
			var leaf string
			select {
			case leaf = <-requests:
			default:
				t.Fatalf("HTTP request did not reach the origin on visit %d: %v", visit, result.err)
			}
			if singleRetry || shortRetry {
				t.Logf("RETRY host=%s original=%s mode=%s visit=%d leaf=%s elapsed=%dms served=%d", host, original, workload, visit, leaf, time.Since(startedAt).Milliseconds(), served.Load())
			}
			silent := visit == 1 || repeatedWait && visit == 2
			if silent {
				var timeout net.Error
				if leaf != want || !errors.As(result.err, &timeout) || !timeout.Timeout() {
					t.Fatalf("expected the silent TLS winner on visit %d, got %s %v", visit, leaf, result.err)
				}
			} else {
				expected := want
				if singleRetry && lateAt == 0 || repeatedWait && (lateAt == 0 || visit <= lateAt) {
					expected = original
				}
				if result.err != nil || result.leaf != leaf || leaf != expected {
					t.Fatalf("visit %d expected %s, actual %s, err %v", visit, expected, leaf, result.err)
				}
			}
			rows := DrainScopedEnhancementTCPOutcomes(128)
			terminals := 0
			for _, row := range rows {
				facts := row.Facts()
				if facts.Kind != "transport_closed" {
					continue
				}
				terminals++
				_, blocked := row.(*ScopedEnhancementTCPOutcome).TargetTCPPostHelloWait()
				if facts.Selection == nil || blocked != silent {
					t.Fatalf("visit %d missing or mismatched terminal, blocked=%v", visit, blocked)
				}
				basis := facts.Selection.RankBasis
				if (basis == "short_connection_exploration") != (singleRetry && visit == 2 && lateAt == 0 || repeatedWait && visit == 3 && lateAt != 2) ||
					(basis == "post_hello_reply_preferred") != (repeatedWait && visit > 3 && lateAt == 0) {
					t.Fatalf("visit %d had unexpected basis %s", visit, basis)
				}
				t.Logf("visit=%d leaf=%s waited=%v basis=%s", visit, leaf, blocked, basis)
			}
			if waitingOnPeer && terminals != 0 {
				t.Fatal("pending response produced a terminal")
			} else if !waitingOnPeer && terminals != 1 {
				t.Fatalf("visit %d received %d terminal records", visit, terminals)
			}
			scopedTransferIngestLiveOriginalRows(t, learner, rows)
			if visit == lateAt {
				close(lateResponse)
				pending[0]()
				pending = pending[1:]
				// Deliberately withhold this reply from the worker. The next
				// admission must already see the native invalidation.
				if len(DrainScopedEnhancementTCPOutcomes(128)) == 0 {
					t.Fatal("missing late reply")
				}
			}
			time.Sleep(20 * time.Millisecond)
		}
	} else if held {
		// Neither socket closes, and no 64 KiB block follows. Both selections
		// run before the first receipts are handed to the learner.
		func() {
			// Simulate the consumer holding the ordinary event queue exactly
			// when the only reply arrives. No further I/O or Close can rescue
			// this observation before the next request needs it.
			scopedTCPOutcomeQueue.mu.Lock()
			defer scopedTCPOutcomeQueue.mu.Unlock()
			a, b := open(false, false), open(false, false)
			if read(a) != want || read(b) != want {
				t.Fatal("cold challenger did not win")
			}
		}()
		seen := map[string]bool{}
		deadline := time.Now().Add(time.Second)
		for len(seen) < 2 && time.Now().Before(deadline) {
			// A one-row drain must retain the other connection for
			// the next pass, even though neither socket has more traffic.
			rows := DrainScopedEnhancementTCPOutcomes(1)
			if len(rows) > 1 {
				t.Fatal("exceeded drain budget")
			}
			for _, r := range rows {
				x := r.Facts()
				if x.Kind == "transport_closed" {
					t.Fatal("premature close")
				}
				if x.Kind != "transport_progress" {
					continue
				}
				if x.Selection == nil || x.Selection.ActualAttemptLane != "tls_hello_race" || x.UploadBytes == 0 || x.DownloadBytes == 0 || x.DownloadBytes >= 64<<10 || len(x.AdapterChain) == 0 || x.AdapterChain[0] != want || seen[x.AttemptID] {
					t.Fatal("invalid winner evidence")
				}
				seen[x.AttemptID] = true
			}
			scopedTransferIngestLiveOriginalRows(t, learner, rows)
			if len(rows) == 0 {
				time.Sleep(time.Millisecond)
			}
		}
		if len(seen) != 2 {
			t.Fatal("no early progress from held winners")
		}
		if leaf := read(open(false, true)); leaf != want {
			t.Fatal("returned to an unmeasured original", leaf)
		}
	} else {
		var routes []string
		collecting := 0
		measured := 0
		visits := 21
		if payload {
			visits = 18
			if progressing {
				visits = 4
			} else if ranges {
				visits = 8
			}
		}
		for i := range visits {
			if time.Until(installedScopedEnhancements.Load().sessions[0].deadline) < 10*time.Second {
				scopedMigrationReadmit(t, &f)
				current, learner = scopedMigrationRefresh(t, f, planning, current)
			}
			leaf := read(open((!payload && i == 0) || (progressing && i == visits-1), false))
			pending[0]()
			pending = nil
			rows := DrainScopedEnhancementTCPOutcomes(128)
			closed := 0
			for _, r := range rows {
				x := r.Facts()
				if x.Kind != "transport_closed" {
					continue
				}
				closed++
				if payload {
					receipt, ok := r.(*ScopedEnhancementTCPOutcome).ResponseStartTiming()
					if ok && receipt.InitialDataElapsed > 0 && (block || player && i == 0 || receipt.PayloadElapsed > receipt.InitialDataElapsed) {
						measured++
						if ranges {
							t.Logf("visit=%d leaf=%s initial=%d payload=%d reason=%s", i+1, leaf, receipt.InitialDataElapsed.Milliseconds(), receipt.PayloadElapsed.Milliseconds(), x.Selection.RankBasis)
						}
					}
				}
				if x.Selection == nil || len(x.AdapterChain) == 0 || x.AdapterChain[0] != leaf {
					t.Fatal("wrong attribution")
				}
				if x.Selection.RankBasis == "transfer_baseline_collecting" {
					collecting++
				}
			}
			if closed != 1 {
				t.Fatalf("request %d has %d terminal receipts", i, closed)
			}
			scopedTransferIngestLiveOriginalRows(t, learner, rows)
			routes = append(routes, leaf)
		}
		if ranges {
			if measured != visits {
				t.Fatalf("missing verified range timings: %d/%d", measured, visits)
			}
			for _, leaf := range routes {
				if leaf != want {
					t.Fatalf("spent a complete fast request on another route, expected %s, got %v", want, routes)
				}
			}
		} else if payload {
			// Judge the final window: an isolated authorized recheck is allowed.
			// Members of one group have identical downstream cost in this case.
			matches := 0
			for _, leaf := range routes[len(routes)-8:] {
				if (leaf == "DIRECT") == (original == "DIRECT") {
					matches++
				}
			}
			t.Logf("measured=%d, final direction matched=%d/8, routes=%v", measured, matches, routes)
			if routes[0] != want || matches < 6 || measured < 6 {
				t.Fatalf("handshake preference did not yield to repeated delivery, measurements=%d routes=%v", measured, routes)
			}
		} else {
			if collecting != 3 {
				t.Fatalf("unexpected number of collection requests %d: %v", collecting, routes)
			}
			for _, leaf := range routes[len(routes)-6:] {
				if leaf != want {
					t.Fatal("small requests pinned after one download", routes)
				}
			}
		}
	}
	if served.Load() != sent {
		t.Fatalf("origin received %d requests for %d visits", served.Load(), sent)
	}
}
