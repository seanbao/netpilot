package appservice

import (
	"database/sql"
	"errors"
	"maps"
	"slices"
	"strings"
)

// One comparison per target and authority, both sides in the same row. Only
// hashes and bounded measurements cross a restart. No addresses, credentials,
// runtime branch handles, authorization or DNS answers are stored here.
const (
	interactionProfileLimit       = 2048
	interactionGlobalLimit        = 4096
	interactionLifetimeMS   int64 = 24 * 60 * 60 * 1000
	interactionColumns            = "key_hash,profile_id,source_grant,source_target,service_hash,alias_hash,alias_until_ms,winner,other,fast_p50,fast_upper,slow_lower,slow_p50,first_ms,observed_ms,expires_ms"
	interactionSchema             = `CREATE TABLE core_interaction_prior (
		key_hash TEXT PRIMARY KEY, profile_id TEXT NOT NULL,
		source_grant TEXT NOT NULL, source_target TEXT NOT NULL,
		service_hash TEXT NOT NULL, alias_hash TEXT NOT NULL, alias_until_ms INTEGER NOT NULL,
		winner TEXT NOT NULL, other TEXT NOT NULL,
		fast_p50 INTEGER NOT NULL, fast_upper INTEGER NOT NULL,
		slow_lower INTEGER NOT NULL, slow_p50 INTEGER NOT NULL,
		first_ms INTEGER NOT NULL, observed_ms INTEGER NOT NULL, expires_ms INTEGER NOT NULL,
		CHECK (first_ms > 0 AND first_ms < observed_ms AND observed_ms < expires_ms AND expires_ms <= first_ms + 86400000),
		CHECK (fast_p50 > 0 AND fast_p50 <= fast_upper AND fast_upper < slow_lower AND slow_lower <= slow_p50 AND slow_p50 <= 30000)
	) WITHOUT ROWID`
)

func createInteractionSchema(tx *sql.Tx) error {
	if _, err := tx.Exec(strings.Replace(interactionSchema, "CREATE TABLE ", "CREATE TABLE IF NOT EXISTS ", 1)); err != nil {
		return err
	}
	return validateInteractionSchema(tx)
}

func validateInteractionSchema(db sqliteQueryer) error {
	var sqlText string
	if err := db.QueryRow("SELECT sql FROM sqlite_master WHERE name='core_interaction_prior'").Scan(&sqlText); err != nil {
		return err
	}
	if !slices.Equal(strings.Fields(sqlText), strings.Fields(interactionSchema)) {
		return errors.New("core state: invalid interaction prior schema")
	}
	return nil
}

type interactionKeys struct {
	key, profile, grant, target, service, alias string
	aliasUntil                                  int64
}

type interactionRow struct {
	interactionKeys
	winner, other                                string
	fastMedian, fastUpper, slowLower, slowMedian uint32
	first, observed, expires                     int64
}

func (r *interactionRow) valid() bool {
	return r.profile != "" && validConfigurationRevision(r.key) && validConfigurationRevision(r.grant) && validConfigurationRevision(r.target) &&
		(r.service == "" || validConfigurationRevision(r.service)) &&
		(r.alias == "" && r.aliasUntil == 0 || validConfigurationRevision(r.alias) && r.aliasUntil > r.observed && r.aliasUntil <= r.expires) &&
		validConfigurationRevision(r.winner) && validConfigurationRevision(r.other) && r.winner != r.other &&
		r.first > 0 && r.first < r.observed && r.observed < r.expires && r.expires-r.first <= interactionLifetimeMS &&
		r.fastMedian > 0 && r.fastMedian <= r.fastUpper && r.fastUpper < r.slowLower && r.slowLower <= r.slowMedian && r.slowMedian <= 30_000
}

// Read-only after publication. A ticket holds only the exact row it used.
// An unrelated learning commit cannot invalidate an opening on another host.
type interactionView struct {
	openingLatest   int64
	openingProfiles map[string]int
	openings        map[string]*openingPrior
	exact           map[string]*interactionRow
	related         map[string][]*interactionRow
	profiles        map[string]int
	latest          int64
}

