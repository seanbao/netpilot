package app.netpilot.android

import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

/** Controlled trusted Host ports only, not Core compiler-ticket, JNI, socket or device proof. */
class AndroidAppliedArtifactSourceReceiptTest {
    @Test
    fun `single reissue captures new compile tuple without rewriting old descriptor`() {
        val materialized = materialization(A)
        var calls = 0
        var candidate = candidate(materialized)
        val reissuer = AndroidPreparedNativeArtifactReissuer(AndroidCoreExecutableArtifactSnapshotPort {
            assertSame(materialized, it)
            calls++
            candidate
        })
        val receipt = requireNotNull(reissuer.reissueWithSource(materialized))
        assertEquals(1, calls)
        assertEquals(50L, receipt.sourceStateVersion.generation)
        assertEquals(1L, A.artifact.sourceStateVersion.generation)
        assertEquals(PROFILE_SHA, receipt.profileContentSHA256)
        assertEquals(CONFIG_REVISION, receipt.configurationRevision)
        assertEquals("sha256:${A.artifact.sha256}", receipt.artifactSHA256)
        assertTrue(receipt.matches(PROFILE, A.artifact))
        candidate = candidate.copy(profileContentSHA256 = LATER_PROFILE_SHA,
            configurationRevision = LATER_REVISION, sourceStateVersion = candidate.sourceStateVersion.copy(generation = 51))
        assertEquals(PROFILE_SHA, receipt.profileContentSHA256)
        assertEquals(CONFIG_REVISION, receipt.configurationRevision)
        assertEquals(50L, receipt.sourceStateVersion.generation)
        assertEquals(1, calls)
        assertFalse(AndroidAppliedArtifactSourceReceipt::class.java.declaredConstructors.any {
            java.lang.reflect.Modifier.isPublic(it.modifiers) && !it.isSynthetic
        })
    }

    @Test
    fun `old trusted no-source ports remain null and cannot borrow current snapshot`() {
        val materialized = materialization(A)
        var legacyCalls = 0
        val legacy = AndroidPlatformNativeArtifactReissuer { legacyCalls++ }
        assertNull(legacy.reissueWithSource(materialized))
        assertEquals(1, legacyCalls)
        val absent = AndroidPreparedNativeArtifactReissuer(AndroidCoreExecutableArtifactSnapshotPort {
            candidate(it).copy(profileContentSHA256 = "", configurationRevision = "")
        }).reissueWithSource(materialized)
        assertNull(absent)
        var nativeCalls = 0
        val bridge = AndroidOrdinaryRouteObservationBridge({ nativeCalls++; error("must not bind") }, {})
        assertFalse(bridge.bindAppliedSource(provenance(A), absent, NETWORK))
        assertEquals(0, nativeCalls)
        val flow = Flow()
        assertTrue(flow.execute(start(null)) is AndroidPlatformNativeEffectOutcome.Succeeded)
        assertNull(flow.monitors.single().appliedSourceReceipt)
        assertTrue(flow.inputs.isEmpty())
        assertTrue(flow.coordinator.active)
        // A later current configuration is not an argument to bindAppliedSource
        // and cannot fill missing original receipt fields.
        val later = AndroidRuntimeSnapshot(PROFILE, AndroidCoreStateVersion(LINEAGE, 99),
            AndroidRuntimePolicySnapshot(false, emptyList(), "balanced", "info", 300, 2, 1000, "auto", 1024),
            emptyList(), emptyList(), emptyList(), LATER_REVISION, LATER_PROFILE_SHA)
        assertEquals(LATER_PROFILE_SHA, later.profileContentSHA256)
        assertFalse(bridge.bindAppliedSource(provenance(A), null, NETWORK))
        assertEquals(0, nativeCalls)
    }

