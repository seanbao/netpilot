package controlv1

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
)

func TestExecutorListsRuntimeObservationsByExactOwnerWithoutMutationRef(
	t *testing.T,
) {
	service, profileID, base, executor := runtimeHostExecutorForTest(t)
	exactProvenance := runtimeEvidenceProvenanceForTest(
		t,
		service,
		profileID,
		contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR,
	)
	smartRouting := false
	exactProvenance.TunnelArtifact.SmartRouting = &smartRouting
	exactModelProvenance := modelRuntimeObservationProvenanceForTest(
		t,
		exactProvenance,
		profileID,
	)
	yaml := runtimeObservationForOP127Test(profileID, "op127-exact-2", base.Unix()-2)
	yaml.RouteSource = modelRuntimeObservation(&contractv1.RuntimeObservation{
		RouteSource: contractv1.RuntimeRouteSource_RUNTIME_ROUTE_SOURCE_YAML,
	}).RouteSource
	yaml.Network, yaml.RouteOriginalAdapter = "tcp", "Gateway"
	yaml.RouteCandidateCount, yaml.RouteDirectCandidate, yaml.RouteSelectionBasis = 3, true, "original"
	yaml.RouteTLSRaceSkip = modelRuntimeObservation(&contractv1.RuntimeObservation{
		RouteDecision: &contractv1.RuntimeRouteDecision{TlsRaceSkip: contractv1.RuntimeTLSRaceSkip_RUNTIME_TLS_RACE_SKIP_INCOMPLETE},
	}).RouteTLSRaceSkip
	rerouted := runtimeObservationForOP127Test(profileID, "op127-exact-3", base.Unix()-1)
	rerouted.RouteSource = modelRuntimeObservation(&contractv1.RuntimeObservation{
		RouteSource: contractv1.RuntimeRouteSource_RUNTIME_ROUTE_SOURCE_NETPILOT,
	}).RouteSource
	rerouted.RouteOriginalAdapter = "Gateway"
	rerouted.RouteOriginalLeaf = "node-a"
	rerouted.RouteChangeReason = model.RuntimeRouteFallback
	rerouted.RouteGrantSHA256 = "sha256:" + strings.Repeat("a", 64)
	reportRuntimeObservationsForOP127Test(
		t,
		service,
		profileID,
		exactModelProvenance,
		[]model.RuntimeObservation{
			runtimeObservationForOP127Test(profileID, "op127-exact-1", base.Unix()-3),
			yaml,
			rerouted,
		},
	)

	otherProvenance := proto.Clone(
		exactProvenance,
	).(*contractv1.RuntimeEvidenceProvenance)
	otherProvenance.TunnelSession.Ref.OpaqueId = strings.Repeat("d", 64)
	otherModelProvenance := modelRuntimeObservationProvenanceForTest(
		t,
		otherProvenance,
		profileID,
	)
	reportRuntimeObservationsForOP127Test(
		t,
		service,
		profileID,
		otherModelProvenance,
		[]model.RuntimeObservation{
			runtimeObservationForOP127Test(
				profileID,
				"op127-exact-1",
				base.Unix(),
			),
		},
	)

	before, err := service.RuntimeConfig(
		context.Background(),
		model.ListRuntimeConfigRequest{ProfileID: profileID},
	)
	if err != nil {
		t.Fatalf("read OP127 state before listing: %v", err)
	}
	minimum, err := stateVersionMessage(before.StateVersion)
	if err != nil {
		t.Fatalf("map OP127 minimum state version: %v", err)
	}
	owner := runtimeEvidenceOwnerForOP127Test(exactProvenance)
	firstRequest := listRuntimeObservationsEnvelopeForOP127Test(
		base,
		"op127-list-first",
		&contractv1.ListRuntimeObservationsRequest{
			Page: &contractv1.ListRuntimeObservationsRequest_Start{
				Start: &contractv1.ListRuntimeObservationsStart{
					Owner:    owner,
					PageSize: 2,
					MinimumStateVersion: proto.Clone(
						minimum,
					).(*contractv1.StateVersion),
				},
			},
		},
	)
	if firstRequest.GetMutationRef() != nil {
		t.Fatal("OP127 read fixture unexpectedly carries MutationRef")
	}
	firstEnvelope := executeEnvelopeForTest(t, executor, firstRequest)
	if firstEnvelope.GetError() != nil {
		t.Fatalf("OP127 first page failed: %#v", firstEnvelope.GetError())
	}
	first := firstEnvelope.GetExecute().GetListRuntimeObservations()
	if first == nil ||
		len(first.GetObservations()) != 2 ||
		first.GetSourceTotal() != 4 ||
		first.GetMatchedTotal() != 3 ||
		first.GetNextPageToken() == "" ||
		!runtimeObservationSnapshotIDPattern.MatchString(
			first.GetSnapshotId(),
		) ||
		first.GetSnapshotUnixMs() != base.UnixMilli() ||
		first.GetSourceRetentionSaturated() ||
		!proto.Equal(first.GetStateVersion(), minimum) {
		t.Fatalf("OP127 first exact-owner page = %#v", first)
	}
	if !proto.Equal(first.GetOwner(), owner) ||
		first.GetOwner().GetTunnelArtifact().SmartRouting == nil ||
		first.GetOwner().GetTunnelArtifact().GetSmartRouting() {
		t.Fatalf("OP127 first-page owner = %#v, want exact false smart_routing presence", first.GetOwner())
	}
	if got := []string{
		first.GetObservations()[0].GetId(),
		first.GetObservations()[1].GetId(),
	}; !reflect.DeepEqual(got, []string{"op127-exact-3", "op127-exact-2"}) {
		t.Fatalf("OP127 first-page order = %v", got)
	}
	if first.GetObservations()[0].GetRouteSource() != contractv1.RuntimeRouteSource_RUNTIME_ROUTE_SOURCE_NETPILOT ||
		first.GetObservations()[1].GetRouteSource() != contractv1.RuntimeRouteSource_RUNTIME_ROUTE_SOURCE_YAML {
		t.Fatal("OP127 did not retain the observed route source")
	}
	decision := first.GetObservations()[0].GetRouteDecision()
	if got := first.GetObservations()[1].GetRouteDecision().GetTlsRaceSkip(); got != contractv1.RuntimeTLSRaceSkip_RUNTIME_TLS_RACE_SKIP_INCOMPLETE {
		t.Fatal("missing report-to-page skip reason", got)
	}
	if decision.GetOriginalAdapter() != rerouted.RouteOriginalAdapter || decision.GetOriginalLeaf() != rerouted.RouteOriginalLeaf ||
		decision.GetReason() != contractv1.RuntimeRouteChangeReason_RUNTIME_ROUTE_CHANGE_REASON_FALLBACK || decision.GetGrantSha256() != rerouted.RouteGrantSHA256 {
		t.Fatalf("OP127 route decision = %#v", decision)
	}
	assertRuntimeObservationProtoOwnerForOP127Test(
		t,
		first.GetObservations(),
		owner,
	)

	continuationExecutor := &Executor{
		Service: service,
		Now:     func() time.Time { return base.Add(time.Second) },
	}
	secondEnvelope := executeEnvelopeForTest(
		t,
		continuationExecutor,
		listRuntimeObservationsEnvelopeForOP127Test(
			base.Add(time.Second),
			"op127-list-second",
			&contractv1.ListRuntimeObservationsRequest{
				Page: &contractv1.ListRuntimeObservationsRequest_PageToken{
					PageToken: first.GetNextPageToken(),
				},
			},
		),
	)
	if secondEnvelope.GetError() != nil {
		t.Fatalf("OP127 continuation failed: %#v", secondEnvelope.GetError())
	}
	second := secondEnvelope.GetExecute().GetListRuntimeObservations()
	if second == nil ||
		len(second.GetObservations()) != 1 ||
		second.GetObservations()[0].GetId() != "op127-exact-1" ||
		second.GetObservations()[0].GetRouteSource() != contractv1.RuntimeRouteSource_RUNTIME_ROUTE_SOURCE_UNSPECIFIED ||
		second.GetNextPageToken() != "" ||
		second.GetSourceTotal() != first.GetSourceTotal() ||
		second.GetMatchedTotal() != first.GetMatchedTotal() ||
		second.GetSnapshotId() != first.GetSnapshotId() ||
		second.GetSnapshotUnixMs() != first.GetSnapshotUnixMs() ||
		!proto.Equal(second.GetStateVersion(), first.GetStateVersion()) ||
		!proto.Equal(second.GetOwner(), first.GetOwner()) {
		t.Fatalf("OP127 terminal exact-owner page = %#v", second)
	}
	assertRuntimeObservationProtoOwnerForOP127Test(
		t,
		second.GetObservations(),
		owner,
	)

	after, err := service.RuntimeConfig(
		context.Background(),
		model.ListRuntimeConfigRequest{ProfileID: profileID},
	)
	if err != nil {
		t.Fatalf("read OP127 state after listing: %v", err)
	}
	if after.StateVersion != before.StateVersion {
		t.Fatalf(
			"OP127 read mutated state: before=%#v after=%#v",
			before.StateVersion,
			after.StateVersion,
		)
	}

	withMutationRef := proto.Clone(
		firstRequest,
	).(*contractv1.RequestEnvelope)
	withMutationRef.RequestId = stringPointer("op127-list-with-mutation")
	withMutationRef.MutationRef = &contractv1.MutationRef{}
	assertOP127EnvelopeError(
		t,
		executeEnvelopeForTest(t, executor, withMutationRef).GetError(),
		contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
		false,
		"mutation_ref",
	)

	futureMinimum := proto.Clone(minimum).(*contractv1.StateVersion)
	futureMinimum.Generation++
	future := listRuntimeObservationsEnvelopeForOP127Test(
		base,
		"op127-list-future",
		&contractv1.ListRuntimeObservationsRequest{
			Page: &contractv1.ListRuntimeObservationsRequest_Start{
				Start: &contractv1.ListRuntimeObservationsStart{
					Owner:               proto.Clone(owner).(*contractv1.RuntimeEvidenceOwner),
					PageSize:            2,
					MinimumStateVersion: futureMinimum,
				},
			},
		},
	)
	assertOP127EnvelopeError(
		t,
		executeEnvelopeForTest(t, executor, future).GetError(),
		contractv1.ErrorCode_ERROR_CODE_CONFLICT,
		true,
		"list_runtime_observations.start.minimum_state_version",
	)

	forged := listRuntimeObservationsEnvelopeForOP127Test(
		base,
		"op127-list-forged",
		&contractv1.ListRuntimeObservationsRequest{
			Page: &contractv1.ListRuntimeObservationsRequest_PageToken{
				PageToken: "roc1_" + strings.Repeat("A", 32),
			},
		},
	)
	assertOP127EnvelopeError(
		t,
		executeEnvelopeForTest(t, executor, forged).GetError(),
		contractv1.ErrorCode_ERROR_CODE_CONFLICT,
		true,
		"list_runtime_observations.page_token",
	)
}

