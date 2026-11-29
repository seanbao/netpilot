package tunnel_test

import (
	"context"
	"errors"
	"net"
	"syscall"
	"testing"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outbound"
	D "github.com/metacubex/mihomo/component/dialer"
	C "github.com/metacubex/mihomo/constant"
	RC "github.com/metacubex/mihomo/rules/common"
	. "github.com/metacubex/mihomo/tunnel"
)

func stageScopedVless(t *testing.T, name string, port int) C.Proxy {
	t.Helper()
	// The real parser calls outbound.NewVless and freezes the actual leaf's
	// native inspection. An opaque DialerForAPI would correctly be unqualified,
	// so failures enter only through the existing real socket control hook.
	p, err := adapter.ParseProxy(map[string]any{
		"type": "vless", "name": name, "server": "127.0.0.1", "port": port,
		"uuid": "00000000-0000-0000-0000-000000000001", "ip-version": "ipv4",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	if p.Type() != C.Vless {
		t.Fatal("production parser did not construct VLESS")
	}
	return p
}

func stageScopedSocketHook(t *testing.T, reject func(string) error) *[]syscall.RawConn {
	t.Helper()
	oldHook, oldConcurrent := D.DefaultSocketHook, D.GetTcpConcurrent()
	t.Cleanup(func() { D.DefaultSocketHook = oldHook; D.SetTcpConcurrent(oldConcurrent) })
	D.SetTcpConcurrent(false)
	var sockets []syscall.RawConn
	D.DefaultSocketHook = func(network, address string, socket syscall.RawConn) error {
		if network != "tcp4" {
			t.Errorf("unexpected socket network %q", network)
		}
		sockets = append(sockets, socket)
		return reject(address) // Always rejects before net.Dialer attempts connect.
	}
	return &sockets
}

func stageAssertRejectedSocketsClosed(t *testing.T, sockets []syscall.RawConn, want int) {
	t.Helper()
	if len(sockets) != want {
		t.Errorf("actual socket allocations = %d, want %d", len(sockets), want)
	}
	for i, socket := range sockets {
		called := false
		err := socket.Control(func(uintptr) { called = true })
		if called || !errors.Is(err, net.ErrClosed) {
			t.Errorf("rejected socket %d remains open: callback=%t error=%v", i, called, err)
		}
	}
}

func stageScopedRoot(t *testing.T, leaves ...C.Proxy) (*RouteNativeInspection, map[string]RouteNativeObject, C.Proxy, *scopedTestPermit) {
	t.Helper()
	direct := adapter.NewProxy(outbound.NewDirect())
	members := append([]C.Proxy{direct}, leaves...)
	_, rootProxy := nativeInspectionSelector(t, "stage-root", "DIRECT", direct, members)
	UpdateProxies(map[string]C.Proxy{"stage-root": rootProxy, "DIRECT": direct}, nil)
	UpdateRules([]C.Rule{RC.NewMatch("stage-root")}, nil, nil)
	if _, err := CaptureRouteAuthorityCatalog(); err != nil {
		t.Fatal(err)
	}
	capture, rows := nativeBindingCapture(t)
	root := nativeInspectionNamed(t, rows, "stage-root")
	p := &scopedTestPermit{facts: scopedTestFacts(capture, root)}
	p.live.Store(true)
	return capture, rows, rootProxy, p
}

func stageScopedPrepare(t *testing.T, capture *RouteNativeInspection, rows map[string]RouteNativeObject, permit *scopedTestPermit, name string) *RouteScopedExecution {
	t.Helper()
	root := nativeInspectionNamed(t, rows, "stage-root")
	leaf := nativeInspectionNamed(t, rows, name)
	e, err := PrepareRouteScopedExecution(context.Background(), permit, capture, RouteScopedExecutionRequest{
		RootObjectID: root.ObjectID, RootMemberObjectID: leaf.ObjectID, Network: C.TCP, AddressFamily: "ipv4",
	})
	if err != nil {
		t.Fatal("actual qualified VLESS branch", err)
	}
	return e
}

// A live parent isolates an adapter's own timeout from a cancelled caller.
func TestVlessCallerErrorChainScopedCancellationAndAdapterTimeout(t *testing.T) {
	for _, tc := range []struct {
		name, code string
		cause      error
	}{
		{"canceled", "cancelled", context.Canceled},
		{"deadline", "deadline", context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scopedTestConfig(t)
			sockets := stageScopedSocketHook(t, func(address string) error {
				if address != "127.0.0.1:1" {
					t.Errorf("unexpected actual endpoint %q", address)
				}
				return tc.cause
			})
			leaf := stageScopedVless(t, "stage-primary", 1)
			capture, rows, rootProxy, permit := stageScopedRoot(t, leaf)
			execution := stageScopedPrepare(t, capture, rows, permit, leaf.Name())
			var outcomes []*RouteScopedTCPOutcome
			permit.observer = func(o *RouteScopedTCPOutcome) { outcomes = append(outcomes, o) }
			SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
				return RouteResolutionSelection{ScopedExecution: execution.Select(r)}
			})
			var attempts []RouteSelectionDiagnosticResult
			restore := SetRouteSelectionDiagnosticObserver(func(d RouteSelectionDiagnosticResult) {
				if d.EventKind == "scoped_attempt_return" {
					attempts = append(attempts, d)
				}
			})
			t.Cleanup(restore)
			m := scopedTestMetadata(C.TCP)
			selected, err := ScopedExecutionTestResolve(m)
			if err != nil || selected == rootProxy || m.RouteScopedExecution == nil {
				t.Fatal("actual scoped VLESS occurrence was not selected", err)
			}
			ctx := context.Background()
			conn, err := selected.DialContext(ctx, m) // Actual private routeScopedProxy.
			if conn != nil {
				_ = conn.Close()
				t.Error("failed VLESS actor returned a connection")
			}
			if err == nil || !errors.Is(err, tc.cause) {
				t.Errorf("existing caller lost injected cause identity: %v", err)
			}
			wantText := "127.0.0.1:1 connect error: dial tcp4 127.0.0.1:1: " + tc.cause.Error()
			if err == nil || err.Error() != wantText {
				t.Errorf("caller-visible legacy message changed: got %v, want %q", err, wantText)
			}
			if ctx.Err() != nil || !permit.Current() {
				t.Fatal("fixture context or authority invalidated the actor instead of exercising typed exclusions")
			}
			if tc.cause == context.DeadlineExceeded {
				if len(outcomes) != 1 || outcomes[0].Facts().ErrorKind != "dial_timeout" || outcomes[0].Facts().Kind != "adapter_error" {
					t.Fatal("live parent lost the adapter's typed timeout", outcomes)
				}
			} else if len(outcomes) != 0 {
				t.Errorf("caller cancellation published %d outcomes", len(outcomes))
			}
			if len(attempts) != 1 {
				t.Errorf("actual actor returns = %d, want 1", len(attempts))
			} else if d := attempts[0]; !d.AdapterInvoked || !d.AdapterErrorKnown || d.ReturnedConnection || !d.GuardCurrentKnown || !d.GuardCurrent || d.OutcomeStage != "actor_adapter_error" || d.AdapterErrorCode != tc.code {
				t.Errorf("actual live actor did not reach the original typed-error branch: %+v", d)
			}
			stageAssertRejectedSocketsClosed(t, *sockets, 1)
		})
	}
}

