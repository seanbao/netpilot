package appservice

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestRuntimeMetricSamplePageFiltersOwnerBeforePagingAndIgnoresLogLevel(t *testing.T) {
	service, profileID, version, owner, now := runtimeObservationPageFixture(t)
	exact := []model.MetricSample{
		runtimeMetricPageRecord(
			owner,
			model.RuntimeEvidenceProducerAutomaticProbe,
			"ap1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			10,
			"shared-id",
			now.Unix()+2,
		),
		runtimeMetricPageRecord(
			owner,
			model.RuntimeEvidenceProducerAutomaticProbe,
			"ap1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			2,
			"shared-id",
			now.Unix()+2,
		),
		runtimeMetricPageRecord(
			owner,
			model.RuntimeEvidenceProducerManualProbe,
			"mp1:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
			1,
			"manual-id",
			now.Unix()+1,
		),
	}
	mismatch := runtimeMetricPageRecord(
		owner,
		model.RuntimeEvidenceProducerAutomaticProbe,
		"ap1:cccccccccccccccccccccccccccccccc",
		1,
		"unmatched-invalid",
		now.Unix()+3,
	)
	mismatch.Provenance.TunnelSession.Revision++
	mismatch.MatchKind = "domain"

	store := service.stateStore()
	store.mu.Lock()
	store.state.RuntimePolicy[profileID] = normalizeRuntimePolicy(
		model.RuntimePolicy{Enabled: true, LogLevel: "error"},
		profileID,
		pathsForStoredProfile(store, profileID),
	)
	store.state.MetricSamples[profileID] = append(
		[]model.MetricSample{mismatch},
		cloneMetricSamples(exact)...,
	)
	store.mu.Unlock()

	first, err := service.ListRuntimeMetricSamplePage(
		context.Background(),
		model.RuntimeMetricSamplePageRequest{Owner: &owner, PageSize: 2},
		now,
	)
	if err != nil {
		t.Fatalf("list first metric page: %v", err)
	}
	if first.SourceTotal != 4 || first.MatchedTotal != 3 ||
		len(first.Samples) != 2 || first.NextPageToken == "" {
		t.Fatalf("metric first page = %#v", first)
	}

	store.mu.Lock()
	store.state.MetricSamples[profileID][3].ID = "source-mutated"
	store.state.MetricSamples[profileID] = append(
		store.state.MetricSamples[profileID],
		runtimeMetricPageRecord(
			owner,
			model.RuntimeEvidenceProducerManualProbe,
			"mp1:ffffffffffffffffffffffffffffffff",
			99,
			"source-late",
			now.Unix()+99,
		),
	)
	store.mu.Unlock()

	continuationRequest := model.RuntimeMetricSamplePageRequest{
		PageToken: first.NextPageToken,
	}
	second, err := service.ListRuntimeMetricSamplePage(
		context.Background(),
		continuationRequest,
		now.Add(time.Second),
	)
	if err != nil {
		t.Fatalf("list frozen metric continuation: %v", err)
	}
	if len(second.Samples) != 1 ||
		second.Samples[0].ID != "manual-id" ||
		second.Samples[0].Provenance.Producer.Generation != 1 ||
		second.SourceTotal != first.SourceTotal ||
		second.MatchedTotal != first.MatchedTotal ||
		second.SnapshotID != first.SnapshotID {
		t.Fatalf("frozen metric continuation = %#v", second)
	}
	second.Samples[0].Provenance.Producer.Generation = 999
	repeated, err := service.ListRuntimeMetricSamplePage(
		context.Background(),
		continuationRequest,
		now.Add(2*time.Second),
	)
	if err != nil {
		t.Fatalf("repeat frozen metric continuation: %v", err)
	}
	if repeated.Samples[0].Provenance.Producer.Generation != 1 {
		t.Fatalf("caller mutated retained metric snapshot: %#v", repeated)
	}
	drained := append(cloneMetricSamples(first.Samples), repeated.Samples...)
	if len(drained) != 3 {
		t.Fatalf("metric drained records = %d", len(drained))
	}
	got := []uint64{
		drained[0].Provenance.Producer.Generation,
		drained[1].Provenance.Producer.Generation,
		drained[2].Provenance.Producer.Generation,
	}
	if !reflect.DeepEqual(got, []uint64{2, 10, 1}) {
		t.Fatalf("metric numeric producer ordering = %#v, want [2 10 1]", got)
	}
	if first.StateVersion != version {
		t.Fatalf("metric page metadata = %#v", first)
	}

	bounded, err := service.RuntimeConfig(
		context.Background(),
		model.ListRuntimeConfigRequest{ProfileID: profileID},
	)
	if err != nil {
		t.Fatalf("runtime config: %v", err)
	}
	if len(bounded.MetricSamples) != 0 {
		t.Fatalf("error-level OP110 unexpectedly exposed successful samples: %#v", bounded.MetricSamples)
	}
}