func TestModelRuntimeObservationPageRequestValidatesSelectorsAndOwner(
	t *testing.T,
) {
	owner := validRuntimeEvidenceOwnerForOP127Test(false)
	minimum := &contractv1.StateVersion{
		Lineage:    "s1:" + strings.Repeat("1", 32),
		Generation: 3,
	}
	request := &contractv1.ListRuntimeObservationsRequest{
		Page: &contractv1.ListRuntimeObservationsRequest_Start{
			Start: &contractv1.ListRuntimeObservationsStart{
				Owner:               proto.Clone(owner).(*contractv1.RuntimeEvidenceOwner),
				PageSize:            appservice.MaxRuntimeObservationPageSize,
				MinimumStateVersion: proto.Clone(minimum).(*contractv1.StateVersion),
			},
		},
	}
	mapped, err := modelRuntimeObservationPageRequest(request)
	if err != nil {
		t.Fatalf("map valid OP127 first page: %v", err)
	}
	wantOwner := model.RuntimeEvidenceOwner{
		ProfileID: owner.GetProfileId(),
		TunnelSession: model.RuntimeEvidenceTunnelSession{
			OpaqueID:      owner.GetTunnelSession().GetRef().GetOpaqueId(),
			Generation:    owner.GetTunnelSession().GetRef().GetGeneration(),
			Revision:      owner.GetTunnelSession().GetRevision(),
			UpdatedUnixMS: owner.GetTunnelSession().GetUpdatedUnixMs(),
		},
		TunnelArtifact: model.RuntimeEvidenceTunnelArtifact{
			ConfigSHA256: owner.GetTunnelArtifact().GetConfigSha256(),
			SourceStateVersion: model.StateVersion{
				Lineage:    owner.GetTunnelArtifact().GetSourceStateVersion().GetLineage(),
				Generation: owner.GetTunnelArtifact().GetSourceStateVersion().GetGeneration(),
			},
			SmartRouting: false,
		},
	}
	if mapped.Owner == nil ||
		!reflect.DeepEqual(*mapped.Owner, wantOwner) ||
		mapped.PageSize != appservice.MaxRuntimeObservationPageSize ||
		mapped.PageToken != "" ||
		mapped.MinimumStateVersion == nil ||
		mapped.MinimumStateVersion.Lineage != minimum.GetLineage() ||
		mapped.MinimumStateVersion.Generation != minimum.GetGeneration() {
		t.Fatalf("mapped OP127 first page = %#v", mapped)
	}

	token := "roc1_" + strings.Repeat("A", 32)
	continuation, err := modelRuntimeObservationPageRequest(
		&contractv1.ListRuntimeObservationsRequest{
			Page: &contractv1.ListRuntimeObservationsRequest_PageToken{
				PageToken: token,
			},
		},
	)
	if err != nil {
		t.Fatalf("map valid OP127 continuation: %v", err)
	}
	if continuation.PageToken != token ||
		continuation.Owner != nil ||
		continuation.PageSize != 0 ||
		continuation.MinimumStateVersion != nil {
		t.Fatalf("mapped OP127 continuation = %#v", continuation)
	}

	assertRequestError := func(
		name string,
		request *contractv1.ListRuntimeObservationsRequest,
		code contractv1.ErrorCode,
		retryable bool,
		field string,
	) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			_, mapErr := modelRuntimeObservationPageRequest(request)
			if mapErr == nil {
				t.Fatal("invalid OP127 request unexpectedly succeeded")
			}
			classified := classifyExecutionError(mapErr)
			if classified.code != code ||
				classified.retryable != retryable ||
				classified.field != field {
				t.Fatalf(
					"OP127 request error = %#v, want code=%s retryable=%t field=%q",
					classified,
					code,
					retryable,
					field,
				)
			}
		})
	}
	assertRequestError(
		"nil request",
		nil,
		contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
		false,
		"list_runtime_observations.page",
	)
	assertRequestError(
		"missing selector",
		&contractv1.ListRuntimeObservationsRequest{},
		contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
		false,
		"list_runtime_observations.page",
	)
	assertRequestError(
		"nil first page",
		&contractv1.ListRuntimeObservationsRequest{
			Page: &contractv1.ListRuntimeObservationsRequest_Start{},
		},
		contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
		false,
		"list_runtime_observations.start",
	)
	assertRequestError(
		"page size too large",
		firstRuntimeObservationPageRequestForOP127Test(
			owner,
			appservice.MaxRuntimeObservationPageSize+1,
			nil,
		),
		contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
		false,
		"list_runtime_observations.start.page_size",
	)
	assertRequestError(
		"invalid minimum state version",
		firstRuntimeObservationPageRequestForOP127Test(
			owner,
			1,
			&contractv1.StateVersion{
				Lineage:    "not-a-lineage",
				Generation: 1,
			},
		),
		contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
		false,
		"list_runtime_observations.start.minimum_state_version",
	)
	assertRequestError(
		"malformed token",
		&contractv1.ListRuntimeObservationsRequest{
			Page: &contractv1.ListRuntimeObservationsRequest_PageToken{
				PageToken: "forged",
			},
		},
		contractv1.ErrorCode_ERROR_CODE_CONFLICT,
		true,
		"list_runtime_observations.page_token",
	)
	assertRequestError(
		"oversized token",
		&contractv1.ListRuntimeObservationsRequest{
			Page: &contractv1.ListRuntimeObservationsRequest_PageToken{
				PageToken: strings.Repeat(
					"x",
					appservice.MaxRuntimeObservationPageTokenBytes+1,
				),
			},
		},
		contractv1.ErrorCode_ERROR_CODE_CONFLICT,
		true,
		"list_runtime_observations.page_token",
	)

	ownerCases := []struct {
		name  string
		field string
		edit  func(*contractv1.RuntimeEvidenceOwner)
	}{
		{
			name:  "missing owner",
			field: "list_runtime_observations.start.owner.profile_id",
			edit:  func(owner *contractv1.RuntimeEvidenceOwner) {},
		},
		{
			name:  "blank profile",
			field: "list_runtime_observations.start.owner.profile_id",
			edit: func(owner *contractv1.RuntimeEvidenceOwner) {
				owner.ProfileId = " "
			},
		},
		{
			name:  "control rune in profile",
			field: "list_runtime_observations.start.owner.profile_id",
			edit: func(owner *contractv1.RuntimeEvidenceOwner) {
				owner.ProfileId = "profile\ninvalid"
			},
		},
		{
			name:  "missing session",
			field: "list_runtime_observations.start.owner.tunnel_session",
			edit: func(owner *contractv1.RuntimeEvidenceOwner) {
				owner.TunnelSession = nil
			},
		},
		{
			name:  "missing session reference",
			field: "list_runtime_observations.start.owner.tunnel_session",
			edit: func(owner *contractv1.RuntimeEvidenceOwner) {
				owner.TunnelSession.Ref = nil
			},
		},
		{
			name:  "zero session identity",
			field: "list_runtime_observations.start.owner.tunnel_session",
			edit: func(owner *contractv1.RuntimeEvidenceOwner) {
				owner.TunnelSession.Ref.OpaqueId = strings.Repeat("0", 64)
			},
		},
		{
			name:  "zero session generation",
			field: "list_runtime_observations.start.owner.tunnel_session",
			edit: func(owner *contractv1.RuntimeEvidenceOwner) {
				owner.TunnelSession.Ref.Generation = 0
			},
		},
		{
			name:  "zero session revision",
			field: "list_runtime_observations.start.owner.tunnel_session",
			edit: func(owner *contractv1.RuntimeEvidenceOwner) {
				owner.TunnelSession.Revision = 0
			},
		},
		{
			name:  "nonpositive session timestamp",
			field: "list_runtime_observations.start.owner.tunnel_session",
			edit: func(owner *contractv1.RuntimeEvidenceOwner) {
				owner.TunnelSession.UpdatedUnixMs = 0
			},
		},
		{
			name:  "missing artifact",
			field: "list_runtime_observations.start.owner.tunnel_artifact",
			edit: func(owner *contractv1.RuntimeEvidenceOwner) {
				owner.TunnelArtifact = nil
			},
		},
		{
			name:  "missing smart routing presence",
			field: "list_runtime_observations.start.owner.tunnel_artifact",
			edit: func(owner *contractv1.RuntimeEvidenceOwner) {
				owner.TunnelArtifact.SmartRouting = nil
			},
		},
		{
			name:  "invalid artifact hash",
			field: "list_runtime_observations.start.owner.tunnel_artifact",
			edit: func(owner *contractv1.RuntimeEvidenceOwner) {
				owner.TunnelArtifact.ConfigSha256 = "sha256:bad"
			},
		},
		{
			name: "missing artifact source version",
			field: "list_runtime_observations.start.owner." +
				"tunnel_artifact.source_state_version",
			edit: func(owner *contractv1.RuntimeEvidenceOwner) {
				owner.TunnelArtifact.SourceStateVersion = nil
			},
		},
	}
	for _, test := range ownerCases {
		t.Run(test.name, func(t *testing.T) {
			var candidate *contractv1.RuntimeEvidenceOwner
			if test.name != "missing owner" {
				candidate = proto.Clone(
					owner,
				).(*contractv1.RuntimeEvidenceOwner)
				test.edit(candidate)
			}
			assertRequestError(
				"rejected",
				firstRuntimeObservationPageRequestForOP127Test(
					candidate,
					1,
					nil,
				),
				contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
				false,
				test.field,
			)
		})
	}
}

