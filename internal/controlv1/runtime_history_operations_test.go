package controlv1

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
)

func TestExecutorListsRuntimeMetricSamplesAndChangesWithFrozenContinuations(
	t *testing.T,
) {
	service, profileID, base, executor := runtimeHostExecutorForTest(t)
	provenance := runtimeEvidenceProvenanceForTest(
		t,
		service,
		profileID,
		contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR,
	)
	report := executeEnvelopeForTest(
		t,
		executor,
		coreReadEnvelopeForTest(
			base,
			"op128-op129-seed",
			&contractv1.ExecuteRequest{
				Operation: &contractv1.ExecuteRequest_ReportMetricSamples{
					ReportMetricSamples: &contractv1.ReportMetricSamplesRequest{
						ProfileId:       profileID,
						EvidenceBatchId: "op128-op129-batch",
						Provenance:      provenance,
						Samples: []*contractv1.MetricSample{
							typedMetricSampleForTest(
								profileID,
								"op128-metric-a",
								"a.example",
								10,
							),
							typedMetricSampleForTest(
								profileID,
								"op128-metric-b",
								"b.example",
								20,
							),
							typedMetricSampleForTest(
								profileID,
								"op128-metric-c",
								"c.example",
								30,
							),
						},
						ObservationLimit:  32,
						MetricSampleLimit: 32,
					},
				},
			},
		),
	)
	if report.GetError() != nil {
		t.Fatalf("seed OP128/OP129 evidence: %#v", report.GetError())
	}
	reported := report.GetExecute().GetReportMetricSamples()
	if reported.GetAcceptedCount() != 3 ||
		len(reported.GetRuntimeConfig().GetDecisionCache()) != 0 ||
		uint32(len(reported.GetRuntimeConfig().GetChangeHistory())) >
			reported.GetRuntimeConfig().GetChangeHistoryTotal() {
		t.Fatalf("seeded OP128/OP129 runtime config = %#v", reported)
	}
	// Gen-zero/unbound connection-monitor evidence is retained diagnostics.
	// Seed the positive business history with explicit journaled commands;
	// samples cannot manufacture legacy decisions or permissions.
	for index, host := range []string{"change-a.example", "change-b.example", "change-c.example"} {
		executeRuntimeMutationForTest(t, executor, base, fmt.Sprintf("op129-business-seed-%d", index), contractv1.Operation_OPERATION_UPSERT_RULE_OVERLAY,
			&contractv1.UpsertRuleOverlayRequest{ProfileId: profileID, Action: &contractv1.UpsertRuleOverlayRequest_Create{Create: runtimeRuleCommandForTest(host)}}, 893200+index)
	}
	current := executeRuntimeReadForTest(t, executor, profileID, base, "op128-op129-current-source")
	if current.GetChangeHistoryTotal() < 3 {
		t.Fatal("explicit business mutations did not create history", current)
	}

	owner := runtimeEvidenceOwnerForOP127Test(provenance)
	minimum := proto.Clone(
		current.GetStateVersion(),
	).(*contractv1.StateVersion)
	firstMetricEnvelope := executeEnvelopeForTest(
		t,
		executor,
		listRuntimeMetricSamplesEnvelopeForTest(
			base,
			"op128-first",
			&contractv1.ListRuntimeMetricSamplesRequest{
				Page: &contractv1.ListRuntimeMetricSamplesRequest_Start{
					Start: &contractv1.ListRuntimeMetricSamplesStart{
						Owner:               owner,
						PageSize:            2,
						MinimumStateVersion: minimum,
					},
				},
			},
		),
	)
	if firstMetricEnvelope.GetError() != nil {
		t.Fatalf("OP128 first page failed: %#v", firstMetricEnvelope.GetError())
	}
	firstMetric := firstMetricEnvelope.GetExecute().GetListRuntimeMetricSamples()
	if firstMetric == nil ||
		len(firstMetric.GetSamples()) != 2 ||
		firstMetric.GetSourceTotal() != 3 ||
		firstMetric.GetMatchedTotal() != 3 ||
		firstMetric.GetNextPageToken() == "" ||
		!runtimeMetricSampleSnapshotIDPattern.MatchString(
			firstMetric.GetSnapshotId(),
		) ||
		firstMetric.GetSnapshotUnixMs() != base.UnixMilli() ||
		firstMetric.GetSourceRetentionSaturated() ||
		!proto.Equal(firstMetric.GetOwner(), owner) {
		t.Fatalf("OP128 first page = %#v", firstMetric)
	}
	for index, sample := range firstMetric.GetSamples() {
		if sample.GetProvenance() == nil ||
			sample.GetProvenance().GetProducer() == nil ||
			sample.GetProvenance().GetProfileId() != owner.GetProfileId() ||
			!proto.Equal(
				sample.GetProvenance().GetTunnelSession(),
				owner.GetTunnelSession(),
			) ||
			!proto.Equal(
				sample.GetProvenance().GetTunnelArtifact(),
				owner.GetTunnelArtifact(),
			) {
			t.Fatalf("OP128 sample %d owner = %#v", index, sample)
		}
	}
	// A later diagnostic with the same exact owner belongs to a new live page,
	// while this continuation must retain the first page's three-row snapshot.
	newMetric := executeEnvelopeForTest(t, executor, coreReadEnvelopeForTest(base, "op128-after-snapshot", &contractv1.ExecuteRequest{
		Operation: &contractv1.ExecuteRequest_ReportMetricSamples{ReportMetricSamples: &contractv1.ReportMetricSamplesRequest{
			ProfileId: profileID, EvidenceBatchId: "op128-after-snapshot-batch", Provenance: provenance,
			Samples:          []*contractv1.MetricSample{typedMetricSampleForTest(profileID, "op128-metric-d", "d.example", 40)},
			ObservationLimit: 32, MetricSampleLimit: 32,
		}},
	}))
	if newMetric.GetError() != nil || newMetric.GetExecute().GetReportMetricSamples().GetAcceptedCount() != 1 {
		t.Fatal("later same-owner diagnostic failed", newMetric)
	}

	secondMetric := executeEnvelopeForTest(
		t,
		executor,
		listRuntimeMetricSamplesEnvelopeForTest(
			base,
			"op128-second",
			&contractv1.ListRuntimeMetricSamplesRequest{
				Page: &contractv1.ListRuntimeMetricSamplesRequest_PageToken{
					PageToken: firstMetric.GetNextPageToken(),
				},
			},
		),
	).GetExecute().GetListRuntimeMetricSamples()
	if secondMetric == nil ||
		len(secondMetric.GetSamples()) != 1 ||
		secondMetric.GetNextPageToken() != "" ||
		secondMetric.GetSourceTotal() != firstMetric.GetSourceTotal() ||
		secondMetric.GetMatchedTotal() != firstMetric.GetMatchedTotal() ||
		secondMetric.GetSnapshotId() != firstMetric.GetSnapshotId() ||
		!proto.Equal(secondMetric.GetOwner(), firstMetric.GetOwner()) || secondMetric.GetSamples()[0].GetId() == "op128-metric-d" {
		t.Fatalf("OP128 continuation = %#v", secondMetric)
	}
	freshMetric := executeEnvelopeForTest(t, executor, listRuntimeMetricSamplesEnvelopeForTest(base, "op128-new-live-page", &contractv1.ListRuntimeMetricSamplesRequest{
		Page: &contractv1.ListRuntimeMetricSamplesRequest_Start{Start: &contractv1.ListRuntimeMetricSamplesStart{Owner: owner, PageSize: 8}},
	})).GetExecute().GetListRuntimeMetricSamples()
	if freshMetric == nil || freshMetric.SourceTotal != 4 || len(freshMetric.Samples) != 4 || freshMetric.SnapshotId == firstMetric.SnapshotId {
		t.Fatal("new metric page failed to observe the later real diagnostic", freshMetric)
	}

	firstChangeEnvelope := executeEnvelopeForTest(
		t,
		executor,
		listRuntimeChangesEnvelopeForTest(
			base,
			"op129-first",
			&contractv1.ListRuntimeChangesRequest{
				Page: &contractv1.ListRuntimeChangesRequest_Start{
					Start: &contractv1.ListRuntimeChangesStart{
						ProfileId:           profileID,
						PageSize:            1,
						MinimumStateVersion: minimum,
					},
				},
			},
		),
	)
	if firstChangeEnvelope.GetError() != nil {
		t.Fatalf("OP129 first page failed: %#v", firstChangeEnvelope.GetError())
	}
	firstChange := firstChangeEnvelope.GetExecute().GetListRuntimeChanges()
	if firstChange == nil ||
		len(firstChange.GetChanges()) != 1 ||
		firstChange.GetSourceTotal() < 3 ||
		firstChange.GetNextPageToken() == "" ||
		!runtimeChangeSnapshotIDPattern.MatchString(
			firstChange.GetSnapshotId(),
		) ||
		firstChange.GetSnapshotUnixMs() != base.UnixMilli() ||
		firstChange.GetProfileId() != profileID ||
		firstChange.GetSourceRetentionSaturated() {
		t.Fatalf("OP129 first page = %#v", firstChange)
	}
	executeRuntimeMutationForTest(t, executor, base, "op129-after-snapshot", contractv1.Operation_OPERATION_UPSERT_RULE_OVERLAY,
		&contractv1.UpsertRuleOverlayRequest{ProfileId: profileID, Action: &contractv1.UpsertRuleOverlayRequest_Create{Create: runtimeRuleCommandForTest("change-after-snapshot.example")}}, 893203)
	freshChange := executeEnvelopeForTest(t, executor, listRuntimeChangesEnvelopeForTest(base, "op129-new-live-page", &contractv1.ListRuntimeChangesRequest{
		Page: &contractv1.ListRuntimeChangesRequest_Start{Start: &contractv1.ListRuntimeChangesStart{ProfileId: profileID, PageSize: 8}},
	})).GetExecute().GetListRuntimeChanges()
	if freshChange == nil || freshChange.SourceTotal != firstChange.SourceTotal+1 || len(freshChange.Changes) != int(freshChange.SourceTotal) || freshChange.SnapshotId == firstChange.SnapshotId {
		t.Fatal("new change page failed to observe the later committed business mutation", freshChange)
	}
	laterChangeID := freshChange.Changes[0].GetId()
	secondChange := executeEnvelopeForTest(
		t,
		executor,
		listRuntimeChangesEnvelopeForTest(
			base,
			"op129-second",
			&contractv1.ListRuntimeChangesRequest{
				Page: &contractv1.ListRuntimeChangesRequest_PageToken{
					PageToken: firstChange.GetNextPageToken(),
				},
			},
		),
	).GetExecute().GetListRuntimeChanges()
	if secondChange == nil ||
		len(secondChange.GetChanges()) != 1 ||
		secondChange.GetSourceTotal() != firstChange.GetSourceTotal() ||
		secondChange.GetSnapshotId() != firstChange.GetSnapshotId() ||
		secondChange.GetSnapshotUnixMs() != firstChange.GetSnapshotUnixMs() ||
		secondChange.GetProfileId() != profileID || secondChange.GetChanges()[0].GetId() == laterChangeID {
		t.Fatalf("OP129 continuation = %#v", secondChange)
	}
	seen := map[string]bool{firstChange.Changes[0].GetId(): true, secondChange.Changes[0].GetId(): true}
	page := secondChange
	for page.NextPageToken != "" {
		page = executeEnvelopeForTest(t, executor, listRuntimeChangesEnvelopeForTest(base, "op129-frozen-drain", &contractv1.ListRuntimeChangesRequest{
			Page: &contractv1.ListRuntimeChangesRequest_PageToken{PageToken: page.NextPageToken},
		})).GetExecute().GetListRuntimeChanges()
		if page == nil || len(page.Changes) != 1 || page.SourceTotal != firstChange.SourceTotal || page.SnapshotId != firstChange.SnapshotId || page.SnapshotUnixMs != firstChange.SnapshotUnixMs ||
			page.Changes[0].GetId() == laterChangeID || seen[page.Changes[0].GetId()] {
			t.Fatal("frozen change continuation lost original unique rows", page)
		}
		seen[page.Changes[0].GetId()] = true
	}
	if len(seen) != int(firstChange.SourceTotal) {
		t.Fatal("frozen change snapshot omitted original business history", seen)
	}

	withMutationRef := listRuntimeChangesEnvelopeForTest(
		base,
		"op129-with-mutation",
		&contractv1.ListRuntimeChangesRequest{
			Page: &contractv1.ListRuntimeChangesRequest_Start{
				Start: &contractv1.ListRuntimeChangesStart{
					ProfileId: profileID,
				},
			},
		},
	)
	withMutationRef.MutationRef = &contractv1.MutationRef{}
	failure := executeEnvelopeForTest(t, executor, withMutationRef).GetError()
	if failure.GetCode() !=
		contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT ||
		len(failure.GetFieldViolations()) != 1 ||
		failure.GetFieldViolations()[0].GetField() != "mutation_ref" {
		t.Fatalf("OP129 read MutationRef error = %#v", failure)
	}
}

