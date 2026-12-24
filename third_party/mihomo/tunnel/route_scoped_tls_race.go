package tunnel

import (
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	N "github.com/metacubex/mihomo/common/net"
	tlsC "github.com/metacubex/mihomo/component/tls"
	C "github.com/metacubex/mihomo/constant"
)

type scopedTLSRace struct {
	connectOnly bool
	actors      []*routeScopedProxy
	stagger     time.Duration
	current     func(context.Context) bool
}

type scopedTLSAttemptKey struct{}

var errScopedPlainUnverified = errors.New("ordinary TCP setup receipt unavailable")

var errScopedTLSHelloTransport = errors.New("scoped TLS hello stream failed")

type scopedTLSAttempt struct {
	hysteriaStarted    atomic.Bool
	hysteriaReady      bool
	connectOnly, ready bool
	peer               *scopedTLSAttempt // the earlier candidate in the other slot, or the last failed candidate
	replacement        bool              // an earlier failed exchange already released a slot
	actor              *routeScopedProxy
	metadata           *C.Metadata
	current            func(context.Context) bool
	cancel             context.CancelFunc
	dialing            chan struct{}
	done               chan struct{}

	// Cancellation may win before DialContext actually returns a socket.
	mu                sync.Mutex
	stopped, finished bool
	verified          bool
	transportFailed   bool
	fatalAlert        bool
	conn              C.Conn
	closeErr          error

	dialStarted, dialFinished, helloWritten time.Time
	firstDown                               time.Time
	cancelledAt                             time.Time // coordinator stopped an exchange that was still pending
	overlappedPeer, helloSent               bool
	overlapBytes                            int
	response                                scopedServerHello
}

func (p *routeScopedProxy) IsScopedTLSHelloAttempt(ctx context.Context, m *C.Metadata) bool {
	a, _ := ctx.Value(scopedTLSAttemptKey{}).(*scopedTLSAttempt)
	return a != nil && a.actor == p && a.metadata == m
}

func (a *scopedTLSAttempt) authorized(ctx context.Context) bool {
	return ctx.Err() == nil && a.current(ctx) && a.actor.allocationCurrent(ctx, a.metadata) && ctx.Err() == nil
}

// A scheduled worker may reach the dial after its peer has finished.
// A completed hello (including HRR) wins before another dial starts. A
// replacement may still proceed past an invalid reply from its surviving
// peer because another failed exchange released its slot.
func (a *scopedTLSAttempt) beginDial(ctx context.Context) bool {
	if a.peer != nil {
		a.peer.mu.Lock()
		defer a.peer.mu.Unlock()
		if a.peer.finished && !a.peer.canFallback() && (!a.replacement || len(a.peer.response.wire) != 0) {
			return false
		}
	}
	if ctx.Err() != nil {
		return false
	}
	a.dialStarted = time.Now()
	a.overlappedPeer = a.peer != nil && !a.peer.finished
	close(a.dialing)
	return true
}

// A peer's fatal alert permits the next attempt without claiming a transport failure.
func (a *scopedTLSAttempt) canFallback() bool { return a.transportFailed || a.fatalAlert }

func (a *scopedTLSAttempt) retain(c C.Conn) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.conn = c
}

func (a *scopedTLSAttempt) armDeadline(deadline time.Time) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.stopped {
		return context.Canceled
	}
	return a.conn.SetDeadline(deadline)
}

// An active lazy codec may still own its read or write buffer. Interrupt the
// stream now and let the worker finish the close when it leaves exchange.
func (a *scopedTLSAttempt) closeLocked() {
	if a.conn == nil {
		return
	}
	if !a.finished {
		_ = a.conn.SetDeadline(time.Now())
		return
	}
	a.closeErr = a.conn.Close()
	a.conn = nil
}

func (a *scopedTLSAttempt) stopAndJoin() error {
	if a == nil {
		return nil
	}
	a.mu.Lock()
	if !a.connectOnly && !a.finished && !a.stopped {
		a.cancelledAt = time.Now()
	}
	a.cancel()
	a.stopped = true
	a.closeLocked()
	a.mu.Unlock()
	<-a.done
	return a.closeErr
}

