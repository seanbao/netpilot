package appservice

import (
	"database/sql"
	"errors"
	"maps"
	"slices"
	"strings"
)

// Isolated from both the decision cache and the 3+3 delivery comparisons.
// Neither a cancelled socket nor a similar network is an executable path.
const (
	openingLimit        = 2048
	openingProfileLimit = 1024
	openingColumns      = "key_hash,profile_id,source_grant,source_target,winner,first_ms,observed_ms,expires_ms,last_race_ms,races,deliveries,first_byte_ms,completion_ms,head_start_ms,peer_floor_ms"
	openingSchema       = `CREATE TABLE core_opening_prior (
        key_hash TEXT PRIMARY KEY, profile_id TEXT NOT NULL, source_grant TEXT NOT NULL,
        source_target TEXT NOT NULL, winner TEXT NOT NULL,
        first_ms INTEGER NOT NULL, observed_ms INTEGER NOT NULL, expires_ms INTEGER NOT NULL,
        last_race_ms INTEGER NOT NULL, races INTEGER NOT NULL, deliveries INTEGER NOT NULL,
        first_byte_ms INTEGER NOT NULL, completion_ms INTEGER NOT NULL,
        head_start_ms INTEGER NOT NULL, peer_floor_ms INTEGER NOT NULL,
        CHECK (first_ms > 0 AND last_race_ms >= first_ms AND observed_ms >= last_race_ms AND
               observed_ms < expires_ms AND expires_ms <= first_ms + 86400000),
        CHECK (races BETWEEN 1 AND 16 AND deliveries BETWEEN races AND 32),
        CHECK (first_byte_ms > 0 AND completion_ms >= first_byte_ms AND completion_ms <= 30000),
        CHECK (head_start_ms > 0 AND peer_floor_ms >= head_start_ms AND peer_floor_ms <= 6000)
    ) WITHOUT ROWID`
)

type openingPrior struct {
	key, profile, grant, target, winner                            string
	first, observed, expires, lastRace                             int64
	races, deliveries, firstByte, completion, headStart, peerFloor int64
}

func (r *openingPrior) valid() bool {
	return r.profile != "" && validConfigurationRevision(r.key) && validConfigurationRevision(r.grant) &&
		validConfigurationRevision(r.target) && validConfigurationRevision(r.winner) &&
		r.first > 0 && r.first <= r.lastRace && r.lastRace <= r.observed && r.observed < r.expires &&
		r.expires-r.first <= interactionLifetimeMS && r.races >= 1 && r.races <= 16 &&
		r.deliveries >= r.races && r.deliveries <= 32 && r.firstByte > 0 && r.completion >= r.firstByte &&
		r.completion <= 30000 && r.headStart > 0 && r.peerFloor >= r.headStart && r.peerFloor <= 6000
}

func createOpeningSchema(tx *sql.Tx) error {
	if _, err := tx.Exec(strings.Replace(openingSchema, "CREATE TABLE ", "CREATE TABLE IF NOT EXISTS ", 1)); err != nil {
		return err
	}
	return validateOpeningSchema(tx)
}

func validateOpeningSchema(db sqliteQueryer) error {
	var ddl string
	if err := db.QueryRow("SELECT sql FROM sqlite_master WHERE name='core_opening_prior'").Scan(&ddl); err != nil {
		return err
	}
	if !slices.Equal(strings.Fields(ddl), strings.Fields(openingSchema)) {
		return errors.New("core state: invalid opening prior schema")
	}
	return nil
}

func (v *interactionView) addOpening(r *openingPrior) {
	if v.openings == nil {
		v.openings = make(map[string]*openingPrior)
		v.openingProfiles = make(map[string]int)
	}
	if prior := v.openings[r.key]; prior == nil {
		v.openingProfiles[r.profile]++
	}
	v.openings[r.key] = r
	v.openingLatest = max(v.openingLatest, r.observed)
}

