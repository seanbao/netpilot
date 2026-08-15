package app.netpilot.android

import app.netpilot.contract.v1.ProfileContentDescriptor
import app.netpilot.contract.v1.ProfileContentLease
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Assert.assertThrows
import org.junit.Test

class AndroidActivityRequestBrokerTest {
    @Test
    fun `canonical payload fingerprints match the cross-transport contract fixtures`() {
        assertEquals(
            EMPTY_OBJECT_FINGERPRINT,
            AndroidActivityRequestPayloadCanonicalizer.fingerprint(
                AndroidActivityRequestPayload.EnsureNotificationPermission,
            ),
        )
        assertEquals(
            EMPTY_OBJECT_FINGERPRINT,
            AndroidActivityRequestPayloadCanonicalizer.fingerprint(
                AndroidActivityRequestPayload.PickProfileFile,
            ),
        )
        assertEquals(
            "sha256:5547219034f761a9042f8a3c7ca6f665ab1224a2263b9bef3bef9315bf5a397a",
            AndroidActivityRequestPayloadCanonicalizer.fingerprint(
                AndroidActivityRequestPayload.OpenPlatformSettings(
                    AndroidActivityBrokerSettingsDestination.BatteryOptimization,
                ),
            ),
        )
        assertEquals(
            "sha256:b29203f0efc0bb7d7b6a9d3d71b30b6c2649a431ca9ac89d7b80bbefb8a1b99e",
            AndroidActivityRequestPayloadCanonicalizer.fingerprint(exportPayload()),
        )
    }

    @Test
    fun `strong ref rejects operation time and all-zero nonce rebinding`() {
        val payload = AndroidActivityRequestPayload.EnsureNotificationPermission
        val fingerprint = AndroidActivityRequestPayloadCanonicalizer.fingerprint(payload)
        assertThrows(IllegalArgumentException::class.java) {
            AndroidActivityRequestRef(
                logicalID = "a1:208:$NOW:${NOW + 90_000}:${"1".repeat(32)}",
                operation = AndroidActivityRequestOperation.EnsureNotificationPermission,
                payloadFingerprint = fingerprint,
                createdUnixMs = NOW,
                expiresUnixMs = NOW + 90_000,
            )
        }
        assertThrows(IllegalArgumentException::class.java) {
            AndroidActivityRequestRef(
                logicalID = "a1:207:${NOW + 1}:${NOW + 90_000}:${"1".repeat(32)}",
                operation = AndroidActivityRequestOperation.EnsureNotificationPermission,
                payloadFingerprint = fingerprint,
                createdUnixMs = NOW,
                expiresUnixMs = NOW + 90_000,
            )
        }
        assertThrows(IllegalArgumentException::class.java) {
            AndroidActivityRequestRef(
                logicalID = "a1:207:$NOW:${NOW + 90_000}:${"0".repeat(32)}",
                operation = AndroidActivityRequestOperation.EnsureNotificationPermission,
                payloadFingerprint = fingerprint,
                createdUnixMs = NOW,
                expiresUnixMs = NOW + 90_000,
            )
        }
    }

    @Test
    fun `same ref and payload replay while same logical id payload conflict launches once`() {
        val fixture = fixture(attached = true, generation = 7, resumeSequence = 3)
        val first = fixture.intent(
            AndroidActivityRequestPayload.OpenPlatformSettings(
                AndroidActivityBrokerSettingsDestination.BatteryOptimization,
            ),
            index = 1,
        )

        val accepted = accepted(fixture.broker.begin(first))
        val replay = accepted(fixture.broker.begin(first))

        assertEquals(AndroidActivityRequestState.Pending, accepted.state)
        assertFalse(accepted.replayed)
        assertTrue(replay.replayed)
        assertEquals(1, fixture.launcher.launches.size)
        assertEquals(
            AndroidActivityBrokerSettingsDestination.BatteryOptimization,
            accepted.settingsActivity?.launchedDestination,
        )

        val conflictingPayload = AndroidActivityRequestPayload.OpenPlatformSettings(
            AndroidActivityBrokerSettingsDestination.General,
        )
        val conflictingRef = fixture.ref(
            conflictingPayload,
            index = 1,
            createdUnixMs = first.ref.createdUnixMs,
            expiresUnixMs = first.ref.expiresUnixMs,
        )
        val conflict = fixture.broker.begin(AndroidActivityRequestIntent(conflictingRef, conflictingPayload))
        assertTrue(conflict is AndroidActivityRequestBeginResult.Conflict)
        assertEquals(1, fixture.launcher.launches.size)
    }

