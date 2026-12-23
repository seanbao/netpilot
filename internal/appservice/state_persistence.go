package appservice

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"

	"github.com/seanbao/netpilot/internal/model"
)

const (
	mutationJournalGenerationStateSchema = 3
	stateLineageSchema                   = 4
	// learningEvidenceEpochStateSchema starts a fresh durable learning epoch.
	// Older Android builds could record a failed DIRECT probe under the wrong
	// Mihomo proxy identity, so pre-epoch caches and their metric evidence cannot
	// be distinguished safely from valid learning.
	learningEvidenceEpochStateSchema = 5
	// runtimeEvidenceProvenanceStateSchema begins the exact Host provenance
	// epoch for every retained runtime observation and metric sample.
	runtimeEvidenceProvenanceStateSchema = 6
	// runtimePaginationStateSchema persists truthful capacity-eviction markers
	// and a monotonic per-profile RuntimeChange identity sequence.
	runtimePaginationStateSchema = 7
	// profileCompileSummaryRetirementStateSchema removes the stale, derived
	// compile_summary field from durable profile catalogue records.
	profileCompileSummaryRetirementStateSchema = 8
	// profileSourceNameAuthorityStateSchema establishes source_name as a
	// canonical, bounded UTF-8 authority in both profiles and replay records.
	profileSourceNameAuthorityStateSchema = 9
	// profileContentReferenceStateSchema removes raw profile bodies from the
	// JSON snapshot. Current records persist only an immutable size/SHA-256
	// reference whose blob is made durable before the snapshot commit.
	profileContentReferenceStateSchema = 10
	// runtimeHistorySQLiteStateSchema removes high-frequency observations,
	// metric samples, and runtime change history from the JSON snapshot. The
	// envelope binds an indexed SQLite database by an opaque identity.
	runtimeHistorySQLiteStateSchema = 11
	// Tagged scoped persistent records require an explicit downgrade fence.
	// Existing envelopes1..11 migrate without rewriting original records,
	// source hashes, journal identities or granting compatible old authority.
	scopedPersistentRepairStateSchema = 12
	currentStateSchema                = scopedPersistentRepairStateSchema
	stateFileName                     = "netpilot-state.json"
	// maxStateSnapshotBytes is the complete on-disk envelope budget. It is
	// intentionally twice the mutation journal's 64 MiB admission budget: the
	// remaining half gives the maximum profile catalogue and bounded runtime
	// histories explicit shared headroom. When their independent per-profile
	// limits combine beyond that headroom, this global limit fails closed instead
	// of permitting an unbounded JSON allocation on startup.
	maxStateSnapshotBytes = 128 * 1024 * 1024
)

var (
	errFutureStateSchema = errors.New("state: unsupported future schema version")
	// ErrStateSnapshotTooLarge reports that a complete persisted envelope is
	// outside the process-wide state capacity budget.
	ErrStateSnapshotTooLarge = errors.New("state snapshot exceeds capacity")
)

type stateEnvelope struct {
	SchemaVersion  int                      `json:"schema_version"`
	Lineage        string                   `json:"lineage"`
	Generation     uint64                   `json:"generation"`
	RuntimeHistory *runtimeHistoryReference `json:"runtime_history"`
	State          stateFile                `json:"state"`
}

// businessStateFile is the schema 11 JSON payload. Runtime histories remain
// in stateFile while the process is running, but cannot flow back into the
// large JSON transaction through this explicit projection.
type businessStateFile struct {
	LastProfileID             string                           `json:"last_profile_id,omitempty"`
	Profiles                  map[string]storedProfile         `json:"profiles,omitempty"`
	RuntimePolicy             map[string]model.RuntimePolicy   `json:"runtime_policy,omitempty"`
	RuleOverlays              map[string][]model.RuleOverlay   `json:"rule_overlays,omitempty"`
	DecisionCache             map[string][]model.DecisionCache `json:"decision_cache,omitempty"`
	MutationJournalGeneration uint64                           `json:"mutation_journal_generation"`
	MutationJournal           map[string]storedMutationRecord  `json:"mutation_journal,omitempty"`
	MutationDedupeFloorUnixMS int64                            `json:"mutation_dedupe_floor_unix_ms,omitempty"`
}

func businessStateFromState(state stateFile) businessStateFile {
	return businessStateFile{
		LastProfileID:             state.LastProfileID,
		Profiles:                  state.Profiles,
		RuntimePolicy:             state.RuntimePolicy,
		RuleOverlays:              state.RuleOverlays,
		DecisionCache:             state.DecisionCache,
		MutationJournalGeneration: state.MutationJournalGeneration,
		MutationJournal:           state.MutationJournal,
		MutationDedupeFloorUnixMS: state.MutationDedupeFloorUnixMS,
	}
}

func stateFromBusinessState(
	business businessStateFile,
	reference runtimeHistoryReference,
) stateFile {
	state := emptyState()
	state.RuntimeHistoryRef = reference
	state.LastProfileID = business.LastProfileID
	state.Profiles = business.Profiles
	state.RuntimePolicy = business.RuntimePolicy
	state.RuleOverlays = business.RuleOverlays
	state.DecisionCache = business.DecisionCache
	state.MutationJournalGeneration = business.MutationJournalGeneration
	state.MutationJournal = business.MutationJournal
	state.MutationDedupeFloorUnixMS = business.MutationDedupeFloorUnixMS
	return state
}

// schema <= 3 persisted numeric generations without a lineage. These types
// exist only at the storage migration boundary; current state never exposes or
// writes the legacy fields.
type legacyStateFile struct {
	LastProfileID             string                                `json:"last_profile_id,omitempty"`
	Profiles                  map[string]legacyStoredProfile        `json:"profiles,omitempty"`
	RuntimePolicy             map[string]model.RuntimePolicy        `json:"runtime_policy,omitempty"`
	RuleOverlays              map[string][]model.RuleOverlay        `json:"rule_overlays,omitempty"`
	DecisionCache             map[string][]model.DecisionCache      `json:"decision_cache,omitempty"`
	Observations              map[string][]model.RuntimeObservation `json:"observations,omitempty"`
	MetricSamples             map[string][]model.MetricSample       `json:"metric_samples,omitempty"`
	RuntimeChanges            map[string][]model.RuntimeChange      `json:"runtime_changes,omitempty"`
	MutationJournalGeneration uint64                                `json:"mutation_journal_generation"`
	MutationJournal           map[string]legacyStoredMutationRecord `json:"mutation_journal,omitempty"`
	MutationDedupeFloorUnixMS int64                                 `json:"mutation_dedupe_floor_unix_ms,omitempty"`
}

type legacyStoredProfile struct {
	Profile        *model.Profile        `json:"profile"`
	Content        string                `json:"content"`
	UpdatedAt      int64                 `json:"updated_at"`
	CompileSummary *model.CompileSummary `json:"compile_summary,omitempty"`
}

