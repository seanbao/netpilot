package appservice

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"sync/atomic"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

const (
	// Schema 13 moves desired routing policy from the legacy RuntimePolicy map
	// into one versioned RoutingPolicyBundle authority. SQLite table layout and
	// runtime-history schema remain unchanged.
	legacyCoreStateSQLiteStorageSchema = 12
	// Schema 12 retired the writable JSON snapshot. The business projection,
	// mutation receipts, runtime history, and StateVersion share one SQLite
	// transaction while immutable profile bodies remain content-addressed blobs.
	// Schema 14 adds optional profile history/subscription metadata and app VPN
	// scopes. Existing schema-13 rows retain their exact payload and lineage.
	previousCoreStateSQLiteStorageSchema   = 13
	previousTargetStateSQLiteStorageSchema = 14
	// Schema 15 adds typed, bounded target evidence; legacy caches stay diagnostics.
	previousDNSStateSQLiteStorageSchema = 15
	// Schema 16 adds isolated bounded DNS facts and telemetry-loss snapshots.
	previousTemporaryTargetStateSQLiteStorageSchema = 16
	// Schema 17 separates bounded temporary target directives from learning and
	// imported configuration. Older payloads remain byte-identical on migration.
	previousPersistentRepairStateSQLiteStorageSchema = 17
	// Schema 18 separates persistent exact/expanded repair directives from temporary routes.
	previousProfileRepairInputSQLiteStorageSchema = 18
	// Schema 19 adds non-executable restored repair inputs to the profile.
	previousTransferDecisionSQLiteStorageSchema = 19
	// Schema 20 adds compact scoped transfer samples and finite trial issuance.
	previousTransferControlSQLiteStorageSchema = 20
	// Schema 21 adds profile-owned target transfer preferences, independent of learning.
	// The table layout and existing payload bytes remain unchanged on migration.
	previousTransferReviewSQLiteStorageSchema = 21
	// Schema 22 retains bounded passive rate reviews and sticky preference retirement.
	previousTransferPathSQLiteStorageSchema = 22
	// Schema 23 persists native retirement of an actual transfer path.
	previousTransferRelearningSQLiteStorageSchema = 23
	// Schema 24 retains the expired-cohort boundary for fresh-only relearning.
	previousTransferContinuationSQLiteStorageSchema = 24
	// Schema 25 retains repeated passive review cohorts.
	previousTransferTrialStopSQLiteStorageSchema = 25
	// Schema 26 retains a spent progress budget without replaying trial authority.
	previousTransferCohortInvalidationSQLiteStorageSchema = 26
	// Schema 27 retains same-stream contrary progress without rewriting a cohort.
	previousEnhancementGrantSQLiteStorageSchema = 27
	// Schema28 adds independent desired-grant metadata. Old implicit policies
	// remain intact and pending review; no native capability is persisted.
	previousScopedTargetCacheSQLiteStorageSchema = 28
	// Schema29 retains inert bounded raw scoped evidence/clear barriers. No
	// native lease, private confirmation anchor or authenticated RAM flag is stored.
	previousSelectorOverridesSQLiteStorageSchema = 29
	// Schema 30 persists profile-owned selector overrides independently of source YAML.
	previousSpeedPriorSQLiteStorageSchema = 30
	// Schema 31 stores confirmed speed comparisons in their own Core table.
	previousUDPTransferSQLiteStorageSchema = 31
	// Schema 32 adds a protocol-isolated datagram ledger to scoped cache entries.
	previousInlineCacheSQLiteStorageSchema = 32
	// Schema 33 separates hot immutable evidence rows from the compact
	// business and recovery projections, within the same database.
	coreStateSQLiteStorageSchema     = 33
	maxCoreBusinessStatePayloadBytes = maxStateSnapshotBytes - defaultMutationJournalBytes
	maxSQLiteIntegerGeneration       = uint64(1<<63 - 1)
)

var (
	errCoreStateUninitialized = errors.New("core state database is uninitialized")
	errCoreStateIdentity      = errors.New("core state database identity does not match runtime history")
	errCoreStateVersion       = errors.New("core state database version does not match runtime history")
	errCoreStateNoRecovery    = errors.New("core state recovery checkpoint is unavailable")
)

// coreStateTransactionError means SQLite COMMIT was attempted. The transaction
// is atomic, but the caller cannot safely restore an older in-memory state until
// a later authoritative read proves which outcome became visible.
type coreStateTransactionError struct {
	operation string
	err       error
}

func (e *coreStateTransactionError) Error() string {
	return fmt.Sprintf("core state: %s transaction may be installed: %v", e.operation, e.err)
}

func (e *coreStateTransactionError) Unwrap() error { return e.err }

func coreStateTransactionMayHaveCommitted(err error) bool {
	var transactionErr *coreStateTransactionError
	return errors.As(err, &transactionErr)
}

type sqliteCoreStateStore struct {
	openingVetoes atomic.Pointer[openingVetoes]
	evidence      atomic.Pointer[targetEvidenceImage]
	priors        speedPriorStore
	interactions  atomic.Pointer[interactionView]
	history       *sqliteRuntimeHistoryStore
	gcClock       func() time.Time // Private test clock; production witnesses use the transaction wall clock.
}

type coreStateDatabaseMetadata struct {
	stateSchema               int
	reference                 runtimeHistoryReference
	version                   model.StateVersion
	mutationJournalGeneration uint64
	mutationDedupeFloorUnixMS int64
}

type coreStateRecoveryMetadata struct {
	version                   model.StateVersion
	mutationJournalGeneration uint64
	mutationDedupeFloorUnixMS int64
	businessPayload           []byte
}

// coreBusinessStateFile deliberately excludes mutation receipts and all
// runtime-history collections. It remains a compact, strict projection inside
// SQLite; independently changing receipts are normalized rows rather than a
// reason to rewrite this payload.
type coreBusinessStateFile struct {
	LastProfileID string                           `json:"last_profile_id,omitempty"`
	Profiles      map[string]storedProfile         `json:"profiles,omitempty"`
	RuntimePolicy map[string]model.RuntimePolicy   `json:"runtime_policy,omitempty"`
	RuleOverlays  map[string][]model.RuleOverlay   `json:"rule_overlays,omitempty"`
	DecisionCache map[string][]model.DecisionCache `json:"decision_cache,omitempty"`
}

type coreStateLoadResult struct {
	state           stateFile
	version         model.StateVersion
	rewriteBaseline *stateFile
}

type coreStateRecoveryLoadResult struct {
	state          stateFile
	checkpoint     coreStateRecoveryMetadata
	currentVersion model.StateVersion
}

type coreProfileContentValidation uint8

const (
	coreProfileContentPersisted coreProfileContentValidation = iota
	coreProfileContentHydrated
	coreProfileContentReferencesOnly
)

func newSQLiteCoreStateStore(history *sqliteRuntimeHistoryStore) *sqliteCoreStateStore {
	if history == nil {
		panic("core state requires a SQLite runtime-history store")
	}
	return &sqliteCoreStateStore{history: history}
}

func (store *sqliteCoreStateStore) Installed() (bool, error) {
	metadata, err := readCoreStateMetadata(store.history.db)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := validateCoreStateMetadataForLoad(metadata); err != nil {
		return false, err
	}
	return true, nil
}

