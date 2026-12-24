package appservice

import "maps"

// A missing SQLite writer must not make a known bad opening usable in this
// process. Store only opaque key hashes and cutoffs, outside the executable
// indexes. This is written by the serialized ingest lane and read lock-free.
type openingVetoes map[string]int64

func (db *sqliteCoreStateStore) openingCutoff(id string) int64 {
	if db != nil {
		if blocked := db.openingVetoes.Load(); blocked != nil {
			return (*blocked)[id]
		}
	}
	return 0
}

// Keep only active cutoffs. The table itself is capped at openingLimit.
// On a full rotation retire the oldest cutoff, never an unrelated live row.
func (db *sqliteCoreStateStore) rememberOpeningVeto(id string, at int64) {
	for {
		prev := db.openingVetoes.Load()
		var next openingVetoes
		if prev == nil {
			next = make(openingVetoes)
		} else {
			if (*prev)[id] >= at {
				return
			}
			next = maps.Clone(*prev)
			var oldest string
			for k, cutoff := range next {
				if at-cutoff >= interactionLifetimeMS {
					delete(next, k)
				} else if oldest == "" || cutoff < next[oldest] {
					oldest = k
				}
			}
			if len(next) >= openingLimit && next[id] == 0 {
				delete(next, oldest)
			}
		}
		next[id] = at
		if db.openingVetoes.CompareAndSwap(prev, &next) {
			return
		}
	}
}
