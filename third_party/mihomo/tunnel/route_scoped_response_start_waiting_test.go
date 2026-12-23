package tunnel_test

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	. "github.com/metacubex/mihomo/tunnel"
	"github.com/metacubex/sing/common/buf"
)

// Uses the established trusted permit test port with actual native parser,
// retained actor and real proxy TCP socket. This is not public Core consent,
// target protocol success, Internet latency or Android integration proof.
type responseWaitingPermit struct {
	*scopedTestPermit
	flow *RouteScopedTCPFlow
	mu   sync.Mutex
	rows []*RouteScopedTCPOutcome
}

func (*responseWaitingPermit) RetainRouteScopedTCPPrebusinessOutcomes() bool { return true }
func (p *responseWaitingPermit) AdmitRouteScopedTCPFlow(flow *RouteScopedTCPFlow) bool {
	if flow == nil || !flow.NativeCurrent() || !p.Current() {
		return false
	}
	p.flow = flow
	return true
}
func (p *responseWaitingPermit) ObserveRouteScopedTCPFlowOutcome(outcome *RouteScopedTCPOutcome) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.rows = append(p.rows, outcome)
}
func (p *responseWaitingPermit) allRows() []*RouteScopedTCPOutcome {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]*RouteScopedTCPOutcome(nil), p.rows...)
}

func responseWaitingSocket(t *testing.T, exchange func(net.Conn)) (C.Conn, *responseWaitingPermit, <-chan struct{}) {
	t.Helper()
	return responseWaitingSocketWithSetup(t, nil, exchange)
}
func responseWaitingSocketWithSetup(t *testing.T, beforeReply func(), exchange func(net.Conn)) (C.Conn, *responseWaitingPermit, <-chan struct{}) {
	t.Helper()
	scopedTestConfig(t)
	port, hits, closed := scopedTestSocksPeer(t, beforeReply, exchange)
	direct := adapter.NewProxy(outbound.NewDirect())
	leaf := scopedTestSocketLeaf(t, "response-real-proxy", port)
	_, rootProxy := nativeInspectionSelector(t, "root", "response-real-proxy", direct, []C.Proxy{leaf, direct})
	UpdateProxies(map[string]C.Proxy{"root": rootProxy, "response-real-proxy": leaf, "DIRECT": direct}, nil)
	UpdateRules([]C.Rule{RC.NewMatch("root")}, nil, nil)
	if _, err := CaptureRouteAuthorityCatalog(); err != nil {
		t.Fatal(err)
	}
	capture, rows := nativeBindingCapture(t)
	root, member := nativeInspectionNamed(t, rows, "root"), nativeInspectionNamed(t, rows, "response-real-proxy")
	permit := &responseWaitingPermit{scopedTestPermit: &scopedTestPermit{facts: scopedTestFacts(capture, root)}}
	permit.live.Store(true)
	permit.observer = permit.ObserveRouteScopedTCPFlowOutcome
	execution, err := PrepareRouteScopedExecution(t.Context(), permit, capture, RouteScopedExecutionRequest{RootObjectID: root.ObjectID,
		RootMemberObjectID: member.ObjectID, Network: C.TCP, AddressFamily: "any"})
	if err != nil {
		t.Fatal(err)
	}
	SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
		return RouteResolutionSelection{ScopedExecution: execution.Select(r)}
	})
	metadata := scopedTestMetadata(C.TCP)
	selected, err := ScopedExecutionTestResolve(metadata)
	if err != nil || selected == rootProxy {
		t.Fatal("original opaque native occurrence", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	t.Cleanup(cancel)
	conn, err := ScopedExecutionTestTCP(ctx, selected, metadata)
	if err != nil || conn == nil || permit.flow == nil || hits.Load() != 1 {
		t.Fatal("actual normal scoped socket/flow", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn, permit, closed
}

func responseWaitingTerminal(t *testing.T, conn C.Conn, permit *responseWaitingPermit) *RouteScopedTCPOutcome {
	t.Helper()
	if err := conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		t.Fatal(err)
	}
	outcome := permit.flow.TerminalOutcome()
	if outcome == nil || outcome.Facts().Kind != "transport_closed" {
		t.Fatal("original Close did not produce its terminal")
	}
	return outcome
}

func TestScopedResponseTimeoutRealCallerDeadlineOrPeerCloseRemainUnknown(t *testing.T) {
	for _, deadline := range []bool{true, false} {
		// The peer runs in its own goroutine and this module uses Go 1.20
		// range semantics. Give each socket its own immutable test mode.
		deadline := deadline
		t.Run(fmt.Sprint("deadline_", deadline), func(t *testing.T) {
			arrived := make(chan struct{})
			conn, permit, _ := responseWaitingSocket(t, func(peer net.Conn) {
				if _, err := readHelloTestRecord(peer); err != nil {
					return
				}
				close(arrived)
				if !deadline {
					_ = peer.(*net.TCPConn).CloseWrite()
				}
			})
			defer conn.Close()
			if err := conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond)); err != nil {
				t.Fatal(err)
			}
			client := tls.Client(conn, &tls.Config{ServerName: "local.test", NextProtos: []string{"h2", "http/1.1"}})
			err := client.Handshake()
			var networkErr net.Error
			if err == nil || (errors.As(err, &networkErr) && networkErr.Timeout()) != deadline {
				t.Fatal("unexpected handshake error", err)
			}
			select {
			case <-arrived:
			case <-time.After(time.Second):
				t.Fatal("missing ClientHello")
			}
			terminal := responseWaitingTerminal(t, conn, permit)
			if terminal.Facts().UploadBytes == 0 || terminal.Facts().DownloadBytes != 0 {
				t.Fatal("expected one-way TLS handshake")
			}
			if _, ok := terminal.TargetTCPResponseTimeout(); ok {
				t.Fatal("local deadline or peer EOF was marked as path failure")
			}
		})
	}
}

