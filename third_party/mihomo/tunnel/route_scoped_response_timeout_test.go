package tunnel

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"syscall"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

type scopedTimeoutTestConn struct{ C.Conn }

func (scopedTimeoutTestConn) Write(b []byte) (int, error) { return len(b), nil }
func (scopedTimeoutTestConn) Read([]byte) (int, error)    { return 0, syscall.ETIMEDOUT }

func TestScopedResponseTimeoutRequiresOneCompleteClientHello(t *testing.T) {
	body := append([]byte{3, 3}, make([]byte, 32)...)
	body = append(body, 0, 0, 2, 0xc0, 0x2f, 1, 0)
	// ALPN h2 expects a TLS response, but cannot qualify a single-stream exchange.
	body = append(body, 0, 9, 0, 16, 0, 5, 0, 3, 2, 'h', '2')
	hello := scopedTestTLSRecord(scopedTestTLSMessage(1, body))
	for _, tc := range []struct {
		name  string
		write []byte
		want  bool
	}{
		{"complete", hello, true},
		{"fragment", hello[:len(hello)-1], false},
		{"multiple", append(append([]byte{}, hello...), hello...), false},
		{"upload_only", make([]byte, 392), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Now()
			conn := &routeScopedTCPConn{Conn: scopedTimeoutTestConn{}, actor: &routeScopedProxy{execution: &RouteScopedExecution{}}}
			conn.flow = &RouteScopedTCPFlow{actor: conn.actor, dialStarted: now, started: now}
			conn.flow.responseConn.Store(conn)
			if n, err := conn.Write(tc.write); err != nil || n != len(tc.write) {
				t.Fatal(n, err)
			}
			if n, err := conn.Read(make([]byte, 1)); n != 0 || err != syscall.ETIMEDOUT {
				t.Fatal(n, err)
			}
			if (conn.responseTimeout.Load() > 0) != tc.want || conn.shortExchange.Load() != nil {
				t.Fatal("incorrect first-flight evidence")
			}
		})
	}
}

func TestScopedHelloPeerStopRequiresAnUnansweredInitialHello(t *testing.T) {
	kernelReset := &net.OpError{Op: "read", Net: "tcp", Err: os.NewSyscallError("read", syscall.ECONNRESET)}
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"eof", io.EOF, true}, {"reset", kernelReset, true}, {"bare-reset", syscall.ECONNRESET, true},
		{"ordinary-write", io.EOF, false}, {"additional-write", kernelReset, false},
		{"read-closed", kernelReset, false}, {"write-closed", io.EOF, false},
		{"other-connection", io.EOF, false}, {"response", kernelReset, false},
		{"write-race", io.EOF, false}, {"rejected", io.EOF, false},
		{"cancelled", errors.Join(context.Canceled, kernelReset), false},
		{"ambiguous", errors.Join(io.EOF, net.ErrClosed), false},
		{"deadline", os.ErrDeadlineExceeded, false}, {"timeout", syscall.ETIMEDOUT, false},
		{"not-read", &net.OpError{Op: "write", Net: "tcp", Err: syscall.ECONNRESET}, false},
		{"not-tcp", &net.OpError{Op: "read", Net: "udp", Err: syscall.ECONNRESET}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &routeScopedTCPConn{}
			w := &routeScopedResponseWrite{conn: c, bytes: 800, helloBytes: 800}
			c.upload.Store(800)
			switch tc.name {
			case "ordinary-write":
				w.helloBytes = 0
			case "additional-write":
				c.upload.Add(1)
			case "read-closed":
				c.localReadClosed.Store(true)
			case "write-closed":
				c.helloStop.Store(helloLocalWriteEnd)
			case "other-connection":
				w.conn = &routeScopedTCPConn{}
			case "response":
				c.download.Add(1)
			case "write-race":
				c.ongoingWrites.Add(1)
			case "rejected":
				c.quietRejected.Store(true)
			}
			c.responseWrite.Store(w)
			c.observeHelloPeerStop(tc.err)
			if (c.helloStop.Load() == helloPeerReadEnd) != tc.want || c.responseTimeout.Load() != 0 {
				t.Fatal("a peer stop is separate from an inconclusive read and a timeout")
			}
		})
	}
}

func TestScopedResponseTimeoutOnlyOverlappingTLSWaitAndKernelTimeout(t *testing.T) {
	origin := time.Now()
	kernel := &net.OpError{Op: "read", Net: "tcp", Err: os.NewSyscallError("read", syscall.ETIMEDOUT)}
	for _, tc := range []struct {
		name string
		err  error
		want time.Duration
	}{
		{"blocked_before_upload", kernel, 5 * time.Second},
		{"late_read", kernel, time.Second},
		{"caller_deadline", os.ErrDeadlineExceeded, 0},
		{"caller_timeout", context.DeadlineExceeded, 0},
		{"cancelled", errors.Join(context.Canceled, kernel), 0},
		{"closed", net.ErrClosed, 0},
		{"peer_eof", io.EOF, 0},
		{"other_upload", kernel, 0},
		{"continued_writing", kernel, 0},
		{"reply", kernel, 0},
		{"local_shutdown", kernel, 0},
		{"different_socket", kernel, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn := &routeScopedTCPConn{actor: &routeScopedProxy{}}
			conn.flow = &RouteScopedTCPFlow{actor: conn.actor, dialStarted: origin, started: origin}
			conn.flow.responseConn.Store(conn)
			conn.upload.Store(392)
			write := &routeScopedResponseWrite{conn: conn, helloBytes: 392, finished: origin.Add(time.Second)}
			readStarted := origin
			switch tc.name {
			case "late_read":
				readStarted = origin.Add(5 * time.Second)
			case "other_upload":
				write.helloBytes = 0
			case "continued_writing":
				conn.upload.Add(1)
			case "reply":
				conn.download.Store(1)
			case "local_shutdown":
				conn.localReadClosed.Store(true)
			case "different_socket":
				conn.flow.responseConn.Store(&routeScopedTCPConn{})
			}
			conn.responseWrite.Store(write)
			conn.captureResponseTimeout(readStarted, origin.Add(6*time.Second), tc.err)
			if got := time.Duration(conn.responseTimeout.Load()); got != tc.want {
				t.Fatalf("blocked response wait = %v, want %v", got, tc.want)
			}
		})
	}
}