func TestRuntimeObservationPageExecutionErrorMapsPublicFailures(
	t *testing.T,
) {
	tests := []struct {
		name      string
		err       error
		code      contractv1.ErrorCode
		retryable bool
		field     string
	}{
		{
			name:      "cancelled",
			err:       context.Canceled,
			code:      contractv1.ErrorCode_ERROR_CODE_CANCELLED,
			retryable: true,
		},
		{
			name:      "deadline",
			err:       context.DeadlineExceeded,
			code:      contractv1.ErrorCode_ERROR_CODE_DEADLINE_EXCEEDED,
			retryable: true,
		},
		{
			name:  "profile not found",
			err:   appservice.ErrProfileNotFound,
			code:  contractv1.ErrorCode_ERROR_CODE_NOT_FOUND,
			field: "list_runtime_observations.start.owner.profile_id",
		},
		{
			name:  "selector",
			err:   appservice.ErrRuntimeObservationPageRequest,
			code:  contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			field: "list_runtime_observations.page",
		},
		{
			name:  "page size",
			err:   appservice.ErrRuntimeObservationPageSize,
			code:  contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			field: "list_runtime_observations.start.page_size",
		},
		{
			name:  "owner",
			err:   appservice.ErrRuntimeObservationOwner,
			code:  contractv1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
			field: "list_runtime_observations.start.owner",
		},
		{
			name:      "owner state",
			err:       appservice.ErrRuntimeObservationOwnerStateVersion,
			code:      contractv1.ErrorCode_ERROR_CODE_CONFLICT,
			retryable: true,
			field: "list_runtime_observations.start.owner." +
				"tunnel_artifact.source_state_version",
		},
		{
			name:      "minimum state",
			err:       appservice.ErrRuntimeObservationMinimumStateVersion,
			code:      contractv1.ErrorCode_ERROR_CODE_CONFLICT,
			retryable: true,
			field: "list_runtime_observations.start." +
				"minimum_state_version",
		},
		{
			name:      "continuation token",
			err:       appservice.ErrRuntimeObservationPageToken,
			code:      contractv1.ErrorCode_ERROR_CODE_CONFLICT,
			retryable: true,
			field:     "list_runtime_observations.page_token",
		},
		{
			name:      "snapshot capacity",
			err:       appservice.ErrRuntimeObservationSnapshotCapacity,
			code:      contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE,
			retryable: true,
			field:     "list_runtime_observations.start.page_size",
		},
		{
			name:  "snapshot too large",
			err:   appservice.ErrRuntimeObservationSnapshotTooLarge,
			code:  contractv1.ErrorCode_ERROR_CODE_FAILED_PRECONDITION,
			field: "list_runtime_observations.start.owner",
		},
		{
			name: "snapshot inconsistent",
			err:  appservice.ErrRuntimeObservationSnapshotInvalid,
			code: contractv1.ErrorCode_ERROR_CODE_INTERNAL,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mapped := runtimeObservationPageExecutionError(
				fmt.Errorf("wrapped OP127 failure: %w", test.err),
			)
			classified := classifyExecutionError(mapped)
			if classified.code != test.code ||
				classified.retryable != test.retryable ||
				classified.field != test.field {
				t.Fatalf(
					"mapped OP127 error = %#v, want code=%s retryable=%t field=%q",
					classified,
					test.code,
					test.retryable,
					test.field,
				)
			}
		})
	}

	unknown := errors.New("unknown OP127 failure")
	if mapped := runtimeObservationPageExecutionError(unknown); !errors.Is(
		mapped,
		unknown,
	) {
		t.Fatalf("unknown OP127 error was not preserved: %v", mapped)
	}
}

