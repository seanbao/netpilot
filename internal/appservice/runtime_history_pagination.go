package appservice

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

const (
	DefaultRuntimeMetricSamplePageSize   uint32 = 32
	MaxRuntimeMetricSamplePageSize       uint32 = 32
	MaxRuntimeMetricSamplePageTokenBytes        = maxRuntimePageTokenBytes

	DefaultRuntimeChangePageSize   uint32 = 32
	MaxRuntimeChangePageSize       uint32 = 32
	MaxRuntimeChangePageTokenBytes        = maxRuntimePageTokenBytes
)

var (
	ErrRuntimeMetricSamplePageRequest = errors.New(
		"runtime metric sample page selector is invalid",
	)
	ErrRuntimeMetricSamplePageSize = errors.New(
		"runtime metric sample page size exceeds the supported maximum",
	)
	ErrRuntimeMetricSamplePageToken = errors.New(
		"runtime metric sample continuation token is invalid or expired",
	)
	ErrRuntimeMetricSampleOwner = errors.New(
		"runtime metric sample owner is invalid",
	)
	ErrRuntimeMetricSampleOwnerStateVersion = errors.New(
		"runtime metric sample owner is outside the current Core state",
	)
	ErrRuntimeMetricSampleMinimumStateVersion = errors.New(
		"runtime metric sample snapshot does not cover the minimum state version",
	)
	ErrRuntimeMetricSampleSnapshotInvalid = errors.New(
		"runtime metric sample snapshot is inconsistent",
	)
	ErrRuntimeMetricSampleSnapshotCapacity = errors.New(
		"runtime metric sample snapshot capacity is exhausted",
	)
	ErrRuntimeMetricSampleSnapshotTooLarge = errors.New(
		"runtime metric sample snapshot exceeds its retention bound",
	)

	ErrRuntimeChangePageRequest = errors.New(
		"runtime change page selector is invalid",
	)
	ErrRuntimeChangePageSize = errors.New(
		"runtime change page size exceeds the supported maximum",
	)
	ErrRuntimeChangePageToken = errors.New(
		"runtime change continuation token is invalid or expired",
	)
	ErrRuntimeChangeMinimumStateVersion = errors.New(
		"runtime change snapshot does not cover the minimum state version",
	)
	ErrRuntimeChangeSnapshotInvalid = errors.New(
		"runtime change snapshot is inconsistent",
	)
	ErrRuntimeChangeSnapshotCapacity = errors.New(
		"runtime change snapshot capacity is exhausted",
	)
	ErrRuntimeChangeSnapshotTooLarge = errors.New(
		"runtime change snapshot exceeds its retention bound",
	)
)

var runtimeMetricSamplePageStoreSpec = runtimePageStoreSpec{
	kind:           runtimePageKindMetricSample,
	snapshotPrefix: "rms1_",
	cursorPrefix:   "rmc1_",
	tokenError:     ErrRuntimeMetricSamplePageToken,
	capacityError:  ErrRuntimeMetricSampleSnapshotCapacity,
	tooLargeError:  ErrRuntimeMetricSampleSnapshotTooLarge,
}

var runtimeChangePageStoreSpec = runtimePageStoreSpec{
	kind:           runtimePageKindChange,
	snapshotPrefix: "rcs1_",
	cursorPrefix:   "rcc1_",
	tokenError:     ErrRuntimeChangePageToken,
	capacityError:  ErrRuntimeChangeSnapshotCapacity,
	tooLargeError:  ErrRuntimeChangeSnapshotTooLarge,
}

type runtimeMetricSampleSnapshot struct {
	owner                    model.RuntimeEvidenceOwner
	samples                  []model.MetricSample
	sourceTotal              int
	stateVersion             model.StateVersion
	sourceRetentionSaturated bool
}

type runtimeChangeSnapshot struct {
	profileID                string
	changes                  []model.RuntimeChange
	stateVersion             model.StateVersion
	sourceRetentionSaturated bool
}

