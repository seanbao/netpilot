package tunnel_test

import (
	"context"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	. "github.com/metacubex/mihomo/tunnel"
)

func TestTerminalObservationDiagnosticDetachedUnitDoesNotValidateOrClaim(t *testing.T) {
	// A literal flow is deliberately not authority or actual socket evidence.
	// The diagnostic's copied stage cannot validate or populate that flow.
	flow := &RouteScopedTCPFlow{}
	state := RouteScopedObservationState{ConnectionClosedKnown: true, ConnectionClosed: true,
		TerminalClaimedKnown: true, TerminalClaimed: false, StageAcceptedKnown: true}
	rows := 0
	restore := SetRouteSelectionDiagnosticObserver(func(value RouteSelectionDiagnosticResult) {
		rows++
		if value.EventKind != "scoped_observation_return" || value.OutcomeStage != "mobile_terminal_claim_declined" ||
			!value.ConnectionClosedKnown || !value.ConnectionClosed || !value.TerminalClaimedKnown || value.TerminalClaimed ||
			value.TerminalCapturedKnown || value.ObservationAdmittedKnown || !value.StageAcceptedKnown || value.StageAccepted {
			t.Fatal("copied diagnostic inferred absent authority/terminal facts", value)
		}
	})
	flow.PublishObservationDiagnosticOnce(ObservationMobileTerminalClaimDeclined, state)
	flow.PublishObservationDiagnosticOnce(ObservationMobileTerminalClaimDeclined, state)
	restore()
	if rows != 1 || flow.NativeCurrent() || flow.TerminalOutcome() != nil || flow.ClosedAtUnixMS() != 0 {
		t.Fatal("diagnostic repeated or fabricated private custody", rows)
	}
	// Disabled diagnostics do not consume the stage-once marker.
	flow = &RouteScopedTCPFlow{}
	flow.PublishObservationDiagnosticOnce(ObservationMobileTerminalClaimDeclined, state)
	restore = SetRouteSelectionDiagnosticObserver(func(RouteSelectionDiagnosticResult) { rows++ })
	flow.PublishObservationDiagnosticOnce(ObservationMobileTerminalClaimDeclined, state)
	restore()
	if rows != 2 {
		t.Fatal("default-nil diagnostics consumed later stage")
	}
	restore = SetRouteSelectionDiagnosticObserver(func(RouteSelectionDiagnosticResult) { panic("observation only") })
	flow.PublishObservationDiagnostic(ObservationMobileTerminalExpired, state)
	restore()
	if flow.NativeCurrent() || flow.TerminalOutcome() != nil {
		t.Fatal("diagnostic panic changed private flow")
	}
}

func TestTerminalObservationDiagnosticFirstIngestReturnCopiesClockAndClosedErrorOnly(t *testing.T) {
	if RouteScopedObservationDiagnosticsEnabled() {
		t.Fatal("unexpected installed observer")
	}
	flow := &RouteScopedTCPFlow{} // Detached publisher unit, not authority.
	var rows []RouteSelectionDiagnosticResult
	restore := SetRouteSelectionDiagnosticObserver(func(row RouteSelectionDiagnosticResult) { rows = append(rows, row) })
	defer restore()
	if !RouteScopedObservationDiagnosticsEnabled() {
		t.Fatal("installed observer not visible")
	}
	state := RouteScopedObservationState{StartedUnixNS: 10, FinishedUnixNS: 20, ErrorCode: "core_learning_unavailable", StageAcceptedKnown: true}
	flow.PublishObservationDiagnosticOnce(ObservationMobileTerminalIngestFirstReturn, state)
	flow.PublishObservationDiagnosticOnce(ObservationMobileTerminalIngestFirstReturn, state)
	bad := state
	bad.ErrorCode = "https://user:secret@private/path"
	(&RouteScopedTCPFlow{}).PublishObservationDiagnosticOnce(ObservationMobileTerminalIngestFirstReturn, bad)
	if len(rows) != 2 || rows[0].StartedUnixNS != 10 || rows[0].FinishedUnixNS != 20 || rows[0].ErrorCode != state.ErrorCode ||
		rows[0].OutcomeStage != "mobile_terminal_ingest_first_return" || !rows[0].StageAcceptedKnown || rows[0].StageAccepted || rows[1].ErrorCode != "other" ||
		flow.NativeCurrent() || flow.TerminalOutcome() != nil || flow.ClosedAtUnixMS() != 0 {
		t.Fatal("first return clock/error/once/authority changed", rows)
	}
	restore()
	if RouteScopedObservationDiagnosticsEnabled() {
		t.Fatal("observer not released")
	}
}

