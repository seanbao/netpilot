package appservice

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/model"
)

func TestMetricEvidenceStableIDsAreBoundedAndIdempotent(t *testing.T) {
	svc, profileID := runtimeEvidenceServiceForTest(t)
	sample := model.MetricSample{
		ID:            "metric-idempotent-1",
		MatchKind:     "DOMAIN",
		MatchValue:    "retry.example",
		Path:          model.PathRef{Type: "direct"},
		Success:       true,
		FailureReason: "probe failed",
		LatencyMS:     25,
		RecordedAt:    100,
	}

	first, err := reportMetricSamplesWithEvidenceForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		EvidenceBatchID: "batch-metric-1",
		ProfileID:       profileID,
		Samples:         []model.MetricSample{sample},
	})
	if err != nil {
		t.Fatalf("first metric report: %v", err)
	}
	if first.AcceptedCount != 1 || first.IgnoredCount != 0 || first.DuplicateCount != 0 || first.RuntimeConfig.MetricSampleTotal != 1 {
		t.Fatalf("first metric evidence = %#v", first)
	}
	firstVersion := first.RuntimeConfig.StateVersion

	second, err := reportMetricSamplesWithEvidenceForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		EvidenceBatchID: "batch-metric-1",
		ProfileID:       profileID,
		Samples:         []model.MetricSample{sample},
	})
	if err != nil {
		t.Fatalf("duplicate metric report: %v", err)
	}
	if second.AcceptedCount != 0 || second.IgnoredCount != 0 || second.DuplicateCount != 1 || second.RuntimeConfig.MetricSampleTotal != 1 {
		t.Fatalf("duplicate metric evidence = %#v", second)
	}
	if second.RuntimeConfig.StateVersion != firstVersion {
		t.Fatalf("duplicate report state version = %#v, want unchanged %#v", second.RuntimeConfig.StateVersion, firstVersion)
	}
	if len(first.RuntimeConfig.DecisionCache) != 0 || len(second.RuntimeConfig.DecisionCache) != 0 {
		t.Fatalf("ManualProbe report or retry gained learning authority: first=%#v second=%#v", first.RuntimeConfig.DecisionCache, second.RuntimeConfig.DecisionCache)
	}
}

func TestRuntimeEvidenceMissingIDsAreIgnoredWithoutStateWrites(t *testing.T) {
	svc, profileID := runtimeEvidenceServiceForTest(t)
	before, err := svc.RuntimeConfig(context.Background(), model.ListRuntimeConfigRequest{ProfileID: profileID})
	if err != nil {
		t.Fatalf("runtime config before missing IDs: %v", err)
	}
	metric, err := reportMetricSamplesWithEvidenceForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profileID,
		Samples: []model.MetricSample{{
			MatchKind:  "DOMAIN",
			MatchValue: "missing-id.example",
			Path:       model.PathRef{Type: "direct"},
			Success:    true,
		}},
	})
	if err != nil {
		t.Fatalf("report metric without ID: %v", err)
	}
	if metric.AcceptedCount != 0 || metric.IgnoredCount != 1 || metric.DuplicateCount != 0 ||
		metric.RuntimeConfig.MetricSampleTotal != 0 || metric.RuntimeConfig.StateVersion != before.StateVersion {
		t.Fatalf("missing metric ID result = %#v", metric)
	}

	observation, err := reportRuntimeObservationsWithEvidenceForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		ProfileID: profileID,
		Observations: []model.RuntimeObservation{{
			State:      "closed",
			Host:       "missing-id.example",
			ObservedAt: 100,
			ClosedAt:   100,
		}},
	})
	if err != nil {
		t.Fatalf("report observation without ID: %v", err)
	}
	if observation.AcceptedCount != 0 || observation.IgnoredCount != 1 || observation.DuplicateCount != 0 ||
		observation.RuntimeConfig.ObservationTotal != 0 || observation.RuntimeConfig.StateVersion != before.StateVersion {
		t.Fatalf("missing observation ID result = %#v", observation)
	}
}