    @Test
    fun `one owner per kind rejects overlap while independent kinds proceed`() {
        val fixture = fixture(attached = true)
        val firstPicker = fixture.intent(AndroidActivityRequestPayload.PickProfileFile, 1)
        val secondPicker = fixture.intent(AndroidActivityRequestPayload.PickProfileFile, 2)

        accepted(fixture.broker.begin(firstPicker))
        val busy = fixture.broker.begin(secondPicker) as AndroidActivityRequestBeginResult.Busy
        assertEquals(AndroidActivityRequestKind.ProfileFilePicker, busy.kind)
        assertEquals(firstPicker.ref, busy.owner.ref)

        val permission = fixture.intent(
            AndroidActivityRequestPayload.EnsureNotificationPermission,
            3,
        )
        assertEquals(
            AndroidActivityRequestState.Pending,
            accepted(fixture.broker.begin(permission)).state,
        )
        assertEquals(2, fixture.launcher.launches.size)
    }

    @Test
    fun `kind TTL limits reject overlong refs without consuming capacity`() {
        val fixture = fixture(attached = false, capacity = 1)
        val settings = fixture.intent(
            AndroidActivityRequestPayload.OpenPlatformSettings(
                AndroidActivityBrokerSettingsDestination.General,
            ),
            index = 1,
            ttlMs = 120_001,
        )
        val picker = fixture.intent(
            AndroidActivityRequestPayload.PickProfileFile,
            index = 2,
            ttlMs = 300_001,
        )

        assertEquals(
            "ACTIVITY_TTL_EXCEEDED",
            (fixture.broker.begin(settings) as AndroidActivityRequestBeginResult.Rejected).failure.code,
        )
        assertEquals(
            "ACTIVITY_TTL_EXCEEDED",
            (fixture.broker.begin(picker) as AndroidActivityRequestBeginResult.Rejected).failure.code,
        )
        assertTrue(fixture.broker.snapshot().isEmpty())
    }

    @Test
    fun `bounded capacity preserves live terminal replay and reclaims only after expiry`() {
        val fixture = fixture(attached = true, capacity = 1)
        val first = fixture.intent(AndroidActivityRequestPayload.PickProfileFile, 1)
        accepted(fixture.broker.begin(first))
        val firstFence = fixture.launcher.launches.single().callbackFence
        fixture.clock.advance(1)
        applied(
            fixture.broker.onActivityResult(
                firstFence,
                AndroidActivityRequestActivityResult.Cancelled(),
            ),
        )

        val blocked = fixture.intent(
            AndroidActivityRequestPayload.EnsureNotificationPermission,
            index = 2,
        )
        assertEquals(
            "ACTIVITY_CAPACITY_EXCEEDED",
            (fixture.broker.begin(blocked) as AndroidActivityRequestBeginResult.Rejected).failure.code,
        )
        assertEquals(
            AndroidActivityRequestState.Cancelled,
            found(fixture.broker.query(first.ref)).state,
        )

        fixture.clock.nowUnixMs = first.ref.expiresUnixMs
        val replacement = fixture.intent(
            AndroidActivityRequestPayload.EnsureNotificationPermission,
            index = 3,
        )
        assertEquals(
            AndroidActivityRequestState.Pending,
            accepted(fixture.broker.begin(replacement)).state,
        )
        assertTrue(fixture.broker.query(first.ref) is AndroidActivityRequestQueryResult.NotFound)
    }

    @Test
    fun `permission callback requires exact fence and timeout rejects a late result`() {
        val fixture = fixture(attached = true)
        val intent = fixture.intent(
            AndroidActivityRequestPayload.EnsureNotificationPermission,
            index = 1,
            ttlMs = 30_000,
        )
        accepted(fixture.broker.begin(intent))
        val fence = fixture.launcher.launches.single().callbackFence
        val forged = fence.copy(launchSequence = fence.launchSequence + 1)

        assertEquals(
            AndroidActivityRequestCallbackRejection.CallbackFenceMismatch,
            rejected(fixture.broker.onRequestPermissionsResult(forged, granted = true)),
        )
        fixture.clock.nowUnixMs = intent.ref.expiresUnixMs
        fixture.scheduler.runDue()
        assertEquals(AndroidActivityRequestState.Expired, found(fixture.broker.query(intent.ref)).state)
        assertEquals(
            AndroidActivityRequestCallbackRejection.RequestExpired,
            rejected(fixture.broker.onRequestPermissionsResult(fence, granted = true)),
        )
    }

    @Test
    fun `permission result records exact status and response-loss query is stable`() {
        val fixture = fixture(attached = true)
        val intent = fixture.intent(AndroidActivityRequestPayload.EnsureNotificationPermission, 1)
        accepted(fixture.broker.begin(intent))
        fixture.clock.advance(10)

        val completed = applied(
            fixture.broker.onRequestPermissionsResult(
                fixture.launcher.launches.single().callbackFence,
                granted = false,
                permanentlyDenied = true,
            ),
        )
        val queried = found(fixture.broker.query(intent.ref))

        assertEquals(AndroidActivityRequestState.Completed, completed.state)
        assertEquals(completed.terminalOutcome, queried.terminalOutcome)
        assertEquals(completed.terminalUnixMs, queried.terminalUnixMs)
        assertFalse(queried.replayed)
    }