func TestRuntimeHistoryPageRequestMappersValidateSelectors(t *testing.T) {
	owner := validRuntimeEvidenceOwnerForOP127Test(true)
	minimum := &contractv1.StateVersion{
		Lineage:    "s1:" + strings.Repeat("1", 32),
		Generation: 3,
	}
	metric, err := modelRuntimeMetricSamplePageRequest(
		&contractv1.ListRuntimeMetricSamplesRequest{
			Page: &contractv1.ListRuntimeMetricSamplesRequest_Start{
				Start: &contractv1.ListRuntimeMetricSamplesStart{
					Owner:               owner,
					PageSize:            appservice.MaxRuntimeMetricSamplePageSize,
					MinimumStateVersion: minimum,
				},
			},
		},
	)
	if err != nil ||
		metric.Owner == nil ||
		metric.PageSize != appservice.MaxRuntimeMetricSamplePageSize ||
		metric.MinimumStateVersion == nil {
		t.Fatalf("map valid OP128 request = %#v, err=%v", metric, err)
	}
	change, err := modelRuntimeChangePageRequest(
		&contractv1.ListRuntimeChangesRequest{
			Page: &contractv1.ListRuntimeChangesRequest_Start{
				Start: &contractv1.ListRuntimeChangesStart{
					ProfileId:           owner.GetProfileId(),
					PageSize:            appservice.MaxRuntimeChangePageSize,
					MinimumStateVersion: minimum,
				},
			},
		},
	)
	if err != nil ||
		change.ProfileID != owner.GetProfileId() ||
		change.PageSize != appservice.MaxRuntimeChangePageSize ||
		change.MinimumStateVersion == nil {
		t.Fatalf("map valid OP129 request = %#v, err=%v", change, err)
	}

	assertError := func(
		name string,
		mapRequest func() error,
		code contractv1.ErrorCode,
		retryable bool,
		field string,
	) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			classified := classifyExecutionError(mapRequest())
			if classified.code != code ||
				classified.retryable != retryable ||
				classified.field != field {
				t.Fatalf(
					"request error = %#v, want code=%s retryable=%t field=%q",
					classified,
					code,
					retryable,
					field,
				)
			}
		})
	}
	assertError(
		"OP128 missing selector",
		func() error {
			_, mapErr := modelRuntimeMetricSamplePageRequest(
				&contractv1.ListRuntimeMetricSamplesRequest{},
			)
			return mapErr
		},
		contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
		false,
		"list_runtime_metric_samples.page",
	)
	assertError(
		"OP128 excessive page size",
		func() error {
			_, mapErr := modelRuntimeMetricSamplePageRequest(
				&contractv1.ListRuntimeMetricSamplesRequest{
					Page: &contractv1.ListRuntimeMetricSamplesRequest_Start{
						Start: &contractv1.ListRuntimeMetricSamplesStart{
							Owner: owner,
							PageSize: appservice.
								MaxRuntimeMetricSamplePageSize + 1,
						},
					},
				},
			)
			return mapErr
		},
		contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
		false,
		"list_runtime_metric_samples.start.page_size",
	)
	assertError(
		"OP128 malformed continuation",
		func() error {
			_, mapErr := modelRuntimeMetricSamplePageRequest(
				&contractv1.ListRuntimeMetricSamplesRequest{
					Page: &contractv1.ListRuntimeMetricSamplesRequest_PageToken{
						PageToken: "forged",
					},
				},
			)
			return mapErr
		},
		contractv1.ErrorCode_ERROR_CODE_CONFLICT,
		true,
		"list_runtime_metric_samples.page_token",
	)
	assertError(
		"OP129 invalid profile",
		func() error {
			_, mapErr := modelRuntimeChangePageRequest(
				&contractv1.ListRuntimeChangesRequest{
					Page: &contractv1.ListRuntimeChangesRequest_Start{
						Start: &contractv1.ListRuntimeChangesStart{
							ProfileId: " bad ",
						},
					},
				},
			)
			return mapErr
		},
		contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
		false,
		"list_runtime_changes.start.profile_id",
	)
	assertError(
		"OP129 invalid minimum",
		func() error {
			_, mapErr := modelRuntimeChangePageRequest(
				&contractv1.ListRuntimeChangesRequest{
					Page: &contractv1.ListRuntimeChangesRequest_Start{
						Start: &contractv1.ListRuntimeChangesStart{
							ProfileId: owner.GetProfileId(),
							MinimumStateVersion: &contractv1.StateVersion{
								Lineage: "invalid",
							},
						},
					},
				},
			)
			return mapErr
		},
		contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
		false,
		"list_runtime_changes.start.minimum_state_version",
	)
	assertError(
		"OP129 malformed continuation",
		func() error {
			_, mapErr := modelRuntimeChangePageRequest(
				&contractv1.ListRuntimeChangesRequest{
					Page: &contractv1.ListRuntimeChangesRequest_PageToken{
						PageToken: "forged",
					},
				},
			)
			return mapErr
		},
		contractv1.ErrorCode_ERROR_CODE_CONFLICT,
		true,
		"list_runtime_changes.page_token",
	)
}

