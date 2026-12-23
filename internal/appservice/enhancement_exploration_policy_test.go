package appservice

import (
	"math"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestDeliveryAdvantageConfidenceAndAging(t *testing.T) {
	if meaningfulReplyLead(math.MaxUint32, 1) || meaningfulReplyLead(0, 400) || meaningfulReplyLead(101, 150) || !meaningfulReplyLead(100, 150) {
		t.Fatal("invalid opportunity, jitter, or overflowing timing accepted")
	}
	const h = 3_600_000
	for _, tt := range []struct {
		name                string
		upper, slow, median uint32
		hours               int64
	}{
		{"narrow", 70, 120, 130, 1},
		{"dispersed", 80, 400, 690, 1},
		{"medium", 80, 400, 570, 3},
		{"decisive", 40, 240, 280, 6},
		{"independent strong", 50, 890, 940, 12},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := testInteractionRow(7, 20000)
			r.fastUpper, r.slowLower, r.slowMedian = tt.upper, tt.slow, tt.median
			if !r.valid() || r.firstChoiceUntil() != r.first+tt.hours*h {
				t.Fatal("wrong reuse horizon", r.firstChoiceUntil())
			}
			r.expires = r.first + h/3
			if r.firstChoiceUntil() != r.expires {
				t.Fatal("reuse survived source expiry")
			}
		})
	}
}

func TestBackupComparisonPrioritizesProvenLeadOnly(t *testing.T) {
	c := routing.ScopedNativeRankCandidate{Direction: "proxy"}
	serving := shortChangeSamples(t, "primary", 50000, 455, 467, 480)
	plan := shortCoverage{backupGroup: true, primary: serving[2], responses: serving, now: 53000}
	unseen := plan.sampleOrder(c, nil)
	for _, kind := range []string{"delivered", "slow completion", "handshake only", "not a trial", "stale", "peer overlap", "prompt primary", "prompt burst"} {
		t.Run(kind, func(t *testing.T) {
			q := plan
			q.responses = slices.Clone(serving)
			rows := shortChangeSamples(t, "alternate", 49000, 34, 42)
			for i := range rows {
				r := &rows[i]
				r.explored, r.ShortExchangeMS, r.shortObserved = true, r.ElapsedMS+5, r.ObservedAtUnixMS+5
			}
			switch kind {
			case "slow completion":
				rows[0].ShortExchangeMS = 245
			case "handshake only":
				rows[0].ShortExchangeMS = 0
			case "not a trial":
				rows[0].explored = false
			case "stale":
				q.now += shortSlowRetryMS
			case "peer overlap":
				rows[1].StartedAtUnixMS = rows[0].StartedAtUnixMS
			case "prompt primary":
				q.responses[0].ElapsedMS = 72
			case "prompt burst":
				q.early = true
			}
			if q.sampleOrder(c, rows).before(unseen) != (kind == "delivered") {
				t.Fatal("wrong priority vs unmeasured backup")
			}
		})
	}
}

