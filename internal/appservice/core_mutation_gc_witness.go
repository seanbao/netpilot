package appservice

import (
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"time"
)

const (
	coreMutationGCWindowMS      int64 = 7 * 24 * 60 * 60 * 1000
	coreMutationGCMaxRows             = 2 * defaultMutationJournalEntries
	coreMutationGCMaxEventBytes       = 8 * 1024 * 1024
	coreMutationGCMaxEvents           = 4096
	coreMutationGCMaxBytes            = 64 * 1024 * 1024
	coreMutationGCWitnessSchema       = `CREATE TABLE IF NOT EXISTS core_mutation_gc_witnesses (
 event_id INTEGER PRIMARY KEY,
 format_version INTEGER NOT NULL CHECK(format_version=1),
 recorded_unix_ms INTEGER NOT NULL CHECK(recorded_unix_ms>0),
 retain_until_unix_ms INTEGER NOT NULL CHECK(retain_until_unix_ms=recorded_unix_ms+604800000),
 lineage TEXT NOT NULL,
 predecessor_generation INTEGER NOT NULL CHECK(predecessor_generation>0),
 candidate_generation INTEGER NOT NULL CHECK(candidate_generation=predecessor_generation+1),
 payload_bytes INTEGER NOT NULL CHECK(payload_bytes BETWEEN 1 AND 8388608),
 payload_sha256 TEXT NOT NULL CHECK(length(payload_sha256)=64),
 payload BLOB NOT NULL CHECK(typeof(payload)='blob' AND length(payload)=payload_bytes),
 UNIQUE(lineage,candidate_generation)
);`
)

var coreMutationGCIdentityColumns = []string{"logical_id", "operation", "fingerprint", "payload_sha256", "payload", "created_unix_ms", "expires_unix_ms", "dedupe_until_unix_ms", "reservation_lineage", "reservation_generation"}

type coreMutationGCRow struct {
	SourceTable        string `json:"source_table"`
	LogicalID          string `json:"logical_id"`
	Operation          string `json:"operation"`
	State              string `json:"state"`
	CreatedUnixMS      int64  `json:"created_unix_ms"`
	ExpiresUnixMS      int64  `json:"expires_unix_ms"`
	DedupeUntilUnixMS  int64  `json:"dedupe_until_unix_ms"`
	CompletedUnixMS    int64  `json:"completed_unix_ms"`
	TerminalLineage    string `json:"terminal_lineage"`
	TerminalGeneration int64  `json:"terminal_generation"`
	ImmutableSHA256    string `json:"immutable_sha256"`
	ReceiptSHA256      string `json:"receipt_sha256"`
	ReceiptAbsentAfter bool   `json:"receipt_absent_after_commit"`
}
type coreMutationGCEvent struct {
	FormatVersion           int                 `json:"format_version"`
	RecordedUnixMS          int64               `json:"recorded_unix_ms"`
	RetainUntilUnixMS       int64               `json:"retain_until_unix_ms"`
	Lineage                 string              `json:"lineage"`
	PredecessorGeneration   uint64              `json:"predecessor_generation"`
	CandidateGeneration     uint64              `json:"candidate_generation"`
	BeforeJournalGeneration uint64              `json:"before_journal_generation"`
	AfterJournalGeneration  uint64              `json:"after_journal_generation"`
	BeforeFloor             int64               `json:"before_floor_unix_ms"`
	AfterFloor              int64               `json:"after_floor_unix_ms"`
	Rows                    []coreMutationGCRow `json:"rows"`
}
type coreMutationGCDeletion struct {
	table  string
	values map[string]any
}

func terminalCoreMutationGC(state string) bool {
	switch state {
	case MutationStateCommitted, MutationStateRejectedTerminal, MutationStateOutcomeEvicted, MutationStateExpired:
		return true
	}
	return false
}

