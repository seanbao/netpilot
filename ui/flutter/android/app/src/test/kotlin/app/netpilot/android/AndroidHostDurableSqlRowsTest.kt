package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidHostDurableSqlRowsTest {
    @Test
    fun completeDescriptorsProofPresenceAndLifecycleOwnershipRoundTripExactly() {
        val projection = projection()
        val rows = AndroidHostDurableSqlRowsCodec.encode(projection)
        val decoded = AndroidHostDurableSqlRowsCodec.decode(projection.commands, rows)

        assertEquals(projection, decoded)
        assertEquals(projection.commands.keys.sorted(), rows.effectManifests.map { it.command.logicalID })
        assertEquals(
            rows.effects.sortedWith(compareBy({ it.command.logicalID }, { it.ordinal }, { it.effectID })),
            rows.effects,
        )

        val prepare = rows.effects.single { it.effectID == EFFECT_PREPARE }
        assertTrue(prepare.appliedDescriptor.present)
        assertEquals(ARTIFACT_A.sizeBytes, prepare.appliedDescriptor.contentSizeBytes)
        assertEquals(ARTIFACT_A.smartRouting, prepare.appliedDescriptor.smartRouting)
        assertTrue(prepare.lastProof.desiredDescriptor.present)
        assertEquals(ARTIFACT_B.sizeBytes, prepare.lastProof.desiredDescriptor.contentSizeBytes)
        assertEquals(ARTIFACT_B.smartRouting, prepare.lastProof.desiredDescriptor.smartRouting)

        val unknown = rows.effects.single { it.effectID == EFFECT_RELOAD }
        assertTrue(unknown.lastProof.present)
        assertTrue(unknown.lastProof.detailPresent)
        assertEquals("native owner inspection remained uncertain", unknown.lastProof.detail)
        assertFalse(unknown.lastProof.cleanupCursor.present)

        val cleanup = rows.effects.single { it.effectID == EFFECT_STOP }
        assertTrue(cleanup.lastProof.cleanupCursor.present)
        assertEquals(TARGET.ref.token, cleanup.lastProof.cleanupCursor.token)
        assertFalse(cleanup.lastProof.desiredDescriptor.present)
        assertFalse(cleanup.lastProof.detailPresent)

        val permission = rows.effects.single { it.effectID == EFFECT_PERMISSION }
        assertTrue(permission.lastProof.permissionResultPresent)
        assertEquals(false, permission.lastProof.permissionGranted)

        val ownership = rows.lifecycleOwnership.single()
        assertEquals(APPLY_ID, ownership.executionOwnerLogicalID)
        assertEquals(STOP_WAITER_ID, ownership.reservedStopLogicalID)
        assertEquals(APPLY_ID, ownership.blockingOwnerLogicalID)
        assertEquals(EFFECT_RELOAD, ownership.blockingEffectID)
        assertTrue(ownership.cleanupCursor.present)
        assertEquals(AndroidHostLifecycleWaitReason.UnknownNativeOutcome.wireValue, ownership.waitReason)
    }

    @Test
    fun encodingIsDeterministicAcrossMapInsertionOrders() {
        val original = projection()
        val reversed = AndroidHostDurableSqlProjection(
            commands = original.commands.entries.reversed().associateTo(linkedMapOf()) { it.toPair() },
            effectHistories = original.effectHistories.entries.reversed()
                .associateTo(linkedMapOf()) { (key, value) -> key to value.toList() },
            lifecycleOwnership = original.lifecycleOwnership,
        )

        assertEquals(
            AndroidHostDurableSqlRowsCodec.encode(original),
            AndroidHostDurableSqlRowsCodec.encode(reversed),
        )
    }

    @Test
    fun decodingRetainedHistoryDoesNotRescanEveryManifestForEveryCommand() {
        val original = projection()
        val template = terminalCommand(
            AndroidHostCommandOperation.StopTunnel,
            STOPPED,
            "8",
            AndroidHostCommandState.Committed,
        )
        val retained = (1..512).map { index ->
            template.copy(ref = template.ref.copy(
                logicalID = "m1:${template.ref.createdUnixMs}:${template.ref.expiresUnixMs}:" +
                    index.toString(16).padStart(32, '0'),
            ))
        }
        val projection = original.copy(
            commands = original.commands + retained.associateBy { it.ref.logicalID },
            effectHistories = original.effectHistories + retained.associate {
                it.ref.logicalID to emptyList<AndroidHostCommandEffect>()
            },
        )
        val encoded = AndroidHostDurableSqlRowsCodec.encode(projection)
        var manifestVisits = 0
        val counted = object : AbstractList<AndroidHostDurableSqlEffectManifestRow>() {
            override val size: Int get() = encoded.effectManifests.size
            override fun get(index: Int): AndroidHostDurableSqlEffectManifestRow {
                manifestVisits++
                return encoded.effectManifests[index]
            }
        }

        assertEquals(
            projection,
            AndroidHostDurableSqlRowsCodec.decode(
                projection.commands,
                encoded.copy(effectManifests = counted),
            ),
        )
        // Count input traversal, not wall time: the limit tolerates validation/sorting passes but
        // fails an N-by-N lookup independently of machine speed or profiler overhead.
        assertTrue("manifest rows visited $manifestVisits times", manifestVisits <= counted.size * 16)
    }

    @Test
    fun appendAdmissionRejectsForgedRetainedRowsAndClaimedNewEffect() {
        val retained = terminalCommand(
            AndroidHostCommandOperation.StopTunnel,
            STOPPED,
            "8",
            AndroidHostCommandState.Committed,
        )
        val expectedProjection = AndroidHostDurableSqlProjection(
            commands = mapOf(retained.ref.logicalID to retained),
            effectHistories = mapOf(retained.ref.logicalID to emptyList()),
            lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
        )
        val admitted = runningCommand(AndroidHostCommandOperation.StartTunnel, PENDING, "9")
        val ready = AndroidHostCommandEffectPolicy.ready(
            effectID = "e1:${"9".repeat(32)}",
            commandRef = admitted.ref,
            kind = AndroidHostCommandEffectKind.StartNativeTunnel,
            desiredSession = PENDING,
            desiredArtifact = ARTIFACT_B,
            nowUnixMs = NOW,
        )
        fun candidate(effect: AndroidHostCommandEffect) = AndroidHostDurableSqlProjection(
            commands = expectedProjection.commands + (admitted.ref.logicalID to admitted),
            effectHistories = expectedProjection.effectHistories +
                (admitted.ref.logicalID to listOf(effect)),
            lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(
                AndroidHostLifecycleOwner(admitted, listOf(effect)),
                null,
            ),
        )
        val expectedRows = AndroidHostDurableSqlRowsCodec.encode(expectedProjection)
        val candidateProjection = candidate(ready)
        val candidateRows = AndroidHostDurableSqlRowsCodec.encode(candidateProjection)

        AndroidHostDurableSqlRowsCodec.validateAppendAdmissionDelta(
            command = admitted,
            expectedCommands = expectedProjection.commands,
            candidateCommands = candidateProjection.commands,
            expected = expectedRows,
            candidate = candidateRows,
        )

        val retainedManifestIndex = candidateRows.effectManifests.indexOfFirst {
            it.command.logicalID == retained.ref.logicalID
        }
        val forgedRetainedRows = candidateRows.copy(
            effectManifests = candidateRows.effectManifests.toMutableList().also { manifests ->
                manifests[retainedManifestIndex] = manifests[retainedManifestIndex].copy(
                    effectCount = 1,
                    lastOrdinal = 1,
                )
            },
        )
        assertThrows(AndroidHostDurableSqlRowsException::class.java) {
            AndroidHostDurableSqlRowsCodec.validateAppendAdmissionDelta(
                admitted,
                expectedProjection.commands,
                candidateProjection.commands,
                expectedRows,
                forgedRetainedRows,
            )
        }

        val claimed = claim(ready, "forged-append-worker", NOW + 100).effect
        val claimedProjection = candidate(claimed)
        assertThrows(AndroidHostDurableSqlRowsException::class.java) {
            AndroidHostDurableSqlRowsCodec.validateAppendAdmissionDelta(
                admitted,
                expectedProjection.commands,
                claimedProjection.commands,
                expectedRows,
                AndroidHostDurableSqlRowsCodec.encode(claimedProjection),
            )
        }
    }

    @Test
    fun missingDuplicateOrTruncatedManifestAndEffectRowsFailClosed() {
        val projection = projection()
        val rows = AndroidHostDurableSqlRowsCodec.encode(projection)
        val failures = listOf(
            rows.copy(effectManifests = rows.effectManifests.dropLast(1)),
            rows.copy(effectManifests = rows.effectManifests + rows.effectManifests.last()),
            rows.copy(effectManifests = listOf(rows.effectManifests.first()) + rows.effectManifests.dropLast(1)),
            rows.copy(effects = rows.effects.filterNot { it.effectID == EFFECT_RELOAD }),
            rows.copy(effects = rows.effects + rows.effects.last()),
        )

        failures.forEach { corrupt ->
            assertThrows(AndroidHostDurableSqlRowsException::class.java) {
                AndroidHostDurableSqlRowsCodec.decode(projection.commands, corrupt)
            }
        }
    }

    @Test
    fun descriptorSizeRoutingAndProofDescriptorTamperingFailClosed() {
        val projection = projection()
        val rows = AndroidHostDurableSqlRowsCodec.encode(projection)
        val reloadIndex = rows.effects.indexOfFirst { it.effectID == EFFECT_RELOAD }
        val reload = rows.effects[reloadIndex]
        val prepareIndex = rows.effects.indexOfFirst { it.effectID == EFFECT_PREPARE }
        val prepare = rows.effects[prepareIndex]
        val corruptRows = listOf(
            rows.replaceEffect(
                reloadIndex,
                reload.copy(
                    appliedDescriptor = reload.appliedDescriptor.copy(
                        contentSizeBytes = requireNotNull(reload.appliedDescriptor.contentSizeBytes) + 1,
                    ),
                ),
            ),
            rows.replaceEffect(
                reloadIndex,
                reload.copy(
                    appliedDescriptor = reload.appliedDescriptor.copy(
                        smartRouting = !requireNotNull(reload.appliedDescriptor.smartRouting),
                    ),
                ),
            ),
            rows.replaceEffect(
                prepareIndex,
                prepare.copy(
                    lastProof = prepare.lastProof.copy(
                        desiredDescriptor = prepare.lastProof.desiredDescriptor.copy(present = false),
                    ),
                ),
            ),
        )

        corruptRows.forEach { corrupt ->
            assertThrows(AndroidHostDurableSqlRowsException::class.java) {
                AndroidHostDurableSqlRowsCodec.decode(projection.commands, corrupt)
            }
        }
    }

    @Test
    fun proofCleanupDetailAndPermissionPresenceTamperingFailsClosed() {
        val projection = projection()
        val rows = AndroidHostDurableSqlRowsCodec.encode(projection)
        val unknownIndex = rows.effects.indexOfFirst { it.effectID == EFFECT_RELOAD }
        val unknown = rows.effects[unknownIndex]
        val cleanupIndex = rows.effects.indexOfFirst { it.effectID == EFFECT_STOP }
        val cleanup = rows.effects[cleanupIndex]
        val permissionIndex = rows.effects.indexOfFirst { it.effectID == EFFECT_PERMISSION }
        val permission = rows.effects[permissionIndex]
        val failures = listOf(
            rows.replaceEffect(
                unknownIndex,
                unknown.copy(lastProof = unknown.lastProof.copy(detailPresent = false)),
            ),
            rows.replaceEffect(
                cleanupIndex,
                cleanup.copy(
                    lastProof = cleanup.lastProof.copy(
                        cleanupCursor = cleanup.lastProof.cleanupCursor.copy(present = false),
                    ),
                ),
            ),
            rows.replaceEffect(
                permissionIndex,
                permission.copy(
                    lastProof = permission.lastProof.copy(permissionResultPresent = false),
                ),
            ),
        )

        failures.forEach { corrupt ->
            assertThrows(AndroidHostDurableSqlRowsException::class.java) {
                AndroidHostDurableSqlRowsCodec.decode(projection.commands, corrupt)
            }
        }
    }

    @Test
    fun terminalNativeOwnerObservationRoundTripsAndWrongKnownOwnerFailsClosed() {
        val command = terminalCommand(
            AndroidHostCommandOperation.StartTunnel,
            PENDING,
            "5",
            AndroidHostCommandState.RejectedTerminal,
            AndroidHostCommandError(
                AndroidHostCommandErrorCode.Internal,
                "native start was not applied",
                retryable = false,
            ),
        )
        val ready = AndroidHostCommandEffectPolicy.ready(
            effectID = EFFECT_START_FAILED,
            commandRef = command.ref,
            kind = AndroidHostCommandEffectKind.StartNativeTunnel,
            desiredSession = PENDING,
            desiredArtifact = ARTIFACT_B,
            nowUnixMs = NOW,
        )
        val claimed = claim(ready, "worker-start-failure", NOW + 100)
        val failed = AndroidHostCommandEffectPolicy.settle(
            claimed.effect,
            proof(
                claim = claimed.claim,
                outcome = AndroidHostCommandEffectProofOutcome.FailedTerminal,
                nativeOwnerObservation =
                AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied,
                witness = "native:start-not-applied",
                detail = "native start was not applied",
                observedAt = NOW + 2,
            ),
            NOW + 3,
        ).effect
        val projection = AndroidHostDurableSqlProjection(
            commands = mapOf(command.ref.logicalID to command),
            effectHistories = mapOf(command.ref.logicalID to listOf(failed)),
            lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
        )

        val rows = AndroidHostDurableSqlRowsCodec.encode(projection)
        val row = rows.effects.single()
        assertEquals(
            AndroidHostCommandNativeOwnerObservation.DesiredOwnerNotApplied.wireValue,
            row.lastProof.nativeOwnerObservation,
        )
        assertEquals(projection, AndroidHostDurableSqlRowsCodec.decode(projection.commands, rows))

        val wrongKnownOwner = rows.copy(
            effects = listOf(
                row.copy(
                    lastProof = row.lastProof.copy(
                        nativeOwnerObservation =
                        AndroidHostCommandNativeOwnerObservation.CleanupOwnerRetained.wireValue,
                    ),
                ),
            ),
        )
        assertThrows(AndroidHostDurableSqlRowsException::class.java) {
            AndroidHostDurableSqlRowsCodec.decode(projection.commands, wrongKnownOwner)
        }
    }

    @Test
    fun runtimeLostReadyProofRoundTripsAndMissingDetailFailsClosed() {
        val command = runningCommand(
            AndroidHostCommandOperation.ApplyTunnelPreferences,
            TARGET,
            "7",
        )
        val initial = AndroidHostCommandEffectPolicy.ready(
            effectID = EFFECT_RUNTIME_LOST,
            commandRef = command.ref,
            kind = AndroidHostCommandEffectKind.ReloadNativeTunnel,
            targetSession = TARGET,
            desiredSession = DESIRED,
            desiredArtifact = ARTIFACT_B,
            appliedArtifact = ARTIFACT_A,
            nowUnixMs = NOW,
        )
        val claimed = claim(initial, "worker-runtime-loss", NOW + 100)
        val unknown = AndroidHostCommandEffectPolicy.markUnknown(
            claimed.effect,
            proof(
                claimed.claim,
                AndroidHostCommandEffectProofOutcome.Unknown,
                witness = "native:runtime-uncertain",
                detail = "native Reload outcome is uncertain",
                observedAt = NOW + 2,
            ),
            NOW + 3,
        )
        val runtimeLost = AndroidHostCommandEffectPolicy.resolveUnknown(
            unknown,
            proof(
                claimed.claim,
                AndroidHostCommandEffectProofOutcome.RuntimeLost,
                witness = "native:process-epoch-lost",
                detail = "native owners ended with the previous process",
                observedAt = NOW + 4,
            ).copy(proofID = "p1:${"8".repeat(32)}"),
            NOW + 5,
        ).effect
        val projection = AndroidHostDurableSqlProjection(
            commands = mapOf(command.ref.logicalID to command),
            effectHistories = mapOf(command.ref.logicalID to listOf(runtimeLost)),
            lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(
                AndroidHostLifecycleOwner(command, listOf(runtimeLost)),
                null,
            ),
        )

        val rows = AndroidHostDurableSqlRowsCodec.encode(projection)
        val row = rows.effects.single()
        assertEquals(AndroidHostCommandEffectProofOutcome.RuntimeLost.wireValue, row.lastProof.outcome)
        assertEquals(runtimeLost.lastProof?.detail, row.lastProof.detail)
        assertEquals(projection, AndroidHostDurableSqlRowsCodec.decode(projection.commands, rows))

        assertThrows(AndroidHostDurableSqlRowsException::class.java) {
            AndroidHostDurableSqlRowsCodec.decode(
                projection.commands,
                rows.copy(
                    effects = listOf(
                        row.copy(
                            lastProof = row.lastProof.copy(
                                detailPresent = false,
                                detail = null,
                            ),
                        ),
                    ),
                ),
            )
        }
    }

    @Test
    fun lifecycleSingletonMissingDuplicateAndForgedForeignKeysFailClosed() {
        val projection = projection()
        val rows = AndroidHostDurableSqlRowsCodec.encode(projection)
        val ownership = rows.lifecycleOwnership.single()
        val absentCursor = AndroidHostDurableSqlCursorColumns(false, null, null, null, null)
        val failures = listOf(
            rows.copy(lifecycleOwnership = emptyList()),
            rows.copy(lifecycleOwnership = listOf(ownership, ownership)),
            rows.copy(
                lifecycleOwnership = listOf(ownership.copy(blockingEffectID = EFFECT_STOP)),
            ),
            rows.copy(
                lifecycleOwnership = listOf(ownership.copy(executionOwnerLogicalID = "missing")),
            ),
            rows.copy(
                lifecycleOwnership = listOf(ownership.copy(cleanupCursor = absentCursor)),
            ),
        )

        failures.forEach { corrupt ->
            assertThrows(AndroidHostDurableSqlRowsException::class.java) {
                AndroidHostDurableSqlRowsCodec.decode(projection.commands, corrupt)
            }
        }
    }

    @Test
    fun commandIdentityOrdinalAndDeterministicOrderTamperingFailsClosed() {
        val projection = projection()
        val rows = AndroidHostDurableSqlRowsCodec.encode(projection)
        val first = rows.effects.first()
        val reloadIndex = rows.effects.indexOfFirst { it.effectID == EFFECT_RELOAD }
        val reload = rows.effects[reloadIndex]
        val failures = listOf(
            rows.replaceEffect(
                0,
                first.copy(command = first.command.copy(canonicalPayload = "{\"forged\":true}")),
            ),
            rows.copy(
                effectManifests = rows.effectManifests.toMutableList().also { manifests ->
                    manifests[0] = manifests[0].copy(
                        command = manifests[0].command.copy(operation = "OPERATION_STOP_TUNNEL"),
                    )
                },
            ),
            rows.replaceEffect(reloadIndex, reload.copy(ordinal = 3)),
            rows.copy(effects = rows.effects.reversed()),
        )

        failures.forEach { corrupt ->
            assertThrows(AndroidHostDurableSqlRowsException::class.java) {
                AndroidHostDurableSqlRowsCodec.decode(projection.commands, corrupt)
            }
        }
    }

    @Test
    fun sourceProjectionWithMultipleNonterminalEffectsOrBrokenMapFkIsRejected() {
        val projection = projection()
        val applyHistory = projection.effectHistories.getValue(APPLY_ID)
        val extra = AndroidHostCommandEffectPolicy.ready(
            effectID = EFFECT_EXTRA,
            ordinal = 3,
            commandRef = projection.commands.getValue(APPLY_ID).ref,
            kind = AndroidHostCommandEffectKind.ReloadNativeTunnel,
            targetSession = TARGET,
            desiredSession = DESIRED,
            desiredArtifact = ARTIFACT_B,
            appliedArtifact = ARTIFACT_A,
            nowUnixMs = NOW + 10,
        )
        val multiple = projection.copy(
            effectHistories = projection.effectHistories + (APPLY_ID to (applyHistory + extra)),
            lifecycleOwnership = projection.lifecycleOwnership.copy(
                executionOwner = AndroidHostLifecycleOwner(
                    projection.commands.getValue(APPLY_ID),
                    applyHistory + extra,
                ),
            ),
        )
        assertThrows(AndroidHostDurableSqlRowsException::class.java) {
            AndroidHostDurableSqlRowsCodec.encode(multiple)
        }

        val brokenKey = projection.copy(
            commands = projection.commands - OLD_STOP_ID +
                ("wrong-map-key" to projection.commands.getValue(OLD_STOP_ID)),
        )
        assertThrows(AndroidHostDurableSqlRowsException::class.java) {
            AndroidHostDurableSqlRowsCodec.encode(brokenKey)
        }
    }

    private fun projection(): AndroidHostDurableSqlProjection {
        val apply = runningCommand(AndroidHostCommandOperation.ApplyTunnelPreferences, TARGET, "1")
        val prepared = prepareEffect(apply.ref)
        val reload = unknownReloadEffect(apply.ref, listOf(prepared))
        val stopWaiter = reservedStopCommand(DESIRED, "2")

        val oldStop = terminalCommand(
            AndroidHostCommandOperation.StopTunnel,
            TARGET,
            "3",
            AndroidHostCommandState.Committed,
        )
        val oldStopEffect = stoppedEffect(oldStop.ref)

        val deniedStart = terminalCommand(
            AndroidHostCommandOperation.StartTunnel,
            PENDING,
            "4",
            AndroidHostCommandState.RejectedTerminal,
            AndroidHostCommandError(
                AndroidHostCommandErrorCode.PermissionDenied,
                "VPN permission denied",
                retryable = false,
            ),
        )
        val permission = permissionEffect(deniedStart.ref)

        val commands = linkedMapOf(
            deniedStart.ref.logicalID to deniedStart,
            oldStop.ref.logicalID to oldStop,
            stopWaiter.ref.logicalID to stopWaiter,
            apply.ref.logicalID to apply,
        )
        val histories = linkedMapOf(
            deniedStart.ref.logicalID to listOf(permission),
            oldStop.ref.logicalID to listOf(oldStopEffect),
            stopWaiter.ref.logicalID to emptyList(),
            apply.ref.logicalID to listOf(prepared, reload),
        )
        val owner = AndroidHostLifecycleOwner(apply, histories.getValue(apply.ref.logicalID))
        val waiter = AndroidHostLifecycleReservedStop(
            command = stopWaiter,
            blockingOwnerRef = apply.ref,
            blockingEffectID = reload.effectID,
            cleanupTargetAtReservation = DESIRED,
            reason = AndroidHostLifecycleWaitReason.UnknownNativeOutcome,
        )
        return AndroidHostDurableSqlProjection(
            commands = commands,
            effectHistories = histories,
            lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(owner, waiter),
        )
    }

    private fun prepareEffect(ref: AndroidHostCommandRef): AndroidHostCommandEffect {
        val ready = AndroidHostCommandEffectPolicy.ready(
            effectID = EFFECT_PREPARE,
            commandRef = ref,
            kind = AndroidHostCommandEffectKind.PrepareTunnelPreferencesArtifact,
            targetSession = TARGET,
            appliedArtifact = ARTIFACT_A,
            nowUnixMs = NOW,
        )
        val claim = claim(ready, "worker-core", NOW + 100)
        return AndroidHostCommandEffectPolicy.settle(
            claim.effect,
            proof(
                claim.claim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
                desiredArtifact = ARTIFACT_B,
                witness = "core:artifact:b",
                observedAt = NOW + 2,
            ),
            NOW + 3,
        ).effect
    }

    private fun unknownReloadEffect(
        ref: AndroidHostCommandRef,
        history: List<AndroidHostCommandEffect>,
    ): AndroidHostCommandEffect {
        val ready = AndroidHostCommandEffectPolicy.planNext(
            history = history,
            effectID = EFFECT_RELOAD,
            commandRef = ref,
            kind = AndroidHostCommandEffectKind.ReloadNativeTunnel,
            targetSession = TARGET,
            desiredSession = DESIRED,
            desiredArtifact = ARTIFACT_B,
            appliedArtifact = ARTIFACT_A,
            nowUnixMs = NOW + 4,
        ).nextEffect
        val claim = claim(ready, "worker-native", NOW + 200, NOW + 5)
        return AndroidHostCommandEffectPolicy.markUnknown(
            claim.effect,
            proof(
                claim.claim,
                AndroidHostCommandEffectProofOutcome.Unknown,
                witness = "native:inspection:uncertain",
                detail = "native owner inspection remained uncertain",
                observedAt = NOW + 6,
            ),
            NOW + 7,
        )
    }

    private fun stoppedEffect(ref: AndroidHostCommandRef): AndroidHostCommandEffect {
        val ready = AndroidHostCommandEffectPolicy.ready(
            effectID = EFFECT_STOP,
            commandRef = ref,
            kind = AndroidHostCommandEffectKind.StopNativeTunnel,
            targetSession = TARGET,
            desiredSession = STOPPED,
            appliedArtifact = ARTIFACT_A,
            cleanupTarget = TARGET,
            nowUnixMs = NOW,
        )
        val claim = claim(ready, "worker-stop", NOW + 100)
        return AndroidHostCommandEffectPolicy.settle(
            claim.effect,
            proof(
                claim.claim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
                cleanupTarget = TARGET,
                witness = "native-cleanup:old-stop",
                observedAt = NOW + 2,
            ),
            NOW + 3,
        ).effect
    }

    private fun permissionEffect(ref: AndroidHostCommandRef): AndroidHostCommandEffect {
        val ready = AndroidHostCommandEffectPolicy.ready(
            effectID = EFFECT_PERMISSION,
            commandRef = ref,
            kind = AndroidHostCommandEffectKind.RequestVpnPermission,
            desiredSession = PENDING,
            desiredArtifact = ARTIFACT_B,
            nowUnixMs = NOW,
        )
        val claim = claim(ready, "android-permission", NOW + 100)
        return AndroidHostCommandEffectPolicy.settle(
            claim.effect,
            proof(
                claim.claim,
                AndroidHostCommandEffectProofOutcome.Succeeded,
                permissionGranted = false,
                witness = "android:permission:callback",
                observedAt = NOW + 2,
            ),
            NOW + 3,
        ).effect
    }

    private fun claim(
        effect: AndroidHostCommandEffect,
        owner: String,
        leaseUntil: Long,
        now: Long = NOW + 1,
    ) = AndroidHostCommandEffectPolicy.claim(effect, owner, leaseUntil, now)

    private fun proof(
        claim: AndroidHostCommandEffectClaim,
        outcome: AndroidHostCommandEffectProofOutcome,
        desiredArtifact: AndroidTunnelArtifactDescriptor? = null,
        cleanupTarget: AndroidTunnelSessionCursor? = null,
        permissionGranted: Boolean? = null,
        nativeOwnerObservation: AndroidHostCommandNativeOwnerObservation? = null,
        witness: String,
        detail: String? = null,
        observedAt: Long,
    ) = AndroidHostCommandEffectProof(
        proofID = "p1:${claim.effectID.removePrefix("e1:")}",
        claim = claim,
        outcome = outcome,
        observedUnixMs = observedAt,
        nativeOwnerObservation = nativeOwnerObservation,
        desiredArtifact = desiredArtifact,
        cleanupTarget = cleanupTarget,
        permissionGranted = permissionGranted,
        externalWitnessID = witness,
        detail = detail,
    )

    private fun runningCommand(
        operation: AndroidHostCommandOperation,
        target: AndroidTunnelSessionCursor?,
        nonce: String,
    ): AndroidHostCommandRecord {
        val ref = ref(operation, nonce)
        return AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = "{\"operation\":\"${operation.protoSymbol}\"}",
            phase = AndroidHostCommandPhase.Dispatched,
            state = AndroidHostCommandState.Running,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = NOW,
            terminalUnixMs = null,
            targetSession = target,
        )
    }

    private fun reservedStopCommand(
        target: AndroidTunnelSessionCursor,
        nonce: String,
    ): AndroidHostCommandRecord {
        val ref = ref(AndroidHostCommandOperation.StopTunnel, nonce)
        return AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = "{\"operation\":\"OPERATION_STOP_TUNNEL\"}",
            phase = AndroidHostCommandPhase.WaitingExternal,
            state = AndroidHostCommandState.Reserved,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = NOW,
            terminalUnixMs = null,
            targetSession = target,
        )
    }

    private fun terminalCommand(
        operation: AndroidHostCommandOperation,
        target: AndroidTunnelSessionCursor,
        nonce: String,
        state: AndroidHostCommandState,
        error: AndroidHostCommandError? = null,
    ): AndroidHostCommandRecord {
        val ref = ref(operation, nonce)
        return AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = "{\"operation\":\"${operation.protoSymbol}\"}",
            phase = AndroidHostCommandPhase.Settled,
            state = state,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = NOW + 10,
            terminalUnixMs = NOW + 10,
            targetSession = target,
            resultJSON = "{}".takeIf { state == AndroidHostCommandState.Committed },
            error = error,
        )
    }

    private fun ref(operation: AndroidHostCommandOperation, nonce: String) = AndroidHostCommandRef(
        logicalID = "m1:${NOW - 1_000}:${NOW + 60_000}:${nonce.repeat(32)}",
        operation = operation,
        payloadFingerprint = "sha256:${nonce.repeat(64)}",
        createdUnixMs = NOW - 1_000,
        expiresUnixMs = NOW + 60_000,
    )

    private fun AndroidHostDurableNormalizedSqlRows.replaceEffect(
        index: Int,
        row: AndroidHostDurableSqlEffectRow,
    ) = copy(effects = effects.toMutableList().also { it[index] = row })

    private companion object {
        const val NOW = 1_735_689_600_000L
        const val EFFECT_PREPARE = "e1:11111111111111111111111111111111"
        const val EFFECT_RELOAD = "e1:22222222222222222222222222222222"
        const val EFFECT_STOP = "e1:33333333333333333333333333333333"
        const val EFFECT_PERMISSION = "e1:44444444444444444444444444444444"
        const val EFFECT_EXTRA = "e1:55555555555555555555555555555555"
        const val EFFECT_START_FAILED = "e1:66666666666666666666666666666666"
        const val EFFECT_RUNTIME_LOST = "e1:77777777777777777777777777777777"
        val APPLY_ID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"1".repeat(32)}"
        val STOP_WAITER_ID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"2".repeat(32)}"
        val OLD_STOP_ID = "m1:${NOW - 1_000}:${NOW + 60_000}:${"3".repeat(32)}"
        val TARGET = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("a".repeat(64), 4),
            revision = 9,
            updatedUnixMs = NOW - 100,
        )
        val DESIRED = AndroidTunnelSessionCursor(
            TARGET.ref,
            revision = 10,
            updatedUnixMs = NOW - 50,
        )
        val PENDING = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("b".repeat(64), 5),
            revision = 1,
            updatedUnixMs = NOW - 25,
        )
        val STOPPED = AndroidTunnelSessionCursor(
            AndroidTunnelSessionRef("c".repeat(64), 5),
            revision = 1,
            updatedUnixMs = NOW,
        )
        val ARTIFACT_A = AndroidTunnelArtifactDescriptor(
            content = AndroidTunnelArtifactContentIdentity("d".repeat(64), 1_024),
            provenance = AndroidTunnelArtifactProvenance(
                AndroidCoreStateVersion("s1:${"e".repeat(32)}", 7),
                smartRouting = false,
            ),
        )
        val ARTIFACT_B = AndroidTunnelArtifactDescriptor(
            content = AndroidTunnelArtifactContentIdentity("f".repeat(64), 2_048),
            provenance = AndroidTunnelArtifactProvenance(
                AndroidCoreStateVersion("s1:${"e".repeat(32)}", 8),
                smartRouting = true,
            ),
        )
    }
}
