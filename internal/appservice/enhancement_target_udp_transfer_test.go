package appservice

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

type udpWindowTestWitness struct {
	*scopedDatagramTestWitness
	ticket  *RuntimeEnhancementTargetSelectionTicket
	windows []RuntimeEnhancementDatagramWindow
	timeout bool
}

func (w *udpWindowTestWitness) DatagramSelectionTicket() *RuntimeEnhancementTargetSelectionTicket {
	return w.ticket
}
func (w *udpWindowTestWitness) DatagramWindows() []RuntimeEnhancementDatagramWindow { return w.windows }
func (w *udpWindowTestWitness) TargetQUICInitialTimeout() (RuntimeEnhancementTargetDatagramExchange, bool) {
	return w.exchange, w.timeout
}

func udpTestWindows(at int64, rate uint64) []RuntimeEnhancementDatagramWindow {
	var rows []RuntimeEnhancementDatagramWindow
	for i := int64(0); i < 3; i++ {
		rows = append(rows, RuntimeEnhancementDatagramWindow{Sequence: i + 1, StartedUnixNS: at*1e6 + i*int64(time.Second), ElapsedNS: int64(time.Second), DownloadBytes: rate, DownloadPackets: 16, UploadBytes: 64, UploadPackets: 1})
	}
	return rows
}

func TestEstablishedDatagramQualificationBoundaries(t *testing.T) {
	const at int64 = 10000
	for _, tc := range []struct {
		name                string
		adjust              func([]RuntimeEnhancementDatagramWindow)
		qualified, collapse bool
	}{
		{"65536", func(w []RuntimeEnhancementDatagramWindow) { w[2].DownloadBytes = 21536 }, true, false},
		{"65535", func(w []RuntimeEnhancementDatagramWindow) { w[2].DownloadBytes = 21535 }, false, false},
		{"900", func(w []RuntimeEnhancementDatagramWindow) { w[1].DownloadBytes = 900 * 24; w[1].DownloadPackets = 24 }, true, false},
		{"899", func(w []RuntimeEnhancementDatagramWindow) { w[1].DownloadBytes = 899 * 24; w[1].DownloadPackets = 24 }, false, false},
		{"overflow", func(w []RuntimeEnhancementDatagramWindow) {
			w[1].DownloadBytes = math.MaxUint64
			w[1].DownloadPackets = math.MaxUint64 / 2
		}, false, false},
		{"gap", func(w []RuntimeEnhancementDatagramWindow) { w[2].Sequence++ }, false, false},
		{"partial", func(w []RuntimeEnhancementDatagramWindow) { w[2].ElapsedNS-- }, false, false},
		{"empty-upload-packets", func(w []RuntimeEnhancementDatagramWindow) { w[1].UploadBytes = 0; w[1].UploadPackets = 100 }, true, false},
		{"empty-datagrams-lower-mean", func(w []RuntimeEnhancementDatagramWindow) { w[1].DownloadPackets = 25 }, false, false},
		{"zero-packets", func(w []RuntimeEnhancementDatagramWindow) { w[1].DownloadPackets = 0 }, false, false},
		{"upload", func(w []RuntimeEnhancementDatagramWindow) { w[2].UploadBytes = w[2].DownloadBytes + 1 }, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := udpTestWindows(at, 22000)
			tc.adjust(w)
			seg, atCollapse := qualifyDatagramWindows(w, at, at, at+3000)
			if (len(seg) > 0) != tc.qualified || (atCollapse > 0) != tc.collapse {
				t.Fatal(seg, atCollapse)
			}
		})
	}
}

