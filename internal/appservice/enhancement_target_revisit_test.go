package appservice

import (
	"fmt"
	"slices"
	"testing"

	"github.com/seanbao/netpilot/internal/routing"
)

func TestInteractionRevisitRequiresDeliveredTrialAndIndependentFastVisits(t *testing.T) {
	for _, direct := range []bool{false, true} {
		t.Run(fmt.Sprintf("direct=%t", direct), func(t *testing.T) {
			fixture := shortExplorationFixture
			if direct {
				fixture = directShortFixture
			}
			_, e, f, x := fixture(t)
			q, now := x.Query, x.ObservedAtUnixMS
			e.candidates = slices.Clone(q.Candidates)
			e.paths = make([]routing.BoundPathRef, len(e.candidates))
			for j, c := range e.candidates {
				e.paths[j] = routing.BoundPathRef{Name: c.Identity}
				e.candidates[j].SemanticSHA256 = speedPriorHash(j)
			}
			q.Candidates = e.candidates
			k := runtimeEnhancementLearningKey{Target: q.Target.Identity}
			keys := testInteractionRow(2, now-9999).interactionKeys
			var snapshot routing.TargetEvidenceSnapshot
			e.responseStarts = nil
			primary := e.candidateIndex(q.OriginalCandidateIdentity)
			peer := len(e.candidates) - 1
			added := make(map[routing.TargetObservation]bool)
			for _, j := range []int{primary, peer} {
				path := e.paths[j]
				r := routing.TargetEvidenceRecord{Key: routing.TargetEvidenceKey{Path: path, Target: q.Target.Identity, Level: routing.TargetEvidenceBidirectional}}
				chain, ok := scopedNativeChainCapture(scopedChainCustodyForTest(e.candidates[j].Identity, 1))
				if !ok {
					t.Fatal("missing path")
				}
				for n := 0; n < 3; n++ {
					at, duration := now-int64(3-n)*15000, int64(80)
					if j == primary {
						at = now - 55000
						duration = 850
					}
					m := runtimeScopedResponseStart{CandidateIdentity: e.candidates[j].Identity, AttemptID: fmt.Sprintf("visit-%d-%d", j, n), StartedAtUnixMS: at, ObservedAtUnixMS: at + duration, ElapsedMS: uint32(duration), ValidUntilUnixMS: now + 60000, interactionEnd: at + duration + 5, interactionFamily: q.SpeedDestination.Family, interactionOriginal: q.OriginalCandidateIdentity, chain: chain, explored: j == peer && n == 0}
					event := routing.TargetObservation{Key: r.Key, RequestID: m.AttemptID, ObservedAtUnixMS: m.interactionEnd, StartedAtUnixMS: at, ValidUntilUnixMS: m.ValidUntilUnixMS, Outcome: routing.TargetEvidenceSuccess}
					r.Events = append(r.Events, event)
					e.responseStarts = append(e.responseStarts, m)
					if j == primary {
						break
					}
					if n == 2 {
						added[event] = true
					}
				}
				r.Summary = routing.TargetEvidenceSummary{State: routing.TargetEvidenceAvailable, SuccessCount: uint16(len(r.Events)), ConfidenceBPS: 10000, LastObservedUnixMS: r.Events[len(r.Events)-1].ObservedAtUnixMS, ValidUntilUnixMS: now + 60000}
				snapshot.Records = append(snapshot.Records, r)
			}
			// Four complete, non-overlapping visits may support a shorter
			// same-session hint even when the original is under 500 ms.
			for _, kind := range []string{"moderate", "three", "border", "late", "overlap", "duplicate", "weaker fourth"} {
				t.Run(kind, func(t *testing.T) {
					cp := e
					rows := slices.Clone(e.responseStarts)
					rows = append(rows, rows[len(rows)-1])
					inputs := snapshot
					inputs.Records = slices.Clone(snapshot.Records)
					for j := range inputs.Records {
						inputs.Records[j].Events = nil
					}
					var final routing.TargetObservation
					for j := range rows {
						r := &rows[j]
						r.AttemptID = fmt.Sprint("new-", j)
						r.StartedAtUnixMS = now - 50000 + int64(j)*10000
						r.ElapsedMS = 30
						if j == 0 {
							r.ElapsedMS = 230
						}
						if kind == "border" && j == 1 {
							r.ElapsedMS = 58
						}
						if kind == "weaker fourth" && j == 4 {
							r.ElapsedMS = 60
						}
						if kind == "late" && j == 0 {
							r.ValidUntilUnixMS = now
						}
						if kind == "overlap" && j == 4 {
							r.StartedAtUnixMS = rows[3].interactionEnd - 1
						}
						if kind == "duplicate" && j == 4 {
							r.AttemptID = rows[3].AttemptID
						}
						r.ObservedAtUnixMS = r.StartedAtUnixMS + int64(r.ElapsedMS)
						r.interactionEnd = r.ObservedAtUnixMS + 3
						if kind == "three" && j == 4 {
							break
						}
						index := 1
						if j == 0 {
							index = 0
						}
						entry := &inputs.Records[index]
						final = routing.TargetObservation{Key: entry.Key, RequestID: r.AttemptID, ObservedAtUnixMS: r.interactionEnd, StartedAtUnixMS: r.StartedAtUnixMS, ValidUntilUnixMS: r.ValidUntilUnixMS, Outcome: routing.TargetEvidenceSuccess}
						entry.Events = append(entry.Events, final)
						entry.Summary.SuccessCount = uint16(len(entry.Events))
						entry.Summary.LastObservedUnixMS = r.interactionEnd
					}
					if kind == "three" {
						rows = rows[:4]
					}
					cp.responseStarts = rows
					h := recentDelivery(t.Context(), k, keys, q, &f.lease.private.binding, &cp, inputs, map[routing.TargetObservation]bool{final: true}, now)
					if kind == "moderate" {
						if h == nil || h.row.expires != rows[0].StartedAtUnixMS+420000 || h.row.fastUpper != 33 {
							t.Fatal("missing short horizon", h)
						}
					} else if h != nil {
						t.Fatalf("unexpected reuse: %s", kind)
					}
				})
			}
			for _, tc := range []string{"second delayed", "prior already usable", "incomplete", "earlier regressed", "second regressed", "overlap", "wrong carrier", "no proof", "same attempt", "two weak openings", "old attempt beyond current branch"} {
				t.Run(tc, func(t *testing.T) {
					cp := e
					rows := slices.Clone(e.responseStarts)
					rows[1].explored = false
					first, second := rows[1], rows[1]
					first.explored = true
					first.AttemptID, second.AttemptID = "paid", "second"
					first.StartedAtUnixMS, second.StartedAtUnixMS = now-52000, now-49000
					first.ElapsedMS, second.ElapsedMS = 145, 312
					switch tc {
					case "prior already usable":
						second.ElapsedMS = 162
					case "earlier regressed":
						first.ElapsedMS = 430
					case "second regressed":
						second.ElapsedMS = 440
					case "wrong carrier":
						first.chain, _ = scopedNativeChainCapture(scopedChainCustodyForTest(first.CandidateIdentity, 3))
					case "same attempt":
						second.AttemptID = first.AttemptID
					case "overlap":
						second.StartedAtUnixMS = first.StartedAtUnixMS + 30
					case "two weak openings":
						first.ElapsedMS = 300
					case "old attempt beyond current branch":
						first.ValidUntilUnixMS = now
					}
					inputs := snapshot
					inputs.Records = slices.Clone(snapshot.Records)
					rs := &inputs.Records[1]
					var extra []routing.TargetObservation
					for _, a := range []*runtimeScopedResponseStart{&first, &second} {
						a.ObservedAtUnixMS = a.StartedAtUnixMS + int64(a.ElapsedMS)
						a.interactionEnd = a.ObservedAtUnixMS + 3
						if tc == "no proof" && a == &first {
							continue
						}
						extra = append(extra, routing.TargetObservation{Key: rs.Key, RequestID: a.AttemptID, ObservedAtUnixMS: a.interactionEnd, StartedAtUnixMS: a.StartedAtUnixMS, ValidUntilUnixMS: a.ValidUntilUnixMS, Outcome: routing.TargetEvidenceSuccess})
					}
					if tc == "incomplete" {
						first.interactionEnd = 0
					}
					rs.Events = append(extra, rs.Events...)
					rs.Summary.SuccessCount = uint16(len(rs.Events))
					cp.responseStarts = slices.Insert(rows, 1, first, second)
					got := recentDelivery(t.Context(), k, keys, q, &f.lease.private.binding, &cp, inputs, added, now)
					if tc == "second delayed" || tc == "two weak openings" {
						if got == nil || got.row.expires != rows[0].StartedAtUnixMS+420000 {
							t.Fatal("missing bounded warm-up", got)
						}
					} else if got != nil {
						t.Fatal("inadmissible extended warm-up")
					}
				})
			}
			for _, kind := range []string{"warm start", "two originals", "first too slow", "first unproven", "first was fast", "non independent", "different first chain", "original regains lead", "changed original", "stale tail", "failed during warmup"} {
				t.Run(kind, func(t *testing.T) {
					cp := e
					rows := slices.Clone(e.responseStarts)
					cp.responseStarts = rows
					inputs := snapshot
					inputs.Records = slices.Clone(inputs.Records)
					events := added
					n := 1
					extra := rows[1]
					extra.StartedAtUnixMS = now - 50000
					extra.ElapsedMS = 350
					rows[1].explored = false
					switch kind {
					case "first too slow":
						extra.ElapsedMS = 450
					case "first was fast":
						extra.ElapsedMS = 110
					case "non independent":
						extra.StartedAtUnixMS = rows[0].interactionEnd - 1
					case "different first chain":
						extra.chain, _ = scopedNativeChainCapture(scopedChainCustodyForTest(extra.CandidateIdentity, 2))
					case "two originals", "original regains lead", "changed original":
						n = 0
						rows[1].explored = true
						extra = rows[0]
						extra.StartedAtUnixMS = now - 50000
						extra.ElapsedMS = 600
						if kind == "original regains lead" {
							extra.ElapsedMS = 100
						}
						if kind == "changed original" {
							extra.chain, _ = scopedNativeChainCapture(scopedChainCustodyForTest(extra.CandidateIdentity, 2))
						}
					case "stale tail":
						rows[1].interactionEnd = 0
					case "failed during warmup":
						events = map[routing.TargetObservation]bool{{Outcome: routing.TargetEvidenceFailure}: true}
					}
					extra.AttemptID = "another delivery"
					extra.ObservedAtUnixMS = extra.StartedAtUnixMS + int64(extra.ElapsedMS)
					extra.interactionEnd = extra.ObservedAtUnixMS + 5
					cp.responseStarts = slices.Insert(rows, 1, extra)
					if kind != "first unproven" {
						r := &inputs.Records[n]
						event := routing.TargetObservation{Key: r.Key, RequestID: extra.AttemptID, ObservedAtUnixMS: extra.interactionEnd, StartedAtUnixMS: extra.StartedAtUnixMS, ValidUntilUnixMS: extra.ValidUntilUnixMS, Outcome: routing.TargetEvidenceSuccess}
						r.Events = slices.Insert(slices.Clone(r.Events), 1-n, event)
						r.Summary.SuccessCount++
					}
					signal := recentDelivery(t.Context(), k, keys, q, &f.lease.private.binding, &cp, inputs, events, now)
					if kind != "warm start" && kind != "two originals" {
						if signal != nil {
							t.Fatal("admitted invalid context")
						}
						return
					}
					ttl := revisitLifetimeMS
					if n == 1 {
						ttl -= 2 * shortSlowRetryMS
					}
					if signal == nil || signal.row.winner != e.candidates[peer].SemanticSHA256 || signal.row.expires != rows[0].StartedAtUnixMS+ttl {
						t.Fatal("no anchored hint", signal)
					}
				})
			}
			cases := []string{"complete", "delayed original", "idle original", "delayed trial", "unproven original", "sparse severe", "sparse beyond claim", "sparse moderate", "slower sibling", "faster sibling", "missing sibling proof", "no trial", "overlap", "close delayed", "missing transfer", "missing authority", "ordinary recovery", "parallel retry", "different path", "late evidence", "no issuer", "different direction", "mixed phase", "wrong family", "weak lead", "wrong path", "old chain", "not enough", "late window"}
			for _, kind := range cases {
				if direct && (kind == "slower sibling" || kind == "faster sibling" || kind == "missing sibling proof") {
					continue
				}
				t.Run(kind, func(t *testing.T) {
					copy := e
					copy.responseStarts = slices.Clone(e.responseStarts)
					copy.candidates = slices.Clone(e.candidates)
					m := copy.responseStarts
					inputs := snapshot
					events := added
					nowRead := now
					b := f.lease.private.binding
					switch kind {
					case "sparse severe", "sparse beyond claim", "sparse moderate":
						wait := int64(70000)
						if kind == "sparse beyond claim" {
							wait = 90000
						}
						if kind == "sparse moderate" {
							m[0].ElapsedMS = 610
						}
						m[0].ObservedAtUnixMS = m[1].StartedAtUnixMS - wait
						m[0].interactionEnd = m[0].ObservedAtUnixMS + 5
						m[0].StartedAtUnixMS = m[0].ObservedAtUnixMS - int64(m[0].ElapsedMS)
						inputs.Records = slices.Clone(snapshot.Records)
						inputs.Records[0].Events = slices.Clone(snapshot.Records[0].Events)
						event := &inputs.Records[0].Events[0]
						event.StartedAtUnixMS = m[0].StartedAtUnixMS
						event.ObservedAtUnixMS = m[0].interactionEnd
						inputs.Records[0].Summary.LastObservedUnixMS = event.ObservedAtUnixMS
					case "slower sibling", "faster sibling", "missing sibling proof":
						alt := m[1]
						alt.AttemptID = "earlier-sibling"
						alt.CandidateIdentity = q.Candidates[1].Identity
						alt.chain, _ = scopedNativeChainCapture(scopedChainCustodyForTest(alt.CandidateIdentity, 1))
						alt.StartedAtUnixMS = now - 20000
						alt.ElapsedMS = 400
						if kind == "faster sibling" {
							alt.ElapsedMS = 76
						}
						alt.ObservedAtUnixMS = alt.StartedAtUnixMS + int64(alt.ElapsedMS)
						alt.interactionEnd = alt.ObservedAtUnixMS + 3
						copy.responseStarts = slices.Insert(m, 3, alt)
						proof := routing.TargetEvidenceRecord{Key: routing.TargetEvidenceKey{Path: e.paths[1], Target: q.Target.Identity, Level: routing.TargetEvidenceBidirectional}}
						proof.Events = []routing.TargetObservation{{Key: proof.Key, RequestID: alt.AttemptID, StartedAtUnixMS: alt.StartedAtUnixMS, ObservedAtUnixMS: alt.interactionEnd, ValidUntilUnixMS: alt.ValidUntilUnixMS, Outcome: routing.TargetEvidenceSuccess}}
						if kind != "missing sibling proof" {
							inputs.Records = append(slices.Clone(inputs.Records), proof)
						}
					case "delayed original", "idle original", "unproven original", "delayed trial":
						j := 0
						if kind == "delayed trial" {
							j = 1
						}
						m[j].delayedClose, m[j].interactionEnd = m[j].ObservedAtUnixMS+1000, 0
						if kind == "idle original" {
							m[j].delayedClose = m[j].ObservedAtUnixMS + 3001
						}
						if kind == "unproven original" {
							inputs.Records = inputs.Records[1:]
						}
					case "no trial":
						m[1].explored = false
					case "overlap":
						m[1].StartedAtUnixMS = m[0].interactionEnd - 5
					case "close delayed":
						m[2].interactionEnd += 900
					case "missing transfer":
						m[3].interactionEnd = 0
					case "missing authority":
						b.Permissions.ProxyToDirect = new(bool)
						b.Permissions.DirectToProxy = new(bool)
					case "ordinary recovery":
						m[0].ElapsedMS = 180
					case "parallel retry":
						m[2].explored = true
					case "different path":
						m[1].CandidateIdentity = q.OriginalCandidateIdentity
					case "late evidence":
						nowRead += 6000
					case "no issuer":
						events = nil
					case "different direction":
						copy.candidates[peer].Direction = e.candidates[primary].Direction
					case "mixed phase":
						m[0].InitialDataMS = 900
					case "wrong family":
						m[3].interactionFamily = "invalid"
					case "weak lead":
						m[1].interactionEnd += 150
					case "wrong path":
						inputs.Records = inputs.Records[1:]
					case "old chain":
						m[2].chain = runtimeScopedNativeChainCapture{}
					case "not enough":
						copy.responseStarts = m[:3]
					case "late window":
						m[0].ValidUntilUnixMS = now
					}
					signal := recentDelivery(t.Context(), k, keys, q, &b, &copy, inputs, events, nowRead)
					if kind != "complete" && kind != "delayed original" && kind != "slower sibling" && kind != "sparse severe" {
						if signal != nil {
							t.Fatal("unqualified short visit biased next launch")
						}
						return
					}
					if signal == nil || signal.row.winner != e.candidates[peer].SemanticSHA256 || signal.row.service != "" || signal.row.alias != "" || signal.row.expires != m[0].StartedAtUnixMS+revisitLifetimeMS {
						t.Fatal("missing recent exact-target preference", signal)
					}
				})
			}
		})
	}
}