func TestRuntimeObservationPageMessageMapsExactOwnerAndSnapshotMetadata(
	t *testing.T,
) {
	page := validRuntimeObservationPageForOP127Test()
	mapped, err := runtimeObservationPageMessage(&page)
	if err != nil {
		t.Fatalf("map valid OP127 response: %v", err)
	}
	if mapped.GetSourceTotal() != uint32(page.SourceTotal) ||
		mapped.GetMatchedTotal() != uint32(page.MatchedTotal) ||
		mapped.GetNextPageToken() != page.NextPageToken ||
		mapped.GetSnapshotId() != page.SnapshotID ||
		mapped.GetSnapshotUnixMs() != page.SnapshotUnixMS ||
		!mapped.GetSourceRetentionSaturated() ||
		mapped.GetOwner().GetProfileId() != page.Owner.ProfileID ||
		mapped.GetOwner().GetTunnelArtifact().SmartRouting == nil ||
		mapped.GetOwner().GetTunnelArtifact().GetSmartRouting() ||
		mapped.GetOwner().GetTunnelSession().GetRef().GetOpaqueId() !=
			page.Owner.TunnelSession.OpaqueID ||
		mapped.GetStateVersion().GetLineage() != page.StateVersion.Lineage ||
		mapped.GetStateVersion().GetGeneration() != page.StateVersion.Generation ||
		len(mapped.GetObservations()) != 1 {
		t.Fatalf("mapped OP127 response = %#v", mapped)
	}
	observation := mapped.GetObservations()[0]
	if observation.GetId() != page.Observations[0].ID ||
		observation.GetProvenance() == nil ||
		observation.GetProvenance().GetProducer() == nil ||
		observation.GetProvenance().GetProducer().GetKind() !=
			contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR ||
		observation.GetProvenance().GetTunnelArtifact().SmartRouting == nil ||
		observation.GetProvenance().GetTunnelArtifact().GetSmartRouting() {
		t.Fatalf("mapped OP127 observation = %#v", observation)
	}

	invalidCases := []struct {
		name string
		edit func(*model.RuntimeObservationPage)
	}{
		{
			name: "negative source total",
			edit: func(page *model.RuntimeObservationPage) {
				page.SourceTotal = -1
			},
		},
		{
			name: "matched exceeds source",
			edit: func(page *model.RuntimeObservationPage) {
				page.MatchedTotal = page.SourceTotal + 1
			},
		},
		{
			name: "matched smaller than page",
			edit: func(page *model.RuntimeObservationPage) {
				page.MatchedTotal = 0
			},
		},
		{
			name: "invalid snapshot identity",
			edit: func(page *model.RuntimeObservationPage) {
				page.SnapshotID = "snapshot"
			},
		},
		{
			name: "invalid snapshot time",
			edit: func(page *model.RuntimeObservationPage) {
				page.SnapshotUnixMS = 0
			},
		},
		{
			name: "invalid continuation token",
			edit: func(page *model.RuntimeObservationPage) {
				page.NextPageToken = "token"
			},
		},
		{
			name: "continuation without remaining records",
			edit: func(page *model.RuntimeObservationPage) {
				page.MatchedTotal = len(page.Observations)
			},
		},
		{
			name: "invalid state version",
			edit: func(page *model.RuntimeObservationPage) {
				page.StateVersion.Generation = 0
			},
		},
		{
			name: "observation outside owner",
			edit: func(page *model.RuntimeObservationPage) {
				page.Observations[0].Provenance.TunnelSession.Revision++
			},
		},
	}
	for _, test := range invalidCases {
		t.Run(test.name, func(t *testing.T) {
			candidate := cloneRuntimeObservationPageForOP127Test(page)
			test.edit(&candidate)
			if _, mapErr := runtimeObservationPageMessage(&candidate); mapErr == nil {
				t.Fatal("invalid OP127 response unexpectedly mapped")
			}
		})
	}
	if _, err := runtimeObservationPageMessage(nil); err == nil {
		t.Fatal("nil OP127 response unexpectedly mapped")
	}
}

