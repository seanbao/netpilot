package appservice

import (
	"fmt"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
)

func TestRecentDeliveryPatternNeedsThreeIndependentCompletions(t *testing.T) {
	q := RuntimeEnhancementTargetQuery{OriginalCandidateIdentity: "one"}
	for _, body := range []bool{false, true} {
		stream := make([]runtimeScopedResponseStart, 6)
		for i := range stream {
			at := int64(i+1) * 1000
			x := runtimeScopedResponseStart{AttemptID: fmt.Sprint(i), StartedAtUnixMS: at, ObservedAtUnixMS: at + 10, ValidUntilUnixMS: 50000, interactionOriginal: "one"}
			if (i >= 3) == body {
				x.InitialDataMS = 50
				x.PayloadMS = 180
			} else {
				x.ShortExchangeMS = 38
				x.shortObserved = at + 40
			}
			stream[i] = x
		}
		e := runtimeEnhancementTargetLearningEntry{nativeAuthenticated: true, responseStarts: stream, completedPassive: &runtimeCompletedPassiveHealth{responseStarts: stream}}
		if r := e.deliveryRun(q, 7000); r.until <= 7000 || r.payload != body {
			t.Fatal("lost fresh independent milestones", body, r)
		}
		if r := e.deliveryRun(q, 19000); r.until != 0 {
			t.Fatal("extended stale workload")
		}
		for _, change := range []func(*runtimeScopedResponseStart){
			func(x *runtimeScopedResponseStart) { x.StartedAtUnixMS -= 1100 },
			func(x *runtimeScopedResponseStart) { x.interactionOriginal = "another" },
			func(x *runtimeScopedResponseStart) { x.postHelloClosed = 300 },
			func(x *runtimeScopedResponseStart) { x.PayloadMS = 0; x.ShortExchangeMS = 0 },
			func(x *runtimeScopedResponseStart) { x.AttemptID = stream[3].AttemptID },
		} {
			before := stream[4]
			change(&stream[4])
			if r := e.deliveryRun(q, 7000); r.until != 0 {
				t.Fatal("mixed or overlapping workload was projected", before, stream[4])
			}
			stream[4] = before
		}
	}
}

func TestUncertainTerminalCannotPromoteFastPrefixOrPenalizeAnotherAttempt(t *testing.T) {
	f := RuntimeEnhancementTargetOutcome{Kind: "transport_closed", CandidateIdentity: "first", AttemptID: "quiet", UploadBytes: 760, DownloadBytes: 547469}
	makeStream := func() *runtimeTargetTransferStream {
		tr := &model.RuntimeTransferObservation{}
		for i := int64(1); i <= 8; i++ {
			tr.Windows = append(tr.Windows, model.RuntimeTransferWindow{Sequence: i, StartedUnixNS: i * 1e9, ObservedUnixNS: (i + 1) * 1e9, ElapsedNS: 1e9, UploadStartBytes: 760, UploadEndBytes: 760, DownloadStartBytes: 547469, DownloadEndBytes: 547469, Terminal: i == 8})
		}
		return &runtimeTargetTransferStream{Progress: runtimeTargetTransferProgress{Terminal: true}, Last: &model.RuntimeObservation{Transfer: tr}}
	}
	if !ambiguousDeliveryTail(f, makeStream()) {
		t.Fatal("idle body counted as delivery")
	}
	for _, tc := range []string{"resume", "other transfer", "active", "different clock", "gap", "short", "bulk", "incomplete"} {
		r, s := f, makeStream()
		w := s.Last.Transfer.Windows
		switch tc {
		case "resume":
			w[4].DownloadStartBytes -= 100
		case "other transfer":
			w[7].UploadEndBytes += 1
		case "active":
			r.Kind = "transport_progress"
		case "different clock":
			w[4].StartedUnixNS++
		case "gap":
			w[4].Sequence++
		case "short":
			r.DownloadBytes = 300
		case "bulk":
			r.DownloadBytes = 8 << 20
		case "incomplete":
			w[7].Terminal = false
		}
		if ambiguousDeliveryTail(r, s) {
			t.Error(tc)
		}
	}
	rows := []runtimeScopedResponseStart{{AttemptID: "other", CandidateIdentity: "first", InitialDataMS: 90}, {AttemptID: "quiet", CandidateIdentity: "first", InitialDataMS: 700, PayloadMS: 1450}, {AttemptID: "quiet", CandidateIdentity: "other", InitialDataMS: 500}}
	budget := &runtimeShortExplorationBudget{Reserved: []uint16{1, 2}}
	offer := &runtimeShortExplorationOffer{coverage: shortCoverageReservation{source: "first", attempt: "quiet"}}
	e := runtimeEnhancementTargetLearningEntry{responseStarts: rows, shortBudget: budget, shortOffer: offer}
	e.withholdDelivery(f)
	if len(e.responseStarts) != 2 || e.responseStarts[1].CandidateIdentity != "other" || rows[1].CandidateIdentity != "first" || e.shortBudget != budget || budget.Reserved[1] != 2 || e.shortOffer != nil {
		t.Fatal("changed immutable facts, another occurrence or an existing debit")
	}
}

