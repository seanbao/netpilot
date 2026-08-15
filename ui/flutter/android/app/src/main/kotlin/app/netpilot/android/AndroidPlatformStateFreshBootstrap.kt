package app.netpilot.android

import java.security.SecureRandom

/** Creates the one canonical authority used when SQLite has never been installed. */
internal fun interface AndroidPlatformStateBootstrapFactory {
    fun create(): AndroidPlatformStateAuthorityInstall
}

internal enum class AndroidPlatformStateBootstrapProof {
    /** installIfAbsent returned Installed normally. */
    InstallCommitted,

    /** Another installer made this process's exact fresh candidate durable. */
    ExactCandidateAlreadyInstalled,

    /** An uncertain install was reconciled by re-reading the exact candidate from SQLite. */
    ExactCandidateReReadAfterUncertainWrite,
}

/** Terminal result of the first-authority decision. */
internal sealed interface AndroidPlatformStateBootstrapOutcome {
    val state: AndroidPlatformStateAuthority

    /** SQLite already contained an installed authority; the fresh factory was not consulted. */
    data class ExistingAuthority(
        override val state: AndroidPlatformStateAuthority,
    ) : AndroidPlatformStateBootstrapOutcome

    /** The exact fresh candidate is durable. */
    data class FreshAuthority(
        override val state: AndroidPlatformStateAuthority,
        val proof: AndroidPlatformStateBootstrapProof,
    ) : AndroidPlatformStateBootstrapOutcome

    /** A different complete authority won the concurrent first-install race. */
    data class ConcurrentWinner(
        override val state: AndroidPlatformStateAuthority,
    ) : AndroidPlatformStateBootstrapOutcome
}

/**
 * Framework-free first-install state machine for the process-owned SQLite store.
 *
 * Ordering is part of the durability contract:
 * 1. Read SQLite before creating random identity.
 * 2. Create a fresh candidate only when no authority is installed.
 * 3. Validate that a successful install echoes the exact proposed authority.
 * 4. Re-read SQLite after an uncertain write and preserve the original failure when no durable
 *    winner can be proven.
 */
internal object AndroidPlatformStateBootstrapStateMachine {
    fun installIfRequired(
        store: AndroidPlatformStateStore,
        factory: AndroidPlatformStateBootstrapFactory,
    ): AndroidPlatformStateBootstrapOutcome {
        store.load()?.let { installed ->
            return AndroidPlatformStateBootstrapOutcome.ExistingAuthority(installed)
        }

        val candidate = factory.create()
        return try {
            when (val result = store.installIfAbsent(candidate)) {
                is AndroidPlatformStateInstallResult.Installed -> {
                    requireExactCandidate(candidate, result.state)
                    fresh(candidate, AndroidPlatformStateBootstrapProof.InstallCommitted)
                }

                is AndroidPlatformStateInstallResult.AlreadyInstalled -> {
                    if (result.state == candidate.authority) {
                        fresh(
                            candidate,
                            AndroidPlatformStateBootstrapProof.ExactCandidateAlreadyInstalled,
                        )
                    } else {
                        AndroidPlatformStateBootstrapOutcome.ConcurrentWinner(result.state)
                    }
                }
            }
        } catch (uncertain: AndroidPlatformStateStoreWriteUncertainException) {
            reconcileUncertain(store, candidate, uncertain)
        }
    }

    private fun reconcileUncertain(
        store: AndroidPlatformStateStore,
        candidate: AndroidPlatformStateAuthorityInstall,
        uncertain: AndroidPlatformStateStoreWriteUncertainException,
    ): AndroidPlatformStateBootstrapOutcome {
        val durable = try {
            store.load()
        } catch (readFailure: Throwable) {
            if (readFailure !== uncertain) uncertain.addSuppressed(readFailure)
            throw uncertain
        }
        return when {
            durable == candidate.authority -> fresh(
                candidate,
                AndroidPlatformStateBootstrapProof.ExactCandidateReReadAfterUncertainWrite,
            )

            durable != null -> AndroidPlatformStateBootstrapOutcome.ConcurrentWinner(durable)
            else -> throw uncertain
        }
    }

    private fun requireExactCandidate(
        candidate: AndroidPlatformStateAuthorityInstall,
        installed: AndroidPlatformStateAuthority,
    ) {
        if (installed != candidate.authority) {
            throw AndroidPlatformStateStoreValidationException(
                "SQLite install returned a state different from the exact fresh candidate",
            )
        }
    }

    private fun fresh(
        candidate: AndroidPlatformStateAuthorityInstall,
        proof: AndroidPlatformStateBootstrapProof,
    ) = AndroidPlatformStateBootstrapOutcome.FreshAuthority(
        state = candidate.authority,
        proof = proof,
    )
}

/** Production factory for a truly empty Android host, with no fabricated tunnel cursor. */
internal class AndroidPlatformStateFreshBootstrapFactory(
    private val clock: () -> Long = System::currentTimeMillis,
    private val lineageFactory: () -> String =
        AndroidSqlitePlatformStateFreshIdentity::newHostLineage,
) : AndroidPlatformStateBootstrapFactory {
    override fun create(): AndroidPlatformStateAuthorityInstall {
        val now = invokeFactory("fresh bootstrap clock", clock)
        if (now <= 0) {
            throw AndroidPlatformStateStoreValidationException(
                "fresh bootstrap clock must be positive",
            )
        }
        val lineage = invokeFactory("fresh bootstrap lineage", lineageFactory)
        val envelope = try {
            AndroidPlatformStateEnvelope(
                hostStateVersion = AndroidHostStateVersion(lineage, FIRST_GENERATION),
                tunnelSession = null,
                corruptTunnelSnapshot = null,
                preferences = AndroidPlatformPreferences(
                    languageTag = DEFAULT_LANGUAGE_TAG,
                    smartRouting = DEFAULT_SMART_ROUTING,
                    generation = FIRST_GENERATION,
                ),
                permissionRequests = emptyList(),
                hostCommands = emptyMap(),
                dedupeFloorUnixMs = dedupeFloor(now),
            )
        } catch (error: AndroidPlatformStateStoreValidationException) {
            throw error
        } catch (error: Exception) {
            throw AndroidPlatformStateStoreValidationException(
                "fresh platform-state authority is invalid: ${error.message}",
                error,
            )
        }
        return AndroidPlatformStateAuthorityInstall(
            AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(envelope),
        )
    }

    private fun dedupeFloor(now: Long): Long {
        val retention = AndroidPlatformStateCanonicalPolicy.HOST_COMMAND_RETENTION_MS
        return if (now <= retention) 1 else now - retention
    }

    private fun <Value> invokeFactory(name: String, factory: () -> Value): Value = try {
        factory()
    } catch (error: Exception) {
        throw AndroidPlatformStateStoreValidationException("$name factory failed", error)
    }

    companion object {
        const val DEFAULT_LANGUAGE_TAG = "zh"
        const val DEFAULT_SMART_ROUTING = true
        private const val FIRST_GENERATION = 1L
    }
}

private object AndroidSqlitePlatformStateFreshIdentity {
    private val secureRandom = SecureRandom()

    fun newHostLineage(): String = "h1:${randomHex(16)}"

    @Synchronized
    private fun randomHex(byteCount: Int): String {
        val bytes = ByteArray(byteCount)
        secureRandom.nextBytes(bytes)
        return bytes.toLowercaseHex()
    }
}
