package appservice

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/seanbao/netpilot/internal/model"
)

const (
	productionScaleProfileContentBytes       = 60 * 1024
	productionScaleJournalPayloadTargetBytes = 15 * 1024
	productionScaleJournalPathNamePadding    = 6
)

type productionScaleState struct {
	state                      stateFile
	version                    model.StateVersion
	runtimeHistoryReference    runtimeHistoryReference
	activeProfileID            string
	journalBytes               int
	snapshotBytes              int
	coreBusinessBytes          int
	runtimeHistoryLogicalBytes int
	profileContentLogicalBytes int
	profileContentUniqueBytes  int
}

// productionScaleStateFixture is deliberately deterministic and exercises the
// dimensions whose production admission paths are bounded: 256 profiles, a
// 4096-entry journal close to its 64 MiB byte budget, and the full retained
// runtime histories for the active profile. Strings are realistic bounded
// values rather than incompressible random blobs, so benchmark deltas reflect
// data-structure and persistence changes rather than fixture churn.
func productionScaleStateFixture() productionScaleState {
	state := emptyState()
	version := model.StateVersion{
		Lineage:    statePersistenceTestLineage,
		Generation: uint64(defaultMutationJournalEntries*2 + 1),
	}
	profileContent := fixedSizeText(
		"mixed-port: 7890\nproxies: []\nproxy-groups: []\nrules: []\n# production-scale-profile\n",
		productionScaleProfileContentBytes,
	)
	for profileIndex := 0; profileIndex < maxProfiles; profileIndex++ {
		profileID := fmt.Sprintf("profile-%03d", profileIndex)
		profile := &model.Profile{
			ID:         profileID,
			SourceName: profileID + ".yaml",
			SourceType: "clash",
			Engine:     "mihomo",
			ImportedAt: 1_700_000_000 + int64(profileIndex),
			ConfigHash: fmt.Sprintf("%064x", profileIndex+1),
			Nodes: []model.Node{{
				ID:          profileID + "-direct",
				Source:      "fixture",
				Engine:      "mihomo",
				Type:        "direct",
				DisplayName: "DIRECT",
				Tags:        []string{"benchmark", "production-scale"},
				Attributes:  map[string]string{"region": "test", "tier": "stable"},
			}},
			ProxyGroups: []model.ProxyGroup{{Name: "AUTO", Type: "url-test", Proxies: []string{"DIRECT"}}},
			Rules:       []model.RouteRule{{Raw: "MATCH,DIRECT", Kind: "MATCH", Target: "DIRECT"}},
		}
		applyProfileContentMetadata(profile, profileContent)
		state.Profiles[profileID] = storedProfile{
			Profile:    profile,
			ContentRef: profileContentDescriptor(profileContent),
			Content:    profileContent,
			UpdatedAt:  1_700_000_000 + int64(profileIndex),
		}
		state.RuntimePolicy[profileID] = defaultRuntimePolicy(profileID, []model.PathRef{{Type: "direct"}})
	}

	activeProfileID := fmt.Sprintf("profile-%03d", maxProfiles-1)
	state.LastProfileID = activeProfileID
	populateProductionScaleRuntimeState(&state, activeProfileID, version)
	populateProductionScaleMutationJournal(&state)

	if err := validateRuntimeEvidenceState(&state, version); err != nil {
		panic(fmt.Sprintf("validate production-scale runtime evidence: %v", err))
	}
	if err := validateRuntimePaginationState(&state); err != nil {
		panic(fmt.Sprintf("validate production-scale runtime pagination: %v", err))
	}
	if err := validateProfileSourceNameAuthorityState(&state); err != nil {
		panic(fmt.Sprintf("validate production-scale profile authority: %v", err))
	}
	normalized, err := validateAndNormalizeMutationJournal(&state)
	if err != nil {
		panic(fmt.Sprintf("validate production-scale mutation journal: %v", err))
	}
	if normalized {
		panic("production-scale mutation journal was not canonical")
	}
	reference := runtimeHistoryReference{
		SchemaVersion: runtimeHistoryStorageSchema,
		DatabaseID:    "runtime_history_22222222222222222222222222222222",
	}
	state.RuntimeHistoryRef = reference
	encoded := productionScaleStateSnapshot(state, version, reference)
	coreBusiness, err := encodeCoreBusinessState(state)
	if err != nil {
		panic(fmt.Sprintf("marshal production-scale Core business fixture: %v", err))
	}
	historyEncoded, err := json.Marshal(runtimeHistoryFromState(state).Profiles)
	if err != nil {
		panic(fmt.Sprintf("marshal production-scale runtime history fixture: %v", err))
	}
	return productionScaleState{
		state:                      state,
		version:                    version,
		runtimeHistoryReference:    reference,
		activeProfileID:            activeProfileID,
		journalBytes:               journalBytes(state.MutationJournal),
		snapshotBytes:              len(encoded),
		coreBusinessBytes:          len(coreBusiness),
		runtimeHistoryLogicalBytes: len(historyEncoded),
		profileContentLogicalBytes: len([]byte(profileContent)) * maxProfiles,
		profileContentUniqueBytes:  len([]byte(profileContent)),
	}
}

