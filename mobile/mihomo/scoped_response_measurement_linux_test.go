//go:build linux && netpilot_transfer_lab

package mihomo

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/component/trie"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
)

// Each attempt leaves its client and server open. No EOF, idle timeout or
// subsequent I/O on the old socket can explain a change of path. The reply
// crosses the short-exchange limit but cannot qualify as a sustained download.
func TestScopedResponseWaitingOnOpenConnections(t *testing.T) {
	for _, base := range []string{"Review", "DIRECT"} {
		t.Run(base, func(t *testing.T) {
			inScopedDirectNamespaceFor(t, 90*time.Second, func(t *testing.T) {
				testOpenResponseWaiting(t, base)
			})
		})
	}
}

func testOpenResponseWaiting(t *testing.T, base string) {
	drainScopedTCPQueueForTest()
	const host = "held.example"
	const size = 384 << 10
	ip := netip.MustParseAddr("8.8.8.8") // assigned only inside the loopback namespace
	origin, err := net.Listen("tcp4", net.JoinHostPort(ip.String(), "0"))
	if err != nil {
		t.Fatal(err)
	}
	peers := map[string]string{ip.String(): "DIRECT", "127.0.0.2": "HK", "127.0.0.3": "US"}
	var served atomic.Int32
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer, parseErr := netip.ParseAddrPort(r.RemoteAddr)
		leaf := peers[peer.Addr().String()]
		if parseErr != nil || leaf == "" || r.Method != "GET" || r.URL.Path != "/fixture" || r.Host != host {
			http.Error(w, "unexpected origin", 400)
			return
		}
		served.Add(1)
		// DIRECT is first to send a header in both scenes. In the second it
		// stalls on the body, and the non-default backup is actually quicker.
		delay := map[string]time.Duration{"DIRECT": 18, "US": 285, "HK": 145}[leaf]
		time.Sleep(delay * time.Millisecond)
		w.Header().Set("Content-Length", strconv.Itoa(size))
		w.Header().Set("X-Leaf", leaf)
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		if base == "DIRECT" && leaf == "DIRECT" {
			time.Sleep(445 * time.Millisecond)
		}
		_, _ = w.Write(bytes.Repeat([]byte{leaf[0]}, size))
	})}
	go func() { _ = server.Serve(origin) }()
	defer server.Close()
	old := resolver.DefaultHosts
	resolver.DefaultHosts = resolver.NewHosts(trie.New[resolver.HostValue]())
	defer func() { resolver.DefaultHosts = old }()
	if err := resolver.DefaultHosts.Insert(host, resolver.HostValue{IPs: []netip.Addr{ip}}); err != nil {
		t.Fatal(err)
	}
	hk := shortRequestProxyPort(t, origin.Addr().String(), "HK", "127.0.0.2", 0)
	us := shortRequestProxyPort(t, origin.Addr().String(), "US", "127.0.0.3", 0)
	f := shortRequestMatchFixture(t, base, hk, us)
	planning := scopedEnhancementDNSPlanning(t, f)
	scopedMigrationIngress(t)
	want := "DIRECT"
	if base == "DIRECT" {
		want = "HK"
		issueShortBackupPermission(t, f, false)
	} else {
		issueProxyRulePermissions(t, f, 0, true, true, false)
	}
	_, learner := scopedMigrationRefresh(t, f, planning, nil)
	type held struct {
		client net.Conn
		done   chan struct{}
	}
	var open []held
	defer func() {
		for _, c := range open {
			_ = c.client.Close()
		}
		deadline := time.After(5 * time.Second)
		for _, c := range open {
			select {
			case <-c.done:
			case <-deadline:
				t.Error("held relay did not finish")
				return
			}
		}
		drainScopedTCPQueueForTest()
	}()
	var sequence []string
	var blocks, tail int
	for i := 0; i < 32; i++ {
		m := &C.Metadata{Type: C.INNER, NetWork: C.TCP, DNSMode: C.DNSMapping, Host: host, DstIP: ip, DstPort: uint16(origin.Addr().(*net.TCPAddr).Port), SrcPort: uint16(32100 + i)}
		client, ingress := net.Pipe()
		done := make(chan struct{})
		open = append(open, held{client, done})
		go func() { defer close(done); tunnel.Tunnel.HandleTCPConnContext(context.Background(), ingress, m) }()
		_ = client.SetDeadline(time.Now().Add(5 * time.Second))
		if _, err := fmt.Fprintf(client, "GET /fixture HTTP/1.1\r\nHost: %s\r\n\r\n", host); err != nil {
			t.Fatal(err)
		}
		resp, err := http.ReadResponse(bufio.NewReader(client), nil)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, size+1))
		_ = resp.Body.Close()
		_ = client.SetDeadline(time.Time{})
		leaf := resp.Header.Get("X-Leaf")
		if err != nil || resp.StatusCode != 200 || resp.Close || leaf == "" || !bytes.Equal(data, bytes.Repeat([]byte{leaf[0]}, size)) || served.Load() != int32(i+1) || m.RouteScopedExecution == nil || m.RouteOriginalAdapter != base {
			t.Fatalf("unexpected response turn=%d size=%d served=%d scoped=%t err=%v", i, len(data), served.Load(), m.RouteScopedExecution != nil, err)
		}
		sequence = append(sequence, leaf)
		rows := DrainScopedEnhancementTCPOutcomes(128)
		for _, w := range rows {
			x := w.Facts()
			if x.Kind == "transport_closed" || x.ClosedBulkProgress {
				t.Fatal("unexpected close or bulk evidence")
			}
			if x.Kind != "transport_progress" {
				continue
			}
			if len(x.AdapterChain) == 0 || x.AdapterChain[0] != leaf {
				t.Fatal("different actual native path", x.AdapterChain, leaf)
			}
			if n, ok := w.(*ScopedEnhancementTCPOutcome); ok {
				if v, ok := n.ResponseStartTiming(); ok && v.InitialDataElapsed > 0 {
					if x.DownloadBytes < 64<<10 || v.InitialDataElapsed < v.Elapsed {
						t.Fatal("invalid block timing")
					}
					blocks++
				}
			}
		}
		scopedTransferIngestLiveOriginalRows(t, learner, rows)
		if leaf == want {
			tail++
		} else {
			tail = 0
		}
		if tail >= 6 {
			break
		}
	}
	if tail < 6 || blocks < 3 || sequence[0] == want || f.outer.Now() != "US" {
		t.Fatalf("no convergence on %s: %v, block receipts=%d default=%s", want, sequence, blocks, f.outer.Now())
	}
	t.Logf("open replies %d, final path %s, verified blocks %d, server requests %d", len(open), want, blocks, served.Load())
}
