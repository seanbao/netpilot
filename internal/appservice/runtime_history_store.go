package appservice

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/seanbao/netpilot/internal/model"
)

const (
	runtimeHistoryStorageSchema = 1
	runtimeHistoryDatabaseName  = "netpilot-runtime-history.sqlite3"
)

var (
	errRuntimeHistoryUninitialized = errors.New("runtime history database is uninitialized")
	errRuntimeHistoryIdentity      = errors.New("runtime history database identity does not match state")
	errRuntimeHistoryPending       = errors.New("runtime history pending transaction is inconsistent")
)

// runtimeHistoryTransactionError means a SQLite COMMIT was attempted, so its
// outcome cannot safely be treated as a definite rollback. The state layer
// decides whether that transaction was merely staging work or the authoritative
// commit for the current logical mutation.
type runtimeHistoryTransactionError struct {
	operation string
	err       error
}

func (e *runtimeHistoryTransactionError) Error() string {
	return fmt.Sprintf("runtime history: %s transaction may be installed: %v", e.operation, e.err)
}

func (e *runtimeHistoryTransactionError) Unwrap() error {
	return e.err
}

func runtimeHistoryTransactionMayHaveCommitted(err error) bool {
	var transactionErr *runtimeHistoryTransactionError
	return errors.As(err, &transactionErr)
}

type runtimeHistoryReference struct {
	SchemaVersion int    `json:"schema_version"`
	DatabaseID    string `json:"database_id"`
}

type runtimeHistoryProfile struct {
	Observations                    []model.RuntimeObservation `json:"observations,omitempty"`
	MetricSamples                   []model.MetricSample       `json:"metric_samples,omitempty"`
	MetricSampleRetentionSaturated  bool                       `json:"metric_sample_retention_saturated,omitempty"`
	RuntimeChanges                  []model.RuntimeChange      `json:"runtime_changes,omitempty"`
	RuntimeChangeRetentionSaturated bool                       `json:"runtime_change_retention_saturated,omitempty"`
	RuntimeChangeSequence           uint64                     `json:"runtime_change_sequence,omitempty"`
}

type runtimeHistorySnapshot struct {
	Profiles map[string]runtimeHistoryProfile
}

type runtimeHistoryDelta struct {
	Profiles             map[string]*runtimeHistoryProfile
	ChangedFields        map[string]runtimeHistoryProfileFields
	ObservationBaselines map[string][]model.RuntimeObservation
}

type runtimeHistoryProfileFields uint8

const (
	runtimeHistoryObservationsChanged runtimeHistoryProfileFields = 1 << iota
	runtimeHistoryMetricsChanged
	runtimeHistoryChangesChanged
	runtimeHistoryAllFieldsChanged = runtimeHistoryObservationsChanged |
		runtimeHistoryMetricsChanged |
		runtimeHistoryChangesChanged
)

type runtimeHistoryStore interface {
	Initialize(
		reference runtimeHistoryReference,
		snapshot runtimeHistorySnapshot,
		version model.StateVersion,
	) error
	ReconcilePending(
		reference runtimeHistoryReference,
		businessVersion model.StateVersion,
	) error
	Load(
		reference runtimeHistoryReference,
	) (runtimeHistorySnapshot, model.StateVersion, error)
	Commit(
		reference runtimeHistoryReference,
		delta runtimeHistoryDelta,
		version model.StateVersion,
	) error
	Prepare(
		reference runtimeHistoryReference,
		delta runtimeHistoryDelta,
		version model.StateVersion,
	) error
	PrepareReset(
		reference runtimeHistoryReference,
		snapshot runtimeHistorySnapshot,
		version model.StateVersion,
	) error
	Promote(
		reference runtimeHistoryReference,
		version model.StateVersion,
	) error
	DiscardPending(reference runtimeHistoryReference) error
	Reset(
		reference runtimeHistoryReference,
		snapshot runtimeHistorySnapshot,
		version model.StateVersion,
	) error
	Close() error
}

func newRuntimeHistoryReference() (runtimeHistoryReference, error) {
	var identity [16]byte
	if _, err := rand.Read(identity[:]); err != nil {
		return runtimeHistoryReference{}, fmt.Errorf("runtime history: generate database identity: %w", err)
	}
	return runtimeHistoryReference{
		SchemaVersion: runtimeHistoryStorageSchema,
		DatabaseID:    "runtime_history_" + hex.EncodeToString(identity[:]),
	}, nil
}

