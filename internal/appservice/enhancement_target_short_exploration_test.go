package appservice

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

func TestShortExplorationExactRuleAndOriginalGroup(t *testing.T) {
	yes := true
	c := &runtimeCatalogAccepted{NativeRules: []RuntimeCatalogNativeRule{
		{BindingOrdinal: 0, RuleKind: "DOMAIN-SUFFIX", RuleFingerprint: "one", RuleSpace: "main", OriginalAdapter: "Daily", AdapterIsGroup: true, ResolutionKind: routing.RuleResolutionConcreteRule, Disposition: routing.RouteCatalogRoute},
		{BindingOrdinal: 1, RuleKind: "MATCH", RuleFingerprint: "two", RuleSpace: "main", OriginalAdapter: "Daily", AdapterIsGroup: true, ResolutionKind: routing.RuleResolutionProfileFallback, Disposition: routing.RouteCatalogRoute},
	}}
	q := RuntimeEnhancementTargetQuery{RuleFingerprint: "one", RuleSpace: "main", OriginalAdapter: "Daily"}
	group := &model.EnhancementGrantGroupBinding{Name: "Daily"}
	b := model.EnhancementGrantRuleBinding{RuleSpace: "main", RuleFingerprint: "one", OriginalAdapter: "Daily", OriginalAdapterType: "group", OriginalGroup: group}
	lease := &RuntimeEnhancementExecutionLease{private: &runtimeEnhancementExecutionLease{binding: RuntimeEnhancementBinding{Scope: model.EnhancementGrantScope{Kind: "rule", Rule: &b}, Permissions: model.EnhancementGrantPermissions{WithinOriginalGroup: &yes}}}}
	if !c.shortExplorationAllowed(lease, q) {
		t.Fatal("reviewed DOMAIN-SUFFIX to group was excluded")
	}
	q.BindingOrdinal, q.RuleFingerprint = 1, "two"
	if c.shortExplorationAllowed(lease, q) {
		t.Fatal("another rule to the same group inherited the grant")
	}
	lease.private.binding.Scope = model.EnhancementGrantScope{Kind: "group", Group: group}
	if !c.shortExplorationAllowed(lease, q) {
		t.Fatal("reviewed group did not admit its MATCH")
	}
	for _, name := range []string{"DIRECT", "REJECT", "fixed-US"} {
		c.NativeRules[1].OriginalAdapter = name
		c.NativeRules[1].AdapterIsGroup = false
		q.OriginalAdapter = name
		if c.shortExplorationAllowed(lease, q) {
			t.Fatal("fixed leaf inherited group authority", name)
		}
	}
}

func TestShortResponseWaitingAndLongLivedExclusions(t *testing.T) {
	const startMS = int64(10000)
	for _, s := range []struct {
		name          string
		first, closed int64
		bytes         int64
		want          bool
	}{
		{"slow-first-byte", 5_000, 5_020, 8192, true}, {"small-page", 45, 70, 8192, true}, {"idle-after-response", 55, 5_000, 200, false},
		{"heartbeat", 40_000, 40_020, 96, false}, {"large-body", 125, 300, 2 << 20, false}, {"no-downstream", 10, 20, 0, false},
	} {
		t.Run(s.name, func(t *testing.T) {
			f := RuntimeEnhancementTargetOutcome{Kind: "transport_closed", ObservedAtUnixMS: startMS + s.closed, ObservedUnixNS: (startMS + s.closed) * 1_000_000,
				Windows: []RuntimeEnhancementTransferWindow{{Terminal: true, UploadEndBytes: 200, DownloadEndBytes: s.bytes}}}
			if got := qualifiesShortResponse(startMS, startMS+s.first, f); got != s.want {
				t.Fatal("qualifies", got)
			}
		})
	}
}