    @Test
    fun `settings completes only on a newer exact-generation resume fence`() {
        val fixture = fixture(attached = true, generation = 7, resumeSequence = 3)
        fixture.launcher.outcome = { request ->
            if (request.intent.kind == AndroidActivityRequestKind.PlatformSettings) {
                AndroidActivityRequestLaunchOutcome.SettingsLaunched(
                    AndroidActivityBrokerSettingsDestination.ApplicationDetails,
                )
            } else {
                AndroidActivityRequestLaunchOutcome.Launched
            }
        }
        val intent = fixture.intent(
            AndroidActivityRequestPayload.OpenPlatformSettings(
                AndroidActivityBrokerSettingsDestination.BatteryOptimization,
            ),
            1,
        )
        val pending = accepted(fixture.broker.begin(intent))

        assertEquals(
            AndroidActivityRequestCallbackRejection.StaleResumeFence,
            rejected(fixture.broker.onResume(AndroidActivityResumeFence(7, 3))),
        )
        assertEquals(
            AndroidActivityRequestCallbackRejection.StaleActivityGeneration,
            rejected(fixture.broker.onResume(AndroidActivityResumeFence(6, 4))),
        )
        fixture.clock.advance(10)
        val completed = applied(fixture.broker.onResume(AndroidActivityResumeFence(7, 4)))
        val status = (completed.terminalOutcome as AndroidActivityRequestTerminalOutcome.PlatformSettings)
            .activity

        assertEquals(AndroidActivityRequestState.Pending, pending.state)
        assertEquals(AndroidActivityRequestState.Completed, completed.state)
        assertEquals(AndroidActivityResumeFence(7, 3), status.launchFence)
        assertEquals(AndroidActivityResumeFence(7, 4), status.resumedFence)
        assertEquals(
            AndroidActivityBrokerSettingsDestination.ApplicationDetails,
            status.launchedDestination,
        )
    }

    @Test
    fun `Activity recreate transfers confirmed picker owner without duplicate launch`() {
        val fixture = fixture(attached = true, generation = 1, resumeSequence = 1)
        val intent = fixture.intent(AndroidActivityRequestPayload.PickProfileFile, 1)
        accepted(fixture.broker.begin(intent))
        val oldFence = fixture.launcher.launches.single().callbackFence

        assertTrue(fixture.broker.detachActivity(1))
        val attach = attached(fixture.broker.attachActivity(2, 0, fixture.launcher))
        val transferredFence = attach.callbackOwners.single()

        assertEquals(1, fixture.launcher.launches.size)
        assertEquals(2, transferredFence.activityGeneration)
        assertNotEquals(oldFence.launchSequence, transferredFence.launchSequence)
        assertEquals(
            AndroidActivityRequestCallbackRejection.StaleActivityGeneration,
            (fixture.broker.claimProfileFileRead(
                oldFence,
                "content://profiles/stale",
            ) as AndroidProfileFileReadClaimResult.Rejected).reason,
        )
        val claim = fixture.broker.claimProfileFileRead(
            transferredFence,
            "content://profiles/current",
        ) as AndroidProfileFileReadClaimResult.Claimed
        val completed = applied(fixture.broker.completeProfileFileRead(claim.claim, profileResult()))
        assertEquals(AndroidActivityRequestState.Completed, completed.state)
    }

    @Test
    fun `claimed profile read expires exactly and rejects its late completion`() {
        val fixture = fixture(attached = true)
        val intent = fixture.intent(
            AndroidActivityRequestPayload.PickProfileFile,
            index = 1,
            ttlMs = 10,
        )
        accepted(fixture.broker.begin(intent))
        val claim = fixture.broker.claimProfileFileRead(
            fixture.launcher.launches.single().callbackFence,
            "content://profiles/slow",
        ) as AndroidProfileFileReadClaimResult.Claimed
        assertEquals(
            AndroidActivityRequestCallbackRejection.CallbackAlreadyClaimed,
            (
                fixture.broker.claimProfileFileRead(
                    fixture.launcher.launches.single().callbackFence,
                    "content://profiles/duplicate",
                ) as AndroidProfileFileReadClaimResult.Rejected
                ).reason,
        )

        fixture.clock.advance(10)
        fixture.scheduler.runDue()

        assertEquals(AndroidActivityRequestState.Expired, found(fixture.broker.query(intent.ref)).state)
        assertEquals(
            AndroidActivityRequestCallbackRejection.RequestExpired,
            rejected(fixture.broker.completeProfileFileRead(claim.claim, profileResult())),
        )
    }

