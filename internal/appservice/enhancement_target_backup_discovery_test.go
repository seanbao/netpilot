package appservice

import (
	"strings"
	"testing"
)

// A regular DIRECT request after the last race has aged out still belongs
// to an established destination. A lone late close must not buy an entire
// proxy visit. Initial discovery and current demand remain possible.
func TestEstablishedDirectCoverageAfterEarlierCompetition(t *testing.T) {
	for _, name := range []string{"outlier", "sparse", "quick", "sustained", "slow_exchange", "single_unmeasured"} {
		t.Run(name, func(t *testing.T) {
			p, e, f, x := directShortFixture(t)
			c := x.Query.Candidates[1]
			c.Identity = f.lease.private.binding.Roots[1].RuntimeIdentity + "/rn1:" + strings.Repeat("c", 32)
			x.Query.Candidates = append(x.Query.Candidates, c)
			e.candidates = x.Query.Candidates
			e.nativeAuthenticated = true
			now := x.ObservedAtUnixMS
			e.tlsComparedAt[1] = now - shortSlowRetryMS - 1
			rows := shortChangeSamples(t, x.CandidateIdentity, now-1350, 130, 120, 165)
			switch name {
			case "outlier":
				rows[1].ElapsedMS = 16
				rows[1].ObservedAtUnixMS = rows[1].StartedAtUnixMS + 16
			case "sparse":
				rows[0].StartedAtUnixMS -= shortSlowRetryMS
				rows[0].ObservedAtUnixMS -= shortSlowRetryMS
			case "quick", "slow_exchange":
				for i := range rows {
					r := &rows[i]
					r.ElapsedMS = 35
					r.ObservedAtUnixMS = r.StartedAtUnixMS + 35
					r.ShortExchangeMS = 140
					if name == "slow_exchange" {
						r.ShortExchangeMS = 302
					}
					r.shortObserved = r.StartedAtUnixMS + int64(r.ShortExchangeMS)
				}
			case "single_unmeasured":
				e.tlsComparedAt[1] = 0
				rows = rows[2:]
			}
			e.responseStarts = rows
			x.AttemptID = rows[len(rows)-1].AttemptID
			f.facts.StartedAtUnixMS = rows[len(rows)-1].StartedAtUnixMS
			next := p.stageShortExploration(e, f, x, now, nil)
			switch name {
			case "sustained", "slow_exchange":
				if next.shortOffer == nil || next.shortOffer.serial == nil || next.shortOffer.until > now+responseComparisonTTLMS {
					t.Fatal("fresh demand did not permit a bounded trial")
				}
			case "single_unmeasured":
				if next.shortOffer == nil || !next.shortOffer.firstMeasurement {
					t.Fatal("first real backup comparison was lost")
				}
			default:
				if next.shortOffer != nil || next.shortBudget != nil {
					t.Fatal("instantaneous jitter or sparse responses bought a relay visit")
				}
			}
		})
	}
}
