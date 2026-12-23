package tunnel

import (
	"sync/atomic"
	"time"
)

// An upload half-close can bound a read that was already outstanding after
// the first server flight. Record counts and a monotonic interval only. We
// cannot tell what was in the records or why the client ended the wait.
type scopedPostHelloEnd struct {
	at       time.Time
	up, down uint64
	blocked  time.Duration
	// Only the receive end escapes. It cannot retain a flow or a socket.
	abandoned chan struct{}
	cancelled atomic.Bool
	window    atomic.Uint32
}

func (e *scopedPostHelloEnd) matches(closed time.Time, up, down uint64) bool {
	return e.unchanged(up, down) && !closed.Before(e.at) && closed.Sub(e.at) <= responseStartPromptLimit
}

func (e *scopedPostHelloEnd) unchanged(up, down uint64) bool {
	return !e.cancelled.Load() && up == e.up && down == e.down
}

// Keep a short, revocable sample for closely spaced independent retries.
// Include one prompt read scheduling interval beyond the two-second
// comparison horizon. A single such sample cannot move a request.
const postHelloWatchMin = 2*time.Second + responseStartPromptLimit

// Only the existing single-stream observer can establish this phase. In
// particular, an idle open connection, the handshake by itself, multiplexed
// traffic and a long delay before starting the read cannot produce a sample.
func (c *routeScopedTCPConn) observePostHelloEnd() {
	x := c.shortExchange.Load()
	if x == nil || !x.reading.Load() || !c.ownsCommittedStream() || time.Since(c.flow.started) < postHelloWatchMin || c.localReadClosed.Load() || c.peerEOF.Load() ||
		c.transferIOFailed() || c.ongoingWrites.Load() != 0 || !x.mu.TryLock() {
		return
	}
	defer x.mu.Unlock()
	first := c.flow.responseWaiting.Load()
	read := x.readSince.Load()
	if first == nil || first.conn != c || first.flow != c.flow || x.rejected.Load() || !x.reading.Load() ||
		x.writing.Load() || x.eof || x.offer != nil || x.expectRetry || !x.retrySent.IsZero() ||
		read <= 0 || x.encryptedRecords < 2 || x.replies != 0 || x.wait.IsZero() || x.wait.Before(first.finished) {
		return
	}
	began := c.flow.started.Add(time.Duration(read - 1))
	if began.Sub(x.wait) > responseStartPromptLimit {
		return
	}
	if began.Before(x.wait) {
		began = x.wait
	}
	now := time.Now()
	blocked := now.Sub(began)
	up, down := c.upload.Load(), c.download.Load()
	if blocked < postHelloWatchMin || blocked > 15*time.Second || up == 0 || up > 4096 || down == 0 || down > 16<<10 {
		return
	}
	c.postHelloEnd.CompareAndSwap(nil, &scopedPostHelloEnd{at: now, up: up, down: down, blocked: blocked, abandoned: make(chan struct{})})
}

func (e *scopedPostHelloEnd) cancel() {
	if e != nil && e.abandoned != nil && e.cancelled.CompareAndSwap(false, true) {
		close(e.abandoned)
	}
}

// A TLS close notification can publish ordinary byte progress immediately
// before the upload FIN. This independent, single-use notification may
// bypass the one-second sample interval, never admission or cancellation.
const (
	postHelloQueued uint32 = iota + 1
	postHelloTaken
)

func (e *scopedPostHelloEnd) pendingWindow() bool {
	return e != nil && e.window.Load() == postHelloQueued
}

// The current window owner consumes a queued request exactly once, even
// if intervening I/O withdrew it. Never start an extra worker or retry it.
func (e *scopedPostHelloEnd) takeWindow(now time.Time, up, down uint64) bool {
	return e != nil && e.window.CompareAndSwap(postHelloQueued, postHelloTaken) && e.matches(now, up, down)
}

// A peer can keep sending long after the local FIN. Publish one
// nonterminal window after this observed wait. Retain the original
// counters. Never cut short the application stream.
func (c *routeScopedTCPConn) publishPostHelloEnd(err error) {
	e := c.postHelloEnd.Load()
	if e == nil {
		return
	}
	if err != nil || c.transferIOFailed() {
		e.cancel()
		return
	}
	if !c.localReadClosed.Load() && !c.peerEOF.Load() && e.matches(time.Now(), c.upload.Load(), c.download.Load()) && e.window.CompareAndSwap(0, postHelloQueued) {
		c.observeProgress(false, false, 0)
	}
}

// PostHelloWaitWindow is immutable even after the wait has been
// withdrawn. A FIN must never turn the same bytes into a second positive
// availability observation, a speed sample or a terminal.
func (o *RouteScopedTCPOutcome) PostHelloWaitWindow() bool {
	return o != nil && o.facts.Kind == "transport_progress" && o.postHelloWait > 0
}

// TargetTCPPendingPostHello ties a provisional wait to precisely the progress
// observed at FIN. An earlier window can never acquire this observation.
// A subsequent byte or error withdraws it even if the worker is still busy.
func (o *RouteScopedTCPOutcome) TargetTCPPendingPostHello() (time.Duration, <-chan struct{}) {
	if !o.PostHelloWaitWindow() || o.flow == nil ||
		o.facts.CloseFailed || o.flow.terminal.Load() != nil || o.flow.closedAtMonotonic.Load() != nil {
		return 0, nil
	}
	if _, _, _, ok := o.ResponseStartWaiting(); !ok {
		return 0, nil
	}
	first := o.flow.responseWaiting.Load()
	if first == nil || first.conn == nil {
		return 0, nil
	}
	e := first.conn.postHelloEnd.Load()
	if e == nil || e.window.Load() != postHelloTaken || e.blocked != o.postHelloWait ||
		!e.matches(time.Unix(0, o.facts.ObservedUnixNS), o.facts.UploadBytes, o.facts.DownloadBytes) ||
		!e.unchanged(first.conn.upload.Load(), first.conn.download.Load()) || first.conn.transferIOFailed() {
		return 0, nil
	}
	return e.blocked, e.abandoned
}

// A later byte in either direction invalidates this optional observation.
// No timer or extra network I/O is introduced.
func (o *RouteScopedTCPOutcome) TargetTCPPostHelloWait() (time.Duration, bool) {
	if o == nil || o.postHelloWait <= 0 || o.facts.Kind != "transport_closed" || o.facts.CloseFailed ||
		o.flow == nil || o.flow.terminal.Load() != o || o.shortExchangeElapsed != 0 {
		return 0, false
	}
	_, _, _, ok := o.ResponseStartWaiting()
	return o.postHelloWait, ok
}

func (o *RouteScopedTCPOutcome) TargetTCPPostHelloReply() bool {
	if o == nil || !o.postHelloReply || o.facts.Kind != "transport_closed" || o.facts.CloseFailed ||
		o.flow == nil || o.flow.terminal.Load() != o || o.postHelloWait != 0 {
		return false
	}
	_, _, _, ok := o.ResponseStartWaiting()
	return ok
}
