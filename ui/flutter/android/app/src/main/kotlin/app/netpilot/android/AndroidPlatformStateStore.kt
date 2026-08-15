package app.netpilot.android

/**
 * Model-level durable store for the Android platform authority.
 *
 * Implementations own persistence only. They do not run Android framework, Core, Service, or
 * native effects. A caller that receives [AndroidPlatformStateStoreWriteUncertainException] must
 * call [load] and reconcile the authoritative HostStateVersion before retrying.
 */
internal interface AndroidPlatformStateStore : AutoCloseable {
    fun load(): AndroidPlatformStateAuthority?

    fun installIfAbsent(
        initial: AndroidPlatformStateAuthorityInstall,
    ): AndroidPlatformStateInstallResult

    fun commit(candidate: AndroidPlatformStateAuthorityCommit): AndroidPlatformStateCommitResult

    /**
     * Commits from the exact process-published predecessor when an implementation can safely apply
     * a normalized row delta. The default preserves the complete-CAS contract for lightweight and
     * non-SQLite stores; production SQLite may choose a narrower transaction only after proving
     * that [expectedAuthority] is the candidate's exact predecessor.
     */
    fun commitFromExpectedAuthority(
        expectedAuthority: AndroidPlatformStateAuthority,
        candidate: AndroidPlatformStateAuthorityCommit,
    ): AndroidPlatformStateCommitResult = commit(candidate)

    /** Reads immutable worker bytes only when both hash and size match the durable identity. */
    fun readArtifact(identity: AndroidTunnelArtifactContentIdentity): ByteArray?

    /**
     * O(1) one-shot callback capture. Implementations must update only the exact permission row and
     * meta generation; they must not load, hash, copy, or rewrite the tunnel artifact/command set.
     */
    fun commitPermissionResult(
        expectedHostStateVersion: AndroidHostStateVersion,
        requestCode: Int,
        expectedSessionRef: AndroidTunnelSessionRef,
        expectedRequestedUnixMs: Long,
        granted: Boolean,
    ): AndroidPlatformPermissionResultCommitResult

    override fun close()
}

internal sealed interface AndroidPlatformStateInstallResult {
    data class Installed(
        val state: AndroidPlatformStateAuthority,
    ) : AndroidPlatformStateInstallResult

    /** No write occurred; [state] is the fully decoded exact durable winner. */
    data class AlreadyInstalled(
        val state: AndroidPlatformStateAuthority,
    ) : AndroidPlatformStateInstallResult
}

internal sealed interface AndroidPlatformStateCommitResult {
    data class Committed(
        val hostStateVersion: AndroidHostStateVersion,
    ) : AndroidPlatformStateCommitResult

    /** No write occurred because the compare-and-set witness was stale. */
    data class Conflict(
        val currentHostStateVersion: AndroidHostStateVersion,
    ) : AndroidPlatformStateCommitResult
}

internal sealed interface AndroidPlatformPermissionResultCommitResult {
    data class Committed(
        val hostStateVersion: AndroidHostStateVersion,
    ) : AndroidPlatformPermissionResultCommitResult

    /** The exact same result was already durable; no generation or row changed. */
    data class Replay(
        val hostStateVersion: AndroidHostStateVersion,
    ) : AndroidPlatformPermissionResultCommitResult

    /** No write occurred; this also covers a missing/mismatched durable correlation. */
    data class Conflict(
        val currentHostStateVersion: AndroidHostStateVersion,
    ) : AndroidPlatformPermissionResultCommitResult
}

internal open class AndroidPlatformStateStoreException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

internal class AndroidPlatformStateStoreCorruptException(
    message: String,
    cause: Throwable? = null,
) : AndroidPlatformStateStoreException(message, cause)

internal class AndroidPlatformStateStoreWriteUncertainException(
    message: String,
    cause: Throwable,
) : AndroidPlatformStateStoreException(message, cause)

internal class AndroidPlatformStateStoreValidationException(
    message: String,
    cause: Throwable? = null,
) : AndroidPlatformStateStoreException(message, cause)
