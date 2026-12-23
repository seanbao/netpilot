package appservice

import (
	"slices"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func TestInteractionCandidateOrderIsNotAnIdentity(t *testing.T) {
	a := routing.ScopedNativeRankCandidate{Identity: "a", Direction: "direct"}
	b := routing.ScopedNativeRankCandidate{Identity: "b", Direction: "proxy"}
	original := []routing.ScopedNativeRankCandidate{a, b}
	if !sameEnhancementLearningCandidates(original, []routing.ScopedNativeRankCandidate{b, a}) {
		t.Fatal("valid permutation rejected")
	}
	changed := a
	changed.SemanticSHA256 = speedPriorHash("different")
	for _, invalid := range [][]routing.ScopedNativeRankCandidate{{a, a}, {a, changed}, {changed, b}, {b}} {
		if sameEnhancementLearningCandidates(invalid, original) || sameEnhancementLearningCandidates(original, invalid) {
			t.Fatal("duplicate, changed or missing branch reused a budget")
		}
	}
}

func TestInteractionMissingOriginalBudgetAndClaim(t *testing.T) {
	for _, direct := range []bool{false, true} {
		name := "proxy"
		if direct {
			name = "direct"
		}
		t.Run(name, func(t *testing.T) {
			var p *runtimeEnhancementTargetLearner
			var e runtimeEnhancementTargetLearningEntry
			var flow *runtimeScopedTransferFlow
			var x RuntimeEnhancementTargetOutcome
			if direct {
				p, e, flow, x = directShortFixture(t)
			} else {
				p, e, flow, x = shortExplorationFixture(t)
			}
			q := x.Query
			b := &flow.lease.private.binding
			no := false
			if !direct {
				// Only the MATCH direction change is granted. No separate
				// authority to try other members of the original group.
				b.Scope = model.EnhancementGrantScope{Kind: "rule", Rule: &model.EnhancementGrantRuleBinding{
					RuleSpace: q.RuleSpace, BindingOrdinal: q.BindingOrdinal, Kind: "MATCH", RuleFingerprint: q.RuleFingerprint,
					OriginalAdapter: q.OriginalAdapter, OriginalAdapterType: "group", OriginalGroup: b.Scope.Group,
					RuleProviderSemanticSHA256: q.RuleProviderSemanticSHA256,
				}}
				b.Permissions.WithinOriginalGroup = &no
			}
			now := x.ObservedAtUnixMS
			source := q.Candidates[len(q.Candidates)-1].Identity
			chain, ok := scopedNativeChainCapture(scopedChainCustodyForTest(source, 1))
			if !ok {
				t.Fatal("no source chain")
			}
			e.candidates = q.Candidates
			e.nativeAuthenticated = true
			e.responseStarts = nil
			for i, id := range []string{"a", "b", "c"} {
				end := now - int64(2-i)*500
				e.responseStarts = append(e.responseStarts, runtimeScopedResponseStart{
					CandidateIdentity: source, AttemptID: id, StartedAtUnixMS: end - 361, ObservedAtUnixMS: end - 1,
					ValidUntilUnixMS: now + 100000, ElapsedMS: 360, interactionEnd: end, interactionOriginal: q.OriginalCandidateIdentity,
					interactionFamily: q.SpeedDestination.Family, chain: chain,
				})
			}
			x.CandidateIdentity = source
			x.Selection.SelectedCandidateIdentity = source
			x.UploadBytes, x.DownloadBytes = 200, 4096
			flow.facts.StartedAtUnixMS = now - 361
			test := func(entry runtimeEnhancementTargetLearningEntry) *runtimeShortExplorationOffer {
				return p.stageShortExploration(entry, flow, x, now, nil).shortOffer
			}
			result := p.stageShortExploration(e, flow, x, now, nil)
			o := result.shortOffer
			if o == nil || o.candidate != q.OriginalCandidateIdentity || o.serial == nil || o.serial.baseline != 1 || result.shortBudget.Reserved[0] != 1 || result.shortBudget.Rechecks != 0 {
				t.Fatal("missing baseline recheck", o, result.shortBudget)
			}
			members := []string{q.OriginalCandidateIdentity}
			in := routing.ScopedNativeRankInput{NowUnixMS: now, OriginalGroup: members}
			seal := runtimeScopedSelectionTicket{learner: p, lease: flow.lease, facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: q}}
			// After native handles are recreated, the stored observation
			// order can be any permutation of the currently admitted set.
			// The actual original has to own both the offer and its debit.
			permuted := e
			permuted.candidates = slices.Clone(q.Candidates)
			var checkOrder func(int)
			checkOrder = func(at int) {
				if at < len(permuted.candidates) {
					for j := at; j < len(permuted.candidates); j++ {
						v := permuted.candidates
						v[at], v[j] = v[j], v[at]
						checkOrder(at + 1)
						v[at], v[j] = v[j], v[at]
					}
					return
				}
				next := p.stageShortExploration(permuted, flow, x, now, nil)
				got := next.shortOffer
				if got == nil || got.candidate != q.OriginalCandidateIdentity || got.serial == nil || got.serial.baseline != 1 {
					t.Fatal("reordered native candidates redirected the original comparison")
				}
				for i, c := range permuted.candidates {
					var want uint16
					if c.Identity == q.OriginalCandidateIdentity {
						want = 1
					}
					if next.shortBudget.Reserved[i] != want {
						t.Fatal("charged the wrong candidate")
					}
				}
				if seal.availableComparison(t.Context(), &in, RuntimeEnhancementTargetHealth{}, false, &next) != got {
					t.Fatal("reserved comparison was not claimable")
				}
			}
			checkOrder(0)
			if got := seal.availableComparison(t.Context(), &in, RuntimeEnhancementTargetHealth{}, false, &result); got != o {
				t.Fatal("legitimate claim rejected")
			}
			t.Run("return confirmation", func(t *testing.T) {
				peerChain, valid := scopedNativeChainCapture(scopedChainCustodyForTest(q.OriginalCandidateIdentity, 1))
				if !valid {
					t.Fatal("no original chain")
				}
				paid := func(id string, start int64, first, end uint32) runtimeScopedResponseStart {
					return runtimeScopedResponseStart{
						CandidateIdentity: q.OriginalCandidateIdentity, AttemptID: id, explored: true, chain: peerChain,
						StartedAtUnixMS: start, ObservedAtUnixMS: start + int64(first), ElapsedMS: first, ValidUntilUnixMS: now + 10_000,
						interactionOriginal: q.OriginalCandidateIdentity, interactionFamily: q.SpeedDestination.Family, interactionEnd: start + int64(end),
					}
				}
				first := paid("paid1", now-2300, 230, 235)
				next := paid("paid2", now-1800, 50, 55)
				for _, tc := range []struct {
					name  string
					peers []runtimeScopedResponseStart
					high  uint32
					admit bool
				}{
					{"stable moderate lead", []runtimeScopedResponseStart{first}, 360, true},
					{"both paid visits faster", []runtimeScopedResponseStart{first, next}, 360, true},
					{"high spread", []runtimeScopedResponseStart{first}, 640, false},
					{"clear lead still valid", []runtimeScopedResponseStart{next}, 640, true},
					{"insufficient margin", []runtimeScopedResponseStart{paid("paid1", now-2300, 262, 265)}, 360, false},
					{"slow delivery", []runtimeScopedResponseStart{paid("paid1", now-2300, 60, 285)}, 360, false},
					{"second paid visit slow", []runtimeScopedResponseStart{first, paid("paid2", now-1800, 60, 285)}, 360, false},
					{"overlapping trials", []runtimeScopedResponseStart{first, paid("paid2", now-2200, 55, 75)}, 360, false},
				} {
					entry := e
					entry.responseStarts = append(slices.Clone(e.responseStarts), tc.peers...)
					entry.responseStarts[0].ElapsedMS = tc.high
					entry.responseStarts[0].StartedAtUnixMS = entry.responseStarts[0].ObservedAtUnixMS - int64(tc.high)
					d := *o.serial
					d.baseline = uint16(len(tc.peers) + 1)
					if got := d.originalDeadline(entry, q, now, false) > now; got != tc.admit {
						t.Errorf("%s: confirmation allowed=%t", tc.name, got)
					}
				}
			})
			check := func(name string, edit func(*runtimeEnhancementTargetLearningEntry)) {
				t.Helper()
				bad := e
				bad.responseStarts = slices.Clone(e.responseStarts)
				edit(&bad)
				if got := test(bad); got != nil && got.candidate == q.OriginalCandidateIdentity {
					t.Fatalf("unsupported original opportunity: %s", name)
				}
			}
			check("single overlap", func(v *runtimeEnhancementTargetLearningEntry) {
				v.responseStarts[1].StartedAtUnixMS = v.responseStarts[0].StartedAtUnixMS
			})
			check("one quick response", func(v *runtimeEnhancementTargetLearningEntry) { v.responseStarts[0].ElapsedMS = 59 })
			check("incomplete", func(v *runtimeEnhancementTargetLearningEntry) { v.responseStarts[1].interactionEnd = 0 })
			check("trial", func(v *runtimeEnhancementTargetLearningEntry) { v.responseStarts[1].explored = true })
			check("mixed family", func(v *runtimeEnhancementTargetLearningEntry) { v.responseStarts[0].interactionFamily = "different" })
			check("mixed original", func(v *runtimeEnhancementTargetLearningEntry) { v.responseStarts[0].interactionOriginal = "other" })
			check("another branch in progress", func(v *runtimeEnhancementTargetLearningEntry) {
				v.bulkActivity = &scopedBulkActivity{at: now, until: now + 100}
			})
			check("paid without result", func(v *runtimeEnhancementTargetLearningEntry) { v.shortBudget = result.shortBudget })
			check("untrusted", func(v *runtimeEnhancementTargetLearningEntry) { v.nativeAuthenticated = false })
			check("body", func(v *runtimeEnhancementTargetLearningEntry) { v.responseStarts[0].InitialDataMS = 361 })
			check("original already measured", func(v *runtimeEnhancementTargetLearningEntry) {
				known := v.responseStarts[0]
				known.CandidateIdentity = q.OriginalCandidateIdentity
				v.responseStarts = append(v.responseStarts, known)
			})
			bad := result
			bad.responseStarts = slices.Clone(result.responseStarts)
			bad.responseStarts[0].ElapsedMS = 24
			if seal.availableComparison(t.Context(), &in, RuntimeEnhancementTargetHealth{}, false, &bad) != nil {
				t.Fatal("newer quick response didn't cancel pending comparison")
			}
			// A fresh unpaid direction cannot acquire the debit simply by returning
			// to a permitted original. Both sides must still be admitted.
			b.Permissions.ProxyToDirect = &no
			b.Permissions.DirectToProxy = &no
			b.Permissions.WithinOriginalGroup = &no
			if got := test(e); got != nil {
				t.Fatal("permission missing", got)
			}
			if result.shortBudget.Reserved[0] != 1 || e.shortBudget != nil {
				t.Fatal("withdrawal changed the original debit")
			}
		})
	}
}

