package app.netpilot.android

import android.app.Notification
import java.security.MessageDigest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformNotificationReceiptTest {
    @Test
    fun serviceNotificationSettingsCreateOneBadgelessChannelAndUseImmediateDisplayFromApi31() {
        for (sdk in listOf(24, 26, 30, 31, 36)) {
            val badges = mutableListOf<Boolean>()
            val settings = AndroidVpnNotificationSettings(sdk) { badges.add(it) }
            repeat(3) { settings.ensureChannel() }
            assertEquals(if (sdk >= 26) listOf(false) else emptyList(), badges)
            assertEquals(Notification.CATEGORY_SERVICE, settings.category)
            assertTrue(settings.onlyAlertOnce)
            assertEquals(if (sdk >= 31) Notification.FOREGROUND_SERVICE_IMMEDIATE else null, settings.foregroundBehavior)
        }
    }

    @Test
    fun `persisted applied session after process death needs its exact live owner before the tile is active`() {
        val authority = activeBaseline()
        val expected = checkNotNull(authority.tunnelSession).ref
        val cold = AndroidQuickSettingsTileActionSnapshot.from(authority) { false }
        assertEquals(AndroidQuickSettingsTilePhase.NeedsAttention, cold.phase)
        assertNull(cold.stopTarget)
        val live = AndroidQuickSettingsTileActionSnapshot.from(authority) { it == expected }
        assertEquals(AndroidQuickSettingsTilePhase.On, live.phase)
        assertEquals(AndroidVpnNotificationStopTarget.active(authority), live.stopTarget)
    }

    @Test
    fun `ordinary refresh suppresses only the same visible receipt and live action tokens`() {
        val stamp = AndroidPlatformNotificationReceiptPolicy.stamp(unknownScenario().publicationRequest)
        val desired = AndroidVpnNotificationPresentation(
            "VPN", "Connected", "vpn", "open", "Disconnect", "one-shot", stamp.stopTarget?.value, stamp,
        )
        var posts = 0
        repeat(20) { publishChangedVpnNotification(desired, { desired.copy() }) { posts++ } }
        assertEquals(0, posts)
        val stale = listOf(null, desired.copy(text = "Starting"), desired.copy(stop = "consumed"),
            desired.copy(stopTarget = null), desired.copy(stopLabel = "断开"), desired.copy(stamp = null),
            desired.copy(stamp = stamp.copy(preferencesGeneration = stamp.preferencesGeneration + 1)))
        for (previous in stale) publishChangedVpnNotification(desired, { previous }) { posts++ }
        publishChangedVpnNotification(desired, { error("readback unavailable") }) { posts++ }
        assertEquals(stale.size + 1, posts)
    }

    @Test
    fun `request and receipt bind exact claim preference Host version and rendered content`() {
        val scenario = unknownScenario()
        val request = scenario.publicationRequest
        val stamp = AndroidPlatformNotificationReceiptPolicy.stamp(request)

        assertEquals(scenario.claim.effectID, request.effectID)
        assertEquals(AndroidHostCommandEffectPolicy.claimFingerprint(scenario.claim), request.claimFingerprint)
        assertEquals(8, request.preferencesGeneration)
        assertEquals(scenario.claimedAuthority.host.version, request.hostStateVersion)
        assertTrue(request.content is AndroidPlatformNotificationContent.Active)
        assertEquals(AndroidPlatformNotificationReceiptPolicy.contentHash(request.content), request.contentHash)
        assertEquals(request.effectID, stamp.effectID)
        assertEquals(request.claimFingerprint, stamp.claimFingerprint)
        assertEquals(request.preferencesGeneration, stamp.preferencesGeneration)
        assertEquals(request.hostStateVersion, stamp.hostStateVersion)
        assertEquals(request.contentHash, stamp.contentHash)
        assertEquals(
            AndroidVpnNotificationStopTarget.active(scenario.claimedAuthority),
            request.stopTarget,
        )
        assertEquals(request.stopTarget, stamp.stopTarget)
    }

    @Test
    fun `only an active non-corrupt Authority derives a notification Stop target`() {
        val active = unknownScenario().publicationRequest
        val noActive = unknownScenario(activeTunnel = false).publicationRequest
        val corrupt = unknownScenario(activeTunnel = false, corrupt = true).publicationRequest

        assertEquals(
            AndroidVpnNotificationStopTarget.active(unknownScenario().claimedAuthority),
            active.stopTarget,
        )
        assertTrue(active.content is AndroidPlatformNotificationContent.Active)
        assertNull(noActive.stopTarget)
        assertEquals(AndroidPlatformNotificationContent.NoActive, noActive.content)
        assertNull(corrupt.stopTarget)
        assertEquals(AndroidPlatformNotificationContent.NoActive, corrupt.content)
        assertTrue(corrupt.corrupt)
    }

    @Test
    fun `notification receipt hash changes when its immutable Stop target changes`() {
        val request = unknownScenario().publicationRequest
        val original = AndroidPlatformNotificationReceiptPolicy.stamp(request)
        val replacementTarget = AndroidVpnNotificationStopTarget.derive(
            request.hostStateVersion.lineage,
            AndroidTunnelSessionRef("8".repeat(64), 2),
        )

        assertNotEquals(original.stopTarget, replacementTarget)
        assertNotEquals(
            AndroidPlatformNotificationReceiptPolicy.receiptHash(original),
            AndroidPlatformNotificationReceiptPolicy.receiptHash(
                original.copy(stopTarget = replacementTarget),
            ),
        )
    }

    @Test
    fun `active receipt requires the stamped Stop action to be present`() {
        val request = unknownScenario().publicationRequest
        val expectedReceipt = AndroidPlatformNotificationReceiptPolicy.receiptHash(
            AndroidPlatformNotificationReceiptPolicy.stamp(request),
        )

        val observation = AndroidPlatformNotificationReceiptPolicy.observe(
            expectedReceipt,
            NOTIFICATION_ID,
            listOf(snapshot(request).copy(stopActionPresent = false)),
        )

        assertTrue(observation is AndroidPlatformActiveNotificationObservation.Mismatch)
        assertTrue(
            (observation as AndroidPlatformActiveNotificationObservation.Mismatch)
                .detail.contains("Stop action"),
        )
    }

    @Test
    fun `active receipt rejects an action whose PendingIntent identity differs from its stamp`() {
        val request = unknownScenario().publicationRequest
        val expectedReceipt = AndroidPlatformNotificationReceiptPolicy.receiptHash(
            AndroidPlatformNotificationReceiptPolicy.stamp(request),
        )

        val observation = AndroidPlatformNotificationReceiptPolicy.observe(
            expectedReceipt,
            NOTIFICATION_ID,
            listOf(
                snapshot(request).copy(
                    stopActionPresent = true,
                    stopActionMatchesStamp = false,
                ),
            ),
        )

        assertTrue(observation is AndroidPlatformActiveNotificationObservation.Mismatch)
        assertTrue(
            (observation as AndroidPlatformActiveNotificationObservation.Mismatch)
                .detail.contains("Stop action"),
        )
    }

    @Test
    fun `notify throw and wrong readback are uncertain while exact readback succeeds`() {
        val request = unknownScenario().publicationRequest
        val expectedReceipt = AndroidPlatformNotificationReceiptPolicy.receiptHash(
            AndroidPlatformNotificationReceiptPolicy.stamp(request),
        )
        var snapshot: AndroidPlatformActiveNotificationSnapshot? = null
        val exact = AndroidPlatformNotificationFrameworkPublisher(
            notificationsEnabled = { true },
            buildNotification = { it },
            notify = { published -> snapshot = snapshot(published) },
            observe = { receipt ->
                AndroidPlatformNotificationReceiptPolicy.observe(
                    receipt,
                    NOTIFICATION_ID,
                    listOfNotNull(snapshot),
                )
            },
        ).publish(request)

        assertEquals(
            AndroidPlatformNotificationPublicationResult.Refreshed(
                AndroidPlatformNotificationReceiptPolicy.exactWitness(expectedReceipt),
            ),
            exact,
        )

        val thrown = AndroidPlatformNotificationFrameworkPublisher(
            notificationsEnabled = { true },
            buildNotification = { it },
            notify = { error("notification manager died") },
            observe = { error("must not query after thrown notify") },
        ).publish(request)
        assertTrue(thrown is AndroidPlatformNotificationPublicationResult.OutcomeUncertain)
        assertTrue(
            (thrown as AndroidPlatformNotificationPublicationResult.OutcomeUncertain)
                .detail.contains("notification manager died"),
        )

        val wrongContent = snapshot(request).copy(body = "tampered")
        val mismatched = AndroidPlatformNotificationFrameworkPublisher(
            notificationsEnabled = { true },
            buildNotification = { it },
            notify = {},
            observe = { receipt ->
                AndroidPlatformNotificationReceiptPolicy.observe(
                    receipt,
                    NOTIFICATION_ID,
                    listOf(wrongContent),
                )
            },
            postDispatchObservationDelaysMs = emptyList(),
        ).publish(request)
        assertTrue(mismatched is AndroidPlatformNotificationPublicationResult.OutcomeUncertain)
    }

    @Test
    fun `post-dispatch readback retries observation only until the exact receipt is visible`() {
        val request = unknownScenario().publicationRequest
        val expectedReceipt = AndroidPlatformNotificationReceiptPolicy.receiptHash(
            AndroidPlatformNotificationReceiptPolicy.stamp(request),
        )
        val observations = ArrayDeque<AndroidPlatformActiveNotificationObservation>(
            listOf(
                AndroidPlatformActiveNotificationObservation.Absent,
                AndroidPlatformActiveNotificationObservation.Mismatch("stale framework record"),
                AndroidPlatformActiveNotificationObservation.Exact(expectedReceipt),
            ),
        )
        val pauses = mutableListOf<Long>()
        var notifyCalls = 0

        val result = AndroidPlatformNotificationFrameworkPublisher(
            notificationsEnabled = { true },
            buildNotification = { it },
            notify = { notifyCalls += 1 },
            observe = { observations.removeFirst() },
            postDispatchObservationDelaysMs = listOf(7L, 11L, 13L),
            pause = { pauses += it },
        ).publish(request)

        assertEquals(
            AndroidPlatformNotificationPublicationResult.Refreshed(
                AndroidPlatformNotificationReceiptPolicy.exactWitness(expectedReceipt),
            ),
            result,
        )
        assertEquals(1, notifyCalls)
        assertEquals(listOf(7L, 11L), pauses)
        assertTrue(observations.isEmpty())
    }

    @Test
    fun `exhausted post-dispatch readback stays uncertain and never dispatches twice`() {
        val request = unknownScenario().publicationRequest
        val pauses = mutableListOf<Long>()
        var notifyCalls = 0
        var observationCalls = 0

        val result = AndroidPlatformNotificationFrameworkPublisher(
            notificationsEnabled = { true },
            buildNotification = { it },
            notify = { notifyCalls += 1 },
            observe = {
                observationCalls += 1
                AndroidPlatformActiveNotificationObservation.Absent
            },
            postDispatchObservationDelaysMs = listOf(5L, 9L),
            pause = { pauses += it },
        ).publish(request)

        assertTrue(result is AndroidPlatformNotificationPublicationResult.OutcomeUncertain)
        assertEquals(1, notifyCalls)
        assertEquals(3, observationCalls)
        assertEquals(listOf(5L, 9L), pauses)
    }

    @Test
    fun `post-dispatch observation interruption remains uncertain without another dispatch`() {
        val request = unknownScenario().publicationRequest
        var notifyCalls = 0
        var observationCalls = 0

        val result = AndroidPlatformNotificationFrameworkPublisher(
            notificationsEnabled = { true },
            buildNotification = { it },
            notify = { notifyCalls += 1 },
            observe = {
                observationCalls += 1
                AndroidPlatformActiveNotificationObservation.Absent
            },
            postDispatchObservationDelaysMs = listOf(1L),
            pause = { throw IllegalStateException("scheduler unavailable") },
        ).publish(request)

        assertTrue(result is AndroidPlatformNotificationPublicationResult.OutcomeUncertain)
        assertTrue(
            (result as AndroidPlatformNotificationPublicationResult.OutcomeUncertain)
                .detail.contains("scheduler unavailable"),
        )
        assertEquals(1, notifyCalls)
        assertEquals(1, observationCalls)
    }

    @Test
    fun `stable notification denial plus exact absence settles without an infinite retry`() {
        val request = unknownScenario().publicationRequest
        var notifyCalls = 0
        val result = AndroidPlatformNotificationFrameworkPublisher(
            notificationsEnabled = { false },
            buildNotification = { error("disabled path must not build") },
            notify = { notifyCalls += 1 },
            observe = { AndroidPlatformActiveNotificationObservation.Absent },
        ).publish(request)

        assertTrue(result is AndroidPlatformNotificationPublicationResult.NoActive)
        assertEquals(0, notifyCalls)
    }

    @Test
    fun `no Service cannot turn an active publication into a false no-op success`() {
        val active = unknownScenario().publicationRequest
        val noActive = active.copy(
            content = AndroidPlatformNotificationContent.NoActive,
            contentHash = AndroidPlatformNotificationReceiptPolicy.contentHash(
                AndroidPlatformNotificationContent.NoActive,
            ),
            stopTarget = null,
        )
        val coordinator = AndroidPlatformActiveNotificationPublicationCoordinator<Any>(
            currentService = { null },
            publishByService = { _, _ -> error("no owner") },
            observeWithoutService = { AndroidPlatformActiveNotificationObservation.Absent },
        )

        assertTrue(
            coordinator.publish(active) is
                AndroidPlatformNotificationPublicationResult.RejectedBeforeDispatch,
        )
        assertTrue(
            coordinator.publish(noActive) is
                AndroidPlatformNotificationPublicationResult.NoActive,
        )
    }

    @Test
    fun `Service replacement during publication is fail-closed`() {
        val request = unknownScenario().publicationRequest
        val first = Any()
        var owner: Any? = first
        val coordinator = AndroidPlatformActiveNotificationPublicationCoordinator(
            currentService = { owner },
            publishByService = { _, exact ->
                owner = Any()
                val receipt = AndroidPlatformNotificationReceiptPolicy.receiptHash(
                    AndroidPlatformNotificationReceiptPolicy.stamp(exact),
                )
                AndroidPlatformNotificationPublicationResult.Refreshed(
                    AndroidPlatformNotificationReceiptPolicy.exactWitness(receipt),
                )
            },
            observeWithoutService = { error("owner was present") },
        )

        val result = coordinator.publish(request)

        assertTrue(result is AndroidPlatformNotificationPublicationResult.OutcomeUncertain)
    }

    @Test
    fun `process restart Unknown resolves exact receipt and rejects wrong stamp or content`() {
        val scenario = unknownScenario()
        val exactSnapshot = snapshot(scenario.publicationRequest)
        val exact = observeUnknown(scenario, listOf(exactSnapshot))
        assertTrue(exact is AndroidPlatformOutboxAuthoritativeObservation.Applied)

        val wrongStamp = exactSnapshot.copy(
            stamp = requireNotNull(exactSnapshot.stamp).copy(
                hostStateVersion = AndroidHostStateVersion(
                    "h1:${"f".repeat(32)}",
                    exactSnapshot.stamp.hostStateVersion.generation,
                ),
            ),
        )
        assertTrue(
            observeUnknown(scenario, listOf(wrongStamp)) is
                AndroidPlatformOutboxAuthoritativeObservation.StillUnknown,
        )
        assertTrue(
            observeUnknown(scenario, listOf(exactSnapshot.copy(body = "wrong"))) is
                AndroidPlatformOutboxAuthoritativeObservation.StillUnknown,
        )
        val staleKnownLanguage = exactSnapshot.copy(
            title = nativeNotificationText("zh-CN", NativeNotificationText.RUNNING_TITLE),
            body = nativeNotificationText("zh-CN", NativeNotificationText.RUNNING_BODY),
            stamp = requireNotNull(exactSnapshot.stamp).copy(
                contentHash = AndroidPlatformNotificationReceiptPolicy.contentHash(
                    AndroidPlatformNotificationContent.Active(
                        nativeNotificationText("zh-CN", NativeNotificationText.RUNNING_TITLE),
                        nativeNotificationText("zh-CN", NativeNotificationText.RUNNING_BODY),
                    ),
                ),
            ),
        )
        assertTrue(
            observeUnknown(scenario, listOf(staleKnownLanguage)) is
                AndroidPlatformOutboxAuthoritativeObservation.StillUnknown,
        )
    }

    @Test
    fun `authoritative observer rejects a receipt targeting another current tunnel generation`() {
        val scenario = unknownScenario()
        val exact = snapshot(scenario.publicationRequest)
        val foreignTarget = AndroidVpnNotificationStopTarget.derive(
            scenario.unknownAuthority.host.version.lineage,
            AndroidTunnelSessionRef("9".repeat(64), 2),
        )
        val mismatched = exact.copy(
            stamp = requireNotNull(exact.stamp).copy(stopTarget = foreignTarget),
        )

        val result = observeUnknown(scenario, listOf(mismatched))

        assertTrue(result is AndroidPlatformOutboxAuthoritativeObservation.StillUnknown)
        assertTrue(
            (result as AndroidPlatformOutboxAuthoritativeObservation.StillUnknown)
                .detail.contains("Stop target does not match the current tunnel generation"),
        )
    }

    @Test
    fun `absence is Applied no-op and later valid preference receipt covers older Unknown`() {
        val old = unknownScenario()
        assertTrue(
            observeUnknown(old, emptyList()) is AndroidPlatformOutboxAuthoritativeObservation.Applied,
        )

        val newer = addCoveringPreferenceEffect(old)
        val newerSnapshot = snapshot(newer.publicationRequest)
        val result = observeUnknown(newer.oldScenario, listOf(newerSnapshot))

        assertTrue(result is AndroidPlatformOutboxAuthoritativeObservation.Applied)
        assertTrue(
            (result as AndroidPlatformOutboxAuthoritativeObservation.Applied)
                .externalWitnessID.contains(":covered:"),
        )
    }

    @Test
    fun `receipt-preserving running refresh remains authoritative after publish crash window`() {
        val scenario = unknownScenario()
        val original = snapshot(scenario.publicationRequest)
        val upgradedContent = AndroidPlatformNotificationContent.Active(
            nativeNotificationText("en", NativeNotificationText.RUNNING_TITLE),
            nativeNotificationText("en", NativeNotificationText.ROUTING_UPDATED_BODY),
        )
        val upgradedStamp = requireNotNull(original.stamp).copy(
            contentHash = AndroidPlatformNotificationReceiptPolicy.contentHash(upgradedContent),
        )
        val upgraded = original.copy(
            title = upgradedContent.title,
            body = upgradedContent.body,
            stamp = upgradedStamp,
        )

        assertNotEquals(
            AndroidPlatformNotificationReceiptPolicy.selfConsistentReceiptHash(original),
            AndroidPlatformNotificationReceiptPolicy.selfConsistentReceiptHash(upgraded),
        )
        assertTrue(
            observeUnknown(scenario, listOf(upgraded)) is
                AndroidPlatformOutboxAuthoritativeObservation.Applied,
        )
    }

    @Test
    fun `no-active crash is covered when a later durable Service start adopts the retained claim`() {
        val noActive = unknownScenario(activeTunnel = false)
        assertEquals(
            AndroidPlatformNotificationContent.NoActive,
            noActive.publicationRequest.content,
        )
        assertNull(noActive.publicationRequest.stopTarget)
        val scenario = noActive.copy(
            unknownAuthority = withActiveTunnel(noActive.unknownAuthority),
        )
        val starting = AndroidPlatformNotificationContent.Active(
            nativeNotificationText("en", NativeNotificationText.STARTING_TITLE),
            nativeNotificationText("en", NativeNotificationText.STARTING_BODY),
        )
        val adopted = requireNotNull(
            AndroidPlatformNotificationReceiptPolicy.adoptableRetainedStamp(
                authority = scenario.unknownAuthority,
                content = starting,
            ),
        )
        val started = AndroidPlatformActiveNotificationSnapshot(
            notificationID = NOTIFICATION_ID,
            title = starting.title,
            body = starting.body,
            stopActionPresent = true,
            stamp = adopted,
            stopActionMatchesStamp = true,
        )

        assertTrue(
            observeUnknown(scenario, listOf(started)) is
                AndroidPlatformOutboxAuthoritativeObservation.Applied,
        )
    }

    private fun observeUnknown(
        scenario: Scenario,
        snapshots: List<AndroidPlatformActiveNotificationSnapshot>,
    ): AndroidPlatformOutboxAuthoritativeObservation =
        AndroidPlatformPublishNotificationAuthoritativeObservationPort(
            notificationID = NOTIFICATION_ID,
            activeNotifications = AndroidPlatformActiveNotificationSnapshotPort { snapshots },
        ).observe(
            AndroidPlatformOutboxObservationRequest(
                authority = scenario.unknownAuthority,
                effect = scenario.unknownAuthority.effect(scenario.claim.effectID),
                reason = AndroidPlatformOutboxObservationReason.ResolveUnknown,
                nowUnixMs = NOW + 1_000,
            ),
        )

    private fun snapshot(
        request: AndroidPlatformPublishNotificationRequest,
    ): AndroidPlatformActiveNotificationSnapshot {
        val content = request.content as AndroidPlatformNotificationContent.Active
        return AndroidPlatformActiveNotificationSnapshot(
            notificationID = NOTIFICATION_ID,
            title = content.title,
            body = content.body,
            stopActionPresent = true,
            stamp = AndroidPlatformNotificationReceiptPolicy.stamp(request),
            stopActionMatchesStamp = true,
        )
    }

    private fun unknownScenario(
        activeTunnel: Boolean = true,
        corrupt: Boolean = false,
    ): Scenario {
        require(!activeTunnel || !corrupt)
        val baseline = if (activeTunnel) activeBaseline() else {
            AndroidPlatformStateAuthorityPolicy.fromBootstrapEnvelope(
                AndroidPlatformStateEnvelope(
                    hostStateVersion = VERSION,
                    tunnelSession = null,
                    corruptTunnelSnapshot = if (corrupt) {
                        AndroidCorruptTunnelSnapshot("a".repeat(64), 17)
                    } else {
                        null
                    },
                    preferences = AndroidPlatformPreferences("zh-CN", true, 7),
                    permissionRequests = emptyList(),
                    hostCommands = emptyMap(),
                    dedupeFloorUnixMs = 1,
                ),
            )
        }
        val command = updateCommand(
            nonce = "1".repeat(32),
            expectedGeneration = 7,
            languageTag = "en",
            createdUnixMs = NOW - 2_000,
        )
        val reserved = AndroidPlatformPreferencesAuthorityTransitionPolicy.updateUiPreferences(
            current = baseline,
            command = command,
            expectedHostStateVersion = baseline.host.version,
            expectedPreferencesGeneration = 7,
            newLanguageTag = "en",
            smartRouting = true,
            publishEffectID = FIRST_EFFECT_ID,
            nowUnixMs = NOW - 1_900,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        val ready = reserved.transaction.authority
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = ready.host,
            effectID = FIRST_EFFECT_ID,
            leaseOwner = LEASE_OWNER,
            leaseUntilUnixMs = NOW,
            nowUnixMs = NOW - 1_000,
        )
        val claimedAuthority = ready.copy(host = claimed.next)
        val claim = requireNotNull(claimed.claim)
        val publicationRequest = AndroidPlatformNotificationReceiptPolicy.request(
            claimedAuthority,
            claim,
        )
        val proof = AndroidHostCommandEffectProof(
            proofID = AndroidPlatformHostCommandIdentityPolicy.proofID(
                claim,
                AndroidHostCommandEffectProofOutcome.Unknown,
            ),
            claim = claim,
            outcome = AndroidHostCommandEffectProofOutcome.Unknown,
            observedUnixMs = NOW,
            externalWitnessID = AndroidPlatformNotificationReceiptPolicy.exactWitness(
                AndroidPlatformNotificationReceiptPolicy.receiptHash(
                    AndroidPlatformNotificationReceiptPolicy.stamp(publicationRequest),
                ),
            ),
            detail = "notification outcome uncertain",
        )
        val unknown = AndroidHostDurableAggregatePolicy.expireEffectToUnknown(
            aggregate = claimedAuthority.host,
            effectID = FIRST_EFFECT_ID,
            proof = proof,
            nowUnixMs = NOW,
        )
        return Scenario(
            claimedAuthority = claimedAuthority,
            unknownAuthority = claimedAuthority.copy(host = unknown.next),
            claim = claim,
            publicationRequest = publicationRequest,
        )
    }

    private fun withActiveTunnel(
        authority: AndroidPlatformStateAuthority,
    ): AndroidPlatformStateAuthority {
        val active = activeBaseline()
        return authority.copy(
            host = authority.host.copy(
                artifactLifecycle = active.host.artifactLifecycle,
                tunnelPhase = AndroidTunnelSessionPhase.Active,
            ),
            tunnelSession = active.tunnelSession,
            corruptTunnelSnapshot = null,
        )
    }

    private fun activeBaseline(): AndroidPlatformStateAuthority {
        val session = activeSession()
        val config = requireNotNull(session.config)
        val source = requireNotNull(session.configCoreStateVersion)
        val descriptor = AndroidTunnelArtifactDescriptor(
            content = AndroidTunnelArtifactContentIdentity(
                sha256 = requireNotNull(session.configHash),
                sizeBytes = config.toByteArray().size.toLong(),
            ),
            provenance = AndroidTunnelArtifactProvenance(
                sourceStateVersion = source,
                smartRouting = requireNotNull(session.smartRouting),
            ),
        )
        return AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = VERSION,
                commands = emptyMap(),
                effectHistories = emptyMap(),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
                artifactLifecycle = AndroidTunnelArtifactLifecycle.restoreStable(
                    AndroidTunnelArtifactOwner(
                        sessionCursor = AndroidTunnelSessionCursor(
                            ref = session.ref,
                            revision = session.revision,
                            updatedUnixMs = session.updatedAt,
                        ),
                        artifact = descriptor,
                    ),
                ),
                tunnelPhase = AndroidTunnelSessionPhase.Active,
                dedupeFloorUnixMs = 1,
            ),
            tunnelSession = session,
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", true, 7),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 1,
        )
    }

    private fun addCoveringPreferenceEffect(old: Scenario): CoveringScenario {
        val current = old.unknownAuthority
        val command = updateCommand(
            nonce = "2".repeat(32),
            expectedGeneration = 8,
            languageTag = "zh-CN",
            createdUnixMs = NOW + 10,
        )
        val reserved = AndroidPlatformPreferencesAuthorityTransitionPolicy.updateUiPreferences(
            current = current,
            command = command,
            expectedHostStateVersion = current.host.version,
            expectedPreferencesGeneration = 8,
            newLanguageTag = "zh-CN",
            smartRouting = true,
            publishEffectID = SECOND_EFFECT_ID,
            nowUnixMs = NOW + 20,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        val ready = reserved.transaction.authority
        val claimed = AndroidHostDurableAggregatePolicy.claimEffect(
            aggregate = ready.host,
            effectID = SECOND_EFFECT_ID,
            leaseOwner = LEASE_OWNER,
            leaseUntilUnixMs = NOW + 10_000,
            nowUnixMs = NOW + 30,
        )
        val authority = ready.copy(host = claimed.next)
        val request = AndroidPlatformNotificationReceiptPolicy.request(
            authority,
            requireNotNull(claimed.claim),
        )
        return CoveringScenario(
            oldScenario = old.copy(unknownAuthority = authority),
            publicationRequest = request,
        )
    }

    private fun updateCommand(
        nonce: String,
        expectedGeneration: Long,
        languageTag: String,
        createdUnixMs: Long,
    ): AndroidHostCommandRecord {
        val payload = "{\"expected_generation\":$expectedGeneration,\"language_tag\":\"$languageTag\"}"
        val expires = createdUnixMs + 120_000
        return AndroidHostCommandRecord(
            ref = AndroidHostCommandRef(
                logicalID = "m1:$createdUnixMs:$expires:$nonce",
                operation = AndroidHostCommandOperation.UpdateUiPreferences,
                payloadFingerprint = "sha256:${sha256(payload)}",
                createdUnixMs = createdUnixMs,
                expiresUnixMs = expires,
            ),
            canonicalPayload = payload,
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = createdUnixMs,
            updatedUnixMs = createdUnixMs,
            terminalUnixMs = null,
        )
    }

    private fun activeSession(): AndroidTunnelSession {
        val config = "mixed-port: 7890\nmode: rule\n"
        val coreVersion = AndroidCoreStateVersion("s1:${"4".repeat(32)}", 1)
        return AndroidTunnelSession(
            phase = AndroidTunnelSessionPhase.Active,
            ref = AndroidTunnelSessionRef("5".repeat(64), 1),
            revision = 1,
            config = config,
            configHash = sha256(config),
            profileID = "profile-1",
            smartRouting = true,
            clashPort = 39_100,
            updatedAt = NOW - 10_000,
            runtimeApply = AndroidRuntimeApplyOutcome.applied(coreVersion),
            configCoreStateVersion = coreVersion,
        )
    }

    private fun AndroidPlatformStateAuthority.effect(effectID: String): AndroidHostCommandEffect =
        host.effectHistories.values.flatten().single { it.effectID == effectID }

    private data class Scenario(
        val claimedAuthority: AndroidPlatformStateAuthority,
        val unknownAuthority: AndroidPlatformStateAuthority,
        val claim: AndroidHostCommandEffectClaim,
        val publicationRequest: AndroidPlatformPublishNotificationRequest,
    )

    private data class CoveringScenario(
        val oldScenario: Scenario,
        val publicationRequest: AndroidPlatformPublishNotificationRequest,
    )

    private companion object {
        const val NOW = 1_735_689_600_000L
        const val LEASE_OWNER = "notification-worker"
        const val NOTIFICATION_ID = 9001
        val VERSION = AndroidHostStateVersion("h1:${"3".repeat(32)}", 1)
        val FIRST_EFFECT_ID = "e1:${"6".repeat(32)}"
        val SECOND_EFFECT_ID = "e1:${"7".repeat(32)}"

        fun sha256(value: String): String = MessageDigest.getInstance("SHA-256")
            .digest(value.toByteArray())
            .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }
    }
}
