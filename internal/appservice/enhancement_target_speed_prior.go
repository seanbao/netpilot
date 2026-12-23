package appservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
	"golang.org/x/net/publicsuffix"
)

// Private native resolution facts. Only synchronous admission/established-flow
// witnesses carry these. They do not enter profile, target-cache or bridge DTOs.
type RuntimeSpeedPriorDestination struct {
	TerminalCNAME, OriginAddress, Family string
	FakeIP                               bool
}

type speedPriorSampleWitness struct {
	destination  RuntimeSpeedPriorDestination
	dnsUntil, at int64
	stableExit   bool
}

func stableSpeedExit(c RuntimeEnhancementTargetNativeChainCustody) bool {
	w, ok := c.(interface{ StableSpeedPriorExit() bool })
	return ok && w.StableSpeedPriorExit()
}

func rememberSpeedPriorSample(e runtimeEnhancementTargetLearningEntry, f *runtimeScopedTransferFlow, s runtimeTransferSample, now int64) runtimeEnhancementTargetLearningEntry {
	if f.learner.core == nil || f.facts.NativeChain == nil || !validConfigurationRevision(f.key.Scope.Network.StableUnderlaySHA256) {
		return e
	}
	if _, exists := e.speedSamples[s.StreamSHA256]; exists {
		return e
	}
	facts := f.facts
	destination := facts.Query.SpeedDestination
	if facts.DestinationIsFakeIP || destination.OriginAddress != facts.OriginAddress {
		destination.OriginAddress = ""
	}
	return rememberSpeedWitness(e, s.StreamSHA256, speedPriorSampleWitness{destination, facts.Query.Target.DNSValidUntilUnixMS, now, stableSpeedExit(facts.NativeChain)})
}

func rememberSpeedWitness(e runtimeEnhancementTargetLearningEntry, id string, witness speedPriorSampleWitness) runtimeEnhancementTargetLearningEntry {
	now := witness.at
	fresh := make(map[string]speedPriorSampleWitness, len(e.speedSamples)+1)
	for id, w := range e.speedSamples {
		if now-w.at < defaultTransferDecisionTTLMS {
			fresh[id] = w
		}
	}
	// Favour recent streams if repeated review rounds fill the bounded ledger.
	if len(fresh) >= 3*maxRuntimeTransferSamples {
		var oldest string
		for id, w := range fresh {
			if oldest == "" || w.at < fresh[oldest].at || w.at == fresh[oldest].at && id < oldest {
				oldest = id
			}
		}
		delete(fresh, oldest)
	}
	fresh[id] = witness
	e.speedSamples = fresh
	return e
}

func speedPriorHash(value any) string {
	raw, _ := json.Marshal(value)
	const prefix = "sha256:"
	sum := sha256.Sum256(raw)
	var out [len(prefix) + sha256.Size*2]byte
	copy(out[:], prefix)
	hex.Encode(out[len(prefix):], sum[:])
	return string(out[:])
}
func speedPriorTargetHash(t routing.TargetIdentity) string { return speedPriorHash(t) }

// The boot/handle/link proof already includes DNS servers, private DNS, routes
// and link properties. The live lease fences the process-local callback epochs,
// which by themselves prove neither continuity nor a change of physical link.
func speedScope(k runtimeEnhancementLearningKey) (speedPriorScope, bool) {
	s, n := k.Scope, k.Scope.Network
	if !validConfigurationRevision(n.StableUnderlaySHA256) || (!n.IPv4Available && !n.IPv6Available) ||
		n.DNSEpoch == 0 || k.DNSContextID == "" || s.ProfileID == "" || s.Lineage == "" || !validConfigurationRevision(s.ConfigurationRevision) {
		return speedPriorScope{}, false
	}
	network := speedPriorHash(struct {
		Proof               string
		Transport           routing.NetworkTransport
		IPv4, IPv6, Metered bool
	}{n.StableUnderlaySHA256, n.Transport, n.IPv4Available, n.IPv6Available, n.Metered})
	return speedPriorScope{s.ProfileID, s.Lineage, s.ConfigurationRevision, network, k.Target.Protocol}, true
}