// The only pre-winner outbound write. There is no retry, even on a short write.
func writeSealedClientHello(ctx context.Context, a *scopedTLSAttempt, socket C.Conn, hello *sealedClientHello) error {
	if !a.authorized(ctx) {
		return C.ErrScopedExecutionRevoked
	}
	n, err := socket.Write([]byte(hello.wire))
	a.helloWritten = time.Now()
	if a.overlappedPeer && n > 0 {
		a.overlapBytes = n
		reviews.tcpHelloOverlapWrites.Add(1)
		reviews.tcpHelloOverlapBytes.Add(int64(n))
	}
	if err != nil {
		return err
	}
	if n != len(hello.wire) {
		return io.ErrShortWrite
	}
	return nil
}

// Called only by this attempt's worker after it wrote the complete ClientHello.
// Preserve the first positive read even when the ServerHello is fragmented.
func (a *scopedTLSAttempt) Read(b []byte) (int, error) {
	n, err := a.conn.Read(b)
	if n > 0 && a.firstDown.IsZero() {
		a.firstDown = time.Now()
	}
	return n, err
}

func (a *scopedTLSAttempt) exchange(ctx context.Context, hello *sealedClientHello) error {
	if !a.authorized(ctx) {
		return C.ErrScopedExecutionRevoked
	}
	// Connecting the proxy (including its own TLS handshake) and awaiting the
	// target's ServerHello are distinct exchanges. Both share the original
	// race deadline, but progress at the proxy must leave time for the target.
	// The two authorized dials overlap. The serial per-candidate slice would
	// cut off a healthy peer even after the other path refused or timed out.
	// Keep a bounded stage and the shared six-second transaction deadline.
	const stageBudget = RouteScopedTCPOverallBudget - RouteScopedTCPAttemptBudget
	dialCtx, finishDial := context.WithTimeoutCause(ctx, stageBudget, errRouteScopedTCPAttemptBudget)
	leaf := scopedTCPLeafAttempt{parent: ctx}
	socket, err := leaf.dial(dialCtx, a.actor, a.metadata, a)
	finishDial()
	if err != nil {
		return err
	}
	ctx, finishHello := context.WithTimeout(ctx, stageBudget)
	defer finishHello()
	deadline, _ := ctx.Deadline()
	if err = a.armDeadline(deadline); err != nil {
		return err
	}
	if err = writeSealedClientHello(ctx, a, socket, hello); err != nil {
		return err
	}
	a.helloSent = true
	a.response, err = readScopedServerHello(a, &hello.offer)
	if err != nil {
		return err
	}
	if !a.response.complete.Before(deadline) || ctx.Err() != nil {
		return context.DeadlineExceeded
	}
	return nil
}

type scopedTLSResult struct {
	attempt *scopedTLSAttempt
	err     error
}