func listRuntimeObservationsEnvelopeForOP127Test(
	base time.Time,
	requestID string,
	request *contractv1.ListRuntimeObservationsRequest,
) *contractv1.RequestEnvelope {
	return coreReadEnvelopeForTest(
		base,
		requestID,
		&contractv1.ExecuteRequest{
			Operation: &contractv1.ExecuteRequest_ListRuntimeObservations{
				ListRuntimeObservations: request,
			},
		},
	)
}

func firstRuntimeObservationPageRequestForOP127Test(
	owner *contractv1.RuntimeEvidenceOwner,
	pageSize uint32,
	minimum *contractv1.StateVersion,
) *contractv1.ListRuntimeObservationsRequest {
	return &contractv1.ListRuntimeObservationsRequest{
		Page: &contractv1.ListRuntimeObservationsRequest_Start{
			Start: &contractv1.ListRuntimeObservationsStart{
				Owner:               owner,
				PageSize:            pageSize,
				MinimumStateVersion: minimum,
			},
		},
	}
}

func runtimeEvidenceOwnerForOP127Test(
	provenance *contractv1.RuntimeEvidenceProvenance,
) *contractv1.RuntimeEvidenceOwner {
	return &contractv1.RuntimeEvidenceOwner{
		ProfileId: provenance.GetProfileId(),
		TunnelSession: proto.Clone(
			provenance.GetTunnelSession(),
		).(*contractv1.TunnelSessionCursor),
		TunnelArtifact: proto.Clone(
			provenance.GetTunnelArtifact(),
		).(*contractv1.TunnelArtifactIdentity),
	}
}