// Exact SQLite types and lengths, with a Core-specific domain; never JSON coercion.
func coreMutationGCRowDigest(domain string, values map[string]any) (string, error) {
	md := sha256.New()
	field := func(value []byte) {
		var n [4]byte
		binary.BigEndian.PutUint32(n[:], uint32(len(value)))
		md.Write(n[:])
		md.Write(value)
	}
	field([]byte("netpilot-core-mutation-row-v1"))
	field([]byte(domain))
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		field([]byte(name))
		var kind byte
		var body []byte
		switch value := values[name].(type) {
		case nil:
			kind = 0
		case int64:
			kind = 1
			body = make([]byte, 8)
			binary.BigEndian.PutUint64(body, uint64(value))
		case float64:
			if math.IsNaN(value) || math.IsInf(value, 0) {
				return "", errors.New("Core GC nonfinite SQLite value")
			}
			kind = 2
			body = make([]byte, 8)
			binary.BigEndian.PutUint64(body, math.Float64bits(value))
		case string:
			kind = 3
			body = []byte(value)
		case []byte:
			kind = 4
			body = value
		default:
			return "", errors.New("Core GC unsupported SQLite type")
		}
		md.Write([]byte{kind})
		field(body)
	}
	return hex.EncodeToString(md.Sum(nil)), nil
}
func coreMutationGCColumns(row map[string]any, identity bool) map[string]any {
	values := map[string]any{}
	if identity {
		for _, name := range coreMutationGCIdentityColumns {
			values[name] = row[name]
		}
	} else {
		for name, value := range row {
			if name != "installed_generation" && name != "superseded_generation" {
				values[name] = value
			}
		}
	}
	return values
}
func readCoreMutationGCRows(tx *sql.Tx, table string, logicalID string) ([]map[string]any, error) {
	if table != "core_mutation_journal" && table != "core_mutation_journal_history" {
		return nil, errors.New("Core GC source table")
	}
	query := "SELECT * FROM " + table
	var args []any
	if logicalID != "" {
		query += " WHERE logical_id=?"
		args = []any{logicalID}
	}
	rows, err := tx.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var result []map[string]any
	for rows.Next() {
		if len(result) >= coreMutationGCMaxRows {
			return nil, errors.New("Core GC source rows bound")
		}
		values := make([]any, len(names))
		dest := make([]any, len(names))
		for i := range values {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		row := map[string]any{}
		for i, name := range names {
			row[name] = values[i]
		}
		result = append(result, row)
	}
	return result, rows.Err()
}
func captureCoreMutationGCDeletion(tx *sql.Tx, table, id string, deletions *[]coreMutationGCDeletion) error {
	rows, err := readCoreMutationGCRows(tx, table, id)
	if err != nil {
		return err
	}
	if len(rows) != 1 {
		return errors.New("Core GC exact deletion predecessor missing")
	}
	if len(*deletions) >= coreMutationGCMaxRows {
		return errors.New("Core GC deletion bound")
	}
	*deletions = append(*deletions, coreMutationGCDeletion{table, rows[0]})
	return nil
}

// Called before the checkpoint's actual DELETE, inside its owning Core transaction.
func captureCoreMutationGCHistory(tx *sql.Tx, deletions *[]coreMutationGCDeletion) error {
	rows, err := readCoreMutationGCRows(tx, "core_mutation_journal_history", "")
	if err != nil {
		return err
	}
	for _, row := range rows {
		if len(*deletions) >= coreMutationGCMaxRows {
			return errors.New("Core GC deletion bound")
		}
		*deletions = append(*deletions, coreMutationGCDeletion{"core_mutation_journal_history", row})
	}
	return nil
}

// The final SQL state, exact predecessor rows and witness share this COMMIT.
// Current nonterminal deletion or unexpired final receipt loss aborts the transaction.
func writeCoreMutationGCWitness(tx *sql.Tx, deletions []coreMutationGCDeletion, before, after stateFile, predecessor, candidate uint64, lineage string, nowMS int64) error {
	if len(deletions) == 0 {
		return nil
	}
	if nowMS <= 0 || nowMS > math.MaxInt64-coreMutationGCWindowMS {
		return errors.New("Core GC transaction time bound")
	}
	installed, err := readCoreStateMetadata(tx)
	if err != nil {
		return err
	}
	if installed.version.Generation != candidate || installed.version.Lineage != lineage || installed.mutationJournalGeneration != after.MutationJournalGeneration || installed.mutationDedupeFloorUnixMS != after.MutationDedupeFloorUnixMS {
		return errors.New("Core GC witness does not match installed transaction metadata")
	}
	event := coreMutationGCEvent{FormatVersion: 1, RecordedUnixMS: nowMS, RetainUntilUnixMS: nowMS + coreMutationGCWindowMS, Lineage: lineage, PredecessorGeneration: predecessor, CandidateGeneration: candidate, BeforeJournalGeneration: before.MutationJournalGeneration, AfterJournalGeneration: after.MutationJournalGeneration, BeforeFloor: before.MutationDedupeFloorUnixMS, AfterFloor: after.MutationDedupeFloorUnixMS, Rows: []coreMutationGCRow{}}
	for _, deletion := range deletions {
		row := deletion.values
		id, ok := row["logical_id"].(string)
		if !ok || id == "" {
			return errors.New("Core GC predecessor identity")
		}
		state, ok := row["state"].(string)
		if !ok {
			return errors.New("Core GC predecessor state")
		}
		if !terminalCoreMutationGC(state) {
			// Ordinary checkpoint replacement already discards obsolete pending
			// history versions. Current pending/unknown owners are never deleted
			// by expiry (syncCoreMutationJournal rejects it). No witness or
			// retention exception is manufactured for this housekeeping copy.
			continue
		}
		immutable, err := coreMutationGCRowDigest("identity", coreMutationGCColumns(row, true))
		if err != nil {
			return err
		}
		receipt, err := coreMutationGCRowDigest("receipt", coreMutationGCColumns(row, false))
		if err != nil {
			return err
		}

		receiptPresent := false
		for _, table := range []string{"core_mutation_journal", "core_mutation_journal_history"} {
			remaining, err := readCoreMutationGCRows(tx, table, id)
			if err != nil {
				return err
			}
			for _, current := range remaining {
				got, err := coreMutationGCRowDigest("receipt", coreMutationGCColumns(current, false))
				if err != nil {
					return err
				}
				if got == receipt {
					receiptPresent = true
				}
			}
		}

		deadline, ok := row["dedupe_until_unix_ms"].(int64)
		if !ok {
			return errors.New("Core GC predecessor deadline")
		}
		if nowMS < deadline {
			if !receiptPresent {
				return errors.New("Core GC cannot erase an unexpired terminal receipt")
			}
			continue
		}
		value := coreMutationGCRow{SourceTable: deletion.table, LogicalID: id, State: state, ImmutableSHA256: immutable, ReceiptSHA256: receipt, ReceiptAbsentAfter: !receiptPresent}
		value.Operation, _ = row["operation"].(string)
		value.CreatedUnixMS, _ = row["created_unix_ms"].(int64)
		value.ExpiresUnixMS, _ = row["expires_unix_ms"].(int64)
		value.DedupeUntilUnixMS = deadline
		value.CompletedUnixMS, _ = row["completed_unix_ms"].(int64)
		value.TerminalLineage, _ = row["terminal_lineage"].(string)
		value.TerminalGeneration, _ = row["terminal_generation"].(int64)
		if value.Operation == "" || value.CreatedUnixMS <= 0 || value.ExpiresUnixMS <= value.CreatedUnixMS || deadline < value.ExpiresUnixMS || value.CompletedUnixMS < value.CreatedUnixMS || value.CompletedUnixMS > nowMS || value.TerminalLineage == "" || value.TerminalGeneration <= 0 || (value.TerminalLineage == lineage && uint64(value.TerminalGeneration) > predecessor) {
			return errors.New("Core GC terminal predecessor is incomplete")
		}
		if deletion.table == "core_mutation_journal" && value.CreatedUnixMS > event.AfterFloor {
			return errors.New("Core GC deleted current receipt exceeds installed floor")
		}
		event.Rows = append(event.Rows, value)
	}
	if len(event.Rows) == 0 {
		return nil
	}
	sort.Slice(event.Rows, func(i, j int) bool {
		a, b := event.Rows[i], event.Rows[j]
		if a.SourceTable != b.SourceTable {
			return a.SourceTable < b.SourceTable
		}
		return a.LogicalID < b.LogicalID
	})
	body, err := json.Marshal(event)
	if err != nil {
		return err
	}
	if len(body) > coreMutationGCMaxEventBytes {
		return errors.New("Core GC event bytes bound")
	}
	if _, err = tx.Exec("DELETE FROM core_mutation_gc_witnesses WHERE retain_until_unix_ms < ?", nowMS); err != nil {
		return err
	}
	var count, total int64
	if err = tx.QueryRow("SELECT count(*),coalesce(sum(payload_bytes),0) FROM core_mutation_gc_witnesses").Scan(&count, &total); err != nil {
		return err
	}
	if count >= coreMutationGCMaxEvents || total+int64(len(body)) > coreMutationGCMaxBytes {
		return errors.New("Core GC witness retention capacity")
	}
	hash := sha256.Sum256(body)
	_, err = tx.Exec("INSERT INTO core_mutation_gc_witnesses(format_version,recorded_unix_ms,retain_until_unix_ms,lineage,predecessor_generation,candidate_generation,payload_bytes,payload_sha256,payload) VALUES(1,?,?,?,?,?,?,?,?)", nowMS, event.RetainUntilUnixMS, lineage, predecessor, candidate, len(body), hex.EncodeToString(hash[:]), body)
	if err != nil {
		return fmt.Errorf("Core GC atomic witness: %w", err)
	}
	return nil
}

func coreMutationGCNow(store *sqliteCoreStateStore) int64 {
	if store.gcClock != nil {
		return store.gcClock().UnixMilli()
	}
	return time.Now().UnixMilli()
}