func validateRuntimeHistoryReference(reference runtimeHistoryReference) error {
	if reference.SchemaVersion != runtimeHistoryStorageSchema {
		return fmt.Errorf(
			"runtime history: unsupported storage schema %d",
			reference.SchemaVersion,
		)
	}
	const prefix = "runtime_history_"
	if !strings.HasPrefix(reference.DatabaseID, prefix) ||
		len(reference.DatabaseID) != len(prefix)+32 {
		return fmt.Errorf("runtime history: database identity is invalid")
	}
	decoded, err := hex.DecodeString(strings.TrimPrefix(reference.DatabaseID, prefix))
	if err != nil || len(decoded) != 16 || allZeroBytes(decoded) {
		return fmt.Errorf("runtime history: database identity is invalid")
	}
	return nil
}

func allZeroBytes(value []byte) bool {
	for _, item := range value {
		if item != 0 {
			return false
		}
	}
	return true
}

func runtimeHistoryFromState(state stateFile) runtimeHistorySnapshot {
	profiles := make(map[string]runtimeHistoryProfile)
	for profileID := range runtimeHistoryProfileIDs(state) {
		profile := runtimeHistoryProfileFromState(state, profileID)
		if runtimeHistoryProfileIsEmpty(profile) {
			continue
		}
		profiles[profileID] = profile
	}
	return runtimeHistorySnapshot{Profiles: profiles}
}

func runtimeHistoryProfileIDs(state stateFile) map[string]struct{} {
	profiles := make(map[string]struct{})
	for profileID := range state.Observations {
		profiles[profileID] = struct{}{}
	}
	for profileID := range state.MetricSamples {
		profiles[profileID] = struct{}{}
	}
	for profileID := range state.MetricSampleRetentionSaturated {
		profiles[profileID] = struct{}{}
	}
	for profileID := range state.RuntimeChanges {
		profiles[profileID] = struct{}{}
	}
	for profileID := range state.RuntimeChangeRetentionSaturated {
		profiles[profileID] = struct{}{}
	}
	for profileID := range state.RuntimeChangeSequence {
		profiles[profileID] = struct{}{}
	}
	return profiles
}

func runtimeHistoryProfileFromState(state stateFile, profileID string) runtimeHistoryProfile {
	return cloneRuntimeHistoryProfile(runtimeHistoryProfileViewFromState(state, profileID))
}

// runtimeHistoryProfileViewFromState is a transaction-local, read-only view.
// Delta detection must not clone every retained history merely to prove that a
// business or receipt-only commit left it unchanged.
func runtimeHistoryProfileViewFromState(state stateFile, profileID string) runtimeHistoryProfile {
	return runtimeHistoryProfile{
		Observations:                    state.Observations[profileID],
		MetricSamples:                   state.MetricSamples[profileID],
		MetricSampleRetentionSaturated:  state.MetricSampleRetentionSaturated[profileID],
		RuntimeChanges:                  state.RuntimeChanges[profileID],
		RuntimeChangeRetentionSaturated: state.RuntimeChangeRetentionSaturated[profileID],
		RuntimeChangeSequence:           state.RuntimeChangeSequence[profileID],
	}
}

func runtimeHistoryProfileIsEmpty(profile runtimeHistoryProfile) bool {
	return len(profile.Observations) == 0 &&
		len(profile.MetricSamples) == 0 &&
		!profile.MetricSampleRetentionSaturated &&
		len(profile.RuntimeChanges) == 0 &&
		!profile.RuntimeChangeRetentionSaturated &&
		profile.RuntimeChangeSequence == 0
}

func runtimeHistoryDeltaBetween(before, after stateFile) runtimeHistoryDelta {
	return buildRuntimeHistoryDelta(before, after, false)
}

