package statistic

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/metacubex/mihomo/common/atomic"
	N "github.com/metacubex/mihomo/common/net"
	"github.com/metacubex/mihomo/common/utils"
	C "github.com/metacubex/mihomo/constant"
)

func transferFixture() (*TrackerInfo, *time.Time) {
	now := time.Unix(1_700_000_000, 0)
	info := &TrackerInfo{UUID: utils.NewUUIDV4(), Start: now,
		UploadTotal: atomic.NewInt64(10), DownloadTotal: atomic.NewInt64(20),
		Metadata: &C.Metadata{Host: "download.example"}, Chain: C.Chain{"node", "group"}}
	info.transfer = newTransferSampler(now, 10, 20)
	info.transfer.clock = func() time.Time { return now }
	return info, &now
}

func TestTransferWindowsSeparateDirectionsRetainIdleAndDoNotConsume(t *testing.T) {
	info, now := transferFixture()
	info.Metadata.SrcGeoIP = []string{"local"}
	info.Metadata.DstGeoIP = []string{"remote"}
	info.Metadata.RoutePlanFallbackAdapters = []string{"backup"}
	info.Metadata.RoutePlanFailedAdapters = []string{"failed"}
	info.Metadata.RawDstAddr = &net.TCPAddr{Port: 443}
	*now = now.Add(2 * time.Second)
	info.UploadTotal.Add(100)
	info.DownloadTotal.Add(400)
	first := info.snapshot(nil)
	w := first.TransferWindows[0]
	if w.Sequence != 1 || w.ElapsedNS != int64(2*time.Second) ||
		w.UploadEndBytes-w.UploadStartBytes != 100 || w.DownloadEndBytes-w.DownloadStartBytes != 400 || w.Terminal {
		t.Fatalf("wrong first transfer facts: %+v", w)
	}
	// A second snapshot reader cannot move the baseline or consume this window.
	*now = now.Add(time.Millisecond)
	info.DownloadTotal.Add(50)
	if got := info.snapshot(nil); len(got.TransferWindows) != 1 || got.TransferWindows[0] != w {
		t.Fatalf("sub-second read changed retained window: %+v", got.TransferWindows)
	}
	*now = now.Add(time.Second)
	second := info.snapshot(nil)
	if len(second.TransferWindows) != 2 || second.TransferWindows[1].DownloadStartBytes != 420 ||
		second.TransferWindows[1].DownloadEndBytes != 470 {
		t.Fatalf("incremental sample lost bytes: %+v", second.TransferWindows)
	}
	*now = now.Add(time.Second)
	idle := info.snapshot(nil).TransferWindows[2]
	if idle.DownloadEndBytes != idle.DownloadStartBytes || idle.UploadEndBytes != idle.UploadStartBytes {
		t.Fatalf("idle interval manufactured traffic: %+v", idle)
	}
	first.TransferWindows[0].DownloadEndBytes = 99999
	first.Metadata.Host = "modified.example"
	first.Chain[0] = "other"
	first.DownloadTotal.Store(99999)
	first.Metadata.SrcGeoIP[0], first.Metadata.DstGeoIP[0] = "changed", "changed"
	first.Metadata.RoutePlanFallbackAdapters[0], first.Metadata.RoutePlanFailedAdapters[0] = "changed", "changed"
	if info.snapshot(nil).TransferWindows[0] != w || info.Metadata.Host != "download.example" || info.Chain[0] != "node" {
		t.Fatal("snapshot caller mutated a live tracker or retained window")
	}
	if info.Metadata.SrcGeoIP[0] != "local" || info.Metadata.DstGeoIP[0] != "remote" ||
		info.Metadata.RoutePlanFallbackAdapters[0] != "backup" || info.Metadata.RoutePlanFailedAdapters[0] != "failed" || first.Metadata.RawDstAddr != nil {
		t.Fatal("snapshot retained mutable source metadata")
	}
}

func TestTransferWindowsBoundHistoryAndFreezeTerminalPartialInterval(t *testing.T) {
	info, now := transferFixture()
	for i := 0; i < 12; i++ {
		*now = now.Add(time.Second)
		info.DownloadTotal.Add(100)
		info.snapshot(nil)
	}
	*now = now.Add(250 * time.Millisecond)
	info.DownloadTotal.Add(25)
	m := testManager()
	m.rememberClosed(info.UUID.String(), info, *now)
	terminal := m.snapshotWithRecentlyClosed(time.Second, *now).Connections[0]
	if len(terminal.TransferWindows) != maxTransferWindows || terminal.TransferWindows[0].Sequence != 6 {
		t.Fatalf("unbounded or renumbered history: %+v", terminal.TransferWindows)
	}
	last := terminal.TransferWindows[7]
	if last.Sequence != 13 || last.ElapsedNS != int64(250*time.Millisecond) || !last.Terminal ||
		last.DownloadEndBytes-last.DownloadStartBytes != 25 {
		t.Fatalf("wrong terminal partial window: %+v", last)
	}
	info.DownloadTotal.Add(500)
	*now = now.Add(time.Second)
	if got := info.snapshot(nil); got.DownloadTotal.Load() != 1245 || got.TransferWindows[7] != last || got.ClosedAt == nil {
		t.Fatal("late writer changed a terminal transfer capture")
	}
	terminal.TransferWindows[7].Sequence = 999
	terminal.Metadata.Host = "corrupted.example"
	if got := m.snapshotWithRecentlyClosed(3*time.Second, *now).Connections[0]; got.TransferWindows[7] != last || got.Metadata.Host != "download.example" {
		t.Fatal("caller changed retained terminal facts")
	}
}

