package appservice

import (
	"hash/maphash"
	"strconv"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestAdaptiveQUICWaitAndBudget(t *testing.T) {
	for _, tc := range []struct {
		name  string
		waits [3]int64
		visit bool
	}{
		{"stable", [3]int64{170, 180, 190}, true},
		{"steady floor", [3]int64{150, 150, 150}, true},
		{"little room", [3]int64{149, 149, 149}, false},
		{"jitter", [3]int64{170, 180, 191}, false},
		{"burst recovered", [3]int64{250, 230, 85}, false},
		{"only two", [3]int64{90, 180, 180}, false},
		{"high", [3]int64{200, 240, 320}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, ticket, d := quicTestCase(t)
			now := d.exchange.ObservedAtUnixMS
			observe := func(id string, elapsed int64, turn *quicComparisonTurn) {
				now += 1000
				ticket.quicTurn = turn
				ticket.ranked.OrderedCandidateIdentities = []string{id, "HK"}
				d.exchange.AttemptID = strconv.FormatInt(now, 10)
				d.exchange.CandidateIdentity, d.capture = id, ticket.captures[id]
				d.exchange.StartedAtUnixMS, d.exchange.ObservedAtUnixMS = now-elapsed, now
				d.exchange.FirstReplyElapsedMS = uint32(elapsed)
				e.observeQUICResponse(&d, now+shortSlowRetryMS, now)
				ticket.quicTurn = nil
			}
			for _, wait := range tc.waits {
				observe("US", wait, nil)
			}
			next := func() string {
				if e.quic == nil {
					return ""
				}
				id, _ := e.quic.candidate(ticket, []string{"US", "HK", "DIRECT"}, routing.ScopedNativeRankInput{NowUnixMS: now}, now+5050)
				return id
			}
			if got := next(); tc.visit && got != "DIRECT" || !tc.visit && got != "" {
				t.Fatal("unexpected comparison", got)
			}
			if !tc.visit {
				return
			}
			// An inconclusive trial cannot justify visiting every member at
			// moderate latency. A consistently high wait can fund more.
			turn := e.quic.turn
			if !e.quic.claim(t.Context(), e, now) {
				t.Fatal("no turn")
			}
			observe("DIRECT", 220, turn)
			want := ""
			if tc.name == "high" {
				want = "HK"
			}
			if got := next(); got != want {
				t.Fatal("missed demand/budget guard", got, want)
			}
		})
	}
}