// Core applies the delta synchronously under the state lock. Its committed
// predecessor provides exact observation order and payloads without a SQLite
// payload scan. Legacy history may retain the delta for staged promotion.
func buildRuntimeHistoryDelta(before, after stateFile, coreCommit bool) runtimeHistoryDelta {
	profileIDs := runtimeHistoryProfileIDs(before)
	for profileID := range runtimeHistoryProfileIDs(after) {
		profileIDs[profileID] = struct{}{}
	}
	delta := runtimeHistoryDelta{
		Profiles:      make(map[string]*runtimeHistoryProfile),
		ChangedFields: make(map[string]runtimeHistoryProfileFields),
	}
	for profileID := range profileIDs {
		previous := runtimeHistoryProfileViewFromState(before, profileID)
		next := runtimeHistoryProfileViewFromState(after, profileID)
		var fields runtimeHistoryProfileFields
		if !reflect.DeepEqual(previous.Observations, next.Observations) {
			fields |= runtimeHistoryObservationsChanged
		}
		if !reflect.DeepEqual(previous.MetricSamples, next.MetricSamples) ||
			previous.MetricSampleRetentionSaturated != next.MetricSampleRetentionSaturated {
			fields |= runtimeHistoryMetricsChanged
		}
		if !reflect.DeepEqual(previous.RuntimeChanges, next.RuntimeChanges) ||
			previous.RuntimeChangeRetentionSaturated != next.RuntimeChangeRetentionSaturated ||
			previous.RuntimeChangeSequence != next.RuntimeChangeSequence {
			fields |= runtimeHistoryChangesChanged
		}
		if fields == 0 {
			continue
		}
		if runtimeHistoryProfileIsEmpty(next) {
			delta.Profiles[profileID] = nil
			delta.ChangedFields[profileID] = runtimeHistoryAllFieldsChanged
			continue
		}
		if coreCommit {
			if fields&runtimeHistoryObservationsChanged != 0 {
				if delta.ObservationBaselines == nil {
					delta.ObservationBaselines = make(map[string][]model.RuntimeObservation)
				}
				delta.ObservationBaselines[profileID] = previous.Observations
			}
		} else {
			next = cloneRuntimeHistoryProfile(next)
		}
		delta.Profiles[profileID] = &next
		delta.ChangedFields[profileID] = fields
	}
	return delta
}

func runtimeHistoryDeltaFromSnapshot(
	before runtimeHistorySnapshot,
	after stateFile,
) runtimeHistoryDelta {
	beforeState := emptyState()
	installRuntimeHistory(&beforeState, before)
	return runtimeHistoryDeltaBetween(beforeState, after)
}

func fullRuntimeHistoryDelta(snapshot runtimeHistorySnapshot) runtimeHistoryDelta {
	profiles := make(map[string]*runtimeHistoryProfile, len(snapshot.Profiles))
	for profileID, profile := range snapshot.Profiles {
		cloned := cloneRuntimeHistoryProfile(profile)
		profiles[profileID] = &cloned
	}
	return runtimeHistoryDelta{Profiles: profiles}
}

func cloneRuntimeHistoryProfile(profile runtimeHistoryProfile) runtimeHistoryProfile {
	profile.Observations = cloneRuntimeObservations(profile.Observations)
	profile.MetricSamples = cloneMetricSamples(profile.MetricSamples)
	profile.RuntimeChanges = cloneRuntimeChanges(profile.RuntimeChanges)
	return profile
}

func installRuntimeHistory(state *stateFile, snapshot runtimeHistorySnapshot) {
	state.Observations = make(map[string][]model.RuntimeObservation)
	state.MetricSamples = make(map[string][]model.MetricSample)
	state.MetricSampleRetentionSaturated = make(map[string]bool)
	state.RuntimeChanges = make(map[string][]model.RuntimeChange)
	state.RuntimeChangeRetentionSaturated = make(map[string]bool)
	state.RuntimeChangeSequence = make(map[string]uint64)
	for profileID, profile := range snapshot.Profiles {
		if len(profile.Observations) > 0 {
			state.Observations[profileID] = cloneRuntimeObservations(profile.Observations)
		}
		if len(profile.MetricSamples) > 0 {
			state.MetricSamples[profileID] = cloneMetricSamples(profile.MetricSamples)
		}
		if profile.MetricSampleRetentionSaturated {
			state.MetricSampleRetentionSaturated[profileID] = true
		}
		if len(profile.RuntimeChanges) > 0 {
			state.RuntimeChanges[profileID] = cloneRuntimeChanges(profile.RuntimeChanges)
		}
		if profile.RuntimeChangeRetentionSaturated {
			state.RuntimeChangeRetentionSaturated[profileID] = true
		}
		if profile.RuntimeChangeSequence > 0 {
			state.RuntimeChangeSequence[profileID] = profile.RuntimeChangeSequence
		}
	}
}

