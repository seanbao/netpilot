package appservice

import (
	"hash/maphash"

	"github.com/seanbao/netpilot/internal/routing"
)

// A baseline can pace a speculative request and locate independent
// delivery proofs. It cannot choose a route by itself. Publication is part of the same
// immutable transaction as its original terminal receipts. No new ledger,
// native handle, durable identifier or learned DNS answer is created.
type trialScope struct {
	key              runtimeEnhancementLearningKey
	original, family string
}

func trialScopeFor(k runtimeEnhancementLearningKey, q RuntimeEnhancementTargetQuery) trialScope {
	k.Target.Value = "" // Retain rule, port, address family, protocol and all epochs.
	return trialScope{k, q.OriginalCandidateIdentity, q.SpeedDestination.Family}
}

type trialPath struct {
	scope trialScope
	path  routing.ScopedNativeRankCandidate
}

const trialPeers = 8

// A bounded set of buckets with room for one full approved window even
// if every candidate hashes to the same slot. Never substitute a neighbouring
// path on collision. Only the writing transaction clones a touched bucket.
type trialBaseline [32]*trialBucket
type trialBucket [routing.MaxRoutePlanCandidates]*trialHistory

func (b *trialBaseline) lookup(k trialPath) *trialHistory {
	bucket := b[k.index()]
	if bucket != nil {
		for _, h := range bucket {
			if h != nil && h.key == k {
				return h
			}
		}
	}
	return nil
}

func (b *trialBaseline) add(k trialPath, sample trialDelivery) {
	slot := &b[k.index()]
	var bucket trialBucket
	if *slot != nil {
		bucket = **slot
	}
	index := len(bucket) - 1
	for i, h := range bucket {
		if h == nil || h.key == k {
			index = i
			break
		}
	}
	h := bucket[index].add(k, sample)
	if h == bucket[index] {
		return
	}
	copy(bucket[1:index+1], bucket[:index])
	bucket[0] = h
	*slot = &bucket
}

type trialHistory struct {
	key     trialPath
	n       int
	samples [trialPeers]trialDelivery
}

type trialDelivery struct {
	target, attempt string
	end, until      int64
	first, whole    uint32
}

// Index only the most recent qualified close per target and exit. An
// overlapping batch for a single service cannot supply independent votes.
func (h *trialHistory) add(key trialPath, s trialDelivery) *trialHistory {
	if h == nil || h.key != key {
		return &trialHistory{key: key, n: 1, samples: [trialPeers]trialDelivery{s}}
	}
	var i int
	for i < h.n && h.samples[i].target != s.target {
		i++
	}
	if i < h.n && h.samples[i].end >= s.end {
		return h
	}
	next := *h
	if i == h.n {
		if h.n < trialPeers {
			next.n++
		} else {
			i = 0
			for j := 1; j < h.n; j++ {
				if h.samples[j].end < h.samples[i].end {
					i = j
				}
			}
			if h.samples[i].end >= s.end {
				return h
			}
		}
	}
	next.samples[i] = s
	return &next
}

func (p trialPath) index() uint64 {
	return maphash.Comparable(openingSeed, p) % uint64(len(trialBaseline{}))
}

