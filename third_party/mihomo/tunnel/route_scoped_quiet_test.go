package tunnel

import (
	"context"
	"strings"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/quic-go"
)

func TestSingleFetchWriteIsConservative(t *testing.T) {
	const get = "GET /segment HTTP/1.1\r\nHost: example.test\r\n\r\n"
	for _, s := range []string{get, "HEAD / HTTP/1.0\r\n\r\n", "GET / HTTP/1.1\r\nRange: bytes=1024-4095\r\n\r\n"} {
		if !singleFetchWrite([]byte(s)) {
			t.Fatal("complete GET/HEAD header block missed")
		}
	}
	for _, s := range []string{
		"", "GET ", get[:len(get)-1], "GET /response\r\n\r\n", get + get, get + "body",
		"POST /submit HTTP/1.1\r\n\r\n", "PUT / HTTP/1.1\r\n\r\n",
		"GET / HTTP/1.1\r\nContent-Length: 70\r\n\r\n",
		"GET / HTTP/1.1\r\ntrANsFer-Encoding: chunked\r\n\r\n",
		"GET / HTTP/1.1\r\nExpect: 100-continue\r\n\r\n",
		"GET / HTTP/1.1\r\nUpgrade: websocket\r\n\r\n",
		"GET / HTTP/1.1\r\n Folded: header\r\n\r\n",
		"GET / HTTP/1.1\r\nHost: foo\nContent-Length: 7\r\n\r\n",
		"GET /multiple parts HTTP/1.1\r\n\r\n",
		"PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n", "HEAD / HTTP/3\r\n\r\n",
		"GET /" + strings.Repeat("x", 4096) + " HTTP/1.1\r\n\r\n",
	} {
		if singleFetchWrite([]byte(s)) {
			t.Fatal("ambiguous or partial write classified as a single fetch")
		}
	}
}

func TestPendingOpeningWaitOnlyWhileOriginalReadBlocked(t *testing.T) {
	for _, name := range []string{"waiting", "writeAfterRead", "fragment", "noRead", "noWrite", "changedSocket", "unadmitted", "closed", "eof", "answered", "finishedRead", "overlap", "writeError", "tls", "large", "retired", "rejected", "past", "readClosed"} {
		t.Run(name, func(t *testing.T) {
			start := time.Now().Add(-time.Second)
			c := &routeScopedTCPConn{actor: &routeScopedProxy{}}
			f := &RouteScopedTCPFlow{actor: c.actor, started: start, dialStarted: start}
			c.flow = f
			f.admitted.Store(true)
			f.responseConn.Store(c)
			c.firstReadAt.Store(int64(500*time.Millisecond) + 1)
			c.upload.Store(96)
			w := &routeScopedResponseWrite{conn: c, finished: start.Add(10 * time.Millisecond), bytes: 96}
			c.responseWrite.Store(w)
			minWait := time.Duration(0)
			switch name {
			case "waiting":
				minWait = 500 * time.Millisecond
			case "writeAfterRead":
				w.finished = start.Add(600 * time.Millisecond)
				minWait = 400 * time.Millisecond
			case "fragment":
				w.bytes = 40
				c.extendQuietWrite(56, 96, start.Add(20*time.Millisecond))
				minWait = 500 * time.Millisecond
			case "noRead":
				c.firstReadAt.Store(0)
			case "noWrite":
				c.responseWrite.Store(nil)
			case "changedSocket":
				f.responseConn.Store(&routeScopedTCPConn{})
			case "unadmitted":
				f.admitted.Store(false)
			case "closed":
				f.closedAtMonotonic.Store(&start)
			case "eof":
				c.peerEOF.Store(true)
			case "answered":
				c.download.Store(1)
			case "finishedRead":
				c.firstReadEnd.Store(int64(time.Second))
			case "overlap":
				c.ongoingWrites.Store(1)
			case "writeError":
				c.ioFailure.Store(scopedIOFailed)
			case "tls":
				w.helloBytes = 96
			case "large":
				w.bytes = 4097
				c.upload.Store(4097)
			case "retired":
				f.retired.Store(true)
			case "rejected":
				c.quietRejected.Store(true)
			case "past":
				w.finished = start.Add(-time.Millisecond)
			case "readClosed":
				c.localReadClosed.Store(true)
			}
			if f.PendingOpeningWait(true) != 0 {
				t.Fatal("an opaque request was accepted as an HTTP fetch")
			}
			w.fetch = true
			if (f.PendingOpeningWait(true) > 0) != (minWait != 0 && name != "fragment") {
				t.Fatal("late comparison must require one complete fetch")
			}
			got := f.PendingOpeningWait(false)
			if minWait == 0 && got != 0 || minWait > 0 && (got < minWait || got > time.Since(start)-time.Second+minWait) {
				t.Fatalf("unexpected pending observation %v", got)
			}
			if c.responseTimeout.Load() != 0 || f.terminal.Load() != nil || f.responseWaiting.Load() != nil {
				t.Fatal("a pending observation manufactured a result")
			}
		})
	}
}