func validateRuntimeHistorySnapshot(
	snapshot runtimeHistorySnapshot,
	profiles map[string]storedProfile,
	version model.StateVersion,
) error {
	state := emptyState()
	state.Profiles = profiles
	installRuntimeHistory(&state, snapshot)
	for profileID := range snapshot.Profiles {
		if _, exists := profiles[profileID]; !exists {
			return fmt.Errorf("runtime history: profile %q does not exist", profileID)
		}
	}
	if err := validateRuntimeEvidenceState(&state, version); err != nil {
		return err
	}
	if err := validateRuntimePaginationState(&state); err != nil {
		return err
	}
	return nil
}

func sortedRuntimeHistoryProfileIDs(profiles map[string]*runtimeHistoryProfile) []string {
	ids := make([]string, 0, len(profiles))
	for profileID := range profiles {
		ids = append(ids, profileID)
	}
	sort.Strings(ids)
	return ids
}

type memoryRuntimeHistoryStore struct {
	initialized bool
	reference   runtimeHistoryReference
	snapshot    runtimeHistorySnapshot
	version     model.StateVersion
	pending     *memoryRuntimeHistoryPending
	closed      bool
}

type memoryRuntimeHistoryPending struct {
	reference runtimeHistoryReference
	version   model.StateVersion
	delta     runtimeHistoryDelta
	reset     bool
}

func newMemoryRuntimeHistoryStore() *memoryRuntimeHistoryStore {
	return &memoryRuntimeHistoryStore{}
}

func (store *memoryRuntimeHistoryStore) Initialize(
	reference runtimeHistoryReference,
	snapshot runtimeHistorySnapshot,
	version model.StateVersion,
) error {
	return store.Reset(reference, snapshot, version)
}

func (store *memoryRuntimeHistoryStore) ReconcilePending(
	reference runtimeHistoryReference,
	businessVersion model.StateVersion,
) error {
	if store.closed {
		return ErrServiceClosed
	}
	if err := validateRuntimeHistoryReference(reference); err != nil {
		return err
	}
	if err := businessVersion.ValidateCommitted(); err != nil {
		return err
	}
	if store.pending != nil &&
		store.pending.reference == reference &&
		store.pending.version.Lineage == businessVersion.Lineage &&
		store.pending.version.Generation <= businessVersion.Generation {
		return store.Promote(reference, store.pending.version)
	}
	if store.pending != nil {
		store.pending = nil
	}
	return store.validateReference(reference)
}

func (store *memoryRuntimeHistoryStore) Load(
	reference runtimeHistoryReference,
) (runtimeHistorySnapshot, model.StateVersion, error) {
	if err := store.validateReference(reference); err != nil {
		return runtimeHistorySnapshot{}, model.StateVersion{}, err
	}
	return cloneRuntimeHistorySnapshot(store.snapshot), store.version, nil
}

func (store *memoryRuntimeHistoryStore) Commit(
	reference runtimeHistoryReference,
	delta runtimeHistoryDelta,
	version model.StateVersion,
) error {
	if err := store.validateSuccessor(reference, version); err != nil {
		return err
	}
	store.snapshot = applyRuntimeHistoryDeltaToSnapshot(store.snapshot, delta)
	store.version = version
	store.pending = nil
	return nil
}

func (store *memoryRuntimeHistoryStore) Prepare(
	reference runtimeHistoryReference,
	delta runtimeHistoryDelta,
	version model.StateVersion,
) error {
	if err := store.validateSuccessor(reference, version); err != nil {
		return err
	}
	store.pending = &memoryRuntimeHistoryPending{
		reference: reference,
		version:   version,
		delta:     cloneRuntimeHistoryDelta(delta),
	}
	return nil
}

func (store *memoryRuntimeHistoryStore) PrepareReset(
	reference runtimeHistoryReference,
	snapshot runtimeHistorySnapshot,
	version model.StateVersion,
) error {
	if store.closed {
		return ErrServiceClosed
	}
	if err := validateRuntimeHistoryReference(reference); err != nil {
		return err
	}
	if err := version.ValidateCommitted(); err != nil {
		return err
	}
	if store.pending != nil {
		return errRuntimeHistoryPending
	}
	store.pending = &memoryRuntimeHistoryPending{
		reference: reference,
		version:   version,
		delta:     fullRuntimeHistoryDelta(snapshot),
		reset:     true,
	}
	return nil
}

