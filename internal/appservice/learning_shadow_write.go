package appservice

import (
	"context"
	"database/sql"
	"time"

	"github.com/seanbao/netpilot/internal/routing"
)

// Only ingest owns the live witnesses. Freeze their scalar projections once
// the production ACK is irrevocable. The worker receives no cursor, transfer
// capability or operation that can publish or withdraw a live learning view.
type openingUpdate struct {
	key  runtimeEnhancementLearningKey
	row  *openingPrior
	seed *openingRecovery
}

func (p *runtimeEnhancementTargetLearner) recordOpenings(ctx context.Context, live *runtimeEnhancementTargetLearningView,
	events map[runtimeEnhancementLearningKey]map[routing.TargetObservation]bool, sources map[runtimeEnhancementLearningKey]RuntimeEnhancementTargetQuery) {
	if p.core == nil || len(sources) == 0 || ctx.Err() != nil {
		return
	}
	before := p.core.interactions.Load()
	now := p.clock().UnixMilli()
	if before == nil || before.openingLatest > now {
		return
	}
	var batch []openingUpdate
	for k, q := range sources {
		e, ok := live.entries[k]
		if !ok || k.Target.Protocol != routing.TargetTCP || e.openingRevision == nil {
			continue
		}
		pending := e.openingRevision.seed.Swap(nil)
		if !e.nativeAuthenticated ||
			len(e.candidates) != len(e.paths) || !sameEnhancementLearningCandidates(e.candidates, q.Candidates) ||
			!scopedComparisonWriteCurrent(e) || scopedTransferChainWithdrawn(e) || !p.passiveRuleContextKnown(k) {
			continue
		}
		if len(events[k]) != 0 && len(p.shadowReviews) != 0 {
			if a, ok := p.interactionLookup(k, q, now, false); ok {
				p.reviewOpening(a.key, before.exact[a.key], k, live, now)
			}
		}
		if len(before.openings) == 0 && e.lastTLSHelloRace == nil && pending == nil {
			continue
		}
		var lease *RuntimeEnhancementExecutionLease
		for l, scope := range p.keys {
			if scope == k.Scope {
				lease = l
				break
			}
		}
		if !p.mayObserveOpening(lease, k, q) || lease.private.observationRetired.Load() {
			continue
		}
		batch = p.core.stageOpeningEvidence(ctx, k, q, e, events[k], before, pending, openingLookup(k, q, now), now, batch)
	}
	if len(batch) != 0 {
		p.submitOpenings(live, before, batch, true)
	}
}

func (p *runtimeEnhancementTargetLearner) submitOpenings(live *runtimeEnhancementTargetLearningView, before *interactionView, batch []openingUpdate, async bool) {
	start := time.Now()
	shadowCounts.writeAttempts.Add(1)
	if !p.core.history.openingWriter.TryLock() {
		openingWorkerBusy.finish(start, batch)
		return
	}
	write := func() {
		defer p.core.history.openingWriter.Unlock()
		p.commitOpenings(live, before, batch).finish(start, batch)
	}
	if async {
		go write()
	} else {
		write()
	}
}