func TestAdaptiveOpeningTrial(t *testing.T) {
	for _, mode := range []string{"stable", "single", "one moderate", "unstable", "overlap", "body", "large write", "stale", "untrusted", "slow fallback", "recent race", "declined", "spent", "instant recovery", "changed chain", "late payload", "withdrawn", "grant withdrawn", "expired"} {
		t.Run(mode, func(t *testing.T) {
			p, e, f, x := responseMeasurementFixture(t)
			e.nativeAuthenticated = true
			now := x.ObservedAtUnixMS
			e.responseStarts = e.responseStarts[1:]
			for i := range e.responseStarts {
				s := &e.responseStarts[i]
				s.InitialDataMS = 0
				s.ElapsedMS = uint32(170 + 20*i)
				s.ObservedAtUnixMS = s.StartedAtUnixMS + int64(s.ElapsedMS)
			}
			x.DownloadBytes = 256
			x.Windows[0].DownloadEndBytes = int64(x.DownloadBytes)
			wanted := false
			no := false
			switch mode {
			case "stable", "instant recovery", "changed chain", "late payload", "withdrawn", "grant withdrawn", "expired":
				wanted = true
			case "single", "one moderate":
				e.responseStarts = e.responseStarts[1:]
				if mode == "single" {
					wanted = true
					e.responseStarts[0].ElapsedMS = 500
					e.responseStarts[0].ObservedAtUnixMS = e.responseStarts[0].StartedAtUnixMS + 500
				}
			case "unstable":
				e.responseStarts[0].ElapsedMS = 140
			case "overlap":
				e.responseStarts[0].ObservedAtUnixMS = e.responseStarts[1].StartedAtUnixMS + 1
			case "body":
				e.responseStarts[0].InitialDataMS = 320
			case "large write":
				x.UploadBytes = 100 << 10
				x.Windows[0].UploadEndBytes = int64(x.UploadBytes)
			case "stale":
				now += 4000
			case "untrusted":
				e.nativeAuthenticated = false
			case "recent race":
				e.tlsComparedAt[0] = now - 30
			case "declined":
				f.lease.private.binding.Permissions.ProxyToDirect = &no
			case "slow fallback":
				x.Selection.ActualAttemptLane = "ordered_prebusiness_fallback"
			case "spent":
				e.shortBudget = &runtimeShortExplorationBudget{StartedUnixMS: now - 5000, Reserved: []uint16{0, 1, 0}}
			}
			got := p.stageShortExploration(e, f, x, now, nil)
			o := got.shortOffer
			if !wanted {
				if o != nil || got.shortBudget != e.shortBudget {
					t.Fatal("unqualified opening paid for a trial")
				}
				return
			}
			bound := e.responseStarts[0].ObservedAtUnixMS + responseComparisonTTLMS
			if mode == "single" {
				bound = e.responseStarts[0].ObservedAtUnixMS + shortSlowRetryMS
			}
			if o == nil || o.measure != measureFirstReply || !o.firstMeasurement || o.candidate != "DIRECT" || got.shortBudget.Reserved[2] != 1 || o.until > bound {
				t.Fatal("missing bounded opening trial", o)
			}
			switch mode {
			case "instant recovery":
				fast := e.responseStarts[0]
				fast.AttemptID, fast.ElapsedMS, fast.ObservedAtUnixMS = "fast", 20, now
				got.responseStarts = append(got.responseStarts, fast)
			case "changed chain":
				got.responseStarts[0].chain, _ = scopedNativeChainCapture(scopedChainCustodyForTest("US", 2))
			case "late payload":
				got.responseStarts[0].InitialDataMS = 510
			case "withdrawn":
				got.nativeAuthenticated = false
			case "grant withdrawn":
				f.lease.private.binding.Permissions.ProxyToDirect = &no
			case "expired":
				now = o.until
			}
			k := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
			p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{k: got}})
			claim := func() *runtimeShortExplorationOffer {
				return p.claimShortExploration(t.Context(), f.lease, k, x.Query, []string{"US", "HK"}, RuntimeEnhancementTargetHealth{}, now)
			}
			if (claim() == o) != (mode == "stable" || mode == "single") || claim() != nil || got.shortBudget.Reserved[2] != 1 {
				t.Fatal("reservation not bound to the live triggering evidence")
			}
		})
	}
}

