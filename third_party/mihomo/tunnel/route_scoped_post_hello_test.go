package tunnel

import (
	"errors"
	"sync"
	"testing"
	"time"
)

// Construct only the phase state at half-close. A fabricated outcome still
// cannot become a native receipt, even if all the counters are consistent.
func pendingSingleStream() (*routeScopedTCPConn, *scopedShortExchange) {
	start := time.Now().Add(-6 * time.Second)
	actor := new(routeScopedProxy)
	f := &RouteScopedTCPFlow{started: start, dialStarted: start, actor: actor}
	c := &routeScopedTCPConn{flow: f, actor: actor}
	c.upload.Store(520)
	c.download.Store(2400)
	f.responseConn.Store(c)
	f.responseWaiting.Store(&routeScopedResponseWaiting{actor: actor, flow: f, conn: c, started: start, finished: start.Add(100 * time.Millisecond)})
	x := &scopedShortExchange{encryptedRecords: 2, wait: start.Add(300 * time.Millisecond)}
	x.reading.Store(true)
	x.readSince.Store(1 + int64(210*time.Millisecond))
	c.shortExchange.Store(x)
	return c, x
}

func TestPostHelloWaitRequiresContinuousReadAtLocalEnd(t *testing.T) {
	c, _ := pendingSingleStream()
	c.observePostHelloEnd()
	e := c.postHelloEnd.Load()
	if e == nil || e.blocked < 5*time.Second || !e.matches(e.at, 520, 2400) {
		t.Fatal("missing interval")
	}
	if e.matches(e.at.Add(-1), 520, 2400) || e.matches(e.at.Add(time.Second), 520, 2400) || e.matches(e.at, 521, 2400) || e.matches(e.at, 520, 2401) {
		t.Fatal("late close or new I/O reused an interval")
	}
	o := &RouteScopedTCPOutcome{flow: c.flow, actor: c.actor, postHelloWait: e.blocked, postHelloReply: true}
	o.facts.Kind = "transport_closed"
	if _, ok := o.TargetTCPPostHelloWait(); ok || o.TargetTCPPostHelloReply() {
		t.Fatal("unbound outcome gained authority")
	}
	for name, change := range map[string]func(*routeScopedTCPConn, *scopedShortExchange){
		"no single stream":            func(c *routeScopedTCPConn, x *scopedShortExchange) { c.shortExchange.Store(nil) },
		"hello only":                  func(c *routeScopedTCPConn, x *scopedShortExchange) { x.encryptedRecords = 1 },
		"answered":                    func(c *routeScopedTCPConn, x *scopedShortExchange) { x.replies = 1 },
		"alert":                       func(c *routeScopedTCPConn, x *scopedShortExchange) { x.rejected.Store(true) },
		"handshake still in progress": func(c *routeScopedTCPConn, x *scopedShortExchange) { x.offer = &tlsHelloOffer{} },
		"peer EOF":                    func(c *routeScopedTCPConn, x *scopedShortExchange) { c.peerEOF.Store(true) },
		"error":                       func(c *routeScopedTCPConn, x *scopedShortExchange) { c.ioFailure.Store(scopedIOFailed) },
		"read completed":              func(c *routeScopedTCPConn, x *scopedShortExchange) { x.reading.Store(false) },
		"pending write":               func(c *routeScopedTCPConn, x *scopedShortExchange) { x.writing.Store(true) },
		"late reader":                 func(c *routeScopedTCPConn, x *scopedShortExchange) { x.readSince.Store(int64(2 * time.Second)) },
		"too soon":                    func(c *routeScopedTCPConn, x *scopedShortExchange) { x.wait = time.Now().Add(-2 * time.Second) },
		"bulk":                        func(c *routeScopedTCPConn, x *scopedShortExchange) { c.download.Store(1 << 20) },
		"detached": func(c *routeScopedTCPConn, x *scopedShortExchange) {
			c.flow.responseConn.Store(new(routeScopedTCPConn))
		},
	} {
		t.Run(name, func(t *testing.T) {
			c, x := pendingSingleStream()
			change(c, x)
			c.observePostHelloEnd()
			if c.postHelloEnd.Load() != nil {
				t.Fatalf("accepted %s", name)
			}
		})
	}
}

