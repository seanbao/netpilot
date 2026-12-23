package appservice

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/policycatalog"
)

const (
	defaultStrategy                         = "balanced"
	defaultRuntimeLogLevel                  = "error"
	defaultCacheTTLSeconds                  = int64(7 * 24 * 60 * 60)
	defaultProbeTimeoutMS                   = 5000
	maxObservations                         = 1000
	maxLiveRuntimeObservations              = 256
	liveRuntimeObservationTTLSeconds int64  = 2 * 60
	maxMetricSamples                        = 1000
	maxRuntimeChanges                       = 200
	maxProfiles                             = 256
	maxDefaultStoreDataDirBytes             = 4096
	runtimeSaveMinInterval                  = 2 * time.Second
	initialMutationJournalGeneration uint64 = 1
)

type storedProfile struct {
	TransferControls  *storedTargetTransferControls      `json:"transfer_controls,omitempty"`
	SelectorOverrides *storedSelectorOverrides           `json:"selector_overrides,omitempty"`
	RepairInputs      *storedProfileRepairInputs         `json:"repair_inputs,omitempty"`
	Profile           *model.Profile                     `json:"profile"`
	ContentRef        model.ProfileContentDescriptor     `json:"content_ref"`
	Content           string                             `json:"-"`
	UpdatedAt         int64                              `json:"updated_at"`
	Subscription      *model.ProfileSubscriptionMetadata `json:"subscription,omitempty"`
	History           []storedProfileRevision            `json:"history,omitempty"`
}

