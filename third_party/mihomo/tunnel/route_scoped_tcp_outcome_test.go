package tunnel_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	. "github.com/metacubex/mihomo/tunnel"
)

func TestScopedExecutionTCPOutcomeCustodyAndControlNegatives(t *testing.T) {
	for _, scenario := range []string{"returned-close", "cancel-before", "cancel-during", "revoke-during", "source-during", "close-after-revoke", "edited-port"} {
		t.Run(scenario, func(t *testing.T) {
			scopedTestConfig(t)
			var permit *scopedTestPermit
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			port, hits, closed := scopedTestSocksPeer(t, func() {
				switch scenario {
				case "cancel-during":
					cancel()
				case "revoke-during":
					permit.live.Store(false)
				case "source-during":
					UpdateProxies(Proxies(), nil)
				}
			})
			direct := adapter.NewProxy(outbound.NewDirect())
			leaf := scopedTestSocketLeaf(t, "real-proxy", port)
			_, rootProxy := nativeInspectionSelector(t, "root", "DIRECT", direct, []C.Proxy{direct, leaf})
			UpdateProxies(map[string]C.Proxy{"root": rootProxy, "DIRECT": direct, "real-proxy": leaf}, nil)
			UpdateRules([]C.Rule{RC.NewMatch("root")}, nil, nil)
			if _, err := CaptureRouteAuthorityCatalog(); err != nil {
				t.Fatal(err)
			}
			capture, rows := nativeBindingCapture(t)
			root := nativeInspectionNamed(t, rows, "root")
			member := nativeInspectionNamed(t, rows, "real-proxy")
			execution, p := scopedTestPrepare(t, capture, root, member.ObjectID, C.TCP)
			permit = p
			outcomes := make(chan *RouteScopedTCPOutcome, 4)
			permit.observer = func(o *RouteScopedTCPOutcome) { outcomes <- o }
			SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
				return RouteResolutionSelection{ScopedExecution: execution.Select(r)}
			})
			m := scopedTestMetadata(C.TCP)
			selected, err := ScopedExecutionTestResolve(m)
			if err != nil || selected == rootProxy {
				t.Fatal("actual selection", err)
			}
			if scenario == "cancel-before" {
				cancel()
			}
			if scenario == "edited-port" {
				m.DstPort++
			}
			conn, err := ScopedExecutionTestTCP(ctx, selected, m)
			positive := scenario == "returned-close" || scenario == "close-after-revoke"
			if positive {
				if err != nil || conn == nil {
					t.Fatal("real adapter did not return", err)
				}
				if scenario == "close-after-revoke" {
					permit.live.Store(false)
				}
				if err := conn.Close(); err != nil {
					t.Fatal(err)
				}
			} else if conn != nil || !errors.Is(err, C.ErrScopedExecutionRevoked) {
				t.Fatal("control failure accepted socket", err)
			}
			want := 0
			if scenario == "returned-close" {
				want = 2
			}
			if scenario == "close-after-revoke" {
				want = 1
			}
			if len(outcomes) != want {
				t.Fatalf("control/close evidence count %d want %d", len(outcomes), want)
			}
			var attempt string
			for len(outcomes) != 0 {
				o := <-outcomes
				facts := o.Facts()
				if _, err := json.Marshal(o); err == nil {
					t.Fatal("receipt serialized custody")
				}
				if facts.AttemptID == "" || facts.CandidateIdentity == "" || facts.UploadBytes != 0 || facts.DownloadBytes != 0 || facts.ErrorKind != "" {
					t.Fatal("no-business adapter facts invented application success/failure", facts)
				}
				if attempt != "" && attempt != facts.AttemptID {
					t.Fatal("close detached from actual attempt")
				}
				attempt = facts.AttemptID
				if scenario == "returned-close" && (!o.Current() || !o.Claim() || o.Claim()) {
					t.Fatal("private receipt claim custody failed")
				}
				if scenario == "close-after-revoke" && o.Current() {
					t.Fatal("late close revived old source")
				}
			}
			if scenario == "cancel-before" || scenario == "edited-port" {
				if hits.Load() != 0 {
					t.Fatal("no-attempt negative allocated socket")
				}
			} else {
				if hits.Load() != 1 {
					t.Fatal("attempt did not own one socket")
				}
				select {
				case <-closed:
				case <-time.After(time.Second):
					t.Fatal("closed or late socket leaked")
				}
			}
		})
	}
	var literal RouteScopedTCPOutcome
	if literal.Current() || literal.Claim() || json.Unmarshal([]byte(`{}`), &literal) == nil {
		t.Fatal("literal native outcome minted custody")
	}
}

