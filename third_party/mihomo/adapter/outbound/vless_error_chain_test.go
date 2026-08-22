package outbound

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	D "github.com/metacubex/mihomo/component/dialer"
	C "github.com/metacubex/mihomo/constant"
)

// These tests use the production constructor and DialContext, with its existing
// DialerForAPI port. No helper reproduces either error-wrapping expression.
func stageVless(t *testing.T, dialer C.Dialer, tls bool) *Vless {
	t.Helper()
	v, err := NewVless(VlessOption{
		BasicOption: BasicOption{DialerForAPI: dialer},
		Name:        "error-chain-stage", Server: "127.0.0.1", Port: 1,
		UUID: "00000000-0000-0000-0000-000000000001", TLS: tls,
		ServerName: "stage.invalid",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = v.Close() })
	return v
}

func stageMetadata() *C.Metadata {
	return &C.Metadata{NetWork: C.TCP, Host: "target.invalid", DstPort: 443}
}

func stageAssertCause(t *testing.T, conn C.Conn, err, cause error) {
	t.Helper()
	if conn != nil {
		_ = conn.Close()
		t.Fatal("failed dial returned a connection")
	}
	if err == nil {
		t.Fatal("expected the injected failure")
	}
	// Exact comparison is intentional: preserving typed identity must retain the
	// legacy address prefix and complete human error text byte for byte.
	if want := "127.0.0.1:1 connect error: " + cause.Error(); err.Error() != want {
		t.Errorf("legacy message changed: got %q, want %q", err.Error(), want)
	}
	if !errors.Is(err, cause) {
		t.Errorf("actual Vless.DialContext lost cause identity: %T: %v", err, err)
	}
	var wantOp *net.OpError
	if errors.As(cause, &wantOp) {
		var gotOp *net.OpError
		if !errors.As(err, &gotOp) || gotOp != wantOp {
			t.Errorf("actual Vless.DialContext lost original net.OpError: got %v, want %v", gotOp, wantOp)
		}
		if !errors.Is(err, wantOp.Err) {
			t.Errorf("nested network cause lost: %v", wantOp.Err)
		}
	}
}

func TestVlessErrorChainDialCause(t *testing.T) {
	op := &net.OpError{Op: "dial", Net: "tcp4", Addr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1}, Err: syscall.ECONNREFUSED}
	for _, tc := range []struct {
		name  string
		cause error
	}{
		{"eof", io.EOF},
		{"deadline", context.DeadlineExceeded},
		{"canceled", context.Canceled},
		{"net_op_refused", op},
		{"policy_guard", C.ErrTransferPathChanged},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls int
			dialer := D.NewDialer(D.WithOnlySingleStack(true), D.WithNetDialer(D.NetDialerFunc(func(ctx context.Context, network, address string) (net.Conn, error) {
				calls++
				if network != "tcp4" || address != "127.0.0.1:1" {
					t.Errorf("unexpected dial arguments: %s %s", network, address)
				}
				return nil, tc.cause
			})))
			v := stageVless(t, dialer, false)
			conn, err := v.DialContext(context.Background(), stageMetadata())
			stageAssertCause(t, conn, err, tc.cause)
			if calls != 1 {
				t.Fatalf("production dialer calls = %d, want 1", calls)
			}
		})
	}
}

func TestVlessErrorChainSocketHookReject(t *testing.T) {
	// net.Dialer invokes Control before TCP connect. The hook rejects the socket,
	// so this test does not contact any listener or external endpoint.
	oldHook, oldConcurrent := D.DefaultSocketHook, D.GetTcpConcurrent()
	t.Cleanup(func() { D.DefaultSocketHook = oldHook; D.SetTcpConcurrent(oldConcurrent) })
	D.SetTcpConcurrent(false)
	sentinel := errors.New("stage socket policy rejected")
	var calls int
	D.DefaultSocketHook = func(network, address string, _ syscall.RawConn) error {
		calls++
		if network != "tcp4" || address != "127.0.0.1:1" {
			t.Errorf("unexpected socket hook arguments: %s %s", network, address)
		}
		return sentinel
	}
	v := stageVless(t, D.NewDialer(D.WithOnlySingleStack(true)), false)
	conn, err := v.DialContext(context.Background(), stageMetadata())
	if conn != nil {
		_ = conn.Close()
		t.Fatal("rejected socket returned connection")
	}
	if calls != 1 {
		t.Fatalf("socket hook calls = %d, want 1", calls)
	}
	if !errors.Is(err, sentinel) {
		t.Errorf("socket hook sentinel lost: %v", err)
	}
	var op *net.OpError
	if !errors.As(err, &op) || op.Op != "dial" || op.Net != "tcp4" {
		t.Errorf("real net.Dialer net.OpError lost: %#v; %v", op, err)
		return
	}
	if want := "127.0.0.1:1 connect error: " + op.Error(); err.Error() != want {
		t.Errorf("legacy socket message changed: got %q, want %q", err.Error(), want)
	}
}