func (store *sqliteCoreStateStore) Initialize(
	state *stateFile,
	version model.StateVersion,
) error {
	if state == nil {
		return errors.New("core state: initialize state is nil")
	}
	if err := materializeRoutingPolicyState(state); err != nil {
		return err
	}
	materializeEnhancementGrantState(state)
	if err := validateCoreStateCandidate(state, version, coreProfileContentHydrated, true); err != nil {
		return err
	}
	rows := make(targetEvidenceRows)
	payload, err := rows.encode(coreBusinessStateV13FromState(*state))
	if err != nil {
		return err
	}
	tx, err := store.history.beginWrite()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := readCoreStateMetadata(tx); err == nil {
		return errors.New("core state: database is already initialized")
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err := requireEmptyCoreStateRows(tx); err != nil {
		return err
	}
	if err := syncTargetEvidence(tx, nil, rows, nil, nil); err != nil {
		return err
	}
	if err := clearRuntimeHistoryPending(tx); err != nil {
		return err
	}
	if err := clearRuntimeHistoryCurrent(tx); err != nil {
		return err
	}
	if err := applyRuntimeHistoryDelta(tx, fullRuntimeHistoryDelta(runtimeHistoryFromState(*state))); err != nil {
		return err
	}
	if err := writeRuntimeHistoryMetadata(tx, state.RuntimeHistoryRef, version); err != nil {
		return err
	}
	if _, err := tx.Exec(
		"INSERT INTO core_business_state(singleton, payload) VALUES (1, ?)",
		payload,
	); err != nil {
		return fmt.Errorf("core state: initialize business projection: %w", err)
	}
	for _, logicalID := range sortedCoreMutationIDs(state.MutationJournal) {
		if err := upsertCoreMutationRecord(
			tx,
			logicalID,
			state.MutationJournal[logicalID],
			version.Generation,
		); err != nil {
			return err
		}
	}
	metadata := coreStateMetadataFromState(*state, version)
	if err := writeCoreStateMetadata(tx, metadata); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		commitErr := err
		_, readErr := readCoreStateMetadata(store.history.db)
		if errors.Is(readErr, sql.ErrNoRows) {
			return fmt.Errorf("core state: initialize rolled back: %w", commitErr)
		}
		return &coreStateTransactionError{
			operation: "initialize",
			err:       errors.Join(commitErr, readErr),
		}
	}
	if err := store.history.validateDatabaseSize(); err != nil {
		return &coreStateTransactionError{operation: "initialize validation", err: err}
	}
	store.priors.publish(&speedPriorView{})
	store.interactions.Store(&interactionView{})
	return nil
}

func (store *sqliteCoreStateStore) Load() (coreStateLoadResult, error) {
	tx, err := store.history.db.BeginTx(context.Background(), nil)
	if err != nil {
		return coreStateLoadResult{}, fmt.Errorf("core state: begin read transaction: %w", err)
	}
	defer tx.Rollback()
	metadata, err := readCoreStateMetadata(tx)
	if errors.Is(err, sql.ErrNoRows) {
		return coreStateLoadResult{}, errCoreStateUninitialized
	}
	if err != nil {
		return coreStateLoadResult{}, err
	}
	if err := validateCoreStateMetadataForLoad(metadata); err != nil {
		return coreStateLoadResult{}, err
	}
	var payload []byte
	if err := tx.QueryRow(
		"SELECT payload FROM core_business_state WHERE singleton = 1",
	).Scan(&payload); err != nil {
		return coreStateLoadResult{}, fmt.Errorf("core state: read business projection: %w", err)
	}
	if metadata.stateSchema != coreStateSQLiteStorageSchema {
		var physical int
		if err := tx.QueryRow("PRAGMA user_version").Scan(&physical); err != nil {
			return coreStateLoadResult{}, err
		}
		if err := upgradeCoreTables(tx, physical); err != nil {
			return coreStateLoadResult{}, err
		}
		payload, err = migrateCoreStateEnhancementTransaction(tx, metadata, payload)
		if err != nil {
			return coreStateLoadResult{}, err
		}
		metadata.stateSchema = coreStateSQLiteStorageSchema
	}
	business, err := decodeSQLiteBusiness(tx, payload)
	if err != nil {
		return coreStateLoadResult{}, err
	}
	state := stateFromCoreBusinessStateV13(business, metadata)
	journal, err := loadCoreMutationJournal(tx, metadata.version.Generation)
	if err != nil {
		return coreStateLoadResult{}, err
	}
	state.MutationJournal = journal
	runtimeMetadata, err := readRuntimeHistoryMetadata(tx)
	if err != nil {
		return coreStateLoadResult{}, err
	}
	if runtimeMetadata.reference != metadata.reference {
		return coreStateLoadResult{}, errCoreStateIdentity
	}
	if runtimeMetadata.version != metadata.version {
		return coreStateLoadResult{}, errCoreStateVersion
	}
	if err := requireNoRuntimeHistoryPending(tx); err != nil {
		return coreStateLoadResult{}, err
	}
	history, err := loadRuntimeHistorySnapshot(tx)
	if err != nil {
		return coreStateLoadResult{}, err
	}
	if err := validateRuntimeHistorySnapshot(history, state.Profiles, metadata.version); err != nil {
		return coreStateLoadResult{}, err
	}
	installRuntimeHistory(&state, history)
	ensureStateMaps(&state)
	var baseline *stateFile
	if storedCoreMutationJournalNeedsNormalization(state.MutationJournal) {
		cloned := cloneStateFile(state)
		baseline = &cloned
	}
	normalized, err := validateAndNormalizeStoredCoreMutationJournal(&state)
	if err != nil {
		return coreStateLoadResult{}, err
	}
	if normalized {
		if err := advanceMutationJournalGeneration(&state); err != nil {
			return coreStateLoadResult{}, err
		}
	}
	if err := validateCoreStateCandidate(&state, metadata.version, coreProfileContentPersisted, false); err != nil {
		return coreStateLoadResult{}, err
	}
	if _, err := deleteContradictedSpeedPriors(tx, nil, state.RuntimeScopedTargetCache); err != nil {
		return coreStateLoadResult{}, err
	}
	priors, err := loadSpeedPriors(tx)
	if err != nil {
		return coreStateLoadResult{}, err
	}
	interactions, err := loadInteractionView(tx)
	if err != nil {
		return coreStateLoadResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return coreStateLoadResult{}, fmt.Errorf("core state: finish read transaction: %w", err)
	}
	store.priors.publish(priors)
	store.publishInteractions(interactionChanges{before: store.interactions.Load(), next: interactions})
	result := coreStateLoadResult{state: state, version: metadata.version}
	if normalized {
		if baseline == nil {
			return coreStateLoadResult{}, errors.New("core state: journal normalized without a predecessor baseline")
		}
		result.rewriteBaseline = baseline
	}
	return result, nil
}

func storedCoreMutationJournalNeedsNormalization(
	journal map[string]storedMutationRecord,
) bool {
	for _, record := range journal {
		if record.State == MutationStateRunning {
			return true
		}
	}
	return false
}

// LoadRecovery reads the last complete business predecessor together with the
// mutation receipts that were visible at that exact generation. Current rows
// installed after the checkpoint are ignored; a preserved history row wins
// when a receipt that existed at the checkpoint was later changed or deleted.
func (store *sqliteCoreStateStore) LoadRecovery() (coreStateRecoveryLoadResult, error) {
	tx, err := store.history.db.BeginTx(context.Background(), nil)
	if err != nil {
		return coreStateRecoveryLoadResult{}, fmt.Errorf("core state: begin recovery read transaction: %w", err)
	}
	defer tx.Rollback()
	current, err := readCoreStateMetadata(tx)
	if err != nil {
		return coreStateRecoveryLoadResult{}, err
	}
	if err := validateCoreStateMetadata(current); err != nil {
		return coreStateRecoveryLoadResult{}, err
	}
	checkpoint, err := readCoreStateRecoveryMetadata(tx)
	if errors.Is(err, sql.ErrNoRows) {
		return coreStateRecoveryLoadResult{}, errCoreStateNoRecovery
	}
	if err != nil {
		return coreStateRecoveryLoadResult{}, err
	}
	if err := validateCoreStateRecoveryMetadata(checkpoint, current); err != nil {
		return coreStateRecoveryLoadResult{}, err
	}
	business, err := decodeSQLiteBusiness(tx, checkpoint.businessPayload)
	if err != nil {
		return coreStateRecoveryLoadResult{}, fmt.Errorf("core state: recovery business projection: %w", err)
	}
	recoveryMetadata := coreStateDatabaseMetadata{
		stateSchema:               coreStateSQLiteStorageSchema,
		reference:                 current.reference,
		version:                   checkpoint.version,
		mutationJournalGeneration: checkpoint.mutationJournalGeneration,
		mutationDedupeFloorUnixMS: checkpoint.mutationDedupeFloorUnixMS,
	}
	state := stateFromCoreBusinessStateV13(business, recoveryMetadata)
	journal, err := loadCoreMutationJournalAtRecovery(tx, checkpoint.version.Generation)
	if err != nil {
		return coreStateRecoveryLoadResult{}, err
	}
	state.MutationJournal = journal
	ensureStateMaps(&state)
	normalized, err := validateAndNormalizeStoredCoreMutationJournal(&state)
	if err != nil {
		return coreStateRecoveryLoadResult{}, err
	}
	if normalized {
		if err := advanceMutationJournalGeneration(&state); err != nil {
			return coreStateRecoveryLoadResult{}, err
		}
	}
	if err := validateCoreStateCandidate(&state, checkpoint.version, coreProfileContentPersisted, false); err != nil {
		return coreStateRecoveryLoadResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return coreStateRecoveryLoadResult{}, fmt.Errorf("core state: finish recovery read transaction: %w", err)
	}
	return coreStateRecoveryLoadResult{
		state:          state,
		checkpoint:     checkpoint,
		currentVersion: current.version,
	}, nil
}