// Schemas 8 and 9 had already retired compile_summary but still persisted the
// raw profile body inline. Keep a dedicated strict decoder so schema 10 cannot
// accidentally accept either legacy content or the older derived summary.
type legacyInlineStoredProfile struct {
	Profile   *model.Profile `json:"profile"`
	Content   string         `json:"content"`
	UpdatedAt int64          `json:"updated_at"`
}

type legacyInlineProfileContentStateFile struct {
	LastProfileID                   string                                `json:"last_profile_id,omitempty"`
	Profiles                        map[string]legacyInlineStoredProfile  `json:"profiles,omitempty"`
	RuntimePolicy                   map[string]model.RuntimePolicy        `json:"runtime_policy,omitempty"`
	RuleOverlays                    map[string][]model.RuleOverlay        `json:"rule_overlays,omitempty"`
	DecisionCache                   map[string][]model.DecisionCache      `json:"decision_cache,omitempty"`
	Observations                    map[string][]model.RuntimeObservation `json:"observations,omitempty"`
	MetricSamples                   map[string][]model.MetricSample       `json:"metric_samples,omitempty"`
	MetricSampleRetentionSaturated  map[string]bool                       `json:"metric_sample_retention_saturated,omitempty"`
	RuntimeChanges                  map[string][]model.RuntimeChange      `json:"runtime_changes,omitempty"`
	RuntimeChangeRetentionSaturated map[string]bool                       `json:"runtime_change_retention_saturated,omitempty"`
	RuntimeChangeSequence           map[string]uint64                     `json:"runtime_change_sequence,omitempty"`
	MutationJournalGeneration       uint64                                `json:"mutation_journal_generation"`
	MutationJournal                 map[string]storedMutationRecord       `json:"mutation_journal,omitempty"`
	MutationDedupeFloorUnixMS       int64                                 `json:"mutation_dedupe_floor_unix_ms,omitempty"`
}

// legacyProfileCompileSummaryStateFile is the strict typed decoder for
// lineage-aware schema versions 4 through 7. It deliberately models the
// retired field at the migration boundary instead of accepting arbitrary
// profile JSON.
type legacyProfileCompileSummaryStateFile struct {
	LastProfileID                   string                                `json:"last_profile_id,omitempty"`
	Profiles                        map[string]legacyStoredProfile        `json:"profiles,omitempty"`
	RuntimePolicy                   map[string]model.RuntimePolicy        `json:"runtime_policy,omitempty"`
	RuleOverlays                    map[string][]model.RuleOverlay        `json:"rule_overlays,omitempty"`
	DecisionCache                   map[string][]model.DecisionCache      `json:"decision_cache,omitempty"`
	Observations                    map[string][]model.RuntimeObservation `json:"observations,omitempty"`
	MetricSamples                   map[string][]model.MetricSample       `json:"metric_samples,omitempty"`
	MetricSampleRetentionSaturated  map[string]bool                       `json:"metric_sample_retention_saturated,omitempty"`
	RuntimeChanges                  map[string][]model.RuntimeChange      `json:"runtime_changes,omitempty"`
	RuntimeChangeRetentionSaturated map[string]bool                       `json:"runtime_change_retention_saturated,omitempty"`
	RuntimeChangeSequence           map[string]uint64                     `json:"runtime_change_sequence,omitempty"`
	MutationJournalGeneration       uint64                                `json:"mutation_journal_generation"`
	MutationJournal                 map[string]storedMutationRecord       `json:"mutation_journal,omitempty"`
	MutationDedupeFloorUnixMS       int64                                 `json:"mutation_dedupe_floor_unix_ms,omitempty"`
}

type legacyStoredMutationRecord struct {
	Operation          CoreMutationOperation `json:"operation"`
	Fingerprint        string                `json:"fingerprint"`
	PayloadSHA256      string                `json:"payload_sha256"`
	Payload            json.RawMessage       `json:"payload"`
	State              string                `json:"state"`
	CreatedUnixMS      int64                 `json:"created_unix_ms"`
	ExpiresUnixMS      int64                 `json:"expires_unix_ms"`
	DedupeUntilUnixMS  int64                 `json:"dedupe_until_unix_ms"`
	ReservedGeneration uint64                `json:"reserved_generation"`
	StateGeneration    uint64                `json:"state_generation,omitempty"`
	CompletedUnixMS    int64                 `json:"completed_unix_ms,omitempty"`
	ErrorCode          string                `json:"error_code,omitempty"`
	Error              string                `json:"error,omitempty"`
	Result             json.RawMessage       `json:"result,omitempty"`
	ResultSHA256       string                `json:"result_sha256,omitempty"`
}

func migrateLegacyState(legacy legacyStateFile, lineage string) stateFile {
	state := stateFile{
		LastProfileID:             legacy.LastProfileID,
		Profiles:                  migrateLegacyStoredProfiles(legacy.Profiles),
		RuntimePolicy:             legacy.RuntimePolicy,
		RuleOverlays:              legacy.RuleOverlays,
		DecisionCache:             legacy.DecisionCache,
		Observations:              legacy.Observations,
		MetricSamples:             legacy.MetricSamples,
		RuntimeChanges:            legacy.RuntimeChanges,
		MutationJournalGeneration: legacy.MutationJournalGeneration,
		MutationDedupeFloorUnixMS: legacy.MutationDedupeFloorUnixMS,
		MutationJournal:           make(map[string]storedMutationRecord, len(legacy.MutationJournal)),
	}
	for logicalID, record := range legacy.MutationJournal {
		migrated := storedMutationRecord{
			Operation:          record.Operation,
			Fingerprint:        record.Fingerprint,
			PayloadSHA256:      record.PayloadSHA256,
			Payload:            append(json.RawMessage(nil), record.Payload...),
			State:              record.State,
			CreatedUnixMS:      record.CreatedUnixMS,
			ExpiresUnixMS:      record.ExpiresUnixMS,
			DedupeUntilUnixMS:  record.DedupeUntilUnixMS,
			ReservationVersion: model.StateVersion{Lineage: lineage, Generation: record.ReservedGeneration},
			CompletedUnixMS:    record.CompletedUnixMS,
			ErrorCode:          record.ErrorCode,
			Error:              record.Error,
			Result:             append(json.RawMessage(nil), record.Result...),
			ResultSHA256:       record.ResultSHA256,
		}
		if record.StateGeneration > 0 {
			migrated.TerminalVersion = model.StateVersion{Lineage: lineage, Generation: record.StateGeneration}
		}
		state.MutationJournal[logicalID] = migrated
	}
	return state
}

func migrateProfileCompileSummaryState(legacy legacyProfileCompileSummaryStateFile) stateFile {
	return stateFile{
		LastProfileID:                   legacy.LastProfileID,
		Profiles:                        migrateLegacyStoredProfiles(legacy.Profiles),
		RuntimePolicy:                   legacy.RuntimePolicy,
		RuleOverlays:                    legacy.RuleOverlays,
		DecisionCache:                   legacy.DecisionCache,
		Observations:                    legacy.Observations,
		MetricSamples:                   legacy.MetricSamples,
		MetricSampleRetentionSaturated:  legacy.MetricSampleRetentionSaturated,
		RuntimeChanges:                  legacy.RuntimeChanges,
		RuntimeChangeRetentionSaturated: legacy.RuntimeChangeRetentionSaturated,
		RuntimeChangeSequence:           legacy.RuntimeChangeSequence,
		MutationJournalGeneration:       legacy.MutationJournalGeneration,
		MutationJournal:                 legacy.MutationJournal,
		MutationDedupeFloorUnixMS:       legacy.MutationDedupeFloorUnixMS,
	}
}

