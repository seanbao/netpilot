//go:build linux

package tun

import (
	"context"
	"io"
	"net/netip"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/metacubex/sing/common/logger"
	"golang.org/x/sys/unix"
)

type netpilotReadFixture struct {
	Tun
	read func([]byte) (int, error)
}

func (r netpilotReadFixture) Read(b []byte) (int, error) { return r.read(b) }

// Run the actual packet loop without network access. A write-only pipe
// supplies a real unrecoverable EBADF. EIO and empty returns model a
// transiently unavailable underlying interface. A watchdog terminates an
// unpatched busy loop, including one that ignores lifecycle cancellation.
func TestNetpilotTunReadStopsSpinning(t *testing.T) {
	for _, mode := range []string{"bad descriptor", "unavailable", "empty", "idle", "recovered"} {
		t.Run(mode, func(t *testing.T) {
			src, dst, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer src.Close()
			defer dst.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 180*time.Millisecond)
			defer cancel()
			now := time.Now()
			var reads int
			read := func(b []byte) (int, error) {
				reads++
				if time.Since(now) >= 210*time.Millisecond {
					return 0, io.EOF
				}
				switch mode {
				case "bad descriptor":
					return dst.Read(b)
				case "empty":
					return 0, nil
				case "idle":
					<-ctx.Done()
					return 0, ctx.Err()
				case "recovered":
					if reads == 4 {
						return 1, nil
					}
					if reads == 5 {
						return 0, io.EOF
					}
				}
				return 0, syscall.EIO
			}
			s := System{ctx: ctx, tun: netpilotReadFixture{read: read}, logger: logger.NOP(), mtu: 1500}
			cpu := func() time.Duration {
				var ru unix.Rusage
				if err := unix.Getrusage(unix.RUSAGE_SELF, &ru); err != nil {
					t.Fatal(err)
				}
				return time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
			}
			before := cpu()
			s.tunLoop()
			cost := cpu() - before
			t.Logf("wall=%v cpu=%v reads=%d", time.Since(now), cost, reads)
			if reads > 12 || mode == "bad descriptor" && reads != 1 || mode == "idle" && reads != 1 || mode == "recovered" && reads != 5 {
				t.Fatalf("unbounded or lost reads %d", reads)
			}
		})
	}
}

type netpilotBatchRead struct {
	LinuxTUN
	read func() (int, error)
}

func (r netpilotBatchRead) BatchRead([][]byte, int, []int) (int, error) { return r.read() }

func TestNetpilotTunReadCloseRetiresBatch(t *testing.T) {
	for _, cancelParent := range []bool{true, false} {
		ctx, cancel := context.WithCancel(context.Background())
		raw, err := NewSystem(StackOptions{Context: ctx, Logger: logger.NOP(), TunOptions: Options{MTU: 1500, Inet4Address: []netip.Prefix{netip.MustParsePrefix("10.0.0.1/24")}}})
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		s := raw.(*System)
		entered, ended := make(chan struct{}), make(chan struct{})
		var calls int
		go func() {
			defer close(ended)
			s.batchLoopLinux(netpilotBatchRead{read: func() (int, error) {
				calls++
				if calls == 1 {
					close(entered)
				}
				if calls > 12 {
					return 0, io.EOF
				}
				return 0, syscall.EIO
			}}, 2)
		}()
		<-entered
		if cancelParent {
			cancel()
		}
		if err = s.Close(); err != nil {
			cancel()
			t.Fatal(err)
		}
		if !cancelParent && ctx.Err() != nil {
			cancel()
			t.Fatal("closing child stack cancelled parent")
		}
		if s.ctx.Err() == nil {
			cancel()
			t.Fatal("closed stack retained active context")
		}
		select {
		case <-ended:
		case <-time.After(time.Second):
			cancel()
			t.Fatal("close did not interrupt read backoff")
		}
		cancel()
		if calls > 12 {
			t.Fatal("overran the retry bound")
		}
	}
}