// ResetFromRecovery publishes a recovered predecessor as generation one of a
// fresh lineage. Runtime evidence is replaced, not reused, while business
// configuration and mutation receipts remain one atomic SQLite transaction.
func (store *sqliteCoreStateStore) ResetFromRecovery(
	state stateFile,
	checkpoint coreStateRecoveryMetadata,
	expectedCurrentVersion model.StateVersion,
	targetVersion model.StateVersion,
) error {
	if targetVersion.Generation != 1 || targetVersion.SameLineage(expectedCurrentVersion) {
		return errors.New("core state: recovery target must begin a fresh lineage")
	}
	if err := validateCoreStateCandidate(&state, targetVersion, coreProfileContentHydrated, true); err != nil {
		return err
	}
	rows := make(targetEvidenceRows)
	payload, err := rows.encode(coreBusinessStateV13FromState(state))
	if err != nil {
		return err
	}
	tx, err := store.history.beginWrite()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	current, err := readCoreStateMetadata(tx)
	if err != nil {
		return err
	}
	if err := validateCoreStateMetadata(current); err != nil {
		return err
	}
	if current.version != expectedCurrentVersion || current.reference != state.RuntimeHistoryRef {
		return errors.New("core state: recovery source changed before reset")
	}
	persistedCheckpoint, err := readCoreStateRecoveryMetadata(tx)
	if err != nil {
		return fmt.Errorf("core state: reread recovery checkpoint: %w", err)
	}
	if !coreStateRecoveryMetadataEqual(persistedCheckpoint, checkpoint) {
		return errors.New("core state: recovery checkpoint changed before reset")
	}
	// The checkpoint now owns linked rows as well as its header. Validate
	// those exact bytes again under the reset transaction before deleting
	// either generation. A stale in-memory recovery cannot repair a lost row.
	if _, err := decodeSQLiteBusiness(tx, persistedCheckpoint.businessPayload); err != nil {
		return fmt.Errorf("core state: recovery evidence changed before reset: %w", err)
	}
	for _, table := range []string{
		"runtime_history_pending_profiles",
		"runtime_history_pending_meta",
		"runtime_history_observations",
		"runtime_history_metric_samples",
		"runtime_history_changes",
		"runtime_history_profiles",
		"core_mutation_journal_history",
		"core_mutation_journal",
		"core_state_recovery",
		"core_speed_prior",
		"core_interaction_prior",
		"core_opening_prior",
		"core_target_evidence",
	} {
		if _, err := tx.Exec("DELETE FROM " + table); err != nil {
			return fmt.Errorf("core state: clear %s during recovery: %w", table, err)
		}
	}
	if err := syncTargetEvidence(tx, nil, rows, nil, nil); err != nil {
		return err
	}
	result, err := tx.Exec(
		"UPDATE core_business_state SET payload = ? WHERE singleton = 1",
		payload,
	)
	if err != nil {
		return fmt.Errorf("core state: install recovered business projection: %w", err)
	}
	if rows, err := result.RowsAffected(); err != nil || rows != 1 {
		return fmt.Errorf("core state: install recovered business projection affected %d rows: %w", rows, err)
	}
	for _, logicalID := range sortedCoreMutationIDs(state.MutationJournal) {
		if err := upsertCoreMutationRecord(
			tx,
			logicalID,
			state.MutationJournal[logicalID],
			targetVersion.Generation,
		); err != nil {
			return err
		}
	}
	if err := applyRuntimeHistoryDelta(
		tx,
		fullRuntimeHistoryDelta(runtimeHistoryFromState(state)),
	); err != nil {
		return err
	}
	if err := writeRuntimeHistoryMetadata(tx, state.RuntimeHistoryRef, targetVersion); err != nil {
		return err
	}
	if err := writeCoreStateMetadata(tx, coreStateMetadataFromState(state, targetVersion)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		commitErr := err
		persisted, readErr := readCoreStateMetadata(store.history.db)
		if readErr == nil && persisted.reference == current.reference &&
			persisted.version == expectedCurrentVersion {
			return fmt.Errorf("core state: recovery reset rolled back: %w", commitErr)
		}
		return &coreStateTransactionError{
			operation: "recovery reset",
			err:       errors.Join(commitErr, readErr),
		}
	}
	store.priors.publish(nil)
	store.interactions.Store(nil)
	if err := store.history.validateDatabaseSize(); err != nil {
		return &coreStateTransactionError{operation: "recovery reset validation", err: err}
	}
	return nil
}