func TestRuntimeMetricSamplePageRejectsDuplicateIdentityAndSinglePageTooLarge(t *testing.T) {
	service, profileID, _, owner, now := runtimeObservationPageFixture(t)
	record := runtimeMetricPageRecord(
		owner,
		model.RuntimeEvidenceProducerAutomaticProbe,
		"ap1:dddddddddddddddddddddddddddddddd",
		1,
		"duplicate-id",
		now.Unix(),
	)
	store := service.stateStore()
	store.mu.Lock()
	store.state.MetricSamples[profileID] = []model.MetricSample{record, record}
	store.mu.Unlock()
	if _, err := service.ListRuntimeMetricSamplePage(
		context.Background(),
		model.RuntimeMetricSamplePageRequest{Owner: &owner},
		now,
	); !errors.Is(err, ErrRuntimeMetricSampleSnapshotInvalid) {
		t.Fatalf("duplicate metric error = %v", err)
	}

	store.mu.Lock()
	store.state.MetricSamples[profileID] = []model.MetricSample{record}
	store.mu.Unlock()
	service.runtimePages.byteCapacity = 1
	if _, err := service.ListRuntimeMetricSamplePage(
		context.Background(),
		model.RuntimeMetricSamplePageRequest{Owner: &owner},
		now,
	); !errors.Is(err, ErrRuntimeMetricSampleSnapshotTooLarge) {
		t.Fatalf("single-page byte-capacity error = %v", err)
	}
}

func TestRuntimeChangePageIsProfileScopedFrozenAndDetached(t *testing.T) {
	service, profileID, version, _, now := runtimeObservationPageFixture(t)
	store := service.stateStore()
	store.mu.Lock()
	paths := pathsForStoredProfile(store, profileID)
	policy := normalizeRuntimePolicy(
		model.RuntimePolicy{Enabled: true, LogLevel: "error"},
		profileID,
		paths,
	)
	changes := []model.RuntimeChange{
		{
			ID:                    "change-b",
			ProfileID:             profileID,
			Kind:                  "runtime_policy",
			Action:                "update",
			PreviousRuntimePolicy: &policy,
			CreatedAt:             now.Unix() + 2,
		},
		{
			ID:        "change-a",
			ProfileID: profileID,
			Kind:      "test",
			Action:    "append",
			CreatedAt: now.Unix() + 2,
		},
		{
			ID:        "change-c",
			ProfileID: profileID,
			Kind:      "test",
			Action:    "append",
			CreatedAt: now.Unix() + 1,
		},
	}
	store.state.RuntimeChanges[profileID] = cloneRuntimeChanges(changes)
	store.state.RuntimeChangeSequence[profileID] = uint64(len(changes))
	store.mu.Unlock()

	first, err := service.ListRuntimeChangePage(
		context.Background(),
		model.RuntimeChangePageRequest{
			ProfileID:           profileID,
			PageSize:            1,
			MinimumStateVersion: &version,
		},
		now,
	)
	if err != nil {
		t.Fatalf("list first runtime change page: %v", err)
	}
	if first.Changes[0].ID != "change-a" || first.NextPageToken == "" {
		t.Fatalf("first change page = %#v", first)
	}

	store.mu.Lock()
	store.state.RuntimeChanges[profileID][0].PreviousRuntimePolicy.CandidatePaths[0].Type = "mutated"
	store.state.RuntimeChanges[profileID] = append(
		store.state.RuntimeChanges[profileID],
		model.RuntimeChange{
			ID:        "change-late",
			ProfileID: profileID,
			Kind:      "test",
			Action:    "append",
			CreatedAt: now.Unix() + 99,
		},
	)
	store.mu.Unlock()

	secondRequest := model.RuntimeChangePageRequest{
		PageToken: first.NextPageToken,
	}
	second, err := service.ListRuntimeChangePage(
		context.Background(),
		secondRequest,
		now.Add(time.Second),
	)
	if err != nil {
		t.Fatalf("list second runtime change page: %v", err)
	}
	if second.Changes[0].ID != "change-b" ||
		second.Changes[0].PreviousRuntimePolicy.CandidatePaths[0].Type != "direct" {
		t.Fatalf("frozen change page leaked source mutation: %#v", second)
	}
	second.Changes[0].PreviousRuntimePolicy.CandidatePaths[0].Type = "caller"
	repeated, err := service.ListRuntimeChangePage(
		context.Background(),
		secondRequest,
		now.Add(2*time.Second),
	)
	if err != nil {
		t.Fatalf("repeat second runtime change page: %v", err)
	}
	if repeated.Changes[0].PreviousRuntimePolicy.CandidatePaths[0].Type != "direct" {
		t.Fatalf("caller mutated retained change snapshot: %#v", repeated)
	}
}

