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
	actors  [2]*routeScopedProxy
	stagger time.Duration
	current func(context.Context) bool
}

type scopedTLSAttemptKey struct{}

var errScopedTLSHelloTransport = errors.New("scoped TLS hello stream failed")

type scopedTLSAttempt struct {
	primary  *scopedTLSAttempt // secondary only, to order its actual dial against primary completion
	actor    *routeScopedProxy
	metadata *C.Metadata
	current  func(context.Context) bool
	cancel   context.CancelFunc
	done     chan struct{}

	// Cancellation may win before DialContext actually returns a socket.
	mu                sync.Mutex
	stopped, finished bool
	transportFailed   bool
	conn              C.Conn
	closeErr          error

	dialStarted, dialFinished, helloWritten time.Time
	overlappedPrimary                       bool
	response                                scopedServerHello
}

func (p *routeScopedProxy) IsScopedTLSHelloAttempt(ctx context.Context, m *C.Metadata) bool {
	a, _ := ctx.Value(scopedTLSAttemptKey{}).(*scopedTLSAttempt)
	return a != nil && a.actor == p && a.metadata == m
}

func (a *scopedTLSAttempt) authorized(ctx context.Context) bool {
	return ctx.Err() == nil && a.current(ctx) && a.actor.allocationCurrent(ctx, a.metadata) && ctx.Err() == nil
}

// A scheduled worker may reach the dial after the primary has finished.
// Only a transport failure permits that fallback, and only overlap earns a hedge.
func (a *scopedTLSAttempt) beginDial(ctx context.Context) bool {
	if a.primary != nil {
		a.primary.mu.Lock()
		defer a.primary.mu.Unlock()
		if a.primary.finished && !a.primary.transportFailed {
			return false
		}
	}
	if ctx.Err() != nil {
		return false
	}
	a.dialStarted = time.Now()
	a.overlappedPrimary = a.primary != nil && !a.primary.finished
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

func (r *scopedTLSRace) start(parent context.Context, actor *routeScopedProxy, primary *scopedTLSAttempt, m *C.Metadata, hello *sealedClientHello, results chan<- scopedTLSResult) *scopedTLSAttempt {
	ctx, cancel := context.WithCancel(tlsC.WithoutRealityFallback(parent))
	a := &scopedTLSAttempt{primary: primary, actor: actor, current: r.current, cancel: cancel, done: make(chan struct{})}
	a.metadata = m.Clone()
	a.metadata.RouteScopedExecution = actor
	go func() {
		defer close(a.done)
		defer cancel()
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

// This transaction owns both sockets. After entry every failure is terminal.
// Only the coordinator chooses a winner or publishes any bytes downstream.
func (r *scopedTLSRace) run(parent context.Context, m *C.Metadata, inbound *N.BufferedConn, hello *sealedClientHello) *scopedTLSHandoff {
	ctx, cancel := context.WithTimeout(parent, RouteScopedTCPOverallBudget)
	defer cancel()
	results := make(chan scopedTLSResult, 2)
	primary := r.start(ctx, r.actors[0], nil, m, hello, results)
	var secondary, winner, retry *scopedTLSAttempt
	timer := time.NewTimer(r.stagger)
	defer timer.Stop()
	for pending := 1; pending > 0 && winner == nil && ctx.Err() == nil; {
		select {
		case <-ctx.Done():
		case <-timer.C:
			primary.mu.Lock()
			if secondary == nil && !primary.finished && ctx.Err() == nil {
				secondary = r.start(ctx, r.actors[1], primary, m, hello, results)
				pending++
			}
			primary.mu.Unlock()
		case result := <-results:
			pending--
			if result.err != nil {
				if result.attempt == primary && primary.transportFailed && secondary == nil && ctx.Err() == nil {
					secondary = r.start(ctx, r.actors[1], primary, m, hello, results)
					pending++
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
	if winner == nil || ctx.Err() != nil {
		primary.stopAndJoin()
		secondary.stopAndJoin()
		return nil
	}
	loser := primary
	if winner == primary {
		loser = secondary
	}
	if err := loser.stopAndJoin(); err != nil {
		winner.stopAndJoin()
		return nil
	}
	ack := time.Now()
	<-winner.done
	if !winner.authorized(ctx) || winner.conn.SetDeadline(time.Time{}) != nil {
		winner.stopAndJoin()
		return nil
	}
	hedged := secondary != nil && secondary.overlappedPrimary
	receipt := newScopedTLSHelloReceipt(r, winner, hedged, ack)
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
	winner.metadata.RoutePlanHedged = hedged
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
