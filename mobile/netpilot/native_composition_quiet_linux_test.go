//go:build linux && netpilot_native_composition && netpilot_transfer_lab

package netpilot

import (
	"bytes"
	"context"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel"
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/model"
)

// The lab runner owns an isolated namespace with a documentation address
// on lo. Traffic never uses a phone, a real site or a system proxy. Only
// the controller's actual worker may record observations and renew metadata.
func TestNativeCompositionConcurrentQuietPorts(t *testing.T) {
	const ports = 6
	// Half the comparison sockets send an immediate reply but stay open
	// through the next visit. The rest close straight away as a control.
	const held = ports / 2
	release := make(chan struct{})
	releaseHeld := sync.OnceFunc(func() { close(release) })
	ip := netip.MustParseAddr("198.51.100.10")
	network, err := net.Interfaces()
	if err != nil || len(network) != 1 || network[0].Flags&net.FlagLoopback == 0 {
		t.Fatal("private loopback namespace required", err)
	}
	var origins [ports]*net.TCPListener
	var proxied, direct [ports]atomic.Int32
	indices := make(map[string]int)
	var replies sync.WaitGroup
	for i := range origins {
		origin, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: ip.AsSlice()})
		if err != nil {
			t.Fatal(err)
		}
		origins[i] = origin
		indices[origin.Addr().String()] = i
		t.Cleanup(func() { _ = origin.Close() })
	}
	body := func(i int) []byte { return bytes.Repeat([]byte{byte('A' + i)}, 392) }
	receive := func(i int, c net.Conn, reader io.Reader, proxy bool) {
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(15 * time.Second))
		var payload [392]byte
		if _, err := io.ReadFull(reader, payload[:]); err != nil || !bytes.Equal(payload[:], body(i)) {
			t.Errorf("incorrect payload for destination %d: %v", i, err)
			return
		}
		if proxy {
			proxied[i].Add(1)
			// An orderly EOF after a pending read is weak evidence only.
			// It cannot create a kernel timeout or replay a request.
			_ = c.SetReadDeadline(time.Now().Add(10100 * time.Millisecond))
			n, err := reader.Read(payload[:])
			if timeout, ok := err.(net.Error); n != 0 || !ok || !timeout.Timeout() {
				t.Errorf("unexpected extra send for destination %d: %d %v", i, n, err)
			}
			return
		}
		hold := direct[i].Add(1) == 1 && i < held
		if _, err := c.Write(payload[:]); err != nil {
			t.Errorf("reply: %v", err)
			return
		}
		if hold {
			<-release
		}
	}
	for i, origin := range origins {
		replies.Go(func() {
			for {
				c, err := origin.AcceptTCP()
				if err != nil {
					return
				}
				replies.Go(func() { receive(i, c, c, false) })
			}
		})
	}
	defer func() {
		for _, origin := range origins {
			_ = origin.Close()
		}
		replies.Wait()
	}()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i, ok := indices[r.Host]
		if r.Method != "CONNECT" || !ok {
			http.Error(w, "invalid destination", 400)
			return
		}
		c, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_, _ = rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
		if err := rw.Flush(); err != nil {
			_ = c.Close()
			t.Error(err)
			return
		}
		receive(i, c, rw, true)
	}))
	t.Cleanup(proxy.Close)
	service, err := appservice.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = service.Close() })
	controller := &productionScopedEnhancements
	f := &compositionChainFixture{service: service, controller: controller, roots: x509.NewCertPool(), network: &model.RuntimeNetworkContextObservation{AndroidNetworkGeneration: 7, Revision: 3, Transport: "wifi", IPv4Available: true, DNSEpoch: 2, RouteEpoch: 1}}
	yaml := "mode: rule\nproxies:\n"
	for i := range 5 {
		yaml += fmt.Sprintf("  - {name: P%d, type: http, server: 127.0.0.1, port: %d}\n", i, proxy.Listener.Addr().(*net.TCPAddr).Port)
	}
	yaml += "proxy-groups:\n  - {name: Review, type: select, proxies: [P0, P1, P2, P3, P4]}\nrules:\n  - MATCH,Review\n"
	yes, no := true, false
	f.installChainWorkload(t, yaml, appservice.EnhancementGrantPermissionIntent{WithinOriginalGroup: &yes, OtherGroupNames: []string{}, DirectToProxy: &no, ProxyToDirect: &yes, ActiveProbe: &no, Hedge: &no})
	tunnel.OnRunning()
	// Capture only the existing decision on failures. No extra Current or
	// data-plane read may alter the budget under test.
	decisions := make(chan tunnel.RouteSelectionDiagnosticResult, 4*ports)
	stop := tunnel.SetRouteSelectionDiagnosticObserver(func(x tunnel.RouteSelectionDiagnosticResult) {
		if x.EventKind == "selection_return" {
			select {
			case decisions <- x:
			default:
			}
		}
	})
	t.Cleanup(func() {
		stop()
		if !t.Failed() {
			return
		}
		for len(decisions) > 0 {
			x := <-decisions
			t.Logf("decision src=%d elapsed=%v reason=%s plan=%s/%s apply=%s guard=%s/%s", x.SourcePort, time.Duration(x.FinishedUnixNS-x.StartedUnixNS), x.Reason, x.PlanStage, x.PlanReason, x.ApplyStage, x.GuardStage, x.GuardPermitStage)
		}
	})
	controller.mu.Lock()
	first := controller.owned
	ingest := controller.ports.ingest
	settled := make(map[*appservice.RuntimeEnhancementTargetFlow]bool)
	early := make(map[uint16]bool)
	controller.ports.ingest = func(ctx context.Context, l *appservice.RuntimeEnhancementTargetLearner, rows []appservice.RuntimeEnhancementTargetOutcomeWitness) error {
		err := ingest(ctx, l, rows)
		for _, r := range rows {
			x := r.Facts()
			if err == nil && x.Flow != nil && x.Kind == "transport_progress" &&
				x.UploadBytes > 0 && x.DownloadBytes > 0 && len(x.Windows) == 1 &&
				x.Windows[0].Sequence == 1 && !x.Windows[0].Terminal {
				early[x.Query.Target.Identity.Port] = true
			}
			if x.Flow != nil && x.Kind == "transport_closed" && x.Flow.TerminalSettled() {
				settled[x.Flow] = true
			}
		}
		return err
	}
	controller.mu.Unlock()
	t.Cleanup(func() { controller.mu.Lock(); controller.ports.ingest = ingest; controller.mu.Unlock() })
	report := func() {
		m := map[string]int64{}
		appservice.AppendLearningCounts(m)
		for k, n := range m {
			if n == 0 {
				delete(m, k)
			}
		}
		t.Logf("observations %v", m)
	}
	defer report()
	finishReports := f.startConcurrentReports(t)
	defer func() {
		if n := finishReports(); n == 0 {
			t.Error("no concurrent telemetry")
		} else {
			t.Logf("concurrent reports %d", n)
		}
	}()
	var heldClients sync.WaitGroup
	defer func() { releaseHeld(); heldClients.Wait() }()
	for visit := range 4 {
		if visit == 2 {
			// The third request must join the new metadata window without
			// migrating a flow or being assigned the first two requests' bytes.
			for {
				controller.mu.Lock()
				renewed := controller.owned != first && controller.owned.Installed()
				controller.mu.Unlock()
				if renewed {
					break
				}
				if time.Now().UnixMilli() >= first.ValidUntilUnixMS() {
					t.Fatal("scheduled renewal missing")
				}
				time.Sleep(20 * time.Millisecond)
			}
		}
		var clients sync.WaitGroup
		for i, origin := range origins {
			wg := &clients
			if visit == 2 && i < held {
				wg = &heldClients
			}
			wg.Go(func() {
				client, ingress := net.Pipe()
				defer client.Close()
				m := &C.Metadata{Type: C.TUN, NetWork: C.TCP, DNSMode: C.DNSNormal, DstIP: ip, DstPort: uint16(origin.Addr().(*net.TCPAddr).Port), SrcIP: netip.MustParseAddr("127.0.0.1"), SrcPort: uint16(31000 + visit*ports + i)}
				done := make(chan struct{})
				go func() { tunnel.Tunnel.HandleTCPConn(ingress, m); close(done) }()
				_ = client.SetDeadline(time.Now().Add(14 * time.Second))
				b := body(i)
				if _, err := client.Write(b[:36]); err != nil {
					t.Error(err)
					return
				}
				if _, err := client.Write(b[36:]); err != nil {
					t.Error(err)
					return
				}
				got, err := io.ReadAll(io.LimitReader(client, 393))
				_ = client.Close()
				select {
				case <-done:
				case <-time.After(2 * time.Second):
					t.Error("native handler stalled")
					return
				}
				if err != nil || m.RouteScopedExecution == nil || visit < 2 && len(got) != 0 || visit >= 2 && !bytes.Equal(got, b) {
					t.Errorf("destination=%d visit=%d scoped=%t bytes=%d err=%v", i, visit, m.RouteScopedExecution != nil, len(got), err)
				}
			})
		}
		clients.Wait()
		if visit == 3 {
			releaseHeld()
			heldClients.Wait()
		}
		if t.Failed() {
			return
		}
		until := time.Now().Add(3 * time.Second)
		for {
			controller.mu.Lock()
			n := len(settled)
			want := (visit + 1) * ports
			ready := true
			if visit == 2 {
				want -= held
				for _, origin := range origins[:held] {
					ready = ready && early[uint16(origin.Addr().(*net.TCPAddr).Port)]
				}
			}
			controller.mu.Unlock()
			if n == want && ready {
				break
			}
			if time.Now().After(until) {
				t.Fatalf("visit=%d confirmed=%d/%d held replies observed=%t", visit, n, want, ready)
			}
			time.Sleep(5 * time.Millisecond)
		}
		report()
	}
	for i := range origins {
		if proxied[i].Load() != 2 || direct[i].Load() != 2 {
			t.Errorf("replay or wrong path for port %d", i)
		}
	}
}