func TestSetupDominatedDiscoveryNeedsFreshIndependentCarrier(t *testing.T) {
	for _, id := range []string{"direct", "member"} {
		for _, tc := range []struct {
			label  string
			change func(*runtimeEnhancementTargetLearningEntry, *shortCoverage)
		}{
			{"stream is slow", func(_ *runtimeEnhancementTargetLearningEntry, p *shortCoverage) { p.responses[1].PayloadMS = 1380 }},
			{"stream dominates", func(_ *runtimeEnhancementTargetLearningEntry, p *shortCoverage) { p.responses[0].InitialDataMS = 194 }},
			{"stall", func(_ *runtimeEnhancementTargetLearningEntry, p *shortCoverage) {
				p.responses[2].InitialDataMS = 2100
				p.responses[2].PayloadMS = 2210
			}},
			{"overlap", func(_ *runtimeEnhancementTargetLearningEntry, p *shortCoverage) {
				p.responses[1].StartedAtUnixMS = 1780
			}},
			{"newer phase", func(e *runtimeEnhancementTargetLearningEntry, _ *shortCoverage) {
				e.responseStarts = append(e.responseStarts, runtimeScopedResponseStart{AttemptID: "pending", CandidateIdentity: id, StartedAtUnixMS: 6450, ValidUntilUnixMS: 10000})
			}},
			{"no winning socket", func(e *runtimeEnhancementTargetLearningEntry, _ *shortCoverage) {
				e.lastTLSHelloRace.WinnerAttemptID = "outside"
			}},
			{"no overlapping handshake", func(e *runtimeEnhancementTargetLearningEntry, _ *shortCoverage) {
				e.lastTLSHelloRace.ClientHelloToServerHelloUS = 0
			}},
			{"other carrier", func(e *runtimeEnhancementTargetLearningEntry, _ *shortCoverage) {
				e.lastTLSHelloRace.WinnerCandidateIdentity = "outside"
			}},
			{"another chain", func(_ *runtimeEnhancementTargetLearningEntry, p *shortCoverage) {
				p.responses[0].chain.metadata.AdapterChain = []string{"other"}
			}},
			{"measured trial", func(_ *runtimeEnhancementTargetLearningEntry, p *shortCoverage) { p.responses[1].explored = true }},
			{"stale", func(_ *runtimeEnhancementTargetLearningEntry, p *shortCoverage) { p.now = 51000 }},
			{"first block", func(_ *runtimeEnhancementTargetLearningEntry, p *shortCoverage) { p.measure = measureInitialData }},
			{"preserve retry", func(_ *runtimeEnhancementTargetLearningEntry, p *shortCoverage) {
				p.retry = &runtimeShortExplorationRetry{}
			}},
		} {
			t.Run(id+"/"+tc.label, func(t *testing.T) {
				rows := make([]runtimeScopedResponseStart, 3)
				for i := range rows {
					start := int64(1000 + i*2000)
					rows[i] = runtimeScopedResponseStart{AttemptID: fmt.Sprint(i), CandidateIdentity: id, StartedAtUnixMS: start, ObservedAtUnixMS: start + 840, ValidUntilUnixMS: 60000, InitialDataMS: 535, PayloadMS: 840}
				}
				e := runtimeEnhancementTargetLearningEntry{nativeAuthenticated: true, responseStarts: rows, lastTLSHelloRace: &RuntimeEnhancementTLSHelloRace{
					WinnerCandidateIdentity: id, WinnerAttemptID: "2", ClientHelloToServerHelloUS: 176000, ObservedAtUnixMS: 5176}}
				p := shortCoverage{responses: rows, primary: rows[2], matchedFallback: true, measure: measurePayload, now: 7000}
				if !e.preserveMeasuredDelivery(&p) {
					t.Fatal("measured setup and streaming intervals were combined")
				}
				tc.change(&e, &p)
				if e.preserveMeasuredDelivery(&p) {
					t.Fatal("suppressed an eligible experiment with mismatched evidence")
				}
			})
		}
	}
}

