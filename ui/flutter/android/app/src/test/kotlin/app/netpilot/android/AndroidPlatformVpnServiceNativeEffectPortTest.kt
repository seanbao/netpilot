package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformVpnServiceNativeEffectPortTest {
    @Test
    fun `five native requests map exactly and require post-success owner proof`() {
        cases().forEachIndexed { index, case ->
            val evidence = EvidenceQueue(
                evidence(case.ownerBefore, witness = "service:pre-$index"),
                evidence(case.ownerAfterSuccess, witness = "service:post-$index"),
            )
            val runtime = RecordingRuntime { command ->
                AndroidPlatformVpnServiceNativeRuntimeOutcome.Succeeded(
                    externalWitnessID = "runtime:success-$index",
                    observedOwner = case.ownerAfterSuccess,
                    releasedOwner = case.releasedOnSuccess,
                ).also { assertExactMapping(case.request, command) }
            }

            val result = port(evidence, runtime).execute(case.request)

            assertEquals(
                AndroidPlatformNativeEffectOutcome.Succeeded("runtime:success-$index"),
                result,
            )
            assertEquals(1, runtime.commands.size)
            assertEquals(2, evidence.reads)
        }
    }

    @Test
    fun `terminal outcomes require the exact retained owner for every native kind`() {
        cases().forEachIndexed { index, case ->
            val evidence = EvidenceQueue(
                evidence(case.ownerBefore, witness = "service:terminal-pre-$index"),
                evidence(case.ownerAfterFailure, witness = "service:terminal-post-$index"),
            )
            val runtime = RecordingRuntime {
                AndroidPlatformVpnServiceNativeRuntimeOutcome.FailedTerminal(
                    externalWitnessID = "runtime:terminal-$index",
                    detail = "native terminal failure $index",
                    observedOwner = case.ownerAfterFailure,
                )
            }

            val result = port(evidence, runtime).execute(case.request)

            assertEquals(
                AndroidPlatformNativeEffectOutcome.FailedTerminal(
                    externalWitnessID = "runtime:terminal-$index",
                    detail = "native terminal failure $index",
                    nativeOwnerObservation = case.failureObservation,
                ),
                result,
            )
            assertEquals(1, runtime.commands.size)
            assertEquals(2, evidence.reads)
        }
    }

    @Test
    fun `stale instance and foreground gate reject before runtime dispatch`() {
        val case = cases().first()
        val staleInstance = EvidenceQueue(
            evidence(case.ownerBefore, current = false, witness = "service:stale-instance"),
        )
        val staleGeneration = EvidenceQueue(
            evidence(case.ownerBefore, generation = SERVICE_GENERATION + 1, witness = "service:stale-generation"),
        )
        val foreground = EvidenceQueue(
            evidence(case.ownerBefore, foreground = false, witness = "service:foreground-pending"),
        )

        listOf(staleInstance, staleGeneration, foreground).forEach { evidence ->
            val runtime = RecordingRuntime { error("runtime must not be called") }
            val result = port(evidence, runtime).execute(case.request)
            assertTrue(result is AndroidPlatformNativeEffectOutcome.RetryableRejectedBeforeDispatch)
            assertTrue(runtime.commands.isEmpty())
            assertEquals(1, evidence.reads)
        }
    }

    @Test
    fun `runtime rejection is the only runtime result mapped to NotApplied`() {
        val case = cases()[1]
        val evidence = EvidenceQueue(evidence(case.ownerBefore, witness = "service:pre-rejection"))
        val runtime = RecordingRuntime {
            AndroidPlatformVpnServiceNativeRuntimeOutcome.RejectedBeforeDispatch(
                externalWitnessID = "runtime:queue-rejected",
                detail = "runtime queue full\nretry",
            )
        }

        val result = port(evidence, runtime).execute(case.request)

        assertEquals(
            AndroidPlatformNativeEffectOutcome.RetryableRejectedBeforeDispatch(
                "runtime:queue-rejected",
                "runtime queue full retry",
            ),
            result,
        )
        assertEquals(1, evidence.reads)
    }

    @Test
    fun `runtime exception explicit uncertainty and missing evidence never become NotApplied`() {
        val case = cases()[1]
        val thrown = port(
            EvidenceQueue(evidence(case.ownerBefore, witness = "service:pre-throw")),
            RecordingRuntime { throw IllegalStateException("binder died") },
        ).execute(case.request)
        val explicit = port(
            EvidenceQueue(evidence(case.ownerBefore, witness = "service:pre-uncertain")),
            RecordingRuntime {
                AndroidPlatformVpnServiceNativeRuntimeOutcome.Uncertain("native callback lost")
            },
        ).execute(case.request)
        val missingEvidence = port(
            AndroidPlatformVpnServiceNativeRuntimeEvidenceProvider { error("actor unavailable") },
            RecordingRuntime { error("runtime must not be called") },
        ).execute(case.request)

        listOf(thrown, explicit, missingEvidence).forEach { result ->
            assertTrue(result is AndroidPlatformNativeEffectOutcome.OutcomeUncertain)
            assertTrue(result !is AndroidPlatformNativeEffectOutcome.RetryableRejectedBeforeDispatch)
        }
    }

    @Test
    fun `pre-dispatch owner mismatch retries while post-dispatch mismatches stay uncertain`() {
        val reload = cases()[1]
        val replaced = port(
            EvidenceQueue(
                evidence(reload.ownerBefore, witness = "service:before-replacement"),
                evidence(
                    reload.ownerAfterSuccess,
                    current = false,
                    generation = SERVICE_GENERATION + 1,
                    witness = "service:after-replacement",
                ),
            ),
            RecordingRuntime {
                AndroidPlatformVpnServiceNativeRuntimeOutcome.Succeeded(
                    "runtime:success-before-replacement",
                    reload.ownerAfterSuccess,
                )
            },
        ).execute(reload.request)

        val preMismatchRuntime = RecordingRuntime { error("runtime must not be called") }
        val preMismatch = port(
            EvidenceQueue(evidence(DESIRED_OWNER, witness = "service:wrong-pre-owner")),
            preMismatchRuntime,
        ).execute(reload.request)

        val terminalMismatch = port(
            EvidenceQueue(
                evidence(reload.ownerBefore, witness = "service:terminal-owner-pre"),
                evidence(DESIRED_OWNER, witness = "service:terminal-owner-post"),
            ),
            RecordingRuntime {
                AndroidPlatformVpnServiceNativeRuntimeOutcome.FailedTerminal(
                    "runtime:wrong-terminal-owner",
                    "failed",
                    DESIRED_OWNER,
                )
            },
        ).execute(reload.request)

        val successOutcomeMismatch = port(
            EvidenceQueue(
                evidence(reload.ownerBefore, witness = "service:success-owner-pre"),
                evidence(reload.ownerAfterSuccess, witness = "service:success-owner-post"),
            ),
            RecordingRuntime {
                AndroidPlatformVpnServiceNativeRuntimeOutcome.Succeeded(
                    "runtime:wrong-success-owner",
                    APPLIED_OWNER,
                )
            },
        ).execute(reload.request)

        val stop = cases()[3]
        val releasedOwnerMismatch = port(
            EvidenceQueue(
                evidence(stop.ownerBefore, witness = "service:release-owner-pre"),
                evidence(null, witness = "service:release-owner-post"),
            ),
            RecordingRuntime {
                AndroidPlatformVpnServiceNativeRuntimeOutcome.Succeeded(
                    "runtime:wrong-released-owner",
                    observedOwner = null,
                    releasedOwner = DESIRED_OWNER,
                )
            },
        ).execute(stop.request)

        assertTrue(
            preMismatch is AndroidPlatformNativeEffectOutcome.RetryableRejectedBeforeDispatch,
        )
        listOf(
            replaced,
            terminalMismatch,
            successOutcomeMismatch,
            releasedOwnerMismatch,
        ).forEach { result ->
            assertTrue(result is AndroidPlatformNativeEffectOutcome.OutcomeUncertain)
        }
        assertTrue(preMismatchRuntime.commands.isEmpty())
    }

    @Test
    fun `Cleanup already absent is idempotent without native dispatch but Stop still retries`() {
        val cleanup = cases()[4]
        val cleanupRuntime = RecordingRuntime { error("already absent Cleanup must not dispatch") }
        val cleanupResult = port(
            EvidenceQueue(
                evidence(null, witness = "service:cleanup-absent-pre"),
                evidence(null, witness = "service:cleanup-absent-post"),
            ),
            cleanupRuntime,
        ).execute(cleanup.request)

        assertEquals(
            AndroidPlatformNativeEffectOutcome.Succeeded("service:cleanup-absent-post"),
            cleanupResult,
        )
        assertTrue(cleanupRuntime.commands.isEmpty())

        val stop = cases()[3]
        val stopRuntime = RecordingRuntime { error("absent Stop must not dispatch") }
        val stopResult = port(
            EvidenceQueue(evidence(null, witness = "service:stop-absent")),
            stopRuntime,
        ).execute(stop.request)

        assertTrue(stopResult is AndroidPlatformNativeEffectOutcome.RetryableRejectedBeforeDispatch)
        assertTrue(stopRuntime.commands.isEmpty())
    }

    @Test
    fun `foreground loss after native success is uncertain even with an exact owner`() {
        val start = cases().first()
        val result = port(
            EvidenceQueue(
                evidence(start.ownerBefore, witness = "service:foreground-pre"),
                evidence(
                    start.ownerAfterSuccess,
                    foreground = false,
                    witness = "service:foreground-lost-post",
                ),
            ),
            RecordingRuntime {
                AndroidPlatformVpnServiceNativeRuntimeOutcome.Succeeded(
                    externalWitnessID = "runtime:success-without-foreground",
                    observedOwner = start.ownerAfterSuccess,
                )
            },
        ).execute(start.request)

        assertTrue(result is AndroidPlatformNativeEffectOutcome.OutcomeUncertain)
    }

    @Test
    fun `plain recovery authorization without a verified receipt capability cannot cold start`() {
        val reload = cases()[1]
        val request = (reload.request as AndroidPlatformNativeEffectRequest.Reload).copy(
            recoveryAuthorization = AndroidPlatformNativeRuntimeRecoveryAuthorization(
                effectID = reload.request.claim.effectID,
                priorAttempt = 1,
                priorClaimFingerprint = "sha256:${"8".repeat(64)}",
                priorFenceFingerprint = "sha256:${"9".repeat(64)}",
                externalWitnessID = "receipt:old-runtime",
            ),
        )
        val runtime = RecordingRuntime { error("unverified recovery must not reach native runtime") }

        val result = port(
            EvidenceQueue(evidence(null, witness = "service:empty-recovery")),
            runtime,
        ).execute(request)

        assertTrue(result is AndroidPlatformNativeEffectOutcome.OutcomeUncertain)
        assertTrue(runtime.commands.isEmpty())
    }

    private fun port(
        evidence: AndroidPlatformVpnServiceNativeRuntimeEvidenceProvider,
        runtime: AndroidPlatformVpnServiceNativeRuntimePort,
    ) = AndroidPlatformVpnServiceNativeEffectPort(
        expectedServiceOwnerLease = AndroidVpnServiceOwnerLease(SERVICE_GENERATION),
        evidenceProvider = evidence,
        runtime = runtime,
    )

    private fun evidence(
        owner: AndroidTunnelArtifactOwner?,
        current: Boolean = true,
        generation: Long = SERVICE_GENERATION,
        foreground: Boolean = true,
        witness: String,
    ) = AndroidPlatformVpnServiceNativeRuntimeEvidence(
        isCurrentServiceInstance = current,
        serviceOwnerGeneration = generation,
        foregroundReady = foreground,
        activeOwner = owner,
        observationWitnessID = witness,
    )

    private fun assertExactMapping(
        request: AndroidPlatformNativeEffectRequest,
        command: AndroidPlatformVpnServiceNativeCommand,
    ) {
        when {
            request is AndroidPlatformNativeEffectRequest.Start &&
                command is AndroidPlatformVpnServiceNativeCommand.Start -> {
                assertEquals(request.desiredSession, command.desiredOwner.sessionCursor)
                assertEquals(request.desiredArtifact, command.desiredArtifact)
                assertEquals(request.profileID, command.profileID)
                assertEquals(request.clashPort, command.clashPort)
            }
            request is AndroidPlatformNativeEffectRequest.Reload &&
                command is AndroidPlatformVpnServiceNativeCommand.Reload -> {
                assertEquals(request.appliedSession, command.appliedOwner.sessionCursor)
                assertEquals(request.appliedArtifact, command.appliedArtifact)
                assertEquals(request.desiredSession, command.desiredOwner.sessionCursor)
                assertEquals(request.desiredArtifact, command.desiredArtifact)
            }
            request is AndroidPlatformNativeEffectRequest.Rollback &&
                command is AndroidPlatformVpnServiceNativeCommand.Rollback -> {
                assertEquals(request.failedSession, command.failedOwner.sessionCursor)
                assertEquals(request.failedArtifact, command.failedArtifact)
                assertEquals(request.restoredSession, command.restoredOwner.sessionCursor)
                assertEquals(request.restoredArtifact, command.restoredArtifact)
            }
            request is AndroidPlatformNativeEffectRequest.Stop &&
                command is AndroidPlatformVpnServiceNativeCommand.Stop -> {
                assertEquals(request.releasedOwner, command.releasedOwner)
                assertEquals(request.stoppedSession, command.stoppedSession)
            }
            request is AndroidPlatformNativeEffectRequest.Cleanup &&
                command is AndroidPlatformVpnServiceNativeCommand.Cleanup -> {
                assertEquals(request.releasedOwner, command.releasedOwner)
                assertEquals(request.stoppedSession, command.stoppedSession)
            }
            else -> error("native request mapped to the wrong runtime command")
        }
    }

    private fun cases(): List<Case> = listOf(
        Case(
            request = AndroidPlatformNativeEffectRequest.Start(
                claim(AndroidHostCommandEffectKind.StartNativeTunnel),
                DESIRED_CURSOR,
                DESIRED_ARTIFACT,
                PROFILE_ID,
                CLASH_PORT,
            ),
            ownerBefore = null,
            ownerAfterSuccess = DESIRED_OWNER,
            ownerAfterFailure = null,
            failureObservation = AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied,
        ),
        Case(
            request = AndroidPlatformNativeEffectRequest.Reload(
                claim(AndroidHostCommandEffectKind.ReloadNativeTunnel),
                APPLIED_CURSOR,
                APPLIED_ARTIFACT,
                DESIRED_CURSOR,
                DESIRED_ARTIFACT,
                PROFILE_ID,
                CLASH_PORT,
            ),
            ownerBefore = APPLIED_OWNER,
            ownerAfterSuccess = DESIRED_OWNER,
            ownerAfterFailure = APPLIED_OWNER,
            failureObservation = AndroidHostCommandNativeOwnerObservation.PreviousOwnerRetained,
        ),
        Case(
            request = AndroidPlatformNativeEffectRequest.Rollback(
                claim(AndroidHostCommandEffectKind.RollbackNativeTunnel),
                DESIRED_CURSOR,
                DESIRED_ARTIFACT,
                APPLIED_CURSOR,
                APPLIED_ARTIFACT,
                PROFILE_ID,
                CLASH_PORT,
            ),
            ownerBefore = DESIRED_OWNER,
            ownerAfterSuccess = APPLIED_OWNER,
            ownerAfterFailure = DESIRED_OWNER,
            failureObservation =
                AndroidHostCommandNativeOwnerObservation.FailedDesiredOwnerRetained,
        ),
        Case(
            request = AndroidPlatformNativeEffectRequest.Stop(
                claim(AndroidHostCommandEffectKind.StopNativeTunnel),
                APPLIED_OWNER,
                STOPPED_CURSOR,
            ),
            ownerBefore = APPLIED_OWNER,
            ownerAfterSuccess = null,
            ownerAfterFailure = APPLIED_OWNER,
            releasedOnSuccess = APPLIED_OWNER,
            failureObservation = AndroidHostCommandNativeOwnerObservation.CleanupOwnerRetained,
        ),
        Case(
            request = AndroidPlatformNativeEffectRequest.Cleanup(
                claim(AndroidHostCommandEffectKind.CleanupSupersededTunnel),
                APPLIED_OWNER,
                STOPPED_CURSOR,
            ),
            ownerBefore = APPLIED_OWNER,
            ownerAfterSuccess = null,
            ownerAfterFailure = APPLIED_OWNER,
            releasedOnSuccess = APPLIED_OWNER,
            failureObservation = AndroidHostCommandNativeOwnerObservation.CleanupOwnerRetained,
        ),
    )

    private fun claim(kind: AndroidHostCommandEffectKind) = AndroidHostCommandEffectClaim(
        effectID = "e1:${kind.ordinal.toString(16).padStart(32, '0')}",
        ordinal = 1,
        commandRef = COMMAND_REF,
        kind = kind,
        attempt = 1,
        leaseOwner = "service-native-test",
        leaseUntilUnixMs = NOW + 5_000,
        targetSession = null,
        desiredSession = null,
        desiredArtifact = null,
        appliedArtifact = null,
        cleanupTarget = null,
    )

    private class EvidenceQueue(
        vararg evidence: AndroidPlatformVpnServiceNativeRuntimeEvidence,
    ) : AndroidPlatformVpnServiceNativeRuntimeEvidenceProvider {
        private val queue = ArrayDeque(evidence.toList())
        var reads = 0
            private set

        override fun snapshot(): AndroidPlatformVpnServiceNativeRuntimeEvidence {
            reads += 1
            return queue.removeFirst()
        }
    }

    private class RecordingRuntime(
        private val execute: (AndroidPlatformVpnServiceNativeCommand) ->
            AndroidPlatformVpnServiceNativeRuntimeOutcome,
    ) : AndroidPlatformVpnServiceNativeRuntimePort {
        val commands = mutableListOf<AndroidPlatformVpnServiceNativeCommand>()

        private fun run(command: AndroidPlatformVpnServiceNativeCommand):
            AndroidPlatformVpnServiceNativeRuntimeOutcome {
            commands += command
            return execute(command)
        }

        override fun start(command: AndroidPlatformVpnServiceNativeCommand.Start) = run(command)
        override fun reload(command: AndroidPlatformVpnServiceNativeCommand.Reload) = run(command)
        override fun rollback(command: AndroidPlatformVpnServiceNativeCommand.Rollback) = run(command)
        override fun stop(command: AndroidPlatformVpnServiceNativeCommand.Stop) = run(command)
        override fun cleanup(command: AndroidPlatformVpnServiceNativeCommand.Cleanup) = run(command)
    }

    private data class Case(
        val request: AndroidPlatformNativeEffectRequest,
        val ownerBefore: AndroidTunnelArtifactOwner?,
        val ownerAfterSuccess: AndroidTunnelArtifactOwner?,
        val ownerAfterFailure: AndroidTunnelArtifactOwner?,
        val releasedOnSuccess: AndroidTunnelArtifactOwner? = null,
        val failureObservation: AndroidHostCommandNativeOwnerObservation,
    )

    private companion object {
        const val NOW = 12_000_000L
        const val SERVICE_GENERATION = 7L
        const val PROFILE_ID = "vpn-runtime-profile"
        const val CLASH_PORT = 7890
        const val APPLIED_CONFIG = "{\"revision\":1}"
        const val DESIRED_CONFIG = "{\"revision\":2}"
        val COMMAND_REF = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"a".repeat(32)}",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = "sha256:${"b".repeat(64)}",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        )
        val APPLIED_CURSOR = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("1".repeat(64), 1),
            1,
            NOW - 100,
        )
        val DESIRED_CURSOR = AndroidTunnelSessionCursor(APPLIED_CURSOR.ref, 2, NOW + 1)
        val STOPPED_CURSOR = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("9".repeat(64), 2),
            1,
            NOW + 2,
        )
        val CORE_LINEAGE = "s1:${"c".repeat(32)}"
        val APPLIED_DESCRIPTOR = descriptor(APPLIED_CONFIG, 1)
        val DESIRED_DESCRIPTOR = descriptor(DESIRED_CONFIG, 2)
        val APPLIED_ARTIFACT = AndroidPlatformNativeArtifact(
            APPLIED_DESCRIPTOR,
            APPLIED_CONFIG.toByteArray(StandardCharsets.UTF_8),
        )
        val DESIRED_ARTIFACT = AndroidPlatformNativeArtifact(
            DESIRED_DESCRIPTOR,
            DESIRED_CONFIG.toByteArray(StandardCharsets.UTF_8),
        )
        val APPLIED_OWNER = AndroidTunnelArtifactOwner(APPLIED_CURSOR, APPLIED_DESCRIPTOR)
        val DESIRED_OWNER = AndroidTunnelArtifactOwner(DESIRED_CURSOR, DESIRED_DESCRIPTOR)

        fun descriptor(config: String, generation: Long): AndroidTunnelArtifactDescriptor {
            val bytes = config.toByteArray(StandardCharsets.UTF_8)
            val hash = MessageDigest.getInstance("SHA-256")
                .digest(bytes)
                .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }
            return AndroidTunnelArtifactDescriptor(
                AndroidTunnelArtifactContentIdentity(hash, bytes.size.toLong()),
                AndroidTunnelArtifactProvenance(
                    AndroidCoreStateVersion(CORE_LINEAGE, generation),
                    smartRouting = generation > 1,
                ),
            )
        }
    }
}