type scopedWindowContentionPermit struct {
	*scopedTestPermit
	flow              *RouteScopedTCPFlow
	progress, release chan struct{}
	terminals         chan *RouteScopedTCPOutcome
}

func (*scopedWindowContentionPermit) RetainRouteScopedTCPPrebusinessOutcomes() bool { return true }
func (p *scopedWindowContentionPermit) AdmitRouteScopedTCPFlow(f *RouteScopedTCPFlow) bool {
	if f == nil || !f.NativeCurrent() || !p.Current() {
		return false
	}
	p.flow = f
	return true
}
func (p *scopedWindowContentionPermit) ObserveRouteScopedTCPFlowOutcome(o *RouteScopedTCPOutcome) {
	if o.Facts().Kind == "transport_progress" {
		close(p.progress)
		<-p.release
	} else {
		p.terminals <- o
	}
}

// This tests actual native socket/window handoff, not Core permission issuance
// or HTTP completion. The existing real parser/binding/actor factory is used;
// the test observer deliberately holds an actual Read's window callback.
func TestScopedExecutionActualCloseWhileReadWindowBusyCooperativelyPublishesOnce(t *testing.T) {
	scopedTestConfig(t)
	send := make(chan struct{})
	port, hits, peerClosed := scopedTestSocksPeer(t, nil, func(conn net.Conn) { <-send; _, _ = conn.Write([]byte("X")) })
	direct := adapter.NewProxy(outbound.NewDirect())
	leaf := scopedTestSocketLeaf(t, "real-proxy", port)
	_, rootProxy := nativeInspectionSelector(t, "root", "real-proxy", direct, []C.Proxy{leaf, direct})
	UpdateProxies(map[string]C.Proxy{"root": rootProxy, "real-proxy": leaf, "DIRECT": direct}, nil)
	UpdateRules([]C.Rule{RC.NewMatch("root")}, nil, nil)
	if _, err := CaptureRouteAuthorityCatalog(); err != nil {
		t.Fatal(err)
	}
	capture, rows := nativeBindingCapture(t)
	root, member := nativeInspectionNamed(t, rows, "root"), nativeInspectionNamed(t, rows, "real-proxy")
	p := &scopedWindowContentionPermit{scopedTestPermit: &scopedTestPermit{facts: scopedTestFacts(capture, root)}, progress: make(chan struct{}), release: make(chan struct{}), terminals: make(chan *RouteScopedTCPOutcome, 2)}
	p.live.Store(true)
	e, err := PrepareRouteScopedExecution(context.Background(), p, capture, RouteScopedExecutionRequest{RootObjectID: root.ObjectID, RootMemberObjectID: member.ObjectID, Network: C.TCP, AddressFamily: "any"})
	if err != nil {
		t.Fatal(err)
	}
	SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
		return RouteResolutionSelection{ScopedExecution: e.Select(r)}
	})
	m := scopedTestMetadata(C.TCP)
	selected, err := ScopedExecutionTestResolve(m)
	if err != nil || selected == rootProxy {
		t.Fatal("real scoped occurrence", err)
	}
	conn, err := ScopedExecutionTestTCP(context.Background(), selected, m)
	if err != nil || conn == nil || p.flow == nil {
		t.Fatal("real native admission", err)
	}
	time.Sleep(1050 * time.Millisecond) // Real elapsed time, no fabricated window.
	readDone := make(chan error, 1)
	go func() {
		b := make([]byte, 1)
		n, err := conn.Read(b)
		if n != 1 || string(b) != "X" {
			err = errors.New("actual socket payload changed")
		}
		readDone <- err
	}()
	close(send)
	select {
	case <-p.progress:
	case <-time.After(time.Second):
		t.Fatal("actual Read window did not hold observer")
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	closedAt := p.flow.ClosedAtUnixMS()
	if closedAt <= 0 || p.flow.TerminalOutcome() != nil {
		t.Fatal("Close blocked or invented terminal during busy window")
	}
	close(p.release)
	if err := <-readDone; err != nil {
		t.Fatal(err)
	}
	var terminal *RouteScopedTCPOutcome
	select {
	case terminal = <-p.terminals:
	case <-time.After(time.Second):
		t.Fatal("original Read tail lost actual Close")
	}
	facts := terminal.Facts()
	if terminal != p.flow.TerminalOutcome() || facts.Kind != "transport_closed" || len(facts.Windows) != 2 || facts.Windows[0].Terminal || facts.Windows[0].Sequence != 1 || !facts.Windows[1].Terminal || facts.Windows[1].Sequence != 2 || facts.Windows[0].DownloadEndBytes != 1 || facts.Windows[1].DownloadStartBytes != 1 || facts.DownloadBytes != 1 || !terminal.ClaimTerminalObservation() || terminal.ClaimTerminalObservation() {
		t.Fatal("cooperative terminal was duplicated or fabricated", facts)
	}
	_ = conn.Close()
	if p.flow.ClosedAtUnixMS() != closedAt || len(p.terminals) != 0 || hits.Load() != 1 {
		t.Fatal("repeated Close renewed time, replayed observation or allocated business")
	}
	select {
	case <-peerClosed:
	case <-time.After(time.Second):
		t.Fatal("actual peer did not close")
	}
}