func TestInteractionRevisitOnlySameLiveOccurrence(t *testing.T) {
	for _, stable := range []bool{true, false} {
		t.Run(fmt.Sprintf("stable=%t", stable), func(t *testing.T) {
			testRevisitOccurrence(t, stable)
		})
	}
}

func testRevisitOccurrence(t *testing.T, stable bool) {
	cases := []string{"current", "jitter hold", "revoke", "expiry", "dns expired", "epoch", "changed owner", "unrelated target", "port", "different family", "missing branch", "cold reboot", "existing health", "changed proof", "other consent", "trial", "withdraw after rank"}
	if stable {
		cases = append(cases, "stronger row")
	} else {
		cases = append(cases, "route epoch", "dns epoch", "network revision", "network generation", "dns context", "unknown network", "changed semantics", "missing semantic", "another live link", "malformed link", "changed owner generation")
	}
	for _, tc := range cases {
		t.Run(tc, func(t *testing.T) {
			p, _, f, x := directShortFixture(t)
			q := x.Query
			now := x.ObservedAtUnixMS
			q.Target.Identity.Kind = routing.TargetDomain
			q.Target.Identity.Value = "first.return.example"
			q.Target.Identity.Family = routing.TargetFamilyAny
			q.Target.Identity.Protocol = routing.TargetTCP
			q.Target.DNSValidUntilUnixMS = now + 60000
			q.SpeedDestination.Family = "ipv4"
			p.collection.private.catalog.NativeRules[0].RuleDescriptorKnown = true
			for i := range q.Candidates {
				q.Candidates[i].SemanticSHA256 = speedPriorHash(i)
			}
			k := runtimeEnhancementLearningKey{DNSContextID: "dns", Target: q.Target.Identity, RuleSpace: q.RuleSpace, RuleFingerprint: q.RuleFingerprint, BindingOrdinal: q.BindingOrdinal, OriginalAdapter: q.OriginalAdapter, RuleProviderSemanticSHA256: q.RuleProviderSemanticSHA256}
			k.Scope = runtimeEnhancementLearningScopeKey{ProfileID: p.profile.ID, Lineage: "lineage", ConfigurationRevision: speedPriorHash("config"), RecordSHA256: speedPriorHash("grant"), Network: p.network}
			k.Scope.Network.DNSEpoch = 1
			k.Scope.Network.IPv4Available = true
			k.Scope.Network.StableUnderlaySHA256 = speedPriorHash("link")
			var keys interactionKeys
			var ok bool
			if stable {
				keys, ok = p.interactionLookup(k, q, now, true)
			} else {
				n := &k.Scope.Network
				n.StableUnderlaySHA256 = ""
				n.OpaqueID = "network:observed"
				n.RouteEpoch, n.AndroidNetworkGeneration, n.Generation = 4, 3, 7
				p.network = *n
				if _, admitted := p.interactionLookup(k, q, now, true); admitted {
					t.Fatal("live epoch admitted to permanent history")
				}
				keys, ok = p.sessionRevisitKeys(k, q, now)
				if keys.alias != "" || keys.service != "" || keys.aliasUntil != 0 {
					t.Fatal("linked an unrelated service")
				}
			}
			if !ok {
				t.Fatal("no exact key")
			}
			prev := testInteractionRow(1, now-380_000)
			prev.interactionKeys = keys
			prev.winner, prev.other = q.Candidates[1].SemanticSHA256, q.Candidates[0].SemanticSHA256
			prev.expires = prev.first + revisitLifetimeMS
			r := &interactionRevisit{row: prev, occurrence: speedPriorHash(k)}
			state := &runtimeEnhancementTargetLearningView{observedAt: prev.observed}
			state.setRevisit(keys.key, r, now)
			p.core = &sqliteCoreStateStore{}
			ledger := emptyInteractionView()
			in := routing.ScopedNativeRankInput{NowUnixMS: now, ValidUntilUnixMS: now + 15000, Network: p.network, ProfileFallbackProtocol: routing.TargetTCP, ColdOriginalIdentity: q.OriginalCandidateIdentity}
			switch tc {
			case "jitter hold":
				r.pausedAt = now - 50
			case "revoke":
				f.lease.private.binding.Permissions.DirectToProxy = new(bool)
			case "expiry":
				r.row.expires = now + 5000
			case "dns expired":
				q.Target.DNSValidUntilUnixMS = now
			case "epoch":
				k.Scope.CollectionEpoch++
			case "changed owner":
				k.Scope.CatalogIdentitySHA256 = speedPriorHash(6)
			case "unrelated target":
				q.Target.Identity.Value = "second.return.example"
				k.Target = q.Target.Identity
			case "port":
				q.Target.Identity.Port++
				k.Target = q.Target.Identity
			case "different family":
				q.SpeedDestination.Family = "ipv6"
			case "missing branch":
				q.Candidates = q.Candidates[:1]
			case "cold reboot":
				state = state.successor(now)
			case "existing health":
				in.Health = []routing.ScopedNativeRankHealth{{Identity: q.OriginalCandidateIdentity}}
			case "route epoch":
				k.Scope.Network.RouteEpoch++
			case "dns epoch":
				k.Scope.Network.DNSEpoch++
			case "network revision":
				k.Scope.Network.Generation++
			case "network generation":
				k.Scope.Network.AndroidNetworkGeneration++
			case "dns context":
				k.DNSContextID = "other"
			case "unknown network":
				k.Scope.Network.AndroidNetworkGeneration = 0
			case "changed semantics":
				q.Candidates[1].SemanticSHA256 = speedPriorHash("new")
			case "missing semantic":
				q.Candidates[1].SemanticSHA256 = ""
			case "another live link":
				p.network.RouteEpoch++
			case "malformed link":
				k.Scope.Network.StableUnderlaySHA256 = "incomplete"
			case "changed owner generation":
				k.Scope.SlotEpoch++
			case "changed proof":
				k.Scope.Network.StableUnderlaySHA256 = speedPriorHash("another")
			case "other consent":
				k.Scope.RecordSHA256 = speedPriorHash("grant B")
			case "stronger row":
				strong := prev
				strong.winner, strong.other = prev.other, prev.winner
				ledger.add(&strong)
			case "trial":
				in.TransferTrialPreference = &routing.TransferTrialPreference{}
			}
			if !stable && tc != "another live link" {
				p.network = k.Scope.Network
				in.Network = p.network
			}
			p.cache.view.Store(state)
			p.core.interactions.Store(ledger)
			st := &runtimeScopedSelectionTicket{learner: p, lease: f.lease, key: k, facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: q}}
			st.applyInteraction(&in, now+5000)
			if tc == "stronger row" {
				if st.revisit || in.InteractionWinner != q.OriginalCandidateIdentity {
					t.Fatal("overrode full evidence")
				}
				return
			}
			if tc != "current" && tc != "withdraw after rank" {
				if in.InteractionWinner != "" || st.revisit || st.interaction != nil {
					t.Fatal("escaped scope")
				}
				return
			}
			if in.InteractionWinner != q.Candidates[1].Identity || !st.historyCurrent() || !st.revisit || st.interaction != &r.row {
				t.Fatal("not admitted for current occurrence", in.InteractionWinner)
			}
			if tc == "withdraw after rank" {
				next := state.successor(now)
				next.inheritRevisits(state, now)
				next.setRevisit(keys.key, nil, now)
				p.cache.view.Store(next)
				if st.historyCurrent() || len(state.revisits) != 1 {
					t.Fatal("stale read survived withdrawal or mutated snapshot")
				}
			}
		})
	}
}