// A cold sibling is allowed to meet a promising standby sooner. The current
// admission, not the siblings, grants every candidate and the parallel slot.
func TestInteractionSiblingConsensusOnlyReordersAnApprovedStandby(t *testing.T) {
	p, _, flow, x := directShortFixture(t)
	now, q := x.ObservedAtUnixMS, x.Query
	q.Target.Identity.Kind = routing.TargetDomain
	q.Target.Identity.Value = "new.customer.com"
	q.Target.Identity.Family = routing.TargetFamilyAny
	q.Target.Identity.Protocol = routing.TargetTCP
	q.Target.DNSValidUntilUnixMS = now + 60000
	q.SpeedDestination.Family = "ipv4"
	p.collection.private.catalog.NativeRules[0].RuleDescriptorKnown = true
	p.collection.private.planning.Behavior.MaxParallelAttempts = 2
	p.collection.private.planning.Behavior.FallbackPermissions.AllowHedge = true
	b := &flow.lease.private.binding
	yes := true
	b.Permissions.Hedge = &yes
	c := q.Candidates[1]
	c.Identity = b.Roots[1].RuntimeIdentity + "/rn1:" + strings.Repeat("c", 32)
	q.Candidates = append(q.Candidates, c)
	for i := range q.Candidates {
		q.Candidates[i].SemanticSHA256 = speedPriorHash(i)
	}
	k := runtimeEnhancementLearningKey{DNSContextID: "dns", Target: q.Target.Identity, RuleSpace: q.RuleSpace, RuleFingerprint: q.RuleFingerprint, BindingOrdinal: q.BindingOrdinal, OriginalAdapter: q.OriginalAdapter, RuleProviderSemanticSHA256: q.RuleProviderSemanticSHA256}
	k.Scope = runtimeEnhancementLearningScopeKey{ProfileID: p.profile.ID, Lineage: "lineage", ConfigurationRevision: speedPriorHash("config"), RecordSHA256: speedPriorHash("grant"), Network: p.network}
	k.Scope.Network.DNSEpoch = 1
	k.Scope.Network.IPv4Available = true
	k.Scope.Network.StableUnderlaySHA256 = speedPriorHash("link")
	keys, ok := p.interactionLookup(k, q, now, true)
	if !ok || keys.service == "" {
		t.Fatal("missing trusted domain key")
	}
	v := emptyInteractionView()
	for j, name := range []string{"a.customer.com", "b.customer.com", "c.customer.com"} {
		q2, k2 := q, k
		q2.Target.Identity.Value = name
		k2.Target = q2.Target.Identity
		child, ok := p.interactionLookup(k2, q2, now, true)
		if !ok || child.service != keys.service || child.key == keys.key {
			t.Fatal("sibling identity")
		}
		r := testInteractionRow(j, now-int64(j+1)*2000)
		r.interactionKeys = child
		r.winner, r.other = q.Candidates[2].SemanticSHA256, q.Candidates[0].SemanticSHA256
		v.add(&r)
	}
	p.core = &sqliteCoreStateStore{}
	p.core.interactions.Store(v)
	st := &runtimeScopedSelectionTicket{learner: p, lease: flow.lease, key: k, facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: q}}
	match, _ := routing.RoutePlanTargetMatchKey(k.Target)
	in := routing.ScopedNativeRankInput{NowUnixMS: now, ValidUntilUnixMS: now + 15000, Network: p.network, MatchKey: match, ProfileFallbackProtocol: routing.TargetTCP, ColdOriginalIdentity: q.OriginalCandidateIdentity,
		BackupChallengers: []string{q.Candidates[1].Identity, q.Candidates[2].Identity}}
	st.applyInteraction(&in, now+5000)
	if in.InteractionWinner != "" || st.interaction != nil || st.relatedHint == nil || in.BackupChallengers[0] != q.Candidates[2].Identity {
		t.Fatal("wrong hint strength or order", in.BackupChallengers)
	}
	ranker, err := p.candidateRanker(q.Candidates, true)
	if err != nil {
		t.Fatal(err)
	}
	ranked, err := ranker.Rank(in)
	if err != nil || len(ranked.OrderedCandidateIdentities) < 2 || ranked.Plan.ReasonCode != routing.RoutePlanReasonOriginalPreferred ||
		ranked.OrderedCandidateIdentities[0] != q.OriginalCandidateIdentity || ranked.OrderedCandidateIdentities[1] != q.Candidates[2].Identity {
		t.Fatal("sibling escaped handshake order", ranked, err)
	}
	if !st.historyCurrent() {
		t.Fatal("current hint rejected")
	}
	next := interactionChanges{before: v}
	next.mutable().remove(v.related[keys.service][0].key)
	p.core.interactions.Store(next.next)
	if st.historyCurrent() {
		t.Fatal("withdrawing one supporting sibling must invalidate the old hint")
	}
}
