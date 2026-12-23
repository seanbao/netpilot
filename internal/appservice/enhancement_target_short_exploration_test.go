package appservice

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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

type shortAttemptReceipt struct {
	RuntimeEnhancementTargetOutcomeWitness
	offer *runtimeShortExplorationOffer
}

func (r shortAttemptReceipt) TargetTCPSelectionTicket() *RuntimeEnhancementTargetSelectionTicket {
	return &RuntimeEnhancementTargetSelectionTicket{private: &runtimeScopedSelectionTicket{shortOffer: r.offer}}
}

func shortAttemptFacts(o *runtimeShortExplorationOffer, id, stage string, at int64) RuntimeEnhancementTargetOutcome {
	return RuntimeEnhancementTargetOutcome{CandidateIdentity: o.candidate, AttemptID: id, ObservedAtUnixMS: at, Kind: stage,
		Selection: &RuntimeEnhancementTargetSelectionFacts{RankBasis: string(routing.RoutePlanReasonShortExploration), ActualAttemptLane: "rank_selected", SelectedCandidateIdentity: o.candidate}}
}

func TestShortAttemptLifetimeIndependentOfDiagnostics(t *testing.T) {
	o := &runtimeShortExplorationOffer{original: "US", candidate: "HK", issued: 500, until: 300500}
	o.claimedAt.Store(1000)
	e := runtimeEnhancementTargetLearningEntry{shortOffer: o}
	w := shortAttemptReceipt{offer: o}
	x := shortAttemptFacts(o, "first", "transport_opened", 1001)
	e.observeShortAttempt(w, x)
	e.adopt(x)
	terminal := shortAttemptFacts(o, "first", "transport_closed", 1002)
	old := &runtimeShortExplorationOffer{original: o.original, candidate: o.candidate, issued: o.issued, until: o.until}
	old.claimedAt.Store(1000)
	// A stale ticket can have identical public facts, including timestamps.
	e.observeShortAttempt(shortAttemptReceipt{offer: old}, terminal)
	e.observeShortAttempt(w, shortAttemptFacts(o, "different", "transport_closed", 1003))
	e.observeShortAttempt(nil, terminal)
	e.adopt(terminal)
	if !e.awaitingShortResult(1005) || !e.awaitingShortResult(45000) {
		t.Fatal("diagnostics or an unrelated receipt released the live slot")
	}
	carried := e
	carried.observeShortAttempt(w, terminal)
	carried.observeShortAttempt(w, x)
	if !e.awaitingShortResult(1005) || carried.awaitingShortResult(1005) {
		t.Fatal("a staged or reordered receipt crossed transaction boundaries")
	}
	for i := 0; i < 40; i++ {
		next := RuntimeEnhancementTargetOutcome{CandidateIdentity: "US", AttemptID: fmt.Sprint("other", i), Kind: "transport_closed",
			ObservedAtUnixMS: int64(1010 + i), Selection: &RuntimeEnhancementTargetSelectionFacts{RankBasis: string(routing.RoutePlanReasonWeightedScore), ActualAttemptLane: "rank_selected", SelectedCandidateIdentity: "US"}}
		e.adopt(next)
		carried.adopt(next)
	}
	if len(e.adoptions) != 16 || e.adoptions[0].AttemptID == "first" || !e.awaitingShortResult(45000) ||
		carried.awaitingShortResult(1100) || e.awaitingShortResult(o.until) {
		t.Fatal("diagnostic rollover changed the pending state or original deadline")
	}
	carried.shortOffer = old
	carried.observeShortAttempt(w, terminal)
	if !carried.awaitingShortResult(1200) {
		t.Fatal("the previous offer released a new claim on the same branch")
	}
}

