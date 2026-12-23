package appservice

import (
	"database/sql"
	"errors"
)

// The normal path starts with BEGIN IMMEDIATE. One live SQLite connection
// can reuse the digests it verified or wrote in the preceding commit only
// while *all* the following still match in that same transaction:
//
//   - A random connection-local token (also excludes reopen/recovery).
//   - total_changes() for writes on this connection, including rolled-back DML.
//   - main.data_version for commits made through other connections.
//   - main.schema_version for DDL, with no triggers in either schema.
//
// The public store generation, lineage, predecessor header, exact in-memory
// contents and new row ownership are checked separately on every commit.
// Reopen, migration and recovery always read and validate the actual rows.
type evidenceStamp struct {
	connection              string
	local, external, schema int64
}

type evidenceInventory struct {
	stamp evidenceStamp
	keys  []string // unique union of the current and recovery projections
}

// This is an optional optimization, never an alternative schema. A missing
// connection marker, changed schema or unreadable counter forces a full scan.
func readEvidenceStamp(tx *sql.Tx) (stamp evidenceStamp) {
	err := tx.QueryRow(`SELECT nonce, total_changes(),
		(SELECT data_version FROM pragma_data_version),
		(SELECT schema_version FROM pragma_schema_version)
		FROM temp.netpilot_evidence_connection
		WHERE NOT EXISTS(SELECT 1 FROM main.sqlite_master WHERE type='trigger')
		  AND NOT EXISTS(SELECT 1 FROM temp.sqlite_master WHERE type='trigger'
		      OR name IN ('core_business_state', 'core_state_recovery', 'core_target_evidence'))`).Scan(
		&stamp.connection, &stamp.local, &stamp.external, &stamp.schema)
	if err != nil || len(stamp.connection) != 32 {
		return evidenceStamp{}
	}
	return stamp
}

func (image *targetEvidenceImage) verifiedKeys(tx *sql.Tx) []string {
	if image == nil || image.inventory.stamp.connection == "" || image.inventory.stamp != readEvidenceStamp(tx) {
		return nil
	}
	return image.inventory.keys
}

// Seal before releasing the SQLite writer. The candidate is published to the
// process only after Commit succeeds. The token stays in SQLite TEMP memory.
func (i *evidenceInventory) seal(tx *sql.Tx, initialize bool) {
	if initialize {
		if _, err := tx.Exec(`CREATE TEMP TABLE IF NOT EXISTS netpilot_evidence_connection AS
			SELECT hex(randomblob(16)) AS nonce`); err != nil {
			return
		}
	}
	i.stamp = readEvidenceStamp(tx)
}

// A trigger on a later statement could change even a row that was already
// checked earlier in this transaction. Without an exclusive inventory proof
// verify both references and the exact set of bytes after the last write.
func verifyTargetEvidenceWrite(tx *sql.Tx, previous, next targetEvidenceRows, predecessor, current []byte) error {
	var exact bool
	if err := tx.QueryRow(`SELECT
		EXISTS (SELECT 1 FROM main.core_business_state WHERE singleton=1 AND payload=?) AND
		EXISTS (SELECT 1 FROM main.core_state_recovery WHERE singleton=1 AND business_payload=?)`,
		current, predecessor).Scan(&exact); err != nil {
		return err
	}
	if !exact {
		return errors.New("core state: target evidence reference changed during commit")
	}
	want := retainedTargetRows(previous, next)
	extra, err := checkTargetEvidenceRows(tx, want)
	if err != nil {
		return err
	}
	if len(extra) != 0 || len(want) != 0 {
		return errors.New("core state: target evidence membership changed during commit")
	}
	return nil
}
