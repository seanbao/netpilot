package mihomo

import (
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/listener/sing_tun"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"google.golang.org/protobuf/proto"
)

// One bounded, process-local postmortem. All reads and replacement of the
// immutable previous sample are protected by state.mu. Never persist targets,
// route identifiers or the listener itself. No polling on idle devices.
var lastStoppedTun *pb.AndroidVpnContinuitySample

type tunContinuity struct {
	start     int64
	baseline  map[string]int64
	refreshes atomic.Int64
	// Protected by state.mu. Android can retire an outstanding handoff
	// before StopTun, erasing the reason why new calls were waiting.
	retiring *pb.AndroidVpnContinuitySample
}

type tunnelObserver interface {
	DataPlaneHealth() sing_tun.DataPlaneHealth
	PendingHandoff() (physical, policy bool)
}

func continuityCounts() map[string]int64 {
	m := make(map[string]int64, 32)
	sing_tun.AppendUnderlayCounts(m)
	sing_tun.AppendDNSRelayCounts(m)
	return m
}

func startContinuity() *tunContinuity {
	return &tunContinuity{start: time.Now().UnixMilli(), baseline: continuityCounts()}
}

// Sample before dispatch withdrawal, which itself clears the handoff.
// Relay counters are increments in this time window, not matched requests.
func sampleTunLocked() *pb.AndroidVpnContinuitySample {
	listener, ok := state.tun.(tunnelObserver)
	if !ok || state.underlay == nil || state.underlay.continuity == nil {
		return nil
	}
	return state.underlay.continuity.sample(listener, continuityCounts())
}

func (c *tunContinuity) sample(listener tunnelObserver, counts map[string]int64) *pb.AndroidVpnContinuitySample {
	h := listener.DataPlaneHealth()
	if h.Stopped {
		return nil
	}
	physical, policy := listener.PendingHandoff()
	delta := func(key string) int64 { return max(0, counts[key]-c.baseline[key]) }
	return &pb.AndroidVpnContinuitySample{
		SampledUnixMs: time.Now().UnixMilli(), StartedUnixMs: c.start,
		ReaderSupported: h.Supported, ReaderExited: h.ReaderExited, TcpAcceptExited: h.TCPAcceptExited,
		ReadFailures: h.ReadFailures, TcpAcceptFailures: h.TCPAcceptFailures, ReadBatches: h.ReadBatches,
		AwaitingUnderlay: physical, AwaitingPlan: policy, WakeRefreshes: c.refreshes.Load(),
		UnderlayChanges: delta("underlayChanges"), HandoffExpired: delta("underlayExpired"), HandoffResumed: delta("underlayResumed"),
		DnsUdpReceived: delta("dnsUdpReceived"), DnsUdpWritten: delta("dnsUdpWritten"),
		DnsUdpDeadlines: delta("dnsUdpDeadlines"), DnsUdpWriteErrors: delta("dnsUdpWriteError"),
		DnsUdpHandoffFailed: delta("dnsUdpHandoffFailed"), DnsUdpServerFailure: delta("dnsUdpServerFailure"),
	}
}

// TunnelContinuity returns the AndroidHostDiagnostics extension on demand.
// No dependency on operations or the write lane during a stalled handoff.
func TunnelContinuity() ([]byte, error) {
	state.mu.RLock()
	snapshot := &pb.AndroidVpnContinuityDiagnostics{Current: sampleTunLocked(), Previous: lastStoppedTun}
	state.mu.RUnlock()
	return proto.Marshal(snapshot)
}