func TestRuntimeChangePageRejectsDuplicateIdentity(t *testing.T) {
	service, profileID, _, _, now := runtimeObservationPageFixture(t)
	change := model.RuntimeChange{
		ID:        "duplicate-change",
		ProfileID: profileID,
		Kind:      "test",
		Action:    "append",
		CreatedAt: now.Unix(),
	}
	store := service.stateStore()
	store.mu.Lock()
	store.state.RuntimeChanges[profileID] = []model.RuntimeChange{change, change}
	store.state.RuntimeChangeSequence[profileID] = 2
	store.mu.Unlock()
	if _, err := service.ListRuntimeChangePage(
		context.Background(),
		model.RuntimeChangePageRequest{ProfileID: profileID},
		now,
	); !errors.Is(err, ErrRuntimeChangeSnapshotInvalid) {
		t.Fatalf("duplicate runtime change error = %v", err)
	}
	if err := validateRuntimePaginationState(&store.state); err == nil {
		t.Fatal("state validation accepted duplicate runtime change identity")
	}
}

func TestRuntimePageStoreCapacityIsSharedAcrossRecordKinds(t *testing.T) {
	service, profileID, _, owner, now := runtimeObservationPageFixture(t)
	setRuntimeObservationPageSource(
		t,
		service,
		profileID,
		runtimeObservationPageRecords(owner, now, 2),
	)
	store := service.stateStore()
	store.mu.Lock()
	store.state.MetricSamples[profileID] = []model.MetricSample{
		runtimeMetricPageRecord(
			owner,
			model.RuntimeEvidenceProducerAutomaticProbe,
			"ap1:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee",
			1,
			"metric-one",
			now.Unix(),
		),
		runtimeMetricPageRecord(
			owner,
			model.RuntimeEvidenceProducerAutomaticProbe,
			"ap1:eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee",
			1,
			"metric-two",
			now.Unix()+1,
		),
	}
	store.mu.Unlock()
	service.runtimePages.capacity = 1

	observation, err := service.ListRuntimeObservationPage(
		context.Background(),
		model.RuntimeObservationPageRequest{Owner: &owner, PageSize: 1},
		now,
	)
	if err != nil {
		t.Fatalf("list observation snapshot: %v", err)
	}
	metric, err := service.ListRuntimeMetricSamplePage(
		context.Background(),
		model.RuntimeMetricSamplePageRequest{Owner: &owner, PageSize: 1},
		now.Add(time.Second),
	)
	if err != nil {
		t.Fatalf("list metric snapshot: %v", err)
	}
	if observation.NextPageToken == "" || metric.NextPageToken == "" {
		t.Fatal("shared-capacity fixtures did not create continuations")
	}
	if _, err := service.ListRuntimeObservationPage(
		context.Background(),
		model.RuntimeObservationPageRequest{
			PageToken: observation.NextPageToken,
		},
		now.Add(2*time.Second),
	); !errors.Is(err, ErrRuntimeObservationPageToken) {
		t.Fatalf("evicted cross-kind token error = %v", err)
	}
}

