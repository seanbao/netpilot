package tun

import (
	"sync/atomic"
	"time"
)

// DataPlaneHealth is local to this stack. Idle reads carry no failure or
// timeout semantics. A closed stack never reports an unexpected exit.
type DataPlaneHealth struct {
	Supported         bool
	Stopped           bool
	ReaderExited      bool
	ReadFailures      uint32
	ReadBatches       uint64
	TCPAcceptExited   bool
	TCPAcceptFailures uint32
}

type dataPlaneLoops struct {
	reads                    atomic.Uint64
	reader, accept4, accept6 loopHealth
}

type loopHealth struct {
	exited   atomic.Bool
	failures atomic.Pointer[failureRun]
}

type failureRun struct {
	at    time.Time
	count uint32
}

// At most 256ms separates retries. Once a normally blocking read or accept
// resumes, old errors must age out even if no new traffic arrives.
func (h *loopHealth) recent() uint32 {
	run := h.failures.Load()
	if run != nil && time.Since(run.at) <= time.Second {
		return run.count
	}
	return 0
}

func (h *loopHealth) fail() {
	h.failures.Store(&failureRun{time.Now(), h.recent() + 1})
}

func (s *System) DataPlaneHealth() DataPlaneHealth {
	if s == nil {
		return DataPlaneHealth{}
	}
	d := &s.loops
	v := DataPlaneHealth{
		Supported:         true,
		ReaderExited:      d.reader.exited.Load(),
		ReadFailures:      d.reader.recent(),
		TCPAcceptExited:   d.accept4.exited.Load() || d.accept6.exited.Load(),
		TCPAcceptFailures: d.accept4.recent(),
		ReadBatches:       d.reads.Load(),
	}
	if n := d.accept6.recent(); n > v.TCPAcceptFailures {
		v.TCPAcceptFailures = n
	}
	if s.ctx != nil && s.ctx.Err() != nil {
		return DataPlaneHealth{Supported: true, Stopped: true, ReadBatches: v.ReadBatches}
	}
	return v
}