func validRuntimeEvidenceOwnerForOP127Test(
	smartRouting bool,
) *contractv1.RuntimeEvidenceOwner {
	return &contractv1.RuntimeEvidenceOwner{
		ProfileId: "profile-op127",
		TunnelSession: &contractv1.TunnelSessionCursor{
			Ref: &contractv1.TunnelSessionRef{
				OpaqueId:   strings.Repeat("a", 64),
				Generation: 2,
			},
			Revision:      3,
			UpdatedUnixMs: 4,
		},
		TunnelArtifact: &contractv1.TunnelArtifactIdentity{
			ConfigSha256: strings.Repeat("b", 64),
			SourceStateVersion: &contractv1.StateVersion{
				Lineage:    "s1:" + strings.Repeat("1", 32),
				Generation: 4,
			},
			SmartRouting: &smartRouting,
		},
	}
}

func modelRuntimeObservationProvenanceForTest(
	t *testing.T,
	provenance *contractv1.RuntimeEvidenceProvenance,
	profileID string,
) *model.RuntimeEvidenceProvenance {
	t.Helper()
	mapped, err := modelRuntimeEvidenceProvenance(
		provenance,
		profileID,
		"test.provenance",
		model.RuntimeEvidenceProducerConnectionMonitor,
	)
	if err != nil {
		t.Fatalf("map OP127 fixture provenance: %v", err)
	}
	return mapped
}

