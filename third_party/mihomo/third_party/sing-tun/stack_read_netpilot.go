package tun

import (
	"context"
	"errors"
	"net"
	"syscall"
	"time"

	E "github.com/metacubex/sing/common/exceptions"
	"github.com/metacubex/sing/common/logger"
)

// Readers normally block in the device. A detached descriptor, persistent
// driver error or empty immediate return must not occupy a core and emit
// a log entry on each retry. Delay only consecutive no-progress reads.
// Keep the state with the one reader. No background worker or polling.
type tunReadPause time.Duration

func (pause *tunReadPause) progress(loop *loopHealth) {
	if *pause != 0 {
		*pause = 0
		loop.failures.Store(nil)
	}
}

func (pause *tunReadPause) retryRead(ctx context.Context, log logger.Logger, loop *loopHealth, err error) bool {
	if err != nil && (E.IsClosed(err) || errors.Is(err, syscall.EBADF)) {
		return false
	}
	return pause.wait(ctx, log, loop, "read TUN packet", err)
}

func (pause *tunReadPause) retryAccept(ctx context.Context, log logger.Logger, loop *loopHealth, err error) bool {
	// An exhausted descriptor table or a peer aborting during accept does
	// not invalidate the listening socket. Match net/http's treatment of
	// temporary accept errors and handle wrapped resource errors as well.
	var op net.Error
	if !(errors.As(err, &op) && op.Temporary()) && !errors.Is(err, syscall.EMFILE) &&
		!errors.Is(err, syscall.ENFILE) && !errors.Is(err, syscall.ENOBUFS) &&
		!errors.Is(err, syscall.ENOMEM) && !errors.Is(err, syscall.ECONNABORTED) {
		return false
	}
	return pause.wait(ctx, log, loop, "accept TUN connection", err)
}

func (pause *tunReadPause) wait(ctx context.Context, log logger.Logger, loop *loopHealth, op string, err error) bool {
	if ctx.Err() != nil {
		return false
	}
	loop.fail()
	if *pause == 0 {
		*pause = tunReadPause(time.Millisecond)
		if err != nil {
			log.Error(E.Cause(err, op))
		}
	} else if *pause < tunReadPause(256*time.Millisecond) {
		*pause *= 2
	}
	timer := time.NewTimer(time.Duration(*pause))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return ctx.Err() == nil
	}
}