    @Test
    fun `completed profile content is actively reclaimed at strong ref expiry`() {
        val fixture = fixture(attached = true)
        val intent = fixture.intent(
            AndroidActivityRequestPayload.PickProfileFile,
            index = 1,
            ttlMs = 10,
        )
        accepted(fixture.broker.begin(intent))
        val claim = fixture.broker.claimProfileFileRead(
            fixture.launcher.launches.single().callbackFence,
            "content://profiles/reclaim",
        ) as AndroidProfileFileReadClaimResult.Claimed
        applied(
            fixture.broker.completeProfileFileRead(
                claim.claim,
                profileResult(),
            ),
        )
        assertEquals(AndroidActivityRequestState.Completed, found(fixture.broker.query(intent.ref)).state)

        fixture.clock.nowUnixMs = intent.ref.expiresUnixMs
        fixture.scheduler.runDue()

        assertTrue(fixture.broker.query(intent.ref) is AndroidActivityRequestQueryResult.NotFound)
        assertTrue(fixture.broker.snapshot().isEmpty())
    }

    @Test
    fun `expired receipt has an explicit bounded reclamation window`() {
        val fixture = fixture(attached = true)
        val intent = fixture.intent(
            AndroidActivityRequestPayload.PickProfileFile,
            index = 1,
            ttlMs = 10,
        )
        accepted(fixture.broker.begin(intent))

        fixture.clock.nowUnixMs = intent.ref.expiresUnixMs
        fixture.scheduler.runDue()
        assertEquals(AndroidActivityRequestState.Expired, found(fixture.broker.query(intent.ref)).state)

        fixture.clock.advance(AndroidActivityRequestLimits.EXPIRED_RECEIPT_RETENTION_MS - 1)
        assertEquals(AndroidActivityRequestState.Expired, found(fixture.broker.query(intent.ref)).state)
        fixture.clock.advance(1)
        fixture.scheduler.runDue()

        assertTrue(fixture.broker.query(intent.ref) is AndroidActivityRequestQueryResult.NotFound)
    }

    @Test
    fun `picked profile result rejects unsafe provider names`() {
        assertThrows(IllegalArgumentException::class.java) {
            profileResult("../profile.yaml", "rules: []\n")
        }
        assertThrows(IllegalArgumentException::class.java) {
            profileResult("profile:unsafe.yaml", "rules: []\n")
        }
    }

    @Test
    fun `same Activity generation reattach never duplicates a confirmed launch`() {
        val fixture = fixture(attached = true, generation = 4, resumeSequence = 2)
        val intent = fixture.intent(AndroidActivityRequestPayload.PickProfileFile, 1)
        accepted(fixture.broker.begin(intent))
        val originalFence = fixture.launcher.launches.single().callbackFence

        val attach = attached(fixture.broker.attachActivity(4, 2, fixture.launcher))

        assertEquals(1, fixture.launcher.launches.size)
        assertEquals(originalFence, attach.callbackOwners.single())
    }

    @Test
    fun `export defers launch until all verified chunks are ready`() {
        val fixture = fixture(attached = true)
        val payload = exportPayload()
        val intent = fixture.intent(payload, 1)
        val begun = accepted(
            fixture.broker.beginDiagnosticsExport(intent, exportChunk(0, "netpilot ")),
        )

        assertEquals(1, begun.diagnosticsExportProgress?.chunksReceived)
        assertEquals(9L, begun.diagnosticsExportProgress?.bytesReceived)
        assertTrue(fixture.launcher.launches.isEmpty())
        assertEquals(9L, fixture.broker.diagnosticsSensitiveByteCount())

        val ready = found(
            fixture.broker.appendDiagnosticsExportChunk(
                intent.ref,
                exportChunk(1, "diagnostics\n"),
            ),
        )

        assertTrue(requireNotNull(ready.diagnosticsExportProgress).ready)
        assertEquals(1, fixture.launcher.launches.size)
        assertEquals(21L, fixture.broker.diagnosticsSensitiveByteCount())

        found(
            fixture.broker.appendDiagnosticsExportChunk(
                intent.ref,
                exportChunk(1, "diagnostics\n"),
            ),
        )
        assertEquals(1, fixture.launcher.launches.size)
    }

    @Test
    fun `export conflicting replay fails closed and clears sensitive bytes`() {
        val fixture = fixture(attached = true)
        val payload = exportPayload()
        val intent = fixture.intent(payload, 1)
        accepted(
            fixture.broker.beginDiagnosticsExport(intent, exportChunk(0, "netpilot ")),
        )

        val failed = found(
            fixture.broker.appendDiagnosticsExportChunk(
                intent.ref,
                exportChunk(0, "different"),
            ),
        )

        assertEquals(AndroidActivityRequestState.Failed, failed.state)
        assertEquals("DIAGNOSTICS_EXPORT_CHUNK_CONFLICT", failed.terminalFailure?.code)
        assertEquals(0L, fixture.broker.diagnosticsSensitiveByteCount())
        assertTrue(fixture.launcher.launches.isEmpty())
    }

