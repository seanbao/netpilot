package app.netpilot.android

import java.nio.charset.StandardCharsets
import java.security.MessageDigest

/** Two-field, non-authoritative locator allowed to cross the Android Service boundary. */
internal data class AndroidPlatformNativeServiceDispatchTicket(
    val effectID: String,
    val claimDispatchToken: String,
) {
    init {
        if (!EFFECT_ID_PATTERN.matches(effectID)) {
            throw AndroidPlatformNativeServiceDispatchException("native dispatch effect ID is invalid")
        }
        if (!DISPATCH_TOKEN_PATTERN.matches(claimDispatchToken)) {
            throw AndroidPlatformNativeServiceDispatchException("native dispatch token is invalid")
        }
    }

    private companion object {
        val EFFECT_ID_PATTERN = Regex("e1:[0-9a-f]{32}")
        val DISPATCH_TOKEN_PATTERN = Regex("sha256:[0-9a-f]{64}")
    }
}

internal open class AndroidPlatformNativeServiceDispatchException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

/** Deterministic, domain-separated digest of every dimension that makes one claim executable. */
internal object AndroidPlatformNativeServiceDispatchTicketPolicy {
    fun issue(claim: AndroidHostCommandEffectClaim): AndroidPlatformNativeServiceDispatchTicket {
        validateClaimLocator(claim)
        return AndroidPlatformNativeServiceDispatchTicket(
            effectID = claim.effectID,
            claimDispatchToken = calculateToken(claim),
        )
    }

    fun matches(
        ticket: AndroidPlatformNativeServiceDispatchTicket,
        claim: AndroidHostCommandEffectClaim,
    ): Boolean {
        if (ticket.effectID != claim.effectID) return false
        return try {
            validateClaimLocator(claim)
            MessageDigest.isEqual(
                ticket.claimDispatchToken.toByteArray(StandardCharsets.US_ASCII),
                calculateToken(claim).toByteArray(StandardCharsets.US_ASCII),
            )
        } catch (_: Throwable) {
            false
        }
    }

    fun isNativeKind(kind: AndroidHostCommandEffectKind): Boolean = kind in NATIVE_EFFECTS

    private fun calculateToken(claim: AndroidHostCommandEffectClaim): String {
        val fields = listOf(
            TOKEN_DOMAIN,
            claim.effectID,
            claim.commandRef.logicalID,
            claim.commandRef.operation.protoSymbol,
            claim.commandRef.payloadFingerprint,
            claim.commandRef.createdUnixMs.toString(),
            claim.commandRef.expiresUnixMs.toString(),
            claim.kind.wireValue,
            claim.attempt.toString(),
            claim.leaseOwner,
            claim.leaseUntilUnixMs.toString(),
        )
        val canonical = buildString {
            fields.forEach { field ->
                val bytes = field.toByteArray(StandardCharsets.UTF_8)
                append(bytes.size)
                append(':')
                append(field)
            }
        }
        val digest = MessageDigest.getInstance("SHA-256")
            .digest(canonical.toByteArray(StandardCharsets.UTF_8))
            .toLowercaseHex()
        return "sha256:$digest"
    }

    private fun validateClaimLocator(claim: AndroidHostCommandEffectClaim) {
        if (
            claim.kind !in NATIVE_EFFECTS ||
            !EFFECT_ID_PATTERN.matches(claim.effectID) ||
            claim.attempt <= 0 ||
            !LEASE_OWNER_PATTERN.matches(claim.leaseOwner) ||
            claim.leaseUntilUnixMs <= 0
        ) {
            fail("native dispatch claim locator is invalid")
        }
    }

    private fun fail(message: String): Nothing =
        throw AndroidPlatformNativeServiceDispatchException(message)

    private const val TOKEN_DOMAIN = "netpilot-android-native-service-claim-v1"
    private val EFFECT_ID_PATTERN = Regex("e1:[0-9a-f]{32}")
    private val LEASE_OWNER_PATTERN = Regex("[A-Za-z0-9._:-]{1,128}")
    private val NATIVE_EFFECTS = setOf(
        AndroidHostCommandEffectKind.StartNativeTunnel,
        AndroidHostCommandEffectKind.ReloadNativeTunnel,
        AndroidHostCommandEffectKind.RollbackNativeTunnel,
        AndroidHostCommandEffectKind.StopNativeTunnel,
        AndroidHostCommandEffectKind.CleanupSupersededTunnel,
    )
}

/** Pump-side port cannot observe or transport the full claim. */
internal fun interface AndroidPlatformNativeServiceDispatchPort {
    fun dispatch(ticket: AndroidPlatformNativeServiceDispatchTicket)
}