func (store *memoryRuntimeHistoryStore) Promote(
	reference runtimeHistoryReference,
	version model.StateVersion,
) error {
	if store.closed {
		return ErrServiceClosed
	}
	if err := validateRuntimeHistoryReference(reference); err != nil {
		return err
	}
	if store.pending == nil || store.pending.reference != reference ||
		store.pending.version != version {
		return errRuntimeHistoryPending
	}
	if store.pending.reset {
		store.snapshot = applyRuntimeHistoryDeltaToSnapshot(
			runtimeHistorySnapshot{Profiles: make(map[string]runtimeHistoryProfile)},
			store.pending.delta,
		)
		store.initialized = true
		store.reference = reference
	} else {
		if err := store.validateReference(reference); err != nil {
			return err
		}
		store.snapshot = applyRuntimeHistoryDeltaToSnapshot(store.snapshot, store.pending.delta)
	}
	store.version = version
	store.pending = nil
	return nil
}

func (store *memoryRuntimeHistoryStore) DiscardPending(
	reference runtimeHistoryReference,
) error {
	if store.closed {
		return ErrServiceClosed
	}
	if err := validateRuntimeHistoryReference(reference); err != nil {
		return err
	}
	if store.pending != nil && store.pending.reference == reference {
		store.pending = nil
		return nil
	}
	if err := store.validateReference(reference); err != nil {
		return err
	}
	store.pending = nil
	return nil
}

func (store *memoryRuntimeHistoryStore) Reset(
	reference runtimeHistoryReference,
	snapshot runtimeHistorySnapshot,
	version model.StateVersion,
) error {
	if store.closed {
		return ErrServiceClosed
	}
	if err := validateRuntimeHistoryReference(reference); err != nil {
		return err
	}
	if err := version.ValidateCommitted(); err != nil {
		return err
	}
	store.initialized = true
	store.reference = reference
	store.snapshot = cloneRuntimeHistorySnapshot(snapshot)
	store.version = version
	store.pending = nil
	return nil
}

func (store *memoryRuntimeHistoryStore) Close() error {
	store.closed = true
	return nil
}

func (store *memoryRuntimeHistoryStore) validateReference(
	reference runtimeHistoryReference,
) error {
	if store.closed {
		return ErrServiceClosed
	}
	if !store.initialized {
		return errRuntimeHistoryUninitialized
	}
	if store.reference != reference {
		return errRuntimeHistoryIdentity
	}
	return nil
}

func (store *memoryRuntimeHistoryStore) validateSuccessor(
	reference runtimeHistoryReference,
	version model.StateVersion,
) error {
	if err := store.validateReference(reference); err != nil {
		return err
	}
	if err := version.ValidateCommitted(); err != nil {
		return err
	}
	if store.pending != nil {
		return errRuntimeHistoryPending
	}
	if store.version.Lineage != version.Lineage ||
		store.version.Generation >= version.Generation {
		return fmt.Errorf("runtime history: target version is not a successor")
	}
	return nil
}

func cloneRuntimeHistorySnapshot(snapshot runtimeHistorySnapshot) runtimeHistorySnapshot {
	profiles := make(map[string]runtimeHistoryProfile, len(snapshot.Profiles))
	for profileID, profile := range snapshot.Profiles {
		profiles[profileID] = cloneRuntimeHistoryProfile(profile)
	}
	return runtimeHistorySnapshot{Profiles: profiles}
}

func cloneRuntimeHistoryDelta(delta runtimeHistoryDelta) runtimeHistoryDelta {
	profiles := make(map[string]*runtimeHistoryProfile, len(delta.Profiles))
	for profileID, profile := range delta.Profiles {
		if profile == nil {
			profiles[profileID] = nil
			continue
		}
		cloned := cloneRuntimeHistoryProfile(*profile)
		profiles[profileID] = &cloned
	}
	changedFields := make(map[string]runtimeHistoryProfileFields, len(delta.ChangedFields))
	for profileID, fields := range delta.ChangedFields {
		changedFields[profileID] = fields
	}
	return runtimeHistoryDelta{Profiles: profiles, ChangedFields: changedFields}
}

func applyRuntimeHistoryDeltaToSnapshot(
	snapshot runtimeHistorySnapshot,
	delta runtimeHistoryDelta,
) runtimeHistorySnapshot {
	next := cloneRuntimeHistorySnapshot(snapshot)
	if next.Profiles == nil {
		next.Profiles = make(map[string]runtimeHistoryProfile)
	}
	for profileID, profile := range delta.Profiles {
		if profile == nil {
			delete(next.Profiles, profileID)
			continue
		}
		next.Profiles[profileID] = cloneRuntimeHistoryProfile(*profile)
	}
	return next
}