func productionScaleStateSnapshot(
	state stateFile,
	version model.StateVersion,
	reference runtimeHistoryReference,
) []byte {
	encoded, err := json.Marshal(struct {
		SchemaVersion  int                     `json:"schema_version"`
		Lineage        string                  `json:"lineage"`
		Generation     uint64                  `json:"generation"`
		RuntimeHistory runtimeHistoryReference `json:"runtime_history"`
		State          businessStateFile       `json:"state"`
	}{
		SchemaVersion:  currentStateSchema,
		Lineage:        version.Lineage,
		Generation:     version.Generation,
		RuntimeHistory: reference,
		State:          businessStateFromState(state),
	})
	if err != nil {
		panic(fmt.Sprintf("marshal production-scale state fixture: %v", err))
	}
	return append(encoded, '\n')
}

func populateProductionScaleRuntimeState(
	state *stateFile,
	profileID string,
	version model.StateVersion,
) {
	active := state.Profiles[profileID]
	paths := make([]model.PathRef, 0, maxRuntimeCommandPaths)
	paths = append(paths, model.PathRef{Type: "direct"})
	for index := 1; index < maxRuntimeCommandPaths; index++ {
		name := fmt.Sprintf("NODE-%03d", index)
		active.Profile.Nodes = append(active.Profile.Nodes, model.Node{
			ID:           fmt.Sprintf("node-%03d", index),
			Source:       "fixture",
			Engine:       "mihomo",
			Type:         "ss",
			DisplayName:  name,
			Tags:         []string{"benchmark"},
			EndpointHash: fmt.Sprintf("%064x", index),
		})
		paths = append(paths, model.PathRef{Type: "node", Name: name})
	}
	state.Profiles[profileID] = active
	policy := defaultRuntimePolicy(profileID, paths)
	policy.LogLevel = "debug"
	state.RuntimePolicy[profileID] = policy

	overlays := make([]model.RuleOverlay, maxRuntimeCommandPaths)
	for index := range overlays {
		path := paths[index%len(paths)]
		overlays[index] = model.RuleOverlay{
			ID:              fmt.Sprintf("overlay-%03d", index),
			ProfileID:       profileID,
			Name:            fmt.Sprintf("Production overlay %03d", index),
			Enabled:         true,
			Kind:            "DOMAIN-SUFFIX",
			Value:           fmt.Sprintf("service-%03d.example", index),
			CandidatePaths:  []model.PathRef{path},
			Strategy:        "balanced",
			CacheTTLSeconds: defaultCacheTTLSeconds,
			CreatedAt:       1_700_000_000 + int64(index),
			UpdatedAt:       1_700_000_000 + int64(index),
		}
	}
	state.RuleOverlays[profileID] = overlays

	caches := make([]model.DecisionCache, maxMetricSamples)
	metrics := make([]model.MetricSample, maxMetricSamples)
	for index := 0; index < maxMetricSamples; index++ {
		matchValue := fmt.Sprintf("runtime-%04d.example", index)
		path := paths[index%len(paths)]
		metrics[index] = model.MetricSample{
			ID:            fmt.Sprintf("metric-%04d", index),
			ProfileID:     profileID,
			MatchKind:     "DOMAIN",
			MatchValue:    matchValue,
			Path:          path,
			Success:       index%5 != 0,
			LatencyMS:     int64(10 + index%250),
			ThroughputBPS: int64(1_000_000 + index*1_000),
			TransferBytes: int64(4_096 + index),
			FailureReason: fixedSizeText("bounded runtime metric reason ", 96),
			RecordedAt:    1_700_000_000 + int64(index),
			Provenance: runtimeEvidenceProvenanceForVersionTest(
				profileID,
				version,
				model.RuntimeEvidenceProducerConnectionMonitor,
			),
		}
		caches[index] = model.DecisionCache{
			ID:            fmt.Sprintf("cache-%04d", index),
			ProfileID:     profileID,
			MatchKind:     "DOMAIN",
			MatchValue:    matchValue,
			SelectedPath:  path,
			Strategy:      "balanced",
			Reason:        fixedSizeText("bounded decision evidence ", 128),
			Confidence:    0.95,
			LatencyMS:     metrics[index].LatencyMS,
			ThroughputBPS: metrics[index].ThroughputBPS,
			SuccessRate:   0.99,
			Source:        "runtime_learning",
			SampleCount:   20,
			LastSampleAt:  metrics[index].RecordedAt,
			CreatedAt:     metrics[index].RecordedAt,
			UpdatedAt:     metrics[index].RecordedAt,
			ExpiresAt:     metrics[index].RecordedAt + defaultCacheTTLSeconds,
		}
	}
	state.DecisionCache[profileID] = caches
	state.MetricSamples[profileID] = metrics

	observations := make([]model.RuntimeObservation, maxObservations)
	for index := range observations {
		observations[index] = model.RuntimeObservation{
			ID:            fmt.Sprintf("observation-%04d", index),
			ProfileID:     profileID,
			State:         "closed",
			Host:          fmt.Sprintf("runtime-%04d.example", index),
			Destination:   fmt.Sprintf("203.0.113.%d:443", index%250+1),
			Rule:          "DOMAIN",
			Outbound:      paths[index%len(paths)].Name,
			OutboundType:  paths[index%len(paths)].Type,
			Chain:         []string{"inbound", "router", "outbound"},
			UploadBytes:   int64(4_096 + index),
			DownloadBytes: int64(16_384 + index),
			CreatedAt:     1_700_000_000 + int64(index),
			ObservedAt:    1_700_000_001 + int64(index),
			ClosedAt:      1_700_000_002 + int64(index),
			Suspect:       index%7 == 0,
			Reason:        fixedSizeText("bounded runtime observation reason ", 128),
			Provenance: runtimeEvidenceProvenanceForVersionTest(
				profileID,
				version,
				model.RuntimeEvidenceProducerConnectionMonitor,
			),
		}
	}
	state.Observations[profileID] = observations

	changes := make([]model.RuntimeChange, maxRuntimeChanges)
	for index := range changes {
		previous := caches[index%len(caches)]
		changes[index] = model.RuntimeChange{
			ID:                    fmt.Sprintf("change-%03d", index),
			ProfileID:             profileID,
			Kind:                  "runtime_diagnostics",
			Action:                "update",
			TargetID:              previous.ID,
			MatchKind:             previous.MatchKind,
			MatchValue:            previous.MatchValue,
			SelectedPath:          previous.SelectedPath.Name,
			Summary:               fixedSizeText("bounded runtime change summary ", 128),
			RollbackAction:        "restore_decision_cache",
			PreviousDecisionCache: &previous,
			PreviousMetricSamples: []model.MetricSample{metrics[index%len(metrics)]},
			CreatedAt:             1_700_000_000 + int64(index),
		}
	}
	state.RuntimeChanges[profileID] = changes
	state.MetricSampleRetentionSaturated[profileID] = true
	state.RuntimeChangeRetentionSaturated[profileID] = true
	state.RuntimeChangeSequence[profileID] = uint64(len(changes))
}