func TestQuietReadUsesOnlyOverlapAndFirstCompleteWrite(t *testing.T) {
	origin := time.Now()
	for _, tc := range []struct {
		kind string
		want time.Duration
	}{
		{"valid", 8 * time.Second}, {"read_late", 2 * time.Second}, {"closed_early", 0}, {"multiple_writes", 0}, {"pending_write", 0}, {"other_socket", 0}, {"no_read", 0}, {"no_end", 0},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			c := &routeScopedTCPConn{actor: &routeScopedProxy{}}
			c.flow = &RouteScopedTCPFlow{actor: c.actor, started: origin, dialStarted: origin}
			c.flow.responseConn.Store(c)
			c.firstReadAt.Store(1)
			c.firstReadEnd.Store(int64(9*time.Second) + 1)
			w := &routeScopedResponseWrite{conn: c, finished: origin.Add(time.Second), bytes: 392}
			switch tc.kind {
			case "read_late":
				c.firstReadAt.Store(int64(7*time.Second) + 1)
			case "closed_early":
				c.firstReadEnd.Store(int64(500*time.Millisecond) + 1)
			case "multiple_writes":
				w.bytes = 391
			case "pending_write":
				c.ongoingWrites.Store(1)
			case "other_socket":
				w.conn = &routeScopedTCPConn{}
			case "no_read":
				c.firstReadAt.Store(0)
			case "no_end":
				c.firstReadEnd.Store(0)
			}
			c.responseWrite.Store(w)
			if got := c.quietReadWait(392); got != tc.want {
				t.Fatal(got, tc.want)
			}
			if c.responseTimeout.Load() != 0 {
				t.Fatal("silent interval became a timeout")
			}
		})
	}
}