func (store *sqliteCoreStateStore) Commit(
	reference runtimeHistoryReference,
	before stateFile,
	after stateFile,
	expectedVersion model.StateVersion,
	targetVersion model.StateVersion,
	updates ...interactionRow,
) error {
	if after.RuntimeHistoryRef != reference {
		return errCoreStateIdentity
	}
	if err := materializeCommitRoutingPolicy(before, &after); err != nil {
		return err
	}
	sealed := store.evidence.Load()
	staged := matchTargetEvidence(sealed, &after)
	if err := validateMaterializedCoreStateCandidate(&after, targetVersion, coreProfileContentReferencesOnly, false, staged); err != nil {
		return err
	}
	if err := validateSQLiteVersion("expected", expectedVersion); err != nil {
		return err
	}
	if err := validateSQLiteVersion("target", targetVersion); err != nil {
		return err
	}
	if !targetVersion.SameLineage(expectedVersion) ||
		expectedVersion.Generation == maxSQLiteIntegerGeneration ||
		targetVersion.Generation != expectedVersion.Generation+1 {
		return errors.New("core state: target version is not the exact successor")
	}

	businessChanged := !coreBusinessStateEqual(before, after)
	journalRowsChanged := !coreMutationJournalEqual(before.MutationJournal, after.MutationJournal)
	journalBoundaryChanged := before.MutationDedupeFloorUnixMS != after.MutationDedupeFloorUnixMS
	journalGenerationChanged := before.MutationJournalGeneration != after.MutationJournalGeneration
	journalChanged := journalRowsChanged || journalBoundaryChanged
	if journalGenerationChanged != journalChanged {
		return errors.New("core state: mutation journal generation does not match its semantic change")
	}
	if journalChanged && (before.MutationJournalGeneration == maxSQLiteIntegerGeneration ||
		after.MutationJournalGeneration != before.MutationJournalGeneration+1) {
		return errors.New("core state: mutation journal generation is not the exact successor")
	}
	historyDelta := buildRuntimeHistoryDelta(before, after, true)
	var businessPayload, expectedPayload []byte
	var err error
	var previousRows, nextRows targetEvidenceRows

	if businessChanged {
		previousRows, nextRows = make(targetEvidenceRows), make(targetEvidenceRows)

		expectedPayload, err = previousRows.encodeUsing(coreBusinessStateV13View(before), staged.predecessor(sealed, &before, &after))
		if err != nil {
			return err
		}
		businessPayload, err = nextRows.encodeUsing(coreBusinessStateV13View(after), staged)
		if err != nil {
			return err
		}
	}

	tx, err := store.history.beginWrite()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	metadata, err := readCoreStateMetadata(tx)
	if err != nil {
		return err
	}
	if err := validateCoreStateMetadata(metadata); err != nil {
		return err
	}
	if metadata.reference != reference {
		return errCoreStateIdentity
	}
	if metadata.version != expectedVersion ||
		metadata.mutationJournalGeneration != before.MutationJournalGeneration ||
		metadata.mutationDedupeFloorUnixMS != before.MutationDedupeFloorUnixMS {
		return errors.New("core state: persisted predecessor does not match the transaction baseline")
	}
	if err := requireNoRuntimeHistoryPending(tx); err != nil {
		return err
	}
	known := sealed.verifiedKeys(tx)
	var gcDeletions []coreMutationGCDeletion
	if businessChanged {
		if err := captureCoreMutationGCHistory(tx, &gcDeletions); err != nil {
			return err
		}
		if err := replaceCoreRecoveryCheckpoint(tx, before, expectedVersion, len(gcDeletions), expectedPayload); err != nil {
			return err
		}
		if err := syncTargetEvidence(tx, previousRows, nextRows, known, &staged.image.inventory); err != nil {
			return err
		}
		result, err := tx.Exec(
			"UPDATE core_business_state SET payload = ? WHERE singleton = 1",
			businessPayload,
		)
		if err != nil {
			return fmt.Errorf("core state: update business projection: %w", err)
		}
		if rows, err := result.RowsAffected(); err != nil || rows != 1 {
			return fmt.Errorf("core state: update business projection affected %d rows: %w", rows, err)
		}
	}
	if journalChanged {
		if err := syncCoreMutationJournal(
			tx,
			before.MutationJournal,
			after.MutationJournal,
			targetVersion.Generation,
			&gcDeletions,
		); err != nil {
			return err
		}
	}
	if err := applyRuntimeHistoryDelta(tx, historyDelta); err != nil {
		return err
	}
	if err := writeRuntimeHistoryMetadata(tx, reference, targetVersion); err != nil {
		return err
	}
	if err := writeCoreStateMetadata(tx, coreStateMetadataFromState(after, targetVersion)); err != nil {
		return err
	}
	if err := clearRuntimeHistoryPending(tx); err != nil {
		return err
	}
	var priorView *speedPriorView
	var interactions interactionChanges
	if businessChanged {
		interactions.before = store.interactions.Load()
		priorView, err = store.reconcileSpeedPriors(tx, before, after, targetVersion.Lineage, &interactions)
		if err != nil {
			return err
		}
		err = interactions.apply(tx, updates)
		if err != nil {
			return err
		}
	}
	if err := writeCoreMutationGCWitness(tx, gcDeletions, before, after, expectedVersion.Generation, targetVersion.Generation, targetVersion.Lineage, coreMutationGCNow(store)); err != nil {
		return err
	}
	if !businessChanged && known != nil {
		// Metadata-only transactions still advance total_changes().
		staged.image = *sealed
	}
	if businessChanged || known != nil {
		staged.image.inventory.seal(tx, known == nil)
	}
	if businessChanged && staged.image.inventory.stamp.connection == "" {
		if err := verifyTargetEvidenceWrite(tx, previousRows, nextRows, expectedPayload, businessPayload); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		commitErr := err
		persisted, readErr := readCoreStateMetadata(store.history.db)
		if readErr == nil && persisted.reference == reference &&
			persisted.version == expectedVersion &&
			persisted.mutationJournalGeneration == before.MutationJournalGeneration &&
			persisted.mutationDedupeFloorUnixMS == before.MutationDedupeFloorUnixMS {
			return fmt.Errorf("core state: commit rolled back: %w", commitErr)
		}
		store.priors.publish(nil)
		store.interactions.Store(nil)
		return &coreStateTransactionError{
			operation: "commit",
			err:       errors.Join(commitErr, readErr),
		}
	}
	if businessChanged {
		if current := after.RuntimeScopedTargetCache; current != nil {
			staged.image.projection = current.Entries
		}
	}
	if businessChanged || known != nil {
		store.evidence.Store(&staged.image)
	}
	if interactions.next != nil {
		store.publishInteractions(interactions)
	}
	if priorView != nil {
		store.priors.publish(priorView)
	}
	if err := store.history.validateDatabaseSize(); err != nil {
		return &coreStateTransactionError{operation: "commit validation", err: err}
	}
	return nil
}

// A runtime batch shares the routing inputs of its committed predecessor.
// Rebuilding the compatibility projection would write through those maps.
func materializeCommitRoutingPolicy(before stateFile, after *stateFile) error {
	sharedPolicy := sameMapHeader(before.RuntimePolicy, after.RuntimePolicy)
	sharedRouting := sameMapHeader(before.RoutingPolicy, after.RoutingPolicy)
	if sharedPolicy && sharedRouting && sameMapHeader(before.Profiles, after.Profiles) &&
		before.RoutingPolicyAuthority.Version == routingPolicyAuthorityVersion &&
		before.RoutingPolicyAuthority == after.RoutingPolicyAuthority {
		ensureStateMaps(after)
		return nil
	}
	// A candidate may replace only one of the inputs. Materialize its changes
	// without rewriting any map still owned by the recovery predecessor.
	if sharedPolicy {
		after.RuntimePolicy = cloneStateMap(after.RuntimePolicy)
	}
	if sharedRouting {
		after.RoutingPolicy = cloneStateMap(after.RoutingPolicy)
	}
	return materializeRoutingPolicyState(after)
}

func validateCoreStateCandidate(
	state *stateFile,
	version model.StateVersion,
	profileContentValidation coreProfileContentValidation,
	normalizeJournal bool,
) error {
	if err := materializeRoutingPolicyState(state); err != nil {
		return err
	}
	return validateMaterializedCoreStateCandidate(state, version, profileContentValidation, normalizeJournal, nil)
}

func validateMaterializedCoreStateCandidate(
	state *stateFile,
	version model.StateVersion,
	profileContentValidation coreProfileContentValidation,
	normalizeJournal bool,
	matched *matchedTargetEvidence,
) error {
	if err := validateEnhancementGrantBindings(state, version.Lineage); err != nil {
		return err
	}
	if err := validateSQLiteVersion("state", version); err != nil {
		return err
	}
	if err := validateRuntimeHistoryReference(state.RuntimeHistoryRef); err != nil {
		return err
	}
	if err := validateRoutingPolicyState(state, version); err != nil {
		return err
	}
	if err := validateRuntimeDNSEvidenceState(state); err != nil {
		return err
	}
	if err := validateTargetLearningWithMatches(state, matched); err != nil {
		return err
	}
	if err := validateScopedCache(state, matched); err != nil {
		return err
	}
	if err := validateTargetTransferControls(state); err != nil {
		return err
	}
	if err := validateRuntimePersistentRepairs(state); err != nil {
		return err
	}
	if err := validateRuntimeTemporaryTargetRoutes(state); err != nil {
		return err
	}
	if err := validateAppVpnScopeState(state); err != nil {
		return err
	}
	if state.MutationJournalGeneration == 0 ||
		state.MutationJournalGeneration > maxSQLiteIntegerGeneration {
		return errors.New("core state: mutation journal generation is invalid")
	}
	if state.MutationDedupeFloorUnixMS < 0 {
		return errors.New("core state: mutation dedupe floor is invalid")
	}
	if normalizeJournal {
		if err := validateProfileSourceNameAuthorityState(state); err != nil {
			return err
		}
	} else if err := validateStoredCoreProfileSourceNameAuthorityState(state); err != nil {
		return err
	}
	switch profileContentValidation {
	case coreProfileContentPersisted:
		if err := validateProfileContentReferenceState(state, false); err != nil {
			return err
		}
	case coreProfileContentHydrated:
		if err := validateProfileContentReferenceState(state, true); err != nil {
			return err
		}
	case coreProfileContentReferencesOnly:
		if err := validateProfileContentReferenceMetadataState(state); err != nil {
			return err
		}
		if err := validateProfileLifecycleState(state, false); err != nil {
			return err
		}
	default:
		return errors.New("core state: unsupported profile content validation mode")
	}
	if err := validateRuntimePaginationState(state); err != nil {
		return err
	}
	if err := validateRuntimeEvidenceState(state, version); err != nil {
		return err
	}
	if normalizeJournal {
		_, err := validateAndNormalizeMutationJournal(state)
		return err
	}
	return nil
}

func validateSQLiteVersion(label string, version model.StateVersion) error {
	if err := version.ValidateCommitted(); err != nil {
		return fmt.Errorf("core state: %s version: %w", label, err)
	}
	if version.Generation > maxSQLiteIntegerGeneration {
		return fmt.Errorf("core state: %s generation exceeds SQLite integer range", label)
	}
	return nil
}

func coreStateMetadataFromState(
	state stateFile,
	version model.StateVersion,
) coreStateDatabaseMetadata {
	return coreStateDatabaseMetadata{
		stateSchema:               coreStateSQLiteStorageSchema,
		reference:                 state.RuntimeHistoryRef,
		version:                   version,
		mutationJournalGeneration: state.MutationJournalGeneration,
		mutationDedupeFloorUnixMS: state.MutationDedupeFloorUnixMS,
	}
}