func loadOpenings(tx *sql.Tx, v *interactionView) error {
	rows, err := tx.Query("SELECT "+openingColumns+" FROM core_opening_prior LIMIT ?", openingLimit+1)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		r := new(openingPrior)
		if err := rows.Scan(&r.key, &r.profile, &r.grant, &r.target, &r.winner, &r.first, &r.observed, &r.expires, &r.lastRace, &r.races, &r.deliveries, &r.firstByte, &r.completion, &r.headStart, &r.peerFloor); err != nil {
			return err
		}
		if !r.valid() || len(v.openings) >= openingLimit || v.openingProfiles[r.profile] >= openingProfileLimit {
			return errors.New("core state: invalid opening prior")
		}
		v.addOpening(r)
	}
	return rows.Err()
}

// Shallow copy only the shadow index on shadow-only commits. Interactions
// and shadow rows are immutable between atomic publications.
func (c *interactionChanges) writableOpenings() *interactionView {
	if c.next == nil {
		if c.before == nil {
			c.next = emptyInteractionView()
		} else {
			next := *c.before
			c.next = &next
		}
	}
	if !c.openingsCloned {
		c.next.openings = maps.Clone(c.next.openings)
		c.next.openingProfiles = maps.Clone(c.next.openingProfiles)
		c.openingsCloned = true
	}
	return c.next
}

func (c *interactionChanges) forgetOpenings(tx *sql.Tx, where string, args ...any) error {
	rows, err := tx.Query("DELETE FROM core_opening_prior WHERE "+where+" RETURNING key_hash", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return err
		}
		v := c.writableOpenings()
		if old := v.openings[k]; old != nil {
			v.openingProfiles[old.profile]--
			if v.openingProfiles[old.profile] == 0 {
				delete(v.openingProfiles, old.profile)
			}
			delete(v.openings, k)
		}
	}
	return rows.Err()
}

func (c *interactionChanges) applyOpenings(tx *sql.Tx, updates []*openingPrior) error {
	// A withdrawal wins a timestamp tie in either order. Check against
	// the immutable view first so stale/duplicate batches publish nothing.
	veto := make(map[string]int64)
	for _, r := range updates {
		if r.winner == "" {
			veto[r.key] = max(veto[r.key], r.observed)
		}
	}
	var latest int64
	for _, r := range updates {
		var old *openingPrior
		v := c.next
		if v == nil {
			v = c.before
		}
		if v != nil {
			old = v.openings[r.key]
		}
		if r.winner == "" {
			if old != nil && old.observed <= r.observed {
				if err := c.forgetOpenings(tx, "key_hash=? AND observed_ms<=?", r.key, r.observed); err != nil {
					return err
				}
				c.withdrawn++
			}
			continue
		}
		if old != nil && old.observed >= r.observed || veto[r.key] >= r.observed {
			continue
		}
		if !r.valid() {
			return errors.New("invalid opening prior")
		}
		if _, err := tx.Exec("INSERT OR REPLACE INTO core_opening_prior ("+openingColumns+") VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
			r.key, r.profile, r.grant, r.target, r.winner, r.first, r.observed, r.expires, r.lastRace, r.races, r.deliveries, r.firstByte, r.completion, r.headStart, r.peerFloor); err != nil {
			return err
		}
		if old == nil || old.expires <= r.observed {
			c.stored++
		} else {
			c.strengthened++
		}
		c.writableOpenings().addOpening(r)
		latest = max(latest, r.observed)
	}
	if latest == 0 {
		return nil
	}
	if err := c.forgetOpenings(tx, "expires_ms<=?", latest); err != nil {
		return err
	}
	if len(c.next.openings) <= openingProfileLimit {
		return nil
	}
	const tail = " ORDER BY observed_ms ASC,key_hash ASC LIMIT ?)"
	for id, n := range c.next.openingProfiles {
		if n > openingProfileLimit {
			if err := c.forgetOpenings(tx, "key_hash IN (SELECT key_hash FROM core_opening_prior WHERE profile_id=?"+tail, id, n-openingProfileLimit); err != nil {
				return err
			}
		}
	}
	if n := len(c.next.openings); n > openingLimit {
		return c.forgetOpenings(tx, "key_hash IN (SELECT key_hash FROM core_opening_prior"+tail, n-openingLimit)
	}
	return nil
}
