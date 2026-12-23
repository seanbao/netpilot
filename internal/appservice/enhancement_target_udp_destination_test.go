package appservice

import (
	"fmt"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestDatagramTransferDestinationRotation(t *testing.T) {
	f := newSpeedTestFixture(t, t.TempDir())
	defer f.svc.Close()
	f.query.Target.Identity.Protocol = routing.TargetUDP
	now := f.clock.Load()
	key, ok := f.learner.private.key(f.lease, f.query, now)
	if !ok {
		t.Fatal("missing learning scope")
	}
	e, err := f.learner.private.newEntry(key, f.query, now)
	if err != nil {
		t.Fatal(err)
	}
	view := &runtimeEnhancementTargetLearningView{}
	sample := func(index int, at int64, peer string, fake bool) {
		t.Helper()
		c := f.admission.facts.CandidateChains[index]
		w := &establishedDatagram{
			capture:  runtimeScopedNativeChainCapture{custody: c.NativeChain, metadata: c.NativeChain.Metadata()},
			windows:  udpTestWindows(at, []uint64{64 << 10, 512 << 10}[index]),
			exchange: RuntimeEnhancementTargetDatagramExchange{ObservedAtUnixMS: at, PeerIP: peer},
		}
		facts := RuntimeEnhancementTargetOutcome{Query: f.query, AttemptID: fmt.Sprintf("native-scoped-udp-v1:%d", at),
			Kind: "datagram_bidirectional", StartedAtUnixMS: at - 1, ObservedAtUnixMS: at, CandidateIdentity: c.CandidateIdentity,
			AdapterChain: w.capture.metadata.AdapterChain, NativeChain: c.NativeChain, RequestedAddress: peer, DestinationIsFakeIP: fake}
		now = max(now, at+3000)
		e, _ = applyDatagramTransfer(view, e, key, facts, w, now)
	}
	const oldPeer, currentPeer = "8.8.8.12", "8.8.8.13"
	for range defaultTransferSamplesPerPath {
		sample(0, now+1, oldPeer, false)
	}
	sample(1, now+1, oldPeer, false)
	late := now + 1
	sample(1, now+2, currentPeer, false)
	sample(1, late, oldPeer, false)
	sample(1, now+1, currentPeer, false)
	if scopedEntryComparison(e, key, now) != nil {
		t.Fatal("two new associations and an old destination cannot establish throughput")
	}
	sample(1, now+1, currentPeer, false)
	cmp := scopedEntryComparison(e, key, now)
	if cmp == nil || cmp.RequestedDestinationRelation != routing.TransferChangedRequestedDestination {
		t.Fatal("three fresh associations on one new endpoint did not permit the stricter cross-path comparison", cmp)
	}
	sample(1, now+1, currentPeer, true)
	if scopedEntryComparison(e, key, now) != nil {
		t.Fatal("fake address reused real-origin throughput evidence")
	}
	for range 4 {
		sample(1, now+1, currentPeer, true)
	}
	cmp = scopedEntryComparison(e, key, now)
	if cmp == nil || cmp.RequestedDestinationRelation != routing.TransferOriginUnobserved || len(e.udpTransfer.path(f.query.Candidates[1].Identity).Samples) != defaultTransferSamplesPerPath {
		t.Fatal("new fake-IP observations must remain bounded and unconfirmed at the origin", cmp)
	}
}
