package appservice

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

// Every supported predecessor (12..28) converges through this one transaction.
// Current and recovery projections, metadata and later runtime/journal checks
// commit together. Migration never creates a record or interprets old policy
// adoption/candidates as consent; only pending desired metadata is added.
func migrateCoreStateEnhancementTransaction(tx *sql.Tx, metadata coreStateDatabaseMetadata, payload []byte) ([]byte, error) {
	convert := func(old []byte, owner coreStateDatabaseMetadata) ([]byte, error) {
		var fields map[string]json.RawMessage
		if validateProfileBackupJSON(old) != nil || json.Unmarshal(old, &fields) != nil || fields == nil {
			return nil, ErrEnhancementGrantState
		}
		if metadata.stateSchema == previousScopedTargetCacheSQLiteStorageSchema {
			// Schema28 already owns explicit grants. Preserve its exact business
			// bytes and records; absent/null grants cannot fall back to pre28
			// materialization, and the new raw cache cannot be smuggled backward.
			if _, present := fields["runtime_scoped_target_cache"]; present {
				return nil, errors.New("core state: schema28 cannot declare scoped target cache")
			}
			business, err := decodeCoreBusinessState(old)
			if err != nil {
				return nil, err
			}
			state := stateFromCoreBusinessStateV13(business, owner)
			if err := validateCoreStateCandidate(&state, owner.version, coreProfileContentPersisted, false); err != nil {
				return nil, err
			}
			return append([]byte(nil), old...), nil
		}
		if _, present := fields["enhancement_grants"]; present {
			return nil, errors.New("core state: pre28 projection cannot declare enhancement grants")
		}
		var business coreBusinessStateFileV13
		var err error
		if metadata.stateSchema == legacyCoreStateSQLiteStorageSchema {
			legacy, decodeErr := decodeCoreBusinessStateV12(old)
			if decodeErr != nil {
				return nil, decodeErr
			}
			business, err = migrateCoreBusinessState12To13(legacy)
		} else {
			business, err = decodeCoreBusinessStateV13(old)
		}
		if err != nil {
			return nil, err
		}
		state := stateFromCoreBusinessStateV13(business, owner)
		materializeEnhancementGrantState(&state)
		// Validate the entire persisted business candidate at its own version,
		// not merely JSON syntax. Recovery owns no current runtime history or
		// fabricated receipts here; those have separate indexed read validators.
		if err := validateCoreStateCandidate(&state, owner.version, coreProfileContentPersisted, false); err != nil {
			return nil, err
		}
		return encodeCoreBusinessStateV13(coreBusinessStateV13FromState(state))
	}
	current, err := convert(payload, metadata)
	if err != nil {
		return nil, fmt.Errorf("core state: migrate current enhancement metadata: %w", err)
	}
	recovery, recoveryErr := readCoreStateRecoveryMetadata(tx)
	if recoveryErr != nil && !errors.Is(recoveryErr, sql.ErrNoRows) {
		return nil, recoveryErr
	}
	if recoveryErr == nil {
		if err := validateCoreStateRecoveryMetadata(recovery, metadata); err != nil {
			return nil, err
		}
		recoveryOwner := metadata
		recoveryOwner.version = recovery.version
		recoveryOwner.mutationJournalGeneration = recovery.mutationJournalGeneration
		recoveryOwner.mutationDedupeFloorUnixMS = recovery.mutationDedupeFloorUnixMS
		converted, err := convert(recovery.businessPayload, recoveryOwner)
		if err != nil {
			return nil, fmt.Errorf("core state: migrate recovery enhancement metadata: %w", err)
		}
		if _, err := tx.Exec("UPDATE core_state_recovery SET business_payload = ? WHERE singleton = 1", converted); err != nil {
			return nil, err
		}
	}
	result, err := tx.Exec("UPDATE core_business_state SET payload = ? WHERE singleton = 1", current)
	if err != nil {
		return nil, err
	}
	if rows, err := result.RowsAffected(); err != nil || rows != 1 {
		return nil, ErrEnhancementGrantState
	}
	result, err = tx.Exec("UPDATE core_state_meta SET state_schema = ? WHERE singleton = 1 AND state_schema = ? AND lineage = ? AND generation = ?", coreStateSQLiteStorageSchema, metadata.stateSchema, metadata.version.Lineage, metadata.version.Generation)
	if err != nil {
		return nil, err
	}
	if rows, err := result.RowsAffected(); err != nil || rows != 1 {
		return nil, errors.New("core state: enhancement migration lost its metadata owner")
	}
	return current, nil
}