func TestShortExplorationReservationIsFiniteAndInertOnRestore(t *testing.T) {
	offer := &runtimeShortExplorationOffer{original: "US", candidate: "HK", issued: 1000, until: 301000}
	e := runtimeEnhancementTargetLearningEntry{shortOffer: offer}
	if !e.awaitingShortResult(81000) {
		t.Fatal("reading for over a minute lost the unclaimed natural connection")
	}
	offer.claimedAt.Store(81000)
	if !e.awaitingShortResult(82000) || e.awaitingShortResult(111001) {
		t.Fatal("absent evidence occupied subsequent requests indefinitely")
	}
	w := shortAttemptReceipt{offer: offer}
	e.observeShortAttempt(w, shortAttemptFacts(offer, "test", "transport_opened", 81010))
	if !e.awaitingShortResult(111001) {
		t.Fatal("overlapped a known active connection")
	}
	e.observeShortAttempt(w, shortAttemptFacts(offer, "test", "transport_closed", 111002))
	if e.awaitingShortResult(111003) {
		t.Fatal("completed candidate retained the next opportunity")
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

func directShortFixture(t *testing.T) (*runtimeEnhancementTargetLearner, runtimeEnhancementTargetLearningEntry, *runtimeScopedTransferFlow, RuntimeEnhancementTargetOutcome) {
	t.Helper()
	p, e, flow, input := shortExplorationFixture(t)
	direct, group, member := "rn1:"+strings.Repeat("d", 32), "rn1:"+strings.Repeat("a", 32), "rn1:"+strings.Repeat("b", 32)
	digest := "sha256:" + strings.Repeat("1", 64)
	backup := model.EnhancementGrantGroupBinding{Name: "Backup", SemanticSHA256: "sha256:" + strings.Repeat("2", 64), MemberSetSHA256: "sha256:" + strings.Repeat("3", 64)}
	r := &p.collection.private.catalog.NativeRules[0]
	r.OriginalAdapter, r.AdapterKind, r.AdapterIsGroup = "DIRECT", "Direct", false
	q := &input.Query
	q.OriginalAdapter, q.OriginalCandidateIdentity = "DIRECT", direct+"/"+direct
	q.Candidates = []routing.ScopedNativeRankCandidate{{Identity: q.OriginalCandidateIdentity, Direction: "direct"}, {Identity: group + "/" + member, Direction: "proxy"}}
	b := &flow.lease.private.binding
	b.Scope = model.EnhancementGrantScope{Kind: "rule", Rule: &model.EnhancementGrantRuleBinding{RuleSpace: q.RuleSpace, BindingOrdinal: q.BindingOrdinal,
		Kind: "MATCH", RuleFingerprint: q.RuleFingerprint, RuleProviderSemanticSHA256: q.RuleProviderSemanticSHA256,
		OriginalAdapter: q.OriginalAdapter, OriginalAdapterType: "direct", OriginalAdapterSHA256: digest}}
	yes, no := true, false
	b.Permissions = model.EnhancementGrantPermissions{WithinOriginalGroup: &no, ProxyToDirect: &no, DirectToProxy: &yes, OtherGroups: []model.EnhancementGrantGroupBinding{backup}, ActiveProbe: &no, Hedge: &no}
	b.Roots = []RuntimeEnhancementRootBinding{
		{Name: "DIRECT", Kind: "Direct", RuntimeIdentity: direct, SemanticSHA256: digest},
		{Name: backup.Name, Kind: "Selector", RuntimeIdentity: group, SemanticSHA256: backup.SemanticSHA256, MemberSetSHA256: backup.MemberSetSHA256},
	}
	e.candidates, e.responseStarts = q.Candidates, e.responseStarts[2:]
	e.responseStarts[0].CandidateIdentity, e.responseStarts[0].ElapsedMS = q.OriginalCandidateIdentity, 37
	input.CandidateIdentity, input.Selection.SelectedCandidateIdentity = q.OriginalCandidateIdentity, q.OriginalCandidateIdentity
	return p, e, flow, input
}

func TestShortExplorationDirectToReviewedGroupOnly(t *testing.T) {
	p, e, flow, input := directShortFixture(t)
	now := input.ObservedAtUnixMS
	input.Query.Target.DNSValidUntilUnixMS = now + 15_000
	q := input.Query
	entry := p.stageShortExploration(e, flow, input, now, nil)
	if entry.shortOffer == nil || entry.shortOffer.candidate != q.Candidates[1].Identity || !entry.shortOffer.firstMeasurement ||
		entry.shortOffer.until != q.Target.DNSValidUntilUnixMS || entry.shortBudget.Reserved[1] != 1 {
		t.Fatal("first authenticated DIRECT response did not open one bounded comparison with the selected backup")
	}
	key := runtimeEnhancementLearningKey{Target: q.Target.Identity}
	entry.nativeAuthenticated = true
	p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: entry}})
	claim := func(at int64) *runtimeShortExplorationOffer {
		// DIRECT has no original group members. Only the grant can permit the backup.
		return p.claimShortExploration(t.Context(), flow.lease, key, q, nil, RuntimeEnhancementTargetHealth{}, at)
	}
	permission := flow.lease.private.binding.Permissions.DirectToProxy
	*permission = false
	if claim(now) != nil {
		t.Fatal("revoked backup was still eligible at claim")
	}
	*permission = true
	if claim(entry.shortOffer.until) != nil || claim(now) != entry.shortOffer || claim(now) != nil {
		t.Fatal("backup exploration must be current and single use")
	}
}

func TestShortExplorationResponsiveDirectKeepsTheNextRequest(t *testing.T) {
	p, e, flow, input := directShortFixture(t)
	now := input.ObservedAtUnixMS
	flow.facts.StartedAtUnixMS, flow.facts.StartedUnixNS = now-250, (now-250)*1_000_000
	e.responseStarts[0].ElapsedMS = 100
	e.responseStarts[0].ObservedAtUnixMS = now - 150
	if got := p.stageShortExploration(e, flow, input, now, nil); got.shortOffer != nil || got.shortBudget != nil {
		t.Fatal("quick direct exchange should not consume a real request or budget")
	}
	for _, wait := range []uint32{101, 125, 149, 150, 172} {
		e.responseStarts[0].ElapsedMS = wait
		e.responseStarts[0].ObservedAtUnixMS = flow.facts.StartedAtUnixMS + int64(wait)
		got := p.stageShortExploration(e, flow, input, now, nil)
		if (got.shortOffer != nil) != (wait >= 150) || (got.shortBudget != nil) != (wait >= 150) {
			t.Errorf("first relay visit did not require meaningful headroom at %d ms", wait)
		}
	}
	e.responseStarts[0].ElapsedMS = 100
	e.responseStarts[0].ObservedAtUnixMS = now - 150
	flow.facts.StartedAtUnixMS--
	flow.facts.StartedUnixNS -= 1_000_000
	if p.stageShortExploration(e, flow, input, now, nil).shortOffer == nil {
		t.Fatal("a quick first byte must not conceal a slow exchange")
	}
}

