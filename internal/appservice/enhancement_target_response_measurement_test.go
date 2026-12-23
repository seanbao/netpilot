package appservice

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

func responseMeasurementFixture(t *testing.T) (*runtimeEnhancementTargetLearner, runtimeEnhancementTargetLearningEntry, *runtimeScopedTransferFlow, RuntimeEnhancementTargetOutcome) {
	t.Helper()
	p, e, f, x := shortExplorationFixture(t)
	for i := range e.responseStarts {
		s := &e.responseStarts[i]
		s.StartedAtUnixMS = x.ObservedAtUnixMS - int64(3-i)*1000
		s.ElapsedMS = 35
		s.ObservedAtUnixMS = s.StartedAtUnixMS + int64(s.ElapsedMS)
		s.InitialDataMS = 470
	}
	x.Kind = "transport_progress"
	x.UploadBytes, x.DownloadBytes = 512, 728<<10
	x.Windows = []RuntimeEnhancementTransferWindow{{Sequence: 1, UploadEndBytes: int64(x.UploadBytes), DownloadEndBytes: int64(x.DownloadBytes)}}
	return p, e, f, x
}

func TestDeliveryPressureOnlyRequestsFreshRealIO(t *testing.T) {
	_, e, _, in := responseMeasurementFixture(t)
	now := in.ObservedAtUnixMS
	path := routing.BoundPathRef{Type: routing.PathTypeDirect, GraphGeneration: 1}
	target := in.Query.Target.Identity
	e.nativeAuthenticated = true
	e.snapshot.Limits = routing.DefaultTargetEvidenceLimits()
	dial := routing.TargetEvidenceRecord{Key: routing.TargetEvidenceKey{Path: path, Target: target, Level: routing.TargetEvidenceDial}, Events: make([]routing.TargetObservation, 8), Summary: routing.TargetEvidenceSummary{LastObservedUnixMS: now - 20, ValidUntilUnixMS: now + 200}}
	body := dial
	body.Key.Level = routing.TargetEvidenceBidirectional
	body.Summary.LastObservedUnixMS = now - 21
	e.snapshot.Records = []routing.TargetEvidenceRecord{dial, body}
	if !e.deliveryAtRisk(target, path, now) {
		t.Fatal("packed history ahead of its replies was ignored")
	}
	if e.deliveryAtRisk(target, routing.BoundPathRef{}, now) || e.deliveryAtRisk(target, path, now+201) {
		t.Fatal("unrelated or expired evidence triggered observation")
	}
	e.snapshot.Records[1].Summary.LastObservedUnixMS = now - 19
	if e.deliveryAtRisk(target, path, now) {
		t.Fatal("an up-to-date reply asked for extra windows")
	}
	e.snapshot.Records = e.snapshot.Records[:1]
	e.snapshot.Records[0].Events = dial.Events[:7]
	if e.deliveryAtRisk(target, path, now) {
		t.Fatal("quiet ledger was treated as full")
	}
	e.snapshot.Records[0] = dial
	e.nativeAuthenticated = false
	if e.deliveryAtRisk(target, path, now) {
		t.Fatal("untrusted history affected the reader")
	}
	if e.shortBudget != nil || e.shortOffer != nil {
		t.Fatal("the reporting hint issued a trial")
	}
}

func TestInitialBlockTimingCollapsesOverlappingIntervals(t *testing.T) {
	rows := []runtimeScopedResponseStart{{StartedAtUnixMS: 100, ObservedAtUnixMS: 120, InitialDataMS: 400}, {StartedAtUnixMS: 300, ObservedAtUnixMS: 315, InitialDataMS: 350}, {StartedAtUnixMS: 550, ObservedAtUnixMS: 565, InitialDataMS: 210}}
	if independentInitialData(slices.Clone(rows)) {
		t.Fatal("one overlapping burst counted as three")
	}
	rows[1].StartedAtUnixMS, rows[1].ObservedAtUnixMS = 880, 890
	if !independentInitialData(slices.Clone(rows)) {
		t.Fatal("three independent deliveries in a different close order were ignored")
	}
}

func TestResponseMeasurementNeedsIndependentAuthorizedDemand(t *testing.T) {
	for _, kind := range []string{"real", "earlier", "terminal", "handshake", "overlap", "reordered", "mixed", "stale", "fast", "no-grant", "other-rule", "bad-window", "no-reply", "upload", "latency-only", "download", "io", "fallback", "withdrawn", "pending"} {
		t.Run(kind, func(t *testing.T) {
			p, e, f, x := responseMeasurementFixture(t)
			now := x.ObservedAtUnixMS
			first := &e.responseStarts[0]
			allowed := false
			switch kind {
			case "real":
				allowed = true
			case "earlier":
				allowed = true
				for i := range e.responseStarts {
					r := &e.responseStarts[i]
					r.ElapsedMS = 196
					r.InitialDataMS = 0
					r.ObservedAtUnixMS = r.StartedAtUnixMS + 196
				}
			case "terminal":
				allowed = true
				x.Kind = "transport_closed"
				x.Windows[0].Terminal = true
			case "handshake":
				allowed = true
				x.Selection.ActualAttemptLane = "tls_hello_race"
			case "overlap":
				for i := range e.responseStarts {
					r := &e.responseStarts[i]
					r.StartedAtUnixMS = now - 1000 + int64(i)*195
					r.ObservedAtUnixMS = r.StartedAtUnixMS + 35
				}
			case "reordered":
				x.AttemptID = first.AttemptID
			case "mixed":
				first.InitialDataMS = 0
			case "stale":
				now += 4000
			case "fast":
				first.InitialDataMS = 75
			case "no-grant":
				no := false
				f.lease.private.binding.Permissions.ProxyToDirect = &no
			case "other-rule":
				x.Query.BindingOrdinal++
			case "bad-window":
				x.Windows[0].DownloadEndBytes--
			case "no-reply":
				x.Windows[0].DownloadEndBytes = 0
				x.DownloadBytes = 0
			case "upload":
				x.UploadBytes = 300 << 10
				x.Windows[0].UploadEndBytes = int64(x.UploadBytes)
			case "latency-only":
				x.Selection.ActualAttemptLane = "tls_hello_race"
				for i := range e.responseStarts {
					e.responseStarts[i].InitialDataMS = 0
					e.responseStarts[i].ElapsedMS = 220
				}
			case "download":
				x.ClosedBulkProgress = true
			case "io":
				x.CloseFailed = true
			case "fallback":
				x.Selection.ActualAttemptLane = "ordered_prebusiness_fallback"
			case "withdrawn":
				e.bulkActivity = &scopedBulkActivity{at: now - 2, until: now + 30}
			case "pending":
				e.shortOffer = &runtimeShortExplorationOffer{candidate: "HK", issued: now - 1, until: now + 2000}
			}
			before := slices.Clone(e.responseStarts)
			next := p.stageShortExploration(e, f, x, now, nil)
			if !slices.EqualFunc(before, e.responseStarts, func(a, b runtimeScopedResponseStart) bool {
				return a.ElapsedMS == b.ElapsedMS && a.InitialDataMS == b.InitialDataMS && a.ObservedAtUnixMS == b.ObservedAtUnixMS
			}) {
				t.Fatal("scoring mutated the source ledger")
			}
			if !allowed {
				if next.shortOffer != e.shortOffer || next.shortBudget != nil {
					t.Fatal("spent a trial without sufficient demand or authority")
				}
				return
			}
			o := next.shortOffer
			if o == nil || o.candidate != "DIRECT" || o.measure == measureNone || o.until > now+responseComparisonTTLMS || next.shortBudget.Reserved[2] != 1 {
				t.Fatal("missing bounded trial", o)
			}
			if kind == "earlier" && o.measure != measureFirstReply || kind != "earlier" && o.measure != measureInitialData {
				t.Fatal("wrong phase", o.measure)
			}
			again := p.stageShortExploration(next, f, x, now, nil)
			if again.shortOffer != o || again.shortBudget != next.shortBudget {
				t.Fatal("duplicate receipt changed the reservation")
			}
		})
	}
}