// Validate only the targets touched by this atomic batch. The caller holds
// the state lock. Every publication, including withdrawals, must still match
// the originating revision and the current clear and permission barriers.
func (p *runtimeEnhancementTargetLearner) openingCurrent(s *stateStore, live *runtimeEnhancementTargetLearningView, batch []openingUpdate, rows []*openingPrior) openingResult {
	if s.coreState != p.core || s.ensureWritableLocked() != nil || s.scopedEnhancementLearning != p.cache {
		return openingIneligible
	}
	cur := p.cache.view.Load()
	if cur == nil || live == nil || cur.observedAt < live.observedAt {
		return openingViewChanged
	}
	now := p.clock().UnixMilli()
	for i, u := range batch {
		k, r := u.key, u.row
		e, ok := cur.entries[k]
		if !ok || e.openingRevision == nil || e.openingRevision != live.entries[k].openingRevision {
			return openingViewChanged
		}
		start := r.first
		if r.winner == "" {
			start = r.observed
		}
		if r.observed > now || r.winner != "" && p.core.openingCutoff(r.key) >= r.first || !e.nativeAuthenticated || !scopedComparisonWriteCurrent(e) || scopedTransferChainWithdrawn(e) ||
			!cur.allowsIssued(k, start) || runtimeEnhancementTargetCleared(cur, k, start) || !scopedTransferControlEnabled(s, k.Scope.ProfileID, k.Target) {
			return openingIneligible
		}
		if r.winner == "" {
			rows[i] = r
			continue
		}
		expiry, ok := s.committedPriorExpiry(k.Scope.ProfileID, k.Scope.RecordSHA256, k.Scope.Lineage, k.Scope.ConfigurationRevision, r.expires, now)
		if !ok || r.profile != k.Scope.ProfileID || r.grant != k.Scope.RecordSHA256 || r.target != speedPriorTargetHash(k.Target) ||
			expiry <= r.observed || rows[i] != nil && rows[i].expires != expiry {
			return openingIneligible
		}
		if rows[i] == nil {
			copy := *r
			copy.expires = expiry
			rows[i] = &copy
		}
	}
	return openingOK
}

func (p *runtimeEnhancementTargetLearner) commitOpenings(live *runtimeEnhancementTargetLearningView, before *interactionView, batch []openingUpdate) openingResult {
	s := p.collection.private.store
	db := p.core.history.db
	if db.Stats().InUse != 0 {
		return openingConnectionBusy
	}
	if !s.mu.TryLock() {
		return openingStateBusy
	}
	rows := make([]*openingPrior, len(batch))
	result := p.openingCurrent(s, live, batch, rows)
	base := p.core.interactions.Load()
	s.mu.Unlock()
	if result != openingOK {
		return result
	}
	// A separate target's paired history may have changed. Rebase the
	// clone only if every affected opening still has its original value.
	if base == nil || before == nil {
		return openingBaseChanged
	}
	if base != before {
		for _, u := range batch {
			if base.openings[u.row.key] != before.openings[u.row.key] {
				return openingBaseChanged
			}
		}
	}

	// Pin the one initialized connection. Cancelling a BeginTx context
	// can discard it along with its PRAGMAs. Bound acquisition instead,
	// disable SQLite lock waits for this borrower only and explicitly
	// roll back a slow batch before publication.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	conn, err := db.Conn(ctx)
	if err != nil {
		return openingConnectionBusy
	}
	defer conn.Close()
	if _, err = conn.ExecContext(context.Background(), "PRAGMA busy_timeout = 0"); err != nil {
		return openingFailed
	}
	defer conn.ExecContext(context.Background(), runtimeHistoryBusyTimeout)
	tx, err := conn.BeginTx(context.Background(), &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return openingFailed
	}
	defer tx.Rollback()
	// A shadow DML also advances total_changes(). Preserve the fast path
	// only if the exact evidence image was verified in this transaction.
	image := p.core.evidence.Load()
	verified := image.verifiedKeys(tx) != nil
	changes := interactionChanges{before: base}
	if err = changes.applyOpenings(tx, rows); err != nil {
		return openingFailed
	}
	if changes.next == nil {
		return openingNoop
	}
	var refreshed targetEvidenceImage
	if verified {
		refreshed = *image
		refreshed.inventory.seal(tx, false)
	}
	if ctx.Err() != nil {
		return openingBudget
	}
	if !s.mu.TryLock() {
		return openingStateBusy
	}
	defer s.mu.Unlock()
	if p.core.interactions.Load() != base {
		return openingBaseChanged
	}
	if result = p.openingCurrent(s, live, batch, rows); result != openingOK {
		return result
	}
	if ctx.Err() != nil {
		return openingBudget
	}
	if err = tx.Commit(); err != nil {
		return openingFailed
	}
	if verified {
		p.core.evidence.CompareAndSwap(image, &refreshed)
	}
	p.core.publishInteractions(changes)
	return openingOK
}
