package app.netpilot.android

/**
 * Persistence contract for Core artifact preparation.
 *
 * The preparation boundary may compute and return bytes, but it cannot publish a durable external
 * owner. The only persistence step is the complete platform-Authority transaction that stores the
 * artifact bytes and settles the preparation effect together. Keeping this as a sealed contract
 * makes a future externally-persistent preparation mode a compile-time review point instead of an
 * accidental `NotApplied` inference.
 */
internal sealed interface AndroidPlatformPreparationPersistenceContract {
    data object AuthorityCommitOnly : AndroidPlatformPreparationPersistenceContract
}

/**
 * Safe negative observer for preparation work whose contract has no external durable side effect.
 *
 * If the exact retained claim did not settle in the Authority, any computed in-memory bytes have no
 * durable owner and the preparation is authoritatively NotApplied. The nine-kind adapter converts
 * that observation into a proof bound to the complete retained claim. An expired Claimed row still
 * crosses a separate Unknown CAS before this answer can return it to Ready.
 */
internal class AndroidPlatformAuthorityOnlyPreparationObservationPort(
    private val expectedKind: AndroidHostCommandEffectKind,
    private val persistenceContract: AndroidPlatformPreparationPersistenceContract,
) : AndroidPlatformOutboxKindAuthoritativeObservationPort {
    init {
        if (expectedKind !in PREPARATION_KINDS) {
            fail("Authority-only preparation observer received a non-preparation kind")
        }
    }

    override fun observe(
        request: AndroidPlatformOutboxObservationRequest,
    ): AndroidPlatformOutboxAuthoritativeObservation {
        requireExactRetainedEffect(request, expectedKind)
        return when (persistenceContract) {
            AndroidPlatformPreparationPersistenceContract.AuthorityCommitOnly ->
                AndroidPlatformOutboxAuthoritativeObservation.NotApplied(
                    externalWitnessID = buildString {
                        append("authority:preparation-not-applied:")
                        append(request.effect.effectID)
                        append(':')
                        append(request.effect.attempt)
                    },
                )
        }
    }

    private companion object {
        val PREPARATION_KINDS = setOf(
            AndroidHostCommandEffectKind.PrepareStartArtifact,
            AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact,
        )
    }
}

/**
 * Observes only the callback result already committed in the complete platform Authority.
 *
 * Android framework readiness (`VpnService.prepare`) is deliberately not an input: its current
 * value cannot prove the result of the exact historical request. A grant or denial is Applied only
 * when the unique durable registration binds the effect's exact desired session, deterministic
 * request code, and creation/request timestamp. Missing evidence remains Unknown; contradictory
 * evidence is rejected as corrupt rather than guessed.
 */