func reportRuntimeObservationsForOP127Test(
	t *testing.T,
	service *appservice.Service,
	profileID string,
	provenance *model.RuntimeEvidenceProvenance,
	observations []model.RuntimeObservation,
) {
	t.Helper()
	result, err := service.ReportRuntimeObservationsWithEvidence(
		context.Background(),
		model.ReportRuntimeObservationRequest{
			EvidenceBatchID: "batch-" + provenance.TunnelSession.OpaqueID[:8],
			ProfileID:       profileID,
			Provenance:      provenance,
			Observations:    observations,
		},
	)
	if err != nil {
		t.Fatalf("seed OP127 runtime observations: %v", err)
	}
	if result.AcceptedCount != len(observations) ||
		result.IgnoredCount != 0 ||
		result.DuplicateCount != 0 {
		t.Fatalf("seed OP127 counts = %#v", result)
	}
}

func runtimeObservationForOP127Test(
	profileID string,
	id string,
	observedAt int64,
) model.RuntimeObservation {
	return model.RuntimeObservation{
		ID:            id,
		ProfileID:     profileID,
		State:         "active",
		Host:          id + ".example",
		Destination:   "192.0.2.10:443",
		Outbound:      "DIRECT",
		OutboundType:  "direct",
		UploadBytes:   10,
		DownloadBytes: 20,
		CreatedAt:     observedAt,
		ObservedAt:    observedAt,
		Suspect:       true,
		Reason:        "OP127 exact-owner fixture",
	}
}

func assertRuntimeObservationProtoOwnerForOP127Test(
	t *testing.T,
	observations []*contractv1.RuntimeObservation,
	owner *contractv1.RuntimeEvidenceOwner,
) {
	t.Helper()
	for index, observation := range observations {
		provenance := observation.GetProvenance()
		if provenance == nil ||
			provenance.GetProfileId() != owner.GetProfileId() ||
			!proto.Equal(
				provenance.GetTunnelSession(),
				owner.GetTunnelSession(),
			) ||
			!proto.Equal(
				provenance.GetTunnelArtifact(),
				owner.GetTunnelArtifact(),
			) {
			t.Fatalf(
				"OP127 observation %d owner = %#v, want %#v",
				index,
				provenance,
				owner,
			)
		}
	}
}