func TestShortExplorationReservationIsFiniteAndInertOnRestore(t *testing.T) {
	offer := &runtimeShortExplorationOffer{original: "US", candidate: "HK", issued: 1000, until: 301000}
	if !offer.awaitingResult(nil, 81000) {
		t.Fatal("reading for over a minute lost the unclaimed natural connection")
	}
	offer.claimedAt.Store(81000)
	if !offer.awaitingResult(nil, 82000) || offer.awaitingResult(nil, 111001) {
		t.Fatal("absent evidence occupied subsequent requests indefinitely")
	}
	a := RuntimeEnhancementTargetTransferAdoption{CandidateIdentity: "HK", ObservedAtUnixMS: 81010, Stage: "transport_opened", Selection: RuntimeEnhancementTargetSelectionFacts{RankBasis: string(routing.RoutePlanReasonShortExploration), ActualAttemptLane: "rank_selected"}}
	if !offer.awaitingResult([]RuntimeEnhancementTargetTransferAdoption{a}, 111001) {
		t.Fatal("overlapped a known active connection")
	}
	a.Stage = "adapter_error"
	if offer.awaitingResult([]RuntimeEnhancementTargetTransferAdoption{a}, 111001) {
		t.Fatal("failed candidate retained the next opportunity")
	}
	k := runtimeEnhancementLearningKey{}
	v := &runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{k: {shortBudget: &runtimeShortExplorationBudget{StartedUnixMS: 1000, Reserved: []uint16{0, 1}}, shortOffer: offer}}}
	stored := runtimeEnhancementTargetCacheStateFromView(v)
	reopened := newRuntimeEnhancementTargetLearningStore(stored).view.Load().entries[k]
	if reopened.shortOffer != nil || reopened.nativeAuthenticated || reopened.shortBudget.Reserved[1] != 1 {
		t.Fatal("reopen restored an offer or refunded the spent reservation")
	}
	stored.Entries[0].ShortBudget.Reserved[1] = 2
	if v.entries[k].shortBudget.Reserved[1] != 1 {
		t.Fatal("saved budget aliased the live allowance")
	}
}

func shortExplorationFixture(t *testing.T) (*runtimeEnhancementTargetLearner, runtimeEnhancementTargetLearningEntry, *runtimeScopedTransferFlow, RuntimeEnhancementTargetOutcome) {
	t.Helper()
	f := newScopedFairRoundFixture(t, nil)
	p := f.learner.private
	yes := true
	// Controlled trusted-port inputs to the qualification/budget reducer. Native
	// occurrence membership and real leaf execution are tested in mobile/mihomo.
	q := f.query
	q.BindingOrdinal = 0
	q.OriginalCandidateIdentity = "US"
	q.Candidates = []routing.ScopedNativeRankCandidate{{Identity: "US", Direction: "proxy"}, {Identity: "HK", Direction: "proxy"}, {Identity: "DIRECT", Direction: "direct"}}
	p.collection.private.catalog.NativeRules = []RuntimeCatalogNativeRule{{RuleKind: "MATCH", RuleSpace: q.RuleSpace, OriginalAdapter: q.OriginalAdapter, BindingOrdinal: q.BindingOrdinal, RuleFingerprint: q.RuleFingerprint,
		AdapterIsGroup: true, ResolutionKind: routing.RuleResolutionProfileFallback, Disposition: routing.RouteCatalogRoute}}
	f.lease.private.binding.Scope = model.EnhancementGrantScope{Kind: "group", Group: &model.EnhancementGrantGroupBinding{Name: q.OriginalAdapter}}
	f.lease.private.binding.Permissions.WithinOriginalGroup = &yes
	f.lease.private.binding.Permissions.ProxyToDirect = &yes
	now := f.clock.Load()
	chain, ok := scopedNativeChainCapture(scopedChainCustodyForTest("US", 1))
	if !ok {
		t.Fatal("no controlled chain")
	}
	e := runtimeEnhancementTargetLearningEntry{candidates: q.Candidates}
	for _, id := range []string{"a", "b", "c"} {
		e.responseStarts = append(e.responseStarts, runtimeScopedResponseStart{AttemptID: id, CandidateIdentity: "US", ObservedAtUnixMS: now - 5, ValidUntilUnixMS: now + 200_000, chain: chain})
	}
	flow := &runtimeScopedTransferFlow{lease: f.lease, facts: RuntimeEnhancementTargetOutcome{StartedAtUnixMS: now - 5_000, StartedUnixNS: (now - 5_000) * 1_000_000}}
	input := RuntimeEnhancementTargetOutcome{Query: q, AttemptID: "c", CandidateIdentity: "US", Kind: "transport_closed", ObservedAtUnixMS: now, ObservedUnixNS: now * 1_000_000,
		Selection: &RuntimeEnhancementTargetSelectionFacts{RankBasis: "highest_weighted_score", ActualAttemptLane: "rank_selected", SelectedCandidateIdentity: "US"},
		Windows:   []RuntimeEnhancementTransferWindow{{Terminal: true, UploadEndBytes: 200, DownloadEndBytes: 4096}}}
	return p, e, flow, input
}