func TestDatagramSixAssociationsRankPriorsRetirementAndFreshness(t *testing.T) {
	for _, reason := range []string{"udp_upload_dominant", routing.TargetFailureQUICInitialTimeout} {
		t.Run(reason, func(t *testing.T) { verifyDatagramCohorts(t, reason) })
	}
}
func verifyDatagramCohorts(t *testing.T, reason string) {
	dir := t.TempDir()
	f := newSpeedTestFixture(t, dir)
	defer f.svc.Close()
	db := f.learner.private.core.history.db
	count := func(protocol string) int {
		var n int
		if err := db.QueryRow("SELECT count(*) FROM core_speed_prior WHERE protocol=?", protocol).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	trainSpeedTestPair(t, &f, 64<<10, 512<<10)
	tcpPriors := count("tcp")
	if tcpPriors == 0 {
		t.Fatal("missing exact TCP control cohort")
	}
	f.reader = enhancementResumeAdmit(t, f.svc, f.lease.Binding().ProfileID, f.reader, time.UnixMilli(f.clock.Load()))
	f.query.Target.Identity.Protocol = routing.TargetUDP
	speedTestCollection(t, &f, speedPriorHash("same boot, network, and DNS"))
	fresh := func(i int, stage string) *udpWindowTestWitness {
		_, ticket := f.prepare(t)
		at := f.clock.Add(2)
		c := f.admission.facts.CandidateChains[i]
		id := fmt.Sprintf("native-scoped-udp-v1:%d", at)
		facts := RuntimeEnhancementTargetOutcome{Query: f.query, CandidateIdentity: c.CandidateIdentity, AttemptID: id, Kind: stage, StartedAtUnixMS: at - 1, ObservedAtUnixMS: at,
			NativeChain: c.NativeChain, AdapterChain: c.NativeChain.Metadata().AdapterChain, RequestedAddress: "8.8.8.12", UploadBytes: 100, DownloadBytes: 1500}
		x := RuntimeEnhancementTargetDatagramExchange{AttemptID: id, CandidateIdentity: c.CandidateIdentity, StartedAtUnixMS: at - 1, ObservedAtUnixMS: at,
			SentBytes: 100, ReceivedBytes: 1500, PeerIP: facts.RequestedAddress, PeerPort: 443, FirstReplyElapsedMS: 1, QUICInitialState: "quic_v1_initial", QUICInitialAttemptCount: 1}
		timeout := stage == routing.TargetFailureQUICInitialTimeout
		if timeout {
			x.ReceivedBytes, x.FirstReplyElapsedMS, facts.DownloadBytes = 0, 0, 0
		}
		return &udpWindowTestWitness{scopedDatagramTestWitness: &scopedDatagramTestWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: f.lease, current: true, facts: facts}, exchange: x, matched: !timeout}, ticket: ticket, timeout: timeout}
	}
	ingest := func(w *udpWindowTestWitness, want int) {
		t.Helper()
		r, err := f.learner.Ingest(t.Context(), []RuntimeEnhancementTargetOutcomeWitness{w})
		if err != nil || int(r.Accepted) != want {
			_, detail := w.ticket.CurrentWithContextAndReason(t.Context())
			t.Fatalf("ingest %s/%s/%d = %+v %v, ticket %s, issued %d until %d now %d", w.facts.Kind, w.facts.CandidateIdentity, len(w.windows), r, err, detail, w.ticket.private.issued, w.ticket.private.until, f.clock.Load())
		}
	}
	read := func() RuntimeEnhancementTargetCacheEntry {
		r, err := f.svc.ReadRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{ProfileID: f.lease.Binding().ProfileID, Target: &f.query.Target.Identity, NowUnixMS: f.clock.Load()})
		if err != nil || len(r.Entries) != 1 {
			t.Fatal(r, err)
		}
		return r.Entries[0]
	}
	for i, rate := range []uint64{64 << 10, 512 << 10} {
		for j := 0; j < 3; j++ {
			w := fresh(i, "datagram_bidirectional")
			ingest(w, 1)
			w.windows = udpTestWindows(w.facts.ObservedAtUnixMS, rate)
			f.clock.Add(3000)
			ingest(w, 1)
			ingest(w, 0)
			row := read()
			if row.Transfer == nil || len(row.DatagramAttempts) != 3*i+j+1 || row.Transfer.Trial != nil {
				t.Fatalf("unexpected combined evidence: %+v", row)
			}
			if i+j < 3 && (row.Transfer.State != "collecting" || count("udp") != 0) {
				t.Fatal("incomplete cohorts compared", row.Transfer)
			}
		}
	}
	var stored runtimeEnhancementTargetCacheStoredEntry
	for _, e := range f.svc.stateStore().state.RuntimeScopedTargetCache.Entries {
		if e.Key.Target.Protocol == routing.TargetUDP {
			stored = e
		}
	}
	if stored.UDPTransfer == nil {
		t.Fatal("missing persisted UDP cohort")
	}
	if validateUDPTransferLedger(stored) != nil {
		t.Fatal("positive persisted cohort failed validation")
	}
	for _, corrupt := range []func(*udpTransferSample){
		func(s *udpTransferSample) { s.MatchedAtUnixMS++ }, func(s *udpTransferSample) { s.Windows[1].DownloadPackets = s.Windows[1].DownloadBytes },
		func(s *udpTransferSample) { s.Sample.RequestedAddress = "127.0.0.1" }, func(s *udpTransferSample) { s.Sample.AdapterChain = []string{"different"} },
	} {
		bad := stored
		bad.UDPTransfer = cloneUDPTransferLedger(stored.UDPTransfer)
		corrupt(&bad.UDPTransfer.Paths[0].Samples[0])
		if validateUDPTransferLedger(bad) == nil {
			t.Fatal("corrupt UDP input admitted")
		}
	}
	ranked, ticket := f.prepare(t)
	if read().Transfer.State != "comparison_ready" || ranked.Plan.ReasonCode != routing.RoutePlanReasonTargetTransfer || ranked.OrderedCandidateIdentities[0] != f.query.Candidates[1].Identity {
		t.Fatal("qualified UDP comparison absent", ranked, read().Transfer)
	}
	if count("udp") == 0 || count("tcp") != tcpPriors {
		t.Fatal("UDP prior isolation failed")
	}
	if reason == "udp_upload_dominant" {
		upload := fresh(1, "datagram_bidirectional")
		ingest(upload, 1)
		upload.windows = udpTestWindows(upload.facts.ObservedAtUnixMS, 512<<10)
		upload.windows[1].UploadBytes = upload.windows[1].DownloadBytes + 1
		f.clock.Add(3000)
		ingest(upload, 1)
		view := read().Transfer
		if view.State != "preference_retired" || view.Withdrawal.ReasonCode != reason || count("udp") != 0 || count("tcp") != tcpPriors || ticket.Current() {
			t.Fatal("upload collapse", view, count("udp"))
		}
		ingest(upload, 0)
		f.clock.Add(defaultTransferDecisionTTLMS)
		now := f.clock.Load()
		local := f.learner.private.cache.view.Load().entries[ticket.private.key]
		if udpTransferComparison(ticket.private.key, local.udpTransfer, now) != nil || len(local.udpTransfer.path(f.query.Candidates[1].Identity).Samples) != 0 {
			t.Fatal("retirement expiry restored stale samples")
		}
		return
	}
	eligible := fresh(0, "datagram_bidirectional")
	if _, ok := f.learner.AdmitEstablishedDatagram(t.Context(), eligible); !ok {
		t.Fatal("current established datagram rejected")
	}
	eligible.facts.RequestedAddress = "8.8.8.90"
	if _, ok := f.learner.AdmitEstablishedDatagram(t.Context(), eligible); ok {
		t.Fatal("peer substitution")
	}
	eligible.facts.RequestedAddress = eligible.exchange.PeerIP
	eligible.facts.NativeChain = f.admission.facts.CandidateChains[1].NativeChain
	if _, ok := f.learner.AdmitEstablishedDatagram(t.Context(), eligible); ok {
		t.Fatal("native chain substitution")
	}
	eligible.ticket = nil
	if _, ok := f.learner.AdmitEstablishedDatagram(t.Context(), eligible); ok {
		t.Fatal("missing original ticket")
	}
	first := fresh(1, routing.TargetFailureQUICInitialTimeout)
	reset := fresh(1, "datagram_bidirectional")
	next := fresh(1, routing.TargetFailureQUICInitialTimeout)
	final := fresh(1, routing.TargetFailureQUICInitialTimeout)
	held := fresh(1, "datagram_bidirectional")
	ingest(first, 1)
	ingest(first, 0)
	if read().Transfer.State == "preference_retired" {
		t.Fatal("duplicate timeout retired cohort")
	}
	ingest(reset, 1)
	ingest(next, 1)
	if read().Transfer.State == "preference_retired" {
		t.Fatal("matching reply did not reset timeout sequence")
	}
	ingest(final, 1)
	if read().Transfer.State != "preference_retired" || count("udp") != 0 || count("tcp") != tcpPriors || ticket.Current() {
		t.Fatal("retirement left executable UDP preference or prior", read().Transfer.State, count("udp"), ticket.Current())
	}
	w := held
	ingest(w, 1)
	w.windows = udpTestWindows(w.facts.ObservedAtUnixMS, 512<<10)
	f.clock.Add(3000)
	ingest(w, 0)
	if len(read().Transfer.Paths) != 1 {
		t.Fatal("quarantined branch sampled")
	}
	if err := f.svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	service := newServiceWithStore(reopened)
	defer service.Close()
	target := f.query.Target.Identity
	page, err := service.ReadRuntimeEnhancementTargetCache(t.Context(), RuntimeEnhancementTargetCacheRequest{ProfileID: f.lease.Binding().ProfileID, Target: &target, NowUnixMS: f.clock.Load()})
	if err != nil || len(page.Entries) != 1 || page.Entries[0].Transfer == nil || page.Entries[0].Transfer.State != "preference_retired" {
		t.Fatal("lost UDP retirement on reopen", page, err)
	}

}