func TestProgressingDeliverySeparatesSetupAndClosedBody(t *testing.T) {
	const start = 80_000
	x := RuntimeEnhancementTargetOutcome{
		Kind: "transport_closed", ObservedAtUnixMS: start + 2670,
		UploadBytes: 512, DownloadBytes: 1 << 20,
		Windows: []RuntimeEnhancementTransferWindow{{Sequence: 1, Terminal: true, UploadEndBytes: 512, DownloadEndBytes: 1 << 20}},
	}
	x.StartedUnixNS = (start + 170) * 1_000_000
	x.ObservedUnixNS = x.ObservedAtUnixMS * 1_000_000
	x.ElapsedMS = 2500
	x.Windows[0].ObservedUnixNS = x.ObservedUnixNS
	p := runtimeTargetTransferProgress{Terminal: true, Windows: 1, UploadBytes: 512, DownloadBytes: 1 << 20, FirstObservedUnixNS: x.StartedUnixNS, LastObservedUnixNS: x.ObservedUnixNS, ElapsedNS: 2_500_000_000}
	tail := observedDeliveryTail(x, start, p)
	p.MissingWindows = true
	if observedDeliveryTail(x, start, p) != tail {
		t.Fatal("reconciled window rejected")
	}
	for _, edit := range []func(*runtimeTargetTransferProgress){
		func(a *runtimeTargetTransferProgress) { a.Windows-- },
		func(a *runtimeTargetTransferProgress) { a.LastObservedUnixNS++ },
		func(a *runtimeTargetTransferProgress) { a.FirstObservedUnixNS++ },
		func(a *runtimeTargetTransferProgress) { a.ElapsedNS -= 10_000_000 },
		func(a *runtimeTargetTransferProgress) { a.Terminal = false },
		func(a *runtimeTargetTransferProgress) { a.UploadBytes-- },
		func(a *runtimeTargetTransferProgress) { a.DownloadBytes-- },
	} {
		v := p
		edit(&v)
		if observedDeliveryTail(x, start, v) != (deliveryTail{}) {
			t.Fatal("stale or incomplete evidence accepted")
		}
	}
	if tail.closedMS != 2670 || tail.bytes != 1<<20 {
		t.Fatal(tail)
	}
	r := runtimeScopedResponseStart{StartedAtUnixMS: start, InitialDataMS: 1310, PayloadMS: 2220, tail: tail}
	if end, ok := r.progressingDelivery(); !ok || end != x.ObservedAtUnixMS {
		t.Fatal("ignored second half of transfer", end, ok)
	}
	for _, tc := range []struct {
		label string
		edit  func(*runtimeScopedResponseStart)
	}{
		{"missing terminal", func(s *runtimeScopedResponseStart) { s.tail = deliveryTail{} }},
		{"too few bytes", func(s *runtimeScopedResponseStart) { s.tail.bytes = 940 << 10 }},
		{"time reversal", func(s *runtimeScopedResponseStart) { s.tail.closedMS = s.PayloadMS - 1 }},
		{"slow transfer", func(s *runtimeScopedResponseStart) { s.tail.closedMS = 3500 }},
		{"first block stalled", func(s *runtimeScopedResponseStart) { s.InitialDataMS = 2060 }},
		{"stall masked by fast end", func(s *runtimeScopedResponseStart) { s.InitialDataMS = 500; s.tail.bytes = 3 << 20 }},
		{"stalled end", func(s *runtimeScopedResponseStart) {
			s.PayloadMS = 1320
			s.tail.bytes = 960 << 10
			s.tail.closedMS = 2480
		}},
		{"bulk policy", func(s *runtimeScopedResponseStart) { s.tail.bytes = 4 << 20 }},
	} {
		s := r
		tc.edit(&s)
		if _, ok := s.progressingDelivery(); ok {
			t.Error("muted comparison", tc.label)
		}
	}
	for _, edit := range []func(*RuntimeEnhancementTargetOutcome){
		func(f *RuntimeEnhancementTargetOutcome) { f.Kind = "transport_progress" },
		func(f *RuntimeEnhancementTargetOutcome) { f.CloseFailed = true },
		func(f *RuntimeEnhancementTargetOutcome) { f.ClosedDownloadActivity = true },
		func(f *RuntimeEnhancementTargetOutcome) { f.DownloadBytes++ },
		func(f *RuntimeEnhancementTargetOutcome) { f.ObservedAtUnixMS = start + responseComparisonTTLMS + 1 },
		func(f *RuntimeEnhancementTargetOutcome) { f.Windows = nil },
	} {
		y := x
		edit(&y)
		if observedDeliveryTail(y, start, p) != (deliveryTail{}) {
			t.Error("unverified terminal reused")
		}
	}
}