func readCoreStateMetadata(queryer sqliteQueryer) (coreStateDatabaseMetadata, error) {
	var metadata coreStateDatabaseMetadata
	var generation int64
	var journalGeneration int64
	err := queryer.QueryRow(`
SELECT state_schema, database_id, storage_schema, lineage, generation,
       mutation_journal_generation, mutation_dedupe_floor_unix_ms
FROM core_state_meta
WHERE singleton = 1`).Scan(
		&metadata.stateSchema,
		&metadata.reference.DatabaseID,
		&metadata.reference.SchemaVersion,
		&metadata.version.Lineage,
		&generation,
		&journalGeneration,
		&metadata.mutationDedupeFloorUnixMS,
	)
	if err != nil {
		return coreStateDatabaseMetadata{}, err
	}
	if generation <= 0 || journalGeneration <= 0 {
		return coreStateDatabaseMetadata{}, errors.New("core state: metadata generation is invalid")
	}
	metadata.version.Generation = uint64(generation)
	metadata.mutationJournalGeneration = uint64(journalGeneration)
	return metadata, nil
}

func validateCoreStateMetadata(metadata coreStateDatabaseMetadata) error {
	if metadata.stateSchema != coreStateSQLiteStorageSchema {
		return fmt.Errorf("core state: unsupported storage schema %d", metadata.stateSchema)
	}
	return validateCoreStateMetadataFields(metadata)
}

func validateCoreStateMetadataForLoad(metadata coreStateDatabaseMetadata) error {
	if metadata.stateSchema != legacyCoreStateSQLiteStorageSchema &&
		metadata.stateSchema != previousCoreStateSQLiteStorageSchema &&
		metadata.stateSchema != previousTargetStateSQLiteStorageSchema &&
		metadata.stateSchema != previousDNSStateSQLiteStorageSchema &&
		metadata.stateSchema != previousTemporaryTargetStateSQLiteStorageSchema &&
		metadata.stateSchema != previousPersistentRepairStateSQLiteStorageSchema &&
		metadata.stateSchema != previousProfileRepairInputSQLiteStorageSchema &&
		metadata.stateSchema != previousTransferDecisionSQLiteStorageSchema &&
		metadata.stateSchema != previousTransferControlSQLiteStorageSchema &&
		metadata.stateSchema != previousTransferReviewSQLiteStorageSchema &&
		metadata.stateSchema != previousTransferPathSQLiteStorageSchema &&
		metadata.stateSchema != previousTransferRelearningSQLiteStorageSchema &&
		metadata.stateSchema != previousTransferContinuationSQLiteStorageSchema &&
		metadata.stateSchema != previousTransferTrialStopSQLiteStorageSchema &&
		metadata.stateSchema != previousTransferCohortInvalidationSQLiteStorageSchema &&
		metadata.stateSchema != previousEnhancementGrantSQLiteStorageSchema &&
		metadata.stateSchema != previousScopedTargetCacheSQLiteStorageSchema &&
		metadata.stateSchema != previousSelectorOverridesSQLiteStorageSchema &&
		metadata.stateSchema != previousSpeedPriorSQLiteStorageSchema &&
		metadata.stateSchema != previousUDPTransferSQLiteStorageSchema &&
		metadata.stateSchema != previousInlineCacheSQLiteStorageSchema &&
		metadata.stateSchema != coreStateSQLiteStorageSchema {
		if metadata.stateSchema > coreStateSQLiteStorageSchema {
			return fmt.Errorf("core state: unsupported future storage schema %d", metadata.stateSchema)
		}
		return fmt.Errorf("core state: unsupported storage schema %d", metadata.stateSchema)
	}
	return validateCoreStateMetadataFields(metadata)
}

func validateCoreStateMetadataFields(metadata coreStateDatabaseMetadata) error {
	if err := validateRuntimeHistoryReference(metadata.reference); err != nil {
		return err
	}
	if err := validateSQLiteVersion("metadata", metadata.version); err != nil {
		return err
	}
	if metadata.mutationJournalGeneration == 0 ||
		metadata.mutationJournalGeneration > maxSQLiteIntegerGeneration ||
		metadata.mutationDedupeFloorUnixMS < 0 {
		return errors.New("core state: metadata journal boundary is invalid")
	}
	return nil
}

func readCoreStateRecoveryMetadata(queryer sqliteQueryer) (coreStateRecoveryMetadata, error) {
	var metadata coreStateRecoveryMetadata
	var generation int64
	var journalGeneration int64
	err := queryer.QueryRow(`
SELECT lineage, generation, mutation_journal_generation,
       mutation_dedupe_floor_unix_ms, business_payload
FROM core_state_recovery
WHERE singleton = 1`).Scan(
		&metadata.version.Lineage,
		&generation,
		&journalGeneration,
		&metadata.mutationDedupeFloorUnixMS,
		&metadata.businessPayload,
	)
	if err != nil {
		return coreStateRecoveryMetadata{}, err
	}
	if generation <= 0 || journalGeneration <= 0 {
		return coreStateRecoveryMetadata{}, errors.New("core state: recovery generation is invalid")
	}
	metadata.version.Generation = uint64(generation)
	metadata.mutationJournalGeneration = uint64(journalGeneration)
	return metadata, nil
}

func validateCoreStateRecoveryMetadata(
	recovery coreStateRecoveryMetadata,
	current coreStateDatabaseMetadata,
) error {
	if err := validateSQLiteVersion("recovery", recovery.version); err != nil {
		return err
	}
	if recovery.mutationJournalGeneration == 0 ||
		recovery.mutationJournalGeneration > maxSQLiteIntegerGeneration ||
		recovery.mutationDedupeFloorUnixMS < 0 {
		return errors.New("core state: recovery journal boundary is invalid")
	}
	if !recovery.version.SameLineage(current.version) ||
		recovery.version.Generation >= current.version.Generation {
		return errors.New("core state: recovery version is not an earlier generation of the current lineage")
	}
	limit := maxCoreBusinessStatePayloadBytes
	if current.stateSchema == coreStateSQLiteStorageSchema {
		limit = maxSQLiteBusinessProjectionBytes
	}
	if len(recovery.businessPayload) == 0 || len(recovery.businessPayload) > limit {
		return errors.New("core state: recovery business projection size is invalid")
	}
	return nil
}

func coreStateRecoveryMetadataEqual(left, right coreStateRecoveryMetadata) bool {
	return left.version == right.version &&
		left.mutationJournalGeneration == right.mutationJournalGeneration &&
		left.mutationDedupeFloorUnixMS == right.mutationDedupeFloorUnixMS &&
		bytes.Equal(left.businessPayload, right.businessPayload)
}

func writeCoreStateMetadata(tx *sql.Tx, metadata coreStateDatabaseMetadata) error {
	if err := validateCoreStateMetadata(metadata); err != nil {
		return err
	}
	if _, err := tx.Exec(`
INSERT INTO core_state_meta(
    singleton, state_schema, database_id, storage_schema, lineage, generation,
    mutation_journal_generation, mutation_dedupe_floor_unix_ms
) VALUES (1, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(singleton) DO UPDATE SET
    state_schema = excluded.state_schema,
    database_id = excluded.database_id,
    storage_schema = excluded.storage_schema,
    lineage = excluded.lineage,
    generation = excluded.generation,
    mutation_journal_generation = excluded.mutation_journal_generation,
    mutation_dedupe_floor_unix_ms = excluded.mutation_dedupe_floor_unix_ms`,
		metadata.stateSchema,
		metadata.reference.DatabaseID,
		metadata.reference.SchemaVersion,
		metadata.version.Lineage,
		metadata.version.Generation,
		metadata.mutationJournalGeneration,
		metadata.mutationDedupeFloorUnixMS,
	); err != nil {
		return fmt.Errorf("core state: write metadata: %w", err)
	}
	return nil
}

func coreBusinessStateFromState(state stateFile) coreBusinessStateFile {
	return coreBusinessStateFile{
		LastProfileID: state.LastProfileID,
		Profiles:      state.Profiles,
		RuntimePolicy: state.RuntimePolicy,
		RuleOverlays:  state.RuleOverlays,
		DecisionCache: state.DecisionCache,
	}
}