func TestShortExplorationSlowBackupPause(t *testing.T) {
	const now = 200_000
	sample := func(age int64, wait, exchange uint32) runtimeScopedResponseStart {
		return runtimeScopedResponseStart{ObservedAtUnixMS: now - age, ElapsedMS: wait, ShortExchangeMS: exchange}
	}
	// Receipts need not arrive in order. Use the most recent three.
	d := []runtimeScopedResponseStart{sample(1, 42, 100), sample(5, 920, 945), sample(3, 35, 99), sample(2, 40, 101)}
	slow := []runtimeScopedResponseStart{sample(59_999, 809, 1373)}
	if !deferSlowShortSample(d, slow, now) || deferSlowShortSample(d, slow, now+1) ||
		deferSlowShortSample(d[2:], slow, now) || deferSlowShortSample(d, nil, now) {
		t.Fatal("only a fresh slow alternative may pause further sampling")
	}
	if deferSlowShortSample(d, append(slow, sample(4, 34, 95)), now) ||
		deferSlowShortSample(append(d, sample(0, 590, 800)), slow, now) {
		t.Fatal("a competitive backup or deteriorating primary must reopen the comparison")
	}
	if !deferSlowShortSample(d, []runtimeScopedResponseStart{sample(4, 500, 508)}, now) {
		t.Fatal("missed a slow complete exchange")
	}
	if deferSlowShortSample(d, []runtimeScopedResponseStart{sample(4, 150, 180)}, now) ||
		deferSlowShortSample(d, []runtimeScopedResponseStart{sample(4, 175, 0)}, now) {
		t.Fatal("small differences should still get repeated samples")
	}
	fast := []runtimeScopedResponseStart{sample(7, 18, 19), sample(6, 16, 17), sample(5, 16, 17)}
	lag := []runtimeScopedResponseStart{sample(4, 226, 241), sample(2, 227, 247)}
	if deferSlowShortSample(fast, lag[:1], now) || !deferSlowShortSample(fast, lag, now) ||
		deferSlowShortSample(fast, lag, now+60_000) || deferSlowShortSample(append(fast, sample(1, 80, 90)), lag, now) ||
		deferSlowShortSample(fast, []runtimeScopedResponseStart{lag[0], sample(2, 19, 19)}, now) {
		t.Fatal("a repeated large relative gap should pause only fresh, consistently slower trials")
	}
	// A second slow response just after the first timer elapsed must start
	// its own pause. A stale response cannot justify a two-sample pause,
	// reopen a fresh one or decide which response phase is comparable.
	stale := sample(shortSlowRetryMS, 10, 0)
	newSlow := sample(1, 40, 505)
	for _, mixed := range [][]runtimeScopedResponseStart{{stale, newSlow}, {newSlow, stale}} {
		if !deferSlowShortSample(d, mixed, now) {
			t.Fatal("expired history suppressed the latest complete slow exchange")
		}
	}
	if deferSlowShortSample(fast, []runtimeScopedResponseStart{sample(shortSlowRetryMS, 226, 241), lag[1]}, now) ||
		deferSlowShortSample(fast, []runtimeScopedResponseStart{sample(shortSlowRetryMS, 466, 490), sample(2, 18, 19)}, now) {
		t.Fatal("an expired measurement counted as a second loss or concealed recovery")
	}
	d[0].ShortExchangeMS = 0
	if deferSlowShortSample(d, []runtimeScopedResponseStart{sample(4, 41, 1400)}, now) || !deferSlowShortSample(d, slow, now) {
		t.Fatal("must compare like timings when complete exchanges are missing")
	}
}