func TestSevereOpeningCoversNextSparseVisitButNeverExtendsItsSources(t *testing.T) {
	for _, mode := range []string{"proxy", "direct", "expired", "dns", "receipt", "new reply", "cancelled", "body", "lost grant", "exceptional", "open idle", "exceptional expired", "late close", "exceptional dns"} {
		t.Run(mode, func(t *testing.T) {
			p, e, f, x := responseMeasurementFixture(t)
			if mode == "direct" {
				p, e, f, x = directShortFixture(t)
			}
			now := x.ObservedAtUnixMS
			x.Kind = "transport_progress"
			x.Query.Target.DNSValidUntilUnixMS = now + 120_000
			x.UploadBytes, x.DownloadBytes = 400, 1800
			x.Windows = []RuntimeEnhancementTransferWindow{{Sequence: 1, UploadEndBytes: 400, DownloadEndBytes: 1800}}
			e.nativeAuthenticated = true
			r := e.responseStarts[len(e.responseStarts)-1]
			r.AttemptID, r.CandidateIdentity = x.AttemptID, x.CandidateIdentity
			r.InitialDataMS, r.ElapsedMS, r.StartedAtUnixMS, r.ObservedAtUnixMS = 0, 650, now-650, now
			r.ValidUntilUnixMS = now + 90_000
			f.facts.StartedAtUnixMS = r.StartedAtUnixMS
			wantUntil := now + 60_000
			if mode == "exceptional" || mode == "open idle" || mode == "exceptional expired" || mode == "late close" || mode == "exceptional dns" {
				r.ElapsedMS, r.StartedAtUnixMS = 800, now-800
				f.facts.StartedAtUnixMS = r.StartedAtUnixMS
				r.ValidUntilUnixMS, wantUntil = now+150_000, now+90_000
				if mode == "exceptional dns" {
					x.Query.Target.DNSValidUntilUnixMS, wantUntil = now+63000, now+63000
				}
			}
			switch mode {
			case "dns":
				x.Query.Target.DNSValidUntilUnixMS = now + 29_000
				wantUntil = x.Query.Target.DNSValidUntilUnixMS
			case "receipt":
				r.ValidUntilUnixMS = now + 31_000
				wantUntil = r.ValidUntilUnixMS
			}
			e.responseStarts = []runtimeScopedResponseStart{r}
			out := p.stageShortExploration(e, f, x, now, nil)
			o := out.shortOffer
			if o == nil || o.until != wantUntil || out.shortBudget.Reserved[out.candidateIndex(o.candidate)] != 1 {
				t.Fatal("unexpected deadline or debit", o, wantUntil)
			}
			at := now + 32_000
			switch mode {
			case "exceptional", "exceptional expired", "open idle", "late close", "exceptional dns":
				at = now + 73000
				if mode != "open idle" {
					row := &out.responseStarts[0]
					row.interactionOriginal = x.CandidateIdentity
					row.interactionEnd = now + 100
					if mode == "late close" {
						row.interactionEnd = now + 3001
					}
				}
				if mode == "exceptional expired" {
					at = now + 90000
				}
			case "expired":
				at = o.until
			case "new reply":
				fast := r
				fast.AttemptID, fast.ElapsedMS, fast.StartedAtUnixMS, fast.ObservedAtUnixMS = "fresh", 20, at-500, at-480
				out.responseStarts = append(out.responseStarts, fast)
			case "cancelled":
				o.claimedAt.Store(-1)
			case "body":
				out.responseStarts[0].InitialDataMS = 1200
			case "lost grant":
				f.lease.private.binding.Permissions.ProxyToDirect = new(bool)
			}
			key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
			p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: out}})
			claim := func() *runtimeShortExplorationOffer {
				return p.claimShortExploration(t.Context(), f.lease, key, x.Query, []string{"US", "HK"}, RuntimeEnhancementTargetHealth{}, at)
			}
			if (claim() == o) != (mode == "proxy" || mode == "direct" || mode == "exceptional") || claim() != nil || o.until != wantUntil {
				t.Fatal("claim ignored evidence, expiry or previous use")
			}
		})
	}
}