func (r *scopedTLSRace) start(parent context.Context, index int, peer *scopedTLSAttempt, m *C.Metadata, hello *sealedClientHello, results chan<- scopedTLSResult) *scopedTLSAttempt {
	ctx, cancel := context.WithCancel(tlsC.WithoutRealityFallback(parent))
	actor := r.actors[index]
	a := &scopedTLSAttempt{connectOnly: r.connectOnly, peer: peer, replacement: index == 2, actor: actor, current: r.current, cancel: cancel,
		dialing: make(chan struct{}), done: make(chan struct{})}
	a.metadata = m.Clone()
	a.metadata.RouteScopedExecution = actor
	go func() {
		defer close(a.done)
		defer cancel()
		// A failure can free a slot while the other worker is still checking
		// its permit. Keep actual dial admission in order, then validate this
		// worker's own authority against the remaining transaction deadline.
		if peer != nil {
			select {
			case <-peer.dialing:
			case <-peer.done:
			case <-ctx.Done():
			}
		}
		var err error
		a.metadata, err = routeScopedFixedDialMetadata(actor, a.metadata)
		if err == nil && a.connectOnly {
			err = a.connect(ctx)
		} else if err == nil {
			err = a.exchange(ctx, hello)
		}
		ended := time.Now()
		a.mu.Lock()
		if !a.cancelledAt.IsZero() && (ended.Before(a.cancelledAt) || err == nil || parent.Err() != nil ||
			errors.Is(err, C.ErrTransferPathChanged) || errors.Is(err, C.ErrScopedExecutionRevoked)) {
			a.cancelledAt = time.Time{}
		}
		failedExchange := !a.stopped && parent.Err() == nil && err != nil && !a.dialStarted.IsZero() &&
			!errors.Is(err, C.ErrTransferPathChanged) && !errors.Is(err, C.ErrScopedExecutionRevoked) && !errors.Is(err, context.Canceled)
		a.fatalAlert = failedExchange && errors.Is(err, errScopedTLSFatalAlert)
		a.transportFailed = failedExchange && !errors.Is(err, errScopedPlainUnverified) && !a.fatalAlert && !errors.Is(err, errScopedTLSHello)
		if !a.connectOnly {
			switch index {
			case 0:
				reviews.tcpHelloPrimary.record(a, err, parent.Err() != nil)
			case 1:
				reviews.tcpHelloStandby.record(a, err, parent.Err() != nil)
			}
		}
		failed := a.transportFailed
		hadStream := a.conn != nil
		a.verified = err == nil && !a.stopped
		a.finished = true
		if a.stopped {
			a.closeLocked()
		}
		a.mu.Unlock()
		if failed && a.authorized(parent) {
			// A peer ending this exact pre-business stream is conclusive even
			// if DialContext already returned a lazy socket. A losing hedge
			// interrupted by the coordinator never reaches this observer.
			failure := err
			if !a.connectOnly && hadStream && (errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
				errors.Is(err, io.ErrClosedPipe) || errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE)) {
				failure = errors.Join(errScopedTLSHelloTransport, err)
			}
			actor.observeTCPOutcome(a.metadata, a.dialStarted, "adapter_error", failure, 0, 0, false)
		}
		results <- scopedTLSResult{a, err}
	}()
	return a
}

// A worker can be descheduled between validating the response and notifying
// the coordinator. Use the actual completion times of already verified
// responses, never the order of goroutine delivery. Don't wait for another
// network reply. Cancellation, joining and the winner's final admission
// still happen before the first byte is handed back to the client.
func earliestVerifiedHello(first *scopedTLSAttempt, attempts []*scopedTLSAttempt) *scopedTLSAttempt {
	best := first
	for _, a := range attempts {
		if a == first {
			continue
		}
		a.mu.Lock()
		if a.verified && !a.stopped && a.connectOnly == first.connectOnly {
			// An original lazy transport whose setup already returned must
			// not be displaced by a later proof just because notification
			// was descheduled. It is never credited as a verified win.
			if a.connectOnly && (a.ready || a.peer == nil) && a.dialFinished.Before(best.dialFinished) ||
				!a.connectOnly && a.response.complete.Before(best.response.complete) {
				best = a
			}
		}
		a.mu.Unlock()
	}
	return best
}

type scopedTLSHandoff struct {
	primaryOnly      bool
	conn             C.Conn
	metadata         *C.Metadata
	actor            *routeScopedProxy
	upload, download int
}