func TestQuietReadPromptFragmentsUseLastCompleteWriteOnly(t *testing.T) {
	for _, tc := range []struct {
		kind string
		want time.Duration
	}{
		{"split", 8 * time.Second}, {"three", 8 * time.Second}, {"read_later", 7 * time.Second}, {"late", 0}, {"unobserved", 0}, {"overlap", 0}, {"partial", 0}, {"no_wait", 0}, {"reply", 0}, {"ended_before_second", 0}, {"oversize", 0},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			origin := time.Now()
			c := &routeScopedTCPConn{actor: &routeScopedProxy{}}
			c.flow = &RouteScopedTCPFlow{actor: c.actor, started: origin, dialStarted: origin}
			c.flow.responseConn.Store(c)
			c.firstReadAt.Store(1)
			first := &routeScopedResponseWrite{conn: c, finished: origin.Add(10 * time.Millisecond), bytes: 36}
			c.responseWrite.Store(first)
			at := origin.Add(200 * time.Millisecond)
			end := 8200 * time.Millisecond
			n := 356
			total := uint64(392)
			switch tc.kind {
			case "late":
				at = origin.Add(responseStartPromptLimit + time.Nanosecond)
			case "three":
				c.extendQuietWrite(100, 136, origin.Add(50*time.Millisecond))
				n = 256
			case "unobserved":
				n--
			case "overlap":
				c.ongoingWrites.Store(1)
			case "partial":
				c.quietRejected.Store(true)
			case "reply":
				c.download.Store(1)
			case "ended_before_second":
				c.firstReadEnd.Store(int64(100*time.Millisecond) + 1)
			case "read_later":
				c.firstReadAt.Store(int64(1200*time.Millisecond) + 1)
			case "no_wait":
				end = 200 * time.Millisecond
			case "oversize":
				total = 4097
				n = int(total) - 36
			}
			c.extendQuietWrite(n, total, at)
			c.firstReadEnd.Store(int64(end) + 1)
			if got := c.quietReadWait(total); got != tc.want {
				t.Fatal(got, tc.want)
			}
			if c.responseTimeout.Load() != 0 || first.helloBytes != 0 || first.bytes != 36 || first.finished != origin.Add(10*time.Millisecond) {
				t.Fatal("fragment changed the original transport proof")
			}
		})
	}
}

type quietTestQUICStream struct {
	C.Conn
	ctx context.Context
}

func (s quietTestQUICStream) Context() context.Context { return s.ctx }
func (s quietTestQUICStream) StreamID() quic.StreamID  { return 12 }

func TestQuietPeerFinishRequiresExactRemoteStreamAndCleanEOF(t *testing.T) {
	for _, tc := range []string{"peer", "local", "connection", "different", "reset", "missing_eof", "concurrent_write", "failed_io", "no_cause"} {
		t.Run(tc, func(t *testing.T) {
			ctx, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)
			stop := &quic.StreamError{Remote: true, StreamID: 12}
			conn := &routeScopedTCPConn{Conn: quietTestQUICStream{ctx: ctx}}
			conn.peerEOF.Store(true)
			switch tc {
			case "local":
				stop.Remote = false
			case "connection":
				cancel(context.Canceled)
			case "different":
				stop.StreamID = 16
			case "reset":
				stop.ErrorCode = 1
			case "missing_eof":
				conn.peerEOF.Store(false)
			case "concurrent_write":
				conn.ongoingWrites.Store(1)
			case "failed_io":
				conn.ioFailure.Store(scopedIOFailed)
			}
			if tc != "no_cause" {
				cancel(stop)
			}
			if got := conn.peerFinishedQUICStream(); got != (tc == "peer") {
				t.Fatalf("unexpected peer stop evidence: %t", got)
			}
		})
	}
}

func TestQuietProxyRefusalRequiresSameRemoteStopAndCompleteWrites(t *testing.T) {
	for _, name := range []string{"confirmed", "wrong_stream", "no_read_failure", "write_failed", "concurrent_write", "local", "nonzero", "peer_eof"} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)
			c := &routeScopedTCPConn{Conn: quietTestQUICStream{ctx: ctx}}
			c.ioFailure.Store(scopedIOFailed)
			c.proxyRefusalStream.Store(13)
			stop := &quic.StreamError{Remote: true, StreamID: 12}
			switch name {
			case "wrong_stream":
				c.proxyRefusalStream.Store(17)
			case "no_read_failure":
				c.ioFailure.Store(0)
			case "write_failed":
				c.quietRejected.Store(true)
			case "concurrent_write":
				c.ongoingWrites.Store(1)
			case "local":
				stop.Remote = false
			case "nonzero":
				stop.ErrorCode = 3
			case "peer_eof":
				c.peerEOF.Store(true)
			}
			cancel(stop)
			if c.peerFinishedQUICStream() != (name == "confirmed") {
				t.Fatal("invalid combination accepted, or exact refusal lost")
			}
		})
	}
}
