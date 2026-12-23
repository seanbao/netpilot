package appservice

import (
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// These fixtures control clocks, membership and observation lifetime. The
// real fallback sequence and timings use authenticated Linux HTTP/3.
func TestQUICSetupHintScopeAndTiming(t *testing.T) {
	for _, mode := range []string{"eligible", "same_target", "one_target", "overlap", "stale", "newer_view", "network", "grant", "candidate_window", "protocol", "changed_peer_generation", "retired", "unconfirmed", "new_members", "already_seen", "default_also_prompt", "cost_spread", "unstable_clock", "discarded", "clear_and_restore"} {
		t.Run(mode, func(t *testing.T) {
			_, ticket, base := quicTestCaseWithOrigin(t, true)
			q := &ticket.facts.Query
			q.Candidates[1].SemanticSHA256 = "sha256:" + strings.Repeat("1", 64)
			configured := q.Candidates[1]
			alt := configured
			alt.Identity = strings.Split(configured.Identity, "/")[0] + "/rn1:" + strings.Repeat("c", 32)
			alt.SemanticSHA256 = "sha256:" + strings.Repeat("2", 64)
			q.Candidates = append(q.Candidates, alt)
			ticket.captures[alt.Identity], _ = scopedNativeChainCapture(scopedChainCustodyForTest(alt.Identity, 1))
			now := base.exchange.ObservedAtUnixMS
			k := runtimeEnhancementLearningKey{OriginalAdapter: "DIRECT", Target: q.Target.Identity}
			k.Target.Value = "next.example"
			v := &runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{}, observedAt: now}
			learn := func(host string, c routing.ScopedNativeRankCandidate, age, setup, wire int64) {
				key := k
				key.Target.Value = host
				d := base
				d.capture = ticket.captures[c.Identity]
				x := &d.exchange
				x.StartedAtUnixMS = now - age - setup - wire
				x.ObservedAtUnixMS = now - age
				x.FirstReplyElapsedMS = uint32(wire)
				x.AttemptID = host + c.Identity
				x.CandidateIdentity = c.Identity
				x.QUICInitialFallbackUsed = true
				x.QUICInitialAttemptCount = 2
				v.observeRelaySetup(key, &d, now+60000, now)
				entry := v.entries[key]
				entry.nativeAuthenticated = true
				entry.candidates = slices.Clone(q.Candidates)
				if entry.udpTransfer == nil {
					entry.udpTransfer = &udpTransferLedger{}
				}
				entry.udpTransfer.Paths = append(entry.udpTransfer.Paths, udpTransferPath{Identity: c.Identity, LastKind: "datagram_bidirectional", LastAtUnixMS: x.ObservedAtUnixMS, LastAttempt: x.AttemptID})
				v.entries[key] = entry
			}
			// Deliberately use very different wire waits on these two other
			// targets. Only the relay association startup is transferable.
			learn("one.example", alt, 1900, 32, 150)
			learn("two.example", alt, 500, 40, 590)
			if len(v.quicSetups) != 2 {
				t.Fatal("missing setup observations")
			}
			switch mode {
			case "same_target":
				k.Target.Value = "one.example"
			case "one_target":
				v.quicSetups = v.quicSetups[:1]
			case "overlap":
				v.quicSetups[0].start = v.quicSetups[1].end - 1
			case "stale":
				v.quicSetups[0].until = now + 6000
			case "newer_view":
				v.observedAt++
			case "network":
				k.DNSContextID = "other"
			case "grant":
				k.Scope.SlotEpoch++
			case "candidate_window":
				k.CandidateWindow++
			case "protocol":
				ticket.facts.QUICInitial = "quic_v2_initial"
			case "changed_peer_generation":
				ticket.captures[alt.Identity], _ = scopedNativeChainCapture(scopedChainCustodyForTest(alt.Identity, 2))
			case "retired":
				v.entries[v.quicSetups[1].key].udpTransfer.Paths[0].RetiredAtUnixMS = now
			case "unconfirmed":
				key := v.quicSetups[0].key
				e := v.entries[key]
				e.nativeAuthenticated = false
				v.entries[key] = e
			case "new_members":
				q.Candidates[1].SemanticSHA256 = "sha256:" + strings.Repeat("9", 64)
			case "already_seen":
				v.entries[k] = runtimeEnhancementTargetLearningEntry{}
			case "default_also_prompt":
				learn("one.example", configured, 1900, 20, 220)
				learn("two.example", configured, 500, 35, 260)
			case "cost_spread":
				v.quicSetups[1].setup = 193
			case "unstable_clock":
				v.quicSetups[0].end = now + 1
			case "discarded":
				delete(v.entries, v.quicSetups[0].key)
			case "clear_and_restore":
				v = v.successor(now)
			}
			id, until := v.quicStandby(k, ticket.facts, ticket.captures, configured.Identity, now, now+6000)
			if mode == "eligible" {
				if id != alt.Identity || until != now-1900+responseComparisonTTLMS {
					t.Fatal("missing corroborated hint", id, until)
				}
			} else if id != "" || until != 0 {
				t.Fatal("unwarranted cold tie change", id, until)
			}
		})
	}
}

func TestQUICConfirmedWaitBothPathsAndSingleSpend(t *testing.T) {
	for _, mode := range []string{"confirmed", "unstable", "short", "missing_primary", "stale", "marked", "lost_health", "unconfirmed", "rotation", "late_wait", "reverse"} {
		t.Run(mode, func(t *testing.T) {
			ids := []string{"chosen", "standby"}
			w := &quicResponseWindow{fastRescue: new(atomic.Bool), through: 15000, paths: make(map[string]quicPath)}
			var health []routing.ScopedNativeRankHealth
			for i, id := range ids {
				var path quicPath
				for j := range path.last {
					path.last[j] = quicRound{reply: uint32(30 + i*145), at: int64(7500 - 2000*j - 800*i), until: 15000, progress: quicProgressForTest}
				}
				w.paths[id] = path
				health = append(health, routing.ScopedNativeRankHealth{Identity: id, Health: routing.PathHealth{EvidenceCount: 3, State: routing.PathHealthHealthy}})
			}
			p := w.paths["chosen"]
			switch mode {
			case "unstable":
				p.last[1].reply = 700
			case "short":
				w.through = 8900
			case "missing_primary":
				p.last[2] = quicRound{}
			case "stale":
				p.last[2].until = 8800
			case "marked":
				w.fastRescue.Store(true)
			case "lost_health":
				health[1].Health.State = routing.PathHealthUnhealthy
			case "unconfirmed":
				p.last[1].progress = func() (uint32, int64, bool) { return 10, 0, false }
			case "rotation":
				w.previous = &quicPeerHistory{}
			case "late_wait":
				p.last[0].progress = func() (uint32, int64, bool) { return 100, 7600, false }
			case "reverse":
				slices.Reverse(ids)
			}
			w.paths["chosen"] = p
			var wg sync.WaitGroup
			var takes atomic.Int32
			for range 12 {
				wg.Go(func() {
					if wait := w.confirmedWait(ids, health, 8000, 9000); wait != 0 {
						if wait != 450*time.Millisecond {
							t.Errorf("unexpected timer %v", wait)
						}
						takes.Add(1)
					}
				})
			}
			wg.Wait()
			if mode == "confirmed" && takes.Load() != 1 || mode != "confirmed" && takes.Load() != 0 {
				t.Fatalf("%d early claims", takes.Load())
			}
		})
	}
}