func speedPriorFamily(k runtimeEnhancementLearningKey, d RuntimeSpeedPriorDestination) string {
	n := k.Scope.Network
	family := string(k.Target.Family)
	if family == string(routing.TargetFamilyAny) {
		family = d.Family
		if family == "" && n.IPv4Available != n.IPv6Available {
			if n.IPv4Available {
				return "ipv4"
			}
			return "ipv6"
		}
	}
	if d.Family != "" && family != d.Family {
		return ""
	}
	if family == "ipv4" && n.IPv4Available || family == "ipv6" && n.IPv6Available {
		return family
	}
	return ""
}

func speedRegistrableDomain(name string) string {
	registrable, err := registrableRuntimeDomain(name)
	if err != nil || strings.HasSuffix(name, ".home.arpa") {
		return ""
	}
	suffix, icann := publicsuffix.PublicSuffix(name)
	// A known private PSL rule separates tenants. Unknown single-label
	// suffixes (including local search domains) have no registrable boundary.
	if !icann && !strings.Contains(suffix, ".") {
		return ""
	}
	return registrable
}

// Domain evidence is shared with short interactions. Resolve the suffix
// once, without building the complete throughput lookup on a cold opening.
func speedDomainNames(t routing.TargetIdentity, d RuntimeSpeedPriorDestination, dnsUntil, now int64) (registrable, cname string) {
	if t.Kind == routing.TargetDomain {
		registrable = speedRegistrableDomain(t.Value)
		if d.TerminalCNAME != "" && !d.FakeIP && dnsUntil > now {
			alias := t
			alias.Value = d.TerminalCNAME
			if routing.ValidateTargetIdentity(alias) == nil && alias.Value != t.Value {
				cname = alias.Value
				// A vanity name on a shared hosting suffix does not identify
				// the tenant serving another vanity name on the same domain.
				if _, icann := publicsuffix.PublicSuffix(alias.Value); !icann && speedRegistrableDomain(alias.Value) != registrable {
					registrable = ""
				}
			}
		}
	}
	return registrable, cname
}

func speedTierHash(tier routing.SpeedPriorTier, value string, t routing.TargetIdentity, family string) string {
	// Old priors lack timing information to distinguish simultaneous TCP
	// streams or UDP associations from independent observations. Let them
	// expire in place without touching grants, DNS or other learned state.
	protocol := string(t.Protocol) + "/independent-v2"
	return speedPriorHash([5]string{string(tier), value, strconv.Itoa(int(t.Port)), protocol, family})
}

func speedLookupKeys(k runtimeEnhancementLearningKey, scope speedPriorScope, d RuntimeSpeedPriorDestination, dnsUntil, now int64, path string, stableExit bool) map[routing.SpeedPriorTier]speedPriorLookup {
	family := speedPriorFamily(k, d)
	if family == "" {
		return nil
	}
	t := k.Target
	keys := make(map[routing.SpeedPriorTier]speedPriorLookup, 5)
	add := func(tier routing.SpeedPriorTier, value string) {
		if value != "" {
			keys[tier] = speedPriorLookup{scope, tier, speedTierHash(tier, value, t, family)}
		}
	}
	add(routing.SpeedPriorTarget, string(t.Kind)+"/"+t.Value)
	registrable, alias := speedDomainNames(t, d, dnsUntil, now)
	add(routing.SpeedPriorCNAME, alias)
	add(routing.SpeedPriorRegistrable, registrable)
	if addr, ok := routing.PublicTargetAddress(d.OriginAddress); ok && !d.FakeIP && (addr.Is4() == (family == "ipv4")) {
		bits := 48
		if addr.Is4() {
			bits = 24
		}
		add(routing.SpeedPriorPrefix, netip.PrefixFrom(addr, bits).Masked().String()+"/"+path)
	}
	if stableExit {
		add(routing.SpeedPriorExit, path)
	}
	return keys
}