// ListRuntimeMetricSamplePage freezes the complete committed retained metric
// window before applying exact-owner selection. Unlike OP110, this query never
// applies runtime log-level projection.
func (s *Service) ListRuntimeMetricSamplePage(
	ctx context.Context,
	request model.RuntimeMetricSamplePageRequest,
	now time.Time,
) (*model.RuntimeMetricSamplePage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if now.IsZero() {
		now = time.Now()
	}
	if now.UnixMilli() <= 0 {
		return nil, ErrRuntimeMetricSampleSnapshotInvalid
	}
	if request.PageToken != "" {
		if request.Owner != nil ||
			request.PageSize != 0 ||
			request.MinimumStateVersion != nil {
			return nil, ErrRuntimeMetricSamplePageRequest
		}
		window, err := s.runtimePages.continuationPage(
			runtimeMetricSamplePageStoreSpec,
			request.PageToken,
			now,
		)
		if err != nil {
			return nil, err
		}
		return runtimeMetricSamplePageFromWindow(window)
	}
	if request.Owner == nil {
		return nil, ErrRuntimeMetricSamplePageRequest
	}
	if request.PageSize > MaxRuntimeMetricSamplePageSize {
		return nil, ErrRuntimeMetricSamplePageSize
	}
	if request.MinimumStateVersion != nil {
		if err := request.MinimumStateVersion.ValidateCommitted(); err != nil {
			return nil, fmt.Errorf(
				"%w: %v",
				ErrRuntimeMetricSampleMinimumStateVersion,
				err,
			)
		}
	}
	pageSize := int(request.PageSize)
	if pageSize == 0 {
		pageSize = int(DefaultRuntimeMetricSamplePageSize)
	}

	owner := *request.Owner
	if err := validateRuntimeEvidenceOwner(
		owner,
		owner.ProfileID,
		model.StateVersion{},
	); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrRuntimeMetricSampleOwner, err)
	}

	store := s.stateStore()
	store.mu.Lock()
	sourceState, stateVersion, err := committedRuntimePageSourceLocked(store)
	if err != nil {
		store.mu.Unlock()
		return nil, err
	}
	stored, exists := sourceState.Profiles[owner.ProfileID]
	if !exists {
		store.mu.Unlock()
		return nil, fmt.Errorf("%w: profile %q", ErrProfileNotFound, owner.ProfileID)
	}
	profile := cloneProfile(stored.Profile)
	source := cloneMetricSamples(sourceState.MetricSamples[owner.ProfileID])
	retentionSaturated :=
		sourceState.MetricSampleRetentionSaturated[owner.ProfileID]
	store.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := validateRuntimeEvidenceOwner(
		owner,
		owner.ProfileID,
		stateVersion,
	); err != nil {
		return nil, fmt.Errorf(
			"%w: %v",
			ErrRuntimeMetricSampleOwnerStateVersion,
			err,
		)
	}
	if request.MinimumStateVersion != nil &&
		!stateVersion.Covers(*request.MinimumStateVersion) {
		return nil, ErrRuntimeMetricSampleMinimumStateVersion
	}

	knownPaths := knownPathMap(availablePaths(profile))
	matched := make([]model.MetricSample, 0, len(source))
	identities := make(map[string]struct{}, len(source))
	for index, sample := range source {
		if !runtimeEvidenceMatchesOwner(sample.Provenance, owner) {
			continue
		}
		if err := validateRuntimeMetricSampleSnapshotRecord(
			sample,
			owner,
			stateVersion,
			knownPaths,
		); err != nil {
			return nil, fmt.Errorf(
				"%w: record %d: %v",
				ErrRuntimeMetricSampleSnapshotInvalid,
				index,
				err,
			)
		}
		identity := runtimeEvidenceIdentityKey(sample.Provenance, sample.ID)
		if _, duplicate := identities[identity]; duplicate {
			return nil, fmt.Errorf(
				"%w: duplicate exact-owner record",
				ErrRuntimeMetricSampleSnapshotInvalid,
			)
		}
		identities[identity] = struct{}{}
		matched = append(matched, cloneMetricSampleForPage(sample))
	}
	sortRuntimeMetricSamplePageRecords(matched)

	snapshot := &runtimeMetricSampleSnapshot{
		owner:                    owner,
		samples:                  matched,
		sourceTotal:              len(source),
		stateVersion:             stateVersion,
		sourceRetentionSaturated: retentionSaturated,
	}
	window, err := s.runtimePages.firstPage(
		runtimeMetricSamplePageStoreSpec,
		&runtimePageSnapshot{
			kind:          runtimePageKindMetricSample,
			pageSize:      pageSize,
			recordCount:   len(matched),
			retainedBytes: runtimeMetricSampleSnapshotBytes(matched),
			payload:       snapshot,
		},
		now,
	)
	if err != nil {
		return nil, err
	}
	return runtimeMetricSamplePageFromWindow(window)
}