func (v *interactionView) has(profile string) bool {
	return v != nil && v.profiles[profile] != 0
}

func (v *interactionView) add(r *interactionRow) {
	v.exact[r.key] = r
	v.profiles[r.profile]++
	v.latest = max(v.latest, r.observed)
	for _, key := range []string{r.service, r.alias} {
		if key != "" {
			v.related[key] = append(v.related[key], r)
		}
	}
}

func (v *interactionView) dropExact(old *interactionRow) {
	delete(v.exact, old.key)
	v.profiles[old.profile]--
	if v.profiles[old.profile] == 0 {
		delete(v.profiles, old.profile)
	}
}

func (v *interactionView) remove(key string) {
	old := v.exact[key]
	if old == nil {
		return
	}
	v.dropExact(old)
	for _, bucket := range []string{old.service, old.alias} {
		if bucket == "" {
			continue
		}
		rows := slices.DeleteFunc(slices.Clone(v.related[bucket]), func(r *interactionRow) bool { return r == old })
		if len(rows) == 0 {
			delete(v.related, bucket)
		} else {
			v.related[bucket] = rows
		}
	}
}

func emptyInteractionView() *interactionView {
	return &interactionView{exact: make(map[string]*interactionRow), related: make(map[string][]*interactionRow), profiles: make(map[string]int)}
}

// Clock rollback is shared with the throughput store. Remove future rows
// from memory immediately, then from disk in the same scheduled purge.
// Caller holds priors.clockMu, never a database lock on a read.
func (s *sqliteCoreStateStore) dropFutureInteractions(now int64) {
	s.interactions.Store(s.interactions.Load().through(now))
}

func (v *interactionView) through(now int64) *interactionView {
	if v == nil || max(v.latest, v.openingLatest) <= now {
		return v
	}
	fresh := emptyInteractionView()
	for _, r := range v.openings {
		if r.observed <= now {
			fresh.addOpening(r)
		}
	}
	for _, r := range v.exact {
		if r.observed <= now {
			fresh.add(r)
		}
	}
	return fresh
}

func (s *sqliteCoreStateStore) publishInteractions(c interactionChanges) {
	s.priors.clockMu.Lock()
	defer s.priors.clockMu.Unlock()
	if s.interactions.Load() != c.before && s.priors.reset != nil {
		// A rollback can land while an unrelated transaction is committing.
		// Never restore the rows removed from its predecessor.
		s.interactions.Store(c.next.through(s.priors.reset.cutoff))
		return
	}
	s.priors.clock = max(s.priors.clock, c.next.latest, c.next.openingLatest)
	s.interactions.Store(c.next)
	shadowCounts.stored.Add(c.stored)
	shadowCounts.strengthened.Add(c.strengthened)
	shadowCounts.withdrawn.Add(c.withdrawn)
	funnel.historySaved.Add(c.exactSaved)
	funnel.historyWithdrawn.Add(c.exactWithdrawn)
}