// Native has already checked the original root, within-group and named
// additional roots on this occurrence. Recheck direction independently and
// require a one-to-one mapping of the complete qualified native branch set.
func speedBranches(q RuntimeEnhancementTargetQuery, permissions model.EnhancementGrantPermissions) bool {
	if len(q.Candidates) < 2 {
		return false
	}
	var original string
	seen := map[string]bool{}
	for _, c := range q.Candidates {
		if !validConfigurationRevision(c.SemanticSHA256) || seen[c.SemanticSHA256] || (c.Direction != "direct" && c.Direction != "proxy") {
			return false
		}
		seen[c.SemanticSHA256] = true
		if c.Identity == q.OriginalCandidateIdentity {
			original = c.Direction
		}
	}
	if original == "" {
		return false
	}
	yes := func(b *bool) bool { return b != nil && *b }
	for _, c := range q.Candidates {
		if c.Identity == q.OriginalCandidateIdentity {
			continue
		}
		if original == "direct" && c.Direction == "proxy" && !yes(permissions.DirectToProxy) ||
			original == "proxy" && c.Direction == "direct" && !yes(permissions.ProxyToDirect) ||
			original == c.Direction && !yes(permissions.WithinOriginalGroup) && len(permissions.OtherGroups) == 0 {
			return false
		}
	}
	return true
}

type speedPriorMatch struct {
	view  *speedPriorView
	pairs []routing.SpeedPriorPair
	keys  [][2]speedPriorKey
}

// Join both sides by sealed cohort and source. Missing/evicted/expired sides
// remain unknown; independent partial comparisons are never spliced together.
func (p *runtimeEnhancementTargetLearner) lookupSpeedPriors(lease *RuntimeEnhancementExecutionLease, k runtimeEnhancementLearningKey, q RuntimeEnhancementTargetQuery, captures map[string]runtimeScopedNativeChainCapture, now int64) speedPriorMatch {
	if p.core == nil {
		return speedPriorMatch{}
	}
	scope, ok := speedScope(k)
	if !ok || !speedBranches(q, lease.private.binding.Permissions) {
		return speedPriorMatch{}
	}
	view, _, _ := p.core.observeSpeedPriorClock(p.clock)
	if view == nil || len(view.rows) == 0 || !scopedTransferControlEnabled(p.collection.private.store, k.Scope.ProfileID, k.Target) {
		return speedPriorMatch{}
	}
	type source struct {
		tier                  routing.SpeedPriorTier
		grant, target, cohort string
	}
	type side struct {
		r    speedPriorRow
		path routing.BoundPathRef
	}
	pending := map[source]side{}
	out := speedPriorMatch{view: view}
	var deferred datagramExclusions
	if k.Target.Protocol == routing.TargetUDP {
		v := p.cache.view.Load()
		if v != nil && !scopedComparisonWriteCurrent(v.entries[k]) {
			return speedPriorMatch{}
		}
		deferred = datagramCooldowns(v, k, q.Candidates, now)
	}
	for _, c := range q.Candidates {
		if deferred.has(c.Identity) {
			continue
		}
		path, err := routing.ScopedNativeCandidatePath(p.profile, p.generation, c)
		capture := captures[c.Identity]
		if err != nil || capture.custody == nil {
			return speedPriorMatch{}
		}
		branch := speedPriorHash([]string{c.Direction, c.SemanticSHA256})
		keys := speedLookupKeys(k, scope, q.SpeedDestination, q.Target.DNSValidUntilUnixMS, now, branch, stableSpeedExit(capture.custody))
		for tier, key := range keys {
			for _, row := range view.rows[key] {
				if row.path != branch || row.observed > now || row.expires <= now {
					continue
				}
				id := source{tier, row.grant, row.target, row.cohort}
				a, found := pending[id]
				if !found {
					pending[id] = side{row, path}
					continue
				}
				if a.r.won == row.won || a.path == path || a.r.observed != row.observed {
					return speedPriorMatch{}
				}
				b := side{row, path}
				if b.r.won {
					a, b = b, a
				}
				expiry := min(a.r.expires, b.r.expires)
				if tier == routing.SpeedPriorCNAME {
					expiry = min(expiry, q.Target.DNSValidUntilUnixMS)
				}
				out.pairs = append(out.pairs, routing.SpeedPriorPair{Tier: tier, Winner: routing.SpeedPriorSide{Path: a.path, Lower: a.r.lower, Upper: a.r.upper},
					Other: routing.SpeedPriorSide{Path: b.path, Lower: b.r.lower, Upper: b.r.upper}, ObservedMS: row.observed, ExpiresMS: expiry})
				out.keys = append(out.keys, [2]speedPriorKey{a.r.speedPriorKey, b.r.speedPriorKey})
				delete(pending, id)
			}
		}
	}
	return out
}

