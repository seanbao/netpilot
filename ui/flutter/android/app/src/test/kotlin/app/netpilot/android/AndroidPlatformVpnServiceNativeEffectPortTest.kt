package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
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

    @Test
    fun `pre-dispatch provider busy is classified without invocation or message leakage`() {
        cases().forEach { case ->
            var reads = 0
            val runtime = RecordingRuntime { error("runtime must not be called") }
            val result = port(
                AndroidPlatformVpnServiceNativeRuntimeEvidenceProvider {
                    reads += 1
                    throw AndroidPlatformVpnServiceNativeOperationInFlightException()
                },
                runtime,
            ).execute(case.request)

            assertEquals(
                "VpnService evidence unavailable: stage=pre_dispatch; " +
                    "failure_kind=provider_throw; " +
                    "exception_class=AndroidPlatformVpnServiceNativeOperationInFlightException",
                evidenceDetail(result),
            )
            assertEquals(1, reads)
            assertTrue(runtime.commands.isEmpty())
        }
    }

    @Test
    fun `real poisoned owner snapshot reports only exception class and remains uncertain`() {
        val resources = ForbiddenResources()
        val exact = AndroidPlatformVpnServiceExactOwnerRuntime(
            resources = resources,
            operationRunner = AndroidPlatformVpnServiceNativeOperationRunner { _, _ ->
                error("poison must not admit native work")
            },
            witnessFactory = { "unused:private-witness" },
        )
        exact.markExternalUncertainty(PRIVATE_EVIDENCE)
        var reads = 0
        val runtime = RecordingRuntime { error("runtime must not be called") }
        val result = port(
            AndroidPlatformVpnServiceNativeRuntimeEvidenceProvider {
                reads += 1
                exact.snapshotOwner()
                evidence(APPLIED_OWNER, witness = "service:unreachable")
            },
            runtime,
        ).execute(cases()[3].request)

        assertEquals(
            "VpnService evidence unavailable: stage=pre_dispatch; " +
                "failure_kind=provider_throw; exception_class=IllegalStateException",
            evidenceDetail(result),
        )
        assertEquals(1, reads)
        assertEquals(0, resources.snapshotReads)
        assertTrue(runtime.commands.isEmpty())
    }

    @Test
    fun `invalid evidence fields have distinct fixed reasons without disclosing their values`() {
        cases().forEach { case ->
            listOf(
                evidence(case.ownerBefore, generation = 0, witness = PRIVATE_EVIDENCE) to
                    "invalid_service_generation",
                evidence(case.ownerBefore, witness = PRIVATE_EVIDENCE) to "invalid_witness",
            ).forEach { (bad, reason) ->
                val evidence = EvidenceQueue(bad)
                val runtime = RecordingRuntime { error("invalid evidence must not dispatch") }
                val result = port(evidence, runtime).execute(case.request)

                assertEquals(
                    "VpnService evidence unavailable: stage=pre_dispatch; " +
                        "failure_kind=$reason; exception_class=none",
                    evidenceDetail(result),
                )
                assertEquals(1, evidence.reads)
                assertTrue(runtime.commands.isEmpty())
            }
        }
    }

    @Test
    fun `post-success and post-failure evidence throws stay uncertain after one native call`() {
        cases().forEach { case ->
            listOf(false, true).forEach { failureOutcome ->
                var reads = 0
                val evidence = AndroidPlatformVpnServiceNativeRuntimeEvidenceProvider {
                    reads += 1
                    if (reads > 1) throw IllegalStateException(PRIVATE_EVIDENCE)
                    evidence(case.ownerBefore, witness = "service:valid-pre")
                }
                val runtime = RecordingRuntime {
                    if (failureOutcome) {
                        AndroidPlatformVpnServiceNativeRuntimeOutcome.FailedTerminal(
                            "runtime:terminal", "terminal before proof", case.ownerAfterFailure,
                        )
                    } else {
                        AndroidPlatformVpnServiceNativeRuntimeOutcome.Succeeded(
                            "runtime:success", case.ownerAfterSuccess, case.releasedOnSuccess,
                        )
                    }
                }
                val result = port(evidence, runtime).execute(case.request)
                val stage = if (failureOutcome) "post_failure" else "post_success"

                assertEquals(
                    "VpnService evidence unavailable: stage=$stage; " +
                        "failure_kind=provider_throw; exception_class=IllegalStateException",
                    evidenceDetail(result),
                )
                assertEquals(2, reads)
                assertEquals(1, runtime.commands.size)
            }
        }
    }

    @Test
    fun `already absent Cleanup still needs second valid evidence and never becomes Stop shortcut`() {
        val case = cases()[4]
        val evidence = EvidenceQueue(
            evidence(null, witness = "service:cleanup-pre"),
            evidence(null, witness = PRIVATE_EVIDENCE),
        )
        val runtime = RecordingRuntime { error("already absent cleanup must not invoke runtime") }
        val result = port(evidence, runtime).execute(case.request)

        assertEquals(
            "VpnService evidence unavailable: stage=already_released_cleanup; " +
                "failure_kind=invalid_witness; exception_class=none",
            evidenceDetail(result),
        )
        assertEquals(2, evidence.reads)
        assertTrue(runtime.commands.isEmpty())
    }

    @Test
    fun `anonymous provider failure uses bounded class fallback without cause or stack`() {
        val result = port(
            AndroidPlatformVpnServiceNativeRuntimeEvidenceProvider {
                throw object : IllegalStateException(PRIVATE_EVIDENCE, IllegalArgumentException(PRIVATE_EVIDENCE)) {}
            },
            RecordingRuntime { error("provider failure must not invoke runtime") },
        ).execute(cases().first().request)

        assertEquals(
            "VpnService evidence unavailable: stage=pre_dispatch; " +
                "failure_kind=provider_throw; exception_class=Throwable",
            evidenceDetail(result),
        )
    }

    private fun evidenceDetail(result: AndroidPlatformNativeEffectOutcome): String {
        assertTrue(result is AndroidPlatformNativeEffectOutcome.OutcomeUncertain)
        assertTrue(result !is AndroidPlatformNativeEffectOutcome.RetryableRejectedBeforeDispatch)
        val detail = (result as AndroidPlatformNativeEffectOutcome.OutcomeUncertain).detail
        assertFalse(detail.contains(PRIVATE_EVIDENCE))
        assertFalse(detail.contains("private-password"))
        assertFalse(detail.contains("/private/provider"))
        assertFalse(detail.contains("AndroidTunnelArtifactOwner"))
        assertTrue(detail.length <= 256)
        return detail
    }

    private class ForbiddenResources : AndroidPlatformVpnServiceExactOwnerResources {
        var snapshotReads = 0
            private set

        override fun snapshot(): AndroidPlatformVpnServiceResourceEvidence {
            snapshotReads += 1
            error("poisoned snapshot must fail before reading resources")
        }
        override fun start(command: AndroidPlatformVpnServiceNativeCommand.Start, config: String) =
            error("no resource operation allowed")
        override fun reload(command: AndroidPlatformVpnServiceNativeCommand.Reload, config: String) =
            error("no resource operation allowed")
        override fun rollback(command: AndroidPlatformVpnServiceNativeCommand.Rollback, config: String) =
            error("no resource operation allowed")
        override fun release(owner: AndroidTunnelArtifactOwner) = error("no resource operation allowed")
        override fun abandon() = error("no resource operation allowed")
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
        const val PRIVATE_EVIDENCE = "private-password@example.invalid /private/provider payload=owner-secret"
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