func stateFromCoreBusinessState(
	business coreBusinessStateFile,
	metadata coreStateDatabaseMetadata,
) stateFile {
	state := emptyState()
	state.RuntimeHistoryRef = metadata.reference
	state.LastProfileID = business.LastProfileID
	state.Profiles = business.Profiles
	state.RuntimePolicy = business.RuntimePolicy
	state.RuleOverlays = business.RuleOverlays
	state.DecisionCache = business.DecisionCache
	state.MutationJournalGeneration = metadata.mutationJournalGeneration
	state.MutationDedupeFloorUnixMS = metadata.mutationDedupeFloorUnixMS
	return state
}

func encodeCoreBusinessState(state stateFile) ([]byte, error) {
	if err := validateEnhancementGrantState(&state); err != nil {
		return nil, err
	}
	// Recovery also encodes the predecessor. Its routing maps must stay frozen
	// while the encoder materializes its private compatibility projection.
	state.RuntimePolicy = cloneStateMap(state.RuntimePolicy)
	state.RoutingPolicy = cloneStateMap(state.RoutingPolicy)
	if err := materializeRoutingPolicyState(&state); err != nil {
		return nil, err
	}
	return encodeCoreBusinessStateV13(coreBusinessStateV13FromState(state))
}

func decodeCoreBusinessState(payload []byte) (coreBusinessStateFileV13, error) {
	business, err := decodeCoreBusinessStateV13(payload)
	if err != nil {
		return coreBusinessStateFileV13{}, err
	}
	if business.EnhancementGrants == nil {
		return coreBusinessStateFileV13{}, ErrEnhancementGrantState
	}
	return business, nil
}

func decodeCoreBusinessStateV12(payload []byte) (coreBusinessStateFile, error) {
	if len(payload) == 0 || len(payload) > maxCoreBusinessStatePayloadBytes {
		return coreBusinessStateFile{}, errors.New("core state: business projection size is invalid")
	}
	var business coreBusinessStateFile
	if err := decodeStrictJSON(payload, &business); err != nil {
		return coreBusinessStateFile{}, fmt.Errorf("core state: decode business projection: %w", err)
	}
	return business, nil
}

func sameMapHeader[K comparable, V any](a, b map[K]V) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return len(a) == len(b) && reflect.ValueOf(a).Pointer() == reflect.ValueOf(b).Pointer()
}

func stateMapEqual[K comparable, V any](a, b map[K]V) bool {
	return sameMapHeader(a, b) || reflect.DeepEqual(a, b)
}

func statePointerEqual[T any](a, b *T) bool {
	return a == b || reflect.DeepEqual(a, b)
}

func coreBusinessStateEqual(left, right stateFile) bool {
	if left.LastProfileID != right.LastProfileID ||
		!statePointerEqual(left.EnhancementGrants, right.EnhancementGrants) ||
		!statePointerEqual(left.RuntimeScopedTargetCache, right.RuntimeScopedTargetCache) ||
		!stateMapEqual(left.RoutingPolicy, right.RoutingPolicy) ||
		(left.RoutingPolicyAuthority != right.RoutingPolicyAuthority && !reflect.DeepEqual(left.RoutingPolicyAuthority, right.RoutingPolicyAuthority)) ||
		!stateMapEqual(left.RuleOverlays, right.RuleOverlays) ||
		!stateMapEqual(left.AppVpnScopes, right.AppVpnScopes) ||
		!statePointerEqual(left.RuntimeTargetLearning, right.RuntimeTargetLearning) ||
		!statePointerEqual(left.RuntimeTemporaryTargetRoutes, right.RuntimeTemporaryTargetRoutes) ||
		!statePointerEqual(left.RuntimePersistentRepairs, right.RuntimePersistentRepairs) ||
		!statePointerEqual(left.RuntimeDNSEvidence, right.RuntimeDNSEvidence) ||
		!stateMapEqual(left.DecisionCache, right.DecisionCache) ||
		len(left.Profiles) != len(right.Profiles) {
		return false
	}
	if sameMapHeader(left.Profiles, right.Profiles) {
		return true
	}
	for profileID, leftProfile := range left.Profiles {
		rightProfile, ok := right.Profiles[profileID]
		if !ok || leftProfile.UpdatedAt != rightProfile.UpdatedAt ||
			leftProfile.ContentRef != rightProfile.ContentRef ||
			!reflect.DeepEqual(leftProfile.Profile, rightProfile.Profile) ||
			!reflect.DeepEqual(leftProfile.Subscription, rightProfile.Subscription) ||
			!reflect.DeepEqual(leftProfile.RepairInputs, rightProfile.RepairInputs) ||
			!reflect.DeepEqual(leftProfile.TransferControls, rightProfile.TransferControls) ||
			!reflect.DeepEqual(leftProfile.SelectorOverrides, rightProfile.SelectorOverrides) ||
			!reflect.DeepEqual(leftProfile.History, rightProfile.History) {
			return false
		}
	}
	return true
}

func loadCoreMutationJournal(
	queryer sqliteQueryer,
	maximumInstalledGeneration uint64,
) (map[string]storedMutationRecord, error) {
	rows, err := queryer.Query(`
SELECT logical_id, operation, fingerprint, payload_sha256, payload, state,
       created_unix_ms, expires_unix_ms, dedupe_until_unix_ms,
       reservation_lineage, reservation_generation,
       terminal_lineage, terminal_generation, completed_unix_ms,
       error_code, error_message, result, result_sha256,
       migrated_profile_source_name, installed_generation
FROM core_mutation_journal
ORDER BY logical_id`)
	if err != nil {
		return nil, fmt.Errorf("core state: list mutation journal: %w", err)
	}
	defer rows.Close()
	journal := make(map[string]storedMutationRecord)
	for rows.Next() {
		logicalID, record, _, err := scanCoreMutationRow(rows, maximumInstalledGeneration)
		if err != nil {
			return nil, err
		}
		journal[logicalID] = record
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("core state: iterate mutation journal: %w", err)
	}
	return journal, nil
}