func TestRuntimePageStoreRecordAndByteCapacityAreSharedAcrossKinds(t *testing.T) {
	for _, test := range []struct {
		name      string
		configure func(*Service, []model.RuntimeObservation, []model.MetricSample)
	}{
		{
			name: "record capacity",
			configure: func(
				service *Service,
				_ []model.RuntimeObservation,
				_ []model.MetricSample,
			) {
				service.runtimePages.recordCapacity = 3
			},
		},
		{
			name: "byte capacity",
			configure: func(
				service *Service,
				observations []model.RuntimeObservation,
				metrics []model.MetricSample,
			) {
				service.runtimePages.byteCapacity =
					runtimeObservationSnapshotBytes(observations) +
						runtimeMetricSampleSnapshotBytes(metrics) - 1
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			service, profileID, _, owner, now :=
				runtimeObservationPageFixture(t)
			observations := runtimeObservationPageRecords(owner, now, 2)
			metrics := []model.MetricSample{
				runtimeMetricPageRecord(
					owner,
					model.RuntimeEvidenceProducerAutomaticProbe,
					"ap1:12121212121212121212121212121212",
					1,
					"shared-cap-metric-one",
					now.Unix(),
				),
				runtimeMetricPageRecord(
					owner,
					model.RuntimeEvidenceProducerAutomaticProbe,
					"ap1:12121212121212121212121212121212",
					1,
					"shared-cap-metric-two",
					now.Unix()+1,
				),
			}
			setRuntimeObservationPageSource(
				t,
				service,
				profileID,
				observations,
			)
			store := service.stateStore()
			store.mu.Lock()
			store.state.MetricSamples[profileID] = cloneMetricSamples(metrics)
			store.mu.Unlock()
			test.configure(service, observations, metrics)

			observation, err := service.ListRuntimeObservationPage(
				context.Background(),
				model.RuntimeObservationPageRequest{
					Owner:    &owner,
					PageSize: 1,
				},
				now,
			)
			if err != nil {
				t.Fatalf("list observation snapshot: %v", err)
			}
			metric, err := service.ListRuntimeMetricSamplePage(
				context.Background(),
				model.RuntimeMetricSamplePageRequest{
					Owner:    &owner,
					PageSize: 1,
				},
				now.Add(time.Second),
			)
			if err != nil {
				t.Fatalf("list metric snapshot: %v", err)
			}
			if metric.NextPageToken == "" {
				t.Fatal("metric fixture did not retain a continuation")
			}
			if _, err := service.ListRuntimeObservationPage(
				context.Background(),
				model.RuntimeObservationPageRequest{
					PageToken: observation.NextPageToken,
				},
				now.Add(2*time.Second),
			); !errors.Is(err, ErrRuntimeObservationPageToken) {
				t.Fatalf("cross-kind aggregate eviction error = %v", err)
			}
		})
	}
}

