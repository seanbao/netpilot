package tunnel

import (
	"context"
	"errors"
	"io"
	"sync"
	"syscall"
	"time"

	N "github.com/metacubex/mihomo/common/net"
	tlsC "github.com/metacubex/mihomo/component/tls"
	C "github.com/metacubex/mihomo/constant"
)

type scopedTLSRace struct {
	actors  []*routeScopedProxy
	stagger time.Duration
	current func(context.Context) bool
}

type scopedTLSAttemptKey struct{}

var errScopedTLSHelloTransport = errors.New("scoped TLS hello stream failed")

type scopedTLSAttempt struct {
	peer        *scopedTLSAttempt // the earlier candidate in the other slot, or the last failed candidate
	replacement bool              // one of the first two transport failures already released a slot
	actor       *routeScopedProxy
	metadata    *C.Metadata
	current     func(context.Context) bool
	cancel      context.CancelFunc
	dialing     chan struct{}
	done        chan struct{}

	// Cancellation may win before DialContext actually returns a socket.
	mu                sync.Mutex
	stopped, finished bool
	transportFailed   bool
	conn              C.Conn
	closeErr          error

	dialStarted, dialFinished, helloWritten time.Time
	overlappedPeer                          bool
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
// peer because a different, confirmed transport failure released its slot.
func (a *scopedTLSAttempt) beginDial(ctx context.Context) bool {
	if a.peer != nil {
		a.peer.mu.Lock()
		defer a.peer.mu.Unlock()
		if a.peer.finished && !a.peer.transportFailed && (!a.replacement || len(a.peer.response.wire) != 0) {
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
	if err != nil {
		return err
	}
	if n != len(hello.wire) {
		return io.ErrShortWrite
	}
	return nil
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
	socket, err := a.actor.openTCPLeaf(dialCtx, a.metadata, a)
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
	a.response, err = readScopedServerHello(socket, &hello.offer)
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
	a := &scopedTLSAttempt{peer: peer, replacement: index == 2, actor: actor, current: r.current, cancel: cancel,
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
		if err == nil {
			err = a.exchange(ctx, hello)
		}
		a.mu.Lock()
		a.transportFailed = !a.stopped && parent.Err() == nil && err != nil && !a.dialStarted.IsZero() && !errors.Is(err, C.ErrTransferPathChanged) &&
			!errors.Is(err, errScopedTLSHello) && !errors.Is(err, context.Canceled)
		failed := a.transportFailed
		hadStream := a.conn != nil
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
			if hadStream && (errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
				errors.Is(err, io.ErrClosedPipe) || errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE)) {
				failure = errors.Join(errScopedTLSHelloTransport, err)
			}
			actor.observeTCPOutcome(a.metadata, a.dialStarted, "adapter_error", failure, 0, 0, false)
		}
		results <- scopedTLSResult{a, err}
	}()
	return a
}

type scopedTLSHandoff struct {
	conn             C.Conn
	metadata         *C.Metadata
	actor            *routeScopedProxy
	upload, download int
}

// The stagger admits the second actor while the primary is pending. A
// transport failure releases its slot only after its worker and socket close.
func (r *scopedTLSRace) run(parent context.Context, m *C.Metadata, inbound *N.BufferedConn, hello *sealedClientHello) *scopedTLSHandoff {
	ctx, cancel := context.WithTimeout(parent, RouteScopedTCPOverallBudget)
	defer cancel()
	results := make(chan scopedTLSResult, len(r.actors))
	var attempts []*scopedTLSAttempt
	pending := 0
	startNext := func(peer *scopedTLSAttempt) {
		if len(attempts) < len(r.actors) && ctx.Err() == nil {
			a := r.start(ctx, len(attempts), peer, m, hello, results)
			attempts = append(attempts, a)
			pending++
		}
	}
	startNext(nil)
	var winner, retry *scopedTLSAttempt
	timer := time.NewTimer(r.stagger)
	defer timer.Stop()
	for pending > 0 && winner == nil && ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case <-timer.C:
			if len(attempts) == 1 {
				startNext(attempts[0])
			}
		case result := <-results:
			pending--
			if result.err != nil {
				if result.attempt.stopAndJoin() != nil {
					cancel()
				} else if result.attempt.transportFailed && retry == nil {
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
			if result.attempt.response.retry {
				if retry == nil {
					retry = result.attempt
				}
			} else {
				winner = result.attempt
			}
		}
	}
	if winner == nil {
		winner = retry
	}
	for _, a := range attempts {
		if a != winner && a.stopAndJoin() != nil {
			cancel()
		}
	}
	if winner == nil || ctx.Err() != nil {
		winner.stopAndJoin()
		return nil
	}
	ack := time.Now()
	<-winner.done
	if !winner.authorized(ctx) || winner.conn.SetDeadline(time.Time{}) != nil {
		winner.stopAndJoin()
		return nil
	}
	receipt := newScopedTLSHelloReceipt(r, attempts, winner, ack)
	discarded, err := inbound.Discard(len(hello.wire))
	if err != nil || discarded != len(hello.wire) {
		winner.stopAndJoin()
		return nil
	}
	deadline, _ := ctx.Deadline()
	if inbound.SetWriteDeadline(deadline) != nil || !winner.authorized(ctx) {
		winner.stopAndJoin()
		return nil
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
		return nil
	}
	conn := winner.actor.promoteTCPLeaf(winner.metadata, winner.conn, winner.dialStarted)
	if observer, ok := winner.actor.execution.permit.(interface {
		ObserveRouteScopedTLSHello(*RouteScopedTLSHelloReceipt)
	}); ok {
		observer.ObserveRouteScopedTLSHello(receipt)
	}
	return &scopedTLSHandoff{conn, winner.metadata, winner.actor, discarded, n}
}