func TestShortExplorationDirectRejectsUnreviewedOrUnsafeComparison(t *testing.T) {
	for _, scenario := range []string{"opposite-permission", "missing-group", "two-groups", "group-name", "group-semantics", "group-members", "other-root", "bad-member", "other-direct", "other-rule", "explicit-rule", "upload-only", "transfer-trial", "transfer-decision"} {
		t.Run(scenario, func(t *testing.T) {
			p, e, flow, input := directShortFixture(t)
			now := input.ObservedAtUnixMS
			b := &flow.lease.private.binding
			switch scenario {
			case "opposite-permission":
				b.Permissions.ProxyToDirect, b.Permissions.DirectToProxy = b.Permissions.DirectToProxy, b.Permissions.ProxyToDirect
			case "missing-group":
				b.Permissions.OtherGroups = nil
			case "two-groups":
				other := b.Permissions.OtherGroups[0]
				other.Name = "Other"
				b.Permissions.OtherGroups = append(b.Permissions.OtherGroups, other)
			case "group-name":
				b.Roots[1].Name = "Other"
			case "group-semantics":
				b.Roots[1].SemanticSHA256 = b.Roots[0].SemanticSHA256
			case "group-members":
				b.Roots[1].MemberSetSHA256 = b.Roots[0].SemanticSHA256
			case "other-root":
				b.Roots[1].RuntimeIdentity = "rn1:" + strings.Repeat("c", 32)
			case "bad-member":
				input.Query.Candidates[1].Identity += "/extra"
			case "other-direct":
				b.Roots[0].RuntimeIdentity = "rn1:" + strings.Repeat("e", 32)
			case "other-rule":
				b.Scope.Rule.BindingOrdinal++
			case "explicit-rule":
				p.collection.private.catalog.NativeRules[0].ResolutionKind = routing.RuleResolutionConcreteRule
			case "upload-only":
				input.Windows[0].DownloadEndBytes = 0
			case "transfer-trial":
				flow.trial = &RuntimeEnhancementTransferTrial{}
			case "transfer-decision":
				e.transfer = &runtimeScopedTransferState{}
				e.transfer.Decision.ValidUntilUnixMS = now + 1
			}
			if got := p.stageShortExploration(e, flow, input, now, nil); got.shortOffer != nil || got.shortBudget != nil {
				t.Fatal("unreviewed or unsafe comparison spent a reservation")
			}
		})
	}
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
	if p.stageShortExploration(e, flow, input, now, nil).shortBudget != nil {
		t.Fatal("denied directions spent an opportunity")
	}
	b.Permissions.ProxyToDirect = &yes
	other := input
	other.Query.OriginalCandidateIdentity = "HK"
	if p.stageShortExploration(e, flow, other, now, nil).shortBudget != nil {
		t.Fatal("another proxy's samples supplied the original group's baseline")
	}
	two := e
	two.responseStarts = two.responseStarts[1:]
	if p.stageShortExploration(two, flow, input, now, nil).shortBudget != nil {
		t.Fatal("two response starts spent an opportunity")
	}
	rule.BindingOrdinal++
	if p.stageShortExploration(e, flow, input, now, nil).shortBudget != nil {
		t.Fatal("another MATCH occurrence inherited permission")
	}
	rule.BindingOrdinal--
	first := p.stageShortExploration(e, flow, input, now, nil)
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
	next := p.stageShortExploration(first, flow, input, now+30_001, nil)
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
	if p.stageShortExploration(activeDownload, flow, input, now, nil).shortOffer != nil {
		t.Fatal("ordinary short terminal interrupted active download evidence")
	}
	first := p.stageShortExploration(e, flow, input, now, nil)
	if first.shortOffer == nil || first.shortOffer.candidate != "DIRECT" || first.shortBudget.Reserved[2] != 1 {
		t.Fatal("missing authorized direct opportunity")
	}
	// When the hedge always wins before any business is sent on the original
	// selected route, that original group member still needs an observation.
	hedged := input
	hedged.Query.OriginalCandidateIdentity = "DIRECT"
	hedged.Selection = &RuntimeEnhancementTargetSelectionFacts{RankBasis: "highest_weighted_score", ActualAttemptLane: "tls_hello_race", SelectedCandidateIdentity: "US"}
	if original := p.stageShortExploration(e, flow, hedged, now, nil).shortOffer; original == nil || original.candidate != "DIRECT" {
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
	first.observeShortAttempt(shortAttemptReceipt{offer: first.shortOffer}, shortAttemptFacts(first.shortOffer, "failed", "adapter_error", now))
	second := p.stageShortExploration(first, flow, input, now+1, nil)
	if second.shortOffer == nil || second.shortOffer.candidate != "HK" || second.shortBudget.Reserved[2] != 1 {
		t.Fatal("no-response candidate consumed another business connection")
	}
	if again := p.stageShortExploration(second, flow, input, now+2, nil); again.shortOffer != second.shortOffer || again.shortBudget.Reserved[1] != 1 {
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
			first := p.stageShortExploration(e, flow, input, now, nil)
			if within {
				if first.shortOffer != nil || first.shortBudget != nil {
					t.Fatal("single response displaced a healthy proxy group member")
				}
				e.responseStarts = baseline
				if earned := p.stageShortExploration(e, flow, input, now, nil).shortOffer; earned == nil || earned.candidate != alternate.Identity {
					t.Fatal("three independent responses did not unlock the authorized member")
				}
				return
			}
			if first.shortOffer == nil || first.shortOffer.candidate != alternate.Identity ||
				first.shortOffer.until != e.responseStarts[0].ValidUntilUnixMS || first.shortBudget.Reserved[1] != 1 {
				t.Fatal("missing first measurement or its original evidence deadline")
			}
			first.shortOffer.claimedAt.Store(now)
			second := p.stageShortExploration(first, flow, input, now+30_001, nil)
			if second.shortOffer != first.shortOffer || second.shortBudget.Reserved[1] != 1 {
				t.Fatal("unanswered measurement spent another opportunity")
			}
			measured := e
			measured.responseStarts = append(measured.responseStarts, runtimeScopedResponseStart{
				AttemptID: "prior", CandidateIdentity: alternate.Identity, ElapsedMS: 5,
				ObservedAtUnixMS: now - 2, ValidUntilUnixMS: now + 10_000, chain: e.responseStarts[0].chain,
			})
			if p.stageShortExploration(measured, flow, input, now, nil).shortOffer != nil {
				t.Fatal("early opportunity duplicated an existing measurement")
			}
			concurrent := p.stageShortExploration(e, flow, input, now, nil)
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
				p.stageShortExploration(e, flow, input, now, nil).shortOffer == nil {
				t.Fatal("keepalive must stay distinct from a short response")
			}
			p.collection.private.catalog.NativeRules[0].ResolutionKind = routing.RuleResolutionConcreteRule
			if p.stageShortExploration(e, flow, input, now, nil).shortOffer != nil {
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
			if got := p.stageShortExploration(e, flow, input, now, nil); got.shortOffer != nil || got.shortBudget != nil {
				t.Fatal("ineligible receipt spent a measurement slot")
			}
		})
	}
}

type backupRaceCustody struct {
	*scopedChainTestCustody
	allowed bool
}

func (c *backupRaceCustody) SupportsScopedTLSHelloRace() bool { return c.allowed }

