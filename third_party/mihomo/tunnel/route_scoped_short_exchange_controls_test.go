package tunnel

import (
	"errors"
	"io"
	"net"
	"os"
	"syscall"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

func TestShortExchangeRejectsMultiplexingAndOverlappingOrIdleObservations(t *testing.T) {
	for _, offer := range []tlsHelloOffer{{protocols: map[string]bool{"h2": true}}, {protocols: map[string]bool{"http/1.1": true, "h2": true}}} {
		if singleStreamTLSOffer(offer) {
			t.Fatal("multiplexing offer admitted")
		}
	}
	origin := time.Now()
	first := &routeScopedResponseWaiting{finished: origin}
	for _, mode := range []string{"overlapping-reads", "overlapping-writes", "idle-before-upload", "idle-before-read", "read-error", "excess-duration"} {
		t.Run(mode, func(t *testing.T) {
			x := new(scopedShortExchange)
			record := append([]byte{23, 3, 3, 0, 40}, make([]byte, 40)...)
			write := origin.Add(time.Millisecond)
			read := write.Add(time.Millisecond)
			switch mode {
			case "overlapping-reads":
				x.begin(&x.reading)
				x.begin(&x.reading)
			case "overlapping-writes":
				x.begin(&x.writing)
				x.begin(&x.writing)
			case "idle-before-upload":
				x.finishWrite(origin, origin.Add(time.Second), record, nil, first)
			case "idle-before-read":
				x.finishWrite(write, write, record, nil, first)
				x.finishRead(read.Add(time.Second), read.Add(time.Second+time.Millisecond), 1, nil, first)
			case "read-error":
				x.finishRead(read, read, 0, io.ErrUnexpectedEOF, first)
			case "excess-duration":
				x.finishRead(read, read.Add(4*time.Second), 1, nil, first)
			}
			if !x.rejected.Load() {
				t.Fatal("ambiguous or idle observation retained")
			}
		})
	}
}

func TestShortExchangeRetriesNeedSameStreamHelloAndFreshServerReply(t *testing.T) {
	body := append([]byte{3, 3}, make([]byte, 32)...)
	body = append(body, 0, 0, 2, 0xc0, 0x2f, 1, 0)
	hello := scopedTestTLSRecord(scopedTestTLSMessage(1, body))
	ccsAndHello := append([]byte{20, 3, 3, 0, 1, 1}, hello...)
	origin := time.Now()
	first := &routeScopedResponseWaiting{finished: origin}
	for _, mode := range []string{"unsolicited_second_hello", "different_session", "late_client", "repeated_client_hello", "malformed_server_reply"} {
		t.Run(mode, func(t *testing.T) {
			offer := singleStreamClientHello(hello)
			if offer == nil {
				t.Fatal("invalid test hello")
			}
			s := &scopedShortExchange{expectRetry: mode != "unsolicited_second_hello", offer: offer}
			start := origin.Add(time.Millisecond)
			switch mode {
			case "different_session":
				s.offer.session = "different"
			case "late_client":
				start = start.Add(time.Second)
			}
			s.finishWrite(start, start, ccsAndHello, nil, first)
			switch mode {
			case "repeated_client_hello", "malformed_server_reply":
				if s.rejected.Load() || s.retrySent.IsZero() || s.replies != 0 || s.encryptedRecords != 0 {
					t.Fatal("the accepted retry was counted as application data")
				}
				if mode == "repeated_client_hello" {
					s.finishWrite(start, start, ccsAndHello, nil, first)
				} else {
					s.observeServerHello([]byte{22, 3, 3, 0, 99, 2}, start, start.Add(time.Millisecond))
				}
			}
			if !s.rejected.Load() {
				t.Fatal("invalid retry sequence admitted")
			}
		})
	}
}

func TestShortExchangeRequiresMatchedInitialServerHello(t *testing.T) {
	body := append([]byte{3, 3}, make([]byte, 32)...)
	body = append(body, 0, 0, 2, 0xc0, 0x2f, 1, 0)
	hello := scopedTestTLSRecord(scopedTestTLSMessage(1, body))
	offer := singleStreamClientHello(hello)
	if offer == nil {
		t.Fatal("invalid client fixture")
	}
	server := func(cipher byte) []byte {
		body := append([]byte{3, 3}, make([]byte, 32)...)
		body = append(body, 0, 0xc0, cipher, 0)
		return scopedTestTLSRecord(scopedTestTLSMessage(2, body))
	}
	for _, test := range []struct {
		name  string
		wire  []byte
		valid bool
	}{
		{"matched", server(0x2f), true},
		{"cipher-not-offered", server(0x30), false},
		{"invalid-header", []byte{22, 3, 3, 0, 2}, false},
		{"alert", []byte{21, 3, 3, 0, 2, 2, 40}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			x := &scopedShortExchange{offer: offer}
			now := time.Now()
			x.observeServerHello(test.wire, now, now.Add(time.Millisecond))
			if x.rejected.Load() == test.valid || x.offer != nil {
				t.Fatal("invalid short-exchange negotiation verdict")
			}
		})
	}
	wire := server(0x2f)
	now := time.Now()
	for split := 1; split < len(wire); split++ {
		x := &scopedShortExchange{offer: offer}
		tmp := append([]byte(nil), wire[:split]...)
		x.observeServerHello(tmp, now, now)
		tmp[0] = 0
		x.observeServerHello(wire[split:], now, now)
		if x.rejected.Load() || x.offer != nil || x.helloPrefix != nil {
			t.Fatalf("legal split at %d rejected or retained", split)
		}
	}
	x := &scopedShortExchange{offer: offer}
	x.observeServerHello(wire[:8], now, now)
	x.finishWrite(now, now, []byte{23, 3, 3, 0, 1, 1}, nil, &routeScopedResponseWaiting{finished: now})
	if !x.rejected.Load() {
		t.Fatal("later ciphertext admitted before a complete ServerHello")
	}

}