type scopedWindowTailPermit struct {
	*scopedTestPermit
	flow      *RouteScopedTCPFlow
	progress  []RouteScopedTCPTransferWindow
	terminals []*RouteScopedTCPOutcome
}

func (*scopedWindowTailPermit) RetainRouteScopedTCPPrebusinessOutcomes() bool { return true }
func (p *scopedWindowTailPermit) AdmitRouteScopedTCPFlow(f *RouteScopedTCPFlow) bool {
	if f == nil || !f.NativeCurrent() || !p.Current() {
		return false
	}
	p.flow = f
	return true
}
func (p *scopedWindowTailPermit) ObserveRouteScopedTCPFlowOutcome(o *RouteScopedTCPOutcome) {
	facts := o.Facts()
	if facts.Kind == "transport_progress" {
		// Simulate a consumer which drops every ordinary notification. Retain
		// only the original detached windows as the expected Close evidence.
		p.progress = append(p.progress, facts.Windows...)
		facts.Windows[0].DownloadEndBytes = -1
	} else {
		p.terminals = append(p.terminals, o)
	}
}

// Real socket I/O and elapsed time form every window. A complete body is not
// used as a window or a qualifying sample, and no ticker fills a read pause.
func TestScopedExecutionActualTerminalRetainsOnlyGuardedWindowTail(t *testing.T) {
	for _, scenario := range []string{"dropped-progress", "bounded-tail", "idle-terminal", "read-pause", "native-withdrawn"} {
		t.Run(scenario, func(t *testing.T) {
			scopedTestConfig(t)
			rounds := 3
			if scenario == "bounded-tail" {
				rounds = 9
			} else if scenario == "idle-terminal" || scenario == "read-pause" {
				rounds = 2
			}
			send := make(chan struct{})
			defer close(send)
			port, hits, peerClosed := scopedTestSocksPeer(t, nil, func(conn net.Conn) {
				// This owned peer must span the planned real one-second windows;
				// the shared helper's five-second default cannot serve nine of them.
				if err := conn.SetDeadline(time.Now().Add(time.Duration(rounds+4) * time.Second)); err != nil {
					t.Error(err)
					return
				}
				for i := 0; i < rounds; i++ {
					if _, ok := <-send; !ok {
						return
					}
					if _, err := conn.Write([]byte{byte(i + 1)}); err != nil {
						return
					}
				}
			})
			direct := adapter.NewProxy(outbound.NewDirect())
			leaf := scopedTestSocketLeaf(t, "real-proxy", port)
			selector, rootProxy := nativeInspectionSelector(t, "root", "real-proxy", direct, []C.Proxy{leaf, direct})
			UpdateProxies(map[string]C.Proxy{"root": rootProxy, "real-proxy": leaf, "DIRECT": direct}, nil)
			UpdateRules([]C.Rule{RC.NewMatch("root")}, nil, nil)
			if _, err := CaptureRouteAuthorityCatalog(); err != nil {
				t.Fatal(err)
			}
			capture, bindings := nativeBindingCapture(t)
			root, member := nativeInspectionNamed(t, bindings, "root"), nativeInspectionNamed(t, bindings, "real-proxy")
			permit := &scopedWindowTailPermit{scopedTestPermit: &scopedTestPermit{facts: scopedTestFacts(capture, root)}}
			permit.live.Store(true)
			execution, err := PrepareRouteScopedExecution(context.Background(), permit, capture, RouteScopedExecutionRequest{RootObjectID: root.ObjectID, RootMemberObjectID: member.ObjectID, Network: C.TCP, AddressFamily: "any"})
			if err != nil {
				t.Fatal(err)
			}
			SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
				return RouteResolutionSelection{ScopedExecution: execution.Select(r)}
			})
			metadata := scopedTestMetadata(C.TCP)
			selected, err := ScopedExecutionTestResolve(metadata)
			if err != nil {
				t.Fatal(err)
			}
			conn, err := ScopedExecutionTestTCP(context.Background(), selected, metadata)
			if err != nil || conn == nil || permit.flow == nil {
				t.Fatal("actual original flow admission", err)
			}
			defer conn.Close()
			for i := 0; i < rounds; i++ {
				delay := 1050 * time.Millisecond
				if scenario == "read-pause" && i == 1 {
					delay *= 3
				}
				time.Sleep(delay)
				if scenario == "native-withdrawn" && i == 1 {
					selector.ForceSet("DIRECT")
					if permit.flow.NativeCurrent() {
						t.Fatal("actual changed member retained old native custody")
					}
				}
				send <- struct{}{}
				var body [1]byte
				if _, err := io.ReadFull(conn, body[:]); err != nil || body[0] != byte(i+1) {
					t.Fatal("original established bytes changed or replayed", body, err)
				}
			}
			if scenario == "idle-terminal" {
				time.Sleep(1050 * time.Millisecond)
			}
			if err := conn.Close(); err != nil {
				t.Fatal(err)
			}
			if len(permit.terminals) != 1 || permit.flow.TerminalOutcome() != permit.terminals[0] {
				t.Fatal("one original terminal was lost or duplicated")
			}
			terminal := permit.terminals[0]
			facts := terminal.Facts()
			windows := facts.Windows
			last := windows[len(windows)-1]
			want := append([]RouteScopedTCPTransferWindow(nil), permit.progress...)
			want = append(want, last)
			if scenario == "native-withdrawn" {
				// Rejected native windows advance the real counters/sequence,
				// but cannot be backfilled into an apparently continuous tail.
				want = []RouteScopedTCPTransferWindow{last}
				if len(permit.progress) != 1 || terminal.Current() {
					t.Fatal("withdrawn observation became current")
				}
			} else if len(permit.progress) != rounds {
				t.Fatal("a pause synthesized notifications or real windows disappeared", len(permit.progress), rounds)
			}
			if len(want) > 8 {
				want = want[len(want)-8:]
			}
			if !reflect.DeepEqual(windows, want) || len(windows) > 8 || !last.Terminal || last.Sequence != int64(rounds+1) || facts.DownloadBytes != uint64(rounds) {
				t.Fatal("Close did not preserve the exact bounded original window suffix", facts, want)
			}
			if scenario == "idle-terminal" && (last.ElapsedNS < int64(time.Second) || last.DownloadEndBytes != last.DownloadStartBytes) {
				t.Fatal("idle terminal was filled with earlier download bytes", last)
			}
			if scenario == "read-pause" && permit.progress[1].ElapsedNS < int64(3*time.Second) {
				t.Fatal("real read pause was split or shortened", permit.progress)
			}
			for i := 1; i < len(windows); i++ {
				previous, current := windows[i-1], windows[i]
				if current.Sequence != previous.Sequence+1 || current.StartedUnixNS != previous.ObservedUnixNS || current.DownloadStartBytes != previous.DownloadEndBytes || current.UploadStartBytes != previous.UploadEndBytes {
					t.Fatal("Close synthesized continuity", windows)
				}
			}
			originalWindows := append([]RouteScopedTCPTransferWindow(nil), windows...)
			facts.Windows[0].DownloadEndBytes = -1
			if !reflect.DeepEqual(terminal.Facts().Windows, originalWindows) || !terminal.ClaimTerminalObservation() || terminal.ClaimTerminalObservation() {
				t.Fatal("exported copy mutated native storage or terminal replayed")
			}
			closedAt := permit.flow.ClosedAtUnixMS()
			_ = conn.Close()
			if len(permit.terminals) != 1 || permit.flow.ClosedAtUnixMS() != closedAt || hits.Load() != 1 {
				t.Fatal("repeated Close renewed custody or allocated another connection")
			}
			select {
			case <-peerClosed:
			case <-time.After(time.Second):
				t.Fatal("original peer did not close")
			}
		})
	}
}