func TestRuntimeHistoryPageExecutionErrorsMapPublicFields(t *testing.T) {
	tests := []struct {
		name      string
		mapError  func(error) error
		err       error
		code      contractv1.ErrorCode
		retryable bool
		field     string
	}{
		{
			name:      "metric cancelled",
			mapError:  runtimeMetricSamplePageExecutionError,
			err:       context.Canceled,
			code:      contractv1.ErrorCode_ERROR_CODE_CANCELLED,
			retryable: true,
		},
		{
			name:     "metric selector",
			mapError: runtimeMetricSamplePageExecutionError,
			err:      appservice.ErrRuntimeMetricSamplePageRequest,
			code:     contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			field:    "list_runtime_metric_samples.page",
		},
		{
			name:      "metric owner state",
			mapError:  runtimeMetricSamplePageExecutionError,
			err:       appservice.ErrRuntimeMetricSampleOwnerStateVersion,
			code:      contractv1.ErrorCode_ERROR_CODE_CONFLICT,
			retryable: true,
			field: "list_runtime_metric_samples.start.owner." +
				"tunnel_artifact.source_state_version",
		},
		{
			name:      "metric continuation",
			mapError:  runtimeMetricSamplePageExecutionError,
			err:       appservice.ErrRuntimeMetricSamplePageToken,
			code:      contractv1.ErrorCode_ERROR_CODE_CONFLICT,
			retryable: true,
			field:     "list_runtime_metric_samples.page_token",
		},
		{
			name:     "metric too large",
			mapError: runtimeMetricSamplePageExecutionError,
			err:      appservice.ErrRuntimeMetricSampleSnapshotTooLarge,
			code: contractv1.
				ErrorCode_ERROR_CODE_FAILED_PRECONDITION,
			field: "list_runtime_metric_samples.start.owner",
		},
		{
			name:      "change deadline",
			mapError:  runtimeChangePageExecutionError,
			err:       context.DeadlineExceeded,
			code:      contractv1.ErrorCode_ERROR_CODE_DEADLINE_EXCEEDED,
			retryable: true,
		},
		{
			name:     "change selector",
			mapError: runtimeChangePageExecutionError,
			err:      appservice.ErrRuntimeChangePageRequest,
			code:     contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			field:    "list_runtime_changes.page",
		},
		{
			name:      "change minimum",
			mapError:  runtimeChangePageExecutionError,
			err:       appservice.ErrRuntimeChangeMinimumStateVersion,
			code:      contractv1.ErrorCode_ERROR_CODE_CONFLICT,
			retryable: true,
			field: "list_runtime_changes.start." +
				"minimum_state_version",
		},
		{
			name:      "change capacity",
			mapError:  runtimeChangePageExecutionError,
			err:       appservice.ErrRuntimeChangeSnapshotCapacity,
			code:      contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE,
			retryable: true,
			field:     "list_runtime_changes.start.page_size",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			classified := classifyExecutionError(
				test.mapError(fmt.Errorf("wrapped: %w", test.err)),
			)
			if classified.code != test.code ||
				classified.retryable != test.retryable ||
				classified.field != test.field {
				t.Fatalf(
					"mapped error = %#v, want code=%s retryable=%t field=%q",
					classified,
					test.code,
					test.retryable,
					test.field,
				)
			}
		})
	}
	unknown := errors.New("unknown runtime history failure")
	if mapped := runtimeChangePageExecutionError(unknown); !errors.Is(
		mapped,
		unknown,
	) {
		t.Fatalf("unknown runtime history error was not preserved: %v", mapped)
	}
}