// This isolates the partial-window predicate. The native composition suite
// separately exercises trusted ticket issuance and real held-open sockets.
func TestFirstComparisonReplyRequiresOwnedBidirectionalIO(t *testing.T) {
	for _, kind := range []string{"reply", "ordinary", "no timing", "another socket", "another actor", "read failure", "read closed", "up only", "down only"} {
		t.Run(kind, func(t *testing.T) {
			actor := &routeScopedProxy{}
			actor.attemptID.Store(1)
			f := &RouteScopedTCPFlow{actor: actor, quietComparison: true, dialStarted: time.Now()}
			c := &routeScopedTCPConn{actor: actor, flow: f}
			f.responseConn.Store(c)
			c.upload.Store(392)
			c.download.Store(180)
			c.recordResponseWaiting(time.Now())
			switch kind {
			case "ordinary":
				f.quietComparison = false
			case "no timing":
				f.responseWaiting.Store(nil)
			case "another socket":
				f.responseConn.Store(&routeScopedTCPConn{actor: actor, flow: f})
			case "another actor":
				c.actor = &routeScopedProxy{}
			case "read failure":
				c.ioFailure.Store(scopedIOFailed)
			case "read closed":
				c.localReadClosed.Store(true)
			case "up only":
				c.download.Store(0)
			case "down only":
				c.upload.Store(0)
			}
			if got := c.firstComparisonReply(); got != (kind == "reply") {
				t.Fatal("unexpected early progress eligibility", got)
			}
			// A cold challenger has already passed the TLS handoff. It can
			// publish one early window only for the original promoted socket,
			// with both post-handoff byte counters and the timing receipt.
			f.quietComparison = false
			f.measureAfter = 100 * time.Millisecond
			f.preferBlock = true
			actor.helloReceipt = &RouteScopedTLSHelloReceipt{}
			if c.firstComparisonReply() {
				t.Fatal("an ordinary handshake triggered an early window")
			}
			f.reportColdWinner = kind != "ordinary"
			if got := c.firstComparisonReply(); got != (kind == "reply") {
				t.Fatal("unexpected challenger window", got)
			}
		})
	}
}

