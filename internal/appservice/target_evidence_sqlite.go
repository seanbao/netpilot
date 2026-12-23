package appservice

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Schema 33. A cache entry is immutable inert evidence. The business payload
// contains the cache header, clear barriers and an ordered list of digests for
// the recent, active and saved sets. The previous business payload retains its
// own exact lists. Only these two generations can keep a row alive.
//
// The table has no grant, ranking or lookup authority. Only an owning, validated
// projection can name rows to load. An orphan can never recreate a cache entry.
const targetEvidenceSchema = `CREATE TABLE core_target_evidence (
    digest TEXT PRIMARY KEY NOT NULL CHECK (length(digest) = 64),
    payload BLOB NOT NULL CHECK (typeof(payload) = 'blob' AND length(payload) > 0)
)`

func validateTargetEvidenceSchema(db sqliteQueryer) error {
	var ddl string
	if err := db.QueryRow("SELECT sql FROM sqlite_master WHERE type='table' AND name='core_target_evidence'").Scan(&ddl); err != nil {
		return fmt.Errorf("core state: missing target evidence table: %w", err)
	}
	if !slices.Equal(strings.Fields(ddl), strings.Fields(targetEvidenceSchema)) {
		return errors.New("core state: unexpected target evidence schema")
	}
	return nil
}

type sqliteBusinessProjection struct {
	coreBusinessStateFileV13
	Index *sqliteEvidenceIndex `json:"runtime_target_evidence_index,omitempty"`
}

type sqliteEvidenceIndex struct {
	Active []string `json:"active"`
	Saved  []string `json:"saved"`
	Recent []string `json:"recent,omitempty"`
}

// Preserve schema 32's exact logical byte budget. The original array
// delimiters, including commas and null vs empty, move to the index. Undo
// may share rows, but the budget still charges every reference.
const (
	evidenceIndexEnvelope            = len(`,"runtime_target_evidence_index":{"active":null,"saved":null}`)
	quotedDigestBytes                = 2 + 2*sha256.Size
	maxTargetRows                    = 2*maxRuntimeEnhancementTargetPairs + runtimeTargetRecentLimit
	maxEvidenceIndexExtra            = evidenceIndexEnvelope + maxTargetRows*quotedDigestBytes
	maxSQLiteBusinessProjectionBytes = maxCoreBusinessStatePayloadBytes + maxEvidenceIndexExtra
)

func (idx *sqliteEvidenceIndex) logicalHeaderBytes(physical int) int {
	n := physical - evidenceIndexEnvelope - quotedDigestBytes*(len(idx.Active)+len(idx.Saved)+len(idx.Recent))
	if len(idx.Recent) > 0 {
		n += len("recent_events") - len("recent")
	}
	return n
}

// One row per digest across both generations. Rows carry no selection,
// ownership or permission outside their original, validated projections.
type targetEvidenceRows map[string][]byte

func (rows targetEvidenceRows) encode(business coreBusinessStateFileV13) ([]byte, error) {
	return rows.encodeUsing(business, &matchedTargetEvidence{})
}

func (rows targetEvidenceRows) encodeUsing(business coreBusinessStateFileV13, plan *matchedTargetEvidence) ([]byte, error) {
	cache, learning := business.RuntimeScopedTargetCache, business.RuntimeTargetLearning
	if cache == nil && (learning == nil || len(learning.RecentEvents) == 0) {
		return encodeCoreBusinessStateV13(business)
	}
	if err := validateCoreBusinessStateV13(business); err != nil {
		return nil, err
	}
	remaining := maxCoreBusinessStatePayloadBytes
	stage := func(key string, payload []byte) error {
		if len(payload) > remaining {
			return errors.New("core state: target evidence exceeds business budget")
		}
		remaining -= len(payload)
		rows[key] = payload
		return nil
	}
	index := func(entries []runtimeEnhancementTargetCacheStoredEntry, image *[]*encodedScopedEvidence) ([]string, error) {
		if entries == nil {
			return nil, nil
		}
		if len(entries) > maxRuntimeEnhancementTargetPairs {
			return nil, ErrRuntimeEnhancementTargetLearning
		}
		if len(*image) != len(entries) {
			*image = make([]*encodedScopedEvidence, len(entries))
		}
		keys := make([]string, len(entries))
		for i := range entries {
			row := (*image)[i]
			if row == nil {
				var err error
				row, err = encodeScopedEntry(&entries[i])
				if err != nil {
					return nil, err
				}
				(*image)[i] = row
			}
			if err := stage(row.digest, row.payload); err != nil {
				return nil, err
			}
			keys[i] = row.digest
		}
		return keys, nil
	}
	var idx sqliteEvidenceIndex
	if cache != nil {
		c := *cache
		var err error
		idx.Active, err = index(c.Entries, &plan.image.active)
		if err != nil {
			return nil, err
		}
		c.Entries = nil
		if c.Saved != nil {
			saved := *c.Saved
			idx.Saved, err = index(saved.Entries, &plan.image.saved)
			if err != nil {
				return nil, err
			}
			saved.Entries = nil
			c.Saved = &saved
		}
		business.RuntimeScopedTargetCache = &c
	}
	if learning != nil && len(learning.RecentEvents) != 0 {
		l := *learning
		events := l.RecentEvents
		if len(events) > runtimeTargetRecentLimit {
			return nil, ErrRuntimeOrdinaryTargetObservation
		}
		if len(plan.image.recent) != len(events) {
			plan.image.recent = make([]*encodedRecentEvent, len(events))
		}
		idx.Recent = make([]string, len(events))
		for i := range events {
			row := plan.image.recent[i]
			if row == nil {
				var err error
				row, err = encodeRecentEvent(&events[i])
				if err != nil {
					return nil, err
				}
				plan.image.recent[i] = row
			}
			if err := stage(row.digest, row.payload); err != nil {
				return nil, err
			}
			idx.Recent[i] = row.digest
		}
		l.RecentEvents = nil
		business.RuntimeTargetLearning = &l
	}
	payload, err := json.Marshal(sqliteBusinessProjection{business, &idx})
	if err != nil {
		return nil, err
	}
	if idx.logicalHeaderBytes(len(payload)) > remaining {
		return nil, errors.New("core state: indexed business projection size is invalid")
	}
	return payload, nil
}