func TestBackupMembersRequireOneReviewedSetAndIndependentEvidence(t *testing.T) {
	p, e, f, outcome := directShortFixture(t)
	q := &outcome.Query
	now := outcome.ObservedAtUnixMS
	second := q.Candidates[1]
	second.Identity = f.lease.private.binding.Roots[1].RuntimeIdentity + "/rn1:" + strings.Repeat("c", 32)
	q.Candidates = append(q.Candidates, second)
	e.candidates = q.Candidates
	if !p.collection.private.catalog.shortExplorationAllowed(f.lease, *q) {
		t.Fatal("missing multi-member grant")
	}
	for _, extra := range []routing.ScopedNativeRankCandidate{
		second, q.Candidates[0], {Identity: "rn1:" + strings.Repeat("f", 32) + "/rn1:" + strings.Repeat("c", 32), Direction: "proxy"},
	} {
		bad := *q
		bad.Candidates = append(bad.Candidates, extra)
		if p.collection.private.catalog.shortExplorationAllowed(f.lease, bad) || f.lease.private.binding.permitsFallbackComparison(bad) {
			t.Fatal("duplicate or unreviewed branch admitted")
		}
	}
	first := p.stageShortExploration(e, f, outcome, now, nil)
	if first.shortOffer == nil || first.shortOffer.candidate != q.Candidates[1].Identity {
		t.Fatal("first member not tried")
	}
	// A previous winner may trigger discovery of a sibling. Only the
	// original reviewed group, not a proxy-to-proxy global grant, permits it.
	x := e.responseStarts[0]
	x.CandidateIdentity = q.Candidates[1].Identity
	e.responseStarts = []runtimeScopedResponseStart{x}
	outcome.CandidateIdentity = x.CandidateIdentity
	outcome.Selection.SelectedCandidateIdentity = x.CandidateIdentity
	next := p.stageShortExploration(e, f, outcome, now, nil)
	if next.shortOffer == nil || next.shortOffer.candidate != second.Identity {
		t.Fatal("winner starved a sibling")
	}
}

func TestBackupRaceCoverageUsesQualifiedSocketsAndExpires(t *testing.T) {
	_, e, f, outcome := directShortFixture(t)
	q, now := outcome.Query, outcome.ObservedAtUnixMS
	other := q.Candidates[1]
	other.Identity = f.lease.private.binding.Roots[1].RuntimeIdentity + "/rn1:" + strings.Repeat("c", 32)
	q.Candidates = append(q.Candidates, other)
	// The durable snapshot is sorted by identity, not native member order.
	e.candidates = []routing.ScopedNativeRankCandidate{other, q.Candidates[0], q.Candidates[1]}
	e.nativeAuthenticated = true
	captures := map[string]runtimeScopedNativeChainCapture{}
	for _, c := range q.Candidates {
		captures[c.Identity] = runtimeScopedNativeChainCapture{custody: &backupRaceCustody{scopedChainCustodyForTest(c.Identity, 1), true}}
	}
	if ids := e.tlsChallengers(q, captures, now, nil); len(ids) != 2 || ids[0] != q.Candidates[1].Identity {
		t.Fatal("lost native order", ids)
	}
	e.tlsComparedAt[2] = now
	e.backupRounds[2] = 1
	if ids := e.tlsChallengers(q, captures, now, nil); len(ids) != 1 || ids[0] != other.Identity {
		t.Fatal("missed next challenger", ids)
	}
	captures[other.Identity].custody.(*backupRaceCustody).allowed = false
	if ids := e.tlsChallengers(q, captures, now, nil); len(ids) != 0 {
		t.Fatal("serial-only actor raced", ids)
	}
	e.responseStarts[0].CandidateIdentity = q.Candidates[1].Identity
	if ids := e.tlsChallengers(q, captures, now, nil); len(ids) != 1 {
		t.Fatal("single winner not confirmed", ids)
	}
	e.backupRounds[2] = shortExplorationSamples
	if ids := e.tlsChallengers(q, captures, now, nil); len(ids) != 0 {
		t.Fatal("unbounded confirmation", ids)
	}
	if ids := e.tlsChallengers(q, captures, now+shortSlowRetryMS, nil); len(ids) != 1 {
		t.Fatal("stale competitor never reconsidered", ids)
	}
}

func TestShortExplorationMATCHWithGroupOnlyAcceleratesUnmeasuredDirection(t *testing.T) {
	for _, scenario := range []string{"permitted", "no-direct", "other-rule", "other-branch", "stale", "race", "measured", "unknown-close", "different-set", "missing-original", "upload-only", "not-closed", "missing-time"} {
		t.Run(scenario, func(t *testing.T) {
			p, e, f, x := shortExplorationFixture(t)
			now := x.ObservedAtUnixMS
			e.responseStarts = e.responseStarts[2:]
			e.responseStarts[0].ElapsedMS = 245
			x.Query.Target.DNSValidUntilUnixMS = now + 2000
			no := false
			switch scenario {
			case "no-direct":
				f.lease.private.binding.Permissions.ProxyToDirect = &no
			case "other-rule":
				p.collection.private.catalog.NativeRules[0].ResolutionKind = routing.RuleResolutionConcreteRule
			case "other-branch":
				x.Selection.SelectedCandidateIdentity = "HK"
			case "stale":
				e.responseStarts[0].ValidUntilUnixMS = now
			case "race":
				x.Selection.ActualAttemptLane = "tls_hello_race"
			case "measured":
				prior := e.responseStarts[0]
				prior.AttemptID = "other"
				prior.CandidateIdentity = "DIRECT"
				e.responseStarts = append(e.responseStarts, prior)
			case "unknown-close":
				x.CloseFailed = true
			case "different-set":
				x.Query.Candidates = x.Query.Candidates[1:]
			case "missing-original":
				x.Query.OriginalCandidateIdentity = "gone"
			case "upload-only":
				x.Windows[0].DownloadEndBytes = 0
			case "not-closed":
				x.Kind = "transport_progress"
			case "missing-time":
				e.responseStarts[0].ElapsedMS = 0
			}
			got := p.stageShortExploration(e, f, x, now, nil)
			if scenario != "permitted" {
				if got.shortOffer != nil || got.shortBudget != nil {
					t.Fatal("ineligible first measurement")
				}
				return
			}
			offer := got.shortOffer
			if offer == nil || offer.candidate != "DIRECT" || !offer.firstMeasurement || offer.until != now+2000 ||
				got.shortBudget == nil || got.shortBudget.Reserved[1] != 0 || got.shortBudget.Reserved[2] != 1 {
				t.Fatal("early reservation must stay on the authorized alternative until the original DNS deadline")
			}
			got.nativeAuthenticated = true
			key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
			p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: got}})
			take := func() *runtimeShortExplorationOffer {
				return p.claimShortExploration(t.Context(), f.lease, key, x.Query, []string{"US", "HK"}, RuntimeEnhancementTargetHealth{}, now)
			}
			if take() != offer || take() != nil {
				t.Fatal("first measurement must be consumed at most once")
			}
		})
	}
}