func TestShortExplorationProxyToDirectOnly(t *testing.T) {
	p, e, flow, input := shortExplorationFixture(t)
	now := input.ObservedAtUnixMS
	input.Query.Target.DNSValidUntilUnixMS = now + 60_000
	q := input.Query
	b := &flow.lease.private.binding
	rule := &model.EnhancementGrantRuleBinding{RuleSpace: q.RuleSpace, BindingOrdinal: q.BindingOrdinal, Kind: "MATCH", RuleFingerprint: q.RuleFingerprint,
		OriginalAdapter: q.OriginalAdapter, OriginalAdapterType: "group", OriginalGroup: b.Scope.Group, RuleProviderSemanticSHA256: q.RuleProviderSemanticSHA256}
	b.Scope = model.EnhancementGrantScope{Kind: "rule", Rule: rule}
	no, yes := false, true
	b.Permissions = model.EnhancementGrantPermissions{WithinOriginalGroup: &no, ProxyToDirect: &no, DirectToProxy: &no, ActiveProbe: &no, Hedge: &no}
	if p.stageShortExploration(e, flow, input, now).shortBudget != nil {
		t.Fatal("denied directions spent an opportunity")
	}
	b.Permissions.ProxyToDirect = &yes
	other := input
	other.Query.OriginalCandidateIdentity = "HK"
	if p.stageShortExploration(e, flow, other, now).shortBudget != nil {
		t.Fatal("another proxy's samples supplied the original group's baseline")
	}
	two := e
	two.responseStarts = two.responseStarts[1:]
	if p.stageShortExploration(two, flow, input, now).shortBudget != nil {
		t.Fatal("two response starts spent an opportunity")
	}
	rule.BindingOrdinal++
	if p.stageShortExploration(e, flow, input, now).shortBudget != nil {
		t.Fatal("another MATCH occurrence inherited permission")
	}
	rule.BindingOrdinal--
	first := p.stageShortExploration(e, flow, input, now)
	if first.shortOffer == nil || first.shortOffer.candidate != "DIRECT" || first.shortOffer.until != q.Target.DNSValidUntilUnixMS {
		t.Fatal("direct-only MATCH grant did not offer the authorized, DNS-bounded comparison")
	}
	key := runtimeEnhancementLearningKey{Target: q.Target.Identity}
	first.nativeAuthenticated = true
	p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: first}})
	claim := func(at int64) *runtimeShortExplorationOffer {
		return p.claimShortExploration(t.Context(), flow.lease, key, q, []string{"US", "HK"}, RuntimeEnhancementTargetHealth{}, at)
	}
	if claim(first.shortOffer.until) != nil || claim(now) != first.shortOffer || claim(now) != nil {
		t.Fatal("direct opportunity must be live and single use")
	}
	// Even a retained same-group candidate must not receive the next request
	// when the authorized direct measurement has no receipt.
	next := p.stageShortExploration(first, flow, input, now+30_001)
	if next.shortBudget.Reserved[1] != 0 || next.shortBudget.Reserved[2] != 1 || next.shortOffer != first.shortOffer {
		t.Fatal("unanswered direct attempt caused an unauthorized proxy trial or a duplicate")
	}
	first.shortOffer = &runtimeShortExplorationOffer{original: "US", candidate: "HK", issued: now, until: q.Target.DNSValidUntilUnixMS}
	p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: first}})
	if claim(now) != nil {
		t.Fatal("same-group membership substituted for permission at claim")
	}
	b.Permissions.WithinOriginalGroup, b.Permissions.ProxyToDirect = &yes, &no
	first.shortOffer = &runtimeShortExplorationOffer{original: "US", candidate: "DIRECT", issued: now, until: q.Target.DNSValidUntilUnixMS}
	p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: first}})
	if p.claimShortExploration(t.Context(), flow.lease, key, q, []string{"US", "DIRECT"}, RuntimeEnhancementTargetHealth{}, now) != nil {
		t.Fatal("DIRECT group membership substituted for direction permission")
	}
}

