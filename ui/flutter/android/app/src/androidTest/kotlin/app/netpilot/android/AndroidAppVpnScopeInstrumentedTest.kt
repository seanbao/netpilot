package app.netpilot.android

import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.VpnService
import android.os.Bundle
import android.os.ParcelFileDescriptor
import android.os.SystemClock
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.AppVpnScope
import app.netpilot.contract.v1.AppVpnScopeMode
import app.netpilot.contract.v1.DeleteProfileRequest
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.GetProfileLifecycleRequest
import app.netpilot.contract.v1.MutationState
import app.netpilot.contract.v1.ProfileSummary
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.ProfileCatalogMutationOwner
import app.netpilot.contract.v1.TunnelArtifactApplyState
import app.netpilot.contract.v1.TunnelLifecycleState
import app.netpilot.contract.v1.TunnelStatusResponse
import app.netpilot.contract.v1.TunnelSessionRef
import app.netpilot.contract.v1.HostCommandReceipt
import app.netpilot.contract.v1.RuntimeMutationResponse
import io.nekohasekai.netpilot.Netpilot
import java.security.MessageDigest
import java.util.UUID
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith

/** Controlled stopped-only experiment of real UID ranges and live artifact replacement.
 * Manual configuration and lifecycle writes must remain quiescent: Core mutations carry their
 * own configuration/catalog fences, not an atomic Host-session fence.
 */