func populateProductionScaleMutationJournal(state *stateFile) {
	enabled := true
	paths := make([]runtimeMutationPath, maxRuntimeCommandPaths)
	paths[0] = runtimeMutationPath{Type: "PATH_TYPE_DIRECT"}
	for index := 1; index < len(paths); index++ {
		paths[index] = runtimeMutationPath{
			Name: fmt.Sprintf(
				"journal-node-%03d-%s",
				index,
				strings.Repeat("x", productionScaleJournalPathNamePadding),
			),
			Type: "PATH_TYPE_NODE",
		}
	}
	raw, err := json.Marshal(upsertRuntimePolicyMutationPayload{
		Policy: &runtimePolicyMutationCommand{
			BandwidthBytes:   maxRuntimeBandwidthBytes,
			CacheTTLSeconds:  maxRuntimeCacheTTLSeconds,
			CandidatePaths:   paths,
			Enabled:          &enabled,
			LogLevel:         "RUNTIME_LOG_LEVEL_DEBUG",
			ProbeExpected:    "204",
			ProbeTimeoutMS:   maxRuntimeProbeTimeoutMS,
			Strategy:         "RUNTIME_STRATEGY_BALANCED",
			SuspectThreshold: maxRuntimeSuspectThreshold,
		},
		ProfileID: "profile-255",
	})
	if err != nil {
		panic(fmt.Sprintf("marshal production-scale runtime mutation payload: %v", err))
	}
	payload, _, err := canonicalCoreMutationPayload(CoreMutationUpsertRuntimePolicy, raw)
	if err != nil {
		panic(fmt.Sprintf("canonicalize production-scale runtime mutation payload: %v", err))
	}
	if len(payload) < productionScaleJournalPayloadTargetBytes-maxRuntimeCommandPaths ||
		len(payload) > productionScaleJournalPayloadTargetBytes+maxRuntimeCommandPaths {
		panic(fmt.Sprintf(
			"production-scale journal payload bytes = %d, want near %d",
			len(payload),
			productionScaleJournalPayloadTargetBytes,
		))
	}
	digest := sha256.Sum256(payload)
	payloadSHA := hex.EncodeToString(digest[:])
	for index := 0; index < defaultMutationJournalEntries; index++ {
		createdUnixMS := int64(1_700_000_000_000) + int64(index)
		expiresUnixMS := createdUnixMS + 24*60*60*1000
		logicalID := fmt.Sprintf("m1:%d:%d:%032x", createdUnixMS, expiresUnixMS, index+1)
		reservationVersion := model.StateVersion{
			Lineage:    statePersistenceTestLineage,
			Generation: uint64(index*2 + 1),
		}
		terminalVersion := model.StateVersion{
			Lineage:    statePersistenceTestLineage,
			Generation: uint64(index*2 + 2),
		}
		state.MutationJournal[logicalID] = storedMutationRecord{
			Operation:          CoreMutationUpsertRuntimePolicy,
			Fingerprint:        "sha256:" + payloadSHA,
			PayloadSHA256:      payloadSHA,
			Payload:            payload,
			State:              MutationStateCommitted,
			CreatedUnixMS:      createdUnixMS,
			ExpiresUnixMS:      expiresUnixMS,
			DedupeUntilUnixMS:  dedupeUntil(createdUnixMS),
			ReservationVersion: reservationVersion,
			TerminalVersion:    terminalVersion,
			CompletedUnixMS:    createdUnixMS + 1,
			Result:             json.RawMessage(`{"profile_id":"profile-255"}`),
			ResultSHA256:       sha256Hex([]byte(`{"profile_id":"profile-255"}`)),
		}
	}
	state.MutationJournalGeneration = uint64(defaultMutationJournalEntries*2 + 1)
}