func TestTransferWindowsRetireInvalidCountersClocksAndSequenceExhaustion(t *testing.T) {
	for _, kind := range []string{"counter", "negative", "clock", "sequence"} {
		t.Run(kind, func(t *testing.T) {
			info, now := transferFixture()
			*now = now.Add(time.Second)
			info.DownloadTotal.Add(100)
			info.snapshot(nil)
			*now = now.Add(time.Second)
			switch kind {
			case "counter":
				info.DownloadTotal.Store(50)
			case "negative":
				info.DownloadTotal.Store(-1)
			case "clock":
				*now = now.Add(-3 * time.Second)
			case "sequence":
				info.transfer.sequence = math.MaxInt64
			}
			if got := info.snapshot(nil); len(got.TransferWindows) != 0 {
				t.Fatalf("invalid measurement retained: %+v", got.TransferWindows)
			}
			*now = now.Add(10 * time.Second)
			info.DownloadTotal.Store(99999)
			if got := info.snapshot(nil); len(got.TransferWindows) != 0 {
				t.Fatal("retired sequence was silently reused")
			}
		})
	}
}

type transferPipeConn struct{ N.ExtendedConn }

func (*transferPipeConn) Chains() C.Chain               { return C.Chain{"actual-node", "configured-group"} }
func (*transferPipeConn) ProviderChains() C.Chain       { return nil }
func (*transferPipeConn) AppendToChains(C.ProxyAdapter) {}
func (*transferPipeConn) RemoteDestination() string     { return "198.51.100.7:443" }

func TestTCPTrackerRealReadsReachSnapshotJSONWithActualPathAndExactBytes(t *testing.T) {
	client, server := net.Pipe()
	defer server.Close()
	_ = client.SetDeadline(time.Now().Add(5 * time.Second))
	_ = server.SetDeadline(time.Now().Add(5 * time.Second))
	m := testManager()
	tracker := NewTCPTracker(&transferPipeConn{N.NewExtendedConn(client)}, m,
		&C.Metadata{Host: "download.example", NetWork: C.TCP, DstPort: 443}, nil, 0, 0, true)
	defer tracker.Close()
	now := tracker.Start.Add(2 * time.Second)
	tracker.transfer.clock = func() time.Time { return now }
	payload := bytes.Repeat([]byte("download-window"), 4096)
	done := make(chan error, 1)
	go func() { _, err := server.Write(payload); done <- err }()
	received := make([]byte, len(payload))
	if _, err := io.ReadFull(tracker, received); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(received, payload) {
		t.Fatal("tracker changed real stream content")
	}
	body, err := json.Marshal(m.SnapshotWithRecentlyClosed(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Connections []struct {
			Download int64            `json:"download"`
			Chain    []string         `json:"chains"`
			Windows  []TransferWindow `json:"transferWindows"`
		} `json:"connections"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.Connections) != 1 {
		t.Fatalf("snapshot omitted actual tracker: %s", body)
	}
	c := parsed.Connections[0]
	if c.Download != int64(len(payload)) || len(c.Windows) != 1 || c.Windows[0].DownloadEndBytes != int64(len(payload)) ||
		c.Windows[0].UploadEndBytes != 0 || len(c.Chain) != 2 || c.Chain[0] != "actual-node" {
		t.Fatalf("real bytes/path lost in production snapshot JSON: %s", body)
	}
}

func TestTransferCaptureConcurrentReadersWriterAndCloseKeepInternallyConsistentSnapshots(t *testing.T) {
	info, _ := transferFixture()
	step := 0
	info.transfer.clock = func() time.Time { step++; return info.Start.Add(time.Duration(step) * time.Second) }
	var group sync.WaitGroup
	group.Add(3)
	go func() {
		defer group.Done()
		for i := 0; i < 500; i++ {
			info.DownloadTotal.Add(1)
		}
	}()
	for i := 0; i < 2; i++ {
		go func() {
			defer group.Done()
			for i := 0; i < 100; i++ {
				s := info.snapshot(nil)
				for _, w := range s.TransferWindows {
					if w.DownloadEndBytes > s.DownloadTotal.Load() || w.DownloadEndBytes < w.DownloadStartBytes || w.ElapsedNS <= 0 {
						t.Errorf("inconsistent window: %+v", w)
					}
				}
			}
		}()
	}
	end := time.Now()
	closed := info.snapshot(&end)
	group.Wait()
	if final := info.snapshot(nil); final.DownloadTotal.Load() != closed.DownloadTotal.Load() ||
		!final.ClosedAt.Equal(*closed.ClosedAt) {
		t.Fatal("concurrent close did not freeze the result")
	}
}