func TestShortExplorationSpacesNewMembersOnlyAfterMeasuredLoss(t *testing.T) {
	p, e, f, x := shortExplorationFixture(t)
	now := x.ObservedAtUnixMS
	f.facts.StartedAtUnixMS = now - 100
	for i := range e.responseStarts {
		e.responseStarts[i].ElapsedMS = 20
	}
	e.shortBudget = &runtimeShortExplorationBudget{StartedUnixMS: now - 20_000, Reserved: []uint16{0, 0, 2}}
	for i, id := range []string{"one", "two"} {
		s := e.responseStarts[0]
		s.AttemptID, s.CandidateIdentity, s.ElapsedMS = id, "DIRECT", 250
		s.ObservedAtUnixMS = now - 1000 + int64(i)
		e.responseStarts = append(e.responseStarts, s)
	}
	sample := func(at int64) *runtimeShortExplorationOffer {
		return p.stageShortExploration(e, f, x, at, nil).shortOffer
	}
	if sample(now) != nil {
		t.Fatal("repeated slow route immediately bought an extra proxy trial")
	}
	if next := sample(now + shortTrialSpacingMS); next == nil || next.candidate != "HK" {
		t.Fatal("first sample of next member was not restored")
	}
	e.responseStarts[2].ElapsedMS = 125
	if sample(now) == nil {
		t.Fatal("slower current path must reopen sampling")
	}
	e.responseStarts[2].ElapsedMS = 20
	e.responseStarts[4].ElapsedMS = 19
	if next := sample(now); next == nil || next.candidate != "DIRECT" {
		t.Fatal("competitive direct path did not receive a confirmation")
	}
}

func (p *runtimeEnhancementTargetLearner) claimShortExploration(ctx context.Context, lease *RuntimeEnhancementExecutionLease, key runtimeEnhancementLearningKey, q RuntimeEnhancementTargetQuery, members []string, health RuntimeEnhancementTargetHealth, now int64) *runtimeShortExplorationOffer {
	return p.claimScopedComparison(ctx, lease, key, q, members, health, now, nil, false)
}

func (p *runtimeEnhancementTargetLearner) claimScopedComparison(ctx context.Context, lease *RuntimeEnhancementExecutionLease, key runtimeEnhancementLearningKey, q RuntimeEnhancementTargetQuery, members []string, health RuntimeEnhancementTargetHealth, now int64, captures map[string]runtimeScopedNativeChainCapture, cold bool) *runtimeShortExplorationOffer {
	view := p.cache.view.Load()
	if view == nil || ctx.Err() != nil {
		return nil
	}
	e := view.entries[key]
	// Mirror rankWithMeasurements' eligibility check before the final
	// live revalidation. In production Rank also hard-filters the peer.
	if e.shortOffer == nil || !e.shortOffer.eligible(health, now) {
		return nil
	}
	t := runtimeScopedSelectionTicket{learner: p, lease: lease, key: key, captures: captures, facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: q}}
	o := t.availableComparison(ctx, &routing.ScopedNativeRankInput{OriginalGroup: members, NowUnixMS: now}, health, cold, &e)
	if o.claim(ctx, now) {
		return o
	}
	return nil
}

