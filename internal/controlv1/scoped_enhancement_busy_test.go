package controlv1

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"google.golang.org/protobuf/proto"
)

func TestScopedControlBusyClassificationRequiresTypedIdentity(t *testing.T) {
	for _, err := range []error{appservice.ErrRuntimeEnhancementControlBusy, fmt.Errorf("trusted composition: %w", appservice.ErrRuntimeEnhancementControlBusy)} {
		failure := classifyExecutionError(err)
		if failure.code != contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE || !failure.retryable || failure.field != "" {
			t.Fatal("generic contention must remain retryable without an OP133 field", failure)
		}
	}
	for _, err := range []error{errors.New(appservice.ErrRuntimeEnhancementControlBusy.Error()), errors.New("scoped enhancement: current committed native execution is unavailable"), appservice.ErrRuntimeCatalogSource} {
		failure := classifyExecutionError(routePlanSnapshotHookError(err))
		if failure.code == contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE || failure.retryable || failure.field != "" {
			t.Fatal("untyped/source failure was guessed to be transient contention", failure)
		}
	}
	unavailable := executionError{code: contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE, retryable: true}
	if routePlanSnapshotHookError(unavailable) != unavailable {
		t.Fatal("unrelated unavailable error was relabeled as OP133 contention")
	}
}

