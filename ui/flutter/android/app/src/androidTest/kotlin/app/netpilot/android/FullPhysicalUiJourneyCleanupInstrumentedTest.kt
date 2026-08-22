package app.netpilot.android

import android.os.Bundle
import android.os.SystemClock
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.RuntimeMonitorConnectionState
import app.netpilot.contract.v1.TunnelLifecycleState
import app.netpilot.contract.v1.TunnelStatusResponse
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith

/**
 * Post-journey cleanup and verification for the dedicated physical UI gate.
 *
 * It preserves Profile/runtime evidence and never clears app state. The normal acceptance journey
 * reaches its final Stop through Flutter; this direct Host command also recovers a test crash or
 * timeout that prevented that path from completing.
 */
@RunWith(AndroidJUnit4::class)
class FullPhysicalUiJourneyCleanupInstrumentedTest {
    @Test
    fun stopDurableVpnWithoutClearingJourneyEvidence() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext
        var host: ProductionControlV1ConnectedTestClient? = null
        var stoppedStatus: TunnelStatusResponse? = null
        var deletedDocumentCount = 0
        var remainingFixtureCount = -1
        var remainingExportCount = -1
        var remainingExportObligationCount = -1
        var exportObligationCountBefore = 0
        var exportAttemptStateBefore =
            FullPhysicalUiFixtureDocuments.EXPORT_ATTEMPT_STATE_NOT_ATTEMPTED
        var exportAttemptStateAfter =
            FullPhysicalUiFixtureDocuments.EXPORT_ATTEMPT_STATE_NOT_ATTEMPTED
        var exportCleanupBindingState =
            FullPhysicalUiFixtureDocuments.EXPORT_CLEANUP_BINDING_NONE
        var exportMediaDeltaCount = 0
        var exportMediaVerifiedCount = 0
        var exportMediaDeletedCount = 0
        var exportMediaAlreadyAbsentCount = 0
        var callbackToMediaUriMatch = "not_required"
        var callbackUriUnavailableAfterDelete = "not_required"
        var primaryFailure: Throwable? = null
        try {
            AndroidNetpilotCoreRuntime.ensureInitialized(context)
            NetpilotRuntime.setup(context)
            val connectedHost = ProductionControlV1ConnectedTestClient(context)
                .also { host = it }
            val status = stopAndAwaitFullyStopped(connectedHost)
            stoppedStatus = status
            assertFalse("failure cleanup did not settle a fully stopped runtime: $status", runtimeRequiresStop(status))
            assertEquals(
                "failure cleanup did not reach typed STOPPED lifecycle: $status",
                TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED,
                status.lifecycle.state,
            )
            assertFalse("failure cleanup retained Host runtime: $status", status.runtime.hostRuntimeActive)
            assertFalse("failure cleanup retained ingress: $status", status.runtime.ingressActive)
            assertFalse(
                "failure cleanup retained control endpoint: $status",
                status.runtime.controlEndpointActive,
            )
        } catch (failure: Throwable) {
            primaryFailure = failure
            throw failure
        } finally {
            var cleanupFailure: Throwable? = null
            fun captureCleanupFailure(failure: Throwable?) {
                if (failure == null) return
                if (cleanupFailure == null) {
                    cleanupFailure = failure
                } else {
                    checkNotNull(cleanupFailure).addSuppressed(failure)
                }
            }
            captureCleanupFailure(runCatching {
                host?.let(::stopAndAwaitFullyStopped)
            }.exceptionOrNull())
            captureCleanupFailure(runCatching {
                deletedDocumentCount +=
                    FullPhysicalUiFixtureDocuments.cleanupGateDocuments(context)
                remainingFixtureCount =
                    FullPhysicalUiFixtureDocuments.remainingGateDocumentCount(context)
                assertEquals(
                    "failure cleanup retained private fixture documents",
                    0,
                    remainingFixtureCount,
                )
            }.exceptionOrNull())
            captureCleanupFailure(runCatching {
                val exportCleanup =
                    FullPhysicalUiFixtureDocuments.cleanupExportObligation(context)
                exportObligationCountBefore = exportCleanup.obligationCountBefore
                exportAttemptStateBefore = exportCleanup.attemptStateBefore
                exportAttemptStateAfter = exportCleanup.attemptStateAfter
                exportCleanupBindingState = exportCleanup.bindingState
                exportMediaDeltaCount = exportCleanup.rawMediaDeltaCount
                exportMediaVerifiedCount = exportCleanup.verifiedMediaDeltaCount
                exportMediaDeletedCount = exportCleanup.deletedCount
                exportMediaAlreadyAbsentCount = exportCleanup.alreadyAbsentCount
                deletedDocumentCount += exportCleanup.deletedCount
                if (exportCleanup.obligationCountBefore == 0) {
                    assertEquals(
                        exportCleanup.attemptStateBefore,
                        exportCleanup.attemptStateAfter,
                    )
                    assertTrue(
                        exportCleanup.attemptStateAfter ==
                            FullPhysicalUiFixtureDocuments.EXPORT_ATTEMPT_STATE_NOT_ATTEMPTED ||
                            exportCleanup.attemptStateAfter ==
                            FullPhysicalUiFixtureDocuments.EXPORT_ATTEMPT_STATE_COMPLETED,
                    )
                } else {
                    assertEquals(
                        FullPhysicalUiFixtureDocuments.EXPORT_ATTEMPT_STATE_ACTIVE,
                        exportCleanup.attemptStateBefore,
                    )
                    assertEquals(
                        FullPhysicalUiFixtureDocuments.EXPORT_ATTEMPT_STATE_COMPLETED,
                        exportCleanup.attemptStateAfter,
                    )
                }
                when (exportCleanup.bindingState) {
                    FullPhysicalUiFixtureDocuments.EXPORT_CLEANUP_BINDING_NONE -> {
                        assertEquals(0, exportCleanup.obligationCountBefore)
                        assertEquals(0, exportCleanup.rawMediaDeltaCount)
                    }
                    FullPhysicalUiFixtureDocuments.EXPORT_CLEANUP_BINDING_BOUND_ALREADY_ABSENT -> {
                        assertEquals(1, exportCleanup.obligationCountBefore)
                        assertEquals(0, exportCleanup.rawMediaDeltaCount)
                        assertEquals(1, exportCleanup.alreadyAbsentCount)
                        assertTrue(exportCleanup.callbackToMediaUriBound)
                    }
                    FullPhysicalUiFixtureDocuments.EXPORT_CLEANUP_BINDING_BOUND -> {
                        assertEquals(1, exportCleanup.obligationCountBefore)
                        assertEquals(1, exportCleanup.rawMediaDeltaCount)
                        assertEquals(1, exportCleanup.verifiedMediaDeltaCount)
                        assertEquals(1, exportCleanup.deletedCount)
                    }
                    else -> throw AssertionError(
                        "failure cleanup returned an unknown export binding state: " +
                            exportCleanup.bindingState,
                    )
                }
                if (exportCleanup.callbackToMediaUriBound) {
                    callbackToMediaUriMatch =
                        exportCleanup.callbackToMediaUriBound.toString()
                    callbackUriUnavailableAfterDelete =
                        exportCleanup.callbackUriUnavailableAfterDelete.toString()
                } else if (exportCleanup.obligationCountBefore > 0) {
                    callbackToMediaUriMatch = "not_available"
                    callbackUriUnavailableAfterDelete = "not_available"
                }
                remainingExportObligationCount =
                    FullPhysicalUiFixtureDocuments.remainingExportCleanupObligationCount(context)
                assertEquals(
                    "failure cleanup retained a diagnostics export cleanup obligation",
                    0,
                    remainingExportObligationCount,
                )
                deletedDocumentCount +=
                    FullPhysicalUiFixtureDocuments.cleanupTrackedExportDocuments(context)
                remainingExportCount =
                    FullPhysicalUiFixtureDocuments.remainingTrackedExportDocumentCount(context)
                assertEquals(
                    "failure cleanup retained tracked diagnostics exports",
                    0,
                    remainingExportCount,
                )
            }.exceptionOrNull())
            cleanupFailure?.let { failure ->
                if (primaryFailure == null) throw failure
                primaryFailure.addSuppressed(failure)
            }
        }
        val verifiedStopped = requireNotNull(stoppedStatus)
        assertFalse(
            "post-cleanup verification lost the typed STOPPED runtime",
            runtimeRequiresStop(verifiedStopped),
        )
        instrumentation.sendStatus(
            CLEANUP_STATUS_CODE,
            Bundle().apply {
                putString(CLEANUP_RESULT_KEY, "passed")
                putString(CLEANUP_LIFECYCLE_KEY, "STOPPED")
                putString(
                    CLEANUP_FIXTURE_COUNT_KEY,
                    (
                        remainingFixtureCount +
                            remainingExportCount +
                            remainingExportObligationCount
                        ).toString(),
                )
                putString(CLEANUP_EXPORT_COUNT_KEY, remainingExportCount.toString())
                putString(
                    CLEANUP_EXPORT_OBLIGATION_COUNT_KEY,
                    remainingExportObligationCount.toString(),
                )
                putString(
                    CLEANUP_EXPORT_OBLIGATION_BEFORE_KEY,
                    exportObligationCountBefore.toString(),
                )
                putString(
                    CLEANUP_EXPORT_ATTEMPT_STATE_BEFORE_KEY,
                    exportAttemptStateBefore,
                )
                putString(
                    CLEANUP_EXPORT_ATTEMPT_STATE_AFTER_KEY,
                    exportAttemptStateAfter,
                )
                putString(
                    CLEANUP_EXPORT_BINDING_STATE_KEY,
                    exportCleanupBindingState,
                )
                putString(
                    CLEANUP_EXPORT_MEDIA_DELTA_COUNT_KEY,
                    exportMediaDeltaCount.toString(),
                )
                putString(
                    CLEANUP_EXPORT_MEDIA_VERIFIED_COUNT_KEY,
                    exportMediaVerifiedCount.toString(),
                )
                putString(
                    CLEANUP_EXPORT_MEDIA_DELETED_COUNT_KEY,
                    exportMediaDeletedCount.toString(),
                )
                putString(
                    CLEANUP_EXPORT_MEDIA_ALREADY_ABSENT_COUNT_KEY,
                    exportMediaAlreadyAbsentCount.toString(),
                )
                putString(
                    CLEANUP_CALLBACK_TO_MEDIA_URI_MATCH_KEY,
                    callbackToMediaUriMatch,
                )
                putString(
                    CLEANUP_CALLBACK_URI_UNAVAILABLE_KEY,
                    callbackUriUnavailableAfterDelete,
                )
                putString(CLEANUP_PREEXISTING_DOCUMENT_DELETED_COUNT_KEY, "0")
                putString(
                    CLEANUP_DELETED_DOCUMENT_COUNT_KEY,
                    deletedDocumentCount.toString(),
                )
            },
        )
        println("NETPILOT_FULL_UI_FAILURE_CLEANUP_DOCUMENTS=$deletedDocumentCount")
        println("NETPILOT_FULL_UI_FAILURE_CLEANUP_STOP=passed")
        println(
            "NETPILOT_FULL_UI_CLEANUP_VERIFICATION=passed " +
                "lifecycle=STOPPED fixture_count=0",
        )
    }

    private fun runtimeRequiresStop(status: app.netpilot.contract.v1.TunnelStatusResponse): Boolean =
        status.lifecycle.state != TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED ||
            status.runtime.hostRuntimeActive ||
            status.runtime.ingressActive ||
            status.runtime.controlEndpointActive ||
            (
                status.runtime.hasMonitor() &&
                    status.runtime.monitor.connectionState !=
                    RuntimeMonitorConnectionState.RUNTIME_MONITOR_CONNECTION_STATE_STOPPED
                )

    private fun stopAndAwaitFullyStopped(
        host: ProductionControlV1ConnectedTestClient,
    ): TunnelStatusResponse {
        var status = runCatching { host.tunnelStatus() }.getOrNull()
        if (status == null || runtimeRequiresStop(status)) {
            host.stopTunnel()
        }
        val deadline = SystemClock.elapsedRealtime() + STOP_TIMEOUT_MS
        var lastReadFailure: Throwable? = null
        while (SystemClock.elapsedRealtime() < deadline) {
            runCatching { host.tunnelStatus() }
                .onSuccess { current ->
                    status = current
                    lastReadFailure = null
                    if (!runtimeRequiresStop(current)) return current
                }
                .onFailure { failure -> lastReadFailure = failure }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "cleanup could not verify a fully stopped typed runtime: $status",
            lastReadFailure,
        )
    }

    private companion object {
        const val CLEANUP_STATUS_CODE = 2
        const val CLEANUP_RESULT_KEY = "netpilot_full_ui_cleanup_verification"
        const val CLEANUP_LIFECYCLE_KEY = "netpilot_full_ui_cleanup_lifecycle"
        const val CLEANUP_FIXTURE_COUNT_KEY = "netpilot_full_ui_cleanup_fixture_count"
        const val CLEANUP_EXPORT_COUNT_KEY = "netpilot_full_ui_cleanup_export_count"
        const val CLEANUP_EXPORT_OBLIGATION_COUNT_KEY =
            "netpilot_full_ui_cleanup_export_obligation_count"
        const val CLEANUP_EXPORT_OBLIGATION_BEFORE_KEY =
            "netpilot_full_ui_cleanup_export_obligation_before"
        const val CLEANUP_EXPORT_ATTEMPT_STATE_BEFORE_KEY =
            "netpilot_full_ui_cleanup_export_attempt_state_before"
        const val CLEANUP_EXPORT_ATTEMPT_STATE_AFTER_KEY =
            "netpilot_full_ui_cleanup_export_attempt_state_after"
        const val CLEANUP_EXPORT_BINDING_STATE_KEY =
            "netpilot_full_ui_cleanup_export_binding_state"
        const val CLEANUP_EXPORT_MEDIA_DELTA_COUNT_KEY =
            "netpilot_full_ui_cleanup_export_media_delta_count"
        const val CLEANUP_EXPORT_MEDIA_VERIFIED_COUNT_KEY =
            "netpilot_full_ui_cleanup_export_media_verified_count"
        const val CLEANUP_EXPORT_MEDIA_DELETED_COUNT_KEY =
            "netpilot_full_ui_cleanup_export_media_deleted_count"
        const val CLEANUP_EXPORT_MEDIA_ALREADY_ABSENT_COUNT_KEY =
            "netpilot_full_ui_cleanup_export_media_already_absent_count"
        const val CLEANUP_CALLBACK_TO_MEDIA_URI_MATCH_KEY =
            "netpilot_full_ui_cleanup_callback_to_media_uri_match"
        const val CLEANUP_CALLBACK_URI_UNAVAILABLE_KEY =
            "netpilot_full_ui_cleanup_callback_uri_unavailable_after_delete"
        const val CLEANUP_PREEXISTING_DOCUMENT_DELETED_COUNT_KEY =
            "netpilot_full_ui_cleanup_preexisting_document_deleted_count"
        const val CLEANUP_DELETED_DOCUMENT_COUNT_KEY =
            "netpilot_full_ui_cleanup_deleted_document_count"
        const val STOP_TIMEOUT_MS = 180_000L
        const val POLL_INTERVAL_MS = 100L
    }
}