func TestResponseMeasurementCompletionBelongsToOriginalTicketAndPhase(t *testing.T) {
	o := &runtimeShortExplorationOffer{issued: 500, original: "US", candidate: "DIRECT", measure: measureInitialData, until: 30500}
	o.claimedAt.Store(1000)
	e := runtimeEnhancementTargetLearningEntry{shortOffer: o}
	receipt := shortAttemptReceipt{offer: o}
	x := shortAttemptFacts(o, "a", "transport_progress", 1010)
	e.observeShortAttempt(receipt, x)
	probe := runtimeScopedResponseStart{explored: true, CandidateIdentity: "DIRECT", AttemptID: "a", ElapsedMS: 9, StartedAtUnixMS: 1000, ObservedAtUnixMS: 1009, ValidUntilUnixMS: 31000}
	for _, kind := range []string{"first-only", "later", "earlier", "unrelated", "expired", "same-target", "normal"} {
		t.Run(kind, func(t *testing.T) {
			row := probe
			row.InitialDataMS = 80
			switch kind {
			case "first-only":
				row.InitialDataMS = 0
			case "earlier":
				row.ObservedAtUnixMS = 999
			case "unrelated":
				row.AttemptID = "b"
			case "expired":
				row.ValidUntilUnixMS = 1095
			case "same-target":
				row.CandidateIdentity = "US"
			case "normal":
				row.explored = false
			}
			next := e
			next.responseStarts = []runtimeScopedResponseStart{row}
			if next.awaitingShortResult(1100) != (kind != "later") || next.shortAttempt.terminal {
				t.Fatal("incorrect release or fabricated terminal", next.shortAttempt)
			}
		})
	}
}

func TestResponseMeasurementEnrichesOneSampleWithoutExtendingTTL(t *testing.T) {
	var e runtimeEnhancementTargetLearningEntry
	e.snapshot.Limits.TTLMS = 300000
	q := RuntimeEnhancementTargetQuery{}
	q.Target.DNSValidUntilUnixMS = 21000
	timing := RuntimeEnhancementResponseStartTiming{AttemptID: "one", CandidateIdentity: "A", StartedAtUnixMS: 1000, FinishedAtUnixMS: 1050, Elapsed: 50 * time.Millisecond}
	if got := e.retainResponseStart(timing, q, 1100); got != measureFirstReply {
		t.Fatal("missing first reply", got)
	}
	old := e
	timing.InitialDataElapsed = 140 * time.Millisecond
	q.Target.DNSValidUntilUnixMS = 91000
	if got := e.retainResponseStart(timing, q, 1200); got != measureInitialData {
		t.Fatal("missing byte crossing", got)
	}
	timing.InitialDataElapsed = time.Second
	if got := e.retainResponseStart(timing, q, 2500); got != measureNone || len(e.responseStarts) != 1 || e.responseStarts[0].InitialDataMS != 140 || e.responseStarts[0].ValidUntilUnixMS != 21000 || old.responseStarts[0].InitialDataMS != 0 {
		t.Fatal("duplicate changed timestamp, deadline or prior view")
	}
	if e.nextObservation(2600) != measureInitialData || e.nextObservation(21000) != measureFirstReply {
		t.Fatal("stale observation changed the next capture")
	}
	// A different candidate, older attempt or unverified retry cannot renew
	// the same sample even if its public timing happens to be identical.
	changed := timing
	changed.FinishedAtUnixMS++
	if got := old.retainResponseStart(changed, q, 3000); got != measureNone || old.responseStarts[0].InitialDataMS != 0 {
		t.Fatal("unrelated timing enriched original response")
	}
	tkt := &RuntimeEnhancementTargetSelectionTicket{private: &runtimeScopedSelectionTicket{observation: measureInitialData}}
	if after, data := tkt.ResponseObservation(); after != promptFirstResponseMS*time.Millisecond || !data {
		t.Fatal(after, data)
	}
	tkt.private.shortOffer = &runtimeShortExplorationOffer{measure: measureInitialData}
	if after, data := tkt.ResponseObservation(); after != time.Nanosecond || !data {
		t.Fatal(after, data)
	}
	tkt.private.observation = measureNone
	if after, _ := tkt.ResponseObservation(); after != 0 {
		t.Fatal("unqualified ticket asked for an early observation")
	}
}