type scopedTerminalDiagnosticPermit struct {
	*scopedTestPermit
	flow         *RouteScopedTCPFlow
	terminals    atomic.Uint32
	admissions   atomic.Uint32
	declineFirst bool
}

func (*scopedTerminalDiagnosticPermit) RetainRouteScopedTCPPrebusinessOutcomes() bool { return true }
func (p *scopedTerminalDiagnosticPermit) AdmitRouteScopedTCPFlow(f *RouteScopedTCPFlow) bool {
	if p.declineFirst && p.admissions.Add(1) == 1 {
		return false // Test-owned observer refusal, not fabricated authority.
	}
	if f == nil || !f.NativeCurrent() || !p.Current() {
		return false
	}
	p.flow = f
	return true
}
func (*scopedTerminalDiagnosticPermit) RetryRouteScopedTCPFlowObservation() bool { return true }
func (p *scopedTerminalDiagnosticPermit) ObserveRouteScopedTCPFlowOutcome(o *RouteScopedTCPOutcome) {
	if o.Facts().Kind == "transport_closed" {
		p.terminals.Add(1)
	}
}

func TestTerminalObservationDiagnosticActualCloseCapturesOnceWithoutClaim(t *testing.T) {
	scopedTestConfig(t)
	port, hits, peerClosed := scopedTestSocksPeer(t, nil, func(conn net.Conn) {
		b := make([]byte, 1)
		_, _ = conn.Read(b)
	})
	direct := adapter.NewProxy(outbound.NewDirect())
	leaf := scopedTestSocketLeaf(t, "private-real-leaf", port)
	_, rootProxy := nativeInspectionSelector(t, "private-root", "private-real-leaf", direct, []C.Proxy{leaf, direct})
	UpdateProxies(map[string]C.Proxy{"private-root": rootProxy, "private-real-leaf": leaf, "DIRECT": direct}, nil)
	UpdateRules([]C.Rule{RC.NewMatch("private-root")}, nil, nil)
	if _, err := CaptureRouteAuthorityCatalog(); err != nil {
		t.Fatal(err)
	}
	capture, objects := nativeBindingCapture(t)
	root, member := nativeInspectionNamed(t, objects, "private-root"), nativeInspectionNamed(t, objects, "private-real-leaf")
	p := &scopedTerminalDiagnosticPermit{scopedTestPermit: &scopedTestPermit{facts: scopedTestFacts(capture, root)}}
	p.live.Store(true)
	execution, err := PrepareRouteScopedExecution(context.Background(), p, capture, RouteScopedExecutionRequest{RootObjectID: root.ObjectID, RootMemberObjectID: member.ObjectID, Network: C.TCP, AddressFamily: "any"})
	if err != nil {
		t.Fatal(err)
	}
	SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
		return RouteResolutionSelection{ScopedExecution: execution.Select(r)}
	})
	var mu sync.Mutex
	var observed []RouteSelectionDiagnosticResult
	restore := SetRouteSelectionDiagnosticObserver(func(value RouteSelectionDiagnosticResult) {
		if value.EventKind == "scoped_observation_return" {
			mu.Lock()
			observed = append(observed, value)
			mu.Unlock()
		}
	})
	defer restore()
	m := scopedTestMetadata(C.TCP)
	m.SrcPort = 41235
	selected, err := ScopedExecutionTestResolve(m)
	if err != nil || selected == rootProxy {
		t.Fatal("actual scoped selection", err)
	}
	conn, err := ScopedExecutionTestTCP(context.Background(), selected, m)
	if err != nil || conn == nil || p.flow == nil {
		t.Fatal("actual native socket admission", err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	closed := p.flow.ClosedAtUnixMS()
	terminal := p.flow.TerminalOutcome()
	if closed <= 0 || terminal == nil || p.terminals.Load() != 1 || !terminal.ClaimTerminalObservation() || terminal.ClaimTerminalObservation() {
		t.Fatal("diagnostics changed actual Close/claim custody")
	}
	_ = conn.Close()
	if p.flow.ClosedAtUnixMS() != closed || p.terminals.Load() != 1 || hits.Load() != 1 {
		t.Fatal("repeated Close renewed terminal or business attempt")
	}
	mu.Lock()
	defer mu.Unlock()
	captured, closedReturn := 0, 0
	for _, value := range observed {
		if value.SourcePort != 41235 || value.DestinationPort != 443 || value.Source != capture.Source() ||
			value.RuleFingerprint == "" || !strings.HasPrefix(value.CandidateSHA256, "sha256:") ||
			value.GuardCurrentKnown || value.TerminalClaimedKnown {
			t.Fatal("terminal diagnostic leaked identity or invented validation/claim", value)
		}
		if value.OutcomeStage == "native_terminal_dispatched" {
			captured++
			if !value.ConnectionClosedKnown || !value.ConnectionClosed || !value.ObservationAdmittedKnown || !value.ObservationAdmitted ||
				!value.TerminalCapturedKnown || !value.TerminalCaptured || !value.StageAcceptedKnown || !value.StageAccepted {
				t.Fatal("original terminal CAS/dispatch facts missing", value)
			}
		}
		if value.OutcomeStage == "native_close_return" {
			closedReturn++
		}
	}
	if captured != 1 || closedReturn != 1 {
		t.Fatal("actual terminal/Close event count changed", captured, closedReturn)
	}
	select {
	case <-peerClosed:
	case <-time.After(time.Second):
		t.Fatal("actual native socket leaked")
	}
}

func TestTerminalObservationDiagnosticOriginalEarlyIOAdmissionRetryRetainsFailureThenRecovery(t *testing.T) {
	scopedTestConfig(t)
	port, hits, _ := scopedTestSocksPeer(t, nil, func(conn net.Conn) {
		b := make([]byte, 2)
		_, _ = conn.Read(b)
	})
	direct := adapter.NewProxy(outbound.NewDirect())
	leaf := scopedTestSocketLeaf(t, "private-retry-leaf", port)
	_, rootProxy := nativeInspectionSelector(t, "private-retry-root", "private-retry-leaf", direct, []C.Proxy{leaf, direct})
	UpdateProxies(map[string]C.Proxy{"private-retry-root": rootProxy, "private-retry-leaf": leaf, "DIRECT": direct}, nil)
	UpdateRules([]C.Rule{RC.NewMatch("private-retry-root")}, nil, nil)
	if _, err := CaptureRouteAuthorityCatalog(); err != nil {
		t.Fatal(err)
	}
	capture, objects := nativeBindingCapture(t)
	root, member := nativeInspectionNamed(t, objects, "private-retry-root"), nativeInspectionNamed(t, objects, "private-retry-leaf")
	p := &scopedTerminalDiagnosticPermit{scopedTestPermit: &scopedTestPermit{facts: scopedTestFacts(capture, root)}, declineFirst: true}
	p.live.Store(true)
	execution, err := PrepareRouteScopedExecution(context.Background(), p, capture, RouteScopedExecutionRequest{RootObjectID: root.ObjectID, RootMemberObjectID: member.ObjectID, Network: C.TCP, AddressFamily: "any"})
	if err != nil {
		t.Fatal(err)
	}
	SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
		return RouteResolutionSelection{ScopedExecution: execution.Select(r)}
	})
	var observed []RouteSelectionDiagnosticResult
	restore := SetRouteSelectionDiagnosticObserver(func(value RouteSelectionDiagnosticResult) {
		if value.EventKind == "scoped_observation_return" {
			observed = append(observed, value)
		}
	})
	defer restore()
	m := scopedTestMetadata(C.TCP)
	selected, err := ScopedExecutionTestResolve(m)
	if err != nil || selected == rootProxy {
		t.Fatal("original scoped occurrence", err)
	}
	conn, err := ScopedExecutionTestTCP(context.Background(), selected, m)
	if err != nil || conn == nil {
		t.Fatal("original retained socket", err)
	}
	defer conn.Close()
	// These are actual application writes. The unchanged first positive I/O
	// attempts the original admission again; diagnostics never call admission.
	if n, err := conn.Write([]byte("X")); n != 1 || err != nil {
		t.Fatal("original early I/O", n, err)
	}
	if n, err := conn.Write([]byte("Y")); n != 1 || err != nil {
		t.Fatal("original later I/O", n, err)
	}
	if p.flow == nil || p.admissions.Load() != 2 || hits.Load() != 1 {
		t.Fatal("diagnostic added admission or business attempt", p.admissions.Load(), hits.Load())
	}
	failed, recovered := 0, 0
	for _, value := range observed {
		if value.OutcomeStage == "native_flow_retry_retained" {
			failed++
			if !value.ObservationAdmittedKnown || value.ObservationAdmitted {
				t.Fatal("initial actual refusal lost", value)
			}
		}
		if value.OutcomeStage == "native_flow_admitted" {
			recovered++
			if !value.ObservationAdmittedKnown || !value.ObservationAdmitted {
				t.Fatal("original retry recovery lost", value)
			}
		}
	}
	if failed != 1 || recovered != 1 {
		t.Fatal("once-stage hid original failure/recovery", failed, recovered)
	}
}