func fixedSizeText(prefix string, size int) string {
	if size <= len(prefix) {
		return prefix[:size]
	}
	return prefix + strings.Repeat("x", size-len(prefix))
}

func assertProductionScaleFixture(b *testing.B, fixture productionScaleState) {
	b.Helper()
	if got := len(fixture.state.Profiles); got != maxProfiles {
		b.Fatalf("fixture profiles = %d, want %d", got, maxProfiles)
	}
	if got := len(fixture.state.MutationJournal); got != defaultMutationJournalEntries {
		b.Fatalf("fixture journal entries = %d, want %d", got, defaultMutationJournalEntries)
	}
	if fixture.journalBytes < defaultMutationJournalBytes*9/10 || fixture.journalBytes > defaultMutationJournalBytes {
		b.Fatalf("fixture journal bytes = %d, want 90-100%% of %d", fixture.journalBytes, defaultMutationJournalBytes)
	}
	if fixture.snapshotBytes > maxStateSnapshotBytes {
		b.Fatalf("fixture snapshot bytes = %d, limit %d", fixture.snapshotBytes, maxStateSnapshotBytes)
	}
	if fixture.coreBusinessBytes <= 0 || fixture.coreBusinessBytes > maxCoreBusinessStatePayloadBytes {
		b.Fatalf(
			"fixture Core business bytes = %d, limit %d",
			fixture.coreBusinessBytes,
			maxCoreBusinessStatePayloadBytes,
		)
	}
	if fixture.runtimeHistoryLogicalBytes <= 0 ||
		fixture.runtimeHistoryLogicalBytes > maxRuntimeHistoryDatabaseBytes {
		b.Fatalf(
			"fixture runtime history logical bytes = %d, database limit %d",
			fixture.runtimeHistoryLogicalBytes,
			maxRuntimeHistoryDatabaseBytes,
		)
	}
	if fixture.profileContentLogicalBytes != productionScaleProfileContentBytes*maxProfiles ||
		fixture.profileContentUniqueBytes != productionScaleProfileContentBytes {
		b.Fatalf(
			"fixture profile content bytes = logical %d unique %d",
			fixture.profileContentLogicalBytes,
			fixture.profileContentUniqueBytes,
		)
	}
	profileID := fixture.activeProfileID
	if len(fixture.state.Observations[profileID]) != maxObservations ||
		len(fixture.state.MetricSamples[profileID]) != maxMetricSamples ||
		len(fixture.state.RuntimeChanges[profileID]) != maxRuntimeChanges {
		b.Fatalf("fixture runtime dimensions are incomplete")
	}
}