func TestProgressingDeliveryOnlyDefersUnmeasuredPrefix(t *testing.T) {
	for _, stage := range []responseMeasurement{measureFirstReply, measureInitialData} {
		for _, mode := range []string{"larger", "terminal bytes", "steady", "expired", "old", "different carrier", "different chain", "recheck", "paid", "later", "before", "mixed"} {
			t.Run(fmt.Sprint(stage, "/", mode), func(t *testing.T) {
				p := shortCoverage{matchedFallback: true, measure: stage, now: 90000, responses: make([]runtimeScopedResponseStart, 4)}
				for i := range p.responses {
					s := &p.responses[i]
					s.AttemptID = fmt.Sprint(i)
					s.CandidateIdentity = "same"
					s.chain.metadata.AdapterChain = []string{"actual"}
					s.ObservedAtUnixMS = int64(82000 + i*1500)
					s.ValidUntilUnixMS = 94000
					if stage == measureInitialData {
						s.InitialDataMS = 651
					}
				}
				p.primary = p.responses[3]
				i := 2
				if mode == "before" {
					i = 0
				}
				s := &p.responses[i]
				if mode != "steady" {
					s.InitialDataMS = 600
					if stage == measureInitialData {
						s.PayloadMS = 920
					}
				}
				switch mode {
				case "terminal bytes":
					s.InitialDataMS = 0
					s.PayloadMS = 0
					s.tail = deliveryTail{1600, 714 << 10}
				case "expired":
					s.ValidUntilUnixMS = p.now
				case "old":
					s.ObservedAtUnixMS = p.now - responseComparisonTTLMS
				case "different carrier":
					s.CandidateIdentity = "other"
				case "different chain":
					s.chain.metadata.AdapterChain = []string{"another"}
				case "recheck":
					p.retry = &runtimeShortExplorationRetry{}
				case "paid":
					p.paced = &pacedVisits{}
				case "later":
					p.measure = measurePayload
				case "mixed":
					p.matchedFallback = false
				}
				if got, want := p.transitioning(), mode == "larger" || mode == "terminal bytes"; got != want {
					t.Fatal("wrong decision", got)
				}
			})
		}
	}
}