func TestScopedResponseStartWaitingRealSocketOriginalDialAndBufferPaths(t *testing.T) {
	for _, buffered := range []bool{false, true} {
		t.Run(fmt.Sprint(buffered), func(t *testing.T) {
			requestSeen := make(chan struct{})
			conn, permit, peerClosed := responseWaitingSocket(t, func(peer net.Conn) {
				b := make([]byte, len("original-up"))
				if _, err := io.ReadFull(peer, b); err != nil || string(b) != "original-up" {
					return
				}
				close(requestSeen)
				time.Sleep(35 * time.Millisecond)
				_, _ = io.WriteString(peer, "original-down")
			})
			write := func() {
				if buffered {
					writer := conn.(interface{ WriteBuffer(*buf.Buffer) error })
					b := buf.NewSize(len("original-up"))
					b.WriteString("original-up")
					if err := writer.WriteBuffer(b); err != nil {
						t.Fatal(err)
					}
				} else if n, err := io.WriteString(conn, "original-up"); err != nil || n != len("original-up") {
					t.Fatal(n, err)
				}
			}
			write()
			<-requestSeen
			priorRows := permit.allRows()
			if len(priorRows) != 1 || priorRows[0].Facts().Kind != "adapter_return" {
				t.Fatal("changed original first-I/O events", len(priorRows))
			}
			var body string
			if buffered {
				reader := conn.(interface{ ReadBuffer(*buf.Buffer) error })
				b := buf.NewSize(len("original-down"))
				defer b.Release()
				if err := reader.ReadBuffer(b); err != nil {
					t.Fatal(err)
				}
				body = string(b.Bytes())
			} else {
				b := make([]byte, len("original-down"))
				if _, err := io.ReadFull(conn, b); err != nil {
					t.Fatal(err)
				}
				body = string(b)
			}
			if body != "original-down" || len(permit.allRows()) != 1 {
				t.Fatal("new event/read/copy or changed original bytes", body)
			}
			// The earlier adapter return cannot borrow a later first-down timestamp.
			if _, _, _, ok := priorRows[0].ResponseStartWaiting(); ok {
				t.Fatal("future waiting borrowed by earlier adapter return")
			}
			terminal := responseWaitingTerminal(t, conn, permit)
			elapsed, started, finished, ok := terminal.ResponseStartWaiting()
			facts := terminal.Facts()
			if !ok || elapsed < 30*time.Millisecond || elapsed > 500*time.Millisecond || started != permit.flow.Facts().StartedAtUnixMS ||
				finished < started || finished > facts.ObservedAtUnixMS || facts.UploadBytes != uint64(len("original-up")) || facts.DownloadBytes != uint64(len("original-down")) || len(facts.Windows) != 1 {
				t.Fatal("actual one-shot timing or original byte/window custody lost", elapsed, started, finished, ok, facts)
			}
			old := elapsed
			if err := conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
				t.Fatal(err)
			}
			if again, _, _, valid := terminal.ResponseStartWaiting(); !valid || again != old || len(permit.allRows()) != 2 {
				t.Fatal("Close/re-read renewed or republished waiting")
			}
			if _, err := json.Marshal(terminal); err == nil {
				t.Fatal("private native provenance serialized")
			}
			var literal RouteScopedTCPOutcome
			if _, _, _, valid := literal.ResponseStartWaiting(); valid {
				t.Fatal("literal outcome minted waiting")
			}
			select {
			case <-peerClosed:
			case <-time.After(time.Second):
				t.Fatal("original socket was not closed")
			}
		})
	}
}