func TestUDPTimeoutGuardSpansOnlyMatchingGrantNetworkTargetAndBranch(t *testing.T) {
	key := runtimeEnhancementLearningKey{Target: routing.TargetIdentity{Protocol: routing.TargetUDP, Kind: routing.TargetDomain, Value: "download.example", Port: 443, Family: routing.TargetFamilyAny}}
	key.Scope.RecordSHA256 = speedPriorHash("grant")
	key.Scope.Network.OpaqueID = "network"
	c := routing.ScopedNativeRankCandidate{Identity: "branch", Direction: "proxy", SemanticSHA256: speedPriorHash("chain")}
	other := key
	other.BindingOrdinal = 2
	ledger := &udpTransferLedger{Original: c.Identity, Paths: []udpTransferPath{{Identity: c.Identity, LastAtUnixMS: 1000, LastAttempt: "native-1", LastKind: routing.TargetFailureQUICInitialTimeout}}}
	view := &runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{other: {candidates: []routing.ScopedNativeRankCandidate{c}, udpTransfer: ledger}}}
	if datagramBranchGuard(view, key, c).LastAttempt != "native-1" {
		t.Fatal("same branch on another occurrence lost verified timeout")
	}
	for _, mutate := range []func(*runtimeEnhancementLearningKey, *routing.ScopedNativeRankCandidate){
		func(k *runtimeEnhancementLearningKey, _ *routing.ScopedNativeRankCandidate) {
			k.Target.Protocol = routing.TargetTCP
		},
		func(k *runtimeEnhancementLearningKey, _ *routing.ScopedNativeRankCandidate) {
			k.Scope.Network.Generation++
		},
		func(k *runtimeEnhancementLearningKey, _ *routing.ScopedNativeRankCandidate) {
			k.Scope.RecordSHA256 = speedPriorHash("another grant")
		},
		func(_ *runtimeEnhancementLearningKey, c *routing.ScopedNativeRankCandidate) {
			c.SemanticSHA256 = speedPriorHash("another branch")
		},
	} {
		k, branch := key, c
		mutate(&k, &branch)
		if datagramBranchGuard(view, k, branch).LastAttempt != "" {
			t.Fatal("foreign guard", k, branch)
		}
	}
}
