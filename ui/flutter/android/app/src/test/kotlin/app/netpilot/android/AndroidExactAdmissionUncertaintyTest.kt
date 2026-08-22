package app.netpilot.android

import java.io.IOException
import org.junit.Assert.*
import org.junit.Test

/** Repository-only Store fixtures. No SQLite/native/Android execution is claimed here. */
class AndroidExactAdmissionUncertaintyTest {
    @Test
    fun `acknowledged exact admission returns original fence and Ready ticket`() {
        val store = Store(initial())
        val repository = AndroidPlatformStateRepository(store)
        val result = repository.applyExactAdmissionTransition(::plan)
        assertTrue(result.committed)
        assertNotNull(result.postCommitWork)
        assertSame(FENCE, store.lastCandidate?.nativeRuntimeTopologyFence)
        assertEquals(1, store.loads)
        assertEquals(1, store.commits)
    }

    @Test
    fun `uncertain exact admission never reloads adopts or returns a wake even if candidate is durable`() {
        for (persisted in listOf(false, true)) {
            val original = initial()
            val store = Store(original).apply { uncertain = uncertainty(); persistBeforeUncertainty = persisted }
            val publications = mutableListOf<AndroidHostStateVersion>()
            val repository = AndroidPlatformStateRepository(store,
                AndroidPlatformStateAuthorityPublicationObserver { publications += it.hostStateVersion })
            repository.snapshotAuthority()
            var wakes = 0
            val thrown = assertThrows(AndroidPlatformStateStoreWriteUncertainException::class.java) {
                val result = repository.applyExactAdmissionTransition(::plan)
                result.postCommitWork?.let { wakes++ }
            }
            assertSame(store.uncertain, thrown)
            assertEquals(1, store.loads) // Store.load could return the exact candidate, but is not called.
            assertEquals(1, store.commits)
            assertEquals(0, wakes)
            assertEquals(listOf(original.hostStateVersion), publications)
            assertEquals(if (persisted) requireNotNull(store.lastCandidate).authority else original, store.authority)
        }
    }

    @Test
    fun `explicit original query after uncertainty reloads without resubmitting the admission`() {
        val store = Store(initial()).apply { uncertain = uncertainty(); persistBeforeUncertainty = true }
        val repository = AndroidPlatformStateRepository(store)
        assertThrows(AndroidPlatformStateStoreWriteUncertainException::class.java) {
            repository.applyExactAdmissionTransition(::plan)
        }
        val ref = command().ref
        val query = repository.hostCommandQuerySnapshot(ref.logicalID)
        assertEquals(ref, query.command?.ref)
        assertEquals(2, store.loads)
        assertEquals(1, store.commits)
    }

    @Test
    fun `legacy transition still reconciles an exact committed candidate after lost reply`() {
        val store = Store(initial()).apply { uncertain = uncertainty(); persistBeforeUncertainty = true }
        val repository = AndroidPlatformStateRepository(store)
        val result = repository.applyAuthorityTransition(::plan)
        assertTrue(result.committed)
        assertNotNull(result.postCommitWork)
        assertEquals(store.authority, result.authority)
        assertEquals(2, store.loads)
        assertEquals(1, store.commits)
    }

    @Test
    fun `exact entry rejects Replay and omitted native fence before any Store write`() {
        for (replay in listOf(false, true)) {
            val store = Store(initial())
            val repository = AndroidPlatformStateRepository(store)
            assertThrows(AndroidPlatformStateTransactionException::class.java) {
                repository.applyExactAdmissionTransition { current ->
                    if (replay) AndroidPlatformStateAuthorityTransition.Replay(current)
                    else plan(current).let { it.copy(transaction = it.transaction.copy(nativeRuntimeTopologyFence = null)) }
                }
            }
            assertEquals(0, store.commits)
            assertEquals(1, store.loads)
        }
    }

    @Test
    fun `exact entry does not adopt a same candidate returned as a CAS winner`() {
        val store = Store(initial()).apply { conflictWithCandidate = true }
        val repository = AndroidPlatformStateRepository(store)
        var wakes = 0
        assertThrows(AndroidPlatformStateConflictException::class.java) {
            val result = repository.applyExactAdmissionTransition(::plan)
            result.postCommitWork?.let { wakes++ }
        }
        assertEquals(1, store.loads)
        assertEquals(1, store.commits)
        assertEquals(0, wakes)
    }

