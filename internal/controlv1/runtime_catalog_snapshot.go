package controlv1

import (
	"context"
	"errors"
	"time"

	"github.com/seanbao/netpilot/internal/appservice"
	contractv1 "github.com/seanbao/netpilot/internal/contract/gen/netpilot/v1"
	"github.com/seanbao/netpilot/internal/model"
	"github.com/seanbao/netpilot/internal/routing"
)

// OP133's production composition reads live native facts itself. The request's
// artifact is only an expected fence; the separately bound Host owner, actual
// loaded bytes and structural source come from the in-process reader.
func (e *Executor) buildCatalogRouteSnapshot(ctx context.Context, config *model.RuntimeConfig, network *model.RuntimeNetworkContextObservation, artifact string, now time.Time) (appservice.RuntimeRoutePlanSnapshotResult, error) {
	if e.BeforeScopedEnhancementCatalogAdmission != nil {
		if err := ctx.Err(); err != nil {
			return appservice.RuntimeRoutePlanSnapshotResult{}, err
		}
		if err := e.BeforeScopedEnhancementCatalogAdmission(appservice.RuntimeEnhancementSnapshotHookContext(ctx), e.Service); err != nil {
			return appservice.RuntimeRoutePlanSnapshotResult{}, routePlanSnapshotHookError(err)
		}
		if err := ctx.Err(); err != nil {
			return appservice.RuntimeRoutePlanSnapshotResult{}, err
		}
		// A trusted outcome flush may durably advance Core's evidence version.
		// Refuse the stale caller before replacing a native capture; only the
		// Host's next explicit read can supply a fresh CAS, never this hook.
		current, err := e.Service.RuntimeConfig(ctx, model.ListRuntimeConfigRequest{ProfileID: config.ProfileID})
		if err != nil {
			return appservice.RuntimeRoutePlanSnapshotResult{}, err
		}
		if current.StateVersion != config.StateVersion || current.ConfigurationRevision != config.ConfigurationRevision {
			return appservice.RuntimeRoutePlanSnapshotResult{}, appservice.ErrRuntimeCatalogFence
		}
	}
	request := appservice.RuntimeCatalogAdmissionRequest{ProfileID: config.ProfileID,
		ExpectedStateVersion: config.StateVersion, ExpectedConfigurationRevision: config.ConfigurationRevision,
		ExpectedArtifactSHA256: artifact, NowUnixMS: now.UnixMilli()}
	admitted, retained, err := e.Service.ReadRuntimeCatalogSnapshotReference(ctx, request)
	if err != nil {
		// A reload can preserve the artifact but replace the native owner.
		// This read has already withdrawn the stale reference. Only the host
		// may submit a new request against a freshly read configuration.
		if errors.Is(err, appservice.ErrRuntimeCatalogSource) && ctx.Err() == nil {
			return appservice.RuntimeRoutePlanSnapshotResult{}, executionError{
				code: contractv1.ErrorCode_ERROR_CODE_UNAVAILABLE, retryable: true,
				field:   "build_route_plan_snapshot.catalog_reference",
				message: "The previous route catalog was withdrawn. Read current state before retrying.",
			}
		}
		return appservice.RuntimeRoutePlanSnapshotResult{}, err
	}
	var capture appservice.RuntimeCatalogCapture
	if retained == nil {
		capture, err = e.RuntimeCatalogReader.ReadRuntimeRouteCatalog(ctx)
		if err != nil {
			return appservice.RuntimeRoutePlanSnapshotResult{}, err
		}
		if capture.Publication.ArtifactSHA256 != artifact {
			return appservice.RuntimeRoutePlanSnapshotResult{}, appservice.ErrRuntimeCatalogSource
		}
		request.ExpectedOwnerEpoch = capture.Publication.OwnerEpoch
		admitted, err = e.Service.AdmitRuntimeRouteCatalog(ctx, request, e.RuntimeCatalogReader)
		if err != nil {
			return appservice.RuntimeRoutePlanSnapshotResult{}, err
		}
	}
	issued, err := e.Service.BuildRuntimeCatalogRoutePlans(ctx, appservice.RuntimeCatalogPlanRequest{ProfileID: config.ProfileID,
		ExpectedStateVersion: admitted.SourceStateVersion, CatalogIdentitySHA256: admitted.Catalog.IdentitySHA256, NetworkContext: network, NowUnixMS: now.UnixMilli()})
	if err != nil {
		return appservice.RuntimeRoutePlanSnapshotResult{}, err
	}
	snapshot := issued.BaselineSnapshot
	if snapshot.CatalogExecution == nil || !snapshot.DefaultEntryAbsent || snapshot.CatalogExecution.CatalogIdentitySHA256 != admitted.Catalog.IdentitySHA256 {
		return appservice.RuntimeRoutePlanSnapshotResult{}, appservice.ErrRuntimeCatalogFence
	}
	if retained != nil {
		err = retained.Validate(ctx, issued.SourceStateVersion)
	} else {
		err = e.RuntimeCatalogReader.ValidateRuntimeRouteCatalog(ctx, capture.CaptureID, capture.Publication)
	}
	if err != nil {
		return appservice.RuntimeRoutePlanSnapshotResult{}, err
	}
	encoded, err := routing.CanonicalRoutePlanSnapshotBytes(snapshot)
	if err != nil {
		return appservice.RuntimeRoutePlanSnapshotResult{}, err
	}
	return appservice.RuntimeRoutePlanSnapshotResult{ProfileID: issued.ProfileID, SourceStateVersion: issued.SourceStateVersion, Snapshot: snapshot, CanonicalPayload: encoded}, nil
}