func TestRuntimeHistoryPageMessagesValidateTotalsOwnersAndSnapshots(
	t *testing.T,
) {
	owner := model.RuntimeEvidenceOwner{
		ProfileID: "profile-runtime-history",
		TunnelSession: model.RuntimeEvidenceTunnelSession{
			OpaqueID:      strings.Repeat("a", 64),
			Generation:    1,
			Revision:      2,
			UpdatedUnixMS: 3,
		},
		TunnelArtifact: model.RuntimeEvidenceTunnelArtifact{
			ConfigSHA256: strings.Repeat("b", 64),
			SourceStateVersion: model.StateVersion{
				Lineage:    "s1:" + strings.Repeat("1", 32),
				Generation: 2,
			},
			SmartRouting: true,
		},
	}
	provenance := &model.RuntimeEvidenceProvenance{
		ProfileID:      owner.ProfileID,
		TunnelSession:  owner.TunnelSession,
		TunnelArtifact: owner.TunnelArtifact,
		Producer: model.RuntimeEvidenceProducerRef{
			OpaqueID:   "ap1:" + strings.Repeat("c", 32),
			Generation: 4,
			Kind:       model.RuntimeEvidenceProducerAutomaticProbe,
		},
	}
	metric := model.RuntimeMetricSamplePage{
		Owner: owner,
		Samples: []model.MetricSample{{
			ID:         "mapped-metric",
			ProfileID:  owner.ProfileID,
			MatchKind:  "DOMAIN",
			MatchValue: "mapped.example",
			Path:       model.PathRef{Type: "direct"},
			Success:    true,
			LatencyMS:  10,
			RecordedAt: 100,
			Provenance: provenance,
		}},
		SourceTotal:              3,
		MatchedTotal:             2,
		NextPageToken:            "rmc1_" + strings.Repeat("A", 32),
		StateVersion:             model.StateVersion{Lineage: owner.TunnelArtifact.SourceStateVersion.Lineage, Generation: 3},
		SnapshotID:               "rms1_" + strings.Repeat("B", 32),
		SnapshotUnixMS:           1000,
		SourceRetentionSaturated: true,
	}
	mappedMetric, err := runtimeMetricSamplePageMessage(&metric)
	if err != nil ||
		mappedMetric.GetSourceTotal() != 3 ||
		mappedMetric.GetMatchedTotal() != 2 ||
		len(mappedMetric.GetSamples()) != 1 ||
		!mappedMetric.GetSourceRetentionSaturated() {
		t.Fatalf("mapped OP128 page = %#v, err=%v", mappedMetric, err)
	}
	invalidMetric := metric
	invalidMetric.Samples = append(
		[]model.MetricSample(nil),
		metric.Samples...,
	)
	invalidMetric.Samples[0].Provenance =
		cloneRuntimeEvidenceProvenanceForControlTest(provenance)
	invalidMetric.Samples[0].Provenance.TunnelSession.Revision++
	if _, err := runtimeMetricSamplePageMessage(&invalidMetric); err == nil {
		t.Fatal("OP128 mapper accepted sample outside exact owner")
	}

	change := model.RuntimeChangePage{
		ProfileID: owner.ProfileID,
		Changes: []model.RuntimeChange{{
			ID:        "mapped-change",
			ProfileID: owner.ProfileID,
			Kind:      "test",
			Action:    "append",
			CreatedAt: 100,
		}},
		SourceTotal:              2,
		NextPageToken:            "rcc1_" + strings.Repeat("C", 32),
		StateVersion:             metric.StateVersion,
		SnapshotID:               "rcs1_" + strings.Repeat("D", 32),
		SnapshotUnixMS:           1000,
		SourceRetentionSaturated: true,
	}
	mappedChange, err := runtimeChangePageMessage(&change)
	if err != nil ||
		mappedChange.GetProfileId() != owner.ProfileID ||
		mappedChange.GetSourceTotal() != 2 ||
		len(mappedChange.GetChanges()) != 1 ||
		!mappedChange.GetSourceRetentionSaturated() {
		t.Fatalf("mapped OP129 page = %#v, err=%v", mappedChange, err)
	}
	for name, edit := range map[string]func(*model.RuntimeChangePage){
		"negative total": func(page *model.RuntimeChangePage) {
			page.SourceTotal = -1
		},
		"bad snapshot": func(page *model.RuntimeChangePage) {
			page.SnapshotID = "snapshot"
		},
		"bad continuation": func(page *model.RuntimeChangePage) {
			page.NextPageToken = "token"
		},
		"profile mismatch": func(page *model.RuntimeChangePage) {
			page.Changes[0].ProfileID = "other-profile"
		},
	} {
		t.Run(name, func(t *testing.T) {
			candidate := change
			candidate.Changes = append(
				[]model.RuntimeChange(nil),
				change.Changes...,
			)
			edit(&candidate)
			if _, mapErr := runtimeChangePageMessage(&candidate); mapErr == nil {
				t.Fatal("invalid OP129 page unexpectedly mapped")
			}
		})
	}
	if _, err := runtimeMetricSamplePageMessage(nil); err == nil {
		t.Fatal("nil OP128 page unexpectedly mapped")
	}
	if _, err := runtimeChangePageMessage(nil); err == nil {
		t.Fatal("nil OP129 page unexpectedly mapped")
	}
}

func listRuntimeMetricSamplesEnvelopeForTest(
	base time.Time,
	requestID string,
	request *contractv1.ListRuntimeMetricSamplesRequest,
) *contractv1.RequestEnvelope {
	return coreReadEnvelopeForTest(
		base,
		requestID,
		&contractv1.ExecuteRequest{
			Operation: &contractv1.ExecuteRequest_ListRuntimeMetricSamples{
				ListRuntimeMetricSamples: request,
			},
		},
	)
}

func listRuntimeChangesEnvelopeForTest(
	base time.Time,
	requestID string,
	request *contractv1.ListRuntimeChangesRequest,
) *contractv1.RequestEnvelope {
	return coreReadEnvelopeForTest(
		base,
		requestID,
		&contractv1.ExecuteRequest{
			Operation: &contractv1.ExecuteRequest_ListRuntimeChanges{
				ListRuntimeChanges: request,
			},
		},
	)
}

func cloneRuntimeEvidenceProvenanceForControlTest(
	provenance *model.RuntimeEvidenceProvenance,
) *model.RuntimeEvidenceProvenance {
	if provenance == nil {
		return nil
	}
	cloned := *provenance
	return &cloned
}