func TestScopedResponseStartWaitingLateWriteReadAndPriorDownRemainUnknown(t *testing.T) {
	for _, mode := range []string{"late-write", "late-read", "down-before-up", "read-without-up"} {
		t.Run(mode, func(t *testing.T) {
			serverSend := make(chan struct{})
			conn, permit, _ := responseWaitingSocket(t, func(peer net.Conn) {
				if mode == "down-before-up" || mode == "read-without-up" {
					_, _ = io.WriteString(peer, "D")
					return
				}
				b := make([]byte, 1)
				if _, err := io.ReadFull(peer, b); err != nil {
					return
				}
				<-serverSend
				_, _ = io.WriteString(peer, "D")
			})
			if mode == "late-write" {
				time.Sleep(550 * time.Millisecond)
			}
			if mode == "down-before-up" || mode == "read-without-up" {
				b := make([]byte, 1)
				if _, err := io.ReadFull(conn, b); err != nil || string(b) != "D" {
					t.Fatal(err)
				}
				if mode == "down-before-up" {
					if _, err := conn.Write([]byte("U")); err != nil {
						t.Fatal(err)
					}
				}
			} else {
				if _, err := conn.Write([]byte("U")); err != nil {
					t.Fatal(err)
				}
				if mode == "late-read" {
					time.Sleep(550 * time.Millisecond)
				}
				close(serverSend)
				b := make([]byte, 1)
				if _, err := io.ReadFull(conn, b); err != nil || string(b) != "D" {
					t.Fatal(err)
				}
			}
			terminal := responseWaitingTerminal(t, conn, permit)
			if _, _, _, valid := terminal.ResponseStartWaiting(); valid {
				t.Fatal("late/unsolicited/no-upload measurement became prior", mode)
			}
			if got := terminal.Facts().DownloadBytes; got != 1 {
				t.Fatal("rejection interrupted original socket", got)
			}
		})
	}
}

func TestScopedResponseStartWaitingChangedNativeSourceWithdrawsButKeepsBody(t *testing.T) {
	conn, permit, _ := responseWaitingSocket(t, func(peer net.Conn) {
		b := make([]byte, 1)
		if _, err := io.ReadFull(peer, b); err != nil {
			return
		}
		_, _ = io.WriteString(peer, "D")
	})
	if _, err := conn.Write([]byte("U")); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 1)
	if _, err := io.ReadFull(conn, b); err != nil {
		t.Fatal(err)
	}
	terminal := responseWaitingTerminal(t, conn, permit)
	if _, _, _, ok := terminal.ResponseStartWaiting(); !ok {
		t.Fatal("actual source did not capture waiting before source change")
	}
	UpdateProxies(Proxies(), nil)
	if _, _, _, ok := terminal.ResponseStartWaiting(); ok {
		t.Fatal("old private waiting survived actual native source replacement")
	}
}

