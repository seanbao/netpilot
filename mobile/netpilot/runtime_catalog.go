package netpilot

import (
	"github.com/seanbao/netpilot/internal/appservice"
	"github.com/seanbao/netpilot/internal/runtimecatalog"
	native "github.com/seanbao/netpilot/mobile/mihomo"
)

func newNativeRuntimeCatalogReader() appservice.RuntimeCatalogReader {
	return runtimecatalog.NewReader(runtimecatalog.NativePort{NewEnhancementReviewPort: func() runtimecatalog.EnhancementReviewNativePort {
		return runtimecatalog.EnhancementReviewNativePort(native.NewEnhancementReviewNativePort())
	}, Owner: native.RouteAuthorityOwnerJSON,
		ExecutionSourceValidate:         native.ValidateRuntimeEnhancementExecutionSource,
		RetainedExecutionSourceValidate: native.ValidateInstalledScopedExecutionSource,
		ObservationSourceValidate:       native.ValidateRuntimeEnhancementObservationSource,
		TransferPathRetirements:         native.ReadRuntimeTransferPathRetirementsJSON,
		TargetCaptureRead:               native.ReadRuntimeEnhancementTargetCapture,
		TargetCaptureValidate:           native.ValidateRuntimeEnhancementTargetCapture,
		TargetChoicesRead:               native.ReadRuntimeEnhancementTargetChoices,
		TransferCurrentRead:             native.ReadRuntimeEnhancementTargetTransferCurrent,
		PersistentRepairBinding:         native.ReadRuntimePersistentRepairBinding,
		PersistentRepairInspection:      native.ReadRuntimePersistentRepairInspectionJSON,
		InspectionBegin:                 native.BeginRouteNativeInspectionReadJSON,
		InspectionPage:                  native.ReadRouteNativeInspectionPageJSON,
		InspectionValidate:              native.ValidateRouteNativeInspectionReadJSON,
		Begin:                           native.BeginRouteAuthorityCatalogReadJSON, Page: native.ReadRouteAuthorityCatalogPageJSON, Validate: native.ValidateRouteAuthorityCatalogReadJSON})
}

func newNativeTemporaryTargetReader() appservice.RuntimeTemporaryTargetRouteAuthorityReader {
	base := runtimecatalog.NewTemporaryTargetReader(runtimecatalog.TemporaryTargetNativePort{
		PrepareScoped:        native.PrepareRuntimeTemporaryTargetScoped,
		PrepareComparison:    native.PrepareRuntimeTemporaryTargetScopedComparison,
		PrepareRecord:        native.PrepareRuntimeTemporaryTargetScopedRecord,
		ReadScopedExecution:  native.ReadRuntimeTemporaryTargetScopedExecution,
		ReadScopedComparison: native.ReadRuntimeTemporaryTargetScopedComparison,
		Read:                 native.RuntimeTemporaryTargetRouteAuthorityJSON, Validate: native.ValidateRuntimeTemporaryTargetRouteAuthorityJSON,
		ReadComparison:             native.ReadRuntimeTargetComparisonJSON,
		ReadPersistentRepairSource: native.ReadRuntimePersistentRepairSourceJSON,
		ReadPersistentExecution:    native.RuntimePersistentRepairExecutionJSON, ValidatePersistentExecution: native.ValidateRuntimePersistentRepairExecutionJSON,
		ReadExecution: native.RuntimeTemporaryTargetExecutionJSON, ValidateExecution: native.ValidateRuntimeTemporaryTargetExecutionJSON})
	return runtimecatalog.NewScopedPersistentRepairReader(base, runtimecatalog.ScopedPersistentRepairNativePort{
		ReadSource:     native.ReadRuntimePersistentRepairScopedSource,
		PrepareBinding: native.PrepareRuntimePersistentRepairScopedBinding,
		ReadExecution:  native.ReadRuntimePersistentRepairScopedExecution,
	})
}
