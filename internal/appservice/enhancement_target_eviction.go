package appservice

import (
	"crypto/sha256"
	"encoding/json"
	"slices"
	"sort"

	"github.com/seanbao/netpilot/internal/routing"
)

// The persisted high-water mark is deliberately global. In this process we
// also know *which* keys were evicted. An unrelated eviction must not invalidate
// every live socket, ranking ticket and delayed receipt in a busy cache.
// Keep only digests of the last bounded window. A restart, an older receipt,
// or a missing interval conservatively falls back to the persisted barrier.
type scopedEviction struct {
	key [sha256.Size]byte
	at  int64
}

type scopedEvictionWindow struct {
	floor int64
	rows  []scopedEviction
}

func (v *runtimeEnhancementTargetLearningView) allowsIssued(key runtimeEnhancementLearningKey, issued int64) bool {
	return v.allowsAfterEviction(key, issued, nil)
}

// Only Core's original, already-admitted flow can distinguish an in-flight
// first receipt from a replay with a different timestamp. A bare observation
// and a new admission never get this exception.
func (v *runtimeEnhancementTargetLearningView) allowsAfterEviction(key runtimeEnhancementLearningKey, issued int64, flow *runtimeScopedTransferFlow) bool {
	if issued > v.discardThrough {
		return true
	}
	w := v.evictions
	if issued <= w.floor || len(w.rows) == 0 || w.rows[len(w.rows)-1].at != v.discardThrough {
		return false
	}
	e, retained := v.entries[key]
	order := e.order
	if order == "" {
		b, err := json.Marshal(key)
		if err != nil {
			return false
		}
		order = string(b)
	}
	digest := sha256.Sum256([]byte(order))
	for i := len(w.rows) - 1; i >= 0; i-- {
		r := w.rows[i]
		if r.key == digest {
			// A genuinely new admission can precede its first published
			// receipt. A later eviction of another key must not revoke it.
			// The newest matching barrier still rejects all earlier or
			// same-tick incarnations, even when this key is present again.
			return issued > r.at && (retained || flow != nil && flow.key == key && flow.facts.StartedAtUnixMS == issued && !flow.retired.Load())
		}
	}
	return true
}

func (v *runtimeEnhancementTargetLearningView) recordEvictions(orders []string, now int64) {
	if len(orders) == 0 {
		return
	}
	w := v.evictions
	if len(w.rows) == 0 || w.rows[len(w.rows)-1].at != v.discardThrough {
		w = scopedEvictionWindow{floor: v.discardThrough}
	}
	keep := maxRuntimeEnhancementTargetPairs - len(orders)
	if keep < 0 || now < v.discardThrough {
		v.evictions = scopedEvictionWindow{}
		v.discardThrough = max(v.discardThrough, now)
		return
	}
	if overflow := len(w.rows) - keep; overflow > 0 {
		w.floor = w.rows[overflow-1].at
		w.rows = w.rows[overflow:]
	}
	// Never append through the backing array of a published view.
	rows := make([]scopedEviction, len(w.rows), len(w.rows)+len(orders))
	copy(rows, w.rows)
	for _, order := range orders {
		if order == "" { // Unknown key representation, fail closed.
			v.evictions = scopedEvictionWindow{}
			v.discardThrough = now
			return
		}
		rows = append(rows, scopedEviction{sha256.Sum256([]byte(order)), now})
	}
	v.evictions = scopedEvictionWindow{floor: w.floor, rows: rows}
	v.discardThrough = now
}

func pruneEnhancementLearningView(view *runtimeEnhancementTargetLearningView, now int64, admitted []scopedAdmission) (expired, evictions int64) {
	pairs := 0
	for key, entry := range view.entries {
		// Histories are immutable. A short-lived read projection must detach
		// them, whereas a successor view can reuse every still-current slice.
		expiredAdoption := slices.ContainsFunc(entry.recordedAdoptions(), func(v RuntimeEnhancementTargetTransferAdoption) bool {
			return !v.retainedAt(now)
		})
		expiredDatagram := slices.ContainsFunc(entry.datagramAttempts, func(v RuntimeEnhancementDatagramAttempt) bool {
			return !v.retainedAt(now)
		})
		if expiredAdoption || expiredDatagram {
			if expiredAdoption {
				live := scopedAdoptionsAt(entry.adoptions, now)
				if entry.rawAdoptions == nil {
					entry.adoptions = live
				} else {
					entry.intersectAdoptions(scopedAdoptionsAt(entry.rawAdoptions, now), live)
				}
			}
			if expiredDatagram {
				entry.datagramAttempts = scopedDatagramAttemptsAt(entry.datagramAttempts, now)
			}
			view.entries[key] = entry
		}
		raw := entry.recordedEvidence()
		alive := now < entry.udpTransfer.until() || len(entry.recordedAdoptions()) != 0 || len(entry.datagramAttempts) != 0 || entry.transfer != nil && now < entry.transfer.Decision.ValidUntilUnixMS+defaultTransferDecisionTTLMS
		if !alive && !slices.ContainsFunc(raw.Records, func(r routing.TargetEvidenceRecord) bool { return r.Summary.ValidUntilUnixMS > now }) {
			delete(view.entries, key)
			expired++
			continue
		}
		pairs += scopedEvidencePairCount(&raw)
	}
	if len(view.entries) <= maxRuntimeEnhancementTargetPairs && pairs <= maxRuntimeEnhancementTargetPairs {
		return
	}
	// A full burst can add 64 keys. Sort once on overflow rather than
	// walking the entire map once for every evicted target.
	fresh := make(map[string]bool, len(admitted))
	for _, r := range admitted {
		fresh[r.order] = true
	}
	type age struct {
		fresh bool
		key   *runtimeEnhancementLearningKey
		at    int64
		order string
	}
	ages := make([]age, 0, len(view.entries))
	for key, entry := range view.entries {
		ages = append(ages, age{fresh[entry.order], &key, entry.lastUsed, entry.order})
	}
	sort.Slice(ages, func(i, j int) bool {
		if ages[i].at != ages[j].at {
			return ages[i].at < ages[j].at
		}
		if ages[i].fresh != ages[j].fresh {
			return !ages[i].fresh
		}
		return ages[i].order < ages[j].order
	})
	var evicted []string
	for _, v := range ages {
		evicted = append(evicted, v.order)
		entry := view.entries[*v.key]
		raw := entry.recordedEvidence()
		pairs -= scopedEvidencePairCount(&raw)
		delete(view.entries, *v.key)
		if len(view.entries) <= maxRuntimeEnhancementTargetPairs && pairs <= maxRuntimeEnhancementTargetPairs {
			break
		}
	}
	view.recordEvictions(evicted, now)
	return expired, int64(len(evicted))
}
