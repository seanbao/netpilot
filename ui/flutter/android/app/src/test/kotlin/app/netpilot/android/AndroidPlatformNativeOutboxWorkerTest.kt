package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicReference
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformNativeOutboxWorkerTest {
    @Test
    fun `pending Start reissue keeps the original policy and terminal replay never adopts a new one`() {
        val expected = "sha256:" + "7".repeat(64)
        val scenario = claimedStart("c1", expected)
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, scenario.artifacts, events)
        val native = RecordingNative(events)
        var prepares = 0
        val port = object : AndroidCoreExecutableArtifactSnapshotPort {
            override fun prepare(applied: AndroidPlatformTunnelSessionMaterialization): AndroidCoreExecutableArtifactSnapshot =
                error("explicit Start cannot discard its original expectation")
            override fun prepare(applied: AndroidPlatformTunnelSessionMaterialization,
                expectedRoutingPolicySHA256: String?): AndroidCoreExecutableArtifactSnapshot {
                prepares += 1
                assertEquals(expected, expectedRoutingPolicySHA256)
                return matchingCoreArtifact(applied).copy(routingPolicySHA256 = expected)
            }
        }
        val first = worker(store, native, RecordingScheduler(events),
            artifactReissuer = AndroidPreparedNativeArtifactReissuer(port)).execute(scenario.claim)
        assertTrue(first is AndroidPlatformNativeOutboxWorkerResult.Committed)
        assertEquals(1, prepares)
        assertEquals(1, native.requests.size)
        val alreadyApplied = store.current
        val replay = worker(store, native, RecordingScheduler(events),
            artifactReissuer = AndroidPlatformNativeArtifactReissuer { error("policy changed after actual application") })
            .execute(scenario.claim)
        assertTrue(replay is AndroidPlatformNativeOutboxWorkerResult.Replayed)
        assertEquals(alreadyApplied, store.current)
        assertEquals(1, prepares)
        assertEquals(1, native.requests.size)
    }

    @Test
    fun `late policy mismatch or missing proof retains exact claim without invented native negative`() {
        val expected = "sha256:" + "7".repeat(64)
        val scenario = claimedStart("c2", expected)
        val reissuers = listOf<AndroidPlatformNativeArtifactReissuer?>(null,
            AndroidPreparedNativeArtifactReissuer(AndroidCoreExecutableArtifactSnapshotPort { matchingCoreArtifact(it) }),
            AndroidPreparedNativeArtifactReissuer(object : AndroidCoreExecutableArtifactSnapshotPort {
                override fun prepare(applied: AndroidPlatformTunnelSessionMaterialization) = matchingCoreArtifact(applied)
                override fun prepare(applied: AndroidPlatformTunnelSessionMaterialization,
                    expectedRoutingPolicySHA256: String?): AndroidCoreExecutableArtifactSnapshot {
                    assertEquals(expected, expectedRoutingPolicySHA256)
                    return matchingCoreArtifact(applied).copy(routingPolicySHA256 = "sha256:" + "8".repeat(64))
                }
            }))
        for (reissuer in reissuers) {
            val events = mutableListOf<String>()
            val recovered = AndroidPlatformStateAuthoritySqlRowCodec.decode(
                AndroidPlatformStateAuthoritySqlRowCodec.encode(scenario.authority))
            val store = FakeStore(recovered, scenario.artifacts, events)
            val native = RecordingNative(events)
            val retries = RecordingRetryScheduler(events)
            assertThrows(AndroidPlatformNativeOutcomeUncertainException::class.java) {
                worker(store, native, RecordingScheduler(events), retryScheduler = retries,
                    artifactReissuer = reissuer).execute(scenario.claim)
            }
            assertEquals(recovered, store.current)
            assertEquals(0, store.commitCount)
            assertTrue(native.requests.isEmpty())
            assertTrue(retries.schedules.isEmpty())
            assertEquals(AndroidHostCommandEffectState.Claimed, store.current.effect().state)
            assertEquals(scenario.authority.effect(), store.current.effect())
        }
    }

    @Test
    fun `recovered Start and Reload reissue exact stored artifact before native dispatch`() {
        listOf(claimedStart("b1"), claimedReload("b2")).forEach { scenario ->
            val events = mutableListOf<String>()
            // Reconstruct the durable state without any process-local issuance state.
            val recovered = AndroidPlatformStateAuthoritySqlRowCodec.decode(
                AndroidPlatformStateAuthoritySqlRowCodec.encode(scenario.authority),
            )
            val store = FakeStore(recovered, scenario.artifacts, events)
            val native = RecordingNative(events)
            val issued = mutableListOf<AndroidPlatformTunnelSessionMaterialization>()
            val reissuer = AndroidPreparedNativeArtifactReissuer(AndroidCoreExecutableArtifactSnapshotPort {
                events += "core-prepare"
                issued += it
                matchingCoreArtifact(it).copy(
                    sourceStateVersion = it.descriptor.sourceStateVersion.copy(generation = 50),
                    profileContentSHA256 = "sha256:" + "c".repeat(64),
                    configurationRevision = "sha256:" + "d".repeat(64),
                )
            })
            val result = worker(store, native, RecordingScheduler(events), artifactReissuer = reissuer)
                .execute(scenario.claim) as AndroidPlatformNativeOutboxWorkerResult.Committed

            assertEquals(scenario.claim.desiredArtifact, issued.single().descriptor)
            assertArrayEquals(scenario.artifacts.getValue(issued.single().descriptor.content), issued.single().config.toByteArray())
            assertEquals(1, native.requests.size)
            val originalSource = requireNotNull(when (val request = native.requests.single()) {
                is AndroidPlatformNativeEffectRequest.Start -> request.appliedSourceReceipt
                is AndroidPlatformNativeEffectRequest.Reload -> request.appliedSourceReceipt
                else -> error("expected exact Start/Reload source transport")
            })
            assertEquals("sha256:" + "c".repeat(64), originalSource.profileContentSHA256)
            assertEquals("sha256:" + "d".repeat(64), originalSource.configurationRevision)
            assertEquals(50L, originalSource.sourceStateVersion.generation)
            assertTrue(originalSource.matches(issued.single().profileID, issued.single().descriptor))
            assertTrue(events.indexOf("core-prepare") < events.indexOf("native"))
            // Fresh Core learning generations never rewrite the durable executable artifact.
            assertEquals(scenario.claim.desiredArtifact, result.authority.host.artifactLifecycle.applied?.artifact)
        }
    }

    @Test
    fun `reissue mismatch or unavailable Core proves not dispatched and keeps artifact for recovery`() {
        val scenario = claimedStart("b3")
        val variants: List<(AndroidPlatformTunnelSessionMaterialization) -> AndroidCoreExecutableArtifactSnapshot> = listOf(
            { matchingCoreArtifact(it).copy(configHash = "0".repeat(64)) },
            { matchingCoreArtifact(it).copy(profileID = "another-profile") },
            { matchingCoreArtifact(it).copy(effectiveSmartRouting = !it.descriptor.smartRouting) },
            { matchingCoreArtifact(it).copy(sourceStateVersion = AndroidCoreStateVersion("s1:${"f".repeat(32)}", 1)) },
            { throw IllegalStateException("Core is temporarily unavailable") },
        )
        variants.forEach { candidate ->
            val events = mutableListOf<String>()
            val store = FakeStore(scenario.authority, scenario.artifacts, events)
            val native = RecordingNative(events)
            var prepares = 0
            val retries = RecordingRetryScheduler(events)
            val worker = worker(store, native, RecordingScheduler(events), retryScheduler = retries,
                artifactReissuer = AndroidPreparedNativeArtifactReissuer(AndroidCoreExecutableArtifactSnapshotPort {
                    prepares += 1
                    candidate(it)
                }),
            )
            val result = worker.execute(scenario.claim) as AndroidPlatformNativeOutboxWorkerResult.RetryableRejected

            assertEquals(1, prepares)
            assertTrue(native.requests.isEmpty())
            assertEquals(AndroidHostCommandEffectProofOutcome.NotApplied, result.authority.effect().lastProof?.outcome)
            assertEquals("core-artifact:reissue-not-applied", result.authority.effect().lastProof?.externalWitnessID)
            assertEquals(AndroidHostCommandEffectState.Ready, result.authority.effect().state)
            assertEquals(scenario.claim.desiredArtifact, result.authority.host.artifactLifecycle.prepared?.artifact)
            assertEquals(1, retries.schedules.size)
            worker.execute(scenario.claim)
            assertEquals(1, prepares) // Replaying an already settled claim never repeats Core/native.
        }
    }

    @Test
    fun `claim changes during Core reissue cannot dispatch native work`() {
        val scenario = claimedStart("b4")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, scenario.artifacts, events)
        val repository = AndroidPlatformStateRepository(store)
        val native = RecordingNative(events)
        val worker = AndroidPlatformNativeOutboxWorker(
            repository, native, RecordingScheduler(events), RecordingRetryScheduler(events),
            AndroidPlatformNativeTimeSource { NOW + 10 },
            artifactReissuer = AndroidPreparedNativeArtifactReissuer(AndroidCoreExecutableArtifactSnapshotPort {
                val current = repository.snapshotAuthority()
                commitAuthority(repository, current, rebindClaimLease(current))
                matchingCoreArtifact(it)
            }),
        )

        assertThrows(AndroidPlatformNativeOutboxException::class.java) { worker.execute(scenario.claim) }
        assertTrue(native.requests.isEmpty())
    }

    @Test
    fun `Stop and Cleanup do not depend on Core artifact reissuance`() {
        listOf(claimedStop("b5"), claimedCleanup("b6", listOf(DESIRED_OWNER, APPLIED_OWNER))).forEach { scenario ->
            val events = mutableListOf<String>()
            val native = RecordingNative(events)
            val worker = worker(FakeStore(scenario.authority, scenario.artifacts, events), native,
                RecordingScheduler(events), artifactReissuer = AndroidPlatformNativeArtifactReissuer {
                    error("Stop and Cleanup must not compile an artifact")
                },
            )
            worker.execute(scenario.claim)
            assertEquals(1, native.requests.size)
        }
    }

    @Test
    fun `Core source behind durable input cannot reissue identical bytes`() {
        val materialization = desiredMaterialization()
        val reissuer = AndroidPreparedNativeArtifactReissuer(AndroidCoreExecutableArtifactSnapshotPort {
            matchingCoreArtifact(it).copy(sourceStateVersion = CORE_APPLIED)
        })
        assertThrows(AndroidPlatformNativeArtifactReissueException::class.java) {
            reissuer.reissue(materialization)
        }
    }

    private fun matchingCoreArtifact(materialization: AndroidPlatformTunnelSessionMaterialization) =
        AndroidCoreExecutableArtifactSnapshot(
            materialization.profileID, materialization.descriptor.sourceStateVersion,
            materialization.descriptor.sha256, materialization.descriptor.smartRouting,
        )

    @Test
    fun `opaque Service executor reauthorizes then rereads and returns a typed commit`() {
        val scenario = claimedStart("a")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, scenario.artifacts, events)
        val repository = AndroidPlatformStateRepository(store)
        val native = RecordingNative(events)
        val executor = AndroidPlatformNativeServiceCommandExecutor(
            admission = AndroidPlatformNativeServiceAdmission(repository) { NOW + 10 },
            nativeWorker = AndroidPlatformNativeOutboxWorker(
                repository = repository,
                native = native,
                scheduler = RecordingScheduler(events),
                retryScheduler = RecordingRetryScheduler(events),
                timeSource = AndroidPlatformNativeTimeSource { NOW + 10 },
                postCommitLifecycleScan = { events += "lifecycle-scan" },
            ),
        )

        val result = executor.execute(
            AndroidPlatformNativeServiceDispatchTicketPolicy.issue(scenario.claim),
        ) as AndroidPlatformNativeServiceCommandResult.Committed

        assertEquals(AndroidHostCommandEffectKind.StartNativeTunnel, result.kind)
        assertEquals(AndroidHostCommandEffectState.Succeeded, result.authority.effect().state)
        assertEquals(1, native.requests.size)
        assertEquals("load", events.first())
        assertTrue(events[1].startsWith("read:"))
        assertEquals(1, events.count { it == "load" })
        assertEquals("lifecycle-scan", events.last())
    }

    @Test
    fun `Service executor rejects claim race expiry and duplicate ticket before native repeat`() {
        val raced = claimedStart("b")
        val racedEvents = mutableListOf<String>()
        val racedStore = FakeStore(raced.authority, raced.artifacts, racedEvents)
        val racedRepository = AndroidPlatformStateRepository(racedStore)
        val racedNative = RecordingNative(racedEvents)
        racedStore.afterRead = {
            val current = racedRepository.snapshotAuthority()
            commitAuthority(
                racedRepository,
                current,
                rebindClaimLease(current),
            )
        }
        val racedExecutor = AndroidPlatformNativeServiceCommandExecutor(
            AndroidPlatformNativeServiceAdmission(racedRepository) { NOW + 10 },
            AndroidPlatformNativeOutboxWorker(
                racedRepository,
                racedNative,
                RecordingScheduler(racedEvents),
                RecordingRetryScheduler(racedEvents),
                AndroidPlatformNativeTimeSource { NOW + 10 },
            ),
        )

        assertThrows(AndroidPlatformNativeOutboxException::class.java) {
            racedExecutor.execute(
                AndroidPlatformNativeServiceDispatchTicketPolicy.issue(raced.claim),
            )
        }
        assertTrue(racedNative.requests.isEmpty())
        assertEquals(1, racedEvents.count { it == "load" })
        assertTrue(racedEvents.any { it.startsWith("read:") })
        assertTrue(racedEvents.contains("commit"))

        val expired = claimedStart("c")
        val expiredEvents = mutableListOf<String>()
        val expiredStore = FakeStore(expired.authority, expired.artifacts, expiredEvents)
        val expiredRepository = AndroidPlatformStateRepository(expiredStore)
        val expiredNative = RecordingNative(expiredEvents)
        val expiredExecutor = AndroidPlatformNativeServiceCommandExecutor(
            AndroidPlatformNativeServiceAdmission(expiredRepository) {
                expired.claim.leaseUntilUnixMs
            },
            AndroidPlatformNativeOutboxWorker(
                expiredRepository,
                expiredNative,
                RecordingScheduler(expiredEvents),
                RecordingRetryScheduler(expiredEvents),
                AndroidPlatformNativeTimeSource { expired.claim.leaseUntilUnixMs },
            ),
        )
        assertThrows(AndroidPlatformNativeServiceDispatchException::class.java) {
            expiredExecutor.execute(
                AndroidPlatformNativeServiceDispatchTicketPolicy.issue(expired.claim),
            )
        }
        assertTrue(expiredNative.requests.isEmpty())
        assertEquals(listOf("load"), expiredEvents)

        val duplicate = claimedStart("d")
        val duplicateEvents = mutableListOf<String>()
        val duplicateStore = FakeStore(duplicate.authority, duplicate.artifacts, duplicateEvents)
        val duplicateRepository = AndroidPlatformStateRepository(duplicateStore)
        val duplicateNative = RecordingNative(duplicateEvents)
        val duplicateExecutor = AndroidPlatformNativeServiceCommandExecutor(
            AndroidPlatformNativeServiceAdmission(duplicateRepository) { NOW + 10 },
            AndroidPlatformNativeOutboxWorker(
                duplicateRepository,
                duplicateNative,
                RecordingScheduler(duplicateEvents),
                RecordingRetryScheduler(duplicateEvents),
                AndroidPlatformNativeTimeSource { NOW + 10 },
            ),
        )
        val duplicateTicket = AndroidPlatformNativeServiceDispatchTicketPolicy.issue(duplicate.claim)
        duplicateExecutor.execute(duplicateTicket)
        assertThrows(AndroidPlatformNativeServiceDispatchException::class.java) {
            duplicateExecutor.execute(duplicateTicket)
        }
        assertEquals(1, duplicateNative.requests.size)
    }

    @Test
    fun `Service executor maps exact settlement race to typed replay without native repeat`() {
        val scenario = claimedStart("e")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, scenario.artifacts, events)
        val repository = AndroidPlatformStateRepository(store)
        // Prime the one process Repository, then stop the admitted executor exactly at the worker
        // monitor. A second worker can settle the same claim in that admission-to-execution gap.
        repository.snapshotAuthority()
        val competingNative = RecordingNative(events)
        val executorNative = RecordingNative(events)
        val executorWorker = AndroidPlatformNativeOutboxWorker(
            repository,
            executorNative,
            RecordingScheduler(events),
            RecordingRetryScheduler(events),
            AndroidPlatformNativeTimeSource { NOW + 10 },
        )
        val executor = AndroidPlatformNativeServiceCommandExecutor(
            AndroidPlatformNativeServiceAdmission(repository) { NOW + 10 },
            executorWorker,
        )

        val monitorHeld = CountDownLatch(1)
        val releaseMonitor = CountDownLatch(1)
        val blocker = Thread {
            synchronized(executorWorker) {
                monitorHeld.countDown()
                check(releaseMonitor.await(5, TimeUnit.SECONDS))
            }
        }
        blocker.start()
        assertTrue(monitorHeld.await(5, TimeUnit.SECONDS))
        val resultRef = AtomicReference<AndroidPlatformNativeServiceCommandResult?>()
        val failureRef = AtomicReference<Throwable?>()
        val executing = Thread {
            try {
                resultRef.set(
                    executor.execute(
                        AndroidPlatformNativeServiceDispatchTicketPolicy.issue(scenario.claim),
                    ),
                )
            } catch (failure: Throwable) {
                failureRef.set(failure)
            }
        }
        executing.start()
        awaitBlocked(executing)

        AndroidPlatformNativeOutboxWorker(
            repository,
            competingNative,
            RecordingScheduler(events),
            RecordingRetryScheduler(events),
            AndroidPlatformNativeTimeSource { NOW + 10 },
        ).execute(scenario.claim)
        releaseMonitor.countDown()
        executing.join(5_000)
        blocker.join(5_000)
        failureRef.get()?.let { throw AssertionError("executor race failed", it) }
        val result = requireNotNull(resultRef.get()) as AndroidPlatformNativeServiceCommandResult.Replayed

        assertEquals(AndroidHostCommandEffectState.Succeeded, result.authority.effect().state)
        assertFalse(result.rewokeReadySuccessor)
        assertEquals(1, competingNative.requests.size)
        assertTrue(executorNative.requests.isEmpty())
    }

    @Test
    fun `Service executor preserves typed retryable rejection`() {
        val scenario = claimedStart("f")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, scenario.artifacts, events)
        val repository = AndroidPlatformStateRepository(store)
        val native = RecordingNative(
            events,
            AndroidPlatformNativeEffectOutcome.RetryableRejectedBeforeDispatch(
                "native:service-busy",
                "service busy",
            ),
        )
        val executor = AndroidPlatformNativeServiceCommandExecutor(
            AndroidPlatformNativeServiceAdmission(repository) { NOW + 10 },
            AndroidPlatformNativeOutboxWorker(
                repository,
                native,
                RecordingScheduler(events),
                RecordingRetryScheduler(events),
                AndroidPlatformNativeTimeSource { NOW + 10 },
            ),
        )

        val result = executor.execute(
            AndroidPlatformNativeServiceDispatchTicketPolicy.issue(scenario.claim),
        ) as AndroidPlatformNativeServiceCommandResult.RetryableRejected

        assertEquals("service busy", result.detail)
        assertEquals(AndroidHostCommandEffectState.Ready, result.authority.effect().state)
        assertEquals(1, native.requests.size)
    }

    @Test
    fun `Start reads exact content invokes native once and commits complete Authority`() {
        val scenario = claimedStart()
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, scenario.artifacts, events)
        val native = RecordingNative(events)
        val scheduler = RecordingScheduler(events)
        val worker = worker(store, native, scheduler)

        val result = worker.execute(scenario.claim)
            as AndroidPlatformNativeOutboxWorkerResult.Committed
        val request = native.requests.single() as AndroidPlatformNativeEffectRequest.Start

        assertEquals(AndroidHostCommandEffectKind.StartNativeTunnel, result.kind)
        assertEquals(scenario.claim.desiredSession, request.desiredSession)
        assertEquals(scenario.claim.desiredArtifact, request.desiredArtifact.descriptor)
        assertEquals(PROFILE_ID, request.profileID)
        assertEquals(CLASH_PORT, request.clashPort)
        assertArrayEquals(START_CONFIG.toByteArray(), request.desiredArtifact.bytes())
        assertEquals(AndroidHostCommandState.Committed, result.authority.command().state)
        assertEquals(AndroidHostCommandEffectState.Succeeded, result.authority.effect().state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stable, result.authority.host.artifactLifecycle.phase)
        assertEquals(AndroidRuntimeApplyState.Applied, result.authority.tunnelSession?.runtimeApply?.state)
        assertEquals(1, store.commitCount)
        assertTrue(scheduler.tickets.isEmpty())
        assertEveryExternalBoundaryWasPreflighted(events)

        // The native value owns its bytes; callers cannot mutate the retained payload.
        val leaked = request.desiredArtifact.bytes()
        leaked[0] = '!'.code.toByte()
        assertArrayEquals(START_CONFIG.toByteArray(), request.desiredArtifact.bytes())
    }

    @Test
    fun `notification Stop arm provenance requires the exact two-effect Start from Stopped`() {
        val scenario = claimedStoppedStart("a")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, scenario.artifacts, events)
        val fence = receiptFence(
            claim = scenario.claim,
            phase = AndroidPlatformNativeRuntimeReceiptPhase.Succeeded,
            witness = "receipt:notification-stop-arm-start",
        )
        val native = RecordingNative(
            events,
            AndroidPlatformNativeEffectOutcome.Succeeded(
                externalWitnessID = fence.externalWitnessID,
                commitFence = fence,
            ),
        )

        val result = worker(store, native, RecordingScheduler(events)).execute(scenario.claim)
            as AndroidPlatformNativeOutboxWorkerResult.Committed
        val successor = requireNotNull(scenario.claim.desiredSession)
        val session = requireNotNull(result.authority.tunnelSession)
        val provenance = NotificationStopProcessDeathArmStartProvenancePolicy.requireExact(
            authority = result.authority,
            session = session,
            predecessor = STOPPED_BOOTSTRAP_CURSOR,
            successor = successor,
            logicalID = scenario.claim.commandRef.logicalID,
        )

        assertEquals(AndroidHostCommandOperation.StartTunnel, provenance.command.ref.operation)
        assertEquals(
            AndroidHostCommandEffectKind.PrepareStartArtifact,
            provenance.preparationEffect.kind,
        )
        assertEquals(1L, provenance.preparationEffect.ordinal)
        assertEquals(AndroidHostCommandEffectKind.StartNativeTunnel, provenance.effect.kind)
        assertEquals(2L, provenance.effect.ordinal)
        assertEquals(successor, provenance.stableOwner.sessionCursor)
        assertThrows(IllegalArgumentException::class.java) {
            NotificationStopProcessDeathArmStartProvenancePolicy.requireExact(
                authority = result.authority,
                session = session,
                predecessor = STOPPED_BOOTSTRAP_CURSOR.copy(
                    updatedUnixMs = successor.updatedUnixMs,
                ),
                successor = successor,
                logicalID = scenario.claim.commandRef.logicalID,
            )
        }
    }

    @Test
    fun `internal Restore claim reads artifact invokes native Start and commits receipt-fenced success`() {
        val scenario = claimedRestore()
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, scenario.artifacts, events)
        val fence = receiptFence(
            claim = scenario.claim,
            phase = AndroidPlatformNativeRuntimeReceiptPhase.Succeeded,
            witness = "receipt:restore-start-succeeded",
        )
        val native = RecordingNative(
            events,
            AndroidPlatformNativeEffectOutcome.Succeeded(
                externalWitnessID = fence.externalWitnessID,
                commitFence = fence,
            ),
        )

        val result = worker(store, native, RecordingScheduler(events)).execute(scenario.claim)
            as AndroidPlatformNativeOutboxWorkerResult.Committed
        val request = native.requests.single() as AndroidPlatformNativeEffectRequest.Start

        assertEquals(AndroidHostCommandOperation.RestoreNativeRuntime, scenario.claim.commandRef.operation)
        assertEquals(scenario.claim, request.claim)
        assertEquals(scenario.claim.desiredSession, request.desiredSession)
        assertEquals(APPLIED_DESCRIPTOR, request.desiredArtifact.descriptor)
        assertArrayEquals(APPLIED_CONFIG.toByteArray(), request.desiredArtifact.bytes())
        assertEquals(PROFILE_ID, request.profileID)
        assertEquals(CLASH_PORT, request.clashPort)
        assertEquals(1, store.readCount)
        assertEquals(fence, requireNotNull(store.lastCandidate).nativeRuntimeFence)
        assertEquals(
            fence.fingerprint(),
            result.authority.effect().lastProof?.nativeRuntimeFenceFingerprint,
        )
        assertEquals(AndroidHostCommandEffectState.Succeeded, result.authority.effect().state)
        assertEquals(AndroidHostCommandState.Committed, result.authority.command().state)
        assertEquals(
            AndroidTunnelArtifactLifecyclePhase.Stable,
            result.authority.host.artifactLifecycle.phase,
        )
        assertEquals(
            scenario.claim.desiredSession,
            result.authority.host.artifactLifecycle.applied?.sessionCursor,
        )
        assertEquals(AndroidRuntimeApplyState.Applied, result.authority.tunnelSession?.runtimeApply?.state)
        assertEquals(1, store.commitCount)
        assertEveryExternalBoundaryWasPreflighted(events)
    }

    @Test
    fun `internal Restore terminal receipt failure commits Stopped Rejected without an owner`() {
        val scenario = claimedRestore()
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, scenario.artifacts, events)
        val fence = receiptFence(
            claim = scenario.claim,
            phase = AndroidPlatformNativeRuntimeReceiptPhase.Failed,
            witness = "receipt:restore-start-failed",
        )
        val native = RecordingNative(
            events,
            AndroidPlatformNativeEffectOutcome.FailedTerminal(
                externalWitnessID = fence.externalWitnessID,
                detail = "native rejected the detached runtime rebuild",
                nativeOwnerObservation =
                    AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied,
                commitFence = fence,
            ),
        )

        val result = worker(store, native, RecordingScheduler(events)).execute(scenario.claim)
            as AndroidPlatformNativeOutboxWorkerResult.Committed
        val request = native.requests.single() as AndroidPlatformNativeEffectRequest.Start

        assertEquals(scenario.claim, request.claim)
        assertEquals(1, store.readCount)
        assertEquals(fence, requireNotNull(store.lastCandidate).nativeRuntimeFence)
        assertEquals(
            fence.fingerprint(),
            result.authority.effect().lastProof?.nativeRuntimeFenceFingerprint,
        )
        assertEquals(AndroidHostCommandEffectState.FailedTerminal, result.authority.effect().state)
        assertEquals(AndroidHostCommandState.RejectedTerminal, result.authority.command().state)
        assertEquals(AndroidTunnelSessionPhase.Stopped, result.authority.tunnelSession?.phase)
        assertEquals(
            AndroidTunnelArtifactLifecyclePhase.Stopped,
            result.authority.host.artifactLifecycle.phase,
        )
        assertEquals(AndroidRuntimeApplyState.Failed, result.authority.tunnelSession?.runtimeApply?.state)
        assertTrue(result.authority.host.artifactLifecycle.cleanupOwners.isEmpty())
        assertEquals(null, result.authority.host.lifecycleOwnership.executionOwner)
        assertEquals(null, result.authority.host.artifactLifecycle.applied)
        assertEquals(1, store.commitCount)
        assertEveryExternalBoundaryWasPreflighted(events)
    }

    @Test
    fun `Core snapshot cold Start validates Ready Claimed and Unknown as owner absent`() {
        val ready = readySnapshotColdStart("a")
        assertEquals(AndroidHostCommandEffectState.Ready, ready.authority.effect().state)
        assertEquals(
            AndroidTunnelArtifactLifecyclePhase.Recovering,
            ready.authority.host.artifactLifecycle.phase,
        )
        val claimed = claim(
            ready.authority,
            ready.effectID,
            "snapshot-state-owner",
            NOW + 4,
        )
        assertEquals(AndroidHostCommandEffectState.Claimed, claimed.authority.effect().state)
        assertEquals(
            AndroidTunnelArtifactLifecyclePhase.Applying,
            claimed.authority.host.artifactLifecycle.phase,
        )
        val unknownProof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                claimed.claim,
                AndroidHostCommandEffectProofOutcome.Unknown,
            ),
            claim = claimed.claim,
            outcome = AndroidHostCommandEffectProofOutcome.Unknown,
            observedUnixMs = claimed.claim.leaseUntilUnixMs,
            externalWitnessID = "native:snapshot-start-unknown",
            detail = "snapshot cold Start outcome is uncertain",
        )

        val unknown = AndroidPlatformStateAuthorityTransitionPolicy.expireNativeStartToUnknown(
            current = claimed.authority,
            unknownProof = unknownProof,
            desired = ready.desired,
            nowUnixMs = claimed.claim.leaseUntilUnixMs,
        ) as AndroidPlatformStateAuthorityTransition.Commit

        assertEquals(
            AndroidHostCommandEffectState.Unknown,
            unknown.transaction.authority.effect().state,
        )
        assertEquals(
            AndroidTunnelArtifactLifecyclePhase.Unknown,
            unknown.transaction.authority.host.artifactLifecycle.phase,
        )
    }

    @Test
    fun `Core snapshot cold Start reaches native and commits its exact replacement owner`() {
        val scenario = claimedSnapshotColdStart("b")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, scenario.artifacts, events)
        val native = RecordingNative(events)

        val result = worker(store, native, RecordingScheduler(events)).execute(scenario.claim)
            as AndroidPlatformNativeOutboxWorkerResult.Committed

        assertEquals(
            AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot,
            scenario.claim.commandRef.operation,
        )
        assertEquals(
            scenario.authority.host.artifactLifecycle.transitionBaseCursor,
            scenario.authority.command().targetSession,
        )
        assertEquals(1, native.requests.size)
        assertEquals(AndroidHostCommandState.Committed, result.authority.command().state)
        assertEquals(AndroidHostCommandEffectState.Succeeded, result.authority.effect().state)
        assertEquals(
            scenario.claim.desiredSession,
            result.authority.host.artifactLifecycle.applied?.sessionCursor,
        )
        assertEquals(
            AndroidTunnelArtifactLifecyclePhase.Stable,
            result.authority.host.artifactLifecycle.phase,
        )
    }

    @Test
    fun `Core snapshot cold Start terminal not-applied proof rejects and stops owner-free`() {
        val scenario = claimedSnapshotColdStart("c")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, scenario.artifacts, events)
        val native = RecordingNative(
            events,
            AndroidPlatformNativeEffectOutcome.FailedTerminal(
                externalWitnessID = "native:snapshot-start-not-applied",
                detail = "native rejected snapshot cold Start before apply",
                nativeOwnerObservation =
                    AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied,
            ),
        )

        val result = worker(store, native, RecordingScheduler(events)).execute(scenario.claim)
            as AndroidPlatformNativeOutboxWorkerResult.Committed

        assertEquals(1, native.requests.size)
        assertEquals(AndroidHostCommandState.RejectedTerminal, result.authority.command().state)
        assertEquals(AndroidHostCommandEffectState.FailedTerminal, result.authority.effect().state)
        assertEquals(AndroidTunnelSessionPhase.Stopped, result.authority.tunnelSession?.phase)
        assertEquals(
            AndroidTunnelArtifactLifecyclePhase.Stopped,
            result.authority.host.artifactLifecycle.phase,
        )
        assertTrue(result.authority.host.artifactLifecycle.cleanupOwners.isEmpty())
    }

    @Test
    fun `Reload reads both owners and atomically promotes the desired artifact`() {
        val scenario = claimedReload()
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, scenario.artifacts, events)
        val native = RecordingNative(events)
        val worker = worker(store, native, RecordingScheduler(events))

        val result = worker.execute(scenario.claim)
            as AndroidPlatformNativeOutboxWorkerResult.Committed
        val request = native.requests.single() as AndroidPlatformNativeEffectRequest.Reload

        assertEquals(APPLIED_CURSOR, request.appliedSession)
        assertEquals(DESIRED_CURSOR, request.desiredSession)
        assertEquals(PROFILE_ID, request.profileID)
        assertEquals(CLASH_PORT, request.clashPort)
        assertArrayEquals(APPLIED_CONFIG.toByteArray(), request.appliedArtifact.bytes())
        assertArrayEquals(DESIRED_CONFIG.toByteArray(), request.desiredArtifact.bytes())
        assertEquals(AndroidHostCommandState.Committed, result.authority.command().state)
        assertEquals(DESIRED_DESCRIPTOR, result.authority.host.artifactLifecycle.applied?.artifact)
        assertEquals(AndroidRuntimeApplyState.Applied, result.authority.tunnelSession?.runtimeApply?.state)
        assertEquals(1, store.commitCount)
        assertEveryExternalBoundaryWasPreflighted(events)
    }

    @Test
    fun `Stop releases only its exact owner and closes the durable stopped fence`() {
        val scenario = claimedStop()
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, scenario.artifacts, events)
        val native = RecordingNative(events)
        val worker = worker(store, native, RecordingScheduler(events))

        val result = worker.execute(scenario.claim)
            as AndroidPlatformNativeOutboxWorkerResult.Committed
        val request = native.requests.single() as AndroidPlatformNativeEffectRequest.Stop

        assertEquals(AndroidTunnelArtifactOwner(APPLIED_CURSOR, APPLIED_DESCRIPTOR), request.releasedOwner)
        assertEquals(scenario.claim.desiredSession, request.stoppedSession)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, result.authority.host.artifactLifecycle.phase)
        assertTrue(result.authority.host.artifactLifecycle.cleanupOwners.isEmpty())
        assertEquals(AndroidHostCommandState.Committed, result.authority.command().state)
        assertEquals(1, store.commitCount)
        assertFalse(events.any { it.startsWith("read:") })
        assertEveryExternalBoundaryWasPreflighted(events)
    }

    @Test
    fun `successful late replay never rereads artifact or reinvokes native`() {
        val scenario = claimedStart("2")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, scenario.artifacts, events)
        val native = RecordingNative(events)
        val worker = worker(store, native, RecordingScheduler(events))

        worker.execute(scenario.claim)
        val reads = store.readCount
        val commits = store.commitCount
        val replay = worker.execute(scenario.claim)
            as AndroidPlatformNativeOutboxWorkerResult.Replayed

        assertFalse(replay.rewokeReadySuccessor)
        assertEquals(1, native.requests.size)
        assertEquals(reads, store.readCount)
        assertEquals(commits, store.commitCount)
    }

    @Test
    fun `Start not-applied failure installs stopped fence and survives SQL restart replay`() {
        val scenario = claimedStart("20")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, scenario.artifacts, events)
        val native = RecordingNative(
            events,
            AndroidPlatformNativeEffectOutcome.FailedTerminal(
                "native:start-not-applied",
                "native rejected the desired owner before apply",
                AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied,
            ),
        )
        val worker = worker(store, native, RecordingScheduler(events))

        val failed = worker.execute(scenario.claim)
            as AndroidPlatformNativeOutboxWorkerResult.Committed
        val stopped = AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(
            scenario.claim.commandRef,
            requireNotNull(scenario.claim.desiredSession),
            NOW + 10,
        )

        assertEquals(AndroidHostCommandState.RejectedTerminal, failed.authority.command().state)
        assertEquals(AndroidHostCommandEffectState.FailedTerminal, failed.authority.effect().state)
        assertEquals(
            AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied,
            failed.authority.effect().lastProof?.nativeOwnerObservation,
        )
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, failed.authority.host.artifactLifecycle.phase)
        assertEquals(stopped, failed.authority.tunnelSession?.cursor())
        assertEquals(AndroidRuntimeApplyState.Failed, failed.authority.tunnelSession?.runtimeApply?.state)
        assertEquals(false, failed.authority.tunnelSession?.runtimeApply?.recoveryRequired)
        assertTrue(failed.authority.host.artifactLifecycle.cleanupOwners.isEmpty())
        assertTrue(failed.authority.permissionRequests.isEmpty())

        store.current = AndroidPlatformStateAuthoritySqlRowCodec.decode(
            AndroidPlatformStateAuthoritySqlRowCodec.encode(store.current),
        )
        val restartedNative = RecordingNative(events)
        val replay = worker(
            store,
            restartedNative,
            RecordingScheduler(events),
            NOW + 20,
        ).execute(scenario.claim) as AndroidPlatformNativeOutboxWorkerResult.Replayed
        assertFalse(replay.rewokeReadySuccessor)
        assertTrue(restartedNative.requests.isEmpty())
        assertEquals(1, native.requests.size)
        assertEquals(1, store.commitCount)
    }

    @Test
    fun `terminal result with the wrong owner observation becomes uncertain and never commits`() {
        val scenario = claimedStart("21")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, scenario.artifacts, events)
        val native = RecordingNative(
            events,
            AndroidPlatformNativeEffectOutcome.FailedTerminal(
                "native:start-ambiguous",
                "native could not prove the desired owner was absent",
                AndroidHostCommandNativeOwnerObservation.CleanupOwnerRetained,
            ),
        )

        assertThrows(AndroidPlatformNativeOutcomeUncertainException::class.java) {
            worker(store, native, RecordingScheduler(events)).execute(scenario.claim)
        }
        assertEquals(0, store.commitCount)
        assertEquals(AndroidHostCommandEffectState.Claimed, store.current.effect().state)
        assertEquals(1, native.requests.size)
    }

    @Test
    fun `detached failed apply releases exactly its reserved Stop after SQL restart`() {
        val scenario = claimedStart("e2")
        val claim = scenario.claim
        val cursor = requireNotNull(claim.desiredSession)
        val at = claim.leaseUntilUnixMs
        val unknown = AndroidPlatformStateAuthorityTransitionPolicy.expireNativeStartToUnknown(
            scenario.authority, AndroidHostCommandEffectProof(
                AndroidPlatformHostCommandIdentityPolicy.proofID(claim, AndroidHostCommandEffectProofOutcome.Unknown),
                claim, AndroidHostCommandEffectProofOutcome.Unknown, at, externalWitnessID = "test:lost-runtime",
                detail = "runtime apply result uncertain"),
            AndroidPlatformTunnelSessionMaterialization(cursor, START_DESCRIPTOR, START_CONFIG, PROFILE_ID, CLASH_PORT), at,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        val stop = command(AndroidHostCommandOperation.StopTunnel, cursor, "e3")
        val reserved = AndroidPlatformStopAuthorityTransitionPolicy.reserveActiveStop(
            unknown.transaction.authority, stop, AndroidPlatformHostCommandIdentityPolicy.effectID(stop.ref, 1),
            AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(stop.ref, cursor, at + 1), at + 1,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        val before = AndroidPlatformStateAuthoritySqlRowCodec.decode(AndroidPlatformStateAuthoritySqlRowCodec.encode(reserved.transaction.authority))
        assertTrue(requireNotNull(before.tunnelSession).runtimeApply.recoveryRequired)
        val store = FakeStore(before, scenario.artifacts, mutableListOf())
        val repository = AndroidPlatformStateRepository(store)
        val absence = exactNoOwnerNativeRuntimeTopology().let { it.copy(fence = it.fence.copy(observedUnixMs = at + 3)) }
        val topology = AndroidPlatformNativeRuntimeTopologyObservationPort { absence }
        val idle = AndroidTunnelRuntimeSnapshot.unobserved().copy(hostRuntimeActive = false, ingressActive = false,
            controlEndpointActive = false, nativeOwnerConfirmed = false, transition = AndroidVpnTransitionPhase.Idle)
        for (live in listOf(idle.copy(hostRuntimeActive = true), idle.copy(ingressActive = true),
            idle.copy(controlEndpointActive = true), idle.copy(nativeOwnerConfirmed = true),
            idle.copy(transition = AndroidVpnTransitionPhase.StartingRuntime))) {
            assertEquals(null, AndroidDetachedFailedStopRecovery.reconcile(repository, topology, { live }))
        }
        assertEquals(null, AndroidDetachedFailedStopRecovery.settle(before, absence.fence.copy(observedUnixMs = 100)))
        val result = requireNotNull(AndroidDetachedFailedStopRecovery.reconcile(repository, topology, { idle.copy(nativeOwnerConfirmed = null) }, stop.ref))
        val next = result.authority
        assertTrue(result.committed)
        assertTrue(AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(before, next, absence.fence))
        assertFalse(AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(before, next, null))
        assertEquals(AndroidHostCommandEffectState.Cancelled, next.effect(claim.effectID).state)
        assertEquals(AndroidHostCommandState.Committed, next.host.commands.getValue(stop.ref.logicalID).state)
        assertEquals(AndroidHostCommandState.RejectedTerminal, next.host.commands.getValue(claim.commandRef.logicalID).state)
        assertTrue(AndroidPlatformStoppedRuntimeRecoveryPolicy.ownerFreeStopped(next))
        assertFalse(requireNotNull(next.tunnelSession).runtimeApply.recoveryRequired)
        assertEquals(cursor.ref.generation + 1, requireNotNull(next.tunnelSession).ref.generation)
        assertEquals(next, AndroidPlatformStateAuthoritySqlRowCodec.decode(AndroidPlatformStateAuthoritySqlRowCodec.encode(next)))
        assertEquals(null, AndroidDetachedFailedStopRecovery.reconcile(AndroidPlatformStateRepository(store), topology, { idle }))
        assertEquals(1, store.commitCount)
    }

    @Test
    fun `Reserved Stop atomically commits when Start is proved not applied`() {
        val scenario = claimedStart("22")
        val stop = command(
            AndroidHostCommandOperation.StopTunnel,
            requireNotNull(scenario.claim.desiredSession),
            "23",
        )
        val reserved = AndroidHostDurableAggregatePolicy.planStop(
            aggregate = scenario.authority.host,
            stop = AndroidHostLifecycleIntent(
                commandRef = stop.ref,
                canonicalPayload = stop.canonicalPayload,
                expectedTunnel = requireNotNull(scenario.claim.desiredSession),
            ),
            stoppedCursor = null,
            cancellationEvidence = null,
            nowUnixMs = NOW + 5,
        )
        assertEquals(AndroidHostDurableMutationKind.ReserveStop, reserved.mutation)
        val events = mutableListOf<String>()
        val store = FakeStore(
            scenario.authority.copy(host = reserved.next),
            scenario.artifacts,
            events,
        )
        val native = RecordingNative(
            events,
            AndroidPlatformNativeEffectOutcome.FailedTerminal(
                "native:start-not-applied-with-stop",
                "native rejected the desired owner before apply",
                AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied,
            ),
        )

        val result = worker(store, native, RecordingScheduler(events)).execute(scenario.claim)
            as AndroidPlatformNativeOutboxWorkerResult.Committed
        val start = result.authority.host.commands.getValue(scenario.claim.commandRef.logicalID)
        val committedStop = result.authority.host.commands.getValue(stop.ref.logicalID)

        assertEquals(AndroidHostCommandState.RejectedTerminal, start.state)
        assertEquals(AndroidHostCommandState.Committed, committedStop.state)
        assertEquals(AndroidHostCommandPhase.Settled, committedStop.phase)
        assertEquals("{}", committedStop.resultJSON)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, result.authority.host.artifactLifecycle.phase)
        assertTrue(result.authority.host.artifactLifecycle.cleanupOwners.isEmpty())
        assertEquals(null, result.authority.host.lifecycleOwnership.executionOwner)
        assertEquals(null, result.authority.host.lifecycleOwnership.reservedStop)
        assertEquals(1, native.requests.size)
    }

    @Test
    fun `successful native Start settles evidence then promotes its durable Stop waiter`() {
        val scenario = claimedStart("24")
        val stop = command(
            AndroidHostCommandOperation.StopTunnel,
            requireNotNull(scenario.claim.desiredSession),
            "25",
        )
        val reserved = AndroidHostDurableAggregatePolicy.planStop(
            aggregate = scenario.authority.host,
            stop = AndroidHostLifecycleIntent(
                commandRef = stop.ref,
                canonicalPayload = stop.canonicalPayload,
                expectedTunnel = requireNotNull(scenario.claim.desiredSession),
            ),
            stoppedCursor = null,
            cancellationEvidence = null,
            nowUnixMs = NOW + 5,
        )
        val events = mutableListOf<String>()
        val store = FakeStore(
            scenario.authority.copy(host = reserved.next),
            scenario.artifacts,
            events,
        )
        val repository = AndroidPlatformStateRepository(store)
        val scheduler = RecordingScheduler(events)
        val promotedTickets = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()
        val promoter = AndroidReservedStopPromoter(
            repository = repository,
            outboxScheduler = AndroidPlatformOutboxScheduler { ticket, wakeDrained ->
                promotedTickets += ticket
                wakeDrained()
            },
            clock = { NOW + 11 },
        )
        val native = RecordingNative(events)
        val worker = AndroidPlatformNativeOutboxWorker(
            repository = repository,
            native = native,
            scheduler = scheduler,
            retryScheduler = RecordingRetryScheduler(events),
            timeSource = AndroidPlatformNativeTimeSource { NOW + 10 },
            postCommitLifecycleScan = { promoter.promote() },
        )

        val result = worker.execute(scenario.claim)
            as AndroidPlatformNativeOutboxWorkerResult.Committed
        val converged = store.current
        val readyStop = converged.host.effectHistories.getValue(stop.ref.logicalID).single()

        assertEquals(AndroidHostCommandEffectState.Succeeded, result.authority.effect().state)
        assertEquals(
            AndroidHostCommandState.Running,
            result.authority.host.commands.getValue(scenario.claim.commandRef.logicalID).state,
        )
        assertEquals(AndroidHostCommandEffectKind.StopNativeTunnel, readyStop.kind)
        assertEquals(AndroidHostCommandEffectState.Ready, readyStop.state)
        assertEquals(AndroidTunnelSessionPhase.Stopped, converged.tunnelSession?.phase)
        assertEquals(null, converged.host.lifecycleOwnership.reservedStop)
        assertEquals(stop.ref, converged.host.lifecycleOwnership.executionOwner?.command?.ref)
        assertEquals(2, store.commitCount)
        assertEquals(listOf(readyStop.effectID), promotedTickets.map { it.effectID })
        assertEquals(1, native.requests.size)
    }

    @Test
    fun `retryable pre-dispatch rejection proof releases and rewakes the exact durable claim`() {
        val scenario = claimedStart("3")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, scenario.artifacts, events)
        val native = RecordingNative(
            events,
            AndroidPlatformNativeEffectOutcome.RetryableRejectedBeforeDispatch(
                "native:queue-saturated",
                "service busy",
            ),
        )
        val scheduler = RecordingScheduler(events)
        val retryScheduler = RecordingRetryScheduler(events)
        val worker = worker(store, native, scheduler, retryScheduler = retryScheduler)

        val result = worker.execute(scenario.claim)
            as AndroidPlatformNativeOutboxWorkerResult.RetryableRejected

        assertEquals("service busy", result.detail)
        assertEquals(AndroidHostCommandEffectState.Ready, result.authority.effect().state)
        assertEquals(AndroidHostCommandEffectProofOutcome.NotApplied, result.authority.effect().lastProof?.outcome)
        assertEquals("native:queue-saturated", result.authority.effect().lastProof?.externalWitnessID)
        assertEquals(null, result.authority.effect().lastProof?.detail)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Prepared, result.authority.host.artifactLifecycle.phase)
        assertEquals(1, store.commitCount)
        assertEquals(1, native.requests.size)
        assertTrue(scheduler.tickets.isEmpty())
        assertEquals(listOf(scenario.claim.effectID), retryScheduler.schedules.map { it.ticket.effectID })
        assertEquals(listOf(NOW + 260), retryScheduler.schedules.map { it.notBeforeUnixMs })
        assertEquals(listOf(scenario.claim.attempt), retryScheduler.schedules.map { it.rejectedAttempt })

        store.current = AndroidPlatformStateAuthoritySqlRowCodec.decode(
            AndroidPlatformStateAuthoritySqlRowCodec.encode(store.current),
        )

        val replay = worker.execute(scenario.claim)
            as AndroidPlatformNativeOutboxWorkerResult.RetryableRejected
        assertEquals("native effect was previously not dispatched", replay.detail)
        assertEquals(store.current, replay.authority)
        assertEquals(1, native.requests.size)
        assertEquals(1, store.commitCount)
        assertEquals(
            listOf(scenario.claim.effectID, scenario.claim.effectID),
            retryScheduler.schedules.map { it.ticket.effectID },
        )
    }

    @Test
    fun `Reload pre-dispatch rejection restores exact Prepared owners and can be claimed again`() {
        val scenario = claimedReload("31")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, scenario.artifacts, events)
        val scheduler = RecordingScheduler(events)
        val retryScheduler = RecordingRetryScheduler(events)
        val native = RecordingNative(
            events,
            AndroidPlatformNativeEffectOutcome.RetryableRejectedBeforeDispatch(
                "native:reload-queue-full",
                "reload queue full\nretry later",
            ),
        )

        val released = worker(
            store,
            native,
            scheduler,
            retryScheduler = retryScheduler,
        ).execute(scenario.claim)
            as AndroidPlatformNativeOutboxWorkerResult.RetryableRejected
        val lifecycle = released.authority.host.artifactLifecycle

        assertEquals("reload queue full retry later", released.detail)
        assertEquals(AndroidHostCommandEffectState.Ready, released.authority.effect().state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Prepared, lifecycle.phase)
        assertEquals(AndroidTunnelArtifactLifecycleOperation.Reload, lifecycle.operation)
        assertEquals(APPLIED_OWNER, lifecycle.applied)
        assertEquals(DESIRED_DESCRIPTOR, lifecycle.prepared?.artifact)
        assertEquals(APPLIED_CURSOR, lifecycle.prepared?.expectedCursor)
        assertEquals(null, lifecycle.desired)
        assertEquals(null, lifecycle.rollback)
        assertTrue(lifecycle.cleanupOwners.isEmpty())
        assertEquals(DESIRED_CURSOR, released.authority.tunnelSession?.cursor())
        assertEquals(AndroidRuntimeApplyState.Pending, released.authority.tunnelSession?.runtimeApply?.state)
        assertTrue(scheduler.tickets.isEmpty())
        assertEquals(1, retryScheduler.schedules.size)

        val reclaimed = claim(
            released.authority,
            scenario.claim.effectID,
            "reload-native-retry",
            NOW + 20,
        )
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Applying, reclaimed.authority.host.artifactLifecycle.phase)
        assertEquals(DESIRED_OWNER, reclaimed.authority.host.artifactLifecycle.desired)
        assertEquals(APPLIED_OWNER, reclaimed.authority.host.artifactLifecycle.applied)
        assertEquals(scenario.claim.attempt + 1, reclaimed.claim.attempt)
    }

    @Test
    fun `Stop and Cleanup pre-dispatch rejection keep every cleanup owner fenced`() {
        val scenarios = listOf(
            claimedStop("32"),
            claimedCleanup("33", listOf(DESIRED_OWNER, APPLIED_OWNER)),
        )
        scenarios.forEachIndexed { index, scenario ->
            val events = mutableListOf<String>()
            val before = scenario.authority.host.artifactLifecycle
            val store = FakeStore(scenario.authority, scenario.artifacts, events)
            val scheduler = RecordingScheduler(events)
            val retryScheduler = RecordingRetryScheduler(events)
            val native = RecordingNative(
                events,
                AndroidPlatformNativeEffectOutcome.RetryableRejectedBeforeDispatch(
                    "native:cleanup-not-accepted-$index",
                    "cleanup adapter busy",
                ),
            )

            val released = worker(
                store,
                native,
                scheduler,
                retryScheduler = retryScheduler,
            ).execute(scenario.claim)
                as AndroidPlatformNativeOutboxWorkerResult.RetryableRejected

            assertEquals(AndroidHostCommandEffectState.Ready, released.authority.effect().state)
            assertEquals(before, released.authority.host.artifactLifecycle)
            assertEquals(before.cleanupOwners, released.authority.host.artifactLifecycle.cleanupOwners)
            assertTrue(scheduler.tickets.isEmpty())
            assertEquals(
                listOf(scenario.claim.effectID),
                retryScheduler.schedules.map { it.ticket.effectID },
            )
            assertEquals(1, native.requests.size)
        }
    }

    @Test
    fun `not-applied CAS loser replays the exact winner without dispatching native twice`() {
        val scenario = claimedStart("34")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, scenario.artifacts, events).also {
            it.commitMode = CommitMode.ExactWinnerConflict
        }
        val scheduler = RecordingScheduler(events)
        val retryScheduler = RecordingRetryScheduler(events)
        val native = RecordingNative(
            events,
            AndroidPlatformNativeEffectOutcome.RetryableRejectedBeforeDispatch(
                "native:start-not-accepted-race",
                "start adapter busy",
            ),
        )

        val replay = worker(
            store,
            native,
            scheduler,
            retryScheduler = retryScheduler,
        ).execute(scenario.claim)
            as AndroidPlatformNativeOutboxWorkerResult.RetryableRejected

        assertEquals(AndroidHostCommandEffectState.Ready, replay.authority.effect().state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Prepared, replay.authority.host.artifactLifecycle.phase)
        assertEquals(1, native.requests.size)
        assertEquals(1, store.commitCount)
        assertTrue(scheduler.tickets.isEmpty())
        assertEquals(listOf(scenario.claim.effectID), retryScheduler.schedules.map { it.ticket.effectID })
    }

    @Test
    fun `not-applied release replans against an unrelated Authority winner`() {
        val scenario = claimedStart("34a")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, scenario.artifacts, events).also {
            it.commitMode = CommitMode.UnrelatedWinnerConflictOnce
        }
        val retryScheduler = RecordingRetryScheduler(events)
        val native = RecordingNative(
            events,
            AndroidPlatformNativeEffectOutcome.RetryableRejectedBeforeDispatch(
                "native:start-not-accepted-rebase",
                "start adapter busy",
            ),
        )

        val released = worker(
            store,
            native,
            RecordingScheduler(events),
            retryScheduler = retryScheduler,
        ).execute(scenario.claim) as AndroidPlatformNativeOutboxWorkerResult.RetryableRejected

        assertEquals(AndroidHostCommandEffectState.Ready, released.authority.effect().state)
        assertEquals("en-US", released.authority.preferences?.languageTag)
        assertEquals(2L, released.authority.preferences?.generation)
        assertEquals(2, store.commitCount)
        assertEquals(1, native.requests.size)
        assertEquals(1, retryScheduler.schedules.size)
        assertEquals(released.authority.host.version, retryScheduler.schedules.single().ticket.committedHostStateVersion)
    }

    @Test
    fun `invalid pre-dispatch witness fails closed and keeps the claim fenced`() {
        val scenario = claimedStart("35")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, scenario.artifacts, events)
        val native = RecordingNative(
            events,
            AndroidPlatformNativeEffectOutcome.RetryableRejectedBeforeDispatch(
                "contains spaces",
                "adapter busy",
            ),
        )

        assertThrows(AndroidPlatformNativeOutboxException::class.java) {
            worker(store, native, RecordingScheduler(events)).execute(scenario.claim)
        }
        assertEquals(AndroidHostCommandEffectState.Claimed, store.current.effect().state)
        assertEquals(0, store.commitCount)
        assertEquals(1, native.requests.size)
    }

    @Test
    fun `continuous pre-dispatch rejection emits bounded delayed retries without synchronous redispatch`() {
        val scenario = claimedStart("36")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, scenario.artifacts, events)
        val retryScheduler = RecordingRetryScheduler(events)
        val native = RecordingNative(
            events,
            AndroidPlatformNativeEffectOutcome.RetryableRejectedBeforeDispatch(
                "native:still-busy",
                "adapter remains busy",
            ),
        )

        worker(
            store,
            native,
            RecordingScheduler(events),
            NOW + 10,
            retryScheduler,
        ).execute(scenario.claim)

        assertEquals(1, native.requests.size)
        assertEquals(listOf(NOW + 260), retryScheduler.schedules.map { it.notBeforeUnixMs })

        // A delayed scheduler (or process-start scan) must explicitly reclaim before another call.
        val second = claim(store.current, scenario.claim.effectID, "native-retry-36", NOW + 20)
        store.current = second.authority
        worker(
            store,
            native,
            RecordingScheduler(events),
            NOW + 30,
            retryScheduler,
        ).execute(second.claim)

        assertEquals(2, native.requests.size)
        assertEquals(
            listOf(NOW + 260, NOW + 530),
            retryScheduler.schedules.map { it.notBeforeUnixMs },
        )
        assertEquals(listOf(1L, 2L), retryScheduler.schedules.map { it.rejectedAttempt })
    }

    @Test
    fun `retry scheduling failure leaves the proved Ready row durable`() {
        val scenario = claimedStart("37")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, scenario.artifacts, events)
        val native = RecordingNative(
            events,
            AndroidPlatformNativeEffectOutcome.RetryableRejectedBeforeDispatch(
                "native:busy-before-schedule-failure",
                "adapter busy",
            ),
        )
        val retryFailure = IllegalStateException("timer rejected")

        val failure = assertThrows(IllegalStateException::class.java) {
            worker(
                store,
                native,
                RecordingScheduler(events),
                retryScheduler = RecordingRetryScheduler(events, retryFailure),
            ).execute(scenario.claim)
        }

        assertEquals(retryFailure, failure)
        assertEquals(1, native.requests.size)
        assertEquals(1, store.commitCount)
        assertEquals(AndroidHostCommandEffectState.Ready, store.current.effect().state)
        assertEquals(AndroidHostCommandEffectProofOutcome.NotApplied, store.current.effect().lastProof?.outcome)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Prepared, store.current.host.artifactLifecycle.phase)
    }

    @Test
    fun `Stop terminal failure retains exact recovery owner while uncertain outcomes stay fenced`() {
        val terminal = claimedStop("4")
        val terminalEvents = mutableListOf<String>()
        val terminalStore = FakeStore(terminal.authority, terminal.artifacts, terminalEvents)
        val terminalNative = RecordingNative(
            terminalEvents,
            AndroidPlatformNativeEffectOutcome.FailedTerminal(
                "native:stop-rejected",
                "native rejected owner",
                AndroidHostCommandNativeOwnerObservation.CleanupOwnerRetained,
            ),
        )

        val failed = worker(terminalStore, terminalNative, RecordingScheduler(terminalEvents))
            .execute(terminal.claim) as AndroidPlatformNativeOutboxWorkerResult.Committed
        assertEquals(1, terminalStore.commitCount)
        assertEquals(AndroidHostCommandEffectState.FailedTerminal, failed.authority.effect().state)
        assertEquals(AndroidHostCommandState.Running, failed.authority.command().state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Failed, failed.authority.host.artifactLifecycle.phase)
        assertEquals(setOf(APPLIED_OWNER), failed.authority.host.artifactLifecycle.cleanupOwners)
        assertEquals(true, failed.authority.tunnelSession?.runtimeApply?.recoveryRequired)

        val uncertain = claimedStart("5")
        val uncertainEvents = mutableListOf<String>()
        val uncertainStore = FakeStore(uncertain.authority, uncertain.artifacts, uncertainEvents)
        val throwing = AndroidPlatformNativeEffectPort {
            uncertainEvents += "native"
            throw IllegalStateException("binder died")
        }
        assertThrows(AndroidPlatformNativeOutcomeUncertainException::class.java) {
            worker(uncertainStore, throwing, RecordingScheduler(uncertainEvents))
                .execute(uncertain.claim)
        }
        assertEquals(0, uncertainStore.commitCount)
        assertEquals(AndroidHostCommandEffectState.Claimed, uncertainStore.current.effect().state)
    }

    @Test
    fun `expired or artifact-raced claims fail closed before native`() {
        val expired = claimedStart("6")
        val expiredEvents = mutableListOf<String>()
        val expiredStore = FakeStore(expired.authority, expired.artifacts, expiredEvents)
        val expiredNative = RecordingNative(expiredEvents)

        assertThrows(AndroidPlatformNativeOutboxException::class.java) {
            worker(
                expiredStore,
                expiredNative,
                RecordingScheduler(expiredEvents),
                expired.claim.leaseUntilUnixMs,
            ).execute(expired.claim)
        }
        assertTrue(expiredNative.requests.isEmpty())
        assertEquals(0, expiredStore.readCount)

        val raced = claimedStart("7")
        val racedEvents = mutableListOf<String>()
        val racedStore = FakeStore(raced.authority, raced.artifacts, racedEvents)
        val racedNative = RecordingNative(racedEvents)
        val racedRepository = AndroidPlatformStateRepository(racedStore)
        racedStore.afterRead = {
            val current = racedRepository.snapshotAuthority()
            commitAuthority(
                racedRepository,
                current,
                rebindClaimLease(current),
            )
        }
        assertThrows(AndroidPlatformNativeOutboxException::class.java) {
            AndroidPlatformNativeOutboxWorker(
                racedRepository,
                racedNative,
                RecordingScheduler(racedEvents),
                RecordingRetryScheduler(racedEvents),
                AndroidPlatformNativeTimeSource { NOW + 10 },
            )
                .execute(raced.claim)
        }
        assertTrue(racedNative.requests.isEmpty())
        // The only commit is the concurrent lease rebind injected by this test; the worker itself
        // must reject before native and before attempting a settlement commit.
        assertEquals(1, racedStore.commitCount)
    }

    @Test
    fun `missing or corrupt content-addressed bytes never reach native`() {
        val missing = claimedStart("8")
        val missingEvents = mutableListOf<String>()
        val missingStore = FakeStore(missing.authority, emptyMap(), missingEvents)
        val missingNative = RecordingNative(missingEvents)
        assertThrows(AndroidPlatformNativeOutboxException::class.java) {
            worker(missingStore, missingNative, RecordingScheduler(missingEvents))
                .execute(missing.claim)
        }
        assertTrue(missingNative.requests.isEmpty())

        val corrupt = claimedStart("9")
        val corruptEvents = mutableListOf<String>()
        val corruptStore = FakeStore(
            corrupt.authority,
            corrupt.artifacts.mapValues { "wrong".toByteArray() },
            corruptEvents,
        )
        val corruptNative = RecordingNative(corruptEvents)
        assertThrows(AndroidPlatformNativeOutboxException::class.java) {
            worker(corruptStore, corruptNative, RecordingScheduler(corruptEvents))
                .execute(corrupt.claim)
        }
        assertTrue(corruptNative.requests.isEmpty())
    }

    @Test
    fun `CAS loser reconciles an exact winner and fences a different winner`() {
        val exact = claimedStart("a")
        val exactEvents = mutableListOf<String>()
        val exactStore = FakeStore(exact.authority, exact.artifacts, exactEvents).also {
            it.commitMode = CommitMode.ExactWinnerConflict
        }
        val exactNative = RecordingNative(exactEvents)
        val replay = worker(exactStore, exactNative, RecordingScheduler(exactEvents))
            .execute(exact.claim)
        assertTrue(replay is AndroidPlatformNativeOutboxWorkerResult.Replayed)
        assertEquals(1, exactNative.requests.size)

        val different = claimedStart("b")
        val differentEvents = mutableListOf<String>()
        val differentStore = FakeStore(different.authority, different.artifacts, differentEvents).also {
            it.commitMode = CommitMode.StaleConflict
        }
        val differentNative = RecordingNative(differentEvents)
        assertThrows(AndroidPlatformNativeOutcomeUncertainException::class.java) {
            worker(differentStore, differentNative, RecordingScheduler(differentEvents))
                .execute(different.claim)
        }
        assertEquals(1, differentNative.requests.size)
        assertEquals(AndroidHostCommandEffectState.Claimed, differentStore.current.effect().state)
    }

    @Test
    fun `terminal settlement actor replans against an unrelated post-native winner`() {
        val scenario = claimedStart("c1")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, scenario.artifacts, events)
        val repository = AndroidPlatformStateRepository(store)
        val completionClockEntered = CountDownLatch(1)
        val releaseCompletionClock = CountDownLatch(1)
        val clockCalls = AtomicInteger()
        val native = RecordingNative(events)
        val worker = AndroidPlatformNativeOutboxWorker(
            repository = repository,
            native = native,
            scheduler = RecordingScheduler(events),
            retryScheduler = RecordingRetryScheduler(events),
            timeSource = AndroidPlatformNativeTimeSource {
                if (clockCalls.incrementAndGet() == 5) {
                    completionClockEntered.countDown()
                    check(releaseCompletionClock.await(5, TimeUnit.SECONDS)) {
                        "timed out waiting to release native completion clock"
                    }
                }
                NOW + 10
            },
        )
        val resultRef = AtomicReference<AndroidPlatformNativeOutboxWorkerResult?>()
        val failureRef = AtomicReference<Throwable?>()
        val executing = Thread {
            try {
                resultRef.set(worker.execute(scenario.claim))
            } catch (failure: Throwable) {
                failureRef.set(failure)
            }
        }

        executing.start()
        assertTrue(completionClockEntered.await(5, TimeUnit.SECONDS))
        val current = repository.snapshotAuthority()
        val winnerVersion = AndroidHostStateVersion(
            current.host.version.lineage,
            current.host.version.generation + 1,
        )
        val winnerPreferences = AndroidPlatformPreferences("en-US", true, 2)
        repository.commit(
            AndroidPlatformStateAuthorityCommit(
                expectedHostStateVersion = current.host.version,
                expectedArtifactFence =
                    AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle),
                authority = current.copy(
                    host = current.host.copy(version = winnerVersion),
                    preferences = winnerPreferences,
                ),
            ),
        )
        releaseCompletionClock.countDown()
        executing.join(5_000)

        failureRef.get()?.let { throw AssertionError("native settlement race failed", it) }
        val result = requireNotNull(resultRef.get()) as AndroidPlatformNativeOutboxWorkerResult.Committed
        assertEquals(winnerPreferences, result.authority.preferences)
        assertEquals(winnerVersion.generation + 1, result.authority.host.version.generation)
        assertEquals(AndroidHostCommandEffectState.Succeeded, result.effect.state)
        assertEquals(1, native.requests.size)
        assertEquals(2, store.commitCount)
    }

    @Test
    fun `terminal settlement rejects a relevant prepared-context winner after native`() {
        val scenario = claimedStart("c3")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, scenario.artifacts, events)
        val repository = AndroidPlatformStateRepository(store)
        val completionClockEntered = CountDownLatch(1)
        val releaseCompletionClock = CountDownLatch(1)
        val clockCalls = AtomicInteger()
        val native = RecordingNative(events)
        val worker = AndroidPlatformNativeOutboxWorker(
            repository = repository,
            native = native,
            scheduler = RecordingScheduler(events),
            retryScheduler = RecordingRetryScheduler(events),
            timeSource = AndroidPlatformNativeTimeSource {
                if (clockCalls.incrementAndGet() == 5) {
                    completionClockEntered.countDown()
                    check(releaseCompletionClock.await(5, TimeUnit.SECONDS)) {
                        "timed out waiting to release native completion clock"
                    }
                }
                NOW + 10
            },
        )
        val failureRef = AtomicReference<Throwable?>()
        val executing = Thread {
            try {
                worker.execute(scenario.claim)
            } catch (failure: Throwable) {
                failureRef.set(failure)
            }
        }

        executing.start()
        assertTrue(completionClockEntered.await(5, TimeUnit.SECONDS))
        val current = repository.snapshotAuthority()
        val winnerVersion = AndroidHostStateVersion(
            current.host.version.lineage,
            current.host.version.generation + 1,
        )
        repository.commit(
            AndroidPlatformStateAuthorityCommit(
                expectedHostStateVersion = current.host.version,
                expectedArtifactFence =
                    AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle),
                authority = current.copy(
                    host = current.host.copy(version = winnerVersion),
                    tunnelSession = requireNotNull(current.tunnelSession).copy(
                        profileID = "profile-raced-after-native",
                    ),
                ),
            ),
        )
        releaseCompletionClock.countDown()
        executing.join(5_000)

        assertTrue(failureRef.get() is AndroidPlatformNativeOutcomeUncertainException)
        assertEquals(AndroidHostCommandEffectState.Claimed, store.current.effect().state)
        assertEquals("profile-raced-after-native", store.current.tunnelSession?.profileID)
        assertEquals(1, native.requests.size)
        assertEquals(1, store.commitCount)
    }

    @Test
    fun `post-native CAS never accepts a NotApplied winner as terminal replay`() {
        val scenario = claimedStart("c2")
        val events = mutableListOf<String>()
        val notAppliedProof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                scenario.claim,
                AndroidHostCommandEffectProofOutcome.NotApplied,
            ),
            claim = scenario.claim,
            outcome = AndroidHostCommandEffectProofOutcome.NotApplied,
            observedUnixMs = NOW + 9,
            externalWitnessID = "native:competing-not-applied",
        )
        val released = AndroidPlatformNativePreDispatchReleaseAuthorityTransitionPolicy.release(
            current = scenario.authority,
            proof = notAppliedProof,
            nowUnixMs = NOW + 9,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        val store = FakeStore(scenario.authority, scenario.artifacts, events).also {
            it.commitMode = CommitMode.InjectedWinnerConflict
            it.injectedWinner = released.transaction.authority
        }
        val native = RecordingNative(events)
        val retryScheduler = RecordingRetryScheduler(events)

        assertThrows(AndroidPlatformNativeOutcomeUncertainException::class.java) {
            worker(
                store,
                native,
                RecordingScheduler(events),
                retryScheduler = retryScheduler,
            ).execute(scenario.claim)
        }

        assertEquals(AndroidHostCommandEffectState.Ready, store.current.effect().state)
        assertEquals(AndroidHostCommandEffectProofOutcome.NotApplied, store.current.effect().lastProof?.outcome)
        assertTrue(retryScheduler.schedules.isEmpty())
        assertEquals(1, native.requests.size)
    }

    @Test
    fun `Reload terminal failure durably wakes Rollback which restores the exact old owner`() {
        val reload = claimedReload("d")
        val events = mutableListOf<String>()
        val store = FakeStore(reload.authority, reload.artifacts, events)
        val scheduler = RecordingScheduler(events)
        val reloadNative = RecordingNative(
            events,
            AndroidPlatformNativeEffectOutcome.FailedTerminal(
                "native:reload-failure",
                "native Reload rejected the desired artifact",
                AndroidHostCommandNativeOwnerObservation.PreviousOwnerRetained,
            ),
        )
        val reloadWorker = worker(store, reloadNative, scheduler)

        val failed = reloadWorker.execute(reload.claim)
            as AndroidPlatformNativeOutboxWorkerResult.Committed
        val rollbackID = AndroidPlatformHostCommandIdentityPolicy.effectID(
            reload.claim.commandRef,
            reload.claim.ordinal + 1,
        )

        assertEquals(AndroidHostCommandEffectState.FailedTerminal, failed.authority.effect(reload.claim.effectID).state)
        assertEquals(AndroidHostCommandEffectKind.RollbackNativeTunnel, failed.authority.effect(rollbackID).kind)
        assertEquals(AndroidHostCommandEffectState.Ready, failed.authority.effect(rollbackID).state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Failed, failed.authority.host.artifactLifecycle.phase)
        assertEquals(listOf(rollbackID), scheduler.tickets.map { it.effectID })

        val late = reloadWorker.execute(reload.claim)
            as AndroidPlatformNativeOutboxWorkerResult.Replayed
        assertTrue(late.rewokeReadySuccessor)
        assertEquals(1, reloadNative.requests.size)

        val rollbackClaimed = claim(store.current, rollbackID, "rollback-native-d", NOW + 20)
        store.current = rollbackClaimed.authority
        val rejectedRollbackNative = RecordingNative(events)
        val rejectedRestore = worker(
            store, rejectedRollbackNative, scheduler, nowUnixMs = NOW + 30,
            artifactReissuer = AndroidPreparedNativeArtifactReissuer(AndroidCoreExecutableArtifactSnapshotPort {
                assertEquals(APPLIED_DESCRIPTOR, it.descriptor)
                // A current compiler ticket for the failed newer config cannot authorize rollback.
                matchingCoreArtifact(desiredMaterialization())
            }),
        ).execute(rollbackClaimed.claim) as AndroidPlatformNativeOutboxWorkerResult.RetryableRejected
        assertTrue(rejectedRollbackNative.requests.isEmpty())
        assertEquals(AndroidHostCommandEffectState.Ready, rejectedRestore.authority.effect(rollbackID).state)
        assertEquals(AndroidHostCommandEffectProofOutcome.NotApplied, rejectedRestore.authority.effect(rollbackID).lastProof?.outcome)

        val reissuedRollback = claim(store.current, rollbackID, "rollback-native-d-reissued", NOW + 40)
        store.current = reissuedRollback.authority
        val rollbackNative = RecordingNative(events)
        val reissuedInputs = mutableListOf<AndroidTunnelArtifactDescriptor>()
        val restored = worker(
            store,
            rollbackNative,
            scheduler,
            nowUnixMs = NOW + 50,
            artifactReissuer = AndroidPreparedNativeArtifactReissuer(AndroidCoreExecutableArtifactSnapshotPort {
                reissuedInputs += it.descriptor
                matchingCoreArtifact(it).copy(
                    sourceStateVersion = it.descriptor.sourceStateVersion.copy(generation = 50),
                    profileContentSHA256 = "sha256:" + "e".repeat(64),
                    configurationRevision = "sha256:" + "f".repeat(64),
                )
            }),
        ).execute(reissuedRollback.claim) as AndroidPlatformNativeOutboxWorkerResult.Committed
        val request = rollbackNative.requests.single() as AndroidPlatformNativeEffectRequest.Rollback

        assertEquals(DESIRED_CURSOR, request.failedSession)
        assertEquals(APPLIED_CURSOR, request.restoredSession)
        val originalSource = requireNotNull(request.appliedSourceReceipt)
        assertEquals("sha256:" + "e".repeat(64), originalSource.profileContentSHA256)
        assertEquals("sha256:" + "f".repeat(64), originalSource.configurationRevision)
        assertEquals(50L, originalSource.sourceStateVersion.generation)
        assertEquals("sha256:" + APPLIED_DESCRIPTOR.sha256, originalSource.artifactSHA256)
        assertTrue(originalSource.matches(request.profileID, APPLIED_DESCRIPTOR))
        assertArrayEquals(DESIRED_CONFIG.toByteArray(), request.failedArtifact.bytes())
        assertArrayEquals(APPLIED_CONFIG.toByteArray(), request.restoredArtifact.bytes())
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stable, restored.authority.host.artifactLifecycle.phase)
        assertEquals(APPLIED_DESCRIPTOR, restored.authority.host.artifactLifecycle.applied?.artifact)
        assertEquals(APPLIED_CURSOR, restored.authority.tunnelSession?.cursor())
        assertEquals(AndroidHostCommandState.RejectedTerminal, restored.authority.command().state)
        assertEquals(false, restored.authority.preferences?.smartRouting)
        assertEquals(listOf(APPLIED_DESCRIPTOR), reissuedInputs)
        assertEveryExternalBoundaryWasPreflighted(events)
    }

    @Test
    fun `Rollback terminal failure remains durably fenced and late replay never reexecutes`() {
        val reload = claimedReload("e")
        val events = mutableListOf<String>()
        val store = FakeStore(reload.authority, reload.artifacts, events)
        val scheduler = RecordingScheduler(events)
        worker(
            store,
            RecordingNative(
                events,
                AndroidPlatformNativeEffectOutcome.FailedTerminal(
                    "native:reload-failure",
                    "desired artifact was rejected",
                    AndroidHostCommandNativeOwnerObservation.PreviousOwnerRetained,
                ),
            ),
            scheduler,
        ).execute(reload.claim)
        val rollbackID = AndroidPlatformHostCommandIdentityPolicy.effectID(
            reload.claim.commandRef,
            reload.claim.ordinal + 1,
        )
        val rollbackClaimed = claim(store.current, rollbackID, "rollback-native-e", NOW + 20)
        store.current = rollbackClaimed.authority
        val native = RecordingNative(
            events,
            AndroidPlatformNativeEffectOutcome.FailedTerminal(
                "native:rollback-failure",
                "restoring the previous native artifact failed",
                AndroidHostCommandNativeOwnerObservation.FailedDesiredOwnerRetained,
            ),
        )
        val rollbackWorker = worker(store, native, scheduler, NOW + 30)

        val failed = rollbackWorker.execute(rollbackClaimed.claim)
            as AndroidPlatformNativeOutboxWorkerResult.Committed
        assertEquals(AndroidHostCommandEffectState.FailedTerminal, failed.authority.effect(rollbackID).state)
        assertEquals(AndroidHostCommandState.Running, failed.authority.command().state)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Failed, failed.authority.host.artifactLifecycle.phase)

        val replay = rollbackWorker.execute(rollbackClaimed.claim)
            as AndroidPlatformNativeOutboxWorkerResult.Replayed
        assertFalse(replay.rewokeReadySuccessor)
        assertEquals(1, native.requests.size)
    }

    @Test
    fun `lease crossing during native invocation fences the observed success as uncertain`() {
        val scenario = claimedStart("f")
        val events = mutableListOf<String>()
        val store = FakeStore(scenario.authority, scenario.artifacts, events)
        var now = NOW + 10
        val native = AndroidPlatformNativeEffectPort {
            events += "native"
            now = scenario.claim.leaseUntilUnixMs
            AndroidPlatformNativeEffectOutcome.Succeeded("native:late-success")
        }
        val worker = AndroidPlatformNativeOutboxWorker(
            AndroidPlatformStateRepository(store),
            native,
            RecordingScheduler(events),
            RecordingRetryScheduler(events),
            AndroidPlatformNativeTimeSource { now },
        )

        assertThrows(AndroidPlatformNativeOutcomeUncertainException::class.java) {
            worker.execute(scenario.claim)
        }
        assertEquals(0, store.commitCount)
        assertEquals(AndroidHostCommandEffectState.Claimed, store.current.effect().state)
    }

    @Test
    fun `CleanupSupersededTunnel executes exact owner and atomically closes final Stop`() {
        val cleanup = claimedCleanup("c", listOf(APPLIED_OWNER))
        val events = mutableListOf<String>()
        val store = FakeStore(cleanup.authority, emptyMap(), events)
        val native = RecordingNative(events)
        val result = worker(store, native, RecordingScheduler(events)).execute(cleanup.claim)
            as AndroidPlatformNativeOutboxWorkerResult.Committed
        val request = native.requests.single() as AndroidPlatformNativeEffectRequest.Cleanup

        assertEquals(APPLIED_OWNER, request.releasedOwner)
        assertEquals(CLEANUP_STOPPED_CURSOR, request.stoppedSession)
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, result.authority.host.artifactLifecycle.phase)
        assertEquals(AndroidHostCommandState.Committed, result.authority.command().state)
        assertTrue(result.authority.host.artifactLifecycle.cleanupOwners.isEmpty())
        assertEquals(1, store.commitCount)
        assertFalse(events.any { it.startsWith("read:") })
    }

    @Test
    fun `Cleanup successor survives SQL restart and a new worker closes the remaining owner`() {
        val cleanup = claimedCleanup("5", listOf(DESIRED_OWNER, APPLIED_OWNER))
        val events = mutableListOf<String>()
        val store = FakeStore(cleanup.authority, emptyMap(), events)
        val scheduler = RecordingScheduler(events)
        val first = worker(store, RecordingNative(events), scheduler).execute(cleanup.claim)
            as AndroidPlatformNativeOutboxWorkerResult.Committed
        val successorID = AndroidPlatformHostCommandIdentityPolicy.effectID(
            cleanup.claim.commandRef,
            cleanup.claim.ordinal + 1,
        )

        assertEquals(setOf(DESIRED_OWNER), first.authority.host.artifactLifecycle.cleanupOwners)
        assertEquals(listOf(successorID), scheduler.tickets.map { it.effectID })
        store.current = AndroidPlatformStateAuthoritySqlRowCodec.decode(
            AndroidPlatformStateAuthoritySqlRowCodec.encode(store.current),
        )
        val second = claim(store.current, successorID, "cleanup-restarted", NOW + 20)
        store.current = second.authority

        val stopped = worker(
            store,
            RecordingNative(events),
            scheduler,
            NOW + 30,
        ).execute(second.claim) as AndroidPlatformNativeOutboxWorkerResult.Committed
        assertEquals(AndroidTunnelArtifactLifecyclePhase.Stopped, stopped.authority.host.artifactLifecycle.phase)
        assertTrue(stopped.authority.host.artifactLifecycle.cleanupOwners.isEmpty())
        assertEquals(AndroidHostCommandState.Committed, stopped.authority.command().state)
        assertEveryExternalBoundaryWasPreflighted(events)
    }

    @Test
    fun `Cleanup terminal failure and concurrent CAS loss retain recovery owner without reexecution`() {
        val terminal = claimedCleanup("3", listOf(APPLIED_OWNER))
        val terminalEvents = mutableListOf<String>()
        val terminalStore = FakeStore(terminal.authority, emptyMap(), terminalEvents)
        val terminalNative = RecordingNative(
            terminalEvents,
            AndroidPlatformNativeEffectOutcome.FailedTerminal(
                "native:cleanup-failure",
                "native cleanup rejected exact owner",
                AndroidHostCommandNativeOwnerObservation.CleanupOwnerRetained,
            ),
        )
        val terminalWorker = worker(
            terminalStore,
            terminalNative,
            RecordingScheduler(terminalEvents),
        )
        val failed = terminalWorker.execute(terminal.claim)
            as AndroidPlatformNativeOutboxWorkerResult.Committed

        assertEquals(setOf(APPLIED_OWNER), failed.authority.host.artifactLifecycle.cleanupOwners)
        assertEquals(AndroidHostCommandEffectState.FailedTerminal, failed.authority.effect().state)
        assertEquals(AndroidHostCommandState.Running, failed.authority.command().state)
        val absence = exactNoOwnerNativeRuntimeTopology().fence.copy(observedUnixMs = NOW + 100)
        val secondStop = command(AndroidHostCommandOperation.StopTunnel, CLEANUP_STOPPED_CURSOR, "e7")
        val recorded = requireNotNull(AndroidDetachedFailedStopRecovery.admitFailedCleanupStop(
            failed.authority, secondStop, absence, NOW + 101)).transaction.authority
        assertTrue(AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(failed.authority, recorded, absence))
        assertFalse(AndroidPlatformStateAuthorityTopologyFenceReverseGate.accepts(failed.authority, recorded, null))
        assertTrue(AndroidPlatformStoppedRuntimeRecoveryPolicy.ownerFreeStopped(recorded))
        assertFalse(requireNotNull(recorded.tunnelSession).runtimeApply.recoveryRequired)
        assertEquals(AndroidHostCommandState.Committed, recorded.host.commands.getValue(secondStop.ref.logicalID).state)
        assertEquals(failed.authority.effect(), recorded.effect(terminal.claim.effectID))
        terminalWorker.execute(terminal.claim) as AndroidPlatformNativeOutboxWorkerResult.Replayed
        assertEquals(1, terminalNative.requests.size)

        val raced = claimedCleanup("4", listOf(APPLIED_OWNER))
        val racedEvents = mutableListOf<String>()
        val racedStore = FakeStore(raced.authority, emptyMap(), racedEvents).also {
            it.commitMode = CommitMode.StaleConflict
        }
        val racedNative = RecordingNative(racedEvents)
        assertThrows(AndroidPlatformNativeOutcomeUncertainException::class.java) {
            worker(racedStore, racedNative, RecordingScheduler(racedEvents)).execute(raced.claim)
        }
        assertEquals(1, racedNative.requests.size)
        assertEquals(setOf(APPLIED_OWNER), racedStore.current.host.artifactLifecycle.cleanupOwners)
        assertEquals(AndroidHostCommandEffectState.Claimed, racedStore.current.effect().state)
    }

    private fun worker(
        store: FakeStore,
        native: AndroidPlatformNativeEffectPort,
        scheduler: RecordingScheduler,
        nowUnixMs: Long = NOW + 10,
        retryScheduler: AndroidPlatformNativeRetryScheduler = RecordingRetryScheduler(mutableListOf()),
        artifactReissuer: AndroidPlatformNativeArtifactReissuer? = null,
    ) = AndroidPlatformNativeOutboxWorker(
        AndroidPlatformStateRepository(store),
        native,
        scheduler,
        retryScheduler,
        AndroidPlatformNativeTimeSource { nowUnixMs },
        artifactReissuer = artifactReissuer,
    )

    private fun claimedStart(nonce: String = "1", expectedPolicy: String? = null): Scenario {
        val initial = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
            AndroidPlatformStateEnvelope(
                hostStateVersion = version(1),
                tunnelSession = null,
                preferences = AndroidPlatformPreferences("zh-CN", false, 1),
                permissionRequests = emptyList(),
                hostCommands = emptyMap(),
                dedupeFloorUnixMs = 0,
            ),
        )
        val payload = expectedPolicy?.let { "{\"expected_routing_policy_sha256\":\"$it\"}" } ?: "{}"
        val command = command(AndroidHostCommandOperation.StartTunnel, null, nonce, payload)
        val prepareID = AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 1)
        val reserved = (
            AndroidPlatformStateAuthorityTransitionPolicy.reserveStart(
                initial,
                command,
                prepareID,
                NOW,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            ).transaction.authority
        val preparation = claim(reserved, prepareID, "prepare-$nonce", NOW + 1)
        val desiredCursor = AndroidPlatformHostCommandIdentityPolicy.startDesiredCursor(
            command.ref,
            null,
            preparation.authority.effect(prepareID).updatedUnixMs,
        )
        val desired = AndroidPlatformTunnelSessionMaterialization(
            desiredCursor,
            START_DESCRIPTOR,
            START_CONFIG,
            PROFILE_ID,
            CLASH_PORT,
        )
        val proof = successProof(
            preparation.claim,
            desiredArtifact = START_DESCRIPTOR,
            observedUnixMs = NOW + 2,
        )
        val nativeID = AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 2)
        val dispatched = (
            AndroidPlatformStateAuthorityTransitionPolicy.continuePreparedStart(
                preparation.authority,
                proof,
                desired,
                AndroidPlatformStartPermissionRoute.AlreadyGranted(nativeID),
                NOW + 3,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            ).transaction.authority
        val nativeClaim = claim(dispatched, nativeID, "native-$nonce", NOW + 4)
        return Scenario(
            nativeClaim.authority,
            nativeClaim.claim,
            mapOf(START_DESCRIPTOR.content to START_CONFIG.toByteArray()),
        )
    }

    private fun claimedStoppedStart(nonce: String): Scenario {
        val initial = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
            AndroidPlatformStateEnvelope(
                hostStateVersion = version(1),
                tunnelSession = AndroidTunnelSession(
                    phase = AndroidTunnelSessionPhase.Stopped,
                    ref = STOPPED_BOOTSTRAP_CURSOR.ref,
                    revision = STOPPED_BOOTSTRAP_CURSOR.revision,
                    config = null,
                    configHash = null,
                    profileID = null,
                    smartRouting = null,
                    clashPort = null,
                    updatedAt = STOPPED_BOOTSTRAP_CURSOR.updatedUnixMs,
                ),
                preferences = AndroidPlatformPreferences("zh-CN", false, 1),
                permissionRequests = emptyList(),
                hostCommands = emptyMap(),
                dedupeFloorUnixMs = 0,
            ),
        )
        val command = command(
            AndroidHostCommandOperation.StartTunnel,
            STOPPED_BOOTSTRAP_CURSOR,
            nonce,
        )
        val prepareID = AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 1)
        val reserved = (
            AndroidPlatformStateAuthorityTransitionPolicy.reserveStart(
                initial,
                command,
                prepareID,
                NOW,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            ).transaction.authority
        val preparation = claim(reserved, prepareID, "prepare-$nonce", NOW + 1)
        val desiredCursor = AndroidPlatformHostCommandIdentityPolicy.startDesiredCursor(
            command.ref,
            STOPPED_BOOTSTRAP_CURSOR,
            preparation.authority.effect(prepareID).updatedUnixMs,
        )
        val desired = AndroidPlatformTunnelSessionMaterialization(
            desiredCursor,
            START_DESCRIPTOR,
            START_CONFIG,
            PROFILE_ID,
            CLASH_PORT,
        )
        val preparationProof = successProof(
            preparation.claim,
            desiredArtifact = START_DESCRIPTOR,
            observedUnixMs = NOW + 2,
        )
        val nativeID = AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 2)
        val dispatched = (
            AndroidPlatformStateAuthorityTransitionPolicy.continuePreparedStart(
                preparation.authority,
                preparationProof,
                desired,
                AndroidPlatformStartPermissionRoute.AlreadyGranted(nativeID),
                NOW + 3,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            ).transaction.authority
        val nativeClaim = claim(
            dispatched,
            nativeID,
            RESTORE_PROCESS_EPOCH.leaseOwner(),
            NOW + 4,
        )
        return Scenario(
            nativeClaim.authority,
            nativeClaim.claim,
            mapOf(START_DESCRIPTOR.content to START_CONFIG.toByteArray()),
        )
    }

    private fun claimedRestore(): Scenario {
        val current = activeAuthority()
        val detachedFence = AndroidPlatformNativeRuntimeDetachedFence(
            processEpoch = RESTORE_PROCESS_EPOCH,
            processStartedUnixMs = NOW - 1_000,
            resourceRevision = 2,
            updatedUnixMs = NOW,
            externalWitnessID = "runtime:restore-detached",
        )
        val identity = AndroidPlatformIdleNativeRuntimeRecoveryIdentityPolicy.create(
            detachedFence,
            APPLIED_CURSOR,
            current.dedupeFloorUnixMs,
        )
        val desiredCursor = AndroidPlatformHostCommandIdentityPolicy.runtimeRecoveryDesiredCursor(
            identity.ref,
            APPLIED_CURSOR,
            NOW,
        )
        val command = AndroidHostCommandRecord(
            ref = identity.ref,
            canonicalPayload = identity.canonicalPayload,
            phase = AndroidHostCommandPhase.Dispatched,
            state = AndroidHostCommandState.Running,
            createdUnixMs = identity.ref.createdUnixMs,
            updatedUnixMs = identity.ref.createdUnixMs,
            terminalUnixMs = null,
            targetSession = APPLIED_CURSOR,
        )
        val effectID = AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 1)
        val reserved = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            aggregate = current.host,
            command = command,
            firstEffect = AndroidHostDurableEffectSpec(
                effectID = effectID,
                kind = AndroidHostCommandEffectKind.StartNativeTunnel,
                targetSession = APPLIED_CURSOR,
                desiredSession = desiredCursor,
                desiredArtifact = APPLIED_DESCRIPTOR,
            ),
            nowUnixMs = NOW,
        ).next
        val desired = AndroidPlatformTunnelSessionMaterialization(
            desiredCursor,
            APPLIED_DESCRIPTOR,
            APPLIED_CONFIG,
            PROFILE_ID,
            CLASH_PORT,
        )
        val projection = AndroidPlatformTunnelSessionTransitionPolicy.runtimeRecoveryDesired(
            current = AndroidPlatformTunnelSessionProjection(
                current.host.version,
                current.tunnelSession,
                current.corruptTunnelSnapshot,
            ),
            committedHostStateVersion = reserved.version,
            applied = appliedMaterialization(),
            desired = desired,
        )
        val durable = AndroidPlatformStateAuthority(
            host = reserved,
            tunnelSession = projection.tunnelSession,
            corruptTunnelSnapshot = projection.corruptTunnelSnapshot,
            preferences = current.preferences,
            permissionRequests = current.permissionRequests,
            dedupeFloorUnixMs = current.dedupeFloorUnixMs,
        )
        // Validate that this worker fixture is the exact output shape accepted by the detached
        // reverse fence before removing that synthesis-only fence for the later worker commit.
        AndroidPlatformStateAuthorityCommit(
            expectedHostStateVersion = current.host.version,
            expectedArtifactFence =
                AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle),
            authority = durable,
            nativeRuntimeDetachedFence = detachedFence,
        )
        val nativeClaim = claim(
            durable,
            effectID,
            RESTORE_PROCESS_EPOCH.leaseOwner(),
            NOW + 4,
        )
        return Scenario(
            nativeClaim.authority,
            nativeClaim.claim,
            mapOf(APPLIED_DESCRIPTOR.content to APPLIED_CONFIG.toByteArray()),
        )
    }

    private fun readySnapshotColdStart(nonce: String): ReadySnapshotScenario {
        val current = activeAuthority()
        val command = command(
            AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot,
            APPLIED_CURSOR,
            nonce,
        )
        val prepareID = AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 1)
        val reservedHost = AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            aggregate = current.host,
            command = command,
            firstEffect = AndroidHostDurableEffectSpec(
                effectID = prepareID,
                kind = AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact,
                targetSession = APPLIED_CURSOR,
                appliedArtifact = APPLIED_DESCRIPTOR,
            ),
            nowUnixMs = NOW,
        ).next
        val preparation = claim(current.copy(host = reservedHost), prepareID, "snapshot-prepare", NOW + 1)
        val desiredCursor = AndroidPlatformHostCommandIdentityPolicy.coreSnapshotRecoveryDesiredCursor(
            command = command.ref,
            current = APPLIED_CURSOR,
            nowUnixMs = NOW + 2,
        )
        val desired = AndroidPlatformTunnelSessionMaterialization(
            cursor = desiredCursor,
            descriptor = SNAPSHOT_DESCRIPTOR,
            config = DESIRED_CONFIG,
            profileID = PROFILE_ID,
            clashPort = CLASH_PORT,
        )
        val preparationProof = successProof(
            claim = preparation.claim,
            desiredArtifact = SNAPSHOT_DESCRIPTOR,
            observedUnixMs = NOW + 2,
        )
        val nativeID = AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 2)
        val candidate = AndroidHostDurableAggregatePolicy
            .settleSnapshotPreparationAndEnqueueRecoveryStart(
                aggregate = preparation.authority.host,
                effectID = prepareID,
                proof = preparationProof,
                nextSpec = AndroidHostDurableEffectSpec(
                    effectID = nativeID,
                    kind = AndroidHostCommandEffectKind.StartNativeTunnel,
                    desiredSession = desiredCursor,
                    desiredArtifact = SNAPSHOT_DESCRIPTOR,
                ),
                nowUnixMs = NOW + 3,
            )
        val projection = AndroidPlatformTunnelSessionTransitionPolicy.coreSnapshotRecoveryDesired(
            current = AndroidPlatformTunnelSessionProjection(
                hostStateVersion = preparation.authority.host.version,
                tunnelSession = preparation.authority.tunnelSession,
                corruptTunnelSnapshot = preparation.authority.corruptTunnelSnapshot,
            ),
            committedHostStateVersion = candidate.next.version,
            applied = appliedMaterialization(),
            desired = desired,
        )
        val authority = AndroidPlatformStateAuthority(
            host = candidate.next,
            tunnelSession = projection.tunnelSession,
            corruptTunnelSnapshot = projection.corruptTunnelSnapshot,
            preferences = preparation.authority.preferences,
            permissionRequests = preparation.authority.permissionRequests,
            dedupeFloorUnixMs = preparation.authority.dedupeFloorUnixMs,
        )
        return ReadySnapshotScenario(authority, desired, nativeID)
    }

    private fun claimedSnapshotColdStart(nonce: String): Scenario {
        val ready = readySnapshotColdStart(nonce)
        val claimed = claim(ready.authority, ready.effectID, "snapshot-native", NOW + 4)
        return Scenario(
            authority = claimed.authority,
            claim = claimed.claim,
            artifacts = mapOf(SNAPSHOT_DESCRIPTOR.content to DESIRED_CONFIG.toByteArray()),
        )
    }

    private fun receiptFence(
        claim: AndroidHostCommandEffectClaim,
        phase: AndroidPlatformNativeRuntimeReceiptPhase,
        witness: String,
    ) = AndroidPlatformNativeRuntimeCommitFence(
        receiptKey = AndroidPlatformNativeRuntimeReceiptKey.forClaim(
            claim,
            RESTORE_PROCESS_EPOCH,
            serviceGeneration = 1,
        ),
        receiptPhase = phase,
        receiptRecordedUnixMs = NOW + 9,
        processEpoch = RESTORE_PROCESS_EPOCH,
        serviceGeneration = 1,
        runtimeLifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady,
        resourceRevision = 4,
        runtimeUpdatedUnixMs = NOW + 9,
        externalWitnessID = witness,
    )

    private fun claimedReload(nonce: String = "1"): Scenario {
        val initial = activeAuthority()
        val command = command(AndroidHostCommandOperation.ApplyTunnelPreferences, APPLIED_CURSOR, nonce)
        val prepareID = AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 1)
        val reserved = (
            AndroidPlatformReloadAuthorityTransitionPolicy.reserveReload(
                current = initial,
                command = command,
                expectedHostStateVersion = version(1),
                expectedPreferencesGeneration = 3,
                newSmartRouting = true,
                applied = appliedMaterialization(),
                prepareEffectID = prepareID,
                nowUnixMs = NOW,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            ).transaction.authority
        val preparation = claim(reserved, prepareID, "reload-prepare-$nonce", NOW + 1)
        val proof = successProof(
            preparation.claim,
            desiredArtifact = DESIRED_DESCRIPTOR,
            observedUnixMs = NOW + 2,
        )
        val nativeID = AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 2)
        val dispatched = (
            AndroidPlatformReloadAuthorityTransitionPolicy.continuePreparedReload(
                current = preparation.authority,
                prepareProof = proof,
                expectedPreferencesGeneration = 3,
                newSmartRouting = true,
                applied = appliedMaterialization(),
                desired = desiredMaterialization(),
                reloadEffectID = nativeID,
                nowUnixMs = NOW + 3,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            ).transaction.authority
        val nativeClaim = claim(dispatched, nativeID, "reload-native-$nonce", NOW + 4)
        return Scenario(
            nativeClaim.authority,
            nativeClaim.claim,
            mapOf(
                APPLIED_DESCRIPTOR.content to APPLIED_CONFIG.toByteArray(),
                DESIRED_DESCRIPTOR.content to DESIRED_CONFIG.toByteArray(),
            ),
        )
    }

    private fun claimedStop(nonce: String = "1"): Scenario {
        val command = command(AndroidHostCommandOperation.StopTunnel, APPLIED_CURSOR, nonce)
        val effectID = AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 1)
        val stopped = AndroidPlatformHostCommandIdentityPolicy.stoppedSuccessorCursor(
            command.ref,
            APPLIED_CURSOR,
            NOW,
        )
        val reserved = (
            AndroidPlatformStopAuthorityTransitionPolicy.reserveActiveStop(
                activeAuthority(),
                command,
                effectID,
                stopped,
                NOW,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            ).transaction.authority
        val nativeClaim = claim(reserved, effectID, "stop-native-$nonce", NOW + 1)
        return Scenario(nativeClaim.authority, nativeClaim.claim, emptyMap())
    }

    private fun claimedCleanup(
        nonce: String,
        owners: List<AndroidTunnelArtifactOwner>,
    ): Scenario {
        val command = command(
            AndroidHostCommandOperation.StopTunnel,
            owners.last().sessionCursor,
            nonce,
        ).copy(
            phase = AndroidHostCommandPhase.Dispatched,
            updatedUnixMs = NOW,
        )
        val first = owners.sortedWith(
            compareBy<AndroidTunnelArtifactOwner>(
                { it.sessionCursor.ref.token },
                { it.sessionCursor.ref.generation },
                { it.sessionCursor.revision },
                { it.sessionCursor.updatedUnixMs },
                { it.artifact.sha256 },
            ),
        ).first()
        val effectID = AndroidPlatformHostCommandIdentityPolicy.effectID(command.ref, 1)
        val effect = AndroidHostCommandEffectPolicy.ready(
            effectID = effectID,
            commandRef = command.ref,
            kind = AndroidHostCommandEffectKind.CleanupSupersededTunnel,
            targetSession = first.sessionCursor,
            appliedArtifact = first.artifact,
            cleanupTarget = first.sessionCursor,
            nowUnixMs = NOW,
        )
        val history = listOf(effect)
        val authority = AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = version(1),
                commands = mapOf(command.ref.logicalID to command),
                effectHistories = mapOf(command.ref.logicalID to history),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(
                    AndroidHostLifecycleOwner(command, history),
                    null,
                ),
                artifactLifecycle = AndroidTunnelArtifactLifecycleState(
                    epoch = 5,
                    phase = AndroidTunnelArtifactLifecyclePhase.Stopping,
                    durableCursor = CLEANUP_STOPPED_CURSOR,
                    operation = AndroidTunnelArtifactLifecycleOperation.Stop,
                    cleanupOwners = owners.toSet(),
                ),
                tunnelPhase = AndroidTunnelSessionPhase.Stopped,
            ),
            tunnelSession = AndroidTunnelSession(
                phase = AndroidTunnelSessionPhase.Stopped,
                ref = CLEANUP_STOPPED_CURSOR.ref,
                revision = CLEANUP_STOPPED_CURSOR.revision,
                config = null,
                configHash = null,
                profileID = null,
                smartRouting = null,
                clashPort = null,
                updatedAt = CLEANUP_STOPPED_CURSOR.updatedUnixMs,
                runtimeApply = AndroidRuntimeApplyOutcome.notRequired(CORE_DESIRED),
                configCoreStateVersion = null,
            ),
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", true, 4),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 0,
        )
        val claimed = claim(authority, effectID, "cleanup-native-$nonce", NOW + 1)
        return Scenario(claimed.authority, claimed.claim, emptyMap())
    }

    private fun activeAuthority(): AndroidPlatformStateAuthority = AndroidPlatformStateAuthority(
        host = AndroidHostDurableAggregate(
            version = version(1),
            commands = emptyMap(),
            effectHistories = emptyMap(),
            lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
            artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(
                AndroidTunnelArtifactOwner(APPLIED_CURSOR, APPLIED_DESCRIPTOR),
            ),
            tunnelPhase = AndroidTunnelSessionPhase.Active,
        ),
        tunnelSession = AndroidTunnelSession(
            phase = AndroidTunnelSessionPhase.Active,
            ref = APPLIED_CURSOR.ref,
            revision = APPLIED_CURSOR.revision,
            config = APPLIED_CONFIG,
            configHash = APPLIED_DESCRIPTOR.sha256,
            profileID = PROFILE_ID,
            smartRouting = APPLIED_DESCRIPTOR.smartRouting,
            clashPort = CLASH_PORT,
            updatedAt = APPLIED_CURSOR.updatedUnixMs,
            runtimeApply = AndroidRuntimeApplyOutcome.applied(CORE_APPLIED),
            configCoreStateVersion = CORE_APPLIED,
        ),
        corruptTunnelSnapshot = null,
        preferences = AndroidPlatformPreferences("zh-CN", false, 3),
        permissionRequests = emptyList(),
        dedupeFloorUnixMs = 0,
    )

    private fun appliedMaterialization() = AndroidPlatformTunnelSessionMaterialization(
        APPLIED_CURSOR,
        APPLIED_DESCRIPTOR,
        APPLIED_CONFIG,
        PROFILE_ID,
        CLASH_PORT,
    )

    private fun desiredMaterialization() = AndroidPlatformTunnelSessionMaterialization(
        DESIRED_CURSOR,
        DESIRED_DESCRIPTOR,
        DESIRED_CONFIG,
        PROFILE_ID,
        CLASH_PORT,
    )

    private fun claim(
        authority: AndroidPlatformStateAuthority,
        effectID: String,
        owner: String,
        nowUnixMs: Long,
    ): Claimed {
        val candidate = AndroidHostDurableAggregatePolicy.claimEffect(
            authority.host,
            effectID,
            owner,
            NOW + 1_000,
            nowUnixMs,
        )
        return Claimed(authority.copy(host = candidate.next), requireNotNull(candidate.claim))
    }

    private fun command(
        operation: AndroidHostCommandOperation,
        target: AndroidTunnelSessionCursor?,
        nonce: String,
        canonicalPayload: String = "{}",
    ): AndroidHostCommandRecord {
        val normalizedNonce = nonce.padEnd(32, nonce.last()).take(32)
        val ref = AndroidHostCommandRef(
            logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:$normalizedNonce",
            operation = operation,
            payloadFingerprint = "sha256:${sha256(canonicalPayload.toByteArray())}",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        )
        return AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = canonicalPayload,
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = ref.createdUnixMs,
            terminalUnixMs = null,
            targetSession = target,
        )
    }

    private fun successProof(
        claim: AndroidHostCommandEffectClaim,
        desiredArtifact: AndroidTunnelArtifactDescriptor,
        observedUnixMs: Long,
    ) = AndroidHostCommandEffectProof(
        proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
            claim,
            AndroidHostCommandEffectProofOutcome.Succeeded,
        ),
        claim = claim,
        outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
        observedUnixMs = observedUnixMs,
        desiredArtifact = desiredArtifact,
        externalWitnessID = "core:test",
    )

    private fun assertEveryExternalBoundaryWasPreflighted(events: List<String>) {
        val durableLoad = events.indexOf("load")
        assertTrue("no durable Authority was loaded: $events", durableLoad >= 0)
        events.forEachIndexed { index, event ->
            if (event == "native" || event == "commit" || event == "schedule" || event.startsWith("read:")) {
                assertTrue("$event preceded the durable Authority load: $events", index > durableLoad)
            }
        }
    }

    private fun commitAuthority(
        repository: AndroidPlatformStateRepository,
        current: AndroidPlatformStateAuthority,
        next: AndroidPlatformStateAuthority,
    ) {
        repository.commit(
            AndroidPlatformStateAuthorityCommit(
                expectedHostStateVersion = current.hostStateVersion,
                expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                    current.host.artifactLifecycle,
                ),
                authority = next,
            ),
        )
    }

    private fun awaitBlocked(thread: Thread) {
        val deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(5)
        while (thread.state != Thread.State.BLOCKED && System.nanoTime() < deadline) {
            Thread.yield()
        }
        assertEquals(Thread.State.BLOCKED, thread.state)
    }

    private fun rebindClaimLease(
        authority: AndroidPlatformStateAuthority,
    ): AndroidPlatformStateAuthority {
        val command = authority.command()
        val rebound = authority.effect().copy(
            leaseUntilUnixMs = requireNotNull(authority.effect().leaseUntilUnixMs) + 1,
        )
        val history = authority.host.effectHistories.getValue(command.ref.logicalID)
            .dropLast(1) + rebound
        return authority.copy(
            host = authority.host.copy(
                version = nextVersion(authority.host.version),
                effectHistories = authority.host.effectHistories +
                    (command.ref.logicalID to history),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(
                    AndroidHostLifecycleOwner(command, history),
                    authority.host.lifecycleOwnership.reservedStop,
                ),
            ),
        )
    }

    private fun AndroidPlatformStateAuthority.command() = host.commands.values.single()
    private fun AndroidPlatformStateAuthority.effect() = host.effectHistories.values.flatten().last()
    private fun AndroidPlatformStateAuthority.effect(id: String) =
        host.effectHistories.values.flatten().single { it.effectID == id }
    private fun AndroidTunnelSession.cursor() = AndroidTunnelSessionCursor(ref, revision, updatedAt)

    private data class Scenario(
        val authority: AndroidPlatformStateAuthority,
        val claim: AndroidHostCommandEffectClaim,
        val artifacts: Map<AndroidTunnelArtifactContentIdentity, ByteArray>,
    )

    private data class ReadySnapshotScenario(
        val authority: AndroidPlatformStateAuthority,
        val desired: AndroidPlatformTunnelSessionMaterialization,
        val effectID: String,
    )

    private data class Claimed(
        val authority: AndroidPlatformStateAuthority,
        val claim: AndroidHostCommandEffectClaim,
    )

    private class RecordingNative(
        private val events: MutableList<String>,
        private val outcome: AndroidPlatformNativeEffectOutcome =
            AndroidPlatformNativeEffectOutcome.Succeeded("native:test-success"),
    ) : AndroidPlatformNativeEffectPort {
        val requests = mutableListOf<AndroidPlatformNativeEffectRequest>()

        override fun execute(request: AndroidPlatformNativeEffectRequest): AndroidPlatformNativeEffectOutcome {
            events += "native"
            requests += request
            return outcome
        }
    }

    private class RecordingScheduler(
        private val events: MutableList<String>,
    ) : AndroidPlatformNativePostCommitScheduler {
        val tickets = mutableListOf<AndroidPlatformStatePostCommitWorkTicket>()

        override fun schedule(ticket: AndroidPlatformStatePostCommitWorkTicket) {
            events += "schedule"
            tickets += ticket
        }
    }

    private data class RetrySchedule(
        val ticket: AndroidPlatformStatePostCommitWorkTicket,
        val notBeforeUnixMs: Long,
        val rejectedAttempt: Long,
    )

    private class RecordingRetryScheduler(
        private val events: MutableList<String>,
        private val failure: Throwable? = null,
    ) : AndroidPlatformNativeRetryScheduler {
        val schedules = mutableListOf<RetrySchedule>()

        override fun schedule(
            ticket: AndroidPlatformStatePostCommitWorkTicket,
            notBeforeUnixMs: Long,
            rejectedAttempt: Long,
        ) {
            events += "retry-schedule"
            failure?.let { throw it }
            schedules += RetrySchedule(ticket, notBeforeUnixMs, rejectedAttempt)
        }
    }

    private enum class CommitMode {
        Normal,
        ExactWinnerConflict,
        InjectedWinnerConflict,
        UnrelatedWinnerConflictOnce,
        StaleConflict,
    }

    private class FakeStore(
        initial: AndroidPlatformStateAuthority,
        artifacts: Map<AndroidTunnelArtifactContentIdentity, ByteArray>,
        private val events: MutableList<String>,
    ) : AndroidPlatformStateStore {
        var current = initial
        var commitCount = 0
        var readCount = 0
        var commitMode = CommitMode.Normal
        var injectedWinner: AndroidPlatformStateAuthority? = null
        var lastCandidate: AndroidPlatformStateAuthorityCommit? = null
        var afterRead: (() -> Unit)? = null
        var afterLoad: (() -> Unit)? = null
        private val content = artifacts.mapValues { it.value.copyOf() }

        override fun load(): AndroidPlatformStateAuthority {
            events += "load"
            val loaded = current
            afterLoad?.also { hook ->
                afterLoad = null
                hook()
            }
            return loaded
        }

        override fun installIfAbsent(
            initial: AndroidPlatformStateAuthorityInstall,
        ): AndroidPlatformStateInstallResult = AndroidPlatformStateInstallResult.AlreadyInstalled(current)

        override fun commit(
            candidate: AndroidPlatformStateAuthorityCommit,
        ): AndroidPlatformStateCommitResult {
            events += "commit"
            commitCount += 1
            lastCandidate = candidate
            return when (commitMode) {
                CommitMode.ExactWinnerConflict -> {
                    current = candidate.authority
                    AndroidPlatformStateCommitResult.Conflict(current.host.version)
                }
                CommitMode.InjectedWinnerConflict -> {
                    current = requireNotNull(injectedWinner)
                    AndroidPlatformStateCommitResult.Conflict(current.host.version)
                }
                CommitMode.UnrelatedWinnerConflictOnce -> {
                    val nextVersion = AndroidHostStateVersion(
                        current.host.version.lineage,
                        current.host.version.generation + 1,
                    )
                    val preferenceGeneration = requireNotNull(current.preferences).generation + 1
                    current = current.copy(
                        host = current.host.copy(version = nextVersion),
                        preferences = AndroidPlatformPreferences(
                            languageTag = "en-US",
                            smartRouting = true,
                            generation = preferenceGeneration,
                        ),
                    )
                    commitMode = CommitMode.Normal
                    AndroidPlatformStateCommitResult.Conflict(current.host.version)
                }
                CommitMode.StaleConflict ->
                    AndroidPlatformStateCommitResult.Conflict(current.host.version)
                CommitMode.Normal -> {
                    val fence = AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle)
                    if (
                        candidate.expectedHostStateVersion != current.host.version ||
                        candidate.expectedArtifactFence != fence
                    ) {
                        AndroidPlatformStateCommitResult.Conflict(current.host.version)
                    } else {
                        current = candidate.authority
                        AndroidPlatformStateCommitResult.Committed(current.host.version)
                    }
                }
            }
        }

        override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? {
            events += "read:${identity.sha256}"
            readCount += 1
            val result = content[identity]?.copyOf()
            afterRead?.also { hook ->
                afterRead = null
                hook()
            }
            return result
        }

        override fun commitPermissionResult(
            expectedHostStateVersion: AndroidHostStateVersion,
            requestCode: Int,
            expectedSessionRef: AndroidTunnelSessionRef,
            expectedRequestedUnixMs: Long,
            granted: Boolean,
        ): AndroidPlatformPermissionResultCommitResult =
            AndroidPlatformPermissionResultCommitResult.Conflict(current.host.version)

        override fun close() = Unit
    }

    private companion object {
        const val NOW = 7_000_000L
        const val HOST_LINEAGE = "h1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
        const val CORE_LINEAGE = "s1:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
        const val PROFILE_ID = "native-worker-profile"
        const val CLASH_PORT = 7890
        const val START_CONFIG = "{\"mode\":\"rule\",\"start\":true}"
        const val APPLIED_CONFIG = "{\"mode\":\"rule\",\"revision\":1}"
        const val DESIRED_CONFIG = "{\"mode\":\"rule\",\"revision\":2}"
        val CORE_APPLIED = AndroidCoreStateVersion(CORE_LINEAGE, 1)
        val CORE_DESIRED = AndroidCoreStateVersion(CORE_LINEAGE, 2)
        val RESTORE_PROCESS_EPOCH =
            AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"c".repeat(64)}")
        val APPLIED_CURSOR = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("1".repeat(64), 1),
            1,
            NOW - 100,
        )
        val DESIRED_CURSOR = AndroidTunnelSessionCursor(
            APPLIED_CURSOR.ref,
            2,
            NOW + 1,
        )
        val CLEANUP_STOPPED_CURSOR = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("9".repeat(64), 2),
            1,
            NOW + 2,
        )
        val STOPPED_BOOTSTRAP_CURSOR = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("8".repeat(64), 4),
            7,
            NOW - 200,
        )
        val START_DESCRIPTOR = descriptor(START_CONFIG, CORE_APPLIED, false)
        val APPLIED_DESCRIPTOR = descriptor(APPLIED_CONFIG, CORE_APPLIED, false)
        val DESIRED_DESCRIPTOR = descriptor(DESIRED_CONFIG, CORE_DESIRED, true)
        val SNAPSHOT_DESCRIPTOR = descriptor(DESIRED_CONFIG, CORE_DESIRED, false)
        val APPLIED_OWNER = AndroidTunnelArtifactOwner(APPLIED_CURSOR, APPLIED_DESCRIPTOR)
        val DESIRED_OWNER = AndroidTunnelArtifactOwner(DESIRED_CURSOR, DESIRED_DESCRIPTOR)

        fun version(generation: Long) = AndroidHostStateVersion(HOST_LINEAGE, generation)

        fun nextVersion(current: AndroidHostStateVersion) =
            AndroidHostStateVersion(current.lineage, current.generation + 1)

        fun descriptor(
            config: String,
            source: AndroidCoreStateVersion,
            smartRouting: Boolean,
        ): AndroidTunnelArtifactDescriptor {
            val bytes = config.toByteArray(StandardCharsets.UTF_8)
            return AndroidTunnelArtifactDescriptor(
                AndroidTunnelArtifactContentIdentity(sha256(bytes), bytes.size.toLong()),
                AndroidTunnelArtifactProvenance(source, smartRouting),
            )
        }

        fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
            .digest(bytes)
            .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }
    }
}