func TestScopedExecutionTCPSequenceCallerCancellationDoesNotDialAlternate(t *testing.T) {
	scopedTestConfig(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	port, hits, closed := scopedTestSocksPeer(t, cancel)
	altPort, altHits, _ := scopedTestSocksPeer(t, nil)
	direct := adapter.NewProxy(outbound.NewDirect())
	primary, alternate := scopedTestSocketLeaf(t, "primary", port), scopedTestSocketLeaf(t, "alternate", altPort)
	_, rootProxy := nativeInspectionSelector(t, "root", "primary", direct, []C.Proxy{primary, alternate})
	UpdateProxies(map[string]C.Proxy{"root": rootProxy, "primary": primary, "alternate": alternate}, nil)
	UpdateRules([]C.Rule{RC.NewMatch("root")}, nil, nil)
	if _, err := CaptureRouteAuthorityCatalog(); err != nil {
		t.Fatal(err)
	}
	capture, rows := nativeBindingCapture(t)
	root, alt := nativeInspectionNamed(t, rows, "root"), nativeInspectionNamed(t, rows, "alternate")
	first, permit := scopedTestPrepare(t, capture, root, root.EffectiveMembers[0], C.TCP)
	second, err := PrepareRouteScopedExecution(context.Background(), permit, capture, RouteScopedExecutionRequest{RootObjectID: root.ObjectID, RootMemberObjectID: alt.ObjectID, Network: C.TCP, AddressFamily: "any"})
	if err != nil {
		t.Fatal(err)
	}
	outcomes := make(chan *RouteScopedTCPOutcome, 4)
	permit.observer = func(o *RouteScopedTCPOutcome) { outcomes <- o }
	SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
		return RouteResolutionSelection{ScopedExecution: PrepareRouteScopedTCPSequence(context.Background(), []*RouteScopedSelection{first.Select(r), second.Select(r)})}
	})
	m := scopedTestMetadata(C.TCP)
	selected, err := ScopedExecutionTestResolve(m)
	if err != nil || selected == rootProxy {
		t.Fatal("actual combined sequence", err)
	}
	conn, err := ScopedExecutionTestTCP(ctx, selected, m)
	if conn != nil || !errors.Is(err, C.ErrScopedExecutionRevoked) || hits.Load() != 1 || altHits.Load() != 0 || len(outcomes) != 0 {
		t.Fatal("caller cancellation retried or created target-path evidence", err, hits.Load(), altHits.Load(), len(outcomes))
	}
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("cancelled socket leaked")
	}
}