func TestInitialDataObservationUsesOneRealReadBoundary(t *testing.T) {
	for _, kind := range []string{"reply", "wrong-wrapper", "one-direction", "io-failure", "large-upload", "late", "ordinary-window", "below", "ordinary-only"} {
		t.Run(kind, func(t *testing.T) {
			actor := &routeScopedProxy{}
			actor.attemptID.Store(1)
			now := time.Now()
			f := &RouteScopedTCPFlow{actor: actor, measureAfter: 100 * time.Millisecond, preferBlock: true, dialStarted: now.Add(-230 * time.Millisecond)}
			c := &routeScopedTCPConn{actor: actor, flow: f}
			f.responseConn.Store(c)
			c.upload.Store(392)
			c.download.Store(initialResponseBytes)
			if kind == "late" {
				f.dialStarted = now.Add(-5 * time.Second)
			}
			if kind != "one-direction" {
				c.recordResponseWaiting(f.dialStarted.Add(120 * time.Millisecond))
			}
			if c.firstComparisonReply() {
				t.Fatal("data observation split at the handshake")
			}
			total := uint64(initialResponseBytes)
			switch kind {
			case "wrong-wrapper":
				f.responseConn.Store(&routeScopedTCPConn{actor: actor, flow: f})
			case "io-failure":
				c.ioFailure.Store(scopedIOFailed)
			case "large-upload":
				c.upload.Store(256<<10 + 1)
			case "ordinary-window":
				c.initialDataReported.Store(true)
			case "below":
				total--
			case "ordinary-only":
				f.measureAfter = 0
			}
			c.observeBulkRead(1, total)
			marked := kind == "reply" || kind == "ordinary-window" || kind == "ordinary-only"
			before := c.initialDataElapsed.Load()
			if (before > 0) != marked || c.initialBlockReady() != (kind == "reply") {
				t.Fatal("invalid timestamp or reporting hint", before, c.initialBlockReady())
			}
			c.initialDataReported.Store(true)
			c.observeBulkRead(1, total+2)
			if c.initialDataElapsed.Load() != before || c.initialBlockReady() {
				t.Fatal("later read refreshed a measured window")
			}
		})
	}
}

func TestPayloadBoundaryNeedsDistinctReadsAndOwnedTiming(t *testing.T) {
	for _, kind := range []string{"measured", "below", "burst", "late", "error", "retired", "upload"} {
		t.Run(kind, func(t *testing.T) {
			actor := &routeScopedProxy{}
			actor.attemptID.Store(1)
			f := &RouteScopedTCPFlow{actor: actor, dialStarted: time.Now().Add(-120 * time.Millisecond)}
			if kind == "late" {
				f.dialStarted = time.Now().Add(-5 * time.Second)
			}
			c := &routeScopedTCPConn{actor: actor, flow: f}
			f.responseConn.Store(c)
			c.upload.Store(624)
			c.recordResponseWaiting(f.dialStarted.Add(15 * time.Millisecond))
			if kind != "burst" {
				c.observeBulkRead(1, initialResponseBytes)
			}
			n, total := 1, uint64(payloadResponseBytes)
			switch kind {
			case "below":
				total--
			case "burst":
				n = payloadResponseBytes
			case "error":
				c.ioFailure.Store(scopedIOFailed)
			case "retired":
				f.responseConn.Store(&routeScopedTCPConn{actor: actor, flow: f})
			case "upload":
				c.upload.Store(256<<10 + 1)
			}
			c.observeBulkRead(n, total)
			got := c.payloadElapsed.Load()
			if (got > 0) != (kind == "measured") || got > 0 && got <= c.initialDataElapsed.Load() {
				t.Fatalf("unexpected payload wait %d, first block %d", got, c.initialDataElapsed.Load())
			}
			if kind == "measured" {
				c.observeBulkRead(1, total+1)
				if got != c.payloadElapsed.Load() {
					t.Fatal("a later read changed the first measurement")
				}
			}
		})
	}
}