type speedPriorSampleSide struct {
	row        speedPriorRow
	keys       map[routing.SpeedPriorTier]speedPriorLookup
	path       routing.BoundPathRef
	cnameUntil int64
}

func speedSampleSide(k runtimeEnhancementLearningKey, scope speedPriorScope, c routing.ScopedNativeRankCandidate, samples []runtimeTransferSample, e runtimeEnhancementTargetLearningEntry, now int64) (speedPriorSampleSide, bool) {
	if len(samples) < defaultTransferSamplesPerPath || e.chainCaptures[c.Identity].custody == nil {
		return speedPriorSampleSide{}, false
	}
	branch := speedPriorHash([]string{c.Direction, c.SemanticSHA256})
	side := speedPriorSampleSide{path: samples[0].Path}
	side.row.path = branch
	side.row.samples = uint32(len(samples))
	for i, s := range samples {
		w, ok := e.speedSamples[s.StreamSHA256]
		if !ok || s.Path != side.path {
			return speedPriorSampleSide{}, false
		}
		rate := transferSampleRate(s)
		if rate == 0 {
			return speedPriorSampleSide{}, false
		}
		keys := speedLookupKeys(k, scope, w.destination, w.dnsUntil, now, branch, w.stableExit)
		if i == 0 {
			side.keys = keys
			side.row.lower = rate
			side.cnameUntil = w.dnsUntil
		} else {
			side.cnameUntil = min(side.cnameUntil, w.dnsUntil)
			maps.DeleteFunc(side.keys, func(tier routing.SpeedPriorTier, key speedPriorLookup) bool { return keys[tier] != key })
		}
		side.row.lower = min(side.row.lower, rate)
		side.row.upper = max(side.row.upper, rate)
	}
	return side, len(side.keys) > 0
}

func sealedSpeedPriorCohort(groups runtimeTransferComparedSamples) string {
	seals := make([]string, 0, len(groups.baseline)+len(groups.candidate))
	for _, group := range [][]runtimeTransferSample{groups.baseline, groups.candidate} {
		for _, s := range group {
			seals = append(seals, s.StreamSHA256)
		}
	}
	slices.Sort(seals)
	for i, id := range seals {
		if !validConfigurationRevision(id) || i > 0 && seals[i-1] == id {
			return ""
		}
	}
	return speedPriorHash(seals)
}

