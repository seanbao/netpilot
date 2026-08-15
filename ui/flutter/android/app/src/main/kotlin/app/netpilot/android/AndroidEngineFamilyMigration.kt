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
 * installed APK. Reusing state across a capability revision would let an old active artifact bypass
 * compilation under the new TUN/DNS/runtime contract.
 */
internal object AndroidEngineRuntimeMigrationIdentity {
    val markerContent: String = markerContent(
        capabilityID = AndroidTunnelArtifactHostExecutionCapabilityProvider.CAPABILITY_ID,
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
    KEEP_PLATFORM_STATE,
    RESET_PLATFORM_STATE,
}

/** Pure upgrade policy: only this exact marker authorizes reusing Android Host runtime state. */
internal object AndroidEngineFamilyMigrationPolicy {
    fun decide(markerContent: String?): AndroidEngineFamilyMigrationDecision =
        if (markerContent == AndroidEngineRuntimeMigrationIdentity.markerContent) {
            AndroidEngineFamilyMigrationDecision.KEEP_PLATFORM_STATE
        } else {
            AndroidEngineFamilyMigrationDecision.RESET_PLATFORM_STATE
        }
}

/**
 * Engine-runtime compatibility migration, rerun on every Host capability identity change.
 *
 * Old Android Host state can name a legacy-engine artifact that Mihomo must never resume. Core profile
 * files are outside [noBackupRoot] and deliberately untouched. The marker is published only after
 * the database and both SQLite sidecars have been removed successfully, so a partial failure is
 * retried fail-closed on the next process start.
 */
internal object AndroidEngineFamilyMigration {
    fun migrate(
        noBackupRoot: File,
        databaseName: String = AndroidSqlitePlatformStateStore.DATABASE_NAME,
    ): AndroidEngineFamilyMigrationDecision = synchronized(this) {
        require(noBackupRoot.isDirectory || noBackupRoot.mkdirs()) {
            "Android no-backup directory is unavailable: ${noBackupRoot.absolutePath}"
        }
        val lockFile = File(noBackupRoot, ANDROID_ENGINE_RUNTIME_LOCK)
        RandomAccessFile(lockFile, "rw").channel.use { channel ->
            channel.lock().use {
                // Another Android process may have completed migration while this process waited.
                val marker = File(noBackupRoot, ANDROID_ENGINE_RUNTIME_MARKER)
                val markerContent = marker.takeIf(File::isFile)?.readText(Charsets.UTF_8)
                val decision = AndroidEngineFamilyMigrationPolicy.decide(markerContent)
                if (decision == AndroidEngineFamilyMigrationDecision.KEEP_PLATFORM_STATE) {
                    return@synchronized decision
                }

                listOf(
                    File(noBackupRoot, "$databaseName-wal"),
                    File(noBackupRoot, "$databaseName-shm"),
                    File(noBackupRoot, databaseName),
                ).forEach(::deleteRequired)
                deleteRequired(File(noBackupRoot, ANDROID_LEGACY_ENGINE_FAMILY_MARKER))
                publishMarker(marker)
                return@synchronized decision
            }
        }
    }

    private fun deleteRequired(file: File) {
        check(!file.exists() || file.delete()) {
            "failed to retire incompatible Android Host state: ${file.absolutePath}"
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
            deleteRequired(marker)
            check(temporary.renameTo(marker)) {
                "failed to publish Android engine-runtime marker: ${marker.absolutePath}"
            }
        } finally {
            if (temporary.exists()) temporary.delete()
        }
    }
}
