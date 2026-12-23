package mihomo

import (
	"github.com/metacubex/mihomo/listener/sing_tun"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"google.golang.org/protobuf/proto"
	"testing"
)

type continuityTestTun struct {
	health sing_tun.DataPlaneHealth
	paused bool
}

func (c *continuityTestTun) DataPlaneHealth() sing_tun.DataPlaneHealth { return c.health }
func (c *continuityTestTun) PendingHandoff() (bool, bool)              { return c.paused, false }
func (c *continuityTestTun) AbortStartupDispatch()                     { c.paused = false }
func (c *continuityTestTun) Close() error                              { c.health.Stopped = true; return nil }

func continuityReport(t *testing.T) *pb.AndroidVpnContinuityDiagnostics {
	t.Helper()
	b, err := TunnelContinuity()
	if err != nil {
		t.Fatal(err)
	}
	var report pb.AndroidVpnContinuityDiagnostics
	if err = proto.Unmarshal(b, &report); err != nil {
		t.Fatal(err)
	}
	return &report
}

func TestTunnelContinuityRetainsLastListenerBeforeAbort(t *testing.T) {
	setUnderlayTestTun(t, 1)
	old := lastStoppedTun
	defer func() { lastStoppedTun = old }()
	lastStoppedTun = nil
	first := &continuityTestTun{paused: true, health: sing_tun.DataPlaneHealth{Supported: true, ReadBatches: 27, TCPAcceptExited: true}}
	state.mu.Lock()
	state.tun = first
	state.underlay.continuity = startContinuity()
	state.mu.Unlock()
	owner := CaptureUnderlayRecoverySession()
	if err := owner.RefreshIdlePools(); err != nil {
		t.Fatal(err)
	}
	if got := continuityReport(t); got.Previous != nil || got.GetCurrent().GetWakeRefreshes() != 1 {
		t.Fatal(got)
	}
	StopTun()
	StopTun()
	got := continuityReport(t)
	if got.Current != nil || !got.GetPrevious().GetAwaitingUnderlay() || !got.Previous.TcpAcceptExited || got.Previous.ReadBatches != 27 || first.paused {
		t.Fatal(got)
	}
	state.mu.Lock()
	state.tun = &continuityTestTun{health: sing_tun.DataPlaneHealth{Supported: true}}
	state.underlay = &underlaySession{continuity: startContinuity()}
	state.mu.Unlock()
	if err := owner.RefreshIdlePools(); err == nil {
		t.Fatal("stale wake")
	}
	next := continuityReport(t)
	if !proto.Equal(next.Previous, got.Previous) || next.Current == nil || next.Current.AwaitingUnderlay || next.Current.WakeRefreshes != 0 || next.Current.TcpAcceptExited || next.Current.ReaderExited {
		t.Fatal(next)
	}
	StopTun()
	if got := continuityReport(t); got.Current != nil || got.Previous == nil || got.Previous.ReadBatches != 0 || got.Previous.AwaitingUnderlay {
		t.Fatal(got)
	}
}

func TestTunnelContinuityUsesWindowWithoutInferringOutage(t *testing.T) {
	c := &tunContinuity{baseline: map[string]int64{"dnsUdpWritten": 8, "dnsUdpReceived": 15, "underlayExpired": 1, "dnsUdpDeadlines": 8}}
	listener := &continuityTestTun{}
	counts := map[string]int64{"dnsUdpReceived": 22, "dnsUdpWritten": 12, "underlayExpired": 3, "dnsUdpHandoffFailed": 2, "dnsUdpWriteError": 1, "dnsUdpServerFailure": 1}
	sample := c.sample(listener, counts)
	if sample.ReaderSupported || sample.ReaderExited || sample.DnsUdpReceived != 7 || sample.DnsUdpWritten != 4 || sample.HandoffExpired != 2 || sample.DnsUdpHandoffFailed != 2 || sample.DnsUdpDeadlines != 0 || sample.DnsUdpWriteErrors != 1 || sample.DnsUdpServerFailure != 1 {
		t.Fatal(sample)
	}
	listener.health.Stopped = true
	if c.sample(listener, counts) != nil {
		t.Fatal("sampled after shutdown")
	}
}

// A service may retire its underlay coordinator first (which cancels the wait)
// or stop the listener first. Both orders must preserve the blocked state.
func TestTunnelContinuityPreservesEarlierHostRetirement(t *testing.T) {
	setUnderlayTestTun(t, 1)
	saved := lastStoppedTun
	defer func() { lastStoppedTun = saved }()
	listener := &continuityTestTun{paused: true, health: sing_tun.DataPlaneHealth{Supported: true, ReadBatches: 4}}
	state.mu.Lock()
	state.tun = listener
	c := startContinuity()
	state.underlay.continuity = c
	c.retiring = sampleTunLocked()
	listener.AbortStartupDispatch()
	state.mu.Unlock()
	if continuityReport(t).Current.AwaitingUnderlay {
		t.Fatal("live view must not use the retired state")
	}
	StopTun()
	if got := continuityReport(t); got.Current != nil || !got.GetPrevious().GetAwaitingUnderlay() || got.GetPrevious().GetReadBatches() != 4 {
		t.Fatal(got)
	}
}