// Simulate authenticated observations in the target reducer. A TLS-capable
// member can be compared on the handshake; the other requires a whole visit.
func TestSerialBackupAfterHandshakeNeedsSustainedDemand(t *testing.T) {
	for _, kind := range []string{"single", "long_tail", "outlier", "quick", "mixed_phase", "burst", "old", "late", "slow", "exchange", "chain", "recovered", "expiry", "revoked", "reordered"} {
		t.Run(kind, func(t *testing.T) {
			p, e, f, x := directShortFixture(t)
			b := x.Query.Candidates[1]
			b.Identity = f.lease.private.binding.Roots[1].RuntimeIdentity + "/rn1:" + strings.Repeat("e", 32)
			x.Query.Candidates = append(x.Query.Candidates, b)
			e.candidates = x.Query.Candidates
			e.nativeAuthenticated = true
			now := x.ObservedAtUnixMS
			e.tlsComparedAt[1] = now - 5
			e.backupSerial = 1 << 2
			id := x.CandidateIdentity
			rows := shortChangeSamples(t, id, now-1800, 127, 139, 145)
			if kind == "single" {
				rows = rows[2:]
			}
			if kind == "outlier" {
				rows[1].ElapsedMS = 10
			}
			if kind == "old" {
				rows[0].ObservedAtUnixMS -= 61000
				rows[0].StartedAtUnixMS -= 61000
			}
			if kind == "burst" {
				for i := range rows {
					rows[i].StartedAtUnixMS = now - 810
					rows[i].ObservedAtUnixMS = now - 630
				}
			}
			if kind == "long_tail" || kind == "quick" || kind == "exchange" || kind == "mixed_phase" {
				for i := range rows {
					s := &rows[i]
					s.ElapsedMS = 17
					s.ObservedAtUnixMS = s.StartedAtUnixMS + 17
					if kind != "long_tail" {
						s.ShortExchangeMS = 320
						s.shortObserved = s.StartedAtUnixMS + 350
					}
					if kind == "quick" {
						s.ShortExchangeMS = 120
					}
					if kind == "mixed_phase" && i == 1 {
						s.ShortExchangeMS = 155
						s.ElapsedMS = 124
					}
				}
			}
			e.responseStarts = rows
			sample := rows[len(rows)-1]
			if kind == "reordered" {
				sample = rows[1]
			}
			x.Selection.ActualAttemptLane = "tls_hello_race"
			x.AttemptID = sample.AttemptID
			f.facts.StartedAtUnixMS = sample.StartedAtUnixMS
			if kind == "late" {
				now += observationFreshnessMS + 1
			}
			next := p.stageShortExploration(e, f, x, now, nil)
			o := next.shortOffer
			switch kind {
			case "single", "long_tail", "outlier", "quick", "mixed_phase", "burst", "old", "late", "reordered":
				if o != nil || next.shortBudget != nil {
					t.Fatal("premature full request")
				}
				return
			}
			if o == nil || o.candidate != b.Identity || o.until > now+responseComparisonTTLMS || o.until <= now || next.shortBudget.Reserved[2] != 1 {
				t.Fatal("missing bounded serial opportunity")
			}
			switch kind {
			case "recovered":
				next.responseStarts = append(slices.Clone(next.responseStarts), shortChangeSamples(t, id, now+1, 14)...)
			case "chain":
				next.responseStarts[1].chain = runtimeScopedNativeChainCapture{}
			case "expiry":
				now = o.until
			case "revoked":
				f.lease.private.binding.Permissions.DirectToProxy = new(bool)
			}
			key := runtimeEnhancementLearningKey{Target: x.Query.Target.Identity}
			p.cache.view.Store(&runtimeEnhancementTargetLearningView{entries: map[runtimeEnhancementLearningKey]runtimeEnhancementTargetLearningEntry{key: next}})
			claim := p.claimShortExploration(t.Context(), f.lease, key, x.Query, nil, RuntimeEnhancementTargetHealth{}, now+50)
			if (claim != nil) != (kind == "slow" || kind == "exchange") || next.shortBudget.Reserved[2] != 1 {
				t.Fatal("incorrect claim or returned debit")
			}
		})
	}
}

func TestShortExplorationPromptRecoveryRetiresUnclaimedOffer(t *testing.T) {
	p, e, flow, x := directShortFixture(t)
	now := x.ObservedAtUnixMS
	opened := p.stageShortExploration(e, flow, x, now, nil)
	if opened.shortOffer == nil || opened.shortBudget == nil {
		t.Fatal("test needs a live opportunity")
	}
	x.AttemptID = "recovered"
	flow.facts.StartedAtUnixMS = now - 60
	sample := e.responseStarts[0]
	sample.ObservedAtUnixMS = now - 2
	sample.StartedAtUnixMS = now - 60
	sample.ElapsedMS = 58
	sample.AttemptID = x.AttemptID
	opened.responseStarts = append(opened.responseStarts, sample)
	got := p.stageShortExploration(opened, flow, x, now, nil)
	if got.shortOffer != nil || got.shortBudget != opened.shortBudget || got.promptDirectUntil <= now {
		t.Fatal("a concurrent quick reply did not withdraw the early unclaimed offer, or refunded it")
	}
	opened.shortOffer.claimedAt.Store(now)
	if got := p.stageShortExploration(opened, flow, x, now, nil); got.shortOffer != opened.shortOffer {
		t.Fatal("a claimed attempt was interrupted")
	}
}

func TestShortExplorationDirectPromptIsTemporary(t *testing.T) {
	p, e, flow, x := directShortFixture(t)
	now := x.ObservedAtUnixMS
	flow.facts.StartedAtUnixMS = now - 55
	sample := e.responseStarts[0]
	sample.StartedAtUnixMS = now - 55
	sample.ElapsedMS = 50
	e.responseStarts = []runtimeScopedResponseStart{sample}
	prompt := p.stageShortExploration(e, flow, x, now, nil)
	if prompt.shortOffer != nil || prompt.promptDirectUntil != now+shortSlowRetryMS {
		t.Fatal("missing early direct evidence")
	}
	run := func(prev runtimeEnhancementTargetLearningEntry, start int64) runtimeEnhancementTargetLearningEntry {
		x.AttemptID = fmt.Sprint(start)
		x.ObservedAtUnixMS = start + 230
		x.ObservedUnixNS = x.ObservedAtUnixMS * 1_000_000
		flow.facts.StartedAtUnixMS, flow.facts.StartedUnixNS = start, start*1_000_000
		slow := sample
		slow.StartedAtUnixMS, slow.AttemptID, slow.ElapsedMS, slow.ObservedAtUnixMS = start, x.AttemptID, 225, start+225
		prev.responseStarts = append(slices.Clone(prev.responseStarts), slow)
		return p.stageShortExploration(prev, flow, x, x.ObservedAtUnixMS, nil)
	}
	jitter := run(prompt, now+100)
	if jitter.shortOffer != nil || jitter.shortBudget != nil {
		t.Fatal("single outlier consumed an extra application request")
	}
	if run(prompt, prompt.promptDirectUntil).shortOffer == nil {
		t.Fatal("old response still suppressed later discovery")
	}
	consecutive := run(jitter, now+500)
	if consecutive.shortOffer != nil {
		t.Fatal("two delays are not sustained demand")
	}
	if run(consecutive, now+900).shortOffer == nil {
		t.Fatal("sustained delay did not reopen comparison")
	}
}

