package app.netpilot.android

/**
 * Complete normalized row batch for one platform-authority CAS.
 *
 * [base] owns session/preferences/permission/command read models. Host effects/ownership and
 * artifact lifecycle are deliberately separate validated projections.
 */
internal data class AndroidPlatformStateAuthoritySqlRows(
    val base: AndroidPlatformStateRows,
    val host: AndroidHostDurableNormalizedSqlRows,
    val artifactLifecycle: AndroidTunnelArtifactLifecycleSqlRows,
)

internal class AndroidPlatformStateAuthoritySqlRowsException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

internal object AndroidPlatformStateAuthoritySqlRowCodec {
    fun encode(authority: AndroidPlatformStateAuthority): AndroidPlatformStateAuthoritySqlRows =
        guarded("encode") {
            AndroidPlatformStateAuthorityPolicy.validate(authority)
            val lifecycleRows = AndroidTunnelArtifactLifecycleSqlRowCodec.encode(
                authority.host.artifactLifecycle,
            )
            val hostRows = AndroidHostDurableSqlRowsCodec.encode(
                AndroidHostDurableSqlProjection(
                    commands = authority.host.commands,
                    effectHistories = authority.host.effectHistories,
                    lifecycleOwnership = authority.host.lifecycleOwnership,
                ),
            )
            val legacyBase = AndroidPlatformStateStoreRowCodec.encode(authority.envelopeView())
            val exactApplied = authority.host.artifactLifecycle.applied?.artifact?.sha256
            val base = legacyBase.copy(
                meta = legacyBase.meta.copy(
                    dedupeFloorUnixMs = authority.host.dedupeFloorUnixMs,
                    effectHistoryFloorUnixMs = authority.host.effectHistoryFloorUnixMs,
                ),
                session = legacyBase.session?.copy(appliedArtifactSha256 = exactApplied),
            )
            val rows = AndroidPlatformStateAuthoritySqlRows(base, hostRows, lifecycleRows)
            rows
        }

    fun decode(rows: AndroidPlatformStateAuthoritySqlRows): AndroidPlatformStateAuthority =
        guarded("decode") {
            val envelope = AndroidPlatformStateStoreRowCodec.decode(rows.base)
            val artifactLifecycle = AndroidTunnelArtifactLifecycleSqlRowCodec.decode(
                rows.artifactLifecycle,
            )
            val hostProjection = AndroidHostDurableSqlRowsCodec.decode(
                commands = envelope.hostCommands,
                rows = rows.host,
            )
            val host = AndroidHostDurableAggregate(
                version = envelope.hostStateVersion,
                commands = hostProjection.commands,
                effectHistories = hostProjection.effectHistories,
                lifecycleOwnership = hostProjection.lifecycleOwnership,
                artifactLifecycle = artifactLifecycle,
                tunnelPhase = envelope.tunnelSession?.phase,
                dedupeFloorUnixMs = rows.base.meta.dedupeFloorUnixMs,
                effectHistoryFloorUnixMs = rows.base.meta.effectHistoryFloorUnixMs,
            )
            val exactApplied = artifactLifecycle.applied?.artifact?.sha256
            if (rows.base.session?.appliedArtifactSha256 != exactApplied) {
                fail("session applied artifact pin differs from artifact lifecycle")
            }
            AndroidPlatformStateAuthority(
                host = host,
                tunnelSession = envelope.tunnelSession,
                corruptTunnelSnapshot = envelope.corruptTunnelSnapshot,
                preferences = envelope.preferences,
                permissionRequests = envelope.permissionRequests.toList(),
                dedupeFloorUnixMs = envelope.dedupeFloorUnixMs,
            )
        }

    private inline fun <Value> guarded(label: String, block: () -> Value): Value = try {
        block()
    } catch (error: AndroidPlatformStateAuthoritySqlRowsException) {
        throw error
    } catch (error: Exception) {
        throw AndroidPlatformStateAuthoritySqlRowsException(
            "platform authority SQL row $label failed: ${error.message}",
            error,
        )
    }

    private fun fail(message: String): Nothing =
        throw AndroidPlatformStateAuthoritySqlRowsException(message)
}