    private fun plan(current: AndroidPlatformStateAuthority): AndroidPlatformStateAuthorityTransition.Commit {
        val transition = AndroidPlatformStateAuthorityTransitionPolicy.reserveStart(
            current, command(), "e1:${"8".repeat(32)}", NOW,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        return transition.copy(transaction = transition.transaction.copy(nativeRuntimeTopologyFence = FENCE))
    }

    private fun command() = AndroidHostCommandRecord(
        ref = AndroidHostCommandRef("m1:${NOW-10}:${NOW+60_000}:${"7".repeat(32)}",
            AndroidHostCommandOperation.StartTunnel,
            "sha256:44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a",
            NOW-10, NOW+60_000),
        canonicalPayload = "{}", phase = AndroidHostCommandPhase.Preparing,
        state = AndroidHostCommandState.Running, createdUnixMs = NOW-10, updatedUnixMs = NOW-10,
        terminalUnixMs = null, targetSession = CURSOR,
    )

    private fun initial() = AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(AndroidPlatformStateEnvelope(
        hostStateVersion = AndroidHostStateVersion("h1:${"1".repeat(32)}", 1),
        tunnelSession = AndroidTunnelSession(phase = AndroidTunnelSessionPhase.Stopped,
            ref = CURSOR.ref, revision = CURSOR.revision, config = null, configHash = null,
            profileID = null, smartRouting = null, clashPort = null, updatedAt = CURSOR.updatedUnixMs),
        preferences = AndroidPlatformPreferences("zh-CN", false, 1), permissionRequests = emptyList(),
        hostCommands = emptyMap(), dedupeFloorUnixMs = NOW-1_000,
    ))

    private fun uncertainty() = AndroidPlatformStateStoreWriteUncertainException("lost original Store reply", IOException("fixture"))

    private class Store(var authority: AndroidPlatformStateAuthority) : AndroidPlatformStateStore {
        var loads = 0
        var commits = 0
        var uncertain: AndroidPlatformStateStoreWriteUncertainException? = null
        var persistBeforeUncertainty = false
        var conflictWithCandidate = false
        var lastCandidate: AndroidPlatformStateAuthorityCommit? = null
        override fun load(): AndroidPlatformStateAuthority { loads++; return authority }
        override fun installIfAbsent(initial: AndroidPlatformStateAuthorityInstall) = AndroidPlatformStateInstallResult.AlreadyInstalled(authority)
        override fun commit(candidate: AndroidPlatformStateAuthorityCommit): AndroidPlatformStateCommitResult {
            commits++; lastCandidate = candidate
            uncertain?.let { failure ->
                if (persistBeforeUncertainty) authority = candidate.authority
                throw failure
            }
            if (conflictWithCandidate) {
                authority = candidate.authority
                return AndroidPlatformStateCommitResult.Conflict(authority.hostStateVersion)
            }
            check(candidate.expectedHostStateVersion == authority.hostStateVersion)
            check(candidate.nativeRuntimeTopologyFence?.matches(FENCE.state) != false)
            authority = candidate.authority
            return AndroidPlatformStateCommitResult.Committed(authority.hostStateVersion)
        }
        override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? = null
        override fun commitPermissionResult(expectedHostStateVersion: AndroidHostStateVersion, requestCode: Int,
            expectedSessionRef: AndroidTunnelSessionRef, expectedRequestedUnixMs: Long, granted: Boolean) =
            AndroidPlatformPermissionResultCommitResult.Conflict(authority.hostStateVersion)
        override fun close() = Unit
    }

    private companion object {
        const val NOW = 1_800_000_000_000L
        val CURSOR = AndroidTunnelSessionCursor(AndroidTunnelSessionRef("3".repeat(64), 4), 1, NOW-20_000)
        val FENCE = exactNoOwnerNativeRuntimeTopology().fence.let { original ->
            original.copy(state = original.state.copy(processStartedUnixMs = NOW-1_000, updatedUnixMs = NOW-100), observedUnixMs = NOW-50)
        }
    }
}