func TestRuntimeMetricAndChangePageRejectInvalidRequestsAndCapabilities(t *testing.T) {
	service, profileID, version, owner, now := runtimeObservationPageFixture(t)
	store := service.stateStore()
	store.mu.Lock()
	store.state.MetricSamples[profileID] = []model.MetricSample{
		runtimeMetricPageRecord(
			owner,
			model.RuntimeEvidenceProducerAutomaticProbe,
			"ap1:34343434343434343434343434343434",
			1,
			"capability-metric-one",
			now.Unix(),
		),
		runtimeMetricPageRecord(
			owner,
			model.RuntimeEvidenceProducerAutomaticProbe,
			"ap1:34343434343434343434343434343434",
			1,
			"capability-metric-two",
			now.Unix()+1,
		),
	}
	appendRuntimeChangeLockedAt(
		store,
		profileID,
		model.RuntimeChange{Kind: "test", Action: "append"},
		now.Unix(),
	)
	appendRuntimeChangeLockedAt(
		store,
		profileID,
		model.RuntimeChange{Kind: "test", Action: "append"},
		now.Unix()+1,
	)
	store.mu.Unlock()

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := service.ListRuntimeMetricSamplePage(
		cancelled,
		model.RuntimeMetricSamplePageRequest{Owner: &owner},
		now,
	); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled metric request error = %v", err)
	}
	if _, err := service.ListRuntimeChangePage(
		cancelled,
		model.RuntimeChangePageRequest{ProfileID: profileID},
		now,
	); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled change request error = %v", err)
	}

	invalidVersion := model.StateVersion{}
	futureVersion := version
	futureVersion.Generation++
	for name, request := range map[string]model.RuntimeMetricSamplePageRequest{
		"mixed selector": {
			Owner:     &owner,
			PageToken: "rmc1_invalid",
		},
		"page size": {
			Owner:    &owner,
			PageSize: MaxRuntimeMetricSamplePageSize + 1,
		},
		"invalid minimum": {
			Owner:               &owner,
			MinimumStateVersion: &invalidVersion,
		},
		"future minimum": {
			Owner:               &owner,
			MinimumStateVersion: &futureVersion,
		},
	} {
		t.Run("metric "+name, func(t *testing.T) {
			_, err := service.ListRuntimeMetricSamplePage(
				context.Background(),
				request,
				now,
			)
			if err == nil {
				t.Fatal("invalid metric request unexpectedly succeeded")
			}
		})
	}
	for name, request := range map[string]model.RuntimeChangePageRequest{
		"mixed selector": {
			ProfileID: profileID,
			PageToken: "rcc1_invalid",
		},
		"invalid profile": {
			ProfileID: " bad ",
		},
		"page size": {
			ProfileID: profileID,
			PageSize:  MaxRuntimeChangePageSize + 1,
		},
		"invalid minimum": {
			ProfileID:           profileID,
			MinimumStateVersion: &invalidVersion,
		},
		"future minimum": {
			ProfileID:           profileID,
			MinimumStateVersion: &futureVersion,
		},
	} {
		t.Run("change "+name, func(t *testing.T) {
			_, err := service.ListRuntimeChangePage(
				context.Background(),
				request,
				now,
			)
			if err == nil {
				t.Fatal("invalid change request unexpectedly succeeded")
			}
		})
	}

	metric, err := service.ListRuntimeMetricSamplePage(
		context.Background(),
		model.RuntimeMetricSamplePageRequest{Owner: &owner, PageSize: 1},
		now,
	)
	if err != nil {
		t.Fatalf("create metric capability: %v", err)
	}
	if _, err := service.ListRuntimeChangePage(
		context.Background(),
		model.RuntimeChangePageRequest{PageToken: metric.NextPageToken},
		now.Add(time.Second),
	); !errors.Is(err, ErrRuntimeChangePageToken) {
		t.Fatalf("cross-kind capability error = %v", err)
	}
	if _, err := service.ListRuntimeMetricSamplePage(
		context.Background(),
		model.RuntimeMetricSamplePageRequest{PageToken: metric.NextPageToken},
		now.Add(defaultRuntimePageSnapshotTTL),
	); !errors.Is(err, ErrRuntimeMetricSamplePageToken) {
		t.Fatalf("expired metric capability error = %v", err)
	}
}