func TestResponseRecheckPrecedesCoverageOnRealProgress(t *testing.T) {
	for _, phase := range []responseMeasurement{measureFirstReply, measureInitialData} {
		p, e, f, x := shortRecheckFixture(t)
		now := x.ObservedAtUnixMS
		x.Kind = "transport_progress"
		x.UploadBytes = 220
		x.DownloadBytes = 65536
		x.Windows = []RuntimeEnhancementTransferWindow{{Sequence: 1, UploadEndBytes: int64(x.UploadBytes), DownloadEndBytes: int64(x.DownloadBytes)}}
		if phase == measureInitialData {
			for i := range e.responseStarts {
				r := &e.responseStarts[i]
				r.InitialDataMS = r.ElapsedMS
				r.ElapsedMS = 10
				r.ObservedAtUnixMS = r.StartedAtUnixMS + 10
			}
		}
		next := p.stageShortExploration(e, f, x, now, nil)
		o := next.shortOffer
		if o == nil || o.recheck == nil || o.measure != phase || o.candidate != "DIRECT" || next.shortBudget.Rechecks != 1 || !o.recheck.current(next, o.candidate, now) {
			t.Fatal("unmeasured sibling displaced a proven change", phase, o)
		}
		// A different window on the original socket may not retry this debit.
		f.shortRetry = &runtimeShortExplorationRetry{offer: o, budget: next.shortBudget}
		next.shortOffer = nil
		x.Windows[0].Sequence = 2
		if got := p.stageShortExploration(next, f, x, now+1, nil); got.shortOffer != nil {
			t.Fatal("different progress window reclaimed a prior reservation")
		}
		x.Windows[0].Sequence = 1
		if got := p.stageShortExploration(next, f, x, now+1, nil); got.shortOffer != o || got.shortBudget != next.shortBudget {
			t.Fatal("retry lost its original identity or paid again")
		}
	}
}

func TestInitialDataChangeRequiresItsOwnIndependentRounds(t *testing.T) {
	for _, kind := range []string{"slower", "faster", "transient", "burst", "few"} {
		t.Run(kind, func(t *testing.T) {
			samples := shortChangeSamples(t, "US", 5000, 22, 22, 22, 22, 22, 22, 22, 22, 22, 22)
			for i := range samples {
				v := &samples[i]
				v.InitialDataMS = 70
				if i >= 7 {
					v.InitialDataMS = 420
				}
				switch kind {
				case "faster":
					v.InitialDataMS = 490 - v.InitialDataMS
				case "transient":
					if i == 8 {
						v.InitialDataMS = 71
					}
				case "burst":
					if i >= 7 {
						v.StartedAtUnixMS = 8500 + int64(i)*30
						v.ObservedAtUnixMS = v.StartedAtUnixMS + 22
					}
				case "few":
					if i >= 3 && i < 9 {
						v.InitialDataMS = 0
					}
				}
			}
			got := currentResponseTimings(slices.Clone(samples))
			expected := len(samples)
			if kind == "slower" || kind == "faster" {
				expected = 3
			}
			if len(got) != expected || got[0].AttemptID != samples[len(samples)-expected].AttemptID || got[0].ElapsedMS != 22 || got[0].ObservedAtUnixMS != got[0].StartedAtUnixMS+22 {
				t.Fatal("failed to isolate delivery phase without rewriting response waits", len(got), expected)
			}
		})
	}
}

func TestSteadyRecheckBudgetsOnlyTheAdditionalWait(t *testing.T) {
	for _, tc := range []struct {
		peer, baseline uint32
		reject         bool
	}{
		{475, 155, false}, {620, 155, false}, {621, 155, true}, {2000, 155, true}, {16, 80, false}, {1, 0, true},
	} {
		if exceedsRecheckCost(tc.peer, tc.baseline) != tc.reject {
			t.Fatalf("cost comparison changed for %d/%d", tc.peer, tc.baseline)
		}
	}
	for _, tc := range []struct {
		prior uint32
		want  bool
	}{{475, true}, {800, false}} {
		p, e, f, x, peer := steadyReviewFixture(t, false)
		for i := range e.responseStarts {
			s := &e.responseStarts[i]
			if s.CandidateIdentity == peer {
				s.ElapsedMS = tc.prior
				s.ObservedAtUnixMS = s.StartedAtUnixMS + int64(tc.prior)
			}
		}
		next := p.stageShortExploration(e, f, x, x.ObservedAtUnixMS, nil)
		got := next.shortOffer != nil && next.shortOffer.candidate == peer
		if got != tc.want {
			t.Fatal("unexpected stale route comparison", tc.prior, got)
		}
	}
}

func TestSteadyRecheckSpacesRecentLossWithoutDelayingRecovery(t *testing.T) {
	for _, mode := range []string{"fresh", "old", "competitive", "one good reply"} {
		t.Run(mode, func(t *testing.T) {
			p, e, f, x, peer := steadyReviewFixture(t, false)
			now := x.ObservedAtUnixMS
			// In the ordinary recheck budget (less than four primary
			// waits), but still much slower than every primary response.
			seen := make(map[string]int64)
			for i := range e.responseStarts {
				name := e.responseStarts[i].CandidateIdentity
				if name == x.Query.OriginalCandidateIdentity {
					continue
				}
				at := now - 8000 + seen[name]*800
				if mode == "old" {
					at -= shortTrialSpacingMS
				}
				wait := uint32(565)
				if name == peer && (mode == "competitive" || mode == "one good reply" && seen[name] == 1) {
					wait = 167
				}
				e.responseStarts[i] = shortChangeSamples(t, name, at, wait)[0]
				seen[name]++
			}
			next := p.stageShortExploration(e, f, x, now, nil)
			if mode == "fresh" {
				if next.shortOffer != nil || next.shortBudget.Rechecks != 0 {
					t.Fatal("immediately retried a recent loss")
				}
				return
			}
			o := next.shortOffer
			if o == nil || o.recheck == nil || o.candidate != peer || !o.recheck.current(next, peer, now) {
				t.Fatal("delayed a competitive or eligible older route")
			}
		})
	}
}

