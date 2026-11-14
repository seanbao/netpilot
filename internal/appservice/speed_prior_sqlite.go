package appservice

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

const (
	speedPriorProfileLimit        = 512
	speedPriorGlobalLimit         = 4096
	speedPriorUseFlushDelay       = 15 * time.Second
	speedPriorLifetimeMS    int64 = 86_400_000
	speedPriorPK                  = "profile_id, lineage, config_revision, network_scope, protocol, tier, key_hash, path_identity, source_grant, source_target, cohort_id"
	speedPriorColumns             = speedPriorPK + ", lower_bps, upper_bps, sample_count, won, observed_ms, expires_ms, last_used_ms"
)

var speedPriorSchema = []struct{ name, ddl string }{
	{"core_speed_prior", `CREATE TABLE core_speed_prior (
		profile_id TEXT NOT NULL, lineage TEXT NOT NULL, config_revision TEXT NOT NULL,
		network_scope TEXT NOT NULL, protocol TEXT NOT NULL CHECK (protocol IN ('tcp', 'udp')),
		tier TEXT NOT NULL CHECK (tier IN ('target', 'cname', 'registrable', 'prefix', 'exit')),
		key_hash TEXT NOT NULL, path_identity TEXT NOT NULL, source_grant TEXT NOT NULL,
		source_target TEXT NOT NULL, cohort_id TEXT NOT NULL,
		lower_bps INTEGER NOT NULL CHECK (lower_bps > 0),
		upper_bps INTEGER NOT NULL CHECK (upper_bps >= lower_bps),
		sample_count INTEGER NOT NULL CHECK (sample_count >= 3),
		won INTEGER NOT NULL CHECK (won IN (0, 1)), observed_ms INTEGER NOT NULL,
		expires_ms INTEGER NOT NULL CHECK (observed_ms < expires_ms AND expires_ms <= observed_ms + 86400000),
		last_used_ms INTEGER NOT NULL,
		PRIMARY KEY (` + speedPriorPK + `)
	) WITHOUT ROWID`},
	// The primary key itself is the covering lookup/branch index.
	{"core_speed_prior_grant", "CREATE INDEX core_speed_prior_grant ON core_speed_prior(profile_id, source_grant)"},
	{"core_speed_prior_target", "CREATE INDEX core_speed_prior_target ON core_speed_prior(profile_id, source_target)"},
	{"core_speed_prior_profile_lru", "CREATE INDEX core_speed_prior_profile_lru ON core_speed_prior(profile_id, last_used_ms)"},
	{"core_speed_prior_lru", "CREATE INDEX core_speed_prior_lru ON core_speed_prior(last_used_ms)"},
}

func createSpeedPriorSchema(tx *sql.Tx) error {
	for _, object := range speedPriorSchema {
		ddl := strings.Replace(object.ddl, " "+object.name, " IF NOT EXISTS "+object.name, 1)
		if _, err := tx.Exec(ddl); err != nil {
			return err
		}
	}
	return validateSpeedPriorSchema(tx)
}

// Check the keys and CHECK clauses as well as column names before advancing
// either version. A physically current database is never silently repaired.
func validateSpeedPriorSchema(db sqliteQueryer) error {
	for _, object := range speedPriorSchema {
		var ddl string
		if err := db.QueryRow("SELECT sql FROM sqlite_master WHERE name = ?", object.name).Scan(&ddl); err != nil {
			return err
		}
		if !slices.Equal(strings.Fields(ddl), strings.Fields(object.ddl)) {
			return fmt.Errorf("core state: unexpected speed prior schema for %s", object.name)
		}
	}
	return nil
}

type speedPriorScope struct {
	profile, lineage, revision, network string
	protocol                            routing.TargetProtocol
}
type speedPriorLookup struct {
	speedPriorScope
	tier routing.SpeedPriorTier
	hash string
}
type speedPriorKey struct {
	speedPriorLookup
	path, grant, target, cohort string
}
type speedPriorRow struct {
	speedPriorKey
	lower, upper            uint64
	samples                 uint32
	won                     bool
	observed, expires, used int64
}

func (k speedPriorKey) args() []any {
	return []any{k.profile, k.lineage, k.revision, k.network, k.protocol, k.tier, k.hash, k.path, k.grant, k.target, k.cohort}
}

type speedPriorView struct {
	rows     map[speedPriorLookup][]speedPriorRow
	profiles map[string]int
	latest   int64
}

type speedPriorStore struct {
	view    atomic.Pointer[speedPriorView]
	clock   atomic.Int64
	mu      sync.Mutex // Only guards the bounded use-time batch, never held over SQL.
	touches map[speedPriorKey]int64
	timer   *time.Timer
	flushMu sync.Mutex // Serialize timer and shutdown flushes.
}

func (s *speedPriorStore) publish(v *speedPriorView) {
	if v != nil {
		s.clockCurrent(v.latest)
	}
	s.view.Store(v)
}

func (s *speedPriorStore) clockCurrent(now int64) bool {
	for {
		last := s.clock.Load()
		if now < last {
			return false
		}
		if last == now || s.clock.CompareAndSwap(last, now) {
			return true
		}
	}
}