func TestInteractionRevisitBoundedAndEphemeral(t *testing.T) {
	v := &runtimeEnhancementTargetLearningView{}
	now := int64(6000000)
	for i := 0; i < maxRevisits+13; i++ {
		sample := testInteractionRow(i, now+int64(i))
		sample.expires = sample.first + revisitLifetimeMS
		v.setRevisit(sample.key, &interactionRevisit{row: sample}, now)
	}
	if len(v.revisits) != maxRevisits || v.revisits[testInteractionRow(12, now).key] != nil || v.revisits[testInteractionRow(13, now).key] == nil {
		t.Fatal("retention cap")
	}
	at := v.revisitExpiry
	next := v.successor(at)
	next.inheritRevisits(v, at)
	if len(next.revisits) != maxRevisits-1 || next.revisitExpiry != at+1 || len(v.revisits) != maxRevisits {
		t.Fatal("expiry must not mutate a reader")
	}
	final := next.successor(now + revisitLifetimeMS)
	final.inheritRevisits(next, now+revisitLifetimeMS)
	if len(final.revisits) != 0 || final.revisitExpiry != 0 {
		t.Fatal("expired transient memory")
	}
	restored := newRuntimeEnhancementTargetLearningStore(runtimeEnhancementTargetCacheStateFromView(v)).view.Load()
	if restored != nil && len(restored.revisits) != 0 {
		t.Fatal("revisit persisted")
	}
}

