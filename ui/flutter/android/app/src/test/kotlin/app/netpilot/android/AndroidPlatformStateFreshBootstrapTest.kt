package app.netpilot.android

import java.io.IOException
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformStateFreshBootstrapTest {
    @Test
    fun existingAuthorityWinsBeforeFreshIdentityIsCreated() {
        val installed = authority(HOST_LINEAGE)
        val store = FakeStore(installed).apply {
            onInstall = { error("existing authority must not be reinstalled") }
        }

        val outcome = AndroidPlatformStateBootstrapStateMachine.installIfRequired(
            store = store,
            factory = AndroidPlatformStateBootstrapFactory {
                error("fresh identity must be lazy")
            },
        )

        assertEquals(AndroidPlatformStateBootstrapOutcome.ExistingAuthority(installed), outcome)
        assertEquals(1, store.loadCount)
        assertEquals(0, store.installCount)
    }

    @Test
    fun emptyStoreCreatesAndInstallsOneFreshAuthorityInOrder() {
        val candidate = candidate(HOST_LINEAGE)
        val events = mutableListOf<String>()
        val store = FakeStore(events = events)

        val outcome = AndroidPlatformStateBootstrapStateMachine.installIfRequired(
            store = store,
            factory = AndroidPlatformStateBootstrapFactory {
                events += "fresh-create"
                candidate
            },
        )

        assertEquals(
            AndroidPlatformStateBootstrapOutcome.FreshAuthority(
                candidate.authority,
                AndroidPlatformStateBootstrapProof.InstallCommitted,
            ),
            outcome,
        )
        assertEquals(listOf("load", "fresh-create", "install"), events)
    }

    @Test
    fun exactCandidateInstalledByPeerIsAccepted() {
        val candidate = candidate(HOST_LINEAGE)
        val store = FakeStore().apply {
            onInstall = { AndroidPlatformStateInstallResult.AlreadyInstalled(candidate.authority) }
        }

        val outcome = AndroidPlatformStateBootstrapStateMachine.installIfRequired(
            store,
            AndroidPlatformStateBootstrapFactory { candidate },
        )

        assertEquals(
            AndroidPlatformStateBootstrapOutcome.FreshAuthority(
                candidate.authority,
                AndroidPlatformStateBootstrapProof.ExactCandidateAlreadyInstalled,
            ),
            outcome,
        )
    }

    @Test
    fun differentConcurrentWinnerBecomesTheAuthority() {
        val candidate = candidate(HOST_LINEAGE)
        val winner = authority(OTHER_HOST_LINEAGE)
        val store = FakeStore().apply {
            onInstall = { AndroidPlatformStateInstallResult.AlreadyInstalled(winner) }
        }

        val outcome = AndroidPlatformStateBootstrapStateMachine.installIfRequired(
            store,
            AndroidPlatformStateBootstrapFactory { candidate },
        )

        assertEquals(AndroidPlatformStateBootstrapOutcome.ConcurrentWinner(winner), outcome)
    }

    @Test
    fun uncertainWriteReReadsTheExactDurableCandidate() {
        val candidate = candidate(HOST_LINEAGE)
        val uncertain = uncertainWrite()
        val store = FakeStore().apply {
            onInstall = { install ->
                current = install.authority
                throw uncertain
            }
        }

        val outcome = AndroidPlatformStateBootstrapStateMachine.installIfRequired(
            store,
            AndroidPlatformStateBootstrapFactory { candidate },
        )

        assertEquals(
            AndroidPlatformStateBootstrapOutcome.FreshAuthority(
                candidate.authority,
                AndroidPlatformStateBootstrapProof.ExactCandidateReReadAfterUncertainWrite,
            ),
            outcome,
        )
        assertEquals(2, store.loadCount)
    }

    @Test
    fun uncertainWriteAcceptsACompleteConcurrentWinner() {
        val candidate = candidate(HOST_LINEAGE)
        val winner = authority(OTHER_HOST_LINEAGE)
        val uncertain = uncertainWrite()
        val store = FakeStore().apply {
            onInstall = {
                current = winner
                throw uncertain
            }
        }

        val outcome = AndroidPlatformStateBootstrapStateMachine.installIfRequired(
            store,
            AndroidPlatformStateBootstrapFactory { candidate },
        )

        assertEquals(AndroidPlatformStateBootstrapOutcome.ConcurrentWinner(winner), outcome)
    }

    @Test
    fun uncertainRolledBackWritePreservesTheOriginalFailure() {
        val uncertain = uncertainWrite()
        val store = FakeStore().apply {
            onInstall = { throw uncertain }
        }

        val thrown = assertThrows(AndroidPlatformStateStoreWriteUncertainException::class.java) {
            AndroidPlatformStateBootstrapStateMachine.installIfRequired(
                store,
                AndroidPlatformStateBootstrapFactory { candidate(HOST_LINEAGE) },
            )
        }

        assertSame(uncertain, thrown)
        assertEquals(2, store.loadCount)
    }

    @Test
    fun uncertainReconciliationReadFailureIsSuppressedOnTheOriginalFailure() {
        val uncertain = uncertainWrite()
        val readFailure = IOException("reconciliation read failed")
        val store = FakeStore().apply {
            onLoad = { attempt -> if (attempt == 2) throw readFailure else null }
            onInstall = { throw uncertain }
        }

        val thrown = assertThrows(AndroidPlatformStateStoreWriteUncertainException::class.java) {
            AndroidPlatformStateBootstrapStateMachine.installIfRequired(
                store,
                AndroidPlatformStateBootstrapFactory { candidate(HOST_LINEAGE) },
            )
        }

        assertSame(uncertain, thrown)
        assertEquals(listOf(readFailure), thrown.suppressed.toList())
    }

    @Test
    fun installedResultMustEchoTheExactFreshCandidate() {
        val store = FakeStore().apply {
            onInstall = {
                AndroidPlatformStateInstallResult.Installed(authority(OTHER_HOST_LINEAGE))
            }
        }

        val thrown = assertThrows(AndroidPlatformStateStoreValidationException::class.java) {
            AndroidPlatformStateBootstrapStateMachine.installIfRequired(
                store,
                AndroidPlatformStateBootstrapFactory { candidate(HOST_LINEAGE) },
            )
        }

        assertTrue(thrown.message.orEmpty().contains("exact fresh candidate"))
    }

    @Test
    fun productionFactoryCreatesAnEmptyCanonicalHostWithoutATunnelCursor() {
        val install = AndroidPlatformStateFreshBootstrapFactory(
            clock = { NOW },
            lineageFactory = { HOST_LINEAGE },
        ).create()
        val authority = install.authority

        assertEquals(AndroidHostStateVersion(HOST_LINEAGE, 1), authority.hostStateVersion)
        assertNull(authority.tunnelSession)
        assertNull(authority.corruptTunnelSnapshot)
        assertEquals(
            AndroidPlatformPreferences(
                AndroidPlatformStateFreshBootstrapFactory.DEFAULT_LANGUAGE_TAG,
                AndroidPlatformStateFreshBootstrapFactory.DEFAULT_SMART_ROUTING,
                1,
            ),
            authority.preferences,
        )
        assertTrue(authority.permissionRequests.isEmpty())
        assertTrue(authority.host.commands.isEmpty())
        assertTrue(authority.host.effectHistories.isEmpty())
        assertEquals(NOW - AndroidPlatformStateCanonicalPolicy.HOST_COMMAND_RETENTION_MS, authority.dedupeFloorUnixMs)
    }

    @Test
    fun productionFactoryRejectsInvalidClockAndLineage() {
        val invalidClock = assertThrows(AndroidPlatformStateStoreValidationException::class.java) {
            AndroidPlatformStateFreshBootstrapFactory(
                clock = { 0 },
                lineageFactory = { HOST_LINEAGE },
            ).create()
        }
        assertTrue(invalidClock.message.orEmpty().contains("clock must be positive"))

        val invalidLineage = assertThrows(AndroidPlatformStateStoreValidationException::class.java) {
            AndroidPlatformStateFreshBootstrapFactory(
                clock = { NOW },
                lineageFactory = { "not-a-lineage" },
            ).create()
        }
        assertTrue(invalidLineage.message.orEmpty().contains("fresh platform-state authority is invalid"))
    }

    private class FakeStore(
        initial: AndroidPlatformStateAuthority? = null,
        private val events: MutableList<String> = mutableListOf(),
    ) : AndroidPlatformStateStore {
        var current: AndroidPlatformStateAuthority? = initial
        var loadCount = 0
            private set
        var installCount = 0
            private set
        var onLoad: (Int) -> AndroidPlatformStateAuthority? = { current }
        var onInstall: (AndroidPlatformStateAuthorityInstall) -> AndroidPlatformStateInstallResult = { install ->
            current = install.authority
            AndroidPlatformStateInstallResult.Installed(install.authority)
        }

        override fun load(): AndroidPlatformStateAuthority? {
            loadCount += 1
            events += "load"
            return onLoad(loadCount)
        }

        override fun installIfAbsent(
            initial: AndroidPlatformStateAuthorityInstall,
        ): AndroidPlatformStateInstallResult {
            installCount += 1
            events += "install"
            return onInstall(initial)
        }

        override fun commit(
            candidate: AndroidPlatformStateAuthorityCommit,
        ): AndroidPlatformStateCommitResult = error("not used")

        override fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray? =
            error("not used")

        override fun commitPermissionResult(
            expectedHostStateVersion: AndroidHostStateVersion,
            requestCode: Int,
            expectedSessionRef: AndroidTunnelSessionRef,
            expectedRequestedUnixMs: Long,
            granted: Boolean,
        ): AndroidPlatformPermissionResultCommitResult = error("not used")

        override fun close() = Unit
    }

    private fun candidate(lineage: String) =
        AndroidPlatformStateAuthorityInstall(authority(lineage))

    private fun authority(lineage: String): AndroidPlatformStateAuthority =
        AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
            AndroidPlatformStateEnvelope(
                hostStateVersion = AndroidHostStateVersion(lineage, 1),
                tunnelSession = null,
                preferences = AndroidPlatformPreferences("zh", smartRouting = true, generation = 1),
                permissionRequests = emptyList(),
                hostCommands = emptyMap(),
                dedupeFloorUnixMs = NOW,
            ),
        )

    private fun uncertainWrite() = AndroidPlatformStateStoreWriteUncertainException(
        "install outcome uncertain",
        IOException("fsync failed"),
    )

    private companion object {
        const val NOW = 1_700_000_000_000L
        const val HOST_LINEAGE = "h1:0123456789abcdef0123456789abcdef"
        const val OTHER_HOST_LINEAGE = "h1:abcdef0123456789abcdef0123456789"
    }
}