func TestQUICCompetesOnlyAcrossEligibleBranches(t *testing.T) {
	for _, kind := range []string{"two severe", "two moderate", "incomplete", "guarded first", "both guarded", "secondary lead", "secondary delayed", "reversed order", "nonmatching scope", "claimed", "changed peer", "clock cut", "previously paid"} {
		t.Run(kind, func(t *testing.T) {
			e, ticket, d := quicTestCase(t)
			q := ticket.facts.Query
			ticket.key.Target = q.Target.Identity
			at := d.exchange.ObservedAtUnixMS
			until := at + 55000
			count, wait := 2, int64(650)
			if kind == "two moderate" {
				wait = 505
			}
			if kind == "incomplete" {
				d.progress = nil
			}
			if kind == "secondary lead" || kind == "secondary delayed" || kind == "reversed order" {
				count = 3
			}
			for range count {
				d.exchange.FirstReplyElapsedMS = uint32(wait)
				d.exchange.StartedAtUnixMS = at
				at += wait
				d.exchange.ObservedAtUnixMS = at
				e.observeQUICResponse(&d, until, at)
				at++
			}
			ids := slices.Clone(ticket.ranked.OrderedCandidateIdentities)
			unchanged := slices.Clone(ids)
			w := e.quic
			if w == nil || w.turn == nil {
				t.Fatal("no live QUIC evidence")
			}
			v := &runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{}}
			block := func(k runtimeEnhancementLearningKey, id string) {
				g := v.entries[k]
				g.candidates = q.Candidates
				if g.udpTransfer == nil {
					g.udpTransfer = new(udpTransferLedger)
				}
				g.udpTransfer.Paths = append(g.udpTransfer.Paths, udpTransferPath{Identity: id, RetiredAtUnixMS: at})
				v.entries[k] = g
			}
			source := selectionEvidence{through: at + 5050, view: v}
			want := "DIRECT"
			switch kind {
			case "two moderate", "incomplete":
				want = ""
			case "secondary lead", "secondary delayed", "reversed order":
				follow := quicProgressForTest
				if kind == "secondary delayed" {
					follow = func() (uint32, int64, bool) { return 300, 0, true }
					want = "HK"
				}
				w.paths["HK"] = quicPath{last: [shortExplorationSamples]quicRound{{at - 1, until, 220, quicProgressForTest}}}
				w.paths["DIRECT"] = quicPath{last: [shortExplorationSamples]quicRound{{at - 1, until, 46, follow}}}
				if kind == "reversed order" {
					ids[1], ids[2] = ids[2], ids[1]
					unchanged = slices.Clone(ids)
				}
			case "guarded first":
				block(ticket.key, "DIRECT")
				want = "HK"
			case "both guarded":
				block(ticket.key, "DIRECT")
				block(ticket.key, "HK")
				want = ""
			case "nonmatching scope":
				k := ticket.key
				k.Target.Port++
				block(k, "DIRECT")
			case "clock cut":
				source.through = until
				want = ""
			case "claimed":
				w.turn.claimedAt.Store(at)
				want = ""
			case "previously paid":
				w.spent = 1
				want = ""
			case "changed peer":
				ticket.facts.QUICAddress = "8.8.4.4"
				want = ""
			}
			in := routing.ScopedNativeRankInput{NowUnixMS: at}
			var available [routing.MaxRoutePlanCandidates]string
			holds := datagramCooldowns(v, ticket.key, q.Candidates, at)
			n := w.propose(ticket, holds.eligible(ids, &available), in, source.through, false)
			if n.id != want || n.recovering || (holds.n > 0) != (kind == "both guarded" || kind == "guarded first") ||
				(want != "" && n.until != until) || !slices.Equal(ids, unchanged) || w.turn.claimed() != (kind == "claimed") {
				t.Fatal("incorrect proposal or mutated budget", kind, n, ids, w.spent)
			}
		})
	}
}

func TestDatagramWindowExclusionsAgreeWithAuthenticatedBranchHistory(t *testing.T) {
	key := runtimeEnhancementLearningKey{Target: routing.TargetIdentity{Kind: routing.TargetDomain, Value: "media.example", Port: 443, Protocol: routing.TargetUDP}}
	key.Scope.ProfileID = "owner"
	key.Scope.RecordSHA256 = speedPriorHash("grant")
	key.Scope.Network.Generation = 3
	now := int64(3 * defaultTransferDecisionTTLMS)
	cs := []routing.ScopedNativeRankCandidate{
		{Identity: "A", Direction: "proxy", SemanticSHA256: speedPriorHash("red")},
		{Identity: "B", Direction: "proxy", SemanticSHA256: speedPriorHash("blue")},
		{Identity: "D", Direction: "direct", SemanticSHA256: speedPriorHash("local")},
		{Identity: "live", Direction: "proxy"},
	}
	v := &runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{}}
	for i := range 10 {
		k := key
		k.BindingOrdinal = uint32(i)
		c := cs[i%len(cs)]
		retired := now - 1
		switch i {
		case 0:
			c = cs[3]
		case 1, 5:
			c.Identity = "rotated" // same semantic branch
		case 2:
			k.Scope.Network.Generation++
		case 3:
			c = cs[0]
			c.Direction = "direct"
		case 4:
			retired = now - defaultTransferDecisionTTLMS
		case 6:
			k.Scope.RecordSHA256 = speedPriorHash("other")
		case 7:
			c = cs[0]
			k.Scope.ProfileID = "unrelated"
		case 8:
			c.SemanticSHA256 = speedPriorHash("another proxy")
		case 9:
			k.Target.Protocol = routing.TargetTCP
		}
		v.entries[k] = runtimeEnhancementTargetLearningEntry{candidates: []routing.ScopedNativeRankCandidate{c}, udpTransfer: &udpTransferLedger{Paths: []udpTransferPath{{Identity: c.Identity, RetiredAtUnixMS: retired}}}}
	}
	got := datagramCooldowns(v, key, cs, now)
	if got.n != 2 || !got.has("live") || !got.has("B") {
		t.Fatalf("unexpected exclusions %+v", got)
	}
	for _, c := range cs {
		if got.has(c.Identity) != (datagramBranchGuard(v, key, c).quarantineUntil() > now) {
			t.Fatal("decisions disagree for", c.Identity)
		}
	}
	var buffer [routing.MaxRoutePlanCandidates]string
	original := []string{"D", "B", "A", "live"}
	if !reflect.DeepEqual(got.eligible(original, &buffer), []string{"D", "A"}) || len(got.eligible(original[1:], &buffer)) != 0 || original[1] != "B" {
		t.Fatal("changed native order or measured an excluded baseline")
	}
}