func TestShortExplorationNoResponseSkipsSpentCandidateAndDownloadBlocksOffers(t *testing.T) {
	p, e, flow, input := shortExplorationFixture(t)
	now, q := input.ObservedAtUnixMS, input.Query
	activeDownload := e
	activeDownload.transfer = &runtimeScopedTransferState{Decision: runtimeTransferDecision{ValidUntilUnixMS: now + 200_000}}
	if p.stageShortExploration(activeDownload, flow, input, now).shortOffer != nil {
		t.Fatal("ordinary short terminal interrupted active download evidence")
	}
	first := p.stageShortExploration(e, flow, input, now)
	if first.shortOffer == nil || first.shortOffer.candidate != "DIRECT" || first.shortBudget.Reserved[2] != 1 {
		t.Fatal("missing authorized direct opportunity")
	}
	// When the hedge always wins before any business is sent on the original
	// selected route, that original group member still needs an observation.
	hedged := input
	hedged.Query.OriginalCandidateIdentity = "DIRECT"
	hedged.Selection = &RuntimeEnhancementTargetSelectionFacts{RankBasis: "highest_weighted_score", ActualAttemptLane: "tls_hello_race", SelectedCandidateIdentity: "US"}
	if original := p.stageShortExploration(e, flow, hedged, now).shortOffer; original == nil || original.candidate != "DIRECT" {
		t.Fatal("an unmeasured original member was permanently skipped after a hedge win")
	}
	key := runtimeEnhancementLearningKey{Target: q.Target.Identity}
	first.nativeAuthenticated = true
	p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: first}})
	if p.claimShortExploration(t.Context(), flow.lease, key, q, nil, RuntimeEnhancementTargetHealth{}, first.shortOffer.until) != nil {
		t.Fatal("expired offer was claimable")
	}
	// A visit after a normal reading interval must still claim the exact live
	// offer. Concurrent ranks use the production claim path against one view.
	now += 20_000
	var claims atomic.Int32
	var group sync.WaitGroup
	for range 16 {
		group.Go(func() {
			if got := p.claimShortExploration(t.Context(), flow.lease, key, q, nil, RuntimeEnhancementTargetHealth{}, now); got == first.shortOffer {
				claims.Add(1)
			}
		})
	}
	group.Wait()
	if claims.Load() != 1 {
		t.Fatalf("concurrent ranks claimed the pending offer %d times", claims.Load())
	}
	first.adoptions = []RuntimeEnhancementTargetTransferAdoption{{CandidateIdentity: "DIRECT", ObservedAtUnixMS: now, Stage: "adapter_error", Selection: RuntimeEnhancementTargetSelectionFacts{RankBasis: "short_connection_exploration", ActualAttemptLane: "rank_selected"}}}
	second := p.stageShortExploration(first, flow, input, now+1)
	if second.shortOffer == nil || second.shortOffer.candidate != "HK" || second.shortBudget.Reserved[2] != 1 {
		t.Fatal("no-response candidate consumed another business connection")
	}
	if again := p.stageShortExploration(second, flow, input, now+2); again.shortOffer != second.shortOffer || again.shortBudget.Reserved[1] != 1 {
		t.Fatal("simultaneous receipts issued two pending offers")
	}
}

