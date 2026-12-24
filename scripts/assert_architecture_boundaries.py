#!/usr/bin/env python3
"""Fail when source dependencies cross NetPilot's intended architecture layers."""

from __future__ import annotations

import json
import posixpath
import re
import sys
import xml.etree.ElementTree as ET
from dataclasses import dataclass
from pathlib import Path


REPOSITORY = Path(__file__).resolve().parents[1]
MODULE = "github.com/seanbao/netpilot/"


@dataclass(frozen=True)
class Violation:
    path: Path
    detail: str

    def render(self, repository: Path) -> str:
        try:
            display = self.path.relative_to(repository)
        except ValueError:
            display = self.path
        return f"{display}: {self.detail}"


# Production packages are deliberately listed. Adding a new Core package requires deciding its
# dependency direction instead of silently allowing it to reach appservice or a platform adapter.
GO_LAYER_IMPORTS: dict[str, frozenset[str]] = {
    "internal/model": frozenset(),
	"internal/routing": frozenset({"internal/model"}),
	"internal/policycatalog": frozenset({"internal/model"}),
    "internal/redaction": frozenset(),
    # Shared bounded DNS observation contracts stay independent of services and platforms.
    "internal/dnsevidence": frozenset(),
    # Repair decisions consume pure route/evidence contracts, never the probe engine.
    "internal/rulerepair": frozenset({"internal/routing"}),
    "internal/targetverify": frozenset({"internal/routing"}),
    # Typed catalog admission transport is above Core and receives native functions by injection.
    # Temporary target authority joins the installed catalog to the native DNS
    # capture's bounded value type; this adds no resolver/network dependency.
    "internal/runtimecatalog": frozenset({"internal/appservice", "internal/routing", "internal/dnsevidence", "internal/rulerepair"}),
    "internal/importer/clash": frozenset({"internal/model", "internal/redaction"}),
    "internal/compiler/mihomo": frozenset({"internal/importer/clash", "internal/model"}),
    "internal/appservice": frozenset(
        {
            "internal/compiler/mihomo",
            "internal/dnsevidence",
            "internal/importer/clash",
            "internal/model",
			"internal/policycatalog",
            "internal/redaction",
			"internal/rulerepair",
			"internal/routing",
        }
    ),
    "internal/controlv1": frozenset(
        {
            "internal/appservice",
            "internal/dnsevidence",
            "internal/contract/gen/netpilot/v1",
            "internal/model",
            "internal/redaction",
			"internal/rulerepair",
			"internal/routing",
        }
    ),
    # The mobile composition root binds the actual native catalog reader to typed Core admission.
    # Core itself still cannot import mobile/mihomo or this transport adapter.
    "mobile/netpilot": frozenset(
        {"internal/appservice", "internal/controlv1", "internal/runtimecatalog", "mobile/mihomo"}
    ),
    # The CLI is a composition root. It may materialize an explicit typed Host
    # execution contract, but the appservice/compiler must never infer one.
    "cmd/netpilot": frozenset(
        {"internal/appservice", "internal/model", "internal/redaction"}
    ),
}

GO_BEHAVIOR_ROOTS = (
    "internal/appservice",
    "internal/compiler",
    "internal/controlv1",
    "internal/importer",
    "internal/model",
	"internal/routing",
	"internal/policycatalog",
    "internal/redaction",
    "internal/dnsevidence",
    "internal/runtimecatalog",
    "internal/rulerepair",
    "internal/targetverify",
)
PURE_DART_SUFFIXES = ("_coordinator.dart", "_planner.dart", "_state.dart")
PURE_DART_FORBIDDEN_IMPORTS = (
    "package:flutter/",
    "dart:io",
    "dart:ui",
    "/bridge/client.dart",
    "/bridge/control_v1_transport.dart",
)
PURE_DART_ALLOWED_IMPORTS: dict[str, frozenset[str]] = {
    # FrameTiming is an observation supplied by Flutter's renderer. The coordinator remains free
    # of widgets, services and platform channels; only this narrow timing type is allowed.
    "diagnostics/ui_session_coordinator.dart": frozenset({"dart:ui"}),
    # This application presentation owner exposes ChangeNotifier state to views; its operations
    # still depend only on typed ports. Widgets, platform services and IO remain forbidden.
    "activity/target_operation_coordinator.dart": frozenset({"package:flutter/foundation.dart"}),
}
FLUTTER_SERVICES_ALLOWED_FILES = frozenset(
    {
        "bridge/client.dart",
        "bridge/control_v1_transport.dart",
    }
)
FLUTTER_ANDROID_HOST_BINDING_ROOT = "platform/android/"
FLUTTER_GENERATED_ROOT = "bridge/gen/"
FLUTTER_ANDROID_HOST_BINDING_IMPORTERS = frozenset({"main.dart"})
FLUTTER_HOST_BINDING_PATTERNS: tuple[tuple[str, re.Pattern[str]], ...] = (
    ("PLATFORM_ANDROID", re.compile(r"\bPLATFORM_ANDROID\b")),
    (
        "NetPilotControlV1BinaryTransport",
        re.compile(r"\bNetPilotControlV1BinaryTransport\s*\("),
    ),
    (
        "NetPilotControlV1Client.production",
        re.compile(r"\bNetPilotControlV1Client\s*\.\s*production\s*\("),
    ),
    ("android-inline", re.compile(r"['\"]android-inline['\"]")),
)
FLUTTER_ANDROID_HOST_BINDING_ALLOWED_DETAILS = frozenset(
    {
        "PLATFORM_ANDROID",
        "NetPilotControlV1BinaryTransport",
        "android-inline",
    }
)
FLUTTER_GENERATED_HOST_BINDING_ALLOWED_DETAILS = frozenset({"PLATFORM_ANDROID"})
FLUTTER_HOST_BINDING_DEFINITION_DETAILS: dict[str, frozenset[str]] = {
    "bridge/control_v1_transport.dart": frozenset(
        {"NetPilotControlV1BinaryTransport"}
    ),
}
PROFILE_LEGACY_STATE_TOKENS = (
    "AppStateView",
    "ProfileAppStateDraft",
    "loadAppState",
    "saveAppState",
    "_appState",
    "_emptyAppState",
)
ANDROID_NAMESPACE = "http://schemas.android.com/apk/res/android"
ANDROID_SENSITIVE_STORAGE_FILES = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidProcessCoreRuntime.kt",
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidSqlitePlatformStateProduction.kt",
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidSqlitePlatformStateStore.kt",
)
RETIRED_RUNTIME_JSON_GO_SYMBOLS: dict[str, tuple[str, ...]] = {
    "mobile/netpilot/netpilot.go": (
        "RuntimeConfig",
        "RuntimePathPlan",
        "ReportMetricSample",
        "ReportRuntimeObservation",
        "UpsertRuntimePolicy",
        "UpsertRuleOverlay",
        "DeleteRuleOverlay",
        "ClearDecisionCache",
        "RestoreDecisionCache",
        "ClearRuntimeDiagnostics",
        "ReconcileExpiredDecisionCaches",
    ),
    "internal/appservice/json_adapters.go": (
        "RuntimeConfigJSON",
        "RuntimePathPlanJSON",
        "ReportMetricSampleJSON",
        "ReportRuntimeObservationJSON",
        "UpsertRuntimePolicyJSON",
        "UpsertRuleOverlayJSON",
        "DeleteRuleOverlayJSON",
        "ClearDecisionCacheJSON",
        "RestoreDecisionCacheJSON",
        "ClearRuntimeDiagnosticsJSON",
        "ReconcileExpiredDecisionCachesJSON",
    ),
}
RETIRED_PROFILE_JOURNAL_JSON_GO_SYMBOLS: dict[str, tuple[str, ...]] = {
    "mobile/netpilot/netpilot.go": (
        "ImportProfile",
        "SaveProfile",
        "ListProfiles",
        "ActivateProfile",
        "RenameProfile",
        "DeleteProfile",
        "ExecuteCoreMutation",
        "QueryCoreMutation",
        "ResumeCoreMutation",
        "ListCoreMutations",
    ),
    "internal/appservice/json_adapters.go": (
        "ImportProfileJSON",
        "SaveProfileJSON",
        "ListProfilesJSON",
        "ActivateProfileJSON",
        "RenameProfileJSON",
        "DeleteProfileJSON",
    ),
    "internal/appservice/mutation_json_adapters.go": (
        "ExecuteCoreMutationJSON",
        "QueryCoreMutationJSON",
        "ResumeCoreMutationJSON",
        "ListCoreMutationsJSON",
    ),
}
RETIRED_CORE_UTILITY_JSON_GO_SYMBOLS: dict[str, tuple[str, ...]] = {
    "mobile/netpilot/netpilot.go": (
        "Initialize",
        "Flush",
        "Close",
        "PrepareTunnelArtifact",
        "RedactText",
    ),
    "internal/appservice/json_adapters.go": (
        "InitializeJSON",
        "PrepareTunnelArtifactJSON",
        "RedactTextJSON",
    ),
    "internal/appservice/state_lifecycle.go": (
        "FlushJSON",
        "CloseJSON",
    ),
}
RETIRED_CORE_UTILITY_JSON_KOTLIN_METHODS = (
    "initialize",
    "flush",
    "close",
    "prepareTunnelArtifact",
    "redactText",
)
RETIRED_RUNTIME_JSON_KOTLIN_METHODS = (
    "runtimeConfig",
    "upsertRuntimePolicy",
    "upsertRuleOverlay",
    "deleteRuleOverlay",
    "clearDecisionCache",
    "restoreDecisionCache",
    "clearRuntimeDiagnostics",
)
RETIRED_RUNTIME_HOST_JSON_KOTLIN_METHODS = (
    "runtimePathPlan",
    "reportMetricSample",
    "reportRuntimeObservation",
)
RETIRED_DIRECT_RUNTIME_SERVICE_METHODS = (
    "UpsertRuntimePolicy",
    "UpsertRuleOverlay",
    "DeleteRuleOverlay",
    "ClearDecisionCache",
    "RestoreDecisionCache",
    "ClearRuntimeDiagnostics",
)
RETIRED_RUNTIME_MODEL_DTOS = (
    "UpsertRuntimePolicyRequest",
    "UpsertRuleOverlayRequest",
    "DeleteRuleOverlayRequest",
    "ClearDecisionCacheRequest",
    "RestoreDecisionCacheRequest",
)
RETIRED_FLUTTER_TUNNEL_STATUS_SHIMS = (
    "fromDynamicDiagnostics",
    "withTypedCore",
)
RETIRED_FLUTTER_TUNNEL_STATUS_SHIM_FILE = "bridge/models/tunnel_typed_core.dart"
ANDROID_TUNNEL_SOURCE_ROOT = "ui/flutter/android/app/src/main"
ANDROID_VPN_SERVICE_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/NetpilotVpnService.kt"
)
ANDROID_VPN_SERVICE_FRAMEWORK_START_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidVpnServiceFrameworkStart.kt"
)
ANDROID_VPN_SERVICE_DURABLE_ADMISSION_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidVpnServiceDurableAdmission.kt"
)
ANDROID_VPN_SERVICE_INSTANCE_COMPOSITION_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidVpnServiceInstanceCompositionHandle.kt"
)
ANDROID_VPN_SERVICE_CLEANUP_PROCESS_OWNER_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidVpnServiceCleanupProcessOwner.kt"
)
ANDROID_VPN_FRAMEWORK_HOST_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidVpnServiceFrameworkHost.kt"
)
ANDROID_VPN_NOTIFICATION_CONTROLLER_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidVpnNotificationController.kt"
)
ANDROID_VPN_NOTIFICATION_STOP_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidVpnNotificationStop.kt"
)
ANDROID_VPN_NOTIFICATION_STOP_TARGET_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidVpnNotificationStopTarget.kt"
)
ANDROID_VPN_NOTIFICATION_STOP_SERVICE_FLOW_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidVpnNotificationStopServiceFlow.kt"
)
ANDROID_VPN_SERVICE_NOTIFICATION_START_COORDINATOR_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidVpnServiceNotificationStartCoordinator.kt"
)
ANDROID_VPN_SERVICE_START_ID_FENCE_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidVpnServiceStartIdFence.kt"
)
ANDROID_PLATFORM_NOTIFICATION_RECEIPT_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidPlatformNotificationReceipt.kt"
)
ANDROID_PLATFORM_NOTIFICATION_REQUEST_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidPlatformPublishNotificationOutboxWorker.kt"
)
ANDROID_VPN_NOTIFICATION_RECEIPT_INSTRUMENTED_TEST_SOURCE = (
    "ui/flutter/android/app/src/androidTest/kotlin/app/netpilot/android/"
    "AndroidVpnNotificationReceiptInstrumentedTest.kt"
)
ANDROID_VPN_NOTIFICATION_STOP_INTENT_INSTRUMENTED_TEST_SOURCE = (
    "ui/flutter/android/app/src/androidTest/kotlin/app/netpilot/android/"
    "AndroidVpnNotificationStopIntentInstrumentedTest.kt"
)
ANDROID_VPN_SERVICE_OWNER_FENCE_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidVpnServiceOwnerFence.kt"
)
ANDROID_VPN_SERVICE_DURABLE_LIFECYCLE_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidVpnServiceDurableLifecycleCoordinator.kt"
)
ANDROID_DURABLE_RECOVERY_WAKE_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidPlatformDurableRecoveryWake.kt"
)
ANDROID_DURABLE_RECOVERY_DEADLINE_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidPlatformDurableRecoveryDeadlineWatchdog.kt"
)
ANDROID_DURABLE_RECOVERY_DEADLINE_TAKEOVER_OWNER_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidPlatformDurableRecoveryDeadlineTakeoverOwner.kt"
)
ANDROID_DURABLE_RECOVERY_TAKEOVER_BARRIER_POLICY_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidPlatformDurableRecoveryTakeoverBarrierPolicy.kt"
)
ANDROID_DIRECT_RECOVERY_WORK_MANAGER_BARRIER_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidPlatformDirectRecoveryWorkManagerBarrier.kt"
)
ANDROID_DIRECT_RECOVERY_WORK_MANAGER_OWNER_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidNetpilotDirectRecoveryWorkManagerBarrier.kt"
)
ANDROID_BOUNDED_ASYNC_LANES_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidBoundedAsyncLanes.kt"
)
ANDROID_STATE_PROCESS_RUNTIME_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidPlatformStateProcessRuntime.kt"
)
ANDROID_PLATFORM_STATE_REPOSITORY_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidPlatformStateRepository.kt"
)
ANDROID_HOST_MUTATION_OPERATIONS_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidControlV1PlatformHostMutationOperations.kt"
)
ANDROID_OUTBOX_CLAIM_COORDINATOR_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidPlatformOutboxClaimCoordinator.kt"
)
ANDROID_START_PREPARE_OUTBOX_WORKER_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidPlatformStartPrepareOutboxWorker.kt"
)
ANDROID_RELOAD_PREPARE_OUTBOX_WORKER_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidPlatformReloadPrepareOutboxWorker.kt"
)
ANDROID_RESERVED_STOP_PROMOTER_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidReservedStopPromoter.kt"
)
ANDROID_VPN_PERMISSION_SETTLEMENT_WORKER_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidPlatformVpnPermissionResultSettlementWorker.kt"
)
ANDROID_NOTIFICATION_SETTLEMENT_WORKER_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidPlatformPublishNotificationOutboxWorker.kt"
)
ANDROID_DURABLE_OUTBOX_RECONCILER_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidPlatformDurableOutboxReconciler.kt"
)
ANDROID_DURABLE_OUTBOX_AUTHORITATIVE_ADAPTERS_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidPlatformDurableOutboxAuthoritativeAdapters.kt"
)
ANDROID_NATIVE_OUTBOX_WORKER_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidPlatformNativeOutboxWorker.kt"
)
ANDROID_CORE_RUNTIME_COMMIT_STAGER_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidCoreRuntimeCommitStager.kt"
)
ANDROID_CORE_RUNTIME_SNAPSHOT_RECONCILE_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidCoreRuntimeSnapshotReconcile.kt"
)
ANDROID_DECISION_CACHE_EXPIRY_COORDINATOR_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidDecisionCacheExpiryCoordinator.kt"
)
ANDROID_IDLE_NATIVE_RUNTIME_RECOVERY_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidPlatformIdleNativeRuntimeRecovery.kt"
)
ANDROID_DURABLE_AUTHORITY_RECOVERY_SINGLE_FLIGHT_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidPlatformDurableAuthorityRecoverySingleFlight.kt"
)
ANDROID_PERMISSION_READY_RESCAN_OWNER_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidPlatformPermissionReadyRescanOwner.kt"
)
ANDROID_PROCESS_OUTBOX_EXECUTION_OWNER_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidPlatformProcessOutboxExecutionOwner.kt"
)
ANDROID_ASYNC_OUTBOX_CLAIM_WORKER_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidPlatformAsyncOutboxClaimWorker.kt"
)
ANDROID_OUTBOX_RECONCILIATION_SCHEDULER_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidPlatformDurableOutboxReconciliationScheduler.kt"
)
ANDROID_APPLICATION_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/NetpilotApplication.kt"
)
ANDROID_DURABLE_RECOVERY_TAKEOVER_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidDurableRecoveryForegroundTakeoverCoordinator.kt"
)
ANDROID_VPN_SERVICE_RECOVERY_START_OWNER_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidVpnServiceDurableRecoveryStartOwner.kt"
)
ANDROID_OUTBOX_PUMP_SOURCE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidPlatformOutboxPump.kt"
)
ANDROID_VPN_SERVICE_RETIRED_INDEPENDENT_CAPABILITY_FIELDS = (
    "durableProcessComposition",
    "durableNativeLedgerCoordinator",
    "durableRecoveryWakeScheduler",
    "durableServiceExecutorOwner",
)
ANDROID_VPN_SERVICE_PHYSICAL_ABANDON_STATES = frozenset(
    {
        "Pending",
        "Accepted",
        "Running",
        "Succeeded",
        "Failed",
    }
)
ANDROID_VPN_SERVICE_INGRESS_PROTECTED_MARKERS = (
    "AndroidNetpilotTunnelTransitions.call(",
    "requireDurableServiceAuthority(",
    "acquireDurableServiceComposition(",
    "snapshotAuthority(",
    "handleDurableDispatchOnActor(",
    "handleDurableRecoveryOnActor(",
)
ANDROID_FORBIDDEN_TUNNEL_SYMBOLS = (
    "AndroidTunnelCoreBridge",
    "AndroidSingBoxConfigCompiler",
)
RETIRED_ANDROID_VPN_RUNTIME_OWNER_PATTERNS: dict[str, str] = {
    "AndroidVpnIntentCodec": r"\bAndroidVpnIntentCodec\b",
    "AndroidVpnServiceStartEntry.Legacy": (
        r"\bAndroidVpnServiceStartEntry\s*\.\s*Legacy\b"
    ),
    "AndroidVpnServiceControlMode.Legacy": (
        r"\bAndroidVpnServiceControlMode\s*\.\s*Legacy\b"
    ),
    "AndroidTunnelSessionRepository": r"\bAndroidTunnelSessionRepository\b",
    "AndroidVpnStartCommandPlanner": r"\bAndroidVpnStartCommandPlanner\b",
    "AndroidVpnTunnelStartPlanner": r"\bAndroidVpnTunnelStartPlanner\b",
    "AndroidRuntimeReloadScheduler": r"\bAndroidRuntimeReloadScheduler\b",
    "AndroidRuntimeReloadApplier": r"\bAndroidRuntimeReloadApplier\b",
    "AndroidRuntimeReloadFailCloser": r"\bAndroidRuntimeReloadFailCloser\b",
    "AndroidServiceReloadPlanner": r"\bAndroidServiceReloadPlanner\b",
    "AndroidServiceReloadCoordinator": r"\bAndroidServiceReloadCoordinator\b",
    "AndroidVpnForegroundSessionBinding": r"\bAndroidVpnForegroundSessionBinding\b",
    "RuntimeReloadStatus": r"\bRuntimeReloadStatus\b",
    "legacy sticky restart telemetry": (
        r"[\"']vpn_service_sticky_restart_(?:count|last_at)[\"']"
    ),
    "legacy runtime reload telemetry": (
        r"[\"']runtime_reload_(?:pending|queued|coalesced|executed)[\"']"
    ),
    "AndroidBlockingNativeOperationRunner": r"\bAndroidBlockingNativeOperationRunner\b",
    "AndroidBoundedNativeCleanup": r"\bAndroidBoundedNativeCleanup\b",
    "AndroidNativeOperationTimeoutPlanner": r"\bAndroidNativeOperationTimeoutPlanner\b",
    "AndroidTunnelStartPreparer": r"\bAndroidTunnelStartPreparer\b",
    "AndroidVpnPermissionProcessState": r"\bAndroidVpnPermissionProcessState\b",
    "AndroidVpnPermissionRecoveryRead": r"\bAndroidVpnPermissionRecoveryRead\b",
    "AndroidVpnPermissionResumeOwner": r"\bAndroidVpnPermissionResumeOwner\b",
    "AndroidVpnPermissionRequestRegistry": r"\bAndroidVpnPermissionRequestRegistry\b",
    "AndroidVpnPermissionResumeDecision": r"\bAndroidVpnPermissionResumeDecision\b",
    "AndroidVpnPermissionResumePlanner": r"\bAndroidVpnPermissionResumePlanner\b",
    "PathRuntimeReloader": r"\bPathRuntimeReloader\b",
    "shouldReloadForProbe": r"\bshouldReloadForProbe\b",
    "AndroidPlatformStateAdmissionException": r"\bAndroidPlatformStateAdmissionException\b",
    "AndroidTunnelSessionQuarantine": r"\bAndroidTunnelSessionQuarantine\b",
    "AndroidTunnelSessionRecoveryResult": r"\bAndroidTunnelSessionRecoveryResult\b",
    "AndroidRuntimeMonitorDecision": r"\bAndroidRuntimeMonitorDecision\b",
    "runtime monitor onDecisionChanged callback": r"\bonDecisionChanged\b",
    "runtime monitor publishDecisionIfCurrent callback": (
        r"\bpublishDecisionIfCurrent\b"
    ),
    "VPN statusMap compatibility wrapper": (
        r"\bfun\s+statusMap\s*\([^)]*\)\s*(?::\s*Map<[^>]+>)?\s*=\s*"
        r"(?:AndroidVpnProcessController\s*\.\s*)?(?:statusMap|volatileStatusMap)\s*\(|"
        r"\bAndroidVpnProcessController\s*\.\s*statusMap\s*\(|"
        r"\bNetpilotVpnService\s*\.\s*statusMap\s*\("
    ),
    "UnsupportedAndroidControlV1UiTelemetryOperations": (
        r"\bUnsupportedAndroidControlV1UiTelemetryOperations\b"
    ),
}
RETIRED_COMPILE_ENTRYPOINTS = {
    "mobile/netpilot/netpilot.go": r"\bfunc\s+CompileProfile\s*\(",
    "internal/appservice/json_adapters.go": r"\bfunc\s+CompileProfileJSON\s*\(",
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidLegacyControlBindings.kt": r"\bcompileProfile\b",
    "ui/flutter/lib/bridge/netpilot_bridge.dart": r"Future<CompileResultView>\s+compileProfile\s*\(",
    "ui/flutter/lib/bridge/mock_bridge/mock_dispatch.dart": r"method\s*==\s*['\"]compileProfile['\"]",
}
RETIRED_ANDROID_PLATFORM_STATE_SYMBOLS = (
    "AndroidPlatformStateBytes",
    "AndroidAtomicPlatformStateBytes",
    "AndroidPlatformStateBootstrap",
    "AndroidNetpilotPlatformState",
    "AndroidNetpilotSqlitePlatformState",
    "AndroidPlatformStateCommitCandidate",
    "AndroidPlatformStateArtifactCommit",
    "AndroidHostVpnPermissionCallbackJournal",
    "AndroidRepositoryControlV1HostMutationExecutor",
    "AndroidHostMutationExecutorSupport",
    "AndroidPlatformSessionSystemPolicy",
    "AndroidAppStateStore",
    "AndroidActivityVpnPermissionFlow",
    "AndroidActivityVpnPermissionActivityResult",
    "AndroidPlatformThreadHandoffOutboxClaimHandler",
    "AndroidPlatformStateEnvelopeCodec",
    "AndroidTunnelSessionCodec",
)
RETIRED_PRE_SQLITE_IMPORT_FILES = (
    "AndroidAtomicFileSupport.kt",
    "AndroidLegacyTunnelSessionFile.kt",
    "AndroidLegacyTunnelSessionReader.kt",
    "AndroidLegacyPlatformStateSnapshot.kt",
    "AndroidPlatformStateMigration.kt",
    "AndroidPlatformStateLegacyImport.kt",
    "AndroidPlatformStateProductionLegacyCandidate.kt",
    "AndroidPlatformStateProductionLegacySource.kt",
    "AndroidVpnPermissionRequestJournal.kt",
    "AndroidPlatformStateEnvelopeCodec.kt",
    "AndroidTunnelSessionCodec.kt",
)
RETIRED_PRE_SQLITE_IMPORT_PATTERNS: dict[str, str] = {
    "AndroidPlatformStateLegacyImport": r"\bAndroidPlatformStateLegacyImport\w*\b",
    "AndroidPlatformStateProductionLegacy": r"\bAndroidPlatformStateProductionLegacy\w*\b",
    "AndroidLegacyTunnelSession": r"\bAndroidLegacyTunnelSession\w*\b",
    "AndroidLegacyPlatformStateSnapshot": r"\bAndroidLegacyPlatformStateSnapshot\b",
    "AndroidPlatformStateMigration": r"\bAndroidPlatformStateMigration\w*\b",
    "AndroidVpnPermissionRequestJournal": r"\bAndroidVpnPermissionRequestJournal\w*\b",
    "AndroidSharedPreferencesVpnPermissionJournalBackend": (
        r"\bAndroidSharedPreferencesVpnPermissionJournalBackend\b"
    ),
    "legacy tunnel AtomicFile name": r"[\"']netpilot-tunnel-session-v1\.json[\"']",
    "legacy VPN permission journal key": r"[\"']vpn_permission_request_journal_v1[\"']",
    "production AtomicFile store": (
        r"(?:\bimport\s+android\.util\.AtomicFile\b|\bAtomicFile\s*\()"
    ),
}
RETIRED_ANDROID_LEGACY_LIFECYCLE_METHODS = (
    "loadAppState",
    "saveAppState",
    "recoverTunnelSession",
    "applyImportedRules",
    "startTunnel",
    "stopTunnel",
    "reportUiHeartbeat",
    "reportUiSessionEnd",
)
RETIRED_PATH_PROBE_LEGACY_FILE = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "LegacyPathProbeJsonAdapter.kt"
)
PATH_PROBE_ANDROID_LEGACY_TOKENS: dict[str, tuple[str, ...]] = {
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidLegacyControlBindings.kt": ('"probePaths"',),
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/MainActivity.kt": (
        "pathProbeExecutor",
        "NetpilotPathDiagnostics::probePaths",
    ),
}
ACTIVITY_REQUEST_LEGACY_TOKENS: dict[str, tuple[str, ...]] = {
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidLegacyControlBindings.kt": (
        '"openAppSettings"',
        '"openBatteryOptimizationSettings"',
        '"ensureNotificationPermission"',
        '"exportDiagnostics"',
        '"pickProfileFile"',
    ),
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidActivityExternalRequestFlow.kt": (
        "fun ensureNotificationPermission(",
        "fun openAppSettings(",
        "fun openBatteryOptimizationSettings(",
        "fun onRequestPermissionsResult(",
        "notificationPermissionRequired",
        "hasNotificationPermission",
        "fun exportDiagnostics(",
        "REQUEST_DIAGNOSTICS_EXPORT",
        "fun pickProfileFile(",
        "REQUEST_PROFILE_FILE",
    ),
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidActivityExternalRequestHost.kt": (
        "requestNotificationPermission",
        "launchSettings(",
        "notificationPermissionRequired",
        "hasNotificationPermission",
        "launchDiagnosticsExport(",
        "writeDiagnosticsDocument(",
        "launchProfilePicker(",
        "readProfileDocument(",
    ),
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/MainActivity.kt": (
        "externalRequests::openAppSettings",
        "externalRequests::openBatteryOptimizationSettings",
        "externalRequests::ensureNotificationPermission",
        "externalRequests.notificationPermissionStatusMap",
        "externalRequests.onRequestPermissionsResult",
        "externalRequests::exportDiagnostics",
        "externalRequests::pickProfileFile",
        "MethodChannel(flutterEngine.dartExecutor.binaryMessenger, CHANNEL)",
    ),
    "ui/flutter/lib/bridge/mock_bridge/mock_dispatch.dart": (
        "method == 'ensureNotificationPermission'",
        "method == 'openAppSettings'",
        "method == 'openBatteryOptimizationSettings'",
        "method == 'exportDiagnostics'",
        "method == 'pickProfileFile'",
    ),
    "ui/flutter/lib/bridge/models/tunnel_models.dart": (
        "android_pending_notification_permission_request",
        "androidPendingNotificationPermissionRequest",
        "android_pending_diagnostics_export_request",
        "androidPendingDiagnosticsExportRequest",
        "android_pending_profile_file_request",
        "androidPendingProfileFileRequest",
        "android_pending_request_timeout_count",
        "androidPendingRequestTimeoutCount",
    ),
    "scripts/android-startup-diagnostics.sh": (
        "android_pending_notification_permission_request",
        "android_pending_diagnostics_export_request",
        "android_pending_profile_file_request",
        "android_pending_request_timeout_count",
    ),
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidExternalRequestCoordinator.kt": (
        "AndroidDiagnosticsExportDraft",
        "ProfileFile",
    ),
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidPendingExternalRequestDiagnostics.kt": (
        "DiagnosticsExport(",
        '"diagnostics_export"',
        "ProfileFile(",
        '"profile_file"',
    ),
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidDocumentRequestPlanner.kt": (
        "diagnosticsExport(",
        "diagnosticsFileName(",
        "profileFilePicker(",
    ),
    "ui/flutter/lib/bridge/netpilot_bridge.dart": (
        "_invokeOrMock",
        "NetPilotBridgeTransport",
    ),
    "ui/flutter/lib/bridge/client.dart": (
        "NetPilotBridgeTransport",
        "decodeBridgeData",
        "MethodChannel('netpilot/control')",
    ),
}
ANDROID_LEGACY_LIFECYCLE_ENTRY_FILES = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidLegacyControlBindings.kt",
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/MainActivity.kt",
)
ANDROID_PLATFORM_STATE_PRODUCTION_ROOT = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/MainActivity.kt"
)
ANDROID_PLATFORM_STATE_COMPOSITION_ROOT = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidMainActivityComposition.kt"
)
ANDROID_PLATFORM_STATE_PRODUCTION_MARKERS: dict[str, tuple[str, ...]] = {
    ANDROID_PLATFORM_STATE_PRODUCTION_ROOT: (
        "vpnPermissionLifecycle.frameworkCreated(generation)",
        "vpnPermissionLifecycle.captureCallback",
    ),
    ANDROID_PLATFORM_STATE_COMPOSITION_ROOT: (
        "AndroidControlV1DeferredProductionBindings {",
        "AndroidNetpilotPlatformStateProcessRuntime.acquire",
        "platformState = platformState",
        "activityDiagnosticsOwner = lazy",
        "diagnosticsExecutor.execute",
        "AndroidCoreRuntimeCommitStager(",
        "adaptiveRoutingEffectRouter.route(commit)",
    ),
}
ANDROID_PLATFORM_STATE_PRODUCTION_FORBIDDEN = (
    "NetpilotVpnService.statusMap",
    "rearmRuntimeApplyForProcessWithoutService",
    "AndroidNetpilotCoreRuntimeReconciler",
)
ANDROID_PLATFORM_STATE_MAIN_THREAD_IO_FORBIDDEN = (
    "private val platformStateComposition by lazy",
    "platformStateComposition.permissionRegistry",
    "stagedVpnPermission",
    "activeVpnPermission",
    ".attachment.resume()",
    ".attachment.captureCallback(",
    "platformStateComposition.repository.snapshotAuthority()",
    "NetpilotRuntime.setup(applicationContext)",
)
ANDROID_PLATFORM_STATE_BASE_SQLITE_ACCESS = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidPlatformStateSqliteDataAccess.kt"
)
ANDROID_PLATFORM_STATE_STORE_ROWS = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidPlatformStateStoreRows.kt"
)
ANDROID_PLATFORM_STATE_AUTHORITY_SQLITE_ACCESS = (
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidPlatformStateAuthoritySqliteDataAccess.kt"
)


def _kotlin_function_body(source: str, signature: str) -> str | None:
    """Return one brace-balanced Kotlin function body for narrow architecture checks."""

    start = source.find(signature)
    if start < 0:
        return None
    opening = source.find("{", start)
    if opening < 0:
        return None
    depth = 0
    for index in range(opening, len(source)):
        character = source[index]
        if character == "{":
            depth += 1
        elif character == "}":
            depth -= 1
            if depth == 0:
                return source[opening + 1:index]
    return None


def _mask_kotlin_non_code(
    source: str, *, mask_literals: bool = True, mask_go_raw_strings: bool = False,
) -> str:
    """Mask Kotlin comments and, optionally, literals while preserving offsets and newlines."""

    masked = list(source)

    def blank(start: int, end: int) -> None:
        for index in range(start, end):
            if masked[index] not in ("\n", "\r"):
                masked[index] = " "

    index = 0
    while index < len(source):
        if source.startswith("//", index):
            end = source.find("\n", index + 2)
            if end < 0:
                end = len(source)
            blank(index, end)
            index = end
            continue
        if source.startswith("/*", index):
            start = index
            depth = 1
            index += 2
            while index < len(source) and depth > 0:
                if source.startswith("/*", index):
                    depth += 1
                    index += 2
                elif source.startswith("*/", index):
                    depth -= 1
                    index += 2
                else:
                    index += 1
            blank(start, index)
            continue
        if source.startswith('"""', index):
            start = index
            end = source.find('"""', index + 3)
            index = len(source) if end < 0 else end + 3
            if mask_literals:
                blank(start, index)
            continue
        if mask_go_raw_strings and source[index] == "`":
            start = index
            end = source.find("`", index + 1)
            index = len(source) if end < 0 else end + 1
            if mask_literals:
                blank(start, index)
            continue
        if source[index] in ('"', "'"):
            quote = source[index]
            start = index
            index += 1
            while index < len(source):
                if source[index] == "\\":
                    index = min(index + 2, len(source))
                    continue
                index += 1
                if source[index - 1] == quote:
                    break
            if mask_literals:
                blank(start, index)
            continue
        index += 1
    return "".join(masked)


def _kotlin_balanced_end(masked: str, opening: int, opener: str, closer: str) -> int | None:
    depth = 0
    for index in range(opening, len(masked)):
        character = masked[index]
        if character == opener:
            depth += 1
        elif character == closer:
            depth -= 1
            if depth == 0:
                return index
    return None


def _kotlin_named_type_scope(source: str, name: str) -> str | None:
    """Return one named Kotlin class/object declaration, including its header and body."""

    masked = _mask_kotlin_non_code(source)
    match = re.search(
        rf"\b(?:class|object|interface|fun\s+interface)\s+{re.escape(name)}\b",
        masked,
    )
    if match is None:
        return None
    parenthesis_depth = 0
    bracket_depth = 0
    for index in range(match.end(), len(masked)):
        character = masked[index]
        if character == "(":
            parenthesis_depth += 1
        elif character == ")":
            parenthesis_depth = max(0, parenthesis_depth - 1)
        elif character == "[":
            bracket_depth += 1
        elif character == "]":
            bracket_depth = max(0, bracket_depth - 1)
        elif character == "{" and parenthesis_depth == 0 and bracket_depth == 0:
            end = _kotlin_balanced_end(masked, index, "{", "}")
            return None if end is None else source[match.start():end + 1]
    return None


def source_code_tokens(source: str) -> tuple[str, ...]:
    """Code/literal tokens, ignoring formatting and comments (not literal text).

    This is a narrow structural source check, not a Dart/Kotlin parser. Runtime
    behavior remains covered by widget/coordinator tests and mutation tests.
    """
    code = _mask_kotlin_non_code(source, mask_literals=False)
    return tuple(re.findall(r"\"(?:\\.|[^\"\\])*\"|'(?:\\.|[^'\\])*'|[A-Za-z_$][\w$]*|[0-9]+|[^\s]", code))


def source_contains_tokens(source: str, fragment: str) -> bool:
    tokens = source_code_tokens(source)
    expected = source_code_tokens(fragment)
    return bool(expected) and any(
        tokens[index:index + len(expected)] == expected
        for index in range(len(tokens) - len(expected) + 1)
    )


def source_named_argument_tokens(call_scope: str) -> dict[str, tuple[str, ...]]:
    """Read direct named arguments; nested calls cannot lend a sibling property."""
    arguments: dict[str, tuple[str, ...]] = {}
    tokens = source_code_tokens(call_scope)
    start = 0
    depth = 0
    for index, token in enumerate((*tokens, ",")):
        if token in ("(", "[", "{"):
            depth += 1
        elif token in (")", "]", "}"):
            depth -= 1
        elif token == "," and depth == 0:
            argument = tokens[start:index]
            if len(argument) >= 3 and argument[1] == ":":
                name = argument[0]
                if name in arguments:
                    return {}  # Duplicate ownership declarations are invalid.
                arguments[name] = argument[2:]
            start = index + 1
    return arguments


def source_call_scopes(source: str, name: str) -> list[str]:
    """Balanced argument scopes keep adjacent widgets from lending invariants."""
    masked = _mask_kotlin_non_code(source)
    scopes: list[str] = []
    for match in re.finditer(rf"\b{re.escape(name)}\s*\(", masked):
        opening = masked.find("(", match.start(), match.end())
        end = _kotlin_balanced_end(masked, opening, "(", ")")
        if end is not None:
            scopes.append(source[opening + 1:end])
    return scopes


def _named_brace_scope(source: str, declaration: str) -> str | None:
    """Return a simple named declaration with its brace-balanced body."""

    masked = _mask_kotlin_non_code(source)
    match = re.search(declaration, masked)
    if match is None:
        return None
    opening = masked.find("{", match.end())
    if opening < 0:
        return None
    end = _kotlin_balanced_end(masked, opening, "{", "}")
    return None if end is None else source[match.start():end + 1]


def _dart_named_block_function_parts(
    source: str,
    declaration: str,
) -> tuple[str, str] | None:
    """Return one Dart function's header and block body."""

    masked = _mask_kotlin_non_code(source)
    match = re.search(declaration, masked)
    if match is None:
        return None
    opening_parenthesis = masked.find("(", match.start(), match.end())
    if opening_parenthesis < 0:
        return None
    closing_parenthesis = _kotlin_balanced_end(
        masked,
        opening_parenthesis,
        "(",
        ")",
    )
    if closing_parenthesis is None:
        return None
    for index in range(closing_parenthesis + 1, len(masked)):
        character = masked[index]
        if character == "=" or character == ";":
            return None
        if character != "{":
            continue
        end = _kotlin_balanced_end(masked, index, "{", "}")
        if end is None:
            return None
        return (
            source[match.start():index],
            source[index + 1:end],
        )
    return None


def _kotlin_named_function_body(source: str, name: str) -> str | None:
    """Return one block-bodied named function without mistaking default lambdas for its body."""

    masked = _mask_kotlin_non_code(source)
    for match in re.finditer(rf"\bfun\s+{re.escape(name)}\s*\(", masked):
        opening_parenthesis = masked.find("(", match.start(), match.end())
        closing_parenthesis = _kotlin_balanced_end(masked, opening_parenthesis, "(", ")")
        if closing_parenthesis is None:
            continue
        parenthesis_depth = 0
        bracket_depth = 0
        for index in range(closing_parenthesis + 1, len(masked)):
            character = masked[index]
            if character == "(":
                parenthesis_depth += 1
            elif character == ")":
                parenthesis_depth = max(0, parenthesis_depth - 1)
            elif character == "[":
                bracket_depth += 1
            elif character == "]":
                bracket_depth = max(0, bracket_depth - 1)
            elif character == "=" and parenthesis_depth == 0 and bracket_depth == 0:
                break
            elif character == "{" and parenthesis_depth == 0 and bracket_depth == 0:
                end = _kotlin_balanced_end(masked, index, "{", "}")
                if end is not None:
                    return source[index + 1:end]
                break
    return None


def _kotlin_named_function_trailing_lambda_body(
    source: str,
    name: str,
    callee: str,
) -> str | None:
    """Return the trailing lambda body of one named expression-bodied Kotlin function."""

    masked = _mask_kotlin_non_code(source)
    qualified = r"\s*\.\s*".join(re.escape(part) for part in callee.split("."))
    for match in re.finditer(rf"\bfun\s+{re.escape(name)}\s*\(", masked):
        opening_parenthesis = masked.find("(", match.start(), match.end())
        closing_parenthesis = _kotlin_balanced_end(masked, opening_parenthesis, "(", ")")
        if closing_parenthesis is None:
            continue
        assignment = re.match(
            rf"\s*(?::[^=]+)?=\s*{qualified}\s*\(",
            masked[closing_parenthesis + 1:],
        )
        if assignment is None:
            continue
        call_opening = closing_parenthesis + 1 + assignment.end() - 1
        call_closing = _kotlin_balanced_end(masked, call_opening, "(", ")")
        if call_closing is None:
            continue
        lambda_opening = call_closing + 1
        while lambda_opening < len(masked) and masked[lambda_opening].isspace():
            lambda_opening += 1
        lambda_start = re.match(
            r"(?:[A-Za-z_][A-Za-z0-9_]*@\s*)?\{",
            masked[lambda_opening:],
        )
        if lambda_start is None:
            continue
        lambda_opening += lambda_start.end() - 1
        lambda_closing = _kotlin_balanced_end(masked, lambda_opening, "{", "}")
        if lambda_closing is not None:
            return source[lambda_opening + 1:lambda_closing]
    return None


def _kotlin_call_argument_lists(source: str, callee: str) -> list[tuple[int, list[str]]]:
    """Return offsets and top-level argument lists for calls to one qualified Kotlin name."""

    masked = _mask_kotlin_non_code(source)
    qualified = r"\s*\.\s*".join(re.escape(part) for part in callee.split("."))
    calls: list[tuple[int, list[str]]] = []
    for match in re.finditer(rf"\b{qualified}\s*\(", masked):
        opening = masked.find("(", match.start(), match.end())
        closing = _kotlin_balanced_end(masked, opening, "(", ")")
        if closing is None:
            continue
        arguments_source = source[opening + 1:closing]
        arguments_masked = masked[opening + 1:closing]
        arguments: list[str] = []
        start = 0
        parenthesis_depth = 0
        bracket_depth = 0
        brace_depth = 0
        for index, character in enumerate(arguments_masked):
            if character == "(":
                parenthesis_depth += 1
            elif character == ")":
                parenthesis_depth -= 1
            elif character == "[":
                bracket_depth += 1
            elif character == "]":
                bracket_depth -= 1
            elif character == "{":
                brace_depth += 1
            elif character == "}":
                brace_depth -= 1
            elif (
                character == ","
                and parenthesis_depth == 0
                and bracket_depth == 0
                and brace_depth == 0
            ):
                arguments.append(arguments_source[start:index].strip())
                start = index + 1
        tail = arguments_source[start:].strip()
        if tail:
            arguments.append(tail)
        calls.append((match.start(), arguments))
    return calls


def _normalized_kotlin_code(source: str) -> str:
    return re.sub(r"\s+", " ", _mask_kotlin_non_code(source)).strip()


def _kotlin_unguarded_sdk_s_member_offsets(source: str, member: str) -> list[int]:
    """Return uses of one Android API member outside an SDK >= S braced guard."""

    masked = _mask_kotlin_non_code(source)
    guarded_ranges: list[tuple[int, int]] = []
    guard_pattern = re.compile(
        r"\bif\s*\(\s*Build\s*\.\s*VERSION\s*\.\s*SDK_INT\s*>=\s*"
        r"Build\s*\.\s*VERSION_CODES\s*\.\s*S\s*\)\s*\{"
    )
    for guard in guard_pattern.finditer(masked):
        opening = masked.find("{", guard.start(), guard.end())
        closing = _kotlin_balanced_end(masked, opening, "{", "}")
        if closing is not None:
            guarded_ranges.append((opening, closing))
    member_pattern = re.compile(rf"\.\s*{re.escape(member)}\b")
    return [
        match.start()
        for match in member_pattern.finditer(masked)
        if not any(opening < match.start() < closing for opening, closing in guarded_ranges)
    ]


def _dart_function_body(source: str, signature: str) -> str | None:
    """Return a Dart body while skipping the named-parameter opening brace."""

    start = source.find(signature)
    if start < 0:
        return None
    body_start = re.search(r"\)\s*(?:async\s*)?\{", source[start:])
    if body_start is None:
        return None
    opening = start + body_start.end() - 1
    depth = 0
    for index in range(opening, len(source)):
        character = source[index]
        if character == "{":
            depth += 1
        elif character == "}":
            depth -= 1
            if depth == 0:
                return source[opening + 1:index]
    return None


def _dart_const_list_body(source: str, name: str) -> str | None:
    """Return one top-level Dart const-list body with comments and literals masked."""

    masked = _mask_kotlin_non_code(source)
    match = re.search(
        rf"\bconst\s+{re.escape(name)}\s*=\s*(?:<[^>]+>\s*)?\[",
        masked,
    )
    if match is None:
        return None
    opening = masked.rfind("[", match.start(), match.end())
    closing = _kotlin_balanced_end(masked, opening, "[", "]")
    return None if closing is None else masked[opening + 1:closing]


def _go_imports(path: Path) -> set[str]:
    imports: set[str] = set()
    in_block = False
    for raw_line in path.read_text(encoding="utf-8").splitlines():
        line = raw_line.strip()
        if in_block:
            if line.startswith(")"):
                in_block = False
                continue
            match = re.match(r'(?:[._A-Za-z][._A-Za-z0-9]*\s+)?"([^"]+)"', line)
            if match:
                imports.add(match.group(1))
            continue
        if line == "import (":
            in_block = True
            continue
        match = re.match(r'import\s+(?:[._A-Za-z][._A-Za-z0-9]*\s+)?"([^"]+)"', line)
        if match:
            imports.add(match.group(1))
    return imports


def check_go_layers(repository: Path) -> list[Violation]:
    violations: list[Violation] = []
    discovered: set[str] = set()
    for root in GO_BEHAVIOR_ROOTS:
        base = repository / root
        if not base.exists():
            continue
        for path in base.rglob("*.go"):
            if path.name.endswith("_test.go"):
                continue
            package = path.parent.relative_to(repository).as_posix()
            discovered.add(package)
    unknown = sorted(discovered.difference(GO_LAYER_IMPORTS))
    for package in unknown:
        violations.append(
            Violation(
                repository / package,
                "production Core package has no declared architecture-layer rule",
            )
        )

    for package, allowed in GO_LAYER_IMPORTS.items():
        directory = repository / package
        if not directory.exists():
            continue
        for path in directory.glob("*.go"):
            if path.name.endswith("_test.go"):
                continue
            for dependency in sorted(_go_imports(path)):
                if not dependency.startswith(MODULE):
                    continue
                internal_dependency = dependency.removeprefix(MODULE)
                if internal_dependency not in allowed:
                    violations.append(
                        Violation(
                            path,
                            f"layer {package} must not import {internal_dependency}",
                        )
                    )
    return violations


def check_tunnel_artifact_host_execution_boundary(
    repository: Path,
) -> list[Violation]:
    """Keep OP109 byte-shaping policy Host-authored and fail-closed."""

    violations: list[Violation] = []
    compiler_root = repository / "internal/compiler/mihomo"
    if compiler_root.exists():
        forbidden_defaults = (
            "172.19.0.1/30",
            "172.19.0.2",
            "fdfe:dcba:9876::1/126",
            "fdfe:dcba:9876::2",
            "Android VPN startup",
            "netpilot.android.vpn",
            "netpilot.android.mihomo",
        )
        for path in compiler_root.glob("*.go"):
            if path.name.endswith("_test.go"):
                continue
            source = path.read_text(encoding="utf-8")
            for forbidden in forbidden_defaults:
                if forbidden in source:
                    violations.append(
                        Violation(
                            path,
                            "generic Mihomo compiler must not embed a Host execution default: "
                            + forbidden,
                        )
                    )

    required_markers: dict[str, tuple[str, ...]] = {
        "internal/compiler/mihomo/compiler.go": (
            "options.HostExecutionCapability.Validate()",
            "TunnelArtifactOwnerRuleResolutionUnavailable",
            "clash.OwnerRuleRequirements(cfg)",
            "applyHostTunnelOverlay(out, options.HostExecutionCapability)",
            'tun["enable"] = false',
            'tun["auto-route"] = false',
            'delete(tun, "file-descriptor")',
        ),
        "internal/appservice/tunnel_artifact.go": (
            "req.HostExecutionCapability.Validate()",
            "HostExecutionCapability: req.HostExecutionCapability.Clone()",
        ),
        "internal/controlv1/executor.go": (
            "modelTunnelArtifactHostExecutionCapability(",
            "result.HostExecutionCapability.Equal(hostExecutionCapability)",
            "proto.Equal(hostExecutionMessage, request.GetHostExecutionCapability())",
        ),
        "ui/flutter/lib/bridge/control_v1_client.dart": (
            "negotiated.tunnelArtifactHostExecutionCapability.clone()",
            "hostExecutionCapability: hostExecutionCapability",
            "equalTunnelArtifactHostExecutionCapabilities(",
        ),
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
        "AndroidTunnelArtifactHostExecutionCapabilityProvider.kt": (
            'const val CAPABILITY_ID = "netpilot.android.mihomo"',
            ".setPlatform(Platform.PLATFORM_ANDROID)",
            ".setIngressMode(TunnelArtifactIngressMode.TUNNEL_ARTIFACT_INGRESS_MODE_TUN)",
            '.setStack("system")',
            "TUNNEL_ARTIFACT_RULE_SET_POLICY_ENGINE_MANAGED_REMOTE",
            "TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNAVAILABLE",
        ),
        "contracts/netpilot/v1/common.proto": (
            "TunnelArtifactOwnerRuleResolution owner_rule_resolution = 8;",
            "TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNAVAILABLE = 1;",
        ),
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
        "AndroidControlV1Dispatcher.kt": (
            "AndroidTunnelArtifactHostExecutionCapabilityProvider.isExact(",
            "tunnelArtifactHostExecutionCapability =",
        ),
        "cmd/netpilot/main.go": (
            '"host-execution-capability"',
            "decoder.DisallowUnknownFields()",
            "capability.Validate()",
        ),
    }
    for relative, markers in required_markers.items():
        path = repository / relative
        if not path.exists():
            continue
        source = path.read_text(encoding="utf-8")
        for marker in markers:
            if marker not in source:
                violations.append(
                    Violation(
                        path,
                        "OP109 Host execution boundary must retain " + marker,
                    )
                )
    return violations


def _dart_imports(path: Path) -> list[str]:
    imports: list[str] = []
    for line in path.read_text(encoding="utf-8").splitlines():
        match = re.match(r"\s*import\s+['\"]([^'\"]+)['\"]", line)
        if match:
            imports.append(match.group(1))
    return imports


def _dart_import_target(relative: str, dependency: str) -> str | None:
    package_prefix = "package:netpilot/"
    if dependency.startswith(package_prefix):
        return dependency.removeprefix(package_prefix)
    if dependency.startswith("package:") or dependency.startswith("dart:"):
        return None
    return posixpath.normpath(posixpath.join(posixpath.dirname(relative), dependency))


def check_flutter_layers(repository: Path) -> list[Violation]:
    violations: list[Violation] = []
    source_root = repository / "ui/flutter/lib"
    if not source_root.exists():
        return violations
    for path in source_root.rglob("*.dart"):
        relative = path.relative_to(source_root).as_posix()
        source = path.read_text(encoding="utf-8")
        imports = _dart_imports(path)
        is_android_binding = relative.startswith(FLUTTER_ANDROID_HOST_BINDING_ROOT)
        is_generated = relative.startswith(FLUTTER_GENERATED_ROOT)
        for label, pattern in FLUTTER_HOST_BINDING_PATTERNS:
            if is_android_binding and label in FLUTTER_ANDROID_HOST_BINDING_ALLOWED_DETAILS:
                continue
            if is_generated and label in FLUTTER_GENERATED_HOST_BINDING_ALLOWED_DETAILS:
                continue
            if label in FLUTTER_HOST_BINDING_DEFINITION_DETAILS.get(
                relative, frozenset()
            ):
                continue
            if pattern.search(source):
                violations.append(
                    Violation(
                        path,
                        "shared Flutter code must receive an injected Host binding; "
                        f"{label} is not allowed here",
                    )
                )
        for dependency in imports:
            target = _dart_import_target(relative, dependency)
            if (
                target is not None
                and target.startswith(FLUTTER_ANDROID_HOST_BINDING_ROOT)
                and relative not in FLUTTER_ANDROID_HOST_BINDING_IMPORTERS
            ):
                violations.append(
                    Violation(
                        path,
                        "only main.dart may import platform/android Host bindings, "
                        f"not {dependency}",
                    )
                )
        if relative == RETIRED_FLUTTER_TUNNEL_STATUS_SHIM_FILE:
            violations.append(
                Violation(
                    path,
                    "retired Flutter tunnel-status dynamic compatibility shim must not be restored",
                )
            )
        for symbol in RETIRED_FLUTTER_TUNNEL_STATUS_SHIMS:
            if symbol in source:
                violations.append(
                    Violation(
                        path,
                        f"Flutter tunnel status must be constructed directly from protobuf, not {symbol}",
                    )
                )
        if "package:flutter/services.dart" in imports and relative not in FLUTTER_SERVICES_ALLOWED_FILES:
            violations.append(
                Violation(path, "Flutter platform channels must stay inside the bridge transport boundary")
            )
        for token in PROFILE_LEGACY_STATE_TOKENS:
            if token in source:
                violations.append(
                    Violation(
                        path,
                        "Flutter must read Core profile state and Host preferences "
                        f"independently, not restore legacy cross-authority {token}",
                    )
                )
        if not path.name.endswith(PURE_DART_SUFFIXES):
            continue
        allowed = PURE_DART_ALLOWED_IMPORTS.get(relative, frozenset())
        for dependency in imports:
            for forbidden in PURE_DART_FORBIDDEN_IMPORTS:
                if forbidden in dependency and dependency not in allowed:
                    violations.append(
                        Violation(
                            path,
                            f"pure state/coordinator layer must not import {dependency}",
                        )
                    )
                    break
    return violations


def check_flutter_navigation_authority_boundary(
    repository: Path,
) -> list[Violation]:
    """Protect the shared three-task navigation authority, responsive presentation and lazy routes."""

    relative_paths = {
        "route": "ui/flutter/lib/app_route.dart",
        "controller": "ui/flutter/lib/home/home_controller.dart",
        "screen": "ui/flutter/lib/home/home_screen.dart",
        "shell": "ui/flutter/lib/home/home_shell.dart",
        "presenter": "ui/flutter/lib/home/home_page_presenter.dart",
        "home": "ui/flutter/lib/home/simple_home_page.dart",
        "advanced": "ui/flutter/lib/home/advanced_workspace.dart",
        "navigation": "ui/flutter/lib/design/experience_navigation.dart",
        "config": "ui/flutter/lib/config/config_widgets.dart",
        "activity": "ui/flutter/lib/activity/target_evidence_page.dart",
    }
    paths = {name: repository / relative for name, relative in relative_paths.items()}
    violations: list[Violation] = []
    for path in paths.values():
        if not path.is_file():
            violations.append(Violation(path, "navigation authority source is missing"))
    if violations:
        return violations

    sources = {
        name: path.read_text(encoding="utf-8") for name, path in paths.items()
    }
    flutter_lib = repository / "ui/flutter/lib"
    production_source = "\n".join(
        path.read_text(encoding="utf-8")
        for path in sorted(flutter_lib.rglob("*.dart"))
    )

    for token in (
        "advancedControlOpen",
        "netpilot.tab.",
        "openAdvancedWorkspace",
        "打开高级工作区",
        "Open Advanced workspace",
        "class ControlPage",
        "class ConnectionCard",
        "class ConnectionSelfTestCard",
        "class RuntimeSnapshot extends",
    ):
        if token in production_source:
            violations.append(
                Violation(
                    flutter_lib,
                    f"retired duplicate navigation token remains in production: {token}",
                )
            )

    required_route_tokens = (
        "home,",
        "advancedProfiles,",
        "advancedPolicy,",
        "advancedRules,",
        "advancedDiagnostics,",
        "activity;",
        "return HomeRoute.values[value]",
        "fromAdvancedSectionIndex",
    )
    for token in required_route_tokens:
        if token not in sources["route"]:
            violations.append(
                Violation(paths["route"], f"AppRoute is missing {token}")
            )

    for token in (
        "HomeRoute _route = HomeRoute.home",
        "HomeRoute _lastAdvancedRoute = HomeRoute.advancedProfiles",
        "void selectPrimaryDestination(int index)",
        "void selectAdvancedSection(int index)",
        "void selectRoute(HomeRoute route)",
        "void selectDestination(HomeRoute route)",
        "void navigateBack()",
    ):
        if token not in sources["controller"]:
            violations.append(
                Violation(
                    paths["controller"],
                    f"HomeController navigation authority is missing {token}",
                )
            )

    shell = sources["shell"]
    for token in (
        "'netpilot.nav.home'",
        "ExperienceNavigation(",
        "onSelected: onRouteSelected",
        "if (wide)",
        "bottomNavigationBar: wide",
    ):
        if token not in shell:
            violations.append(
                Violation(paths["shell"], f"HomeShell is missing {token}")
            )
    if shell.count("ExperienceNavigation(") != 2 or any(
        token in shell for token in ("NavigationDestination(", "NavigationBar(", "NavigationRail(")
    ):
        violations.append(
            Violation(
                paths["shell"],
                "HomeShell must use the same three-task navigation for rail and bottom destinations",
            )
        )
    for token in ("onBackToHome", "Icons.arrow_back"):
        if token in shell:
            violations.append(
                Violation(
                    paths["shell"],
                    f"HomeShell duplicates the bottom Home destination with {token}",
                )
            )

    navigation = sources["navigation"]
    destinations = re.search(r"final\s+destinations\s*=\s*\[([\s\S]*?)\n\s*\];", navigation)
    identifiers = (
        "connectionDestinationIdentifier", "activityDestinationIdentifier",
        "profilesDestinationIdentifier",
    )
    if destinations is None or any(
        len(re.findall(r"\b" + identifier + r"\b", destinations.group(1))) != 1
        for identifier in identifiers
    ) or len(re.findall(r"\b\w+DestinationIdentifier\b", destinations.group(1))) != 3:
        violations.append(Violation(paths["navigation"], "navigation must retain exactly three distinct task destinations"))
    for token in (
        "'netpilot.nav.home'", "'netpilot.nav.activity'", "'netpilot.nav.profiles'",
        "HomeRoute.home", "HomeRoute.activity", "HomeRoute.advancedProfiles", "route.primaryDestination == target",
        "onSelected(target)", "selected: selected", "identifier: identifier",
        # Large-text layout is checked by the UI/physical-device matrix. Do not
        # require the old two-row layout's local variable as an architecture rule.
        "SingleChildScrollView(", "shortScreen",
    ):
        if token not in navigation:
            violations.append(Violation(paths["navigation"], f"shared task navigation is missing {token}"))
    if re.search(r"\b(?:Navigator\.|NetPilotControlV1Client\b|setState\()", navigation):
        violations.append(Violation(paths["navigation"], "task navigation must delegate route changes to its typed controller callback"))

    presenter = sources["presenter"]
    for token in (
        "if (state.route == HomeRoute.home && customPolicyOwner == null)",
        "currentOwner != customPolicyOwner",
        "build(pageContext, customPolicyOwner: owner)",
        "return SimpleHomePage(",
        "final advancedChild = switch (route)",
        "HomeRoute.advancedProfiles => ConfigPage(",
        "HomeRoute.advancedPolicy || HomeRoute.advancedRules => RulesPage(",
        "HomeRoute.advancedDiagnostics => DiagnosticsPage(",
        "TargetEvidencePage(",
        "initialSearch: initialSearch",
    ):
        if token not in presenter:
            violations.append(
                Violation(paths["presenter"], f"lazy route presenter is missing {token}")
            )
    if (not re.search(r"\bWidget\s+targetPage\s*\(", presenter)
            or not re.search(r"\bHomeRoute\.activity\s*=>\s*targetPage\s*\(", presenter)):
        violations.append(Violation(paths["presenter"], "lazy route presenter is missing its target page factory"))
    for token in ("ControlPage(", "IndexedStack(", "List<Widget> pages"):
        if token in presenter:
            violations.append(
                Violation(
                    paths["presenter"],
                    f"presenter reintroduced an eager or duplicate surface: {token}",
                )
            )

    # Task entries live in their owning page, not a second navigation bar.
    for name, tokens in {
        "config": ("'netpilot.advanced.policy'", "'netpilot.advanced.rules'"),
        "activity": ("'netpilot.activity.diagnostics'", "onPressed: widget.onOpenDiagnostics"),
        "screen": ("_controller.navigateBack()", "onBack: _controller.navigateBack"),
        "shell": ("route.isSecondary", "BackButton(onPressed: onBack)"),
        "advanced": ("ConnectionControlBar(", "key: ValueKey<HomeRoute>(route)"),
    }.items():
        for token in tokens:
            if token not in sources[name]:
                violations.append(Violation(paths[name], f"daily task navigation is missing {token}"))
    for callback in ("onOpenRouting", "onOpenRules"):
        if re.search(rf"\bon(?:Tap|Pressed)\s*:\s*{callback}\b", sources["config"]) is None:
            violations.append(
                Violation(paths["config"], f"daily task navigation is missing the {callback} action")
            )
    advanced = sources["advanced"]
    if "NavigationBar(" in advanced:
        violations.append(
            Violation(
                paths["advanced"],
                "advanced sections must not duplicate primary task navigation",
            )
        )

    for token in ("onOpenAdvanced", "openAdvancedWorkspace", "ControlPage("):
        if token in sources["home"]:
            violations.append(
                Violation(
                    paths["home"],
                    f"ordinary Home contains a duplicate advanced entry: {token}",
                )
            )

    for token in (
        "canPop: _controller.backRoute == null",
        "_controller.navigateBack()",
    ):
        if token not in sources["screen"]:
            violations.append(
                Violation(paths["screen"], f"task Back contract is missing {token}")
            )

    # UI preparation may wrap navigation; inspect its actual HomeShell argument.
    callbacks = [
        _mask_kotlin_non_code(re.split(r"onRouteSelected\s*:", arg, maxsplit=1)[1]).strip()
        for _, args in _kotlin_call_argument_lists(sources["screen"], "HomeShell")
        for arg in args if re.match(r"onRouteSelected\s*:", arg)
    ]
    callback = callbacks[0] if len(callbacks) == 1 else ""
    delegates = (re.fullmatch(r"_controller\s*\.\s*selectDestination", callback)
                 or len(_kotlin_call_argument_lists(callback, "_controller.selectDestination")) == 1)
    if (not delegates or re.search(
            r"\b_controller\s*\.\s*selectRoute\b"
            r"|\b(?:_controller\s*\.\s*)?(?:_route|_tabIndex)\s*=", callback)):
        violations.append(Violation(paths["screen"], "primary task navigation must use _controller.selectDestination without another route authority"))
    return violations


def check_host_authority_snapshot_boundary(repository: Path) -> list[Violation]:
    """Keep OP219 authoritative and OP217 out of Flutter startup recovery."""

    violations: list[Violation] = []

    android_binding = repository / (
        "ui/flutter/lib/platform/android/android_control_v1_host_binding.dart"
    )
    if android_binding.exists():
        source = android_binding.read_text(encoding="utf-8")
        required = _dart_const_list_body(
            source,
            "androidControlV1RequiredOperations",
        )
        optional = _dart_const_list_body(
            source,
            "androidControlV1OptionalOperations",
        )
        op219 = "common.Operation.OPERATION_GET_HOST_SNAPSHOT"
        op217 = "common.Operation.OPERATION_LIST_HOST_COMMANDS"
        if required is None or op219 not in required:
            violations.append(
                Violation(
                    android_binding,
                    "Android required operations must include OP219 GET_HOST_SNAPSHOT",
                )
            )
        if required is not None and op217 in required:
            violations.append(
                Violation(
                    android_binding,
                    "OP217 LIST_HOST_COMMANDS must not be an Android startup-required operation",
                )
            )
        if optional is None or op217 not in optional:
            violations.append(
                Violation(
                    android_binding,
                    "OP217 LIST_HOST_COMMANDS must remain an optional management capability",
                )
            )

    coordinator = repository / "ui/flutter/lib/bridge/host_control_coordinator.dart"
    if coordinator.exists():
        source = coordinator.read_text(encoding="utf-8")
        body = _dart_function_body(
            source,
            "Future<HostControlAuthority> _readAuthorityUnlocked()",
        )
        if body is None:
            violations.append(
                Violation(
                    coordinator,
                    "HostControlCoordinator must retain one bounded _readAuthorityUnlocked authority read",
                )
            )
        else:
            code = _mask_kotlin_non_code(body)
            if re.search(r"\b_client\s*\.\s*getHostSnapshot\s*\(", code) is None:
                violations.append(
                    Violation(
                        coordinator,
                        "HostControlCoordinator authority reads must use OP219 getHostSnapshot",
                    )
                )
            tunnel_calls = [
                match.start()
                for match in re.finditer(
                    r"\b_client\s*\.\s*getTunnelStatus\s*\(",
                    code,
                )
            ]
            preference_calls = [
                match.start()
                for match in re.finditer(
                    r"\b_client\s*\.\s*loadUiPreferences\s*\(",
                    code,
                )
            ]
            restored_legacy_sequence = any(
                before < preference < after
                for before, after in zip(tunnel_calls, tunnel_calls[1:])
                for preference in preference_calls
            )
            if restored_legacy_sequence:
                violations.append(
                    Violation(
                        coordinator,
                        "HostControlCoordinator must not restore the non-atomic OP214 -> OP203 -> OP214 authority sequence",
                    )
                )
            elif tunnel_calls or preference_calls:
                violations.append(
                    Violation(
                        coordinator,
                        "HostControlCoordinator authority reads must not compose OP214/OP203 around OP219",
                    )
                )
            authority_publication_markers = (
                "var nextVersion = _nextAuthorityVersion(",
                "final nextCursor = _nextObservedCursor(",
                "final nextPreferences = _nextObservedPreferences(",
                "for (final command in durable.nonterminalPublicCommands)",
                "final authority = HostControlAuthority(",
                "_observedHostVersion = nextVersion;",
                "_highestObservedCursor = nextCursor;",
                "_observedPreferences = nextPreferences;",
                "_latest = authority;",
            )
            authority_offsets = tuple(
                body.find(marker) for marker in authority_publication_markers
            )
            authority_constructor = body.find(
                "final authority = HostControlAuthority("
            )
            premature_observation = (
                authority_constructor >= 0
                and re.search(
                    r"_observedHostVersion\s*=|"
                    r"_highestObservedCursor\s*=|"
                    r"_observedPreferences\s*=",
                    _mask_kotlin_non_code(body[:authority_constructor]),
                )
                is not None
            )
            if (
                any(offset < 0 for offset in authority_offsets)
                or authority_offsets != tuple(sorted(authority_offsets))
                or premature_observation
            ):
                violations.append(
                    Violation(
                        coordinator,
                        "HostControlCoordinator must validate one complete OP219 observation before atomically publishing its version, cursor, preferences, and latest authority",
                    )
                )

        mutation_projection = _dart_named_block_function_parts(
            source,
            r"void\s+_observeMutationProjection\s*\(",
        )
        if mutation_projection is None:
            violations.append(
                Violation(
                    coordinator,
                    "HostControlCoordinator must retain atomic Host mutation projection publication",
                )
            )
        else:
            _, projection_body = mutation_projection
            projection_markers = (
                "_requireSpecifiedState(command);",
                "tunnel.lifecycle.hostStateVersion != command.hostStateVersion",
                "final nextVersion = _nextAuthorityVersion(",
                "final nextCursor = _nextObservedCursor(",
                "final nextPreferences = preferences == null",
                "_observedHostVersion = nextVersion;",
                "_highestObservedCursor = nextCursor;",
                "_observedPreferences = nextPreferences;",
            )
            projection_offsets = tuple(
                projection_body.find(marker) for marker in projection_markers
            )
            first_publication = projection_body.find(
                "_observedHostVersion = nextVersion;"
            )
            premature_projection = (
                first_publication >= 0
                and re.search(
                    r"_observedHostVersion\s*=|"
                    r"_highestObservedCursor\s*=|"
                    r"_observedPreferences\s*=",
                    _mask_kotlin_non_code(projection_body[:first_publication]),
                )
                is not None
            )
            if (
                any(offset < 0 for offset in projection_offsets)
                or projection_offsets != tuple(sorted(projection_offsets))
                or premature_projection
            ):
                violations.append(
                    Violation(
                        coordinator,
                        "Host mutation command, tunnel, and preference projections must validate completely before publishing any observation high-water mark",
                    )
                )

        command_authority_read = _dart_named_block_function_parts(
            source,
            r"Future<HostControlAuthority>\s+_readAuthorityForCommand\s*\(",
        )
        if (
            re.search(
                r"_maxAuthorityReadAttempts\s*=\s*maxAuthorityReadAttempts",
                _mask_kotlin_non_code(source),
            )
            is None
            or re.search(
                r"final\s+int\s+_maxAuthorityReadAttempts\s*;",
                _mask_kotlin_non_code(source),
            )
            is None
        ):
            violations.append(
                Violation(
                    coordinator,
                    "HostControlCoordinator covering Host authority retry bound must be retained as constructor state",
                )
            )
        if command_authority_read is None:
            violations.append(
                Violation(
                    coordinator,
                    "HostControlCoordinator must retain bounded covering Host authority reconciliation",
                )
            )
        else:
            header, read_body = command_authority_read
            header_code = _mask_kotlin_non_code(header)
            read_code = _mask_kotlin_non_code(read_body)
            if (
                re.search(
                    r"required\s+HostCommandReceiptView\s+receipt",
                    header_code,
                )
                is None
            ):
                violations.append(
                    Violation(
                        coordinator,
                        "covering Host authority reconciliation must require the exact command receipt",
                    )
                )
            required_read_patterns = (
                (
                    r"_requireReceiptForHandle\s*\(\s*receipt\s*,\s*handle\s*\)",
                    "exact receipt-to-handle validation",
                ),
                (
                    r"_nowMs\s*\(\s*\)\s*\+\s*_commandDeadline\s*\.\s*inMilliseconds",
                    "bounded command deadline",
                ),
                (
                    r"attempt\s*<\s*_maxAuthorityReadAttempts",
                    "configured read-attempt bound",
                ),
                (
                    r"await\s+_delay\s*\(",
                    "bounded retry backoff",
                ),
                (
                    r"await\s+_readAuthorityUnlocked\s*\(\s*\)",
                    "atomic OP219 authority read",
                ),
                (
                    r"authority\s*\.\s*hostStateVersion\s*\.\s*covers\s*\(\s*receipt\s*\.\s*hostStateVersion\s*\)",
                    "terminal receipt coverage check",
                ),
                (
                    r"if\s*\(\s*!\s*error\s*\.\s*retryable\s*\)\s*\{\s*rethrow\s*;",
                    "non-retryable failure propagation",
                ),
                (
                    r"throw\s+HostControlCommandTimeoutException\s*\(",
                    "bounded uncertainty result",
                ),
                (
                    r"receipt\s*:\s*receipt",
                    "exact receipt timeout evidence",
                ),
            )
            for pattern, label in required_read_patterns:
                if re.search(pattern, read_code, flags=re.DOTALL) is None:
                    violations.append(
                        Violation(
                            coordinator,
                            "covering Host authority reconciliation lost its "
                            f"{label}",
                        )
                    )
            ordered_markers = (
                "_requireReceiptForHandle",
                "final deadline",
                "for (var attempt",
                "await _delay(",
                "await _readAuthorityUnlocked()",
                "authority.hostStateVersion.covers(",
                "return authority",
                "throw HostControlCommandTimeoutException(",
            )
            offsets = tuple(read_body.find(marker) for marker in ordered_markers)
            if any(offset < 0 for offset in offsets) or offsets != tuple(
                sorted(offsets)
            ):
                violations.append(
                    Violation(
                        coordinator,
                        "covering Host authority reconciliation must validate, bound, delay, read, cover, and fail in order",
                    )
                )

        reconciliation = _dart_function_body(
            source,
            "reconcilePayloadDependentCommand(",
        )
        if reconciliation is None:
            violations.append(
                Violation(
                    coordinator,
                    "HostControlCoordinator must retain exact-handle payload-dependent recovery",
                )
            )
        else:
            for marker in (
                "_payloadDependentCommandOperations",
                "_awaitTerminal(",
                "requireCommitted: false",
                "allowUnknownNonterminal: true",
                "_readAuthorityForCommand(",
                "after.nonterminalPublicCommands.any(",
            ):
                if marker not in reconciliation:
                    violations.append(
                        Violation(
                            coordinator,
                            "payload-dependent Host recovery lost its read-only reconciliation fence: "
                            + marker,
                        )
                    )

        stop_start = source.find("Future<HostControlMutationResult> stopTunnel(")
        stop_resume = source.find(
            "Future<HostControlMutationResult> _resumeStopTunnelUnlocked(",
            max(stop_start, 0),
        )
        if stop_start >= 0:
            stop_admission = (
                source[stop_start:stop_resume]
                if stop_start < stop_resume
                else ""
            )
            for marker in (
                "StopTunnel durable admission",
                "requireCommittedTerminal: false",
                "allowUnknownNonterminal: true",
                "owns terminal reconciliation.",
            ):
                if marker not in stop_admission:
                    violations.append(
                        Violation(
                            coordinator,
                            "Stop must return after durable admission without holding the UI lane: "
                            + marker,
                        )
                    )
            if "_awaitTerminal(" in stop_admission:
                violations.append(
                    Violation(
                        coordinator,
                        "fresh Stop admission must not wait for terminal native convergence",
                    )
                )
        if reconciliation is not None:
            for mutation in (
                "updateUiPreferences(",
                "applyTunnelPreferences(",
                "startTunnel(",
                "stopTunnel(",
                "recoverTunnelSession(",
            ):
                if f"_client.{mutation}" in reconciliation:
                    violations.append(
                        Violation(
                            coordinator,
                            "payload-dependent Host recovery must not replay a mutation RPC: "
                            + mutation,
                        )
                    )

    bridge = repository / "ui/flutter/lib/bridge/netpilot_bridge.dart"
    if bridge.exists():
        source = bridge.read_text(encoding="utf-8")
        code = _mask_kotlin_non_code(source)
        imports = _dart_imports(bridge)
        if (
            re.search(r"\bHostCommandRecoveryCoordinator\b", code)
            or any(
                dependency.endswith("host_command_recovery_coordinator.dart")
                for dependency in imports
            )
        ):
            violations.append(
                Violation(
                    bridge,
                    "NetPilotBridge startup must not depend on HostCommandRecoveryCoordinator or OP217 paging",
                )
            )
        if re.search(r"\b_hostCommandRecoveryBarrier\b", code):
            violations.append(
                Violation(
                    bridge,
                    "NetPilotBridge must not restore the OP217 _hostCommandRecoveryBarrier startup gate",
                )
            )
        if re.search(r"\blistHostCommands\s*\(", code):
            violations.append(
                Violation(
                    bridge,
                    "NetPilotBridge startup recovery must not call optional OP217 listHostCommands",
                )
            )
        if "Future<TunnelStatusView> stopTunnel(" in source:
            for marker in (
                "final startOwnsCurrentEpoch =",
                "!startOwnsCurrentEpoch",
                "_rememberPendingStopTunnel(",
                "Durable Stop ownership supersedes every earlier uncertain Start",
            ):
                if marker not in source:
                    violations.append(
                        Violation(
                            bridge,
                            "Flutter lifecycle escape lane lost durable Stop precedence: " + marker,
                        )
                    )
        recovery = _dart_function_body(
            source,
            "Future<void> _recoverHostCommandsUntilStable()",
        )
        if recovery is None:
            violations.append(
                Violation(
                    bridge,
                    "NetPilotBridge must retain bounded OP219 payload observation",
                )
            )
        else:
            for marker in (
                "_recoverHostCommands(authority.nonterminalPublicCommands)",
                "_maxPayloadCommandRecoveryObservations",
                "_hostControl.reconcilePayloadDependentCommand(",
                "authority = reconciled.after",
            ):
                if marker not in recovery:
                    violations.append(
                        Violation(
                            bridge,
                            "NetPilotBridge payload recovery lost its OP219 observation fence: "
                            + marker,
                        )
                    )

    read_models = repository / "contracts/netpilot/v1/read_models.proto"
    if read_models.exists():
        source = read_models.read_text(encoding="utf-8")
        receipt = _named_brace_scope(
            source,
            r"\bmessage\s+HostCommandReceipt\b",
        )
        fields = (
            set(
                re.findall(
                    r"(?m)^\s*(?:optional\s+|repeated\s+)?"
                    r"[A-Za-z_][A-Za-z0-9_.<>]*\s+"
                    r"([A-Za-z_][A-Za-z0-9_]*)\s*=\s*\d+\s*;",
                    receipt,
                )
            )
            if receipt is not None
            else set()
        )
        if fields != {
            "ref",
            "state",
            "phase",
            "replayed",
            "tunnel_session",
            "updated_unix_ms",
            "terminal_unix_ms",
            "terminal_error",
            "host_state_version",
        }:
            violations.append(
                Violation(
                    read_models,
                    "HostCommandReceipt must expose identity and outcome only, never canonical payload",
                )
            )

    return violations


def check_android_host_transition_actor_boundary(repository: Path) -> list[Violation]:
    """Keep Host admission, claim, preparation, recovery, and settlement under one writer."""

    violations: list[Violation] = []
    state_repository = repository / ANDROID_PLATFORM_STATE_REPOSITORY_SOURCE
    mutations = repository / ANDROID_HOST_MUTATION_OPERATIONS_SOURCE
    outbox_claim = repository / ANDROID_OUTBOX_CLAIM_COORDINATOR_SOURCE
    outbox_pump = repository / ANDROID_OUTBOX_PUMP_SOURCE
    start_prepare = repository / ANDROID_START_PREPARE_OUTBOX_WORKER_SOURCE
    reload_prepare = repository / ANDROID_RELOAD_PREPARE_OUTBOX_WORKER_SOURCE
    reserved_stop_promoter = repository / ANDROID_RESERVED_STOP_PROMOTER_SOURCE
    permission_settlement = repository / ANDROID_VPN_PERMISSION_SETTLEMENT_WORKER_SOURCE
    notification_settlement = repository / ANDROID_NOTIFICATION_SETTLEMENT_WORKER_SOURCE
    durable_outbox_reconciler = repository / ANDROID_DURABLE_OUTBOX_RECONCILER_SOURCE
    durable_outbox_adapters = (
        repository / ANDROID_DURABLE_OUTBOX_AUTHORITATIVE_ADAPTERS_SOURCE
    )
    native_outbox_worker = repository / ANDROID_NATIVE_OUTBOX_WORKER_SOURCE
    core_runtime_commit_stager = repository / ANDROID_CORE_RUNTIME_COMMIT_STAGER_SOURCE
    core_runtime_snapshot_reconcile = (
        repository / ANDROID_CORE_RUNTIME_SNAPSHOT_RECONCILE_SOURCE
    )
    decision_cache_expiry = repository / ANDROID_DECISION_CACHE_EXPIRY_COORDINATOR_SOURCE
    process_runtime = repository / ANDROID_STATE_PROCESS_RUNTIME_SOURCE
    idle_runtime_recovery = repository / ANDROID_IDLE_NATIVE_RUNTIME_RECOVERY_SOURCE

    if not state_repository.exists():
        violations.append(
            Violation(state_repository, "process-serialized Authority transition owner is missing")
        )
    else:
        source = state_repository.read_text(encoding="utf-8")
        body = _kotlin_named_function_body(source, "applyAuthorityTransition")
        if body is None:
            violations.append(
                Violation(state_repository, "Repository Authority transition primitive is missing")
            )
        else:
            for marker in (
                "val current = owned(requireNotNull(resolveAuthorityCache().authority))",
                "planner(current)",
                "authority = commit(transition.transaction)",
                "transition.authority !== current",
            ):
                if marker not in body:
                    violations.append(
                        Violation(
                            state_repository,
                            "Repository Authority transition primitive lost: " + marker,
                        )
                    )
        if re.search(
            r"@Synchronized\s+fun\s+applyAuthorityTransition\s*\(",
            _mask_kotlin_non_code(source),
        ) is None:
            violations.append(
                Violation(
                    state_repository,
                    "Repository Authority transition primitive must share the commit monitor",
                )
            )
        if "AndroidPlatformControlStateSnapshot" in source:
            for marker in (
                "val reservedStopPending: Boolean",
                "reservedStopPending = authority.host.lifecycleOwnership.reservedStop != null",
            ):
                if marker not in source:
                    violations.append(
                        Violation(
                            state_repository,
                            "latency-bounded control state lost Reserved Stop presentation: "
                            + marker,
                        )
                    )

    if not mutations.exists():
        violations.append(Violation(mutations, "Android Host mutation admission is missing"))
    else:
        source = mutations.read_text(encoding="utf-8")
        code = _mask_kotlin_non_code(source)
        apply_body = _kotlin_named_function_body(source, "applyNewOrReplay")
        if apply_body is None or "repository.applyAuthorityTransition" not in apply_body:
            violations.append(
                Violation(
                    mutations,
                    "Host command admission must plan and commit through the Repository transition owner",
                )
            )
        if "repository.commit(" in code:
            violations.append(
                Violation(
                    mutations,
                    "Host command admission must not restore a split Repository commit",
                )
            )
        if "val applied = applyNewOrReplay(" not in code:
            violations.append(
                Violation(
                    mutations,
                    "Host command execution must enter the atomic admission path",
                )
            )

    if not outbox_claim.exists():
        violations.append(Violation(outbox_claim, "Android outbox claim coordinator is missing"))
    else:
        source = outbox_claim.read_text(encoding="utf-8")
        code = _mask_kotlin_non_code(source)
        claim_body = _kotlin_named_function_body(source, "claim")
        recovery_claim_body = _kotlin_named_function_body(
            source, "claimAfterRecoveryWake"
        )
        apply_body = _kotlin_named_function_body(source, "applyClaim")
        plan_body = _kotlin_named_function_body(source, "planClaim")
        if (
            claim_body is None
            or "applyClaim(" not in claim_body
            or "expectedClaimAttempt = null" not in claim_body
        ):
            violations.append(
                Violation(
                    outbox_claim,
                    "generic outbox claim must enter the shared atomic claim path",
                )
            )
        if (
            recovery_claim_body is None
            or "recoveryWakeAttempt > 0" not in recovery_claim_body
            or "expectedClaimAttempt = recoveryWakeAttempt" not in recovery_claim_body
        ):
            violations.append(
                Violation(
                    outbox_claim,
                    "native outbox claim must bind the exact pre-armed recovery attempt",
                )
            )
        if (
            apply_body is None
            or "repository.applyAuthorityTransition" not in apply_body
            or "claim = effect.exactClaim" not in apply_body
        ):
            violations.append(
                Violation(
                    outbox_claim,
                    "outbox claim must release its capability only after the Repository transition owner",
                )
            )
        if plan_body is None:
            violations.append(Violation(outbox_claim, "atomic outbox claim planner is missing"))
        else:
            for marker in (
                "locate(current, ticket)",
                "AndroidHostDurableAggregatePolicy.claimEffect",
                "AndroidPlatformStateAuthorityTransition.Replay(current)",
                "AndroidPlatformStateAuthorityCommit(",
                "postCommitWork = null",
                "claim.attempt != expectedClaimAttempt",
                "AndroidPlatformStateConflictException(",
            ):
                if marker not in plan_body:
                    violations.append(
                        Violation(
                            outbox_claim,
                            "atomic outbox claim planner lost: " + marker,
                        )
                    )
        if "repository.commit(" in code:
            violations.append(
                Violation(
                    outbox_claim,
                    "outbox claim must not restore split wake validation and Repository commit",
                )
            )

    if not outbox_pump.exists():
        violations.append(Violation(outbox_pump, "Android outbox pump is missing"))
    else:
        source = outbox_pump.read_text(encoding="utf-8")
        code = _mask_kotlin_non_code(source)
        native_claim_body = _kotlin_named_function_body(
            source, "claimNativeAfterRecoveryWake"
        )
        if native_claim_body is None:
            violations.append(
                Violation(outbox_pump, "native recovery-wake claim protocol is missing")
            )
        else:
            for marker in (
                "repository.snapshotAuthority()",
                "recoveryWakeScheduler.arm(",
                "claimCoordinator.claimAfterRecoveryWake(",
                "recoveryWakeAttempt = claim.attempt",
            ):
                if marker not in native_claim_body:
                    violations.append(
                        Violation(
                            outbox_pump,
                            "native recovery-wake claim protocol lost: " + marker,
                        )
                    )
            if native_claim_body.find(
                "recoveryWakeScheduler.arm("
            ) > native_claim_body.find("claimCoordinator.claimAfterRecoveryWake("):
                violations.append(
                    Violation(
                        outbox_pump,
                        "native recovery wake must be armed before entering the claim actor",
                    )
                )
        if "repository.commit(" in code:
            violations.append(
                Violation(
                    outbox_pump,
                    "outbox pump must not restore a split Repository claim commit",
                )
            )

    if not start_prepare.exists():
        violations.append(Violation(start_prepare, "Android Start preparation worker is missing"))
    else:
        source = start_prepare.read_text(encoding="utf-8")
        code = _mask_kotlin_non_code(source)
        execute_body = _kotlin_named_function_body(source, "execute")
        interactive_permission_body = _kotlin_named_function_body(source, "decideInteractivePermission")
        prepared_body = _kotlin_named_function_body(source, "applyPreparedStart")
        reject_body = _kotlin_named_function_body(source, "rejectTerminal")
        actor_body = _kotlin_named_function_body(source, "applyClaimTransition")
        if execute_body is None:
            violations.append(Violation(start_prepare, "Start preparation entry is missing"))
        else:
            external_markers = (
                "coreArtifact.prepare(",
                "decideInteractivePermission(",
                "armDecisionCacheExpiry(",
            )
            for marker in external_markers + ("applyPreparedStart(", "scheduler.schedule(ticket)"):
                if marker not in execute_body:
                    violations.append(
                        Violation(
                            start_prepare,
                            "Start preparation transition protocol lost: " + marker,
                        )
                    )
            actor_entry = execute_body.find("applyPreparedStart(")
            if any(execute_body.find(marker) > actor_entry for marker in external_markers):
                violations.append(
                    Violation(
                        start_prepare,
                        "Start preparation must freeze external results before entering the transition owner",
                    )
                )
            if execute_body.find("scheduler.schedule(ticket)") < actor_entry:
                violations.append(
                    Violation(
                        start_prepare,
                        "Start successor wake must remain after the atomic Authority transition",
                    )
                )
            establish_only_route = _normalized_kotlin_code(
                """
                if (payload.establishOnly) {
                    AndroidPlatformStartPermissionRoute.EstablishOnly(successorEffectID)
                } else {
                    decideInteractivePermission(claim, materialization, successorEffectID, nowUnixMs)
                }
                """
            )
            if (
                establish_only_route not in _normalized_kotlin_code(execute_body)
                or interactive_permission_body is None
                or "permissionDecision.decide()" not in interactive_permission_body
                or code.count("permissionDecision.decide()") != 1
            ):
                violations.append(
                    Violation(start_prepare, "only interactive Start may probe or request VPN permission"),
                )
        if (
            prepared_body is None
            or "applyClaimTransition(" not in prepared_body
            or "AndroidPlatformStateAuthorityTransitionPolicy.continuePreparedStart(" not in prepared_body
        ):
            violations.append(
                Violation(
                    start_prepare,
                    "successful Start preparation must use the shared claim transition actor",
                )
            )
        if (
            reject_body is None
            or "applyClaimTransition(" not in reject_body
            or "AndroidPlatformStateAuthorityTransitionPolicy.rejectStartPreparation(" not in reject_body
        ):
            violations.append(
                Violation(
                    start_prepare,
                    "terminal Start preparation must use the shared claim transition actor",
                )
            )
        if actor_body is None:
            violations.append(Violation(start_prepare, "Start claim transition actor is missing"))
        else:
            for marker in (
                "repository.applyAuthorityTransition",
                "locate(current, claim)",
                "AndroidPlatformStateAuthorityTransition.Replay(current)",
                "requireExactClaimedContext(located, claim, nowUnixMs)",
                "planner(current, located)",
            ):
                if marker not in actor_body:
                    violations.append(
                        Violation(
                            start_prepare,
                            "Start claim transition actor lost: " + marker,
                        )
                    )
        if "repository.commit(" in code:
            violations.append(
                Violation(
                    start_prepare,
                    "Start preparation must not restore split claim planning and Repository commit",
                )
            )

    if not reload_prepare.exists():
        violations.append(
            Violation(reload_prepare, "Android Reload preparation worker is missing")
        )
    else:
        source = reload_prepare.read_text(encoding="utf-8")
        code = _mask_kotlin_non_code(source)
        execute_body = _kotlin_named_function_body(source, "execute")
        prepared_body = _kotlin_named_function_body(source, "applyPreparedReload")
        reject_body = _kotlin_named_function_body(source, "rejectTerminal")
        actor_body = _kotlin_named_function_body(source, "applyClaimTransition")
        if execute_body is None:
            violations.append(Violation(reload_prepare, "Reload preparation entry is missing"))
        else:
            external_markers = (
                "controllerSecret.secretFor(",
                "coreArtifact.prepare(",
                "observeExactNativeTopology(",
                "armDecisionCacheExpiry(",
            )
            for marker in external_markers + (
                "applyPreparedReload(",
                "scheduler.schedule(ticket)",
            ):
                if marker not in execute_body:
                    violations.append(
                        Violation(
                            reload_prepare,
                            "Reload preparation transition protocol lost: " + marker,
                        )
                    )
            actor_entry = execute_body.find("applyPreparedReload(")
            if any(execute_body.find(marker) > actor_entry for marker in external_markers):
                violations.append(
                    Violation(
                        reload_prepare,
                        "Reload preparation must freeze external results before entering the transition owner",
                    )
                )
            if execute_body.find("scheduler.schedule(ticket)") < actor_entry:
                violations.append(
                    Violation(
                        reload_prepare,
                        "Reload successor wake must remain after the atomic Authority transition",
                    )
                )
        if prepared_body is None:
            violations.append(
                Violation(reload_prepare, "successful Reload claim transition is missing")
            )
        else:
            for marker in (
                "applyClaimTransition(",
                "requireCurrentApplied(located, claim)",
                "materialize(",
                "completeCoveredCoreRuntimeSnapshot(",
                "continuePreparedReload(",
                "continuePreparedCoreRuntimeStart(",
                "continuePreparedCoreRuntimeReload(",
            ):
                if marker not in prepared_body:
                    violations.append(
                        Violation(
                            reload_prepare,
                            "successful Reload preparation actor lost: " + marker,
                        )
                    )
        if (
            reject_body is None
            or "applyClaimTransition(" not in reject_body
            or "AndroidPlatformReloadAuthorityTransitionPolicy.rejectPreparation(" not in reject_body
        ):
            violations.append(
                Violation(
                    reload_prepare,
                    "terminal Reload preparation must use the shared claim transition actor",
                )
            )
        if actor_body is None:
            violations.append(
                Violation(reload_prepare, "Reload claim transition actor is missing")
            )
        else:
            for marker in (
                "repository.applyAuthorityTransition",
                "locate(current, claim)",
                "AndroidPlatformStateAuthorityTransition.Replay(current)",
                "requireExactClaimedContext(located, claim, nowUnixMs)",
                "planner(current, located)",
            ):
                if marker not in actor_body:
                    violations.append(
                        Violation(
                            reload_prepare,
                            "Reload claim transition actor lost: " + marker,
                        )
                    )
        if "repository.commit(" in code:
            violations.append(
                Violation(
                    reload_prepare,
                    "Reload preparation must not restore split claim planning and Repository commit",
                )
            )

    if not reserved_stop_promoter.exists():
        violations.append(
            Violation(reserved_stop_promoter, "Android Reserved Stop promoter is missing")
        )
    else:
        source = reserved_stop_promoter.read_text(encoding="utf-8")
        code = _mask_kotlin_non_code(source)
        promote_body = _kotlin_named_function_body(source, "promote")
        if promote_body is None:
            violations.append(
                Violation(reserved_stop_promoter, "Reserved Stop promotion entry is missing")
            )
        else:
            for marker in (
                "repeat(MAX_CAS_ATTEMPTS)",
                "repository.applyAuthorityTransition",
                "current.host.lifecycleOwnership.reservedStop",
                "AndroidPlatformStopAuthorityTransitionPolicy.promoteReservedStop(",
                "if (!applied.committed)",
                "applied.authority.host.lifecycleOwnership.reservedStop",
                "outboxScheduler.schedule(",
            ):
                if marker not in promote_body:
                    violations.append(
                        Violation(
                            reserved_stop_promoter,
                            "Reserved Stop transition owner lost: " + marker,
                        )
                    )
            actor_entry = promote_body.find("repository.applyAuthorityTransition")
            if promote_body.find("outboxScheduler.schedule(") < actor_entry:
                violations.append(
                    Violation(
                        reserved_stop_promoter,
                        "Reserved Stop wake must remain after the atomic Authority transition",
                    )
                )
        if "repository.snapshotAuthority(" in code or "repository.commit(" in code:
            violations.append(
                Violation(
                    reserved_stop_promoter,
                    "Reserved Stop promotion must not restore split snapshot planning and commit",
                )
            )

    if not permission_settlement.exists():
        violations.append(
            Violation(permission_settlement, "Android VPN permission settlement worker is missing")
        )
    else:
        source = permission_settlement.read_text(encoding="utf-8")
        code = _mask_kotlin_non_code(source)
        settle_body = _kotlin_named_function_body(source, "settle")
        if settle_body is None:
            violations.append(
                Violation(permission_settlement, "VPN permission settlement entry is missing")
            )
        else:
            for marker in (
                "repeat(MAX_CAS_ATTEMPTS)",
                "repository.applyAuthorityTransition",
                "val located = locate(current, claim)",
                "requireExactPendingContext(located, claim, nowUnixMs)",
                "expireToUnknown(current, claim, nowUnixMs)",
                "AndroidPlatformStateAuthorityTransitionPolicy.grantVpnPermission(",
                "AndroidPlatformStateAuthorityTransitionPolicy.rejectVpnPermission(",
                "val located = locate(applied.authority, claim)",
                "if (!applied.committed)",
                "applied.postCommitWork?.let(scheduler::schedule)",
            ):
                if marker not in settle_body:
                    violations.append(
                        Violation(
                            permission_settlement,
                            "VPN permission settlement transition owner lost: " + marker,
                        )
                    )
            actor_entry = settle_body.find("repository.applyAuthorityTransition")
            scheduler_entry = settle_body.find(
                "applied.postCommitWork?.let(scheduler::schedule)"
            )
            if scheduler_entry < actor_entry:
                violations.append(
                    Violation(
                        permission_settlement,
                        "VPN permission successor wake must remain after the atomic Authority transition",
                    )
                )
        if "repository.snapshotAuthority(" in code or "repository.commit(" in code:
            violations.append(
                Violation(
                    permission_settlement,
                    "VPN permission settlement must not restore split snapshot planning and commit",
                )
            )

    if not notification_settlement.exists():
        violations.append(
            Violation(notification_settlement, "Android notification settlement worker is missing")
        )
    else:
        source = notification_settlement.read_text(encoding="utf-8")
        code = _mask_kotlin_non_code(source)
        execute_body = _kotlin_named_function_body(source, "execute")
        published_body = _kotlin_named_function_body(source, "settlePublishedOutcome")
        release_body = _kotlin_named_function_body(source, "commitNotAppliedRelease")
        if execute_body is None or "notification.publish(request)" not in execute_body:
            violations.append(
                Violation(
                    notification_settlement,
                    "notification framework publication boundary is missing",
                )
            )
        if published_body is None:
            violations.append(
                Violation(notification_settlement, "terminal notification settlement is missing")
            )
        else:
            for marker in (
                "repository.applyAuthorityTransition",
                "val located = locate(current, claim)",
                "requireExactClaimedContext(located, claim, completedUnixMs)",
                "AndroidHostDurableAggregatePolicy.settleAndComplete(",
                "hostCandidateTransition(current, candidate)",
                "val committed = applied.authority",
                "wakeReadySuccessor(committed, claim)",
            ):
                if marker not in published_body:
                    violations.append(
                        Violation(
                            notification_settlement,
                            "terminal notification transition owner lost: " + marker,
                        )
                    )
            if published_body.find("wakeReadySuccessor(committed, claim)") < published_body.find(
                "repository.applyAuthorityTransition"
            ):
                violations.append(
                    Violation(
                        notification_settlement,
                        "notification successor wake must remain after the terminal Authority transition",
                    )
                )
        if release_body is None:
            violations.append(
                Violation(notification_settlement, "NotApplied notification release is missing")
            )
        else:
            for marker in (
                "repository.applyAuthorityTransition",
                "AndroidHostCommandEffectPolicy.isExactNotAppliedRelease(",
                "AndroidHostDurableAggregatePolicy.releaseClaimNotApplied(",
                "hostCandidateTransition(current, candidate)",
                "if (conflicts < MAX_NOT_APPLIED_CAS_ATTEMPTS)",
                "scheduleReleasedRetry(applied.authority, claim, nowUnixMs)",
            ):
                if marker not in release_body:
                    violations.append(
                        Violation(
                            notification_settlement,
                            "NotApplied notification transition owner lost: " + marker,
                        )
                    )
            if release_body.find(
                "scheduleReleasedRetry(applied.authority, claim, nowUnixMs)"
            ) < release_body.find("repository.applyAuthorityTransition"):
                violations.append(
                    Violation(
                        notification_settlement,
                        "notification delayed retry must remain after the release Authority transition",
                    )
                )
        if "repository.commit(" in code:
            violations.append(
                Violation(
                    notification_settlement,
                    "notification settlement must not restore direct Repository commit",
                )
            )

    if not durable_outbox_reconciler.exists():
        violations.append(
            Violation(durable_outbox_reconciler, "durable outbox reconciler is missing")
        )
    else:
        source = durable_outbox_reconciler.read_text(encoding="utf-8")
        code = _mask_kotlin_non_code(source)
        reconcile_body = _kotlin_named_function_body(source, "reconcileOnce")
        prepare_body = _kotlin_named_function_body(source, "prepareAuthorityInputs")
        expired_body = _kotlin_named_function_body(
            source, "applyExpiredClaimTransition"
        )
        resolution_body = _kotlin_named_function_body(
            source, "applyResolutionTransition"
        )
        apply_body = _kotlin_named_function_body(source, "applyTransition")
        if reconcile_body is None:
            violations.append(
                Violation(durable_outbox_reconciler, "durable outbox reconciliation entry is missing")
            )
        else:
            for marker in (
                "val proof = observe(",
                "prepareAuthorityInputs(",
                "applyExpiredClaimTransition(",
                "prepareResolutionObservation(",
                "applyResolutionTransition(",
                "postCommitScheduler.schedule(ticket)",
            ):
                if marker not in reconcile_body:
                    violations.append(
                        Violation(
                            durable_outbox_reconciler,
                            "durable outbox reconciliation protocol lost: " + marker,
                        )
                    )
            if (
                reconcile_body.find("val proof = observe(")
                > reconcile_body.find("applyExpiredClaimTransition(")
                or reconcile_body.find("prepareResolutionObservation(")
                > reconcile_body.find("applyResolutionTransition(")
            ):
                violations.append(
                    Violation(
                        durable_outbox_reconciler,
                        "outbox observation and resolver preparation must stay before the transition owner",
                    )
                )
            if reconcile_body.find("postCommitScheduler.schedule(ticket)") < reconcile_body.find(
                "applyResolutionTransition("
            ):
                violations.append(
                    Violation(
                        durable_outbox_reconciler,
                        "outbox reconciliation wake must remain after the Authority transition",
                    )
                )
            if "postCommitLifecycleScan" in reconcile_body:
                lifecycle_scan = reconcile_body.find("if (postCommitLifecycleScan())")
                ready_rebind = reconcile_body.find("readyTicketAfterLifecycle(current, it)")
                ready_wake = reconcile_body.find("postCommitScheduler.schedule(ticket)")
                if not 0 <= lifecycle_scan < ready_rebind < ready_wake:
                    violations.append(
                        Violation(
                            durable_outbox_reconciler,
                            "Reserved Stop lifecycle promotion must run before a recovered Ready wake",
                        )
                    )
        if prepare_body is None or "resolver.prepare(" not in prepare_body:
            violations.append(
                Violation(
                    durable_outbox_reconciler,
                    "durable outbox storage inputs must be prepared outside the actor",
                )
            )
        if expired_body is None:
            violations.append(
                Violation(durable_outbox_reconciler, "expired-claim transition actor is missing")
            )
        else:
            for marker in (
                "applyTransition { current ->",
                "val ownerEffect = locate(current, target)",
                "preparationMatches(current, target, preparation)",
                "AndroidHostDurableAggregatePolicy.expireEffectToUnknown(",
                "expiredClaimTransaction(",
            ):
                if marker not in expired_body:
                    violations.append(
                        Violation(
                            durable_outbox_reconciler,
                            "expired-claim transition owner lost: " + marker,
                        )
                    )
        if resolution_body is None:
            violations.append(
                Violation(durable_outbox_reconciler, "outbox resolution transition actor is missing")
            )
        else:
            for marker in (
                "applyTransition { current ->",
                "val ownerEffect = locate(current, target)",
                "preparationMatches(current, target, prepared.preparation)",
                "validateResolutionEffect(ownerEffect, route, prepared.proof, nowUnixMs)",
                "resolver.resolveUnknown(request)",
                "resolver.resolveSupersededProcessClaim(request)",
                "bindNativeRuntimeFence(",
            ):
                if marker not in resolution_body:
                    violations.append(
                        Violation(
                            durable_outbox_reconciler,
                            "outbox resolution transition owner lost: " + marker,
                        )
                    )
            if "observer.observe(" in resolution_body or "resolver.prepare(" in resolution_body:
                violations.append(
                    Violation(
                        durable_outbox_reconciler,
                        "outbox resolution actor must not perform external observation or storage preparation",
                    )
                )
        if apply_body is None or "repository.applyAuthorityTransition" not in apply_body:
            violations.append(
                Violation(
                    durable_outbox_reconciler,
                    "durable outbox planners must commit through the Repository transition owner",
                )
            )
        if "repository.commit(" in code:
            violations.append(
                Violation(
                    durable_outbox_reconciler,
                    "durable outbox reconciliation must not restore a direct Repository commit",
                )
            )

    if not durable_outbox_adapters.exists():
        violations.append(
            Violation(
                durable_outbox_adapters,
                "durable outbox authoritative resolver is missing",
            )
        )
    else:
        source = durable_outbox_adapters.read_text(encoding="utf-8")
        resolver_scope = _kotlin_named_type_scope(
            source, "AndroidPlatformPolicyOutboxAuthoritativeResolver"
        )
        prepare_body = (
            _kotlin_named_function_body(resolver_scope, "prepare")
            if resolver_scope is not None
            else None
        )
        if resolver_scope is None:
            violations.append(
                Violation(durable_outbox_adapters, "policy outbox resolver scope is missing")
            )
        else:
            resolver_code = _mask_kotlin_non_code(resolver_scope)
            if (
                prepare_body is None
                or "repository.readArtifact(" not in prepare_body
                or "strictUtf8(bytes)" not in prepare_body
            ):
                violations.append(
                    Violation(
                        durable_outbox_adapters,
                        "outbox artifact bytes must be frozen by the external preparation phase",
                    )
                )
            if resolver_code.count("repository.readArtifact(") != 1:
                violations.append(
                    Violation(
                        durable_outbox_adapters,
                        "outbox resolver must not read artifacts outside its preparation phase",
                    )
                )
            for marker in (
                "prepared.configByContent[descriptor.content]",
                "authoritative resolution prepared artifact is absent",
            ):
                if marker not in resolver_scope:
                    violations.append(
                        Violation(
                            durable_outbox_adapters,
                            "pure outbox resolver lost prepared artifact input: " + marker,
                        )
                    )
            if "private fun resolveNativeStart(" in resolver_scope:
                for marker in (
                    "request.proof.confirmsInterruptedStart()",
                    "resolveNativeStart(request)",
                ):
                    if marker not in resolver_scope:
                        violations.append(
                            Violation(
                                durable_outbox_adapters,
                                "user Start superseded-process failure routing is missing: "
                                + marker,
                            )
                        )
            if "repository.commit(" in resolver_code or "repository.snapshotAuthority(" in resolver_code:
                violations.append(
                    Violation(
                        durable_outbox_adapters,
                        "authoritative outbox resolver must remain commit-free and snapshot-free",
                    )
                )

    if not native_outbox_worker.exists():
        violations.append(
            Violation(native_outbox_worker, "native outbox transition owner is missing")
        )
    else:
        source = native_outbox_worker.read_text(encoding="utf-8")
        code = _mask_kotlin_non_code(source)
        worker_scope = _kotlin_named_type_scope(source, "AndroidPlatformNativeOutboxWorker")
        execute_body = (
            _kotlin_named_function_body(worker_scope, "execute")
            if worker_scope is not None
            else None
        )
        terminal_body = (
            _kotlin_named_function_body(worker_scope, "commitTerminalOutcome")
            if worker_scope is not None
            else None
        )
        release_body = (
            _kotlin_named_function_body(worker_scope, "commitNotAppliedRelease")
            if worker_scope is not None
            else None
        )
        if execute_body is None:
            violations.append(
                Violation(native_outbox_worker, "native outbox execute boundary is missing")
            )
        else:
            execute_code = re.sub(r"\s+", "", _mask_kotlin_non_code(execute_body))
            dispatch_marker = "valdispatchRequest=when(valrequest=prepared.request){"
            dispatch = execute_code.find(dispatch_marker)
            dispatch_end = _kotlin_balanced_end(
                execute_code, dispatch + len(dispatch_marker) - 1, "{", "}",
            ) if dispatch >= 0 else None
            dispatch_code = execute_code[dispatch + len(dispatch_marker):dispatch_end] if dispatch_end is not None else ""
            expected_dispatch = "".join(
                f"isAndroidPlatformNativeEffectRequest.{kind}->request.copy(appliedSourceReceipt=appliedSourceReceipt)"
                for kind in ("Start", "Reload", "Rollback")
            ) + "isAndroidPlatformNativeEffectRequest.Stop,isAndroidPlatformNativeEffectRequest.Cleanup->request"
            native_call = execute_code.find("native.execute(dispatchRequest)")
            completed = execute_code.find("valcompletedUnixMs=clock.now()")
            proof = execute_code.find("effectProof(claim,prepared.request,outcome,witness,completedUnixMs)")
            terminal_call = execute_code.find(
                "commitTerminalOutcome(claim,prepared,proof,completedUnixMs)"
            )
            if (
                dispatch < 0
                or dispatch_end is None
                or dispatch_code != expected_dispatch
                or native_call < 0
                or completed < 0
                or proof < 0
                or terminal_call < 0
                or execute_code.count("native.execute(") != 1
                or not (dispatch < dispatch_end < native_call < completed < proof < terminal_call)
            ):
                violations.append(
                    Violation(
                        native_outbox_worker,
                        "native result must be frozen outside the transition owner before settlement",
                    )
                )
        if terminal_body is None:
            violations.append(
                Violation(native_outbox_worker, "native terminal transition actor is missing")
            )
        else:
            for marker in (
                "repository.applyAuthorityTransition { current ->",
                "val located = locate(current, claim)",
                "requireExactClaimedContext(located, claim, completedUnixMs)",
                "requirePreparedRequestContext(located, prepared)",
                "completeTransition(located, prepared, proof, completedUnixMs)",
                "bindNativeRuntimeFence(transition.transaction, proof)",
                "reconcileTerminalCommit(claim, proof, failure)",
                "requireExactTerminalSettlement(settled, claim, proof)",
                "wakeReadySuccessor(applied.authority, claim)",
            ):
                if marker not in terminal_body:
                    violations.append(
                        Violation(
                            native_outbox_worker,
                            "native terminal transition owner lost: " + marker,
                        )
                    )
            for forbidden in (
                "native.execute(",
                "repository.readArtifact(",
                "repository.snapshotAuthority(",
            ):
                if forbidden in terminal_body:
                    violations.append(
                        Violation(
                            native_outbox_worker,
                            "native terminal actor contains an external boundary: " + forbidden,
                        )
                    )
        if release_body is None:
            violations.append(
                Violation(native_outbox_worker, "native NotApplied transition actor is missing")
            )
        else:
            for marker in (
                "repository.applyAuthorityTransition { current ->",
                "AndroidHostCommandEffectPolicy.isExactNotAppliedRelease(",
                "requireExactClaimedContext(located, claim, nowUnixMs)",
                "AndroidPlatformNativePreDispatchReleaseAuthorityTransitionPolicy.release(",
                "scheduleReleasedClaim(applied.authority, claim, nowUnixMs)",
            ):
                if marker not in release_body:
                    violations.append(
                        Violation(
                            native_outbox_worker,
                            "native NotApplied transition owner lost: " + marker,
                        )
                    )
        for marker in (
            "private fun replayTerminalSettlement(",
            "requireExactTerminalSettlement(located, claim, proof)",
            "private fun AndroidHostCommandEffect.matchesExactProof(",
        ):
            if marker not in source:
                violations.append(
                    Violation(
                        native_outbox_worker,
                        "post-native reconciliation lost exact terminal proof classification: "
                        + marker,
                    )
                )
        if "repository.commit(" in code:
            violations.append(
                Violation(
                    native_outbox_worker,
                    "native outbox settlement must not restore a direct Repository commit",
                )
            )

    if not core_runtime_commit_stager.exists():
        violations.append(
            Violation(
                core_runtime_commit_stager,
                "Core runtime commit staging transition owner is missing",
            )
        )
    else:
        source = core_runtime_commit_stager.read_text(encoding="utf-8")
        code = _mask_kotlin_non_code(source)
        stager_scope = _kotlin_named_type_scope(source, "AndroidCoreRuntimeCommitStager")
        stage_body = (
            _kotlin_named_function_body(stager_scope, "stage")
            if stager_scope is not None
            else None
        )
        planner_body = (
            _kotlin_named_function_body(stager_scope, "planTransition")
            if stager_scope is not None
            else None
        )
        durable_result_body = (
            _kotlin_named_function_body(stager_scope, "durableResult")
            if stager_scope is not None
            else None
        )
        if stage_body is None:
            violations.append(
                Violation(core_runtime_commit_stager, "Core runtime staging boundary is missing")
            )
        else:
            for marker in (
                "val nowUnixMs = positiveClock()",
                "repeat(MAX_CAS_ATTEMPTS)",
                "repository.applyAuthorityTransition { current ->",
                "planTransition(current, commit, internalLogicalID, nowUnixMs)",
                "val existing = applied.authority.host.commands[internalLogicalID]",
                "durableResult(commit, applied, existing)",
            ):
                if marker not in stage_body:
                    violations.append(
                        Violation(
                            core_runtime_commit_stager,
                            "Core runtime staging transition owner lost: " + marker,
                        )
                    )
            if stage_body.find("positiveClock()") > stage_body.find(
                "repository.applyAuthorityTransition { current ->"
            ):
                violations.append(
                    Violation(
                        core_runtime_commit_stager,
                        "Core runtime staging must freeze its clock before the transition owner",
                    )
                )
        if planner_body is None:
            violations.append(
                Violation(core_runtime_commit_stager, "Core runtime staging planner is missing")
            )
        else:
            for marker in (
                "current.host.commands[internalLogicalID]",
                "requireReplayIdentity(commit, existing)",
                "classifyTarget(current, commit, profileID)",
                "requireRecoverableIdentity(current, commit.ref, nowUnixMs)",
                "AndroidPlatformCoreRuntimeCommitAuthorityTransitionPolicy.reserve(",
            ):
                if marker not in planner_body:
                    violations.append(
                        Violation(
                            core_runtime_commit_stager,
                            "Core runtime staging owner-current planning lost: " + marker,
                        )
                    )
            for forbidden in (
                "repository.",
                "scheduleSafely(",
                "outboxScheduler.",
                "clock(",
            ):
                if forbidden in planner_body:
                    violations.append(
                        Violation(
                            core_runtime_commit_stager,
                            "Core runtime staging planner contains an external boundary: "
                            + forbidden,
                        )
                    )
        if durable_result_body is None or not all(
            marker in durable_result_body
            for marker in (
                "val ticket = readyTicket(applied.authority, existing.ref)",
                "applied.postCommitWork != ticket",
                "ticket?.let(::scheduleSafely)",
            )
        ):
            violations.append(
                Violation(
                    core_runtime_commit_stager,
                    "Core runtime staging must validate durable work before post-owner wake",
                )
            )
        if "repository.commit(" in code or "repository.snapshotAuthority(" in code:
            violations.append(
                Violation(
                    core_runtime_commit_stager,
                    "Core runtime staging must not restore split Repository planning and commit",
                )
            )

    if not core_runtime_snapshot_reconcile.exists():
        violations.append(
            Violation(
                core_runtime_snapshot_reconcile,
                "Core runtime snapshot reconciliation transition owner is missing",
            )
        )
    else:
        source = core_runtime_snapshot_reconcile.read_text(encoding="utf-8")
        code = _mask_kotlin_non_code(source)
        stopper_scope = _kotlin_named_type_scope(
            source,
            "AndroidCoreRuntimeLineageFailClosedStopper",
        )
        scanner_scope = _kotlin_named_type_scope(
            source,
            "AndroidCoreRuntimeProcessStartSnapshotScanner",
        )
        scanner_reconcile = (
            _kotlin_named_function_body(scanner_scope, "reconcile")
            if scanner_scope is not None
            else None
        )
        stopper_stage = (
            _kotlin_named_function_body(stopper_scope, "stage")
            if stopper_scope is not None
            else None
        )
        stopper_plan = (
            _kotlin_named_function_body(stopper_scope, "planTransition")
            if stopper_scope is not None
            else None
        )
        snapshot_scope = _kotlin_named_type_scope(
            source,
            "AndroidCoreRuntimeSnapshotStager",
        )
        snapshot_stage = (
            _kotlin_named_function_body(snapshot_scope, "stage")
            if snapshot_scope is not None
            else None
        )
        settle_stale = (
            _kotlin_named_function_body(snapshot_scope, "settleStalePending")
            if snapshot_scope is not None
            else None
        )
        promote_pending = (
            _kotlin_named_function_body(snapshot_scope, "promotePending")
            if snapshot_scope is not None
            else None
        )
        stage_plan = (
            _kotlin_named_function_body(snapshot_scope, "planStage")
            if snapshot_scope is not None
            else None
        )
        stale_plan = (
            _kotlin_named_function_body(snapshot_scope, "planSettleStalePending")
            if snapshot_scope is not None
            else None
        )
        promotion_plan = (
            _kotlin_named_function_body(snapshot_scope, "planPendingPromotion")
            if snapshot_scope is not None
            else None
        )
        transition_applier = (
            _kotlin_named_function_body(snapshot_scope, "applyTransition")
            if snapshot_scope is not None
            else None
        )
        if stopper_stage is None:
            violations.append(
                Violation(
                    core_runtime_snapshot_reconcile,
                    "Core lineage fail-closed Stop transition owner is missing",
                )
            )
        else:
            for marker in (
                "val admissionNow = clock().takeIf { it > 0 }",
                "repeat(MAX_CAS_ATTEMPTS)",
                "repository.applyAuthorityTransition { current ->",
                "snapshotCommandRef",
                "val planned = planTransition(",
                "val retained = applied.authority.host.commands[ref.logicalID]",
                "applied.postCommitWork != ticket",
                "outboxScheduler.schedule(wake)",
            ):
                if marker not in stopper_stage:
                    violations.append(
                        Violation(
                            core_runtime_snapshot_reconcile,
                            "Core lineage Stop transition owner lost: " + marker,
                        )
                    )
            if stopper_stage.find("clock()") > stopper_stage.find(
                "repository.applyAuthorityTransition { current ->"
            ):
                violations.append(
                    Violation(
                        core_runtime_snapshot_reconcile,
                        "Core lineage Stop must freeze its clock before the transition owner",
                    )
                )
        if scanner_reconcile is None or not all(
            marker in scanner_reconcile
            for marker in (
                "if (staged is AndroidCoreRuntimeSnapshotStageResult.NoOp)",
                "failClosedStopper.stage(",
                "staged.commandRef",
            )
        ):
            violations.append(
                Violation(
                    core_runtime_snapshot_reconcile,
                    "process-start lineage Stop must bind the exact durable snapshot command",
                )
            )
        if stopper_plan is None:
            violations.append(
                Violation(
                    core_runtime_snapshot_reconcile,
                    "Core lineage fail-closed Stop planner is missing",
                )
            )
        else:
            for marker in (
                "current.host.commands[snapshotCommandRef.logicalID]",
                "AndroidCoreRuntimeSnapshotReloadPayloadCodec.decode(snapshot)",
                "cursor != snapshotPayload.activeSession",
                "appliedVersion.sameLineage(authoritativeCoreVersion)",
                "current.host.commands.values.firstOrNull",
                "AndroidControlV1HostCommandCanonicalizer.canonicalize(execute)",
                "AndroidPlatformStopAuthorityTransitionPolicy.reserveActiveStop(",
            ):
                if marker not in stopper_plan:
                    violations.append(
                        Violation(
                            core_runtime_snapshot_reconcile,
                            "Core lineage Stop owner-current planning lost: " + marker,
                        )
                    )
            for forbidden in ("repository.", "outboxScheduler.", "clock("):
                if forbidden in stopper_plan:
                    violations.append(
                        Violation(
                            core_runtime_snapshot_reconcile,
                            "Core lineage Stop planner contains an external boundary: "
                            + forbidden,
                        )
                    )
        required_entry_markers = {
            "snapshot staging": (
                snapshot_stage,
                (
                    "val now = positiveClock()",
                    "applyTransition { current ->",
                    "planStage(current, evidence, now, mode)",
                    "applied.postCommitWork != ticket",
                    "ticket?.takeIf { scheduleWake }?.let(::scheduleSafely)",
                    "if (outcome.promoteAfterCommit) promotePending(scheduleWake)",
                ),
            ),
            "stale pending settlement": (
                settle_stale,
                (
                    "val now = positiveClock()",
                    "applyTransition { current ->",
                    "planSettleStalePending(current, profileID, activeSession, now)",
                ),
            ),
            "pending promotion": (
                promote_pending,
                (
                    "val now = positiveClock()",
                    "applyTransition { current ->",
                    "planPendingPromotion(current, now)",
                    "applied.postCommitWork?.takeIf { scheduleWake }?.let(::scheduleSafely)",
                ),
            ),
        }
        for label, (body, markers) in required_entry_markers.items():
            if body is None:
                violations.append(
                    Violation(
                        core_runtime_snapshot_reconcile,
                        "Core runtime " + label + " transition owner is missing",
                    )
                )
                continue
            for marker in markers:
                if marker not in body:
                    violations.append(
                        Violation(
                            core_runtime_snapshot_reconcile,
                            "Core runtime " + label + " transition owner lost: " + marker,
                        )
                    )
            if body.find("positiveClock()") > body.find(
                "applyTransition { current ->"
            ):
                violations.append(
                    Violation(
                        core_runtime_snapshot_reconcile,
                        "Core runtime " + label + " must freeze its clock before the transition owner",
                    )
                )
        if transition_applier is None or "repository.applyAuthorityTransition(planner)" not in transition_applier:
            violations.append(
                Violation(
                    core_runtime_snapshot_reconcile,
                    "Core runtime snapshot planners lost the Repository transition adapter",
                )
            )
        required_planner_markers = {
            "snapshot staging": (
                stage_plan,
                (
                    "activeCursor(current, evidence)",
                    "decodedSnapshotCommands(current)",
                    "completePendingStaleTransition(current, stale.command, now)",
                    "requireEvidenceWindow(current, evidence, now)",
                    "stableApplied(current, active, evidence.profileID)",
                    "reservePending(",
                    "AndroidPlatformCoreRuntimeCommitAuthorityTransitionPolicy.reserve(",
                ),
            ),
            "stale pending settlement": (
                stale_plan,
                (
                    "decodedSnapshotCommands(current)",
                    "completePendingStaleTransition(current, pending.command, now)",
                ),
            ),
            "pending promotion": (
                promotion_plan,
                (
                    "decodedSnapshotCommands(current)",
                    "stableApplied(current, it, pending.payload.evidence.profileID)",
                    "completePendingCoveredTransition(current, pending.command, now)",
                    "completePendingStaleTransition(current, pending.command, now)",
                    "AndroidHostDurableAggregatePolicy.promoteSnapshotPending(",
                    "commitTransition(",
                ),
            ),
        }
        for label, (body, markers) in required_planner_markers.items():
            if body is None:
                violations.append(
                    Violation(
                        core_runtime_snapshot_reconcile,
                        "Core runtime " + label + " owner-current planner is missing",
                    )
                )
                continue
            for marker in markers:
                if marker not in body:
                    violations.append(
                        Violation(
                            core_runtime_snapshot_reconcile,
                            "Core runtime " + label + " owner-current planning lost: " + marker,
                        )
                    )
            for forbidden in (
                "repository.",
                "outboxScheduler.",
                "scheduleSafely(",
                "clock(",
                "snapshot(",
            ):
                if forbidden in body:
                    violations.append(
                        Violation(
                            core_runtime_snapshot_reconcile,
                            "Core runtime " + label + " planner contains an external boundary: "
                            + forbidden,
                        )
                    )
        if "repository.commit(" in code:
            violations.append(
                Violation(
                    core_runtime_snapshot_reconcile,
                    "Core runtime snapshot reconciliation must not restore a direct Repository commit",
                )
            )

    if not decision_cache_expiry.exists():
        violations.append(
            Violation(
                decision_cache_expiry,
                "decision-cache lineage Stop snapshot binding is missing",
            )
        )
    else:
        source = decision_cache_expiry.read_text(encoding="utf-8")
        port_scope = _kotlin_named_type_scope(
            source,
            "AndroidDecisionCacheExpiryFailClosedStopPort",
        )
        coordinator_scope = _kotlin_named_type_scope(
            source,
            "AndroidDecisionCacheExpiryCoordinator",
        )
        reconcile_body = (
            _kotlin_named_function_body(coordinator_scope, "reconcile")
            if coordinator_scope is not None
            else None
        )
        if port_scope is None or not all(
            marker in port_scope
            for marker in (
                "authoritativeCoreVersion: AndroidCoreStateVersion",
                "snapshotCommandRef: AndroidHostCommandRef",
            )
        ):
            violations.append(
                Violation(
                    decision_cache_expiry,
                    "decision-cache fail-closed port lost the durable snapshot capability",
                )
            )
        if reconcile_body is None or not all(
            marker in reconcile_body
            for marker in (
                "val snapshot = snapshotStager.stage(",
                "snapshot is AndroidCoreRuntimeSnapshotStageResult.Durable",
                "failClosedStop.stage(evidence.stateVersion, snapshot.commandRef)",
            )
        ):
            violations.append(
                Violation(
                    decision_cache_expiry,
                    "decision-cache lineage Stop must receive the staged snapshot identity",
                )
            )

    process_runtime_source = (
        process_runtime.read_text(encoding="utf-8") if process_runtime.exists() else ""
    )
    if not process_runtime.exists() or (
        "coreLineageFailClosedStopper.stage(version, snapshotRef)"
        not in process_runtime_source
    ):
        violations.append(
            Violation(
                process_runtime,
                "process composition must preserve the decision-cache snapshot capability",
            )
        )
    if "AndroidPlatformNativeRuntimeStoreAuthoritativeObservationPort" in process_runtime_source:
        for marker in (
            "result.commitFence?.confirmsInterruptedStart(request.effect.kind, request.effect.commandRef.operation)",
            "AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied",
        ):
            if marker not in process_runtime_source:
                violations.append(
                    Violation(
                        process_runtime,
                        "user Start process-loss terminalization is missing: " + marker,
                    )
                )

    if not idle_runtime_recovery.exists():
        violations.append(
            Violation(idle_runtime_recovery, "idle native runtime recovery is missing")
        )
    else:
        source = idle_runtime_recovery.read_text(encoding="utf-8")
        code = _mask_kotlin_non_code(source)
        recovery_scope = _kotlin_named_type_scope(
            source, "AndroidPlatformIdleNativeRuntimeRecovery"
        )
        ensure_body = (
            _kotlin_named_function_body(recovery_scope, "ensureObligation")
            if recovery_scope is not None
            else None
        )
        plan_body = (
            _kotlin_named_function_body(recovery_scope, "plan")
            if recovery_scope is not None
            else None
        )
        if ensure_body is None:
            violations.append(
                Violation(idle_runtime_recovery, "idle native recovery owner entry is missing")
            )
        else:
            for marker in (
                "proofStore.readRuntime()",
                "repository.applyAuthorityTransition",
                "plan(current, detachedFence)",
                "AndroidPlatformStateAuthorityTransition.Replay(current)",
                "postCommitWork = null",
            ):
                if marker not in ensure_body:
                    violations.append(
                        Violation(
                            idle_runtime_recovery,
                            "idle native recovery transition owner lost: " + marker,
                        )
                    )
            if ensure_body.find("proofStore.readRuntime()") > ensure_body.find(
                "repository.applyAuthorityTransition"
            ):
                violations.append(
                    Violation(
                        idle_runtime_recovery,
                        "idle native recovery must freeze external proof before entering the transition owner",
                    )
                )
        if plan_body is None or "nativeRuntimeDetachedFence = detachedFence" not in plan_body:
            violations.append(
                Violation(
                    idle_runtime_recovery,
                    "idle native recovery Store CAS must retain the exact detached-runtime fence",
                )
            )
        if "repository.commit(" in code:
            violations.append(
                Violation(
                    idle_runtime_recovery,
                    "idle native recovery must not restore split Authority planning and commit",
                )
            )
        if (
            ensure_body is not None
            and "permissionFence.mayRestore()" in ensure_body
        ):
            advisory = ensure_body.find("repository.snapshotAuthority()")
            replan = ensure_body.find("plan(current, detachedFence)")
            transition = ensure_body.find("repository.applyAuthorityTransition")
            if (
                advisory < 0
                or replan < 0
                or transition < 0
                or advisory > transition
                or replan < transition
            ):
                violations.append(
                    Violation(
                        idle_runtime_recovery,
                        "idle native recovery may preflight a snapshot only when the transition "
                        "owner replans before Store CAS",
                    )
                )

    return violations


def check_tunnel_status_diagnostics_boundary(repository: Path) -> list[Violation]:
    """Keep OP214 platform-neutral and OP218 typed from producer to consumer."""

    violations: list[Violation] = []

    provider = (
        repository
        / "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidControlV1ReadProviders.kt"
    )
    if provider.exists():
        source = provider.read_text(encoding="utf-8")
        scope = _kotlin_named_type_scope(source, "AndroidTunnelStatusProvider")
        if scope is not None and re.search(
            r"\bfun\s+tunnelStatus\s*\(\s*\)\s*:\s*Map\s*<", scope
        ):
            violations.append(
                Violation(
                    provider,
                    "production AndroidTunnelStatusProvider must return a typed snapshot, not Map",
                )
            )
        host_scope = _kotlin_named_type_scope(source, "AndroidHostDiagnosticsProvider")
        if host_scope is not None and re.search(
            r"\bfun\s+hostDiagnostics\s*\(\s*\)\s*:\s*Map\s*<", host_scope
        ):
            violations.append(
                Violation(
                    provider,
                    "production AndroidHostDiagnosticsProvider must return a typed snapshot, not Map",
                )
            )
        for retired in (
            "DURABLE_STATUS_FIELDS",
            "volatileStatusMap",
            "fun tunnelStatus(source: Map",
        ):
            if retired in source:
                violations.append(
                    Violation(
                        provider,
                        f"Android status reads must not restore dynamic projection: {retired}",
                    )
                )

    process_controller = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidVpnProcessController.kt"
    )
    if process_controller.exists():
        source = _mask_kotlin_non_code(process_controller.read_text(encoding="utf-8"))
        if "volatileStatusMap" in source:
            violations.append(
                Violation(
                    process_controller,
                    "Android VPN runtime must expose a typed snapshot, not volatileStatusMap",
                )
            )
        if re.search(r"\bval\s+runtimeMonitor\s*:\s*Map\s*<", source):
            violations.append(
                Violation(
                    process_controller,
                    "Android VPN process status must carry a typed runtime-monitor snapshot, not Map",
                )
            )

    runtime_monitor_coordinator = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
        "AndroidRuntimeMonitorCoordinator.kt"
    )
    if runtime_monitor_coordinator.exists():
        source = _mask_kotlin_non_code(
            runtime_monitor_coordinator.read_text(encoding="utf-8")
        )
        handle_scope = _kotlin_named_type_scope(source, "AndroidRuntimeMonitorHandle")
        if handle_scope is not None and re.search(
            r"\bfun\s+statusSnapshot\s*\(\s*\)\s*:\s*Map\s*<",
            handle_scope,
        ):
            violations.append(
                Violation(
                    runtime_monitor_coordinator,
                    "runtime-monitor handles must expose AndroidRuntimeMonitorSnapshot, not Map",
                )
            )

    runtime_monitor = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/RuntimeConnectionMonitor.kt"
    )
    if runtime_monitor.exists():
        source = _mask_kotlin_non_code(runtime_monitor.read_text(encoding="utf-8"))
        monitor_scope = _kotlin_named_type_scope(source, "RuntimeConnectionMonitor")
        if monitor_scope is not None and (
            re.search(
                r"\bfun\s+statusSnapshot\s*\(\s*\)\s*:\s*Map\s*<",
                monitor_scope,
            )
            or '"runtime_monitor_connection_state"' in monitor_scope
        ):
            violations.append(
                Violation(
                    runtime_monitor,
                    "runtime monitor must publish one typed snapshot without string-key projection",
                )
            )

    runtime_status_builder = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
        "AndroidVpnStatusSnapshotBuilder.kt"
    )
    if runtime_status_builder.exists():
        source = _mask_kotlin_non_code(
            runtime_status_builder.read_text(encoding="utf-8")
        )
        builder_scope = _kotlin_named_type_scope(source, "AndroidVpnStatusSnapshotBuilder")
        if builder_scope is not None and (
            re.search(r"\bruntimeMonitorStatus\s*:\s*Map\s*<", builder_scope)
            or '"runtime_monitor_connection_state"' in builder_scope
        ):
            violations.append(
                Violation(
                    runtime_status_builder,
                    "VPN status builder must consume the typed runtime-monitor snapshot directly",
                )
            )

    legacy_tunnel_projection = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
        "AndroidTunnelSessionStatusProjection.kt"
    )
    if legacy_tunnel_projection.exists():
        violations.append(
            Violation(
                legacy_tunnel_projection,
                "legacy flat TunnelStatus projection must remain deleted",
            )
        )

    for relative in (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidCoreStateVersion.kt",
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidTunnelSession.kt",
    ):
        model = repository / relative
        if model.exists() and re.search(
            r"\bfun\s+toStatusMap\s*\(",
            _mask_kotlin_non_code(model.read_text(encoding="utf-8")),
        ):
            violations.append(
                Violation(
                    model,
                    "durable tunnel models must not restore flat status-map adapters",
                )
            )

    core_state_version = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidCoreStateVersion.kt"
    )
    if core_state_version.exists():
        source = _mask_kotlin_non_code(core_state_version.read_text(encoding="utf-8"))
        for retired_method in (
            "toJSONObject",
            "fromJSONObject",
            "fromJSONObjectOrZero",
            "fromStatusValue",
        ):
            if re.search(rf"\bfun\s+{retired_method}\s*\(", source):
                violations.append(
                    Violation(
                        core_state_version,
                        "Core state identity must not restore legacy JSON/status adapter: "
                        + retired_method,
                    )
                )

    retired_dynamic_diagnostic_apis = (
        (
            "AndroidRuntimeDiagnosticsCollector.kt",
            "AndroidRuntimeDiagnosticsCollector",
            "info",
        ),
        ("AndroidInputDiagnostics.kt", "AndroidInputDiagnostics", "info"),
        ("AndroidMainThreadWatchdog.kt", "AndroidMainThreadWatchdog", "info"),
        ("FlutterHeartbeatDiagnostics.kt", "FlutterHeartbeatDiagnostics", "info"),
        ("AndroidTunnelNativeWorker.kt", "AndroidTunnelNativeWorkerState", "statusMap"),
        (
            "AndroidTunnelTransitionActor.kt",
            "AndroidTunnelTransitionOwnerSnapshot",
            "statusMap",
        ),
        (
            "AndroidPlatformDurableRecoveryDeadlineTakeoverOwner.kt",
            "AndroidPlatformDurableRecoveryDeadlineTakeoverOwnerSnapshot",
            "statusMap",
        ),
        ("AndroidControlV1UsageTracker.kt", "AndroidControlV1UsageTracker", "statusMap"),
    )
    android_source_root = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android"
    )
    for file_name, type_name, method_name in retired_dynamic_diagnostic_apis:
        path = android_source_root / file_name
        if not path.exists():
            continue
        scope = _kotlin_named_type_scope(path.read_text(encoding="utf-8"), type_name)
        if scope is not None and re.search(rf"\bfun\s+{method_name}\s*\(", scope):
            violations.append(
                Violation(
                    path,
                    f"typed Android diagnostics must not restore {type_name}.{method_name}() Map API",
                )
            )

    tunnel_projector = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidTunnelStatusModels.kt"
    )
    if tunnel_projector.exists():
        source = tunnel_projector.read_text(encoding="utf-8")
        scope = _kotlin_named_type_scope(source, "AndroidTunnelStatusProjector")
        if scope is not None and (
            "source.runtime.nativeOwnerConfirmed" in scope
            or re.search(
                r"\bfun\s+lifecycle\s*\([^)]*\bnativeOwnerConfirmed\b",
                scope,
                flags=re.DOTALL,
            )
        ):
            violations.append(
                Violation(
                    tunnel_projector,
                    "OP214 durable lifecycle must not be derived from volatile native-owner evidence",
                )
            )

    projector = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidHostDiagnosticsProjector.kt"
    )
    if projector.exists():
        source = projector.read_text(encoding="utf-8")
        scope = _kotlin_named_type_scope(source, "AndroidHostDiagnosticsProjector")
        if scope is not None and (
            re.search(r"\bMap\s*<", scope)
            or re.search(r"\bvalues\s*\[", scope)
            or re.search(r"\bvalues\.(?:string|boolean|int|unsigned|timestamp)\s*\(", scope)
        ):
            violations.append(
                Violation(
                    projector,
                    "production Host diagnostics projector must consume typed snapshots, not Map/string keys",
                )
            )
        if scope is not None and "AndroidActivityDiagnosticsObservation" not in scope:
            violations.append(
                Violation(
                    projector,
                    "production Host diagnostics projector must consume one typed Activity observation",
                )
            )
        if scope is not None and (
            "source.uiTelemetryOwner" not in scope
            or "UiTelemetryOwnerDiagnostics" not in scope
        ):
            violations.append(
                Violation(
                    projector,
                    "typed OP218 projection must preserve UI telemetry owner evidence",
                )
            )

    activity_diagnostics = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidActivityDiagnostics.kt"
    )
    if activity_diagnostics.exists():
        source = _mask_kotlin_non_code(activity_diagnostics.read_text(encoding="utf-8"))
        for retired_api in ("flutterInfo", "runtimeInfo", "enrich"):
            if re.search(rf"\bfun\s+{retired_api}\s*\(", source):
                violations.append(
                    Violation(
                        activity_diagnostics,
                        f"Activity diagnostics must not restore the dynamic {retired_api} API",
                    )
                )

    telemetry_sink = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/UiTelemetrySink.kt"
    )
    if telemetry_sink.exists():
        source = _mask_kotlin_non_code(telemetry_sink.read_text(encoding="utf-8"))
        if (
            "internal fun snapshot(): AndroidActivityAsyncOwnerSnapshot" not in source
            or re.search(r"\bfun\s+asyncStatusMap\s*\(", source)
        ):
            violations.append(
                Violation(
                    telemetry_sink,
                    "UI telemetry diagnostics must expose one typed owner snapshot, not a status Map",
                )
            )

    read_mapper = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidControlV1ReadProviders.kt"
    )
    if read_mapper.exists():
        source = read_mapper.read_text(encoding="utf-8")
        if "AndroidTunnelStatusProjector.project(source)" not in source:
            violations.append(
                Violation(
                    read_mapper,
                    "OP214 reads must use the single AndroidTunnelStatusProjector",
                )
            )

    mutation_mapper = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
        "AndroidControlV1HostMutationResponseMapper.kt"
    )
    if mutation_mapper.exists():
        source = mutation_mapper.read_text(encoding="utf-8")
        if "AndroidTunnelStatusProjector.project(status)" not in source:
            violations.append(
                Violation(
                    mutation_mapper,
                    "host mutation receipts must share the OP214 tunnel-status projector",
                )
            )

    dispatcher = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidControlV1Dispatcher.kt"
    )
    if dispatcher.exists():
        source = dispatcher.read_text(encoding="utf-8")
        required = (
            "ExecuteRequest.OperationCase.GET_HOST_DIAGNOSTICS",
            "Operation.OPERATION_GET_HOST_DIAGNOSTICS",
            "providers.hostDiagnostics",
        )
        if any(marker not in source for marker in required):
            violations.append(
                Violation(
                    dispatcher,
                    "OP218 Host diagnostics dispatch/capability wiring is incomplete",
                )
            )

    composition = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidMainActivityComposition.kt"
    )
    if composition.exists():
        source = composition.read_text(encoding="utf-8")
        if "hostDiagnostics = activityDiagnosticsOwner.value" not in source:
            violations.append(
                Violation(
                    composition,
                    "MainActivity must bind the Activity-owned typed OP218 diagnostics provider",
                )
            )

    android_binding = repository / (
        "ui/flutter/lib/platform/android/android_control_v1_host_binding.dart"
    )
    if android_binding.exists() and (
        "common.Operation.OPERATION_GET_HOST_DIAGNOSTICS"
        not in android_binding.read_text(encoding="utf-8")
    ):
        violations.append(
            Violation(
                android_binding,
                "Android required host capabilities must include OP218 Host diagnostics",
            )
        )

    tunnel_models = repository / "ui/flutter/lib/bridge/models/tunnel_models.dart"
    if tunnel_models.exists():
        source = tunnel_models.read_text(encoding="utf-8")
        scope = _named_brace_scope(source, r"\bclass\s+TunnelStatusView\b")
        if scope is not None:
            for required_field in ("lifecycle", "runtime"):
                if re.search(rf"\bfinal\s+[^;\n]+\s+{required_field}\s*;", scope) is None:
                    violations.append(
                        Violation(
                            tunnel_models,
                            f"shared TunnelStatusView must expose typed {required_field}",
                        )
                    )
            if re.search(r"\bfinal\s+Map\s*<\s*String\s*,[^;]+\bdynamicDiagnostics\s*;", scope):
                violations.append(
                    Violation(
                        tunnel_models,
                        "shared TunnelStatusView must not expose dynamicDiagnostics",
                    )
                )
            android_fields = sorted(
                set(
                    re.findall(
                        r"\bfinal\s+[^;\n]+\s+(android[A-Z][A-Za-z0-9_]*)\s*;",
                        scope,
                    )
                )
            )
            if android_fields:
                violations.append(
                    Violation(
                        tunnel_models,
                        "shared TunnelStatusView must not expose top-level Android fields: "
                        + ", ".join(android_fields),
                    )
                )

    adapter = repository / "ui/flutter/lib/bridge/control_v1_adapters.dart"
    if adapter.exists():
        source = adapter.read_text(encoding="utf-8")
        if (
            "_ControlV1TunnelDiagnostics" in source
            or "_diagnosticValue(" in source
            or re.search(
                r"\bdiagnostics\.(?:stringValue|integerValue|booleanValue|optionalBooleanValue)\s*\(\s*['\"]",
                source,
            )
        ):
            violations.append(
                Violation(
                    adapter,
                    "Flutter tunnel adapter must not unpack diagnostics by string key",
                )
            )
        if "_uiTelemetryOwnerDiagnostics" not in source:
            violations.append(
                Violation(
                    adapter,
                    "Flutter OP218 adapter must consume typed UI telemetry owner diagnostics",
                )
            )

    host_models = repository / "ui/flutter/lib/bridge/models/host_diagnostics_models.dart"
    if host_models.exists():
        source = host_models.read_text(encoding="utf-8")
        if (
            "class UiTelemetryOwnerDiagnosticsView" not in source
            or re.search(r"\bMap\s*<\s*String\s*,[^;]+\btelemetryOwner\b", source)
        ):
            violations.append(
                Violation(
                    host_models,
                    "shared OP218 models must retain typed UI telemetry owner diagnostics",
                )
            )

    mock_state = repository / "ui/flutter/lib/bridge/mock_bridge/mock_state.dart"
    if mock_state.exists():
        source = mock_state.read_text(encoding="utf-8")
        for declaration, label in (
            (r"\bTunnelStatusView\s+_tunnelStatus\s*=", "OP214 TunnelStatusView"),
            (r"\bHostDiagnosticsView\s+_hostDiagnostics\s*=", "OP218 HostDiagnosticsView"),
        ):
            if re.search(declaration, source) is None:
                violations.append(
                    Violation(
                        mock_state,
                        f"Flutter mock must hold {label} as an independent typed truth source",
                    )
                )
        for retired in (
            "Map<String, dynamic> _tunnelStatus",
            "_flutterHeartbeat",
            "_mockAndroidRuntime",
        ):
            if retired in source:
                violations.append(
                    Violation(
                        mock_state,
                        f"Flutter mock must not restore flat OP214/OP218 state: {retired}",
                    )
                )

    mock_client = repository / "ui/flutter/lib/bridge/mock_control_v1_client.dart"
    if mock_client.exists():
        source = mock_client.read_text(encoding="utf-8")
        for retired in (
            "_typedTunnel(",
            "_mockHostDiagnosticsProto(",
            "_syncTunnelCursor",
            "_flutterHeartbeat",
            "_mockAndroidRuntime",
        ):
            if retired in source:
                violations.append(
                    Violation(
                        mock_client,
                        f"Flutter mock must not restore Map-to-typed status compatibility: {retired}",
                    )
                )
        for required in (
            "reads.TunnelStatusResponse _tunnelStatusProto(\n  TunnelStatusView value,",
            "reads.HostDiagnosticsSnapshot _hostDiagnosticsProto(\n  HostDiagnosticsView value,",
        ):
            if required not in source:
                violations.append(
                    Violation(
                        mock_client,
                        "in-process mock Host must project typed Views directly to protobuf",
                    )
                )

    mock_dispatch = repository / "ui/flutter/lib/bridge/mock_bridge/mock_dispatch.dart"
    if mock_dispatch.exists():
        source = mock_dispatch.read_text(encoding="utf-8")
        for retired_operation in (
            "OPERATION_GET_TUNNEL_STATUS",
            "OPERATION_GET_HOST_DIAGNOSTICS",
            "OPERATION_START_TUNNEL",
            "OPERATION_STOP_TUNNEL",
            "OPERATION_RECOVER_TUNNEL_SESSION",
        ):
            if retired_operation in source:
                violations.append(
                    Violation(
                        mock_dispatch,
                        "flat JSON mock dispatch must not own typed tunnel/Host diagnostics: "
                        + retired_operation,
                    )
                )

    read_models = repository / "contracts/netpilot/v1/read_models.proto"
    if read_models.exists():
        source = read_models.read_text(encoding="utf-8")
        scope = _named_brace_scope(source, r"\bmessage\s+TunnelStatusResponse\b")
        if scope is not None:
            if re.search(r"\bAndroid[A-Za-z0-9_]*\b", scope):
                violations.append(
                    Violation(
                        read_models,
                        "TunnelStatusResponse must not reference Android diagnostics directly",
                    )
                )
            fields = set(
                re.findall(
                    r"(?m)^\s*(?:optional\s+|repeated\s+)?[A-Za-z_][A-Za-z0-9_.<>]*\s+"
                    r"([A-Za-z_][A-Za-z0-9_]*)\s*=\s*\d+\s*;",
                    scope,
                )
            )
            if fields != {"lifecycle", "runtime"}:
                violations.append(
                    Violation(
                        read_models,
                        "TunnelStatusResponse must contain exactly lifecycle and runtime",
                    )
                )

        diagnostics_scope = _named_brace_scope(
            source,
            r"\bmessage\s+HostDiagnosticsSnapshot\b",
        )
        if diagnostics_scope is not None and (
            "oneof platform" not in diagnostics_scope
            or re.search(r"\bAndroidHostDiagnostics\s+android\s*=\s*10\s*;", diagnostics_scope)
            is None
        ):
            violations.append(
                Violation(
                    read_models,
                    "Host diagnostics must keep Android behind the typed platform oneof",
                )
            )

        ui_diagnostics_scope = _named_brace_scope(
            source,
            r"\bmessage\s+UiHostDiagnostics\b",
        )
        if ui_diagnostics_scope is not None and re.search(
            r"\bUiTelemetryOwnerDiagnostics\s+telemetry_owner\s*=\s*8\s*;",
            ui_diagnostics_scope,
        ) is None:
            violations.append(
                Violation(
                    read_models,
                    "UiHostDiagnostics must retain typed telemetry-owner evidence",
                )
            )

    return violations


def check_diagnostic_export_composition_boundary(
    repository: Path,
) -> list[Violation]:
    """Keep sequential diagnostic authorities explicit and profile coherent."""

    export = repository / "ui/flutter/lib/diagnostics/diagnostic_export.dart"
    if not export.exists():
        return []

    source = export.read_text(encoding="utf-8")
    violations: list[Violation] = []
    required_markers = (
        "DiagnosticFlutterProfileBindingV1",
        "DiagnosticFlutterProfileBindingV1.hostProfileWithoutSelection",
        "DiagnosticFlutterPathProbeBindingV1",
        "DiagnosticFlutterPathProbeBindingV1.exactRuntimeOwner",
        "flutterContext.complete",
        "flutter_profile_context_unavailable",
        "flutter_path_probe_context_unavailable",
        "cached Flutter profile does not match durable Host profile",
        "runtimeEvidenceProvenanceMatchesOwner(",
        "diagnostics_flutter_profile_binding=",
        "diagnostics_flutter_path_probe_binding=",
        "diagnostics_flutter_path_probe_included=",
        "diagnostics_flutter_context_complete=",
        "bool get globalAtomic => false",
    )
    for marker in required_markers:
        if marker not in source:
            violations.append(
                Violation(
                    export,
                    "diagnostic export profile-composition invariant is missing: "
                    + marker,
                )
            )

    host_read = source.find("final tunnelStatusBefore = await loadTunnelStatus();")
    flutter_bind = source.find(
        "final flutterContext = _diagnosticFlutterContextCapture(",
        host_read + 1,
    )
    op218_read = source.find(
        "hostDiagnostics = await loadHostDiagnostics();",
        flutter_bind + 1,
    )
    if (
        host_read < 0
        or flutter_bind < 0
        or op218_read < 0
        or not (host_read < flutter_bind < op218_read)
    ):
        violations.append(
            Violation(
                export,
                "diagnostic export must reject a stale Flutter profile after the first "
                "Host read and before OP218/Core reads",
            )
        )

    masked = _mask_kotlin_non_code(source)
    binding_declaration = re.search(
        r"DiagnosticFlutterContextCaptureV1\s+"
        r"_diagnosticFlutterContextCapture\s*\(",
        masked,
    )
    binding_scope: str | None = None
    if binding_declaration is not None:
        body_match = re.search(
            r"\}\)\s*\{",
            masked[binding_declaration.end() :],
        )
        if body_match is not None:
            body_open = (
                binding_declaration.end() + body_match.end() - 1
            )
            body_end = _kotlin_balanced_end(masked, body_open, "{", "}")
            if body_end is not None:
                binding_scope = source[binding_declaration.start() : body_end + 1]
    if binding_scope is None or not all(
        marker in binding_scope
        for marker in (
            "selected != host",
            "throw const DiagnosticExportSnapshotException",
            "DiagnosticFlutterProfileBindingV1.exactHostProfile",
            "DiagnosticFlutterProfileBindingV1.hostProfileWithoutSelection",
        )
    ):
        violations.append(
            Violation(
                export,
                "diagnostic export must type exact, missing, and mismatched Flutter/Host "
                "profile bindings",
            )
        )

    report_owner = repository / (
        "ui/flutter/lib/home/home_controller_runtime_actions.dart"
    )
    if report_owner.exists():
        report_source = report_owner.read_text(encoding="utf-8")
        if (
            "currentPathProbeResult: () => pathProbeResultSnapshot,"
            not in report_source
            or "pathProbeResult: capture.pathProbeResultSnapshot,"
            not in report_source
            or "pathProbeResult: pathProbeResultSnapshot," in report_source
        ):
            violations.append(
                Violation(
                    report_owner,
                    "diagnostic report generation must consume only the exact-owner "
                    "path probe admitted by the capture",
                )
            )

    return violations


def check_diagnostic_export_result_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Keep a completed export from replacing a newer operation result."""

    coordinator_path = repository / (
        "ui/flutter/lib/diagnostics/diagnostic_export_action_coordinator.dart"
    )
    home_path = repository / (
        "ui/flutter/lib/home/home_controller_runtime_actions.dart"
    )
    controller_path = repository / "ui/flutter/lib/home/home_controller.dart"
    paths = (coordinator_path, home_path, controller_path)
    missing = [path for path in paths if not path.exists()]
    if missing:
        return [
            Violation(
                path,
                "Diagnostic export result owner boundary is missing",
            )
            for path in missing
        ]

    coordinator_source = coordinator_path.read_text(encoding="utf-8")
    home_source = home_path.read_text(encoding="utf-8")
    controller_source = controller_path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    coordinator_scope = _named_brace_scope(
        coordinator_source,
        r"\bclass\s+DiagnosticExportActionCoordinator\b",
    )
    export_parts = (
        None
        if coordinator_scope is None
        else _dart_named_block_function_parts(coordinator_scope, r"\bFuture<void>\s+export\s*\(")
    )
    export_body = None if export_parts is None else export_parts[1]
    if export_body is None:
        violations.append(
            Violation(
                coordinator_path,
                "Diagnostic export result owner entry point is missing",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", _mask_kotlin_non_code(export_body))
        start_update = normalized.find(
            "final startUpdate = diagnosticExportStartUpdate(currentOperation())"
        )
        capture = normalized.find(
            "final operationOwner = startUpdate.operation",
            start_update + 1,
        )
        export_token = normalized.find("final exportOwner = Object()", capture + 1)
        token_claim = normalized.find("_activeExport = exportOwner", export_token + 1)
        obligation = normalized.find(
            "var startAttempted = false",
            token_claim + 1,
        )
        continuation = normalized.find(
            "bool canContinue() => identical(_activeExport, exportOwner) && "
            "isActive() && identical(currentOperation(), operationOwner);",
            obligation + 1,
        )
        try_branch = normalized.find(
            "try {",
            continuation + 1,
        )
        obligation_claim = normalized.find(
            "startAttempted = true",
            try_branch + 1,
        )
        start_apply = normalized.find(
            "applyStart(startUpdate)",
            obligation_claim + 1,
        )
        launch = normalized.find(
            "final result = await _exportDiagnostics(",
            start_apply + 1,
        )
        owned_input = normalized.find(
            "current: operationOwner",
            launch + 1,
        )
        runner_guard = normalized.find("canContinue: canContinue,", owned_input + 1)
        owner_fence = normalized.find(
            "if (!canContinue() || result.isCancelled) { return; }",
            runner_guard + 1,
        )
        result_apply = normalized.find(
            "applyResult(result)",
            owner_fence + 1,
        )
        notice_schedule = normalized.find(
            "if (result.shouldDismissNotice && identical(_activeExport, exportOwner) && "
            "isActive() && identical(currentOperation(), result.uiUpdate.operation)) "
            "{ scheduleNoticeDismiss(); }",
            result_apply + 1,
        )
        finally_branch = normalized.find(
            "finally",
            notice_schedule + 1,
        )
        # Finish/end/clear must retain independent export-token ownership even
        # if a finish listener starts a newer export or publication throws.
        exact_cleanup = re.search(r"""
            finally\s*\{\s*
              if\s*\(startAttempted\s*&&\s*identical\(_activeExport,\s*exportOwner\)\)\s*\{\s*
                try\s*\{\s*if\s*\(isActive\(\)\)\s*\{\s*try\s*\{\s*
                  applyFinished\(\s*diagnosticExportFinishedUpdate\(currentOperation\(\)\)\s*,?\s*\);\s*
                \}\s*finally\s*\{\s*
                  if\s*\(identical\(_activeExport,\s*exportOwner\)\)\s*\{\s*notifyExportEnd\(\);\s*\}\s*
                \}\s*\}\s*\}\s*finally\s*\{\s*
                  if\s*\(identical\(_activeExport,\s*exportOwner\)\)\s*\{\s*_activeExport\s*=\s*null;\s*\}\s*
                \}\s*\}\s*\}\s*$
        """, normalized, re.VERBOSE)
        indexes = (
            start_update,
            capture,
            export_token,
            token_claim,
            obligation,
            continuation,
            try_branch,
            obligation_claim,
            start_apply,
            launch,
            owned_input,
            runner_guard,
            owner_fence,
            result_apply,
            notice_schedule,
            finally_branch,
        )
        if (
            min(indexes) < 0
            or tuple(sorted(indexes)) != indexes
            or exact_cleanup is None
            or normalized.count("applyStart(startUpdate)") != 1
            or normalized.count("applyResult(result)") != 1
            or normalized.count("scheduleNoticeDismiss()") != 1
            or normalized.count("notifyExportEnd()") != 1
            or normalized.count("_activeExport = null") != 1
            or "final operationOwner = currentOperation()" in normalized
        ):
            violations.append(
                Violation(
                    coordinator_path,
                    "Diagnostic export must derive its exact owner from the "
                    "start update, retain an independent export token and continuation, "
                    "claim cleanup before start publication, and exact-token notify/clear "
                    "in finally after a finish attempt",
                )
            )
        if "current: currentOperation()" in normalized:
            violations.append(
                Violation(
                    coordinator_path,
                    "Diagnostic export capture must use its frozen operation "
                    "owner, not reread mutable operation state",
                )
            )

    normalized_home = re.sub(r"\s+", " ", home_source)
    for marker in (
        "return _diagnosticExportAction.export(",
        "currentOperation: () => _operation",
        "applyResult: (update) => _commit(() {",
        "_operation = update.uiUpdate.operation",
        "applyFinished: (update) => _commit(() {",
        "_operation = update.operation",
    ):
        if marker not in normalized_home:
            violations.append(
                Violation(
                    home_path,
                    "Home diagnostic export result owner wiring is missing: "
                    + marker,
                )
            )

    normalized_controller = re.sub(r"\s+", " ", controller_source)
    if (
        "late final DiagnosticExportActionCoordinator "
        "_diagnosticExportAction" not in normalized_controller
    ):
        violations.append(
            Violation(
                controller_path,
                "Home must retain one diagnostic export action owner",
            )
        )

    return violations


def check_runtime_refresh_failure_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Keep an old forced refresh failure from replacing a newer operation."""

    coordinator_path = repository / (
        "ui/flutter/lib/diagnostics/runtime_refresh_action_coordinator.dart"
    )
    home_path = repository / (
        "ui/flutter/lib/home/home_controller_runtime_actions.dart"
    )
    controller_path = repository / "ui/flutter/lib/home/home_controller.dart"
    paths = (coordinator_path, home_path, controller_path)
    missing = [path for path in paths if not path.exists()]
    if missing:
        return [
            Violation(
                path,
                "Runtime refresh failure owner boundary is missing",
            )
            for path in missing
        ]

    coordinator_source = coordinator_path.read_text(encoding="utf-8")
    home_source = home_path.read_text(encoding="utf-8")
    controller_source = controller_path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    coordinator_scope = _named_brace_scope(
        coordinator_source,
        r"\bclass\s+RuntimeRefreshActionCoordinator\b",
    )
    run_body = (
        None
        if coordinator_scope is None
        else _dart_function_body(coordinator_scope, "Future<void> _run({")
    )
    if run_body is None:
        violations.append(
            Violation(
                coordinator_path,
                "Runtime refresh failure owner entry point is missing",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", run_body)
        notification_state = normalized.find(
            "var startNotificationCompleted = !notifyStart"
        )
        try_branch = normalized.find(
            "try {",
            notification_state + 1,
        )
        active_fence = normalized.find(
            "if (!isActive())",
            try_branch + 1,
        )
        notify_guard = normalized.find(
            "if (notifyStart)",
            active_fence + 1,
        )
        start_notify = normalized.find(
            "notifyUi()",
            notify_guard + 1,
        )
        notification_complete = normalized.find(
            "startNotificationCompleted = true",
            start_notify + 1,
        )
        capture = normalized.find(
            "final requestOperationOwner = currentOperation()",
            notification_complete + 1,
        )
        evidence_capture = normalized.find(
            "final requestEvidenceOwner = _currentEvidenceOwner()",
            capture + 1,
        )
        version_capture = normalized.find(
            "final baseRuntimeStateVersion = "
            "currentWorkspace().runtimeConfig?.stateVersion",
            evidence_capture + 1,
        )
        config_declaration = normalized.find(
            "late final RuntimeConfigView config",
            version_capture + 1,
        )
        load_try = normalized.find(
            "try {",
            config_declaration + 1,
        )
        timeout_select = normalized.find(
            "final timeout = full ? _fullRefreshTimeout : "
            "_previewRefreshTimeout",
            load_try + 1,
        )
        load = normalized.find(
            "final load = full ? _loadFullRuntimeConfig(",
            timeout_select + 1,
        )
        bounded_load = normalized.find(
            "config = await load.timeout(",
            load + 1,
        )
        timeout_failure = normalized.find(
            "onTimeout: () => throw TimeoutException(",
            bounded_load + 1,
        )
        failure = normalized.find(
            "catch (error)",
            timeout_failure + 1,
        )
        owner_fence = normalized.find(
            "!identical(currentOperation(), requestOperationOwner)",
            failure + 1,
        )
        failure_fence = normalized.find(
            "shouldApplyRuntimeRefreshFailure(",
            owner_fence + 1,
        )
        update = normalized.find(
            "final update = runtimeRefreshFailureUpdate(",
            failure_fence + 1,
        )
        owned_input = normalized.find(
            "current: requestOperationOwner",
            update + 1,
        )
        result_apply = normalized.find(
            "applyOperation(update.operation)",
            owned_input + 1,
        )
        failure_return = normalized.find(
            "return",
            result_apply + 1,
        )
        workspace_apply = normalized.find(
            "applyWorkspace(",
            failure_return + 1,
        )
        finally_branch = normalized.find(
            "finally",
            workspace_apply + 1,
        )
        finish = normalized.find(
            "_refresh.finish(force: force)",
            finally_branch + 1,
        )
        finish_notification_guard = normalized.find(
            "update.notifyUi && isActive() && "
            "(!notifyStart || startNotificationCompleted)",
            finish + 1,
        )
        finish_notify = normalized.find(
            "notifyUi()",
            finish_notification_guard + 1,
        )
        indexes = (
            notification_state,
            try_branch,
            active_fence,
            notify_guard,
            start_notify,
            notification_complete,
            capture,
            evidence_capture,
            version_capture,
            config_declaration,
            load_try,
            timeout_select,
            load,
            bounded_load,
            timeout_failure,
            failure,
            owner_fence,
            failure_fence,
            update,
            owned_input,
            result_apply,
            failure_return,
            workspace_apply,
            finally_branch,
            finish,
            finish_notification_guard,
            finish_notify,
        )
        failure_scope = _named_brace_scope(
            run_body,
            r"\bcatch\s*\(error\)",
        )
        if (
            min(indexes) < 0
            or tuple(sorted(indexes)) != indexes
            or "currentOperation()" in normalized[: max(try_branch, 0)]
            or "_currentEvidenceOwner()" in normalized[: max(try_branch, 0)]
            or "currentWorkspace().runtimeConfig"
            in normalized[: max(try_branch, 0)]
            or failure_scope is None
            or "applyWorkspace(" in failure_scope
        ):
            violations.append(
                Violation(
                    coordinator_path,
                    "Runtime refresh must own every post-begin capture and "
                    "notification inside one finally-settled lease, catch "
                    "only read failure, and publish workspace outside it",
                )
            )
        if "current: currentOperation()" in normalized:
            violations.append(
                Violation(
                    coordinator_path,
                    "Runtime refresh failure must use its frozen operation "
                    "owner, not reread mutable operation state",
                )
            )

    normalized_home = re.sub(r"\s+", " ", home_source)
    for marker in (
        "_runtimeRefreshAction = RuntimeRefreshActionCoordinator(",
        "return _runtimeRefreshAction.refresh(",
        "currentOperation: () => _operation",
        "bool reportFailure = true",
        "applyOperation: (operation) { "
        "if (reportFailure) _commit(() => _operation = operation); }",
    ):
        if marker not in normalized_home:
            violations.append(
                Violation(
                    home_path,
                    "Home runtime refresh failure owner wiring is missing: "
                    + marker,
                )
            )

    normalized_controller = re.sub(r"\s+", " ", controller_source)
    if (
        "late final RuntimeRefreshActionCoordinator "
        "_runtimeRefreshAction" not in normalized_controller
    ):
        violations.append(
            Violation(
                controller_path,
                "Home must retain one runtime refresh action owner",
            )
        )

    return violations


def check_notice_dismiss_result_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Keep an old dismiss timer from clearing a newer operation notice."""

    coordinator_path = repository / (
        "ui/flutter/lib/app_operation_coordinator.dart"
    )
    home_path = repository / "ui/flutter/lib/home/home_controller.dart"
    paths = (coordinator_path, home_path)
    missing = [path for path in paths if not path.exists()]
    if missing:
        return [
            Violation(
                path,
                "Notice dismiss result owner boundary is missing",
            )
            for path in missing
        ]

    coordinator_source = coordinator_path.read_text(encoding="utf-8")
    home_source = home_path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    coordinator_scope = _named_brace_scope(
        coordinator_source,
        r"\bclass\s+AppOperationCoordinator\b",
    )
    replace_body = (
        None
        if coordinator_scope is None
        else _dart_function_body(
            coordinator_scope,
            "UiOperationState replaceState(",
        )
    )
    if replace_body is None:
        violations.append(
            Violation(
                coordinator_path,
                "Notice dismiss result owner replacement entry point is "
                "missing",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", replace_body)
        owner_change = normalized.find(
            "if (!identical(_state.notice, value.notice))"
        )
        invalidate = normalized.find(
            "cancelNoticeDismiss()",
            owner_change + 1,
        )
        replace = normalized.find(
            "_state = value",
            invalidate + 1,
        )
        result = normalized.find(
            "return _state",
            replace + 1,
        )
        indexes = (owner_change, invalidate, replace, result)
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    coordinator_path,
                    "Operation replacement must invalidate an old notice "
                    "timer before publishing a different notice owner",
                )
            )

    schedule_body = (
        None
        if coordinator_scope is None
        else _dart_function_body(
            coordinator_scope,
            "void scheduleNoticeDismiss({",
        )
    )
    if schedule_body is None:
        violations.append(
            Violation(
                coordinator_path,
                "Notice dismiss timer entry point is missing",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", schedule_body)
        generation = normalized.find(
            "final generation = ++_noticeGeneration"
        )
        timer = normalized.find(
            "_noticeDismissTimer = _timerFactory(",
            generation + 1,
        )
        generation_fence = normalized.find(
            "generation != _noticeGeneration",
            timer + 1,
        )
        notice_fence = normalized.find(
            "_state.notice == null",
            generation_fence + 1,
        )
        clear = normalized.find(
            "_state = _state.clearNotice()",
            notice_fence + 1,
        )
        callback = normalized.find(
            "onDismissed(_state)",
            clear + 1,
        )
        indexes = (
            generation,
            timer,
            generation_fence,
            notice_fence,
            clear,
            callback,
        )
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    coordinator_path,
                    "Notice dismissal must retain its generation and revalidate "
                    "it before clearing the current notice",
                )
            )

    normalized_home = re.sub(r"\s+", " ", home_source)
    setter_body = _dart_function_body(
        home_source,
        "set _operation(UiOperationState value)",
    )
    writer = _dart_function_body(
        home_source, "void _replaceOperation(UiOperationState value)"
    )
    if (
        setter_body is None
        or "_replaceOperation(value);" not in setter_body
        or writer is None
        or "_operationCoordinator.replaceState(value);" not in writer
    ):
        violations.append(
            Violation(
                home_path,
                "Home operation writes must pass through the single notice "
                "owner replacement boundary",
            )
        )
    dismiss_error = _dart_function_body(
        home_source, "void dismissOperationError(UiMessage owner)"
    )
    if (
        writer is None
        or "dismissOperationError(error);" not in writer
        or dismiss_error is None
        or re.sub(r"\s+", "", dismiss_error) != (
            "if(_disposed||!identical(_operation.error,owner))return;"
            "_commit(()=>_replaceOperationPreservingRuntimeApplyOwner("
            "_operation.clearMessages()));"
        )
    ):
        violations.append(
            Violation(
                home_path,
                "Home error dismissal must revalidate the exact error "
                "and preserve the current runtime apply owner",
            )
        )
    if (
        "final _operationCoordinator = AppOperationCoordinator()"
        not in normalized_home
    ):
        violations.append(
            Violation(
                home_path,
                "Home must retain one AppOperationCoordinator notice owner",
            )
        )

    return violations


def check_home_operation_error_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Keep an older overlapping operation from replacing the latest error."""

    home_path = repository / "ui/flutter/lib/home/home_controller.dart"
    if not home_path.exists():
        return [
            Violation(
                home_path,
                "Home operation error owner boundary is missing",
            )
        ]

    source = home_path.read_text(encoding="utf-8")
    controller_scope = _named_brace_scope(
        source,
        r"\bclass\s+HomeController\b",
    )
    if controller_scope is None:
        return [
            Violation(
                home_path,
                "HomeController operation error owner is missing",
            )
        ]

    violations: list[Violation] = []
    normalized_controller = re.sub(r"\s+", " ", controller_scope)
    for marker in (
        "final Set<int> _activeOperations = <int>{}",
        "int _nextOperationId = 0",
    ):
        if marker not in normalized_controller:
            violations.append(
                Violation(
                    home_path,
                    "Home overlapping operations must retain separate busy "
                    "lifetime and latest-error generations: "
                    + marker,
                )
            )

    operation_body = _dart_function_body(
        controller_scope,
        "Future<void> runOperation(",
    )
    if operation_body is None:
        violations.append(
            Violation(
                home_path,
                "Home operation error owner entry point is missing",
            )
        )
        return violations

    normalized = re.sub(r"\s+", " ", operation_body)
    markers = (
        "final operationId = ++_nextOperationId",
        "_activeOperations.add(operationId)",
        "_operation = _operation.begin(",
        "await action()",
        "catch (error)",
        "if (!_disposed && operationId == _nextOperationId && "
        "(shouldReportError?.call() ?? true))",
        "_operation = _operation.showBridgeError(error)",
        "finally",
        "_activeOperations.remove(operationId)",
        "_activeOperations.isEmpty",
        "_replaceOperationPreservingRuntimeApplyOwner(",
        "_operation.complete()",
    )
    indexes: list[int] = []
    offset = 0
    for marker in markers:
        index = normalized.find(marker, offset)
        indexes.append(index)
        if index >= 0:
            offset = index + len(marker)
    if min(indexes) < 0:
        violations.append(
            Violation(
                home_path,
                "Home generic errors must belong to the latest-start "
                "operation while the active-operation set owns busy lifetime",
            )
        )

    return violations


def check_profile_hydration_failure_operation_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Keep an old hydration failure from replacing newer operation UI."""

    home_path = repository / (
        "ui/flutter/lib/home/home_controller_profile_actions.dart"
    )
    if not home_path.exists():
        return [
            Violation(
                home_path,
                "Profile hydration failure operation owner boundary is missing",
            )
        ]

    source = home_path.read_text(encoding="utf-8")
    normalized_source = re.sub(r"\s+", " ", source)
    violations: list[Violation] = []

    def require_sequence(
        signature: str,
        markers: tuple[str | re.Pattern[str], ...],
        detail: str,
    ) -> None:
        body = _dart_function_body(source, signature)
        if body is None:
            violations.append(Violation(home_path, detail))
            return
        normalized = re.sub(r"\s+", " ", body)
        offset = 0
        for marker in markers:
            pattern = re.escape(marker) if isinstance(marker, str) else marker
            match = re.search(pattern, normalized[offset:])
            if match is None:
                violations.append(Violation(home_path, detail))
                return
            offset += match.end()

    require_sequence(
        "Future<void> _restoreAppState()",
        (
            "final operationOwner = _operation",
            re.compile(r"\b(?:return|await) _profileRestoreAction\.restore\("),
            "onFailure:",
            "_showProfileHydrationErrorIfOwned(",
            "operationOwner: operationOwner",
        ),
        "Initial profile hydration failures must retain and revalidate the "
        "operation visible when restore began",
    )
    require_sequence(
        "Future<void> retryActiveProfileHydration()",
        (
            "await runOperation(() async",
            "final operationOwner = _operation",
            "await _profileRestoreAction.retryActiveProfile(",
            "onFailure:",
            "_showProfileHydrationErrorIfOwned(",
            "operationOwner: operationOwner",
        ),
        "Profile hydration retry failures must use the operation created by "
        "their runOperation owner",
    )
    require_sequence(
        "void _scheduleInvalidatedProfileHydrationRecovery(",
        (
            "final operationOwner = _operation",
            "_recoverInvalidatedProfileHydrationSafely(",
            "owner",
            "operationOwner: operationOwner",
        ),
        "Scheduled profile hydration recovery must freeze its operation owner",
    )
    safe_signature = (
        "Future<void> _recoverInvalidatedProfileHydrationSafely( "
        "Object owner, { required UiOperationState operationOwner, }) async {"
    )
    if safe_signature not in normalized_source:
        violations.append(
            Violation(
                home_path,
                "Scheduled profile hydration recovery must receive a typed "
                "operation owner",
            )
        )
    require_sequence(
        "Future<void> _recoverInvalidatedProfileHydrationSafely(",
        (
            "await _recoverInvalidatedProfileHydration()",
            "catch (error, stackTrace)",
            "!identical(_scheduledProfileHydrationRecoveryOwner, owner)",
            "_profileHydration = ProfileHydrationState.failed(",
            "if (identical(_operation, operationOwner))",
            "_operation = _operation.showBridgeError(error)",
            "finally",
            "identical(_scheduledProfileHydrationRecoveryOwner, owner)",
            "_scheduledProfileHydrationRecoveryOwner = null",
        ),
        "Unexpected scheduled hydration failures must publish hydration "
        "authority while fencing their optional operation error",
    )
    require_sequence(
        "void _showProfileHydrationErrorIfOwned(",
        (
            "_commit(()",
            "if (identical(_operation, operationOwner))",
            "_operation = _operation.showBridgeError(error)",
        ),
        "Profile hydration errors must be published only by their exact "
        "operation owner",
    )
    helper_signature = (
        "void _showProfileHydrationErrorIfOwned( Object error, { "
        "required UiOperationState operationOwner, }) {"
    )
    if helper_signature not in normalized_source:
        violations.append(
            Violation(
                home_path,
                "Profile hydration failure UI helper must receive a typed "
                "operation owner",
            )
        )

    return violations


def _runtime_apply_read_owner_wired(source: str, name: str, method: str) -> bool:
    """Capture a commit owner at the actual read, then forward that read's owner."""
    parts = _dart_named_block_function_parts(
        source, rf"\bFuture<void>\s+{re.escape(name)}\s*\(",
    )
    if parts is None:
        return False
    body = _mask_kotlin_non_code(parts[1])
    fetch = _dart_named_block_function_parts(body, r"\bfetchStatus:\s*\(")
    apply = _dart_named_block_function_parts(body, r"\bapplyStatusUpdate:\s*\(")
    if fetch is None or apply is None:
        return False
    forwarded = re.search(
        r"\b_applyTunnelActionState\(\s*update,\s*"
        r"runtimeApplyReadOwner:\s*runtimeApplyReadOwner,?\s*\)", apply[1],
    )
    return (
        re.match(r"\s*Object\?\s+runtimeApplyReadOwner;\s*return\s+_statusRefresh\." + method + r"\(", body) is not None
        and re.fullmatch(
            r"\s*runtimeApplyReadOwner\s*=\s*_runtimeApplyTracker\.commitOwner;\s*"
            r"return\s+_bridge\.tunnelStatus\(\);\s*", fetch[1],
        ) is not None
        and body.count("_bridge.tunnelStatus(") == 1
        and forwarded is not None
        and apply[1].count("_applyTunnelActionState(") == 1
        and re.search(r"\b_commit\(\s*\(\)\s*(?:=>|\{)\s*$", apply[1][:forwarded.start()] if forwarded else "") is not None
        and not re.search(r"\b(?:if|return|_ownsRuntimeApplyOperation|_runtimeApplyOperationOwner)\b", apply[1][:forwarded.start()] if forwarded else "")
    )


def check_tunnel_status_poll_result_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Keep an old OP214 poll result from replacing newer UI authority."""

    coordinator_path = repository / (
        "ui/flutter/lib/diagnostics/tunnel_status_refresh_coordinator.dart"
    )
    home_path = repository / (
        "ui/flutter/lib/home/home_controller_tunnel_actions.dart"
    )
    controller_path = repository / "ui/flutter/lib/home/home_controller.dart"
    paths = (coordinator_path, home_path, controller_path)
    missing = [path for path in paths if not path.exists()]
    if missing:
        return [
            Violation(
                path,
                "Tunnel status poll result owner boundary is missing",
            )
            for path in missing
        ]

    coordinator_source = coordinator_path.read_text(encoding="utf-8")
    home_source = home_path.read_text(encoding="utf-8")
    controller_source = controller_path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    coordinator_scope = _named_brace_scope(
        coordinator_source,
        r"\bclass\s+TunnelStatusRefreshCoordinator\b",
    )
    poll_body = (
        None
        if coordinator_scope is None
        else _dart_function_body(coordinator_scope, "Future<void> poll({")
    )
    if poll_body is None:
        violations.append(
            Violation(
                coordinator_path,
                "Tunnel status poll result owner entry point is missing",
            )
        )
    else:
        masked = _mask_kotlin_non_code(poll_body)
        normalized = re.sub(r"\s+", " ", masked).strip()
        failure_scope = _named_brace_scope(
            poll_body,
            r"\bcatch\s*\(error\)",
        )
        failure = (
            ""
            if failure_scope is None
            else re.sub(r"\s+", " ", _mask_kotlin_non_code(failure_scope))
        )
        # A publication callback is not Host I/O. Only this single fetch may
        # enter the catch; callback errors must escape through finally.
        fetch_clause = re.search(
            r"\btry\s*\{\s*status\s*=\s*await\s+fetchStatus\(\)\s*;\s*\}"
            r"\s*catch\s*\(error\)\s*\{",
            masked,
        )
        warning_apply = re.search(
            r"applyOperation\(\s*operationOwner\.withTunnelReadWarning\("
            r"\s*TunnelStatusReadWarning\(generation:\s*generation\),?\s*"
            r"\)\s*\)\s*;",
            failure,
        )
        failure_guard = re.search(
            r"catch\s*\(error\)\s*\{\s*if\s*\("
            r"!_accepts\(generation,\s*isActive\)\s*\|\|\s*"
            r"!identical\(currentStatus\(\),\s*statusOwner\)\s*\|\|\s*"
            r"!identical\(currentOperation\(\),\s*operationOwner\)"
            r"\s*\)\s*\{\s*return\s*;\s*\}",
            failure,
        )
        failure_start = (
            -1 if failure_scope is None else poll_body.find(failure_scope)
        )
        success_source = (
            ""
            if failure_start < 0
            else poll_body[failure_start + len(failure_scope):]
        )
        success = re.sub(
            r"\s+", " ", _mask_kotlin_non_code(success_source)
        )
        success_guard = re.search(
            r"if\s*\(!_accepts\(generation,\s*isActive\)\s*\|\|\s*"
            r"!identical\(currentStatus\(\),\s*statusOwner\)\s*\)"
            r"\s*\{\s*return\s*;\s*\}",
            success,
        )
        clear_scope = _named_brace_scope(
            success_source,
            r"\bif\s*\(warning\s*!=\s*null\s*&&\s*"
            r"identical\(warning,\s*operationOwner\.tunnelReadWarning\)"
            r"\s*&&\s*warning\.generation\s*==\s*_pollWarningGeneration\s*\)",
        )
        clear = (
            ""
            if clear_scope is None
            else re.sub(r"\s+", " ", _mask_kotlin_non_code(clear_scope))
        )
        final_scope = _named_brace_scope(poll_body, r"\bfinally\b")
        final = (
            ""
            if final_scope is None
            else re.sub(r"\s+", " ", _mask_kotlin_non_code(final_scope))
        )
        markers = (
            "if (_disposed || _inProgress || lifecycleState != _activeLifecycleState)",
            "final generation = ++_generation;",
            "final statusOwner = currentStatus();",
            "final operationOwner = currentOperation();",
            "_inProgress = true;",
            "try {",
            "late final TunnelStatusView status;",
        )
        indexes = tuple(normalized.find(marker) for marker in markers)
        entry_guard = re.search(
            r"if\s*\(_disposed\s*\|\|\s*_inProgress\s*\|\|\s*"
            r"lifecycleState\s*!=\s*_activeLifecycleState\s*\)"
            r"\s*\{\s*return\s*;\s*\}",
            masked,
        )
        failure_mark = failure.find("_pollWarningGeneration = generation;")
        failure_return = (
            -1
            if warning_apply is None
            else failure.find("return;", warning_apply.end())
        )
        status_apply = success.find(
            "applyStatusUpdate(tunnelStatusRefreshUpdate(status));"
        )
        current_capture = success.find("final current = currentOperation();")
        warning_capture = success.find("final warning = current.tunnelReadWarning;")
        clear_apply = clear.find("applyOperation(current.withTunnelReadWarning(null));")
        clear_generation = clear.find("_pollWarningGeneration = null;")
        invalid_business_change = re.search(
            r"\.\s*(?:showBridgeError|showError|showNotice|clearMessages|"
            r"complete|begin)\s*\(|\b(?:error|notice|busy|busyPhase)\s*=",
            masked,
        )
        if (
            min(indexes) < 0
            or tuple(sorted(indexes)) != indexes
            or entry_guard is None
            or fetch_clause is None
            or failure_guard is None
            or warning_apply is None
            or failure_mark < (0 if failure_guard is None else failure_guard.end())
            or warning_apply is not None and failure_mark >= warning_apply.start()
            or failure_return < 0
            or "applyStatusUpdate(" in failure
            or success_guard is None
            or status_apply < (0 if success_guard is None else success_guard.end())
            or not (status_apply < current_capture < warning_capture)
            or clear_scope is None
            or clear_apply < 0
            or clear_generation <= clear_apply
            or invalid_business_change is not None
            or len(source_call_scopes(poll_body, "applyOperation")) != 2
            or len(source_call_scopes(poll_body, "applyStatusUpdate")) != 1
            or re.search(r"\bstopPolling\s*\(", masked)
            or not re.fullmatch(
                r"finally\s*\{\s*_inProgress\s*=\s*false\s*;"
                r"\s*_startPendingSync\(\)\s*;\s*\}",
                final,
            )
        ):
            violations.append(
                Violation(
                    coordinator_path,
                    "Tunnel status poll must freeze exact result owners before "
                    "OP214, catch only fetch failure, preserve business/busy "
                    "state with an owned read warning, clear only the captured "
                    "warning identity/generation, and release/drain in finally",
                )
            )

        parts = _dart_named_block_function_parts(
            coordinator_scope,
            r"\bFuture<void>\s+poll\s*\(",
        )
        header = "" if parts is None else re.sub(r"\s+", " ", parts[0])
        for marker in (
            "required TunnelStatusReader currentStatus",
            "required OperationStateReader currentOperation",
        ):
            if marker not in header:
                violations.append(
                    Violation(
                        coordinator_path,
                        "Tunnel status poll owner input is missing: " + marker,
                    )
                )
        accepts = _dart_function_body(
            coordinator_scope,
            "bool _accepts(",
        )
        if accepts is None or not re.fullmatch(
            r"\s*return\s+!_disposed\s*&&\s*generation\s*==\s*_generation"
            r"\s*&&\s*isActive\(\)\s*;\s*",
            _mask_kotlin_non_code(accepts),
        ):
            violations.append(
                Violation(
                    coordinator_path,
                    "Tunnel status poll must reject disposed, inactive and "
                    "superseded generation owners",
                )
            )

    normalized_home = re.sub(r"\s+", " ", home_source)
    for marker in (
        "return _statusRefresh.poll(",
        "isActive: () => isActive && _lifecycleState == 'resumed'",
        "currentStatus: () => _tunnelStatus",
        "currentOperation: () => _operation",
        "_commit(() => _operation = operation)",
    ):
        if marker not in normalized_home:
            violations.append(
                Violation(
                    home_path,
                    "Home tunnel status poll owner wiring is missing: " + marker,
                )
            )
    if not _runtime_apply_read_owner_wired(home_source, "_pollTunnelStatus", "poll"):
        violations.append(Violation(
            home_path,
            "Home tunnel status poll must capture the runtime commit owner inside the actual fetch and forward it without a banner-owner gate",
        ))

    normalized_controller = re.sub(r"\s+", " ", controller_source)
    if (
        "final TunnelStatusRefreshCoordinator _statusRefresh"
        not in normalized_controller
    ):
        violations.append(
            Violation(
                controller_path,
                "Home must retain one tunnel status refresh owner",
            )
        )

    return violations


def check_tunnel_status_sync_result_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Retain explicit fresh OP214 intent and reject every older result."""

    coordinator_path = repository / (
        "ui/flutter/lib/diagnostics/tunnel_status_refresh_coordinator.dart"
    )
    home_path = repository / (
        "ui/flutter/lib/home/home_controller_tunnel_actions.dart"
    )
    controller_path = repository / "ui/flutter/lib/home/home_controller.dart"
    paths = (coordinator_path, home_path, controller_path)
    missing = [path for path in paths if not path.exists()]
    if missing:
        return [
            Violation(
                path,
                "Tunnel status sync result owner boundary is missing",
            )
            for path in missing
        ]

    coordinator_source = coordinator_path.read_text(encoding="utf-8")
    home_source = home_path.read_text(encoding="utf-8")
    controller_source = controller_path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    coordinator_scope = _named_brace_scope(
        coordinator_source,
        r"\bclass\s+TunnelStatusRefreshCoordinator\b",
    )
    if coordinator_scope is None:
        violations.append(
            Violation(
                coordinator_path,
                "Tunnel status sync result owner coordinator is missing",
            )
        )
    else:
        normalized_scope = re.sub(r"\s+", " ", coordinator_scope)
        sync_body = _dart_function_body(
            coordinator_scope,
            "Future<void> sync({",
        )
        start_body = _dart_function_body(
            coordinator_scope,
            "void _startSync(",
        )
        run_body = _dart_function_body(
            coordinator_scope,
            "Future<void> _runSync(",
        )
        finish_body = _dart_function_body(
            coordinator_scope,
            "void _finishSync(",
        )
        pending_body = _dart_function_body(
            coordinator_scope,
            "void _startPendingSync(",
        )
        poll_body = _dart_function_body(
            coordinator_scope,
            "Future<void> poll({",
        )
        dispose_body = _dart_function_body(
            coordinator_scope,
            "void dispose()",
        )

        def ordered(scope: str | None, markers: tuple[str, ...]) -> bool:
            if scope is None:
                return False
            normalized = re.sub(r"\s+", " ", scope)
            offset = 0
            for marker in markers:
                found = normalized.find(marker, offset)
                if found < 0:
                    return False
                offset = found + len(marker)
            return True

        if not ordered(
            sync_body,
            (
                "if (_disposed || !isActive() || "
                "(_inProgress && !ensureFreshAfterActive))",
                "final request = _TunnelStatusSyncRequest(",
                "generation: ++_generation",
                "statusOwner: currentStatus()",
                "if (_inProgress)",
                "_pendingSync?.complete()",
                "_pendingSync = request",
                "_startSync(request)",
                "return request.done",
            ),
        ):
            violations.append(
                Violation(
                    coordinator_path,
                    "Tunnel status sync must suppress ordinary duplicate "
                    "reads, but advance generation and retain the latest "
                    "explicit fresh request behind an active owner",
                )
            )
        if not ordered(
            start_body,
            (
                "_accepts(request.generation, request.isActive)",
                "request.complete()",
                "_inProgress = true",
                "_runSync(request).then<void>(",
                "_finishSync(request)",
                "_finishSync(request, error, stackTrace)",
            ),
        ):
            violations.append(
                Violation(
                    coordinator_path,
                    "Tunnel status sync must start only the accepted request "
                    "and settle both success and unexpected failure",
                )
            )
        if not ordered(
            run_body,
            (
                "late final TunnelStatusView status",
                "status = await request.fetchStatus()",
                "catch (error)",
                "_accepts(request.generation, request.isActive)",
                "!identical(request.currentStatus(), request.statusOwner)",
                "await _delay(_initialRetryBackoff[attempt])",
                "_accepts(request.generation, request.isActive)",
                "!identical(request.currentStatus(), request.statusOwner)",
                "_authorityState = TunnelAuthoritySyncState.syncing",
                "continue",
                "_accepts(request.generation, request.isActive)",
                "!identical(request.currentStatus(), request.statusOwner)",
                "final previousAuthorityState = _authorityState",
                "final previousAuthorityError = _lastAuthorityError",
                "_authorityState = TunnelAuthoritySyncState.ready",
                "_lastAuthorityError = null",
                "request.applyStatusUpdate(tunnelStatusRefreshUpdate(status))",
                "catch (_)",
                "_authorityState = previousAuthorityState",
                "_lastAuthorityError = previousAuthorityError",
                "rethrow",
                "return",
            ),
        ):
            violations.append(
                Violation(
                    coordinator_path,
                    "Tunnel status sync must revalidate the exact request "
                    "generation and status owner after fetch, failure, and "
                    "retry delay; publication failures must roll authority "
                    "back and propagate unchanged",
                )
            )
        fetch_failure_scope = _named_brace_scope(
            run_body or "",
            r"\bcatch\s*\(error\)",
        )
        status_publication_at = (run_body or "").find(
            "request.applyStatusUpdate(tunnelStatusRefreshUpdate(status))",
        )
        publication_failure_scope = _named_brace_scope(
            (run_body or "")[status_publication_at:] if status_publication_at >= 0 else "",
            r"\bcatch\s*\(_\)",
        )
        if (
            fetch_failure_scope is None
            or "applyStatusUpdate(" in fetch_failure_scope
            or publication_failure_scope is None
            or "_authorityState = previousAuthorityState"
            not in publication_failure_scope
            or "_lastAuthorityError = previousAuthorityError"
            not in publication_failure_scope
            or "rethrow" not in publication_failure_scope
        ):
            violations.append(
                Violation(
                    coordinator_path,
                    "Tunnel status sync must catch only OP214 read failures "
                    "and preserve the exact publication exception",
                )
            )
        established_failure_scope = _named_brace_scope(
            fetch_failure_scope or "",
            r"\bif\s*\(request\.hadAuthority\)",
        )
        if "request.hadAuthority" in (run_body or ""):
            warning_code = _mask_kotlin_non_code(established_failure_scope or "")
            warning_failure_scope = _named_brace_scope(
                established_failure_scope or "", r"\bcatch\s*\(_\)",
            )
            if (
                established_failure_scope is None
                or not ordered(warning_code, (
                    "final operation = request.currentOperation?.call()",
                    "operation.tunnelReadWarning == null",
                    "final previousWarningGeneration = _pollWarningGeneration",
                    "_pollWarningGeneration = request.generation",
                    "request.applyOperation!(operation.withTunnelReadWarning(",
                    "TunnelStatusReadWarning(generation: request.generation)",
                    "catch (_)",
                    "_pollWarningGeneration = previousWarningGeneration",
                    "rethrow",
                ))
                or warning_failure_scope is None
                or "_pollWarningGeneration = previousWarningGeneration" not in warning_failure_scope
                or "rethrow" not in warning_failure_scope
                or re.search(
                    r"\b(?:_authorityState|_lastAuthorityError)\s*=|"
                    r"\b(?:applyStatusUpdate|fetchStatus|showError)\s*\(",
                    warning_code,
                ) is not None
            ):
                violations.append(Violation(
                    coordinator_path,
                    "Established tunnel read failure must retain Host authority and business "
                    "state, publish only a new read warning, and roll back warning ownership "
                    "while rethrowing the exact publication exception",
                ))
        if not ordered(
            finish_body,
            (
                "_inProgress = false",
                "request.complete(error, stackTrace)",
                "_startPendingSync()",
            ),
        ) or not ordered(
            pending_body,
            (
                "final pending = _pendingSync",
                "_pendingSync = null",
                "if (pending != null)",
                "_startSync(pending)",
            ),
        ):
            violations.append(
                Violation(
                    coordinator_path,
                    "Tunnel status sync completion must settle the active "
                    "request before starting the one retained trailing sync",
                )
            )
        if not ordered(
            poll_body,
            (
                "finally",
                "_inProgress = false",
                "_startPendingSync()",
            ),
        ):
            violations.append(
                Violation(
                    coordinator_path,
                    "Tunnel status poll completion must release and start a "
                    "retained trailing sync",
                )
            )
        if not ordered(
            dispose_body,
            (
                "_disposed = true",
                "_generation += 1",
                "_pendingSync?.complete()",
                "_pendingSync = null",
            ),
        ):
            violations.append(
                Violation(
                    coordinator_path,
                    "Tunnel status sync dispose must invalidate the active "
                    "generation and settle the retained pending request",
                )
            )
        for marker in (
            "final class _TunnelStatusSyncRequest",
            "final int generation",
            "final TunnelStatusView statusOwner",
            "final TunnelStatusReader currentStatus",
            "Future<void> get done => _completion.future",
            "_TunnelStatusSyncRequest? _pendingSync",
            "required TunnelStatusReader currentStatus",
            "bool ensureFreshAfterActive = false",
        ):
            if marker not in re.sub(r"\s+", " ", coordinator_source):
                violations.append(
                    Violation(
                        coordinator_path,
                        "Tunnel status sync latest-intent owner is missing: "
                        + marker,
                    )
                )

    normalized_home = re.sub(r"\s+", " ", home_source)
    for marker in (
        "Future<void> syncTunnelStatus({ "
        "bool ensureFreshAfterActive = false, })",
        "return _statusRefresh.sync(",
        "isActive: () => isActive",
        "currentStatus: () => _tunnelStatus",
        "ensureFreshAfterActive: ensureFreshAfterActive",
    ):
        if marker not in normalized_home:
            violations.append(
                Violation(
                    home_path,
                    "Home tunnel status sync owner wiring is missing: " + marker,
                )
            )
    if not _runtime_apply_read_owner_wired(home_source, "syncTunnelStatus", "sync"):
        violations.append(Violation(
            home_path,
            "Home tunnel status sync must capture the runtime commit owner inside the actual fetch and forward it without a banner-owner gate",
        ))

    lifecycle_body = _dart_function_body(
        controller_source,
        "void handleLifecycle(",
    )
    if not ordered(
        lifecycle_body,
        (
            "if (state == 'resumed')",
            "syncTunnelStatus(ensureFreshAfterActive: true)",
        ),
    ):
        violations.append(
            Violation(
                controller_path,
                "Home resume must retain one fresh tunnel status read behind "
                "any older active OP214 owner",
            )
        )

    return violations


def check_tunnel_stop_start_exclusion_boundary(
    repository: Path,
) -> list[Violation]:
    """Keep one unsettled Stop lease exclusive against every new Start."""

    action_path = repository / (
        "ui/flutter/lib/diagnostics/connection_readiness.dart"
    )
    home_path = repository / (
        "ui/flutter/lib/home/home_controller_tunnel_actions.dart"
    )
    paths = (action_path, home_path)
    missing = [path for path in paths if not path.exists()]
    if missing:
        return [
            Violation(
                path,
                "Tunnel Stop/Start exclusion boundary is missing",
            )
            for path in missing
        ]

    action_source = action_path.read_text(encoding="utf-8")
    home_source = home_path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    action_scope = _named_brace_scope(
        action_source,
        r"\bclass\s+TunnelActionState\b",
    )
    normalized_action = (
        ""
        if action_scope is None
        else re.sub(r"\s+", " ", action_scope)
    )
    if (
        "final bool stopInProgress" not in normalized_action
        or "bool get canStart => !busy && !stopInProgress && hasProfile"
        not in normalized_action
    ):
        violations.append(
            Violation(
                action_path,
                "Tunnel Start presentation admission must remain closed while "
                "an exact Stop request is unsettled",
            )
        )

    home_scope = _named_brace_scope(
        home_source,
        r"\bextension\s+HomeTunnelActions\b",
    )
    start_body = (
        None
        if home_scope is None
        else _dart_function_body(home_scope, "Future<void> startTunnel({")
    )
    if start_body is None:
        violations.append(
            Violation(
                home_path,
                "Home Tunnel Start exclusion entry point is missing",
            )
        )
    else:
        normalized_start = re.sub(r"\s+", " ", start_body)
        lifecycle = normalized_start.find(
            "final lifecycle = _tunnelStatus.lifecycle"
        )
        stop_fence = normalized_start.find(
            "if (_tunnelStopInProgress ||",
            lifecycle + 1,
        )
        authority_fence = normalized_start.find(
            "!_guardTunnelAuthorityMutation()",
            stop_fence + 1,
        )
        lifecycle_fence = normalized_start.find(
            "tunnelStartMutationBlockedByAuthority(",
            authority_fence + 1,
        )
        rejected = normalized_start.find(
            "return;",
            lifecycle_fence + 1,
        )
        indexes = (
            lifecycle,
            stop_fence,
            authority_fence,
            lifecycle_fence,
            rejected,
        )
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    home_path,
                    "Home Tunnel Start must reject an unsettled Stop before "
                    "performing authority synchronization or mutation work",
                )
            )

    submit_body = (
        None
        if home_scope is None
        else _dart_function_body(
            home_scope,
            "Future<TunnelStatusView> _submitTunnelStop(",
        )
    )
    if submit_body is None:
        violations.append(
            Violation(
                home_path,
                "Home exact Tunnel Stop lease entry point is missing",
            )
        )
    else:
        normalized_submit = re.sub(r"\s+", " ", submit_body)
        pending = normalized_submit.find(
            "final pending = _tunnelStopRequest"
        )
        pending_check = normalized_submit.find(
            "if (pending != null)",
            pending + 1,
        )
        pending_return = normalized_submit.find(
            "return pending",
            pending_check + 1,
        )
        claimed = normalized_submit.find(
            "_commit(() => _tunnelStopInProgress = true)",
            pending_return + 1,
        )
        # A confirmed recovery target must reach the same exact Stop request.
        # Keep the legacy one-argument form valid only when no cursor is used.
        cursor_argument = (
            r"\s*,\s*expectedSessionCursor\s*:\s*expectedSessionCursor"
            if re.search(r"\bexpectedSessionCursor\b", normalized_submit)
            else ""
        )
        # Preparing cancellation uses the same claimed Future and identical
        # completion fence. Recognize only its exact null-checked dispatch;
        # either branch must preserve the captured target rather than guess it.
        preparing_dispatch = (
            r"preparingStart\s*!=\s*null\s*\?\s*"
            r"_bridge\.cancelPreparingTunnelStart\(\s*preparingStart\s*\)\s*:\s*"
            if re.search(r"\bpreparingStart\b", normalized_submit)
            or re.search(
                r"_submitTunnelStop\([^)]*\bpreparingStart\b",
                home_scope,
            )
            else ""
        )
        bridge_match = re.compile(
            r"\(\)\s*=>\s*"
            + preparing_dispatch
            + r"_bridge\.stopTunnel\(\s*reason\s*:\s*reason"
            + cursor_argument
            + r"\s*,?\s*\)"
        ).search(normalized_submit, claimed + 1)
        bridge_call = -1 if bridge_match is None else bridge_match.start()
        completion = normalized_submit.find(
            ".whenComplete(()",
            bridge_call + 1,
        )
        exact_fence = normalized_submit.find(
            "if (!identical(_tunnelStopRequest, tracked))",
            completion + 1,
        )
        clear_request = normalized_submit.find(
            "_tunnelStopRequest = null",
            exact_fence + 1,
        )
        released = normalized_submit.find(
            "_commit(() => _tunnelStopInProgress = false)",
            clear_request + 1,
        )
        publish_request = normalized_submit.find(
            "_tunnelStopRequest = tracked",
            released + 1,
        )
        returned = normalized_submit.find(
            "return tracked",
            publish_request + 1,
        )
        indexes = (
            pending,
            pending_check,
            pending_return,
            claimed,
            bridge_call,
            completion,
            exact_fence,
            clear_request,
            released,
            publish_request,
            returned,
        )
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    home_path,
                    "Home Tunnel Stop must coalesce one exact request, claim "
                    "before dispatch, and release only its identical Future",
                )
            )

    normalized_home = re.sub(r"\s+", " ", home_source)
    for marker in (
        "stopTunnel: () => "
        "_submitTunnelStop(TunnelStopReasonView.user)",
        "stopTunnel: () => "
        "_submitTunnelStop(TunnelStopReasonView.startTimeout)",
    ):
        if marker not in normalized_home:
            violations.append(
                Violation(
                    home_path,
                    "Every user and timeout Stop path must share the exact "
                    "Stop lease: " + marker,
                )
            )

    timeout_body = (
        None
        if home_scope is None
        else _dart_function_body(
            home_scope,
            "Future<void> _handleStartTimeout(",
        )
    )
    if timeout_body is None:
        violations.append(
            Violation(
                home_path,
                "Home Tunnel Start timeout owner entry point is missing",
            )
        )
    else:
        normalized_timeout = re.sub(r"\s+", " ", timeout_body)
        generation = normalized_timeout.find(
            "final commandGeneration = ++_tunnelCommandGeneration"
        )
        handle = normalized_timeout.find(
            "return _startTimeout.handle(",
            generation + 1,
        )
        generation_fence = normalized_timeout.find(
            "isActive: () => isActive && "
            "commandGeneration == _tunnelCommandGeneration",
            handle + 1,
        )
        stop = normalized_timeout.find(
            "stopTunnel: () => "
            "_submitTunnelStop(TunnelStopReasonView.startTimeout)",
            generation_fence + 1,
        )
        indexes = (generation, handle, generation_fence, stop)
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    home_path,
                    "Start timeout recovery must retain and revalidate its "
                    "exact Tunnel command generation around every late result",
                )
            )

    return violations


def check_tunnel_start_timeout_result_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Keep a timeout fallback read behind its exact status owner."""

    coordinator_path = repository / (
        "ui/flutter/lib/diagnostics/tunnel_start_timeout_coordinator.dart"
    )
    home_path = repository / (
        "ui/flutter/lib/home/home_controller_tunnel_actions.dart"
    )
    paths = (coordinator_path, home_path)
    missing = [path for path in paths if not path.exists()]
    if missing:
        return [
            Violation(
                path,
                "Tunnel Start timeout result owner boundary is missing",
            )
            for path in missing
        ]

    coordinator_source = coordinator_path.read_text(encoding="utf-8")
    home_source = home_path.read_text(encoding="utf-8")
    violations: list[Violation] = []
    normalized_coordinator = re.sub(r"\s+", " ", coordinator_source)
    for marker in (
        "typedef TunnelStartTimeoutStatusReader = TunnelStatusView Function()",
        "required TunnelStartTimeoutStatusReader currentStatus",
    ):
        if marker not in normalized_coordinator:
            violations.append(
                Violation(
                    coordinator_path,
                    "Tunnel Start timeout fallback status owner is missing: "
                    + marker,
                )
            )

    coordinator_scope = _named_brace_scope(
        coordinator_source,
        r"\bclass\s+TunnelStartTimeoutCoordinator\b",
    )
    handle_body = (
        None
        if coordinator_scope is None
        else _dart_function_body(coordinator_scope, "Future<void> handle({")
    )
    if handle_body is None:
        violations.append(
            Violation(
                coordinator_path,
                "Tunnel Start timeout result owner entry point is missing",
            )
        )
    else:
        normalized_handle = re.sub(r"\s+", " ", handle_body)
        stopped_declaration = normalized_handle.find(
            "late final TunnelStatusView stoppedStatus"
        )
        stop = normalized_handle.find(
            "stoppedStatus = await stopTunnel()",
            stopped_declaration + 1,
        )
        stop_failure = normalized_handle.find(
            "catch (_)",
            stop + 1,
        )
        owner = normalized_handle.find(
            "final statusOwner = currentStatus()",
            stop_failure + 1,
        )
        recovered_declaration = normalized_handle.find(
            "late final TunnelStatusView recoveredStatus",
            owner + 1,
        )
        load = normalized_handle.find(
            "recoveredStatus = await loadStatus()",
            recovered_declaration + 1,
        )
        load_failure = normalized_handle.find(
            "catch (_)",
            load + 1,
        )
        load_failure_resume = normalized_handle.find(
            "resumePolling()",
            load_failure + 1,
        )
        load_failure_return = normalized_handle.find(
            "return",
            load_failure_resume + 1,
        )
        active_fence = normalized_handle.find(
            "if (!isActive())",
            load_failure_return + 1,
        )
        owner_fence = normalized_handle.find(
            "if (!identical(currentStatus(), statusOwner))",
            active_fence + 1,
        )
        resume = normalized_handle.find(
            "resumePolling()",
            owner_fence + 1,
        )
        reject = normalized_handle.find(
            "return;",
            resume + 1,
        )
        recovered_publish = normalized_handle.find(
            "applyStatusUpdate(tunnelStatusRefreshUpdate(recoveredStatus))",
            reject + 1,
        )
        recovery_return = normalized_handle.find(
            "return",
            recovered_publish + 1,
        )
        stopped_active_fence = normalized_handle.find(
            "if (!isActive())",
            recovery_return + 1,
        )
        stopped_publish = normalized_handle.find(
            "applyStatusUpdate(tunnelStatusRefreshUpdate(stoppedStatus))",
            stopped_active_fence + 1,
        )
        indexes = (
            stopped_declaration,
            stop,
            stop_failure,
            owner,
            recovered_declaration,
            load,
            load_failure,
            load_failure_resume,
            load_failure_return,
            active_fence,
            owner_fence,
            resume,
            reject,
            recovered_publish,
            recovery_return,
            stopped_active_fence,
            stopped_publish,
        )
        load_failure_scope = _named_brace_scope(
            handle_body,
            r"\bcatch\s*\(_\)",
        )
        second_catch_offset = handle_body.find(
            "catch (_)",
            handle_body.find("catch (_)") + 1,
        )
        if second_catch_offset >= 0:
            load_failure_scope = _named_brace_scope(
                handle_body[second_catch_offset:],
                r"\bcatch\s*\(_\)",
            )
        stop_failure_scope = _named_brace_scope(
            handle_body,
            r"\bcatch\s*\(_\)",
        )
        if (
            min(indexes) < 0
            or tuple(sorted(indexes)) != indexes
            or load_failure_scope is None
            or "applyStatusUpdate(" in load_failure_scope
            or load_failure_scope.count("resumePolling()") != 1
            or stop_failure_scope is None
            or "tunnelStatusRefreshUpdate(stoppedStatus)"
            in stop_failure_scope
        ):
            violations.append(
                Violation(
                    coordinator_path,
                    "Tunnel Start timeout must catch only Stop and fallback "
                    "reads, publish both results outside their read catches, "
                    "and resume the exact successor effect once",
                )
            )

    home_scope = _named_brace_scope(
        home_source,
        r"\bextension\s+HomeTunnelActions\b",
    )
    timeout_body = (
        None
        if home_scope is None
        else _dart_function_body(
            home_scope,
            "Future<void> _handleStartTimeout(",
        )
    )
    if timeout_body is None:
        violations.append(
            Violation(
                home_path,
                "Home Tunnel Start timeout result owner wiring is missing",
            )
        )
    else:
        normalized_timeout = re.sub(r"\s+", " ", timeout_body)
        load = normalized_timeout.find("loadStatus: _bridge.tunnelStatus")
        owner = normalized_timeout.find(
            "currentStatus: () => _tunnelStatus",
            load + 1,
        )
        resume = normalized_timeout.find(
            "resumePolling: () => _applyTunnelActionEffect(",
            owner + 1,
        )
        indexes = (load, owner, resume)
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    home_path,
                    "Home must wire the current Tunnel status owner and "
                    "successor effect recovery into Start timeout fallback",
                )
            )

    return violations


def check_android_storage(repository: Path) -> list[Violation]:
    violations: list[Violation] = []
    for relative in ANDROID_SENSITIVE_STORAGE_FILES:
        path = repository / relative
        if not path.exists():
            continue
        source = path.read_text(encoding="utf-8")
        if ".filesDir" in source or "File(filesDir" in source:
            violations.append(
                Violation(path, "sensitive Core/profile state must not use backup-eligible filesDir")
            )
        if "noBackupFilesDir" not in source:
            violations.append(
                Violation(path, "sensitive Core/profile state must use noBackupFilesDir")
            )

    manifest = repository / "ui/flutter/android/app/src/main/AndroidManifest.xml"
    if manifest.exists():
        try:
            application = ET.parse(manifest).getroot().find("application")
        except ET.ParseError as error:
            violations.append(Violation(manifest, f"Android manifest is not valid XML: {error}"))
        else:
            allow_backup = None if application is None else application.get(
                f"{{{ANDROID_NAMESPACE}}}allowBackup"
            )
            full_backup = None if application is None else application.get(
                f"{{{ANDROID_NAMESPACE}}}fullBackupContent"
            )
            data_extraction_rules = None if application is None else application.get(
                f"{{{ANDROID_NAMESPACE}}}dataExtractionRules"
            )
            if allow_backup != "false" or full_backup != "false":
                violations.append(
                    Violation(
                        manifest,
                        "Android backup must remain disabled for sensitive network configuration",
                    )
                )
            if data_extraction_rules != "@xml/data_extraction_rules":
                violations.append(
                    Violation(
                        manifest,
                        "Android 12+ data extraction must use the fail-closed rules resource",
                    )
                )
    return violations


def check_android_host_hydration_boundary(repository: Path) -> list[Violation]:
    """Keep Host effects in their single normalized Authority projection."""

    violations: list[Violation] = []
    retired_projection_symbols = (
        "AndroidPlatformHostCommandEffectRow",
        "hostCommandEffects",
    )
    for relative in (
        ANDROID_PLATFORM_STATE_STORE_ROWS,
        ANDROID_PLATFORM_STATE_BASE_SQLITE_ACCESS,
        ANDROID_PLATFORM_STATE_AUTHORITY_SQLITE_ACCESS,
    ):
        path = repository / relative
        if not path.exists():
            continue
        source = path.read_text(encoding="utf-8")
        if any(symbol in source for symbol in retired_projection_symbols):
            violations.append(
                Violation(
                    path,
                    "retired platform-state base Host effect projection must not be restored",
                )
            )

    base = repository / ANDROID_PLATFORM_STATE_BASE_SQLITE_ACCESS
    if base.exists():
        source = base.read_text(encoding="utf-8")
        read_rows = _kotlin_function_body(source, "fun readRows()")
        restores_effect_scan = (
            read_rows is None
            or "readEffects(" in read_rows
            or "host_command_effects" in read_rows
            or re.search(r"\bprivate\s+fun\s+readEffects\s*\(", source) is not None
            or re.search(r"\bEFFECT_COLUMNS\b", source) is not None
        )
        if restores_effect_scan:
            violations.append(
                Violation(
                    base,
                    "platform-state base hydration must not scan the authoritative Host effect table",
                )
            )
    return violations


def check_retired_runtime_json_boundaries(repository: Path) -> list[Violation]:
    """Keep retired runtime APIs from becoming a second control plane."""

    violations: list[Violation] = []
    for relative, symbols in RETIRED_RUNTIME_JSON_GO_SYMBOLS.items():
        path = repository / relative
        if not path.exists():
            continue
        source = path.read_text(encoding="utf-8")
        for symbol in symbols:
            if re.search(rf"\bfunc\s+{re.escape(symbol)}\s*\(", source):
                violations.append(
                    Violation(
                        path,
                        f"retired runtime JSON entry point {symbol} must not be restored",
                    )
                )

    appservice_root = repository / "internal/appservice"
    if appservice_root.exists():
        for path in appservice_root.glob("*.go"):
            if path.name.endswith("_test.go"):
                continue
            source = path.read_text(encoding="utf-8")
            for method in RETIRED_DIRECT_RUNTIME_SERVICE_METHODS:
                if re.search(
                    rf"\bfunc\s*\(\s*\w+\s+\*Service\s*\)\s*{re.escape(method)}\s*\(",
                    source,
                ):
                    violations.append(
                        Violation(
                            path,
                            f"runtime mutation {method} must enter through the durable Core journal",
                        )
                    )

    model = repository / "internal/model/model.go"
    if model.exists():
        source = model.read_text(encoding="utf-8")
        for dto in RETIRED_RUNTIME_MODEL_DTOS:
            if re.search(rf"\btype\s+{re.escape(dto)}\s+struct\b", source):
                violations.append(
                    Violation(
                        model,
                        f"retired direct runtime mutation DTO {dto} must not be restored",
                    )
                )

    source_root = repository / "ui/flutter/android/app/src"
    if not source_root.exists():
        return violations
    for suffix in ("*.kt", "*.java"):
        for path in source_root.rglob(suffix):
            source = path.read_text(encoding="utf-8")
            for method in RETIRED_RUNTIME_JSON_KOTLIN_METHODS:
                if re.search(rf"\bNetpilot\s*\.\s*{re.escape(method)}\s*\(", source):
                    violations.append(
                        Violation(
                            path,
                            f"Android runtime control must use typed control.v1, not Netpilot.{method}",
                        )
                    )
    production_root = repository / ANDROID_TUNNEL_SOURCE_ROOT
    if production_root.exists():
        for suffix in ("*.kt", "*.java"):
            for path in production_root.rglob(suffix):
                source = path.read_text(encoding="utf-8")
                for method in RETIRED_RUNTIME_HOST_JSON_KOTLIN_METHODS:
                    if re.search(
                        rf"\bNetpilot\s*(?:\.|::)\s*{re.escape(method)}\b",
                        source,
                    ):
                        violations.append(
                            Violation(
                                path,
                                f"Android runtime host must use typed control.v1, not Netpilot.{method}",
                            )
                        )
    return violations


def check_retired_profile_journal_json_boundaries(repository: Path) -> list[Violation]:
    """Keep profile and mutation-journal calls on the binary control.v1 boundary."""

    violations: list[Violation] = []
    for relative, symbols in RETIRED_PROFILE_JOURNAL_JSON_GO_SYMBOLS.items():
        path = repository / relative
        if not path.exists():
            continue
        source = path.read_text(encoding="utf-8")
        for symbol in symbols:
            if re.search(rf"\bfunc\s+{re.escape(symbol)}\s*\(", source):
                violations.append(
                    Violation(
                        path,
                        f"retired profile/journal JSON entry point {symbol} must not be restored",
                    )
                )
    return violations


def _proto_message_block(source: str, message_name: str) -> str | None:
    declaration = re.search(
        rf"\bmessage\s+{re.escape(message_name)}\s*\{{",
        source,
    )
    if declaration is None:
        return None
    opening = source.find("{", declaration.start())
    depth = 0
    for index in range(opening, len(source)):
        if source[index] == "{":
            depth += 1
        elif source[index] == "}":
            depth -= 1
            if depth == 0:
                return source[opening + 1:index]
    return None


def check_profile_content_staging_boundary(repository: Path) -> list[Violation]:
    """Keep profile bodies on OP125 instead of a 64 KiB OP103/104 bypass."""

    violations: list[Violation] = []
    required_markers: dict[str, tuple[str, ...]] = {
        "contracts/netpilot/v1/common.proto": (
            "OPERATION_PUT_PROFILE_CONTENT = 125;",
        ),
        "contracts/netpilot/v1/control.proto": (
            "PutProfileContentRequest put_profile_content = 125;",
            "PutProfileContentResponse put_profile_content = 125;",
            "ProfileContentLease profile_content_lease = 7;",
        ),
        "contracts/netpilot/v1/read_models.proto": (
            "message ProfileContentDescriptor {",
            "message ProfileContentLease {",
            "ProfileContentDescriptor content_descriptor = 3;",
            "ProfileContentDescriptor content_descriptor = 4;",
            "BeginPutProfileContentRequest begin = 1;",
            "AppendPutProfileContentRequest append = 2;",
            "QueryPutProfileContentRequest query = 3;",
            "FinalizePutProfileContentRequest finalize = 4;",
            "ReleasePutProfileContentRequest release = 5;",
            'reserved "content", "content_size_bytes", "content_sha256";',
            "ProfileContentLease content_lease = 5;",
        ),
        "scripts/check_bridge_contract.py": (
            "MAX_PROFILE_CONTENT_BYTES = 1024 * 1024",
            "MAX_PROFILE_CONTENT_CHUNK_BYTES = 48 * 1024",
            "def _validate_profile_content_descriptor(",
            "def _validate_profile_content_lease(",
            "def _validate_put_profile_content_request(",
            "must not carry raw content",
            "def validate_profile_content_fixture_family(",
        ),
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
        "AndroidCoreProfileContentUploader.kt": (
            "const val MAX_CHUNK_BYTES = 48 * 1024",
            ".setAppend(",
            ".setFinalize(",
            ".setRelease(",
        ),
        "ui/flutter/lib/bridge/control_v1_profile_file_adapter.dart": (
            "controlV1ProfileContentMaxBytes = 1024 * 1024",
        ),
    }
    for relative, markers in required_markers.items():
        path = repository / relative
        if not path.exists():
            continue
        source = path.read_text(encoding="utf-8")
        for marker in markers:
            if marker not in source:
                violations.append(
                    Violation(
                        path,
                        "staged profile-content boundary must retain " + marker,
                    )
                )

    checker = repository / "scripts/check_bridge_contract.py"
    if checker.exists():
        source = checker.read_text(encoding="utf-8")
        for constant, expression in (
            ("MAX_PROFILE_CONTENT_BYTES", r"1024\s*\*\s*1024"),
            ("MAX_PROFILE_CONTENT_CHUNK_BYTES", r"48\s*\*\s*1024"),
        ):
            if re.search(
                rf"(?m)^{constant}\s*=\s*{expression}\s*$",
                source,
            ) is None:
                violations.append(
                    Violation(
                        checker,
                        f"{constant} must retain its exact staged-content limit",
                    )
                )

    read_models = repository / "contracts/netpilot/v1/read_models.proto"
    if read_models.exists():
        source = read_models.read_text(encoding="utf-8")
        for message_name in (
            "ImportProfileRequest",
            "SaveProfileRequest",
            "PickedProfileFile",
        ):
            block = _proto_message_block(source, message_name)
            if block is None:
                violations.append(
                    Violation(
                        read_models,
                        f"staged profile-content message {message_name} is missing",
                    )
                )
                continue
            if re.search(r"\b(?:optional\s+)?(?:string|bytes)\s+content\s*=", block):
                violations.append(
                    Violation(
                        read_models,
                        f"{message_name} must not restore a raw-content 64 KiB bypass",
                    )
                )

    fixture_root = repository / "contracts/netpilot/v1/testdata"
    for operation, directory in (
        ("importProfile", "import_profile"),
        ("saveProfile", "save_profile"),
    ):
        path = fixture_root / directory / "minimal.request.json"
        if not path.exists():
            continue
        try:
            payload = json.loads(path.read_text(encoding="utf-8"))
        except (OSError, json.JSONDecodeError):
            violations.append(Violation(path, "profile-content fixture is not valid JSON"))
            continue
        execute = payload.get("execute")
        request = execute.get(operation) if isinstance(execute, dict) else None
        lease = payload.get("profileContentLease")
        descriptor = request.get("contentDescriptor") if isinstance(request, dict) else None
        lease_descriptor = (
            lease.get("descriptor") if isinstance(lease, dict) else None
        )
        if (
            not isinstance(request, dict)
            or "content" in request
            or not isinstance(descriptor, dict)
            or descriptor != lease_descriptor
        ):
            violations.append(
                Violation(
                    path,
                    f"{operation} fixture must use one matching descriptor/lease "
                    "without a raw-content 64 KiB bypass",
                )
            )

    picked_path = (
        fixture_root / "pick_profile_file" / "query-completed.response.json"
    )
    if picked_path.exists():
        try:
            payload = json.loads(picked_path.read_text(encoding="utf-8"))
            completed = payload["execute"]["pickProfileFile"]["completed"]
        except (OSError, json.JSONDecodeError, KeyError, TypeError):
            violations.append(
                Violation(picked_path, "completed OP211 fixture is malformed")
            )
        else:
            if (
                not isinstance(completed, dict)
                or "contentLease" not in completed
                or {"content", "contentSizeBytes", "contentSha256"} & set(completed)
            ):
                violations.append(
                    Violation(
                        picked_path,
                        "completed OP211 fixture must publish only sourceName plus lease",
                    )
                )

    put_root = fixture_root / "put_profile_content"
    expected_put_files = {
        "begin.request.json",
        "begin.response.json",
        "finalize.request.json",
        "finalize.response.json",
    }
    if put_root.exists():
        actual = {path.name for path in put_root.glob("*.json")}
        if not expected_put_files.issubset(actual):
            violations.append(
                Violation(
                    put_root,
                    "canonical OP125 fixtures must cover begin and finalize pairs",
                )
            )
        for name in ("begin.request.json", "finalize.request.json"):
            path = put_root / name
            if not path.exists():
                continue
            try:
                payload = json.loads(path.read_text(encoding="utf-8"))
                action = name.removesuffix(".request.json")
                descriptor = payload["execute"]["putProfileContent"][action]["lease"][
                    "descriptor"
                ]
                size = int(descriptor["contentSizeBytes"])
            except (OSError, json.JSONDecodeError, KeyError, TypeError, ValueError):
                violations.append(Violation(path, "canonical OP125 fixture is malformed"))
                continue
            if size != 1024 * 1024:
                violations.append(
                    Violation(
                        path,
                        "canonical OP125 manifest must remain exactly 1 MiB",
                    )
                )

    dart_bypasses: dict[str, tuple[re.Pattern[str], ...]] = {
        "ui/flutter/lib/bridge/control_v1_client.dart": (
            re.compile(
                r"reads\.ImportProfileRequest\s*\([\s\S]{0,512}?\bcontent\s*:"
            ),
            re.compile(
                r"reads\.SaveProfileRequest\s*\([\s\S]{0,512}?\bcontent\s*:"
            ),
        ),
        "ui/flutter/lib/bridge/mock_control_v1_client.dart": (
            re.compile(
                r"reads\.PickedProfileFile\s*\([\s\S]{0,512}?\bcontent\s*:"
            ),
        ),
    }
    for relative, patterns in dart_bypasses.items():
        path = repository / relative
        if not path.exists():
            continue
        source = path.read_text(encoding="utf-8")
        for pattern in patterns:
            if pattern.search(source):
                violations.append(
                    Violation(
                        path,
                        "typed profile flow must not construct a raw-content 64 KiB bypass",
                    )
                )

    android_picker = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
        "AndroidControlV1ActivityRequestOperations.kt"
    )
    if android_picker.exists():
        source = android_picker.read_text(encoding="utf-8")
        picked_builder = re.search(
            r"PickedProfileFile\.newBuilder\(\)([\s\S]{0,768}?)\.build\(\)",
            source,
        )
        if picked_builder is not None and re.search(
            r"\.setContent(?:SizeBytes|Sha256)?\s*\(",
            picked_builder.group(1),
        ):
            violations.append(
                Violation(
                    android_picker,
                    "OP211 must publish a lease instead of raw picked content",
                )
            )

    go_root = repository / "internal/controlv1"
    if go_root.exists():
        bypass = re.compile(
            r"Get(?:Import|Save)Profile\s*\(\)\s*\.\s*GetContent\s*\("
        )
        for path in go_root.glob("*.go"):
            if path.name.endswith("_test.go"):
                continue
            if bypass.search(path.read_text(encoding="utf-8")):
                violations.append(
                    Violation(
                        path,
                        "Core control adapter must not read an inline OP103/104 content body",
                    )
                )
    return violations


def check_profile_content_blob_boundary(repository: Path) -> list[Violation]:
    """Keep schema-v10 profile bodies outside the JSON state snapshot."""

    violations: list[Violation] = []
    required_markers: dict[str, tuple[str, ...]] = {
        "internal/appservice/state.go": (
            "profileContentBlobs profileContentBlobStore",
        ),
        "internal/appservice/state_persistence.go": (
            "profileContentReferenceStateSchema = 10",
            "type legacyInlineProfileContentStateFile struct",
            "s.ensureProfileContentBlobsLocked()",
        ),
        "internal/appservice/profile_content_blob.go": (
            'profileContentDirectoryName = "profile-content"',
            'profileContentBlobDirectory = "blobs"',
            'profileContentBlobSuffix    = ".blob"',
            "func (s *fileProfileContentBlobStore) Ensure(",
            "func (s *fileProfileContentBlobStore) Prune(",
            "func (s *stateStore) pruneProfileContentBlobsAtStartupLocked(",
        ),
    }
    state_path = repository / "internal/appservice/state.go"
    if state_path.exists():
        state_source = state_path.read_text(encoding="utf-8")
        for name, field_type, tag in (
            ("ContentRef", "model.ProfileContentDescriptor", "content_ref"),
            ("Content", "string", "-"),
        ):
            if not re.search(r"(?m)^\s*" + name + r"\s+" + re.escape(field_type) +
                             r'\s+`json:"' + re.escape(tag) + r'"`\s*$', state_source):
                violations.append(Violation(state_path, f'profile content blob boundary must retain {name} {field_type} `json:"{tag}"`'))
    for relative, markers in required_markers.items():
        path = repository / relative
        if not path.exists():
            continue
        source = path.read_text(encoding="utf-8")
        for marker in markers:
            if marker not in source:
                violations.append(
                    Violation(
                        path,
                        "profile content blob boundary must retain " + marker,
                    )
                )

    persistence = repository / "internal/appservice/state_persistence.go"
    if persistence.exists():
        source = persistence.read_text(encoding="utf-8")
        write_start = source.find("func (s *stateStore) writeLockedFrom(")
        if write_start < 0:
            write_start = source.find("func (s *stateStore) writeLocked() error")
        write_end = source.find("\nfunc ", write_start + 1)
        body = source[write_start:write_end] if write_start >= 0 and write_end >= 0 else ""
        ensure = body.find("s.ensureProfileContentBlobsLocked()")
        encode = body.find("json.Marshal(")
        commit = body.find("s.backend.Commit(encoded, s.committedSnapshot)")
        if ensure < 0 or encode < 0 or commit < 0 or not (ensure < encode < commit):
            violations.append(
                Violation(
                    persistence,
                    "profile blobs must be durable before encoding and committing current state",
                )
            )

    blob_store = repository / "internal/appservice/profile_content_blob.go"
    if blob_store.exists():
        source = blob_store.read_text(encoding="utf-8")
        ensure_start = source.find("func (s *fileProfileContentBlobStore) Ensure(")
        ensure_end = source.find("\nfunc (s *fileProfileContentBlobStore) Read(", ensure_start + 1)
        ensure_body = (
            source[ensure_start:ensure_end]
            if ensure_start >= 0 and ensure_end >= 0
            else ""
        )
        temporary = ensure_body.find("s.writeTempLocked(body)")
        rename = ensure_body.find("s.ops.Rename(temporary, path)")
        directory_sync = ensure_body.find("s.syncDirectoryLocked()", rename + 1)
        if (
            temporary < 0
            or rename < 0
            or directory_sync < 0
            or not (temporary < rename < directory_sync)
        ):
            violations.append(
                Violation(
                    blob_store,
                    "profile blob install must keep temp before rename before directory fsync",
                )
            )

        temp_start = source.find("func (s *fileProfileContentBlobStore) writeTempLocked(")
        temp_end = source.find("\nfunc ", temp_start + 1)
        temp_body = source[temp_start:temp_end] if temp_start >= 0 and temp_end >= 0 else ""
        write = temp_body.find("io.Copy(file, bytes.NewReader(body))")
        file_sync = temp_body.find("file.Sync()")
        close = temp_body.find("file.Close()", file_sync + 1)
        if write < 0 or file_sync < 0 or close < 0 or not (write < file_sync < close):
            violations.append(
                Violation(
                    blob_store,
                    "profile blob temp must keep write before file fsync before close",
                )
            )

    return violations


def check_runtime_history_sqlite_boundary(repository: Path) -> list[Violation]:
    """Keep the schema-v11 migration reader/writer crash-consistent."""

    violations: list[Violation] = []
    required_markers: dict[str, tuple[str, ...]] = {
        "internal/appservice/state.go": (
            "RuntimeHistoryRef",
            "runtimeHistoryStore",
            "businessVersion",
        ),
        "internal/appservice/state_persistence.go": (
            "runtimeHistorySQLiteStateSchema = 11",
            "type businessStateFile struct",
            "businessStateFromState(s.state)",
            "runtime history reference is required",
            "s.runtimeHistory.PrepareReset(",
            "s.runtimeHistory.Prepare(",
            "s.runtimeHistory.Promote(",
            "s.runtimeHistory.Commit(",
        ),
        "internal/appservice/runtime_history_store.go": (
            'runtimeHistoryDatabaseName  = "netpilot-runtime-history.sqlite3"',
            "type runtimeHistoryStore interface",
            "PrepareReset(",
            "runtimeHistoryTransactionError",
        ),
        "internal/appservice/runtime_history_sqlite.go": (
            '_ "github.com/ncruces/go-sqlite3/driver"',
            "maxRuntimeHistoryDatabaseBytes",
            "PRAGMA journal_mode = DELETE",
            "PRAGMA synchronous = FULL",
            "PRAGMA max_page_count",
            "CREATE TABLE IF NOT EXISTS runtime_history_observations",
            "CREATE TABLE IF NOT EXISTS runtime_history_metric_samples",
            "CREATE TABLE IF NOT EXISTS runtime_history_changes",
            "CREATE TABLE IF NOT EXISTS runtime_history_pending_meta",
            "replace_database",
            "runtime_history_observations_owner_time_idx",
            "runtime_history_metric_owner_time_idx",
            "os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600",
        ),
    }
    for relative, markers in required_markers.items():
        path = repository / relative
        if not path.exists():
            continue
        source = path.read_text(encoding="utf-8")
        for marker in markers:
            if marker not in source:
                violations.append(
                    Violation(
                        path,
                        "runtime history SQLite boundary must retain " + marker,
                    )
                )

    persistence = repository / "internal/appservice/state_persistence.go"
    if persistence.exists():
        source = persistence.read_text(encoding="utf-8")
        business = re.search(
            r"type\s+businessStateFile\s+struct\s*\{([\s\S]*?)\n\}",
            source,
        )
        forbidden = (
            "Observations",
            "MetricSamples",
            "MetricSampleRetentionSaturated",
            "RuntimeChanges",
            "RuntimeChangeRetentionSaturated",
            "RuntimeChangeSequence",
        )
        if business is None or any(marker in business.group(1) for marker in forbidden):
            violations.append(
                Violation(
                    persistence,
                    "schema-v11 business JSON must exclude all runtime history fields",
                )
            )

        write_start = source.find("func (s *stateStore) writeLockedFrom(")
        write_end = source.find("\nfunc ", write_start + 1)
        body = source[write_start:write_end] if write_start >= 0 and write_end >= 0 else ""
        prepare_positions = [
            position
            for position in (
                body.find("s.runtimeHistory.PrepareReset("),
                body.find("s.runtimeHistory.Prepare("),
            )
            if position >= 0
        ]
        prepare = min(prepare_positions) if prepare_positions else -1
        publish = body.find("s.backend.Commit(encoded, s.committedSnapshot)")
        promote = body.find("s.runtimeHistory.Promote(", publish + 1)
        if (
            prepare < 0
            or publish < 0
            or promote < 0
            or not (prepare < publish < promote)
        ):
            violations.append(
                Violation(
                    persistence,
                    "mixed state writes must prepare SQLite before JSON publication and promote afterward",
                )
            )
        if "State:          businessStateFromState(s.state)" not in body or re.search(
            r"State:\s+s\.state\b", body
        ):
            violations.append(
                Violation(
                    persistence,
                    "schema-v11 writer must encode the explicit business projection",
                )
            )

    state = repository / "internal/appservice/state.go"
    if state.exists():
        source = state.read_text(encoding="utf-8")
        state_file = re.search(r"type\s+stateFile\s+struct\s*\{([\s\S]*?)\n\}", source)
        if (
            state_file is None
            or "RuntimeHistoryRef" not in state_file.group(1)
            or '`json:"-"`' not in state_file.group(1)
        ):
            violations.append(
                Violation(
                    state,
                    "runtime history database identity must remain transient inside stateFile",
                )
            )

    return violations


def check_core_state_sqlite_boundary(repository: Path) -> list[Violation]:
    """Keep current production state under one SQLite transaction."""

    violations: list[Violation] = []
    required_markers: dict[str, tuple[str, ...]] = {
        "internal/appservice/state.go": (
            "coreState         *sqliteCoreStateStore",
            "coreState.Installed()",
            "store.loadInstalledCoreState(coreState)",
            "coreState.Initialize(&store.state, store.version)",
            "inspectCoreStateTombstone(dataDir)",
            "Core SQLite database is missing after schema-13 installation",
            "ensureCoreStateTombstone(dataDir, store.runtimeHistoryRef, tombstone)",
        ),
        "internal/appservice/state_persistence.go": (
            "if s.coreState != nil {",
            "return s.writeCoreStateLockedFrom(before, updates...)",
            "func (s *stateStore) writeCoreStateLockedFrom(",
            "s.ensureProfileContentBlobsLocked()",
            "s.coreState.Commit(",
        ),
        "internal/appservice/core_state_sqlite.go": (
            "type coreBusinessStateFile struct",
            "type sqliteCoreStateStore struct",
            "history *sqliteRuntimeHistoryStore",
            "func (store *sqliteCoreStateStore) LoadRecovery(",
            "func (store *sqliteCoreStateStore) ResetFromRecovery(",
            "captureCoreMutationGCHistory(tx, &gcDeletions)",
            "replaceCoreRecoveryCheckpoint(tx, before, expectedVersion, len(gcDeletions), expectedPayload)",
            "syncTargetEvidence(tx, previousRows, nextRows, known, &staged.image.inventory)",
            "preserveCoreMutationForRecovery(",
            "coreMutationJournalEqual(",
            "validateAndNormalizeStoredCoreMutationJournal(&state)",
            "store.history.beginWrite()",
            "applyRuntimeHistoryDelta(tx, historyDelta)",
            "writeRuntimeHistoryMetadata(tx, reference, targetVersion)",
            "writeCoreStateMetadata(tx, coreStateMetadataFromState(after, targetVersion))",
            "writeCoreMutationGCWitness(tx, gcDeletions, before, after, expectedVersion.Generation, targetVersion.Generation, targetVersion.Lineage, coreMutationGCNow(store))",
        ),
        "internal/appservice/runtime_history_sqlite.go": (
            "runtimeHistoryDatabaseSchemaVersion  = 10",
            "tx.Exec(coreMutationGCWitnessSchema)",
            "maxCoreStateDatabaseOverheadBytes",
            "2*maxStateSnapshotBytes + maxRuntimeHistoryDatabaseBytes +",
            "CREATE TABLE IF NOT EXISTS core_state_meta",
            "CREATE TABLE IF NOT EXISTS core_business_state",
            "CREATE TABLE IF NOT EXISTS core_mutation_journal",
            "CREATE TABLE IF NOT EXISTS core_state_recovery",
            "CREATE TABLE IF NOT EXISTS core_mutation_journal_history",
            "core_mutation_journal_created_idx",
            "core_mutation_journal_state_created_idx",
            "installed_generation INTEGER NOT NULL",
            "superseded_generation INTEGER NOT NULL",
            "validateRuntimeHistorySQLiteSchema(store.db)",
        ),
        "internal/appservice/profile_content_blob.go": (
            "s.coreState.LoadRecovery()",
            "errors.Is(err, errCoreStateNoRecovery)",
        ),
        "internal/appservice/core_state_tombstone.go": (
            "type coreStateTombstone struct",
            "coreStateTombstoneStorage  = \"core_sqlite\"",
            "SchemaVersion: coreStateSQLiteStorageSchema",
            "atomicWriteFile(",
            "os.Remove(previousPath)",
            "syncDirectory(dataDir)",
        ),
    }
    for relative, markers in required_markers.items():
        path = repository / relative
        if not path.exists():
            continue
        source = path.read_text(encoding="utf-8")
        for marker in markers:
            if marker not in source:
                violations.append(
                    Violation(
                        path,
                        "Core state SQLite boundary must retain " + marker,
                    )
                )

    core = repository / "internal/appservice/core_state_sqlite.go"
    if core.exists():
        source = core.read_text(encoding="utf-8")
        if not re.search(r"(?m)^\s*(?:const\s+)?coreStateSQLiteStorageSchema\s*=\s*33\s*$", source):
            violations.append(Violation(core, "Core state SQLite boundary must retain coreStateSQLiteStorageSchema = 33"))
        retention_test = repository / "ui/flutter/android/app/src/androidTest/kotlin/app/netpilot/android/AndroidUpgradeRetentionInstrumentedTest.kt"
        if retention_test.exists():
            core_schema = re.search(r"coreStateSQLiteStorageSchema\s*=\s*(\d+)\b", source)
            expected_schema = re.search(
                r"const\s+val\s+EXPECTED_CORE_STORAGE_SCHEMA\s*=\s*(\d+)\b",
                retention_test.read_text(encoding="utf-8"),
            )
            if core_schema is None or expected_schema is None or core_schema.group(1) != expected_schema.group(1):
                violations.append(Violation(retention_test, "Android retained-upgrade schema expectation must match Core storage schema"))
        business = re.search(
            r"type\s+coreBusinessStateFile\s+struct\s*\{([\s\S]*?)\n\}",
            source,
        )
        forbidden = (
            "MutationJournal",
            "Observations",
            "MetricSamples",
            "RuntimeChanges",
            "RuntimeHistoryRef",
        )
        if business is None or any(marker in business.group(1) for marker in forbidden):
            violations.append(
                Violation(
                    core,
                    "Core business BLOB must exclude receipts and runtime history",
                )
            )

        commit_start = source.find("func (store *sqliteCoreStateStore) Commit(")
        commit_end = source.find("\nfunc ", commit_start + 1)
        body = source[commit_start:commit_end] if commit_start >= 0 and commit_end >= 0 else ""
        ordered = (
            body.find("store.history.beginWrite()"),
            body.find("captureCoreMutationGCHistory(tx, &gcDeletions)"),
            body.find("replaceCoreRecoveryCheckpoint(tx, before, expectedVersion, len(gcDeletions), expectedPayload)"),
            body.find("syncTargetEvidence(tx, previousRows, nextRows, known, &staged.image.inventory)"),
            body.find("UPDATE core_business_state"),
            body.find("syncCoreMutationJournal("),
            body.find("applyRuntimeHistoryDelta(tx, historyDelta)"),
            body.find("writeRuntimeHistoryMetadata(tx, reference, targetVersion)"),
            body.find("writeCoreStateMetadata(tx, coreStateMetadataFromState(after, targetVersion))"),
            body.find("writeCoreMutationGCWitness(tx, gcDeletions, before, after, expectedVersion.Generation, targetVersion.Generation, targetVersion.Lineage, coreMutationGCNow(store))"),
            body.find("tx.Commit()"),
        )
        if any(position < 0 for position in ordered) or tuple(sorted(ordered)) != ordered:
            violations.append(
                Violation(
                    core,
                    "Core commit must publish recovery, business, receipts, history, metadata, and exact GC witness in one ordered SQLite transaction",
                )
            )
        if "sql.Open(" in source or "runtimeHistoryDatabaseName" in source:
            violations.append(
                Violation(
                    core,
                    "schema-v12 Core state must reuse the runtime-history SQLite authority",
                )
            )
        for method in ("Load", "LoadRecovery"):
            start = source.find(f"func (store *sqliteCoreStateStore) {method}(")
            end = source.find("\nfunc ", start + 1)
            method_body = source[start:end] if start >= 0 and end >= 0 else ""
            if "validateAndNormalizeStoredCoreMutationJournal(&state)" not in method_body:
                violations.append(
                    Violation(
                        core,
                        f"schema-v12 {method} must validate receipt digests without eagerly decoding every terminal payload",
                    )
                )

    sqlite = repository / "internal/appservice/runtime_history_sqlite.go"
    if sqlite.exists():
        source = sqlite.read_text(encoding="utf-8")
        start = source.find("func (store *sqliteRuntimeHistoryStore) initializeConnection()")
        end = source.find("\nfunc ", start + 1)
        body = source[start:end] if start >= 0 and end >= 0 else ""
        version = body.find('store.db.QueryRow("PRAGMA user_version")')
        pragmas = body.find("pragmas := []string{")
        schema = body.find("store.db.Exec(runtimeHistorySQLiteSchema)")
        preflight = body.find("validateRuntimeHistorySQLiteSchema(store.db)")
        validate = body.rfind("validateRuntimeHistorySQLiteSchema(store.db)")
        if (
            version < 0
            or pragmas < 0
            or schema < 0
            or preflight < 0
            or validate < 0
            or "if schemaVersion >= 4 {" not in body
            or "if schemaVersion < 4 {" not in body
            or "else if schemaVersion == 4 || schemaVersion == 5 {" not in body
            or not (version < preflight < pragmas < schema < validate)
        ):
            violations.append(
                Violation(
                    sqlite,
                    "SQLite initialization must reject future versions before writes, validate existing v4+ objects before migration and retain final schema validation",
                )
            )
        migration_start = body.find("else if schemaVersion == 4 || schemaVersion == 5 {")
        migration_end = body.find("} else if schemaVersion == 0 {", migration_start + 1)
        migration = body[migration_start:migration_end] if migration_start >= 0 and migration_end >= 0 else ""
        migration_order = (
            migration.find("store.beginWrite()"),
            migration.find("tx.Exec(coreMutationGCWitnessSchema)"),
            migration.find('"PRAGMA user_version = %d"'),
            migration.find("tx.Commit()"),
        )
        if any(position < 0 for position in migration_order) or tuple(sorted(migration_order)) != migration_order:
            violations.append(Violation(sqlite, "Core physical v4/v5 migration must atomically install the GC witness table before publishing v6"))

    persistence = repository / "internal/appservice/state_persistence.go"
    if persistence.exists():
        source = persistence.read_text(encoding="utf-8")
        dispatch_start = source.find("func (s *stateStore) writeLockedFrom(")
        dispatch_end = source.find("\nfunc ", dispatch_start + 1)
        dispatch = source[dispatch_start:dispatch_end] if dispatch_start >= 0 and dispatch_end >= 0 else ""
        core_dispatch = dispatch.find("if s.coreState != nil {")
        legacy_write = dispatch.find("s.backend.Commit(encoded, s.committedSnapshot)")
        if core_dispatch < 0 or legacy_write < 0 or core_dispatch > legacy_write:
            violations.append(
                Violation(
                    persistence,
                    "schema-v12 production writes must dispatch to Core SQLite before the legacy JSON migration writer",
                )
            )

        core_write_start = source.find("func (s *stateStore) writeCoreStateLockedFrom(")
        core_write_end = source.find("\nfunc ", core_write_start + 1)
        core_write = source[core_write_start:core_write_end] if core_write_start >= 0 and core_write_end >= 0 else ""
        ensure = core_write.find("s.ensureProfileContentBlobsLocked()")
        commit = core_write.find("s.coreState.Commit(")
        if ensure < 0 or commit < 0 or ensure > commit or "s.backend.Commit(" in core_write:
            violations.append(
                Violation(
                    persistence,
                    "schema-v12 writer must durably install blobs before its sole Core SQLite commit",
                )
            )

    state = repository / "internal/appservice/state.go"
    if state.exists():
        source = state.read_text(encoding="utf-8")
        start = source.find("func newFileStore(dataDir string)")
        end = source.find("\nfunc ", start + 1)
        body = source[start:end] if start >= 0 and end >= 0 else ""
        tombstone = body.find("inspectCoreStateTombstone(dataDir)")
        database = body.find("newSQLiteRuntimeHistoryStore(dataDir)")
        initialize = body.find("coreState.Initialize(&store.state, store.version)")
        retire = body.find("ensureCoreStateTombstone(dataDir, store.runtimeHistoryRef, tombstone)")
        if (
            tombstone < 0
            or database < 0
            or initialize < 0
            or retire < 0
            or not (tombstone < database < initialize < retire)
        ):
            violations.append(
                Violation(
                    state,
                    "schema-v12 bootstrap must inspect its tombstone before opening SQLite and retire legacy JSON only after Core initialization",
                )
            )

    return violations


def check_profile_detail_boundary(repository: Path) -> list[Violation]:
    """Keep OP105 summary-only and centralize OP130-backed UI hydration."""

    violations: list[Violation] = []
    required_markers: dict[str, tuple[str, ...]] = {
        "contracts/netpilot/v1/common.proto": (
            "OPERATION_GET_PROFILE_DETAIL = 130;",
        ),
        "contracts/netpilot/v1/control.proto": (
            "GetProfileDetailRequest get_profile_detail = 130;",
            "GetProfileDetailResponse get_profile_detail = 130;",
        ),
        "internal/appservice/profile_detail.go": (
            "func (s *Service) GetProfileDetail(",
            "store.mu.Lock()",
            "stored.Profile.ContentSizeBytes != stored.ContentRef.ContentSizeBytes",
            "validateProfileContentBody([]byte(stored.Content), stored.ContentRef)",
        ),
        "internal/controlv1/profile_operations.go": (
            "func (e *Executor) executeGetProfileDetail(",
            "ErrProfileDetailMinimumStateVersion",
            "GetProfileDetailResponse{",
        ),
        "ui/flutter/lib/bridge/control_v1_client.dart": (
            "Future<ProfileDetailView> getProfileDetail(",
            "common.Operation.OPERATION_GET_PROFILE_DETAIL",
            "reads.GetProfileDetailRequest(",
        ),
        "ui/flutter/lib/bridge/control_v1_adapters.dart": (
            "ProfileDetailView controlV1ProfileDetailView(",
            "ProfileSummaryView controlV1ProfileSummaryView(",
        ),
        "ui/flutter/lib/bridge/netpilot_bridge.dart": (
            "Future<ProfileDetailView> getProfileDetail(",
        ),
        "ui/flutter/lib/bridge/profile_catalog_loader.dart": (
            "Drains one immutable OP105 catalog snapshot",
            "final summaries = <ProfileSummaryView>[];",
        ),
        "ui/flutter/lib/profile/profile_hydration_snapshot_loader.dart": (
            "typedef ProfileHydrationDetailLoader",
            "ProfileHydrationSnapshotPhase.detail",
            "detail = await _loadProfileDetail(",
            "OP130 is",
            "the sole source of parsed profile detail",
        ),
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
        "AndroidControlV1CoreRuntimeOperations.kt": (
            "validateProfileDetailRequest(request.execute.getProfileDetail)",
            "private fun validateProfileDetail(",
            "ExecuteRequest.OperationCase.GET_PROFILE_DETAIL -> "
            "Operation.OPERATION_GET_PROFILE_DETAIL",
        ),
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
        "AndroidControlV1Dispatcher.kt": (
            "Operation.OPERATION_GET_PROFILE_DETAIL,",
        ),
    }
    for relative, markers in required_markers.items():
        path = repository / relative
        if not path.exists():
            continue
        source = path.read_text(encoding="utf-8")
        for marker in markers:
            if marker not in source:
                violations.append(
                    Violation(
                        path,
                        "typed profile-detail boundary must retain " + marker,
                    )
                )

    detail_path = repository / "internal/appservice/profile_detail.go"
    if detail_path.exists():
        projection_path = repository / "internal/appservice/profile_read_projection.go"
        if not source_contains_tokens(
            detail_path.read_text(encoding="utf-8"),
            "Profile: projectProfileReadModel(stored.Profile, stored.Content)",
        ):
            violations.append(Violation(detail_path, "profile detail must return the content-bound detached read projection"))
        if not projection_path.exists() or not source_contains_tokens(
            projection_path.read_text(encoding="utf-8"),
            "projected := cloneProfile(profile)",
        ):
            violations.append(Violation(projection_path, "profile read projection must clone before rebuilding derived rules"))

    read_models = repository / "contracts/netpilot/v1/read_models.proto"
    if read_models.exists():
        source = read_models.read_text(encoding="utf-8")
        expected_fields = {
            "GetProfileDetailRequest": {
                "string profile_id = 1;",
                "string expected_content_sha256 = 2;",
                "optional StateVersion minimum_state_version = 3;",
            },
            "GetProfileDetailResponse": {
                "Profile profile = 1;",
                "int64 updated_unix_seconds = 2;",
                "StateVersion state_version = 3;",
            },
        }
        for message_name, expected in expected_fields.items():
            block = _proto_message_block(source, message_name)
            if block is None:
                violations.append(
                    Violation(
                        read_models,
                        f"typed profile-detail message {message_name} is missing",
                    )
                )
                continue
            actual = {
                " ".join(declaration.split())
                for declaration in re.findall(
                    r"(?m)^\s*((?:optional\s+)?[A-Za-z0-9_.]+\s+"
                    r"[A-Za-z0-9_]+\s*=\s*\d+\s*;)",
                    block,
                )
            }
            if actual != expected:
                violations.append(
                    Violation(
                        read_models,
                        f"{message_name} must retain its exact three-field OP130 shape",
                    )
                )
        response = _proto_message_block(source, "GetProfileDetailResponse")
        if response is not None and re.search(
            r"\b(?:content_sha256|content_size_bytes)\s*=",
            response,
        ):
            violations.append(
                Violation(
                    read_models,
                    "OP130 response must carry content metadata only inside Profile",
                )
            )

        list_response = _proto_message_block(source, "ListProfilesResponse")
        if list_response is None:
            violations.append(
                Violation(
                    read_models,
                    "OP105 ListProfilesResponse must retain its summary-only shape",
                )
            )
        else:
            normalized = " ".join(list_response.split())
            if "repeated ProfileSummary profiles = 2;" not in normalized:
                violations.append(
                    Violation(
                        read_models,
                        "OP105 profiles must be repeated ProfileSummary, never full Profile records",
                    )
                )
            if re.search(r"\brepeated\s+(?:Profile|ProfileRecord)\s+profiles\s*=", list_response):
                violations.append(
                    Violation(
                        read_models,
                        "OP105 must not carry full Profile or ProfileRecord entries",
                    )
                )

        profile_summary = _proto_message_block(source, "ProfileSummary")
        if profile_summary is None:
            violations.append(
                Violation(
                    read_models,
                    "OP105 ProfileSummary projection is missing",
                )
            )
        else:
            normalized = " ".join(profile_summary.split())
            if "reserved 12;" not in normalized or 'reserved "compile_summary";' not in normalized:
                violations.append(
                    Violation(
                        read_models,
                        "ProfileSummary must reserve the retired compile_summary owner",
                    )
                )
            if re.search(r"\bProfile\s+profile\s*=", profile_summary):
                violations.append(
                    Violation(
                        read_models,
                        "ProfileSummary must remain a bounded scalar projection",
                    )
                )

    mock_dispatch = (
        repository / "ui/flutter/lib/bridge/mock_bridge/mock_dispatch.dart"
    )
    if mock_dispatch.exists():
        source = mock_dispatch.read_text(encoding="utf-8")
        start = source.find(
            "if (operation == common.Operation.OPERATION_GET_PROFILE_DETAIL)"
        )
        end = source.find("\n  if (operation ==", start + 1) if start >= 0 else -1
        detail_block = source[start : end if end >= 0 else len(source)]
        if (
            start < 0
            or "_savedProfiles[profileID]" not in detail_block
            or "_mockProfileList(" in detail_block
            or "OPERATION_LIST_PROFILES" in detail_block
            or "OPERATION_GET_PROFILE_CONTENT" in detail_block
        ):
            violations.append(
                Violation(
                    mock_dispatch,
                    "mock OP130 must read its independent full profile store directly",
                )
            )

    flutter_lib = repository / "ui/flutter/lib"
    if flutter_lib.exists():
        full_profile_constructor_owners = frozenset(
            {
                "bridge/models/profile_models.dart",
                "bridge/control_v1_adapters.dart",
            }
        )
        full_profile_json_owners = frozenset(
            {
                "bridge/models/profile_models.dart",
                "bridge/mock_control_v1_client.dart",
            }
        )
        retired_handwritten_symbols = (
            "ProfileRecordView",
            "CompileSummaryView",
            "compileSummary",
        )
        profile_constructor = re.compile(r"(?<![A-Za-z0-9_])ProfileView\s*\(")
        profile_from_json = re.compile(
            r"(?<![A-Za-z0-9_])ProfileView\s*\.\s*fromJson\s*\("
        )
        profile_constructor_tearoff = re.compile(
            r"(?<![A-Za-z0-9_])ProfileView\s*\.\s*new\b"
        )
        for path in flutter_lib.rglob("*.dart"):
            relative = path.relative_to(flutter_lib)
            relative_name = relative.as_posix()
            if relative_name.startswith(FLUTTER_GENERATED_ROOT):
                continue
            if relative.parts and relative.parts[0] == "bridge":
                is_bridge = True
            else:
                is_bridge = False
            source = path.read_text(encoding="utf-8")
            if not is_bridge and re.search(r"\.\s*getProfileDetail\s*\(", source):
                violations.append(
                    Violation(
                        path,
                        "OP130 calls must enter UI through ProfileHydrationSnapshotLoader",
                    )
                )
            for symbol in retired_handwritten_symbols:
                if symbol in source:
                    violations.append(
                        Violation(
                            path,
                            "retired handwritten profile catalogue owner must not return: "
                            + symbol,
                        )
                    )
            if (
                profile_constructor.search(source)
                or profile_constructor_tearoff.search(source)
            ) and relative_name not in full_profile_constructor_owners:
                violations.append(
                    Violation(
                        path,
                        "full ProfileView construction is restricted to typed model and "
                        "control.v1 adapter owners; summaries must hydrate through OP130",
                    )
                )
            if (
                profile_from_json.search(source)
                and relative_name not in full_profile_json_owners
            ):
                violations.append(
                    Violation(
                        path,
                        "ProfileView.fromJson is restricted to typed model and independent "
                        "mock full-record owners; summaries must never fabricate full profiles",
                    )
                )

        retired_catalogue_symbols = {
            "home/home_controller_tunnel_actions.dart": (
                "_refreshStartedProfileMetadata",
                "updateCompileSummary",
            ),
        }
        for relative, symbols in retired_catalogue_symbols.items():
            path = flutter_lib / relative
            if not path.exists():
                continue
            source = path.read_text(encoding="utf-8")
            for symbol in symbols:
                if symbol in source:
                    violations.append(
                        Violation(
                            path,
                            "retired OP105 compile metadata refresh must not return: " + symbol,
                        )
                    )

    return violations


def check_retired_core_utility_json_boundaries(repository: Path) -> list[Violation]:
    """Keep lifecycle, artifact, and redaction calls on binary control.v1."""

    violations: list[Violation] = []
    for relative, symbols in RETIRED_CORE_UTILITY_JSON_GO_SYMBOLS.items():
        path = repository / relative
        if not path.exists():
            continue
        source = path.read_text(encoding="utf-8")
        for symbol in symbols:
            if re.search(rf"\bfunc\s+{re.escape(symbol)}\s*\(", source):
                violations.append(
                    Violation(
                        path,
                        f"retired Core utility JSON entry point {symbol} must not be restored",
                    )
                )

    production_root = repository / ANDROID_TUNNEL_SOURCE_ROOT
    if production_root.exists():
        for suffix in ("*.kt", "*.java"):
            for path in production_root.rglob(suffix):
                source = path.read_text(encoding="utf-8")
                for method in RETIRED_CORE_UTILITY_JSON_KOTLIN_METHODS:
                    if re.search(
                        rf"\bNetpilot\s*(?:\.|::)\s*{re.escape(method)}\b",
                        source,
                    ):
                        violations.append(
                            Violation(
                                path,
                                f"Android Core utility must use typed control.v1, not Netpilot.{method}",
                            )
                        )
    return violations


def check_flutter_mock_binary_boundary(repository: Path) -> list[Violation]:
    """Keep the development mock behind the real binary control.v1 client."""

    violations: list[Violation] = []
    client = repository / "ui/flutter/lib/bridge/mock_control_v1_client.dart"
    if client.exists():
        source = client.read_text(encoding="utf-8")
        required = {
            "production client inheritance": (
                r"class\s+MockNetPilotControlV1Client\s+extends\s+NetPilotControlV1Client\b"
            ),
            "binary in-process exchange": r"Future<Uint8List>\s+exchange\s*\(\s*Uint8List\s+bytes",
        }
        for label, pattern in required.items():
            if re.search(pattern, source) is None:
                violations.append(Violation(client, f"Flutter mock must retain {label}"))
        forbidden = {
            "legacy stub client": (
                r"class\s+MockNetPilotControlV1Client\s+extends\s+"
                r"NetPilotControlV1ClientPortStub\b"
            ),
            "string method dispatch": r"\bString\s+method\b",
            "JSON envelope decode": r"\bjsonDecode\s*\(",
            "legacy mock invocation": r"\bMockBridge\.invoke\s*\(",
            "method-keyed error injection": r"\bsetMethodError\s*\(",
        }
        for label, pattern in forbidden.items():
            if re.search(pattern, source):
                violations.append(Violation(client, f"Flutter mock restored {label}"))

    dispatch = repository / "ui/flutter/lib/bridge/mock_bridge/mock_dispatch.dart"
    if dispatch.exists():
        source = dispatch.read_text(encoding="utf-8")
        for label, pattern in {
            "string method parameter": r"\bString\s+method\b",
            "string method comparison": r"\bmethod\s*==\s*['\"]",
            "JSON transport envelope": r"\bjson(?:Decode|Encode)\s*\(",
        }.items():
            if re.search(pattern, source):
                violations.append(Violation(dispatch, f"Flutter mock dispatch restored {label}"))
    return violations


def check_android_tunnel_artifact_boundary(repository: Path) -> list[Violation]:
    """Keep every Android compile path on typed OP109 with no Go Mobile side door."""

    violations: list[Violation] = []
    source_root = repository / ANDROID_TUNNEL_SOURCE_ROOT
    save_profile = re.compile(r"\bNetpilot\s*(?:\.|::)\s*saveProfile\b")
    for suffix in ("*.kt", "*.java"):
        for path in source_root.rglob(suffix):
            source = path.read_text(encoding="utf-8")
            if save_profile.search(source):
                violations.append(
                    Violation(
                        path,
                        "Android production must not persist profiles through the legacy Netpilot.saveProfile API",
                    )
                )
            for symbol in ANDROID_FORBIDDEN_TUNNEL_SYMBOLS:
                if re.search(rf"\b{re.escape(symbol)}\b", source):
                    violations.append(
                        Violation(
                            path,
                            f"Android VPN start/reload must not restore retired {symbol}",
                        )
                    )
    compile_profile = re.compile(r"\bNetpilot\s*(?:\.|::)\s*compileProfile\b")
    all_android_sources = repository / "ui/flutter/android/app/src"
    for suffix in ("*.kt", "*.java"):
        for path in all_android_sources.rglob(suffix):
            source = path.read_text(encoding="utf-8")
            if compile_profile.search(source):
                violations.append(
                    Violation(
                        path,
                        "retired Netpilot.compileProfile must not bypass typed OP109",
                    )
                )
    for relative, pattern in RETIRED_COMPILE_ENTRYPOINTS.items():
        path = repository / relative
        if (
            path.exists()
            and re.search(pattern, path.read_text(encoding="utf-8"))
            and not any(
                violation.path == path and "Netpilot.compileProfile" in violation.detail
                for violation in violations
            )
        ):
            violations.append(
                Violation(
                    path,
                    "retired compile compatibility entrypoint must not bypass typed OP109",
                )
            )
    return violations


def check_retired_android_vpn_runtime_owner(repository: Path) -> list[Violation]:
    """Keep the durable SQLite Host as the only production VPN session/control owner."""

    violations: list[Violation] = []
    source_root = repository / ANDROID_TUNNEL_SOURCE_ROOT
    if not source_root.exists():
        return violations
    for suffix in ("*.kt", "*.java"):
        for path in source_root.rglob(suffix):
            source = path.read_text(encoding="utf-8")
            for symbol, pattern in RETIRED_ANDROID_VPN_RUNTIME_OWNER_PATTERNS.items():
                if re.search(pattern, source):
                    violations.append(
                        Violation(
                            path,
                            f"retired Android VPN runtime owner {symbol} must not be restored",
                        )
                    )
    return violations


def check_retired_android_platform_state(repository: Path) -> list[Violation]:
    """Prevent the pre-SQLite envelope/session side doors from becoming authorities again."""

    violations: list[Violation] = []
    source_root = repository / "ui/flutter/android/app/src"
    if not source_root.exists():
        return violations
    for suffix in ("*.kt", "*.java"):
        for path in source_root.rglob(suffix):
            source = path.read_text(encoding="utf-8")
            for symbol in RETIRED_ANDROID_PLATFORM_STATE_SYMBOLS:
                if re.search(rf"\b{re.escape(symbol)}\b", source):
                    violations.append(
                        Violation(
                            path,
                            f"retired Android platform-state authority {symbol} must not be restored",
                        )
                    )
    production_root = source_root / "main"
    if production_root.exists():
        for file_name in RETIRED_PRE_SQLITE_IMPORT_FILES:
            for path in production_root.rglob(file_name):
                violations.append(
                    Violation(
                        path,
                        f"retired pre-SQLite import file {file_name} must not be restored",
                    )
                )
        for suffix in ("*.kt", "*.java"):
            for path in production_root.rglob(suffix):
                source = path.read_text(encoding="utf-8")
                for symbol, pattern in RETIRED_PRE_SQLITE_IMPORT_PATTERNS.items():
                    if re.search(pattern, source):
                        violations.append(
                            Violation(
                                path,
                                f"retired pre-SQLite import {symbol} must not be restored",
                            )
                        )
    for relative in ANDROID_LEGACY_LIFECYCLE_ENTRY_FILES:
        path = repository / relative
        if not path.exists():
            continue
        source = path.read_text(encoding="utf-8")
        for method in RETIRED_ANDROID_LEGACY_LIFECYCLE_METHODS:
            if re.search(rf"\b{re.escape(method)}\b", source):
                violations.append(
                    Violation(
                        path,
                        f"retired Android legacy lifecycle method {method} must not be restored",
                    )
                )
    production_root = repository / ANDROID_PLATFORM_STATE_PRODUCTION_ROOT
    if production_root.exists():
        for relative, markers in ANDROID_PLATFORM_STATE_PRODUCTION_MARKERS.items():
            root = repository / relative
            source = root.read_text(encoding="utf-8") if root.exists() else ""
            for marker in markers:
                if marker not in source:
                    violations.append(
                        Violation(
                            root,
                            f"Android platform-state production root must retain {marker}",
                        )
                    )
        production_sources = {
            repository / relative: (repository / relative).read_text(encoding="utf-8")
            for relative in ANDROID_PLATFORM_STATE_PRODUCTION_MARKERS
            if (repository / relative).exists()
        }
        for root, root_source in production_sources.items():
            for marker in ANDROID_PLATFORM_STATE_PRODUCTION_FORBIDDEN:
                if marker in root_source:
                    violations.append(
                        Violation(
                            root,
                            f"Android platform-state production root must not use legacy {marker}",
                        )
                    )
        source = production_root.read_text(encoding="utf-8")
        for marker in ANDROID_PLATFORM_STATE_MAIN_THREAD_IO_FORBIDDEN:
            if marker in source:
                violations.append(
                    Violation(
                        production_root,
                        "Android Activity lifecycle/control registration must not perform "
                        f"platform-state I/O through {marker}",
                    )
                )
        lifecycle_forbidden = (
            "AndroidNetpilotPlatformStateProcessRuntime.acquire",
            "snapshotAuthority(",
            ".attachment.resume(",
            ".attachment.captureCallback(",
            "permissionRegistry.stage(",
        )
        for signature in (
            "override fun onCreate",
            "override fun onResume",
            "override fun onPause",
            "override fun onDestroy",
            "override fun onActivityResult",
        ):
            body = _kotlin_function_body(source, signature)
            if body is None:
                continue
            for marker in lifecycle_forbidden:
                if marker in body:
                    violations.append(
                        Violation(
                            production_root,
                            f"Android Activity {signature} must enqueue lifecycle work, not run {marker}",
                        )
                    )
        on_create = _kotlin_function_body(source, "override fun onCreate")
        if on_create is not None:
            framework = on_create.find("vpnPermissionLifecycle.frameworkCreated(generation)")
            super_create = on_create.find("super.onCreate(savedInstanceState)")
            if framework < 0 or super_create < 0 or framework < super_create:
                violations.append(
                    Violation(
                        production_root,
                        "VPN permission bootstrap must be submitted only after super.onCreate returns",
                    )
                )
        configure = _kotlin_function_body(source, "override fun configureFlutterEngine")
        if configure is not None:
            for marker in (
                "AndroidNetpilotPlatformStateProcessRuntime.acquire",
                "NetpilotRuntime.setup(",
                "getSharedPreferences(",
            ):
                if marker in configure:
                    violations.append(
                        Violation(
                            production_root,
                            "configureFlutterEngine must register deferred/background owners, "
                            f"not run {marker}",
                        )
                    )
    return violations


def check_typed_path_probe_boundary(repository: Path) -> list[Violation]:
    """Keep OP202 on control.v1 and prevent its retired JSON side door from returning."""

    violations: list[Violation] = []
    legacy_adapter = repository / RETIRED_PATH_PROBE_LEGACY_FILE
    if legacy_adapter.exists():
        violations.append(
            Violation(
                legacy_adapter,
                "retired path probe JSON adapter must not be restored",
            )
        )

    for relative, tokens in PATH_PROBE_ANDROID_LEGACY_TOKENS.items():
        path = repository / relative
        if not path.exists():
            continue
        source = path.read_text(encoding="utf-8")
        for token in tokens:
            if token in source:
                violations.append(
                    Violation(
                        path,
                        f"path probe must not restore legacy Android token {token}",
                    )
                )

    bridge = repository / "ui/flutter/lib/bridge/netpilot_bridge.dart"
    if bridge.exists():
        body = _dart_function_body(
            bridge.read_text(encoding="utf-8"),
            "Future<PathProbeResultView> probePaths(",
        )
        if body is None or "_controlV1Client.probePaths(" not in body:
            violations.append(
                Violation(bridge, "Flutter path probe must call the typed control.v1 client")
            )
        elif any(
            token in body
            for token in ("_invokeOrMock", "jsonEncode", "pathProbeBridgeTimeout")
        ):
            violations.append(
                Violation(bridge, "Flutter path probe must not restore legacy JSON transport")
            )

    mock_dispatch = repository / "ui/flutter/lib/bridge/mock_bridge/mock_dispatch.dart"
    if mock_dispatch.exists() and re.search(
        r"method\s*==\s*['\"]probePaths['\"]",
        mock_dispatch.read_text(encoding="utf-8"),
    ):
        violations.append(
            Violation(mock_dispatch, "path probe mock must not restore legacy JSON dispatch")
        )

    client = repository / "ui/flutter/lib/bridge/control_v1_client.dart"
    if client.exists() and "OPERATION_PROBE_PATHS" not in client.read_text(encoding="utf-8"):
        violations.append(
            Violation(client, "typed control.v1 negotiation must require OP202 path probe")
        )
    return violations


def check_path_probe_owner_boundary(repository: Path) -> list[Violation]:
    """Keep cached path probes immutable and bound to their exact Host owner."""

    violations: list[Violation] = []
    required_by_file = {
        "ui/flutter/lib/diagnostics/path_probe_coordinator.dart": (
            "required PathProbeTunnelStatusProvider currentTunnelStatus",
            "final startOwner = _currentOwner(profile.id);",
            "runtimeEvidenceProvenanceMatchesOwner(",
            "_currentOwner(profile.id) != startOwner",
            "expectedOwner: startOwner",
            "currentOwner:",
        ),
        "ui/flutter/lib/diagnostics/path_probe_state.dart": (
            "required this.expectedOwner",
            "currentOwner != owner",
            "runtimeEvidenceProvenanceMatchesOwner(",
        ),
        "ui/flutter/lib/diagnostics/tunnel_action_state.dart": (
            "tunnelStatusInvalidatesPathProbeResult",
            "currentRuntimeEvidenceOwner(",
            "runtimeEvidenceProvenanceMatchesOwner(",
        ),
        "ui/flutter/lib/home/home_controller_tunnel_actions.dart": (
            "currentTunnelStatus: () => _tunnelStatus",
            "tunnelStatusInvalidatesPathProbeResult(",
            "result: _workspace.pathProbeResult",
        ),
        "ui/flutter/lib/bridge/models/diagnostic_models.dart": (
            "required List<PathProbeItemView> results,",
            "List<PathProbeItemView>.unmodifiable(results)",
        ),
        "ui/flutter/lib/diagnostics/diagnostic_export.dart": (
            "final class DiagnosticFlutterPathProbeCandidateV1",
            "DiagnosticFlutterPathProbeCandidateV1.fromResult(",
            "DiagnosticFlutterPathProbeCandidateV1? pathProbe,",
            "pathProbeResult: pathProbe?.result,",
        ),
        "ui/flutter/lib/diagnostics/diagnostic_export_action_coordinator.dart": (
            "required DiagnosticFlutterPathProbeCandidateV1? pathProbe,",
            "final currentPathProbeResultSnapshot = currentPathProbeResult();",
            "DiagnosticFlutterPathProbeCandidateV1.fromResult(",
            "pathProbe: pathProbeSnapshot,",
        ),
        "ui/flutter/lib/diagnostics/diagnostic_export_coordinator.dart": (
            "DiagnosticFlutterPathProbeCandidateV1? pathProbe,",
            "pathProbe: pathProbe,",
        ),
    }
    for relative, markers in required_by_file.items():
        path = repository / relative
        if not path.exists():
            continue
        source = path.read_text(encoding="utf-8")
        for marker in markers:
            if marker not in source:
                violations.append(
                    Violation(
                        path,
                        "path probe exact-owner invariant is missing: " + marker,
                    )
                )
    action = repository / (
        "ui/flutter/lib/diagnostics/diagnostic_export_action_coordinator.dart"
    )
    if action.exists():
        source = action.read_text(encoding="utf-8")
        candidate_freeze = source.find(
            "DiagnosticFlutterPathProbeCandidateV1.fromResult("
        )
        listener_start = source.find("applyStart(")
        if (
            candidate_freeze < 0
            or listener_start < 0
            or candidate_freeze > listener_start
        ):
            violations.append(
                Violation(
                    action,
                    "path probe candidate must freeze before export start listeners",
                )
            )
    return violations


def check_path_probe_intent_serialization_boundary(
    repository: Path,
) -> list[Violation]:
    """Serialize each manual probe across its complete workspace read-run-apply turn."""

    coordinator_path = (
        repository
        / "ui/flutter/lib/diagnostics/path_probe_action_coordinator.dart"
    )
    home_path = (
        repository / "ui/flutter/lib/home/home_controller_tunnel_actions.dart"
    )
    controller_path = repository / "ui/flutter/lib/home/home_controller.dart"
    paths = (coordinator_path, home_path, controller_path)
    missing = [path for path in paths if not path.exists()]
    if missing:
        return [
            Violation(
                path,
                "Path probe intent serialization boundary is missing",
            )
            for path in missing
        ]

    coordinator_source = coordinator_path.read_text(encoding="utf-8")
    home_source = home_path.read_text(encoding="utf-8")
    controller_source = controller_path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    action_scope = _named_brace_scope(
        coordinator_source,
        r"\bclass\s+PathProbeActionCoordinator\b",
    )
    if action_scope is None:
        violations.append(
            Violation(
                coordinator_path,
                "Path probe action coordinator is missing",
            )
        )
    else:
        normalized_scope = re.sub(r"\s+", " ", action_scope)
        if "Future<void> _serialTail = Future<void>.value()" not in (
            normalized_scope
        ):
            violations.append(
                Violation(
                    coordinator_path,
                    "Path probe serial intent tail is missing",
                )
            )
        if "const PathProbeActionCoordinator(" in normalized_scope:
            violations.append(
                Violation(
                    coordinator_path,
                    "Path probe action coordinator must own mutable "
                    "serialization state",
                )
            )

        public_body = _dart_function_body(
            action_scope,
            "Future<void> runManual({",
        )
        if public_body is None:
            violations.append(
                Violation(
                    coordinator_path,
                    "Path probe serialized entry point is missing",
                )
            )
        else:
            normalized_public = re.sub(r"\s+", " ", public_body)
            chain = normalized_public.find("final action = _serialTail.then(")
            execute = normalized_public.find(
                "_runManualOnce(",
                chain + 1,
            )
            advance = normalized_public.find(
                "_serialTail = action.then<void>(",
                execute + 1,
            )
            absorb_error = normalized_public.find(
                "onError: (Object _, StackTrace __) {}",
                advance + 1,
            )
            result = normalized_public.find("return action", absorb_error + 1)
            indexes = (chain, execute, advance, absorb_error, result)
            if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
                violations.append(
                    Violation(
                        coordinator_path,
                        "Path probe must enqueue one intent, advance the "
                        "non-poisoning tail, and return that exact action",
                    )
                )
            for forbidden in (
                "currentProfile()",
                "currentRuntimeConfig()",
                "probeUrl()",
                "_pathProbe.run(",
                "applyWorkspace(",
            ):
                if forbidden in normalized_public:
                    violations.append(
                        Violation(
                            coordinator_path,
                            "Path probe must not read, run, or apply before its "
                            f"serialized turn: {forbidden}",
                        )
                    )

        once_body = _dart_function_body(
            action_scope,
            "Future<void> _runManualOnce({",
        )
        if once_body is None:
            violations.append(
                Violation(
                    coordinator_path,
                    "Path probe serialized action body is missing",
                )
            )
        else:
            normalized_once = re.sub(r"\s+", " ", once_body)
            profile = normalized_once.find("final profile = currentProfile()")
            no_profile = normalized_once.find(
                "if (profile == null)",
                profile + 1,
            )
            operation = normalized_once.find(
                "await _runOperation(",
                no_profile + 1,
            )
            plan = normalized_once.find(
                "final plan = _pathProbe.manualRequestPlan(",
                operation + 1,
            )
            runtime = normalized_once.find(
                "runtimeConfig: currentRuntimeConfig()",
                plan + 1,
            )
            url = normalized_once.find(
                "probeUrl: probeUrl()",
                runtime + 1,
            )
            active_before = normalized_once.find(
                "if (!isActive())",
                url + 1,
            )
            run_key = normalized_once.find(
                "applyRunKey(",
                active_before + 1,
            )
            submit = normalized_once.find(
                "final update = await _pathProbe.run(",
                run_key + 1,
            )
            active_after = normalized_once.find(
                "if (!isActive())",
                submit + 1,
            )
            apply = normalized_once.find(
                "applyWorkspace(_pathProbe.apply(update))",
                active_after + 1,
            )
            indexes = (
                profile,
                no_profile,
                operation,
                plan,
                runtime,
                url,
                active_before,
                run_key,
                submit,
                active_after,
                apply,
            )
            if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
                violations.append(
                    Violation(
                        coordinator_path,
                        "Path probe serialized turn must read the latest "
                        "workspace, run the probe, and apply it in order",
                    )
                )

    wire_body = _dart_function_body(
        home_source,
        "void _wireTunnelCoordinators()",
    )
    if wire_body is None:
        violations.append(
            Violation(
                home_path,
                "Home path probe coordinator wiring is missing",
            )
        )
    else:
        normalized_wire = re.sub(r"\s+", " ", wire_body)
        create_probe = normalized_wire.find(
            "final pathProbe = PathProbeCoordinator("
        )
        create_action = normalized_wire.find(
            "_pathProbeAction = PathProbeActionCoordinator(",
            create_probe + 1,
        )
        action_share = normalized_wire.find(
            "pathProbe: pathProbe",
            create_action + 1,
        )
        create_startup = normalized_wire.find(
            "_startupSelfTestAction = StartupSelfTestActionCoordinator(",
            action_share + 1,
        )
        startup_share = normalized_wire.find(
            "pathProbe: pathProbe",
            create_startup + 1,
        )
        indexes = (
            create_probe,
            create_action,
            action_share,
            create_startup,
            startup_share,
        )
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    home_path,
                    "Home must retain the manual action owner and share its "
                    "path probe with startup self-test",
                )
            )

    home_body = _dart_function_body(
        home_source,
        "Future<void> probePaths()",
    )
    if home_body is None:
        violations.append(
            Violation(home_path, "Home manual path probe entry point is missing")
        )
    else:
        normalized_home = re.sub(r"\s+", " ", home_body)
        for marker in (
            "return _pathProbeAction.runManual(",
            "currentProfile: () => _workspace.profile",
            "currentRuntimeConfig: () => _workspace.runtimeConfig",
            "probeUrl: () => probeUrlController.text",
            "isActive: () => isActive",
            "applyWorkspace: (workspace) => "
            "_commit(() => _workspace = workspace)",
        ):
            if marker not in normalized_home:
                violations.append(
                    Violation(
                        home_path,
                        "Home path probe serialization wiring is missing: "
                        f"{marker}",
                    )
                )

    normalized_controller = re.sub(r"\s+", " ", controller_source)
    if (
        "late final PathProbeActionCoordinator _pathProbeAction"
        not in normalized_controller
    ):
        violations.append(
            Violation(
                controller_path,
                "Home must retain one path probe intent serialization owner",
            )
        )

    return violations


def check_runtime_mutation_workspace_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Keep committed runtime hydration from crossing workspace owners."""

    workspace_path = (
        repository / "ui/flutter/lib/profile/profile_workspace_state.dart"
    )
    state_path = repository / "ui/flutter/lib/rules/runtime_mutation_state.dart"
    coordinator_path = (
        repository / "ui/flutter/lib/rules/runtime_mutation_coordinator.dart"
    )
    action_path = (
        repository
        / "ui/flutter/lib/rules/runtime_mutation_action_coordinator.dart"
    )
    home_path = (
        repository / "ui/flutter/lib/home/home_controller_runtime_actions.dart"
    )
    paths = (
        workspace_path,
        state_path,
        coordinator_path,
        action_path,
        home_path,
    )
    missing = [path for path in paths if not path.exists()]
    if missing:
        return [
            Violation(
                path,
                "Runtime mutation workspace owner boundary is missing",
            )
            for path in missing
        ]

    workspace_source = workspace_path.read_text(encoding="utf-8")
    state_source = state_path.read_text(encoding="utf-8")
    coordinator_source = coordinator_path.read_text(encoding="utf-8")
    action_source = action_path.read_text(encoding="utf-8")
    home_source = home_path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    update_body = _dart_function_body(
        workspace_source,
        "ProfileWorkspaceSnapshot updateRuntimeConfig(",
    )
    if update_body is None:
        violations.append(
            Violation(
                workspace_path,
                "Runtime workspace update entry point is missing",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", update_body)
        incoming_guard = normalized.find(
            "incomingProfileId != activeProfileId"
        )
        current_guard = normalized.find(
            "currentProfileId != incomingProfileId",
            incoming_guard + 1,
        )
        publish = normalized.find(
            "runtimeConfig: runtimeConfig",
            current_guard + 1,
        )
        indexes = (incoming_guard, current_guard, publish)
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    workspace_path,
                    "Runtime config must reject cross-profile snapshots before "
                    "publishing them",
                )
            )

    normalized_state = re.sub(r"\s+", " ", state_source)
    for marker in (
        "required this.hydratedConfig",
        "final RuntimeConfigView hydratedConfig",
        "hydratedConfig: config",
    ):
        if marker not in normalized_state:
            violations.append(
                Violation(
                    state_path,
                    "Runtime mutation hydrated snapshot identity is missing: "
                    f"{marker}",
                )
            )

    factory_body = _dart_function_body(
        state_source,
        "factory RuntimeConfigMutationSaveUpdate.fromHydratedConfig({",
    )
    if factory_body is None:
        violations.append(
            Violation(
                state_path,
                "Runtime mutation hydrated update factory is missing",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", factory_body)
        verify = normalized.find(
            "runtimeMutationHydrationCoversWorkspace("
        )
        publish = normalized.find(
            "current.updateRuntimeConfig(config)",
            verify + 1,
        )
        if verify < 0 or publish < 0 or verify > publish:
            violations.append(
                Violation(
                    state_path,
                    "Runtime mutation hydrated update factory must validate "
                    "workspace coverage before publication",
                )
            )

    coverage_body = _dart_function_body(
        state_source,
        "bool runtimeMutationHydrationCoversWorkspace({",
    )
    if coverage_body is None:
        violations.append(
            Violation(
                state_path,
                "Runtime mutation workspace coverage predicate is missing",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", coverage_body)
        for marker in (
            "config.profileId != profileId",
            "catalog.activeProfileId != profileId",
            "!config.stateVersion.covers(catalog.stateVersion)",
            "currentRuntimeConfig.profileId != profileId",
            "!config.stateVersion.covers(currentRuntimeConfig.stateVersion)",
        ):
            if marker not in normalized:
                violations.append(
                    Violation(
                        state_path,
                        "Runtime mutation workspace coverage invariant is "
                        f"missing: {marker}",
                    )
                )

    rebase_body = _dart_function_body(
        state_source,
        "RuntimeConfigMutationSaveUpdate? rebaseOnto(",
    )
    if rebase_body is None:
        violations.append(
            Violation(
                state_path,
                "Runtime mutation apply-time workspace rebase is missing",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", rebase_body)
        verify = normalized.find(
            "runtimeMutationHydrationCoversWorkspace("
        )
        discard = normalized.find("return null", verify + 1)
        rebase = normalized.find(
            "current.updateRuntimeConfig(hydratedConfig)",
            discard + 1,
        )
        indexes = (verify, discard, rebase)
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    state_path,
                    "Runtime mutation must revalidate before rebasing onto the "
                    "latest workspace",
                )
            )

    save_body = _dart_function_body(
        coordinator_source,
        "Future<RuntimeConfigMutationSaveUpdate?> save({",
    )
    if save_body is None:
        violations.append(
            Violation(
                coordinator_path,
                "Runtime mutation nullable hydration entry point is missing",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", save_body)
        current = normalized.find("final current = _current()")
        verify = normalized.find(
            "runtimeMutationHydrationCoversWorkspace(",
            current + 1,
        )
        complete = normalized.find(
            "_recovery.complete(intent)",
            verify + 1,
        )
        discard = normalized.find("return null", complete + 1)
        publish = normalized.find(
            "RuntimeConfigMutationSaveUpdate.fromHydratedConfig(",
            discard + 1,
        )
        indexes = (current, verify, complete, discard, publish)
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    coordinator_path,
                    "Runtime mutation hydration must revalidate, settle stale "
                    "recovery, and only then publish an update",
                )
            )

    action_body = _dart_function_body(
        action_source,
        "Future<void> save({",
    )
    if action_body is None:
        violations.append(
            Violation(
                action_path,
                "Runtime mutation UI action entry point is missing",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", action_body)
        normalized_action_source = re.sub(r"\s+", " ", action_source)
        if (
            "required RuntimeMutationWorkspaceProvider currentWorkspace"
            not in normalized_action_source
        ):
            violations.append(
                Violation(
                    action_path,
                    "Runtime mutation action must read the apply-time workspace",
                )
            )
        action = normalized.find("final update = await action(")
        active = normalized.find("!isActive()", action + 1)
        rebase = normalized.find(
            "final rebased = update.rebaseOnto(currentWorkspace())",
            active + 1,
        )
        stale = normalized.find("if (rebased == null)", rebase + 1)
        settle_stale = normalized.find(
            "update.completeHydration()",
            stale + 1,
        )
        discard = normalized.find("return", settle_stale + 1)
        apply = normalized.find("applyUpdate(", discard + 1)
        settle_applied = normalized.find(
            "rebased.completeHydration()",
            apply + 1,
        )
        indexes = (
            action,
            active,
            rebase,
            stale,
            settle_stale,
            discard,
            apply,
            settle_applied,
        )
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    action_path,
                    "Runtime mutation action must rebase at apply time, settle "
                    "discarded hydration, and complete applied hydration only "
                    "after UI publication",
                )
            )

    home_body = _dart_function_body(
        home_source,
        "Future<void> _saveRuntimeConfigChange(",
    )
    if home_body is None:
        violations.append(
            Violation(
                home_path,
                "Home runtime mutation action wiring is missing",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", home_body)
        current = normalized.find("currentWorkspace: () => _workspace")
        apply = normalized.find(
            "_workspace = update.workspace",
            current + 1,
        )
        if current < 0 or apply < 0 or current > apply:
            violations.append(
                Violation(
                    home_path,
                    "Home must supply the latest workspace before applying the "
                    "rebased runtime mutation update",
                )
            )

    return violations


def check_runtime_mutation_operation_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Keep an old runtime mutation notice from replacing newer operation UI."""

    state_path = repository / "ui/flutter/lib/rules/runtime_mutation_state.dart"
    action_path = (
        repository
        / "ui/flutter/lib/rules/runtime_mutation_action_coordinator.dart"
    )
    home_path = (
        repository / "ui/flutter/lib/home/home_controller_runtime_actions.dart"
    )
    paths = (state_path, action_path, home_path)
    missing = [path for path in paths if not path.exists()]
    if missing:
        return [
            Violation(
                path,
                "Runtime mutation operation owner boundary is missing",
            )
            for path in missing
        ]

    state_source = state_path.read_text(encoding="utf-8")
    action_source = action_path.read_text(encoding="utf-8")
    home_source = home_path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    preserve_body = _dart_function_body(
        state_source,
        "RuntimeConfigMutationSaveUpdate "
        "runtimeMutationPreserveOperationUpdate({",
    )
    if preserve_body is None:
        violations.append(
            Violation(
                state_path,
                "Runtime mutation stale-operation authority projection is "
                "missing",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", preserve_body)
        markers = (
            "final uiUpdate = result.uiUpdate",
            "return RuntimeConfigMutationSaveUpdate(",
            "workspace: result.workspace",
            "hydratedConfig: result.hydratedConfig",
            "uiUpdate: RuntimeMutationUiUpdate(",
            "reloadAttempted: uiUpdate.reloadAttempted",
            "notice: null",
            "tunnelAction: uiUpdate.tunnelAction",
            "committedVersion: result.committedVersion",
            "completeHydration: result.completeHydration",
        )
        indexes: list[int] = []
        offset = 0
        for marker in markers:
            index = normalized.find(marker, offset)
            indexes.append(index)
            if index >= 0:
                offset = index + len(marker)
        if min(indexes) < 0:
            violations.append(
                Violation(
                    state_path,
                    "Runtime mutation stale results must keep workspace, "
                    "tunnel authority, commit, and hydration while stripping "
                    "the old notice",
                )
            )

    normalized_action_source = re.sub(r"\s+", " ", action_source)
    if (
        "required RuntimeMutationOperationProvider currentOperation"
        not in normalized_action_source
    ):
        violations.append(
            Violation(
                action_path,
                "Runtime mutation action must receive the current operation "
                "owner",
            )
        )
    action_body = _dart_function_body(action_source, "Future<void> save({")
    if action_body is None:
        violations.append(
            Violation(
                action_path,
                "Runtime mutation operation owner entry point is missing",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", action_body)
        capture = normalized.find(
            "final operationOwner = currentOperation()"
        )
        action = normalized.find("final update = await action(", capture + 1)
        rebase = normalized.find(
            "final rebased = update.rebaseOnto(currentWorkspace())",
            action + 1,
        )
        owns = normalized.find(
            "final ownsOperation = identical(",
            rebase + 1,
        )
        current = normalized.find("currentOperation()", owns + 1)
        owner = normalized.find("operationOwner", current + 1)
        apply = normalized.find("applyUpdate(", owner + 1)
        owned_result = normalized.find(
            "ownsOperation ? rebased",
            apply + 1,
        )
        stale_result = normalized.find(
            "runtimeMutationPreserveOperationUpdate(result: rebased)",
            owned_result + 1,
        )
        settle = normalized.find(
            "rebased.completeHydration()",
            stale_result + 1,
        )
        dismiss_fence = normalized.find(
            "if (ownsOperation && rebased.shouldDismissNotice)",
            settle + 1,
        )
        dismiss = normalized.find(
            "scheduleNoticeDismiss()",
            dismiss_fence + 1,
        )
        indexes = (
            capture,
            action,
            rebase,
            owns,
            current,
            owner,
            apply,
            owned_result,
            stale_result,
            settle,
            dismiss_fence,
            dismiss,
        )
        if min(indexes) < 0:
            violations.append(
                Violation(
                    action_path,
                    "Runtime mutation must capture and revalidate its exact "
                    "operation owner, apply authority-only stale results, "
                    "settle hydration after publication, and suppress old "
                    "notice timers",
                )
            )

    home_body = _dart_function_body(
        home_source,
        "Future<void> _saveRuntimeConfigChange(",
    )
    if home_body is None:
        violations.append(
            Violation(
                home_path,
                "Home runtime mutation operation owner wiring is missing",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", home_body)
        markers = (
            "currentOperation: () => _operation",
            "_workspace = update.workspace",
            "_applyRuntimeMutationUiUpdate(update.uiUpdate)",
            "scheduleNoticeDismiss: _scheduleNoticeDismiss",
        )
        indexes = []
        offset = 0
        for marker in markers:
            index = normalized.find(marker, offset)
            indexes.append(index)
            if index >= 0:
                offset = index + len(marker)
        if min(indexes) < 0:
            violations.append(
                Violation(
                    home_path,
                    "Home must provide the exact operation owner and apply "
                    "the sanitized runtime mutation update",
                )
            )

    return violations


def check_runtime_mutation_commit_operation_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Keep commit authority while fencing its notice to the calling action."""

    relative_paths = {
        "coordinator": (
            "ui/flutter/lib/rules/runtime_mutation_coordinator.dart"
        ),
        "command": (
            "ui/flutter/lib/rules/runtime_rule_command_coordinator.dart"
        ),
        "action": (
            "ui/flutter/lib/rules/runtime_mutation_action_coordinator.dart"
        ),
        "rule_action": (
            "ui/flutter/lib/rules/runtime_rule_action_coordinator.dart"
        ),
        "home_runtime": (
            "ui/flutter/lib/home/home_controller_runtime_actions.dart"
        ),
        "home_tunnel": (
            "ui/flutter/lib/home/home_controller_tunnel_actions.dart"
        ),
    }
    paths = {
        name: repository / relative
        for name, relative in relative_paths.items()
    }
    missing = [path for path in paths.values() if not path.exists()]
    if missing:
        return [
            Violation(
                path,
                "Runtime mutation commit operation owner boundary is missing",
            )
            for path in missing
        ]

    sources = {
        name: path.read_text(encoding="utf-8")
        for name, path in paths.items()
    }
    violations: list[Violation] = []

    coordinator_source = sources["coordinator"]
    coordinator_path = paths["coordinator"]
    normalized_coordinator = re.sub(r"\s+", " ", coordinator_source)
    if "_onCommitted" in coordinator_source:
        violations.append(
            Violation(
                coordinator_path,
                "Runtime mutation commit observers must be request-scoped, "
                "not coordinator-scoped",
            )
        )
    coordinator_save = _dart_function_body(
        coordinator_source,
        "Future<RuntimeConfigMutationSaveUpdate?> save({",
    )
    if (
        "RuntimeMutationCommitObserver? onCommitted"
        not in normalized_coordinator
        or coordinator_save is None
    ):
        violations.append(
            Violation(
                coordinator_path,
                "Runtime mutation save must accept a request-scoped commit "
                "observer",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", coordinator_save)
        committed = normalized.find(
            "_recovery.mutationCommitted(intent, commit)"
        )
        observed = normalized.find(
            "onCommitted?.call(commit)",
            committed + 1,
        )
        hydrate = normalized.find(
            "_hydrateRuntimeConfig(commit.profileId)",
            observed + 1,
        )
        indexes = (committed, observed, hydrate)
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    coordinator_path,
                    "Runtime mutation must publish its compact commit to the "
                    "request observer before post-commit hydration",
                )
            )

    command_source = sources["command"]
    command_path = paths["command"]
    normalized_command = re.sub(r"\s+", " ", command_source)
    command_signatures = (
        "updatePolicy(",
        "upsertRule(",
        "deleteRule(",
        "clearAllDecisionCache({",
        "clearDecisionCacheEntry(",
        "restoreDecisionCache(",
        "clearRuntimeDiagnostics({",
    )
    for signature in command_signatures:
        body = _dart_function_body(command_source, signature)
        if body is None:
            violations.append(
                Violation(
                    command_path,
                    "Runtime rule command commit observer entry point is "
                    f"missing: {signature}",
                )
            )
            continue
        normalized = re.sub(r"\s+", " ", body)
        if (
            "RuntimeMutationCommitObserver? onCommitted"
            not in normalized_command
            or "onCommitted: onCommitted" not in normalized
        ):
            violations.append(
                Violation(
                    command_path,
                    "Every runtime rule command must forward its request "
                    f"commit observer: {signature}",
                )
            )
    with_profile = _dart_function_body(command_source, "_withProfile({")
    if with_profile is None:
        violations.append(
            Violation(
                command_path,
                "Runtime rule command profile binder is missing",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", with_profile)
        save = normalized.find("_runtimeMutation.save(")
        observer = normalized.find("onCommitted: onCommitted", save + 1)
        if save < 0 or observer < 0:
            violations.append(
                Violation(
                    command_path,
                    "Runtime rule command profile binder must pass the "
                    "request observer into the mutation coordinator",
                )
            )

    action_source = sources["action"]
    action_path = paths["action"]
    normalized_action_source = re.sub(r"\s+", " ", action_source)
    action_body = _dart_function_body(action_source, "Future<void> save({")
    if (
        re.search(
            r"Function\(\s*RuntimeMutationCommitObserver\s+onCommitted\s*,?\s*\)",
            action_source,
        )
        is None
        or "required RuntimeMutationCommitApplier applyCommit"
        not in normalized_action_source
        or action_body is None
    ):
        violations.append(
            Violation(
                action_path,
                "Runtime mutation action must own the request commit observer "
                "and authority applier",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", action_body)
        capture = normalized.find(
            "final operationOwner = currentOperation()"
        )
        action = normalized.find(
            "final update = await action((commit)",
            capture + 1,
        )
        active = normalized.find("if (!isActive())", action + 1)
        apply = normalized.find("applyCommit(", active + 1)
        commit = normalized.find("commit", apply + 1)
        owns = normalized.find(
            "ownsOperation: identical(currentOperation(), operationOwner)",
            commit + 1,
        )
        indexes = (capture, action, active, apply, commit, owns)
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    action_path,
                    "Runtime mutation commit publication must revalidate the "
                    "exact action operation owner while retaining authority",
                )
            )

    rule_action_source = sources["rule_action"]
    rule_action_path = paths["rule_action"]
    # Check each saver/command interface instead of counting seven textual
    # occurrences: the reviewed-draft route wraps the observer for cleanup.
    command_routes = {
        "updatePolicy", "upsertRule", "deleteRule", "clearAllDecisionCache",
        "clearDecisionCacheEntry", "restoreDecisionCache", "clearRuntimeDiagnostics",
    }
    found_routes: set[str] = set()
    for saver in source_call_scopes(rule_action_source, "saveMutation"):
        command_calls = re.findall(
            r"\bcommands\s*\.\s*(\w+)\s*\(", _mask_kotlin_non_code(saver)
        )
        forwarded = bool(command_calls)
        for command in command_calls:
            found_routes.add(command)
            for scope in source_call_scopes(saver, command):
                observer = source_named_argument_tokens(scope).get("onCommitted", ())
                direct = observer == ("onCommitted",)
                wrapped = (
                    len(observer) > 4
                    and observer[0] == "("
                    and observer[2:4] == (")", "{")
                    and source_contains_tokens(
                        " ".join(observer[4:]), f"onCommitted({observer[1]})"
                    )
                )
                forwarded = forwarded and (direct or wrapped)
        if not forwarded:
            violations.append(Violation(
                rule_action_path,
                "Every runtime rule action route must forward its "
                "request-scoped commit observer",
            ))
    if not command_routes.issubset(found_routes):
        violations.append(Violation(
            rule_action_path,
            "Runtime rule commit observer routes are missing: "
            + ", ".join(sorted(command_routes - found_routes)),
        ))

    home_runtime_source = sources["home_runtime"]
    home_runtime_path = paths["home_runtime"]
    home_save = _dart_function_body(
        home_runtime_source,
        "Future<void> _saveRuntimeConfigChange(",
    )
    if home_save is None:
        violations.append(
            Violation(
                home_runtime_path,
                "Home runtime mutation commit owner wiring is missing",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", home_save)
        current = normalized.find("currentOperation: () => _operation")
        apply = normalized.find(
            "applyCommit: _recordRuntimeCommit",
            current + 1,
        )
        if current < 0 or apply < 0:
            violations.append(
                Violation(
                    home_runtime_path,
                    "Home must bind runtime commits to the operation captured "
                    "by the action coordinator",
                )
            )

    home_tunnel_source = sources["home_tunnel"]
    home_tunnel_path = paths["home_tunnel"]
    normalized_home_tunnel = re.sub(r"\s+", " ", home_tunnel_source)
    record = _dart_function_body(
        home_tunnel_source,
        "void _recordRuntimeCommit(",
    )
    if (
        "required bool ownsOperation"
        not in normalized_home_tunnel
        or record is None
    ):
        violations.append(
            Violation(
                home_tunnel_path,
                "Home runtime commit recorder must receive exact operation "
                "ownership",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", record)
        commit_scope = normalized.find("_commit(()")
        tracker = normalized.find(
            "_runtimeApplyTracker.committed(commit.stateVersion)",
            commit_scope + 1,
        )
        presentation = normalized.find(
            "_runtimeApplyPresentation = runtimeApplyPresentation(",
            tracker + 1,
        )
        fence = normalized.find("if (ownsOperation)", presentation + 1)
        notice = normalized.find(
            "UiMessageKind.runtimeApplyCommitted",
            fence + 1,
        )
        poll = normalized.find(
            "_startStatusPolling(",
            notice + 1,
        )
        indexes = (
            commit_scope,
            tracker,
            presentation,
            fence,
            notice,
            poll,
        )
        notice_body = _dart_function_body(record, "if (ownsOperation)")
        notice_normalized = (
            re.sub(r"\s+", " ", notice_body)
            if notice_body is not None
            else ""
        )
        if (
            min(indexes) < 0
            or tuple(sorted(indexes)) != indexes
            or "UiMessageKind.runtimeApplyCommitted"
            not in notice_normalized
            or "_runtimeApplyTracker.committed" in notice_normalized
            or "_runtimeApplyPresentation" in notice_normalized
            or "_startStatusPolling" in notice_normalized
        ):
            violations.append(
                Violation(
                    home_tunnel_path,
                    "Runtime commit tracking and polling must remain "
                    "unconditional while only the commit notice is fenced by "
                    "the exact operation owner",
                )
            )

    return violations


def check_runtime_apply_operation_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Fence runtime-apply banners without dropping Host apply authority."""

    relative_paths = {
        "home": "ui/flutter/lib/home/home_controller.dart",
        "profile": (
            "ui/flutter/lib/home/home_controller_profile_actions.dart"
        ),
        "runtime": (
            "ui/flutter/lib/home/home_controller_runtime_actions.dart"
        ),
        "tunnel": (
            "ui/flutter/lib/home/home_controller_tunnel_actions.dart"
        ),
    }
    paths = {
        name: repository / relative
        for name, relative in relative_paths.items()
    }
    missing = [path for path in paths.values() if not path.exists()]
    if missing:
        return [
            Violation(
                path,
                "Runtime apply operation owner boundary is missing",
            )
            for path in missing
        ]

    sources = {
        name: path.read_text(encoding="utf-8")
        for name, path in paths.items()
    }
    violations: list[Violation] = []

    home_source = sources["home"]
    home_path = paths["home"]
    normalized_home = re.sub(r"\s+", " ", home_source)
    owner_markers = (
        "UiOperationState? _runtimeApplyOperationOwner",
        "bool get _ownsRuntimeApplyOperation => identical(",
        "_runtimeApplyOperationOwner, _operation",
    )
    if any(marker not in normalized_home for marker in owner_markers):
        violations.append(
            Violation(
                home_path,
                "Home must retain one exact runtime apply operation owner",
            )
        )

    # Only the setter and the three owner-aware helpers below may use
    # the shared writer. Include controller parts to catch direct bypasses.
    for path in home_path.parent.glob("home_controller*.dart"):
        code = _mask_kotlin_non_code(path.read_text(encoding="utf-8"))
        writes = re.findall(r"\b_operationCoordinator\s*\.\s*replaceState\b", code)
        calls = re.findall(r"\b_replaceOperation\b", code)
        # Count the writer declaration as well as the four validated calls.
        expected = (1, 5) if path == home_path else (0, 0)
        if (len(writes), len(calls)) != expected:
            violations.append(
                Violation(
                    path,
                    "Home operation writes must stay within the shared "
                    "writer and runtime apply owner boundaries",
                )
            )

    setter = _dart_function_body(
        home_source,
        "set _operation(UiOperationState value)",
    )
    if setter is None:
        violations.append(
            Violation(home_path, "Home operation setter is missing")
        )
    else:
        normalized = re.sub(r"\s+", " ", setter)
        identity = normalized.find(
            "if (!identical(_operationCoordinator.state, value))"
        )
        release = normalized.find(
            "_runtimeApplyOperationOwner = null",
            identity + 1,
        )
        replace = normalized.find(
            "_replaceOperation(value)",
            release + 1,
        )
        indexes = (identity, release, replace)
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    home_path,
                    "A changed shared operation must invalidate the runtime "
                    "apply owner while an identical no-op write preserves it",
                )
            )

    claim = _dart_function_body(
        home_source,
        "void _claimRuntimeApplyOperation(",
    )
    replace_owned = _dart_function_body(
        home_source,
        "bool _replaceRuntimeApplyOwnedOperation(",
    )
    preserve = _dart_function_body(
        home_source,
        "void _replaceOperationPreservingRuntimeApplyOwner(",
    )
    if claim is None or replace_owned is None or preserve is None:
        violations.append(
            Violation(
                home_path,
                "Runtime apply owner claim, guarded replacement, and "
                "operation-preserving helpers are required",
            )
        )
    else:
        normalized_claim = re.sub(r"\s+", " ", claim)
        claim_replace = normalized_claim.find(
            "_replaceOperation(value)"
        )
        claim_owner = normalized_claim.find(
            "_runtimeApplyOperationOwner = _operation",
            claim_replace + 1,
        )
        normalized_replace = re.sub(r"\s+", " ", replace_owned)
        owner_check = normalized_replace.find(
            "if (!_ownsRuntimeApplyOperation)"
        )
        stale_release = normalized_replace.find(
            "_runtimeApplyOperationOwner = null",
            owner_check + 1,
        )
        stale_return = normalized_replace.find(
            "return false",
            stale_release + 1,
        )
        owner_replace = normalized_replace.find(
            "_replaceOperation(value)",
            stale_return + 1,
        )
        owner_transfer = normalized_replace.find(
            "_runtimeApplyOperationOwner = retainOwner ? _operation : null",
            owner_replace + 1,
        )
        normalized_preserve = re.sub(r"\s+", " ", preserve)
        preserve_capture = normalized_preserve.find(
            "final preserveOwner = _ownsRuntimeApplyOperation"
        )
        preserve_replace = normalized_preserve.find(
            "_replaceOperation(value)",
            preserve_capture + 1,
        )
        preserve_transfer = normalized_preserve.find(
            "_runtimeApplyOperationOwner = preserveOwner ? _operation : null",
            preserve_replace + 1,
        )
        indexes = (
            claim_replace,
            claim_owner,
            owner_check,
            stale_release,
            stale_return,
            owner_replace,
            owner_transfer,
            preserve_capture,
            preserve_replace,
            preserve_transfer,
        )
        if min(indexes) < 0:
            violations.append(
                Violation(
                    home_path,
                    "Runtime apply messages must claim, revalidate, transfer, "
                    "or release their exact operation owner",
                )
            )

    run_operation = _dart_function_body(
        home_source,
        "Future<void> runOperation(",
    )
    if run_operation is None:
        violations.append(
            Violation(home_path, "Home operation runner is missing")
        )
    else:
        normalized = re.sub(r"\s+", " ", run_operation)
        begin = normalized.find(
            "_operation = _operation.begin(busyPhase: busyPhase)"
        )
        error = normalized.find(
            "_operation = _operation.showBridgeError(error)",
            begin + 1,
        )
        complete = normalized.find(
            "_replaceOperationPreservingRuntimeApplyOwner( "
            "_operation.complete()",
            error + 1,
        )
        indexes = (begin, error, complete)
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    home_path,
                    "New operations and their errors must invalidate the "
                    "runtime apply owner while owner completion transfers it",
                )
            )
    dispose = _dart_function_body(home_source, "void dispose()")
    if (
        dispose is None
        or "_runtimeApplyOperationOwner = null"
        not in re.sub(r"\s+", " ", dispose)
    ):
        violations.append(
            Violation(
                home_path,
                "Home dispose must release the runtime apply owner",
            )
        )

    profile_source = sources["profile"]
    profile_path = paths["profile"]
    if (
        "_operationCoordinator.showBridgeError" in profile_source
        or profile_source.count(
            "_operation = _operation.showBridgeError(error)"
        )
        < 2
    ):
        violations.append(
            Violation(
                profile_path,
                "Profile hydration errors must replace the shared operation "
                "through the owner-invalidating setter",
            )
        )

    runtime_source = sources["runtime"]
    runtime_path = paths["runtime"]
    runtime_apply = _dart_function_body(
        runtime_source,
        "void _applyRuntimeMutationUiUpdate(",
    )
    if runtime_apply is None:
        violations.append(
            Violation(
                runtime_path,
                "Runtime mutation UI applier is missing",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", runtime_apply)
        notice = normalized.find("final notice = update.notice")
        next_operation = normalized.find(
            "final next = _operation.showNotice(notice)",
            notice + 1,
        )
        committed = normalized.find(
            "notice.kind == UiMessageKind.runtimeApplyCommitted",
            next_operation + 1,
        )
        claim_owner = normalized.find(
            "_claimRuntimeApplyOperation(next)",
            committed + 1,
        )
        fallback = normalized.find(
            "_operation = next",
            claim_owner + 1,
        )
        indexes = (
            notice,
            next_operation,
            committed,
            claim_owner,
            fallback,
        )
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    runtime_path,
                    "Only an exact runtime mutation committed notice may "
                    "claim the runtime apply operation owner",
                )
            )

    tunnel_source = sources["tunnel"]
    tunnel_path = paths["tunnel"]
    record = _dart_function_body(
        tunnel_source,
        "void _recordRuntimeCommit(",
    )
    observe = _dart_function_body(
        tunnel_source,
        "void _observeRuntimeApply(",
    )
    if record is None or observe is None:
        violations.append(
            Violation(
                tunnel_path,
                "Runtime commit recorder and apply observer are required",
            )
        )
    else:
        normalized_record = re.sub(r"\s+", " ", record)
        release = normalized_record.find(
            "_releaseRuntimeApplyOperationOwner()"
        )
        tracker = normalized_record.find(
            "_runtimeApplyTracker.committed(commit.stateVersion)",
            release + 1,
        )
        fence = normalized_record.find(
            "if (ownsOperation)",
            tracker + 1,
        )
        claim_owner = normalized_record.find(
            "_claimRuntimeApplyOperation(",
            fence + 1,
        )
        poll = normalized_record.find(
            "_startStatusPolling(",
            claim_owner + 1,
        )
        record_indexes = (
            release,
            tracker,
            fence,
            claim_owner,
            poll,
        )

        normalized_observe = re.sub(r"\s+", " ", observe)
        observe_tracker = normalized_observe.find("final next = _runtimeApplyTracker.observe(")
        presentation = normalized_observe.find(
            "_runtimeApplyPresentation = next",
            observe_tracker + 1,
        )
        polling = normalized_observe.find(
            "if (next.shouldPoll)",
            presentation + 1,
        )
        changed = normalized_observe.find(
            "if (next.state == previous.state",
            polling + 1,
        )
        switch_state = normalized_observe.find(
            "switch (next.state)",
            changed + 1,
        )
        observe_indexes = (
            observe_tracker,
            presentation,
            polling,
            changed,
            switch_state,
        )
        # The four observe transitions are distinct from the independent
        # committed notice in _recordRuntimeCommit. Count and bind each case.
        masked_observe = _mask_kotlin_non_code(observe)
        cases = list(re.finditer(r"\bcase\s+RuntimeApplyPresentationState\.(\w+)\s*:", masked_observe))
        expected_cases = ("idle", "committed", "pending", "notRequired", "applied", "failed")
        case_owned = tuple(match[1] for match in cases) == expected_cases
        for index, match in enumerate(cases):
            state = match[1]
            branch = masked_observe[match.end():cases[index + 1].start() if index + 1 < len(cases) else len(masked_observe)]
            if state in ("idle", "committed"):
                case_owned &= branch.strip() == ("" if state == "idle" else "return;")
                continue
            kind = {"pending": "Pending", "notRequired": "NotRequired", "applied": "Applied", "failed": "Failed"}.get(state)
            if kind is None:
                case_owned = False
                continue
            case_owned &= branch.count("_replaceRuntimeApplyOwnedOperation(") == 1
            replace = re.search(r"_replaceRuntimeApplyOwnedOperation\s*\(", branch)
            opening = replace.end() - 1 if replace else -1
            end = _kotlin_balanced_end(branch, opening, "(", ")") if replace else None
            arguments = "" if end is None else branch[opening + 1:end]
            message = r"UiMessage\(UiMessageKind\.runtimeApplyFailed,\s*next\.error\)" if state == "failed" else r"const\s+UiMessage\(UiMessageKind\.runtimeApply" + kind + r"\)"
            publication = "showError" if state == "failed" else "showNotice"
            case_owned &= re.fullmatch(
                r"\s*_operation\." + publication + r"\(\s*" + message + r",?\s*\),\s*retainOwner:\s*"
                + ("true" if state == "pending" else "false") + r",?\s*", arguments,
            ) is not None
            case_owned &= len(re.findall(r"\.\s*(?:showNotice|showError)\s*\(", branch)) == 1
            if state in ("notRequired", "applied"):
                case_owned &= re.match(
                    r"\s*if\s*\(!_ownsRuntimeApplyOperation\)\s*\{\s*_releaseRuntimeApplyOperationOwner\(\);\s*return;\s*\}\s*_replaceRuntimeApplyOwnedOperation\(", branch,
                ) is not None
        tracking_prefix = masked_observe[:cases[0].start()] if cases else masked_observe
        tracking_wired = re.match(
            r"\s*final\s+previous\s*=\s*_runtimeApplyPresentation;\s*"
            r"final\s+next\s*=\s*_runtimeApplyTracker\.observe\(\s*status\.lifecycle\.artifactApply,\s*"
            r"status:\s*status,\s*readCommitOwner:\s*readCommitOwner,?\s*\);\s*"
            r"_runtimeApplyPresentation\s*=\s*next;\s*if\s*\(next\.shouldPoll\)", tracking_prefix,
        ) is not None and not re.search(r"\b_ownsRuntimeApplyOperation\b|\b_runtimeApplyOperationOwner\b", tracking_prefix)
        apply_state = _dart_function_body(tunnel_source, "void _applyTunnelActionState(")
        apply_state_masked = "" if apply_state is None else _mask_kotlin_non_code(apply_state)
        applied_read = re.search(r"_observeRuntimeApply\(\s*update\.status,\s*readCommitOwner:\s*runtimeApplyReadOwner,?\s*\)", apply_state_masked)
        tracking_wired &= applied_read is not None and not re.search(
            r"\b_ownsRuntimeApplyOperation\b|\b_runtimeApplyOperationOwner\b", apply_state_masked[:applied_read.start()] if applied_read else "",
        )
        if (
            min(record_indexes) < 0
            or tuple(sorted(record_indexes)) != record_indexes
            or min(observe_indexes) < 0
            or tuple(sorted(observe_indexes)) != observe_indexes
            or normalized_observe.count(
                "_replaceRuntimeApplyOwnedOperation("
            )
            != 4
            or normalized_observe.count("retainOwner: true") != 1
            or normalized_observe.count("retainOwner: false") != 3
            or normalized_observe.count("_runtimeApplyTracker.observe(") != 1
            or "_claimRuntimeApplyOperation(" in normalized_observe
            or not case_owned
            or not tracking_wired
            or "_operation = _operation.showNotice" in normalized_observe
            or "_operation = _operation.showError" in normalized_observe
        ):
            violations.append(
                Violation(
                    tunnel_path,
                    "Host apply tracking and polling must remain "
                    "unconditional with the exact status read commit owner while all four banner transitions require "
                    "the exact local runtime apply operation owner and notRequired/applied release stale owners",
                )
            )

    return violations


def check_runtime_config_snapshot_immutability(
    repository: Path,
) -> list[Violation]:
    """Keep one RuntimeConfigView recursively immutable after validation."""

    path = repository / "ui/flutter/lib/bridge/models/runtime_models.dart"
    if not path.exists():
        return []
    source = path.read_text(encoding="utf-8")
    required_by_class = {
        "RuntimeConfigView": (
            "availablePaths = List<PathRefView>.unmodifiable(availablePaths)",
            "ruleOverlays = List<RuleOverlayView>.unmodifiable(ruleOverlays)",
            "decisionCache = List<DecisionCacheView>.unmodifiable(decisionCache)",
            "observations = List<RuntimeObservationView>.unmodifiable(observations)",
            "metricSamples = List<MetricSampleView>.unmodifiable(metricSamples)",
            "changeHistory = List<RuntimeChangeView>.unmodifiable(changeHistory)",
        ),
        "RuntimePolicyView": (
            "candidatePaths = List<PathRefView>.unmodifiable(candidatePaths)",
        ),
        "RuleOverlayView": (
            "candidatePaths = List<PathRefView>.unmodifiable(candidatePaths)",
        ),
        "RuntimeObservationView": (
            "chain = List<String>.unmodifiable(chain)",
        ),
        "RuntimeChangeView": (
            "previousMetricSamples = "
            "List<MetricSampleView>.unmodifiable(previousMetricSamples)",
        ),
    }
    violations: list[Violation] = []
    for class_name, markers in required_by_class.items():
        scope = _named_brace_scope(
            source,
            rf"\bclass\s+{re.escape(class_name)}\b",
        )
        if scope is None:
            violations.append(
                Violation(
                    path,
                    f"runtime snapshot model is missing: {class_name}",
                )
            )
            continue
        normalized_scope = re.sub(r"\s+", " ", scope)
        for marker in markers:
            if marker not in normalized_scope:
                violations.append(
                    Violation(
                        path,
                        "runtime snapshot immutability invariant is missing: "
                        f"{class_name}: {marker}",
                    )
                )
    return violations


def check_host_diagnostics_snapshot_immutability(
    repository: Path,
) -> list[Violation]:
    """Keep one recursively immutable Host diagnostics snapshot model owner."""

    model_path = (
        repository
        / "ui/flutter/lib/bridge/models/host_diagnostics_models.dart"
    )
    violations: list[Violation] = []
    if model_path.exists():
        source = model_path.read_text(encoding="utf-8")
        required_by_class = {
            "AndroidDeviceDiagnosticsView": (
                "supportedAbis = List<String>.unmodifiable(supportedAbis)",
            ),
            "AndroidVpnExactRouteDiagnosticsView": (
                "dnsServers = List<String>.unmodifiable(dnsServers)",
            ),
            "AndroidVpnDataPlaneDiagnosticsView": (
                "publishedSystemDnsServers = "
                "List<String>.unmodifiable(publishedSystemDnsServers)",
            ),
            "AndroidHostDiagnosticsView": (
                "recentApplicationExits = "
                "List<AndroidApplicationExitInfoView>.unmodifiable("
                "recentApplicationExits)",
            ),
            "HostDiagnosticsView": (
                "collectionIssues = "
                "List<HostDiagnosticCollectionIssueView>.unmodifiable("
                "collectionIssues)",
            ),
        }
        for class_name, markers in required_by_class.items():
            scope = _named_brace_scope(
                source,
                rf"\bclass\s+{re.escape(class_name)}\b",
            )
            if scope is None:
                violations.append(
                    Violation(
                        model_path,
                        f"Host diagnostics snapshot model is missing: {class_name}",
                    )
                )
                continue
            normalized_scope = re.sub(r"\s+", " ", scope)
            normalized_scope = re.sub(r"\(\s+", "(", normalized_scope)
            normalized_scope = re.sub(r",\s*\)", ")", normalized_scope)
            for marker in markers:
                if marker not in normalized_scope:
                    violations.append(
                        Violation(
                            model_path,
                            "Host diagnostics snapshot immutability invariant "
                            f"is missing: {class_name}: {marker}",
                        )
                    )

    adapter_path = (
        repository / "ui/flutter/lib/bridge/control_v1_adapters.dart"
    )
    if adapter_path.exists():
        normalized_adapter = re.sub(
            r"\s+",
            " ",
            adapter_path.read_text(encoding="utf-8"),
        )
        for marker in (
            "collectionIssues: diagnostics.collectionIssues.map(",
            "supportedAbis: android.device.supportedAbis",
            "recentApplicationExits: android.recentApplicationExits.map(",
            "publishedSystemDnsServers: value.publishedSystemDnsServers",
            "dnsServers: value.dnsServers",
        ):
            if marker not in normalized_adapter:
                violations.append(
                    Violation(
                        adapter_path,
                        "Host diagnostics adapter must delegate snapshot "
                        f"ownership to the model: {marker}",
                    )
                )
    return violations


def check_host_diagnostics_result_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Keep each point-in-time Host diagnostics result on its latest owner."""

    coordinator_path = (
        repository
        / "ui/flutter/lib/diagnostics/host_diagnostics_sync_coordinator.dart"
    )
    controller_path = repository / "ui/flutter/lib/home/home_controller.dart"
    home_path = (
        repository / "ui/flutter/lib/home/home_controller_tunnel_actions.dart"
    )
    paths = (coordinator_path, controller_path, home_path)
    missing = [path for path in paths if not path.exists()]
    if missing:
        return [
            Violation(
                path,
                "Host diagnostics result owner boundary is missing",
            )
            for path in missing
        ]

    coordinator_source = coordinator_path.read_text(encoding="utf-8")
    controller_source = controller_path.read_text(encoding="utf-8")
    home_source = home_path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    coordinator_scope = _named_brace_scope(
        coordinator_source,
        r"\bclass\s+HostDiagnosticsSyncCoordinator\b",
    )
    if coordinator_scope is None:
        violations.append(
            Violation(
                coordinator_path,
                "Host diagnostics result owner coordinator is missing",
            )
        )
    else:
        normalized_scope = re.sub(r"\s+", " ", coordinator_scope)
        if "int _generation = 0" not in normalized_scope:
            violations.append(
                Violation(
                    coordinator_path,
                    "Host diagnostics result generation is missing",
                )
            )
        if (
            "HostDiagnosticsView? diagnostics"
            not in re.sub(r"\s+", " ", coordinator_source)
        ):
            violations.append(
                Violation(
                    coordinator_path,
                    "Host diagnostics snapshot publication must represent "
                    "explicit unavailability",
                )
            )

        sync_body = _dart_function_body(coordinator_scope, "Future<void> sync({")
        if sync_body is None:
            violations.append(
                Violation(
                    coordinator_path,
                    "Host diagnostics result owner entry point is missing",
                )
            )
        else:
            normalized_sync = re.sub(r"\s+", " ", sync_body)
            markers = (
                "final generation = ++_generation",
                "diagnostics = await loadDiagnostics()",
                "catch (_)",
                "if (_accepts(generation, isActive))",
                "applySnapshot(null)",
                "return",
                "if (_accepts(generation, isActive))",
                "applySnapshot(diagnostics)",
            )
            indexes: list[int] = []
            offset = 0
            for marker in markers:
                found = normalized_sync.find(marker, offset)
                indexes.append(found)
                if found >= 0:
                    offset = found + len(marker)
            try_scope = _named_brace_scope(sync_body, r"\btry\b")
            catch_scope = _named_brace_scope(sync_body, r"\bcatch\s*\(_\)")
            if (
                min(indexes) < 0
                or tuple(sorted(indexes)) != tuple(indexes)
                or normalized_sync.count(
                    "_accepts(generation, isActive)"
                )
                != 2
                or normalized_sync.count("applySnapshot(null)") != 1
                or normalized_sync.count("applySnapshot(diagnostics)") != 1
                or try_scope is None
                or "diagnostics = await loadDiagnostics()"
                not in re.sub(r"\s+", " ", try_scope)
                or "applySnapshot(" in try_scope
                or catch_scope is None
                or "applySnapshot(null)"
                not in re.sub(r"\s+", " ", catch_scope)
                or "applySnapshot(diagnostics)" in catch_scope
            ):
                violations.append(
                    Violation(
                        coordinator_path,
                        "Host diagnostics must invalidate older requests "
                        "before I/O, publish latest read failures as "
                        "unavailable, and fence both outcomes to the latest "
                        "active owner",
                    )
                )

        if (
            "bool _accepts(int generation, bool Function() isActive) "
            "=> isActive() && generation == _generation;"
            not in normalized_scope
        ):
            violations.append(
                Violation(
                    coordinator_path,
                    "Host diagnostics result acceptance must require the "
                    "latest active request",
                )
            )

    normalized_controller = re.sub(r"\s+", " ", controller_source)
    if (
        "final _hostDiagnosticsSync = HostDiagnosticsSyncCoordinator()"
        not in normalized_controller
    ):
        violations.append(
            Violation(
                controller_path,
                "Home must retain one Host diagnostics result owner",
            )
        )

    sync_home_body = _dart_function_body(
        home_source,
        "Future<void> syncHostDiagnostics()",
    )
    normalized_home_sync = (
        "" if sync_home_body is None else re.sub(r"\s+", " ", sync_home_body)
    )
    home_markers = (
        "return _hostDiagnosticsSync.sync(",
        "loadDiagnostics: _bridge.hostDiagnostics",
        "isActive: () => isActive",
        "applySnapshot: (diagnostics)",
        "_hostDiagnostics = diagnostics",
    )
    offset = 0
    home_ordered = sync_home_body is not None
    for marker in home_markers:
        found = normalized_home_sync.find(marker, offset)
        if found < 0:
            home_ordered = False
            break
        offset = found + len(marker)
    if not home_ordered:
        violations.append(
            Violation(
                home_path,
                "Home Host diagnostics refresh must delegate loading, "
                "liveness, and nullable publication to its retained owner",
            )
        )

    combined_home = controller_source + "\n" + home_source
    normalized_combined_home = re.sub(r"\s+", " ", combined_home)
    if (
        "_hostDiagnosticsRequestGeneration" in combined_home
        or "await _bridge.hostDiagnostics()" in normalized_combined_home
        or "await _bridge.hostDiagnostics(" in normalized_combined_home
    ):
        violations.append(
            Violation(
                home_path,
                "Home must not recreate the retired direct Host diagnostics "
                "request owner",
            )
        )

    return violations


def check_control_plane_value_snapshot_immutability(
    repository: Path,
) -> list[Violation]:
    """Keep mutable control-plane collections owned by their value models."""

    required_by_file = {
        "ui/flutter/lib/bridge/control_v1_errors.dart": {
            "NetPilotControlV1Exception": {
                "fieldViolations = const {}": 1,
                "fieldViolations = "
                "Map<String, String>.unmodifiable(fieldViolations)": 1,
            },
            "NetPilotMutationRecoveryPage": {
                "mutations = "
                "List<NetPilotMutationStatus>.unmodifiable(mutations)": 1,
            },
        },
        "ui/flutter/lib/bridge/control_v1_host_commands.dart": {
            "HostCommandTerminalErrorView": {
                "fieldViolations = "
                "Map<String, String>.unmodifiable(fieldViolations)": 1,
            },
            "HostCommandRecoveryPage": {
                "commands = "
                "List<HostCommandReceiptView>.unmodifiable(commands)": 1,
            },
        },
        "ui/flutter/lib/bridge/host_command_recovery_coordinator.dart": {
            "HostCommandRecoverySnapshot": {
                "commands = "
                "List<HostCommandReceiptView>.unmodifiable(commands)": 1,
            },
        },
        "ui/flutter/lib/bridge/host_control_coordinator.dart": {
            "HostControlAuthority": {
                "nonterminalPublicCommands = "
                "List<HostCommandReceiptView>.unmodifiable("
                "nonterminalPublicCommands)": 1,
            },
        },
        "ui/flutter/lib/bridge/models/runtime_models.dart": {
            "RuleOverlayDraft": {
                "candidatePaths = "
                "List<PathRefView>.unmodifiable(candidatePaths)": 1,
            },
            "CompileResultView": {
                "warnings = List<String>.unmodifiable(warnings)": 1,
                "runtimeRulesApplied = "
                "List<CompiledRuntimeRuleView>.unmodifiable("
                "runtimeRulesApplied)": 1,
            },
        },
        "ui/flutter/lib/bridge/models/tunnel_models.dart": {
            "TunnelFailureView": {
                "fieldViolations = const {}": 2,
                "metadata = const {}": 2,
                "fieldViolations = "
                "Map<String, String>.unmodifiable(fieldViolations)": 2,
                "metadata = Map<String, String>.unmodifiable(metadata)": 2,
            },
            "TunnelRuntimeView": {
                "events = const []": 1,
                "events = "
                "List<TunnelRuntimeEventView>.unmodifiable(events)": 1,
            },
        },
    }
    violations: list[Violation] = []
    for relative, class_requirements in required_by_file.items():
        path = repository / relative
        if not path.exists():
            continue
        source = path.read_text(encoding="utf-8")
        for class_name, marker_counts in class_requirements.items():
            scope = _named_brace_scope(
                source,
                rf"\bclass\s+{re.escape(class_name)}\b",
            )
            if scope is None:
                violations.append(
                    Violation(
                        path,
                        f"control-plane value model is missing: {class_name}",
                    )
                )
                continue
            normalized_scope = re.sub(r"\s+", " ", scope)
            normalized_scope = re.sub(r"\(\s+", "(", normalized_scope)
            normalized_scope = re.sub(r",\s*\)", ")", normalized_scope)
            for marker, minimum_count in marker_counts.items():
                if normalized_scope.count(marker) < minimum_count:
                    violations.append(
                        Violation(
                            path,
                            "control-plane value snapshot invariant is "
                            f"missing: {class_name}: {marker}",
                        )
                    )

    delegated_by_file = {
        "ui/flutter/lib/bridge/control_v1_adapters.dart": (
            "warnings: warningList",
            "runtimeRulesApplied: rules",
            "return TunnelRuntimeView.withEvents(",
            "events: runtime.events.map(_tunnelRuntimeEvent)",
            "return TunnelFailureView.remoteWithDetails(",
            "fieldViolations: violations",
            "metadata: error.metadata",
        ),
        "ui/flutter/lib/bridge/control_v1_client.dart": (
            "commands: commands",
            "mutations: listed.mutations.map(_mutationStatus)",
            "fieldViolations: fields",
        ),
        "ui/flutter/lib/bridge/host_command_recovery_coordinator.dart": (
            "commands: commands",
        ),
        "ui/flutter/lib/bridge/mock_control_v1_client.dart": (
            "fieldViolations: fields",
        ),
    }
    for relative, markers in delegated_by_file.items():
        path = repository / relative
        if not path.exists():
            continue
        normalized_source = re.sub(
            r"\s+",
            " ",
            path.read_text(encoding="utf-8"),
        )
        for marker in markers:
            if marker not in normalized_source:
                violations.append(
                    Violation(
                        path,
                        "control-plane adapter must delegate snapshot "
                        f"ownership to the value model: {marker}",
                    )
                )
    return violations


def check_tunnel_status_effect_snapshot_immutability(
    repository: Path,
) -> list[Violation]:
    """Keep startup watchdog policy immutable across reducer/effect boundaries."""

    path = repository / "ui/flutter/lib/diagnostics/tunnel_lifecycle.dart"
    if not path.exists():
        return []
    source = path.read_text(encoding="utf-8")
    scope = _named_brace_scope(
        source,
        r"\bclass\s+TunnelStatusEffect\b",
    )
    if scope is None:
        return [
            Violation(
                path,
                "Tunnel status effect snapshot model is missing",
            )
        ]

    normalized_scope = re.sub(r"\s+", " ", scope)
    normalized_scope = re.sub(r"\(\s+", "(", normalized_scope)
    normalized_scope = re.sub(r",\s*\)", ")", normalized_scope)
    violations: list[Violation] = []
    for marker in (
        "const TunnelStatusEffect._({",
        "TunnelStatusEffect.poll({",
        "Set<TunnelStartupTimeoutKind>.unmodifiable(startupTimeoutKinds)",
        "const TunnelStatusEffect.settled()",
        "startupTimeoutKinds: const {}",
    ):
        if marker not in normalized_scope:
            violations.append(
                Violation(
                    path,
                    "Tunnel status effect snapshot immutability invariant "
                    f"is missing: {marker}",
                )
            )

    if re.search(r"\bTunnelStatusEffect\s*\(\s*\{", scope):
        violations.append(
            Violation(
                path,
                "Tunnel status effect must not expose an unsafe primary "
                "constructor",
            )
        )
    if re.search(r"\bconst\s+TunnelStatusEffect\.poll\s*\(", scope):
        violations.append(
            Violation(
                path,
                "Tunnel polling effect must copy its startup timeout policy",
            )
        )
    return violations


def check_profile_import_preview_snapshot_immutability(
    repository: Path,
) -> list[Violation]:
    """Keep duplicate-match previews stable across async user confirmation."""

    path = repository / "ui/flutter/lib/profile/profile_import_coordinator.dart"
    if not path.exists():
        return []
    source = path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    result_scope = _named_brace_scope(
        source,
        r"\bclass\s+ProfileImportPreviewResult\b",
    )
    if result_scope is None:
        violations.append(
            Violation(
                path,
                "Profile import preview snapshot model is missing",
            )
        )
    else:
        normalized_result = re.sub(r"\s+", " ", result_scope)
        normalized_result = re.sub(r"\(\s+", "(", normalized_result)
        normalized_result = re.sub(r",\s*\)", ")", normalized_result)
        for marker in (
            "required Iterable<ProfileSummaryView> exactContentMatches",
            "List<ProfileSummaryView>.unmodifiable(exactContentMatches)",
        ):
            if marker not in normalized_result:
                violations.append(
                    Violation(
                        path,
                        "Profile import preview snapshot immutability "
                        f"invariant is missing: {marker}",
                    )
                )
        if re.search(
            r"\bconst\s+ProfileImportPreviewResult\s*\(",
            result_scope,
        ):
            violations.append(
                Violation(
                    path,
                    "Profile import preview result must copy duplicate matches",
                )
            )

    coordinator_scope = _named_brace_scope(
        source,
        r"\bclass\s+ProfileImportCoordinator\b",
    )
    if coordinator_scope is None:
        violations.append(
            Violation(
                path,
                "Profile import coordinator is missing",
            )
        )
    else:
        normalized_coordinator = re.sub(r"\s+", " ", coordinator_scope)
        if (
            "exactContentMatches: exactContentProfileMatches("
            not in normalized_coordinator
        ):
            violations.append(
                Violation(
                    path,
                    "Profile import coordinator must delegate duplicate-match "
                    "snapshot ownership to the result model",
                )
            )
    return violations


def check_profile_import_preview_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Revalidate the exact preview catalog after async import confirmation."""

    coordinator_path = (
        repository / "ui/flutter/lib/profile/profile_import_coordinator.dart"
    )
    action_path = (
        repository
        / "ui/flutter/lib/profile/profile_import_action_coordinator.dart"
    )
    if not coordinator_path.exists() or not action_path.exists():
        return []

    coordinator_source = coordinator_path.read_text(encoding="utf-8")
    action_source = action_path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    owner_scope = _named_brace_scope(
        coordinator_source,
        r"\bclass\s+ProfileImportCatalogOwner\b",
    )
    if owner_scope is None:
        violations.append(
            Violation(
                coordinator_path,
                "Profile import preview catalog owner is missing",
            )
        )
    else:
        normalized_owner = re.sub(r"\s+", " ", owner_scope)
        for marker in (
            "stateVersion: catalog.stateVersion",
            "activeProfileId: catalog.activeProfileId",
            "catalog.stateVersion == stateVersion",
            "catalog.activeProfileId == activeProfileId",
        ):
            if marker not in normalized_owner:
                violations.append(
                    Violation(
                        coordinator_path,
                        "Profile import preview catalog owner invariant is "
                        f"missing: {marker}",
                    )
                )

    normalized_coordinator = re.sub(r"\s+", " ", coordinator_source)
    for marker in (
        "required this.catalogOwner",
        "catalogOwner: ProfileImportCatalogOwner.capture(profileList)",
        "final current = await _listProfiles()",
        "return owner.matches(current)",
    ):
        if marker not in normalized_coordinator:
            violations.append(
                Violation(
                    coordinator_path,
                    "Profile import preview owner revalidation is missing: "
                    f"{marker}",
                )
            )

    action_scope = _named_brace_scope(
        action_source,
        r"\bclass\s+ProfileImportActionCoordinator\b",
    )
    if action_scope is None:
        violations.append(
            Violation(
                action_path,
                "Profile import action coordinator is missing",
            )
        )
    else:
        normalized_action = re.sub(r"\s+", " ", action_scope)
        confirm_index = normalized_action.find(
            "final decision = await confirmPreview(parsed)"
        )
        existing_decision_index = normalized_action.find(
            "if (decision is ProfileImportUseExistingDecision)"
        )
        exact_target_index = normalized_action.find("if (matches.length != 1)")
        revalidation_marker = "await _profileImport.catalogOwnerIsCurrent("
        existing_revalidate_index = normalized_action.find(revalidation_marker)
        use_existing_index = normalized_action.find(
            "await useExistingProfile(matches.single)"
        )
        save_decision_index = normalized_action.find(
            "if (decision is! ProfileImportSaveDecision)"
        )
        copy_conflict_index = normalized_action.find(
            "profileImportCopyNameConflicts("
        )
        confirmed_request_index = normalized_action.find("decision: decision")
        save_revalidate_index = normalized_action.find(
            revalidation_marker,
            existing_revalidate_index + 1,
        )
        save_index = normalized_action.find(
            "await saveProfileContent(saveRequest)"
        )
        if (
            min(
                confirm_index,
                existing_decision_index,
                exact_target_index,
                existing_revalidate_index,
                use_existing_index,
                save_decision_index,
                copy_conflict_index,
                confirmed_request_index,
                save_revalidate_index,
                save_index,
            )
            < 0
            or not confirm_index
            < existing_decision_index
            < exact_target_index
            < existing_revalidate_index
            < use_existing_index
            < save_decision_index
            < copy_conflict_index
            < confirmed_request_index
            < save_revalidate_index
            < save_index
        ):
            violations.append(
                Violation(
                    action_path,
                    "Profile import must confirm one decision, bind exact "
                    "existing/copy targets, revalidate fresh catalog owner, "
                    "and only then select or save",
                )
            )
    return violations


def check_profile_import_action_single_flight_boundary(
    repository: Path,
) -> list[Violation]:
    """Keep every profile import UI interaction behind one exact active owner."""

    action_path = (
        repository
        / "ui/flutter/lib/profile/profile_import_action_coordinator.dart"
    )
    home_path = (
        repository / "ui/flutter/lib/home/home_controller_profile_actions.dart"
    )
    setup_card_path = repository / "ui/flutter/lib/control/control_widgets.dart"
    page_paths = {
        "RulesPage": repository / "ui/flutter/lib/rules/rules_page.dart",
        "DiagnosticsPage": (
            repository / "ui/flutter/lib/diagnostics/diagnostics_page.dart"
        ),
    }
    paths = (action_path, home_path, setup_card_path, *page_paths.values())
    missing = [path for path in paths if not path.exists()]
    if missing:
        return [
            Violation(path, "Profile import single-flight boundary is missing")
            for path in missing
        ]

    violations: list[Violation] = []
    action_source = action_path.read_text(encoding="utf-8")
    normalized_action_source = re.sub(r"\s+", " ", action_source)
    for marker in (
        "typedef ProfileImportActionStarter = void Function()",
        "typedef ProfileImportActionSettler = Future<void> Function()",
    ):
        if marker not in normalized_action_source:
            violations.append(
                Violation(
                    action_path,
                    "Profile import whole-interaction callback is missing "
                    f"{marker}",
                )
            )

    action_scope = _named_brace_scope(
        action_source,
        r"\bclass\s+ProfileImportActionCoordinator\b",
    )
    if action_scope is None:
        violations.append(
            Violation(
                action_path,
                "Profile import action coordinator is missing",
            )
        )
    else:
        normalized_action = re.sub(r"\s+", " ", action_scope)
        for marker in (
            "Future<void>? _activeAction",
            "final active = _activeAction",
            "if (active != null)",
            "return active",
            "final tracked = completion.future",
            "_activeAction = tracked",
            "Future<void>.sync(action)",
            "completion.completeError(error, stackTrace)",
        ):
            if marker not in normalized_action:
                violations.append(
                    Violation(
                        action_path,
                        "Profile import single-flight owner is missing "
                        f"{marker}",
                    )
                )
        if normalized_action.count("return _runExclusive(") < 2:
            violations.append(
                Violation(
                    action_path,
                    "Profile import inline and picked entry points must share "
                    "one active owner",
                )
            )
        if (
            normalized_action.count("identical(_activeAction, tracked)") < 2
            or normalized_action.count("_activeAction = null") < 2
        ):
            violations.append(
                Violation(
                    action_path,
                    "Profile import success and failure must release only their exact owner",
                )
            )
        reservation = normalized_action.find("_activeAction = tracked")
        dispatch = normalized_action.find("Future<void>.sync(action)")
        if reservation < 0 or dispatch < 0 or reservation >= dispatch:
            violations.append(
                Violation(
                    action_path,
                    "Profile import owner must be reserved before callbacks can reenter",
                )
            )

        for method_name, once_method in (
            ("importInline", "_importInlineOnce"),
            ("pickFile", "_pickFileOnce"),
        ):
            method_parts = _dart_named_block_function_parts(
                action_scope,
                rf"\bFuture\s*<\s*void\s*>\s+{method_name}\s*\(",
            )
            if method_parts is None:
                violations.append(
                    Violation(
                        action_path,
                        f"Profile import {method_name} entry is missing",
                    )
                )
                continue
            method_header, method_body = method_parts
            normalized_header = re.sub(r"\s+", " ", method_header)
            normalized_body = re.sub(r"\s+", " ", method_body)
            for marker in (
                "required ProfileImportActionStarter startAction",
                "required ProfileImportActionSettler settleAction",
            ):
                if marker not in normalized_header:
                    violations.append(
                        Violation(
                            action_path,
                            f"Profile import {method_name} whole-interaction "
                            f"owner is missing {marker}",
                        )
                    )
            exclusive_index = normalized_body.find("return _runExclusive(")
            started_action_index = normalized_body.find(
                "_runStartedAction(",
                exclusive_index + 1,
            )
            start_owner_index = normalized_body.find(
                "startAction: startAction",
                started_action_index + 1,
            )
            settle_owner_index = normalized_body.find(
                "settleAction: settleAction",
                start_owner_index + 1,
            )
            dispatch_index = normalized_body.find(
                f"action: () => {once_method}(",
                settle_owner_index + 1,
            )
            if (
                min(
                    exclusive_index,
                    started_action_index,
                    start_owner_index,
                    settle_owner_index,
                    dispatch_index,
                )
                < 0
                or not (
                    exclusive_index
                    < started_action_index
                    < start_owner_index
                    < settle_owner_index
                    < dispatch_index
                )
            ):
                violations.append(
                    Violation(
                        action_path,
                        f"Profile import {method_name} must delegate start, "
                        "dispatch, and settle to the shared finally owner",
                    )
                )

        started_body = _dart_function_body(
            action_scope,
            "Future<void> _runStartedAction({",
        )
        if started_body is None:
            violations.append(
                Violation(
                    action_path,
                    "Profile import started-action settlement owner is missing",
                )
            )
        else:
            normalized_started = re.sub(r"\s+", " ", started_body)
            try_index = normalized_started.find("try {")
            start_index = normalized_started.find(
                "startAction()",
                try_index + 1,
            )
            dispatch_index = normalized_started.find(
                "await action()",
                start_index + 1,
            )
            finally_index = normalized_started.find(
                "finally",
                dispatch_index + 1,
            )
            settle_index = normalized_started.find(
                "await settleAction()",
                finally_index + 1,
            )
            indexes = (
                try_index,
                start_index,
                dispatch_index,
                finally_index,
                settle_index,
            )
            if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
                violations.append(
                    Violation(
                        action_path,
                        "Profile import must settle every attempted start in "
                        "finally while preserving the original action failure",
                    )
                )

    home_source = home_path.read_text(encoding="utf-8")
    for method_name, coordinator_method, owner_factory in (
        ("importProfile", "importInline", "inline"),
        ("pickProfileFile", "pickFile", "picked"),
    ):
        method_parts = _dart_named_block_function_parts(
            home_source,
            rf"\bFuture\s*<\s*void\s*>\s+{method_name}\s*\(",
        )
        if method_parts is None:
            violations.append(
                Violation(
                    home_path,
                    f"Profile import Home {method_name} entry is missing",
                )
            )
            continue
        method_header, method_body = method_parts
        normalized_header = re.sub(r"\s+", " ", method_header)
        normalized_body = re.sub(r"\s+", " ", method_body)
        if re.search(r"\)\s*async\b", normalized_header):
            violations.append(
                Violation(
                    home_path,
                    f"Profile import Home {method_name} must return the exact "
                    "coordinator owner instead of an async wrapper",
                )
            )
        coordinator_return = (
            f"return _profileImportAction.{coordinator_method}("
        )
        if coordinator_return not in normalized_body:
            violations.append(
                Violation(
                    home_path,
                    f"Profile import Home {method_name} must return the exact "
                    "coordinator owner",
                )
            )
        start_scope = _named_brace_scope(
            method_body,
            r"\bstartAction\s*:\s*\(\)\s*",
        )
        normalized_start = (
            "" if start_scope is None else re.sub(r"\s+", " ", start_scope)
        )
        for marker in (
            "_beginProfileAction()",
            f"ProfileImportEditorOwner.{owner_factory}(",
        ):
            if marker not in normalized_start:
                violations.append(
                    Violation(
                        home_path,
                        f"Profile import Home {method_name} start owner is "
                        f"missing {marker}",
                    )
                )
        if normalized_body.count("_beginProfileAction()") != 1:
            violations.append(
                Violation(
                    home_path,
                    f"Profile import Home {method_name} must begin only inside "
                    "the winning coordinator action",
                )
            )
        if (
            "settleAction: _recoverInvalidatedProfileHydration"
            not in normalized_body
        ):
            violations.append(
                Violation(
                    home_path,
                    f"Profile import Home {method_name} must settle invalidated "
                    "hydration inside the winning coordinator action",
                )
            )

    control_source = setup_card_path.read_text(encoding="utf-8")
    setup_scope = _named_brace_scope(
        control_source,
        r"\bclass\s+SetupCard\b",
    )
    if setup_scope is None:
        violations.append(
            Violation(
                setup_card_path,
                "Profile setup card is missing",
            )
        )
    else:
        normalized_setup = re.sub(r"\s+", " ", setup_scope)
        for marker in (
            "required this.busy",
            "final bool busy",
            "onPressed: busy ? null : onPickFile",
        ):
            if marker not in normalized_setup:
                violations.append(
                    Violation(
                        setup_card_path,
                        "Profile setup busy fence is missing " + marker,
                    )
                )

    for class_name, path in page_paths.items():
        source = path.read_text(encoding="utf-8")
        page_scope = _named_brace_scope(
            source,
            rf"\bclass\s+{class_name}\b",
        )
        normalized_page = (
            "" if page_scope is None else re.sub(r"\s+", " ", page_scope)
        )
        if not re.search(r"\bSetupCard\s*\(\s*busy:\s*busy\b", normalized_page):
            violations.append(
                Violation(
                    path,
                    f"{class_name} must forward its busy owner to profile setup",
                )
            )
    return violations


def check_profile_compile_action_result_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Keep compiled preview results on the latest exact action owner."""

    action_path = (
        repository
        / "ui/flutter/lib/profile/profile_compile_action_coordinator.dart"
    )
    if not action_path.exists():
        return []

    source = action_path.read_text(encoding="utf-8")
    violations: list[Violation] = []
    owner_scope = _named_brace_scope(
        source,
        r"\bclass\s+_ProfileCompileActionOwner\b",
    )
    if owner_scope is None:
        violations.append(
            Violation(action_path, "Profile compile action owner is missing")
        )
    else:
        normalized_owner = re.sub(r"\s+", " ", owner_scope)
        for marker in (
            "const _ProfileCompileActionOwner(this.snapshot)",
            "final ProfileCompileDraftSnapshot snapshot",
        ):
            if marker not in normalized_owner:
                violations.append(
                    Violation(
                        action_path,
                        "Profile compile action owner invariant is missing "
                        f"{marker}",
                    )
                )

    action_scope = _named_brace_scope(
        source,
        r"\bclass\s+ProfileCompileActionCoordinator\b",
    )
    if action_scope is None:
        violations.append(
            Violation(
                action_path,
                "Profile compile action coordinator is missing",
            )
        )
        return violations

    normalized_action = re.sub(r"\s+", " ", action_scope)
    for marker in (
        "_ProfileCompileActionOwner? _activePreview",
        "final owner = _ProfileCompileActionOwner(snapshot)",
        "_activePreview = owner",
        "Error.throwWithStackTrace(error, stackTrace)",
        "applyPreview(preview, snapshot)",
        "_activePreview = null",
        "isCurrent(owner.snapshot)",
    ):
        if marker not in normalized_action:
            violations.append(
                Violation(
                    action_path,
                    "Profile compile action result owner is missing "
                    f"{marker}",
                )
            )
    if normalized_action.count("_ownsPreview(owner, isCurrent)") < 3:
        violations.append(
            Violation(
                action_path,
                "Profile compile preview must revalidate its owner before "
                "dispatch, failure publication, and result publication",
            )
        )
    if normalized_action.count("identical(_activePreview, owner)") < 2:
        violations.append(
            Violation(
                action_path,
                "Profile compile preview must validate and release only its "
                "exact action owner",
            )
        )

    reservation = normalized_action.find("_activePreview = owner")
    dispatch = normalized_action.find("await _previewDraft(snapshot)")
    result_fence = normalized_action.rfind(
        "if (!_ownsPreview(owner, isCurrent))"
    )
    apply_result = normalized_action.find("applyPreview(preview, snapshot)")
    if (
        min(reservation, dispatch, result_fence, apply_result) < 0
        or not reservation < dispatch < result_fence < apply_result
    ):
        violations.append(
            Violation(
                action_path,
                "Profile compile action must reserve, await, revalidate, and "
                "only then publish its preview",
            )
        )
    return violations


def check_profile_import_editor_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Preserve later editor ownership after a committed profile import."""

    action_path = (
        repository
        / "ui/flutter/lib/profile/profile_import_action_coordinator.dart"
    )
    state_path = repository / "ui/flutter/lib/profile/profile_action_state.dart"
    home_path = (
        repository
        / "ui/flutter/lib/home/home_controller_profile_actions.dart"
    )
    paths = (action_path, state_path, home_path)
    missing = [path for path in paths if not path.exists()]
    if missing:
        return [
            Violation(path, "Profile import editor owner boundary is missing")
            for path in missing
        ]

    action_source = action_path.read_text(encoding="utf-8")
    state_source = state_path.read_text(encoding="utf-8")
    home_source = home_path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    owner_scope = _named_brace_scope(
        action_source,
        r"\bclass\s+ProfileImportEditorOwner\b",
    )
    if owner_scope is None:
        violations.append(
            Violation(action_path, "Profile import editor owner model is missing")
        )
    else:
        normalized_owner = re.sub(r"\s+", " ", owner_scope)
        for marker in (
            "inlineDraftContentSha256: "
            "profileEditorContentSha256(editorContent)",
            "inlineDraftContentSha256: null",
            "editor.contentSha256 != actualContentSha256",
            "requestIsInline != (inlineDraftContentSha256 != null)",
            "profileEditorContentSha256(inlineContent)",
            "contentLease!.descriptor.contentSha256",
            "utf8.encode(inlineContent).length",
            "contentLease!.descriptor.contentSizeBytes",
            "expectedContentSha256 != inlineDraftContentSha256",
            "!identical(workspace.profile, savedProfile)",
            "savedProfile.sourceName != request.sourceName",
            "savedProfile.contentSha256 != expectedContentSha256",
            "savedProfile.contentSizeBytes != expectedContentSizeBytes",
            "workspace.catalogActiveProfileId != savedProfile.id",
            "workspace.editorBinding?.profileId != savedProfile.id",
            "workspace.catalogStateVersion != savedStateVersion",
            "update.nextTabIndex != request.nextTabIndex",
            "hydratedEditorContent == null",
            "profileEditorContentSha256(hydratedEditorContent) "
            "== expectedContentSha256",
            "currentProfileActionGeneration == profileActionGeneration",
            "profileEditorContentSha256(currentEditorContent) "
            "== editorContentSha256",
            "workspace: workspace.detachEditorBinding()",
            "nextTabIndex: update.nextTabIndex",
        ):
            if marker not in normalized_owner:
                violations.append(
                    Violation(
                        action_path,
                        "Profile import editor owner invariant is missing: "
                        f"{marker}",
                    )
                )

    presentation_scope = _named_brace_scope(
        action_source,
        r"\bclass\s+ProfileImportPresentationOwner\b",
    )
    if presentation_scope is None:
        violations.append(
            Violation(
                action_path,
                "Profile import presentation owner model is missing",
            )
        )
    else:
        normalized_presentation = re.sub(r"\s+", " ", presentation_scope)
        for marker in (
            "final UiOperationState operation",
            "final int tabIndex",
            "identical(currentOperation, operation)",
            "currentTabIndex == tabIndex",
        ):
            if marker not in normalized_presentation:
                violations.append(
                    Violation(
                        action_path,
                        "Profile import presentation owner invariant is "
                        f"missing: {marker}",
                    )
                )

    preserve_tab_body = _dart_function_body(
        state_source,
        "ProfileActionStateUpdate profileImportPreserveTabUpdate(",
    )
    if preserve_tab_body is None:
        violations.append(
            Violation(
                state_path,
                "Profile import preserve-tab update is missing",
            )
        )
    else:
        normalized_preserve_tab = re.sub(r"\s+", " ", preserve_tab_body)
        for marker in (
            "workspace: result.workspace",
            "editorContent: result.editorContent",
        ):
            if marker not in normalized_preserve_tab:
                violations.append(
                    Violation(
                        state_path,
                        "Profile import preserve-tab authority is missing: "
                        f"{marker}",
                    )
                )
        if "nextTabIndex:" in normalized_preserve_tab:
            violations.append(
                Violation(
                    state_path,
                    "Profile import preserve-tab update must not reclaim "
                    "navigation",
                )
            )

    for signature, capture_marker, action_marker, content_marker in (
        (
            "Future<void> importProfile(",
            "importEditorOwner = ProfileImportEditorOwner.inline(",
            "_profileImportAction.importInline(",
            "editorContent: submittedContent",
        ),
        (
            "Future<void> pickProfileFile(",
            "importEditorOwner = ProfileImportEditorOwner.picked(",
            "_profileImportAction.pickFile(",
            "editorContent: contentController.text",
        ),
    ):
        body = _dart_function_body(home_source, signature)
        if body is None:
            violations.append(
                Violation(home_path, f"Home import action is missing: {signature}")
            )
            continue
        normalized_body = re.sub(r"\s+", " ", body)
        action = normalized_body.find(action_marker)
        begin = normalized_body.find("_beginProfileAction()", action + 1)
        capture = normalized_body.find(capture_marker, begin + 1)
        delegate = normalized_body.find(
            "_saveProfileImportRequest(",
            capture + 1,
        )
        indexes = (action, begin, capture, delegate)
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    home_path,
                    "Home must delegate, begin and capture the winning import "
                    "editor owner, and then save through that owner",
                )
            )
        for marker in (
            "late ProfileImportEditorOwner importEditorOwner",
            "editor: _profileEditor",
            content_marker,
            "profileActionGeneration: _profileActionGeneration",
            "editorOwner: importEditorOwner",
        ):
            if marker not in normalized_body:
                violations.append(
                    Violation(
                        home_path,
                        "Home profile import owner wiring is missing: "
                        f"{marker}",
                    )
                )

    save_body = _dart_function_body(
        home_source,
        "Future<ProfileView?> _saveProfileImportRequest(",
    )
    if save_body is None:
        violations.append(
            Violation(home_path, "Home profile import save action is missing")
        )
    else:
        normalized_save = re.sub(r"\s+", " ", save_body)
        presentation_capture = normalized_save.find(
            "final presentationOwner = "
            "ProfileImportPresentationOwner.capture("
        )
        workflow = normalized_save.find(
            "_profileWorkflow.importProfileContentAsCopy("
        )
        reconcile = normalized_save.find(
            "final reconciled = editorOwner.reconcile(",
            workflow + 1,
        )
        presentation_match = normalized_save.find(
            "final ownsPresentation = presentationOwner.matches(",
            reconcile + 1,
        )
        preserve_tab = normalized_save.find(
            "profileImportPreserveTabUpdate(result: reconciled)",
            presentation_match + 1,
        )
        apply = normalized_save.find(
            "_applyProfileActionState(applicable)",
            preserve_tab + 1,
        )
        indexes = (
            presentation_capture,
            workflow,
            reconcile,
            presentation_match,
            preserve_tab,
            apply,
        )
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    home_path,
                    "Home must capture presentation, reconcile a committed "
                    "import, preserve newer navigation, and only then apply",
                )
            )
        for marker in (
            "operation: _operation",
            "tabIndex: _tabIndex",
            "request: request",
            "savedProfile: result.profile",
            "savedStateVersion: result.stateVersion",
            "update: result.update",
            "currentEditorContent: contentController.text",
            "currentProfileActionGeneration: _profileActionGeneration",
            "currentOperation: _operation",
            "currentTabIndex: _tabIndex",
            "final applicable = ownsPresentation ? reconciled",
        ):
            if marker not in normalized_save:
                violations.append(
                    Violation(
                        home_path,
                        "Home profile import result owner wiring is missing: "
                        f"{marker}",
                    )
                )
        if "_applyProfileActionState(result.update)" in normalized_save:
            violations.append(
                Violation(
                    home_path,
                    "Home must not apply an unreconciled profile import result",
                )
            )
    return violations


def check_profile_summary_interaction_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Bind async profile rename/delete review to one exact catalog entry."""

    coordinator_path = (
        repository
        / "ui/flutter/lib/profile/profile_summary_interaction_coordinator.dart"
    )
    home_path = (
        repository
        / "ui/flutter/lib/home/home_controller_profile_actions.dart"
    )
    if not coordinator_path.exists():
        return [
            Violation(
                coordinator_path,
                "Profile summary interaction owner coordinator is missing",
            )
        ]
    source = coordinator_path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    capture_body = _dart_function_body(
        source,
        "captureProfileCatalogMutationOwner(",
    )
    if capture_body is None:
        violations.append(
            Violation(
                coordinator_path,
                "Profile catalog mutation owner capture is missing",
            )
        )
    else:
        normalized_capture = re.sub(r"\s+", " ", capture_body)
        for marker in (
            "final catalog = workspace.catalog",
            "catalog == null || catalog.activeProfileId.isEmpty",
            "final current = _singleSummary(catalog, summary.id)",
            "current == null || current != summary",
            "return ProfileCatalogMutationOwnerView(",
            "catalogStateVersion: catalog.stateVersion",
            "catalogActiveProfileId: catalog.activeProfileId",
            "summary: current",
        ):
            if marker not in normalized_capture:
                violations.append(
                    Violation(
                        coordinator_path,
                        "Profile catalog mutation owner capture invariant is "
                        f"missing: {marker}",
                    )
                )

    match_body = _dart_function_body(
        source,
        "profileCatalogMutationOwnerMatches(",
    )
    if match_body is None:
        violations.append(
            Violation(
                coordinator_path,
                "Profile catalog mutation owner revalidation is missing",
            )
        )
    else:
        normalized_match = re.sub(r"\s+", " ", match_body)
        for marker in (
            "final catalog = workspace.catalog",
            "catalog == null",
            "catalog.stateVersion != owner.catalogStateVersion",
            "catalog.activeProfileId != owner.catalogActiveProfileId",
            "return _singleSummary(catalog, owner.summary.id) == owner.summary",
        ):
            if marker not in normalized_match:
                violations.append(
                    Violation(
                        coordinator_path,
                        "Profile catalog mutation owner revalidation "
                        f"invariant is missing: {marker}",
                    )
                )

    single_summary_body = _dart_function_body(
        source,
        "ProfileSummaryView? _singleSummary(",
    )
    if single_summary_body is None:
        violations.append(
            Violation(
                coordinator_path,
                "Profile catalog mutation owner unique lookup is missing",
            )
        )
    else:
        normalized_lookup = re.sub(r"\s+", " ", single_summary_body)
        for marker in (
            "for (final candidate in catalog.profiles)",
            "candidate.id != profileId",
            "if (match != null)",
            "return null",
            "match = candidate",
        ):
            if marker not in normalized_lookup:
                violations.append(
                    Violation(
                        coordinator_path,
                        "Profile catalog mutation owner unique lookup "
                        f"invariant is missing: {marker}",
                    )
                )

    method_contracts = {
        "reviewRename": "final newName = await requestName()",
        "reviewDelete": "await confirmDelete()",
    }
    coordinator_scope = _named_brace_scope(
        source,
        r"\bclass\s+ProfileSummaryInteractionCoordinator\b",
    )
    method_offsets: dict[str, int] = {}
    if coordinator_scope is not None:
        for method in method_contracts:
            match = re.search(
                rf"\bFuture<[^>]+>\s+{method}\b",
                coordinator_scope,
            )
            if match is not None:
                method_offsets[method] = match.start()
    for method, await_marker in method_contracts.items():
        method_start = method_offsets.get(method)
        if method_start is None or coordinator_scope is None:
            violations.append(
                Violation(
                    coordinator_path,
                    "Profile summary async review method is missing: "
                    f"{method}",
                )
            )
            continue
        later_offsets = [
            offset
            for candidate, offset in method_offsets.items()
            if candidate != method and offset > method_start
        ]
        method_end = min(later_offsets, default=len(coordinator_scope))
        method_scope = coordinator_scope[method_start:method_end]
        normalized_method = re.sub(r"\s+", " ", method_scope)
        capture_index = normalized_method.find(
            "captureProfileCatalogMutationOwner("
        )
        await_index = normalized_method.find(await_marker)
        match_index = normalized_method.find(
            "profileCatalogMutationOwnerMatches(owner, current())"
        )
        if (
            min(capture_index, await_index, match_index) < 0
            or not capture_index < await_index < match_index
        ):
            violations.append(
                Violation(
                    coordinator_path,
                    "Profile summary async review must capture before waiting "
                    "and revalidate before returning authority",
                )
            )

    if not home_path.exists():
        violations.append(
            Violation(
                home_path,
                "Home profile summary interaction wiring is missing",
            )
        )
    else:
        home_source = home_path.read_text(encoding="utf-8")
        normalized_home = re.sub(r"\s+", " ", home_source)
        for marker in (
            "_profileSummaryInteraction.reviewRename(",
            "_profileSummaryInteraction.reviewDelete(",
            "current: () => _workspace",
            "summary: summary",
            "isActive: () => isActive",
        ):
            if marker not in normalized_home:
                violations.append(
                    Violation(
                        home_path,
                        "Home must delegate profile summary review ownership: "
                        f"{marker}",
                    )
                )
        for marker in (
            "final newName = await requestName()",
            "final confirmed = await confirmDelete()",
        ):
            if marker in normalized_home:
                violations.append(
                    Violation(
                        home_path,
                        "Home must not await profile review and mutate "
                        f"directly: {marker}",
                    )
                )
    return violations


def check_profile_discard_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Keep a pending discard bound to its exact UI-local owner."""

    coordinator_path = (
        repository
        / "ui/flutter/lib/profile/profile_content_action_coordinator.dart"
    )
    home_path = (
        repository
        / "ui/flutter/lib/home/home_controller_profile_actions.dart"
    )
    paths = (coordinator_path, home_path)
    missing = [path for path in paths if not path.exists()]
    if missing:
        return [
            Violation(path, "Profile discard exact owner boundary is missing")
            for path in missing
        ]

    source = coordinator_path.read_text(encoding="utf-8")
    home_source = home_path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    owner_scope = _named_brace_scope(
        source,
        r"\bclass\s+ProfileDiscardOwner\b",
    )
    if owner_scope is None:
        violations.append(
            Violation(coordinator_path, "Profile discard owner model is missing")
        )
    else:
        normalized_owner = re.sub(r"\s+", " ", owner_scope)
        for marker in (
            "catalog.activeProfileId != profile.id",
            "activeSummary.contentSha256 != profile.contentSha256",
            "exactWorkspace: workspace",
            "editorContentSha256: profileEditorContentSha256(editorContent)",
            "profileActionGeneration: profileActionGeneration",
            "identical(workspace, exactWorkspace)",
            "profileEditorContentSha256(editorContent) == editorContentSha256",
            "profileActionGeneration == this.profileActionGeneration",
        ):
            if marker not in normalized_owner:
                violations.append(
                    Violation(
                        coordinator_path,
                        "Profile discard owner invariant is missing: "
                        f"{marker}",
                    )
                )

    coordinator_scope = _named_brace_scope(
        source,
        r"\bclass\s+ProfileContentActionCoordinator\b",
    )
    if coordinator_scope is None:
        violations.append(
            Violation(
                coordinator_path,
                "Profile content action coordinator is missing",
            )
        )
    else:
        normalized_coordinator = re.sub(r"\s+", " ", coordinator_scope)
        first_match = normalized_coordinator.find("if (!ownerMatches())")
        hydrate = normalized_coordinator.find(
            "await hydrateSavedProfile(owner.summary)",
            first_match + 1,
        )
        second_match = normalized_coordinator.find(
            "if (!ownerMatches())",
            hydrate + 1,
        )
        apply = normalized_coordinator.find(
            "applyUpdate(update)",
            second_match + 1,
        )
        indexes = (first_match, hydrate, second_match, apply)
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    coordinator_path,
                    "Profile discard must match before hydration and again "
                    "before applying its result",
                )
            )

    discard_body = _dart_function_body(
        home_source,
        "Future<void> discardProfileChanges()",
    )
    if discard_body is None:
        violations.append(
            Violation(home_path, "Home profile discard action is missing")
        )
    else:
        normalized_home = re.sub(r"\s+", " ", discard_body)
        begin = normalized_home.find("_beginProfileAction()")
        capture = normalized_home.find(
            "final discardOwner = ProfileDiscardOwner.capture(",
            begin + 1,
        )
        delegate = normalized_home.find(
            "_profileContentAction.discardBoundProfileChanges(",
            capture + 1,
        )
        indexes = (begin, capture, delegate)
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    home_path,
                    "Home must advance its profile generation, capture the "
                    "discard owner, and delegate the async action",
                )
            )
        for marker in (
            "currentWorkspace: () => _workspace",
            "currentEditorContent: () => contentController.text",
            "currentProfileActionGeneration: () => _profileActionGeneration",
            "hydrateSavedProfile: _profileWorkflow.activateProfileSummary",
        ):
            if marker not in normalized_home:
                violations.append(
                    Violation(
                        home_path,
                        "Home profile discard owner wiring is missing: "
                        f"{marker}",
                    )
                )
        for forbidden in (
            "_workspace.profile?.id != activeProfile.id",
            "await _profileWorkflow.activateProfileSummary(summary)",
        ):
            if forbidden in normalized_home:
                violations.append(
                    Violation(
                        home_path,
                        "Home must not apply a weakly owned discard result: "
                        f"{forbidden}",
                    )
                )
    return violations


def check_profile_save_editor_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Separate a committed bound save from later local editor ownership."""

    coordinator_path = (
        repository
        / "ui/flutter/lib/profile/profile_content_action_coordinator.dart"
    )
    home_path = (
        repository / "ui/flutter/lib/home/home_controller_profile_actions.dart"
    )
    paths = (coordinator_path, home_path)
    missing = [path for path in paths if not path.exists()]
    if missing:
        return [
            Violation(path, "Profile save editor owner boundary is missing")
            for path in missing
        ]

    source = coordinator_path.read_text(encoding="utf-8")
    home_source = home_path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    owner_scope = _named_brace_scope(
        source,
        r"\bclass\s+ProfileSaveEditorOwner\b",
    )
    if owner_scope is None:
        violations.append(
            Violation(coordinator_path, "Profile save editor owner model is missing")
        )
    else:
        normalized_owner = re.sub(r"\s+", " ", owner_scope)
        for marker in (
            "!editor.canSaveBoundProfile",
            "editor.contentSha256 != actualContentSha256",
            "editorContent.trim().isEmpty",
            "contentSizeBytes: utf8.encode(editorContent).length",
            "currentProfileActionGeneration == profileActionGeneration",
            "editor.profileId == profileId",
            "editor.baseContentSha256 == expectedBaseContentSha256",
            "editor.contentSha256 == contentSha256",
            "editorContent == content",
            "sourceName == this.sourceName",
            "!identical(workspace.profile, savedProfile)",
            "savedProfile.id != profileId",
            "savedProfile.sourceName != sourceName",
            "savedProfile.contentSha256 != contentSha256",
            "savedProfile.contentSizeBytes != contentSizeBytes",
            "workspace.catalogActiveProfileId != profileId",
            "workspace.editorBinding?.profileId != profileId",
            "workspace.catalogStateVersion != savedStateVersion",
            "update.editorContent != null",
            "update.nextTabIndex != nextTabIndex",
            "workspace: workspace.detachEditorBinding()",
            "nextTabIndex: update.nextTabIndex",
        ):
            if marker not in normalized_owner:
                violations.append(
                    Violation(
                        coordinator_path,
                        "Profile save editor owner invariant is missing: "
                        f"{marker}",
                    )
                )

        reconcile_body = _dart_function_body(
            owner_scope,
            "ProfileActionStateUpdate reconcile(",
        )
        if reconcile_body is None:
            violations.append(
                Violation(
                    coordinator_path,
                    "Profile save result reconciliation is missing",
                )
            )
        else:
            normalized_reconcile = re.sub(r"\s+", " ", reconcile_body)
            if (
                "if (currentProfileActionGeneration == "
                "profileActionGeneration)" not in normalized_reconcile
            ):
                violations.append(
                    Violation(
                        coordinator_path,
                        "Profile save must keep later typing bound while the "
                        "same profile action owns the editor",
                    )
                )
            if "currentEditorContent" in normalized_reconcile:
                violations.append(
                    Violation(
                        coordinator_path,
                        "Profile save binding ownership must not be revoked by "
                        "ordinary typing",
                    )
                )

    save_body = _dart_function_body(
        home_source,
        "Future<void> saveProfileChanges({",
    )
    if save_body is None:
        violations.append(
            Violation(home_path, "Home bound profile save action is missing")
        )
    else:
        normalized_save = re.sub(r"\s+", " ", save_body)
        begin = normalized_save.find("_beginProfileAction()")
        capture = normalized_save.find(
            "final saveEditorOwner = ProfileSaveEditorOwner.capture(",
            begin + 1,
        )
        preview = normalized_save.find(
            "_profileCompileAction.preview(",
            capture + 1,
        )
        review = normalized_save.find(
            "await reviewImpact(",
            preview + 1,
        )
        delegate = normalized_save.find(
            "_saveCurrentProfileWorkflow(",
            review + 1,
        )
        indexes = (begin, capture, preview, review, delegate)
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    home_path,
                    "Home must begin, capture, preview, review impact, and then "
                    "delegate one exact bound profile save",
                )
            )
        for marker in (
            "editor: _profileEditor",
            "editorContent: contentController.text",
            "sourceName: snapshot.sourceName",
            "profileActionGeneration: _profileActionGeneration",
            "nextTabIndex: null",
            "editorOwner: saveEditorOwner",
            "routingPolicyReconcile: review.routingPolicyReconcile",
        ):
            if marker not in normalized_save:
                violations.append(
                    Violation(
                        home_path,
                        "Home profile save owner capture is missing: "
                        f"{marker}",
                    )
                )

    workflow_body = _dart_function_body(
        home_source,
        "Future<ProfileSavedWorkflowResult?> _saveCurrentProfileWorkflow(",
    )
    if workflow_body is None:
        violations.append(
            Violation(home_path, "Home profile save workflow is missing")
        )
    else:
        normalized_workflow = re.sub(r"\s+", " ", workflow_body)
        match = normalized_workflow.find("editorOwner.matchesRequest(")
        workflow = normalized_workflow.find(
            "_profileWorkflow.saveProfileContent(",
            match + 1,
        )
        reconcile = normalized_workflow.find(
            "final reconciled = editorOwner.reconcile(",
            workflow + 1,
        )
        apply = normalized_workflow.find(
            "_applyProfileActionState(reconciled)",
            reconcile + 1,
        )
        indexes = (match, workflow, reconcile, apply)
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    home_path,
                    "Home must revalidate, save, reconcile, and only then apply "
                    "one bound profile result",
                )
            )
        for marker in (
            "editor: _profileEditor",
            "editorContent: contentController.text",
            "sourceName: _currentSourceName()",
            "currentProfileActionGeneration: _profileActionGeneration",
            "content: editorOwner.content",
            "sourceName: editorOwner.sourceName",
            "nextTabIndex: editorOwner.nextTabIndex",
            "routingPolicyReconcile: routingPolicyReconcile",
            "savedProfile: result.profile",
            "savedStateVersion: result.stateVersion",
            "update: result.update",
        ):
            if marker not in normalized_workflow:
                violations.append(
                    Violation(
                        home_path,
                        "Home profile save owner wiring is missing: "
                        f"{marker}",
                    )
                )
        if "_applyProfileActionState(result.update)" in normalized_workflow:
            violations.append(
                Violation(
                    home_path,
                    "Home must not apply an unreconciled profile save result",
                )
            )
    return violations


def check_profile_selection_editor_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Preserve later editor ownership across committed profile selection."""

    action_path = (
        repository
        / "ui/flutter/lib/profile/profile_record_action_coordinator.dart"
    )
    home_path = (
        repository
        / "ui/flutter/lib/home/home_controller_profile_actions.dart"
    )
    paths = (action_path, home_path)
    missing = [path for path in paths if not path.exists()]
    if missing:
        return [
            Violation(path, "Profile selection editor owner boundary is missing")
            for path in missing
        ]

    source = action_path.read_text(encoding="utf-8")
    home_source = home_path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    owner_scope = _named_brace_scope(
        source,
        r"\bclass\s+ProfileSelectionUiOwner\b",
    )
    if owner_scope is None:
        violations.append(
            Violation(action_path, "Profile selection UI owner model is missing")
        )
    else:
        normalized_owner = re.sub(r"\s+", " ", owner_scope)
        for marker in (
            "target.id.isEmpty",
            "profileActionGeneration <= 0",
            "editor.contentSha256 != "
            "profileEditorContentSha256(editorContent)",
            "editor.hasUnsavedChanges",
            "editor.status == ProfileEditorStatus.inconsistent",
            "targetProfileId: target.id",
            "editorContentSha256: editor.contentSha256",
            "profileActionGeneration: profileActionGeneration",
            "workspace.profile?.id != targetProfileId",
            "workspace.catalogActiveProfileId != targetProfileId",
            "workspace.editorBinding?.profileId != targetProfileId",
            "update.editorContent == null",
            "currentProfileActionGeneration == profileActionGeneration",
            "profileEditorContentSha256(currentEditorContent) "
            "== editorContentSha256",
            "workspace: workspace.detachEditorBinding()",
            "nextTabIndex: update.nextTabIndex",
        ):
            if marker not in normalized_owner:
                violations.append(
                    Violation(
                        action_path,
                        "Profile selection editor owner invariant is missing: "
                        f"{marker}",
                    )
                )

    select_body = _dart_function_body(
        home_source,
        "Future<void> selectProfile(ProfileSummaryView summary)",
    )
    switch_body = _dart_function_body(
        home_source, "Future<void> switchConnectedProfile("
    )
    activation_body = _dart_function_body(
        home_source, "Future<void> _activateSelectedProfile("
    )
    if select_body is None or switch_body is None or activation_body is None:
        violations.append(
            Violation(home_path, "Home profile selection actions are missing")
        )
    else:
        for body, marker in (
            (select_body, "_activateSelectedProfile(summary)"),
            (switch_body, "_activateSelectedProfile(target, ownsSelection: ownsSwitch)"),
        ):
            normalized_select = re.sub(r"\s+", " ", body)
            if marker not in normalized_select or "_profileSummaryAction.select(" in normalized_select:
                violations.append(
                    Violation(home_path, "Home must select through the shared editor owner")
                )
        normalized_home = re.sub(r"\s+", " ", activation_body)
        begin = normalized_home.find("_beginProfileAction()")
        capture = normalized_home.find(
            "final selectionOwner = ProfileSelectionUiOwner.capture(",
            begin + 1,
        )
        select = normalized_home.find(
            "_profileSummaryAction.select(",
            capture + 1,
        )
        reconcile = normalized_home.find(
            "final reconciled = selectionOwner.reconcile(",
            select + 1,
        )
        apply = normalized_home.find(
            "_applyProfileActionState(reconciled)",
            reconcile + 1,
        )
        indexes = (begin, capture, select, reconcile, apply)
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    home_path,
                    "Home must capture, reconcile, and then apply one profile "
                    "selection editor owner",
                )
            )
        for marker in (
            "editor: _profileEditor",
            "editorContent: contentController.text",
            "profileActionGeneration: _profileActionGeneration",
            "currentEditorContent: contentController.text",
            "currentProfileActionGeneration: _profileActionGeneration",
        ):
            if marker not in normalized_home:
                violations.append(
                    Violation(
                        home_path,
                        "Home profile selection editor owner wiring is "
                        f"missing: {marker}",
                    )
                )
        if "_applyProfileActionState(update)" in normalized_home:
            violations.append(
                Violation(
                    home_path,
                    "Home must not apply an unreconciled profile selection "
                    "hydration result",
                )
            )
    return violations


def check_profile_hydration_editor_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Preserve local editor ownership across restore and retry hydration."""

    action_path = (
        repository
        / "ui/flutter/lib/profile/profile_restore_action_coordinator.dart"
    )
    home_path = (
        repository
        / "ui/flutter/lib/home/home_controller_profile_actions.dart"
    )
    paths = (action_path, home_path)
    missing = [path for path in paths if not path.exists()]
    if missing:
        return [
            Violation(
                path,
                "Profile hydration editor owner boundary is missing",
            )
            for path in missing
        ]

    source = action_path.read_text(encoding="utf-8")
    home_source = home_path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    owner_scope = _named_brace_scope(
        source,
        r"\bclass\s+ProfileHydrationEditorOwner\b",
    )
    if owner_scope is None:
        violations.append(
            Violation(
                action_path,
                "Profile hydration editor owner model is missing",
            )
        )
    else:
        normalized_owner = re.sub(r"\s+", " ", owner_scope)
        for marker in (
            "profileActionGeneration < 0",
            "editor.contentSha256 != "
            "profileEditorContentSha256(editorContent)",
            "editor.profileId != editorBindingId",
            "editor.status == ProfileEditorStatus.empty",
            "editor.status == ProfileEditorStatus.saved",
            "profileActionGeneration: profileActionGeneration",
            "workspace.catalogActiveProfileId != profile.id",
            "workspace.editorBinding?.profileId != profile.id",
            "hydratedContent == null",
            "profileEditorContentSha256(hydratedContent) != "
            "profile.contentSha256",
            "utf8.encode(hydratedContent).length != "
            "profile.contentSizeBytes",
            "mayReplaceEditor &&",
            "currentProfileActionGeneration == profileActionGeneration",
            "profileEditorContentSha256(currentEditorContent) == "
            "editorContentSha256",
            "workspace: workspace.detachEditorBinding()",
            "nextTabIndex: update.nextTabIndex",
        ):
            if marker not in normalized_owner:
                violations.append(
                    Violation(
                        action_path,
                        "Profile hydration editor owner invariant is missing: "
                        f"{marker}",
                    )
                )

    restore_body = _dart_function_body(
        home_source,
        "Future<void> _restoreAppState()",
    )
    if restore_body is None:
        violations.append(
            Violation(home_path, "Home profile hydration restore is missing")
        )
    else:
        normalized_restore = re.sub(r"\s+", " ", restore_body)
        capture = normalized_restore.find(
            "final editorOwner = ProfileHydrationEditorOwner.capture("
        )
        restore = normalized_restore.find(
            "_profileRestoreAction.restore(",
            capture + 1,
        )
        reconcile = normalized_restore.find(
            "final reconciled = editorOwner.reconcile(",
            restore + 1,
        )
        apply = normalized_restore.find(
            "_applyProfileActionState( reconciled,",
            reconcile + 1,
        )
        indexes = (capture, restore, reconcile, apply)
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    home_path,
                    "Home must capture, restore, reconcile, and only then "
                    "apply one profile hydration editor owner",
                )
            )
        for marker in (
            "workspace: _workspace",
            "editor: _profileEditor",
            "editorContent: contentController.text",
            "profileActionGeneration: _profileActionGeneration",
            "currentEditorContent: contentController.text",
            "currentProfileActionGeneration: _profileActionGeneration",
        ):
            if marker not in normalized_restore:
                violations.append(
                    Violation(
                        home_path,
                        "Home profile hydration restore owner wiring is "
                        f"missing: {marker}",
                    )
                )
        if "_applyProfileActionState( update," in normalized_restore:
            violations.append(
                Violation(
                    home_path,
                    "Home must not directly apply an unreconciled profile "
                    "restore result",
                )
            )

    retry_body = _dart_function_body(
        home_source,
        "Future<void> retryActiveProfileHydration()",
    )
    if retry_body is None:
        violations.append(
            Violation(home_path, "Home profile hydration retry is missing")
        )
    else:
        normalized_retry = re.sub(r"\s+", " ", retry_body)
        capture = normalized_retry.find(
            "final editorOwner = ProfileHydrationEditorOwner.capture("
        )
        retry = normalized_retry.find(
            "_profileRestoreAction.retryActiveProfile(",
            capture + 1,
        )
        reconcile = normalized_retry.find(
            "final reconciled = editorOwner.reconcile(",
            retry + 1,
        )
        apply = normalized_retry.find(
            "_applyProfileActionState( reconciled,",
            reconcile + 1,
        )
        indexes = (capture, retry, reconcile, apply)
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    home_path,
                    "Home must capture, retry, reconcile, and only then "
                    "apply one profile hydration editor owner",
                )
            )
        for marker in (
            "workspace: _workspace",
            "editor: _profileEditor",
            "editorContent: contentController.text",
            "profileActionGeneration: _profileActionGeneration",
            "currentEditorContent: contentController.text",
            "currentProfileActionGeneration: _profileActionGeneration",
        ):
            if marker not in normalized_retry:
                violations.append(
                    Violation(
                        home_path,
                        "Home profile hydration retry owner wiring is "
                        f"missing: {marker}",
                    )
                )
        if "_applyProfileActionState( update," in normalized_retry:
            violations.append(
                Violation(
                    home_path,
                    "Home must not directly apply an unreconciled profile "
                    "hydration retry result",
                )
            )

    if "preserveDetachedEditor" in home_source:
        violations.append(
            Violation(
                home_path,
                "Profile hydration editor ownership must not use an ad hoc "
                "preserve-draft flag",
            )
        )
    return violations


def check_profile_summary_mutation_editor_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Separate committed rename/delete state from local editor ownership."""

    action_path = (
        repository
        / "ui/flutter/lib/profile/profile_record_action_coordinator.dart"
    )
    home_path = (
        repository
        / "ui/flutter/lib/home/home_controller_profile_actions.dart"
    )
    paths = (action_path, home_path)
    missing = [path for path in paths if not path.exists()]
    if missing:
        return [
            Violation(
                path,
                "Profile summary mutation editor owner boundary is missing",
            )
            for path in missing
        ]

    source = action_path.read_text(encoding="utf-8")
    home_source = home_path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    owner_scope = _named_brace_scope(
        source,
        r"\bclass\s+ProfileSummaryMutationUiOwner\b",
    )
    if owner_scope is None:
        violations.append(
            Violation(
                action_path,
                "Profile summary mutation UI owner model is missing",
            )
        )
    else:
        normalized_owner = re.sub(r"\s+", " ", owner_scope)
        for marker in (
            "profileCatalogMutationOwnerMatches(targetOwner, workspace)",
            "editor.contentSha256 != "
            "profileEditorContentSha256(editorContent)",
            "editor.profileId != editorBindingId",
            "workspace.profile?.id != editorBindingId",
            "profileActionGeneration: profileActionGeneration",
            "catalog.stateVersion.covers(targetOwner.catalogStateVersion)",
            "_matchesRenamedTarget(",
            "update.editorContent != null",
            "_sameLocalEditorOwner(",
            "editorProfileId.isEmpty",
            "currentEditor.contentSha256 != editorContentSha256",
            "update.workspace.editorBinding?.profileId != editorProfileId",
            "workspace: update.workspace.detachEditorBinding()",
        ):
            if marker not in normalized_owner:
                violations.append(
                    Violation(
                        action_path,
                        "Profile summary mutation editor owner invariant is "
                        f"missing: {marker}",
                    )
                )

        rename_body = _dart_function_body(
            owner_scope,
            "ProfileActionStateUpdate reconcileRename(",
        )
        if rename_body is None:
            violations.append(
                Violation(
                    action_path,
                    "Profile rename editor reconciliation is missing",
                )
            )
        else:
            normalized_rename = re.sub(r"\s+", " ", rename_body)
            for marker in (
                "_requireCurrentEditorSnapshot(",
                "_requireResultCatalog(update)",
                "_sameLocalEditorOwner(",
                "editorProfileId.isEmpty",
                "update.workspace.editorBinding?.profileId != editorProfileId",
                "_authoritativeWorkspaceOnly(update)",
            ):
                if marker not in normalized_rename:
                    violations.append(
                        Violation(
                            action_path,
                            "Profile rename editor owner branch is missing: "
                            f"{marker}",
                        )
                    )
            if "currentEditor.contentSha256 != editorContentSha256" in (
                normalized_rename
            ):
                violations.append(
                    Violation(
                        action_path,
                        "Profile rename must keep ordinary typing bound to the "
                        "surviving profile",
                    )
                )

        delete_body = _dart_function_body(
            owner_scope,
            "ProfileActionStateUpdate reconcileDelete(",
        )
        if delete_body is None:
            violations.append(
                Violation(
                    action_path,
                    "Profile delete editor reconciliation is missing",
                )
            )
        else:
            normalized_delete = re.sub(r"\s+", " ", delete_body)
            for marker in (
                "_requireCurrentEditorSnapshot(",
                "_requireResultCatalog(update)",
                "_singleSummary(catalog, targetOwner.summary.id) != null",
                "_sameLocalEditorOwner(",
                "editorProfileId.isEmpty",
                "editorProfileId == targetOwner.summary.id",
                "currentEditor.contentSha256 != editorContentSha256",
                "update.workspace.editorBinding?.profileId != editorProfileId",
                "_authoritativeWorkspaceOnly(update)",
            ):
                if marker not in normalized_delete:
                    violations.append(
                        Violation(
                            action_path,
                            "Profile delete editor owner branch is missing: "
                            f"{marker}",
                        )
                    )

    method_contracts = {
        "Future<void> renameProfile(": (
            "final mutationOwner = ProfileSummaryMutationUiOwner.rename(",
            "_profileSummaryAction.rename(",
            "final reconciled = mutationOwner.reconcileRename(",
        ),
        "Future<void> deleteProfile(": (
            "final mutationOwner = ProfileSummaryMutationUiOwner.delete(",
            "_profileSummaryAction.delete(",
            "final reconciled = mutationOwner.reconcileDelete(",
        ),
    }
    for method, markers in method_contracts.items():
        body = _dart_function_body(home_source, method)
        if body is None:
            violations.append(
                Violation(
                    home_path,
                    f"Home profile summary mutation is missing: {method}",
                )
            )
            continue
        normalized_home = re.sub(r"\s+", " ", body)
        begin = normalized_home.find("_beginProfileAction()")
        capture = normalized_home.find(markers[0], begin + 1)
        mutate = normalized_home.find(markers[1], capture + 1)
        reconcile = normalized_home.find(markers[2], mutate + 1)
        apply = normalized_home.find(
            "_applyProfileActionState(reconciled)",
            reconcile + 1,
        )
        indexes = (begin, capture, mutate, reconcile, apply)
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    home_path,
                    "Home must begin, capture, mutate, reconcile, and only "
                    f"then apply a profile summary result: {method}",
                )
            )
        for marker in (
            "workspace: _workspace",
            "targetOwner: reviewed.owner",
            "editor: _profileEditor",
            "editorContent: contentController.text",
            "profileActionGeneration: _profileActionGeneration",
            "update: update",
            "currentEditor: _profileEditor",
            "currentEditorContent: contentController.text",
            "currentProfileActionGeneration: _profileActionGeneration",
        ):
            if marker not in normalized_home:
                violations.append(
                    Violation(
                        home_path,
                        "Home profile summary mutation owner wiring is "
                        f"missing: {method}: {marker}",
                    )
                )
        if "_applyProfileActionState(update)" in normalized_home:
            violations.append(
                Violation(
                    home_path,
                    "Home must not directly apply an unreconciled profile "
                    f"summary mutation result: {method}",
                )
            )
    return violations


def check_runtime_rule_interaction_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Bind rule editors to Core configuration; retain legacy/destructive fences."""

    action_path = (
        repository
        / "ui/flutter/lib/rules/runtime_rule_action_coordinator.dart"
    )
    if not action_path.exists():
        return []
    source = action_path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    owner_scope = _named_brace_scope(
        source,
        r"\bclass\s+RuntimeRuleInteractionOwner\b",
    )
    if owner_scope is None:
        violations.append(
            Violation(
                action_path,
                "Runtime rule interaction owner model is missing",
            )
        )
    else:
        for marker in (
            "profile?.id == profileId",
            "runtimeConfig?.profileId == profileId",
            "runtimeConfig?.stateVersion == stateVersion",
        ):
            if not source_contains_tokens(owner_scope, marker):
                violations.append(
                    Violation(
                        action_path,
                        "Runtime rule interaction owner invariant is "
                        f"missing: {marker}",
                    )
                )

    if owner_scope is not None and source_contains_tokens(owner_scope, "final String configurationRevision"):
        for marker in (
            "configurationRevision.isNotEmpty ? runtimeConfig?.configurationRevision == configurationRevision : runtimeConfig?.stateVersion == stateVersion",
            "useConfigurationRevision = false",
        ):
            if not source_contains_tokens(owner_scope, marker):
                violations.append(Violation(action_path, f"Runtime rule configuration owner/fallback is missing: {marker}"))

    async_methods = {
        "reviewAndEditRuleOverlay": "await editRule(",
        "reviewAndAddRuleOverlay": "await editRule(",
        "deleteRuleOverlay": "await confirmDelete(",
        "clearDecisionCache": "await confirmClear(",
        "clearRuntimeDiagnostics": "await confirmClear(",
    }
    for method, await_marker in async_methods.items():
        parts = _dart_named_block_function_parts(source, rf"\bFuture\s*<\s*void\s*>\s+{method}\s*\(")
        if parts is None:
            violations.append(Violation(action_path, f"Runtime rule async interaction is missing: {method}"))
            continue
        _, body = parts
        for marker in ("RuntimeRuleInteractionOwner.capture(", await_marker, "owner.matches("):
            if not source_contains_tokens(body, marker):
                violations.append(Violation(action_path, f"Runtime rule async interaction must capture and revalidate its exact owner: {method}: {marker}"))
        tokens = source_code_tokens(body)
        await_tokens = source_code_tokens(await_marker)
        await_positions = [index for index in range(len(tokens)) if tokens[index:index + len(await_tokens)] == await_tokens]
        if await_positions:
            after_await = tokens[await_positions[-1]:]
            # Both the legacy inline guard and the named editor checker are
            # accepted, but a guard before the await cannot authorize its result.
            has_post_guard = any(
                after_await[index:index + len(guard)] == guard
                for guard in (source_code_tokens("!owner.matches("), source_code_tokens("!isCurrent("))
                for index in range(len(after_await))
            )
            if not has_post_guard:
                violations.append(Violation(action_path, f"Runtime rule result lacks post-await owner guard: {method}"))
        if method.startswith("reviewAnd") and source_contains_tokens(body, "draftSession"):
            for marker in ("useConfigurationRevision: true", "draftSession?.isCurrent", "copyWithConfigurationRevision("):
                if not source_contains_tokens(body, marker):
                    violations.append(Violation(action_path, f"Runtime rule draft must carry its reviewed configuration: {method}: {marker}"))
        if method in ("clearDecisionCache", "clearRuntimeDiagnostics") and source_contains_tokens(body, "useConfigurationRevision: true"):
            violations.append(Violation(action_path, f"Runtime rule destructive telemetry operation must retain exact state owner: {method}"))

    session_path = repository / "ui/flutter/lib/rules/rule_draft_store.dart"
    if session_path.exists():
        session_source = session_path.read_text(encoding="utf-8")
        for marker in (
            "profileId == other.profileId", "configurationRevision == other.configurationRevision",
            "reviewed.profileId != _reviewedBaseline.profileId",
            "!reviewed.sameOwner(currentBaseline())", "_reviewedBaseline = record.baseline",
            "store.remove(record.profileId, record.ruleId, record.writeId)",
        ):
            if not source_contains_tokens(session_source, marker):
                violations.append(Violation(session_path, f"Runtime rule persistent draft owner is missing: {marker}"))
        committed = _dart_named_block_function_parts(source, r"\bFuture\s*<\s*void\s*>\s+_saveReviewedDraft\s*\(")
        if committed is None:
            violations.append(Violation(action_path, "Runtime rule draft commit cleanup coordinator is missing"))
        else:
            for marker in ("var committed = false", "onCommitted: (commit)", "committed = true", "if (committed && session != null)", "await session.discard()"):
                if not source_contains_tokens(committed[1], marker):
                    violations.append(Violation(action_path, f"Runtime rule draft cleanup must require actual commit: {marker}"))

    presentation_contracts: dict[str, tuple[tuple[str, ...], tuple[str, ...]]] = {
        "ui/flutter/lib/rules/runtime_rule_widgets.dart": (
            ("onReviewRule(rule)",),
            ("showRuleOverlayEditDialog", "rule_overlay_dialog.dart"),
        ),
        "ui/flutter/lib/diagnostics/runtime_observations_panel.dart": (
            (
                "onReviewAndAddRule(ruleDraft)",
                "onReviewAndEditRule(explanation.ruleOverlay!)",
            ),
            ("showRuleOverlayDraftDialog", "await onReviewRule"),
        ),
        "ui/flutter/lib/diagnostics/diagnostics_page.dart": (
            ("onReviewAndAddRule: onReviewAndAddRule",),
            ("showRuleOverlayDraftDialog", "rule_overlay_dialog.dart"),
        ),
        "ui/flutter/lib/home/home_page_presenter.dart": (
            (
                "controller.reviewAndAddRuleOverlay(",
                "controller.reviewAndEditRuleOverlay(",
            ),
            (),
        ),
        "ui/flutter/lib/rules/runtime_config_panel.dart": (
            ("widget.onReviewAndAddRule(",),
            ("rule_overlay_dialog.dart", "showRuleOverlayDraftDialog"),
        ),
        "ui/flutter/lib/rules/rules_page.dart": (
            ("onReviewAndAddRule: onReviewAndAddRule",),
            ("rule_overlay_dialog.dart", "showRuleOverlayDraftDialog"),
        ),
        "ui/flutter/lib/rules/runtime_policy_panel.dart": (
            ("import 'path_order_editor.dart';",),
            ("import 'rule_overlay_dialog.dart';",),
        ),
    }
    for relative, (required, forbidden) in presentation_contracts.items():
        path = repository / relative
        if not path.exists():
            continue
        presentation = path.read_text(encoding="utf-8")
        for marker in required:
            if not source_contains_tokens(presentation, marker):
                violations.append(
                    Violation(
                        path,
                        "Runtime rule presentation must delegate async "
                        f"interaction ownership: {marker}",
                    )
                )
        for marker in forbidden:
            if source_contains_tokens(presentation, marker):
                violations.append(
                    Violation(
                        path,
                        "Runtime rule presentation must not await a dialog "
                        f"and mutate directly: {marker}",
                    )
                )
    return violations


def check_tunnel_start_workspace_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Fence pre-submit Start intent and keep its result workspace-free."""

    action_path = (
        repository
        / "ui/flutter/lib/diagnostics/tunnel_start_action_coordinator.dart"
    )
    command_path = (
        repository / "ui/flutter/lib/diagnostics/tunnel_command_coordinator.dart"
    )
    state_path = (
        repository / "ui/flutter/lib/diagnostics/tunnel_action_state.dart"
    )
    home_path = (
        repository / "ui/flutter/lib/home/home_controller_tunnel_actions.dart"
    )
    profile_path = (
        repository / "ui/flutter/lib/home/home_controller_profile_actions.dart"
    )
    paths = (action_path, command_path, state_path, home_path, profile_path)
    missing = [path for path in paths if not path.exists()]
    if missing:
        return [
            Violation(path, "Tunnel Start workspace owner boundary is missing")
            for path in missing
        ]

    action_source = action_path.read_text(encoding="utf-8")
    command_source = command_path.read_text(encoding="utf-8")
    state_source = state_path.read_text(encoding="utf-8")
    home_source = home_path.read_text(encoding="utf-8")
    profile_source = profile_path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    owner_scope = _named_brace_scope(
        action_source,
        r"\bclass\s+TunnelStartWorkspaceOwner\b",
    )
    if owner_scope is None:
        violations.append(
            Violation(action_path, "Tunnel Start workspace owner model is missing")
        )
    else:
        normalized_owner = re.sub(r"\s+", " ", owner_scope)
        for marker in (
            "catalogStateVersion: catalog.stateVersion",
            "activeProfileId: catalog.activeProfileId",
            "profileContentSha256: profile.contentSha256",
            "catalog.stateVersion == catalogStateVersion",
            "catalog.activeProfileId == activeProfileId",
            "profile?.id == activeProfileId",
            "profile?.contentSha256 == profileContentSha256",
            "activeSummary?.contentSha256 == profileContentSha256",
        ):
            if marker not in normalized_owner:
                violations.append(
                    Violation(
                        action_path,
                        "Tunnel Start workspace owner invariant is missing: "
                        f"{marker}",
                    )
                )

    coordinator_scope = _named_brace_scope(
        action_source,
        r"\bclass\s+TunnelStartActionCoordinator\b",
    )
    if coordinator_scope is None:
        violations.append(
            Violation(action_path, "Tunnel Start action coordinator is missing")
        )
    else:
        normalized_action = re.sub(r"\s+", " ", coordinator_scope)
        capture_index = normalized_action.find(
            "final owner = TunnelStartWorkspaceOwner.capture("
        )
        prepare_index = normalized_action.find(
            "await _prepareTunnelStart()",
            capture_index + 1,
        )
        before_permission_index = normalized_action.find(
            "owner.matches(currentWorkspace())",
            prepare_index + 1,
        )
        permission_index = normalized_action.find(
            "await _requestNotificationPermission(",
            before_permission_index + 1,
        )
        after_permission_index = normalized_action.find(
            "owner.matches(workspace)",
            permission_index + 1,
        )
        apply_permission_index = normalized_action.find(
            "applyPermission(",
            after_permission_index + 1,
        )
        before_start_index = normalized_action.find(
            "owner.matches(currentWorkspace())",
            apply_permission_index + 1,
        )
        start_index = normalized_action.find(
            "await _startSavedProfile(",
            before_start_index + 1,
        )
        indexes = (
            capture_index,
            prepare_index,
            before_permission_index,
            permission_index,
            after_permission_index,
            apply_permission_index,
            before_start_index,
            start_index,
        )
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    action_path,
                    "Tunnel Start must capture its exact workspace owner, "
                    "revalidate around permission delivery, and only then submit",
                )
            )

    normalized_command = re.sub(r"\s+", " ", command_source)
    for marker in (
        "Future<TunnelActionStateUpdate> startSavedProfile({",
        "return tunnelStartActionUpdate(",
    ):
        if marker not in normalized_command:
            violations.append(
                Violation(
                    command_path,
                    "Tunnel Start command must return a workspace-free action: "
                    f"{marker}",
                )
            )
    if (
        "required ProfileWorkspaceSnapshot current" in normalized_command
        or "TunnelStartAppliedUpdate" in state_source
        or "tunnelStartAppliedUpdate" in state_source
    ):
        violations.append(
            Violation(
                state_path,
                "Tunnel Start result must not retain or rebuild a profile workspace",
            )
        )

    normalized_home = re.sub(r"\s+", " ", home_source)
    normalized_profile = re.sub(r"\s+", " ", profile_source)
    for marker in (
        "final profileActionGeneration = _profileActionGeneration",
        "profileActionGeneration == _profileActionGeneration",
        "smartRouting == _smartRouting",
        "_applyTunnelActionState(update)",
    ):
        if marker not in normalized_home:
            violations.append(
                Violation(
                    home_path,
                    "Home Tunnel Start result fence is missing: " f"{marker}",
                )
            )
    if "_workspace = update.workspace" in normalized_home:
        violations.append(
            Violation(
                home_path,
                "Home must not replace its workspace from a Tunnel Start result",
            )
        )
    if "_profileActionGeneration += 1" not in normalized_profile:
        violations.append(
            Violation(
                profile_path,
                "Profile actions must advance the Tunnel Start intent fence",
            )
        )
    return violations


def check_tunnel_start_permission_operation_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Keep explicit permission authority without reviving stale UI state."""

    action_path = (
        repository
        / "ui/flutter/lib/diagnostics/tunnel_start_action_coordinator.dart"
    )
    state_path = (
        repository / "ui/flutter/lib/diagnostics/tunnel_action_state.dart"
    )
    home_path = (
        repository / "ui/flutter/lib/home/home_controller_tunnel_actions.dart"
    )
    paths = (action_path, state_path, home_path)
    missing = [path for path in paths if not path.exists()]
    if missing:
        return [
            Violation(
                path,
                "Tunnel Start permission operation owner boundary is missing",
            )
            for path in missing
        ]

    action_source = action_path.read_text(encoding="utf-8")
    state_source = state_path.read_text(encoding="utf-8")
    home_source = home_path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    action_scope = _named_brace_scope(
        action_source,
        r"\bclass\s+TunnelStartActionCoordinator\b",
    )
    start_body = (
        None
        if action_scope is None
        else _dart_function_body(action_scope, "Future<void> start({")
    )
    if start_body is None:
        violations.append(
            Violation(
                action_path,
                "Tunnel Start permission operation owner entry point is missing",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", start_body)
        owner_capture = normalized.find(
            "final permissionOperationOwner = currentOperation()"
        )
        submit = normalized.find(
            "final permissionUpdate = await "
            "_requestNotificationPermission(",
            owner_capture + 1,
        )
        owned_input = normalized.find(
            "current: permissionOperationOwner",
            submit + 1,
        )
        ownership = normalized.find(
            "final ownsPermissionOperation = identical(",
            owned_input + 1,
        )
        ownership_current = normalized.find(
            "currentOperation()",
            ownership + 1,
        )
        ownership_expected = normalized.find(
            "permissionOperationOwner",
            ownership_current + 1,
        )
        apply_permission = normalized.find(
            "applyPermission(",
            ownership_expected + 1,
        )
        owned_result = normalized.find(
            "ownsPermissionOperation ? permissionUpdate",
            apply_permission + 1,
        )
        preserve = normalized.find(
            "tunnelNotificationPermissionPreserveOperationUpdate(",
            owned_result + 1,
        )
        preserve_result = normalized.find(
            "result: permissionUpdate",
            preserve + 1,
        )
        preserve_current = normalized.find(
            "current: currentOperation()",
            preserve_result + 1,
        )
        notice_fence = normalized.find(
            "if (ownsPermissionOperation && "
            "permissionUpdate.dismissNotice)",
            preserve_current + 1,
        )
        schedule = normalized.find(
            "scheduleNoticeDismiss()",
            notice_fence + 1,
        )
        indexes = (
            owner_capture,
            submit,
            owned_input,
            ownership,
            ownership_current,
            ownership_expected,
            apply_permission,
            owned_result,
            preserve,
            preserve_result,
            preserve_current,
            notice_fence,
            schedule,
        )
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    action_path,
                    "Tunnel Start permission result must bind stale "
                    "presentation and notice scheduling to its exact "
                    "operation owner",
                )
            )

    preserve_body = _dart_function_body(
        state_source,
        "tunnelNotificationPermissionPreserveOperationUpdate({",
    )
    if preserve_body is None:
        violations.append(
            Violation(
                state_path,
                "Tunnel Start stale permission presentation rebase is missing",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", preserve_body)
        result = normalized.find("return TunnelNotificationPermissionUpdate(")
        permission = normalized.find(
            "permission: result.permission",
            result + 1,
        )
        current_operation = normalized.find(
            "operation: current",
            permission + 1,
        )
        indexes = (result, permission, current_operation)
        if (
            min(indexes) < 0
            or tuple(sorted(indexes)) != indexes
            or "operation: result.operation" in normalized
            or "dismissNotice: true" in normalized
        ):
            violations.append(
                Violation(
                    state_path,
                    "Tunnel Start stale permission result must retain "
                    "permission authority without stale operation messages",
                )
            )

    normalized_home = re.sub(r"\s+", " ", home_source)
    home_markers = (
        "_notificationPermissionSync.applyExplicitResult(",
        "permission: update.permission",
        "_notificationPermission = permission",
        "_operation = update.operation",
    )
    offset = 0
    for marker in home_markers:
        found = normalized_home.find(marker, offset)
        if found < 0:
            violations.append(
                Violation(
                    home_path,
                    "Home must apply explicit permission authority and the "
                    "coordinator-owned operation together",
                )
            )
            break
        offset = found + len(marker)
    return violations


def check_tunnel_start_presentation_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Keep Start authority while fencing its late navigation presentation."""

    action_path = (
        repository
        / "ui/flutter/lib/diagnostics/tunnel_start_action_coordinator.dart"
    )
    state_path = (
        repository / "ui/flutter/lib/diagnostics/tunnel_action_state.dart"
    )
    home_path = (
        repository / "ui/flutter/lib/home/home_controller_tunnel_actions.dart"
    )
    paths = (action_path, state_path, home_path)
    missing = [path for path in paths if not path.exists()]
    if missing:
        return [
            Violation(
                path,
                "Tunnel Start presentation owner boundary is missing",
            )
            for path in missing
        ]

    action_source = action_path.read_text(encoding="utf-8")
    state_source = state_path.read_text(encoding="utf-8")
    home_source = home_path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    owner_scope = _named_brace_scope(
        action_source,
        r"\bclass\s+TunnelStartPresentationOwner\b",
    )
    if owner_scope is None:
        violations.append(
            Violation(
                action_path,
                "Tunnel Start presentation owner model is missing",
            )
        )
    else:
        normalized_owner = re.sub(r"\s+", " ", owner_scope)
        for marker in (
            "final UiOperationState operation",
            "final int tabIndex",
            "operation: operation",
            "tabIndex: tabIndex",
            "identical(currentOperation, operation)",
            "currentTabIndex == tabIndex",
        ):
            if marker not in normalized_owner:
                violations.append(
                    Violation(
                        action_path,
                        "Tunnel Start presentation owner invariant is missing: "
                        f"{marker}",
                    )
                )

    action_scope = _named_brace_scope(
        action_source,
        r"\bclass\s+TunnelStartActionCoordinator\b",
    )
    if action_scope is not None:
        normalized_action_scope = re.sub(r"\s+", " ", action_scope)
        for marker in (
            "required TunnelStartOperationProvider currentOperation",
            "required TunnelStartTabIndexProvider currentTabIndex",
        ):
            if marker not in normalized_action_scope:
                violations.append(
                    Violation(
                        action_path,
                        "Tunnel Start presentation provider is missing: "
                        f"{marker}",
                    )
                )
    start_body = (
        None
        if action_scope is None
        else _dart_function_body(action_scope, "Future<void> start({")
    )
    if start_body is None:
        violations.append(
            Violation(
                action_path,
                "Tunnel Start presentation owner entry point is missing",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", start_body)
        capture = normalized.find(
            "final presentationOwner = "
            "TunnelStartPresentationOwner.capture("
        )
        capture_operation = normalized.find(
            "operation: currentOperation()",
            capture + 1,
        )
        capture_tab = normalized.find(
            "tabIndex: currentTabIndex()",
            capture_operation + 1,
        )
        submit = normalized.find(
            "final startUpdate = await _startSavedProfile(",
            capture_tab + 1,
        )
        active = normalized.find(
            "if (!isActive())",
            submit + 1,
        )
        ownership = normalized.find(
            "final ownsPresentation = presentationOwner.matches(",
            active + 1,
        )
        current_operation = normalized.find(
            "currentOperation: currentOperation()",
            ownership + 1,
        )
        current_tab = normalized.find(
            "currentTabIndex: currentTabIndex()",
            current_operation + 1,
        )
        apply = normalized.find(
            "applyStarted(",
            current_tab + 1,
        )
        owned_result = normalized.find(
            "ownsPresentation ? startUpdate",
            apply + 1,
        )
        authority_only = normalized.find(
            "tunnelStartAuthorityOnlyUpdate(result: startUpdate)",
            owned_result + 1,
        )
        indexes = (
            capture,
            capture_operation,
            capture_tab,
            submit,
            active,
            ownership,
            current_operation,
            current_tab,
            apply,
            owned_result,
            authority_only,
        )
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    action_path,
                    "Tunnel Start must capture operation and tab presentation "
                    "before native submission, then revalidate both before "
                    "publishing navigation",
                )
            )

    authority_body = _dart_function_body(
        state_source,
        "tunnelStartAuthorityOnlyUpdate({",
    )
    if authority_body is None:
        violations.append(
            Violation(
                state_path,
                "Tunnel Start authority-only result rebase is missing",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", authority_body)
        markers = (
            "return TunnelActionStateUpdate(",
            "status: result.status",
            "effect: result.effect",
            "clearPathProbeResult: result.clearPathProbeResult",
            "clearStartupSelfTestKey: result.clearStartupSelfTestKey",
        )
        offset = 0
        for marker in markers:
            found = normalized.find(marker, offset)
            if found < 0:
                violations.append(
                    Violation(
                        state_path,
                        "Tunnel Start authority-only result must retain Host "
                        f"authority and invalidation effects: {marker}",
                    )
                )
                break
            offset = found + len(marker)
        if "nextTabIndex:" in normalized:
            violations.append(
                Violation(
                    state_path,
                    "Tunnel Start authority-only result must strip stale "
                    "navigation",
                )
            )

    home_body = _dart_function_body(
        home_source,
        "Future<void> startTunnel({",
    )
    if home_body is None:
        violations.append(
            Violation(
                home_path,
                "Home Tunnel Start presentation wiring is missing",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", home_body)
        markers = (
            "currentOperation: () => _operation",
            "currentTabIndex: () => _tabIndex",
            "applyStarted: (update)",
            "_applyTunnelActionState(update)",
            "_applyTunnelActionEffect(update)",
        )
        offset = 0
        for marker in markers:
            found = normalized.find(marker, offset)
            if found < 0:
                violations.append(
                    Violation(
                        home_path,
                        "Home must provide live Start presentation owners and "
                        f"always apply Host authority: {marker}",
                    )
                )
                break
            offset = found + len(marker)
        if "currentTabIndex: () => tabIndexAfterStart" in normalized:
            violations.append(
                Violation(
                    home_path,
                    "Home must compare Start navigation with the live tab",
                )
            )
    return violations


def check_notification_permission_result_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Keep explicit results and resumed fresh reads on their exact owner."""

    coordinator_path = (
        repository
        / "ui/flutter/lib/diagnostics/"
        "notification_permission_sync_coordinator.dart"
    )
    home_path = (
        repository / "ui/flutter/lib/home/home_controller_tunnel_actions.dart"
    )
    controller_path = repository / "ui/flutter/lib/home/home_controller.dart"
    paths = (coordinator_path, home_path, controller_path)
    missing = [path for path in paths if not path.exists()]
    if missing:
        return [
            Violation(
                path,
                "Notification permission result owner boundary is missing",
            )
            for path in missing
        ]

    coordinator_source = coordinator_path.read_text(encoding="utf-8")
    home_source = home_path.read_text(encoding="utf-8")
    controller_source = controller_path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    def ordered(scope: str | None, markers: tuple[str, ...]) -> bool:
        if scope is None:
            return False
        normalized = re.sub(r"\s+", " ", scope)
        offset = 0
        for marker in markers:
            found = normalized.find(marker, offset)
            if found < 0:
                return False
            offset = found + len(marker)
        return True

    coordinator_scope = _named_brace_scope(
        coordinator_source,
        r"\bclass\s+NotificationPermissionSyncCoordinator\b",
    )
    if coordinator_scope is None:
        violations.append(
            Violation(
                coordinator_path,
                "Notification permission result owner coordinator is missing",
            )
        )
    else:
        normalized_scope = re.sub(r"\s+", " ", coordinator_scope)
        if "int _resultGeneration = 0" not in normalized_scope:
            violations.append(
                Violation(
                    coordinator_path,
                    "Notification permission result generation is missing",
                )
            )

        explicit_body = _dart_function_body(
            coordinator_scope,
            "void applyExplicitResult({",
        )
        if not ordered(
            explicit_body,
            (
                "_resultGeneration += 1",
                "_pendingSync?.complete()",
                "_pendingSync = null",
                "applyPermission(permission)",
            ),
        ):
            violations.append(
                Violation(
                    coordinator_path,
                    "Explicit notification permission must invalidate active "
                    "and retained observational owners before publishing",
                )
            )

        sync_body = _dart_function_body(
            coordinator_scope,
            "Future<void> sync({",
        )
        start_body = _dart_function_body(
            coordinator_scope,
            "void _startSync(",
        )
        run_body = _dart_function_body(
            coordinator_scope,
            "Future<void> _runSync(",
        )
        finish_body = _dart_function_body(
            coordinator_scope,
            "void _finishSync(",
        )
        if not ordered(
            sync_body,
            (
                "if (!isActive() || "
                "(_inProgress && !ensureFreshAfterActive))",
                "final request = _NotificationPermissionSyncRequest(",
                "generation: ++_resultGeneration",
                "if (_inProgress)",
                "_pendingSync?.complete()",
                "_pendingSync = request",
                "_startSync(request)",
                "return request.done",
            ),
        ):
            violations.append(
                Violation(
                    coordinator_path,
                    "Notification permission sync must suppress ordinary "
                    "duplicates but retain the latest explicit fresh read",
                )
            )
        if not ordered(
            start_body,
            (
                "if (!_accepts(request))",
                "request.complete()",
                "_inProgress = true",
                "unawaited(",
                "_runSync(request).then<void>(",
                "_finishSync(request)",
                "onError: (Object error, StackTrace stackTrace)",
                "_finishSync(request, error, stackTrace)",
            ),
        ):
            violations.append(
                Violation(
                    coordinator_path,
                    "Notification permission sync must start only its accepted "
                    "request and preserve unexpected publication failures",
                )
            )
        if not ordered(
            run_body,
            (
                "late final NotificationPermissionView permission",
                "permission = await request.loadStatus()",
                "catch (_)",
                "return",
                "if (!_accepts(request))",
                "request.applyPermission(permission)",
            ),
        ):
            violations.append(
                Violation(
                    coordinator_path,
                    "Notification permission status read must revalidate its "
                    "exact result generation and publish outside the "
                    "best-effort read catch",
                )
            )
        read_failure_scope = _named_brace_scope(
            run_body or "",
            r"\bcatch\s*\(_\)",
        )
        if (
            read_failure_scope is None
            or "applyPermission(" in read_failure_scope
        ):
            violations.append(
                Violation(
                    coordinator_path,
                    "Notification permission publication must not be caught "
                    "as a best-effort status-read failure",
                )
            )
        if not ordered(
            finish_body,
            (
                "_inProgress = false",
                "request.complete(error, stackTrace)",
                "final pending = _pendingSync",
                "_pendingSync = null",
                "if (pending != null)",
                "_startSync(pending)",
            ),
        ):
            violations.append(
                Violation(
                    coordinator_path,
                    "Notification permission completion must settle the "
                    "active result, including publication failure, before "
                    "draining the retained fresh read",
                )
            )
        for marker in (
            "final class _NotificationPermissionSyncRequest",
            "final int generation",
            "Future<void> get done => _completion.future",
            "void complete([Object? error, StackTrace? stackTrace])",
            "_completion.completeError(error, stackTrace)",
            "_NotificationPermissionSyncRequest? _pendingSync",
            "bool ensureFreshAfterActive = false",
            "request.isActive() && "
            "request.generation == _resultGeneration",
        ):
            if marker not in re.sub(r"\s+", " ", coordinator_source):
                violations.append(
                    Violation(
                        coordinator_path,
                        "Notification permission exact result owner is "
                        "missing: " + marker,
                    )
                )

    start_body = _dart_function_body(
        home_source,
        "Future<void> startTunnel({",
    )
    if start_body is None:
        violations.append(
            Violation(home_path, "Home Tunnel Start permission wiring is missing")
        )
    else:
        normalized_start = re.sub(r"\s+", " ", start_body)
        guard = normalized_start.find(
            "commandGeneration != _tunnelCommandGeneration"
        )
        publish = normalized_start.find(
            "_notificationPermissionSync.applyExplicitResult(",
            guard + 1,
        )
        permission = normalized_start.find(
            "permission: update.permission",
            publish + 1,
        )
        apply = normalized_start.find(
            "_notificationPermission = permission",
            permission + 1,
        )
        indexes = (guard, publish, permission, apply)
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    home_path,
                    "Home must publish accepted explicit permission through "
                    "the result owner coordinator",
                )
            )
        if "_notificationPermission = update.permission" in normalized_start:
            violations.append(
                Violation(
                    home_path,
                    "Home must not bypass the notification permission result "
                    "owner for an explicit request",
                )
            )

    sync_body = _dart_function_body(
        home_source,
        "Future<void> syncNotificationPermission({",
    )
    if sync_body is None:
        violations.append(
            Violation(home_path, "Home notification permission sync is missing")
        )
    else:
        normalized_sync = re.sub(r"\s+", " ", sync_body)
        for marker in (
            "_notificationPermissionSync.sync(",
            "loadStatus: _bridge.notificationPermissionStatus",
            "ensureFreshAfterActive: ensureFreshAfterActive",
            "_notificationPermission = permission",
        ):
            if marker not in normalized_sync:
                violations.append(
                    Violation(
                        home_path,
                        "Home notification permission status owner wiring is "
                        f"missing: {marker}",
                    )
                )
        if (
            "bool ensureFreshAfterActive = false"
            not in re.sub(r"\s+", " ", home_source)
        ):
            violations.append(
                Violation(
                    home_path,
                    "Home notification permission sync must expose the "
                    "explicit fresh-read intent",
                )
            )

    lifecycle_body = _dart_function_body(
        controller_source,
        "void handleLifecycle(",
    )
    if not ordered(
        lifecycle_body,
        (
            "if (state == 'resumed')",
            "syncNotificationPermission(ensureFreshAfterActive: true)",
        ),
    ):
        violations.append(
            Violation(
                controller_path,
                "Home resume must retain one fresh notification permission "
                "read behind any older active query",
            )
        )

    return violations


def check_platform_settings_result_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Keep settings callbacks from replacing a newer shared operation result."""

    coordinator_path = (
        repository
        / "ui/flutter/lib/diagnostics/platform_settings_coordinator.dart"
    )
    home_path = (
        repository / "ui/flutter/lib/home/home_controller_runtime_actions.dart"
    )
    controller_path = repository / "ui/flutter/lib/home/home_controller.dart"
    paths = (coordinator_path, home_path, controller_path)
    missing = [path for path in paths if not path.exists()]
    if missing:
        return [
            Violation(
                path,
                "Platform settings result owner boundary is missing",
            )
            for path in missing
        ]

    coordinator_source = coordinator_path.read_text(encoding="utf-8")
    home_source = home_path.read_text(encoding="utf-8")
    controller_source = controller_path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    coordinator_scope = _named_brace_scope(
        coordinator_source,
        r"\bclass\s+PlatformSettingsActionCoordinator\b",
    )
    if coordinator_scope is None:
        violations.append(
            Violation(
                coordinator_path,
                "Platform settings result owner coordinator is missing",
            )
        )
    else:
        normalized_scope = re.sub(r"\s+", " ", coordinator_scope)
        if "int _resultGeneration = 0" not in normalized_scope:
            violations.append(
                Violation(
                    coordinator_path,
                    "Platform settings result generation is missing",
                )
            )
        if "const PlatformSettingsActionCoordinator(" in normalized_scope:
            violations.append(
                Violation(
                    coordinator_path,
                    "Platform settings coordinator must own mutable result state",
                )
            )

        open_body = _dart_function_body(
            coordinator_scope,
            "Future<void> open({",
        )
        if open_body is None:
            violations.append(
                Violation(
                    coordinator_path,
                    "Platform settings result owner entry point is missing",
                )
            )
        else:
            normalized_open = re.sub(r"\s+", " ", open_body)
            capture = normalized_open.find(
                "final resultGeneration = ++_resultGeneration"
            )
            operation_capture = normalized_open.find(
                "final operationOwner = currentOperation()",
                capture + 1,
            )
            launch = normalized_open.find(
                "await openSettings()",
                operation_capture + 1,
            )
            failure_branch = normalized_open.find(
                "catch (error)",
                launch + 1,
            )
            failure_fence = normalized_open.find(
                "resultGeneration != _resultGeneration",
                failure_branch + 1,
            )
            failure_owner_fence = normalized_open.find(
                "!identical(currentOperation(), operationOwner)",
                failure_fence + 1,
            )
            failure_apply = normalized_open.find(
                "applyUpdate(",
                failure_owner_fence + 1,
            )
            failure_update = normalized_open.find(
                "platformSettingsFailedUpdate(",
                failure_apply + 1,
            )
            failure_owned_input = normalized_open.find(
                "current: operationOwner",
                failure_update + 1,
            )
            failure_return = normalized_open.find(
                "return",
                failure_owned_input + 1,
            )
            success_fence = normalized_open.find(
                "resultGeneration != _resultGeneration",
                failure_return + 1,
            )
            success_owner_fence = normalized_open.find(
                "!identical(currentOperation(), operationOwner)",
                success_fence + 1,
            )
            success_update = normalized_open.find(
                "platformSettingsOpenedUpdate(",
                success_owner_fence + 1,
            )
            success_owned_input = normalized_open.find(
                "current: operationOwner",
                success_update + 1,
            )
            success_apply = normalized_open.find(
                "applyUpdate(update)",
                success_owned_input + 1,
            )
            schedule = normalized_open.find(
                "scheduleNoticeDismiss()",
                success_apply + 1,
            )
            indexes = (
                capture,
                operation_capture,
                launch,
                failure_branch,
                failure_fence,
                failure_owner_fence,
                failure_apply,
                failure_update,
                failure_owned_input,
                failure_return,
                success_fence,
                success_owner_fence,
                success_update,
                success_owned_input,
                success_apply,
                schedule,
            )
            failure_scope = _named_brace_scope(
                open_body,
                r"\bcatch\s*\(error\)",
            )
            if (
                min(indexes) < 0
                or tuple(sorted(indexes)) != indexes
                or failure_scope is None
                or "platformSettingsOpenedUpdate(" in failure_scope
                or "applyUpdate(update)" in failure_scope
                or "scheduleNoticeDismiss()" in failure_scope
            ):
                violations.append(
                    Violation(
                        coordinator_path,
                        "Platform settings must capture the latest intent and "
                        "exact operation owner, catch only launch failure, "
                        "then publish success outside that catch",
                    )
                )

    normalized_home = re.sub(r"\s+", " ", home_source)
    for marker in (
        "Future<void> openAppSettings() => _openPlatformSettings(",
        "PlatformSettingsAction.appSettings",
        "Future<void> openBatteryOptimizationSettings() => "
        "_openPlatformSettings(",
        "PlatformSettingsAction.batteryOptimization",
        "return _platformSettingsAction.open(",
        "isActive: () => isActive",
        "applyUpdate: (update) => _commit(() => "
        "_operation = update.operation)",
    ):
        if marker not in normalized_home:
            violations.append(
                Violation(
                    home_path,
                    "Home platform settings result owner wiring is missing: "
                    f"{marker}",
                )
            )

    normalized_controller = re.sub(r"\s+", " ", controller_source)
    if (
        "final _platformSettingsAction = "
        "PlatformSettingsActionCoordinator()" not in normalized_controller
    ):
        violations.append(
            Violation(
                controller_path,
                "Home must retain one mutable platform settings result owner",
            )
        )
    if (
        "const PlatformSettingsActionCoordinator()"
        in normalized_controller
    ):
        violations.append(
            Violation(
                controller_path,
                "Home must not replace the mutable platform settings owner "
                "with a const coordinator",
            )
        )

    return violations


def check_imported_rules_toggle_intent_serialization_boundary(
    repository: Path,
) -> list[Violation]:
    """Serialize imported-rules intents before reading or mutating UI state."""

    coordinator_path = (
        repository
        / "ui/flutter/lib/rules/imported_rules_toggle_coordinator.dart"
    )
    home_path = (
        repository / "ui/flutter/lib/home/home_controller_runtime_actions.dart"
    )
    controller_path = repository / "ui/flutter/lib/home/home_controller.dart"
    paths = (coordinator_path, home_path, controller_path)
    missing = [path for path in paths if not path.exists()]
    if missing:
        return [
            Violation(
                path,
                "Imported rules toggle intent serialization boundary is missing",
            )
            for path in missing
        ]

    coordinator_source = coordinator_path.read_text(encoding="utf-8")
    home_source = home_path.read_text(encoding="utf-8")
    controller_source = controller_path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    action_scope = _named_brace_scope(
        coordinator_source,
        r"\bclass\s+ImportedRulesToggleActionCoordinator\b",
    )
    if action_scope is None:
        violations.append(
            Violation(
                coordinator_path,
                "Imported rules toggle action coordinator is missing",
            )
        )
    else:
        normalized_scope = re.sub(r"\s+", " ", action_scope)
        if "Future<void> _serialTail = Future<void>.value()" not in (
            normalized_scope
        ):
            violations.append(
                Violation(
                    coordinator_path,
                    "Imported rules toggle serial intent tail is missing",
                )
            )
        if "const ImportedRulesToggleActionCoordinator(" in normalized_scope:
            violations.append(
                Violation(
                    coordinator_path,
                    "Imported rules toggle action coordinator must own mutable "
                    "serialization state",
                )
            )

        public_body = _dart_function_body(
            action_scope,
            "Future<void> setSmartRouting({",
        )
        if public_body is None:
            violations.append(
                Violation(
                    coordinator_path,
                    "Imported rules toggle serialized entry point is missing",
                )
            )
        else:
            normalized_public = re.sub(r"\s+", " ", public_body)
            chain = normalized_public.find("final action = _serialTail.then(")
            execute = normalized_public.find(
                "_setSmartRoutingOnce(",
                chain + 1,
            )
            advance = normalized_public.find(
                "_serialTail = action.then<void>(",
                execute + 1,
            )
            absorb_error = normalized_public.find(
                "onError: (Object _, StackTrace __) {}",
                advance + 1,
            )
            result = normalized_public.find("return action", absorb_error + 1)
            indexes = (chain, execute, advance, absorb_error, result)
            if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
                violations.append(
                    Violation(
                        coordinator_path,
                        "Imported rules toggle must enqueue one intent, advance "
                        "the non-poisoning tail, and return that exact action",
                    )
                )
            for forbidden in ("currentValue()", "_toggle.apply("):
                if forbidden in normalized_public:
                    violations.append(
                        Violation(
                            coordinator_path,
                            "Imported rules toggle must not inspect or submit "
                            f"before its serialized turn: {forbidden}",
                        )
                    )

        once_body = _dart_function_body(
            action_scope,
            "Future<void> _setSmartRoutingOnce({",
        )
        if once_body is None:
            violations.append(
                Violation(
                    coordinator_path,
                    "Imported rules toggle serialized action body is missing",
                )
            )
        else:
            normalized_once = re.sub(r"\s+", " ", once_body)
            active_before = normalized_once.find("if (!isActive())")
            capture = normalized_once.find(
                "final previousValue = currentValue()",
                active_before + 1,
            )
            unchanged = normalized_once.find(
                "previousValue == requestedValue && "
                "!_toggle.hasPendingOutcome",
                capture + 1,
            )
            optimistic = normalized_once.find(
                "importedRulesToggleStartUpdate(",
                unchanged + 1,
            )
            submit = normalized_once.find(
                "final update = await _toggle.apply(",
                optimistic + 1,
            )
            active_after = normalized_once.find(
                "if (!isActive())",
                submit + 1,
            )
            apply = normalized_once.find(
                "applyUpdate(",
                active_after + 1,
            )
            finish = normalized_once.find(
                "importedRulesToggleFinishedUpdate(",
                apply + 1,
            )
            indexes = (
                active_before,
                capture,
                unchanged,
                optimistic,
                submit,
                active_after,
                apply,
                finish,
            )
            if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
                violations.append(
                    Violation(
                        coordinator_path,
                        "Imported rules toggle serialized turn must recheck "
                        "activity, capture current state, submit, apply, and "
                        "finish in order",
                    )
                )

    home_body = _dart_function_body(
        home_source,
        "Future<void> setSmartRouting(bool value)",
    )
    if home_body is None:
        violations.append(
            Violation(home_path, "Home imported rules toggle entry point is missing")
        )
    else:
        normalized_home = re.sub(r"\s+", " ", home_body)
        for marker in (
            "_guardTunnelAuthorityMutation()",
            "return _importedRulesToggleAction.setSmartRouting(",
            "currentValue: () => _smartRouting",
            "currentOperation: () => _operation",
            "isActive: () => isActive",
        ):
            if marker not in normalized_home:
                violations.append(
                    Violation(
                        home_path,
                        "Home imported rules toggle serialization wiring is "
                        f"missing: {marker}",
                    )
                )
        if "_toggle.apply(" in normalized_home:
            violations.append(
                Violation(
                    home_path,
                    "Home must not bypass imported rules toggle serialization",
                )
            )

    lifecycle_body = _dart_function_body(
        controller_source,
        "void handleLifecycle(String state)",
    )
    if lifecycle_body is None:
        violations.append(
            Violation(
                controller_path,
                "Home lifecycle pending-outcome recovery is missing",
            )
        )
    else:
        normalized_lifecycle = re.sub(r"\s+", " ", lifecycle_body)
        pending = normalized_lifecycle.find(
            "_importedRulesToggleAction.hasPendingOutcome"
        )
        recover = normalized_lifecycle.find(
            "unawaited(setSmartRouting(_smartRouting))",
            pending + 1,
        )
        if pending < 0 or recover < 0 or pending > recover:
            violations.append(
                Violation(
                    controller_path,
                    "Home lifecycle must route pending imported-rules "
                    "recovery through the serialized action",
                )
            )

    return violations


def check_imported_rules_toggle_operation_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Preserve newer operation presentation while applying Host toggle state."""

    coordinator_path = (
        repository
        / "ui/flutter/lib/rules/imported_rules_toggle_coordinator.dart"
    )
    state_path = (
        repository / "ui/flutter/lib/rules/imported_rules_toggle_state.dart"
    )
    home_path = (
        repository / "ui/flutter/lib/home/home_controller_runtime_actions.dart"
    )
    paths = (coordinator_path, state_path, home_path)
    missing = [path for path in paths if not path.exists()]
    if missing:
        return [
            Violation(
                path,
                "Imported rules toggle operation owner boundary is missing",
            )
            for path in missing
        ]

    coordinator_source = coordinator_path.read_text(encoding="utf-8")
    state_source = state_path.read_text(encoding="utf-8")
    home_source = home_path.read_text(encoding="utf-8")
    violations: list[Violation] = []

    action_scope = _named_brace_scope(
        coordinator_source,
        r"\bclass\s+ImportedRulesToggleActionCoordinator\b",
    )
    once_body = (
        None
        if action_scope is None
        else _dart_function_body(
            action_scope,
            "Future<void> _setSmartRoutingOnce({",
        )
    )
    if once_body is None:
        violations.append(
            Violation(
                coordinator_path,
                "Imported rules toggle operation owner entry point is missing",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", once_body)
        optimistic = normalized.find("importedRulesToggleStartUpdate(")
        operation_capture = normalized.find(
            "final operationOwner = currentOperation()",
            optimistic + 1,
        )
        finish_init = normalized.find(
            "var finishOwner = operationOwner",
            operation_capture + 1,
        )
        ownership_init = normalized.find(
            "var ownsOperation = true",
            finish_init + 1,
        )
        submit = normalized.find(
            "final update = await _toggle.apply(",
            ownership_init + 1,
        )
        owned_input = normalized.find(
            "current: operationOwner",
            submit + 1,
        )
        active_fence = normalized.find(
            "if (!isActive())",
            owned_input + 1,
        )
        owner_fence = normalized.find(
            "ownsOperation = identical(currentOperation(), operationOwner)",
            active_fence + 1,
        )
        result_apply = normalized.find(
            "applyUpdate(",
            owner_fence + 1,
        )
        preserve = normalized.find(
            "importedRulesTogglePreserveOperationUpdate(",
            result_apply + 1,
        )
        preserve_current = normalized.find(
            "current: currentOperation()",
            preserve + 1,
        )
        finish_capture = normalized.find(
            "finishOwner = currentOperation()",
            preserve_current + 1,
        )
        notice_fence = normalized.find(
            "if (ownsOperation && update.shouldDismissNotice)",
            finish_capture + 1,
        )
        schedule = normalized.find(
            "scheduleNoticeDismiss()",
            notice_fence + 1,
        )
        finally_branch = normalized.find("finally", schedule + 1)
        finish_fence = normalized.find(
            "ownsOperation && "
            "identical(currentOperation(), finishOwner)",
            finally_branch + 1,
        )
        finish_update = normalized.find(
            "importedRulesToggleFinishedUpdate(",
            finish_fence + 1,
        )
        finish_input = normalized.find(
            "current: finishOwner",
            finish_update + 1,
        )
        indexes = (
            optimistic,
            operation_capture,
            finish_init,
            ownership_init,
            submit,
            owned_input,
            active_fence,
            owner_fence,
            result_apply,
            preserve,
            preserve_current,
            finish_capture,
            notice_fence,
            schedule,
            finally_branch,
            finish_fence,
            finish_update,
            finish_input,
        )
        if min(indexes) < 0 or tuple(sorted(indexes)) != indexes:
            violations.append(
                Violation(
                    coordinator_path,
                    "Imported rules toggle must bind result presentation and "
                    "busy completion to the exact operation owner",
                )
            )

    preserve_body = _dart_function_body(
        state_source,
        "ImportedRulesToggleUiUpdate "
        "importedRulesTogglePreserveOperationUpdate({",
    )
    if preserve_body is None:
        violations.append(
            Violation(
                state_path,
                "Imported rules toggle stale-presentation rebase is missing",
            )
        )
    else:
        normalized = re.sub(r"\s+", " ", preserve_body)
        runtime_capture = normalized.find(
            "final runtimeMutation = result.runtimeMutation"
        )
        result = normalized.find(
            "return ImportedRulesToggleUiUpdate(",
            runtime_capture + 1,
        )
        value = normalized.find(
            "smartRouting: result.smartRouting",
            result + 1,
        )
        current_operation = normalized.find(
            "operation: current",
            value + 1,
        )
        reload = normalized.find(
            "reloadAttempted: runtimeMutation.reloadAttempted",
            current_operation + 1,
        )
        strip_notice = normalized.find(
            "notice: null",
            reload + 1,
        )
        tunnel_authority = normalized.find(
            "tunnelAction: runtimeMutation.tunnelAction",
            strip_notice + 1,
        )
        indexes = (
            runtime_capture,
            result,
            value,
            current_operation,
            reload,
            strip_notice,
            tunnel_authority,
        )
        if (
            min(indexes) < 0
            or tuple(sorted(indexes)) != indexes
            or "dismissNotice: true" in normalized
        ):
            violations.append(
                Violation(
                    state_path,
                    "Imported rules toggle stale result must retain Host value "
                    "and tunnel authority without stale operation messages",
                )
            )

    home_body = _dart_function_body(
        home_source,
        "Future<void> setSmartRouting(bool value)",
    )
    normalized_home = "" if home_body is None else re.sub(r"\s+", " ", home_body)
    for marker in (
        "currentOperation: () => _operation",
        "applyUpdate: (update) => _commit(() => "
        "_applyImportedRulesToggleUpdate(update))",
    ):
        if marker not in normalized_home:
            violations.append(
                Violation(
                    home_path,
                    "Home imported rules toggle operation owner wiring is "
                    f"missing: {marker}",
                )
            )

    return violations


def check_tunnel_recovery_confirmation_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Bind recovery mutation and result publication to exact owners."""

    coordinator_path = (
        repository
        / "ui/flutter/lib/diagnostics/tunnel_session_recovery_coordinator.dart"
    )
    if not coordinator_path.exists():
        return []
    source = coordinator_path.read_text(encoding="utf-8")
    normalized = re.sub(r"\s+", " ", source)
    violations: list[Violation] = []

    owner_scope = _named_brace_scope(
        source,
        r"\bclass\s+TunnelSessionRecoveryOwner\b",
    )
    if owner_scope is None:
        violations.append(
            Violation(
                coordinator_path,
                "Tunnel recovery confirmation owner model is missing",
            )
        )
    else:
        normalized_owner = re.sub(r"\s+", " ", owner_scope)
        for marker in (
            "lifecycle.state != TunnelLifecycleStateView.failed",
            "session is! CorruptTunnelSessionIdentityView",
            "session.snapshot == snapshot",
        ):
            if marker not in normalized_owner:
                violations.append(
                    Violation(
                        coordinator_path,
                        "Tunnel recovery confirmation owner invariant is "
                        f"missing: {marker}",
                    )
                )

    for marker in (
        "required TunnelSessionStatusProvider currentStatus",
        "required TunnelSessionRecoveryActiveChecker isActive",
        "final owner = TunnelSessionRecoveryOwner.capture(current)",
        "await confirm()",
        "final statusOwner = currentStatus()",
        "owner.matches(statusOwner)",
        "await recover(owner.snapshot)",
    ):
        if marker not in normalized:
            violations.append(
                Violation(
                    coordinator_path,
                    "Tunnel recovery must capture, revalidate, "
                    f"and forward its exact owner: {marker}",
                )
            )

    confirm_index = normalized.find("await confirm()")
    status_owner_index = normalized.find("final statusOwner = currentStatus()")
    match_index = normalized.find("owner.matches(statusOwner)")
    recover_index = normalized.find("await recover(owner.snapshot)")
    result_owner_checks = [
        match.start()
        for match in re.finditer(
            re.escape("identical(currentStatus(), statusOwner)"),
            normalized,
        )
    ]
    load_index = normalized.find("final status = await loadStatus()")
    validate_index = normalized.find(
        "status.lifecycle.state != TunnelLifecycleStateView.stopped"
    )
    apply_index = normalized.find("applyStatus(status)")
    if (
        min(confirm_index, status_owner_index, match_index, recover_index) < 0
        or not confirm_index < status_owner_index < match_index < recover_index
    ):
        violations.append(
            Violation(
                coordinator_path,
                "Tunnel recovery confirmation must revalidate before mutation",
            )
        )
    if (
        len(result_owner_checks) != 2
        or load_index < 0
        or recover_index < 0
        or not (
            recover_index
            < result_owner_checks[0]
            < load_index
            < result_owner_checks[1]
            < validate_index
            < apply_index
        )
    ):
        violations.append(
            Violation(
                coordinator_path,
                "Tunnel recovery result must retain its exact status owner "
                "before loading and publishing the stopped successor",
            )
        )
    if (
        validate_index < 0
        or apply_index < 0
        or validate_index > apply_index
    ):
        violations.append(
            Violation(
                coordinator_path,
                "Tunnel recovery must validate the stopped successor before "
                "publishing it",
            )
        )

    contracts: dict[str, tuple[tuple[str, ...], tuple[str, ...]]] = {
        "ui/flutter/lib/home/home_controller_tunnel_actions.dart": (
            (
                "currentStatus: () => _tunnelStatus",
                "recover: (expectedCorruptSnapshot) => "
                "_bridge.recoverTunnelSession(",
                "expectedCorruptSnapshot: expectedCorruptSnapshot",
            ),
            ("recover: _bridge.recoverTunnelSession",),
        ),
        "ui/flutter/lib/bridge/netpilot_bridge.dart": (
            (
                "required CorruptTunnelSnapshotView "
                "expectedCorruptSnapshot",
                "currentCorruptSnapshot != expectedCorruptSnapshot",
                "_hostControl.recoverTunnelSession(",
                "expectedCorruptSnapshot: expectedCorruptSnapshot",
            ),
            (),
        ),
        "ui/flutter/lib/bridge/host_control_coordinator.dart": (
            (
                "required CorruptTunnelSnapshotView "
                "expectedCorruptSnapshot",
                "corrupt != expectedCorruptSnapshot",
                "_client.recoverTunnelSession(",
                "expectedCorruptSnapshot: expectedCorruptSnapshot",
            ),
            (),
        ),
    }
    for relative, (required, forbidden) in contracts.items():
        path = repository / relative
        if not path.exists():
            violations.append(
                Violation(
                    path,
                    "Tunnel recovery confirmation owner binding is missing",
                )
            )
            continue
        contract_source = re.sub(
            r"\s+",
            " ",
            path.read_text(encoding="utf-8"),
        )
        for marker in required:
            if marker not in contract_source:
                violations.append(
                    Violation(
                        path,
                        "Tunnel recovery confirmation owner binding is "
                        f"missing: {marker}",
                    )
                )
        for marker in forbidden:
            if marker in contract_source:
                violations.append(
                    Violation(
                        path,
                        "Tunnel recovery must not rediscover the mutation "
                        f"owner after confirmation: {marker}",
                    )
                )

    home_path = (
        repository / "ui/flutter/lib/home/home_controller_tunnel_actions.dart"
    )
    if home_path.exists():
        home_source = home_path.read_text(encoding="utf-8")
        normalized_home = re.sub(r"\s+", " ", home_source)
        recovery_body = _dart_function_body(
            home_source,
            "Future<bool> _recoverTunnelSessionIfRequired(",
        )
        start_body = _dart_function_body(
            home_source,
            "Future<void> startTunnel({",
        )
        resolution_body = _dart_function_body(
            home_source,
            "Future<void> resolveTunnelFailure({",
        )
        normalized_recovery = (
            "" if recovery_body is None else re.sub(r"\s+", " ", recovery_body)
        )
        normalized_start = (
            "" if start_body is None else re.sub(r"\s+", " ", start_body)
        )
        normalized_resolution = (
            ""
            if resolution_body is None
            else re.sub(r"\s+", " ", resolution_body)
        )
        if "required bool Function() isCurrent" not in normalized_home:
            violations.append(
                Violation(
                    home_path,
                    "Home tunnel recovery status owner wiring is missing: "
                    "required bool Function() isCurrent",
                )
            )
        for marker in (
            "isActive: isCurrent",
            "recoveryRequired && recovered && isCurrent()",
        ):
            if marker not in normalized_recovery:
                violations.append(
                    Violation(
                        home_path,
                        "Home tunnel recovery status owner wiring is missing: "
                        f"{marker}",
                    )
                )
        start_owner_markers = (
            "_recoverTunnelSessionIfRequired( confirmRecovery,",
            "isCurrent: () => isActive && "
            "commandGeneration == _tunnelCommandGeneration",
        )
        for marker in start_owner_markers:
            if marker not in normalized_start:
                violations.append(
                    Violation(
                        home_path,
                        "Home Tunnel Start recovery command owner wiring is "
                        f"missing: {marker}",
                    )
                )
        resolution_owner_markers = (
            "final commandGeneration = ++_tunnelCommandGeneration",
            "_recoverTunnelSessionIfRequired( confirmRecovery,",
            "isCurrent: () => isActive && "
            "commandGeneration == _tunnelCommandGeneration",
        )
        for marker in resolution_owner_markers:
            if marker not in normalized_resolution:
                violations.append(
                    Violation(
                        home_path,
                        "Home explicit tunnel recovery command owner wiring is "
                        f"missing: {marker}",
                    )
                )
    return violations


def check_profile_workspace_snapshot_boundary(
    repository: Path,
) -> list[Violation]:
    """Keep catalog identity and compiled preview collections atomic."""

    path = repository / "ui/flutter/lib/profile/profile_workspace_state.dart"
    if not path.exists():
        return []
    source = path.read_text(encoding="utf-8")
    workspace_scope = _named_brace_scope(
        source,
        r"\bclass\s+ProfileWorkspaceSnapshot\b",
    )
    preview_scope = _named_brace_scope(
        source,
        r"\bclass\s+CompiledProfilePreview\b",
    )
    violations: list[Violation] = []
    if workspace_scope is None:
        violations.append(
            Violation(path, "profile workspace snapshot model is missing")
        )
    else:
        normalized = re.sub(r"\s+", " ", workspace_scope)
        required = (
            "required this.catalog",
            "final ProfileListView? catalog",
            "List<ProfileSummaryView> get profiles => "
            "catalog?.profiles ?? const []",
            "CoreStateVersionView? get catalogStateVersion => "
            "catalog?.stateVersion",
            "String get catalogActiveProfileId => "
            "catalog?.activeProfileId ?? ''",
        )
        for marker in required:
            if marker not in normalized:
                violations.append(
                    Violation(
                        path,
                        "profile workspace catalog snapshot invariant is missing: "
                        + marker,
                    )
                )
        constructor_end = workspace_scope.find(
            "const ProfileWorkspaceSnapshot.empty()"
        )
        constructor = (
            workspace_scope
            if constructor_end < 0
            else workspace_scope[:constructor_end]
        )
        for marker in (
            "required this.profiles",
            "this.catalogStateVersion",
            "this.catalogActiveProfileId",
        ):
            if marker in constructor:
                violations.append(
                    Violation(
                        path,
                        "profile workspace catalog identity is still split: "
                        + marker,
                    )
                )
    if preview_scope is None:
        violations.append(
            Violation(path, "compiled profile preview model is missing")
        )
    else:
        normalized = re.sub(r"\s+", " ", preview_scope)
        for marker in (
            "warnings = List<String>.unmodifiable(warnings)",
            "runtimeRules = "
            "List<CompiledRuntimeRuleView>.unmodifiable(runtimeRules)",
        ):
            if marker not in normalized:
                violations.append(
                    Violation(
                        path,
                        "compiled preview snapshot invariant is missing: "
                        + marker,
                    )
                )

    required_by_file = {
        "ui/flutter/lib/profile/profile_restore_coordinator.dart": (
            "return plan.workspace.catalog;",
        ),
        "ui/flutter/lib/profile/profile_workflow_coordinator.dart": (
            "final catalog = current.catalog;",
            "return catalog;",
        ),
        "ui/flutter/lib/home/home_controller_tunnel_actions.dart": (
            "_workspace = _workspace.clearPathProbe();",
        ),
    }
    for relative, markers in required_by_file.items():
        current_path = repository / relative
        if not current_path.exists():
            continue
        current_source = current_path.read_text(encoding="utf-8")
        for marker in markers:
            if marker not in current_source:
                violations.append(
                    Violation(
                        current_path,
                        "profile workspace catalog must remain typed across "
                        "transitions: " + marker,
                    )
                )
    return violations


def check_android_preflight_selected_device_boundary(
    repository: Path,
) -> list[Violation]:
    """Keep Android preflight selection bound to one fail-closed adb snapshot."""

    path = repository / "scripts/android-preflight.sh"
    if not path.exists():
        return []
    source = path.read_text(encoding="utf-8")
    violations: list[Violation] = []
    required = (
        '! "$ADB_SERIAL" =~ ^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$',
        'if ! run_capture_status "adb-devices.txt" "$ADB_BIN" devices -l; then',
        "mapfile -t device_records < <(",
        '"$OUT_DIR/adb-devices.txt"',
        'selected_device_adb_state="missing"',
        'if [[ "$selected_device_adb_state" != device ]]; then',
        "device_status=selected_device_not_online",
        (
            'run_capture_status "adb-selected-device-state.txt" '
            '"${ADB[@]}" get-state'
        ),
        'run_capture_status "adb-install.txt" "${ADB[@]}" install -r "$APK_PATH"',
        "device_status=selected_device_unreachable",
        (
            "selected_device_not_online) "
            'overall_status="blocked_selected_device_not_online"'
        ),
        (
            "selected_device_unreachable) "
            'overall_status="blocked_selected_device_unreachable"'
        ),
        '*) overall_status="blocked_unknown_device_status" ;;',
    )
    for marker in required:
        if marker not in source:
            violations.append(
                Violation(
                    path,
                    "Android preflight selected-device invariant is missing: "
                    + marker,
                )
            )

    forbidden = (
        'run_capture "adb-devices.txt" "$ADB_BIN" devices -l',
        '< <("$ADB_BIN" devices -l',
        '*) overall_status="host_ready" ;;',
    )
    for marker in forbidden:
        if marker in source:
            violations.append(
                Violation(
                    path,
                    "Android preflight selected-device boundary regressed: "
                    + marker,
                )
            )

    snapshot = source.find(
        'run_capture_status "adb-devices.txt" "$ADB_BIN" devices -l'
    )
    admission = source.find(
        'if [[ "$selected_device_adb_state" != device ]]; then'
    )
    probe = source.find(
        'run_capture_status "adb-selected-device-state.txt" '
        '"${ADB[@]}" get-state'
    )
    install = source.find(
        'run_capture_status "adb-install.txt" "${ADB[@]}" install -r "$APK_PATH"'
    )
    if (
        snapshot < 0
        or admission < 0
        or probe < 0
        or install < 0
        or not snapshot < admission < probe < install
    ):
        violations.append(
            Violation(
                path,
                "Android preflight must admit the exact selected serial and "
                "probe get-state before any install",
            )
        )
    return violations


def check_compiled_preview_owner_boundary(repository: Path) -> list[Violation]:
    """Keep compiled previews bound to one exact draft and Core snapshot."""

    violations: list[Violation] = []
    required_by_file = {
        "ui/flutter/lib/profile/profile_workspace_state.dart": (
            "compiledPreview.sourceStateVersion == runtimeConfig.stateVersion",
            "preview.baseProfileId != boundProfileId",
            "required String sourceName,",
            "required String? baseProfileContentSha256,",
        ),
        "ui/flutter/lib/diagnostics/diagnostic_export.dart": (
            "DiagnosticFlutterCompiledPreviewBindingV1",
            "DiagnosticFlutterCompiledPreviewBindingV1.exactBoundDraft",
            "DiagnosticFlutterCompiledPreviewCandidateV1",
            "DiagnosticCompiledPreviewSnapshotV1",
            "candidate.editorContentSha256 != contentSha256",
            "selectedProfile.contentSha256 != baseProfileContentSha256",
            "runtimeConfigSnapshot.stateVersion != sourceStateVersion",
            "validUntilUnixSeconds * 1000 <= captureCompletedUnixMs",
            "flutter_compiled_preview_context_unavailable",
            "diagnostics_flutter_compiled_preview_binding=",
            "diagnostics_flutter_compiled_preview_included=",
        ),
        "ui/flutter/lib/home/home_controller_runtime_actions.dart": (
            "DiagnosticFlutterCompiledPreviewCandidateV1(",
            "currentCompiledPreview: () => compiledPreviewCandidate,",
            "capture.compiledPreviewSnapshot?.warnings",
            "capture.compiledPreviewSnapshot?.runtimeRules",
            "capture.compiledPreviewSnapshot?.configHash",
        ),
    }
    for relative, markers in required_by_file.items():
        path = repository / relative
        if not path.exists():
            continue
        source = path.read_text(encoding="utf-8")
        for marker in markers:
            if marker not in source:
                violations.append(
                    Violation(
                        path,
                        "compiled preview exact-owner invariant is missing: " + marker,
                    )
                )

    action = repository / (
        "ui/flutter/lib/diagnostics/diagnostic_export_action_coordinator.dart"
    )
    if action.exists():
        source = action.read_text(encoding="utf-8")
        compiled_read = source.find(
            "final compiledPreviewSnapshot = currentCompiledPreview();"
        )
        start_listener = source.find("applyStart(startUpdate)")
        export_call = source.find("final result = await _exportDiagnostics(")
        forwarded = source.find(
            "compiledPreview: compiledPreviewSnapshot,",
            export_call + 1,
        )
        if (
            compiled_read < 0
            or start_listener < 0
            or export_call < 0
            or forwarded < 0
            or not (
                compiled_read
                < start_listener
                < export_call
                < forwarded
            )
        ):
            violations.append(
                Violation(
                    action,
                    "compiled preview candidate must be frozen before listeners and "
                    "forwarded unchanged to diagnostic capture",
                )
            )

    report_owner = repository / (
        "ui/flutter/lib/home/home_controller_runtime_actions.dart"
    )
    if report_owner.exists():
        source = report_owner.read_text(encoding="utf-8")
        for raw_access in (
            "workspaceSnapshot.compiledPreview.warnings",
            "workspaceSnapshot.compiledPreview.runtimeRules",
            "workspaceSnapshot.compiledPreview.hash",
            "compiledWarnings: compiledWarningsSnapshot",
            "compiledRuntimeRules: compiledRuntimeRulesSnapshot",
            "compiledConfigHash: compiledConfigHashSnapshot",
        ):
            if raw_access in source:
                violations.append(
                    Violation(
                        report_owner,
                        "diagnostic report must not consume raw compiled preview cache: "
                        + raw_access,
                    )
                )

    return violations


def check_diagnostic_profile_detail_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Keep diagnostic profile detail on a fresh, exact Core snapshot."""

    violations: list[Violation] = []
    required_by_file = {
        "ui/flutter/lib/diagnostics/diagnostic_export.dart": (
            "DiagnosticFlutterProfileCandidateV1",
            "DiagnosticFlutterProfileDetailBindingV1.exactCoreState",
            "DiagnosticProfileDetailSnapshotV1.fromDetail",
            "expectedContentSha256: profile.contentSha256",
            "minimumStateVersion: runtimeConfigSnapshot!.stateVersion",
            "detail.stateVersion != runtimeConfigSnapshot.stateVersion",
            "_diagnosticProfileDetailCoreBindingComplete(core, flutterContext)",
            "core.op110.stateVersion == detail.stateVersion",
            "core.op130.stateVersion == detail.stateVersion",
            "DiagnosticCoreCoverageV1.exactProfileDetail",
            "core_op130_unavailable",
            "..._diagnosticCoreOperationLines('op130', vector.core.op130)",
            "flutter_profile_detail_context_unavailable",
            "diagnostics_flutter_profile_detail_binding=",
            "diagnostics_flutter_profile_detail_included=",
        ),
        "ui/flutter/lib/diagnostics/diagnostic_export_coordinator.dart": (
            "required DiagnosticExportProfileDetailLoader loadProfileDetail,",
            "loadProfileDetail: _loadProfileDetail,",
        ),
        "ui/flutter/lib/home/home_controller_runtime_actions.dart": (
            "loadProfileDetail: _bridge.getProfileDetail,",
            "profile: capture.profileSnapshot,",
        ),
    }
    for relative, markers in required_by_file.items():
        path = repository / relative
        if not path.exists():
            continue
        source = path.read_text(encoding="utf-8")
        for marker in markers:
            if marker not in source:
                violations.append(
                    Violation(
                        path,
                        "diagnostic profile-detail exact-Core invariant is missing: "
                        + marker,
                    )
                )

    action = repository / (
        "ui/flutter/lib/diagnostics/diagnostic_export_action_coordinator.dart"
    )
    if action.exists():
        source = action.read_text(encoding="utf-8")
        profile_read = source.find(
            "final currentProfileSnapshot = currentProfile();"
        )
        candidate_freeze = source.find(
            "DiagnosticFlutterProfileCandidateV1.fromProfile("
        )
        start_listener = source.find("applyStart(startUpdate)")
        export_call = source.find("final result = await _exportDiagnostics(")
        forwarded = source.find("profile: profileSnapshot,", export_call + 1)
        if (
            profile_read < 0
            or candidate_freeze < 0
            or start_listener < 0
            or export_call < 0
            or forwarded < 0
            or not (
                profile_read
                < candidate_freeze
                < start_listener
                < export_call
                < forwarded
            )
        ):
            violations.append(
                Violation(
                    action,
                    "diagnostic profile owner must be copied before listeners and "
                    "forwarded without cached detail",
                )
            )

    capture = repository / "ui/flutter/lib/diagnostics/diagnostic_export.dart"
    if capture.exists():
        source = capture.read_text(encoding="utf-8")
        candidate_start = source.find(
            "final class DiagnosticFlutterProfileCandidateV1"
        )
        candidate_end = source.find(
            "/// The only parsed profile detail that report generation may consume.",
            candidate_start + 1,
        )
        candidate_source = (
            source[candidate_start:candidate_end]
            if candidate_start >= 0 and candidate_end > candidate_start
            else ""
        )
        for raw_field in (
            "final ProfileView ",
            "final ProfileDetailView ",
            "required this.profile,",
            "required this.profileDetail,",
        ):
            if raw_field in candidate_source:
                violations.append(
                    Violation(
                        capture,
                        "diagnostic profile candidate must not retain cached profile "
                        "detail: " + raw_field,
                    )
                )

        runtime_read = source.find(
            "final runtimeResult = await _loadDiagnosticRuntimeSnapshot("
        )
        detail_read = source.find(
            "profileDetailRead = await _captureDiagnosticPartition("
        )
        closing_host_read = source.find(
            "final tunnelStatusAfter = await loadTunnelStatus();"
        )
        if (
            runtime_read < 0
            or detail_read < 0
            or closing_host_read < 0
            or not runtime_read < detail_read < closing_host_read
        ):
            violations.append(
                Violation(
                    capture,
                    "diagnostic OP130 profile detail must follow OP110 and remain "
                    "inside the Host authority bracket",
                )
            )

    report_owner = repository / (
        "ui/flutter/lib/home/home_controller_runtime_actions.dart"
    )
    if report_owner.exists():
        source = report_owner.read_text(encoding="utf-8")
        report_start = source.find("buildReport: (capture)")
        report_end = source.find("maxObservations:", report_start + 1)
        report_source = (
            source[report_start:report_end]
            if report_start >= 0 and report_end > report_start
            else ""
        )
        for raw_access in (
            "profile: profileSnapshot",
            "profile: workspaceSnapshot.profile",
            "profile: _workspace.profile",
        ):
            if raw_access in report_source:
                violations.append(
                    Violation(
                        report_owner,
                        "diagnostic report must not consume cached profile detail: "
                        + raw_access,
                    )
                )

    return violations


def check_startup_self_test_owner_boundary(
    repository: Path,
) -> list[Violation]:
    """Keep startup self-test state and reports bound to one exact owner."""

    violations: list[Violation] = []
    required_by_file = {
        "ui/flutter/lib/diagnostics/startup_self_test_state.dart": (
            "final class StartupSelfTestOwnerV1",
            "final RuntimeEvidenceOwner runtimeOwner;",
            "final int controlPort;",
            "currentRuntimeEvidenceOwner(",
            "final sameRun = currentOwner == nextOwner;",
            "return currentKey == resultKey && currentOwner == resultOwner;",
        ),
        "ui/flutter/lib/diagnostics/startup_self_test_coordinator.dart": (
            "StartupSelfTestOwnerV1 owner,",
            "currentOwner: state.owner,",
            "runSelfTest(profile, update.key, update.owner!);",
            "resultOwner: owner,",
        ),
        "ui/flutter/lib/home/home_controller.dart": (
            "StartupSelfTestOwnerV1? _startupSelfTestOwner;",
            "owner: _startupSelfTestOwner,",
        ),
        "ui/flutter/lib/home/home_controller_tunnel_actions.dart": (
            "startupSelfTestResetUpdate(key: key)",
            "owner: owner,",
            "_startupSelfTestOwner = update.owner;",
            "startupSelfTestOwnerMatchesStatus(",
            "_assignStartupSelfTestState(startupSelfTestResetUpdate());",
        ),
        "ui/flutter/lib/diagnostics/diagnostic_export.dart": (
            "DiagnosticFlutterStartupSelfTestCandidateV1",
            "DiagnosticStartupSelfTestSnapshotV1",
            "final startupSelfTestOwnerBefore =",
            "final startupSelfTestOwnerAfter =",
            "candidateOwner != ownerBefore || candidateOwner != ownerAfter",
            "flutter_startup_self_test_context_unavailable",
            "diagnostics_flutter_startup_self_test_binding=",
            "diagnostics_flutter_startup_self_test_included=",
        ),
        "ui/flutter/lib/diagnostics/diagnostic_export_coordinator.dart": (
            "DiagnosticFlutterStartupSelfTestCandidateV1? startupSelfTest,",
            "startupSelfTest: startupSelfTest,",
        ),
        "ui/flutter/lib/home/home_controller_runtime_actions.dart": (
            "DiagnosticFlutterStartupSelfTestCandidateV1(",
            "currentStartupSelfTest: () => startupSelfTestCandidate,",
            "capture.startupSelfTestSnapshot?.outcome",
            "capture.startupSelfTestSnapshot?.error",
            "capture.startupSelfTestSnapshot?.attemptCount",
        ),
        "ui/flutter/lib/diagnostics/diagnostic_report.dart": (
            "final StartupSelfTestOutcome? startupSelfTestOutcome;",
            "startup_self_test_available=",
        ),
    }
    for relative, markers in required_by_file.items():
        path = repository / relative
        if not path.exists():
            continue
        source = path.read_text(encoding="utf-8")
        for marker in markers:
            if marker not in source:
                violations.append(
                    Violation(
                        path,
                        "startup self-test exact-owner invariant is missing: "
                        + marker,
                    )
                )

    action = repository / (
        "ui/flutter/lib/diagnostics/diagnostic_export_action_coordinator.dart"
    )
    if action.exists():
        source = action.read_text(encoding="utf-8")
        startup_read = source.find(
            "final startupSelfTestSnapshot = currentStartupSelfTest();"
        )
        start_listener = source.find("applyStart(startUpdate)")
        export_call = source.find("final result = await _exportDiagnostics(")
        forwarded = source.find(
            "startupSelfTest: startupSelfTestSnapshot,",
            export_call + 1,
        )
        if (
            startup_read < 0
            or start_listener < 0
            or export_call < 0
            or forwarded < 0
            or not startup_read < start_listener < export_call < forwarded
        ):
            violations.append(
                Violation(
                    action,
                    "startup self-test candidate must be frozen before listeners "
                    "and forwarded unchanged to diagnostic capture",
                )
            )

    report_owner = repository / (
        "ui/flutter/lib/home/home_controller_runtime_actions.dart"
    )
    if report_owner.exists():
        source = report_owner.read_text(encoding="utf-8")
        report_start = source.find("buildReport: (capture)")
        report_end = source.find("maxObservations:", report_start + 1)
        report_source = (
            source[report_start:report_end]
            if report_start >= 0 and report_end > report_start
            else ""
        )
        for raw_access in (
            "_startupSelfTestOutcome",
            "_startupSelfTestError",
            "_startupSelfTestAttemptCount",
            "startupSelfTestStateSnapshot.",
            "startupSelfTestCandidate.",
        ):
            if raw_access in report_source:
                violations.append(
                    Violation(
                        report_owner,
                        "diagnostic report must not consume raw startup self-test "
                        "cache: "
                        + raw_access,
                    )
                )

    return violations


def check_diagnostic_report_context_boundary(
    repository: Path,
) -> list[Violation]:
    """Keep report request, preferences, locale, clock, and permission capture-owned."""

    violations: list[Violation] = []
    required_by_file = {
        "ui/flutter/lib/app_strings.dart": (
            "final primaryTag = value.trim().toLowerCase().split('-').first;",
            "primaryTag == 'en'",
        ),
        "ui/flutter/lib/diagnostics/diagnostic_export.dart": (
            "final class DiagnosticExportRequestContextV1",
            "required this.requestContext,",
            "DiagnosticHostPreferencesBindingV1.stableWithinHostBracket",
            "DiagnosticReportLanguageBindingV1.stableHostPreferences",
            "DiagnosticReportLanguageBindingV1.deterministicFallback",
            "beforeValue.generation != afterValue.generation",
            "DiagnosticNotificationPermissionBindingV1.freshPointRead",
            "hostPreferencesSnapshot.smartRouting != previewSmartRouting",
            "String get reportLanguageTag =>",
            "appLanguageFromCode(hostPreferencesSnapshot?.language ?? 'en').code",
            "int get reportGeneratedAtUnixMs => "
            "captureVector.captureCompletedUnixMs",
            "DiagnosticReportRenderContextV1 get reportRenderContext =>",
            "evidenceLevel: requestContext.evidenceLevel,",
            "runtimeObservationExportLimit: requestContext.maxObservations,",
            "runtimeMetricSampleExportLimit: requestContext.maxMetricSamples,",
            "final evidenceLevel = capture.requestContext.evidenceLevel;",
            "host_preferences_context_unavailable",
            "notification_permission_context_unavailable",
            "diagnostics_export_request_context=capture_owned_v1",
            "diagnostics_export_request_evidence_level=",
            "diagnostics_export_request_observation_limit=",
            "diagnostics_export_request_metric_sample_limit=",
            "diagnostics_host_preferences_binding=",
            "diagnostics_host_preferences_included=",
            "diagnostics_report_language_binding=",
            "diagnostics_report_language_tag=",
            "diagnostics_report_clock_source=capture_completed_unix_ms",
            "diagnostics_notification_permission_binding=",
            "diagnostics_notification_permission_included=",
        ),
        "ui/flutter/lib/diagnostics/diagnostic_export_coordinator.dart": (
            "required DiagnosticExportUiPreferencesLoader loadUiPreferences,",
            "required DiagnosticExportNotificationPermissionLoader",
            "loadUiPreferences: _loadUiPreferences,",
            "loadNotificationPermission: _loadNotificationPermission,",
            "diagnosticExportFileName(",
            "bundle.capture.reportGeneratedAt",
        ),
        "ui/flutter/lib/home/home_controller_runtime_actions.dart": (
            "loadUiPreferences: _bridge.loadUiPreferences,",
            "loadNotificationPermission: _bridge.notificationPermissionStatus,",
            "renderContext: capture.reportRenderContext,",
            "final smartRouting = diagnosticSmartRoutingAuthority(",
            "runtimeConfig: capture.runtimeConfigSnapshot,",
            "hostPreference: capture.hostPreferencesSnapshot?.smartRouting,",
            "smartRouting: smartRouting.enabled,",
            "smartRoutingAuthority: smartRouting.source,",
            "capture.notificationPermissionSnapshot?.toView()",
        ),
        "ui/flutter/lib/diagnostics/diagnostic_smart_routing_authority.dart": (
            "routingPolicy?.authoritative == true",
            "enabled: routingPolicy!.dynamicRulesEnabled!,",
            "source: 'core_routing_policy',",
            "if (hostPreference != null)",
            "source: 'host_preferences',",
            "enabled: frozenUiValue,",
            "source: 'frozen_ui_snapshot',",
        ),
        "ui/flutter/lib/home/home_page_presenter.dart": (
            "controller.exportDiagnostics(evidenceLevel: evidenceLevel)",
        ),
        "ui/flutter/lib/diagnostics/diagnostic_report.dart": (
            "final class DiagnosticReportRenderContextV1",
            "languageTag != strings.language.code",
            "diagnostic report export limits must be non-negative",
            "diagnostic report generation time must be positive",
            "required this.renderContext,",
            "final bool? smartRouting;",
            "final String smartRoutingAuthority;",
            "smart_routing_available=",
            "smart_routing_authority=",
            "effective_rule_stack_available=",
        ),
        "ui/flutter/lib/diagnostics/diagnostic_findings.dart": (
            "required bool? smartRouting,",
            "if (smartRouting == false)",
            "if (smartRouting == true &&",
        ),
    }
    for relative, markers in required_by_file.items():
        path = repository / relative
        if not path.exists():
            continue
        source = path.read_text(encoding="utf-8")
        for marker in markers:
            if marker not in source:
                violations.append(
                    Violation(
                        path,
                        "diagnostic report-context invariant is missing: " + marker,
                    )
                )

    capture = repository / "ui/flutter/lib/diagnostics/diagnostic_export.dart"
    if capture.exists():
        source = capture.read_text(encoding="utf-8")
        request_context = source.find(
            "final requestContext = DiagnosticExportRequestContextV1("
        )
        tunnel_before = source.find(
            "final tunnelStatusBefore = await loadTunnelStatus();"
        )
        preferences_before = source.find("preferencesBefore =")
        preferences_after = source.find("preferencesAfter =")
        tunnel_after = source.find(
            "final tunnelStatusAfter = await loadTunnelStatus();"
        )
        if (
            request_context < 0
            or tunnel_before < 0
            or preferences_before < 0
            or preferences_after < 0
            or tunnel_after < 0
            or not (
                request_context
                < tunnel_before
                < preferences_before
                < preferences_after
                < tunnel_after
            )
        ):
            violations.append(
                Violation(
                    capture,
                    "diagnostic request context must freeze before the Host "
                    "authority bracket, and Host preferences must be read twice "
                    "inside the tunnel authority bracket",
                )
            )

        declaration = re.search(
            r"String\s+buildDiagnosticExportText\s*\(\{(?P<parameters>.*?)"
            r"\}\)\s*\{",
            source,
            re.DOTALL,
        )
        parameters = (
            declaration.group("parameters") if declaration is not None else ""
        )
        if (
            "required DiagnosticExportCapture capture" not in parameters
            or "DiagnosticExportEvidenceLevel evidenceLevel" in parameters
        ):
            violations.append(
                Violation(
                    capture,
                    "diagnostic export envelope must derive privacy policy from "
                    "the capture-owned request context",
                )
            )

    report_owner = repository / (
        "ui/flutter/lib/home/home_controller_runtime_actions.dart"
    )
    if report_owner.exists():
        source = report_owner.read_text(encoding="utf-8")
        report_start = source.find("buildReport: (capture)")
        report_end = source.find("maxObservations:", report_start + 1)
        report_source = (
            source[report_start:report_end]
            if report_start >= 0 and report_end > report_start
            else ""
        )
        for raw_access in (
            "smartRouting: smartRoutingSnapshot",
            "smartRouting: _smartRouting",
            "notificationPermission: notificationPermissionSnapshot",
            "notificationPermission: _notificationPermission",
            "capture.hostPreferencesSnapshot?.smartRouting ??",
            "capture.notificationPermissionSnapshot?.toView() ??",
            "AppStrings strings",
            "t: strings",
            "DateTime.now(",
            "exportEvidenceLevel: evidenceLevel",
            "runtimeObservationExportLimit: _runtimeExportObservationLimit",
            "runtimeMetricSampleExportLimit: _runtimeExportMetricSampleLimit",
            "generatedAtIso:",
            "nowSeconds:",
        ):
            if raw_access in report_source:
                violations.append(
                    Violation(
                        report_owner,
                        "diagnostic report must not fall back to raw UI context: "
                        + raw_access,
                    )
                )

    report = repository / "ui/flutter/lib/diagnostics/diagnostic_report.dart"
    if report.exists():
        source = report.read_text(encoding="utf-8")
        for raw_context in (
            "required this.t,",
            "required this.exportEvidenceLevel,",
            "this.generatedAtIso =",
            "this.nowSeconds =",
            "DateTime.now(",
        ):
            if raw_context in source:
                violations.append(
                    Violation(
                        report,
                        "diagnostic report must not restore a split or live render "
                        "context: " + raw_context,
                    )
                )

    return violations


def check_typed_activity_request_boundary(repository: Path) -> list[Violation]:
    """Keep OP207/OP208/OP210/OP211 typed and preserve Activity lifecycle fences."""

    violations: list[Violation] = []
    for relative, tokens in ACTIVITY_REQUEST_LEGACY_TOKENS.items():
        path = repository / relative
        if not path.exists():
            continue
        source = path.read_text(encoding="utf-8")
        for token in tokens:
            if token in source:
                violations.append(
                    Violation(path, f"retired OP207/OP208/OP210/OP211 legacy token returned: {token}")
                )

    production_roots = (
        repository / "ui/flutter/android/app/src/main/kotlin",
        repository / "ui/flutter/lib",
    )
    for root in production_roots:
        if not root.exists():
            continue
        suffix = "*.kt" if root.name == "kotlin" else "*.dart"
        for path in root.rglob(suffix):
            source = path.read_text(encoding="utf-8")
            for token in (
                "MethodChannel",
                "NetPilotBridgeTransport",
                "_invokeOrMock",
                "decodeBridgeData",
            ):
                if token in source:
                    violations.append(
                        Violation(
                            path,
                            f"production business bridge must not restore legacy {token}",
                        )
                    )

    activity = repository / ANDROID_PLATFORM_STATE_PRODUCTION_ROOT
    if activity.exists():
        source = activity.read_text(encoding="utf-8")
        attach = source.find("AndroidNetpilotActivityRequestProcessRuntime.attachActivity(this)")
        framework_create = source.find("super.onCreate(savedInstanceState)")
        activity_required = (
            "activityRequestLifecycle?.onResume()",
            "activityRequestLifecycle?.onPause()",
            "activityRequestLifecycle?.detach()",
            "AndroidActivityRequestFrameworkLauncher.NOTIFICATION_PERMISSION_REQUEST_CODE",
            "AndroidActivityRequestFrameworkLauncher.DIAGNOSTICS_EXPORT_REQUEST_CODE",
            "AndroidActivityRequestFrameworkLauncher.PROFILE_FILE_REQUEST_CODE",
            "AndroidNetpilotActivityRequestProcessRuntime.submitDiagnosticsExportWrite(",
            "AndroidNetpilotActivityRequestProcessRuntime.submitProfileFileRead(",
        )
        for marker in activity_required:
            if marker not in source:
                violations.append(
                    Violation(activity, f"typed Activity request marker is missing: {marker}")
                )
        composition = repository / ANDROID_PLATFORM_STATE_COMPOSITION_ROOT
        composition_source = (
            composition.read_text(encoding="utf-8") if composition.exists() else ""
        )
        for marker in (
            "activityRequestOperations = AndroidTypedControlV1ActivityRequestOperations(",
            "AndroidFrameworkNotificationPermissionStatusSource(activity)",
        ):
            if marker not in composition_source:
                violations.append(
                    Violation(composition, f"typed Activity request marker is missing: {marker}")
                )
        if attach < 0 or framework_create < 0 or attach > framework_create:
            violations.append(
                Violation(
                    activity,
                    "Activity request broker must attach before FlutterActivity super.onCreate",
                )
            )
        if source.count("activityRequestLifecycle?.onPause()") != 1:
            violations.append(
                Violation(activity, "Activity request pause callback must be wired exactly once")
            )

    bridge = repository / "ui/flutter/lib/bridge/netpilot_bridge.dart"
    if bridge.exists():
        source = bridge.read_text(encoding="utf-8")
        for signature in (
            "Future<NotificationPermissionView> ensureNotificationPermission()",
            "Future<void> openAppSettings()",
            "Future<void> openBatteryOptimizationSettings()",
            "Future<ExportDiagnosticsResultView> exportDiagnostics(",
            "Future<PickedProfileView?> pickProfileFile()",
        ):
            body = _dart_function_body(source, signature)
            if body is None or "_controlV1Client" not in body or "_invokeOrMock" in body:
                violations.append(
                    Violation(bridge, f"{signature} must use typed control.v1 without fallback")
                )
    client = repository / "ui/flutter/lib/bridge/control_v1_client.dart"
    if client.exists():
        source = client.read_text(encoding="utf-8")
        if "OPERATION_EXPORT_DIAGNOSTICS" not in source:
            violations.append(
                Violation(client, "typed control.v1 negotiation must require OP210 diagnostics export")
            )
        if "OPERATION_PICK_PROFILE_FILE" not in source:
            violations.append(
                Violation(client, "typed control.v1 negotiation must require OP211 profile picker")
            )
        for marker in (
            "ownedResponseBytes?.fillRange(0, ownedResponseBytes.length, 0)",
            "if (ownsRequestBytes)",
            "requestBytes.fillRange(0, requestBytes.length, 0)",
        ):
            if marker not in source:
                violations.append(
                    Violation(client, f"control.v1 owned transport buffer scrub is missing: {marker}")
                )

    broker = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
        "AndroidActivityRequestBroker.kt"
    )
    if broker.exists():
        source = broker.read_text(encoding="utf-8")
        for marker in (
            "AndroidActivityRequestLimits.EXPIRED_RECEIPT_RETENTION_MS",
            "records.values.toList().forEach { record -> removeRecordLocked(record, force = true) }",
            "private fun removeRecordLocked(",
        ):
            if marker not in source:
                violations.append(
                    Violation(broker, f"Activity request bounded retention marker is missing: {marker}")
                )

    framework = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
        "AndroidFrameworkActivityRequestRuntime.kt"
    )
    if framework.exists():
        source = framework.read_text(encoding="utf-8")
        for marker in (
            "AndroidBoundedProfileFileReadExecutor()",
            "CancellationSignal()",
            "AndroidProfileFileReadCancellation(document::cancel)",
            "openAssetFileDescriptor(source, \"r\", cancellationSignal)",
            "internal object AndroidProfileFilePickerIntentCodec",
            "type = \"*/*\"",
            "\"application/octet-stream\"",
            "mimeTypesForSdk(sdkInt: Int)",
            "sdkInt == Build.VERSION_CODES.Q",
            "AndroidProfileFilePickerIntentCodec.create()",
        ):
            if marker not in source:
                violations.append(
                    Violation(framework, f"bounded OP211 provider read marker is missing: {marker}")
                )
        if 'type = "text/*"' in source or 'type = "text/plain"' in source:
            violations.append(
                Violation(
                    framework,
                    "OP211 profile picker must use */* when EXTRA_MIME_TYPES contains disjoint types",
                )
            )
        for marker in (
            "AndroidDiagnosticsExportAsyncOwner(",
            "AndroidDiagnosticsExportIoCoordinator(",
            "owner = diagnosticsExportOwner",
        ):
            if marker not in source:
                violations.append(
                    Violation(
                        framework,
                        f"bounded OP210 diagnostics writer owner marker is missing: {marker}",
                    )
                )
        for forbidden in (
            "Executors.newSingleThreadExecutor",
            "diagnosticsExportExecutor",
            "AndroidDiagnosticsExportWriteExecutor",
        ):
            if forbidden in source:
                violations.append(
                    Violation(
                        framework,
                        f"OP210 diagnostics writes must not restore accepted-never-run executor: {forbidden}",
                    )
                )

        diagnostics_owner = framework.with_name("AndroidDiagnosticsExportAsyncOwner.kt")
        if not diagnostics_owner.exists():
            violations.append(
                Violation(
                    diagnostics_owner,
                    "process-owned bounded OP210 diagnostics writer owner is missing",
                )
            )
        else:
            owner_source = diagnostics_owner.read_text(encoding="utf-8")
            for marker in (
                "capacity: Int = DEFAULT_CAPACITY",
                "installStartDeadline(task)",
                "installTotalDeadline(task)",
                "AndroidDiagnosticsExportTerminalKind.TimedOutOutcomeUnknown",
                "execution.recoverAfterUnresponsiveTask(attempt)",
                "lateCompletionCount += 1",
                "AndroidDiagnosticsExportAdmission.Accepted",
                "AndroidDiagnosticsExportAdmission.Rejected",
            ):
                if marker not in owner_source:
                    violations.append(
                        Violation(
                            diagnostics_owner,
                            f"bounded OP210 diagnostics writer invariant is missing: {marker}",
                        )
                    )

    host = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
        "AndroidControlV1HostCoordinator.kt"
    )
    if host.exists():
        source = host.read_text(encoding="utf-8")
        for marker in (
            "dispatchRequestBytes?.fill(0)",
            "response.fill(0)",
            "pendingRequest.clearRequestBytes()",
            "cancelAndAwait(DEADLINE_CANCELLATION_TIMEOUT_MS)",
            "dispatchPendingReply(",
            "replyOwner.dispatch(",
            "replyOwner.seal()",
        ):
            if marker not in source:
                violations.append(
                    Violation(host, f"Android control.v1 owned buffer scrub is missing: {marker}")
                )
        for forbidden in (
            "pendingRequest.replyOnce(",
            ".cancelAndAwait()",
            "cancelAndAwait(Long.MAX_VALUE)",
        ):
            if forbidden in source:
                violations.append(
                    Violation(
                        host,
                        "Android control.v1 reply path restored an unbounded/direct callback: "
                        + forbidden,
                    )
                )

        reply_owner = host.with_name("AndroidControlV1ReplyOwner.kt")
        if not reply_owner.exists():
            violations.append(
                Violation(reply_owner, "bounded Android control.v1 reply owner is missing")
            )
        else:
            owner_source = reply_owner.read_text(encoding="utf-8")
            for marker in (
                "class AndroidControlV1ReplyOwner(",
                "tasks.size.toLong()",
                "AndroidControlV1ReplyTerminalKind.StartDeadlineExceeded",
                "AndroidControlV1ReplyTerminalKind.RunningDeadlineExceededOutcomeUnknown",
                "execution.recoverAfterNeverStartedTask(plan.recoveryTask)",
                "execution.recoverAfterUnresponsiveTask(plan.runningTask)",
                "state = AndroidControlV1ReplyOwnerState.Poisoned",
                "recordLateCompletionLocked(task, failure)",
                "handle.cancelAndAwait(DEADLINE_CANCELLATION_TIMEOUT_MS)",
                "maxLiveRetiredLanes = 1",
            ):
                if marker not in owner_source:
                    violations.append(
                        Violation(
                            reply_owner,
                            f"bounded Android control.v1 reply invariant is missing: {marker}",
                        )
                    )

    deadline_lanes = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
        "AndroidBoundedAsyncLanes.kt"
    )
    if deadline_lanes.exists():
        lanes_source = deadline_lanes.read_text(encoding="utf-8")
        for forbidden in ("fun cancelAndAwait()", "cancelAndAwait(Long.MAX_VALUE)"):
            if forbidden in lanes_source:
                violations.append(
                    Violation(
                        deadline_lanes,
                        "bounded deadline handles must not expose an infinite cancellation path: "
                        + forbidden,
                    )
                )
    return violations


def check_android_activity_async_owners(repository: Path) -> list[Violation]:
    """Keep Activity permission and UI telemetry delegates exactly owned and deadline bounded."""

    android = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android"
    )
    owner = android / "AndroidActivityAsyncOwner.kt"
    lanes = android / "AndroidBoundedAsyncLanes.kt"
    permission = android / "AndroidPlatformActivityVpnPermissionLifecycleCoordinator.kt"
    telemetry = android / "UiTelemetrySink.kt"
    composition = android / "AndroidMainActivityComposition.kt"
    diagnostics = android / "AndroidActivityDiagnostics.kt"
    required = {
        owner: (
            "class AndroidActivityAsyncOwner(",
            "data class AndroidActivityAsyncTicket(",
            "val ownerGeneration: Long",
            "val claimID: Long",
            "val subjectGeneration: Long",
            "AndroidActivityAsyncTerminalKind.StartDeadlineExceeded",
            "AndroidActivityAsyncTerminalKind.RunningDeadlineExceededOutcomeUnknown",
            "execution.recoverAfterNeverStartedTask(task)",
            "execution.recoverAfterUnresponsiveTask(task)",
            "recordLateCompletionLocked(task, failure)",
            "state = AndroidActivityAsyncOwnerState.Poisoned",
            "queueCapacity = 1",
            "maxLiveRetiredLanes = 1",
            "AndroidBoundedDeadlineLane(",
        ),
        lanes: (
            "fun recoverAfterNeverStartedTask(",
            "rotateCurrentLocked()",
        ),
        permission: (
            "private val asyncOwner: AndroidActivityAsyncOwner",
            "private data class WorkClaim(",
            "session.activeClaim == claim",
            "sessionForClaimLocked(generation, claim)",
            "AndroidActivityAsyncTerminalKind.RunningDeadlineExceededOutcomeUnknown",
            "asyncOwner.scheduleWake(delayMs, action)",
        ),
        telemetry: (
            "private val asyncOwner: AndroidActivityAsyncOwner",
            "private var activeDrainClaim: Long?",
            "private var activeDrainTicket: AndroidActivityAsyncTicket?",
            "name = \"ui-telemetry-active-delegate\"",
            "private fun onDrainTerminal(",
            "asyncOwner.snapshot().state != AndroidActivityAsyncOwnerState.Open",
            "internal fun snapshot(): AndroidActivityAsyncOwnerSnapshot",
        ),
        composition: (
            "private val closeVpnPermissionLifecycle: () -> Unit",
            "closeVpnPermissionLifecycle = vpnPermissionLifecycle::close",
        ),
        diagnostics: (
            "uiTelemetryOwner = captureNullable",
            "telemetryLane.snapshot()",
        ),
    }
    violations: list[Violation] = []
    for path, markers in required.items():
        if not path.exists():
            violations.append(Violation(path, "Android Activity async owner source is missing"))
            continue
        source = _mask_kotlin_non_code(path.read_text(encoding="utf-8"), mask_literals=False)
        for marker in markers:
            if marker not in source:
                violations.append(
                    Violation(path, f"Android Activity async owner invariant is missing: {marker}")
                )

    forbidden = {
        permission: (
            "import java.util.concurrent.Executor",
            "executor.execute",
        ),
        telemetry: (
            "Executors.newSingleThreadExecutor",
            "ExecutorService",
            "executor.execute",
            "asyncStatusMap",
        ),
        composition: (
            "vpnPermissionExecutor",
            "Executors.newSingleThreadScheduledExecutor",
        ),
    }
    for path, markers in forbidden.items():
        if not path.exists():
            continue
        source = _mask_kotlin_non_code(path.read_text(encoding="utf-8"))
        for marker in markers:
            if marker in source:
                violations.append(
                    Violation(
                        path,
                        f"Android Activity async owner must not restore unowned executor: {marker}",
                    )
                )
    return violations


def check_android_vpn_service_ingress(repository: Path) -> list[Violation]:
    """Keep raw Service starts outside foreground, admission, Authority, and main-thread waits."""

    path = repository / ANDROID_VPN_SERVICE_SOURCE
    if not path.exists():
        return []
    source = path.read_text(encoding="utf-8")
    violations: list[Violation] = []
    framework_start_path = repository / ANDROID_VPN_SERVICE_FRAMEWORK_START_SOURCE

    for marker in (
        "AndroidVpnServiceStartEntry",
        "AndroidVpnServiceStartIngressDecision",
        "androidVpnServiceStartEntry",
        "androidVpnServiceStartIngress",
    ):
        if marker in source:
            violations.append(
                Violation(
                    path,
                    "Android VPN Service must not restore action-only ingress: " + marker,
                )
            )

    for marker in (
        "AndroidPlatformNativeServiceIntentCodec.decode(",
        "AndroidPlatformNativeServiceIntentCodec.decodeStart(",
        "AndroidPlatformNativeServiceIntentCodec.requireRecoveryWake(",
        "handleDurableNativeServiceIntent(",
        "handleDurableRecoveryServiceIntent(",
    ):
        if marker in source:
            violations.append(
                Violation(
                    path,
                    "Android VPN Service must not parse a raw Intent after validated ingress: " + marker,
                )
            )

    on_start = _kotlin_function_body(source, "override fun onStartCommand")
    if on_start is None:
        violations.append(Violation(path, "Android VPN Service onStartCommand is missing"))
        return violations
    validation_call = "androidVpnServiceFrameworkStartEnvelope(intent)"
    validation = on_start.find(validation_call)
    acknowledgement = on_start.find("withAndroidVpnFrameworkForegroundAcknowledged(")
    async_submit = on_start.find("enqueueDurableServiceStart(")
    if validation < 0 or on_start.count(validation_call) != 1:
        violations.append(
            Violation(
                path,
                "Android VPN Service onStartCommand must cross exactly one unified framework "
                "start-envelope validation boundary",
            )
        )
    if len(re.findall(r"\bintent\b", _mask_kotlin_non_code(on_start))) != 1:
        violations.append(
            Violation(
                path,
                "Android VPN Service onStartCommand raw Intent must be consumed exactly once by "
                "the unified validation boundary",
            )
        )
    if acknowledgement < 0:
        violations.append(
            Violation(path, "Android VPN Service foreground acknowledgement is missing")
        )
    acknowledgement_calls = _kotlin_call_argument_lists(
        on_start,
        "withAndroidVpnFrameworkForegroundAcknowledged",
    )
    acknowledges_exact_validated_start = (
        len(acknowledgement_calls) == 1
        and any(
            _normalized_kotlin_code(argument) == "validatedStart = validatedStart"
            for argument in acknowledgement_calls[0][1]
        )
    )
    if not acknowledges_exact_validated_start:
        violations.append(
            Violation(
                path,
                "Android VPN Service foreground acknowledgement must consume the exact unified "
                "validated start envelope",
            )
        )
    acknowledged_envelope_provenance = False
    if len(acknowledgement_calls) == 1:
        after_acknowledgement = next(
            (
                _normalized_kotlin_code(argument)
                for argument in acknowledgement_calls[0][1]
                if _normalized_kotlin_code(argument).startswith(
                    "afterAcknowledgement = { envelope ->"
                )
            ),
            None,
        )
        if after_acknowledgement is not None:
            command = (
                "val command = DurableServiceStartCommand(startId, envelope, notificationStart, verifiedFrameworkStart)"
            )
            submit = "enqueueDurableServiceStart(command)"
            return_evidence = (
                "AndroidVpnServiceStartReturnEvidence.ForegroundAcknowledged(envelope)"
            )
            acknowledged_envelope_provenance = (
                after_acknowledgement.count(command) == 1
                and after_acknowledgement.count(submit) == 1
                and after_acknowledgement.count(return_evidence) == 1
                and after_acknowledgement.find(command)
                < after_acknowledgement.find(submit)
                < after_acknowledgement.find(return_evidence)
            )
    if not acknowledged_envelope_provenance:
        violations.append(
            Violation(
                path,
                "Android VPN Service async command and sticky return evidence must preserve the "
                "exact acknowledged envelope",
            )
        )
    if async_submit < 0:
        violations.append(
            Violation(path, "Android VPN Service must asynchronously submit its validated start")
        )
    if not (0 <= validation < acknowledgement < async_submit):
        violations.append(
            Violation(
                path,
                "Android VPN Service must validate before foreground acknowledgement and async submit",
            )
        )
    expected_malformed_boundary = _normalized_kotlin_code(
        """
        val validatedStart = try {
            validatePostUnlockWake(androidVpnServiceFrameworkStartEnvelope(intent))
        } catch (failure: Throwable) {
            val preservedDurableOwner =
                rejectMalformedServiceStartBeforeForeground(startId, failure)
            return@ingress AndroidVpnServiceStartReturnModeInterception.select(
                androidVpnServiceStartReturnMode(
                    AndroidVpnServiceStartReturnEvidence.RejectedBeforeValidation(
                        preservedDurableOwner,
                    ),
                ),
            ).frameworkStartResult()
        }
        """
    )
    if expected_malformed_boundary not in _normalized_kotlin_code(on_start):
        violations.append(
            Violation(
                path,
                "Android VPN Service malformed callback must reject before foreground through "
                "owner-preserving typed return evidence",
            )
        )
    if not framework_start_path.exists():
        violations.append(
            Violation(
                framework_start_path,
                "Android VPN Service unified framework start-envelope validator is missing",
            )
        )
    else:
        framework_start_source = framework_start_path.read_text(encoding="utf-8")
        framework_start_masked = _mask_kotlin_non_code(framework_start_source)
        signature = re.compile(
            r"\binternal\s+fun\s+androidVpnServiceFrameworkStartEnvelope\s*"
            r"\(\s*intent\s*:\s*Intent\s*\?\s*,?\s*\)\s*:\s*"
            r"AndroidPlatformNativeServiceValidatedStartEnvelope\s*\{"
        )
        declarations = re.findall(
            r"\bfun\s+androidVpnServiceFrameworkStartEnvelope\s*\(",
            framework_start_masked,
        )
        framework_start_body = _kotlin_named_function_body(
            framework_start_source,
            "androidVpnServiceFrameworkStartEnvelope",
        )
        expected_framework_start_body = _normalized_kotlin_code(
            """
            if (intent == null) {
                return AndroidPlatformNativeServiceValidatedStartEnvelope.FrameworkStickyRecovery
            }
            return AndroidPlatformNativeServiceIntentCodec.decodeStart(intent)
            """
        )
        if (
            len(declarations) != 1
            or signature.search(framework_start_masked) is None
            or framework_start_body is None
            or _normalized_kotlin_code(framework_start_body)
            != expected_framework_start_body
        ):
            violations.append(
                Violation(
                    framework_start_path,
                    "Android VPN Service framework start boundary must map only a null Intent to "
                    "authority-only sticky recovery and exact-decode every non-null Intent",
                )
            )
    durable_admission_path = repository / ANDROID_VPN_SERVICE_DURABLE_ADMISSION_SOURCE
    framework_start_root = repository / ANDROID_TUNNEL_SOURCE_ROOT / "kotlin"
    if framework_start_root.exists():
        shadow_pattern = re.compile(
            r"\b(?:fun\s+androidVpnServiceFrameworkStartEnvelope\s*\(|"
            r"(?:val|var)\s+androidVpnServiceFrameworkStartEnvelope\b|"
            r"as\s+androidVpnServiceFrameworkStartEnvelope\b)"
        )
        return_policy_shadow_pattern = re.compile(
            r"\b(?:fun\s+androidVpnServiceStartReturnMode\s*\(|"
            r"(?:val|var)\s+androidVpnServiceStartReturnMode\b|"
            r"as\s+androidVpnServiceStartReturnMode\b)"
        )
        for candidate in framework_start_root.rglob("*.kt"):
            candidate_code = _mask_kotlin_non_code(candidate.read_text(encoding="utf-8"))
            if candidate != framework_start_path and shadow_pattern.search(candidate_code):
                violations.append(
                    Violation(
                        candidate,
                        "Android VPN Service unified framework start validator must not be "
                        "shadowed outside its canonical boundary",
                    )
                )
            if (
                candidate != durable_admission_path
                and return_policy_shadow_pattern.search(candidate_code)
            ):
                violations.append(
                    Violation(
                        candidate,
                        "Android VPN Service typed restart return policy must not be shadowed "
                        "outside its canonical boundary",
                    )
                )
    if not durable_admission_path.exists():
        violations.append(
            Violation(
                durable_admission_path,
                "Android VPN Service typed restart return policy is missing",
            )
        )
    else:
        durable_admission_source = durable_admission_path.read_text(encoding="utf-8")
        durable_admission_code = _normalized_kotlin_code(durable_admission_source)
        expected_return_policy = _normalized_kotlin_code(
            """
            internal fun androidVpnServiceStartReturnMode(
                evidence: AndroidVpnServiceStartReturnEvidence,
            ): AndroidVpnServiceStartReturnMode = when (evidence) {
                is AndroidVpnServiceStartReturnEvidence.RejectedBeforeValidation ->
                    evidence.preservedDurableOwner.toStartReturnMode()
                is AndroidVpnServiceStartReturnEvidence.ForegroundAcknowledgementFailed ->
                    evidence.preservedDurableOwner.toStartReturnMode()
                is AndroidVpnServiceStartReturnEvidence.ForegroundAcknowledged ->
                    AndroidVpnServiceStartReturnMode.Sticky
            }
            """
        )
        expected_owner_projection = _normalized_kotlin_code(
            """
            private fun Boolean.toStartReturnMode(): AndroidVpnServiceStartReturnMode =
                if (this) AndroidVpnServiceStartReturnMode.Sticky
                else AndroidVpnServiceStartReturnMode.NotSticky
            """
        )
        if (
            expected_return_policy not in durable_admission_code
            or expected_owner_projection not in durable_admission_code
        ):
            violations.append(
                Violation(
                    durable_admission_path,
                    "Android VPN Service rejected callback may retain sticky mode only from a "
                    "preserved durable owner",
                )
            )
    reject_malformed = _kotlin_function_body(
        source,
        "private fun rejectMalformedServiceStartBeforeForeground",
    )
    reject_malformed_valid = False
    if reject_malformed is not None:
        reject_malformed_code = _normalized_kotlin_code(reject_malformed)
        owner_fact = _normalized_kotlin_code(
            """
            val preservedDurableOwner = durableAdmission.withOpen {
                durableLogicalCleanup.hasForegroundStart()
            } == true
            """
        )
        owner_branch = "if (preservedDurableOwner) {"
        stop_fence = "durableStartIdFence.stopUnvalidatedIfLatest(startId)"
        owner_fact_at = reject_malformed_code.find(owner_fact)
        owner_branch_at = reject_malformed_code.find(owner_branch)
        return_true_at = reject_malformed_code.find("return true")
        stop_fence_at = reject_malformed_code.find(stop_fence)
        return_false_at = reject_malformed_code.find("return false")
        reject_malformed_valid = (
            reject_malformed_code.count(owner_fact) == 1
            and reject_malformed_code.count(owner_branch) == 1
            and reject_malformed_code.count("return true") == 1
            and reject_malformed_code.count(stop_fence) == 1
            and reject_malformed_code.count("return false") == 1
            and 0
            <= owner_fact_at
            < owner_branch_at
            < return_true_at
            < stop_fence_at
            < return_false_at
        )
    if not reject_malformed_valid:
        violations.append(
            Violation(
                path,
                "Android VPN Service malformed callback must preserve only a proven foreground "
                "owner and stop an owner-free latest unvalidated start",
            )
        )
    for marker in ANDROID_VPN_SERVICE_INGRESS_PROTECTED_MARKERS:
        if marker in on_start:
            violations.append(
                Violation(
                    path,
                    "Android VPN Service main thread must not perform or wait on " + marker,
                )
            )

    if re.search(
        r"private fun enqueueDurableServiceStart[\s\S]{0,500}"
        r"AndroidNetpilotTunnelTransitions\.dispatch",
        source,
    ) is None:
        violations.append(
            Violation(path, "Android VPN Service validated start must use transition actor dispatch")
        )
    actor_handler = _kotlin_function_body(source, "private fun handleDurableServiceStartOnActor")
    if actor_handler is None:
        violations.append(Violation(path, "Android VPN Service actor start handler is missing"))
    else:
        admission_calls = _kotlin_call_argument_lists(
            actor_handler,
            "notificationStartCoordinator.admitServiceStart",
        )
        typed_admission = any(
            {
                _normalized_kotlin_code(argument)
                for argument in arguments
            }
            >= {
                "isCurrentService = activeService === this",
                "startID = command.startId",
                "source = command.envelope.durableStartSource()",
            }
            for _, arguments in admission_calls
        )
        if not typed_admission:
            violations.append(
                Violation(
                    path,
                    "Android VPN Service actor start handler must retain coordinator-serialized, "
                    "typed, source-aware durable admission for the exact command start ID",
                )
            )
        dispatch_calls = _kotlin_call_argument_lists(
            actor_handler,
            "handleDurableDispatchOnActor",
        )
        recovery_calls = _kotlin_call_argument_lists(
            actor_handler,
            "durableRecoveryStartOwner.admitOrJoin",
        )
        notification_calls = _kotlin_call_argument_lists(
            actor_handler,
            "handleNotificationStopOnActor",
        )
        exact_dispatch = [
            [_normalized_kotlin_code(argument) for argument in arguments]
            for _, arguments in dispatch_calls
        ] == [["envelope.ticket", "ownerLease", "command.startId"]]
        exact_recovery = len(recovery_calls) == 2 and {
            tuple(_normalized_kotlin_code(argument) for argument in arguments)
            for _, arguments in recovery_calls
        } == {
            ("command.startId", "envelope.takeoverRequestGeneration"),
            ("command.startId",),
        }
        exact_notification = [
            {_normalized_kotlin_code(argument) for argument in arguments}
            for _, arguments in notification_calls
        ] == [
            {
                "command = command",
                "target = envelope.target",
                "ownerLease = ownerLease",
                "admission = admission",
            }
        ]
        if not (exact_dispatch and exact_recovery and exact_notification):
            violations.append(
                Violation(
                    path,
                    "Android VPN Service actor effects must derive only from the exact validated "
                    "dispatch, recovery, sticky, or notification envelope",
                )
            )
        for marker in (
            "supersedeDurableRecoveryForDispatch()",
            "durableRecoveryStartOwner.admitOrJoin(",
            "envelope.takeoverRequestGeneration",
            "AndroidPlatformNativeServiceValidatedStartEnvelope.DurableDispatch",
            "AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery",
        ):
            if marker not in actor_handler:
                violations.append(
                    Violation(path, "Android VPN Service actor start handler must retain " + marker)
                )
    for signature in ("override fun onDestroy", "override fun onRevoke"):
        teardown = _kotlin_function_body(source, signature)
        if teardown is None or "durableAdmission.close()" not in teardown:
            violations.append(
                Violation(
                    path,
                    "Android VPN Service teardown must close queued admission in " + signature,
                )
            )
    on_destroy = _kotlin_function_body(source, "override fun onDestroy")
    if on_destroy is None or "scheduleUnadmittedForegroundCleanup(reason)" not in on_destroy:
        violations.append(
            Violation(
                path,
                "Android VPN Service destruction must schedule unadmitted foreground cleanup",
            )
        )

    # An unqualified advertisement can expose lockdown on SDKs that cannot verify system consent.
    # Restrict the positive capability to API 29+ and require the production owner-free Start path.
    manifest = repository / "ui/flutter/android/app/src/main/AndroidManifest.xml"
    if manifest.exists():
        try:
            application = ET.parse(manifest).getroot().find("application")
        except ET.ParseError as error:
            violations.append(Violation(manifest, f"Android manifest is not valid XML: {error}"))
        else:
            services = [] if application is None else application.findall("service")
            vpn_service = next(
                (
                    service
                    for service in services
                    if service.get(f"{{{ANDROID_NAMESPACE}}}name")
                    in {".NetpilotVpnService", "app.netpilot.android.NetpilotVpnService"}
                ),
                None,
            )
            always_on = None
            if vpn_service is not None:
                always_on = next(
                    (
                        metadata.get(f"{{{ANDROID_NAMESPACE}}}value")
                        for metadata in vpn_service.findall("meta-data")
                        if metadata.get(f"{{{ANDROID_NAMESPACE}}}name")
                        == "android.net.VpnService.SUPPORTS_ALWAYS_ON"
                    ),
                    None,
                )
            verified_always_on = False
            if always_on == "@bool/netpilot_vpn_supports_always_on" and vpn_service is not None:
                boot_receiver = next(
                    (
                        receiver
                        for receiver in application.findall("receiver")
                        if receiver.get(f"{{{ANDROID_NAMESPACE}}}name") == ".AndroidAlwaysOnBootReceiver"
                    ),
                    None,
                )
                res = manifest.parent / "res"
                try:
                    actual = tuple(
                        ET.parse(res / values / "vpn_capabilities.xml").getroot().findtext(
                            "bool[@name='netpilot_vpn_supports_always_on']"
                        )
                        for values in ("values", "values-v29")
                    )
                    bootstrap = (path.parent / "AndroidFrameworkAlwaysOnStart.kt").read_text(encoding="utf-8")
                except (OSError, ET.ParseError):
                    pass
                else:
                    verified_always_on = (
                        actual == ("false", "true")
                        and vpn_service.get(f"{{{ANDROID_NAMESPACE}}}exported") == "false"
                        and vpn_service.get(f"{{{ANDROID_NAMESPACE}}}permission")
                        == "android.permission.BIND_VPN_SERVICE"
                        and "envelope.alwaysOnStartSource" in source
                        and "stageFrameworkAlwaysOn(attempt, authority, alwaysOnRequest)" in source
                        and "takeUnless { start.redelivered || start.retry }" in source
                        and "alwaysOnBootWake.consume() || !hasCurrentAndroidAlwaysOnMode()" in source
                        and "canUseAndroidAlwaysOnBoot(this) && !platformOwnershipFence.isRevoked()" in source
                        and "AndroidControlV1PlatformHostMutationOperations(hostMutations::executeFrameworkStart)" in source
                        and "VpnService.prepare(" not in source
                        and "ownerFreeForFrameworkAlwaysOn()" in source
                        and "starter.startFromFramework(" in bootstrap
                        and "nowElapsedMs - receivedElapsedMs <= FRESHNESS_MS" in bootstrap
                        and "ownerFree() && frameworkAdmissionCurrent()" in bootstrap
                        and "AndroidPlatformStoppedRuntimeRecoveryPolicy.ownerFreeStopped(this)" in bootstrap
                        and boot_receiver is not None
                        and all(
                            boot_receiver.get(f"{{{ANDROID_NAMESPACE}}}{flag}") == "false"
                            for flag in ("enabled", "exported", "directBootAware")
                        )
                        and [
                            action.get(f"{{{ANDROID_NAMESPACE}}}name")
                            for action in boot_receiver.findall("intent-filter/action")
                        ] == ["android.intent.action.BOOT_COMPLETED"]
                    )
            if always_on != "false" and not verified_always_on:
                violations.append(
                    Violation(
                        manifest,
                        "Android VPN Service must opt out of always-on unless API 29+ system entry can "
                        "author a typed Start from owner-free Authority and the boot fallback is private",
                    )
                )
    return violations


def check_android_durable_recovery_takeover(repository: Path) -> list[Violation]:
    """Keep cold native recovery in one acknowledged foreground Service generation."""

    violations: list[Violation] = []
    wake = repository / ANDROID_DURABLE_RECOVERY_WAKE_SOURCE
    takeover = repository / ANDROID_DURABLE_RECOVERY_TAKEOVER_SOURCE
    start_owner = repository / ANDROID_VPN_SERVICE_RECOVERY_START_OWNER_SOURCE
    service = repository / ANDROID_VPN_SERVICE_SOURCE
    pump = repository / ANDROID_OUTBOX_PUMP_SOURCE

    if pump.exists():
        source = pump.read_text(encoding="utf-8")
        for marker in (
            "data class AndroidPlatformOutboxClaimLeasePolicy",
            "PRODUCTION_DEFAULT_LEASE_DURATION_MS = 60_000L",
            "PRODUCTION_NATIVE_LEASE_DURATION_MS = 120_000L",
            "AndroidPlatformNativeServiceDispatchTicketPolicy.isNativeKind(kind)",
            "claimLeasePolicy.durationMs(ticket.kind)",
        ):
            if marker not in source:
                violations.append(
                    Violation(pump, "kind-aware native claim lease budget is missing " + marker)
                )

    if wake.exists():
        source = wake.read_text(encoding="utf-8")
        worker_marker = "class AndroidPlatformDurableRecoveryWakeWorker"
        if worker_marker not in source:
            violations.append(Violation(wake, "durable recovery Worker is missing"))
        else:
            native_body = source.split(worker_marker, 1)[1].split(
                "private fun reconcileDecisionCacheExpiry", 1
            )[0]
            for marker in (
                "AndroidDurableRecoveryForegroundTakeoverClient(",
                "AndroidPlatformNativeServiceIntentCodec.createRecovery(",
                "request.generation",
                "applicationContext.startForegroundService(intent)",
                "launchAndAwaitAcknowledgementSession()",
                "client.awaitRecoveryPass(",
                "AndroidDurableRecoveryForegroundPassOutcome.Completed",
                "resultAfterRecoveryPass(target)",
            ):
                if marker not in native_body:
                    violations.append(
                        Violation(wake, "native recovery takeover is missing " + marker)
                    )
            post_pass = _kotlin_function_body(
                source,
                "private fun resultAfterRecoveryPass",
            )
            if post_pass is None:
                violations.append(
                    Violation(wake, "native recovery post-pass Authority observation is missing")
                )
            else:
                for marker in (
                    "AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()",
                    "snapshotAuthority()",
                    "durableRecoveryObligations()",
                    "AndroidPlatformDurableRecoveryWakePostPassPolicy.decide(target, obligations)",
                    "AndroidPlatformDurableRecoveryWakePostPassDecision.Converged",
                    "AndroidPlatformDurableRecoveryWakePostPassDecision.Retry",
                    "AndroidPlatformDurableRecoveryWakePostPassDecision.InvalidTarget",
                ):
                    if marker not in post_pass:
                        violations.append(
                            Violation(
                                wake,
                                "native recovery post-pass Authority observation is missing "
                                + marker,
                            )
                        )
            for marker in (
                "when (AndroidPlatformDurableRecoveryWakePolicy.decide(target, obligations))",
                "obligations.singleOrNull { it.effectID == target.effectID }",
                "?: return AndroidPlatformDurableRecoveryWakeDecision.Converged",
                "if (obligation.state.terminal)",
            ):
                if marker not in source:
                    violations.append(
                        Violation(
                            wake,
                            "native recovery post-pass terminal-or-absent policy is missing "
                            + marker,
                        )
                    )
            for forbidden in (
                "AndroidNetpilotPlatformStateProcessRuntime.acquire(",
                "recoverDurableAuthorityNow",
                "ensureIdleNativeRuntimeRecoveryObligation",
            ):
                if forbidden in native_body:
                    violations.append(
                        Violation(
                            wake,
                            "native recovery Worker must not cold acquire or mutate: " + forbidden,
                        )
                    )
        for marker in (
            "sdkInt >= Build.VERSION_CODES.S",
            "OneTimePurpose.ExactEffect",
            "request.initialDelayMs == 0L",
            "builder.setExpedited(OutOfQuotaPolicy.RUN_AS_NON_EXPEDITED_WORK_REQUEST)",
            "ownerFreeWakeConfirmed",
            "synchronized(ownerFreeWakeLock)",
        ):
            if marker not in source:
                violations.append(
                    Violation(wake, "exact durable recovery expedited policy is missing " + marker)
                )

    if takeover.exists():
        source = takeover.read_text(encoding="utf-8")
        for marker in (
            "registerRequest()",
            "launcher.launch(request)",
            "awaitAcknowledgement(request, timeoutNanos)",
            "fun awaitRecoveryPass(",
            "recoveryPassAdvanced.awaitNanos(remainingNanos)",
            "AndroidDurableRecoveryForegroundPassOutcome.Completed",
            "AndroidDurableRecoveryForegroundPassOutcome.FailedOutcomeUnknown",
            "fun acknowledgeRecoveryTakeoverEstablished(",
            "AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Covered",
            "AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Unknown",
            "requestGeneration > acknowledgedThroughGeneration",
            "acknowledgementAdvanced.awaitNanos(remainingNanos)",
            "Thread.currentThread().interrupt()",
        ):
            if marker not in source:
                violations.append(
                    Violation(takeover, "bounded recovery takeover is missing " + marker)
                )
        if "awaitUninterruptibly" in source:
            violations.append(
                Violation(takeover, "recovery takeover must never wait uninterruptibly")
            )

    if not start_owner.exists():
        violations.append(Violation(start_owner, "durable recovery start owner is missing"))
    else:
        source = start_owner.read_text(encoding="utf-8")
        for marker in (
            "fun admitOrJoin(",
            "AndroidVpnServiceDurableRecoveryStartAdmission.Joined(active)",
            "fun reserveInitialActor(",
            "fun beginActor(",
            "fun acknowledgeJoined(",
            "fun deferToHandler(",
            "fun promoteHandler(",
            "fun settleRunning(",
            "fun snapshot(",
            "fun supersedeForDispatch()",
            "generationFence.isCurrent(session.serviceStartGeneration)",
            "pendingTakeoverRequests.maxOrNull()",
            "pendingTakeoverRequests.removeAll",
            "AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.Pending",
        ):
            if marker not in source:
                violations.append(
                    Violation(start_owner, "durable recovery start coalescing is missing " + marker)
                )
        if "abortCurrentOnUnexpectedFailure" in source:
            violations.append(
                Violation(
                    start_owner,
                    "durable recovery faults must settle an exact lease, not a whole session",
                )
            )
        session_declaration = source.split(
            "/** Result of joining a recovery callback", 1
        )[0]
        if "var latestStartId" in session_declaration:
            violations.append(
                Violation(
                    start_owner,
                    "durable recovery latest start ID must be owned by the start-owner monitor",
                )
            )

    if service.exists():
        source = service.read_text(encoding="utf-8")
        on_start = _kotlin_function_body(source, "override fun onStartCommand") or ""
        if "acknowledgeRecoveryTakeoverEstablished(" in on_start:
            violations.append(
                Violation(service, "recovery takeover cannot be acknowledged on Service ingress")
            )
        recovery = _kotlin_function_body(source, "private fun handleDurableRecoveryOnActor")
        if recovery is None:
            violations.append(Violation(service, "durable recovery actor handler is missing"))
        else:
            snapshot = recovery.find("durableRecoveryStartOwner.snapshot(startSession)")
            acquire = recovery.find("acquireDurableServiceComposition(startId)")
            reserve = recovery.find("reserveInitialActor(startSession)")
            first_step = recovery.find("dispatchDurableRecoveryPreAttachTick(attempt, actorToken)")
            if not (0 <= snapshot < acquire < reserve < first_step):
                violations.append(
                    Violation(
                        service,
                        "recovery takeover must reserve exactly one actor continuation after "
                        "composition acquisition",
                    )
                )
        for forbidden in (
            "durableRecoveryStandbyGeneration",
            "standbyGeneration",
            "advanceDurableRecoveryStandbyGeneration",
            "startSession.latestStartId",
        ):
            if forbidden in source:
                violations.append(
                    Violation(
                        service,
                        "durable recovery must use exact owner state instead of duplicate state: "
                        + forbidden,
                    )
                )
        pre_attach = _kotlin_function_body(
            source,
            "private fun runDurableRecoveryPreAttachTickOnActor",
        )
        if pre_attach is None:
            violations.append(Violation(service, "durable recovery actor continuation is missing"))
        else:
            begin = pre_attach.find("durableRecoveryStartOwner.beginActor(actorToken)")
            running_guard = pre_attach.find("guardDurableRecoveryActorContinuation(")
            bounded = pre_attach.find(
                "acknowledgeRecoveryTakeoverEstablished(requestGeneration)"
            )
            exact_running = pre_attach.find(
                "isCurrentDurableRecoveryRunning(attempt, runningLease)"
            )
            if not (0 <= begin < running_guard < bounded < exact_running):
                violations.append(
                    Violation(
                        service,
                        "recovery takeover acknowledgement must run inside the exact running-lease "
                        "guard",
                    )
                )
        complete = _kotlin_function_body(
            source,
            "private fun completeDurableRecoveryOnActor",
        )
        if complete is None:
            violations.append(Violation(service, "durable recovery phase completion is missing"))
        else:
            advance = complete.find("durableRecoveryStartOwner.continueRunning(")
            standby_guard = complete.find(
                "guardDurableRecoveryActorContinuation(",
                max(advance, 0),
            )
            guarded_lease = complete.find("runningLease = standbyLease", max(advance, 0))
            record = complete.find("recordEvent(", max(advance, 0))
            if not (0 <= advance < standby_guard <= guarded_lease < record):
                violations.append(
                    Violation(
                        service,
                        "standby phase must guard its new exact running lease before fallible work",
                    )
                )
        standby = _kotlin_function_body(
            source,
            "private fun runDurableRecoveryStandbyOnActor",
        )
        if standby is None:
            violations.append(Violation(service, "durable recovery standby continuation is missing"))
        else:
            begin = standby.find("durableRecoveryStartOwner.beginActor(actorToken)")
            running_guard = standby.find("guardDurableRecoveryActorContinuation(")
            evaluation = standby.find("evaluateDurableRecoveryStandbyFailClosed(")
            if not (0 <= begin < running_guard < evaluation):
                violations.append(
                    Violation(
                        service,
                        "standby evaluation must run inside the exact running-lease guard",
                    )
                )
        fail_running = _kotlin_function_body(
            source,
            "private fun failDurableRecoveryAttempt",
        )
        if fail_running is None:
            violations.append(Violation(service, "exact running recovery failure path is missing"))
        else:
            settle = fail_running.find("durableRecoveryStartOwner.settleRunning(runningLease)")
            retire_attempt = fail_running.find("activeDurableRecoveryAttempt.compareAndSet")
            fail_intent = fail_running.find("failDurableIntent(startId, message, failure)")
            if not (0 <= settle < retire_attempt < fail_intent):
                violations.append(
                    Violation(
                        service,
                        "recovery failure must settle exact Running before attempt retirement and "
                        "durable failure publication",
                    )
                )
        if "internal fun guardDurableRecoveryRunningLease(" not in source:
            violations.append(
                Violation(service, "durable recovery exact running-lease guard is missing")
            )
        joined = _kotlin_function_body(source, "private fun joinDurableRecoveryOnActor")
        if joined is None:
            violations.append(Violation(service, "durable recovery join handler is missing"))
        else:
            for marker in (
                "durableRecoveryStartOwner.acknowledgeJoined(startSession)",
                "acknowledgeRecoveryTakeoverEstablished(requestGeneration)",
            ):
                if marker not in joined:
                    violations.append(
                        Violation(service, "joined durable recovery must retain " + marker)
                    )
            for forbidden in (
                "dispatchDurableRecoveryPreAttachTick(",
                "scheduleDurableRecoveryPreAttachTick(",
                "scheduleDurableRecoveryStandbyCheck(",
            ):
                if forbidden in joined:
                    violations.append(
                        Violation(
                            service,
                            "joined durable recovery must not allocate another continuation: "
                            + forbidden,
                        )
                    )
        stop_empty = _kotlin_function_body(source, "private fun stopDurableServiceIfEmpty")
        if stop_empty is None:
            violations.append(Violation(service, "durable Service empty-stop fence is missing"))
        else:
            for marker in (
                ".durableNativeRecoveryObligations()",
                "KeepNonterminalNativeObligation",
                "!instanceComposition.isExactCapability(capability)",
            ):
                if marker not in stop_empty:
                    violations.append(
                        Violation(
                            service,
                            "durable Service must retain nonterminal native obligations: " + marker,
                        )
                    )
        evidence = _kotlin_function_body(
            source,
            "internal fun durableNativeRuntimeResourceEvidenceOrNull",
        )
        if (
            evidence is None
            or "!instanceComposition.hasCapability()" not in evidence
            or "durableResourceController.snapshot()" not in evidence
            or "durableResourceControllerOwner.isInitialized()" in evidence
        ):
            violations.append(
                Violation(
                    service,
                    "bound recovery Service must expose an initialized empty resource vector",
                )
            )
        for marker in (
            "READY_OBLIGATION_STANDBY_MS +",
            "AndroidHostCommandEffectPolicy.MAX_LEASE_MS +",
            "CLAIM_LEASE_GRACE_MS",
            "attempt.composition.repository.snapshotAuthority().host.version",
            "refreshedVersion != authority.host.version",
            "DURABLE_STANDBY_EXPIRATION_REBASES",
        ):
            if marker not in source:
                violations.append(
                    Violation(
                    service,
                    "durable recovery standby must rebase stale expiration and share "
                    "the validated claim lease bound: " + marker,
                    )
                )

    return violations


def check_android_durable_recovery_deadline_watchdog(repository: Path) -> list[Violation]:
    """Keep the direct recovery watchdog independent, fenced, and pre-claim durable."""

    violations: list[Violation] = []
    wake = repository / ANDROID_DURABLE_RECOVERY_WAKE_SOURCE
    deadline = repository / ANDROID_DURABLE_RECOVERY_DEADLINE_SOURCE
    takeover_owner = repository / ANDROID_DURABLE_RECOVERY_DEADLINE_TAKEOVER_OWNER_SOURCE
    takeover_barrier_policy = (
        repository / ANDROID_DURABLE_RECOVERY_TAKEOVER_BARRIER_POLICY_SOURCE
    )
    barrier = repository / ANDROID_DIRECT_RECOVERY_WORK_MANAGER_BARRIER_SOURCE
    barrier_owner = repository / ANDROID_DIRECT_RECOVERY_WORK_MANAGER_OWNER_SOURCE
    bounded_async_lanes = repository / ANDROID_BOUNDED_ASYNC_LANES_SOURCE
    process_runtime = repository / ANDROID_STATE_PROCESS_RUNTIME_SOURCE
    application_source = repository / ANDROID_APPLICATION_SOURCE
    manifest = repository / "ui/flutter/android/app/src/main/AndroidManifest.xml"

    if wake.exists():
        source = wake.read_text(encoding="utf-8")
        scheduler_marker = "class AndroidWorkManagerDurableRecoveryWakeScheduler"
        scheduler = source.split(scheduler_marker, 1)[1] if scheduler_marker in source else ""
        exact_arm = _kotlin_function_body(scheduler, "override fun arm(request")
        if exact_arm is None:
            violations.append(Violation(wake, "durable recovery exact arm is missing"))
        else:
            run_or_defer = exact_arm.find("directRecoveryDeferral.runOrDefer(")
            prepare = exact_arm.find("prepareForDeferral =", max(run_or_defer, 0))
            direct_deadline = exact_arm.find("deadlineArmPort.arm()", max(prepare, 0))
            immediate = exact_arm.find("immediate =", max(direct_deadline, 0))
            inactive_safety = exact_arm.find("armSafetyNet()", max(immediate, 0))
            inactive_deadline = exact_arm.find(
                "deadlineArmPort.arm()",
                max(inactive_safety, 0),
            )
            inactive_exact = exact_arm.find(
                "enqueueExactEffect(request)",
                max(inactive_deadline, 0),
            )
            deferred = exact_arm.find("deferred =", max(inactive_exact, 0))
            if not (
                0 <= run_or_defer < prepare < direct_deadline < immediate
                < inactive_safety < inactive_deadline < inactive_exact < deferred
            ):
                violations.append(
                    Violation(
                        wake,
                        "durable recovery must preserve normal periodic-direct-exact order and "
                        "confirm direct before deferring WorkManager",
                    )
                )
        arm_contracts = (
            (
                "override fun arm(request",
                "exact",
                ".effectWorkName(request.effectID)",
                "::armWorkManagerForAllNativeEffects",
            ),
            (
                "override fun armAllNativeEffects()",
                "owner-free",
                ".OWNER_FREE_WORK_NAME",
                "::armWorkManagerForAllNativeEffects",
            ),
            (
                "override fun armRetainedNativeEffects()",
                "retained-native",
                ".OWNER_FREE_WORK_NAME",
                "::armWorkManagerForRetainedNativeEffects",
            ),
            (
                "override fun armDecisionCacheExpiry(",
                "decision-cache",
                ".decisionCacheExpiryWorkName(request)",
                "::armWorkManagerForAllNativeEffects",
            ),
        )
        for signature, label, identity_marker, overflow_marker in arm_contracts:
            arm_body = _kotlin_function_body(scheduler, signature)
            if arm_body is None:
                violations.append(
                    Violation(wake, f"durable recovery {label} WorkManager arm is missing")
                )
                continue
            arm_code = _mask_kotlin_non_code(arm_body)
            run_or_defer = arm_code.find("directRecoveryDeferral.runOrDefer(")
            typed_key = arm_code.find(
                "coalescingKey = AndroidPlatformDirectRecoveryWorkManagerDeferralKey("
            )
            identity = arm_code.find(identity_marker, max(typed_key, 0))
            overflow = arm_code.find(
                "onCapacityOverflow = " + overflow_marker,
                max(identity, 0),
            )
            if not (
                arm_code.count("directRecoveryDeferral.runOrDefer(") == 1
                and arm_code.count(
                    "coalescingKey = AndroidPlatformDirectRecoveryWorkManagerDeferralKey("
                ) == 1
                and arm_code.count(identity_marker) == 1
                and 0 <= run_or_defer < typed_key < identity
            ):
                violations.append(
                    Violation(
                        wake,
                        f"durable recovery {label} arm must bind its typed WorkManager "
                        "coalescing key",
                    )
                )
            if (
                arm_code.count("onCapacityOverflow = " + overflow_marker) != 1
                or not 0 <= identity < overflow
            ):
                violations.append(
                    Violation(
                        wake,
                        f"durable recovery {label} arm must bind the Authority-wide "
                        "capacity fallback",
                    )
                )

        retained_arm = _kotlin_function_body(
            scheduler,
            "override fun armRetainedNativeEffects()",
        )
        retained_arm_code = _mask_kotlin_non_code(retained_arm) if retained_arm is not None else ""
        retained_run_or_defer = retained_arm_code.find("directRecoveryDeferral.runOrDefer(")
        retained_immediate = retained_arm_code.find(
            "immediate = { armWorkManagerForRetainedNativeEffects() }",
            max(retained_run_or_defer, 0),
        )
        retained_deferred = retained_arm_code.find(
            "deferred = ::armWorkManagerForRetainedNativeEffects",
            max(retained_immediate, 0),
        )
        if not (
            retained_arm_code.count("armWorkManagerForRetainedNativeEffects") == 3
            and 0 <= retained_run_or_defer < retained_immediate < retained_deferred
        ):
            violations.append(
                Violation(
                    wake,
                    "retained-native recovery must route every branch around the owner-free "
                    "process latch",
                )
            )

        retained_request_contract = re.compile(
            r"fun\s+retainedNativeEffects\(\)\s*:\s*"
            r"AndroidPlatformDurableRecoveryWakeWorkSpec\.OneTime\s*=\s*"
            r"ownerFree\(\)\.copy\(\s*"
            r"existingWorkPolicy\s*=\s*ExistingWorkPolicy\.KEEP\s*,?\s*\)"
        )
        if len(retained_request_contract.findall(_mask_kotlin_non_code(source))) != 1:
            violations.append(
                Violation(
                    wake,
                    "retained-native recovery Work must reuse the owner-free identity with KEEP",
                )
            )
        retained_helper = _kotlin_function_body(
            scheduler,
            "private fun armWorkManagerForRetainedNativeEffects()",
        )
        retained_helper_code = (
            _mask_kotlin_non_code(retained_helper) if retained_helper is not None else ""
        )
        retained_safety = retained_helper_code.find("armSafetyNet()")
        retained_enqueue = retained_helper_code.find(
            "enqueueAndConfirm(AndroidPlatformDurableRecoveryWakeWorkRequestFactory."
            "retainedNativeEffects())",
            max(retained_safety, 0),
        )
        if (
            retained_helper is None
            or not 0 <= retained_safety < retained_enqueue
            or "ownerFreeWakeConfirmed" in retained_helper_code
            or "ownerFreeWakeLock" in retained_helper_code
            or "armWorkManagerForAllNativeEffects()" in retained_helper_code
        ):
            violations.append(
                Violation(
                    wake,
                    "retained-native recovery must confirm KEEP without the owner-free "
                    "process latch",
                )
            )
        for marker in (
            "workPort by lazy(LazyThreadSafetyMode.SYNCHRONIZED, workPortFactory)",
            "directRecoveryDeferral = AndroidNetpilotDirectRecoveryWorkManagerBarrier",
            "directRecoveryDeferral.runOrDefer(",
            "immediate = { armWorkManagerForAllNativeEffects() }",
            "armWorkManagerForDecisionCacheExpiry(request)",
            "fun directRecoveryFallback(context: Context)",
            "AndroidPlatformNoOpDirectRecoveryWorkManagerDeferral",
        ):
            if marker not in source:
                violations.append(
                    Violation(wake, "direct recovery WorkManager initialization fence is missing " + marker)
                )
        if source.count(
            "coalescingKey = AndroidPlatformDirectRecoveryWorkManagerDeferralKey("
        ) != 4:
            violations.append(
                Violation(
                    wake,
                    "all four durable recovery WorkManager arms must have a typed coalescing key",
                )
            )
        if source.count(
            "onCapacityOverflow = ::armWorkManagerForAllNativeEffects"
        ) != 3:
            violations.append(
                Violation(
                    wake,
                    "all durable recovery WorkManager arms must fail over to one Authority-wide scan",
                )
            )
        if source.count(
            "onCapacityOverflow = ::armWorkManagerForRetainedNativeEffects"
        ) != 1:
            violations.append(
                Violation(
                    wake,
                    "retained-native recovery must keep its Authority-wide KEEP capacity fallback",
                )
            )
        for marker in (
            "internal object AndroidPlatformDurableRecoveryWakeFailurePolicy",
            "private const val MAX_RUNS = 5",
            "is Error -> AndroidPlatformDurableRecoveryWakeFailureDisposition.Rethrow",
            "is SecurityException,",
            "runAttemptCount < MAX_RUNS - 1",
            "AndroidPlatformDurableRecoveryWakeFailureDisposition.Rethrow -> throw failure",
        ):
            if marker not in source:
                violations.append(
                    Violation(wake, "durable recovery Worker bounded failure policy is missing " + marker)
                )

        failure_policy_marker = "internal object AndroidPlatformDurableRecoveryWakeFailurePolicy"
        failure_policy = (
            source.split(failure_policy_marker, 1)[1]
            if failure_policy_marker in source
            else ""
        )
        decide_failure = _kotlin_function_body(failure_policy, "fun decide(")
        decide_retryable = _kotlin_function_body(failure_policy, "fun decideRetryable(")
        decide_failure_code = (
            _mask_kotlin_non_code(decide_failure) if decide_failure is not None else ""
        )
        decide_retryable_code = (
            _mask_kotlin_non_code(decide_retryable)
            if decide_retryable is not None
            else ""
        )
        if (
            decide_failure is None
            or "else -> decideRetryable(runAttemptCount)" not in decide_failure_code
        ):
            violations.append(
                Violation(
                    wake,
                    "durable recovery failure classification must share the bounded retry budget",
                )
            )
        if (
            decide_retryable is None
            or "runAttemptCount < MAX_RUNS - 1" not in decide_retryable_code
        ):
            violations.append(
                Violation(
                    wake,
                    "durable recovery retry budget must retain its strict terminal boundary",
                )
            )

        worker_marker = "class AndroidPlatformDurableRecoveryWakeWorker("
        worker = source.split(worker_marker, 1)[1] if worker_marker in source else ""
        result_for_failure = _kotlin_function_body(worker, "private fun resultForFailure(")
        retry_or_fail_start = worker.find("private fun retryOrFail(")
        retry_or_fail_end = (
            worker.find("\n    private fun ", retry_or_fail_start + 1)
            if retry_or_fail_start >= 0
            else -1
        )
        retry_or_fail = (
            worker[retry_or_fail_start:retry_or_fail_end]
            if retry_or_fail_start >= 0 and retry_or_fail_end >= 0
            else None
        )
        result_for_failure_code = (
            _mask_kotlin_non_code(result_for_failure)
            if result_for_failure is not None
            else ""
        )
        retry_or_fail_code = (
            _mask_kotlin_non_code(retry_or_fail) if retry_or_fail is not None else ""
        )
        failure_policy_call = re.compile(
            r"AndroidPlatformDurableRecoveryWakeFailurePolicy\.decide\(\s*"
            r"failure\s*,\s*runAttemptCount\s*,?\s*\)"
        )
        if (
            result_for_failure is None
            or failure_policy_call.search(result_for_failure_code) is None
        ):
            violations.append(
                Violation(
                    wake,
                    "durable recovery resultForFailure must use the shared bounded retry policy",
                )
            )
        retry_policy_call = re.compile(
            r"AndroidPlatformDurableRecoveryWakeFailurePolicy\.decideRetryable\(\s*"
            r"runAttemptCount\s*\)"
        )
        if retry_or_fail is None or retry_policy_call.search(retry_or_fail_code) is None:
            violations.append(
                Violation(
                    wake,
                    "durable recovery retryOrFail must use the shared bounded retry policy",
                )
            )
        interrupt_guard = result_for_failure_code.find("if (failure is InterruptedException)")
        interrupt_restore = result_for_failure_code.find(
            "Thread.currentThread().interrupt()",
            max(interrupt_guard, 0),
        )
        policy_call = result_for_failure_code.find(
            "AndroidPlatformDurableRecoveryWakeFailurePolicy.decide(",
            max(interrupt_restore, 0),
        )
        if not 0 <= interrupt_guard < interrupt_restore < policy_call:
            violations.append(
                Violation(
                    wake,
                    "durable recovery Worker must restore interruption before classifying failure",
                )
            )

        masked_wake = _mask_kotlin_non_code(source)
        retry_helpers = (
            ("resultForFailure", result_for_failure_code),
            ("retryOrFail", retry_or_fail_code),
        )
        for label, helper_code in retry_helpers:
            retry_disposition = helper_code.find(
                "AndroidPlatformDurableRecoveryWakeFailureDisposition.Retry ->"
            )
            result_retry = helper_code.find("Result.retry()", max(retry_disposition, 0))
            permanent_disposition = helper_code.find(
                "AndroidPlatformDurableRecoveryWakeFailureDisposition.PermanentFailure ->",
                max(result_retry, 0),
            )
            result_failure = helper_code.find(
                "Result.failure()",
                max(permanent_disposition, 0),
            )
            if not (
                helper_code.count("Result.retry()") == 1
                and 0
                <= retry_disposition
                < result_retry
                < permanent_disposition
                < result_failure
            ):
                violations.append(
                    Violation(
                        wake,
                        f"durable recovery {label} must retry only inside its budgeted branch",
                    )
                )
        if masked_wake.count("Result.retry()") != 2:
            violations.append(
                Violation(
                    wake,
                    "durable recovery Worker retries must remain confined to its two "
                    "budgeted helpers",
                )
            )

    if not barrier.exists():
        violations.append(Violation(barrier, "pure direct recovery WorkManager barrier is missing"))
    else:
        barrier_text = barrier.read_text(encoding="utf-8")
        for marker in (
            "fun activate(session: String, nowMonotonicMs: Long)",
            "fun activateForColdLaunch(",
            "ownsServiceLaunch = true",
            "ownsServiceLaunch = false",
            "fun isActive(): Boolean",
            "fun isExpiredAt(nowMonotonicMs: Long)",
            "fun deferIfActive(callback: () -> Unit)",
            "fun resolveTerminal(session: String)",
            "fun resolveFallback(session: String)",
            "fun expire(nowMonotonicMs: Long)",
            "firstFailure.addSuppressed(failure)",
            "private val maxDeferredCallbacks: Int = MAX_DEFERRED_CALLBACKS",
            "private var capacityOverflowed = false",
            "onRelease?.let { callback -> addUnkeyedLocked(callback) }",
            "fun deferCoalescingIfActive(",
            "if (capacityOverflowed) return@synchronized true",
            "deferred.removeAll { entry -> entry.key != null }",
            "deferred += DeferredCallback(key = null) { _ -> onCapacityOverflow() }",
            "capacityOverflowed = true",
            "const val MAX_DEFERRED_CALLBACKS = 1_024",
            "class AndroidPlatformDirectRecoveryWorkManagerBarrierReleaseCoordinator",
            "Phase.Opening",
            "Phase.Releasing,\n            -> null",
            "if (!canActivate(context)) return@synchronized null",
            "if (acquireWorkManagerOpeningIfDirectInactive())",
            "acquireWorkManagerOpeningAfterFailedDeferral()",
            "releaseWorkManagerOpening()",
            "if (!barrier.isExpiredAt(nowMonotonicMs)) return false",
            "initializeWorkManager(lease.context)",
            "requestWorkManagerRearm(lease.generation, lease.context, reason)",
            "class AndroidPlatformDirectRecoveryWorkManagerFallbackSingleFlight(",
            "fun request(generation: Long, reason: String)",
            "if (submissionPending) return@synchronized RequestAdmission.Rejected",
            "dispatcher.dispatch(",
            "const val MAX_ATTEMPTS = 2",
            "class AndroidPlatformDirectRecoveryReleaseAsyncOwner(",
            "state = AndroidPlatformDirectRecoveryReleaseOwnerState.Recovering",
            "AndroidPlatformDirectRecoveryReleaseTerminalKind.StartDeadlineExceeded",
            ".RunningDeadlineExceededOutcomeUnknown",
            "AndroidPlatformDirectRecoveryReleaseTerminalKind.ActionFailedOutcomeUnknown",
            "execution.recoverAfterNeverStartedTask(",
            "execution.recoverAfterUnresponsiveTask(",
            "acceptedFailureLocked(task, terminal)",
        ):
            if marker not in barrier_text:
                violations.append(Violation(barrier, "direct recovery barrier is missing " + marker))

        coalescing_body = _kotlin_function_body(
            barrier_text,
            "fun deferCoalescingIfActive(",
        )
        coalescing_code = (
            _mask_kotlin_non_code(coalescing_body) if coalescing_body is not None else ""
        )
        lookup = coalescing_code.find(
            "val existingIndex = deferred.indexOfFirst { entry -> entry.key == key }"
        )
        duplicate_branch = coalescing_code.find("if (existingIndex >= 0)", max(lookup, 0))
        replace_in_place = coalescing_code.find(
            "deferred[existingIndex] = wrapped",
            max(duplicate_branch, 0),
        )
        strict_capacity = coalescing_code.find(
            "if (deferred.size < maxDeferredCallbacks)",
            max(replace_in_place, 0),
        )
        if not 0 <= lookup < duplicate_branch < replace_in_place < strict_capacity:
            violations.append(
                Violation(
                    barrier,
                    "direct recovery barrier duplicate keyed deferrals must replace in place",
                )
            )
        append_keyed = coalescing_code.find("deferred += wrapped", max(strict_capacity, 0))
        collapse_keyed = coalescing_code.find(
            "deferred.removeAll { entry -> entry.key != null }",
            max(append_keyed, 0),
        )
        if not 0 <= strict_capacity < append_keyed:
            violations.append(
                Violation(
                    barrier,
                    "direct recovery barrier keyed callback capacity must use a strict upper bound",
                )
            )
        overflow_guard = coalescing_code.find("if (capacityOverflowed) return@synchronized true")
        collapse_capacity = coalescing_code.find(
            "if (deferred.size >= maxDeferredCallbacks)",
            max(collapse_keyed, 0),
        )
        collapse_rejection = coalescing_code.find(
            "throw RejectedExecutionException(",
            max(collapse_capacity, 0),
        )
        broad_fallback = coalescing_code.find(
            "deferred += DeferredCallback(key = null) { _ -> onCapacityOverflow() }",
            max(collapse_rejection, 0),
        )
        mark_overflowed = coalescing_code.find("capacityOverflowed = true", max(broad_fallback, 0))
        if not (
            0 <= overflow_guard < lookup
            and 0 <= collapse_keyed < collapse_capacity < collapse_rejection
            < broad_fallback < mark_overflowed
        ):
            violations.append(
                Violation(
                    barrier,
                    "direct recovery barrier capacity overflow must collapse keyed callbacks "
                    "to one broad scan",
                )
            )

        drain_body = _kotlin_function_body(barrier_text, "private fun drain(")
        drain_code = _mask_kotlin_non_code(drain_body) if drain_body is not None else ""
        empty_drain = drain_code.find("if (deferred.isEmpty())")
        clear_drain = drain_code.find("drainingRelease = null", max(empty_drain, 0))
        reset_overflow = drain_code.find("capacityOverflowed = false", max(clear_drain, 0))
        drain_null = drain_code.find("null", max(reset_overflow, 0))
        drain_else = drain_code.find("else", max(drain_null, 0))
        if not 0 <= empty_drain < clear_drain < reset_overflow < drain_null < drain_else:
            violations.append(
                Violation(
                    barrier,
                    "direct recovery barrier overflow state must reset after the deferred drain empties",
                )
            )

        unkeyed_body = _kotlin_function_body(barrier_text, "private fun addUnkeyedLocked(")
        unkeyed_code = (
            _mask_kotlin_non_code(unkeyed_body) if unkeyed_body is not None else ""
        )
        unkeyed_capacity = unkeyed_code.find(
            "if (deferred.size >= maxDeferredCallbacks)"
        )
        unkeyed_rejection = unkeyed_code.find(
            "throw RejectedExecutionException(",
            max(unkeyed_capacity, 0),
        )
        unkeyed_append = unkeyed_code.find(
            "deferred += DeferredCallback(key = null, callback = callback)",
            max(unkeyed_rejection, 0),
        )
        if not 0 <= unkeyed_capacity < unkeyed_rejection < unkeyed_append:
            violations.append(
                Violation(
                    barrier,
                    "direct recovery barrier unkeyed callbacks must reject at capacity",
                )
            )
        if "import android." in barrier_text:
            violations.append(
                Violation(barrier, "direct recovery barrier core must remain Android-framework free")
            )
        if "private val executor: Executor" in barrier_text:
            violations.append(
                Violation(
                    barrier,
                    "direct recovery fallback must not restore an unsupervised raw executor",
                )
            )

    if not barrier_owner.exists():
        violations.append(Violation(barrier_owner, "production direct recovery barrier owner is missing"))
    else:
        owner_text = barrier_owner.read_text(encoding="utf-8")
        for marker in (
            "PRODUCTION_NATIVE_LEASE_DURATION_MS +",
            "PRODUCTION_NATIVE_STANDBY_GRACE_MS",
            "override fun runOrDefer(",
            "fun resolveTerminalSafely()",
            "fun expireSafely()",
            "fun expireAsync(",
            "fun dispatchAsync(",
            "onAcceptedFailure: (AndroidPlatformDirectRecoveryReleaseTerminal) -> Unit",
            "return releaseOwner.dispatch(name, onAcceptedFailure, action)",
            "if (!releaseOwner.canActivateDirectGeneration())",
            "dispatcher = AndroidPlatformDirectRecoveryReleaseAsyncOwner(",
            "AndroidPlatformDirectRecoveryWorkManagerBarrierReleaseCoordinator(",
            "AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull() == null",
            "!WorkManager.isInitialized()",
            "WorkManager.getInstance(applicationContext)",
            "fallbackOwner(applicationContext).request(generation, reason)",
            "AndroidWorkManagerDurableRecoveryWakeScheduler",
            ".directRecoveryFallback(applicationContext)",
            ".armAllNativeEffects()",
        ):
            if marker not in owner_text:
                violations.append(
                    Violation(barrier_owner, "production direct recovery barrier is missing " + marker)
                )
        if "private val releaseExecutor = Executors.newSingleThreadExecutor" in owner_text:
            violations.append(
                Violation(
                    barrier_owner,
                    "production direct recovery release must not restore an unbounded executor",
                )
            )
        for forbidden in (
            "fun resolveFallbackSafely()",
            "fun resolveFallbackAsync(",
        ):
            if forbidden in owner_text:
                violations.append(
                    Violation(
                        barrier_owner,
                        "production direct recovery barrier must not expose an unproved "
                        "immediate fallback path: " + forbidden,
                    )
                )

    if not takeover_barrier_policy.exists():
        violations.append(
            Violation(
                takeover_barrier_policy,
                "direct recovery takeover barrier release policy is missing",
            )
        )
    else:
        policy_text = takeover_barrier_policy.read_text(encoding="utf-8")
        for marker in (
            "enum class AndroidPlatformDurableRecoveryTakeoverBarrierAction",
            "AwaitAuthorityTerminal",
            "CheckFixedExpiry",
            "object AndroidPlatformDurableRecoveryTakeoverBarrierPolicy",
            "fun decide(",
            "AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.Acknowledged",
            "AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.NotAcknowledged",
            "AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.ActionFailedOutcomeUnknown",
            ".RunningDeadlineRejectedBeforeAction",
            ".RunningTimedOutOutcomeUnknown",
            "AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.OwnerPoisonedBeforeStart",
            "AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.RejectedCapacity",
            "AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.RejectedDeadlineLane",
            "AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.RejectedExecutionLane",
            "AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.RejectedOwnerPoisoned",
            "AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.RejectedOwnerClosed",
            "AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.ClosedBeforeStart",
            "AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.ClosedOutcomeUnknown",
        ):
            if marker not in policy_text:
                violations.append(
                    Violation(
                        takeover_barrier_policy,
                        "direct recovery takeover barrier policy is missing " + marker,
                    )
                )
        if "ReleaseFallback" in policy_text:
            violations.append(
                Violation(
                    takeover_barrier_policy,
                    "single-ticket takeover terminals must not bypass fixed barrier expiry",
                )
            )

    if not bounded_async_lanes.exists():
        violations.append(
            Violation(bounded_async_lanes, "bounded async lane supervision is missing")
        )
    elif "fun recoverAfterNeverStartedTask(" not in bounded_async_lanes.read_text(encoding="utf-8"):
        violations.append(
            Violation(
                bounded_async_lanes,
                "bounded async lane cannot rotate after accepted-never-run",
            )
        )

    if process_runtime.exists():
        runtime_text = process_runtime.read_text(encoding="utf-8")
        for marker in (
            "resolveDirectRecoveryWorkManagerBarrierIfNativeConverged(repository)",
            "directRecoveryNativeAuthorityConverged(",
            "reportReadFailure = { failure ->",
            "direct recovery terminal Authority snapshot failed; barrier remains closed",
            "AndroidPlatformNativeServiceDispatchTicketPolicy.isNativeKind(obligation.kind)",
            "AndroidNetpilotDirectRecoveryWorkManagerBarrier.resolveTerminalSafely()",
        ):
            if marker not in runtime_text:
                violations.append(
                    Violation(process_runtime, "native terminal must release direct recovery barrier: " + marker)
                )
    else:
        violations.append(
            Violation(process_runtime, "direct recovery terminal observation root is missing")
        )

    if not deadline.exists():
        if wake.exists():
            violations.append(Violation(deadline, "direct durable recovery deadline watchdog is missing"))
        return violations

    source = deadline.read_text(encoding="utf-8")
    required_markers = (
        "jobID = 0x4e50_0101",
        "jobID = 0x4e50_0102",
        ".setMinimumLatency(request.delayMs)",
        ".setOverrideDeadline(request.delayMs)",
        "slot = slot.alternate()",
        "baton = baton.copy(ordinal = baton.ordinal + 1L)",
        "if (rearmConfirmed) highestAcceptedOrdinal = baton.ordinal",
        "AndroidPlatformDurableRecoveryDeadlineCompletionOwner<",
        "AndroidPlatformDurableRecoveryDeadlineBaton",
        "completionOwner.stop(baton)",
        "completionOwner.complete(baton, completion)",
        "class AndroidPlatformDurableRecoveryDeadlineJobServiceA :",
        "class AndroidPlatformDurableRecoveryDeadlineJobServiceB :",
        "AndroidNetpilotDirectRecoveryWorkManagerBarrier.expireAsync(",
        "AndroidPlatformDirectRecoveryPriorityAdmissionPolicy.shouldActivateBarrier(",
        "WorkManager.isInitialized()",
        "launchColdRecoveryServiceBehindWorkManagerBarrier()",
        "AndroidNetpilotDirectRecoveryWorkManagerBarrier.activateForColdLaunch(",
        "AndroidNetpilotDirectRecoveryWorkManagerBarrier.dispatchAsync(",
        "internal object AndroidNetpilotDurableRecoveryDeadlineTakeovers",
        "AndroidPlatformDurableRecoveryDeadlineTakeoverOwner(",
        "applyBarrierPolicy(terminal)",
        "AndroidPlatformDurableRecoveryTakeoverBarrierPolicy.decide(terminal.kind)",
        "AndroidPlatformDurableRecoveryTakeoverBarrierAction.CheckFixedExpiry",
        "onAcceptedFailure = acceptedFailure",
        "AndroidNetpilotDurableRecoveryDeadlineTakeovers.dispatch(",
        "AndroidPlatformDurableRecoveryDeadlineLiveDecision.ReplaceCurrentProcess",
        "obligation.leaseOwner == currentLeaseOwner",
        "android.os.Process.killProcess(android.os.Process.myPid())",
        "jobFinished(params, false)\n                        "
        "AndroidPlatformDurableRecoveryCurrentProcessReplacement.replace()",
        "local barrier expiry callback was rejected; ",
        "recovery Service launch not admitted",
        "the confirmed deadline baton remains armed",
    )
    for marker in required_markers:
        if marker not in source:
            violations.append(Violation(deadline, "direct deadline watchdog is missing " + marker))
    direct_job_builder = re.search(
        r"JobInfo\.Builder\(\s*request\.slot\.jobID\s*,\s*component\s*\)"
        r"(?P<chain>[\s\S]*?)\.build\(\)",
        _mask_kotlin_non_code(source),
    )
    if (
        direct_job_builder is None
        or re.search(
            r"\.setPersisted\(\s*true\s*\)",
            direct_job_builder.group("chain"),
        )
        is None
    ):
        violations.append(
            Violation(deadline, "direct deadline JobInfo must persist across reboot")
        )
    for forbidden in (
        "AndroidNetpilotDirectRecoveryWorkManagerBarrier.expireSafely()",
        "AndroidNetpilotDirectRecoveryWorkManagerBarrier.resolveFallbackSafely()",
        "AndroidNetpilotDirectRecoveryWorkManagerBarrier.resolveFallbackAsync(",
    ):
        if forbidden in source:
            violations.append(
                Violation(deadline, "JobService main path must not synchronously drain barrier: " + forbidden)
            )

    for forbidden in (
        "Executors.newSingleThreadExecutor",
        "Executors.newCachedThreadPool",
        "Executors.newFixedThreadPool",
        "LinkedBlockingQueue",
        "recoveryTakeoverExecutor",
    ):
        if forbidden in _mask_kotlin_non_code(source):
            violations.append(
                Violation(
                    deadline,
                    "direct deadline takeover must not restore an unbounded executor: " + forbidden,
                )
            )

    if not takeover_owner.exists():
        violations.append(
            Violation(
                takeover_owner,
                "bounded direct deadline takeover owner is missing",
            )
        )
    else:
        takeover_source = takeover_owner.read_text(encoding="utf-8")
        takeover_code = _mask_kotlin_non_code(takeover_source)
        for forbidden in (
            "Executors.newSingleThreadExecutor",
            "Executors.newCachedThreadPool",
            "Executors.newFixedThreadPool",
            "LinkedBlockingQueue",
            "SynchronousQueue",
            "FutureTask",
        ):
            if forbidden in takeover_code:
                violations.append(
                    Violation(
                        takeover_owner,
                        "direct deadline takeover owner must remain bounded: " + forbidden,
                    )
                )
        for marker in (
            "const val DEFAULT_CAPACITY = 2",
            "const val HARD_CAPACITY = 4",
            "const val DEFAULT_START_TIMEOUT_MS = 2_000L",
            "const val DEFAULT_RUNNING_TIMEOUT_MS = 35_000L",
            "AndroidBoundedReplaceableExecutionLane(",
            "queueCapacity = 1",
            "maxLiveRetiredLanes = 1",
            "AndroidBoundedDeadlineLane(",
            "capacity * DEADLINES_PER_TASK",
            "tasks.size >= capacity",
            "task.awaitBootstrap()",
            "AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.RejectedCapacity",
            "AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.StartTimedOut",
            ".RunningDeadlineRejectedBeforeAction",
            ".RunningTimedOutOutcomeUnknown",
            "AndroidPlatformDurableRecoveryDeadlineTakeoverOwnerState.Poisoned",
            "execution.recoverAfterUnresponsiveTask(task.laneIndex, task)",
            "recordLateCompletionLocked(",
            "lateCompletionCount += 1",
            "ownerGeneration += 1",
            "fun snapshot(): AndroidPlatformDurableRecoveryDeadlineTakeoverOwnerSnapshot",
        ):
            if marker not in takeover_source:
                violations.append(
                    Violation(
                        takeover_owner,
                        "direct deadline takeover owner is missing " + marker,
                    )
                )
        failure_body = _kotlin_function_body(takeover_source, "private fun completeFailure")
        if failure_body is None or any(
            marker not in failure_body
            for marker in (
                "poisonOwnerLocked()",
                ".ActionFailedOutcomeUnknown",
                "execution.recoverAfterUnresponsiveTask(task.laneIndex, task)",
            )
        ):
            violations.append(
                Violation(
                    takeover_owner,
                    "outcome-unknown takeover action failure must poison and retire its exact lane",
                )
            )
    if not application_source.exists():
        violations.append(
            Violation(application_source, "WorkManager JobScheduler ID isolation is missing")
        )
    else:
        application_text = application_source.read_text(encoding="utf-8")
        range_match = re.search(
            r"WORK_MANAGER_JOB_ID_MIN\s*=\s*([0-9_]+)[\s\S]{0,160}"
            r"WORK_MANAGER_JOB_ID_MAX\s*=\s*([0-9_]+)",
            application_text,
        )
        if range_match is None or ".setJobSchedulerJobIdRange(" not in application_text:
            violations.append(
                Violation(application_source, "WorkManager JobScheduler ID range is not explicit")
            )
        else:
            minimum = int(range_match.group(1).replace("_", ""))
            maximum = int(range_match.group(2).replace("_", ""))
            direct_ids = {0x4E500101, 0x4E500102}
            if maximum - minimum < 1_000 or any(minimum <= job_id <= maximum for job_id in direct_ids):
                violations.append(
                    Violation(
                        application_source,
                        "WorkManager range must provide 1000 IDs and exclude direct watchdog IDs",
                    )
                )

    component_pairs = (
        (
            r"AndroidPlatformDurableRecoveryDeadlineSlot\.A\s*->\s*"
            r"AndroidPlatformDurableRecoveryDeadlineJobServiceA::class\.java",
            "slot A must bind its own JobService component",
        ),
        (
            r"AndroidPlatformDurableRecoveryDeadlineSlot\.B\s*->\s*"
            r"AndroidPlatformDurableRecoveryDeadlineJobServiceB::class\.java",
            "slot B must bind its own JobService component",
        ),
    )
    for pattern, detail in component_pairs:
        if re.search(pattern, source) is None:
            violations.append(Violation(deadline, detail))

    callback = _kotlin_function_body(source, "final override fun onStartJob")
    if callback is None:
        violations.append(Violation(deadline, "direct deadline JobService callback is missing"))
    else:
        rearm = callback.find("acceptAndRearm(")
        composition = callback.find("acquiredOrNull()")
        if not (0 <= rearm < composition):
            violations.append(
                Violation(
                    deadline,
                    "direct deadline callback must rearm before process-local recovery checks",
                )
            )
        if callback.count("completeRollingRearmRetryExactly(params, baton, completion)") < 3:
            violations.append(
                Violation(
                    deadline,
                    "direct deadline cold priority must cover confirmed, failed rearm, and Handler rejection paths",
                )
            )
        rejected_fallback = callback.find("if (!fallbackPosted)")
        synchronous_retry = callback.find(
            "completeRollingRearmRetryExactly(params, baton, completion)",
            max(rejected_fallback, 0),
        )
        accepted_return = callback.find("return true", max(synchronous_retry, 0))
        if not (0 <= rejected_fallback < synchronous_retry < accepted_return):
            violations.append(
                Violation(
                    deadline,
                    "rejected rolling-rearm fallback must synchronously settle before returning true",
                )
            )

    synchronous_retry_body = _kotlin_named_function_body(
        source,
        "completeRollingRearmRetryExactly",
    )
    if synchronous_retry_body is None or any(
        marker not in synchronous_retry_body
        for marker in (
            "completionOwner.complete(baton, completion)",
            "launchRecoveryServiceWithColdProcessPriority()",
            "finally",
            "jobFinished(params, true)",
        )
    ):
        violations.append(
                Violation(
                    deadline,
                    "exact rolling-rearm settlement must finish the Job with backoff",
                )
            )

    extras_start = source.find("val extras = PersistableBundle()")
    extras_end = source.find("val job = JobInfo.Builder", extras_start)
    extras_source = source[extras_start:extras_end] if extras_start >= 0 and extras_end > extras_start else ""
    for forbidden in ("effectID", "command", "artifact", "leaseOwner"):
        if forbidden in extras_source:
            violations.append(
                Violation(deadline, "direct deadline baton must not carry execution authority: " + forbidden)
            )

    if not manifest.exists():
        violations.append(Violation(manifest, "direct deadline JobService manifest entries are missing"))
        return violations
    try:
        manifest_root = ET.parse(manifest).getroot()
        application = manifest_root.find("application")
    except ET.ParseError as error:
        violations.append(Violation(manifest, f"Android manifest is not valid XML: {error}"))
        return violations
    boot_permission = "android.permission.RECEIVE_BOOT_COMPLETED"
    if not any(
        permission.get(f"{{{ANDROID_NAMESPACE}}}name") == boot_permission
        for permission in manifest_root.findall("uses-permission")
    ):
        violations.append(
            Violation(
                manifest,
                "persisted direct deadline jobs require " + boot_permission,
            )
        )
    services = [] if application is None else application.findall("service")
    by_name = {service.get(f"{{{ANDROID_NAMESPACE}}}name"): service for service in services}
    for name in (
        ".AndroidPlatformDurableRecoveryDeadlineJobServiceA",
        ".AndroidPlatformDurableRecoveryDeadlineJobServiceB",
    ):
        service = by_name.get(name)
        if service is None:
            violations.append(Violation(manifest, f"direct deadline component is missing: {name}"))
            continue
        if service.get(f"{{{ANDROID_NAMESPACE}}}permission") != "android.permission.BIND_JOB_SERVICE":
            violations.append(Violation(manifest, f"direct deadline component lacks BIND_JOB_SERVICE: {name}"))
        if service.get(f"{{{ANDROID_NAMESPACE}}}exported") != "true":
            violations.append(Violation(manifest, f"direct deadline component must be exported: {name}"))
        if service.get(f"{{{ANDROID_NAMESPACE}}}process") is not None:
            violations.append(
                Violation(manifest, f"direct deadline components must share the app process: {name}")
            )
    return violations


def check_android_durable_authority_recovery_owner(repository: Path) -> list[Violation]:
    """Keep synchronous durable-Authority recovery exact, bounded, and non-replayable."""

    violations: list[Violation] = []
    owner = repository / ANDROID_DURABLE_AUTHORITY_RECOVERY_SINGLE_FLIGHT_SOURCE
    runtime = repository / ANDROID_STATE_PROCESS_RUNTIME_SOURCE
    if not owner.exists():
        return [Violation(owner, "bounded durable Authority recovery owner is missing")]

    source = owner.read_text(encoding="utf-8")
    code = _mask_kotlin_non_code(source)
    for forbidden in (
        "CompletableFuture",
        "FutureTask",
        "Executors.newSingleThreadExecutor",
        "Executors.newCachedThreadPool",
        "Executors.newFixedThreadPool",
        "LinkedBlockingQueue",
        "SynchronousQueue",
    ):
        if forbidden in code:
            violations.append(
                Violation(
                    owner,
                    "durable Authority recovery must not restore an unbounded owner: " + forbidden,
                )
            )
    if re.search(r"\.\s*get\s*\(\s*\)", code):
        violations.append(
            Violation(owner, "durable Authority recovery must not restore an unbounded Future.get")
        )

    for marker in (
        "data class AndroidPlatformDurableAuthorityRecoveryTicket(",
        "val ownerGeneration: Long",
        "val requestID: Long",
        "class AndroidPlatformDurableAuthorityRecoverySingleFlight(",
        "AndroidBoundedReplaceableExecutionLane(",
        "queueCapacity = 1",
        "maxLiveRetiredLanes = 1",
        "AndroidBoundedDeadlineLane(",
        "const val DEFAULT_START_TIMEOUT_MS = 2_000L",
        "const val DEFAULT_RUNNING_TIMEOUT_MS = 45_000L",
        "task.finished.await(remainingNanos, TimeUnit.NANOSECONDS)",
        ".RunningTimedOutOutcomeUnknown",
        ".ActionFailedOutcomeUnknown",
        "state = AndroidPlatformDurableAuthorityRecoveryOwnerState.Poisoned",
        "advanceGenerationLocked()",
        "active !== task",
        "execution.recoverAfterNeverStartedTask(task)",
        "execution.recoverAfterUnresponsiveTask(task)",
        "recordLateCompletionLocked(",
        "late durable Authority recovery completion was fenced",
    ):
        if marker not in source:
            violations.append(
                Violation(owner, "bounded durable Authority recovery invariant is missing: " + marker)
            )

    if not runtime.exists():
        violations.append(Violation(runtime, "durable Authority recovery composition root is missing"))
    else:
        runtime_source = runtime.read_text(encoding="utf-8")
        for marker in (
            "private val durableAuthorityRecovery = lazy(LazyThreadSafetyMode.SYNCHRONIZED)",
            "durableAuthorityRecovery.value.recover",
            "composition.closeDurableAuthorityRecoveryForTests()",
        ):
            if marker not in runtime_source:
                violations.append(
                    Violation(runtime, "durable Authority recovery ownership is missing: " + marker)
                )
        if "class AndroidPlatformDurableAuthorityRecoverySingleFlight(" in runtime_source:
            violations.append(
                Violation(runtime, "legacy inline durable Authority recovery owner was restored")
            )
    return violations


def check_android_process_async_permission_rescan_owner(repository: Path) -> list[Violation]:
    """Keep process outbox work replaceable and permission rescans exactly coalesced."""

    violations: list[Violation] = []
    runtime = repository / ANDROID_STATE_PROCESS_RUNTIME_SOURCE
    owner = repository / ANDROID_PERMISSION_READY_RESCAN_OWNER_SOURCE
    outbox_owner = repository / ANDROID_PROCESS_OUTBOX_EXECUTION_OWNER_SOURCE
    claim_worker = repository / ANDROID_ASYNC_OUTBOX_CLAIM_WORKER_SOURCE
    reconciliation = repository / ANDROID_OUTBOX_RECONCILIATION_SCHEDULER_SOURCE

    if not runtime.exists():
        violations.append(Violation(runtime, "process async composition root is missing"))
    else:
        runtime_source = runtime.read_text(encoding="utf-8")
        runtime_code = _mask_kotlin_non_code(runtime_source)
        for forbidden in (
            "Executors.newSingleThreadExecutor(",
            "LinkedBlockingQueue",
            "outboxExecutor",
        ):
            if forbidden in runtime_code:
                violations.append(
                    Violation(runtime, "process outbox executor must remain bounded: " + forbidden)
                )
        for marker in (
            "val outboxExecutionOwner: AndroidPlatformStateProcessOutboxExecutionOwner",
            "AndroidPlatformStateProcessOutboxExecutionOwner()",
            "executionOwner = ownedAsync.outboxExecutionOwner",
            "permissionReadyRescanSchedulerFactory.create(",
            "composition.closePermissionReadyRescanForTests()",
        ):
            if marker not in runtime_source:
                violations.append(
                    Violation(runtime, "process async bounded invariant is missing: " + marker)
                )

    if not outbox_owner.exists():
        violations.append(Violation(outbox_owner, "bounded process outbox execution owner is missing"))
    else:
        outbox_source = outbox_owner.read_text(encoding="utf-8")
        outbox_code = _mask_kotlin_non_code(outbox_source)
        for forbidden in (
            "Executors.newSingleThreadExecutor",
            "Executors.newCachedThreadPool",
            "Executors.newFixedThreadPool",
            "LinkedBlockingQueue",
            "SynchronousQueue",
            "FutureTask",
        ):
            if forbidden in outbox_code:
                violations.append(
                    Violation(outbox_owner, "process outbox owner must remain bounded: " + forbidden)
                )
        if re.search(r"\.\s*get\s*\(\s*\)", outbox_code):
            violations.append(
                Violation(outbox_owner, "process outbox owner must not block on Future.get")
            )
        for marker in (
            "data class AndroidPlatformProcessOutboxExecutionTicket(",
            "val ownerGeneration: Long",
            "val requestID: Long",
            "class AndroidPlatformStateProcessOutboxExecutionOwner(",
            "const val CLAIM_QUEUE_CAPACITY = 256",
            "const val CLAIM_CAPACITY = CLAIM_QUEUE_CAPACITY + 1",
            "const val RECONCILIATION_QUEUE_CAPACITY = 1",
            "const val DEADLINE_CAPACITY = (CLAIM_CAPACITY + RECONCILIATION_CAPACITY) * 2",
            "name = \"netpilot-durable-outbox-claim\"",
            "name = \"netpilot-durable-outbox-reconciliation\"",
            "maxLiveRetiredLanes = MAX_LIVE_RETIRED_LANES",
            "const val MAX_LIVE_RETIRED_LANES = 1",
            "const val DEFAULT_START_TIMEOUT_MS = 2_000L",
            "const val DEFAULT_CLAIM_RUNNING_TIMEOUT_MS = 30_000L",
            "const val DEFAULT_RECONCILIATION_RUNNING_TIMEOUT_MS = 60_000L",
            "lane.tasks[work]?.let { active ->",
            "active.callbacks += completion",
            ".RunningTimedOutOutcomeUnknown",
            ".ActionFailedOutcomeUnknown",
            "poisonExactLocked(task.lane, task.work)",
            "execution.recoverAfterNeverStartedTask(task)",
            "execution.recoverAfterUnresponsiveTask(task)",
            "late ${task.lane.kind} process outbox completion was fenced",
            "current-process replay is forbidden",
        ):
            if marker not in outbox_source:
                violations.append(
                    Violation(outbox_owner, "process outbox owner invariant is missing: " + marker)
                )

    if not claim_worker.exists():
        violations.append(Violation(claim_worker, "bounded async claim worker is missing"))
    else:
        claim_source = claim_worker.read_text(encoding="utf-8")
        for marker in (
            "execution.submitClaim(",
            "durableTicket = ticket",
            "result.exceptionOrNull()",
            "drainOnce()",
        ):
            if marker not in claim_source:
                violations.append(
                    Violation(claim_worker, "process claim owner wiring is missing: " + marker)
                )

    if not reconciliation.exists():
        violations.append(Violation(reconciliation, "bounded reconciliation scheduler is missing"))
    else:
        reconciliation_source = reconciliation.read_text(encoding="utf-8")
        for marker in (
            "execution.submitReconciliation(",
            "finishSuccess(pass, completed.report, completed.observedUnixMs)",
            "onFailure = { failure -> finishFailure(pass, failure) }",
            "executionOwner = executionOwner",
        ):
            if marker not in reconciliation_source:
                violations.append(
                    Violation(
                        reconciliation,
                        "process reconciliation late-fence wiring is missing: " + marker,
                    )
                )

    if not owner.exists():
        violations.append(Violation(owner, "bounded permission Ready rescan owner is missing"))
        return violations

    owner_source = owner.read_text(encoding="utf-8")
    owner_code = _mask_kotlin_non_code(owner_source)
    for forbidden in (
        "Executors.newSingleThreadExecutor",
        "Executors.newCachedThreadPool",
        "Executors.newFixedThreadPool",
        "LinkedBlockingQueue",
        "SynchronousQueue",
        "FutureTask",
    ):
        if forbidden in owner_code:
            violations.append(
                Violation(owner, "permission Ready rescan owner must remain bounded: " + forbidden)
            )
    if re.search(r"\.\s*get\s*\(\s*\)", owner_code):
        violations.append(
            Violation(owner, "permission Ready rescan owner must not block on Future.get")
        )
    for marker in (
        "data class AndroidPlatformPermissionReadyRescanTicket(",
        "val ownerGeneration: Long",
        "val requestID: Long",
        "class AndroidPlatformStateProcessPermissionReadyRescanScheduler(",
        "const val CAPACITY = 1",
        "const val DEFAULT_START_TIMEOUT_MS = 2_000L",
        "const val DEFAULT_RUNNING_TIMEOUT_MS = 15_000L",
        "AndroidBoundedReplaceableExecutionLane(",
        "queueCapacity = AndroidPlatformStateProcessPermissionReadyRescanScheduler.CAPACITY",
        "maxLiveRetiredLanes = 1",
        "AndroidBoundedDeadlineLane(",
        "coalescedCount += 1",
        "return@synchronized task.completion",
        ".RunningTimedOutOutcomeUnknown",
        ".ActionFailedOutcomeUnknown",
        "state = AndroidPlatformPermissionReadyRescanOwnerState.Poisoned",
        "advanceGenerationLocked()",
        "active !== task",
        "execution.recoverAfterNeverStartedTask(task)",
        "execution.recoverAfterUnresponsiveTask(task)",
        "recordLateCompletionLocked(",
        "late permission Ready rescan completion was fenced",
    ):
        if marker not in owner_source:
            violations.append(
                Violation(owner, "permission Ready rescan invariant is missing: " + marker)
            )
    return violations


def check_android_vpn_service_capability_ownership(repository: Path) -> list[Violation]:
    """Keep one coherent Service composition and bounded, transferable operation ownership."""

    violations: list[Violation] = []
    service = repository / ANDROID_VPN_SERVICE_SOURCE
    instance_composition = repository / ANDROID_VPN_SERVICE_INSTANCE_COMPOSITION_SOURCE
    lifecycle = repository / ANDROID_VPN_SERVICE_DURABLE_LIFECYCLE_SOURCE
    cleanup_process_owner = repository / ANDROID_VPN_SERVICE_CLEANUP_PROCESS_OWNER_SOURCE
    native_worker = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
        "AndroidTunnelNativeWorker.kt"
    )

    if native_worker.exists():
        worker_source = native_worker.read_text(encoding="utf-8")
        for forbidden in (
            "dispatchCancellation",
            "cancellationExecutor",
            "netpilot-tunnel-cancel",
        ):
            if forbidden in worker_source:
                violations.append(
                    Violation(
                        native_worker,
                        "Android tunnel native worker must not restore orphan cancellation lane: "
                        + forbidden,
                    )
                )
        for marker in (
            "onDiscardedBeforeStart: (String) -> Unit",
            "discardCallbacks.put(",
            "notifyDiscarded(outcome.discarded)",
            "fun cancelOutstandingOperations(reason: String): Long",
            "fun completeCancellation(generation: Long)",
            "fun awaitOperationQuiescence(timeoutMs: Long): Boolean",
            "fun markRestartRequired(reason: String)",
            "operationExecutor.shutdownNow()",
        ):
            if marker not in worker_source:
                violations.append(
                    Violation(
                        native_worker,
                        "Android tunnel native worker operation fence is missing: " + marker,
                    )
                )

    if service.exists():
        source = service.read_text(encoding="utf-8")
        for field in ANDROID_VPN_SERVICE_RETIRED_INDEPENDENT_CAPABILITY_FIELDS:
            if re.search(rf"\b{re.escape(field)}\b", source):
                violations.append(
                    Violation(
                        service,
                        "Android VPN Service must not restore independent durable capability field "
                        + field,
                    )
                )

        for retired_field in (
            "serviceOwnerLease",
            "durableForegroundReady",
            "durableLanguageTag",
            "durableCapability",
        ):
            if re.search(rf"(?m)^\s*private\s+(?:lateinit\s+)?(?:var|val)\s+{retired_field}\b", source):
                violations.append(
                    Violation(
                        service,
                        "Android VPN Service must not split instance composition field "
                        + retired_field,
                    )
                )
        for marker in (
            "private val instanceComposition =",
            "AndroidVpnServiceInstanceCompositionHandle<",
            "prepareOwnerLease = instanceComposition::installOwnerLease",
            "instanceComposition.bindCapability(composition)",
            "instanceComposition.clearPresentation()",
            "instanceComposition.presentationFor(capability)",
        ):
            if marker not in source:
                violations.append(
                    Violation(
                        service,
                        "Android VPN Service instance composition wiring is missing " + marker,
                    )
                )
        bind_start = source.find("private fun bindDurableServiceCapability(")
        bind_end = source.find("private fun requireDurableCapability", bind_start)
        bind_source = (
            source[bind_start:bind_end]
            if bind_start >= 0 and bind_end > bind_start
            else ""
        )
        if bind_source.count("instanceComposition.") != 1:
            violations.append(
                Violation(
                    service,
                    "VPN Service capability factory must not call back into its composition handle",
                )
            )

        if "Executors.newSingleThreadExecutor" in source:
            violations.append(
                Violation(
                    service,
                    "Android VPN Service durable command executor must not use an unbounded queue",
                )
            )
        bounded_executor_markers = {
            "ThreadPoolExecutor(": "ThreadPoolExecutor",
            "ThreadPoolExecutor.AbortPolicy()": "ThreadPoolExecutor.AbortPolicy",
        }
        for marker, name in bounded_executor_markers.items():
            if marker not in source:
                violations.append(
                    Violation(
                        service,
                        "Android VPN Service durable command executor must retain " + name,
                    )
                )

    if not instance_composition.exists():
        violations.append(
            Violation(instance_composition, "Android VPN Service instance composition handle is missing")
        )
    else:
        handle_source = instance_composition.read_text(encoding="utf-8")
        for marker in (
            "class AndroidVpnServiceInstanceCompositionHandle<",
            "fun installOwnerLease(lease: LeaseT)",
            "fun bindCapability(",
            "disposeRejectedCapability(candidate)",
            "fun updateLanguageTag(expected: CapabilityT, value: String)",
            "fun markForegroundReady(expected: CapabilityT)",
            "fun clearPresentation()",
            "fun presentationFor(",
            "capability === expected",
        ):
            if marker not in handle_source:
                violations.append(
                    Violation(
                        instance_composition,
                        "Android VPN Service instance composition invariant is missing " + marker,
                    )
                )
        if re.search(
            r"ArrayBlockingQueue(?:<[^>]+>)?\s*\(\s*"
            r"DURABLE_COMMAND_TASK_QUEUE_CAPACITY\s*\)",
            source,
        ) is None:
            violations.append(
                Violation(
                    service,
                    "Android VPN Service durable command executor must use "
                    "ArrayBlockingQueue(DURABLE_COMMAND_TASK_QUEUE_CAPACITY)",
                )
            )

        dispatch = _kotlin_function_body(source, "private fun handleDurableDispatchOnActor")
        if dispatch is None:
            violations.append(
                Violation(service, "Android VPN Service durable dispatch handler is missing")
            )
        else:
            for marker in (
                "operationLease.tryStart()",
                "operationLease.cancelBeforeStart()",
            ):
                if marker not in dispatch:
                    violations.append(
                        Violation(
                            service,
                            "Android VPN Service transferable operation lease must retain " + marker,
                        )
                    )
            if re.search(
                r"finally\s*\{[^{}]{0,400}\boperationLease\.close\(\)",
                dispatch,
            ) is None:
                violations.append(
                    Violation(
                        service,
                        "Android VPN Service running operation lease must close from finally",
                    )
                )

        evidence = _kotlin_function_body(source, "private fun durableNativeRuntimeEvidence")
        exact_owner_marker = (
            "processController.mayFinalize(this, capability.ownerLease.generation)"
        )
        if evidence is None or exact_owner_marker not in evidence:
            violations.append(
                Violation(
                    service,
                    "Android VPN Service native evidence must prove the exact capability owner "
                    "generation with processController.mayFinalize",
                )
            )

        replacement_start = source.find("processController.replaceService(")
        replacement_end = source.find("replacement.cleanupRetired", replacement_start)
        replacement = (
            source[replacement_start:replacement_end]
            if replacement_start >= 0 and replacement_end > replacement_start
            else ""
        )
        replacement_markers = (
            "prepareOwnerLease = instanceComposition::installOwnerLease",
            "fenceVpnServiceOwnerReplacementWithRestartGuard(",
            "revokePrevious = previous::fenceDurableOwnershipForReplacement",
        )
        if not replacement or any(marker not in replacement for marker in replacement_markers):
            violations.append(
                Violation(
                    service,
                    "Android VPN Service replacement callback must prepare the new lease and "
                    "restart-guard the previous-owner fence before replacement commit",
                )
            )
        replacement_fence = _kotlin_function_body(
            source,
            "private fun fenceDurableOwnershipForReplacement",
        )
        if replacement_fence is None:
            violations.append(
                Violation(service, "Android VPN Service replacement pre-commit fence is missing")
            )
        else:
            for marker in (
                "retireFrameworkNotificationReplay()",
                "invalidateDurableRecoverySession()",
                "durableAdmission.close()",
                "durableCancellationOwner.establish(DURABLE_REPLACEMENT_RETIREMENT_REASON)",
            ):
                if marker not in replacement_fence:
                    violations.append(
                        Violation(
                            service,
                            "Android VPN Service replacement pre-commit fence must retain " + marker,
                        )
                    )
            if replacement_fence.find("durableAdmission.close()") > replacement_fence.find(
                "invalidateDurableRecoverySession()"
            ):
                violations.append(
                    Violation(
                        service,
                        "Android VPN Service replacement must close admission before invalidating "
                        "the recovery session",
                    )
                )

        cancellation_owner_markers = (
            "internal class AndroidVpnServiceExactCancellationGenerationOwner(",
            "generation ?: nativeWorker.cancelOutstandingOperations(reason).also",
            "private val durableCancellationOwner =",
        )
        for marker in cancellation_owner_markers:
            if marker not in source:
                violations.append(
                    Violation(
                        service,
                        "Android VPN Service exact cancellation owner must retain " + marker,
                    )
                )

        retirement = _kotlin_function_body(source, "private fun retireDurableRuntime")
        retirement_fence = "durableCancellationOwner.establish(reason)"
        retirement_commit = "durableLifecycle.retire(reason)"
        if (
            retirement is None
            or retirement_fence not in retirement
            or retirement_commit not in retirement
            or retirement.index(retirement_fence) > retirement.index(retirement_commit)
        ):
            violations.append(
                Violation(
                    service,
                    "Android VPN Service retirement must establish its exact native cancellation "
                    "fence before asynchronous cleanup scheduling",
                )
            )

        durable_cleanup_start = source.find(
            "private val durableLifecycle = AndroidVpnServiceDurableLifecycleCoordinator"
        )
        durable_cleanup_end = source.find("private val frameworkHostOwner", durable_cleanup_start)
        durable_cleanup_wiring = (
            source[durable_cleanup_start:durable_cleanup_end]
            if durable_cleanup_start >= 0 and durable_cleanup_end > durable_cleanup_start
            else None
        )
        if durable_cleanup_wiring is None:
            violations.append(
                Violation(
                    service,
                    "Android VPN Service durable retirement process-owner wiring is missing",
                )
            )
        else:
            for marker in (
                "cleanupOwner = AndroidNetpilotVpnServiceCleanupProcessOwner",
                "AndroidVpnServiceCleanupKey.DurableRetirement(",
                "processEpoch = processCleanupInstance.processEpoch",
                "confirmOwnerFreeCheckpoint = durableRetirementCompletion::attemptCheckpointIfReady",
                "phaseFailureRequiresProcessRestart =",
                "durablePhysicalAbandonFailureRequiresProcessRestart(",
            ):
                if marker not in durable_cleanup_wiring:
                    violations.append(
                        Violation(
                            service,
                            "Android VPN Service durable retirement wiring must retain " + marker,
                        )
                    )
            for forbidden in (
                "requireDurableCapability()",
                "primaryCleanupScheduler",
                "fallbackCleanupScheduler",
                "dispatchCancellation(",
                "Thread(",
                "Thread.sleep(",
            ):
                if forbidden in durable_cleanup_wiring:
                    violations.append(
                        Violation(
                            service,
                            "Android VPN Service durable retirement wiring must not restore "
                            + forbidden,
                        )
                    )

        if "durableRetirementCompletion.recordLedgerSuperseded()" not in source:
            violations.append(
                Violation(
                    service,
                    "Android VPN Service predecessor cleanup must fence stale ledger checkpoint",
                )
            )

        durable_start = _kotlin_function_body(source, "private fun handleDurableServiceStartOnActor")
        owner_lease_check = (
            "val ownerLease = instanceComposition.ownerLeaseOrNull() ?: run"
        )
        authority_admission = "notificationStartCoordinator.admitServiceStart"
        if (
            durable_start is None
            or owner_lease_check not in durable_start
            or authority_admission not in durable_start
            or durable_start.find(owner_lease_check) > durable_start.find(authority_admission)
        ):
            violations.append(
                Violation(
                    service,
                    "Android VPN Service must freeze its owner generation before durable Authority "
                    "admission",
                )
            )

        cleanup_reporter = _kotlin_function_body(source, "reportFailure =")
        if cleanup_reporter is None or "recordEvent(message)" not in cleanup_reporter:
            violations.append(
                Violation(
                    service,
                    "Android VPN Service lifecycle cleanup failure reporter must remain observable",
                )
            )
        if cleanup_reporter is not None and "markRestartRequired" in cleanup_reporter:
            violations.append(
                Violation(
                    service,
                    "Android VPN Service lifecycle cleanup failure reporter must not permanently "
                    "poison retryable cleanup",
                )
            )

        unadmitted_cleanup = _kotlin_function_body(
            source,
            "private fun scheduleUnadmittedForegroundCleanup",
        )
        if unadmitted_cleanup is not None and "markRestartRequired" in unadmitted_cleanup:
            violations.append(
                Violation(
                    service,
                    "Android VPN Service unadmitted foreground cleanup must not poison the native worker",
                )
            )
        if unadmitted_cleanup is None or "unadmittedForegroundCleanup.schedule(reason)" not in unadmitted_cleanup:
            violations.append(
                Violation(
                    service,
                    "Android VPN Service unadmitted foreground cleanup must use the process owner",
                )
            )
        if unadmitted_cleanup is not None:
            for forbidden in ("dispatchCancellation(", "Thread("):
                if forbidden in unadmitted_cleanup:
                    violations.append(
                        Violation(
                            service,
                            "Android VPN Service unadmitted foreground cleanup must not restore "
                            + forbidden,
                        )
                    )
        rejected_start_cleanup = _kotlin_function_body(source, "private fun stopRejectedServiceStart")
        if (
            rejected_start_cleanup is None
            or "scheduleUnadmittedForegroundCleanup(" not in rejected_start_cleanup
            or "attemptForegroundStop" in rejected_start_cleanup
        ):
            violations.append(
                Violation(
                    service,
                    "Android VPN Service rejected start cleanup must use the process owner scheduler",
                )
            )
        for marker in (
            "AndroidNetpilotVpnServiceCleanupProcessOwner.nextServiceInstance()",
            "durableAdmission.withOpen",
            "durableLogicalCleanup.startForegroundAndMark",
        ):
            if marker not in source:
                violations.append(
                    Violation(
                        service,
                        "Android VPN Service foreground cleanup wiring must retain " + marker,
                    )
                )

        result_publication = _kotlin_function_body(
            source,
            "private fun executeDurableNativeTicket",
        )
        for marker in (
            "activeService !== this",
            "durableLifecycle.runIfActive",
            "durableStartIdFence.finalizeIfLatest",
        ):
            if result_publication is None or marker not in result_publication:
                violations.append(
                    Violation(
                        service,
                        "Android VPN Service asynchronous result presentation must retain " + marker,
                    )
                )

        physical_barrier = _kotlin_function_body(
            source,
            "internal fun completeDurablePhysicalAbandonBarrier",
        )
        first_resource_check = (
            physical_barrier.find("resourcesReleased") if physical_barrier is not None else -1
        )
        cancellation_release = (
            physical_barrier.find("nativeWorker.completeCancellation")
            if physical_barrier is not None
            else -1
        )
        if (
            first_resource_check < 0
            or cancellation_release < 0
            or first_resource_check > cancellation_release
        ):
            violations.append(
                Violation(
                    service,
                    "Android VPN Service physical abandon must verify resources before releasing "
                    "the exact native cancellation barrier",
                )
            )

    if cleanup_process_owner.exists():
        cleanup_source = cleanup_process_owner.read_text(encoding="utf-8")
        for marker in (
            "internal object AndroidNetpilotVpnServiceCleanupProcessOwner",
            "AndroidNetpilotNativeRuntimeProcessIdentity.epoch()",
            "AndroidVpnServiceCleanupBoundedExecutionPort()",
            "AndroidVpnServiceCleanupBoundedDeadlinePort()",
            "reservedDurableCapacity = DURABLE_RETIREMENT_RESERVATION",
            "AndroidVpnServiceCleanupKey.ProvisionalForeground(",
            "AndroidVpnServiceCleanupKey.DurableRetirement",
            "serviceInstanceID = serviceInstance.serviceInstanceID",
            "override fun admitDurable(",
            "override fun signal(",
        ):
            if marker not in cleanup_source:
                violations.append(
                    Violation(
                        cleanup_process_owner,
                        "Android VPN Service process cleanup owner must retain " + marker,
                    )
                )
    elif service.exists():
        violations.append(
            Violation(
                cleanup_process_owner,
                "Android VPN Service process cleanup owner is missing",
            )
        )

    if lifecycle.exists():
        source = lifecycle.read_text(encoding="utf-8")
        for forbidden in (
            "awaitUninterruptibly",
            "awaitNanos(",
            "Thread.sleep(",
            "primaryCleanupScheduler",
            "fallbackCleanupScheduler",
            "dispatchCancellation(",
        ):
            if forbidden in source:
                violations.append(
                    Violation(
                        lifecycle,
                        "Android VPN Service durable retirement must not restore " + forbidden,
                    )
                )
        for marker in (
            "private val cleanupOwner: AndroidVpnServiceCleanupProcessOwnerPort",
            "cleanupOwner.admitDurable(",
            "AndroidVpnServiceCleanupAttemptResult.AwaitSignal(",
            "AndroidVpnServiceCleanupSignal.OperationLeasesQuiescent",
            "AndroidVpnServiceCleanupAttemptResult.RetryAfter(",
            "AndroidVpnServiceCleanupAttemptResult.FailedPermanent(",
            "AndroidVpnServiceCleanupAttemptResult.Completed",
            "signalOperationQuiescence(signalTicket)",
            "fun tryStart(",
            "fun cancelBeforeStart(",
        ):
            if marker not in source:
                violations.append(
                    Violation(
                        lifecycle,
                        "Android VPN Service durable lifecycle must retain " + marker,
                    )
                )

        lease_release = _kotlin_function_body(source, "private fun releaseOperationLease")
        if (
            lease_release is None
            or "lock.withLock" not in lease_release
            or "signalOperationQuiescence(signalTicket)" not in lease_release
            or lease_release.find("lock.withLock") >
                lease_release.find("signalOperationQuiescence(signalTicket)")
        ):
            violations.append(
                Violation(
                    lifecycle,
                    "Android VPN Service final operation lease must signal its exact cleanup "
                    "ticket after the lifecycle lock",
                )
            )

        state_body = _kotlin_function_body(
            source,
            "internal enum class AndroidVpnServicePhysicalAbandonState",
        )
        actual_states = (
            frozenset(
                re.findall(
                    r"(?m)^\s*([A-Z][A-Za-z0-9_]*)\s*,?\s*(?://.*)?$",
                    state_body,
                )
            )
            if state_body is not None
            else frozenset()
        )
        if actual_states != ANDROID_VPN_SERVICE_PHYSICAL_ABANDON_STATES:
            violations.append(
                Violation(
                    lifecycle,
                    "Android VPN Service physical abandon must retain exactly the five states "
                    "Pending, Accepted, Running, Succeeded, and Failed",
                )
            )

        phase_order = _kotlin_function_body(source, "private fun nextPhase")
        if (
            phase_order is None
            or "AndroidVpnServiceDurableRetirementPhase.PhysicalAbandon ->" not in phase_order
            or "AndroidVpnServiceDurableRetirementPhase.ConfirmOwnerFreeCheckpoint" not in phase_order
        ):
            violations.append(
                Violation(
                    lifecycle,
                    "Android VPN Service physical proof must commit before owner-free checkpoint",
                )
            )

    return violations


def check_android_tunnel_transition_owner(repository: Path) -> list[Violation]:
    violations: list[Violation] = []
    android = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android"
    )
    actor = android / "AndroidTunnelTransitionActor.kt"
    service = android / "NetpilotVpnService.kt"
    watchdog = android / "AndroidPlatformDurableRecoveryDeadlineWatchdog.kt"
    if not actor.exists():
        return [Violation(actor, "process-owned bounded tunnel transition owner is missing")]

    source = actor.read_text(encoding="utf-8")
    code = _mask_kotlin_non_code(source)
    for forbidden in (
        "Executors.newSingleThreadExecutor",
        "Executors.newCachedThreadPool",
        "LinkedBlockingQueue",
        "FutureTask",
        "task.get()",
    ):
        if forbidden in code:
            violations.append(
                Violation(
                    actor,
                    f"tunnel transitions must not restore an unbounded or blocking actor: {forbidden}",
                )
            )

    required_markers = (
        "internal object AndroidNetpilotTunnelTransitions",
        "AndroidBoundedReplaceableExecutionLane(",
        "queueCapacity = queueCapacity",
        "maxLiveRetiredLanes = 1",
        "AndroidBoundedDeadlineLane(",
        "capacity: Int = DEFAULT_CAPACITY",
        "const val DEFAULT_CAPACITY = 16",
        "const val HARD_CAPACITY = 64",
        "const val DEFAULT_RUNNING_TIMEOUT_MS = 120_000L",
        "predecessorBudget = saturatedMultiply(",
        "saturatedAdd(runningTimeoutMs, SERIAL_HANDOFF_GRACE_MS)",
        "startDeadlineElapsedMs = startDeadline",
        "task.totalDeadlineElapsedMs = saturatedAdd(",
        "scheduleDeadline(remainingUntil(task.totalDeadlineElapsedMs))",
        "AndroidTunnelTransitionOwnerState.Poisoned",
        "AndroidTunnelTransitionTerminalKind.OwnerPoisonedBeforeStart",
        "execution.recoverAfterUnresponsiveTask(runningEffect.task)",
        "task.runActive = false",
        "override fun isRunning(): Boolean = synchronized(owner.lock)",
        "onAcceptedFailure: (AndroidTunnelTransitionTerminal) -> Unit",
        "failureEffectLocked(effect.task, effect.terminal)",
        "lateCompletionCount += 1",
        "override fun snapshot(): AndroidTunnelTransitionOwnerSnapshot",
    )
    for marker in required_markers:
        if marker not in source:
            violations.append(
                Violation(actor, f"bounded tunnel transition owner invariant is missing: {marker}")
            )

    if re.search(
        r"onAcceptedFailure\s*:\s*\(\s*AndroidTunnelTransitionTerminal\s*\)\s*->\s*Unit\s*=",
        code,
    ):
        violations.append(
            Violation(
                actor,
                "tunnel transition dispatch must not default away its accepted-failure contract",
            )
        )

    execution_scope = _kotlin_named_type_scope(
        source,
        "AndroidTunnelTransitionBoundedExecutionPort",
    )
    execution_calls = [] if execution_scope is None else _kotlin_call_argument_lists(
        execution_scope,
        "AndroidBoundedReplaceableExecutionLane",
    )
    bounded_execution = len(execution_calls) == 1
    if bounded_execution:
        arguments = _normalized_kotlin_code(" ".join(execution_calls[0][1]))
        bounded_execution = (
            re.search(r"\bqueueCapacity\s*=\s*queueCapacity\b", arguments) is not None
            and re.search(r"\bmaxLiveRetiredLanes\s*=\s*1\b", arguments) is not None
        )
    if not bounded_execution:
        violations.append(
            Violation(
                actor,
                "tunnel transition owner must use one bounded replaceable lane with one retired lane",
            )
        )

    task_run = _kotlin_named_function_body(source, "taskRun")
    if task_run is None:
        violations.append(Violation(actor, "tunnel transition task runner is missing"))
    else:
        start_at = task_run.find("val startDeadline = start(task)")
        exact_deadline_at = task_run.find(
            "scheduleDeadline(remainingUntil(task.totalDeadlineElapsedMs))"
        )
        action_at = task_run.find("task.action()")
        if not (0 <= start_at < exact_deadline_at < action_at):
            violations.append(
                Violation(
                    actor,
                    "tunnel transition running deadline must be installed from actual start before action",
                )
            )

    expire_total = _kotlin_named_function_body(source, "expireTotal")
    if expire_total is None:
        violations.append(Violation(actor, "tunnel transition total-timeout handler is missing"))
    else:
        recover_at = expire_total.find("execution.recoverAfterUnresponsiveTask(runningEffect.task)")
        callbacks_at = expire_total.find("effects.forEach(::applyFailureEffect)")
        if not (0 <= recover_at < callbacks_at):
            violations.append(
                Violation(
                    actor,
                    "tunnel transition timeout must retire the stuck lane before failure callbacks",
                )
            )

    production_call_count = 0
    for caller in (service, watchdog):
        if not caller.exists():
            continue
        caller_source = caller.read_text(encoding="utf-8")
        calls = _kotlin_call_argument_lists(
            caller_source,
            "AndroidNetpilotTunnelTransitions.dispatch",
        )
        production_call_count += len(calls)
        for _, arguments in calls:
            normalized = _normalized_kotlin_code(" ".join(arguments))
            if re.search(r"\bonAcceptedFailure\s*=", normalized) is None:
                violations.append(
                    Violation(
                        caller,
                        "every tunnel transition dispatch must settle accepted-never-run through "
                        "onAcceptedFailure",
                    )
                )
    if production_call_count == 0:
        violations.append(Violation(service, "production tunnel transition dispatches are missing"))

    return violations


def check_android_runtime_monitor_connection_owner(repository: Path) -> list[Violation]:
    """Keep monitor connection ownership exact while isolating bounded telemetry failures."""

    violations: list[Violation] = []
    android = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android"
    )
    owner = android / "AndroidRuntimeMonitorConnectionOwner.kt"
    telemetry_owner = android / "AndroidRuntimeMonitorTelemetryOwner.kt"
    monitor = android / "RuntimeConnectionMonitor.kt"
    coordinator = android / "AndroidRuntimeMonitorCoordinator.kt"
    runtime_cache = android / "RuntimeConfigCache.kt"
    event_buffer = android / "RuntimeEventCoalescingBuffer.kt"
    planning_port = android / "AndroidHostInternalRuntimeCore.kt"
    probe_gate = android / "RuntimeProbeGate.kt"
    metric_consequences = android / "AndroidPathProbePorts.kt"
    service = android / "NetpilotVpnService.kt"
    required_files = (
        owner,
        telemetry_owner,
        monitor,
        coordinator,
        runtime_cache,
        event_buffer,
        planning_port,
        probe_gate,
        metric_consequences,
        service,
    )
    missing = [path for path in required_files if not path.exists()]
    if missing:
        return [
            Violation(path, "exact runtime-monitor connection owner boundary is missing")
            for path in missing
        ]

    owner_source = owner.read_text(encoding="utf-8")
    owner_markers = (
        "internal data class AndroidRuntimeMonitorConnectionTicket(",
        "internal object AndroidNetpilotRuntimeMonitorConnectionProcessOwner",
        "private var activeTask: ActiveTask? = null",
        "acceptTicket(ticket)",
        "thread.start()",
        "owned.thread.join(timeoutMs)",
        "poisonAfterUnlock?.let(poisonProcess)",
        "AndroidNetpilotTunnelNativeWorker.markRestartRequired(detail)",
    )
    for marker in owner_markers:
        if marker not in owner_source:
            violations.append(
                Violation(
                    owner,
                    f"runtime-monitor connection owner invariant is missing: {marker}",
                )
            )

    telemetry_source = telemetry_owner.read_text(encoding="utf-8")
    telemetry_markers = (
        "internal data class AndroidRuntimeMonitorTelemetryLease(",
        "internal data class AndroidRuntimeMonitorTelemetryClaim(",
        "internal object AndroidNetpilotRuntimeMonitorTelemetryProcessOwner",
        "AndroidBoundedReplaceableExecutionLane(",
        "acceptLease(lease)",
        "queuePositionStartBudget(kind, kindCount)",
        "fun isCurrent(claim: AndroidRuntimeMonitorTelemetryClaim)",
        "expireBeforeStart(task)",
        "expireRunning(task)",
        "recoverAfterNeverStartedTask(effect.task)",
        "recoverAfterUnresponsiveTask(effect.task)",
        "effect.task.finished.await(remaining, TimeUnit.NANOSECONDS)",
        "poisonLocked(",
        'NetpilotLog.e("NetpilotRuntime", detail)',
    )
    for marker in telemetry_markers:
        if marker not in telemetry_source:
            violations.append(
                Violation(
                    telemetry_owner,
                    f"runtime-monitor telemetry owner invariant is missing: {marker}",
                )
            )
    telemetry_code = _mask_kotlin_non_code(telemetry_source)
    for forbidden in (
        "AndroidNetpilotTunnelNativeWorker",
        "markRestartRequired(",
    ):
        if forbidden in telemetry_code:
            violations.append(
                Violation(
                    telemetry_owner,
                    "runtime-monitor telemetry process poison must not mark the native worker "
                    f"for restart: {forbidden}",
                )
            )
    if telemetry_source.count("recoverAfterUnresponsiveTask(effect.task)") < 2:
        violations.append(
            Violation(
                telemetry_owner,
                "runtime-monitor telemetry deadline and stop paths must both retire stuck lanes",
            )
        )
    deadline_body = _kotlin_named_function_body(
        telemetry_source,
        "failClaimForDeadline",
    )
    deadline_code = (
        _mask_kotlin_non_code(deadline_body) if deadline_body is not None else ""
    )
    if deadline_body is None or not all(
        marker in deadline_code
        for marker in (
            "currentLease != task.claim.lease",
            "tasksByID[task.claim.claimID] !== task",
            "task.phase != expectedPhase",
            "terminalizeLocked(",
            "prepareTerminalEffects(listOf(effect))",
        )
    ):
        violations.append(
            Violation(
                telemetry_owner,
                "runtime-monitor telemetry deadline must terminate only the exact claim",
            )
        )
    if deadline_body is not None and any(
        forbidden in deadline_code
        for forbidden in (
            "currentLease = null",
            "terminalizeLeaseLocked(",
        )
    ):
        violations.append(
            Violation(
                telemetry_owner,
                "runtime-monitor telemetry deadline must not revoke the current lease",
            )
        )

    monitor_source = monitor.read_text(encoding="utf-8")
    monitor_code = _mask_kotlin_non_code(monitor_source)
    monitor_literal_code = _mask_kotlin_non_code(monitor_source, mask_literals=False)
    for retired in (
        "RuntimeMonitorTaskLauncher",
        "RuntimeMonitorThreadLauncher",
        "connectionTaskLauncher",
        "kotlin.concurrent.thread",
        "Executors.newSingleThreadExecutor",
        "probeExecutor",
        "RuntimeEventBatchQueue",
    ):
        if retired in monitor_code:
            violations.append(
                Violation(
                    monitor,
                    f"runtime monitor must not restore raw connection launcher: {retired}",
                )
            )
    for marker in (
        "val constraintClass = runtimeFlowConstraintClass(snapshot, runtimePlan, nativeCustodyVerified = custody != null)",
        "val adaptiveEvidence = constraintClass != RuntimeFlowConstraintClass.Fixed",
        "val sampleMapping = if (adaptiveEvidence)",
        'kind == "profile_fallback" || kind == "unmatched"',
        "RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY_FIXED -> RuntimeFlowConstraintClass.Fixed",
        "RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY ->",
    ):
        if marker not in monitor_literal_code:
            violations.append(
                Violation(
                    monitor,
                    f"legacy learning must retain real rule-resolution scope fence: {marker}",
                )
            )
    processing_body = _kotlin_named_function_body(monitor_source, "processConnectionSnapshots")
    closed_loop = None if processing_body is None else _named_brace_scope(
        processing_body, r"\bfor\s*\(snapshot\s+in\s+closedSnapshots\)",
    )
    loop_code = re.sub(r"\s+", " ", _mask_kotlin_non_code(closed_loop or ""))
    custody_markers = (
        "val custody = snapshot.flowNetworkCustody.takeIf { flowNetworkCustody.live(it, nowMs()) }",
        "val currentCustody = custody != null && routePlanNetworkContextProvider() == custody.network && "
        "runtimePlan.networkContext == custody.network && contextID == custody.networkContextID",
        "val constraintClass = runtimeFlowConstraintClass(snapshot, runtimePlan, nativeCustodyVerified = custody != null)",
        "val adaptiveEvidence = constraintClass != RuntimeFlowConstraintClass.Fixed",
        "if (suspect && adaptiveEvidence && currentCustody && contextID.isNotBlank())",
        "adaptiveEvidence && currentCustody && snapshot.closed",
        "val sampleMapping = if (adaptiveEvidence)",
    )
    custody_positions = tuple(loop_code.find(marker) for marker in custody_markers)
    constraint_body = _kotlin_named_function_body(monitor_source, "runtimeFlowConstraintClass")
    native_branch = None if constraint_body is None else _named_brace_scope(
        constraint_body, r"\bif\s*\(nativeCustodyVerified\)",
    )
    expected_native_branch = """
        if (nativeCustodyVerified) {
            val native = snapshot.nativePlanCustody ?: return RuntimeFlowConstraintClass.Fixed
            val winner = snapshot.routePlanWinnerAdapter.ifBlank { snapshot.outbound }
            if (snapshot.routePlanGeneration != native.planGeneration || !sameRuntimeAdapter(winner, snapshot.outbound) ||
                !sameRuntimeAdapter(winner, snapshot.routePlanRecommendedAdapter) &&
                !sameRuntimeAdapter(winner, snapshot.routePlanSecondaryAdapter)) {
                return RuntimeFlowConstraintClass.Fixed
            }
        }
    """
    constraint_code = re.sub(r"\s+", " ", _mask_kotlin_non_code(constraint_body or "", mask_literals=False))
    constraint_positions = tuple(constraint_code.find(marker) for marker in (
        "if (decision.routePlan == null) return RuntimeFlowConstraintClass.Fixed",
        "if (!ROUTE_RULE_FINGERPRINT.matches(snapshot.routeRuleFingerprint))",
        "if (nativeCustodyVerified)",
        "return when (decision.selection.source)",
    ))
    if (
        min(custody_positions) < 0
        or tuple(sorted(custody_positions)) != custody_positions
        or min(constraint_positions) < 0
        or tuple(sorted(constraint_positions)) != constraint_positions
        or re.sub(r"\s+", "", _mask_kotlin_non_code(native_branch or ""))
        != re.sub(r"\s+", "", expected_native_branch)
        or "nativeCustodyVerified: Boolean = false" not in re.sub(r"\s+", " ", monitor_code)
    ):
        violations.append(Violation(
            monitor,
            "legacy learning custody proof must bind live flow custody before classification and retain native plan/generation/winner plus current-network scope guards",
        ))
    for marker in (
        "telemetryOwner.attach(",
        "acceptLease = { lease ->",
        "telemetryLease = lease",
        "AndroidRuntimeMonitorTelemetryKind.Event",
        "AndroidRuntimeMonitorTelemetryKind.Probe",
        "telemetryOwner.stop(it, telemetryStopTimeoutMs)",
        "isCurrent = { isTelemetryClaimCurrent(claim) }",
    ):
        if marker not in monitor_code:
            violations.append(
                Violation(
                    monitor,
                    f"runtime monitor telemetry ownership invariant is missing: {marker}",
                )
            )
    if monitor_code.count("telemetryOwner.admit(") < 2:
        violations.append(
            Violation(monitor, "event and probe work must both enter the telemetry owner")
        )
    planning_code = _mask_kotlin_non_code(planning_port.read_text(encoding="utf-8"))
    if (
        "maxDrainItems = MAX_EVENT_DRAIN_ITEMS" not in monitor_code
        or "const val MAX_EVENT_DRAIN_ITEMS = AndroidRuntimePathPlanningPort.MAX_ADDITIONAL_HOSTS"
        not in monitor_code
        or not re.search(r"(?m)^\s*const val MAX_ADDITIONAL_HOSTS = 16\s*$", planning_code)
    ):
        violations.append(
            Violation(
                monitor,
                "runtime event drain must remain a 16-item bounded claim",
            )
        )
    for marker in (
        "MihomoConnectProbeClient()::probe",
        "routePlan.primary",
        "routePlan.secondary",
        "MihomoConnectProbeRequest(",
        "task.paths.zip(results)",
        "result.failure?.wireValue.orEmpty()",
    ):
        if marker not in monitor_source:
            violations.append(
                Violation(
                    monitor,
                    f"automatic runtime connect-only probe invariant is missing: {marker}",
                )
            )
    for retired in (
        "MihomoDelayProbeRequest",
        "automaticProbeBudgetMs",
        'targetURL = "https://',
    ):
        if retired in monitor_code:
            violations.append(
                Violation(
                    monitor,
                    f"automatic runtime probe must not restore business-host HTTP probing: {retired}",
                )
            )

    metric_report = _kotlin_named_function_body(monitor_source, "reportMetricSamples")
    if metric_report is None or not all(
        marker in metric_report
        for marker in (
            "if (!isTelemetryClaimCurrent(claim)) return",
            "runtimeEvidencePort.reportMetricSamples(provenance, batch)",
            "isCurrent = { isTelemetryClaimCurrent(claim) }",
        )
    ):
        violations.append(
            Violation(
                monitor,
                "metric evidence and Host consequences must be fenced by the exact telemetry claim",
            )
        )
    observation_report = _kotlin_named_function_body(
        monitor_source,
        "reportRuntimeObservations",
    )
    if observation_report is None or not all(
        marker in observation_report
        for marker in (
            "if (!isTelemetryClaimCurrent(claim)) return",
            "runtimeEvidencePort.reportRuntimeObservations(",
            "connectionEvidenceProvenance(),",
        )
    ):
        violations.append(
            Violation(
                monitor,
                "runtime observations must be fenced by the exact telemetry claim",
            )
        )
    # OP118 has its own receipt. Later OP123 planning cannot acknowledge a
    # different version or replay a successfully delivered observation.
    processing = _mask_kotlin_non_code(processing_body or "")
    if (processing.count("acknowledge()") != 1 or not re.search(
        r"reportRuntimeObservations\(observations, claim\)\s*\?: return\s+"
        r"acknowledge\(\)\s+settleReportedConnectionSnapshots\(snapshots\)",
        processing,
    )):
        violations.append(Violation(monitor, "observation receipt must precede follow-up work"))
    if not all(marker in planning_code for marker in (
        "require(additional.size <= AndroidRuntimePathPlanningPort.MAX_ADDITIONAL_HOSTS)",
        "root.additionalPlansCount == request.additionalHostsCount",
        "val expected = request.getAdditionalHosts(index)",
        "item.host == expected && item.hasPlan() && item.plan.additionalPlansCount == 0",
    )):
        violations.append(Violation(planning_port, "runtime batch must validate all ordered leaf plans"))
    if (processing.count("planRuntimePathRefreshing(") != 1 or
            "planRuntimePathRefreshing(" in loop_code):
        violations.append(Violation(monitor, "one plan batch must cover every host in a drain"))
    for marker in (
        "val reportedCoreStateVersion = reportRuntimeObservations(observations, claim)",
        "val initial = runtimeConfigDataCovering(reportedCoreStateVersion)",
        "val plans = planRuntimePathRefreshing(initial, hosts, reportedCoreStateVersion, claim) ?: return",
        "val runtimeData = plans.snapshot",
        "retryPendingConnectionEvents()",
        "flushUnsettledConnectionsOnShutdown()",
    ):
        if marker not in monitor_code:
            violations.append(
                Violation(
                    monitor,
                    f"runtime observation retry/settlement invariant is missing: {marker}",
                )
            )
    runtime_state_fence = _kotlin_named_function_body(
        monitor_source,
        "runtimeConfigDataCovering",
    )
    if runtime_state_fence is None or not all(
        marker in runtime_state_fence
        for marker in (
            "cached?.stateVersion?.covers(minimum) == true",
            "runtimeConfigData(force = true)",
            "it.stateVersion.covers(minimum)",
        )
    ):
        violations.append(
            Violation(
                monitor,
                "runtime planning must refresh until its snapshot covers the observation receipt",
            )
        )
    planning_refresh = _kotlin_named_function_body(
        monitor_source,
        "planRuntimePathRefreshing",
    )
    if planning_refresh is None or not all(
        marker in planning_refresh
        for marker in (
            "repeat(MAX_RUNTIME_PLAN_REFRESH_ATTEMPTS)",
            "failure.isRuntimePlanningStateConflict()",
            "runtimeConfigData(force = true)",
            "refreshed.stateVersion.covers(minimum)",
            "refreshed.stateVersion == snapshot.stateVersion",
            "snapshot = refreshed",
        )
    ):
        violations.append(
            Violation(
                monitor,
                "runtime planning conflicts must perform a bounded fresh-snapshot retry",
            )
        )
    planning_conflict = _kotlin_named_function_body(
        monitor_source,
        "Throwable.isRuntimePlanningStateConflict",
    )
    if planning_conflict is None or not all(
        marker in planning_conflict
        for marker in (
            "ErrorCode.ERROR_CODE_CONFLICT",
            "operation.retryable",
            'violation.field == "plan_runtime_paths.context.expected_state_version"',
        )
    ):
        violations.append(
            Violation(
                monitor,
                "runtime planning retry must recognize only the typed StateVersion conflict",
            )
        )
    probe_host = _kotlin_named_function_body(monitor_source, "probeHost")
    if (
        probe_host is None
        or probe_host.count("isTelemetryClaimCurrent(claim)") < 2
        or probe_host.count("probeEnvironment(") < 2
        or "connectProbe(" not in probe_host
    ):
        violations.append(
            Violation(
                monitor,
                "connect-only probe must recheck telemetry and network context before and after native return",
            )
        )
    process_snapshots = _kotlin_named_function_body(
        monitor_source,
        "processConnectionSnapshots",
    )
    probe_host_soon = _kotlin_named_function_body(monitor_source, "probeHostSoon")
    if (
        process_snapshots is None
        or "reactiveProbeTask(snapshot, runtimePlan)?.let(::probeHostSoon)" not in process_snapshots
        or probe_host_soon is None
        or not all(
            marker in probe_host_soon
            for marker in (
                "probeGate.tryStartProbe(task.matchKey.cacheKey(), task.environment)",
                "coalesceKey = probeStart.scopedKey",
                "probeGate.finishProbe(probeStart, success = true)",
                "probeGate.finishProbe(probeStart, success = false)",
            )
        )
    ):
        violations.append(
            Violation(
                monitor,
                "automatic runtime probes must coalesce by context and match key",
            )
        )

    event_buffer_source = event_buffer.read_text(encoding="utf-8")
    event_buffer_code = _mask_kotlin_non_code(event_buffer_source)
    for marker in (
        "class RuntimeEventCoalescingBuffer<K, T>(",
        "linkedMapOf<K, PendingRuntimeEvent<T>>()",
        "RuntimeEventBufferOffer.Coalesced",
        "pending.size >= maxPendingItems",
        "if (!acknowledged || !completed || pending.isEmpty())",
        "if (consume(items)) acknowledge()",
        "consume(attempted.map { it.second.value }) { acknowledged = true }",
        "pending[key]?.version == delivered.version",
        "capacityVictimLocked(incoming: T)",
        "fun stop()",
    ):
        if marker not in event_buffer_source:
            violations.append(
                Violation(event_buffer, f"runtime event coalescing invariant is missing: {marker}")
            )
    if "Executor" in event_buffer_code:
        violations.append(
            Violation(event_buffer, "runtime event buffer must not own an execution lane")
        )
    exact_drain_claim_signatures = (
        re.search(
            r"\bdata\s+class\s+RuntimeEventDrainClaim\s*\(",
            event_buffer_code,
        ),
        re.search(
            r"\bfun\s+currentDrainClaim\s*\(\s*\)\s*:\s*"
            r"RuntimeEventDrainClaim\s*\?",
            event_buffer_code,
        ),
        re.search(
            r"\bfun\s+drain\s*\(\s*claim\s*:\s*RuntimeEventDrainClaim\s*,",
            event_buffer_code,
        ),
        re.search(
            r"\bfun\s+drainWithReceipt\s*\(\s*claim\s*:\s*RuntimeEventDrainClaim\s*,",
            event_buffer_code,
        ),
        re.search(
            r"\bfun\s+releaseDrain\s*\(\s*claim\s*:\s*RuntimeEventDrainClaim\s*\)",
            event_buffer_code,
        ),
    )
    if any(match is None for match in exact_drain_claim_signatures):
        violations.append(
            Violation(
                event_buffer,
                "runtime event drain and release must require an exact RuntimeEventDrainClaim",
            )
        )
    for tokenless_api in (
        r"\bfun\s+drain(?:WithReceipt)?\s*\(\s*consume\s*:",
        r"\bfun\s+releaseDrain\s*\(\s*\)",
    ):
        if re.search(tokenless_api, event_buffer_code) is not None:
            violations.append(
                Violation(
                    event_buffer,
                    "runtime event buffer must not expose tokenless drain or release",
                )
            )
    drain_body = _kotlin_named_function_body(event_buffer_source, "drainWithReceipt")
    drain_code = _mask_kotlin_non_code(drain_body) if drain_body is not None else ""
    if (
        drain_body is None
        or re.search(
            r"\bpending\s*\.\s*entries\s*\.\s*take\s*\(\s*maxDrainItems\s*\)"
            r"\s*\.\s*map\b",
            drain_code,
        )
        is None
        or drain_code.count("consume(") != 1
        or re.search(r"\b(?:while|for)\s*\(|\bdo\s*\{", drain_code) is not None
    ):
        violations.append(
            Violation(
                event_buffer,
                "runtime event drain must consume exactly one bounded batch per claim",
            )
        )
    if (
        drain_body is None
        or not re.search(
            r"ownedDrainGeneration != claim\.generation\s*\)\s*\{\s*return\s*\}"
            r".*?consume\(.*?finally\s*\{\s*synchronized\(lock\)\s*\{\s*"
            r"if \(!stopped && drainOwned && ownedDrainGeneration == claim\.generation\)\s*\{\s*"
            r"if \(acknowledged\)\s*\{.*?pending\[key\]\?\.version == delivered\.version",
            drain_code,
            re.DOTALL,
        )
        or drain_code.count("releaseDrainLocked(claim.generation)") < 2
    ):
        violations.append(
            Violation(
                event_buffer,
                "runtime event drain must fence its exact claim before consume and acknowledgement",
            )
        )
    release_drain_locked = _kotlin_named_function_body(
        event_buffer_source,
        "releaseDrainLocked",
    )
    if (
        release_drain_locked is None
        or "drainOwned && ownedDrainGeneration == generation"
        not in release_drain_locked
    ):
        violations.append(
            Violation(
                event_buffer,
                "runtime event release must settle only its exact drain generation",
            )
        )
    schedule_event_drain = _kotlin_named_function_body(
        monitor_source,
        "scheduleEventDrain",
    )
    if (
        schedule_event_drain is None
        or schedule_event_drain.count("eventBuffer.drain") != 1
    ):
        violations.append(
            Violation(
                monitor,
                "one runtime event telemetry claim must invoke exactly one buffer drain",
            )
        )
    if (
        schedule_event_drain is None
        or "val drainClaim = eventBuffer.currentDrainClaim() ?: return"
        not in schedule_event_drain
        or "eventBuffer.drainWithReceipt(drainClaim) { batch, acknowledge ->" not in schedule_event_drain
        or "processConnectionSnapshots(batch, claim, acknowledge)" not in schedule_event_drain
        or "handleTelemetryTerminal(terminal, drainClaim)" not in schedule_event_drain
        or schedule_event_drain.count("eventBuffer.releaseDrain(drainClaim)") < 2
    ):
        violations.append(
            Violation(
                monitor,
                "runtime event telemetry must pass the exact drain claim through "
                "drain, release, and terminal handling",
            )
        )
    for tokenless_call in (
        r"\beventBuffer\s*\.\s*drain(?:WithReceipt)?\s*(?:\(\s*\)|\{)",
        r"\beventBuffer\s*\.\s*releaseDrain\s*\(\s*\)",
    ):
        if re.search(tokenless_call, monitor_code) is not None:
            violations.append(
                Violation(
                    monitor,
                    "runtime monitor must not call event drain or release without its token",
                )
            )

    probe_gate_source = probe_gate.read_text(encoding="utf-8")
    suspicious_probe = _kotlin_named_function_body(
        probe_gate_source,
        "shouldProbeSuspiciousHost",
    )
    clear_suspect = _kotlin_named_function_body(probe_gate_source, "clearSuspect")
    if (
        suspicious_probe is None
        or "scopedKey(contextID, matchKey.cacheKey())" not in suspicious_probe
        or clear_suspect is None
        or "suspectCounts.remove(scopedKey(contextID, matchKey.cacheKey()))" not in clear_suspect
    ):
        violations.append(
            Violation(
                probe_gate,
                "runtime probe suspicion and pending work must share context-scoped match identity",
            )
        )
    for marker in (
        "environment.allowsActiveProbe",
        "environment.activeProbeLimit",
        "cooldownFor(previous.consecutiveFailures)",
        "MAX_PROBE_COOLDOWN_MS",
        "maxPendingProbes in 1..4",
    ):
        if marker not in probe_gate_source:
            violations.append(
                Violation(
                    probe_gate,
                    f"runtime probe scheduler bound is missing: {marker}",
                )
            )

    cache_source = runtime_cache.read_text(encoding="utf-8")
    for marker in (
        "private val state = AtomicReference(emptyState())",
        "val before = state.get()",
        "state.compareAndSet(before, next)",
        "state.set(emptyState())",
    ):
        if marker not in cache_source:
            violations.append(
                Violation(
                    runtime_cache,
                    f"runtime config cache atomic snapshot invariant is missing: {marker}",
                )
            )

    consequence_source = metric_consequences.read_text(encoding="utf-8")
    consequence_body = _kotlin_named_function_body(
        consequence_source,
        "installMetricSampleCommitConsequences",
    )
    if consequence_body is None or consequence_body.count("if (!isCurrent()) return null") < 2:
        violations.append(
            Violation(
                metric_consequences,
                "expiry persistence and Host snapshot staging must recheck the exact claim",
            )
        )
    start_body = _kotlin_named_function_body(monitor_source, "start")
    if start_body is None or not all(
        marker in start_body
        for marker in (
            "connectionOwner.launch(",
            "acceptTicket = { ticket ->",
            "connectionTicket = ticket",
            "task = ::connectCommandClient",
        )
    ):
        violations.append(
            Violation(
                monitor,
                "runtime monitor start must publish an exact owner ticket before connect starts",
            )
        )
    fatal_telemetry_markers = (
        "publishConnectionFailure(",
        "onConnectionFailed(",
        "connectionState = ConnectionState.Failed",
        "stopped = true",
        "connection?.disconnect()",
        "shutdownWorkers()",
        "throw ",
    )
    if start_body is None:
        attachment_region = ""
    else:
        attachment_at = start_body.find(
            "if (telemetryAttachment is AndroidRuntimeMonitorTelemetryAttachResult.Rejected)"
        )
        connection_launch_at = start_body.find(
            "val admission = connectionOwner.launch(",
            max(attachment_at, 0),
        )
        attachment_region = (
            start_body[attachment_at:connection_launch_at]
            if 0 <= attachment_at < connection_launch_at
            else ""
        )
    if (
        "recordTelemetryFailure(" not in attachment_region
        or any(marker in attachment_region for marker in fatal_telemetry_markers)
    ):
        violations.append(
            Violation(
                monitor,
                "runtime telemetry attachment rejection must remain non-fatal to the monitor",
            )
        )
    terminal_body = _kotlin_named_function_body(
        monitor_source,
        "handleTelemetryTerminal",
    )
    telemetry_failure_body = _kotlin_named_function_body(
        monitor_source,
        "recordTelemetryFailure",
    )
    if (
        terminal_body is None
        or "recordTelemetryFailure(" not in terminal_body
        or any(marker in terminal_body for marker in fatal_telemetry_markers)
        or telemetry_failure_body is None
        or any(marker in telemetry_failure_body for marker in fatal_telemetry_markers)
    ):
        violations.append(
            Violation(
                monitor,
                "runtime telemetry terminal handling must not disconnect the monitor",
            )
        )
    terminal_signature = re.search(
        r"\bfun\s+handleTelemetryTerminal\s*\(\s*"
        r"terminal\s*:\s*AndroidRuntimeMonitorTelemetryTerminal\s*,\s*"
        r"eventDrainClaim\s*:\s*RuntimeEventDrainClaim\s*\?\s*=\s*null\s*,?\s*\)",
        monitor_code,
    )
    if (
        terminal_signature is None
        or terminal_body is None
        or schedule_event_drain is None
        or "handleTelemetryTerminal(terminal, drainClaim)"
        not in schedule_event_drain
        or terminal_body.count(
            "eventDrainClaim?.let(eventBuffer::releaseDrain)"
        )
        < 2
    ):
        violations.append(
            Violation(
                monitor,
                "runtime telemetry terminal callback must carry and release only its exact "
                "event drain claim",
            )
        )
    if (
        terminal_body is None
        or "eventBuffer.needsDrainClaim()" not in terminal_body
        or "scheduleEventDrain()" not in terminal_body
    ):
        violations.append(
            Violation(
                monitor,
                "a completed event batch must hand remaining payload to a successor claim",
            )
        )
    active_offset = monitor_code.find("override val active: Boolean")
    await_offset = monitor_code.find("override fun awaitConnected", active_offset)
    active_region = (
        monitor_code[active_offset:await_offset]
        if 0 <= active_offset < await_offset
        else ""
    )
    if "connectionState == ConnectionState.Connected" not in active_region:
        violations.append(
            Violation(monitor, "runtime monitor active proof must require connected acknowledgement")
        )
    await_body = _kotlin_named_function_body(monitor_source, "awaitConnected")
    if await_body is None or not all(
        marker in await_body for marker in ("connectionReady.await", "signalled && active")
    ):
        violations.append(
            Violation(monitor, "runtime monitor await must use the exact connected latch")
        )
    connected_body = _kotlin_named_function_body(monitor_source, "connected")
    if connected_body is None or not all(
        marker in connected_body
        for marker in (
            "connectionState != ConnectionState.Starting",
            "connectionState = ConnectionState.Connected",
            "connectionReady.countDown()",
        )
    ):
        violations.append(
            Violation(monitor, "only the Mihomo connected callback may acknowledge readiness")
        )
    stop_body = _kotlin_named_function_body(monitor_source, "stop")
    if stop_body is None:
        violations.append(Violation(monitor, "runtime monitor bounded stop is missing"))
    else:
        disconnect_at = stop_body.find("connection?.disconnect()")
        exact_stop_at = stop_body.find(
            "connectionOwner.stop(it, connectionStopTimeoutMs)"
        )
        shutdown_at = stop_body.find("shutdownWorkers()")
        if not (0 <= disconnect_at < exact_stop_at < shutdown_at):
            violations.append(
                Violation(
                    monitor,
                    "runtime monitor stop must disconnect then exact-join before worker shutdown",
                )
            )
        if "AndroidRuntimeMonitorConnectionStopKind.TimedOut" not in stop_body:
            violations.append(
                Violation(monitor, "runtime monitor stop must fail closed on connection timeout")
            )

    coordinator_source = coordinator.read_text(encoding="utf-8")
    if "const val DEFAULT_CONNECTION_START_TIMEOUT_MS = 10_000L" not in coordinator_source:
        violations.append(
            Violation(coordinator, "runtime monitor connected acknowledgement must be bounded at 10s")
        )
    for marker in (
        "fun claimFailureAndStop(",
        "AndroidRuntimeMonitorFailureClaim(",
        "stopFailure = stopRetiring(entry)",
    ):
        if marker not in coordinator_source:
            violations.append(
                Violation(
                    coordinator,
                    f"runtime monitor exact failure-stop invariant is missing: {marker}",
                )
            )
    if not all(
        marker in coordinator_source
        for marker in (
            "private var lastStoppedLease: AndroidRuntimeMonitorLease? = null",
            "?: return@synchronized exactStopAlreadyCompleted(lease)",
        )
    ):
        violations.append(
            Violation(
                coordinator,
                "runtime monitor completed exact stop receipt is missing",
            )
        )
    stop_retiring_body = _kotlin_named_function_body(
        coordinator_source,
        "stopRetiring",
    )
    if stop_retiring_body is None or not all(
        marker in stop_retiring_body
        for marker in (
            "entry.monitor.stop()",
            "if (failure == null)",
            "retiring = null",
            "lastStoppedLease = entry.lease",
        )
    ):
        violations.append(
            Violation(
                coordinator,
                "runtime monitor stop must retain failures and publish only an exact successful-stop receipt",
            )
        )
    claim_offset = coordinator_source.find("fun claimFailureAndStop(")
    claim_region = coordinator_source[claim_offset:claim_offset + 900]
    if claim_offset < 0 or "synchronized(operationLock) {" not in claim_region:
        violations.append(
            Violation(
                coordinator,
                "runtime monitor failure claim and bounded stop must serialize with replacement",
            )
        )

    service_source = service.read_text(encoding="utf-8")
    if "sessionRef = request.sessionRef" not in service_source:
        violations.append(
            Violation(service, "runtime telemetry lease must retain the exact tunnel session ref")
        )
    claim_handler = _kotlin_named_function_body(
        service_source,
        "claimAndRetireDisconnectedRuntimeMonitor",
    )
    if claim_handler is None or not all(
        marker in claim_handler
        for marker in (
            "runtimeMonitorCoordinator.claimFailureAndStop(failure.lease)",
            "claim.stopFailure?.let",
            "AndroidNetpilotTunnelNativeWorker.markRestartRequired(detail)",
        )
    ):
        violations.append(
            Violation(
                service,
                "runtime monitor failure paths must exact-claim, bounded-stop, and poison on failure",
            )
        )
    checkpoint = _kotlin_named_function_body(
        service_source,
        "completeDurablePhysicalAbandonBarrier",
    )
    if checkpoint is None or "!state.restartRequired" not in checkpoint:
        violations.append(
            Violation(
                service,
                "runtime monitor process poison must keep the owner-free checkpoint closed",
            )
        )
    return violations


def check_android_uint64_graph_generation_boundary(repository: Path) -> list[Violation]:
    """Keep protobuf uint64 graph identities valid across the signed JVM API."""

    path = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
        "AndroidHostInternalRuntimeCore.kt"
    )
    if not path.exists():
        return [Violation(path, "Android uint64 graph-generation boundary is missing")]
    source = _mask_kotlin_non_code(path.read_text(encoding="utf-8"))
    marker = "response.graphGeneration != 0L"
    if source.count(marker) != 2:
        return [
            Violation(
                path,
                "plan and snapshot graph generations must validate protobuf uint64 as non-zero "
                "raw JVM Long bits",
            )
        ]
    if re.search(r"\bresponse\.graphGeneration\s*[<>]=?\s*0L?\b", source):
        return [
            Violation(
                path,
                "protobuf uint64 graph generation must not use signed JVM ordering",
            )
        ]
    return []


def check_android_vpn_notification_stop_owner(repository: Path) -> list[Violation]:
    """Keep notification Stop target-bound across the exact foreground-Service handoff."""

    violations: list[Violation] = []
    stop = repository / ANDROID_VPN_NOTIFICATION_STOP_SOURCE
    target = repository / ANDROID_VPN_NOTIFICATION_STOP_TARGET_SOURCE
    service_flow = repository / ANDROID_VPN_NOTIFICATION_STOP_SERVICE_FLOW_SOURCE
    service = repository / ANDROID_VPN_SERVICE_SOURCE
    notification_start_coordinator = (
        repository / ANDROID_VPN_SERVICE_NOTIFICATION_START_COORDINATOR_SOURCE
    )
    start_id_fence = repository / ANDROID_VPN_SERVICE_START_ID_FENCE_SOURCE
    controller = repository / ANDROID_VPN_NOTIFICATION_CONTROLLER_SOURCE
    receipt = repository / ANDROID_PLATFORM_NOTIFICATION_RECEIPT_SOURCE
    request = repository / ANDROID_PLATFORM_NOTIFICATION_REQUEST_SOURCE
    receipt_android_test = repository / ANDROID_VPN_NOTIFICATION_RECEIPT_INSTRUMENTED_TEST_SOURCE
    stop_intent_android_test = (
        repository / ANDROID_VPN_NOTIFICATION_STOP_INTENT_INSTRUMENTED_TEST_SOURCE
    )

    required_markers = {
        target: (
            'private const val DOMAIN = "netpilot-notification-stop-target-v1"',
            "fun derive(",
            "hostLineage: String",
            "tunnelRef: AndroidTunnelSessionRef",
            "fun active(authority: AndroidPlatformStateAuthority)",
        ),
        stop: (
            "fun create(",
            "target: AndroidVpnNotificationStopTarget",
            ".setData(Uri.parse(AndroidVpnNotificationStopIntentContract.data(target)))",
            "fun decode(intent: Intent?): AndroidVpnNotificationStopTarget?",
            "fun stopTarget(",
            "current.stopTarget() != expectedTarget",
            "expectedTarget !in current.restoreRebindTargets",
        ),
        controller: (
            "private val createStopIntent: (AndroidVpnNotificationStopTarget) -> Intent",
            "val stopCommand = createStopIntent(stopTarget)",
            "PendingIntent.FLAG_ONE_SHOT",
            "PendingIntent.FLAG_IMMUTABLE",
            "builder.addAction(",
            "stopActionPresent = notification.actions",
            "stopActionMatchesStamp = stopActionMatchesStamp(",
            "PendingIntent.FLAG_NO_CREATE",
            "expected != null && expected == action",
            "frameworkNotifications.forgetLatestAndRun {",
            "val result = publisher.publish(request)",
            "EXTRA_RECEIPT_STOP_TARGET",
        ),
        receipt: (
            "val stopTarget: AndroidVpnNotificationStopTarget?",
            "val stopTarget = AndroidVpnNotificationStopTarget.active(authority)",
            "stamp.stopTarget?.value ?: \"none\"",
            "val stopActionPresent: Boolean",
            "val stopActionMatchesStamp: Boolean",
            "!active.stopActionPresent",
            "!active.stopActionMatchesStamp",
            "!snapshot.stopActionPresent",
            "!snapshot.stopActionMatchesStamp",
        ),
        request: (
            "val stopTarget: AndroidVpnNotificationStopTarget?",
            "active notification content and Stop target must be present together",
        ),
    }
    for path, markers in required_markers.items():
        if not path.exists():
            violations.append(Violation(path, "Android VPN notification Stop owner source is missing"))
            continue
        source = path.read_text(encoding="utf-8")
        source_without_comments = _mask_kotlin_non_code(source, mask_literals=False)
        for marker in markers:
            if marker not in source_without_comments:
                violations.append(
                    Violation(path, f"Android VPN notification Stop owner must retain {marker}")
                )

    if stop.exists():
        source = stop.read_text(encoding="utf-8")
        codec_scope = _kotlin_named_type_scope(source, "AndroidVpnNotificationStopIntentCodec")
        create_body = None if codec_scope is None else _kotlin_named_function_body(
            codec_scope,
            "create",
        )
        create_code = "" if create_body is None else _mask_kotlin_non_code(create_body)
        if create_body is None or re.search(
            r"\.\s*setData\s*\(\s*Uri\s*\.\s*parse\s*\(\s*"
            r"AndroidVpnNotificationStopIntentContract\s*\.\s*data\s*\(\s*target\s*\)\s*"
            r"\)\s*\)",
            create_code,
        ) is None:
            violations.append(
                Violation(stop, "notification Stop Intent create must bind its target into data")
            )

        receiver_scope = _kotlin_named_type_scope(source, "AndroidVpnNotificationStopReceiver")
        receiver = None if receiver_scope is None else _kotlin_named_function_body(
            receiver_scope,
            "onReceive",
        )
        receiver_valid = False
        if receiver is not None:
            receiver_code = _mask_kotlin_non_code(receiver)
            handoffs = _kotlin_call_argument_lists(
                receiver,
                "handOffAndroidVpnNotificationStopToForegroundService",
            )
            forbidden_legacy = (
                re.search(r"\bgoAsync\s*\(", receiver_code) is not None
                or "AndroidVpnNotificationStopProcessRuntime.admit" in receiver_code
            )
            if len(handoffs) == 1 and not forbidden_legacy:
                _, arguments = handoffs[0]
                if len(arguments) == 3:
                    target_argument = _normalized_kotlin_code(arguments[0])
                    report_argument = arguments[1]
                    launch_argument = arguments[2]
                    report_parameter = re.match(
                        r"\s*reportIngress\s*=\s*\{\s*"
                        r"([A-Za-z_][A-Za-z0-9_]*)\s*->",
                        _mask_kotlin_non_code(report_argument),
                    )
                    launch_parameter = re.match(
                        r"\s*launch\s*=\s*\{\s*"
                        r"([A-Za-z_][A-Za-z0-9_]*)\s*->",
                        _mask_kotlin_non_code(launch_argument),
                    )
                    report_calls = _kotlin_call_argument_lists(
                        report_argument,
                        "AndroidVpnNotificationStopDiagnostics.receiverIngress",
                    )
                    create_calls = _kotlin_call_argument_lists(
                        launch_argument,
                        "AndroidPlatformNativeServiceIntentCodec.createNotificationStop",
                    )
                    report_target_valid = False
                    if report_parameter is not None and len(report_calls) == 1:
                        report_target = report_parameter.group(1)
                        report_target_valid = any(
                            _normalized_kotlin_code(argument)
                            in {report_target, f"target = {report_target}"}
                            for argument in report_calls[0][1]
                        )
                    create_target_valid = False
                    service_intent_name: str | None = None
                    if launch_parameter is not None and len(create_calls) == 1:
                        launch_target = launch_parameter.group(1)
                        create_arguments = create_calls[0][1]
                        create_target_valid = (
                            len(create_arguments) == 2
                            and _normalized_kotlin_code(create_arguments[1]) == launch_target
                        )
                        assignment = re.search(
                            r"\bval\s+([A-Za-z_][A-Za-z0-9_]*)\s*=\s*"
                            r"AndroidPlatformNativeServiceIntentCodec\s*\.\s*"
                            r"createNotificationStop\s*\(",
                            _mask_kotlin_non_code(launch_argument),
                        )
                        if assignment is not None:
                            service_intent_name = assignment.group(1)

                    launch_code = _mask_kotlin_non_code(launch_argument)
                    sdk_guard = re.search(
                        r"\bif\s*\(\s*(?:android\s*\.\s*os\s*\.\s*)?"
                        r"Build\s*\.\s*VERSION\s*\.\s*SDK_INT\s*>=\s*"
                        r"(?:android\s*\.\s*os\s*\.\s*)?Build\s*\.\s*"
                        r"VERSION_CODES\s*\.\s*O\s*\)\s*\{",
                        launch_code,
                    )
                    sdk_branch_valid = False
                    if sdk_guard is not None and service_intent_name is not None:
                        foreground_open = launch_code.find("{", sdk_guard.start(), sdk_guard.end())
                        foreground_close = _kotlin_balanced_end(
                            launch_code,
                            foreground_open,
                            "{",
                            "}",
                        )
                        if foreground_close is not None:
                            else_match = re.match(
                                r"\s*else\s*\{",
                                launch_code[foreground_close + 1:],
                            )
                            if else_match is not None:
                                else_open = foreground_close + 1 + else_match.end() - 1
                                else_close = _kotlin_balanced_end(
                                    launch_code,
                                    else_open,
                                    "{",
                                    "}",
                                )
                                if else_close is not None:
                                    foreground_body = launch_code[
                                        foreground_open + 1:foreground_close
                                    ]
                                    legacy_body = launch_code[else_open + 1:else_close]
                                    sdk_branch_valid = (
                                        re.search(
                                            rf"\.\s*startForegroundService\s*\(\s*"
                                            rf"{re.escape(service_intent_name)}\s*\)",
                                            foreground_body,
                                        )
                                        is not None
                                        and re.search(
                                            rf"\.\s*startService\s*\(\s*"
                                            rf"{re.escape(service_intent_name)}\s*\)",
                                            legacy_body,
                                        )
                                        is not None
                                    )
                    # A decoded target may be frozen once so a failed synchronous
                    # handoff can re-arm only that same one-shot presentation.
                    frozen_target: str | None = None
                    target_valid = target_argument == (
                        "target = AndroidVpnNotificationStopIntentCodec.decode(intent)"
                    )
                    local_target = re.fullmatch(r"target = ([A-Za-z_][A-Za-z0-9_]*)", target_argument)
                    if local_target is not None:
                        name = local_target.group(1)
                        bindings = re.findall(
                            rf"\bval\s+{re.escape(name)}\s*=\s*"
                            r"AndroidVpnNotificationStopIntentCodec\s*\.\s*decode\s*\(\s*intent\s*\)",
                            receiver_code,
                        )
                        assignments = re.findall(rf"\b{re.escape(name)}\s*=(?!=)", receiver_code)
                        decodes = _kotlin_call_argument_lists(receiver, "AndroidVpnNotificationStopIntentCodec.decode")
                        target_valid = len(bindings) == len(assignments) == len(decodes) == 1
                        if target_valid:
                            frozen_target = name
                    rearm_calls = _kotlin_call_argument_lists(receiver, "rearmFailedNotificationStop")
                    rearm_valid = not rearm_calls
                    if rearm_calls:
                        failed_scope = _named_brace_scope(
                            receiver,
                            r"\bis\s+AndroidVpnNotificationStopForegroundHandoff\s*\.\s*Failed\s*->",
                        )
                        failed_calls = _kotlin_call_argument_lists(failed_scope or "", "rearmFailedNotificationStop")
                        failed_code = _mask_kotlin_non_code(failed_scope or "")
                        rearm_valid = (
                            frozen_target is not None
                            and len(rearm_calls) == len(failed_calls) == 1
                            and len(failed_calls[0][1]) == 1
                            and _normalized_kotlin_code(failed_calls[0][1][0]) == f"checkNotNull({frozen_target})"
                            and re.search(
                                r"AndroidVpnProcessController\s*\.\s*activeService\s*\?\s*\.\s*rearmFailedNotificationStop\s*\(",
                                failed_code,
                            ) is not None
                            and re.search(
                                r"\b(?:startService|startForegroundService|recoverDurableAuthorityNow|executeCoreControlV1)\s*\(",
                                failed_code,
                            ) is None
                        )
                    receiver_valid = (
                        target_valid
                        and rearm_valid
                        and report_target_valid
                        and create_target_valid
                        and sdk_branch_valid
                    )
        if not receiver_valid:
            violations.append(
                Violation(
                    stop,
                    "notification Stop Receiver must synchronously hand the decoded target to "
                    "diagnostics and the exact API-gated foreground Service Intent without "
                    "goAsync or the retired process owner",
                )
            )

        if receiver is not None and _kotlin_call_argument_lists(receiver, "rearmFailedNotificationStop"):
            service_source = service.read_text(encoding="utf-8") if service.exists() else ""
            controller_source = controller.read_text(encoding="utf-8") if controller.exists() else ""
            flow_source = service_flow.read_text(encoding="utf-8") if service_flow.exists() else ""
            service_rearm = _kotlin_named_function_trailing_lambda_body(
                service_source, "rearmFailedNotificationStop", "AndroidNetpilotTunnelTransitions.dispatch",
            )
            current_target = _kotlin_named_function_body(service_source, "currentNotificationStopTarget")
            controller_rearm = _kotlin_named_function_trailing_lambda_body(
                controller_source, "rearmFailedStop", "synchronized",
            )
            policy_rearm = _named_brace_scope(
                flow_source, r"\bfun\s+rearmFailedAndroidVpnNotificationStop\s*\(",
            )
            service_code = _mask_kotlin_non_code(service_rearm or "")
            owner_code = _mask_kotlin_non_code(current_target or "")
            controller_code = _mask_kotlin_non_code(controller_rearm or "")
            policy_code = _mask_kotlin_non_code(policy_rearm or "")
            policy_start = flow_source.find("fun rearmFailedAndroidVpnNotificationStop(")
            policy_failure = _named_brace_scope(
                flow_source[policy_start:] if policy_start >= 0 else "",
                r"\bcatch\s*\(failure\s*:\s*Throwable\)",
            )
            policy_publication_order = [policy_code.find(marker) for marker in (
                "AndroidVpnNotificationStopRearmResult.NoLongerCurrent",
                "publishSameTarget()", "AndroidVpnNotificationStopRearmResult.Rearmed",
            )]
            if (
                service_rearm is None
                or not all(marker in service_code for marker in (
                    "durableLifecycle.runIfActive",
                    "frameworkHost.rearmFailedNotificationStop(expectedTarget, ::currentNotificationStopTarget)",
                ))
                or not all(marker in owner_code for marker in (
                    "instanceComposition.capabilityOrNull() ?: return null",
                    "instanceComposition.presentationFor(capability)",
                    "!presentation.foregroundReady",
                    "!durableAdmission.ownerActive",
                    "activeService !== this",
                    "!processController.mayFinalize(this, capability.ownerLease.generation)",
                    "AndroidVpnNotificationStopTarget.active(",
                    "capability.processComposition.repository.snapshotAuthority()",
                ))
                or re.search(r"\b(?:startService|startForegroundService|recoverDurableAuthorityNow|executeCoreControlV1)\s*\(", service_code + owner_code)
                or controller_rearm is None
                or not all(marker in controller_code for marker in (
                    "rearmFailedAndroidVpnNotificationStop(", "currentTarget = currentTarget",
                    "val actionTarget = stamp?.stopTarget ?: standaloneStopTarget(active?.extras)",
                    "actionTarget != expectedTarget", "contentHash(content) != stamp.contentHash",
                    "explicitStamp = stamp", "preserveExistingStamp = false", "explicitStopTarget = expectedTarget",
                    "frameworkNotifications.prepareForPublication(notification)",
                    "notificationManager().notify(notificationID, notification)",
                    "AndroidPlatformActiveNotificationObservation.Exact",
                    "receiptStamp(observed.extras) == null",
                    "standaloneStopTarget(observed.extras) == expectedTarget",
                    "stopActionMatchesTarget(context, observed.actions?.singleOrNull()?.actionIntent, expectedTarget)",
                ))
                or policy_rearm is None
                or len(re.findall(r"\bcurrentTarget\s*\(\s*\)\s*!=\s*expectedTarget", policy_code)) != 2
                or "notificationTarget() != expectedTarget" not in policy_code
                or min(policy_publication_order) < 0
                or policy_publication_order != sorted(policy_publication_order)
                or policy_failure is None
                or "AndroidVpnNotificationStopRearmResult.Failed(failure)" not in _mask_kotlin_non_code(policy_failure)
            ):
                violations.append(Violation(
                    stop,
                    "Failed notification handoff may rearm only the same still-current Service/"
                    "notification target on the transition actor, preserve its receipt and "
                    "one-shot publication boundary, and report read/notify failure without "
                    "adopting a replacement or admitting commands",
                ))

        coordinator_scope = _kotlin_named_type_scope(
            source,
            "AndroidVpnNotificationStopCoordinator",
        )
        coordinator = None if coordinator_scope is None else _kotlin_named_function_body(
            coordinator_scope,
            "stopTarget",
        )
        coordinator_valid = False
        if coordinator is not None:
            coordinator_code = _mask_kotlin_non_code(coordinator)
            target_checks = list(
                re.finditer(
                    r"\bif\s*\(\s*current\s*\.\s*stopTarget\s*\(\s*\)\s*"
                    r"!=\s*expectedTarget\s*&&\s*expectedTarget\s*!in\s*"
                    r"current\s*\.\s*restoreRebindTargets\s*\)",
                    coordinator_code,
                )
            )
            execute_calls = _kotlin_call_argument_lists(coordinator, "mutations.execute")
            coordinator_valid = bool(target_checks) and bool(execute_calls)
            for execute_at, arguments in execute_calls:
                preceding = [check for check in target_checks if check.start() < execute_at]
                if not preceding or len(arguments) != 1 or _normalized_kotlin_code(
                    arguments[0]
                ) != "envelope":
                    coordinator_valid = False
                    break
                latest = preceding[-1]
                if re.search(
                    r"\breturn\s+AndroidVpnNotificationStopResult\s*\.\s*Superseded\b",
                    coordinator_code[latest.end():execute_at],
                ) is None:
                    coordinator_valid = False
                    break
        if not coordinator_valid:
            violations.append(
                Violation(
                    stop,
                    "notification Stop coordinator must verify the current-or-pure-Restore "
                    "immutable target before every mutation",
                )
            )

    handoff_valid = False
    if service_flow.exists():
        flow_source = service_flow.read_text(encoding="utf-8")
        handoff = _kotlin_named_function_body(
            flow_source,
            "handOffAndroidVpnNotificationStopToForegroundService",
        )
        if handoff is not None:
            handoff_code = _mask_kotlin_non_code(handoff)
            null_guard = re.search(
                r"\bval\s+([A-Za-z_][A-Za-z0-9_]*)\s*=\s*target\s*"
                r"\?:\s*return\s+AndroidVpnNotificationStopForegroundHandoff\s*\.\s*"
                r"RejectedMalformedTarget\b",
                handoff_code,
            )
            report_calls = _kotlin_call_argument_lists(handoff, "reportIngress")
            launch_calls = _kotlin_call_argument_lists(handoff, "launch")
            if null_guard is not None and len(report_calls) == len(launch_calls) == 1:
                exact_target = null_guard.group(1)
                report_at, report_arguments = report_calls[0]
                launch_at, launch_arguments = launch_calls[0]
                handoff_valid = (
                    len(report_arguments) == len(launch_arguments) == 1
                    and _normalized_kotlin_code(report_arguments[0]) == exact_target
                    and _normalized_kotlin_code(launch_arguments[0]) == exact_target
                    and null_guard.start() < report_at < launch_at
                )
    if not handoff_valid:
        violations.append(
            Violation(
                service_flow,
                "notification Stop foreground handoff must reject a null decode before reporting "
                "ingress and launching that same frozen target",
            )
        )

    service_valid = False
    provisional_owner_model_valid = False
    ownership_from_cleanup_admission = False
    direct_cross_gate_calls: tuple[str, ...] = ()
    if service.exists():
        service_source = service.read_text(encoding="utf-8")
        service_code = _mask_kotlin_non_code(service_source)
        ownership_from_cleanup_admission = re.search(
            r"\bexistingDurableOwner\s*=\s*durableAdmission\s*\.\s*admitted\b",
            service_code,
        ) is not None or "admission.preExistingDurableOwner" in service_code
        forbidden_cross_gate_calls = (
            "durableAdmission.admitServiceStart",
            "durableAdmission.promoteNotification",
            "durableAdmission.completeNotification",
            "durableStartIdFence.promoteNotificationStart",
            "durableStartIdFence.resolveNotificationStart",
            "durableStartIdFence.finalizeOwnerFreeNotification",
        )
        direct_cross_gate_calls = tuple(
            marker for marker in forbidden_cross_gate_calls if marker in service_code
        )
        on_start = _kotlin_named_function_body(service_source, "onStartCommand") or (
            _kotlin_named_function_trailing_lambda_body(
                service_source,
                "onStartCommand",
                "durableStartIdFence.withObservedFrameworkStart",
            )
        )
        enqueue = _kotlin_named_function_trailing_lambda_body(
            service_source,
            "enqueueDurableServiceStart",
            "AndroidNetpilotTunnelTransitions.dispatch",
        )
        actor = _kotlin_named_function_body(service_source, "handleDurableServiceStartOnActor")
        handler = _kotlin_named_function_body(service_source, "handleNotificationStopOnActor")
        outcome_reporter = _kotlin_named_function_body(
            service_source,
            "reportNotificationStopOutcome",
        )
        reject_before_actor = _kotlin_named_function_body(
            service_source,
            "rejectDurableServiceStartBeforeActor",
        )
        fail_notification_start = _kotlin_named_function_body(
            service_source,
            "failAcceptedNotificationStopStart",
        )
        reject_admitted_start = _kotlin_named_function_body(
            service_source,
            "rejectAdmittedServiceStart",
        )
        finish_terminal_stop = _kotlin_named_function_body(
            service_source,
            "finishTerminalNotificationStop",
        )
        apply_start_settlement = _kotlin_named_function_body(
            service_source,
            "applyNotificationStartSettlement",
        )
        stop_durable_if_empty = _kotlin_named_function_body(
            service_source,
            "stopDurableServiceIfEmpty",
        )
        if None not in (
            on_start,
            enqueue,
            actor,
            handler,
            outcome_reporter,
        ):
            assert on_start is not None
            assert enqueue is not None
            assert actor is not None
            assert handler is not None
            assert outcome_reporter is not None
            on_start_code = _mask_kotlin_non_code(on_start)
            enqueue_code = _mask_kotlin_non_code(enqueue)
            actor_code = _mask_kotlin_non_code(actor)
            handler_code = _mask_kotlin_non_code(handler)
            outcome_code = _mask_kotlin_non_code(outcome_reporter)

            foreground_ack = re.search(
                r"\bwithAndroidVpnFrameworkForegroundAcknowledged\s*\(",
                on_start_code,
            )
            enqueue_after_ack = re.search(
                r"\bafterAcknowledgement\s*=\s*\{[\s\S]*?"
                r"\benqueueDurableServiceStart\s*\(",
                on_start_code,
            )
            actor_dispatch = enqueue is not None
            actor_call = re.search(
                r"\bhandleDurableServiceStartOnActor\s*\(\s*command\s*\)",
                enqueue_code,
            )
            notification_branch = re.search(
                r"\bis\s+AndroidPlatformNativeServiceValidatedStartEnvelope\s*\.\s*"
                r"NotificationStop\s*->\s*(?:\{\s*)?"
                r"handleNotificationStopOnActor\s*\(",
                actor_code,
            )
            branch_calls = _kotlin_call_argument_lists(actor, "handleNotificationStopOnActor")
            branch_arguments = (
                {_normalized_kotlin_code(argument) for argument in branch_calls[0][1]}
                if len(branch_calls) == 1
                else set()
            )
            branch_exact = {
                "command = command",
                "target = envelope.target",
                "ownerLease = ownerLease",
                "admission = admission",
            }.issubset(branch_arguments)

            request_calls = _kotlin_call_argument_lists(
                service_source,
                "AndroidVpnNotificationStopServiceRequest",
            )
            request_arguments = (
                {_normalized_kotlin_code(argument) for argument in request_calls[0][1]}
                if len(request_calls) == 1
                else set()
            )
            request_exact = {
                "target = target",
                "serviceStartID = command.startId",
                "serviceOwnerGeneration = ownerLease.generation",
            }.issubset(request_arguments) and re.search(
                r"\bfun\s+notificationStopServiceRequest\s*\(",
                _mask_kotlin_non_code(service_source),
            ) is not None

            actor_flows = _kotlin_call_argument_lists(
                handler,
                "AndroidVpnNotificationStopServiceActorFlow",
            )
            flow_arguments = actor_flows[0][1] if len(actor_flows) == 1 else []
            flow_source = "\n".join(flow_arguments)
            acquire_current = re.search(
                r"\bacquireComposition\s*=\s*\{\s*"
                r"AndroidNetpilotPlatformStateProcessRuntime\s*\.\s*acquire\s*\(\s*this\s*\)",
                _mask_kotlin_non_code(flow_source),
            )
            coordinator_calls = _kotlin_call_argument_lists(
                flow_source,
                "AndroidVpnNotificationStopCoordinator",
            )
            stop_calls = _kotlin_call_argument_lists(flow_source, "stopTarget")
            same_target_staged = (
                len(coordinator_calls) == len(stop_calls) == 1
                and len(stop_calls[0][1]) == 2
                and _normalized_kotlin_code(stop_calls[0][1][0]) == "exactTarget"
                and _normalized_kotlin_code(stop_calls[0][1][1]) == "permit"
                and coordinator_calls[0][0] < stop_calls[0][0]
            )
            report_delegation = False
            report_lambda = re.search(
                r"\breportOutcome\s*=\s*\{\s*"
                r"([A-Za-z_][A-Za-z0-9_]*)\s*,\s*"
                r"([A-Za-z_][A-Za-z0-9_]*)\s*,\s*"
                r"([A-Za-z_][A-Za-z0-9_]*)\s*->",
                _mask_kotlin_non_code(flow_source),
            )
            report_calls = _kotlin_call_argument_lists(
                flow_source,
                "reportNotificationStopOutcome",
            )
            if report_lambda is not None and len(report_calls) == 1:
                report_arguments = {
                    _normalized_kotlin_code(argument) for argument in report_calls[0][1]
                }
                report_delegation = {
                    f"request = {report_lambda.group(1)}",
                    f"result = {report_lambda.group(2)}",
                    f"elapsedMs = {report_lambda.group(3)}",
                }.issubset(report_arguments)
            outcome_calls = _kotlin_call_argument_lists(
                outcome_reporter,
                "AndroidVpnNotificationStopDiagnostics.outcome",
            )
            outcome_arguments = (
                {_normalized_kotlin_code(argument) for argument in outcome_calls[0][1]}
                if len(outcome_calls) == 1
                else set()
            )
            outcome_exact = {
                "target = request.target",
                "result = result",
                "serviceStartID = request.serviceStartID",
                "serviceOwnerGeneration = request.serviceOwnerGeneration",
            }.issubset(outcome_arguments)

            service_valid = all(
                (
                    foreground_ack,
                    enqueue_after_ack,
                    actor_dispatch,
                    actor_call,
                    notification_branch,
                    branch_exact,
                    request_exact,
                    acquire_current,
                    same_target_staged,
                    report_delegation,
                    outcome_exact,
                )
            )

            notification_start_calls = _kotlin_call_argument_lists(
                on_start,
                "durableStartIdFence.admitNotificationStart",
            )
            durable_start_calls = _kotlin_call_argument_lists(
                on_start,
                "durableStartIdFence.admitValidatedStart",
            )
            command_calls = _kotlin_call_argument_lists(
                on_start,
                "DurableServiceStartCommand",
            )
            provisional_start = (
                len(notification_start_calls) == 1
                and len(notification_start_calls[0][1]) == 1
                and _normalized_kotlin_code(notification_start_calls[0][1][0]) == "startId"
                and len(durable_start_calls) == 1
                and len(durable_start_calls[0][1]) == 1
                and _normalized_kotlin_code(durable_start_calls[0][1][0]) == "startId"
                and any(
                    [_normalized_kotlin_code(argument) for argument in arguments]
                    == ["startId", "envelope", "notificationStart", "verifiedFrameworkStart"]
                    for _, arguments in command_calls
                )
            )

            admission_calls = _kotlin_call_argument_lists(
                actor,
                "notificationStartCoordinator.admitServiceStart",
            )
            typed_admission = len(admission_calls) == 1 and {
                _normalized_kotlin_code(argument)
                for argument in admission_calls[0][1]
            } >= {
                "isCurrentService = activeService === this",
                "startID = command.startId",
                "source = command.envelope.durableStartSource()",
            }
            actor_admission_at = actor_code.find(
                "notificationStartCoordinator.admitServiceStart",
            )
            missing_owner_settled = (
                0
                <= actor_code.find("instanceComposition.ownerLeaseOrNull()")
                < actor_code.find("rejectAdmittedServiceStart(command)")
                < actor_admission_at
            )
            admission_guarded = (
                "admission.source == AndroidVpnServiceDurableStartSource.NotificationStop"
                in handler_code
            )

            coordinator_wiring_calls = _kotlin_call_argument_lists(
                service_source,
                "AndroidVpnServiceNotificationStartCoordinator",
            )
            coordinator_wiring = len(coordinator_wiring_calls) == 1 and {
                _normalized_kotlin_code(argument)
                for argument in coordinator_wiring_calls[0][1]
            } >= {
                "admission = durableAdmission",
                "startIds = durableStartIdFence",
            }

            promotion_calls = _kotlin_call_argument_lists(
                handler,
                "notificationStartCoordinator.promote",
            )
            exact_promotion = len(promotion_calls) == 1 and [
                _normalized_kotlin_code(argument)
                for argument in promotion_calls[0][1]
            ] == ["admission", "notificationStart"]

            commit_calls = _kotlin_call_argument_lists(
                handler,
                "notificationStartCoordinator.commit",
            )
            exact_commit = len(commit_calls) == 1 and {
                _normalized_kotlin_code(argument)
                for argument in commit_calls[0][1]
            } >= {
                "lease = admission",
                "token = notificationStart",
            }

            def has_coordinator_call(
                scope: str | None,
                callee: str,
                required_arguments: set[str],
            ) -> bool:
                if scope is None:
                    return False
                return any(
                    {
                        _normalized_kotlin_code(argument)
                        for argument in arguments
                    } >= required_arguments
                    for _, arguments in _kotlin_call_argument_lists(scope, callee)
                )

            exact_failure_settlement = has_coordinator_call(
                fail_notification_start,
                "notificationStartCoordinator.fail",
                {
                    "startID = command.startId",
                    "token = notificationStart",
                },
            )
            exact_pre_admission_rejection = has_coordinator_call(
                reject_before_actor,
                "notificationStartCoordinator.rejectBeforeAdmission",
                {"notificationStart"},
            )
            exact_admitted_rejection = (
                has_coordinator_call(
                    reject_admitted_start,
                    "notificationStartCoordinator.rejectBeforeAdmission",
                    {"notificationStart"},
                )
                and has_coordinator_call(
                    reject_admitted_start,
                    "notificationStartCoordinator.complete",
                    {
                        "lease = admission",
                        "token = notificationStart",
                    },
                )
            )
            exact_terminal_completion = has_coordinator_call(
                finish_terminal_stop,
                "notificationStartCoordinator.complete",
                {
                    "lease = admission",
                    "token = notificationStart",
                },
            )
            exact_owner_release = has_coordinator_call(
                stop_durable_if_empty,
                "notificationStartCoordinator.releaseOwnerAndFinalize",
                {"startId"},
            )
            deferred_resolution_settlement = (
                apply_start_settlement is not None
                and "AndroidVpnServiceNotificationStartSettlement."
                "FinalizedDeferredDurableOwner" in _mask_kotlin_non_code(
                    apply_start_settlement,
                )
                and "AndroidVpnServiceNotificationStartSettlement."
                "DeferredUntilNextFrameworkStart" in _mask_kotlin_non_code(
                    apply_start_settlement,
                )
                and "restoreNotificationStopExistingOwnerPresentation(startId)"
                in _mask_kotlin_non_code(apply_start_settlement)
            )

            provisional_owner_model_valid = all(
                (
                    provisional_start,
                    coordinator_wiring,
                    typed_admission,
                    missing_owner_settled,
                    admission_guarded,
                    exact_promotion,
                    exact_commit,
                    exact_failure_settlement,
                    exact_pre_admission_rejection,
                    exact_admitted_rejection,
                    exact_terminal_completion,
                    exact_owner_release,
                    deferred_resolution_settlement,
                    not direct_cross_gate_calls,
                )
            )
    if not service_valid:
        violations.append(
            Violation(
                service,
                "notification Stop Service must cross foreground acknowledgement and the actor, "
                "pass the exact admission lease, stage the same envelope target through the "
                "Authority coordinator, and report the exact start ID and owner-lease generation",
            )
        )
    if ownership_from_cleanup_admission:
        violations.append(
            Violation(
                service,
                "notification Stop Service must not infer retained ownership from "
                "durableAdmission.admitted cleanup admission or "
                "admission.preExistingDurableOwner",
            )
        )
    if direct_cross_gate_calls:
        violations.append(
            Violation(
                service,
                "notification Stop Service must route cross-gate transitions through "
                "AndroidVpnServiceNotificationStartCoordinator, not "
                + ", ".join(direct_cross_gate_calls),
            )
        )
    if not provisional_owner_model_valid:
        violations.append(
            Violation(
                service,
                "notification Stop Service must keep notification starts provisional and route "
                "exact admit, promote, complete, fail, reject, commit, owner release, and "
                "deferred-resolution settlement through its coordinator",
            )
        )

    def ordered_markers(scope: str | None, *markers: str) -> bool:
        if scope is None:
            return False
        code = _normalized_kotlin_code(scope)
        previous = -1
        for marker in markers:
            current = code.find(marker, previous + 1)
            if current < 0:
                return False
            previous = current
        return True

    coordinator_valid = False
    if notification_start_coordinator.exists():
        coordinator_source = notification_start_coordinator.read_text(encoding="utf-8")
        coordinator_scope = _kotlin_named_type_scope(
            coordinator_source,
            "AndroidVpnServiceNotificationStartCoordinator",
        )

        def coordinator_body(name: str) -> str | None:
            if coordinator_scope is None:
                return None
            return _kotlin_named_function_body(
                coordinator_scope,
                name,
            ) or _kotlin_function_body(coordinator_scope, f"fun {name}(")

        promote = coordinator_body("promote")
        admit = coordinator_body("admitServiceStart")
        complete = coordinator_body("complete")
        fail = coordinator_body("fail")
        reject = coordinator_body("rejectBeforeAdmission")
        commit = coordinator_body("commit")
        release = coordinator_body("releaseOwnerAndFinalize")
        settle = coordinator_body("settleLocked")
        coordinator_header = (
            "" if coordinator_scope is None else _normalized_kotlin_code(coordinator_scope)
        )
        serialized_functions = (
            "promote",
            "admitServiceStart",
            "complete",
            "fail",
            "rejectBeforeAdmission",
            "commit",
            "releaseOwnerAndFinalize",
        )
        coordinator_code = _mask_kotlin_non_code(coordinator_scope or "")

        def serialized_by_start_id_fence(name: str) -> bool:
            declaration = re.search(
                rf"\bfun\s+{re.escape(name)}\s*\(",
                coordinator_code,
            )
            if declaration is None:
                return False
            next_declaration = re.search(
                r"\n\s*(?:private\s+)?fun\s+",
                coordinator_code[declaration.end():],
            )
            end = (
                len(coordinator_code)
                if next_declaration is None
                else declaration.end() + next_declaration.start()
            )
            function_source = coordinator_code[declaration.start():end]
            return re.search(
                r"=\s*startIds\s*\.\s*withState\s*\{",
                function_source,
            ) is not None

        serialized_with_start_id_first = all(
            serialized_by_start_id_fence(name) for name in serialized_functions
        )
        coordinator_valid = all(
            (
                "private val admission: AndroidVpnServiceDurableAdmissionGate"
                in coordinator_header,
                "private val startIds: AndroidVpnServiceStartIdFence" in coordinator_header,
                serialized_with_start_id_first,
                ordered_markers(
                    promote,
                    "admission.withExactNotificationLease(lease)",
                    "startIds.promoteNotificationStart(token)",
                    "admission.promoteNotification(lease)",
                ),
                ordered_markers(
                    admit,
                    "admission.admitServiceStart(isCurrentService, startID, source)",
                ),
                ordered_markers(
                    complete,
                    "admission.withExactNotificationLease(lease)",
                    "admission.completeNotification(lease)",
                    "settleLocked(token, ownerActive, finalizeOwnerFree)",
                ),
                ordered_markers(
                    fail,
                    "admission.withNotificationFailureState(startID)",
                    "settleLocked(token, ownerActive, finalizeOwnerFree)",
                ),
                ordered_markers(
                    reject,
                    "admission.withOwnerState",
                    "settleLocked(token, ownerActive, finalizeOwnerFree)",
                ),
                ordered_markers(
                    commit,
                    "admission.withExactNotificationLease(lease)",
                    "admission.completeNotification(lease)",
                    "admission.releaseDurableOwner()",
                    "settleLocked(token, ownerActive = false, finalizeOwnerFree)",
                ),
                ordered_markers(
                    release,
                    "admission.withOwnerState",
                    "admission.releaseDurableOwner()",
                    "startIds.finalizeIfLatest(durableStartID, finalize)",
                ),
                settle is not None
                and "if (ownerActive)" in _normalized_kotlin_code(settle)
                and "startIds.resolveNotificationStart(token)"
                in _normalized_kotlin_code(settle)
                and "ResolvedAndFinalizedDurableOwner" in _normalized_kotlin_code(settle)
                and "startIds.finalizeOwnerFreeNotification(token, finalizeOwnerFree)"
                in _normalized_kotlin_code(settle)
                and "DeferredUntilNextFrameworkStart" in _normalized_kotlin_code(settle),
            )
        )
    if not coordinator_valid:
        violations.append(
            Violation(
                notification_start_coordinator,
                "notification start coordinator must serialize start-ID then admission and own "
                "exact admit, promote, complete, fail, reject, commit, owner-release, and "
                "typed settlement transitions",
            )
        )

    deferred_resolution_valid = False
    if start_id_fence.exists():
        fence_source = start_id_fence.read_text(encoding="utf-8")
        fence_scope = _kotlin_named_type_scope(
            fence_source,
            "AndroidVpnServiceStartIdFence",
        )
        admit_validated = (
            None
            if fence_scope is None
            else _kotlin_named_function_body(fence_scope, "admitValidatedStart")
        )
        promote_notification = (
            None
            if fence_scope is None
            else _kotlin_named_function_body(fence_scope, "promoteNotificationStart")
        )
        resolve_notification = (
            None
            if fence_scope is None
            else _kotlin_named_function_body(fence_scope, "resolveNotificationStart")
        )
        finalize_owner_free = (
            None
            if fence_scope is None
            else _kotlin_named_function_body(fence_scope, "finalizeOwnerFreeNotification")
        )
        finalize_durable = (
            None
            if fence_scope is None
            else _kotlin_named_function_body(fence_scope, "finalizeIfLatest")
        )
        drain_deferred = (
            None
            if fence_scope is None
            else _kotlin_named_function_body(
                fence_scope,
                "drainDeferredDurableFinalization",
            )
        )
        observed_framework_start = (
            None
            if fence_scope is None
            else _kotlin_named_function_body(
                fence_scope,
                "withObservedFrameworkStart",
            ) or _kotlin_function_body(
                fence_scope,
                "fun <Result> withObservedFrameworkStart",
            )
        )
        fence_code = "" if fence_scope is None else _normalized_kotlin_code(fence_scope)
        deferred_resolution_valid = all(
            (
                "private var deferredDurableFinalization: DeferredDurableFinalization? = null"
                in fence_code,
                "AndroidVpnServiceNotificationStartResolution."
                "ResolvedAndFinalizedDurableOwner" in fence_code,
                "AndroidVpnServiceOwnerFreeNotificationFinalization.Deferred" in fence_code,
                ordered_markers(
                    observed_framework_start,
                    "latestFrameworkStartId = startId",
                    "return try",
                    "ingress()",
                    "finally",
                    "drainDeferredDurableFinalization()",
                ),
                admit_validated is not None
                and "deferredDurableFinalization = null"
                in _normalized_kotlin_code(admit_validated),
                promote_notification is not None
                and "deferredDurableFinalization = null"
                in _normalized_kotlin_code(promote_notification),
                ordered_markers(
                    resolve_notification,
                    "removeExactNotificationToken(token)",
                    "drainDeferredDurableFinalization()",
                    "ResolvedAndFinalizedDurableOwner",
                ),
                ordered_markers(
                    finalize_owner_free,
                    "removeExactNotificationToken(token)",
                    "if (!stopSelfResult(latestFrameworkStartId))",
                    "deferredDurableFinalization = DeferredDurableFinalization",
                    "AndroidVpnServiceOwnerFreeNotificationFinalization.Deferred",
                    "deferredDurableFinalization = null",
                    "finalize()",
                ),
                ordered_markers(
                    finalize_durable,
                    "if (startId != latestDurableStartId) return false",
                    "val pending = deferredDurableFinalization",
                    "if (pending == null)",
                    "deferredDurableFinalization = DeferredDurableFinalization(startId, finalize)",
                    "drainDeferredDurableFinalization()",
                    "return true",
                ),
                ordered_markers(
                    drain_deferred,
                    "deferredDurableFinalization ?: return false",
                    "pending.startId != latestDurableStartId",
                    "stopSelfResult(latestFrameworkStartId)",
                    "deferredDurableFinalization = null",
                    "pending.finalize()",
                ),
            )
        )
    if not deferred_resolution_valid:
        violations.append(
            Violation(
                start_id_fence,
                "notification start-ID fence must defer the exact durable finalizer and resume it "
                "only from typed transparent resolution after all provisional starts settle",
            )
        )

    if controller.exists():
        source = controller.read_text(encoding="utf-8")
        controller_scope = _kotlin_named_type_scope(source, "AndroidVpnNotificationController")
        notification = None if controller_scope is None else _kotlin_named_function_body(
            controller_scope,
            "notification",
        )
        stop_action_valid = False
        if controller_scope is not None and notification is not None:
            controller_header = _normalized_kotlin_code(controller_scope)
            notification_code = _mask_kotlin_non_code(notification)
            nonnull_factory = (
                "private val createStopIntent: (AndroidVpnNotificationStopTarget) -> Intent,"
                in controller_header
            )
            stop_target = re.search(
                r"\bval\s+actionTarget\s*=\s*stamp\s*\?\.\s*stopTarget\s*\?:\s*"
                r"explicitStopTarget\s*\?:\s*currentStopTarget\s*\(\s*\)\s*"
                r"actionTarget\s*\?\.\s*let\s*\{\s*stopTarget\s*->",
                notification_code,
            )
            stop_command = re.search(
                r"\bval\s+stopCommand\s*=\s*createStopIntent\s*\(\s*stopTarget\s*\)",
                notification_code,
            )
            broadcasts = [
                call
                for call in _kotlin_call_argument_lists(notification, "PendingIntent.getBroadcast")
                if len(call[1]) == 4 and _normalized_kotlin_code(call[1][2]) == "stopCommand"
            ]
            actions = []
            for call in _kotlin_call_argument_lists(notification, "builder.addAction"):
                arguments = call[1]
                direct = (
                    len(arguments) == 3
                    and _normalized_kotlin_code(arguments[2]) == "stopIntent"
                )
                action_builders = (
                    _kotlin_call_argument_lists(
                        arguments[0],
                        "Notification.Action.Builder",
                    )
                    if len(arguments) == 1
                    else []
                )
                modern = (
                    len(action_builders) == 1
                    and len(action_builders[0][1]) == 3
                    and _normalized_kotlin_code(action_builders[0][1][2]) == "stopIntent"
                )
                if direct or modern:
                    actions.append(call)
            if len(broadcasts) == len(actions) == 1:
                broadcast_at, broadcast_arguments = broadcasts[0]
                action_at, _ = actions[0]
                flags_argument = _normalized_kotlin_code(broadcast_arguments[3])
                flag_source = broadcast_arguments[3]
                if re.fullmatch(r"[A-Za-z_][A-Za-z0-9_]*", flags_argument):
                    assignments = list(
                        re.finditer(
                            rf"\bval\s+{re.escape(flags_argument)}\s*=",
                            notification_code[:broadcast_at],
                        )
                    )
                    if assignments:
                        assignment = assignments[-1]
                        tail = notification_code[assignment.end():broadcast_at]
                        expression = re.match(
                            r"\s*(PendingIntent\s*\.\s*FLAG_[A-Z_]+(?:\s+or\s+"
                            r"PendingIntent\s*\.\s*FLAG_[A-Z_]+)*)",
                            tail,
                        )
                        flag_source = "" if expression is None else expression.group(1)
                    else:
                        flag_source = ""
                flag_tokens = set(
                    re.findall(
                        r"PendingIntent\s*\.\s*(FLAG_[A-Z_]+)",
                        _mask_kotlin_non_code(flag_source),
                    )
                )
                stop_action_valid = (
                    nonnull_factory
                    and stop_target is not None
                    and stop_command is not None
                    and flag_tokens == {"FLAG_ONE_SHOT", "FLAG_IMMUTABLE"}
                    and stop_target.start()
                    < stop_command.start()
                    < broadcast_at
                    < action_at
                )
        if not stop_action_valid:
            violations.append(
                Violation(
                    controller,
                    "notification Stop must use a non-null target factory and add an action whose "
                    "PendingIntent flags are exactly ONE_SHOT and IMMUTABLE",
                )
            )

        snapshot_body = None if controller_scope is None else _kotlin_named_function_body(
            controller_scope,
            "activeNotificationSnapshots",
        )
        snapshot_calls = [] if snapshot_body is None else _kotlin_call_argument_lists(
            snapshot_body,
            "AndroidPlatformActiveNotificationSnapshot",
        )
        snapshot_arguments = (
            _mask_kotlin_non_code(" ".join(snapshot_calls[0][1])) if snapshot_calls else ""
        )
        snapshot_valid = (
            len(snapshot_calls) == 1
            and re.search(
                r"\bstopActionPresent\s*=\s*notification\s*\.\s*actions\s*"
                r"\?\.\s*singleOrNull\s*\(\s*\)\s*\?\.\s*actionIntent\s*!=\s*null",
                snapshot_arguments,
            ) is not None
            and re.search(
                r"\bstopActionMatchesStamp\s*=\s*stopActionMatchesStamp\s*\(\s*"
                r"context\s*,\s*stopAction\s*,\s*stamp\s*,?\s*\)",
                snapshot_arguments,
            ) is not None
        )
        if not snapshot_valid:
            violations.append(
                Violation(
                    controller,
                    "active notification snapshot must record Stop presence and exact stamped "
                    "PendingIntent identity",
                )
            )

        stamp_matcher = None if controller_scope is None else _kotlin_named_function_body(
            controller_scope,
            "stopActionMatchesStamp",
        )
        matcher_body = None if controller_scope is None else _kotlin_named_function_body(
            controller_scope,
            "stopActionMatchesTarget",
        )
        matcher_valid = False
        if matcher_body is not None and _normalized_kotlin_code(stamp_matcher or "") == (
            "return stopActionMatchesTarget(context, action, stamp?.stopTarget)"
        ):
            matcher_code = _mask_kotlin_non_code(matcher_body)
            target_capture = re.search(
                r"\btarget\s*\?:\s*return\s+false",
                matcher_code,
            )
            expected_capture = re.search(r"\bval\s+expected\s*=", matcher_code)
            expected_broadcasts = [
                call
                for call in _kotlin_call_argument_lists(
                    matcher_body,
                    "PendingIntent.getBroadcast",
                )
                if (
                    len(call[1]) == 4
                    and _normalized_kotlin_code(call[1][2])
                    == "AndroidVpnNotificationStopIntentCodec.create(context, target)"
                )
            ]
            comparison = re.search(
                r"\breturn\s+expected\s*!=\s*null\s*&&\s*expected\s*==\s*action\b",
                matcher_code,
            )
            if len(expected_broadcasts) == 1:
                broadcast_at, arguments = expected_broadcasts[0]
                flag_tokens = set(
                    re.findall(
                        r"PendingIntent\s*\.\s*(FLAG_[A-Z_]+)",
                        _mask_kotlin_non_code(arguments[3]),
                    )
                )
                matcher_valid = (
                    target_capture is not None
                    and expected_capture is not None
                    and comparison is not None
                    and flag_tokens
                    == {"FLAG_NO_CREATE", "FLAG_ONE_SHOT", "FLAG_IMMUTABLE"}
                    and target_capture.start()
                    < expected_capture.start()
                    <= broadcast_at
                    < comparison.start()
                )
        if not matcher_valid:
            violations.append(
                Violation(
                    controller,
                    "active notification Stop action must match the stamped target through an exact "
                    "NO_CREATE, ONE_SHOT, IMMUTABLE broadcast identity",
                )
            )

        publish_durable = None if controller_scope is None else (
            _kotlin_named_function_trailing_lambda_body(
                controller_scope,
                "publishDurable",
                "synchronized",
            )
        )
        no_active_barrier_valid = False
        if publish_durable is not None:
            publish_code = _mask_kotlin_non_code(publish_durable)
            barrier = re.search(
                r"\bobserveNoActive\s*=\s*\{\s*expectedReceiptHash\s*->\s*"
                r"frameworkNotifications\s*\.\s*forgetLatestAndRun\s*\{",
                publish_code,
            )
            publishes = [
                call
                for call in _kotlin_call_argument_lists(publish_durable, "publisher.publish")
                if len(call[1]) == 1 and _normalized_kotlin_code(call[1][0]) == "request"
            ]
            guarded_observe: re.Match[str] | None = None
            barrier_closing: int | None = None
            if barrier is not None:
                opening = publish_code.rfind("{", barrier.start(), barrier.end())
                closing = _kotlin_balanced_end(publish_code, opening, "{", "}")
                if closing is not None:
                    barrier_closing = closing
                    guarded_observe = re.search(
                        r"\bobserveActiveNotification\s*\(\s*context\s*,\s*notificationID\s*,\s*"
                        r"expectedReceiptHash\s*\)",
                        publish_code[opening + 1:closing],
                    )
            if len(publishes) == 1:
                publish_at, _ = publishes[0]
                no_active_barrier_valid = (
                    barrier is not None
                    and barrier_closing is not None
                    and guarded_observe is not None
                    and barrier.start() < barrier_closing < publish_at
                )
        if not no_active_barrier_valid:
            violations.append(
                Violation(
                    controller,
                    "NoActive notification observation must run inside the pre-publish "
                    "forgetLatestAndRun framework barrier",
                )
            )

    if receipt.exists():
        source = receipt.read_text(encoding="utf-8")
        snapshot_scope = _kotlin_named_type_scope(
            source,
            "AndroidPlatformActiveNotificationSnapshot",
        )
        snapshot_field_valid = snapshot_scope is not None and re.search(
            r"\bval\s+stopActionMatchesStamp\s*:\s*Boolean\s*,",
            _mask_kotlin_non_code(snapshot_scope),
        ) is not None
        if not snapshot_field_valid:
            violations.append(
                Violation(
                    receipt,
                    "stopActionMatchesStamp must be explicit evidence, not default from presence",
                )
            )

        policy_scope = _kotlin_named_type_scope(source, "AndroidPlatformNotificationReceiptPolicy")
        request_body = None if policy_scope is None else _kotlin_named_function_body(
            policy_scope,
            "request",
        )
        request_calls = [] if request_body is None else _kotlin_call_argument_lists(
            request_body,
            "AndroidPlatformPublishNotificationRequest",
        )
        request_valid = (
            request_body is not None
            and len(request_calls) == 1
            and re.search(
                r"\bval\s+stopTarget\s*=\s*AndroidVpnNotificationStopTarget\s*\.\s*active\s*"
                r"\(\s*authority\s*\)",
                _mask_kotlin_non_code(request_body),
            ) is not None
            and re.search(
                r"\bstopTarget\s*=\s*stopTarget\b",
                _mask_kotlin_non_code(" ".join(request_calls[0][1])) if request_calls else "",
            ) is not None
        )
        if not request_valid:
            violations.append(
                Violation(
                    receipt,
                    "notification request() must propagate its Authority-derived stopTarget",
                )
            )

        stamp_body = None if policy_scope is None else _kotlin_named_function_body(
            policy_scope,
            "stamp",
        )
        stamp_calls = [] if stamp_body is None else _kotlin_call_argument_lists(
            stamp_body,
            "AndroidPlatformNotificationReceiptStamp",
        )
        stamp_valid = len(stamp_calls) == 1 and re.search(
            r"\bstopTarget\s*=\s*request\s*\.\s*stopTarget\b",
            _mask_kotlin_non_code(" ".join(stamp_calls[0][1])) if stamp_calls else "",
        ) is not None
        if not stamp_valid:
            violations.append(
                Violation(receipt, "notification stamp() must propagate request.stopTarget")
            )

        observe_body = None if policy_scope is None else _kotlin_named_function_body(
            policy_scope,
            "observe",
        )
        self_consistent_body = None if policy_scope is None else _kotlin_named_function_body(
            policy_scope,
            "selfConsistentReceiptHash",
        )
        receipt_action_valid = (
            observe_body is not None
            and self_consistent_body is not None
            and re.search(
                r"stamp\s*\.\s*stopTarget\s*==\s*null\s*\|\|\s*!\s*active\s*\.\s*"
                r"stopActionPresent",
                _mask_kotlin_non_code(observe_body),
            ) is not None
            and re.search(
                r"!\s*active\s*\.\s*stopActionMatchesStamp",
                _mask_kotlin_non_code(observe_body),
            ) is not None
            and re.search(
                r"stamp\s*\.\s*stopTarget\s*==\s*null\s*\|\|\s*!\s*snapshot\s*\.\s*"
                r"stopActionPresent",
                _mask_kotlin_non_code(self_consistent_body),
            ) is not None
            and re.search(
                r"!\s*snapshot\s*\.\s*stopActionMatchesStamp",
                _mask_kotlin_non_code(self_consistent_body),
            ) is not None
        )
        if not receipt_action_valid:
            violations.append(
                Violation(
                    receipt,
                    "notification receipts must reject snapshots without the exact Stop action",
                )
            )

        publisher_scope = _kotlin_named_type_scope(
            source,
            "AndroidPlatformNotificationFrameworkPublisher",
        )
        publisher_publish = None if publisher_scope is None else _kotlin_named_function_body(
            publisher_scope,
            "publish",
        )
        no_active_observer_valid = publisher_publish is not None and re.search(
            r"\bif\s*\(\s*request\s*\.\s*content\s*==\s*"
            r"AndroidPlatformNotificationContent\s*\.\s*NoActive\s*\)\s*\{\s*"
            r"return\s+noActiveResult\s*\(\s*receiptHash\s*,\s*"
            r"observeNoActiveSafely\s*\(\s*receiptHash\s*\)\s*\)",
            _mask_kotlin_non_code(publisher_publish or ""),
        ) is not None
        if not no_active_observer_valid:
            violations.append(
                Violation(
                    receipt,
                    "NoActive framework publication must use its barrier-backed absence observer",
                )
            )

    for android_test in (receipt_android_test, stop_intent_android_test):
        if not android_test.exists():
            violations.append(
                Violation(
                    android_test,
                    "notification Stop PendingIntent Android contract test is missing",
                )
            )
            continue
        android_test_source = android_test.read_text(encoding="utf-8")
        member_uses = list(
            re.finditer(r"\.\s*isBroadcast\b", _mask_kotlin_non_code(android_test_source))
        )
        if not member_uses or _kotlin_unguarded_sdk_s_member_offsets(
            android_test_source,
            "isBroadcast",
        ):
            violations.append(
                Violation(
                    android_test,
                    "PendingIntent.isBroadcast assertions must stay inside an SDK >= S guard",
                )
            )

    return violations


def check_android_vpn_notification_owner(repository: Path) -> list[Violation]:
    """Keep deferred notification publication inside the exact Service lifecycle lease."""

    violations: list[Violation] = []
    host = repository / ANDROID_VPN_FRAMEWORK_HOST_SOURCE
    controller = repository / ANDROID_VPN_NOTIFICATION_CONTROLLER_SOURCE
    fence = repository / ANDROID_VPN_SERVICE_OWNER_FENCE_SOURCE
    service = repository / ANDROID_VPN_SERVICE_SOURCE

    required_markers = {
        host: (
            "AndroidVpnFrameworkNotificationReplayOwner(",
            "schedule = { callback -> mainHandler.post(callback) }",
            "cancel = { callback -> mainHandler.removeCallbacks(callback) }",
            "notificationReplayOwner.schedule(replay)",
            "fun retireNotificationReplay()",
        ),
        controller: (
            "class AndroidVpnFrameworkNotificationReplayOwner(",
            "State.Active",
            "State.Retired",
            "cancel(it.callback)",
        ),
        fence: (
            "val generationBefore = latestGeneration",
            "val generationAfter = latestGeneration",
            "generationAfter != generationBefore",
            "previous?.let { revokePrevious(it.owner) }",
            "currentEntry = Entry(owner = owner, lease = lease)",
        ),
        service: (
            "fenceVpnServiceOwnerReplacementWithRestartGuard(",
            "revokePrevious = previous::fenceDurableOwnershipForReplacement",
            "replacement.cleanupRetired",
        ),
    }
    for path, markers in required_markers.items():
        if not path.exists():
            continue
        source = path.read_text(encoding="utf-8")
        for marker in markers:
            if marker not in source:
                violations.append(
                    Violation(path, f"Android VPN notification owner must retain {marker}")
                )

    if host.exists():
        source = host.read_text(encoding="utf-8")
        if re.search(r"scheduleStabilization\s*=\s*\{[\s\S]{0,160}Handler\.post", source):
            violations.append(
                Violation(host, "Android VPN notification replay must not use an unowned Handler.post")
            )

    if service.exists():
        source = service.read_text(encoding="utf-8")
        for signature in ("override fun onDestroy", "override fun onRevoke"):
            body = _kotlin_function_body(source, signature)
            if body is None or "retireFrameworkNotificationReplay()" not in body:
                violations.append(
                    Violation(
                        service,
                        f"Android VPN notification owner must retire during {signature}",
                    )
                )
    return violations


def check_android_mihomo_runtime_safety(repository: Path) -> list[Violation]:
    """Pin the data-plane and lifecycle fixes that make the Android Mihomo path usable."""

    violations: list[Violation] = []
    android = repository / "ui/flutter/android/app/src/main/kotlin/app/netpilot/android"

    def require_markers(path: Path, detail: str, markers: tuple[str, ...]) -> str:
        if not path.exists():
            return ""
        source = path.read_text(encoding="utf-8")
        for marker in markers:
            if marker not in source:
                violations.append(Violation(path, f"{detail} is missing {marker}"))
        return source

    service = android / "NetpilotVpnService.kt"
    if service.exists():
        source = service.read_text(encoding="utf-8")
        on_revoke = _kotlin_function_body(source, "override fun onRevoke")
        if on_revoke is None:
            violations.append(Violation(service, "VPN revoke lifecycle handler is missing"))
        else:
            for marker in (
                "executeAndroidVpnServiceRevoke(",
                "AndroidRevokedVpnPermissionStopCoordinator(",
                ".stageActiveTunnel()",
                "durableAdmission.close()",
                "durableLifecycle.fenceIngress(it)",
                "durableCancellationOwner.establish(it)",
            ):
                if marker not in on_revoke:
                    violations.append(
                        Violation(service, "VPN revoke durable Stop fence is missing " + marker)
                    )
            if "activeService === this" in on_revoke:
                violations.append(
                    Violation(
                        service,
                        "VPN permission revoke is app-wide and must not be gated by the callback "
                        "Service instance",
                    )
                )
            revoke_order = tuple(
                on_revoke.find(marker)
                for marker in (
                    "durableAdmission.close()",
                    "durableLifecycle.fenceIngress(it)",
                    "durableCancellationOwner.establish(it)",
                    ".stageActiveTunnel()",
                    "retireDurableRuntime(revoke.fence.reason)",
                )
            )
            if any(offset < 0 for offset in revoke_order) or tuple(sorted(revoke_order)) != revoke_order:
                violations.append(
                    Violation(
                        service,
                        "VPN revoke must close admission and fence lifecycle/native publication "
                        "before durable Stop staging, then retire the preserved exact owner",
                    )
                )

    admission = android / "AndroidVpnServiceDurableAdmission.kt"
    if admission.exists():
        source = admission.read_text(encoding="utf-8")
        revoke = _kotlin_function_body(source, "internal fun executeAndroidVpnServiceRevoke")
        if revoke is None:
            violations.append(Violation(admission, "VPN revoke ordered fence helper is missing"))
        else:
            ordered_markers = (
                "fenceIngress(canonicalReason)",
                "fenceNativeLane(canonicalReason)",
                "invalidateRecovery()",
                "retireNotificationReplay()",
                "runCatching(stageDurableStop)",
            )
            offsets = tuple(revoke.find(marker) for marker in ordered_markers)
            if any(offset < 0 for offset in offsets) or tuple(sorted(offsets)) != offsets:
                violations.append(
                    Violation(
                        admission,
                        "VPN revoke helper must fence lifecycle/native publication before any "
                        "potentially blocking durable Stop staging",
                    )
                )

    recovery = android / "AndroidPlatformIdleNativeRuntimeRecovery.kt"
    if recovery.exists():
        source = recovery.read_text(encoding="utf-8")
        ensure = _kotlin_function_body(source, "override fun ensureObligation")
        if ensure is None:
            violations.append(Violation(recovery, "idle native runtime recovery entry is missing"))
        else:
            permission = ensure.find("permissionFence.mayRestore(detachedFence)")
            proof = ensure.find("proofStore.readRuntime()")
            advisory = ensure.find("repository.snapshotAuthority()")
            transition = ensure.find("repository.applyAuthorityTransition")
            if (
                permission < 0
                or proof < 0
                or advisory < 0
                or transition < 0
                or not (proof < advisory < permission < transition)
            ):
                violations.append(
                    Violation(
                        recovery,
                        "idle native runtime recovery must prove detached Authority eligibility "
                        "before observing VPN ownership, then replan under the transition owner",
                    )
                )

        barrier = _kotlin_function_body(
            source,
            "internal fun convergeOwnerFreeStopAroundIdleRecovery",
        )
        if barrier is None:
            violations.append(
                Violation(
                    recovery,
                    "shared owner-free Stop recovery barrier is missing",
                )
            )
        else:
            first_owner_free = barrier.find("ownerFreeStopConvergence?.converge()")
            synthesis = barrier.find("recovery?.ensureObligation()")
            second_owner_free = barrier.find(
                "ownerFreeStopConvergence?.converge()",
                first_owner_free + 1,
            )
            if (
                first_owner_free < 0
                or synthesis < 0
                or second_owner_free < 0
                or not (first_owner_free < synthesis < second_owner_free)
            ):
                violations.append(
                    Violation(
                        recovery,
                        "shared recovery must settle retained owner-free Stop, synthesize idle "
                        "recovery, then settle a permission-loss Stop",
                    )
                )

        scanner = _kotlin_function_body(source, "fun scan")
        if (
            scanner is None
            or "convergeOwnerFreeStopAroundIdleRecovery(" not in scanner
            or scanner.find("convergeOwnerFreeStopAroundIdleRecovery(")
            > scanner.find("return readyScan()")
        ):
            violations.append(
                Violation(
                    recovery,
                    "process Ready scan must cross the shared owner-free recovery barrier first",
                )
            )

    revoked_stop = require_markers(
        android / "AndroidRevokedVpnPermissionStopConvergence.kt",
        "staged permission-loss Stop and independent owner-free convergence",
        (
            "internal class AndroidRevokedVpnPermissionIdleRestoreFence(",
            "if (ownsActiveVpn()) return true",
            "AndroidRevokedVpnPermissionStopCoordinator(",
            "DeferUntilOwnerFreeCheckpoint",
            ").stageActiveTunnel()",
            "internal class AndroidOwnerFreeStopProcessStartConvergence(",
            "repository.snapshotAuthority().openNativeStopLogicalID()",
            "AndroidPlatformNativeRuntimeDetachedFence.from(",
            "AndroidRevokedVpnPermissionStopConvergenceCoordinator(",
        ),
    )
    if revoked_stop:
        permission_scope = _named_brace_scope(
            revoked_stop,
            r"\binternal\s+class\s+AndroidRevokedVpnPermissionIdleRestoreFence\b",
        )
        if permission_scope is None:
            violations.append(
                Violation(
                    android / "AndroidRevokedVpnPermissionStopConvergence.kt",
                    "revoked-permission admission fence scope is missing",
                )
            )
        else:
            for forbidden in (
                "AndroidPlatformNativeRuntimeProofStore",
                "AndroidPlatformNativeRuntimeProcessEpoch",
                "AndroidPlatformDurableRecoveryWakeScheduler",
                "AndroidRevokedVpnPermissionStopConvergenceCoordinator(",
            ):
                if forbidden in permission_scope:
                    violations.append(
                        Violation(
                            android / "AndroidRevokedVpnPermissionStopConvergence.kt",
                            "revoked-permission admission fence must only observe ownership and "
                            f"stage Stop, not own convergence dependency {forbidden}",
                        )
                    )

    require_markers(
        android / "AndroidPlatformStateProcessRuntime.kt",
        "production shared owner-free Stop recovery wiring",
        (
            "AndroidFrameworkActiveVpnOwnershipProbe(applicationContext)",
            "permissionFence = idleNativeRuntimePermissionFenceFactory.create(",
            "AndroidRevokedVpnPermissionIdleRestoreFence(",
            "AndroidOwnerFreeStopProcessStartConvergence(",
            "ownerFreeStopConvergence = ownerFreeStopProcessStartConvergence",
            "convergeOwnerFreeStopAroundIdleRecovery(",
        ),
    )
    process_runtime_path = android / "AndroidPlatformStateProcessRuntime.kt"
    if process_runtime_path.exists():
        process_runtime_source = process_runtime_path.read_text(encoding="utf-8")
        if (
            process_runtime_source.count(
                "ownerFreeStopConvergence = ownerFreeStopProcessStartConvergence,"
            )
            != 3
        ):
            violations.append(
                Violation(
                    process_runtime_path,
                    "production shared owner-free Stop recovery wiring must cover the "
                    "composition scanner, Service pre-attach boundary, and initial process scan",
                )
            )
        if process_runtime_source.count("VpnService.prepare(applicationContext)") != 1:
            violations.append(
                Violation(
                    process_runtime_path,
                    "VpnService.prepare must remain only at the explicit Start permission decision",
                )
            )
        composition_scope = _kotlin_named_type_scope(
            process_runtime_source,
            "AndroidPlatformStateProcessComposition",
        )
        if (
            composition_scope is None
            or re.search(
                r"\bfun\s+ensureIdleNativeRuntimeRecoveryObligation\s*\(\s*\)"
                r"[\s\S]{0,180}=\s*convergeOwnerFreeStopAroundIdleRecovery\s*\(",
                _mask_kotlin_non_code(composition_scope),
            )
            is None
        ):
            violations.append(
                Violation(
                    process_runtime_path,
                    "Service pre-attach recovery must cross the shared owner-free Stop barrier",
                )
            )
    active_vpn_probe_path = android / "AndroidFrameworkActiveVpnOwnershipProbe.kt"
    require_markers(
        active_vpn_probe_path,
        "read-only active VPN owner proof",
        (
            "capabilities.hasTransport(NetworkCapabilities.TRANSPORT_VPN)",
            "ownerUid = capabilities.ownerUid",
            "sdkInt < Build.VERSION_CODES.R",
        ),
    )
    tun_device_path = android / "AndroidVpnTunDevice.kt"
    if tun_device_path.exists():
        tun_device_source = tun_device_path.read_text(encoding="utf-8")
        if "VpnService.prepare(service)" in tun_device_source:
            violations.append(
                Violation(
                    tun_device_path,
                    "late TUN establish must not claim VPN ownership through VpnService.prepare",
                )
            )
    require_markers(
        android / "AndroidPlatformVpnPermissionCallbackMailbox.kt",
        "process-owned VPN permission callback mailbox",
        (
            "val request: AndroidActivityVpnPermissionLaunchRequest",
            "fun pendingExact(",
            "pending?.takeIf { it.request == request && launchedRequest == request }",
            "internal object AndroidNetpilotVpnPermissionCallbackMailbox",
        ),
    )
    require_markers(
        android / "AndroidPlatformActivityVpnPermissionLifecycleCoordinator.kt",
        "VPN permission callback lifecycle handoff",
        (
            "callbackMailbox.captureExact(it, granted)",
            "raw.captureExactCallback(callback.expectedRequest, callback.granted)",
            "raw.capturePendingCallback()",
            "permissionObservationHandoff.observe",
            "session.permissionObservationForegroundEpoch == session.foregroundEpoch",
        ),
    )
    require_markers(
        android / "AndroidPlatformActivityVpnPermissionRecovery.kt",
        "VPN permission missing-callback recovery",
        (
            "SynthesizeGranted",
            "SynthesizeDenied",
            "AwaitExactReturn",
            "RecoveryRequired",
            "MAX_UNRESOLVED_FOREGROUND_OBSERVATIONS",
        ),
    )
    require_markers(
        android / "AndroidFrameworkActivityVpnPermissionLauncher.kt",
        "authoritative foreground VPN permission observation",
        (
            "fun observeGrant()",
            "VpnService.prepare(activity) == null",
        ),
    )
    require_markers(
        android / "MainActivity.kt",
        "pending-only foreground VPN permission recovery wiring",
        (
            "permissionObserver = AndroidActivityVpnPermissionGrantObserver(",
            "composition.vpnPermissionLifecycle.resumed(generation)",
        ),
    )
    main_activity_path = android / "MainActivity.kt"
    if main_activity_path.exists():
        main_activity = main_activity_path.read_text()
        if "override fun onResume()" in main_activity:
            on_resume = main_activity.split("override fun onResume()", 1)[1].split(
                "override fun onPause()", 1
            )[0]
            if ".observeGrant(" in on_resume or "VpnService.prepare(" in on_resume:
                violations.append(
                    Violation(
                        main_activity_path,
                        "idle Activity resume must not probe Android VPN ownership",
                    )
                )
    require_markers(
        android / "AndroidMainActivityComposition.kt",
        "VPN permission process mailbox and pending-only main-thread observation wiring",
        (
            "callbackMailbox = AndroidNetpilotVpnPermissionCallbackMailbox.instance",
            "permissionObservationHandoff =",
            "permissionObservationMainThread.run(action)",
        ),
    )

    require_markers(
        android / "AndroidPhysicalNetworkRegistration.kt",
        "callback-local authoritative physical network registration",
        (
            "AndroidPhysicalNetworkRequestContract.AUTHORITATIVE",
            "NET_CAPABILITY_INTERNET",
            "NET_CAPABILITY_NOT_VPN",
            "registerBestMatchingNetworkCallback",
            "manager.requestNetwork(request, callback, handler)",
            "manager.requestNetwork(request, callback)",
            "dispatcher.accept(event)",
        ),
    )
    require_markers(
        android / "AndroidPhysicalNetworkSource.kt",
        "same-handle callback-local physical network reducer",
        (
            "class AndroidPhysicalNetworkReducer",
            "if (previousHandle == networkHandle)",
            "if (current.capabilities == capabilities)",
            "if (current.linkProperties == linkProperties)",
            "AndroidPhysicalNetworkInvalidationReason.REPLACED_AWAITING_METADATA",
            "AndroidPhysicalNetworkInvalidationReason.DNS_MISSING",
        ),
    )
    require_markers(
        android / "AndroidUnderlayTransaction.kt",
        "same-generation underlay DNS transaction and applied-route gate",
        (
            "data class AndroidVpnPhysicalEpoch",
            "class AndroidAppliedRouteLeaseGate",
            "effects.clearAppliedRoute(physicalEpoch)",
            "AndroidUnderlayPhase.RollingBack",
            "AndroidUnderlayPhase.Clearing",
            "AndroidUnderlayFailureKind.ROUTE_CLEAR_FAILED",
        ),
    )
    require_markers(
        android / "AndroidPhysicalUnderlayCoordinator.kt",
        "bootstrap-to-committed physical route coordinator",
        (
            "class AndroidPhysicalUnderlayCoordinator",
            "fun awaitBootstrapCandidate(",
            "expectedBootstrapLease",
            "bootstrapGate.closePermanently()",
            "transactionEvidence.stable",
            "routeLeaseGate.isCurrent(routeLease)",
            "fun stopAndAwait()",
        ),
    )
    require_markers(
        android / "AndroidVpnPhysicalUnderlayRuntime.kt",
        "production exact physical route runtime",
        (
            "class AndroidVpnPhysicalUnderlayRuntime",
            "reserveTunGeneration()",
            "fun openTunAndCommit()",
            "establishTun(lease.reservation, candidate.network)",
            "attachEstablishedVpn(lease.routeOwner, bootstrap)",
            "fun protectSocket(fd: Int)",
            "readyForTun",
            "tun.closingOwner == null",
            "tun.closingTunGeneration == null",
            "!tun.closeAttemptInProgress",
            "current.isFullyReleased()",
            "socketRouteTelemetry =",
            "exactSocketRouteTelemetrySnapshot()",
        ),
    )
    require_markers(
        android / "AndroidExactSocketRouteBinder.kt",
        "exact committed Network socket binding",
        (
            "protectAndBindCurrent",
            "data class AndroidExactSocketRouteTelemetrySnapshot",
            "totalAttemptCount ==",
            "staleLeaseRejectedCount",
            "inFlightCount",
            "fun protectorForOwner(",
            "ParcelFileDescriptor.fromFd(fd)",
            "network.bindSocket(duplicate)",
        ),
    )
    require_markers(
        android / "NetpilotVpnService.kt",
        "production physical route composition",
        (
            "AndroidVpnPhysicalUnderlayRuntime(",
            "AndroidFrameworkPhysicalNetworkRegistrationFactory(",
            "AndroidVpnMihomoUnderlayEffects.forVpnService(",
            "platformOwnershipFence.isRevoked() || tunDevice.resourceSnapshot().confirmsClosed(epoch.tunGeneration)",
            "establishTun = tunDevice::openWithExactUnderlay",
            "binder.protectorForOwner(routeOwner)",
            "{ fd -> physicalUnderlayRuntime.protectSocket(fd) }",
            "networkMonitorState = { physicalUnderlayRuntime.snapshot() }",
            "startNetworkMonitor = { physicalUnderlayRuntime.start() }",
            "stopNetworkMonitor = { physicalUnderlayRuntime.stop() }",
        ),
    )
    service_path = android / "NetpilotVpnService.kt"
    service_source = service_path.read_text(encoding="utf-8")
    if "physicalUnderlayRuntime::" in service_source:
        violations.append(
            Violation(
                service_path,
                "Service construction must not eagerly evaluate the physical underlay lazy receiver",
            )
        )
    retired_network_files = (
        android / "AndroidDefaultNetworkMonitor.kt",
        android / "AndroidUnderlyingNetworkSelector.kt",
    )
    for retired in retired_network_files:
        if retired.exists():
            violations.append(
                Violation(
                    retired,
                    "legacy global/list-order Android network selection must remain deleted",
                )
            )
    for production in android.glob("*.kt"):
        source = production.read_text(encoding="utf-8")
        for forbidden in (
            "registerDefaultNetworkCallback",
            "manager.activeNetwork",
            "manager.allNetworks",
        ):
            if forbidden in source:
                violations.append(
                    Violation(
                        production,
                        "production must not restore global Android network selection: "
                        + forbidden,
                    )
                )
    direct_physical_stop = re.compile(
        r"\bphysicalUnderlayRuntime\s*\.\s*stop\s*\(\s*\)"
    )
    coordinator_stop_wiring = re.compile(
        r"\bstopNetworkMonitor\s*=\s*\{\s*"
        r"physicalUnderlayRuntime\s*\.\s*stop\s*\(\s*\)\s*\}"
    )
    direct_physical_stop_count = 0
    for production in android.glob("*.kt"):
        masked = _mask_kotlin_non_code(
            production.read_text(encoding="utf-8")
        )
        calls = list(direct_physical_stop.finditer(masked))
        direct_physical_stop_count += len(calls)
        allowed_wiring = (
            list(coordinator_stop_wiring.finditer(masked))
            if production == service_path
            else []
        )
        for call in calls:
            if not any(
                wiring.start() <= call.start() and call.end() <= wiring.end()
                for wiring in allowed_wiring
            ):
                violations.append(
                    Violation(
                        production,
                        "physical underlay Stop must only be injected through the "
                        "AndroidCommandServerCoordinator network-stop boundary",
                    )
                )
    if service_path.exists() and direct_physical_stop_count != 1:
        violations.append(
            Violation(
                service_path,
                "production must retain exactly one coordinator-owned "
                "physicalUnderlayRuntime.stop() invocation",
            )
        )
    require_markers(
        android / "AndroidVpnTunDevice.kt",
        "fail-closed Android TUN and DNS capture",
        (
            'dnsHijack = when (tun.dnsCaptureMode)',
            '"0.0.0.0"',
            "this.descriptor != null ->",
            "cannot attach a replacement Android TUN before the current descriptor is closed",
            "check(!resource.snapshot().open)",
            "cannot establish a replacement VPN before closing the current TUN",
            "fun reserveTunGeneration()",
            "fun openWithExactUnderlay(",
            "resource.attach(reservation, descriptor, owner, application.selfExcluded)",
            "exact Android TUN establish requires a durable operation owner",
            "private class ClosingReceipt",
            "closingOwner = receipt?.owner",
            "closingTunGeneration = receipt?.tunGeneration",
            "closeAttemptInProgress = receipt?.attemptInProgress == true",
            "if (closingReceipt === receipt)",
        ),
    )
    require_markers(
        android / "AndroidCommandServerCoordinator.kt",
        "post-establish Mihomo failure cleanup",
        (
            "releaseTunAfterFailedStart",
            "if (tunOpened)",
            "runCatching(releaseTunAfterFailedStart).onFailure(failure::addSuppressed)",
            "enum class AndroidMihomoNativeStartStage",
            "reportStage(AndroidMihomoNativeStartStage.ApplyingConfig)",
            "reportStage(AndroidMihomoNativeStartStage.StartingTun)",
        ),
    )
    command_coordinator = android / "AndroidCommandServerCoordinator.kt"
    if command_coordinator.exists():
        command_source = command_coordinator.read_text(encoding="utf-8")
        mihomo_handle_scope = _kotlin_named_type_scope(
            command_source,
            "AndroidMihomoEngineRuntimeHandle",
        )
        close_body = (
            None
            if mihomo_handle_scope is None
            else _kotlin_named_function_body(mihomo_handle_scope, "close")
        )
        close_steps = (
            re.compile(r"\brunCatching\s*\(\s*stopTun\s*\)"),
            re.compile(r"\brunCatching\s*\(\s*shutdown\s*\)"),
            re.compile(r"\bdetachPlatform\s*\(\s*platformOwner\s*\)"),
        )
        close_positions: list[int] = []
        if close_body is not None:
            masked_close = _mask_kotlin_non_code(close_body)
            for step in close_steps:
                matches = list(step.finditer(masked_close))
                if len(matches) != 1:
                    close_positions = []
                    break
                close_positions.append(matches[0].start())
        if (
            len(close_positions) != len(close_steps)
            or close_positions != sorted(close_positions)
        ):
            violations.append(
                Violation(
                    command_coordinator,
                    "AndroidMihomoEngineRuntimeHandle.close must preserve "
                    "stopTun -> shutdown -> detachPlatform order",
                )
            )

        execute_stop_body = _kotlin_named_function_body(command_source, "executeStop")
        if execute_stop_body is None:
            violations.append(
                Violation(
                    command_coordinator,
                    "Mihomo coordinator must expose one ordered physical-resource stop boundary",
                )
            )
        else:
            handle_stop = "executeHandleStop(action)"
            network_stop = "executeNetworkStop(action)"
            if (
                "private fun executeHandleStop(" not in command_source
                or "private fun executeNetworkStop(" not in command_source
                or handle_stop not in execute_stop_body
                or network_stop not in execute_stop_body
                or execute_stop_body.index(handle_stop) > execute_stop_body.index(network_stop)
            ):
                violations.append(
                    Violation(
                        command_coordinator,
                        "Mihomo handle shutdown must be attempted before route revocation",
                    )
                )
    service_path = android / "NetpilotVpnService.kt"
    if service_path.exists():
        service_release_body = _kotlin_named_function_body(
            service_source,
            "releaseDurablePhysicalResourcesOnce",
        )
        if (
            service_release_body is None
            or "commandServerCoordinator.executeStop(commandStop)"
            not in service_release_body
            or "commandServerCoordinator.executeHandleStop(commandStop)"
            in service_release_body
            or "commandServerCoordinator.executeNetworkStop(commandStop)"
            in service_release_body
        ):
            violations.append(
                Violation(
                    service_path,
                    "durable abandon must reuse the ordered Mihomo-before-route stop boundary",
                )
            )
    require_markers(
        repository
        / "ui/flutter/android/app/src/test/kotlin/app/netpilot/android/"
        "AndroidCommandServerCoordinatorTest.kt",
        "Mihomo-before-route shutdown regression coverage",
        (
            "current stop keeps the physical route until engine shutdown completes",
            "engine shutdown failure still revokes the route and blocks a successor",
            'listOf("engine-stop", "engine-close", "network-stop")',
        ),
    )
    require_markers(
        android / "AndroidPlatformVpnServiceResourceController.kt",
        "fail-closed partial native start cleanup",
        (
            "cleanupFailedStart(command.desiredOwner, handle, failure)",
            "private fun cleanupFailedStart(",
            "PhysicalCleanupFailures",
            "tunSnapshot().isFullyReleased()",
        ),
    )
    require_markers(
        android / "AndroidVpnTunDevice.kt",
        "exact descriptor release and route cleanup",
        (
            "fun isFullyReleased()",
            "lastClosedTunGeneration = receipt.tunGeneration",
            "lastClosedTunGeneration == generation && lastTunGeneration == generation && isFullyReleased()",
            "closingOwner != null || closingTunGeneration != null || closeAttemptInProgress",
        ),
    )
    resource_controller = android / "AndroidPlatformVpnServiceResourceController.kt"
    if resource_controller.exists():
        resource_source = resource_controller.read_text(encoding="utf-8")
        resource_scope = _kotlin_named_type_scope(
            resource_source,
            "AndroidPlatformVpnServiceResourceController",
        )
        resource_stop_steps = (
            re.compile(r"\bstopRuntimeMonitor\s*\(\s*monitor\s*\)"),
            re.compile(r"\bstopCommandServer\s*\(\s*handle\s*\)"),
            re.compile(r"\bcloseTunOwnerAndProveReleased\s*\("),
        )
        for function_name, detail in (
            (
                "release",
                "durable native cleanup must preserve runtime monitor -> "
                "Mihomo -> TUN release order",
            ),
            (
                "cleanupFailedStart",
                "failed durable native start cleanup must preserve runtime monitor -> "
                "Mihomo -> TUN release order",
            ),
        ):
            body = (
                None
                if resource_scope is None
                else _kotlin_named_function_body(resource_scope, function_name)
            )
            positions: list[int] = []
            if body is not None:
                masked_body = _mask_kotlin_non_code(body)
                for step in resource_stop_steps:
                    matches = list(step.finditer(masked_body))
                    if len(matches) != 1:
                        positions = []
                        break
                    positions.append(matches[0].start())
            if (
                len(positions) != len(resource_stop_steps)
                or positions != sorted(positions)
            ):
                violations.append(Violation(resource_controller, detail))
    require_markers(
        android / "AndroidEngineFamilyMigration.kt",
        "Host capability identity refresh without deleting authority",
        (
            'ANDROID_ENGINE_RUNTIME_MARKER = "netpilot-engine-runtime.marker"',
            "AndroidTunnelArtifactHostExecutionCapabilityProvider.CAPABILITY_ID",
            "AndroidTunnelArtifactHostExecutionCapabilityProvider.REVISION",
            "UPDATE_RUNTIME_IDENTITY",
            "KEEP_RUNTIME_IDENTITY",
            "publishMarker(marker)",
        ),
    )
    require_markers(
        repository / "internal/compiler/mihomo/compiler.go",
        "catch-all UDP and TCP DNS hijack",
        ('tun["dns-hijack"] = []any{"any:53", "tcp://any:53"}',),
    )

    live_smoke = repository / (
        "ui/flutter/android/app/src/androidTest/kotlin/app/netpilot/android/"
        "LiveClashMetaAndroidInstrumentedTest.kt"
    )
    if live_smoke.exists():
        source = require_markers(
            live_smoke,
            "external-UID physical live YAML lifecycle acceptance",
            (
                ".executeShellCommand(command)",
                "ParcelFileDescriptor.AutoCloseInputStream",
                "NETPILOT_EXTERNAL_TCP_RC",
                "NETPILOT_EXTERNAL_PROBE_START",
                "NETPILOT_EXTERNAL_PROBE_UID",
                "NETPILOT_EXTERNAL_PROBE_COMMAND_RC",
                "NETPILOT_EXTERNAL_PROBE_END",
                "externalUid == SHELL_UID",
                "toybox timeout -s KILL",
                "toybox nc -w 15 -q 2",
                " </dev/null >/dev/null 2>&1",
                "encodedUiAutomationShellCommand(body)",
                "durationMs <=",
                'label = "raw IPv4 TCP"',
                'label = "hostname DNS plus TCP"',
                'label = "HTTP response"',
                'label = "TLS HTTPS response"',
                "www.baidu.com",
                "https://www.google.com/generate_204",
                "requireObservedInProcessHTTPSProbe(",
                "status in 200..399",
                "observationMatchesProbe(",
                "observation.id !in observationIDsBefore",
                "observation.hasProvenance()",
                "observation.provenance.profileId == profileID",
                "observation.provenance.tunnelSession == expectedSession",
                "observation.provenance.tunnelArtifact == expectedArtifact",
                "observation.provenance.hasProducer()",
                "observation.provenance.producer.opaqueId.isNotBlank()",
                "observation.provenance.producer.generation > 0L",
                "RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR",
                "observationCreatedUnixSeconds",
                "observationObservedUnixSeconds",
                "probeStartedUnixSeconds",
                "expectedPort = probe.expectedPort",
                "destinationPort(observationDestination)",
                "runDataPlaneCycle(",
                "cycle = 1,",
                "cycle = 2,",
                "assertAndroidVpnDataPlaneReady(",
                "MID_START_NETWORK_RECOVERY_ARGUMENT",
                "failureDelta in 1L..MAX_EXPECTED_NETWORK_RECOVERY_REJECTIONS",
                "failureDelta,\n            exact.staleLeaseRejectedCount",
                "expectedFailureBaseline.staleLeaseRejectedCount",
                "assertPhysicalDataPlaneStopped()",
                "!AndroidMihomoPlatformBridge.telemetrySnapshot().attached",
                "AndroidVpnProcessController.nativeRuntimeResourceEvidence()",
                "AndroidVpnProcessController.physicalUnderlaySnapshot()",
                "AndroidMihomoPlatformBridge.telemetrySnapshot()",
                "route.socketRouteTelemetry.totalAttemptCount >",
                "readyBefore.route.socketRouteTelemetry.totalAttemptCount",
                "readyBefore.protection.failureCount",
                "readyBefore.protection.withoutOwnerCount",
                "telemetry.protectRejectedCount",
                "telemetry.bindOrDuplicateFailureCount",
                "telemetry.staleLeaseRejectedCount",
                "telemetry.invalidFdCount",
                "assertCleanMihomoRetirement(",
                'label = "first Stop to second Start"',
                "MIHOMO_RETIREMENT_QUIESCENCE_MS",
                "requireRetirementEvidenceRunID(arguments)",
                'RETIREMENT_LOG_MARKER = "NETPILOT_RETIREMENT_MARKER"',
                'RETIREMENT_PHASE_BEGIN = "retirement_begin"',
                'RETIREMENT_PHASE_QUIET_BEGIN = "quiet_begin"',
                'RETIREMENT_PHASE_END = "retirement_end"',
                "serviceGeneration = firstRetirementBaseline.serviceGeneration",
                "serviceGeneration = secondRetirementBaseline.serviceGeneration",
                "service_generation=$serviceGeneration elapsed_ms=$elapsedMs pid=$processID",
                "Process.myPid()",
                "AndroidVpnProcessController.durableRetirementProcessEvidence(",
                "cleanupTerminal.kind == AndroidVpnServiceCleanupTerminalKind.Succeeded",
                "cleanupOwner.pendingTask == null",
                "baseline.vpnNetwork.networkHandle !in systemNetworks.allNetworkHandles",
                "current.linkAddresses.any(baseline.vpnNetwork.linkAddresses::contains)",
                "retiredTunInterface.ipAddresses.none(",
                "!protection.attached",
                "protection.generation == baseline.protection.generation",
                '"$label changed bridge generation"',
                "before.attemptCount, after.attemptCount",
                "before.successCount, after.successCount",
                "before.failureCount, after.failureCount",
                "before.withoutOwnerCount",
                "before.lateCompletionCount",
                "before.deadlineCancellationFailureCount",
                "before.totalTimeoutCount",
                "PHYSICAL_RETIREMENT_CONDITION_TIMEOUT_MS = 15_000L",
                "10L * MIHOMO_RETIREMENT_QUIESCENCE_MS",
                "PHYSICAL_RETIREMENT_MINIMUM_QUIET_SAMPLES = 25",
                "PHYSICAL_RETIREMENT_MAX_SAMPLE_GAP_MS = 1_000L",
                'RETIREMENT_QUIET_SAMPLE_LOG_MARKER =',
                '"NETPILOT_RETIREMENT_QUIET_SAMPLE"',
                "sampleCount >= PHYSICAL_RETIREMENT_MINIMUM_QUIET_SAMPLES",
                "maximumSampleGapMs <= PHYSICAL_RETIREMENT_MAX_SAMPLE_GAP_MS",
                "actualQuietWindowMs >= PHYSICAL_RETIREMENT_QUIET_WINDOW_MS",
                "sample_gap_ms=$sampleGapMs",
                "max_gap_ms=$maximumSampleGapMs",
                "DATA_PLANE_STAGE_STATUS_KEY",
                'label = "second Start"',
                "assertRunningAppliedArtifactBound(",
                "authority.host.artifactLifecycle.applied",
                "actualConfig.toByteArray(Charsets.UTF_8).sha256Hex()",
                "apply.appliedArtifact.configSha256",
                "LIVE_YAML_SHA256_ARGUMENT",
                "bytes.sha256Hex()",
                "NETPILOT_BROWSER_INTERACTIVE_ACCEPTANCE=not_run_required_separately",
                "val clashPort = allocateLoopbackClashPort(",
                "controllerSecret = controllerSecret",
                '"127.0.0.1:$clashPort"',
                "Mihomo.validateConfig(actualConfig)",
                "runRoutingPolicyMatrix(",
                "runRoutingPolicyDataPlaneCase(",
                '"smart-balanced-v1"',
                '"low-latency-v1"',
                '"stable-v1"',
                '"large-transfer-v1"',
                '"direct-first-v1"',
                '"proxy-first-v1"',
                '"policy_custom_direct_manual"',
                '"policy_custom_proxy_latency"',
                "RoutingPolicyMode.ROUTING_POLICY_MODE_BUILT_IN",
                "RoutingPolicyMode.ROUTING_POLICY_MODE_CUSTOM",
                "requireSuccessfulExternalProbe(",
                "requireSuccessfulInProcessHTTPSProbe(",
            ),
        )
        if "toybox nc -z" in source:
            violations.append(
                Violation(
                    live_smoke,
                    "physical live YAML probes must remain compatible with Android 10 Toybox",
                )
            )
        if "live smoke should not enable Clash API" in source:
            violations.append(
                Violation(
                    live_smoke,
                    "live YAML smoke must preserve its Host-owned loopback controller contract",
                )
            )
        if '!config.contains("raw.githubusercontent.com")' in source:
            violations.append(
                Violation(
                    live_smoke,
                    "live YAML smoke must not reject legitimate imported provider URLs",
                )
            )
        lifecycle_body = _kotlin_named_function_body(
            source,
            "importedPrivateYamlCompletesTwoDataPlaneCyclesAcrossStopAndRestart",
        )
        proof_call_positions: list[int] = []
        proof_call_sources: list[str] = []
        if lifecycle_body is not None:
            masked_lifecycle_body = _mask_kotlin_non_code(lifecycle_body)
            for proof_call in re.finditer(
                r"\bassertCleanMihomoRetirement\s*\(",
                masked_lifecycle_body,
            ):
                opening = masked_lifecycle_body.find("(", proof_call.start())
                closing = _kotlin_balanced_end(
                    masked_lifecycle_body,
                    opening,
                    "(",
                    ")",
                )
                if closing is None:
                    proof_call_positions = []
                    proof_call_sources = []
                    break
                proof_call_positions.append(proof_call.start())
                proof_call_sources.append(
                    " ".join(
                        lifecycle_body[proof_call.start():closing + 1].split()
                    )
                )
        expected_proof_calls = [
            "assertCleanMihomoRetirement( label = \"first Stop\", cycle = 1, "
            "runID = retirementEvidenceRunID, context = context, "
            "baseline = firstRetirementBaseline, )",
            "assertCleanMihomoRetirement( label = \"second Stop\", cycle = 2, "
            "runID = retirementEvidenceRunID, context = context, "
            "baseline = secondRetirementBaseline, )",
        ]
        if (
            lifecycle_body is None
            or len(proof_call_positions) != 2
            or proof_call_sources != expected_proof_calls
            or "val firstRetiredProtection = assertCleanMihomoRetirement("
            not in lifecycle_body
        ):
            violations.append(
                Violation(
                    live_smoke,
                    "physical live YAML lifecycle must invoke exactly two Stop retirement "
                    "proofs bound to the first/second baseline, cycle and run ID",
                )
            )

        first_baseline = (
            -1
            if lifecycle_body is None
            else lifecycle_body.find(
                "val firstRetirementBaseline = captureMihomoRetirementBaseline("
            )
        )
        first_begin = (
            -1
            if lifecycle_body is None
            else lifecycle_body.find(
                "phase = RETIREMENT_PHASE_BEGIN,",
                first_baseline + 1,
            )
        )
        first_stop = (
            -1
            if lifecycle_body is None
            else lifecycle_body.find(
                "val firstStopped = stopDurableVpnIfNeeded(client)",
                first_begin + 1,
            )
        )
        first_proof = proof_call_positions[0] if len(proof_call_positions) == 2 else -1
        second_start = (
            -1
            if lifecycle_body is None
            else lifecycle_body.find(
                "client.startTunnel(profileID = profileID, smartRouting = true)",
                first_proof + 1,
            )
        )
        second_running = (
            -1
            if lifecycle_body is None
            else lifecycle_body.find(
                "val secondRunning = waitForStaticVpnRunning(client, profileID)",
                second_start + 1,
            )
        )
        second_baseline = (
            -1
            if lifecycle_body is None
            else lifecycle_body.find(
                "val secondRetirementBaseline = captureMihomoRetirementBaseline(",
                second_running + 1,
            )
        )
        second_begin = (
            -1
            if lifecycle_body is None
            else lifecycle_body.find(
                "phase = RETIREMENT_PHASE_BEGIN,",
                second_baseline + 1,
            )
        )
        second_stop = (
            -1
            if lifecycle_body is None
            else lifecycle_body.find(
                "val secondStopped = stopDurableVpnIfNeeded(client)",
                second_begin + 1,
            )
        )
        second_proof = proof_call_positions[1] if len(proof_call_positions) == 2 else -1
        if (
            min(
                first_baseline,
                first_begin,
                first_stop,
                first_proof,
                second_start,
                second_running,
                second_baseline,
                second_begin,
                second_stop,
                second_proof,
            )
            < 0
            or not (
                first_baseline
                < first_begin
                < first_stop
                < first_proof
                < second_start
                < second_running
                < second_baseline
                < second_begin
                < second_stop
                < second_proof
            )
        ):
            violations.append(
                Violation(
                    live_smoke,
                    "physical live YAML retirement markers and proofs must follow each exact "
                    "Stop, and the first proof must complete before the second Start",
                )
            )

        quiet_begin = source.find("phase = RETIREMENT_PHASE_QUIET_BEGIN,")
        quiet_assertion = source.find(
            "val quiet = assertPhysicalRetirementRemainsQuiet(",
            quiet_begin + 1,
        )
        retirement_end = source.find(
            "phase = RETIREMENT_PHASE_END,",
            quiet_assertion + 1,
        )
        if (
            quiet_begin < 0
            or quiet_assertion < 0
            or retirement_end < 0
            or not (
                quiet_begin < quiet_assertion < retirement_end
            )
        ):
            violations.append(
                Violation(
                    live_smoke,
                    "physical live YAML retirement markers must fence each Stop and its exact "
                    "10-second quiet assertion",
                )
            )

    live_gate = repository / "scripts/android-live-yaml-smoke-arm64.sh"
    if live_gate.exists():
        source = require_markers(
            live_gate,
            "physical live YAML continuous retirement logcat gate",
            (
                'ADB_BIN="${ADB_BIN:-adb}"',
                "export ADB_BIN",
                'export ADB="$ADB_BIN"',
                'ADB_DEVICE=("$ADB_BIN" -s "$ADB_SERIAL")',
                'CONTINUOUS_LOGCAT="$OUT_DIR/continuous-logcat.txt"',
                "setsid --fork --wait bash -c",
                'exec "$@"',
                "continuous_logcat_process_pid",
                "continuous_logcat_cleared=false",
                "continuous_logcat_start_scope=tail_1_then_follow",
                "logcat -T 1 -v threadtime",
                "redact_log_evidence",
                'RUNTIME_LOG_REDACTOR="$REPO_ROOT/scripts/redact_android_runtime_log.py"',
                "runtime_log_redaction=failed_raw_log_discarded",
                "continuous_logcat_started_alive=true",
                "continuous_logcat_pgid",
                "continuous_logcat_forced_kill",
                "stop_continuous_logcat",
                "trap cleanup EXIT",
                '-e netpilotRetirementRunId "$RETIREMENT_RUN_ID"',
                "assert_android_live_yaml_retirement_logcat.py",
                '--logcat "$CONTINUOUS_LOGCAT"',
                '--run-id "$RETIREMENT_RUN_ID"',
            ),
        )
        stream_start = source.find(
            '\nstart_continuous_logcat\n\nlog "Running exact private YAML'
        )
        instrumentation = source.find(
            '"${ADB_DEVICE[@]}" shell am instrument -w -r',
            stream_start + 1,
        )
        stream_stop = source.find(
            "\nif ! stop_continuous_logcat; then",
            instrumentation + 1,
        )
        redaction = source.find(
            '\nredact_log_evidence \\\n    "$CONTINUOUS_LOGCAT"',
            stream_stop + 1,
        )
        contract = source.find(
            'python3 "$RETIREMENT_LOGCAT_CONTRACT"',
            redaction + 1,
        )
        if (
            stream_start < 0
            or instrumentation < 0
            or stream_stop < 0
            or redaction < 0
            or contract < 0
            or not stream_start < instrumentation < stream_stop < redaction < contract
        ):
            violations.append(
                Violation(
                    live_gate,
                    "physical live YAML continuous logcat must start before instrumentation, "
                    "stop after it, redact it, and pass its exact-run parser",
                )
            )
        if "logcat -c" in source:
            violations.append(
                Violation(
                    live_gate,
                    "physical live YAML retirement evidence must not clear historical logcat",
                )
            )
        if re.search(r"(?m)^\s*adb\s+-s(?:\s|$)", source):
            violations.append(
                Violation(
                    live_gate,
                    "physical live YAML gate must route every direct device command through "
                    "its explicit ADB_BIN array",
                )
            )

    retirement_logcat_contract = (
        repository / "scripts/assert_android_live_yaml_retirement_logcat.py"
    )
    if retirement_logcat_contract.exists():
        source = require_markers(
            retirement_logcat_contract,
            "physical live YAML retirement logcat parser",
            (
                "EXPECTED_MARKERS = (",
                '(1, "retirement_begin")',
                '(1, "quiet_begin")',
                '(1, "retirement_end")',
                '(2, "retirement_begin")',
                '(2, "quiet_begin")',
                '(2, "retirement_end")',
                "MINIMUM_QUIET_WINDOW_MS = 10_000",
                "marker elapsed time moved backwards",
                "quiet_duration_ms < MINIMUM_QUIET_WINDOW_MS",
                "generations[1] <= generations[0]",
                "vpnservice.protect rejected socket",
                "mihomo platform is unavailable",
                "mihomo runtime shutdown failed",
                "_threadtime_pid(line) != exact_pid",
            ),
        )
        if '"context canceled"' in source or "'context canceled'" in source:
            violations.append(
                Violation(
                    retirement_logcat_contract,
                    "generic context cancellation must not become a teardown-error signature",
                )
            )

    require_markers(
        repository / (
            "ui/flutter/android/app/src/androidTest/kotlin/app/netpilot/android/"
            "AndroidUiAutomationShellCommand.kt"
        ),
        "UiAutomation complex shell command argv preservation",
        (
            "Runtime.exec(String)",
            "Base64.NO_WRAP",
            "exec 2>&1",
            r"sh -c echo\${IFS}",
            r"|base64\${IFS}-d|sh",
        ),
    )
    terminal_probe = repository / (
        "ui/flutter/android/app/src/androidTest/kotlin/app/netpilot/android/"
        "NetpilotVpnInstrumentedTest.kt"
    )
    terminal_probe_source = require_markers(
        terminal_probe,
        "external VPN traffic probe terminal result",
        (
            "uiAutomationShellProbeWaitsForCommandCompletion",
            "uiAutomationConnectOnlyProbeDoesNotWaitForRemoteEof",
            "toybox nc -w 5 -q 1 127.0.0.1",
            "</dev/null;",
            "toybox nc -q 1 -w 12 www.baidu.com 443",
            "durationMs < CONNECT_ONLY_REMOTE_HOLD_MS",
            "encodedUiAutomationShellCommand(body)",
            "while (trigger.isAlive",
            "trigger.join(remainingMs)",
            "traffic fixture probe outlived its bounded completion budget",
            "triggerFailure.get()?.let { throw it }",
            "Mihomo observed no fresh matching successful traffic connection",
            "baselineConnectionIDs",
            "snapshot.id !in baselineConnectionIDs",
            "snapshot.createdAt >= probeStartedMs",
            "destinationPort(snapshot.destination) == fixture.expectedPort",
        ),
    )
    if "toybox nc -z" in terminal_probe_source:
        violations.append(
            Violation(
                terminal_probe,
                "external VPN traffic probes must remain compatible with Android 10 Toybox",
            )
        )

    android_test = (
        repository
        / "ui/flutter/android/app/src/androidTest/kotlin/app/netpilot/android"
    )
    require_markers(
        repository
        / "ui/flutter/android/app/src/debug/kotlin/app/netpilot/android/"
        "NotificationStopProcessDeathDebug.kt",
        "notification Stop exact second process-death owner",
        (
            "NotificationStopProcessDeathProbeReceiver",
            "sameProcessInstance(receiverPID, receiverStartTicks)",
            "Process.killProcess(receiverPID)",
            'put("receiver_kill_signal", "SIGKILL")',
            'put("receiver_process_confirmed_dead", true)',
        ),
    )
    require_markers(
        android_test / "ExecutableMihomoArtifactTestContract.kt",
        "executable Mihomo test artifact controller contract",
        (
            "EXECUTABLE_MIHOMO_TEST_CONTROLLER_SECRET",
            "controllerMatches.size",
            "secretMatches.size",
            '"127.0.0.1:$expectedPort"',
            "expectedSecret",
            "unquoteRootScalar",
        ),
    )
    executable_projection_tests = {
        android_test / "NotificationStopProcessDeathSeedInstrumentedTest.kt": (
            "seedStoppedAuthorityForColdNotificationStop",
        ),
        android_test / "NativeRuntimeProcessDeathSeedInstrumentedTest.kt": (
            "seedPersistedRuntimeAndDurableTunnelRequest",
        ),
        android_test / "NetpilotVpnInstrumentedTest.kt": (
            "compileMihomoConfigStartVpnServiceAndExposeRuntimeStatus",
            "vpnCapturesExternalTrafficWhileSystemStackOwnerStaysInVpn",
        ),
    }
    notification_seed_path = (
        android_test / "NotificationStopProcessDeathSeedInstrumentedTest.kt"
    )
    if notification_seed_path.exists():
        notification_seed_source = notification_seed_path.read_text(encoding="utf-8")
        notification_seed_body = _kotlin_named_function_body(
            notification_seed_source,
            "seedStoppedAuthorityForColdNotificationStop",
        )
        if notification_seed_body is not None:
            production_binding = notification_seed_body.find(
                "val production = ProductionControlV1ConnectedTestClient(context)"
            )
            profile_save = notification_seed_body.find(".saveProfile(SOURCE_NAME, source)")
            if not (0 <= production_binding < profile_save):
                violations.append(
                    Violation(
                        notification_seed_path,
                        "executable Mihomo notification Stop seed must initialize production "
                        "routing-policy Authority before profile save",
                    )
                )
    for test_path, function_names in executable_projection_tests.items():
        if not test_path.exists():
            continue
        test_source = test_path.read_text(encoding="utf-8")
        for function_name in function_names:
            body = _kotlin_named_function_body(test_source, function_name)
            if body is None:
                violations.append(
                    Violation(
                        test_path,
                        f"executable Mihomo projection test {function_name} is missing",
                    )
                )
                continue
            ordered_markers = (
                "clashPort = clashPort",
                "controllerSecret = EXECUTABLE_MIHOMO_TEST_CONTROLLER_SECRET",
                "assertExecutableMihomoControllerContract(",
                "expectedSecret = EXECUTABLE_MIHOMO_TEST_CONTROLLER_SECRET",
                "Mihomo.validateConfig(",
            )
            missing = [marker for marker in ordered_markers if marker not in body]
            if missing:
                violations.append(
                    Violation(
                        test_path,
                        "executable Mihomo projection test "
                        f"{function_name} is missing {', '.join(missing)}",
                    )
                )
                continue
            positions = [body.index(marker) for marker in ordered_markers]
            if positions != sorted(positions):
                violations.append(
                    Violation(
                        test_path,
                        "executable Mihomo projection test "
                        f"{function_name} must bind and assert its controller before validation",
                    )
                )
    require_markers(
        android / "AndroidTunPlanner.kt",
        "Mihomo system-stack owner VPN routing",
        (
            "includedPackages + ownPackageName",
            "excludedPackages.filterNot { it == ownPackageName }",
            "Android VPN package allow-list and deny-list cannot be combined",
            "selfExcluded = false",
            "VpnService.protect()",
        ),
    )
    require_markers(
        repository / "contracts/netpilot/v1/read_models.proto",
        "typed VPN owner-routing diagnostics",
        (
            "message AndroidVpnExactRouteDiagnostics",
            "optional uint64 service_generation = 1;",
            "optional uint64 tun_generation = 2;",
            "optional bool exact_owner_consistent = 19;",
            "optional bool exact_tun_generation_consistent = 20;",
            "optional bool ready_invariants_satisfied = 21;",
            "optional uint64 route_attempt_count = 22;",
            "optional uint64 invalid_fd_rejected_count = 27;",
            "message AndroidVpnServiceDiagnosticsBinding",
            "bool service_present = 1;",
            "optional uint64 service_generation = 2;",
            "TunnelSessionCursor tunnel_session = 3;",
            "optional uint64 resource_revision = 4;",
            "bool resource_route_atomic = 5;",
            "optional int64 captured_unix_ms = 6;",
            "message AndroidVpnDataPlaneDiagnostics",
            "optional bool owning_app_routed_inside_vpn = 15;",
            "optional AndroidVpnExactRouteDiagnostics exact_physical_route = 16;",
            "AndroidVpnServiceDiagnosticsBinding service_binding = 17;",
        ),
    )
    read_models = repository / "contracts/netpilot/v1/read_models.proto"
    read_models_source = read_models.read_text(encoding="utf-8")
    exact_route_start = read_models_source.find(
        "message AndroidVpnExactRouteDiagnostics {"
    )
    data_plane_start = read_models_source.find(
        "message AndroidVpnDataPlaneDiagnostics {",
        exact_route_start + 1,
    )
    exact_route_region = read_models_source[exact_route_start:data_plane_start]
    if (
        exact_route_start < 0
        or data_plane_start < 0
        or "session_token" in exact_route_region.lower()
    ):
        violations.append(
            Violation(
                read_models,
                "exact physical-route diagnostics must remain redacted and must not expose a session token",
            )
        )
    collector_source = require_markers(
        android / "AndroidVpnDataPlaneDiagnosticsCollector.kt",
        "exact VPN owner-routing diagnostic collection",
        (
            "AndroidVpnProcessController.dataPlaneEvidenceBundle()",
            "return fromBundle(",
            "resourceRouteAtomic = bundle.resources != null",
            "owningAppRoutedInsideVpn = resources",
            "!it.selfExcludedFromVpn",
            "capturedServiceGeneration = serviceBinding.serviceGeneration",
            "route.socketRouteTelemetry.totalAttemptCount",
            "route.socketRouteTelemetry.successCount",
            "route.socketRouteTelemetry.protectRejectedCount",
            "route.socketRouteTelemetry.bindOrDuplicateFailureCount",
            "route.socketRouteTelemetry.staleLeaseRejectedCount",
            "route.socketRouteTelemetry.invalidFdCount",
            "resources.resourceRevision % 2L == 0L",
            "route.transactionStateRevision?.let { it >= 0L && it % 2L == 0L }",
            "redactSessionToken(",
        ),
    )
    for forbidden in (
        "AndroidVpnProcessController.nativeRuntimeResourceEvidence()",
        "AndroidVpnProcessController.physicalUnderlaySnapshot()",
    ):
        if forbidden in collector_source:
            violations.append(
                Violation(
                    android / "AndroidVpnDataPlaneDiagnosticsCollector.kt",
                    "OP218 must not assemble data-plane evidence from independent process reads: "
                    + forbidden,
                )
            )
    require_markers(
        android / "AndroidVpnProcessController.kt",
        "Service-generation-fenced OP218 owner capture",
        (
            "fun dataPlaneEvidenceBundle()",
            "state.captureActiveOwner { service, lease ->",
            "service.volatileDataPlaneEvidenceBundle(lease)",
        ),
    )
    require_markers(
        android / "NetpilotVpnService.kt",
        "exact Service composition data-plane capture",
        (
            "val compositionBefore = instanceComposition.snapshot()",
            "compositionBefore.ownerLease == expectedLease",
            "compositionBefore.capability != null",
            "durableResourceController.diagnosticSnapshot()",
            "val compositionAfter = instanceComposition.snapshot()",
            "compositionAfter.capability === compositionBefore.capability",
        ),
    )
    require_markers(
        android / "AndroidPlatformVpnServiceResourceController.kt",
        "single-bracket VPN resource and route snapshot",
        (
            "internal fun diagnosticSnapshot()",
            "val network = networkMonitorState()",
            "revisionBefore == revisionAfter",
            "physicalUnderlay = network,",
        ),
    )
    require_markers(
        android / "AndroidActivityDiagnosticSnapshots.kt",
        "typed OP218 composite bundle invariants",
        (
            "data class AndroidVpnServiceDataPlaneEvidenceBundle(",
            "(resources == null) == (physicalUnderlay == null)",
            "resources.networkMonitorRunning == physicalUnderlay.running",
            "it == serviceGeneration",
        ),
    )
    require_markers(
        android / "AndroidMihomoPlatformBridge.kt",
        "in-flight socket-protection terminal telemetry",
        (
            "data class State(",
            "val lastGeneration: Long",
            "private val attemptCount = AtomicLong()",
            "Protection counters are process-cumulative instead of Owner-local",
            "State(active = null, lastGeneration = active.generation)",
            "state.active?.generation ?: state.lastGeneration",
        ),
    )

    require_markers(
        repository / "mobile/mihomo/mihomo.go",
        "embedded short-connection observation and late-dial cancellation",
        (
            "SnapshotWithRecentlyClosed(connectionObservationRetention)",
            "ResetRecentlyClosed()",
            "DefaultSocketHook is process-stable",
            "return context.Canceled",
        ),
    )
    require_markers(
        repository / "mobile/mihomo/mihomo_test.go",
        "embedded late-dial cancellation regression test",
        (
            "TestSocketHookCancelsLateDialAfterRuntimeRetirement",
            "errors.Is(err, context.Canceled)",
        ),
    )
    require_markers(
        repository / "third_party/mihomo/tunnel/statistic/manager.go",
        "recently closed Mihomo tracker retention",
        (
            "recentlyClosed xsync.Map",
            "func (m *Manager) SnapshotWithRecentlyClosed(",
            "func (m *Manager) ResetRecentlyClosed()",
        ),
    )
    require_markers(
        repository / "third_party/mihomo/component/resource/vehicle.go",
        "mobile HTTP provider cold-start timeout",
        (
            "DefaultHttpTimeout = time.Second * 30",
            "context.WithTimeout(ctx, h.timeout)",
        ),
    )

    health_check = repository / "third_party/mihomo/adapter/provider/healthcheck.go"
    if health_check.exists():
        source = health_check.read_text(encoding="utf-8")
        admission = source.find("func (hc *HealthCheck) admitOperation() bool")
        closed_fence = source.find("if hc.closed {", admission + 1)
        add = source.find("hc.inFlight.Add(1)", closed_fence + 1)
        close = source.find("func (hc *HealthCheck) close()")
        close_fence = source.find("hc.closed = true", close + 1)
        cancel = source.find("hc.ctxCancel()", close_fence + 1)
        wait = source.find("hc.inFlight.Wait()", cancel + 1)
        if (
            admission < 0
            or closed_fence < 0
            or add < 0
            or close < 0
            or close_fence < 0
            or cancel < 0
            or wait < 0
            or not (admission < closed_fence < add < close < close_fence < cancel < wait)
            or source.count("if !hc.admitOperation() {") < 2
        ):
            violations.append(
                Violation(
                    health_check,
                    "Mihomo HealthCheck must close admission before cancel-and-wait and track "
                    "both automatic process and direct check work",
                )
            )

    fetcher = repository / "third_party/mihomo/component/resource/fetcher.go"
    if fetcher.exists():
        source = fetcher.read_text(encoding="utf-8")
        close = source.find("func (f *Fetcher[V]) Close() error")
        close_fence = source.find("f.closed = true", close + 1)
        cancel = source.find("f.ctxCancel()", close_fence + 1)
        wait = source.find("f.inFlight.Wait()", cancel + 1)
        worker_add = source.find("f.inFlight.Add(1)", close + 1)
        worker_launch = source.find("go func() {", worker_add + 1)
        admission = source.find("func (f *Fetcher[V]) admitOperation() bool", worker_launch + 1)
        admission_fence = source.find("if f.closed {", admission + 1)
        operation_add = source.find("f.inFlight.Add(1)", admission_fence + 1)
        if (
            close < 0
            or close_fence < 0
            or cancel < 0
            or wait < 0
            or worker_add < 0
            or worker_launch < 0
            or admission < 0
            or admission_fence < 0
            or operation_add < 0
            or not (close < close_fence < cancel < wait < worker_add < worker_launch)
            or not (admission < admission_fence < operation_add)
        ):
            violations.append(
                Violation(
                    fetcher,
                    "Mihomo Fetcher must close admission before cancel-and-wait and admit its "
                    "pull worker before launch",
                )
            )

    proxy_provider = repository / "third_party/mihomo/adapter/provider/provider.go"
    if proxy_provider.exists():
        source = proxy_provider.read_text(encoding="utf-8")
        close = source.find("func (pp *proxySetProvider) Close() error")
        fetcher_close = source.find("fetcherErr := pp.Fetcher.Close()", close + 1)
        health_check_close = source.find(
            "healthCheckErr := pp.baseProvider.Close()",
            fetcher_close + 1,
        )
        if (
            close < 0
            or fetcher_close < 0
            or health_check_close < 0
            or not (close < fetcher_close < health_check_close)
        ):
            violations.append(
                Violation(
                    proxy_provider,
                    "Mihomo proxy provider retirement must stop Fetcher/onUpdate before "
                    "HealthCheck",
                )
            )

    tunnel_snapshots = repository / "third_party/mihomo/tunnel/tunnel.go"
    if tunnel_snapshots.exists():
        source = tunnel_snapshots.read_text(encoding="utf-8")
        for receiver, package_getter in (
            ("func (t tunnel) Proxies()", "return Proxies()"),
            ("func (t tunnel) Providers()", "return Providers()"),
            ("func (t tunnel) RuleProviders()", "return RuleProviders()"),
        ):
            start = source.find(receiver)
            end = source.find("\n}", start + 1)
            body = source[start:end] if start >= 0 and end >= 0 else ""
            if package_getter not in body:
                violations.append(
                    Violation(
                        tunnel_snapshots,
                        "Mihomo tunnel receiver snapshot getters must delegate to locked package "
                        f"getters: {receiver}",
                    )
                )
        for package_getter in (
            "func Proxies() map[string]C.Proxy",
            "func Providers() map[string]P.ProxyProvider",
            "func RuleProviders() map[string]P.RuleProvider",
        ):
            start = source.find(package_getter)
            end = source.find("\n}", start + 1)
            body = source[start:end] if start >= 0 and end >= 0 else ""
            if "configMux.RLock()" not in body or "configMux.RUnlock()" not in body:
                violations.append(
                    Violation(
                        tunnel_snapshots,
                        "Mihomo package snapshot getter must hold configMux read lock: "
                        + package_getter,
                    )
                )

    executor = repository / "third_party/mihomo/hub/executor/executor.go"
    if executor.exists():
        source = executor.read_text(encoding="utf-8")
        # Reuse the existing comment/literal mask and brace-balanced body reader.
        # Only actual ApplyConfig statements count, not comments, raw strings or
        # calls in another function. Publication now occurs in the locked hook.
        body = _kotlin_function_body(
            _mask_kotlin_non_code(source, mask_go_raw_strings=True),
            "func ApplyConfig(",
        )
        code = re.sub(r"\s+", "", body or "")
        initialization = code.find("iferr:=initializeProvidersReplacing(")
        suspension = code.find("tunnel.OnSuspend()")
        publication = code.find("tunnel.UpdateProxiesLocked(cfg.Proxies,cfg.Providers)")
        rule_publication = code.find("tunnel.UpdateRulesLocked(cfg.Rules,cfg.SubRules,cfg.RuleProviders)")
        writer_lock = code.find("ruleauthority.ControlWriter.Lock()")
        commit_marker = "geoPublication.CommitWithHooksLocked(resource.PublicationHooks{"
        commit = code.find(commit_marker)
        hooks_end = _kotlin_balanced_end(code, commit + len(commit_marker) - 1, "{", "}") if commit >= 0 else None
        finalize_marker = "Finalize:func(){"
        finalize = code.find(finalize_marker, commit + 1)
        finalize_end = _kotlin_balanced_end(code, finalize + len(finalize_marker) - 1, "{", "}") if finalize >= 0 else None
        writer_unlock = code.find("ruleauthority.ControlWriter.Unlock()")
        publication_calls = re.findall(
            r"\b(?:updateProxies|updateRules|tunnel\.Update(?:Proxies|Rules)(?:Locked)?)\(",
            code,
        )
        if (
            initialization < 0
            or suspension < 0
            or publication < 0
            or rule_publication < 0
            or writer_lock < 0
            or commit < 0
            or finalize < 0
            or finalize_end is None
            or hooks_end is None
            or writer_unlock < 0
            or code.count("tunnel.OnSuspend()") != 1
            or len(publication_calls) != 2
            or not (
                initialization < writer_lock < commit < finalize < suspension
                < publication < rule_publication < finalize_end < hooks_end < writer_unlock
            )
        ):
            violations.append(
                Violation(
                    executor,
                    "provider initialization must complete before Mihomo traffic suspension and "
                    "global engine publication",
                )
            )
        rule_retirement = code.find(
            "closeRetiredProviders(previousRuleProviders,cfg.RuleProviders)",
            publication + 1,
        )
        proxy_retirement = code.find(
            "closeRetiredProviders(previousProxyProviders,cfg.Providers)",
            publication + 1,
        )
        post_publish_error = code.find(
            "returnNewPostPublishError(retirementErr)",
            proxy_retirement + 1,
        )
        if (
            rule_retirement < 0
            or proxy_retirement < 0
            or post_publish_error < 0
            or not (
                publication
                < rule_retirement
                < proxy_retirement
                < post_publish_error
            )
        ):
            violations.append(
                Violation(
                    executor,
                    "published Mihomo providers must retire rule owners before proxy owners and "
                    "surface failures as post-publication errors",
                )
            )
        for marker in (
            "closeProviders(ownedRuleProviders)",
            "closeProviders(ownedProxyProviders)",
            "providersWithoutOwners(proxyProviders, retainedProxyProviders)",
            "providersWithoutOwners(ruleProviders, retainedRuleProviders)",
        ):
            if marker not in source:
                violations.append(
                    Violation(
                        executor,
                        "failed provider preparation must preserve reused owners and retain "
                        + marker,
                    )
                )

    hub = repository / "third_party/mihomo/hub/hub.go"
    if hub.exists():
        source = hub.read_text(encoding="utf-8")
        engine = source.find("engineErr := applyEngineConfig(cfg, true)")
        pre_publish_fence = source.find(
            "engineErr != nil && !executor.IsPostPublishError(engineErr)",
            engine + 1,
        )
        route = source.find("\n\tapplyRouteConfig(cfg)", pre_publish_fence + 1)
        returned_error = source.find("\n\t\treturn engineErr", route + 1)
        if (
            engine < 0
            or pre_publish_fence < 0
            or route < 0
            or returned_error < 0
            or not (engine < pre_publish_fence < route < returned_error)
        ):
            violations.append(
                Violation(
                    hub,
                    "Mihomo route must skip pre-publication failures, apply after post-publication "
                    "retirement failures, and preserve the typed error",
                )
            )

    return violations


def check(repository: Path = REPOSITORY) -> list[Violation]:
    return (
        check_go_layers(repository)
        + check_tunnel_artifact_host_execution_boundary(repository)
        + check_flutter_layers(repository)
        + check_flutter_navigation_authority_boundary(repository)
        + check_host_authority_snapshot_boundary(repository)
        + check_android_host_transition_actor_boundary(repository)
        + check_tunnel_status_diagnostics_boundary(repository)
        + check_diagnostic_export_composition_boundary(repository)
        + check_diagnostic_export_result_owner_boundary(repository)
        + check_runtime_refresh_failure_owner_boundary(repository)
        + check_notice_dismiss_result_owner_boundary(repository)
        + check_home_operation_error_owner_boundary(repository)
        + check_profile_hydration_failure_operation_owner_boundary(repository)
        + check_tunnel_status_poll_result_owner_boundary(repository)
        + check_tunnel_status_sync_result_owner_boundary(repository)
        + check_tunnel_stop_start_exclusion_boundary(repository)
        + check_tunnel_start_timeout_result_owner_boundary(repository)
        + check_android_storage(repository)
        + check_android_host_hydration_boundary(repository)
        + check_retired_runtime_json_boundaries(repository)
        + check_retired_profile_journal_json_boundaries(repository)
        + check_profile_content_staging_boundary(repository)
        + check_profile_content_blob_boundary(repository)
        + check_runtime_history_sqlite_boundary(repository)
        + check_core_state_sqlite_boundary(repository)
        + check_profile_detail_boundary(repository)
        + check_retired_core_utility_json_boundaries(repository)
        + check_flutter_mock_binary_boundary(repository)
        + check_android_tunnel_artifact_boundary(repository)
        + check_retired_android_vpn_runtime_owner(repository)
        + check_retired_android_platform_state(repository)
        + check_typed_path_probe_boundary(repository)
        + check_path_probe_owner_boundary(repository)
        + check_path_probe_intent_serialization_boundary(repository)
        + check_runtime_mutation_workspace_owner_boundary(repository)
        + check_runtime_mutation_operation_owner_boundary(repository)
        + check_runtime_mutation_commit_operation_owner_boundary(repository)
        + check_runtime_apply_operation_owner_boundary(repository)
        + check_runtime_config_snapshot_immutability(repository)
        + check_host_diagnostics_snapshot_immutability(repository)
        + check_host_diagnostics_result_owner_boundary(repository)
        + check_control_plane_value_snapshot_immutability(repository)
        + check_tunnel_status_effect_snapshot_immutability(repository)
        + check_profile_import_preview_snapshot_immutability(repository)
        + check_profile_import_preview_owner_boundary(repository)
        + check_profile_import_action_single_flight_boundary(repository)
        + check_profile_compile_action_result_owner_boundary(repository)
        + check_profile_import_editor_owner_boundary(repository)
        + check_profile_summary_interaction_owner_boundary(repository)
        + check_profile_discard_owner_boundary(repository)
        + check_profile_save_editor_owner_boundary(repository)
        + check_profile_selection_editor_owner_boundary(repository)
        + check_profile_hydration_editor_owner_boundary(repository)
        + check_profile_summary_mutation_editor_owner_boundary(repository)
        + check_runtime_rule_interaction_owner_boundary(repository)
        + check_tunnel_start_workspace_owner_boundary(repository)
        + check_tunnel_start_permission_operation_owner_boundary(repository)
        + check_tunnel_start_presentation_owner_boundary(repository)
        + check_notification_permission_result_owner_boundary(repository)
        + check_platform_settings_result_owner_boundary(repository)
        + check_imported_rules_toggle_intent_serialization_boundary(repository)
        + check_imported_rules_toggle_operation_owner_boundary(repository)
        + check_tunnel_recovery_confirmation_owner_boundary(repository)
        + check_profile_workspace_snapshot_boundary(repository)
        + check_android_preflight_selected_device_boundary(repository)
        + check_compiled_preview_owner_boundary(repository)
        + check_diagnostic_profile_detail_owner_boundary(repository)
        + check_startup_self_test_owner_boundary(repository)
        + check_diagnostic_report_context_boundary(repository)
        + check_typed_activity_request_boundary(repository)
        + check_android_activity_async_owners(repository)
        + check_android_vpn_service_ingress(repository)
        + check_android_durable_recovery_takeover(repository)
        + check_android_durable_recovery_deadline_watchdog(repository)
        + check_android_durable_authority_recovery_owner(repository)
        + check_android_process_async_permission_rescan_owner(repository)
        + check_android_vpn_service_capability_ownership(repository)
        + check_android_tunnel_transition_owner(repository)
        + check_android_runtime_monitor_connection_owner(repository)
        + check_android_uint64_graph_generation_boundary(repository)
        + check_android_vpn_notification_stop_owner(repository)
        + check_android_vpn_notification_owner(repository)
        + check_android_mihomo_runtime_safety(repository)
    )


def main() -> int:
    violations = check()
    if violations:
        print("architecture_boundary_status=failed", file=sys.stderr)
        for violation in violations:
            print(violation.render(REPOSITORY), file=sys.stderr)
        return 1
    print("architecture_boundary_status=passed")
    print(f"go_layer_rules={len(GO_LAYER_IMPORTS)}")
    print("flutter_navigation_authority_boundary=protected")
    print("tunnel_artifact_host_execution_boundary=protected")
    print("android_host_transition_actor_boundary=protected")
    print("diagnostic_export_composition_boundary=protected")
    print("diagnostic_export_result_owner_boundary=protected")
    print("runtime_refresh_failure_owner_boundary=protected")
    print("notice_dismiss_result_owner_boundary=protected")
    print("home_operation_error_owner_boundary=protected")
    print("profile_hydration_failure_operation_owner_boundary=protected")
    print("tunnel_status_poll_result_owner_boundary=protected")
    print("tunnel_status_sync_result_owner_boundary=protected")
    print("tunnel_stop_start_exclusion_boundary=protected")
    print("tunnel_start_timeout_result_owner_boundary=protected")
    print("path_probe_owner_boundary=protected")
    print("path_probe_intent_serialization_boundary=protected")
    print("runtime_mutation_workspace_owner_boundary=protected")
    print("runtime_mutation_operation_owner_boundary=protected")
    print("runtime_mutation_commit_operation_owner_boundary=protected")
    print("runtime_apply_operation_owner_boundary=protected")
    print("runtime_config_snapshot_immutability=protected")
    print("host_diagnostics_snapshot_immutability=protected")
    print("host_diagnostics_result_owner_boundary=protected")
    print("control_plane_value_snapshot_immutability=protected")
    print("tunnel_status_effect_snapshot_immutability=protected")
    print("profile_import_preview_snapshot_immutability=protected")
    print("profile_import_preview_owner_boundary=protected")
    print("profile_import_action_single_flight_boundary=protected")
    print("profile_compile_action_result_owner_boundary=protected")
    print("profile_import_editor_owner_boundary=protected")
    print("profile_summary_interaction_owner_boundary=protected")
    print("profile_discard_owner_boundary=protected")
    print("profile_save_editor_owner_boundary=protected")
    print("profile_selection_editor_owner_boundary=protected")
    print("profile_hydration_editor_owner_boundary=protected")
    print("profile_summary_mutation_editor_owner_boundary=protected")
    print("runtime_rule_interaction_owner_boundary=protected")
    print("tunnel_start_workspace_owner_boundary=protected")
    print("tunnel_start_permission_operation_owner_boundary=protected")
    print("tunnel_start_presentation_owner_boundary=protected")
    print("notification_permission_result_owner_boundary=protected")
    print("platform_settings_result_owner_boundary=protected")
    print("imported_rules_toggle_intent_serialization_boundary=protected")
    print("imported_rules_toggle_operation_owner_boundary=protected")
    print("tunnel_recovery_confirmation_owner_boundary=protected")
    print("profile_workspace_snapshot_boundary=protected")
    print("android_preflight_selected_device_boundary=protected")
    print("compiled_preview_owner_boundary=protected")
    print("diagnostic_profile_detail_owner_boundary=protected")
    print("startup_self_test_owner_boundary=protected")
    print("diagnostic_report_context_boundary=protected")
    print(f"flutter_platform_channel_files={len(FLUTTER_SERVICES_ALLOWED_FILES)}")
    print(f"android_sensitive_storage_files={len(ANDROID_SENSITIVE_STORAGE_FILES)}")
    print(f"retired_runtime_json_methods={len(RETIRED_RUNTIME_JSON_KOTLIN_METHODS)}")
    print(
        "retired_runtime_host_json_methods="
        f"{len(RETIRED_RUNTIME_HOST_JSON_KOTLIN_METHODS)}"
    )
    print(
        "retired_profile_journal_json_go_symbols="
        f"{sum(len(symbols) for symbols in RETIRED_PROFILE_JOURNAL_JSON_GO_SYMBOLS.values())}"
    )
    print("profile_content_staging_boundary=protected")
    print("profile_content_blob_boundary=protected")
    print("runtime_history_sqlite_boundary=protected")
    print("core_state_sqlite_boundary=protected")
    print("profile_detail_boundary=protected")
    print(
        "retired_core_utility_json_go_symbols="
        f"{sum(len(symbols) for symbols in RETIRED_CORE_UTILITY_JSON_GO_SYMBOLS.values())}"
    )
    print(
        "retired_core_utility_json_android_methods="
        f"{len(RETIRED_CORE_UTILITY_JSON_KOTLIN_METHODS)}"
    )
    print(f"retired_direct_runtime_methods={len(RETIRED_DIRECT_RUNTIME_SERVICE_METHODS)}")
    print(f"retired_runtime_model_dtos={len(RETIRED_RUNTIME_MODEL_DTOS)}")
    print(f"android_forbidden_tunnel_symbols={len(ANDROID_FORBIDDEN_TUNNEL_SYMBOLS)}")
    print(
        "retired_android_vpn_runtime_owner_patterns="
        f"{len(RETIRED_ANDROID_VPN_RUNTIME_OWNER_PATTERNS)}"
    )
    print(f"retired_android_platform_state_symbols={len(RETIRED_ANDROID_PLATFORM_STATE_SYMBOLS)}")
    print(
        "retired_pre_sqlite_import_guards="
        f"{len(RETIRED_PRE_SQLITE_IMPORT_FILES) + len(RETIRED_PRE_SQLITE_IMPORT_PATTERNS)}"
    )
    print(
        "android_vpn_service_ingress_protected_markers="
        f"{len(ANDROID_VPN_SERVICE_INGRESS_PROTECTED_MARKERS)}"
    )
    print("android_vpn_service_capability_ownership=protected")
    print("android_durable_recovery_takeover=protected")
    print("android_durable_authority_recovery_owner=protected")
    print("android_process_outbox_execution_owner=protected")
    print("android_process_async_permission_rescan_owner=protected")
    print("android_vpn_notification_stop_owner=protected")
    print("android_vpn_notification_owner=protected")
    print("android_activity_async_owners=protected")
    print("android_uint64_graph_generation_boundary=protected")
    print(
        "retired_android_legacy_lifecycle_methods="
        f"{len(RETIRED_ANDROID_LEGACY_LIFECYCLE_METHODS)}"
    )
    print(
        "retired_path_probe_legacy_guards="
        f"{1 + sum(len(tokens) for tokens in PATH_PROBE_ANDROID_LEGACY_TOKENS.values()) + 3}"
    )
    print(
        "retired_activity_request_legacy_guards="
        f"{sum(len(tokens) for tokens in ACTIVITY_REQUEST_LEGACY_TOKENS.values()) + 7}"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