func TestOpeningDeliveryNeedsExactFinalReadBeforeCutoff(t *testing.T) {
	flow := &RouteScopedTCPFlow{started: time.Now(), openingThrough: 250 * time.Millisecond}
	flow.admitted.Store(true)
	c := &routeScopedTCPConn{flow: flow}
	c.upload.Store(1700)
	c.download.Store(12500)
	c.observeProgress(false, false, 0)
	if c.openingComplete(1700, 12500) {
		t.Fatal("a write alone established delivery")
	}
	c.observeProgress(false, false, 12500)
	if !c.openingComplete(1700, 12500) || c.openingComplete(1732, 12500) || c.openingComplete(1700, 12700) {
		t.Fatal("only the exact read and write totals may survive idle")
	}
	// A reporting window may already have emitted at the 64 KiB boundary.
	c.windowThrough.Store(1)
	c.download.Store(128 << 10)
	c.observeProgress(false, false, 128<<10)
	if !c.openingComplete(1700, 128<<10) || c.openingComplete(1700, 12500) {
		t.Fatal("missing later prompt read")
	}
	flow.openingThrough = time.Nanosecond
	c.download.Store(150 << 10)
	c.observeProgress(false, false, 150<<10)
	if c.openingComplete(1700, 150<<10) || c.openingComplete(1<<32+1700, 128<<10) || c.openingComplete(1700, 1<<32+128<<10) {
		t.Fatal("late or wrapped counters qualified")
	}
	c.ongoingWrites.Store(1)
	if c.openingComplete(1700, 128<<10) {
		t.Fatal("outstanding write qualified")
	}
	c.ongoingWrites.Store(0)
	c.ioFailure.Store(scopedIOFailed)
	if c.openingComplete(1700, 128<<10) {
		t.Fatal("failed transport qualified")
	}
	c.ioFailure.Store(0)
	flow.openingThrough = 0
	if c.openingComplete(1700, 128<<10) {
		t.Fatal("unrequested hint qualified")
	}
}

func TestSmallOpeningNeedsASecondWriteAndReadOnTheSameFlow(t *testing.T) {
	for _, mode := range []string{"two turns", "no write", "same read", "no first write", "another flow", "late tail", "write busy", "failed", "ambiguous", "unmeasured", "tiny closure"} {
		t.Run(mode, func(t *testing.T) {
			start := time.Now()
			actor := &routeScopedProxy{}
			actor.attemptID.Store(1)
			f := &RouteScopedTCPFlow{actor: actor, started: start, dialStarted: start, openingThrough: 250 * time.Millisecond}
			f.admitted.Store(true)
			c := &routeScopedTCPConn{actor: actor, flow: f}
			f.responseConn.Store(c)
			const request, first = 1700, 2900
			if mode != "no first write" {
				c.upload.Store(request)
			}
			if mode == "unmeasured" {
				c.recordResponseWaiting(start)
			} else {
				c.recordReplyStart(start, first)
			}
			c.download.Store(first)
			c.observeProgress(false, false, first)
			if c.promptDelivery(start, request, first) {
				t.Fatal("first read alone vetoed a trial")
			}
			up, down := uint64(2410), uint64(5800)
			switch mode {
			case "no write":
				up = request
			case "same read":
				down = first
			case "another flow":
				f.responseWaiting.Load().conn = &routeScopedTCPConn{}
			case "write busy":
				c.ongoingWrites.Add(1)
			case "failed":
				c.ioFailure.Store(scopedIOFailed)
			case "ambiguous":
				c.quietRejected.Store(true)
			case "late tail":
				f.openingThrough = time.Nanosecond
			}
			c.upload.Store(up)
			c.download.Store(down)
			c.observeProgress(false, false, down)
			if mode == "write busy" {
				c.ongoingWrites.Add(-1)
			}
			if mode == "tiny closure" {
				c.noteOpeningEnd()
				end := start.Add(time.Duration(c.openingEnded.Load()))
				if end.Equal(start) || !c.promptDelivery(end, up, down+24) || c.promptDelivery(end, up, down+down/100+1) {
					t.Fatal("small tail did not respect the confirmed half-close and byte bound")
				}
				down++
			}
			if c.promptDelivery(start.Add(time.Second), up, down) != (mode == "two turns") ||
				c.promptDelivery(start.Add(time.Second), up+1, down) || c.promptDelivery(start.Add(time.Second), up, down+1) {
				t.Fatal("unverified or late bytes changed the prompt exchange verdict")
			}
		})
	}
}