internal class AndroidPlatformAuthorityVpnPermissionObservationPort :
    AndroidPlatformOutboxKindAuthoritativeObservationPort {
    override fun observe(
        request: AndroidPlatformOutboxObservationRequest,
    ): AndroidPlatformOutboxAuthoritativeObservation {
        val effect = requireExactRetainedEffect(
            request,
            AndroidHostCommandEffectKind.RequestVpnPermission,
        )
        val command = request.authority.host.commands[effect.commandRef.logicalID]
            ?.takeIf { it.ref == effect.commandRef }
            ?: fail("VPN permission observation lost its exact Start command")
        val desired = effect.desiredSession
            ?: fail("VPN permission observation omitted its desired session")
        val desiredArtifact = effect.desiredArtifact
            ?: fail("VPN permission observation omitted its desired artifact")
        val session = request.authority.tunnelSession
            ?: fail("VPN permission observation omitted its pending session")
        val lifecycle = request.authority.host.artifactLifecycle
        val prepared = lifecycle.prepared
        val executionOwner = request.authority.host.lifecycleOwnership.executionOwner
        if (
            command.ref.operation != AndroidHostCommandOperation.StartTunnel ||
            command.state != AndroidHostCommandState.Running ||
            command.phase != AndroidHostCommandPhase.WaitingExternal ||
            command.targetSession != desired ||
            request.authority.host.tunnelPhase != AndroidTunnelSessionPhase.PendingPermission ||
            request.authority.corruptTunnelSnapshot != null ||
            session.phase != AndroidTunnelSessionPhase.PendingPermission ||
            session.authorityCursor() != desired ||
            session.configHash != desiredArtifact.sha256 ||
            session.configCoreStateVersion != desiredArtifact.sourceStateVersion ||
            session.smartRouting != desiredArtifact.smartRouting ||
            lifecycle.phase != AndroidTunnelArtifactLifecyclePhase.Prepared ||
            prepared?.operation != AndroidTunnelArtifactLifecycleOperation.Start ||
            prepared.expectedCursor != effect.targetSession ||
            prepared.artifact != desiredArtifact ||
            executionOwner?.command?.ref != command.ref ||
            executionOwner.effects.singleOrNull { it.effectID == effect.effectID } != effect
        ) {
            fail("VPN permission observation Authority owners contradict the exact effect")
        }

        val registrations = request.authority.permissionRequests
        if (registrations.isEmpty()) {
            return stillUnknown(
                effect,
                "durable VPN permission registration is absent",
            )
        }
        if (registrations.size != 1) {
            fail("VPN permission observation has multiple durable registrations")
        }
        val registration = registrations.single()
        val expectedRequestCode = try {
            AndroidPlatformHostCommandIdentityPolicy.permissionRequestCode(command.ref)
        } catch (failure: RuntimeException) {
            throw AndroidPlatformOutboxAuthoritativeAdapterException(
                "VPN permission observation cannot derive its exact request code",
                failure,
            )
        }
        if (
            registration.ref != desired.ref ||
            registration.requestCode != expectedRequestCode ||
            registration.requestedAt != effect.createdUnixMs ||
            registration.requestedAt > command.ref.expiresUnixMs
        ) {
            fail("VPN permission registration contradicts its exact effect capability")
        }
        val granted = registration.resultGranted ?: return stillUnknown(
            effect,
            "durable VPN permission callback result is not committed",
        )
        return AndroidPlatformOutboxAuthoritativeObservation.Applied(
            externalWitnessID = buildString {
                append("authority:vpn-permission-result:")
                append(effect.effectID)
                append(':')
                append(registration.requestCode)
                append(':')
                append(registration.requestedAt)
            },
            permissionGranted = granted,
        )
    }

    private fun stillUnknown(
        effect: AndroidHostCommandEffect,
        detail: String,
    ) = AndroidPlatformOutboxAuthoritativeObservation.StillUnknown(
        externalWitnessID = "authority:vpn-permission-unknown:${effect.effectID}:${effect.attempt}",
        detail = detail,
    )
}

/** Adds the three Authority-only observers without changing native or notification wiring. */
internal fun AndroidPlatformOutboxAuthoritativeObservationPorts
    .withAuthorityOnlyPreparationAndPermissionObservers():
    AndroidPlatformOutboxAuthoritativeObservationPorts {
    val contract = AndroidPlatformPreparationPersistenceContract.AuthorityCommitOnly
    return copy(
        prepareStartArtifact = AndroidPlatformAuthorityOnlyPreparationObservationPort(
            AndroidHostCommandEffectKind.PrepareStartArtifact,
            contract,
        ),
        prepareTunnelPreferencesArtifact = AndroidPlatformAuthorityOnlyPreparationObservationPort(
            AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact,
            contract,
        ),
        requestVpnPermission = AndroidPlatformAuthorityVpnPermissionObservationPort(),
    )
}

private fun requireExactRetainedEffect(
    request: AndroidPlatformOutboxObservationRequest,
    expectedKind: AndroidHostCommandEffectKind,
): AndroidHostCommandEffect {
    try {
        AndroidPlatformStateAuthorityPolicy.validate(request.authority)
    } catch (failure: RuntimeException) {
        throw AndroidPlatformOutboxAuthoritativeAdapterException(
            "Authority-only observer received an invalid platform Authority",
            failure,
        )
    }
    val effect = request.effect
    if (effect.kind != expectedKind) {
        fail("Authority-only observer received the wrong effect kind")
    }
    val exact = request.authority.host.effectHistories[effect.commandRef.logicalID]
        .orEmpty()
        .filter { retained -> retained.effectID == effect.effectID }
    if (exact.size != 1 || exact.single() != effect) {
        fail("Authority-only observer does not bind the exact retained effect")
    }
    return effect
}

private fun AndroidTunnelSession.authorityCursor() = AndroidTunnelSessionCursor(
    ref = ref,
    revision = revision,
    updatedUnixMs = updatedAt,
)

private fun fail(message: String): Nothing =
    throw AndroidPlatformOutboxAuthoritativeAdapterException(message)