func (p *runtimeEnhancementTargetLearner) confirmedSpeedRows(ctx context.Context, k runtimeEnhancementLearningKey, e runtimeEnhancementTargetLearningEntry, now int64) []speedPriorRow {
	scope, ok := speedScope(k)
	if !ok || !e.nativeAuthenticated || k.Target.Protocol == routing.TargetTCP && (!e.transferAuthenticated || e.transfer == nil || e.transfer.IdentityChangedBy != nil || e.transfer.DialStoppedAtUnixMS != 0 || e.transfer.Decision.TrialStoppedBy != nil || e.transfer.Decision.CohortInvalidatedBy != nil || e.transfer.Decision.PathInvalidatedBy != nil) || !scopedComparisonWriteCurrent(e) ||
		scopedTransferChainWithdrawn(e) || !scopedTransferNativeChainCustodyCurrentWithContext(ctx, e) ||
		!scopedTransferControlEnabled(p.collection.private.store, k.Scope.ProfileID, k.Target) {
		return nil
	}
	if e.trial != nil && e.trial.private.suspended.Load() && e.transfer.Decision.RetiredAtUnixMS == 0 {
		return nil
	}
	var groups runtimeTransferComparedSamples
	comparison := scopedEntryComparison(e, k, now, &groups)
	// A shared download burst is useful for the live comparison, but is
	// not three independent confirmations for reuse on other connections.
	if comparison == nil || groups.concurrent || len(e.candidates) != len(e.paths) {
		return nil
	}
	cohort := sealedSpeedPriorCohort(groups)
	if cohort == "" || cohort == e.speedCohort {
		return nil
	}
	a, b := slices.Index(e.paths, comparison.Baseline), slices.Index(e.paths, comparison.Candidate)
	if a < 0 || b < 0 {
		return nil
	}
	base, ok := speedSampleSide(k, scope, e.candidates[a], groups.baseline, e, now)
	if !ok {
		return nil
	}
	candidate, ok := speedSampleSide(k, scope, e.candidates[b], groups.candidate, e, now)
	if !ok {
		return nil
	}
	policy := p.collection.private.planning.Behavior
	// A retained original is only a winner when the opposite comparison
	// independently satisfies the same strict lower-vs-upper test and Rank.
	if routing.TransferRateDecisive(base.row.lower, candidate.row.upper, policy, comparison.RequestedDestinationRelation) {
		base, candidate = candidate, base
		comparison.Baseline, comparison.Candidate = base.path, candidate.path
		comparison.BaselineSamples, comparison.CandidateSamples = base.row.samples, candidate.row.samples
		comparison.BaselineUpperBPS, comparison.CandidateLowerBPS = base.row.upper, candidate.row.lower
	}
	if !routing.TransferRateDecisive(candidate.row.lower, base.row.upper, policy, comparison.RequestedDestinationRelation) {
		return nil
	}
	ranker, err := p.candidateRanker(e.candidates, false)
	if err != nil {
		return nil
	}
	input := routing.ScopedNativeRankInput{Network: p.network, NowUnixMS: now, ValidUntilUnixMS: comparison.ValidUntilUnixMS, MatchKey: comparison.MatchKey, TransferComparison: comparison}
	evidence, err := runtimeEnhancementTargetEvidenceAt(e.snapshot, now)
	if err != nil {
		return nil
	}
	health := runtimeEnhancementTargetRankHealth(routing.PathHealthSnapshot{ContextID: p.network.OpaqueID}, evidence, k.Target, now)
	for _, h := range health.Paths {
		i := slices.Index(e.paths, h.Path)
		if i < 0 {
			return nil
		}
		h.Path = routing.BoundPathRef{}
		input.Health = append(input.Health, routing.ScopedNativeRankHealth{Identity: e.candidates[i].Identity, Health: h})
	}
	input.HealthObservedAtUnixMS = e.snapshot.ObservedAtUnixMS
	ranked, err := ranker.Rank(input)
	if err != nil || ranked.Plan.ReasonCode != routing.RoutePlanReasonTargetTransfer || ranked.Plan.Primary != candidate.path {
		return nil
	}
	until := comparison.ObservedAtUnixMS + speedPriorLifetimeMS
	candidate.row.won = true
	target := speedPriorTargetHash(k.Target)
	var result []speedPriorRow
	for tier, bkey := range base.keys {
		ckey, ok := candidate.keys[tier]
		if !ok {
			continue
		}
		if tier != routing.SpeedPriorPrefix && tier != routing.SpeedPriorExit && ckey != bkey {
			continue
		}
		expires := until
		if tier == routing.SpeedPriorCNAME {
			expires = min(until, base.cnameUntil, candidate.cnameUntil)
		}
		if expires <= now {
			continue
		}
		for _, side := range [...]speedPriorSampleSide{base, candidate} {
			r := side.row
			r.speedPriorLookup = side.keys[tier]
			r.grant, r.target, r.cohort = k.Scope.RecordSHA256, target, cohort
			r.observed, r.expires, r.used = comparison.ObservedAtUnixMS, expires, comparison.ObservedAtUnixMS
			result = append(result, r)
		}
	}
	return result
}