func TestSlowParallelOpeningsPreserveOnePaidComparison(t *testing.T) {
	for _, mode := range []string{"overlap", "earlier start", "reordered", "third slow", "prompt", "moderate", "later round", "straddling", "phase change", "expired peer", "changed chain", "other route", "trial", "duplicate", "withdrawn", "expired", "deferred"} {
		t.Run(mode, func(t *testing.T) {
			p, e, flow, x := responseMeasurementFixture(t)
			now := x.ObservedAtUnixMS
			e.nativeAuthenticated = true
			e.responseStarts = e.responseStarts[2:]
			first := &e.responseStarts[0]
			first.InitialDataMS = 0
			first.ElapsedMS = 760
			first.ObservedAtUnixMS = first.StartedAtUnixMS + int64(first.ElapsedMS)
			x.DownloadBytes, x.Windows[0].DownloadEndBytes = 512, 512
			e = p.stageShortExploration(e, flow, x, now, nil)
			offer := e.shortOffer
			if offer == nil || offer.serial == nil || offer.serial.openings != 1 || !offer.firstMeasurement || offer.candidate != "DIRECT" {
				t.Fatal("first response did not reserve a comparison")
			}
			until := offer.until
			peer := *first
			peer.AttemptID = "sibling"
			peer.StartedAtUnixMS += 24
			peer.ElapsedMS = 900
			switch mode {
			case "earlier start":
				peer.StartedAtUnixMS -= 60
			case "prompt":
				peer.ElapsedMS = 35
			case "moderate":
				peer.ElapsedMS = 499
			case "later round":
				peer.StartedAtUnixMS = first.ObservedAtUnixMS
			case "phase change":
				peer.InitialDataMS = 930
			case "expired peer":
				peer.ValidUntilUnixMS = until - 1
			case "changed chain":
				peer.chain, _ = scopedNativeChainCapture(scopedChainCustodyForTest("US", 2))
			case "other route":
				peer.CandidateIdentity = "HK"
			case "trial":
				peer.explored = true
			case "duplicate":
				peer.AttemptID = first.AttemptID
			case "withdrawn":
				no := false
				flow.lease.private.binding.Permissions.ProxyToDirect = &no
			case "expired":
				now = until
			case "deferred":
				offer.deferredAt.Store(now)
			}
			peer.ObservedAtUnixMS = peer.StartedAtUnixMS + int64(peer.ElapsedMS)
			now += 1000
			e.responseStarts = append(e.responseStarts, peer)
			if mode == "reordered" {
				e.responseStarts[0], e.responseStarts[1] = e.responseStarts[1], e.responseStarts[0]
			}
			if mode == "third slow" || mode == "straddling" {
				third := peer
				third.AttemptID = "third"
				if mode == "straddling" {
					third.StartedAtUnixMS = first.ObservedAtUnixMS + 1
					third.ObservedAtUnixMS = third.StartedAtUnixMS + int64(third.ElapsedMS)
				}
				e.responseStarts = append(e.responseStarts, third)
			}
			if mode == "other route" || mode == "duplicate" {
				if offer.serial.openingTrialDeadline(e.responseStarts, 0, now) != 0 {
					t.Fatal("unrelated or duplicate evidence preserved the comparison")
				}
				return
			}
			key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
			p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: e}})
			claim := func() *runtimeShortExplorationOffer {
				return p.claimShortExploration(t.Context(), flow.lease, key, x.Query, []string{"US", "HK"}, RuntimeEnhancementTargetHealth{}, now)
			}
			want := mode == "overlap" || mode == "earlier start" || mode == "reordered" || mode == "third slow"
			if (claim() == offer) != want || claim() != nil || offer.until != until || e.shortBudget.Reserved[2] != 1 {
				t.Fatalf("unexpected comparison, wanted one = %v", want)
			}
		})
	}
}

func TestAdaptiveSmallGroupKeepsDirectPermission(t *testing.T) {
	p, e, f, x := shortExplorationFixture(t)
	e.responseStarts = e.responseStarts[2:]
	e.responseStarts[0].ElapsedMS = 610
	e.candidates = []routing.ScopedNativeRankCandidate{e.candidates[0], e.candidates[2]}
	x.Query.Candidates = e.candidates
	if o := p.stageShortExploration(e, f, x, x.ObservedAtUnixMS, nil).shortOffer; o == nil || o.candidate != "DIRECT" || !o.firstMeasurement {
		t.Fatal("within-group permission masked a separately authorized comparison")
	}
}