func TestVlessCallerErrorChainWholeDialTransferStopsBeforeFallback(t *testing.T) {
	scopedTestConfig(t)
	primaryCalls, fallbackCalls := 0, 0
	fallbackCause := errors.New("stage fallback must not run")
	sockets := stageScopedSocketHook(t, func(address string) error {
		switch address {
		case "127.0.0.1:1":
			primaryCalls++
			return C.ErrTransferPathChanged
		case "127.0.0.1:2":
			fallbackCalls++
			return fallbackCause
		default:
			t.Errorf("unexpected actual endpoint %q", address)
			return fallbackCause
		}
	})
	primary := stageScopedVless(t, "stage-primary", 1)
	fallback := stageScopedVless(t, "stage-fallback", 2)
	capture, rows, rootProxy, permit := stageScopedRoot(t, primary, fallback)
	first := stageScopedPrepare(t, capture, rows, permit, primary.Name())
	next := stageScopedPrepare(t, capture, rows, permit, fallback.Name())
	var outcomes []*RouteScopedTCPOutcome
	permit.observer = func(o *RouteScopedTCPOutcome) { outcomes = append(outcomes, o) }
	sequencePrepared := false
	SetRouteResolutionSelector(func(r RouteResolution) RouteResolutionSelection {
		selection := PrepareRouteScopedTCPSequence(context.Background(), []*RouteScopedSelection{first.Select(r), next.Select(r)})
		sequencePrepared = selection != nil
		if selection != nil && !BindRouteScopedTCPSelectionFacts(context.Background(), selection, RouteScopedTCPSelectionFacts{
			RankBasis: "original_rule_preferred", RankSelectedCandidateIdentity: selection.CandidateIdentity(),
		}) {
			t.Error("actual sequence rank facts declined")
		}
		return RouteResolutionSelection{ScopedExecution: selection}
	})
	var whole []RouteSelectionDiagnosticResult
	restore := SetRouteSelectionDiagnosticObserver(func(d RouteSelectionDiagnosticResult) {
		if d.EventKind == "scoped_whole_dial_return" {
			whole = append(whole, d)
		}
	})
	t.Cleanup(restore)
	m := scopedTestMetadata(C.TCP)
	selected, err := ScopedExecutionTestResolve(m)
	if err != nil || selected == rootProxy || m.RouteScopedExecution == nil || !sequencePrepared {
		t.Fatal("actual two-candidate scoped sequence was not selected", err)
	}
	conn, err := ScopedExecutionTestTCP(context.Background(), selected, m) // Original whole-dial worker.
	if conn != nil {
		_ = conn.Close()
		t.Error("failed whole dial returned a connection")
	}
	if !errors.Is(err, C.ErrTransferPathChanged) {
		t.Errorf("whole dial lost original transfer-path identity: %v", err)
	}
	// The existing whole-dial stop branch cancels attemptCtx before joining
	// its error. Preserve the original primary VLESS line and the existing
	// worker-cancel suffix; do not mistake that suffix for a fallback failure.
	wantText := "127.0.0.1:1 connect error: dial tcp4 127.0.0.1:1: " + C.ErrTransferPathChanged.Error() + "\n" + context.Canceled.Error()
	if !errors.Is(err, context.Canceled) {
		t.Errorf("original whole-dial stop cancellation lost: %v", err)
	}
	if err == nil || err.Error() != wantText {
		t.Errorf("stopped whole dial changed primary legacy text or appended fallback: got %v, want %q", err, wantText)
	}
	if primaryCalls != 1 || fallbackCalls != 0 {
		t.Errorf("existing whole dial attempted primary=%d fallback=%d, want 1,0", primaryCalls, fallbackCalls)
	}
	if len(outcomes) != 0 {
		t.Errorf("existing scoped caller published %d health-learning outcomes for a transfer-path stop; want 0", len(outcomes))
	}
	if len(whole) != 1 {
		t.Errorf("actual whole-dial returns = %d, want 1", len(whole))
	} else if d := whole[0]; d.AttemptCount != 1 || d.OutcomeStage != "whole_attempt_terminal" || d.ErrorCode != "transfer_path_changed" || d.ReturnedConnection {
		t.Errorf("original whole-dial stop branch not retained: %+v", d)
	}
	if !permit.Current() {
		t.Fatal("fixture authority unexpectedly invalidated")
	}
	stageAssertRejectedSocketsClosed(t, *sockets, 1)
}