func loadSpeedPriors(tx *sql.Tx) (*speedPriorView, error) {
	rows, err := tx.Query("SELECT " + speedPriorColumns + " FROM core_speed_prior LIMIT 4097")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	view := &speedPriorView{rows: make(map[speedPriorLookup][]speedPriorRow), profiles: make(map[string]int)}
	total := 0
	for rows.Next() {
		var r speedPriorRow
		if err := rows.Scan(&r.profile, &r.lineage, &r.revision, &r.network, &r.protocol, &r.tier, &r.hash, &r.path, &r.grant, &r.target, &r.cohort, &r.lower, &r.upper, &r.samples, &r.won, &r.observed, &r.expires, &r.used); err != nil {
			return nil, err
		}
		total++
		view.profiles[r.profile]++
		if total > speedPriorGlobalLimit || view.profiles[r.profile] > speedPriorProfileLimit || r.used < r.observed || r.used >= r.expires ||
			r.profile == "" || !validConfigurationRevision(r.revision) || (model.StateVersion{Lineage: r.lineage, Generation: 1}).Validate() != nil ||
			r.observed <= 0 || r.upper > routing.MaxHealthThroughputBPS || !validConfigurationRevision(r.hash) || !validConfigurationRevision(r.path) ||
			!validConfigurationRevision(r.network) || !validConfigurationRevision(r.grant) || !validConfigurationRevision(r.target) || !validConfigurationRevision(r.cohort) {
			return nil, errors.New("core state: invalid speed prior")
		}
		view.rows[r.speedPriorLookup] = append(view.rows[r.speedPriorLookup], r)
		view.latest = max(view.latest, r.used)
	}
	return view, rows.Err()
}

// Called on the asynchronous learner lane under the Core state lock. All
// contributions of this sealed comparison batch become visible together.
func (s *sqliteCoreStateStore) writeSpeedPriors(rows []speedPriorRow, now int64, current func() bool) error {
	if len(rows) == 0 {
		return nil
	}
	tx, err := s.history.beginWrite()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM core_speed_prior WHERE expires_ms <= ?", now); err != nil {
		return err
	}
	batch := s.priors.takeTouches()
	committed := false
	defer func() {
		if !committed {
			s.priors.mergeTouches(batch)
		}
	}()
	if err := updateSpeedPriorUse(tx, batch); err != nil {
		return err
	}
	profiles := map[string]bool{}
	for _, r := range rows {
		if now < r.observed || now >= r.expires {
			continue
		}
		args := append(r.args(), r.lower, r.upper, r.samples, r.won, r.observed, r.expires, r.used)
		if _, err := tx.Exec("INSERT INTO core_speed_prior ("+speedPriorColumns+") VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT ("+speedPriorPK+") DO NOTHING", args...); err != nil {
			return err
		}
		profiles[r.profile] = true
	}
	// Keep the newest rows. Tied oldest rows are evicted in ascending PK order.
	const victims = "DELETE FROM core_speed_prior WHERE (" + speedPriorPK + ") IN (SELECT " + speedPriorPK + " FROM core_speed_prior "
	const lru = " ORDER BY last_used_ms, " + speedPriorPK + " LIMIT max(0,(SELECT count(*) FROM core_speed_prior "
	for id := range profiles {
		if _, err := tx.Exec(victims+"WHERE profile_id = ?"+lru+"WHERE profile_id = ?) - ?))", id, id, speedPriorProfileLimit); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(victims+lru+") - ?))", speedPriorGlobalLimit); err != nil {
		return err
	}
	view, err := loadSpeedPriors(tx)
	if err != nil {
		return err
	}
	if current != nil && !current() {
		return ErrRuntimeEnhancementTargetLearning
	}
	if err := tx.Commit(); err != nil {
		s.priors.publish(nil)
		return err
	}
	committed = true
	s.priors.publish(view)
	return nil
}

func (s *speedPriorStore) mergeTouches(batch map[speedPriorKey]int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.touches == nil {
		s.touches = map[speedPriorKey]int64{}
	}
	for key, at := range batch {
		if len(s.touches) < speedPriorGlobalLimit || s.touches[key] != 0 {
			s.touches[key] = max(s.touches[key], at)
		}
	}
}

func (s *speedPriorStore) takeTouches() map[speedPriorKey]int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	batch := s.touches
	s.touches = nil
	return batch
}

func updateSpeedPriorUse(tx *sql.Tx, batch map[speedPriorKey]int64) error {
	for key, at := range batch {
		args := append([]any{at}, key.args()...)
		args = append(args, at, at)
		if _, err := tx.Exec("UPDATE core_speed_prior SET last_used_ms = ? WHERE ("+speedPriorPK+") = (?,?,?,?,?,?,?,?,?,?,?) AND last_used_ms < ? AND expires_ms > ?", args...); err != nil {
			return err
		}
	}
	return nil
}