func reportProductionScaleFixture(b *testing.B, fixture productionScaleState) {
	b.ReportMetric(float64(fixture.snapshotBytes), "snapshot_B")
	b.ReportMetric(float64(fixture.coreBusinessBytes), "core_business_B")
	b.ReportMetric(float64(fixture.journalBytes), "journal_B")
	b.ReportMetric(float64(fixture.runtimeHistoryLogicalBytes), "runtime_history_logical_B")
	b.ReportMetric(float64(fixture.profileContentLogicalBytes), "profile_content_logical_B")
	b.ReportMetric(float64(fixture.profileContentUniqueBytes), "profile_content_unique_B")
	b.ReportMetric(float64(fixture.snapshotBytes)*100/float64(maxStateSnapshotBytes), "capacity_pct")
	b.ReportMetric(
		float64(fixture.coreBusinessBytes)*100/float64(maxCoreBusinessStatePayloadBytes),
		"core_business_capacity_pct",
	)
}

func BenchmarkCloneProductionScaleState(b *testing.B) {
	fixture := productionScaleStateFixture()
	assertProductionScaleFixture(b, fixture)
	b.ReportAllocs()
	b.SetBytes(int64(fixture.snapshotBytes))
	b.ResetTimer()
	for range b.N {
		clone := cloneStateFile(fixture.state)
		runtime.KeepAlive(clone)
	}
	reportProductionScaleFixture(b, fixture)
}

func BenchmarkMarshalProductionScaleStateSnapshot(b *testing.B) {
	fixture := productionScaleStateFixture()
	assertProductionScaleFixture(b, fixture)
	envelope := struct {
		SchemaVersion  int                     `json:"schema_version"`
		Lineage        string                  `json:"lineage"`
		Generation     uint64                  `json:"generation"`
		RuntimeHistory runtimeHistoryReference `json:"runtime_history"`
		State          businessStateFile       `json:"state"`
	}{
		SchemaVersion:  currentStateSchema,
		Lineage:        fixture.version.Lineage,
		Generation:     fixture.version.Generation,
		RuntimeHistory: fixture.runtimeHistoryReference,
		State:          businessStateFromState(fixture.state),
	}
	b.ReportAllocs()
	b.SetBytes(int64(fixture.snapshotBytes))
	b.ResetTimer()
	for range b.N {
		encoded, err := json.Marshal(envelope)
		if err != nil {
			b.Fatal(err)
		}
		runtime.KeepAlive(encoded)
	}
	reportProductionScaleFixture(b, fixture)
}

type benchmarkSnapshotBackend struct{}

func (benchmarkSnapshotBackend) ReadCurrent() ([]byte, error)  { panic("benchmark does not load") }
func (benchmarkSnapshotBackend) ReadPrevious() ([]byte, error) { panic("benchmark does not load") }
func (benchmarkSnapshotBackend) Commit(current, previous []byte) error {
	runtime.KeepAlive(current)
	runtime.KeepAlive(previous)
	return nil
}

func BenchmarkPersistProductionScaleStateSnapshot(b *testing.B) {
	fixture := productionScaleStateFixture()
	assertProductionScaleFixture(b, fixture)
	history := newMemoryRuntimeHistoryStore()
	if err := history.Initialize(
		fixture.runtimeHistoryReference,
		runtimeHistoryFromState(fixture.state),
		fixture.version,
	); err != nil {
		b.Fatal(err)
	}
	store := &stateStore{
		backend:           benchmarkSnapshotBackend{},
		runtimeHistory:    history,
		runtimeHistoryRef: fixture.runtimeHistoryReference,
		state:             fixture.state,
		version:           fixture.version,
		businessVersion:   fixture.version,
		committedSnapshot: productionScaleStateSnapshot(
			fixture.state,
			fixture.version,
			fixture.runtimeHistoryReference,
		),
		profileContentBlobs: newMemoryProfileContentBlobStore(),
	}
	b.ReportAllocs()
	b.SetBytes(int64(fixture.snapshotBytes))
	b.ResetTimer()
	for range b.N {
		if err := store.writeLocked(); err != nil {
			b.Fatal(err)
		}
	}
	reportProductionScaleFixture(b, fixture)
}