type stateFile struct {
	// Desired grants are a SQLite28 business projection, never a legacy JSON
	// execution capability. Old-format import materializes pending review only.
	EnhancementGrants            *model.EnhancementGrantCollection   `json:"-"`
	RuntimeScopedTargetCache     *runtimeEnhancementTargetCacheState `json:"-"`
	RuntimePersistentRepairs     *runtimePersistentRepairState       `json:"runtime_persistent_repairs,omitempty"`
	RuntimeTemporaryTargetRoutes *runtimeTemporaryTargetRouteState   `json:"runtime_temporary_target_routes,omitempty"`
	RuntimeDNSEvidence           *runtimeDNSEvidenceState            `json:"runtime_dns_evidence,omitempty"`
	RuntimeTargetLearning        *runtimeTargetLearningState         `json:"runtime_target_learning,omitempty"`
	RuntimeHistoryRef            runtimeHistoryReference             `json:"-"`
	LastProfileID                string                              `json:"last_profile_id,omitempty"`
	Profiles                     map[string]storedProfile            `json:"profiles,omitempty"`
	RuntimePolicy                map[string]model.RuntimePolicy      `json:"runtime_policy,omitempty"`
	// RoutingPolicy is the schema-13 desired-state authority. RuntimePolicy is
	// retained as a derived in-memory compatibility projection until all legacy
	// consumers are retired.
	RoutingPolicy                   map[string]model.RoutingPolicyBundle  `json:"-"`
	RoutingPolicyAuthority          model.RoutingPolicyAuthority          `json:"-"`
	RuleOverlays                    map[string][]model.RuleOverlay        `json:"rule_overlays,omitempty"`
	AppVpnScopes                    map[string]model.AppVpnScope          `json:"app_vpn_scopes,omitempty"`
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

type processRuntimeObservation struct {
	observation model.RuntimeObservation
	seenAt      int64
}

type stateStore struct {
	runtimeAuthority               *runtimeEnhancementAuthority
	scopedEnhancementLearning      *runtimeEnhancementTargetLearningStore
	scopedEnhancementCacheMutation *runtimeEnhancementTargetCacheMutation
	enhancementGrantCommitted      map[string]enhancementGrantCommittedAnchor
	// Verified current SQLite consent may be revalidated once against a newly
	// admitted native source. This is not an execution anchor or raw history custody.
	enhancementGrantResume             map[string]enhancementGrantResumeCandidate
	enhancementGrantResumeOwners       map[string]struct{}
	enhancementGrantResumeBlocked      map[string]struct{}
	enhancementRuntimeClockUnixMS      int64
	enhancementGrantPreviews           map[string]enhancementGrantReviewLease
	enhancementGrantReviewClockUnixMS  int64
	runtimePersistentRepairPreviews    map[string]runtimePersistentRepairPreviewLease
	runtimePersistentRepairClockUnixMS atomic.Int64
	runtimeTemporaryTargetPreviews     map[string]runtimeTemporaryTargetPreviewLease
	runtimeTemporaryTargetIssued       []runtimeTemporaryTargetIssued
	runtimePersistentRepairIssued      []runtimePersistentRepairIssued
	runtimeTemporaryTargetClockUnixMS  atomic.Int64
	runtimeArtifactIssued              []runtimeArtifactTicket
	runtimeCatalogAccepted             *runtimeCatalogAccepted
	runtimeCatalogIssued               []runtimeCatalogIssued
	runtimeDNSClockUnixMS              int64
	dnsOffer                           atomic.Pointer[dnsCommitOffer]
	runtimeTargetIssued                []runtimeTargetIssuedSnapshot
	runtimeTargetClockUnixMS           int64
	// Native stream custody is process-local and bounded independently of the
	// diagnostic event ring. Persisted raw telemetry cannot restore authority.
	runtimeTargetTransfers map[runtimeTransferKey]*runtimeTargetTransferStream
	mu                     deadlineMutex
	backend                snapshotBackend
	runtimeHistory         runtimeHistoryStore
	// coreState is the schema-12 production authority. backend and the D2
	// runtimeHistory interface remain available only for one-time JSON/SQLite
	// migration and focused legacy backend tests.
	coreState         *sqliteCoreStateStore
	runtimeHistoryRef runtimeHistoryReference
	state             stateFile
	// profileContentStaging owns bounded transport bodies and durable
	// mutation pins. Neither bearer leases nor raw bodies are serialized into
	// stateFile or the mutation journal.
	profileContentStaging *profileContentStagingStore
	// profileContentBlobs owns immutable raw profile bodies. stateFile persists
	// only ContentRef; Content is hydrated into the in-memory snapshot.
	profileContentBlobs profileContentBlobStore
	profileExportMu     sync.Mutex           // Serializes export encodes outside the state lock.
	profileExport       *profileBackupExport // Protected by mu.
	// liveObservations is process-local connection state: active Mihomo
	// connections plus a short, bounded recent-closed window. It is deliberately
	// kept outside stateFile. Only a separately committed native target admission
	// can associate its raw transfer windows with target evidence.
	liveObservations map[string]map[string]processRuntimeObservation
	version          model.StateVersion
	// The most recently read committed configuration. Access is under mu;
	// captures may keep using the frozen projection after it is replaced.
	runtimeConfigProjection *runtimeConfigStaticProjection
	configProjectionVersion uint64
	// businessVersion names the JSON snapshot in committedSnapshot. Runtime
	// history can advance the combined Core version independently in SQLite.
	businessVersion                   model.StateVersion
	committedSnapshot                 []byte
	lastRuntimeSaveAt                 time.Time
	runtimeSavePending                bool
	runtimeSaveTimer                  *time.Timer
	runtimeSaveErr                    error
	runtimeSaveBaseline               *stateFile
	runtimeSaveBaselineSharedBusiness bool
	durabilityUncertain               bool
	lifecycle                         stateLifecycle
	// Tests may lower these limits. Zero selects the production default. Limits
	// are deliberately not persisted: opening a snapshot always applies the
	// current binary's fail-closed policy.
	mutationJournalEntryLimit int
	mutationJournalBytesLimit int
	stateSnapshotBytesLimit   int
}

func (s *stateStore) liveRuntimeObservationsLocked(profileID string) map[string]processRuntimeObservation {
	if s.liveObservations == nil {
		s.liveObservations = make(map[string]map[string]processRuntimeObservation)
	}
	live := s.liveObservations[profileID]
	if live == nil {
		live = make(map[string]processRuntimeObservation)
		s.liveObservations[profileID] = live
	}
	return live
}

var defaultState = struct {
	sync.Mutex
	service *Service
}{
	service: newServiceWithStore(newMemoryStore()),
}

func defaultService() *Service {
	defaultState.Lock()
	defer defaultState.Unlock()
	if defaultState.service == nil {
		defaultState.service = newServiceWithStore(newMemoryStore())
	}
	return defaultState.service
}

// DefaultService returns the process-owned Core service used by the Go Mobile
// boundary. Cross-platform transports should depend on Service explicitly in
// tests and use this owner only at the production composition root.
func DefaultService() *Service {
	return defaultService()
}

// ReplaceDefaultStore atomically flushes and retires the process-owned store
// before installing a file-backed replacement. A failed replacement leaves the
// previous service usable, so callers never orphan an in-memory writer.
func ReplaceDefaultStore(dataDir string) error {
	if dataDir == "" || len(dataDir) > maxDefaultStoreDataDirBytes || !utf8.ValidString(dataDir) ||
		strings.TrimSpace(dataDir) != dataDir || !filepath.IsAbs(dataDir) || filepath.Clean(dataDir) != dataDir {
		return fmt.Errorf("initialize: data_dir must be a clean absolute path")
	}
	for _, value := range dataDir {
		if unicode.IsControl(value) {
			return fmt.Errorf("initialize: data_dir contains a control character")
		}
	}
	defaultState.Lock()
	defer defaultState.Unlock()
	if defaultState.service == nil {
		defaultState.service = newServiceWithStore(newMemoryStore())
	}
	return replaceDefaultStoreLocked(defaultState.service, dataDir)
}

func newMemoryStore() *stateStore {
	version := mustNewStateVersion()
	state := emptyState()
	materializeEnhancementGrantState(&state)
	store := &stateStore{
		runtimeAuthority:      newRuntimeEnhancementAuthority(),
		state:                 state,
		version:               version,
		businessVersion:       version,
		profileContentStaging: newMemoryProfileContentStagingStore(),
		profileContentBlobs:   newMemoryProfileContentBlobStore(),
	}
	publishRuntimeEnhancementAuthorityLocked(store)
	return store
}

func newFileStore(dataDir string) (*stateStore, error) {
	dataDir = strings.TrimSpace(dataDir)
	if dataDir == "" {
		return nil, fmt.Errorf("initialize: data_dir is required")
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("initialize: create data dir: %w", err)
	}
	tombstone, err := inspectCoreStateTombstone(dataDir)
	if err != nil {
		return nil, err
	}
	if tombstone != nil {
		if _, err := os.Lstat(filepath.Join(dataDir, runtimeHistoryDatabaseName)); errors.Is(err, fs.ErrNotExist) {
			return nil, errors.New("initialize: Core SQLite database is missing after schema-13 installation")
		} else if err != nil {
			return nil, fmt.Errorf("initialize: inspect Core SQLite database: %w", err)
		}
	}
	initialVersion := mustNewStateVersion()
	initialVersion.Generation = 0
	staging, err := newFileProfileContentStagingStore(dataDir)
	if err != nil {
		return nil, err
	}
	blobs, err := newFileProfileContentBlobStore(dataDir)
	if err != nil {
		return nil, err
	}
	runtimeHistory, err := newSQLiteRuntimeHistoryStore(dataDir)
	if err != nil {
		return nil, err
	}
	loaded := false
	defer func() {
		if !loaded {
			_ = runtimeHistory.Close()
		}
	}()
	store := &stateStore{
		runtimeAuthority:      newRuntimeEnhancementAuthority(),
		backend:               newFileSnapshotBackend(filepath.Join(dataDir, stateFileName)),
		runtimeHistory:        runtimeHistory,
		state:                 emptyState(),
		version:               initialVersion,
		businessVersion:       initialVersion,
		profileContentStaging: staging,
		profileContentBlobs:   blobs,
	}
	coreState := newSQLiteCoreStateStore(runtimeHistory)
	installed, err := coreState.Installed()
	if err != nil {
		return nil, fmt.Errorf("initialize: inspect core state: %w", err)
	}
	if installed {
		store.coreState = coreState
		if err := store.loadInstalledCoreState(coreState); err != nil {
			return nil, err
		}
	} else {
		if tombstone != nil {
			return nil, errors.New("initialize: Core SQLite database is uninitialized after schema-13 installation")
		}
		if err := store.load(); err != nil {
			return nil, err
		}
		if store.version.Generation == 0 {
			store.mu.Lock()
			err = store.writeLocked()
			store.mu.Unlock()
			if err != nil {
				return nil, err
			}
		}
		if err := coreState.Initialize(&store.state, store.version); err != nil {
			return nil, fmt.Errorf("initialize: migrate core state to SQLite: %w", err)
		}
		store.coreState = coreState
	}
	if err := ensureCoreStateTombstone(dataDir, store.runtimeHistoryRef, tombstone); err != nil {
		return nil, err
	}
	activeMutationPins, err := activeMutationPinDescriptors(store.state)
	if err != nil {
		return nil, fmt.Errorf("initialize: %w", err)
	}
	if err := staging.reconcilePins(activeMutationPins); err != nil {
		return nil, err
	}
	store.mu.Lock()
	if err := store.migrateOversizedDefaultPoliciesLocked(); err != nil {
		store.mu.Unlock()
		return nil, fmt.Errorf("initialize: migrate default policy paths: %w", err)
	}
	err = store.pruneProfileContentBlobsAtStartupLocked(time.Now())
	if err == nil {
		publishRuntimeEnhancementAuthorityLocked(store)
	}
	store.mu.Unlock()
	if err != nil {
		return nil, fmt.Errorf("initialize: profile content GC: %w", err)
	}
	loaded = true
	return store, nil
}

func (s *stateStore) loadInstalledCoreState(coreState *sqliteCoreStateStore) error {
	loaded, currentErr := coreState.Load()
	if currentErr == nil {
		s.installSnapshot(loaded.state, loaded.version, nil)
		currentErr = s.prepareLoadedProfileContentsLocked(&s.state)
		if currentErr == nil {
			if loaded.rewriteBaseline != nil {
				s.mu.Lock()
				err := s.writeLockedFrom(loaded.rewriteBaseline)
				s.mu.Unlock()
				if err != nil {
					return fmt.Errorf("initialize: normalize core state: %w", err)
				}
			}
			retainLoadedEnhancementGrantCandidates(s)
			return nil
		}
		currentErr = fmt.Errorf("hydrate current profile content: %w", currentErr)
	} else {
		currentErr = fmt.Errorf("load current Core state: %w", currentErr)
	}

	recovery, recoveryErr := coreState.LoadRecovery()
	if recoveryErr != nil {
		return fmt.Errorf(
			"initialize: no valid Core state: %w",
			errors.Join(currentErr, fmt.Errorf("load recovery checkpoint: %w", recoveryErr)),
		)
	}
	recovered := recovery.state
	if err := s.prepareLoadedProfileContentsLocked(&recovered); err != nil {
		return fmt.Errorf(
			"initialize: no valid Core state: %w",
			errors.Join(currentErr, fmt.Errorf("hydrate recovery profile content: %w", err)),
		)
	}
	lineage, err := newStateLineage()
	if err != nil {
		return fmt.Errorf("initialize: fork Core recovery lineage: %w", err)
	}
	// Recovery intentionally discards runtime observations and all learned
	// evidence. The business predecessor and durable mutation receipts survive,
	// but cannot attest to the lost current lineage.
	migrateRuntimeEvidenceProvenanceEpoch(&recovered)
	ensureStateMaps(&recovered)
	if err := suspendEnhancementGrantsForRecovery(&recovered); err != nil {
		return fmt.Errorf("initialize: suspend recovered enhancement grants: %w", err)
	}
	targetVersion := model.StateVersion{Lineage: lineage, Generation: 1}
	if err := coreState.ResetFromRecovery(
		recovered,
		recovery.checkpoint,
		recovery.currentVersion,
		targetVersion,
	); err != nil {
		return fmt.Errorf("initialize: reset Core state from recovery: %w", err)
	}
	s.installSnapshot(recovered, targetVersion, nil)
	return nil
}

func emptyState() stateFile {
	return stateFile{
		Profiles:      make(map[string]storedProfile),
		RuntimePolicy: make(map[string]model.RuntimePolicy),
		RoutingPolicy: make(map[string]model.RoutingPolicyBundle),
		RoutingPolicyAuthority: model.RoutingPolicyAuthority{
			Version:        routingPolicyAuthorityVersion,
			MigrationState: model.RoutingPolicyMigrationLegacyHostPreferenceNeeded,
		},
		RuleOverlays:                    make(map[string][]model.RuleOverlay),
		AppVpnScopes:                    make(map[string]model.AppVpnScope),
		DecisionCache:                   make(map[string][]model.DecisionCache),
		Observations:                    make(map[string][]model.RuntimeObservation),
		MetricSamples:                   make(map[string][]model.MetricSample),
		MetricSampleRetentionSaturated:  make(map[string]bool),
		RuntimeChanges:                  make(map[string][]model.RuntimeChange),
		RuntimeChangeRetentionSaturated: make(map[string]bool),
		RuntimeChangeSequence:           make(map[string]uint64),
		MutationJournalGeneration:       initialMutationJournalGeneration,
		MutationJournal:                 make(map[string]storedMutationRecord),
	}
}

func (s *stateStore) saveLocked() error {
	return s.saveLockedFrom(nil)
}

func (s *stateStore) saveLockedFrom(before *stateFile, updates ...interactionRow) error {
	return s.installFromLocked(before, s.writeLockedFrom, updates)
}

// Evidence and control use the same predecessor, generation and failure
// boundary. Never flush buffered telemetry in a separate transaction ahead
// of a receipt, or the receipt could roll it back to the wrong generation.
func (s *stateStore) installFromLocked(before *stateFile, write func(*stateFile, ...interactionRow) error, updates []interactionRow) error {
	// An immediate business/scoped write also commits any deferred runtime
	// batch. Its RAM predecessor already contains that batch, whereas SQLite
	// (and the history delta) still starts at the original durable baseline.
	// Keep the caller's predecessor for rollback in commitMutationLocked, but
	// derive the successful write from the batch's persisted predecessor.
	if before != nil && s.runtimeSavePending {
		if s.runtimeSaveBaseline == nil {
			return errMissingRuntimeSaveBaseline
		}
		before = s.runtimeSaveBaseline
	}
	err := write(before, updates...)
	if err != nil && !persistenceWasInstalled(err) {
		return err
	}
	s.markSaveInstalledLocked()
	return err
}

func (s *stateStore) markSaveInstalledLocked() {
	s.lastRuntimeSaveAt = time.Now()
	s.runtimeSavePending = false
	s.runtimeSaveBaseline = nil
	s.runtimeSaveBaselineSharedBusiness = false
	if s.runtimeSaveTimer != nil {
		s.runtimeSaveTimer.Stop()
		s.runtimeSaveTimer = nil
	}
}

func ensureStateMaps(state *stateFile) {
	if state.Profiles == nil {
		state.Profiles = make(map[string]storedProfile)
	}
	if state.RuntimePolicy == nil {
		state.RuntimePolicy = make(map[string]model.RuntimePolicy)
	}
	if state.RoutingPolicy == nil {
		state.RoutingPolicy = make(map[string]model.RoutingPolicyBundle)
	}
	if state.RuleOverlays == nil {
		state.RuleOverlays = make(map[string][]model.RuleOverlay)
	}
	if state.AppVpnScopes == nil {
		state.AppVpnScopes = make(map[string]model.AppVpnScope)
	}
	if state.DecisionCache == nil {
		state.DecisionCache = make(map[string][]model.DecisionCache)
	}
	if state.Observations == nil {
		state.Observations = make(map[string][]model.RuntimeObservation)
	}
	if state.MetricSamples == nil {
		state.MetricSamples = make(map[string][]model.MetricSample)
	}
	if state.MetricSampleRetentionSaturated == nil {
		state.MetricSampleRetentionSaturated = make(map[string]bool)
	}
	if state.RuntimeChanges == nil {
		state.RuntimeChanges = make(map[string][]model.RuntimeChange)
	}
	if state.RuntimeChangeRetentionSaturated == nil {
		state.RuntimeChangeRetentionSaturated = make(map[string]bool)
	}
	if state.RuntimeChangeSequence == nil {
		state.RuntimeChangeSequence = make(map[string]uint64)
	}
	if state.MutationJournal == nil {
		state.MutationJournal = make(map[string]storedMutationRecord)
	}
}

func defaultRuntimePolicy(profileID string, paths []model.PathRef) model.RuntimePolicy {
	if len(paths) == 0 {
		paths = []model.PathRef{{Type: "direct"}}
	}
	return model.RuntimePolicy{
		ProfileID:        profileID,
		Enabled:          true,
		CandidatePaths:   model.DefaultPolicyPaths(paths),
		Strategy:         defaultStrategy,
		LogLevel:         defaultRuntimeLogLevel,
		CacheTTLSeconds:  defaultCacheTTLSeconds,
		SuspectThreshold: 2,
		ProbeTimeoutMS:   defaultProbeTimeoutMS,
		ProbeExpected:    "auto",
		BandwidthBytes:   512 * 1024,
	}
}

func availablePaths(profile *model.Profile) []model.PathRef {
	return policycatalog.AvailablePaths(profile)
}

func normalizeRuntimePolicy(policy model.RuntimePolicy, profileID string, paths []model.PathRef) model.RuntimePolicy {
	paths = normalizedAvailablePaths(paths)
	if profileID != "" {
		policy.ProfileID = profileID
	}
	policy.Strategy = normalizeRuntimeStrategy(policy.Strategy)
	policy.LogLevel = normalizeRuntimeLogLevel(policy.LogLevel)
	if policy.CacheTTLSeconds <= 0 {
		policy.CacheTTLSeconds = defaultCacheTTLSeconds
	}
	if policy.ProbeTimeoutMS <= 0 {
		policy.ProbeTimeoutMS = defaultProbeTimeoutMS
	}
	policy.ProbeExpected = strings.TrimSpace(policy.ProbeExpected)
	if policy.ProbeExpected == "" {
		policy.ProbeExpected = "auto"
	}
	if policy.SuspectThreshold <= 0 {
		policy.SuspectThreshold = 2
	}
	if policy.BandwidthBytes <= 0 {
		policy.BandwidthBytes = 512 * 1024
	}
	candidates := normalizePathRefs(policy.CandidatePaths, knownPathMap(paths))
	if len(candidates) > 0 {
		policy.CandidatePaths = candidates
	} else {
		policy.CandidatePaths = model.DefaultPolicyPaths(paths)
	}
	return policy
}

func normalizeRuntimeLogLevel(level string) string {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return "debug"
	case "info":
		return "info"
	case "error":
		return "error"
	default:
		return defaultRuntimeLogLevel
	}
}