type openingReadErrorConn struct {
	C.Conn
	err error
}

func (c openingReadErrorConn) Read([]byte) (int, error) { return 0, c.err }

func TestOpeningLocalClosePreservesOnlyAnExactPriorExchange(t *testing.T) {
	readClosed := &net.OpError{Op: "read", Net: "tcp", Err: net.ErrClosed}
	for _, tc := range []struct {
		name  string
		local bool
		err   error
		want  bool
	}{
		{"local", true, net.ErrClosed, true},
		{"tcp read", true, readClosed, true},
		{"external", false, readClosed, false},
		{"write failure", true, &net.OpError{Op: "write", Err: net.ErrClosed}, false},
		{"reset", true, syscall.ECONNRESET, false},
		{"timeout", true, os.ErrDeadlineExceeded, false},
		{"mixed", true, errors.Join(net.ErrClosed, syscall.ECONNRESET), false},
		{"previous failure", true, readClosed, false},
		{"later failure", true, readClosed, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start := time.Now()
			actor := &routeScopedProxy{}
			f := &RouteScopedTCPFlow{actor: actor, started: start, dialStarted: start, openingThrough: 250 * time.Millisecond}
			c := &routeScopedTCPConn{actor: actor, flow: f}
			f.admitted.Store(true)
			f.responseConn.Store(c)
			c.responseReadOnce.Store(true)
			c.upload.Store(1953)
			c.recordReplyStart(start.Add(25*time.Millisecond), 5206)
			const up, down = 5766, 5965
			c.upload.Store(up)
			c.download.Store(down)
			c.observeProgress(false, false, down)
			if !c.promptDelivery(start, up, down) {
				t.Fatal("missing opening checkpoint")
			}
			c.localReadClosed.Store(tc.local)
			read := func(cause error) {
				c.Conn = openingReadErrorConn{err: cause}
				if n, err := c.Read(make([]byte, 1)); n != 0 || err != cause {
					t.Fatal("transport result changed")
				}
			}
			if tc.name == "previous failure" {
				read(syscall.ECONNRESET)
			}
			read(tc.err)
			if tc.name == "later failure" {
				read(syscall.ECONNRESET)
			}
			if !c.transferIOFailed() || c.peerEOF.Load() {
				t.Fatal("local interruption became a clean transfer")
			}
			end := start.Add(20 * time.Second)
			if c.promptDelivery(end, up, down) != tc.want || c.promptDelivery(end, up+1, down) || c.promptDelivery(end, up, down+1) {
				t.Fatal("shutdown misclassified the completed exchange")
			}
		})
	}
}