    @Test
    fun `half or malformed compilation identities reject before a receipt exists`() {
        val materialized = materialization(A)
        for (bad in listOf(
            candidate(materialized).copy(profileContentSHA256 = ""),
            candidate(materialized).copy(configurationRevision = ""),
            candidate(materialized).copy(profileContentSHA256 = "sha256:" + "A".repeat(64)),
            candidate(materialized).copy(configurationRevision = "claimed-compiled-hash"),
        )) {
            var calls = 0
            val reissuer = AndroidPreparedNativeArtifactReissuer(AndroidCoreExecutableArtifactSnapshotPort {
                calls++
                bad
            })
            assertThrows(AndroidPlatformNativeArtifactReissueException::class.java) {
                reissuer.reissueWithSource(materialized)
            }
            assertEquals(1, calls)
        }
    }

    @Test
    fun `profile artifact lineage old source and effective policy are independently fenced`() {
        val materialized = materialization(B)
        for (bad in listOf(
            candidate(materialized).copy(profileID = "another-profile"),
            candidate(materialized).copy(configHash = A.artifact.sha256),
            candidate(materialized).copy(sourceStateVersion = AndroidCoreStateVersion("s1:" + "f".repeat(32), 50)),
            candidate(materialized).copy(sourceStateVersion = AndroidCoreStateVersion(LINEAGE, 1)),
            candidate(materialized).copy(effectiveSmartRouting = true),
        )) {
            assertThrows(AndroidPlatformNativeArtifactReissueException::class.java) {
                AndroidPreparedNativeArtifactReissuer(AndroidCoreExecutableArtifactSnapshotPort { bad })
                    .reissueWithSource(materialized)
            }
        }
    }

    @Test
    fun `Start Reload and Rollback forward same receipt through actual resource acknowledgements`() {
        val flow = Flow()
        val first = receipt(A)
        assertTrue(flow.execute(start(first)) is AndroidPlatformNativeEffectOutcome.Succeeded)
        assertSame(first, flow.monitors[0].appliedSourceReceipt)
        assertEquals(listOf("apply:start", "monitor"), flow.events)
        val second = receipt(B)
        assertTrue(flow.execute(reload(second)) is AndroidPlatformNativeEffectOutcome.Succeeded)
        assertSame(second, flow.monitors[1].appliedSourceReceipt)
        val restored = receipt(A)
        assertTrue(flow.execute(rollback(restored)) is AndroidPlatformNativeEffectOutcome.Succeeded)
        assertSame(restored, flow.monitors[2].appliedSourceReceipt)
        assertNotSame(first, restored) // This is a new compilation/new actual apply, not disk reconstruction.
        assertEquals(listOf("apply:start", "monitor", "apply:reload", "monitor", "apply:reload", "monitor"), flow.events)
        for ((index, source) in listOf(first, second, restored).withIndex()) {
            val input = flow.inputs[index]
            assertTrue(input.getBoolean("original_apply"))
            assertEquals(source.profileContentSHA256, input.getJSONObject("profile").getString("content_sha256"))
            assertEquals(source.configurationRevision, input.getString("configuration_revision"))
            assertEquals(source.artifactSHA256, input.getString("artifact_sha256"))
            assertEquals(source.sourceStateVersion.lineage, input.getJSONObject("minimum_state_version").getString("lineage"))
            assertEquals(source.sourceStateVersion.generation, input.getJSONObject("minimum_state_version").getLong("generation"))
            assertEquals(NETWORK.stableUnderlaySHA256, input.getJSONObject("network").getString("stable_underlay_sha256"))
            assertFalse(input.has("grant") || input.has("permissions") || input.has("probe") || input.has("snapshot"))
        }
        assertEquals(A, flow.controller.snapshot().requireCompleteOwner())
    }

    @Test
    fun `failed actual Start Reload and Rollback do not forward new source to monitor or bind`() {
        for (kind in listOf("start", "reload", "rollback")) {
            val flow = Flow()
            if (kind != "start") assertTrue(flow.execute(start(receipt(A))) is AndroidPlatformNativeEffectOutcome.Succeeded)
            if (kind == "rollback") assertTrue(flow.execute(reload(receipt(B))) is AndroidPlatformNativeEffectOutcome.Succeeded)
            val monitors = flow.monitors.size
            val bindings = flow.inputs.size
            flow.failApply = true
            val result = flow.execute(when (kind) {
                "start" -> start(receipt(A))
                "reload" -> reload(receipt(B))
                else -> rollback(receipt(A))
            })
            assertTrue(result is AndroidPlatformNativeEffectOutcome.OutcomeUncertain)
            assertEquals(monitors, flow.monitors.size)
            assertEquals(bindings, flow.inputs.size)
        }
    }