func assertOP127EnvelopeError(
	t *testing.T,
	failure *contractv1.StructuredError,
	code contractv1.ErrorCode,
	retryable bool,
	field string,
) {
	t.Helper()
	if failure == nil ||
		failure.GetCode() != code ||
		failure.GetRetryable() != retryable ||
		len(failure.GetFieldViolations()) != 1 ||
		failure.GetFieldViolations()[0].GetField() != field {
		t.Fatalf(
			"OP127 error = %#v, want code=%s retryable=%t field=%q",
			failure,
			code,
			retryable,
			field,
		)
	}
}

func validRuntimeObservationPageForOP127Test() model.RuntimeObservationPage {
	owner := model.RuntimeEvidenceOwner{
		ProfileID: "profile-op127",
		TunnelSession: model.RuntimeEvidenceTunnelSession{
			OpaqueID:      strings.Repeat("a", 64),
			Generation:    2,
			Revision:      3,
			UpdatedUnixMS: 4,
		},
		TunnelArtifact: model.RuntimeEvidenceTunnelArtifact{
			ConfigSHA256: strings.Repeat("b", 64),
			SourceStateVersion: model.StateVersion{
				Lineage:    "s1:" + strings.Repeat("1", 32),
				Generation: 4,
			},
			SmartRouting: false,
		},
	}
	provenance := &model.RuntimeEvidenceProvenance{
		ProfileID:      owner.ProfileID,
		TunnelSession:  owner.TunnelSession,
		TunnelArtifact: owner.TunnelArtifact,
		Producer: model.RuntimeEvidenceProducerRef{
			OpaqueID:   "rm1:" + strings.Repeat("c", 32),
			Generation: 1,
			Kind:       model.RuntimeEvidenceProducerConnectionMonitor,
		},
	}
	return model.RuntimeObservationPage{
		Owner: owner,
		Observations: []model.RuntimeObservation{{
			ID:            "op127-mapped-observation",
			ProfileID:     owner.ProfileID,
			Provenance:    provenance,
			State:         "closed",
			Host:          "mapped.example",
			Destination:   "192.0.2.10:443",
			Outbound:      "DIRECT",
			OutboundType:  "direct",
			Chain:         []string{"DIRECT"},
			UploadBytes:   10,
			DownloadBytes: 20,
			CreatedAt:     10,
			ObservedAt:    11,
			ClosedAt:      12,
			Suspect:       true,
			Reason:        "mapped",
		}},
		SourceTotal:              3,
		MatchedTotal:             2,
		NextPageToken:            "roc1_" + strings.Repeat("A", 32),
		StateVersion:             model.StateVersion{Lineage: owner.TunnelArtifact.SourceStateVersion.Lineage, Generation: 9},
		SnapshotID:               "ros1_" + strings.Repeat("B", 32),
		SnapshotUnixMS:           1000,
		SourceRetentionSaturated: true,
	}
}

func cloneRuntimeObservationPageForOP127Test(
	page model.RuntimeObservationPage,
) model.RuntimeObservationPage {
	cloned := page
	cloned.Observations = make(
		[]model.RuntimeObservation,
		len(page.Observations),
	)
	for index, observation := range page.Observations {
		cloned.Observations[index] = observation
		cloned.Observations[index].Chain = append(
			[]string(nil),
			observation.Chain...,
		)
		if observation.Provenance != nil {
			provenance := *observation.Provenance
			cloned.Observations[index].Provenance = &provenance
		}
	}
	return cloned
}

func TestSelectionDetailRetainsNativeContextThroughTheWire(t *testing.T) {
	svc, id, _, _ := runtimeHostExecutorForTest(t)
	source := runtimeEvidenceProvenanceForTest(t, svc, id, contractv1.RuntimeEvidenceProducerKind_RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR)
	provenance := modelRuntimeObservationProvenanceForTest(t, source, id)
	for _, enum := range contractv1.RuntimeSelectionDetail_name {
		detail := strings.ToLower(strings.TrimPrefix(enum, "RUNTIME_SELECTION_DETAIL_"))
		row := model.RuntimeObservation{ProfileID: id, Provenance: provenance, ID: "event", RouteOriginalAdapter: "gateway", Network: "tcp", RouteSource: model.RuntimeRouteSourceYAML, RouteCandidateCount: 3, RouteSelectionBasis: "ranked", RouteSelectionDetail: detail}
		if detail == "recent" || detail == "history" || detail == "short_pair" {
			row.RoutePriorDeliveryGapMS = 95
		}
		message, err := runtimeObservationMessage(row, id)
		if err != nil {
			t.Fatal(err)
		}
		data, err := proto.Marshal(message)
		if err != nil {
			t.Fatal(err)
		}
		var decoded contractv1.RuntimeObservation
		if err := proto.Unmarshal(data, &decoded); err != nil {
			t.Fatal(err)
		}
		got := modelRuntimeObservation(&decoded)
		if got.RouteSelectionDetail != row.RouteSelectionDetail || got.RoutePriorDeliveryGapMS != row.RoutePriorDeliveryGapMS {
			t.Fatal(enum, got.RouteSelectionDetail)
		}
	}
}
