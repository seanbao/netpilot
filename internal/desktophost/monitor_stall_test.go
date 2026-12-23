//go:build (linux && !android) || windows

package desktophost

import (
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
	pb "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"testing"
	"time"
)

func TestMonitorCarriesObservedSkipReasonOnKeptRoute(t *testing.T) {
	m := &C.Metadata{NetWork: C.TCP, Host: "target.test", RouteSource: "yaml", RouteOriginalAdapter: "Gateway",
		RouteCandidateCount: 3, RouteDirectCandidate: true, RouteSelectionBasis: "original", RouteTLSRaceSkip: "non_tls"}
	event := statistic.ConnectionMonitorEvent{TrackerInfo: &statistic.TrackerInfo{Metadata: m, Start: time.Now(), Chain: C.Chain{"leaf", "Gateway"}}, State: "active"}
	d := connectionObservation("p", event).GetRouteDecision()
	if d.GetTlsRaceSkip() != pb.RuntimeTLSRaceSkip_RUNTIME_TLS_RACE_SKIP_NON_TLS || d.GetDirectRaced() {
		t.Fatal("lost serial reason", d)
	}
}

func TestMonitorSuspectRequiresSustainedUnansweredTCP(t *testing.T) {
	for _, tc := range []struct {
		name     string
		age      time.Duration
		closed   bool
		network  C.NetWork
		up, down int64
		exit     string
		want     bool
	}{
		{"active early", 5 * time.Second, false, C.TCP, 1, 0, "DIRECT", false},
		{"active stall", 6 * time.Second, false, C.TCP, 1, 0, "DIRECT", true},
		{"idle", 8 * time.Second, false, C.TCP, 0, 0, "DIRECT", false},
		{"cancel", 1999 * time.Millisecond, true, C.TCP, 1, 0, "DIRECT", false},
		{"closed early", 2 * time.Second, true, C.TCP, 1, 0, "DIRECT", false},
		{"closed stall", 6 * time.Second, true, C.TCP, 1, 0, "DIRECT", true},
		{"reject", 8 * time.Second, true, C.TCP, 1, 0, "REJECT", false},
		{"two-way", 8 * time.Second, false, C.TCP, 1, 2, "DIRECT", false},
		{"udp", 8 * time.Second, true, C.UDP, 1, 0, "DIRECT", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			end := time.Now()
			event := statistic.ConnectionMonitorEvent{TrackerInfo: &statistic.TrackerInfo{Metadata: &C.Metadata{Host: "target.test", NetWork: tc.network}, Start: end.Add(-tc.age), Chain: C.Chain{tc.exit, "Group"}}, State: "active"}
			event.UploadTotal.Store(tc.up)
			event.DownloadTotal.Store(tc.down)
			event.TransferWindows = []statistic.TransferWindow{{Sequence: 1, ElapsedNS: int64(tc.age),
				StartedUnixNS: event.Start.UnixNano(), ObservedUnixNS: end.UnixNano(),
				UploadStartBytes: tc.up, UploadEndBytes: tc.up, Terminal: tc.closed}}
			if tc.closed {
				event.ClosedAt = &end
				event.State = "closed"
			}
			if got := connectionObservation("p", event); got.Suspect != tc.want {
				t.Fatalf("suspect=%v reason=%q", got.Suspect, got.Reason)
			}
		})
	}
}

func TestDesktopUnansweredClockStartsAfterWrite(t *testing.T) {
	a := statistic.TransferWindow{Sequence: 1, ElapsedNS: int64(30 * time.Second), UploadEndBytes: 392}
	b := statistic.TransferWindow{Sequence: 2, ElapsedNS: int64(3 * time.Second), UploadStartBytes: 392, UploadEndBytes: 392}
	c := b
	c.Sequence++
	if sustainedNoReply([]statistic.TransferWindow{a, b}, 392) ||
		sustainedNoReply(nil, 392) || sustainedNoReply([]statistic.TransferWindow{b, c}, 393) {
		t.Fatal("pre-write idle time, missing evidence or recent upload counted as a stall")
	}
	if !sustainedNoReply([]statistic.TransferWindow{a, b, c}, 392) {
		t.Fatal("lost sustained idle tail")
	}
	c.Sequence++
	if sustainedNoReply([]statistic.TransferWindow{b, c}, 392) {
		t.Fatal("bridged a gap in the sample history")
	}
}