func (p *runtimeEnhancementTargetLearner) persistConfirmedSpeedPriors(writer *learningWriter, v *runtimeEnhancementTargetLearningView, changed map[runtimeEnhancementLearningKey]struct{}) (bool, error) {
	if p.core == nil || !validConfigurationRevision(p.network.StableUnderlaySHA256) || len(changed) == 0 {
		return false, nil
	}
	ctx := writer.ctx
	store := p.collection.private.store
	now := p.clock().UnixMilli()
	var result []speedPriorRow
	leases := make(map[runtimeEnhancementLearningKey]*RuntimeEnhancementExecutionLease)
	for k := range changed {
		e := v.entries[k]
		if e.transfer == nil && e.udpTransfer == nil || len(e.speedSamples) < 2*defaultTransferSamplesPerPath {
			continue
		}
		var lease *RuntimeEnhancementExecutionLease
		for l, scope := range p.keys {
			if scope == k.Scope {
				lease = l
				break
			}
		}
		if lease == nil || !lease.ObservationCurrentWithContext(ctx) {
			continue
		}
		original := -1
		if e.udpTransfer != nil {
			original = slices.IndexFunc(e.candidates, func(c routing.ScopedNativeRankCandidate) bool { return c.Identity == e.udpTransfer.Original })
		} else {
			original = slices.Index(e.paths, e.transfer.Decision.Binding.OriginalPath)
		}
		if original < 0 || !speedBranches(RuntimeEnhancementTargetQuery{Candidates: e.candidates, OriginalCandidateIdentity: e.candidates[original].Identity}, lease.private.binding.Permissions) {
			continue
		}
		rows := p.confirmedSpeedRows(ctx, k, e, now)
		if len(rows) == 0 {
			continue
		}
		e.speedCohort = rows[0].cohort
		v.entries[k] = e
		leases[k] = lease
		result = append(result, rows...)
	}
	if len(result) == 0 {
		return false, nil
	}
	if err := writer.lock(store); err != nil {
		return false, err
	}
	defer store.mu.Unlock()
	if ctx.Err() != nil || store.lifecycle != stateLifecycleOpen || store.durabilityUncertain || store.coreState != p.core || store.state.EnhancementGrants == nil {
		return false, ErrRuntimeEnhancementTargetLearning
	}
	// A control mutation can win the gap between receipt validation and this
	// lock. Join every contribution to the still-committed source record.
	for i, row := range result {
		expiry, ok := store.committedPriorExpiry(row.profile, row.grant, row.lineage, row.revision, row.expires, now)
		if !ok {
			return false, ErrRuntimeEnhancementTargetLearning
		}
		result[i].expires = expiry
	}
	current := func() bool {
		at := p.clock().UnixMilli()
		if ctx.Err() != nil || at < now {
			return false
		}
		for key, lease := range leases {
			entry := v.entries[key]
			if !lease.ObservationCurrentWithContext(ctx) || !scopedComparisonWriteCurrent(entry) ||
				scopedTransferChainWithdrawn(entry) || !scopedTransferNativeChainCustodyCurrentWithContext(ctx, entry) ||
				!scopedTransferControlEnabled(store, key.Scope.ProfileID, key.Target) {
				return false
			}
			if comparison := scopedEntryComparison(entry, key, at); comparison == nil {
				return false
			}
		}
		return ctx.Err() == nil
	}
	return true, p.core.writeSpeedPriors(result, p.clock, current)
}

// Caller holds the state writer. Training is not a new authorization or a
// renewal. Join both kinds of priors to the same still-installed source.
func (store *stateStore) committedPriorExpiry(profile, grant, lineage, revision string, expiry, now int64) (int64, bool) {
	if store.state.EnhancementGrants != nil {
		for _, slot := range store.state.EnhancementGrants.Slots {
			if slot.State != model.EnhancementGrantActive || slot.Record == nil || slot.Record.IdentitySHA256 != grant || slot.ProfileID != profile {
				continue
			}
			anchor, ok := store.enhancementGrantCommitted[slot.Record.ID]
			if !ok || anchor.RecordSHA256 != grant || anchor.Lineage != lineage || anchor.ConfigurationRevision != revision {
				break
			}
			if limit := slot.Record.ExpiresAtUnixMS; limit > 0 {
				expiry = min(expiry, limit)
			}
			return expiry, expiry > now
		}
	}
	return 0, false
}
