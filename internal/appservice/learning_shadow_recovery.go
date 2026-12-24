package appservice

import (
	"context"
	"sync/atomic"

	"github.com/seanbao/netpilot/internal/routing"
)

// A fresh pointer is a non-reusable, process-local target revision. Copy it
// through unrelated view publications, never through a disk restore or a
// clear. Equal millisecond timestamps and equal history lengths are not proof
// of equality. Only the serialized ingest lane stages evidence on a revision.
type openingRevision struct {
	seed atomic.Pointer[openingRecovery]
}

func (e *runtimeEnhancementTargetLearningEntry) advanceOpening(k runtimeEnhancementLearningKey) {
	if k.Target.Protocol != routing.TargetTCP {
		return
	}
	prev := e.openingRevision
	e.openingRevision = new(openingRevision)
	if prev != nil {
		if seed := prev.seed.Load(); seed != nil && seed.status.Load() != recoveryDone {
			e.openingRevision.seed.Store(seed)
		}
	}
}

const (
	recoveryStaged uint32 = iota
	recoveryNeeded
	recoveryDone
)

// One original, already-settled win per live target (at most two namespaces).
// These rows are never read by prediction. No timer, I/O retry, lease, DNS
// payload or native witness is retained. A new, independent close must first
// pass the usual eligibility and negative-evidence checks.
type openingRecovery struct {
	rows   [2]*openingPrior
	status atomic.Uint32
}

func (s *openingRecovery) lookup(id string, now int64) *openingPrior {
	if s == nil || s.status.Load() == recoveryDone {
		return nil
	}
	for _, r := range s.rows {
		if r != nil && r.key == id && r.observed <= now && now < r.expires && now-r.observed < responseComparisonTTLMS {
			return r
		}
	}
	return nil
}

func (s *openingRecovery) finish(committed bool) {
	if s == nil {
		return
	}
	if committed {
		if s.status.Swap(recoveryDone) == recoveryNeeded {
			shadowCounts.recoveryCommitted.Add(1)
		}
	} else if s.status.CompareAndSwap(recoveryStaged, recoveryNeeded) {
		shadowCounts.recoveryQueued.Add(1)
	}
}

// A neutral observation (for example a large response, or a socket which
// overlaps the first win) must neither strengthen nor discard pending proof.
// An explicit veto takes precedence even if the first write is still busy.
func (db *sqliteCoreStateStore) stageOpeningEvidence(ctx context.Context, k runtimeEnhancementLearningKey, q RuntimeEnhancementTargetQuery,
	e runtimeEnhancementTargetLearningEntry, events map[routing.TargetObservation]bool, before *interactionView,
	pending *openingRecovery, keys openingKeys, now int64, batch []openingUpdate) []openingUpdate {
	var staged *openingRecovery
	retain := false
	for i, id := range [2]string{keys.exact, keys.similar} {
		if id == "" {
			continue
		}
		base := before.openings[id]
		cutoff := db.openingCutoff(id)
		retract := base != nil && base.first <= cutoff
		if retract {
			base = nil
		}
		var seed *openingRecovery
		if base == nil || base.expires <= now {
			if saved := pending.lookup(id, now); saved != nil && saved.first > cutoff {
				base, seed, retain = saved, pending, true
			}
		}
		r := base.revise(&e, events, k, q, id, now, ctx)
		if r == nil || r.winner != "" && r.first <= cutoff {
			if retract {
				batch = append(batch, openingUpdate{key: k, row: &openingPrior{key: id, observed: cutoff}})
			}
			continue
		}
		if r.winner == "" {
			db.rememberOpeningVeto(id, r.observed)
			if seed != nil {
				seed.status.Store(recoveryDone)
			}
			seed = nil
		} else if seed != nil {
			if seed.status.Load() != recoveryNeeded {
				continue
			}
		} else if base == nil || base.expires <= now {
			if staged == nil {
				staged = new(openingRecovery)
			}
			staged.rows[i] = r
			seed = staged
		}
		batch = append(batch, openingUpdate{key: k, row: r, seed: seed})
	}
	if staged != nil {
		e.openingRevision.seed.Store(staged)
	} else if retain && pending.status.Load() != recoveryDone {
		e.openingRevision.seed.Store(pending)
	}
	return batch
}
