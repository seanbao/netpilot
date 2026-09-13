package mihomo

import (
	"bytes"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
)

// A real scoped SOCKS datagram association crosses the normal observer queue
// and Core admission. Its download-heavy echo lets the test check both byte
// and packet counts independently without reading packet contents in the sampler.
func TestScopedUDPOutcomeRealPeerWindowsAndOneAssociation(t *testing.T) {
	f, planning, relay, _, _, _, destination := scopedUDPActualLab(t, "udp4")
	prefix := strings.Repeat("R", 1000)
	origin := newScopedUDPEchoFixture(t, "udp4", prefix)
	relay.mu.Lock()
	relay.allowed[net.JoinHostPort(destination.String(), "80")] = origin.pc.LocalAddr().(*net.UDPAddr)
	relay.mu.Unlock()
	ordinal := uint32(0)
	_, learner := scopedMigrationInstall(t, f, planning, &ordinal, 50511)
	local, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer local.Close()
	payload := bytes.Repeat([]byte("x"), 200)
	var first *ScopedEnhancementUDPOutcome
	var longest int
	start := time.Now()
	for time.Since(start) < 4600*time.Millisecond {
		scopedUDPActualSend(t, local.LocalAddr(), "scope.example", destination, payload, prefix, relay)
		for _, w := range DrainScopedEnhancementUDPOutcomes(64) {
			u := w.(*ScopedEnhancementUDPOutcome)
			exchange, ok := u.TargetDatagramExchange()
			if !ok || exchange.PeerIP != destination.String() {
				t.Fatal("matched peer", u.Facts().Kind, u.native.Facts().Kind, u.Current(), exchange)
			}
			if first == nil {
				first = u
			}
			if first.native.Association() != u.native.Association() || first.DatagramSelectionTicket() != u.DatagramSelectionTicket() {
				t.Fatal("association or allocation ticket changed")
			}
			windows := u.DatagramWindows()
			if len(windows) > longest {
				longest = len(windows)
			}
			for _, win := range windows {
				if win.ElapsedNS != int64(time.Second) || win.DownloadBytes != win.DownloadPackets*1200 || win.UploadBytes != win.UploadPackets*200 {
					t.Fatal("packet accounting", win)
				}
			}
			if _, err := learner.Ingest(t.Context(), []appservice.RuntimeEnhancementTargetOutcomeWitness{w}); err != nil {
				t.Fatal(err)
			}
		}
		time.Sleep(12 * time.Millisecond)
	}
	if first == nil || longest < 3 {
		t.Fatal("incomplete native snapshot", longest)
	}
	target := first.Facts().Query.Target.Identity
	page, err := f.service.ReadRuntimeEnhancementTargetCache(t.Context(), appservice.RuntimeEnhancementTargetCacheRequest{ProfileID: first.Lease().Binding().ProfileID, Target: &target, NowUnixMS: time.Now().UnixMilli()})
	if err != nil || len(page.Entries) != 1 {
		t.Fatal(page, err)
	}
	row := page.Entries[0]
	if row.Transfer == nil || row.Transfer.State != "collecting" || len(row.Transfer.Paths) != 1 || row.Transfer.Paths[0].SampleCount != 1 || len(row.DatagramAttempts) != 1 {
		t.Fatal("expected one independent passive sample and its matched exchange", row.Transfer, len(row.DatagramAttempts))
	}
}