    @Test
    fun `foreign receipt is not a matching monitor source and missing receipt is explicitly unknown`() {
        val foreign = materialization(A).copy(profileID = "foreign-profile")
        val source = requireNotNull(AndroidPreparedNativeArtifactReissuer(AndroidCoreExecutableArtifactSnapshotPort {
            candidate(it)
        }).reissueWithSource(foreign))
        val request = AndroidRuntimeMonitorRequest(PROFILE, PORT, A.sessionCursor.ref, A, source)
        assertFalse(request.valid)
        var created = 0
        val coordinator = AndroidRuntimeMonitorCoordinator({ _, _ ->
            created++
            error("foreign receipt must not reach monitor construction")
        })
        assertNull(coordinator.startOrReplace(request))
        assertEquals(0, created)
        assertTrue(request.copy(appliedSourceReceipt = null).valid)
        var binds = 0
        val bridge = AndroidOrdinaryRouteObservationBridge({ binds++; error("must not bind") }, {})
        assertFalse(bridge.bindAppliedSource(provenance(A), source, NETWORK))
        assertEquals(0, binds)
    }

    @Test
    fun `native acknowledgement cannot replace captured apply source with later labels`() {
        val source = receipt(A)
        for (field in listOf("owner_epoch", "artifact_sha256", "configuration_revision")) {
            var calls = 0
            val bridge = AndroidOrdinaryRouteObservationBridge({ encoded ->
                calls++
                val input = JSONObject(encoded)
                assertEquals(CONFIG_REVISION, input.getString("configuration_revision"))
                JSONObject().put("owner_epoch", input.getString("owner_epoch"))
                    .put("artifact_sha256", input.getString("artifact_sha256"))
                    .put("configuration_revision", input.getString("configuration_revision"))
                    .put(field, if (field == "owner_epoch") "rm1:" + "d".repeat(32) + ":1" else LATER_REVISION)
                    .toString()
            }, {})
            assertThrows(IllegalArgumentException::class.java) {
                bridge.bindAppliedSource(provenance(A), source, NETWORK)
            }
            assertEquals(1, calls)
            assertEquals(CONFIG_REVISION, source.configurationRevision)
        }
    }