func TestSetupWindowFiltersOnlyExpiringMeasurementsInEveryPhase(t *testing.T) {
	const now, through = int64(4_000), int64(9_050)
	var e runtimeEnhancementTargetLearningEntry
	e.responseStarts = shortChangeSamples(t, "peer", 1000, 5, 70, 80, 90)
	for i := range e.responseStarts {
		sample := &e.responseStarts[i]
		sample.ShortExchangeMS = sample.ElapsedMS + 12
		sample.InitialDataMS = sample.ElapsedMS + 10
		if i == 0 {
			sample.ValidUntilUnixMS = through
		}
		e.proxySetups = append(e.proxySetups, runtimeScopedProxySetup{
			AttemptID: sample.AttemptID, CandidateIdentity: sample.CandidateIdentity, Protocol: "http_connect", RequestedAddress: "same.example:443",
			ObservedAtUnixMS: sample.ObservedAtUnixMS, ValidUntilUnixMS: sample.ValidUntilUnixMS, ElapsedMS: sample.ElapsedMS, chain: sample.chain,
		})
	}
	for _, tc := range []struct {
		cut    int64
		median uint32
		until  int64
		count  uint32
	}{{now, 70, through, 4}, {through, 80, 91500, 3}, {now, 70, through, 4}} {
		row := routing.ScopedNativeRankHealth{Identity: "peer"}
		h := RuntimeEnhancementTargetHealth{ValidUntilUnixMS: 200000}
		projectProxyTiming(e, now, tc.cut, &row, &h)
		projectResponseTiming(e, now, tc.cut, &row, &h)
		v := row.Health
		if v.Initial64KiBSampleCount != tc.count || v.ResponseStartSampleCount != tc.count || v.ProxySetupSampleCount != tc.count || v.ShortExchangeSampleCount != tc.count ||
			v.ProxySetupLatencyP50MS != tc.median || v.ResponseStartWaitingP50MS != tc.median || v.ShortExchangeWaitingP50MS != tc.median+12 || v.Initial64KiBWaitingP50MS != tc.median+10 || h.ValidUntilUnixMS != tc.until {
			t.Fatalf("cut %d: timing=%+v until=%d", tc.cut, v, h.ValidUntilUnixMS)
		}
	}
}

func TestSlowFirstReplyAcrossOfferLifetimes(t *testing.T) {
	for _, tc := range []struct {
		name    string
		spacing int64
		want    bool
	}{
		{"sparse", 16100, true}, {"too-old", 31000, false}, {"normal", 7000, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, e, f, x := responseMeasurementFixture(t)
			now := x.ObservedAtUnixMS
			for i := range e.responseStarts {
				v := &e.responseStarts[i]
				v.StartedAtUnixMS = now - int64(2-i)*tc.spacing - 400
				v.ObservedAtUnixMS = v.StartedAtUnixMS + 240
				v.ElapsedMS, v.InitialDataMS = 240, 0
			}
			out := p.stageShortExploration(e, f, x, now, nil)
			if (out.shortOffer != nil) != tc.want {
				t.Fatal("wrong measurement demand", out.shortOffer)
			}
			if o := out.shortOffer; o != nil && (o.until > now+responseComparisonTTLMS || o.measure != measureFirstReply || o.candidate != "DIRECT") {
				t.Fatal("sparse observations enlarged the trial", o)
			}
			e.responseStarts[0].ValidUntilUnixMS = now
			if p.stageShortExploration(e, f, x, now, nil).shortOffer != nil {
				t.Fatal("expired observations funded an offer")
			}
		})
	}
}

func TestPayloadTimingOnlyEnrichesOneBoundedCleanTerminal(t *testing.T) {
	_, learner, lease, q, _, clock := enhancementLearningFixture(t)
	q.OriginalCandidateIdentity = q.Candidates[0].Identity
	chain := scopedChainCustodyForTest(q.OriginalCandidateIdentity, 1)
	flow := scopedChainOpenedForTest(t, learner, lease, q, clock, "payload", q.OriginalCandidateIdentity, nil, chain)
	for _, kind := range []string{"clean", "too-early", "progress", "missing-initial", "too-small", "large", "upload", "closed-bulk", "failed", "after-window", "out-of-order", "separate-attempt"} {
		t.Run(kind, func(t *testing.T) {
			x := responseStartFirstFacts(flow, 1200*time.Millisecond)
			x.Kind = "transport_closed"
			x.UploadBytes, x.DownloadBytes = 512, 1<<20
			x.Windows[0].Terminal = true
			v := RuntimeEnhancementResponseStartTiming{AttemptID: x.AttemptID, CandidateIdentity: x.CandidateIdentity, StartedAtUnixMS: x.StartedAtUnixMS, FinishedAtUnixMS: x.StartedAtUnixMS + 24, Elapsed: 24 * time.Millisecond, InitialDataElapsed: 150 * time.Millisecond, PayloadElapsed: 994 * time.Millisecond}
			switch kind {
			case "too-early":
				v.PayloadElapsed = v.InitialDataElapsed
			case "progress":
				x.Kind = "transport_progress"
				x.Windows[0].Terminal = false
			case "missing-initial":
				v.InitialDataElapsed = 0
			case "too-small":
				x.DownloadBytes = (512 << 10) - 1
			case "large":
				x.DownloadBytes = 4 << 20
			case "upload":
				x.UploadBytes = 256<<10 + 1
			case "closed-bulk":
				x.ClosedDownloadActivity = true
			case "failed":
				x.CloseFailed = true
			case "after-window":
				v.PayloadElapsed = 1400 * time.Millisecond
			case "out-of-order":
				v.PayloadElapsed = 50 * time.Millisecond
			case "separate-attempt":
				v.AttemptID = "other"
			}
			x.Windows[0].UploadEndBytes = int64(x.UploadBytes)
			x.Windows[0].DownloadEndBytes = int64(x.DownloadBytes)
			w := &responseStartTestWitness{enhancementLearningTestWitness: &enhancementLearningTestWitness{lease: lease, current: true, facts: x}, valid: true, timing: v}
			got, ok := scopedResponseStartTiming(w, x)
			if (ok && got.PayloadElapsed > 0) != (kind == "clean") {
				t.Fatal("body measurement eligibility", ok, got.PayloadElapsed)
			}
		})
	}
}