    @Test
    fun `export callback claim survives Activity recreation and completes exactly once`() {
        val fixture = fixture(attached = true)
        val payload = exportPayload()
        val intent = fixture.intent(payload, 1)
        accepted(
            fixture.broker.beginDiagnosticsExport(intent, exportChunk(0, "netpilot ")),
        )
        found(
            fixture.broker.appendDiagnosticsExportChunk(
                intent.ref,
                exportChunk(1, "diagnostics\n"),
            ),
        )
        val fence = fixture.launcher.launches.single().callbackFence
        val claimed = fixture.broker.claimDiagnosticsExportWrite(
            fence,
            "content://netpilot/diagnostics",
        ) as AndroidDiagnosticsExportWriteClaimResult.Claimed

        assertTrue(fixture.broker.detachActivity(1))
        val reattached = attached(fixture.broker.attachActivity(2, 0, fixture.launcher))
        assertTrue(reattached.callbackOwners.isEmpty())
        assertEquals(1, fixture.launcher.launches.size)

        val completed = applied(
            fixture.broker.completeDiagnosticsExportWrite(
                claimed.claim,
                AndroidDiagnosticsExportDocumentWriteReceipt(payload.manifest.fileName),
            ),
        )
        assertEquals(AndroidActivityRequestState.Completed, completed.state)
        assertEquals(0L, fixture.broker.diagnosticsSensitiveByteCount())
        assertEquals(
            AndroidActivityRequestCallbackRejection.RequestAlreadyTerminal,
            rejected(
                fixture.broker.completeDiagnosticsExportWrite(
                    claimed.claim,
                    AndroidDiagnosticsExportDocumentWriteReceipt(payload.manifest.fileName),
                ),
            ),
        )
    }

    @Test
    fun `export completion rejects an unsafe provider display name`() {
        val fixture = fixture(attached = true)
        val payload = exportPayload()
        val intent = fixture.intent(payload, 1)
        accepted(
            fixture.broker.beginDiagnosticsExport(intent, exportChunk(0, "netpilot ")),
        )
        found(
            fixture.broker.appendDiagnosticsExportChunk(
                intent.ref,
                exportChunk(1, "diagnostics\n"),
            ),
        )
        val claim = (
            fixture.broker.claimDiagnosticsExportWrite(
                fixture.launcher.launches.single().callbackFence,
                "content://netpilot/diagnostics",
            ) as AndroidDiagnosticsExportWriteClaimResult.Claimed
            ).claim

        val failed = applied(
            fixture.broker.completeDiagnosticsExportWrite(
                claim,
                AndroidDiagnosticsExportDocumentWriteReceipt("../diagnostics.txt"),
            ),
        )

        assertEquals(AndroidActivityRequestState.Failed, failed.state)
        assertEquals("DIAGNOSTICS_EXPORT_FILE_NAME_UNSAFE", failed.terminalFailure?.code)
        assertFalse(requireNotNull(failed.terminalFailure).retryable)
        assertEquals(0L, fixture.broker.diagnosticsSensitiveByteCount())
    }

    @Test
    fun `export expiry wins over a claimed asynchronous write and clears bytes`() {
        val fixture = fixture(attached = true)
        val payload = exportPayload()
        val intent = fixture.intent(payload, index = 1, ttlMs = 10)
        accepted(
            fixture.broker.beginDiagnosticsExport(intent, exportChunk(0, "netpilot ")),
        )
        found(
            fixture.broker.appendDiagnosticsExportChunk(
                intent.ref,
                exportChunk(1, "diagnostics\n"),
            ),
        )
        val claim = (
            fixture.broker.claimDiagnosticsExportWrite(
                fixture.launcher.launches.single().callbackFence,
                "content://netpilot/diagnostics",
            ) as AndroidDiagnosticsExportWriteClaimResult.Claimed
            ).claim

        fixture.clock.nowUnixMs = intent.ref.expiresUnixMs
        assertEquals(
            AndroidActivityRequestState.Expired,
            found(fixture.broker.query(intent.ref)).state,
        )
        assertEquals(0L, fixture.broker.diagnosticsSensitiveByteCount())
        assertEquals(
            AndroidActivityRequestCallbackRejection.RequestExpired,
            rejected(
                fixture.broker.completeDiagnosticsExportWrite(
                    claim,
                    AndroidDiagnosticsExportDocumentWriteReceipt(payload.manifest.fileName),
                ),
            ),
        )
    }

    @Test
    fun `stale timeout from reclaimed owner cannot expire replacement`() {
        val fixture = fixture(attached = true, capacity = 1)
        val first = fixture.intent(
            AndroidActivityRequestPayload.PickProfileFile,
            index = 1,
            ttlMs = 10_000,
        )
        accepted(fixture.broker.begin(first))
        val staleTimeout = fixture.scheduler.tasks.single()
        applied(
            fixture.broker.onActivityResult(
                fixture.launcher.launches.single().callbackFence,
                AndroidActivityRequestActivityResult.Cancelled(),
            ),
        )
        fixture.clock.nowUnixMs = first.ref.expiresUnixMs
        val replacement = fixture.intent(
            AndroidActivityRequestPayload.PickProfileFile,
            index = 2,
            ttlMs = 10_000,
        )
        accepted(fixture.broker.begin(replacement))

        staleTimeout.runIgnoringCancellation()

        assertEquals(
            AndroidActivityRequestState.Pending,
            found(fixture.broker.query(replacement.ref)).state,
        )
    }

