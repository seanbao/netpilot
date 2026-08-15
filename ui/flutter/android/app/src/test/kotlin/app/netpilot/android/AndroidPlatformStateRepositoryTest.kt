package app.netpilot.android

import java.io.IOException
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotSame
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformStateRepositoryTest {
    @Test
    fun `published Authority notifies presentation observer once per cache publication`() {
        val current = stoppedAuthority()
        val next = nextAuthority(current, "en-US")
        val observed = mutableListOf<AndroidHostStateVersion>()
        val repository = AndroidPlatformStateRepository(
            store = FakeStore(current),
            publicationObserver = AndroidPlatformStateAuthorityPublicationObserver { authority ->
                observed += authority.hostStateVersion
            },
        )

        assertEquals(current, repository.snapshotAuthority())
        assertEquals(current, repository.snapshotAuthority())
        assertEquals(next, repository.commit(authorityCommit(current, next)))
        assertEquals(next.hostStateVersion, repository.controlStateSnapshot().hostStateVersion)
        assertEquals(next, repository.snapshotAuthority())

        assertEquals(
            listOf(current.hostStateVersion, next.hostStateVersion),
            observed,
        )
    }

    @Test
    fun `presentation observer failure cannot turn a durable read or commit into failure`() {
        val current = stoppedAuthority()
        val next = nextAuthority(current, "en-US")
        val failures = mutableListOf<Throwable>()
        val observerFailure = IllegalStateException("SystemUI unavailable")
        val repository = AndroidPlatformStateRepository(
            store = FakeStore(current),
            publicationObserver = AndroidPlatformStateAuthorityPublicationObserver {
                throw observerFailure
            },
            publicationFailureReporter = AndroidPlatformStateAuthorityPublicationFailureReporter {
                failures += it
            },
        )

        assertEquals(current, repository.snapshotAuthority())
        assertEquals(next, repository.commit(authorityCommit(current, next)))
        assertEquals(listOf(observerFailure, observerFailure), failures)
    }

    @Test
    fun `missing Store authority requires completed bootstrap`() {
        val store = FakeStore(null)
        val repository = AndroidPlatformStateRepository(store)

        assertThrows(AndroidPlatformStateBootstrapRequiredException::class.java) {
            repository.snapshotAuthority()
        }
        assertThrows(AndroidPlatformStateBootstrapRequiredException::class.java) {
            repository.envelopeView()
        }
        assertEquals(2, store.loadCount)
        assertEquals(0, store.commitCount)
    }

    @Test
    fun `snapshots detach Host collections and envelope remains a read model`() {
        val command = terminalCommand()
        val commandBacking = linkedMapOf(command.ref.logicalID to command)
        val effectBacking = linkedMapOf<String, List<AndroidHostCommandEffect>>(
            command.ref.logicalID to mutableListOf(),
        )
        val base = stoppedAuthority()
        val source = base.copy(
            host = base.host.copy(
                commands = commandBacking,
                effectHistories = effectBacking,
            ),
        )
        val store = FakeStore(source)
        val repository = AndroidPlatformStateRepository(store)

        val snapshot = repository.snapshotAuthority()
        val envelope = repository.envelopeView()
        commandBacking.clear()
        effectBacking.clear()

        assertNotSame(source.host.commands, snapshot.host.commands)
        assertNotSame(source.host.effectHistories, snapshot.host.effectHistories)
        assertEquals(command, snapshot.host.commands.getValue(command.ref.logicalID))
        assertEquals(emptyList<AndroidHostCommandEffect>(), snapshot.host.effectHistories.getValue(command.ref.logicalID))
        assertEquals(snapshot.envelopeView(), envelope)
        assertEquals(1, store.loadCount)
    }

    @Test
    fun `snapshot does not wait for an in-flight complete Authority commit`() {
        val current = stoppedAuthority()
        val next = nextAuthority(current, "en-US")
        val commitEntered = CountDownLatch(1)
        val releaseCommit = CountDownLatch(1)
        val store = FakeStore(current).apply {
            commitAction = { candidate ->
                commitEntered.countDown()
                check(releaseCommit.await(5, TimeUnit.SECONDS)) {
                    "timed out waiting to release blocked test commit"
                }
                authority = candidate.authority
                AndroidPlatformStateCommitResult.Committed(candidate.authority.hostStateVersion)
            }
        }
        val repository = AndroidPlatformStateRepository(store)
        val executor = Executors.newFixedThreadPool(2)

        try {
            val commit = executor.submit<AndroidPlatformStateAuthority> {
                repository.commit(authorityCommit(current, next))
            }
            assertTrue(commitEntered.await(2, TimeUnit.SECONDS))

            val snapshot = executor.submit<AndroidPlatformStateAuthority> {
                repository.snapshotAuthority()
            }
            assertEquals(current, snapshot.get(2, TimeUnit.SECONDS))

            releaseCommit.countDown()
            assertEquals(next, commit.get(2, TimeUnit.SECONDS))
        } finally {
            releaseCommit.countDown()
            executor.shutdownNow()
        }
    }

    @Test
    fun `control projection cache hit neither reloads nor clones complete Authority`() {
        val authority = stoppedAuthority()
        val store = FakeStore(authority)
        val repository = AndroidPlatformStateRepository(store)

        val first = repository.controlStateSnapshot()
        val second = repository.controlStateSnapshot()

        assertSame(first, second)
        assertEquals(authority.hostStateVersion, first.hostStateVersion)
        assertEquals(authority.preferences, first.preferences)
        assertEquals(authority.tunnelSession, first.tunnelSession)
        assertEquals(authority.host.artifactLifecycle.phase, first.artifactLifecycle.phase)
        assertEquals(authority.host.artifactLifecycle.desired, first.artifactLifecycle.desired)
        assertEquals(authority.host.artifactLifecycle.applied, first.artifactLifecycle.applied)
        assertEquals(authority, repository.snapshotAuthority())
        assertEquals(1, store.loadCount)
    }

    @Test
    fun `Host command query projection reuses one immutable cached record`() {
        val command = terminalCommand()
        val base = stoppedAuthority()
        val authority = base.copy(
            host = base.host.copy(
                commands = mapOf(command.ref.logicalID to command),
                effectHistories = mapOf(command.ref.logicalID to emptyList()),
            ),
        )
        val store = FakeStore(authority)
        val repository = AndroidPlatformStateRepository(store)

        val first = repository.hostCommandQuerySnapshot(command.ref.logicalID)
        val second = repository.hostCommandQuerySnapshot(command.ref.logicalID)

        assertSame(first.command, second.command)
        assertEquals(authority.hostStateVersion, first.hostStateVersion)
        assertEquals(authority.dedupeFloorUnixMs, first.dedupeFloorUnixMs)
        assertEquals(command, first.command)
        assertEquals(1, store.loadCount)
    }

    @Test
    fun `successful complete commit publishes both cache projections without reload`() {
        val current = stoppedAuthority()
        val next = nextAuthority(current, "en-US")
        val store = FakeStore(current)
        val repository = AndroidPlatformStateRepository(store)
        repository.controlStateSnapshot()

        val committed = repository.commit(authorityCommit(current, next))
        val control = repository.controlStateSnapshot()
        val complete = repository.snapshotAuthority()

        assertEquals(next, committed)
        assertEquals(next.hostStateVersion, control.hostStateVersion)
        assertEquals(next.preferences, control.preferences)
        assertEquals(next, complete)
        assertEquals(1, store.loadCount)
        assertEquals(1, store.commitCount)
    }

    @Test
    fun `atomic Authority transition commits the planner result and returns its exact wake`() {
        val current = stoppedAuthority()
        val hostCandidate = addGenericHostCommand(current)
        val candidate = current.copy(host = hostCandidate.next)
        val effect = candidate.host.effectHistories.values.single().single()
        val work = AndroidPlatformStatePostCommitWorkTicket(
            committedHostStateVersion = candidate.host.version,
            commandRef = effect.commandRef,
            effectID = effect.effectID,
            kind = effect.kind,
        )
        val store = FakeStore(current)
        val repository = AndroidPlatformStateRepository(store)

        val applied = repository.applyAuthorityTransition { plannedFrom ->
            assertEquals(current, plannedFrom)
            AndroidPlatformStateAuthorityTransition.Commit(
                transaction = authorityCommit(current, candidate),
                postCommitWork = work,
            )
        }

        assertTrue(applied.committed)
        assertEquals(candidate, applied.authority)
        assertEquals(work, applied.postCommitWork)
        assertEquals(candidate, store.authority)
        assertEquals(1, store.commitCount)
    }

    @Test
    fun `atomic Authority transition accepts only an exact current replay`() {
        val current = stoppedAuthority()
        val store = FakeStore(current)
        val repository = AndroidPlatformStateRepository(store)

        val replay = repository.applyAuthorityTransition {
            AndroidPlatformStateAuthorityTransition.Replay(it)
        }

        assertFalse(replay.committed)
        assertEquals(current, replay.authority)
        assertEquals(null, replay.postCommitWork)
        assertThrows(AndroidPlatformStateTransactionException::class.java) {
            repository.applyAuthorityTransition { supplied ->
                AndroidPlatformStateAuthorityTransition.Replay(supplied.copy())
            }
        }
        assertEquals(0, store.commitCount)
        assertEquals(current, store.authority)
    }

    @Test
    fun `atomic Authority transition owns planning through commit against direct writers`() {
        val current = stoppedAuthority()
        val planned = nextAuthority(current, "en-US")
        val competing = nextAuthority(current, "fr")
        val plannerEntered = CountDownLatch(1)
        val releasePlanner = CountDownLatch(1)
        val storeCommitEntered = CountDownLatch(1)
        val store = FakeStore(current).apply {
            commitAction = { candidate ->
                storeCommitEntered.countDown()
                val durable = requireNotNull(authority)
                if (
                    durable.hostStateVersion != candidate.expectedHostStateVersion ||
                    AndroidTunnelArtifactLifecycle.ownerFence(durable.host.artifactLifecycle) !=
                    candidate.expectedArtifactFence
                ) {
                    AndroidPlatformStateCommitResult.Conflict(durable.hostStateVersion)
                } else {
                    authority = candidate.authority
                    AndroidPlatformStateCommitResult.Committed(candidate.authority.hostStateVersion)
                }
            }
        }
        val repository = AndroidPlatformStateRepository(store)
        val executor = Executors.newFixedThreadPool(2)

        try {
            val atomic = executor.submit<AndroidPlatformStateAppliedAuthorityTransition> {
                repository.applyAuthorityTransition { supplied ->
                    assertEquals(current, supplied)
                    plannerEntered.countDown()
                    check(releasePlanner.await(5, TimeUnit.SECONDS)) {
                        "timed out waiting to release the Authority planner"
                    }
                    AndroidPlatformStateAuthorityTransition.Commit(
                        authorityCommit(current, planned),
                        postCommitWork = null,
                    )
                }
            }
            assertTrue(plannerEntered.await(2, TimeUnit.SECONDS))
            val competingStarted = CountDownLatch(1)
            val direct = executor.submit<Result<AndroidPlatformStateAuthority>> {
                competingStarted.countDown()
                runCatching { repository.commit(authorityCommit(current, competing)) }
            }
            assertTrue(competingStarted.await(2, TimeUnit.SECONDS))

            assertFalse(storeCommitEntered.await(250, TimeUnit.MILLISECONDS))
            releasePlanner.countDown()

            assertEquals(planned, atomic.get(2, TimeUnit.SECONDS).authority)
            val directResult = direct.get(2, TimeUnit.SECONDS)
            assertTrue(directResult.exceptionOrNull() is AndroidPlatformStateConflictException)
            assertEquals(planned, store.authority)
            assertEquals(2, store.commitCount)
        } finally {
            releasePlanner.countDown()
            executor.shutdownNow()
        }
    }

    @Test
    fun `direct Authority conflict invalidates a cached losing snapshot`() {
        val current = stoppedAuthority()
        val candidate = nextAuthority(current, "en-US")
        val winner = nextAuthority(current, "fr")
        val store = FakeStore(current)
        val repository = AndroidPlatformStateRepository(store)
        assertEquals(current.hostStateVersion, repository.controlStateSnapshot().hostStateVersion)
        store.authority = winner

        assertThrows(AndroidPlatformStateConflictException::class.java) {
            repository.commit(authorityCommit(current, candidate))
        }

        assertEquals(winner.hostStateVersion, repository.controlStateSnapshot().hostStateVersion)
        assertEquals(winner.preferences, repository.controlStateSnapshot().preferences)
        assertEquals(2, store.loadCount)
    }

    @Test
    fun `stale writer conflict retains an already published current cache winner`() {
        val current = stoppedAuthority()
        val winner = nextAuthority(current, "fr")
        val staleCandidate = nextAuthority(current, "de")
        val store = FakeStore(current)
        val repository = AndroidPlatformStateRepository(store)
        repository.controlStateSnapshot()
        repository.commit(authorityCommit(current, winner))

        assertThrows(AndroidPlatformStateConflictException::class.java) {
            repository.commit(authorityCommit(current, staleCandidate))
        }

        assertEquals(winner.hostStateVersion, repository.controlStateSnapshot().hostStateVersion)
        assertEquals(winner.preferences, repository.controlStateSnapshot().preferences)
        assertEquals(1, store.loadCount)
    }

    @Test
    fun `commit corruption prevents a delayed old load from being published`() {
        val current = stoppedAuthority()
        val candidate = nextAuthority(current, "en-US")
        val winner = nextAuthority(current, "fr")
        val loadEntered = CountDownLatch(1)
        val releaseLoad = CountDownLatch(1)
        val corruption = AndroidPlatformStateStoreCorruptException("commit result is corrupt")
        val store = FakeStore(current).apply {
            loadAction = {
                loadEntered.countDown()
                check(releaseLoad.await(5, TimeUnit.SECONDS)) {
                    "timed out waiting to release the precommit load"
                }
                current
            }
            commitAction = {
                authority = winner
                throw corruption
            }
        }
        val repository = AndroidPlatformStateRepository(store)
        val executor = Executors.newSingleThreadExecutor()

        try {
            val delayedRead = executor.submit<AndroidPlatformControlStateSnapshot> {
                repository.controlStateSnapshot()
            }
            assertTrue(loadEntered.await(2, TimeUnit.SECONDS))

            val thrown = assertThrows(AndroidPlatformStateStoreCorruptException::class.java) {
                repository.commit(authorityCommit(current, candidate))
            }
            assertSame(corruption, thrown)
            store.loadAction = null
            releaseLoad.countDown()

            val refreshed = delayedRead.get(2, TimeUnit.SECONDS)
            assertEquals(winner.hostStateVersion, refreshed.hostStateVersion)
            assertEquals(winner.preferences, refreshed.preferences)
            assertSame(refreshed, repository.controlStateSnapshot())
            assertEquals(2, store.loadCount)
        } finally {
            store.loadAction = null
            releaseLoad.countDown()
            executor.shutdownNow()
        }
    }

    @Test
    fun `Host adapter load corruption evicts its previously cached Authority`() {
        val current = stoppedAuthority()
        val winner = nextAuthority(current, "fr")
        val corruption = AndroidPlatformStateStoreCorruptException("Host load is corrupt")
        val store = FakeStore(current)
        val repository = AndroidPlatformStateRepository(store)
        repository.controlStateSnapshot()
        store.nextLoadFailure = corruption

        val thrown = assertThrows(AndroidPlatformStateStoreCorruptException::class.java) {
            repository.commit(replayCandidate(current), current)
        }
        assertSame(corruption, thrown)
        store.authority = winner

        assertEquals(winner.hostStateVersion, repository.controlStateSnapshot().hostStateVersion)
        assertEquals(winner.preferences, repository.controlStateSnapshot().preferences)
        assertEquals(3, store.loadCount)
    }

    @Test
    fun `artifact reads defensively own Store bytes`() {
        val store = FakeStore(stoppedAuthority()).apply {
            artifactBytes = byteArrayOf(1, 2, 3)
        }
        val repository = AndroidPlatformStateRepository(store)

        val first = requireNotNull(repository.readArtifact(ARTIFACT_IDENTITY))
        first[0] = 9

        assertArrayEquals(
            byteArrayOf(1, 2, 3),
            requireNotNull(repository.readArtifact(ARTIFACT_IDENTITY)),
        )
        assertArrayEquals(byteArrayOf(1, 2, 3), requireNotNull(store.artifactBytes))
    }

    @Test
    fun `artifact read does not wait for an unrelated Authority commit`() {
        val current = stoppedAuthority()
        val next = nextAuthority(current, "en-US")
        val commitEntered = CountDownLatch(1)
        val releaseCommit = CountDownLatch(1)
        val store = FakeStore(current).apply {
            artifactBytes = byteArrayOf(1, 2, 3)
            commitAction = { candidate ->
                commitEntered.countDown()
                check(releaseCommit.await(5, TimeUnit.SECONDS)) {
                    "timed out waiting to release blocked test commit"
                }
                authority = candidate.authority
                AndroidPlatformStateCommitResult.Committed(candidate.authority.hostStateVersion)
            }
        }
        val repository = AndroidPlatformStateRepository(store)
        val executor = Executors.newFixedThreadPool(2)

        try {
            repository.controlStateSnapshot()
            val commit = executor.submit<AndroidPlatformStateAuthority> {
                repository.commit(authorityCommit(current, next))
            }
            assertTrue(commitEntered.await(2, TimeUnit.SECONDS))

            val artifact = executor.submit<ByteArray?> {
                repository.readArtifact(ARTIFACT_IDENTITY)
            }
            assertArrayEquals(
                byteArrayOf(1, 2, 3),
                requireNotNull(artifact.get(2, TimeUnit.SECONDS)),
            )

            releaseCommit.countDown()
            assertEquals(next, commit.get(2, TimeUnit.SECONDS))
        } finally {
            releaseCommit.countDown()
            executor.shutdownNow()
        }
    }

    @Test
    fun `complete Authority commit uses exact version and artifact fence`() {
        val current = stoppedAuthority()
        val next = nextAuthority(current, "en-US")
        val store = FakeStore(current)
        val repository = AndroidPlatformStateRepository(store)
        val commit = authorityCommit(current, next)

        val committed = repository.commit(commit)

        assertEquals(next, committed)
        assertEquals(next, store.authority)
        assertEquals(1, store.commitCount)
        assertNotSame(commit.authority, store.lastCommit?.authority)
    }

    @Test
    fun `complete Authority commit preserves the transient native topology fence`() {
        val current = stoppedAuthority()
        val next = nextAuthority(current, "en-US")
        val fence = AndroidPlatformNativeRuntimeStableStateFence(
            state = AndroidPlatformNativeRuntimeDurableState(
                processEpoch = AndroidPlatformNativeRuntimeProcessEpoch("pe1:${"8".repeat(64)}"),
                processStartedUnixMs = NOW - 1_000,
                serviceGeneration = null,
                lifecycle = AndroidPlatformNativeRuntimeDurableLifecycle.Detached,
                resourceRevision = 2,
                activeReceiptKey = null,
                observedOwner = null,
                updatedUnixMs = NOW - 100,
                externalWitnessID = "test:repository-topology",
            ),
            observedUnixMs = NOW,
            externalWitnessID = "test:repository-topology",
        )
        val store = FakeStore(current)

        AndroidPlatformStateRepository(store).commit(
            authorityCommit(current, next).copy(nativeRuntimeTopologyFence = fence),
        )

        assertEquals(fence, store.lastCommit?.nativeRuntimeTopologyFence)
    }

    @Test
    fun `stale Host version and stale artifact fence both fail closed`() {
        val original = stoppedAuthority()
        val candidate = nextAuthority(original, "en-US")

        val versionWinner = nextAuthority(original, "fr")
        val versionStore = FakeStore(versionWinner)
        val versionConflict = assertThrows(AndroidPlatformStateConflictException::class.java) {
            AndroidPlatformStateRepository(versionStore).commit(authorityCommit(original, candidate))
        }
        assertEquals(versionWinner.hostStateVersion, versionConflict.currentHostStateVersion)
        assertEquals(versionWinner, versionStore.authority)

        val fenceWinner = stoppedAuthority(cursor = ALTERNATE_CURSOR)
        val fenceStore = FakeStore(fenceWinner)
        val fenceConflict = assertThrows(AndroidPlatformStateConflictException::class.java) {
            AndroidPlatformStateRepository(fenceStore).commit(authorityCommit(original, candidate))
        }
        assertEquals(original.hostStateVersion, fenceConflict.currentHostStateVersion)
        assertEquals(fenceWinner, fenceStore.authority)
    }

    @Test
    fun `Host aggregate replay performs no write and requires its exact durable fence`() {
        val current = stoppedAuthority()
        val store = FakeStore(current)
        val repository = AndroidPlatformStateRepository(store)
        val replay = replayCandidate(current)

        assertEquals(current, repository.commit(replay, current))
        assertEquals(0, store.commitCount)

        val staleFence = replay.copy(
            expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                stoppedAuthority(cursor = ALTERNATE_CURSOR).host.artifactLifecycle,
            ),
        )
        assertThrows(AndroidPlatformStateConflictException::class.java) {
            repository.commit(staleFence, current)
        }
        assertEquals(0, store.commitCount)
    }

    @Test
    fun `Host aggregate adapter rejects projection changes outside the Host candidate`() {
        val current = stoppedAuthority()
        val hostCandidate = addGenericHostCommand(current)
        val preferences = requireNotNull(current.preferences)
        val forgedProjection = current.copy(
            host = hostCandidate.next,
            preferences = preferences.copy(
                languageTag = "en-US",
                generation = preferences.generation + 1,
            ),
        )
        val store = FakeStore(current)

        assertThrows(AndroidPlatformStateTransactionException::class.java) {
            AndroidPlatformStateRepository(store).commit(hostCandidate, forgedProjection)
        }
        assertEquals(0, store.commitCount)
        assertEquals(current, store.authority)
    }

    @Test
    fun `Host aggregate adapter commits an exact complete projection`() {
        val current = stoppedAuthority()
        val hostCandidate = addGenericHostCommand(current)
        val projection = current.copy(host = hostCandidate.next)
        val store = FakeStore(current)

        val committed = AndroidPlatformStateRepository(store).commit(hostCandidate, projection)

        assertEquals(projection, committed)
        assertEquals(projection, store.authority)
        assertEquals(1, store.loadCount)
        assertEquals(1, store.commitCount)
    }

    @Test
    fun `successive changed Host candidates reuse the published process winner`() {
        val current = stoppedAuthority()
        val firstCandidate = addGenericHostCommand(current)
        val firstProjection = current.copy(host = firstCandidate.next)
        val store = FakeStore(current)
        val repository = AndroidPlatformStateRepository(store)

        val first = repository.commit(firstCandidate, firstProjection)
        val secondCandidate = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = first.host,
            effectID = "e1:${"8".repeat(32)}",
            leaseOwner = "test-owner",
            leaseUntilUnixMs = NOW + 60_000,
            nowUnixMs = NOW + 1,
        )
        val secondProjection = first.copy(host = secondCandidate.next)

        val second = repository.commit(secondCandidate, secondProjection)

        assertEquals(secondProjection, second)
        assertEquals(1, store.loadCount)
        assertEquals(2, store.commitCount)
    }

    @Test
    fun `uncertain Authority write reloads and accepts the exact durable candidate`() {
        val current = stoppedAuthority()
        val next = nextAuthority(current, "en-US")
        val uncertain = uncertain("commit returned after durable install")
        val store = FakeStore(current).apply {
            commitAction = { candidate ->
                authority = candidate.authority
                throw uncertain
            }
        }

        val repository = AndroidPlatformStateRepository(store)
        val reconciled = repository.commit(authorityCommit(current, next))

        assertEquals(next, reconciled)
        assertEquals(next.hostStateVersion, repository.controlStateSnapshot().hostStateVersion)
        assertEquals(1, store.commitCount)
        assertEquals(1, store.loadCount)
    }

    @Test
    fun `uncertain Authority write reports a different durable winner as conflict`() {
        val current = stoppedAuthority()
        val candidate = nextAuthority(current, "en-US")
        val winner = nextAuthority(current, "fr")
        val uncertain = uncertain("commit outcome unknown")
        val store = FakeStore(current).apply {
            commitAction = {
                authority = winner
                throw uncertain
            }
        }

        val repository = AndroidPlatformStateRepository(store)
        val conflict = assertThrows(AndroidPlatformStateConflictException::class.java) {
            repository.commit(authorityCommit(current, candidate))
        }

        assertEquals(winner.hostStateVersion, conflict.currentHostStateVersion)
        assertSame(uncertain, conflict.cause)
        assertEquals(winner, store.authority)
        assertEquals(winner.hostStateVersion, repository.controlStateSnapshot().hostStateVersion)
        assertEquals(1, store.loadCount)
    }

    @Test
    fun `uncertain Authority write preserves original failure when reconciliation read fails`() {
        val current = stoppedAuthority()
        val next = nextAuthority(current, "en-US")
        val uncertain = uncertain("commit outcome unknown")
        val reloadFailure = IOException("reload failed")
        val store = FakeStore(current).apply {
            commitAction = {
                nextLoadFailure = reloadFailure
                throw uncertain
            }
        }

        val thrown = assertThrows(AndroidPlatformStateStoreWriteUncertainException::class.java) {
            AndroidPlatformStateRepository(store).commit(authorityCommit(current, next))
        }

        assertSame(uncertain, thrown)
        assertTrue(thrown.suppressed.contains(reloadFailure))
        assertEquals(current, store.authority)
    }

    @Test
    fun `permission result delegates the exact correlation to the Store`() {
        val expected = VERSION
        val next = AndroidHostStateVersion(VERSION.lineage, VERSION.generation + 1)
        val store = FakeStore(stoppedAuthority()).apply {
            permissionAction = { version, code, ref, requestedAt, granted ->
                assertEquals(expected, version)
                assertEquals(0x5000, code)
                assertEquals(PERMISSION_REF, ref)
                assertEquals(NOW - 1, requestedAt)
                assertTrue(granted)
                AndroidPlatformPermissionResultCommitResult.Committed(next)
            }
        }

        val result = AndroidPlatformStateRepository(store).commitPermissionResult(
            expectedHostStateVersion = expected,
            requestCode = 0x5000,
            expectedSessionRef = PERMISSION_REF,
            expectedRequestedUnixMs = NOW - 1,
            granted = true,
        )

        assertEquals(AndroidPlatformPermissionResultCommitResult.Committed(next), result)
        assertEquals(1, store.permissionCommitCount)
    }

    @Test
    fun `every inexact permission outcome invalidates the complete cache`() {
        val current = stoppedAuthority()
        val winner = nextAuthority(current, "en-US")
        val outcomes = listOf<AndroidPlatformPermissionResultCommitResult>(
            AndroidPlatformPermissionResultCommitResult.Committed(winner.hostStateVersion),
            AndroidPlatformPermissionResultCommitResult.Replay(winner.hostStateVersion),
            AndroidPlatformPermissionResultCommitResult.Conflict(winner.hostStateVersion),
        )

        outcomes.forEach { outcome ->
            val store = FakeStore(current)
            val repository = AndroidPlatformStateRepository(store)
            repository.controlStateSnapshot()
            store.permissionAction = { _, _, _, _, _ ->
                store.authority = winner
                outcome
            }

            assertEquals(
                outcome,
                repository.commitPermissionResult(
                    expectedHostStateVersion = current.hostStateVersion,
                    requestCode = 0x5000,
                    expectedSessionRef = PERMISSION_REF,
                    expectedRequestedUnixMs = NOW - 1,
                    granted = true,
                ),
            )

            assertEquals(winner.hostStateVersion, repository.controlStateSnapshot().hostStateVersion)
            assertEquals(winner.preferences, repository.controlStateSnapshot().preferences)
            assertEquals(2, store.loadCount)
        }
    }

    @Test
    fun `permission invalidation prevents a delayed precommit load from poisoning the cache`() {
        val current = stoppedAuthority()
        val winner = nextAuthority(current, "en-US")
        val loadEntered = CountDownLatch(1)
        val releaseLoad = CountDownLatch(1)
        val store = FakeStore(current).apply {
            loadAction = {
                loadEntered.countDown()
                check(releaseLoad.await(5, TimeUnit.SECONDS)) {
                    "timed out waiting to release the delayed cache-miss load"
                }
                current
            }
        }
        val repository = AndroidPlatformStateRepository(store)
        val executor = Executors.newSingleThreadExecutor()

        try {
            val delayedRead = executor.submit<AndroidPlatformControlStateSnapshot> {
                repository.controlStateSnapshot()
            }
            assertTrue(loadEntered.await(2, TimeUnit.SECONDS))
            store.permissionAction = { _, _, _, _, _ ->
                store.authority = winner
                AndroidPlatformPermissionResultCommitResult.Committed(winner.hostStateVersion)
            }

            repository.commitPermissionResult(
                expectedHostStateVersion = current.hostStateVersion,
                requestCode = 0x5000,
                expectedSessionRef = PERMISSION_REF,
                expectedRequestedUnixMs = NOW - 1,
                granted = true,
            )
            store.loadAction = null
            releaseLoad.countDown()

            val snapshot = delayedRead.get(2, TimeUnit.SECONDS)
            assertEquals(winner.hostStateVersion, snapshot.hostStateVersion)
            assertEquals(winner.preferences, snapshot.preferences)
            assertSame(snapshot, repository.controlStateSnapshot())
            assertEquals(2, store.loadCount)
        } finally {
            store.loadAction = null
            releaseLoad.countDown()
            executor.shutdownNow()
        }
    }

    @Test
    fun `permission Store corruption evicts a cached prewrite Authority`() {
        val current = stoppedAuthority()
        val winner = nextAuthority(current, "en-US")
        val corruption = AndroidPlatformStateStoreCorruptException("permission CAS is corrupt")
        val store = FakeStore(current)
        val repository = AndroidPlatformStateRepository(store)
        repository.controlStateSnapshot()
        store.permissionAction = { _, _, _, _, _ ->
            store.authority = winner
            throw corruption
        }

        val thrown = assertThrows(AndroidPlatformStateStoreCorruptException::class.java) {
            repository.commitPermissionResult(
                expectedHostStateVersion = current.hostStateVersion,
                requestCode = 0x5000,
                expectedSessionRef = PERMISSION_REF,
                expectedRequestedUnixMs = NOW - 1,
                granted = true,
            )
        }

        assertSame(corruption, thrown)
        assertEquals(winner.hostStateVersion, repository.controlStateSnapshot().hostStateVersion)
        assertEquals(winner.preferences, repository.controlStateSnapshot().preferences)
        assertEquals(2, store.loadCount)
    }

    private fun stoppedAuthority(
        version: AndroidHostStateVersion = VERSION,
        cursor: AndroidTunnelSessionCursor = STOPPED_CURSOR,
    ): AndroidPlatformStateAuthority {
        val session = AndroidTunnelSession(
            phase = AndroidTunnelSessionPhase.Stopped,
            ref = cursor.ref,
            revision = cursor.revision,
            config = null,
            configHash = null,
            profileID = null,
            smartRouting = null,
            clashPort = null,
            updatedAt = cursor.updatedUnixMs,
        )
        return AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = version,
                commands = emptyMap(),
                effectHistories = emptyMap(),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
                artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStopped(cursor),
                tunnelPhase = AndroidTunnelSessionPhase.Stopped,
                dedupeFloorUnixMs = NOW - 1_000,
            ),
            tunnelSession = session,
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", true, 1),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = NOW - 1_000,
        )
    }

    private fun nextAuthority(
        current: AndroidPlatformStateAuthority,
        languageTag: String,
    ): AndroidPlatformStateAuthority {
        val preferences = requireNotNull(current.preferences)
        return current.copy(
            host = current.host.copy(
                version = AndroidHostStateVersion(
                    current.hostStateVersion.lineage,
                    current.hostStateVersion.generation + 1,
                ),
            ),
            preferences = preferences.copy(
                languageTag = languageTag,
                generation = preferences.generation + 1,
            ),
        )
    }

    private fun authorityCommit(
        current: AndroidPlatformStateAuthority,
        next: AndroidPlatformStateAuthority,
    ) = AndroidPlatformStateAuthorityCommit(
        expectedHostStateVersion = current.hostStateVersion,
        expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
            current.host.artifactLifecycle,
        ),
        authority = next,
    )

    private fun replayCandidate(current: AndroidPlatformStateAuthority) =
        AndroidHostDurableCasCandidate(
            expectedVersion = current.hostStateVersion,
            expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                current.host.artifactLifecycle,
            ),
            next = current.host,
            nextArtifactReferences = AndroidTunnelArtifactLifecycle.references(
                current.host.artifactLifecycle,
            ),
            mutation = AndroidHostDurableMutationKind.Replay,
            changed = false,
        )

    private fun addGenericHostCommand(
        current: AndroidPlatformStateAuthority,
    ): AndroidHostDurableCasCandidate {
        val ref = commandRef()
        val command = AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = "{}",
            phase = AndroidHostCommandPhase.Dispatched,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = NOW,
            terminalUnixMs = null,
        )
        return AndroidHostDurableAggregatePolicy.reserveAndEnqueue(
            aggregate = current.host,
            command = command,
            firstEffect = AndroidHostDurableEffectSpec(
                effectID = "e1:${"8".repeat(32)}",
                kind = AndroidHostCommandEffectKind.PublishNotification,
            ),
            nowUnixMs = NOW,
        )
    }

    private fun terminalCommand(): AndroidHostCommandRecord {
        val ref = commandRef()
        return AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = "{}",
            phase = AndroidHostCommandPhase.Settled,
            state = AndroidHostCommandState.Committed,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = NOW,
            terminalUnixMs = NOW,
            resultJSON = "{}",
        )
    }

    private fun commandRef() = AndroidHostCommandRef(
        logicalID = "m1:${NOW - 10}:${NOW + 60_000}:${"7".repeat(32)}",
        operation = AndroidHostCommandOperation.UpdateUiPreferences,
        payloadFingerprint = EMPTY_OBJECT_FINGERPRINT,
        createdUnixMs = NOW - 10,
        expiresUnixMs = NOW + 60_000,
    )

    private fun uncertain(message: String) = AndroidPlatformStateStoreWriteUncertainException(
        message,
        IOException(message),
    )

    private class FakeStore(
        @Volatile var authority: AndroidPlatformStateAuthority?,
    ) : AndroidPlatformStateStore {
        var loadCount = 0
        var commitCount = 0
        var permissionCommitCount = 0
        var artifactBytes: ByteArray? = null
        var nextLoadFailure: Throwable? = null
        @Volatile var loadAction: (() -> AndroidPlatformStateAuthority?)? = null
        var lastCommit: AndroidPlatformStateAuthorityCommit? = null
        var commitAction: ((AndroidPlatformStateAuthorityCommit) -> AndroidPlatformStateCommitResult)? = null
        var permissionAction: ((
            AndroidHostStateVersion,
            Int,
            AndroidTunnelSessionRef,
            Long,
            Boolean,
        ) -> AndroidPlatformPermissionResultCommitResult)? = null

        override fun load(): AndroidPlatformStateAuthority? {
            loadCount += 1
            loadAction?.let { return it() }
            nextLoadFailure?.let { failure ->
                nextLoadFailure = null
                throw failure
            }
            return authority
        }

        override fun installIfAbsent(
            initial: AndroidPlatformStateAuthorityInstall,
        ): AndroidPlatformStateInstallResult {
            val existing = authority
            return if (existing == null) {
                authority = initial.authority
                AndroidPlatformStateInstallResult.Installed(initial.authority)
            } else {
                AndroidPlatformStateInstallResult.AlreadyInstalled(existing)
            }
        }

        override fun commit(
            candidate: AndroidPlatformStateAuthorityCommit,
        ): AndroidPlatformStateCommitResult {
            commitCount += 1
            lastCommit = candidate
            commitAction?.let { return it(candidate) }
            val current = authority
                ?: throw AndroidPlatformStateStoreValidationException("authority is absent")
            if (
                current.hostStateVersion != candidate.expectedHostStateVersion ||
                AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle) !=
                candidate.expectedArtifactFence
            ) {
                return AndroidPlatformStateCommitResult.Conflict(current.hostStateVersion)
            }
            authority = candidate.authority
            return AndroidPlatformStateCommitResult.Committed(candidate.authority.hostStateVersion)
        }

        override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? =
            artifactBytes

        override fun commitPermissionResult(
            expectedHostStateVersion: AndroidHostStateVersion,
            requestCode: Int,
            expectedSessionRef: AndroidTunnelSessionRef,
            expectedRequestedUnixMs: Long,
            granted: Boolean,
        ): AndroidPlatformPermissionResultCommitResult {
            permissionCommitCount += 1
            return permissionAction?.invoke(
                expectedHostStateVersion,
                requestCode,
                expectedSessionRef,
                expectedRequestedUnixMs,
                granted,
            ) ?: AndroidPlatformPermissionResultCommitResult.Conflict(
                authority?.hostStateVersion ?: expectedHostStateVersion,
            )
        }

        override fun close() = Unit
    }

    private companion object {
        const val NOW = 1_735_689_600_000L
        const val EMPTY_OBJECT_FINGERPRINT =
            "sha256:44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a"
        val VERSION = AndroidHostStateVersion("h1:${"1".repeat(32)}", 1)
        val STOPPED_CURSOR = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("2".repeat(64), 1),
            revision = 1,
            updatedUnixMs = NOW - 100,
        )
        val ALTERNATE_CURSOR = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("3".repeat(64), 1),
            revision = 1,
            updatedUnixMs = NOW - 100,
        )
        val ARTIFACT_IDENTITY = AndroidTunnelArtifactContentIdentity("4".repeat(64), 3)
        val PERMISSION_REF = AndroidTunnelSessionRef("5".repeat(64), 2)
    }
}