func normalizeRuntimeStrategy(strategy string) string {
	switch strings.ToLower(strings.TrimSpace(strategy)) {
	case "balanced", "manual_order", "latency_first", "bandwidth_first", "sticky":
		return strings.ToLower(strings.TrimSpace(strategy))
	default:
		return defaultStrategy
	}
}

func normalizeRuleFieldsAt(
	rule model.RuleOverlay,
	profileID string,
	paths []model.PathRef,
	touchUpdatedAt bool,
	nowUnixSeconds int64,
) model.RuleOverlay {
	if rule.ID == "" {
		rule.ID = "rule_" + shortHash([]byte(strings.Join([]string{
			profileID,
			rule.Kind,
			rule.Value,
			fmt.Sprint(nowUnixSeconds),
		}, "|")))
	}
	if profileID != "" {
		rule.ProfileID = profileID
	}
	rule.Kind = strings.ToUpper(strings.TrimSpace(rule.Kind))
	rule.Value = strings.TrimSpace(rule.Value)
	rule.Strategy = normalizeRuntimeStrategy(rule.Strategy)
	if rule.CacheTTLSeconds <= 0 {
		rule.CacheTTLSeconds = defaultCacheTTLSeconds
	}
	paths = normalizedAvailablePaths(paths)
	knownPaths := knownPathMap(paths)
	rule.CandidatePaths = normalizePathRefs(rule.CandidatePaths, knownPaths)
	if rule.FixedPath != nil {
		if fixed, ok := normalizeKnownPath(*rule.FixedPath, knownPaths); ok {
			rule.FixedPath = &fixed
		} else {
			rule.FixedPath = nil
		}
	}
	if rule.CreatedAt == 0 {
		rule.CreatedAt = nowUnixSeconds
	}
	if touchUpdatedAt || rule.UpdatedAt == 0 {
		rule.UpdatedAt = nowUnixSeconds
	}
	return rule
}