    @Test
    fun `close releases all records cancels timers and rejects callbacks`() {
        val fixture = fixture(attached = true)
        val permission = fixture.intent(
            AndroidActivityRequestPayload.EnsureNotificationPermission,
            1,
        )
        val picker = fixture.intent(AndroidActivityRequestPayload.PickProfileFile, 2)
        val export = fixture.intent(exportPayload(), 3)
        accepted(fixture.broker.begin(permission))
        accepted(fixture.broker.begin(picker))
        accepted(
            fixture.broker.beginDiagnosticsExport(export, exportChunk(0, "netpilot ")),
        )
        val permissionFence = fixture.launcher.launches.first().callbackFence

        fixture.clock.advance(5)
        fixture.broker.close()

        assertTrue(fixture.scheduler.tasks.all(FakeScheduledTask::cancelled))
        assertEquals(0L, fixture.broker.diagnosticsSensitiveByteCount())
        assertTrue(fixture.broker.snapshot().isEmpty())
        assertEquals(
            AndroidActivityRequestCallbackRejection.BrokerClosed,
            rejected(fixture.broker.onRequestPermissionsResult(permissionFence, granted = true)),
        )
        assertEquals(
            "ACTIVITY_BROKER_CLOSED",
            (
                fixture.broker.begin(
                    fixture.intent(
                        AndroidActivityRequestPayload.OpenPlatformSettings(
                            AndroidActivityBrokerSettingsDestination.General,
                        ),
                        4,
                    ),
                ) as AndroidActivityRequestBeginResult.Rejected
                ).failure.code,
        )
        assertTrue(fixture.broker.query(permission.ref) is AndroidActivityRequestQueryResult.NotFound)
    }

    @Test
    fun `close releases both due and live pending work`() {
        val fixture = fixture(attached = true)
        val due = fixture.intent(
            AndroidActivityRequestPayload.EnsureNotificationPermission,
            index = 1,
            ttlMs = 10,
        )
        val live = fixture.intent(
            AndroidActivityRequestPayload.PickProfileFile,
            index = 2,
            ttlMs = 20,
        )
        accepted(fixture.broker.begin(due))
        accepted(fixture.broker.begin(live))
        fixture.clock.advance(10)

        fixture.broker.close()

        assertTrue(fixture.broker.query(due.ref) is AndroidActivityRequestQueryResult.NotFound)
        assertTrue(fixture.broker.query(live.ref) is AndroidActivityRequestQueryResult.NotFound)
    }

    @Test
    fun `scheduler failure at the expiry boundary is recorded as expired`() {
        val clock = FakeClock(NOW)
        val broker = AndroidActivityRequestBroker(
            clock = clock,
            scheduler = AndroidActivityRequestScheduler { delayMs, _ ->
                clock.advance(delayMs)
                throw IllegalStateException("scheduler unavailable")
            },
        )
        val payload = AndroidActivityRequestPayload.EnsureNotificationPermission
        val ref = AndroidActivityRequestRef(
            logicalID = "a1:207:$NOW:${NOW + 10}:${"9".repeat(32)}",
            operation = payload.operation,
            payloadFingerprint = AndroidActivityRequestPayloadCanonicalizer.fingerprint(payload),
            createdUnixMs = NOW,
            expiresUnixMs = NOW + 10,
        )

        val receipt = accepted(broker.begin(AndroidActivityRequestIntent(ref, payload)))

        assertEquals(AndroidActivityRequestState.Expired, receipt.state)
        assertEquals(ref.expiresUnixMs, receipt.updatedUnixMs)
        assertEquals(
            ref.expiresUnixMs,
            (receipt.terminalOutcome as AndroidActivityRequestTerminalOutcome.Expired).expiredUnixMs,
        )
        assertTrue(broker.query(ref) is AndroidActivityRequestQueryResult.NotFound)
    }

    @Test
    fun `diagnostics admission scheduler failure returns once then releases its record`() {
        val clock = FakeClock(NOW)
        val broker = AndroidActivityRequestBroker(
            clock = clock,
            scheduler = AndroidActivityRequestScheduler { _, _ ->
                throw IllegalStateException("scheduler unavailable")
            },
        )
        val payload = exportPayload()
        val ref = AndroidActivityRequestRef(
            logicalID = "a1:210:$NOW:${NOW + 10_000}:${"8".repeat(32)}",
            operation = payload.operation,
            payloadFingerprint = AndroidActivityRequestPayloadCanonicalizer.fingerprint(payload),
            createdUnixMs = NOW,
            expiresUnixMs = NOW + 10_000,
        )

        val receipt = accepted(
            broker.beginDiagnosticsExport(
                AndroidActivityRequestIntent(ref, payload),
                exportChunk(0, "netpilot "),
            ),
        )

        assertEquals(AndroidActivityRequestState.Failed, receipt.state)
        assertEquals("ACTIVITY_SCHEDULER_FAILED", receipt.terminalFailure?.code)
        assertTrue(broker.query(ref) is AndroidActivityRequestQueryResult.NotFound)
        assertEquals(0L, broker.diagnosticsSensitiveByteCount())
    }