func TestScopedExecutionEstablishedTCPBytesSurviveRealPermitExpiryWithoutStaleCloseEvidence(t *testing.T) {
	scopedTestConfig(t)
	resume := make(chan struct{})
	first, last := []byte("first-observed-body\n"), []byte("last-observed-body\n")
	port, hits, closed := scopedTestSocksPeer(t, nil, func(c net.Conn) { _, _ = c.Write(first); <-resume; _, _ = c.Write(last) })
	direct := adapter.NewProxy(outbound.NewDirect())
	leaf := scopedTestSocketLeaf(t, "actual", port)
	_, rootProxy := nativeInspectionSelector(t, "root", "actual", direct, []C.Proxy{leaf})
	UpdateProxies(map[string]C.Proxy{"root": rootProxy, "actual": leaf}, nil)
	UpdateRules([]C.Rule{RC.NewMatch("root")}, nil, nil)
	if _, err := CaptureRouteAuthorityCatalog(); err != nil {
		t.Fatal(err)
	}
	capture, rows := nativeBindingCapture(t)
	root := nativeInspectionNamed(t, rows, "root")
	permit := &scopedTestPermit{facts: scopedTestFacts(capture, root)}
	permit.live.Store(true)
	permit.facts.ValidUntilUnixMS = time.Now().Add(200 * time.Millisecond).UnixMilli()
	outcomes := make(chan *RouteScopedTCPOutcome, 4)
	permit.observer = func(o *RouteScopedTCPOutcome) { outcomes <- o }
	execution, err := PrepareRouteScopedExecution(context.Background(), permit, capture, RouteScopedExecutionRequest{RootObjectID: root.ObjectID, RootMemberObjectID: root.EffectiveMembers[0], Network: C.TCP, AddressFamily: "any"})
	if err != nil {
		close(resume)
		t.Fatal(err)
	}
	SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
		return RouteResolutionSelection{ScopedExecution: execution.Select(r)}
	})
	m := scopedTestMetadata(C.TCP)
	selected, err := ScopedExecutionTestResolve(m)
	if err != nil || selected == rootProxy {
		close(resume)
		t.Fatal(err)
	}
	conn, err := ScopedExecutionTestTCP(context.Background(), selected, m)
	if err != nil || conn == nil {
		close(resume)
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	got := make([]byte, len(first))
	if _, err := io.ReadFull(conn, got); err != nil || string(got) != string(first) {
		close(resume)
		t.Fatal("first actual segment", err)
	}
	timer := time.NewTimer(time.Until(time.UnixMilli(permit.facts.ValidUntilUnixMS)) + 5*time.Millisecond)
	<-timer.C
	if ScopedExecutionTestCurrent(execution, context.Background()) {
		close(resume)
		t.Fatal("actual permit deadline not expired")
	}
	close(resume)
	got = make([]byte, len(last))
	if _, err := io.ReadFull(conn, got); err != nil || string(got) != string(last) {
		t.Fatal("expiry truncated established business bytes", err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 1 || len(outcomes) != 1 {
		t.Fatal("expiry replayed business or emitted stale close", hits.Load(), len(outcomes))
	}
	if receipt := <-outcomes; receipt.Current() || receipt.Facts().Kind != "adapter_return" {
		t.Fatal("expired attempt receipt revived")
	}
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("established socket not closed")
	}
}

func TestScopedExecutionTCPReturnedConnectionFailureNeverReplaysBusinessToAlternate(t *testing.T) {
	scopedTestConfig(t)
	port, hits, closed := scopedTestSocksPeer(t, nil, func(c net.Conn) { _ = c.Close() })
	altPort, altHits, _ := scopedTestSocksPeer(t, nil)
	direct := adapter.NewProxy(outbound.NewDirect())
	primary, alternate := scopedTestSocketLeaf(t, "primary", port), scopedTestSocketLeaf(t, "alternate", altPort)
	_, rootProxy := nativeInspectionSelector(t, "root", "primary", direct, []C.Proxy{primary, alternate})
	UpdateProxies(map[string]C.Proxy{"root": rootProxy, "primary": primary, "alternate": alternate}, nil)
	UpdateRules([]C.Rule{RC.NewMatch("root")}, nil, nil)
	if _, err := CaptureRouteAuthorityCatalog(); err != nil {
		t.Fatal(err)
	}
	capture, rows := nativeBindingCapture(t)
	root, alt := nativeInspectionNamed(t, rows, "root"), nativeInspectionNamed(t, rows, "alternate")
	first, permit := scopedTestPrepare(t, capture, root, root.EffectiveMembers[0], C.TCP)
	second, err := PrepareRouteScopedExecution(context.Background(), permit, capture, RouteScopedExecutionRequest{RootObjectID: root.ObjectID, RootMemberObjectID: alt.ObjectID, Network: C.TCP, AddressFamily: "any"})
	if err != nil {
		t.Fatal(err)
	}
	outcomes := make(chan *RouteScopedTCPOutcome, 4)
	permit.observer = func(o *RouteScopedTCPOutcome) { outcomes <- o }
	SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
		return RouteResolutionSelection{ScopedExecution: PrepareRouteScopedTCPSequence(context.Background(), []*RouteScopedSelection{first.Select(r), second.Select(r)})}
	})
	m := scopedTestMetadata(C.TCP)
	selected, err := ScopedExecutionTestResolve(m)
	if err != nil || selected == rootProxy {
		t.Fatal(err)
	}
	conn, err := ScopedExecutionTestTCP(context.Background(), selected, m)
	if err != nil || conn == nil {
		t.Fatal("fixture never returned actual connection", err)
	}
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("peer did not terminate")
	}
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	_, writeErr := conn.Write([]byte("POST /fixture HTTP/1.1\r\nContent-Length: 4\r\n\r\nONCE"))
	_, readErr := conn.Read(make([]byte, 64))
	_ = conn.Close()
	if writeErr == nil && readErr == nil {
		t.Fatal("fixture did not fail after connection return")
	}
	if hits.Load() != 1 || altHits.Load() != 0 || len(outcomes) != 2 {
		t.Fatal("returned connection failure replayed to alternate", hits.Load(), altHits.Load(), len(outcomes))
	}
	for len(outcomes) != 0 {
		f := (<-outcomes).Facts()
		if f.Kind == "adapter_error" || f.DownloadBytes != 0 {
			t.Fatal("unconfirmed business close became target failure/success", f)
		}
	}
}

