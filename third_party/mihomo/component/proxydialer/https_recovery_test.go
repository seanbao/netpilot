package proxydialer

import (
	"context"
	"errors"
	"net"
	"os"
	"testing"
	"testing/synctest"
	"time"

	"github.com/metacubex/mihomo/tunnel/statistic"
)

type retryTestOwner struct{ offered, degraded bool }
type retryTestMarker struct{}

func (o *retryTestOwner) PrepareHTTPSRetry() (func(context.Context) context.Context, bool) {
	if !o.offered {
		return nil, false
	}
	return func(ctx context.Context) context.Context {
		return context.WithValue(ctx, retryTestMarker{}, o)
	}, o.degraded
}

func TestHTTPSRetryUsesOneBudgetAndTheOriginalOwner(t *testing.T) {
	// Standalone Mihomo uses Go 1.20 timer defaults. synctest requires
	// synchronous timer channels, as in the parent module.
	t.Setenv("GODEBUG", os.Getenv("GODEBUG")+",asynctimerchan=0")
	for _, mode := range []string{"normal", "half", "short", "no-choice", "no-deadline", "retired", "cancelled", "cutover", "early-timeout", "validation-failure"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, stop := context.WithCancel(t.Context())
				defer stop()
				started := time.Now()
				timeout := 5 * time.Second
				if mode == "short" {
					timeout = 1900 * time.Millisecond
				}
				if mode == "half" {
					timeout = 2400 * time.Millisecond
				}
				if mode != "no-deadline" {
					var cancel context.CancelFunc
					ctx, cancel = context.WithTimeout(ctx, timeout)
					defer cancel()
				}
				owner := &retryTestOwner{offered: mode != "no-choice"}
				current := owner
				calls := 0
				abort := errors.New("not a timeout")
				_, err := startHTTPS(ctx, func() httpsGroup { return current }, func(leg context.Context) (net.Conn, error) {
					calls++
					when, bounded := leg.Deadline()
					if calls == 2 {
						if mode != "normal" && mode != "half" {
							t.Fatal("unexpected alternate")
						}
						if leg.Value(retryTestMarker{}) != owner || !bounded || !when.Equal(started.Add(timeout)) {
							t.Fatal("changed owner or refreshed deadline")
						}
						<-leg.Done()
						return nil, leg.Err()
					}
					if calls != 1 || leg.Value(retryTestMarker{}) != nil {
						t.Fatal("unexpected attempt")
					}
					if mode == "no-deadline" {
						if bounded {
							t.Fatal("invented a deadline")
						}
						return nil, abort
					}
					want := 1500 * time.Millisecond
					if mode == "half" {
						want = timeout / 2
					}
					if mode == "short" || mode == "no-choice" {
						want = timeout
					}
					if !bounded || when.Sub(started) != want {
						t.Fatal("first deadline", when.Sub(started))
					}
					if mode == "early-timeout" {
						return nil, context.DeadlineExceeded
					}
					<-leg.Done()
					switch mode {
					case "cancelled":
						stop()
					case "cutover":
						statistic.AdvanceUnderlayGeneration()
					case "retired":
						current = &retryTestOwner{offered: true}
					case "validation-failure":
						return nil, abort
					}
					return nil, leg.Err()
				})
				want := 1
				if mode == "normal" || mode == "half" {
					want = 2
					if time.Since(started) != timeout {
						t.Fatal("total budget", time.Since(started))
					}
				}
				if calls != want || err == nil {
					t.Fatal("attempt count", calls, err)
				}
				if mode == "validation-failure" && !errors.Is(err, abort) {
					t.Fatal("lost validation error")
				}
			})
		})
	}
}

func TestHTTPSRetryDNSWaiterIsASoftDeadlineOnly(t *testing.T) {
	t.Setenv("GODEBUG", os.Getenv("GODEBUG")+",asynctimerchan=0")
	const normal = 1500 * time.Millisecond
	for _, tc := range []struct {
		name     string
		waiter   time.Duration
		degraded bool
		want     time.Duration
	}{
		{"short socket, failed checks", 2 * time.Second, true, 2 * time.Second / 3},
		{"normal node keeps its time", 2 * time.Second, false, normal},
		{"too short", 500 * time.Millisecond, true, normal},
		{"long exchange", 7 * time.Second, true, normal},
		{"no deadline", 0, true, normal},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				type privateKey struct{}
				base, finish := context.WithTimeout(t.Context(), 5*time.Second)
				defer finish()
				waiter, cancel := context.WithCancel(context.WithValue(t.Context(), privateKey{}, "private"))
				defer cancel()
				if tc.waiter > 0 {
					var stop context.CancelFunc
					waiter, stop = context.WithTimeout(waiter, tc.waiter)
					defer stop()
				}
				until, _ := waiter.Deadline()
				shared := WithDNSWaiterDeadline(base, until)
				cancel() // no single consumer can stop work for other consumers
				owner := &retryTestOwner{offered: true, degraded: tc.degraded}
				start := time.Now()
				attempts := 0
				_, err := startHTTPS(shared, func() httpsGroup { return owner }, func(leg context.Context) (net.Conn, error) {
					attempts++
					until, ok := leg.Deadline()
					if !ok || leg.Err() != nil || leg.Value(privateKey{}) != nil {
						t.Fatal("borrowed caller state")
					}
					if attempts == 1 {
						if until.Sub(start) != tc.want {
							t.Fatalf("first attempt %s, want %s", until.Sub(start), tc.want)
						}
					} else if attempts != 2 || !until.Equal(start.Add(5*time.Second)) {
						t.Fatal("lost shared deadline")
					}
					<-leg.Done()
					return nil, leg.Err()
				})
				if attempts != 2 || !errors.Is(err, context.DeadlineExceeded) {
					t.Fatal("did not use one shared exchange", attempts, err)
				}
			})
		})
	}
}
