package app.netpilot.android

import android.Manifest.permission.POST_NOTIFICATIONS
import android.content.pm.PackageManager.PERMISSION_DENIED
import android.content.pm.PackageManager.PERMISSION_GRANTED
import app.netpilot.contract.v1.ProfileContentDescriptor
import app.netpilot.contract.v1.ProfileContentLease
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.io.File
import java.nio.file.Files
import java.nio.charset.MalformedInputException
import java.util.concurrent.CountDownLatch
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicReference
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidActivityRequestFrameworkTest {
    @Test
    fun `main-thread handoff executes inline without posting`() {
        val port = FakeMainThreadPort(isMainThread = true)
        val handoff = AndroidActivityRequestMainThreadHandoff(port, waitTimeoutMs = 50)

        assertEquals("main", handoff.run { "main" })
        assertEquals(0, port.postCount)
    }

    @Test
    fun `main-thread handoff posts background work and returns its exact outcome`() {
        val port = FakeMainThreadPort(isMainThread = false, runOnPost = true)
        val handoff = AndroidActivityRequestMainThreadHandoff(port, waitTimeoutMs = 50)

        assertEquals(42, handoff.run { 42 })
        assertEquals(1, port.postCount)
        assertThrows(SecurityException::class.java) {
            handoff.run<Int> { throw SecurityException("framework denied") }
        }
    }

    @Test
    fun `main-thread handoff fails closed on rejection or timeout and fences late work`() {
        val rejected = AndroidActivityRequestMainThreadHandoff(
            FakeMainThreadPort(isMainThread = false, acceptsPosts = false),
            waitTimeoutMs = 20,
        )
        assertThrows(AndroidActivityRequestMainThreadException::class.java) {
            rejected.run { error("must not execute") }
        }

        val executions = AtomicInteger()
        val delayedPort = FakeMainThreadPort(isMainThread = false)
        val timedOut = AndroidActivityRequestMainThreadHandoff(delayedPort, waitTimeoutMs = 10)
        assertThrows(AndroidActivityRequestMainThreadException::class.java) {
            timedOut.run { executions.incrementAndGet() }
        }
        delayedPort.runPosted()
        assertEquals(0, executions.get())
    }

    @Test
    fun `main-thread handoff never reports timeout after framework work is claimed`() {
        val port = FakeMainThreadPort(isMainThread = false)
        val handoff = AndroidActivityRequestMainThreadHandoff(port, waitTimeoutMs = 10)
        val actionStarted = CountDownLatch(1)
        val releaseAction = CountDownLatch(1)
        val callerDone = CountDownLatch(1)
        val outcome = AtomicReference<Int?>()
        val caller = Thread {
            outcome.set(
                handoff.run {
                    actionStarted.countDown()
                    assertTrue(releaseAction.await(1, TimeUnit.SECONDS))
                    7
                },
            )
            callerDone.countDown()
        }
        caller.start()
        assertTrue(port.awaitPosted())
        val mainRunner = Thread(port::runPosted)
        mainRunner.start()
        assertTrue(actionStarted.await(1, TimeUnit.SECONDS))
        assertFalse(callerDone.await(30, TimeUnit.MILLISECONDS))

        releaseAction.countDown()
        assertTrue(callerDone.await(1, TimeUnit.SECONDS))
        caller.join(1_000)
        mainRunner.join(1_000)
        assertEquals(7, outcome.get())
    }

    @Test
    fun `settings resume fences are lexicographically ordered across Activity generations`() {
        val launch = AndroidActivityResumeFence(activityGeneration = 3, resumeSequence = 9)
        assertThrows(IllegalArgumentException::class.java) {
            settingsStatus(launch, AndroidActivityResumeFence(3, 9))
        }
        assertThrows(IllegalArgumentException::class.java) {
            settingsStatus(launch, AndroidActivityResumeFence(2, 99))
        }

        assertEquals(
            AndroidActivityResumeFence(4, 1),
            settingsStatus(launch, AndroidActivityResumeFence(4, 1)).resumedFence,
        )
    }

    @Test
    fun `scheduler cancellation is idempotent and fences cancelled or already running work`() {
        val port = FakeSchedulePort()
        val scheduler = AndroidActivityRequestFrameworkScheduler(port)
        val runs = AtomicInteger()

        val cancelled = scheduler.schedule(25) { runs.incrementAndGet() }
        val cancelledToken = port.lastToken
        cancelled.cancel()
        cancelled.cancel()
        port.run(cancelledToken)

        assertEquals(0, runs.get())
        assertEquals(listOf(cancelledToken), port.cancelledTokens)

        val started = CountDownLatch(1)
        val release = CountDownLatch(1)
        val running = scheduler.schedule(50) {
            started.countDown()
            assertTrue(release.await(1, TimeUnit.SECONDS))
            runs.incrementAndGet()
        }
        val runningToken = port.lastToken
        val runner = Thread { port.run(runningToken) }
        runner.start()
        assertTrue(started.await(1, TimeUnit.SECONDS))
        running.cancel()
        release.countDown()
        runner.join(1_000)
        port.run(runningToken)

        assertFalse(runner.isAlive)
        assertEquals(1, runs.get())
        assertEquals(listOf(cancelledToken), port.cancelledTokens)
        assertThrows(IllegalArgumentException::class.java) {
            scheduler.schedule(0) { runs.incrementAndGet() }
        }
    }

    @Test
    fun `owner allocates generations and creation fence while launch waits for a real resume`() {
        val fixture = fixture()
        val firstFramework = FakeFrameworkPort().apply {
            availableSettings += AndroidActivityBrokerSettingsDestination.General
        }
        val first = fixture.owner.attachActivity(firstFramework)

        val failed = accepted(
            fixture.owner.broker.begin(
                intent(
                    AndroidActivityRequestPayload.OpenPlatformSettings(
                        AndroidActivityBrokerSettingsDestination.General,
                    ),
                    index = 1,
                ),
            ),
        )
        val activity = requireNotNull(failed.settingsActivity)

        assertEquals(1L, first.activityGeneration)
        assertEquals(AndroidActivityRequestState.Failed, failed.state)
        assertEquals("ACTIVITY_NOT_RESUMED", failed.terminalFailure?.code)
        assertTrue(activity.requested)
        assertFalse(activity.launched)
        assertEquals(AndroidActivityResumeFence(1, 1), activity.launchFence)
        assertTrue(firstFramework.settingsLaunches.isEmpty())

        val second = fixture.owner.attachActivity(FakeFrameworkPort())
        assertEquals(2L, second.activityGeneration)
        fixture.owner.close()
    }

    @Test
    fun `permission completes without a framework request when not required or already granted`() {
        val fixture = fixture()
        val framework = FakeFrameworkPort().apply {
            notificationPermissionRequired = false
        }
        fixture.owner.attachActivity(framework)

        val notRequired = accepted(
            fixture.owner.broker.begin(
                intent(AndroidActivityRequestPayload.EnsureNotificationPermission, index = 1),
            ),
        ).permissionStatus()

        framework.notificationPermissionRequired = true
        framework.notificationPermissionGranted = true
        val alreadyGranted = accepted(
            fixture.owner.broker.begin(
                intent(AndroidActivityRequestPayload.EnsureNotificationPermission, index = 2),
            ),
        ).permissionStatus()

        assertEquals(
            AndroidNotificationPermissionActivityResult(
                granted = true,
                required = false,
                requested = false,
            ),
            notRequired,
        )
        assertEquals(
            AndroidNotificationPermissionActivityResult(
                granted = true,
                required = true,
                requested = false,
            ),
            alreadyGranted,
        )
        assertTrue(framework.permissionRequestCodes.isEmpty())
        fixture.owner.close()
    }

    @Test
    fun `interrupted notification permission returns a queryable cancellation and permits retry`() {
        val fixture = fixture()
        val framework = FakeFrameworkPort().apply { showNotificationPermissionRationale = false }
        val activity = fixture.owner.attachActivity(framework)
        activity.onResume()
        val requestCode = AndroidActivityRequestFrameworkLauncher.NOTIFICATION_PERMISSION_REQUEST_CODE
        val first = intent(AndroidActivityRequestPayload.EnsureNotificationPermission, index = 1)
        fixture.owner.broker.begin(first)
        val interrupted = notificationPermissionDecision(emptyArray(), intArrayOf())
        val cancelled = applied(activity.onRequestPermissionsResult(requestCode, interrupted))
        assertEquals(AndroidActivityRequestState.Cancelled, cancelled.state)
        assertFalse(framework.notificationPromptAnswered())
        assertEquals(
            AndroidActivityRequestTerminalOutcome.Cancelled("permission_request_interrupted"),
            found(fixture.owner.broker.query(first.ref)).terminalOutcome,
        )

        val retry = intent(AndroidActivityRequestPayload.EnsureNotificationPermission, index = 2)
        assertEquals(AndroidActivityRequestState.Pending, accepted(fixture.owner.broker.begin(retry)).state)
        val granted = notificationPermissionDecision(
            arrayOf(POST_NOTIFICATIONS),
            intArrayOf(PERMISSION_GRANTED),
        )
        assertTrue(applied(activity.onRequestPermissionsResult(requestCode, granted)).permissionStatus().granted)
        assertEquals(listOf(requestCode, requestCode), framework.permissionRequestCodes)
        fixture.owner.close()
    }

    @Test
    fun `notification permission reads its corresponding result only`() {
        val permissions = arrayOf("other.permission", POST_NOTIFICATIONS)
        assertEquals(
            false,
            notificationPermissionDecision(permissions, intArrayOf(PERMISSION_GRANTED, PERMISSION_DENIED)),
        )
        assertNull(notificationPermissionDecision(arrayOf("other.permission"), intArrayOf(PERMISSION_GRANTED)))
        assertNull(notificationPermissionDecision(permissions, intArrayOf(PERMISSION_GRANTED)))
    }

    @Test
    fun `notification denial only prompts once and subsequent starts follow live settings`() {
        val fixture = fixture()
        val framework = FakeFrameworkPort()
        val activity = fixture.owner.attachActivity(framework)
        activity.onResume()
        val requestCode = AndroidActivityRequestFrameworkLauncher.NOTIFICATION_PERMISSION_REQUEST_CODE
        fun begin(index: Int) = accepted(
            fixture.owner.broker.begin(intent(AndroidActivityRequestPayload.EnsureNotificationPermission, index)),
        )

        assertEquals(AndroidActivityRequestState.Pending, begin(1).state)
        assertEquals(
            AndroidActivityRequestCallbackRejection.NoMatchingRequest,
            rejected(activity.onRequestPermissionsResult(requestCode = 9_999, granted = false)),
        )
        assertFalse(framework.notificationPromptAnswered())
        framework.showNotificationPermissionRationale = true
        val denied = applied(activity.onRequestPermissionsResult(requestCode, granted = false)).permissionStatus()
        assertEquals(AndroidNotificationPermissionActivityResult(false, true, true), denied)
        assertTrue(framework.notificationPromptAnswered())

        framework.showNotificationPermissionRationale = false
        val silent = AndroidNotificationPermissionActivityResult(false, true, false)
        assertEquals(silent, begin(2).permissionStatus())
        activity.onPause()
        framework.notificationPermissionGranted = true
        activity.onResume()
        assertEquals(AndroidNotificationPermissionActivityResult(true, true, false), begin(3).permissionStatus())
        framework.notificationPermissionGranted = false
        assertEquals(silent, begin(4).permissionStatus())
        assertEquals(listOf(requestCode), framework.permissionRequestCodes)
        assertTrue(framework.settingsLaunches.isEmpty())
        fixture.owner.close()
    }

    @Test
    fun `permanent denial belongs to the actual callback and does not launch on restart`() {
        val fixture = fixture()
        val framework = FakeFrameworkPort()
        val activity = fixture.owner.attachActivity(framework)
        activity.onResume()
        val requestCode = AndroidActivityRequestFrameworkLauncher.NOTIFICATION_PERMISSION_REQUEST_CODE
        fixture.owner.broker.begin(intent(AndroidActivityRequestPayload.EnsureNotificationPermission, index = 1))
        val denied = applied(activity.onRequestPermissionsResult(requestCode, granted = false)).permissionStatus()
        assertEquals(AndroidNotificationPermissionActivityResult(false, true, true, permanentlyDenied = true), denied)
        assertEquals(listOf(requestCode), framework.permissionRequestCodes)
        fixture.owner.close()

        val restarted = fixture()
        val newActivity = FakeFrameworkPort().apply { promptAnswered = framework.notificationPromptAnswered() }
        restarted.owner.attachActivity(newActivity).onResume()
        val receipt = accepted(
            restarted.owner.broker.begin(intent(AndroidActivityRequestPayload.EnsureNotificationPermission, index = 2)),
        )
        assertEquals(AndroidNotificationPermissionActivityResult(false, true, false), receipt.permissionStatus())
        assertTrue(newActivity.permissionRequestCodes.isEmpty())
        restarted.owner.close()
    }

    @Test
    fun `previous Android denial on upgrade does not trigger a new prompt`() {
        val fixture = fixture()
        val framework = FakeFrameworkPort().apply { showNotificationPermissionRationale = true }
        fixture.owner.attachActivity(framework).onResume()
        val receipt = accepted(
            fixture.owner.broker.begin(intent(AndroidActivityRequestPayload.EnsureNotificationPermission, index = 1)),
        )
        assertEquals(
            AndroidNotificationPermissionActivityResult(granted = false, required = true, requested = false),
            receipt.permissionStatus(),
        )
        assertTrue(framework.permissionRequestCodes.isEmpty())
        fixture.owner.close()
    }

    @Test
    fun `permission framework exception releases the exact request code owner for a retry`() {
        val fixture = fixture()
        val framework = FakeFrameworkPort().apply {
            permissionRequestFailure = SecurityException("permission request rejected")
        }
        val activity = fixture.owner.attachActivity(framework)
        activity.onResume()

        val failed = accepted(
            fixture.owner.broker.begin(
                intent(AndroidActivityRequestPayload.EnsureNotificationPermission, index = 1),
            ),
        )
        framework.permissionRequestFailure = null
        val pending = accepted(
            fixture.owner.broker.begin(
                intent(AndroidActivityRequestPayload.EnsureNotificationPermission, index = 2),
            ),
        )
        val completed = applied(
            activity.onRequestPermissionsResult(
                AndroidActivityRequestFrameworkLauncher.NOTIFICATION_PERMISSION_REQUEST_CODE,
                granted = true,
            ),
        )

        assertEquals(AndroidActivityRequestState.Failed, failed.state)
        assertEquals("ACTIVITY_LAUNCH_FAILED", failed.terminalFailure?.code)
        assertEquals(AndroidActivityRequestState.Pending, pending.state)
        assertEquals(AndroidActivityRequestState.Completed, completed.state)
        assertEquals(
            listOf(
                AndroidActivityRequestFrameworkLauncher.NOTIFICATION_PERMISSION_REQUEST_CODE,
                AndroidActivityRequestFrameworkLauncher.NOTIFICATION_PERMISSION_REQUEST_CODE,
            ),
            framework.permissionRequestCodes,
        )
        fixture.owner.close()
    }

    @Test
    fun `settings launcher applies the exact fallback order for every destination`() {
        data class Case(
            val requested: AndroidActivityBrokerSettingsDestination,
            val available: AndroidActivityBrokerSettingsDestination,
            val expectedLaunches: List<AndroidActivityBrokerSettingsDestination>,
        )

        listOf(
            Case(
                requested = AndroidActivityBrokerSettingsDestination.ApplicationDetails,
                available = AndroidActivityBrokerSettingsDestination.General,
                expectedLaunches = listOf(
                    AndroidActivityBrokerSettingsDestination.ApplicationDetails,
                    AndroidActivityBrokerSettingsDestination.General,
                ),
            ),
            Case(
                requested = AndroidActivityBrokerSettingsDestination.General,
                available = AndroidActivityBrokerSettingsDestination.General,
                expectedLaunches = listOf(AndroidActivityBrokerSettingsDestination.General),
            ),
            Case(
                requested = AndroidActivityBrokerSettingsDestination.BatteryOptimization,
                available = AndroidActivityBrokerSettingsDestination.ApplicationDetails,
                expectedLaunches = listOf(
                    AndroidActivityBrokerSettingsDestination.BatteryOptimization,
                    AndroidActivityBrokerSettingsDestination.ApplicationDetails,
                ),
            ),
        ).forEachIndexed { index, case ->
            val fixture = fixture()
            val framework = FakeFrameworkPort().apply {
                availableSettings += case.available
            }
            val activity = fixture.owner.attachActivity(framework)
            activity.onResume()

            val pending = accepted(
                fixture.owner.broker.begin(
                    intent(
                        AndroidActivityRequestPayload.OpenPlatformSettings(case.requested),
                        index = index + 1,
                    ),
                ),
            )
            val status = requireNotNull(pending.settingsActivity)

            assertEquals(AndroidActivityRequestState.Pending, pending.state)
            assertEquals(case.expectedLaunches, framework.settingsLaunches)
            assertEquals(case.requested, status.requestedDestination)
            assertEquals(case.available, status.launchedDestination)
            assertEquals(AndroidActivityResumeFence(1, 2), status.launchFence)
            fixture.owner.close()
        }
    }

    @Test
    fun `permission denied battery settings still falls back to app details`() {
        val fixture = fixture()
        val battery = AndroidActivityBrokerSettingsDestination.BatteryOptimization
        val appDetails = AndroidActivityBrokerSettingsDestination.ApplicationDetails
        val framework = FakeFrameworkPort().apply {
            deniedSettings += battery
            availableSettings += appDetails
        }
        fixture.owner.attachActivity(framework).onResume()
        val pending = accepted(fixture.owner.broker.begin(
            intent(AndroidActivityRequestPayload.OpenPlatformSettings(battery), index = 1),
        ))

        assertEquals(listOf(battery, appDetails), framework.settingsLaunches)
        assertEquals(appDetails, pending.settingsActivity?.launchedDestination)
        fixture.owner.close()
    }

    @Test
    fun `unavailable settings records the positive launch fence without claiming a launch`() {
        val fixture = fixture()
        val framework = FakeFrameworkPort()
        val activity = fixture.owner.attachActivity(framework)
        activity.onResume()

        val failed = accepted(
            fixture.owner.broker.begin(
                intent(
                    AndroidActivityRequestPayload.OpenPlatformSettings(
                        AndroidActivityBrokerSettingsDestination.BatteryOptimization,
                    ),
                    index = 1,
                ),
            ),
        )
        val status = requireNotNull(failed.settingsActivity)

        assertEquals(AndroidActivityRequestState.Failed, failed.state)
        assertEquals("ACTIVITY_SETTINGS_UNAVAILABLE", failed.terminalFailure?.code)
        assertTrue(status.requested)
        assertFalse(status.launched)
        assertNull(status.launchedDestination)
        assertEquals(AndroidActivityResumeFence(1, 2), status.launchFence)
        assertEquals(
            listOf(
                AndroidActivityBrokerSettingsDestination.BatteryOptimization,
                AndroidActivityBrokerSettingsDestination.ApplicationDetails,
                AndroidActivityBrokerSettingsDestination.General,
            ),
            framework.settingsLaunches,
        )
        fixture.owner.close()
    }

    @Test
    fun `settings completes only after pause then resume and not on an uninterrupted resume`() {
        val fixture = fixture()
        val framework = FakeFrameworkPort().apply {
            availableSettings += AndroidActivityBrokerSettingsDestination.General
        }
        val activity = fixture.owner.attachActivity(framework)
        activity.onResume()
        val request = intent(
            AndroidActivityRequestPayload.OpenPlatformSettings(
                AndroidActivityBrokerSettingsDestination.General,
            ),
            index = 1,
        )
        accepted(fixture.owner.broker.begin(request))

        assertEquals(
            AndroidActivityRequestCallbackRejection.NoMatchingRequest,
            rejected(activity.onResume()),
        )
        val stillPending = found(fixture.owner.broker.query(request.ref))
        assertEquals(AndroidActivityRequestState.Pending, stillPending.state)
        assertNull(stillPending.settingsActivity?.resumedFence)

        activity.onPause()
        val completed = applied(activity.onResume())
        val status = (completed.terminalOutcome as AndroidActivityRequestTerminalOutcome.PlatformSettings)
            .activity

        assertEquals(AndroidActivityRequestState.Completed, completed.state)
        assertEquals(AndroidActivityResumeFence(1, 2), status.launchFence)
        assertEquals(AndroidActivityResumeFence(1, 4), status.resumedFence)
        assertEquals(1, framework.settingsLaunches.size)
        fixture.owner.close()
    }

    @Test
    fun `permission ownership transfers on recreation without duplicate launch and rejects old callback`() {
        val fixture = fixture()
        val oldFramework = FakeFrameworkPort()
        val oldActivity = fixture.owner.attachActivity(oldFramework)
        oldActivity.onResume()
        val request = intent(AndroidActivityRequestPayload.EnsureNotificationPermission, index = 1)
        accepted(fixture.owner.broker.begin(request))

        val newFramework = FakeFrameworkPort()
        val newActivity = fixture.owner.attachActivity(newFramework)
        assertFalse(oldActivity.detach())
        assertEquals(
            AndroidActivityRequestCallbackRejection.StaleActivityGeneration,
            rejected(
                oldActivity.onRequestPermissionsResult(
                    AndroidActivityRequestFrameworkLauncher.NOTIFICATION_PERMISSION_REQUEST_CODE,
                    granted = true,
                ),
            ),
        )
        assertEquals(
            AndroidActivityRequestCallbackRejection.NoMatchingRequest,
            rejected(newActivity.onRequestPermissionsResult(requestCode = 9_999, granted = true)),
        )
        val completed = applied(
            newActivity.onRequestPermissionsResult(
                AndroidActivityRequestFrameworkLauncher.NOTIFICATION_PERMISSION_REQUEST_CODE,
                granted = true,
            ),
        )

        assertEquals(2L, newActivity.activityGeneration)
        assertFalse(oldFramework.notificationPromptAnswered())
        assertTrue(newFramework.notificationPromptAnswered())
        assertEquals(
            listOf(AndroidActivityRequestFrameworkLauncher.NOTIFICATION_PERMISSION_REQUEST_CODE),
            oldFramework.permissionRequestCodes,
        )
        assertTrue(newFramework.permissionRequestCodes.isEmpty())
        assertTrue(completed.permissionStatus().granted)
        assertEquals(AndroidActivityRequestState.Completed, found(fixture.owner.broker.query(request.ref)).state)
        fixture.owner.close()
    }

    @Test
    fun `detached Activity result is rejected when no replacement is attached`() {
        val fixture = fixture()
        val activity = fixture.owner.attachActivity(FakeFrameworkPort())
        activity.onResume()
        fixture.owner.broker.begin(
            intent(AndroidActivityRequestPayload.EnsureNotificationPermission, index = 1),
        )

        assertTrue(activity.detach())
        assertEquals(
            AndroidActivityRequestCallbackRejection.NoAttachedActivity,
            rejected(
                activity.onRequestPermissionsResult(
                    AndroidActivityRequestFrameworkLauncher.NOTIFICATION_PERMISSION_REQUEST_CODE,
                    granted = true,
                ),
            ),
        )
        fixture.owner.close()
    }

    @Test
    fun `confirmed settings transfer completes on recreated Activity first resume without relaunch`() {
        val fixture = fixture()
        val oldFramework = FakeFrameworkPort().apply {
            availableSettings += AndroidActivityBrokerSettingsDestination.ApplicationDetails
        }
        val oldActivity = fixture.owner.attachActivity(oldFramework)
        oldActivity.onResume()
        val request = intent(
            AndroidActivityRequestPayload.OpenPlatformSettings(
                AndroidActivityBrokerSettingsDestination.ApplicationDetails,
            ),
            index = 1,
        )
        accepted(fixture.owner.broker.begin(request))

        val newFramework = FakeFrameworkPort()
        val newActivity = fixture.owner.attachActivity(newFramework)
        val completed = applied(newActivity.onResume())
        val status = (completed.terminalOutcome as AndroidActivityRequestTerminalOutcome.PlatformSettings)
            .activity

        assertEquals(AndroidActivityRequestState.Completed, completed.state)
        assertEquals(AndroidActivityResumeFence(1, 2), status.launchFence)
        assertEquals(AndroidActivityResumeFence(2, 2), status.resumedFence)
        assertEquals(
            listOf(AndroidActivityBrokerSettingsDestination.ApplicationDetails),
            oldFramework.settingsLaunches,
        )
        assertTrue(newFramework.settingsLaunches.isEmpty())
        assertEquals(
            AndroidActivityRequestCallbackRejection.StaleActivityGeneration,
            rejected(oldActivity.onResume()),
        )
        assertEquals(AndroidActivityRequestState.Completed, found(fixture.owner.broker.query(request.ref)).state)
        fixture.owner.close()
    }

    @Test
    fun `OP210 uses fixed request code and keeps claimed I O process owned across recreation`() {
        val fixture = fixture()
        val framework = FakeFrameworkPort()
        val activity = fixture.owner.attachActivity(framework)
        activity.onResume()
        val content = "exact bytes".toByteArray(Charsets.UTF_8)
        val payload = exportPayload(content)
        val request = intent(payload, index = 1)
        accepted(
            fixture.owner.broker.beginDiagnosticsExport(
                request,
                exportChunk(0, content),
            ),
        )

        assertEquals(
            listOf(
                Triple(
                    payload.manifest.fileName,
                    AndroidActivityDiagnosticsExportManifest.MEDIA_TYPE_UTF8_TEXT,
                    AndroidActivityRequestFrameworkLauncher.DIAGNOSTICS_EXPORT_REQUEST_CODE,
                ),
            ),
            framework.diagnosticsExportLaunches,
        )
        val claimed = activity.onDiagnosticsExportActivityResult(
            requestCode = AndroidActivityRequestFrameworkLauncher.DIAGNOSTICS_EXPORT_REQUEST_CODE,
            successful = true,
            destinationURI = "content://documents/report",
        ) as AndroidDiagnosticsExportWriteClaimResult.Claimed
        val queued = QueuedDiagnosticsExecutionPort()
        val deadlines = FakeDiagnosticsDeadlinePort()
        val written = ByteArrayOutputStream()
        val displayNameQueries = AtomicInteger(0)
        val exportOwner = AndroidDiagnosticsExportAsyncOwner(
            broker = fixture.owner.broker,
            execution = queued,
            deadlines = deadlines,
            clock = fixture.clock,
        )
        val io = AndroidDiagnosticsExportIoCoordinator(
            owner = exportOwner,
        )
        assertTrue(
            io.submit(
                claimed.claim,
                AndroidDiagnosticsExportStreamDocumentWriter(
                    openDestination = { written },
                    queryDisplayName = {
                        displayNameQueries.incrementAndGet()
                        payload.manifest.fileName
                    },
                ),
            ) is
                AndroidDiagnosticsExportAdmission.Accepted,
        )
        assertEquals(0, displayNameQueries.get())
        assertEquals(
            "text/plain",
            AndroidDiagnosticsExportIntentCodec.platformMediaType(
                payload.manifest.mediaType,
            ),
        )

        val replacement = fixture.owner.attachActivity(FakeFrameworkPort())
        replacement.onResume()
        assertEquals(1, framework.diagnosticsExportLaunches.size)
        assertEquals(AndroidActivityRequestState.Pending, found(fixture.owner.broker.query(request.ref)).state)

        queued.run()
        assertEquals(1, displayNameQueries.get())
        assertTrue(content.contentEquals(written.toByteArray()))
        val completed = found(fixture.owner.broker.query(request.ref))
        assertEquals(AndroidActivityRequestState.Completed, completed.state)
        assertEquals(
            payload.manifest.fileName,
            (
                completed.terminalOutcome as
                    AndroidActivityRequestTerminalOutcome.DiagnosticsExport
                ).result.fileName,
        )
        assertEquals(0L, fixture.owner.broker.diagnosticsSensitiveByteCount())
        content.fill(0)
        exportOwner.close()
        fixture.owner.close()
    }

    @Test
    fun `OP210 returns exact plain normalized and user renamed safe provider basenames`() {
        listOf(
            "netpilot-diagnostics.txt",
            "netpilot-diagnostics.plain",
            "my-report.txt",
            "netpilot-diagnostics (1).txt",
            "${"x".repeat(251)}.txt",
        ).forEachIndexed { index, actualFileName ->
            val fixture = fixture()
            val claimed = diagnosticsClaim(fixture, index = 100 + index)
            val owner = AndroidDiagnosticsExportAsyncOwner(
                broker = fixture.owner.broker,
                execution = ImmediateDiagnosticsExecutionPort(reject = false),
                deadlines = FakeDiagnosticsDeadlinePort(),
                clock = fixture.clock,
            )

            owner.admit(claimed.claim) {
                AndroidDiagnosticsExportDocumentWriteReceipt(actualFileName)
            }

            val completed = found(fixture.owner.broker.query(claimed.request.ref))
            assertEquals(AndroidActivityRequestState.Completed, completed.state)
            assertEquals(
                actualFileName,
                (
                    completed.terminalOutcome as
                        AndroidActivityRequestTerminalOutcome.DiagnosticsExport
                    ).result.fileName,
            )
            assertEquals(AndroidDiagnosticsExportTerminalKind.Succeeded, owner.snapshot().lastTerminal?.kind)
            owner.close()
            fixture.owner.close()
        }
    }

    @Test
    fun `OP210 rejects unsafe writer receipts and display name query failure before writing`() {
        listOf(
            "",
            " report.txt",
            "../report.txt",
            "a\nb.txt",
            "a\u0001b.txt",
            "a\u007fb.txt",
            "a\u0085b.txt",
            ".",
            "..",
            "x".repeat(256),
        ).forEachIndexed { index, actualFileName ->
            val fixture = fixture()
            val claimed = diagnosticsClaim(fixture, index = 110 + index)
            val owner = AndroidDiagnosticsExportAsyncOwner(
                broker = fixture.owner.broker,
                execution = ImmediateDiagnosticsExecutionPort(reject = false),
                deadlines = FakeDiagnosticsDeadlinePort(),
                clock = fixture.clock,
            )

            owner.admit(claimed.claim) {
                AndroidDiagnosticsExportDocumentWriteReceipt(actualFileName)
            }

            val failed = found(fixture.owner.broker.query(claimed.request.ref))
            assertEquals(AndroidActivityRequestState.Failed, failed.state)
            assertEquals("DIAGNOSTICS_EXPORT_FILE_NAME_UNSAFE", failed.terminalFailure?.code)
            assertFalse(requireNotNull(failed.terminalFailure).retryable)
            assertEquals(
                AndroidDiagnosticsExportTerminalKind.WriterReceiptRejected,
                owner.snapshot().lastTerminal?.kind,
            )
            owner.close()
            fixture.owner.close()
        }

        val fixture = fixture()
        val claimed = diagnosticsClaim(fixture, index = 120)
        val destinationOpenCount = AtomicInteger(0)
        val owner = AndroidDiagnosticsExportAsyncOwner(
            broker = fixture.owner.broker,
            execution = ImmediateDiagnosticsExecutionPort(reject = false),
            deadlines = FakeDiagnosticsDeadlinePort(),
            clock = fixture.clock,
        )
        owner.admit(
            claimed.claim,
            AndroidDiagnosticsExportStreamDocumentWriter(
                openDestination = {
                    destinationOpenCount.incrementAndGet()
                    ByteArrayOutputStream()
                },
                queryDisplayName = { null },
            ),
        )

        val queryFailed = found(fixture.owner.broker.query(claimed.request.ref))
        assertEquals(AndroidActivityRequestState.Failed, queryFailed.state)
        assertEquals("DIAGNOSTICS_EXPORT_IO_FAILED", queryFailed.terminalFailure?.code)
        assertTrue(requireNotNull(queryFailed.terminalFailure).retryable)
        assertEquals(0, destinationOpenCount.get())
        assertEquals(
            AndroidDiagnosticsExportTerminalKind.WriterFailed,
            owner.snapshot().lastTerminal?.kind,
        )
        owner.close()
        fixture.owner.close()
    }

    @Test
    fun `OP210 destination policy rejects non-content callbacks before writer admission`() {
        assertTrue(
            AndroidDiagnosticsExportDestinationUriPolicy.matchesCallback(
                callbackURI = "content://documents/report",
                callbackScheme = "content",
                claimedURI = "content://documents/report",
            ),
        )
        listOf(
            Triple("file:///data/user/0/app.netpilot/files/report", "file", "file"),
            Triple("https://example.test/report", "https", "http"),
            Triple("documents/report", null, "empty"),
            Triple("CONTENT://documents/report", "CONTENT", "case-drifted"),
        ).forEach { (destinationURI, scheme, label) ->
            assertFalse(
                "$label callback passed the claim policy",
                AndroidDiagnosticsExportDestinationUriPolicy.accepts(destinationURI),
            )
            assertFalse(
                "$label callback passed the runtime policy",
                AndroidDiagnosticsExportDestinationUriPolicy.matchesCallback(
                    callbackURI = destinationURI,
                    callbackScheme = scheme,
                    claimedURI = destinationURI,
                ),
            )

            val fixture = fixture()
            val framework = FakeFrameworkPort()
            val activity = fixture.owner.attachActivity(framework)
            activity.onResume()
            val content = "destination policy $label".toByteArray(Charsets.UTF_8)
            val request = intent(exportPayload(content), index = 130 + label.length)
            accepted(
                fixture.owner.broker.beginDiagnosticsExport(
                    request,
                    exportChunk(0, content),
                ),
            )
            val result = activity.onDiagnosticsExportActivityResult(
                AndroidActivityRequestFrameworkLauncher.DIAGNOSTICS_EXPORT_REQUEST_CODE,
                successful = true,
                destinationURI = destinationURI,
            )
            val queryCount = AtomicInteger(0)
            val openCount = AtomicInteger(0)
            val writeCount = AtomicInteger(0)
            val unexpectedOwner = if (result is AndroidDiagnosticsExportWriteClaimResult.Claimed) {
                AndroidDiagnosticsExportAsyncOwner(
                    broker = fixture.owner.broker,
                    execution = ImmediateDiagnosticsExecutionPort(reject = false),
                    deadlines = FakeDiagnosticsDeadlinePort(),
                    clock = fixture.clock,
                ).also { owner ->
                    owner.admit(
                        result.claim,
                        AndroidDiagnosticsExportStreamDocumentWriter(
                            queryDisplayName = {
                                queryCount.incrementAndGet()
                                "report.txt"
                            },
                            openDestination = {
                                openCount.incrementAndGet()
                                object : java.io.OutputStream() {
                                    override fun write(value: Int) {
                                        writeCount.incrementAndGet()
                                    }

                                    override fun write(
                                        bytes: ByteArray,
                                        offset: Int,
                                        length: Int,
                                    ) {
                                        writeCount.addAndGet(length)
                                    }
                                }
                            },
                        ),
                    )
                }
            } else {
                null
            }
            unexpectedOwner?.close()

            assertEquals("$label callback reached provider query", 0, queryCount.get())
            assertEquals("$label callback reached provider open", 0, openCount.get())
            assertEquals("$label callback reached provider write", 0, writeCount.get())
            val terminalized = result as AndroidDiagnosticsExportWriteClaimResult.Terminalized
            assertEquals(AndroidActivityRequestState.Failed, terminalized.receipt.state)
            assertEquals(
                "DIAGNOSTICS_EXPORT_DESTINATION_INVALID",
                terminalized.receipt.terminalFailure?.code,
            )
            assertEquals(0L, fixture.owner.broker.diagnosticsSensitiveByteCount())
            content.fill(0)
            fixture.owner.close()
        }
    }

    @Test
    fun `OP210 intent MIME mapping rejects drift and preserves canonical manifest MIME`() {
        assertEquals(
            "text/plain",
            AndroidDiagnosticsExportIntentCodec.platformMediaType(
                AndroidActivityDiagnosticsExportManifest.MEDIA_TYPE_UTF8_TEXT,
            ),
        )
        for (name in listOf("profile.yaml", "profile.YML", "work.profile.YaMl")) {
            assertEquals("*/*", AndroidDiagnosticsExportIntentCodec.platformMediaType(
                AndroidActivityDiagnosticsExportManifest.MEDIA_TYPE_UTF8_TEXT, name))
        }
        listOf("", "text/plain", "text/html", "image/png", "text/plain; charset=UTF-8")
            .forEach { mediaType ->
                assertThrows(IllegalArgumentException::class.java) {
                    AndroidDiagnosticsExportIntentCodec.platformMediaType(mediaType)
                }
            }
    }

    @Test
    fun `OP210 launches one document request and cancellation or launch exception is terminal`() {
        run {
            val fixture = fixture()
            val framework = FakeFrameworkPort()
            val activity = fixture.owner.attachActivity(framework)
            activity.onResume()
            val content = "cancelled export".toByteArray(Charsets.UTF_8)
            val request = intent(exportPayload(content), index = 41)
            accepted(
                fixture.owner.broker.beginDiagnosticsExport(
                    request,
                    exportChunk(0, content),
                ),
            )

            assertEquals(1, framework.diagnosticsExportLaunches.size)
            val cancelled = activity.onDiagnosticsExportActivityResult(
                requestCode = AndroidActivityRequestFrameworkLauncher.DIAGNOSTICS_EXPORT_REQUEST_CODE,
                successful = false,
                destinationURI = null,
            ) as AndroidDiagnosticsExportWriteClaimResult.Terminalized

            assertEquals(AndroidActivityRequestState.Cancelled, cancelled.receipt.state)
            assertEquals(
                AndroidActivityRequestState.Cancelled,
                found(fixture.owner.broker.query(request.ref)).state,
            )
            assertEquals(1, framework.diagnosticsExportLaunches.size)
            content.fill(0)
            fixture.owner.close()
        }

        run {
            val fixture = fixture()
            val framework = FakeFrameworkPort().apply {
                diagnosticsExportFailure = SecurityException("document provider denied launch")
            }
            val activity = fixture.owner.attachActivity(framework)
            activity.onResume()
            val content = "launch failure".toByteArray(Charsets.UTF_8)
            val request = intent(exportPayload(content), index = 42)
            val failed = accepted(
                fixture.owner.broker.beginDiagnosticsExport(
                    request,
                    exportChunk(0, content),
                ),
            )

            assertEquals(1, framework.diagnosticsExportLaunches.size)
            assertEquals(AndroidActivityRequestState.Failed, failed.state)
            assertEquals("ACTIVITY_LAUNCH_FAILED", failed.terminalFailure?.code)
            assertEquals(
                AndroidActivityRequestCallbackRejection.NoMatchingRequest,
                (
                    activity.onDiagnosticsExportActivityResult(
                        requestCode =
                            AndroidActivityRequestFrameworkLauncher.DIAGNOSTICS_EXPORT_REQUEST_CODE,
                        successful = true,
                        destinationURI = "content://documents/late",
                    ) as AndroidDiagnosticsExportWriteClaimResult.Rejected
                    ).reason,
            )
            content.fill(0)
            fixture.owner.close()
        }
    }

    @Test
    fun `OP210 asynchronous writer failure and executor rejection are terminal`() {
        listOf(false, true).forEachIndexed { index, rejectExecutor ->
            val fixture = fixture()
            val activity = fixture.owner.attachActivity(FakeFrameworkPort())
            activity.onResume()
            val content = "writer failure $index".toByteArray(Charsets.UTF_8)
            val request = intent(exportPayload(content), index = index + 1)
            accepted(
                fixture.owner.broker.beginDiagnosticsExport(
                    request,
                    exportChunk(0, content),
                ),
            )
            val claim = (
                activity.onDiagnosticsExportActivityResult(
                    AndroidActivityRequestFrameworkLauncher.DIAGNOSTICS_EXPORT_REQUEST_CODE,
                    successful = true,
                    destinationURI = "content://documents/failure-$index",
                ) as AndroidDiagnosticsExportWriteClaimResult.Claimed
                ).claim
            val exportOwner = AndroidDiagnosticsExportAsyncOwner(
                broker = fixture.owner.broker,
                execution = ImmediateDiagnosticsExecutionPort(rejectExecutor),
                deadlines = FakeDiagnosticsDeadlinePort(),
                clock = fixture.clock,
            )
            val io = AndroidDiagnosticsExportIoCoordinator(owner = exportOwner)

            io.submit(claim) { throw IllegalStateException("write denied") }

            val failed = found(fixture.owner.broker.query(request.ref))
            assertEquals(AndroidActivityRequestState.Failed, failed.state)
            assertEquals(
                if (rejectExecutor) {
                    "DIAGNOSTICS_EXPORT_IO_UNAVAILABLE"
                } else {
                    "DIAGNOSTICS_EXPORT_IO_FAILED"
                },
                failed.terminalFailure?.code,
            )
            assertEquals(0L, fixture.owner.broker.diagnosticsSensitiveByteCount())
            content.fill(0)
            exportOwner.close()
            fixture.owner.close()
        }

    }

    @Test
    fun `OP210 accepted work that never starts reaches an exact start terminal and cannot run late`() {
        val fixture = fixture()
        val claimed = diagnosticsClaim(fixture, index = 21)
        val execution = QueuedDiagnosticsExecutionPort()
        val deadlines = FakeDiagnosticsDeadlinePort()
        val owner = AndroidDiagnosticsExportAsyncOwner(
            broker = fixture.owner.broker,
            execution = execution,
            deadlines = deadlines,
            clock = fixture.clock,
            startTimeoutMs = 10,
            totalTimeoutMs = 100,
        )
        val writes = AtomicInteger(0)

        assertTrue(
            owner.admit(claimed.claim) {
                writes.incrementAndGet()
                writerReceipt(claimed.claim)
            } is
                AndroidDiagnosticsExportAdmission.Accepted,
        )
        assertEquals(listOf(100L, 10L), deadlines.delays)

        deadlines.runAt(1)
        val failed = found(fixture.owner.broker.query(claimed.request.ref))
        assertEquals(AndroidActivityRequestState.Failed, failed.state)
        assertEquals("DIAGNOSTICS_EXPORT_IO_START_TIMEOUT", failed.terminalFailure?.code)
        assertEquals(AndroidDiagnosticsExportTerminalKind.StartDeadlineExceeded, owner.snapshot().lastTerminal?.kind)
        assertEquals(1L, owner.snapshot().startTimeoutCount)

        execution.runRemoved()
        assertEquals(0, writes.get())
        assertEquals(0L, fixture.owner.broker.diagnosticsSensitiveByteCount())
        owner.close()
        fixture.owner.close()
    }

    @Test
    fun `OP210 owner has exact capacity and coalesces only the same claim`() {
        val fixture = fixture()
        val first = diagnosticsClaim(fixture, index = 22)
        val execution = HoldingDiagnosticsExecutionPort()
        val owner = AndroidDiagnosticsExportAsyncOwner(
            broker = fixture.owner.broker,
            execution = execution,
            deadlines = FakeDiagnosticsDeadlinePort(),
            clock = fixture.clock,
            capacity = 1,
        )

        val firstAdmission = owner.admit(first.claim) { writerReceipt(first.claim) }
        assertTrue(firstAdmission is AndroidDiagnosticsExportAdmission.Accepted)
        val replay = owner.admit(first.claim) { error("coalesced writer must not replace the owner") }
        assertEquals(
            (firstAdmission as AndroidDiagnosticsExportAdmission.Accepted).ticket,
            (replay as AndroidDiagnosticsExportAdmission.Coalesced).owner,
        )
        fixture.owner.broker.failDiagnosticsExportWrite(
            first.claim,
            AndroidActivityRequestFailure(
                code = "DIAGNOSTICS_EXPORT_IO_FAILED",
                message = "test authority terminalized the first writer",
                retryable = true,
            ),
        )
        val second = diagnosticsClaim(fixture, index = 23)
        val rejected = owner.admit(second.claim) { writerReceipt(second.claim) }

        assertEquals(
            AndroidDiagnosticsExportTerminalKind.RejectedCapacity,
            (rejected as AndroidDiagnosticsExportAdmission.Rejected).terminal.kind,
        )
        assertEquals(1, owner.snapshot().tasks.size)
        assertEquals(1L, owner.snapshot().coalescedCount)
        assertEquals(
            "DIAGNOSTICS_EXPORT_IO_CAPACITY_EXCEEDED",
            found(fixture.owner.broker.query(second.request.ref)).terminalFailure?.code,
        )
        owner.close()
        fixture.owner.close()
    }

    @Test
    fun `OP210 running total timeout is outcome unknown and fences late completion`() {
        val fixture = fixture()
        val claimed = diagnosticsClaim(fixture, index = 25)
        val execution = QueuedDiagnosticsExecutionPort()
        val deadlines = FakeDiagnosticsDeadlinePort()
        val owner = AndroidDiagnosticsExportAsyncOwner(
            broker = fixture.owner.broker,
            execution = execution,
            deadlines = deadlines,
            clock = fixture.clock,
            startTimeoutMs = 10,
            totalTimeoutMs = 100,
        )
        val started = CountDownLatch(1)
        val release = CountDownLatch(1)
        owner.admit(claimed.claim) {
            started.countDown()
            awaitIgnoringInterrupts(release)
            writerReceipt(claimed.claim)
        }

        val runner = Thread(execution::run)
        runner.start()
        assertTrue(started.await(1, TimeUnit.SECONDS))
        deadlines.runAt(0)

        val failed = found(fixture.owner.broker.query(claimed.request.ref))
        assertEquals("DIAGNOSTICS_EXPORT_IO_OUTCOME_UNKNOWN", failed.terminalFailure?.code)
        assertFalse(requireNotNull(failed.terminalFailure).retryable)
        assertEquals(AndroidDiagnosticsExportTerminalKind.TimedOutOutcomeUnknown, owner.snapshot().lastTerminal?.kind)
        release.countDown()
        runner.join(1_000)
        assertEquals(1L, owner.snapshot().lateCompletionCount)
        assertEquals(
            "DIAGNOSTICS_EXPORT_IO_OUTCOME_UNKNOWN",
            found(fixture.owner.broker.query(claimed.request.ref)).terminalFailure?.code,
        )
        owner.close()
        fixture.owner.close()
    }

    @Test
    fun `OP210 one permanently blocked provider is retired before a later write starts`() {
        val fixture = fixture()
        val first = diagnosticsClaim(fixture, index = 26)
        val deadlines = FakeDiagnosticsDeadlinePort()
        val owner = AndroidDiagnosticsExportAsyncOwner(
            broker = fixture.owner.broker,
            execution = AndroidDiagnosticsExportBoundedExecutionPort(),
            deadlines = deadlines,
            clock = fixture.clock,
            startTimeoutMs = 50,
            totalTimeoutMs = 100,
        )
        val firstStarted = CountDownLatch(1)
        val releaseFirst = CountDownLatch(1)
        val secondCompleted = CountDownLatch(1)
        try {
            owner.admit(first.claim) {
                firstStarted.countDown()
                awaitIgnoringInterrupts(releaseFirst)
                writerReceipt(first.claim)
            }
            assertTrue(firstStarted.await(1, TimeUnit.SECONDS))
            deadlines.runAt(0)

            val second = diagnosticsClaim(fixture, index = 27)
            assertTrue(
                owner.admit(second.claim) {
                    secondCompleted.countDown()
                    writerReceipt(second.claim)
                } is AndroidDiagnosticsExportAdmission.Accepted,
            )
            assertTrue(secondCompleted.await(1, TimeUnit.SECONDS))
            assertTrue(
                awaitRequestState(
                    fixture.owner.broker,
                    second.request.ref,
                    AndroidActivityRequestState.Completed,
                ),
            )
            assertEquals(
                AndroidActivityRequestState.Completed,
                found(fixture.owner.broker.query(second.request.ref)).state,
            )
            assertEquals(
                "DIAGNOSTICS_EXPORT_IO_OUTCOME_UNKNOWN",
                found(fixture.owner.broker.query(first.request.ref)).terminalFailure?.code,
            )
        } finally {
            releaseFirst.countDown()
            owner.close()
            fixture.owner.close()
        }
    }

    @Test
    fun `OP210 deadline rejection and close publish exact terminal failures`() {
        run {
            val fixture = fixture()
            val claimed = diagnosticsClaim(fixture, index = 28)
            val owner = AndroidDiagnosticsExportAsyncOwner(
                broker = fixture.owner.broker,
                execution = HoldingDiagnosticsExecutionPort(),
                deadlines = RejectingDiagnosticsDeadlinePort,
                clock = fixture.clock,
            )
            val rejected = owner.admit(claimed.claim) { writerReceipt(claimed.claim) }
            assertEquals(
                AndroidDiagnosticsExportTerminalKind.RejectedDeadlineLane,
                (rejected as AndroidDiagnosticsExportAdmission.Rejected).terminal.kind,
            )
            assertEquals(
                "DIAGNOSTICS_EXPORT_IO_DEADLINE_UNAVAILABLE",
                found(fixture.owner.broker.query(claimed.request.ref)).terminalFailure?.code,
            )
            owner.close()
            fixture.owner.close()
        }

        run {
            val fixture = fixture()
            val claimed = diagnosticsClaim(fixture, index = 29)
            val execution = QueuedDiagnosticsExecutionPort()
            val owner = AndroidDiagnosticsExportAsyncOwner(
                broker = fixture.owner.broker,
                execution = execution,
                deadlines = FakeDiagnosticsDeadlinePort(),
                clock = fixture.clock,
            )
            owner.admit(claimed.claim) { error("closed pending work must not run") }
            owner.close()
            assertEquals(
                "DIAGNOSTICS_EXPORT_IO_OWNER_CLOSED",
                found(fixture.owner.broker.query(claimed.request.ref)).terminalFailure?.code,
            )
            execution.runRemoved()
            fixture.owner.close()
        }
    }

    @Test
    fun `OP211 uses fixed request code and process owned read survives recreation`() {
        val fixture = fixture()
        val oldFramework = FakeFrameworkPort()
        val oldActivity = fixture.owner.attachActivity(oldFramework)
        oldActivity.onResume()
        val request = intent(AndroidActivityRequestPayload.PickProfileFile, index = 1)
        accepted(fixture.owner.broker.begin(request))

        assertEquals(
            listOf(AndroidActivityRequestFrameworkLauncher.PROFILE_FILE_REQUEST_CODE),
            oldFramework.profileFilePickerRequestCodes,
        )
        val replacementFramework = FakeFrameworkPort()
        val replacement = fixture.owner.attachActivity(replacementFramework)
        assertTrue(replacementFramework.profileFilePickerRequestCodes.isEmpty())
        assertEquals(
            AndroidActivityRequestCallbackRejection.StaleActivityGeneration,
            (
                oldActivity.onProfileFileActivityResult(
                    AndroidActivityRequestFrameworkLauncher.PROFILE_FILE_REQUEST_CODE,
                    successful = true,
                    sourceURI = "content://profiles/stale",
                ) as AndroidProfileFileReadClaimResult.Rejected
                ).reason,
        )
        val claimed = replacement.onProfileFileActivityResult(
            AndroidActivityRequestFrameworkLauncher.PROFILE_FILE_REQUEST_CODE,
            successful = true,
            sourceURI = "content://profiles/current",
        ) as AndroidProfileFileReadClaimResult.Claimed
        val queued = QueuedProfileFileExecutor()
        val io = AndroidProfileFileReadIoCoordinator(
            broker = fixture.owner.broker,
            executor = queued,
            uploader = passingProfileUploader(),
            clock = fixture.clock,
        )
        assertTrue(
            io.submit(
                claim = claimed.claim,
                reader = AndroidProfileFileDocumentReader {
                    stagedProfile(
                        sourceName = "profile.yaml",
                        content = "proxies: []\nrules: []\n",
                    )
                },
            ),
        )

        val third = fixture.owner.attachActivity(FakeFrameworkPort())
        assertEquals(
            AndroidActivityRequestCallbackRejection.NoMatchingRequest,
            rejected(third.onResume()),
        )
        queued.run()

        val completed = found(fixture.owner.broker.query(request.ref))
        val result = (completed.terminalOutcome as AndroidActivityRequestTerminalOutcome.ProfileFile).result
        assertEquals(AndroidActivityRequestState.Completed, completed.state)
        assertEquals("profile.yaml", result.sourceName)
        assertEquals(22L, result.contentLease.descriptor.contentSizeBytes)
        assertEquals(
            AndroidActivityRequestCallbackRejection.RequestAlreadyTerminal,
            rejected(
                fixture.owner.broker.completeProfileFileRead(
                    claimed.claim,
                    pickedProfile("late.yaml", "rules: []"),
                ),
            ),
        )
        fixture.owner.close()
    }

    @Test
    fun `OP211 cancellation reader failure and executor rejection are terminal`() {
        run {
            val fixture = fixture()
            val activity = fixture.owner.attachActivity(FakeFrameworkPort())
            activity.onResume()
            val request = intent(AndroidActivityRequestPayload.PickProfileFile, index = 1)
            accepted(fixture.owner.broker.begin(request))

            val cancelled = activity.onProfileFileActivityResult(
                AndroidActivityRequestFrameworkLauncher.PROFILE_FILE_REQUEST_CODE,
                successful = false,
                sourceURI = null,
            ) as AndroidProfileFileReadClaimResult.Terminalized

            assertEquals(AndroidActivityRequestState.Cancelled, cancelled.receipt.state)
            assertEquals(
                AndroidActivityRequestCallbackRejection.NoMatchingRequest,
                (
                    activity.onProfileFileActivityResult(
                        AndroidActivityRequestFrameworkLauncher.PROFILE_FILE_REQUEST_CODE,
                        successful = true,
                        sourceURI = "content://profiles/late",
                    ) as AndroidProfileFileReadClaimResult.Rejected
                    ).reason,
            )
            fixture.owner.close()
        }

        listOf(false, true).forEachIndexed { index, rejectExecutor ->
            val fixture = fixture()
            val activity = fixture.owner.attachActivity(FakeFrameworkPort())
            activity.onResume()
            val request = intent(AndroidActivityRequestPayload.PickProfileFile, index = index + 1)
            accepted(fixture.owner.broker.begin(request))
            val claim = (
                activity.onProfileFileActivityResult(
                    AndroidActivityRequestFrameworkLauncher.PROFILE_FILE_REQUEST_CODE,
                    successful = true,
                    sourceURI = "content://profiles/failure-$index",
                ) as AndroidProfileFileReadClaimResult.Claimed
                ).claim
            val io = AndroidProfileFileReadIoCoordinator(
                broker = fixture.owner.broker,
                executor = AndroidProfileFileReadExecutor { _, action, _, _ ->
                    if (rejectExecutor) false else true.also { action() }
                },
                uploader = passingProfileUploader(),
                clock = fixture.clock,
            )

            io.submit(
                claim = claim,
                reader = AndroidProfileFileDocumentReader {
                    throw IllegalStateException("reader denied")
                },
            )

            val failed = found(fixture.owner.broker.query(request.ref))
            assertEquals(AndroidActivityRequestState.Failed, failed.state)
            assertEquals(
                if (rejectExecutor) "PROFILE_FILE_READER_UNAVAILABLE" else "PROFILE_FILE_READ_FAILED",
                failed.terminalFailure?.code,
            )
            fixture.owner.close()
        }

        listOf(
            AndroidProfileFileSourceInvalidException("private-provider-detail"),
            MalformedInputException(1),
        ).forEach { sourceFailure ->
            val fixture = fixture()
            val activity = fixture.owner.attachActivity(FakeFrameworkPort())
            activity.onResume()
            val request = intent(AndroidActivityRequestPayload.PickProfileFile, index = 3)
            accepted(fixture.owner.broker.begin(request))
            val claim = (
                activity.onProfileFileActivityResult(
                    AndroidActivityRequestFrameworkLauncher.PROFILE_FILE_REQUEST_CODE,
                    successful = true,
                    sourceURI = "content://profiles/invalid",
                ) as AndroidProfileFileReadClaimResult.Claimed
                ).claim
            AndroidProfileFileReadIoCoordinator(
                broker = fixture.owner.broker,
                executor = AndroidProfileFileReadExecutor { _, action, _, _ -> true.also { action() } },
                uploader = passingProfileUploader(),
                clock = fixture.clock,
            ).submit(
                claim = claim,
                reader = AndroidProfileFileDocumentReader {
                    throw sourceFailure
                },
            )

            val failed = found(fixture.owner.broker.query(request.ref))
            assertEquals("PROFILE_FILE_SOURCE_INVALID", failed.terminalFailure?.code)
            assertEquals("selected profile file is invalid", failed.terminalFailure?.message)
            assertFalse(requireNotNull(failed.terminalFailure).retryable)
            fixture.owner.close()
        }

        run {
            val fixture = fixture()
            val activity = fixture.owner.attachActivity(FakeFrameworkPort())
            activity.onResume()
            val request = intent(AndroidActivityRequestPayload.PickProfileFile, index = 4)
            accepted(fixture.owner.broker.begin(request))
            val claim = (
                activity.onProfileFileActivityResult(
                    AndroidActivityRequestFrameworkLauncher.PROFILE_FILE_REQUEST_CODE,
                    successful = true,
                    sourceURI = "content://profiles/host-invariant",
                ) as AndroidProfileFileReadClaimResult.Claimed
                ).claim
            AndroidProfileFileReadIoCoordinator(
                broker = fixture.owner.broker,
                executor = AndroidProfileFileReadExecutor { _, action, _, _ -> true.also { action() } },
                uploader = passingProfileUploader(),
                clock = fixture.clock,
            ).submit(
                claim = claim,
                reader = AndroidProfileFileDocumentReader {
                    throw IllegalArgumentException("Host invariant failed")
                },
            )

            val failed = found(fixture.owner.broker.query(request.ref))
            assertEquals("PROFILE_FILE_READ_FAILED", failed.terminalFailure?.code)
            assertEquals("profile file document read failed", failed.terminalFailure?.message)
            assertTrue(requireNotNull(failed.terminalFailure).retryable)
            fixture.owner.close()
        }
    }

    @Test
    fun `OP211 reports denial of the selected file read grant without uploading`() {
        val fixture = fixture()
        val activity = fixture.owner.attachActivity(FakeFrameworkPort())
        activity.onResume()
        val request = intent(AndroidActivityRequestPayload.PickProfileFile, index = 1)
        accepted(fixture.owner.broker.begin(request))
        val claim = (
            activity.onProfileFileActivityResult(
                AndroidActivityRequestFrameworkLauncher.PROFILE_FILE_REQUEST_CODE,
                successful = true,
                sourceURI = "content://profiles/private",
            ) as AndroidProfileFileReadClaimResult.Claimed
            ).claim
        var uploaded = false
        val io = AndroidProfileFileReadIoCoordinator(
            broker = fixture.owner.broker,
            executor = AndroidProfileFileReadExecutor { _, action, _, _ -> true.also { action() } },
            uploader = AndroidProfileContentUploader {
                uploaded = true
                error("file read must succeed before upload")
            },
            clock = fixture.clock,
        )
        io.submit(
            claim = claim,
            reader = AndroidProfileFileDocumentReader {
                throw AndroidProfileFilePermissionDeniedException()
            },
        )

        val failed = found(fixture.owner.broker.query(request.ref))
        assertEquals(AndroidActivityRequestState.Failed, failed.state)
        val failure = requireNotNull(failed.terminalFailure)
        assertEquals("PROFILE_FILE_PERMISSION_DENIED", failure.code)
        assertEquals("Android denied read access to the selected profile file", failure.message)
        assertTrue(failure.retryable)
        assertFalse(uploaded)
        fixture.owner.close()
    }

    @Test
    fun `OP211 oversized read reports safe terminal transfer failure without upload`() {
        val fixture = fixture()
        val activity = fixture.owner.attachActivity(FakeFrameworkPort())
        activity.onResume()
        val request = intent(AndroidActivityRequestPayload.PickProfileFile, index = 5)
        accepted(fixture.owner.broker.begin(request))
        val claim = (
            activity.onProfileFileActivityResult(
                AndroidActivityRequestFrameworkLauncher.PROFILE_FILE_REQUEST_CODE,
                successful = true,
                sourceURI = "content://profiles/private-provider-detail",
            ) as AndroidProfileFileReadClaimResult.Claimed
            ).claim
        val directory = stagingDirectory()
        lateinit var buffer: ByteArray
        val decoder = AndroidProfileFileDocumentDecoder(
            stagingDirectory = directory,
            bufferFactory = { size -> ByteArray(size).also { buffer = it } },
            nonce = { "5".repeat(32) },
        )
        var uploadCalls = 0
        var cancellations = 0
        try {
            val accepted = AndroidProfileFileReadIoCoordinator(
                broker = fixture.owner.broker,
                executor = AndroidProfileFileReadExecutor { _, action, _, _ -> true.also { action() } },
                uploader = AndroidProfileContentUploader {
                    uploadCalls++
                    error("oversized source must not upload")
                },
                clock = fixture.clock,
            ).submit(
                claim = claim,
                reader = AndroidProfileFileDocumentReader {
                    decoder.decode(
                        "private-provider-detail.txt",
                        ByteArrayInputStream(
                            ByteArray(AndroidStagedProfileFileActivityResult.MAX_CONTENT_BYTES + 1) {
                                'a'.code.toByte()
                            },
                        ),
                    )
                },
                cancellation = AndroidProfileFileReadCancellation { cancellations++ },
            )

            assertTrue(accepted)
            val failed = found(fixture.owner.broker.query(request.ref))
            assertEquals(AndroidActivityRequestState.Failed, failed.state)
            val failure = requireNotNull(failed.terminalFailure)
            assertEquals("PROFILE_FILE_TOO_LARGE", failure.code)
            assertEquals("selected profile file exceeds 4194304 byte transfer limit", failure.message)
            assertFalse(failure.retryable)
            assertFalse(failure.message.contains("private-provider-detail"))
            assertNull(failed.terminalOutcome)
            assertEquals(0, uploadCalls)
            assertEquals(1, cancellations)
            assertTrue(buffer.all { it == 0.toByte() })
            assertTrue(directory.listFiles().orEmpty().isEmpty())
            assertEquals(failure, found(fixture.owner.broker.query(request.ref)).terminalFailure)
        } finally {
            fixture.owner.close()
            directory.delete()
        }
    }

    @Test
    fun `OP211 read timeout closes its source and fences late completion`() {
        val fixture = fixture()
        val activity = fixture.owner.attachActivity(FakeFrameworkPort())
        activity.onResume()
        val request = intent(AndroidActivityRequestPayload.PickProfileFile, index = 1)
        accepted(fixture.owner.broker.begin(request))
        val claim = (
            activity.onProfileFileActivityResult(
                AndroidActivityRequestFrameworkLauncher.PROFILE_FILE_REQUEST_CODE,
                successful = true,
                sourceURI = "content://profiles/timeout",
            ) as AndroidProfileFileReadClaimResult.Claimed
            ).claim
        val queued = QueuedProfileFileExecutor()
        val cancellations = AtomicInteger(0)
        val releasedLeases = AtomicInteger(0)
        val uploader = object : AndroidProfileContentUploader {
            override fun upload(
                staged: AndroidStagedProfileFileActivityResult,
            ): AndroidPickedProfileFileActivityResult = try {
                pickedProfile(
                    sourceName = staged.sourceName,
                    contentSizeBytes = staged.contentSizeBytes,
                    contentSha256 = staged.contentSha256,
                )
            } finally {
                staged.close()
            }

            override fun release(uploaded: AndroidPickedProfileFileActivityResult) {
                releasedLeases.incrementAndGet()
            }
        }
        val io = AndroidProfileFileReadIoCoordinator(
            broker = fixture.owner.broker,
            executor = queued,
            uploader = uploader,
            clock = fixture.clock,
            readTimeoutMs = 10,
        )
        assertTrue(
            io.submit(
                claim,
                AndroidProfileFileDocumentReader {
                    stagedProfile("late.yaml", "rules: []\n")
                },
                AndroidProfileFileReadCancellation { cancellations.incrementAndGet() },
            ),
        )

        queued.timeout()
        val timedOut = found(fixture.owner.broker.query(request.ref))
        assertEquals(AndroidActivityRequestState.Failed, timedOut.state)
        assertEquals("PROFILE_FILE_READ_TIMEOUT", timedOut.terminalFailure?.code)
        assertEquals(1, cancellations.get())

        queued.run()
        val afterLateRead = found(fixture.owner.broker.query(request.ref))
        assertEquals("PROFILE_FILE_READ_TIMEOUT", afterLateRead.terminalFailure?.code)
        assertEquals(1, cancellations.get())
        assertEquals(1, releasedLeases.get())
        fixture.owner.close()
    }

    @Test
    fun `blocked timeout cleanup never delays interruption or a later read deadline`() {
        val cleanupStarted = CountDownLatch(1)
        val releaseCleanup = CountDownLatch(1)
        val interrupted = CountDownLatch(1)
        val firstTimeout = AtomicInteger()
        val secondTimeout = CountDownLatch(1)
        AndroidBoundedProfileFileReadExecutor().use { executor ->
            try {
                assertTrue(executor.execute(100, action = {
                    try {
                        releaseCleanup.await()
                    } catch (_: InterruptedException) {
                        interrupted.countDown()
                    }
                }, commitTimeout = { firstTimeout.incrementAndGet() }, onTimeout = {
                    cleanupStarted.countDown()
                    awaitIgnoringInterrupts(releaseCleanup)
                }))
                assertTrue(cleanupStarted.await(2, TimeUnit.SECONDS))
                assertTrue(interrupted.await(2, TimeUnit.SECONDS))
                assertTrue(executor.execute(100, action = { awaitIgnoringInterrupts(releaseCleanup) },
                    commitTimeout = secondTimeout::countDown, onTimeout = {}))
                assertTrue(secondTimeout.await(2, TimeUnit.SECONDS))
                assertEquals(1, firstTimeout.get())
            } finally {
                releaseCleanup.countDown()
            }
        }
    }

    @Test
    fun `bounded OP211 executor lets one stalled provider yield and caps permanent stalls`() {
        val executor = AndroidBoundedProfileFileReadExecutor(maxConcurrentReads = 2)
        val firstStarted = CountDownLatch(1)
        val secondStarted = CountDownLatch(1)
        val firstTimedOut = CountDownLatch(1)
        val secondTimedOut = CountDownLatch(1)
        val release = CountDownLatch(1)
        try {
            assertTrue(
                executor.execute(
                    timeoutMs = 100,
                    action = {
                        firstStarted.countDown()
                        awaitIgnoringInterrupts(release)
                    },
                    commitTimeout = firstTimedOut::countDown,
                    onTimeout = {},
                ),
            )
            assertTrue(firstStarted.await(1, TimeUnit.SECONDS))
            assertTrue(firstTimedOut.await(1, TimeUnit.SECONDS))

            assertTrue(
                executor.execute(
                    timeoutMs = 100,
                    action = {
                        secondStarted.countDown()
                        awaitIgnoringInterrupts(release)
                    },
                    commitTimeout = secondTimedOut::countDown,
                    onTimeout = {},
                ),
            )
            assertTrue(secondStarted.await(1, TimeUnit.SECONDS))
            assertTrue(secondTimedOut.await(1, TimeUnit.SECONDS))
            assertFalse(
                executor.execute(
                    timeoutMs = 100,
                    action = {},
                    commitTimeout = {},
                    onTimeout = {},
                ),
            )
        } finally {
            release.countDown()
            executor.close()
        }
    }

    @Test
    fun `OP211 decoder canonicalizes an absolute staging directory alias before publication`() {
        val root = Files.createTempDirectory("netpilot-profile-staging-alias-")
            .toFile()
            .absoluteFile
        val aliasComponent = File(root, "alias").apply {
            assertTrue(mkdir())
        }
        val canonicalDirectory = File(root, "canonical").canonicalFile
        val aliasedDirectory = File(aliasComponent, "../canonical").absoluteFile
        assertFalse(aliasedDirectory == aliasedDirectory.canonicalFile)

        val decoded = AndroidProfileFileDocumentDecoder(
            stagingDirectory = aliasedDirectory,
            nonce = { "9".repeat(32) },
        ).decode(
            sourceName = "profile.yaml",
            input = ByteArrayInputStream("rules: []".toByteArray()),
        )
        try {
            assertEquals(canonicalDirectory, decoded.stagedFile.parentFile)
            assertEquals(decoded.stagedFile.canonicalFile, decoded.stagedFile.absoluteFile)
        } finally {
            decoded.close()
            canonicalDirectory.delete()
            aliasComponent.delete()
            root.delete()
        }
    }

    @Test
    fun `OP211 decoder enforces exact 4 MiB strict UTF8 and zeroes its buffer`() {
        assertEquals(4 * 1024 * 1024, AndroidStagedProfileFileActivityResult.MAX_CONTENT_BYTES)
        val exact = ByteArray(AndroidStagedProfileFileActivityResult.MAX_CONTENT_BYTES) {
            'a'.code.toByte()
        }
        lateinit var successBuffer: ByteArray
        val successDirectory = stagingDirectory()
        val successDecoder = AndroidProfileFileDocumentDecoder(
            stagingDirectory = successDirectory,
            bufferFactory = { size -> ByteArray(size).also { successBuffer = it } },
            nonce = { "1".repeat(32) },
        )
        val decoded = successDecoder.decode("profile.yaml", ByteArrayInputStream(exact))

        assertEquals(exact.size.toLong(), decoded.contentSizeBytes)
        assertEquals(exact.size.toLong(), decoded.stagedFile.length())
        assertTrue(successBuffer.all { byte -> byte == 0.toByte() })
        decoded.close()
        assertFalse(decoded.stagedFile.exists())
        successDirectory.delete()
        exact.fill(0)

        val oversized = ByteArray(AndroidStagedProfileFileActivityResult.MAX_CONTENT_BYTES + 1) { 1 }
        lateinit var oversizedBuffer: ByteArray
        val oversizedDirectory = stagingDirectory()
        val oversizedDecoder = AndroidProfileFileDocumentDecoder(
            stagingDirectory = oversizedDirectory,
            bufferFactory = { size -> ByteArray(size).also { oversizedBuffer = it } },
            nonce = { "2".repeat(32) },
        )
        val oversizedFailure = assertThrows(AndroidProfileFileTooLargeException::class.java) {
            oversizedDecoder.decode("profile.yaml", ByteArrayInputStream(oversized))
        }
        assertEquals("selected profile file exceeds 4194304 byte transfer limit", oversizedFailure.message)
        assertTrue(oversizedBuffer.all { byte -> byte == 0.toByte() })
        assertTrue(oversizedDirectory.listFiles().orEmpty().isEmpty())
        oversizedDirectory.delete()
        oversized.fill(0)

        lateinit var malformedBuffer: ByteArray
        val malformedDirectory = stagingDirectory()
        val malformedDecoder = AndroidProfileFileDocumentDecoder(
            stagingDirectory = malformedDirectory,
            bufferFactory = { size -> ByteArray(size).also { malformedBuffer = it } },
            nonce = { "3".repeat(32) },
        )
        assertThrows(MalformedInputException::class.java) {
            malformedDecoder.decode(
                "profile.yaml",
                ByteArrayInputStream(byteArrayOf(0xc3.toByte(), 0x28)),
            )
        }
        assertTrue(malformedBuffer.all { byte -> byte == 0.toByte() })
        assertTrue(malformedDirectory.listFiles().orEmpty().isEmpty())
        malformedDirectory.delete()
        val emptyDirectory = stagingDirectory()
        assertThrows(IllegalArgumentException::class.java) {
            AndroidProfileFileDocumentDecoder(
                stagingDirectory = emptyDirectory,
                nonce = { "4".repeat(32) },
            ).decode(
                "profile.yaml",
                ByteArrayInputStream(ByteArray(0)),
            )
        }
        assertTrue(emptyDirectory.listFiles().orEmpty().isEmpty())
        emptyDirectory.delete()
    }

    @Test
    fun `OP211 reads selected YAML when the provider omits the name or extension`() {
        val yaml = "mode: rule\nrules:\n  - MATCH,DIRECT\n".toByteArray()
        val directory = stagingDirectory()
        try {
            val decoder = AndroidProfileFileDocumentDecoder(stagingDirectory = directory)
            for ((displayName, expectedName) in listOf(null to "profile.yaml", "clash" to "clash")) {
                val document = AndroidCancelableProfileFileDocument(
                    readDisplayName = { displayName },
                    open = { ByteArrayInputStream(yaml) },
                    decode = decoder::decode,
                    cancelPlatform = {},
                )
                document.read().use { staged ->
                    assertEquals(expectedName, staged.sourceName)
                    assertEquals(yaml.size.toLong(), staged.contentSizeBytes)
                    assertArrayEquals(yaml, staged.stagedFile.readBytes())
                }
            }
            assertTrue(directory.listFiles().orEmpty().isEmpty())
        } finally {
            directory.deleteRecursively()
        }
    }

    @Test
    fun `OP211 display name policy sanitizes provider names and supplies a fallback`() {
        assertEquals(
            "profile_.yaml",
            AndroidProfileFileSourceMetadataPolicy.safeDisplayName("../profile\n.yaml"),
        )
        assertEquals(
            "profile.yaml",
            AndroidProfileFileSourceMetadataPolicy.safeDisplayName("."),
        )
        assertEquals(
            "profile.yaml",
            AndroidProfileFileSourceMetadataPolicy.safeDisplayName("a".repeat(256)),
        )
    }

    @Test
    fun `late framework result after expired receipt reclamation permits a new exact owner`() {
        listOf(false, true).forEach { successful ->
            assertReclaimedCallbackRecovery(successful, attemptEarlyReplacement = false)
        }
    }

    @Test
    fun `reclaimed request retains callback fence until old framework result is consumed`() {
        assertReclaimedCallbackRecovery(successful = true, attemptEarlyReplacement = true)
    }

    private fun assertReclaimedCallbackRecovery(successful: Boolean, attemptEarlyReplacement: Boolean) {
        val exportBytes = "safe fixture".toByteArray()
        listOf(
            AndroidActivityRequestPayload.EnsureNotificationPermission,
            exportPayload(exportBytes),
            AndroidActivityRequestPayload.PickProfileFile,
        ).forEach { payload ->
            val fixture = fixture()
            val framework = FakeFrameworkPort()
            val activity = fixture.owner.attachActivity(framework)
            activity.onResume()
            try {
                fun begin(index: Int): AndroidActivityRequestReceipt {
                    val request = intent(payload, index, fixture.clock.nowUnixMs)
                    return accepted(if (payload is AndroidActivityRequestPayload.ExportDiagnostics) {
                        fixture.owner.broker.beginDiagnosticsExport(request, exportChunk(0, exportBytes.copyOf()))
                    } else fixture.owner.broker.begin(request))
                }
                fun launches(): Int = framework.permissionRequestCodes.size +
                    framework.diagnosticsExportLaunches.size + framework.profileFilePickerRequestCodes.size

                val first = begin(1)
                assertEquals(AndroidActivityRequestState.Pending, first.state)
                assertEquals(1, launches())
                fixture.clock.nowUnixMs = first.ref.expiresUnixMs
                fixture.schedulePort.run(fixture.schedulePort.lastToken)
                assertEquals(AndroidActivityRequestState.Expired, found(fixture.owner.broker.query(first.ref)).state)
                fixture.clock.nowUnixMs += AndroidActivityRequestLimits.EXPIRED_RECEIPT_RETENTION_MS
                fixture.schedulePort.run(fixture.schedulePort.lastToken)
                assertEquals(AndroidActivityRequestQueryResult.NotFound, fixture.owner.broker.query(first.ref))

                val early = if (attemptEarlyReplacement) begin(2) else null
                early?.let { blocked ->
                    assertEquals(AndroidActivityRequestState.Failed, blocked.state)
                    assertEquals("ACTIVITY_LAUNCH_FAILED", blocked.terminalFailure?.code)
                    assertEquals("new request must not steal an outstanding framework callback", 1, launches())
                }

                val lateRejection = when (payload) {
                    AndroidActivityRequestPayload.EnsureNotificationPermission -> rejected(
                        activity.onRequestPermissionsResult(
                            AndroidActivityRequestFrameworkLauncher.NOTIFICATION_PERMISSION_REQUEST_CODE, successful,
                        ),
                    )
                    is AndroidActivityRequestPayload.ExportDiagnostics -> (
                        activity.onDiagnosticsExportActivityResult(
                            AndroidActivityRequestFrameworkLauncher.DIAGNOSTICS_EXPORT_REQUEST_CODE,
                            successful, if (successful) "content://documents/reclaimed" else null,
                        ) as AndroidDiagnosticsExportWriteClaimResult.Rejected
                    ).reason
                    AndroidActivityRequestPayload.PickProfileFile -> (
                        activity.onProfileFileActivityResult(
                            AndroidActivityRequestFrameworkLauncher.PROFILE_FILE_REQUEST_CODE,
                            successful, if (successful) "content://profiles/reclaimed" else null,
                        ) as AndroidProfileFileReadClaimResult.Rejected
                    ).reason
                    else -> error("unexpected callback fixture")
                }
                assertEquals(AndroidActivityRequestCallbackRejection.NoMatchingRequest, lateRejection)
                early?.let { blocked ->
                    assertEquals("old result must not settle replacement", blocked, found(fixture.owner.broker.query(blocked.ref)))
                }

                val replacement = begin(3)
                assertEquals(AndroidActivityRequestState.Pending, replacement.state)
                assertEquals(2, launches())
                val settled = when (payload) {
                    AndroidActivityRequestPayload.EnsureNotificationPermission -> applied(
                        activity.onRequestPermissionsResult(
                            AndroidActivityRequestFrameworkLauncher.NOTIFICATION_PERMISSION_REQUEST_CODE, false,
                        ),
                    )
                    is AndroidActivityRequestPayload.ExportDiagnostics -> (
                        activity.onDiagnosticsExportActivityResult(
                            AndroidActivityRequestFrameworkLauncher.DIAGNOSTICS_EXPORT_REQUEST_CODE, false, null,
                        ) as AndroidDiagnosticsExportWriteClaimResult.Terminalized
                    ).receipt
                    AndroidActivityRequestPayload.PickProfileFile -> (
                        activity.onProfileFileActivityResult(
                            AndroidActivityRequestFrameworkLauncher.PROFILE_FILE_REQUEST_CODE, false, null,
                        ) as AndroidProfileFileReadClaimResult.Terminalized
                    ).receipt
                    else -> error("unexpected callback fixture")
                }
                assertEquals(replacement.ref, settled.ref)
                assertTrue(settled.state in setOf(AndroidActivityRequestState.Completed, AndroidActivityRequestState.Cancelled))
            } finally {
                fixture.owner.close()
            }
        }
    }

    private fun fixture(): Fixture {
        val clock = FakeClock(NOW)
        val schedulePort = FakeSchedulePort()
        return Fixture(
            clock = clock,
            schedulePort = schedulePort,
            owner = AndroidProcessActivityRequestBrokerOwner(
                clock = clock,
                schedulePort = schedulePort,
                maxRequestTtlMs = 120_000,
            ),
        )
    }

    private fun settingsStatus(
        launch: AndroidActivityResumeFence,
        resumed: AndroidActivityResumeFence,
    ): AndroidSettingsActivityStatus = AndroidSettingsActivityStatus(
        requestedDestination = AndroidActivityBrokerSettingsDestination.General,
        launchedDestination = AndroidActivityBrokerSettingsDestination.General,
        requested = true,
        launched = true,
        launchFence = launch,
        resumedFence = resumed,
    )

    private fun intent(
        payload: AndroidActivityRequestPayload,
        index: Int,
        createdUnixMs: Long = NOW,
    ): AndroidActivityRequestIntent {
        val expiresUnixMs = createdUnixMs + 60_000
        val nonce = index.toString(16).padStart(32, '0')
        val ref = AndroidActivityRequestRef(
            logicalID = "a1:${payload.operation.number}:$createdUnixMs:$expiresUnixMs:$nonce",
            operation = payload.operation,
            payloadFingerprint = AndroidActivityRequestPayloadCanonicalizer.fingerprint(payload),
            createdUnixMs = createdUnixMs,
            expiresUnixMs = expiresUnixMs,
        )
        return AndroidActivityRequestIntent(ref, payload)
    }

    private fun exportPayload(content: ByteArray): AndroidActivityRequestPayload.ExportDiagnostics =
        AndroidActivityRequestPayload.ExportDiagnostics(
            AndroidActivityDiagnosticsExportManifest(
                fileName = "netpilot-diagnostics.txt",
                mediaType = AndroidActivityDiagnosticsExportManifest.MEDIA_TYPE_UTF8_TEXT,
                contentSizeBytes = content.size.toLong(),
                contentSha256 = AndroidActivityDiagnosticsExportChunk.sha256Fingerprint(content),
                chunkCount = 1,
            ),
        )

    private fun exportChunk(
        index: Int,
        content: ByteArray,
    ): AndroidActivityDiagnosticsExportChunk = AndroidActivityDiagnosticsExportChunk(
        index = index,
        data = content,
        dataSha256 = AndroidActivityDiagnosticsExportChunk.sha256Fingerprint(content),
    )

    private fun writerReceipt(
        claim: AndroidDiagnosticsExportWriteClaim,
        fileName: String = claim.manifest.fileName,
    ): AndroidDiagnosticsExportDocumentWriteReceipt =
        AndroidDiagnosticsExportDocumentWriteReceipt(fileName)

    private fun diagnosticsClaim(
        fixture: Fixture,
        index: Int,
    ): ClaimedDiagnosticsExport {
        val activity = fixture.owner.attachActivity(FakeFrameworkPort())
        activity.onResume()
        val content = "diagnostics export $index".toByteArray(Charsets.UTF_8)
        val request = intent(exportPayload(content), index)
        accepted(
            fixture.owner.broker.beginDiagnosticsExport(
                request,
                exportChunk(0, content),
            ),
        )
        val claim = (
            activity.onDiagnosticsExportActivityResult(
                AndroidActivityRequestFrameworkLauncher.DIAGNOSTICS_EXPORT_REQUEST_CODE,
                successful = true,
                destinationURI = "content://documents/export-$index",
            ) as AndroidDiagnosticsExportWriteClaimResult.Claimed
            ).claim
        content.fill(0)
        return ClaimedDiagnosticsExport(request, claim)
    }

    private fun accepted(result: AndroidActivityRequestBeginResult): AndroidActivityRequestReceipt =
        (result as AndroidActivityRequestBeginResult.Accepted).receipt

    private fun awaitRequestState(
        broker: AndroidActivityRequestBroker,
        ref: AndroidActivityRequestRef,
        expected: AndroidActivityRequestState,
        timeoutMs: Long = 1_000,
    ): Boolean {
        val deadline = System.nanoTime() + TimeUnit.MILLISECONDS.toNanos(timeoutMs)
        while (System.nanoTime() < deadline) {
            val receipt = broker.query(ref) as? AndroidActivityRequestQueryResult.Found
            if (receipt?.receipt?.state == expected) return true
            Thread.yield()
        }
        return false
    }

    private fun found(result: AndroidActivityRequestQueryResult): AndroidActivityRequestReceipt =
        (result as AndroidActivityRequestQueryResult.Found).receipt

    private fun applied(result: AndroidActivityRequestCallbackResult): AndroidActivityRequestReceipt =
        (result as AndroidActivityRequestCallbackResult.Applied).receipt

    private fun rejected(
        result: AndroidActivityRequestCallbackResult,
    ): AndroidActivityRequestCallbackRejection =
        (result as AndroidActivityRequestCallbackResult.Rejected).reason

    private fun AndroidActivityRequestReceipt.permissionStatus(): AndroidNotificationPermissionActivityResult =
        (terminalOutcome as AndroidActivityRequestTerminalOutcome.NotificationPermission).status

    private data class Fixture(
        val clock: FakeClock,
        val schedulePort: FakeSchedulePort,
        val owner: AndroidProcessActivityRequestBrokerOwner<Int>,
    )

    private data class ClaimedDiagnosticsExport(
        val request: AndroidActivityRequestIntent,
        val claim: AndroidDiagnosticsExportWriteClaim,
    )

    private class FakeClock(
        var nowUnixMs: Long,
    ) : AndroidActivityRequestClock {
        override fun nowUnixMs(): Long = nowUnixMs
    }

    private class FakeSchedulePort : AndroidActivityRequestFrameworkSchedulePort<Int> {
        private var nextToken = 0
        private val tasks = mutableMapOf<Int, () -> Unit>()
        val cancelledTokens = mutableListOf<Int>()

        val lastToken: Int
            get() = nextToken

        override fun postDelayed(
            delayMs: Long,
            action: () -> Unit,
        ): Int {
            require(delayMs > 0)
            nextToken += 1
            tasks[nextToken] = action
            return nextToken
        }

        override fun cancel(task: Int) {
            cancelledTokens += task
        }

        fun run(task: Int) {
            requireNotNull(tasks[task]).invoke()
        }
    }

    private class FakeFrameworkPort : AndroidActivityRequestFrameworkPort {
        override var notificationPermissionRequired = true
        var notificationPermissionGranted = false
        var showNotificationPermissionRationale = false
        var promptAnswered = false
        var permissionRequestAvailable = true
        var permissionRequestFailure: RuntimeException? = null
        val permissionRequestCodes = mutableListOf<Int>()
        val availableSettings = mutableSetOf<AndroidActivityBrokerSettingsDestination>()
        val deniedSettings = mutableSetOf<AndroidActivityBrokerSettingsDestination>()
        val settingsLaunches = mutableListOf<AndroidActivityBrokerSettingsDestination>()
        var diagnosticsExportAvailable = true
        var diagnosticsExportFailure: RuntimeException? = null
        val diagnosticsExportLaunches = mutableListOf<Triple<String, String, Int>>()
        var profileFilePickerAvailable = true
        val profileFilePickerRequestCodes = mutableListOf<Int>()

        override fun hasNotificationPermission(): Boolean = notificationPermissionGranted

        override fun notificationPromptAnswered(): Boolean = promptAnswered

        override fun markNotificationPromptAnswered() {
            promptAnswered = true
        }

        override fun requestNotificationPermission(requestCode: Int): Boolean {
            permissionRequestCodes += requestCode
            permissionRequestFailure?.let { throw it }
            return permissionRequestAvailable
        }

        override fun shouldShowNotificationPermissionRationale(): Boolean =
            showNotificationPermissionRationale

        override fun launchSettings(destination: AndroidActivityBrokerSettingsDestination): Boolean {
            settingsLaunches += destination
            if (destination in deniedSettings) throw SecurityException("Settings activity denied")
            return destination in availableSettings
        }

        override fun launchDiagnosticsExport(
            fileName: String,
            mediaType: String,
            requestCode: Int,
        ): Boolean {
            diagnosticsExportLaunches += Triple(fileName, mediaType, requestCode)
            diagnosticsExportFailure?.let { throw it }
            return diagnosticsExportAvailable
        }

        override fun launchProfileFilePicker(requestCode: Int): Boolean {
            profileFilePickerRequestCodes += requestCode
            return profileFilePickerAvailable
        }
    }

    private class QueuedDiagnosticsExecutionPort : AndroidDiagnosticsExportExecutionPort {
        private var task: AndroidBoundedAsyncTask? = null
        private var removed: AndroidBoundedAsyncTask? = null

        override fun execute(task: AndroidBoundedAsyncTask) {
            check(this.task == null)
            this.task = task
        }

        override fun remove(task: AndroidBoundedAsyncTask): Boolean =
            (this.task === task).also { wasRemoved ->
                if (wasRemoved) {
                    this.task = null
                    removed = task
                }
            }

        override fun recoverAfterUnresponsiveTask(
            task: AndroidBoundedAsyncTask,
        ): AndroidBoundedAsyncRecoveryResult = AndroidBoundedAsyncRecoveryResult.NotRunning

        override fun taskFinished(task: AndroidBoundedAsyncTask) {
            if (this.task === task) this.task = null
        }

        override fun shutdownNow(): List<Runnable> = listOfNotNull(task).also { task = null }

        override fun awaitTermination(timeoutMs: Long): Boolean = task == null

        fun run() {
            requireNotNull(task).run()
        }

        fun runRemoved() {
            requireNotNull(removed).run()
        }
    }

    private class HoldingDiagnosticsExecutionPort : AndroidDiagnosticsExportExecutionPort {
        private val tasks = mutableListOf<AndroidBoundedAsyncTask>()

        override fun execute(task: AndroidBoundedAsyncTask) {
            tasks += task
        }

        override fun remove(task: AndroidBoundedAsyncTask): Boolean = tasks.remove(task)

        override fun recoverAfterUnresponsiveTask(
            task: AndroidBoundedAsyncTask,
        ): AndroidBoundedAsyncRecoveryResult = AndroidBoundedAsyncRecoveryResult.NotRunning

        override fun taskFinished(task: AndroidBoundedAsyncTask) {
            tasks.remove(task)
        }

        override fun shutdownNow(): List<Runnable> = tasks.toList().also { tasks.clear() }

        override fun awaitTermination(timeoutMs: Long): Boolean = tasks.isEmpty()
    }

    private class ImmediateDiagnosticsExecutionPort(
        private val reject: Boolean,
    ) : AndroidDiagnosticsExportExecutionPort {
        override fun execute(task: AndroidBoundedAsyncTask) {
            if (reject) throw RejectedExecutionException("rejected by test")
            task.run()
        }

        override fun remove(task: AndroidBoundedAsyncTask): Boolean = false

        override fun recoverAfterUnresponsiveTask(
            task: AndroidBoundedAsyncTask,
        ): AndroidBoundedAsyncRecoveryResult = AndroidBoundedAsyncRecoveryResult.NotRunning

        override fun taskFinished(task: AndroidBoundedAsyncTask) = Unit

        override fun shutdownNow(): List<Runnable> = emptyList()

        override fun awaitTermination(timeoutMs: Long): Boolean = true
    }

    private class FakeDiagnosticsDeadlinePort : AndroidDiagnosticsExportDeadlinePort {
        private val tasks = mutableListOf<DeadlineTask>()
        private var closed = false

        override fun schedule(
            delayMs: Long,
            action: () -> Unit,
        ): AndroidBoundedDeadlineHandle? {
            if (closed) return null
            val task = DeadlineTask(delayMs, action)
            tasks += task
            return object : AndroidBoundedDeadlineHandle {
                override fun cancelAndAwait(timeoutMs: Long): Boolean {
                    task.cancelled = true
                    return true
                }
            }
        }

        override fun shutdownNow() {
            closed = true
            tasks.forEach { task -> task.cancelled = true }
        }

        override fun awaitTermination(timeoutMs: Long): Boolean = true

        fun runAt(index: Int) {
            tasks[index].let { task ->
                if (!task.cancelled) task.action()
            }
        }

        val delays: List<Long>
            get() = tasks.map(DeadlineTask::delayMs)

        private data class DeadlineTask(
            val delayMs: Long,
            val action: () -> Unit,
            var cancelled: Boolean = false,
        )
    }

    private object RejectingDiagnosticsDeadlinePort : AndroidDiagnosticsExportDeadlinePort {
        override fun schedule(
            delayMs: Long,
            action: () -> Unit,
        ): AndroidBoundedDeadlineHandle? = null

        override fun shutdownNow() = Unit

        override fun awaitTermination(timeoutMs: Long): Boolean = true
    }

    private class QueuedProfileFileExecutor : AndroidProfileFileReadExecutor {
        private var action: (() -> Unit)? = null
        private var onTimeout: (() -> Unit)? = null

        override fun execute(
            timeoutMs: Long,
            action: () -> Unit,
            commitTimeout: () -> Unit,
            onTimeout: () -> Unit,
        ): Boolean {
            check(timeoutMs > 0)
            check(this.action == null)
            this.action = action
            this.onTimeout = { commitTimeout(); onTimeout() }
            return true
        }

        fun run() {
            requireNotNull(action).also { action = null }.invoke()
            onTimeout = null
        }

        fun timeout() {
            requireNotNull(onTimeout).also { onTimeout = null }.invoke()
        }
    }

    private fun stagingDirectory(): File =
        Files.createTempDirectory("netpilot-profile-host-stage-").toFile().canonicalFile

    private fun stagedProfile(
        sourceName: String,
        content: String,
    ): AndroidStagedProfileFileActivityResult {
        val directory = stagingDirectory()
        directory.deleteOnExit()
        return AndroidProfileFileDocumentDecoder(
            stagingDirectory = directory,
            nonce = { "5".repeat(32) },
        ).decode(
            sourceName = sourceName,
            input = ByteArrayInputStream(content.toByteArray(Charsets.UTF_8)),
        )
    }

    private fun passingProfileUploader(): AndroidProfileContentUploader =
        AndroidProfileContentUploader { staged ->
            try {
                pickedProfile(
                    sourceName = staged.sourceName,
                    contentSizeBytes = staged.contentSizeBytes,
                    contentSha256 = staged.contentSha256,
                )
            } finally {
                staged.close()
            }
        }

    private fun pickedProfile(
        sourceName: String,
        content: String,
    ): AndroidPickedProfileFileActivityResult {
        val bytes = content.toByteArray(Charsets.UTF_8)
        return try {
            pickedProfile(
                sourceName = sourceName,
                contentSizeBytes = bytes.size.toLong(),
                contentSha256 =
                    AndroidActivityDiagnosticsExportChunk.sha256Fingerprint(bytes),
            )
        } finally {
            bytes.fill(0)
        }
    }

    private fun pickedProfile(
        sourceName: String,
        contentSizeBytes: Long,
        contentSha256: String,
    ): AndroidPickedProfileFileActivityResult =
        AndroidPickedProfileFileActivityResult(
            sourceName = sourceName,
            contentLease = ProfileContentLease.newBuilder()
                .setOpaqueToken(
                    "pc1:$NOW:${NOW + 30L * 60L * 1_000L}:${"5".repeat(32)}",
                )
                .setDescriptor(
                    ProfileContentDescriptor.newBuilder()
                        .setContentSizeBytes(contentSizeBytes)
                        .setContentSha256(contentSha256),
                )
                .setCreatedUnixMs(NOW)
                .setExpiresUnixMs(NOW + 30L * 60L * 1_000L)
                .build(),
        )

    private fun awaitIgnoringInterrupts(latch: CountDownLatch) {
        var interrupted = false
        while (true) {
            try {
                latch.await()
                break
            } catch (_: InterruptedException) {
                interrupted = true
            }
        }
        if (interrupted) Thread.currentThread().interrupt()
    }

    private class FakeMainThreadPort(
        private val isMainThread: Boolean,
        private val acceptsPosts: Boolean = true,
        private val runOnPost: Boolean = false,
    ) : AndroidActivityRequestMainThreadPort {
        private var posted: Runnable? = null
        private val postedAvailable = CountDownLatch(1)
        var postCount = 0
            private set

        override fun isMainThread(): Boolean = isMainThread

        override fun post(action: Runnable): Boolean {
            postCount += 1
            if (!acceptsPosts) return false
            posted = action
            postedAvailable.countDown()
            if (runOnPost) runPosted()
            return true
        }

        fun awaitPosted(): Boolean = postedAvailable.await(1, TimeUnit.SECONDS)

        fun runPosted() {
            posted?.also {
                posted = null
                it.run()
            }
        }
    }

    private companion object {
        const val NOW = 1_800_000_000_000L
    }
}