func TestPostHelloTrialResponseRequiresLaterDataAndNeverSuppliesEOF(t *testing.T) {
	for _, n := range []int{24, 127, 1900} {
		c, x := pendingSingleStream()
		start := time.Now().Add(-time.Second)
		c.flow.responseWaiting.Load().started = start
		c.flow.responseWaiting.Load().finished = start.Add(50 * time.Millisecond)
		x.lastUp = start.Add(200 * time.Millisecond)
		x.wait = x.lastUp
		x.finishRead(start.Add(170*time.Millisecond), start.Add(420*time.Millisecond), n, nil, c.flow.responseWaiting.Load())
		if elapsed, ok := c.captureShortExchange(time.Now(), true); elapsed != 0 || ok != (n >= 128) {
			t.Fatal("reply and terminal were confused", n, elapsed, ok)
		}
		if elapsed, ok := c.captureShortExchange(time.Now(), false); elapsed != 0 || ok {
			t.Fatal("ordinary close supplied a trial response", n)
		}
		if _, ok := c.captureShortExchange(start.Add(3*time.Second), true); ok {
			t.Fatal("slow response")
		}
		c.ioFailure.Store(scopedIOFailed)
		if _, ok := c.captureShortExchange(time.Now(), true); ok {
			t.Fatal("failed transfer")
		}
	}
}

func TestPostHelloWithdrawalConcurrentAndOneWay(t *testing.T) {
	c, _ := pendingSingleStream()
	c.observePostHelloEnd()
	e := c.postHelloEnd.Load()
	if e == nil || e.abandoned == nil {
		t.Fatal("no withdrawal channel")
	}
	var work sync.WaitGroup
	for i := 0; i < 24; i++ {
		work.Add(1)
		go func() { defer work.Done(); e.cancel() }()
	}
	work.Wait()
	select {
	case <-e.abandoned:
	default:
		t.Fatal("pending receipt not withdrawn")
	}
	if e.matches(e.at, e.up, e.down) {
		t.Fatal("withdrawn receipt reused")
	}
	c.publishPostHelloEnd(nil)
	if e.window.Load() != 0 {
		t.Fatal("withdrawn receipt published")
	}
}

func TestPostHelloHalfCloseErrorDoesNotCreateAWindow(t *testing.T) {
	c, _ := pendingSingleStream()
	c.observePostHelloEnd()
	e := c.postHelloEnd.Load()
	c.publishPostHelloEnd(errors.New("write side remained open"))
	if e == nil || !e.cancelled.Load() || e.window.Load() != 0 || c.windowSequence != 0 {
		t.Fatal("failed upload FIN reached learning")
	}
	if d, abort := (&RouteScopedTCPOutcome{flow: c.flow, actor: c.actor, postHelloWait: e.blocked, facts: RouteScopedTCPOutcomeFacts{Kind: "transport_progress"}}).TargetTCPPendingPostHello(); d != 0 || abort != nil {
		t.Fatal("unbound pending observation")
	}
}

func TestPostHelloPendingWindowSingleConsumerEvenAfterWithdrawal(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		c, _ := pendingSingleStream()
		c.observePostHelloEnd()
		e := c.postHelloEnd.Load()
		if e == nil || e.pendingWindow() || !e.window.CompareAndSwap(0, postHelloQueued) || !e.pendingWindow() {
			t.Fatal("waiting observation not queued once")
		}
		if cancelled {
			e.cancel()
		}
		var work sync.WaitGroup
		taken := make(chan bool, 16)
		for i := 0; i < cap(taken); i++ {
			work.Add(1)
			go func() {
				defer work.Done()
				taken <- e.takeWindow(e.at, e.up, e.down)
			}()
		}
		work.Wait()
		close(taken)
		count := 0
		for valid := range taken {
			if valid {
				count++
			}
		}
		if (!cancelled && count != 1) || (cancelled && count != 0) || e.pendingWindow() || e.window.CompareAndSwap(0, postHelloQueued) {
			t.Fatal("reissued or replayed observation", count, cancelled)
		}
	}
}