func BenchmarkPersistProductionScaleCoreBusinessDelta(b *testing.B) {
	fixture := productionScaleStateFixture()
	assertProductionScaleFixture(b, fixture)
	_, history, core := initializeProductionScaleCoreBenchmark(b, fixture)
	before := fixture.state
	after := fixture.state
	after.LastProfileID = fmt.Sprintf("profile-%03d", maxProfiles-2)
	version := fixture.version
	b.ReportAllocs()
	b.SetBytes(int64(fixture.coreBusinessBytes))
	b.ResetTimer()
	for range b.N {
		target := version
		target.Generation++
		if err := core.Commit(
			fixture.runtimeHistoryReference,
			before,
			after,
			version,
			target,
		); err != nil {
			b.Fatal(err)
		}
		before, after = after, before
		version = target
	}
	b.StopTimer()
	reportProductionScaleCoreDatabase(b, fixture, history)
}

func BenchmarkPersistProductionScaleCoreJournalDelta(b *testing.B) {
	fixture := productionScaleStateFixture()
	assertProductionScaleFixture(b, fixture)
	_, history, core := initializeProductionScaleCoreBenchmark(b, fixture)
	version := fixture.version
	checkpointed := fixture.state
	checkpointed.LastProfileID = fmt.Sprintf("profile-%03d", maxProfiles-2)
	checkpointVersion := version
	checkpointVersion.Generation++
	if err := core.Commit(
		fixture.runtimeHistoryReference,
		fixture.state,
		checkpointed,
		version,
		checkpointVersion,
	); err != nil {
		b.Fatal(err)
	}
	version = checkpointVersion
	logicalIDs := sortedCoreMutationIDs(checkpointed.MutationJournal)
	if len(logicalIDs) == 0 {
		b.Fatal("production fixture has no mutation receipt")
	}
	logicalID := logicalIDs[0]
	states := [2]stateFile{checkpointed, checkpointed}
	for index := range states {
		states[index].MutationJournal = shallowCloneMutationJournalForBenchmark(
			checkpointed.MutationJournal,
		)
	}
	before := &checkpointed
	afterIndex := 0
	b.ReportAllocs()
	b.SetBytes(int64(len(checkpointed.MutationJournal[logicalID].Payload)))
	b.ResetTimer()
	for index := range b.N {
		after := &states[afterIndex]
		after.MutationJournalGeneration = before.MutationJournalGeneration + 1
		record := after.MutationJournal[logicalID]
		record.CompletedUnixMS = checkpointed.MutationJournal[logicalID].CompletedUnixMS + int64(index%2) + 1
		after.MutationJournal[logicalID] = record
		target := version
		target.Generation++
		if err := core.Commit(
			fixture.runtimeHistoryReference,
			*before,
			*after,
			version,
			target,
		); err != nil {
			b.Fatal(err)
		}
		before = after
		afterIndex = 1 - afterIndex
		version = target
	}
	b.StopTimer()
	reportProductionScaleCoreDatabase(b, fixture, history)
	b.ReportMetric(float64(len(checkpointed.MutationJournal[logicalID].Payload)), "changed_receipt_B")
}

func BenchmarkPersistProductionScaleCoreRuntimeDelta(b *testing.B) {
	fixture := productionScaleStateFixture()
	assertProductionScaleFixture(b, fixture)
	_, history, core := initializeProductionScaleCoreBenchmark(b, fixture)
	states := [2]stateFile{fixture.state, fixture.state}
	for index := range states {
		states[index].Observations = cloneObservationsForBenchmark(fixture.state.Observations)
	}
	before := &fixture.state
	afterIndex := 0
	version := fixture.version
	b.ReportAllocs()
	b.SetBytes(int64(fixture.runtimeHistoryLogicalBytes))
	b.ResetTimer()
	for index := range b.N {
		after := &states[afterIndex]
		beforeObservations := before.Observations[fixture.activeProfileID]
		afterObservations := after.Observations[fixture.activeProfileID]
		copy(afterObservations, beforeObservations[1:])
		next := beforeObservations[len(beforeObservations)-1]
		next.ID = fmt.Sprintf("core-benchmark-observation-%012d", index)
		next.CreatedAt += int64(index) + 1
		next.ObservedAt += int64(index) + 1
		next.ClosedAt += int64(index) + 1
		afterObservations[len(afterObservations)-1] = next
		after.Observations[fixture.activeProfileID] = afterObservations
		target := version
		target.Generation++
		if err := core.Commit(
			fixture.runtimeHistoryReference,
			*before,
			*after,
			version,
			target,
		); err != nil {
			b.Fatal(err)
		}
		before = after
		afterIndex = 1 - afterIndex
		version = target
	}
	b.StopTimer()
	reportProductionScaleCoreDatabase(b, fixture, history)
}