func TestInteractionRevisitWithdrawalDoesNotRefresh(t *testing.T) {
	now := int64(1800000)
	r := interactionRevisit{row: testInteractionRow(1, now-380_000)}
	r.row.expires = r.row.first + revisitLifetimeMS
	before := r
	for _, mode := range []string{"prompt", "older failure", "recent failure", "no reply", "another winner", "delayed", "wrong proof", "missing timing", "expired", "trial", "bulk"} {
		t.Run(mode, func(t *testing.T) {
			sample := runtimeScopedResponseStart{CandidateIdentity: "winner", AttemptID: "current", StartedAtUnixMS: now - 70, ObservedAtUnixMS: now - 5, interactionEnd: now}
			e := runtimeEnhancementTargetLearningEntry{candidates: []routing.ScopedNativeRankCandidate{{Identity: "winner", SemanticSHA256: r.row.winner}}, paths: []routing.BoundPathRef{{Name: "winner"}}}
			obs := routing.TargetObservation{Key: routing.TargetEvidenceKey{Path: e.paths[0], Level: routing.TargetEvidenceBidirectional}, RequestID: sample.AttemptID, StartedAtUnixMS: sample.StartedAtUnixMS, ObservedAtUnixMS: now - 1, ValidUntilUnixMS: now + 500, Outcome: routing.TargetEvidenceSuccess}
			at := now
			switch mode {
			case "older failure":
				obs.ObservedAtUnixMS = r.row.observed
				obs.Outcome = routing.TargetEvidenceFailure
			case "recent failure":
				obs.Outcome = routing.TargetEvidenceFailure
			case "no reply":
				obs.Outcome = routing.TargetEvidenceUnknown
			case "another winner":
				e.candidates[0].SemanticSHA256 = speedPriorHash("different")
			case "delayed":
				sample.StartedAtUnixMS -= 500
				obs.StartedAtUnixMS = sample.StartedAtUnixMS
			case "wrong proof":
				obs.RequestID = "not this one"
			case "missing timing":
				sample.interactionEnd = 0
			case "expired":
				at = r.row.expires
			case "trial":
				e.trial = &RuntimeEnhancementTransferTrial{}
			case "bulk":
				e.bulkActivity = &scopedBulkActivity{until: now + 100}
			}
			e.responseStarts = []runtimeScopedResponseStart{sample}
			if got := r.afterDelivery(&e, map[routing.TargetObservation]bool{obs: true}, at); (got == nil) != (mode != "prompt" && mode != "older failure") || got != nil && got != &r || r != before {
				t.Fatal("wrong decision or extended horizon", got)
			}
		})
	}
}

