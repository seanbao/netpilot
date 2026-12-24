package tunnel

import (
	"io"
	"testing"
	"time"

	C "github.com/metacubex/mihomo/constant"
)

func TestScopedTLSPrimaryNeedsWrittenDirectPeer(t *testing.T) {
	start := time.Now()
	at := func(ms int) time.Time { return start.Add(time.Duration(ms) * time.Millisecond) }
	for _, mode := range []string{"pending", "slower valid", "not dialed", "dial only", "partial", "failed", "earlier first byte",
		"cleanup write", "retry", "failed reply", "early stop", "replacement", "serial", "different direction", "bad clock", "primary retry"} {
		t.Run(mode, func(t *testing.T) {
			race := &scopedTLSRace{actors: []*routeScopedProxy{
				{execution: &RouteScopedExecution{candidateIdentity: "p", direction: "proxy"}},
				{execution: &RouteScopedExecution{candidateIdentity: "d", direction: "direct"}}}}
			winner := &scopedTLSAttempt{actor: race.actors[0], dialStarted: start, helloSent: true, helloWritten: at(3), response: scopedServerHello{complete: at(40)}}
			peer := &scopedTLSAttempt{actor: race.actors[1], peer: winner, overlappedPeer: true, dialStarted: at(10),
				helloSent: true, helloWritten: at(20), cancelledAt: at(43)}
			switch mode {
			case "slower valid":
				peer.cancelledAt = time.Time{}
				peer.firstDown = at(41)
				peer.verified = true
				peer.response.complete = at(42)
			case "not dialed":
				peer.dialStarted = time.Time{}
			case "dial only":
				peer.helloWritten = time.Time{}
				peer.helloSent = false
			case "partial":
				peer.helloSent = false
			case "failed":
				peer.transportFailed = true
			case "earlier first byte":
				peer.firstDown = at(25)
			case "cleanup write":
				peer.helloWritten = at(42)
			case "retry":
				peer.response.retry = true
			case "failed reply":
				peer.cancelledAt = time.Time{}
			case "early stop":
				peer.cancelledAt = at(35)
			case "replacement":
				peer.replacement = true
			case "serial":
				peer.overlappedPeer = false
			case "different direction":
				peer.actor.execution.direction = "proxy"
			case "bad clock":
				peer.helloWritten = at(9)
			case "primary retry":
				winner.response.retry = true
			}
			got := newScopedTLSHelloReceipt(race, []*scopedTLSAttempt{winner, peer}, winner, at(60))
			if got.BeatWrittenDirect() != (mode == "pending" || mode == "slower valid") ||
				got.PeerWaitLowerBound() != 0 || got.UnansweredLead() != 0 {
				t.Fatal("unexpected evidence", mode, got)
			}
		})
	}
}

func TestScopedTLSPeerWaitExcludesCleanup(t *testing.T) {
	start := time.Now()
	after := func(ms int) time.Time { return start.Add(time.Duration(ms) * time.Millisecond) }
	race := &scopedTLSRace{actors: []*routeScopedProxy{
		{execution: &RouteScopedExecution{candidateIdentity: "original"}},
		{execution: &RouteScopedExecution{candidateIdentity: "standby"}},
	}}
	for _, mode := range []string{"valid", "already stopped", "no cancellation", "alert", "first byte", "failed", "retry", "serial", "clock"} {
		t.Run(mode, func(t *testing.T) {
			original := &scopedTLSAttempt{actor: race.actors[0], dialStarted: start, cancelledAt: after(41)}
			winner := &scopedTLSAttempt{actor: race.actors[1], peer: original, overlappedPeer: true, dialStarted: after(10),
				dialFinished: after(20), helloWritten: after(21), response: scopedServerHello{complete: after(40)}}
			switch mode {
			case "already stopped":
				original.cancelledAt = after(39)
			case "no cancellation":
				original.cancelledAt = time.Time{}
			case "alert":
				original.fatalAlert = true
			case "first byte":
				original.firstDown = after(20)
			case "failed":
				original.transportFailed = true
			case "retry":
				winner.response.retry = true
			case "serial":
				winner.overlappedPeer = false
			case "clock":
				winner.helloWritten = after(42)
			}
			got := newScopedTLSHelloReceipt(race, []*scopedTLSAttempt{original, winner}, winner, after(150))
			if mode == "valid" {
				if got.PeerWaitLowerBound() != 40*time.Millisecond || got.UnansweredLead() != 10*time.Millisecond {
					t.Fatal("peer wait, dial offset or cleanup clock confused", got)
				}
			} else if got.PeerWaitLowerBound() != 0 {
				t.Fatal("invalid silent peer produced a wait", got)
			}
		})
	}
}

