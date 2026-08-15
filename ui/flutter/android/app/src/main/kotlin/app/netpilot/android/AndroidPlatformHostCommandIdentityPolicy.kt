package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest

/** Deterministic identities and exact successor cursors derived from one durable Host command. */
internal object AndroidPlatformHostCommandIdentityPolicy {
    fun effectID(command: AndroidHostCommandRef, ordinal: Long): String {
        require(ordinal > 0) { "Host effect ordinal must be positive" }
        return "e1:${digest("android-host-effect-v1", "${command.logicalID}:$ordinal").take(32)}"
    }

    fun proofID(
        claim: AndroidHostCommandEffectClaim,
        outcome: AndroidHostCommandEffectProofOutcome,
    ): String = "p1:${digest(
        "android-host-effect-proof-v1",
        "${claim.effectID}:${claim.attempt}:${outcome.wireValue}",
    ).take(32)}"

    /** Stable Store-local proof identity for a lifecycle effect cancelled by durable Stop takeover. */
    fun stopTakeoverCancellationProofID(command: AndroidHostCommandRef): String {
        require(command.operation == AndroidHostCommandOperation.StopTunnel) {
            "Stop takeover proof requires a StopTunnel command"
        }
        return "p1:${digest("android-host-stop-takeover-proof-v1", command.logicalID).take(32)}"
    }

    /** Correlation witness retained with the cancellation proof; it grants no external capability. */
    fun stopTakeoverCancellationWitnessID(command: AndroidHostCommandRef): String {
        require(command.operation == AndroidHostCommandOperation.StopTunnel) {
            "Stop takeover witness requires a StopTunnel command"
        }
        return "host:stop-takeover:${command.logicalID.takeLast(32)}"
    }

    fun startDesiredCursor(
        command: AndroidHostCommandRef,
        current: AndroidTunnelSessionCursor?,
        nowUnixMs: Long,
    ): AndroidTunnelSessionCursor {
        require(command.operation == AndroidHostCommandOperation.StartTunnel) {
            "Start cursor requires a StartTunnel command"
        }
        return replacementCursor("android-host-start-session-v1", command, current, nowUnixMs)
    }

    fun runtimeRecoveryDesiredCursor(
        command: AndroidHostCommandRef,
        current: AndroidTunnelSessionCursor,
        nowUnixMs: Long,
    ): AndroidTunnelSessionCursor {
        require(command.operation == AndroidHostCommandOperation.RestoreNativeRuntime) {
            "Runtime recovery cursor requires an internal RestoreNativeRuntime command"
        }
        return replacementCursor(
            "android-host-native-runtime-restore-session-v1",
            command,
            current,
            nowUnixMs,
        )
    }

    fun coreSnapshotRecoveryDesiredCursor(
        command: AndroidHostCommandRef,
        current: AndroidTunnelSessionCursor,
        nowUnixMs: Long,
    ): AndroidTunnelSessionCursor {
        require(command.operation == AndroidHostCommandOperation.ReconcileCoreRuntimeSnapshot) {
            "Core snapshot recovery cursor requires ReconcileCoreRuntimeSnapshot"
        }
        return replacementCursor(
            "android-host-core-snapshot-runtime-recovery-session-v1",
            command,
            current,
            nowUnixMs,
        )
    }

    fun stoppedSuccessorCursor(
        command: AndroidHostCommandRef,
        current: AndroidTunnelSessionCursor,
        nowUnixMs: Long,
    ): AndroidTunnelSessionCursor = replacementCursor(
        "android-host-stopped-session-v1",
        command,
        current,
        nowUnixMs,
    )

    fun recoverStoppedCursor(
        command: AndroidHostCommandRef,
        current: AndroidTunnelSessionCursor?,
        nowUnixMs: Long,
    ): AndroidTunnelSessionCursor {
        require(command.operation == AndroidHostCommandOperation.RecoverTunnelSession) {
            "Recover cursor requires a RecoverTunnelSession command"
        }
        return replacementCursor(
            "android-host-recovered-session-v1",
            command,
            current,
            nowUnixMs,
        )
    }

    fun reloadDesiredCursor(
        command: AndroidHostCommandRef,
        current: AndroidTunnelSessionCursor,
        nowUnixMs: Long,
    ): AndroidTunnelSessionCursor {
        require(
            command.operation.isReloadOperation()
        ) {
            "Reload cursor requires a durable Reload command"
        }
        require(nowUnixMs > 0) { "Host cursor time must be positive" }
        require(current.revision < Long.MAX_VALUE) { "Host tunnel revision overflows" }
        require(current.updatedUnixMs < Long.MAX_VALUE) { "Host tunnel cursor time overflows" }
        return AndroidTunnelSessionCursor(
            ref = current.ref,
            revision = current.revision + 1,
            updatedUnixMs = maxOf(nowUnixMs, current.updatedUnixMs + 1),
        )
    }

    fun permissionRequestCode(command: AndroidHostCommandRef): Int {
        require(command.operation == AndroidHostCommandOperation.StartTunnel) {
            "VPN permission code requires a StartTunnel command"
        }
        val span = AndroidHostVpnPermissionPolicy.LAST_REQUEST_CODE -
            AndroidHostVpnPermissionPolicy.FIRST_REQUEST_CODE + 1
        val digest = digestBytes("android-host-vpn-permission-v1", command.logicalID)
        var value = 0L
        repeat(4) { index -> value = (value shl 8) or (digest[index].toLong() and 0xff) }
        return AndroidHostVpnPermissionPolicy.FIRST_REQUEST_CODE + (value % span).toInt()
    }

    private fun replacementCursor(
        domain: String,
        command: AndroidHostCommandRef,
        current: AndroidTunnelSessionCursor?,
        nowUnixMs: Long,
    ): AndroidTunnelSessionCursor {
        require(nowUnixMs > 0) { "Host cursor time must be positive" }
        val generation = if (current == null) {
            1L
        } else {
            require(current.ref.generation < Long.MAX_VALUE) { "Host tunnel generation overflows" }
            current.ref.generation + 1
        }
        val updated = if (current == null) {
            nowUnixMs
        } else {
            require(current.updatedUnixMs < Long.MAX_VALUE) { "Host tunnel cursor time overflows" }
            maxOf(nowUnixMs, current.updatedUnixMs + 1)
        }
        val token = digest(domain, command.logicalID)
        require(token != current?.ref?.token) { "Host replacement cursor reused its prior token" }
        return AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef(token, generation),
            revision = 1,
            updatedUnixMs = updated,
        )
    }

    private fun digest(domain: String, value: String): String = digestBytes(domain, value)
        .toLowercaseHex()

    private fun digestBytes(domain: String, value: String): ByteArray = MessageDigest
        .getInstance("SHA-256")
        .digest("$domain\u0000$value".toByteArray(StandardCharsets.UTF_8))
}
