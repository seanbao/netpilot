//go:build (linux && !android) || windows

package desktophost

import (
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/tunnel/statistic"
	"testing"
	"time"
)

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
		{"closed stall", 2 * time.Second, true, C.TCP, 1, 0, "DIRECT", true},
		{"reject", 8 * time.Second, true, C.TCP, 1, 0, "REJECT", false},
		{"two-way", 8 * time.Second, false, C.TCP, 1, 2, "DIRECT", false},
		{"udp", 8 * time.Second, true, C.UDP, 1, 0, "DIRECT", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			end := time.Now()
			event := statistic.ConnectionMonitorEvent{TrackerInfo: &statistic.TrackerInfo{Metadata: &C.Metadata{Host: "target.test", NetWork: tc.network}, Start: end.Add(-tc.age), Chain: C.Chain{tc.exit, "Group"}}, State: "active"}
			event.UploadTotal.Store(tc.up)
			event.DownloadTotal.Store(tc.down)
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