func TestAdaptiveOpeningCannotDoubleChargePlainBatch(t *testing.T) {
	p, e, f, x := shortExplorationFixture(t)
	e.responseStarts = e.responseStarts[2:]
	e.responseStarts[0].ElapsedMS = 610
	e.nativeAuthenticated = true
	now := x.ObservedAtUnixMS
	f.key.Target = x.Query.Target.Identity
	store := p.selectionStore()
	batch := &tcpOpeningBatch{hash: maphash.Comparable(openingSeed, f.key), start: now - 1000}
	store.openings[batch.hash%uint64(len(store.openings))].Store(batch)
	v := p.stageShortExploration(e, f, x, now, nil)
	if v.shortOffer == nil {
		t.Fatal("unspent batch blocked the first measurement")
	}
	store.openings[batch.hash%uint64(len(store.openings))].Store(&tcpOpeningBatch{hash: batch.hash, start: batch.start, spent: true})
	if got := p.stageShortExploration(e, f, x, now, nil); got.shortOffer != nil || got.shortBudget != nil {
		t.Fatal("pending cold trial paid again at the first reply")
	}
	p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{f.key: v}})
	if p.claimShortExploration(t.Context(), f.lease, f.key, x.Query, []string{"US", "HK"}, RuntimeEnhancementTargetHealth{}, now) != nil {
		t.Fatal("cold trial between proposal and claim was ignored")
	}
	if p.stageShortExploration(e, f, x, batch.start+observationFreshnessMS, nil).shortOffer == nil {
		t.Fatal("expired cold batch still blocked an independent opportunity")
	}
}

func TestDatagramTransferConcurrentWindows(t *testing.T) {
	var p udpTransferPath
	add := func(id string, start int64) bool {
		sample := runtimeTransferSample{StartedUnixNS: start, ObservedUnixNS: start + 3000, RequestedAddress: "8.8.8.8"}
		if !p.reserveDestination(RuntimeEnhancementTargetOutcome{AttemptID: id}, sample) {
			return false
		}
		p.Samples = append(p.Samples, udpTransferSample{AttemptID: id, Sample: sample})
		return true
	}
	if !add("first", 4000) || add("before", 1001) || add("inside", 4000) || add("after", 6999) || !add("left", 1000) || !add("right", 7000) || !p.comparable(10000) {
		t.Fatal("association count no longer tracks independent intervals")
	}
	p.Samples[2].Sample.StartedUnixNS--
	if p.comparable(10000) {
		t.Fatal("old overlapping associations regained comparison authority")
	}
}

// The reservation is issued at the original's first reply. A subsequent
// short, complete trial receipt must have the same authority as a visit
// staged at EOF. Its first byte by itself never establishes a lead.
func TestAdaptiveOpeningRequiresCompletedTrialForLead(t *testing.T) {
	p, e, f, x := responseMeasurementFixture(t)
	e.nativeAuthenticated = true
	now := x.ObservedAtUnixMS
	e.responseStarts = e.responseStarts[2:]
	original := &e.responseStarts[0]
	original.InitialDataMS, original.ElapsedMS = 0, 680
	original.StartedAtUnixMS, original.ObservedAtUnixMS = now-685, now-5
	x.DownloadBytes, x.Windows[0].DownloadEndBytes = 512, 512
	e = p.stageShortExploration(e, f, x, now, nil)
	o := e.shortOffer
	if o == nil || o.measure != measureFirstReply || !o.claim(t.Context(), now+1) {
		t.Fatal("missing reserved opening")
	}
	ticket := &runtimeScopedSelectionTicket{facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: x.Query}, captures: map[string]runtimeScopedNativeChainCapture{}}
	for _, c := range e.candidates {
		ticket.captures[c.Identity], _ = scopedNativeChainCapture(scopedChainCustodyForTest(c.Identity, 1))
	}
	e.responseStarts = append(e.responseStarts, runtimeScopedResponseStart{explored: true, AttemptID: "trial", CandidateIdentity: o.candidate,
		StartedAtUnixMS: now + 2, ObservedAtUnixMS: now + 37, ElapsedMS: 35, ValidUntilUnixMS: now + 10000, chain: ticket.captures[o.candidate]})
	progress := shortAttemptFacts(o, "trial", "transport_progress", now+37)
	progress.Windows = x.Windows
	e.observeShortAttempt(shortAttemptReceipt{offer: o}, progress)
	if id, _ := e.fastFirstTrial(t.Context(), ticket, now+40, now+5050); id != "" {
		t.Fatal("unsettled trial became a lead")
	}
	for _, mode := range []string{"complete", "failed", "no reply", "large body", "wrong attempt"} {
		closed := shortAttemptFacts(o, "trial", "transport_closed", now+40)
		closed.Windows = []RuntimeEnhancementTransferWindow{{Terminal: true, UploadEndBytes: 512, DownloadEndBytes: 512}}
		switch mode {
		case "failed":
			closed.CloseFailed = true
		case "no reply":
			closed.Windows[0].DownloadEndBytes = 0
		case "large body":
			closed.Windows[0].DownloadEndBytes = 1 << 20
		case "wrong attempt":
			closed.AttemptID = "other"
		}
		v := e
		v.observeShortAttempt(shortAttemptReceipt{offer: o}, closed)
		if id, _ := v.fastFirstTrial(t.Context(), ticket, now+42, now+5050); (id == o.candidate) != (mode == "complete") {
			t.Fatal(mode, id)
		}
	}
}