func TestPayloadPhaseCannotBeRefreshedOrCountOverlappingIntervals(t *testing.T) {
	var e runtimeEnhancementTargetLearningEntry
	e.snapshot.Limits.TTLMS = 300000
	q := RuntimeEnhancementTargetQuery{}
	q.Target.DNSValidUntilUnixMS = 21000
	v := RuntimeEnhancementResponseStartTiming{AttemptID: "sealed", CandidateIdentity: "A", StartedAtUnixMS: 1000, FinishedAtUnixMS: 1050, Elapsed: 50 * time.Millisecond, InitialDataElapsed: 130 * time.Millisecond}
	if e.retainResponseStart(v, q, 1150) != measureInitialData {
		t.Fatal("missing first block")
	}
	first := e
	v.PayloadElapsed = 918 * time.Millisecond
	q.Target.DNSValidUntilUnixMS = 67000
	if e.retainResponseStart(v, q, 2000) != measurePayload {
		t.Fatal("missing payload phase")
	}
	v.PayloadElapsed = time.Second
	if e.retainResponseStart(v, q, 2500) != measureNone || first.responseStarts[0].PayloadMS != 0 || len(e.responseStarts) != 1 || e.responseStarts[0].PayloadMS != 918 || e.responseStarts[0].ValidUntilUnixMS != 21000 {
		t.Fatal("duplicate changed a sealed phase or restored a debit")
	}
	var samples []runtimeScopedResponseStart
	for _, start := range []int64{1000, 1190, 1410} {
		samples = append(samples, runtimeScopedResponseStart{StartedAtUnixMS: start, ObservedAtUnixMS: start + 20, ElapsedMS: 20, InitialDataMS: 125, PayloadMS: 700, ValidUntilUnixMS: 20000})
	}
	if !measureInitialData.independent(samples) || measurePayload.independent(samples) || samples[0].ElapsedMS != 20 {
		t.Fatal("three first blocks are one overlapping larger round")
	}
	for i := range samples {
		samples[i].StartedAtUnixMS = int64((i + 1) * 1000)
		samples[i].ObservedAtUnixMS = samples[i].StartedAtUnixMS + 20
	}
	if !measurePayload.independent(samples) {
		t.Fatal("lost independent body samples")
	}
}

func TestPayloadReturnToOriginalStillChecksOtherDirection(t *testing.T) {
	_, _, f, x := responseMeasurementFixture(t)
	b := f.lease.private.binding
	q := x.Query
	var direct, original routing.ScopedNativeRankCandidate
	for _, c := range q.Candidates {
		if c.Direction == "direct" {
			direct = c
		}
		if c.Identity == q.OriginalCandidateIdentity {
			original = c
		}
	}
	if direct.Identity == "" || original.Identity == "" || !b.allowsCoverage(q, direct.Identity, original, measurePayload) {
		t.Fatal("missing authorized comparison against original")
	}
	no := false
	b.Permissions.ProxyToDirect = &no
	if b.allowsCoverage(q, direct.Identity, original, measurePayload) || b.allowsCoverage(q, "", original, measurePayload) || b.allowsCoverage(q, original.Identity, original, measurePayload) {
		t.Fatal("stale or unrelated source granted a trial")
	}
}

func TestPayloadDemandDefersOnlyWhileRecentIndependentBodiesDominate(t *testing.T) {
	const now = 40000
	end := runtimeScopedResponseStart{AttemptID: "current", StartedAtUnixMS: 39400, ObservedAtUnixMS: 39520, InitialDataMS: 120, ValidUntilUnixMS: 50000}
	for _, kind := range []string{"two", "overlap", "expired", "stale", "out-of-order", "same", "shifted"} {
		t.Run(kind, func(t *testing.T) {
			a, b := end, end
			a.AttemptID, a.StartedAtUnixMS, a.ObservedAtUnixMS, a.PayloadMS = "first", 36100, 36220, 1020
			b.AttemptID, b.StartedAtUnixMS, b.ObservedAtUnixMS, b.PayloadMS = "later", 37700, 37820, 912
			switch kind {
			case "overlap":
				b.StartedAtUnixMS = 36800
			case "expired":
				a.ValidUntilUnixMS = now
			case "stale":
				a.StartedAtUnixMS, a.ObservedAtUnixMS = 9000, 9500
			case "out-of-order":
				b.StartedAtUnixMS = 39300
			case "same":
				b.AttemptID = end.AttemptID
			case "shifted":
				b.PayloadMS = 0
			}
			if got := waitForPayload([]runtimeScopedResponseStart{b, end, a}, end, now); got != (kind == "two") {
				t.Fatal("deferral", got)
			}
		})
	}
}

func TestShortTrialCostUsesCorrespondingDataBoundary(t *testing.T) {
	for _, m := range []responseMeasurement{measureFirstReply, measureInitialData, measurePayload} {
		for _, waits := range [][3]uint32{{120, 130, 170}, {251, 250, 258}, {250, 300, 400}, {300, 280, 250}, {251, 252, 253}} {
			p, e, f, x := responseMeasurementFixture(t)
			for i, w := range waits {
				s := &e.responseStarts[i]
				switch m {
				case measureFirstReply:
					s.ElapsedMS = w
					s.InitialDataMS = 0
					s.ObservedAtUnixMS = s.StartedAtUnixMS + int64(w)
				case measureInitialData:
					s.InitialDataMS = w
				case measurePayload:
					s.InitialDataMS = 59
					s.PayloadMS = w
					x.Kind = "transport_closed"
					x.Windows[0].Terminal = true
				}
			}
			next := p.stageShortExploration(e, f, x, x.ObservedAtUnixMS, nil)
			want := m == measureFirstReply || slices.Min(waits[:]) > 250
			if (next.shortOffer != nil) != want || want && next.shortOffer.measure != m || !want && next.shortBudget != nil {
				t.Fatalf("phase=%d waits=%v offer=%+v budget=%+v", m, waits, next.shortOffer, next.shortBudget)
			}
		}
	}
}