func loadInteractionView(tx *sql.Tx) (*interactionView, error) {
	rows, err := tx.Query("SELECT "+interactionColumns+" FROM core_interaction_prior LIMIT ?", interactionGlobalLimit+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	v := emptyInteractionView()
	for rows.Next() {
		r := new(interactionRow)
		if err := rows.Scan(&r.key, &r.profile, &r.grant, &r.target, &r.service, &r.alias, &r.aliasUntil, &r.winner, &r.other,
			&r.fastMedian, &r.fastUpper, &r.slowLower, &r.slowMedian, &r.first, &r.observed, &r.expires); err != nil {
			return nil, err
		}
		if !r.valid() || len(v.exact) >= interactionGlobalLimit || v.profiles[r.profile] >= interactionProfileLimit {
			return nil, errors.New("core state: invalid interaction prior")
		}
		v.add(r)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return v, loadOpenings(tx, v)
}

// Share the passive qualification transaction, including clear and revoke.
// Stage only changed rows, with no SQL work or additional lock on a dial.
type interactionChanges struct {
	before, next                    *interactionView
	openingsCloned, exactCloned     bool
	stored, strengthened, withdrawn int64
	exactSaved, exactWithdrawn      int64
}

func (c *interactionChanges) mutable() *interactionView {
	if c.next == nil {
		if c.before == nil {
			c.next = emptyInteractionView()
		} else {
			next := *c.before
			c.next = &next
		}
	}
	if !c.exactCloned {
		if c.next.exact == nil {
			c.next.exact = make(map[string]*interactionRow)
			c.next.related = make(map[string][]*interactionRow)
			c.next.profiles = make(map[string]int)
		} else {
			c.next.exact = maps.Clone(c.next.exact)
			c.next.related = maps.Clone(c.next.related)
			c.next.profiles = maps.Clone(c.next.profiles)
			for key, rows := range c.next.related {
				c.next.related[key] = slices.Clip(rows)
			}
		}
		c.exactCloned = true
	}
	return c.next
}

func (c *interactionChanges) forget(tx *sql.Tx, where string, args ...any) error {
	rows, err := tx.Query("DELETE FROM core_interaction_prior WHERE "+where+" RETURNING key_hash", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	var removed []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		removed = append(removed, id)
	}
	if err := rows.Err(); err != nil || len(removed) == 0 {
		return err
	}
	// A profile clear can drop thousands of targets belonging to one
	// service. Copy the survivors once, not the entire shrinking bucket
	// for every removed row. Unaffected tickets keep their row pointers.
	v := c.mutable()
	if len(removed) <= 8 {
		for _, id := range removed {
			v.remove(id)
		}
		return nil
	}
	for _, id := range removed {
		if r := v.exact[id]; r != nil {
			v.dropExact(r)
		}
	}
	missing := func(r *interactionRow) bool { return v.exact[r.key] == nil }
	for key, bucket := range v.related {
		if slices.ContainsFunc(bucket, missing) {
			left := slices.DeleteFunc(slices.Clone(bucket), missing)
			if len(left) == 0 {
				delete(v.related, key)
			} else {
				v.related[key] = left
			}
		}
	}
	return nil
}

func (c *interactionChanges) apply(tx *sql.Tx, updates []interactionRow) error {
	if len(updates) == 0 {
		return nil
	}
	latest := int64(0)
	for i := range updates {
		r := &updates[i]
		// An adverse receipt withdraws the previous preference. It never
		// establishes its opposite or fabricates a latency.
		if r.winner == "" {
			view := c.next
			if view == nil {
				view = c.before
			}
			if view != nil {
				if old := view.exact[r.key]; old != nil && old.observed <= r.observed {
					c.exactWithdrawn++
				}
			}
			if err := c.forget(tx, "key_hash=? AND observed_ms<=?", r.key, r.observed); err != nil {
				return err
			}
			continue
		}
		if !r.valid() {
			return errors.New("invalid interaction comparison")
		}
		v := c.mutable()
		if old := v.exact[r.key]; old != nil && old.observed >= r.observed {
			continue
		}
		if _, err := tx.Exec("INSERT OR REPLACE INTO core_interaction_prior ("+interactionColumns+") VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
			r.key, r.profile, r.grant, r.target, r.service, r.alias, r.aliasUntil, r.winner, r.other,
			r.fastMedian, r.fastUpper, r.slowLower, r.slowMedian, r.first, r.observed, r.expires); err != nil {
			return err
		}
		v.remove(r.key)
		v.add(r)
		c.exactSaved++
		latest = max(latest, r.observed)
	}
	if latest == 0 {
		return nil
	}
	if err := c.forget(tx, "expires_ms<=?", latest); err != nil {
		return err
	}
	const byAge = " ORDER BY observed_ms ASC,key_hash ASC LIMIT ?)"
	for id, count := range c.next.profiles {
		if count > interactionProfileLimit {
			if err := c.forget(tx, "key_hash IN (SELECT key_hash FROM core_interaction_prior WHERE profile_id=?"+byAge, id, count-interactionProfileLimit); err != nil {
				return err
			}
		}
	}
	if n := len(c.next.exact); n > interactionGlobalLimit {
		return c.forget(tx, "key_hash IN (SELECT key_hash FROM core_interaction_prior"+byAge, n-interactionGlobalLimit)
	}
	return nil
}