func (s *Service) ListRuntimeChangePage(
	ctx context.Context,
	request model.RuntimeChangePageRequest,
	now time.Time,
) (*model.RuntimeChangePage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if now.IsZero() {
		now = time.Now()
	}
	if now.UnixMilli() <= 0 {
		return nil, ErrRuntimeChangeSnapshotInvalid
	}
	if request.PageToken != "" {
		if request.ProfileID != "" ||
			request.PageSize != 0 ||
			request.MinimumStateVersion != nil {
			return nil, ErrRuntimeChangePageRequest
		}
		window, err := s.runtimePages.continuationPage(
			runtimeChangePageStoreSpec,
			request.PageToken,
			now,
		)
		if err != nil {
			return nil, err
		}
		return runtimeChangePageFromWindow(window)
	}
	if !validRuntimeEvidenceProfileID(request.ProfileID) {
		return nil, ErrRuntimeChangePageRequest
	}
	if request.PageSize > MaxRuntimeChangePageSize {
		return nil, ErrRuntimeChangePageSize
	}
	if request.MinimumStateVersion != nil {
		if err := request.MinimumStateVersion.ValidateCommitted(); err != nil {
			return nil, fmt.Errorf(
				"%w: %v",
				ErrRuntimeChangeMinimumStateVersion,
				err,
			)
		}
	}
	pageSize := int(request.PageSize)
	if pageSize == 0 {
		pageSize = int(DefaultRuntimeChangePageSize)
	}

	store := s.stateStore()
	store.mu.Lock()
	sourceState, stateVersion, err := committedRuntimePageSourceLocked(store)
	if err != nil {
		store.mu.Unlock()
		return nil, err
	}
	if _, exists := sourceState.Profiles[request.ProfileID]; !exists {
		store.mu.Unlock()
		return nil, fmt.Errorf("%w: profile %q", ErrProfileNotFound, request.ProfileID)
	}
	profile := cloneProfile(sourceState.Profiles[request.ProfileID].Profile)
	changes := cloneRuntimeChanges(sourceState.RuntimeChanges[request.ProfileID])
	retentionSaturated :=
		sourceState.RuntimeChangeRetentionSaturated[request.ProfileID]
	store.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if request.MinimumStateVersion != nil &&
		!stateVersion.Covers(*request.MinimumStateVersion) {
		return nil, ErrRuntimeChangeMinimumStateVersion
	}
	paths := availablePaths(profile)
	knownPaths := knownPathMap(paths)
	identities := make(map[string]struct{}, len(changes))
	for index, change := range changes {
		if err := validateRuntimeChangeSnapshotRecord(
			change,
			request.ProfileID,
			stateVersion,
			paths,
			knownPaths,
		); err != nil {
			return nil, fmt.Errorf(
				"%w: record %d: %v",
				ErrRuntimeChangeSnapshotInvalid,
				index,
				err,
			)
		}
		if _, duplicate := identities[change.ID]; duplicate {
			return nil, fmt.Errorf(
				"%w: duplicate profile-scoped record",
				ErrRuntimeChangeSnapshotInvalid,
			)
		}
		identities[change.ID] = struct{}{}
	}
	sortRuntimeChangePageRecords(changes)

	snapshot := &runtimeChangeSnapshot{
		profileID:                request.ProfileID,
		changes:                  changes,
		stateVersion:             stateVersion,
		sourceRetentionSaturated: retentionSaturated,
	}
	window, err := s.runtimePages.firstPage(
		runtimeChangePageStoreSpec,
		&runtimePageSnapshot{
			kind:          runtimePageKindChange,
			pageSize:      pageSize,
			recordCount:   len(changes),
			retainedBytes: runtimeChangeSnapshotBytes(changes),
			payload:       snapshot,
		},
		now,
	)
	if err != nil {
		return nil, err
	}
	return runtimeChangePageFromWindow(window)
}