// The count returned without a winner advances the serial sequence only after
// the entire raced prefix failed and closed before any client-facing write.
func (r *scopedTLSRace) run(parent context.Context, m *C.Metadata, inbound *N.BufferedConn, hello *sealedClientHello) (handoff *scopedTLSHandoff, exhausted int) {
	if r.connectOnly && (len(r.actors) != 2 || inbound != nil || hello != nil) ||
		!r.connectOnly && (hello == nil || inbound == nil) {
		return nil, 0
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	results := make(chan scopedTLSResult, len(r.actors))
	var attempts []*scopedTLSAttempt
	var opportunity <-chan struct{}
	pending, failed := 0, 0
	startNext := func(peer *scopedTLSAttempt) {
		if len(attempts) < len(r.actors) && ctx.Err() == nil {
			// Once the standby is starting, leave the two notification
			// slots to other followers that still have an outstanding timer.
			opportunity = nil
			a := r.start(ctx, len(attempts), peer, m, hello, results)
			attempts = append(attempts, a)
			pending++
		}
	}
	// Inspect one proposal for the already-admitted opening. The control
	// keeps the sealed timer. Neither arm can schedule a second race.
	delay := r.stagger
	var comparison *siblingRaceTotals
	if !r.connectOnly {
		delay, comparison = r.openingTimer()
	}
	started := time.Now()
	startNext(nil)
	if len(attempts) == 0 {
		return nil, 0
	}
	if !r.connectOnly && r.stagger == scopedTLSOpeningDelay {
		reviews.tcpHelloOpening.Add(1)
	}
	var winner *scopedTLSAttempt
	if t, ok := r.actors[0].selectionTicket.(interface{ OpeningTLSOpportunity() <-chan struct{} }); ok && !r.connectOnly && isRouteScopedCoreTicket(r.actors[0].selectionTicket) {
		opportunity = t.OpeningTLSOpportunity()
	}
	if comparison != nil {
		defer func() { comparison.record(attempts, handoff, len(hello.wire), time.Since(started)) }()
	}
	if r.connectOnly {
		// Do not count time spent in the initial authority checks
		// against the primary's ordinary connection opportunity.
		select {
		case <-attempts[0].dialing:
		case <-attempts[0].done:
		case <-ctx.Done():
		}
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	for pending > 0 && winner == nil && ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case <-opportunity:
			// Keep the same validated pair, one timer and the original deadline.
			// A sibling can only bring this timer forward to the opening floor.
			opportunity = nil
			if elapsed := time.Since(started); len(attempts) == 1 && elapsed < r.stagger && r.stagger > scopedTLSOpeningDelay {
				timer.Reset(scopedTLSOpeningDelay - elapsed)
				reviews.tcpHelloFollowup.Add(1)
			}
		case <-timer.C:
			if len(attempts) == 1 {
				startNext(attempts[0])
			}
		case result := <-results:
			pending--
			if result.err != nil {
				if result.attempt.stopAndJoin() != nil {
					cancel()
				} else if result.attempt.canFallback() {
					failed++
					// An early primary refusal admits the second immediately.
					// The freed slot can then race the third against it.
					if len(attempts) == 1 {
						startNext(result.attempt)
					}
					if len(attempts) == 2 {
						peer := attempts[0]
						if result.attempt == peer {
							peer = attempts[1]
						}
						startNext(peer)
					}
				}
				continue
			}
			// A validated HelloRetryRequest also selects a usable connection.
			// Its origin cannot progress until the client sends its next hello.
			winner = earliestVerifiedHello(result.attempt, attempts)
		}
	}
	for _, a := range attempts {
		if a != winner && a.stopAndJoin() != nil {
			cancel()
		}
	}
	if !r.connectOnly && len(attempts) == 1 {
		reviews.tcpHelloStandby.idle.Add(1)
	}
	if winner == nil || ctx.Err() != nil {
		winner.stopAndJoin()
		// The untouched serial tail gets the same deadline, after every
		// raced peer has failed and its worker and socket have been joined.
		if ctx.Err() == nil && failed == len(r.actors) && r.current(ctx) {
			return nil, failed
		}
		return nil, 0
	}
	ack := time.Now()
	<-winner.done
	if !winner.authorized(ctx) || winner.conn.SetDeadline(time.Time{}) != nil {
		winner.stopAndJoin()
		return nil, 0
	}
	if r.connectOnly {
		return r.promoteReady(winner, attempts), 0
	}
	receipt := newScopedTLSHelloReceipt(r, attempts, winner, ack)
	discarded, err := inbound.Discard(len(hello.wire))
	if err != nil || discarded != len(hello.wire) {
		winner.stopAndJoin()
		return nil, 0
	}
	deadline, _ := ctx.Deadline()
	if inbound.SetWriteDeadline(deadline) != nil || !winner.authorized(ctx) {
		winner.stopAndJoin()
		return nil, 0
	}
	// Commit the sole remaining socket before publishing even an HRR.
	// Transfer windows begin after this first client-facing write returns.
	winner.actor.helloReceipt = receipt
	winner.metadata.RoutePlanHedged = receipt.Hedged()
	winner.metadata.RoutePlanWinnerAdapter = winner.actor.branch[len(winner.actor.branch)-1].Name()
	winner.metadata.RoutePlanApplied = !winner.actor.execution.original
	n, err := inbound.Write(winner.response.wire)
	if err != nil || n != len(winner.response.wire) || inbound.SetWriteDeadline(time.Time{}) != nil || !winner.authorized(ctx) {
		winner.stopAndJoin()
		return nil, 0
	}
	if len(attempts) == 2 && winner == attempts[1] && receipt.Hedged() && !receipt.retry && ctx.Err() == nil {
		if t, ok := winner.actor.selectionTicket.(interface{ NoteOpeningChallenger(string) }); ok && isRouteScopedCoreTicket(winner.actor.selectionTicket) {
			t.NoteOpeningChallenger(receipt.WinnerIdentity())
		}
	}
	conn := winner.actor.promoteTCPLeaf(winner.metadata, winner.conn, winner.dialStarted)
	// Only the committed stream can publish timing. Losers, alerts and
	// failed client handoffs have no promoted flow or response-start sample.
	if conn.flow != nil && !winner.firstDown.Before(winner.helloWritten) {
		if !winner.response.retry {
			conn.beginTLSPhases(&hello.offer, len(winner.response.wire))
			if receipt.PeerWaitLowerBound() > 0 && conn.canCountTLSPhases() {
				reviews.tlsPeerBound.add(receipt.PeerWaitLowerBound())
			}
		}
		conn.recordResponseWaiting(winner.firstDown)
		// The same observation as serial TLS, after the sole live path
		// has already been selected. A losing hello can never count.
		if !winner.response.retry && smallBurstOffer(&hello.offer) && smallBurstTLS13(winner.response.wire) {
			conn.smallBurst.Store(&scopedSmallBurst{h2: hello.offer.protocols["h2"]})
		}
		if singleStreamTLSOffer(hello.offer) {
			x := new(scopedShortExchange)
			if winner.response.retry {
				offer := hello.offer
				x.offer = &offer
				x.expectRetry = true
			}
			conn.shortExchange.Store(x)
		}
	}
	if observer, ok := winner.actor.execution.permit.(interface {
		ObserveRouteScopedTLSHello(*RouteScopedTLSHelloReceipt)
	}); ok {
		observer.ObserveRouteScopedTLSHello(receipt)
	}
	primaryOnly := winner == attempts[0] && (len(attempts) == 1 || attempts[1].dialStarted.IsZero())
	return &scopedTLSHandoff{conn: conn, metadata: winner.metadata, actor: winner.actor, upload: discarded, download: n, primaryOnly: primaryOnly}, 0
}

// Called by the worker while publishing its terminal state. Keep
// HRR, invalid hellos and alerts distinct from a measured ServerHello.
func (r *helloAttemptTotals) record(a *scopedTLSAttempt, err error, parentCancelled bool) {
	switch {
	case a.dialStarted.IsZero():
		r.idle.Add(1)
	case err == nil && !a.response.retry:
		r.valid.Add(1)
	case a.transportFailed:
		r.failed.Add(1)
	case a.stopped || parentCancelled || errors.Is(err, context.Canceled) || errors.Is(err, C.ErrScopedExecutionRevoked):
		r.cancelled.Add(1)
	default:
		r.other.Add(1)
	}
}
