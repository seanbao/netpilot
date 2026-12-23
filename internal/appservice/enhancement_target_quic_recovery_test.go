package appservice

import (
	"fmt"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestQUICWaitRequiresThreeIndependentOpenings(t *testing.T) {
	for _, direct := range []bool{false, true} {
		for _, mode := range []string{"ready", "one-incomplete", "two", "overlap", "rolling", "new-mapping", "original-progress", "late-arrival", "other-version", "permission", "down", "spent", "expired", "wrong-chain", "reordered", "no-repeat", "followup", "followup-no-progress", "followup-late-recovery"} {
			t.Run(fmt.Sprintf("direct=%v/%s", direct, mode), func(t *testing.T) {
				e, a, d := quicTestCaseWithOrigin(t, direct)
				q := &a.facts.Query
				ids := slices.Clone(a.ranked.OrderedCandidateIdentities)
				original := q.OriginalCandidateIdentity
				if ids[0] != original {
					t.Fatal("misconfigured test")
				}
				want := "DIRECT"
				if direct {
					want = q.Candidates[1].Identity
				}
				if mode == "rolling" || mode == "new-mapping" {
					q.Target.Identity.Kind = routing.TargetDomain
					q.Target.Source = routing.TargetSourceFakeIP
					q.Target.Confidence = routing.TargetConfidenceCurrentMapping
					a.facts.QUICAddress = "198.18.0.7"
				}
				base := d.exchange.ObservedAtUnixMS
				until := base + 45000
				var late atomic.Bool
				for j := 0; j < 3; j++ {
					if j == 0 && mode == "two" {
						continue
					}
					if mode == "rolling" && j == 1 {
						d.exchange.PeerIP = "8.8.4.4"
					} else {
						d.exchange.PeerIP = "8.8.8.8"
					}
					if mode == "new-mapping" && j == 1 {
						a.facts.QUICAddress = "198.18.0.8"
					}
					if mode == "other-version" && j == 2 {
						a.facts.QUICInitial = "quic_v2_initial"
						d.exchange.QUICInitialState = a.facts.QUICInitial
					}
					d.exchange.AttemptID = fmt.Sprint(j)
					d.exchange.FirstReplyElapsedMS = 30
					d.exchange.ObservedAtUnixMS = base + int64(j)*5000
					d.exchange.StartedAtUnixMS = d.exchange.ObservedAtUnixMS - 30
					if mode == "overlap" && j == 2 {
						d.exchange.StartedAtUnixMS = base + 5500
					}
					hold := d.exchange.ObservedAtUnixMS + 2200
					d.progress = func() (uint32, int64, bool) {
						if late.Load() {
							return 100, 0, true
						}
						if mode == "one-incomplete" && j == 1 {
							return 0, 0, false
						}
						if mode == "original-progress" && j == 1 {
							return 100, 0, true
						}
						return 0, hold, false
					}
					e.observeQUICResponse(&d, until, d.exchange.ObservedAtUnixMS)
				}
				if e.quic == nil {
					t.Fatal("missing receipt")
				}
				w := e.quic
				now := base + 13000
				through := now + 5000
				in := routing.ScopedNativeRankInput{NowUnixMS: now}
				if mode == "late-arrival" {
					late.Store(true)
				}
				if mode == "permission" {
					off := false
					if direct {
						a.lease.private.binding.Permissions.DirectToProxy = &off
					} else {
						a.lease.private.binding.Permissions.ProxyToDirect = &off
					}
				}
				if mode == "spent" {
					w.spent = quicTrialsPerWindow
				}
				if mode == "expired" {
					through = until
				}
				if mode == "wrong-chain" {
					delete(a.captures, original)
				}
				if mode == "down" {
					in.Health = []routing.ScopedNativeRankHealth{{Identity: want, Health: routing.PathHealth{ConsecutiveFailures: 1}}}
				}
				if mode == "reordered" {
					ids[0], ids[1] = ids[1], ids[0]
				}
				id, expiry := w.recoveryCandidate(a, ids, in, through)
				switch mode {
				case "ready", "rolling", "no-repeat", "followup", "followup-no-progress", "followup-late-recovery":
					if id != want || expiry != until || !w.claim(t.Context(), e, w.latest) || w.claim(t.Context(), e, w.latest) {
						t.Fatal("missing or doubled debit", id, want, expiry, until)
					}
				default:
					if id != "" || w.turn.claimed() {
						t.Fatal("granted without current evidence", id)
					}
					return
				}
				if mode == "ready" || mode == "rolling" {
					return
				}
				a.quicTurn = w.turn
				a.quicOrigin = w.quicResponseOrigin
				a.ranked.OrderedCandidateIdentities = []string{id, original}
				d.capture = a.captures[id]
				d.exchange.CandidateIdentity = id
				d.exchange.StartedAtUnixMS = now
				d.exchange.ObservedAtUnixMS = now + 550
				d.exchange.FirstReplyElapsedMS = 550
				d.progress = quicProgressForTest
				if mode == "no-repeat" {
					d.progress = func() (uint32, int64, bool) { return 90, 0, false }
				}
				if mode == "followup-no-progress" {
					d.progress = nil
				}
				e.observeQUICResponse(&d, until, now+550)
				if mode == "followup-late-recovery" {
					late.Store(true)
				}
				in.NowUnixMS += 1000
				next, ttl := e.quic.recoveryCandidate(a, ids, in, through)
				if e.quic.spent != 1 {
					t.Fatal("lost debit", e.quic.spent)
				}
				if mode == "followup" {
					if next != want || ttl != until {
						t.Fatal("no paid confirmation", next, ttl)
					}
				} else if next != "" {
					t.Fatal("promoted without delivery or despite counterexample", next)
				}
			})
		}
	}
}

func TestQUICDelayedProgressVetoesOnlyTheFastSide(t *testing.T) {
	var a, b quicPath
	for i := range a.last {
		a.last[i] = quicRound{at: 6000 - int64(i)*1500, until: 20000, reply: 180, progress: quicProgressForTest}
		b.last[i] = quicRound{at: 5000 - int64(i)*1500, until: 20000, reply: 540, progress: quicProgressForTest}
	}
	a.last[2].progress = func() (uint32, int64, bool) { return 1436, 0, true }
	fast, slow := a.stats(9000, 10000), b.stats(9000, 10000)
	if fast.aheadOf(slow) || slow.aheadOf(fast) || fast.median != 180 || slow.median != 540 || fast.low != 180 {
		t.Fatal("blocked opening changed first replies or fabricated a lead", fast, slow)
	}
	a.last[2].progress = quicProgressForTest
	b.last[1].progress = func() (uint32, int64, bool) { return 1436, 0, true }
	if !a.stats(9000, 10000).beats(b.stats(9000, 10000)) {
		t.Fatal("a late slow-side exchange hid the clear leader")
	}
}

func TestQUICDelayCannotBorrowAnotherPairToEnterRanking(t *testing.T) {
	w := quicResponseWindow{paths: map[string]quicPath{}}
	ids := []string{"original", "fast", "late", "other-fast"}
	in := routing.ScopedNativeRankInput{NowUnixMS: 5000, ValidUntilUnixMS: 9000}
	for i, id := range ids {
		in.Health = append(in.Health, routing.ScopedNativeRankHealth{Identity: id, Health: routing.PathHealth{State: routing.PathHealthHealthy, EvidenceCount: 3}})
		var p quicPath
		for j := range p.last {
			p.last[j] = quicRound{at: 4200 - int64(j)*1000, until: 8000, reply: []uint32{550, 200, 60, 260}[i], progress: quicProgressForTest}
		}
		if id == "late" {
			p.last[2].progress = func() (uint32, int64, bool) { return 1436, 0, true }
		}
		w.paths[id] = p
	}
	got, ok := w.comparison(in, ids, 5000)
	if !ok {
		t.Fatal("lost valid comparison")
	}
	for i, want := range []uint32{550, 200, 0, 260} {
		if got.Health[i].Health.ResponseStartWaitingP50MS != want || in.Health[i].Health.ResponseStartWaitingP50MS != 0 {
			t.Fatal("invalid median or mutation", i, got.Health)
		}
	}
}

// The third wait can land in the next discovery window. A rotation at
// that instant must discard scores and claims, but not the two still-live
// waits on the same authenticated mapping.
func TestQUICWaitingEvidenceHasIndependentExpiry(t *testing.T) {
	for _, direct := range []bool{false, true} {
		for _, mode := range []string{"same", "rotation", "mapping", "new-version", "expired", "late", "overlap", "unresolved", "old-ticket"} {
			t.Run(fmt.Sprintf("direct=%v/%s", direct, mode), func(t *testing.T) {
				e, a, d := quicTestCaseWithOrigin(t, direct)
				q := &a.facts.Query
				q.Target.Identity.Kind = routing.TargetDomain
				q.Target.Source = routing.TargetSourceFakeIP
				q.Target.Confidence = routing.TargetConfidenceCurrentMapping
				a.facts.QUICAddress = "198.18.0.7"
				ids := slices.Clone(a.ranked.OrderedCandidateIdentities)
				base := d.exchange.ObservedAtUnixMS
				var late atomic.Bool
				for j, offset := range []int64{0, 41000, 55000, 68000} {
					at := base + offset
					if j == 3 {
						switch mode {
						case "rotation":
							d.exchange.PeerIP = "8.8.4.4"
						case "mapping":
							a.facts.QUICAddress = "198.18.0.9"
						case "new-version":
							a.facts.QUICInitial, d.exchange.QUICInitialState = "quic_v2_initial", "quic_v2_initial"
						case "unresolved":
							if !e.quic.claim(t.Context(), e, base+55200) {
								t.Fatal("could not reserve the outstanding visit")
							}
						case "old-ticket":
							a.quicOrigin = &quicResponseOrigin{}
						}
					}
					d.exchange.AttemptID = fmt.Sprint(j)
					d.exchange.StartedAtUnixMS = at - 190
					if j == 3 && mode == "overlap" {
						d.exchange.StartedAtUnixMS = base + 57000
					}
					d.exchange.ObservedAtUnixMS = at
					d.exchange.FirstReplyElapsedMS = 190
					d.progress = func() (uint32, int64, bool) {
						if j == 0 || j == 1 && late.Load() {
							return 60, 0, true
						}
						return 0, at + 3200, false
					}
					e.observeQUICResponse(&d, at+shortSlowRetryMS, at)
				}
				late.Store(mode == "late")
				w := e.quic
				if w.through != base+68000+shortSlowRetryMS || w.spent != 0 || w.turn.claimed() || w.previous != nil {
					t.Fatal("new discovery period inherited scores or an active turn")
				}
				now := base + 82000
				through := now + 5000
				if mode == "expired" {
					through = base + 41000 + shortSlowRetryMS
				}
				id, until := w.recoveryCandidate(a, ids, routing.ScopedNativeRankInput{NowUnixMS: now}, through)
				if mode == "same" || mode == "rotation" {
					if id == "" || id == ids[0] || until != base+41000+shortSlowRetryMS {
						t.Fatal("lost a supported trial or extended the first receipt", id, until)
					}
				} else if id != "" {
					t.Fatal("invalid evidence crossed a budget boundary", id)
				}
			})
		}
	}
}

// An actual burst crossed a minute boundary. Six decisions fell within
// 53 seconds even though neither fixed window individually spent six.
func TestQUICRollingLimitAcrossDiscoveryWindows(t *testing.T) {
	for _, mode := range []string{"settled", "missing", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			e, a, d := quicTestCase(t)
			start := d.exchange.ObservedAtUnixMS
			original := a.facts.Query.OriginalCandidateIdentity
			a.facts.Query.Target.Identity.Kind = routing.TargetDomain
			a.facts.Query.Target.Source = routing.TargetSourceFakeIP
			a.facts.Query.Target.Confidence = routing.TargetConfidenceCurrentMapping
			a.facts.QUICAddress = "198.18.0.5"
			ids := slices.Clone(a.ranked.OrderedCandidateIdentities)
			observe := func(sec int64, id string, paid bool) {
				a.quicOrigin, a.quicTurn = nil, nil
				if paid {
					a.quicOrigin, a.quicTurn = e.quic.quicResponseOrigin, e.quic.turn
				}
				d.exchange.CandidateIdentity, d.capture = id, a.captures[id]
				d.exchange.AttemptID = fmt.Sprint(sec)
				d.exchange.StartedAtUnixMS = start + 1000*sec
				d.exchange.ObservedAtUnixMS = d.exchange.StartedAtUnixMS + 250
				d.exchange.FirstReplyElapsedMS = 250
				a.ranked.OrderedCandidateIdentities = append([]string{id}, slices.DeleteFunc(slices.Clone(ids), func(i string) bool { return i == id })...)
				e.observeQUICResponse(&d, d.exchange.ObservedAtUnixMS+shortSlowRetryMS, d.exchange.ObservedAtUnixMS)
			}
			observe(0, original, false)
			for _, sec := range []int64{14, 28, 37, 55} {
				if !e.quic.claim(t.Context(), e, start+sec*1000) {
					t.Fatal("unavailable initial turn", sec)
				}
				if sec == 55 && mode != "settled" {
					if mode == "cancelled" {
						a.quicTurn = e.quic.turn
						a.releaseUnstartedQUIC()
					}
					break
				}
				observe(sec, "DIRECT", true)
			}
			d.exchange.PeerIP = "8.8.4.4"
			observe(62, original, false)
			if e.quic.spent != 0 {
				t.Fatal("comparison window should have reopened")
			}
			for _, sec := range []int64{73, 77} {
				if !e.quic.claim(t.Context(), e, start+sec*1000) {
					t.Fatal("live slot lost", sec)
				}
				observe(sec, "DIRECT", true)
			}
			if mode == "cancelled" {
				if !e.quic.claim(t.Context(), e, start+81000) {
					t.Fatal("unused opportunity was charged")
				}
				return
			}
			w := e.quic
			for _, at := range []int64{start + 81000, start + 87999, start + 34000} {
				if w.hasTrialBudget(at) || w.claim(t.Context(), e, at) {
					t.Fatal("sixth trial inside a rolling minute", at-start)
				}
			}
			if !w.claim(t.Context(), e, start+88000) {
				t.Fatal("oldest debit was renewed")
			}
		})
	}
}