func pacedResponseFixture(t *testing.T, spacing int64) (*runtimeEnhancementTargetLearner, runtimeEnhancementTargetLearningEntry, *runtimeScopedTransferFlow, RuntimeEnhancementTargetOutcome) {
	t.Helper()
	p, e, f, x := responseMeasurementFixture(t)
	now := x.ObservedAtUnixMS
	x.DownloadBytes = 6144
	x.Windows[0].DownloadEndBytes = int64(x.DownloadBytes)
	first := e.responseStarts[0]
	first.AttemptID = "first"
	e.responseStarts = append([]runtimeScopedResponseStart{first}, e.responseStarts...)
	for i := range e.responseStarts {
		s := &e.responseStarts[i]
		s.StartedAtUnixMS = now - int64(3-i)*spacing - 600
		s.ObservedAtUnixMS = s.StartedAtUnixMS + 540
		s.ElapsedMS, s.InitialDataMS = 540, 0
		s.ValidUntilUnixMS = s.ObservedAtUnixMS + defaultTransferDecisionTTLMS
	}
	e.nativeAuthenticated = true
	f.facts.StartedAtUnixMS = e.responseStarts[3].StartedAtUnixMS
	return p, e, f, x
}

func TestPacedResponseNeedsFourFreshIndependentSlowVisits(t *testing.T) {
	for _, name := range []string{"regular", "near_deadline", "longer", "three", "parallel", "too_far_apart", "recent_burst", "recovered", "trial", "late", "expired", "prior_download", "wait_after_hello", "bulk", "bad_grant", "not_match", "reordered", "ttl", "dns", "cut", "busy"} {
		t.Run(name, func(t *testing.T) {
			spacing := int64(34_000)
			if name == "longer" {
				spacing = 49_000
			} else if name == "near_deadline" {
				spacing = 27_000
			}
			p, e, f, x := pacedResponseFixture(t, spacing)
			now := x.ObservedAtUnixMS
			a, b := &e.responseStarts[0], &e.responseStarts[1]
			want := int64(0)
			switch name {
			case "regular", "near_deadline", "longer":
				want = now - 60 + shortSlowRetryMS
			case "three":
				e.responseStarts = e.responseStarts[1:]
			case "parallel":
				a.StartedAtUnixMS = b.StartedAtUnixMS
				a.ObservedAtUnixMS = b.ObservedAtUnixMS
			case "too_far_apart":
				a.StartedAtUnixMS -= 100000
				a.ObservedAtUnixMS -= 100000
			case "recent_burst":
				b.StartedAtUnixMS = a.StartedAtUnixMS + 2000
				b.ObservedAtUnixMS = b.StartedAtUnixMS + 540
			case "recovered":
				b.ElapsedMS = 60
				b.ObservedAtUnixMS = b.StartedAtUnixMS + 60
			case "trial":
				a.explored = true
			case "late":
				now += observationFreshnessMS + 1
			case "expired":
				a.ValidUntilUnixMS = now
			case "prior_download":
				a.InitialDataMS = 820
			case "wait_after_hello":
				a.postHelloClosed = a.ObservedAtUnixMS + 5000
			case "bulk":
				x.DownloadBytes = 64 << 10
				x.Windows[0].DownloadEndBytes = int64(x.DownloadBytes)
			case "bad_grant":
				no := false
				f.lease.private.binding.Permissions.ProxyToDirect = &no
			case "not_match":
				x.Query.BindingOrdinal++
			case "reordered":
				x.AttemptID = b.AttemptID
			case "ttl":
				want = now + 11900
				a.ValidUntilUnixMS = want
			case "dns":
				want = now + 7200
				x.Query.Target.DNSValidUntilUnixMS = want
			case "cut":
				e.responseStarts[0].CandidateIdentity = "HK"
			case "busy":
				e.bulkActivity = &scopedBulkActivity{at: now - 40, until: now + 1000}
			}
			out := p.stageShortExploration(e, f, x, now, nil)
			o := out.shortOffer
			if want == 0 {
				if o != nil || out.shortBudget != nil {
					t.Fatalf("unqualified trial %v", o)
				}
				return
			}
			if o == nil || o.candidate != "DIRECT" || o.measure != measureFirstReply || o.serial == nil || o.serial.cadence != measureFirstReply || o.until != want || out.shortBudget.Reserved[2] != 1 {
				t.Fatalf("bounded trial: want %d, got %+v", want, o)
			}
			if o.serial.pacedDeadline(scopedResponseStartSamples(out, "US", o.until-1, true), nil, o.until-1) < o.until {
				t.Fatal("unchanged receipts invalidated the offer")
			}
			later := e.responseStarts[3]
			later.AttemptID = "new"
			later.StartedAtUnixMS, later.ObservedAtUnixMS, later.ElapsedMS = now+1, now+41, 40
			changed := append(slices.Clone(e.responseStarts), later)
			if o.serial.pacedDeadline(changed, nil, now+50) != 0 {
				t.Fatal("newer reply failed to veto trial")
			}
			if o.claim(t.Context(), o.until) || !o.claim(t.Context(), o.until-1) || o.claim(t.Context(), o.until-1) {
				t.Fatal("not a single, deadline-bound claim")
			}
		})
	}
}

func TestPacedClaimRevalidatesLiveReceiptsAndAuthority(t *testing.T) {
	for _, tc := range []string{"ready", "changed_chain", "newer_fast", "newer_slow", "different_rule", "permission", "expired", "paid", "wrong_original", "unhealthy", "revoked"} {
		t.Run(tc, func(t *testing.T) {
			p, e, f, x := pacedResponseFixture(t, 49_000)
			e = p.stageShortExploration(e, f, x, x.ObservedAtUnixMS, nil)
			if e.shortOffer == nil || e.shortOffer.candidate != "DIRECT" {
				t.Fatal("no visit staged")
			}
			at := x.ObservedAtUnixMS + 49_000
			health := RuntimeEnhancementTargetHealth{}
			switch tc {
			case "changed_chain":
				e.responseStarts[1].chain = runtimeScopedNativeChainCapture{}
			case "newer_fast", "newer_slow":
				rec := e.responseStarts[3]
				rec.AttemptID = "next"
				rec.StartedAtUnixMS = at - 750
				if tc == "newer_fast" {
					rec.ElapsedMS = 20
				}
				rec.ObservedAtUnixMS = rec.StartedAtUnixMS + int64(rec.ElapsedMS)
				e.responseStarts = append(e.responseStarts, rec)
			case "different_rule":
				x.Query.BindingOrdinal++
			case "permission":
				f.lease.private.binding.Permissions.ProxyToDirect = new(bool)
			case "expired":
				at = e.shortOffer.until
			case "paid":
				e.shortOffer.claimedAt.Store(at - 1)
			case "wrong_original":
				x.Query.OriginalCandidateIdentity = "HK"
			case "unhealthy":
				health.Health = []routing.ScopedNativeRankHealth{{Identity: "DIRECT", Health: routing.PathHealth{State: routing.PathHealthUnhealthy}}}
			case "revoked":
				e.nativeAuthenticated = false
			}
			key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
			p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: e}})
			claim := func() bool {
				return p.claimShortExploration(t.Context(), f.lease, key, x.Query, []string{"US", "HK"}, health, at) != nil
			}
			before := learningCounts.pacedReplyClaimed.Load()
			ok := claim()
			if ok != (tc == "ready") || claim() || e.shortBudget.Reserved[2] != 1 {
				t.Fatalf("invalid consumption: claimed %t", ok)
			}
			if n := learningCounts.pacedReplyClaimed.Load() - before; (ok && n != 1) || (!ok && n != 0) {
				t.Fatalf("unexpected diagnostics count %d", n)
			}
		})
	}
}