func (v *runtimeEnhancementTargetLearningView) indexDeliveries(previous *runtimeEnhancementTargetLearningView, queries map[runtimeEnhancementLearningKey]RuntimeEnhancementTargetQuery, events map[runtimeEnhancementLearningKey]map[routing.TargetObservation]bool, now int64) {
	var old *trialBaseline
	if previous != nil && now >= previous.observedAt {
		old = previous.baseline
	}
	v.baseline = old
	for k, q := range queries {
		if k.Target.Protocol != routing.TargetTCP || len(q.Candidates) < 2 {
			continue
		}
		e, exists := v.entries[k]
		if !exists {
			continue
		}
		if e.burstCosts != nil || len(e.responseStarts) >= 2*shortExplorationSamples {
			e.burstCosts = e.compareBursts(now)
			v.entries[k] = e
		}
		if !trialShadow && (e.recentWork.until != 0 || len(e.responseStarts) >= 2*shortExplorationSamples) {
			e.recentWork = e.deliveryRun(q, now)
			v.entries[k] = e
		}
		if !trialShadow && (e.recentDelivery != nil || e.shortOffer != nil && e.shortOffer.firstMeasurement) {
			e.recentDelivery = e.firstDelivery(k, q, now, events[k], previous)
			v.entries[k] = e
		}
		if len(events[k]) == 0 || !e.nativeAuthenticated || e.completedPassive == nil || !scopedComparisonWriteCurrent(e) || scopedTransferChainWithdrawn(e) {
			continue
		}
		for i := range e.completedPassive.responseStarts {
			r := &e.completedPassive.responseStarts[i]
			if !r.completedInteraction(q, now) {
				continue
			}
			idx := e.candidateIndex(r.CandidateIdentity)
			if idx < 0 || idx >= len(e.paths) || r.StartedAtUnixMS < e.responseCut(r.CandidateIdentity) {
				continue
			}
			until := min(r.ValidUntilUnixMS, r.interactionEnd+responseComparisonTTLMS)
			if q.Target.DNSValidUntilUnixMS > 0 {
				until = min(until, q.Target.DNSValidUntilUnixMS)
			}
			if until <= now {
				continue
			}
			for event := range events[k] {
				if !r.deliveredBy(&event, now) || event.ObservedAtUnixMS > r.interactionEnd ||
					!qualifiedInteraction(e.completedPassive.snapshot, e.paths[idx], *r, now) {
					continue
				}
				key := trialPath{trialScopeFor(k, q), e.candidates[idx]}
				s := trialDelivery{k.Target.Value, r.AttemptID, r.interactionEnd, min(until, event.ValidUntilUnixMS), r.ElapsedMS, max(r.ElapsedMS, uint32(r.interactionEnd-r.StartedAtUnixMS))}
				if v.baseline == old {
					v.baseline = new(trialBaseline)
					if old != nil {
						*v.baseline = *old
					}
				}
				v.baseline.add(key, s)
				break
			}
		}
	}
}

// Read time bounds, not a pooled mean. A new observation can only broaden
// the interval. A missing, evicted, cleared or changed path has no vote.
type trialRange struct {
	count     int
	low, high uint32
}

func (r *trialRange) include(first, whole uint32) {
	if first == 0 || whole < first {
		return
	}
	if r.count == 0 || first < r.low {
		r.low = first
	}
	r.high = max(r.high, whole)
	r.count++
}

func (v *runtimeEnhancementTargetLearningView) bounds(key trialPath, target string, now int64, chain RuntimeEnhancementTargetNativeChainMetadata) (result trialRange) {
	return v.deliveryProfile(key, target, now, chain).trialRange
}

func (v *runtimeEnhancementTargetLearningView) deliveryProfile(key trialPath, target string, now int64, chain RuntimeEnhancementTargetNativeChainMetadata) (result deliveryProfile) {
	if v == nil || v.baseline == nil {
		return
	}
	group := v.baseline.lookup(key)
	if group == nil {
		return
	}
	k := key.scope.key
	for i := 0; i < group.n; i++ {
		s := group.samples[i]
		if !s.otherLiveTarget(target, now) {
			continue
		}
		k.Target.Value = s.target
		e := v.entries[k]
		if !e.currentTrialEvidence() {
			continue
		}
		for j := range e.completedPassive.responseStarts {
			r := &e.completedPassive.responseStarts[j]
			if r.AttemptID == s.attempt && r.CandidateIdentity == key.path.Identity && r.interactionEnd == s.end &&
				r.ValidUntilUnixMS > now && r.StartedAtUnixMS >= e.responseCut(r.CandidateIdentity) &&
				sameScopedSelectionChainMetadata(r.chain.metadata, chain) {
				result.includeDelivery(s, now)
				break
			}
		}
	}
	return
}

