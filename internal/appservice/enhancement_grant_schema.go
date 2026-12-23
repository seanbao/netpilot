package appservice

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

// Every supported predecessor (12..32) converges through this one transaction.
// Current and recovery projections, metadata and later runtime/journal checks
// commit together. Migration never creates a record or interprets old policy
// adoption/candidates as consent; only pending desired metadata is added.
func migrateCoreStateEnhancementTransaction(tx *sql.Tx, metadata coreStateDatabaseMetadata, payload []byte) ([]byte, error) {
	rows := make(targetEvidenceRows)
	convert := func(old []byte, owner coreStateDatabaseMetadata) ([]byte, error) {
		var fields map[string]json.RawMessage
		if validateProfileBackupJSON(old) != nil || json.Unmarshal(old, &fields) != nil || fields == nil {
			return nil, ErrEnhancementGrantState
		}
		hasExplicitGrants := metadata.stateSchema >= previousScopedTargetCacheSQLiteStorageSchema
		if _, present := fields["enhancement_grants"]; present && !hasExplicitGrants {
			return nil, errors.New("core state: pre28 projection cannot declare enhancement grants")
		}
		if _, present := fields["runtime_scoped_target_cache"]; present && metadata.stateSchema == previousScopedTargetCacheSQLiteStorageSchema {
			return nil, errors.New("core state: schema28 cannot declare scoped target cache")
		}
		var business coreBusinessStateFileV13
		var err error
		switch {
		case hasExplicitGrants:
			business, err = decodeCoreBusinessState(old)
		case metadata.stateSchema == legacyCoreStateSQLiteStorageSchema:
			legacy, decodeErr := decodeCoreBusinessStateV12(old)
			if decodeErr != nil {
				return nil, decodeErr
			}
			business, err = migrateCoreBusinessState12To13(legacy)
		default:
			business, err = decodeCoreBusinessStateV13(old)
		}
		if err != nil {
			return nil, err
		}
		for _, profile := range business.Profiles {
			if owner.stateSchema < previousInlineCacheSQLiteStorageSchema && profile.TransferControls != nil {
				for _, t := range profile.TransferControls.Paused {
					if t.Protocol != "tcp" {
						return nil, errors.New("core state: pre32 projection cannot declare UDP transfer controls")
					}
				}
			}
			if owner.stateSchema < previousSpeedPriorSQLiteStorageSchema && profile.SelectorOverrides != nil {
				return nil, errors.New("core state: pre30 projection cannot declare selector overrides")
			}
		}
		if c := business.RuntimeScopedTargetCache; owner.stateSchema < previousInlineCacheSQLiteStorageSchema && c != nil {
			oldEntries := append([]runtimeEnhancementTargetCacheStoredEntry(nil), c.Entries...)
			if c.Saved != nil {
				oldEntries = append(oldEntries, c.Saved.Entries...)
			}
			for _, e := range oldEntries {
				if e.UDPTransfer != nil {
					return nil, errors.New("core state: pre32 projection cannot declare UDP transfers")
				}
			}
		}
		state := stateFromCoreBusinessStateV13(business, owner)
		if !hasExplicitGrants {
			materializeEnhancementGrantState(&state)
		}
		// Validate the entire persisted business candidate at its own version,
		// not merely JSON syntax. Recovery owns no current runtime history or
		// fabricated receipts here; those have separate indexed read validators.
		if err := validateCoreStateCandidate(&state, owner.version, coreProfileContentPersisted, false); err != nil {
			return nil, err
		}
		if hasExplicitGrants && business.RuntimeScopedTargetCache == nil && (business.RuntimeTargetLearning == nil || len(business.RuntimeTargetLearning.RecentEvents) == 0) {
			return append([]byte(nil), old...), nil
		}
		return rows.encode(coreBusinessStateV13FromState(state))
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
	if err := syncTargetEvidence(tx, nil, rows, nil, nil); err != nil {
		return nil, err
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