// The learning worker can publish a slow opening after the application
// has already started the next request. Both clean completions may then
// be in the immutable view by the time the next reader can claim it.
func TestOpeningComparisonSurvivesAnotherCompletedSlowVisit(t *testing.T) {
	for _, original := range []string{"proxy", "direct"} {
		t.Run(original, func(t *testing.T) {
			for _, mode := range []string{"two", "three", "fast", "moderate", "unfinished", "original open", "changed origin", "changed chain", "phase", "expired", "stale peer", "duplicate", "trial", "overlap at close", "revoked"} {
				t.Run(mode, func(t *testing.T) {
					p, e, f, x := responseMeasurementFixture(t)
					if original == "direct" {
						p, e, f, x = directShortFixture(t)
					}
					now := x.ObservedAtUnixMS
					x.Kind = "transport_progress"
					x.Query.Target.DNSValidUntilUnixMS = now + 120_000
					x.UploadBytes, x.DownloadBytes = 400, 387
					x.Windows = []RuntimeEnhancementTransferWindow{{Sequence: 1, UploadEndBytes: 400, DownloadEndBytes: 387}}
					e.nativeAuthenticated = true
					a := e.responseStarts[len(e.responseStarts)-1]
					a.AttemptID, a.CandidateIdentity = x.AttemptID, x.CandidateIdentity
					a.InitialDataMS, a.ElapsedMS, a.StartedAtUnixMS, a.ObservedAtUnixMS = 0, 850, now-850, now
					a.ValidUntilUnixMS = now + 90_000
					f.facts.StartedAtUnixMS = a.StartedAtUnixMS
					e.responseStarts = []runtimeScopedResponseStart{a}
					e = p.stageShortExploration(e, f, x, now, nil)
					offer := e.shortOffer
					if offer == nil || offer.serial == nil || offer.serial.openings != 1 || !offer.firstMeasurement {
						t.Fatal("no opening reservation")
					}
					until := offer.until
					a.interactionEnd, a.interactionOriginal = now+5, x.Query.OriginalCandidateIdentity
					b := a
					b.AttemptID, b.StartedAtUnixMS, b.ElapsedMS = "second", now+45, 720
					switch mode {
					case "fast":
						b.ElapsedMS = 30
					case "moderate":
						b.ElapsedMS = 499
					case "original open":
						a.interactionEnd = 0
					case "changed origin":
						b.interactionOriginal = "other"
					case "changed chain":
						b.chain, _ = scopedNativeChainCapture(scopedChainCustodyForTest("different", 2))
					case "phase":
						b.InitialDataMS = 1200
					case "stale peer":
						b.ValidUntilUnixMS = until - 1
					case "duplicate":
						b.AttemptID = a.AttemptID
					case "trial":
						b.explored = true
					case "overlap at close":
						b.StartedAtUnixMS = now + 3
					case "revoked":
						f.lease.private.binding.Permissions.ProxyToDirect = new(bool)
						f.lease.private.binding.Permissions.DirectToProxy = new(bool)
					}
					b.ObservedAtUnixMS = b.StartedAtUnixMS + int64(b.ElapsedMS)
					b.interactionEnd = b.ObservedAtUnixMS + 10
					if mode == "unfinished" {
						b.interactionEnd = 0
					}
					e.responseStarts = []runtimeScopedResponseStart{a, b}
					if mode == "three" {
						c := b
						c.AttemptID = "third"
						c.StartedAtUnixMS += 1500
						c.ObservedAtUnixMS += 1500
						c.interactionEnd += 1500
						e.responseStarts = append(e.responseStarts, c)
					}
					read := now + 18_000
					if mode == "expired" {
						read = until
					}
					key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
					p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: e}})
					claim := func() *runtimeShortExplorationOffer {
						return p.claimShortExploration(t.Context(), f.lease, key, x.Query, []string{"US", "HK"}, RuntimeEnhancementTargetHealth{}, read)
					}
					yes := mode == "two" || mode == "three"
					if (claim() == offer) != yes || claim() != nil || offer.until != until || e.shortBudget.Reserved[e.candidateIndex(offer.candidate)] != 1 {
						t.Fatalf("want a single unchanged opportunity = %v, claim state %d", yes, offer.claimedAt.Load())
					}
				})
			}
		})
	}
}

