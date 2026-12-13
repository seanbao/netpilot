package app.netpilot.android

import android.Manifest
import android.accessibilityservice.AccessibilityServiceInfo
import android.app.ActivityManager
import android.app.UiAutomation
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Rect
import android.net.Uri
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import android.os.ParcelFileDescriptor
import android.os.SystemClock
import android.view.InputDevice
import android.view.KeyEvent
import android.view.MotionEvent
import android.view.accessibility.AccessibilityNodeInfo
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.ListProfilesRequest
import app.netpilot.contract.v1.ListProfilesResponse
import app.netpilot.contract.v1.RuntimeEvidenceProducerKind
import app.netpilot.contract.v1.RuntimeMonitorConnectionState
import app.netpilot.contract.v1.RuntimeObservation
import app.netpilot.contract.v1.TunnelArtifactApplyState
import app.netpilot.contract.v1.TunnelLifecycleState
import app.netpilot.contract.v1.TunnelSessionCursor
import app.netpilot.contract.v1.TunnelStatusResponse
import java.security.MessageDigest
import java.util.ArrayDeque
import java.util.Locale
import java.util.UUID
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith

/**
 * One physical-device acceptance journey through the rendered Flutter application, an audited
 * system picker, Android VPN consent, the default browser, and exact Core runtime evidence.
 *
 * This test deliberately does not use shell HTTP, DNS, TCP, or TLS probes. Browser acceptance is
 * produced only by ACTION_VIEW in an explicitly audited default browser. Acceptance requires both
 * a site-specific accessibility marker with no known browser error marker and request-scoped
 * progress in a non-suspect, positive-download connection-monitor observation bound to the exact
 * running session and applied artifact. Progress may be a new connection identity or a monotonic
 * download increase on a pre-request long-lived connection. The dedicated host gate installs one
 * app/test APK pair and clears app state once before this method; neither this method nor any
 * sub-step clears state or replaces an APK.
 */
@RunWith(AndroidJUnit4::class)
class FullPhysicalFlutterUiJourneyInstrumentedTest {
    @Test
    fun privateYamlSystemPickerPreviewConsentBrowserRestartAndExportStayOneJourney() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val arguments = InstrumentationRegistry.getArguments()
        requireDedicatedInvocationOrSkipBroadSuite(arguments)
        val context = instrumentation.targetContext
        val uiAutomation = instrumentation.uiAutomation
        enableInteractiveWindowRetrieval(uiAutomation)

        val referenceApi29 = arguments.getString(ARG_REFERENCE_API29) == "true"
        if (referenceApi29) {
            assertEquals(
                "reference-device full UI journey requires exact API 29",
                Build.VERSION_CODES.Q,
                Build.VERSION.SDK_INT,
            )
        } else {
            assertTrue(
                "default full UI journey requires API 35 or newer",
                Build.VERSION.SDK_INT >= 35,
            )
        }
        assertTrue(
            "dedicated full UI journey requires an arm64 process ABI",
            Build.SUPPORTED_ABIS.any { abi -> abi == "arm64-v8a" },
        )
        assertNotificationPermission(context)
        assertNotNull(
            "dedicated gate must revoke VPN consent before the first Flutter Start",
            VpnService.prepare(context),
        )

        val privateYaml = readExactPrivateYaml(instrumentation.context, arguments)
        var publishedDocumentForCleanup: FullPhysicalUiPublishedDocument? = null
        var hostForCleanup: ProductionControlV1ConnectedTestClient? = null
        var primaryFailure: Throwable? = null