func normalizeCacheAt(cache model.DecisionCache, profileID string, ttlSeconds int64, nowUnixSeconds int64) model.DecisionCache {
	if profileID != "" {
		cache.ProfileID = profileID
	}
	cache.MatchKind = strings.ToUpper(strings.TrimSpace(cache.MatchKind))
	cache.MatchValue = strings.TrimSpace(cache.MatchValue)
	if cache.ID == "" {
		cache.ID = cacheID(cache.ProfileID, cache.MatchKind, cache.MatchValue)
	}
	if cache.Source == "" {
		cache.Source = "runtime"
	}
	if cache.CreatedAt == 0 {
		cache.CreatedAt = nowUnixSeconds
	}
	cache.UpdatedAt = nowUnixSeconds
	if cache.ExpiresAt == 0 && ttlSeconds > 0 {
		cache.ExpiresAt = nowUnixSeconds + ttlSeconds
	}
	return cache
}

func cacheID(profileID string, kind string, value string) string {
	return "cache_" + shortHash([]byte(profileID+"|"+strings.ToUpper(kind)+"|"+value))
}

func pathKey(path model.PathRef) string {
	return strings.ToLower(strings.TrimSpace(path.Type)) + ":" + strings.TrimSpace(path.Name)
}

func pathLabel(path model.PathRef) string {
	if strings.EqualFold(path.Type, "direct") {
		return "direct"
	}
	return strings.TrimSpace(path.Name)
}

func shortHash(input []byte) string {
	sum := sha256.Sum256(input)
	return hex.EncodeToString(sum[:])[:16]
}

func sortCaches(caches []model.DecisionCache) {
	sort.SliceStable(caches, func(i, j int) bool {
		if caches[i].MatchKind != caches[j].MatchKind {
			return caches[i].MatchKind < caches[j].MatchKind
		}
		return caches[i].MatchValue < caches[j].MatchValue
	})
}