    @Test
    fun `inline deadline callbacks cannot reclaim before the admission receipt is copied`() {
        val clock = FakeClock(NOW)
        val broker = AndroidActivityRequestBroker(
            clock = clock,
            scheduler = AndroidActivityRequestScheduler { delayMs, action ->
                clock.advance(delayMs)
                action()
                AndroidActivityRequestScheduledTask {}
            },
        )
        val payload = AndroidActivityRequestPayload.PickProfileFile
        val ref = AndroidActivityRequestRef(
            logicalID = "a1:211:$NOW:${NOW + 1}:${"7".repeat(32)}",
            operation = payload.operation,
            payloadFingerprint = AndroidActivityRequestPayloadCanonicalizer.fingerprint(payload),
            createdUnixMs = NOW,
            expiresUnixMs = NOW + 1,
        )

        val receipt = accepted(broker.begin(AndroidActivityRequestIntent(ref, payload)))

        assertEquals(AndroidActivityRequestState.Expired, receipt.state)
        assertEquals(ref.expiresUnixMs, (receipt.terminalOutcome as AndroidActivityRequestTerminalOutcome.Expired).expiredUnixMs)
        assertTrue(broker.query(ref) is AndroidActivityRequestQueryResult.NotFound)
    }

    @Test
    fun `launcher can complete an already granted permission without a framework callback`() {
        val fixture = fixture(attached = true)
        fixture.launcher.outcome = {
            AndroidActivityRequestLaunchOutcome.Completed(
                AndroidActivityRequestTerminalOutcome.NotificationPermission(
                    AndroidNotificationPermissionActivityResult(
                        granted = true,
                        required = false,
                        requested = false,
                    ),
                ),
            )
        }
        val intent = fixture.intent(
            AndroidActivityRequestPayload.EnsureNotificationPermission,
            1,
        )

        val receipt = accepted(fixture.broker.begin(intent))

        assertEquals(AndroidActivityRequestState.Completed, receipt.state)
        assertEquals(receipt, found(fixture.broker.query(intent.ref)))
    }

    private fun fixture(
        attached: Boolean,
        capacity: Int = 64,
        generation: Long = 1,
        resumeSequence: Long = 0,
    ): Fixture {
        val clock = FakeClock(NOW)
        val scheduler = FakeScheduler(clock)
        val launcher = FakeLauncher()
        val broker = AndroidActivityRequestBroker(
            clock = clock,
            scheduler = scheduler,
            capacity = capacity,
        )
        if (attached) attached(broker.attachActivity(generation, resumeSequence, launcher))
        return Fixture(clock, scheduler, launcher, broker)
    }

    private data class Fixture(
        val clock: FakeClock,
        val scheduler: FakeScheduler,
        val launcher: FakeLauncher,
        val broker: AndroidActivityRequestBroker,
    ) {
        fun intent(
            payload: AndroidActivityRequestPayload,
            index: Int,
            ttlMs: Long = 90_000,
        ): AndroidActivityRequestIntent = intent(
            payload = payload,
            index = index,
            createdUnixMs = clock.nowUnixMs,
            expiresUnixMs = clock.nowUnixMs + ttlMs,
        )

        fun intent(
            payload: AndroidActivityRequestPayload,
            index: Int,
            createdUnixMs: Long,
            expiresUnixMs: Long,
        ): AndroidActivityRequestIntent = AndroidActivityRequestIntent(
            ref(payload, index, createdUnixMs, expiresUnixMs),
            payload,
        )

        fun ref(
            payload: AndroidActivityRequestPayload,
            index: Int,
            createdUnixMs: Long,
            expiresUnixMs: Long,
        ): AndroidActivityRequestRef = AndroidActivityRequestRef(
            logicalID = "a1:${payload.operation.number}:$createdUnixMs:$expiresUnixMs:" +
                index.toString(16).padStart(32, '0'),
            operation = payload.operation,
            payloadFingerprint = AndroidActivityRequestPayloadCanonicalizer.fingerprint(payload),
            createdUnixMs = createdUnixMs,
            expiresUnixMs = expiresUnixMs,
        )
    }

    private class FakeClock(
        var nowUnixMs: Long,
    ) : AndroidActivityRequestClock {
        override fun nowUnixMs(): Long = nowUnixMs

        fun advance(deltaMs: Long) {
            nowUnixMs += deltaMs
        }
    }