func TestQUICWarmRescueRequiresRecentDelivery(t *testing.T) {
	for _, direct := range []bool{true, false} {
		for _, mode := range []string{"ready", "late reply", "only two", "small packet", "slow", "stale", "different address", "other network", "without health", "unhealthy", "already paid", "revoked", "rotation", "no budget", "overlap"} {
			t.Run(fmt.Sprintf("direct=%v/%s", direct, mode), func(t *testing.T) {
				e, a, d := quicTestCaseWithOrigin(t, direct)
				ids := a.ranked.OrderedCandidateIdentities
				candidate := "DIRECT"
				if direct {
					candidate = ids[1]
				}
				base := d.exchange.ObservedAtUnixMS
				until := base + 30000
				var replied atomic.Bool
				for i := range 2 {
					d.exchange.AttemptID = fmt.Sprint(i)
					d.exchange.FirstReplyElapsedMS = 30
					d.exchange.ObservedAtUnixMS = base + int64(i)*4000
					d.exchange.StartedAtUnixMS = d.exchange.ObservedAtUnixMS - 30
					stalled := d.exchange.ObservedAtUnixMS + 1800
					d.progress = func() (uint32, int64, bool) {
						if replied.Load() {
							return 10, 0, true
						}
						return 0, stalled, false
					}
					e.observeQUICResponse(&d, until, d.exchange.ObservedAtUnixMS)
				}
				w := e.quic
				if w == nil || w.recovery == nil {
					t.Fatal("missing native stall observations")
				}
				backup := quicPath{chain: a.captures[candidate].metadata}
				for i := range backup.last {
					backup.last[i] = quicRound{at: base - 1000*int64(i+1), until: until - 1000, reply: 105, progress: quicProgressForTest}
				}
				in := routing.ScopedNativeRankInput{NowUnixMS: base + 6200, Health: []routing.ScopedNativeRankHealth{{Identity: candidate, Health: routing.PathHealth{State: routing.PathHealthHealthy, EvidenceCount: 3}}}}
				through := in.NowUnixMS + 3000
				switch mode {
				case "late reply":
					replied.Store(true)
				case "only two":
					backup.last[2] = quicRound{}
				case "small packet":
					backup.last[1].progress = func() (uint32, int64, bool) { return 20, 0, false }
				case "slow":
					backup.last[1].progress = func() (uint32, int64, bool) { return 650, 0, true }
				case "stale":
					backup.last[1].until = through
				case "different address":
					w.peer = "8.8.4.4"
				case "other network":
					delete(a.captures, candidate)
				case "without health":
					in.Health = nil
				case "unhealthy":
					in.Health[0].Health.ConsecutiveFailures = 2
				case "already paid":
					w.recovery.alternative = candidate
				case "revoked":
					off := false
					if direct {
						a.lease.private.binding.Permissions.DirectToProxy = &off
					} else {
						a.lease.private.binding.Permissions.ProxyToDirect = &off
					}
				case "rotation":
					w.previous = &quicPeerHistory{}
				case "no budget":
					w.spent = quicTrialsPerWindow
				case "overlap":
					backup.last[0].at = base - 15
				}
				w.paths[candidate] = backup
				got, ttl := w.recoveryCandidate(a, ids, in, through)
				if mode != "ready" {
					if got != "" || w.turn.claimed() {
						t.Fatal("unsupported rescue", got)
					}
					return
				}
				if got != candidate || ttl != until-1000 || !w.claim(t.Context(), e, in.NowUnixMS) || w.claim(t.Context(), e, in.NowUnixMS) {
					t.Fatal("missing bounded rescue", got, ttl)
				}
			})
		}
	}
}

func TestQUICOpeningWaitCannotWinOnShortACK(t *testing.T) {
	var delivered atomic.Bool
	var fast, slow quicPath
	for i := range fast.last {
		fast.last[i] = quicRound{at: 4000 - int64(i)*500, until: 10000, reply: 40, progress: quicProgressForTest}
		slow.last[i] = quicRound{at: 4200 - int64(i)*500, until: 10000, reply: 320, progress: quicProgressForTest}
	}
	fast.last[0].progress = func() (uint32, int64, bool) { return 33, 0, delivered.Load() }
	if fast.stats(5000, 6000).beats(slow.stats(5000, 6000)) {
		t.Fatal("short ACK won a speed decision")
	}
	delivered.Store(true)
	if !fast.stats(5000, 6000).beats(slow.stats(5000, 6000)) {
		t.Fatal("later delivery failed to restore eligibility")
	}
}