        try {
            val fixtureDisplayName = if (referenceApi29) {
                requireReferenceApi29FileName(arguments)
            } else {
                FullPhysicalUiFixtureDocuments.publish(
                    context = context,
                    content = privateYaml,
                ).also { publishedDocumentForCleanup = it }.displayName
            }
            privateYaml.fill('\u0000')

            AndroidNetpilotCoreRuntime.ensureInitialized(context)
            NetpilotRuntime.setup(context)
            val core = CoreControlV1ConnectedTestClient(context)
            val runtime = TypedRuntimeTestClient(context)
            val host = ProductionControlV1ConnectedTestClient(context)
                .also { hostForCleanup = it }
            assertInitiallyStoppedAndEmpty(host, core)
            val activity = launchMainActivity(
                instrumentation = instrumentation,
                launchIntent = launchIntent(context),
                referenceApi29 = referenceApi29,
            )
            var journeyActivity = activity
            val expectedFixtureSHA256 =
                "sha256:${arguments.getString(ARG_YAML_SHA256).orEmpty().lowercase()}"
            val expectedFixtureBytes =
                requireNotNull(arguments.getString(ARG_YAML_BYTES)?.toLongOrNull()) {
                    "validated private YAML byte count disappeared before picker acceptance"
                }

            val firstPickerReceiptIDs = profileFileReceiptLogicalIDs()
            clickFlutterIdentifier(
                uiAutomation = uiAutomation,
                semanticsID = PICK_PROFILE_FILE_ID,
                controlLabel = "profile file picker",
            )
            val firstPickerPackage = selectExactSystemPickerFile(
                uiAutomation = uiAutomation,
                displayName = fixtureDisplayName,
            )
            awaitCompletedProfileFileSelection(
                excludedLogicalIDs = firstPickerReceiptIDs,
                expectedSourceName = fixtureDisplayName,
                expectedContentSHA256 = expectedFixtureSHA256,
                expectedContentBytes = expectedFixtureBytes,
            )
            awaitFlutterIdentifier(uiAutomation, IMPORT_PREVIEW_CANCEL_ID)
            clickFlutterIdentifier(
                uiAutomation = uiAutomation,
                semanticsID = IMPORT_PREVIEW_CANCEL_ID,
                controlLabel = "import preview Cancel",
            )
            val cancelledCatalog = awaitCatalog(
                core = core,
                description = "cancelled import to retain zero saved profiles",
            ) { catalog ->
                catalog.profilesCount == 0 && catalog.activeProfileId.isEmpty()
            }
            reportStage(
                instrumentation = instrumentation,
                stage = STAGE_IMPORT_CANCELLED_ZERO_SAVES,
                values = mapOf(
                    "system_picker_package" to firstPickerPackage,
                    "catalog_generation" to cancelledCatalog.stateVersion.generation.toString(),
                    "profile_count" to "0",
                ),
            )

            val secondPickerReceiptIDs = profileFileReceiptLogicalIDs()
            clickFlutterIdentifier(
                uiAutomation = uiAutomation,
                semanticsID = PICK_PROFILE_FILE_ID,
                controlLabel = "profile file picker retry",
            )
            val secondPickerPackage = selectExactSystemPickerFile(
                uiAutomation = uiAutomation,
                displayName = fixtureDisplayName,
            )
            assertEquals(
                "both profile selections must remain in the same audited system picker",
                firstPickerPackage,
                secondPickerPackage,
            )
            awaitCompletedProfileFileSelection(
                excludedLogicalIDs = secondPickerReceiptIDs,
                expectedSourceName = fixtureDisplayName,
                expectedContentSHA256 = expectedFixtureSHA256,
                expectedContentBytes = expectedFixtureBytes,
            )
            awaitFlutterIdentifier(uiAutomation, IMPORT_PREVIEW_CONFIRM_ID)
            val expectedProfileName = defaultProfileNameForImport(fixtureDisplayName)
            awaitFlutterSubtreeText(
                uiAutomation = uiAutomation,
                semanticsID = IMPORT_PREVIEW_PROFILE_NAME_ID,
                description = "user-visible import Profile name",
            ) { text ->
                text.lineSequence().any { line ->
                    line.trim() == expectedProfileName
                }
            }
            clickFlutterIdentifier(
                uiAutomation = uiAutomation,
                semanticsID = IMPORT_PREVIEW_CONFIRM_ID,
                controlLabel = "import preview Confirm",
            )
            val importedCatalog = awaitCatalog(
                core = core,
                description = "confirmed import to commit one active profile",
            ) { catalog ->
                catalog.profilesCount == 1 &&
                    catalog.activeProfileId.isNotBlank() &&
                    catalog.profilesList.single().id == catalog.activeProfileId
            }
            val profileID = importedCatalog.activeProfileId
            val importedSummary = importedCatalog.profilesList.single()
            assertEquals(
                "confirmed import must persist the exact Profile name shown to the user",
                expectedProfileName,
                importedSummary.sourceName,
            )
            reportStage(
                instrumentation = instrumentation,
                stage = STAGE_IMPORT_CONFIRMED,
                values = mapOf(
                    "system_picker_package" to secondPickerPackage,
                    "profile_id_sha256" to sha256Hex(profileID),
                    "profile_name_sha256" to sha256Hex(expectedProfileName),
                    "profile_content_sha256" to importedSummary.contentSha256,
                    "catalog_generation" to importedCatalog.stateVersion.generation.toString(),
                ),
            )

            openAdvancedProfiles(uiAutomation)
            clickFlutterIdentifier(
                uiAutomation = uiAutomation,
                semanticsID = PREVIEW_PROFILE_ARTIFACT_ID,
                controlLabel = "pure OP126 profile artifact preview",
            )
            clickFlutterIdentifier(
                uiAutomation = uiAutomation,
                semanticsID = PROFILE_ARTIFACT_PREVIEW_ID,
                controlLabel = "generated runtime configuration details",
            )
            val previewText = awaitFlutterSubtreeText(
                uiAutomation = uiAutomation,
                semanticsID = PROFILE_ARTIFACT_PREVIEW_ID,
                description = "rendered OP126 profile artifact preview",
                terminalErrorSemanticsID = OPERATION_ERROR_ID,
                scrollSemanticsID = CONFIG_SCROLL_ID,
            ) { text ->
                text.contains("allow-lan:", ignoreCase = true) &&
                    text.contains("dns:", ignoreCase = true)
            }
            val afterPreviewCatalog = core.listProfiles(onePageCatalogRequest())
            assertEquals(
                "pure OP126 preview advanced Core StateVersion",
                importedCatalog.stateVersion,
                afterPreviewCatalog.stateVersion,
            )
            assertEquals(
                "pure OP126 preview mutated the saved Profile catalogue",
                importedCatalog.profilesList,
                afterPreviewCatalog.profilesList,
            )
            assertEquals(
                "pure OP126 preview changed the active Profile",
                importedCatalog.activeProfileId,
                afterPreviewCatalog.activeProfileId,
            )
            reportStage(
                instrumentation = instrumentation,
                stage = STAGE_OP126_PREVIEW_VISIBLE,
                values = mapOf(
                    "preview_text_sha256" to sha256Hex(previewText),
                    "catalog_generation" to afterPreviewCatalog.stateVersion.generation.toString(),
                ),
            )

            clickFlutterIdentifier(
                uiAutomation = uiAutomation,
                semanticsID = HOME_NAV_ID,
                controlLabel = "Home destination",
            )
            val beforeRejectedStart = readFlutterHeartbeat(context)
            clickFlutterIdentifier(
                uiAutomation = uiAutomation,
                semanticsID = START_TUNNEL_ID,
                controlLabel = "first Start",
            )
            clickFrameworkVpnDialogButton(
                uiAutomation = uiAutomation,
                viewID = ANDROID_NEGATIVE_BUTTON_ID,
                actionLabel = "negative",
            )
            assertNotNull(
                "cancelling Android VPN consent unexpectedly granted VPN authority",
                VpnService.prepare(context),
            )
            val rejectedStatus = waitForStopped(host)
            waitForFlutterIdleHeartbeat(
                context = context,
                expectedTunnelStatus = FLUTTER_STOPPED_STATUS,
                previous = beforeRejectedStart,
            )
            awaitFlutterIdentifierClickable(uiAutomation, START_TUNNEL_ID)
            reportStage(
                instrumentation = instrumentation,
                stage = STAGE_VPN_CONSENT_CANCELLED_RETRYABLE,
                values = statusEvidence(rejectedStatus),
            )

            val beforeFlutterCancelledStart = readFlutterHeartbeat(context)
            clickFlutterIdentifier(
                uiAutomation = uiAutomation,
                semanticsID = START_TUNNEL_ID,
                controlLabel = "Start for Flutter pending cancellation",
            )
            val awaitingFlutterCancel = waitForAwaitingAuthorization(host, profileID)
            assertExactSuccessor(
                label = "Start awaiting Flutter cancellation",
                previous = requireSessionCursor(rejectedStatus, "rejected stopped"),
                successor = requireSessionCursor(
                    awaitingFlutterCancel,
                    "awaiting Flutter cancellation",
                ),
            )
            awaitFrameworkVpnDialogButton(
                uiAutomation = uiAutomation,
                viewID = ANDROID_NEGATIVE_BUTTON_ID,
                actionLabel = "negative",
            )
            val cancelStartLabel = if (referenceApi29) {
                journeyActivity = foregroundReferenceApi29NetPilotInSeparateTask(
                    instrumentation = instrumentation,
                    uiAutomation = uiAutomation,
                )
                clickFlutterIdentifier(
                    uiAutomation = uiAutomation,
                    semanticsID = HOME_NAV_ID,
                    controlLabel = "reference API 29 separate-task Home destination",
                )
                awaitFlutterIdentifierClickable(
                    uiAutomation = uiAutomation,
                    semanticsID = STOP_TUNNEL_ID,
                    description = "reference API 29 pending Flutter Cancel start",
                    requiredRootPackage = context.packageName,
                )
                val control = awaitFlutterIdentifier(uiAutomation, STOP_TUNNEL_ID)
                val labels = subtreeText(control)
                    .lineSequence()
                    .map(String::trim)
                    .filter { label -> label in FLUTTER_CANCEL_START_LABELS }
                    .distinct()
                    .toList()
                assertEquals(
                    "reference API 29 pending Cancel label is ambiguous",
                    1,
                    labels.size,
                )
                labels.single()
            } else {
                awaitFlutterWindowControl(
                    uiAutomation = uiAutomation,
                    expectedPackage = context.packageName,
                    semanticsID = STOP_TUNNEL_ID,
                    expectedLabels = FLUTTER_CANCEL_START_LABELS,
                    foregroundViewID = ANDROID_NEGATIVE_BUTTON_ID,
                    description = "pending Flutter Cancel start behind Android VPN consent",
                )
            }
            val flutterCancelHeartbeatBaseline = if (referenceApi29) {
                waitForFlutterHeartbeatSessionChange(
                    context = context,
                    previous = beforeFlutterCancelledStart,
                )
            } else {
                beforeFlutterCancelledStart
            }
            val referenceApi29HeartbeatSessionReplaced =
                referenceApi29 &&
                    flutterCancelHeartbeatBaseline.sessionID !=
                    beforeFlutterCancelledStart.sessionID
            val pendingAfterCancelBecameVisible = waitForAwaitingAuthorization(
                host,
                profileID,
            )
            assertEquals(
                "showing the Flutter Cancel start control changed the pending session",
                requireSessionCursor(
                    awaitingFlutterCancel,
                    "awaiting Flutter cancellation",
                ),
                requireSessionCursor(
                    pendingAfterCancelBecameVisible,
                    "pending after Flutter Cancel became visible",
                ),
            )
            reportStage(
                instrumentation = instrumentation,
                stage = STAGE_VPN_CONSENT_WAITING_FLUTTER_CANCEL_AVAILABLE,
                values = statusEvidence(awaitingFlutterCancel) + mapOf(
                    "cancel_semantics_id" to STOP_TUNNEL_ID,
                    "cancel_label" to cancelStartLabel,
                    "cancel_action_clickable" to "true",
                    "framework_vpn_consent_pending" to "true",
                    "flutter_cancel_window_active" to referenceApi29.toString(),
                    "accessibility_window_scope" to if (referenceApi29) {
                        "reference_api29_separate_flutter_task"
                    } else {
                        "interactive_non_active"
                    },
                    "reference_api29_modal_reentry" to referenceApi29.toString(),
                    "reference_api29_separate_flutter_task" to referenceApi29.toString(),
                    "reference_api29_dialog_preserved_until_flutter_cancel" to
                        referenceApi29.toString(),
                    "reference_api29_flutter_heartbeat_session_replaced" to
                        referenceApi29HeartbeatSessionReplaced.toString(),
                ),
            )
            if (referenceApi29) {
                clickFlutterIdentifier(
                    uiAutomation = uiAutomation,
                    semanticsID = STOP_TUNNEL_ID,
                    controlLabel = "reference API 29 pending Flutter Cancel start",
                )
            } else {
                clickFlutterWindowControl(
                    uiAutomation = uiAutomation,
                    expectedPackage = context.packageName,
                    semanticsID = STOP_TUNNEL_ID,
                    expectedLabels = FLUTTER_CANCEL_START_LABELS,
                    foregroundViewID = ANDROID_NEGATIVE_BUTTON_ID,
                    description = "pending Flutter Cancel start behind Android VPN consent",
                )
            }
            val flutterCancelledStatus = waitForStopped(host)
            assertExactSuccessor(
                label = "Flutter Cancel pending Start",
                previous = requireSessionCursor(
                    awaitingFlutterCancel,
                    "awaiting Flutter cancellation",
                ),
                successor = requireSessionCursor(
                    flutterCancelledStatus,
                    "Flutter-cancelled stopped",
                ),
            )
            assertTrue(
                "Flutter-cancelled stopped lifecycle omitted HostStateVersion",
                flutterCancelledStatus.lifecycle.hasHostStateVersion(),
            )
            val flutterCancelledLifecycle = flutterCancelledStatus.lifecycle
            val flutterCancelledLifecycleSHA256 =
                sha256Hex(flutterCancelledLifecycle.toByteArray())
            val flutterCancelledHeartbeatBeforeStale = waitForFlutterIdleHeartbeat(
                context = context,
                expectedTunnelStatus = FLUTTER_STOPPED_STATUS,
                previous = flutterCancelHeartbeatBaseline,
            )
            // API 35+ exposes the covered Flutter accessibility window while the framework
            // dialog is foreground. MIUI API 29 does not, so its reference path renders the
            // same production Flutter state in a separate task while preserving the original
            // dialog. In both cases Flutter wins the cancellation race before the stale
            // framework result is delivered.
            if (referenceApi29) {
                abandonReferenceApi29VpnDialog(uiAutomation)
            } else {
                awaitFrameworkVpnDialogButton(
                    uiAutomation = uiAutomation,
                    viewID = ANDROID_NEGATIVE_BUTTON_ID,
                    actionLabel = "stale negative",
                )
                clickFrameworkVpnDialogButton(
                    uiAutomation = uiAutomation,
                    viewID = ANDROID_NEGATIVE_BUTTON_ID,
                    actionLabel = "stale negative",
                )
            }
            assertNotNull(
                "Flutter Cancel pending Start unexpectedly granted VPN authority",
                VpnService.prepare(context),
            )
            val flutterCancelledHeartbeat = waitForFlutterIdleHeartbeat(
                context = context,
                expectedTunnelStatus = FLUTTER_STOPPED_STATUS,
                previous = flutterCancelledHeartbeatBeforeStale,
            )
            awaitFlutterIdentifierClickable(uiAutomation, START_TUNNEL_ID)
            val stoppedAfterStaleFrameworkCallback = waitForStopped(host)
            val afterLifecycle = stoppedAfterStaleFrameworkCallback.lifecycle
            assertEquals(
                "stale Android VPN denial changed the complete Flutter-cancelled durable " +
                    "lifecycle, including HostStateVersion, session, artifact, or failure",
                flutterCancelledLifecycle,
                afterLifecycle,
            )
            val stoppedAfterStaleLifecycleSHA256 =
                sha256Hex(afterLifecycle.toByteArray())
            assertEquals(
                "stale Android VPN denial changed the durable lifecycle fingerprint",
                flutterCancelledLifecycleSHA256,
                stoppedAfterStaleLifecycleSHA256,
            )
            val stoppedAfterReferenceActivityRetirement = if (referenceApi29) {
                retireReferenceApi29OriginalActivity(
                    instrumentation = instrumentation,
                    context = context,
                    uiAutomation = uiAutomation,
                    originalActivity = activity,
                    retainedActivity = journeyActivity,
                )
                waitForStopped(host).also { stopped ->
                    assertEquals(
                        "retiring the original reference API 29 Activity changed the complete " +
                            "Flutter-cancelled lifecycle",
                        afterLifecycle,
                        stopped.lifecycle,
                    )
                }
            } else {
                stoppedAfterStaleFrameworkCallback
            }
            reportStage(
                instrumentation = instrumentation,
                stage = STAGE_FLUTTER_PENDING_START_CANCELLED_STOPPED,
                values = statusEvidence(stoppedAfterReferenceActivityRetirement) + mapOf(
                    "flutter_cancel_clicked" to "true",
                    "flutter_stopped_status" to flutterCancelledHeartbeat.tunnelStatus,
                    "flutter_stopped_busy" to flutterCancelledHeartbeat.busy.toString(),
                    "framework_vpn_consent_granted" to "false",
                    "stale_framework_consent_closed" to "true",
                    "reference_api29_dialog_process_lost" to referenceApi29.toString(),
                    "reference_api29_host_state_unchanged" to referenceApi29.toString(),
                    "reference_api29_original_activity_retired" to referenceApi29.toString(),
                    "stale_callback_durable_lifecycle_unchanged" to "true",
                    "stale_callback_lifecycle_before_sha256" to
                        flutterCancelledLifecycleSHA256,
                    "stale_callback_lifecycle_after_sha256" to
                        stoppedAfterStaleLifecycleSHA256,
                ),
            )

            val beforeAcceptedStart = readFlutterHeartbeat(context)
            clickFlutterIdentifier(
                uiAutomation = uiAutomation,
                semanticsID = START_TUNNEL_ID,
                controlLabel = "retry Start",
            )
            clickFrameworkVpnDialogButton(
                uiAutomation = uiAutomation,
                viewID = ANDROID_POSITIVE_BUTTON_ID,
                actionLabel = "positive",
            )
            awaitVpnConsentGranted(context)
            if (referenceApi29) {
                foregroundReferenceApi29Task(
                    context = context,
                    uiAutomation = uiAutomation,
                    taskID = journeyActivity.taskId,
                )
            }
            val firstRunning = waitForAppliedRunning(host, profileID)
            assertExactSuccessor(
                label = "Start after Flutter pending cancellation",
                previous = requireSessionCursor(
                    stoppedAfterReferenceActivityRetirement,
                    "stopped after stale framework callback",
                ),
                successor = requireSessionCursor(firstRunning, "first running"),
            )
            val firstRunningHeartbeat = waitForFlutterIdleHeartbeatAllowingOneSessionReplacement(
                context = context,
                expectedTunnelStatus = FLUTTER_RUNNING_STATUS,
                previous = beforeAcceptedStart,
                allowSessionReplacement = referenceApi29,
            )
            val referenceApi29PositiveHeartbeatSessionReplaced =
                referenceApi29 &&
                    firstRunningHeartbeat.sessionID != beforeAcceptedStart.sessionID
            reportStage(
                instrumentation = instrumentation,
                stage = STAGE_FIRST_RUNNING,
                values = statusEvidence(firstRunning) + mapOf(
                    "reference_api29_positive_heartbeat_session_replaced" to
                        referenceApi29PositiveHeartbeatSessionReplaced.toString(),
                ),
            )

            awaitFlutterIdentifier(uiAutomation, QUICK_SETTINGS_HINT_ID)
            awaitFlutterIdentifierClickable(
                uiAutomation = uiAutomation,
                semanticsID = QUICK_SETTINGS_GUIDE_ID,
                description = "first successful connection Quick Settings guide",
                requiredRootPackage = context.packageName,
            )
            clickFlutterIdentifier(
                uiAutomation = uiAutomation,
                semanticsID = QUICK_SETTINGS_GUIDE_ID,
                controlLabel = "Quick Settings guide",
                requiredRootPackage = context.packageName,
            )
            awaitFlutterIdentifier(uiAutomation, SETTINGS_QUICK_SETTINGS_ID)
            clickFlutterIdentifier(
                uiAutomation = uiAutomation,
                semanticsID = SETTINGS_CLOSE_ID,
                controlLabel = "close settings after Quick Settings guide",
                requiredRootPackage = context.packageName,
            )
            waitForQuickSettingsHintAcknowledged(host)
            awaitFlutterIdentifierAbsent(
                uiAutomation = uiAutomation,
                semanticsID = QUICK_SETTINGS_HINT_ID,
                description = "acknowledged Quick Settings discovery hint",
                requiredRootPackage = context.packageName,
            )
            awaitFlutterIdentifierClickable(
                uiAutomation = uiAutomation,
                semanticsID = STOP_TUNNEL_ID,
                description = "Stop after Quick Settings discovery acknowledgement",
                requiredRootPackage = context.packageName,
            )
            reportStage(
                instrumentation = instrumentation,
                stage = STAGE_QUICK_SETTINGS_GUIDE_ACKNOWLEDGED,
                values = statusEvidence(firstRunning) + mapOf(
                    "hint_semantics_id" to QUICK_SETTINGS_HINT_ID,
                    "guide_semantics_id" to QUICK_SETTINGS_GUIDE_ID,
                    "settings_semantics_id" to SETTINGS_QUICK_SETTINGS_ID,
                    "host_acknowledgement_persisted" to "true",
                    "hint_absent_after_acknowledgement" to "true",
                    "stop_action_clickable" to "true",
                    "system_tile_configuration_claimed" to "false",
                ),
            )

            val firstBaidu = openDefaultBrowserAndAwaitExactObservation(
                instrumentation = instrumentation,
                context = context,
                runtime = runtime,
                profileID = profileID,
                running = firstRunning,
                domain = BAIDU_DOMAIN,
                cycle = 1,
                pageRenderStage = STAGE_FIRST_BAIDU_PAGE_RENDERED,
                referenceApi29NetPilotTaskID = if (referenceApi29) {
                    journeyActivity.taskId
                } else {
                    null
                },
            )
            reportStage(
                instrumentation = instrumentation,
                stage = STAGE_FIRST_BAIDU_OBSERVED,
                values = observationEvidence(
                    firstRunning,
                    firstBaidu,
                    BAIDU_DOMAIN,
                    HTTPS_PORT,
                ),
            )
            val firstGoogle = openDefaultBrowserAndAwaitExactObservation(
                instrumentation = instrumentation,
                context = context,
                runtime = runtime,
                profileID = profileID,
                running = firstRunning,
                domain = GOOGLE_DOMAIN,
                cycle = 1,
                pageRenderStage = STAGE_FIRST_GOOGLE_PAGE_RENDERED,
                referenceApi29NetPilotTaskID = if (referenceApi29) {
                    journeyActivity.taskId
                } else {
                    null
                },
            )
            reportStage(
                instrumentation = instrumentation,
                stage = STAGE_FIRST_GOOGLE_OBSERVED,
                values = observationEvidence(
                    firstRunning,
                    firstGoogle,
                    GOOGLE_DOMAIN,
                    HTTPS_PORT,
                ),
            )

            bringNetPilotToFront(
                context = context,
                uiAutomation = uiAutomation,
                referenceApi29TaskID = if (referenceApi29) {
                    journeyActivity.taskId
                } else {
                    null
                },
            )
            assertTrue(
                "MainActivity lost its Flutter UI while returning from the browser",
                journeyActivity.awaitFirstFlutterUi(FLUTTER_UI_TIMEOUT_MS),
            )
            val firstDiagnosticsFilter = refreshDiagnosticsAndRequireDomains(
                uiAutomation = uiAutomation,
                domains = listOf(BAIDU_DOMAIN, GOOGLE_DOMAIN),
            )
            reportStage(
                instrumentation = instrumentation,
                stage = STAGE_FIRST_DIAGNOSTICS_VISIBLE,
                values = statusEvidence(firstRunning) +
                    firstDiagnosticsFilter.stageEvidence(),
            )

            clickFlutterIdentifier(
                uiAutomation = uiAutomation,
                semanticsID = HOME_NAV_ID,
                controlLabel = "Home destination before first Stop",
            )
            val beforeFirstStop = readFlutterHeartbeat(context)
            clickFlutterIdentifier(
                uiAutomation = uiAutomation,
                semanticsID = STOP_TUNNEL_ID,
                controlLabel = "first Stop",
            )
            val firstStopped = waitForStopped(host)
            assertExactSuccessor(
                label = "first Flutter Stop",
                previous = requireSessionCursor(firstRunning, "first running"),
                successor = requireSessionCursor(firstStopped, "first stopped"),
            )
            waitForFlutterIdleHeartbeat(
                context = context,
                expectedTunnelStatus = FLUTTER_STOPPED_STATUS,
                previous = beforeFirstStop,
            )
            reportStage(
                instrumentation = instrumentation,
                stage = STAGE_FIRST_STOPPED,
                values = statusEvidence(firstStopped),
            )

            val beforeSecondStart = readFlutterHeartbeat(context)
            clickFlutterIdentifier(
                uiAutomation = uiAutomation,
                semanticsID = START_TUNNEL_ID,
                controlLabel = "second Start",
            )
            val secondRunning = waitForAppliedRunning(host, profileID)
            assertExactSuccessor(
                label = "second Flutter Start",
                previous = requireSessionCursor(firstStopped, "first stopped"),
                successor = requireSessionCursor(secondRunning, "second running"),
            )
            assertNotEquals(
                "second Start reused the first running session",
                requireSessionCursor(firstRunning, "first running").ref,
                requireSessionCursor(secondRunning, "second running").ref,
            )
            waitForFlutterIdleHeartbeat(
                context = context,
                expectedTunnelStatus = FLUTTER_RUNNING_STATUS,
                previous = beforeSecondStart,
            )
            awaitFlutterIdentifierAbsent(
                uiAutomation = uiAutomation,
                semanticsID = QUICK_SETTINGS_HINT_ID,
                description = "deduplicated Quick Settings hint after second Start",
                requiredRootPackage = context.packageName,
            )
            reportStage(
                instrumentation = instrumentation,
                stage = STAGE_SECOND_RUNNING,
                values = statusEvidence(secondRunning),
            )

            val secondBaidu = openDefaultBrowserAndAwaitExactObservation(
                instrumentation = instrumentation,
                context = context,
                runtime = runtime,
                profileID = profileID,
                running = secondRunning,
                domain = BAIDU_DOMAIN,
                cycle = 2,
                pageRenderStage = STAGE_SECOND_BAIDU_PAGE_RENDERED,
                referenceApi29NetPilotTaskID = if (referenceApi29) {
                    journeyActivity.taskId
                } else {
                    null
                },
            )
            reportStage(
                instrumentation = instrumentation,
                stage = STAGE_SECOND_BAIDU_OBSERVED,
                values = observationEvidence(
                    secondRunning,
                    secondBaidu,
                    BAIDU_DOMAIN,
                    HTTPS_PORT,
                ),
            )
            val secondGoogle = openDefaultBrowserAndAwaitExactObservation(
                instrumentation = instrumentation,
                context = context,
                runtime = runtime,
                profileID = profileID,
                running = secondRunning,
                domain = GOOGLE_DOMAIN,
                cycle = 2,
                pageRenderStage = STAGE_SECOND_GOOGLE_PAGE_RENDERED,
                referenceApi29NetPilotTaskID = if (referenceApi29) {
                    journeyActivity.taskId
                } else {
                    null
                },
            )
            reportStage(
                instrumentation = instrumentation,
                stage = STAGE_SECOND_GOOGLE_OBSERVED,
                values = observationEvidence(
                    secondRunning,
                    secondGoogle,
                    GOOGLE_DOMAIN,
                    HTTPS_PORT,
                ),
            )

            bringNetPilotToFront(
                context = context,
                uiAutomation = uiAutomation,
                referenceApi29TaskID = if (referenceApi29) {
                    journeyActivity.taskId
                } else {
                    null
                },
            )
            val secondDiagnosticsFilter = refreshDiagnosticsAndRequireDomains(
                uiAutomation = uiAutomation,
                domains = listOf(BAIDU_DOMAIN, GOOGLE_DOMAIN),
            )
            reportStage(
                instrumentation = instrumentation,
                stage = STAGE_SECOND_DIAGNOSTICS_VISIBLE,
                values = statusEvidence(secondRunning) +
                    secondDiagnosticsFilter.stageEvidence(),
            )

            clickFlutterIdentifier(
                uiAutomation = uiAutomation,
                semanticsID = HOME_NAV_ID,
                controlLabel = "Home destination before final Stop",
            )
            val beforeFinalStop = readFlutterHeartbeat(context)
            clickFlutterIdentifier(
                uiAutomation = uiAutomation,
                semanticsID = STOP_TUNNEL_ID,
                controlLabel = "final Stop",
            )
            val finalStopped = waitForStopped(host)
            assertExactSuccessor(
                label = "final Flutter Stop",
                previous = requireSessionCursor(secondRunning, "second running"),
                successor = requireSessionCursor(finalStopped, "final stopped"),
            )
            waitForFlutterIdleHeartbeat(
                context = context,
                expectedTunnelStatus = FLUTTER_STOPPED_STATUS,
                previous = beforeFinalStop,
            )
            reportStage(
                instrumentation = instrumentation,
                stage = STAGE_FINAL_STOPPED,
                values = statusEvidence(finalStopped),
            )

            val catalogBeforeExport = core.listProfiles(onePageCatalogRequest())
            assertEquals(
                "final Stop changed the Core active profile identity",
                profileID,
                catalogBeforeExport.activeProfileId,
            )
            assertEquals(
                "final Stop changed the saved profile count",
                1,
                catalogBeforeExport.profilesCount,
            )
            openAdvancedDiagnostics(uiAutomation)
            val existingExportRefs = diagnosticsExportReceipts()
                .mapTo(mutableSetOf()) { receipt -> receipt.ref.logicalID }
            clickFlutterIdentifier(
                uiAutomation = uiAutomation,
                semanticsID = EXPORT_DIAGNOSTICS_ID,
                controlLabel = "diagnostics export",
            )
            clickFlutterIdentifier(
                uiAutomation = uiAutomation,
                semanticsID = EXPORT_DIAGNOSTICS_FULL_EVIDENCE_ID,
                controlLabel = "full connection evidence export level",
            )
            val exportRequest = awaitExactDiagnosticsExportManifest(existingExportRefs)
            val exportBaseline =
                FullPhysicalUiFixtureDocuments.captureExportBaseline(
                    context = context,
                    requestedFileName = exportRequest.manifest.fileName,
                )
            FullPhysicalUiFixtureDocuments.registerExportCleanupObligation(
                context = context,
                baseline = exportBaseline,
                expectedBytes = exportRequest.manifest.contentSizeBytes,
                expectedSha256 = exportRequest.manifest.contentSha256,
            )
            val exportDocument = saveSystemPickerExport(
                uiAutomation = uiAutomation,
                productionFileName = exportRequest.manifest.fileName,
            )
            val exportReceipt = awaitCompletedDiagnosticsExport(
                uiAutomation = uiAutomation,
                systemPickerPackage = exportDocument.systemPickerPackage,
                productionFileName = exportDocument.fileName,
                expectedLogicalID = exportRequest.logicalID,
                excludedLogicalIDs = existingExportRefs,
            )
            val exported = (
                exportReceipt.terminalOutcome as
                    AndroidActivityRequestTerminalOutcome.DiagnosticsExport
                ).result
            assertEquals(
                "audited picker request diverged from the immutable production manifest",
                exportRequest.manifest.fileName,
                exportDocument.fileName,
            )
            val exportedDocumentUri = Uri.parse(exported.destinationURI)
            FullPhysicalUiFixtureDocuments.recordExportCallbackCleanupObligation(
                context = context,
                baseline = exportBaseline,
                callbackUri = exportedDocumentUri,
                expectedBytes = exportRequest.manifest.contentSizeBytes,
                expectedSha256 = exportRequest.manifest.contentSha256,
            )
            val actualDocumentDisplayName = requireNotNull(
                FullPhysicalUiFixtureDocuments.documentDisplayName(
                    context,
                    exportedDocumentUri,
                ),
            ) { "completed diagnostics URI did not expose a document display name" }
            val verifiedExport = FullPhysicalUiFixtureDocuments.resolveVerifiedCreatedExport(
                context = context,
                baseline = exportBaseline,
                callbackUri = exportedDocumentUri,
                actualDisplayName = actualDocumentDisplayName,
                expectedBytes = exportRequest.manifest.contentSizeBytes,
                expectedSha256 = exportRequest.manifest.contentSha256,
            )
            FullPhysicalUiFixtureDocuments.bindExportCleanupObligation(
                context = context,
                baseline = exportBaseline,
                callbackUri = exportedDocumentUri,
                verified = verifiedExport,
                expectedBytes = exportRequest.manifest.contentSizeBytes,
                expectedSha256 = exportRequest.manifest.contentSha256,
            )
            FullPhysicalUiFixtureDocuments.registerExportUri(
                context = context,
                fileName = actualDocumentDisplayName,
                uri = verifiedExport.cleanupUri,
            )
            assertEquals(
                "completed OP210 receipt did not report the provider's actual display name",
                exported.fileName,
                actualDocumentDisplayName,
            )
            val providerNameNormalization = requireNotNull(
                FullPhysicalUiFixtureDocuments.providerNameNormalization(
                    requestedFileName = exportRequest.manifest.fileName,
                    actualDisplayName = actualDocumentDisplayName,
                ),
            ) {
                "system picker changed the production diagnostics name outside the audited " +
                    "text/plain policy: requested=${exportRequest.manifest.fileName} " +
                    "actual=$actualDocumentDisplayName"
            }
            val exportedBytes = context.contentResolver
                .openInputStream(exportedDocumentUri)
                ?.use { input -> input.readBytes() }
                ?: throw AssertionError("completed diagnostics URI could not be read back")
            try {
                assertEquals(exported.bytesWritten, exportedBytes.size.toLong())
                assertEquals(exported.contentSha256, sha256Fingerprint(exportedBytes))
                val catalogAfterExport = core.listProfiles(onePageCatalogRequest())
                assertEquals(
                    "diagnostics export changed the Core StateVersion",
                    catalogBeforeExport.stateVersion,
                    catalogAfterExport.stateVersion,
                )
                assertEquals(
                    "diagnostics export changed the Core active profile identity",
                    catalogBeforeExport.activeProfileId,
                    catalogAfterExport.activeProfileId,
                )
                assertEquals(
                    "diagnostics export changed the saved profile catalogue",
                    catalogBeforeExport.profilesList,
                    catalogAfterExport.profilesList,
                )
                val report = exportedBytes.toString(Charsets.UTF_8)
                assertExportBoundToFinalStoppedSession(
                    report = report,
                    profileID = profileID,
                    finalStopped = finalStopped,
                    secondRunning = secondRunning,
                )
                    FullPhysicalUiFixtureDocuments.deleteVerifiedExportAndConfirm(
                        context,
                        verifiedExport,
                )
                assertTrue(
                    "documents-provider callback URI remained queryable or readable after the " +
                        "exact MediaStore export row was deleted",
                    FullPhysicalUiFixtureDocuments.awaitCallbackUriInaccessibleAfterDelete(
                        context,
                        exportedDocumentUri,
                    ),
                )
                FullPhysicalUiFixtureDocuments.completeExportCleanupObligation(context)
                FullPhysicalUiFixtureDocuments.forgetExport(
                    context = context,
                    fileName = actualDocumentDisplayName,
                    uri = verifiedExport.cleanupUri,
                )
                reportStage(
                    instrumentation = instrumentation,
                    stage = STAGE_DIAGNOSTICS_EXPORTED,
                    values = statusEvidence(finalStopped) + mapOf(
                        "journey" to "passed",
                        "system_picker_package" to exportDocument.systemPickerPackage,
                        "export_file_name" to exported.fileName,
                        "diagnostics_export_evidence_level" to
                            DIAGNOSTICS_EXPORT_FULL_EVIDENCE_LEVEL,
                        "export_sha256" to exported.contentSha256,
                        "export_bytes" to exported.bytesWritten.toString(),
                        "export_document_deleted" to "true",
                        "export_request_identity_sha256" to
                            sha256Hex(exportRequest.logicalID),
                        "new_export_receipt_count" to
                            exportRequest.newReceiptCount.toString(),
                        "system_picker_flow" to exportDocument.systemPickerFlow,
                        "location_click_count" to
                            exportDocument.locationClickCount.toString(),
                        "visible_file_name" to exportDocument.visibleFileName,
                        "hidden_extension_policy" to
                            exportDocument.hiddenExtensionPolicy,
                        "save_click_count" to exportDocument.saveClickCount.toString(),
                        "overwrite_prompt_seen" to "false",
                        "picker_return_confirmed" to "true",
                        "requested_file_name" to exportRequest.manifest.fileName,
                        "actual_document_display_name" to actualDocumentDisplayName,
                        "actual_display_name_matches_receipt" to "true",
                        "provider_name_normalization" to providerNameNormalization,
                        "export_uri_identity_sha256" to
                            sha256Hex(exportedDocumentUri.toString()),
                        "cleanup_uri_identity_sha256" to
                            sha256Hex(verifiedExport.cleanupUri.toString()),
                        "callback_mapped_media_uri_count" to "1",
                        "callback_cleanup_checkpoint" to
                            "callback_uri_exact_media_uri_persisted_before_name",
                        "exact_callback_row_query_count" to
                            verifiedExport.exactCallbackRowQueryCount.toString(),
                        "exact_callback_row_identity" to
                            "${verifiedExport.mediaStoreVolumeName}:" +
                            verifiedExport.mediaStoreRowID,
                        "exact_callback_row_generation_added" to
                            verifiedExport.mediaStoreGenerationAdded.toString(),
                        "exact_callback_row_creation_fence_kind" to
                            verifiedExport.mediaStoreCreationFenceKind,
                        "exact_callback_row_generation_after_baseline" to "true",
                        "exact_callback_row_publish_state" to
                            "published_non_pending",
                        "exact_callback_row_verification" to
                            if (
                                verifiedExport.mediaStoreCreationFenceKind ==
                                FullPhysicalUiFixtureDocuments
                                    .CREATION_FENCE_GENERATION_ADDED
                            ) {
                                "canonical_identity_generation_name_size_sha256"
                            } else {
                                "canonical_identity_row_id_fence_name_size_sha256"
                            },
                        "export_cleanup_strategy" to
                            "callback_mapped_mediastore_uri",
                        "callback_to_media_uri_match" to "true",
                        "callback_uri_unavailable_after_delete" to "true",
                        "preexisting_document_deleted_count" to "0",
                        "second_running_artifact_sha256" to
                            secondRunning.lifecycle.artifactApply.appliedArtifact.configSha256,
                    ),
                )
            } finally {
                exportedBytes.fill(0)
            }

        } catch (failure: Throwable) {
            primaryFailure = failure
            throw failure
        } finally {
            privateYaml.fill('\u0000')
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
                hostForCleanup?.let(::stopDurableVpnIfNeeded)
            }.exceptionOrNull())
            captureCleanupFailure(runCatching {
                publishedDocumentForCleanup?.let { published ->
                    FullPhysicalUiFixtureDocuments.deleteExactAndConfirm(
                        context,
                        published.uri,
                    )
                }
            }.exceptionOrNull())
            captureCleanupFailure(runCatching {
                FullPhysicalUiFixtureDocuments.cleanupExportObligation(context)
                FullPhysicalUiFixtureDocuments.cleanupTrackedExportDocuments(context)
            }.exceptionOrNull())
            cleanupFailure?.let { failure ->
                if (primaryFailure == null) {
                    throw failure
                }
                primaryFailure.addSuppressed(failure)
            }
        }
    }

    private fun requireDedicatedInvocationOrSkipBroadSuite(arguments: Bundle) {
        val enabled = arguments.getString(ARG_FULL_UI_JOURNEY) == "true"
        val selectedTest = arguments.getString("class").orEmpty()
        val explicitlySelected = selectedTest.contains(javaClass.name)
        if (explicitlySelected && !enabled) {
            throw AssertionError(
                "explicit full physical UI journey selection requires " +
                    "-e $ARG_FULL_UI_JOURNEY true; a dedicated invocation must fail " +
                    "instead of being reported as skipped",
            )
        }
        assumeTrue(
            "full physical Flutter/system-picker/browser acceptance is not part of broad " +
                "connected tests; run make android-physical-arm64-full-ui-journey",
            enabled,
        )
    }

    private fun assertNotificationPermission(context: Context) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            assertEquals(
                "dedicated gate must grant notification permission before the UI journey",
                PackageManager.PERMISSION_GRANTED,
                context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS),
            )
        }
    }

    private fun requireReferenceApi29FileName(arguments: Bundle): String {
        val fileName = arguments.getString(ARG_REFERENCE_API29_FILE_NAME).orEmpty()
        assertTrue(
            "reference API 29 full UI journey omitted a safe Downloads filename",
            REFERENCE_API29_FILE_NAME.matches(fileName),
        )
        return fileName
    }

    private fun readExactPrivateYaml(
        instrumentationContext: Context,
        arguments: Bundle,
    ): CharArray {
        val expectedSHA256 = arguments.getString(ARG_YAML_SHA256).orEmpty().lowercase()
        assertTrue(
            "dedicated full UI journey omitted a canonical fixture SHA-256",
            expectedSHA256.matches(Regex("[0-9a-f]{64}")),
        )
        val expectedBytes = arguments.getString(ARG_YAML_BYTES)?.toLongOrNull()
        assertTrue(
            "dedicated full UI journey omitted a positive fixture byte count",
            expectedBytes != null && expectedBytes > 0,
        )
        assertTrue(
            "private fixture name must retain a real .yaml or .yml suffix",
            PRIVATE_YAML_ASSET.endsWith(".yaml") || PRIVATE_YAML_ASSET.endsWith(".yml"),
        )
        val assets = instrumentationContext.assets.list("").orEmpty()
        assertTrue(
            "private androidTest YAML asset is absent from the dedicated test APK",
            PRIVATE_YAML_ASSET in assets,
        )
        val bytes = instrumentationContext.assets.open(PRIVATE_YAML_ASSET).use { it.readBytes() }
        try {
            assertEquals(expectedBytes, bytes.size.toLong())
            assertEquals(expectedSHA256, sha256Hex(bytes))
            return bytes.toString(Charsets.UTF_8).toCharArray()
        } finally {
            bytes.fill(0)
        }
    }

    private fun assertInitiallyStoppedAndEmpty(
        host: ProductionControlV1ConnectedTestClient,
        core: CoreControlV1ConnectedTestClient,
    ) {
        val status = host.tunnelStatus()
        assertEquals(
            "dedicated gate must begin from one freshly cleared stopped app state",
            TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED,
            status.lifecycle.state,
        )
        assertFalse("freshly cleared state retained a Host runtime", status.runtime.hostRuntimeActive)
        val catalog = core.listProfiles(onePageCatalogRequest())
        assertEquals("freshly cleared Core retained saved Profiles", 0, catalog.profilesCount)
        assertTrue("freshly cleared Core retained an active Profile", catalog.activeProfileId.isEmpty())
        assertTrue("freshly cleared OP105 omitted StateVersion", catalog.hasStateVersion())
    }

    private fun onePageCatalogRequest(): ListProfilesRequest =
        ListProfilesRequest.newBuilder().setPageSize(32).build()

    private fun awaitCatalog(
        core: CoreControlV1ConnectedTestClient,
        description: String,
        predicate: (ListProfilesResponse) -> Boolean,
    ): ListProfilesResponse {
        val deadline = SystemClock.elapsedRealtime() + CORE_SETTLEMENT_TIMEOUT_MS
        var catalog = core.listProfiles(onePageCatalogRequest())
        while (!predicate(catalog) && SystemClock.elapsedRealtime() < deadline) {
            SystemClock.sleep(POLL_INTERVAL_MS)
            catalog = core.listProfiles(onePageCatalogRequest())
        }
        assertTrue("timed out waiting for $description: $catalog", predicate(catalog))
        assertTrue("$description OP105 omitted StateVersion", catalog.hasStateVersion())
        assertTrue("$description unexpectedly exceeded one catalog page", catalog.nextPageToken.isEmpty())
        return catalog
    }

    private fun launchIntent(context: Context): Intent = requireNotNull(
        context.packageManager.getLaunchIntentForPackage(context.packageName),
    ) { "target package has no launch activity" }.apply {
        addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TASK)
        putStringArrayListExtra(DART_ENTRYPOINT_ARGS_EXTRA, arrayListOf(UI_HEARTBEAT_ARGUMENT))
    }

    private fun enableInteractiveWindowRetrieval(uiAutomation: UiAutomation) {
        val serviceInfo = uiAutomation.serviceInfo
        serviceInfo.flags =
            serviceInfo.flags or AccessibilityServiceInfo.FLAG_RETRIEVE_INTERACTIVE_WINDOWS
        uiAutomation.serviceInfo = serviceInfo
        assertTrue(
            "UiAutomation did not retain interactive-window retrieval",
            uiAutomation.serviceInfo.flags and
                AccessibilityServiceInfo.FLAG_RETRIEVE_INTERACTIVE_WINDOWS != 0,
        )
    }

    private fun launchMainActivity(
        instrumentation: android.app.Instrumentation,
        launchIntent: Intent,
        referenceApi29: Boolean,
    ): MainActivity {
        val monitor = instrumentation.addMonitor(MainActivity::class.java.name, null, false)
        return try {
            if (referenceApi29) {
                // MIUI 12 accepts app-UID cross-task starts without ever foregrounding them. The
                // audited reference profile therefore issues this one fixed, non-network command
                // through UiAutomation's shell identity; the monitor below still proves creation
                // of the exact MainActivity. The API 35+ launch path remains unchanged.
                val component = requireNotNull(launchIntent.component) {
                    "reference API 29 launch intent omitted its exact component"
                }
                assertEquals(TARGET_PACKAGE, component.packageName)
                assertEquals(MainActivity::class.java.name, component.className)
                val output = executeUiAutomationShellCommand(
                    uiAutomation = instrumentation.uiAutomation,
                    command =
                        "am start -f 0x10008000 -n " +
                            "$TARGET_PACKAGE/${MainActivity::class.java.name} $HEARTBEAT_SHELL_EXTRA",
                )
                assertFalse(
                    "reference API 29 shell launch failed: $output",
                    output.contains("Error:"),
                )
            } else {
                instrumentation.targetContext.startActivity(launchIntent)
            }
            val activity = requireNotNull(
                instrumentation.waitForMonitorWithTimeout(monitor, ACTIVITY_CREATE_TIMEOUT_MS),
            ) { "MainActivity was not created within ${ACTIVITY_CREATE_TIMEOUT_MS}ms" }
            assertTrue("launch intent did not resolve to MainActivity", activity is MainActivity)
            activity as MainActivity
            assertTrue(
                "Flutter did not render its first UI within ${FLUTTER_UI_TIMEOUT_MS}ms",
                activity.awaitFirstFlutterUi(FLUTTER_UI_TIMEOUT_MS),
            )
            activity
        } finally {
            instrumentation.removeMonitor(monitor)
        }
    }

    private fun executeUiAutomationShellCommand(
        uiAutomation: UiAutomation,
        command: String,
    ): String = ParcelFileDescriptor.AutoCloseInputStream(
        uiAutomation.executeShellCommand(command),
    ).bufferedReader(Charsets.UTF_8).use { reader -> reader.readText() }

    private fun foregroundReferenceApi29NetPilotInSeparateTask(
        instrumentation: android.app.Instrumentation,
        uiAutomation: UiAutomation,
    ): MainActivity {
        val monitor = instrumentation.addMonitor(MainActivity::class.java.name, null, false)
        return try {
            val output = executeUiAutomationShellCommand(
                uiAutomation = uiAutomation,
                command =
                    "am start -f 0x18000000 -n " +
                        "$TARGET_PACKAGE/${MainActivity::class.java.name} $HEARTBEAT_SHELL_EXTRA",
            )
            assertFalse(
                "reference API 29 separate-task foreground reentry failed: $output",
                output.contains("Error:"),
            )
            val launched = requireNotNull(
                instrumentation.waitForMonitorWithTimeout(monitor, ACTIVITY_CREATE_TIMEOUT_MS),
            ) { "reference API 29 separate-task MainActivity was not created" }
            assertTrue(
                "reference API 29 separate task did not resolve to MainActivity",
                launched is MainActivity,
            )
            launched as MainActivity
            assertTrue(
                "reference API 29 separate-task Flutter UI did not render",
                launched.awaitFirstFlutterUi(FLUTTER_UI_TIMEOUT_MS),
            )
            awaitActivePackage(
                uiAutomation = uiAutomation,
                expectedPackage = TARGET_PACKAGE,
                description = "reference API 29 separate-task Flutter reentry",
            )
            launched
        } finally {
            instrumentation.removeMonitor(monitor)
        }
    }

    private fun retireReferenceApi29OriginalActivity(
        instrumentation: android.app.Instrumentation,
        context: Context,
        uiAutomation: UiAutomation,
        originalActivity: MainActivity,
        retainedActivity: MainActivity,
    ) {
        assertNotEquals(
            "reference API 29 separate Flutter Activity reused the original task",
            originalActivity.taskId,
            retainedActivity.taskId,
        )
        assertFalse(
            "reference API 29 original Activity disappeared before stale callback verification",
            originalActivity.isDestroyed,
        )
        instrumentation.runOnMainSync { originalActivity.finish() }
        val deadline = SystemClock.elapsedRealtime() + ACTIVITY_CREATE_TIMEOUT_MS
        while (!originalActivity.isDestroyed && SystemClock.elapsedRealtime() < deadline) {
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        assertTrue(
            "reference API 29 original Activity did not retire after stale callback verification",
            originalActivity.isDestroyed,
        )
        foregroundReferenceApi29Task(
            context = context,
            uiAutomation = uiAutomation,
            taskID = retainedActivity.taskId,
        )
    }

    private fun foregroundReferenceApi29Task(
        context: Context,
        uiAutomation: UiAutomation,
        taskID: Int,
    ) {
        val activityManager = context.getSystemService(Context.ACTIVITY_SERVICE) as ActivityManager
        val exactTasks = activityManager.appTasks.filter { task -> task.taskInfo.taskId == taskID }
        assertEquals(
            "reference API 29 retained Flutter task identity is missing or ambiguous",
            1,
            exactTasks.size,
        )
        exactTasks.single().moveToFront()
        awaitActivePackage(
            uiAutomation = uiAutomation,
            expectedPackage = TARGET_PACKAGE,
            description = "reference API 29 retained Flutter task",
        )
    }

    private fun abandonReferenceApi29VpnDialog(uiAutomation: UiAutomation) {
        val output = executeUiAutomationShellCommand(
            uiAutomation = uiAutomation,
            command = "am force-stop com.android.vpndialogs",
        )
        assertFalse(
            "reference API 29 VPN dialog process stop failed: $output",
            output.contains("Error:"),
        )
    }

    private fun bringNetPilotToFront(
        context: Context,
        uiAutomation: UiAutomation,
        referenceApi29TaskID: Int?,
    ) {
        if (referenceApi29TaskID != null) {
            foregroundReferenceApi29Task(
                context = context,
                uiAutomation = uiAutomation,
                taskID = referenceApi29TaskID,
            )
            return
        }
        val intent = requireNotNull(
            context.packageManager.getLaunchIntentForPackage(context.packageName),
        ).apply {
            addFlags(
                Intent.FLAG_ACTIVITY_NEW_TASK or
                    Intent.FLAG_ACTIVITY_REORDER_TO_FRONT or
                    Intent.FLAG_ACTIVITY_SINGLE_TOP,
            )
        }
        context.startActivity(intent)
        awaitActivePackage(
            uiAutomation = uiAutomation,
            expectedPackage = context.packageName,
            description = "NetPilot after external browser/system-picker activity",
        )
    }

    private fun selectExactSystemPickerFile(
        uiAutomation: UiAutomation,
        displayName: String,
    ): String {
        val auditedPicker = awaitAuditedSystemPickerRoot(
            uiAutomation,
            "ACTION_OPEN_DOCUMENT",
        )
        val root = auditedPicker.root
        val systemPickerPackage = auditedPicker.packageName
        var browsingDownloads = false
        if (systemPickerPackage == COLOROS_SYSTEM_PICKER_PACKAGE) {
            browsingDownloads = openColorOsDownloadsIfAvailable(uiAutomation, displayName)
            if (!browsingDownloads) {
                require(displayName.length <= COLOROS_SEARCH_MAX_TEXT_LENGTH) {
                    "ColorOS exact picker search cannot retain a filename longer than " +
                        "$COLOROS_SEARCH_MAX_TEXT_LENGTH characters: length=${displayName.length}"
                }
                enterExactColorOsPickerSearch(uiAutomation, displayName)
            }
        } else if (Build.VERSION.SDK_INT == Build.VERSION_CODES.Q) {
            openExactDocumentsUiDownloadsRoot(
                uiAutomation = uiAutomation,
                systemPickerPackage = systemPickerPackage,
            )
        } else {
            enterExactDocumentsUiPickerSearch(
                uiAutomation = uiAutomation,
                systemPickerPackage = systemPickerPackage,
                displayName = displayName,
            )
        }
        val deadline = SystemClock.elapsedRealtime() + DOCUMENT_UI_TIMEOUT_MS
        var lastSummary = describeRoot(root)
        var lastColorOsTitleCandidateCount = 0
        var exactRowBounds: Rect? = null
        var exactRowStableSince = 0L
        while (SystemClock.elapsedRealtime() < deadline) {
            val current = uiAutomation.rootInActiveWindow
            if (current != null) {
                lastSummary = describeRoot(current)
                if (
                    systemPickerPackage == COLOROS_SYSTEM_PICKER_PACKAGE &&
                    !browsingDownloads && !isColorOsSearchResultPageReady(current, displayName)
                ) {
                    awaitColorOsSearchResultPage(uiAutomation, displayName)
                    SystemClock.sleep(POLL_INTERVAL_MS)
                    continue
                }
                val currentNodes = allNodes(current)
                if (systemPickerPackage == COLOROS_SYSTEM_PICKER_PACKAGE) {
                    lastColorOsTitleCandidateCount = currentNodes.count { node ->
                        node.isVisibleToUser && node.viewIdResourceName == COLOROS_SEARCH_RESULT_TITLE_RESOURCE_ID
                    }
                }
                val exact = currentNodes.filter { node ->
                    if (systemPickerPackage == COLOROS_SYSTEM_PICKER_PACKAGE) {
                        node.packageName?.toString() == COLOROS_SYSTEM_PICKER_PACKAGE &&
                            node.isVisibleToUser && isExactColorOsResultTitle(node, displayName)
                    } else {
                        node.viewIdResourceName == "android:id/title" &&
                            node.text?.toString() == displayName &&
                            hasAncestorResourceID(
                                node = node,
                                resourceID =
                                    "$systemPickerPackage:id/$DOCUMENTS_UI_DIRECTORY_LIST_RESOURCE_NAME",
                            )
                    }
                }
                val exactSelectableRows = exact
                    .mapNotNull { named ->
                        if (systemPickerPackage == COLOROS_SYSTEM_PICKER_PACKAGE) {
                            clickableSelfOrAncestor(named)
                        } else {
                            ancestorWithResourceID(
                                node = named,
                                resourceID =
                                    "$systemPickerPackage:id/$DOCUMENTS_UI_ITEM_ROOT_RESOURCE_NAME",
                            )?.takeIf { row ->
                                row.isEnabled && row.isFocusable && row.isVisibleToUser
                            }
                        }
                    }
                    .distinct()
                if (exactSelectableRows.size > 1) {
                    throw AssertionError(
                        "system picker exposed multiple exact private YAML rows: " +
                            "name=$displayName exactNodes=${exact.size} " +
                            "selectableRows=${exactSelectableRows.size}",
                    )
                }
                val selectable = exactSelectableRows.singleOrNull()
                if (selectable == null) {
                    exactRowBounds = null
                } else {
                    if (systemPickerPackage != COLOROS_SYSTEM_PICKER_PACKAGE) {
                        // DocumentsUI can expose a title while RecyclerView is still scrolling.
                        // Keep the tap bound to the exact row once its visible position settles.
                        val bounds = Rect().also(selectable::getBoundsInScreen)
                        val now = SystemClock.elapsedRealtime()
                        if (bounds != exactRowBounds) {
                            exactRowBounds = bounds
                            exactRowStableSince = now
                        }
                        if (now - exactRowStableSince < UI_TOUCH_SETTLE_MS) {
                            SystemClock.sleep(POLL_INTERVAL_MS)
                            continue
                        }
                    }
                    val activated = if (systemPickerPackage == COLOROS_SYSTEM_PICKER_PACKAGE && !browsingDownloads) {
                        selectable.performAction(AccessibilityNodeInfo.ACTION_CLICK)
                    } else {
                        tapExactAccessibilityNode(
                            uiAutomation = uiAutomation,
                            root = current,
                            node = selectable,
                            label = "System picker exact private YAML row",
                        )
                    }
                    if (activated) {
                        awaitSystemPickerReturnToNetPilot(
                            uiAutomation = uiAutomation,
                            systemPickerPackage = systemPickerPackage,
                            selectedDisplayName = displayName,
                        )
                        return systemPickerPackage
                    }
                }
                if (browsingDownloads) {
                    scrollColorOsFileList(uiAutomation, current)
                } else {
                    scrollOne(current, AccessibilityNodeInfo.ACTION_SCROLL_FORWARD)
                }
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "audited system document picker did not expose the exact newly published YAML " +
                "'$displayName'; " +
                "last=$lastSummary " +
                "colorOsTitleCandidateCount=$lastColorOsTitleCandidateCount",
        )
    }

    private fun openColorOsDownloadsIfAvailable(uiAutomation: UiAutomation, displayName: String): Boolean {
        val pkg = COLOROS_SYSTEM_PICKER_PACKAGE
        val downloadNames = setOf("Download", "下载")
        var openedMenu = false
        var choseFiles = false
        var storageTaps = 0
        var folderTappedAt = 0L
        var lastTap = 0L
        var scans = 0
        var rewind = true
        val started = SystemClock.elapsedRealtime()
        while (SystemClock.elapsedRealtime() - started < DOCUMENT_UI_TIMEOUT_MS) {
            val root = uiAutomation.rootInActiveWindow
            val now = SystemClock.elapsedRealtime()
            if (root != null && root.packageName?.toString() == pkg && now - lastTap >= 550L) {
                val visible = allNodes(root).filter { it.isVisibleToUser && it.packageName?.toString() == pkg }
                val header = visible.singleOrNull { it.viewIdResourceName == "$pkg:id/title_view" }
                val menu = visible.filter { it.viewIdResourceName == "$pkg:id/popup_list_window_item_title" }
                val headerName = header?.text?.toString()
                val exactStorage = visible.filter {
                    it.viewIdResourceName == "$pkg:id/item_container" &&
                        it.contentDescription?.toString()?.substringBefore(',')?.trim() == "全部文件"
                }
                fun click(node: AccessibilityNodeInfo, label: String) {
                    check(node.isEnabled && node.isVisibleToUser && node.packageName?.toString() == pkg)
                    check(tapExactAccessibilityNode(uiAutomation, root, node, label))
                    lastTap = SystemClock.elapsedRealtime()
                }
                when {
                    headerName in downloadNames -> return true
                    storageTaps > 0 -> {
                        // A successful tap alone does not prove that the picker changed directories.
                        if (visible.any { isExactColorOsResultTitle(it, displayName) }) return true
                        val folder = exactColorOsDownloadsRow(visible, downloadNames)
                        if (folderTappedAt == 0L && folder != null) {
                            click(folder, "ColorOS Downloads folder")
                            folderTappedAt = lastTap
                        } else if (
                            folderTappedAt == 0L && storageTaps == 1 && now - lastTap >= 1_500L &&
                            headerName == "文件" && exactStorage.isNotEmpty() &&
                            visible.none { it.viewIdResourceName == COLOROS_SEARCH_RESULT_TITLE_RESOURCE_ID }
                        ) {
                            click(exactStorage.single(), "ColorOS retry all-files storage")
                            storageTaps++
                        } else {
                            val scanLimit = scans >= 42 || folderTappedAt > 0L && now - folderTappedAt >= 4_000L
                            if (scanLimit && hasUniqueColorOsSearchControl(visible)) return false
                            // The second selection can reopen a list scrolled past Downloads.
                            val list = visible.filter { it.isEnabled && it.isScrollable }
                                .maxByOrNull(::accessibilityNodeArea)
                            if (rewind && scans < 12 && list != null) {
                                rewind = list.performAction(AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD)
                            } else {
                                scrollColorOsFileList(uiAutomation, root)
                            }
                            scans++
                            SystemClock.sleep(260L)
                        }
                    }
                    headerName == "文件" && exactStorage.isNotEmpty() -> {
                        click(exactStorage.single(), "ColorOS all-files storage")
                        storageTaps++
                    }
                    openedMenu && !choseFiles && menu.isNotEmpty() -> {
                        check(menu.size == 2 && menu.map { it.text?.toString() }.toSet() == setOf("最近", "文件")) {
                            "ColorOS location menu did not expose the two expected choices"
                        }
                        click(menu.single { it.text?.toString() == "文件" }, "ColorOS Files location")
                        choseFiles = true
                    }
                    !openedMenu && header != null && headerName == "最近" -> {
                        val chooser = ancestorWithResourceID(header.parent, "$pkg:id/title_layout")
                            ?: return false
                        click(chooser, "ColorOS location menu")
                        openedMenu = true
                    }
                    !openedMenu && now - started >= 2_000L -> return false
                }
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "ColorOS did not reach Downloads: menu=$openedMenu files=$choseFiles storageTaps=$storageTaps scans=$scans",
        )
    }

    private fun exactColorOsDownloadsRow(
        visible: List<AccessibilityNodeInfo>,
        downloadNames: Set<String>,
    ): AccessibilityNodeInfo? {
        val pkg = COLOROS_SYSTEM_PICKER_PACKAGE
        val container = "$pkg:id/item_container"
        val folderIds = setOf(container, "$pkg:id/item_title", COLOROS_SEARCH_RESULT_TITLE_RESOURCE_ID)
        val folders = visible.filter { node ->
            node.viewIdResourceName in folderIds &&
                (node.text?.toString() in downloadNames ||
                    node.viewIdResourceName == container &&
                    node.contentDescription?.toString()?.substringBefore(',')?.trim() in downloadNames)
        }.map { node ->
            // The title and its content description often represent the same selectable row.
            ancestorWithResourceID(node, container) ?: clickableSelfOrAncestor(node) ?: node
        }.distinct()
        check(folders.size <= 1) { "ColorOS exposed ambiguous Downloads folders" }
        return folders.singleOrNull()
    }

    private fun hasUniqueColorOsSearchControl(visible: List<AccessibilityNodeInfo>): Boolean =
        visible.count { node ->
            node.isEnabled && node.isClickable && when (node.viewIdResourceName) {
                COLOROS_SEARCH_BUTTON_RESOURCE_ID ->
                    node.contentDescription?.toString() == COLOROS_SEARCH_BUTTON_CONTENT_DESCRIPTION
                COLOROS_SEARCH_FIELD_RESOURCE_ID ->
                    node.className?.toString() == COLOROS_SEARCH_FIELD_CLASS_NAME && node.isFocusable &&
                        (node.hintText?.toString() == COLOROS_SEARCH_FIELD_HINT ||
                            node.text?.toString() == COLOROS_SEARCH_FIELD_HINT)
                else -> false
            }
        } == 1

    private fun scrollColorOsFileList(uiAutomation: UiAutomation, root: AccessibilityNodeInfo) {
        if (root.packageName?.toString() != COLOROS_SYSTEM_PICKER_PACKAGE) return
        val list = allNodes(root)
            .filter { it.isVisibleToUser && it.isEnabled && it.isScrollable }
            .maxByOrNull(::accessibilityNodeArea) ?: return
        val bounds = Rect().also(list::getBoundsInScreen)
        if (!bounds.intersect(Rect().also(root::getBoundsInScreen)) || bounds.height() < 8) return
        val x = bounds.centerX()
        val start = bounds.bottom - bounds.height() / 5
        val end = bounds.top + bounds.height() / 4
        val output = executeUiAutomationShellCommand(uiAutomation, "input swipe $x $start $x $end 350")
        check(!output.contains("Error:")) { "ColorOS file list swipe failed" }
    }

    private fun isExactColorOsResultTitle(
        node: AccessibilityNodeInfo,
        displayName: String,
    ): Boolean =
        node.viewIdResourceName == COLOROS_SEARCH_RESULT_TITLE_RESOURCE_ID &&
            node.text
                ?.toString()
                ?.replace("\r", "")
                ?.replace("\n", "") == displayName

    private fun isColorOsSearchResultPageReady(
        root: AccessibilityNodeInfo,
        displayName: String,
    ): Boolean {
        if (root.packageName?.toString() != COLOROS_SYSTEM_PICKER_PACKAGE) return false
        val allFilesTabs = allNodes(root).filter { node ->
            node.contentDescription?.toString() ==
                COLOROS_SEARCH_ALL_FILES_TAB_CONTENT_DESCRIPTION
        }
        val archiveTabs = allNodes(root).filter { node ->
            node.contentDescription?.toString() ==
                COLOROS_SEARCH_ARCHIVE_TAB_CONTENT_DESCRIPTION
        }
        if (allFilesTabs.size > 1 || archiveTabs.size > 1) {
            throw AssertionError(
                "ColorOS picker exposed ambiguous exact search tabs before result scan: " +
                    "all=${allFilesTabs.size} archive=${archiveTabs.size}",
            )
        }
        val allFilesTab = allFilesTabs.singleOrNull()
        val archiveTab = archiveTabs.singleOrNull()
        if (allFilesTab == null || archiveTab == null) {
            return archiveTab?.isSelected != true && hasUniqueColorOsSearchResult(root, displayName)
        }
        return allFilesTab.isSelected && !archiveTab.isSelected
    }

    private fun hasUniqueColorOsSearchResult(root: AccessibilityNodeInfo, displayName: String): Boolean {
        val nodes = allNodes(root)
        val field = nodes.singleOrNull { it.viewIdResourceName == COLOROS_SEARCH_FIELD_RESOURCE_ID }
        if (field?.text?.toString() != displayName) return false
        val titles = nodes.filter { isExactColorOsResultTitle(it, displayName) && it.isVisibleToUser }
        check(titles.size <= 1) { "ColorOS search returned multiple visible exact YAML titles" }
        val title = titles.singleOrNull() ?: return false
        return clickableSelfOrAncestor(title) != null
    }

    private fun enterExactColorOsPickerSearch(
        uiAutomation: UiAutomation,
        displayName: String,
    ) {
        val searchButtonDeadline = SystemClock.elapsedRealtime() + DOCUMENT_UI_TIMEOUT_MS
        var lastSummary = "none"
        var searchClicked = false
        while (!searchClicked && SystemClock.elapsedRealtime() < searchButtonDeadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null) {
                lastSummary = describeRoot(root)
                assertEquals(
                    "ColorOS picker search must remain inside the audited package",
                    COLOROS_SYSTEM_PICKER_PACKAGE,
                    root.packageName?.toString(),
                )
                val nodes = allNodes(root)
                val searchButtons = nodes.filter { node ->
                    node.viewIdResourceName == COLOROS_SEARCH_BUTTON_RESOURCE_ID
                }
                if (searchButtons.size > 1) {
                    throw AssertionError(
                        "ColorOS picker exposed multiple exact search buttons: " +
                            searchButtons.map {
                                it.viewIdResourceName to it.contentDescription
                            },
                    )
                }
                val searchButton = searchButtons.singleOrNull()
                if (
                    searchButton != null &&
                    searchButton.isEnabled &&
                    searchButton.isClickable
                ) {
                    assertEquals(
                        "ColorOS picker search button content description drifted",
                        COLOROS_SEARCH_BUTTON_CONTENT_DESCRIPTION,
                        searchButton.contentDescription?.toString(),
                    )
                    searchClicked = searchButton.performAction(
                        AccessibilityNodeInfo.ACTION_CLICK,
                    )
                    assertTrue(
                        "ColorOS picker exact search button rejected ACTION_CLICK",
                        searchClicked,
                    )
                } else if (searchButtons.isEmpty()) {
                    // On the Find N6 the picker exposes the search field directly in its toolbar.
                    val fields = nodes.filter { it.viewIdResourceName == COLOROS_SEARCH_FIELD_RESOURCE_ID }
                    require(fields.size <= 1) { "ColorOS picker exposed multiple search fields" }
                    val field = fields.singleOrNull()
                    if (field != null && field.className?.toString() == COLOROS_SEARCH_FIELD_CLASS_NAME &&
                        field.isEnabled && field.isFocusable && field.isClickable &&
                        (field.hintText?.toString() == COLOROS_SEARCH_FIELD_HINT ||
                            field.text?.toString() == COLOROS_SEARCH_FIELD_HINT)
                    ) {
                        searchClicked = field.performAction(AccessibilityNodeInfo.ACTION_CLICK)
                    }
                }
            }
            if (!searchClicked) {
                SystemClock.sleep(POLL_INTERVAL_MS)
            }
        }
        assertTrue(
            "ColorOS picker did not expose one enabled/clickable exact search button; " +
                "last=$lastSummary",
            searchClicked,
        )

        val searchFieldDeadline = SystemClock.elapsedRealtime() + DOCUMENT_UI_TIMEOUT_MS
        lastSummary = "none"
        while (SystemClock.elapsedRealtime() < searchFieldDeadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null) {
                lastSummary = describeRoot(root)
                assertEquals(
                    "ColorOS picker search field must remain inside the audited package",
                    COLOROS_SYSTEM_PICKER_PACKAGE,
                    root.packageName?.toString(),
                )
                val searchFields = allNodes(root).filter { node ->
                    node.viewIdResourceName == COLOROS_SEARCH_FIELD_RESOURCE_ID
                }
                if (searchFields.size > 1) {
                    throw AssertionError(
                        "ColorOS picker exposed multiple exact search fields: " +
                            searchFields.map { it.viewIdResourceName to it.className },
                    )
                }
                val searchField = searchFields.singleOrNull()
                if (searchField != null) {
                    assertEquals(
                        "ColorOS picker search field class drifted",
                        COLOROS_SEARCH_FIELD_CLASS_NAME,
                        searchField.className?.toString(),
                    )
                    val hintOrText = setOfNotNull(
                        searchField.hintText?.toString(),
                        searchField.text?.toString(),
                    )
                    assertTrue(
                        "ColorOS picker search field hint/text drifted: $hintOrText",
                        COLOROS_SEARCH_FIELD_HINT in hintOrText,
                    )
                    if (searchField.isEnabled && searchField.isFocusable) {
                        assertTrue(
                            "ColorOS picker search field does not expose ACTION_SET_TEXT",
                            searchField.actionList.any { action ->
                                action.id == AccessibilityNodeInfo.ACTION_SET_TEXT
                            },
                        )
                        val arguments = Bundle().apply {
                            putCharSequence(
                                AccessibilityNodeInfo
                                    .ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE,
                                displayName,
                            )
                        }
                        assertTrue(
                            "ColorOS picker search field rejected exact filename ACTION_SET_TEXT",
                            searchField.performAction(
                                AccessibilityNodeInfo.ACTION_SET_TEXT,
                                arguments,
                            ),
                        )
                        awaitExactColorOsSearchText(
                            uiAutomation = uiAutomation,
                            displayName = displayName,
                        )
                        awaitColorOsSearchResultPage(uiAutomation, displayName)
                        return
                    }
                }
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "ColorOS picker did not expose one enabled/focusable exact search field; " +
                "last=$lastSummary",
        )
    }

    private fun awaitColorOsSearchResultPage(
        uiAutomation: UiAutomation,
        displayName: String,
    ) {
        val deadline = SystemClock.elapsedRealtime() + DOCUMENT_UI_TIMEOUT_MS
        var selectionRequested = false
        var recentSearchSubmitted = false
        var lastSummary = "none"
        while (SystemClock.elapsedRealtime() < deadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null) {
                lastSummary = describeRoot(root)
                assertEquals(
                    "ColorOS picker search tabs must remain inside the audited package",
                    COLOROS_SYSTEM_PICKER_PACKAGE,
                    root.packageName?.toString(),
                )
                val allFilesTabs = allNodes(root).filter { node ->
                    node.contentDescription?.toString() ==
                        COLOROS_SEARCH_ALL_FILES_TAB_CONTENT_DESCRIPTION
                }
                val archiveTabs = allNodes(root).filter { node ->
                    node.contentDescription?.toString() ==
                        COLOROS_SEARCH_ARCHIVE_TAB_CONTENT_DESCRIPTION
                }
                if (allFilesTabs.size > 1 || archiveTabs.size > 1) {
                    throw AssertionError(
                        "ColorOS picker exposed ambiguous exact search tabs: " +
                            "all=${allFilesTabs.size} archive=${archiveTabs.size}",
                    )
                }
                val allFilesTab = allFilesTabs.singleOrNull()
                val archiveTab = archiveTabs.singleOrNull()
                if (allFilesTab == null || archiveTab == null) {
                    if (archiveTab?.isSelected != true && hasUniqueColorOsSearchResult(root, displayName)) return
                    if (!recentSearchSubmitted && allFilesTab == null && archiveTab == null) {
                        recentSearchSubmitted = submitExactColorOsRecentSearch(uiAutomation, root, displayName)
                    }
                } else {
                    if (allFilesTab.isSelected) {
                        assertTrue(
                            "selected ColorOS 全部 search tab must remain enabled",
                            allFilesTab.isEnabled,
                        )
                        assertFalse(
                            "ColorOS 压缩包 search tab remained selected after selecting 全部",
                            archiveTab.isSelected,
                        )
                        return
                    }
                    if (!selectionRequested) {
                        assertTrue(
                            "unselected ColorOS 全部 search tab is not enabled",
                            allFilesTab.isEnabled,
                        )
                        assertTrue(
                            "unselected ColorOS 全部 search tab is not clickable",
                            allFilesTab.isClickable,
                        )
                        assertTrue(
                            "ColorOS 全部 search tab rejected ACTION_CLICK",
                            allFilesTab.performAction(AccessibilityNodeInfo.ACTION_CLICK),
                        )
                        selectionRequested = true
                    }
                }
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "ColorOS picker did not expose the all-files category or a unique exact search result; " +
                "requested=$selectionRequested recentSearchSubmitted=$recentSearchSubmitted " +
                "last=$lastSummary",
        )
    }


    private fun submitExactColorOsRecentSearch(
        uiAutomation: UiAutomation,
        root: AccessibilityNodeInfo,
        displayName: String,
    ): Boolean {
        if (root.packageName?.toString() != COLOROS_SYSTEM_PICKER_PACKAGE) return false
        val nodes = allNodes(root)
        val recentList = "$COLOROS_SYSTEM_PICKER_PACKAGE:id/pick_recent_recycle_view"
        val emptyView = "$COLOROS_SYSTEM_PICKER_PACKAGE:id/empty_view_layout"
        if (nodes.none { it.viewIdResourceName == recentList && it.isVisibleToUser } ||
            nodes.none { it.viewIdResourceName == emptyView && it.isVisibleToUser }) return false
        val field = nodes.singleOrNull { it.viewIdResourceName == COLOROS_SEARCH_FIELD_RESOURCE_ID } ?: return false
        if (field.className?.toString() != COLOROS_SEARCH_FIELD_CLASS_NAME ||
            field.text?.toString() != displayName || !field.isEditable ||
            !field.isVisibleToUser || !field.isEnabled) return false
        if (!field.isFocused) {
            field.performAction(AccessibilityNodeInfo.ACTION_FOCUS)
            return false
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            val submit = AccessibilityNodeInfo.AccessibilityAction.ACTION_IME_ENTER.id
            if (field.actionList.any { it.id == submit }) {
                assertTrue("ColorOS rejected the exact recent search editor action", field.performAction(submit))
                return true
            }
        }
        val down = KeyEvent(KeyEvent.ACTION_DOWN, KeyEvent.KEYCODE_ENTER)
        assertTrue("ColorOS rejected the exact recent search key down", uiAutomation.injectInputEvent(down, true))
        val up = KeyEvent.changeAction(down, KeyEvent.ACTION_UP)
        assertTrue("ColorOS rejected the exact recent search key up", uiAutomation.injectInputEvent(up, true))
        return true
    }

    private fun awaitExactColorOsSearchText(
        uiAutomation: UiAutomation,
        displayName: String,
    ) {
        val deadline = SystemClock.elapsedRealtime() + DOCUMENT_UI_TIMEOUT_MS
        var lastText = ""
        while (SystemClock.elapsedRealtime() < deadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null) {
                val fields = allNodes(root).filter { node ->
                    node.viewIdResourceName == COLOROS_SEARCH_FIELD_RESOURCE_ID
                }
                if (fields.size > 1) {
                    throw AssertionError(
                        "ColorOS picker exposed multiple search fields while verifying exact text",
                    )
                }
                fields.singleOrNull()?.let { field ->
                    lastText = field.text?.toString().orEmpty()
                    if (lastText == displayName) {
                        return
                    }
                }
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "ColorOS picker did not retain the exact private YAML search text; " +
                "expected=$displayName last=$lastText",
        )
    }

    private fun enterExactDocumentsUiPickerSearch(
        uiAutomation: UiAutomation,
        systemPickerPackage: String,
        displayName: String,
    ) {
        require(systemPickerPackage in DOCUMENTS_UI_PACKAGES) {
            "generic picker search requires an audited AOSP/Google DocumentsUI package"
        }
        val searchButtonID = "$systemPickerPackage:id/$DOCUMENTS_UI_SEARCH_BUTTON_RESOURCE_NAME"
        val searchFieldID = "$systemPickerPackage:id/$DOCUMENTS_UI_SEARCH_FIELD_RESOURCE_NAME"
        val buttonDeadline = SystemClock.elapsedRealtime() + DOCUMENT_UI_TIMEOUT_MS
        var lastSummary = "none"
        while (SystemClock.elapsedRealtime() < buttonDeadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null) {
                lastSummary = describeRoot(root)
                assertEquals(
                    "DocumentsUI search must remain inside the audited package",
                    systemPickerPackage,
                    root.packageName?.toString(),
                )
                val buttons = allNodes(root).filter { node ->
                    node.viewIdResourceName == searchButtonID
                }
                if (buttons.size > 1) {
                    throw AssertionError("DocumentsUI exposed multiple exact search buttons")
                }
                buttons.singleOrNull()?.let { button ->
                    assertTrue(
                        "DocumentsUI exact search button is not enabled and clickable",
                        button.isEnabled && button.isClickable,
                    )
                    assertTrue(
                        "DocumentsUI exact search button label drifted",
                        button.contentDescription?.toString() in DOCUMENTS_UI_SEARCH_LABELS,
                    )
                    assertTrue(
                        "DocumentsUI exact search button rejected ACTION_CLICK",
                        button.performAction(AccessibilityNodeInfo.ACTION_CLICK),
                    )
                    return enterExactDocumentsUiSearchText(
                        uiAutomation = uiAutomation,
                        systemPickerPackage = systemPickerPackage,
                        searchFieldID = searchFieldID,
                        displayName = displayName,
                    )
                }
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "DocumentsUI did not expose one exact search button; last=$lastSummary",
        )
    }

    private fun openExactDocumentsUiDownloadsRoot(
        uiAutomation: UiAutomation,
        systemPickerPackage: String,
    ) {
        require(systemPickerPackage in DOCUMENTS_UI_PACKAGES) {
            "Downloads-root navigation requires an audited AOSP/Google DocumentsUI package"
        }
        val drawerDeadline = SystemClock.elapsedRealtime() + DOCUMENT_UI_TIMEOUT_MS
        var lastSummary = "none"
        var drawerOpened = false
        while (!drawerOpened && SystemClock.elapsedRealtime() < drawerDeadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null) {
                lastSummary = describeRoot(root)
                assertEquals(systemPickerPackage, root.packageName?.toString())
                val buttons = allNodes(root).filter { node ->
                    node.className?.toString() == "android.widget.ImageButton" &&
                        node.contentDescription?.toString() in DOCUMENTS_UI_ROOTS_BUTTON_LABELS
                }
                if (buttons.size > 1) {
                    throw AssertionError("DocumentsUI exposed multiple exact roots buttons")
                }
                buttons.singleOrNull()?.let { button ->
                    assertTrue(
                        "DocumentsUI roots button is not enabled and clickable",
                        button.isEnabled && button.isClickable,
                    )
                    drawerOpened = button.performAction(AccessibilityNodeInfo.ACTION_CLICK)
                    assertTrue("DocumentsUI roots button rejected ACTION_CLICK", drawerOpened)
                }
            }
            if (!drawerOpened) SystemClock.sleep(POLL_INTERVAL_MS)
        }
        assertTrue(
            "DocumentsUI did not expose one exact roots button; last=$lastSummary",
            drawerOpened,
        )

        val downloadsDeadline = SystemClock.elapsedRealtime() + DOCUMENT_UI_TIMEOUT_MS
        lastSummary = "none"
        while (SystemClock.elapsedRealtime() < downloadsDeadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null) {
                lastSummary = describeRoot(root)
                assertEquals(systemPickerPackage, root.packageName?.toString())
                val nodes = allNodes(root)
                val rootsLists = nodes.filter { node ->
                    node.viewIdResourceName ==
                        "$systemPickerPackage:id/$DOCUMENTS_UI_ROOTS_LIST_RESOURCE_NAME"
                }
                if (rootsLists.size > 1) {
                    throw AssertionError("DocumentsUI exposed multiple exact roots lists")
                }
                if (rootsLists.size == 1) {
                    val downloadsRows = nodes
                        .filter { node ->
                            node.viewIdResourceName == "android:id/title" &&
                                node.text?.toString() in DOCUMENTS_UI_DOWNLOADS_LABELS
                        }
                        .mapNotNull(::clickableSelfOrAncestor)
                        .distinct()
                    if (downloadsRows.size > 1) {
                        throw AssertionError("DocumentsUI exposed multiple Downloads roots")
                    }
                    downloadsRows.singleOrNull()?.let { row ->
                        assertTrue(
                            "DocumentsUI exact Downloads root rejected ACTION_CLICK",
                            row.performAction(AccessibilityNodeInfo.ACTION_CLICK),
                        )
                        awaitExactDocumentsUiDownloadsRoot(
                            uiAutomation = uiAutomation,
                            systemPickerPackage = systemPickerPackage,
                        )
                        return
                    }
                }
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "DocumentsUI did not expose one exact Downloads root; last=$lastSummary",
        )
    }

    private fun awaitExactDocumentsUiDownloadsRoot(
        uiAutomation: UiAutomation,
        systemPickerPackage: String,
    ) {
        val deadline = SystemClock.elapsedRealtime() + DOCUMENT_UI_TIMEOUT_MS
        var lastSummary = "none"
        while (SystemClock.elapsedRealtime() < deadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null) {
                lastSummary = describeRoot(root)
                val nodes = allNodes(root)
                val rootsListVisible = nodes.any { node ->
                    node.viewIdResourceName ==
                        "$systemPickerPackage:id/$DOCUMENTS_UI_ROOTS_LIST_RESOURCE_NAME"
                }
                val downloadsHeadingCount = nodes.count { node ->
                    node.text?.toString() in DOCUMENTS_UI_DOWNLOADS_LABELS &&
                        node.viewIdResourceName.isNullOrBlank() &&
                        node.className?.toString() == "android.widget.TextView" &&
                        !node.isClickable
                }
                if (!rootsListVisible && downloadsHeadingCount == 1) return
                if (downloadsHeadingCount > 1) {
                    throw AssertionError("DocumentsUI Downloads heading became ambiguous")
                }
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "DocumentsUI did not settle on the exact Downloads root; last=$lastSummary",
        )
    }

    private fun enterExactDocumentsUiSearchText(
        uiAutomation: UiAutomation,
        systemPickerPackage: String,
        searchFieldID: String,
        displayName: String,
    ) {
        val deadline = SystemClock.elapsedRealtime() + DOCUMENT_UI_TIMEOUT_MS
        var lastSummary = "none"
        while (SystemClock.elapsedRealtime() < deadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null) {
                lastSummary = describeRoot(root)
                assertEquals(
                    "DocumentsUI search field must remain inside the audited package",
                    systemPickerPackage,
                    root.packageName?.toString(),
                )
                val fields = allNodes(root).filter { node ->
                    node.viewIdResourceName == searchFieldID
                }
                if (fields.size > 1) {
                    throw AssertionError("DocumentsUI exposed multiple exact search fields")
                }
                fields.singleOrNull()?.let { field ->
                    assertEquals(
                        "DocumentsUI search field class drifted",
                        "android.widget.EditText",
                        field.className?.toString(),
                    )
                    assertTrue(
                        "DocumentsUI search field is not editable, enabled, and focusable",
                        field.isEditable && field.isEnabled && field.isFocusable,
                    )
                    assertTrue(
                        "DocumentsUI search field does not expose ACTION_SET_TEXT",
                        field.actionList.any { action ->
                            action.id == AccessibilityNodeInfo.ACTION_SET_TEXT
                        },
                    )
                    val arguments = Bundle().apply {
                        putCharSequence(
                            AccessibilityNodeInfo.ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE,
                            displayName,
                        )
                    }
                    assertTrue(
                        "DocumentsUI search field rejected exact filename ACTION_SET_TEXT",
                        field.performAction(AccessibilityNodeInfo.ACTION_SET_TEXT, arguments),
                    )
                    var retainedText = awaitDocumentsUiSearchText(
                        uiAutomation = uiAutomation,
                        searchFieldID = searchFieldID,
                        displayName = displayName,
                        timeoutMs = DOCUMENTS_UI_ACCESSIBILITY_SET_TEXT_TIMEOUT_MS,
                    )
                    if (retainedText != displayName) {
                        require(DOCUMENTS_UI_SAFE_SEARCH_TEXT.matches(displayName)) {
                            "DocumentsUI key fallback rejected an unsafe generated filename"
                        }
                        assertTrue(
                            "DocumentsUI exact search field rejected ACTION_FOCUS",
                            field.isFocused ||
                                field.performAction(AccessibilityNodeInfo.ACTION_FOCUS),
                        )
                        val inputOutput = executeUiAutomationShellCommand(
                            uiAutomation = uiAutomation,
                            command = "input text $displayName",
                        )
                        assertFalse(
                            "DocumentsUI exact shell text injection failed: $inputOutput",
                            inputOutput.contains("Error:"),
                        )
                        retainedText = awaitDocumentsUiSearchText(
                            uiAutomation = uiAutomation,
                            searchFieldID = searchFieldID,
                            displayName = displayName,
                            timeoutMs = DOCUMENT_UI_TIMEOUT_MS,
                        )
                        assertEquals(
                            "DocumentsUI did not retain the exact key-injected filename search",
                            displayName,
                            retainedText,
                        )
                    }
                    return
                }
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "DocumentsUI did not expose one exact search field; last=$lastSummary",
        )
    }

    private fun awaitDocumentsUiSearchText(
        uiAutomation: UiAutomation,
        searchFieldID: String,
        displayName: String,
        timeoutMs: Long,
    ): String {
        val deadline = SystemClock.elapsedRealtime() + timeoutMs
        var lastText = ""
        while (SystemClock.elapsedRealtime() < deadline) {
            val root = uiAutomation.rootInActiveWindow
            val fields = root?.let(::allNodes).orEmpty().filter { node ->
                node.viewIdResourceName == searchFieldID
            }
            if (fields.size > 1) {
                throw AssertionError("DocumentsUI search text became ambiguous")
            }
            val field = fields.singleOrNull()
            if (field != null) {
                lastText = field.text?.toString().orEmpty()
                if (lastText == displayName) return lastText
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        return lastText
    }

    private fun saveSystemPickerExport(
        uiAutomation: UiAutomation,
        productionFileName: String,
    ): ExportDocumentSelection {
        assertTrue(
            "production diagnostics export manifest filename is not canonical",
            DIAGNOSTICS_EXPORT_FILE_NAME.matches(productionFileName),
        )
        val auditedPicker = awaitAuditedSystemPickerRoot(
            uiAutomation,
            "ACTION_CREATE_DOCUMENT",
        )
        val systemPickerPackage = auditedPicker.packageName
        val locationClickCount =
            if (systemPickerPackage == COLOROS_SYSTEM_PICKER_PACKAGE) {
                openExactColorOsExportDestination(
                    uiAutomation = uiAutomation,
                    auditedPicker = auditedPicker,
                    productionFileName = productionFileName,
                )
            } else {
                0
            }
        val visibleFileName = if (systemPickerPackage == COLOROS_SYSTEM_PICKER_PACKAGE) {
            productionFileName.removeSuffix(DIAGNOSTICS_EXPORT_FILE_NAME_SUFFIX)
        } else {
            productionFileName
        }
        val deadline = SystemClock.elapsedRealtime() + DOCUMENT_UI_TIMEOUT_MS
        var visibleTitle = ""
        var lastSummary = describeRoot(auditedPicker.root)
        while (SystemClock.elapsedRealtime() < deadline) {
            val current = uiAutomation.rootInActiveWindow
            if (current != null) {
                lastSummary = describeRoot(current)
                val currentPackage = current.packageName?.toString().orEmpty()
                if (currentPackage != systemPickerPackage) {
                    throw AssertionError(
                        "audited ACTION_CREATE_DOCUMENT picker changed packages before Save: " +
                            "expected=$systemPickerPackage actual=$currentPackage",
                    )
                }
                val titleCandidates = allNodes(current).filter { node ->
                    (
                        node.isEditable ||
                            node.className?.toString() == "android.widget.EditText"
                        ) &&
                        node.text?.toString() == visibleFileName &&
                        (
                            systemPickerPackage != COLOROS_SYSTEM_PICKER_PACKAGE ||
                                node.viewIdResourceName ==
                                COLOROS_EXPORT_FILE_NAME_RESOURCE_ID
                            )
                }
                if (titleCandidates.size > 1) {
                    throw AssertionError(
                        "audited system document picker exposed ambiguous production export " +
                            "title fields: ${titleCandidates.map { it.viewIdResourceName }}",
                    )
                }
                visibleTitle = titleCandidates.singleOrNull()
                    ?.text
                    ?.toString()
                    .orEmpty()
                if (visibleTitle == visibleFileName) {
                    val saveCandidates = allNodes(current).filter { node ->
                        isExactSystemPickerSaveAction(
                            node = node,
                            systemPickerPackage = systemPickerPackage,
                        )
                    }
                    if (saveCandidates.size > 1) {
                        throw AssertionError(
                            "audited system document picker exposed ambiguous Save actions: " +
                                saveCandidates.map {
                                    Triple(
                                        it.viewIdResourceName,
                                        it.text,
                                        it.contentDescription,
                                    )
                                },
                        )
                    }
                    val save = saveCandidates.singleOrNull()
                    if (
                        save != null &&
                        save.performAction(AccessibilityNodeInfo.ACTION_CLICK)
                    ) {
                        return ExportDocumentSelection(
                            systemPickerPackage = systemPickerPackage,
                            fileName = productionFileName,
                            visibleFileName = visibleFileName,
                            systemPickerFlow =
                                if (
                                    systemPickerPackage ==
                                    COLOROS_SYSTEM_PICKER_PACKAGE
                                ) {
                                    SYSTEM_PICKER_FLOW_LOCATION_THEN_FILENAME
                                } else {
                                    SYSTEM_PICKER_FLOW_DIRECT_FILENAME
                                },
                            locationClickCount = locationClickCount,
                            hiddenExtensionPolicy =
                                if (
                                    systemPickerPackage ==
                                    COLOROS_SYSTEM_PICKER_PACKAGE
                                ) {
                                    DIAGNOSTICS_EXPORT_FILE_NAME_SUFFIX
                                } else {
                                    HIDDEN_EXTENSION_POLICY_NONE
                                },
                            saveClickCount = 1,
                        )
                    }
                }
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "audited system document picker did not expose one enabled Save action with the " +
                "exact production diagnostics title; " +
                "productionFileName=$productionFileName visibleTitle=$visibleTitle " +
                "last=$lastSummary",
        )
    }

    private fun openExactColorOsExportDestination(
        uiAutomation: UiAutomation,
        auditedPicker: AuditedSystemPickerRoot,
        productionFileName: String,
    ): Int {
        assertEquals(
            "ColorOS export destination stage used the wrong audited package",
            COLOROS_SYSTEM_PICKER_PACKAGE,
            auditedPicker.packageName,
        )
        assertEquals(
            "ColorOS export destination stage used an unaudited Activity",
            COLOROS_SYSTEM_PICKER_ACTIVITY,
            auditedPicker.activityName,
        )
        val expectedVisibleFileName =
            productionFileName.removeSuffix(DIAGNOSTICS_EXPORT_FILE_NAME_SUFFIX)
        val deadline = SystemClock.elapsedRealtime() + DOCUMENT_UI_TIMEOUT_MS
        var lastSummary = describeRoot(auditedPicker.root)
        var lastState = "waiting for the exact ColorOS save-location stage"
        var destinationClickAttempted = false
        while (SystemClock.elapsedRealtime() < deadline) {
            val current = uiAutomation.rootInActiveWindow
            if (current != null) {
                lastSummary = describeRoot(current)
                val currentPackage = current.packageName?.toString().orEmpty()
                if (currentPackage != COLOROS_SYSTEM_PICKER_PACKAGE) {
                    throw AssertionError(
                        "ColorOS ACTION_CREATE_DOCUMENT changed packages before destination " +
                            "selection: actual=$currentPackage",
                    )
                }
                val nodes = allNodes(current)
                val firstPanels = nodes.filter { node ->
                    node.viewIdResourceName == COLOROS_SAVE_LOCATION_PANEL_RESOURCE_ID
                }
                val locationHeadings = nodes.filter { node ->
                    node.text?.toString() == COLOROS_SAVE_LOCATION_TITLE &&
                        !node.isClickable
                }
                val cancelActions = nodes.filter { node ->
                    node.viewIdResourceName == COLOROS_SAVE_LOCATION_CANCEL_RESOURCE_ID &&
                        node.text?.toString() == COLOROS_CANCEL_LABEL &&
                        node.isEnabled &&
                        node.isClickable
                }
                val destinations = nodes.filter(::isExactColorOsAllFilesSaveDestination)
                val fileNameFields = nodes.filter { node ->
                    node.viewIdResourceName == COLOROS_EXPORT_FILE_NAME_RESOURCE_ID &&
                        node.className?.toString() == "android.widget.EditText" &&
                        node.isEditable &&
                        node.isEnabled
                }
                val saveActions = nodes.filter { node ->
                    node.viewIdResourceName == COLOROS_EXPORT_SAVE_RESOURCE_ID
                }
                for ((label, matches) in listOf(
                    "first panel" to firstPanels,
                    "save-location heading" to locationHeadings,
                    "Cancel action" to cancelActions,
                    "All Files destination" to destinations,
                    "final filename field" to fileNameFields,
                    "final Save action" to saveActions,
                )) {
                    if (matches.size > 1) {
                        throw AssertionError(
                            "ColorOS ACTION_CREATE_DOCUMENT exposed ambiguous $label nodes",
                        )
                    }
                }
                val finalTitleField = fileNameFields.singleOrNull()
                val finalSave = saveActions.singleOrNull()
                val finalStageStable =
                    firstPanels.size == 1 &&
                        locationHeadings.isEmpty() &&
                        cancelActions.isEmpty() &&
                        destinations.isEmpty() &&
                        finalTitleField != null &&
                        finalTitleField.text?.toString() == expectedVisibleFileName &&
                        finalSave != null &&
                        isExactSystemPickerSaveAction(
                            node = finalSave,
                            systemPickerPackage = COLOROS_SYSTEM_PICKER_PACKAGE,
                        )
                if (finalStageStable) {
                    if (destinationClickAttempted) return 1
                    lastState =
                        "final editor appeared without the audited save-location transition"
                    SystemClock.sleep(POLL_INTERVAL_MS)
                    continue
                }

                val initialStageStable =
                    firstPanels.size == 1 &&
                        locationHeadings.size == 1 &&
                        cancelActions.size == 1 &&
                        destinations.size == 1 &&
                        fileNameFields.isEmpty() &&
                        saveActions.isEmpty()
                if (initialStageStable) {
                    if (destinationClickAttempted) {
                        lastState =
                            "exact initial stage remained after its single destination click"
                    } else {
                        destinationClickAttempted = true
                        val accepted = destinations.single().performAction(
                            AccessibilityNodeInfo.ACTION_CLICK,
                        )
                        lastState = "exact All Files destination click accepted=$accepted"
                        if (!accepted) {
                            throw AssertionError(
                                "ColorOS exact All Files destination rejected its single click",
                            )
                        }
                    }
                } else if (
                    (
                        firstPanels.isNotEmpty() ||
                            locationHeadings.isNotEmpty() ||
                            cancelActions.isNotEmpty() ||
                            destinations.isNotEmpty()
                        ) &&
                    (fileNameFields.isNotEmpty() || saveActions.isNotEmpty())
                ) {
                    lastState =
                        "mixed save-location and final editor frame; refusing to operate"
                } else if (fileNameFields.isNotEmpty() || saveActions.isNotEmpty()) {
                    lastState =
                        "final editor is incomplete or its manifest-derived title is inexact"
                } else {
                    lastState = "save-location stage is incomplete"
                }
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "ColorOS ACTION_CREATE_DOCUMENT did not expose one exact All Files destination; " +
                "lastState=$lastState last=$lastSummary",
        )
    }

    private fun isExactColorOsAllFilesSaveDestination(
        node: AccessibilityNodeInfo,
    ): Boolean =
        node.packageName?.toString() == COLOROS_SYSTEM_PICKER_PACKAGE &&
            node.viewIdResourceName == COLOROS_SAVE_LOCATION_ENTRY_RESOURCE_ID &&
            node.isEnabled &&
            node.isClickable &&
            node.contentDescription?.toString() == COLOROS_ALL_FILES_LABEL &&
            allNodes(node).count { descendant ->
                descendant.viewIdResourceName ==
                    COLOROS_SAVE_LOCATION_ENTRY_TITLE_RESOURCE_ID &&
                    descendant.text?.toString() == COLOROS_ALL_FILES_LABEL
            } == 1

    private fun isExactSystemPickerSaveAction(
        node: AccessibilityNodeInfo,
        systemPickerPackage: String,
    ): Boolean {
        if (!node.isEnabled || !node.isClickable) return false
        if (systemPickerPackage == COLOROS_SYSTEM_PICKER_PACKAGE) {
            return node.packageName?.toString() == COLOROS_SYSTEM_PICKER_PACKAGE &&
                node.viewIdResourceName == COLOROS_EXPORT_SAVE_RESOURCE_ID &&
                node.text?.toString() == COLOROS_SAVE_LABEL
        }
        return systemPickerActionResourceID(node) ||
            node.text?.toString() in DOCUMENT_SAVE_LABELS ||
            node.contentDescription?.toString() in DOCUMENT_SAVE_LABELS
    }

    private fun awaitAuditedSystemPickerRoot(
        uiAutomation: UiAutomation,
        operation: String,
    ): AuditedSystemPickerRoot {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext
        val pickerIntent = when (operation) {
            "ACTION_OPEN_DOCUMENT" -> AndroidProfileFilePickerIntentCodec.create()
            "ACTION_CREATE_DOCUMENT" -> AndroidDiagnosticsExportIntentCodec.create(
                fileName = "netpilot-diagnostics-audit.txt",
                manifestMediaType =
                    AndroidActivityDiagnosticsExportManifest.MEDIA_TYPE_UTF8_TEXT,
            )
            else -> throw AssertionError("unsupported system picker audit operation $operation")
        }
        val resolved = context.packageManager.resolveActivity(
            pickerIntent,
            PackageManager.MATCH_DEFAULT_ONLY,
        ) ?: throw AssertionError("$operation has no default system picker resolution")
        val resolvedPackage = resolved.activityInfo?.packageName.orEmpty()
        val resolvedActivity = canonicalActivityName(
            packageName = resolvedPackage,
            activityName = resolved.activityInfo?.name.orEmpty(),
        )
        requireAuditedDefaultSystemPickerResolver(
            operation = operation,
            packageName = resolvedPackage,
            activityName = resolvedActivity,
        )

        val deadline = SystemClock.elapsedRealtime() + DOCUMENT_UI_TIMEOUT_MS
        var last = "none"
        while (SystemClock.elapsedRealtime() < deadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null) {
                last = describeRoot(root)
                val packageName = root.packageName?.toString().orEmpty()
                if (packageName.isNotBlank() && packageName != TARGET_PACKAGE) {
                    if (packageName != resolvedPackage) {
                        throw AssertionError(
                            "$operation accessibility root package $packageName differs from " +
                                "the audited default resolver $resolvedPackage/$resolvedActivity",
                        )
                    }
                    requireAuditedAccessibilitySystemPicker(
                        operation = operation,
                        packageName = packageName,
                        operationIntent = pickerIntent,
                        packageManager = instrumentation.targetContext.packageManager,
                    )
                    return AuditedSystemPickerRoot(
                        root = root,
                        packageName = packageName,
                        activityName = resolvedActivity,
                    )
                }
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "$operation did not open an audited fail-closed system document picker; last=$last",
        )
    }

    private fun requireAuditedDefaultSystemPickerResolver(
        operation: String,
        packageName: String,
        activityName: String,
    ) {
        if (packageName !in SUPPORTED_SYSTEM_PICKER_PACKAGES) {
            throw AssertionError(
                "$operation resolved to unsupported default picker package $packageName",
            )
        }
        val allowedActivities = SUPPORTED_SYSTEM_PICKER_ACTIVITIES[packageName]
            ?: throw AssertionError(
                "$operation resolved to unsupported default picker " +
                    "$packageName/$activityName",
            )
        assertTrue(
            "$operation resolved to an unaudited default picker Activity " +
                "$packageName/$activityName",
            activityName in allowedActivities,
        )
    }

    private fun requireAuditedAccessibilitySystemPicker(
        operation: String,
        packageName: String,
        operationIntent: Intent,
        packageManager: PackageManager,
    ) {
        if (packageName !in SUPPORTED_SYSTEM_PICKER_PACKAGES) {
            throw AssertionError(
                "$operation accessibility root used unsupported picker package $packageName",
            )
        }
        val allowedActivities = SUPPORTED_SYSTEM_PICKER_ACTIVITIES[packageName]
            ?: throw AssertionError(
                "$operation accessibility root used unsupported picker package $packageName",
            )

        // The accessibility root exposes only its package, not the exact Activity. Prove that the
        // root package can handle this exact OPEN/CREATE operation through an enabled, exported
        // Activity instead of assuming that a named component is usable because it is installed.
        val operationHandlers = packageManager.queryIntentActivities(
            Intent(operationIntent).setPackage(packageName),
            PackageManager.MATCH_DEFAULT_ONLY,
        )
        val handlerComponents = operationHandlers.map { resolveInfo ->
            val activityInfo = resolveInfo.activityInfo
                ?: throw AssertionError(
                    "$operation accessibility root package $packageName returned a picker " +
                        "handler without ActivityInfo",
                )
            val activityName = canonicalActivityName(
                packageName = activityInfo.packageName,
                activityName = activityInfo.name,
            )
            PickerHandlerComponent(
                packageName = activityInfo.packageName,
                activityName = activityName,
                enabled = activityInfo.enabled,
                applicationEnabled = activityInfo.applicationInfo.enabled,
                exported = activityInfo.exported,
            )
        }.distinct()
        assertTrue(
            "$operation accessibility root package $packageName has no enabled default Activity " +
                "handler for the exact picker operation",
            handlerComponents.isNotEmpty(),
        )
        val rejectedHandlers = handlerComponents.filter { handler ->
            handler.packageName != packageName ||
                handler.activityName !in allowedActivities ||
                !handler.enabled ||
                !handler.applicationEnabled ||
                !handler.exported
        }
        assertTrue(
            "$operation accessibility root package $packageName exposed unaudited or unusable " +
                "operation handlers $rejectedHandlers",
            rejectedHandlers.isEmpty(),
        )
    }

    private fun canonicalActivityName(
        packageName: String,
        activityName: String,
    ): String = when {
        activityName.startsWith(".") -> "$packageName$activityName"
        "." !in activityName -> "$packageName.$activityName"
        else -> activityName
    }

    private fun awaitSystemPickerReturnToNetPilot(
        uiAutomation: UiAutomation,
        systemPickerPackage: String,
        selectedDisplayName: String,
    ) {
        val deadline = SystemClock.elapsedRealtime() + EXTERNAL_ACTIVITY_TIMEOUT_MS
        var last = "none"
        var confirmClicked = false
        while (SystemClock.elapsedRealtime() < deadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null) {
                last = describeRoot(root)
                when (root.packageName?.toString()) {
                    TARGET_PACKAGE -> return
                    systemPickerPackage -> {
                        if (systemPickerPackage != COLOROS_SYSTEM_PICKER_PACKAGE) {
                            SystemClock.sleep(POLL_INTERVAL_MS)
                            continue
                        }
                        val selectedNameVisible = allNodes(root).any { node ->
                            isExactColorOsResultTitle(node, selectedDisplayName)
                        }
                        if (!selectedNameVisible) {
                            SystemClock.sleep(POLL_INTERVAL_MS)
                            continue
                        }
                        val confirmations = allNodes(root).filter { node ->
                            node.isEnabled &&
                                node.isClickable &&
                                (
                                    node.text?.toString() in DOCUMENT_OPEN_LABELS ||
                                        node.contentDescription?.toString() in DOCUMENT_OPEN_LABELS
                                    )
                        }
                        if (confirmations.size > 1) {
                            throw AssertionError(
                                "audited system document picker exposed ambiguous file-open " +
                                    "confirmations: ${confirmations.map { it.text }}",
                            )
                        }
                        if (
                            !confirmClicked &&
                            confirmations.singleOrNull()?.performAction(
                                AccessibilityNodeInfo.ACTION_CLICK,
                            ) == true
                        ) {
                            confirmClicked = true
                        }
                    }
                }
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "audited system document picker did not return to NetPilot import preview; last=$last",
        )
    }

    private fun systemPickerActionResourceID(node: AccessibilityNodeInfo): Boolean {
        val resourceName = node.viewIdResourceName.orEmpty().lowercase(Locale.ROOT)
        return DOCUMENT_SAVE_RESOURCE_SUFFIXES.any(resourceName::endsWith)
    }

    private fun clickFlutterIdentifier(
        uiAutomation: UiAutomation,
        semanticsID: String,
        controlLabel: String,
        requiredRootPackage: String? = null,
    ) {
        val deadline = SystemClock.elapsedRealtime() + FLUTTER_CONTROL_TIMEOUT_MS
        var lastRoot = "none"
        var lastNode = "identifier=missing"
        var scrollForwardAttempts = 0
        while (SystemClock.elapsedRealtime() < deadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null) {
                lastRoot = describeRoot(root)
                requireExpectedRootPackage(
                    root = root,
                    expectedPackage = requiredRootPackage,
                    description = "Flutter $controlLabel",
                )
                val identified = findNodesByViewID(root, semanticsID)
                if (identified.size > 1) {
                    throw AssertionError(
                        "Flutter $controlLabel identifier is ambiguous: " +
                            "id=$semanticsID matches=${identified.size}",
                    )
                }
                val container = identified.singleOrNull()
                if (container != null) {
                    container.performAction(
                        AccessibilityNodeInfo.AccessibilityAction.ACTION_SHOW_ON_SCREEN.id,
                    )
                    if (semanticsID == PROFILE_ARTIFACT_PREVIEW_ID) {
                        SystemClock.sleep(UI_TOUCH_SETTLE_MS)
                        if (!container.refresh() || !container.isVisibleToUser) continue
                    }
                    val actions = clickableSelfOrDescendants(container)
                    lastNode =
                        "enabled=${container.isEnabled} clickable=${container.isClickable} " +
                            "clickableRootOrDescendants=" +
                            actions.size
                    val action = uniqueClickableActionOrNull(
                        actions = actions,
                        description = "Flutter $controlLabel identifier $semanticsID",
                    )
                    if (action != null && semanticsID == PROFILE_ARTIFACT_PREVIEW_ID) {
                        if (tapExactAccessibilityNode(uiAutomation, root, action, controlLabel)) {
                            return
                        }
                    } else if (action != null &&
                        action.performAction(AccessibilityNodeInfo.ACTION_CLICK)
                    ) {
                        return
                    }
                    SystemClock.sleep(POLL_INTERVAL_MS)
                    continue
                }
                val direction = if (scrollForwardAttempts < MAX_SCROLL_ATTEMPTS) {
                    scrollForwardAttempts += 1
                    AccessibilityNodeInfo.ACTION_SCROLL_FORWARD
                } else {
                    AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD
                }
                scrollOne(root, direction)
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "Flutter $controlLabel was not accessibility-clickable; " +
                "id=$semanticsID lastRoot=$lastRoot lastNode=$lastNode",
        )
    }

    private fun awaitFlutterWindowControl(
        uiAutomation: UiAutomation,
        expectedPackage: String,
        semanticsID: String,
        expectedLabels: Set<String>,
        foregroundViewID: String,
        description: String,
    ): String {
        val deadline = SystemClock.elapsedRealtime() + FLUTTER_CONTROL_TIMEOUT_MS
        var lastWindows = "none"
        var lastControl = "identifier=missing"
        while (SystemClock.elapsedRealtime() < deadline) {
            val activeRoot = uiAutomation.rootInActiveWindow
            if (activeRoot?.packageName?.toString() == expectedPackage) {
                throw AssertionError(
                    "$description must remain behind the foreground Android VPN consent dialog",
                )
            }
            val foregroundButtons = activeRoot?.let { root ->
                findNodesByViewID(root, foregroundViewID).filter { node ->
                    node.isEnabled && node.isClickable
                }
            }.orEmpty()
            if (foregroundButtons.size > 1) {
                throw AssertionError(
                    "$description found ambiguous foreground VPN consent buttons: " +
                        "id=$foregroundViewID count=${foregroundButtons.size}",
                )
            }
            if (foregroundButtons.size != 1) {
                SystemClock.sleep(POLL_INTERVAL_MS)
                continue
            }
            val roots = packageWindowRoots(uiAutomation, expectedPackage)
            lastWindows = describeInteractiveWindows(uiAutomation)
            val matches = roots.flatMap { root ->
                findNodesByViewID(root, semanticsID)
            }
            if (matches.size > 1) {
                throw AssertionError(
                    "$description identifier is ambiguous across interactive windows: " +
                        "id=$semanticsID matches=${matches.size} windows=$lastWindows",
                )
            }
            matches.singleOrNull()?.let { control ->
                val labels = subtreeText(control)
                    .lineSequence()
                    .map(String::trim)
                    .filter(String::isNotEmpty)
                    .filter { label -> label in expectedLabels }
                    .distinct()
                    .toList()
                val actions = clickableSelfOrDescendants(control)
                lastControl =
                    "labels=$labels enabled=${control.isEnabled} " +
                        "clickableActions=${actions.size}"
                if (labels.size > 1) {
                    throw AssertionError(
                        "$description exposed ambiguous localized labels: $labels",
                    )
                }
                if (labels.size == 1 && actions.size == 1) {
                    return labels.single()
                }
                if (actions.size > 1) {
                    throw AssertionError(
                        "$description must expose one exact clickable action; " +
                            "count=${actions.size}",
                    )
                }
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "$description did not become accessibility-clickable in the non-active Flutter " +
                "window; id=$semanticsID expectedLabels=$expectedLabels " +
                "lastControl=$lastControl windows=$lastWindows",
        )
    }

    private fun clickFlutterWindowControl(
        uiAutomation: UiAutomation,
        expectedPackage: String,
        semanticsID: String,
        expectedLabels: Set<String>,
        foregroundViewID: String,
        description: String,
    ) {
        val deadline = SystemClock.elapsedRealtime() + FLUTTER_CONTROL_TIMEOUT_MS
        var lastWindows = "none"
        var lastControl = "identifier=missing"
        while (SystemClock.elapsedRealtime() < deadline) {
            val activeRoot = uiAutomation.rootInActiveWindow
            if (activeRoot?.packageName?.toString() == expectedPackage) {
                throw AssertionError(
                    "$description must be clicked while Android VPN consent remains foreground",
                )
            }
            val foregroundButtons = activeRoot?.let { root ->
                findNodesByViewID(root, foregroundViewID).filter { node ->
                    node.isEnabled && node.isClickable
                }
            }.orEmpty()
            if (foregroundButtons.size > 1) {
                throw AssertionError(
                    "$description found ambiguous foreground VPN consent buttons before click: " +
                        "id=$foregroundViewID count=${foregroundButtons.size}",
                )
            }
            if (foregroundButtons.size != 1) {
                SystemClock.sleep(POLL_INTERVAL_MS)
                continue
            }
            val roots = packageWindowRoots(uiAutomation, expectedPackage)
            lastWindows = describeInteractiveWindows(uiAutomation)
            val matches = roots.flatMap { root ->
                findNodesByViewID(root, semanticsID)
            }
            if (matches.size > 1) {
                throw AssertionError(
                    "$description identifier is ambiguous across interactive windows: " +
                        "id=$semanticsID matches=${matches.size} windows=$lastWindows",
                )
            }
            matches.singleOrNull()?.let { control ->
                val labels = subtreeText(control)
                    .lineSequence()
                    .map(String::trim)
                    .filter(String::isNotEmpty)
                    .filter { label -> label in expectedLabels }
                    .distinct()
                    .toList()
                val actions = clickableSelfOrDescendants(control)
                lastControl =
                    "labels=$labels enabled=${control.isEnabled} " +
                        "clickableActions=${actions.size}"
                if (labels.size > 1 || actions.size > 1) {
                    throw AssertionError(
                        "$description became ambiguous before click: " +
                            "labels=$labels clickableActions=${actions.size}",
                    )
                }
                val action = actions.singleOrNull()
                if (
                    labels.size == 1 &&
                    action != null &&
                    action.performAction(AccessibilityNodeInfo.ACTION_CLICK)
                ) {
                    return
                }
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "$description could not be clicked in the non-active Flutter window; " +
                "id=$semanticsID expectedLabels=$expectedLabels " +
                "lastControl=$lastControl windows=$lastWindows",
        )
    }

    private fun packageWindowRoots(
        uiAutomation: UiAutomation,
        expectedPackage: String,
    ): List<AccessibilityNodeInfo> = uiAutomation.windows
        .mapNotNull { window -> window.root }
        .filter { root -> root.packageName?.toString() == expectedPackage }

    private fun describeInteractiveWindows(uiAutomation: UiAutomation): String =
        uiAutomation.windows.joinToString(prefix = "[", postfix = "]") { window ->
            val root = window.root
            "id=${window.id} type=${window.type} active=${window.isActive} " +
                "focused=${window.isFocused} package=${root?.packageName} " +
                "class=${root?.className}"
        }

    private fun awaitFlutterIdentifier(
        uiAutomation: UiAutomation,
        semanticsID: String,
    ): AccessibilityNodeInfo {
        val deadline = SystemClock.elapsedRealtime() + FLUTTER_CONTROL_TIMEOUT_MS
        var last = "none"
        while (SystemClock.elapsedRealtime() < deadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null) {
                last = describeRoot(root)
                val matches = findNodesByViewID(root, semanticsID)
                if (matches.size > 1) {
                    throw AssertionError(
                        "Flutter identifier is ambiguous: id=$semanticsID matches=${matches.size}",
                    )
                }
                matches.singleOrNull()?.let { return it }
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError("Flutter identifier $semanticsID did not appear; last=$last")
    }

    private fun awaitFlutterIdentifierAbsent(
        uiAutomation: UiAutomation,
        semanticsID: String,
        description: String,
        requiredRootPackage: String? = null,
    ) {
        val deadline = SystemClock.elapsedRealtime() + FLUTTER_CONTROL_TIMEOUT_MS
        var last = "none"
        while (SystemClock.elapsedRealtime() < deadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null) {
                last = describeRoot(root)
                requireExpectedRootPackage(
                    root = root,
                    expectedPackage = requiredRootPackage,
                    description = description,
                )
                val matches = findNodesByViewID(root, semanticsID)
                if (matches.size > 1) {
                    throw AssertionError(
                        "$description identifier is ambiguous: " +
                            "id=$semanticsID matches=${matches.size}",
                    )
                }
                if (matches.isEmpty()) return
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "$description did not disappear; id=$semanticsID last=$last",
        )
    }

    private fun waitForQuickSettingsHintAcknowledged(
        host: ProductionControlV1ConnectedTestClient,
    ) {
        val deadline = SystemClock.elapsedRealtime() + FLUTTER_CONTROL_TIMEOUT_MS
        while (SystemClock.elapsedRealtime() < deadline) {
            val preferences = host.uiPreferences()
            if (
                preferences.hasQuickSettingsHintAcknowledged() &&
                preferences.quickSettingsHintAcknowledged
            ) {
                return
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "Host did not persist the Quick Settings guide acknowledgement",
        )
    }

    private fun awaitFlutterIdentifierClickable(
        uiAutomation: UiAutomation,
        semanticsID: String,
        description: String = "Flutter identifier $semanticsID",
        terminalErrorSemanticsID: String? = null,
        requiredRootPackage: String? = null,
        scrollSemanticsID: String? = null,
    ) {
        require(scrollSemanticsID == null || scrollSemanticsID == DIAGNOSTICS_SCROLL_ID)
        val deadline = SystemClock.elapsedRealtime() + FLUTTER_CONTROL_TIMEOUT_MS
        var lastRoot = "none"
        var lastControl = "identifier=missing"
        var lastScrollState = "not attempted"
        var scrollAttempts = 0
        while (SystemClock.elapsedRealtime() < deadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null) {
                lastRoot = describeRoot(root)
                requireExpectedRootPackage(
                    root = root,
                    expectedPackage = requiredRootPackage,
                    description = description,
                )
                if (terminalErrorSemanticsID != null) {
                    val terminalErrors = findNodesByViewID(root, terminalErrorSemanticsID)
                    if (terminalErrors.size > 1) {
                        throw AssertionError(
                            "$description exposed ambiguous terminal operation errors: " +
                                "id=$terminalErrorSemanticsID matches=${terminalErrors.size}",
                        )
                    }
                    terminalErrors.singleOrNull()?.let { terminalError ->
                        throw AssertionError(
                            "$description failed before becoming clickable: " +
                                subtreeText(terminalError).take(500),
                        )
                    }
                }
                val matches = findNodesByViewID(root, semanticsID)
                if (matches.size > 1) {
                    throw AssertionError(
                        "$description identifier is ambiguous: " +
                            "id=$semanticsID matches=${matches.size}",
                    )
                }
                val match = matches.singleOrNull()
                if (match != null) {
                    if (scrollSemanticsID != null) {
                        match.performAction(
                            AccessibilityNodeInfo.AccessibilityAction.ACTION_SHOW_ON_SCREEN.id,
                        )
                    }
                    val actions = clickableSelfOrDescendants(match)
                    lastControl =
                        "enabled=${match.isEnabled} clickableActions=${actions.size}"
                    if (actions.size > 1) {
                        throw AssertionError(
                            "$description identifier $semanticsID exposed ambiguous clickable " +
                                "root/descendants: ${actions.size}",
                        )
                    }
                    if (actions.size == 1) return
                } else if (
                    scrollSemanticsID != null &&
                    scrollAttempts < MAX_DIAGNOSTICS_FILTER_SCROLL_ATTEMPTS
                ) {
                    // A retained diagnostics offset can expose the large panel
                    // while leaving its refresh header above the viewport.
                    lastControl = "identifier=missing"
                    lastScrollState = scrollExactDiagnosticsPage(
                        uiAutomation = uiAutomation,
                        root = root,
                        attempt = scrollAttempts,
                        description = description,
                        initialDirection = AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD,
                    )
                    scrollAttempts += 1
                }
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "$description identifier $semanticsID did not become uniquely clickable; " +
                "lastRoot=$lastRoot lastControl=$lastControl lastScrollState=$lastScrollState",
        )
    }

    private fun awaitFlutterSubtreeText(
        uiAutomation: UiAutomation,
        semanticsID: String,
        description: String,
        terminalErrorSemanticsID: String? = null,
        scrollSemanticsID: String? = null,
        requiredRootPackage: String? = null,
        predicate: (String) -> Boolean,
    ): String {
        val deadline = SystemClock.elapsedRealtime() + FLUTTER_CONTROL_TIMEOUT_MS
        var lastText = ""
        var lastRoot = "none"
        var lastScrollState = if (scrollSemanticsID == null) {
            "global scroll owner requested"
        } else {
            "exact scroll owner $scrollSemanticsID not observed"
        }
        var scrollForwardAttempts = 0
        while (SystemClock.elapsedRealtime() < deadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null) {
                lastRoot = describeRoot(root)
                requireExpectedRootPackage(
                    root = root,
                    expectedPackage = requiredRootPackage,
                    description = description,
                )
                if (terminalErrorSemanticsID != null) {
                    val terminalErrors = findNodesByViewID(root, terminalErrorSemanticsID)
                    if (terminalErrors.size > 1) {
                        throw AssertionError(
                            "$description exposed ambiguous terminal operation errors: " +
                                "id=$terminalErrorSemanticsID matches=${terminalErrors.size}",
                        )
                    }
                    terminalErrors.singleOrNull()?.let { terminalError ->
                        throw AssertionError(
                            "$description failed before rendering: " +
                                "terminalErrorTextLength=${subtreeText(terminalError).length}",
                        )
                    }
                }
                val matches = findNodesByViewID(root, semanticsID)
                if (matches.size > 1) {
                    throw AssertionError(
                        "$description identifier is ambiguous: " +
                            "id=$semanticsID matches=${matches.size}",
                    )
                }
                matches.singleOrNull()?.let { container ->
                    container.performAction(
                        AccessibilityNodeInfo.AccessibilityAction.ACTION_SHOW_ON_SCREEN.id,
                    )
                    lastText = subtreeText(container)
                    if (predicate(lastText)) return lastText
                }
                if (scrollSemanticsID == null) {
                    val direction =
                        if (scrollForwardAttempts < MAX_SCROLL_ATTEMPTS) {
                            scrollForwardAttempts += 1
                            AccessibilityNodeInfo.ACTION_SCROLL_FORWARD
                        } else {
                            AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD
                        }
                    scrollOne(root, direction)
                } else {
                    val scrollNodes = findNodesByViewID(root, scrollSemanticsID)
                    if (scrollNodes.size > 1) {
                        throw AssertionError(
                            "$description scroll identifier is ambiguous: " +
                                "id=$scrollSemanticsID matches=${scrollNodes.size}",
                        )
                    }
                    val scrollOwner = scrollNodes.singleOrNull()
                    if (scrollOwner == null) {
                        lastScrollState =
                            "exact scroll owner $scrollSemanticsID is not present in this frame"
                    } else {
                        val direction =
                            if (scrollForwardAttempts < MAX_SCROLL_ATTEMPTS) {
                                AccessibilityNodeInfo.ACTION_SCROLL_FORWARD
                            } else {
                                AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD
                            }
                        val actionOwner = allNodes(scrollOwner)
                            .filter { node ->
                                node.actionList.any { action -> action.id == direction }
                            }
                            .maxByOrNull(::accessibilityNodeArea)
                        if (actionOwner == null) {
                            lastScrollState =
                                "exact scroll owner $scrollSemanticsID has no action=$direction " +
                                    "in this frame"
                        } else {
                            val accepted = actionOwner.performAction(direction)
                            if (
                                accepted &&
                                direction == AccessibilityNodeInfo.ACTION_SCROLL_FORWARD
                            ) {
                                scrollForwardAttempts += 1
                            }
                            lastScrollState =
                                "exact scroll owner $scrollSemanticsID action=$direction " +
                                    "accepted=$accepted"
                        }
                    }
                }
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "$description did not expose the required accessibility text; " +
                "lastTextLength=${lastText.length} lastRoot=$lastRoot " +
                "lastScrollState=$lastScrollState",
        )
    }

    private fun defaultProfileNameForImport(sourceName: String): String {
        var presented = sourceName.trim()
        require(presented.isNotEmpty()) { "import source name must not be blank" }
        var removedSuffixes = 0
        while (removedSuffixes < MAX_PROFILE_SOURCE_SUFFIX_REMOVALS) {
            val lower = presented.lowercase(Locale.ROOT)
            val suffix = PROFILE_SOURCE_SUFFIXES.firstOrNull(lower::endsWith) ?: break
            val candidate = presented.dropLast(suffix.length).trimEnd()
            if (candidate.isEmpty()) break
            presented = candidate
            removedSuffixes += 1
        }
        return presented
    }

    private fun clickFrameworkVpnDialogButton(
        uiAutomation: UiAutomation,
        viewID: String,
        actionLabel: String,
    ) {
        val deadline = SystemClock.elapsedRealtime() + VPN_DIALOG_TIMEOUT_MS
        var last = "none"
        while (SystemClock.elapsedRealtime() < deadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null) {
                last = describeRoot(root)
                val button = findNodesByViewID(root, viewID).singleOrNull { node ->
                    node.isEnabled && node.isClickable
                }
                if (
                    button != null &&
                    button.performAction(AccessibilityNodeInfo.ACTION_CLICK)
                ) {
                    return
                }
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "Android VPN consent dialog did not expose its $actionLabel button $viewID; last=$last",
        )
    }

    private fun awaitFrameworkVpnDialogButton(
        uiAutomation: UiAutomation,
        viewID: String,
        actionLabel: String,
    ) {
        val deadline = SystemClock.elapsedRealtime() + VPN_DIALOG_TIMEOUT_MS
        var last = "none"
        while (SystemClock.elapsedRealtime() < deadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null) {
                last = describeRoot(root)
                val buttons = findNodesByViewID(root, viewID).filter { node ->
                    node.isEnabled && node.isClickable
                }
                if (buttons.size > 1) {
                    throw AssertionError(
                        "Android VPN consent dialog exposed ambiguous $actionLabel buttons " +
                            "$viewID: count=${buttons.size}",
                    )
                }
                if (buttons.size == 1) return
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "Android VPN consent dialog did not expose its $actionLabel button $viewID; last=$last",
        )
    }

    private fun awaitVpnConsentGranted(context: Context) {
        val deadline = SystemClock.elapsedRealtime() + VPN_CONSENT_TIMEOUT_MS
        var lastPrepare: Intent?
        while (true) {
            lastPrepare = VpnService.prepare(context)
            if (lastPrepare == null) return
            val remaining = deadline - SystemClock.elapsedRealtime()
            if (remaining <= 0) break
            SystemClock.sleep(minOf(POLL_INTERVAL_MS, remaining))
        }
        throw AssertionError(
            "framework VPN consent did not become granted; last prepare=$lastPrepare",
        )
    }

    private fun openDefaultBrowserAndAwaitExactObservation(
        instrumentation: android.app.Instrumentation,
        context: Context,
        runtime: TypedRuntimeTestClient,
        profileID: String,
        running: TunnelStatusResponse,
        domain: String,
        cycle: Int,
        pageRenderStage: String,
        referenceApi29NetPilotTaskID: Int?,
    ): BrowserObservationProgressEvidence {
        val request = buildBrowserSearchRequest(domain, cycle)
        val intent = Intent(Intent.ACTION_VIEW, request.uri).apply {
            addCategory(Intent.CATEGORY_BROWSABLE)
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        }
        val browserLaunchPlan = planAuditedBrowserLaunch(
            context = context,
            intent = intent,
            domain = domain,
        )
        val xiaomiBrowserProcessReset = resetAuditedXiaomiBrowserBeforeLaunch(
            uiAutomation = instrumentation.uiAutomation,
            browserPackage = browserLaunchPlan.browserPackage,
        )
        val netPilotTaskForegroundedAfterXiaomiReset = if (xiaomiBrowserProcessReset) {
            foregroundReferenceApi29Task(
                context = context,
                uiAutomation = instrumentation.uiAutomation,
                taskID = requireNotNull(referenceApi29NetPilotTaskID) {
                    "Xiaomi browser process reset omitted the exact NetPilot task identity"
                },
            )
            true
        } else {
            false
        }

        val requestBaselineByIdentity = runtime.runtimeConfig(profileID)
            .observationsList
            .asSequence()
            .filter { observation ->
                observation.id.isNotBlank() &&
                    exactConnectionMonitorOwner(
                        observation = observation,
                        profileID = profileID,
                        running = running,
                    )
            }
            .associateBy(::browserObservationIdentity)
        val requestStartedUnixSeconds = System.currentTimeMillis() / 1_000
        val preLaunchLocationPromptDismissed = instrumentation.uiAutomation
            .rootInActiveWindow
            ?.takeIf { root ->
                root.packageName?.toString() == browserLaunchPlan.browserPackage
            }
            ?.let(::dismissAuditedXiaomiBrowserLocationPromptIfPresent)
            ?: false
        val browserLaunch = launchAuditedBrowser(
            context = context,
            uiAutomation = instrumentation.uiAutomation,
            intent = intent,
            plan = browserLaunchPlan,
            domain = domain,
        )
        val browserPackage = browserLaunch.browserPackage
        val xiaomiNavigationRetry = if (
            browserPackage == XIAOMI_SYSTEM_BROWSER_PACKAGE &&
            browserLaunch.route == BROWSER_LAUNCH_ROUTE_DIRECT_DEFAULT
        ) {
            {
                context.startActivity(
                    Intent(intent).setClassName(
                        browserPackage,
                        browserLaunchPlan.resolverClass,
                    ),
                )
                awaitActivePackage(
                    uiAutomation = instrumentation.uiAutomation,
                    expectedPackage = browserPackage,
                    description = "audited Xiaomi browser exact navigation retry for $domain",
                )
            }
        } else {
            null
        }
        val initialPageRender = awaitBrowserWebContentRenderSuccess(
            uiAutomation = instrumentation.uiAutomation,
            browserPackage = browserPackage,
            domain = domain,
            requestMarker = request.requestMarker,
            xiaomiNavigationRetry = xiaomiNavigationRetry,
        )
        val postRenderLocationPromptDismissed =
            awaitAuditedXiaomiBrowserLocationPromptSettlement(
                uiAutomation = instrumentation.uiAutomation,
                browserPackage = browserPackage,
            )
        val pageRender = initialPageRender.copy(
            locationPromptDismissed =
                initialPageRender.locationPromptDismissed ||
                    preLaunchLocationPromptDismissed ||
                    postRenderLocationPromptDismissed,
        )
        reportStage(
            instrumentation = instrumentation,
            stage = pageRenderStage,
            values = statusEvidence(running) + mapOf(
                "browser_page_render_success" to "true",
                "browser_package" to pageRender.browserPackage,
                "browser_domain" to domain,
                "browser_page_marker" to pageRender.siteFeatureMarker,
                "browser_accessibility_sha256" to pageRender.accessibilitySha256,
                "browser_error_page_rejected" to "true",
                "browser_web_content_only" to "true",
                "browser_request_fingerprint" to request.requestFingerprint,
                "browser_request_nonce_visible" to
                    pageRender.requestMarkerVisible.toString(),
                "browser_location_prompt_dismissed" to
                    pageRender.locationPromptDismissed.toString(),
                "browser_xiaomi_navigation_retried" to
                    pageRender.xiaomiNavigationRetried.toString(),
                "browser_xiaomi_process_reset_before_launch" to
                    xiaomiBrowserProcessReset.toString(),
                "browser_netpilot_task_foregrounded_after_xiaomi_reset" to
                    netPilotTaskForegroundedAfterXiaomiReset.toString(),
            ) + browserLaunch.stageEvidence(),
        )

        val deadline = SystemClock.elapsedRealtime() + BROWSER_OBSERVATION_TIMEOUT_MS
        var lastSummary = "no runtime read"
        while (SystemClock.elapsedRealtime() < deadline) {
            val config = runtime.runtimeConfig(profileID)
            val readAtUnixSeconds = System.currentTimeMillis() / 1_000
            lastSummary =
                "returned=${config.observationsCount} total=${config.observationTotal} " +
                    "state=${config.stateVersion}"
            val matches = config.observationsList.mapNotNull { observation ->
                val endpoint = AndroidRuntimeDestinationEndpointParser.parse(
                    observation.destination,
                )
                val identity = browserObservationIdentity(observation)
                val baselineObservation = requestBaselineByIdentity[identity]
                val progress = browserObservationProgress(
                    observation = observation,
                    baselineObservation = baselineObservation,
                    requestStartedUnixSeconds = requestStartedUnixSeconds,
                    readAtUnixSeconds = readAtUnixSeconds,
                )
                if (
                    observation.id.isNotBlank() &&
                    observationMatchesDomain(observation, domain) &&
                    endpoint != null &&
                    endpoint.port == HTTPS_PORT &&
                    exactConnectionMonitorOwner(
                        observation = observation,
                        profileID = profileID,
                        running = running,
                    ) &&
                    progress != null
                ) {
                    Triple(observation, endpoint, progress)
                } else {
                    null
                }
            }
            if (matches.isNotEmpty()) {
                val latest = matches.maxWith(
                    compareBy<
                        Triple<
                            RuntimeObservation,
                            AndroidRuntimeDestinationEndpoint,
                            BrowserObservationProgress,
                        >,
                    > { match ->
                        match.first.observedUnixSeconds
                    }.thenBy { match ->
                        match.first.createdUnixSeconds
                    }.thenBy { match -> match.first.id },
                )
                val (latestObservation, latestEndpoint, latestProgress) = latest
                lastSummary +=
                    " latestDomainPort=${latestEndpoint.port} " +
                    "latestDomainDownload=${latestObservation.downloadBytes} " +
                    "latestDomainProgress=${latestProgress.kind} " +
                    "latestDomainDownloadDelta=${latestProgress.downloadDeltaBytes} " +
                    "latestDomainSuspect=${latestObservation.suspect} " +
                    "latestDomainReason=${latestObservation.reason}"
                if (
                    latestObservation.downloadBytes > 0L &&
                    !latestObservation.suspect &&
                    latestObservation.reason.isBlank()
                ) {
                    return BrowserObservationProgressEvidence(
                        observation = latestObservation,
                        requestFingerprint = request.requestFingerprint,
                        requestStartedUnixSeconds = requestStartedUnixSeconds,
                        kind = latestProgress.kind,
                        baselineCreatedUnixSeconds =
                            latestProgress.baselineCreatedUnixSeconds,
                        baselineObservedUnixSeconds =
                            latestProgress.baselineObservedUnixSeconds,
                        baselineUploadBytes = latestProgress.baselineUploadBytes,
                        baselineDownloadBytes = latestProgress.baselineDownloadBytes,
                        downloadDeltaBytes = latestProgress.downloadDeltaBytes,
                    )
                }
            }
            SystemClock.sleep(RUNTIME_OBSERVATION_POLL_MS)
        }
        throw AssertionError(
            "default browser ACTION_VIEW for $domain produced no request-progressed " +
                "exact-session, exact-artifact connection-monitor observation; " +
                "browser=$browserPackage baseline=${requestBaselineByIdentity.size} " +
                "last=$lastSummary",
        )
    }

    private fun browserObservationProgress(
        observation: RuntimeObservation,
        baselineObservation: RuntimeObservation?,
        requestStartedUnixSeconds: Long,
        readAtUnixSeconds: Long,
    ): BrowserObservationProgress? {
        if (
            observation.observedUnixSeconds !in
            requestStartedUnixSeconds..readAtUnixSeconds
        ) {
            return null
        }
        if (baselineObservation == null) {
            if (
                observation.createdUnixSeconds !in
                requestStartedUnixSeconds..readAtUnixSeconds
            ) {
                return null
            }
            return BrowserObservationProgress(
                kind = BROWSER_OBSERVATION_PROGRESS_NEW_IDENTITY,
                baselineCreatedUnixSeconds = 0L,
                baselineObservedUnixSeconds = 0L,
                baselineUploadBytes = 0L,
                baselineDownloadBytes = 0L,
                downloadDeltaBytes = observation.downloadBytes,
            )
        }
        if (
            observation.createdUnixSeconds != baselineObservation.createdUnixSeconds ||
            observation.observedUnixSeconds < baselineObservation.observedUnixSeconds ||
            observation.uploadBytes < baselineObservation.uploadBytes ||
            observation.downloadBytes <= baselineObservation.downloadBytes
        ) {
            return null
        }
        return BrowserObservationProgress(
            kind = BROWSER_OBSERVATION_PROGRESS_EXISTING_IDENTITY_DOWNLOAD,
            baselineCreatedUnixSeconds = baselineObservation.createdUnixSeconds,
            baselineObservedUnixSeconds = baselineObservation.observedUnixSeconds,
            baselineUploadBytes = baselineObservation.uploadBytes,
            baselineDownloadBytes = baselineObservation.downloadBytes,
            downloadDeltaBytes =
                observation.downloadBytes - baselineObservation.downloadBytes,
        )
    }

    private fun browserObservationIdentity(
        observation: RuntimeObservation,
    ): BrowserObservationIdentity = BrowserObservationIdentity(
        id = observation.id,
        producerOpaqueID = observation.provenance.producer.opaqueId,
        producerGeneration = observation.provenance.producer.generation,
    )

    private fun buildBrowserSearchRequest(
        domain: String,
        cycle: Int,
    ): BrowserSearchRequest {
        val requestMarker = "netpilot-ui-c$cycle-" +
            UUID.randomUUID().toString().replace("-", "")
        val uri = when (domain.lowercase(Locale.ROOT)) {
            BAIDU_DOMAIN -> Uri.Builder()
                .scheme("https")
                .authority(BAIDU_DOMAIN)
                .path(BAIDU_SEARCH_PATH)
                .appendQueryParameter(BAIDU_SEARCH_QUERY_PARAMETER, requestMarker)
                .build()
            GOOGLE_DOMAIN -> Uri.Builder()
                .scheme("https")
                .authority(GOOGLE_DOMAIN)
                .path(GOOGLE_SEARCH_PATH)
                .appendQueryParameter(GOOGLE_SEARCH_QUERY_PARAMETER, requestMarker)
                .build()
            else -> throw AssertionError(
                "no audited browser search request shape for domain $domain",
            )
        }
        return BrowserSearchRequest(
            uri = uri,
            requestMarker = requestMarker,
            requestFingerprint = sha256Hex(uri.toString()),
        )
    }

    private fun planAuditedBrowserLaunch(
        context: Context,
        intent: Intent,
        domain: String,
    ): BrowserLaunchPlan {
        val packageManager = context.packageManager
        val resolved = packageManager.resolveActivity(
            intent,
            PackageManager.MATCH_DEFAULT_ONLY,
        ) ?: throw AssertionError("no browser or system resolver handles ACTION_VIEW for $domain")
        val resolvedPackage = resolved.activityInfo?.packageName.orEmpty()
        val resolvedClass = resolved.activityInfo?.name.orEmpty()
        assertTrue(
            "ACTION_VIEW resolved to an empty package",
            resolvedPackage.isNotBlank(),
        )
        assertTrue(
            "ACTION_VIEW resolved to an empty activity",
            resolvedClass.isNotBlank(),
        )
        assertNotEquals(
            "ACTION_VIEW resolved back into NetPilot",
            context.packageName,
            resolvedPackage,
        )
        if (!isSystemResolver(resolvedPackage, resolvedClass)) {
            requireSupportedBrowserPackage(resolvedPackage)
            return BrowserLaunchPlan(
                browserPackage = resolvedPackage,
                browserLabels = emptySet(),
                route = BROWSER_LAUNCH_ROUTE_DIRECT_DEFAULT,
                resolverPackage = resolvedPackage,
                resolverClass = resolvedClass,
            )
        }

        val handlers = packageManager.queryIntentActivities(
            intent,
            PackageManager.MATCH_DEFAULT_ONLY,
        )
            .filter { handler ->
                val activity = handler.activityInfo
                activity != null &&
                    activity.enabled &&
                    activity.exported &&
                    activity.applicationInfo.enabled
            }
            .groupBy { handler -> handler.activityInfo.packageName }
        val supported = handlers.mapNotNull { (packageName, packageHandlers) ->
            if (packageName !in SUPPORTED_BROWSER_PACKAGES) return@mapNotNull null
            val labels = packageHandlers.flatMap { handler ->
                listOf(
                    handler.loadLabel(packageManager).toString(),
                    handler.activityInfo.applicationInfo
                        .loadLabel(packageManager)
                        .toString(),
                )
            }
                .map(String::trim)
                .filter(String::isNotEmpty)
                .toSet()
            if (labels.isEmpty()) {
                throw AssertionError(
                    "audited browser $packageName has no package-manager display label",
                )
            }
            BrowserResolverCandidate(packageName, labels)
        }
        val target = SUPPORTED_BROWSER_PACKAGE_PREFERENCE.firstNotNullOfOrNull { packageName ->
            supported.singleOrNull { candidate -> candidate.packageName == packageName }
        } ?: throw AssertionError(
            "system browser resolver exposes no enabled exported audited Edge/Chrome handler; " +
                "handlers=${handlers.keys.sorted()}",
        )
        val otherLabels = handlers
            .filterKeys { packageName -> packageName != target.packageName }
            .values
            .flatten()
            .flatMap { handler ->
                listOf(
                    handler.loadLabel(packageManager).toString(),
                    handler.activityInfo.applicationInfo
                        .loadLabel(packageManager)
                        .toString(),
                )
            }
            .map(String::trim)
            .filter(String::isNotEmpty)
            .toSet()
        val uniqueTargetLabels = target.labels - otherLabels
        if (uniqueTargetLabels.isEmpty()) {
            throw AssertionError(
                "audited browser ${target.packageName} has no chooser label unique to its " +
                    "package; targetLabels=${target.labels} conflictingLabels=$otherLabels",
            )
        }
        return BrowserLaunchPlan(
            browserPackage = target.packageName,
            browserLabels = uniqueTargetLabels,
            route = BROWSER_LAUNCH_ROUTE_SYSTEM_RESOLVER_JUST_ONCE,
            resolverPackage = resolvedPackage,
            resolverClass = resolvedClass,
        )
    }

    private fun launchAuditedBrowser(
        context: Context,
        uiAutomation: UiAutomation,
        intent: Intent,
        plan: BrowserLaunchPlan,
        domain: String,
    ): BrowserLaunchEvidence {
        context.startActivity(intent)
        if (plan.route == BROWSER_LAUNCH_ROUTE_DIRECT_DEFAULT) {
            awaitActivePackage(
                uiAutomation = uiAutomation,
                expectedPackage = plan.browserPackage,
                description = "audited default browser ACTION_VIEW for $domain",
            )
            return BrowserLaunchEvidence(
                browserPackage = plan.browserPackage,
                route = plan.route,
                chooserAction = BROWSER_CHOOSER_ACTION_NOT_REQUIRED,
                chooserPersistence = BROWSER_CHOOSER_PERSISTENCE_EXISTING_DEFAULT,
                resolverIdentitySHA256 = BROWSER_CHOOSER_EVIDENCE_NONE,
                targetLabelSHA256 = BROWSER_CHOOSER_EVIDENCE_NONE,
                justOnceLabelSHA256 = BROWSER_CHOOSER_EVIDENCE_NONE,
            )
        }

        awaitActivePackage(
            uiAutomation = uiAutomation,
            expectedPackage = plan.resolverPackage,
            description = "system browser resolver for $domain",
        )
        val selectedLabel = clickExactActiveWindowLabel(
            uiAutomation = uiAutomation,
            expectedPackage = plan.resolverPackage,
            expectedLabels = plan.browserLabels,
            description = "audited browser ${plan.browserPackage} in system resolver",
        )
        val justOnceLabel = clickExactActiveWindowLabel(
            uiAutomation = uiAutomation,
            expectedPackage = plan.resolverPackage,
            expectedLabels = BROWSER_JUST_ONCE_LABELS,
            description = "non-persistent browser resolver action",
        )
        awaitActivePackage(
            uiAutomation = uiAutomation,
            expectedPackage = plan.browserPackage,
            description = "audited chooser browser ACTION_VIEW for $domain",
        )
        val resolvedAfterSelection = context.packageManager.resolveActivity(
            intent,
            PackageManager.MATCH_DEFAULT_ONLY,
        ) ?: throw AssertionError(
            "browser resolution disappeared after selecting Just once for $domain",
        )
        val resolvedAfterPackage =
            resolvedAfterSelection.activityInfo?.packageName.orEmpty()
        val resolvedAfterClass = resolvedAfterSelection.activityInfo?.name.orEmpty()
        assertEquals(
            "browser chooser Just once changed the persisted resolver package",
            plan.resolverPackage,
            resolvedAfterPackage,
        )
        assertEquals(
            "browser chooser Just once changed the persisted resolver activity",
            plan.resolverClass,
            resolvedAfterClass,
        )
        return BrowserLaunchEvidence(
            browserPackage = plan.browserPackage,
            route = plan.route,
            chooserAction = BROWSER_CHOOSER_ACTION_LABEL_THEN_JUST_ONCE,
            chooserPersistence = BROWSER_CHOOSER_PERSISTENCE_RESOLVER_UNCHANGED,
            resolverIdentitySHA256 = sha256Hex(
                "${plan.resolverPackage}/${plan.resolverClass}",
            ),
            targetLabelSHA256 = sha256Hex(selectedLabel),
            justOnceLabelSHA256 = sha256Hex(justOnceLabel),
        )
    }

    private fun clickExactActiveWindowLabel(
        uiAutomation: UiAutomation,
        expectedPackage: String,
        expectedLabels: Set<String>,
        description: String,
    ): String {
        val deadline = SystemClock.elapsedRealtime() + EXTERNAL_ACTIVITY_TIMEOUT_MS
        var lastRoot = "none"
        var lastLabels = emptyList<String>()
        while (SystemClock.elapsedRealtime() < deadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null) {
                lastRoot = describeRoot(root)
                requireExpectedRootPackage(
                    root = root,
                    expectedPackage = expectedPackage,
                    description = description,
                )
                val labeledNodes = allNodes(root).mapNotNull { node ->
                    val exactLabels = nodeOwnText(node)
                        .lineSequence()
                        .map(String::trim)
                        .filter(String::isNotEmpty)
                        .filter { label -> label in expectedLabels }
                        .distinct()
                        .toList()
                    if (exactLabels.isEmpty()) null else node to exactLabels
                }
                lastLabels = labeledNodes.flatMap { it.second }.distinct()
                val actions = labeledNodes.mapNotNull { (node, labels) ->
                    clickableSelfOrAncestor(node)?.let { action -> action to labels }
                }
                val uniqueActions = actions.map { pair -> pair.first }.distinct()
                if (uniqueActions.size > 1) {
                    throw AssertionError(
                        "$description exposed ambiguous clickable actions for exact labels " +
                            "$lastLabels: count=${uniqueActions.size}",
                    )
                }
                val action = uniqueActions.singleOrNull()
                if (action != null) {
                    val matchedLabels = actions
                        .filter { pair -> pair.first == action }
                        .flatMap { pair -> pair.second }
                        .distinct()
                    val accepted = action.performAction(AccessibilityNodeInfo.ACTION_CLICK)
                    if (accepted) return matchedLabels.sorted().first()
                }
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "$description did not expose one exact accessibility-clickable label; " +
                "expected=$expectedLabels actual=$lastLabels lastRoot=$lastRoot",
        )
    }

    private fun isSystemResolver(packageName: String, className: String): Boolean =
        packageName == "android" ||
            packageName.contains("intentresolver", ignoreCase = true) ||
            className.contains("ResolverActivity", ignoreCase = true)

    private fun requireSupportedBrowserPackage(browserPackage: String) {
        if (browserPackage !in SUPPORTED_BROWSER_PACKAGES) {
            throw AssertionError(
                "unsupported default browser package $browserPackage; " +
                    "page-render acceptance is fail-closed to explicitly audited browsers",
            )
        }
    }

    private fun resetAuditedXiaomiBrowserBeforeLaunch(
        uiAutomation: UiAutomation,
        browserPackage: String,
    ): Boolean {
        if (browserPackage != XIAOMI_SYSTEM_BROWSER_PACKAGE) return false
        val output = executeUiAutomationShellCommand(
            uiAutomation = uiAutomation,
            command = "am force-stop $XIAOMI_SYSTEM_BROWSER_PACKAGE",
        )
        assertFalse(
            "audited Xiaomi browser process reset failed: $output",
            output.contains("Error:"),
        )
        return true
    }

    private fun dismissAuditedXiaomiBrowserLocationPromptIfPresent(
        root: AccessibilityNodeInfo,
    ): Boolean {
        if (root.packageName?.toString() != XIAOMI_SYSTEM_BROWSER_PACKAGE) return false
        val visibleNodes = allNodes(root).filter(AccessibilityNodeInfo::isVisibleToUser)
        val promptNodes = visibleNodes.filter { node ->
            val normalized = normalizeBrowserAccessibilityText(nodeOwnText(node))
            XIAOMI_BROWSER_LOCATION_PROMPT_MARKERS.any { marker ->
                normalized.contains(normalizeBrowserAccessibilityText(marker))
            }
        }
        if (promptNodes.isEmpty()) return false
        if (promptNodes.size != 1) {
            throw AssertionError(
                "Xiaomi browser exposed ambiguous location prompts: count=${promptNodes.size}",
            )
        }
        val promptText = normalizeBrowserAccessibilityText(nodeOwnText(promptNodes.single()))
        val promptDomains = XIAOMI_BROWSER_LOCATION_PROMPT_DOMAINS.filter { domain ->
            promptText.contains(domain)
        }
        if (promptDomains.size != 1) {
            throw AssertionError(
                "Xiaomi browser location prompt omitted one exact audited domain: " +
                    "domains=$promptDomains promptSha256=${sha256Hex(promptText)}",
            )
        }
        val denyActions = visibleNodes.mapNotNull { node ->
            val labels = nodeOwnText(node)
                .lineSequence()
                .map(String::trim)
                .filter(String::isNotEmpty)
                .filter { label -> label in XIAOMI_BROWSER_LOCATION_DENY_LABELS }
                .distinct()
                .toList()
            if (labels.isEmpty()) null else clickableSelfOrAncestor(node)
        }.distinct()
        if (denyActions.size != 1) {
            throw AssertionError(
                "Xiaomi browser location prompt exposed ambiguous deny actions: " +
                    "count=${denyActions.size} domain=${promptDomains.single()}",
            )
        }
        if (!denyActions.single().performAction(AccessibilityNodeInfo.ACTION_CLICK)) {
            throw AssertionError("Xiaomi browser exact location deny action was rejected")
        }
        return true
    }

    private fun awaitAuditedXiaomiBrowserLocationPromptSettlement(
        uiAutomation: UiAutomation,
        browserPackage: String,
    ): Boolean {
        if (browserPackage != XIAOMI_SYSTEM_BROWSER_PACKAGE) return false
        val deadline =
            SystemClock.elapsedRealtime() + XIAOMI_BROWSER_LOCATION_PROMPT_SETTLE_TIMEOUT_MS
        while (SystemClock.elapsedRealtime() < deadline) {
            val root = uiAutomation.rootInActiveWindow
            if (
                root != null &&
                root.packageName?.toString() == XIAOMI_SYSTEM_BROWSER_PACKAGE &&
                dismissAuditedXiaomiBrowserLocationPromptIfPresent(root)
            ) {
                return true
            }
            SystemClock.sleep(BROWSER_PAGE_RENDER_POLL_MS)
        }
        return false
    }

    private fun awaitBrowserWebContentRenderSuccess(
        uiAutomation: UiAutomation,
        browserPackage: String,
        domain: String,
        requestMarker: String,
        xiaomiNavigationRetry: (() -> Unit)?,
    ): BrowserPageRenderEvidence {
        val successMarkers = when (domain.lowercase(Locale.ROOT)) {
            BAIDU_DOMAIN -> BAIDU_PAGE_SUCCESS_MARKERS
            GOOGLE_DOMAIN -> GOOGLE_PAGE_SUCCESS_MARKERS
            else -> throw AssertionError(
                "no audited browser page-render success markers for domain $domain",
            )
        }
        val renderStartedElapsedMs = SystemClock.elapsedRealtime()
        val deadline = renderStartedElapsedMs + BROWSER_PAGE_RENDER_TIMEOUT_MS
        var lastText = ""
        var lastAuditedError: BrowserPageErrorEvidence? = null
        var locationPromptDismissed = false
        var xiaomiNavigationRetried = false
        while (SystemClock.elapsedRealtime() < deadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null && root.packageName?.toString() == browserPackage) {
                if (dismissAuditedXiaomiBrowserLocationPromptIfPresent(root)) {
                    locationPromptDismissed = true
                    SystemClock.sleep(BROWSER_PAGE_RENDER_POLL_MS)
                    continue
                }
                val webContentTexts = allNodes(root)
                    .filter { node ->
                        node.isVisibleToUser &&
                            node.className?.toString() == WEB_CONTENT_CLASS_NAME
                    }
                    .map(::subtreeText)
                    .filter(String::isNotBlank)
                    .distinct()
                lastText = webContentTexts.joinToString("\n--- web content ---\n")
                val requestBoundBaiduRewrite =
                    browserPackage == XIAOMI_SYSTEM_BROWSER_PACKAGE &&
                        domain.equals(GOOGLE_DOMAIN, ignoreCase = true) &&
                        webContentTexts.any { webContentText ->
                            val normalized = normalizeBrowserAccessibilityText(webContentText)
                            webContentText.contains(requestMarker) &&
                                auditedBrowserErrorMarker(webContentText) == null &&
                                BAIDU_PAGE_SUCCESS_MARKERS.any { marker ->
                                    normalized.contains(
                                        normalizeBrowserAccessibilityText(marker),
                                    )
                                }
                        }
                if (requestBoundBaiduRewrite && !xiaomiNavigationRetried) {
                    requireNotNull(xiaomiNavigationRetry) {
                        "audited Xiaomi browser rewrite omitted its exact retry capability"
                    }.invoke()
                    xiaomiNavigationRetried = true
                    SystemClock.sleep(BROWSER_PAGE_RENDER_POLL_MS)
                    continue
                }
                var requestBoundAuditedErrorObserved = false
                val matchingWebContent = webContentTexts.mapNotNull { webContentText ->
                    val errorMarker = auditedBrowserErrorMarker(webContentText)
                    if (errorMarker != null) {
                        lastAuditedError = BrowserPageErrorEvidence(
                            marker = errorMarker,
                            accessibilitySha256 = sha256Hex(webContentText),
                        )
                        if (webContentText.contains(requestMarker)) {
                            requestBoundAuditedErrorObserved = true
                        }
                        return@mapNotNull null
                    }
                    if (!webContentText.contains(requestMarker)) return@mapNotNull null
                    val normalized = normalizeBrowserAccessibilityText(webContentText)
                    val successMarker = successMarkers.firstOrNull { marker ->
                        normalized.contains(
                            normalizeBrowserAccessibilityText(marker),
                        )
                    } ?: return@mapNotNull null
                    successMarker to webContentText
                }
                if (matchingWebContent.size > 1) {
                    throw AssertionError(
                        "default browser exposed ambiguous request-bound WebView content for " +
                            "$domain: browser=$browserPackage matches=${matchingWebContent.size}",
                    )
                }
                if (!requestBoundAuditedErrorObserved) {
                    matchingWebContent.singleOrNull()?.let { (successMarker, webContentText) ->
                        return BrowserPageRenderEvidence(
                            browserPackage = browserPackage,
                            siteFeatureMarker = successMarker,
                            accessibilitySha256 = sha256Hex(webContentText),
                            requestMarkerVisible = true,
                            locationPromptDismissed = locationPromptDismissed,
                            xiaomiNavigationRetried = xiaomiNavigationRetried,
                        )
                    }
                }
                if (
                    !xiaomiNavigationRetried &&
                    xiaomiNavigationRetry != null &&
                    browserPackage == XIAOMI_SYSTEM_BROWSER_PACKAGE &&
                    domain.lowercase(Locale.ROOT) in
                    XIAOMI_BROWSER_NAVIGATION_RETRY_DOMAINS &&
                    SystemClock.elapsedRealtime() - renderStartedElapsedMs >=
                    XIAOMI_BROWSER_NAVIGATION_RETRY_GRACE_MS
                ) {
                    xiaomiNavigationRetry.invoke()
                    xiaomiNavigationRetried = true
                    SystemClock.sleep(BROWSER_PAGE_RENDER_POLL_MS)
                    continue
                }
            }
            SystemClock.sleep(BROWSER_PAGE_RENDER_POLL_MS)
        }
        val lastAuditedErrorSummary = lastAuditedError?.let { evidence ->
            " lastAuditedErrorMarker=${evidence.marker} " +
                "lastAuditedErrorAccessibilitySha256=${evidence.accessibilitySha256}"
        }.orEmpty()
        throw AssertionError(
            "default browser WebView exposed no clean request-bound audited site marker for " +
                "$domain; " +
                "browser=$browserPackage accessibilitySha256=${sha256Hex(lastText)} " +
                lastAuditedErrorSummary,
        )
    }

    private fun auditedBrowserErrorMarker(webContentText: String): String? {
        val normalized = normalizeBrowserAccessibilityText(webContentText)
        val exactErrorCode = BROWSER_ERROR_CODE_PATTERN.find(webContentText)
            ?.value
            ?.uppercase(Locale.ROOT)
        if (exactErrorCode != null) return exactErrorCode
        return BROWSER_ERROR_PAGE_MARKERS.firstOrNull { candidate ->
            normalized.contains(normalizeBrowserAccessibilityText(candidate))
        } ?: if (normalized.contains("err_")) "err_*" else null
    }

    private fun normalizeBrowserAccessibilityText(value: String): String =
        value
            .lowercase(Locale.ROOT)
            .replace('\u2018', '\'')
            .replace('\u2019', '\'')
            .replace("\u2026", "...")
            .replace('\u00a0', ' ')

    private fun observationMatchesDomain(
        observation: RuntimeObservation,
        domain: String,
    ): Boolean =
        observation.host.trim().trimEnd('.').equals(domain, ignoreCase = true)

    private fun exactConnectionMonitorOwner(
        observation: RuntimeObservation,
        profileID: String,
        running: TunnelStatusResponse,
    ): Boolean {
        if (!observation.hasProvenance()) return false
        val provenance = observation.provenance
        return provenance.profileId == profileID &&
            provenance.hasTunnelSession() &&
            provenance.tunnelSession == requireSessionCursor(running, "running observation owner") &&
            provenance.hasTunnelArtifact() &&
            provenance.tunnelArtifact == running.lifecycle.artifactApply.appliedArtifact &&
            provenance.hasProducer() &&
            provenance.producer.kind ==
            RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR
    }

    private fun openAdvancedProfiles(
        uiAutomation: UiAutomation,
        requiredRootPackage: String? = null,
    ) {
        clickFlutterIdentifier(
            uiAutomation = uiAutomation,
            semanticsID = ADVANCED_NAV_ID,
            controlLabel = "Advanced destination",
            requiredRootPackage = requiredRootPackage,
        )
        awaitFlutterIdentifier(uiAutomation, CONFIG_SCROLL_ID)
    }

    private fun openAdvancedDiagnostics(
        uiAutomation: UiAutomation,
        requiredRootPackage: String? = null,
    ) {
        clickFlutterIdentifier(
            uiAutomation = uiAutomation,
            semanticsID = ACTIVITY_NAV_ID,
            controlLabel = "Advanced destination",
            requiredRootPackage = requiredRootPackage,
        )
        clickFlutterIdentifier(
            uiAutomation = uiAutomation,
            semanticsID = ADVANCED_DIAGNOSTICS_ID,
            controlLabel = "Advanced Diagnostics section",
            requiredRootPackage = requiredRootPackage,
        )
    }

    private fun refreshDiagnosticsAndRequireDomains(
        uiAutomation: UiAutomation,
        domains: List<String>,
    ): DiagnosticsFilterEvidence {
        require(domains == listOf(BAIDU_DOMAIN, GOOGLE_DOMAIN)) {
            "full physical diagnostics proof requires the exact Baidu/Google domain order"
        }
        awaitNetPilotDiagnosticsForeground(uiAutomation)
        openAdvancedDiagnostics(
            uiAutomation = uiAutomation,
            requiredRootPackage = TARGET_PACKAGE,
        )
        awaitFlutterSubtreeText(
            uiAutomation = uiAutomation,
            semanticsID = RUNTIME_CONNECTIONS_ID,
            description = "Flutter runtime connection panel before explicit refresh",
            terminalErrorSemanticsID = OPERATION_ERROR_ID,
            scrollSemanticsID = DIAGNOSTICS_SCROLL_ID,
            requiredRootPackage = TARGET_PACKAGE,
        ) { text ->
            text.isNotBlank()
        }
        awaitFlutterIdentifierClickable(
            uiAutomation = uiAutomation,
            semanticsID = REFRESH_RUNTIME_CONNECTIONS_ID,
            description = "runtime connection refresh before explicit refresh",
            terminalErrorSemanticsID = OPERATION_ERROR_ID,
            requiredRootPackage = TARGET_PACKAGE,
            scrollSemanticsID = DIAGNOSTICS_SCROLL_ID,
        )
        clickFlutterIdentifier(
            uiAutomation = uiAutomation,
            semanticsID = REFRESH_RUNTIME_CONNECTIONS_ID,
            controlLabel = "runtime connection refresh",
            requiredRootPackage = TARGET_PACKAGE,
        )
        SystemClock.sleep(POLL_INTERVAL_MS)
        awaitFlutterIdentifierClickable(
            uiAutomation = uiAutomation,
            semanticsID = REFRESH_RUNTIME_CONNECTIONS_ID,
            description = "runtime connection refresh after explicit refresh",
            terminalErrorSemanticsID = OPERATION_ERROR_ID,
            requiredRootPackage = TARGET_PACKAGE,
            scrollSemanticsID = DIAGNOSTICS_SCROLL_ID,
        )
        awaitFlutterSubtreeText(
            uiAutomation = uiAutomation,
            semanticsID = RUNTIME_CONNECTIONS_ID,
            description = "Flutter exact-session runtime connection coverage",
            terminalErrorSemanticsID = OPERATION_ERROR_ID,
            scrollSemanticsID = DIAGNOSTICS_SCROLL_ID,
            requiredRootPackage = TARGET_PACKAGE,
        ) { text ->
            hasExactDrainedRuntimeEvidenceCoverage(text)
        }

        val filteredDomains = domains.map { domain ->
            setDiagnosticsRuntimeFilterDomain(
                uiAutomation = uiAutomation,
                domain = domain,
            )
            val result = awaitDiagnosticsFilteredDomainResult(
                uiAutomation = uiAutomation,
                domain = domain,
            )
            requireDiagnosticsFilterCleared(
                uiAutomation = uiAutomation,
                unfilteredDomains = domains,
            )
            result
        }
        val filteredByDomain = filteredDomains.associateBy { evidence -> evidence.query }
        require(filteredByDomain.keys == domains.toSet()) {
            "diagnostics exact-filter proof did not retain one result per requested domain"
        }
        return DiagnosticsFilterEvidence(
            baidu = requireNotNull(filteredByDomain[BAIDU_DOMAIN]),
            google = requireNotNull(filteredByDomain[GOOGLE_DOMAIN]),
            clearCount = domains.size,
            inputExcludedFromResults = true,
            switchStable = true,
        )
    }

    private fun setDiagnosticsRuntimeFilterDomain(
        uiAutomation: UiAutomation,
        domain: String,
    ) {
        val text = setDiagnosticsRuntimeFilterText(
            uiAutomation = uiAutomation,
            expectedText = domain,
            description = "diagnostics runtime filter for $domain",
        )
        if (!text.equals(domain, ignoreCase = true)) {
            throw AssertionError(
                "diagnostics runtime filter did not retain the exact domain query: " +
                    "expected=$domain actual=$text",
            )
        }
    }

    private fun awaitNetPilotDiagnosticsForeground(
        uiAutomation: UiAutomation,
    ) {
        val deadline =
            SystemClock.elapsedRealtime() + DIAGNOSTICS_FOREGROUND_TRANSITION_TIMEOUT_MS
        var lastRoot = "none"
        while (SystemClock.elapsedRealtime() < deadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null) {
                lastRoot = describeRoot(root)
                if (root.packageName?.toString() == TARGET_PACKAGE) return
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "NetPilot did not regain the foreground before the diagnostics flow within " +
                "its bounded transition window; lastRoot=$lastRoot",
        )
    }

    private fun requireDiagnosticsFilterCleared(
        uiAutomation: UiAutomation,
        unfilteredDomains: List<String>,
    ): String {
        val filterText = setDiagnosticsRuntimeFilterText(
            uiAutomation = uiAutomation,
            expectedText = "",
            description = "cleared diagnostics runtime filter",
        )
        if (filterText.isNotEmpty()) {
            throw AssertionError(
                "diagnostics runtime filter rejected its exact clear transition: $filterText",
            )
        }
        return awaitUniqueDiagnosticsFilterSummary(
            uiAutomation = uiAutomation,
            expectedFilterText = "",
            description = "unfiltered diagnostics summary after exact clear",
        ) { text ->
            diagnosticsFilterSummaryQuery(text) in RUNTIME_FILTER_EMPTY_QUERY_LABELS &&
                (diagnosticsFilteredObservationCount(text) ?: 0L) >=
                unfilteredDomains.size.toLong()
        }
    }

    private fun setDiagnosticsRuntimeFilterText(
        uiAutomation: UiAutomation,
        expectedText: String,
        description: String,
    ): String {
        require(expectedText.length <= MAX_DIAGNOSTICS_FILTER_TEXT_LENGTH) {
            "$description exceeds the bounded diagnostics filter input length"
        }
        val deadline = SystemClock.elapsedRealtime() + DIAGNOSTICS_FILTER_TIMEOUT_MS
        var actionRequested = false
        var lastText = ""
        var lastRoot = "none"
        var lastScrollState = "not needed"
        var scrollAttempts = 0
        while (SystemClock.elapsedRealtime() < deadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null) {
                lastRoot = describeRoot(root)
                requireExpectedRootPackage(
                    root = root,
                    expectedPackage = TARGET_PACKAGE,
                    description = description,
                )
                throwIfFlutterTerminalOperationError(root, description)
                val filterNodes = findNodesByViewID(root, RUNTIME_FILTER_ID)
                if (filterNodes.size > 1) {
                    throw AssertionError(
                        "$description exposed ambiguous filter identifiers: " +
                            "id=$RUNTIME_FILTER_ID matches=${filterNodes.size}",
                    )
                }
                val filter = filterNodes.singleOrNull()
                if (filter != null) {
                    filter.performAction(
                        AccessibilityNodeInfo.AccessibilityAction.ACTION_SHOW_ON_SCREEN.id,
                    )
                    val exposesSetText = filter.actionList.any { action ->
                        action.id == AccessibilityNodeInfo.ACTION_SET_TEXT
                    }
                    if (filter.isEnabled && !exposesSetText) {
                        throw AssertionError(
                            "$description exact filter identifier does not expose " +
                                "ACTION_SET_TEXT",
                        )
                    }
                    if (filter.isEnabled && exposesSetText) {
                        lastText = filter.text?.toString().orEmpty()
                        if (actionRequested && lastText == expectedText) {
                            return lastText
                        }
                        if (!actionRequested) {
                            val arguments = Bundle().apply {
                                putCharSequence(
                                    AccessibilityNodeInfo
                                        .ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE,
                                    expectedText,
                                )
                            }
                            val accepted = filter.performAction(
                                AccessibilityNodeInfo.ACTION_SET_TEXT,
                                arguments,
                            )
                            if (!accepted) {
                                throw AssertionError(
                                    "$description exact ACTION_SET_TEXT was rejected",
                                )
                            }
                            actionRequested = true
                        }
                    }
                } else if (
                    scrollAttempts < MAX_DIAGNOSTICS_FILTER_SCROLL_ATTEMPTS
                ) {
                    lastScrollState = scrollExactDiagnosticsPage(
                        uiAutomation = uiAutomation,
                        root = root,
                        attempt = scrollAttempts,
                        description = description,
                        initialDirection = AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD,
                    )
                    scrollAttempts += 1
                }
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "$description did not settle through exact ACTION_SET_TEXT within the bounded " +
                "deadline; requested=$actionRequested expected=$expectedText actual=$lastText " +
                "lastRoot=$lastRoot lastScrollState=$lastScrollState",
        )
    }

    private fun awaitDiagnosticsFilteredDomainResult(
        uiAutomation: UiAutomation,
        domain: String,
    ): DiagnosticsFilteredDomainEvidence {
        val summaryText = awaitUniqueDiagnosticsFilterSummary(
            uiAutomation = uiAutomation,
            expectedFilterText = domain,
            description = "atomic diagnostics filter summary for $domain",
        ) { summary ->
            diagnosticsFilterSummaryQuery(summary)
                ?.equals(domain, ignoreCase = true) == true &&
                (diagnosticsFilteredObservationCount(summary) ?: 0L) > 0L
        }
        val observationHost = awaitDiagnosticsExactHostObservation(
            uiAutomation = uiAutomation,
            domain = domain,
        )
        val filteredObservationCount =
            requireNotNull(diagnosticsFilteredObservationCount(summaryText)) {
                "accepted diagnostics summary lost its filtered observation count"
            }
        require(filteredObservationCount > 0L) {
            "accepted diagnostics summary has no filtered observation for $domain"
        }
        require(observationHost.equals(domain, ignoreCase = true)) {
            "accepted diagnostics observation lost its exact host for $domain"
        }
        return DiagnosticsFilteredDomainEvidence(
            query = domain,
            resultTextSHA256 = sha256Hex("$summaryText\n$observationHost"),
            filteredObservationCount = filteredObservationCount,
        )
    }

    private fun diagnosticsFilteredObservationCount(text: String): Long? {
        val matches = RUNTIME_FILTER_RESULT_PATTERNS.flatMap { pattern ->
            pattern.findAll(text).toList()
        }
        if (matches.size > 1) {
            throw AssertionError(
                "diagnostics result subtree exposed ambiguous filtered observation counts: " +
                    matches.map { match -> match.value },
            )
        }
        return matches.singleOrNull()
            ?.groupValues
            ?.getOrNull(1)
            ?.toLongOrNull()
    }

    private fun diagnosticsFilterSummaryQuery(text: String): String? {
        val matches = RUNTIME_FILTER_QUERY_PATTERNS.flatMap { pattern ->
            pattern.findAll(text).toList()
        }
        if (matches.size > 1) {
            throw AssertionError(
                "diagnostics summary exposed ambiguous filter queries: " +
                    matches.map { match -> match.value },
            )
        }
        return matches.singleOrNull()
            ?.groupValues
            ?.getOrNull(1)
            ?.trim()
    }

    private fun awaitUniqueDiagnosticsFilterSummary(
        uiAutomation: UiAutomation,
        expectedFilterText: String,
        description: String,
        predicate: (String) -> Boolean,
    ): String {
        val deadline = SystemClock.elapsedRealtime() + DIAGNOSTICS_FILTER_TIMEOUT_MS
        var lastText = ""
        var lastRoot = "none"
        var lastScrollState = "not needed"
        var scrollAttempts = 0
        while (SystemClock.elapsedRealtime() < deadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null) {
                lastRoot = describeRoot(root)
                requireExpectedRootPackage(
                    root = root,
                    expectedPackage = TARGET_PACKAGE,
                    description = description,
                )
                throwIfFlutterTerminalOperationError(root, description)
                val filterNodes = findNodesByViewID(root, RUNTIME_FILTER_ID)
                if (filterNodes.size > 1) {
                    throw AssertionError(
                        "$description exposed ambiguous filter identifiers: " +
                            "id=$RUNTIME_FILTER_ID matches=${filterNodes.size}",
                    )
                }
                val expectedResultsID =
                    runtimeFilterResultsSemanticsID(expectedFilterText)
                val resultNodes = findNodesByViewID(root, expectedResultsID)
                if (resultNodes.size > 1) {
                    throw AssertionError(
                        "$description exposed ambiguous result identifiers: " +
                            "idSha256=${sha256Hex(expectedResultsID)} " +
                            "matches=${resultNodes.size}",
                    )
                }
                val results = resultNodes.singleOrNull()
                if (results != null) {
                    results.performAction(
                        AccessibilityNodeInfo.AccessibilityAction.ACTION_SHOW_ON_SCREEN.id,
                    )
                    if (
                        results.viewIdResourceName == RUNTIME_FILTER_ID ||
                        findNodesByViewID(results, RUNTIME_FILTER_ID).isNotEmpty()
                    ) {
                        throw AssertionError(
                            "$description result subtree contains its filter input; " +
                            "input text cannot be accepted as result evidence",
                        )
                    }
                    val summaryNodes =
                        findNodesByViewID(results, RUNTIME_FILTER_SUMMARY_ID)
                    if (summaryNodes.size > 1) {
                        throw AssertionError(
                            "$description exposed ambiguous summary identifiers: " +
                                "id=$RUNTIME_FILTER_SUMMARY_ID matches=${summaryNodes.size}",
                        )
                    }
                    val summary = summaryNodes.singleOrNull()
                    if (summary != null) {
                        summary.performAction(
                            AccessibilityNodeInfo.AccessibilityAction
                                .ACTION_SHOW_ON_SCREEN.id,
                        )
                        lastText = nodeOwnText(summary)
                    }
                    if (lastText.isNotBlank() && predicate(lastText)) {
                        return lastText
                    }
                }
                if (scrollAttempts < MAX_DIAGNOSTICS_FILTER_SCROLL_ATTEMPTS) {
                    lastScrollState = scrollExactDiagnosticsPage(
                        uiAutomation = uiAutomation,
                        root = root,
                        attempt = scrollAttempts,
                        description = description,
                    )
                    scrollAttempts += 1
                }
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "$description did not settle in the unique atomic summary within the bounded " +
                "deadline; lastQuery=${diagnosticsFilterSummaryQuery(lastText)} " +
                "lastObservationCount=${diagnosticsFilteredObservationCount(lastText)} " +
                "lastTextSha256=${sha256Hex(lastText)} " +
                "lastRoot=$lastRoot lastScrollState=$lastScrollState",
        )
    }

    private fun awaitDiagnosticsExactHostObservation(
        uiAutomation: UiAutomation,
        domain: String,
    ): String {
        val description = "exact diagnostics observation host for $domain"
        val deadline = SystemClock.elapsedRealtime() + DIAGNOSTICS_FILTER_TIMEOUT_MS
        var lastRoot = "none"
        var lastScrollState = "not attempted"
        var lastObservationCount = 0
        var lastResultScopedObservationCount = 0
        var lastObservationTextHashes = emptyList<String>()
        var lastObservationDiagnostics = emptyList<String>()
        var lastAtomicResultsTextLength = 0
        var lastAtomicResultsTextSHA256 = sha256Hex("")
        var scrollAttempts = 0
        while (SystemClock.elapsedRealtime() < deadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null) {
                lastRoot = describeRoot(root)
                requireExpectedRootPackage(
                    root = root,
                    expectedPackage = TARGET_PACKAGE,
                    description = description,
                )
                throwIfFlutterTerminalOperationError(root, description)
                val expectedResultsID = runtimeFilterResultsSemanticsID(domain)
                val resultNodes = findNodesByViewID(root, expectedResultsID)
                if (resultNodes.size > 1) {
                    throw AssertionError(
                        "$description exposed ambiguous result identifiers: " +
                            "idSha256=${sha256Hex(expectedResultsID)} " +
                            "matches=${resultNodes.size}",
                    )
                }
                val results = resultNodes.singleOrNull()
                if (results != null) {
                    if (findNodesByViewID(results, RUNTIME_FILTER_ID).isNotEmpty()) {
                        throw AssertionError(
                            "$description result subtree contains its filter input",
                        )
                    }
                    val atomicResultsText = nodeOwnText(results)
                    lastAtomicResultsTextLength = atomicResultsText.length
                    lastAtomicResultsTextSHA256 = sha256Hex(atomicResultsText)
                    val atomicExactHost = exactDiagnosticsDomainTokens(atomicResultsText)
                        .firstOrNull { token ->
                            token.equals(domain, ignoreCase = true)
                        }
                    if (atomicExactHost != null) {
                        results.performAction(
                            AccessibilityNodeInfo.AccessibilityAction
                                .ACTION_SHOW_ON_SCREEN.id,
                        )
                        return atomicExactHost
                    }
                    lastResultScopedObservationCount =
                        findRuntimeObservationNodes(results).size
                    val observations = findRuntimeObservationNodes(root)
                    val observationRefreshResults = observations.map { observation ->
                        observation.refresh()
                    }
                    val observationTexts = observations.map(::subtreeText)
                    lastObservationCount = observationTexts.size
                    lastObservationTextHashes =
                        observationTexts.map(::sha256Hex).distinct().take(8)
                    lastObservationDiagnostics = observations.mapIndexed { index, observation ->
                        val text = observationTexts[index]
                        val tokens = exactDiagnosticsDomainTokens(text)
                        val ownText = nodeOwnText(observation)
                        "index=$index" +
                            ",textLength=${text.length}" +
                            ",ownTextLength=${ownText.length}" +
                            ",childCount=${observation.childCount}" +
                            ",refreshSucceeded=${observationRefreshResults[index]}" +
                            ",containsExpectedDomain=${text.contains(domain, ignoreCase = true)}" +
                            ",hasExactDomainToken=${tokens.any { token ->
                                token.equals(domain, ignoreCase = true)
                            }}" +
                            ",tokenCount=${tokens.size}" +
                            ",tokenLengths=${tokens.map(String::length).take(16)}" +
                            ",tokenHashes=${tokens.map(::sha256Hex).distinct().take(16)}"
                    }
                    val exactHost = observationTexts.mapIndexedNotNull { index, text ->
                        exactDiagnosticsDomainTokens(text)
                            .firstOrNull { token ->
                                token.equals(domain, ignoreCase = true)
                            }
                            ?.let { token -> index to token }
                    }
                        .firstOrNull()
                    if (exactHost != null) {
                        observations[exactHost.first].performAction(
                            AccessibilityNodeInfo.AccessibilityAction
                                .ACTION_SHOW_ON_SCREEN.id,
                        )
                        return exactHost.second
                    }
                }
                if (scrollAttempts < MAX_DIAGNOSTICS_FILTER_SCROLL_ATTEMPTS) {
                    lastScrollState = scrollExactDiagnosticsPage(
                        uiAutomation = uiAutomation,
                        root = root,
                        attempt = scrollAttempts,
                        description = description,
                    )
                    scrollAttempts += 1
                }
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "$description did not become visible within the bounded deadline; " +
                "expectedDomainSha256=${sha256Hex(domain)} " +
                "lastObservationCount=$lastObservationCount " +
                "lastResultScopedObservationCount=$lastResultScopedObservationCount " +
                "lastObservationTextHashes=$lastObservationTextHashes " +
                "lastObservationDiagnostics=$lastObservationDiagnostics " +
                "lastAtomicResultsTextLength=$lastAtomicResultsTextLength " +
                "lastAtomicResultsTextSHA256=$lastAtomicResultsTextSHA256 " +
                "lastRoot=$lastRoot lastScrollState=$lastScrollState",
        )
    }

    private fun exactDiagnosticsDomainTokens(text: String): List<String> =
        DIAGNOSTICS_DOMAIN_TOKEN_SEPARATOR
            .split(text)
            .filter(String::isNotBlank)

    private fun runtimeFilterResultsSemanticsID(filterText: String): String {
        val canonical = "$RUNTIME_FILTER_MODE_ALL\u001f" +
            filterText.trim().lowercase(Locale.ROOT)
        return "$RUNTIME_FILTER_RESULTS_ID.${sha256Hex(canonical)}"
    }

    private fun findRuntimeObservationNodes(
        root: AccessibilityNodeInfo,
    ): List<AccessibilityNodeInfo> {
        val prefix = "$RUNTIME_FILTER_OBSERVATION_ID."
        val candidates = allNodes(root).filter { node ->
            node.viewIdResourceName?.startsWith(prefix) == true
        }
        val invalidIdentifiers = candidates.mapNotNull { node ->
            node.viewIdResourceName
        }.filterNot(RUNTIME_FILTER_OBSERVATION_ID_PATTERN::matches)
        if (invalidIdentifiers.isNotEmpty()) {
            throw AssertionError(
                "diagnostics observation subtree exposed malformed private identifiers: " +
                    invalidIdentifiers.map(::sha256Hex),
            )
        }
        val identifiers = candidates.mapNotNull { node -> node.viewIdResourceName }
        if (identifiers.toSet().size != identifiers.size) {
            throw AssertionError(
                "diagnostics observation subtree exposed duplicate private identifiers: " +
                    identifiers.groupingBy { identifier -> identifier }
                        .eachCount()
                        .filterValues { count -> count > 1 }
                        .values
                        .sorted(),
            )
        }
        return candidates
    }

    private fun scrollExactDiagnosticsPage(
        uiAutomation: UiAutomation,
        root: AccessibilityNodeInfo,
        attempt: Int,
        description: String,
        initialDirection: Int = AccessibilityNodeInfo.ACTION_SCROLL_FORWARD,
    ): String {
        require(attempt in 0 until MAX_DIAGNOSTICS_FILTER_SCROLL_ATTEMPTS)
        require(
            initialDirection == AccessibilityNodeInfo.ACTION_SCROLL_FORWARD ||
                initialDirection == AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD,
        )
        val scrollNodes = findNodesByViewID(root, DIAGNOSTICS_SCROLL_ID)
        if (scrollNodes.size > 1) {
            throw AssertionError(
                "$description exposed ambiguous diagnostics scroll identifiers: " +
                    "id=$DIAGNOSTICS_SCROLL_ID matches=${scrollNodes.size}",
            )
        }
        val scrollOwner = scrollNodes.singleOrNull()
            ?: return "exact diagnostics scroll owner missing"
        val fallbackDirection =
            if (initialDirection == AccessibilityNodeInfo.ACTION_SCROLL_FORWARD) {
                AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD
            } else {
                AccessibilityNodeInfo.ACTION_SCROLL_FORWARD
            }
        val direction =
            if (attempt < MAX_DIAGNOSTICS_FILTER_PRIMARY_SCROLL_ATTEMPTS) {
                initialDirection
            } else {
                fallbackDirection
            }
        val actionOwner = allNodes(scrollOwner)
            .filter { node ->
                node.actionList.any { action -> action.id == direction }
            }
            .maxByOrNull(::accessibilityNodeArea)
        if (actionOwner != null) {
            val accepted = actionOwner.performAction(direction)
            return "exact diagnostics scroll action=$direction attempt=$attempt accepted=$accepted"
        }

        val rootBounds = Rect().also(root::getBoundsInScreen)
        val visibleScrollBounds = Rect().also(scrollOwner::getBoundsInScreen)
        if (
            !visibleScrollBounds.intersect(rootBounds) ||
            visibleScrollBounds.width() <= 0 ||
            visibleScrollBounds.height() <= 0
        ) {
            return "exact diagnostics scroll owner has no visible bounds"
        }
        val verticalInset = maxOf(1, visibleScrollBounds.height() / 5)
        val upperY = visibleScrollBounds.top + verticalInset
        val lowerY = visibleScrollBounds.bottom - verticalInset
        if (lowerY <= upperY) {
            return "exact diagnostics scroll owner is too short for a bounded swipe"
        }
        val centerX = visibleScrollBounds.centerX()
        val startY = if (direction == AccessibilityNodeInfo.ACTION_SCROLL_FORWARD) {
            lowerY
        } else {
            upperY
        }
        val endY = if (direction == AccessibilityNodeInfo.ACTION_SCROLL_FORWARD) {
            upperY
        } else {
            lowerY
        }
        val accepted = injectExactDiagnosticsSwipe(
            uiAutomation = uiAutomation,
            centerX = centerX,
            startY = startY,
            endY = endY,
        )
        if (!accepted) {
            throw AssertionError(
                "$description exact diagnostics bounded swipe was rejected",
            )
        }
        return "exact diagnostics bounded swipe direction=$direction attempt=$attempt " +
            "bounds=$visibleScrollBounds"
    }

    private fun injectExactDiagnosticsSwipe(
        uiAutomation: UiAutomation,
        centerX: Int,
        startY: Int,
        endY: Int,
    ): Boolean {
        val downTime = SystemClock.uptimeMillis()
        fun inject(action: Int, eventTime: Long, y: Int): Boolean {
            val event = MotionEvent.obtain(
                downTime,
                eventTime,
                action,
                centerX.toFloat(),
                y.toFloat(),
                0,
            ).apply {
                source = InputDevice.SOURCE_TOUCHSCREEN
            }
            return try {
                uiAutomation.injectInputEvent(event, true)
            } finally {
                event.recycle()
            }
        }

        if (!inject(MotionEvent.ACTION_DOWN, downTime, startY)) return false
        for (step in 1..DIAGNOSTICS_SWIPE_STEPS) {
            SystemClock.sleep(
                DIAGNOSTICS_SWIPE_DURATION_MS.toLong() / DIAGNOSTICS_SWIPE_STEPS,
            )
            val eventTime = SystemClock.uptimeMillis()
            val y = startY + ((endY - startY) * step / DIAGNOSTICS_SWIPE_STEPS)
            val action = if (step == DIAGNOSTICS_SWIPE_STEPS) {
                MotionEvent.ACTION_UP
            } else {
                MotionEvent.ACTION_MOVE
            }
            if (!inject(action, eventTime, y)) {
                inject(MotionEvent.ACTION_CANCEL, SystemClock.uptimeMillis(), y)
                return false
            }
        }
        return true
    }

    private fun throwIfFlutterTerminalOperationError(
        root: AccessibilityNodeInfo,
        description: String,
    ) {
        val terminalErrors = findNodesByViewID(root, OPERATION_ERROR_ID)
        if (terminalErrors.size > 1) {
            throw AssertionError(
                "$description exposed ambiguous terminal operation errors: " +
                    "id=$OPERATION_ERROR_ID matches=${terminalErrors.size}",
            )
        }
        terminalErrors.singleOrNull()?.let { terminalError ->
            throw AssertionError(
                "$description failed before settling: " +
                    subtreeText(terminalError).take(500),
            )
        }
    }

    private fun requireExpectedRootPackage(
        root: AccessibilityNodeInfo,
        expectedPackage: String?,
        description: String,
    ) {
        if (expectedPackage == null) return
        val actualPackage = root.packageName?.toString().orEmpty()
        if (actualPackage != expectedPackage) {
            throw AssertionError(
                "$description lost its audited foreground package: " +
                    "expected=$expectedPackage actual=$actualPackage root=${describeRoot(root)}",
            )
        }
    }

    private fun hasExactDrainedRuntimeEvidenceCoverage(text: String): Boolean {
        val matches = RUNTIME_EVIDENCE_EXACT_COVERAGE_PATTERNS.flatMap { pattern ->
            pattern.findAll(text).toList()
        }
        if (matches.size > 1) {
            throw AssertionError(
                "Flutter runtime connection panel exposed ambiguous Core coverage: " +
                    matches.map { it.value },
            )
        }
        val match = matches.singleOrNull() ?: return false
        val values = match.groupValues
            .drop(1)
            .map(String::toLongOrNull)
        if (values.size != 2 || values.any { it == null }) {
            throw AssertionError(
                "invalid exact drained Core coverage counts: ${match.value}",
            )
        }
        val exactObservations = requireNotNull(values[0])
        val exactSamples = requireNotNull(values[1])
        return exactObservations >= 2L && exactSamples >= 0L
    }

    private fun waitForAppliedRunning(
        host: ProductionControlV1ConnectedTestClient,
        profileID: String,
    ): TunnelStatusResponse {
        val deadline = SystemClock.elapsedRealtime() + VPN_RUNNING_TIMEOUT_MS
        var status = host.tunnelStatus()
        while (SystemClock.elapsedRealtime() < deadline) {
            val apply = status.lifecycle.artifactApply
            if (
                status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING &&
                status.lifecycle.profileId == profileID &&
                status.runtime.hostRuntimeActive &&
                status.runtime.ingressActive &&
                status.runtime.controlEndpointActive &&
                status.runtime.hasMonitor() &&
                status.runtime.monitor.connectionState ==
                RuntimeMonitorConnectionState.RUNTIME_MONITOR_CONNECTION_STATE_CONNECTED &&
                apply.state == TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED &&
                apply.hasAppliedArtifact() &&
                apply.hasDesiredArtifact() &&
                apply.appliedArtifact == apply.desiredArtifact
            ) {
                return status
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
            status = host.tunnelStatus()
        }
        throw AssertionError("VPN did not reach exact applied running state: $status")
    }

    private fun waitForAwaitingAuthorization(
        host: ProductionControlV1ConnectedTestClient,
        profileID: String,
    ): TunnelStatusResponse {
        val deadline = SystemClock.elapsedRealtime() + VPN_RUNNING_TIMEOUT_MS
        var status = host.tunnelStatus()
        while (SystemClock.elapsedRealtime() < deadline) {
            val apply = status.lifecycle.artifactApply
            if (
                status.lifecycle.state ==
                TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_AWAITING_AUTHORIZATION &&
                status.lifecycle.profileId == profileID &&
                status.lifecycle.session.hasSession() &&
                !status.runtime.hostRuntimeActive &&
                !status.runtime.ingressActive &&
                !status.runtime.controlEndpointActive &&
                (
                    !status.runtime.hasMonitor() ||
                        status.runtime.monitor.connectionState ==
                        RuntimeMonitorConnectionState.RUNTIME_MONITOR_CONNECTION_STATE_STOPPED
                    ) &&
                apply.state ==
                TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_PENDING &&
                apply.hasDesiredArtifact() &&
                !apply.hasAppliedArtifact()
            ) {
                return status
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
            status = host.tunnelStatus()
        }
        throw AssertionError(
            "VPN did not reach exact awaiting-authorization state without a live runtime: $status",
        )
    }

    private fun waitForStopped(
        host: ProductionControlV1ConnectedTestClient,
    ): TunnelStatusResponse {
        val deadline = SystemClock.elapsedRealtime() + VPN_RUNNING_TIMEOUT_MS
        var status = host.tunnelStatus()
        while (SystemClock.elapsedRealtime() < deadline) {
            if (
                status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED &&
                !status.runtime.hostRuntimeActive &&
                !status.runtime.ingressActive &&
                !status.runtime.controlEndpointActive &&
                (
                    !status.runtime.hasMonitor() ||
                        status.runtime.monitor.connectionState ==
                        RuntimeMonitorConnectionState.RUNTIME_MONITOR_CONNECTION_STATE_STOPPED
                    )
            ) {
                return status
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
            status = host.tunnelStatus()
        }
        throw AssertionError("VPN did not settle stopped: $status")
    }

    private fun stopDurableVpnIfNeeded(host: ProductionControlV1ConnectedTestClient) {
        var status = runCatching { host.tunnelStatus() }.getOrNull()
        if (status == null || runtimeRequiresStop(status)) {
            host.stopTunnel()
        }
        val deadline = SystemClock.elapsedRealtime() + VPN_RUNNING_TIMEOUT_MS
        var lastReadFailure: Throwable? = null
        while (SystemClock.elapsedRealtime() < deadline) {
            runCatching { host.tunnelStatus() }
                .onSuccess { current ->
                    status = current
                    lastReadFailure = null
                    if (!runtimeRequiresStop(current)) return
                }
                .onFailure { failure -> lastReadFailure = failure }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "failure cleanup could not Stop the durable VPN: $status",
            lastReadFailure,
        )
    }

    private fun runtimeRequiresStop(status: TunnelStatusResponse): Boolean =
        status.lifecycle.state != TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED ||
            status.runtime.hostRuntimeActive ||
            status.runtime.ingressActive ||
            status.runtime.controlEndpointActive ||
            (
                status.runtime.hasMonitor() &&
                    status.runtime.monitor.connectionState !=
                    RuntimeMonitorConnectionState.RUNTIME_MONITOR_CONNECTION_STATE_STOPPED
                )

    private fun requireSessionCursor(
        status: TunnelStatusResponse,
        label: String,
    ): TunnelSessionCursor {
        assertTrue(
            "$label omitted its exact durable session cursor: $status",
            status.lifecycle.session.hasSession(),
        )
        return status.lifecycle.session.session
    }

    private fun assertExactSuccessor(
        label: String,
        previous: TunnelSessionCursor,
        successor: TunnelSessionCursor,
    ) {
        assertEquals(
            "$label did not advance generation exactly once",
            previous.ref.generation + 1L,
            successor.ref.generation,
        )
        assertEquals("$label successor must begin at revision 1", 1L, successor.revision)
        assertNotEquals("$label reused the prior opaque session", previous.ref.opaqueId, successor.ref.opaqueId)
        assertTrue("$label timestamp did not advance", successor.updatedUnixMs > previous.updatedUnixMs)
    }

    private fun readFlutterHeartbeat(context: Context): FlutterHeartbeatSnapshot {
        val prefs = context.getSharedPreferences(APP_PREFS, Context.MODE_PRIVATE)
        return FlutterHeartbeatSnapshot(
            sessionID = prefs.getString(FLUTTER_HEARTBEAT_SESSION_ID, "").orEmpty(),
            sequence = prefs.getLong(FLUTTER_HEARTBEAT_SEQUENCE, 0),
            tunnelStatus = prefs.getString(FLUTTER_HEARTBEAT_TUNNEL_STATUS, "").orEmpty(),
            busy = prefs.getBoolean(FLUTTER_HEARTBEAT_BUSY, true),
            lastAt = prefs.getLong(FLUTTER_HEARTBEAT_LAST_AT, 0),
        )
    }

    private fun waitForFlutterIdleHeartbeat(
        context: Context,
        expectedTunnelStatus: String,
        previous: FlutterHeartbeatSnapshot,
    ): FlutterHeartbeatSnapshot {
        val deadline = SystemClock.elapsedRealtime() + FLUTTER_HEARTBEAT_TIMEOUT_MS
        var heartbeat = readFlutterHeartbeat(context)
        while (SystemClock.elapsedRealtime() < deadline) {
            heartbeat = readFlutterHeartbeat(context)
            if (
                heartbeat.sessionID.isNotBlank() &&
                heartbeat.sessionID == previous.sessionID &&
                heartbeat.sequence > previous.sequence &&
                heartbeat.lastAt >= previous.lastAt &&
                heartbeat.tunnelStatus == expectedTunnelStatus &&
                !heartbeat.busy
            ) {
                return heartbeat
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "Flutter heartbeat did not settle status=$expectedTunnelStatus busy=false; " +
                "previous=$previous last=$heartbeat",
        )
    }

    private fun waitForFlutterHeartbeatSessionChange(
        context: Context,
        previous: FlutterHeartbeatSnapshot,
    ): FlutterHeartbeatSnapshot {
        val deadline = SystemClock.elapsedRealtime() + FLUTTER_HEARTBEAT_TIMEOUT_MS
        var heartbeat = readFlutterHeartbeat(context)
        while (SystemClock.elapsedRealtime() < deadline) {
            heartbeat = readFlutterHeartbeat(context)
            if (
                heartbeat.sessionID.isNotBlank() &&
                heartbeat.sessionID != previous.sessionID &&
                heartbeat.sequence > 0L &&
                heartbeat.lastAt > previous.lastAt
            ) {
                return heartbeat
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "separate Flutter task did not publish a new monotonic heartbeat session; " +
                "previous=$previous last=$heartbeat",
        )
    }

    private fun waitForFlutterIdleHeartbeatAllowingOneSessionReplacement(
        context: Context,
        expectedTunnelStatus: String,
        previous: FlutterHeartbeatSnapshot,
        allowSessionReplacement: Boolean,
    ): FlutterHeartbeatSnapshot {
        val deadline = SystemClock.elapsedRealtime() + FLUTTER_HEARTBEAT_TIMEOUT_MS
        var heartbeat = readFlutterHeartbeat(context)
        var replacementBaseline: FlutterHeartbeatSnapshot? = null
        while (SystemClock.elapsedRealtime() < deadline) {
            heartbeat = readFlutterHeartbeat(context)
            if (heartbeat.sessionID == previous.sessionID) {
                if (
                    heartbeat.sessionID.isNotBlank() &&
                    heartbeat.sequence > previous.sequence &&
                    heartbeat.lastAt >= previous.lastAt &&
                    heartbeat.tunnelStatus == expectedTunnelStatus &&
                    !heartbeat.busy
                ) {
                    return heartbeat
                }
            } else if (
                allowSessionReplacement &&
                heartbeat.sessionID.isNotBlank() &&
                heartbeat.sequence > 0L &&
                heartbeat.lastAt > previous.lastAt
            ) {
                val baseline = replacementBaseline
                if (baseline == null) {
                    replacementBaseline = heartbeat
                } else {
                    if (heartbeat.sessionID != baseline.sessionID) {
                        throw AssertionError(
                            "Flutter heartbeat replaced its session more than once while " +
                                "settling $expectedTunnelStatus; first=$baseline last=$heartbeat",
                        )
                    }
                    if (
                        heartbeat.sequence > baseline.sequence &&
                        heartbeat.lastAt >= baseline.lastAt &&
                        heartbeat.tunnelStatus == expectedTunnelStatus &&
                        !heartbeat.busy
                    ) {
                        return heartbeat
                    }
                }
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "Flutter heartbeat did not settle status=$expectedTunnelStatus across at most one " +
                "allowed session replacement; previous=$previous replacement=" +
                "$replacementBaseline last=$heartbeat",
        )
    }

    private fun diagnosticsExportReceipts(): List<AndroidActivityRequestReceipt> =
        AndroidNetpilotActivityRequestProcessRuntime.acquire()
            .broker
            .snapshot()
            .filter { receipt ->
                receipt.ref.operation == AndroidActivityRequestOperation.ExportDiagnostics
            }

    private fun profileFileReceipts(): List<AndroidActivityRequestReceipt> =
        AndroidNetpilotActivityRequestProcessRuntime.acquire()
            .broker
            .snapshot()
            .filter { receipt ->
                receipt.ref.operation == AndroidActivityRequestOperation.PickProfileFile
            }

    private fun profileFileReceiptLogicalIDs(): Set<String> =
        profileFileReceipts().mapTo(mutableSetOf()) { receipt ->
            receipt.ref.logicalID
        }

    private fun awaitExactDiagnosticsExportManifest(
        excludedLogicalIDs: Set<String>,
    ): DiagnosticsExportManifestReceipt {
        val deadline = SystemClock.elapsedRealtime() + DIAGNOSTICS_EXPORT_TIMEOUT_MS
        var last = diagnosticsExportReceipts()
        while (SystemClock.elapsedRealtime() < deadline) {
            last = diagnosticsExportReceipts()
            val candidates = last.filter { receipt ->
                receipt.ref.logicalID !in excludedLogicalIDs
            }
            if (candidates.size > 1) {
                throw AssertionError(
                    "one Flutter export produced multiple diagnostics manifests: " +
                        candidates.map { it.ref.logicalID to it.state },
                )
            }
            val receipt = candidates.singleOrNull()
            if (receipt == null) {
                SystemClock.sleep(POLL_INTERVAL_MS)
                continue
            }
            if (receipt.state != AndroidActivityRequestState.Pending) {
                throw AssertionError(
                    "Flutter diagnostics export terminalized before Save: " +
                        "state=${receipt.state} failure=${receipt.terminalFailure} " +
                        "outcome=${receipt.terminalOutcome}",
                )
            }
            val progress = receipt.diagnosticsExportProgress
            if (progress == null || !progress.ready) {
                SystemClock.sleep(POLL_INTERVAL_MS)
                continue
            }
            val manifest = progress.manifest
            assertTrue(
                "Flutter diagnostics export manifest filename is not the production .txt shape: " +
                    manifest.fileName,
                DIAGNOSTICS_EXPORT_FILE_NAME.matches(manifest.fileName),
            )
            return DiagnosticsExportManifestReceipt(
                logicalID = receipt.ref.logicalID,
                manifest = manifest,
                newReceiptCount = candidates.size,
            )
        }
        throw AssertionError(
            "Flutter diagnostics export did not expose one ready immutable manifest: $last",
        )
    }

    private fun awaitCompletedProfileFileSelection(
        excludedLogicalIDs: Set<String>,
        expectedSourceName: String,
        expectedContentSHA256: String,
        expectedContentBytes: Long,
    ): AndroidActivityRequestReceipt {
        val deadline = SystemClock.elapsedRealtime() + PROFILE_FILE_RECEIPT_TIMEOUT_MS
        var last = profileFileReceipts()
        while (SystemClock.elapsedRealtime() < deadline) {
            last = profileFileReceipts()
            val candidates = last.filter { receipt ->
                receipt.ref.logicalID !in excludedLogicalIDs
            }
            if (candidates.size > 1) {
                throw AssertionError(
                    "one Flutter picker action produced multiple OP211 receipts: " +
                        candidates.map { it.ref.logicalID to it.state },
                )
            }
            val receipt = candidates.singleOrNull()
            if (receipt == null || receipt.state == AndroidActivityRequestState.Pending) {
                SystemClock.sleep(POLL_INTERVAL_MS)
                continue
            }
            if (receipt.state != AndroidActivityRequestState.Completed) {
                throw AssertionError(
                    "Flutter picker OP211 terminalized as ${receipt.state}: " +
                        "failure=${receipt.terminalFailure} outcome=${receipt.terminalOutcome}",
                )
            }
            val outcome = receipt.terminalOutcome as?
                AndroidActivityRequestTerminalOutcome.ProfileFile
                ?: throw AssertionError(
                    "completed Flutter picker OP211 lacks a typed ProfileFile outcome: " +
                        receipt.terminalOutcome,
                )
            assertEquals(
                "system picker returned a different document display name",
                expectedSourceName,
                outcome.result.sourceName,
            )
            val descriptor = outcome.result.contentLease.descriptor
            assertTrue(
                "completed Flutter picker OP211 lacks content-size evidence",
                descriptor.hasContentSizeBytes(),
            )
            assertEquals(
                "system picker returned different document bytes",
                expectedContentBytes,
                descriptor.contentSizeBytes,
            )
            assertTrue(
                "completed Flutter picker OP211 lacks content-hash evidence",
                descriptor.hasContentSha256(),
            )
            assertEquals(
                "system picker returned a different document fingerprint",
                expectedContentSHA256,
                descriptor.contentSha256,
            )
            return receipt
        }
        throw AssertionError(
            "Flutter picker OP211 did not complete with one exact file receipt; " +
                "excluded=$excludedLogicalIDs last=$last",
        )
    }

    private fun awaitCompletedDiagnosticsExport(
        uiAutomation: UiAutomation,
        systemPickerPackage: String,
        productionFileName: String,
        expectedLogicalID: String,
        excludedLogicalIDs: Set<String>,
    ): AndroidActivityRequestReceipt {
        val deadline = SystemClock.elapsedRealtime() + DIAGNOSTICS_EXPORT_TIMEOUT_MS
        val postSaveStartedAt = SystemClock.elapsedRealtime()
        var last = diagnosticsExportReceipts()
        while (SystemClock.elapsedRealtime() < deadline) {
            last = diagnosticsExportReceipts()
            val candidates = last.filter { receipt ->
                receipt.ref.logicalID !in excludedLogicalIDs
            }
            if (candidates.size > 1) {
                throw AssertionError(
                    "one Flutter export produced multiple Activity requests while awaiting " +
                        "completion: ${candidates.map { it.ref.logicalID to it.state }}",
                )
            }
            val receipt = candidates.singleOrNull()
            if (receipt == null) {
                SystemClock.sleep(POLL_INTERVAL_MS)
                continue
            }
            if (receipt.ref.logicalID != expectedLogicalID) {
                throw AssertionError(
                    "Flutter diagnostics export completion switched Activity request identity: " +
                        "expected=$expectedLogicalID actual=${receipt.ref.logicalID}",
                )
            }
            if (receipt.state == AndroidActivityRequestState.Pending) {
                failIfPostSavePickerBlocked(
                    uiAutomation = uiAutomation,
                    systemPickerPackage = systemPickerPackage,
                    productionFileName = productionFileName,
                    postSaveStartedAt = postSaveStartedAt,
                )
                SystemClock.sleep(POLL_INTERVAL_MS)
                continue
            }
            if (
                receipt.state == AndroidActivityRequestState.Completed &&
                receipt.terminalOutcome is
                AndroidActivityRequestTerminalOutcome.DiagnosticsExport
            ) {
                awaitActivePackage(
                    uiAutomation = uiAutomation,
                    expectedPackage = TARGET_PACKAGE,
                    description = "NetPilot after completed diagnostics export",
                )
                return receipt
            }
            throw AssertionError(
                "Flutter diagnostics export terminalized as ${receipt.state}: " +
                    "failure=${receipt.terminalFailure} outcome=${receipt.terminalOutcome}",
            )
        }
        throw AssertionError(
            "Flutter diagnostics export $expectedLogicalID did not complete: $last",
        )
    }

    private fun failIfPostSavePickerBlocked(
        uiAutomation: UiAutomation,
        systemPickerPackage: String,
        productionFileName: String,
        postSaveStartedAt: Long,
    ) {
        val root = uiAutomation.rootInActiveWindow ?: return
        if (root.packageName?.toString() != systemPickerPackage) return
        val nodes = allNodes(root)
        val collisionSignals = nodes.filter { node ->
            node.isEnabled &&
                (
                    node.text?.toString() in DOCUMENT_OVERWRITE_LABELS ||
                        node.contentDescription?.toString() in DOCUMENT_OVERWRITE_LABELS
                    )
        }
        if (collisionSignals.isNotEmpty()) {
            throw AssertionError(
                "system picker exposed an overwrite/collision state after diagnostics Save: " +
                    collisionSignals.map {
                        Triple(it.viewIdResourceName, it.text, it.contentDescription)
                    },
            )
        }
        if (
            SystemClock.elapsedRealtime() - postSaveStartedAt <
            POST_SAVE_PICKER_STALL_TIMEOUT_MS
        ) {
            return
        }
        val visibleFileName = if (systemPickerPackage == COLOROS_SYSTEM_PICKER_PACKAGE) {
            productionFileName.removeSuffix(DIAGNOSTICS_EXPORT_FILE_NAME_SUFFIX)
        } else {
            productionFileName
        }
        val exactTitleStillVisible = nodes.any { node ->
            (
                node.isEditable ||
                    node.className?.toString() == "android.widget.EditText"
                ) &&
                node.text?.toString() == visibleFileName
        }
        throw AssertionError(
            "system picker remained active after diagnostics Save instead of completing the " +
                "exact Activity request; package=$systemPickerPackage " +
                "exactTitleStillVisible=$exactTitleStillVisible root=${describeRoot(root)}",
        )
    }

    private fun assertExportBoundToFinalStoppedSession(
        report: String,
        profileID: String,
        finalStopped: TunnelStatusResponse,
        secondRunning: TunnelStatusResponse,
    ) {
        val finalCursor = requireSessionCursor(finalStopped, "final stopped export owner")
        val secondArtifact = secondRunning.lifecycle.artifactApply.appliedArtifact
        assertTrue("diagnostics export omitted its document header", report.startsWith("NetPilot diagnostics\n"))
        assertTrue(
            "diagnostics export did not preserve the explicitly selected full evidence level",
            report.contains(
                "\ndiagnostics_export_evidence_level=$DIAGNOSTICS_EXPORT_FULL_EVIDENCE_LEVEL\n",
            ),
        )
        assertTrue("diagnostics export is not bound to this application", report.contains("application_id=$TARGET_PACKAGE"))
        assertTrue("diagnostics export did not capture final stopped state", report.contains("\nstatus=stopped\n"))
        assertTrue(
            "diagnostics export omitted the final stopped session generation",
            report.contains("\ntunnel_session_generation=${finalCursor.ref.generation}\n"),
        )
        assertTrue(
            "diagnostics export omitted the final stopped session revision",
            report.contains("\ntunnel_session_revision=${finalCursor.revision}\n"),
        )
        assertTrue(
            "diagnostics export changed the selected profile identity",
            report.contains("\nprofile_id=$profileID\n"),
        )
        assertFalse(
            "post-Stop export falsely claims that a profile still owns an active tunnel",
            report.contains("\ntunnel_profile_id="),
        )
        assertTrue(
            "post-Stop export must state that historical evidence is not an exact active owner",
            report.contains("\nruntime_evidence_scope=profile_history_unscoped\n") &&
                report.contains("\nruntime_evidence_scope_exact_session_ref=false\n"),
        )
        assertFalse(
            "post-Stop export falsely claims that the prior running artifact remains applied",
            report.contains(
                "\napplied_artifact_config_sha256=${secondArtifact.configSha256}\n",
            ),
        )
        val excluded = Regex(
            "(?m)^runtime_observations_excluded_outside_session=([1-9][0-9]*)$",
        ).find(report)?.groupValues?.get(1)?.toIntOrNull()
        assertTrue(
            "post-Stop export did not account for historical browser observations outside " +
                "the inactive owner",
            excluded != null && excluded >= 4,
        )
    }

    private fun reportStage(
        instrumentation: android.app.Instrumentation,
        stage: String,
        values: Map<String, String> = emptyMap(),
    ) {
        instrumentation.sendStatus(
            STAGE_STATUS_CODE,
            Bundle().apply {
                putString(STAGE_STATUS_KEY, stage)
                values.forEach { (key, value) ->
                    putString("$STAGE_VALUE_PREFIX$key", value.take(MAX_STAGE_VALUE_LENGTH))
                }
            },
        )
    }

    private fun statusEvidence(status: TunnelStatusResponse): Map<String, String> {
        val cursor = status.lifecycle.session.takeIf { it.hasSession() }?.session
        val artifact = status.lifecycle.artifactApply
            .takeIf { it.hasAppliedArtifact() }
            ?.appliedArtifact
        return buildMap {
            put("lifecycle", status.lifecycle.state.name)
            cursor?.let {
                put("session_generation", it.ref.generation.toString())
                put("session_revision", it.revision.toString())
                put("session_identity_sha256", sessionFingerprint(it))
            }
            artifact?.let {
                put("artifact_sha256", it.configSha256)
                put(
                    "artifact_source_state",
                    "${it.sourceStateVersion.lineage}:${it.sourceStateVersion.generation}",
                )
            }
        }
    }

    private fun observationEvidence(
        running: TunnelStatusResponse,
        progress: BrowserObservationProgressEvidence,
        browserDomain: String,
        destinationPort: Int,
    ): Map<String, String> {
        val observation = progress.observation
        val cursor = requireSessionCursor(running, "browser observation evidence")
        val artifact = running.lifecycle.artifactApply.appliedArtifact
        val uploadDeltaBytes = observation.uploadBytes - progress.baselineUploadBytes
        val provenanceSHA256 = sha256Hex(observation.provenance.toByteArray())
        val endpoint = requireNotNull(
            AndroidRuntimeDestinationEndpointParser.parse(observation.destination),
        ) { "accepted runtime observation lost its canonical destination endpoint" }
        assertEquals(
            "accepted runtime observation destination port changed",
            destinationPort,
            endpoint.port,
        )
        assertTrue(
            "accepted runtime observation host changed from its browser domain",
            observationMatchesDomain(observation, browserDomain),
        )
        return statusEvidence(running) + mapOf(
            "browser_domain" to browserDomain,
            "browser_request_fingerprint" to progress.requestFingerprint,
            "observation_id_sha256" to sha256Hex(observation.id),
            "observation_host" to observation.host,
            "observation_destination" to observation.destination,
            "observation_destination_port" to endpoint.port.toString(),
            "observation_created_unix_seconds" to
                observation.createdUnixSeconds.toString(),
            "observation_observed_unix_seconds" to
                observation.observedUnixSeconds.toString(),
            "observation_request_started_unix_seconds" to
                progress.requestStartedUnixSeconds.toString(),
            "observation_progress_kind" to progress.kind,
            "observation_baseline_created_unix_seconds" to
                progress.baselineCreatedUnixSeconds.toString(),
            "observation_baseline_observed_unix_seconds" to
                progress.baselineObservedUnixSeconds.toString(),
            "observation_baseline_upload_bytes" to
                progress.baselineUploadBytes.toString(),
            "observation_upload_bytes" to observation.uploadBytes.toString(),
            "observation_upload_delta_bytes" to uploadDeltaBytes.toString(),
            "observation_baseline_download_bytes" to
                progress.baselineDownloadBytes.toString(),
            "observation_download_delta_bytes" to
                progress.downloadDeltaBytes.toString(),
            "observation_download_bytes" to observation.downloadBytes.toString(),
            "observation_progress_witness_sha256" to sha256Hex(
                listOf(
                    progress.requestFingerprint,
                    sessionFingerprint(cursor),
                    artifact.configSha256,
                    provenanceSHA256,
                    observation.id,
                    observation.provenance.producer.opaqueId,
                    observation.provenance.producer.generation.toString(),
                    progress.kind,
                    observation.createdUnixSeconds.toString(),
                    progress.requestStartedUnixSeconds.toString(),
                    progress.baselineCreatedUnixSeconds.toString(),
                    progress.baselineObservedUnixSeconds.toString(),
                    observation.observedUnixSeconds.toString(),
                    progress.baselineUploadBytes.toString(),
                    observation.uploadBytes.toString(),
                    uploadDeltaBytes.toString(),
                    progress.baselineDownloadBytes.toString(),
                    observation.downloadBytes.toString(),
                    progress.downloadDeltaBytes.toString(),
                ).joinToString("\u0000"),
            ),
            "observation_suspect" to observation.suspect.toString(),
            "observation_reason_empty" to observation.reason.isBlank().toString(),
            "producer_kind" to observation.provenance.producer.kind.name,
            "producer_generation" to observation.provenance.producer.generation.toString(),
            "observation_provenance_sha256" to provenanceSHA256,
            "producer_identity_sha256" to sha256Hex(
                "${observation.provenance.producer.opaqueId}:" +
                    observation.provenance.producer.generation,
            ),
        )
    }

    private fun sessionFingerprint(cursor: TunnelSessionCursor): String = sha256Hex(
        "${cursor.ref.opaqueId}:${cursor.ref.generation}:${cursor.revision}:${cursor.updatedUnixMs}",
    )

    private fun awaitActivePackage(
        uiAutomation: UiAutomation,
        expectedPackage: String,
        description: String,
    ) {
        val deadline = SystemClock.elapsedRealtime() + EXTERNAL_ACTIVITY_TIMEOUT_MS
        var last = "none"
        while (SystemClock.elapsedRealtime() < deadline) {
            val root = uiAutomation.rootInActiveWindow
            if (root != null) {
                last = describeRoot(root)
                if (root.packageName?.toString() == expectedPackage) return
            }
            SystemClock.sleep(POLL_INTERVAL_MS)
        }
        throw AssertionError(
            "$description did not become the active accessibility package " +
                "$expectedPackage; last=$last",
        )
    }

    private fun clickableSelfOrDescendants(
        root: AccessibilityNodeInfo,
    ): List<AccessibilityNodeInfo> =
        allNodes(root, includeRoot = true).filter { node ->
            node.isEnabled &&
                node.isClickable &&
                node.actionList.any { action ->
                    action.id == AccessibilityNodeInfo.ACTION_CLICK
                }
        }

    private fun uniqueClickableActionOrNull(
        actions: List<AccessibilityNodeInfo>,
        description: String,
    ): AccessibilityNodeInfo? {
        if (actions.size > 1) {
            throw AssertionError(
                "$description exposed ambiguous enabled clickable roots or descendants; " +
                    "count=${actions.size}",
            )
        }
        return actions.singleOrNull()
    }

    private fun hasAncestorResourceID(
        node: AccessibilityNodeInfo,
        resourceID: String,
    ): Boolean = ancestorWithResourceID(node.parent, resourceID) != null

    private fun ancestorWithResourceID(
        node: AccessibilityNodeInfo?,
        resourceID: String,
    ): AccessibilityNodeInfo? {
        var ancestor = node
        repeat(MAX_ANCESTOR_DEPTH) {
            val current = ancestor ?: return null
            if (current.viewIdResourceName == resourceID) return current
            ancestor = current.parent
        }
        return null
    }

    private fun tapExactAccessibilityNode(
        uiAutomation: UiAutomation,
        root: AccessibilityNodeInfo,
        node: AccessibilityNodeInfo,
        label: String,
    ): Boolean {
        val rootBounds = Rect().also(root::getBoundsInScreen)
        val targetBounds = Rect().also(node::getBoundsInScreen)
        val x = targetBounds.centerX()
        val y = targetBounds.centerY()
        require(
            targetBounds.width() > 0 &&
                targetBounds.height() > 0 &&
                rootBounds.contains(x, y),
        ) { "$label is outside the audited active window" }
        val output = executeUiAutomationShellCommand(
            uiAutomation = uiAutomation,
            command = "input tap $x $y",
        )
        assertFalse("$label shell tap failed: $output", output.contains("Error:"))
        return true
    }

    private fun clickableSelfOrAncestor(node: AccessibilityNodeInfo): AccessibilityNodeInfo? {
        var current: AccessibilityNodeInfo? = node
        repeat(MAX_ANCESTOR_DEPTH) {
            val candidate = current ?: return null
            if (
                candidate.isEnabled &&
                candidate.isClickable &&
                candidate.actionList.any { action ->
                    action.id == AccessibilityNodeInfo.ACTION_CLICK
                }
            ) {
                return candidate
            }
            current = candidate.parent
        }
        return null
    }

    private fun findNodesByViewID(
        root: AccessibilityNodeInfo,
        viewID: String,
    ): List<AccessibilityNodeInfo> {
        val reported = runCatching {
            root.findAccessibilityNodeInfosByViewId(viewID)
        }.getOrDefault(emptyList())
        if (reported.isNotEmpty()) return reported
        return allNodes(root).filter { node -> node.viewIdResourceName == viewID }
    }

    private fun allNodes(
        root: AccessibilityNodeInfo,
        includeRoot: Boolean = true,
    ): List<AccessibilityNodeInfo> {
        val nodes = mutableListOf<AccessibilityNodeInfo>()
        val queue = ArrayDeque<AccessibilityNodeInfo>()
        if (includeRoot) {
            queue.add(root)
        } else {
            for (index in 0 until root.childCount) {
                root.getChild(index)?.let(queue::addLast)
            }
        }
        while (queue.isNotEmpty()) {
            val node = queue.removeFirst()
            nodes += node
            for (index in 0 until node.childCount) {
                node.getChild(index)?.let(queue::addLast)
            }
        }
        return nodes
    }

    private fun scrollOne(
        root: AccessibilityNodeInfo,
        action: Int,
    ): Boolean = allNodes(root)
        .firstOrNull { node ->
            node.isScrollable && node.actionList.any { available -> available.id == action }
        }
        ?.performAction(action)
        ?: false

    private fun subtreeText(root: AccessibilityNodeInfo): String = allNodes(root)
        .flatMap { node ->
            listOfNotNull(
                node.text?.toString(),
                node.contentDescription?.toString(),
            )
        }
        .distinct()
        .joinToString("\n")

    private fun nodeOwnText(node: AccessibilityNodeInfo): String =
        listOfNotNull(
            node.text?.toString(),
            node.contentDescription?.toString(),
        )
            .distinct()
            .joinToString("\n")

    private fun accessibilityNodeArea(node: AccessibilityNodeInfo): Long {
        val bounds = Rect()
        node.getBoundsInScreen(bounds)
        return bounds.width().toLong() * bounds.height().toLong()
    }

    private fun describeRoot(root: AccessibilityNodeInfo): String =
        "package=${root.packageName} class=${root.className} " +
            "nodes=${allNodes(root).size}"

    private fun sha256Fingerprint(bytes: ByteArray): String = "sha256:${sha256Hex(bytes)}"

    private fun sha256Hex(value: String): String = sha256Hex(value.toByteArray(Charsets.UTF_8))

    private fun sha256Hex(bytes: ByteArray): String =
        MessageDigest.getInstance("SHA-256")
            .digest(bytes)
            .joinToString("") { byte ->
                (byte.toInt() and 0xff).toString(16).padStart(2, '0')
            }

    private data class ExportDocumentSelection(
        val systemPickerPackage: String,
        val fileName: String,
        val visibleFileName: String,
        val systemPickerFlow: String,
        val locationClickCount: Int,
        val hiddenExtensionPolicy: String,
        val saveClickCount: Int,
    )

    private data class DiagnosticsExportManifestReceipt(
        val logicalID: String,
        val manifest: AndroidActivityDiagnosticsExportManifest,
        val newReceiptCount: Int,
    )

    private data class DiagnosticsFilteredDomainEvidence(
        val query: String,
        val resultTextSHA256: String,
        val filteredObservationCount: Long,
    )

    private data class DiagnosticsFilterEvidence(
        val baidu: DiagnosticsFilteredDomainEvidence,
        val google: DiagnosticsFilteredDomainEvidence,
        val clearCount: Int,
        val inputExcludedFromResults: Boolean,
        val switchStable: Boolean,
    ) {
        fun stageEvidence(): Map<String, String> {
            require(baidu.query == BAIDU_DOMAIN)
            require(google.query == GOOGLE_DOMAIN)
            require(baidu.resultTextSHA256 != google.resultTextSHA256) {
                "diagnostics filtered Baidu and Google result subtrees are indistinguishable"
            }
            return mapOf(
                "diagnostics_filter_action" to "ACTION_SET_TEXT",
                "diagnostics_filter_input_semantics_id" to RUNTIME_FILTER_ID,
                "diagnostics_filter_results_semantics_id" to
                    RUNTIME_FILTER_RESULTS_ID,
                "diagnostics_filter_summary_semantics_id" to
                    RUNTIME_FILTER_SUMMARY_ID,
                "diagnostics_filter_observation_semantics_id" to
                    RUNTIME_FILTER_OBSERVATION_ID,
                "diagnostics_filter_baidu_query" to baidu.query,
                "diagnostics_filter_baidu_result_visible" to "true",
                "diagnostics_filter_baidu_exact_host_visible" to "true",
                "diagnostics_filter_baidu_result_sha256" to baidu.resultTextSHA256,
                "diagnostics_filter_baidu_observation_count" to
                    baidu.filteredObservationCount.toString(),
                "diagnostics_filter_google_query" to google.query,
                "diagnostics_filter_google_result_visible" to "true",
                "diagnostics_filter_google_exact_host_visible" to "true",
                "diagnostics_filter_google_result_sha256" to google.resultTextSHA256,
                "diagnostics_filter_google_observation_count" to
                    google.filteredObservationCount.toString(),
                "diagnostics_filter_input_excluded_from_results" to
                    inputExcludedFromResults.toString(),
                "diagnostics_filter_clear_count" to clearCount.toString(),
                "diagnostics_filter_switch_stable" to switchStable.toString(),
            )
        }
    }

    private data class AuditedSystemPickerRoot(
        val root: AccessibilityNodeInfo,
        val packageName: String,
        val activityName: String,
    )

    private data class BrowserPageRenderEvidence(
        val browserPackage: String,
        val siteFeatureMarker: String,
        val accessibilitySha256: String,
        val requestMarkerVisible: Boolean,
        val locationPromptDismissed: Boolean,
        val xiaomiNavigationRetried: Boolean,
    )

    private data class BrowserPageErrorEvidence(
        val marker: String,
        val accessibilitySha256: String,
    )

    private data class BrowserResolverCandidate(
        val packageName: String,
        val labels: Set<String>,
    )

    private data class BrowserLaunchPlan(
        val browserPackage: String,
        val browserLabels: Set<String>,
        val route: String,
        val resolverPackage: String,
        val resolverClass: String,
    )

    private data class BrowserLaunchEvidence(
        val browserPackage: String,
        val route: String,
        val chooserAction: String,
        val chooserPersistence: String,
        val resolverIdentitySHA256: String,
        val targetLabelSHA256: String,
        val justOnceLabelSHA256: String,
    ) {
        fun stageEvidence(): Map<String, String> = mapOf(
            "browser_launch_route" to route,
            "browser_chooser_action" to chooserAction,
            "browser_chooser_persistence" to chooserPersistence,
            "browser_resolver_identity_sha256" to resolverIdentitySHA256,
            "browser_chooser_target_label_sha256" to targetLabelSHA256,
            "browser_chooser_just_once_label_sha256" to justOnceLabelSHA256,
        )
    }

    private data class BrowserSearchRequest(
        val uri: Uri,
        val requestMarker: String,
        val requestFingerprint: String,
    )

    private data class BrowserObservationIdentity(
        val id: String,
        val producerOpaqueID: String,
        val producerGeneration: Long,
    )

    private data class BrowserObservationProgress(
        val kind: String,
        val baselineCreatedUnixSeconds: Long,
        val baselineObservedUnixSeconds: Long,
        val baselineUploadBytes: Long,
        val baselineDownloadBytes: Long,
        val downloadDeltaBytes: Long,
    )

    private data class BrowserObservationProgressEvidence(
        val observation: RuntimeObservation,
        val requestFingerprint: String,
        val requestStartedUnixSeconds: Long,
        val kind: String,
        val baselineCreatedUnixSeconds: Long,
        val baselineObservedUnixSeconds: Long,
        val baselineUploadBytes: Long,
        val baselineDownloadBytes: Long,
        val downloadDeltaBytes: Long,
    )

    private data class FlutterHeartbeatSnapshot(
        val sessionID: String,
        val sequence: Long,
        val tunnelStatus: String,
        val busy: Boolean,
        val lastAt: Long,
    )

    private data class PickerHandlerComponent(
        val packageName: String,
        val activityName: String,
        val enabled: Boolean,
        val applicationEnabled: Boolean,
        val exported: Boolean,
    )

    private companion object {
        const val ARG_FULL_UI_JOURNEY = "netpilotFullPhysicalUiJourney"
        const val DART_ENTRYPOINT_ARGS_EXTRA = "dart_entrypoint_args"
        const val UI_HEARTBEAT_ARGUMENT = "netpilot-ui-heartbeat"
        const val HEARTBEAT_SHELL_EXTRA = "--esal $DART_ENTRYPOINT_ARGS_EXTRA $UI_HEARTBEAT_ARGUMENT"
        const val ARG_REFERENCE_API29 = "netpilotFullPhysicalUiReferenceApi29"
        const val ARG_REFERENCE_API29_FILE_NAME =
            "netpilotFullPhysicalUiReferenceApi29FileName"
        const val ARG_YAML_SHA256 = "netpilotFullUiYamlSha256"
        const val ARG_YAML_BYTES = "netpilotFullUiYamlBytes"
        const val PRIVATE_YAML_ASSET = "clash-meta-android.yaml"
        val REFERENCE_API29_FILE_NAME =
            Regex("[A-Za-z0-9][A-Za-z0-9._-]{0,194}\\.(yaml|yml)\\.txt")
        const val TARGET_PACKAGE = "app.netpilot.android"
        const val BAIDU_DOMAIN = "www.baidu.com"
        const val GOOGLE_DOMAIN = "www.google.com"
        const val BAIDU_SEARCH_PATH = "/s"
        const val GOOGLE_SEARCH_PATH = "/search"
        const val BAIDU_SEARCH_QUERY_PARAMETER = "wd"
        const val GOOGLE_SEARCH_QUERY_PARAMETER = "q"
        const val WEB_CONTENT_CLASS_NAME = "android.webkit.WebView"
        const val HTTPS_PORT = 443
        const val BROWSER_OBSERVATION_PROGRESS_NEW_IDENTITY = "new_identity"
        const val BROWSER_OBSERVATION_PROGRESS_EXISTING_IDENTITY_DOWNLOAD =
            "existing_identity_download_progress"
        const val BROWSER_LAUNCH_ROUTE_DIRECT_DEFAULT = "direct_default"
        const val BROWSER_LAUNCH_ROUTE_SYSTEM_RESOLVER_JUST_ONCE =
            "system_resolver_just_once"
        const val BROWSER_CHOOSER_ACTION_NOT_REQUIRED = "not_required"
        const val BROWSER_CHOOSER_ACTION_LABEL_THEN_JUST_ONCE =
            "app_label_then_just_once"
        const val BROWSER_CHOOSER_PERSISTENCE_EXISTING_DEFAULT =
            "existing_default_unchanged"
        const val BROWSER_CHOOSER_PERSISTENCE_RESOLVER_UNCHANGED =
            "resolver_component_unchanged"
        const val BROWSER_CHOOSER_EVIDENCE_NONE = "none"
        const val COLOROS_SYSTEM_PICKER_PACKAGE = "com.coloros.filemanager"
        const val COLOROS_SYSTEM_PICKER_ACTIVITY =
            "com.oplus.filemanager.picker.PickerActivity"
        const val COLOROS_SEARCH_BUTTON_RESOURCE_ID =
            "com.coloros.filemanager:id/action_search"
        const val COLOROS_SEARCH_BUTTON_CONTENT_DESCRIPTION = "搜索"
        const val COLOROS_SEARCH_ALL_FILES_TAB_CONTENT_DESCRIPTION = "全部"
        const val COLOROS_SEARCH_ARCHIVE_TAB_CONTENT_DESCRIPTION = "压缩包"
        const val COLOROS_SEARCH_FIELD_RESOURCE_ID =
            "com.coloros.filemanager:id/search_src_text"
        const val COLOROS_SEARCH_RESULT_TITLE_RESOURCE_ID =
            "com.coloros.filemanager:id/file_list_item_title"
        const val COLOROS_SEARCH_FIELD_CLASS_NAME = "android.widget.EditText"
        const val COLOROS_SEARCH_FIELD_HINT = "搜索文件"
        const val COLOROS_SEARCH_MAX_TEXT_LENGTH = 50
        const val COLOROS_SAVE_LOCATION_TITLE = "选择保存位置"
        const val COLOROS_ALL_FILES_LABEL = "全部文件"
        const val COLOROS_CANCEL_LABEL = "取消"
        const val COLOROS_SAVE_LABEL = "保存"
        const val COLOROS_SAVE_LOCATION_PANEL_RESOURCE_ID =
            "com.coloros.filemanager:id/first_panel_container"
        const val COLOROS_SAVE_LOCATION_CANCEL_RESOURCE_ID =
            "com.coloros.filemanager:id/action_cancel"
        const val COLOROS_SAVE_LOCATION_ENTRY_RESOURCE_ID =
            "com.coloros.filemanager:id/item_container"
        const val COLOROS_SAVE_LOCATION_ENTRY_TITLE_RESOURCE_ID =
            "com.coloros.filemanager:id/item_title"
        const val COLOROS_EXPORT_FILE_NAME_RESOURCE_ID =
            "com.coloros.filemanager:id/edit_file_name"
        const val COLOROS_EXPORT_SAVE_RESOURCE_ID =
            "com.coloros.filemanager:id/action_file_operate"
        const val DIAGNOSTICS_EXPORT_FILE_NAME_SUFFIX = ".txt"
        const val SYSTEM_PICKER_FLOW_LOCATION_THEN_FILENAME =
            "location_then_filename"
        const val SYSTEM_PICKER_FLOW_DIRECT_FILENAME = "direct_filename"
        const val HIDDEN_EXTENSION_POLICY_NONE = "none"
        val DIAGNOSTICS_EXPORT_FILE_NAME =
            Regex("^netpilot-diagnostics-[0-9]{8}-[0-9]{6}\\.txt$")

        const val PICK_PROFILE_FILE_ID = "netpilot.pick_profile_file"
        const val IMPORT_PREVIEW_PROFILE_NAME_ID =
            "netpilot.import_preview.profile_name"
        const val MAX_PROFILE_SOURCE_SUFFIX_REMOVALS = 2
        val PROFILE_SOURCE_SUFFIXES = listOf(
            ".config",
            ".yaml",
            ".json",
            ".conf",
            ".yml",
            ".txt",
        )
        const val IMPORT_PREVIEW_CANCEL_ID = "netpilot.import_preview.cancel"
        const val IMPORT_PREVIEW_CONFIRM_ID = "netpilot.import_preview.confirm"
        const val HOME_NAV_ID = "netpilot.nav.home"
        const val ADVANCED_NAV_ID = "netpilot.nav.profiles"
        const val ACTIVITY_NAV_ID = "netpilot.nav.activity"
        const val ADVANCED_DIAGNOSTICS_ID = "netpilot.activity.diagnostics"
        const val PREVIEW_PROFILE_ARTIFACT_ID =
            "netpilot.config.preview_profile_artifact"
        const val PROFILE_ARTIFACT_PREVIEW_ID =
            "netpilot.config.profile_artifact_preview"
        const val CONFIG_SCROLL_ID = "netpilot.config.scroll"
        const val DIAGNOSTICS_SCROLL_ID = "netpilot.diagnostics.scroll"
        const val OPERATION_ERROR_ID = "netpilot.operation_error"
        const val START_TUNNEL_ID = "netpilot.start_tunnel"
        const val STOP_TUNNEL_ID = "netpilot.stop_tunnel"
        const val QUICK_SETTINGS_HINT_ID = "netpilot.home.quick_settings_hint"
        const val QUICK_SETTINGS_GUIDE_ID =
            "netpilot.home.quick_settings_hint.guide"
        const val SETTINGS_CLOSE_ID = "netpilot.settings.close"
        const val SETTINGS_QUICK_SETTINGS_ID = "netpilot.settings.quick_settings"
        const val RUNTIME_CONNECTIONS_ID =
            "netpilot.diagnostics.runtime_connections"
        const val REFRESH_RUNTIME_CONNECTIONS_ID =
            "netpilot.diagnostics.refresh_runtime_connections"
        const val RUNTIME_FILTER_ID =
            "netpilot.diagnostics.runtime_filter"
        const val RUNTIME_FILTER_RESULTS_ID =
            "netpilot.diagnostics.runtime_filter_results"
        const val RUNTIME_FILTER_MODE_ALL = "all"
        const val RUNTIME_FILTER_SUMMARY_ID =
            "netpilot.diagnostics.runtime_filter_summary"
        const val RUNTIME_FILTER_OBSERVATION_ID =
            "netpilot.diagnostics.runtime_filter_observation"
        const val EXPORT_DIAGNOSTICS_ID =
            "netpilot.diagnostics.export_diagnostics"
        const val EXPORT_DIAGNOSTICS_FULL_EVIDENCE_ID =
            "netpilot.diagnostics.export.full_connection_evidence"
        const val DIAGNOSTICS_EXPORT_FULL_EVIDENCE_LEVEL =
            "full_connection_evidence"

        const val ANDROID_POSITIVE_BUTTON_ID = "android:id/button1"
        const val ANDROID_NEGATIVE_BUTTON_ID = "android:id/button2"
        val SUPPORTED_SYSTEM_PICKER_PACKAGES = setOf(
            "com.android.documentsui",
            "com.google.android.documentsui",
            COLOROS_SYSTEM_PICKER_PACKAGE,
        )
        val DOCUMENTS_UI_PACKAGES = setOf(
            "com.android.documentsui",
            "com.google.android.documentsui",
        )
        const val DOCUMENTS_UI_ROOTS_LIST_RESOURCE_NAME = "roots_list"
        const val DOCUMENTS_UI_DIRECTORY_LIST_RESOURCE_NAME = "dir_list"
        const val DOCUMENTS_UI_ITEM_ROOT_RESOURCE_NAME = "item_root"
        val DOCUMENTS_UI_ROOTS_BUTTON_LABELS = setOf("Show roots", "显示根目录")
        val DOCUMENTS_UI_DOWNLOADS_LABELS = setOf("Downloads", "下载内容")
        const val DOCUMENTS_UI_SEARCH_BUTTON_RESOURCE_NAME = "option_menu_search"
        const val DOCUMENTS_UI_SEARCH_FIELD_RESOURCE_NAME = "search_src_text"
        const val DOCUMENTS_UI_ACCESSIBILITY_SET_TEXT_TIMEOUT_MS = 2_000L
        val DOCUMENTS_UI_SEARCH_LABELS = setOf("Search", "SEARCH", "搜索")
        val DOCUMENTS_UI_SAFE_SEARCH_TEXT = Regex("[a-z0-9][a-z0-9.-]{1,80}")
        val DIAGNOSTICS_DOMAIN_TOKEN_SEPARATOR = Regex("[^A-Za-z0-9._-]+")
        val RUNTIME_FILTER_OBSERVATION_ID_PATTERN = Regex(
            "^${Regex.escape(RUNTIME_FILTER_OBSERVATION_ID)}\\.[0-9a-f]{64}$",
        )
        val SUPPORTED_SYSTEM_PICKER_ACTIVITIES = mapOf(
            "com.android.documentsui" to setOf(
                "com.android.documentsui.picker.PickActivity",
                "com.android.documentsui.picker.DocumentsActivity",
            ),
            "com.google.android.documentsui" to setOf(
                "com.android.documentsui.picker.PickActivity",
                "com.android.documentsui.picker.DocumentsActivity",
                "com.google.android.documentsui.picker.PickActivity",
                "com.google.android.documentsui.picker.DocumentsActivity",
            ),
            "com.coloros.filemanager" to setOf(
                COLOROS_SYSTEM_PICKER_ACTIVITY,
            ),
        )
        val DOCUMENT_OPEN_LABELS = setOf(
            "Open",
            "OPEN",
            "Select",
            "SELECT",
            "打开",
            "选择",
            "确定",
            "完成",
        )
        val DOCUMENT_SAVE_LABELS = setOf(
            "Save",
            "SAVE",
            "保存",
            "存储",
            "确定",
            "完成",
        )
        val DOCUMENT_OVERWRITE_LABELS = setOf(
            "Overwrite",
            "OVERWRITE",
            "Replace",
            "REPLACE",
            "覆盖",
            "替换",
        )
        val DOCUMENT_SAVE_RESOURCE_SUFFIXES = setOf(
            "/action_menu_save",
            ":id/action_menu_save",
            "/btn_save",
            ":id/btn_save",
            "/button_save",
            ":id/button_save",
            "/confirm",
            ":id/confirm",
            "/done",
            ":id/done",
        )

        const val APP_PREFS = "netpilot_app"
        const val FLUTTER_HEARTBEAT_SESSION_ID = "flutter_heartbeat_session_id"
        const val FLUTTER_HEARTBEAT_SEQUENCE = "flutter_heartbeat_sequence"
        const val FLUTTER_HEARTBEAT_LAST_AT = "flutter_heartbeat_last_at"
        const val FLUTTER_HEARTBEAT_TUNNEL_STATUS = "flutter_heartbeat_tunnel_status"
        const val FLUTTER_HEARTBEAT_BUSY = "flutter_heartbeat_busy"
        const val FLUTTER_RUNNING_STATUS = "running"
        const val FLUTTER_STOPPED_STATUS = "stopped"
        val FLUTTER_CANCEL_START_LABELS = setOf("取消连接", "Cancel connection")

        const val STAGE_STATUS_KEY = "netpilot_full_physical_ui_stage"
        const val STAGE_VALUE_PREFIX = "netpilot_full_physical_ui_"
        const val STAGE_IMPORT_CANCELLED_ZERO_SAVES =
            "system_picker_import_cancelled_zero_profiles"
        const val STAGE_IMPORT_CONFIRMED =
            "system_picker_import_confirmed_one_profile"
        const val STAGE_OP126_PREVIEW_VISIBLE =
            "flutter_op126_preview_visible_zero_mutation"
        const val STAGE_VPN_CONSENT_CANCELLED_RETRYABLE =
            "vpn_consent_cancelled_start_retryable"
        const val STAGE_VPN_CONSENT_WAITING_FLUTTER_CANCEL_AVAILABLE =
            "vpn_consent_waiting_flutter_cancel_available"
        const val STAGE_FLUTTER_PENDING_START_CANCELLED_STOPPED =
            "flutter_pending_start_cancelled_stopped"
        const val STAGE_FIRST_RUNNING = "first_start_consent_granted_running"
        const val STAGE_QUICK_SETTINGS_GUIDE_ACKNOWLEDGED =
            "first_running_quick_settings_guide_acknowledged"
        const val STAGE_FIRST_BAIDU_PAGE_RENDERED =
            "cycle_1_browser_baidu_page_render_success"
        const val STAGE_FIRST_BAIDU_OBSERVED =
            "cycle_1_browser_baidu_exact_observation"
        const val STAGE_FIRST_GOOGLE_PAGE_RENDERED =
            "cycle_1_browser_google_page_render_success"
        const val STAGE_FIRST_GOOGLE_OBSERVED =
            "cycle_1_browser_google_exact_observation"
        const val STAGE_FIRST_DIAGNOSTICS_VISIBLE =
            "cycle_1_flutter_diagnostics_domains_visible"
        const val STAGE_FIRST_STOPPED = "cycle_1_flutter_stop_settled"
        const val STAGE_SECOND_RUNNING = "cycle_2_flutter_start_new_session"
        const val STAGE_SECOND_BAIDU_PAGE_RENDERED =
            "cycle_2_browser_baidu_page_render_success"
        const val STAGE_SECOND_BAIDU_OBSERVED =
            "cycle_2_browser_baidu_exact_observation"
        const val STAGE_SECOND_GOOGLE_PAGE_RENDERED =
            "cycle_2_browser_google_page_render_success"
        const val STAGE_SECOND_GOOGLE_OBSERVED =
            "cycle_2_browser_google_exact_observation"
        const val STAGE_SECOND_DIAGNOSTICS_VISIBLE =
            "cycle_2_flutter_diagnostics_domains_visible"
        const val STAGE_FINAL_STOPPED = "final_flutter_stop_settled"
        const val STAGE_DIAGNOSTICS_EXPORTED =
            "system_picker_diagnostics_export_verified"
        const val STAGE_STATUS_CODE = 2
        const val MAX_STAGE_VALUE_LENGTH = 512

        const val ACTIVITY_CREATE_TIMEOUT_MS = 45_000L
        const val FLUTTER_UI_TIMEOUT_MS = 90_000L
        const val FLUTTER_CONTROL_TIMEOUT_MS = 180_000L
        const val FLUTTER_HEARTBEAT_TIMEOUT_MS = 90_000L
        const val DOCUMENT_UI_TIMEOUT_MS = 180_000L
        const val POST_SAVE_PICKER_STALL_TIMEOUT_MS = 10_000L
        const val EXTERNAL_ACTIVITY_TIMEOUT_MS = 60_000L
        const val PROFILE_FILE_RECEIPT_TIMEOUT_MS = 60_000L
        const val VPN_DIALOG_TIMEOUT_MS = 180_000L
        const val VPN_CONSENT_TIMEOUT_MS = 60_000L
        const val VPN_RUNNING_TIMEOUT_MS = 180_000L
        const val CORE_SETTLEMENT_TIMEOUT_MS = 60_000L
        const val BROWSER_PAGE_RENDER_TIMEOUT_MS = 120_000L
        const val BROWSER_OBSERVATION_TIMEOUT_MS = 120_000L
        const val DIAGNOSTICS_EXPORT_TIMEOUT_MS = 180_000L
        const val DIAGNOSTICS_FOREGROUND_TRANSITION_TIMEOUT_MS = 10_000L
        const val DIAGNOSTICS_FILTER_TIMEOUT_MS = 45_000L
        const val DIAGNOSTICS_SWIPE_DURATION_MS = 250
        const val DIAGNOSTICS_SWIPE_STEPS = 8
        const val BROWSER_PAGE_RENDER_POLL_MS = 250L
        const val XIAOMI_BROWSER_LOCATION_PROMPT_SETTLE_TIMEOUT_MS = 10_000L
        const val XIAOMI_BROWSER_NAVIGATION_RETRY_GRACE_MS = 3_000L
        const val RUNTIME_OBSERVATION_POLL_MS = 500L
        const val POLL_INTERVAL_MS = 100L
        const val UI_TOUCH_SETTLE_MS = 350L
        const val MAX_DIAGNOSTICS_FILTER_TEXT_LENGTH = 253
        const val MAX_DIAGNOSTICS_FILTER_PRIMARY_SCROLL_ATTEMPTS = 20
        const val MAX_DIAGNOSTICS_FILTER_SCROLL_ATTEMPTS = 24
        const val MAX_SCROLL_ATTEMPTS = 12
        const val MAX_ANCESTOR_DEPTH = 8

        val RUNTIME_EVIDENCE_EXACT_COVERAGE_PATTERNS = listOf(
            Regex(
                """当前连接已完整读取：\s*(\d+)\s*条连接记录、\s*(\d+)\s*条测试样本。(?=\r?\n|$)""",
                RegexOption.IGNORE_CASE,
            ),
            Regex(
                """Current\s+connection\s+fully\s+loaded:\s*(\d+)\s+connection\s+records\s+""" +
                    """and\s+(\d+)\s+test\s+samples\.(?=\r?\n|$)""",
                RegexOption.IGNORE_CASE,
            ),
        )
        val RUNTIME_FILTER_RESULT_PATTERNS = listOf(
            Regex(
                """筛选结果：\s*(\d+)\s*条观察，\s*\d+\s*条样本""",
                RegexOption.IGNORE_CASE,
            ),
            Regex(
                """Filtered:\s*(\d+)\s+observations,\s*\d+\s+samples""",
                RegexOption.IGNORE_CASE,
            ),
        )
        val RUNTIME_FILTER_QUERY_PATTERNS = listOf(
            Regex(
                """筛选查询：\s*([^；\n]+?)(?:；|$)""",
                RegexOption.IGNORE_CASE,
            ),
            Regex(
                """Filter\s+query:\s*([^;\n]+?)(?:;|$)""",
                RegexOption.IGNORE_CASE,
            ),
        )
        val RUNTIME_FILTER_EMPTY_QUERY_LABELS = setOf("未设置", "none")

        const val XIAOMI_SYSTEM_BROWSER_PACKAGE = "com.android.browser"
        val SUPPORTED_BROWSER_PACKAGE_PREFERENCE = listOf(
            "com.microsoft.emmx",
            "com.microsoft.emmx.beta",
            "com.microsoft.emmx.dev",
            "com.microsoft.emmx.canary",
            "com.android.chrome",
            "com.chrome.beta",
            "com.chrome.dev",
            "com.chrome.canary",
            "org.chromium.chrome",
            // Xiaomi API 29 reference-device system browser. It remains subject to the same
            // request nonce, WebView allowlist, error-page rejection, and Core observation proof.
            XIAOMI_SYSTEM_BROWSER_PACKAGE,
        )
        val SUPPORTED_BROWSER_PACKAGES = SUPPORTED_BROWSER_PACKAGE_PREFERENCE.toSet()
        val XIAOMI_BROWSER_LOCATION_PROMPT_DOMAINS = setOf(
            BAIDU_DOMAIN,
            GOOGLE_DOMAIN,
        )
        val XIAOMI_BROWSER_NAVIGATION_RETRY_DOMAINS = setOf(
            BAIDU_DOMAIN,
            GOOGLE_DOMAIN,
        )
        val XIAOMI_BROWSER_LOCATION_PROMPT_MARKERS = setOf(
            "需要了解您的位置信息",
            "wants to know your location",
            "wants to use your location",
        )
        val XIAOMI_BROWSER_LOCATION_DENY_LABELS = setOf(
            "拒绝",
            "Deny",
            "DENY",
            "Block",
            "BLOCK",
        )
        val BROWSER_JUST_ONCE_LABELS = setOf(
            "Just once",
            "JUST ONCE",
            "仅此一次",
            "仅这一次",
        )
        val BAIDU_PAGE_SUCCESS_MARKERS = listOf(
            "百度一下",
            "百度搜索",
            "Baidu Search",
        )
        val GOOGLE_PAGE_SUCCESS_MARKERS = listOf(
            "Google Search",
            "Google 搜索",
            "I'm Feeling Lucky",
            "I’m Feeling Lucky",
            "手气不错",
        )
        val BROWSER_ERROR_PAGE_MARKERS = listOf(
            "this site can't be reached",
            "hmmm... can't reach this page",
            "server ip address could not be found",
            "took too long to respond",
            "timed out",
            "no internet",
            "this page isn't working",
            "webpage is not available",
            "we're having trouble finding that site",
            "dns_probe_",
            "inet_e_",
            "无法访问此网站",
            "无法访问此页面",
            "无法与网站建立安全连接",
            "找不到服务器 ip 地址",
            "服务器 ip 地址无法找到",
            "服务器 ip 地址找不到",
            "找不到 dns 地址",
            "dns 地址",
            "连接超时",
            "响应时间过长",
            "网页无法打开",
            "无法打开网页",
            "无互联网连接",
            "网页无法正常运作",
            "找不到该网站",
            "couldn't establish a secure connection",
            "could not establish a secure connection",
        )
        val BROWSER_ERROR_CODE_PATTERN = Regex(
            """\bERR_[A-Z0-9_]+\b""",
            RegexOption.IGNORE_CASE,
        )
    }
}