func initializeProductionScaleCoreBenchmark(
	b *testing.B,
	fixture productionScaleState,
) (string, *sqliteRuntimeHistoryStore, *sqliteCoreStateStore) {
	b.Helper()
	directory := b.TempDir()
	history, err := newSQLiteRuntimeHistoryStore(directory)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = history.Close() })
	core := newSQLiteCoreStateStore(history)
	if err := core.Initialize(&fixture.state, fixture.version); err != nil {
		b.Fatal(err)
	}
	return directory, history, core
}

func shallowCloneMutationJournalForBenchmark(
	source map[string]storedMutationRecord,
) map[string]storedMutationRecord {
	clone := make(map[string]storedMutationRecord, len(source))
	for logicalID, record := range source {
		clone[logicalID] = record
	}
	return clone
}

func cloneObservationsForBenchmark(
	source map[string][]model.RuntimeObservation,
) map[string][]model.RuntimeObservation {
	clone := make(map[string][]model.RuntimeObservation, len(source))
	for profileID, observations := range source {
		clone[profileID] = append([]model.RuntimeObservation(nil), observations...)
	}
	return clone
}

func reportProductionScaleCoreDatabase(
	b *testing.B,
	fixture productionScaleState,
	history *sqliteRuntimeHistoryStore,
) {
	b.Helper()
	info, err := os.Stat(history.path)
	if err != nil {
		b.Fatal(err)
	}
	if info.Size() > maxCoreStateDatabaseBytes {
		b.Fatalf("Core SQLite bytes = %d, limit %d", info.Size(), maxCoreStateDatabaseBytes)
	}
	reportProductionScaleFixture(b, fixture)
	b.ReportMetric(float64(info.Size()), "core_sqlite_B")
	b.ReportMetric(float64(info.Size())*100/float64(maxCoreStateDatabaseBytes), "core_sqlite_capacity_pct")
}

func BenchmarkPersistProductionScaleRuntimeHistoryDelta(b *testing.B) {
	fixture := productionScaleStateFixture()
	assertProductionScaleFixture(b, fixture)
	history, err := newSQLiteRuntimeHistoryStore(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = history.Close() })
	if err := history.Initialize(
		fixture.runtimeHistoryReference,
		runtimeHistoryFromState(fixture.state),
		fixture.version,
	); err != nil {
		b.Fatal(err)
	}
	profile := runtimeHistoryProfileFromState(fixture.state, fixture.activeProfileID)
	version := fixture.version
	b.ReportAllocs()
	b.SetBytes(int64(fixture.runtimeHistoryLogicalBytes))
	b.ResetTimer()
	for index := range b.N {
		next := profile.Observations[len(profile.Observations)-1]
		next.ID = fmt.Sprintf("benchmark-observation-%012d", index)
		next.CreatedAt++
		next.ObservedAt++
		next.ClosedAt++
		profile.Observations = append(profile.Observations[1:], next)
		version.Generation++
		if err := history.Commit(
			fixture.runtimeHistoryReference,
			runtimeHistoryDelta{
				Profiles: map[string]*runtimeHistoryProfile{
					fixture.activeProfileID: &profile,
				},
				ChangedFields: map[string]runtimeHistoryProfileFields{
					fixture.activeProfileID: runtimeHistoryObservationsChanged,
				},
			},
			version,
		); err != nil {
			b.Fatal(err)
		}
	}
	b.StopTimer()
	historyInfo, err := os.Stat(history.path)
	if err != nil {
		b.Fatal(err)
	}
	reportProductionScaleFixture(b, fixture)
	b.ReportMetric(float64(historyInfo.Size()), "runtime_history_sqlite_B")
}