func TestDeferredOpeningUsesOnlyAttestedCloseForSpacing(t *testing.T) {
	d := shortSerialDemand{source: "original", attempt: "a", openings: 1}
	a := runtimeScopedResponseStart{AttemptID: "a", CandidateIdentity: d.source, interactionOriginal: d.source, StartedAtUnixMS: 1000, ObservedAtUnixMS: 1650, ElapsedMS: 650, delayedClose: 2100, ValidUntilUnixMS: 90_000}
	b := a
	b.AttemptID, b.StartedAtUnixMS, b.ObservedAtUnixMS, b.delayedClose = "b", 3000, 3650, 3950
	until := d.openingDeadline([]runtimeScopedResponseStart{a}, 4400)
	if until <= 4400 {
		t.Fatal("no opening to revalidate")
	}
	for _, tc := range []struct {
		name   string
		change func(*runtimeScopedResponseStart)
	}{
		{"confirmed", func(*runtimeScopedResponseStart) {}},
		{"overlap", func(r *runtimeScopedResponseStart) { r.delayedClose = 3001 }},
		{"without end", func(r *runtimeScopedResponseStart) { r.delayedClose = 0 }},
		{"late", func(r *runtimeScopedResponseStart) { r.delayedClose = r.ObservedAtUnixMS + 3001 }},
		{"wrong original", func(r *runtimeScopedResponseStart) { r.interactionOriginal = "other" }},
		{"trial", func(r *runtimeScopedResponseStart) { r.explored = true }},
		{"body", func(r *runtimeScopedResponseStart) { r.InitialDataMS = 500 }},
		{"too short", func(r *runtimeScopedResponseStart) { r.ElapsedMS = 175 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := a
			tc.change(&r)
			after := d.openingTrialDeadline([]runtimeScopedResponseStart{r, b}, 2600, 4400)
			if tc.name == "confirmed" {
				if after != until || r.interactionEnd != 0 || r.ElapsedMS != 650 {
					t.Fatal("original timing or fence changed")
				}
			} else if after != 0 {
				t.Fatal("ineligible close supplied spacing", after)
			}
		})
	}
}
