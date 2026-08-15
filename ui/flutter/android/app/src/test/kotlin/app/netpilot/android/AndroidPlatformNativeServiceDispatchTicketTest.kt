package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformNativeServiceDispatchTicketTest {
    @Test
    fun `ticket is deterministic opaque and binds every dispatch authority dimension`() {
        val claim = claim()
        val ticket = AndroidPlatformNativeServiceDispatchTicketPolicy.issue(claim)

        assertEquals(EFFECT_ID, ticket.effectID)
        assertTrue(Regex("sha256:[0-9a-f]{64}").matches(ticket.claimDispatchToken))
        assertEquals(
            "sha256:b4656df2e54895ec91c14daee3a791588468a9020762b612f392ea506283cab6",
            ticket.claimDispatchToken,
        )
        assertEquals(ticket, AndroidPlatformNativeServiceDispatchTicketPolicy.issue(claim.copy()))
        assertTrue(AndroidPlatformNativeServiceDispatchTicketPolicy.matches(ticket, claim))

        val mutations = listOf(
            claim.copy(effectID = "e1:${"f".repeat(32)}"),
            claim.copy(commandRef = claim.commandRef.copy(logicalID = logicalID("b"))),
            claim.copy(commandRef = claim.commandRef.copy(operation = AndroidHostCommandOperation.StopTunnel)),
            claim.copy(commandRef = claim.commandRef.copy(payloadFingerprint = "sha256:${"c".repeat(64)}")),
            claim.copy(commandRef = claim.commandRef.copy(createdUnixMs = claim.commandRef.createdUnixMs + 1)),
            claim.copy(commandRef = claim.commandRef.copy(expiresUnixMs = claim.commandRef.expiresUnixMs + 1)),
            claim.copy(kind = AndroidHostCommandEffectKind.ReloadNativeTunnel),
            claim.copy(attempt = claim.attempt + 1),
            claim.copy(leaseOwner = "native-worker-b"),
            claim.copy(leaseUntilUnixMs = claim.leaseUntilUnixMs + 1),
        )
        mutations.forEach { mutated ->
            assertFalse(mutated.toString(), AndroidPlatformNativeServiceDispatchTicketPolicy.matches(ticket, mutated))
        }

        // Artifact/session payload is deliberately absent from this locator digest and ticket.
        assertTrue(
            AndroidPlatformNativeServiceDispatchTicketPolicy.matches(
                ticket,
                claim.copy(desiredArtifact = DESCRIPTOR.copy(provenance = DESCRIPTOR.provenance.copy(smartRouting = true))),
            ),
        )
        assertEquals(
            setOf("effectID", "claimDispatchToken"),
            AndroidPlatformNativeServiceDispatchTicket::class.java.declaredFields
                .filterNot { it.isSynthetic || java.lang.reflect.Modifier.isStatic(it.modifiers) }
                .mapTo(mutableSetOf()) { it.name },
        )
    }

    @Test
    fun `ticket issuance rejects non-native or malformed claim locators`() {
        assertThrows(AndroidPlatformNativeServiceDispatchException::class.java) {
            AndroidPlatformNativeServiceDispatchTicketPolicy.issue(
                claim().copy(kind = AndroidHostCommandEffectKind.PublishNotification),
            )
        }
        assertThrows(AndroidPlatformNativeServiceDispatchException::class.java) {
            AndroidPlatformNativeServiceDispatchTicketPolicy.issue(claim().copy(attempt = 0))
        }
        assertThrows(AndroidPlatformNativeServiceDispatchException::class.java) {
            AndroidPlatformNativeServiceDispatchTicketPolicy.issue(
                claim().copy(leaseOwner = "owner with spaces"),
            )
        }
        assertThrows(AndroidPlatformNativeServiceDispatchException::class.java) {
            AndroidPlatformNativeServiceDispatchTicket("effect", "sha256:${"a".repeat(64)}")
        }
        assertThrows(AndroidPlatformNativeServiceDispatchException::class.java) {
            AndroidPlatformNativeServiceDispatchTicket(EFFECT_ID, "a".repeat(64))
        }
    }

    @Test
    fun `outbox handler releases only opaque ticket and refuses expired dispatch`() {
        val dispatched = mutableListOf<AndroidPlatformNativeServiceDispatchTicket>()
        val handler = AndroidPlatformNativeServiceOutboxHandler(dispatched::add)
        val claim = claim()

        handler.handle(claim, NOW)

        assertEquals(listOf(AndroidPlatformNativeServiceDispatchTicketPolicy.issue(claim)), dispatched)
        assertTrue(handler.isReady())
        assertThrows(AndroidPlatformNativeServiceDispatchException::class.java) {
            handler.handle(claim, claim.leaseUntilUnixMs)
        }
        assertEquals(1, dispatched.size)
    }

    private fun claim() = AndroidHostCommandEffectClaim(
        effectID = EFFECT_ID,
        ordinal = 2,
        commandRef = AndroidHostCommandRef(
            logicalID = logicalID("a"),
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = "sha256:${"b".repeat(64)}",
            createdUnixMs = NOW - 1_000,
            expiresUnixMs = NOW + 60_000,
        ),
        kind = AndroidHostCommandEffectKind.StartNativeTunnel,
        attempt = 3,
        leaseOwner = "native-worker-a",
        leaseUntilUnixMs = NOW + 5_000,
        targetSession = null,
        desiredSession = DESIRED_CURSOR,
        desiredArtifact = DESCRIPTOR,
        appliedArtifact = null,
        cleanupTarget = null,
    )

    private fun logicalID(nonce: String) =
        "m1:${NOW - 1_000}:${NOW + 60_000}:${nonce.repeat(32)}"

    private companion object {
        const val NOW = 9_000_000L
        const val EFFECT_ID = "e1:11111111111111111111111111111111"
        val DESIRED_CURSOR = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("2".repeat(64), 2),
            1,
            NOW - 10,
        )
        val CONFIG = "{\"mode\":\"rule\"}"
        val CONFIG_BYTES = CONFIG.toByteArray(StandardCharsets.UTF_8)
        val DESCRIPTOR = AndroidTunnelArtifactDescriptor(
            AndroidTunnelArtifactContentIdentity(
                MessageDigest.getInstance("SHA-256")
                    .digest(CONFIG_BYTES)
                    .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) },
                CONFIG_BYTES.size.toLong(),
            ),
            AndroidTunnelArtifactProvenance(
                AndroidCoreStateVersion("s1:${"3".repeat(32)}", 4),
                smartRouting = false,
            ),
        )
    }
}