func BenchmarkReopenProductionScaleStateSnapshot(b *testing.B) {
	fixture := productionScaleStateFixture()
	assertProductionScaleFixture(b, fixture)
	encoded := productionScaleStateSnapshot(
		fixture.state,
		fixture.version,
		fixture.runtimeHistoryReference,
	)
	if len(encoded) != fixture.snapshotBytes {
		b.Fatalf("encoded fixture bytes = %d, want %d", len(encoded), fixture.snapshotBytes)
	}
	blobs := newMemoryProfileContentBlobStore()
	for _, stored := range fixture.state.Profiles {
		if err := blobs.Ensure(stored.ContentRef, []byte(stored.Content)); err != nil {
			b.Fatal(err)
		}
	}
	history, err := newSQLiteRuntimeHistoryStore(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = history.Close() })
	if err := history.Initialize(
		fixture.runtimeHistoryReference,
		runtimeHistoryFromState(fixture.state),
		fixture.version,
	); err != nil {
		b.Fatal(err)
	}
	historyInfo, err := os.Stat(history.path)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(fixture.snapshotBytes))
	b.ResetTimer()
	for range b.N {
		state, version, rewrite, err := decodeStateSnapshot(encoded)
		if err != nil {
			b.Fatal(err)
		}
		if rewrite || version != fixture.version {
			b.Fatalf("reopened fixture = version %#v rewrite %t", version, rewrite)
		}
		store := &stateStore{profileContentBlobs: blobs}
		if err := store.prepareLoadedProfileContentsLocked(&state); err != nil {
			b.Fatal(err)
		}
		historySnapshot, historyVersion, err := history.Load(fixture.runtimeHistoryReference)
		if err != nil {
			b.Fatal(err)
		}
		if historyVersion != version {
			b.Fatalf("runtime history version = %#v, want %#v", historyVersion, version)
		}
		if err := validateRuntimeHistorySnapshot(historySnapshot, state.Profiles, version); err != nil {
			b.Fatal(err)
		}
		installRuntimeHistory(&state, historySnapshot)
		runtime.KeepAlive(state)
	}
	reportProductionScaleFixture(b, fixture)
	b.ReportMetric(float64(historyInfo.Size()), "runtime_history_sqlite_B")
}

func BenchmarkReopenProductionScaleCoreState(b *testing.B) {
	fixture := productionScaleStateFixture()
	assertProductionScaleFixture(b, fixture)
	directory, history, _ := initializeProductionScaleCoreBenchmark(b, fixture)
	blobs := newMemoryProfileContentBlobStore()
	for _, stored := range fixture.state.Profiles {
		if err := blobs.Ensure(stored.ContentRef, []byte(stored.Content)); err != nil {
			b.Fatal(err)
		}
	}
	if err := history.Close(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(fixture.snapshotBytes + fixture.runtimeHistoryLogicalBytes))
	b.ResetTimer()
	for range b.N {
		reopenedHistory, err := newSQLiteRuntimeHistoryStore(directory)
		if err != nil {
			b.Fatal(err)
		}
		reopenedCore := newSQLiteCoreStateStore(reopenedHistory)
		loaded, err := reopenedCore.Load()
		if err != nil {
			_ = reopenedHistory.Close()
			b.Fatal(err)
		}
		if loaded.version != fixture.version || loaded.rewriteBaseline != nil {
			_ = reopenedHistory.Close()
			b.Fatalf("reopened Core fixture = version %#v rewrite %t", loaded.version, loaded.rewriteBaseline != nil)
		}
		store := &stateStore{profileContentBlobs: blobs}
		if err := store.prepareLoadedProfileContentsLocked(&loaded.state); err != nil {
			_ = reopenedHistory.Close()
			b.Fatal(err)
		}
		if err := reopenedHistory.Close(); err != nil {
			b.Fatal(err)
		}
		runtime.KeepAlive(loaded.state)
	}
	b.StopTimer()
	reportProductionScaleCoreDatabase(b, fixture, history)
}

func BenchmarkRuntimeSnapshotProjectionProductionScaleState(b *testing.B) {
	fixture := productionScaleStateFixture()
	assertProductionScaleFixture(b, fixture)
	profileID := fixture.activeProfileID
	stored := fixture.state.Profiles[profileID]
	request := model.ListRuntimeConfigRequest{
		ProfileID:        profileID,
		MaxObservations:  maxObservations,
		MaxMetricSamples: maxMetricSamples,
		MaxChangeHistory: maxRuntimeChanges,
	}
	b.ReportAllocs()
	b.SetBytes(int64(fixture.snapshotBytes))
	b.ResetTimer()
	for range b.N {
		stateSnapshot := runtimeConfigStateSnapshotLocked(fixture.state, profileID, stored)
		projected := projectRuntimeConfigSnapshot(runtimeConfigSnapshot{
			profileID:    profileID,
			state:        stateSnapshot,
			stateVersion: model.StateVersion{Lineage: statePersistenceTestLineage, Generation: 1},
		}, request)
		runtime.KeepAlive(projected)
	}
	reportProductionScaleFixture(b, fixture)
}