@RunWith(AndroidJUnit4::class)
class AndroidAppVpnScopeInstrumentedTest {
    @Test
    fun changingConnectedScopeRebuildsTunAndChangesActualUidCoverage() {
        assumeTrue("dedicated App scope test only", InstrumentationRegistry.getArguments().getString("netpilotAppScope") == "true")
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext
        assertNull(VpnService.prepare(context))
        val apps = AndroidInstalledAppsProvider.production(context).listInstalledApps().appsList
        val ownUid = context.applicationInfo.uid
        val selectable = apps.map { it.packageName to context.packageManager.getApplicationInfo(it.packageName, 0).uid }
            .filter { it.second != ownUid }
        check(selectable.map { it.second }.distinct().size >= 2) { "scope acceptance needs two other installed application UIDs" }
        val target = selectable.first()
        val control = selectable.first { it.second != target.second }
        NetpilotRuntime.setup(context)
        val host = ProductionControlV1ConnectedTestClient(context)
        val core = CoreControlV1ConnectedTestClient(context)
        val runtime = TypedRuntimeTestClient(context)
        val grants = EnhancementGrantLifecycleConnectedTestClient(context)
        val shared = AndroidScopedPublicLearningInstrumentedTest()
        val catalog = shared.catalog(core)
        val originalProfile = catalog.profilesList.single { it.id == catalog.activeProfileId }
        check(catalog.profilesList.sortedWith(compareByDescending<ProfileSummary> { it.updatedUnixSeconds }.thenBy { it.id }).first().id == originalProfile.id) {
            "owned deletion must restore the original selection without Activate or metadata rewriting"
        }
        val originalSummaries = catalog.profilesList.associateBy { it.id }
        val originalMetadata = originalSummaries.mapValues { it.value.toBuilder().clearActive().build() }
        val source = core.getProfileContent(originalProfile.id, originalProfile.contentSha256).content
        val originalStatus = host.tunnelStatus()
        check(originalStatus.hasLifecycle() && originalStatus.hasRuntime() && originalStatus.lifecycle.hasHostStateVersion() &&
            originalStatus.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED &&
            (originalStatus.lifecycle.session.hasSession() || originalStatus.lifecycle.session.currentCase ==
                app.netpilot.contract.v1.TunnelSessionExpectation.CurrentCase.ABSENT && originalStatus.lifecycle.session.absent) &&
            !originalStatus.runtime.hostRuntimeActive && !originalStatus.runtime.ingressActive && !originalStatus.runtime.controlEndpointActive) {
            "scope acceptance requires a known stopped baseline; it never stops a pre-existing user VPN"
        }
        val preferences = host.uiPreferences()
        val smartRouting = preferences.smartRouting
        val protectedBefore = shared.protectedProfiles(host, core, runtime, grants, catalog).toString()
        fun lifecycleHashes() = originalSummaries.keys.associateWith { id ->
            val response = core.execute(core.readEnvelope(ExecuteRequest.newBuilder().setGetProfileLifecycle(
                GetProfileLifecycleRequest.newBuilder().setProfileId(id)).build())).getProfileLifecycle
            AndroidScopedPublicLearningInstrumentedTest.sha256(response.toByteArray())
        }
        val lifecyclesBefore = lifecycleHashes()
        var grantSourceFloor = catalog.stateVersion
        fun grantMetadata(phase: String): Map<String, List<String>> {
            val fences = JSONObject()
            val metadata = originalSummaries.keys.associateWith { id ->
                val read = grants.readGrants(id)
                check(read.profileId == id && read.hasSourceStateVersion() &&
                    read.sourceStateVersion.lineage == grantSourceFloor.lineage &&
                    java.lang.Long.compareUnsigned(read.sourceStateVersion.generation, grantSourceFloor.generation) >= 0) {
                    "grant metadata read regressed or changed Core lineage"
                }
                grantSourceFloor = read.sourceStateVersion
                fences.put(id, JSONObject().put("opaque_global_collection_revision", read.collectionRevision)
                    .put("source_lineage", read.sourceStateVersion.lineage)
                    .put("source_generation", java.lang.Long.toUnsignedString(read.sourceStateVersion.generation)))
                listOf(read.profileId, read.configurationRevision) +
                    read.slotsList.map { AndroidScopedPublicLearningInstrumentedTest.sha256(it.toByteArray()) }
            }
            instrumentation.sendStatus(2, Bundle().apply {
                putString("netpilot_app_scope_collection_fences", JSONObject().put("phase", phase).put("reads", fences).toString())
            })
            return metadata
        }
        val grantsBefore = grantMetadata("before_owned_fixture")
        val documentsBefore = shared.documents(context).toString()
        val fixtureSource = "app-scope-acceptance-${UUID.randomUUID()}.yaml"
        var fixtureID: String? = null
        var fixtureSession: TunnelSessionRef? = null
        var auditedMaterialization: AuditedScopeMaterialization? = null
        var scopeTransitionPending = true
        var stoppedBaseline = originalStatus
        var failure: Throwable? = null
        fun fixtureCatalog(): app.netpilot.contract.v1.ListProfilesResponse {
            val current = shared.catalog(core)
            val id = checkNotNull(fixtureID)
            check(current.profilesList.map { it.id }.toSet() == originalSummaries.keys + id && current.activeProfileId == id) {
                "scope acceptance catalogue changed outside this owned fixture"
            }
            check(current.profilesList.filter { it.id != id }.associate { it.id to it.toBuilder().clearActive().build() } == originalMetadata) {
                "original profile metadata changed during scope acceptance"
            }
            val own = current.profilesList.single { it.id == id }
            check(own.sourceName == fixtureSource && own.contentSha256 == originalProfile.contentSha256 && id !in originalSummaries) {
                "scope fixture identity changed; do not mutate or delete it"
            }
            return current
        }
        fun ownedStatus(): TunnelStatusResponse {
            fixtureCatalog()
            check(!scopeTransitionPending) { "scope mutation or materialization is unconfirmed; do not mutate, Stop or delete" }
            val audited = checkNotNull(auditedMaterialization) { "no completely audited scope materialization; do not adopt a fresh owner" }
            return observeMaterialization(host, checkNotNull(fixtureID), audited.status,
                audited.tunGeneration, audited.appliedOwner).status
        }
        fun stoppedStatus(): TunnelStatusResponse {
            val current = host.tunnelStatus()
            check(current.hasRuntime() && current.lifecycle.hasHostStateVersion() &&
                current.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED &&
                current.lifecycle.session == stoppedBaseline.lifecycle.session &&
                current.lifecycle.hostStateVersion.lineage == stoppedBaseline.lifecycle.hostStateVersion.lineage &&
                !current.runtime.hostRuntimeActive && !current.runtime.ingressActive && !current.runtime.controlEndpointActive) {
                "a later owner replaced the stopped baseline; do not write or Start"
            }
            return current
        }
        fun assertOriginalData(phase: String) {
            val current = shared.catalog(core)
            check(current.activeProfileId == originalProfile.id && current.profilesList.associateBy { it.id } == originalSummaries) {
                "owned deletion did not restore the complete original catalogue and selection"
            }
            check(shared.protectedProfiles(host, core, runtime, grants, current).toString() == protectedBefore) {
                "original configuration, revisions, history, rules, policy, grants or application scope changed"
            }
            check(lifecycleHashes() == lifecyclesBefore) { "original full lifecycle, subscription, history or repair-state revision changed" }
            check(grantMetadata(phase) == grantsBefore) { "original grants, full slot metadata or profile configuration revision changed" }
            check(shared.documents(context).toString() == documentsBefore) { "original private working documents changed" }
            check(host.uiPreferences() == preferences) { "original UI preferences changed" }
        }
        try {
            stoppedStatus()
            // A temporary profile preserves the original profile's inherited-vs-explicit scope.
            val saved = core.saveProfile(fixtureSource, source)
            val profile = saved.profileId
            check(saved.hasMutation() && saved.mutation.state == MutationState.MUTATION_STATE_COMMITTED &&
                profile.isNotBlank() && profile !in originalSummaries) { "save did not return a committed new owned fixture" }
            fixtureID = profile
            fixtureCatalog()
            val all = AppVpnScope.newBuilder().setMode(AppVpnScopeMode.APP_VPN_SCOPE_MODE_ALL).build()
            val initialRevision = host.appVpnScope(profile).configurationRevision
            stoppedStatus()
            host.updateAppVpnScope(profile, all, initialRevision)
            fixtureCatalog()
            val started = host.startStoppedTunnel(profile, smartRouting, stoppedStatus())
            check(started.hasTunnelSession() && started.tunnelSession.hasRef()) { "owned Start omitted its committed session cursor" }
            fixtureSession = started.tunnelSession.ref
            var previousTun: Long? = null
            var previousArtifact: String? = null
            listOf(
                all,
                AppVpnScope.newBuilder().setMode(AppVpnScopeMode.APP_VPN_SCOPE_MODE_INCLUDE).addPackageNames(target.first).build(),
                AppVpnScope.newBuilder().setMode(AppVpnScopeMode.APP_VPN_SCOPE_MODE_EXCLUDE).addPackageNames(target.first).build(),
            ).forEachIndexed { index, scope ->
                val predecessor = auditedMaterialization
                val scopeMutation = if (index == 0) null else {
                    val revision = host.appVpnScope(profile).configurationRevision
                    ownedStatus()
                    // An uncertain dispatch must never authorize cleanup from whichever cursor is later observed.
                    scopeTransitionPending = true
                    host.updateAppVpnScope(profile, scope, revision)
                }
                val stateVersion = scopeMutation?.mutation?.stateVersion
                val running = waitRunning(host, profile, stateVersion, checkNotNull(fixtureSession))
                val bundle = checkNotNull(AndroidVpnProcessController.dataPlaneEvidenceBundle())
                val resources = checkNotNull(bundle.resources)
                val tun = checkNotNull(resources.tunGeneration)
                assertTrue(resources.tunOpen && resources.networkReady && !resources.selfExcludedFromVpn)
                if (previousTun != null) assertNotEquals("scope update reused its old TUN", previousTun, tun)
                val authority = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()).repository.snapshotAuthority()
                val session = checkNotNull(authority.tunnelSession)
                val yaml = checkNotNull(session.config)
                val parsed = AppVpnScope.parseFrom(Netpilot.extractArtifactAppVpnScope(yaml))
                assertEquals(scope, parsed)
                val artifact = running.lifecycle.artifactApply.appliedArtifact.configSha256
                val actualHash = MessageDigest.getInstance("SHA-256").digest(yaml.toByteArray(Charsets.UTF_8))
                    .joinToString("") { "%02x".format(it.toInt() and 255) }
                assertEquals(artifact, actualHash)
                if (previousArtifact != null) assertNotEquals(previousArtifact, artifact)
                val manager = context.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
                val vpn = manager.allNetworks.single { manager.getNetworkCapabilities(it)?.hasTransport(NetworkCapabilities.TRANSPORT_VPN) == true }
                val dump = instrumentation.uiAutomation.executeShellCommand("dumpsys connectivity").use {
                    ParcelFileDescriptor.AutoCloseInputStream(it).bufferedReader().use { reader -> reader.readText() }
                }
                val ranges = exactVpnUidRanges(dump, vpn.toString())
                fun covered(uid: Int) = ranges.any { uid.toLong() in it }
                assertTrue("Mihomo owning UID must remain inside VPN for reverse NAT", covered(ownUid))
                assertEquals(scope.mode != AppVpnScopeMode.APP_VPN_SCOPE_MODE_EXCLUDE, covered(target.second))
                assertEquals(scope.mode != AppVpnScopeMode.APP_VPN_SCOPE_MODE_INCLUDE, covered(control.second))
                val evidence = JSONObject().put("mode", scope.mode.name).put("target_package", target.first)
                    .put("target_uid", target.second).put("target_in_vpn", covered(target.second))
                    .put("control_uid", control.second).put("control_in_vpn", covered(control.second))
                    .put("own_uid_in_vpn", covered(ownUid)).put("tun_generation", tun)
                    .put("artifact_sha256", artifact).put("vpn_net_id", vpn.toString())
                    .put("session_generation", running.lifecycle.session.session.ref.generation)
                    .put("session_revision", running.lifecycle.session.session.revision)
                // Freeze ownership only after this exact scope's original config/artifact/TUN/UID assertions.
                val candidate = observeMaterialization(host, profile, running, tun,
                    checkNotNull(authority.host.artifactLifecycle.applied))
                confirmMaterializationEdge(profile, predecessor, candidate, started, scopeMutation)
                auditedMaterialization = candidate
                scopeTransitionPending = false
                ownedStatus()
                instrumentation.sendStatus(2, Bundle().apply { putString("netpilot_app_scope", evidence.toString()) })
                previousTun = tun
                previousArtifact = artifact
            }
        } catch (error: Throwable) {
            failure = error
            throw error
        } finally {
            try {
                val id = fixtureID
                if (id != null) {
                    checkNotNull(fixtureSession) { "no confirmed fixture Start cursor; do not Stop or delete" }
                    val currentStatus = ownedStatus()
                    val auditedOwner = checkNotNull(auditedMaterialization).appliedOwner
                    stoppedBaseline = stop(host, id, currentStatus, auditedOwner)
                    val current = fixtureCatalog()
                    val summary = current.profilesList.single { it.id == id }
                    stoppedStatus()
                    val delete = ExecuteRequest.newBuilder().setDeleteProfile(DeleteProfileRequest.newBuilder().setProfileId(id)
                        .setOwner(ProfileCatalogMutationOwner.newBuilder().setCatalogStateVersion(current.stateVersion)
                            .setCatalogActiveProfileId(current.activeProfileId).setSummary(summary))).build()
                    val request = core.mutationEnvelope(delete, Operation.OPERATION_DELETE_PROFILE)
                    val deleted = core.execute(request).deleteProfile
                    check(deleted.profileId == id && deleted.hasMutation() && deleted.mutation.hasRef() &&
                        deleted.mutation.ref == request.mutationRef && deleted.mutation.state == MutationState.MUTATION_STATE_COMMITTED)
                }
                assertOriginalData("after_owned_fixture_cleanup")
                stoppedStatus()
            } catch (cleanup: Throwable) {
                if (failure != null) failure.addSuppressed(cleanup) else throw cleanup
            }
        }
    }

    @Test
    fun uidParserRequiresOneExactVpnAndUnderstandsSingletonsAndRanges() {
        val line = "NetworkAgentInfo [VPN () - 103] network{103} nc{[ Transports: VPN Uids: <{0-100, 123, 200-99999}> ]}"
        assertEquals(listOf(0L..100L, 123L..123L, 200L..99999L), exactVpnUidRanges(line, "103"))
        assertEquals(listOf(0L..100L, 123L..123L, 200L..99999L),
            exactVpnUidRanges(line.replace("Transports: VPN", "Transports: WIFI|VPN"), "103"))
        assertThrows(IllegalStateException::class.java) { exactVpnUidRanges(line, "104") }
        assertThrows(IllegalStateException::class.java) { exactVpnUidRanges("$line\n$line", "103") }
    }

    private data class AuditedScopeMaterialization(
        val status: TunnelStatusResponse,
        val appliedOwner: AndroidTunnelArtifactOwner,
        val tunGeneration: Long,
        val authority: AndroidPlatformStateAuthority,
    )

    /** Reads may update the CAS fence, never the already-audited materialization identity. */
    private fun observeMaterialization(
        client: ProductionControlV1ConnectedTestClient,
        profile: String,
        expected: TunnelStatusResponse,
        tunGeneration: Long,
        expectedOwner: AndroidTunnelArtifactOwner,
    ): AuditedScopeMaterialization {
        val status = client.tunnelStatus()
        val authority = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()).repository.snapshotAuthority()
        val resources = checkNotNull(AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources)
        val cursor = expectedOwner.sessionCursor
        val current = status.lifecycle
        check(status.hasLifecycle() && status.hasRuntime() && current.hasHostStateVersion() &&
            current.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING && current.profileId == profile &&
            current.session.hasSession() && current.session == expected.lifecycle.session &&
            current.hostStateVersion.lineage == expected.lifecycle.hostStateVersion.lineage &&
            current.hostStateVersion.lineage == authority.host.version.lineage &&
            current.hostStateVersion.generation == authority.host.version.generation &&
            current.artifactApply.appliedArtifact == expected.lifecycle.artifactApply.appliedArtifact &&
            status.runtime.hostRuntimeActive && status.runtime.ingressActive && status.runtime.controlEndpointActive &&
            authority.host.artifactLifecycle.applied == expectedOwner && scopeSessionCursor(authority.tunnelSession) == cursor &&
            resources.declaredOwner == expectedOwner && resources.tunGeneration == tunGeneration &&
            resources.tunOpen && resources.networkReady && !resources.selfExcludedFromVpn) {
            "a later or unconfirmed complete materialization replaced the audited scope owner"
        }
        val session = current.session.session
        val artifact = current.artifactApply.appliedArtifact
        check(session.ref.opaqueId == cursor.ref.token && session.ref.generation == cursor.ref.generation &&
            session.revision == cursor.revision && session.updatedUnixMs == cursor.updatedUnixMs &&
            current.artifactApply.state == TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED &&
            artifact.configSha256 == expectedOwner.artifact.sha256 &&
            artifact.sourceStateVersion.lineage == expectedOwner.artifact.sourceStateVersion.lineage &&
            artifact.sourceStateVersion.generation == expectedOwner.artifact.sourceStateVersion.generation &&
            artifact.hasSmartRouting() && artifact.smartRouting == expectedOwner.artifact.smartRouting) {
            "status cursor/artifact does not match the exact audited authority and native owner"
        }
        return AuditedScopeMaterialization(status, expectedOwner, tunGeneration, authority)
    }

    /** Each new scope owner must be this original Core commit's exact retained native Reload edge. */
    private fun confirmMaterializationEdge(
        profile: String,
        predecessor: AuditedScopeMaterialization?,
        candidate: AuditedScopeMaterialization,
        startTerminal: HostCommandReceipt,
        scopeMutation: RuntimeMutationResponse?,
    ) {
        val authority = candidate.authority
        val owner = candidate.appliedOwner
        val record = if (predecessor == null) {
            check(scopeMutation == null && startTerminal.hasRef() && startTerminal.hasTunnelSession() &&
                startTerminal.ref.operation == Operation.OPERATION_START_TUNNEL &&
                startTerminal.state == MutationState.MUTATION_STATE_COMMITTED &&
                startTerminal.phase == app.netpilot.contract.v1.HostCommandPhase.HOST_COMMAND_PHASE_SETTLED &&
                !startTerminal.hasTerminalError() && startTerminal.tunnelSession == candidate.status.lifecycle.session.session)
            checkNotNull(authority.host.commands[startTerminal.ref.logicalId]).also { command ->
                check(command.ref == AndroidControlV1HostCommandProtoMapper.ref(startTerminal.ref, "scope_start.ref") &&
                    command.targetSession == owner.sessionCursor &&
                    JSONObject(command.canonicalPayload).getString("profile_id") == profile)
            }
        } else {
            val committed = checkNotNull(scopeMutation).mutation
            check(committed.hasRef() && committed.hasStateVersion() && committed.state == MutationState.MUTATION_STATE_COMMITTED &&
                committed.ref.operation == Operation.OPERATION_UPDATE_APP_VPN_SCOPE)
            val ref = committed.ref
            val coreRef = AndroidCommittedCoreMutationRef(logicalID = ref.logicalId, operation = ref.operation,
                payloadFingerprint = ref.payloadFingerprint, createdUnixMs = ref.createdUnixMs,
                expiresUnixMs = ref.expiresUnixMs)
            val command = checkNotNull(authority.host.commands[AndroidCoreRuntimeReloadPayloadCodec.internalLogicalID(coreRef)])
            val payload = AndroidCoreRuntimeReloadPayloadCodec.decode(command)
            check(payload.coreRef == coreRef && payload.profileID == profile &&
                payload.targetCoreStateVersion == AndroidCoreStateVersion(committed.stateVersion.lineage, committed.stateVersion.generation) &&
                command.targetSession == predecessor.appliedOwner.sessionCursor &&
                owner.artifact.sourceStateVersion.covers(payload.targetCoreStateVersion) &&
                candidate.status.lifecycle.hostStateVersion.lineage == predecessor.status.lifecycle.hostStateVersion.lineage)
            command
        }
        val canonicalSHA = MessageDigest.getInstance("SHA-256").digest(record.canonicalPayload.toByteArray(Charsets.UTF_8))
            .joinToString("") { "%02x".format(it.toInt() and 255) }
        check(record.state == AndroidHostCommandState.Committed && record.phase == AndroidHostCommandPhase.Settled &&
            record.terminalUnixMs != null && record.error == null && record.ref.payloadFingerprint == "sha256:$canonicalSHA")
        val kind = if (predecessor == null) AndroidHostCommandEffectKind.StartNativeTunnel else AndroidHostCommandEffectKind.ReloadNativeTunnel
        val effect = checkNotNull(authority.host.effectHistories[record.ref.logicalID]).filter { it.kind == kind }.single()
        val proof = checkNotNull(effect.lastProof)
        check(effect.commandRef == record.ref && effect.ordinal > 0 &&
            effect.effectID == AndroidPlatformHostCommandIdentityPolicy.effectID(record.ref, effect.ordinal) &&
            effect.state == AndroidHostCommandEffectState.Succeeded &&
            effect.desiredSession == owner.sessionCursor && effect.desiredArtifact == owner.artifact &&
            effect.terminalUnixMs != null && proof.outcome == AndroidHostCommandEffectProofOutcome.Succeeded &&
            proof.desiredArtifact == owner.artifact)
        if (predecessor != null) {
            check(effect.targetSession == predecessor.appliedOwner.sessionCursor &&
                effect.appliedArtifact == predecessor.appliedOwner.artifact)
        }
        val nativeKinds = setOf(AndroidHostCommandEffectKind.StartNativeTunnel,
            AndroidHostCommandEffectKind.ReloadNativeTunnel, AndroidHostCommandEffectKind.RollbackNativeTunnel)
        val producers = authority.host.effectHistories.values.flatten().filter {
            it.kind in nativeKinds && it.desiredSession == owner.sessionCursor
        }
        check(producers.size == 1 && producers.single() == effect) {
            "scope materialization has a missing, foreign or ambiguous original native producer"
        }
    }

    private fun stop(client: ProductionControlV1ConnectedTestClient, profile: String, expected: TunnelStatusResponse, appliedOwner: AndroidTunnelArtifactOwner): TunnelStatusResponse {
        check(expected.hasLifecycle() && expected.hasRuntime() && expected.lifecycle.hasHostStateVersion() &&
            expected.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING &&
            expected.lifecycle.profileId == profile && expected.lifecycle.session.hasSession()) {
            "owned scope cleanup requires its original running status; never adopt a stopped or later owner"
        }
        val repository = checkNotNull(AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()).repository
        val beforeAuthority = repository.snapshotAuthority()
        check(beforeAuthority.host.artifactLifecycle.applied == appliedOwner) {
            "the last audited materialization changed before owned scope Stop"
        }
        val nativeOwner = checkNotNull(AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources?.declaredOwner) {
            "owned scope Stop has no original native owner"
        }
        val target = expected.lifecycle.session.session
        val cursor = appliedOwner.sessionCursor
        check(nativeOwner == appliedOwner && scopeSessionCursor(beforeAuthority.tunnelSession) == cursor &&
            cursor.ref.token == target.ref.opaqueId && cursor.ref.generation == target.ref.generation &&
            cursor.revision == target.revision && cursor.updatedUnixMs == target.updatedUnixMs &&
            beforeAuthority.host.version.lineage == expected.lifecycle.hostStateVersion.lineage &&
            beforeAuthority.host.version.generation == expected.lifecycle.hostStateVersion.generation) {
            "authority or native owner changed before owned scope Stop; do not dispatch or delete"
        }
        // The terminal names the original target. The stopped successor comes only from
        // this exact Stop's retained effect and Authority transaction, never from fresh profile equality.
        val terminal = client.stopOwnedTunnel(profile, expected)
        val deadline = SystemClock.elapsedRealtime() + 120_000
        val stoppedAuthority = repository.snapshotAuthority()
        val successor = OwnedStopAuthorityProof.confirm(expected, appliedOwner, terminal, stoppedAuthority)
        val lineage = stoppedAuthority.host.version.lineage
        do {
            val status = client.tunnelStatus()
            val authority = repository.snapshotAuthority()
            check(OwnedStopAuthorityProof.confirm(expected, appliedOwner, terminal, authority) == successor &&
                status.hasLifecycle() && status.hasRuntime() && status.lifecycle.hasHostStateVersion() &&
                status.lifecycle.hostStateVersion.lineage == lineage && status.lifecycle.session.hasSession() &&
                status.lifecycle.session.session == successor) {
                "owner changed while waiting for the exact Stop successor; never adopt, Stop or delete it"
            }
            if (status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED &&
                !status.runtime.ingressActive && !status.runtime.hostRuntimeActive && !status.runtime.controlEndpointActive) return status
            SystemClock.sleep(200)
        } while (SystemClock.elapsedRealtime() < deadline)
        error("scope test VPN stop did not converge")
    }

    private fun scopeSessionCursor(session: AndroidTunnelSession?): AndroidTunnelSessionCursor? =
        session?.let { AndroidTunnelSessionCursor(it.ref, it.revision, it.updatedAt) }

    private fun waitRunning(client: ProductionControlV1ConnectedTestClient, profile: String, minimum: app.netpilot.contract.v1.StateVersion?, owner: TunnelSessionRef): TunnelStatusResponse {
        val deadline = SystemClock.elapsedRealtime() + 120_000
        do {
            val status = client.tunnelStatus()
            check(status.lifecycle.profileId == profile && status.lifecycle.session.hasSession() && status.lifecycle.session.session.ref == owner) {
                "scope owner changed while awaiting its applied artifact"
            }
            val apply = status.lifecycle.artifactApply
            if (status.lifecycle.state == TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING && status.lifecycle.profileId == profile &&
                status.runtime.hostRuntimeActive && status.runtime.ingressActive && status.runtime.controlEndpointActive &&
                apply.state == TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED &&
                (minimum == null || (apply.appliedCoreStateVersion.lineage == minimum.lineage && apply.appliedCoreStateVersion.generation >= minimum.generation))) return status
            SystemClock.sleep(200)
        } while (SystemClock.elapsedRealtime() < deadline)
        error("scope mutation did not converge to a running applied artifact")
    }
}

/** Fail closed when an Android release does not expose the expected shell diagnostic format. */
private fun exactVpnUidRanges(dump: String, netID: String): List<LongRange> {
    check(netID.matches(Regex("[0-9]+")))
    val candidates = dump.lineSequence().filter {
        val transports = Regex("Transports: ([A-Z_|]+)").find(it)?.groupValues?.get(1)?.split('|')
        transports?.contains("VPN") == true &&
            (it.contains("network{$netID}") || it.contains("- $netID]")) && it.contains("Uids:")
    }.toList()
    check(candidates.size == 1) { "cannot bind one real VPN UID-range snapshot to the active network" }
    val match = checkNotNull(Regex("Uids: *<\\{([0-9, \\-]+)\\}>").find(candidates.single())) { "unsupported Android VPN UID-range representation" }
    return match.groupValues[1].split(',').map {
        val ends = it.trim().split('-').map(String::toLong)
        check(ends.size in 1..2 && ends[0] >= 0 && ends.last() >= ends.first())
        ends.first()..ends.last()
    }
}
