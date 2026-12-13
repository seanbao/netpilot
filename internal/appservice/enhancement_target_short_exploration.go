package appservice

import (
	"context"
	"slices"
	"sync/atomic"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// The spent allowance survives storage and uncertainty. An unclaimed offer
// exists only in the live authenticated view that committed the triggering
// business receipt. Restoring bytes can never reissue that offer.
type runtimeShortExplorationBudget struct {
	StartedUnixMS int64
	Reserved      []uint16
}

type runtimeShortExplorationOffer struct {
	original, candidate string
	issued, until       int64
	firstMeasurement    bool
	claimedAt           atomic.Int64
}

// Private to a single established flow under cache.mu. A failed final check
// publishes no offer. Retrying the original terminal reruns the same admission
// checks without consuming another candidate or extending either deadline.
type runtimeShortExplorationRetry struct {
	offer  *runtimeShortExplorationOffer
	budget *runtimeShortExplorationBudget
}

const shortExplorationSamples = 3

func (p *runtimeEnhancementTargetLearner) stageShortExploration(e runtimeEnhancementTargetLearningEntry, f *runtimeScopedTransferFlow, facts RuntimeEnhancementTargetOutcome, now int64) runtimeEnhancementTargetLearningEntry {
	q := facts.Query
	selection := facts.Selection
	if selection == nil || (selection.ActualAttemptLane != "rank_selected" && selection.ActualAttemptLane != "tls_hello_race") || selection.RankBasis == string(routing.RoutePlanReasonShortExploration) ||
		!smallCompletedExchange(facts) || facts.CloseFailed || facts.ClosedBulkProgress ||
		q.Target.Identity.Protocol != routing.TargetTCP || len(e.candidates) < 2 || f.trial != nil ||
		!p.collection.private.catalog.shortExplorationAllowed(f.lease, q) ||
		e.transfer != nil && now < e.transfer.Decision.ValidUntilUnixMS || !scopedTransferControlEnabled(p.collection.private.store, p.profile.ID, q.Target.Identity) {
		return e
	}
	if previous := e.shortOffer; previous != nil && now < previous.until && previous.awaitingResult(e.adoptions, now) {
		return e
	}
	binding := &f.lease.private.binding
	if !binding.allowsShortDirection("proxy") && facts.CandidateIdentity != q.OriginalCandidateIdentity {
		return e
	}
	// The trigger must be an authenticated response on this exact attempt.
	// A dial result, a previous session or an upload alone cannot substitute.
	samples := scopedResponseStartSamples(e, facts.CandidateIdentity, now, true)
	sampleIndex := slices.IndexFunc(samples, func(s runtimeScopedResponseStart) bool { return s.AttemptID == facts.AttemptID })
	if sampleIndex < 0 {
		return e
	}
	sample := samples[sampleIndex]
	early := len(samples) < shortExplorationSamples
	short := qualifiesShortResponse(f.facts.StartedAtUnixMS, sample.ObservedAtUnixMS, facts)
	if early || !short {
		// Only a dedicated proxy-to-direct MATCH grant gets an early sample.
		// A two-member group alone must never displace its working member on
		// the second visit. A keepalive can supply a first byte here, never
		// a short exchange duration or a single-sample latency preference.
		if len(e.candidates) != 2 || binding.allowsShortDirection("proxy") || !binding.allowsShortDirection("direct") ||
			!p.collection.private.catalog.matchedProfileFallback(q) ||
			selection.ActualAttemptLane != "rank_selected" || facts.CandidateIdentity != q.OriginalCandidateIdentity ||
			selection.SelectedCandidateIdentity != facts.CandidateIdentity || sample.ElapsedMS == 0 ||
			f.facts.StartedAtUnixMS <= 0 || sample.ObservedAtUnixMS < f.facts.StartedAtUnixMS || sample.ObservedAtUnixMS > facts.ObservedAtUnixMS {
			return e
		}
	}
	b := e.shortBudget
	if b == nil || now >= b.StartedUnixMS+defaultTransferDecisionTTLMS {
		b = &runtimeShortExplorationBudget{StartedUnixMS: now, Reserved: make([]uint16, len(e.candidates))}
	}
	if len(b.Reserved) != len(e.candidates) {
		return e
	}
	retry := f.shortRetry
	if retry != nil && (retry.budget != b || e.shortOffer != nil || retry.offer.original != q.OriginalCandidateIdentity ||
		!sameEnhancementLearningCandidates(q.Candidates, e.candidates) ||
		now < retry.offer.issued || now >= retry.offer.until || retry.offer.claimedAt.Load() != 0) {
		return e
	}
	// Prefer measuring the direct direction once, then the other branches in
	// their native order. Missing results never release a spent reservation.
	index := -1
	for i, c := range e.candidates {
		required := int(b.Reserved[i])
		if retry != nil {
			if c.Identity != retry.offer.candidate || required == 0 {
				continue
			}
			required-- // Count only prior reservations. This slot stays debited.
		}
		if c.Identity == facts.CandidateIdentity || required >= shortExplorationSamples || !binding.allowsShortDirection(c.Direction) {
			continue
		}
		n := len(scopedResponseStartSamples(e, c.Identity, now, true))
		if n >= shortExplorationSamples || n < required || early && (required != 0 || n != 0) {
			continue
		}
		if index == -1 || c.Direction == "direct" && e.candidates[index].Direction != "direct" {
			index = i
		}
	}
	if index < 0 {
		return e
	}
	until := b.StartedUnixMS + defaultTransferDecisionTTLMS
	if early || !short {
		until = min(until, sample.ValidUntilUnixMS)
	}
	if q.Target.DNSValidUntilUnixMS > 0 {
		until = min(until, q.Target.DNSValidUntilUnixMS)
	}
	if until <= now {
		return e
	}
	if retry != nil {
		if retry.offer.until > until {
			return e
		}
		e.shortOffer = retry.offer
		return e
	}
	copyBudget := *b
	copyBudget.Reserved = slices.Clone(b.Reserved)
	copyBudget.Reserved[index]++
	e.shortBudget = &copyBudget
	e.shortOffer = &runtimeShortExplorationOffer{candidate: e.candidates[index].Identity, original: q.OriginalCandidateIdentity, issued: now, until: until, firstMeasurement: early}
	return e
}

// The separately retained DIRECT root does not require permission to switch
// between group members. Conversely it cannot authorize a proxy measurement.
func (b *RuntimeEnhancementBinding) allowsShortDirection(direction string) bool {
	switch direction {
	case "direct":
		return b.Permissions.ProxyToDirect != nil && *b.Permissions.ProxyToDirect
	case "proxy":
		return b.Permissions.WithinOriginalGroup != nil && *b.Permissions.WithinOriginalGroup
	default:
		return false
	}
}

func (c *runtimeCatalogAccepted) shortExplorationAllowed(lease *RuntimeEnhancementExecutionLease, q RuntimeEnhancementTargetQuery) bool {
	b := &lease.private.binding
	if b.Permissions.WithinOriginalGroup == nil {
		return false
	}
	if !*b.Permissions.WithinOriginalGroup && (!b.allowsShortDirection("direct") || !slices.ContainsFunc(q.Candidates, func(c routing.ScopedNativeRankCandidate) bool {
		return c.Identity == q.OriginalCandidateIdentity && c.Direction == "proxy"
	})) {
		return false
	}
	r := c.matchedRouteOccurrence(q)
	if r == nil || !r.AdapterIsGroup || (r.ResolutionKind != routing.RuleResolutionConcreteRule && r.ResolutionKind != routing.RuleResolutionProfileFallback) {
		return false
	}
	if grant := enhancementScopeRule(b.Scope); grant != nil {
		return grant.OriginalAdapterType == "group" && grant.OriginalGroup != nil && grant.OriginalGroup.Name == r.OriginalAdapter &&
			grant.BindingOrdinal == r.BindingOrdinal && grant.RuleFingerprint == r.RuleFingerprint && grant.RuleSpace == r.RuleSpace &&
			grant.RuleProviderSemanticSHA256 == q.RuleProviderSemanticSHA256
	}
	return b.Scope.Kind == "group" && b.Scope.Group != nil && b.Scope.Group.Name == r.OriginalAdapter
}

func (p *runtimeEnhancementTargetLearner) claimShortExploration(ctx context.Context, lease *RuntimeEnhancementExecutionLease, key runtimeEnhancementLearningKey, q RuntimeEnhancementTargetQuery, members []string, health RuntimeEnhancementTargetHealth, now int64) *runtimeShortExplorationOffer {
	view := p.cache.view.Load()
	if view == nil || !p.collection.private.catalog.shortExplorationAllowed(lease, q) {
		return nil
	}
	e := view.entries[key]
	offer := e.shortOffer
	if !e.nativeAuthenticated || offer == nil || offer.original != q.OriginalCandidateIdentity || now < offer.issued || now >= offer.until ||
		e.transfer != nil && now < e.transfer.Decision.ValidUntilUnixMS || !sameEnhancementLearningCandidates(q.Candidates, e.candidates) ||
		!scopedTransferControlEnabled(p.collection.private.store, p.profile.ID, key.Target) || ctx.Err() != nil {
		return nil
	}
	// A concurrent ordinary connection may have filled the gap before this
	// claim. Do not sample twice or transfer a spent slot to another branch.
	if offer.firstMeasurement && len(scopedResponseStartSamples(e, offer.candidate, now, true)) != 0 {
		offer.claimedAt.CompareAndSwap(0, -1)
		return nil
	}
	for _, row := range health.Health {
		if row.Identity == q.OriginalCandidateIdentity && (row.Health.ConsecutiveFailures > 0 || row.Health.CircuitOpenUntilUnixMS > now ||
			row.Health.State == routing.PathHealthUnhealthy || row.Health.State == routing.PathHealthQuarantined) {
			return nil
		}
	}
	if !slices.ContainsFunc(q.Candidates, func(c routing.ScopedNativeRankCandidate) bool {
		return c.Identity == offer.candidate && lease.private.binding.allowsShortDirection(c.Direction) &&
			(c.Direction == "direct" || slices.Contains(members, c.Identity))
	}) {
		// A separately authorized proxy root cannot consume user traffic
		// for this original group's comparison.
		offer.claimedAt.CompareAndSwap(0, -1)
		return nil
	}
	if !offer.claimedAt.CompareAndSwap(0, now) {
		return nil
	}
	return offer
}

// The next business request can arrive minutes after the previous one. Only
// the original DNS/budget deadline limits an unclaimed offer. An admitted
// live socket keeps its place until it settles. A claim with no native receipt
// ages out, with its reservation still spent.
func (o *runtimeShortExplorationOffer) awaitingResult(adoptions []RuntimeEnhancementTargetTransferAdoption, now int64) bool {
	claimed := o.claimedAt.Load()
	if claimed < 0 {
		return false
	}
	if claimed == 0 {
		return true
	}
	for _, a := range adoptions {
		if a.CandidateIdentity == o.candidate && a.ObservedAtUnixMS >= claimed &&
			a.Selection.RankBasis == string(routing.RoutePlanReasonShortExploration) && a.Selection.ActualAttemptLane == "rank_selected" {
			return a.Stage != "transport_closed" && a.Stage != "adapter_error"
		}
	}
	return now-claimed < 30_000
}

// Small responses may genuinely take seconds to start. Exclude a long-lived
// session or idle keepalive using its total life and the time after first
// downstream bytes, without mistaking a slow origin for a bulk transfer.
func qualifiesShortResponse(dialStartedMS, firstDownMS int64, f RuntimeEnhancementTargetOutcome) bool {
	return smallCompletedExchange(f) && dialStartedMS > 0 && f.ObservedAtUnixMS-dialStartedMS <= (30*time.Second).Milliseconds() &&
		firstDownMS >= dialStartedMS && firstDownMS <= f.ObservedAtUnixMS && f.ObservedAtUnixMS-firstDownMS <= 3_000
}

func smallCompletedExchange(f RuntimeEnhancementTargetOutcome) bool {
	if f.Kind != "transport_closed" || len(f.Windows) == 0 {
		return false
	}
	tail := f.Windows[len(f.Windows)-1]
	return tail.Terminal && tail.UploadEndBytes > 0 && tail.UploadEndBytes <= 256<<10 && tail.DownloadEndBytes > 0 && tail.DownloadEndBytes <= 256<<10
}
