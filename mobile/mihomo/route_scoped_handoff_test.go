package mihomo

import (
	"bytes"
	"net"
	"testing"
	"time"
)

// The phone changes its DNS publication on an underlay handoff. The TUN,
// artifact and owner can all stay the same. Unlike a busy reader, the exact
// old publication will never become eligible for learning again.
func withdrawObservationNetwork(t *testing.T, s *ScopedEnhancementExecution) {
	t.Helper()
	if s == nil || s.owner == nil || s.dns == nil || s.dns.revoked.Load() || s.owner != currentRouteAuthorityOwner.Load() {
		t.Fatal("missing original observation network")
	}
	if err := ClearDNSCaptureContext(s.dns.source.OwnerEpoch); err != nil {
		t.Fatal(err)
	}
	if !s.dns.revoked.Load() || s.owner != currentRouteAuthorityOwner.Load() {
		t.Fatal("handoff did not isolate the DNS publication")
	}
}

func TestHandoffDropsOnlyOldTCPObservations(t *testing.T) {
	drainScopedTCPQueueForTest()
	defer drainScopedTCPQueueForTest()
	f, socks, planning := scopedSocketFixture(t)
	_ = scopedEnhancementIssue(t, f, scopedSocketReview(t, f, false, true), 48910)
	scopedMigrationRefresh(t, f, planning, nil)
	s := installedScopedEnhancements.Load().sessions[0]
	for range 2 {
		if body, _, err := scopedTCPExchange(t, "scope.example"); err != nil || !bytes.Equal(body, socks.body) {
			t.Fatal("incomplete real exchange", err)
		}
	}
	batch := DrainScopedEnhancementTCPOutcomes(1)
	if len(batch) != 1 || len(sessionFlowsForTest(s)) != 2 {
		t.Fatal("need one claimed and one queued Close")
	}
	held := batch[0].(*ScopedEnhancementTCPOutcome)
	if !held.TerminalObservationPending() || held.RetireFinishedTerminal() {
		t.Fatal("live terminal was skipped")
	}
	withdrawObservationNetwork(t, s)
	if held.RetryUnconfirmedTerminal() || held.TerminalObservationPending() {
		t.Error("a claimed Close blocked the new network's consumer")
	}
	if rows := DrainScopedEnhancementTCPOutcomes(64); len(rows) != 0 {
		t.Errorf("delivered %d obsolete rows after handoff", len(rows))
	}
	if len(sessionFlowsForTest(s)) != 0 || held.facts.Flow.TerminalSettled() || held.retained.acknowledged.Load() {
		t.Fatal("obsolete Close leaked or manufactured settlement")
	}
}

func TestHandoffStopsOldUDPObservationRetry(t *testing.T) {
	drainScopedTCPQueueForTest()
	defer drainScopedTCPQueueForTest()
	f, planning, relay, _, _, _, destination := scopedUDPActualLab(t, "udp4")
	origin := newScopedUDPEchoFixture(t, "udp4", "reply")
	relay.mu.Lock()
	relay.allowed[net.JoinHostPort(destination.String(), "80")] = origin.pc.LocalAddr().(*net.UDPAddr)
	relay.mu.Unlock()
	var ordinal uint32
	scopedMigrationInstall(t, f, planning, &ordinal, 50512)
	for i := range 2 {
		local, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer local.Close()
		scopedUDPActualSend(t, local.LocalAddr(), "scope.example", destination, bytes.Repeat([]byte{byte('a' + i)}, 200), "reply", relay)
	}
	// The native observer publishes after delivery. A packet reaching
	// the client does not itself prove that both receipts are queued.
	until := time.Now().Add(300 * time.Millisecond)
	batch := DrainScopedEnhancementUDPOutcomes(1)
	for len(batch) == 0 && time.Now().Before(until) {
		time.Sleep(time.Millisecond)
		batch = DrainScopedEnhancementUDPOutcomes(1)
	}
	if len(batch) != 1 {
		t.Fatal("missing first reply")
	}
	u := batch[0].(*ScopedEnhancementUDPOutcome)
	for !ScopedEnhancementUDPObservationPending() && time.Now().Before(until) {
		time.Sleep(time.Millisecond)
	}
	if !ScopedEnhancementUDPObservationPending() {
		t.Fatal("missing other reply")
	}
	if !u.DatagramObservationPending() {
		t.Fatal("live reply was discarded")
	}
	withdrawObservationNetwork(t, u.session)
	if u.DatagramObservationPending() || u.settled.Load() {
		t.Error("old reply retried or acknowledged")
	}
	if len(DrainScopedEnhancementUDPObservations(1)) != 0 || ScopedEnhancementUDPObservationPending() {
		t.Fatal("retired UDP association kept the worker awake")
	}
}