func TestRuntimeRetentionMarkersAndChangeSequenceAreTruthful(t *testing.T) {
	service, profileID, _, _, now := runtimeObservationPageFixture(t)
	store := service.stateStore()
	store.mu.Lock()
	store.state.MetricSampleRetentionSaturated[profileID] = true
	store.state.MetricSamples[profileID] = storedMetricSamplesForTest(
		profileID,
		store.versionLocked(),
		[]model.MetricSample{{
			ID:         "retained-subset",
			MatchKind:  "DOMAIN",
			MatchValue: "subset.example",
			Path:       model.PathRef{Type: "direct"},
			Success:    true,
			RecordedAt: now.Unix(),
		}},
	)
	for index := 0; index < maxRuntimeChanges+5; index++ {
		appendRuntimeChangeLockedAt(
			store,
			profileID,
			model.RuntimeChange{Kind: "test", Action: "append"},
			now.Unix(),
		)
	}
	store.mu.Unlock()

	clearDecisionCacheMatchForTest(
		t,
		service,
		profileID,
		"DOMAIN",
		"subset.example",
	)
	store.mu.Lock()
	if !store.state.MetricSampleRetentionSaturated[profileID] {
		store.mu.Unlock()
		t.Fatal("subset metric deletion cleared capacity-eviction marker")
	}
	if !store.state.RuntimeChangeRetentionSaturated[profileID] ||
		store.state.RuntimeChangeSequence[profileID] != maxRuntimeChanges+6 {
		store.mu.Unlock()
		t.Fatalf(
			"runtime change retention/sequence = %t/%d",
			store.state.RuntimeChangeRetentionSaturated[profileID],
			store.state.RuntimeChangeSequence[profileID],
		)
	}
	ids := make(map[string]struct{}, len(store.state.RuntimeChanges[profileID]))
	for _, change := range store.state.RuntimeChanges[profileID] {
		if _, duplicate := ids[change.ID]; duplicate {
			store.mu.Unlock()
			t.Fatalf("v2 sequence produced duplicate ID %q", change.ID)
		}
		ids[change.ID] = struct{}{}
	}
	store.mu.Unlock()

	clearAllDecisionCacheForTest(t, service, profileID)
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.state.MetricSampleRetentionSaturated[profileID] {
		t.Fatal("full metric reset retained capacity-eviction marker")
	}
}

func TestMetricRetentionSaturationPersistsAfterRealCapacityEviction(t *testing.T) {
	dataDir := t.TempDir()
	store, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("new file store: %v", err)
	}
	service := newServiceWithStore(store)
	profile, err := service.SaveProfile(
		context.Background(),
		model.ImportProfileRequest{
			SourceName: "retention.yaml",
			Content: `mixed-port: 7890
mode: rule
proxies: []
proxy-groups: []
rules:
  - MATCH,DIRECT
`,
		},
	)
	if err != nil {
		t.Fatalf("save retention profile: %v", err)
	}
	store.mu.Lock()
	version := store.versionLocked()
	samples := make([]model.MetricSample, maxMetricSamples)
	for index := range samples {
		samples[index] = model.MetricSample{
			ID:         fmt.Sprintf("retained-capacity-%04d", index),
			MatchKind:  "DOMAIN",
			MatchValue: "retention.example",
			Path:       model.PathRef{Type: "direct"},
			Success:    true,
			LatencyMS:  int64(index + 1),
			RecordedAt: int64(index + 1),
		}
	}
	store.state.MetricSamples[profile.ID] = storedMetricSamplesForTest(
		profile.ID,
		version,
		samples,
	)
	store.mu.Unlock()

	result, err := reportMetricSamplesWithEvidenceAtForTest(
		service,
		context.Background(),
		model.ReportMetricSampleRequest{
			ProfileID: profile.ID,
			Samples: []model.MetricSample{{
				ID:         "retention-capacity-trigger",
				MatchKind:  "DOMAIN",
				MatchValue: "retention.example",
				Path:       model.PathRef{Type: "direct"},
				Success:    true,
				LatencyMS:  1,
				RecordedAt: int64(maxMetricSamples + 1),
			}},
		},
		time.Unix(int64(maxMetricSamples+1), 0),
	)
	if err != nil {
		t.Fatalf("report capacity-triggering metric: %v", err)
	}
	if result.AcceptedCount != 1 {
		t.Fatalf("capacity-triggering metric result = %#v", result)
	}
	store.mu.Lock()
	if len(store.state.MetricSamples[profile.ID]) != maxMetricSamples ||
		!store.state.MetricSampleRetentionSaturated[profile.ID] {
		store.mu.Unlock()
		t.Fatalf(
			"post-eviction metric retention = %d/%t",
			len(store.state.MetricSamples[profile.ID]),
			store.state.MetricSampleRetentionSaturated[profile.ID],
		)
	}
	store.mu.Unlock()
	if err := service.Flush(context.Background()); err != nil {
		t.Fatalf("flush capacity marker: %v", err)
	}

	reloaded, err := newFileStore(dataDir)
	if err != nil {
		t.Fatalf("reload capacity marker: %v", err)
	}
	if len(reloaded.state.MetricSamples[profile.ID]) != maxMetricSamples ||
		!reloaded.state.MetricSampleRetentionSaturated[profile.ID] {
		t.Fatalf(
			"reloaded metric retention = %d/%t",
			len(reloaded.state.MetricSamples[profile.ID]),
			reloaded.state.MetricSampleRetentionSaturated[profile.ID],
		)
	}
}