    private class Flow {
        val events = mutableListOf<String>()
        val monitors = mutableListOf<AndroidRuntimeMonitorRequest>()
        val inputs = mutableListOf<JSONObject>()
        var failApply = false
        private var handle: AndroidEngineRuntimeHandle? = null
        private var operation: AndroidTunnelSessionRef? = null
        private var tun = AndroidVpnTunResourceSnapshot(false, null, false)
        private val nativeHandle = object : AndroidEngineRuntimeHandle {
            override fun start(config: String) = Unit
            override fun reload(config: String, profileID: String?) = Unit
            override fun close() = Unit
        }
        private val bridge = AndroidOrdinaryRouteObservationBridge({ encoded ->
            val input = JSONObject(encoded).also(inputs::add)
            JSONObject().put("owner_epoch", input.getString("owner_epoch"))
                .put("artifact_sha256", input.getString("artifact_sha256"))
                .put("configuration_revision", input.getString("configuration_revision")).toString()
        }, {})
        val coordinator = AndroidRuntimeMonitorCoordinator({ request, _ ->
            monitors += request
            object : AndroidRuntimeMonitorHandle {
                private var running = false
                override val active get() = running
                override fun start() {
                    events += "monitor"
                    bridge.bindAppliedSource(provenance(requireNotNull(request.artifactOwner)), request.appliedSourceReceipt, NETWORK)
                    running = true
                }
                override fun stop() { running = false }
            }
        })
        val controller = AndroidPlatformVpnServiceResourceController(
            readArtifactAppScope = { AndroidAppVpnScope() },
            startCommandServer = { _, _ ->
                events += "apply:start"
                check(!failApply) { "controlled actual apply failure" }
                handle = nativeHandle
                tun = AndroidVpnTunResourceSnapshot(true, requireNotNull(operation), false, tunGeneration = 1, lastTunGeneration = 1)
                nativeHandle
            },
            reloadCommandServer = { _, _ ->
                events += "apply:reload"
                check(!failApply) { "controlled actual replacement failure" }
            },
            currentCommandServer = { handle },
            stopCommandServer = { expected ->
                (expected === handle).also { if (it) handle = null }
            },
            startRuntimeMonitor = coordinator::startOrReplace,
            isRuntimeMonitorCurrent = coordinator::isCurrentActive,
            stopRuntimeMonitor = { lease ->
                coordinator.isCurrent(lease) && coordinator.stopForSessions(setOf(requireNotNull(lease.sessionRef)))
            },
            claimTunOwner = { tun = tun.copy(owner = it) },
            closeTunOwner = { owner ->
                (tun.open && tun.owner == owner).also { if (it) tun = AndroidVpnTunResourceSnapshot(false, null, false) }
            },
            tunSnapshot = { tun },
            networkMonitorState = {
                if (!tun.open) AndroidVpnPhysicalUnderlayRuntimeSnapshot.EMPTY else AndroidVpnPhysicalUnderlayRuntimeSnapshot(
                    running = true, ready = true, physicalEpoch = AndroidVpnPhysicalEpoch(1, 1), monitorGeneration = 1,
                    coordinatorPhase = AndroidPhysicalUnderlayCoordinatorPhase.ATTACHED, transactionStateRevision = 2,
                    networkRevision = 1, commitRevision = 1, routeGateGeneration = 1, networkHandle = 101,
                    dnsServers = listOf("192.0.2.53"), failureStage = null, failureKind = null, failureDetail = null)
            },
            abandonAll = { coordinator.stop(); handle = null; tun = AndroidVpnTunResourceSnapshot(false, null, false) },
            beginTunOperation = { operation = it },
            endTunOperation = { operation = null },
        )
        private val runtime = object : AndroidPlatformVpnServiceNativeRuntimePort {
            override fun start(command: AndroidPlatformVpnServiceNativeCommand.Start): AndroidPlatformVpnServiceNativeRuntimeOutcome {
                controller.start(command, String(command.desiredArtifact.bytes()))
                return success()
            }
            override fun reload(command: AndroidPlatformVpnServiceNativeCommand.Reload): AndroidPlatformVpnServiceNativeRuntimeOutcome {
                controller.reload(command, String(command.desiredArtifact.bytes()))
                return success()
            }
            override fun rollback(command: AndroidPlatformVpnServiceNativeCommand.Rollback): AndroidPlatformVpnServiceNativeRuntimeOutcome {
                controller.rollback(command, String(command.restoredArtifact.bytes()))
                return success()
            }
            override fun stop(command: AndroidPlatformVpnServiceNativeCommand.Stop): AndroidPlatformVpnServiceNativeRuntimeOutcome = error("outside this test")
            override fun cleanup(command: AndroidPlatformVpnServiceNativeCommand.Cleanup): AndroidPlatformVpnServiceNativeRuntimeOutcome = error("outside this test")
            private fun success() = AndroidPlatformVpnServiceNativeRuntimeOutcome.Succeeded("source-flow:actual-ack", controller.snapshot().requireCompleteOwner())
        }
        private val port = AndroidPlatformVpnServiceNativeEffectPort(AndroidVpnServiceOwnerLease(1),
            AndroidPlatformVpnServiceNativeRuntimeEvidenceProvider {
                AndroidPlatformVpnServiceNativeRuntimeEvidence(true, 1, true, controller.snapshot().declaredOwner, "source-flow:observed")
            }, runtime)
        fun execute(request: AndroidPlatformNativeEffectRequest) = port.execute(request)
    }

