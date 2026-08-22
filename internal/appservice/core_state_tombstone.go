package appservice

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	coreStateTombstoneStorage  = "core_sqlite"
	maxCoreStateTombstoneBytes = 1024
)

// coreStateTombstone is a one-way installation witness, not a second state
// authority. Once the SQLite authority is installed, the former JSON pathname contains
// only this database identity. Losing the SQLite file therefore fails closed
// instead of resurrecting an arbitrarily stale migration snapshot.
type coreStateTombstone struct {
	SchemaVersion int    `json:"schema_version"`
	Storage       string `json:"storage"`
	DatabaseID    string `json:"database_id"`
}

func inspectCoreStateTombstone(dataDir string) (*coreStateTombstone, error) {
	path := filepath.Join(dataDir, stateFileName)
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("initialize: inspect Core state tombstone: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, errors.New("initialize: Core state witness must be a regular file")
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return nil, fmt.Errorf("initialize: secure Core state tombstone: %w", err)
	}
	if info.Size() <= 0 || info.Size() > maxCoreStateTombstoneBytes {
		return nil, nil
	}
	raw, err := readFileBounded(path, maxCoreStateTombstoneBytes)
	if err != nil {
		return nil, fmt.Errorf("initialize: read Core state tombstone: %w", err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		// A corrupt legacy snapshot still belongs to the legacy current/previous
		// recovery path. It cannot be mistaken for an installation witness.
		return nil, nil
	}
	var schemaVersion int
	if encoded, ok := fields["schema_version"]; !ok || json.Unmarshal(encoded, &schemaVersion) != nil {
		return nil, nil
	}
	// Schema 13 introduced the one-way SQLite witness. An older supported
	// witness must remain authoritative during upgrade, especially if its DB
	// has gone missing; treating it as legacy JSON could resurrect stale data.
	if schemaVersion < previousCoreStateSQLiteStorageSchema {
		return nil, nil
	}
	if schemaVersion > coreStateSQLiteStorageSchema {
		return nil, fmt.Errorf(
			"initialize: %w: got Core witness schema %d, support up to %d",
			errFutureStateSchema,
			schemaVersion,
			coreStateSQLiteStorageSchema,
		)
	}
	var tombstone coreStateTombstone
	if err := decodeStrictJSON(raw, &tombstone); err != nil {
		return nil, fmt.Errorf(
			"initialize: %w: schema-%d JSON is not a valid Core state tombstone: %v",
			errFutureStateSchema,
			coreStateSQLiteStorageSchema,
			err,
		)
	}
	if tombstone.Storage != coreStateTombstoneStorage {
		return nil, errors.New("initialize: Core state tombstone storage is invalid")
	}
	reference := runtimeHistoryReference{
		SchemaVersion: runtimeHistoryStorageSchema,
		DatabaseID:    tombstone.DatabaseID,
	}
	if err := validateRuntimeHistoryReference(reference); err != nil {
		return nil, fmt.Errorf("initialize: Core state tombstone: %w", err)
	}
	return &tombstone, nil
}

func ensureCoreStateTombstone(
	dataDir string,
	reference runtimeHistoryReference,
	existing *coreStateTombstone,
) error {
	if err := validateRuntimeHistoryReference(reference); err != nil {
		return err
	}
	want := coreStateTombstone{
		SchemaVersion: coreStateSQLiteStorageSchema,
		Storage:       coreStateTombstoneStorage,
		DatabaseID:    reference.DatabaseID,
	}
	if existing != nil && (existing.DatabaseID != want.DatabaseID ||
		existing.Storage != want.Storage || existing.SchemaVersion < previousCoreStateSQLiteStorageSchema ||
		existing.SchemaVersion > want.SchemaVersion) {
		return errors.New("initialize: Core state tombstone names a different database")
	}
	if existing == nil || existing.SchemaVersion < want.SchemaVersion {
		raw, err := json.Marshal(want)
		if err != nil {
			return fmt.Errorf("initialize: encode Core state tombstone: %w", err)
		}
		raw = append(raw, '\n')
		if err := atomicWriteFile(
			filepath.Join(dataDir, stateFileName),
			raw,
			0o600,
		); err != nil {
			return fmt.Errorf("initialize: install Core state tombstone: %w", err)
		}
	}
	previousPath := filepath.Join(dataDir, stateFileName) + ".prev"
	if info, err := os.Lstat(previousPath); err == nil {
		if info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
			return errors.New("initialize: legacy previous snapshot is a directory")
		}
		if err := os.Remove(previousPath); err != nil {
			return fmt.Errorf("initialize: retire legacy previous snapshot: %w", err)
		}
		if err := syncDirectory(dataDir); err != nil {
			return fmt.Errorf("initialize: sync retired legacy snapshot: %w", err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("initialize: inspect legacy previous snapshot: %w", err)
	}
	return nil
}