func TestRuntimeChangePageRejectsNonCanonicalNestedRollbackState(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*model.RuntimeChange, model.RuntimeEvidenceOwner, []model.PathRef)
	}{
		{
			name: "runtime policy",
			mutate: func(
				change *model.RuntimeChange,
				_ model.RuntimeEvidenceOwner,
				paths []model.PathRef,
			) {
				policy := normalizeRuntimePolicy(
					model.RuntimePolicy{Enabled: true},
					change.ProfileID,
					paths,
				)
				policy.LogLevel = " ERROR "
				change.PreviousRuntimePolicy = &policy
			},
		},
		{
			name: "rule overlay",
			mutate: func(
				change *model.RuntimeChange,
				_ model.RuntimeEvidenceOwner,
				paths []model.PathRef,
			) {
				rule := normalizeRuleFieldsAt(
					model.RuleOverlay{
						ID:      "rollback-rule",
						Name:    "rollback rule",
						Enabled: true,
						Kind:    "DOMAIN",
						Value:   "rollback.example",
					},
					change.ProfileID,
					paths,
					false,
					100,
				)
				rule.Kind = " domain "
				change.PreviousRuleOverlay = &rule
			},
		},
		{
			name: "decision cache",
			mutate: func(
				change *model.RuntimeChange,
				_ model.RuntimeEvidenceOwner,
				paths []model.PathRef,
			) {
				caches := normalizeRequestDecisionCaches(
					change.ProfileID,
					paths,
					[]model.DecisionCache{{
						ID:           "rollback-cache",
						MatchKind:    "DOMAIN",
						MatchValue:   "rollback.example",
						SelectedPath: model.PathRef{Type: "direct"},
						Confidence:   0.5,
						SuccessRate:  1,
						SampleCount:  1,
						CreatedAt:    100,
						UpdatedAt:    100,
						ExpiresAt:    200,
					}},
				)
				cache := caches[0]
				cache.Confidence = 2
				change.PreviousDecisionCache = &cache
			},
		},
		{
			name: "metric sample",
			mutate: func(
				change *model.RuntimeChange,
				owner model.RuntimeEvidenceOwner,
				_ []model.PathRef,
			) {
				sample := runtimeMetricPageRecord(
					owner,
					model.RuntimeEvidenceProducerAutomaticProbe,
					"ap1:56565656565656565656565656565656",
					1,
					"rollback-metric",
					100,
				)
				sample.MatchKind = "domain"
				change.PreviousMetricSamples = []model.MetricSample{sample}
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			service, profileID, _, owner, now :=
				runtimeObservationPageFixture(t)
			store := service.stateStore()
			store.mu.Lock()
			paths := pathsForStoredProfile(store, profileID)
			change := model.RuntimeChange{
				ID:        "nested-invalid-change",
				ProfileID: profileID,
				Kind:      "test",
				Action:    "append",
				CreatedAt: now.Unix(),
			}
			test.mutate(&change, owner, paths)
			store.state.RuntimeChanges[profileID] =
				[]model.RuntimeChange{change}
			store.state.RuntimeChangeSequence[profileID] = 1
			store.mu.Unlock()

			if _, err := service.ListRuntimeChangePage(
				context.Background(),
				model.RuntimeChangePageRequest{ProfileID: profileID},
				now,
			); !errors.Is(err, ErrRuntimeChangeSnapshotInvalid) {
				t.Fatalf("non-canonical nested rollback error = %v", err)
			}
		})
	}
}

