package app.netpilot.android

import java.io.File
import java.io.FileOutputStream
import java.io.RandomAccessFile

internal const val ANDROID_ENGINE_RUNTIME_MARKER = "netpilot-engine-runtime.marker"
internal const val ANDROID_LEGACY_ENGINE_FAMILY_MARKER =
    "netpilot-engine-family-mihomo-v1.marker"
private const val ANDROID_ENGINE_RUNTIME_LOCK = ".netpilot-engine-runtime.lock"
private const val ANDROID_ENGINE_RUNTIME_MARKER_FORMAT = "netpilot-android-engine-runtime-v1"
private val ANDROID_ENGINE_RUNTIME_CAPABILITY_ID_PATTERN = Regex("[A-Za-z0-9._-]{1,128}")

/**
 * Durable runtime compatibility identity.
 *
 * The Host capability is the byte-shaping contract between the persisted Android artifact and the
 * installed APK. This marker records the installed runtime, not permission to execute an artifact.
 * The native dispatch boundary reissues artifacts through the current Core/Host compiler.
 */
internal object AndroidEngineRuntimeMigrationIdentity {
    val markerContent: String = markerContent(
        capabilityID = AndroidTunnelArtifactHostExecutionCapabilityProvider.CAPABILITY_ID_NO_REDIR,
        capabilityRevision = AndroidTunnelArtifactHostExecutionCapabilityProvider.REVISION,
    )

    fun markerContent(
        capabilityID: String,
        capabilityRevision: Int,
    ): String {
        require(capabilityID.matches(ANDROID_ENGINE_RUNTIME_CAPABILITY_ID_PATTERN)) {
            "Android engine runtime capability ID is invalid"
        }
        require(capabilityRevision > 0) {
            "Android engine runtime capability revision must be positive"
        }
        return buildString {
            append(ANDROID_ENGINE_RUNTIME_MARKER_FORMAT)
            append('\n')
            append("capability_id=")
            append(capabilityID)
            append('\n')
            append("capability_revision=")
            append(capabilityRevision)
            append('\n')
        }
    }
}

internal enum class AndroidEngineFamilyMigrationDecision {
    KEEP_RUNTIME_IDENTITY,
    UPDATE_RUNTIME_IDENTITY,
}

/** A missing or older marker requires a metadata refresh, never deletion of durable authority. */
internal object AndroidEngineFamilyMigrationPolicy {
    fun decide(markerContent: String?): AndroidEngineFamilyMigrationDecision =
        if (markerContent == AndroidEngineRuntimeMigrationIdentity.markerContent) {
            AndroidEngineFamilyMigrationDecision.KEEP_RUNTIME_IDENTITY
        } else {
            AndroidEngineFamilyMigrationDecision.UPDATE_RUNTIME_IDENTITY
        }
}

/**
 * Records engine-runtime identity, rerun on every Host capability identity change.
 *
 * The Host database contains user preferences, command history and the one-way Core policy adoption
 * witness as well as runtime artifacts. Deleting it separates the two authorities and makes the
 * already-adopted Core impossible to bootstrap. Preserve the database and its SQLite journals on
 * every upgrade. Schema migrations own storage changes; current compiler reissue before native
 * dispatch owns artifact compatibility, including pending Start/Reload/Rollback/Restore work.
 */
internal object AndroidEngineFamilyMigration {
    fun migrate(
        noBackupRoot: File,
    ): AndroidEngineFamilyMigrationDecision = synchronized(this) {
        if (!noBackupRoot.isDirectory && !noBackupRoot.mkdirs()) {
            throw AndroidApplicationStorageUnavailableException(
                "Android no-backup directory is unavailable",
            )
        }
        val lockFile = File(noBackupRoot, ANDROID_ENGINE_RUNTIME_LOCK)
        RandomAccessFile(lockFile, "rw").channel.use { channel ->
            channel.lock().use {
                // Another Android process may have completed migration while this process waited.
                val marker = File(noBackupRoot, ANDROID_ENGINE_RUNTIME_MARKER)
                val markerContent = marker.takeIf(File::isFile)?.readText(Charsets.UTF_8)
                val decision = AndroidEngineFamilyMigrationPolicy.decide(markerContent)
                if (decision == AndroidEngineFamilyMigrationDecision.KEEP_RUNTIME_IDENTITY) {
                    return@synchronized decision
                }

                publishMarker(marker)
                return@synchronized decision
            }
        }
    }

    private fun publishMarker(marker: File) {
        val temporary = File(marker.parentFile, ".${marker.name}.${System.nanoTime()}.tmp")
        try {
            FileOutputStream(temporary).use { output ->
                output.write(
                    AndroidEngineRuntimeMigrationIdentity.markerContent
                        .toByteArray(Charsets.UTF_8),
                )
                output.fd.sync()
            }
            // Atomic replacement keeps the previous identity readable if publication fails.
            if (!temporary.renameTo(marker)) {
                throw AndroidApplicationStorageUnavailableException(
                    "failed to publish Android engine-runtime marker",
                )
            }
        } finally {
            if (temporary.exists()) temporary.delete()
        }
    }
}