func decodeSQLiteBusiness(tx *sql.Tx, payload []byte) (coreBusinessStateFileV13, error) {
	var disk sqliteBusinessProjection
	var zero coreBusinessStateFileV13
	if len(payload) == 0 || len(payload) > maxSQLiteBusinessProjectionBytes {
		return zero, errors.New("core state: business projection size is invalid")
	}
	if err := validateProfileBackupJSON(payload); err != nil {
		return zero, errors.New("core state: ambiguous business projection JSON")
	}
	if err := decodeStrictJSON(payload, &disk); err != nil {
		return zero, fmt.Errorf("core state: decode business projection: %w", err)
	}
	business := disk.coreBusinessStateFileV13
	if business.EnhancementGrants == nil {
		return zero, ErrEnhancementGrantState
	}
	if err := validateCoreBusinessStateV13(business); err != nil {
		return zero, err
	}
	c, l, idx := business.RuntimeScopedTargetCache, business.RuntimeTargetLearning, disk.Index
	if l != nil && l.RecentEvents != nil {
		return zero, errors.New("core state: unexpected inline target history")
	}
	if idx == nil {
		if c != nil || len(payload) > maxCoreBusinessStatePayloadBytes {
			return zero, errors.New("core state: missing target evidence index or oversized header")
		}
		return business, nil
	}
	if len(idx.Active) > maxRuntimeEnhancementTargetPairs || len(idx.Saved) > maxRuntimeEnhancementTargetPairs || len(idx.Recent) > runtimeTargetRecentLimit ||
		c == nil && (idx.Active != nil || idx.Saved != nil || len(idx.Recent) == 0) ||
		c != nil && (c.Entries != nil || c.Saved != nil && c.Saved.Entries != nil || c.Saved == nil && idx.Saved != nil) ||
		l == nil && idx.Recent != nil {
		return zero, errors.New("core state: inconsistent target evidence index")
	}
	// No earlier projection has an index. Require the exact shape before
	// discounting the index overhead, including array presence and null slots.
	if canonical, err := json.Marshal(disk); err != nil || !bytes.Equal(canonical, payload) {
		return zero, errors.New("core state: noncanonical target evidence projection")
	}
	remaining := maxCoreBusinessStatePayloadBytes - idx.logicalHeaderBytes(len(payload))
	if remaining < 0 {
		return zero, errors.New("core state: indexed business projection size is invalid")
	}
	stmt, err := tx.Prepare("SELECT payload FROM main.core_target_evidence WHERE digest=? AND length(payload)<=?")
	if err != nil {
		return zero, err
	}
	defer stmt.Close()
	if c != nil {
		c.Entries, err = readEvidenceList[runtimeEnhancementTargetCacheStoredEntry](stmt, idx.Active, &remaining)
		if err != nil {
			return zero, err
		}
		if c.Saved != nil {
			c.Saved.Entries, err = readEvidenceList[runtimeEnhancementTargetCacheStoredEntry](stmt, idx.Saved, &remaining)
			if err != nil {
				return zero, err
			}
		}
	}
	if l != nil {
		l.RecentEvents, err = readEvidenceList[RuntimeTargetEvent](stmt, idx.Recent, &remaining)
		if err != nil {
			return zero, err
		}
	}
	return business, nil
}