func loadCoreMutationJournalAtRecovery(
	queryer sqliteQueryer,
	recoveryGeneration uint64,
) (map[string]storedMutationRecord, error) {
	if recoveryGeneration == 0 || recoveryGeneration > maxSQLiteIntegerGeneration {
		return nil, errors.New("core state: recovery mutation generation is invalid")
	}
	journal := make(map[string]storedMutationRecord)
	rows, err := queryer.Query(`
SELECT logical_id, operation, fingerprint, payload_sha256, payload, state,
       created_unix_ms, expires_unix_ms, dedupe_until_unix_ms,
       reservation_lineage, reservation_generation,
       terminal_lineage, terminal_generation, completed_unix_ms,
       error_code, error_message, result, result_sha256,
       migrated_profile_source_name, installed_generation
FROM core_mutation_journal
WHERE installed_generation <= ?
ORDER BY logical_id`, recoveryGeneration)
	if err != nil {
		return nil, fmt.Errorf("core state: list current recovery mutations: %w", err)
	}
	for rows.Next() {
		logicalID, record, _, scanErr := scanCoreMutationRow(rows, recoveryGeneration)
		if scanErr != nil {
			rows.Close()
			return nil, scanErr
		}
		journal[logicalID] = record
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("core state: iterate current recovery mutations: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("core state: close current recovery mutations: %w", err)
	}

	historyRows, err := queryer.Query(`
SELECT logical_id, operation, fingerprint, payload_sha256, payload, state,
       created_unix_ms, expires_unix_ms, dedupe_until_unix_ms,
       reservation_lineage, reservation_generation,
       terminal_lineage, terminal_generation, completed_unix_ms,
       error_code, error_message, result, result_sha256,
       migrated_profile_source_name, installed_generation
FROM core_mutation_journal_history
WHERE installed_generation <= ? AND superseded_generation > ?
ORDER BY logical_id`, recoveryGeneration, recoveryGeneration)
	if err != nil {
		return nil, fmt.Errorf("core state: list preserved recovery mutations: %w", err)
	}
	defer historyRows.Close()
	for historyRows.Next() {
		logicalID, record, _, scanErr := scanCoreMutationRow(historyRows, recoveryGeneration)
		if scanErr != nil {
			return nil, scanErr
		}
		if _, duplicate := journal[logicalID]; duplicate {
			return nil, fmt.Errorf("core state: duplicate recovery mutation %q", logicalID)
		}
		journal[logicalID] = record
	}
	if err := historyRows.Err(); err != nil {
		return nil, fmt.Errorf("core state: iterate preserved recovery mutations: %w", err)
	}
	return journal, nil
}

type coreMutationRowScanner interface {
	Scan(dest ...any) error
}

func scanCoreMutationRow(
	scanner coreMutationRowScanner,
	maximumInstalledGeneration uint64,
) (string, storedMutationRecord, uint64, error) {
	var logicalID string
	var operation string
	var record storedMutationRecord
	var payload []byte
	var result []byte
	var reservationGeneration int64
	var terminalGeneration int64
	var installedGeneration int64
	if err := scanner.Scan(
		&logicalID,
		&operation,
		&record.Fingerprint,
		&record.PayloadSHA256,
		&payload,
		&record.State,
		&record.CreatedUnixMS,
		&record.ExpiresUnixMS,
		&record.DedupeUntilUnixMS,
		&record.ReservationVersion.Lineage,
		&reservationGeneration,
		&record.TerminalVersion.Lineage,
		&terminalGeneration,
		&record.CompletedUnixMS,
		&record.ErrorCode,
		&record.Error,
		&result,
		&record.ResultSHA256,
		&record.MigratedProfileSourceName,
		&installedGeneration,
	); err != nil {
		return "", storedMutationRecord{}, 0, fmt.Errorf("core state: scan mutation journal: %w", err)
	}
	if reservationGeneration <= 0 || terminalGeneration < 0 ||
		installedGeneration <= 0 || uint64(installedGeneration) > maximumInstalledGeneration {
		return "", storedMutationRecord{}, 0, fmt.Errorf(
			"core state: mutation %q has invalid stored generation",
			logicalID,
		)
	}
	record.Operation = CoreMutationOperation(operation)
	record.Payload = json.RawMessage(payload)
	if len(result) != 0 {
		record.Result = json.RawMessage(result)
	}
	record.ReservationVersion.Generation = uint64(reservationGeneration)
	record.TerminalVersion.Generation = uint64(terminalGeneration)
	return logicalID, record, uint64(installedGeneration), nil
}

func syncCoreMutationJournal(
	tx *sql.Tx,
	before map[string]storedMutationRecord,
	after map[string]storedMutationRecord,
	installedGeneration uint64,
	gcDeletions *[]coreMutationGCDeletion,
) error {
	identities := make(map[string]struct{}, len(before)+len(after))
	for logicalID := range before {
		identities[logicalID] = struct{}{}
	}
	for logicalID := range after {
		identities[logicalID] = struct{}{}
	}
	ordered := make([]string, 0, len(identities))
	for logicalID := range identities {
		ordered = append(ordered, logicalID)
	}
	sort.Strings(ordered)
	for _, logicalID := range ordered {
		previous, existed := before[logicalID]
		next, retained := after[logicalID]
		if existed && retained && coreMutationRecordEqual(previous, next) {
			continue
		}
		if existed {
			persisted, _, err := readCoreMutationRecord(
				tx,
				logicalID,
				installedGeneration-1,
			)
			if err != nil {
				return fmt.Errorf("core state: read mutation %q predecessor: %w", logicalID, err)
			}
			if !coreMutationRecordEqual(persisted, previous) {
				return fmt.Errorf("core state: mutation %q predecessor differs from the transaction baseline", logicalID)
			}
		} else if retained {
			var count int
			if err := tx.QueryRow(
				"SELECT COUNT(*) FROM core_mutation_journal WHERE logical_id = ?",
				logicalID,
			).Scan(&count); err != nil {
				return fmt.Errorf("core state: inspect new mutation %q: %w", logicalID, err)
			}
			if count != 0 {
				return fmt.Errorf("core state: new mutation %q already exists", logicalID)
			}
		}
		if existed && (!retained || !coreMutationRecordEqual(previous, next)) {
			if err := preserveCoreMutationForRecovery(
				tx,
				logicalID,
				installedGeneration,
			); err != nil {
				return err
			}
		}
		if !retained {
			if !terminalCoreMutationGC(previous.State) {
				return errors.New("Core GC cannot remove a nonterminal current identity")
			}
			if err := captureCoreMutationGCDeletion(tx, "core_mutation_journal", logicalID, gcDeletions); err != nil {
				return err
			}
			result, err := tx.Exec(
				"DELETE FROM core_mutation_journal WHERE logical_id = ?",
				logicalID,
			)
			if err != nil {
				return fmt.Errorf("core state: delete mutation %q: %w", logicalID, err)
			}
			if rows, err := result.RowsAffected(); err != nil || rows != 1 {
				return fmt.Errorf("core state: delete mutation %q affected %d rows: %w", logicalID, rows, err)
			}
			continue
		}
		if err := upsertCoreMutationRecord(tx, logicalID, next, installedGeneration); err != nil {
			return err
		}
	}
	return nil
}

func replaceCoreRecoveryCheckpoint(
	tx *sql.Tx,
	state stateFile,
	version model.StateVersion,
	expectedHistoryRows int,
	expectedPayload []byte,
) error {
	if err := validateSQLiteVersion("recovery", version); err != nil {
		return err
	}
	var payload []byte
	if err := tx.QueryRow(
		"SELECT payload FROM core_business_state WHERE singleton = 1",
	).Scan(&payload); err != nil {
		return fmt.Errorf("core state: read business recovery predecessor: %w", err)
	}
	if !bytes.Equal(payload, expectedPayload) {
		return errors.New("core state: business predecessor differs from the transaction baseline")
	}
	deletedHistory, err := tx.Exec("DELETE FROM core_mutation_journal_history")
	if err != nil {
		return fmt.Errorf("core state: clear obsolete journal recovery history: %w", err)
	}
	if count, err := deletedHistory.RowsAffected(); err != nil || count != int64(expectedHistoryRows) {
		return fmt.Errorf("core state: exact history deletion count %d: %w", count, err)
	}
	if _, err := tx.Exec(`
INSERT INTO core_state_recovery(
    singleton, lineage, generation, mutation_journal_generation,
    mutation_dedupe_floor_unix_ms, business_payload
) VALUES (1, ?, ?, ?, ?, ?)
ON CONFLICT(singleton) DO UPDATE SET
    lineage = excluded.lineage,
    generation = excluded.generation,
    mutation_journal_generation = excluded.mutation_journal_generation,
    mutation_dedupe_floor_unix_ms = excluded.mutation_dedupe_floor_unix_ms,
    business_payload = excluded.business_payload`,
		version.Lineage,
		version.Generation,
		state.MutationJournalGeneration,
		state.MutationDedupeFloorUnixMS,
		payload,
	); err != nil {
		return fmt.Errorf("core state: write recovery checkpoint: %w", err)
	}
	return nil
}

func readCoreMutationRecord(
	queryer sqliteQueryer,
	logicalID string,
	maximumInstalledGeneration uint64,
) (storedMutationRecord, uint64, error) {
	row := queryer.QueryRow(`
SELECT logical_id, operation, fingerprint, payload_sha256, payload, state,
       created_unix_ms, expires_unix_ms, dedupe_until_unix_ms,
       reservation_lineage, reservation_generation,
       terminal_lineage, terminal_generation, completed_unix_ms,
       error_code, error_message, result, result_sha256,
       migrated_profile_source_name, installed_generation
FROM core_mutation_journal
WHERE logical_id = ?`, logicalID)
	storedLogicalID, record, installedGeneration, err := scanCoreMutationRow(
		row,
		maximumInstalledGeneration,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return storedMutationRecord{}, 0, sql.ErrNoRows
	}
	if err != nil {
		return storedMutationRecord{}, 0, err
	}
	if storedLogicalID != logicalID {
		return storedMutationRecord{}, 0, errors.New("core state: mutation lookup returned a different identity")
	}
	return record, installedGeneration, nil
}

func preserveCoreMutationForRecovery(
	tx *sql.Tx,
	logicalID string,
	supersededGeneration uint64,
) error {
	var recoveryGeneration int64
	if err := tx.QueryRow(
		"SELECT generation FROM core_state_recovery WHERE singleton = 1",
	).Scan(&recoveryGeneration); errors.Is(err, sql.ErrNoRows) {
		return nil
	} else if err != nil {
		return fmt.Errorf("core state: read recovery generation: %w", err)
	}
	var installedGeneration int64
	if err := tx.QueryRow(
		"SELECT installed_generation FROM core_mutation_journal WHERE logical_id = ?",
		logicalID,
	).Scan(&installedGeneration); err != nil {
		return fmt.Errorf("core state: inspect mutation %q recovery witness: %w", logicalID, err)
	}
	if installedGeneration > recoveryGeneration {
		return nil
	}
	if supersededGeneration <= uint64(installedGeneration) ||
		supersededGeneration > maxSQLiteIntegerGeneration {
		return fmt.Errorf("core state: mutation %q has invalid recovery successor", logicalID)
	}
	var exists int
	if err := tx.QueryRow(
		"SELECT COUNT(*) FROM core_mutation_journal_history WHERE logical_id = ?",
		logicalID,
	).Scan(&exists); err != nil {
		return fmt.Errorf("core state: inspect mutation %q recovery history: %w", logicalID, err)
	}
	if exists != 0 {
		return nil
	}
	result, err := tx.Exec(`
INSERT INTO core_mutation_journal_history(
    logical_id, operation, fingerprint, payload_sha256, payload, state,
    created_unix_ms, expires_unix_ms, dedupe_until_unix_ms,
    reservation_lineage, reservation_generation,
    terminal_lineage, terminal_generation, completed_unix_ms,
    error_code, error_message, result, result_sha256,
    migrated_profile_source_name, installed_generation, superseded_generation
)
SELECT logical_id, operation, fingerprint, payload_sha256, payload, state,
       created_unix_ms, expires_unix_ms, dedupe_until_unix_ms,
       reservation_lineage, reservation_generation,
       terminal_lineage, terminal_generation, completed_unix_ms,
       error_code, error_message, result, result_sha256,
       migrated_profile_source_name, installed_generation, ?
FROM core_mutation_journal
WHERE logical_id = ?`,
		supersededGeneration,
		logicalID,
	)
	if err != nil {
		return fmt.Errorf("core state: preserve mutation %q for recovery: %w", logicalID, err)
	}
	if rows, err := result.RowsAffected(); err != nil || rows != 1 {
		return fmt.Errorf("core state: preserve mutation %q affected %d rows: %w", logicalID, rows, err)
	}
	return nil
}

func upsertCoreMutationRecord(
	tx *sql.Tx,
	logicalID string,
	record storedMutationRecord,
	installedGeneration uint64,
) error {
	if record.ReservationVersion.Generation == 0 ||
		record.ReservationVersion.Generation > maxSQLiteIntegerGeneration ||
		record.TerminalVersion.Generation > maxSQLiteIntegerGeneration ||
		installedGeneration == 0 || installedGeneration > maxSQLiteIntegerGeneration {
		return fmt.Errorf("core state: mutation %q generation is outside SQLite range", logicalID)
	}
	payload := []byte(record.Payload)
	if payload == nil {
		payload = []byte{}
	}
	result := []byte(record.Result)
	if result == nil {
		result = []byte{}
	}
	if _, err := tx.Exec(`
INSERT INTO core_mutation_journal(
    logical_id, operation, fingerprint, payload_sha256, payload, state,
    created_unix_ms, expires_unix_ms, dedupe_until_unix_ms,
    reservation_lineage, reservation_generation,
    terminal_lineage, terminal_generation, completed_unix_ms,
    error_code, error_message, result, result_sha256,
    migrated_profile_source_name, installed_generation
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(logical_id) DO UPDATE SET
    operation = excluded.operation,
    fingerprint = excluded.fingerprint,
    payload_sha256 = excluded.payload_sha256,
    payload = excluded.payload,
    state = excluded.state,
    created_unix_ms = excluded.created_unix_ms,
    expires_unix_ms = excluded.expires_unix_ms,
    dedupe_until_unix_ms = excluded.dedupe_until_unix_ms,
    reservation_lineage = excluded.reservation_lineage,
    reservation_generation = excluded.reservation_generation,
    terminal_lineage = excluded.terminal_lineage,
    terminal_generation = excluded.terminal_generation,
    completed_unix_ms = excluded.completed_unix_ms,
    error_code = excluded.error_code,
    error_message = excluded.error_message,
    result = excluded.result,
    result_sha256 = excluded.result_sha256,
    migrated_profile_source_name = excluded.migrated_profile_source_name,
    installed_generation = excluded.installed_generation`,
		logicalID,
		string(record.Operation),
		record.Fingerprint,
		record.PayloadSHA256,
		payload,
		record.State,
		record.CreatedUnixMS,
		record.ExpiresUnixMS,
		record.DedupeUntilUnixMS,
		record.ReservationVersion.Lineage,
		record.ReservationVersion.Generation,
		record.TerminalVersion.Lineage,
		record.TerminalVersion.Generation,
		record.CompletedUnixMS,
		record.ErrorCode,
		record.Error,
		result,
		record.ResultSHA256,
		record.MigratedProfileSourceName,
		installedGeneration,
	); err != nil {
		return fmt.Errorf("core state: upsert mutation %q: %w", logicalID, err)
	}
	return nil
}

func sortedCoreMutationIDs(journal map[string]storedMutationRecord) []string {
	logicalIDs := make([]string, 0, len(journal))
	for logicalID := range journal {
		logicalIDs = append(logicalIDs, logicalID)
	}
	sort.Strings(logicalIDs)
	return logicalIDs
}

// The canonical payload and result digests are the immutable identities of
// the two potentially large byte slices. Comparing them keeps a one-row
// receipt update proportional to journal cardinality instead of rescanning up
// to 64 MiB of payload bytes; all mutation ingress paths validate those
// digests before records reach this storage boundary.
func coreMutationRecordEqual(left, right storedMutationRecord) bool {
	return left.Operation == right.Operation &&
		left.Fingerprint == right.Fingerprint &&
		left.PayloadSHA256 == right.PayloadSHA256 &&
		len(left.Payload) == len(right.Payload) &&
		left.State == right.State &&
		left.CreatedUnixMS == right.CreatedUnixMS &&
		left.ExpiresUnixMS == right.ExpiresUnixMS &&
		left.DedupeUntilUnixMS == right.DedupeUntilUnixMS &&
		left.ReservationVersion == right.ReservationVersion &&
		left.TerminalVersion == right.TerminalVersion &&
		left.CompletedUnixMS == right.CompletedUnixMS &&
		left.ErrorCode == right.ErrorCode &&
		left.Error == right.Error &&
		left.ResultSHA256 == right.ResultSHA256 &&
		len(left.Result) == len(right.Result) &&
		left.MigratedProfileSourceName == right.MigratedProfileSourceName
}

func coreMutationJournalEqual(
	left map[string]storedMutationRecord,
	right map[string]storedMutationRecord,
) bool {
	if sameMapHeader(left, right) {
		return true
	}
	if len(left) != len(right) {
		return false
	}
	for logicalID, leftRecord := range left {
		rightRecord, ok := right[logicalID]
		if !ok || !coreMutationRecordEqual(leftRecord, rightRecord) {
			return false
		}
	}
	return true
}

func requireEmptyCoreStateRows(queryer sqliteQueryer) error {
	for _, table := range []string{
		"core_business_state",
		"core_mutation_journal",
		"core_state_recovery",
		"core_mutation_journal_history",
		"core_mutation_gc_witnesses",
		"core_speed_prior",
		"core_interaction_prior",
		"core_opening_prior",
		"core_target_evidence",
	} {
		var count int
		if err := queryer.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); err != nil {
			return fmt.Errorf("core state: inspect %s: %w", table, err)
		}
		if count != 0 {
			return fmt.Errorf("core state: %s contains rows without metadata", table)
		}
	}
	return nil
}

func requireNoRuntimeHistoryPending(queryer sqliteQueryer) error {
	var metadataCount int
	if err := queryer.QueryRow("SELECT COUNT(*) FROM runtime_history_pending_meta").Scan(&metadataCount); err != nil {
		return fmt.Errorf("core state: inspect pending runtime metadata: %w", err)
	}
	var profileCount int
	if err := queryer.QueryRow("SELECT COUNT(*) FROM runtime_history_pending_profiles").Scan(&profileCount); err != nil {
		return fmt.Errorf("core state: inspect pending runtime profiles: %w", err)
	}
	if metadataCount != 0 || profileCount != 0 {
		return errRuntimeHistoryPending
	}
	return nil
}

func coreStatePayloadSHA256(payload []byte) string {
	// Kept local to the storage package for tests and diagnostics; callers do
	// not persist a second payload identity beside SQLite's transactional row.
	return sha256Hex(bytes.Clone(payload))
}