func TestPacedConfirmationBindsOnlyAnIndependentProvenLead(t *testing.T) {
	for _, mode := range []string{"good", "no_other", "weak", "ordinary", "expired", "concurrent", "body", "stale", "late", "changed", "new_trial", "disabled", "older_slow", "receipt_moved"} {
		t.Run(mode, func(t *testing.T) {
			p, e, f, x := pacedResponseFixture(t, 49_000)
			now := x.ObservedAtUnixMS
			// Visits 4, 6 and 8 on the original are still current.
			// Visit 2 cannot last to visit 9 and is excluded here.
			e.responseStarts = e.responseStarts[1:]
			for i := range e.responseStarts {
				s := &e.responseStarts[i]
				s.StartedAtUnixMS = now - int64(2-i)*98_000 - 600
				s.ObservedAtUnixMS = s.StartedAtUnixMS + 540
				s.ValidUntilUnixMS = s.ObservedAtUnixMS + defaultTransferDecisionTTLMS
			}
			peer := e.responseStarts[1]
			peer.CandidateIdentity, peer.AttemptID = "DIRECT", "trial"
			peer.chain, _ = scopedNativeChainCapture(scopedChainCustodyForTest("DIRECT", 1))
			peer.StartedAtUnixMS = now - 49_000
			peer.ObservedAtUnixMS, peer.ElapsedMS = peer.StartedAtUnixMS+20, 20
			peer.ValidUntilUnixMS, peer.explored = now+53_000, true
			switch mode {
			case "weak":
				peer.ElapsedMS = 480
				peer.ObservedAtUnixMS = peer.StartedAtUnixMS + 480
			case "ordinary":
				peer.explored = false
			case "expired":
				peer.ValidUntilUnixMS = now
			case "concurrent":
				peer.StartedAtUnixMS = e.responseStarts[1].StartedAtUnixMS + 1
				peer.ObservedAtUnixMS = peer.StartedAtUnixMS + 20
			case "body":
				peer.InitialDataMS = 210
			case "stale":
				peer.StartedAtUnixMS = now - 210_000
				peer.ObservedAtUnixMS = peer.StartedAtUnixMS + 20
			case "late":
				peer.StartedAtUnixMS = now - 25
				peer.ObservedAtUnixMS = now - 5
			case "older_slow":
				slow := peer
				slow.AttemptID = "earlier"
				slow.StartedAtUnixMS = now - 147_000
				slow.ObservedAtUnixMS, slow.ElapsedMS = slow.StartedAtUnixMS+398, 398
				e.responseStarts = append(e.responseStarts, slow)
			}
			if mode != "no_other" {
				e.responseStarts = append(e.responseStarts, peer)
			}
			e.shortBudget = &runtimeShortExplorationBudget{StartedUnixMS: now - 196_000, Reserved: []uint16{0, 0, 1}}
			staged := p.stageShortExploration(e, f, x, now, nil)
			o := staged.shortOffer
			if mode != "good" && mode != "changed" && mode != "new_trial" && mode != "disabled" && mode != "receipt_moved" {
				if o != nil || staged.shortBudget != e.shortBudget {
					t.Fatalf("issued without 3+1 proof: %+v", o)
				}
				return
			}
			if o == nil || o.serial == nil || o.candidate != "DIRECT" || o.until != peer.ValidUntilUnixMS || o.serial.peerAttempt != peer.AttemptID || staged.shortBudget.Reserved[2] != 2 {
				t.Fatal("missing confirmation", o)
			}
			switch mode {
			case "changed":
				staged.responseStarts[3].chain = runtimeScopedNativeChainCapture{}
			case "new_trial":
				other := peer
				other.AttemptID = "other"
				staged.responseStarts = append(staged.responseStarts, other)
			case "disabled":
				f.lease.private.binding.Permissions.ProxyToDirect = new(bool)
			case "receipt_moved":
				staged.responseStarts[3].InitialDataMS = 680
			}
			key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
			p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: staged}})
			got := p.claimShortExploration(t.Context(), f.lease, key, x.Query, []string{"US", "HK"}, RuntimeEnhancementTargetHealth{}, now+49_000)
			if (got != nil) != (mode == "good") || staged.shortBudget.Reserved[2] != 2 {
				t.Fatal("lost binding or refunded reservation", got)
			}
		})
	}
}