func readEvidenceList[T any](stmt *sql.Stmt, keys []string, remaining *int) ([]T, error) {
	if keys == nil {
		return nil, nil
	}
	result := make([]T, len(keys))
	for i, key := range keys {
		var raw []byte
		if len(key) != sha256.Size*2 {
			return nil, errors.New("core state: invalid target evidence key")
		}
		if err := stmt.QueryRow(key, *remaining).Scan(&raw); err != nil {
			return nil, fmt.Errorf("core state: missing or oversized target evidence: %w", err)
		}
		*remaining -= len(raw)
		if sha256Hex(raw) != key {
			return nil, errors.New("core state: target evidence digest mismatch")
		}
		if err := decodeStrictJSON(raw, &result[i]); err != nil {
			return nil, fmt.Errorf("core state: decode target evidence: %w", err)
		}
		// This also rejects duplicated, aliased or reordered JSON before use.
		canonical, err := json.Marshal(&result[i])
		if err != nil || !bytes.Equal(canonical, raw) {
			return nil, errors.New("core state: noncanonical target evidence")
		}
	}
	return result, nil
}

func retainedTargetRows(previous, next targetEvidenceRows) targetEvidenceRows {
	keep := make(targetEvidenceRows, len(previous)+len(next))
	for k, b := range previous {
		keep[k] = b
	}
	for k, b := range next {
		keep[k] = b
	}
	return keep
}

// Synchronize only the changes under the same SQLite transaction as the
// business projection, predecessor, mutation receipts and Core generation.
// Never repair a missing or damaged predecessor from a live in-memory copy.
func syncTargetEvidence(tx *sql.Tx, previous, next targetEvidenceRows, known []string, staged *evidenceInventory) error {
	keep := retainedTargetRows(previous, next)
	if staged != nil {
		staged.keys = make([]string, 0, len(keep))
		for key := range keep {
			staged.keys = append(staged.keys, key)
		}
	}
	var stale []string
	if known != nil {
		for _, key := range known {
			if _, ok := keep[key]; ok {
				delete(keep, key)
			} else {
				stale = append(stale, key)
			}
		}
	} else {
		var err error
		stale, err = checkTargetEvidenceRows(tx, keep)
		if err != nil {
			return err
		}
	}
	for _, key := range stale {
		result, err := tx.Exec("DELETE FROM main.core_target_evidence WHERE digest=?", key)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return errors.New("core state: stale target row was not removed")
		}
	}
	if len(keep) == 0 {
		return nil
	}
	stmt, err := tx.Prepare("INSERT INTO main.core_target_evidence(digest,payload) VALUES (?,?)")
	if err != nil {
		return err
	}
	defer stmt.Close()
	for k, b := range keep {
		if _, wasPresent := previous[k]; wasPresent {
			return errors.New("core state: missing target evidence predecessor")
		}
		r, err := stmt.Exec(k, b)
		if err != nil {
			return fmt.Errorf("core state: write target evidence: %w", err)
		}
		if n, err := r.RowsAffected(); err != nil || n != 1 {
			return errors.New("core state: target evidence write was not applied")
		}
	}
	return nil
}

// Remove every verified digest from want. Remaining keys must be new rows.
func checkTargetEvidenceRows(tx *sql.Tx, keep targetEvidenceRows) ([]string, error) {
	// Current and predecessor each hold at most one active and one undo
	// collection and one recent event ring. Bound even a damaged table before copying BLOBs into Go.
	const maxRows = 2 * maxTargetRows
	found, err := tx.Query(`SELECT digest, CASE WHEN length(payload) <= ? THEN payload END
		FROM main.core_target_evidence LIMIT ?`, maxCoreBusinessStatePayloadBytes, maxRows+1)
	if err != nil {
		return nil, err
	}
	defer found.Close()
	var stale []string
	count := 0
	for found.Next() {
		count++
		if count > maxRows {
			return nil, errors.New("core state: too many target evidence rows")
		}
		var key string
		var value sql.RawBytes
		if err := found.Scan(&key, &value); err != nil {
			return nil, err
		}
		if len(key) != 64 || len(value) == 0 {
			return nil, errors.New("core state: invalid target evidence row")
		}
		want, ok := keep[key]
		if !ok {
			stale = append(stale, key)
			continue
		}
		if !bytes.Equal(value, want) {
			return nil, errors.New("core state: changed target evidence predecessor")
		}
		delete(keep, key)
	}
	if err := found.Err(); err != nil {
		return nil, err
	}
	if err := found.Close(); err != nil {
		return nil, err
	}

	return stale, nil
}