func TestMetricEvidenceZeroRecordedAtRetryUsesOriginalIngestionTime(t *testing.T) {
	svc, profileID := runtimeEvidenceServiceForTest(t)
	request := model.ReportMetricSampleRequest{
		ProfileID: profileID,
		Samples: []model.MetricSample{{
			ID:            "metric-zero-recorded-at",
			MatchKind:     "DOMAIN",
			MatchValue:    "zero-time.example",
			Path:          model.PathRef{Type: "direct"},
			Success:       true,
			FailureReason: "tracked for test",
		}},
	}
	first, err := reportMetricSamplesWithEvidenceAtForTest(svc, context.Background(), request, time.Unix(100, 0))
	if err != nil {
		t.Fatalf("first zero-time report: %v", err)
	}
	retry, err := reportMetricSamplesWithEvidenceAtForTest(svc, context.Background(), request, time.Unix(200, 0))
	if err != nil {
		t.Fatalf("retry zero-time report: %v", err)
	}
	if first.AcceptedCount != 1 || retry.AcceptedCount != 0 || retry.IgnoredCount != 0 || retry.DuplicateCount != 1 ||
		retry.RuntimeConfig.MetricSampleTotal != 1 || retry.RuntimeConfig.StateVersion != first.RuntimeConfig.StateVersion {
		t.Fatalf("zero-time retry = first %#v, retry %#v", first, retry)
	}
	if got := retry.RuntimeConfig.MetricSamples[0].RecordedAt; got != 100 {
		t.Fatalf("retry recorded_at = %d, want original 100", got)
	}
}

func TestMetricEvidenceCountsPartialInvalidAndInBatchDuplicates(t *testing.T) {
	svc, profileID := runtimeEvidenceServiceForTest(t)
	valid := model.MetricSample{
		ID:            "metric-valid-1",
		MatchKind:     "DOMAIN",
		MatchValue:    "partial.example",
		Path:          model.PathRef{Type: "direct"},
		Success:       true,
		FailureReason: "probe failed",
		LatencyMS:     10,
		RecordedAt:    200,
	}
	conflict := valid
	conflict.LatencyMS = 99
	result, err := reportMetricSamplesWithEvidenceForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		EvidenceBatchID: "batch-partial-1",
		ProfileID:       profileID,
		Samples: []model.MetricSample{
			valid,
			valid,
			conflict,
			{ID: "bad id", MatchKind: "DOMAIN", MatchValue: "bad.example", Path: model.PathRef{Type: "direct"}, Success: true},
			{ID: "metric-negative", MatchKind: "DOMAIN", MatchValue: "bad.example", Path: model.PathRef{Type: "direct"}, Success: true, LatencyMS: -1},
		},
	})
	if err != nil {
		t.Fatalf("partial metric report: %v", err)
	}
	if result.AcceptedCount != 1 || result.DuplicateCount != 1 || result.IgnoredCount != 3 || result.RuntimeConfig.MetricSampleTotal != 1 {
		t.Fatalf("partial metric counts = %#v", result)
	}
}

func TestMetricEvidenceRetryOrderDoesNotChangeLearningWeight(t *testing.T) {
	for size := 1; size <= 32; size *= 2 {
		t.Run(fmt.Sprintf("size_%d", size), func(t *testing.T) {
			svc, profileID := runtimeEvidenceServiceForTest(t)
			samples := make([]model.MetricSample, size)
			for index := range samples {
				samples[index] = model.MetricSample{
					ID:            fmt.Sprintf("metric-property-%02d", index),
					MatchKind:     "DOMAIN",
					MatchValue:    fmt.Sprintf("host-%02d.example", index),
					Path:          model.PathRef{Type: "direct"},
					Success:       true,
					FailureReason: "tracked for test",
					LatencyMS:     int64(index + 1),
					RecordedAt:    int64(100 + index),
				}
			}
			first, err := reportMetricSamplesWithEvidenceForTest(svc, context.Background(), model.ReportMetricSampleRequest{
				ProfileID: profileID,
				Samples:   samples,
			})
			if err != nil || first.AcceptedCount != size || first.RuntimeConfig.MetricSampleTotal != size {
				t.Fatalf("first property batch = %#v, err=%v", first, err)
			}
			for left, right := 0, len(samples)-1; left < right; left, right = left+1, right-1 {
				samples[left], samples[right] = samples[right], samples[left]
			}
			retry, err := reportMetricSamplesWithEvidenceForTest(svc, context.Background(), model.ReportMetricSampleRequest{
				ProfileID: profileID,
				Samples:   samples,
			})
			if err != nil || retry.AcceptedCount != 0 || retry.DuplicateCount != size ||
				retry.RuntimeConfig.MetricSampleTotal != size || retry.RuntimeConfig.StateVersion != first.RuntimeConfig.StateVersion {
				t.Fatalf("reordered retry = %#v, err=%v", retry, err)
			}
		})
	}
}