func TestPacedObservationRequiresFreshMeasuredPathWithoutAddingTraffic(t *testing.T) {
	for _, tag := range []string{"ready", "busy", "reordered", "other", "empty", "inert", "fresh", "late", "future", "stale", "long", "block", "quiet", "one", "old_health", "failed", "uncertain"} {
		t.Run(tag, func(t *testing.T) {
			_, e, _, x := pacedResponseFixture(t, 39_000)
			now := x.ObservedAtUnixMS
			id := x.CandidateIdentity
			h := []routing.ScopedNativeRankHealth{{Identity: id, Health: routing.PathHealth{State: routing.PathHealthHealthy, ResponseStartSampleCount: 3, ResponseStartWaitingP50MS: 18, EvidenceCount: 3}}}
			r := &e.responseStarts[len(e.responseStarts)-1]
			r.ElapsedMS, r.ObservedAtUnixMS = 22, now-39_000
			r.StartedAtUnixMS = r.ObservedAtUnixMS - 22
			want := tag == "ready"
			switch tag {
			case "busy":
				r.ObservedAtUnixMS = now - shortTrialSpacingMS + 1
			case "reordered":
				e.responseStarts[0].ObservedAtUnixMS = now - 7
			case "other":
				h[0].Identity = "different"
			case "empty":
				id = ""
			case "inert":
				e.nativeAuthenticated = false
			case "fresh":
				r.ObservedAtUnixMS = now
			case "late":
				r.ObservedAtUnixMS = now - 2*shortSlowRetryMS
			case "future":
				r.ObservedAtUnixMS = now + 1
			case "stale":
				r.ValidUntilUnixMS = now
			case "long":
				r.ElapsedMS = promptFirstResponseMS + 1
			case "block":
				r.InitialDataMS = 80
			case "quiet":
				r.postHelloClosed = now - 100
			case "one":
				h[0].Health.ResponseStartSampleCount = 1
			case "old_health":
				h[0].Health.ResponseStartWaitingP50MS = 201
			case "failed":
				h[0].Health.ConsecutiveFailures = 1
			case "uncertain":
				h[0].Health.State = routing.PathHealthUnknown
			}
			until := r.ValidUntilUnixMS
			if got := e.pacedReplyDue(id, h, now); got != want || e.shortOffer != nil || e.shortBudget != nil || until != r.ValidUntilUnixMS {
				t.Fatalf("unexpected read hint %t", got)
			}
		})
	}
}

func TestPacedBlocksRequireTheSameObservedBoundary(t *testing.T) {
	for _, mode := range []string{"four", "faster", "fast_original", "first_only", "missing", "newer_small", "no_longer_small", "prior_payload", "expired", "concurrent", "no_authorization", "fresh_lease", "newer_small_before_claim", "changed_peer", "slow_peer"} {
		t.Run(mode, func(t *testing.T) {
			p, e, f, x := pacedResponseFixture(t, 34_000)
			now := x.ObservedAtUnixMS
			x.DownloadBytes = 72 << 10
			x.Windows[0].DownloadEndBytes = int64(x.DownloadBytes)
			for i := range e.responseStarts {
				s := &e.responseStarts[i]
				s.ElapsedMS = 31
				s.ObservedAtUnixMS = s.StartedAtUnixMS + 31
				s.InitialDataMS = 540
			}
			before := slices.Clone(e.responseStarts)
			switch mode {
			case "fast_original":
				e.responseStarts[1].InitialDataMS = promptExchangeMS
			case "first_only":
				e.responseStarts[3].InitialDataMS = 0
			case "missing":
				e.responseStarts[1].InitialDataMS = 0
			case "prior_payload":
				e.responseStarts[1].PayloadMS = 940
			case "expired":
				e.responseStarts[0].ValidUntilUnixMS = now
			case "no_authorization":
				f.lease.private.binding.Permissions.ProxyToDirect = new(bool)
			case "fresh_lease":
				x.Query.Target.DNSValidUntilUnixMS = now + 8_000
			case "no_longer_small":
				x.DownloadBytes = 256<<10 + 1
				x.Windows[0].DownloadEndBytes = int64(x.DownloadBytes)
			case "newer_small":
				z := e.responseStarts[1]
				z.AttemptID = "small"
				z.StartedAtUnixMS += 16_000
				z.ObservedAtUnixMS += 16_000
				z.InitialDataMS = 0
				e.responseStarts = append(e.responseStarts, z)
			case "faster", "changed_peer", "slow_peer", "concurrent":
				e.responseStarts = e.responseStarts[1:]
				z := e.responseStarts[1]
				z.CandidateIdentity, z.AttemptID, z.explored = "DIRECT", "trial", true
				z.chain, _ = scopedNativeChainCapture(scopedChainCustodyForTest("DIRECT", 1))
				z.StartedAtUnixMS = now - 17_000
				if mode == "concurrent" {
					z.StartedAtUnixMS = e.responseStarts[1].StartedAtUnixMS + 100
				}
				z.ObservedAtUnixMS = z.StartedAtUnixMS + 20
				z.ElapsedMS, z.InitialDataMS = 20, 110
				if mode == "slow_peer" {
					z.InitialDataMS = 500
				}
				z.ValidUntilUnixMS = now + 59_000
				e.responseStarts = append(e.responseStarts, z)
				e.shortBudget = &runtimeShortExplorationBudget{StartedUnixMS: now - 104_000, Reserved: []uint16{0, 0, 1}}
			}
			got := p.stageShortExploration(e, f, x, now, nil)
			if mode != "four" && mode != "faster" && mode != "changed_peer" && mode != "fresh_lease" && mode != "newer_small_before_claim" {
				if got.shortOffer != nil || got.shortBudget != e.shortBudget {
					t.Fatal("invalid evidence bought a trial", got.shortOffer)
				}
				return
			}
			o := got.shortOffer
			if o == nil || o.measure != measureInitialData || o.serial == nil || o.serial.cadence != measureInitialData || o.candidate != "DIRECT" {
				t.Fatalf("missing bounded 64 KiB trial: %+v", o)
			}
			if mode == "fresh_lease" && o.until != now+8000 {
				t.Fatal("lease extended", o.until-now)
			}
			if mode == "four" && (!reflect.DeepEqual(e.responseStarts, before) || o.until != now-60+shortSlowRetryMS) {
				t.Fatal("changed the source clock, duration or validity", o.until-now)
			}
			if mode == "changed_peer" {
				got.responseStarts[3].InitialDataMS = 0
			}
			if mode == "newer_small_before_claim" {
				other := got.responseStarts[3]
				other.StartedAtUnixMS, other.ObservedAtUnixMS, other.AttemptID = now+1, now+32, "small-after-stage"
				other.InitialDataMS = 0
				got.responseStarts = append(got.responseStarts, other)
			}
			key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
			p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: got}})
			claim := func() bool {
				return p.claimShortExploration(t.Context(), f.lease, key, x.Query, []string{"US", "HK"}, RuntimeEnhancementTargetHealth{}, now+1000) != nil
			}
			if claim() != (mode != "changed_peer" && mode != "newer_small_before_claim") || claim() {
				t.Fatal("phase mismatch or repeated claim")
			}
		})
	}
}