func (s *sqliteCoreStateStore) flushSpeedPriorUse() error {
	s.priors.flushMu.Lock()
	defer s.priors.flushMu.Unlock()
	s.priors.mu.Lock()
	pending := len(s.priors.touches) > 0
	s.priors.mu.Unlock()
	if !pending {
		return nil
	}
	tx, err := s.history.beginWrite()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Claim touches only while holding the writer. A concurrent insert must
	// account for those same touches before deciding which rows to evict.
	batch := s.priors.takeTouches()
	if err = updateSpeedPriorUse(tx, batch); err == nil {
		err = tx.Commit()
	}
	if err != nil {
		s.priors.mergeTouches(batch)
	}
	return err
}

// Schedule after a committed actual adoption. Dialing never touches SQLite.
func (s *sqliteCoreStateStore) usedSpeedPriors(keys []speedPriorKey, at int64) {
	if len(keys) == 0 {
		return
	}
	p := &s.priors
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.touches == nil {
		p.touches = map[speedPriorKey]int64{}
	}
	for _, key := range keys {
		if len(p.touches) < speedPriorGlobalLimit || p.touches[key] != 0 {
			p.touches[key] = max(at, p.touches[key])
		}
	}
	if p.timer == nil {
		p.timer = time.AfterFunc(speedPriorUseFlushDelay, func() {
			p.mu.Lock()
			p.timer = nil
			p.mu.Unlock()
			_ = s.flushSpeedPriorUse() // A failed batch remains queued for the next writer or close.
		})
	}
}

func (s *sqliteCoreStateStore) reconcileSpeedPriors(tx *sql.Tx, before, after stateFile, lineage string) (*speedPriorView, error) {
	view := s.priors.view.Load()
	if view != nil && len(view.rows) == 0 {
		return nil, nil
	}
	changed := false
	remove := func(where string, args ...any) error {
		res, err := tx.Exec("DELETE FROM core_speed_prior WHERE "+where, args...)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		changed = changed || n > 0
		return err
	}
	for id := range before.Profiles {
		if view != nil && view.profiles[id] == 0 {
			continue
		}
		next, err := profileConfigurationRevision(after, id, lineage)
		if err != nil {
			if _, exists := after.Profiles[id]; exists {
				return nil, err
			}
			if err = remove("profile_id = ?", id); err != nil {
				return nil, err
			}
		} else if prev, err := profileConfigurationRevision(before, id, lineage); err != nil || prev != next {
			if err = remove("profile_id = ?", id); err != nil {
				return nil, err
			}
		}
	}
	active := func(collection *model.EnhancementGrantCollection) map[string]string {
		result := map[string]string{}
		if collection != nil {
			for _, slot := range collection.Slots {
				if slot.State == model.EnhancementGrantActive && slot.Record != nil {
					result[slot.Record.IdentitySHA256] = slot.ProfileID
				}
			}
		}
		return result
	}
	newGrants := active(after.EnhancementGrants)
	for digest, id := range active(before.EnhancementGrants) {
		if newGrants[digest] != id {
			if err := remove("profile_id = ? AND source_grant = ?", id, digest); err != nil {
				return nil, err
			}
		}
	}
	if next := after.RuntimeScopedTargetCache; next != nil {
		// Collapse removes both sides of each contributing UDP cohort in the
		// same transaction as the ledger retirement. Unrelated branches,
		// targets, protocols and networks retain their own observations.
		for _, entry := range next.Entries {
			if entry.UDPTransfer == nil {
				continue
			}
			scope, ok := speedScope(entry.Key)
			if !ok {
				continue
			}
			for _, p := range entry.UDPTransfer.Paths {
				if p.RetiredAtUnixMS == 0 {
					continue
				}
				for _, c := range entry.Candidates {
					if c.Identity != p.Identity {
						continue
					}
					where := "profile_id=? AND network_scope=? AND protocol='udp' AND source_grant=? AND source_target=?"
					args := []any{scope.profile, scope.network, entry.Key.Scope.RecordSHA256, speedPriorTargetHash(entry.Key.Target)}
					filter := where + " AND cohort_id IN (SELECT cohort_id FROM core_speed_prior WHERE " + where + " AND path_identity=? AND observed_ms<=?)"
					args = append(slices.Clone(args), args...)
					if err := remove(filter, append(args, speedPriorHash([]string{c.Direction, c.SemanticSHA256}), p.RetiredAtUnixMS)...); err != nil {
						return nil, err
					}
				}
			}
		}
		for _, barrier := range next.Barriers {
			if prev := before.RuntimeScopedTargetCache; prev != nil && slices.Contains(prev.Barriers, barrier) {
				continue
			}
			var err error
			if barrier.Target == (routing.TargetIdentity{}) {
				err = remove("profile_id = ?", barrier.ProfileID)
			} else {
				err = remove("profile_id = ? AND source_target = ?", barrier.ProfileID, speedPriorTargetHash(barrier.Target))
			}
			if err != nil {
				return nil, err
			}
		}
	}
	if !changed {
		return nil, nil
	}
	return loadSpeedPriors(tx)
}