func TestOpeningHalfCloseRequiresMatchingPromptBytesAndBoundedTail(t *testing.T) {
	flow := &RouteScopedTCPFlow{started: time.Now().Add(-5 * time.Second), openingThrough: 250 * time.Millisecond}
	c := &routeScopedTCPConn{flow: flow}
	const up, down = 1350, 32 << 10
	c.upload.Store(up)
	c.download.Store(down)
	c.openingTotals.Store(up<<32 | down)
	if c.promptDelivery(time.Now(), up, down+1) {
		t.Fatal("late reply qualified before half-close")
	}
	c.noteOpeningEnd()
	end := flow.started.Add(time.Duration(c.openingEnded.Load()))
	if end.Equal(flow.started) || !c.promptDelivery(end, up, down+24) ||
		c.promptDelivery(end.Add(responseStartPromptLimit+time.Nanosecond), up, down+1) ||
		c.promptDelivery(end.Add(-time.Nanosecond), up, down+1) || c.promptDelivery(end, up+1, down+1) ||
		c.promptDelivery(end, up, down+down/100+1) || c.promptDelivery(end, up, down-1) {
		t.Fatal("accepted late, large or unwitnessed tail")
	}
	c.ioFailure.Store(scopedIOFailed)
	if c.promptDelivery(end, up, down+24) {
		t.Fatal("I/O error accepted")
	}
	for _, tc := range []struct{ sent, received, early uint64 }{
		{up, 4096, 4096}, {up, down + 1, down}, {up + 1, down, down},
	} {
		q := &routeScopedTCPConn{flow: flow}
		q.upload.Store(tc.sent)
		q.download.Store(tc.received)
		q.openingTotals.Store(up<<32 | tc.early)
		q.noteOpeningEnd()
		if q.openingEnded.Load() != 0 || q.promptDelivery(end, tc.sent, tc.received) {
			t.Fatal("unqualified half-close", tc)
		}
	}
}

// A transport can make bytes visible to its peer before the sender's
// Write returns. Control publication separately from the reply order.
type openingDuplexConn struct {
	C.Conn
	reply           []byte
	arrived, finish chan struct{}
	fail            bool
}

func (d *openingDuplexConn) Write(b []byte) (int, error) {
	close(d.arrived)
	<-d.finish
	if d.fail {
		return len(b) - 1, io.ErrShortWrite
	}
	return len(b), nil
}
func (d *openingDuplexConn) Read(b []byte) (int, error) {
	n := copy(b, d.reply)
	d.reply = d.reply[n:]
	return n, nil
}
func TestScopedRelayTLSAlertArrivesBeforeWriteCompletes(t *testing.T) {
	body := append([]byte{3, 3}, make([]byte, 32)...)
	body = append(body, 0, 0, 2, 0xc0, 0x2f, 1, 0)
	hello := scopedTestTLSRecord(scopedTestTLSMessage(1, body))
	alert := []byte{21, 3, 3, 0, 2, 2, 40}
	for _, tc := range []struct {
		name           string
		request        []byte
		first          int
		fail, excluded bool
	}{
		{"all early", hello, 7, false, true},
		{"prefix early", hello, 3, false, true},
		{"all later", hello, 0, false, true},
		{"plain early", []byte("plain"), 7, false, false},
		{"plain later", []byte("plain"), 0, false, false},
		{"short write", hello, 7, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Now()
			actor := &routeScopedProxy{}
			flow := &RouteScopedTCPFlow{actor: actor, started: now, dialStarted: now}
			wire := &openingDuplexConn{reply: alert, arrived: make(chan struct{}), finish: make(chan struct{}), fail: tc.fail}
			conn := &routeScopedTCPConn{Conn: wire, actor: actor, flow: flow, started: now}
			conn.returnOnce.Do(func() {})
			flow.responseConn.Store(conn)
			flow.admitted.Store(true)
			before := reviews.tcpRelayFatalAlert.Load()
			done := make(chan error, 1)
			go func() { _, err := conn.Write(tc.request); done <- err }()
			<-wire.arrived
			var result [7]byte
			_, err := io.ReadFull(conn, result[:tc.first])
			close(wire.finish)
			if writeErr := <-done; err != nil || (writeErr != nil) != tc.fail {
				t.Fatal(err, writeErr)
			}
			if _, err := io.ReadFull(conn, result[tc.first:]); err != nil || string(result[:]) != string(alert) {
				t.Fatal("reply changed", err)
			}
			if conn.excludeTLSReply() != tc.excluded || (reviews.tcpRelayFatalAlert.Load()-before == 1) != tc.excluded {
				t.Fatal("duplex alert classification", conn.excludeTLSReply(), reviews.tcpRelayFatalAlert.Load()-before)
			}
			if (flow.responseWaiting.Load() != nil) != (tc.first == 0) {
				t.Fatal("timing must require a completed first write, even on a later fragment")
			}
		})
	}
}