func (s *trialDelivery) otherLiveTarget(target string, now int64) bool {
	return s.target != target && s.end <= now && s.until > now
}

func (e *runtimeEnhancementTargetLearningEntry) currentTrialEvidence() bool {
	return e.nativeAuthenticated && e.completedPassive != nil && scopedComparisonWriteCurrent(*e) && !scopedTransferChainWithdrawn(*e)
}

// A faster connection may be reported last. By then the newest close for
// every peer can already belong to the next wave. Use the index only to
// locate distinct live peers. Revalidate original exchanges in the actual
// interval against the bounded, already published transport evidence.
// Only the learner needs this answer. It cannot change a speed or a rank.
func (v *runtimeEnhancementTargetLearningView) concurrentOriginals(key trialPath, target string, now int64, chain RuntimeEnhancementTargetNativeChainMetadata, start, end int64) int {
	if v == nil || v.baseline == nil || start <= 0 || end <= start || end > now || key.path.Identity != key.scope.original {
		return 0
	}
	group := v.baseline.lookup(key)
	if group == nil {
		return 0
	}
	count := 0
	k := key.scope.key
	for i := 0; i < group.n; i++ {
		s := group.samples[i]
		if !s.otherLiveTarget(target, now) || s.end <= start {
			continue
		}
		k.Target.Value = s.target
		e := v.entries[k]
		if !e.currentTrialEvidence() {
			continue
		}
		idx := e.candidateIndex(key.path.Identity)
		if idx < 0 || idx >= len(e.paths) || e.candidates[idx] != key.path {
			continue
		}
		cut := e.responseCut(key.path.Identity)
		for j := range e.completedPassive.responseStarts {
			r := &e.completedPassive.responseStarts[j]
			if r.explored || r.CandidateIdentity != key.path.Identity || r.StartedAtUnixMS < cut ||
				r.StartedAtUnixMS >= end || r.interactionEnd <= start || r.interactionEnd+responseComparisonTTLMS <= now ||
				r.interactionDNSUntil != 0 && r.interactionDNSUntil <= now ||
				!r.completedFor(key.scope.original, key.scope.family, now) ||
				!sameScopedSelectionChainMetadata(r.chain.metadata, chain) ||
				!qualifiedInteraction(e.completedPassive.snapshot, e.paths[idx], *r, now) {
				continue
			}
			count++
			break
		}
	}
	return count
}

func (r *runtimeScopedResponseStart) completedInteraction(q RuntimeEnhancementTargetQuery, now int64) bool {
	return r.completedFor(q.OriginalCandidateIdentity, q.SpeedDestination.Family, now)
}

func (r *runtimeScopedResponseStart) completedFor(original, family string, now int64) bool {
	return r.interactionEnd > 0 && r.interactionEnd <= now && r.interactionEnd >= r.ObservedAtUnixMS &&
		r.interactionEnd-r.StartedAtUnixMS <= 30000 && r.startedFor(original, family, now)
}

func (r *runtimeScopedResponseStart) interactionStart(q RuntimeEnhancementTargetQuery, now int64) bool {
	return r.startedFor(q.OriginalCandidateIdentity, q.SpeedDestination.Family, now)
}

func (r *runtimeScopedResponseStart) startedFor(original, family string, now int64) bool {
	return r.StartedAtUnixMS > 0 && r.StartedAtUnixMS <= r.ObservedAtUnixMS && r.ObservedAtUnixMS <= now &&
		r.ElapsedMS > 0 && r.ElapsedMS <= 30000 && r.ValidUntilUnixMS > now && r.AttemptID != "" &&
		r.interactionOriginal == original && r.interactionFamily == family &&
		r.postHelloClosed == 0 && r.PayloadMS == 0 && r.InitialDataMS == 0
}