// Real binary OP133 and Core/catalog validation surround the trusted hook seam.
// This proves the control-plane contract, not which branch caused an older run.
func TestScopedCompositionBusyHooksRejectPayloadAndFreshCallerRecovers(t *testing.T) {
	for _, stage := range []string{"preflush", "refresh", "pending_observation"} {
		t.Run(stage, func(t *testing.T) {
			f := newEnhancementControlFixture(t, false)
			review := f.preview(t, f.previewRequest(false))
			confirmed := executeEnvelopeForTest(t, f.e, enhancementControlConfirm(t, review, 996401))
			if confirmed.GetError() != nil || confirmed.GetExecute().GetConfirmEnhancementGrant() == nil {
				t.Fatal("public confirmation did not establish original authority", confirmed)
			}
			config, err := f.svc.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
			if err != nil {
				t.Fatal(err)
			}
			grants, err := f.svc.ReadEnhancementGrants(t.Context(), f.profile)
			if err != nil {
				t.Fatal(err)
			}
			if len(grants.Slots) != 1 || grants.Slots[0].Record == nil || grants.Slots[0].State != model.EnhancementGrantActive {
				t.Fatal("busy authority comparison requires an actual confirmed active slot")
			}
			version, err := stateVersionMessage(config.StateVersion)
			if err != nil {
				t.Fatal(err)
			}
			request := &contractv1.BuildRoutePlanSnapshotRequest{ArtifactSha256: f.reader.catalog.Publication.ArtifactSHA256,
				Context: &contractv1.RuntimePathPlanningContext{ProfileId: f.profile, ExpectedStateVersion: version,
					NetworkContext: &contractv1.RuntimeNetworkContextSnapshot{AndroidNetworkGeneration: 7, Revision: 3,
						Transport:     contractv1.RuntimeNetworkTransport_RUNTIME_NETWORK_TRANSPORT_WIFI,
						Ipv4Available: true, DnsEpoch: 3, RouteEpoch: 3}}}
			originalRequest := proto.Clone(request)
			busy, preflushes, refreshes := true, 0, 0
			f.e.BeforeScopedEnhancementCatalogAdmission = func(context.Context, *appservice.Service) error {
				preflushes++
				if busy && stage != "refresh" {
					if stage == "pending_observation" {
						return appservice.ErrRuntimeEnhancementObservationPending
					}
					return appservice.ErrRuntimeEnhancementControlBusy
				}
				return nil
			}
			f.e.RefreshScopedEnhancements = func(context.Context, *appservice.Service, appservice.RuntimeEnhancementExecutionCollectionRequest, appservice.RuntimeRoutePlanSnapshotResult) error {
				refreshes++
				if busy {
					return fmt.Errorf("trusted refresh: %w", appservice.ErrRuntimeEnhancementControlBusy)
				}
				return nil
			}
			beforeReads := f.reader.catalogReads
			envelope := coreReadEnvelopeForTest(time.Now(), "scoped-control-busy", &contractv1.ExecuteRequest{
				Operation: &contractv1.ExecuteRequest_BuildRoutePlanSnapshot{BuildRoutePlanSnapshot: request}})
			response := executeEnvelopeForTest(t, f.e, envelope)
			if response.GetError().GetCode() != contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE || !response.GetError().GetRetryable() ||
				response.GetExecute() != nil || preflushes != 1 || !proto.Equal(request, originalRequest) {
				t.Fatal("busy hook published a payload, lost retryability or rewrote caller fences", response)
			}
			wantField := "build_route_plan_snapshot.scoped_control_busy"
			if stage == "pending_observation" {
				wantField = "build_route_plan_snapshot.scoped_observations"
			}
			violations := response.GetError().GetFieldViolations()
			if response.GetError().GetOrigin() != contractv1.ErrorOrigin_ERROR_ORIGIN_CORE ||
				len(violations) != 1 || violations[0].GetField() != wantField {
				t.Fatal("missing or ambiguous OP133 retry reason", response.GetError())
			}
			if stage != "refresh" && (f.reader.catalogReads != beforeReads || refreshes != 0) {
				t.Fatal("busy preflush replaced catalog source or reached publication")
			}
			if stage == "refresh" && refreshes != 1 {
				t.Fatal("busy refresh did not reach the validated hook exactly once", refreshes)
			}
			retained, err := f.svc.ReadEnhancementGrants(t.Context(), f.profile)
			if err != nil || retained.ProfileID != grants.ProfileID ||
				retained.ConfigurationRevision != grants.ConfigurationRevision ||
				retained.CollectionRevision != grants.CollectionRevision ||
				!reflect.DeepEqual(retained.Slots, grants.Slots) || !reflect.DeepEqual(retained.SlotRevisions, grants.SlotRevisions) {
				t.Fatal("busy hook changed confirmed authority", err)
			}
			// OP133 may commit derived planning bookkeeping before the refresh
			// hook. That read version is not the immutable grant's revision.
			if retained.SourceStateVersion.Lineage != grants.SourceStateVersion.Lineage ||
				retained.SourceStateVersion.Generation < grants.SourceStateVersion.Generation ||
				retained.SourceStateVersion.Generation-grants.SourceStateVersion.Generation > 2 ||
				(stage != "refresh" && retained.SourceStateVersion != grants.SourceStateVersion) {
				t.Fatal("busy hook violated source version fences")
			}
			fresh, err := f.svc.RuntimeConfig(t.Context(), model.ListRuntimeConfigRequest{ProfileID: f.profile})
			if err != nil || fresh.StateVersion != retained.SourceStateVersion || fresh.ConfigurationRevision != config.ConfigurationRevision || (stage != "refresh" && fresh.StateVersion != config.StateVersion) {
				t.Fatal("busy hook changed configuration or preflush state", err)
			}
			// The caller, not the hook, supplies a freshly read exact CAS.
			request.Context.ExpectedStateVersion, err = stateVersionMessage(fresh.StateVersion)
			if err != nil {
				t.Fatal(err)
			}
			busy = false
			response = executeEnvelopeForTest(t, f.e, envelope)
			if response.GetError() != nil || response.GetExecute().GetBuildRoutePlanSnapshot() == nil || preflushes != 2 ||
				refreshes != map[string]int{"preflush": 1, "refresh": 2, "pending_observation": 1}[stage] {
				t.Fatal("fresh caller could not recover through the unchanged OP133 path", response)
			}
		})
	}
}