func committedRuntimePageSourceLocked(
	store *stateStore,
) (stateFile, model.StateVersion, error) {
	sourceState := store.state
	if store.runtimeSavePending {
		if store.runtimeSaveBaseline == nil {
			return stateFile{}, model.StateVersion{}, errors.New(
				"runtime page: pending runtime baseline is missing",
			)
		}
		sourceState = *store.runtimeSaveBaseline
	}
	return sourceState, store.versionLocked(), nil
}

func validateRuntimeMetricSampleSnapshotRecord(
	sample model.MetricSample,
	owner model.RuntimeEvidenceOwner,
	maximumStateVersion model.StateVersion,
	knownPaths map[string]model.PathRef,
) error {
	if !validRuntimeEvidenceID(sample.ID) {
		return errors.New("metric sample identity is invalid")
	}
	if err := validateRuntimeEvidenceProvenance(
		sample.Provenance,
		owner.ProfileID,
		maximumStateVersion,
		model.RuntimeEvidenceProducerConnectionMonitor,
		model.RuntimeEvidenceProducerAutomaticProbe,
		model.RuntimeEvidenceProducerManualProbe,
	); err != nil {
		return err
	}
	normalized, valid := normalizeMetricSample(
		sample,
		owner.ProfileID,
		knownPaths,
		sample.RecordedAt,
	)
	if !valid || !reflect.DeepEqual(normalized, sample) {
		return errors.New("metric sample is not canonical")
	}
	return nil
}

func validateRuntimeChangeSnapshotRecord(
	change model.RuntimeChange,
	profileID string,
	maximumStateVersion model.StateVersion,
	paths []model.PathRef,
	knownPaths map[string]model.PathRef,
) error {
	if !validRuntimeEvidenceID(change.ID) ||
		change.ProfileID != profileID ||
		change.CreatedAt <= 0 ||
		change.Kind == "" ||
		change.Kind != strings.ToLower(strings.TrimSpace(change.Kind)) ||
		change.Action == "" ||
		change.Action != strings.ToLower(strings.TrimSpace(change.Action)) ||
		change.TargetID != strings.TrimSpace(change.TargetID) ||
		change.MatchKind != strings.ToUpper(strings.TrimSpace(change.MatchKind)) ||
		change.MatchValue != strings.TrimSpace(change.MatchValue) ||
		change.SelectedPath != strings.TrimSpace(change.SelectedPath) ||
		change.Summary != strings.TrimSpace(change.Summary) ||
		change.RollbackAction != strings.TrimSpace(change.RollbackAction) {
		return errors.New("runtime change is not canonical")
	}
	if change.PreviousRuntimePolicy != nil {
		normalized := normalizeRuntimePolicy(
			*change.PreviousRuntimePolicy,
			profileID,
			paths,
		)
		if !reflect.DeepEqual(normalized, *change.PreviousRuntimePolicy) {
			return errors.New("previous runtime policy is not canonical")
		}
	}
	if change.PreviousRuleOverlay != nil {
		rule := *change.PreviousRuleOverlay
		normalized := normalizeRuleFieldsAt(
			rule,
			profileID,
			paths,
			false,
			rule.UpdatedAt,
		)
		if !reflect.DeepEqual(normalized, rule) {
			return errors.New("previous rule overlay is not canonical")
		}
	}
	if change.PreviousDecisionCache != nil {
		cache := *change.PreviousDecisionCache
		normalized := normalizeRequestDecisionCaches(
			profileID,
			paths,
			[]model.DecisionCache{cache},
		)
		if len(normalized) != 1 ||
			!reflect.DeepEqual(normalized[0], cache) ||
			cache.Confidence < 0 ||
			cache.Confidence > 1 ||
			cache.SuccessRate < 0 ||
			cache.SuccessRate > 1 ||
			cache.LatencyMS < 0 ||
			cache.ThroughputBPS < 0 ||
			cache.SampleCount < 0 ||
			cache.LastSampleAt < 0 ||
			cache.CreatedAt < 0 ||
			cache.UpdatedAt < 0 ||
			cache.ExpiresAt < 0 {
			return errors.New("previous decision cache is not canonical")
		}
	}
	for index, sample := range change.PreviousMetricSamples {
		if !validRuntimeEvidenceID(sample.ID) {
			return fmt.Errorf("previous metric sample %d identity is invalid", index)
		}
		if err := validateRuntimeEvidenceProvenance(
			sample.Provenance,
			profileID,
			maximumStateVersion,
			model.RuntimeEvidenceProducerConnectionMonitor,
			model.RuntimeEvidenceProducerAutomaticProbe,
			model.RuntimeEvidenceProducerManualProbe,
		); err != nil {
			return fmt.Errorf("previous metric sample %d: %w", index, err)
		}
		normalized, valid := normalizeMetricSample(
			sample,
			profileID,
			knownPaths,
			sample.RecordedAt,
		)
		if !valid || !reflect.DeepEqual(normalized, sample) {
			return fmt.Errorf(
				"previous metric sample %d is not canonical",
				index,
			)
		}
	}
	return nil
}

