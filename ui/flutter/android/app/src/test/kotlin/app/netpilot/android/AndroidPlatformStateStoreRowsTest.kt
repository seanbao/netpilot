package app.netpilot.android

import java.security.MessageDigest
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class AndroidPlatformStateStoreRowsTest {
    @Test
    fun `active state round trips through normalized rows with exact artifact bytes`() {
        val state = envelope(activeSession(CONFIG))

        val rows = AndroidPlatformStateStoreRowCodec.encode(state)
        val decoded = AndroidPlatformStateStoreRowCodec.decode(rows)

        assertEquals(state, decoded)
        assertEquals(CONFIG_HASH, rows.artifact?.sha256)
        assertArrayEquals(CONFIG.toByteArray(), rows.artifact?.configBytes())
    }

    @Test
    fun `artifact encoding rejects caller supplied config with a forged durable hash`() {
        val forged = envelope(
            activeSession("different config").copy(configHash = CONFIG_HASH),
            generation = 2,
        )

        assertThrows(AndroidPlatformStateStoreValidationException::class.java) {
            AndroidPlatformStateStoreRowCodec.encode(forged)
        }
    }

    @Test
    fun `invalid language control characters fail before SQL`() {
        val invalid = AndroidPlatformStateStoreRowCodec.encode(envelope(activeSession(CONFIG))).copy(
            preferences = AndroidPlatformPreferencesRow("zh\u0000CN", smartRouting = true, generation = 1),
        )

        assertThrows(AndroidPlatformStateStoreCorruptException::class.java) {
            AndroidPlatformStateStoreRowCodec.decode(invalid)
        }
    }

    @Test
    fun `artifact digest size and UTF8 are verified on decode`() {
        val rows = AndroidPlatformStateStoreRowCodec.encode(envelope(activeSession(CONFIG)))
        val corrupt = rows.copy(
            artifact = AndroidPlatformArtifactRow(
                sha256 = CONFIG_HASH,
                sizeBytes = 2,
                config = byteArrayOf(0xc3.toByte(), 0x28),
            ),
        )

        assertThrows(AndroidPlatformStateStoreCorruptException::class.java) {
            AndroidPlatformStateStoreRowCodec.decode(corrupt)
        }
    }

    @Test
    fun `multiple Host commands encode in canonical creation and logical ID order`() {
        val earlier = runningCommand(createdUnixMs = NOW, nonce = "c")
        val tiedFirst = runningCommand(createdUnixMs = NOW + 1, nonce = "a")
        val tiedSecond = runningCommand(createdUnixMs = NOW + 1, nonce = "b")
        val state = envelope(
            activeSession(CONFIG),
            commands = linkedMapOf(
                tiedSecond.ref.logicalID to tiedSecond,
                earlier.ref.logicalID to earlier,
                tiedFirst.ref.logicalID to tiedFirst,
            ),
        )

        val rows = AndroidPlatformStateStoreRowCodec.encode(state)

        assertEquals(
            listOf(earlier.ref.logicalID, tiedFirst.ref.logicalID, tiedSecond.ref.logicalID),
            rows.hostCommands.map(AndroidPlatformHostCommandRow::logicalID),
        )
        assertEquals(state, AndroidPlatformStateStoreRowCodec.decode(rows))
    }

    private fun envelope(
        session: AndroidTunnelSession,
        generation: Long = 1,
        commands: Map<String, AndroidHostCommandRecord> = emptyMap(),
    ): AndroidPlatformStateEnvelope = AndroidPlatformStateEnvelope(
        hostStateVersion = AndroidHostStateVersion(HOST_LINEAGE, generation),
        tunnelSession = session,
        preferences = AndroidPlatformPreferences("zh-CN", smartRouting = true, generation = 1),
        permissionRequests = emptyList(),
        hostCommands = commands,
        dedupeFloorUnixMs = NOW - 1,
    )

    private fun activeSession(config: String): AndroidTunnelSession = AndroidTunnelSession(
        phase = AndroidTunnelSessionPhase.Active,
        ref = AndroidTunnelSessionRef(TOKEN, 1),
        revision = 1,
        config = config,
        configHash = sha256(config),
        configCoreStateVersion = AndroidCoreStateVersion(CORE_LINEAGE, 1),
        profileID = "profile-1",
        smartRouting = true,
        clashPort = 39100,
        updatedAt = NOW,
        runtimeApply = AndroidRuntimeApplyOutcome.pending(AndroidCoreStateVersion(CORE_LINEAGE, 1)),
    )

    private fun runningCommand(
        createdUnixMs: Long = NOW,
        nonce: String = "d",
    ): AndroidHostCommandRecord {
        val expires = createdUnixMs + 60_000
        val payload = "{}"
        return AndroidHostCommandRecord(
            ref = AndroidHostCommandRef(
                logicalID = "m1:$createdUnixMs:$expires:${nonce.repeat(32)}",
                operation = AndroidHostCommandOperation.UpdateUiPreferences,
                payloadFingerprint = "sha256:${sha256(payload)}",
                createdUnixMs = createdUnixMs,
                expiresUnixMs = expires,
            ),
            canonicalPayload = payload,
            phase = AndroidHostCommandPhase.Dispatched,
            state = AndroidHostCommandState.Running,
            createdUnixMs = createdUnixMs,
            updatedUnixMs = createdUnixMs,
            terminalUnixMs = null,
        )
    }

    private fun sha256(value: String): String = MessageDigest.getInstance("SHA-256")
        .digest(value.toByteArray())
        .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }

    private companion object {
        const val NOW = 1_700_000_000_000L
        const val HOST_LINEAGE = "h1:0123456789abcdef0123456789abcdef"
        const val CORE_LINEAGE = "s1:0123456789abcdef0123456789abcdef"
        const val TOKEN = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
        const val CONFIG = "mixed-port: 7890\nmode: rule\n"
        val CONFIG_HASH = sha256Static(CONFIG)

        private fun sha256Static(value: String): String = MessageDigest.getInstance("SHA-256")
            .digest(value.toByteArray())
            .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }
    }
}