type stageDestinationGuard struct{ calls *int }

func (g stageDestinationGuard) CheckResolvedDestination(context.Context, string, netip.Addr, string, bool) error {
	*g.calls++
	return C.ErrTransferPathChanged
}

func TestVlessErrorChainResolvedPolicyGuard(t *testing.T) {
	var guardCalls, socketCalls int
	dialer := D.NewDialer(D.WithOnlySingleStack(true),
		D.WithResolvedDestinationGuard(stageDestinationGuard{calls: &guardCalls}),
		D.WithNetDialer(D.NetDialerFunc(func(context.Context, string, string) (net.Conn, error) {
			socketCalls++
			return nil, errors.New("socket must not be allocated")
		})))
	v := stageVless(t, dialer, false)
	conn, err := v.DialContext(context.Background(), stageMetadata())
	stageAssertCause(t, conn, err, C.ErrTransferPathChanged)
	if guardCalls != 1 || socketCalls != 0 {
		t.Fatalf("guard calls = %d, socket calls = %d; want 1, 0", guardCalls, socketCalls)
	}
}

// A synchronous in-memory net.Conn makes the actual TLS handshake fail on its
// first read after a real ClientHello write. It creates no network socket and
// needs no peer goroutine. Atomic counters accommodate TLS context machinery.
type stageTLSFailureConn struct {
	cause  error
	reads  atomic.Int32
	writes atomic.Int32
	closes atomic.Int32
}

func (c *stageTLSFailureConn) Read([]byte) (int, error)    { c.reads.Add(1); return 0, c.cause }
func (c *stageTLSFailureConn) Write(p []byte) (int, error) { c.writes.Add(1); return len(p), nil }
func (c *stageTLSFailureConn) Close() error                { c.closes.Add(1); return nil }
func (*stageTLSFailureConn) LocalAddr() net.Addr           { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)} }
func (*stageTLSFailureConn) RemoteAddr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1}
}
func (*stageTLSFailureConn) SetDeadline(time.Time) error      { return nil }
func (*stageTLSFailureConn) SetReadDeadline(time.Time) error  { return nil }
func (*stageTLSFailureConn) SetWriteDeadline(time.Time) error { return nil }

func TestVlessErrorChainTLSHandshakeCause(t *testing.T) {
	op := &net.OpError{Op: "read", Net: "tcp4", Addr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1}, Err: syscall.ECONNRESET}
	for _, tc := range []struct {
		name  string
		cause error
	}{
		{"eof", io.EOF},
		{"deadline", context.DeadlineExceeded},
		{"net_op_reset", op},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := &stageTLSFailureConn{cause: tc.cause}
			dialer := D.NewDialer(D.WithOnlySingleStack(true), D.WithNetDialer(D.NetDialerFunc(func(context.Context, string, string) (net.Conn, error) {
				return raw, nil
			})))
			v := stageVless(t, dialer, true)
			conn, err := v.DialContext(context.Background(), stageMetadata())
			stageAssertCause(t, conn, err, tc.cause)
			if raw.writes.Load() < 1 || raw.reads.Load() != 1 || raw.closes.Load() != 1 {
				t.Fatalf("TLS handshake/cleanup calls writes=%d reads=%d closes=%d, want >=1,1,1", raw.writes.Load(), raw.reads.Load(), raw.closes.Load())
			}
		})
	}
}