func TestShortExplorationMatchSoleAlternative(t *testing.T) {
	for _, direction := range []string{"direct", "proxy"} {
		t.Run(direction, func(t *testing.T) {
			p, e, flow, input := shortExplorationFixture(t)
			now := input.ObservedAtUnixMS
			within, direct := direction == "proxy", direction == "direct"
			b := &flow.lease.private.binding
			b.Permissions.WithinOriginalGroup, b.Permissions.ProxyToDirect = &within, &direct
			alternate := e.candidates[1]
			if direct {
				alternate = e.candidates[2]
			}
			input.Query.Candidates = []routing.ScopedNativeRankCandidate{e.candidates[0], alternate}
			e.candidates = input.Query.Candidates
			baseline := e.responseStarts
			e.responseStarts = baseline[2:]
			e.responseStarts[0].ElapsedMS = 37
			first := p.stageShortExploration(e, flow, input, now)
			if within {
				if first.shortOffer != nil || first.shortBudget != nil {
					t.Fatal("single response displaced a healthy proxy group member")
				}
				e.responseStarts = baseline
				if earned := p.stageShortExploration(e, flow, input, now).shortOffer; earned == nil || earned.candidate != alternate.Identity {
					t.Fatal("three independent responses did not unlock the authorized member")
				}
				return
			}
			if first.shortOffer == nil || first.shortOffer.candidate != alternate.Identity ||
				first.shortOffer.until != e.responseStarts[0].ValidUntilUnixMS || first.shortBudget.Reserved[1] != 1 {
				t.Fatal("missing first measurement or its original evidence deadline")
			}
			first.shortOffer.claimedAt.Store(now)
			second := p.stageShortExploration(first, flow, input, now+30_001)
			if second.shortOffer != first.shortOffer || second.shortBudget.Reserved[1] != 1 {
				t.Fatal("unanswered measurement spent another opportunity")
			}
			measured := e
			measured.responseStarts = append(measured.responseStarts, runtimeScopedResponseStart{
				AttemptID: "prior", CandidateIdentity: alternate.Identity, ElapsedMS: 5,
				ObservedAtUnixMS: now - 2, ValidUntilUnixMS: now + 10_000, chain: e.responseStarts[0].chain,
			})
			if p.stageShortExploration(measured, flow, input, now).shortOffer != nil {
				t.Fatal("early opportunity duplicated an existing measurement")
			}
			concurrent := p.stageShortExploration(e, flow, input, now)
			concurrent.nativeAuthenticated = true
			concurrent.responseStarts = measured.responseStarts
			key := runtimeEnhancementLearningKey{Target: input.Query.Target.Identity}
			p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: concurrent}})
			if p.claimShortExploration(t.Context(), flow.lease, key, input.Query, []string{"US", "HK"}, RuntimeEnhancementTargetHealth{}, now) != nil ||
				concurrent.shortOffer.claimedAt.Load() != -1 {
				t.Fatal("concurrent measurement did not retire the early offer")
			}
			// A confirmed keepalive is useful for first-byte timing only.
			flow.facts.StartedAtUnixMS = now - 45_000
			e.responseStarts[0].ObservedAtUnixMS = now - 44_963
			if qualifiesShortResponse(flow.facts.StartedAtUnixMS, e.responseStarts[0].ObservedAtUnixMS, input) ||
				p.stageShortExploration(e, flow, input, now).shortOffer == nil {
				t.Fatal("keepalive must stay distinct from a short response")
			}
			p.collection.private.catalog.NativeRules[0].ResolutionKind = routing.RuleResolutionConcreteRule
			if p.stageShortExploration(e, flow, input, now).shortOffer != nil {
				t.Fatal("an explicit rule inherited the MATCH opportunity")
			}
		})
	}
}

func TestShortExplorationMatchRejectsInconclusiveOrUnsafeTrigger(t *testing.T) {
	for _, scenario := range []string{"open", "failed", "bulk", "large", "upload-only", "download-only", "wrong-attempt", "no-timing", "already-trial", "race", "fallback", "expired", "no-direction", "multiple-alternatives"} {
		t.Run(scenario, func(t *testing.T) {
			p, e, flow, input := shortExplorationFixture(t)
			now := input.ObservedAtUnixMS
			no := false
			flow.lease.private.binding.Permissions.WithinOriginalGroup = &no
			e.responseStarts = e.responseStarts[2:]
			e.responseStarts[0].ElapsedMS = 12
			if scenario != "multiple-alternatives" {
				e.candidates = []routing.ScopedNativeRankCandidate{e.candidates[0], e.candidates[2]}
				input.Query.Candidates = e.candidates
			}
			switch scenario {
			case "open":
				input.Kind, input.Windows[0].Terminal = "transport_progress", false
			case "failed":
				input.CloseFailed = true
			case "bulk":
				input.ClosedBulkProgress = true
			case "large":
				input.Windows[0].UploadEndBytes = 256<<10 + 1
			case "upload-only":
				input.Windows[0].DownloadEndBytes = 0
			case "download-only":
				input.Windows[0].UploadEndBytes = 0
			case "wrong-attempt":
				input.AttemptID = "other"
			case "no-timing":
				e.responseStarts[0].ElapsedMS = 0
			case "already-trial":
				input.Selection.RankBasis = string(routing.RoutePlanReasonShortExploration)
			case "race":
				input.Selection.ActualAttemptLane = "tls_hello_race"
			case "fallback":
				input.Selection.SelectedCandidateIdentity = "DIRECT"
			case "expired":
				e.responseStarts[0].ValidUntilUnixMS = now
			case "no-direction":
				flow.lease.private.binding.Permissions.ProxyToDirect = &no
			}
			if got := p.stageShortExploration(e, flow, input, now); got.shortOffer != nil || got.shortBudget != nil {
				t.Fatal("ineligible receipt spent a measurement slot")
			}
		})
	}
}