func sortRuntimeMetricSamplePageRecords(samples []model.MetricSample) {
	sort.SliceStable(samples, func(left, right int) bool {
		if samples[left].RecordedAt != samples[right].RecordedAt {
			return samples[left].RecordedAt > samples[right].RecordedAt
		}
		if samples[left].ID != samples[right].ID {
			return samples[left].ID < samples[right].ID
		}
		leftProducer := samples[left].Provenance.Producer
		rightProducer := samples[right].Provenance.Producer
		if leftProducer.OpaqueID != rightProducer.OpaqueID {
			return leftProducer.OpaqueID < rightProducer.OpaqueID
		}
		if leftProducer.Generation != rightProducer.Generation {
			return leftProducer.Generation < rightProducer.Generation
		}
		return leftProducer.Kind < rightProducer.Kind
	})
}

func sortRuntimeChangePageRecords(changes []model.RuntimeChange) {
	sort.SliceStable(changes, func(left, right int) bool {
		if changes[left].CreatedAt != changes[right].CreatedAt {
			return changes[left].CreatedAt > changes[right].CreatedAt
		}
		return changes[left].ID < changes[right].ID
	})
}

func runtimeMetricSamplePageFromWindow(
	window runtimePageWindow,
) (*model.RuntimeMetricSamplePage, error) {
	snapshot, ok := window.snapshot.payload.(*runtimeMetricSampleSnapshot)
	if !ok || snapshot == nil ||
		window.start < 0 ||
		window.end < window.start ||
		window.end > len(snapshot.samples) {
		return nil, ErrRuntimeMetricSampleSnapshotInvalid
	}
	samples := make([]model.MetricSample, 0, window.end-window.start)
	for _, sample := range snapshot.samples[window.start:window.end] {
		samples = append(samples, cloneMetricSampleForPage(sample))
	}
	return &model.RuntimeMetricSamplePage{
		Owner:                    snapshot.owner,
		Samples:                  samples,
		SourceTotal:              snapshot.sourceTotal,
		MatchedTotal:             len(snapshot.samples),
		NextPageToken:            window.nextPageToken,
		StateVersion:             snapshot.stateVersion,
		SnapshotID:               window.snapshot.id,
		SnapshotUnixMS:           window.snapshot.snapshotUnixMS,
		SourceRetentionSaturated: snapshot.sourceRetentionSaturated,
	}, nil
}

func runtimeChangePageFromWindow(
	window runtimePageWindow,
) (*model.RuntimeChangePage, error) {
	snapshot, ok := window.snapshot.payload.(*runtimeChangeSnapshot)
	if !ok || snapshot == nil ||
		window.start < 0 ||
		window.end < window.start ||
		window.end > len(snapshot.changes) {
		return nil, ErrRuntimeChangeSnapshotInvalid
	}
	changes := cloneRuntimeChanges(snapshot.changes[window.start:window.end])
	return &model.RuntimeChangePage{
		ProfileID:                snapshot.profileID,
		Changes:                  changes,
		SourceTotal:              len(snapshot.changes),
		NextPageToken:            window.nextPageToken,
		StateVersion:             snapshot.stateVersion,
		SnapshotID:               window.snapshot.id,
		SnapshotUnixMS:           window.snapshot.snapshotUnixMS,
		SourceRetentionSaturated: snapshot.sourceRetentionSaturated,
	}, nil
}