func TestScopedResponseStartWaitingConcurrentReadBeforePublishedWriteNeverBackfills(t *testing.T) {
	requestArrived := make(chan struct{})
	allowDrain := make(chan struct{})
	drainDone := make(chan struct{})
	conn, permit, _ := responseWaitingSocket(t, func(peer net.Conn) {
		b := make([]byte, 1)
		if _, err := io.ReadFull(peer, b); err != nil {
			return
		}
		close(requestArrived)
		_, _ = io.WriteString(peer, "D")
		<-allowDrain
		_, _ = io.CopyN(io.Discard, peer, (16<<20)-1)
		close(drainDone)
		_, _ = io.WriteString(peer, "E")
	})
	writeFinished := make(chan error, 1)
	go func() {
		n, err := conn.Write(make([]byte, 16<<20))
		if err == nil && n != 16<<20 {
			err = io.ErrShortWrite
		}
		writeFinished <- err
	}()
	<-requestArrived
	b := make([]byte, 1)
	if _, err := io.ReadFull(conn, b); err != nil || string(b) != "D" {
		t.Fatal("original first down", err)
	}
	// The large actual Write cannot finish while this peer does not drain it.
	select {
	case err := <-writeFinished:
		t.Fatal("control did not hold the successful upload publication", err)
	default:
	}
	close(allowDrain)
	if err := <-writeFinished; err != nil {
		t.Fatal(err)
	}
	<-drainDone
	if _, err := io.ReadFull(conn, b); err != nil || string(b) != "E" {
		t.Fatal("original later down", err)
	}
	terminal := responseWaitingTerminal(t, conn, permit)
	if _, _, _, valid := terminal.ResponseStartWaiting(); valid {
		t.Fatal("later successful write/down backfilled an ambiguous first read")
	}
	if terminal.Facts().UploadBytes != 16<<20 || terminal.Facts().DownloadBytes != 2 {
		t.Fatal("unknown measurement changed original byte counters")
	}
}

func TestScopedResponseStartWaitingIncludesSlowSetupAndPromptConsumer(t *testing.T) {
	conn, permit, _ := responseWaitingSocketWithSetup(t, func() { time.Sleep(625 * time.Millisecond) }, func(n net.Conn) {
		b := make([]byte, 1)
		if _, e := io.ReadFull(n, b); e != nil {
			return
		}
		_, _ = n.Write(b)
	})
	if _, e := conn.Write([]byte("U")); e != nil {
		t.Fatal(e)
	}
	b := make([]byte, 1)
	if _, e := io.ReadFull(conn, b); e != nil || string(b) != "U" {
		t.Fatal(e, b)
	}
	o := responseWaitingTerminal(t, conn, permit)
	duration, _, _, ok := o.ResponseStartWaiting()
	t.Logf("adapter setup=%dms, measured dial-to-first-positive=%v, valid=%v", permit.flow.Facts().ElapsedMS, duration, ok)
	if !ok || duration < 600*time.Millisecond {
		t.Fatal("real adapter setup discarded prompt native read/write")
	}
}