func TestDirectOpeningVetoUsesReadTimeNotIdleClose(t *testing.T) {
	p, e, f, x := directShortFixture(t)
	now := x.ObservedAtUnixMS
	observed := now - 4500
	x.DownloadBytes, x.UploadBytes = 118430, 2474
	x.Windows[0].DownloadEndBytes, x.Windows[0].UploadEndBytes = int64(x.DownloadBytes), int64(x.UploadBytes)
	f.facts.StartedAtUnixMS = observed - 37
	s := &e.responseStarts[0]
	s.ObservedAtUnixMS, s.StartedAtUnixMS = observed, f.facts.StartedAtUnixMS
	ticket := &RuntimeEnhancementTargetSelectionTicket{private: &runtimeScopedSelectionTicket{facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: x.Query}}}
	if ticket.DirectOpeningWindow(x.CandidateIdentity) != promptExchangeMS*time.Millisecond || ticket.DirectOpeningWindow(x.Query.Candidates[1].Identity) != 0 {
		t.Fatal("opening observation must be limited to the configured DIRECT path")
	}
	if got := p.stageShortExploration(e, f, x, now, nil); got.shortOffer == nil {
		t.Fatal("a fast first byte alone hid a possibly slow body")
	}
	x.ClosedPromptDelivery = true
	got := p.stageShortExploration(e, f, x, now, nil)
	if got.shortOffer != nil || got.shortBudget != nil || got.promptDirectUntil != observed+shortSlowRetryMS || s.ShortExchangeMS != 0 {
		t.Fatal("idle time changed the veto, spent a request or manufactured a sample", got.promptDirectUntil)
	}
	s.ElapsedMS = promptFirstResponseMS + 1
	if got := p.stageShortExploration(e, f, x, now, nil); got.shortOffer == nil || got.promptDirectUntil != 0 {
		t.Fatal("late initial response borrowed a prompt veto")
	}
	s.ElapsedMS = 37
	s.ObservedAtUnixMS = now - shortSlowRetryMS
	s.StartedAtUnixMS = s.ObservedAtUnixMS - 37
	f.facts.StartedAtUnixMS = s.StartedAtUnixMS
	if got := p.stageShortExploration(e, f, x, now, nil); got.shortOffer != nil || got.promptDirectUntil != 0 {
		t.Fatal("an old receipt was renewed by Close")
	}
}

func TestDirectOpeningDoesNotRemoveApprovedDirectChallenger(t *testing.T) {
	p, e, f, x := shortExplorationFixture(t)
	q := x.Query
	ticket := &RuntimeEnhancementTargetSelectionTicket{private: &runtimeScopedSelectionTicket{facts: RuntimeEnhancementTargetSelectionAdmissionFacts{Query: q}}}
	if ticket.DirectOpeningWindow(q.OriginalCandidateIdentity) != 0 {
		t.Fatal("proxy acquired the default-DIRECT veto")
	}
	e.responseStarts = e.responseStarts[2:]
	e.responseStarts[0].ElapsedMS = 46
	x.ClosedPromptDelivery = true
	got := p.stageShortExploration(e, f, x, x.ObservedAtUnixMS, nil)
	if got.promptDirectUntil != 0 || got.shortOffer == nil || got.shortOffer.candidate != "DIRECT" {
		t.Fatal("a configured proxy suppressed a separately authorized direct comparison")
	}
}

func TestShortAttemptRejectedHandshakeStillSpendsOneTrial(t *testing.T) {
	o := &runtimeShortExplorationOffer{original: "first", candidate: "other", issued: 500, until: 300500}
	o.claimedAt.Store(1000)
	e := runtimeEnhancementTargetLearningEntry{shortOffer: o}
	r := shortAttemptReceipt{offer: o}
	x := shortAttemptFacts(o, "dial", "transport_closed", 1080)
	x.UploadBytes, x.DownloadBytes = 320, 7
	x.Windows = []RuntimeEnhancementTransferWindow{{Terminal: true, UploadEndBytes: 320, DownloadEndBytes: 7}}
	if !smallCompletedExchange(x) {
		t.Fatal("opaque control is not a small exchange")
	}
	x.TLSReplyExcluded = true
	e.observeShortAttempt(r, x)
	if !e.shortAttempt.terminal || e.shortAttempt.answered || e.shortAttempt.shortReply || e.awaitingShortResult(1100) || smallCompletedExchange(x) {
		t.Fatal("alert must release the slot without confirming a reply")
	}
	x.TLSReplyExcluded = false
	e.observeShortAttempt(r, x)
	if e.shortAttempt.answered || o.claim(t.Context(), 1200) {
		t.Fatal("duplicated close credited the spent trial")
	}
}