    private class FakeScheduler(
        private val clock: FakeClock,
    ) : AndroidActivityRequestScheduler {
        val tasks = mutableListOf<FakeScheduledTask>()

        override fun schedule(
            delayMs: Long,
            action: () -> Unit,
        ): AndroidActivityRequestScheduledTask = FakeScheduledTask(
            dueUnixMs = clock.nowUnixMs + delayMs,
            action = action,
        ).also(tasks::add)

        fun runDue() {
            tasks.filter { task -> !task.cancelled && task.dueUnixMs <= clock.nowUnixMs }
                .forEach(FakeScheduledTask::run)
        }
    }

    private class FakeScheduledTask(
        val dueUnixMs: Long,
        private val action: () -> Unit,
    ) : AndroidActivityRequestScheduledTask {
        var cancelled = false
            private set
        private var ran = false

        override fun cancel() {
            cancelled = true
        }

        fun run() {
            if (cancelled || ran) return
            ran = true
            action()
        }

        fun runIgnoringCancellation() {
            if (ran) return
            ran = true
            action()
        }
    }

    private class FakeLauncher : AndroidActivityRequestLauncher {
        val launches = mutableListOf<AndroidActivityRequestLaunch>()
        var outcome: (AndroidActivityRequestLaunch) -> AndroidActivityRequestLaunchOutcome = { request ->
            when (val payload = request.intent.payload) {
                is AndroidActivityRequestPayload.OpenPlatformSettings ->
                    AndroidActivityRequestLaunchOutcome.SettingsLaunched(payload.destination)
                else -> AndroidActivityRequestLaunchOutcome.Launched
            }
        }

        override fun launch(request: AndroidActivityRequestLaunch): AndroidActivityRequestLaunchOutcome {
            launches += request
            return outcome(request)
        }
    }

    private fun exportPayload(): AndroidActivityRequestPayload.ExportDiagnostics =
        AndroidActivityRequestPayload.ExportDiagnostics(
            AndroidActivityDiagnosticsExportManifest(
                fileName = "netpilot-diagnostics.txt",
                mediaType = "text/plain; charset=utf-8",
                contentSizeBytes = 21,
                contentSha256 =
                    "sha256:00e4a57bf642ce720dd34c1e1279d501ad264ecbfb3b5441fb10a083c679e140",
                chunkCount = 2,
            ),
        )

    private fun exportChunk(
        index: Int,
        text: String,
    ): AndroidActivityDiagnosticsExportChunk {
        val bytes = text.toByteArray(Charsets.UTF_8)
        return AndroidActivityDiagnosticsExportChunk(
            index = index,
            data = bytes,
            dataSha256 = AndroidActivityDiagnosticsExportChunk.sha256Fingerprint(bytes),
        ).also { bytes.fill(0) }
    }

    private fun profileResult(
        sourceName: String = "profile.yaml",
        content: String = "proxies: []\nrules: []\n",
    ): AndroidPickedProfileFileActivityResult {
        val bytes = content.toByteArray(Charsets.UTF_8)
        return try {
            val descriptor = ProfileContentDescriptor.newBuilder()
                .setContentSizeBytes(bytes.size.toLong())
                .setContentSha256(
                    AndroidActivityDiagnosticsExportChunk.sha256Fingerprint(bytes),
                )
                .build()
            AndroidPickedProfileFileActivityResult(
                sourceName = sourceName,
                contentLease = ProfileContentLease.newBuilder()
                    .setOpaqueToken(
                        "pc1:$NOW:${NOW + 30L * 60L * 1_000L}:${"a".repeat(32)}",
                    )
                    .setDescriptor(descriptor)
                    .setCreatedUnixMs(NOW)
                    .setExpiresUnixMs(NOW + 30L * 60L * 1_000L)
                    .build(),
            )
        } finally {
            bytes.fill(0)
        }
    }

    private fun accepted(result: AndroidActivityRequestBeginResult): AndroidActivityRequestReceipt =
        (result as AndroidActivityRequestBeginResult.Accepted).receipt

    private fun found(result: AndroidActivityRequestQueryResult): AndroidActivityRequestReceipt =
        (result as AndroidActivityRequestQueryResult.Found).receipt

    private fun applied(result: AndroidActivityRequestCallbackResult): AndroidActivityRequestReceipt =
        (result as AndroidActivityRequestCallbackResult.Applied).receipt

    private fun rejected(
        result: AndroidActivityRequestCallbackResult,
    ): AndroidActivityRequestCallbackRejection =
        (result as AndroidActivityRequestCallbackResult.Rejected).reason

    private fun attached(result: AndroidActivityRequestAttachResult): AndroidActivityRequestAttachResult.Attached =
        result as AndroidActivityRequestAttachResult.Attached

    private companion object {
        const val NOW = 1_735_689_600_000L
        const val EMPTY_OBJECT_FINGERPRINT =
            "sha256:44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a"
    }
}
