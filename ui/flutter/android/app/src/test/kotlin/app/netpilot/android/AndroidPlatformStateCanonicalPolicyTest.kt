package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class AndroidPlatformStateCanonicalPolicyTest {
    @Test
    fun `canonical payload and fingerprint are verified before normalized row encoding`() {
        val valid = command(1)
        val nonCanonical = valid.copy(canonicalPayload = "{ \"profile_id\" : \"profile-1\" }")
        val duplicateKey = valid.copy(canonicalPayload = "{\"profile_id\":\"a\",\"profile_id\":\"b\"}")
        val wrongFingerprint = valid.copy(
            ref = valid.ref.copy(payloadFingerprint = "sha256:${"f".repeat(64)}"),
        )

        listOf(nonCanonical, duplicateKey, wrongFingerprint).forEach { invalid ->
            assertInvalid(envelope(commands = mapOf(invalid.ref.logicalID to invalid)))
        }
    }

    @Test
    fun `logical identity timestamps horizon nonce and dedupe floor are exact`() {
        val valid = command(1)
        val timestampMismatch = valid.copy(ref = valid.ref.copy(createdUnixMs = 999))
        val zeroNonce = valid.copy(
            ref = valid.ref.copy(logicalID = "m1:1001:2001:${"0".repeat(32)}"),
            createdUnixMs = 1001,
            updatedUnixMs = 1201,
            terminalUnixMs = 1201,
        )
        val overHorizonExpires = 1001 + AndroidPlatformStateCanonicalPolicy.HOST_COMMAND_RETENTION_MS + 1
        val overHorizon = valid.copy(
            ref = valid.ref.copy(
                logicalID = "m1:1001:$overHorizonExpires:${suffix(1)}",
                createdUnixMs = 1001,
                expiresUnixMs = overHorizonExpires,
            ),
            createdUnixMs = 1001,
            updatedUnixMs = 1201,
            terminalUnixMs = 1201,
        )

        listOf(timestampMismatch, zeroNonce, overHorizon).forEach { invalid ->
            assertInvalid(envelope(commands = mapOf(invalid.ref.logicalID to invalid)))
        }
        assertInvalid(
            envelope(
                commands = mapOf(valid.ref.logicalID to valid),
                dedupeFloor = valid.ref.createdUnixMs,
            ),
        )
    }

    @Test
    fun `phase state terminal result and error form one strict state machine`() {
        val valid = command(1)
        val invalidStates = listOf(
            valid.copy(phase = AndroidHostCommandPhase.Dispatched),
            valid.copy(terminalUnixMs = null),
            valid.copy(updatedUnixMs = valid.updatedUnixMs + 1),
            valid.copy(error = AndroidHostCommandError(AndroidHostCommandErrorCode.Internal, "failed", false)),
            valid.copy(
                state = AndroidHostCommandState.RejectedTerminal,
                resultJSON = valid.resultJSON,
                error = AndroidHostCommandError(AndroidHostCommandErrorCode.Conflict, "conflict", false),
            ),
            valid.copy(
                state = AndroidHostCommandState.Unknown,
                phase = AndroidHostCommandPhase.WaitingExternal,
                terminalUnixMs = null,
                resultJSON = null,
            ),
        )

        invalidStates.forEach { invalid ->
            assertInvalid(envelope(commands = mapOf(invalid.ref.logicalID to invalid)))
        }
    }

    @Test
    fun `reserved Stop waiting-external is retained while other reserved shapes fail closed`() {
        val base = command(7, payload = "{\"reason\":\"user\"}")
        val reservedStop = base.copy(
            ref = base.ref.copy(operation = AndroidHostCommandOperation.StopTunnel),
            phase = AndroidHostCommandPhase.WaitingExternal,
            state = AndroidHostCommandState.Reserved,
            updatedUnixMs = base.createdUnixMs + 1,
            terminalUnixMs = null,
            resultJSON = null,
        )
        val value = envelope(commands = mapOf(reservedStop.ref.logicalID to reservedStop))

        assertEquals(value, AndroidPlatformStateStoreRowCodec.decode(AndroidPlatformStateStoreRowCodec.encode(value)))

        listOf(
            reservedStop.copy(phase = AndroidHostCommandPhase.Preparing),
            reservedStop.copy(ref = reservedStop.ref.copy(operation = AndroidHostCommandOperation.StartTunnel)),
        ).forEach { invalid ->
            assertInvalid(envelope(commands = mapOf(invalid.ref.logicalID to invalid)))
        }
    }

    @Test
    fun `pending permission round trip retains one exact waiting Start owner`() {
        val pending = pendingSession()
        val waiting = waitingStartCommand(pending)
        val value = envelope(
            session = pending,
            permissions = listOf(
                AndroidVpnPermissionRequestRegistration(
                    requestCode = AndroidHostVpnPermissionPolicy.FIRST_REQUEST_CODE,
                    ref = pending.ref,
                    requestedAt = 801,
                ),
            ),
            commands = mapOf(waiting.ref.logicalID to waiting),
        )

        assertEquals(
            value,
            AndroidPlatformStateStoreRowCodec.decode(AndroidPlatformStateStoreRowCodec.encode(value)),
        )
    }

    @Test
    fun `payload result command and permission capacities fail closed`() {
        val oversizedPayload = command(
            1,
            payload = "{\"value\":\"${"x".repeat(AndroidPlatformStateCanonicalPolicy.MAX_CANONICAL_PAYLOAD_BYTES)}\"}",
        )
        val oversizedResult = command(2).copy(
            resultJSON = "{\"value\":\"${"x".repeat(AndroidPlatformStateCanonicalPolicy.MAX_RESULT_BYTES)}\"}",
        )
        listOf(oversizedPayload, oversizedResult).forEach { invalid ->
            assertInvalid(envelope(commands = mapOf(invalid.ref.logicalID to invalid)))
        }

        val tooManyCommands = (1..AndroidPlatformStateCanonicalPolicy.MAX_HOST_COMMAND_RECORDS + 1)
            .associate { index -> command(index).let { it.ref.logicalID to it } }
        assertInvalid(envelope(commands = tooManyCommands))

        val pending = pendingSession()
        val waiting = waitingStartCommand(pending)
        val tooManyPermissions = (0..AndroidPlatformStateCanonicalPolicy.MAX_PERMISSION_REQUESTS).map { index ->
            AndroidVpnPermissionRequestRegistration(
                requestCode = AndroidHostVpnPermissionPolicy.FIRST_REQUEST_CODE + index,
                ref = AndroidTunnelSessionRef(index.toString(16).padStart(64, '1'), 1),
                requestedAt = 1000L + index,
            )
        }
        assertInvalid(
            envelope(
                session = pending,
                permissions = tooManyPermissions,
                commands = mapOf(waiting.ref.logicalID to waiting),
            ),
        )
    }

    private fun assertInvalid(value: AndroidPlatformStateEnvelope) {
        assertThrows(AndroidPlatformStateStoreValidationException::class.java) {
            AndroidPlatformStateStoreRowCodec.encode(value)
        }
    }

    private fun envelope(
        session: AndroidTunnelSession? = null,
        permissions: List<AndroidVpnPermissionRequestRegistration> = emptyList(),
        commands: Map<String, AndroidHostCommandRecord> = emptyMap(),
        dedupeFloor: Long = 0,
    ): AndroidPlatformStateEnvelope = AndroidPlatformStateEnvelope(
        hostStateVersion = AndroidHostStateVersion("h1:${"f".repeat(32)}", 7),
        tunnelSession = session,
        preferences = AndroidPlatformPreferences("zh-CN", true, 3),
        permissionRequests = permissions,
        hostCommands = commands,
        dedupeFloorUnixMs = dedupeFloor,
    )

    private fun command(
        index: Int,
        payload: String = "{\"profile_id\":\"profile-$index\"}",
    ): AndroidHostCommandRecord {
        val created = 1000L + index
        val expires = 2000L + index
        val ref = AndroidHostCommandRef(
            logicalID = "m1:$created:$expires:${suffix(index)}",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = "sha256:${sha256(payload)}",
            createdUnixMs = created,
            expiresUnixMs = expires,
        )
        return AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = payload,
            phase = AndroidHostCommandPhase.Settled,
            state = AndroidHostCommandState.Committed,
            createdUnixMs = created,
            updatedUnixMs = created + 200,
            terminalUnixMs = created + 200,
            targetSession = AndroidTunnelSessionCursor(
                AndroidTunnelSessionRef("a".repeat(64), 1),
                revision = 1,
                updatedUnixMs = created,
            ),
            resultJSON = "{\"accepted\":true}",
        )
    }

    private fun pendingSession(): AndroidTunnelSession {
        val config = "{}"
        val version = AndroidCoreStateVersion("s1:${"c".repeat(32)}", 1)
        return AndroidTunnelSession(
            phase = AndroidTunnelSessionPhase.PendingPermission,
            ref = AndroidTunnelSessionRef("b".repeat(64), 2),
            revision = 1,
            config = config,
            configHash = AndroidTunnelSessionCanonicalPolicy.configHash(config),
            configCoreStateVersion = version,
            profileID = "profile-1",
            smartRouting = true,
            clashPort = 9090,
            updatedAt = 800,
            runtimeApply = AndroidRuntimeApplyOutcome.pending(version),
        )
    }

    private fun waitingStartCommand(session: AndroidTunnelSession): AndroidHostCommandRecord {
        val created = 700L
        val expires = 1700L
        val payload = "{}"
        val ref = AndroidHostCommandRef(
            logicalID = "m1:$created:$expires:${"9".repeat(32)}",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = "sha256:${sha256(payload)}",
            createdUnixMs = created,
            expiresUnixMs = expires,
        )
        return AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = payload,
            phase = AndroidHostCommandPhase.WaitingExternal,
            state = AndroidHostCommandState.Running,
            createdUnixMs = created,
            updatedUnixMs = 800,
            terminalUnixMs = null,
            targetSession = AndroidTunnelSessionCursor(session.ref, session.revision, session.updatedAt),
        )
    }

    private fun suffix(index: Int): String = index.toString(16).padStart(32, '0')

    private fun sha256(value: String): String = MessageDigest.getInstance("SHA-256")
        .digest(value.toByteArray(StandardCharsets.UTF_8))
        .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }
}