func TestInteractionRevisitIsolatedDelayRequiresIndependentRecovery(t *testing.T) {
	const now = int64(500000)
	for _, tc := range []string{"recovers", "failure", "repeated", "overlap", "expired window", "expired hint", "only handshake", "still slow", "trial", "earlier receipt", "incomplete", "not ahead", "long stall", "different carrier", "conflicting events"} {
		t.Run(tc, func(t *testing.T) {
			r := interactionRevisit{row: testInteractionRow(1, now-30000)}
			r.row.slowLower, r.row.slowMedian = 905, 960
			r.row.expires = r.row.first + revisitLifetimeMS
			e := runtimeEnhancementTargetLearningEntry{candidates: []routing.ScopedNativeRankCandidate{{Identity: "winner", SemanticSHA256: r.row.winner}}, paths: []routing.BoundPathRef{{Name: "winner"}}}
			add := func(name string, start, elapsed int64) routing.TargetObservation {
				m := runtimeScopedResponseStart{CandidateIdentity: "winner", AttemptID: name, StartedAtUnixMS: start, ObservedAtUnixMS: start + elapsed - 3, ElapsedMS: uint32(elapsed - 3), interactionEnd: start + elapsed}
				e.responseStarts = append(e.responseStarts, m)
				return routing.TargetObservation{Key: routing.TargetEvidenceKey{Path: e.paths[0], Level: routing.TargetEvidenceBidirectional}, RequestID: name, StartedAtUnixMS: start, ObservedAtUnixMS: m.interactionEnd, ValidUntilUnixMS: now + 100000, Outcome: routing.TargetEvidenceSuccess}
			}
			one := add("jitter", now-355, 355)
			initial := map[routing.TargetObservation]bool{one: true}
			switch tc {
			case "not ahead":
				r.row.slowLower = 600
			case "long stall":
				e.responseStarts[0].ElapsedMS = 510
			case "conflicting events":
				initial[add("other", now-1500, 301)] = true
			}
			before := r
			hold := r.afterDelivery(&e, initial, now)
			if before != r {
				t.Fatal("old view was mutated")
			}
			if tc == "not ahead" || tc == "long stall" || tc == "conflicting events" {
				if hold != nil {
					t.Fatal("negative evidence survived")
				}
				return
			}
			if hold == nil || hold == &r || hold.row != r.row || hold.pausedAt != now {
				t.Fatal("no distinct suspended snapshot")
			}
			at := now + 12000
			recovery := add("recovery", at-85, 85)
			m := &e.responseStarts[1]
			switch tc {
			case "failure":
				recovery.Outcome = routing.TargetEvidenceFailure
			case "repeated":
				m.ElapsedMS = 309
			case "overlap":
				m.StartedAtUnixMS = now - 10
				recovery.StartedAtUnixMS = m.StartedAtUnixMS
			case "expired window":
				at = now + responseComparisonTTLMS
			case "expired hint":
				at = r.row.expires
			case "only handshake":
				m.interactionEnd = 0
			case "still slow":
				m.ElapsedMS = 239
			case "trial":
				m.explored = true
			case "earlier receipt":
				m.StartedAtUnixMS = now - 145
				m.interactionEnd = now - 60
				m.ObservedAtUnixMS = now - 65
				recovery.StartedAtUnixMS = m.StartedAtUnixMS
				recovery.ObservedAtUnixMS = m.interactionEnd
			case "incomplete":
				recovery.RequestID = "other"
			case "different carrier":
				e.candidates[0].SemanticSHA256 = speedPriorHash("other")
			}
			next := hold.afterDelivery(&e, map[routing.TargetObservation]bool{recovery: true}, at)
			if hold.pausedAt != now || hold.row != before.row {
				t.Fatal("pending snapshot mutated")
			}
			if tc == "recovers" {
				if next == nil || next.pausedAt != 0 || *next != r || next == &r {
					t.Fatal("recovery lost original timing or eligibility")
				}
			} else if next != nil {
				t.Fatal("unproven recovery")
			}
		})
	}
}