func cloneMetricSampleForPage(sample model.MetricSample) model.MetricSample {
	sample.Provenance = cloneRuntimeEvidenceProvenance(sample.Provenance)
	return sample
}

func runtimeMetricSampleSnapshotBytes(samples []model.MetricSample) int {
	total := 0
	for _, sample := range samples {
		total += runtimeMetricSampleBytes(sample)
	}
	return total
}

func runtimeMetricSampleBytes(sample model.MetricSample) int {
	total := 384 +
		len(sample.ID) +
		len(sample.ProfileID) +
		len(sample.MatchKind) +
		len(sample.MatchValue) +
		len(sample.Path.Type) +
		len(sample.Path.Name) +
		len(sample.FailureReason)
	if provenance := sample.Provenance; provenance != nil {
		total += 256 +
			len(provenance.ProfileID) +
			len(provenance.TunnelSession.OpaqueID) +
			len(provenance.TunnelArtifact.ConfigSHA256) +
			len(provenance.TunnelArtifact.RoutingPolicySHA256) +
			len(provenance.TunnelArtifact.SourceStateVersion.Lineage) +
			len(provenance.Producer.OpaqueID) +
			len(provenance.Producer.Kind)
	}
	return total
}

func runtimeChangeSnapshotBytes(changes []model.RuntimeChange) int {
	total := 0
	for _, change := range changes {
		total += 1024 +
			len(change.ID) +
			len(change.ProfileID) +
			len(change.Kind) +
			len(change.Action) +
			len(change.TargetID) +
			len(change.MatchKind) +
			len(change.MatchValue) +
			len(change.SelectedPath) +
			len(change.Summary) +
			len(change.RollbackAction)
		if change.PreviousRuntimePolicy != nil {
			total += 512 +
				len(change.PreviousRuntimePolicy.ProfileID) +
				len(change.PreviousRuntimePolicy.Strategy) +
				len(change.PreviousRuntimePolicy.LogLevel) +
				len(change.PreviousRuntimePolicy.ProbeExpected)
			for _, path := range change.PreviousRuntimePolicy.CandidatePaths {
				total += runtimePathRefBytes(path)
			}
		}
		if change.PreviousRuleOverlay != nil {
			total += 768 +
				len(change.PreviousRuleOverlay.ID) +
				len(change.PreviousRuleOverlay.ProfileID) +
				len(change.PreviousRuleOverlay.Name) +
				len(change.PreviousRuleOverlay.Kind) +
				len(change.PreviousRuleOverlay.Value) +
				len(change.PreviousRuleOverlay.Strategy)
			for _, path := range change.PreviousRuleOverlay.CandidatePaths {
				total += runtimePathRefBytes(path)
			}
			if change.PreviousRuleOverlay.FixedPath != nil {
				total += runtimePathRefBytes(
					*change.PreviousRuleOverlay.FixedPath,
				)
			}
		}
		if change.PreviousDecisionCache != nil {
			total += 768 +
				len(change.PreviousDecisionCache.ID) +
				len(change.PreviousDecisionCache.ProfileID) +
				len(change.PreviousDecisionCache.MatchKind) +
				len(change.PreviousDecisionCache.MatchValue) +
				len(change.PreviousDecisionCache.SelectedPath.Type) +
				len(change.PreviousDecisionCache.SelectedPath.Name) +
				len(change.PreviousDecisionCache.Strategy) +
				len(change.PreviousDecisionCache.Reason) +
				len(change.PreviousDecisionCache.Source)
		}
		for _, sample := range change.PreviousMetricSamples {
			total += runtimeMetricSampleBytes(sample)
		}
	}
	return total
}

func runtimePathRefBytes(path model.PathRef) int {
	return 128 + len(path.Type) + len(path.Name)
}