/** Minimal handler installed for native effect kinds in the durable outbox pump. */
internal class AndroidPlatformNativeServiceOutboxHandler(
    private val dispatchPort: AndroidPlatformNativeServiceDispatchPort,
    private val ready: () -> Boolean = { true },
) : AndroidPlatformOutboxClaimHandler {
    override fun isReady(): Boolean = ready()

    override fun handle(claim: AndroidHostCommandEffectClaim, nowUnixMs: Long) {
        if (nowUnixMs <= 0 || nowUnixMs >= claim.leaseUntilUnixMs) {
            fail("native Service dispatch does not hold an active claim lease")
        }
        dispatchPort.dispatch(AndroidPlatformNativeServiceDispatchTicketPolicy.issue(claim))
    }

    private fun fail(message: String): Nothing =
        throw AndroidPlatformNativeServiceDispatchException(message)
}

/** Full process-local capability recovered only after Repository-backed Service admission. */
internal class AndroidPlatformNativeServiceCapability internal constructor(
    val claim: AndroidHostCommandEffectClaim,
    val admittedHostStateVersion: AndroidHostStateVersion,
)

/**
 * Re-authorizes an opaque Service ticket against the current complete platform authority.
 *
 * The ticket is a locator, never authority. Admission re-reads SQLite, uniquely locates the row,
 * reconstructs every claim field, checks lifecycle command ownership and the active lease, then
 * verifies the dispatch digest. The eventual native worker must still re-read this claim before
 * releasing any external side effect, closing the admission-to-execution race.
 */
internal class AndroidPlatformNativeServiceAdmission(
    private val repository: AndroidPlatformStateRepository,
    private val clock: () -> Long,
) {
    fun admit(
        ticket: AndroidPlatformNativeServiceDispatchTicket,
    ): AndroidPlatformNativeServiceCapability {
        val nowUnixMs = clock()
        if (nowUnixMs <= 0) fail("native Service admission clock is invalid")
        val authority = repository.snapshotAuthority()
        if (
            authority.corruptTunnelSnapshot != null ||
            authority.permissionRequests.isNotEmpty()
        ) {
            fail("native Service admission rejects corrupt or permission-pending authority")
        }

        val matches = authority.host.effectHistories.flatMap { (logicalID, history) ->
            history.mapIndexedNotNull { index, effect ->
                LocatedEffect(logicalID, history, index, effect)
                    .takeIf { effect.effectID == ticket.effectID }
            }
        }
        val located = matches.singleOrNull()
            ?: fail("native Service ticket does not uniquely locate one durable effect")
        val effect = located.effect
        AndroidHostCommandEffectPolicy.validateRecord(effect)
        if (
            effect.state != AndroidHostCommandEffectState.Claimed ||
            !AndroidPlatformNativeServiceDispatchTicketPolicy.isNativeKind(effect.kind)
        ) {
            fail("native Service effect is not one active native claim")
        }
        val leaseOwner = effect.leaseOwner
            ?: fail("native Service claim omitted its lease owner")
        val leaseUntilUnixMs = effect.leaseUntilUnixMs
            ?: fail("native Service claim omitted its lease deadline")
        if (
            nowUnixMs < effect.updatedUnixMs ||
            nowUnixMs >= leaseUntilUnixMs
        ) {
            fail("native Service claim lease is stale or expired")
        }

        val command = authority.host.commands[located.logicalID]
            ?.takeIf { it.ref == effect.commandRef }
            ?: fail("native Service effect command is absent or stale")
        val executionOwner = authority.host.lifecycleOwnership.executionOwner
            ?: fail("native Service effect has no lifecycle execution owner")
        if (
            located.logicalID != effect.commandRef.logicalID ||
            command.state != AndroidHostCommandState.Running ||
            command.phase != AndroidHostCommandPhase.Dispatched ||
            executionOwner.command != command ||
            executionOwner.effects != located.history ||
            located.history[located.index] != effect
        ) {
            fail("native Service effect does not own its exact running command")
        }

        val claim = AndroidHostCommandEffectClaim(
            effectID = effect.effectID,
            ordinal = effect.ordinal,
            commandRef = effect.commandRef,
            kind = effect.kind,
            attempt = effect.attempt,
            leaseOwner = leaseOwner,
            leaseUntilUnixMs = leaseUntilUnixMs,
            targetSession = effect.targetSession,
            desiredSession = effect.desiredSession,
            desiredArtifact = effect.desiredArtifact,
            appliedArtifact = effect.appliedArtifact,
            cleanupTarget = effect.cleanupTarget,
        )
        if (!AndroidPlatformNativeServiceDispatchTicketPolicy.matches(ticket, claim)) {
            fail("native Service dispatch token does not bind the current durable claim")
        }
        return AndroidPlatformNativeServiceCapability(claim, authority.host.version)
    }

    private fun fail(message: String): Nothing =
        throw AndroidPlatformNativeServiceDispatchException(message)

    private data class LocatedEffect(
        val logicalID: String,
        val history: List<AndroidHostCommandEffect>,
        val index: Int,
        val effect: AndroidHostCommandEffect,
    )
}