    private companion object {
        const val PROFILE = "applied-source-profile"
        const val PORT = 7890
        const val NOW = 50_000_000L
        val LINEAGE = "s1:" + "c".repeat(32)
        val PROFILE_SHA = "sha256:" + "a".repeat(64)
        val CONFIG_REVISION = "sha256:" + "b".repeat(64)
        val LATER_PROFILE_SHA = "sha256:" + "d".repeat(64)
        val LATER_REVISION = "sha256:" + "e".repeat(64)
        val NETWORK = AndroidRoutingNetworkContext(7, 3, AndroidRoutingNetworkTransport.WIFI, false, true, true, 2, 1,
            stableUnderlaySHA256 = "sha256:" + "8".repeat(64))
        val REF = AndroidTunnelSessionRef("3".repeat(64), 7)
        val CONFIG_A = "mode: rule\nrules:\n  - MATCH,DIRECT\n"
        val CONFIG_B = "mode: rule\nrules:\n  - DOMAIN,example.com,DIRECT\n  - MATCH,DIRECT\n"
        fun owner(config: String, generation: Long) = AndroidTunnelArtifactOwner(
            AndroidTunnelSessionCursor(REF, generation, NOW + generation),
            AndroidTunnelArtifactDescriptor(AndroidTunnelArtifactContentIdentity(AndroidPlatformStateAuthorityPolicy.sha256(config.toByteArray()), config.toByteArray().size.toLong()),
                AndroidTunnelArtifactProvenance(AndroidCoreStateVersion(LINEAGE, generation), false)))
        val A = owner(CONFIG_A, 1)
        val B = owner(CONFIG_B, 2)
        fun artifact(owner: AndroidTunnelArtifactOwner) = AndroidPlatformNativeArtifact(owner.artifact, config(owner).toByteArray())
        fun config(owner: AndroidTunnelArtifactOwner) = if (owner.artifact.sha256 == A.artifact.sha256) CONFIG_A else CONFIG_B
        fun materialization(owner: AndroidTunnelArtifactOwner) = AndroidPlatformTunnelSessionMaterialization(owner.sessionCursor, owner.artifact, config(owner), PROFILE, PORT)
        fun candidate(value: AndroidPlatformTunnelSessionMaterialization) = AndroidCoreExecutableArtifactSnapshot(value.profileID,
            AndroidCoreStateVersion(value.descriptor.sourceStateVersion.lineage, 50), value.descriptor.sha256, value.descriptor.smartRouting,
            PROFILE_SHA, CONFIG_REVISION)
        fun receipt(owner: AndroidTunnelArtifactOwner) = requireNotNull(AndroidPreparedNativeArtifactReissuer(AndroidCoreExecutableArtifactSnapshotPort {
            candidate(it)
        }).reissueWithSource(materialization(owner)))
        fun provenance(owner: AndroidTunnelArtifactOwner) = AndroidRuntimeEvidenceProvenance(PROFILE, owner,
            AndroidRuntimeEvidenceProducerRef("rm1:" + "a".repeat(32), 1, AndroidRuntimeEvidenceProducerKind.ConnectionMonitor))
        fun claim(kind: AndroidHostCommandEffectKind) = AndroidHostCommandEffectClaim("e1:" + "f".repeat(32), 1,
            AndroidHostCommandRef("m1:${NOW - 1000}:${NOW + 60000}:${"a".repeat(32)}", AndroidHostCommandOperation.StartTunnel,
                "sha256:" + "b".repeat(64), NOW - 1000, NOW + 60000), kind, 1, "source-flow", NOW + 5000,
            null, null, null, null, null)
        fun start(source: AndroidAppliedArtifactSourceReceipt?) = AndroidPlatformNativeEffectRequest.Start(claim(AndroidHostCommandEffectKind.StartNativeTunnel),
            A.sessionCursor, artifact(A), PROFILE, PORT, source)
        fun reload(source: AndroidAppliedArtifactSourceReceipt?) = AndroidPlatformNativeEffectRequest.Reload(claim(AndroidHostCommandEffectKind.ReloadNativeTunnel),
            A.sessionCursor, artifact(A), B.sessionCursor, artifact(B), PROFILE, PORT, appliedSourceReceipt = source)
        fun rollback(source: AndroidAppliedArtifactSourceReceipt?) = AndroidPlatformNativeEffectRequest.Rollback(claim(AndroidHostCommandEffectKind.RollbackNativeTunnel),
            B.sessionCursor, artifact(B), A.sessionCursor, artifact(A), PROFILE, PORT, appliedSourceReceipt = source)
    }
}