func TestScopedTLSPhasesBoundedLongConnection(t *testing.T) {
	before := map[string]int64{}
	AppendSelectionReviewCounts(before)
	actor := &routeScopedProxy{}
	now := time.Now()
	flow := &RouteScopedTCPFlow{actor: actor, dialStarted: now.Add(-5 * time.Second)}
	c := &routeScopedTCPConn{actor: actor, flow: flow}
	flow.responseConn.Store(c)
	offer := &tlsHelloOffer{protocols: map[string]bool{"h2": true}, psks: 1}
	c.beginTLSPhases(offer, 16)
	if c.tlsPhases.Load() != nil {
		t.Fatal("unadmitted observation")
	}
	flow.admitted.Store(true)
	c.beginTLSPhases(offer, 16)
	c.beginTLSPhases(offer, 16)
	c.recordResponseWaiting(flow.dialStarted.Add(20 * time.Millisecond))
	c.recordResponseWaiting(flow.dialStarted.Add(30 * time.Millisecond))
	m := c.tlsPhases.Load()
	m.crossing(c, initialResponseBytes-16, initialResponseBytes-16)
	m.crossing(c, payloadResponseBytes-initialResponseBytes, payloadResponseBytes-16)
	m.followup(c)
	c.ongoingWrites.Store(1)
	m.upload(c)
	c.ongoingWrites.Store(0)
	time.Sleep(time.Millisecond)
	m.followup(c)
	m.followup(c)
	after := map[string]int64{}
	AppendSelectionReviewCounts(after)
	for _, group := range []string{"tcpTLSHtwo", "tcpTLSPSK", "tcpTLSStream"} {
		for _, metric := range []string{"Observed", "First", "Block", "Payload", "LongWait"} {
			if after[group+metric]-before[group+metric] != 1 {
				t.Fatal("missing or repeated phase", group, metric)
			}
		}
		if after[group+"FirstMicros"]-before[group+"FirstMicros"] != 20000 ||
			after[group+"BlockMicros"]-before[group+"BlockMicros"] < 5000000 {
			t.Fatal("wrong dial clock", group)
		}
	}
	if c.initialDataElapsed.Load() != 0 || c.payloadElapsed.Load() != 0 || c.smallBurst.Load() != nil {
		t.Fatal("long-lived diagnostic manufactured a learning sample")
	}
}

type heldTLSWrite struct {
	C.Conn
	entered, release chan struct{}
	n                int
	err              error
}

func (w *heldTLSWrite) Write([]byte) (int, error) {
	close(w.entered)
	<-w.release
	return w.n, w.err
}

func (*heldTLSWrite) Read(b []byte) (int, error) {
	b[0] = 22
	return len(b), nil
}

func TestScopedTLSPhasesSerialWriteAndSingleLargeRead(t *testing.T) {
	body := append([]byte{3, 3}, make([]byte, 32)...)
	body = append(body, 0, 0, 2, 0xc0, 0x2f, 1, 0, 0, 9, 0, 16, 0, 5, 0, 3, 2, 'h', '2')
	hello := scopedTestTLSRecord(scopedTestTLSMessage(1, body))
	for _, tc := range []struct {
		name       string
		writeFirst bool
		n          int
		err        error
		want       int64
	}{
		{"read-before-write-returns", false, len(hello), nil, 1},
		{"write-first", true, len(hello), nil, 1},
		{"short-write", false, len(hello) - 1, nil, 0},
		{"write-error", false, len(hello), io.ErrClosedPipe, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := map[string]int64{}
			AppendSelectionReviewCounts(before)
			wire := &heldTLSWrite{entered: make(chan struct{}), release: make(chan struct{}), n: tc.n, err: tc.err}
			c := &routeScopedTCPConn{Conn: wire, actor: &routeScopedProxy{execution: &RouteScopedExecution{}}}
			now := time.Now()
			c.flow = &RouteScopedTCPFlow{actor: c.actor, started: now, dialStarted: now.Add(-time.Second)}
			c.flow.responseConn.Store(c)
			c.flow.admitted.Store(true)
			done := make(chan struct{})
			go func() {
				defer close(done)
				if n, err := c.Write(hello); n != tc.n || err != tc.err {
					t.Errorf("write result changed: %d %v", n, err)
				}
			}()
			<-wire.entered
			if tc.writeFirst {
				close(wire.release)
				<-done
			}
			b := make([]byte, payloadResponseBytes)
			if n, err := c.Read(b); n != len(b) || err != nil {
				t.Errorf("large read: %d %v", n, err)
			}
			pending := map[string]int64{}
			if !tc.writeFirst {
				AppendSelectionReviewCounts(pending)
				close(wire.release)
				<-done
			}
			if _, err := c.Read(b); err != nil {
				t.Fatal(err)
			}
			after := map[string]int64{}
			AppendSelectionReviewCounts(after)
			for _, group := range []string{"tcpTLSStream", "tcpTLSHtwo"} {
				for _, metric := range []string{"Observed", "First", "Block", "Payload"} {
					key := group + metric
					if !tc.writeFirst && pending[key] != before[key] {
						t.Fatal("unconfirmed write published", key)
					}
					if got := after[key] - before[key]; got != tc.want {
						t.Fatalf("%s = %d, want %d", key, got, tc.want)
					}
				}
				delta := func(key string) int64 { return after[group+key] - before[group+key] }
				if delta("BlockMicros") != delta("PayloadMicros") || delta("FirstMicros") < tc.want*1000000 {
					t.Fatal("inconsistent phase clocks", group)
				}
			}
			if (c.tlsPhases.Load() != nil) != (tc.want == 1) {
				t.Fatal("wrong observer lifetime")
			}
			if (c.flow.responseWaiting.Load() != nil) != tc.writeFirst || (c.initialDataElapsed.Load() != 0) != tc.writeFirst ||
				c.payloadElapsed.Load() != 0 {
				t.Fatal("diagnostics changed formal receipts or byte milestones")
			}
		})
	}
}