// A real delay can exceed the absolute "slow" threshold while still
// completing in under half the other path's fastest first reply. Use
// only interval and receipt data, never a hostname or adapter preference.
func TestInteractionRevisitSlowOutlierNeedsTwoIndependentCompletions(t *testing.T) {
	const now int64 = 500000
	for _, variant := range []string{"two", "reversed", "one", "together", "duplicate", "overlap", "expired receipt", "expired recovery", "different path", "weak opening", "repeated slowdown", "time reversal", "expiry", "tie", "extreme", "failure", "no terminal", "trial"} {
		t.Run(variant, func(t *testing.T) {
			r := interactionRevisit{row: testInteractionRow(1, now-22000)}
			r.row.slowLower, r.row.slowMedian = 1282, 1282
			r.row.fastUpper, r.row.fastMedian = 169, 110
			r.row.expires = r.row.first + revisitLifetimeMS
			e := runtimeEnhancementTargetLearningEntry{candidates: []routing.ScopedNativeRankCandidate{{Identity: "winner", SemanticSHA256: r.row.winner}}, paths: []routing.BoundPathRef{{Name: "path"}}}
			add := func(id string, start, ms int64) routing.TargetObservation {
				s := runtimeScopedResponseStart{CandidateIdentity: "winner", AttemptID: id, StartedAtUnixMS: start, ObservedAtUnixMS: start + ms - 2, ElapsedMS: uint32(ms - 2), interactionEnd: start + ms, ValidUntilUnixMS: now + 100000}
				e.responseStarts = append(e.responseStarts, s)
				return routing.TargetObservation{Key: routing.TargetEvidenceKey{Path: e.paths[0], Level: routing.TargetEvidenceBidirectional}, RequestID: id, StartedAtUnixMS: start, ObservedAtUnixMS: start + ms, ValidUntilUnixMS: now + 100000, Outcome: routing.TargetEvidenceSuccess}
			}
			slow := int64(606)
			switch variant {
			case "extreme":
				r.row.slowLower = 2200
				slow = 810
			case "tie":
				r.row.slowLower = 1100
			case "weak opening":
				r.fourDeliveries = true
			}
			base := r
			jitter := add("temporary", now-slow, slow)
			if variant == "expired receipt" {
				jitter.ValidUntilUnixMS = now + 6500
			}
			hold := r.afterDelivery(&e, map[routing.TargetObservation]bool{jitter: true}, now)
			if r != base {
				t.Fatal("initial row mutated")
			}
			if variant == "tie" || variant == "extreme" || variant == "weak opening" {
				if hold != nil {
					t.Fatal("lost lead or ambiguous claim became eligible")
				}
				return
			}
			if hold == nil || hold.pausedAt != now || hold.row != base.row {
				t.Fatal("reversible jitter must suspend the exact existing hint")
			}
			a := add("a", now+4000, 104)
			if variant == "expired recovery" {
				a.ValidUntilUnixMS = now + 6500
			}
			start, latency := now+8000, int64(153)
			switch variant {
			case "time reversal":
				start = now - 500
			case "overlap":
				start = now + 4010
			case "repeated slowdown":
				latency = 303
			}
			b := add("b", start, latency)
			at := now + 9000
			switch variant {
			case "different path":
				b.Key.Path.Name = "other"
			case "expiry":
				at = now + responseComparisonTTLMS
			case "failure":
				b.Outcome = routing.TargetEvidenceFailure
			case "no terminal":
				e.responseStarts[2].interactionEnd = 0
			case "trial":
				e.responseStarts[2].explored = true
			case "duplicate":
				b = a
				b.AttemptID = "second-progress"
			}
			firstAt := now + 5000
			if variant == "reversed" {
				a, b = b, a
				firstAt = at - 1
			}
			items := map[routing.TargetObservation]bool{b: true}
			if variant == "together" || variant == "duplicate" || variant == "overlap" {
				items[a] = true
			} else {
				hold = hold.afterDelivery(&e, map[routing.TargetObservation]bool{a: true}, firstAt)
				if hold == nil || hold.pausedAt != now || hold.row != base.row {
					t.Fatal("one answer lifted a long-delay suspension")
				}
				if variant == "one" {
					return
				}
			}
			before := *hold
			got := hold.afterDelivery(&e, items, at)
			if before != *hold {
				t.Fatal("published view mutated")
			}
			switch variant {
			case "two", "reversed", "together":
				if got == nil || *got != base {
					t.Fatal("two prompt visits did not restore the original, unextended hint")
				}
			case "duplicate", "overlap":
				if got == nil || got.pausedAt != now || got.row != base.row {
					t.Fatal("one burst credited twice")
				}
			default:
				if got != nil {
					t.Fatal("nonrecoverable evidence survived")
				}
			}
		})
	}
}