func TestProgressingDeliveryRetiresOnlyOutstandingOriginalTrigger(t *testing.T) {
	for _, scenario := range []string{"new payload", "later bytes", "different flow", "different path", "confirmation", "consumed", "unrelated block", "no coverage", "full measurement"} {
		t.Run(scenario, func(t *testing.T) {
			o := &runtimeShortExplorationOffer{measure: measureInitialData, coverage: shortCoverageReservation{ordinal: 1, attempt: "start", source: "serving"}}
			s := runtimeScopedResponseStart{AttemptID: "start", CandidateIdentity: "serving", InitialDataMS: 550, PayloadMS: 920}
			e := runtimeEnhancementTargetLearningEntry{shortOffer: o, shortBudget: &runtimeShortExplorationBudget{Reserved: []uint16{1, 0}}}
			switch scenario {
			case "later bytes":
				s.PayloadMS = 0
				s.tail = deliveryTail{1310, 690 << 10}
			case "different flow":
				s.AttemptID = "unrelated"
			case "different path":
				s.CandidateIdentity = "unrelated"
			case "confirmation":
				o.confirmAttempt = "old"
			case "consumed":
				o.claimedAt.Store(8710)
			case "unrelated block":
				s.PayloadMS = 0
			case "no coverage":
				o.coverage = shortCoverageReservation{}
			case "full measurement":
				o.measure = measurePayload
			}
			old := e
			claimed := o.claimedAt.Load()
			e.retirePrefix(&s)
			if (e.shortOffer == nil) != (scenario == "new payload" || scenario == "later bytes") || old.shortOffer != o ||
				o.claimedAt.Load() != claimed || e.shortBudget != old.shortBudget || e.shortBudget.Reserved[0] != 1 {
				t.Fatal("changed another flow, a charged ticket, or its debit")
			}
		})
	}
}

func TestSegmentOverlapBeyondFirstBlock(t *testing.T) {
	for _, mode := range []string{"sequential", "overlap", "older tail", "later block"} {
		t.Run(mode, func(t *testing.T) {
			q := RuntimeEnhancementTargetQuery{OriginalCandidateIdentity: "base"}
			stream := shortChangeSamples(t, "base", 80000, 10, 10, 10, 10, 10, 10)
			for i := range stream {
				r := &stream[i]
				r.interactionOriginal = "base"
				if i < 3 {
					r.ShortExchangeMS = 40
					r.shortObserved = r.StartedAtUnixMS + 44
					continue
				}
				r.InitialDataMS = 90
				r.PayloadMS = 220
				r.tail = deliveryTail{closedMS: 410, bytes: 990 << 10}
			}
			switch mode {
			case "overlap":
				stream[3].tail.closedMS = 650
			case "older tail":
				stream[2].ShortExchangeMS = 0
				stream[2].shortObserved = 0
				stream[2].InitialDataMS = 100
				stream[2].PayloadMS = 200
				stream[2].tail = deliveryTail{closedMS: 800, bytes: 1 << 20}
			case "later block":
				stream[3].PayloadMS = 600
				stream[3].tail = deliveryTail{}
			}
			e := runtimeEnhancementTargetLearningEntry{nativeAuthenticated: true, responseStarts: stream, completedPassive: &runtimeCompletedPassiveHealth{responseStarts: stream}}
			if got := e.deliveryRun(q, 84000); (got.until > 84000) != (mode == "sequential") {
				t.Fatal("wrong workload evidence", got)
			}
			for _, phase := range []responseMeasurement{measureInitialData, measurePayload} {
				if phase.independent(stream[3:]) != (phase == measureInitialData || mode == "sequential" || mode == "older tail") {
					t.Fatal("wrong independent delivery count", phase)
				}
			}
		})
	}
}