func migrateInlineProfileContentState(legacy legacyInlineProfileContentStateFile) stateFile {
	profiles := make(map[string]storedProfile, len(legacy.Profiles))
	for profileID, stored := range legacy.Profiles {
		profiles[profileID] = migratedInlineStoredProfile(
			stored.Profile,
			stored.Content,
			stored.UpdatedAt,
		)
	}
	return stateFile{
		LastProfileID:                   legacy.LastProfileID,
		Profiles:                        profiles,
		RuntimePolicy:                   legacy.RuntimePolicy,
		RuleOverlays:                    legacy.RuleOverlays,
		DecisionCache:                   legacy.DecisionCache,
		Observations:                    legacy.Observations,
		MetricSamples:                   legacy.MetricSamples,
		MetricSampleRetentionSaturated:  legacy.MetricSampleRetentionSaturated,
		RuntimeChanges:                  legacy.RuntimeChanges,
		RuntimeChangeRetentionSaturated: legacy.RuntimeChangeRetentionSaturated,
		RuntimeChangeSequence:           legacy.RuntimeChangeSequence,
		MutationJournalGeneration:       legacy.MutationJournalGeneration,
		MutationJournal:                 legacy.MutationJournal,
		MutationDedupeFloorUnixMS:       legacy.MutationDedupeFloorUnixMS,
	}
}

func migrateLegacyStoredProfiles(legacy map[string]legacyStoredProfile) map[string]storedProfile {
	if legacy == nil {
		return nil
	}
	profiles := make(map[string]storedProfile, len(legacy))
	for profileID, stored := range legacy {
		profiles[profileID] = migratedInlineStoredProfile(
			stored.Profile,
			stored.Content,
			stored.UpdatedAt,
		)
	}
	return profiles
}

func migratedInlineStoredProfile(
	legacyProfile *model.Profile,
	content string,
	updatedAt int64,
) storedProfile {
	profile := cloneProfile(legacyProfile)
	applyProfileContentMetadata(profile, content)
	size, hash := profileContentMetadata(content)
	return storedProfile{
		Profile: profile,
		ContentRef: model.ProfileContentDescriptor{
			ContentSizeBytes: size,
			ContentSHA256:    hash,
		},
		Content:   content,
		UpdatedAt: updatedAt,
	}
}

// migrateLearningEvidenceEpoch invalidates only derived learning evidence.
// Profiles, policies, rule overlays, observations, and runtime history remain
// available. Rollback snapshots are evidence too: retaining one would let a
// restore_decision_cache mutation reintroduce a pre-epoch decision after the
// top-level cache maps were cleared.
func migrateLearningEvidenceEpoch(state *stateFile) {
	state.DecisionCache = make(map[string][]model.DecisionCache)
	state.MetricSamples = make(map[string][]model.MetricSample)
	state.MetricSampleRetentionSaturated = make(map[string]bool)
	for profileID, changes := range state.RuntimeChanges {
		for index := range changes {
			hadRollbackEvidence := changes[index].PreviousDecisionCache != nil ||
				len(changes[index].PreviousMetricSamples) > 0
			changes[index].PreviousDecisionCache = nil
			changes[index].PreviousMetricSamples = nil
			if hadRollbackEvidence && changes[index].RollbackAction == "restore_cache" {
				changes[index].RollbackAction = "learn_again"
			}
		}
		state.RuntimeChanges[profileID] = changes
	}
}

// migrateRuntimeEvidenceProvenanceEpoch removes all raw and derived evidence
// created before records identified their exact tunnel, artifact, and producer.
func migrateRuntimeEvidenceProvenanceEpoch(state *stateFile) {
	migrateLearningEvidenceEpoch(state)
	state.Observations = make(map[string][]model.RuntimeObservation)
}

func migrateRuntimePaginationState(state *stateFile) {
	ensureStateMaps(state)
	// Schema versions before v7 did not own these fields. Rebuild them from the
	// retained histories instead of trusting values that a mislabeled legacy
	// snapshot may have smuggled through the typed superset decoder.
	state.MetricSampleRetentionSaturated = make(map[string]bool)
	state.RuntimeChangeRetentionSaturated = make(map[string]bool)
	state.RuntimeChangeSequence = make(map[string]uint64)
	for profileID, samples := range state.MetricSamples {
		if len(samples) > 0 {
			state.MetricSampleRetentionSaturated[profileID] = true
		}
	}
	for profileID, changes := range state.RuntimeChanges {
		if len(changes) > 0 {
			state.RuntimeChangeRetentionSaturated[profileID] = true
		}
		state.RuntimeChangeSequence[profileID] = uint64(len(changes))
	}
}

func validateRuntimePaginationState(state *stateFile) error {
	for profileID, changes := range state.RuntimeChanges {
		if len(changes) > maxRuntimeChanges {
			return fmt.Errorf(
				"state: runtime changes %q exceed capacity",
				profileID,
			)
		}
		if state.RuntimeChangeSequence[profileID] < uint64(len(changes)) {
			return fmt.Errorf(
				"state: runtime change sequence %q is behind retained history",
				profileID,
			)
		}
		if state.RuntimeChangeSequence[profileID] == ^uint64(0) {
			return fmt.Errorf(
				"state: runtime change sequence %q is exhausted",
				profileID,
			)
		}
		ids := make(map[string]struct{}, len(changes))
		for index, change := range changes {
			if change.ID == "" || change.ProfileID != profileID {
				return fmt.Errorf(
					"state: runtime change %q[%d] identity is invalid",
					profileID,
					index,
				)
			}
			if _, duplicate := ids[change.ID]; duplicate {
				return fmt.Errorf(
					"state: runtime change %q contains duplicate identity %q",
					profileID,
					change.ID,
				)
			}
			ids[change.ID] = struct{}{}
		}
	}
	for profileID, samples := range state.MetricSamples {
		if len(samples) > maxMetricSamples {
			return fmt.Errorf(
				"state: metric samples %q exceed capacity",
				profileID,
			)
		}
	}
	return nil
}