func TestScopedExecutionTCPActualSocketConnectionAndErrorNeverRetries(t *testing.T) {
	for _, scenario := range []string{"adapter_error", "caller_cancel", "source_change"} {
		t.Run(scenario, func(t *testing.T) {
			scopedTestConfig(t)
			port, hits, closed := scopedTestSocksPeer(t, nil)
			altPort, altHits, _ := scopedTestSocksPeer(t, nil)
			direct := adapter.NewProxy(outbound.NewDirect())
			primary, alternate := scopedTestSocketLeaf(t, "primary", port), scopedTestSocketLeaf(t, "alternate", altPort)
			_, rootProxy := nativeInspectionSelector(t, "root", "primary", direct, []C.Proxy{primary, alternate})
			UpdateProxies(map[string]C.Proxy{"root": rootProxy, "primary": primary, "alternate": alternate}, nil)
			UpdateRules([]C.Rule{RC.NewMatch("root")}, nil, nil)
			if _, err := CaptureRouteAuthorityCatalog(); err != nil {
				t.Fatal(err)
			}
			capture, rows := nativeBindingCapture(t)
			root, alt := nativeInspectionNamed(t, rows, "root"), nativeInspectionNamed(t, rows, "alternate")
			first, permit := scopedTestPrepare(t, capture, root, root.EffectiveMembers[0], C.TCP)
			second, err := PrepareRouteScopedExecution(context.Background(), permit, capture, RouteScopedExecutionRequest{RootObjectID: root.ObjectID, RootMemberObjectID: alt.ObjectID, Network: C.TCP, AddressFamily: "any"})
			if err != nil {
				t.Fatal(err)
			}
			outcomes := make(chan *RouteScopedTCPOutcome, 4)
			permit.observer = func(o *RouteScopedTCPOutcome) { outcomes <- o }
			SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
				return RouteResolutionSelection{ScopedExecution: PrepareRouteScopedTCPSequence(context.Background(), []*RouteScopedSelection{first.Select(r), second.Select(r)})}
			})
			m := scopedTestMetadata(C.TCP)
			selected, err := ScopedExecutionTestResolve(m)
			if err != nil || selected == rootProxy {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			closes := &atomic.Int32{}
			fault := errors.New("test-only legal adapter connection-plus-error return")
			after := func() {
				if scenario == "caller_cancel" {
					cancel()
				} else if scenario == "source_change" {
					UpdateProxies(Proxies(), nil)
				}
			}
			ScopedExecutionTestInjectReturnedConnectionError(selected, fault, closes, after)
			conn, err := ScopedExecutionTestTCP(ctx, selected, m)
			if conn != nil || err == nil || hits.Load() != 1 || altHits.Load() != 0 || closes.Load() != 1 {
				t.Fatal("actual returned socket error escaped no-retry barrier", err, hits.Load(), altHits.Load(), closes.Load())
			}
			want := 0
			if scenario == "adapter_error" {
				want = 1
			}
			if len(outcomes) != want {
				t.Fatal("returned/control error mislabeled path evidence", len(outcomes), want)
			}
			if want != 0 {
				if f := (<-outcomes).Facts(); f.Kind != "adapter_return_error" || f.UploadBytes != 0 || f.DownloadBytes != 0 {
					t.Fatal("returned-connection error became plain dial failure", f)
				}
			}
			select {
			case <-closed:
			case <-time.After(time.Second):
				t.Fatal("actual returned socket leaked")
			}
		})
	}
}