var guardSink bool

func BenchmarkUDPBranchWindow(b *testing.B) {
	k := runtimeEnhancementLearningKey{Target: routing.TargetIdentity{Protocol: routing.TargetUDP, Kind: routing.TargetDomain, Value: "media.example", Port: 443}}
	v := &runtimeEnhancementTargetLearningView{entries: make(map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry)}
	cs := make([]routing.ScopedNativeRankCandidate, routing.MaxRoutePlanCandidates)
	for i := range cs {
		cs[i] = routing.ScopedNativeRankCandidate{Identity: strconv.Itoa(i), Direction: "proxy", SemanticSHA256: speedPriorHash(i)}
	}
	for i := range maxRuntimeEnhancementTargetPairs {
		key := k
		if i != 0 {
			key.Target.Value = strconv.Itoa(i) + ".example"
		}
		v.entries[key] = runtimeEnhancementTargetLearningEntry{candidates: cs, udpTransfer: &udpTransferLedger{Paths: []udpTransferPath{{Identity: cs[2].Identity, RetiredAtUnixMS: 780}}}}
	}
	for _, mode := range []string{"per-member", "per-window"} {
		b.Run(mode, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				var held bool
				if mode == "per-member" {
					for _, c := range cs {
						if datagramBranchGuard(v, k, c).quarantineUntil() > 1000 {
							held = true
						}
					}
				} else {
					block := datagramCooldowns(v, k, cs, 1000)
					for _, c := range cs {
						if block.has(c.Identity) {
							held = true
						}
					}
				}
				guardSink = held
			}
		})
	}
}

func TestRelayOpeningDemandDistinguishesJitterAndRecurringWaits(t *testing.T) {
	for _, mode := range []string{"one", "steady", "fast", "first faster", "identical", "late", "expired", "overlap", "late close", "other path", "paid", "single severe"} {
		t.Run(mode, func(t *testing.T) {
			rows := shortChangeSamples(t, "a", 89000, 145, 145)
			now := int64(90000)
			switch mode {
			case "one":
				rows = rows[1:]
			case "fast":
				rows = shortChangeSamples(t, "a", 89000, 114, 117)
			case "first faster":
				rows[0].ElapsedMS = 26
			case "identical":
				rows[0].AttemptID = rows[1].AttemptID
			case "late":
				now += responseComparisonTTLMS
			case "expired":
				rows[0].ValidUntilUnixMS = now
			case "overlap":
				rows[0].ObservedAtUnixMS = rows[1].StartedAtUnixMS + 1
			case "late close":
				rows[0].interactionEnd = rows[1].StartedAtUnixMS + 1
			case "other path":
				rows[0].chain, _ = scopedNativeChainCapture(scopedChainCustodyForTest("a", 2))
			case "paid":
				rows[0].explored = true
			case "single severe":
				rows = shortChangeSamples(t, "a", 89000, 650)
			}
			if relayOpeningDemand(rows, rows[len(rows)-1], now) != (mode == "steady" || mode == "single severe") {
				t.Fatal("wrong demand for an independent comparison")
			}
		})
	}
}