func validateRuntimeEvidenceState(
	state *stateFile,
	version model.StateVersion,
) error {
	for profileID, observations := range state.Observations {
		// Reports usually contain runs from one producer. Within this exact
		// profile/version and producer kind, validate a repeated owner once.
		// Never reuse a pointer, digest alone or a check from a prior commit.
		var last model.RuntimeEvidenceProvenance
		for index := range observations {
			observation := &observations[index]
			if observation.ProfileID != profileID || !validRuntimeEvidenceID(observation.ID) {
				return fmt.Errorf("state: observation %s[%d] identity is invalid", profileID, index)
			}
			if err := model.ValidateRuntimeTransfer(*observation); err != nil {
				return fmt.Errorf("state: observation %s[%d] transfer: %w", profileID, index, err)
			}
			if index > 0 && observation.Provenance != nil && *observation.Provenance == last {
				continue
			}
			if err := validateRuntimeEvidenceProvenance(
				observation.Provenance,
				profileID,
				version,
				model.RuntimeEvidenceProducerConnectionMonitor,
			); err != nil {
				return fmt.Errorf("state: observation %s[%d]: %w", profileID, index, err)
			}
			last = *observation.Provenance
		}
	}
	validateSamples := func(field string, profileID string, samples []model.MetricSample) error {
		var last model.RuntimeEvidenceProvenance
		for index, sample := range samples {
			if sample.ProfileID != profileID || !validRuntimeEvidenceID(sample.ID) {
				return fmt.Errorf("state: %s %s[%d] identity is invalid", field, profileID, index)
			}
			if index > 0 && sample.Provenance != nil && *sample.Provenance == last {
				continue
			}
			if err := validateRuntimeEvidenceProvenance(
				sample.Provenance,
				profileID,
				version,
				model.RuntimeEvidenceProducerConnectionMonitor,
				model.RuntimeEvidenceProducerAutomaticProbe,
				model.RuntimeEvidenceProducerManualProbe,
			); err != nil {
				return fmt.Errorf("state: %s %s[%d]: %w", field, profileID, index, err)
			}
			last = *sample.Provenance
		}
		return nil
	}
	for profileID, samples := range state.MetricSamples {
		if err := validateSamples("metric sample", profileID, samples); err != nil {
			return err
		}
	}
	for profileID, changes := range state.RuntimeChanges {
		for index, change := range changes {
			if err := validateSamples(
				fmt.Sprintf("runtime change %d previous metric sample", index),
				profileID,
				change.PreviousMetricSamples,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

// snapshotBackend is the persistence boundary for application state. The
// Android/Linux implementation uses atomic files, while a future Windows or
// SQLite implementation can replace it without changing stateStore semantics.
type snapshotBackend interface {
	ReadCurrent() ([]byte, error)
	ReadPrevious() ([]byte, error)
	Commit(current, previous []byte) error
}

// snapshotCommitError reports that rename installed the complete new current
// snapshot, but the directory entry could not be durably flushed. Callers must
// advance their generation baseline even though the save still returns an
// error, otherwise a retry could silently regress generation and .prev.
type snapshotCommitError struct {
	err error
}

func (e *snapshotCommitError) Error() string {
	return fmt.Sprintf("state: current snapshot replaced but durability is uncertain: %v", e.err)
}

func (e *snapshotCommitError) Unwrap() error {
	return e.err
}

func (e *snapshotCommitError) persistenceInstalled() {}

// runtimeHistoryCommitError reports that a runtime-history transaction is the
// authoritative commit for the current logical state and may already be
// installed. It is deliberately distinct from runtimeHistoryTransactionError:
// staging and reconciliation transactions can be uncertain without publishing
// the caller's business mutation.
type runtimeHistoryCommitError struct {
	err error
}

func (e *runtimeHistoryCommitError) Error() string {
	return fmt.Sprintf("state: runtime history may be committed but durability is uncertain: %v", e.err)
}

func (e *runtimeHistoryCommitError) Unwrap() error {
	return e.err
}

func (e *runtimeHistoryCommitError) persistenceInstalled() {}

// coreStateCommitError is the schema-12 equivalent for the single SQLite
// authority. The complete business, receipt, history, and version transaction
// may already be visible, so callers must retain the post-mutation state.
type coreStateCommitError struct {
	err error
}

func (e *coreStateCommitError) Error() string {
	return fmt.Sprintf("state: Core SQLite transaction may be committed but durability is uncertain: %v", e.err)
}

func (e *coreStateCommitError) Unwrap() error { return e.err }

func (e *coreStateCommitError) persistenceInstalled() {}

type installedPersistenceError interface {
	persistenceInstalled()
}

func persistenceWasInstalled(err error) bool {
	var installed installedPersistenceError
	return errors.As(err, &installed)
}

func snapshotWasReplaced(err error) bool {
	// Kept as a compatibility name for legacy tests and call sites. Schema 12
	// has no snapshot rename, but the same callers must retain any complete
	// persistence transaction whose installation can no longer be disproved.
	return persistenceWasInstalled(err)
}

type atomicTempFile interface {
	io.Writer
	Name() string
	Chmod(os.FileMode) error
	Sync() error
	Close() error
}

type fileOperations interface {
	ReadFile(path string) ([]byte, error)
	CreateTemp(dir, pattern string) (atomicTempFile, error)
	Rename(oldPath, newPath string) error
	Remove(path string) error
	SyncDirectory(path string) error
}

type osFileOperations struct{}

func (osFileOperations) ReadFile(path string) ([]byte, error) {
	return readFileBounded(path, maxStateSnapshotBytes)
}

func readFileBounded(path string, limit int) ([]byte, error) {
	if limit <= 0 {
		limit = maxStateSnapshotBytes
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	content, err := io.ReadAll(io.LimitReader(file, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if err := validateStateSnapshotSize(content, limit); err != nil {
		return nil, err
	}
	return content, nil
}

func (osFileOperations) CreateTemp(dir, pattern string) (atomicTempFile, error) {
	return os.CreateTemp(dir, pattern)
}

func (osFileOperations) Rename(oldPath, newPath string) error {
	return replaceFile(oldPath, newPath)
}

func (osFileOperations) Remove(path string) error {
	return os.Remove(path)
}

func (osFileOperations) SyncDirectory(path string) error {
	return syncDirectory(path)
}

type fileSnapshotBackend struct {
	path string
	ops  fileOperations
}

func newFileSnapshotBackend(path string) *fileSnapshotBackend {
	return &fileSnapshotBackend{
		path: path,
		ops:  osFileOperations{},
	}
}

func (b *fileSnapshotBackend) ReadCurrent() ([]byte, error) {
	return b.ops.ReadFile(b.path)
}

func (b *fileSnapshotBackend) ReadPrevious() ([]byte, error) {
	return b.ops.ReadFile(b.path + ".prev")
}

func (b *fileSnapshotBackend) Commit(current, previous []byte) error {
	if len(current) == 0 {
		return fmt.Errorf("state: commit: current snapshot is empty")
	}
	dir := filepath.Dir(b.path)
	currentTemp, err := b.writeTemp(dir, "."+filepath.Base(b.path)+".tmp-*", current)
	if err != nil {
		return fmt.Errorf("state: commit current temp: %w", err)
	}
	currentRenamed := false
	defer func() {
		if !currentRenamed {
			_ = b.ops.Remove(currentTemp)
		}
	}()

	if len(previous) != 0 {
		previousPath := b.path + ".prev"
		previousTemp, err := b.writeTemp(dir, "."+filepath.Base(previousPath)+".tmp-*", previous)
		if err != nil {
			return fmt.Errorf("state: commit previous temp: %w", err)
		}
		previousRenamed := false
		defer func() {
			if !previousRenamed {
				_ = b.ops.Remove(previousTemp)
			}
		}()
		if err := b.ops.Rename(previousTemp, previousPath); err != nil {
			return fmt.Errorf("state: replace previous snapshot: %w", err)
		}
		previousRenamed = true
		if err := b.ops.SyncDirectory(dir); err != nil {
			return fmt.Errorf("state: sync previous snapshot directory: %w", err)
		}
	}

	if err := b.ops.Rename(currentTemp, b.path); err != nil {
		return fmt.Errorf("state: replace current snapshot: %w", err)
	}
	currentRenamed = true
	if err := b.ops.SyncDirectory(dir); err != nil {
		return &snapshotCommitError{err: fmt.Errorf("sync current snapshot directory: %w", err)}
	}
	return nil
}

func (b *fileSnapshotBackend) writeTemp(dir, pattern string, content []byte) (string, error) {
	file, err := b.ops.CreateTemp(dir, pattern)
	if err != nil {
		return "", err
	}
	path := file.Name()
	closed := false
	keep := false
	defer func() {
		if !closed {
			_ = file.Close()
		}
		if !keep {
			_ = b.ops.Remove(path)
		}
	}()
	if err := file.Chmod(0o600); err != nil {
		return "", fmt.Errorf("chmod %s: %w", filepath.Base(path), err)
	}
	if _, err := io.Copy(file, bytes.NewReader(content)); err != nil {
		return "", fmt.Errorf("write %s: %w", filepath.Base(path), err)
	}
	if err := file.Sync(); err != nil {
		return "", fmt.Errorf("sync %s: %w", filepath.Base(path), err)
	}
	if err := file.Close(); err != nil {
		closed = true
		return "", fmt.Errorf("close %s: %w", filepath.Base(path), err)
	}
	closed = true
	keep = true
	return path, nil
}

func (s *stateStore) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.backend == nil {
		return nil
	}

	current, err := s.backend.ReadCurrent()
	if err == nil {
		state, version, rewrite, decodeErr := s.decodeStateSnapshot(current)
		if decodeErr == nil {
			decodeErr = s.prepareLoadedProfileContentsLocked(&state)
			if decodeErr == nil {
				legacyRuntimeHistory := state.RuntimeHistoryRef == (runtimeHistoryReference{})
				s.installSnapshot(state, version, current)
				decodeErr = s.hydrateRuntimeHistoryLocked(legacyRuntimeHistory)
				if decodeErr != nil {
					return s.recoverPrevious(fmt.Errorf("current runtime history invalid: %w", decodeErr))
				}
				if rewrite {
					return s.writeLocked()
				}
				return nil
			}
		}
		if errors.Is(decodeErr, errFutureStateSchema) || errors.Is(decodeErr, model.ErrInvalidStateVersion) {
			return decodeErr
		}
		return s.recoverPrevious(fmt.Errorf("current snapshot invalid: %w", decodeErr))
	}
	if errors.Is(err, ErrStateSnapshotTooLarge) {
		return s.recoverPrevious(fmt.Errorf("current snapshot invalid: %w", err))
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("state: read current snapshot: %w", err)
	}

	previous, previousErr := s.backend.ReadPrevious()
	if errors.Is(previousErr, fs.ErrNotExist) {
		return nil
	}
	if previousErr != nil {
		return fmt.Errorf("state: read previous snapshot: %w", previousErr)
	}
	return s.restorePrevious(previous, fmt.Errorf("current snapshot missing: %w", fs.ErrNotExist))
}

func (s *stateStore) recoverPrevious(currentErr error) error {
	previous, err := s.backend.ReadPrevious()
	if err != nil {
		return snapshotRecoveryError(currentErr, fmt.Errorf("previous snapshot unavailable: %w", err))
	}
	return s.restorePrevious(previous, currentErr)
}

func (s *stateStore) restorePrevious(previous []byte, currentErr error) error {
	state, _, _, err := s.decodeStateSnapshot(previous)
	if err != nil {
		return snapshotRecoveryError(currentErr, fmt.Errorf("previous snapshot invalid: %w", err))
	}
	if err := s.prepareLoadedProfileContentsLocked(&state); err != nil {
		return snapshotRecoveryError(currentErr, fmt.Errorf("previous snapshot content invalid: %w", err))
	}
	lineage, err := newStateLineage()
	if err != nil {
		return snapshotRecoveryError(currentErr, err)
	}
	// Repair is a state fork, not a normal successor. Exact runtime evidence and
	// learned decisions name the old lineage, so retain business configuration
	// while beginning a fresh evidence epoch.
	migrateRuntimeEvidenceProvenanceEpoch(&state)
	state.RuntimeHistoryRef = runtimeHistoryReference{}
	// Publishing under a new
	// lineage prevents the recovered content from impersonating the lost current
	// snapshot even when its numeric generation is reused.
	s.installSnapshot(state, model.StateVersion{Lineage: lineage}, previous)
	if err := s.writeLocked(); err != nil {
		return fmt.Errorf("state: recovered previous snapshot but failed to repair current: %w", err)
	}
	return nil
}

func snapshotRecoveryError(currentErr, previousErr error) error {
	return fmt.Errorf("state: no valid snapshot: %w", errors.Join(currentErr, previousErr))
}

func (s *stateStore) installSnapshot(state stateFile, version model.StateVersion, content []byte) {
	validationVersion := version
	if validationVersion.Generation == 0 {
		validationVersion.Generation = 1
	}
	if err := validationVersion.Validate(); err != nil {
		panic(fmt.Sprintf("install invalid state version: %v", err))
	}
	ensureStateMaps(&state)
	before := s.state
	s.state = state
	s.advanceCommittedVersionLocked(version, &before)
	s.businessVersion = version
	s.runtimeHistoryRef = runtimeHistoryReference{}
	if err := validateRuntimeHistoryReference(state.RuntimeHistoryRef); err == nil {
		s.runtimeHistoryRef = state.RuntimeHistoryRef
	}
	s.committedSnapshot = append(s.committedSnapshot[:0], content...)
	s.durabilityUncertain = false
	publishRuntimeEnhancementAuthorityLocked(s)
}

func (s *stateStore) hydrateRuntimeHistoryLocked(legacy bool) error {
	defer publishRuntimeEnhancementAuthorityLocked(s)
	if s.backend == nil {
		return nil
	}
	if s.runtimeHistory == nil {
		s.runtimeHistory = newMemoryRuntimeHistoryStore()
	}
	if legacy {
		snapshot := runtimeHistoryFromState(s.state)
		if s.version.Generation > 0 {
			if err := validateRuntimeHistorySnapshot(snapshot, s.state.Profiles, s.version); err != nil {
				return err
			}
		}
		// The first schema-v11 write stages an identity reset and publishes the
		// JSON reference before promotion. Do not overwrite a database still
		// named by the current or previous legacy snapshot during hydration.
		s.runtimeHistoryRef = runtimeHistoryReference{}
		s.state.RuntimeHistoryRef = runtimeHistoryReference{}
		return nil
	}
	reference := s.state.RuntimeHistoryRef
	if err := validateRuntimeHistoryReference(reference); err != nil {
		return err
	}
	if err := s.runtimeHistory.ReconcilePending(reference, s.businessVersion); err != nil {
		return err
	}
	snapshot, historyVersion, err := s.runtimeHistory.Load(reference)
	if err != nil {
		return err
	}
	if historyVersion.Lineage != s.businessVersion.Lineage {
		return fmt.Errorf("runtime history: lineage differs from business state")
	}
	combinedVersion := s.businessVersion
	if historyVersion.Generation > combinedVersion.Generation {
		combinedVersion = historyVersion
	}
	if err := validateRuntimeHistorySnapshot(snapshot, s.state.Profiles, combinedVersion); err != nil {
		return err
	}
	installRuntimeHistory(&s.state, snapshot)
	s.runtimeHistoryRef = reference
	s.setVersionLocked(combinedVersion)
	return nil
}

func decodeStateSnapshot(content []byte) (stateFile, model.StateVersion, bool, error) {
	return decodeStateSnapshotWithLimit(content, maxStateSnapshotBytes)
}

func (s *stateStore) decodeStateSnapshot(content []byte) (stateFile, model.StateVersion, bool, error) {
	return decodeStateSnapshotWithLimit(content, stateSnapshotBytesLimit(s))
}

func decodeStateSnapshotWithLimit(content []byte, limit int) (stateFile, model.StateVersion, bool, error) {
	if err := validateStateSnapshotSize(content, limit); err != nil {
		return stateFile{}, model.StateVersion{}, false, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(content, &fields); err != nil {
		return stateFile{}, model.StateVersion{}, false, fmt.Errorf("parse JSON: %w", err)
	}
	if fields == nil {
		return stateFile{}, model.StateVersion{}, false, fmt.Errorf("state snapshot must be a JSON object")
	}
	schemaJSON, enveloped := fields["schema_version"]
	if !enveloped {
		if err := validateStateJSONFields(fields, legacyStateJSONFields, "legacy state"); err != nil {
			return stateFile{}, model.StateVersion{}, false, err
		}
		var legacy legacyStateFile
		if err := decodeStrictJSON(content, &legacy); err != nil {
			return stateFile{}, model.StateVersion{}, false, fmt.Errorf("parse legacy state: %w", err)
		}
		lineage, err := newStateLineage()
		if err != nil {
			return stateFile{}, model.StateVersion{}, false, err
		}
		state := migrateLegacyState(legacy, lineage)
		ensureStateMaps(&state)
		migrateRuntimeEvidenceProvenanceEpoch(&state)
		migrateRuntimePaginationState(&state)
		state.MutationJournalGeneration = initialMutationJournalGeneration
		journalMigrated, err := migrateProfileSourceNameAuthorityState(&state)
		if err != nil {
			return stateFile{}, model.StateVersion{}, false, err
		}
		if err := validateProfileSourceNameAuthorityState(&state); err != nil {
			return stateFile{}, model.StateVersion{}, false, err
		}
		if err := validateProfileContentReferenceState(&state, true); err != nil {
			return stateFile{}, model.StateVersion{}, false, err
		}
		normalized, err := validateAndNormalizeMutationJournal(&state)
		if err != nil {
			return stateFile{}, model.StateVersion{}, false, err
		}
		if normalized || journalMigrated {
			if err := advanceMutationJournalGeneration(&state); err != nil {
				return stateFile{}, model.StateVersion{}, false, err
			}
		}
		return state, model.StateVersion{Lineage: lineage}, true, nil
	}

	var schemaVersion int
	if err := json.Unmarshal(schemaJSON, &schemaVersion); err != nil {
		return stateFile{}, model.StateVersion{}, false, fmt.Errorf("parse schema_version: %w", err)
	}
	if schemaVersion > currentStateSchema {
		return stateFile{}, model.StateVersion{}, false, fmt.Errorf("%w: got %d, support up to %d", errFutureStateSchema, schemaVersion, currentStateSchema)
	}
	if schemaVersion < 1 {
		return stateFile{}, model.StateVersion{}, false, fmt.Errorf("invalid schema_version %d", schemaVersion)
	}
	allowedFields := legacyEnvelopeJSONFields
	if schemaVersion >= stateLineageSchema {
		allowedFields = preRuntimeHistoryEnvelopeJSONFields
	}
	if schemaVersion >= runtimeHistorySQLiteStateSchema {
		allowedFields = envelopeJSONFields
	}
	if err := validateStateJSONFields(fields, allowedFields, "state envelope"); err != nil {
		return stateFile{}, model.StateVersion{}, false, err
	}
	var rawEnvelope struct {
		SchemaVersion  int                      `json:"schema_version"`
		Lineage        string                   `json:"lineage"`
		Generation     uint64                   `json:"generation"`
		RuntimeHistory *runtimeHistoryReference `json:"runtime_history"`
		State          json.RawMessage          `json:"state"`
	}
	if err := json.Unmarshal(content, &rawEnvelope); err != nil {
		return stateFile{}, model.StateVersion{}, false, fmt.Errorf("parse versioned state: %w", err)
	}
	if rawEnvelope.Generation == 0 {
		return stateFile{}, model.StateVersion{}, false, fmt.Errorf("invalid generation 0")
	}
	if len(rawEnvelope.State) == 0 || bytes.Equal(bytes.TrimSpace(rawEnvelope.State), []byte("null")) {
		return stateFile{}, model.StateVersion{}, false, fmt.Errorf("state payload is required")
	}

	var state stateFile
	var version model.StateVersion
	rewrite := schemaVersion < currentStateSchema
	if schemaVersion < stateLineageSchema {
		lineage, err := newStateLineage()
		if err != nil {
			return stateFile{}, model.StateVersion{}, false, err
		}
		var legacy legacyStateFile
		if err := decodeStrictJSON(rawEnvelope.State, &legacy); err != nil {
			return stateFile{}, model.StateVersion{}, false, fmt.Errorf("parse state payload: %w", err)
		}
		state = migrateLegacyState(legacy, lineage)
		version = model.StateVersion{Lineage: lineage, Generation: rawEnvelope.Generation}
	} else {
		version = model.StateVersion{Lineage: rawEnvelope.Lineage, Generation: rawEnvelope.Generation}
		if err := version.ValidateCommitted(); err != nil {
			return stateFile{}, model.StateVersion{}, false, fmt.Errorf("state: %w", err)
		}
		if schemaVersion < profileCompileSummaryRetirementStateSchema {
			var legacy legacyProfileCompileSummaryStateFile
			if err := decodeStrictJSON(rawEnvelope.State, &legacy); err != nil {
				return stateFile{}, model.StateVersion{}, false, fmt.Errorf("parse state payload: %w", err)
			}
			state = migrateProfileCompileSummaryState(legacy)
		} else if schemaVersion < profileContentReferenceStateSchema {
			var legacy legacyInlineProfileContentStateFile
			if err := decodeStrictJSON(rawEnvelope.State, &legacy); err != nil {
				return stateFile{}, model.StateVersion{}, false, fmt.Errorf("parse state payload: %w", err)
			}
			state = migrateInlineProfileContentState(legacy)
		} else if schemaVersion < runtimeHistorySQLiteStateSchema {
			if err := decodeStrictJSON(rawEnvelope.State, &state); err != nil {
				return stateFile{}, model.StateVersion{}, false, fmt.Errorf("parse state payload: %w", err)
			}
		} else {
			if rawEnvelope.RuntimeHistory == nil {
				return stateFile{}, model.StateVersion{}, false, fmt.Errorf("state: runtime history reference is required")
			}
			if err := validateRuntimeHistoryReference(*rawEnvelope.RuntimeHistory); err != nil {
				return stateFile{}, model.StateVersion{}, false, err
			}
			var business businessStateFile
			if err := decodeStrictJSON(rawEnvelope.State, &business); err != nil {
				return stateFile{}, model.StateVersion{}, false, fmt.Errorf("parse state payload: %w", err)
			}
			state = stateFromBusinessState(business, *rawEnvelope.RuntimeHistory)
		}
	}
	ensureStateMaps(&state)
	journalMigrated := false
	if schemaVersion < profileSourceNameAuthorityStateSchema {
		var err error
		journalMigrated, err = migrateProfileSourceNameAuthorityState(&state)
		if err != nil {
			return stateFile{}, model.StateVersion{}, false, err
		}
	}
	if err := validateProfileSourceNameAuthorityState(&state); err != nil {
		return stateFile{}, model.StateVersion{}, false, err
	}
	if err := validateProfileContentReferenceState(
		&state,
		schemaVersion < profileContentReferenceStateSchema,
	); err != nil {
		return stateFile{}, model.StateVersion{}, false, err
	}
	if schemaVersion < runtimeEvidenceProvenanceStateSchema {
		migrateRuntimeEvidenceProvenanceEpoch(&state)
	}
	if schemaVersion < runtimePaginationStateSchema {
		migrateRuntimePaginationState(&state)
	}
	if err := validateRuntimeEvidenceState(&state, version); err != nil {
		return stateFile{}, model.StateVersion{}, false, err
	}
	if err := validateRuntimePaginationState(&state); err != nil {
		return stateFile{}, model.StateVersion{}, false, err
	}
	if schemaVersion < mutationJournalGenerationStateSchema {
		state.MutationJournalGeneration = rawEnvelope.Generation
	} else if state.MutationJournalGeneration == 0 {
		return stateFile{}, model.StateVersion{}, false, errors.New("state: mutation journal generation must be positive")
	}
	normalized, err := validateAndNormalizeMutationJournal(&state)
	if err != nil {
		return stateFile{}, model.StateVersion{}, false, err
	}
	if normalized || journalMigrated {
		if err := advanceMutationJournalGeneration(&state); err != nil {
			return stateFile{}, model.StateVersion{}, false, err
		}
		rewrite = true
	}
	return state, version, rewrite, nil
}

var envelopeJSONFields = map[string]struct{}{
	"schema_version":  {},
	"lineage":         {},
	"generation":      {},
	"runtime_history": {},
	"state":           {},
}

var preRuntimeHistoryEnvelopeJSONFields = map[string]struct{}{
	"schema_version": {},
	"lineage":        {},
	"generation":     {},
	"state":          {},
}

var legacyEnvelopeJSONFields = map[string]struct{}{
	"schema_version": {},
	"generation":     {},
	"state":          {},
}

var legacyStateJSONFields = map[string]struct{}{
	"last_profile_id":               {},
	"profiles":                      {},
	"runtime_policy":                {},
	"rule_overlays":                 {},
	"decision_cache":                {},
	"observations":                  {},
	"metric_samples":                {},
	"runtime_changes":               {},
	"mutation_journal":              {},
	"mutation_dedupe_floor_unix_ms": {},
}

func validateStateJSONFields(
	fields map[string]json.RawMessage,
	allowed map[string]struct{},
	scope string,
) error {
	for field := range fields {
		if _, ok := allowed[field]; !ok {
			return fmt.Errorf("%s contains unsupported field %q", scope, field)
		}
	}
	return nil
}

func (s *stateStore) writeLocked() error {
	return s.writeLockedFrom(nil)
}

func (s *stateStore) writeLockedFrom(before *stateFile, updates ...interactionRow) error {
	// Publish only the resulting committed generation/certainty. An enclosing
	// authority mutation keeps the head unavailable until its rollback/terminal
	// anchor boundary has completed; this adds no persistence operation.
	defer publishRuntimeEnhancementAuthorityLocked(s)
	if s.coreState != nil {
		return s.writeCoreStateLockedFrom(before, updates...)
	}
	if s.backend == nil {
		return nil
	}
	if hasSubstantiveEnhancementGrantState(s.state.EnhancementGrants) {
		return errors.New("state: legacy JSON writer cannot preserve enhancement grants; Core SQLite28 is required")
	}
	if s.runtimeHistory == nil {
		s.runtimeHistory = newMemoryRuntimeHistoryStore()
	}
	if s.runtimeHistoryRef != (runtimeHistoryReference{}) &&
		s.businessVersion.Generation > 0 {
		if err := s.runtimeHistory.ReconcilePending(
			s.runtimeHistoryRef,
			s.businessVersion,
		); err != nil {
			return fmt.Errorf("state: reconcile runtime history: %v", err)
		}
	}
	// Immutable profile bodies must be durable before a JSON snapshot can
	// publish their references. A later snapshot failure may leave an orphan,
	// but it cannot expose a reference to a missing blob.
	if err := s.ensureProfileContentBlobsLocked(); err != nil {
		return err
	}
	nextVersion, err := s.nextVersionLocked()
	if err != nil {
		return err
	}
	if err := validateRuntimeEvidenceState(&s.state, nextVersion); err != nil {
		return err
	}
	if err := validateRuntimePaginationState(&s.state); err != nil {
		return err
	}
	if err := validateProfileSourceNameAuthorityState(&s.state); err != nil {
		return err
	}

	businessChanged := before == nil || !reflect.DeepEqual(
		businessStateFromState(*before),
		businessStateFromState(s.state),
	)
	reference := s.runtimeHistoryRef
	newReference := reference == (runtimeHistoryReference{})
	if newReference {
		var err error
		reference, err = newRuntimeHistoryReference()
		if err != nil {
			return err
		}
		s.runtimeHistoryRef = reference
		s.state.RuntimeHistoryRef = reference
		businessChanged = true
	}

	var delta runtimeHistoryDelta
	var resetSnapshot *runtimeHistorySnapshot
	historyReadyAtTarget := false
	if newReference {
		snapshot := runtimeHistoryFromState(s.state)
		if err := validateRuntimeHistorySnapshot(snapshot, s.state.Profiles, nextVersion); err != nil {
			return err
		}
		resetSnapshot = &snapshot
	} else if before != nil {
		delta = runtimeHistoryDeltaBetween(*before, s.state)
	} else {
		persisted, historyVersion, err := s.runtimeHistory.Load(reference)
		if err != nil {
			return err
		}
		if historyVersion == nextVersion {
			historyReadyAtTarget = reflect.DeepEqual(
				persisted,
				runtimeHistoryFromState(s.state),
			)
		}
		if !historyReadyAtTarget {
			delta = runtimeHistoryDeltaFromSnapshot(persisted, s.state)
		}
	}

	if !businessChanged {
		if !historyReadyAtTarget {
			if err := s.runtimeHistory.Commit(reference, delta, nextVersion); err != nil {
				if !runtimeHistoryTransactionMayHaveCommitted(err) {
					return err
				}
				s.advanceCommittedVersionLocked(nextVersion, before)
				s.state.RuntimeHistoryRef = reference
				s.durabilityUncertain = true
				return &runtimeHistoryCommitError{err: err}
			}
		}
		s.advanceCommittedVersionLocked(nextVersion, before)
		s.state.RuntimeHistoryRef = reference
		s.durabilityUncertain = false
		return nil
	}

	prepared := false
	discardPrepared := func() error {
		if !prepared {
			if newReference {
				s.runtimeHistoryRef = runtimeHistoryReference{}
				s.state.RuntimeHistoryRef = runtimeHistoryReference{}
			}
			return nil
		}
		discardErr := s.runtimeHistory.DiscardPending(reference)
		prepared = false
		if newReference {
			s.runtimeHistoryRef = runtimeHistoryReference{}
			s.state.RuntimeHistoryRef = runtimeHistoryReference{}
		}
		if discardErr != nil {
			return fmt.Errorf("state: discard runtime history preparation: %v", discardErr)
		}
		return nil
	}
	var prepareErr error
	if resetSnapshot != nil {
		prepareErr = s.runtimeHistory.PrepareReset(reference, *resetSnapshot, nextVersion)
		prepared = prepareErr == nil || runtimeHistoryTransactionMayHaveCommitted(prepareErr)
	} else if !historyReadyAtTarget && len(delta.Profiles) > 0 {
		prepareErr = s.runtimeHistory.Prepare(reference, delta, nextVersion)
		prepared = prepareErr == nil || runtimeHistoryTransactionMayHaveCommitted(prepareErr)
	}
	if prepareErr != nil {
		discardErr := discardPrepared()
		return errors.Join(
			fmt.Errorf("state: prepare runtime history: %v", prepareErr),
			discardErr,
		)
	}
	encoded, err := json.Marshal(struct {
		SchemaVersion  int                      `json:"schema_version"`
		Lineage        string                   `json:"lineage"`
		Generation     uint64                   `json:"generation"`
		RuntimeHistory *runtimeHistoryReference `json:"runtime_history"`
		State          businessStateFile        `json:"state"`
	}{
		SchemaVersion:  currentStateSchema,
		Lineage:        nextVersion.Lineage,
		Generation:     nextVersion.Generation,
		RuntimeHistory: &reference,
		State:          businessStateFromState(s.state),
	})
	if err != nil {
		return errors.Join(fmt.Errorf("state: encode: %w", err), discardPrepared())
	}
	encoded = append(encoded, '\n')
	if err := validateStateSnapshotSize(encoded, stateSnapshotBytesLimit(s)); err != nil {
		return errors.Join(err, discardPrepared())
	}
	commitErr := s.backend.Commit(encoded, s.committedSnapshot)
	if commitErr != nil && !snapshotWasReplaced(commitErr) {
		return errors.Join(commitErr, discardPrepared())
	}
	if before == nil && len(s.committedSnapshot) != 0 {
		if previous, _, _, err := s.decodeStateSnapshot(s.committedSnapshot); err == nil {
			before = &previous
		}
	}
	s.advanceCommittedVersionLocked(nextVersion, before)
	s.businessVersion = nextVersion
	s.state.RuntimeHistoryRef = reference
	s.committedSnapshot = append(s.committedSnapshot[:0], encoded...)
	promoteErr := error(nil)
	if prepared {
		promoteErr = s.runtimeHistory.Promote(reference, nextVersion)
		if promoteErr != nil {
			promoteErr = &snapshotCommitError{err: fmt.Errorf(
				"promote runtime history: %w",
				promoteErr,
			)}
		}
	}
	s.durabilityUncertain = snapshotWasReplaced(commitErr) || promoteErr != nil
	return errors.Join(commitErr, promoteErr)
}

// Storage only. The caller owns publication, after the installed generation
// or rollback and any accompanying learning state have been settled.
func (s *stateStore) writeCoreStateLockedFrom(before *stateFile, updates ...interactionRow) error {
	if s.coreState == nil {
		return errors.New("state: Core SQLite store is missing")
	}
	if err := s.ensureProfileContentBlobsLocked(); err != nil {
		return err
	}
	nextVersion, err := s.nextVersionLocked()
	if err != nil {
		return err
	}
	// SQLite Commit validates pagination and every observation and sample
	// on the materialized candidate before it starts the transaction.
	if err := validateProfileSourceNameAuthorityState(&s.state); err != nil {
		return err
	}
	// ensureProfileContentBlobsLocked already validated the exact references
	// under this writer, before checking the referenced content.
	if err := validateRuntimeHistoryReference(s.runtimeHistoryRef); err != nil {
		return err
	}
	if s.state.RuntimeHistoryRef != s.runtimeHistoryRef {
		return errCoreStateIdentity
	}
	var baseline stateFile
	if before != nil {
		baseline = *before
	} else {
		persisted, err := s.coreState.Load()
		if err != nil {
			return fmt.Errorf("state: read Core SQLite predecessor: %w", err)
		}
		if persisted.version != s.version || persisted.rewriteBaseline != nil {
			return errors.New("state: Core SQLite predecessor differs from the in-memory version")
		}
		baseline = persisted.state
	}
	expectedVersion := s.version
	err = s.coreState.Commit(
		s.runtimeHistoryRef,
		baseline,
		s.state,
		expectedVersion,
		nextVersion,
		updates...,
	)
	if err != nil {
		if !coreStateTransactionMayHaveCommitted(err) {
			return err
		}
		s.advanceCommittedVersionLocked(nextVersion, &baseline)
		s.businessVersion = nextVersion
		s.state.RuntimeHistoryRef = s.runtimeHistoryRef
		s.committedSnapshot = nil
		s.durabilityUncertain = true
		return &coreStateCommitError{err: err}
	}
	s.advanceCommittedVersionLocked(nextVersion, &baseline)
	s.businessVersion = nextVersion
	s.state.RuntimeHistoryRef = s.runtimeHistoryRef
	s.committedSnapshot = nil
	s.durabilityUncertain = false
	return nil
}

func stateSnapshotBytesLimit(store *stateStore) int {
	if store != nil && store.stateSnapshotBytesLimit > 0 {
		return store.stateSnapshotBytesLimit
	}
	return maxStateSnapshotBytes
}

func validateStateSnapshotSize(content []byte, limit int) error {
	if limit <= 0 {
		limit = maxStateSnapshotBytes
	}
	if len(content) > limit {
		return fmt.Errorf("%w: got %d bytes, limit %d", ErrStateSnapshotTooLarge, len(content), limit)
	}
	return nil
}