func TestRuntimeEvidenceRejectsOversizedBatches(t *testing.T) {
	svc, profileID := runtimeEvidenceServiceForTest(t)
	metrics := make([]model.MetricSample, maxRuntimeEvidenceBatchSize+1)
	for index := range metrics {
		metrics[index] = model.MetricSample{
			ID:         fmt.Sprintf("metric-%03d", index),
			MatchKind:  "DOMAIN",
			MatchValue: "limit.example",
			Path:       model.PathRef{Type: "direct"},
			Success:    true,
		}
	}
	if _, err := reportMetricSamplesWithEvidenceForTest(svc, context.Background(), model.ReportMetricSampleRequest{
		ProfileID: profileID,
		Samples:   metrics,
	}); !errors.Is(err, ErrRuntimeEvidenceBatchTooLarge) {
		t.Fatalf("oversized metric batch error = %v", err)
	}

	observations := make([]model.RuntimeObservation, maxRuntimeEvidenceBatchSize+1)
	for index := range observations {
		observations[index] = model.RuntimeObservation{ID: fmt.Sprintf("observation-%03d", index), State: "active"}
	}
	if _, err := reportRuntimeObservationsWithEvidenceForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		ProfileID:    profileID,
		Observations: observations,
	}); !errors.Is(err, ErrRuntimeEvidenceBatchTooLarge) {
		t.Fatalf("oversized observation batch error = %v", err)
	}
}

func TestObservationEvidenceDistinguishesLifecycleUpdatesFromDuplicates(t *testing.T) {
	svc, profileID := runtimeEvidenceServiceForTest(t)
	created := model.RuntimeObservation{
		ID:          "observation-lifecycle-1",
		State:       "new",
		Host:        "lifecycle.example",
		Destination: "192.0.2.1:443",
		CreatedAt:   100,
		ObservedAt:  100,
		Suspect:     true,
		Reason:      "tracked for test",
	}
	first, err := reportRuntimeObservationsWithEvidenceForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		EvidenceBatchID: "batch-observation-1",
		ProfileID:       profileID,
		Observations:    []model.RuntimeObservation{created, created},
	})
	if err != nil {
		t.Fatalf("create observation: %v", err)
	}
	if first.AcceptedCount != 1 || first.DuplicateCount != 1 || first.IgnoredCount != 0 || first.RuntimeConfig.ObservationTotal != 1 {
		t.Fatalf("created observation counts = %#v", first)
	}

	active := created
	active.State = "active"
	active.ObservedAt = 101
	active.UploadBytes = 32
	updated, err := reportRuntimeObservationsWithEvidenceForTest(svc, context.Background(), model.ReportRuntimeObservationRequest{
		EvidenceBatchID: "batch-observation-2",
		ProfileID:       profileID,
		Observations: []model.RuntimeObservation{
			active,
			active,
			{ID: "bad id", State: "active"},
			{ID: "observation-negative", State: "active", UploadBytes: -1},
			{ID: "observation-network", State: "active", Network: "quic"},
		},
	})
	if err != nil {
		t.Fatalf("update observation: %v", err)
	}
	if updated.AcceptedCount != 1 || updated.DuplicateCount != 1 || updated.IgnoredCount != 3 || updated.RuntimeConfig.ObservationTotal != 1 {
		t.Fatalf("updated observation counts = %#v", updated)
	}
	got := updated.RuntimeConfig.Observations[0]
	if got.State != "active" || got.ObservedAt != 101 || got.CreatedAt != 100 || got.UploadBytes != 32 {
		t.Fatalf("merged observation = %#v", got)
	}
}

func runtimeEvidenceServiceForTest(t *testing.T) (*Service, string) {
	t.Helper()
	svc := New()
	profile, err := svc.SaveProfile(context.Background(), model.ImportProfileRequest{
		SourceName: "runtime-evidence.yaml",
		Content: `mixed-port: 7890
mode: rule
proxies: []
proxy-groups: []
rules:
  - MATCH,DIRECT
`,
	})
	if err != nil {
		t.Fatalf("save runtime evidence profile: %v", err)
	}
	return svc, profile.ID
}