// Drive both the peer and the client through the actual SOCKS wrapper.
// A fragmented alert must not make its first byte a fast reply. Neither
// the port nor the length alone distinguishes it from an opaque response.
func TestScopedRelayTLSAlertFraming(t *testing.T) {
	hello := helloClientRecord(t)
	fatal := []byte{21, 3, 3, 0, 2, 2, 40}
	count := func() int64 {
		values := map[string]int64{}
		AppendSelectionReviewCounts(values)
		return values["tcpRelayFatalAlert"]
	}
	run := func(t *testing.T, reply []byte, split int, excluded, confirmed bool) {
		before := count()
		conn, permit, _ := responseWaitingSocket(t, func(c net.Conn) {
			if _, err := readHelloTestRecord(c); err == nil {
				_, _ = c.Write(reply)
			}
		})
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		if n, err := conn.Write(hello); err != nil || n != len(hello) {
			t.Fatal("hello", n, err)
		}
		got := make([]byte, len(reply))
		for _, part := range [][]byte{got[:split], got[split:]} {
			if _, err := io.ReadFull(conn, part); err != nil {
				t.Fatal(err)
			}
		}
		o := responseWaitingTerminal(t, conn, permit)
		f := o.Facts()
		if string(got) != string(reply) || f.DownloadBytes != uint64(len(reply)) || f.UploadBytes != uint64(len(hello)) || f.TLSReplyExcluded != excluded {
			t.Fatal("reply or qualification changed", f.DownloadBytes, f.UploadBytes, f.TLSReplyExcluded)
		}
		if _, _, _, ok := o.ResponseStartWaiting(); ok == excluded {
			t.Fatal("wrong reply timing", ok)
		}
		if v := count() - before; v != 0 && !confirmed || v != 1 && confirmed {
			t.Fatal("wrong number of complete alerts", v)
		}
		if _, ok := o.TargetTCPResponseTimeout(); ok {
			t.Fatal("an alert is not a network timeout")
		}
	}
	for i := 0; i < len(fatal); i++ {
		split := i
		t.Run(fmt.Sprintf("split_%d", split), func(t *testing.T) { run(t, fatal, split, true, true) })
	}
	for _, tc := range []struct {
		name                string
		wire                []byte
		excluded, confirmed bool
	}{
		{"truncated", fatal[:6], true, false},
		{"trailing", append(append([]byte(nil), fatal...), 0xff), true, true},
		{"warning", []byte{21, 3, 3, 0, 2, 1, 0}, false, false},
		{"wrong version", []byte{21, 3, 0, 0, 2, 2, 40}, false, false},
		{"wrong length", []byte{21, 3, 3, 0, 3, 2, 40}, false, false},
		{"opaque", []byte("payload"), false, false},
		{"later alert", append([]byte{22, 3, 3}, fatal...), false, false},
	} {
		v := tc
		t.Run(tc.name, func(t *testing.T) { run(t, v.wire, 2, v.excluded, v.confirmed) })
	}
}

func TestScopedRelayTLSAlertSplitOverProgressWindow(t *testing.T) {
	hello := helloClientRecord(t)
	conn, permit, _ := responseWaitingSocket(t, func(c net.Conn) {
		if _, err := readHelloTestRecord(c); err == nil {
			_, _ = c.Write([]byte{21, 3, 3, 0, 2, 2, 40})
		}
	})
	_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
	if _, err := conn.Write(hello); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1050 * time.Millisecond) // Allow one ordinary passive window to open.
	var buf [7]byte
	if _, err := io.ReadFull(conn, buf[:1]); err != nil {
		t.Fatal(err)
	}
	var partial *RouteScopedTCPOutcome
	for _, o := range permit.allRows() {
		if o.Facts().Kind == "transport_progress" {
			partial = o
		}
	}
	if partial == nil || !partial.Facts().TLSReplyExcluded || partial.FirstComparisonProgress() {
		t.Fatal("fragment was counted as a complete reply")
	}
	if _, err := io.ReadFull(conn, buf[1:]); err != nil {
		t.Fatal(err)
	}
	final := responseWaitingTerminal(t, conn, permit)
	for _, o := range []*RouteScopedTCPOutcome{partial, final} {
		if _, _, _, ok := o.ResponseStartWaiting(); ok || !o.Facts().TLSReplyExcluded {
			t.Fatal("provisional response escaped")
		}
	}
}