func TestRuntimePaginationSchemaMigrationIsConservative(t *testing.T) {
	service, profileID, version, _, now := runtimeObservationPageFixture(t)
	store := service.stateStore()
	store.mu.Lock()
	state := cloneStateFile(store.state)
	store.mu.Unlock()
	state.MetricSamples[profileID] = storedMetricSamplesForTest(
		profileID,
		version,
		[]model.MetricSample{{
			ID:         "legacy-metric",
			MatchKind:  "DOMAIN",
			MatchValue: "legacy.example",
			Path:       model.PathRef{Type: "direct"},
			Success:    true,
			RecordedAt: now.Unix(),
		}},
	)
	state.RuntimeChanges[profileID] = []model.RuntimeChange{{
		ID:        "legacy-change",
		ProfileID: profileID,
		Kind:      "test",
		Action:    "append",
		CreatedAt: now.Unix(),
	}}
	state.MetricSampleRetentionSaturated = nil
	state.RuntimeChangeRetentionSaturated = nil
	state.RuntimeChangeSequence = nil
	content := marshalEnvelopeForTest(t, stateEnvelope{
		SchemaVersion: runtimeEvidenceProvenanceStateSchema,
		Lineage:       version.Lineage,
		Generation:    version.Generation,
		State:         state,
	})
	migrated, _, rewrite, err := decodeStateSnapshot(content)
	if err != nil {
		t.Fatalf("decode schema-6 state: %v", err)
	}
	if !rewrite ||
		!migrated.MetricSampleRetentionSaturated[profileID] ||
		!migrated.RuntimeChangeRetentionSaturated[profileID] ||
		migrated.RuntimeChangeSequence[profileID] != 1 {
		t.Fatalf("pagination migration = %#v", migrated)
	}
}

func runtimeMetricPageRecord(
	owner model.RuntimeEvidenceOwner,
	kind model.RuntimeEvidenceProducerKind,
	opaqueID string,
	generation uint64,
	id string,
	recordedAt int64,
) model.MetricSample {
	return model.MetricSample{
		ID:         id,
		ProfileID:  owner.ProfileID,
		MatchKind:  "DOMAIN",
		MatchValue: id + ".example",
		Path:       model.PathRef{Type: "direct"},
		Success:    true,
		LatencyMS:  1,
		RecordedAt: recordedAt,
		Provenance: &model.RuntimeEvidenceProvenance{
			ProfileID:      owner.ProfileID,
			TunnelSession:  owner.TunnelSession,
			TunnelArtifact: owner.TunnelArtifact,
			Producer: model.RuntimeEvidenceProducerRef{
				OpaqueID:   opaqueID,
				Generation: generation,
				Kind:       kind,
			},
		},
	}
}

func drainRuntimeMetricPages(
	t *testing.T,
	service *Service,
	first *model.RuntimeMetricSamplePage,
	now time.Time,
) []model.MetricSample {
	t.Helper()
	drained := cloneMetricSamples(first.Samples)
	token := first.NextPageToken
	for pageNumber := 1; token != ""; pageNumber++ {
		page, err := service.ListRuntimeMetricSamplePage(
			context.Background(),
			model.RuntimeMetricSamplePageRequest{PageToken: token},
			now.Add(time.Duration(pageNumber)*time.Second),
		)
		if err != nil {
			t.Fatalf("list metric page %d: %v", pageNumber+1, err)
		}
		if page.Owner != first.Owner ||
			page.SourceTotal != first.SourceTotal ||
			page.MatchedTotal != first.MatchedTotal ||
			page.StateVersion != first.StateVersion ||
			page.SnapshotID != first.SnapshotID ||
			page.SnapshotUnixMS != first.SnapshotUnixMS ||
			page.SourceRetentionSaturated != first.SourceRetentionSaturated {
			t.Fatalf("metric continuation metadata drifted: %#v", page)
		}
		drained = append(drained, cloneMetricSamples(page.Samples)...)
		token = page.NextPageToken
	}
	return drained
}

func TestRuntimeChangeSequenceExhaustionFailsStateValidation(t *testing.T) {
	state := emptyState()
	state.RuntimeChangeSequence["profile"] = ^uint64(0)
	state.RuntimeChanges["profile"] = []model.RuntimeChange{{
		ID:        fmt.Sprintf("change_v2_%016x_deadbeefdeadbeef", uint64(1)),
		ProfileID: "profile",
	}}
	if err := validateRuntimePaginationState(&state); err == nil {
		t.Fatal("state validation accepted exhausted runtime change sequence")
	}
}
