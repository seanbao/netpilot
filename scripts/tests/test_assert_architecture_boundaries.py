import json
from pathlib import Path
import tempfile
import re
import unittest

from scripts.assert_architecture_boundaries import (
    check,
    check_android_activity_async_owners,
    check_android_host_hydration_boundary,
    check_android_storage,
    check_android_tunnel_artifact_boundary,
    check_android_durable_recovery_takeover,
    check_android_durable_recovery_deadline_watchdog,
    check_android_durable_authority_recovery_owner,
    check_android_process_async_permission_rescan_owner,
    check_android_preflight_selected_device_boundary,
    check_android_vpn_service_capability_ownership,
    check_android_vpn_service_ingress,
    check_android_runtime_monitor_connection_owner,
    check_android_uint64_graph_generation_boundary,
    check_android_mihomo_runtime_safety,
    check_android_tunnel_transition_owner,
    check_android_vpn_notification_stop_owner,
    check_android_vpn_notification_owner,
    check_compiled_preview_owner_boundary,
    check_control_plane_value_snapshot_immutability,
    check_diagnostic_profile_detail_owner_boundary,
    check_diagnostic_report_context_boundary,
    check_flutter_layers,
    check_flutter_navigation_authority_boundary,
    check_flutter_mock_binary_boundary,
    check_go_layers,
    check_host_authority_snapshot_boundary,
    check_host_diagnostics_result_owner_boundary,
    check_host_diagnostics_snapshot_immutability,
    check_home_operation_error_owner_boundary,
    check_imported_rules_toggle_intent_serialization_boundary,
    check_imported_rules_toggle_operation_owner_boundary,
    check_notification_permission_result_owner_boundary,
    check_notice_dismiss_result_owner_boundary,
    check_platform_settings_result_owner_boundary,
    check_android_host_transition_actor_boundary,
    check_path_probe_intent_serialization_boundary,
    check_path_probe_owner_boundary,
    check_profile_compile_action_result_owner_boundary,
    check_profile_import_action_single_flight_boundary,
    check_profile_import_preview_owner_boundary,
    check_profile_import_editor_owner_boundary,
    check_profile_import_preview_snapshot_immutability,
    check_profile_discard_owner_boundary,
    check_profile_hydration_failure_operation_owner_boundary,
    check_profile_hydration_editor_owner_boundary,
    check_profile_save_editor_owner_boundary,
    check_profile_selection_editor_owner_boundary,
    check_profile_summary_mutation_editor_owner_boundary,
    check_profile_summary_interaction_owner_boundary,
    check_profile_workspace_snapshot_boundary,
    check_runtime_rule_interaction_owner_boundary,
    check_runtime_apply_operation_owner_boundary,
    check_runtime_mutation_commit_operation_owner_boundary,
    check_runtime_mutation_operation_owner_boundary,
    check_runtime_refresh_failure_owner_boundary,
    check_runtime_mutation_workspace_owner_boundary,
    check_runtime_config_snapshot_immutability,
    check_startup_self_test_owner_boundary,
    check_profile_content_staging_boundary,
    check_profile_content_blob_boundary,
    check_profile_detail_boundary,
    check_core_state_sqlite_boundary,
    check_diagnostic_export_composition_boundary,
    check_diagnostic_export_result_owner_boundary,
    check_runtime_history_sqlite_boundary,
    check_retired_profile_journal_json_boundaries,
    check_retired_core_utility_json_boundaries,
    check_retired_runtime_json_boundaries,
    check_retired_android_platform_state,
    check_retired_android_vpn_runtime_owner,
    check_typed_activity_request_boundary,
    check_typed_path_probe_boundary,
    check_tunnel_artifact_host_execution_boundary,
    check_tunnel_recovery_confirmation_owner_boundary,
    check_tunnel_start_permission_operation_owner_boundary,
    check_tunnel_start_presentation_owner_boundary,
    check_tunnel_start_workspace_owner_boundary,
    check_tunnel_status_poll_result_owner_boundary,
    check_tunnel_status_sync_result_owner_boundary,
    check_tunnel_stop_start_exclusion_boundary,
    check_tunnel_start_timeout_result_owner_boundary,
    check_tunnel_status_effect_snapshot_immutability,
    check_tunnel_status_diagnostics_boundary,
)


class ArchitectureBoundaryTest(unittest.TestCase):
    @staticmethod
    def _copy_host_transition_actor_sources(repository: Path) -> Path:
        source_root = Path(__file__).resolve().parents[2] / "ui/flutter/android/app/src/main/kotlin/app/netpilot/android"
        target_root = repository / "ui/flutter/android/app/src/main/kotlin/app/netpilot/android"
        target_root.mkdir(parents=True)
        for name in (
            "AndroidPlatformStateRepository.kt", "AndroidControlV1PlatformHostMutationOperations.kt",
            "AndroidPlatformOutboxClaimCoordinator.kt", "AndroidPlatformOutboxPump.kt",
            "AndroidPlatformStartPrepareOutboxWorker.kt", "AndroidPlatformReloadPrepareOutboxWorker.kt",
            "AndroidReservedStopPromoter.kt", "AndroidPlatformVpnPermissionResultSettlementWorker.kt",
            "AndroidPlatformPublishNotificationOutboxWorker.kt", "AndroidPlatformDurableOutboxReconciler.kt",
            "AndroidPlatformDurableOutboxAuthoritativeAdapters.kt", "AndroidPlatformNativeOutboxWorker.kt",
            "AndroidCoreRuntimeCommitStager.kt", "AndroidCoreRuntimeSnapshotReconcile.kt",
            "AndroidDecisionCacheExpiryCoordinator.kt", "AndroidPlatformStateProcessRuntime.kt",
            "AndroidPlatformIdleNativeRuntimeRecovery.kt",
        ):
            (target_root / name).write_text((source_root / name).read_text(encoding="utf-8"), encoding="utf-8")
        return target_root / "AndroidPlatformNativeOutboxWorker.kt"

    @staticmethod
    def _copy_flutter_navigation_sources(repository: Path) -> dict[str, Path]:
        source_repository = Path(__file__).resolve().parents[2]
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
        copied: dict[str, Path] = {}
        for name, relative in relative_paths.items():
            source = source_repository / relative
            target = repository / relative
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_text(source.read_text(encoding="utf-8"), encoding="utf-8")
            copied[name] = target
        return copied

    @staticmethod
    def _write_main_activity_composition_markers(android_directory: Path) -> None:
        (android_directory / "AndroidMainActivityComposition.kt").write_text(
            "AndroidControlV1DeferredProductionBindings {\n"
            "AndroidNetpilotPlatformStateProcessRuntime.acquire\n"
            "platformState = platformState\n"
            "activityDiagnosticsOwner = lazy\n"
            "diagnosticsExecutor.execute\n"
            "AndroidCoreRuntimeCommitStager(\n"
            "adaptiveRoutingEffectRouter.route(commit)\n",
            encoding="utf-8",
        )

    @staticmethod
    def _write_profile_content_staging_markers(
        repository: Path,
    ) -> dict[str, Path]:
        contract = repository / "contracts/netpilot/v1"
        contract.mkdir(parents=True, exist_ok=True)
        common = contract / "common.proto"
        common.write_text(
            "enum Operation { OPERATION_PUT_PROFILE_CONTENT = 125; }\n",
            encoding="utf-8",
        )
        control = contract / "control.proto"
        control.write_text(
            "message ExecuteRequest {\n"
            "  PutProfileContentRequest put_profile_content = 125;\n"
            "}\n"
            "message ExecuteResponse {\n"
            "  PutProfileContentResponse put_profile_content = 125;\n"
            "}\n"
            "message RequestEnvelope {\n"
            "  ProfileContentLease profile_content_lease = 7;\n"
            "}\n",
            encoding="utf-8",
        )
        read_models = contract / "read_models.proto"
        read_models.write_text(
            "message ProfileContentDescriptor {\n"
            "  optional uint64 content_size_bytes = 1;\n"
            "  optional string content_sha256 = 2;\n"
            "}\n"
            "message ProfileContentLease {\n"
            "  optional string opaque_token = 1;\n"
            "  ProfileContentDescriptor descriptor = 2;\n"
            "}\n"
            "message ImportProfileRequest {\n"
            "  string source_name = 1;\n"
            "  reserved 2;\n"
            '  reserved "content";\n'
            "  ProfileContentDescriptor content_descriptor = 3;\n"
            "}\n"
            "message SaveProfileRequest {\n"
            "  string source_name = 1;\n"
            "  reserved 2;\n"
            '  reserved "content";\n'
            "  optional string profile_id = 3;\n"
            "  ProfileContentDescriptor content_descriptor = 4;\n"
            "}\n"
            "message PutProfileContentRequest {\n"
            "  oneof action {\n"
            "    BeginPutProfileContentRequest begin = 1;\n"
            "    AppendPutProfileContentRequest append = 2;\n"
            "    QueryPutProfileContentRequest query = 3;\n"
            "    FinalizePutProfileContentRequest finalize = 4;\n"
            "    ReleasePutProfileContentRequest release = 5;\n"
            "  }\n"
            "}\n"
            "message PickedProfileFile {\n"
            "  optional string source_name = 1;\n"
            "  reserved 2, 3, 4;\n"
            '  reserved "content", "content_size_bytes", "content_sha256";\n'
            "  ProfileContentLease content_lease = 5;\n"
            "}\n",
            encoding="utf-8",
        )

        checker = repository / "scripts/check_bridge_contract.py"
        checker.parent.mkdir(parents=True, exist_ok=True)
        checker.write_text(
            "MAX_PROFILE_CONTENT_BYTES = 1024 * 1024\n"
            "MAX_PROFILE_CONTENT_CHUNK_BYTES = 48 * 1024\n"
            "def _validate_profile_content_descriptor(): pass\n"
            "def _validate_profile_content_lease(): pass\n"
            "def _validate_put_profile_content_request(): pass\n"
            "# must not carry raw content\n"
            "def validate_profile_content_fixture_family(): pass\n",
            encoding="utf-8",
        )

        descriptor = {
            "contentSizeBytes": "1048576",
            "contentSha256": "sha256:" + "1" * 64,
        }
        lease = {
            "opaqueToken": "lease-1",
            "descriptor": descriptor,
            "createdUnixMs": "1000",
            "expiresUnixMs": "2000",
        }
        testdata = contract / "testdata"
        import_path = testdata / "import_profile/minimal.request.json"
        save_path = testdata / "save_profile/minimal.request.json"
        pick_path = testdata / "pick_profile_file/query-completed.response.json"
        for path in (import_path, save_path, pick_path):
            path.parent.mkdir(parents=True, exist_ok=True)
        import_path.write_text(
            json.dumps(
                {
                    "profileContentLease": lease,
                    "execute": {
                        "importProfile": {
                            "sourceName": "profile.yaml",
                            "contentDescriptor": descriptor,
                        }
                    },
                }
            ),
            encoding="utf-8",
        )
        save_path.write_text(
            json.dumps(
                {
                    "profileContentLease": lease,
                    "execute": {
                        "saveProfile": {
                            "sourceName": "profile.yaml",
                            "contentDescriptor": descriptor,
                        }
                    },
                }
            ),
            encoding="utf-8",
        )
        pick_path.write_text(
            json.dumps(
                {
                    "execute": {
                        "pickProfileFile": {
                            "completed": {
                                "sourceName": "profile.yaml",
                                "contentLease": lease,
                            }
                        }
                    }
                }
            ),
            encoding="utf-8",
        )
        put = testdata / "put_profile_content"
        put.mkdir(parents=True, exist_ok=True)
        for action in ("begin", "finalize"):
            (put / f"{action}.request.json").write_text(
                json.dumps(
                    {
                        "execute": {
                            "putProfileContent": {
                                action: {"lease": lease},
                            }
                        }
                    }
                ),
                encoding="utf-8",
            )
            (put / f"{action}.response.json").write_text("{}", encoding="utf-8")
        return {
            "read_models": read_models,
            "checker": checker,
            "import_fixture": import_path,
            "put_begin": put / "begin.request.json",
        }

    @staticmethod
    def _write_vpn_service_capability_ownership_markers(repository: Path) -> tuple[Path, Path]:
        android_directory = (
            repository / "ui/flutter/android/app/src/main/kotlin/app/netpilot/android"
        )
        android_directory.mkdir(parents=True, exist_ok=True)
        service = android_directory / "NetpilotVpnService.kt"
        service.write_text(
            "internal class AndroidVpnServiceExactCancellationGenerationOwner(\n"
            "  private val nativeWorker: Worker,\n"
            ") {\n"
            "  private var generation: Long? = null\n"
            "  fun establish(reason: String) = synchronized(this) {\n"
            "    generation ?: nativeWorker.cancelOutstandingOperations(reason).also { generation = it }\n"
            "  }\n"
            "}\n"
            "internal fun completeDurablePhysicalAbandonBarrier() {\n"
            "  resourcesReleased()\n"
            "  nativeWorker.completeCancellation(generation)\n"
            "}\n"
            "class NetpilotVpnService {\n"
            "  private val instanceComposition =\n"
            "    AndroidVpnServiceInstanceCompositionHandle<Binding, Lease, Capability>()\n"
            "  instanceComposition.clearPresentation()\n"
            "  instanceComposition.presentationFor(capability)\n"
            "  private fun bindDurableServiceCapability() {\n"
            "    instanceComposition.bindCapability(composition)\n"
            "  }\n"
            "  private fun requireDurableCapability() {}\n"
            "  private val processCleanupInstance =\n"
            "    AndroidNetpilotVpnServiceCleanupProcessOwner.nextServiceInstance()\n"
            "  private val durableCancellationOwner =\n"
            "    AndroidVpnServiceExactCancellationGenerationOwner(nativeWorker)\n"
            "  private val durableLifecycle = AndroidVpnServiceDurableLifecycleCoordinator(\n"
            "    cleanupOwner = AndroidNetpilotVpnServiceCleanupProcessOwner,\n"
            "    cleanupKey = {\n"
            "      val processEpoch = processCleanupInstance.processEpoch\n"
            "      AndroidVpnServiceCleanupKey.DurableRetirement(\n"
            "        processEpoch = processEpoch,\n"
            "      )\n"
            "    },\n"
            "    confirmOwnerFreeCheckpoint = durableRetirementCompletion::attemptCheckpointIfReady,\n"
            "    phaseFailureRequiresProcessRestart = { phase, failure ->\n"
            "      durablePhysicalAbandonFailureRequiresProcessRestart(worker.state())\n"
            "    },\n"
            "    reportFailure = { message, failure -> recordEvent(message) },\n"
            "  )\n"
            "  private val frameworkHostOwner = Any()\n"
            "  private fun newDurableCommandExecutor() = ThreadPoolExecutor(\n"
            "    1, 1, 0L, NANOSECONDS,\n"
            "    ArrayBlockingQueue<Runnable>(DURABLE_COMMAND_TASK_QUEUE_CAPACITY),\n"
            "    threadFactory,\n"
            "    ThreadPoolExecutor.AbortPolicy(),\n"
            "  )\n"
            "  private fun handleDurableDispatchOnActor() {\n"
            "    val operationLease = acquireOperationLease()\n"
            "    try {\n"
            "      executor.execute {\n"
            "        if (!operationLease.tryStart()) return@execute\n"
            "        try { executeTicket() } finally { operationLease.close() }\n"
            "      }\n"
            "    } catch (failure: Throwable) {\n"
            "      operationLease.cancelBeforeStart()\n"
            "    }\n"
            "  }\n"
            "  private fun durableNativeRuntimeEvidence() {\n"
            "    processController.mayFinalize(this, capability.ownerLease.generation)\n"
            "  }\n"
            "  private fun executeDurableNativeTicket() {\n"
            "    if (activeService !== this) durableStartIdFence.finalizeIfLatest(startId) {}\n"
            "    durableLifecycle.runIfActive { publishResult() }\n"
            "  }\n"
            "  private fun retireDurableRuntime(reason: String) {\n"
            "    durableCancellationOwner.establish(reason)\n"
            "    durableLifecycle.retire(reason)\n"
            "  }\n"
            "  private fun recordSupersededLedger() {\n"
            "    durableRetirementCompletion.recordLedgerSuperseded()\n"
            "  }\n"
            "  private fun handleDurableServiceStartOnActor() {\n"
            "    val ownerLease = instanceComposition.ownerLeaseOrNull() ?: run { return }\n"
            "    notificationStartCoordinator.admitServiceStart(activeService === this)\n"
            "  }\n"
            "  private fun acknowledgeForeground() {\n"
            "    durableAdmission.withOpen {\n"
            "      durableLogicalCleanup.startForegroundAndMark { true }\n"
            "    }\n"
            "  }\n"
            "  private fun scheduleUnadmittedForegroundCleanup(reason: String) {\n"
            "    unadmittedForegroundCleanup.schedule(reason)\n"
            "    recordEvent(message)\n"
            "  }\n"
            "  private fun stopRejectedServiceStart() {\n"
            "    scheduleUnadmittedForegroundCleanup(reason)\n"
            "  }\n"
            "  private fun replaceOwner() {\n"
            "    val replacement = processController.replaceService(\n"
            "      service = this,\n"
            "      revokePrevious = { previous ->\n"
            "        fenceVpnServiceOwnerReplacementWithRestartGuard(\n"
            "          revokePrevious = previous::fenceDurableOwnershipForReplacement,\n"
            "        )\n"
            "      },\n"
            "      prepareOwnerLease = instanceComposition::installOwnerLease,\n"
            "    )\n"
            "    replacement.cleanupRetired { Unit }\n"
            "  }\n"
            "  private fun fenceDurableOwnershipForReplacement() {\n"
            "    durableAdmission.close()\n"
            "    invalidateDurableRecoverySession()\n"
            "    retireFrameworkNotificationReplay()\n"
            "    durableCancellationOwner.establish(DURABLE_REPLACEMENT_RETIREMENT_REASON)\n"
            "  }\n"
            "}\n",
            encoding="utf-8",
        )
        (android_directory / "AndroidVpnServiceInstanceCompositionHandle.kt").write_text(
            "class AndroidVpnServiceInstanceCompositionHandle<BindingT, LeaseT, CapabilityT> {\n"
            "  fun installOwnerLease(lease: LeaseT) {}\n"
            "  fun bindCapability() {\n"
            "    capability === expected\n"
            "    disposeRejectedCapability(candidate)\n"
            "  }\n"
            "  fun updateLanguageTag(expected: CapabilityT, value: String) {}\n"
            "  fun markForegroundReady(expected: CapabilityT) {}\n"
            "  fun clearPresentation() {}\n"
            "  fun presentationFor() {}\n"
            "}\n",
            encoding="utf-8",
        )
        (android_directory / "AndroidVpnServiceCleanupProcessOwner.kt").write_text(
            "internal object AndroidNetpilotVpnServiceCleanupProcessOwner {\n"
            "  val epoch = AndroidNetpilotNativeRuntimeProcessIdentity.epoch()\n"
            "  val execution = AndroidVpnServiceCleanupBoundedExecutionPort()\n"
            "  val deadlines = AndroidVpnServiceCleanupBoundedDeadlinePort()\n"
            "  val reservation = reservedDurableCapacity = DURABLE_RETIREMENT_RESERVATION\n"
            "  fun admit() {\n"
            "    AndroidVpnServiceCleanupKey.ProvisionalForeground(\n"
            "      processEpoch = epoch,\n"
            "      serviceInstanceID = serviceInstance.serviceInstanceID,\n"
            "      foregroundGeneration = generation,\n"
            "    )\n"
            "    AndroidVpnServiceCleanupKey.DurableRetirement(processEpoch = epoch)\n"
            "  }\n"
            "  override fun admitDurable() = Unit\n"
            "  override fun signal() = Unit\n"
            "}\n",
            encoding="utf-8",
        )
        lifecycle = android_directory / "AndroidVpnServiceDurableLifecycleCoordinator.kt"
        lifecycle.write_text(
            "internal enum class AndroidVpnServicePhysicalAbandonState {\n"
            "  Pending,\n"
            "  Accepted,\n"
            "  Running,\n"
            "  Succeeded,\n"
            "  Failed,\n"
            "}\n"
            "internal class AndroidVpnServiceDurableOperationLease {\n"
            "  fun tryStart(): Boolean = true\n"
            "  fun cancelBeforeStart(): Boolean = true\n"
            "}\n"
            "internal class AndroidVpnServiceDurableLifecycleCoordinator(\n"
            "  private val cleanupOwner: AndroidVpnServiceCleanupProcessOwnerPort,\n"
            ") {\n"
            "  private fun admit() {\n"
            "    cleanupOwner.admitDurable(\n"
            "      executeAttempt = {\n"
            "        AndroidVpnServiceCleanupAttemptResult.AwaitSignal(\n"
            "          AndroidVpnServiceCleanupSignal.OperationLeasesQuiescent,\n"
            "        )\n"
            "        AndroidVpnServiceCleanupAttemptResult.RetryAfter(0, detail)\n"
            "        AndroidVpnServiceCleanupAttemptResult.FailedPermanent(detail)\n"
            "        AndroidVpnServiceCleanupAttemptResult.Completed\n"
            "      },\n"
            "    )\n"
            "  }\n"
            "  private fun releaseOperationLease() {\n"
            "    val signalTicket = lock.withLock { ticket }\n"
            "    signalOperationQuiescence(signalTicket)\n"
            "  }\n"
            "  private fun nextPhase() = when (phase) {\n"
            "    AndroidVpnServiceDurableRetirementPhase.PhysicalAbandon ->\n"
            "      AndroidVpnServiceDurableRetirementPhase.ConfirmOwnerFreeCheckpoint\n"
            "  }\n"
            "  private fun signalOperationQuiescence(signalTicket: Ticket) {\n"
            "    cleanupOwner.signal(signalTicket, signal)\n"
            "  }\n"
            "}\n",
            encoding="utf-8",
        )
        return service, lifecycle

    @staticmethod
    def _write_durable_recovery_takeover_markers(
        repository: Path,
    ) -> tuple[Path, Path, Path, Path]:
        android = repository / "ui/flutter/android/app/src/main/kotlin/app/netpilot/android"
        android.mkdir(parents=True, exist_ok=True)
        wake = android / "AndroidPlatformDurableRecoveryWake.kt"
        wake.write_text(
            "class AndroidPlatformDurableRecoveryWakeWorker {\n"
            "  fun doWork() {\n"
            "    AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()\n"
            "    val client = AndroidDurableRecoveryForegroundTakeoverClient(\n"
            "    AndroidPlatformNativeServiceIntentCodec.createRecovery(context, request.generation)\n"
            "    applicationContext.startForegroundService(intent)\n"
            "    val session = client.launchAndAwaitAcknowledgementSession()\n"
            "    client.awaitRecoveryPass(session, timeoutNanos)\n"
            "    AndroidDurableRecoveryForegroundPassOutcome.Completed\n"
            "    resultAfterRecoveryPass(target)\n"
            "  }\n"
            "  private fun resultAfterRecoveryPass(target: Target) {\n"
            "    val composition = AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()\n"
            "      ?: return retryOrFail(\"live composition unavailable\")\n"
            "    val obligations = composition.repository.snapshotAuthority()\n"
            "      .durableRecoveryObligations()\n"
            "    AndroidPlatformDurableRecoveryWakePostPassPolicy.decide(target, obligations)\n"
            "    AndroidPlatformDurableRecoveryWakePostPassDecision.Converged\n"
            "    AndroidPlatformDurableRecoveryWakePostPassDecision.Retry\n"
            "    AndroidPlatformDurableRecoveryWakePostPassDecision.InvalidTarget\n"
            "  }\n"
            "  private fun reconcileDecisionCacheExpiry() {}\n"
            "}\n"
            "fun postPassPolicy() {\n"
            "  when (AndroidPlatformDurableRecoveryWakePolicy.decide(target, obligations)) {}\n"
            "}\n"
            "fun exactWakePolicy() {\n"
            "  val obligation = obligations.singleOrNull { it.effectID == target.effectID }\n"
            "    ?: return AndroidPlatformDurableRecoveryWakeDecision.Converged\n"
            "  if (obligation.state.terminal) {\n"
            "    AndroidPlatformDurableRecoveryWakeDecision.Converged\n"
            "  }\n"
            "}\n"
            "sdkInt >= Build.VERSION_CODES.S\n"
            "OneTimePurpose.ExactEffect\n"
            "request.initialDelayMs == 0L\n"
            "builder.setExpedited(OutOfQuotaPolicy.RUN_AS_NON_EXPEDITED_WORK_REQUEST)\n"
            "ownerFreeWakeConfirmed\n"
            "synchronized(ownerFreeWakeLock)\n",
            encoding="utf-8",
        )
        takeover = android / "AndroidDurableRecoveryForegroundTakeoverCoordinator.kt"
        takeover.write_text(
            "sealed interface AndroidDurableRecoveryForegroundTakeoverAcknowledgement {\n"
            "  data class Covered(val generation: Long) : "
            "AndroidDurableRecoveryForegroundTakeoverAcknowledgement\n"
            "  data class Unknown(val generation: Long) : "
            "AndroidDurableRecoveryForegroundTakeoverAcknowledgement\n"
            "}\n"
            "fun registerRequest() {}\n"
            "fun acknowledgeRecoveryTakeoverEstablished(\n"
            "  requestGeneration: Long,\n"
            ") {\n"
            "  if (requestGeneration > acknowledgedThroughGeneration) {\n"
            "    AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Unknown(requestGeneration)\n"
            "  } else {\n"
            "    AndroidDurableRecoveryForegroundTakeoverAcknowledgement.Covered(requestGeneration)\n"
            "  }\n"
            "}\n"
            "fun launch() { launcher.launch(request) }\n"
            "fun await() {\n"
            "  awaitAcknowledgement(request, timeoutNanos)\n"
            "  acknowledgementAdvanced.awaitNanos(remainingNanos)\n"
            "  Thread.currentThread().interrupt()\n"
            "}\n"
            "fun awaitRecoveryPass(request: Request, timeoutNanos: Long) {\n"
            "  recoveryPassAdvanced.awaitNanos(remainingNanos)\n"
            "  AndroidDurableRecoveryForegroundPassOutcome.Completed\n"
            "  AndroidDurableRecoveryForegroundPassOutcome.FailedOutcomeUnknown\n"
            "}\n",
            encoding="utf-8",
        )
        start_owner = android / "AndroidVpnServiceDurableRecoveryStartOwner.kt"
        start_owner.write_text(
            "class AndroidVpnServiceDurableRecoveryStartOwner {\n"
            "  fun admitOrJoin(\n"
            "    startId: Int,\n"
            "    takeoverRequestGeneration: Long?,\n"
            "  ) {\n"
            "    generationFence.isCurrent(session.serviceStartGeneration)\n"
            "    AndroidVpnServiceDurableRecoveryStartAdmission.Joined(active)\n"
            "  }\n"
            "  fun reserveInitialActor(session: Session) {}\n"
            "  fun beginActor(token: Token) {}\n"
            "  fun acknowledgeJoined(session: Session) {}\n"
            "  fun deferToHandler(lease: Lease) {}\n"
            "  fun promoteHandler(token: Token) {}\n"
            "  fun settleRunning(lease: Lease) {}\n"
            "  fun snapshot(session: Session) {}\n"
            "  fun supersedeForDispatch() {}\n"
            "  fun acknowledgePending() {\n"
            "    pendingTakeoverRequests.maxOrNull()\n"
            "    pendingTakeoverRequests.removeAll { true }\n"
            "    AndroidVpnServiceDurableRecoveryTakeoverAcknowledgement.Pending\n"
            "  }\n"
            "}\n",
            encoding="utf-8",
        )
        service = android / "NetpilotVpnService.kt"
        service.write_text(
            "override fun onStartCommand() { enqueueDurableServiceStart(command) }\n"
            "internal fun guardDurableRecoveryRunningLease() {}\n"
            "private fun handleDurableRecoveryOnActor() {\n"
            "  durableRecoveryStartOwner.snapshot(startSession)\n"
            "  acquireDurableServiceComposition(startId)\n"
            "  reserveInitialActor(startSession)\n"
            "  dispatchDurableRecoveryPreAttachTick(attempt, actorToken)\n"
            "}\n"
            "private fun runDurableRecoveryPreAttachTickOnActor() {\n"
            "  durableRecoveryStartOwner.beginActor(actorToken)\n"
            "  guardDurableRecoveryActorContinuation(\n"
            "    acknowledgeRecoveryTakeoverEstablished(requestGeneration)\n"
            "    isCurrentDurableRecoveryRunning(attempt, runningLease)\n"
            "  )\n"
            "}\n"
            "private fun completeDurableRecoveryOnActor() {\n"
            "  durableRecoveryStartOwner.continueRunning(runningLease)\n"
            "  guardDurableRecoveryActorContinuation(\n"
            "    runningLease = standbyLease\n"
            "    recordEvent(\"standby\")\n"
            "  )\n"
            "}\n"
            "private fun runDurableRecoveryStandbyOnActor() {\n"
            "  durableRecoveryStartOwner.beginActor(actorToken)\n"
            "  guardDurableRecoveryActorContinuation(\n"
            "    evaluateDurableRecoveryStandbyFailClosed()\n"
            "  )\n"
            "}\n"
            "private fun failDurableRecoveryAttempt() {\n"
            "  durableRecoveryStartOwner.settleRunning(runningLease)\n"
            "  activeDurableRecoveryAttempt.compareAndSet(attempt, null)\n"
            "  failDurableIntent(startId, message, failure)\n"
            "}\n"
            "private fun joinDurableRecoveryOnActor() {\n"
            "  durableRecoveryStartOwner.acknowledgeJoined(startSession)\n"
            "  acknowledgeRecoveryTakeoverEstablished(requestGeneration)\n"
            "}\n"
            "private fun stopDurableServiceIfEmpty() {\n"
            "  authority.durableNativeRecoveryObligations()\n"
            "  KeepNonterminalNativeObligation\n"
            "  if (!instanceComposition.isExactCapability(capability)) return\n"
            "}\n"
            "internal fun durableNativeRuntimeResourceEvidenceOrNull() {\n"
            "  if (!instanceComposition.hasCapability()) return\n"
            "  durableResourceController.snapshot()\n"
            "}\n"
            "READY_OBLIGATION_STANDBY_MS +\n"
            "AndroidHostCommandEffectPolicy.MAX_LEASE_MS + CLAIM_LEASE_GRACE_MS\n"
            "attempt.composition.repository.snapshotAuthority().host.version\n"
            "if (refreshedVersion != authority.host.version) {\n"
            "  if (expirationRebases <= DURABLE_STANDBY_EXPIRATION_REBASES) continue\n"
            "}\n",
            encoding="utf-8",
        )
        pump = android / "AndroidPlatformOutboxPump.kt"
        pump.write_text(
            "data class AndroidPlatformOutboxClaimLeasePolicy\n"
            "PRODUCTION_DEFAULT_LEASE_DURATION_MS = 60_000L\n"
            "PRODUCTION_NATIVE_LEASE_DURATION_MS = 120_000L\n"
            "AndroidPlatformNativeServiceDispatchTicketPolicy.isNativeKind(kind)\n"
            "claimLeasePolicy.durationMs(ticket.kind)\n",
            encoding="utf-8",
        )
        return wake, takeover, service, pump

    @staticmethod
    def _copy_direct_recovery_workmanager_barrier_fixture(
        repository: Path,
    ) -> dict[str, Path]:
        source_repository = Path(__file__).resolve().parents[2]
        sources = {
            "wake": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidPlatformDurableRecoveryWake.kt"
            ),
            "deadline": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidPlatformDurableRecoveryDeadlineWatchdog.kt"
            ),
            "deadline_takeover_owner": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidPlatformDurableRecoveryDeadlineTakeoverOwner.kt"
            ),
            "takeover_barrier_policy": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidPlatformDurableRecoveryTakeoverBarrierPolicy.kt"
            ),
            "barrier": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidPlatformDirectRecoveryWorkManagerBarrier.kt"
            ),
            "barrier_owner": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidNetpilotDirectRecoveryWorkManagerBarrier.kt"
            ),
            "bounded_async_lanes": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidBoundedAsyncLanes.kt"
            ),
            "process_runtime": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidPlatformStateProcessRuntime.kt"
            ),
            "process_controller": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidVpnProcessController.kt"
            ),
            "application": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "NetpilotApplication.kt"
            ),
            "manifest": "ui/flutter/android/app/src/main/AndroidManifest.xml",
        }
        fixture: dict[str, Path] = {}
        for name, relative in sources.items():
            target = repository / relative
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_text(
                (source_repository / relative).read_text(encoding="utf-8"),
                encoding="utf-8",
            )
            fixture[name] = target
        return fixture

    @staticmethod
    def _write_android_vpn_notification_stop_owner_fixture(
        repository: Path,
    ) -> dict[str, Path]:
        source_repository = Path(__file__).resolve().parents[2]
        android = repository / "ui/flutter/android/app/src/main/kotlin/app/netpilot/android"
        android.mkdir(parents=True, exist_ok=True)
        sources = {
            "target": (
                "AndroidVpnNotificationStopTarget.kt",
                'private const val DOMAIN = "netpilot-notification-stop-target-v1"\n'
                "data class AndroidVpnNotificationStopTarget(val value: String) {\n"
                "  companion object {\n"
                "    fun derive(\n"
                "      hostLineage: String,\n"
                "      tunnelRef: AndroidTunnelSessionRef,\n"
                "    ) = AndroidVpnNotificationStopTarget(hostLineage + tunnelRef)\n"
                "    fun active(authority: AndroidPlatformStateAuthority) =\n"
                "      derive(authority.host.lineage, authority.tunnel.ref)\n"
                "  }\n"
                "}\n",
            ),
            "stop": (
                "AndroidVpnNotificationStop.kt",
                "object AndroidVpnNotificationStopIntentCodec {\n"
                "  fun create(\n"
                "    context: Context,\n"
                "    target: AndroidVpnNotificationStopTarget,\n"
                "  ): Intent {\n"
                "    return Intent()\n"
                "      .setData(Uri.parse(AndroidVpnNotificationStopIntentContract.data(target)))\n"
                "  }\n"
                "  fun decode(intent: Intent?): AndroidVpnNotificationStopTarget? = null\n"
                "}\n"
                "class AndroidVpnNotificationStopCoordinator(\n"
                "  private val mutations: Mutations,\n"
                ") {\n"
                "  fun stopTarget(\n"
                "    expectedTarget: AndroidVpnNotificationStopTarget,\n"
                "    permit: Permit = Permit { true },\n"
                "  ): AndroidVpnNotificationStopResult {\n"
                "    val current = snapshot()\n"
                "    if (\n"
                "      current.stopTarget() != expectedTarget &&\n"
                "      expectedTarget !in current.restoreRebindTargets\n"
                "    ) {\n"
                "      return AndroidVpnNotificationStopResult.Superseded\n"
                "    }\n"
                "    val envelope = request(current)\n"
                "    mutations.execute(envelope)\n"
                "    return AndroidVpnNotificationStopResult.Staged\n"
                "  }\n"
                "}\n"
                "class AndroidVpnNotificationStopReceiver {\n"
                "  override fun onReceive(context: Context, intent: Intent?) {\n"
                "    handOffAndroidVpnNotificationStopToForegroundService(\n"
                "      target = AndroidVpnNotificationStopIntentCodec.decode(intent),\n"
                "      reportIngress = { target ->\n"
                "        AndroidVpnNotificationStopDiagnostics.receiverIngress(\n"
                "          target = target,\n"
                "          elapsedMs = SystemClock.elapsedRealtime(),\n"
                "        )\n"
                "      },\n"
                "      launch = { target ->\n"
                "        val applicationContext = context.applicationContext\n"
                "        val serviceIntent = AndroidPlatformNativeServiceIntentCodec\n"
                "          .createNotificationStop(applicationContext, target)\n"
                "        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {\n"
                "          applicationContext.startForegroundService(serviceIntent)\n"
                "        } else {\n"
                "          applicationContext.startService(serviceIntent)\n"
                "        }\n"
                "      },\n"
                "    )\n"
                "  }\n"
                "}\n",
            ),
            "flow": (
                "AndroidVpnNotificationStopServiceFlow.kt",
                "fun handOffAndroidVpnNotificationStopToForegroundService(\n"
                "  target: AndroidVpnNotificationStopTarget?,\n"
                "  reportIngress: (AndroidVpnNotificationStopTarget) -> Unit,\n"
                "  launch: (AndroidVpnNotificationStopTarget) -> Unit,\n"
                "): AndroidVpnNotificationStopForegroundHandoff {\n"
                "  val exactTarget = target\n"
                "    ?: return AndroidVpnNotificationStopForegroundHandoff.RejectedMalformedTarget\n"
                "  runCatching { reportIngress(exactTarget) }\n"
                "  return try {\n"
                "    launch(exactTarget)\n"
                "    AndroidVpnNotificationStopForegroundHandoff.Launched\n"
                "  } catch (failure: Throwable) {\n"
                "    AndroidVpnNotificationStopForegroundHandoff.Failed(failure)\n"
                "  }\n"
                "}\n",
            ),
            "service": (
                "NetpilotVpnService.kt",
                "class NetpilotVpnService {\n"
                "  private val notificationStartCoordinator =\n"
                "    AndroidVpnServiceNotificationStartCoordinator(\n"
                "      admission = durableAdmission,\n"
                "      startIds = durableStartIdFence,\n"
                "    )\n"
                "  fun onStartCommand(intent: Intent?, startId: Int): Int {\n"
                "    val validatedStart = AndroidPlatformNativeServiceIntentCodec.decodeStart(intent)\n"
                "    return withAndroidVpnFrameworkForegroundAcknowledged(\n"
                "      validatedStart = validatedStart,\n"
                "      acknowledge = { acknowledgeFrameworkForegroundStart(startId) },\n"
                "      onAcknowledgementFailure = { START_NOT_STICKY },\n"
                "      afterAcknowledgement = { envelope ->\n"
                "        val notificationStart = when (envelope) {\n"
                "          is AndroidPlatformNativeServiceValidatedStartEnvelope.NotificationStop ->\n"
                "            durableStartIdFence.admitNotificationStart(startId)\n"
                "          is AndroidPlatformNativeServiceValidatedStartEnvelope.DurableDispatch,\n"
                "          is AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery -> {\n"
                "            durableStartIdFence.admitValidatedStart(startId)\n"
                "            null\n"
                "          }\n"
                "        }\n"
                "        enqueueDurableServiceStart(\n"
                "          DurableServiceStartCommand(startId, envelope, notificationStart, verifiedFrameworkStart),\n"
                "        )\n"
                "        START_NOT_STICKY\n"
                "      },\n"
                "    )\n"
                "  }\n"
                "  private fun enqueueDurableServiceStart(command: DurableServiceStartCommand) =\n"
                "    AndroidNetpilotTunnelTransitions.dispatch(name = \"notification-stop\") {\n"
                "      handleDurableServiceStartOnActor(command)\n"
                "    }\n"
                "  private fun handleDurableServiceStartOnActor(command: DurableServiceStartCommand) {\n"
                "    val ownerLease = instanceComposition.ownerLeaseOrNull() ?: run {\n"
                "      rejectAdmittedServiceStart(command)\n"
                "      return\n"
                "    }\n"
                "    val admission = notificationStartCoordinator.admitServiceStart(\n"
                "      isCurrentService = activeService === this,\n"
                "      startID = command.startId,\n"
                "      source = command.envelope.durableStartSource(),\n"
                "    )\n"
                "    when (val envelope = command.envelope) {\n"
                "      is AndroidPlatformNativeServiceValidatedStartEnvelope.NotificationStop -> {\n"
                "        handleNotificationStopOnActor(\n"
                "          command = command,\n"
                "          target = envelope.target,\n"
                "          ownerLease = ownerLease,\n"
                "          admission = admission,\n"
                "        )\n"
                "      }\n"
                "    }\n"
                "  }\n"
                "  private fun handleNotificationStopOnActor(\n"
                "    command: DurableServiceStartCommand,\n"
                "    target: AndroidVpnNotificationStopTarget,\n"
                "    ownerLease: AndroidVpnServiceOwnerLease,\n"
                "    admission: AndroidVpnServiceDurableAdmissionLease,\n"
                "  ) {\n"
                "    check(\n"
                "      admission.source == AndroidVpnServiceDurableStartSource.NotificationStop,\n"
                "    )\n"
                "    val notificationStart = requireNotNull(command.notificationStart)\n"
                "    val request = notificationStopServiceRequest(command, target, ownerLease)\n"
                "    val result = AndroidVpnNotificationStopServiceActorFlow(\n"
                "      acquireComposition = { AndroidNetpilotPlatformStateProcessRuntime.acquire(this) },\n"
                "      stageStop = { composition, exactTarget, permit ->\n"
                "        AndroidVpnNotificationStopCoordinator(\n"
                "          authority = composition.authority,\n"
                "          mutations = composition.mutations,\n"
                "        ).stopTarget(exactTarget, permit)\n"
                "      },\n"
                "      elapsedMs = SystemClock::elapsedRealtime,\n"
                "      reportOutcome = { exactRequest, result, elapsedMs ->\n"
                "        reportNotificationStopOutcome(\n"
                "          request = exactRequest,\n"
                "          result = result,\n"
                "          elapsedMs = elapsedMs,\n"
                "        )\n"
                "      },\n"
                "    ).execute(request).result\n"
                "    when (result) {\n"
                "      is AndroidVpnNotificationStopResult.Staged,\n"
                "      is AndroidVpnNotificationStopResult.DurableWakeDeferred -> {\n"
                "        check(notificationStartCoordinator.promote(admission, notificationStart))\n"
                "      }\n"
                "      is AndroidVpnNotificationStopResult.Committed -> {\n"
                "        notificationStartCoordinator.commit(\n"
                "          lease = admission,\n"
                "          token = notificationStart,\n"
                "          finalizeOwnerFree = { finalizeCommittedNotificationStop(command.startId) },\n"
                "        )\n"
                "      }\n"
                "      else -> finishTerminalNotificationStop(command, admission, result)\n"
                "    }\n"
                "  }\n"
                "  private fun rejectDurableServiceStartBeforeActor(\n"
                "    command: DurableServiceStartCommand,\n"
                "  ) {\n"
                "    val notificationStart = requireNotNull(command.notificationStart)\n"
                "    val settlement = notificationStartCoordinator\n"
                "      .rejectBeforeAdmission(notificationStart) {\n"
                "        finalizeTransientNotificationStop(command.startId)\n"
                "      }\n"
                "    applyNotificationStartSettlement(command.startId, settlement)\n"
                "  }\n"
                "  private fun failAcceptedNotificationStopStart(\n"
                "    command: DurableServiceStartCommand,\n"
                "  ) {\n"
                "    val notificationStart = requireNotNull(command.notificationStart)\n"
                "    val settlement = notificationStartCoordinator.fail(\n"
                "      startID = command.startId,\n"
                "      token = notificationStart,\n"
                "      finalizeOwnerFree = { finalizeTransientNotificationStop(command.startId) },\n"
                "    )\n"
                "    applyNotificationStartSettlement(command.startId, settlement)\n"
                "  }\n"
                "  private fun rejectAdmittedServiceStart(\n"
                "    command: DurableServiceStartCommand,\n"
                "    admission: AndroidVpnServiceDurableAdmissionLease?,\n"
                "  ) {\n"
                "    val notificationStart = requireNotNull(command.notificationStart)\n"
                "    val settlement = if (admission == null) {\n"
                "      notificationStartCoordinator.rejectBeforeAdmission(notificationStart) {\n"
                "        finalizeTransientNotificationStop(command.startId)\n"
                "      }\n"
                "    } else {\n"
                "      notificationStartCoordinator.complete(\n"
                "        lease = admission,\n"
                "        token = notificationStart,\n"
                "        finalizeOwnerFree = { finalizeTransientNotificationStop(command.startId) },\n"
                "      )\n"
                "    }\n"
                "    applyNotificationStartSettlement(command.startId, requireNotNull(settlement))\n"
                "  }\n"
                "  private fun finishTerminalNotificationStop(\n"
                "    command: DurableServiceStartCommand,\n"
                "    admission: AndroidVpnServiceDurableAdmissionLease,\n"
                "    result: AndroidVpnNotificationStopResult,\n"
                "  ) {\n"
                "    val notificationStart = requireNotNull(command.notificationStart)\n"
                "    val settlement = notificationStartCoordinator.complete(\n"
                "      lease = admission,\n"
                "      token = notificationStart,\n"
                "      finalizeOwnerFree = { finalizeTransientNotificationStop(command.startId) },\n"
                "    )\n"
                "    applyNotificationStartSettlement(command.startId, requireNotNull(settlement))\n"
                "  }\n"
                "  private fun applyNotificationStartSettlement(\n"
                "    startId: Int,\n"
                "    settlement: AndroidVpnServiceNotificationStartSettlement,\n"
                "  ) {\n"
                "    when (settlement) {\n"
                "      AndroidVpnServiceNotificationStartSettlement.PreservedDurableOwner ->\n"
                "        restoreNotificationStopExistingOwnerPresentation(startId)\n"
                "      AndroidVpnServiceNotificationStartSettlement.DeferredUntilNextFrameworkStart -> Unit\n"
                "      AndroidVpnServiceNotificationStartSettlement.FinalizedDeferredDurableOwner -> Unit\n"
                "      else -> Unit\n"
                "    }\n"
                "  }\n"
                "  private fun stopDurableServiceIfEmpty(startId: Int) {\n"
                "    notificationStartCoordinator.releaseOwnerAndFinalize(startId) { Unit }\n"
                "  }\n"
                "  private fun notificationStopServiceRequest(\n"
                "    command: DurableServiceStartCommand,\n"
                "    target: AndroidVpnNotificationStopTarget,\n"
                "    ownerLease: AndroidVpnServiceOwnerLease,\n"
                "  ): AndroidVpnNotificationStopServiceRequest =\n"
                "    AndroidVpnNotificationStopServiceRequest(\n"
                "      target = target,\n"
                "      serviceStartID = command.startId,\n"
                "      serviceOwnerGeneration = ownerLease.generation,\n"
                "    )\n"
                "  private fun reportNotificationStopOutcome(\n"
                "    request: AndroidVpnNotificationStopServiceRequest,\n"
                "    result: AndroidVpnNotificationStopResult,\n"
                "    elapsedMs: Long,\n"
                "  ) {\n"
                "    AndroidVpnNotificationStopDiagnostics.outcome(\n"
                "      target = request.target,\n"
                "      result = result,\n"
                "      serviceStartID = request.serviceStartID,\n"
                "      serviceOwnerGeneration = request.serviceOwnerGeneration,\n"
                "      elapsedMs = elapsedMs,\n"
                "    )\n"
                "  }\n"
                "}\n",
            ),
            "controller": (
                "AndroidVpnNotificationController.kt",
                "class AndroidVpnNotificationController(\n"
                "  private val createStopIntent: (AndroidVpnNotificationStopTarget) -> Intent,\n"
                ") {\n"
                "  private val frameworkNotifications = AndroidVpnFrameworkNotificationArbiter<Notification>()\n"
                "  fun publishDurable(\n"
                "    request: AndroidPlatformPublishNotificationRequest,\n"
                "  ): AndroidPlatformNotificationPublicationResult = synchronized(publicationLock) {\n"
                "    val publisher = AndroidPlatformNotificationFrameworkPublisher(\n"
                "      observe = { expectedReceiptHash ->\n"
                "        observeActiveNotification(context, notificationID, expectedReceiptHash)\n"
                "      },\n"
                "      observeNoActive = { expectedReceiptHash ->\n"
                "        frameworkNotifications.forgetLatestAndRun {\n"
                "          observeActiveNotification(context, notificationID, expectedReceiptHash)\n"
                "        }\n"
                "      },\n"
                "    )\n"
                "    val result = publisher.publish(request)\n"
                "    retain(result)\n"
                "    result\n"
                "  }\n"
                "  private fun notification(\n"
                "    stamp: AndroidPlatformNotificationReceiptStamp?,\n"
                "    explicitStopTarget: AndroidVpnNotificationStopTarget?,\n"
                "  ): Notification {\n"
                "    val builder = Notification.Builder()\n"
                "    val openFlags = PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE\n"
                "    val actionTarget = stamp?.stopTarget ?: explicitStopTarget ?: currentStopTarget()\n"
                "    actionTarget?.let { stopTarget ->\n"
                "      val stopCommand = createStopIntent(stopTarget)\n"
                "      val stopFlags = PendingIntent.FLAG_ONE_SHOT or PendingIntent.FLAG_IMMUTABLE\n"
                "      val stopIntent = PendingIntent.getBroadcast(context, 1, stopCommand, stopFlags)\n"
                "      builder.addAction(icon, label, stopIntent)\n"
                "    }\n"
                "    return builder.build()\n"
                "  }\n"
                "  fun activeNotificationSnapshots(): List<AndroidPlatformActiveNotificationSnapshot> {\n"
                "    val stamp = receiptStamp(notification.extras)\n"
                "    val stopAction = notification.actions?.singleOrNull()?.actionIntent\n"
                "    return listOf(\n"
                "      AndroidPlatformActiveNotificationSnapshot(\n"
                "        stopActionPresent = notification.actions\n"
                "          ?.singleOrNull()\n"
                "          ?.actionIntent != null,\n"
                "        stamp = stamp,\n"
                "        stopActionMatchesStamp = stopActionMatchesStamp(\n"
                "          context,\n"
                "          stopAction,\n"
                "          stamp,\n"
                "        ),\n"
                "      ),\n"
                "    )\n"
                "  }\n"
                "  private fun stopActionMatchesStamp(\n"
                "    context: Context,\n"
                "    action: PendingIntent?,\n"
                "    stamp: AndroidPlatformNotificationReceiptStamp?,\n"
                "  ): Boolean {\n"
                "    return stopActionMatchesTarget(context, action, stamp?.stopTarget)\n"
                "  }\n"
                "  private fun stopActionMatchesTarget(\n"
                "    context: Context,\n"
                "    action: PendingIntent?,\n"
                "    target: AndroidVpnNotificationStopTarget?,\n"
                "  ): Boolean {\n"
                "    target ?: return false\n"
                "    val expected = runCatching {\n"
                "      PendingIntent.getBroadcast(\n"
                "        context,\n"
                "        1,\n"
                "        AndroidVpnNotificationStopIntentCodec.create(context, target),\n"
                "        PendingIntent.FLAG_NO_CREATE or\n"
                "          PendingIntent.FLAG_ONE_SHOT or\n"
                "          PendingIntent.FLAG_IMMUTABLE,\n"
                "      )\n"
                "    }.getOrNull()\n"
                "    return expected != null && expected == action\n"
                "  }\n"
                "  companion object {\n"
                '    const val EXTRA_RECEIPT_STOP_TARGET = "stop_target"\n'
                "  }\n"
                "}\n",
            ),
            "receipt": (
                "AndroidPlatformNotificationReceipt.kt",
                "data class AndroidPlatformNotificationReceiptStamp(\n"
                "  val stopTarget: AndroidVpnNotificationStopTarget?,\n"
                ")\n"
                "data class AndroidPlatformActiveNotificationSnapshot(\n"
                "  val stopActionPresent: Boolean,\n"
                "  val stamp: AndroidPlatformNotificationReceiptStamp?,\n"
                "  val stopActionMatchesStamp: Boolean,\n"
                ")\n"
                "object AndroidPlatformNotificationReceiptPolicy {\n"
                "  fun request(\n"
                "    authority: AndroidPlatformStateAuthority,\n"
                "  ): AndroidPlatformPublishNotificationRequest {\n"
                "    val stopTarget = AndroidVpnNotificationStopTarget.active(authority)\n"
                "    return AndroidPlatformPublishNotificationRequest(\n"
                "      stopTarget = stopTarget,\n"
                "    )\n"
                "  }\n"
                "  fun stamp(\n"
                "    request: AndroidPlatformPublishNotificationRequest,\n"
                "  ): AndroidPlatformNotificationReceiptStamp {\n"
                "    return AndroidPlatformNotificationReceiptStamp(\n"
                "      stopTarget = request.stopTarget,\n"
                "    )\n"
                "  }\n"
                "  fun receiptHash(stamp: AndroidPlatformNotificationReceiptStamp): String =\n"
                '    stamp.stopTarget?.value ?: "none"\n'
                "  fun observe(\n"
                "    active: AndroidPlatformActiveNotificationSnapshot,\n"
                "  ): Observation {\n"
                "    val stamp = requireNotNull(active.stamp)\n"
                "    if (\n"
                "      stamp.stopTarget == null ||\n"
                "      !active.stopActionPresent ||\n"
                "      !active.stopActionMatchesStamp\n"
                "    ) {\n"
                "      return Observation.Mismatch\n"
                "    }\n"
                "    return Observation.Exact\n"
                "  }\n"
                "  fun selfConsistentReceiptHash(\n"
                "    snapshot: AndroidPlatformActiveNotificationSnapshot,\n"
                "  ): String? {\n"
                "    val stamp = snapshot.stamp ?: return null\n"
                "    if (\n"
                "      stamp.stopTarget == null ||\n"
                "      !snapshot.stopActionPresent ||\n"
                "      !snapshot.stopActionMatchesStamp\n"
                "    ) return null\n"
                "    return receiptHash(stamp)\n"
                "  }\n"
                "}\n"
                "class AndroidPlatformNotificationFrameworkPublisher {\n"
                "  fun publish(\n"
                "    request: AndroidPlatformPublishNotificationRequest,\n"
                "  ): AndroidPlatformNotificationPublicationResult {\n"
                "    val receiptHash = receiptHash(request)\n"
                "    if (request.content == AndroidPlatformNotificationContent.NoActive) {\n"
                "      return noActiveResult(receiptHash, observeNoActiveSafely(receiptHash))\n"
                "    }\n"
                "    return refreshedResult(receiptHash)\n"
                "  }\n"
                "}\n",
            ),
            "request": (
                "AndroidPlatformPublishNotificationOutboxWorker.kt",
                "data class AndroidPlatformPublishNotificationRequest(\n"
                "  val content: AndroidPlatformNotificationContent,\n"
                "  val stopTarget: AndroidVpnNotificationStopTarget?,\n"
                ") {\n"
                "  init {\n"
                "    require(\n"
                "      (content is AndroidPlatformNotificationContent.Active) == (stopTarget != null),\n"
                '    ) { "active notification content and Stop target must be present together" }\n'
                "  }\n"
                "}\n",
            ),
        }
        fixture: dict[str, Path] = {}
        for name, (filename, source) in sources.items():
            path = android / filename
            path.write_text(source, encoding="utf-8")
            fixture[name] = path
        for name, filename in (
            (
                "notification_start_coordinator",
                "AndroidVpnServiceNotificationStartCoordinator.kt",
            ),
            ("start_id_fence", "AndroidVpnServiceStartIdFence.kt"),
        ):
            path = android / filename
            path.write_text(
                (
                    source_repository
                    / "ui/flutter/android/app/src/main/kotlin/app/netpilot/android"
                    / filename
                ).read_text(encoding="utf-8"),
                encoding="utf-8",
            )
            fixture[name] = path
        android_test = (
            repository / "ui/flutter/android/app/src/androidTest/kotlin/app/netpilot/android"
        )
        android_test.mkdir(parents=True, exist_ok=True)
        for name, filename in (
            ("receipt_android_test", "AndroidVpnNotificationReceiptInstrumentedTest.kt"),
            ("stop_intent_android_test", "AndroidVpnNotificationStopIntentInstrumentedTest.kt"),
        ):
            path = android_test / filename
            path.write_text(
                "class PendingIntentContractTest {\n"
                "  fun assertBroadcast(actual: PendingIntent) {\n"
                "    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {\n"
                "      assertTrue(actual.isBroadcast)\n"
                "    }\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            fixture[name] = path
        return fixture

    def test_current_repository_satisfies_boundaries(self) -> None:
        repository = Path(__file__).resolve().parents[2]
        # Match the CLI's complete read-only gate, including newly added checks.
        # All former individual checks are members of this aggregate; detailed
        # mutation tests below continue to protect their negative cases.
        self.assertEqual(check(repository), [])

    def test_android_native_outbox_freeze_ignores_comment_and_raw_literal_decoys(self) -> None:
        decoys = (
            "        // commitTerminalOutcome(claim, prepared, proof, completedUnixMs) before native.execute(prepared.request)\n",
            '        val orderNote = """commitTerminalOutcome(claim, prepared, proof, completedUnixMs)\n'
            'native.execute(dispatchRequest) } val completedUnixMs = clock.now()"""\n',
        )
        for decoy in decoys:
            with self.subTest(decoy=decoy.splitlines()[0]), tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                target = self._copy_host_transition_actor_sources(repository)
                self.assertEqual(check_android_host_transition_actor_boundary(repository), [])
                source = target.read_text(encoding="utf-8")
                marker = "        val outcome = try {\n"
                self.assertIn(marker, source)
                target.write_text(source.replace(marker, decoy + marker, 1), encoding="utf-8")
                self.assertEqual(check_android_host_transition_actor_boundary(repository), [])

    def test_android_native_outbox_freeze_rejects_real_reordering_and_owner_execution(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            target = self._copy_host_transition_actor_sources(repository)
            self.assertEqual(check_android_host_transition_actor_boundary(repository), [])
            source = target.read_text(encoding="utf-8")
            native_call = "            native.execute(dispatchRequest)\n"
            outcome = "        val outcome = try {\n"
            completed = "        val completedUnixMs = clock.now()\n"
            owner = "    ): AndroidPlatformNativeOutboxWorkerResult {\n        val applied = try {\n"
            for marker in (native_call, outcome, completed, owner):
                self.assertIn(marker, source)
            freeze_error = "native result must be frozen outside"
            mutations = (
                ("old unfrozen request", source.replace(native_call, "            native.execute(prepared.request)\n", 1), freeze_error),
                ("settlement before native", source.replace(outcome, "        commitTerminalOutcome(claim, prepared, proof, completedUnixMs)\n" + outcome, 1), freeze_error),
                ("completion clock before native", source.replace(completed, "", 1).replace(outcome, completed + outcome, 1), freeze_error),
                ("comment is not a native call", source.replace(native_call, "            // native.execute(dispatchRequest)\n            frozenOutcome\n", 1), freeze_error),
                ("raw literal is not a native call", source.replace(outcome, '        val orderNote = """native.execute(dispatchRequest)"""\n' + outcome, 1).replace(native_call, "            frozenOutcome\n", 1), freeze_error),
                ("changed receipt input", source.replace("request.copy(appliedSourceReceipt = appliedSourceReceipt)", "request.copy(appliedSourceReceipt = null)", 1), freeze_error),
                ("native moved inside terminal owner", source.replace(native_call, "            frozenOutcome\n", 1).replace(owner, "    ): AndroidPlatformNativeOutboxWorkerResult {\n        native.execute(prepared.request)\n        val applied = try {\n", 1), "native terminal actor contains an external boundary"),
            )
            for label, mutated, expected in mutations:
                with self.subTest(boundary=label):
                    self.assertNotEqual(mutated, source)
                    target.write_text(mutated, encoding="utf-8")
                    violations = check_android_host_transition_actor_boundary(repository)
                    self.assertTrue(any(expected in item.detail for item in violations), [item.detail for item in violations])

    def test_uint64_graph_generation_signed_ordering_mutations_are_rejected(self) -> None:
        source_repository = Path(__file__).resolve().parents[2]
        relative = (
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "AndroidHostInternalRuntimeCore.kt"
        )
        mutations = (
            (
                "response.graphGeneration != 0L && response.graphSha256",
                "response.graphGeneration > 0L && response.graphSha256",
            ),
            (
                "require(response.graphGeneration != 0L)",
                "require(response.graphGeneration > 0L)",
            ),
        )
        for old, new in mutations:
            with self.subTest(marker=old), tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                target = repository / relative
                target.parent.mkdir(parents=True, exist_ok=True)
                source = (source_repository / relative).read_text(encoding="utf-8")
                self.assertIn(old, source)
                target.write_text(source.replace(old, new, 1), encoding="utf-8")

                violations = check_android_uint64_graph_generation_boundary(repository)

                self.assertTrue(
                    any("uint64" in violation.detail for violation in violations),
                    [violation.detail for violation in violations],
                )

    def test_owner_free_stop_process_barrier_mutations_are_rejected(self) -> None:
        source_repository = Path(__file__).resolve().parents[2]
        recovery_relative = (
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "AndroidPlatformIdleNativeRuntimeRecovery.kt"
        )
        revoked_stop_relative = (
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "AndroidRevokedVpnPermissionStopConvergence.kt"
        )
        process_runtime_relative = (
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "AndroidPlatformStateProcessRuntime.kt"
        )
        service_relative = (
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "NetpilotVpnService.kt"
        )
        contract_relative = "contracts/netpilot/v1/read_models.proto"
        relatives = (
            contract_relative,
            recovery_relative,
            revoked_stop_relative,
            process_runtime_relative,
            service_relative,
        )
        mutations = (
            (
                recovery_relative,
                "permissionFence.mayRestore(detachedFence)",
                "permissionFence.mayRestore()",
                "idle native runtime recovery must prove detached Authority eligibility",
            ),
            (
                recovery_relative,
                "ownerFreeStopConvergence?.converge()",
                "// removed retained owner-free Stop convergence",
                "shared recovery must settle retained owner-free Stop",
            ),
            (
                revoked_stop_relative,
                "if (ownsActiveVpn()) return true",
                "if (ownsActiveVpn()) return false",
                "staged permission-loss Stop and independent owner-free convergence",
            ),
            (
                revoked_stop_relative,
                ".DeferUntilOwnerFreeCheckpoint,",
                ".Immediate,",
                "staged permission-loss Stop and independent owner-free convergence",
            ),
            (
                revoked_stop_relative,
                "    private val ownsActiveVpn: () -> Boolean,",
                "    private val proofStore: AndroidPlatformNativeRuntimeProofStore,\n"
                "    private val ownsActiveVpn: () -> Boolean,",
                "must only observe ownership and stage Stop",
            ),
            (
                process_runtime_relative,
                "ownerFreeStopConvergence = ownerFreeStopProcessStartConvergence,",
                "ownerFreeStopConvergence = null,",
                "production shared owner-free Stop recovery wiring",
            ),
            (
                process_runtime_relative,
                "        convergeOwnerFreeStopAroundIdleRecovery(",
                "        idleNativeRuntimeRecovery?.ensureObligation() ?: "
                "AndroidPlatformIdleNativeRuntimeRecoveryResult.NoOp(",
                "Service pre-attach recovery must cross the shared owner-free Stop barrier",
            ),
        )

        for relative, old, new, expected_detail in mutations:
            with self.subTest(relative=relative, marker=old):
                with tempfile.TemporaryDirectory() as directory:
                    repository = Path(directory)
                    for fixture_relative in relatives:
                        destination = repository / fixture_relative
                        destination.parent.mkdir(parents=True, exist_ok=True)
                        destination.write_text(
                            (source_repository / fixture_relative).read_text(
                                encoding="utf-8"
                            ),
                            encoding="utf-8",
                        )
                    self.assertEqual(check_android_mihomo_runtime_safety(repository), [])

                    target = repository / relative
                    source = target.read_text(encoding="utf-8")
                    self.assertIn(old, source)
                    target.write_text(
                        source.replace(old, new, 1),
                        encoding="utf-8",
                    )

                    violations = check_android_mihomo_runtime_safety(repository)
                    self.assertTrue(
                        any(
                            expected_detail in violation.detail
                            for violation in violations
                        ),
                        [violation.detail for violation in violations],
                    )

    def test_android_vpn_revoke_must_fence_before_blocking_stop_staging(self) -> None:
        source_repository = Path(__file__).resolve().parents[2]
        service_relative = (
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "NetpilotVpnService.kt"
        )
        admission_relative = (
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "AndroidVpnServiceDurableAdmission.kt"
        )
        contract_relative = "contracts/netpilot/v1/read_models.proto"

        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            for relative in (contract_relative, service_relative, admission_relative):
                destination = repository / relative
                destination.parent.mkdir(parents=True, exist_ok=True)
                destination.write_text(
                    (source_repository / relative).read_text(encoding="utf-8"),
                    encoding="utf-8",
                )
            self.assertEqual(check_android_mihomo_runtime_safety(repository), [])

            service = repository / service_relative
            source = service.read_text(encoding="utf-8")
            self.assertIn("durableControl = durableAdmission.close(),", source)
            self.assertIn(").stageActiveTunnel()", source)
            source = source.replace(
                "durableControl = durableAdmission.close(),",
                "durableControl = true,",
                1,
            ).replace(
                ").stageActiveTunnel()",
                ").stageActiveTunnel()\n                durableAdmission.close()",
                1,
            )
            service.write_text(source, encoding="utf-8")

            violations = check_android_mihomo_runtime_safety(repository)
            self.assertTrue(
                any("must close admission and fence" in item.detail for item in violations),
                [item.detail for item in violations],
            )

    def test_android_vpn_revoke_helper_cannot_stage_stop_before_its_fences(self) -> None:
        source_repository = Path(__file__).resolve().parents[2]
        relative = (
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "AndroidVpnServiceDurableAdmission.kt"
        )
        contract_relative = "contracts/netpilot/v1/read_models.proto"
        service_relative = (
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "NetpilotVpnService.kt"
        )
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            for dependency in (contract_relative, service_relative):
                destination = repository / dependency
                destination.parent.mkdir(parents=True, exist_ok=True)
                destination.write_text(
                    (source_repository / dependency).read_text(encoding="utf-8"),
                    encoding="utf-8",
            )
            target = repository / relative
            target.parent.mkdir(parents=True, exist_ok=True)
            source = (source_repository / relative).read_text(encoding="utf-8")
            self.assertIn("    fenceIngress(canonicalReason)", source)
            self.assertIn("durableStop = runCatching(stageDurableStop),", source)
            target.write_text(
                source.replace(
                    "    fenceIngress(canonicalReason)",
                    "    val stagedBeforeFence = runCatching(stageDurableStop)\n"
                    "    fenceIngress(canonicalReason)",
                    1,
                ).replace(
                    "durableStop = runCatching(stageDurableStop),",
                    "durableStop = stagedBeforeFence,",
                    1,
                ),
                encoding="utf-8",
            )

            violations = check_android_mihomo_runtime_safety(repository)
            self.assertTrue(
                any("before any potentially blocking" in item.detail for item in violations),
                [item.detail for item in violations],
            )

    def test_mihomo_provider_quiescence_mutations_are_rejected(self) -> None:
        source_repository = Path(__file__).resolve().parents[2]
        relatives = (
            "contracts/netpilot/v1/read_models.proto",
            "third_party/mihomo/adapter/provider/healthcheck.go",
            "third_party/mihomo/adapter/provider/provider.go",
            "third_party/mihomo/component/resource/fetcher.go",
            "third_party/mihomo/hub/executor/executor.go",
            "third_party/mihomo/hub/hub.go",
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "NetpilotVpnService.kt",
            "third_party/mihomo/tunnel/tunnel.go",
            "third_party/mihomo/component/resource/vehicle.go",
        )
        mutations = (
            (
                relatives[1],
                "hc.inFlight.Wait()",
                "// removed health-check shutdown wait",
                "Mihomo HealthCheck",
            ),
            (
                relatives[3],
                "f.inFlight.Wait()",
                "// removed fetcher shutdown wait",
                "Mihomo Fetcher",
            ),
            (
                relatives[3],
                "f.inFlight.Add(1)\n\t\tgo func() {",
                "go func() {\n\t\t\tf.inFlight.Add(1)",
                "Mihomo Fetcher",
            ),
            (
                relatives[2],
                "fetcherErr := pp.Fetcher.Close()\n"
                "\thealthCheckErr := pp.baseProvider.Close()",
                "healthCheckErr := pp.baseProvider.Close()\n"
                "\tfetcherErr := pp.Fetcher.Close()",
                "proxy provider retirement",
            ),
            (
                relatives[4],
                "return NewPostPublishError(retirementErr)",
                "return retirementErr",
                "post-publication errors",
            ),
            (
                relatives[5],
                "engineErr != nil && !executor.IsPostPublishError(engineErr)",
                "engineErr != nil",
                "Mihomo route must skip pre-publication failures",
            ),
            (
                relatives[7],
                "return Proxies()",
                "return proxies",
                "tunnel receiver snapshot getters",
            ),
            (
                "third_party/mihomo/component/resource/vehicle.go",
                "DefaultHttpTimeout = time.Second * 30",
                "DefaultHttpTimeout = time.Second * 20",
                "mobile HTTP provider cold-start timeout",
            ),
        )
        for relative, old, new, expected_detail in mutations:
            with self.subTest(relative=relative, marker=old):
                with tempfile.TemporaryDirectory() as directory:
                    repository = Path(directory)
                    for fixture_relative in relatives:
                        destination = repository / fixture_relative
                        destination.parent.mkdir(parents=True, exist_ok=True)
                        destination.write_text(
                            (source_repository / fixture_relative).read_text(
                                encoding="utf-8"
                            ),
                            encoding="utf-8",
                        )
                    self.assertEqual(
                        check_android_mihomo_runtime_safety(repository),
                        [],
                    )

                    target = repository / relative
                    source = target.read_text(encoding="utf-8")
                    self.assertIn(old, source)
                    target.write_text(
                        source.replace(old, new, 1),
                        encoding="utf-8",
                    )

                    violations = check_android_mihomo_runtime_safety(repository)
                    self.assertTrue(
                        any(
                            expected_detail in violation.detail
                            for violation in violations
                        ),
                        [violation.detail for violation in violations],
                    )

    @staticmethod
    def _copy_provider_publication_fixture(repository: Path) -> Path:
        source_repository = Path(__file__).resolve().parents[2]
        relatives = (
            "contracts/netpilot/v1/read_models.proto",
            "third_party/mihomo/adapter/provider/healthcheck.go",
            "third_party/mihomo/adapter/provider/provider.go",
            "third_party/mihomo/component/resource/fetcher.go",
            "third_party/mihomo/hub/executor/executor.go",
            "third_party/mihomo/hub/hub.go",
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/NetpilotVpnService.kt",
            "third_party/mihomo/tunnel/tunnel.go",
            "third_party/mihomo/component/resource/vehicle.go",
        )
        for relative in relatives:
            target = repository / relative
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_text((source_repository / relative).read_text(encoding="utf-8"), encoding="utf-8")
        return repository / "third_party/mihomo/hub/executor/executor.go"

    def test_mihomo_provider_publication_uses_actual_apply_config(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            self._copy_provider_publication_fixture(repository)
            self.assertEqual(check_android_mihomo_runtime_safety(repository), [])

    def test_mihomo_provider_publication_ignores_non_code_and_other_functions(self) -> None:
        source = (Path(__file__).resolve().parents[2] / "third_party/mihomo/hub/executor/executor.go").read_text(encoding="utf-8")
        decoys = (
            "// updateProxies(cfg.Proxies, cfg.Providers) before tunnel.OnSuspend()\n",
            "/* tunnel.UpdateProxiesLocked(cfg.Proxies, cfg.Providers) {\n"
            "tunnel.OnSuspend() initializeProvidersReplacing( } */\n",
            'const interpretedOrder = "tunnel.UpdateProxiesLocked(cfg.Proxies, cfg.Providers) } tunnel.OnSuspend()"\n',
            "const rawOrder = `tunnel.UpdateProxiesLocked(cfg.Proxies, cfg.Providers) }\n"
            "tunnel.OnSuspend() // initializeProvidersReplacing(`\n",
            "func anotherApplyOrder(cfg *config.Config) {\n"
            "tunnel.UpdateProxiesLocked(cfg.Proxies, cfg.Providers)\n"
            "tunnel.OnSuspend()\n}\n",
        )
        for decoy in decoys:
            with self.subTest(decoy=decoy.splitlines()[0]):
                with tempfile.TemporaryDirectory() as directory:
                    repository = Path(directory)
                    target = self._copy_provider_publication_fixture(repository)
                    # Place decoys inside or before the real function, preserving
                    # every executable statement of the original ApplyConfig.
                    if decoy.startswith(("//", "/*")):
                        mutated = source.replace("\t// Keep the independently published tables/mode", "\t" + decoy + "\t// Keep the independently published tables/mode", 1)
                    else:
                        mutated = source.replace("// ApplyConfig dispatch configure", decoy + "// ApplyConfig dispatch configure", 1)
                    self.assertNotEqual(mutated, source)
                    target.write_text(mutated, encoding="utf-8")
                    self.assertEqual(check_android_mihomo_runtime_safety(repository), [])

    def test_mihomo_provider_publication_reordering_and_boundary_loss_are_rejected(self) -> None:
        source = (Path(__file__).resolve().parents[2] / "third_party/mihomo/hub/executor/executor.go").read_text(encoding="utf-8")
        suspend = "\t\t\ttunnel.OnSuspend()\n"
        proxies = "\t\t\ttunnel.UpdateProxiesLocked(cfg.Proxies, cfg.Providers)\n"
        marker = "\tif err := initializeProvidersReplacing("
        mutations = (
            ("suspend before initialization", source.replace(suspend, "", 1).replace(marker, "\ttunnel.OnSuspend()\n" + marker, 1)),
            ("publish before initialization", source.replace(proxies, "", 1).replace(marker, "\ttunnel.UpdateProxiesLocked(cfg.Proxies, cfg.Providers)\n" + marker, 1)),
            ("publish before suspend", source.replace(suspend, "", 1).replace(proxies, proxies + suspend, 1)),
            ("missing publication with comment decoy", source.replace(proxies, "\t\t\t// tunnel.UpdateProxiesLocked(cfg.Proxies, cfg.Providers)\n", 1)),
            ("publication moved to another function", source.replace(proxies, "", 1) + "\nfunc misplacedPublication(cfg *config.Config) {\n" + proxies + "}\n"),
            ("missing writer lock", source.replace("\truleauthority.ControlWriter.Lock()\n", "", 1)),
            ("early writer unlock", source.replace("\truleauthority.ControlWriter.Unlock()\n", "", 1).replace("\terr = geoPublication.CommitWithHooksLocked", "\truleauthority.ControlWriter.Unlock()\n\terr = geoPublication.CommitWithHooksLocked", 1)),
            ("missing hooks boundary", source.replace("CommitWithHooksLocked(resource.PublicationHooks{", "CommitWithoutHooksLocked(resource.PublicationHooks{", 1)),
            ("missing finalize boundary", source.replace("Finalize: func() {", "OtherHook: func() {", 1)),
        )
        for label, mutated in mutations:
            with self.subTest(boundary=label):
                self.assertNotEqual(mutated, source)
                with tempfile.TemporaryDirectory() as directory:
                    repository = Path(directory)
                    target = self._copy_provider_publication_fixture(repository)
                    target.write_text(mutated, encoding="utf-8")
                    self.assertTrue(any(
                        "provider initialization must complete before" in violation.detail
                        for violation in check_android_mihomo_runtime_safety(repository)
                    ))

    def test_live_yaml_retirement_logcat_mutations_are_rejected(self) -> None:
        source_repository = Path(__file__).resolve().parents[2]
        live_test = (
            "ui/flutter/android/app/src/androidTest/kotlin/app/netpilot/android/"
            "LiveClashMetaAndroidInstrumentedTest.kt"
        )
        live_gate = "scripts/android-live-yaml-smoke-arm64.sh"
        logcat_contract = "scripts/assert_android_live_yaml_retirement_logcat.py"
        relatives = (
            "contracts/netpilot/v1/read_models.proto",
            "mobile/mihomo/mihomo.go",
            "mobile/mihomo/mihomo_test.go",
            "third_party/mihomo/adapter/provider/healthcheck.go",
            "third_party/mihomo/adapter/provider/provider.go",
            "third_party/mihomo/component/resource/fetcher.go",
            "third_party/mihomo/hub/executor/executor.go",
            "third_party/mihomo/hub/hub.go",
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "NetpilotVpnService.kt",
            "third_party/mihomo/tunnel/tunnel.go",
            live_test,
            live_gate,
            logcat_contract,
        )
        mutations = (
            (
                "mobile/mihomo/mihomo.go",
                "return context.Canceled",
                'return errors.New("mihomo platform is unavailable")',
                "late-dial cancellation",
            ),
            (
                live_test,
                "phase = RETIREMENT_PHASE_BEGIN,",
                "phase = RETIREMENT_PHASE_END,",
                "retirement markers",
            ),
            (
                live_test,
                "val secondStopped = stopDurableVpnIfNeeded(client)",
                "val secondStopped = firstStopped",
                "retirement markers",
            ),
            (
                live_test,
                '"proxy-first-v1"',
                '"smart-balanced-v1"',
                "external-UID physical live YAML lifecycle acceptance",
            ),
            (
                live_test,
                "serviceGeneration = secondRetirementBaseline.serviceGeneration",
                "serviceGeneration = firstRetirementBaseline.serviceGeneration",
                "external-UID physical live YAML lifecycle acceptance",
            ),
            (
                live_test,
                "val quiet = assertPhysicalRetirementRemainsQuiet(",
                "val quiet = observePhysicalRetirement(",
                "retirement markers",
            ),
            (
                live_test,
                "val firstRetiredProtection = assertCleanMihomoRetirement(",
                "val firstRetiredProtection = observePhysicalRetirement(",
                "exactly two Stop retirement proofs",
            ),
            (
                live_test,
                """            assertCleanMihomoRetirement(
                label = "second Stop",
                cycle = 2,
                runID = retirementEvidenceRunID,
                context = context,
                baseline = secondRetirementBaseline,
            )""",
                """            observePhysicalRetirement(
                label = "second Stop",
                cycle = 2,
                runID = retirementEvidenceRunID,
                context = context,
                baseline = secondRetirementBaseline,
            )""",
                "exactly two Stop retirement proofs",
            ),
            (
                live_test,
                """assertCleanMihomoRetirement(
                label = "first Stop",
                cycle = 1,
                runID = retirementEvidenceRunID,
                context = context,
                baseline = firstRetirementBaseline,
            )""",
                """assertCleanMihomoRetirement(
                label = "first Stop",
                cycle = 1,
                runID = retirementEvidenceRunID,
                context = context,
                baseline = secondRetirementBaseline,
            )""",
                "exactly two Stop retirement proofs",
            ),
            (
                live_test,
                """assertCleanMihomoRetirement(
                label = "second Stop",
                cycle = 2,
                runID = retirementEvidenceRunID,
                context = context,
                baseline = secondRetirementBaseline,
            )""",
                """assertCleanMihomoRetirement(
                label = "second Stop",
                cycle = 2,
                runID = retirementEvidenceRunID,
                context = context,
                baseline = firstRetirementBaseline,
            )""",
                "exactly two Stop retirement proofs",
            ),
            (
                live_test,
                """            val firstStopped = stopDurableVpnIfNeeded(client)
            val firstRetiredProtection = assertCleanMihomoRetirement(
                label = "first Stop",
                cycle = 1,
                runID = retirementEvidenceRunID,
                context = context,
                baseline = firstRetirementBaseline,
            )""",
                """            val firstRetiredProtection = assertCleanMihomoRetirement(
                label = "first Stop",
                cycle = 1,
                runID = retirementEvidenceRunID,
                context = context,
                baseline = firstRetirementBaseline,
            )
            val firstStopped = stopDurableVpnIfNeeded(client)""",
                "must follow each exact Stop",
            ),
            (
                live_test,
                "service_generation=$serviceGeneration elapsed_ms=$elapsedMs pid=$processID",
                "service_generation=$serviceGeneration pid=$processID",
                "external-UID physical live YAML lifecycle acceptance",
            ),
            (
                live_test,
                "cleanupTerminal.kind == AndroidVpnServiceCleanupTerminalKind.Succeeded",
                "cleanupTerminal.kind != AndroidVpnServiceCleanupTerminalKind.FailedPermanent",
                "external-UID physical live YAML lifecycle acceptance",
            ),
            (
                live_test,
                "baseline.vpnNetwork.networkHandle !in systemNetworks.allNetworkHandles",
                "baseline.vpnNetwork.networkHandle in systemNetworks.allNetworkHandles",
                "external-UID physical live YAML lifecycle acceptance",
            ),
            (
                live_test,
                "!protection.attached",
                "protection.failureCount >= 0L",
                "external-UID physical live YAML lifecycle acceptance",
            ),
            (
                live_test,
                "protection.generation == baseline.protection.generation",
                "protection.generation >= 0L",
                "external-UID physical live YAML lifecycle acceptance",
            ),
            (
                live_test,
                "PHYSICAL_RETIREMENT_MINIMUM_QUIET_SAMPLES = 25",
                "PHYSICAL_RETIREMENT_MINIMUM_QUIET_SAMPLES = 1",
                "external-UID physical live YAML lifecycle acceptance",
            ),
            (
                live_test,
                "PHYSICAL_RETIREMENT_MAX_SAMPLE_GAP_MS = 1_000L",
                "PHYSICAL_RETIREMENT_MAX_SAMPLE_GAP_MS = 10_000L",
                "external-UID physical live YAML lifecycle acceptance",
            ),
            (
                live_test,
                "actualQuietWindowMs >= PHYSICAL_RETIREMENT_QUIET_WINDOW_MS",
                "actualQuietWindowMs >= 0L",
                "external-UID physical live YAML lifecycle acceptance",
            ),
            (
                live_gate,
                '\nstart_continuous_logcat\n\nlog "Running exact private YAML',
                '\ntrue\n\nlog "Running exact private YAML',
                "continuous logcat must",
            ),
            (
                live_gate,
                "setsid --fork --wait bash -c",
                '"${ADB_DEVICE[@]}" logcat -d -v threadtime',
                "continuous retirement logcat gate",
            ),
            (
                live_gate,
                "logcat -T 1 -v threadtime",
                "logcat -v threadtime",
                "continuous retirement logcat gate",
            ),
            (
                live_gate,
                "redact_log_evidence \\\n    \"$CONTINUOUS_LOGCAT\"",
                "true",
                "continuous logcat must",
            ),
            (
                live_gate,
                'export ADB="$ADB_BIN"',
                "export ADB=adb",
                "continuous retirement logcat gate",
            ),
            (
                live_gate,
                '"${ADB_DEVICE[@]}" shell am instrument -w -r',
                'adb -s "$ADB_SERIAL" shell am instrument -w -r',
                "ADB_BIN array",
            ),
            (
                live_gate,
                'python3 "$RETIREMENT_LOGCAT_CONTRACT"',
                'python3 "$INSTRUMENTATION_CONTRACT"',
                "continuous logcat must",
            ),
            (
                logcat_contract,
                "MINIMUM_QUIET_WINDOW_MS = 10_000",
                "MINIMUM_QUIET_WINDOW_MS = 1_000",
                "retirement logcat parser",
            ),
            (
                logcat_contract,
                "generations[1] <= generations[0]",
                "generations[1] < 0",
                "retirement logcat parser",
            ),
            (
                logcat_contract,
                "_threadtime_pid(line) != exact_pid",
                "_threadtime_pid(line) == exact_pid",
                "retirement logcat parser",
            ),
            (
                logcat_contract,
                '"vpnservice.protect rejected socket"',
                '"context canceled"',
                "generic context cancellation",
            ),
        )

        for relative, old, new, expected_detail in mutations:
            with self.subTest(relative=relative, marker=old):
                with tempfile.TemporaryDirectory() as directory:
                    repository = Path(directory)
                    for fixture_relative in relatives:
                        destination = repository / fixture_relative
                        destination.parent.mkdir(parents=True, exist_ok=True)
                        destination.write_text(
                            (source_repository / fixture_relative).read_text(
                                encoding="utf-8"
                            ),
                            encoding="utf-8",
                        )
                    self.assertEqual(
                        check_android_mihomo_runtime_safety(repository),
                        [],
                    )

                    target = repository / relative
                    source = target.read_text(encoding="utf-8")
                    self.assertIn(old, source)
                    target.write_text(
                        source.replace(old, new, 1),
                        encoding="utf-8",
                    )

                    violations = check_android_mihomo_runtime_safety(repository)
                    self.assertTrue(
                        any(
                            expected_detail in violation.detail
                            for violation in violations
                        ),
                        [violation.detail for violation in violations],
                    )

    def test_android10_toybox_connect_only_probe_mutations_are_rejected(self) -> None:
        source_repository = Path(__file__).resolve().parents[2]
        root = "ui/flutter/android/app/src/androidTest/kotlin/app/netpilot/android"
        live_test = f"{root}/LiveClashMetaAndroidInstrumentedTest.kt"
        terminal_test = f"{root}/NetpilotVpnInstrumentedTest.kt"
        relatives = (
            "contracts/netpilot/v1/read_models.proto",
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "NetpilotVpnService.kt",
            live_test,
            terminal_test,
        )
        mutations = (
            (
                live_test,
                "toybox nc -w 15 -q 2",
                "toybox nc -z -w 15",
            ),
            (
                terminal_test,
                "toybox nc -w 5 -q 1 127.0.0.1",
                "toybox nc -z -w 5 127.0.0.1",
            ),
        )

        for relative, old, new in mutations:
            with self.subTest(relative=relative), tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for fixture_relative in relatives:
                    destination = repository / fixture_relative
                    destination.parent.mkdir(parents=True, exist_ok=True)
                    destination.write_text(
                        (source_repository / fixture_relative).read_text(encoding="utf-8"),
                        encoding="utf-8",
                    )
                self.assertEqual(check_android_mihomo_runtime_safety(repository), [])

                target = repository / relative
                source = target.read_text(encoding="utf-8")
                self.assertIn(old, source)
                target.write_text(source.replace(old, new, 1), encoding="utf-8")

                violations = check_android_mihomo_runtime_safety(repository)
                self.assertTrue(
                    any("Android 10 Toybox" in item.detail for item in violations),
                    [item.detail for item in violations],
                )

    def test_android_mihomo_stop_order_mutations_are_rejected(self) -> None:
        source_repository = Path(__file__).resolve().parents[2]
        relatives = (
            "contracts/netpilot/v1/read_models.proto",
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "NetpilotVpnService.kt",
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "AndroidCommandServerCoordinator.kt",
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "AndroidPlatformVpnServiceResourceController.kt",
        )

        def swap_after(
            source: str,
            anchor: str,
            first: str,
            second: str,
        ) -> str:
            anchor_offset = source.index(anchor)
            first_offset = source.index(first, anchor_offset)
            second_offset = source.index(second, first_offset + len(first))
            self.assertLess(first_offset, second_offset)
            return (
                source[:first_offset]
                + second
                + source[first_offset + len(first):second_offset]
                + first
                + source[second_offset + len(second):]
            )

        mutations = (
            (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidCommandServerCoordinator.kt",
                "override fun close()",
                "runCatching(stopTun)",
                "runCatching(shutdown)",
                "AndroidMihomoEngineRuntimeHandle.close",
            ),
            (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidCommandServerCoordinator.kt",
                "override fun close()",
                "runCatching(shutdown)",
                "detachPlatform(platformOwner)",
                "AndroidMihomoEngineRuntimeHandle.close",
            ),
            (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidPlatformVpnServiceResourceController.kt",
                "override fun release(owner:",
                "stopRuntimeMonitor(monitor)",
                "stopCommandServer(handle)",
                "durable native cleanup",
            ),
            (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidPlatformVpnServiceResourceController.kt",
                "override fun release(owner:",
                "stopCommandServer(handle)",
                "closeTunOwnerAndProveReleased(pendingTun)",
                "durable native cleanup",
            ),
            (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidPlatformVpnServiceResourceController.kt",
                "private fun cleanupFailedStart(",
                "stopRuntimeMonitor(monitor)",
                "stopCommandServer(handle)",
                "failed durable native start cleanup",
            ),
            (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidPlatformVpnServiceResourceController.kt",
                "private fun cleanupFailedStart(",
                "stopCommandServer(handle)",
                "closeTunOwnerAndProveReleased(pendingTun)",
                "failed durable native start cleanup",
            ),
        )
        for relative, anchor, first, second, expected_detail in mutations:
            with self.subTest(relative=relative, first=first, second=second):
                with tempfile.TemporaryDirectory() as directory:
                    repository = Path(directory)
                    for fixture_relative in relatives:
                        destination = repository / fixture_relative
                        destination.parent.mkdir(parents=True, exist_ok=True)
                        destination.write_text(
                            (source_repository / fixture_relative).read_text(
                                encoding="utf-8"
                            ),
                            encoding="utf-8",
                        )
                    self.assertEqual(
                        check_android_mihomo_runtime_safety(repository),
                        [],
                    )

                    target = repository / relative
                    target.write_text(
                        swap_after(
                            target.read_text(encoding="utf-8"),
                            anchor,
                            first,
                            second,
                        ),
                        encoding="utf-8",
                    )

                    violations = check_android_mihomo_runtime_safety(repository)

                    self.assertTrue(
                        any(
                            expected_detail in violation.detail
                            for violation in violations
                        ),
                        [violation.detail for violation in violations],
                    )

    def test_direct_physical_underlay_stop_mutation_is_rejected(self) -> None:
        source_repository = Path(__file__).resolve().parents[2]
        relatives = (
            "contracts/netpilot/v1/read_models.proto",
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "NetpilotVpnService.kt",
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "AndroidCommandServerCoordinator.kt",
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "AndroidPlatformVpnServiceResourceController.kt",
        )
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            for relative in relatives:
                destination = repository / relative
                destination.parent.mkdir(parents=True, exist_ok=True)
                destination.write_text(
                    (source_repository / relative).read_text(encoding="utf-8"),
                    encoding="utf-8",
                )
            self.assertEqual(check_android_mihomo_runtime_safety(repository), [])

            controller = repository / relatives[-1]
            source = controller.read_text(encoding="utf-8")
            anchor = "            retainCleanupEvidence(owner)\n"
            self.assertIn(anchor, source)
            controller.write_text(
                source.replace(
                    anchor,
                    anchor + "            physicalUnderlayRuntime.stop()\n",
                    1,
                ),
                encoding="utf-8",
            )

            violations = check_android_mihomo_runtime_safety(repository)

            self.assertTrue(
                any(
                    "physical underlay Stop must only be injected"
                    in violation.detail
                    for violation in violations
                ),
                [violation.detail for violation in violations],
            )

    def test_atomic_op218_bundle_boundary_mutations_are_rejected(self) -> None:
        source_repository = Path(__file__).resolve().parents[2]
        relatives = (
            "contracts/netpilot/v1/read_models.proto",
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "AndroidVpnDataPlaneDiagnosticsCollector.kt",
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "AndroidVpnProcessController.kt",
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "NetpilotVpnService.kt",
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "AndroidPlatformVpnServiceResourceController.kt",
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "AndroidActivityDiagnosticSnapshots.kt",
        )
        mutations = (
            (
                relatives[0],
                "AndroidVpnServiceDiagnosticsBinding service_binding = 17;",
                "AndroidVpnServiceDiagnosticsBinding service_binding = 18;",
            ),
            (
                relatives[1],
                "AndroidVpnProcessController.dataPlaneEvidenceBundle()",
                "AndroidVpnProcessController.nativeRuntimeResourceEvidence()",
            ),
            (
                relatives[2],
                "state.captureActiveOwner { service, lease ->",
                "activeService?.let { service ->",
            ),
            (
                relatives[4],
                "physicalUnderlay = network,",
                "physicalUnderlay = networkMonitorState(),",
            ),
            (
                relatives[5],
                "resources.networkMonitorRunning == physicalUnderlay.running",
                "resources.networkMonitorRunning != physicalUnderlay.running",
            ),
        )
        for relative, old, new in mutations:
            with self.subTest(relative=relative, marker=old):
                with tempfile.TemporaryDirectory() as directory:
                    repository = Path(directory)
                    for fixture_relative in relatives:
                        destination = repository / fixture_relative
                        destination.parent.mkdir(parents=True, exist_ok=True)
                        destination.write_text(
                            (source_repository / fixture_relative).read_text(
                                encoding="utf-8"
                            ),
                            encoding="utf-8",
                        )
                    self.assertEqual(
                        check_android_mihomo_runtime_safety(repository),
                        [],
                    )

                    target = repository / relative
                    source = target.read_text(encoding="utf-8")
                    self.assertIn(old, source)
                    target.write_text(
                        source.replace(old, new, 1),
                        encoding="utf-8",
                    )

                    violations = check_android_mihomo_runtime_safety(repository)

                    self.assertTrue(
                        violations,
                        f"mutation unexpectedly passed: {relative} / {old}",
                    )

    def test_executable_mihomo_projection_controller_contract_mutations_are_rejected(
        self,
    ) -> None:
        source_repository = Path(__file__).resolve().parents[2]
        relative_root = (
            "ui/flutter/android/app/src/androidTest/kotlin/app/netpilot/android"
        )
        files = (
            "ExecutableMihomoArtifactTestContract.kt",
            "NotificationStopProcessDeathSeedInstrumentedTest.kt",
            "NativeRuntimeProcessDeathSeedInstrumentedTest.kt",
            "NetpilotVpnInstrumentedTest.kt",
        )
        checker_dependencies = (
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "NetpilotVpnService.kt",
            "contracts/netpilot/v1/read_models.proto",
        )
        mutations = (
            (
                "ExecutableMihomoArtifactTestContract.kt",
                '"127.0.0.1:$expectedPort"',
                '"0.0.0.0:$expectedPort"',
            ),
            (
                "NotificationStopProcessDeathSeedInstrumentedTest.kt",
                "controllerSecret = EXECUTABLE_MIHOMO_TEST_CONTROLLER_SECRET",
                'controllerSecret = ""',
            ),
            (
                "NotificationStopProcessDeathSeedInstrumentedTest.kt",
                """        val production = ProductionControlV1ConnectedTestClient(context)
        val source = instrumentation.context.assets.open(FIXTURE_ASSET)
            .bufferedReader(Charsets.UTF_8)
            .use { it.readText() }
        val profileID = CoreControlV1ConnectedTestClient(context)
            .saveProfile(SOURCE_NAME, source)
            .profileId
        val runtime = TypedRuntimeTestClient(context)""",
                """        val source = instrumentation.context.assets.open(FIXTURE_ASSET)
            .bufferedReader(Charsets.UTF_8)
            .use { it.readText() }
        val profileID = CoreControlV1ConnectedTestClient(context)
            .saveProfile(SOURCE_NAME, source)
            .profileId
        val runtime = TypedRuntimeTestClient(context)
        val production = ProductionControlV1ConnectedTestClient(context)""",
            ),
            (
                "NativeRuntimeProcessDeathSeedInstrumentedTest.kt",
                "expectedSecret = EXECUTABLE_MIHOMO_TEST_CONTROLLER_SECRET",
                'expectedSecret = ""',
            ),
            (
                "NetpilotVpnInstrumentedTest.kt",
                "assertExecutableMihomoControllerContract(",
                "assertExecutableMihomoProjectionOnly(",
            ),
        )
        for filename, old, new in mutations:
            with self.subTest(filename=filename, marker=old):
                with tempfile.TemporaryDirectory() as directory:
                    repository = Path(directory)
                    target_root = repository / relative_root
                    target_root.mkdir(parents=True, exist_ok=True)
                    for fixture_name in files:
                        source_path = source_repository / relative_root / fixture_name
                        (target_root / fixture_name).write_text(
                            source_path.read_text(encoding="utf-8"),
                            encoding="utf-8",
                        )
                    for relative in checker_dependencies:
                        target = repository / relative
                        target.parent.mkdir(parents=True, exist_ok=True)
                        target.write_text(
                            (source_repository / relative).read_text(encoding="utf-8"),
                            encoding="utf-8",
                        )
                    self.assertEqual(check_android_mihomo_runtime_safety(repository), [])

                    target = target_root / filename
                    source = target.read_text(encoding="utf-8")
                    self.assertIn(old, source)
                    target.write_text(source.replace(old, new, 1), encoding="utf-8")

                    violations = check_android_mihomo_runtime_safety(repository)

                    self.assertTrue(
                        any(
                            "executable Mihomo" in violation.detail
                            for violation in violations
                        ),
                        [violation.detail for violation in violations],
                    )

    def test_process_outbox_execution_owner_mutation_is_rejected(self) -> None:
        source_repository = Path(__file__).resolve().parents[2]
        relatives = (
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "AndroidPlatformStateProcessRuntime.kt",
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "AndroidPlatformPermissionReadyRescanOwner.kt",
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "AndroidPlatformProcessOutboxExecutionOwner.kt",
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "AndroidPlatformAsyncOutboxClaimWorker.kt",
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "AndroidPlatformDurableOutboxReconciliationScheduler.kt",
        )
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            for relative in relatives:
                destination = repository / relative
                destination.parent.mkdir(parents=True, exist_ok=True)
                destination.write_text(
                    (source_repository / relative).read_text(encoding="utf-8"),
                    encoding="utf-8",
                )

            self.assertEqual(check_android_process_async_permission_rescan_owner(repository), [])

            owner = repository / relatives[2]
            owner.write_text(
                owner.read_text(encoding="utf-8").replace(
                    "maxLiveRetiredLanes = MAX_LIVE_RETIRED_LANES",
                    "maxLiveRetiredLanes = 99",
                    1,
                ),
                encoding="utf-8",
            )
            violations = check_android_process_async_permission_rescan_owner(repository)
            self.assertTrue(any("MAX_LIVE_RETIRED_LANES" in item.detail for item in violations))

    def test_android_activity_async_owner_mutations_are_rejected(self) -> None:
        source_repository = Path(__file__).resolve().parents[2]
        relatives = {
            "owner": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidActivityAsyncOwner.kt"
            ),
            "lanes": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidBoundedAsyncLanes.kt"
            ),
            "permission": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidPlatformActivityVpnPermissionLifecycleCoordinator.kt"
            ),
            "telemetry": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/UiTelemetrySink.kt"
            ),
            "composition": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidMainActivityComposition.kt"
            ),
            "diagnostics": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidActivityDiagnostics.kt"
            ),
        }
        mutations = (
            (
                "owner",
                "AndroidActivityAsyncTerminalKind.StartDeadlineExceeded",
                "AndroidActivityAsyncTerminalKind.ActionFailed",
                "StartDeadlineExceeded",
            ),
            (
                "owner",
                "execution.recoverAfterNeverStartedTask(task)",
                "execution.remove(task)",
                "recoverAfterNeverStartedTask",
            ),
            (
                "owner",
                "execution.recoverAfterUnresponsiveTask(task)",
                "execution.taskFinished(task)",
                "recoverAfterUnresponsiveTask",
            ),
            (
                "owner",
                "state = AndroidActivityAsyncOwnerState.Poisoned",
                "state = AndroidActivityAsyncOwnerState.Open",
                "Poisoned",
            ),
            (
                "permission",
                "session.activeClaim == claim",
                "session.generation == generation",
                "activeClaim == claim",
            ),
            (
                "telemetry",
                "private var activeDrainTicket: AndroidActivityAsyncTicket?",
                "private var activeDrainTicket: Any?",
                "activeDrainTicket",
            ),
            (
                "composition",
                "closeVpnPermissionLifecycle = vpnPermissionLifecycle::close",
                "vpnPermissionExecutor = Executors.newSingleThreadScheduledExecutor()",
                "closeVpnPermissionLifecycle",
            ),
            (
                "diagnostics",
                "telemetryLane.snapshot()",
                "telemetryLane.asyncStatusMap()",
                "telemetryLane.snapshot",
            ),
            (
                "telemetry",
                "internal fun snapshot(): AndroidActivityAsyncOwnerSnapshot",
                "internal fun asyncStatusMap(): Map<String, Any?>",
                "snapshot",
            ),
        )
        for target_name, old, new, expected in mutations:
            with self.subTest(target=target_name, marker=old):
                with tempfile.TemporaryDirectory() as directory:
                    repository = Path(directory)
                    fixture: dict[str, Path] = {}
                    for name, relative in relatives.items():
                        target = repository / relative
                        target.parent.mkdir(parents=True, exist_ok=True)
                        target.write_text(
                            (source_repository / relative).read_text(encoding="utf-8"),
                            encoding="utf-8",
                        )
                        fixture[name] = target
                    self.assertEqual(check_android_activity_async_owners(repository), [])
                    target = fixture[target_name]
                    source = target.read_text(encoding="utf-8")
                    self.assertIn(old, source)
                    target.write_text(source.replace(old, new), encoding="utf-8")

                    violations = check_android_activity_async_owners(repository)

                    self.assertTrue(
                        any(expected in violation.detail for violation in violations),
                        [violation.detail for violation in violations],
                    )

    def test_tunnel_transition_owner_mutations_are_rejected(self) -> None:
        source_repository = Path(__file__).resolve().parents[2]
        relatives = {
            "actor": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidTunnelTransitionActor.kt"
            ),
            "service": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "NetpilotVpnService.kt"
            ),
            "watchdog": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidPlatformDurableRecoveryDeadlineWatchdog.kt"
            ),
            "controller": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidVpnProcessController.kt"
            ),
        }
        mutations = (
            (
                "actor",
                "AndroidBoundedReplaceableExecutionLane(",
                "Executors.newSingleThreadExecutor(",
                "unbounded or blocking actor",
            ),
            (
                "service",
                "onAcceptedFailure = { terminal ->",
                "acceptedFailure = { terminal ->",
                "accepted-never-run",
            ),
            (
                "actor",
                "saturatedAdd(runningTimeoutMs, SERIAL_HANDOFF_GRACE_MS)",
                "runningTimeoutMs",
                "SERIAL_HANDOFF_GRACE_MS",
            ),
            (
                "actor",
                "scheduleDeadline(remainingUntil(task.totalDeadlineElapsedMs))",
                "scheduleDeadline(runningTimeoutMs)",
                "actual start",
            ),
            (
                "actor",
                "execution.recoverAfterUnresponsiveTask(runningEffect.task)",
                "execution.taskFinished(runningEffect.task)",
                "retire the stuck lane",
            ),
            (
                "actor",
                "override fun isRunning(): Boolean = synchronized(owner.lock)",
                "override fun isRunning(): Boolean = false.also",
                "isRunning",
            ),
            (
                "actor",
                "onAcceptedFailure: (AndroidTunnelTransitionTerminal) -> Unit,",
                "onAcceptedFailure: (AndroidTunnelTransitionTerminal) -> Unit = {},",
                "must not default away",
            ),
        )
        for target_name, old, new, expected in mutations:
            with self.subTest(target=target_name, mutation=old):
                with tempfile.TemporaryDirectory() as directory:
                    repository = Path(directory)
                    fixture: dict[str, Path] = {}
                    for name, relative in relatives.items():
                        target = repository / relative
                        target.parent.mkdir(parents=True, exist_ok=True)
                        target.write_text(
                            (source_repository / relative).read_text(encoding="utf-8"),
                            encoding="utf-8",
                        )
                        fixture[name] = target
                    self.assertEqual(check_android_tunnel_transition_owner(repository), [])
                    target = fixture[target_name]
                    original = target.read_text(encoding="utf-8")
                    self.assertIn(old, original)
                    target.write_text(original.replace(old, new, 1), encoding="utf-8")

                    violations = check_android_tunnel_transition_owner(repository)

                self.assertTrue(
                    any(expected in violation.detail for violation in violations),
                    [violation.detail for violation in violations],
                )

    def test_rejects_core_dependency_on_appservice(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / "internal/model/model.go"
            source.parent.mkdir(parents=True)
            source.write_text(
                'package model\n\nimport "github.com/seanbao/netpilot/internal/appservice"\n',
                encoding="utf-8",
            )

            violations = check_go_layers(repository)

        self.assertEqual(len(violations), 1)
        self.assertIn("must not import internal/appservice", violations[0].detail)

    def test_new_core_package_requires_an_explicit_layer_rule(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / "internal/compiler/newengine/compiler.go"
            source.parent.mkdir(parents=True)
            source.write_text("package newengine\n", encoding="utf-8")

            violations = check_go_layers(repository)

        self.assertEqual(len(violations), 1)
        self.assertIn("no declared architecture-layer rule", violations[0].detail)

    def test_catalog_and_dns_layers_allow_typed_composition_but_not_native_core_imports(self) -> None:
        allowed = {
            "internal/appservice": ["internal/dnsevidence", "internal/rulerepair"],
            "internal/controlv1": ["internal/dnsevidence", "internal/rulerepair"],
            "internal/runtimecatalog": ["internal/appservice", "internal/routing", "internal/rulerepair"],
            "internal/rulerepair": ["internal/routing"],
            "internal/targetverify": ["internal/routing"],
            "mobile/netpilot": ["internal/runtimecatalog", "mobile/mihomo"],
        }
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            for package, dependencies in allowed.items():
                source = repository / package / "boundary.go"
                source.parent.mkdir(parents=True)
                source.write_text('package boundary\n\nimport (\n' + ''.join(
                    f' "github.com/seanbao/netpilot/{dependency}"\n' for dependency in dependencies
                ) + ')\n')
            self.assertEqual([], check_go_layers(repository))
            for package, dependency in (
                ("internal/appservice", "mobile/mihomo"),
                ("internal/appservice", "internal/runtimecatalog"),
                ("internal/controlv1", "mobile/mihomo"),
                ("internal/dnsevidence", "internal/appservice"),
                ("internal/dnsevidence", "mobile/mihomo"),
                ("internal/runtimecatalog", "mobile/mihomo"),
                ("internal/rulerepair", "internal/appservice"),
                ("internal/rulerepair", "internal/targetverify"),
                ("internal/rulerepair", "internal/runtimecatalog"),
                ("internal/rulerepair", "mobile/mihomo"),
                ("internal/targetverify", "internal/rulerepair"),
                ("internal/targetverify", "internal/appservice"),
                ("internal/targetverify", "mobile/mihomo"),
            ):
                with self.subTest(package=package, dependency=dependency):
                    source = repository / package / "bad.go"
                    source.parent.mkdir(parents=True, exist_ok=True)
                    source.write_text(f'package boundary\nimport "github.com/seanbao/netpilot/{dependency}"\n')
                    violations = check_go_layers(repository)
                    self.assertTrue(any(v.path == source and 'must not import' in v.detail for v in violations))
                    source.unlink()

    def test_new_dns_or_catalog_subpackages_need_explicit_layer_rules(self) -> None:
        for package in ("internal/dnsevidence/newsource", "internal/runtimecatalog/newtransport", "internal/rulerepair/newpolicy", "internal/targetverify/newtransport"):
            with self.subTest(package=package), tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                source = repository / package / "boundary.go"
                source.parent.mkdir(parents=True)
                source.write_text('package boundary\n')
                self.assertTrue(any('no declared architecture-layer rule' in v.detail for v in check_go_layers(repository)))

    def test_tunnel_artifact_compiler_rejects_embedded_host_defaults(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            compiler = repository / "internal/compiler/mihomo/compiler.go"
            compiler.parent.mkdir(parents=True)
            compiler.write_text(
                "options.HostExecutionCapability.Validate()\n"
                "applyHostTunnelOverlay(out, options.HostExecutionCapability)\n"
                'tun["enable"] = false\n'
                'tun["auto-route"] = false\n'
                'delete(tun, "file-descriptor")\n'
                'const hiddenDefault = "172.19.0.1/30"\n',
                encoding="utf-8",
            )

            violations = check_tunnel_artifact_host_execution_boundary(repository)

        self.assertTrue(
            any("must not embed a Host execution default" in item.detail for item in violations),
            [item.detail for item in violations],
        )

    def test_tunnel_artifact_client_requires_exact_capability_echo(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            client = repository / "ui/flutter/lib/bridge/control_v1_client.dart"
            client.parent.mkdir(parents=True)
            client.write_text(
                "negotiated.tunnelArtifactHostExecutionCapability.clone()\n"
                "hostExecutionCapability: hostExecutionCapability\n",
                encoding="utf-8",
            )

            violations = check_tunnel_artifact_host_execution_boundary(repository)

        self.assertTrue(
            any("equalTunnelArtifactHostExecutionCapabilities(" in item.detail for item in violations),
            [item.detail for item in violations],
        )

    def test_android_durable_recovery_takeover_fixture_is_complete(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            self._write_durable_recovery_takeover_markers(repository)

            violations = check_android_durable_recovery_takeover(repository)

        self.assertEqual(violations, [])

    def test_android_durable_recovery_rejects_duplicate_mutable_owner_state(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            _, _, service, _ = self._write_durable_recovery_takeover_markers(repository)
            start_owner = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidVpnServiceDurableRecoveryStartOwner.kt"
            )
            start_owner.write_text(
                "class AndroidVpnServiceDurableRecoveryStartSession {\n"
                "  var latestStartId: Int = 1\n"
                "}\n"
                "/** Result of joining a recovery callback */\n"
                + start_owner.read_text(encoding="utf-8"),
                encoding="utf-8",
            )
            service.write_text(
                service.read_text(encoding="utf-8")
                + "private val durableRecoveryStandbyGeneration = AtomicLong()\n",
                encoding="utf-8",
            )

            violations = check_android_durable_recovery_takeover(repository)

        details = [item.detail for item in violations]
        self.assertTrue(any("latest start ID" in detail for detail in details), details)
        self.assertTrue(any("duplicate state" in detail for detail in details), details)

    def test_android_direct_deadline_watchdog_rejects_shared_component_and_late_rearm(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            android = repository / "ui/flutter/android/app/src/main/kotlin/app/netpilot/android"
            android.mkdir(parents=True, exist_ok=True)
            wake = android / "AndroidPlatformDurableRecoveryWake.kt"
            wake.write_text(
                "class AndroidWorkManagerDurableRecoveryWakeScheduler {\n"
                "  override fun arm(request: Request) {\n"
                "    armSafetyNet()\n"
                "    deadlineArmPort.arm()\n"
                "    AndroidPlatformDurableRecoveryWakeWorkRequestFactory.exactEffect(request)\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            deadline = android / "AndroidPlatformDurableRecoveryDeadlineWatchdog.kt"
            deadline.write_text(
                "jobID = 0x4e50_0101\n"
                "jobID = 0x4e50_0102\n"
                ".setMinimumLatency(request.delayMs)\n"
                ".setOverrideDeadline(request.delayMs)\n"
                "slot = slot.alternate()\n"
                "baton = baton.copy(ordinal = baton.ordinal + 1L)\n"
                "when (slot) {\n"
                "  AndroidPlatformDurableRecoveryDeadlineSlot.A -> "
                "AndroidPlatformDurableRecoveryDeadlineJobServiceB::class.java\n"
                "  AndroidPlatformDurableRecoveryDeadlineSlot.B -> "
                "AndroidPlatformDurableRecoveryDeadlineJobServiceB::class.java\n"
                "}\n"
                "val extras = PersistableBundle().apply { putString(token) }\n"
                "val job = JobInfo.Builder()\n"
                "final override fun onStartJob(params: Params) {\n"
                "  acquiredOrNull()\n"
                "  acceptAndRearm()\n"
                "}\n"
                "class AndroidPlatformDurableRecoveryDeadlineJobServiceA : Base()\n"
                "class AndroidPlatformDurableRecoveryDeadlineJobServiceB : Base()\n",
                encoding="utf-8",
            )
            manifest = repository / "ui/flutter/android/app/src/main/AndroidManifest.xml"
            manifest.parent.mkdir(parents=True, exist_ok=True)
            manifest.write_text(
                '<manifest xmlns:android="http://schemas.android.com/apk/res/android">'
                '<application>'
                '<service android:name=".AndroidPlatformDurableRecoveryDeadlineJobServiceA" '
                'android:permission="android.permission.BIND_JOB_SERVICE" android:exported="true" />'
                '<service android:name=".AndroidPlatformDurableRecoveryDeadlineJobServiceB" '
                'android:permission="android.permission.BIND_JOB_SERVICE" android:exported="true" />'
                '</application></manifest>',
                encoding="utf-8",
            )

            violations = check_android_durable_recovery_deadline_watchdog(repository)

        details = [item.detail for item in violations]
        self.assertTrue(any("slot A must bind its own" in detail for detail in details), details)
        self.assertTrue(any("must rearm before" in detail for detail in details), details)

    def test_android_direct_deadline_watchdog_requires_persisted_jobs_and_boot_permission(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            android = repository / "ui/flutter/android/app/src/main/kotlin/app/netpilot/android"
            android.mkdir(parents=True, exist_ok=True)
            (android / "AndroidPlatformDurableRecoveryDeadlineWatchdog.kt").write_text(
                "val job = JobInfo.Builder(request.slot.jobID, component)\n"
                "  .setMinimumLatency(request.delayMs)\n"
                "  .setOverrideDeadline(request.delayMs)\n"
                "  .build()\n",
                encoding="utf-8",
            )
            manifest = repository / "ui/flutter/android/app/src/main/AndroidManifest.xml"
            manifest.parent.mkdir(parents=True, exist_ok=True)
            manifest.write_text(
                '<manifest xmlns:android="http://schemas.android.com/apk/res/android">'
                "<application />"
                "</manifest>",
                encoding="utf-8",
            )

            violations = check_android_durable_recovery_deadline_watchdog(repository)

        details = [item.detail for item in violations]
        self.assertTrue(any("must persist across reboot" in detail for detail in details), details)
        self.assertTrue(any("RECEIVE_BOOT_COMPLETED" in detail for detail in details), details)

    def test_android_direct_deadline_takeover_rejects_unbounded_or_unsupervised_owner(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            android = repository / "ui/flutter/android/app/src/main/kotlin/app/netpilot/android"
            android.mkdir(parents=True, exist_ok=True)
            (android / "AndroidPlatformDurableRecoveryDeadlineWatchdog.kt").write_text(
                "val recoveryTakeoverExecutor = Executors.newFixedThreadPool(2)\n",
                encoding="utf-8",
            )
            (android / "AndroidPlatformDurableRecoveryDeadlineTakeoverOwner.kt").write_text(
                "val executor = Executors.newFixedThreadPool(2)\n"
                "const val DEFAULT_CAPACITY = 2\n",
                encoding="utf-8",
            )

            violations = check_android_durable_recovery_deadline_watchdog(repository)

        details = [item.detail for item in violations]
        self.assertTrue(
            any("must not restore an unbounded executor" in detail for detail in details),
            details,
        )
        self.assertTrue(
            any("takeover owner must remain bounded" in detail for detail in details),
            details,
        )
        self.assertTrue(
            any("RunningTimedOutOutcomeUnknown" in detail for detail in details),
            details,
        )
        self.assertTrue(
            any("recoverAfterUnresponsiveTask" in detail for detail in details),
            details,
        )
        self.assertTrue(
            any("action failure must poison" in detail for detail in details),
            details,
        )

    def test_android_direct_recovery_workmanager_barrier_mutations_are_rejected(self) -> None:
        mutations = (
            (
                "deadline",
                "WorkManager.isInitialized()",
                "direct deadline watchdog is missing WorkManager.isInitialized()",
            ),
            (
                "deadline",
                "AndroidPlatformDurableRecoveryTakeoverBarrierPolicy.decide(terminal.kind)",
                "direct deadline watchdog is missing "
                "AndroidPlatformDurableRecoveryTakeoverBarrierPolicy.decide(terminal.kind)",
            ),
            (
                "deadline",
                "local barrier expiry callback was rejected; ",
                "direct deadline watchdog is missing local barrier expiry callback was rejected; ",
            ),
            (
                "deadline",
                "recovery Service launch not admitted",
                "direct deadline watchdog is missing recovery Service launch not admitted",
            ),
            (
                "deadline",
                "obligation.leaseOwner == currentLeaseOwner",
                "direct deadline watchdog is missing obligation.leaseOwner == currentLeaseOwner",
            ),
            (
                "deadline",
                "android.os.Process.killProcess(android.os.Process.myPid())",
                "direct deadline watchdog is missing "
                "android.os.Process.killProcess(android.os.Process.myPid())",
            ),
            (
                "deadline",
                "jobFinished(params, false)\n                        "
                "AndroidPlatformDurableRecoveryCurrentProcessReplacement.replace()",
                "direct deadline watchdog is missing "
                "jobFinished(params, false)\n                        "
                "AndroidPlatformDurableRecoveryCurrentProcessReplacement.replace()",
            ),
            (
                "takeover_barrier_policy",
                "AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.NotAcknowledged,",
                "direct recovery takeover barrier policy is missing "
                "AndroidPlatformDurableRecoveryDeadlineTakeoverTerminalKind.NotAcknowledged",
            ),
            (
                "deadline",
                "try {\n                launchRecoveryServiceWithColdProcessPriority()\n"
                "            } finally {",
                "exact rolling-rearm settlement must finish the Job with backoff",
            ),
            (
                "deadline_takeover_owner",
                "queueCapacity = 1",
                "direct deadline takeover owner is missing queueCapacity = 1",
            ),
            (
                "deadline_takeover_owner",
                "actionFailureCount += 1\n                poisonOwnerLocked()",
                "outcome-unknown takeover action failure must poison",
            ),
            (
                "deadline_takeover_owner",
                "lateCompletionCount += 1",
                "direct deadline takeover owner is missing lateCompletionCount += 1",
            ),
            (
                "barrier_owner",
                ".directRecoveryFallback(applicationContext)",
                "production direct recovery barrier is missing "
                ".directRecoveryFallback(applicationContext)",
            ),
            (
                "barrier_owner",
                "WorkManager.getInstance(applicationContext)",
                "production direct recovery barrier is missing "
                "WorkManager.getInstance(applicationContext)",
            ),
            (
                "barrier_owner",
                "AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull() == null",
                "production direct recovery barrier is missing "
                "AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull() == null",
            ),
            (
                "barrier",
                "ownsServiceLaunch = true",
                "direct recovery barrier is missing ownsServiceLaunch = true",
            ),
            (
                "barrier",
                "private val maxDeferredCallbacks: Int = MAX_DEFERRED_CALLBACKS",
                "direct recovery barrier is missing private val maxDeferredCallbacks: Int = "
                "MAX_DEFERRED_CALLBACKS",
            ),
            (
                "barrier",
                "fun deferCoalescingIfActive(",
                "direct recovery barrier is missing fun deferCoalescingIfActive(",
            ),
            (
                "barrier",
                "deferred.removeAll { entry -> entry.key != null }",
                "direct recovery barrier is missing deferred.removeAll { entry -> entry.key != null }",
            ),
            (
                "barrier",
                "deferred += DeferredCallback(key = null) { _ -> onCapacityOverflow() }",
                "direct recovery barrier is missing deferred += DeferredCallback(key = null) "
                "{ _ -> onCapacityOverflow() }",
            ),
            (
                "barrier",
                "const val MAX_DEFERRED_CALLBACKS = 1_024",
                "direct recovery barrier is missing const val MAX_DEFERRED_CALLBACKS = 1_024",
            ),
            (
                "wake",
                "coalescingKey = AndroidPlatformDirectRecoveryWorkManagerDeferralKey(\n"
                "                AndroidPlatformDurableRecoveryWakeWorkIdentity.OWNER_FREE_WORK_NAME,\n"
                "            ),\n"
                "            onCapacityOverflow = ::armWorkManagerForRetainedNativeEffects,",
                "retained-native arm must bind its typed WorkManager coalescing key",
            ),
            (
                "wake",
                "onCapacityOverflow = ::armWorkManagerForAllNativeEffects,\n"
                "        )\n"
                "    }\n\n"
                "    private fun armWorkManagerForExactEffect",
                "all durable recovery WorkManager arms must fail over to one Authority-wide scan",
            ),
            (
                "wake",
                "private const val MAX_RUNS = 5",
                "durable recovery Worker bounded failure policy is missing private const val "
                "MAX_RUNS = 5",
            ),
            (
                "wake",
                "is Error -> AndroidPlatformDurableRecoveryWakeFailureDisposition.Rethrow",
                "durable recovery Worker bounded failure policy is missing is Error -> "
                "AndroidPlatformDurableRecoveryWakeFailureDisposition.Rethrow",
            ),
            (
                "barrier",
                "fun isExpiredAt(nowMonotonicMs: Long)",
                "direct recovery barrier is missing fun isExpiredAt(nowMonotonicMs: Long)",
            ),
            (
                "barrier",
                "if (!barrier.isExpiredAt(nowMonotonicMs)) return false",
                "direct recovery barrier is missing "
                "if (!barrier.isExpiredAt(nowMonotonicMs)) return false",
            ),
            (
                "barrier",
                "Phase.Releasing,\n            -> null",
                "direct recovery barrier is missing Phase.Releasing,",
            ),
            (
                "barrier",
                "if (!canActivate(context)) return@synchronized null",
                "direct recovery barrier is missing if (!canActivate(context))",
            ),
            (
                "barrier",
                "if (acquireWorkManagerOpeningIfDirectInactive())",
                "direct recovery barrier is missing "
                "if (acquireWorkManagerOpeningIfDirectInactive())",
            ),
            (
                "barrier",
                "initializeWorkManager(lease.context)",
                "direct recovery barrier is missing initializeWorkManager(lease.context)",
            ),
            (
                "barrier",
                "const val MAX_ATTEMPTS = 2",
                "direct recovery barrier is missing const val MAX_ATTEMPTS = 2",
            ),
            (
                "barrier",
                "if (submissionPending) return@synchronized RequestAdmission.Rejected",
                "direct recovery barrier is missing if (submissionPending) "
                "return@synchronized RequestAdmission.Rejected",
            ),
            (
                "barrier",
                "class AndroidPlatformDirectRecoveryReleaseAsyncOwner(",
                "direct recovery barrier is missing class "
                "AndroidPlatformDirectRecoveryReleaseAsyncOwner(",
            ),
            (
                "barrier",
                "execution.recoverAfterNeverStartedTask(",
                "direct recovery barrier is missing "
                "execution.recoverAfterNeverStartedTask(",
            ),
            (
                "barrier",
                "dispatcher.dispatch(",
                "direct recovery barrier is missing dispatcher.dispatch(",
            ),
            (
                "barrier_owner",
                "return releaseOwner.dispatch(name, onAcceptedFailure, action)",
                "production direct recovery barrier is missing "
                "return releaseOwner.dispatch(name, onAcceptedFailure, action)",
            ),
            (
                "bounded_async_lanes",
                "fun recoverAfterNeverStartedTask(",
                "bounded async lane cannot rotate after accepted-never-run",
            ),
            (
                "process_runtime",
                "AndroidNetpilotDirectRecoveryWorkManagerBarrier.resolveTerminalSafely()",
                "native terminal must release direct recovery barrier",
            ),
            (
                "process_runtime",
                "direct recovery terminal Authority snapshot failed; barrier remains closed",
                "native terminal must release direct recovery barrier",
            ),
        )
        for target_name, deleted_behavior, expected in mutations:
            with (
                self.subTest(target=target_name),
                tempfile.TemporaryDirectory() as directory,
            ):
                repository = Path(directory)
                fixture = self._copy_direct_recovery_workmanager_barrier_fixture(repository)
                self.assertEqual(check_android_durable_recovery_deadline_watchdog(repository), [])

                target = fixture[target_name]
                source = target.read_text(encoding="utf-8")
                self.assertEqual(source.count(deleted_behavior), 1)
                target.write_text(
                    source.replace(deleted_behavior, "", 1),
                    encoding="utf-8",
                )

                violations = check_android_durable_recovery_deadline_watchdog(repository)

                self.assertTrue(
                    any(expected in item.detail for item in violations),
                    [item.detail for item in violations],
                )

    def test_android_direct_recovery_bounded_barrier_and_worker_mutations_are_rejected(
        self,
    ) -> None:
        exact_arm_contract = (
            "coalescingKey = AndroidPlatformDirectRecoveryWorkManagerDeferralKey(\n"
            "                AndroidPlatformDurableRecoveryWakeWorkIdentity"
            ".effectWorkName(request.effectID),\n"
            "            ),\n"
            "            onCapacityOverflow = ::armWorkManagerForAllNativeEffects"
        )
        owner_free_arm_contract = (
            "coalescingKey = AndroidPlatformDirectRecoveryWorkManagerDeferralKey(\n"
            "                AndroidPlatformDurableRecoveryWakeWorkIdentity"
            ".OWNER_FREE_WORK_NAME,\n"
            "            ),\n"
            "            onCapacityOverflow = ::armWorkManagerForAllNativeEffects"
        )
        retained_arm_contract = (
            "coalescingKey = AndroidPlatformDirectRecoveryWorkManagerDeferralKey(\n"
            "                AndroidPlatformDurableRecoveryWakeWorkIdentity"
            ".OWNER_FREE_WORK_NAME,\n"
            "            ),\n"
            "            onCapacityOverflow = ::armWorkManagerForRetainedNativeEffects"
        )
        decision_cache_arm_contract = (
            "coalescingKey = AndroidPlatformDirectRecoveryWorkManagerDeferralKey(\n"
            "                AndroidPlatformDurableRecoveryWakeWorkIdentity\n"
            "                    .decisionCacheExpiryWorkName(request),\n"
            "            ),\n"
            "            onCapacityOverflow = ::armWorkManagerForAllNativeEffects"
        )
        result_for_failure_policy_call = (
            "val disposition = AndroidPlatformDurableRecoveryWakeFailurePolicy.decide(\n"
            "            failure,\n"
            "            runAttemptCount,\n"
            "        )"
        )
        mutations = (
            (
                "barrier",
                "deferred[existingIndex] = wrapped",
                "deferred += wrapped",
                "duplicate keyed deferrals must replace in place",
            ),
            (
                "barrier",
                "if (deferred.size < maxDeferredCallbacks) {",
                "if (deferred.size <= maxDeferredCallbacks) {",
                "keyed callback capacity must use a strict upper bound",
            ),
            (
                "barrier",
                "deferred.removeAll { entry -> entry.key != null }",
                "deferred.removeAll { entry -> entry.key == null }",
                "capacity overflow must collapse keyed callbacks to one broad scan",
            ),
            (
                "barrier",
                "if (capacityOverflowed) return@synchronized true",
                "if (false) return@synchronized true",
                "capacity overflow must collapse keyed callbacks to one broad scan",
            ),
            (
                "barrier",
                "deferred += DeferredCallback(key = null) { _ -> onCapacityOverflow() }",
                "deferred += DeferredCallback(key = null) { _ -> callback() }",
                "capacity overflow must collapse keyed callbacks to one broad scan",
            ),
            (
                "barrier",
                "drainingRelease = null\n                    capacityOverflowed = false",
                "drainingRelease = null\n                    capacityOverflowed = true",
                "overflow state must reset after the deferred drain empties",
            ),
            (
                "barrier",
                "if (deferred.size >= maxDeferredCallbacks) {\n"
                "            throw RejectedExecutionException(\n"
                "                \"direct recovery WorkManager barrier callback capacity "
                "is exhausted\",",
                "if (deferred.size > maxDeferredCallbacks) {\n"
                "            throw RejectedExecutionException(\n"
                "                \"direct recovery WorkManager barrier callback capacity "
                "is exhausted\",",
                "unkeyed callbacks must reject at capacity",
            ),
            (
                "wake",
                exact_arm_contract,
                exact_arm_contract.replace(
                    ".effectWorkName(request.effectID)",
                    ".OWNER_FREE_WORK_NAME",
                ),
                "exact arm must bind its typed WorkManager coalescing key",
            ),
            (
                "wake",
                exact_arm_contract,
                exact_arm_contract.replace(
                    "onCapacityOverflow = ::armWorkManagerForAllNativeEffects",
                    "onCapacityOverflow = deferred",
                ),
                "exact arm must bind the Authority-wide capacity fallback",
            ),
            (
                "wake",
                owner_free_arm_contract,
                owner_free_arm_contract.replace(
                    ".OWNER_FREE_WORK_NAME",
                    ".effectWorkName(request.effectID)",
                ),
                "owner-free arm must bind its typed WorkManager coalescing key",
            ),
            (
                "wake",
                owner_free_arm_contract,
                owner_free_arm_contract.replace(
                    "onCapacityOverflow = ::armWorkManagerForAllNativeEffects",
                    "onCapacityOverflow = deferred",
                ),
                "owner-free arm must bind the Authority-wide capacity fallback",
            ),
            (
                "wake",
                retained_arm_contract,
                retained_arm_contract.replace(
                    ".OWNER_FREE_WORK_NAME",
                    ".effectWorkName(request.effectID)",
                ),
                "retained-native arm must bind its typed WorkManager coalescing key",
            ),
            (
                "wake",
                retained_arm_contract,
                retained_arm_contract.replace(
                    "onCapacityOverflow = ::armWorkManagerForRetainedNativeEffects",
                    "onCapacityOverflow = deferred",
                ),
                "retained-native arm must bind the Authority-wide capacity fallback",
            ),
            (
                "wake",
                "immediate = { armWorkManagerForRetainedNativeEffects() }",
                "immediate = { armWorkManagerForAllNativeEffects() }",
                "retained-native recovery must route every branch around the owner-free "
                "process latch",
            ),
            (
                "wake",
                "ownerFree().copy(existingWorkPolicy = ExistingWorkPolicy.KEEP)",
                "ownerFree().copy(existingWorkPolicy = ExistingWorkPolicy.REPLACE)",
                "retained-native recovery Work must reuse the owner-free identity with KEEP",
            ),
            (
                "wake",
                "ownerFree().copy(existingWorkPolicy = ExistingWorkPolicy.KEEP)",
                "otherIdentity().copy(existingWorkPolicy = ExistingWorkPolicy.KEEP)",
                "retained-native recovery Work must reuse the owner-free identity with KEEP",
            ),
            (
                "wake",
                "private fun armWorkManagerForRetainedNativeEffects() {\n"
                "        armSafetyNet()",
                "private fun armWorkManagerForRetainedNativeEffects() {\n"
                "        if (ownerFreeWakeConfirmed) return\n"
                "        armSafetyNet()",
                "retained-native recovery must confirm KEEP without the owner-free process latch",
            ),
            (
                "wake",
                decision_cache_arm_contract,
                decision_cache_arm_contract.replace(
                    ".decisionCacheExpiryWorkName(request)",
                    ".OWNER_FREE_WORK_NAME",
                ),
                "decision-cache arm must bind its typed WorkManager coalescing key",
            ),
            (
                "wake",
                decision_cache_arm_contract,
                decision_cache_arm_contract.replace(
                    "onCapacityOverflow = ::armWorkManagerForAllNativeEffects",
                    "onCapacityOverflow = deferred",
                ),
                "decision-cache arm must bind the Authority-wide capacity fallback",
            ),
            (
                "wake",
                result_for_failure_policy_call,
                "val disposition = "
                "AndroidPlatformDurableRecoveryWakeFailurePolicy.decideRetryable(\n"
                "            runAttemptCount,\n"
                "        )",
                "resultForFailure must use the shared bounded retry policy",
            ),
            (
                "wake",
                "AndroidPlatformDurableRecoveryWakeFailurePolicy"
                ".decideRetryable(runAttemptCount)",
                "AndroidPlatformDurableRecoveryWakeFailureDisposition.Retry",
                "retryOrFail must use the shared bounded retry policy",
            ),
            (
                "wake",
                "Thread.currentThread().interrupt()",
                "Unit",
                "must restore interruption before classifying failure",
            ),
            (
                "wake",
                "runAttemptCount < MAX_RUNS - 1",
                "runAttemptCount <= MAX_RUNS - 1",
                "retry budget must retain its strict terminal boundary",
            ),
            (
                "wake",
                "\"$scope; retry budget exhausted attempt=$runAttemptCount\",\n"
                "                )\n"
                "                Result.failure()",
                "\"$scope; retry budget exhausted attempt=$runAttemptCount\",\n"
                "                )\n"
                "                Result.retry()",
                "retryOrFail must retry only inside its budgeted branch",
            ),
        )
        for target_name, old, new, expected in mutations:
            with (
                self.subTest(target=target_name, behavior=expected),
                tempfile.TemporaryDirectory() as directory,
            ):
                repository = Path(directory)
                fixture = self._copy_direct_recovery_workmanager_barrier_fixture(repository)
                self.assertEqual(check_android_durable_recovery_deadline_watchdog(repository), [])

                target = fixture[target_name]
                source = target.read_text(encoding="utf-8")
                self.assertEqual(source.count(old), 1)
                target.write_text(source.replace(old, new, 1), encoding="utf-8")

                violations = check_android_durable_recovery_deadline_watchdog(repository)

                self.assertTrue(
                    any(expected in item.detail for item in violations),
                    [item.detail for item in violations],
                )

    def test_direct_recovery_takeover_terminal_cannot_restore_fallback_early(self) -> None:
        mutations = (
            (
                "takeover_barrier_policy",
                "CheckFixedExpiry,\n}",
                "CheckFixedExpiry,\n    ReleaseFallback,\n}",
                "single-ticket takeover terminals must not bypass fixed barrier expiry",
            ),
            (
                "deadline",
                "AndroidNetpilotDirectRecoveryWorkManagerBarrier.expireAsync(\n"
                "                        reason = reason,",
                "AndroidNetpilotDirectRecoveryWorkManagerBarrier.resolveFallbackAsync(\n"
                "                        reason = reason,",
                "must not synchronously drain barrier: "
                "AndroidNetpilotDirectRecoveryWorkManagerBarrier.resolveFallbackAsync(",
            ),
        )
        for target_name, old, new, expected in mutations:
            with (
                self.subTest(target=target_name),
                tempfile.TemporaryDirectory() as directory,
            ):
                repository = Path(directory)
                fixture = self._copy_direct_recovery_workmanager_barrier_fixture(repository)
                target = fixture[target_name]
                source = target.read_text(encoding="utf-8")
                self.assertEqual(source.count(old), 1)
                target.write_text(source.replace(old, new, 1), encoding="utf-8")

                violations = check_android_durable_recovery_deadline_watchdog(repository)

                self.assertTrue(
                    any(expected in item.detail for item in violations),
                    [item.detail for item in violations],
                )

    def test_runtime_monitor_connection_owner_mutations_are_rejected(self) -> None:
        source_repository = Path(__file__).resolve().parents[2]
        relatives = {
            "owner": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidRuntimeMonitorConnectionOwner.kt"
            ),
            "telemetry_owner": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidRuntimeMonitorTelemetryOwner.kt"
            ),
            "monitor": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "RuntimeConnectionMonitor.kt"
            ),
            "coordinator": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidRuntimeMonitorCoordinator.kt"
            ),
            "runtime_cache": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "RuntimeConfigCache.kt"
            ),
            "planning_port": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidHostInternalRuntimeCore.kt"
            ),
            "event_buffer": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "RuntimeEventCoalescingBuffer.kt"
            ),
            "probe_gate": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "RuntimeProbeGate.kt"
            ),
            "metric_consequences": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidPathProbePorts.kt"
            ),
            "service": (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "NetpilotVpnService.kt"
            ),
        }
        mutations = (
            (
                "owner",
                "owned.thread.join(timeoutMs)",
                "owned.thread.isAlive",
                "owned.thread.join(timeoutMs)",
            ),
            (
                "owner",
                "AndroidNetpilotTunnelNativeWorker.markRestartRequired(detail)",
                "NetpilotLog.e(\"NetpilotRuntime\", detail)",
                "markRestartRequired",
            ),
            (
                "owner",
                "private var activeTask: ActiveTask? = null",
                "private var detachedTask: ActiveTask? = null",
                "activeTask",
            ),
            (
                "telemetry_owner",
                "effect.task.finished.await(remaining, TimeUnit.NANOSECONDS)",
                "true",
                "finished.await",
            ),
            (
                "telemetry_owner",
                "recoverAfterUnresponsiveTask(effect.task)",
                "recoverAfterNeverStartedTask(effect.task)",
                "both retire stuck lanes",
            ),
            (
                "telemetry_owner",
                'NetpilotLog.e("NetpilotRuntime", detail)',
                "AndroidNetpilotTunnelNativeWorker.markRestartRequired(detail)",
                "must not mark the native worker for restart",
            ),
            (
                "telemetry_owner",
                "                    currentLease != task.claim.lease ||\n"
                "                    tasksByID[task.claim.claimID] !== task ||\n"
                "                    task.terminal != null ||\n"
                "                    task.phase != expectedPhase",
                "                    currentLease != task.claim.lease ||\n"
                "                    tasksByID.isEmpty() ||\n"
                "                    task.terminal != null ||\n"
                "                    task.phase != expectedPhase",
                "terminate only the exact claim",
            ),
            (
                "telemetry_owner",
                "            prepareTerminalEffects(listOf(effect))",
                "            currentLease = null\n"
                "            prepareTerminalEffects(listOf(effect))",
                "must not revoke the current lease",
            ),
            (
                "monitor",
                "connectionOwner.launch(",
                "connectionOwner.snapshot().also(",
                "publish an exact owner ticket",
            ),
            (
                "monitor",
                "connectionOwner.stop(it, connectionStopTimeoutMs)",
                "connectionOwner.snapshot()",
                "disconnect then exact-join",
            ),
            (
                "monitor",
                "isCurrent = { isTelemetryClaimCurrent(claim) }",
                "isCurrent = { true }",
                "metric evidence and Host consequences",
            ),
            (
                "monitor",
                "runtimeEvidencePort.reportMetricSamples(provenance, batch)",
                "runtimeEvidencePort.reportMetricSamples(profileID, batch)",
                "metric evidence and Host consequences",
            ),
            (
                "monitor",
                "                    connectionEvidenceProvenance(),\n"
                "                    batch,",
                "                    profileID,\n"
                "                    batch,",
                "runtime observations must be fenced",
            ),
            (
                "monitor",
                "connectionState == ConnectionState.Connected",
                "connectionState == ConnectionState.Starting",
                "active proof",
            ),
            (
                "monitor",
                "connectionReady.await(timeoutMs, TimeUnit.MILLISECONDS)",
                "Thread.sleep(timeoutMs); true",
                "exact connected latch",
            ),
            (
                "runtime_cache",
                "state.compareAndSet(before, next)",
                "state.set(next)",
                "atomic snapshot",
            ),
            (
                "event_buffer",
                "class RuntimeEventCoalescingBuffer<K, T>(",
                "class RuntimeEventBatchQueue<T>(",
                "coalescing invariant",
            ),
            (
                "event_buffer",
                "pending[key]?.version == delivered.version",
                "pending.containsKey(key)",
                "coalescing invariant",
            ),
            (
                "event_buffer",
                "pending.entries\n"
                "                .take(maxDrainItems)\n"
                "                .map { it.key to it.value }",
                "pending.entries\n"
                "                .map { it.key to it.value }",
                "exactly one bounded batch",
            ),
            (
                "event_buffer",
                "    fun drain(\n"
                "        claim: RuntimeEventDrainClaim,\n"
                "        consume: (List<T>) -> Boolean,\n",
                "    fun drain(\n"
                "        consume: (List<T>) -> Boolean,\n",
                "must require an exact RuntimeEventDrainClaim",
            ),
            (
                "event_buffer",
                "fun releaseDrain(claim: RuntimeEventDrainClaim)",
                "fun releaseDrain()",
                "must require an exact RuntimeEventDrainClaim",
            ),
            (
                "event_buffer",
                "ownedDrainGeneration != claim.generation",
                "ownedDrainGeneration <= 0L",
                "fence its exact claim before consume and acknowledgement",
            ),
            (
                "monitor",
                "eventBuffer.drainWithReceipt(drainClaim) { batch, acknowledge ->",
                "eventBuffer.drainWithReceipt { batch, acknowledge ->",
                "pass the exact drain claim through",
            ),
            (
                "monitor",
                "eventBuffer.releaseDrain(drainClaim)",
                "eventBuffer.releaseDrain()",
                "must not call event drain or release without its token",
            ),
            (
                "monitor",
                "handleTelemetryTerminal(terminal, drainClaim)",
                "handleTelemetryTerminal(terminal)",
                "terminal callback must carry and release only its exact",
            ),
            (
                "planning_port",
                "const val MAX_ADDITIONAL_HOSTS = 16",
                "const val MAX_ADDITIONAL_HOSTS = 32",
                "16-item bounded claim",
            ),
            (
                "planning_port",
                "item.host == expected && item.hasPlan()",
                "item.hasPlan()",
                "all ordered leaf plans",
            ),
            (
                "planning_port",
                "item.plan.additionalPlansCount == 0",
                "true",
                "all ordered leaf plans",
            ),
            (
                "event_buffer",
                "if (!stopped && drainOwned && ownedDrainGeneration == claim.generation)",
                "if (!stopped && drainOwned)",
                "fence its exact claim before consume and acknowledgement",
            ),
            (
                "event_buffer",
                "if (acknowledged) {",
                "if (completed) {",
                "fence its exact claim before consume and acknowledgement",
            ),
            (
                "monitor",
                "processConnectionSnapshots(batch, claim, acknowledge)",
                "processConnectionSnapshots(batch, claim) {}",
                "pass the exact drain claim through",
            ),
            (
                "monitor",
                "acknowledge()\n        settleReportedConnectionSnapshots(snapshots)",
                "settleReportedConnectionSnapshots(snapshots)\n        acknowledge()",
                "observation receipt must precede follow-up work",
            ),
            (
                "monitor",
                "const val MAX_EVENT_DRAIN_ITEMS = AndroidRuntimePathPlanningPort.MAX_ADDITIONAL_HOSTS",
                "const val MAX_EVENT_DRAIN_ITEMS = 32",
                "16-item bounded claim",
            ),
            (
                "monitor",
                "maxDrainItems = MAX_EVENT_DRAIN_ITEMS",
                "maxDrainItems = MAX_PENDING_CONNECTION_EVENTS",
                "16-item bounded claim",
            ),
            (
                "monitor",
                "MihomoConnectProbeClient()::probe",
                "MihomoDelayProbeClient()::probe",
                "connect-only probe invariant",
            ),
            (
                "monitor",
                "routePlan.secondary",
                "decision.selection.paths.lastOrNull()",
                "connect-only probe invariant",
            ),
            (
                "monitor",
                "task.paths.zip(results)",
                "task.paths.take(1).zip(results)",
                "connect-only probe invariant",
            ),
            (
                "monitor",
                "probeEnvironment(task.routePlan.networkContextID, task.planningNetworkContext)",
                "task.environment",
                "recheck telemetry and network context",
            ),
            (
                "monitor",
                "reactiveProbeTask(snapshot, runtimePlan)?.let(::probeHostSoon)",
                "probeHostSoon(unsafeTask)",
                "coalesce by context and match key",
            ),
            (
                "probe_gate",
                "val key = scopedKey(contextID, matchKey.cacheKey())",
                "val key = matchKey.cacheKey()",
                "context-scoped match identity",
            ),
            (
                "probe_gate",
                "environment.allowsActiveProbe",
                "true",
                "scheduler bound is missing",
            ),
            (
                "probe_gate",
                "cooldownFor(previous.consecutiveFailures)",
                "cooldownMs",
                "scheduler bound is missing",
            ),
            (
                "monitor",
                "val adaptiveEvidence = constraintClass != RuntimeFlowConstraintClass.Fixed",
                "val adaptiveEvidence = true",
                "real rule-resolution scope fence",
            ),
            (
                "monitor",
                "val custody = snapshot.flowNetworkCustody.takeIf { flowNetworkCustody.live(it, nowMs()) }",
                "val custody = snapshot.flowNetworkCustody",
                "legacy learning custody proof",
            ),
            (
                "monitor",
                "flowNetworkCustody.live(it, nowMs())",
                "true",
                "legacy learning custody proof",
            ),
            (
                "monitor",
                "nativeCustodyVerified = custody != null",
                "nativeCustodyVerified = true",
                "legacy learning custody proof",
            ),
            (
                "monitor",
                "val currentCustody = custody != null && routePlanNetworkContextProvider() == custody.network &&\n"
                "                runtimePlan.networkContext == custody.network && contextID == custody.networkContextID",
                "val currentCustody = true",
                "legacy learning custody proof",
            ),
            (
                "monitor",
                "nativeCustodyVerified: Boolean = false",
                "nativeCustodyVerified: Boolean = true",
                "legacy learning custody proof",
            ),
            (
                "monitor",
                "snapshot.nativePlanCustody ?: return RuntimeFlowConstraintClass.Fixed",
                "snapshot.nativePlanCustody ?: return RuntimeFlowConstraintClass.Adaptive",
                "legacy learning custody proof",
            ),
            (
                "monitor",
                "snapshot.routePlanGeneration != native.planGeneration",
                "snapshot.routePlanGeneration == native.planGeneration",
                "legacy learning custody proof",
            ),
            (
                "monitor",
                "!sameRuntimeAdapter(winner, snapshot.outbound)",
                "sameRuntimeAdapter(winner, snapshot.outbound)",
                "legacy learning custody proof",
            ),
            (
                "monitor",
                "!sameRuntimeAdapter(winner, snapshot.routePlanRecommendedAdapter) &&",
                "!sameRuntimeAdapter(winner, snapshot.routePlanRecommendedAdapter) ||",
                "legacy learning custody proof",
            ),
            (
                "monitor",
                "!sameRuntimeAdapter(winner, snapshot.routePlanSecondaryAdapter)",
                "secondaryAlwaysValid",
                "legacy learning custody proof",
            ),
            (
                "monitor",
                "if (!ROUTE_RULE_FINGERPRINT.matches(snapshot.routeRuleFingerprint))",
                "if (false)",
                "legacy learning custody proof",
            ),
            (
                "monitor",
                "val adaptiveEvidence = constraintClass != RuntimeFlowConstraintClass.Fixed",
                "val adaptiveEvidence = true // val adaptiveEvidence = constraintClass != RuntimeFlowConstraintClass.Fixed",
                "legacy learning custody proof",
            ),
            (
                "monitor",
                "            recordTelemetryFailure(\n"
                "                kind = AndroidRuntimeMonitorTelemetryKind.Event,\n"
                "                detail = \"telemetry attachment rejected: "
                "${telemetryAttachment.detail}\",\n"
                "            )",
                "            publishConnectionFailure(\n"
                "                detail = \"telemetry attachment rejected: "
                "${telemetryAttachment.detail}\",\n"
                "            )",
                "attachment rejection must remain non-fatal",
            ),
            (
                "monitor",
                "recordTelemetryFailure(terminal.claim.kind, terminal.diagnosticDetail())",
                "publishConnectionFailure(terminal.diagnosticDetail())",
                "terminal handling must not disconnect",
            ),
            (
                "monitor",
                "val initial = runtimeConfigDataCovering(reportedCoreStateVersion)",
                "val initial = runtimeConfigData()",
                "runtime observation retry/settlement invariant",
            ),
            (
                "metric_consequences",
                "if (!isCurrent()) return null",
                "check(isCurrent())",
                "recheck the exact claim",
            ),
            (
                "coordinator",
                "): AndroidRuntimeMonitorFailureClaim? = synchronized(operationLock) {",
                "): AndroidRuntimeMonitorFailureClaim? = synchronized(stateLock) {",
                "serialize with replacement",
            ),
            (
                "coordinator",
                "stopFailure = stopRetiring(entry)",
                "stopFailure = null",
                "exact failure-stop invariant",
            ),
            (
                "coordinator",
                "?: return@synchronized exactStopAlreadyCompleted(lease)",
                "?: return@synchronized false",
                "completed exact stop receipt",
            ),
            (
                "coordinator",
                "lastStoppedLease = entry.lease",
                "lastStoppedLease = null",
                "publish only an exact successful-stop receipt",
            ),
            (
                "service",
                "runtimeMonitorCoordinator.claimFailureAndStop(failure.lease)",
                "runtimeMonitorCoordinator.claimFailure(failure.lease)",
                "exact-claim, bounded-stop",
            ),
            (
                "service",
                "sessionRef = request.sessionRef",
                "sessionRef = null",
                "exact tunnel session ref",
            ),
            (
                "service",
                "!state.restartRequired",
                "state.restartRequired",
                "owner-free checkpoint closed",
            ),
        )
        for key, old, new, expected in mutations:
            with self.subTest(key=key, marker=old), tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                copied: dict[str, Path] = {}
                for name, relative in relatives.items():
                    source = source_repository / relative
                    target = repository / relative
                    target.parent.mkdir(parents=True, exist_ok=True)
                    target.write_text(source.read_text(encoding="utf-8"), encoding="utf-8")
                    copied[name] = target
                target = copied[key]
                source = target.read_text(encoding="utf-8")
                self.assertEqual([], check_android_runtime_monitor_connection_owner(repository))
                self.assertIn(old, source)
                target.write_text(source.replace(old, new, 1), encoding="utf-8")

                violations = check_android_runtime_monitor_connection_owner(repository)

                self.assertTrue(
                    any(expected in item.detail for item in violations),
                    [item.detail for item in violations],
                )

    def test_android_durable_recovery_takeover_rejects_cold_worker_and_early_ack(self) -> None:
        mutations = (
            (
                "wake",
                "AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()",
                "AndroidNetpilotPlatformStateProcessRuntime.acquire(applicationContext)",
                "must not cold acquire or mutate",
            ),
            (
                "wake",
                "launchAndAwaitAcknowledgementSession()",
                "launchAndAwaitAcknowledgement()",
                "native recovery takeover is missing",
            ),
            (
                "wake",
                "client.awaitRecoveryPass(session, timeoutNanos)",
                "client.awaitAcknowledgement(session, timeoutNanos)",
                "native recovery takeover is missing",
            ),
            (
                "wake",
                "composition.repository.snapshotAuthority()",
                "composition.repository.cachedAuthority()",
                "post-pass Authority observation is missing",
            ),
            (
                "wake",
                "if (obligation.state.terminal)",
                "if (false)",
                "terminal-or-absent policy is missing",
            ),
            (
                "wake",
                "resultAfterRecoveryPass(target)",
                "recoverDurableAuthorityNow()",
                "must not cold acquire or mutate",
            ),
            (
                "wake",
                "request.initialDelayMs == 0L",
                "request.initialDelayMs >= 0L",
                "expedited policy is missing",
            ),
            (
                "takeover",
                "acknowledgementAdvanced.awaitNanos(remainingNanos)",
                "acknowledgementAdvanced.awaitUninterruptibly()",
                "must never wait uninterruptibly",
            ),
            (
                "takeover",
                "fun awaitRecoveryPass(",
                "fun awaitPass(",
                "bounded recovery takeover is missing",
            ),
            (
                "service",
                "override fun onStartCommand() { enqueueDurableServiceStart(command) }",
                "override fun onStartCommand() { "
                "acknowledgeRecoveryTakeoverEstablished(requestGeneration) }",
                "cannot be acknowledged on Service ingress",
            ),
            (
                "service",
                "  durableRecoveryStartOwner.beginActor(actorToken)\n"
                "  guardDurableRecoveryActorContinuation(\n"
                "    acknowledgeRecoveryTakeoverEstablished(requestGeneration)\n"
                "    isCurrentDurableRecoveryRunning(attempt, runningLease)",
                "  acknowledgeRecoveryTakeoverEstablished(requestGeneration)\n"
                "  durableRecoveryStartOwner.beginActor(actorToken)\n"
                "  guardDurableRecoveryActorContinuation(\n"
                "    isCurrentDurableRecoveryRunning(attempt, runningLease)",
                "must run inside the exact running-lease guard",
            ),
            (
                "service",
                "  durableRecoveryStartOwner.continueRunning(runningLease)\n"
                "  guardDurableRecoveryActorContinuation(\n"
                "    runningLease = standbyLease\n"
                "    recordEvent(\"standby\")",
                "  durableRecoveryStartOwner.continueRunning(runningLease)\n"
                "  recordEvent(\"standby\")\n"
                "  guardDurableRecoveryActorContinuation(\n"
                "    runningLease = standbyLease",
                "standby phase must guard its new exact running lease",
            ),
            (
                "service",
                "  durableRecoveryStartOwner.settleRunning(runningLease)\n"
                "  activeDurableRecoveryAttempt.compareAndSet(attempt, null)\n"
                "  failDurableIntent(startId, message, failure)",
                "  activeDurableRecoveryAttempt.compareAndSet(attempt, null)\n"
                "  failDurableIntent(startId, message, failure)\n"
                "  durableRecoveryStartOwner.settleRunning(runningLease)",
                "must settle exact Running before attempt retirement",
            ),
            (
                "service",
                "  durableRecoveryStartOwner.acknowledgeJoined(startSession)\n"
                "  acknowledgeRecoveryTakeoverEstablished(requestGeneration)",
                "  durableRecoveryStartOwner.acknowledgeJoined(startSession)\n"
                "  dispatchDurableRecoveryPreAttachTick(attempt, actorToken)\n"
                "  acknowledgeRecoveryTakeoverEstablished(requestGeneration)",
                "must not allocate another continuation",
            ),
            (
                "service",
                "  if (!instanceComposition.hasCapability()) return",
                "  if (!instanceComposition.hasCapability() || "
                "durableResourceControllerOwner.isInitialized()) return",
                "must expose an initialized empty resource vector",
            ),
            (
                "pump",
                "PRODUCTION_NATIVE_LEASE_DURATION_MS = 120_000L",
                "PRODUCTION_NATIVE_LEASE_DURATION_MS = 60_000L",
                "kind-aware native claim lease budget is missing",
            ),
            (
                "service",
                "composition.repository.snapshotAuthority().host.version",
                "authority.host.version",
                "must rebase stale expiration",
            ),
        )
        for target, old, new, expected in mutations:
            with self.subTest(target=target, expected=expected), tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                wake, takeover, service, pump = self._write_durable_recovery_takeover_markers(
                    repository
                )
                path = {
                    "wake": wake,
                    "takeover": takeover,
                    "service": service,
                    "pump": pump,
                }[target]
                source = path.read_text(encoding="utf-8")
                self.assertIn(old, source)
                path.write_text(source.replace(old, new, 1), encoding="utf-8")

                violations = check_android_durable_recovery_takeover(repository)

                self.assertTrue(
                    any(expected in item.detail for item in violations),
                    [item.detail for item in violations],
                )

    def test_rejects_flutter_services_outside_bridge_transport(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / "ui/flutter/lib/profile/profile_state.dart"
            source.parent.mkdir(parents=True)
            source.write_text(
                "import 'package:flutter/services.dart';\n",
                encoding="utf-8",
            )

            violations = check_flutter_layers(repository)

        self.assertEqual(len(violations), 2)
        self.assertTrue(any("platform channels" in item.detail for item in violations))
        self.assertTrue(any("pure state/coordinator" in item.detail for item in violations))

    def test_flutter_navigation_authority_accepts_current_routes(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            paths = self._copy_flutter_navigation_sources(repository)

            self.assertEqual(
                check_flutter_navigation_authority_boundary(repository),
                [],
            )
            from scripts.assert_architecture_boundaries import _kotlin_call_argument_lists
            source = paths["screen"].read_text(encoding="utf-8")
            callback = next(
                arg for _, args in _kotlin_call_argument_lists(source, "HomeShell")
                for arg in args if arg.startswith("onRouteSelected:")
            )
            paths["screen"].write_text(
                source.replace(callback, "onRouteSelected: _controller.selectDestination", 1),
                encoding="utf-8",
            )
            self.assertEqual(check_flutter_navigation_authority_boundary(repository), [])

    def test_flutter_navigation_authority_rejects_duplicate_and_eager_routes(
        self,
    ) -> None:
        mutations = (
            (
                "controller",
                "HomeRoute _lastAdvancedRoute = HomeRoute.advancedProfiles",
                "HomeRoute _lastAdvancedRoute = HomeRoute.home",
                "HomeController navigation authority is missing",
            ),
            (
                "shell",
                "\n}",
                "\nNavigationDestination(\n}",
                "same three-task navigation",
            ),
            (
                "presenter",
                "currentOwner != customPolicyOwner",
                "false",
                "lazy route presenter is missing",
            ),
            (
                "presenter",
                "final advancedChild = switch (route)",
                "final advancedChild = IndexedStack(",
                "eager or duplicate surface",
            ),
            (
                "presenter",
                "Widget targetPage(",
                "final targetPage = (",
                "lazy route presenter is missing",
            ),
            (
                "presenter",
                "HomeRoute.activity => targetPage(",
                "HomeRoute.activity => const SizedBox(",
                "lazy route presenter is missing",
            ),
            *(
                (
                    "screen",
                    "_controller.selectDestination(route);",
                    replacement,
                    "primary task navigation must use",
                )
                for replacement in (
                    "_controller.selectRoute(route);",
                    "_controller._route = route;",
                    "setState(() {});",
                    "_controller._route = route; _controller.selectDestination(route);",
                )
            ),
            (
                "home",
                "\n}",
                "\nvoid openAdvancedWorkspace() {}\n}",
                "duplicate advanced entry",
            ),
            (
                "advanced",
                "ConnectionControlBar(",
                "InlineConnectionControls(",
                "daily task navigation is missing",
            ),
            (
                "config",
                "onPressed: onOpenRouting",
                "onPressed: null",
                "daily task navigation is missing the onOpenRouting action",
            ),
            (
                "navigation",
                "profilesDestinationIdentifier\n      ),",
                "activityDestinationIdentifier\n      ),",
                "exactly three distinct task destinations",
            ),
            (
                "navigation",
                "onSelected(target)",
                "Navigator.push(target)",
                "delegate route changes",
            ),
            (
                "route",
                "\n}",
                "\nconst retiredTab = 'netpilot.tab.control';\n}",
                "retired duplicate navigation token",
            ),
            (
                "route",
                "\n}",
                "\nclass ControlPage {}\n}",
                "retired duplicate navigation token",
            ),
        )
        for target_name, old, new, expected in mutations:
            with self.subTest(target=target_name), tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                paths = self._copy_flutter_navigation_sources(repository)
                target = paths[target_name]
                source = target.read_text(encoding="utf-8")
                self.assertIn(old, source)
                target.write_text(source.replace(old, new, 1), encoding="utf-8")

                violations = check_flutter_navigation_authority_boundary(repository)

                self.assertTrue(
                    any(expected in violation.detail for violation in violations),
                    [violation.detail for violation in violations],
                )

    def test_allows_narrow_frame_timing_import(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / "ui/flutter/lib/diagnostics/ui_session_coordinator.dart"
            source.parent.mkdir(parents=True)
            source.write_text("import 'dart:ui';\n", encoding="utf-8")

            self.assertEqual(check_flutter_layers(repository), [])

    def test_target_operation_notifier_exception_does_not_allow_widgets_channels_or_other_coordinators(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / "ui/flutter/lib/activity/target_operation_coordinator.dart"
            source.parent.mkdir(parents=True)
            source.write_text("import 'package:flutter/foundation.dart';\nclass TargetOperationCoordinator extends ChangeNotifier {}\n")
            self.assertEqual([], check_flutter_layers(repository))
            for forbidden in ('package:flutter/material.dart', 'package:flutter/services.dart', 'dart:io'):
                with self.subTest(imported=forbidden):
                    source.write_text(f"import 'package:flutter/foundation.dart';\nimport '{forbidden}';\n")
                    self.assertTrue(any('pure state/coordinator' in v.detail for v in check_flutter_layers(repository)))
            source.unlink()
            other = source.with_name('unreviewed_coordinator.dart')
            other.write_text("import 'package:flutter/foundation.dart';\n")
            self.assertTrue(any('pure state/coordinator' in v.detail for v in check_flutter_layers(repository)))

    def test_rejects_android_host_binding_details_from_shared_flutter(self) -> None:
        cases = (
            (
                "bridge/control_v1_client.dart",
                "final platform = common.Platform.PLATFORM_ANDROID;\n",
                "PLATFORM_ANDROID",
            ),
            (
                "bridge/control_v1_client.dart",
                "final transport = NetPilotControlV1BinaryTransport();\n",
                "NetPilotControlV1BinaryTransport",
            ),
            (
                "bridge/netpilot_bridge.dart",
                "final client = NetPilotControlV1Client.production();\n",
                "NetPilotControlV1Client.production",
            ),
            (
                "profile/profile_import_state.dart",
                "const sourceName = 'android-inline';\n",
                "android-inline",
            ),
            (
                "platform/android/android_control_v1_host_binding.dart",
                "final client = NetPilotControlV1Client.production();\n",
                "NetPilotControlV1Client.production",
            ),
        )

        for relative, source_text, expected in cases:
            with self.subTest(relative=relative, expected=expected), tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                source = repository / "ui/flutter/lib" / relative
                source.parent.mkdir(parents=True, exist_ok=True)
                source.write_text(source_text, encoding="utf-8")

                violations = check_flutter_layers(repository)

                self.assertTrue(
                    any(expected in item.detail for item in violations),
                    [item.detail for item in violations],
                )

    def test_allows_android_details_only_inside_android_host_binding(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            binding = repository / (
                "ui/flutter/lib/platform/android/android_control_v1_host_binding.dart"
            )
            binding.parent.mkdir(parents=True, exist_ok=True)
            binding.write_text(
                "final platform = common.Platform.PLATFORM_ANDROID;\n"
                "final transport = NetPilotControlV1BinaryTransport();\n"
                "const sourceName = 'android-inline';\n",
                encoding="utf-8",
            )
            transport = repository / (
                "ui/flutter/lib/bridge/control_v1_transport.dart"
            )
            transport.parent.mkdir(parents=True, exist_ok=True)
            transport.write_text(
                "class NetPilotControlV1BinaryTransport {\n"
                "  NetPilotControlV1BinaryTransport();\n"
                "}\n",
                encoding="utf-8",
            )
            generated = repository / (
                "ui/flutter/lib/bridge/gen/netpilot/v1/common.pbenum.dart"
            )
            generated.parent.mkdir(parents=True, exist_ok=True)
            generated.write_text(
                "static const Platform PLATFORM_ANDROID = Platform._(1, '');\n",
                encoding="utf-8",
            )

            self.assertEqual(check_flutter_layers(repository), [])

    def test_restricts_android_host_binding_imports_to_main(self) -> None:
        forbidden_imports = (
            "package:netpilot/platform/android/android_control_v1_host_binding.dart",
            "../platform/android/android_control_v1_host_binding.dart",
        )
        for dependency in forbidden_imports:
            with self.subTest(dependency=dependency), tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                source = repository / "ui/flutter/lib/bridge/netpilot_bridge.dart"
                source.parent.mkdir(parents=True, exist_ok=True)
                source.write_text(f"import '{dependency}';\n", encoding="utf-8")

                violations = check_flutter_layers(repository)

                self.assertTrue(
                    any("platform/android" in item.detail for item in violations),
                    [item.detail for item in violations],
                )

        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            main = repository / "ui/flutter/lib/main.dart"
            main.parent.mkdir(parents=True, exist_ok=True)
            main.write_text(
                "import 'platform/android/android_control_v1_host_binding.dart';\n",
                encoding="utf-8",
            )

            self.assertEqual(check_flutter_layers(repository), [])

    def test_rejects_restoring_dynamic_flutter_tunnel_status_shims(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            shim = repository / "ui/flutter/lib/bridge/models/tunnel_typed_core.dart"
            shim.parent.mkdir(parents=True)
            shim.write_text(
                "TunnelStatusView withTypedCore() => fromDynamicDiagnostics({});\n",
                encoding="utf-8",
            )

            violations = check_flutter_layers(repository)

        self.assertEqual(len(violations), 3)
        self.assertTrue(any("must not be restored" in item.detail for item in violations))
        self.assertTrue(any("fromDynamicDiagnostics" in item.detail for item in violations))
        self.assertTrue(any("withTypedCore" in item.detail for item in violations))

    def test_rejects_legacy_app_state_as_a_profile_owner(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / "ui/flutter/lib/profile/profile_restore_coordinator.dart"
            source.parent.mkdir(parents=True)
            source.write_text(
                "Future<void> restore() => bridge.loadAppState();\n",
                encoding="utf-8",
            )

            violations = check_flutter_layers(repository)

        self.assertEqual(len(violations), 1)
        self.assertIn("Core profile state and Host preferences independently", violations[0].detail)

    def test_rejects_legacy_app_state_inside_flutter_bridge(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / "ui/flutter/lib/bridge/netpilot_bridge.dart"
            source.parent.mkdir(parents=True)
            source.write_text(
                "Future<AppStateView> load() => _loadTypedAppState();\n",
                encoding="utf-8",
            )

            violations = check_flutter_layers(repository)

        self.assertEqual(len(violations), 1)
        self.assertIn("cross-authority AppStateView", violations[0].detail)

    def test_rejects_legacy_app_state_inside_flutter_mock(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / "ui/flutter/lib/bridge/mock_bridge/mock_state.dart"
            source.parent.mkdir(parents=True)
            source.write_text(
                "Map<String, dynamic> _appState = {};\n",
                encoding="utf-8",
            )

            violations = check_flutter_layers(repository)

        self.assertEqual(len(violations), 1)
        self.assertIn("cross-authority _appState", violations[0].detail)

    def test_rejects_backup_eligible_android_core_state(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidProcessCoreRuntime.kt"
            )
            source.parent.mkdir(parents=True)
            source.write_text("val path = context.filesDir\n", encoding="utf-8")

            manifest = repository / "ui/flutter/android/app/src/main/AndroidManifest.xml"
            manifest.parent.mkdir(parents=True, exist_ok=True)
            manifest.write_text(
                '<manifest xmlns:android="http://schemas.android.com/apk/res/android">'
                '<application android:allowBackup="true" />'
                '</manifest>',
                encoding="utf-8",
            )

            violations = check_android_storage(repository)

        self.assertEqual(len(violations), 4)
        self.assertTrue(any("filesDir" in item.detail for item in violations))
        self.assertTrue(any("backup must remain disabled" in item.detail for item in violations))
        self.assertTrue(any("data extraction" in item.detail for item in violations))

    def test_rejects_restoring_string_json_flutter_mock_protocol(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            client = repository / "ui/flutter/lib/bridge/mock_control_v1_client.dart"
            client.parent.mkdir(parents=True, exist_ok=True)
            client.write_text(
                "class MockNetPilotControlV1Client extends NetPilotControlV1Client {}\n"
                "Future<Uint8List> exchange(Uint8List bytes, Duration timeout) async => bytes;\n"
                "void legacy(String method) { jsonDecode('{}'); MockBridge.invoke(method); setMethodError(method); }\n",
                encoding="utf-8",
            )
            dispatch = repository / "ui/flutter/lib/bridge/mock_bridge/mock_dispatch.dart"
            dispatch.parent.mkdir(parents=True, exist_ok=True)
            dispatch.write_text(
                "void invoke(String method) { if (method == 'saveProfile') jsonEncode({}); }\n",
                encoding="utf-8",
            )

            violations = check_flutter_mock_binary_boundary(repository)

        self.assertEqual(len(violations), 7)
        self.assertTrue(any("legacy mock invocation" in item.detail for item in violations))
        self.assertTrue(any("JSON transport envelope" in item.detail for item in violations))

    def test_rejects_restoring_host_effect_scan_in_platform_base_hydration(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidPlatformStateSqliteDataAccess.kt"
            )
            source.parent.mkdir(parents=True)
            source.write_text(
                "fun readRows() {\n"
                "  val rows = readEffects()\n"
                "  return rows\n"
                "}\n"
                "private fun readEffects() = db.query(\"host_command_effects\")\n",
                encoding="utf-8",
            )

            violations = check_android_host_hydration_boundary(repository)

        self.assertEqual(len(violations), 1)
        self.assertIn("must not scan", violations[0].detail)

    def test_rejects_restoring_the_platform_base_host_effect_projection(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidPlatformStateStoreRows.kt"
            )
            source.parent.mkdir(parents=True)
            source.write_text(
                "data class AndroidPlatformHostCommandEffectRow(val effectID: String)\n"
                "data class Rows(val hostCommandEffects: List<AndroidPlatformHostCommandEffectRow>)\n",
                encoding="utf-8",
            )

            violations = check_android_host_hydration_boundary(repository)

        self.assertEqual(len(violations), 1)
        self.assertIn("must not be restored", violations[0].detail)

    def test_rejects_restoring_the_runtime_json_control_plane(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            go_source = repository / "mobile/netpilot/netpilot.go"
            go_source.parent.mkdir(parents=True)
            go_source.write_text(
                "package netpilot\n\nfunc RuntimeConfig(request string) string { return request }\n",
                encoding="utf-8",
            )
            kotlin_source = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/Legacy.kt"
            )
            kotlin_source.parent.mkdir(parents=True)
            kotlin_source.write_text(
                'fun read(): String = Netpilot.runtimeConfig("{}")\n',
                encoding="utf-8",
            )

            violations = check_retired_runtime_json_boundaries(repository)

        self.assertEqual(len(violations), 2)
        self.assertTrue(any("must not be restored" in item.detail for item in violations))
        self.assertTrue(any("typed control.v1" in item.detail for item in violations))

    def test_rejects_restoring_runtime_host_json_entrypoints(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            mobile = repository / "mobile/netpilot/netpilot.go"
            mobile.parent.mkdir(parents=True)
            mobile.write_text(
                "package netpilot\n\n"
                "func RuntimePathPlan(input string) string { return input }\n"
                "func ReportMetricSample(input string) string { return input }\n"
                "func ReportRuntimeObservation(input string) string { return input }\n",
                encoding="utf-8",
            )
            adapters = repository / "internal/appservice/json_adapters.go"
            adapters.parent.mkdir(parents=True)
            adapters.write_text(
                "package appservice\n\n"
                "func RuntimePathPlanJSON(input string) string { return input }\n"
                "func ReportMetricSampleJSON(input string) string { return input }\n"
                "func ReportRuntimeObservationJSON(input string) string { return input }\n",
                encoding="utf-8",
            )
            android = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/LegacyHost.kt"
            )
            android.parent.mkdir(parents=True)
            android.write_text(
                "val plan = Netpilot.runtimePathPlan(\"{}\")\n"
                "val metric = Netpilot::reportMetricSample\n"
                "val observation = Netpilot.reportRuntimeObservation(\"{}\")\n",
                encoding="utf-8",
            )

            violations = check_retired_runtime_json_boundaries(repository)

        self.assertEqual(len(violations), 9)
        self.assertEqual(
            {"RuntimePathPlan", "ReportMetricSample", "ReportRuntimeObservation"},
            {
                method
                for method in ("RuntimePathPlan", "ReportMetricSample", "ReportRuntimeObservation")
                if any(method in item.detail for item in violations)
            },
        )
        self.assertEqual(
            3,
            sum("Android runtime host" in item.detail for item in violations),
        )

    def test_rejects_restoring_direct_runtime_service_mutations(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            service = repository / "internal/appservice/runtime_mutations.go"
            service.parent.mkdir(parents=True)
            service.write_text(
                "package appservice\n\n"
                "func (s *Service) ClearDecisionCache(request string) {}\n",
                encoding="utf-8",
            )
            model = repository / "internal/model/model.go"
            model.parent.mkdir(parents=True)
            model.write_text(
                "package model\n\ntype ClearDecisionCacheRequest struct {}\n",
                encoding="utf-8",
            )

            violations = check_retired_runtime_json_boundaries(repository)

        self.assertEqual(len(violations), 2)
        self.assertTrue(any("durable Core journal" in item.detail for item in violations))
        self.assertTrue(any("DTO" in item.detail for item in violations))

    def test_android_vpn_paths_cannot_restore_legacy_save_or_compile(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source_root = repository / "ui/flutter/android/app/src/main/kotlin/app/netpilot/android"
            source_root.mkdir(parents=True)
            (source_root / "AndroidLegacyControlBindings.kt").write_text(
                'val preview = Netpilot::compileProfile\n',
                encoding="utf-8",
            )
            (source_root / "NetpilotVpnService.kt").write_text(
                "fun start() {\n"
                "  Netpilot.saveProfile(\"{}\")\n"
                "  Netpilot::compileProfile\n"
                "  AndroidTunnelCoreBridge()\n"
                "  AndroidSingBoxConfigCompiler()\n"
                "}\n",
                encoding="utf-8",
            )

            violations = check_android_tunnel_artifact_boundary(repository)

        self.assertEqual(len(violations), 5)
        self.assertTrue(any("saveProfile" in item.detail for item in violations))
        self.assertEqual(
            2,
            sum("compileProfile" in item.detail for item in violations),
        )
        self.assertTrue(any("AndroidTunnelCoreBridge" in item.detail for item in violations))
        self.assertTrue(any("AndroidSingBoxConfigCompiler" in item.detail for item in violations))

    def test_retired_compile_compatibility_entrypoints_cannot_return(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            sources = {
                "mobile/netpilot/netpilot.go": "package netpilot\n\nfunc CompileProfile(input string) string { return input }\n",
                "internal/appservice/json_adapters.go": "package appservice\n\nfunc CompileProfileJSON(input string) string { return input }\n",
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidLegacyControlBindings.kt":
                    'when (method) { "compileProfile" -> Unit }\n',
                "ui/flutter/lib/bridge/netpilot_bridge.dart":
                    "Future<CompileResultView> compileProfile(String content) async => throw UnimplementedError();\n",
                "ui/flutter/lib/bridge/mock_bridge/mock_dispatch.dart":
                    "if (method == 'compileProfile') { return null; }\n",
            }
            for relative, content in sources.items():
                path = repository / relative
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(content, encoding="utf-8")

            violations = check_android_tunnel_artifact_boundary(repository)

        self.assertEqual(len(violations), len(sources))
        self.assertEqual(
            set(sources),
            {str(item.path.relative_to(repository)) for item in violations},
        )
        self.assertTrue(
            all("compatibility entrypoint" in item.detail for item in violations),
        )

    def test_retired_profile_and_journal_json_entrypoints_cannot_return(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            sources = {
                "mobile/netpilot/netpilot.go": "package netpilot\n\nfunc SaveProfile(input string) string { return input }\n",
                "internal/appservice/json_adapters.go": "package appservice\n\nfunc ListProfilesJSON(input string) string { return input }\n",
                "internal/appservice/mutation_json_adapters.go": "package appservice\n\nfunc ExecuteCoreMutationJSON(input string) string { return input }\n",
            }
            for relative, content in sources.items():
                path = repository / relative
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(content, encoding="utf-8")

            violations = check_retired_profile_journal_json_boundaries(repository)

        self.assertEqual(len(violations), len(sources))
        self.assertEqual(
            set(sources),
            {str(item.path.relative_to(repository)) for item in violations},
        )

    def test_profile_content_staging_boundary_accepts_exact_contract(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            self._write_profile_content_staging_markers(repository)

            violations = check_profile_content_staging_boundary(repository)

        self.assertEqual([], violations)

    def test_profile_content_staging_boundary_rejects_size_and_bypass_mutations(
        self,
    ) -> None:
        expectations = {
            "raw_proto": "64 KiB bypass",
            "raw_fixture": "64 KiB bypass",
            "chunk_limit": "MAX_PROFILE_CONTENT_CHUNK_BYTES",
            "manifest_limit": "exactly 1 MiB",
            "dart_bypass": "64 KiB bypass",
        }
        for mutation, expected in expectations.items():
            with self.subTest(mutation=mutation), tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                paths = self._write_profile_content_staging_markers(repository)
                if mutation == "raw_proto":
                    source = paths["read_models"].read_text(encoding="utf-8")
                    paths["read_models"].write_text(
                        source.replace(
                            "  reserved 2;\n  reserved \"content\";\n",
                            "  string content = 2;\n",
                            1,
                        ),
                        encoding="utf-8",
                    )
                elif mutation == "raw_fixture":
                    payload = json.loads(
                        paths["import_fixture"].read_text(encoding="utf-8")
                    )
                    payload["execute"]["importProfile"]["content"] = "rules: []"
                    paths["import_fixture"].write_text(
                        json.dumps(payload), encoding="utf-8"
                    )
                elif mutation == "chunk_limit":
                    source = paths["checker"].read_text(encoding="utf-8")
                    paths["checker"].write_text(
                        source.replace(
                            "MAX_PROFILE_CONTENT_CHUNK_BYTES = 48 * 1024",
                            "MAX_PROFILE_CONTENT_CHUNK_BYTES = 48 * 1024 + 1",
                        ),
                        encoding="utf-8",
                    )
                elif mutation == "manifest_limit":
                    payload = json.loads(
                        paths["put_begin"].read_text(encoding="utf-8")
                    )
                    payload["execute"]["putProfileContent"]["begin"]["lease"][
                        "descriptor"
                    ]["contentSizeBytes"] = "1048577"
                    paths["put_begin"].write_text(
                        json.dumps(payload), encoding="utf-8"
                    )
                elif mutation == "dart_bypass":
                    dart = (
                        repository
                        / "ui/flutter/lib/bridge/control_v1_client.dart"
                    )
                    dart.parent.mkdir(parents=True, exist_ok=True)
                    dart.write_text(
                        "reads.ImportProfileRequest(\n"
                        "  sourceName: sourceName,\n"
                        "  content: content,\n"
                        ");\n",
                        encoding="utf-8",
                    )

                violations = check_profile_content_staging_boundary(repository)

                self.assertTrue(
                    any(expected in violation.detail for violation in violations),
                    [violation.detail for violation in violations],
                )

    def test_profile_content_fields_allow_gofmt_alignment_but_reject_inline_bodies(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            state = repository / "internal/appservice/state.go"
            state.parent.mkdir(parents=True)
            source = (
                'type storedProfile struct {\n'
                '\tContentRef   model.ProfileContentDescriptor     `json:"content_ref"`\n'
                '\tContent      string                             `json:"-"`\n'
                '}\n'
                'type stateStore struct {\nprofileContentBlobs profileContentBlobStore\n}\n'
            )
            state.write_text(source)
            self.assertEqual([], check_profile_content_blob_boundary(repository))
            for original, replacement in (('json:"-"', 'json:"content"'),
                                          ('model.ProfileContentDescriptor', 'string'),
                                          ('json:"content_ref"', 'json:"content"')):
                with self.subTest(replacement=replacement):
                    state.write_text(source.replace(original, replacement))
                    self.assertTrue(any('profile content blob boundary must retain' in v.detail for v in check_profile_content_blob_boundary(repository)))

    def test_profile_content_blob_boundary_rejects_inline_schema_and_order_regressions(
        self,
    ) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            appservice = repository / "internal/appservice"
            appservice.mkdir(parents=True, exist_ok=True)
            state = appservice / "state.go"
            state_source = (
                "type storedProfile struct {\n"
                '  ContentRef model.ProfileContentDescriptor `json:"content_ref"`\n'
                '  Content    string                         `json:"-"`\n'
                "}\n"
                "type stateStore struct {\n"
                "  profileContentBlobs profileContentBlobStore\n"
                "}\n"
            )
            state.write_text(state_source, encoding="utf-8")
            persistence = appservice / "state_persistence.go"
            persistence_source = (
                "const profileContentReferenceStateSchema = 10\n"
                "type legacyInlineProfileContentStateFile struct {}\n"
                "func (s *stateStore) writeLocked() error {\n"
                "  if err := s.ensureProfileContentBlobsLocked(); err != nil { return err }\n"
                "  encoded, err := json.Marshal(stateEnvelope{\n"
                "    SchemaVersion: currentStateSchema,\n"
                "  })\n"
                "  return s.backend.Commit(encoded, s.committedSnapshot)\n"
                "}\n"
                "func next() {}\n"
            )
            persistence.write_text(persistence_source, encoding="utf-8")
            blob_store = appservice / "profile_content_blob.go"
            blob_source = (
                'const profileContentDirectoryName = "profile-content"\n'
                'const profileContentBlobDirectory = "blobs"\n'
                'const profileContentBlobSuffix    = ".blob"\n'
                "func (s *fileProfileContentBlobStore) Ensure() {\n"
                "  temporary, err := s.writeTempLocked(body)\n"
                "  err = s.ops.Rename(temporary, path)\n"
                "  err = s.syncDirectoryLocked()\n"
                "}\n"
                "func (s *fileProfileContentBlobStore) Read() {}\n"
                "func (s *fileProfileContentBlobStore) Prune() {}\n"
                "func (s *stateStore) pruneProfileContentBlobsAtStartupLocked() {}\n"
                "func (s *fileProfileContentBlobStore) writeTempLocked() {\n"
                "  io.Copy(file, bytes.NewReader(body))\n"
                "  file.Sync()\n"
                "  file.Close()\n"
                "}\n"
                "func done() {}\n"
            )
            blob_store.write_text(blob_source, encoding="utf-8")

            self.assertEqual([], check_profile_content_blob_boundary(repository))

            mutations = {
                "inline_body": (
                    state,
                    state_source.replace('`json:"-"`', '`json:"content"`'),
                    "profile content blob boundary must retain",
                ),
                "schema_regression": (
                    persistence,
                    persistence_source.replace(
                        "profileContentReferenceStateSchema = 10",
                        "profileContentReferenceStateSchema = 9",
                    ),
                    "profile content blob boundary must retain",
                ),
                "commit_before_blob": (
                    persistence,
                    persistence_source.replace(
                        "  if err := s.ensureProfileContentBlobsLocked(); err != nil { return err }\n"
                        "  encoded, err := json.Marshal(stateEnvelope{\n",
                        "  encoded, err := json.Marshal(stateEnvelope{\n"
                        "  if err := s.ensureProfileContentBlobsLocked(); err != nil { return err }\n",
                    ),
                    "durable before encoding",
                ),
                "directory_sync_before_rename": (
                    blob_store,
                    blob_source.replace(
                        "  err = s.ops.Rename(temporary, path)\n"
                        "  err = s.syncDirectoryLocked()\n",
                        "  err = s.syncDirectoryLocked()\n"
                        "  err = s.ops.Rename(temporary, path)\n",
                    ),
                    "temp before rename before directory fsync",
                ),
            }
            for name, (path, mutated, expected) in mutations.items():
                with self.subTest(name=name):
                    state.write_text(state_source, encoding="utf-8")
                    persistence.write_text(persistence_source, encoding="utf-8")
                    blob_store.write_text(blob_source, encoding="utf-8")
                    path.write_text(mutated, encoding="utf-8")
                    violations = check_profile_content_blob_boundary(repository)
                    self.assertTrue(
                        any(expected in item.detail for item in violations),
                        [item.detail for item in violations],
                    )

    def test_runtime_history_sqlite_boundary_rejects_json_and_commit_regressions(
        self,
    ) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            appservice = repository / "internal/appservice"
            appservice.mkdir(parents=True, exist_ok=True)
            state = appservice / "state.go"
            state_source = (
                "type stateFile struct {\n"
                '  RuntimeHistoryRef runtimeHistoryReference `json:"-"`\n'
                "}\n"
                "type stateStore struct {\n"
                "  runtimeHistory runtimeHistoryStore\n"
                "  businessVersion model.StateVersion\n"
                "}\n"
            )
            state.write_text(state_source, encoding="utf-8")
            persistence = appservice / "state_persistence.go"
            persistence_source = (
                "const runtimeHistorySQLiteStateSchema = 11\n"
                "type businessStateFile struct { Last string }\n"
                "func businessStateFromState(state stateFile) businessStateFile { return businessStateFile{} }\n"
                "func decode() error { return errors.New(\"runtime history reference is required\") }\n"
                "func (s *stateStore) writeLockedFrom(before *stateFile, updates ...interactionRow) error {\n"
                "  if pure { return s.runtimeHistory.Commit(reference, delta, nextVersion) }\n"
                "  prepareErr = s.runtimeHistory.PrepareReset(reference, snapshot, nextVersion)\n"
                "  prepareErr = s.runtimeHistory.Prepare(reference, delta, nextVersion)\n"
                "  encoded, err := json.Marshal(struct { State businessStateFile }{\n"
                "    State:          businessStateFromState(s.state),\n"
                "  })\n"
                "  commitErr := s.backend.Commit(encoded, s.committedSnapshot)\n"
                "  promoteErr := s.runtimeHistory.Promote(reference, nextVersion)\n"
                "  return errors.Join(commitErr, promoteErr)\n"
                "}\n"
                "func done() {}\n"
            )
            persistence.write_text(persistence_source, encoding="utf-8")
            history_store = appservice / "runtime_history_store.go"
            history_store_source = (
                'const runtimeHistoryDatabaseName  = "netpilot-runtime-history.sqlite3"\n'
                "type runtimeHistoryStore interface { PrepareReset() }\n"
                "type runtimeHistoryTransactionError struct{}\n"
            )
            history_store.write_text(history_store_source, encoding="utf-8")
            sqlite = appservice / "runtime_history_sqlite.go"
            sqlite_source = (
                'import _ "github.com/ncruces/go-sqlite3/driver"\n'
                "const maxRuntimeHistoryDatabaseBytes = 1\n"
                "// PRAGMA journal_mode = DELETE\n"
                "// PRAGMA synchronous = FULL\n"
                "// PRAGMA max_page_count\n"
                "// CREATE TABLE IF NOT EXISTS runtime_history_observations\n"
                "// CREATE TABLE IF NOT EXISTS runtime_history_metric_samples\n"
                "// CREATE TABLE IF NOT EXISTS runtime_history_changes\n"
                "// CREATE TABLE IF NOT EXISTS runtime_history_pending_meta\n"
                "// replace_database\n"
                "// runtime_history_observations_owner_time_idx\n"
                "// runtime_history_metric_owner_time_idx\n"
                "func create(path string) {\n"
                "  os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)\n"
                "}\n"
            )
            sqlite.write_text(sqlite_source, encoding="utf-8")

            self.assertEqual([], check_runtime_history_sqlite_boundary(repository))

            mutations = {
                "history_in_json": (
                    persistence,
                    persistence_source.replace(
                        "type businessStateFile struct { Last string }",
                        "type businessStateFile struct { Observations []string }",
                    ),
                    "business JSON must exclude",
                ),
                "raw_state_projection": (
                    persistence,
                    persistence_source.replace(
                        "State:          businessStateFromState(s.state)",
                        "State:          s.state",
                    ),
                    "explicit business projection",
                ),
                "promote_before_publish": (
                    persistence,
                    persistence_source.replace(
                        "  commitErr := s.backend.Commit(encoded, s.committedSnapshot)\n"
                        "  promoteErr := s.runtimeHistory.Promote(reference, nextVersion)\n",
                        "  promoteErr := s.runtimeHistory.Promote(reference, nextVersion)\n"
                        "  commitErr := s.backend.Commit(encoded, s.committedSnapshot)\n",
                    ),
                    "prepare SQLite before JSON publication",
                ),
                "public_database_mode": (
                    sqlite,
                    sqlite_source.replace("0o600", "0o644"),
                    "runtime history SQLite boundary must retain",
                ),
                "no_identity_reset_marker": (
                    sqlite,
                    sqlite_source.replace("replace_database", "legacy_reset"),
                    "runtime history SQLite boundary must retain",
                ),
            }
            originals = {
                state: state_source,
                persistence: persistence_source,
                history_store: history_store_source,
                sqlite: sqlite_source,
            }
            for name, (path, mutated, expected) in mutations.items():
                with self.subTest(name=name):
                    for original_path, source in originals.items():
                        original_path.write_text(source, encoding="utf-8")
                    path.write_text(mutated, encoding="utf-8")
                    violations = check_runtime_history_sqlite_boundary(repository)
                    self.assertTrue(
                        any(expected in item.detail for item in violations),
                        [item.detail for item in violations],
                    )

    def test_core_state_sqlite_boundary_rejects_split_authority_regressions(
        self,
    ) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            appservice = repository / "internal/appservice"
            appservice.mkdir(parents=True, exist_ok=True)
            state = appservice / "state.go"
            state_source = (
                "type stateStore struct {\n"
                "  coreState         *sqliteCoreStateStore\n"
                "}\n"
                "func newFileStore(dataDir string) {\n"
                "  inspectCoreStateTombstone(dataDir)\n"
                "  errors.New(\"Core SQLite database is missing after schema-13 installation\")\n"
                "  newSQLiteRuntimeHistoryStore(dataDir)\n"
                "  coreState.Installed()\n"
                "  store.loadInstalledCoreState(coreState)\n"
                "  coreState.Initialize(&store.state, store.version)\n"
                "  ensureCoreStateTombstone(dataDir, store.runtimeHistoryRef, tombstone)\n"
                "}\n"
                "func done() {}\n"
            )
            state.write_text(state_source, encoding="utf-8")
            persistence = appservice / "state_persistence.go"
            persistence_source = (
                "func (s *stateStore) writeLockedFrom(before *stateFile, updates ...interactionRow) error {\n"
                "  if s.coreState != nil {\n"
                "    return s.writeCoreStateLockedFrom(before, updates...)\n"
                "  }\n"
                "  return s.backend.Commit(encoded, s.committedSnapshot)\n"
                "}\n"
                "func (s *stateStore) writeCoreStateLockedFrom(before *stateFile, updates ...interactionRow) error {\n"
                "  s.ensureProfileContentBlobsLocked()\n"
                "  return s.coreState.Commit(\n"
                "}\n"
                "func done() {}\n"
            )
            persistence.write_text(persistence_source, encoding="utf-8")
            core = appservice / "core_state_sqlite.go"
            core_source = (
                "const coreStateSQLiteStorageSchema         = 33\n"
                "type coreBusinessStateFile struct { Last string }\n"
                "type sqliteCoreStateStore struct {\n"
                "  history *sqliteRuntimeHistoryStore\n"
                "}\n"
                "func (store *sqliteCoreStateStore) LoadRecovery() {\n"
                "  validateAndNormalizeStoredCoreMutationJournal(&state)\n"
                "}\n"
                "func (store *sqliteCoreStateStore) ResetFromRecovery() {}\n"
                "func preserveCoreMutationForRecovery() {}\n"
                "func coreMutationJournalEqual() {}\n"
                "func (store *sqliteCoreStateStore) Load() {\n"
                "  validateAndNormalizeStoredCoreMutationJournal(&state)\n"
                "}\n"
                "func (store *sqliteCoreStateStore) Commit() {\n"
                "  store.history.beginWrite()\n"
                "  captureCoreMutationGCHistory(tx, &gcDeletions)\n"
                "  replaceCoreRecoveryCheckpoint(tx, before, expectedVersion, len(gcDeletions), expectedPayload)\n"
                "  syncTargetEvidence(tx, previousRows, nextRows, known, &staged.image.inventory)\n"
                "  tx.Exec(`UPDATE core_business_state`)\n"
                "  syncCoreMutationJournal()\n"
                "  applyRuntimeHistoryDelta(tx, historyDelta)\n"
                "  writeRuntimeHistoryMetadata(tx, reference, targetVersion)\n"
                "  writeCoreStateMetadata(tx, coreStateMetadataFromState(after, targetVersion))\n"
                "  writeCoreMutationGCWitness(tx, gcDeletions, before, after, expectedVersion.Generation, targetVersion.Generation, targetVersion.Lineage, coreMutationGCNow(store))\n"
                "  tx.Commit()\n"
                "}\n"
                "func done() {}\n"
            )
            core.write_text(core_source, encoding="utf-8")
            sqlite = appservice / "runtime_history_sqlite.go"
            sqlite_source = (
                "const runtimeHistoryDatabaseSchemaVersion  = 10\n"
                "const maxCoreStateDatabaseOverheadBytes = 1\n"
                "const maxCore = 2*maxStateSnapshotBytes + maxRuntimeHistoryDatabaseBytes + maxCoreStateDatabaseOverheadBytes\n"
                "// CREATE TABLE IF NOT EXISTS core_state_meta\n"
                "// CREATE TABLE IF NOT EXISTS core_business_state\n"
                "// CREATE TABLE IF NOT EXISTS core_mutation_journal\n"
                "// CREATE TABLE IF NOT EXISTS core_state_recovery\n"
                "// CREATE TABLE IF NOT EXISTS core_mutation_journal_history\n"
                "// core_mutation_journal_created_idx\n"
                "// core_mutation_journal_state_created_idx\n"
                "// installed_generation INTEGER NOT NULL\n"
                "// superseded_generation INTEGER NOT NULL\n"
                "func (store *sqliteRuntimeHistoryStore) initializeConnection() {\n"
                "  store.db.QueryRow(\"PRAGMA user_version\")\n"
                "  if schemaVersion >= 4 { validateRuntimeHistorySQLiteSchema(store.db) }\n"
                "  pragmas := []string{}\n"
                "  if schemaVersion < 4 { store.db.Exec(runtimeHistorySQLiteSchema) } else if schemaVersion == 4 || schemaVersion == 5 {\n"
                "    store.beginWrite()\n"
                "    tx.Exec(coreMutationGCWitnessSchema)\n"
                "    tx.Exec(fmt.Sprintf(\"PRAGMA user_version = %d\", runtimeHistoryDatabaseSchemaVersion))\n"
                "    tx.Commit()\n"
                "  } else if schemaVersion == 0 {}\n"
                "  validateRuntimeHistorySQLiteSchema(store.db)\n"
                "}\n"
                "func done() {}\n"
            )
            sqlite.write_text(sqlite_source, encoding="utf-8")
            blobs = appservice / "profile_content_blob.go"
            blobs_source = (
                "func gc() {\n"
                "  s.coreState.LoadRecovery()\n"
                "  errors.Is(err, errCoreStateNoRecovery)\n"
                "}\n"
            )
            blobs.write_text(blobs_source, encoding="utf-8")
            tombstone = appservice / "core_state_tombstone.go"
            tombstone_source = (
                'const coreStateTombstoneStorage  = "core_sqlite"\n'
                "type coreStateTombstone struct {}\n"
                "func ensure() {\n"
                "  value := struct { SchemaVersion int }{\n"
                "    SchemaVersion: coreStateSQLiteStorageSchema,\n"
                "  }\n"
                "  atomicWriteFile(path, value, 0o600)\n"
                "  os.Remove(previousPath)\n"
                "  syncDirectory(dataDir)\n"
                "}\n"
            )
            tombstone.write_text(tombstone_source, encoding="utf-8")

            retention_test = repository / "ui/flutter/android/app/src/androidTest/kotlin/app/netpilot/android/AndroidUpgradeRetentionInstrumentedTest.kt"
            retention_test.parent.mkdir(parents=True, exist_ok=True)
            retention_source = "const val EXPECTED_CORE_STORAGE_SCHEMA = 33\n"
            retention_test.write_text(retention_source, encoding="utf-8")

            self.assertEqual([], check_core_state_sqlite_boundary(repository))

            mutations = {
                "stale_android_upgrade_schema": (
                    retention_test,
                    retention_source.replace("= 33", "= 32"),
                    "Android retained-upgrade schema expectation must match Core storage schema",
                ),
                "missing_android_upgrade_schema": (
                    retention_test,
                    "// accidentally removed the retained-upgrade assertion\n",
                    "Android retained-upgrade schema expectation must match Core storage schema",
                ),
                "previous_state_schema": (
                    core,
                    re.sub(r"coreStateSQLiteStorageSchema\s*=\s*33", "coreStateSQLiteStorageSchema = 32", core_source, count=1),
                    "coreStateSQLiteStorageSchema = 33",
                ),
                "unreviewed_future_state_schema": (
                    core,
                    re.sub(r"coreStateSQLiteStorageSchema\s*=\s*33", "coreStateSQLiteStorageSchema = 34", core_source, count=1),
                    "coreStateSQLiteStorageSchema = 33",
                ),
                "previous_physical_schema": (
                    sqlite, sqlite_source.replace("runtimeHistoryDatabaseSchemaVersion  = 10", "runtimeHistoryDatabaseSchemaVersion  = 9"),
                    "runtimeHistoryDatabaseSchemaVersion  = 10",
                ),
                "future_physical_schema": (
                    sqlite, sqlite_source.replace("runtimeHistoryDatabaseSchemaVersion  = 10", "runtimeHistoryDatabaseSchemaVersion  = 11"),
                    "runtimeHistoryDatabaseSchemaVersion  = 10",
                ),
                "legacy_json_authority": (
                    persistence,
                    persistence_source.replace("if s.coreState != nil {", "if false {"),
                    "production writes must dispatch",
                ),
                "journal_in_business_blob": (
                    core,
                    core_source.replace(
                        "type coreBusinessStateFile struct { Last string }",
                        "type coreBusinessStateFile struct { MutationJournal map[string]string }",
                    ),
                    "business BLOB must exclude",
                ),
                "commit_before_metadata": (
                    core,
                    core_source.replace(
                        "  writeCoreStateMetadata(tx, coreStateMetadataFromState(after, targetVersion))\n"
                        "  writeCoreMutationGCWitness(tx, gcDeletions, before, after, expectedVersion.Generation, targetVersion.Generation, targetVersion.Lineage, coreMutationGCNow(store))\n"
                        "  tx.Commit()\n",
                        "  tx.Commit()\n"
                        "  writeCoreStateMetadata(tx, coreStateMetadataFromState(after, targetVersion))\n"
                        "  writeCoreMutationGCWitness(tx, gcDeletions, before, after, expectedVersion.Generation, targetVersion.Generation, targetVersion.Lineage, coreMutationGCNow(store))\n",
                    ),
                    "one ordered SQLite transaction",
                ),
                "detached_scoped_evidence": (
                    core,
                    core_source.replace("  syncTargetEvidence(tx, previousRows, nextRows, known, &staged.image.inventory)\n", ""),
                    "one ordered SQLite transaction",
                ),
                "missing_gc_history_capture": (
                    core,
                    core_source.replace("  captureCoreMutationGCHistory(tx, &gcDeletions)\n", ""),
                    "one ordered SQLite transaction",
                ),
                "missing_atomic_gc_witness": (
                    core,
                    core_source.replace("  writeCoreMutationGCWitness(tx, gcDeletions, before, after, expectedVersion.Generation, targetVersion.Generation, targetVersion.Lineage, coreMutationGCNow(store))\n", ""),
                    "one ordered SQLite transaction",
                ),
                "gc_witness_after_commit": (
                    core,
                    core_source.replace(
                        "  writeCoreMutationGCWitness(tx, gcDeletions, before, after, expectedVersion.Generation, targetVersion.Generation, targetVersion.Lineage, coreMutationGCNow(store))\n  tx.Commit()\n",
                        "  tx.Commit()\n  writeCoreMutationGCWitness(tx, gcDeletions, before, after, expectedVersion.Generation, targetVersion.Generation, targetVersion.Lineage, coreMutationGCNow(store))\n",
                    ),
                    "one ordered SQLite transaction",
                ),
                "missing_gc_table_migration": (
                    sqlite,
                    sqlite_source.replace("    tx.Exec(coreMutationGCWitnessSchema)\n", ""),
                    "atomically install the GC witness table",
                ),
                "gc_table_created_after_version_commit": (
                    sqlite,
                    sqlite_source.replace(
                        "    tx.Exec(coreMutationGCWitnessSchema)\n", "",
                    ).replace(
                        "    tx.Commit()\n",
                        "    tx.Commit()\n    tx.Exec(coreMutationGCWitnessSchema)\n",
                    ),
                    "atomically install the GC witness table",
                ),
                "second_database": (
                    core,
                    core_source + "func split() { sql.Open(\"sqlite3\", path) }\n",
                    "reuse the runtime-history SQLite authority",
                ),
                "recovery_not_gc_root": (
                    blobs,
                    blobs_source.replace("s.coreState.LoadRecovery()", "loadLegacyPrevious()"),
                    "Core state SQLite boundary must retain",
                ),
                "missing_recovery_capacity": (
                    sqlite,
                    sqlite_source.replace(
                        "2*maxStateSnapshotBytes + maxRuntimeHistoryDatabaseBytes +",
                        "maxStateSnapshotBytes + maxRuntimeHistoryDatabaseBytes +",
                    ),
                    "Core state SQLite boundary must retain",
                ),
                "future_schema_after_ddl": (
                    sqlite,
                    sqlite_source.replace(
                        "  store.db.QueryRow(\"PRAGMA user_version\")\n", "",
                    ).replace(
                        "  pragmas := []string{}\n",
                        "  pragmas := []string{}\n  store.db.QueryRow(\"PRAGMA user_version\")\n",
                    ),
                    "reject future versions before writes",
                ),
                "missing_payload_migration_preflight": (
                    sqlite,
                    sqlite_source.replace("if schemaVersion >= 4 {", "if false {"),
                    "validate existing v4+ objects before migration",
                ),
                "database_open_before_tombstone": (
                    state,
                    state_source.replace(
                        "  inspectCoreStateTombstone(dataDir)\n"
                        "  errors.New(\"Core SQLite database is missing after schema-13 installation\")\n"
                        "  newSQLiteRuntimeHistoryStore(dataDir)\n",
                        "  newSQLiteRuntimeHistoryStore(dataDir)\n"
                        "  inspectCoreStateTombstone(dataDir)\n"
                        "  errors.New(\"Core SQLite database is missing after schema-13 installation\")\n",
                    ),
                    "inspect its tombstone before opening SQLite",
                ),
                "legacy_previous_not_retired": (
                    tombstone,
                    tombstone_source.replace("  os.Remove(previousPath)\n", ""),
                    "Core state SQLite boundary must retain",
                ),
            }
            originals = {
                state: state_source,
                persistence: persistence_source,
                core: core_source,
                sqlite: sqlite_source,
                blobs: blobs_source,
                tombstone: tombstone_source,
                retention_test: retention_source,
            }
            for name, (path, mutated, expected) in mutations.items():
                with self.subTest(name=name):
                    for original_path, source in originals.items():
                        original_path.write_text(source, encoding="utf-8")
                    path.write_text(mutated, encoding="utf-8")
                    violations = check_core_state_sqlite_boundary(repository)
                    self.assertTrue(
                        any(expected in item.detail for item in violations),
                        [item.detail for item in violations],
                    )

    def test_profile_detail_read_projection_retains_detachment(self) -> None:
        source_root = Path(__file__).resolve().parents[2]
        relative = "internal/appservice/"
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            (repository / relative).mkdir(parents=True)
            detail = repository / relative / "profile_detail.go"
            projection = repository / relative / "profile_read_projection.go"
            original_detail = (source_root / relative / detail.name).read_text()
            original_projection = (source_root / relative / projection.name).read_text()
            detail.write_text(original_detail)
            projection.write_text(original_projection)
            self.assertEqual([], check_profile_detail_boundary(repository))
            projection.write_text(original_projection.replace(
                "cloneProfile(profile)", "cloneProfile(\n/* formatting only */ profile\n)",
            ))
            self.assertEqual([], check_profile_detail_boundary(repository))
            projection.write_text(original_projection.replace(
                "projected := cloneProfile(profile)",
                "// projected := cloneProfile(profile)\nprojected := profile",
            ))
            self.assertTrue(any("clone before" in v.detail for v in check_profile_detail_boundary(repository)))
            projection.write_text(original_projection)
            detail.write_text(original_detail.replace(
                "projectProfileReadModel(stored.Profile, stored.Content)", "stored.Profile",
            ))
            self.assertTrue(any("detached read projection" in v.detail for v in check_profile_detail_boundary(repository)))
            detail.write_text(original_detail)
            projection.unlink()
            self.assertTrue(any("clone before" in v.detail for v in check_profile_detail_boundary(repository)))

    def test_profile_detail_boundary_rejects_duplicate_metadata_and_mock_summary_hydration(
        self,
    ) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            read_models = repository / "contracts/netpilot/v1/read_models.proto"
            read_models.parent.mkdir(parents=True, exist_ok=True)
            read_models.write_text(
                "message ProfileSummary {\n"
                "  string id = 1;\n"
                "  reserved 12;\n"
                "  reserved \"compile_summary\";\n"
                "}\n"
                "message ListProfilesResponse {\n"
                "  string active_profile_id = 1;\n"
                "  repeated ProfileSummary profiles = 2;\n"
                "  string next_page_token = 3;\n"
                "  StateVersion state_version = 4;\n"
                "}\n"
                "message GetProfileDetailRequest {\n"
                "  string profile_id = 1;\n"
                "  string expected_content_sha256 = 2;\n"
                "  optional StateVersion minimum_state_version = 3;\n"
                "}\n"
                "message GetProfileDetailResponse {\n"
                "  Profile profile = 1;\n"
                "  int64 updated_unix_seconds = 2;\n"
                "  StateVersion state_version = 3;\n"
                "}\n",
                encoding="utf-8",
            )
            mock_dispatch = (
                repository
                / "ui/flutter/lib/bridge/mock_bridge/mock_dispatch.dart"
            )
            mock_dispatch.parent.mkdir(parents=True, exist_ok=True)
            mock_dispatch.write_text(
                "if (operation == common.Operation.OPERATION_GET_PROFILE_DETAIL) {\n"
                "  final record = _savedProfiles[profileID];\n"
                "}\n"
                "if (operation == common.Operation.OPERATION_ACTIVATE_PROFILE) {}\n",
                encoding="utf-8",
            )

            self.assertEqual([], check_profile_detail_boundary(repository))

            source = read_models.read_text(encoding="utf-8")
            read_models.write_text(
                source.replace(
                    "  StateVersion state_version = 3;\n",
                    "  StateVersion state_version = 3;\n"
                    "  string content_sha256 = 4;\n",
                ),
                encoding="utf-8",
            )
            violations = check_profile_detail_boundary(repository)
            self.assertTrue(
                any("exact three-field" in item.detail for item in violations)
            )
            self.assertTrue(
                any("only inside Profile" in item.detail for item in violations)
            )

            read_models.write_text(source, encoding="utf-8")
            mock_dispatch.write_text(
                mock_dispatch.read_text(encoding="utf-8").replace(
                    "_savedProfiles[profileID]",
                    "_mockProfileList()",
                ),
                encoding="utf-8",
            )
            violations = check_profile_detail_boundary(repository)
            self.assertTrue(
                any("independent full profile store" in item.detail for item in violations)
            )

            mock_dispatch.write_text(
                mock_dispatch.read_text(encoding="utf-8").replace(
                    "_mockProfileList()",
                    "_savedProfiles[profileID]",
                ),
                encoding="utf-8",
            )
            read_models.write_text(
                source.replace(
                    "repeated ProfileSummary profiles = 2;",
                    "repeated Profile profiles = 2;",
                ),
                encoding="utf-8",
            )
            violations = check_profile_detail_boundary(repository)
            self.assertTrue(
                any("repeated ProfileSummary" in item.detail for item in violations)
            )

    def test_profile_detail_boundary_rejects_ui_bypass_and_retired_compile_owner(
        self,
    ) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            bypass = repository / "ui/flutter/lib/home/bypass.dart"
            bypass.parent.mkdir(parents=True, exist_ok=True)
            bypass.write_text(
                "Future<void> load() => bridge.getProfileDetail('id');\n",
                encoding="utf-8",
            )
            workspace = (
                repository
                / "ui/flutter/lib/profile/profile_workspace_state.dart"
            )
            workspace.parent.mkdir(parents=True, exist_ok=True)
            workspace.write_text(
                "final CompileSummaryView? compileSummary = null;\n",
                encoding="utf-8",
            )

            violations = check_profile_detail_boundary(repository)

            self.assertTrue(
                any("ProfileHydrationSnapshotLoader" in item.detail for item in violations)
            )
            self.assertTrue(
                any("profile catalogue owner" in item.detail for item in violations)
            )

    def test_historical_pending_operation_card_cannot_fabricate_a_full_profile(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            card = repository / 'ui/flutter/lib/activity/target_operation_pending_card.dart'
            card.parent.mkdir(parents=True)
            card.write_text('final fakeProfile = ProfileView();\n')
            self.assertTrue(any('full ProfileView construction' in v.detail for v in check_profile_detail_boundary(repository)))

    def test_profile_detail_boundary_rejects_compat_profile_fabrication(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            compat = repository / "ui/flutter/lib/profile/compat.dart"
            compat.parent.mkdir(parents=True, exist_ok=True)
            compat.write_text(
                "final ProfileRecordView? record = null;\n"
                "final CompileSummaryView? summary = null;\n"
                "final compileSummary = summary;\n"
                "ProfileView fromSummary(ProfileSummaryView value) => ProfileView(\n"
                "  id: value.id,\n"
                ");\n"
                "ProfileView fromSummaryJson(Map<String, dynamic> value) => "
                "ProfileView.fromJson(value);\n",
                encoding="utf-8",
            )

            violations = check_profile_detail_boundary(repository)
            details = [item.detail for item in violations]

            for symbol in (
                "ProfileRecordView",
                "CompileSummaryView",
                "compileSummary",
            ):
                self.assertTrue(
                    any(symbol in detail for detail in details),
                    details,
                )
            self.assertTrue(
                any("full ProfileView construction" in detail for detail in details),
                details,
            )
            self.assertTrue(
                any("ProfileView.fromJson" in detail for detail in details),
                details,
            )

    def test_profile_detail_boundary_allows_explicit_full_profile_owners(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            sources = {
                "ui/flutter/lib/bridge/models/profile_models.dart": (
                    "class ProfileView {\n"
                    "  ProfileView();\n"
                    "  factory ProfileView.fromJson(Map<String, dynamic> value) => "
                    "ProfileView();\n"
                    "}\n"
                ),
                "ui/flutter/lib/bridge/control_v1_adapters.dart": (
                    "ProfileDetailView controlV1ProfileDetailView() => throw '';\n"
                    "ProfileSummaryView controlV1ProfileSummaryView() => throw '';\n"
                    "ProfileView adaptProfile() => ProfileView();\n"
                ),
                "ui/flutter/lib/bridge/mock_control_v1_client.dart": (
                    "ProfileView readIndependentRecord(Map<String, dynamic> value) => "
                    "ProfileView.fromJson(value);\n"
                ),
                "ui/flutter/lib/bridge/gen/legacy.dart": (
                    "final ProfileRecordView? generatedRecord = null;\n"
                    "final compileSummary = ProfileView.fromJson(const {});\n"
                ),
            }
            for relative, source in sources.items():
                path = repository / relative
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(source, encoding="utf-8")

            violations = check_profile_detail_boundary(repository)
            forbidden_details = [
                item.detail
                for item in violations
                if "profile catalogue owner" in item.detail
                or "full ProfileView construction" in item.detail
                or "ProfileView.fromJson" in item.detail
            ]

            self.assertEqual([], forbidden_details)

    def test_retired_core_utility_json_entrypoints_cannot_return(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            sources = {
                "mobile/netpilot/netpilot.go": (
                    "package netpilot\n\n"
                    "func Initialize(input string) string { return input }\n"
                    "func Flush(input string) string { return input }\n"
                    "func Close(input string) string { return input }\n"
                    "func PrepareTunnelArtifact(input string) string { return input }\n"
                    "func RedactText(input string) string { return input }\n"
                ),
                "internal/appservice/json_adapters.go": (
                    "package appservice\n\n"
                    "func InitializeJSON(input string) string { return input }\n"
                    "func PrepareTunnelArtifactJSON(input string) string { return input }\n"
                    "func RedactTextJSON(input string) string { return input }\n"
                ),
                "internal/appservice/state_lifecycle.go": (
                    "package appservice\n\n"
                    "func FlushJSON(input string) string { return input }\n"
                    "func CloseJSON(input string) string { return input }\n"
                ),
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/LegacyUtilities.kt": (
                    "val initialize = Netpilot.initialize(\"{}\")\n"
                    "val flush = Netpilot::flush\n"
                    "val close = Netpilot.close(\"{}\")\n"
                    "val artifact = Netpilot.prepareTunnelArtifact(\"{}\")\n"
                    "val redacted = Netpilot.redactText(\"{}\")\n"
                ),
            }
            for relative, content in sources.items():
                path = repository / relative
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(content, encoding="utf-8")

            violations = check_retired_core_utility_json_boundaries(repository)

        self.assertEqual(len(violations), 15)
        self.assertEqual(
            10,
            sum("must not be restored" in item.detail for item in violations),
        )
        self.assertEqual(
            5,
            sum("Android Core utility" in item.detail for item in violations),
        )

    def test_retired_android_vpn_runtime_owner_cannot_return(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "RestoredVpnOwner.kt"
            )
            source.parent.mkdir(parents=True)
            source.write_text(
                "val codec = AndroidVpnIntentCodec\n"
                "val entry = AndroidVpnServiceStartEntry.Legacy\n"
                "val mode = AndroidVpnServiceControlMode.Legacy\n"
                "val repository: AndroidTunnelSessionRepository? = null\n"
                "val startPlanner: AndroidVpnStartCommandPlanner? = null\n"
                "val tunnelPlanner: AndroidVpnTunnelStartPlanner? = null\n"
                "val scheduler: AndroidRuntimeReloadScheduler? = null\n"
                "val applier: AndroidRuntimeReloadApplier? = null\n"
                "val failCloser: AndroidRuntimeReloadFailCloser<*, *>? = null\n"
                "val reloadPlanner: AndroidServiceReloadPlanner? = null\n"
                "val reloadCoordinator: AndroidServiceReloadCoordinator? = null\n"
                "val foregroundBinding: AndroidVpnForegroundSessionBinding? = null\n"
                "val oldStatus: RuntimeReloadStatus? = null\n"
                "val stickyKey = \"vpn_service_sticky_restart_count\"\n"
                "val reloadKey = \"runtime_reload_pending\"\n"
                "val blockingRunner: AndroidBlockingNativeOperationRunner? = null\n"
                "val boundedCleanup: AndroidBoundedNativeCleanup<*>? = null\n"
                "val timeoutPlanner: AndroidNativeOperationTimeoutPlanner? = null\n"
                "val startPreparer: AndroidTunnelStartPreparer? = null\n"
                "val permissionState: AndroidVpnPermissionProcessState? = null\n"
                "val permissionRead: AndroidVpnPermissionRecoveryRead? = null\n"
                "val resumeOwner: AndroidVpnPermissionResumeOwner? = null\n"
                "val requestRegistry: AndroidVpnPermissionRequestRegistry? = null\n"
                "val resumeDecision: AndroidVpnPermissionResumeDecision? = null\n"
                "val resumePlanner: AndroidVpnPermissionResumePlanner? = null\n"
                "val pathReloader: PathRuntimeReloader? = null\n"
                "val pathDecision = shouldReloadForProbe(null, null, sample)\n"
                "val admission: AndroidPlatformStateAdmissionException? = null\n"
                "val quarantine: AndroidTunnelSessionQuarantine? = null\n"
                "val recovery: AndroidTunnelSessionRecoveryResult? = null\n"
                "val monitorDecision: AndroidRuntimeMonitorDecision? = null\n"
                "val monitorDecisionCallback = ::onDecisionChanged\n"
                "val monitorDecisionPublisher = ::publishDecisionIfCurrent\n"
                "fun statusMap(): Map<String, Any?> = AndroidVpnProcessController.statusMap()\n"
                "val unsupported = UnsupportedAndroidControlV1UiTelemetryOperations\n",
                encoding="utf-8",
            )

            violations = check_retired_android_vpn_runtime_owner(repository)

        self.assertEqual(35, len(violations))
        self.assertEqual(
            {
                "AndroidVpnIntentCodec",
                "AndroidVpnServiceStartEntry.Legacy",
                "AndroidVpnServiceControlMode.Legacy",
                "AndroidTunnelSessionRepository",
                "AndroidVpnStartCommandPlanner",
                "AndroidVpnTunnelStartPlanner",
                "AndroidRuntimeReloadScheduler",
                "AndroidRuntimeReloadApplier",
                "AndroidRuntimeReloadFailCloser",
                "AndroidServiceReloadPlanner",
                "AndroidServiceReloadCoordinator",
                "AndroidVpnForegroundSessionBinding",
                "RuntimeReloadStatus",
                "legacy sticky restart telemetry",
                "legacy runtime reload telemetry",
                "AndroidBlockingNativeOperationRunner",
                "AndroidBoundedNativeCleanup",
                "AndroidNativeOperationTimeoutPlanner",
                "AndroidTunnelStartPreparer",
                "AndroidVpnPermissionProcessState",
                "AndroidVpnPermissionRecoveryRead",
                "AndroidVpnPermissionResumeOwner",
                "AndroidVpnPermissionRequestRegistry",
                "AndroidVpnPermissionResumeDecision",
                "AndroidVpnPermissionResumePlanner",
                "PathRuntimeReloader",
                "shouldReloadForProbe",
                "AndroidPlatformStateAdmissionException",
                "AndroidTunnelSessionQuarantine",
                "AndroidTunnelSessionRecoveryResult",
                "AndroidRuntimeMonitorDecision",
                "runtime monitor onDecisionChanged callback",
                "runtime monitor publishDecisionIfCurrent callback",
                "VPN statusMap compatibility wrapper",
                "UnsupportedAndroidControlV1UiTelemetryOperations",
            },
            {
                item.detail.split("owner ", 1)[1].split(" must", 1)[0]
                for item in violations
            },
        )

    def test_durable_android_vpn_runtime_owner_symbols_are_allowed(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "DurableVpnOwner.kt"
            )
            source.parent.mkdir(parents=True)
            source.write_text(
                "val ticket = AndroidPlatformNativeServiceIntentCodec\n"
                "val authority: AndroidPlatformStateAuthority? = null\n",
                encoding="utf-8",
            )

            self.assertEqual(check_retired_android_vpn_runtime_owner(repository), [])

    def test_android_vpn_service_capability_ownership_fixture_is_complete(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            self._write_vpn_service_capability_ownership_markers(repository)

            violations = check_android_vpn_service_capability_ownership(repository)

        self.assertEqual([], violations)

    def test_android_tunnel_native_worker_cannot_restore_orphan_cancellation_lane(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            worker = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidTunnelNativeWorker.kt"
            )
            worker.parent.mkdir(parents=True)
            worker.write_text(
                "interface AndroidTunnelNativeDispatcher {\n"
                "  fun dispatchOperation(\n"
                "    name: String,\n"
                "    onDiscardedBeforeStart: (String) -> Unit,\n"
                "    action: () -> Unit,\n"
                "  ): Boolean\n"
                "  fun dispatchCancellation(name: String, action: () -> Unit): Boolean\n"
                "  fun cancelOutstandingOperations(reason: String): Long\n"
                "  fun completeCancellation(generation: Long)\n"
                "  fun awaitOperationQuiescence(timeoutMs: Long): Boolean\n"
                "  fun markRestartRequired(reason: String)\n"
                "}\n"
                "class AndroidTunnelNativeWorker {\n"
                "  val cancellationExecutor = singleExecutor(\"netpilot-tunnel-cancel\")\n"
                "  val discardCallbacks = mutableMapOf<Long, (String) -> Unit>()\n"
                "  fun accepted(id: Long, callback: (String) -> Unit) {\n"
                "    discardCallbacks.put(id, callback)\n"
                "  }\n"
                "  fun notify(outcome: Outcome) { notifyDiscarded(outcome.discarded) }\n"
                "  fun close() { operationExecutor.shutdownNow() }\n"
                "}\n",
                encoding="utf-8",
            )

            violations = check_android_vpn_service_capability_ownership(repository)

        orphaned = [
            item for item in violations if "orphan cancellation lane" in item.detail
        ]
        self.assertEqual(3, len(orphaned))
        self.assertEqual(
            {"dispatchCancellation", "cancellationExecutor", "netpilot-tunnel-cancel"},
            {item.detail.rsplit(": ", 1)[-1] for item in orphaned},
        )

    def test_android_vpn_service_cannot_restore_independent_capability_fields(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            service, _ = self._write_vpn_service_capability_ownership_markers(repository)
            source = service.read_text(encoding="utf-8").replace(
                "class NetpilotVpnService {\n",
                "class NetpilotVpnService {\n"
                "  private val durableProcessComposition = Any()\n"
                "  private val durableNativeLedgerCoordinator = Any()\n"
                "  private val durableRecoveryWakeScheduler = Any()\n"
                "  private val durableServiceExecutorOwner = Any()\n",
            )
            service.write_text(source, encoding="utf-8")

            violations = check_android_vpn_service_capability_ownership(repository)

        self.assertEqual(4, len(violations))
        self.assertTrue(
            all("independent durable capability field" in item.detail for item in violations)
        )

    def test_android_vpn_service_capability_and_lease_mutations_are_rejected(self) -> None:
        mutations = (
            (
                "private val instanceComposition =",
                "private val splitComposition =",
                "instance composition wiring is missing",
            ),
            (
                "instanceComposition.bindCapability(composition)",
                "instanceComposition.bindCapability(composition) { "
                "instanceComposition.requireCapability() }",
                "factory must not call back into its composition handle",
            ),
            (
                "operationLease.tryStart()",
                "operationLease.isOpen()",
                "operationLease.tryStart()",
            ),
            (
                "operationLease.cancelBeforeStart()",
                "operationLease.closeReserved()",
                "operationLease.cancelBeforeStart()",
            ),
            (
                "finally { operationLease.close() }",
                "finally { recordOperationExit() }",
                "must close from finally",
            ),
            (
                "processController.mayFinalize(this, capability.ownerLease.generation)",
                "processController.isCurrent(this)",
                "must prove the exact capability owner generation",
            ),
            (
                "revokePrevious = previous::fenceDurableOwnershipForReplacement",
                "revokePrevious = previous::retireFrameworkNotificationReplay",
                "before replacement commit",
            ),
            (
                "invalidateDurableRecoverySession()",
                "snapshotDurableRecoverySession()",
                "replacement pre-commit fence must retain",
            ),
            (
                "durableAdmission.close()\n    invalidateDurableRecoverySession()",
                "invalidateDurableRecoverySession()\n    durableAdmission.close()",
                "must close admission before invalidating the recovery session",
            ),
            (
                "durableAdmission.close()",
                "durableAdmission.snapshot()",
                "replacement pre-commit fence must retain",
            ),
            (
                "durableCancellationOwner.establish(reason)",
                "recordCancellationIntent(reason)",
                "retirement must establish its exact native cancellation fence",
            ),
            (
                "durableCancellationOwner.establish(DURABLE_REPLACEMENT_RETIREMENT_REASON)",
                "recordCancellationIntent(DURABLE_REPLACEMENT_RETIREMENT_REASON)",
                "replacement pre-commit fence must retain",
            ),
            (
                "activeService !== this",
                "activeService === this",
                "asynchronous result presentation must retain",
            ),
            (
                "durableLifecycle.runIfActive",
                "durableLifecycle.canPublishSuccess",
                "asynchronous result presentation must retain",
            ),
            (
                "durableStartIdFence.finalizeIfLatest",
                "durableStartIdFence.isLatest",
                "asynchronous result presentation must retain",
            ),
        )
        for old, new, expected_detail in mutations:
            with self.subTest(marker=old), tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                service, _ = self._write_vpn_service_capability_ownership_markers(repository)
                source = service.read_text(encoding="utf-8")
                self.assertIn(old, source)
                service.write_text(source.replace(old, new, 1), encoding="utf-8")

                violations = check_android_vpn_service_capability_ownership(repository)

                self.assertTrue(
                    any(expected_detail in item.detail for item in violations),
                    [item.detail for item in violations],
                )

    def test_android_vpn_service_retryable_cleanup_cannot_restore_process_poison(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            service, _ = self._write_vpn_service_capability_ownership_markers(repository)
            source = service.read_text(encoding="utf-8")
            source = source.replace(
                "reportFailure = { message, failure -> recordEvent(message) },",
                "reportFailure = { message, failure -> markRestartRequired(message) },",
                1,
            ).replace(
                "    unadmittedForegroundCleanup.schedule(reason)\n"
                "    recordEvent(message)",
                "    unadmittedForegroundCleanup.schedule(reason)\n"
                "    markRestartRequired(message)",
                1,
            )
            service.write_text(source, encoding="utf-8")

            violations = check_android_vpn_service_capability_ownership(repository)

        details = [item.detail for item in violations]
        self.assertTrue(any("must not permanently poison retryable cleanup" in item for item in details))
        self.assertTrue(any("unadmitted foreground cleanup must not poison" in item for item in details))

    def test_android_vpn_service_process_cleanup_owner_mutations_are_rejected(self) -> None:
        mutations = (
            (
                "unadmittedForegroundCleanup.schedule(reason)",
                "Thread(cleanup).start()",
                "must use the process owner",
            ),
            (
                "durableAdmission.withOpen",
                "durableAdmission.withOwnerActive",
                "foreground cleanup wiring must retain durableAdmission.withOpen",
            ),
            (
                "durableLogicalCleanup.startForegroundAndMark",
                "durableLogicalCleanup.markForegroundStarted",
                "foreground cleanup wiring must retain durableLogicalCleanup.startForegroundAndMark",
            ),
            (
                "scheduleUnadmittedForegroundCleanup(reason)",
                "durableLogicalCleanup.attemptForegroundStop(cleanup)",
                "rejected start cleanup must use the process owner scheduler",
            ),
            (
                "val ownerLease = instanceComposition.ownerLeaseOrNull() ?: run { return }\n"
                "    notificationStartCoordinator.admitServiceStart(activeService === this)",
                "notificationStartCoordinator.admitServiceStart(activeService === this)\n"
                "    val ownerLease = instanceComposition.ownerLeaseOrNull() ?: run { return }",
                "must freeze its owner generation before durable Authority admission",
            ),
            (
                "val processEpoch = processCleanupInstance.processEpoch",
                "val processEpoch = requireDurableCapability().serviceIdentity.processEpoch",
                "durable retirement wiring must not restore requireDurableCapability()",
            ),
            (
                "durableRetirementCompletion.recordLedgerSuperseded()",
                "durableRetirementCompletion.recordLedgerRetired()",
                "must fence stale ledger checkpoint",
            ),
        )
        for old, new, expected_detail in mutations:
            with self.subTest(marker=old), tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                service, _ = self._write_vpn_service_capability_ownership_markers(repository)
                source = service.read_text(encoding="utf-8")
                self.assertIn(old, source)
                service.write_text(source.replace(old, new, 1), encoding="utf-8")

                violations = check_android_vpn_service_capability_ownership(repository)

                self.assertTrue(
                    any(expected_detail in item.detail for item in violations),
                    [item.detail for item in violations],
                )

        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            self._write_vpn_service_capability_ownership_markers(repository)
            owner = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidVpnServiceCleanupProcessOwner.kt"
            )
            source = owner.read_text(encoding="utf-8")
            owner.write_text(
                source.replace(
                    "AndroidNetpilotNativeRuntimeProcessIdentity.epoch()",
                    "AndroidPlatformNativeRuntimeProcessEpoch.random()",
                    1,
                ),
                encoding="utf-8",
            )

            violations = check_android_vpn_service_capability_ownership(repository)

        self.assertTrue(
            any("AndroidNetpilotNativeRuntimeProcessIdentity.epoch()" in item.detail for item in violations),
            [item.detail for item in violations],
        )

        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            self._write_vpn_service_capability_ownership_markers(repository)
            owner = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidVpnServiceCleanupProcessOwner.kt"
            )
            source = owner.read_text(encoding="utf-8")
            owner.write_text(
                source.replace(
                    "reservedDurableCapacity = DURABLE_RETIREMENT_RESERVATION",
                    "reservedDurableCapacity = 0",
                    1,
                ),
                encoding="utf-8",
            )

            violations = check_android_vpn_service_capability_ownership(repository)

        self.assertTrue(
            any("reservedDurableCapacity = DURABLE_RETIREMENT_RESERVATION" in item.detail for item in violations),
            [item.detail for item in violations],
        )

    def test_android_vpn_service_physical_commit_order_mutations_are_rejected(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            service, lifecycle = self._write_vpn_service_capability_ownership_markers(repository)
            service_source = service.read_text(encoding="utf-8").replace(
                "  resourcesReleased()\n  nativeWorker.completeCancellation(generation)\n",
                "  nativeWorker.completeCancellation(generation)\n  resourcesReleased()\n",
                1,
            )
            service.write_text(service_source, encoding="utf-8")
            lifecycle_source = lifecycle.read_text(encoding="utf-8").replace(
                "AndroidVpnServiceDurableRetirementPhase.ConfirmOwnerFreeCheckpoint",
                "AndroidVpnServiceDurableRetirementPhase.PhysicalAbandon",
                1,
            )
            lifecycle.write_text(lifecycle_source, encoding="utf-8")

            violations = check_android_vpn_service_capability_ownership(repository)

        details = [item.detail for item in violations]
        self.assertTrue(any("verify resources before releasing" in item for item in details))
        self.assertTrue(any("physical proof must commit before owner-free checkpoint" in item for item in details))

    def test_android_vpn_service_rejects_unbounded_command_executor_mutations(self) -> None:
        mutations = (
            (
                "ThreadPoolExecutor(",
                "Executors.newSingleThreadExecutor(",
                "must not use an unbounded queue",
            ),
            (
                "ArrayBlockingQueue<Runnable>(DURABLE_COMMAND_TASK_QUEUE_CAPACITY)",
                "LinkedBlockingQueue<Runnable>()",
                "ArrayBlockingQueue(DURABLE_COMMAND_TASK_QUEUE_CAPACITY)",
            ),
            (
                "ThreadPoolExecutor.AbortPolicy()",
                "ThreadPoolExecutor.CallerRunsPolicy()",
                "must retain ThreadPoolExecutor.AbortPolicy",
            ),
        )
        for old, new, expected_detail in mutations:
            with self.subTest(marker=old), tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                service, _ = self._write_vpn_service_capability_ownership_markers(repository)
                source = service.read_text(encoding="utf-8")
                self.assertIn(old, source)
                service.write_text(source.replace(old, new, 1), encoding="utf-8")

                violations = check_android_vpn_service_capability_ownership(repository)

                self.assertTrue(
                    any(expected_detail in item.detail for item in violations),
                    [item.detail for item in violations],
                )

    def test_android_vpn_lifecycle_timeout_and_state_mutations_are_rejected(self) -> None:
        mutations = (
            (
                "cleanupOwner.admitDurable(",
                "cleanupOwner.admitBestEffort(",
                "must retain cleanupOwner.admitDurable(",
            ),
            (
                "AndroidVpnServiceCleanupAttemptResult.AwaitSignal(",
                "AndroidVpnServiceCleanupAttemptResult.RetryAfter(",
                "must retain AndroidVpnServiceCleanupAttemptResult.AwaitSignal(",
            ),
            (
                "fun tryStart(",
                "fun start(",
                "must retain fun tryStart(",
            ),
            (
                "fun cancelBeforeStart(",
                "fun cancel(",
                "must retain fun cancelBeforeStart(",
            ),
            (
                "  Failed,\n",
                "  Abandoned,\n",
                "must retain exactly the five states",
            ),
            (
                "signalOperationQuiescence(signalTicket)",
                "recordOperationQuiescence(signalTicket)",
                "must signal its exact cleanup ticket after the lifecycle lock",
            ),
            (
                "AndroidVpnServiceDurableRetirementPhase.ConfirmOwnerFreeCheckpoint",
                "AndroidVpnServiceDurableRetirementPhase.PhysicalAbandon",
                "physical proof must commit before owner-free checkpoint",
            ),
        )
        for old, new, expected_detail in mutations:
            with self.subTest(marker=old), tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                _, lifecycle = self._write_vpn_service_capability_ownership_markers(repository)
                source = lifecycle.read_text(encoding="utf-8")
                self.assertIn(old, source)
                lifecycle.write_text(source.replace(old, new, 1), encoding="utf-8")

                violations = check_android_vpn_service_capability_ownership(repository)

                self.assertTrue(
                    any(expected_detail in item.detail for item in violations),
                    [item.detail for item in violations],
                )

    @staticmethod
    def _write_android_vpn_service_ingress_fixture(
        repository: Path,
    ) -> tuple[Path, Path]:
        android = (
            repository
            / "ui/flutter/android/app/src/main/kotlin/app/netpilot/android"
        )
        android.mkdir(parents=True, exist_ok=True)
        service = android / "NetpilotVpnService.kt"
        service.write_text(
            "override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int =\n"
            "  durableStartIdFence.withObservedFrameworkStart(startId) ingress@{\n"
            "    val validatedStart = try {\n"
            "      validatePostUnlockWake(androidVpnServiceFrameworkStartEnvelope(intent))\n"
            "    } catch (failure: Throwable) {\n"
            "      val preservedDurableOwner =\n"
            "        rejectMalformedServiceStartBeforeForeground(startId, failure)\n"
            "      return@ingress AndroidVpnServiceStartReturnModeInterception.select(\n"
            "        androidVpnServiceStartReturnMode(\n"
            "          AndroidVpnServiceStartReturnEvidence.RejectedBeforeValidation(\n"
            "            preservedDurableOwner,\n"
            "          ),\n"
            "        ),\n"
            "      ).frameworkStartResult()\n"
            "    }\n"
            "    withAndroidVpnFrameworkForegroundAcknowledged(\n"
            "      validatedStart = validatedStart,\n"
            "      acknowledge = { Unit },\n"
            "      onAcknowledgementFailure = { START_NOT_STICKY },\n"
            "      afterAcknowledgement = { envelope ->\n"
            "        val notificationStart = Unit\n"
            "        val command = "
            "DurableServiceStartCommand(startId, envelope, notificationStart, verifiedFrameworkStart)\n"
            "        enqueueDurableServiceStart(command)\n"
            "        AndroidVpnServiceStartReturnModeInterception.select(\n"
            "          androidVpnServiceStartReturnMode(\n"
            "            AndroidVpnServiceStartReturnEvidence.ForegroundAcknowledged(envelope),\n"
            "          ),\n"
            "        ).frameworkStartResult()\n"
            "      },\n"
            "    )\n"
            "  }\n"
            "private fun rejectMalformedServiceStartBeforeForeground(\n"
            "  startId: Int,\n"
            "  failure: Throwable,\n"
            "): Boolean {\n"
            "  val preservedDurableOwner = durableAdmission.withOpen {\n"
            "    durableLogicalCleanup.hasForegroundStart()\n"
            "  } == true\n"
            "  if (preservedDurableOwner) {\n"
            "    return true\n"
            "  }\n"
            "  if (durableStartIdFence.stopUnvalidatedIfLatest(startId)) {\n"
            "    Unit\n"
            "  }\n"
            "  return false\n"
            "}\n"
            "private fun enqueueDurableServiceStart(command: Command) =\n"
            "  AndroidNetpilotTunnelTransitions.dispatch(\"start\") { handle(command) }\n"
            "private fun handleDurableServiceStartOnActor(command: Command) {\n"
            "  notificationStartCoordinator.admitServiceStart(\n"
            "    isCurrentService = activeService === this,\n"
            "    startID = command.startId,\n"
            "    source = command.envelope.durableStartSource(),\n"
            "  )\n"
            "  supersedeDurableRecoveryForDispatch()\n"
            "  handleDurableDispatchOnActor(\n"
            "    envelope.ticket,\n"
            "    ownerLease,\n"
            "    command.startId,\n"
            "  )\n"
            "  durableRecoveryStartOwner.admitOrJoin(\n"
            "    command.startId,\n"
            "    envelope.takeoverRequestGeneration,\n"
            "  )\n"
            "  durableRecoveryStartOwner.admitOrJoin(command.startId)\n"
            "  handleNotificationStopOnActor(\n"
            "    command = command,\n"
            "    target = envelope.target,\n"
            "    ownerLease = ownerLease,\n"
            "    admission = admission,\n"
            "  )\n"
            "  AndroidPlatformNativeServiceValidatedStartEnvelope.DurableDispatch\n"
            "  AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery\n"
            "}\n"
            "override fun onDestroy() {\n"
            "  durableAdmission.close()\n"
            "  scheduleUnadmittedForegroundCleanup(reason)\n"
            "}\n"
            "override fun onRevoke() { durableAdmission.close() }\n",
            encoding="utf-8",
        )
        framework_start = android / "AndroidVpnServiceFrameworkStart.kt"
        framework_start.write_text(
            "import android.content.Intent\n"
            "internal fun androidVpnServiceFrameworkStartEnvelope(\n"
            "  intent: Intent?,\n"
            "): AndroidPlatformNativeServiceValidatedStartEnvelope {\n"
            "  if (intent == null) {\n"
            "    return AndroidPlatformNativeServiceValidatedStartEnvelope."
            "FrameworkStickyRecovery\n"
            "  }\n"
            "  return AndroidPlatformNativeServiceIntentCodec.decodeStart(intent)\n"
            "}\n",
            encoding="utf-8",
        )
        (android / "AndroidVpnServiceDurableAdmission.kt").write_text(
            "internal fun androidVpnServiceStartReturnMode(\n"
            "  evidence: AndroidVpnServiceStartReturnEvidence,\n"
            "): AndroidVpnServiceStartReturnMode = when (evidence) {\n"
            "  is AndroidVpnServiceStartReturnEvidence.RejectedBeforeValidation ->\n"
            "    evidence.preservedDurableOwner.toStartReturnMode()\n"
            "  is AndroidVpnServiceStartReturnEvidence.ForegroundAcknowledgementFailed ->\n"
            "    evidence.preservedDurableOwner.toStartReturnMode()\n"
            "  is AndroidVpnServiceStartReturnEvidence.ForegroundAcknowledged ->\n"
            "    AndroidVpnServiceStartReturnMode.Sticky\n"
            "}\n"
            "private fun Boolean.toStartReturnMode(): AndroidVpnServiceStartReturnMode =\n"
            "  if (this) AndroidVpnServiceStartReturnMode.Sticky\n"
            "  else AndroidVpnServiceStartReturnMode.NotSticky\n",
            encoding="utf-8",
        )
        return service, framework_start

    def test_android_vpn_service_cannot_restore_action_only_ingress(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "NetpilotVpnService.kt"
            )
            source.parent.mkdir(parents=True)
            source.write_text(
                "internal fun androidVpnServiceStartEntry(action: String?) = when (action) {\n"
                "  else -> AndroidVpnServiceStartEntry.Legacy\n"
                "}\n"
                "override fun onStartCommand() {\n"
                "  val start = AndroidPlatformNativeServiceIntentCodec.decodeStart(intent)\n"
                "  rejectMalformedServiceStartBeforeForeground(startId, failure)\n"
                "  return START_NOT_STICKY\n"
                "  withAndroidVpnFrameworkForegroundAcknowledged(start) {\n"
                "    enqueueDurableServiceStart(command)\n"
                "  }\n"
                "}\n"
                "private fun enqueueDurableServiceStart(command: Command) = "
                "AndroidNetpilotTunnelTransitions.dispatch(\"start\") { handle(command) }\n"
                "private fun handleDurableServiceStartOnActor() {\n"
                "  durableAdmission.admitServiceStart(activeService === this)\n"
                "  durableServiceStartFence.admit()\n"
                "  AndroidPlatformNativeServiceValidatedStartEnvelope.DurableDispatch\n"
                "  AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery\n"
                "}\n",
                encoding="utf-8",
            )

            violations = check_android_vpn_service_ingress(repository)

        self.assertTrue(
            any("action-only ingress" in item.detail for item in violations),
        )

    def test_android_vpn_service_rejects_unimplemented_always_on_advertisement(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "NetpilotVpnService.kt"
            )
            source.parent.mkdir(parents=True)
            source.write_text(
                "override fun onStartCommand() {\n"
                "  val start = AndroidPlatformNativeServiceIntentCodec.decodeStart(intent)\n"
                "  rejectMalformedServiceStartBeforeForeground(startId, failure)\n"
                "  return START_NOT_STICKY\n"
                "  withAndroidVpnFrameworkForegroundAcknowledged(start) {\n"
                "    enqueueDurableServiceStart(command)\n"
                "  }\n"
                "}\n"
                "private fun enqueueDurableServiceStart(command: Command) = "
                "AndroidNetpilotTunnelTransitions.dispatch(\"start\") { handle(command) }\n"
                "private fun handleDurableServiceStartOnActor() {\n"
                "  notificationStartCoordinator.admitServiceStart(\n"
                "    isCurrentService = activeService === this,\n"
                "    startID = command.startId,\n"
                "    source = command.envelope.durableStartSource(),\n"
                "  )\n"
                "  supersedeDurableRecoveryForDispatch()\n"
                "  durableRecoveryStartOwner.admitOrJoin(envelope.takeoverRequestGeneration)\n"
                "  AndroidPlatformNativeServiceValidatedStartEnvelope.DurableDispatch\n"
                "  AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery\n"
                "}\n"
                "override fun onDestroy() {\n"
                "  durableAdmission.close()\n"
                "  scheduleUnadmittedForegroundCleanup(reason)\n"
                "}\n"
                "override fun onRevoke() { durableAdmission.close() }\n",
                encoding="utf-8",
            )
            manifest = repository / "ui/flutter/android/app/src/main/AndroidManifest.xml"
            manifest.parent.mkdir(parents=True, exist_ok=True)
            manifest.write_text(
                '<manifest xmlns:android="http://schemas.android.com/apk/res/android">'
                "<application>"
                '<service android:name=".NetpilotVpnService">'
                '<meta-data android:name="android.net.VpnService.SUPPORTS_ALWAYS_ON" '
                'android:value="true" />'
                "</service>"
                "</application>"
                "</manifest>",
                encoding="utf-8",
            )

            advertised = check_android_vpn_service_ingress(repository)
            manifest.write_text(
                manifest.read_text(encoding="utf-8").replace(
                    'android:value="true"',
                    'android:value="false"',
                ),
                encoding="utf-8",
            )
            opted_out = check_android_vpn_service_ingress(repository)

        self.assertTrue(
            any("must opt out of always-on" in item.detail for item in advertised),
            [item.detail for item in advertised],
        )
        self.assertFalse(
            any("must opt out of always-on" in item.detail for item in opted_out),
            [item.detail for item in opted_out],
        )

    def test_android_vpn_service_always_on_requires_api_qualified_boolean(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            app = repository / "ui/flutter/android/app/src/main"
            source = app / "kotlin/app/netpilot/android/NetpilotVpnService.kt"
            source.parent.mkdir(parents=True)
            source.write_text(
                "override fun onStartCommand() { }\n"
                "val alwaysOnRequest = envelope.alwaysOnStartSource\n"
                "    ?.takeUnless { start.redelivered || start.retry }\n"
                "stageFrameworkAlwaysOn(attempt, authority, alwaysOnRequest)\n"
                "if (!alwaysOnBootWake.consume() || !hasCurrentAndroidAlwaysOnMode()) { }\n"
                "canUseAndroidAlwaysOnBoot(this) && !platformOwnershipFence.isRevoked() && "
                "isAlwaysOn\n"
                "AndroidControlV1PlatformHostMutationOperations(hostMutations::executeFrameworkStart)\n"
                "authority.ownerFreeForFrameworkAlwaysOn()\n",
                encoding="utf-8",
            )
            (source.parent / "AndroidFrameworkAlwaysOnStart.kt").write_text(
                "starter.startFromFramework(\n"
                "nowElapsedMs - receivedElapsedMs <= FRESHNESS_MS\n"
                "ownerFree() && frameworkAdmissionCurrent()\n"
                "AndroidPlatformStoppedRuntimeRecoveryPolicy.ownerFreeStopped(this)\n",
                encoding="utf-8",
            )
            manifest = app / "AndroidManifest.xml"
            manifest.write_text(
                '<manifest xmlns:android="http://schemas.android.com/apk/res/android">'
                '<application><service android:name=".NetpilotVpnService" '
                'android:exported="false" android:permission="android.permission.BIND_VPN_SERVICE">'
                '<meta-data android:name="android.net.VpnService.SUPPORTS_ALWAYS_ON" '
                'android:value="@bool/netpilot_vpn_supports_always_on" />'
                '</service><receiver android:name=".AndroidAlwaysOnBootReceiver" '
                'android:enabled="false" android:exported="false" android:directBootAware="false">'
                '<intent-filter><action android:name="android.intent.action.BOOT_COMPLETED" />'
                '</intent-filter></receiver></application></manifest>',
                encoding="utf-8",
            )
            for values, enabled in (("values", "false"), ("values-v29", "true")):
                resource = app / "res" / values / "vpn_capabilities.xml"
                resource.parent.mkdir(parents=True)
                resource.write_text(
                    f'<resources><bool name="netpilot_vpn_supports_always_on">{enabled}</bool></resources>',
                    encoding="utf-8",
                )

            def violates_always_on() -> bool:
                return any("must opt out of always-on" in item.detail
                           for item in check_android_vpn_service_ingress(repository))

            self.assertFalse(violates_always_on())
            valid_manifest = manifest.read_text(encoding="utf-8")
            for flag in ("enabled", "directBootAware"):
                with self.subTest(flag=flag):
                    manifest.write_text(
                        valid_manifest.replace(f'android:{flag}="false"', f'android:{flag}="true"'),
                        encoding="utf-8",
                    )
                    self.assertTrue(violates_always_on())
            manifest.write_text(valid_manifest, encoding="utf-8")
            (app / "res/values-v29/vpn_capabilities.xml").unlink()
            self.assertTrue(violates_always_on())

    def test_android_vpn_service_complete_validation_must_precede_foreground(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "NetpilotVpnService.kt"
            )
            source.parent.mkdir(parents=True)
            source.write_text(
                "override fun onStartCommand() {\n"
                "  withAndroidVpnFrameworkForegroundAcknowledged(start) { Unit }\n"
                "  val start = AndroidPlatformNativeServiceIntentCodec.decodeStart(intent)\n"
                "  rejectMalformedServiceStartBeforeForeground(startId, failure)\n"
                "  return START_NOT_STICKY\n"
                "  enqueueDurableServiceStart(command)\n"
                "}\n"
                "private fun enqueueDurableServiceStart(command: Command) = "
                "AndroidNetpilotTunnelTransitions.dispatch(\"start\") { handle(command) }\n"
                "private fun handleDurableServiceStartOnActor() {\n"
                "  durableAdmission.admitServiceStart(activeService === this)\n"
                "  durableServiceStartFence.admit()\n"
                "  AndroidPlatformNativeServiceValidatedStartEnvelope.DurableDispatch\n"
                "  AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery\n"
                "}\n",
                encoding="utf-8",
            )

            violations = check_android_vpn_service_ingress(repository)

        self.assertTrue(
            any("validate before foreground" in item.detail for item in violations),
        )

    def test_android_vpn_service_accepts_labeled_malformed_start_return(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            self._write_android_vpn_service_ingress_fixture(repository)

            violations = check_android_vpn_service_ingress(repository)

        self.assertEqual(violations, [])

    def test_android_vpn_service_null_framework_start_cannot_gain_wire_authority(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            _, framework_start = self._write_android_vpn_service_ingress_fixture(repository)
            source = framework_start.read_text(encoding="utf-8")
            framework_start.write_text(
                source.replace(
                    "return AndroidPlatformNativeServiceValidatedStartEnvelope."
                    "FrameworkStickyRecovery",
                    "return AndroidPlatformNativeServiceValidatedStartEnvelope."
                    "DurableRecovery(takeoverRequestGeneration = 1L)",
                    1,
                ),
                encoding="utf-8",
            )

            violations = check_android_vpn_service_ingress(repository)

        self.assertTrue(
            any("map only a null Intent to authority-only sticky recovery" in item.detail
                for item in violations),
            [item.detail for item in violations],
        )

    def test_android_vpn_service_non_null_framework_start_must_exact_decode(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            _, framework_start = self._write_android_vpn_service_ingress_fixture(repository)
            source = framework_start.read_text(encoding="utf-8")
            framework_start.write_text(
                source.replace(
                    "return AndroidPlatformNativeServiceIntentCodec.decodeStart(intent)",
                    "return AndroidPlatformNativeServiceValidatedStartEnvelope."
                    "FrameworkStickyRecovery",
                    1,
                ),
                encoding="utf-8",
            )

            violations = check_android_vpn_service_ingress(repository)

        self.assertTrue(
            any("exact-decode every non-null Intent" in item.detail for item in violations),
            [item.detail for item in violations],
        )

    def test_android_vpn_service_framework_start_validator_cannot_be_missing(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            _, framework_start = self._write_android_vpn_service_ingress_fixture(repository)
            framework_start.unlink()

            violations = check_android_vpn_service_ingress(repository)

        self.assertTrue(
            any("unified framework start-envelope validator is missing" in item.detail
                for item in violations),
            [item.detail for item in violations],
        )

    def test_android_vpn_service_malformed_start_cannot_bypass_rejected_evidence(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            service, _ = self._write_android_vpn_service_ingress_fixture(repository)
            source = service.read_text(encoding="utf-8")
            service.write_text(
                source.replace(
                    "AndroidVpnServiceStartReturnEvidence.RejectedBeforeValidation(",
                    "AndroidVpnServiceStartReturnEvidence.ForegroundAcknowledgementFailed(",
                    1,
                ),
                encoding="utf-8",
            )

            violations = check_android_vpn_service_ingress(repository)

        self.assertTrue(
            any("owner-preserving typed return evidence" in item.detail for item in violations),
            [item.detail for item in violations],
        )

    def test_android_vpn_service_acknowledgement_cannot_replace_validated_envelope(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            service, _ = self._write_android_vpn_service_ingress_fixture(repository)
            source = service.read_text(encoding="utf-8")
            service.write_text(
                source.replace(
                    "validatedStart = validatedStart,",
                    "validatedStart = "
                    "AndroidPlatformNativeServiceValidatedStartEnvelope.FrameworkStickyRecovery,",
                    1,
                ),
                encoding="utf-8",
            )

            violations = check_android_vpn_service_ingress(repository)

        self.assertTrue(
            any("must consume the exact unified validated start envelope" in item.detail
                for item in violations),
            [item.detail for item in violations],
        )

    def test_android_vpn_service_cannot_shadow_unified_framework_validator(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            service, _ = self._write_android_vpn_service_ingress_fixture(repository)
            with service.open("a", encoding="utf-8") as output:
                output.write(
                    "private fun androidVpnServiceFrameworkStartEnvelope(intent: Intent?) =\n"
                    "  AndroidPlatformNativeServiceValidatedStartEnvelope."
                    "FrameworkStickyRecovery\n"
                )

            violations = check_android_vpn_service_ingress(repository)

        self.assertTrue(
            any("must not be shadowed outside its canonical boundary" in item.detail
                for item in violations),
            [item.detail for item in violations],
        )

    def test_android_vpn_service_on_start_cannot_bypass_unified_validator(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            service, _ = self._write_android_vpn_service_ingress_fixture(repository)
            source = service.read_text(encoding="utf-8")
            service.write_text(
                source.replace(
                    "androidVpnServiceFrameworkStartEnvelope(intent)",
                    "AndroidPlatformNativeServiceIntentCodec.decodeStart(intent)",
                    1,
                ),
                encoding="utf-8",
            )

            violations = check_android_vpn_service_ingress(repository)

        self.assertTrue(
            any("exactly one unified framework start-envelope" in item.detail
                for item in violations),
            [item.detail for item in violations],
        )

    def test_android_vpn_service_cannot_reparse_raw_intent_after_unified_validation(
        self,
    ) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            service, _ = self._write_android_vpn_service_ingress_fixture(repository)
            source = service.read_text(encoding="utf-8")
            service.write_text(
                source.replace(
                    "enqueueDurableServiceStart(command)",
                    "AndroidPlatformNativeServiceIntentCodec.decodeStart(intent)\n"
                    "        enqueueDurableServiceStart(command)",
                    1,
                ),
                encoding="utf-8",
            )

            violations = check_android_vpn_service_ingress(repository)

        self.assertTrue(
            any("must not parse a raw Intent after validated ingress" in item.detail
                for item in violations),
            [item.detail for item in violations],
        )

    def test_android_vpn_service_rejected_callback_without_owner_cannot_be_sticky(
        self,
    ) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            _, framework_start = self._write_android_vpn_service_ingress_fixture(repository)
            admission = framework_start.parent / "AndroidVpnServiceDurableAdmission.kt"
            source = admission.read_text(encoding="utf-8")
            admission.write_text(
                source.replace(
                    "if (this) AndroidVpnServiceStartReturnMode.Sticky\n"
                    "  else AndroidVpnServiceStartReturnMode.NotSticky",
                    "AndroidVpnServiceStartReturnMode.Sticky",
                    1,
                ),
                encoding="utf-8",
            )

            violations = check_android_vpn_service_ingress(repository)

        self.assertTrue(
            any("may retain sticky mode only from a preserved durable owner" in item.detail
                for item in violations),
            [item.detail for item in violations],
        )

    def test_android_vpn_service_typed_return_policy_cannot_be_shadowed(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            service, _ = self._write_android_vpn_service_ingress_fixture(repository)
            source = service.read_text(encoding="utf-8")
            service.write_text(
                source
                + "private fun androidVpnServiceStartReturnMode(\n"
                "  evidence: AndroidVpnServiceStartReturnEvidence,\n"
                ") = AndroidVpnServiceStartReturnMode.Sticky\n",
                encoding="utf-8",
            )

            violations = check_android_vpn_service_ingress(repository)

        self.assertTrue(
            any("typed restart return policy must not be shadowed" in item.detail
                for item in violations),
            [item.detail for item in violations],
        )

    def test_android_vpn_service_malformed_owner_evidence_cannot_always_return_true(
        self,
    ) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            service, _ = self._write_android_vpn_service_ingress_fixture(repository)
            source = service.read_text(encoding="utf-8")
            service.write_text(
                source.replace(
                    "  return false\n}\nprivate fun enqueueDurableServiceStart",
                    "  return true\n}\nprivate fun enqueueDurableServiceStart",
                    1,
                ),
                encoding="utf-8",
            )

            violations = check_android_vpn_service_ingress(repository)

        self.assertTrue(
            any("preserve only a proven foreground owner" in item.detail
                for item in violations),
            [item.detail for item in violations],
        )

    def test_android_vpn_service_owner_free_malformed_start_must_stop_latest(
        self,
    ) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            service, _ = self._write_android_vpn_service_ingress_fixture(repository)
            source = service.read_text(encoding="utf-8")
            service.write_text(
                source.replace(
                    "durableStartIdFence.stopUnvalidatedIfLatest(startId)",
                    "false",
                    1,
                ),
                encoding="utf-8",
            )

            violations = check_android_vpn_service_ingress(repository)

        self.assertTrue(
            any("stop an owner-free latest unvalidated start" in item.detail
                for item in violations),
            [item.detail for item in violations],
        )

    def test_android_vpn_service_acknowledged_command_cannot_forge_envelope(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            service, _ = self._write_android_vpn_service_ingress_fixture(repository)
            source = service.read_text(encoding="utf-8")
            service.write_text(
                source.replace(
                    "DurableServiceStartCommand(startId, envelope, notificationStart, verifiedFrameworkStart)",
                    "DurableServiceStartCommand(\n"
                    "          startId,\n"
                    "          AndroidPlatformNativeServiceValidatedStartEnvelope."
                    "FrameworkStickyRecovery,\n"
                    "          notificationStart,\n"
                    "          verifiedFrameworkStart,\n"
                    "        )",
                    1,
                ),
                encoding="utf-8",
            )

            violations = check_android_vpn_service_ingress(repository)

        self.assertTrue(
            any("must preserve the exact acknowledged envelope" in item.detail
                for item in violations),
            [item.detail for item in violations],
        )

    def test_android_vpn_service_sticky_actor_cannot_gain_takeover_generation(
        self,
    ) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            service, _ = self._write_android_vpn_service_ingress_fixture(repository)
            source = service.read_text(encoding="utf-8")
            service.write_text(
                source.replace(
                    "durableRecoveryStartOwner.admitOrJoin(command.startId)",
                    "durableRecoveryStartOwner.admitOrJoin(\n"
                    "    command.startId,\n"
                    "    envelope.takeoverRequestGeneration,\n"
                    "  )",
                    1,
                ),
                encoding="utf-8",
            )

            violations = check_android_vpn_service_ingress(repository)

        self.assertTrue(
            any("actor effects must derive only from the exact validated" in item.detail
                for item in violations),
            [item.detail for item in violations],
        )

    def test_android_vpn_service_main_thread_cannot_wait_for_actor(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "NetpilotVpnService.kt"
            )
            source.parent.mkdir(parents=True)
            source.write_text(
                "override fun onStartCommand() {\n"
                "  val start = AndroidPlatformNativeServiceIntentCodec.decodeStart(intent)\n"
                "  rejectMalformedServiceStartBeforeForeground(startId, failure)\n"
                "  return START_NOT_STICKY\n"
                "  withAndroidVpnFrameworkForegroundAcknowledged(start) {\n"
                "    AndroidNetpilotTunnelTransitions.call(\"admit\") { Unit }\n"
                "    enqueueDurableServiceStart(command)\n"
                "  }\n"
                "}\n"
                "private fun enqueueDurableServiceStart(command: Command) = "
                "AndroidNetpilotTunnelTransitions.dispatch(\"start\") { handle(command) }\n"
                "private fun handleDurableServiceStartOnActor() {\n"
                "  durableAdmission.admitServiceStart(activeService === this)\n"
                "  durableServiceStartFence.admit()\n"
                "  AndroidPlatformNativeServiceValidatedStartEnvelope.DurableDispatch\n"
                "  AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery\n"
                "}\n",
                encoding="utf-8",
            )

            violations = check_android_vpn_service_ingress(repository)

        self.assertTrue(
            any("must not perform or wait" in item.detail for item in violations),
        )

    def test_android_vpn_service_teardown_must_close_queued_admission(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "NetpilotVpnService.kt"
            )
            source.parent.mkdir(parents=True)
            source.write_text(
                "override fun onStartCommand() {\n"
                "  val start = AndroidPlatformNativeServiceIntentCodec.decodeStart(intent)\n"
                "  rejectMalformedServiceStartBeforeForeground(startId, failure)\n"
                "  return START_NOT_STICKY\n"
                "  withAndroidVpnFrameworkForegroundAcknowledged(start) {\n"
                "    enqueueDurableServiceStart(command)\n"
                "  }\n"
                "}\n"
                "private fun enqueueDurableServiceStart(command: Command) = "
                "AndroidNetpilotTunnelTransitions.dispatch(\"start\") { handle(command) }\n"
                "private fun handleDurableServiceStartOnActor() {\n"
                "  durableAdmission.admitServiceStart(activeService === this)\n"
                "  durableServiceStartFence.admit()\n"
                "  AndroidPlatformNativeServiceValidatedStartEnvelope.DurableDispatch\n"
                "  AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery\n"
                "}\n"
                "override fun onDestroy() { scheduleUnadmittedForegroundCleanup(reason) }\n"
                "override fun onRevoke() { durableAdmission.close() }\n",
                encoding="utf-8",
            )

            violations = check_android_vpn_service_ingress(repository)

        self.assertTrue(
            any("teardown must close" in item.detail for item in violations),
        )

    def test_retired_android_platform_state_authorities_cannot_return(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/LegacyAuthority.kt"
            )
            source.parent.mkdir(parents=True)
            source.write_text(
                "val bytes: AndroidPlatformStateBytes? = null\n"
                "val bootstrap: AndroidPlatformStateBootstrap? = null\n"
                "val callback: AndroidHostVpnPermissionCallbackJournal? = null\n"
                "val duplicateOwner: AndroidNetpilotSqlitePlatformState? = null\n"
                "val appState: AndroidAppStateStore? = null\n"
                "val permissionFlow: AndroidActivityVpnPermissionFlow? = null\n"
                "val oldResult: AndroidActivityVpnPermissionActivityResult? = null\n"
                "val wholeHandlerHandoff: AndroidPlatformThreadHandoffOutboxClaimHandler? = null\n"
                "val wholeEnvelope: AndroidPlatformStateEnvelopeCodec? = null\n"
                "val sessionEnvelope: AndroidTunnelSessionCodec? = null\n",
                encoding="utf-8",
            )
            violations = check_retired_android_platform_state(repository)

        self.assertEqual(len(violations), 10)
        self.assertTrue(all("must not be restored" in item.detail for item in violations))

    def test_retired_pre_sqlite_import_symbols_and_storage_keys_cannot_return(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "RestoredPreSqliteImport.kt"
            )
            source.parent.mkdir(parents=True)
            source.write_text(
                "import android.util.AtomicFile\n"
                "val source: AndroidPlatformStateLegacyImportSource? = null\n"
                "val candidate: AndroidPlatformStateProductionLegacyCandidateFactory? = null\n"
                "val session: AndroidLegacyTunnelSessionReader? = null\n"
                "val snapshot: AndroidLegacyPlatformStateSnapshot? = null\n"
                "val migration: AndroidPlatformStateMigrationResult? = null\n"
                "val journal: AndroidVpnPermissionRequestJournal? = null\n"
                "val backend: AndroidSharedPreferencesVpnPermissionJournalBackend? = null\n"
                'val sessionFile = "netpilot-tunnel-session-v1.json"\n'
                'val permissionKey = "vpn_permission_request_journal_v1"\n',
                encoding="utf-8",
            )

            violations = check_retired_android_platform_state(repository)

        self.assertEqual(10, len(violations))
        self.assertTrue(all("pre-SQLite import" in item.detail for item in violations))

    def test_retired_pre_sqlite_import_file_cannot_return_with_a_renamed_symbol(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidPlatformStateProductionLegacySource.kt"
            )
            source.parent.mkdir(parents=True)
            source.write_text("class RenamedCompatibilityReader\n", encoding="utf-8")

            violations = check_retired_android_platform_state(repository)

        self.assertEqual(1, len(violations))
        self.assertIn("retired pre-SQLite import file", violations[0].detail)

    def test_notification_failed_handoff_rearm_retains_exact_owner_and_target(self) -> None:
        source_repository = Path(__file__).resolve().parents[2]
        android = source_repository / "ui/flutter/android/app/src/main/kotlin/app/netpilot/android"
        mutations = (
            ("stop", "class AndroidVpnNotificationStopReceiver", "val exactTarget =", "var exactTarget ="),
            ("stop", "class AndroidVpnNotificationStopReceiver", "target = exactTarget,", "target = replacementTarget,"),
            ("stop", "class AndroidVpnNotificationStopReceiver", "checkNotNull(exactTarget)", "checkNotNull(replacementTarget)"),
            ("stop", "class AndroidVpnNotificationStopReceiver", "is AndroidVpnNotificationStopForegroundHandoff.Failed -> {", "is AndroidVpnNotificationStopForegroundHandoff.Launched -> {"),
            ("service", "private fun currentNotificationStopTarget(", "activeService !== this", "false"),
            ("service", "private fun currentNotificationStopTarget(", "!presentation.foregroundReady", "false"),
            ("service", "private fun currentNotificationStopTarget(", "!processController.mayFinalize(this, capability.ownerLease.generation)", "false"),
            ("service", "internal fun rearmFailedNotificationStop(", "::currentNotificationStopTarget", "{ expectedTarget }"),
            ("flow", "fun rearmFailedAndroidVpnNotificationStop(", "notificationTarget() != expectedTarget", "false"),
            ("flow", "fun rearmFailedAndroidVpnNotificationStop(", "currentTarget() != expectedTarget\n    )", "false\n    )"),
            ("flow", "fun rearmFailedAndroidVpnNotificationStop(", "AndroidVpnNotificationStopRearmResult.Failed(failure)", "AndroidVpnNotificationStopRearmResult.Rearmed"),
            ("controller", "fun rearmFailedStop(", "explicitStamp = stamp", "explicitStamp = null"),
            ("controller", "fun rearmFailedStop(", "preserveExistingStamp = false", "preserveExistingStamp = true"),
            ("controller", "fun rearmFailedStop(", "explicitStopTarget = expectedTarget", "explicitStopTarget = null"),
            ("controller", "fun rearmFailedStop(", "standaloneStopTarget(observed.extras) == expectedTarget", "true"),
        )
        for alias, anchor, marker, replacement in mutations:
            with self.subTest(alias=alias, marker=marker), tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                files = self._write_android_vpn_notification_stop_owner_fixture(repository)
                for name in ("stop", "service", "flow", "controller"):
                    files[name].write_text((android / files[name].name).read_text(encoding="utf-8"), encoding="utf-8")
                self.assertEqual(check_android_vpn_notification_stop_owner(repository), [])
                path = files[alias]
                source = path.read_text(encoding="utf-8")
                start = source.index(anchor)
                body = source[start:]
                self.assertIn(marker, body)
                path.write_text(source[:start] + body.replace(marker, replacement, 1), encoding="utf-8")
                details = [x.detail for x in check_android_vpn_notification_stop_owner(repository)]
                self.assertTrue(any("Receiver must synchronously" in x or "Failed notification handoff" in x for x in details), details)

    def test_android_vpn_notification_stop_owner_fixture_is_complete(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            self._write_android_vpn_notification_stop_owner_fixture(repository)

            violations = check_android_vpn_notification_stop_owner(repository)

        self.assertEqual([], violations)

    def test_android_vpn_notification_stop_target_and_order_mutations_are_rejected(
        self,
    ) -> None:
        mutations = (
            (
                "stop",
                ".setData(Uri.parse(AndroidVpnNotificationStopIntentContract.data(target)))",
                ".also { Unit }\n"
                "      // .setData(Uri.parse(AndroidVpnNotificationStopIntentContract.data(target)))",
                "Intent create must bind its target into data",
            ),
            (
                "stop",
                "      target = AndroidVpnNotificationStopIntentCodec.decode(intent),\n",
                "      target = null,\n"
                "      // AndroidVpnNotificationStopIntentCodec.decode(intent)\n",
                "Receiver must synchronously hand the decoded target",
            ),
            (
                "stop",
                "          .createNotificationStop(applicationContext, target)\n",
                "          .createNotificationStop(applicationContext, forgedTarget)\n"
                "          // target\n",
                "exact API-gated foreground Service Intent",
            ),
            (
                "stop",
                "          applicationContext.startForegroundService(serviceIntent)\n",
                "          applicationContext.startService(serviceIntent)\n"
                "          // startForegroundService(serviceIntent)\n",
                "exact API-gated foreground Service Intent",
            ),
            (
                "stop",
                "    handOffAndroidVpnNotificationStopToForegroundService(\n",
                "    goAsync()\n"
                "    handOffAndroidVpnNotificationStopToForegroundService(\n",
                "without goAsync or the retired process owner",
            ),
            (
                "stop",
                "    handOffAndroidVpnNotificationStopToForegroundService(\n",
                "    AndroidVpnNotificationStopProcessRuntime.admit(context, forgedTarget)\n"
                "    handOffAndroidVpnNotificationStopToForegroundService(\n",
                "without goAsync or the retired process owner",
            ),
            (
                "flow",
                "  val exactTarget = target\n"
                "    ?: return AndroidVpnNotificationStopForegroundHandoff.RejectedMalformedTarget\n",
                "  val exactTarget = requireNotNull(target)\n"
                "  // return AndroidVpnNotificationStopForegroundHandoff.RejectedMalformedTarget\n",
                "reject a null decode before reporting ingress",
            ),
            (
                "flow",
                "  runCatching { reportIngress(exactTarget) }\n",
                "  runCatching { reportIngress(forgedTarget) }\n"
                "  // reportIngress(exactTarget)\n",
                "launching that same frozen target",
            ),
            (
                "flow",
                "    launch(exactTarget)\n",
                "    launch(forgedTarget)\n"
                "    // launch(exactTarget)\n",
                "launching that same frozen target",
            ),
            (
                "stop",
                "    if (\n"
                "      current.stopTarget() != expectedTarget &&\n"
                "      expectedTarget !in current.restoreRebindTargets\n"
                "    ) {\n"
                "      return AndroidVpnNotificationStopResult.Superseded\n"
                "    }\n",
                "    if (current.stopTarget() != expectedTarget) {\n"
                "      return AndroidVpnNotificationStopResult.Superseded\n"
                "    }\n"
                "    // expectedTarget !in current.restoreRebindTargets\n",
                "current-or-pure-Restore immutable target",
            ),
        )
        for target_name, old, new, expected_detail in mutations:
            with self.subTest(marker=old), tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                fixture = self._write_android_vpn_notification_stop_owner_fixture(repository)
                target_path = fixture[target_name]
                source = target_path.read_text(encoding="utf-8")
                self.assertIn(old, source)
                target_path.write_text(source.replace(old, new, 1), encoding="utf-8")

                violations = check_android_vpn_notification_stop_owner(repository)

                self.assertTrue(
                    any(expected_detail in item.detail for item in violations),
                    [item.detail for item in violations],
                )

    def test_android_vpn_notification_stop_scopes_ignore_decoys_and_literal_braces(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            fixture = self._write_android_vpn_notification_stop_owner_fixture(repository)
            stop = fixture["stop"]
            source = stop.read_text(encoding="utf-8").replace(
                "  override fun onReceive(context: Context, intent: Intent?) {\n",
                "  override fun onReceive(context: Context, intent: Intent?) {\n"
                '    val harmlessClosingBrace = "}"\n'
                '    val harmlessOpeningBrace = "{"\n'
                "    // } comment braces must not close the receiver\n",
                1,
            )
            stop.write_text(source, encoding="utf-8")
            self.assertEqual([], check_android_vpn_notification_stop_owner(repository))

            decoy = (
                "fun unrelatedStop(\n"
                "  expectedTarget: AndroidVpnNotificationStopTarget,\n"
                "): AndroidVpnNotificationStopResult {\n"
                "  val current = snapshot()\n"
                "  if (\n"
                "    current.stopTarget() != expectedTarget &&\n"
                "    expectedTarget !in current.restoreRebindTargets\n"
                "  ) {\n"
                "    return AndroidVpnNotificationStopResult.Superseded\n"
                "  }\n"
                "  mutations.execute(envelope)\n"
                "  return AndroidVpnNotificationStopResult.Staged\n"
                "}\n"
            )
            source = stop.read_text(encoding="utf-8").replace(
                "class AndroidVpnNotificationStopCoordinator(\n",
                decoy + "class AndroidVpnNotificationStopCoordinator(\n",
                1,
            ).replace(
                "    if (\n"
                "      current.stopTarget() != expectedTarget &&\n"
                "      expectedTarget !in current.restoreRebindTargets\n"
                "    ) {\n"
                "      return AndroidVpnNotificationStopResult.Superseded\n"
                "    }\n",
                "",
                1,
            )
            stop.write_text(source, encoding="utf-8")

            violations = check_android_vpn_notification_stop_owner(repository)

        self.assertTrue(
            any("current-or-pure-Restore immutable target" in item.detail for item in violations),
            [item.detail for item in violations],
        )

    def test_android_vpn_notification_stop_fgs_service_mutations_are_rejected(
        self,
    ) -> None:
        mutations = (
            (
                "withAndroidVpnFrameworkForegroundAcknowledged(",
                "withoutForegroundAcknowledgement(\n"
                "      // withAndroidVpnFrameworkForegroundAcknowledged(",
            ),
            (
                "      handleDurableServiceStartOnActor(command)\n",
                "      observeDurableServiceStart(command)\n"
                "      // handleDurableServiceStartOnActor(command)\n",
            ),
            (
                "      is AndroidPlatformNativeServiceValidatedStartEnvelope.NotificationStop -> {\n",
                "      is AndroidPlatformNativeServiceValidatedStartEnvelope.DurableRecovery -> {\n"
                "        // NotificationStop\n",
            ),
            (
                "          target = envelope.target,\n",
                "          target = forgedTarget,\n"
                "          // target = envelope.target\n",
            ),
            (
                "      serviceStartID = command.startId,\n",
                "      serviceStartID = 1,\n"
                "      // serviceStartID = command.startId\n",
            ),
            (
                "      serviceOwnerGeneration = ownerLease.generation,\n",
                "      serviceOwnerGeneration = 1,\n"
                "      // serviceOwnerGeneration = ownerLease.generation\n",
            ),
            (
                "      acquireComposition = { AndroidNetpilotPlatformStateProcessRuntime.acquire(this) },\n",
                "      acquireComposition = { staleComposition },\n"
                "      // AndroidNetpilotPlatformStateProcessRuntime.acquire(this)\n",
            ),
            (
                "        ).stopTarget(exactTarget, permit)\n",
                "        ).stopTarget(forgedTarget, permit)\n"
                "        // stopTarget(exactTarget, permit)\n",
            ),
            (
                "      target = request.target,\n",
                "      target = forgedTarget,\n"
                "      // target = request.target\n",
            ),
            (
                "      serviceStartID = request.serviceStartID,\n",
                "      serviceStartID = 1,\n"
                "      // serviceStartID = request.serviceStartID\n",
            ),
            (
                "      serviceOwnerGeneration = request.serviceOwnerGeneration,\n",
                "      serviceOwnerGeneration = 1,\n"
                "      // serviceOwnerGeneration = request.serviceOwnerGeneration\n",
            ),
        )
        for old, new in mutations:
            with self.subTest(marker=old), tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                fixture = self._write_android_vpn_notification_stop_owner_fixture(repository)
                service = fixture["service"]
                source = service.read_text(encoding="utf-8")
                self.assertIn(old, source)
                service.write_text(source.replace(old, new, 1), encoding="utf-8")

                violations = check_android_vpn_notification_stop_owner(repository)

                self.assertTrue(
                    any("notification Stop Service must cross foreground" in item.detail for item in violations),
                    [item.detail for item in violations],
                )

    def test_android_vpn_notification_stop_cleanup_admission_cannot_become_owner(self) -> None:
        admission = "    val admission = notificationStartCoordinator.admitServiceStart(\n"
        rollbacks = (
            "    val existingDurableOwner = durableAdmission.admitted\n",
            "    val existingDurableOwner = admission.preExistingDurableOwner\n",
        )
        for rollback in rollbacks:
            with self.subTest(rollback=rollback), tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                fixture = self._write_android_vpn_notification_stop_owner_fixture(repository)
                service = fixture["service"]
                source = service.read_text(encoding="utf-8")
                self.assertIn(admission, source)
                service.write_text(
                    source.replace(admission, rollback + admission, 1),
                    encoding="utf-8",
                )

                violations = check_android_vpn_notification_stop_owner(repository)

                self.assertTrue(
                    any(
                        "must not infer retained ownership from durableAdmission.admitted"
                        in item.detail
                        for item in violations
                    ),
                    [item.detail for item in violations],
                )

    def test_android_vpn_notification_stop_provisional_owner_mutations_are_rejected(
        self,
    ) -> None:
        mutations = (
            (
                "durableStartIdFence.admitNotificationStart(startId)",
                "durableStartIdFence.admitValidatedStart(startId)",
            ),
            (
                "source = command.envelope.durableStartSource(),",
                "source = AndroidVpnServiceDurableStartSource.NotificationStop,",
            ),
            (
                "notificationStartCoordinator.admitServiceStart(",
                "durableAdmission.admitServiceStart(",
            ),
            (
                "notificationStartCoordinator.promote(admission, notificationStart)",
                "durableStartIdFence.promoteNotificationStart(notificationStart)",
            ),
            (
                "notificationStartCoordinator.fail(",
                "uncoordinatedNotificationFailure(",
            ),
            (
                "notificationStartCoordinator.rejectBeforeAdmission(notificationStart)",
                "uncoordinatedNotificationRejection(notificationStart)",
            ),
            (
                "notificationStartCoordinator.complete(",
                "uncoordinatedNotificationCompletion(",
            ),
            (
                "notificationStartCoordinator.releaseOwnerAndFinalize(startId)",
                "durableStartIdFence.finalizeIfLatest(startId)",
            ),
            (
                "AndroidVpnServiceNotificationStartSettlement.DeferredUntilNextFrameworkStart",
                "AndroidVpnServiceNotificationStartSettlement.StoppedTransientOwner",
            ),
            (
                "    val ownerLease = instanceComposition.ownerLeaseOrNull() ?: run {\n"
                "      rejectAdmittedServiceStart(command)\n",
                "    val ownerLease = instanceComposition.ownerLeaseOrNull() ?: run {\n"
                "      stopRejectedServiceStart(command.startId)\n",
            ),
        )
        for old, new in mutations:
            with self.subTest(marker=old), tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                fixture = self._write_android_vpn_notification_stop_owner_fixture(repository)
                service = fixture["service"]
                source = service.read_text(encoding="utf-8")
                self.assertIn(old, source)
                service.write_text(source.replace(old, new, 1), encoding="utf-8")

                violations = check_android_vpn_notification_stop_owner(repository)

                self.assertTrue(
                    any(
                        "must keep notification starts provisional" in item.detail
                        for item in violations
                    ),
                    [item.detail for item in violations],
                )

    def test_android_vpn_notification_start_coordinator_mutations_are_rejected(
        self,
    ) -> None:
        mutations = (
            (
                "): Boolean = startIds.withState {",
                "): Boolean = admission.withOwnerState {",
            ),
            (
                "admission.withNotificationFailureState(startID)",
                "admission.withOwnerState",
            ),
            (
                "admission.releaseDurableOwner()\n"
                "            startIds.finalizeIfLatest(durableStartID, finalize)",
                "startIds.finalizeIfLatest(durableStartID, finalize)\n"
                "            admission.releaseDurableOwner()",
            ),
            (
                "AndroidVpnServiceNotificationStartSettlement.DeferredUntilNextFrameworkStart",
                "AndroidVpnServiceNotificationStartSettlement.StoppedTransientOwner",
            ),
        )
        for old, new in mutations:
            with self.subTest(marker=old), tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                fixture = self._write_android_vpn_notification_stop_owner_fixture(repository)
                coordinator = fixture["notification_start_coordinator"]
                source = coordinator.read_text(encoding="utf-8")
                self.assertIn(old, source)
                coordinator.write_text(source.replace(old, new, 1), encoding="utf-8")

                violations = check_android_vpn_notification_stop_owner(repository)

                self.assertTrue(
                    any(
                        "notification start coordinator must serialize" in item.detail
                        for item in violations
                    ),
                    [item.detail for item in violations],
                )

    def test_android_vpn_notification_deferred_finalizer_mutations_are_rejected(
        self,
    ) -> None:
        mutations = (
            (
                "            drainDeferredDurableFinalization()\n",
                "            Unit\n",
            ),
            (
                "return AndroidVpnServiceOwnerFreeNotificationFinalization.Deferred",
                "return AndroidVpnServiceOwnerFreeNotificationFinalization.Consumed",
            ),
            (
                "deferredDurableFinalization = DeferredDurableFinalization(startId, finalize)",
                "deferredDurableFinalization = null",
            ),
            (
                "return if (drainDeferredDurableFinalization()) {",
                "return if (false) {",
            ),
        )
        for old, new in mutations:
            with self.subTest(marker=old), tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                fixture = self._write_android_vpn_notification_stop_owner_fixture(repository)
                fence = fixture["start_id_fence"]
                source = fence.read_text(encoding="utf-8")
                self.assertIn(old, source)
                fence.write_text(source.replace(old, new, 1), encoding="utf-8")

                violations = check_android_vpn_notification_stop_owner(repository)

                self.assertTrue(
                    any(
                        "start-ID fence must defer the exact durable finalizer" in item.detail
                        for item in violations
                    ),
                    [item.detail for item in violations],
                )

    def test_android_vpn_notification_stop_payload_mutations_are_rejected(self) -> None:
        mutations = (
            (
                "controller",
                "stamp?.stopTarget ?: explicitStopTarget ?: currentStopTarget()",
                "currentStopTarget() ?: explicitStopTarget ?: stamp?.stopTarget",
                "use a non-null target factory",
            ),
            (
                "controller",
                "return stopActionMatchesTarget(context, action, stamp?.stopTarget)",
                "return stopActionMatchesTarget(context, action, currentStopTarget())",
                "exact NO_CREATE, ONE_SHOT, IMMUTABLE broadcast identity",
            ),
            (
                "controller",
                "val stopFlags = PendingIntent.FLAG_ONE_SHOT or PendingIntent.FLAG_IMMUTABLE",
                "val stopFlags = openFlags\n"
                "      // PendingIntent.FLAG_ONE_SHOT or PendingIntent.FLAG_IMMUTABLE",
                "flags are exactly ONE_SHOT and IMMUTABLE",
            ),
            (
                "controller",
                "val stopFlags = PendingIntent.FLAG_ONE_SHOT or PendingIntent.FLAG_IMMUTABLE",
                "val stopFlags = PendingIntent.FLAG_CANCEL_CURRENT or PendingIntent.FLAG_IMMUTABLE\n"
                "      // PendingIntent.FLAG_ONE_SHOT",
                "flags are exactly ONE_SHOT and IMMUTABLE",
            ),
            (
                "controller",
                "private val createStopIntent: (AndroidVpnNotificationStopTarget) -> Intent,",
                "private val createStopIntent: (AndroidVpnNotificationStopTarget) -> Intent?,",
                "non-null target factory",
            ),
            (
                "controller",
                "builder.addAction(icon, label, stopIntent)",
                "record(stopIntent)\n      // builder.addAction(",
                "add an action",
            ),
            (
                "controller",
                "stopActionPresent = notification.actions\n"
                "          ?.singleOrNull()\n"
                "          ?.actionIntent != null",
                "stopActionPresent = false\n"
                "        // stopActionPresent = notification.actions",
                "snapshot must record Stop presence and exact stamped PendingIntent identity",
            ),
            (
                "controller",
                "stopActionMatchesStamp = stopActionMatchesStamp(\n"
                "          context,\n"
                "          stopAction,\n"
                "          stamp,\n"
                "        )",
                "stopActionMatchesStamp = true\n"
                "        // stopActionMatchesStamp = stopActionMatchesStamp(",
                "snapshot must record Stop presence and exact stamped PendingIntent identity",
            ),
            (
                "controller",
                "PendingIntent.FLAG_NO_CREATE or\n"
                "          PendingIntent.FLAG_ONE_SHOT or",
                "PendingIntent.FLAG_ONE_SHOT or\n"
                "          // PendingIntent.FLAG_NO_CREATE or",
                "exact NO_CREATE, ONE_SHOT, IMMUTABLE broadcast identity",
            ),
            (
                "controller",
                "return expected != null && expected == action",
                "return action != null\n"
                "    // return expected != null && expected == action",
                "exact NO_CREATE, ONE_SHOT, IMMUTABLE broadcast identity",
            ),
            (
                "request",
                "val stopTarget: AndroidVpnNotificationStopTarget?",
                "val actionTarget: AndroidVpnNotificationStopTarget?",
                "must retain val stopTarget: AndroidVpnNotificationStopTarget?",
            ),
            (
                "receipt",
                "val stopTarget: AndroidVpnNotificationStopTarget?",
                "val actionTarget: AndroidVpnNotificationStopTarget?",
                "must retain val stopTarget: AndroidVpnNotificationStopTarget?",
            ),
            (
                "receipt",
                "stopTarget = stopTarget,",
                "stopTarget = null,",
                "request() must propagate its Authority-derived stopTarget",
            ),
            (
                "receipt",
                "stopTarget = request.stopTarget,",
                "stopTarget = null,",
                "stamp() must propagate request.stopTarget",
            ),
            (
                "receipt",
                "      !active.stopActionPresent ||\n",
                "      true || // !active.stopActionPresent\n",
                "receipts must reject snapshots without the exact Stop action",
            ),
            (
                "receipt",
                "      !active.stopActionMatchesStamp\n",
                "      true // !active.stopActionMatchesStamp\n",
                "receipts must reject snapshots without the exact Stop action",
            ),
            (
                "receipt",
                "      !snapshot.stopActionMatchesStamp\n",
                "      true // !snapshot.stopActionMatchesStamp\n",
                "receipts must reject snapshots without the exact Stop action",
            ),
            (
                "receipt",
                "val stopActionMatchesStamp: Boolean,",
                "val stopActionMatchesStamp: Boolean = stopActionPresent,",
                "explicit evidence, not default from presence",
            ),
            (
                "receipt",
                "observeNoActiveSafely(receiptHash)",
                "observeSafely(receiptHash) // observeNoActiveSafely(receiptHash)",
                "must use its barrier-backed absence observer",
            ),
        )
        for target, old, new, expected_detail in mutations:
            with self.subTest(target=target), tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                fixture = self._write_android_vpn_notification_stop_owner_fixture(repository)
                path = fixture[target]
                source = path.read_text(encoding="utf-8")
                self.assertIn(old, source)
                path.write_text(source.replace(old, new, 1), encoding="utf-8")

                violations = check_android_vpn_notification_stop_owner(repository)

                self.assertTrue(
                    any(expected_detail in item.detail for item in violations),
                    [item.detail for item in violations],
                )

    def test_android_vpn_notification_no_active_cannot_clear_only_after_publish(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            fixture = self._write_android_vpn_notification_stop_owner_fixture(repository)
            controller = fixture["controller"]
            source = controller.read_text(encoding="utf-8")
            safe_observer = (
                "      observeNoActive = { expectedReceiptHash ->\n"
                "        frameworkNotifications.forgetLatestAndRun {\n"
                "          observeActiveNotification(context, notificationID, expectedReceiptHash)\n"
                "        }\n"
                "      },\n"
            )
            late_only_observer = (
                "      observeNoActive = { expectedReceiptHash ->\n"
                "        observeActiveNotification(context, notificationID, expectedReceiptHash)\n"
                "      },\n"
            )
            self.assertIn(safe_observer, source)
            source = source.replace(safe_observer, late_only_observer, 1)
            source = source.replace(
                "    val result = publisher.publish(request)\n",
                "    val result = publisher.publish(request)\n"
                "    if (result is AndroidPlatformNotificationPublicationResult.NoActive) {\n"
                "      frameworkNotifications.forgetLatestAndRun { Unit }\n"
                "    }\n",
                1,
            )
            controller.write_text(source, encoding="utf-8")

            violations = check_android_vpn_notification_stop_owner(repository)

        self.assertTrue(
            any("pre-publish forgetLatestAndRun" in item.detail for item in violations),
            [item.detail for item in violations],
        )

    def test_android_vpn_notification_android_is_broadcast_requires_sdk_s_guard(self) -> None:
        for target in ("receipt_android_test", "stop_intent_android_test"):
            with self.subTest(target=target), tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                fixture = self._write_android_vpn_notification_stop_owner_fixture(repository)
                android_test = fixture[target]
                source = android_test.read_text(encoding="utf-8")
                guarded = (
                    "    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {\n"
                    "      assertTrue(actual.isBroadcast)\n"
                    "    }\n"
                )
                unguarded_with_decoy = (
                    "    // if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {\n"
                    "    assertTrue(actual.isBroadcast)\n"
                    "    // }\n"
                )
                self.assertIn(guarded, source)
                android_test.write_text(
                    source.replace(guarded, unguarded_with_decoy, 1),
                    encoding="utf-8",
                )

                violations = check_android_vpn_notification_stop_owner(repository)

                self.assertTrue(
                    any(
                        item.path == android_test
                        and "isBroadcast assertions must stay inside an SDK >= S guard"
                        in item.detail
                        for item in violations
                    ),
                    [item.detail for item in violations],
                )

    def test_android_vpn_notification_replay_cannot_restore_unowned_handler_post(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            host = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidVpnServiceFrameworkHost.kt"
            )
            host.parent.mkdir(parents=True)
            host.write_text(
                "val mainHandler = Handler()\n"
                "val scheduleStabilization = { replay: () -> Unit -> "
                "mainHandler.post { replay() } }\n",
                encoding="utf-8",
            )

            violations = check_android_vpn_notification_owner(repository)

        self.assertTrue(
            any("unowned Handler.post" in item.detail for item in violations),
        )

    def test_android_vpn_old_lease_requires_latest_generation_match(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            fence = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidVpnServiceOwnerFence.kt"
            )
            fence.parent.mkdir(parents=True)
            fence.write_text(
                "fun mayFinalize(owner: Any, leaseGeneration: Long) = "
                "currentEntry?.owner === owner\n",
                encoding="utf-8",
            )

            violations = check_android_vpn_notification_owner(repository)

        self.assertTrue(
            any("val generationBefore = latestGeneration" in item.detail for item in violations),
        )

    def test_android_vpn_notification_owner_requires_the_replacement_fence(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            service = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "NetpilotVpnService.kt"
            )
            service.parent.mkdir(parents=True)
            valid_source = (
                "fun replace() {\n"
                "  fenceVpnServiceOwnerReplacementWithRestartGuard(\n"
                "    revokePrevious = previous::fenceDurableOwnershipForReplacement,\n"
                "  )\n"
                "  replacement.cleanupRetired { Unit }\n"
                "}\n"
                "override fun onDestroy() { retireFrameworkNotificationReplay() }\n"
                "override fun onRevoke() { retireFrameworkNotificationReplay() }\n"
            )
            service.write_text(valid_source, encoding="utf-8")
            self.assertEqual([], check_android_vpn_notification_owner(repository))

            service.write_text(
                valid_source.replace(
                    "revokePrevious = previous::fenceDurableOwnershipForReplacement",
                    "revokePrevious = previous::retireFrameworkNotificationReplay",
                ),
                encoding="utf-8",
            )
            violations = check_android_vpn_notification_owner(repository)

        self.assertTrue(
            any("fenceDurableOwnershipForReplacement" in item.detail for item in violations),
            [item.detail for item in violations],
        )

    def test_retired_android_legacy_lifecycle_entrypoints_cannot_return(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidLegacyControlBindings.kt"
            )
            source.parent.mkdir(parents=True)
            source.write_text(
                " ".join(
                    (
                        "loadAppState",
                        "saveAppState",
                        "recoverTunnelSession",
                        "applyImportedRules",
                        "startTunnel",
                        "stopTunnel",
                        "reportUiHeartbeat",
                        "reportUiSessionEnd",
                    )
                ),
                encoding="utf-8",
            )
            violations = check_retired_android_platform_state(repository)

        self.assertEqual(len(violations), 8)
        self.assertTrue(
            all("legacy lifecycle method" in item.detail for item in violations)
        )

    def test_path_probe_legacy_json_boundaries_cannot_return(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            android = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "LegacyPathProbeJsonAdapter.kt"
            )
            android.parent.mkdir(parents=True)
            android.write_text("class LegacyPathProbeJsonAdapter\n", encoding="utf-8")
            bindings = android.parent / "AndroidLegacyControlBindings.kt"
            bindings.write_text('val method = "probePaths"\n', encoding="utf-8")
            activity = android.parent / "MainActivity.kt"
            activity.write_text("val pathProbeExecutor = Unit\n", encoding="utf-8")
            bridge = repository / "ui/flutter/lib/bridge/netpilot_bridge.dart"
            bridge.parent.mkdir(parents=True)
            bridge.write_text(
                "Future<PathProbeResultView> probePaths() { "
                "return _invokeOrMock('probePaths', jsonEncode({})); }\n",
                encoding="utf-8",
            )
            dispatch = bridge.parent / "mock_bridge/mock_dispatch.dart"
            dispatch.parent.mkdir(parents=True)
            dispatch.write_text("if (method == 'probePaths') {}\n", encoding="utf-8")
            client = bridge.parent / "control_v1_client.dart"
            client.write_text("class Client {}\n", encoding="utf-8")

            violations = check_typed_path_probe_boundary(repository)

        self.assertEqual(len(violations), 6)
        self.assertTrue(all("path probe" in item.detail.lower() for item in violations))

    def test_activity_request_legacy_paths_and_late_attach_cannot_return(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            android = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android"
            )
            android.mkdir(parents=True)
            (android / "AndroidLegacyControlBindings.kt").write_text(
                'val methods = listOf("ensureNotificationPermission", "exportDiagnostics", "pickProfileFile")\n',
                encoding="utf-8",
            )
            (android / "MainActivity.kt").write_text(
                """
                class MainActivity {
                  val legacy = externalRequests::exportDiagnostics
                  val picker = externalRequests::pickProfileFile
                  val channel = MethodChannel("netpilot/control")
                  fun onCreate(savedInstanceState: Any?) {
                    super.onCreate(savedInstanceState)
                    AndroidNetpilotActivityRequestProcessRuntime.attachActivity(this)
                  }
                }
                """,
                encoding="utf-8",
            )
            bridge = repository / "ui/flutter/lib/bridge"
            bridge.mkdir(parents=True)
            (bridge / "netpilot_bridge.dart").write_text(
                """
                Future<NotificationPermissionView> ensureNotificationPermission() {
                  return _invokeOrMock('ensureNotificationPermission', '{}');
                }
                Future<ExportDiagnosticsResultView> exportDiagnostics() {
                  return _invokeOrMock('exportDiagnostics', '{}');
                }
                Future<PickedProfileView> pickProfileFile() {
                  return _invokeOrMock('pickProfileFile', '{}');
                }
                """,
                encoding="utf-8",
            )
            (bridge / "control_v1_client.dart").write_text(
                "class Client {}\n",
                encoding="utf-8",
            )
            (bridge / "client.dart").write_text(
                "class NetPilotBridgeTransport {}\n",
                encoding="utf-8",
            )

            violations = check_typed_activity_request_boundary(repository)

        self.assertTrue(any("retired OP207/OP208/OP210/OP211" in item.detail for item in violations))
        self.assertTrue(any("before FlutterActivity" in item.detail for item in violations))
        self.assertTrue(any("without fallback" in item.detail for item in violations))
        self.assertTrue(any("require OP210" in item.detail for item in violations))
        self.assertTrue(any("require OP211" in item.detail for item in violations))
        self.assertTrue(any("production business bridge" in item.detail for item in violations))

    def test_android_platform_state_production_root_cannot_drop_atomic_cutover(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/MainActivity.kt"
            )
            source.parent.mkdir(parents=True)
            source.write_text("class MainActivity\n", encoding="utf-8")

            violations = check_retired_android_platform_state(repository)

        self.assertEqual(len(violations), 9)
        self.assertTrue(
            all("production root must retain" in item.detail for item in violations)
        )

    def test_activity_request_boundary_rejects_unbounded_diagnostics_writer_executor(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            android = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android"
            )
            android.mkdir(parents=True)
            (android / "AndroidFrameworkActivityRequestRuntime.kt").write_text(
                "object Runtime {\n"
                "  val diagnosticsExportExecutor = Executors.newSingleThreadExecutor()\n"
                "  val writer = AndroidDiagnosticsExportWriteExecutor { true }\n"
                "}\n",
                encoding="utf-8",
            )

            violations = check_typed_activity_request_boundary(repository)

        self.assertTrue(
            any("accepted-never-run executor" in item.detail for item in violations)
        )
        self.assertTrue(
            any("diagnostics writer owner is missing" in item.detail for item in violations)
        )

    def test_activity_request_boundary_rejects_narrow_profile_picker_primary_mime(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            android = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android"
            )
            android.mkdir(parents=True)
            (android / "AndroidFrameworkActivityRequestRuntime.kt").write_text(
                'val pickerType = run { type = "text/*" }\n',
                encoding="utf-8",
            )

            violations = check_typed_activity_request_boundary(repository)

        self.assertTrue(
            any("profile picker must use */*" in item.detail for item in violations)
        )

    def test_activity_request_boundary_requires_diagnostics_writer_deadline_fences(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            android = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android"
            )
            android.mkdir(parents=True)
            (android / "AndroidFrameworkActivityRequestRuntime.kt").write_text(
                "AndroidBoundedProfileFileReadExecutor()\n"
                "CancellationSignal()\n"
                "AndroidProfileFileReadCancellation(document::cancel)\n"
                'openAssetFileDescriptor(source, "r", cancellationSignal)\n'
                "AndroidDiagnosticsExportAsyncOwner(\n"
                "AndroidDiagnosticsExportIoCoordinator(\n"
                "owner = diagnosticsExportOwner\n",
                encoding="utf-8",
            )
            (android / "AndroidDiagnosticsExportAsyncOwner.kt").write_text(
                "class AndroidDiagnosticsExportAsyncOwner\n",
                encoding="utf-8",
            )

            violations = check_typed_activity_request_boundary(repository)

        self.assertTrue(
            any("installStartDeadline(task)" in item.detail for item in violations)
        )
        self.assertTrue(
            any("TimedOutOutcomeUnknown" in item.detail for item in violations)
        )
        self.assertTrue(
            any("lateCompletionCount += 1" in item.detail for item in violations)
        )

    def test_control_v1_reply_boundary_rejects_direct_callback_and_infinite_cancellation(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            android = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android"
            )
            android.mkdir(parents=True)
            (android / "AndroidControlV1HostCoordinator.kt").write_text(
                "pendingRequest.replyOnce(response)\n"
                "deadline.cancelAndAwait()\n",
                encoding="utf-8",
            )
            (android / "AndroidBoundedAsyncLanes.kt").write_text(
                "interface Handle { fun cancelAndAwait() { cancelAndAwait(Long.MAX_VALUE) } }\n",
                encoding="utf-8",
            )

            violations = check_typed_activity_request_boundary(repository)

        details = [item.detail for item in violations]
        self.assertTrue(any("unbounded/direct callback" in detail for detail in details), details)
        self.assertTrue(any("reply owner is missing" in detail for detail in details), details)
        self.assertTrue(any("infinite cancellation path" in detail for detail in details), details)

    def test_android_platform_state_graph_markers_must_live_in_composition_root(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/MainActivity.kt"
            )
            source.parent.mkdir(parents=True)
            source.write_text(
                "vpnPermissionLifecycle.frameworkCreated(generation)\n"
                "vpnPermissionLifecycle.captureCallback\n"
                "AndroidControlV1DeferredProductionBindings {\n"
                "AndroidNetpilotPlatformStateProcessRuntime.acquire\n"
                "platformState = platformState\n"
                "activityDiagnosticsOwner = lazy\n"
                "diagnosticsExecutor.execute\n"
                "AndroidCoreRuntimeCommitStager(\n"
                "adaptiveRoutingEffectRouter.route(commit)\n",
                encoding="utf-8",
            )

            violations = check_retired_android_platform_state(repository)

        self.assertEqual(7, len(violations))
        self.assertTrue(
            all(item.path.name == "AndroidMainActivityComposition.kt" for item in violations)
        )

    def test_android_platform_state_root_cannot_read_or_rearm_legacy_session(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/MainActivity.kt"
            )
            source.parent.mkdir(parents=True)
            source.write_text(
                "AndroidControlV1DeferredProductionBindings {\n"
                "AndroidNetpilotPlatformStateProcessRuntime.acquire\n"
                "platformState = platformState\n"
                "vpnPermissionLifecycle.frameworkCreated(generation)\n"
                "vpnPermissionLifecycle.captureCallback\n"
                "activityDiagnosticsOwner = lazy\n"
                "diagnosticsExecutor.execute\n"
                "AndroidCoreRuntimeCommitStager(\n"
                "adaptiveRoutingEffectRouter.route(commit)\n"
                "NetpilotVpnService.statusMap\n"
                "rearmRuntimeApplyForProcessWithoutService\n",
                encoding="utf-8",
            )
            self._write_main_activity_composition_markers(source.parent)

            violations = check_retired_android_platform_state(repository)

        self.assertEqual(len(violations), 2)
        self.assertTrue(all("must not use legacy" in item.detail for item in violations))

    def test_android_platform_state_root_cannot_restore_legacy_core_reconciler(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/MainActivity.kt"
            )
            source.parent.mkdir(parents=True)
            source.write_text(
                "AndroidControlV1DeferredProductionBindings {\n"
                "AndroidNetpilotPlatformStateProcessRuntime.acquire\n"
                "platformState = platformState\n"
                "vpnPermissionLifecycle.frameworkCreated(generation)\n"
                "vpnPermissionLifecycle.captureCallback\n"
                "activityDiagnosticsOwner = lazy\n"
                "diagnosticsExecutor.execute\n"
                "AndroidCoreRuntimeCommitStager(\n"
                "adaptiveRoutingEffectRouter.route(commit)\n"
                "AndroidNetpilotCoreRuntimeReconciler.committed\n",
                encoding="utf-8",
            )
            self._write_main_activity_composition_markers(source.parent)

            violations = check_retired_android_platform_state(repository)

        self.assertEqual(len(violations), 1)
        self.assertIn("must not use legacy", violations[0].detail)

    def test_android_activity_cannot_restore_main_thread_platform_state_io(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/MainActivity.kt"
            )
            source.parent.mkdir(parents=True)
            source.write_text(
                "AndroidControlV1DeferredProductionBindings {\n"
                "AndroidNetpilotPlatformStateProcessRuntime.acquire\n"
                "platformState = platformState\n"
                "vpnPermissionLifecycle.frameworkCreated(generation)\n"
                "vpnPermissionLifecycle.captureCallback\n"
                "activityDiagnosticsOwner = lazy\n"
                "diagnosticsExecutor.execute\n"
                "AndroidCoreRuntimeCommitStager(\n"
                "adaptiveRoutingEffectRouter.route(commit)\n"
                "private val platformStateComposition by lazy\n"
                "platformStateComposition.permissionRegistry\n"
                "stagedVpnPermission\n"
                "activeVpnPermission\n"
                ".attachment.resume()\n"
                ".attachment.captureCallback(\n"
                "platformStateComposition.repository.snapshotAuthority()\n",
                encoding="utf-8",
            )
            self._write_main_activity_composition_markers(source.parent)

            violations = check_retired_android_platform_state(repository)

        self.assertEqual(len(violations), 7)
        self.assertTrue(all("must not perform platform-state I/O" in item.detail for item in violations))

    def test_android_lifecycle_and_configure_cannot_run_deferred_io_inline(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/MainActivity.kt"
            )
            source.parent.mkdir(parents=True)
            source.write_text(
                "AndroidControlV1DeferredProductionBindings {\n"
                "platformState = platformState\n"
                "vpnPermissionLifecycle.captureCallback\n"
                "activityDiagnosticsOwner = lazy\n"
                "diagnosticsExecutor.execute\n"
                "AndroidCoreRuntimeCommitStager(\n"
                "adaptiveRoutingEffectRouter.route(commit)\n"
                "override fun onCreate(savedInstanceState: Any?) {\n"
                "  vpnPermissionLifecycle.frameworkCreated(generation)\n"
                "  super.onCreate(savedInstanceState)\n"
                "}\n"
                "override fun onResume() {\n"
                "  AndroidNetpilotPlatformStateProcessRuntime.acquire(context)\n"
                "}\n"
                "override fun onPause() { snapshotAuthority() }\n"
                "override fun configureFlutterEngine(engine: Any) { getSharedPreferences() }\n",
                encoding="utf-8",
            )
            self._write_main_activity_composition_markers(source.parent)

            violations = check_retired_android_platform_state(repository)

        self.assertEqual(len(violations), 4)
        self.assertTrue(any("only after super.onCreate" in item.detail for item in violations))
        self.assertTrue(any("configureFlutterEngine" in item.detail for item in violations))

    def test_android_host_transition_actor_accepts_atomic_command_admission(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source_root = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android"
            )
            source_root.mkdir(parents=True)
            (source_root / "AndroidPlatformStateRepository.kt").write_text(
                "class AndroidPlatformStateRepository {\n"
                "  @Synchronized\n"
                "  fun applyAuthorityTransition(planner: (Authority) -> Transition): Applied {\n"
                "    val current = owned(requireNotNull(resolveAuthorityCache().authority))\n"
                "    return when (val transition = planner(current)) {\n"
                "      is Commit -> Applied(\n"
                "        authority = commit(transition.transaction),\n"
                "      )\n"
                "      is Replay -> {\n"
                "        if (transition.authority !== current) error(\"stale\")\n"
                "        Applied(authority = current)\n"
                "      }\n"
                "    }\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidControlV1PlatformHostMutationOperations.kt").write_text(
                "class AndroidRepositoryControlV1PlatformHostMutationOperations {\n"
                "  override fun execute(request: Request): Response {\n"
                "    val applied = applyNewOrReplay(request)\n"
                "    return response(applied)\n"
                "  }\n"
                "  private fun applyNewOrReplay(request: Request): Applied {\n"
                "    return repository.applyAuthorityTransition { current ->\n"
                "      planNew(current, request)\n"
                "    }\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidPlatformOutboxClaimCoordinator.kt").write_text(
                "class AndroidPlatformOutboxClaimCoordinator {\n"
                "  fun claim(ticket: Ticket): Result {\n"
                "    return applyClaim(ticket, expectedClaimAttempt = null)\n"
                "  }\n"
                "  fun claimAfterRecoveryWake(ticket: Ticket, recoveryWakeAttempt: Long): Result {\n"
                "    require(recoveryWakeAttempt > 0)\n"
                "    return applyClaim(ticket, expectedClaimAttempt = recoveryWakeAttempt)\n"
                "  }\n"
                "  private fun applyClaim(ticket: Ticket, expectedClaimAttempt: Long?): Result {\n"
                "    val applied = repository.applyAuthorityTransition { current ->\n"
                "      planClaim(current, ticket, expectedClaimAttempt)\n"
                "    }\n"
                "    val effect = locate(applied.authority, ticket)\n"
                "    return Claimed(claim = effect.exactClaim())\n"
                "  }\n"
                "  private fun planClaim(\n"
                "    current: Authority, ticket: Ticket, expectedClaimAttempt: Long?,\n"
                "  ): Transition {\n"
                "    val effect = locate(current, ticket)\n"
                "    if (!effect.ready) return AndroidPlatformStateAuthorityTransition.Replay(current)\n"
                "    val candidate = AndroidHostDurableAggregatePolicy.claimEffect(effect)\n"
                "    val claim = candidate.claim\n"
                "    if (expectedClaimAttempt != null && claim.attempt != expectedClaimAttempt) {\n"
                "      throw AndroidPlatformStateConflictException(current.version)\n"
                "    }\n"
                "    return Commit(\n"
                "      AndroidPlatformStateAuthorityCommit(candidate),\n"
                "      postCommitWork = null,\n"
                "    )\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidPlatformOutboxPump.kt").write_text(
                "class AndroidPlatformOutboxPump {\n"
                "  private fun claimNativeAfterRecoveryWake(ticket: Ticket): Result {\n"
                "    val current = repository.snapshotAuthority()\n"
                "    val claim = prepare(current, ticket)\n"
                "    recoveryWakeScheduler.arm(claim.wake)\n"
                "    return claimCoordinator.claimAfterRecoveryWake(\n"
                "      ticket, recoveryWakeAttempt = claim.attempt,\n"
                "    )\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidPlatformStartPrepareOutboxWorker.kt").write_text(
                "class AndroidPlatformStartPrepareOutboxWorker {\n"
                "  fun execute(): Result {\n"
                "    val prepared = coreArtifact.prepare(request)\n"
                "    val decision = if (payload.establishOnly) {\n"
                "      AndroidPlatformStartPermissionRoute.EstablishOnly(successorEffectID)\n"
                "    } else {\n"
                "      decideInteractivePermission(claim, materialization, successorEffectID, nowUnixMs)\n"
                "    }\n"
                "    armDecisionCacheExpiry(prepared)\n"
                "    val applied = applyPreparedStart(prepared, decision)\n"
                "    scheduler.schedule(ticket)\n"
                "    return result(applied)\n"
                "  }\n"
                "  private fun decideInteractivePermission(): Route {\n"
                "    return permissionDecision.decide()\n"
                "  }\n"
                "  private fun applyPreparedStart(prepared: Prepared, decision: Decision): Applied {\n"
                "    return applyClaimTransition(claim) { current, located ->\n"
                "      AndroidPlatformStateAuthorityTransitionPolicy.continuePreparedStart(\n"
                "        current, prepared, decision,\n"
                "      )\n"
                "    }\n"
                "  }\n"
                "  private fun rejectTerminal(): Result {\n"
                "    return applyClaimTransition(claim) { current, located ->\n"
                "      AndroidPlatformStateAuthorityTransitionPolicy.rejectStartPreparation(\n"
                "        current, located.command,\n"
                "      )\n"
                "    }\n"
                "  }\n"
                "  private fun applyClaimTransition(planner: Planner): Applied {\n"
                "    return repository.applyAuthorityTransition { current ->\n"
                "      val located = locate(current, claim)\n"
                "      if (!located.claimed) {\n"
                "        AndroidPlatformStateAuthorityTransition.Replay(current)\n"
                "      } else {\n"
                "        requireExactClaimedContext(located, claim, nowUnixMs)\n"
                "        planner(current, located)\n"
                "      }\n"
                "    }\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidPlatformReloadPrepareOutboxWorker.kt").write_text(
                "class AndroidPlatformReloadPrepareOutboxWorker {\n"
                "  fun execute(): Result {\n"
                "    val secret = controllerSecret.secretFor(owner)\n"
                "    val prepared = coreArtifact.prepare(request)\n"
                "    val topology = observeExactNativeTopology(applied)\n"
                "    armDecisionCacheExpiry(prepared)\n"
                "    val transition = applyPreparedReload(prepared, topology)\n"
                "    scheduler.schedule(ticket)\n"
                "    return result(transition)\n"
                "  }\n"
                "  private fun applyPreparedReload(prepared: Prepared, topology: Topology): Applied {\n"
                "    return applyClaimTransition(claim) { current, located ->\n"
                "      val applied = requireCurrentApplied(located, claim)\n"
                "      val desired = materialize(prepared, applied)\n"
                "      completeCoveredCoreRuntimeSnapshot(current, desired)\n"
                "      continuePreparedReload(current, desired)\n"
                "      continuePreparedCoreRuntimeStart(current, desired, topology)\n"
                "      continuePreparedCoreRuntimeReload(current, desired, topology)\n"
                "    }\n"
                "  }\n"
                "  private fun rejectTerminal(): Result {\n"
                "    return applyClaimTransition(claim) { current, located ->\n"
                "      AndroidPlatformReloadAuthorityTransitionPolicy.rejectPreparation(\n"
                "        current, located.command,\n"
                "      )\n"
                "    }\n"
                "  }\n"
                "  private fun applyClaimTransition(planner: Planner): Applied {\n"
                "    return repository.applyAuthorityTransition { current ->\n"
                "      val located = locate(current, claim)\n"
                "      if (!located.claimed) {\n"
                "        AndroidPlatformStateAuthorityTransition.Replay(current)\n"
                "      } else {\n"
                "        requireExactClaimedContext(located, claim, nowUnixMs)\n"
                "        planner(current, located)\n"
                "      }\n"
                "    }\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidReservedStopPromoter.kt").write_text(
                "class AndroidReservedStopPromoter {\n"
                "  fun promote(): Result {\n"
                "    repeat(MAX_CAS_ATTEMPTS) {\n"
                "      val applied = repository.applyAuthorityTransition { current ->\n"
                "        val waiter = current.host.lifecycleOwnership.reservedStop\n"
                "        AndroidPlatformStopAuthorityTransitionPolicy.promoteReservedStop(\n"
                "          current, nowUnixMs,\n"
                "        )\n"
                "      }\n"
                "      if (!applied.committed) {\n"
                "        val waiter = applied.authority.host.lifecycleOwnership.reservedStop\n"
                "        return waiting(waiter)\n"
                "      }\n"
                "      outboxScheduler.schedule(ticket)\n"
                "      return promoted(applied)\n"
                "    }\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidPlatformVpnPermissionResultSettlementWorker.kt").write_text(
                "class AndroidPlatformVpnPermissionResultSettlementWorker {\n"
                "  fun settle(claim: Claim, nowUnixMs: Long): Result {\n"
                "    repeat(MAX_CAS_ATTEMPTS) {\n"
                "      val applied = repository.applyAuthorityTransition { current ->\n"
                "        val located = locate(current, claim)\n"
                "        requireExactPendingContext(located, claim, nowUnixMs)\n"
                "        expireToUnknown(current, claim, nowUnixMs)\n"
                "        AndroidPlatformStateAuthorityTransitionPolicy.grantVpnPermission(\n"
                "          current, claim,\n"
                "        )\n"
                "        AndroidPlatformStateAuthorityTransitionPolicy.rejectVpnPermission(\n"
                "          current, claim,\n"
                "        )\n"
                "      }\n"
                "      val located = locate(applied.authority, claim)\n"
                "      if (!applied.committed) return replay(located)\n"
                "      applied.postCommitWork?.let(scheduler::schedule)\n"
                "      return committed(applied)\n"
                "    }\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidPlatformPublishNotificationOutboxWorker.kt").write_text(
                "class AndroidPlatformPublishNotificationOutboxWorker {\n"
                "  fun execute(): Result {\n"
                "    val outcome = notification.publish(request)\n"
                "    return settlePublishedOutcome(claim, outcome, clock)\n"
                "  }\n"
                "  fun settlePublishedOutcome(): Result {\n"
                "    val applied = repository.applyAuthorityTransition { current ->\n"
                "      val located = locate(current, claim)\n"
                "      requireExactClaimedContext(located, claim, completedUnixMs)\n"
                "      val candidate = AndroidHostDurableAggregatePolicy.settleAndComplete(\n"
                "        current, claim,\n"
                "      )\n"
                "      hostCandidateTransition(current, candidate)\n"
                "    }\n"
                "    val committed = applied.authority\n"
                "    wakeReadySuccessor(committed, claim)\n"
                "    return result(committed)\n"
                "  }\n"
                "  fun commitNotAppliedRelease(): Result {\n"
                "    var conflicts = 0\n"
                "    val applied = repository.applyAuthorityTransition { current ->\n"
                "      AndroidHostCommandEffectPolicy.isExactNotAppliedRelease(effect, claim)\n"
                "      val candidate = AndroidHostDurableAggregatePolicy.releaseClaimNotApplied(\n"
                "        current, claim,\n"
                "      )\n"
                "      hostCandidateTransition(current, candidate)\n"
                "    }\n"
                "    if (conflicts < MAX_NOT_APPLIED_CAS_ATTEMPTS) conflicts += 1\n"
                "    scheduleReleasedRetry(applied.authority, claim, nowUnixMs)\n"
                "    return result(applied)\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidPlatformDurableOutboxReconciler.kt").write_text(
                "class AndroidPlatformDurableOutboxReconciler {\n"
                "  fun reconcileOnce(): Report {\n"
                "    val proof = observe(\n"
                "      current, effect, reason, nowUnixMs, target, events,\n"
                "    )\n"
                "    val preparation = prepareAuthorityInputs(current, effect, proof)\n"
                "    val expired = applyExpiredClaimTransition(target, effect, proof, preparation)\n"
                "    val observed = prepareResolutionObservation(current, effect)\n"
                "    val applied = applyResolutionTransition(target, effect, observed)\n"
                "    postCommitScheduler.schedule(ticket)\n"
                "    return report(applied, expired)\n"
                "  }\n"
                "  private fun prepareAuthorityInputs(): Preparation {\n"
                "    return resolver.prepare(request)\n"
                "  }\n"
                "  private fun applyExpiredClaimTransition(): Attempt {\n"
                "    return applyTransition { current ->\n"
                "      val ownerEffect = locate(current, target)\n"
                "      preparationMatches(current, target, preparation)\n"
                "      AndroidHostDurableAggregatePolicy.expireEffectToUnknown(ownerEffect)\n"
                "      expiredClaimTransaction(current, ownerEffect)\n"
                "    }\n"
                "  }\n"
                "  private fun applyResolutionTransition(): Attempt {\n"
                "    return applyTransition { current ->\n"
                "      val ownerEffect = locate(current, target)\n"
                "      preparationMatches(current, target, prepared.preparation)\n"
                "      validateResolutionEffect(ownerEffect, route, prepared.proof, nowUnixMs)\n"
                "      resolver.resolveUnknown(request)\n"
                "      resolver.resolveSupersededProcessClaim(request)\n"
                "      bindNativeRuntimeFence(transition, prepared.proof)\n"
                "    }\n"
                "  }\n"
                "  private fun applyTransition(planner: Planner): Attempt {\n"
                "    return repository.applyAuthorityTransition(planner)\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidPlatformDurableOutboxAuthoritativeAdapters.kt").write_text(
                "class AndroidPlatformPolicyOutboxAuthoritativeResolver {\n"
                "  fun prepare(): Preparation {\n"
                "    val bytes = repository.readArtifact(descriptor.content)\n"
                "    return prepared(strictUtf8(bytes))\n"
                "  }\n"
                "  fun projectExpiredClaim(): Authority = project(preparation)\n"
                "  fun resolveUnknown(): Transition = resolve(preparation)\n"
                "  fun resolveSupersededProcessClaim(): Transition = resolve(preparation)\n"
                "  fun materialization(): String {\n"
                "    return prepared.configByContent[descriptor.content]\n"
                "      ?: error(\"authoritative resolution prepared artifact is absent\")\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidCoreRuntimeCommitStager.kt").write_text(
                "class AndroidCoreRuntimeCommitStager {\n"
                "  fun stage(): Result {\n"
                "    val nowUnixMs = positiveClock()\n"
                "    val internalLogicalID = internalLogicalID(commit.ref)\n"
                "    repeat(MAX_CAS_ATTEMPTS) {\n"
                "      val applied = repository.applyAuthorityTransition { current ->\n"
                "        planTransition(current, commit, internalLogicalID, nowUnixMs)\n"
                "      }\n"
                "      val existing = applied.authority.host.commands[internalLogicalID]\n"
                "      if (existing != null) return durableResult(commit, applied, existing)\n"
                "    }\n"
                "    return noOp()\n"
                "  }\n"
                "  private fun planTransition(): Transition {\n"
                "    current.host.commands[internalLogicalID]?.let { existing ->\n"
                "      requireReplayIdentity(commit, existing)\n"
                "      return Replay(current)\n"
                "    }\n"
                "    val applied = classifyTarget(current, commit, profileID)\n"
                "    requireRecoverableIdentity(current, commit.ref, nowUnixMs)\n"
                "    return AndroidPlatformCoreRuntimeCommitAuthorityTransitionPolicy.reserve(\n"
                "      current, command, applied, effectID, nowUnixMs,\n"
                "    )\n"
                "  }\n"
                "  private fun durableResult(): Result {\n"
                "    val ticket = readyTicket(applied.authority, existing.ref)\n"
                "    if (applied.postCommitWork != ticket) error(\"mismatch\")\n"
                "    ticket?.let(::scheduleSafely)\n"
                "    return result(applied)\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidCoreRuntimeSnapshotReconcile.kt").write_text(
                "class AndroidCoreRuntimeProcessStartSnapshotScanner {\n"
                "  fun reconcile(): Result {\n"
                "    val staged = stager.stage(evidence)\n"
                "    if (staged is AndroidCoreRuntimeSnapshotStageResult.NoOp) return noOp()\n"
                "    return failClosedStopper.stage(version, staged.commandRef)\n"
                "  }\n"
                "}\n"
                "class AndroidCoreRuntimeLineageFailClosedStopper {\n"
                "  fun stage(): Ref {\n"
                "    val admissionNow = clock().takeIf { it > 0 }\n"
                "    repeat(MAX_CAS_ATTEMPTS) {\n"
                "      val applied = repository.applyAuthorityTransition { current ->\n"
                "        val planned = planTransition(\n"
                "          current, authoritativeCoreVersion, snapshotCommandRef, admissionNow,\n"
                "        )\n"
                "        planned.transition\n"
                "      }\n"
                "      val retained = applied.authority.host.commands[ref.logicalID]\n"
                "      val ticket = readyTicket(applied.authority, retained.ref)\n"
                "      if (applied.postCommitWork != ticket) error(\"mismatch\")\n"
                "      ticket?.let { wake -> outboxScheduler.schedule(wake) }\n"
                "      return retained.ref\n"
                "    }\n"
                "  }\n"
                "  private fun planTransition(): Plan {\n"
                "    val snapshot = current.host.commands[snapshotCommandRef.logicalID]\n"
                "    AndroidCoreRuntimeSnapshotReloadPayloadCodec.decode(snapshot)\n"
                "    if (cursor != snapshotPayload.activeSession) error(\"session changed\")\n"
                "    if (appliedVersion.sameLineage(authoritativeCoreVersion)) error(\"not forked\")\n"
                "    current.host.commands.values.firstOrNull { it.active }\n"
                "    AndroidControlV1HostCommandCanonicalizer.canonicalize(execute)\n"
                "    return AndroidPlatformStopAuthorityTransitionPolicy.reserveActiveStop(\n"
                "      current, command, effectID, cursor, admissionNow,\n"
                "    )\n"
                "  }\n"
                "}\n"
                "class AndroidCoreRuntimeSnapshotStager {\n"
                "  fun settleStalePending() {\n"
                "    val now = positiveClock()\n"
                "    applyTransition { current ->\n"
                "      planSettleStalePending(current, profileID, activeSession, now)\n"
                "    }\n"
                "  }\n"
                "  fun stage(): Result {\n"
                "    val now = positiveClock()\n"
                "    val applied = applyTransition { current ->\n"
                "      planStage(current, evidence, now, mode).transition\n"
                "    }\n"
                "    val ticket = readyTicket(applied.authority, command.ref)\n"
                "    if (applied.postCommitWork != ticket) error(\"mismatch\")\n"
                "    ticket?.takeIf { scheduleWake }?.let(::scheduleSafely)\n"
                "    if (outcome.promoteAfterCommit) promotePending(scheduleWake)\n"
                "    val latest = snapshot()\n"
                "    return result(latest)\n"
                "  }\n"
                "  fun promotePending() {\n"
                "    val now = positiveClock()\n"
                "    val applied = applyTransition { current ->\n"
                "      planPendingPromotion(current, now)\n"
                "    }\n"
                "    applied.postCommitWork?.takeIf { scheduleWake }?.let(::scheduleSafely)\n"
                "  }\n"
                "  private fun planStage(): Plan {\n"
                "    activeCursor(current, evidence)\n"
                "    decodedSnapshotCommands(current)\n"
                "    completePendingStaleTransition(current, stale.command, now)\n"
                "    requireEvidenceWindow(current, evidence, now)\n"
                "    stableApplied(current, active, evidence.profileID)\n"
                "    reservePending(\n"
                "      current, command, pending.command, now,\n"
                "    )\n"
                "    return AndroidPlatformCoreRuntimeCommitAuthorityTransitionPolicy.reserve(\n"
                "      current, command, applied, effectID, now,\n"
                "    )\n"
                "  }\n"
                "  private fun planSettleStalePending(): Transition {\n"
                "    decodedSnapshotCommands(current)\n"
                "    return completePendingStaleTransition(current, pending.command, now)\n"
                "  }\n"
                "  private fun planPendingPromotion(): Transition {\n"
                "    decodedSnapshotCommands(current)\n"
                "    stableApplied(current, it, pending.payload.evidence.profileID)\n"
                "    completePendingCoveredTransition(current, pending.command, now)\n"
                "    completePendingStaleTransition(current, pending.command, now)\n"
                "    AndroidHostDurableAggregatePolicy.promoteSnapshotPending(aggregate)\n"
                "    return commitTransition(current, candidate, effectID)\n"
                "  }\n"
                "  private fun applyTransition(planner: Planner): Applied {\n"
                "    return repository.applyAuthorityTransition(planner)\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidDecisionCacheExpiryCoordinator.kt").write_text(
                "fun interface AndroidDecisionCacheExpiryFailClosedStopPort {\n"
                "  fun stage(\n"
                "    authoritativeCoreVersion: AndroidCoreStateVersion,\n"
                "    snapshotCommandRef: AndroidHostCommandRef,\n"
                "  )\n"
                "}\n"
                "class AndroidDecisionCacheExpiryCoordinator {\n"
                "  fun reconcile(): Result {\n"
                "    val snapshot = snapshotStager.stage(evidence)\n"
                "    if (snapshot is AndroidCoreRuntimeSnapshotStageResult.Durable) {\n"
                "      failClosedStop.stage(evidence.stateVersion, snapshot.commandRef)\n"
                "    }\n"
                "    return result(snapshot)\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidPlatformStateProcessRuntime.kt").write_text(
                "class AndroidPlatformStateProcessRuntime {\n"
                "  fun build() {\n"
                "    val port = AndroidDecisionCacheExpiryFailClosedStopPort { version, snapshotRef ->\n"
                "      coreLineageFailClosedStopper.stage(version, snapshotRef)\n"
                "    }\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidPlatformNativeOutboxWorker.kt").write_text(
                "class AndroidPlatformNativeOutboxWorker {\n"
                "  fun execute(): Result {\n"
                "    val dispatchRequest = when (val request = prepared.request) {\n"
                "      is AndroidPlatformNativeEffectRequest.Start -> request.copy(appliedSourceReceipt = appliedSourceReceipt)\n"
                "      is AndroidPlatformNativeEffectRequest.Reload -> request.copy(appliedSourceReceipt = appliedSourceReceipt)\n"
                "      is AndroidPlatformNativeEffectRequest.Rollback -> request.copy(appliedSourceReceipt = appliedSourceReceipt)\n"
                "      is AndroidPlatformNativeEffectRequest.Stop,\n"
                "      is AndroidPlatformNativeEffectRequest.Cleanup -> request\n"
                "    }\n"
                "    val outcome = native.execute(dispatchRequest)\n"
                "    val completedUnixMs = clock.now()\n"
                "    val proof = effectProof(claim, prepared.request, outcome, witness, completedUnixMs)\n"
                "    return commitTerminalOutcome(claim, prepared, proof, completedUnixMs)\n"
                "  }\n"
                "  private fun commitTerminalOutcome(): Result {\n"
                "    val applied = try {\n"
                "      repository.applyAuthorityTransition { current ->\n"
                "        val located = locate(current, claim)\n"
                "        requireExactClaimedContext(located, claim, completedUnixMs)\n"
                "        requirePreparedRequestContext(located, prepared)\n"
                "        val transition = completeTransition(located, prepared, proof, completedUnixMs)\n"
                "        bindNativeRuntimeFence(transition.transaction, proof)\n"
                "      }\n"
                "    } catch (failure: Throwable) {\n"
                "      return reconcileTerminalCommit(claim, proof, failure)\n"
                "    }\n"
                "    val settled = locate(applied.authority, claim)\n"
                "    requireExactTerminalSettlement(settled, claim, proof)\n"
                "    wakeReadySuccessor(applied.authority, claim)\n"
                "    return result(applied)\n"
                "  }\n"
                "  private fun requirePreparedRequestContext() = Unit\n"
                "  private fun commitNotAppliedRelease(): Result {\n"
                "    val applied = repository.applyAuthorityTransition { current ->\n"
                "      val located = locate(current, claim)\n"
                "      AndroidHostCommandEffectPolicy.isExactNotAppliedRelease(effect, claim)\n"
                "      requireExactClaimedContext(located, claim, nowUnixMs)\n"
                "      AndroidPlatformNativePreDispatchReleaseAuthorityTransitionPolicy.release(\n"
                "        current, proof, nowUnixMs,\n"
                "      )\n"
                "    }\n"
                "    scheduleReleasedClaim(applied.authority, claim, nowUnixMs)\n"
                "    return result(applied)\n"
                "  }\n"
                "  private fun replayTerminalSettlement() {\n"
                "    requireExactTerminalSettlement(located, claim, proof)\n"
                "  }\n"
                "  private fun requireExactTerminalSettlement() = Unit\n"
                "  private fun AndroidHostCommandEffect.matchesExactProof() = true\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidPlatformIdleNativeRuntimeRecovery.kt").write_text(
                "class AndroidPlatformIdleNativeRuntimeRecovery {\n"
                "  fun ensureObligation(): Result {\n"
                "    val runtime = proofStore.readRuntime()\n"
                "    val detachedFence = detached(runtime)\n"
                "    val applied = repository.applyAuthorityTransition { current ->\n"
                "      plan(current, detachedFence)?.let { transaction ->\n"
                "        Commit(transaction = transaction, postCommitWork = null)\n"
                "      } ?: AndroidPlatformStateAuthorityTransition.Replay(current)\n"
                "    }\n"
                "    return result(applied)\n"
                "  }\n"
                "  private fun plan(current: Authority, detachedFence: Fence): Commit {\n"
                "    return AndroidPlatformStateAuthorityCommit(\n"
                "      authority = current,\n"
                "      nativeRuntimeDetachedFence = detachedFence,\n"
                "    )\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )

            violations = check_android_host_transition_actor_boundary(repository)

        self.assertEqual([], violations)

    def test_android_host_transition_actor_rejects_split_planning_and_commit(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            source_root = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android"
            )
            source_root.mkdir(parents=True)
            (source_root / "AndroidPlatformStateRepository.kt").write_text(
                "class AndroidPlatformStateRepository {\n"
                "  fun applyAuthorityTransition(planner: (Authority) -> Transition): Applied {\n"
                "    val current = snapshotAuthority()\n"
                "    return Applied(authority = current)\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidControlV1PlatformHostMutationOperations.kt").write_text(
                "class AndroidRepositoryControlV1PlatformHostMutationOperations {\n"
                "  override fun execute(request: Request): Response {\n"
                "    val current = snapshot()\n"
                "    return response(planNew(current, request))\n"
                "  }\n"
                "  private fun applyNewOrReplay(request: Request): Applied {\n"
                "    val current = repository.snapshotAuthority()\n"
                "    return repository.commit(planNew(current, request))\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidPlatformOutboxClaimCoordinator.kt").write_text(
                "class AndroidPlatformOutboxClaimCoordinator {\n"
                "  fun claim(ticket: Ticket): Result {\n"
                "    val current = repository.snapshotAuthority()\n"
                "    val candidate = AndroidHostDurableAggregatePolicy.claimEffect(current)\n"
                "    val durable = repository.commit(candidate)\n"
                "    return Claimed(durable)\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidPlatformOutboxPump.kt").write_text(
                "class AndroidPlatformOutboxPump {\n"
                "  private fun claimNativeAfterRecoveryWake(ticket: Ticket): Result {\n"
                "    val current = repository.snapshotAuthority()\n"
                "    val candidate = prepare(current, ticket)\n"
                "    val committed = repository.commit(candidate)\n"
                "    recoveryWakeScheduler.arm(candidate.wake)\n"
                "    return Claimed(committed)\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidPlatformStartPrepareOutboxWorker.kt").write_text(
                "class AndroidPlatformStartPrepareOutboxWorker {\n"
                "  fun execute(): Result {\n"
                "    val current = repository.snapshotAuthority()\n"
                "    val prepared = coreArtifact.prepare(request)\n"
                "    val committed = repository.commit(plan(current, prepared))\n"
                "    armDecisionCacheExpiry(prepared)\n"
                "    scheduler.schedule(ticket)\n"
                "    return result(committed)\n"
                "  }\n"
                "  private fun rejectTerminal(): Result {\n"
                "    return repository.commit(reject(snapshot()))\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidPlatformReloadPrepareOutboxWorker.kt").write_text(
                "class AndroidPlatformReloadPrepareOutboxWorker {\n"
                "  fun execute(): Result {\n"
                "    val current = repository.snapshotAuthority()\n"
                "    val prepared = coreArtifact.prepare(request)\n"
                "    val committed = repository.commit(plan(current, prepared))\n"
                "    armDecisionCacheExpiry(prepared)\n"
                "    scheduler.schedule(ticket)\n"
                "    return result(committed)\n"
                "  }\n"
                "  private fun rejectTerminal(): Result {\n"
                "    return repository.commit(reject(snapshot()))\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidReservedStopPromoter.kt").write_text(
                "class AndroidReservedStopPromoter {\n"
                "  fun promote(): Result {\n"
                "    val current = repository.snapshotAuthority()\n"
                "    val transition = plan(current)\n"
                "    outboxScheduler.schedule(ticket)\n"
                "    return repository.commit(transition.transaction)\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidPlatformVpnPermissionResultSettlementWorker.kt").write_text(
                "class AndroidPlatformVpnPermissionResultSettlementWorker {\n"
                "  fun settle(claim: Claim, nowUnixMs: Long): Result {\n"
                "    val current = repository.snapshotAuthority()\n"
                "    val located = locate(current, claim)\n"
                "    val transition = plan(located, claim, nowUnixMs)\n"
                "    scheduler.schedule(ticket)\n"
                "    return repository.commit(transition.transaction)\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidPlatformPublishNotificationOutboxWorker.kt").write_text(
                "class AndroidPlatformPublishNotificationOutboxWorker {\n"
                "  fun execute(): Result {\n"
                "    val current = repository.snapshotAuthority()\n"
                "    val outcome = notification.publish(request)\n"
                "    val candidate = plan(current, outcome)\n"
                "    scheduler.schedule(ticket)\n"
                "    return repository.commit(candidate)\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidPlatformDurableOutboxReconciler.kt").write_text(
                "class AndroidPlatformDurableOutboxReconciler {\n"
                "  fun reconcileOnce(): Report {\n"
                "    val current = repository.snapshotAuthority()\n"
                "    val proof = observer.observe(request)\n"
                "    val transition = resolver.resolveUnknown(current, proof)\n"
                "    postCommitScheduler.schedule(ticket)\n"
                "    return repository.commit(transition.transaction)\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidPlatformDurableOutboxAuthoritativeAdapters.kt").write_text(
                "class AndroidPlatformPolicyOutboxAuthoritativeResolver {\n"
                "  fun resolveUnknown(): Transition {\n"
                "    val bytes = repository.readArtifact(descriptor.content)\n"
                "    return resolve(strictUtf8(bytes))\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidCoreRuntimeCommitStager.kt").write_text(
                "class AndroidCoreRuntimeCommitStager {\n"
                "  fun stage(): Result {\n"
                "    val current = repository.snapshotAuthority()\n"
                "    val transition = planTransition(current)\n"
                "    scheduleSafely(ticket)\n"
                "    return repository.commit(transition.transaction)\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidCoreRuntimeSnapshotReconcile.kt").write_text(
                "class AndroidCoreRuntimeLineageFailClosedStopper {\n"
                "  fun stage(): Ref {\n"
                "    val current = repository.snapshotAuthority()\n"
                "    val transition = planTransition(current)\n"
                "    outboxScheduler.schedule(ticket)\n"
                "    return repository.commit(transition.transaction)\n"
                "  }\n"
                "}\n"
                "class AndroidCoreRuntimeSnapshotStager {\n"
                "  fun settleStalePending() = repository.commit(completePending(snapshot()))\n"
                "  fun stage(): Result {\n"
                "    val current = repository.snapshotAuthority()\n"
                "    val transition = planStage(current)\n"
                "    scheduleSafely(ticket)\n"
                "    return repository.commit(transition.transaction)\n"
                "  }\n"
                "  fun promotePending() = repository.commit(promote(snapshot()))\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidPlatformNativeOutboxWorker.kt").write_text(
                "class AndroidPlatformNativeOutboxWorker {\n"
                "  fun execute(): Result {\n"
                "    val current = repository.snapshotAuthority()\n"
                "    val dispatchRequest = when (val request = prepared.request) {\n"
                "      is AndroidPlatformNativeEffectRequest.Start -> request.copy(appliedSourceReceipt = appliedSourceReceipt)\n"
                "      is AndroidPlatformNativeEffectRequest.Reload -> request.copy(appliedSourceReceipt = appliedSourceReceipt)\n"
                "      is AndroidPlatformNativeEffectRequest.Rollback -> request.copy(appliedSourceReceipt = appliedSourceReceipt)\n"
                "      is AndroidPlatformNativeEffectRequest.Stop,\n"
                "      is AndroidPlatformNativeEffectRequest.Cleanup -> request\n"
                "    }\n"
                "    val outcome = native.execute(dispatchRequest)\n"
                "    val transition = completeTransition(current, prepared, outcome)\n"
                "    scheduler.schedule(ticket)\n"
                "    return repository.commit(transition.transaction)\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )
            (source_root / "AndroidPlatformIdleNativeRuntimeRecovery.kt").write_text(
                "class AndroidPlatformIdleNativeRuntimeRecovery {\n"
                "  fun ensureObligation(): Result {\n"
                "    val runtime = proofStore.readRuntime()\n"
                "    val detachedFence = detached(runtime)\n"
                "    val current = repository.snapshotAuthority()\n"
                "    return repository.commit(plan(current, detachedFence))\n"
                "  }\n"
                "  private fun plan(current: Authority, detachedFence: Fence): Commit {\n"
                "    return AndroidPlatformStateAuthorityCommit(\n"
                "      authority = current,\n"
                "      nativeRuntimeDetachedFence = detachedFence,\n"
                "    )\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )

            violations = check_android_host_transition_actor_boundary(repository)

        self.assertGreaterEqual(len(violations), 14)
        self.assertTrue(any("share the commit monitor" in item.detail for item in violations))
        self.assertTrue(any("split Repository commit" in item.detail for item in violations))
        self.assertTrue(any("atomic admission path" in item.detail for item in violations))
        self.assertTrue(any("split wake validation" in item.detail for item in violations))
        self.assertTrue(any("pre-armed recovery attempt" in item.detail for item in violations))
        self.assertTrue(any("split Repository claim commit" in item.detail for item in violations))
        self.assertTrue(any("freeze external results" in item.detail for item in violations))
        self.assertTrue(any("split claim planning" in item.detail for item in violations))
        self.assertTrue(
            any(
                "Reload preparation must freeze external results" in item.detail
                for item in violations
            )
        )
        self.assertTrue(
            any(
                "Reload preparation must not restore split claim planning"
                in item.detail
                for item in violations
            )
        )
        self.assertTrue(
            any(
                "Reserved Stop promotion must not restore split snapshot planning"
                in item.detail
                for item in violations
            )
        )
        self.assertTrue(
            any(
                "VPN permission settlement must not restore split snapshot planning"
                in item.detail
                for item in violations
            )
        )
        self.assertTrue(
            any(
                "notification settlement must not restore direct Repository commit"
                in item.detail
                for item in violations
            )
        )
        self.assertTrue(
            any(
                "durable outbox reconciliation must not restore a direct Repository commit"
                in item.detail
                for item in violations
            )
        )
        self.assertTrue(
            any(
                "outbox artifact bytes must be frozen by the external preparation phase"
                in item.detail
                for item in violations
            )
        )
        self.assertTrue(
            any(
                "native outbox settlement must not restore a direct Repository commit"
                in item.detail
                for item in violations
            )
        )
        self.assertTrue(
            any(
                "Core runtime staging must not restore split Repository planning and commit"
                in item.detail
                for item in violations
            )
        )
        self.assertTrue(
            any(
                "Core runtime snapshot reconciliation must not restore a direct Repository commit"
                in item.detail
                for item in violations
            )
        )
        self.assertTrue(any("split Authority planning" in item.detail for item in violations))

    def test_host_authority_snapshot_boundary_accepts_op219_startup(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            sources = {
                "ui/flutter/lib/platform/android/android_control_v1_host_binding.dart": (
                    "const androidControlV1RequiredOperations = <common.Operation>[\n"
                    "  common.Operation.OPERATION_GET_HOST_SNAPSHOT,\n"
                    "];\n"
                    "const androidControlV1OptionalOperations = <common.Operation>[\n"
                    "  common.Operation.OPERATION_LIST_HOST_COMMANDS,\n"
                    "];\n"
                ),
                "ui/flutter/lib/bridge/host_control_coordinator.dart": (
                    "final class HostControlCoordinator {\n"
                    "  HostControlCoordinator({\n"
                    "    int maxAuthorityReadAttempts = 3,\n"
                    "  }) : _maxAuthorityReadAttempts = maxAuthorityReadAttempts;\n"
                    "  final int _maxAuthorityReadAttempts;\n"
                    "  Future<HostControlAuthority> _readAuthorityUnlocked() async {\n"
                    "    final snapshot = await _client.getHostSnapshot();\n"
                    "    final durable = snapshot.durable;\n"
                    "    var nextVersion = _nextAuthorityVersion(\n"
                    "      _observedHostVersion,\n"
                    "      durable.hostStateVersion,\n"
                    "    );\n"
                    "    final nextCursor = _nextObservedCursor(\n"
                    "      _highestObservedCursor,\n"
                    "      snapshot.tunnel.lifecycle.sessionCursor,\n"
                    "    );\n"
                    "    final nextPreferences = _nextObservedPreferences(\n"
                    "      _observedPreferences,\n"
                    "      durable.preferences,\n"
                    "    );\n"
                    "    for (final command in durable.nonterminalPublicCommands) {\n"
                    "      nextVersion = _nextCommandVersion(\n"
                    "        nextVersion,\n"
                    "        command.hostStateVersion,\n"
                    "      );\n"
                    "    }\n"
                    "    final authority = HostControlAuthority(snapshot);\n"
                    "    _observedHostVersion = nextVersion;\n"
                    "    _highestObservedCursor = nextCursor;\n"
                    "    _observedPreferences = nextPreferences;\n"
                    "    _latest = authority;\n"
                    "    return authority;\n"
                    "  }\n"
                    "  void _observeMutationProjection(\n"
                    "    HostCommandReceiptView command, {\n"
                    "    HostTunnelSnapshotView? tunnel,\n"
                    "    UiPreferencesView? preferences,\n"
                    "  }) {\n"
                    "    _requireSpecifiedState(command);\n"
                    "    if (tunnel != null &&\n"
                    "        tunnel.lifecycle.hostStateVersion != command.hostStateVersion) {\n"
                    "      throw StateError('split');\n"
                    "    }\n"
                    "    final nextVersion = _nextAuthorityVersion(\n"
                    "      _observedHostVersion,\n"
                    "      command.hostStateVersion,\n"
                    "    );\n"
                    "    final nextCursor = _nextObservedCursor(\n"
                    "      _highestObservedCursor,\n"
                    "      tunnel?.lifecycle.sessionCursor,\n"
                    "    );\n"
                    "    final nextPreferences = preferences == null\n"
                    "        ? _observedPreferences\n"
                    "        : _nextObservedPreferences(_observedPreferences, preferences);\n"
                    "    _observedHostVersion = nextVersion;\n"
                    "    _highestObservedCursor = nextCursor;\n"
                    "    _observedPreferences = nextPreferences;\n"
                    "  }\n"
                    "  Future<HostControlAuthority> _readAuthorityForCommand(\n"
                    "    NetPilotMutationHandle handle, {\n"
                    "    required String context,\n"
                    "    required HostCommandReceiptView receipt,\n"
                    "  }) async {\n"
                    "    _requireReceiptForHandle(receipt, handle);\n"
                    "    final deadline = _nowMs() + _commandDeadline.inMilliseconds;\n"
                    "    Object? lastTransientFailure;\n"
                    "    for (var attempt = 0;\n"
                    "        attempt < _maxAuthorityReadAttempts;\n"
                    "        attempt += 1) {\n"
                    "      if (attempt > 0) {\n"
                    "        final remaining = deadline - _nowMs();\n"
                    "        if (remaining <= 0) break;\n"
                    "        await _delay(_pollBackoff.first);\n"
                    "      }\n"
                    "      try {\n"
                    "        final authority = await _readAuthorityUnlocked();\n"
                    "        if (authority.hostStateVersion.covers(receipt.hostStateVersion)) {\n"
                    "          return authority;\n"
                    "        }\n"
                    "      } on FormatException catch (error) {\n"
                    "        lastTransientFailure = error;\n"
                    "      } on NetPilotControlV1Exception catch (error) {\n"
                    "        if (!error.retryable) {\n"
                    "          rethrow;\n"
                    "        }\n"
                    "        lastTransientFailure = error;\n"
                    "      }\n"
                    "    }\n"
                    "    throw HostControlCommandTimeoutException(\n"
                    "      handle: handle,\n"
                    "      receipt: receipt,\n"
                    "      message: '$context: $lastTransientFailure',\n"
                    "    );\n"
                    "  }\n"
                    "  Future<Object> reconcilePayloadDependentCommand(\n"
                    "    Object initial,\n"
                    "  ) {\n"
                    "    return _serialize(() async {\n"
                    "      _payloadDependentCommandOperations;\n"
                    "      final terminal = await _awaitTerminal(\n"
                    "        initial.handle,\n"
                    "        requireCommitted: false,\n"
                    "        allowUnknownNonterminal: true,\n"
                    "      );\n"
                    "      final after = await _readAuthorityForCommand(\n"
                    "        initial.handle,\n"
                    "        context: 'recovery',\n"
                    "        receipt: terminal,\n"
                    "      );\n"
                    "      after.nonterminalPublicCommands.any((item) => false);\n"
                    "      return terminal;\n"
                    "    });\n"
                    "  }\n"
                    "}\n"
                ),
                "ui/flutter/lib/bridge/netpilot_bridge.dart": (
                    "class NetPilotBridge {\n"
                    "  NetPilotBridge(this._hostControl);\n"
                    "  final HostControlCoordinator _hostControl;\n"
                    "  Future<HostControlAuthority> readAuthority() =>\n"
                    "      _hostControl.readAuthority();\n"
                    "  Future<void> _recoverHostCommandsUntilStable() async {\n"
                    "    var authority = await _hostControl.readAuthority();\n"
                    "    final payload = _recoverHostCommands(authority.nonterminalPublicCommands);\n"
                    "    if (_maxPayloadCommandRecoveryObservations > 0) {\n"
                    "      final reconciled = await _hostControl.reconcilePayloadDependentCommand(payload);\n"
                    "      authority = reconciled.after;\n"
                    "    }\n"
                    "  }\n"
                    "}\n"
                ),
            }
            for relative, source in sources.items():
                path = repository / relative
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(source, encoding="utf-8")

            violations = check_host_authority_snapshot_boundary(repository)

        self.assertEqual(violations, [])

    def test_host_authority_snapshot_boundary_rejects_unbounded_command_read(
        self,
    ) -> None:
        source = (
            "final class HostControlCoordinator {\n"
            "  HostControlCoordinator({\n"
            "    int maxAuthorityReadAttempts = 3,\n"
            "  }) : _maxAuthorityReadAttempts = maxAuthorityReadAttempts;\n"
            "  final int _maxAuthorityReadAttempts;\n"
            "  Future<HostControlAuthority> _readAuthorityUnlocked() async {\n"
            "    final snapshot = await _client.getHostSnapshot();\n"
            "    return HostControlAuthority(snapshot);\n"
            "  }\n"
            "  Future<HostControlAuthority> _readAuthorityForCommand(\n"
            "    NetPilotMutationHandle handle, {\n"
            "    required String context,\n"
            "    required HostCommandReceiptView receipt,\n"
            "  }) async {\n"
            "    _requireReceiptForHandle(receipt, handle);\n"
            "    final deadline = _nowMs() + _commandDeadline.inMilliseconds;\n"
            "    Object? lastTransientFailure;\n"
            "    for (var attempt = 0; attempt < _maxAuthorityReadAttempts; attempt += 1) {\n"
            "      if (attempt > 0) {\n"
            "        final remaining = deadline - _nowMs();\n"
            "        if (remaining <= 0) break;\n"
            "        await _delay(_pollBackoff.first);\n"
            "      }\n"
            "      try {\n"
            "        final authority = await _readAuthorityUnlocked();\n"
            "        if (authority.hostStateVersion.covers(receipt.hostStateVersion)) {\n"
            "          return authority;\n"
            "        }\n"
            "      } on FormatException catch (error) {\n"
            "        lastTransientFailure = error;\n"
            "      } on NetPilotControlV1Exception catch (error) {\n"
            "        if (!error.retryable) { rethrow; }\n"
            "        lastTransientFailure = error;\n"
            "      }\n"
            "    }\n"
            "    throw HostControlCommandTimeoutException(\n"
            "      handle: handle,\n"
            "      receipt: receipt,\n"
            "      message: '$context: $lastTransientFailure',\n"
            "    );\n"
            "  }\n"
            "}\n"
        )
        mutations = {
            "ignored constructor setting": (
                "_maxAuthorityReadAttempts = maxAuthorityReadAttempts",
                "_maxAuthorityReadAttempts = 1",
            ),
            "nullable receipt": (
                "required HostCommandReceiptView receipt",
                "HostCommandReceiptView? receipt",
            ),
            "missing handle validation": (
                "_requireReceiptForHandle(receipt, handle);",
                "",
            ),
            "ignored attempt bound": (
                "attempt < _maxAuthorityReadAttempts",
                "attempt < 1",
            ),
            "missing backoff": (
                "await _delay(_pollBackoff.first);",
                "",
            ),
            "missing receipt coverage": (
                "authority.hostStateVersion.covers(receipt.hostStateVersion)",
                "true",
            ),
            "swallowed terminal failure": (
                "if (!error.retryable) { rethrow; }",
                "if (!error.retryable) { lastTransientFailure = error; }",
            ),
            "missing timeout receipt": (
                "receipt: receipt,",
                "receipt: null,",
            ),
        }

        for name, (before, after) in mutations.items():
            with self.subTest(name=name):
                with tempfile.TemporaryDirectory() as directory:
                    repository = Path(directory)
                    coordinator = repository / (
                        "ui/flutter/lib/bridge/host_control_coordinator.dart"
                    )
                    coordinator.parent.mkdir(parents=True, exist_ok=True)
                    coordinator.write_text(
                        source.replace(before, after),
                        encoding="utf-8",
                    )

                    violations = check_host_authority_snapshot_boundary(
                        repository,
                    )

                self.assertTrue(
                    any(
                        "covering Host authority" in item.detail
                        for item in violations
                    ),
                    [item.detail for item in violations],
                )

    def test_host_observation_publication_mutations_are_rejected(self) -> None:
        source_repository = Path(__file__).resolve().parents[2]
        relative = "ui/flutter/lib/bridge/host_control_coordinator.dart"
        mutations = (
            (
                "    final authority = HostControlAuthority(\n",
                "    _observedHostVersion = nextVersion;\n"
                "    final authority = HostControlAuthority(\n",
                "complete OP219 observation",
            ),
            (
                "    final authority = HostControlAuthority(\n",
                "    _highestObservedCursor = nextCursor;\n"
                "    final authority = HostControlAuthority(\n",
                "complete OP219 observation",
            ),
            (
                "    final authority = HostControlAuthority(\n",
                "    _observedPreferences = nextPreferences;\n"
                "    final authority = HostControlAuthority(\n",
                "complete OP219 observation",
            ),
            (
                "    final nextPreferences = preferences == null\n",
                "    _observedHostVersion = nextVersion;\n"
                "    final nextPreferences = preferences == null\n",
                "must validate completely",
            ),
            (
                "    final nextPreferences = preferences == null\n",
                "    _highestObservedCursor = nextCursor;\n"
                "    final nextPreferences = preferences == null\n",
                "must validate completely",
            ),
        )

        for old, new, expected_detail in mutations:
            with self.subTest(marker=new.splitlines()[0]):
                with tempfile.TemporaryDirectory() as directory:
                    repository = Path(directory)
                    target = repository / relative
                    target.parent.mkdir(parents=True, exist_ok=True)
                    source = (source_repository / relative).read_text(
                        encoding="utf-8"
                    )
                    self.assertIn(old, source)
                    target.write_text(
                        source.replace(old, new, 1),
                        encoding="utf-8",
                    )

                    violations = check_host_authority_snapshot_boundary(
                        repository
                    )

                self.assertTrue(
                    any(expected_detail in item.detail for item in violations),
                    [item.detail for item in violations],
                )

    def test_host_authority_snapshot_boundary_rejects_op217_startup_recovery(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            sources = {
                "ui/flutter/lib/platform/android/android_control_v1_host_binding.dart": (
                    "const androidControlV1RequiredOperations = <common.Operation>[\n"
                    "  common.Operation.OPERATION_LIST_HOST_COMMANDS,\n"
                    "];\n"
                    "const androidControlV1OptionalOperations = <common.Operation>[];\n"
                ),
                "ui/flutter/lib/bridge/host_control_coordinator.dart": (
                    "final class HostControlCoordinator {\n"
                    "  Future<HostControlAuthority> _readAuthorityUnlocked() async {\n"
                    "    final before = await _client.getTunnelStatus();\n"
                    "    final preferences = await _client.loadUiPreferences();\n"
                    "    final after = await _client.getTunnelStatus();\n"
                    "    return HostControlAuthority(before, preferences, after);\n"
                    "  }\n"
                    "}\n"
                ),
                "ui/flutter/lib/bridge/netpilot_bridge.dart": (
                    "import 'host_command_recovery_coordinator.dart';\n"
                    "class NetPilotBridge {\n"
                    "  late final HostCommandRecoveryCoordinator _hostCommandRecovery;\n"
                    "  Future<void>? _hostCommandRecoveryBarrier;\n"
                    "  Future<void> recover() async {\n"
                    "    await _client.listHostCommands();\n"
                    "  }\n"
                    "}\n"
                ),
            }
            for relative, source in sources.items():
                path = repository / relative
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(source, encoding="utf-8")

            violations = check_host_authority_snapshot_boundary(repository)

        details = [violation.detail for violation in violations]
        self.assertTrue(any("required operations" in detail and "OP219" in detail for detail in details))
        self.assertTrue(any("OP217" in detail and "startup-required" in detail for detail in details))
        self.assertTrue(any("OP217" in detail and "optional" in detail for detail in details))
        self.assertTrue(any("getHostSnapshot" in detail for detail in details))
        self.assertTrue(any("OP214 -> OP203 -> OP214" in detail for detail in details))
        self.assertTrue(any("HostCommandRecoveryCoordinator" in detail for detail in details))
        self.assertTrue(any("_hostCommandRecoveryBarrier" in detail for detail in details))
        self.assertTrue(any("listHostCommands" in detail for detail in details))

    def test_host_authority_snapshot_boundary_rejects_payload_replay(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            coordinator = repository / (
                "ui/flutter/lib/bridge/host_control_coordinator.dart"
            )
            coordinator.parent.mkdir(parents=True, exist_ok=True)
            coordinator.write_text(
                "final class HostControlCoordinator {\n"
                "  Future<HostControlAuthority> _readAuthorityUnlocked() async {\n"
                "    final snapshot = await _client.getHostSnapshot();\n"
                "    return HostControlAuthority(snapshot);\n"
                "  }\n"
                "  Future<Object> reconcilePayloadDependentCommand(\n"
                "    Object initial,\n"
                "  ) {\n"
                "    return _serialize(() async {\n"
                "      _payloadDependentCommandOperations;\n"
                "      await _client.applyTunnelPreferences(true);\n"
                "      final terminal = await _awaitTerminal(\n"
                "        initial.handle,\n"
                "        requireCommitted: false,\n"
                "        allowUnknownNonterminal: true,\n"
                "      );\n"
                "      final after = await _readAuthorityForCommand(\n"
                "        initial.handle,\n"
                "        context: 'recovery',\n"
                "      );\n"
                "      after.nonterminalPublicCommands.any((item) => false);\n"
                "      return terminal;\n"
                "    });\n"
                "  }\n"
                "}\n",
                encoding="utf-8",
            )

            violations = check_host_authority_snapshot_boundary(repository)

        self.assertTrue(
            any(
                "payload-dependent Host recovery must not replay a mutation RPC"
                in item.detail
                and "applyTunnelPreferences" in item.detail
                for item in violations
            )
        )

    def test_tunnel_status_cannot_absorb_platform_diagnostics(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            sources = {
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidControlV1ReadProviders.kt": (
                    "internal fun interface AndroidTunnelStatusProvider {\n"
                    "  fun tunnelStatus(): Map<String, Any?>\n"
                    "}\n"
                    "internal fun interface AndroidHostDiagnosticsProvider {\n"
                    "  fun hostDiagnostics(): Map<String, Any?>\n"
                    "}\n"
                    "private const val DURABLE_STATUS_FIELDS = 1\n"
                    "fun tunnelStatus(source: Map<String, Any?>) = source\n"
                ),
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidVpnProcessController.kt": (
                    "fun volatileStatusMap(): Map<String, Any?> = emptyMap()\n"
                ),
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidTunnelStatusModels.kt": (
                    "internal object AndroidTunnelStatusProjector {\n"
                    "  fun project(source: Snapshot) = lifecycle(\n"
                    "    source.durable, source.runtime.nativeOwnerConfirmed,\n"
                    "  )\n"
                    "  private fun lifecycle(durable: Durable, nativeOwnerConfirmed: Boolean?) = durable\n"
                    "}\n"
                ),
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidHostDiagnosticsProjector.kt": (
                    "internal object AndroidHostDiagnosticsProjector {\n"
                    "  fun project(values: Map<String, Any?>) = values[\"android_sdk\"]\n"
                    "}\n"
                ),
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidActivityDiagnostics.kt": (
                    "fun flutterInfo() = emptyMap<String, Any?>()\n"
                    "fun runtimeInfo() = emptyMap<String, Any?>()\n"
                    "fun enrich() = emptyMap<String, Any?>()\n"
                ),
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidControlV1HostMutationResponseMapper.kt": (
                    "internal object AndroidControlV1HostMutationResponseMapper\n"
                ),
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidControlV1Dispatcher.kt": (
                    "internal class AndroidControlV1Dispatcher\n"
                ),
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidMainActivityComposition.kt": (
                    "internal class AndroidMainActivityComposition\n"
                ),
                "ui/flutter/lib/bridge/models/tunnel_models.dart": (
                    "class TunnelStatusView {\n"
                    "  final int androidSdk;\n"
                    "  final Map<String, Object?> dynamicDiagnostics;\n"
                    "}\n"
                ),
                "ui/flutter/lib/platform/android/android_control_v1_host_binding.dart": (
                    "const requiredOperations = <Object>[];\n"
                ),
                "ui/flutter/lib/bridge/control_v1_adapters.dart": (
                    "final sdk = diagnostics.integerValue('android_sdk');\n"
                ),
                "contracts/netpilot/v1/read_models.proto": (
                    "message TunnelStatusResponse {\n"
                    "  repeated AndroidProcessExit android_process_exits = 22;\n"
                    "}\n"
                    "message HostDiagnosticsSnapshot {\n"
                    "  AndroidHostDiagnostics android = 1;\n"
                    "}\n"
                ),
            }
            for relative, source in sources.items():
                path = repository / relative
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(source, encoding="utf-8")

            violations = check_tunnel_status_diagnostics_boundary(repository)

            details = [item.detail for item in violations]
            self.assertTrue(any("typed snapshot, not Map" in item for item in details))
            self.assertTrue(any("volatileStatusMap" in item for item in details))
            self.assertTrue(any("volatile native-owner evidence" in item for item in details))
            self.assertTrue(any("projector must consume typed snapshots" in item for item in details))
            self.assertTrue(any("dynamic flutterInfo API" in item for item in details))
            self.assertTrue(any("single AndroidTunnelStatusProjector" in item for item in details))
            self.assertTrue(any("share the OP214" in item for item in details))
            self.assertTrue(any("OP218 Host diagnostics dispatch" in item for item in details))
            self.assertTrue(any("Activity-owned typed OP218" in item for item in details))
            self.assertTrue(any("required host capabilities" in item for item in details))
            self.assertTrue(any("dynamicDiagnostics" in item for item in details))
            self.assertTrue(any("top-level Android fields" in item for item in details))
            self.assertTrue(any("string key" in item for item in details))
            self.assertTrue(any("must not reference Android" in item for item in details))
            self.assertTrue(any("exactly lifecycle and runtime" in item for item in details))
            self.assertTrue(any("typed platform oneof" in item for item in details))

    def test_runtime_monitor_and_legacy_overlay_cannot_restore_dynamic_status(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            sources = {
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidVpnProcessController.kt": (
                    "internal data class AndroidVpnProcessRuntimeStatus(\n"
                    "  val runtimeMonitor: Map<String, Any?>,\n"
                    ")\n"
                ),
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidRuntimeMonitorCoordinator.kt": (
                    "internal interface AndroidRuntimeMonitorHandle {\n"
                    "  fun statusSnapshot(): Map<String, Any?> = emptyMap()\n"
                    "}\n"
                ),
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/RuntimeConnectionMonitor.kt": (
                    "internal class RuntimeConnectionMonitor {\n"
                    "  fun statusSnapshot(): Map<String, Any?> = mapOf(\n"
                    "    \"runtime_monitor_connection_state\" to \"connected\",\n"
                    "  )\n"
                    "}\n"
                ),
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidVpnStatusSnapshotBuilder.kt": (
                    "internal object AndroidVpnStatusSnapshotBuilder {\n"
                    "  fun build(runtimeMonitorStatus: Map<String, Any?>) =\n"
                    "    runtimeMonitorStatus[\"runtime_monitor_connection_state\"]\n"
                    "}\n"
                ),
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidTunnelSessionStatusProjection.kt": (
                    "fun androidTunnelSessionStatusOverlay() = emptyMap<String, Any?>()\n"
                ),
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidCoreStateVersion.kt": (
                    "class AndroidCoreStateVersion {\n"
                    "  fun toStatusMap(): Map<String, Any?> = emptyMap()\n"
                    "  fun toJSONObject() = Unit\n"
                    "  fun fromJSONObject() = Unit\n"
                    "  fun fromJSONObjectOrZero() = Unit\n"
                    "  fun fromStatusValue() = Unit\n"
                    "}\n"
                ),
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidTunnelSession.kt": (
                    "class AndroidCorruptTunnelSnapshot {\n"
                    "  fun toStatusMap(): Map<String, Any?> = emptyMap()\n"
                    "}\n"
                ),
            }
            for relative, source in sources.items():
                path = repository / relative
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(source, encoding="utf-8")

            violations = check_tunnel_status_diagnostics_boundary(repository)

        details = [item.detail for item in violations]
        self.assertTrue(any("process status" in item and "not Map" in item for item in details))
        self.assertTrue(any("handles must expose" in item and "not Map" in item for item in details))
        self.assertTrue(any("without string-key projection" in item for item in details))
        self.assertTrue(any("builder must consume" in item for item in details))
        self.assertTrue(any("flat TunnelStatus projection" in item for item in details))
        self.assertEqual(
            sum("flat status-map adapters" in item for item in details),
            2,
        )
        self.assertEqual(
            sum("Core state identity must not restore" in item for item in details),
            4,
        )

    def test_typed_android_diagnostics_cannot_restore_test_only_map_apis(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            sources = {
                "AndroidRuntimeDiagnosticsCollector.kt": (
                    "class AndroidRuntimeDiagnosticsCollector { fun info() = emptyMap<String, Any?>() }"
                ),
                "AndroidInputDiagnostics.kt": (
                    "class AndroidInputDiagnostics { fun info() = emptyMap<String, Any?>() }"
                ),
                "AndroidMainThreadWatchdog.kt": (
                    "class AndroidMainThreadWatchdog { fun info() = emptyMap<String, Any?>() }"
                ),
                "FlutterHeartbeatDiagnostics.kt": (
                    "class FlutterHeartbeatDiagnostics { fun info() = emptyMap<String, Any?>() }"
                ),
                "AndroidTunnelNativeWorker.kt": (
                    "data class AndroidTunnelNativeWorkerState(val active: Boolean) { "
                    "fun statusMap() = emptyMap<String, Any?>() }"
                ),
                "AndroidTunnelTransitionActor.kt": (
                    "data class AndroidTunnelTransitionOwnerSnapshot(val active: Boolean) { "
                    "fun statusMap() = emptyMap<String, Any?>() }"
                ),
                "AndroidPlatformDurableRecoveryDeadlineTakeoverOwner.kt": (
                    "data class AndroidPlatformDurableRecoveryDeadlineTakeoverOwnerSnapshot("
                    "val active: Boolean) { fun statusMap() = emptyMap<String, Any?>() }"
                ),
                "AndroidControlV1UsageTracker.kt": (
                    "object AndroidControlV1UsageTracker { "
                    "fun statusMap() = emptyMap<String, Any?>() }"
                ),
            }
            root = repository / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android"
            )
            for file_name, source in sources.items():
                path = root / file_name
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(source, encoding="utf-8")

            violations = check_tunnel_status_diagnostics_boundary(repository)

        details = [item.detail for item in violations]
        self.assertEqual(
            8,
            sum("typed Android diagnostics must not restore" in item for item in details),
        )
        for type_name in (
            "AndroidRuntimeDiagnosticsCollector",
            "AndroidInputDiagnostics",
            "AndroidMainThreadWatchdog",
            "FlutterHeartbeatDiagnostics",
            "AndroidTunnelNativeWorkerState",
            "AndroidTunnelTransitionOwnerSnapshot",
            "AndroidPlatformDurableRecoveryDeadlineTakeoverOwnerSnapshot",
            "AndroidControlV1UsageTracker",
        ):
            self.assertTrue(any(type_name in item for item in details))

    def test_diagnostic_export_composition_requires_exact_profile_binding(
        self,
    ) -> None:
        good_source = """
enum DiagnosticFlutterProfileBindingV1 {
  noProfile,
  exactHostProfile,
  hostProfileWithoutSelection,
}
enum DiagnosticFlutterPathProbeBindingV1 {
  notPresent,
  exactRuntimeOwner,
}
Future<void> buildDiagnosticExportBundle() async {
  final tunnelStatusBefore = await loadTunnelStatus();
  final flutterContext = _diagnosticFlutterContextCapture(
    selectedProfileId: profile?.id,
    hostProfileId: tunnelStatusBefore.lifecycle.profileId,
  );
  hostDiagnostics = await loadHostDiagnostics();
  if (!flutterContext.complete) {
    degradedReasons.add('flutter_profile_context_unavailable');
  }
  if (!runtimeEvidenceProvenanceMatchesOwner(result.provenance, owner)) {
    degradedReasons.add('flutter_path_probe_context_unavailable');
  }
  final pathProbeBinding =
      DiagnosticFlutterPathProbeBindingV1.exactRuntimeOwner;
}
DiagnosticFlutterContextCaptureV1 _diagnosticFlutterContextCapture({
  required String? selectedProfileId,
  required String? hostProfileId,
}) {
  final selected = selectedProfileId;
  final host = hostProfileId;
  if (selected != host) {
    throw const DiagnosticExportSnapshotException(
      'cached Flutter profile does not match durable Host profile',
    );
  }
  if (selected == null) {
    return const DiagnosticFlutterContextCaptureV1(
      profileBinding:
          DiagnosticFlutterProfileBindingV1.hostProfileWithoutSelection,
    );
  }
  return const DiagnosticFlutterContextCaptureV1(
    profileBinding: DiagnosticFlutterProfileBindingV1.exactHostProfile,
  );
}
bool get globalAtomic => false;
final lines = [
  'diagnostics_flutter_profile_binding=exact_host_profile',
  'diagnostics_flutter_path_probe_binding=exact_runtime_owner',
  'diagnostics_flutter_path_probe_included=true',
  'diagnostics_flutter_context_complete=true',
];
"""

        def check_source(source: str, home_source: str | None = None) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                path = (
                    repository
                    / "ui/flutter/lib/diagnostics/diagnostic_export.dart"
                )
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(source, encoding="utf-8")
                if home_source is not None:
                    home = repository / (
                        "ui/flutter/lib/home/home_controller_runtime_actions.dart"
                    )
                    home.parent.mkdir(parents=True, exist_ok=True)
                    home.write_text(home_source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_diagnostic_export_composition_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_source(good_source), [])
        good_home = """
currentPathProbeResult: () => pathProbeResultSnapshot,
pathProbeResult: capture.pathProbeResultSnapshot,
"""
        self.assertEqual(check_source(good_source, good_home), [])

        without_completeness = good_source.replace(
            "if (!flutterContext.complete) {",
            "if (degradedReasons.isNotEmpty) {",
        )
        details = check_source(without_completeness)
        self.assertTrue(
            any("profile-composition invariant is missing" in item for item in details)
        )

        after_op218 = good_source.replace(
            "  final flutterContext = _diagnosticFlutterContextCapture(\n"
            "    selectedProfileId: profile?.id,\n"
            "    hostProfileId: tunnelStatusBefore.lifecycle.profileId,\n"
            "  );\n"
            "  hostDiagnostics = await loadHostDiagnostics();",
            "  hostDiagnostics = await loadHostDiagnostics();\n"
            "  final flutterContext = _diagnosticFlutterContextCapture(\n"
            "    selectedProfileId: profile?.id,\n"
            "    hostProfileId: tunnelStatusBefore.lifecycle.profileId,\n"
            "  );",
        )
        details = check_source(after_op218)
        self.assertTrue(
            any("before OP218/Core reads" in item for item in details)
        )

        without_mismatch_fence = good_source.replace(
            "if (selected != host) {",
            "if (selected == host) {",
        )
        details = check_source(without_mismatch_fence)
        self.assertTrue(
            any("type exact, missing, and mismatched" in item for item in details)
        )

        raw_cached_probe = good_home.replace(
            "pathProbeResult: capture.pathProbeResultSnapshot,",
            "pathProbeResult: pathProbeResultSnapshot,",
        )
        details = check_source(good_source, raw_cached_probe)
        self.assertTrue(
            any("consume only the exact-owner path probe" in item for item in details)
        )

    def test_diagnostic_export_result_revalidates_exact_operation_owner(
        self,
    ) -> None:
        action_relative = "ui/flutter/lib/diagnostics/diagnostic_export_action_coordinator.dart"
        sources = {
            # Copy the actual independent-token/continuation owner, not a weaker mock.
            action_relative: (Path(__file__).resolve().parents[2] / action_relative).read_text(encoding="utf-8"),
            "ui/flutter/lib/home/home_controller_runtime_actions.dart": """
Future<void> exportDiagnostics() {
  return _diagnosticExportAction.export(
    currentOperation: () => _operation,
    applyResult: (update) => _commit(() {
      _operation = update.uiUpdate.operation;
    }),
    applyFinished: (update) => _commit(() {
      _operation = update.operation;
    }),
  );
}
""",
            "ui/flutter/lib/home/home_controller.dart": """
late final DiagnosticExportActionCoordinator _diagnosticExportAction;
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_diagnostic_export_result_owner_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/diagnostics/"
                "diagnostic_export_action_coordinator.dart",
                "final operationOwner = startUpdate.operation;",
                "final operationOwner = currentOperation();",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "diagnostic_export_action_coordinator.dart",
                "      startAttempted = true;\n"
                "      applyStart(startUpdate);",
                "      applyStart(startUpdate);\n"
                "      startAttempted = true;",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "diagnostic_export_action_coordinator.dart",
                "if (startAttempted && identical(_activeExport, exportOwner))",
                "if (identical(_activeExport, exportOwner))",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "diagnostic_export_action_coordinator.dart",
                "current: operationOwner,",
                "current: currentOperation(),",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "diagnostic_export_action_coordinator.dart",
                "identical(currentOperation(), operationOwner)",
                "currentOperation() == operationOwner",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "diagnostic_export_action_coordinator.dart",
                "      if (!canContinue() || result.isCancelled) {\n"
                "        return;\n"
                "      }\n"
                "      applyResult(result);",
                "      applyResult(result);\n"
                "      if (!canContinue() || result.isCancelled) {\n"
                "        return;\n"
                "      }",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "diagnostic_export_action_coordinator.dart",
                "      applyResult(result);\n"
                "      if (result.shouldDismissNotice &&",
                "      scheduleNoticeDismiss();\n"
                "      applyResult(result);\n"
                "      if (result.shouldDismissNotice &&",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "diagnostic_export_action_coordinator.dart",
                "diagnosticExportFinishedUpdate(currentOperation())",
                "diagnosticExportFinishedUpdate(operationOwner)",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "diagnostic_export_action_coordinator.dart",
                "            try {\n"
                "              // An unrelated UI operation may replace the export message\n"
                "              // while this export still owns the busy lease. Preserve that\n"
                "              // operation, but never settle a newer export's lease.\n"
                "              applyFinished(\n"
                "                diagnosticExportFinishedUpdate(currentOperation()),\n"
                "              );\n"
                "            } finally {\n"
                "              if (identical(_activeExport, exportOwner)) {\n"
                "                notifyExportEnd();\n"
                "              }\n"
                "            }",
                "            applyFinished(diagnosticExportFinishedUpdate(currentOperation()));\n"
                "            if (identical(_activeExport, exportOwner)) { notifyExportEnd(); }",
            ),
            (
                action_relative,
                "_activeExport = exportOwner;",
                "_activeExport = Object();",
            ),
            (
                action_relative,
                "identical(_activeExport, exportOwner) &&\n        isActive()",
                "isActive()",
            ),
            (
                action_relative,
                "canContinue: canContinue,",
                "canContinue: () => true,",
            ),
            (
                action_relative,
                "if (!canContinue() || result.isCancelled)",
                "if (!canContinue())",
            ),
            (
                action_relative,
                "identical(currentOperation(), result.uiUpdate.operation)",
                "identical(currentOperation(), operationOwner)",
            ),
            (
                action_relative,
                "if (startAttempted && identical(_activeExport, exportOwner))",
                "if (startAttempted && isActive())",
            ),
            (
                action_relative,
                "              if (identical(_activeExport, exportOwner)) {\n"
                "                notifyExportEnd();\n"
                "              }",
                "              notifyExportEnd();",
            ),
            (
                action_relative,
                "          if (identical(_activeExport, exportOwner)) {\n"
                "            _activeExport = null;\n"
                "          }",
                "          _activeExport = null;",
            ),
            (
                action_relative,
                "              applyFinished(",
                "              _activeExport = null;\n              applyFinished(",
            ),
            (
                action_relative,
                "identical(currentOperation(), operationOwner);",
                "true; // identical(currentOperation(), operationOwner);",
            ),
            (
                "ui/flutter/lib/home/home_controller_runtime_actions.dart",
                "currentOperation: () => _operation,",
                "currentOperation: () => operationSnapshot,",
            ),
            (
                "ui/flutter/lib/home/home_controller_runtime_actions.dart",
                "_operation = update.uiUpdate.operation;",
                "_operation = operationSnapshot;",
            ),
            (
                "ui/flutter/lib/home/home_controller_runtime_actions.dart",
                "_operation = update.operation;",
                "_operation = operationSnapshot;",
            ),
            (
                "ui/flutter/lib/home/home_controller.dart",
                "late final DiagnosticExportActionCoordinator "
                "_diagnosticExportAction;",
                "late final Object _diagnosticExportAction;",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                self.assertIn(marker, mutated[relative])
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any(
                        "diagnostic export" in item.lower()
                        or "Home" in item
                        for item in details
                    ),
                    details,
                )

    def test_runtime_refresh_failure_revalidates_exact_operation_owner(
        self,
    ) -> None:
        sources = {
            "ui/flutter/lib/diagnostics/"
            "runtime_refresh_action_coordinator.dart": """
class RuntimeRefreshActionCoordinator {
  Future<void> _run({
    required currentOperation,
    required applyOperation,
  }) async {
    var startNotificationCompleted = !notifyStart;
    try {
      if (!isActive()) return;
      if (notifyStart) {
        notifyUi();
        startNotificationCompleted = true;
      }
      final requestOperationOwner = currentOperation();
      final requestEvidenceOwner = _currentEvidenceOwner();
      final baseRuntimeStateVersion =
          currentWorkspace().runtimeConfig?.stateVersion;
      late final RuntimeConfigView config;
      try {
        final timeout = full
            ? _fullRefreshTimeout
            : _previewRefreshTimeout;
        final load = full
            ? _loadFullRuntimeConfig(
                profileId: profile.id,
                owner: requestEvidenceOwner,
              )
            : _loadRuntimeConfig(profile.id, preview: true);
        config = await load.timeout(
          timeout,
          onTimeout: () => throw TimeoutException(
            'bounded runtime refresh timeout',
            timeout,
          ),
        );
      } catch (error) {
        if (!_refresh.shouldApplyResult(full: full) ||
            !isActive() ||
            !identical(currentOperation(), requestOperationOwner) ||
            !shouldApplyRuntimeRefreshFailure(
              currentProfileId: currentProfile()?.id,
            )) {
          return;
        }
        final update = runtimeRefreshFailureUpdate(
          current: requestOperationOwner,
          error: error,
          force: force,
        );
        if (update.applyOperation) {
          applyOperation(update.operation);
        }
        return;
      }
      applyWorkspace(config);
    } finally {
      final update = _refresh.finish(force: force);
      if (update.notifyUi &&
          isActive() &&
          (!notifyStart || startNotificationCompleted)) {
        notifyUi();
      }
    }
  }
}
""",
            "ui/flutter/lib/home/home_controller_runtime_actions.dart": """
void _wireRuntimeCoordinators() {
  _runtimeRefreshAction = RuntimeRefreshActionCoordinator(
    refresh: _runtimeRefresh,
  );
}
Future<void> refreshRuntimeData({bool reportFailure = true}) {
  return _runtimeRefreshAction.refresh(
    currentOperation: () => _operation,
    applyOperation: (operation) {
      if (reportFailure) _commit(() => _operation = operation);
    },
  );
}
""",
            "ui/flutter/lib/home/home_controller.dart": """
late final RuntimeRefreshActionCoordinator _runtimeRefreshAction;
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_runtime_refresh_failure_owner_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/diagnostics/"
                "runtime_refresh_action_coordinator.dart",
                "    try {\n"
                "      if (!isActive()) return;",
                "    final requestOperationOwner = currentOperation();\n"
                "    try {\n"
                "      if (!isActive()) return;",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "runtime_refresh_action_coordinator.dart",
                "var startNotificationCompleted = !notifyStart;",
                "var startNotificationCompleted = true;",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "runtime_refresh_action_coordinator.dart",
                "final requestEvidenceOwner = _currentEvidenceOwner();",
                "final requestEvidenceOwner = staleEvidenceOwner;",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "runtime_refresh_action_coordinator.dart",
                "(!notifyStart || startNotificationCompleted)",
                "true",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "runtime_refresh_action_coordinator.dart",
                "!identical(currentOperation(), requestOperationOwner)",
                "currentOperation() == requestOperationOwner",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "runtime_refresh_action_coordinator.dart",
                "current: requestOperationOwner,",
                "current: currentOperation(),",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "runtime_refresh_action_coordinator.dart",
                "config = await load.timeout(",
                "config = await load;",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "runtime_refresh_action_coordinator.dart",
                "onTimeout: () => throw TimeoutException(",
                "onTimeout: () => null,",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "runtime_refresh_action_coordinator.dart",
                "        return;\n"
                "      }\n"
                "      applyWorkspace(config);",
                "        applyWorkspace(config);\n"
                "        return;\n"
                "      }",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "runtime_refresh_action_coordinator.dart",
                "      final update = _refresh.finish(force: force);",
                "      final update = runtimeRefreshFinishedUpdate(force: force);",
            ),
            (
                "ui/flutter/lib/home/home_controller_runtime_actions.dart",
                "_runtimeRefreshAction = RuntimeRefreshActionCoordinator(",
                "final runtimeRefreshAction = RuntimeRefreshActionCoordinator(",
            ),
            (
                "ui/flutter/lib/home/home_controller_runtime_actions.dart",
                "currentOperation: () => _operation,",
                "currentOperation: () => operationSnapshot,",
            ),
            (
                "ui/flutter/lib/home/home_controller_runtime_actions.dart",
                "_commit(() => _operation = operation);",
                "_notify();",
            ),
            (
                "ui/flutter/lib/home/home_controller_runtime_actions.dart",
                "if (reportFailure) ",
                "",
            ),
            (
                "ui/flutter/lib/home/home_controller_runtime_actions.dart",
                "bool reportFailure = true",
                "bool reportFailure = false",
            ),
            (
                "ui/flutter/lib/home/home_controller.dart",
                "late final RuntimeRefreshActionCoordinator "
                "_runtimeRefreshAction;",
                "late final Object _runtimeRefreshAction;",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                self.assertIn(marker, mutated[relative])
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any(
                        "runtime refresh" in item.lower()
                        or "Home" in item
                        for item in details
                    ),
                    details,
                )

    def test_tunnel_status_warning_publication_keeps_distinct_exception_scope(self) -> None:
        source_repository = Path(__file__).resolve().parents[2]
        relative = "ui/flutter/lib/diagnostics/tunnel_status_refresh_coordinator.dart"
        mutations = (
            ("operation.tunnelReadWarning == null", "true"),
            ("_pollWarningGeneration = previousWarningGeneration", "_pollWarningGeneration = null"),
            ("_pollWarningGeneration = previousWarningGeneration;\n              rethrow;", "_pollWarningGeneration = previousWarningGeneration;\n              return;"),
            ("final operation = request.currentOperation?.call();", "_authorityState = TunnelAuthoritySyncState.failed;\n          final operation = request.currentOperation?.call();"),
        )
        for marker, replacement in mutations:
            with self.subTest(marker=marker), tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for name in (relative, "ui/flutter/lib/home/home_controller_tunnel_actions.dart", "ui/flutter/lib/home/home_controller.dart"):
                    path = repository / name
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text((source_repository / name).read_text(encoding="utf-8"), encoding="utf-8")
                self.assertEqual(check_tunnel_status_sync_result_owner_boundary(repository), [])
                path = repository / relative
                source = path.read_text(encoding="utf-8")
                self.assertIn(marker, source)
                path.write_text(source.replace(marker, replacement, 1), encoding="utf-8")
                details = [x.detail for x in check_tunnel_status_sync_result_owner_boundary(repository)]
                self.assertTrue(any("Established tunnel read failure" in x for x in details), details)

    def test_tunnel_status_sync_revalidates_exact_status_owner(self) -> None:
        sources = {
            "ui/flutter/lib/diagnostics/"
            "tunnel_status_refresh_coordinator.dart": """
final class _TunnelStatusSyncRequest {
  final int generation;
  final TunnelStatusView statusOwner;
  final TunnelStatusReader currentStatus;
  Future<void> get done => _completion.future;
}

class TunnelStatusRefreshCoordinator {
  _TunnelStatusSyncRequest? _pendingSync;

  Future<void> sync({
    required TunnelStatusReader currentStatus,
    bool ensureFreshAfterActive = false,
  }) {
    if (_disposed ||
        !isActive() ||
        (_inProgress && !ensureFreshAfterActive)) {
      return Future<void>.value();
    }
    final request = _TunnelStatusSyncRequest(
      generation: ++_generation,
      statusOwner: currentStatus(),
    );
    if (_inProgress) {
      _pendingSync?.complete();
      _pendingSync = request;
    } else {
      _startSync(request);
    }
    return request.done;
  }

  void _startSync(_TunnelStatusSyncRequest request) {
    if (!_accepts(request.generation, request.isActive)) {
      request.complete();
      return;
    }
    _inProgress = true;
    _runSync(request).then<void>(
      (_) => _finishSync(request),
      onError: (Object error, StackTrace stackTrace) {
        _finishSync(request, error, stackTrace);
      },
    );
  }

  Future<void> _runSync(_TunnelStatusSyncRequest request) async {
    for (var attempt = 0; attempt < attempts; attempt += 1) {
      late final TunnelStatusView status;
      try {
        status = await request.fetchStatus();
      } catch (error) {
        if (!_accepts(request.generation, request.isActive) ||
            !identical(request.currentStatus(), request.statusOwner)) {
          return;
        }
        await _delay(_initialRetryBackoff[attempt]);
        if (!_accepts(request.generation, request.isActive) ||
            !identical(request.currentStatus(), request.statusOwner)) {
          return;
        }
        _authorityState = TunnelAuthoritySyncState.syncing;
        continue;
      }
      if (!_accepts(request.generation, request.isActive) ||
          !identical(request.currentStatus(), request.statusOwner)) {
        return;
      }
      final previousAuthorityState = _authorityState;
      final previousAuthorityError = _lastAuthorityError;
      _authorityState = TunnelAuthoritySyncState.ready;
      _lastAuthorityError = null;
      try {
        request.applyStatusUpdate(tunnelStatusRefreshUpdate(status));
      } catch (_) {
        _authorityState = previousAuthorityState;
        _lastAuthorityError = previousAuthorityError;
        rethrow;
      }
      return;
    }
  }

  void _finishSync(
    _TunnelStatusSyncRequest request, [
    Object? error,
    StackTrace? stackTrace,
  ]) {
    _inProgress = false;
    request.complete(error, stackTrace);
    _startPendingSync();
  }

  void _startPendingSync() {
    final pending = _pendingSync;
    _pendingSync = null;
    if (pending != null) {
      _startSync(pending);
    }
  }

  Future<void> poll({}) async {
    try {
      await pollStatus();
    } finally {
      _inProgress = false;
      _startPendingSync();
    }
  }

  void dispose() {
    _disposed = true;
    _generation += 1;
    _pendingSync?.complete();
    _pendingSync = null;
  }
}
""",
            "ui/flutter/lib/home/home_controller_tunnel_actions.dart": """
Future<void> syncTunnelStatus({
  bool ensureFreshAfterActive = false,
}) {
  Object? runtimeApplyReadOwner;
  return _statusRefresh.sync(
    fetchStatus: () {
      runtimeApplyReadOwner = _runtimeApplyTracker.commitOwner;
      return _bridge.tunnelStatus();
    },
    isActive: () => isActive,
    currentStatus: () => _tunnelStatus,
    ensureFreshAfterActive: ensureFreshAfterActive,
    applyStatusUpdate: (update) {
      _commit(() => _applyTunnelActionState(update, runtimeApplyReadOwner: runtimeApplyReadOwner,));
    },
  );
}
""",
            "ui/flutter/lib/home/home_controller.dart": """
void handleLifecycle(String state) {
  if (state == 'resumed') {
    unawaited(syncTunnelStatus(ensureFreshAfterActive: true));
  }
}
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_tunnel_status_sync_result_owner_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_status_refresh_coordinator.dart",
                "required TunnelStatusReader currentStatus,",
                "TunnelStatusReader? currentStatus,",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_status_refresh_coordinator.dart",
                "bool ensureFreshAfterActive = false,",
                "bool ensureFreshAfterActive = true,",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_status_refresh_coordinator.dart",
                "(_inProgress && !ensureFreshAfterActive)",
                "_inProgress",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_status_refresh_coordinator.dart",
                "generation: ++_generation,",
                "generation: _generation,",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_status_refresh_coordinator.dart",
                "statusOwner: currentStatus(),",
                "statusOwner: statusSnapshot,",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_status_refresh_coordinator.dart",
                "      _pendingSync?.complete();\n"
                "      _pendingSync = request;",
                "      return Future<void>.value();",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_status_refresh_coordinator.dart",
                "    return request.done;",
                "    return Future<void>.value();",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_status_refresh_coordinator.dart",
                "if (!_accepts(request.generation, request.isActive))",
                "if (request.isActive())",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_status_refresh_coordinator.dart",
                "      if (!_accepts(request.generation, request.isActive) ||\n"
                "          !identical(request.currentStatus(), "
                "request.statusOwner)) {\n"
                "        return;\n"
                "      }\n"
                "      final previousAuthorityState = _authorityState;",
                "      final previousAuthorityState = _authorityState;\n"
                "      if (!_accepts(request.generation, request.isActive) ||\n"
                "          !identical(request.currentStatus(), "
                "request.statusOwner)) {\n"
                "        return;\n"
                "      }",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_status_refresh_coordinator.dart",
                "      } catch (error) {\n"
                "        if (!_accepts(request.generation, request.isActive) ||\n"
                "            !identical(request.currentStatus(), "
                "request.statusOwner)) {",
                "      } catch (error) {\n"
                "        if (!_accepts(request.generation, request.isActive) ||\n"
                "            request.currentStatus() == request.statusOwner) {",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_status_refresh_coordinator.dart",
                "        await _delay(_initialRetryBackoff[attempt]);",
                "        request.applyStatusUpdate(\n"
                "          tunnelStatusRefreshUpdate(status),\n"
                "        );\n"
                "        await _delay(_initialRetryBackoff[attempt]);",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_status_refresh_coordinator.dart",
                "      } catch (_) {\n"
                "        _authorityState = previousAuthorityState;\n"
                "        _lastAuthorityError = previousAuthorityError;\n"
                "        rethrow;",
                "      } catch (_) {\n"
                "        rethrow;",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_status_refresh_coordinator.dart",
                "        await _delay(_initialRetryBackoff[attempt]);\n"
                "        if (!_accepts(request.generation, request.isActive) ||\n"
                "            !identical(request.currentStatus(), "
                "request.statusOwner)) {",
                "        await _delay(_initialRetryBackoff[attempt]);\n"
                "        if (!_accepts(request.generation, request.isActive) ||\n"
                "            request.currentStatus() == request.statusOwner) {",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_status_refresh_coordinator.dart",
                "    request.complete(error, stackTrace);\n"
                "    _startPendingSync();",
                "    request.complete(error, stackTrace);",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_status_refresh_coordinator.dart",
                "    final pending = _pendingSync;\n"
                "    _pendingSync = null;",
                "    final pending = _pendingSync;",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_status_refresh_coordinator.dart",
                "    } finally {\n"
                "      _inProgress = false;\n"
                "      _startPendingSync();",
                "    } finally {\n"
                "      _inProgress = false;",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_status_refresh_coordinator.dart",
                "    _pendingSync?.complete();\n"
                "    _pendingSync = null;",
                "    _pendingSync = null;",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "bool ensureFreshAfterActive = false,",
                "bool ensureFreshAfterActive = true,",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "ensureFreshAfterActive: ensureFreshAfterActive,",
                "ensureFreshAfterActive: false,",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "currentStatus: () => _tunnelStatus,",
                "currentStatus: () => statusSnapshot,",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "_commit(() => _applyTunnelActionState(update, runtimeApplyReadOwner: runtimeApplyReadOwner,));",
                "_commit(() => _tunnelStatus = update.status);",
            ),
            (
                "ui/flutter/lib/home/home_controller.dart",
                "syncTunnelStatus(ensureFreshAfterActive: true)",
                "syncTunnelStatus()",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "runtimeApplyReadOwner = _runtimeApplyTracker.commitOwner;",
                "runtimeApplyReadOwner = null;",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "runtimeApplyReadOwner: runtimeApplyReadOwner,",
                "runtimeApplyReadOwner: null,",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "return _statusRefresh.sync(",
                "if (!_ownsRuntimeApplyOperation) { return; } return _statusRefresh.sync(",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                self.assertIn(marker, mutated[relative])
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any(
                        "tunnel status" in item.lower()
                        or "Home" in item
                        for item in details
                    ),
                    details,
                )

    def test_tunnel_status_poll_revalidates_exact_result_owners(self) -> None:
        sources = {
            "ui/flutter/lib/diagnostics/"
            "tunnel_status_refresh_coordinator.dart": """
class TunnelStatusRefreshCoordinator {
  Future<void> poll({
    required String lifecycleState,
    required TunnelStatusFetcher fetchStatus,
    required bool Function() isActive,
    required TunnelStatusReader currentStatus,
    required OperationStateReader currentOperation,
    required TunnelStatusUpdateApplier applyStatusUpdate,
    required OperationStateApplier applyOperation,
    required void Function() stopPolling,
    void Function(Object error)? onReadFailure,
  }) async {
    if (_disposed || _inProgress || lifecycleState != _activeLifecycleState) {
      return;
    }
    final generation = ++_generation;
    final statusOwner = currentStatus();
    final operationOwner = currentOperation();
    _inProgress = true;
    try {
      late final TunnelStatusView status;
      try {
        status = await fetchStatus();
      } catch (error) {
        if (!_accepts(generation, isActive) ||
            !identical(currentStatus(), statusOwner) ||
            !identical(currentOperation(), operationOwner)) {
          return;
        }
        _pollWarningGeneration = generation;
        onReadFailure?.call(error);
        applyOperation(operationOwner.withTunnelReadWarning(
          TunnelStatusReadWarning(generation: generation),
        ));
        // A typed status read can fail transiently while either the tunnel
        // lifecycle or a committed runtime apply is still pending. The owner
        // decides when each polling reason is terminal.
        return;
      }
      if (!_accepts(generation, isActive) ||
          !identical(currentStatus(), statusOwner)) {
        return;
      }
      applyStatusUpdate(tunnelStatusRefreshUpdate(status));
      // Publication can preserve/change a business error or notice. Clear
      // only the exact read-warning owner, never replace that operation.
      final current = currentOperation();
      final warning = current.tunnelReadWarning;
      if (warning != null &&
          identical(warning, operationOwner.tunnelReadWarning) &&
          warning.generation == _pollWarningGeneration) {
        applyOperation(current.withTunnelReadWarning(null));
        _pollWarningGeneration = null;
      }
    } finally {
      _inProgress = false;
      _startPendingSync();
    }
  }
  bool _accepts(int generation, bool Function() isActive) {
    return !_disposed && generation == _generation && isActive();
  }
}
""",
            "ui/flutter/lib/home/home_controller_tunnel_actions.dart": """
Future<void> _pollTunnelStatus() {
  Object? runtimeApplyReadOwner;
  return _statusRefresh.poll(
    fetchStatus: () {
      runtimeApplyReadOwner = _runtimeApplyTracker.commitOwner;
      return _bridge.tunnelStatus();
    },
    isActive: () => isActive && _lifecycleState == 'resumed',
    currentStatus: () => _tunnelStatus,
    currentOperation: () => _operation,
    applyStatusUpdate: (update) {
      _commit(() => _applyTunnelActionState(update, runtimeApplyReadOwner: runtimeApplyReadOwner,));
    },
    applyOperation: (operation) {
      _commit(() => _operation = operation);
    },
  );
}
""",
            "ui/flutter/lib/home/home_controller.dart": """
final TunnelStatusRefreshCoordinator _statusRefresh;
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_tunnel_status_poll_result_owner_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        coordinator = (
            "ui/flutter/lib/diagnostics/"
            "tunnel_status_refresh_coordinator.dart"
        )
        home = "ui/flutter/lib/home/home_controller_tunnel_actions.dart"
        mutations = (
            (coordinator, "required TunnelStatusReader currentStatus,",
             "TunnelStatusReader? currentStatus,"),
            (coordinator, "required OperationStateReader currentOperation,",
             "OperationStateReader? currentOperation,"),
            (coordinator, "final generation = ++_generation;",
             "final generation = _generation;"),
            (coordinator, "final statusOwner = currentStatus();",
             "final statusOwner = status;"),
            (coordinator, "final operationOwner = currentOperation();",
             "final operationOwner = otherOperation;"),
            (coordinator, "_disposed || _inProgress || lifecycleState",
             "_inProgress || lifecycleState"),
            (coordinator, "      return;\n    }\n    final generation",
             "    }\n    final generation"),
            (coordinator, "_inProgress = true;", "_inProgress = false;"),
            (coordinator, "status = await fetchStatus();",
             "status = await fetchStatus();\n"
             "        applyStatusUpdate(tunnelStatusRefreshUpdate(status));"),
            (coordinator, "} catch (error) {", "} catch (publicationError) {"),
            (coordinator, "if (!_accepts(generation, isActive) ||",
             "if (_accepts(generation, isActive) ||"),
            (coordinator, "!identical(currentStatus(), statusOwner)",
             "currentStatus() == statusOwner"),
            (coordinator, "!identical(currentOperation(), operationOwner)",
             "currentOperation() == operationOwner"),
            (coordinator, "_pollWarningGeneration = generation;",
             "_pollWarningGeneration = _generation;"),
            (coordinator, "TunnelStatusReadWarning(generation: generation)",
             "TunnelStatusReadWarning(generation: 0)"),
            (coordinator, "operationOwner.withTunnelReadWarning(",
             "currentOperation().withTunnelReadWarning("),
            (coordinator, "_pollWarningGeneration = generation;",
             "_pollWarningGeneration = generation;\n"
             "        operationOwner.showBridgeError(error);"),
            (coordinator, "_pollWarningGeneration = generation;",
             "_pollWarningGeneration = generation;\n"
             "        operationOwner.complete();"),
            (coordinator, "_pollWarningGeneration = generation;",
             "_pollWarningGeneration = generation;\n"
             "        operationOwner.busyPhase = '';"),
            (coordinator, "_pollWarningGeneration = generation;",
             "_pollWarningGeneration = generation;\n        stopPolling();"),
            (coordinator, "onReadFailure?.call(error);",
             "onReadFailure?.call(error);\n"
             "        applyStatusUpdate(tunnelStatusRefreshUpdate(status));"),
            (coordinator, "onReadFailure?.call(error);",
             "onReadFailure?.call(error);\n"
             "        applyOperation(const UiOperationState.idle());"),
            (coordinator, "        return;\n      }\n"
             "      if (!_accepts(generation, isActive)",
             "      }\n      if (!_accepts(generation, isActive)"),
            (coordinator, "      if (!_accepts(generation, isActive) ||\n"
             "          !identical(currentStatus(), statusOwner)) {\n"
             "        return;\n      }\n"
             "      applyStatusUpdate(tunnelStatusRefreshUpdate(status));",
             "      applyStatusUpdate(tunnelStatusRefreshUpdate(status));\n"
             "      if (!_accepts(generation, isActive) ||\n"
             "          !identical(currentStatus(), statusOwner)) {\n"
             "        return;\n      }"),
            (coordinator, "final current = currentOperation();",
             "final current = operationOwner;"),
            (coordinator, "identical(warning, operationOwner.tunnelReadWarning)",
             "warning == operationOwner.tunnelReadWarning"),
            (coordinator, "if (warning != null &&", "if (warning == null &&"),
            (coordinator, "warning.generation == _pollWarningGeneration",
             "warning.generation == generation"),
            (coordinator, "applyOperation(current.withTunnelReadWarning(null));",
             "applyOperation(operationOwner.withTunnelReadWarning(null));"),
            (coordinator, "applyOperation(current.withTunnelReadWarning(null));",
             "applyOperation(current.clearMessages());"),
            (coordinator, "_pollWarningGeneration = null;",
             "_pollWarningGeneration = 0;"),
            (coordinator, "_inProgress = false;", "_inProgress = true;"),
            (coordinator, "_startPendingSync();", ""),
            (coordinator, "} finally {", "} catch (ignored) {"),
            (coordinator, "return !_disposed && generation == _generation && isActive();",
             "return generation == _generation && isActive();"),
            (coordinator, "return !_disposed && generation == _generation && isActive();",
             "return !_disposed && isActive();"),
            (coordinator, "return !_disposed && generation == _generation && isActive();",
             "return !_disposed && generation == _generation;"),
            (home, "isActive: () => isActive && _lifecycleState == 'resumed',",
             "isActive: () => isActive,"),
            (home, "currentStatus: () => _tunnelStatus,",
             "currentStatus: () => statusSnapshot,"),
            (home, "currentOperation: () => _operation,",
             "currentOperation: () => operationSnapshot,"),
            (home, "_commit(() => _applyTunnelActionState(update, runtimeApplyReadOwner: runtimeApplyReadOwner,));",
             "_commit(() => _tunnelStatus = update.status);"),
            (home, "_commit(() => _operation = operation);", "_notify();"),
            ("ui/flutter/lib/home/home_controller.dart",
             "final TunnelStatusRefreshCoordinator _statusRefresh;",
             "final Object _statusRefresh;"),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "runtimeApplyReadOwner = _runtimeApplyTracker.commitOwner;",
                "runtimeApplyReadOwner = null;",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "runtimeApplyReadOwner: runtimeApplyReadOwner,",
                "runtimeApplyReadOwner: null,",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "return _statusRefresh.poll(",
                "if (!_ownsRuntimeApplyOperation) { return; } return _statusRefresh.poll(",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                self.assertIn(marker, mutated[relative])
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any(
                        "tunnel status poll" in item.lower()
                        or "Home" in item
                        for item in details
                    ),
                    details,
                )

    def test_tunnel_stop_lease_excludes_every_new_start(self) -> None:
        sources = {
            "ui/flutter/lib/diagnostics/connection_readiness.dart": """
class TunnelActionState {
  final bool stopInProgress;
  bool get canStart =>
      !busy &&
      !stopInProgress &&
      hasProfile &&
      !isRunning;
}
""",
            "ui/flutter/lib/home/home_controller_tunnel_actions.dart": """
extension HomeTunnelActions on HomeController {
  void _wireTunnelCoordinators() {
    _tunnelCommand = TunnelCommandCoordinator(
      stopTunnel: () => _submitTunnelStop(TunnelStopReasonView.user),
    );
  }

  Future<void> startTunnel({
    required confirmRecovery,
  }) async {
    final lifecycle = _tunnelStatus.lifecycle;
    if (_tunnelStopInProgress ||
        !_guardTunnelAuthorityMutation() ||
        tunnelStartMutationBlockedByAuthority(
          state: lifecycle.state,
          session: lifecycle.session,
        )) {
      return;
    }
    await submitStart();
  }

  Future<TunnelStatusView> _submitTunnelStop(
    TunnelStopReasonView reason,
  ) {
    final pending = _tunnelStopRequest;
    if (pending != null) {
      return pending;
    }
    _commit(() => _tunnelStopInProgress = true);
    late final Future<TunnelStatusView> tracked;
    tracked = Future<TunnelStatusView>.sync(
      () => _bridge.stopTunnel(reason: reason),
    ).whenComplete(() {
      if (!identical(_tunnelStopRequest, tracked)) {
        return;
      }
      _tunnelStopRequest = null;
      _commit(() => _tunnelStopInProgress = false);
    });
    _tunnelStopRequest = tracked;
    return tracked;
  }

  Future<void> _handleStartTimeout() {
    final commandGeneration = ++_tunnelCommandGeneration;
    return _startTimeout.handle(
      isActive: () =>
          isActive && commandGeneration == _tunnelCommandGeneration,
      stopTunnel: () =>
          _submitTunnelStop(TunnelStopReasonView.startTimeout),
    );
  }
}
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_tunnel_stop_start_exclusion_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        home = "ui/flutter/lib/home/home_controller_tunnel_actions.dart"
        scoped_sources = dict(sources)
        scoped_sources[home] = sources[home].replace(
            "    TunnelStopReasonView reason,\n  ) {",
            "    TunnelStopReasonView reason, {\n"
            "    TunnelSessionCursorView? expectedSessionCursor,\n  }) {",
            1,
        ).replace(
            "    _commit(() => _tunnelStopInProgress = true);",
            "    _tunnelStopExpectedSessionCursor = expectedSessionCursor;\n"
            "    _commit(() => _tunnelStopInProgress = true);",
            1,
        ).replace(
            "      () => _bridge.stopTunnel(reason: reason),",
            "      () => _bridge.stopTunnel(\n"
            "        reason: reason,\n"
            "        expectedSessionCursor: expectedSessionCursor,\n"
            "      ),",
            1,
        )
        self.assertNotEqual(scoped_sources[home], sources[home])
        self.assertEqual(check_sources(scoped_sources), [])

        preparing_sources = dict(scoped_sources)
        preparing_sources[home] = scoped_sources[home].replace(
            "    TunnelSessionCursorView? expectedSessionCursor,\n",
            "    TunnelSessionCursorView? expectedSessionCursor,\n"
            "    TunnelPreparingStartView? preparingStart,\n",
            1,
        ).replace(
            "      () => _bridge.stopTunnel(\n",
            "      () => preparingStart != null\n"
            "          ? _bridge.cancelPreparingTunnelStart(preparingStart)\n"
            "          : _bridge.stopTunnel(\n",
            1,
        )
        self.assertNotEqual(preparing_sources[home], scoped_sources[home])
        self.assertEqual(check_sources(preparing_sources), [])

        mutations = (
            (
                "ui/flutter/lib/diagnostics/connection_readiness.dart",
                "      !stopInProgress &&\n",
                "",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "    if (_tunnelStopInProgress ||\n"
                "        !_guardTunnelAuthorityMutation() ||",
                "    if (!_guardTunnelAuthorityMutation() ||",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "if (pending != null)",
                "if (pending == null)",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "_commit(() => _tunnelStopInProgress = true);",
                "_commit(() => _tunnelStopInProgress = false);",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "if (!identical(_tunnelStopRequest, tracked))",
                "if (_tunnelStopRequest == tracked)",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "      _tunnelStopRequest = null;\n",
                "",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "_commit(() => _tunnelStopInProgress = false);",
                "_commit(() => _tunnelStopInProgress = true);",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "stopTunnel: () => "
                "_submitTunnelStop(TunnelStopReasonView.user),",
                "stopTunnel: () => _bridge.stopTunnel(),",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "stopTunnel: () =>\n"
                "          _submitTunnelStop("
                "TunnelStopReasonView.startTimeout),",
                "stopTunnel: () => _bridge.stopTunnel(),",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "final commandGeneration = ++_tunnelCommandGeneration;",
                "_tunnelCommandGeneration += 1;",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "isActive: () =>\n"
                "          isActive && "
                "commandGeneration == _tunnelCommandGeneration,",
                "isActive: () => isActive,",
            ),
        )
        for label, baseline in (
            ("legacy", sources),
            ("confirmed", scoped_sources),
            ("preparing", preparing_sources),
        ):
            for relative, marker, replacement in mutations:
                with self.subTest(label=label, relative=relative, marker=marker):
                    mutated = dict(baseline)
                    self.assertIn(marker, mutated[relative])
                    mutated[relative] = mutated[relative].replace(
                        marker,
                        replacement,
                        1,
                    )
                    details = check_sources(mutated)
                    self.assertTrue(
                        any(
                            "tunnel stop" in item.lower()
                            or "tunnel start" in item.lower()
                            or "stop lease" in item.lower()
                            or "start timeout" in item.lower()
                            for item in details
                        ),
                        details,
                    )

        forwarding = "        expectedSessionCursor: expectedSessionCursor,\n"
        for label, baseline in (
            ("confirmed", scoped_sources),
            ("preparing", preparing_sources),
        ):
            for replacement in (
                "",
                "        expectedSessionCursor: null,\n",
                "        expectedSessionCursor: anotherCursor,\n",
            ):
                with self.subTest(label=label, forwarding=replacement):
                    mutated = dict(baseline)
                    self.assertIn(forwarding, mutated[home])
                    mutated[home] = mutated[home].replace(forwarding, replacement, 1)
                    details = check_sources(mutated)
                    self.assertTrue(
                        any("Home Tunnel Stop must coalesce" in item for item in details),
                        details,
                    )

        preparing_mutations = (
            ("preparingStart != null", "preparingStart == null"),
            (
                "_bridge.cancelPreparingTunnelStart(preparingStart)",
                "_bridge.cancelPreparingTunnelStart(null)",
            ),
            (
                "_bridge.cancelPreparingTunnelStart(preparingStart)",
                "_bridge.cancelPreparingTunnelStart(anotherStart)",
            ),
            (
                "preparingStart != null\n"
                "          ? _bridge.cancelPreparingTunnelStart(preparingStart)\n"
                "          : ",
                "",
            ),
            # Dispatch outside the guarded closure would run before the Future
            # owns both branches; the cancellation must remain inside sync.
            (
                "() => preparingStart != null",
                "() => null, preparingStart != null",
            ),
        )
        for marker, replacement in preparing_mutations:
            with self.subTest(preparing_dispatch=marker, replacement=replacement):
                mutated = dict(preparing_sources)
                self.assertIn(marker, mutated[home])
                mutated[home] = mutated[home].replace(marker, replacement, 1)
                details = check_sources(mutated)
                self.assertTrue(
                    any("Home Tunnel Stop must coalesce" in item for item in details),
                    details,
                )

    def test_tunnel_start_timeout_fallback_keeps_exact_status_owner(
        self,
    ) -> None:
        sources = {
            "ui/flutter/lib/diagnostics/"
            "tunnel_start_timeout_coordinator.dart": """
typedef TunnelStartTimeoutStatusReader = TunnelStatusView Function();

class TunnelStartTimeoutCoordinator {
  Future<void> handle({
    required TunnelStartTimeoutStatusReader currentStatus,
  }) async {
    late final TunnelStatusView stoppedStatus;
    try {
      stoppedStatus = await stopTunnel();
    } catch (_) {
      if (!isActive()) {
        return;
      }
      final statusOwner = currentStatus();
      late final TunnelStatusView recoveredStatus;
      try {
        recoveredStatus = await loadStatus();
      } catch (_) {
        if (isActive()) {
          resumePolling();
        }
        return;
      }
      if (!isActive()) {
        return;
      }
      if (!identical(currentStatus(), statusOwner)) {
        resumePolling();
        return;
      }
      applyStatusUpdate(tunnelStatusRefreshUpdate(recoveredStatus));
      return;
    }
    if (!isActive()) {
      return;
    }
    applyStatusUpdate(tunnelStatusRefreshUpdate(stoppedStatus));
  }
}
""",
            "ui/flutter/lib/home/home_controller_tunnel_actions.dart": """
extension HomeTunnelActions on HomeController {
  Future<void> _handleStartTimeout() {
    return _startTimeout.handle(
      loadStatus: _bridge.tunnelStatus,
      currentStatus: () => _tunnelStatus,
      resumePolling: () => _applyTunnelActionEffect(
        tunnelStatusRefreshUpdate(_tunnelStatus),
      ),
    );
  }
}
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_tunnel_start_timeout_result_owner_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_timeout_coordinator.dart",
                "typedef TunnelStartTimeoutStatusReader = "
                "TunnelStatusView Function();",
                "typedef TunnelStartTimeoutStatusReader = Object Function();",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_timeout_coordinator.dart",
                "required TunnelStartTimeoutStatusReader currentStatus,",
                "required Function currentStatus,",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_timeout_coordinator.dart",
                "final statusOwner = currentStatus();",
                "final statusOwner = status;",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_timeout_coordinator.dart",
                "if (!identical(currentStatus(), statusOwner))",
                "if (identical(currentStatus(), statusOwner))",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_timeout_coordinator.dart",
                "        resumePolling();\n"
                "        return;\n",
                "        return;\n",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_timeout_coordinator.dart",
                "        resumePolling();\n"
                "        return;\n",
                "        resumePolling();\n",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_timeout_coordinator.dart",
                "      applyStatusUpdate("
                "tunnelStatusRefreshUpdate(recoveredStatus));\n",
                "      applyStatusUpdate("
                "tunnelStatusRefreshUpdate(currentStatus()));\n",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_timeout_coordinator.dart",
                "        if (isActive()) {\n"
                "          resumePolling();\n"
                "        }\n"
                "        return;",
                "        if (isActive()) {\n"
                "          applyStatusUpdate(\n"
                "            tunnelStatusRefreshUpdate(recoveredStatus),\n"
                "          );\n"
                "          resumePolling();\n"
                "        }\n"
                "        return;",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_timeout_coordinator.dart",
                "    applyStatusUpdate("
                "tunnelStatusRefreshUpdate(stoppedStatus));",
                "    applyStatusUpdate("
                "tunnelStatusRefreshUpdate(currentStatus()));",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "      currentStatus: () => _tunnelStatus,\n",
                "",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                self.assertIn(marker, mutated[relative])
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any(
                        "start timeout" in item.lower()
                        or "status owner" in item.lower()
                        for item in details
                    ),
                    details,
                )

    def test_path_probe_requires_exact_owner_at_run_apply_and_refresh(self) -> None:
        good_sources = {
            "ui/flutter/lib/diagnostics/path_probe_coordinator.dart": """
class PathProbeCoordinator {
  PathProbeCoordinator({
    required PathProbeTunnelStatusProvider currentTunnelStatus,
  });
  void run() {
    final startOwner = _currentOwner(profile.id);
    runtimeEvidenceProvenanceMatchesOwner(result.provenance, startOwner);
    if (_currentOwner(profile.id) != startOwner) return;
    pathProbeApplyUpdate(
      expectedOwner: startOwner,
    );
  }
  void apply() {
    update.applyTo(current, currentOwner: owner);
  }
}
""",
            "ui/flutter/lib/diagnostics/path_probe_state.dart": """
class PathProbeApplyUpdate {
  PathProbeApplyUpdate({
    required this.expectedOwner,
  });
  void applyTo() {
    if (currentOwner != owner) return;
    runtimeEvidenceProvenanceMatchesOwner(result.provenance, owner);
  }
}
""",
            "ui/flutter/lib/diagnostics/tunnel_action_state.dart": """
bool tunnelStatusInvalidatesPathProbeResult() {
  final owner = currentRuntimeEvidenceOwner(
    profileId: profileId,
    tunnelStatus: next,
  );
  return !runtimeEvidenceProvenanceMatchesOwner(result.provenance, owner);
}
""",
            "ui/flutter/lib/home/home_controller_tunnel_actions.dart": """
final pathProbe = PathProbeCoordinator(
  currentTunnelStatus: () => _tunnelStatus,
);
final clear = tunnelStatusInvalidatesPathProbeResult(
  result: _workspace.pathProbeResult,
);
""",
        }

        def check_sources(sources: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in sources.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_path_probe_owner_boundary(repository)
                ]

        self.assertEqual(check_sources(good_sources), [])

        without_in_flight_recheck = dict(good_sources)
        without_in_flight_recheck[
            "ui/flutter/lib/diagnostics/path_probe_coordinator.dart"
        ] = without_in_flight_recheck[
            "ui/flutter/lib/diagnostics/path_probe_coordinator.dart"
        ].replace(
            "_currentOwner(profile.id) != startOwner",
            "_currentOwner(profile.id) == startOwner",
        )
        self.assertTrue(
            any(
                "path probe exact-owner invariant is missing" in item
                for item in check_sources(without_in_flight_recheck)
            )
        )

        without_apply_recheck = dict(good_sources)
        without_apply_recheck[
            "ui/flutter/lib/diagnostics/path_probe_state.dart"
        ] = without_apply_recheck[
            "ui/flutter/lib/diagnostics/path_probe_state.dart"
        ].replace(
            "currentOwner != owner",
            "currentOwner == owner",
        )
        self.assertTrue(
            any(
                "path probe exact-owner invariant is missing" in item
                for item in check_sources(without_apply_recheck)
            )
        )

        without_refresh_binding = dict(good_sources)
        without_refresh_binding[
            "ui/flutter/lib/home/home_controller_tunnel_actions.dart"
        ] = without_refresh_binding[
            "ui/flutter/lib/home/home_controller_tunnel_actions.dart"
        ].replace(
            "result: _workspace.pathProbeResult",
            "result: null",
        )
        self.assertTrue(
            any(
                "path probe exact-owner invariant is missing" in item
                for item in check_sources(without_refresh_binding)
            )
        )

    def test_manual_path_probe_serializes_complete_workspace_intents(
        self,
    ) -> None:
        sources = {
            "ui/flutter/lib/diagnostics/path_probe_action_coordinator.dart": """
class PathProbeActionCoordinator {
  PathProbeActionCoordinator();
  Future<void> _serialTail = Future<void>.value();

  Future<void> runManual({
    required currentProfile,
    required currentRuntimeConfig,
    required probeUrl,
    required isActive,
    required applyRunKey,
    required applyWorkspace,
  }) {
    final action = _serialTail.then(
      (_) => _runManualOnce(
        currentProfile: currentProfile,
        currentRuntimeConfig: currentRuntimeConfig,
        probeUrl: probeUrl,
        isActive: isActive,
        applyRunKey: applyRunKey,
        applyWorkspace: applyWorkspace,
      ),
    );
    _serialTail = action.then<void>(
      (_) {},
      onError: (Object _, StackTrace __) {},
    );
    return action;
  }

  Future<void> _runManualOnce({
    required currentProfile,
    required currentRuntimeConfig,
    required probeUrl,
    required isActive,
    required applyRunKey,
    required applyWorkspace,
  }) async {
    final profile = currentProfile();
    if (profile == null) return;
    await _runOperation(() async {
      final plan = _pathProbe.manualRequestPlan(
        runtimeConfig: currentRuntimeConfig(),
        probeUrl: probeUrl(),
      );
      if (!isActive()) return;
      applyRunKey(plan.runKey);
      final update = await _pathProbe.run(profile: profile, plan: plan);
      if (!isActive()) return;
      applyWorkspace(_pathProbe.apply(update));
    });
  }
}
""",
            "ui/flutter/lib/home/home_controller_tunnel_actions.dart": """
void _wireTunnelCoordinators() {
  final pathProbe = PathProbeCoordinator();
  _pathProbeAction = PathProbeActionCoordinator(
    pathProbe: pathProbe,
  );
  _startupSelfTestAction = StartupSelfTestActionCoordinator(
    pathProbe: pathProbe,
  );
}

Future<void> probePaths() {
  return _pathProbeAction.runManual(
    currentProfile: () => _workspace.profile,
    currentRuntimeConfig: () => _workspace.runtimeConfig,
    probeUrl: () => probeUrlController.text,
    isActive: () => isActive,
    applyRunKey: applyRunKey,
    applyWorkspace: (workspace) => _commit(() => _workspace = workspace),
  );
}
""",
            "ui/flutter/lib/home/home_controller.dart": """
late final PathProbeActionCoordinator _pathProbeAction;
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_path_probe_intent_serialization_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/diagnostics/path_probe_action_coordinator.dart",
                "Future<void> _serialTail = Future<void>.value();",
                "Future<void>? _serialTail;",
            ),
            (
                "ui/flutter/lib/diagnostics/path_probe_action_coordinator.dart",
                "final action = _serialTail.then(",
                "final action = Future<void>.value().then(",
            ),
            (
                "ui/flutter/lib/diagnostics/path_probe_action_coordinator.dart",
                "onError: (Object _, StackTrace __) {},",
                "onError: (Object error, StackTrace stack) => throw error,",
            ),
            (
                "ui/flutter/lib/diagnostics/path_probe_action_coordinator.dart",
                "final action = _serialTail.then(",
                "currentProfile();\n    final action = _serialTail.then(",
            ),
            (
                "ui/flutter/lib/diagnostics/path_probe_action_coordinator.dart",
                "runtimeConfig: currentRuntimeConfig(),",
                "runtimeConfig: null,",
            ),
            (
                "ui/flutter/lib/diagnostics/path_probe_action_coordinator.dart",
                "applyWorkspace(_pathProbe.apply(update));",
                "_pathProbe.apply(update);",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "return _pathProbeAction.runManual(",
                "return PathProbeActionCoordinator().runManual(",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "_startupSelfTestAction = StartupSelfTestActionCoordinator(\n"
                "    pathProbe: pathProbe,",
                "_startupSelfTestAction = StartupSelfTestActionCoordinator(\n"
                "    pathProbe: anotherPathProbe,",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "currentRuntimeConfig: () => _workspace.runtimeConfig,",
                "currentRuntimeConfig: () => staleRuntimeConfig,",
            ),
            (
                "ui/flutter/lib/home/home_controller.dart",
                "late final PathProbeActionCoordinator _pathProbeAction;",
                "PathProbeActionCoordinator get pathProbeAction => "
                "PathProbeActionCoordinator();",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                self.assertIn(marker, mutated[relative])
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any(
                        "path probe" in item.lower() or "Home" in item
                        for item in details
                    ),
                    details,
                )

    def test_runtime_mutation_hydration_stays_with_current_workspace_owner(
        self,
    ) -> None:
        sources = {
            "ui/flutter/lib/profile/profile_workspace_state.dart": """
class ProfileWorkspaceSnapshot {
  ProfileWorkspaceSnapshot updateRuntimeConfig(
    RuntimeConfigView runtimeConfig,
  ) {
    final currentRuntimeConfig = this.runtimeConfig;
    final activeProfileId = profile?.id ?? '';
    final incomingProfileId = runtimeConfig.profileId;
    final currentProfileId = currentRuntimeConfig?.profileId ?? '';
    if (incomingProfileId.isNotEmpty &&
        incomingProfileId != activeProfileId) {
      throw StateError('cross profile');
    }
    if (currentProfileId.isNotEmpty &&
        incomingProfileId.isNotEmpty &&
        currentProfileId != incomingProfileId) {
      throw StateError('cross runtime');
    }
    return ProfileWorkspaceSnapshot(
      runtimeConfig: runtimeConfig,
    );
  }
}
""",
            "ui/flutter/lib/rules/runtime_mutation_state.dart": """
class RuntimeConfigMutationSaveUpdate {
  const RuntimeConfigMutationSaveUpdate({
    required this.workspace,
    required this.hydratedConfig,
    required this.uiUpdate,
    required this.committedVersion,
    required this.completeHydration,
  });

  factory RuntimeConfigMutationSaveUpdate.fromHydratedConfig({
    required ProfileWorkspaceSnapshot current,
    required RuntimeConfigView config,
    required committedVersion,
    required completeHydration,
  }) {
    if (!runtimeMutationHydrationCoversWorkspace(
      current: current,
      config: config,
    )) {
      throw StateError('stale');
    }
    return RuntimeConfigMutationSaveUpdate(
      workspace: current.updateRuntimeConfig(config),
      hydratedConfig: config,
      uiUpdate: uiUpdate,
      committedVersion: committedVersion,
      completeHydration: completeHydration,
    );
  }

  final ProfileWorkspaceSnapshot workspace;
  final RuntimeConfigView hydratedConfig;
  final Object uiUpdate;
  final Object committedVersion;
  final void Function() completeHydration;

  RuntimeConfigMutationSaveUpdate? rebaseOnto(
    ProfileWorkspaceSnapshot current,
  ) {
    if (!runtimeMutationHydrationCoversWorkspace(
      current: current,
      config: hydratedConfig,
    )) {
      return null;
    }
    return RuntimeConfigMutationSaveUpdate(
      workspace: current.updateRuntimeConfig(hydratedConfig),
      hydratedConfig: hydratedConfig,
      uiUpdate: uiUpdate,
      committedVersion: committedVersion,
      completeHydration: completeHydration,
    );
  }
}

bool runtimeMutationHydrationCoversWorkspace({
  required ProfileWorkspaceSnapshot current,
  required RuntimeConfigView config,
}) {
  final profileId = current.profile?.id ?? '';
  if (profileId.isEmpty || config.profileId != profileId) return false;
  final catalog = current.catalog;
  if (catalog != null &&
      (catalog.activeProfileId != profileId ||
       !config.stateVersion.covers(catalog.stateVersion))) {
    return false;
  }
  final currentRuntimeConfig = current.runtimeConfig;
  if (currentRuntimeConfig != null &&
      ((currentRuntimeConfig.profileId.isNotEmpty &&
        currentRuntimeConfig.profileId != profileId) ||
       !config.stateVersion.covers(currentRuntimeConfig.stateVersion))) {
    return false;
  }
  return true;
}
""",
            "ui/flutter/lib/rules/runtime_mutation_coordinator.dart": """
class RuntimeMutationCoordinator {
  Future<RuntimeConfigMutationSaveUpdate?> save({
    required intent,
    required mutation,
  }) async {
    final config = await hydrate();
    final current = _current();
    if (!runtimeMutationHydrationCoversWorkspace(
      current: current,
      config: config,
    )) {
      _recovery.complete(intent);
      return null;
    }
    return RuntimeConfigMutationSaveUpdate.fromHydratedConfig(
      current: current,
      config: config,
      committedVersion: committedVersion,
      completeHydration: () => _recovery.complete(intent),
    );
  }
}
""",
            "ui/flutter/lib/rules/runtime_mutation_action_coordinator.dart": """
class RuntimeMutationActionCoordinator {
  Future<void> save({
    required RuntimeConfigMutationAction action,
    required RuntimeMutationActiveChecker isActive,
    required RuntimeMutationWorkspaceProvider currentWorkspace,
    required RuntimeMutationUpdateApplier applyUpdate,
  }) async {
    await _runOperation(() async {
      final update = await action();
      if (update == null || !isActive()) return;
      final rebased = update.rebaseOnto(currentWorkspace());
      if (rebased == null) {
        update.completeHydration();
        return;
      }
      applyUpdate(rebased);
      rebased.completeHydration();
    });
  }
}
""",
            "ui/flutter/lib/home/home_controller_runtime_actions.dart": """
Future<void> _saveRuntimeConfigChange(action) {
  return _runtimeMutationAction.save(
    action: action,
    isActive: () => isActive,
    currentWorkspace: () => _workspace,
    applyUpdate: (update) => _commit(() {
      _workspace = update.workspace;
    }),
  );
}
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_runtime_mutation_workspace_owner_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/profile/profile_workspace_state.dart",
                "incomingProfileId != activeProfileId",
                "incomingProfileId == activeProfileId",
            ),
            (
                "ui/flutter/lib/profile/profile_workspace_state.dart",
                "currentProfileId != incomingProfileId",
                "currentProfileId == incomingProfileId",
            ),
            (
                "ui/flutter/lib/rules/runtime_mutation_state.dart",
                "required this.hydratedConfig",
                "this.hydratedConfig",
            ),
            (
                "ui/flutter/lib/rules/runtime_mutation_state.dart",
                "config.profileId != profileId",
                "config.profileId == profileId",
            ),
            (
                "ui/flutter/lib/rules/runtime_mutation_state.dart",
                "!config.stateVersion.covers(catalog.stateVersion)",
                "config.stateVersion.covers(catalog.stateVersion)",
            ),
            (
                "ui/flutter/lib/rules/runtime_mutation_state.dart",
                "!config.stateVersion.covers(currentRuntimeConfig.stateVersion)",
                "config.stateVersion.covers(currentRuntimeConfig.stateVersion)",
            ),
            (
                "ui/flutter/lib/rules/runtime_mutation_state.dart",
                "current.updateRuntimeConfig(hydratedConfig)",
                "workspace.updateRuntimeConfig(hydratedConfig)",
            ),
            (
                "ui/flutter/lib/rules/runtime_mutation_coordinator.dart",
                "_recovery.complete(intent);",
                "_recovery.pending;",
            ),
            (
                "ui/flutter/lib/rules/runtime_mutation_coordinator.dart",
                "return null;",
                "return staleUpdate;",
            ),
            (
                "ui/flutter/lib/rules/runtime_mutation_action_coordinator.dart",
                "update.rebaseOnto(currentWorkspace())",
                "update.rebaseOnto(staleWorkspace)",
            ),
            (
                "ui/flutter/lib/rules/runtime_mutation_action_coordinator.dart",
                "update.completeHydration();",
                "update.toString();",
            ),
            (
                "ui/flutter/lib/rules/runtime_mutation_action_coordinator.dart",
                "rebased.completeHydration();",
                "update.completeHydration();",
            ),
            (
                "ui/flutter/lib/home/home_controller_runtime_actions.dart",
                "currentWorkspace: () => _workspace",
                "currentWorkspace: () => staleWorkspace",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                self.assertIn(marker, mutated[relative])
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(details, (relative, marker))

    def test_runtime_mutation_result_preserves_newer_operation_owner(
        self,
    ) -> None:
        sources = {
            "ui/flutter/lib/rules/runtime_mutation_state.dart": """
class RuntimeConfigMutationSaveUpdate {
  const RuntimeConfigMutationSaveUpdate({
    required this.workspace,
    required this.hydratedConfig,
    required this.uiUpdate,
    required this.committedVersion,
    required this.completeHydration,
  });

  final Object workspace;
  final Object hydratedConfig;
  final RuntimeMutationUiUpdate uiUpdate;
  final Object committedVersion;
  final void Function() completeHydration;
}

class RuntimeMutationUiUpdate {
  const RuntimeMutationUiUpdate({
    required this.reloadAttempted,
    required this.notice,
    required this.tunnelAction,
  });

  final bool reloadAttempted;
  final Object? notice;
  final Object? tunnelAction;
}

RuntimeConfigMutationSaveUpdate runtimeMutationPreserveOperationUpdate({
  required RuntimeConfigMutationSaveUpdate result,
}) {
  final uiUpdate = result.uiUpdate;
  return RuntimeConfigMutationSaveUpdate(
    workspace: result.workspace,
    hydratedConfig: result.hydratedConfig,
    uiUpdate: RuntimeMutationUiUpdate(
      reloadAttempted: uiUpdate.reloadAttempted,
      notice: null,
      tunnelAction: uiUpdate.tunnelAction,
    ),
    committedVersion: result.committedVersion,
    completeHydration: result.completeHydration,
  );
}
""",
            "ui/flutter/lib/rules/"
            "runtime_mutation_action_coordinator.dart": """
typedef RuntimeMutationOperationProvider = UiOperationState Function();

class RuntimeMutationActionCoordinator {
  Future<void> save({
    required RuntimeConfigMutationAction action,
    required RuntimeMutationActiveChecker isActive,
    required RuntimeMutationWorkspaceProvider currentWorkspace,
    required RuntimeMutationOperationProvider currentOperation,
    required RuntimeMutationUpdateApplier applyUpdate,
    required RuntimeMutationNoticeDismissScheduler scheduleNoticeDismiss,
  }) async {
    await _runOperation(() async {
      final operationOwner = currentOperation();
      final update = await action();
      if (update == null || !isActive()) return;
      final rebased = update.rebaseOnto(currentWorkspace());
      if (rebased == null) {
        update.completeHydration();
        return;
      }
      final ownsOperation = identical(
        currentOperation(),
        operationOwner,
      );
      applyUpdate(
        ownsOperation
            ? rebased
            : runtimeMutationPreserveOperationUpdate(result: rebased),
      );
      rebased.completeHydration();
      if (ownsOperation && rebased.shouldDismissNotice) {
        scheduleNoticeDismiss();
      }
    });
  }
}
""",
            "ui/flutter/lib/home/home_controller_runtime_actions.dart": """
Future<void> _saveRuntimeConfigChange(action) {
  return _runtimeMutationAction.save(
    action: action,
    currentWorkspace: () => _workspace,
    currentOperation: () => _operation,
    applyUpdate: (update) => _commit(() {
      _workspace = update.workspace;
      _applyRuntimeMutationUiUpdate(update.uiUpdate);
    }),
    scheduleNoticeDismiss: _scheduleNoticeDismiss,
  );
}
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_runtime_mutation_operation_owner_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/rules/runtime_mutation_state.dart",
                "workspace: result.workspace,",
                "workspace: staleWorkspace,",
            ),
            (
                "ui/flutter/lib/rules/runtime_mutation_state.dart",
                "hydratedConfig: result.hydratedConfig,",
                "hydratedConfig: staleConfig,",
            ),
            (
                "ui/flutter/lib/rules/runtime_mutation_state.dart",
                "notice: null,",
                "notice: uiUpdate.notice,",
            ),
            (
                "ui/flutter/lib/rules/runtime_mutation_state.dart",
                "tunnelAction: uiUpdate.tunnelAction,",
                "tunnelAction: null,",
            ),
            (
                "ui/flutter/lib/rules/runtime_mutation_state.dart",
                "completeHydration: result.completeHydration,",
                "completeHydration: () {},",
            ),
            (
                "ui/flutter/lib/rules/"
                "runtime_mutation_action_coordinator.dart",
                "required RuntimeMutationOperationProvider currentOperation,",
                "RuntimeMutationOperationProvider? currentOperation,",
            ),
            (
                "ui/flutter/lib/rules/"
                "runtime_mutation_action_coordinator.dart",
                "final operationOwner = currentOperation();",
                "final operationOwner = currentOperation;",
            ),
            (
                "ui/flutter/lib/rules/"
                "runtime_mutation_action_coordinator.dart",
                "final update = await action();",
                "final update = action();",
            ),
            (
                "ui/flutter/lib/rules/"
                "runtime_mutation_action_coordinator.dart",
                "final ownsOperation = identical(",
                "final ownsOperation = true || identical(",
            ),
            (
                "ui/flutter/lib/rules/"
                "runtime_mutation_action_coordinator.dart",
                "        currentOperation(),\n"
                "        operationOwner,",
                "        staleOperation(),\n"
                "        operationOwner,",
            ),
            (
                "ui/flutter/lib/rules/"
                "runtime_mutation_action_coordinator.dart",
                "ownsOperation\n"
                "            ? rebased",
                "true\n"
                "            ? rebased",
            ),
            (
                "ui/flutter/lib/rules/"
                "runtime_mutation_action_coordinator.dart",
                "runtimeMutationPreserveOperationUpdate(result: rebased)",
                "rebased",
            ),
            (
                "ui/flutter/lib/rules/"
                "runtime_mutation_action_coordinator.dart",
                "rebased.completeHydration();",
                "update.completeHydration();",
            ),
            (
                "ui/flutter/lib/rules/"
                "runtime_mutation_action_coordinator.dart",
                "if (ownsOperation && rebased.shouldDismissNotice) {",
                "if (rebased.shouldDismissNotice) {",
            ),
            (
                "ui/flutter/lib/home/home_controller_runtime_actions.dart",
                "currentOperation: () => _operation,",
                "currentOperation: () => staleOperation,",
            ),
            (
                "ui/flutter/lib/home/home_controller_runtime_actions.dart",
                "_workspace = update.workspace;",
                "_workspace = staleWorkspace;",
            ),
            (
                "ui/flutter/lib/home/home_controller_runtime_actions.dart",
                "_applyRuntimeMutationUiUpdate(update.uiUpdate);",
                "_applyRuntimeMutationUiUpdate(staleUiUpdate);",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                self.assertIn(marker, mutated[relative])
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                self.assertTrue(check_sources(mutated))

    def test_runtime_mutation_commit_preserves_newer_operation_owner(
        self,
    ) -> None:
        sources = {
            "ui/flutter/lib/rules/runtime_mutation_coordinator.dart": """
typedef RuntimeMutationCommitObserver = void Function(
  RuntimeMutationCommit commit,
);

class RuntimeMutationCoordinator {
  Future<RuntimeConfigMutationSaveUpdate?> save({
    required RuntimeMutationIntent intent,
    required RuntimeMutationCommand mutation,
    RuntimeMutationCommitObserver? onCommitted,
  }) async {
    final commit = await mutation(null);
    _recovery.mutationCommitted(intent, commit);
    onCommitted?.call(commit);
    final config = await _hydrateRuntimeConfig(commit.profileId);
    return publish(config);
  }
}
""",
            "ui/flutter/lib/rules/"
            "runtime_rule_command_coordinator.dart": """
class RuntimeRuleCommandCoordinator {
  Future<Object?> updatePolicy({
    RuntimeMutationCommitObserver? onCommitted,
  }) {
    return _withProfile(onCommitted: onCommitted);
  }

  Future<Object?> upsertRule({
    RuntimeMutationCommitObserver? onCommitted,
  }) {
    return _withProfile(onCommitted: onCommitted);
  }

  Future<Object?> deleteRule({
    RuntimeMutationCommitObserver? onCommitted,
  }) {
    return _withProfile(onCommitted: onCommitted);
  }

  Future<Object?> clearAllDecisionCache({
    RuntimeMutationCommitObserver? onCommitted,
  }) {
    return _withProfile(onCommitted: onCommitted);
  }

  Future<Object?> clearDecisionCacheEntry({
    RuntimeMutationCommitObserver? onCommitted,
  }) {
    return _withProfile(onCommitted: onCommitted);
  }

  Future<Object?> restoreDecisionCache({
    RuntimeMutationCommitObserver? onCommitted,
  }) {
    return _withProfile(onCommitted: onCommitted);
  }

  Future<Object?> clearRuntimeDiagnostics({
    RuntimeMutationCommitObserver? onCommitted,
  }) {
    return _withProfile(onCommitted: onCommitted);
  }

  Future<Object?> _withProfile({
    RuntimeMutationCommitObserver? onCommitted,
  }) async {
    return _runtimeMutation.save(
      onCommitted: onCommitted,
    );
  }
}
""",
            "ui/flutter/lib/rules/"
            "runtime_mutation_action_coordinator.dart": """
typedef RuntimeConfigMutationAction = Future<Object?> Function(
  RuntimeMutationCommitObserver onCommitted,
);
typedef RuntimeMutationCommitApplier = void Function(
  RuntimeMutationCommit commit, {
  required bool ownsOperation,
});

class RuntimeMutationActionCoordinator {
  Future<void> save({
    required RuntimeConfigMutationAction action,
    required RuntimeMutationActiveChecker isActive,
    required RuntimeMutationOperationProvider currentOperation,
    required RuntimeMutationCommitApplier applyCommit,
  }) async {
    await _runOperation(() async {
      final operationOwner = currentOperation();
      final update = await action((commit) {
        if (!isActive()) {
          return;
        }
        applyCommit(
          commit,
          ownsOperation: identical(currentOperation(), operationOwner),
        );
      });
      publish(update);
    });
  }
}
""",
            "ui/flutter/lib/rules/runtime_rule_action_coordinator.dart": """
class RuntimeRuleActionCoordinator {
  void updatePolicy() => saveMutation(
    (onCommitted) => commands.updatePolicy(
      onCommitted: onCommitted,
    ),
  );
  void upsertRule() => saveMutation(
    (onCommitted) => commands.upsertRule(
      onCommitted: onCommitted,
    ),
  );
  void deleteRule() => saveMutation(
    (onCommitted) => commands.deleteRule(
      onCommitted: onCommitted,
    ),
  );
  void clearAllDecisionCache() => saveMutation(
    (onCommitted) => commands.clearAllDecisionCache(
      onCommitted: onCommitted,
    ),
  );
  void clearDecisionCacheEntry() => saveMutation(
    (onCommitted) => commands.clearDecisionCacheEntry(
      onCommitted: onCommitted,
    ),
  );
  void restoreDecisionCache() => saveMutation(
    (onCommitted) => commands.restoreDecisionCache(
      onCommitted: onCommitted,
    ),
  );
  void clearRuntimeDiagnostics() => saveMutation(
    (onCommitted) => commands.clearRuntimeDiagnostics(
      onCommitted: onCommitted,
    ),
  );
  void saveReviewedDraft() => saveMutation(
    (onCommitted) => commands.upsertRule(
      draft: reviewedDraft,
      onCommitted: (commit) {
        committed = true;
        onCommitted(commit);
      },
    ),
  );
}
""",
            "ui/flutter/lib/home/home_controller_runtime_actions.dart": """
Future<void> _saveRuntimeConfigChange(action) {
  return _runtimeMutationAction.save(
    action: action,
    currentOperation: () => _operation,
    applyCommit: _recordRuntimeCommit,
  );
}
""",
            "ui/flutter/lib/home/home_controller_tunnel_actions.dart": """
void _recordRuntimeCommit(
  RuntimeMutationCommit commit, {
  required bool ownsOperation,
}) {
  _commit(() {
    _runtimeApplyTracker.committed(commit.stateVersion);
    _runtimeApplyPresentation = runtimeApplyPresentation(
      committedVersion: _runtimeApplyTracker.committedVersion,
    );
    if (ownsOperation) {
      _operation = _operation.showNotice(
        const UiMessage(UiMessageKind.runtimeApplyCommitted),
      );
    }
    _startStatusPolling(
      reason: TunnelStatusPollReason.runtimeApply,
    );
  });
}
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in (
                        check_runtime_mutation_commit_operation_owner_boundary(
                            repository
                        )
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/rules/runtime_mutation_coordinator.dart",
                "class RuntimeMutationCoordinator {",
                "class RuntimeMutationCoordinator {\n"
                "  final Object? _onCommitted = null;",
            ),
            (
                "ui/flutter/lib/rules/runtime_mutation_coordinator.dart",
                "onCommitted?.call(commit);",
                "staleObserver?.call(commit);",
            ),
            (
                "ui/flutter/lib/rules/"
                "runtime_rule_command_coordinator.dart",
                "return _withProfile(onCommitted: onCommitted);",
                "return _withProfile(onCommitted: null);",
            ),
            (
                "ui/flutter/lib/rules/"
                "runtime_mutation_action_coordinator.dart",
                "RuntimeMutationCommitObserver onCommitted",
                "Object onCommitted",
            ),
            (
                "ui/flutter/lib/rules/"
                "runtime_mutation_action_coordinator.dart",
                "if (!isActive()) {",
                "if (false) {",
            ),
            (
                "ui/flutter/lib/rules/"
                "runtime_mutation_action_coordinator.dart",
                "ownsOperation: identical(currentOperation(), operationOwner)",
                "ownsOperation: true",
            ),
            (
                "ui/flutter/lib/rules/runtime_rule_action_coordinator.dart",
                "onCommitted: onCommitted,",
                "onCommitted: null,",
            ),
            (
                "ui/flutter/lib/rules/runtime_rule_action_coordinator.dart",
                "onCommitted(commit);",
                "// onCommitted(commit);\n        staleObserver(commit);",
            ),
            (
                "ui/flutter/lib/rules/runtime_rule_action_coordinator.dart",
                "onCommitted(commit);",
                "onCommitted(staleCommit);",
            ),
            (
                "ui/flutter/lib/home/home_controller_runtime_actions.dart",
                "applyCommit: _recordRuntimeCommit,",
                "applyCommit: _recordStaleRuntimeCommit,",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "if (ownsOperation) {",
                "if (true) {",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "_runtimeApplyTracker.committed(commit.stateVersion);",
                "_runtimeApplyTracker.discarded(commit.stateVersion);",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "_startStatusPolling(",
                "_startStatusPollingIfOwned(",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                self.assertIn(marker, mutated[relative])
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                self.assertTrue(check_sources(mutated))

    def test_runtime_apply_status_preserves_exact_operation_owner(
        self,
    ) -> None:
        sources = {
            "ui/flutter/lib/home/home_controller.dart": """
class HomeController {
  final _operationCoordinator = AppOperationCoordinator();
  UiOperationState? _runtimeApplyOperationOwner;
  final Set<int> _activeOperations = <int>{};
  int _nextOperationId = 0;
  bool _disposed = false;

  UiOperationState get _operation => _operationCoordinator.state;

  set _operation(UiOperationState value) {
    if (!identical(_operationCoordinator.state, value)) {
      _runtimeApplyOperationOwner = null;
    }
    _replaceOperation(value);
  }

  void _replaceOperation(UiOperationState value) {
    _operationCoordinator.replaceState(value);
  }

  bool get _ownsRuntimeApplyOperation => identical(
        _runtimeApplyOperationOwner,
        _operation,
      );

  void _claimRuntimeApplyOperation(UiOperationState value) {
    _replaceOperation(value);
    _runtimeApplyOperationOwner = _operation;
  }

  void _releaseRuntimeApplyOperationOwner() {
    _runtimeApplyOperationOwner = null;
  }

  bool _replaceRuntimeApplyOwnedOperation(
    UiOperationState value, {
    required bool retainOwner,
  }) {
    if (!_ownsRuntimeApplyOperation) {
      _runtimeApplyOperationOwner = null;
      return false;
    }
    _replaceOperation(value);
    _runtimeApplyOperationOwner = retainOwner ? _operation : null;
    return true;
  }

  void _replaceOperationPreservingRuntimeApplyOwner(
    UiOperationState value,
  ) {
    final preserveOwner = _ownsRuntimeApplyOperation;
    _replaceOperation(value);
    _runtimeApplyOperationOwner = preserveOwner ? _operation : null;
  }

  Future<void> runOperation(
    Future<void> Function() action, {
    String busyPhase = 'action',
    bool Function()? shouldReportError,
  }) async {
    final operationId = ++_nextOperationId;
    _activeOperations.add(operationId);
    _operation = _operation.begin(busyPhase: busyPhase);
    try {
      await action();
    } catch (error) {
      if (!_disposed &&
          operationId == _nextOperationId &&
          (shouldReportError?.call() ?? true)) {
        _operation = _operation.showBridgeError(error);
      }
    } finally {
      _activeOperations.remove(operationId);
      if (!_disposed && _activeOperations.isEmpty) {
        _replaceOperationPreservingRuntimeApplyOwner(
          _operation.complete(),
        );
      }
    }
  }

  void dispose() {
    _disposed = true;
    _runtimeApplyOperationOwner = null;
  }
}
""",
            "ui/flutter/lib/home/home_controller_profile_actions.dart": """
void scheduledFailure(Object error) {
  if (identical(_operation, operationOwner)) {
    _operation = _operation.showBridgeError(error);
  }
}
void hydrationFailure(Object error) {
  if (identical(_operation, operationOwner)) {
    _operation = _operation.showBridgeError(error);
  }
}
""",
            "ui/flutter/lib/home/home_controller_runtime_actions.dart": """
void _applyRuntimeMutationUiUpdate(RuntimeMutationUiUpdate update) {
  final tunnelAction = update.tunnelAction;
  if (tunnelAction != null) {
    _applyTunnelActionState(tunnelAction);
  }
  final notice = update.notice;
  if (notice != null) {
    final next = _operation.showNotice(notice);
    if (notice.kind == UiMessageKind.runtimeApplyCommitted) {
      _claimRuntimeApplyOperation(next);
    } else {
      _operation = next;
    }
  }
}
""",
            "ui/flutter/lib/home/home_controller_tunnel_actions.dart": """
void _applyTunnelActionState(TunnelActionStateUpdate update, {Object? runtimeApplyReadOwner,}) {
  _tunnelStatus = update.status;
  _observeRuntimeApply(update.status, readCommitOwner: runtimeApplyReadOwner,);
}

void _recordRuntimeCommit(
  RuntimeMutationCommit commit, {
  required bool ownsOperation,
}) {
  _commit(() {
    _releaseRuntimeApplyOperationOwner();
    _runtimeApplyTracker.committed(commit.stateVersion);
    _runtimeApplyPresentation = runtimeApplyPresentation(
      outcome: _tunnelStatus.lifecycle.artifactApply,
      committedVersion: _runtimeApplyTracker.committedVersion,
    );
    if (ownsOperation) {
      _claimRuntimeApplyOperation(
        _operation.showNotice(
          const UiMessage(UiMessageKind.runtimeApplyCommitted),
        ),
      );
    }
    _startStatusPolling(
      reason: TunnelStatusPollReason.runtimeApply,
    );
  });
}

void _observeRuntimeApply(TunnelStatusView status, {Object? readCommitOwner,}) {
  final previous = _runtimeApplyPresentation;
  final next = _runtimeApplyTracker.observe(status.lifecycle.artifactApply, status: status, readCommitOwner: readCommitOwner,);
  _runtimeApplyPresentation = next;
  if (next.shouldPoll) {
    _startStatusPolling();
  } else {
    _stopStatusPolling();
  }
  if (next.state == previous.state) {
    return;
  }
  switch (next.state) {
    case RuntimeApplyPresentationState.idle:
    case RuntimeApplyPresentationState.committed:
      return;
    case RuntimeApplyPresentationState.pending:
      _replaceRuntimeApplyOwnedOperation(
        _operation.showNotice(const UiMessage(UiMessageKind.runtimeApplyPending)),
        retainOwner: true,
      );
      return;
    case RuntimeApplyPresentationState.notRequired:
      if (!_ownsRuntimeApplyOperation) {
        _releaseRuntimeApplyOperationOwner();
        return;
      }
      _replaceRuntimeApplyOwnedOperation(
        _operation.showNotice(const UiMessage(UiMessageKind.runtimeApplyNotRequired)),
        retainOwner: false,
      );
      return;
    case RuntimeApplyPresentationState.applied:
      if (!_ownsRuntimeApplyOperation) {
        _releaseRuntimeApplyOperationOwner();
        return;
      }
      _replaceRuntimeApplyOwnedOperation(
        _operation.showNotice(const UiMessage(UiMessageKind.runtimeApplyApplied)),
        retainOwner: false,
      );
      return;
    case RuntimeApplyPresentationState.failed:
      _replaceRuntimeApplyOwnedOperation(
        _operation.showError(UiMessage(UiMessageKind.runtimeApplyFailed, next.error)),
        retainOwner: false,
      );
      return;
  }
}
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_runtime_apply_operation_owner_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/home/home_controller.dart",
                "_replaceOperation(value);",
                "_operationCoordinator.replaceState(value);",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                "_operation = _operation.showBridgeError(error);",
                "_operation = _operation.showBridgeError(error);"
                " _replaceOperation(other);",
            ),
            (
                "ui/flutter/lib/home/home_controller.dart",
                "UiOperationState? _runtimeApplyOperationOwner;",
                "Object? staleRuntimeApplyOwner;",
            ),
            (
                "ui/flutter/lib/home/home_controller.dart",
                "if (!identical(_operationCoordinator.state, value)) {",
                "if (false) {",
            ),
            (
                "ui/flutter/lib/home/home_controller.dart",
                "_runtimeApplyOperationOwner = _operation;",
                "_runtimeApplyOperationOwner = null;",
            ),
            (
                "ui/flutter/lib/home/home_controller.dart",
                "if (!_ownsRuntimeApplyOperation) {",
                "if (false) {",
            ),
            (
                "ui/flutter/lib/home/home_controller.dart",
                "_runtimeApplyOperationOwner = retainOwner ? _operation : null;",
                "_runtimeApplyOperationOwner = _operation;",
            ),
            (
                "ui/flutter/lib/home/home_controller.dart",
                "final preserveOwner = _ownsRuntimeApplyOperation;",
                "final preserveOwner = false;",
            ),
            (
                "ui/flutter/lib/home/home_controller.dart",
                "_operation = _operation.begin(busyPhase: busyPhase);",
                "_operationCoordinator.begin(busyPhase: busyPhase);",
            ),
            (
                "ui/flutter/lib/home/home_controller.dart",
                "_operation = _operation.showBridgeError(error);",
                "_operationCoordinator.showBridgeError(error);",
            ),
            (
                "ui/flutter/lib/home/home_controller.dart",
                "_replaceOperationPreservingRuntimeApplyOwner(\n"
                "          _operation.complete(),\n"
                "        );",
                "_operationCoordinator.complete();",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                "_operation = _operation.showBridgeError(error);",
                "_operationCoordinator.showBridgeError(error);",
            ),
            (
                "ui/flutter/lib/home/home_controller_runtime_actions.dart",
                "_claimRuntimeApplyOperation(next);",
                "_operation = next;",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "_releaseRuntimeApplyOperationOwner();",
                "_runtimeApplyOperationOwner = staleOwner;",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "_runtimeApplyTracker.committed(commit.stateVersion);",
                "_runtimeApplyTracker.discarded(commit.stateVersion);",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "_claimRuntimeApplyOperation(",
                "_replaceUnownedOperation(",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "final next = _runtimeApplyTracker.observe(status.lifecycle.artifactApply, status: status, readCommitOwner: readCommitOwner,);",
                "final next = stalePresentation;",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "if (next.shouldPoll) {",
                "if (false) {",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "_replaceRuntimeApplyOwnedOperation(",
                "_replaceUnownedOperation(",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "retainOwner: true,",
                "retainOwner: false,",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "retainOwner: false,",
                "retainOwner: true,",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "readCommitOwner: runtimeApplyReadOwner,",
                "readCommitOwner: null,",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "final previous = _runtimeApplyPresentation;",
                "if (!_ownsRuntimeApplyOperation) { return; } final previous = _runtimeApplyPresentation;",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "case RuntimeApplyPresentationState.notRequired:\n      if (!_ownsRuntimeApplyOperation) {",
                "case RuntimeApplyPresentationState.notRequired:\n      if (false) {",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "_replaceRuntimeApplyOwnedOperation(\n        _operation.showNotice(const UiMessage(UiMessageKind.runtimeApplyNotRequired))",
                "_replaceUnownedOperation(\n        _operation.showNotice(const UiMessage(UiMessageKind.runtimeApplyNotRequired))",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "case RuntimeApplyPresentationState.committed:\n      return;",
                "case RuntimeApplyPresentationState.committed:\n      _claimRuntimeApplyOperation(_operation.showNotice(const UiMessage(UiMessageKind.runtimeApplyCommitted)));\n      return;",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "_replaceRuntimeApplyOwnedOperation(\n        _operation.showNotice(const UiMessage(UiMessageKind.runtimeApplyNotRequired)),\n        retainOwner: false,\n      );\n      return;",
                "_replaceRuntimeApplyOwnedOperation(\n        _operation.showNotice(const UiMessage(UiMessageKind.runtimeApplyApplied)),\n        retainOwner: false,\n      );\n      final expectedKind = UiMessageKind.runtimeApplyNotRequired;\n      return;",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                self.assertIn(marker, mutated[relative])
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                self.assertTrue(check_sources(mutated))

    def test_diagnostic_path_probe_requires_immutable_typed_candidate(
        self,
    ) -> None:
        good_sources = {
            "ui/flutter/lib/bridge/models/diagnostic_models.dart": """
class PathProbeResultView {
  PathProbeResultView({
    required List<PathProbeItemView> results,
  }) : results = List<PathProbeItemView>.unmodifiable(results);
}
""",
            "ui/flutter/lib/diagnostics/diagnostic_export.dart": """
final class DiagnosticFlutterPathProbeCandidateV1 {
  factory DiagnosticFlutterPathProbeCandidateV1.fromResult(
    PathProbeResultView result,
  ) => value;
}
Future<void> buildDiagnosticExportBundle({
  DiagnosticFlutterPathProbeCandidateV1? pathProbe,
}) async {
  final capture = bind(
    pathProbeResult: pathProbe?.result,
  );
}
""",
            "ui/flutter/lib/diagnostics/diagnostic_export_action_coordinator.dart": """
typedef DiagnosticExportRunner = Future<void> Function({
  required DiagnosticFlutterPathProbeCandidateV1? pathProbe,
});
Future<void> export() async {
  final currentPathProbeResultSnapshot = currentPathProbeResult();
  final pathProbeSnapshot =
      DiagnosticFlutterPathProbeCandidateV1.fromResult(
    currentPathProbeResultSnapshot,
  );
  applyStart(update);
  await run(
    pathProbe: pathProbeSnapshot,
  );
}
""",
            "ui/flutter/lib/diagnostics/diagnostic_export_coordinator.dart": """
Future<void> export({
  DiagnosticFlutterPathProbeCandidateV1? pathProbe,
}) async {
  await build(
    pathProbe: pathProbe,
  );
}
""",
        }

        def check_sources(sources: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in sources.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_path_probe_owner_boundary(repository)
                ]

        self.assertEqual(check_sources(good_sources), [])

        mutable_model = dict(good_sources)
        mutable_model["ui/flutter/lib/bridge/models/diagnostic_models.dart"] = (
            mutable_model[
                "ui/flutter/lib/bridge/models/diagnostic_models.dart"
            ].replace(
                "List<PathProbeItemView>.unmodifiable(results)",
                "results",
            )
        )
        self.assertTrue(
            any(
                "path probe exact-owner invariant is missing" in item
                for item in check_sources(mutable_model)
            )
        )

        raw_action = dict(good_sources)
        raw_action[
            "ui/flutter/lib/diagnostics/diagnostic_export_action_coordinator.dart"
        ] = raw_action[
            "ui/flutter/lib/diagnostics/diagnostic_export_action_coordinator.dart"
        ].replace(
            "required DiagnosticFlutterPathProbeCandidateV1? pathProbe,",
            "required PathProbeResultView? pathProbe,",
        )
        self.assertTrue(
            any(
                "path probe exact-owner invariant is missing" in item
                for item in check_sources(raw_action)
            )
        )

        delayed_freeze = dict(good_sources)
        action_path = (
            "ui/flutter/lib/diagnostics/diagnostic_export_action_coordinator.dart"
        )
        delayed_freeze[action_path] = delayed_freeze[action_path].replace(
            "  final pathProbeSnapshot =\n"
            "      DiagnosticFlutterPathProbeCandidateV1.fromResult(\n"
            "    currentPathProbeResultSnapshot,\n"
            "  );\n"
            "  applyStart(update);\n",
            "  applyStart(update);\n"
            "  final pathProbeSnapshot =\n"
            "      DiagnosticFlutterPathProbeCandidateV1.fromResult(\n"
            "    currentPathProbeResultSnapshot,\n"
            "  );\n",
        )
        details = check_sources(delayed_freeze)
        self.assertTrue(
            any("freeze before export start listeners" in item for item in details)
        )

        raw_bundle = dict(good_sources)
        raw_bundle["ui/flutter/lib/diagnostics/diagnostic_export.dart"] = (
            raw_bundle["ui/flutter/lib/diagnostics/diagnostic_export.dart"].replace(
                "pathProbeResult: pathProbe?.result,",
                "pathProbeResult: pathProbe,",
            )
        )
        self.assertTrue(
            any(
                "path probe exact-owner invariant is missing" in item
                for item in check_sources(raw_bundle)
            )
        )

        raw_coordinator = dict(good_sources)
        coordinator_path = (
            "ui/flutter/lib/diagnostics/diagnostic_export_coordinator.dart"
        )
        raw_coordinator[coordinator_path] = raw_coordinator[
            coordinator_path
        ].replace(
            "DiagnosticFlutterPathProbeCandidateV1? pathProbe,",
            "PathProbeResultView? pathProbe,",
        )
        self.assertTrue(
            any(
                "path probe exact-owner invariant is missing" in item
                for item in check_sources(raw_coordinator)
            )
        )

    def test_runtime_config_snapshot_is_recursively_immutable(self) -> None:
        source = """
class RuntimeConfigView {
  RuntimeConfigView({
    required List<PathRefView> availablePaths,
    required List<RuleOverlayView> ruleOverlays,
    required List<DecisionCacheView> decisionCache,
    required List<RuntimeObservationView> observations,
    required List<MetricSampleView> metricSamples,
    List<RuntimeChangeView> changeHistory = const [],
  })  : availablePaths = List<PathRefView>.unmodifiable(availablePaths),
        ruleOverlays = List<RuleOverlayView>.unmodifiable(ruleOverlays),
        decisionCache = List<DecisionCacheView>.unmodifiable(decisionCache),
        observations = List<RuntimeObservationView>.unmodifiable(observations),
        metricSamples = List<MetricSampleView>.unmodifiable(metricSamples),
        changeHistory = List<RuntimeChangeView>.unmodifiable(changeHistory);
}
class RuntimePolicyView {
  RuntimePolicyView({
    required List<PathRefView> candidatePaths,
  }) : candidatePaths = List<PathRefView>.unmodifiable(candidatePaths);
}
class RuleOverlayView {
  RuleOverlayView({
    required List<PathRefView> candidatePaths,
  }) : candidatePaths = List<PathRefView>.unmodifiable(candidatePaths);
}
class RuntimeObservationView {
  RuntimeObservationView({
    required List<String> chain,
  }) : chain = List<String>.unmodifiable(chain);
}
class RuntimeChangeView {
  RuntimeChangeView({
    List<MetricSampleView> previousMetricSamples = const [],
  }) : previousMetricSamples =
            List<MetricSampleView>.unmodifiable(previousMetricSamples);
}
"""

        def check_source(current: str) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                path = (
                    repository
                    / "ui/flutter/lib/bridge/models/runtime_models.dart"
                )
                path.parent.mkdir(parents=True)
                path.write_text(current, encoding="utf-8")
                return [
                    item.detail
                    for item in check_runtime_config_snapshot_immutability(
                        repository
                    )
                ]

        self.assertEqual(check_source(source), [])

        mutations = {
            "availablePaths = List<PathRefView>.unmodifiable(availablePaths)":
                "availablePaths = availablePaths",
            "ruleOverlays = List<RuleOverlayView>.unmodifiable(ruleOverlays)":
                "ruleOverlays = ruleOverlays",
            "decisionCache = List<DecisionCacheView>.unmodifiable(decisionCache)":
                "decisionCache = decisionCache",
            "observations = List<RuntimeObservationView>.unmodifiable(observations)":
                "observations = observations",
            "metricSamples = List<MetricSampleView>.unmodifiable(metricSamples)":
                "metricSamples = metricSamples",
            "changeHistory = List<RuntimeChangeView>.unmodifiable(changeHistory)":
                "changeHistory = changeHistory",
            "candidatePaths = List<PathRefView>.unmodifiable(candidatePaths)":
                "candidatePaths = candidatePaths",
            "chain = List<String>.unmodifiable(chain)": "chain = chain",
            "previousMetricSamples =\n"
            "            List<MetricSampleView>.unmodifiable(previousMetricSamples)":
                "previousMetricSamples = previousMetricSamples",
        }
        for marker, replacement in mutations.items():
            with self.subTest(marker=marker):
                details = check_source(source.replace(marker, replacement))
                self.assertTrue(
                    any(
                        "runtime snapshot immutability invariant is missing"
                        in item
                        for item in details
                    )
                )

    def test_host_diagnostics_snapshot_is_recursively_immutable(self) -> None:
        model_source = """
final class AndroidDeviceDiagnosticsView {
  AndroidDeviceDiagnosticsView(Iterable<String> supportedAbis)
      : supportedAbis = List<String>.unmodifiable(supportedAbis);
}
final class AndroidVpnExactRouteDiagnosticsView {
  AndroidVpnExactRouteDiagnosticsView(Iterable<String> dnsServers)
      : dnsServers = List<String>.unmodifiable(dnsServers);
}
final class AndroidVpnDataPlaneDiagnosticsView {
  AndroidVpnDataPlaneDiagnosticsView(
    Iterable<String> publishedSystemDnsServers,
  ) : publishedSystemDnsServers =
           List<String>.unmodifiable(publishedSystemDnsServers);
}
final class AndroidHostDiagnosticsView {
  AndroidHostDiagnosticsView(
    Iterable<AndroidApplicationExitInfoView> recentApplicationExits,
  ) : recentApplicationExits =
           List<AndroidApplicationExitInfoView>.unmodifiable(
             recentApplicationExits,
           );
}
final class HostDiagnosticsView {
  HostDiagnosticsView(
    Iterable<HostDiagnosticCollectionIssueView> collectionIssues,
  ) : collectionIssues =
           List<HostDiagnosticCollectionIssueView>.unmodifiable(
             collectionIssues,
           );
}
"""
        adapter_source = """
HostDiagnosticsView adapt(diagnostics, android, value) => HostDiagnosticsView(
  collectionIssues:
      diagnostics.collectionIssues.map(_hostDiagnosticCollectionIssue),
  supportedAbis: android.device.supportedAbis,
  recentApplicationExits: android.recentApplicationExits.map(convertExit),
  publishedSystemDnsServers: value.publishedSystemDnsServers,
  dnsServers: value.dnsServers,
);
"""

        def check_sources(
            current_model: str,
            current_adapter: str,
        ) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                model_path = (
                    repository
                    / "ui/flutter/lib/bridge/models/"
                    "host_diagnostics_models.dart"
                )
                model_path.parent.mkdir(parents=True)
                model_path.write_text(current_model, encoding="utf-8")
                adapter_path = (
                    repository
                    / "ui/flutter/lib/bridge/control_v1_adapters.dart"
                )
                adapter_path.parent.mkdir(parents=True, exist_ok=True)
                adapter_path.write_text(current_adapter, encoding="utf-8")
                return [
                    item.detail
                    for item in check_host_diagnostics_snapshot_immutability(
                        repository
                    )
                ]

        self.assertEqual(check_sources(model_source, adapter_source), [])

        model_mutations = {
            "supportedAbis = List<String>.unmodifiable(supportedAbis)":
                "supportedAbis = supportedAbis",
            "dnsServers = List<String>.unmodifiable(dnsServers)":
                "dnsServers = dnsServers",
            "publishedSystemDnsServers =\n"
            "           List<String>.unmodifiable(publishedSystemDnsServers)":
                "publishedSystemDnsServers = publishedSystemDnsServers",
            "recentApplicationExits =\n"
            "           List<AndroidApplicationExitInfoView>.unmodifiable(\n"
            "             recentApplicationExits,\n"
            "           )":
                "recentApplicationExits = recentApplicationExits",
            "collectionIssues =\n"
            "           List<HostDiagnosticCollectionIssueView>.unmodifiable(\n"
            "             collectionIssues,\n"
            "           )":
                "collectionIssues = collectionIssues",
        }
        for marker, replacement in model_mutations.items():
            with self.subTest(model_marker=marker):
                details = check_sources(
                    model_source.replace(marker, replacement),
                    adapter_source,
                )
                self.assertTrue(
                    any(
                        "Host diagnostics snapshot immutability invariant "
                        "is missing"
                        in item
                        for item in details
                    )
                )

        adapter_mutations = {
            "diagnostics.collectionIssues.map(":
                "List.unmodifiable(diagnostics.collectionIssues.map(",
            "android.device.supportedAbis":
                "List.unmodifiable(android.device.supportedAbis)",
            "android.recentApplicationExits.map(":
                "List.unmodifiable(android.recentApplicationExits.map(",
            "value.publishedSystemDnsServers":
                "List.unmodifiable(value.publishedSystemDnsServers)",
            "value.dnsServers": "List.unmodifiable(value.dnsServers)",
        }
        for marker, replacement in adapter_mutations.items():
            with self.subTest(adapter_marker=marker):
                details = check_sources(
                    model_source,
                    adapter_source.replace(marker, replacement),
                )
                self.assertTrue(
                    any(
                        "Host diagnostics adapter must delegate snapshot "
                        "ownership"
                        in item
                        for item in details
                    )
                )

    def test_host_diagnostics_result_stays_on_latest_active_owner(self) -> None:
        sources = {
            "ui/flutter/lib/diagnostics/"
            "host_diagnostics_sync_coordinator.dart": """
typedef HostDiagnosticsSnapshotApplier = void Function(
  HostDiagnosticsView? diagnostics,
);

final class HostDiagnosticsSyncCoordinator {
  int _generation = 0;

  Future<void> sync({
    required loadDiagnostics,
    required bool Function() isActive,
    required HostDiagnosticsSnapshotApplier applySnapshot,
  }) async {
    final generation = ++_generation;
    late final HostDiagnosticsView diagnostics;
    try {
      diagnostics = await loadDiagnostics();
    } catch (_) {
      if (_accepts(generation, isActive)) {
        applySnapshot(null);
      }
      return;
    }
    if (_accepts(generation, isActive)) {
      applySnapshot(diagnostics);
    }
  }

  bool _accepts(int generation, bool Function() isActive) =>
      isActive() && generation == _generation;
}
""",
            "ui/flutter/lib/home/home_controller.dart": """
class HomeController {
  final _hostDiagnosticsSync = HostDiagnosticsSyncCoordinator();
}
""",
            "ui/flutter/lib/home/home_controller_tunnel_actions.dart": """
Future<void> syncHostDiagnostics() {
  return _hostDiagnosticsSync.sync(
    loadDiagnostics: _bridge.hostDiagnostics,
    isActive: () => isActive,
    applySnapshot: (diagnostics) =>
        _commit(() => _hostDiagnostics = diagnostics),
  );
}
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_host_diagnostics_result_owner_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/diagnostics/"
                "host_diagnostics_sync_coordinator.dart",
                "HostDiagnosticsView? diagnostics,",
                "HostDiagnosticsView diagnostics,",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "host_diagnostics_sync_coordinator.dart",
                "int _generation = 0;",
                "int _generation;",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "host_diagnostics_sync_coordinator.dart",
                "final generation = ++_generation;",
                "final generation = _generation;",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "host_diagnostics_sync_coordinator.dart",
                "diagnostics = await loadDiagnostics();",
                "diagnostics = await loadCachedDiagnostics();",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "host_diagnostics_sync_coordinator.dart",
                "applySnapshot(null);",
                "return;",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "host_diagnostics_sync_coordinator.dart",
                "    if (_accepts(generation, isActive)) {\n"
                "      applySnapshot(diagnostics);",
                "    if (isActive()) {\n"
                "      applySnapshot(diagnostics);",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "host_diagnostics_sync_coordinator.dart",
                "generation == _generation;",
                "generation <= _generation;",
            ),
            (
                "ui/flutter/lib/home/home_controller.dart",
                "final _hostDiagnosticsSync = "
                "HostDiagnosticsSyncCoordinator();",
                "HostDiagnosticsSyncCoordinator get _hostDiagnosticsSync => "
                "HostDiagnosticsSyncCoordinator();",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "loadDiagnostics: _bridge.hostDiagnostics,",
                "loadDiagnostics: _bridge.cachedHostDiagnostics,",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "isActive: () => isActive,",
                "isActive: () => true,",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "_hostDiagnostics = diagnostics",
                "_hostDiagnostics ??= diagnostics",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                self.assertIn(marker, mutated[relative])
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any("Host diagnostics" in item for item in details),
                    details,
                )

    def test_tunnel_status_effect_owns_startup_timeout_snapshot(self) -> None:
        good_source = """
class TunnelStatusEffect {
  const TunnelStatusEffect._({
    required this.kind,
    required this.startupTimeoutKinds,
    required this.startupAttemptKey,
  });
  TunnelStatusEffect.poll({
    required Set<TunnelStartupTimeoutKind> startupTimeoutKinds,
    required String startupAttemptKey,
  }) : this._(
          kind: TunnelStatusEffectKind.poll,
          startupTimeoutKinds:
              Set<TunnelStartupTimeoutKind>.unmodifiable(startupTimeoutKinds),
          startupAttemptKey: startupAttemptKey,
        );
  const TunnelStatusEffect.settled()
      : this._(
          kind: TunnelStatusEffectKind.settled,
          startupTimeoutKinds: const {},
          startupAttemptKey: '',
        );
}
"""

        def check_source(source: str) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                path = (
                    repository
                    / "ui/flutter/lib/diagnostics/tunnel_lifecycle.dart"
                )
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_tunnel_status_effect_snapshot_immutability(
                        repository
                    )
                ]

        self.assertEqual(check_source(good_source), [])

        mutations = (
            (
                "const TunnelStatusEffect._({",
                "const TunnelStatusEffect({",
            ),
            (
                "TunnelStatusEffect.poll({",
                "const TunnelStatusEffect.poll({",
            ),
            (
                "Set<TunnelStartupTimeoutKind>.unmodifiable("
                "startupTimeoutKinds)",
                "startupTimeoutKinds",
            ),
            (
                "startupTimeoutKinds: const {}",
                "startupTimeoutKinds: mutableTimeoutKinds",
            ),
        )
        for marker, replacement in mutations:
            with self.subTest(marker=marker):
                details = check_source(
                    good_source.replace(marker, replacement, 1),
                )
                self.assertTrue(
                    any(
                        "Tunnel status effect" in item
                        or "Tunnel polling effect" in item
                        for item in details
                    )
                )

    def test_profile_import_preview_owns_duplicate_match_snapshot(self) -> None:
        good_source = """
class ProfileImportPreviewResult {
  ProfileImportPreviewResult({
    required Iterable<ProfileSummaryView> exactContentMatches,
  }) : exactContentMatches =
          List<ProfileSummaryView>.unmodifiable(exactContentMatches);
}
class ProfileImportCoordinator {
  Future<ProfileImportPreviewResult> preview(draft) async {
    return ProfileImportPreviewResult(
      exactContentMatches: exactContentProfileMatches(
        importedProfile: profile,
        profileList: profileList,
      ),
    );
  }
}
"""

        def check_source(source: str) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                path = (
                    repository
                    / "ui/flutter/lib/profile/profile_import_coordinator.dart"
                )
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_profile_import_preview_snapshot_immutability(
                        repository
                    )
                ]

        self.assertEqual(check_source(good_source), [])

        mutations = (
            (
                "ProfileImportPreviewResult({",
                "const ProfileImportPreviewResult({",
            ),
            (
                "required Iterable<ProfileSummaryView> exactContentMatches",
                "required List<ProfileSummaryView> exactContentMatches",
            ),
            (
                "List<ProfileSummaryView>.unmodifiable(exactContentMatches)",
                "exactContentMatches",
            ),
            (
                "exactContentMatches: exactContentProfileMatches(",
                "exactContentMatches: List.unmodifiable("
                "exactContentProfileMatches(",
            ),
        )
        for marker, replacement in mutations:
            with self.subTest(marker=marker):
                details = check_source(
                    good_source.replace(marker, replacement, 1),
                )
                self.assertTrue(
                    any("Profile import" in item for item in details)
                )

    def test_profile_import_preview_revalidates_fresh_catalog_owner(
        self,
    ) -> None:
        sources = {
            "ui/flutter/lib/profile/profile_import_coordinator.dart": """
final class ProfileImportCatalogOwner {
  factory ProfileImportCatalogOwner.capture(catalog) {
    return ProfileImportCatalogOwner(
      stateVersion: catalog.stateVersion,
      activeProfileId: catalog.activeProfileId,
    );
  }
  bool matches(catalog) =>
      catalog.stateVersion == stateVersion &&
      catalog.activeProfileId == activeProfileId;
}
class ProfileImportPreviewResult {
  ProfileImportPreviewResult({required this.catalogOwner});
}
class ProfileImportCoordinator {
  Future<ProfileImportPreviewResult> preview(draft) async {
    return ProfileImportPreviewResult(
      catalogOwner: ProfileImportCatalogOwner.capture(profileList),
    );
  }
  Future<bool> catalogOwnerIsCurrent(owner) async {
    final current = await _listProfiles();
    return owner.matches(current);
  }
}
""",
            "ui/flutter/lib/profile/"
            "profile_import_action_coordinator.dart": """
class ProfileImportActionCoordinator {
  Future<void> previewAndSave(parsed) async {
    final decision = await confirmPreview(parsed);
    if (decision is ProfileImportUseExistingDecision) {
      final matches = parsed.exactContentMatches
          .where((summary) => summary.id == decision.profileId)
          .toList();
      if (matches.length != 1) {
        throw StateError('bad target');
      }
      await _runOperation(() async {
        if (!await _profileImport.catalogOwnerIsCurrent(
          parsed.catalogOwner,
        )) {
          return;
        }
        await useExistingProfile(matches.single);
      });
      return;
    }
    if (decision is! ProfileImportSaveDecision) {
      throw StateError('bad decision');
    }
    if (profileImportCopyNameConflicts(
      sourceName: decision.sourceName,
      exactContentMatches: parsed.exactContentMatches,
    )) {
      throw StateError('bad copy name');
    }
    final saveRequest = confirmedSaveRequest(
      decision: decision,
    );
    await _runOperation(() async {
      if (!await _profileImport.catalogOwnerIsCurrent(
        parsed.catalogOwner,
      )) {
        return;
      }
      await saveProfileContent(saveRequest);
    });
  }
}
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_profile_import_preview_owner_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/profile/profile_import_coordinator.dart",
                "catalog.stateVersion == stateVersion",
                "true",
            ),
            (
                "ui/flutter/lib/profile/profile_import_coordinator.dart",
                "final current = await _listProfiles()",
                "final current = cachedProfiles",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_import_action_coordinator.dart",
                "matches.length != 1",
                "matches.isEmpty",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_import_action_coordinator.dart",
                "await useExistingProfile(matches.single)",
                "await saveProfileContent(matches.single)",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_import_action_coordinator.dart",
                "decision: decision",
                "sourceName: parsed.profile.sourceName",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_import_action_coordinator.dart",
                "profileImportCopyNameConflicts(",
                "copyNameAllowed(",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_import_action_coordinator.dart",
                "await _profileImport.catalogOwnerIsCurrent(",
                "await isActive(",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any("Profile import" in item for item in details),
                )

    def test_profile_compile_result_uses_latest_exact_action_owner(self) -> None:
        relative = (
            "ui/flutter/lib/profile/"
            "profile_compile_action_coordinator.dart"
        )
        source = """
class _ProfileCompileActionOwner {
  const _ProfileCompileActionOwner(this.snapshot);
  final ProfileCompileDraftSnapshot snapshot;
}

class ProfileCompileActionCoordinator {
  _ProfileCompileActionOwner? _activePreview;

  Future preview(snapshot, isCurrent, applyPreview) async {
    final owner = _ProfileCompileActionOwner(snapshot);
    _activePreview = owner;
    try {
      if (!_ownsPreview(owner, isCurrent)) {
        return null;
      }
      late final ProfileArtifactPreviewView preview;
      try {
        preview = await _previewDraft(snapshot);
      } catch (error, stackTrace) {
        if (!_ownsPreview(owner, isCurrent)) {
          return null;
        }
        Error.throwWithStackTrace(error, stackTrace);
      }
      if (!_ownsPreview(owner, isCurrent)) {
        return null;
      }
      applyPreview(preview, snapshot);
      return preview;
    } finally {
      if (identical(_activePreview, owner)) {
        _activePreview = null;
      }
    }
  }

  bool _ownsPreview(
    _ProfileCompileActionOwner owner,
    ProfileCompileSnapshotCurrentChecker isCurrent,
  ) =>
      identical(_activePreview, owner) && isCurrent(owner.snapshot);
}
"""

        def check_source(current: str) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                path = repository / relative
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(current, encoding="utf-8")
                return [
                    item.detail
                    for item in check_profile_compile_action_result_owner_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_source(source), [])

        mutations = (
            (
                "class _ProfileCompileActionOwner",
                "class ProfileCompileActionOwner",
            ),
            (
                "final ProfileCompileDraftSnapshot snapshot;",
                "final Object snapshot;",
            ),
            (
                "_ProfileCompileActionOwner? _activePreview;",
                "Object? _activePreview;",
            ),
            (
                "_activePreview = owner;",
                "",
            ),
            (
                "if (!_ownsPreview(owner, isCurrent))",
                "if (false)",
            ),
            (
                "Error.throwWithStackTrace(error, stackTrace);",
                "throw error;",
            ),
            (
                "if (identical(_activePreview, owner))",
                "if (true)",
            ),
            (
                "_activePreview = null;",
                "",
            ),
            (
                "isCurrent(owner.snapshot)",
                "isCurrent(snapshot)",
            ),
            (
                "await _previewDraft(snapshot)",
                "_previewDraft(snapshot)",
            ),
            (
                "applyPreview(preview, snapshot);",
                "return preview;",
            ),
        )
        for marker, replacement in mutations:
            with self.subTest(marker=marker):
                self.assertIn(marker, source)
                details = check_source(source.replace(marker, replacement, 1))
                self.assertTrue(
                    any("Profile compile" in item for item in details),
                    details,
                )

    def test_profile_import_actions_share_one_reentrant_safe_owner(self) -> None:
        sources = {
            "ui/flutter/lib/profile/"
            "profile_import_action_coordinator.dart": """
typedef ProfileImportActionStarter = void Function();
typedef ProfileImportActionSettler = Future<void> Function();

class ProfileImportActionCoordinator {
  Future<void>? _activeAction;

  Future<void> importInline({
    required ProfileImportActionStarter startAction,
    required ProfileImportActionSettler settleAction,
  }) {
    return _runExclusive(
      () => _runStartedAction(
        startAction: startAction,
        settleAction: settleAction,
        action: () => _importInlineOnce(),
      ),
    );
  }

  Future<void> pickFile({
    required ProfileImportActionStarter startAction,
    required ProfileImportActionSettler settleAction,
  }) {
    return _runExclusive(
      () => _runStartedAction(
        startAction: startAction,
        settleAction: settleAction,
        action: () => _pickFileOnce(),
      ),
    );
  }

  Future<void> _runStartedAction({
    required ProfileImportActionStarter startAction,
    required ProfileImportActionSettler settleAction,
    required Future<void> Function() action,
  }) async {
    try {
      startAction();
      await action();
    } finally {
      await settleAction();
    }
  }

  Future<void> _runExclusive(Future<void> Function() action) {
    final active = _activeAction;
    if (active != null) {
      return active;
    }
    final completion = Completer<void>();
    final tracked = completion.future;
    _activeAction = tracked;
    unawaited(
      Future<void>.sync(action).then<void>(
        (_) {
          if (identical(_activeAction, tracked)) {
            _activeAction = null;
          }
          completion.complete();
        },
        onError: (Object error, StackTrace stackTrace) {
          if (identical(_activeAction, tracked)) {
            _activeAction = null;
          }
          completion.completeError(error, stackTrace);
        },
      ),
    );
    return tracked;
  }
}
""",
            "ui/flutter/lib/home/home_controller_profile_actions.dart": """
extension HomeProfileActions on HomeController {
  Future<void> importProfile() {
    if (!_guardProfileMutation()) {
      return Future<void>.value();
    }
    late ProfileImportEditorOwner importEditorOwner;
    return _profileImportAction.importInline(
      startAction: () {
        _beginProfileAction();
        importEditorOwner = ProfileImportEditorOwner.inline();
      },
      settleAction: _recoverInvalidatedProfileHydration,
    );
  }

  Future<void> pickProfileFile() {
    if (!_guardProfileMutation()) {
      return Future<void>.value();
    }
    late ProfileImportEditorOwner importEditorOwner;
    return _profileImportAction.pickFile(
      startAction: () {
        _beginProfileAction();
        importEditorOwner = ProfileImportEditorOwner.picked();
      },
      settleAction: _recoverInvalidatedProfileHydration,
    );
  }
}
""",
            "ui/flutter/lib/control/control_widgets.dart": """
class SetupCard {
  const SetupCard({
    required this.busy,
    required this.onPickFile,
  });
  final bool busy;
  final VoidCallback onPickFile;
  build() => FilledButton(
    onPressed: busy ? null : onPickFile,
  );
}
""",
            "ui/flutter/lib/rules/rules_page.dart": """
class RulesPage {
  build() => SetupCard(
    busy: busy,
    onPickFile: onPickFile,
  );
}
""",
            "ui/flutter/lib/diagnostics/diagnostics_page.dart": """
class DiagnosticsPage {
  build() => SetupCard(
    busy: busy,
    onPickFile: onPickFile,
  );
}
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_profile_import_action_single_flight_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/profile/"
                "profile_import_action_coordinator.dart",
                "Future<void>? _activeAction;",
                "bool _activeAction = false;",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_import_action_coordinator.dart",
                "typedef ProfileImportActionStarter = void Function();",
                "typedef ProfileImportActionStarter = Object;",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_import_action_coordinator.dart",
                "typedef ProfileImportActionSettler = Future<void> Function();",
                "typedef ProfileImportActionSettler = Object;",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_import_action_coordinator.dart",
                "required ProfileImportActionStarter startAction,",
                "",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_import_action_coordinator.dart",
                "required ProfileImportActionSettler settleAction,",
                "",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_import_action_coordinator.dart",
                """return _runExclusive(
      () => _runStartedAction(
        startAction: startAction,
        settleAction: settleAction,
        action: () => _pickFileOnce(),
      ),
    );""",
                """return _runStartedAction(
      startAction: startAction,
      settleAction: settleAction,
      action: () => _pickFileOnce(),
    );""",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_import_action_coordinator.dart",
                "await settleAction();",
                "settleAction();",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_import_action_coordinator.dart",
                "    } finally {\n"
                "      await settleAction();",
                "    }\n"
                "    await settleAction();",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_import_action_coordinator.dart",
                "if (active != null)",
                "if (active == null)",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_import_action_coordinator.dart",
                "_activeAction = tracked;",
                "",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_import_action_coordinator.dart",
                "Future<void>.sync(action)",
                "action()",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_import_action_coordinator.dart",
                "if (identical(_activeAction, tracked))",
                "if (true)",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_import_action_coordinator.dart",
                "completion.completeError(error, stackTrace);",
                "completion.complete();",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                "Future<void> importProfile() {",
                "Future<void> importProfile() async {",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                "return _profileImportAction.pickFile(",
                "await _profileImportAction.pickFile(",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                """startAction: () {
        _beginProfileAction();
        importEditorOwner = ProfileImportEditorOwner.inline();
      },""",
                """_beginProfileAction();
      startAction: () {
        importEditorOwner = ProfileImportEditorOwner.inline();
      },""",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                "ProfileImportEditorOwner.picked()",
                "ProfileImportEditorOwner.inline()",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                "settleAction: _recoverInvalidatedProfileHydration,",
                "",
            ),
            (
                "ui/flutter/lib/control/control_widgets.dart",
                "required this.busy,",
                "",
            ),
            (
                "ui/flutter/lib/control/control_widgets.dart",
                "onPressed: busy ? null : onPickFile,",
                "onPressed: onPickFile,",
            ),
            (
                "ui/flutter/lib/rules/rules_page.dart",
                "busy: busy,",
                "",
            ),
            (
                "ui/flutter/lib/diagnostics/diagnostics_page.dart",
                "busy: busy,",
                "",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                self.assertIn(marker, mutated[relative])
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any(
                        "Profile import" in item
                        or "Profile setup" in item
                        or "forward its busy" in item
                        for item in details
                    ),
                    details,
                )

    def test_profile_import_preserves_later_editor_and_presentation_owner(
        self,
    ) -> None:
        sources = {
            "ui/flutter/lib/profile/"
            "profile_import_action_coordinator.dart": """
class ProfileImportEditorOwner {
  factory ProfileImportEditorOwner.inline() {
    return ProfileImportEditorOwner(
      inlineDraftContentSha256:
          profileEditorContentSha256(editorContent),
    );
  }
  factory ProfileImportEditorOwner.picked() {
    return ProfileImportEditorOwner(
      inlineDraftContentSha256: null,
    );
  }
  factory ProfileImportEditorOwner.capture() {
    final actualContentSha256 =
        profileEditorContentSha256(editorContent);
    if (editor.contentSha256 != actualContentSha256) throw StateError('bad');
    return owner;
  }
  reconcile() {
    final inlineContent = request.content;
    final contentLease = request.contentLease;
    final requestIsInline = inlineContent != null;
    if (requestIsInline != (inlineDraftContentSha256 != null)) {
      throw StateError('bad source');
    }
    final expectedContentSha256 = requestIsInline
        ? profileEditorContentSha256(inlineContent)
        : contentLease!.descriptor.contentSha256;
    final expectedContentSizeBytes = requestIsInline
        ? utf8.encode(inlineContent).length
        : contentLease!.descriptor.contentSizeBytes;
    if (requestIsInline &&
        expectedContentSha256 != inlineDraftContentSha256) {
      throw StateError('bad draft');
    }
    final workspace = update.workspace;
    final hydratedEditorContent = update.editorContent;
    final hydratedEditorIsExact = requestIsInline
        ? hydratedEditorContent == null
        : hydratedEditorContent != null &&
            profileEditorContentSha256(hydratedEditorContent) ==
                expectedContentSha256;
    if (!identical(workspace.profile, savedProfile) ||
        savedProfile.sourceName != request.sourceName ||
        savedProfile.contentSha256 != expectedContentSha256 ||
        savedProfile.contentSizeBytes != expectedContentSizeBytes ||
        workspace.catalogActiveProfileId != savedProfile.id ||
        workspace.editorBinding?.profileId != savedProfile.id ||
        workspace.catalogStateVersion != savedStateVersion ||
        update.nextTabIndex != request.nextTabIndex ||
        !hydratedEditorIsExact) {
      throw StateError('bad result');
    }
    final ownerIsCurrent =
        currentProfileActionGeneration == profileActionGeneration &&
        profileEditorContentSha256(currentEditorContent) ==
            editorContentSha256;
    if (ownerIsCurrent) return update;
    return ProfileActionStateUpdate(
      workspace: workspace.detachEditorBinding(),
      nextTabIndex: update.nextTabIndex,
    );
  }
}

class ProfileImportPresentationOwner {
  final UiOperationState operation;
  final int tabIndex;

  bool matches({
    required UiOperationState currentOperation,
    required int currentTabIndex,
  }) {
    return identical(currentOperation, operation) &&
        currentTabIndex == tabIndex;
  }
}
""",
            "ui/flutter/lib/profile/profile_action_state.dart": """
ProfileActionStateUpdate profileImportPreserveTabUpdate({
  required ProfileActionStateUpdate result,
}) {
  return ProfileActionStateUpdate(
    workspace: result.workspace,
    editorContent: result.editorContent,
  );
}
""",
            "ui/flutter/lib/home/home_controller_profile_actions.dart": """
Future<void> importProfile() {
  final submittedContent = contentController.text;
  late ProfileImportEditorOwner importEditorOwner;
  return _profileImportAction.importInline(
    content: submittedContent,
    startAction: () {
      _beginProfileAction();
      importEditorOwner = ProfileImportEditorOwner.inline(
        editor: _profileEditor,
        editorContent: submittedContent,
        profileActionGeneration: _profileActionGeneration,
      );
    },
    saveProfileContent: (request) => _saveProfileImportRequest(
      request,
      editorOwner: importEditorOwner,
    ),
  );
}
Future<void> pickProfileFile() {
  late ProfileImportEditorOwner importEditorOwner;
  return _profileImportAction.pickFile(
    startAction: () {
      _beginProfileAction();
      importEditorOwner = ProfileImportEditorOwner.picked(
        editor: _profileEditor,
        editorContent: contentController.text,
        profileActionGeneration: _profileActionGeneration,
      );
    },
    saveProfileContent: (request) => _saveProfileImportRequest(
      request,
      editorOwner: importEditorOwner,
    ),
  );
}
Future<ProfileView?> _saveProfileImportRequest() async {
  final presentationOwner = ProfileImportPresentationOwner.capture(
    operation: _operation,
    tabIndex: _tabIndex,
  );
  final result =
      await _profileWorkflow.importProfileContentAsCopy();
  final reconciled = editorOwner.reconcile(
    request: request,
    savedProfile: result.profile,
    savedStateVersion: result.stateVersion,
    update: result.update,
    currentEditorContent: contentController.text,
    currentProfileActionGeneration: _profileActionGeneration,
  );
  final ownsPresentation = presentationOwner.matches(
    currentOperation: _operation,
    currentTabIndex: _tabIndex,
  );
  final applicable = ownsPresentation
      ? reconciled
      : profileImportPreserveTabUpdate(result: reconciled);
  _applyProfileActionState(applicable);
  return result.profile;
}
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_profile_import_editor_owner_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/profile/"
                "profile_import_action_coordinator.dart",
                "editor.contentSha256 != actualContentSha256",
                "false",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_import_action_coordinator.dart",
                "requestIsInline != (inlineDraftContentSha256 != null)",
                "false",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_import_action_coordinator.dart",
                "savedProfile.contentSha256 != expectedContentSha256",
                "false",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_import_action_coordinator.dart",
                "currentProfileActionGeneration == profileActionGeneration",
                "true",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_import_action_coordinator.dart",
                "workspace: workspace.detachEditorBinding()",
                "workspace: workspace",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_import_action_coordinator.dart",
                "identical(currentOperation, operation)",
                "true",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_import_action_coordinator.dart",
                "currentTabIndex == tabIndex",
                "true",
            ),
            (
                "ui/flutter/lib/profile/profile_action_state.dart",
                "editorContent: result.editorContent",
                "editorContent: null",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                "currentProfileActionGeneration: _profileActionGeneration",
                "currentProfileActionGeneration: 1",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                "final reconciled = editorOwner.reconcile(",
                "final reconciled = result.updateProfile(",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                "operation: _operation",
                "operation: const UiOperationState.idle()",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                "profileImportPreserveTabUpdate(result: reconciled)",
                "reconciled",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                self.assertIn(marker, mutated[relative])
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any(
                        "Profile import" in item or "Home" in item
                        for item in details
                    ),
                    details,
                )

    def test_profile_summary_async_reviews_revalidate_exact_owner(
        self,
    ) -> None:
        sources = {
            "ui/flutter/lib/profile/"
            "profile_summary_interaction_coordinator.dart": """
ProfileCatalogMutationOwnerView? captureProfileCatalogMutationOwner({
  required workspace,
  required summary,
}) {
  final catalog = workspace.catalog;
  if (catalog == null || catalog.activeProfileId.isEmpty) return null;
  final current = _singleSummary(catalog, summary.id);
  if (current == null || current != summary) return null;
  return ProfileCatalogMutationOwnerView(
    catalogStateVersion: catalog.stateVersion,
    catalogActiveProfileId: catalog.activeProfileId,
    summary: current,
  );
}

bool profileCatalogMutationOwnerMatches(owner, workspace) {
  final catalog = workspace.catalog;
  if (catalog == null ||
      catalog.stateVersion != owner.catalogStateVersion ||
      catalog.activeProfileId != owner.catalogActiveProfileId) {
    return false;
  }
  return _singleSummary(catalog, owner.summary.id) == owner.summary;
}

ProfileSummaryView? _singleSummary(catalog, profileId) {
  ProfileSummaryView? match;
  for (final candidate in catalog.profiles) {
    if (candidate.id != profileId) continue;
    if (match != null) return null;
    match = candidate;
  }
  return match;
}

class ProfileSummaryInteractionCoordinator {
  Future<String?> reviewRename() async {
    final owner = captureProfileCatalogMutationOwner();
    final newName = await requestName();
    if (!profileCatalogMutationOwnerMatches(owner, current())) return null;
    return newName;
  }
  Future<bool> reviewDelete() async {
    final owner = captureProfileCatalogMutationOwner();
    if (!await confirmDelete()) return false;
    return profileCatalogMutationOwnerMatches(owner, current());
  }
}
""",
            "ui/flutter/lib/home/home_controller_profile_actions.dart": """
final newName = await _profileSummaryInteraction.reviewRename(
  current: () => _workspace,
  summary: summary,
  isActive: () => isActive,
);
final confirmed = await _profileSummaryInteraction.reviewDelete(
  current: () => _workspace,
  summary: summary,
  isActive: () => isActive,
);
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_profile_summary_interaction_owner_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/profile/"
                "profile_summary_interaction_coordinator.dart",
                "catalog.stateVersion != owner.catalogStateVersion",
                "false",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_summary_interaction_coordinator.dart",
                "current == null || current != summary",
                "false",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_summary_interaction_coordinator.dart",
                "if (!profileCatalogMutationOwnerMatches(owner, current())) return null;",
                "if (!isActive()) return null;",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                "_profileSummaryInteraction.reviewDelete(",
                "confirmDelete(",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any(
                        "Profile summary" in item
                        or "Profile catalog" in item
                        or "Home" in item
                        for item in details
                    ),
                )

    def test_profile_discard_revalidates_exact_ui_owner(self) -> None:
        sources = {
            "ui/flutter/lib/profile/"
            "profile_content_action_coordinator.dart": """
final class ProfileDiscardOwner {
  factory ProfileDiscardOwner.capture() {
    if (catalog.activeProfileId != profile.id ||
        activeSummary.contentSha256 != profile.contentSha256) {
      throw StateError('bad owner');
    }
    return ProfileDiscardOwner(
      exactWorkspace: workspace,
      editorContentSha256: profileEditorContentSha256(editorContent),
      profileActionGeneration: profileActionGeneration,
    );
  }
  bool matches({workspace, editorContent, profileActionGeneration}) =>
      identical(workspace, exactWorkspace) &&
      profileEditorContentSha256(editorContent) == editorContentSha256 &&
      profileActionGeneration == this.profileActionGeneration;
}
class ProfileContentActionCoordinator {
  Future<bool> discardBoundProfileChanges() async {
    bool ownerMatches() => true;
    if (!ownerMatches()) return false;
    final update = await hydrateSavedProfile(owner.summary);
    if (!ownerMatches()) return false;
    applyUpdate(update);
    return true;
  }
}
""",
            "ui/flutter/lib/home/home_controller_profile_actions.dart": """
Future<void> discardProfileChanges() async {
  _beginProfileAction();
  final discardOwner = ProfileDiscardOwner.capture(
    workspace: _workspace,
  );
  await runOperation(() async {
    await _profileContentAction.discardBoundProfileChanges(
      owner: discardOwner,
      currentWorkspace: () => _workspace,
      currentEditorContent: () => contentController.text,
      currentProfileActionGeneration: () => _profileActionGeneration,
      hydrateSavedProfile: _profileWorkflow.activateProfileSummary,
    );
  });
}
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_profile_discard_owner_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/profile/"
                "profile_content_action_coordinator.dart",
                "activeSummary.contentSha256 != profile.contentSha256",
                "false",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_content_action_coordinator.dart",
                "identical(workspace, exactWorkspace)",
                "workspace.profile?.id == exactWorkspace.profile?.id",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_content_action_coordinator.dart",
                "profileEditorContentSha256(editorContent) == "
                "editorContentSha256",
                "true",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_content_action_coordinator.dart",
                "if (!ownerMatches()) return false;\n"
                "    applyUpdate(update);",
                "applyUpdate(update);",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                "currentProfileActionGeneration: () => "
                "_profileActionGeneration",
                "currentProfileActionGeneration: () => 1",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                "_profileContentAction.discardBoundProfileChanges(",
                "_profileWorkflow.activateProfileSummary(",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                self.assertIn(marker, mutated[relative])
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any(
                        "Profile discard" in item or "Home" in item
                        for item in details
                    ),
                    details,
                )

    def test_profile_save_preserves_later_editor_owner(self) -> None:
        sources = {
            "ui/flutter/lib/profile/"
            "profile_content_action_coordinator.dart": """
class ProfileSaveEditorOwner {
  factory ProfileSaveEditorOwner.capture({
    editor,
    editorContent,
    sourceName,
    profileActionGeneration,
    nextTabIndex,
  }) {
    final actualContentSha256 =
        profileEditorContentSha256(editorContent);
    if (!editor.canSaveBoundProfile ||
        editor.contentSha256 != actualContentSha256 ||
        editorContent.trim().isEmpty) {
      throw StateError('bad owner');
    }
    return ProfileSaveEditorOwner(
      contentSizeBytes: utf8.encode(editorContent).length,
    );
  }

  bool matchesRequest({
    editor,
    editorContent,
    sourceName,
    currentProfileActionGeneration,
  }) {
    return currentProfileActionGeneration == profileActionGeneration &&
        editor.profileId == profileId &&
        editor.baseContentSha256 == expectedBaseContentSha256 &&
        editor.contentSha256 == contentSha256 &&
        editorContent == content &&
        sourceName == this.sourceName;
  }

  ProfileActionStateUpdate reconcile({
    savedProfile,
    savedStateVersion,
    update,
    currentProfileActionGeneration,
  }) {
    final workspace = update.workspace;
    if (!identical(workspace.profile, savedProfile) ||
        savedProfile.id != profileId ||
        savedProfile.sourceName != sourceName ||
        savedProfile.contentSha256 != contentSha256 ||
        savedProfile.contentSizeBytes != contentSizeBytes ||
        workspace.catalogActiveProfileId != profileId ||
        workspace.editorBinding?.profileId != profileId ||
        workspace.catalogStateVersion != savedStateVersion ||
        update.editorContent != null ||
        update.nextTabIndex != nextTabIndex) {
      throw StateError('bad result');
    }
    if (currentProfileActionGeneration == profileActionGeneration) {
      return update;
    }
    return ProfileActionStateUpdate(
      workspace: workspace.detachEditorBinding(),
      nextTabIndex: update.nextTabIndex,
    );
  }
}
""",
            "ui/flutter/lib/home/home_controller_profile_actions.dart": """
Future<void> saveProfileChanges({reviewImpact}) async {
  final snapshot = _currentProfileCompileSnapshot();
  _beginProfileAction();
  final saveEditorOwner = ProfileSaveEditorOwner.capture(
    editor: _profileEditor,
    editorContent: contentController.text,
    sourceName: snapshot.sourceName,
    profileActionGeneration: _profileActionGeneration,
    nextTabIndex: null,
  );
  await runOperation(() async {
    final preview = await _profileCompileAction.preview(
      snapshot: snapshot,
    );
    if (preview == null) return;
    final review = await reviewImpact(
      preview,
      _workspace.runtimeConfig?.routingPolicy,
      _tunnelStatus,
    );
    if (review == null) return;
    await _saveCurrentProfileWorkflow(
      editorOwner: saveEditorOwner,
      routingPolicyReconcile: review.routingPolicyReconcile,
    );
  });
}

Future<ProfileSavedWorkflowResult?> _saveCurrentProfileWorkflow({
  required ProfileSaveEditorOwner editorOwner,
  routingPolicyReconcile,
}) async {
  if (!editorOwner.matchesRequest(
    editor: _profileEditor,
    editorContent: contentController.text,
    sourceName: _currentSourceName(),
    currentProfileActionGeneration: _profileActionGeneration,
  )) {
    return null;
  }
  final result = await _profileWorkflow.saveProfileContent(
    content: editorOwner.content,
    sourceName: editorOwner.sourceName,
    nextTabIndex: editorOwner.nextTabIndex,
    routingPolicyReconcile: routingPolicyReconcile,
  );
  final reconciled = editorOwner.reconcile(
    savedProfile: result.profile,
    savedStateVersion: result.stateVersion,
    update: result.update,
    currentProfileActionGeneration: _profileActionGeneration,
  );
  _applyProfileActionState(reconciled);
  return result;
}
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_profile_save_editor_owner_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/profile/"
                "profile_content_action_coordinator.dart",
                "!editor.canSaveBoundProfile",
                "false",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_content_action_coordinator.dart",
                "editorContent == content",
                "true",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_content_action_coordinator.dart",
                "savedProfile.contentSha256 != contentSha256",
                "false",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_content_action_coordinator.dart",
                "workspace: workspace.detachEditorBinding()",
                "workspace: workspace",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                "editorOwner.matchesRequest(",
                "editorOwner.isCurrent(",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                "final reconciled = editorOwner.reconcile(",
                "final reconciled = result.updateProfile(",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                "content: editorOwner.content",
                "content: contentController.text",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                self.assertIn(marker, mutated[relative])
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any(
                        "Profile save" in item or "Home" in item
                        for item in details
                    ),
                    details,
                )

    def test_profile_summary_mutations_preserve_later_editor_owner(
        self,
    ) -> None:
        sources = {
            "ui/flutter/lib/profile/"
            "profile_record_action_coordinator.dart": """
class ProfileSummaryMutationUiOwner {
  factory ProfileSummaryMutationUiOwner.rename() {
    return _capture();
  }

  factory ProfileSummaryMutationUiOwner.delete() {
    return _capture();
  }

  static ProfileSummaryMutationUiOwner _capture({
    workspace,
    targetOwner,
    editor,
    editorContent,
    profileActionGeneration,
  }) {
    final editorBindingId = workspace.editorBinding?.profileId ?? '';
    if (!profileCatalogMutationOwnerMatches(targetOwner, workspace) ||
        editor.contentSha256 !=
            profileEditorContentSha256(editorContent) ||
        editor.profileId != editorBindingId ||
        workspace.profile?.id != editorBindingId) {
      throw StateError('bad owner');
    }
    return ProfileSummaryMutationUiOwner(
      profileActionGeneration: profileActionGeneration,
    );
  }

  ProfileActionStateUpdate reconcileRename({
    update,
    currentEditor,
    currentEditorContent,
    currentProfileActionGeneration,
  }) {
    _requireCurrentEditorSnapshot(
      currentEditor,
      currentEditorContent,
    );
    final catalog = _requireResultCatalog(update);
    if (!_matchesRenamedTarget() || update.editorContent != null) {
      throw StateError('bad rename result');
    }
    if (!_sameLocalEditorOwner(
          currentEditor,
          currentProfileActionGeneration,
        ) ||
        editorProfileId.isEmpty ||
        update.workspace.editorBinding?.profileId != editorProfileId) {
      return _authoritativeWorkspaceOnly(update);
    }
    return update;
  }

  ProfileActionStateUpdate reconcileDelete({
    update,
    currentEditor,
    currentEditorContent,
    currentProfileActionGeneration,
  }) {
    _requireCurrentEditorSnapshot(
      currentEditor,
      currentEditorContent,
    );
    final catalog = _requireResultCatalog(update);
    if (_singleSummary(catalog, targetOwner.summary.id) != null) {
      throw StateError('bad delete result');
    }
    if (!_sameLocalEditorOwner(
          currentEditor,
          currentProfileActionGeneration,
        ) ||
        editorProfileId.isEmpty) {
      return _authoritativeWorkspaceOnly(update);
    }
    if (editorProfileId == targetOwner.summary.id) {
      if (currentEditor.contentSha256 != editorContentSha256) {
        return _authoritativeWorkspaceOnly(update);
      }
      return update;
    }
    if (update.workspace.editorBinding?.profileId != editorProfileId) {
      return _authoritativeWorkspaceOnly(update);
    }
    return update;
  }

  _requireResultCatalog(update) {
    final catalog = update.workspace.catalog;
    if (!catalog.stateVersion.covers(targetOwner.catalogStateVersion)) {
      throw StateError('stale catalog');
    }
    return catalog;
  }

  void _requireCurrentEditorSnapshot(editor, editorContent) {}

  bool _sameLocalEditorOwner(editor, generation) =>
      generation == profileActionGeneration;

  static ProfileActionStateUpdate _authoritativeWorkspaceOnly(update) =>
      ProfileActionStateUpdate(
        workspace: update.workspace.detachEditorBinding(),
      );

  static _singleSummary(catalog, id) {}

  static bool _matchesRenamedTarget() => true;
}
""",
            "ui/flutter/lib/home/home_controller_profile_actions.dart": """
Future<void> renameProfile(
  ProfileSummaryView summary,
) async {
  final reviewed = await reviewRename();
  _beginProfileAction();
  final mutationOwner = ProfileSummaryMutationUiOwner.rename(
    workspace: _workspace,
    targetOwner: reviewed.owner,
    sourceName: reviewed.sourceName,
    editor: _profileEditor,
    editorContent: contentController.text,
    profileActionGeneration: _profileActionGeneration,
  );
  await _profileSummaryAction.rename(
    owner: reviewed.owner,
    applyUpdate: (update) {
      final reconciled = mutationOwner.reconcileRename(
        update: update,
        currentEditor: _profileEditor,
        currentEditorContent: contentController.text,
        currentProfileActionGeneration: _profileActionGeneration,
      );
      _applyProfileActionState(reconciled);
    },
  );
}

Future<void> deleteProfile(
  ProfileSummaryView summary,
) async {
  final reviewed = await reviewDelete();
  _beginProfileAction();
  final mutationOwner = ProfileSummaryMutationUiOwner.delete(
    workspace: _workspace,
    targetOwner: reviewed.owner,
    editor: _profileEditor,
    editorContent: contentController.text,
    profileActionGeneration: _profileActionGeneration,
  );
  await _profileSummaryAction.delete(
    reviewed.owner,
    applyUpdate: (update) {
      final reconciled = mutationOwner.reconcileDelete(
        update: update,
        currentEditor: _profileEditor,
        currentEditorContent: contentController.text,
        currentProfileActionGeneration: _profileActionGeneration,
      );
      _applyProfileActionState(reconciled);
    },
  );
}
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in (
                        check_profile_summary_mutation_editor_owner_boundary(
                            repository
                        )
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/profile/"
                "profile_record_action_coordinator.dart",
                "profileCatalogMutationOwnerMatches(targetOwner, workspace)",
                "true",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_record_action_coordinator.dart",
                "editor.profileId != editorBindingId",
                "false",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_record_action_coordinator.dart",
                "catalog.stateVersion.covers("
                "targetOwner.catalogStateVersion)",
                "true",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_record_action_coordinator.dart",
                "currentEditor.contentSha256 != editorContentSha256",
                "false",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_record_action_coordinator.dart",
                "workspace: update.workspace.detachEditorBinding()",
                "workspace: update.workspace",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                "final reconciled = mutationOwner.reconcileRename(",
                "final reconciled = updateRename(",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                "final reconciled = mutationOwner.reconcileDelete(",
                "final reconciled = updateDelete(",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                "currentEditorContent: contentController.text",
                "currentEditorContent: ''",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                self.assertIn(marker, mutated[relative])
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any(
                        "Profile summary mutation" in item
                        or "Profile rename" in item
                        or "Profile delete" in item
                        or "Home" in item
                        for item in details
                    ),
                    details,
                )

    def test_profile_selection_preserves_later_editor_owner(self) -> None:
        sources = {
            "ui/flutter/lib/profile/"
            "profile_record_action_coordinator.dart": """
class ProfileSelectionUiOwner {
  factory ProfileSelectionUiOwner.capture({
    target,
    editor,
    editorContent,
    profileActionGeneration,
  }) {
    if (target.id.isEmpty ||
        profileActionGeneration <= 0 ||
        editor.contentSha256 !=
            profileEditorContentSha256(editorContent) ||
        editor.hasUnsavedChanges ||
        editor.status == ProfileEditorStatus.inconsistent) {
      throw StateError('bad owner');
    }
    return ProfileSelectionUiOwner(
      targetProfileId: target.id,
      editorContentSha256: editor.contentSha256,
      profileActionGeneration: profileActionGeneration,
    );
  }

  reconcile({
    update,
    currentEditorContent,
    currentProfileActionGeneration,
  }) {
    final workspace = update.workspace;
    if (workspace.profile?.id != targetProfileId ||
        workspace.catalogActiveProfileId != targetProfileId ||
        workspace.editorBinding?.profileId != targetProfileId ||
        update.editorContent == null) {
      throw StateError('bad result');
    }
    final ownerIsCurrent =
        currentProfileActionGeneration == profileActionGeneration &&
        profileEditorContentSha256(currentEditorContent) ==
            editorContentSha256;
    if (ownerIsCurrent) return update;
    return ProfileActionStateUpdate(
      workspace: workspace.detachEditorBinding(),
      nextTabIndex: update.nextTabIndex,
    );
  }
}
""",
            "ui/flutter/lib/home/home_controller_profile_actions.dart": """
Future<void> selectProfile(ProfileSummaryView summary) async {
  await _activateSelectedProfile(summary);
}

Future<void> switchConnectedProfile(ProfileSummaryView target) async {
  await _activateSelectedProfile(target, ownsSelection: ownsSwitch);
}

Future<void> _activateSelectedProfile(ProfileSummaryView summary) async {
  _beginProfileAction();
  final selectionOwner = ProfileSelectionUiOwner.capture(
    target: summary,
    editor: _profileEditor,
    editorContent: contentController.text,
    profileActionGeneration: _profileActionGeneration,
  );
  await _profileSummaryAction.select(
    summary,
    applyUpdate: (update) {
      final reconciled = selectionOwner.reconcile(
        update: update,
        currentEditorContent: contentController.text,
        currentProfileActionGeneration: _profileActionGeneration,
      );
      _applyProfileActionState(reconciled);
    },
  );
}
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_profile_selection_editor_owner_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/profile/"
                "profile_record_action_coordinator.dart",
                "workspace.profile?.id != targetProfileId",
                "workspace.profile != null",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_record_action_coordinator.dart",
                "editor.contentSha256 !=\n"
                "            profileEditorContentSha256(editorContent)",
                "false",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_record_action_coordinator.dart",
                "currentProfileActionGeneration == profileActionGeneration",
                "true",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_record_action_coordinator.dart",
                "workspace: workspace.detachEditorBinding()",
                "workspace: workspace",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                "currentProfileActionGeneration: _profileActionGeneration",
                "currentProfileActionGeneration: 1",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                "final reconciled = selectionOwner.reconcile(",
                "final reconciled = updateProfileSelection(",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                "_activateSelectedProfile(target, ownsSelection: ownsSwitch)",
                "_profileSummaryAction.select(target)",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                self.assertIn(marker, mutated[relative])
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any(
                        "Profile selection" in item or "Home" in item
                        for item in details
                    ),
                    details,
                )

    def test_profile_hydration_preserves_later_editor_owner(self) -> None:
        sources = {
            "ui/flutter/lib/profile/"
            "profile_restore_action_coordinator.dart": """
class ProfileHydrationEditorOwner {
  factory ProfileHydrationEditorOwner.capture({
    workspace,
    editor,
    editorContent,
    profileActionGeneration,
  }) {
    final editorBindingId = workspace.editorBinding?.profileId ?? '';
    if (profileActionGeneration < 0 ||
        editor.contentSha256 !=
            profileEditorContentSha256(editorContent) ||
        editor.profileId != editorBindingId) {
      throw StateError('bad owner');
    }
    return ProfileHydrationEditorOwner(
      editorContentSha256: editor.contentSha256,
      profileActionGeneration: profileActionGeneration,
      mayReplaceEditor: editor.status == ProfileEditorStatus.empty ||
          editor.status == ProfileEditorStatus.saved,
    );
  }

  reconcile({
    update,
    currentEditorContent,
    currentProfileActionGeneration,
  }) {
    final workspace = update.workspace;
    final profile = workspace.profile;
    final hydratedContent = update.editorContent;
    if (profile == null ||
        workspace.catalogActiveProfileId != profile.id ||
        workspace.editorBinding?.profileId != profile.id ||
        hydratedContent == null ||
        profileEditorContentSha256(hydratedContent) !=
            profile.contentSha256 ||
        utf8.encode(hydratedContent).length != profile.contentSizeBytes) {
      throw StateError('bad result');
    }
    final ownerIsCurrent = mayReplaceEditor &&
        currentProfileActionGeneration == profileActionGeneration &&
        profileEditorContentSha256(currentEditorContent) ==
            editorContentSha256;
    if (ownerIsCurrent) return update;
    return ProfileActionStateUpdate(
      workspace: workspace.detachEditorBinding(),
      nextTabIndex: update.nextTabIndex,
    );
  }
}
""",
            "ui/flutter/lib/home/home_controller_profile_actions.dart": """
Future<void> _restoreAppState() {
  final editorOwner = ProfileHydrationEditorOwner.capture(
    workspace: _workspace,
    editor: _profileEditor,
    editorContent: contentController.text,
    profileActionGeneration: _profileActionGeneration,
  );
  return _profileRestoreAction.restore(
    applyResolved: (update) {
      final reconciled = editorOwner.reconcile(
        update: update,
        currentEditorContent: contentController.text,
        currentProfileActionGeneration: _profileActionGeneration,
      );
      _applyProfileActionState(
        reconciled,
        settleHydration: false,
      );
    },
  );
}

Future<void> retryActiveProfileHydration() async {
  final editorOwner = ProfileHydrationEditorOwner.capture(
    workspace: _workspace,
    editor: _profileEditor,
    editorContent: contentController.text,
    profileActionGeneration: _profileActionGeneration,
  );
  await _profileRestoreAction.retryActiveProfile(
    applyResolved: (update) {
      final reconciled = editorOwner.reconcile(
        update: update,
        currentEditorContent: contentController.text,
        currentProfileActionGeneration: _profileActionGeneration,
      );
      _applyProfileActionState(
        reconciled,
        settleHydration: false,
      );
    },
  );
}
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_profile_hydration_editor_owner_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/profile/"
                "profile_restore_action_coordinator.dart",
                "editor.contentSha256 !=\n"
                "            profileEditorContentSha256(editorContent)",
                "false",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_restore_action_coordinator.dart",
                "mayReplaceEditor &&",
                "true &&",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_restore_action_coordinator.dart",
                "currentProfileActionGeneration == profileActionGeneration",
                "true",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_restore_action_coordinator.dart",
                "profileEditorContentSha256(hydratedContent) !=\n"
                "            profile.contentSha256",
                "false",
            ),
            (
                "ui/flutter/lib/profile/"
                "profile_restore_action_coordinator.dart",
                "workspace: workspace.detachEditorBinding()",
                "workspace: workspace",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                "final reconciled = editorOwner.reconcile(",
                "final reconciled = updateRestore(",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                "_profileRestoreAction.retryActiveProfile(",
                "_profileRestoreAction.retryWithoutEditorOwner(",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                "Future<void> _restoreAppState()",
                "Future<void> _restoreAppState({"
                "bool preserveDetachedEditor = false})",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                self.assertIn(marker, mutated[relative])
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any(
                        "Profile hydration" in item or "Home" in item
                        for item in details
                    ),
                    details,
                )

    def test_rule_draft_configuration_contract_accepts_formatting_not_owner_mutations(self) -> None:
        relative_action = "ui/flutter/lib/rules/runtime_rule_action_coordinator.dart"
        relative_store = "ui/flutter/lib/rules/rule_draft_store.dart"
        sources = {relative: (Path(__file__).resolve().parents[2] / relative).read_text(encoding="utf-8")
                   for relative in (relative_action, relative_store)}

        def check(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [item.detail for item in check_runtime_rule_interaction_owner_boundary(repository)]

        formatted = dict(sources)
        formatted[relative_action] = formatted[relative_action].replace(
            "runtimeConfig?.stateVersion == stateVersion",
            "runtimeConfig ? . stateVersion /* legacy fence */ ==\n stateVersion",
        ).replace("Future<void> reviewAndAddRuleOverlay(", "Future < void > reviewAndAddRuleOverlay (\n")
        self.assertEqual([], check(formatted))

        mutations = (
            (relative_action, "runtimeConfig?.stateVersion == stateVersion", "true /* runtimeConfig?.stateVersion == stateVersion */"),
            (relative_action, "runtimeConfig?.configurationRevision == configurationRevision", "runtimeConfig?.configurationRevision != configurationRevision"),
            (relative_action, "draftSession?.isCurrent", "true /* draftSession?.isCurrent */"),
            (relative_action, "useConfigurationRevision: true", "useConfigurationRevision: false"),
            (relative_action, "var committed = false", "var committed = true"),
            (relative_action, "if (committed && session != null)", "if (session != null)"),
            (relative_action, "copyWithConfigurationRevision(", "copyWithoutReview("),
            (relative_store, "!reviewed.sameOwner(currentBaseline())", "false /* !reviewed.sameOwner(currentBaseline()) */"),
            (relative_store, "_reviewedBaseline = record.baseline", "_reviewedBaseline = _reviewedBaseline"),
            (relative_store, "record.ruleId, record.writeId", "record.ruleId, 'any-write'"),
        )
        for relative, original, replacement in mutations:
            with self.subTest(original=original):
                mutated = dict(sources)
                self.assertIn(original, mutated[relative])
                mutated[relative] = mutated[relative].replace(original, replacement, 1)
                self.assertTrue(check(mutated), original)

    def test_runtime_rule_async_interactions_revalidate_exact_owner(
        self,
    ) -> None:
        sources = {
            "ui/flutter/lib/rules/runtime_rule_action_coordinator.dart": """
final class RuntimeRuleInteractionOwner {
  bool matches({profile, runtimeConfig}) {
    return profile?.id == profileId &&
        runtimeConfig?.profileId == profileId &&
        runtimeConfig?.stateVersion == stateVersion;
  }
}
class RuntimeRuleActionCoordinator {
  Future<void> reviewAndEditRuleOverlay() async {
    final owner = RuntimeRuleInteractionOwner.capture();
    final edited = await editRule();
    if (!owner.matches()) return;
  }
  Future<void> reviewAndAddRuleOverlay() async {
    final owner = RuntimeRuleInteractionOwner.capture();
    final edited = await editRule();
    if (!owner.matches()) return;
  }
  Future<void> deleteRuleOverlay() async {
    final owner = RuntimeRuleInteractionOwner.capture();
    final confirmed = await confirmDelete();
    if (!owner.matches()) return;
  }
  Future<void> clearDecisionCache() async {
    final owner = RuntimeRuleInteractionOwner.capture();
    final confirmed = await confirmClear();
    if (!owner.matches()) return;
  }
  Future<void> clearRuntimeDiagnostics() async {
    final owner = RuntimeRuleInteractionOwner.capture();
    final confirmed = await confirmClear();
    if (!owner.matches()) return;
  }
}
""",
            "ui/flutter/lib/rules/runtime_rule_widgets.dart":
                "onReviewRule(rule);",
            "ui/flutter/lib/diagnostics/runtime_observations_panel.dart":
                "onReviewAndAddRule(ruleDraft); "
                "onReviewAndEditRule(explanation.ruleOverlay!);",
            "ui/flutter/lib/diagnostics/diagnostics_page.dart":
                "onReviewAndAddRule: onReviewAndAddRule,",
            "ui/flutter/lib/home/home_page_presenter.dart":
                "controller.reviewAndAddRuleOverlay(); "
                "controller.reviewAndEditRuleOverlay();",
            "ui/flutter/lib/rules/runtime_config_panel.dart":
                "widget.onReviewAndAddRule(draft);",
            "ui/flutter/lib/rules/rules_page.dart":
                "onReviewAndAddRule: onReviewAndAddRule,",
            "ui/flutter/lib/rules/runtime_policy_panel.dart":
                "import 'path_order_editor.dart';",
        }

        def check_sources(
            current: dict[str, str],
        ) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_runtime_rule_interaction_owner_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/rules/runtime_rule_action_coordinator.dart",
                "runtimeConfig?.stateVersion == stateVersion",
                "true",
            ),
            (
                "ui/flutter/lib/rules/runtime_rule_action_coordinator.dart",
                "if (!owner.matches()) return;",
                "if (!active) return;",
            ),
            (
                "ui/flutter/lib/rules/runtime_rule_widgets.dart",
                "onReviewRule(rule);",
                "showRuleOverlayEditDialog();",
            ),
            (
                "ui/flutter/lib/home/home_page_presenter.dart",
                "controller.reviewAndAddRuleOverlay();",
                "controller.addRuleOverlay();",
            ),
            (
                "ui/flutter/lib/rules/runtime_config_panel.dart",
                "widget.onReviewAndAddRule(draft);",
                "import 'rule_overlay_dialog.dart';",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any("Runtime rule" in item for item in details),
                )

    def test_tunnel_start_revalidates_owner_and_never_returns_workspace(
        self,
    ) -> None:
        sources = {
            "ui/flutter/lib/diagnostics/"
            "tunnel_start_action_coordinator.dart": """
final class TunnelStartWorkspaceOwner {
  factory TunnelStartWorkspaceOwner.capture(current, requestedProfile) {
    return TunnelStartWorkspaceOwner(
      catalogStateVersion: catalog.stateVersion,
      activeProfileId: catalog.activeProfileId,
      profileContentSha256: profile.contentSha256,
    );
  }
  bool matches(current) =>
      catalog.stateVersion == catalogStateVersion &&
      catalog.activeProfileId == activeProfileId &&
      profile?.id == activeProfileId &&
      profile?.contentSha256 == profileContentSha256 &&
      activeSummary?.contentSha256 == profileContentSha256;
}
class TunnelStartActionCoordinator {
  Future<void> start() async {
    final owner = TunnelStartWorkspaceOwner.capture(
      currentWorkspace(),
      profile,
    );
    if (!await _prepareTunnelStart()) return;
    if (!owner.matches(currentWorkspace())) return;
    final permissionUpdate = await _requestNotificationPermission();
    final workspace = currentWorkspace();
    if (!owner.matches(workspace)) return;
    applyPermission(permissionUpdate);
    if (!owner.matches(currentWorkspace())) return;
    final startUpdate = await _startSavedProfile();
    applyStarted(startUpdate);
  }
}
""",
            "ui/flutter/lib/diagnostics/tunnel_command_coordinator.dart": """
class TunnelCommandCoordinator {
  Future<TunnelActionStateUpdate> startSavedProfile({
    required ProfileView profile,
  }) async {
    return tunnelStartActionUpdate(
      status: status,
      tabIndexAfterStart: 0,
    );
  }
}
""",
            "ui/flutter/lib/diagnostics/tunnel_action_state.dart": """
class TunnelActionStateUpdate {}
""",
            "ui/flutter/lib/home/home_controller_tunnel_actions.dart": """
final profileActionGeneration = _profileActionGeneration;
final smartRouting = _smartRouting;
final canSubmit = profileActionGeneration == _profileActionGeneration &&
    smartRouting == _smartRouting;
_applyTunnelActionState(update);
""",
            "ui/flutter/lib/home/home_controller_profile_actions.dart": """
void _beginProfileAction() {
  _profileActionGeneration += 1;
}
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_tunnel_start_workspace_owner_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_action_coordinator.dart",
                "catalog.stateVersion == catalogStateVersion",
                "true",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_action_coordinator.dart",
                "if (!owner.matches(currentWorkspace())) return;",
                "if (!isActive()) return;",
            ),
            (
                "ui/flutter/lib/diagnostics/tunnel_command_coordinator.dart",
                "return tunnelStartActionUpdate(",
                "return tunnelStartAppliedUpdate(",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "_applyTunnelActionState(update);",
                "_workspace = update.workspace;",
            ),
            (
                "ui/flutter/lib/home/home_controller_profile_actions.dart",
                "_profileActionGeneration += 1;",
                "_profileActionGeneration += 0;",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any("Tunnel Start" in item or "Profile actions" in item
                        for item in details),
                )

    def test_tunnel_start_permission_preserves_newer_operation_owner(
        self,
    ) -> None:
        sources = {
            "ui/flutter/lib/diagnostics/"
            "tunnel_start_action_coordinator.dart": """
class TunnelStartActionCoordinator {
  Future<void> start({
    required currentOperation,
    required applyPermission,
    required scheduleNoticeDismiss,
  }) async {
    final permissionOperationOwner = currentOperation();
    final permissionUpdate = await _requestNotificationPermission(
      current: permissionOperationOwner,
    );
    final ownsPermissionOperation = identical(
      currentOperation(),
      permissionOperationOwner,
    );
    applyPermission(
      ownsPermissionOperation
          ? permissionUpdate
          : tunnelNotificationPermissionPreserveOperationUpdate(
              result: permissionUpdate,
              current: currentOperation(),
            ),
    );
    if (ownsPermissionOperation && permissionUpdate.dismissNotice) {
      scheduleNoticeDismiss();
    }
  }
}
""",
            "ui/flutter/lib/diagnostics/tunnel_action_state.dart": """
TunnelNotificationPermissionUpdate
    tunnelNotificationPermissionPreserveOperationUpdate({
  required TunnelNotificationPermissionUpdate result,
  required UiOperationState current,
}) {
  return TunnelNotificationPermissionUpdate(
    permission: result.permission,
    operation: current,
  );
}
""",
            "ui/flutter/lib/home/home_controller_tunnel_actions.dart": """
void applyPermission(update) {
  _notificationPermissionSync.applyExplicitResult(
    permission: update.permission,
    applyPermission: (permission) {
      _notificationPermission = permission;
      _operation = update.operation;
    },
  );
}
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in (
                        check_tunnel_start_permission_operation_owner_boundary(
                            repository
                        )
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_action_coordinator.dart",
                "final permissionOperationOwner = currentOperation();",
                "final permissionOperationOwner = currentOperation;",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_action_coordinator.dart",
                "current: permissionOperationOwner,",
                "current: currentOperation(),",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_action_coordinator.dart",
                "final ownsPermissionOperation = identical(",
                "final ownsPermissionOperation = stale(",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_action_coordinator.dart",
                "ownsPermissionOperation\n"
                "          ? permissionUpdate",
                "true\n"
                "          ? permissionUpdate",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_action_coordinator.dart",
                "tunnelNotificationPermissionPreserveOperationUpdate(",
                "tunnelNotificationPermissionOverwriteOperationUpdate(",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_action_coordinator.dart",
                "result: permissionUpdate,",
                "result: null,",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_action_coordinator.dart",
                "current: currentOperation(),",
                "current: permissionOperationOwner,",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_action_coordinator.dart",
                "if (ownsPermissionOperation && "
                "permissionUpdate.dismissNotice)",
                "if (permissionUpdate.dismissNotice)",
            ),
            (
                "ui/flutter/lib/diagnostics/tunnel_action_state.dart",
                "permission: result.permission,",
                "permission: null,",
            ),
            (
                "ui/flutter/lib/diagnostics/tunnel_action_state.dart",
                "operation: current,",
                "operation: result.operation,",
            ),
            (
                "ui/flutter/lib/diagnostics/tunnel_action_state.dart",
                "operation: current,",
                "operation: current,\n"
                "    dismissNotice: true,",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "permission: update.permission,",
                "permission: permission,",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "_operation = update.operation;",
                "_operation = _operation;",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                self.assertIn(marker, mutated[relative])
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any(
                        "Tunnel Start" in item or "Home" in item
                        for item in details
                    ),
                    details,
                )

    def test_tunnel_start_result_preserves_newer_presentation_owner(
        self,
    ) -> None:
        sources = {
            "ui/flutter/lib/diagnostics/"
            "tunnel_start_action_coordinator.dart": """
typedef TunnelStartOperationProvider = UiOperationState Function();
typedef TunnelStartTabIndexProvider = int Function();

final class TunnelStartPresentationOwner {
  const TunnelStartPresentationOwner._({
    required this.operation,
    required this.tabIndex,
  });

  final UiOperationState operation;
  final int tabIndex;

  factory TunnelStartPresentationOwner.capture({
    required UiOperationState operation,
    required int tabIndex,
  }) {
    return TunnelStartPresentationOwner._(
      operation: operation,
      tabIndex: tabIndex,
    );
  }

  bool matches({
    required UiOperationState currentOperation,
    required int currentTabIndex,
  }) {
    return identical(currentOperation, operation) &&
        currentTabIndex == tabIndex;
  }
}

class TunnelStartActionCoordinator {
  Future<void> start({
    required TunnelStartOperationProvider currentOperation,
    required TunnelStartTabIndexProvider currentTabIndex,
  }) async {
    final presentationOwner = TunnelStartPresentationOwner.capture(
      operation: currentOperation(),
      tabIndex: currentTabIndex(),
    );
    final startUpdate = await _startSavedProfile();
    if (!isActive()) {
      return;
    }
    final ownsPresentation = presentationOwner.matches(
      currentOperation: currentOperation(),
      currentTabIndex: currentTabIndex(),
    );
    applyStarted(
      ownsPresentation
          ? startUpdate
          : tunnelStartAuthorityOnlyUpdate(result: startUpdate),
    );
  }
}
""",
            "ui/flutter/lib/diagnostics/tunnel_action_state.dart": """
TunnelActionStateUpdate tunnelStartAuthorityOnlyUpdate({
  required TunnelActionStateUpdate result,
}) {
  return TunnelActionStateUpdate(
    status: result.status,
    effect: result.effect,
    clearPathProbeResult: result.clearPathProbeResult,
    clearStartupSelfTestKey: result.clearStartupSelfTestKey,
  );
}
""",
            "ui/flutter/lib/home/home_controller_tunnel_actions.dart": """
Future<void> startTunnel({}) async {
  await startAction.start(
    currentOperation: () => _operation,
    currentTabIndex: () => _tabIndex,
    applyStarted: (update) {
      _applyTunnelActionState(update);
      _applyTunnelActionEffect(update);
    },
  );
}
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_tunnel_start_presentation_owner_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_action_coordinator.dart",
                "final UiOperationState operation;",
                "final Object operation;",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_action_coordinator.dart",
                "final int tabIndex;",
                "final String tabIndex;",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_action_coordinator.dart",
                "operation: operation,",
                "operation: currentOperation,",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_action_coordinator.dart",
                "tabIndex: tabIndex,",
                "tabIndex: 0,",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_action_coordinator.dart",
                "identical(currentOperation, operation)",
                "currentOperation == operation",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_action_coordinator.dart",
                "currentTabIndex == tabIndex",
                "true",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_action_coordinator.dart",
                "required TunnelStartOperationProvider currentOperation,",
                "required Object currentOperation,",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_action_coordinator.dart",
                "required TunnelStartTabIndexProvider currentTabIndex,",
                "required Object currentTabIndex,",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_action_coordinator.dart",
                "operation: currentOperation(),",
                "operation: staleOperation,",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_action_coordinator.dart",
                "tabIndex: currentTabIndex(),",
                "tabIndex: staleTabIndex,",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_action_coordinator.dart",
                "if (!isActive())",
                "if (false)",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_action_coordinator.dart",
                "currentOperation: currentOperation(),",
                "currentOperation: presentationOwner.operation,",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_action_coordinator.dart",
                "currentTabIndex: currentTabIndex(),",
                "currentTabIndex: presentationOwner.tabIndex,",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_action_coordinator.dart",
                "ownsPresentation\n"
                "          ? startUpdate",
                "true\n"
                "          ? startUpdate",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_start_action_coordinator.dart",
                "tunnelStartAuthorityOnlyUpdate(result: startUpdate)",
                "startUpdate",
            ),
            (
                "ui/flutter/lib/diagnostics/tunnel_action_state.dart",
                "status: result.status,",
                "status: previousStatus,",
            ),
            (
                "ui/flutter/lib/diagnostics/tunnel_action_state.dart",
                "effect: result.effect,",
                "effect: previousEffect,",
            ),
            (
                "ui/flutter/lib/diagnostics/tunnel_action_state.dart",
                "clearPathProbeResult: result.clearPathProbeResult,",
                "clearPathProbeResult: false,",
            ),
            (
                "ui/flutter/lib/diagnostics/tunnel_action_state.dart",
                "clearStartupSelfTestKey: result.clearStartupSelfTestKey,",
                "clearStartupSelfTestKey: false,",
            ),
            (
                "ui/flutter/lib/diagnostics/tunnel_action_state.dart",
                "clearStartupSelfTestKey: result.clearStartupSelfTestKey,",
                "clearStartupSelfTestKey: result.clearStartupSelfTestKey,\n"
                "    nextTabIndex: result.nextTabIndex,",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "currentTabIndex: () => _tabIndex,",
                "currentTabIndex: () => tabIndexAfterStart,",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "_applyTunnelActionState(update);",
                "_applyTunnelActionState(previous);",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "_applyTunnelActionEffect(update);",
                "_applyTunnelActionEffect(previous);",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                self.assertIn(marker, mutated[relative])
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any(
                        "Tunnel Start" in item or "Home" in item
                        for item in details
                    ),
                    details,
                )

    def test_notification_permission_result_revalidates_exact_owner(
        self,
    ) -> None:
        sources = {
            "ui/flutter/lib/diagnostics/"
            "notification_permission_sync_coordinator.dart": """
final class _NotificationPermissionSyncRequest {
  final int generation;
  Future<void> get done => _completion.future;

  void complete([Object? error, StackTrace? stackTrace]) {
    if (_completion.isCompleted) return;
    if (error == null) {
      _completion.complete();
    } else {
      _completion.completeError(error, stackTrace);
    }
  }
}

class NotificationPermissionSyncCoordinator {
  bool _inProgress = false;
  int _resultGeneration = 0;
  _NotificationPermissionSyncRequest? _pendingSync;

  void applyExplicitResult({
    required permission,
    required applyPermission,
  }) {
    _resultGeneration += 1;
    _pendingSync?.complete();
    _pendingSync = null;
    applyPermission(permission);
  }

  Future<void> sync({
    required loadStatus,
    required isActive,
    required applyPermission,
    bool ensureFreshAfterActive = false,
  }) {
    if (!isActive() || (_inProgress && !ensureFreshAfterActive)) {
      return Future<void>.value();
    }
    final request = _NotificationPermissionSyncRequest(
      generation: ++_resultGeneration,
    );
    if (_inProgress) {
      _pendingSync?.complete();
      _pendingSync = request;
    } else {
      _startSync(request);
    }
    return request.done;
  }

  void _startSync(_NotificationPermissionSyncRequest request) {
    if (!_accepts(request)) {
      request.complete();
      return;
    }
    _inProgress = true;
    unawaited(
      _runSync(request).then<void>(
        (_) => _finishSync(request),
        onError: (Object error, StackTrace stackTrace) {
          _finishSync(request, error, stackTrace);
        },
      ),
    );
  }

  Future<void> _runSync(_NotificationPermissionSyncRequest request) async {
    late final NotificationPermissionView permission;
    try {
      permission = await request.loadStatus();
    } catch (_) {
      return;
    }
    if (!_accepts(request)) return;
    request.applyPermission(permission);
  }

  void _finishSync(
    _NotificationPermissionSyncRequest request, [
    Object? error,
    StackTrace? stackTrace,
  ]) {
    _inProgress = false;
    request.complete(error, stackTrace);
    final pending = _pendingSync;
    _pendingSync = null;
    if (pending != null) {
      _startSync(pending);
    }
  }

  bool _accepts(_NotificationPermissionSyncRequest request) =>
      request.isActive() &&
      request.generation == _resultGeneration;
}
""",
            "ui/flutter/lib/home/home_controller_tunnel_actions.dart": """
Future<void> startTunnel({required confirmRecovery}) async {
  final commandGeneration = ++_tunnelCommandGeneration;
  applyPermission: (update) {
    if (commandGeneration != _tunnelCommandGeneration) return;
    _notificationPermissionSync.applyExplicitResult(
      permission: update.permission,
      applyPermission: (permission) {
        _commit(() {
          _notificationPermission = permission;
          _operation = update.operation;
        });
      },
    );
  };
}

Future<void> syncNotificationPermission({
  bool ensureFreshAfterActive = false,
}) {
  return _notificationPermissionSync.sync(
    loadStatus: _bridge.notificationPermissionStatus,
    isActive: () => isActive,
    ensureFreshAfterActive: ensureFreshAfterActive,
    applyPermission: (permission) =>
        _commit(() => _notificationPermission = permission),
  );
}
""",
            "ui/flutter/lib/home/home_controller.dart": """
void handleLifecycle(String state) {
  if (state == 'resumed') {
    unawaited(
      syncNotificationPermission(ensureFreshAfterActive: true),
    );
  }
}
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_notification_permission_result_owner_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/diagnostics/"
                "notification_permission_sync_coordinator.dart",
                "int _resultGeneration = 0;",
                "int _resultGeneration;",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "notification_permission_sync_coordinator.dart",
                "_resultGeneration += 1;",
                "_resultGeneration += 0;",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "notification_permission_sync_coordinator.dart",
                "    _pendingSync?.complete();\n"
                "    _pendingSync = null;",
                "    _pendingSync = null;",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "notification_permission_sync_coordinator.dart",
                "bool ensureFreshAfterActive = false,",
                "bool ensureFreshAfterActive = true,",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "notification_permission_sync_coordinator.dart",
                "(_inProgress && !ensureFreshAfterActive)",
                "_inProgress",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "notification_permission_sync_coordinator.dart",
                "generation: ++_resultGeneration,",
                "generation: _resultGeneration,",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "notification_permission_sync_coordinator.dart",
                "      _pendingSync?.complete();\n"
                "      _pendingSync = request;",
                "      return Future<void>.value();",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "notification_permission_sync_coordinator.dart",
                "_runSync(request).then<void>(",
                "_runSync(request).whenComplete(",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "notification_permission_sync_coordinator.dart",
                "_completion.completeError(error, stackTrace);",
                "_completion.complete();",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "notification_permission_sync_coordinator.dart",
                "    } catch (_) {\n"
                "      return;\n"
                "    }\n"
                "    if (!_accepts(request)) return;\n"
                "    request.applyPermission(permission);",
                "    } catch (_) {\n"
                "      request.applyPermission(permission);\n"
                "      return;\n"
                "    }\n"
                "    if (!_accepts(request)) return;",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "notification_permission_sync_coordinator.dart",
                "request.generation == _resultGeneration",
                "true",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "notification_permission_sync_coordinator.dart",
                "    final pending = _pendingSync;\n"
                "    _pendingSync = null;",
                "    final pending = _pendingSync;",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "notification_permission_sync_coordinator.dart",
                "request.complete(error, stackTrace);",
                "request.complete();",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "_notificationPermissionSync.applyExplicitResult(",
                "_notificationPermissionSync.applyUnownedResult(",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "_notificationPermission = permission;",
                "_notificationPermission = update.permission;",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "loadStatus: _bridge.notificationPermissionStatus,",
                "loadStatus: _bridge.ensureNotificationPermission,",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "ensureFreshAfterActive: ensureFreshAfterActive,",
                "ensureFreshAfterActive: false,",
            ),
            (
                "ui/flutter/lib/home/home_controller.dart",
                "syncNotificationPermission(ensureFreshAfterActive: true)",
                "syncNotificationPermission()",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                self.assertIn(marker, mutated[relative])
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any(
                        "notification permission" in item.lower()
                        or "Home" in item
                        for item in details
                    ),
                    details,
                )

    def test_platform_settings_result_revalidates_latest_intent(
        self,
    ) -> None:
        sources = {
            "ui/flutter/lib/diagnostics/platform_settings_coordinator.dart": """
class PlatformSettingsActionCoordinator {
  int _resultGeneration = 0;

  Future<void> open({
    required action,
    required openSettings,
    required currentOperation,
    required isActive,
    required applyUpdate,
    required scheduleNoticeDismiss,
  }) async {
    final resultGeneration = ++_resultGeneration;
    final operationOwner = currentOperation();
    try {
      await openSettings();
    } catch (error) {
      if (!isActive() ||
          resultGeneration != _resultGeneration ||
          !identical(currentOperation(), operationOwner)) return;
      applyUpdate(
        platformSettingsFailedUpdate(
          current: operationOwner,
          error: error,
        ),
      );
      return;
    }
    if (!isActive() ||
        resultGeneration != _resultGeneration ||
        !identical(currentOperation(), operationOwner)) return;
    final update = platformSettingsOpenedUpdate(
        current: operationOwner,
        action: action,
    );
    applyUpdate(update);
    if (update.dismissNotice) {
      scheduleNoticeDismiss();
    }
  }
}
""",
            "ui/flutter/lib/home/home_controller_runtime_actions.dart": """
Future<void> openAppSettings() => _openPlatformSettings(
  PlatformSettingsAction.appSettings,
  _bridge.openAppSettings,
);

Future<void> openBatteryOptimizationSettings() => _openPlatformSettings(
  PlatformSettingsAction.batteryOptimization,
  _bridge.openBatteryOptimizationSettings,
);

Future<void> _openPlatformSettings(action, openSettings) {
  return _platformSettingsAction.open(
    action: action,
    openSettings: openSettings,
    currentOperation: () => _operation,
    isActive: () => isActive,
    applyUpdate: (update) => _commit(() => _operation = update.operation),
    scheduleNoticeDismiss: _scheduleNoticeDismiss,
  );
}
""",
            "ui/flutter/lib/home/home_controller.dart": """
final _platformSettingsAction = PlatformSettingsActionCoordinator();
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_platform_settings_result_owner_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/diagnostics/platform_settings_coordinator.dart",
                "int _resultGeneration = 0;",
                "int _resultGeneration;",
            ),
            (
                "ui/flutter/lib/diagnostics/platform_settings_coordinator.dart",
                "final resultGeneration = ++_resultGeneration;",
                "final resultGeneration = _resultGeneration;",
            ),
            (
                "ui/flutter/lib/diagnostics/platform_settings_coordinator.dart",
                "final operationOwner = currentOperation();",
                "final operationOwner = currentOperation;",
            ),
            (
                "ui/flutter/lib/diagnostics/platform_settings_coordinator.dart",
                "resultGeneration != _resultGeneration ||\n"
                "          !identical(currentOperation(), operationOwner)",
                "!identical(currentOperation(), operationOwner)",
            ),
            (
                "ui/flutter/lib/diagnostics/platform_settings_coordinator.dart",
                "catch (error) {\n"
                "      if (!isActive() ||\n"
                "          resultGeneration != _resultGeneration ||\n"
                "          !identical(currentOperation(), operationOwner)",
                "catch (error) {\n"
                "      if (!isActive() ||\n"
                "          !identical(currentOperation(), operationOwner)",
            ),
            (
                "ui/flutter/lib/diagnostics/platform_settings_coordinator.dart",
                "!identical(currentOperation(), operationOwner)",
                "identical(currentOperation(), operationOwner)",
            ),
            (
                "ui/flutter/lib/diagnostics/platform_settings_coordinator.dart",
                "catch (error) {\n"
                "      if (!isActive() ||\n"
                "          resultGeneration != _resultGeneration ||\n"
                "          !identical(currentOperation(), operationOwner)",
                "catch (error) {\n"
                "      if (!isActive() ||\n"
                "          resultGeneration != _resultGeneration ||\n"
                "          identical(currentOperation(), operationOwner)",
            ),
            (
                "ui/flutter/lib/diagnostics/platform_settings_coordinator.dart",
                "final update = platformSettingsOpenedUpdate(\n"
                "        current: operationOwner,",
                "final update = platformSettingsOpenedUpdate(\n"
                "        current: currentOperation(),",
            ),
            (
                "ui/flutter/lib/diagnostics/platform_settings_coordinator.dart",
                "platformSettingsFailedUpdate(\n"
                "          current: operationOwner,",
                "platformSettingsFailedUpdate(\n"
                "          current: currentOperation(),",
            ),
            (
                "ui/flutter/lib/diagnostics/platform_settings_coordinator.dart",
                "      applyUpdate(\n"
                "        platformSettingsFailedUpdate(\n",
                "      applyUpdate(\n"
                "        platformSettingsOpenedUpdate(\n",
            ),
            (
                "ui/flutter/lib/diagnostics/platform_settings_coordinator.dart",
                "class PlatformSettingsActionCoordinator {",
                "class PlatformSettingsActionCoordinator {\n"
                "  const PlatformSettingsActionCoordinator();",
            ),
            (
                "ui/flutter/lib/home/home_controller_runtime_actions.dart",
                "return _platformSettingsAction.open(",
                "return PlatformSettingsActionCoordinator().open(",
            ),
            (
                "ui/flutter/lib/home/home_controller_runtime_actions.dart",
                "PlatformSettingsAction.batteryOptimization,",
                "PlatformSettingsAction.appSettings,",
            ),
            (
                "ui/flutter/lib/home/home_controller.dart",
                "PlatformSettingsActionCoordinator();",
                "const PlatformSettingsActionCoordinator();",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                self.assertIn(marker, mutated[relative])
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any(
                        "platform settings" in item.lower()
                        or "Home" in item
                        for item in details
                    ),
                    details,
                )

    def test_imported_rules_toggle_serializes_overlapping_intents(
        self,
    ) -> None:
        sources = {
            "ui/flutter/lib/rules/"
            "imported_rules_toggle_coordinator.dart": """
class ImportedRulesToggleActionCoordinator {
  ImportedRulesToggleActionCoordinator({required toggle}) : _toggle = toggle;
  final _toggle;
  Future<void> _serialTail = Future<void>.value();

  Future<void> setSmartRouting({
    required requestedValue,
    required currentValue,
    required currentOperation,
    required isActive,
    required applyUpdate,
    required scheduleNoticeDismiss,
  }) {
    final action = _serialTail.then(
      (_) => _setSmartRoutingOnce(
        requestedValue: requestedValue,
        currentValue: currentValue,
        currentOperation: currentOperation,
        isActive: isActive,
        applyUpdate: applyUpdate,
        scheduleNoticeDismiss: scheduleNoticeDismiss,
      ),
    );
    _serialTail = action.then<void>(
      (_) {},
      onError: (Object _, StackTrace __) {},
    );
    return action;
  }

  Future<void> _setSmartRoutingOnce({
    required requestedValue,
    required currentValue,
    required currentOperation,
    required isActive,
    required applyUpdate,
    required scheduleNoticeDismiss,
  }) async {
    if (!isActive()) return;
    final previousValue = currentValue();
    if (previousValue == requestedValue && !_toggle.hasPendingOutcome) return;
    applyUpdate(importedRulesToggleStartUpdate());
    try {
      final update = await _toggle.apply();
      if (!isActive()) return;
      applyUpdate(update);
    } finally {
      if (isActive()) {
        applyUpdate(importedRulesToggleFinishedUpdate());
      }
    }
  }
}
""",
            "ui/flutter/lib/home/home_controller_runtime_actions.dart": """
Future<void> setSmartRouting(bool value) {
  if (!_guardTunnelAuthorityMutation()) return Future<void>.value();
  return _importedRulesToggleAction.setSmartRouting(
    requestedValue: value,
    currentValue: () => _smartRouting,
    currentOperation: () => _operation,
    isActive: () => isActive,
  );
}
""",
            "ui/flutter/lib/home/home_controller.dart": """
void handleLifecycle(String state) {
  if (_importedRulesToggleAction.hasPendingOutcome) {
    unawaited(setSmartRouting(_smartRouting));
  }
}
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in (
                        check_imported_rules_toggle_intent_serialization_boundary(
                            repository
                        )
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/rules/"
                "imported_rules_toggle_coordinator.dart",
                "Future<void> _serialTail = Future<void>.value();",
                "Future<void>? _serialTail;",
            ),
            (
                "ui/flutter/lib/rules/"
                "imported_rules_toggle_coordinator.dart",
                "final action = _serialTail.then(",
                "final action = Future<void>.value().then(",
            ),
            (
                "ui/flutter/lib/rules/"
                "imported_rules_toggle_coordinator.dart",
                "_serialTail = action.then<void>(",
                "final ignored = action.then<void>(",
            ),
            (
                "ui/flutter/lib/rules/"
                "imported_rules_toggle_coordinator.dart",
                "onError: (Object _, StackTrace __) {},",
                "onError: (Object error, StackTrace stack) => throw error,",
            ),
            (
                "ui/flutter/lib/rules/"
                "imported_rules_toggle_coordinator.dart",
                "if (!isActive()) return;",
                "if (false) return;",
            ),
            (
                "ui/flutter/lib/rules/"
                "imported_rules_toggle_coordinator.dart",
                "final previousValue = currentValue();",
                "final previousValue = requestedValue;",
            ),
            (
                "ui/flutter/lib/home/home_controller_runtime_actions.dart",
                "return _importedRulesToggleAction.setSmartRouting(",
                "return importedRulesToggle.apply(",
            ),
            (
                "ui/flutter/lib/home/home_controller.dart",
                "unawaited(setSmartRouting(_smartRouting));",
                "unawaited(importedRulesToggle.apply(_smartRouting));",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                self.assertIn(marker, mutated[relative])
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any(
                        "imported rules toggle" in item.lower()
                        or "Home" in item
                        for item in details
                    ),
                    details,
                )

    def test_imported_rules_toggle_preserves_newer_operation_owner(
        self,
    ) -> None:
        sources = {
            "ui/flutter/lib/rules/"
            "imported_rules_toggle_coordinator.dart": """
class ImportedRulesToggleActionCoordinator {
  Future<void> _setSmartRoutingOnce({
    required requestedValue,
    required currentValue,
    required currentOperation,
    required isActive,
    required applyUpdate,
    required scheduleNoticeDismiss,
  }) async {
    applyUpdate(
      importedRulesToggleStartUpdate(
        requestedValue: requestedValue,
        current: currentOperation(),
      ),
    );
    final operationOwner = currentOperation();
    var finishOwner = operationOwner;
    var ownsOperation = true;
    try {
      final update = await _toggle.apply(
        current: operationOwner,
      );
      if (!isActive()) return;
      ownsOperation = identical(currentOperation(), operationOwner);
      applyUpdate(
        ownsOperation
            ? update
            : importedRulesTogglePreserveOperationUpdate(
                result: update,
                current: currentOperation(),
              ),
      );
      if (ownsOperation) {
        finishOwner = currentOperation();
      }
      if (ownsOperation && update.shouldDismissNotice) {
        scheduleNoticeDismiss();
      }
    } finally {
      if (isActive() &&
          ownsOperation &&
          identical(currentOperation(), finishOwner)) {
        applyUpdate(
          importedRulesToggleFinishedUpdate(
            currentValue: currentValue(),
            current: finishOwner,
          ),
        );
      }
    }
  }
}
""",
            "ui/flutter/lib/rules/imported_rules_toggle_state.dart": """
ImportedRulesToggleUiUpdate importedRulesTogglePreserveOperationUpdate({
  required ImportedRulesToggleUiUpdate result,
  required UiOperationState current,
}) {
  final runtimeMutation = result.runtimeMutation;
  return ImportedRulesToggleUiUpdate(
    smartRouting: result.smartRouting,
    operation: current,
    runtimeMutation: runtimeMutation == null
        ? null
        : RuntimeMutationUiUpdate(
            reloadAttempted: runtimeMutation.reloadAttempted,
            notice: null,
            tunnelAction: runtimeMutation.tunnelAction,
          ),
  );
}
""",
            "ui/flutter/lib/home/home_controller_runtime_actions.dart": """
Future<void> setSmartRouting(bool value) {
  return _importedRulesToggleAction.setSmartRouting(
    currentOperation: () => _operation,
    applyUpdate: (update) =>
        _commit(() => _applyImportedRulesToggleUpdate(update)),
  );
}
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in (
                        check_imported_rules_toggle_operation_owner_boundary(
                            repository
                        )
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/rules/"
                "imported_rules_toggle_coordinator.dart",
                "final operationOwner = currentOperation();",
                "final operationOwner = currentOperation;",
            ),
            (
                "ui/flutter/lib/rules/"
                "imported_rules_toggle_coordinator.dart",
                "current: operationOwner,",
                "current: currentOperation(),",
            ),
            (
                "ui/flutter/lib/rules/"
                "imported_rules_toggle_coordinator.dart",
                "ownsOperation = "
                "identical(currentOperation(), operationOwner);",
                "ownsOperation = true;",
            ),
            (
                "ui/flutter/lib/rules/"
                "imported_rules_toggle_coordinator.dart",
                "importedRulesTogglePreserveOperationUpdate(",
                "importedRulesToggleOverwriteOperationUpdate(",
            ),
            (
                "ui/flutter/lib/rules/"
                "imported_rules_toggle_coordinator.dart",
                "result: update,\n"
                "                current: currentOperation(),",
                "result: update,\n"
                "                current: operationOwner,",
            ),
            (
                "ui/flutter/lib/rules/"
                "imported_rules_toggle_coordinator.dart",
                "finishOwner = currentOperation();",
                "finishOwner = operationOwner;",
            ),
            (
                "ui/flutter/lib/rules/"
                "imported_rules_toggle_coordinator.dart",
                "if (ownsOperation && update.shouldDismissNotice)",
                "if (update.shouldDismissNotice)",
            ),
            (
                "ui/flutter/lib/rules/"
                "imported_rules_toggle_coordinator.dart",
                "ownsOperation &&\n"
                "          identical(currentOperation(), finishOwner)",
                "ownsOperation && true",
            ),
            (
                "ui/flutter/lib/rules/"
                "imported_rules_toggle_coordinator.dart",
                "current: finishOwner,",
                "current: currentOperation(),",
            ),
            (
                "ui/flutter/lib/rules/imported_rules_toggle_state.dart",
                "smartRouting: result.smartRouting,",
                "smartRouting: !result.smartRouting,",
            ),
            (
                "ui/flutter/lib/rules/imported_rules_toggle_state.dart",
                "operation: current,",
                "operation: result.operation,",
            ),
            (
                "ui/flutter/lib/rules/imported_rules_toggle_state.dart",
                "notice: null,",
                "notice: runtimeMutation.notice,",
            ),
            (
                "ui/flutter/lib/rules/imported_rules_toggle_state.dart",
                "tunnelAction: runtimeMutation.tunnelAction,",
                "tunnelAction: null,",
            ),
            (
                "ui/flutter/lib/home/home_controller_runtime_actions.dart",
                "_applyImportedRulesToggleUpdate(update)",
                "_applyRuntimeMutationUiUpdate(update)",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                self.assertIn(marker, mutated[relative])
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any(
                        "imported rules toggle" in item.lower()
                        or "Home" in item
                        for item in details
                    ),
                    details,
                )

    def test_tunnel_recovery_confirmation_keeps_exact_corrupt_owner(
        self,
    ) -> None:
        sources = {
            "ui/flutter/lib/diagnostics/"
            "tunnel_session_recovery_coordinator.dart": """
final class TunnelSessionRecoveryOwner {
  static TunnelSessionRecoveryOwner? capture(status) {
    final lifecycle = status.lifecycle;
    final session = lifecycle.session;
    if (lifecycle.state != TunnelLifecycleStateView.failed ||
        session is! CorruptTunnelSessionIdentityView) {
      return null;
    }
    return TunnelSessionRecoveryOwner._(session.snapshot);
  }
  bool matches(status) {
    final lifecycle = status.lifecycle;
    final session = lifecycle.session;
    return lifecycle.state == TunnelLifecycleStateView.failed &&
        session is CorruptTunnelSessionIdentityView &&
        session.snapshot == snapshot;
  }
}
class TunnelSessionRecoveryCoordinator {
  Future<bool> recoverIfRequired({
    required TunnelSessionStatusProvider currentStatus,
    required TunnelSessionRecoveryActiveChecker isActive,
  }) async {
    final owner = TunnelSessionRecoveryOwner.capture(current);
    if (!await confirm() || !isActive()) {
      return false;
    }
    final statusOwner = currentStatus();
    if (!owner.matches(statusOwner)) {
      return false;
    }
    await recover(owner.snapshot);
    if (!isActive() || !identical(currentStatus(), statusOwner)) {
      return false;
    }
    final status = await loadStatus();
    if (!isActive() || !identical(currentStatus(), statusOwner)) {
      return false;
    }
    if (status.lifecycle.state != TunnelLifecycleStateView.stopped ||
        status.lifecycle.session is! AbsentTunnelSessionIdentityView) {
      throw StateError('invalid');
    }
    applyStatus(status);
    return true;
  }
}
""",
            "ui/flutter/lib/home/home_controller_tunnel_actions.dart": """
Future<void> startTunnel({
  required Future<bool> Function() confirmRecovery,
}) async {
  final commandGeneration = ++_tunnelCommandGeneration;
  prepareTunnelStart: () => _recoverTunnelSessionIfRequired(
    confirmRecovery,
    isCurrent: () =>
        isActive && commandGeneration == _tunnelCommandGeneration,
  );
}
Future<bool> _recoverTunnelSessionIfRequired(
  Future<bool> Function() confirmRecovery, {
  required bool Function() isCurrent,
}) async {
  final recoveryRequired = true;
  final recovered = await recoverIfRequired(
    currentStatus: () => _tunnelStatus,
    recover: (expectedCorruptSnapshot) => _bridge.recoverTunnelSession(
      expectedCorruptSnapshot: expectedCorruptSnapshot,
    ),
    isActive: isCurrent,
  );
  if (recoveryRequired && recovered && isCurrent()) {
    verifyStopped();
  }
  return recovered;
}
Future<void> resolveTunnelFailure({
  required Future<bool> Function() confirmRecovery,
}) async {
  final commandGeneration = ++_tunnelCommandGeneration;
  await _recoverTunnelSessionIfRequired(
    confirmRecovery,
    isCurrent: () =>
        isActive && commandGeneration == _tunnelCommandGeneration,
  );
}
""",
            "ui/flutter/lib/bridge/netpilot_bridge.dart": """
Future<void> recoverTunnelSession({
  required CorruptTunnelSnapshotView expectedCorruptSnapshot,
}) async {
  if (currentCorruptSnapshot != expectedCorruptSnapshot) throw stale;
  await _hostControl.recoverTunnelSession(
    expectedCorruptSnapshot: expectedCorruptSnapshot,
  );
}
""",
            "ui/flutter/lib/bridge/host_control_coordinator.dart": """
Future<void> recoverTunnelSession({
  required CorruptTunnelSnapshotView expectedCorruptSnapshot,
}) async {
  if (corrupt != expectedCorruptSnapshot) throw stale;
  await _client.recoverTunnelSession(
    expectedCorruptSnapshot: expectedCorruptSnapshot,
  );
}
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_tunnel_recovery_confirmation_owner_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_session_recovery_coordinator.dart",
                "session.snapshot == snapshot",
                "true",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_session_recovery_coordinator.dart",
                "final statusOwner = currentStatus()",
                "final statusOwner = current",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_session_recovery_coordinator.dart",
                "owner.matches(statusOwner)",
                "owner.matches(current)",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_session_recovery_coordinator.dart",
                "identical(currentStatus(), statusOwner)",
                "owner.matches(currentStatus())",
            ),
            (
                "ui/flutter/lib/diagnostics/"
                "tunnel_session_recovery_coordinator.dart",
                "await recover(owner.snapshot)",
                "await recover(current.lifecycle.corruptSnapshot)",
            ),
            (
                "ui/flutter/lib/bridge/netpilot_bridge.dart",
                "currentCorruptSnapshot != expectedCorruptSnapshot",
                "currentCorruptSnapshot == null",
            ),
            (
                "ui/flutter/lib/bridge/host_control_coordinator.dart",
                "corrupt != expectedCorruptSnapshot",
                "corrupt == null",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "expectedCorruptSnapshot: expectedCorruptSnapshot",
                "expectedCorruptSnapshot: "
                "_tunnelStatus.lifecycle.corruptSnapshot!",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "required bool Function() isCurrent",
                "required bool Function() isActive",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "isActive: isCurrent",
                "isActive: () => true",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "isCurrent: () =>\n"
                "        isActive && commandGeneration == "
                "_tunnelCommandGeneration",
                "isCurrent: () => isActive",
            ),
            (
                "ui/flutter/lib/home/home_controller_tunnel_actions.dart",
                "final commandGeneration = ++_tunnelCommandGeneration;\n"
                "  await _recoverTunnelSessionIfRequired(",
                "final commandGeneration = _tunnelCommandGeneration;\n"
                "  await _recoverTunnelSessionIfRequired(",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any("recovery" in item.lower() for item in details),
                    details,
                )

    def test_control_plane_value_models_own_collection_snapshots(self) -> None:
        good_sources = {
            "ui/flutter/lib/bridge/control_v1_errors.dart": """
class NetPilotControlV1Exception {
  const NetPilotControlV1Exception()
      : fieldViolations = const {};
  NetPilotControlV1Exception.withFieldViolations(
    Map<String, String> fieldViolations,
  ) : fieldViolations =
          Map<String, String>.unmodifiable(fieldViolations);
}
class NetPilotMutationRecoveryPage {
  NetPilotMutationRecoveryPage(
    Iterable<NetPilotMutationStatus> mutations,
  ) : mutations =
          List<NetPilotMutationStatus>.unmodifiable(mutations);
}
""",
            "ui/flutter/lib/bridge/control_v1_host_commands.dart": """
class HostCommandTerminalErrorView {
  HostCommandTerminalErrorView(
    Map<String, String> fieldViolations,
  ) : fieldViolations =
          Map<String, String>.unmodifiable(fieldViolations);
}
class HostCommandRecoveryPage {
  HostCommandRecoveryPage(
    Iterable<HostCommandReceiptView> commands,
  ) : commands =
          List<HostCommandReceiptView>.unmodifiable(commands);
}
""",
            "ui/flutter/lib/bridge/host_command_recovery_coordinator.dart": """
class HostCommandRecoverySnapshot {
  HostCommandRecoverySnapshot(
    Iterable<HostCommandReceiptView> commands,
  ) : commands =
          List<HostCommandReceiptView>.unmodifiable(commands);
}
HostCommandRecoverySnapshot adapt(commands) =>
    HostCommandRecoverySnapshot(commands: commands);
""",
            "ui/flutter/lib/bridge/host_control_coordinator.dart": """
class HostControlAuthority {
  HostControlAuthority(
    Iterable<HostCommandReceiptView> nonterminalPublicCommands,
  ) : nonterminalPublicCommands =
          List<HostCommandReceiptView>.unmodifiable(
            nonterminalPublicCommands,
          );
}
""",
            "ui/flutter/lib/bridge/models/runtime_models.dart": """
class RuleOverlayDraft {
  RuleOverlayDraft(
    Iterable<PathRefView> candidatePaths,
  ) : candidatePaths =
          List<PathRefView>.unmodifiable(candidatePaths);
}
class CompileResultView {
  CompileResultView(
    Iterable<String> warnings,
    Iterable<CompiledRuntimeRuleView> runtimeRulesApplied,
  ) : warnings = List<String>.unmodifiable(warnings),
      runtimeRulesApplied =
          List<CompiledRuntimeRuleView>.unmodifiable(
            runtimeRulesApplied,
          );
}
""",
            "ui/flutter/lib/bridge/models/tunnel_models.dart": """
class TunnelFailureView {
  const TunnelFailureView.remote()
      : fieldViolations = const {},
        metadata = const {};
  const TunnelFailureView.local()
      : fieldViolations = const {},
        metadata = const {};
  TunnelFailureView.remoteWithDetails(
    Map<String, String> fieldViolations,
    Map<String, String> metadata,
  ) : fieldViolations =
          Map<String, String>.unmodifiable(fieldViolations),
      metadata = Map<String, String>.unmodifiable(metadata);
  TunnelFailureView.localWithDetails(
    Map<String, String> fieldViolations,
    Map<String, String> metadata,
  ) : fieldViolations =
          Map<String, String>.unmodifiable(fieldViolations),
      metadata = Map<String, String>.unmodifiable(metadata);
}
class TunnelRuntimeView {
  const TunnelRuntimeView() : events = const [];
  TunnelRuntimeView.withEvents(
    Iterable<TunnelRuntimeEventView> events,
  ) : events =
          List<TunnelRuntimeEventView>.unmodifiable(events);
}
""",
            "ui/flutter/lib/bridge/control_v1_adapters.dart": """
CompileResultView compile(warningList, rules) => CompileResultView(
  warnings: warningList,
  runtimeRulesApplied: rules,
);
TunnelRuntimeView runtime(value) {
  return TunnelRuntimeView.withEvents(
    events: runtime.events.map(_tunnelRuntimeEvent),
  );
}
TunnelFailureView failure(error, violations) {
  return TunnelFailureView.remoteWithDetails(
    fieldViolations: violations,
    metadata: error.metadata,
  );
}
""",
            "ui/flutter/lib/bridge/control_v1_client.dart": """
HostCommandRecoveryPage commands(values) => HostCommandRecoveryPage(
  commands: commands,
);
NetPilotMutationRecoveryPage mutations(listed) =>
    NetPilotMutationRecoveryPage(
      mutations: listed.mutations.map(_mutationStatus),
    );
HostCommandTerminalErrorView terminal(fields) =>
    HostCommandTerminalErrorView(fieldViolations: fields);
""",
            "ui/flutter/lib/bridge/mock_control_v1_client.dart": """
HostCommandTerminalErrorView terminal(fields) =>
    HostCommandTerminalErrorView(fieldViolations: fields);
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_control_plane_value_snapshot_immutability(
                        repository
                    )
                ]

        self.assertEqual(check_sources(good_sources), [])

        model_mutations = (
            (
                "ui/flutter/lib/bridge/control_v1_errors.dart",
                "fieldViolations = const {}",
                "fieldViolations = fieldViolations",
            ),
            (
                "ui/flutter/lib/bridge/control_v1_errors.dart",
                "Map<String, String>.unmodifiable(fieldViolations)",
                "fieldViolations",
            ),
            (
                "ui/flutter/lib/bridge/control_v1_errors.dart",
                "List<NetPilotMutationStatus>.unmodifiable(mutations)",
                "mutations",
            ),
            (
                "ui/flutter/lib/bridge/control_v1_host_commands.dart",
                "Map<String, String>.unmodifiable(fieldViolations)",
                "fieldViolations",
            ),
            (
                "ui/flutter/lib/bridge/control_v1_host_commands.dart",
                "List<HostCommandReceiptView>.unmodifiable(commands)",
                "commands",
            ),
            (
                "ui/flutter/lib/bridge/host_command_recovery_coordinator.dart",
                "List<HostCommandReceiptView>.unmodifiable(commands)",
                "commands",
            ),
            (
                "ui/flutter/lib/bridge/host_control_coordinator.dart",
                "List<HostCommandReceiptView>.unmodifiable(\n"
                "            nonterminalPublicCommands,\n"
                "          )",
                "nonterminalPublicCommands",
            ),
            (
                "ui/flutter/lib/bridge/models/runtime_models.dart",
                "List<PathRefView>.unmodifiable(candidatePaths)",
                "candidatePaths",
            ),
            (
                "ui/flutter/lib/bridge/models/runtime_models.dart",
                "List<String>.unmodifiable(warnings)",
                "warnings",
            ),
            (
                "ui/flutter/lib/bridge/models/runtime_models.dart",
                "List<CompiledRuntimeRuleView>.unmodifiable(\n"
                "            runtimeRulesApplied,\n"
                "          )",
                "runtimeRulesApplied",
            ),
            (
                "ui/flutter/lib/bridge/models/tunnel_models.dart",
                "fieldViolations = const {}",
                "fieldViolations = fieldViolations",
            ),
            (
                "ui/flutter/lib/bridge/models/tunnel_models.dart",
                "metadata = const {}",
                "metadata = metadata",
            ),
            (
                "ui/flutter/lib/bridge/models/tunnel_models.dart",
                "Map<String, String>.unmodifiable(fieldViolations)",
                "fieldViolations",
            ),
            (
                "ui/flutter/lib/bridge/models/tunnel_models.dart",
                "Map<String, String>.unmodifiable(metadata)",
                "metadata",
            ),
            (
                "ui/flutter/lib/bridge/models/tunnel_models.dart",
                "events = const []",
                "events = events",
            ),
            (
                "ui/flutter/lib/bridge/models/tunnel_models.dart",
                "List<TunnelRuntimeEventView>.unmodifiable(events)",
                "events",
            ),
        )
        for relative, marker, replacement in model_mutations:
            with self.subTest(model=relative, marker=marker):
                mutated = dict(good_sources)
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any(
                        "control-plane value snapshot invariant is missing"
                        in item
                        for item in details
                    )
                )

        adapter_mutations = (
            (
                "ui/flutter/lib/bridge/control_v1_adapters.dart",
                "warnings: warningList",
                "warnings: List.unmodifiable(warningList)",
            ),
            (
                "ui/flutter/lib/bridge/control_v1_adapters.dart",
                "runtimeRulesApplied: rules",
                "runtimeRulesApplied: List.unmodifiable(rules)",
            ),
            (
                "ui/flutter/lib/bridge/control_v1_adapters.dart",
                "return TunnelRuntimeView.withEvents(",
                "return TunnelRuntimeView(",
            ),
            (
                "ui/flutter/lib/bridge/control_v1_adapters.dart",
                "events: runtime.events.map(_tunnelRuntimeEvent)",
                "events: List.unmodifiable("
                "runtime.events.map(_tunnelRuntimeEvent))",
            ),
            (
                "ui/flutter/lib/bridge/control_v1_adapters.dart",
                "return TunnelFailureView.remoteWithDetails(",
                "return TunnelFailureView.remote(",
            ),
            (
                "ui/flutter/lib/bridge/control_v1_adapters.dart",
                "fieldViolations: violations",
                "fieldViolations: Map.unmodifiable(violations)",
            ),
            (
                "ui/flutter/lib/bridge/control_v1_adapters.dart",
                "metadata: error.metadata",
                "metadata: Map.unmodifiable(error.metadata)",
            ),
            (
                "ui/flutter/lib/bridge/control_v1_client.dart",
                "commands: commands",
                "commands: List.unmodifiable(commands)",
            ),
            (
                "ui/flutter/lib/bridge/control_v1_client.dart",
                "mutations: listed.mutations.map(_mutationStatus)",
                "mutations: List.unmodifiable("
                "listed.mutations.map(_mutationStatus))",
            ),
            (
                "ui/flutter/lib/bridge/control_v1_client.dart",
                "fieldViolations: fields",
                "fieldViolations: Map.unmodifiable(fields)",
            ),
            (
                "ui/flutter/lib/bridge/host_command_recovery_coordinator.dart",
                "commands: commands",
                "commands: List.unmodifiable(commands)",
            ),
            (
                "ui/flutter/lib/bridge/mock_control_v1_client.dart",
                "fieldViolations: fields",
                "fieldViolations: Map.unmodifiable(fields)",
            ),
        )
        for relative, marker, replacement in adapter_mutations:
            with self.subTest(adapter=relative, marker=marker):
                mutated = dict(good_sources)
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any(
                        "control-plane adapter must delegate snapshot "
                        "ownership"
                        in item
                        for item in details
                    )
                )

    def test_profile_workspace_owns_one_immutable_catalog_snapshot(
        self,
    ) -> None:
        good_sources = {
            "ui/flutter/lib/profile/profile_workspace_state.dart": """
class ProfileWorkspaceSnapshot {
  const ProfileWorkspaceSnapshot({
    required this.catalog,
  });

  const ProfileWorkspaceSnapshot.empty() : catalog = null;

  final ProfileListView? catalog;
  List<ProfileSummaryView> get profiles => catalog?.profiles ?? const [];
  CoreStateVersionView? get catalogStateVersion => catalog?.stateVersion;
  String get catalogActiveProfileId => catalog?.activeProfileId ?? '';
}

class CompiledProfilePreview {
  CompiledProfilePreview({
    required List<String> warnings,
    required List<CompiledRuntimeRuleView> runtimeRules,
  })  : warnings = List<String>.unmodifiable(warnings),
        runtimeRules =
            List<CompiledRuntimeRuleView>.unmodifiable(runtimeRules);
}
""",
            "ui/flutter/lib/profile/profile_restore_coordinator.dart": """
ProfileListView? initial(plan) {
  return plan.workspace.catalog;
}
""",
            "ui/flutter/lib/profile/profile_workflow_coordinator.dart": """
ProfileListView current() {
  final catalog = current.catalog;
  return catalog;
}
""",
            "ui/flutter/lib/home/home_controller_tunnel_actions.dart": """
_workspace = _workspace.clearPathProbe();
""",
        }

        def check_sources(sources: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in sources.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_profile_workspace_snapshot_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(good_sources), [])

        mutations = {
            "required this.catalog": "required this.profiles",
            "catalog?.profiles ?? const []": "profiles",
            "catalog?.stateVersion": "catalogStateVersion",
            "catalog?.activeProfileId ?? ''": "catalogActiveProfileId",
            "warnings = List<String>.unmodifiable(warnings)":
                "warnings = warnings",
            "runtimeRules =\n"
            "            List<CompiledRuntimeRuleView>.unmodifiable(runtimeRules)":
                "runtimeRules = runtimeRules",
            "return plan.workspace.catalog;":
                "return ProfileListView(profiles: plan.workspace.profiles);",
            "_workspace = _workspace.clearPathProbe();":
                "_workspace = ProfileWorkspaceSnapshot.empty();",
        }
        for marker, replacement in mutations.items():
            with self.subTest(marker=marker):
                mutated = {
                    relative: source.replace(marker, replacement)
                    for relative, source in good_sources.items()
                }
                self.assertTrue(check_sources(mutated))

    def test_android_preflight_owns_one_fail_closed_device_snapshot(
        self,
    ) -> None:
        good_source = """
if [[ -n "$ADB_SERIAL" &&
    ! "$ADB_SERIAL" =~ ^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$ ]]; then
    exit 2
fi
if ! run_capture_status "adb-devices.txt" "$ADB_BIN" devices -l; then
    device_status=adb_query_failed
fi
mapfile -t device_records < <(
    awk '{ print }' "$OUT_DIR/adb-devices.txt"
)
selected_device_adb_state="missing"
if [[ "$selected_device_adb_state" != device ]]; then
    echo device_status=selected_device_not_online
fi
ADB=("$ADB_BIN" -s "$ADB_SERIAL")
if run_capture_status "adb-selected-device-state.txt" "${ADB[@]}" get-state; then
    selected_device_probe_state=device
fi
echo device_status=selected_device_unreachable
if run_capture_status "adb-install.txt" "${ADB[@]}" install -r "$APK_PATH"; then
    install_status=succeeded
fi
case "$device_status" in
    selected_device_not_online) overall_status="blocked_selected_device_not_online" ;;
    selected_device_unreachable) overall_status="blocked_selected_device_unreachable" ;;
    *) overall_status="blocked_unknown_device_status" ;;
esac
"""

        def check_source(source: str) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                script = repository / "scripts/android-preflight.sh"
                script.parent.mkdir(parents=True)
                script.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_android_preflight_selected_device_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_source(good_source), [])
        mutations = {
            '! "$ADB_SERIAL" =~ ^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$':
                'false',
            'if ! run_capture_status "adb-devices.txt" "$ADB_BIN" devices -l; then':
                'if ! run_capture "adb-devices.txt" "$ADB_BIN" devices -l; then',
            "mapfile -t device_records < <(": "mapfile -t online_devices < <(",
            '"$OUT_DIR/adb-devices.txt"': '"$OUT_DIR/another-snapshot.txt"',
            'selected_device_adb_state="missing"':
                'selected_device_adb_state="device"',
            'if [[ "$selected_device_adb_state" != device ]]; then':
                "if false; then",
            "device_status=selected_device_not_online":
                "device_status=package_not_installed",
            (
                'run_capture_status "adb-selected-device-state.txt" '
                '"${ADB[@]}" get-state'
            ): "true",
            'run_capture_status "adb-install.txt" "${ADB[@]}" install -r "$APK_PATH"':
                'run_capture_status "adb-install.txt" "${ADB[@]}" install "$APK_PATH"',
            "device_status=selected_device_unreachable":
                "device_status=package_not_installed",
            'overall_status="blocked_selected_device_not_online"':
                'overall_status="device_needs_install"',
            'overall_status="blocked_selected_device_unreachable"':
                'overall_status="device_needs_install"',
            '*) overall_status="blocked_unknown_device_status" ;;':
                '*) overall_status="host_ready" ;;',
        }
        for marker, replacement in mutations.items():
            with self.subTest(marker=marker):
                self.assertTrue(check_source(good_source.replace(marker, replacement)))

        probe = (
            'run_capture_status "adb-selected-device-state.txt" '
            '"${ADB[@]}" get-state'
        )
        install = (
            'run_capture_status "adb-install.txt" '
            '"${ADB[@]}" install -r "$APK_PATH"'
        )
        reordered = (
            good_source.replace(probe, "__PROBE__")
            .replace(install, probe)
            .replace("__PROBE__", install)
        )
        self.assertTrue(
            any(
                "probe get-state before any install" in detail
                for detail in check_source(reordered)
            )
        )

    def test_compiled_preview_requires_exact_draft_core_and_report_owner(
        self,
    ) -> None:
        good_sources = {
            "ui/flutter/lib/profile/profile_workspace_state.dart": """
void updateProfiles() {
  final previewVersion = compiledPreview.sourceStateVersion;
  previewVersion.covers(catalog.stateVersion);
}
void updateRuntimeConfig() {
  compiledPreview.sourceStateVersion == runtimeConfig.stateVersion;
}
void applyProfileArtifactPreview({
  required String sourceName,
  required String? baseProfileContentSha256,
}) {
  if (preview.baseProfileId != boundProfileId) return;
}
""",
            "ui/flutter/lib/diagnostics/diagnostic_export.dart": """
enum DiagnosticFlutterCompiledPreviewBindingV1 { exactBoundDraft }
class DiagnosticFlutterCompiledPreviewCandidateV1 {}
class DiagnosticCompiledPreviewSnapshotV1 {}
void capture() {
  DiagnosticFlutterCompiledPreviewBindingV1.exactBoundDraft;
  candidate.editorContentSha256 != contentSha256;
  selectedProfile.contentSha256 != baseProfileContentSha256;
  runtimeConfigSnapshot.stateVersion != sourceStateVersion;
  validUntilUnixSeconds * 1000 <= captureCompletedUnixMs;
  degradedReasons.add('flutter_compiled_preview_context_unavailable');
}
final lines = [
  'diagnostics_flutter_compiled_preview_binding=exact_bound_draft',
  'diagnostics_flutter_compiled_preview_included=true',
];
""",
            "ui/flutter/lib/diagnostics/diagnostic_export_action_coordinator.dart": """
Future<void> export() async {
  final compiledPreviewSnapshot = currentCompiledPreview();
  final startUpdate = diagnosticExportStartUpdate(currentOperation());
  applyStart(startUpdate);
  final result = await _exportDiagnostics(
    compiledPreview: compiledPreviewSnapshot,
  );
}
""",
            "ui/flutter/lib/home/home_controller_runtime_actions.dart": """
final candidate = DiagnosticFlutterCompiledPreviewCandidateV1(
  preview: compiledPreview,
);
currentCompiledPreview: () => compiledPreviewCandidate,
compiledWarnings: capture.compiledPreviewSnapshot?.warnings,
compiledRuntimeRules: capture.compiledPreviewSnapshot?.runtimeRules,
compiledConfigHash: capture.compiledPreviewSnapshot?.configHash,
""",
        }

        def check_sources(sources: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in sources.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_compiled_preview_owner_boundary(repository)
                ]

        self.assertEqual(check_sources(good_sources), [])

        without_core_fence = dict(good_sources)
        without_core_fence[
            "ui/flutter/lib/diagnostics/diagnostic_export.dart"
        ] = without_core_fence[
            "ui/flutter/lib/diagnostics/diagnostic_export.dart"
        ].replace(
            "runtimeConfigSnapshot.stateVersion != sourceStateVersion",
            "runtimeConfigSnapshot.stateVersion == sourceStateVersion",
        )
        self.assertTrue(
            any(
                "compiled preview exact-owner invariant is missing" in item
                for item in check_sources(without_core_fence)
            )
        )

        without_deadline_fence = dict(good_sources)
        without_deadline_fence[
            "ui/flutter/lib/diagnostics/diagnostic_export.dart"
        ] = without_deadline_fence[
            "ui/flutter/lib/diagnostics/diagnostic_export.dart"
        ].replace(
            "validUntilUnixSeconds * 1000 <= captureCompletedUnixMs",
            "validUntilUnixSeconds * 1000 > captureCompletedUnixMs",
        )
        self.assertTrue(
            any(
                "compiled preview exact-owner invariant is missing" in item
                for item in check_sources(without_deadline_fence)
            )
        )

        listener_before_freeze = dict(good_sources)
        listener_before_freeze[
            "ui/flutter/lib/diagnostics/diagnostic_export_action_coordinator.dart"
        ] = listener_before_freeze[
            "ui/flutter/lib/diagnostics/diagnostic_export_action_coordinator.dart"
        ].replace(
            "  final compiledPreviewSnapshot = currentCompiledPreview();\n"
            "  final startUpdate = "
            "diagnosticExportStartUpdate(currentOperation());\n"
            "  applyStart(startUpdate);",
            "  final startUpdate = "
            "diagnosticExportStartUpdate(currentOperation());\n"
            "  applyStart(startUpdate);\n"
            "  final compiledPreviewSnapshot = currentCompiledPreview();",
        )
        self.assertTrue(
            any(
                "frozen before listeners" in item
                for item in check_sources(listener_before_freeze)
            )
        )

        raw_report_cache = dict(good_sources)
        raw_report_cache[
            "ui/flutter/lib/home/home_controller_runtime_actions.dart"
        ] = raw_report_cache[
            "ui/flutter/lib/home/home_controller_runtime_actions.dart"
        ].replace(
            "capture.compiledPreviewSnapshot?.warnings",
            "workspaceSnapshot.compiledPreview.warnings",
        )
        self.assertTrue(
            any(
                "must not consume raw compiled preview cache" in item
                for item in check_sources(raw_report_cache)
            )
        )

    def test_diagnostic_profile_detail_requires_fresh_exact_core_snapshot(
        self,
    ) -> None:
        source_repository = Path(__file__).resolve().parents[2]
        relatives = (
            "ui/flutter/lib/diagnostics/diagnostic_export.dart",
            "ui/flutter/lib/diagnostics/diagnostic_export_action_coordinator.dart",
            "ui/flutter/lib/diagnostics/diagnostic_export_coordinator.dart",
            "ui/flutter/lib/home/home_controller_runtime_actions.dart",
        )
        mutations = (
            (
                "ui/flutter/lib/diagnostics/diagnostic_export.dart",
                "detail.stateVersion != runtimeConfigSnapshot.stateVersion",
                "detail.stateVersion == runtimeConfigSnapshot.stateVersion",
                "diagnostic profile-detail exact-Core invariant is missing",
            ),
            (
                "ui/flutter/lib/diagnostics/diagnostic_export.dart",
                "core.op130.stateVersion == detail.stateVersion",
                "core.op130.stateVersion != detail.stateVersion",
                "diagnostic profile-detail exact-Core invariant is missing",
            ),
            (
                "ui/flutter/lib/diagnostics/diagnostic_export.dart",
                "final String profileId;\n  final String contentSha256;",
                "final String profileId;\n"
                "  final ProfileView cachedProfile;\n"
                "  final String contentSha256;",
                "diagnostic profile candidate must not retain cached profile detail",
            ),
            (
                "ui/flutter/lib/diagnostics/diagnostic_export.dart",
                "..._diagnosticCoreOperationLines('op130', vector.core.op130),",
                "..._diagnosticCoreOperationLines('op110', vector.core.op110),",
                "diagnostic profile-detail exact-Core invariant is missing",
            ),
            (
                "ui/flutter/lib/diagnostics/diagnostic_export_action_coordinator.dart",
                "DiagnosticFlutterProfileCandidateV1.fromProfile(",
                "ProfileView.fromJson(",
                "diagnostic profile owner must be copied before listeners",
            ),
            (
                "ui/flutter/lib/diagnostics/diagnostic_export_coordinator.dart",
                "loadProfileDetail: _loadProfileDetail,",
                "loadProfileDetail: null,",
                "diagnostic profile-detail exact-Core invariant is missing",
            ),
            (
                "ui/flutter/lib/home/home_controller_runtime_actions.dart",
                "profile: capture.profileSnapshot,",
                "profile: profileSnapshot,",
                "diagnostic report must not consume cached profile detail",
            ),
        )

        for target_relative, old, new, expected in mutations:
            with (
                self.subTest(target=target_relative, mutation=old),
                tempfile.TemporaryDirectory() as directory,
            ):
                repository = Path(directory)
                for relative in relatives:
                    source = source_repository / relative
                    target = repository / relative
                    target.parent.mkdir(parents=True, exist_ok=True)
                    target.write_text(
                        source.read_text(encoding="utf-8"),
                        encoding="utf-8",
                    )

                self.assertEqual(
                    [],
                    check_diagnostic_profile_detail_owner_boundary(repository),
                )
                target = repository / target_relative
                source = target.read_text(encoding="utf-8")
                self.assertEqual(source.count(old), 1)
                target.write_text(source.replace(old, new, 1), encoding="utf-8")

                violations = check_diagnostic_profile_detail_owner_boundary(
                    repository
                )
                self.assertTrue(
                    any(expected in item.detail for item in violations),
                    [item.detail for item in violations],
                )

    def test_startup_self_test_requires_exact_runtime_owner_end_to_end(
        self,
    ) -> None:
        good_sources = {
            "ui/flutter/lib/diagnostics/startup_self_test_state.dart": """
final class StartupSelfTestOwnerV1 {
  final RuntimeEvidenceOwner runtimeOwner;
  final int controlPort;
}
void start() {
  currentRuntimeEvidenceOwner();
  final sameRun = currentOwner == nextOwner;
}
bool finish() {
  return currentKey == resultKey && currentOwner == resultOwner;
}
""",
            "ui/flutter/lib/diagnostics/startup_self_test_coordinator.dart": """
typedef Runner = void Function(StartupSelfTestOwnerV1 owner,);
void run() {
  currentOwner: state.owner,
  runSelfTest(profile, update.key, update.owner!);
  resultOwner: owner,
}
""",
            "ui/flutter/lib/home/home_controller.dart": """
StartupSelfTestOwnerV1? _startupSelfTestOwner;
final snapshot = StartupSelfTestSnapshot(
  owner: _startupSelfTestOwner,
);
""",
            "ui/flutter/lib/home/home_controller_tunnel_actions.dart": """
void probe() {
  startupSelfTestResetUpdate(key: key);
  owner: owner,
  _startupSelfTestOwner = update.owner;
  startupSelfTestOwnerMatchesStatus(
    owner: startupOwner,
    status: update.status,
  );
  _assignStartupSelfTestState(startupSelfTestResetUpdate());
}
""",
            "ui/flutter/lib/diagnostics/diagnostic_export.dart": """
class DiagnosticFlutterStartupSelfTestCandidateV1 {}
class DiagnosticStartupSelfTestSnapshotV1 {}
void capture() {
  final startupSelfTestOwnerBefore = before;
  final startupSelfTestOwnerAfter = after;
  if (candidateOwner != ownerBefore || candidateOwner != ownerAfter) return;
  degradedReasons.add('flutter_startup_self_test_context_unavailable');
}
final lines = [
  'diagnostics_flutter_startup_self_test_binding=exact_runtime_owner',
  'diagnostics_flutter_startup_self_test_included=true',
];
""",
            "ui/flutter/lib/diagnostics/diagnostic_export_coordinator.dart": """
void export({
  DiagnosticFlutterStartupSelfTestCandidateV1? startupSelfTest,
}) {
  build(startupSelfTest: startupSelfTest,);
}
""",
            "ui/flutter/lib/home/home_controller_runtime_actions.dart": """
void export() {
  final candidate = DiagnosticFlutterStartupSelfTestCandidateV1();
  currentStartupSelfTest: () => startupSelfTestCandidate,
  buildReport: (capture) {
    return DiagnosticReportInput(
      startupSelfTestOutcome: capture.startupSelfTestSnapshot?.outcome,
      startupSelfTestError: capture.startupSelfTestSnapshot?.error,
      startupSelfTestAttemptCount:
          capture.startupSelfTestSnapshot?.attemptCount,
    );
  },
  maxObservations: 1,
}
""",
            "ui/flutter/lib/diagnostics/diagnostic_report.dart": """
class Input {
  final StartupSelfTestOutcome? startupSelfTestOutcome;
}
final line = 'startup_self_test_available=true';
""",
            "ui/flutter/lib/diagnostics/diagnostic_export_action_coordinator.dart": """
void export() async {
  final startupSelfTestSnapshot = currentStartupSelfTest();
  final startUpdate = diagnosticExportStartUpdate(currentOperation());
  applyStart(startUpdate);
  final result = await _exportDiagnostics(
    startupSelfTest: startupSelfTestSnapshot,
  );
}
""",
        }

        def check_sources(sources: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in sources.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_startup_self_test_owner_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(good_sources), [])

        without_result_owner = dict(good_sources)
        without_result_owner[
            "ui/flutter/lib/diagnostics/startup_self_test_state.dart"
        ] = without_result_owner[
            "ui/flutter/lib/diagnostics/startup_self_test_state.dart"
        ].replace(
            "return currentKey == resultKey && currentOwner == resultOwner;",
            "return currentKey == resultKey;",
        )
        self.assertTrue(
            any(
                "startup self-test exact-owner invariant is missing" in item
                for item in check_sources(without_result_owner)
            )
        )

        without_status_invalidation = dict(good_sources)
        without_status_invalidation[
            "ui/flutter/lib/home/home_controller_tunnel_actions.dart"
        ] = without_status_invalidation[
            "ui/flutter/lib/home/home_controller_tunnel_actions.dart"
        ].replace(
            "startupSelfTestOwnerMatchesStatus(",
            "startupSelfTestOwnerIgnored(",
        )
        self.assertTrue(
            any(
                "startup self-test exact-owner invariant is missing" in item
                for item in check_sources(without_status_invalidation)
            )
        )

        listener_before_freeze = dict(good_sources)
        listener_before_freeze[
            "ui/flutter/lib/diagnostics/diagnostic_export_action_coordinator.dart"
        ] = listener_before_freeze[
            "ui/flutter/lib/diagnostics/diagnostic_export_action_coordinator.dart"
        ].replace(
            "  final startupSelfTestSnapshot = currentStartupSelfTest();\n"
            "  final startUpdate = "
            "diagnosticExportStartUpdate(currentOperation());\n"
            "  applyStart(startUpdate);",
            "  final startUpdate = "
            "diagnosticExportStartUpdate(currentOperation());\n"
            "  applyStart(startUpdate);\n"
            "  final startupSelfTestSnapshot = currentStartupSelfTest();",
        )
        self.assertTrue(
            any(
                "frozen before listeners" in item
                for item in check_sources(listener_before_freeze)
            )
        )

        raw_report_cache = dict(good_sources)
        raw_report_cache[
            "ui/flutter/lib/home/home_controller_runtime_actions.dart"
        ] = raw_report_cache[
            "ui/flutter/lib/home/home_controller_runtime_actions.dart"
        ].replace(
            "capture.startupSelfTestSnapshot?.outcome",
            "_startupSelfTestOutcome",
        )
        self.assertTrue(
            any(
                "must not consume raw startup self-test cache" in item
                for item in check_sources(raw_report_cache)
            )
        )

    def test_diagnostic_report_context_requires_capture_owned_reads(
        self,
    ) -> None:
        good_sources = {
            "ui/flutter/lib/app_strings.dart": """
AppLanguage appLanguageFromCode(String value) {
  final primaryTag = value.trim().toLowerCase().split('-').first;
  return primaryTag == 'en' ? AppLanguage.en : AppLanguage.zh;
}
""",
            "ui/flutter/lib/diagnostics/diagnostic_export.dart": """
final class DiagnosticExportRequestContextV1 {
  final evidenceLevel;
  final maxObservations;
  final maxMetricSamples;
}
enum DiagnosticHostPreferencesBindingV1 {
  stableWithinHostBracket,
}
enum DiagnosticReportLanguageBindingV1 {
  stableHostPreferences,
  deterministicFallback,
}
enum DiagnosticNotificationPermissionBindingV1 {
  freshPointRead,
}
class DiagnosticExportCapture {
  DiagnosticExportCapture({
    required this.requestContext,
  });
  final DiagnosticExportRequestContextV1 requestContext;
  DiagnosticReportLanguageBindingV1 get reportLanguageBinding =>
      hostPreferencesSnapshot == null
          ? DiagnosticReportLanguageBindingV1.deterministicFallback
          : DiagnosticReportLanguageBindingV1.stableHostPreferences;
  String get reportLanguageTag =>
      appLanguageFromCode(hostPreferencesSnapshot?.language ?? 'en').code;
  int get reportGeneratedAtUnixMs => captureVector.captureCompletedUnixMs;
  DiagnosticReportRenderContextV1 get reportRenderContext =>
      DiagnosticReportRenderContextV1(
        evidenceLevel: requestContext.evidenceLevel,
        runtimeObservationExportLimit: requestContext.maxObservations,
        runtimeMetricSampleExportLimit: requestContext.maxMetricSamples,
      );
}
Future<void> capture() async {
  final requestContext = DiagnosticExportRequestContextV1();
  final tunnelStatusBefore = await loadTunnelStatus();
  final preferencesBefore = loadUiPreferences();
  if (beforeValue.generation != afterValue.generation) return;
  DiagnosticHostPreferencesBindingV1.stableWithinHostBracket;
  DiagnosticNotificationPermissionBindingV1.freshPointRead;
  if (hostPreferencesSnapshot.smartRouting != previewSmartRouting) return;
  degradedReasons.add('host_preferences_context_unavailable');
  degradedReasons.add('notification_permission_context_unavailable');
  final preferencesAfter = loadUiPreferences();
  final tunnelStatusAfter = await loadTunnelStatus();
}
String buildDiagnosticExportText({
  required DiagnosticExportCapture capture,
}) {
  final evidenceLevel = capture.requestContext.evidenceLevel;
  return evidenceLevel.toString();
}
final lines = [
  'diagnostics_export_request_context=capture_owned_v1',
  'diagnostics_export_request_evidence_level=summary',
  'diagnostics_export_request_observation_limit=1',
  'diagnostics_export_request_metric_sample_limit=1',
  'diagnostics_host_preferences_binding=stable_within_host_bracket',
  'diagnostics_host_preferences_included=true',
  'diagnostics_report_language_binding=stable_host_preferences',
  'diagnostics_report_language_tag=en',
  'diagnostics_report_clock_source=capture_completed_unix_ms',
  'diagnostics_notification_permission_binding=fresh_point_read',
  'diagnostics_notification_permission_included=true',
];
""",
            "ui/flutter/lib/diagnostics/diagnostic_export_coordinator.dart": """
class Coordinator {
  Coordinator({
    required DiagnosticExportUiPreferencesLoader loadUiPreferences,
    required DiagnosticExportNotificationPermissionLoader
        loadNotificationPermission,
  });
  void export() {
    buildDiagnosticExportBundle(
      loadUiPreferences: _loadUiPreferences,
      loadNotificationPermission: _loadNotificationPermission,
    );
    diagnosticExportFileName(
      bundle.capture.reportGeneratedAt,
    );
  }
}
""",
            "ui/flutter/lib/home/home_controller_runtime_actions.dart": """
final coordinator = DiagnosticExportCoordinator(
  loadUiPreferences: _bridge.loadUiPreferences,
  loadNotificationPermission: _bridge.notificationPermissionStatus,
);
void export() {
  buildReport: (capture) {
    final smartRouting = diagnosticSmartRoutingAuthority(
      runtimeConfig: capture.runtimeConfigSnapshot,
      hostPreference: capture.hostPreferencesSnapshot?.smartRouting,
      frozenUiValue: smartRoutingSnapshot,
    );
    return DiagnosticReportInput(
      renderContext: capture.reportRenderContext,
      smartRouting: smartRouting.enabled,
      smartRoutingAuthority: smartRouting.source,
      notificationPermission:
          capture.notificationPermissionSnapshot?.toView(),
    );
  },
  maxObservations: 1,
}
""",
            "ui/flutter/lib/diagnostics/diagnostic_smart_routing_authority.dart": """
void diagnosticSmartRoutingAuthority({
  required runtimeConfig,
  required hostPreference,
  required frozenUiValue,
}) {
  final routingPolicy = runtimeConfig?.routingPolicy;
  if (routingPolicy?.authoritative == true) {
    DiagnosticSmartRoutingAuthority(
      enabled: routingPolicy!.dynamicRulesEnabled!,
      source: 'core_routing_policy',
    );
  }
  if (hostPreference != null) {
    DiagnosticSmartRoutingAuthority(
      enabled: hostPreference,
      source: 'host_preferences',
    );
  }
  DiagnosticSmartRoutingAuthority(
    enabled: frozenUiValue,
    source: 'frozen_ui_snapshot',
  );
}
""",
            "ui/flutter/lib/home/home_page_presenter.dart": """
void export() {
  controller.exportDiagnostics(evidenceLevel: evidenceLevel);
}
""",
            "ui/flutter/lib/diagnostics/diagnostic_report.dart": """
final class DiagnosticReportRenderContextV1 {
  DiagnosticReportRenderContextV1() {
    if (languageTag != strings.language.code) throw FormatException();
    'diagnostic report export limits must be non-negative';
    'diagnostic report generation time must be positive';
  }
}
class DiagnosticReportInput {
  DiagnosticReportInput({
    required this.renderContext,
  });
  final DiagnosticReportRenderContextV1 renderContext;
  final bool? smartRouting;
  final String smartRoutingAuthority;
}
final lines = [
  'smart_routing_available=true',
  'smart_routing_authority=core_routing_policy',
  'effective_rule_stack_available=true',
];
""",
            "ui/flutter/lib/diagnostics/diagnostic_findings.dart": """
void findings({
  required bool? smartRouting,
}) {
  if (smartRouting == false) return;
  if (smartRouting == true && candidate == null) return;
}
""",
        }

        def check_sources(sources: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in sources.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_diagnostic_report_context_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(good_sources), [])

        exact_only_language = dict(good_sources)
        exact_only_language["ui/flutter/lib/app_strings.dart"] = (
            exact_only_language["ui/flutter/lib/app_strings.dart"]
            .replace(
                "final primaryTag = value.trim().toLowerCase().split('-').first;",
                "final primaryTag = value.trim().toLowerCase();",
            )
        )
        self.assertTrue(
            any(
                "report-context invariant is missing" in item
                for item in check_sources(exact_only_language)
            )
        )

        preferences_outside_host_bracket = dict(good_sources)
        preferences_outside_host_bracket[
            "ui/flutter/lib/diagnostics/diagnostic_export.dart"
        ] = preferences_outside_host_bracket[
            "ui/flutter/lib/diagnostics/diagnostic_export.dart"
        ].replace(
            "  final preferencesAfter = loadUiPreferences();\n"
            "  final tunnelStatusAfter = await loadTunnelStatus();",
            "  final tunnelStatusAfter = await loadTunnelStatus();\n"
            "  final preferencesAfter = loadUiPreferences();",
        )
        self.assertTrue(
            any(
                "inside the tunnel authority bracket" in item
                for item in check_sources(preferences_outside_host_bracket)
            )
        )

        without_generation_fence = dict(good_sources)
        without_generation_fence[
            "ui/flutter/lib/diagnostics/diagnostic_export.dart"
        ] = without_generation_fence[
            "ui/flutter/lib/diagnostics/diagnostic_export.dart"
        ].replace(
            "beforeValue.generation != afterValue.generation",
            "beforeValue.generation == afterValue.generation",
        )
        self.assertTrue(
            any(
                "report-context invariant is missing" in item
                for item in check_sources(without_generation_fence)
            )
        )

        raw_home_fallback = dict(good_sources)
        raw_home_fallback[
            "ui/flutter/lib/home/home_controller_runtime_actions.dart"
        ] = raw_home_fallback[
            "ui/flutter/lib/home/home_controller_runtime_actions.dart"
        ].replace(
            "capture.hostPreferencesSnapshot?.smartRouting",
            "capture.hostPreferencesSnapshot?.smartRouting ?? _smartRouting",
        )
        self.assertTrue(
            any(
                "must not fall back to raw UI context" in item
                for item in check_sources(raw_home_fallback)
            )
        )

        raw_language_fallback = dict(good_sources)
        raw_language_fallback[
            "ui/flutter/lib/home/home_controller_runtime_actions.dart"
        ] = raw_language_fallback[
            "ui/flutter/lib/home/home_controller_runtime_actions.dart"
        ].replace(
            "renderContext: capture.reportRenderContext",
            "AppStrings strings;\n      t: strings",
        )
        self.assertTrue(
            any(
                "must not fall back to raw UI context" in item
                for item in check_sources(raw_language_fallback)
            )
        )

        live_report_clock = dict(good_sources)
        live_report_clock[
            "ui/flutter/lib/home/home_controller_runtime_actions.dart"
        ] = live_report_clock[
            "ui/flutter/lib/home/home_controller_runtime_actions.dart"
        ].replace(
            "renderContext: capture.reportRenderContext",
            "renderContext: DiagnosticReportRenderContextV1(\n"
            "        generatedAtUnixMs: DateTime.now().millisecondsSinceEpoch,\n"
            "      )",
        )
        self.assertTrue(
            any(
                "must not fall back to raw UI context" in item
                for item in check_sources(live_report_clock)
            )
        )

        request_context_after_host = dict(good_sources)
        request_context_after_host[
            "ui/flutter/lib/diagnostics/diagnostic_export.dart"
        ] = request_context_after_host[
            "ui/flutter/lib/diagnostics/diagnostic_export.dart"
        ].replace(
            "  final requestContext = DiagnosticExportRequestContextV1();\n"
            "  final tunnelStatusBefore = await loadTunnelStatus();",
            "  final tunnelStatusBefore = await loadTunnelStatus();\n"
            "  final requestContext = DiagnosticExportRequestContextV1();",
        )
        self.assertTrue(
            any(
                "request context must freeze before" in item
                for item in check_sources(request_context_after_host)
            )
        )

        split_envelope_policy = dict(good_sources)
        split_envelope_policy[
            "ui/flutter/lib/diagnostics/diagnostic_export.dart"
        ] = split_envelope_policy[
            "ui/flutter/lib/diagnostics/diagnostic_export.dart"
        ].replace(
            "  required DiagnosticExportCapture capture,\n}) {",
            "  required DiagnosticExportCapture capture,\n"
            "  DiagnosticExportEvidenceLevel evidenceLevel,\n"
            "}) {",
        )
        self.assertTrue(
            any(
                "envelope must derive privacy policy" in item
                for item in check_sources(split_envelope_policy)
            )
        )

        live_report_api_clock = dict(good_sources)
        live_report_api_clock[
            "ui/flutter/lib/diagnostics/diagnostic_report.dart"
        ] = live_report_api_clock[
            "ui/flutter/lib/diagnostics/diagnostic_report.dart"
        ].replace(
            "  final bool? smartRouting;",
            "  final bool? smartRouting;\n"
            "  final generatedAt = DateTime.now();",
        )
        self.assertTrue(
            any(
                "must not restore a split or live render context" in item
                for item in check_sources(live_report_api_clock)
            )
        )

        live_filename_clock = dict(good_sources)
        live_filename_clock[
            "ui/flutter/lib/diagnostics/diagnostic_export_coordinator.dart"
        ] = live_filename_clock[
            "ui/flutter/lib/diagnostics/diagnostic_export_coordinator.dart"
        ].replace(
            "bundle.capture.reportGeneratedAt",
            "DateTime.now()",
        )
        self.assertTrue(
            any(
                "report-context invariant is missing" in item
                for item in check_sources(live_filename_clock)
            )
        )

        without_nullable_semantics = dict(good_sources)
        without_nullable_semantics[
            "ui/flutter/lib/diagnostics/diagnostic_report.dart"
        ] = without_nullable_semantics[
            "ui/flutter/lib/diagnostics/diagnostic_report.dart"
        ].replace("final bool? smartRouting;", "final bool smartRouting;")
        self.assertTrue(
            any(
                "report-context invariant is missing" in item
                for item in check_sources(without_nullable_semantics)
            )
        )

        without_notification_forwarding = dict(good_sources)
        without_notification_forwarding[
            "ui/flutter/lib/diagnostics/diagnostic_export_coordinator.dart"
        ] = without_notification_forwarding[
            "ui/flutter/lib/diagnostics/diagnostic_export_coordinator.dart"
        ].replace(
            "loadNotificationPermission: _loadNotificationPermission,",
            "loadNotificationPermission: null,",
        )
        self.assertTrue(
            any(
                "report-context invariant is missing" in item
                for item in check_sources(without_notification_forwarding)
            )
        )

    def test_flutter_mock_cannot_restore_flat_op214_or_op218_truth(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            sources = {
                "ui/flutter/lib/bridge/mock_bridge/mock_state.dart": (
                    "Map<String, dynamic> _tunnelStatus = {};\n"
                    "final _flutterHeartbeat = <String, dynamic>{};\n"
                    "final _mockAndroidRuntime = <String, dynamic>{};\n"
                ),
                "ui/flutter/lib/bridge/mock_control_v1_client.dart": (
                    "TunnelStatusView _typedTunnel(Map<String, dynamic> value) => value;\n"
                    "Object _mockHostDiagnosticsProto(Map<String, dynamic> value) => value;\n"
                    "void _syncTunnelCursor() {}\n"
                ),
                "ui/flutter/lib/bridge/mock_bridge/mock_dispatch.dart": (
                    "final operations = [\n"
                    "  OPERATION_GET_TUNNEL_STATUS,\n"
                    "  OPERATION_GET_HOST_DIAGNOSTICS,\n"
                    "  OPERATION_START_TUNNEL,\n"
                    "  OPERATION_STOP_TUNNEL,\n"
                    "  OPERATION_RECOVER_TUNNEL_SESSION,\n"
                    "];\n"
                ),
            }
            for relative, source in sources.items():
                path = repository / relative
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(source, encoding="utf-8")

            violations = check_tunnel_status_diagnostics_boundary(repository)

        details = [item.detail for item in violations]
        self.assertTrue(any("OP214 TunnelStatusView" in item for item in details))
        self.assertTrue(any("OP218 HostDiagnosticsView" in item for item in details))
        self.assertEqual(
            3,
            sum("must not restore flat OP214/OP218 state" in item for item in details),
        )
        self.assertEqual(
            3,
            sum("Map-to-typed status compatibility" in item for item in details),
        )
        self.assertEqual(
            2,
            sum("project typed Views directly" in item for item in details),
        )
        self.assertEqual(
            5,
            sum("flat JSON mock dispatch" in item for item in details),
        )

    def test_notice_dismiss_revalidates_exact_notice_owner(self) -> None:
        sources = {
            "ui/flutter/lib/app_operation_coordinator.dart": """
class AppOperationCoordinator {
  UiOperationState _state;
  Timer? _noticeDismissTimer;
  int _noticeGeneration = 0;

  UiOperationState replaceState(UiOperationState value) {
    if (!identical(_state.notice, value.notice)) {
      cancelNoticeDismiss();
    }
    _state = value;
    return _state;
  }

  void cancelNoticeDismiss() {
    _noticeDismissTimer?.cancel();
    _noticeDismissTimer = null;
    _noticeGeneration++;
  }

  void scheduleNoticeDismiss({
    required onDismissed,
  }) {
    _noticeDismissTimer?.cancel();
    _noticeDismissTimer = null;
    final generation = ++_noticeGeneration;
    if (_state.notice == null) {
      return;
    }
    _noticeDismissTimer = _timerFactory(_noticeDismissDelay, () {
      if (_disposed ||
          generation != _noticeGeneration ||
          _state.notice == null) {
        return;
      }
      _noticeDismissTimer = null;
      _state = _state.clearNotice();
      onDismissed(_state);
    });
  }
}
""",
            "ui/flutter/lib/home/home_controller.dart": """
final _operationCoordinator = AppOperationCoordinator();
set _operation(UiOperationState value) {
  _replaceOperation(value);
}
void _replaceOperation(UiOperationState value) {
  _operationCoordinator.replaceState(value);
  _operationErrorTimer = Timer(duration, () {
    dismissOperationError(error);
  });
}
void dismissOperationError(UiMessage owner) {
  if (_disposed || !identical(_operation.error, owner)) return;
  _commit(() => _replaceOperationPreservingRuntimeApplyOwner(
      _operation.clearMessages()));
}
""",
        }

        def check_sources(current: dict[str, str]) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                for relative, source in current.items():
                    path = repository / relative
                    path.parent.mkdir(parents=True, exist_ok=True)
                    path.write_text(source, encoding="utf-8")
                return [
                    item.detail
                    for item in check_notice_dismiss_result_owner_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_sources(sources), [])

        mutations = (
            (
                "ui/flutter/lib/home/home_controller.dart",
                "_replaceOperation(value);",
                "_operationCoordinator.replaceState(value);",
            ),
            (
                "ui/flutter/lib/home/home_controller.dart",
                "!identical(_operation.error, owner)",
                "false",
            ),
            (
                "ui/flutter/lib/home/home_controller.dart",
                "_replaceOperationPreservingRuntimeApplyOwner(",
                "_replaceOperation(",
            ),
            (
                "ui/flutter/lib/app_operation_coordinator.dart",
                "!identical(_state.notice, value.notice)",
                "_state.notice != value.notice",
            ),
            (
                "ui/flutter/lib/app_operation_coordinator.dart",
                "    if (!identical(_state.notice, value.notice)) {\n"
                "      cancelNoticeDismiss();\n"
                "    }\n"
                "    _state = value;",
                "    _state = value;\n"
                "    if (!identical(_state.notice, value.notice)) {\n"
                "      cancelNoticeDismiss();\n"
                "    }",
            ),
            (
                "ui/flutter/lib/app_operation_coordinator.dart",
                "      cancelNoticeDismiss();",
                "      _noticeDismissTimer = null;",
            ),
            (
                "ui/flutter/lib/app_operation_coordinator.dart",
                "final generation = ++_noticeGeneration;",
                "final generation = _noticeGeneration;",
            ),
            (
                "ui/flutter/lib/app_operation_coordinator.dart",
                "generation != _noticeGeneration",
                "generation == _noticeGeneration",
            ),
            (
                "ui/flutter/lib/app_operation_coordinator.dart",
                "          _state.notice == null",
                "          false",
            ),
            (
                "ui/flutter/lib/home/home_controller.dart",
                "_operationCoordinator.replaceState(value);",
                "_operation = value;",
            ),
            (
                "ui/flutter/lib/home/home_controller.dart",
                "final _operationCoordinator = AppOperationCoordinator();",
                "final _operationCoordinator = Object();",
            ),
        )
        for relative, marker, replacement in mutations:
            with self.subTest(relative=relative, marker=marker):
                mutated = dict(sources)
                self.assertIn(marker, mutated[relative])
                mutated[relative] = mutated[relative].replace(
                    marker,
                    replacement,
                    1,
                )
                details = check_sources(mutated)
                self.assertTrue(
                    any(
                        "notice" in item.lower() or "Home" in item
                        for item in details
                    ),
                    details,
                )

    def test_home_operation_error_belongs_to_latest_started_owner(
        self,
    ) -> None:
        source = """
class HomeController {
  final Set<int> _activeOperations = <int>{};
  int _nextOperationId = 0;
  bool _disposed = false;

  Future<void> runOperation(
    Future<void> Function() action, {
    String busyPhase = 'action',
    bool Function()? shouldReportError,
  }) async {
    if (_disposed) {
      return;
    }
    final operationId = ++_nextOperationId;
    _activeOperations.add(operationId);
    _operation = _operation.begin(busyPhase: busyPhase);
    _notify();
    try {
      await action();
    } catch (error) {
      if (!_disposed &&
          operationId == _nextOperationId &&
          (shouldReportError?.call() ?? true)) {
        _operation = _operation.showBridgeError(error);
        _notify();
      }
    } finally {
      _activeOperations.remove(operationId);
      if (!_disposed && _activeOperations.isEmpty) {
        _replaceOperationPreservingRuntimeApplyOwner(
          _operation.complete(),
        );
        _notify();
      }
    }
  }
}
"""

        def check_source(current: str) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                path = repository / "ui/flutter/lib/home/home_controller.dart"
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(current, encoding="utf-8")
                return [
                    item.detail
                    for item in check_home_operation_error_owner_boundary(
                        repository
                    )
                ]

        self.assertEqual(check_source(source), [])

        mutations = (
            (
                "final Set<int> _activeOperations = <int>{};",
                "final List<int> _activeOperations = <int>[];",
            ),
            (
                "int _nextOperationId = 0;",
                "int _nextOperationId;",
            ),
            (
                "final operationId = ++_nextOperationId;",
                "final operationId = _nextOperationId;",
            ),
            (
                "_activeOperations.add(operationId);",
                "_activeOperations.add(0);",
            ),
            (
                "_operation = _operation.begin(busyPhase: busyPhase);",
                "_operation = _operation.complete();",
            ),
            (
                "await action();",
                "action();",
            ),
            (
                "operationId == _nextOperationId",
                "operationId != _nextOperationId",
            ),
            (
                "(shouldReportError?.call() ?? true)",
                "true",
            ),
            (
                "_operation = _operation.showBridgeError(error);",
                "_operation = _operation.complete();",
            ),
            (
                "} finally {",
                "} on Object {",
            ),
            (
                "_activeOperations.remove(operationId);",
                "_activeOperations.clear();",
            ),
            (
                "_activeOperations.isEmpty",
                "_activeOperations.isNotEmpty",
            ),
            (
                "_replaceOperationPreservingRuntimeApplyOwner(\n"
                "          _operation.complete(),\n"
                "        );",
                "_operation = _operation.complete();",
            ),
        )
        for marker, replacement in mutations:
            with self.subTest(marker=marker):
                self.assertIn(marker, source)
                mutated = source.replace(marker, replacement, 1)
                self.assertTrue(check_source(mutated))

    def test_profile_hydration_failure_preserves_newer_operation_owner(
        self,
    ) -> None:
        source = """
class HomeController {
  Object? _scheduledProfileHydrationRecoveryOwner;
  late UiOperationState _operation;

  Future<void> _restoreAppState() {
    final operationOwner = _operation;
    return _profileRestoreAction.restore(
      onFailure: (error, _) => _showProfileHydrationErrorIfOwned(
        error,
        operationOwner: operationOwner,
      ),
    );
  }

  Future<void> retryActiveProfileHydration() async {
    await runOperation(() async {
      final operationOwner = _operation;
      await _profileRestoreAction.retryActiveProfile(
        onFailure: (error, _) => _showProfileHydrationErrorIfOwned(
          error,
          operationOwner: operationOwner,
        ),
      );
    });
  }

  void _scheduleInvalidatedProfileHydrationRecovery(Object owner) {
    final operationOwner = _operation;
    unawaited(
      _recoverInvalidatedProfileHydrationSafely(
        owner,
        operationOwner: operationOwner,
      ),
    );
  }

  Future<void> _recoverInvalidatedProfileHydrationSafely(
    Object owner, {
    required UiOperationState operationOwner,
  }) async {
    try {
      await _recoverInvalidatedProfileHydration();
    } catch (error, stackTrace) {
      if (!isActive ||
          !identical(_scheduledProfileHydrationRecoveryOwner, owner)) {
        return;
      }
      _commit(() {
        _profileHydration = ProfileHydrationState.failed(
          attempt: _profileHydration.attempt,
          failure: failure,
        );
        if (identical(_operation, operationOwner)) {
          _operation = _operation.showBridgeError(error);
        }
      });
    } finally {
      if (identical(_scheduledProfileHydrationRecoveryOwner, owner)) {
        _scheduledProfileHydrationRecoveryOwner = null;
      }
    }
  }

  void _showProfileHydrationErrorIfOwned(
    Object error, {
    required UiOperationState operationOwner,
  }) {
    _commit(() {
      if (identical(_operation, operationOwner)) {
        _operation = _operation.showBridgeError(error);
      }
    });
  }
}
"""

        def check_source(current: str) -> list[str]:
            with tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                path = repository / (
                    "ui/flutter/lib/home/home_controller_profile_actions.dart"
                )
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(current, encoding="utf-8")
                return [
                    item.detail
                    for item in (
                        check_profile_hydration_failure_operation_owner_boundary(
                            repository
                        )
                    )
                ]

        mutations = (
            (
                "final operationOwner = _operation;",
                "final operationOwner = staleOperation;",
            ),
            (
                "operationOwner: operationOwner,",
                "operationOwner: _operation,",
            ),
            (
                "await runOperation(() async {\n"
                "      final operationOwner = _operation;",
                "final operationOwner = _operation;\n"
                "    await runOperation(() async {",
            ),
            (
                "void _scheduleInvalidatedProfileHydrationRecovery"
                "(Object owner) {\n"
                "    final operationOwner = _operation;",
                "void _scheduleInvalidatedProfileHydrationRecovery"
                "(Object owner) {\n"
                "    final operationOwner = staleOperation;",
            ),
            (
                "required UiOperationState operationOwner,",
                "required Object operationOwner,",
            ),
            (
                "await _recoverInvalidatedProfileHydration();",
                "_recoverInvalidatedProfileHydration();",
            ),
            (
                "!identical(_scheduledProfileHydrationRecoveryOwner, owner)",
                "identical(_scheduledProfileHydrationRecoveryOwner, owner)",
            ),
            (
                "_profileHydration = ProfileHydrationState.failed(",
                "_profileHydration = ProfileHydrationState.ready(",
            ),
            (
                "if (identical(_operation, operationOwner)) {",
                "if (!identical(_operation, operationOwner)) {",
            ),
            (
                "_operation = _operation.showBridgeError(error);",
                "_operation = _operation.complete();",
            ),
            (
                "} finally {\n"
                "      if (identical("
                "_scheduledProfileHydrationRecoveryOwner, owner)) {",
                "} on Object {\n"
                "      if (identical("
                "_scheduledProfileHydrationRecoveryOwner, owner)) {",
            ),
            (
                "_scheduledProfileHydrationRecoveryOwner = null;",
                "_scheduledProfileHydrationRecoveryOwner = owner;",
            ),
            (
                "void _showProfileHydrationErrorIfOwned(\n"
                "    Object error, {\n"
                "    required UiOperationState operationOwner,\n"
                "  }) {\n"
                "    _commit(() {",
                "void _showProfileHydrationErrorIfOwned(\n"
                "    Object error, {\n"
                "    required UiOperationState operationOwner,\n"
                "  }) {\n"
                "    update();",
            ),
        )
        for completion in ("return", "await"):
            current = source
            if completion == "await":
                current = current.replace(
                    "Future<void> _restoreAppState() {",
                    "Future<void> _restoreAppState() async {",
                    1,
                ).replace(
                    "return _profileRestoreAction.restore(",
                    "await _profileRestoreAction.restore(",
                    1,
                )
            with self.subTest(completion=completion):
                self.assertEqual(check_source(current), [])
            completion_mutations = mutations + (
                (
                    f"{completion} _profileRestoreAction.restore(",
                    "_profileRestoreAction.restore(",
                ),
                (
                    "final operationOwner = _operation;\n"
                    f"    {completion} _profileRestoreAction.restore(",
                    f"{completion} _profileRestoreAction.restore(\n"
                    "    final operationOwner = _operation;",
                ),
                ("onFailure:", "onSuccess:"),
            )
            for marker, replacement in completion_mutations:
                with self.subTest(completion=completion, marker=marker):
                    self.assertIn(marker, current)
                    mutated = current.replace(marker, replacement, 1)
                    self.assertTrue(check_source(mutated), marker)


if __name__ == "__main__":
    unittest.main()
