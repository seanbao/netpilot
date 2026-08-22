package app.netpilot.android

import android.content.Context
import android.os.Bundle
import android.util.Base64
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.*
import com.google.protobuf.ByteString
import io.nekohasekai.netpilot.Netpilot
import java.io.ByteArrayOutputStream
import java.io.File
import java.security.MessageDigest
import java.util.UUID
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith

/**
 * Opt in with netpilotDailyUse=true after the real Host is stopped. Uses the production no-backup
 * database and binary ABI, retaining every pre-existing profile. Core reload is an in-process owner
 * reopen, not Android process death. URL rejection is tested without making an Internet request.
 * The fresh production RuleDraft file must already be present/canonical; absence is a precondition
 * failure, never pre-created, unlinked or restored to satisfy a private-byte retention comparison.
 */
@RunWith(AndroidJUnit4::class)
class AndroidDailyUseInstrumentedTest {
    @Test
    fun productionConfigurationLifecycleAndPrivateWorkingDocumentsSurviveReopen() {
        assumeTrue(
            "dedicated daily-use physical acceptance only",
            InstrumentationRegistry.getArguments().getString("netpilotDailyUse") == "true",
        )
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext.applicationContext
        // A fresh existing global file is required: no pre-created empty container,
        // snapshot restoration or out-of-store unlink can manufacture raw retention.
        val drafts = OwnedDailyUseDrafts(File(context.noBackupFilesDir, "netpilot-rule-drafts/documents.pb"))
        val host = ProductionControlV1ConnectedTestClient(context)
        val originalHost = host.tunnelStatus()
        val originalPending = host.readTargetIntentSnapshot()
        val stopped = OwnedStoppedFixtureCustody(originalHost, originalPending)
        val originalPreferences = host.uiPreferences().toBuilder().clearGeneration().build()
        fun requireQuiet() {
            stopped.beforeStart(host.tunnelStatus(), host.readTargetIntentSnapshot()) // Read-only; this scenario never calls Start/Stop.
            val worker = AndroidNetpilotTunnelNativeWorker.state()
            check(AndroidVpnProcessController.activeService == null &&
                AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources == null &&
                AndroidVpnProcessController.nativeRuntimeResourceEvidence() == null &&
                !worker.operationActive && worker.acceptedOperationCount.toLong() == 0L && !worker.restartRequired) {
                "actual native resources remain; do not close Core or mutate a user-owned runtime"
            }
            check(host.uiPreferences().toBuilder().clearGeneration().build() == originalPreferences)
        }
        requireQuiet()
        AndroidNetpilotCoreRuntime.ensureInitialized(context)
        var core = CoreControlV1ConnectedTestClient(context)
        val before = catalog(core)
        val originalActive = before.first
        val originalProfiles = before.second.associate { it.id to it.contentSha256 }
        val profileCustody = OwnedDailyUseProfiles(originalActive, before.second)
        val originalLifecycles = before.second.associate { it.id to lifecycle(core, it.id) }
        fun requireOriginalConfiguration() {
            for ((id, expected) in originalLifecycles) check(lifecycle(core, id) == expected) {
                "original subscription/history/configuration changed; do not delete or restore over it"
            }
        }
        val coreFence = OwnedDailyUseCoreFence(before.stateVersion)
        fun mutateOwned(client: CoreControlV1ConnectedTestClient, request: ExecuteRequest, lease: ProfileContentLease? = null) =
            mutate(client, request, lease, coreFence, ::requireQuiet)
        fun remember(id: String, expectedContent: String, created: Boolean = false) {
            coreFence.requireOpen(); requireQuiet()
            val current = catalog(core)
            coreFence.requireAcknowledgedSnapshot(current.stateVersion)
            if (created) profileCustody.register(id, expectedContent, current.first, current.second)
            else profileCustody.changed(id, expectedContent, current.first, current.second)
            drafts.owned(id, dailyDrafts(AndroidDailyUseProcessRuntime.acquire(context), id))
        }
        val createdProfiles = mutableListOf<String>()
        val checkpoints = JSONArray()
        val runID = UUID.randomUUID().toString().replace("-", "")
        val sourceName = "daily-use-$runID.yaml"
        // Multiple export reads are required even for this deliberately small, non-secret fixture.
        val originalYAML = "# $runID\nproxies: []\nproxy-groups: []\nrules: []\n"
        val updatedYAML = "# updated-$runID\nproxies: []\nproxy-groups: []\nrules: []\n"
        val daily = AndroidDailyUseProcessRuntime.acquire(context)
        var completed = false
        var primaryFailure: Throwable? = null
        try {
            val profileID = saveFixtureProfile(core, sourceName, originalYAML, coreFence, ::requireQuiet).profileId
            assertTrue(profileID.isNotBlank() && profileID !in originalProfiles)
            createdProfiles += profileID
            remember(profileID, sha256(originalYAML.toByteArray(Charsets.UTF_8)), created = true)
            val direct = PathRef.newBuilder().setType(PathType.PATH_TYPE_DIRECT).build()
            committed(mutateOwned(core, ExecuteRequest.newBuilder().setUpsertRuleOverlay(
                UpsertRuleOverlayRequest.newBuilder().setProfileId(profileID)
                    .setExpectedConfigurationRevision(lifecycle(core, profileID).configurationRevision)
                    .setCreate(RuleOverlayCommand.newBuilder()
                        .setName("daily-use fixture rule").setEnabled(true)
                        .setKind(RuntimeMatchKind.RUNTIME_MATCH_KIND_DOMAIN).setValue("daily-use.example")
                        .addCandidatePaths(direct).setFixedPath(direct)
                        .setStrategy(RuntimeStrategy.RUNTIME_STRATEGY_MANUAL_ORDER).setCacheTtlSeconds(3600)),
            ).build()).upsertRuleOverlay)
            remember(profileID, sha256(originalYAML.toByteArray(Charsets.UTF_8)))
            val scope = AppVpnScope.newBuilder().setMode(AppVpnScopeMode.APP_VPN_SCOPE_MODE_EXCLUDE)
                .addPackageNames("org.example.netpilot.fixture").build()
            committed(mutateOwned(core, ExecuteRequest.newBuilder().setUpdateAppVpnScope(
                UpdateAppVpnScopeRequest.newBuilder().setProfileId(profileID).setScope(scope)
                    .setExpectedConfigurationRevision(lifecycle(core, profileID).configurationRevision),
            ).build()).updateAppVpnScope)
            remember(profileID, sha256(originalYAML.toByteArray(Charsets.UTF_8)))
            val subscriptionURL = "https://example.com/netpilot-$runID?token=$runID"
            committed(mutateOwned(core, ExecuteRequest.newBuilder().setUpdateProfileSubscription(
                UpdateProfileSubscriptionRequest.newBuilder().setProfileId(profileID).setUrl(subscriptionURL)
                    .setExpectedConfigurationRevision(lifecycle(core, profileID).configurationRevision),
            ).build()).updateProfileSubscription)
            remember(profileID, sha256(originalYAML.toByteArray(Charsets.UTF_8)))
            val desiredBefore = runtime(core, profileID)
            assertEquals(1, desiredBefore.ruleOverlaysCount)
            val exported = backup(core, profileID)
            assertTrue("backup must require multiple bounded reads", exported.second > 1)
            assertFalse("portable backup must omit the subscription URL", exported.first.contains(subscriptionURL))
            checkpoints.put("chunked_backup_excludes_subscription_url")

            val backupLease = core.stageProfileContent(exported.first)
            val restore = ProfileUpdateCommand.newBuilder().setKind(ProfileUpdateKind.PROFILE_UPDATE_KIND_BACKUP)
                .setContentDescriptor(backupLease.descriptor).build()
            val restoredID: String
            var backupFailure: Throwable? = null
            try {
                val countBeforePreview = catalog(core).second.size
                val preview = preview(core, restore, backupLease)
                assertEquals(1, preview.restoredRuleCount)
                assertFalse(preview.preservesUserConfiguration)
                assertEquals("preview must not create a profile", countBeforePreview, catalog(core).second.size)
                val applied = mutateOwned(core, ExecuteRequest.newBuilder().setApplyProfileUpdate(
                    ApplyProfileUpdateRequest.newBuilder().setCommand(restore),
                ).build(), backupLease).applyProfileUpdate
                committed(applied)
                restoredID = applied.profileId
                assertTrue(restoredID.isNotBlank() && restoredID != profileID && restoredID !in originalProfiles)
                createdProfiles += restoredID
                remember(restoredID, sha256(originalYAML.toByteArray(Charsets.UTF_8)), created = true)
            } catch (failure: Throwable) { backupFailure = failure; throw failure }
            finally { releaseLease(core, backupLease, backupFailure, coreFence) }
            assertRestored(core, restoredID, originalYAML, desiredBefore, scope)
            assertFalse(lifecycle(core, restoredID).hasSubscription())
            checkpoints.put("preview_then_restore_new_profile_with_policy_rules_scope")

            requireQuiet(); coreFence.beginClose()
            assertEquals(CoreLifecycleState.CORE_LIFECYCLE_STATE_CLOSED, core.closeCore().state)
            coreFence.closed(); coreFence.beginReopen()
            core = reopenedCore(context)
            coreFence.reopened(catalog(core).stateVersion); requireQuiet()
            assertRestored(core, restoredID, originalYAML, desiredBefore, scope)
            assertEquals(subscriptionURL, lifecycle(core, profileID).subscription.url)
            checkpoints.put("production_core_owner_reopen_preserves_restored_configuration")

            val changedLease = core.stageProfileContent(updatedYAML)
            var changedLeaseFailure: Throwable? = null
            try {
                val command = ProfileUpdateCommand.newBuilder().setProfileId(profileID)
                    .setExpectedConfigurationRevision(lifecycle(core, profileID).configurationRevision)
                    .setKind(ProfileUpdateKind.PROFILE_UPDATE_KIND_YAML).setSourceName(sourceName)
                    .setContentDescriptor(changedLease.descriptor).build()
                assertTrue(preview(core, command, changedLease).preservesUserConfiguration)
                committed(mutateOwned(core, ExecuteRequest.newBuilder().setApplyProfileUpdate(
                    ApplyProfileUpdateRequest.newBuilder().setCommand(command),
                ).build(), changedLease).applyProfileUpdate)
            } catch (failure: Throwable) { changedLeaseFailure = failure; throw failure }
            finally { releaseLease(core, changedLease, changedLeaseFailure, coreFence) }
            remember(profileID, sha256(updatedYAML.toByteArray(Charsets.UTF_8)))
            assertStoredYAML(core, profileID, updatedYAML)
            assertEquals(desiredBefore.ruleOverlaysList, runtime(core, profileID).ruleOverlaysList)
            val changed = lifecycle(core, profileID)
            assertTrue(changed.revisionsCount in 1..5)
            assertEquals(sha256(originalYAML.toByteArray(Charsets.UTF_8)), changed.revisionsList.first().contentSha256)
            val rollback = ProfileUpdateCommand.newBuilder().setProfileId(profileID)
                .setExpectedConfigurationRevision(changed.configurationRevision)
                .setKind(ProfileUpdateKind.PROFILE_UPDATE_KIND_REVISION)
                .setRevisionId(changed.revisionsList.first().revisionId).build()
            assertEquals(1, preview(core, rollback).restoredRuleCount)
            committed(mutateOwned(core, ExecuteRequest.newBuilder().setApplyProfileUpdate(
                ApplyProfileUpdateRequest.newBuilder().setCommand(rollback),
            ).build()).applyProfileUpdate)
            remember(profileID, sha256(originalYAML.toByteArray(Charsets.UTF_8)))
            assertRestored(core, profileID, originalYAML, desiredBefore, scope)
            checkpoints.put("yaml_update_preserves_overrides_and_history_rollback_restores_previous")

            val beforeRejectedUpdate = lifecycle(core, profileID)
            val beforeRejectedRules = runtime(core, profileID).ruleOverlaysList
            val unsafeURL = "http://example.com/netpilot-$runID?token=$runID"
            val rejectedFetch = runCatching {
                daily.execute(ExecuteRequest.newBuilder().setFetchProfileSubscription(
                    FetchProfileSubscriptionRequest.newBuilder().setUrl(unsafeURL)
                        .setExpectedUrlSha256(sha256(unsafeURL.toByteArray(Charsets.UTF_8))),
                ).build())
            }.exceptionOrNull()
            assertHostRejection(rejectedFetch, ErrorCode.ERROR_CODE_INVALID_ARGUMENT, runID)
            val malformedLease = core.stageProfileContent("proxies: [")
            var malformedLeaseFailure: Throwable? = null
            try {
                val invalidCommand = ProfileUpdateCommand.newBuilder().setProfileId(profileID)
                    .setExpectedConfigurationRevision(beforeRejectedUpdate.configurationRevision)
                    .setKind(ProfileUpdateKind.PROFILE_UPDATE_KIND_YAML).setSourceName(sourceName)
                    .setSubscriptionUrlSha256(beforeRejectedUpdate.subscription.urlSha256)
                    .setContentDescriptor(malformedLease.descriptor).build()
                val request = core.readEnvelope(ExecuteRequest.newBuilder().setPreviewProfileUpdate(
                    PreviewProfileUpdateRequest.newBuilder().setCommand(invalidCommand),
                ).build()).toBuilder().setProfileContentLease(malformedLease).build()
                val response = ResponseEnvelope.parseFrom(Netpilot.executeCoreControlV1(request.toByteArray()))
                assertEquals(request.requestId, response.requestId)
                assertTrue("malformed subscription YAML must be rejected before commit", response.hasError())
                assertEquals(ErrorCode.ERROR_CODE_INVALID_ARGUMENT, response.error.code)
                assertEquals(ErrorOrigin.ERROR_ORIGIN_CORE, response.error.origin)
                assertFalse(response.error.message.contains(runID))
            } catch (failure: Throwable) { malformedLeaseFailure = failure; throw failure }
            finally { releaseLease(core, malformedLease, malformedLeaseFailure, coreFence) }
            assertEquals(beforeRejectedUpdate, lifecycle(core, profileID))
            assertEquals(beforeRejectedRules, runtime(core, profileID).ruleOverlaysList)
            assertStoredYAML(core, profileID, originalYAML)
            checkpoints.put("subscription_url_and_yaml_rejection_preserve_configuration_and_rules")

            verifyDraftPersistenceAndCAS(context, daily, profileID, runID, drafts)
            checkpoints.put("private_draft_reopen_idempotency_and_compare_and_swap")
            val installed = daily.execute(ExecuteRequest.newBuilder().setListInstalledApps(
                ListInstalledAppsRequest.getDefaultInstance(),
            ).build()).listInstalledApps
            assertTrue("physical launcher inventory must contain an application", installed.appsCount in 1..512)
            assertEquals(installed.appsCount, installed.appsList.map { it.packageName }.distinct().size)
            assertTrue(installed.appsList.all { it.packageName != context.packageName && it.label.isNotBlank() && it.label.length <= 200 })
            checkpoints.put("production_installed_launcher_apps_bounded_and_unique")
            completed = true
        } catch (failure: Throwable) {
            primaryFailure = failure
            throw failure
        } finally {
            val cleanup = runCatching {
                coreFence.requireOpen(); requireQuiet()
                createdProfiles.asReversed().forEach { profileID ->
                    // Never adopt later draft IDs or profile metadata while cleaning up.
                    deleteFixtureDrafts(daily, profileID, drafts)
                    drafts.unchangedOriginals(); requireOriginalConfiguration()
                    deleteFixtureProfile(core, profileID, profileCustody, coreFence, ::requireQuiet)
                }
                val after = catalog(core)
                coreFence.requireAcknowledgedSnapshot(after.stateVersion)
                profileCustody.complete(after.first, after.second)
                requireOriginalConfiguration(); drafts.complete(); requireQuiet()
            }
            val evidence = JSONObject().put("schema_version", 1)
                .put("status", if (completed && cleanup.isSuccess) "passed" else "failed")
                .put("storage", "production_no_backup_core_and_host")
                .put("core_reopen", "in_process_owner_reopen")
                .put("network_download_success", "not_run")
                .put("checkpoints", checkpoints)
                .put("fixture_profiles_created", createdProfiles.size)
                .put("cleanup", if (cleanup.isSuccess) "passed" else "failed")
                .put("original_active_restored", cleanup.isSuccess)
                .put("core_owner_state", coreFence.ownerState)
                .put("core_mutation_unknown", coreFence.unresolvedMutation != null)
            coreFence.unresolvedMutation?.let { evidence.put("original_unknown_core_ref_protobuf_base64",
                Base64.encodeToString(it.toByteArray(), Base64.NO_WRAP)) }
            val evidenceFailure = runCatching {
                instrumentation.sendStatus(2, Bundle().apply { putString("netpilotDailyUseEvidence", evidence.toString()) })
            }.exceptionOrNull()
            val cleanupFailure = cleanup.exceptionOrNull()
            val originalFailure = primaryFailure
            if (originalFailure != null) {
                cleanupFailure?.let { if (it !== originalFailure) originalFailure.addSuppressed(it) }
                evidenceFailure?.let { if (it !== originalFailure) originalFailure.addSuppressed(it) }
            } else if (cleanupFailure != null) {
                evidenceFailure?.let { if (it !== cleanupFailure) cleanupFailure.addSuppressed(it) }
                throw cleanupFailure
            } else evidenceFailure?.let { throw it }
        }
    }

    private fun verifyDraftPersistenceAndCAS(context: Context, daily: AndroidControlV1DailyUseOperations, profileID: String, runID: String, drafts: OwnedDailyUseDrafts) {
        val timestamp = System.currentTimeMillis() - 1000
        fun document(writeID: String, value: String) = RuleDraftDocument.newBuilder()
            .setProfileId(profileID).setRuleId("").setWriteId(writeID).setUpdatedUnixMs(timestamp)
            .setJson(ByteString.copyFromUtf8(JSONObject().put("updatedAtMs", timestamp).put("fixture", value).toString())).build()
        val first = document("draft-$runID-a", "first")
        fun write(value: RuleDraftDocument, expected: String = ""): RuleDraftDocument {
            // Preserve complete intended bytes before a potentially uncertain local write.
            drafts.intend(value)
            return daily.execute(ExecuteRequest.newBuilder().setWriteRuleDraft(WriteRuleDraftRequest.newBuilder()
                .setDocument(value).setExpectedWriteId(expected)).build()).writeRuleDraft.document
        }
        assertEquals(first, write(first))
        assertEquals("same write identity must replay its receipt", first, write(first))
        val file = File(context.noBackupFilesDir, "netpilot-rule-drafts/documents.pb")
        assertTrue(file.isFile)
        val reopened = AndroidRuleDraftStore(file)
        val key = ReadRuleDraftRequest.newBuilder().setProfileId(profileID).setRuleId("").build()
        assertEquals(listOf(first), reopened.read(key).documentsList)
        val second = document("draft-$runID-b", "second")
        assertEquals(second, write(second, first.writeId))
        assertHostRejection(
            runCatching { daily.execute(ExecuteRequest.newBuilder().setWriteRuleDraft(WriteRuleDraftRequest.newBuilder()
                .setDocument(document("draft-$runID-c", "stale")).setExpectedWriteId(first.writeId)).build()) }.exceptionOrNull(),
            ErrorCode.ERROR_CODE_FAILED_PRECONDITION, runID,
        )
        val staleDelete = DeleteRuleDraftRequest.newBuilder()
            .setKey(RuleDraftKey.newBuilder().setProfileId(profileID).setRuleId(""))
            .setExpectedWriteId(first.writeId).build()
        assertHostRejection(
            runCatching { daily.execute(ExecuteRequest.newBuilder().setDeleteRuleDraft(staleDelete).build()) }.exceptionOrNull(),
            ErrorCode.ERROR_CODE_FAILED_PRECONDITION, runID,
        )
        assertEquals(listOf(second), reopened.read(key).documentsList)
        daily.execute(ExecuteRequest.newBuilder().setDeleteRuleDraft(staleDelete.toBuilder()
            .setExpectedWriteId(second.writeId)).build())
        assertEquals(0, AndroidRuleDraftStore(file).read(key).documentsCount)
    }

    private fun assertHostRejection(failure: Throwable?, expectedCode: ErrorCode, runID: String) {
        assertTrue("production Host must return a typed operation failure", failure is AndroidControlV1OperationException)
        val typed = failure as AndroidControlV1OperationException
        assertEquals(expectedCode, typed.code)
        assertEquals(ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST, typed.origin)
        assertFalse("Host error must not expose URL credentials or draft identities", typed.message.contains(runID))
    }

    private fun deleteFixtureProfile(core: CoreControlV1ConnectedTestClient, profileID: String,
        custody: OwnedDailyUseProfiles, fence: OwnedDailyUseCoreFence, requireQuiet: () -> Unit) {
        fence.requireOpen(); requireQuiet()
        val current = catalog(core)
        fence.requireAcknowledgedSnapshot(current.stateVersion)
        val summary = custody.beforeDelete(profileID, current.first, current.second)
        val deleted = mutate(core, ExecuteRequest.newBuilder().setDeleteProfile(DeleteProfileRequest.newBuilder()
            .setProfileId(profileID).setOwner(ProfileCatalogMutationOwner.newBuilder()
                .setCatalogStateVersion(current.stateVersion).setCatalogActiveProfileId(current.first).setSummary(summary))).build(),
            null, fence, requireQuiet).deleteProfile
        assertEquals(profileID, deleted.profileId)
        assertTrue(deleted.hasMutation())
        assertEquals(MutationState.MUTATION_STATE_COMMITTED, deleted.mutation.state)
        val after = catalog(core)
        fence.requireAcknowledgedSnapshot(after.stateVersion)
        custody.deleted(profileID, after.first, after.second)
    }

    private fun dailyDrafts(daily: AndroidControlV1DailyUseOperations, profileID: String) = daily.execute(
        ExecuteRequest.newBuilder().setReadRuleDraft(ReadRuleDraftRequest.newBuilder().setProfileId(profileID)).build()).readRuleDraft.documentsList

    private fun deleteFixtureDrafts(daily: AndroidControlV1DailyUseOperations, profileID: String, custody: OwnedDailyUseDrafts) {
        val documents = custody.owned(profileID, dailyDrafts(daily, profileID))
        documents.forEach { document ->
            daily.execute(ExecuteRequest.newBuilder().setDeleteRuleDraft(DeleteRuleDraftRequest.newBuilder()
                .setKey(RuleDraftKey.newBuilder().setProfileId(profileID).setRuleId(document.ruleId))
                .setExpectedWriteId(document.writeId)).build())
        }
        check(custody.owned(profileID, dailyDrafts(daily, profileID)).isEmpty())
    }

    private fun lifecycle(core: CoreControlV1ConnectedTestClient, profileID: String): GetProfileLifecycleResponse =
        core.execute(core.readEnvelope(ExecuteRequest.newBuilder().setGetProfileLifecycle(
            GetProfileLifecycleRequest.newBuilder().setProfileId(profileID),
        ).build())).getProfileLifecycle

    private fun runtime(core: CoreControlV1ConnectedTestClient, profileID: String): RuntimeConfigResponse =
        core.execute(core.readEnvelope(ExecuteRequest.newBuilder().setGetRuntimeConfig(
            RuntimeConfigRequest.newBuilder().setProfileId(profileID)
                .setObservationLimit(1).setMetricSampleLimit(1).setChangeHistoryLimit(1),
        ).build())).getRuntimeConfig

    private fun backup(core: CoreControlV1ConnectedTestClient, profileID: String): Pair<String, Int> {
        val owner = lifecycle(core, profileID).configurationRevision
        val bytes = ByteArrayOutputStream()
        var descriptor: ProfileContentDescriptor? = null
        var chunks = 0
        repeat(32768) {
            val response = core.execute(core.readEnvelope(ExecuteRequest.newBuilder().setGetProfileRevision(
                GetProfileRevisionRequest.newBuilder().setProfileId(profileID).setExpectedConfigurationRevision(owner)
                    .setOffsetBytes(bytes.size().toLong()).setMaxChunkBytes(256),
            ).build())).getProfileRevision
            assertTrue(response.hasBackupDescriptor())
            val expected = descriptor ?: response.backupDescriptor.also { descriptor = it }
            assertEquals(expected, response.backupDescriptor)
            assertEquals(bytes.size().toLong(), response.offsetBytes)
            assertTrue(response.chunk.size() in 1..256)
            assertTrue(bytes.size().toLong() + response.chunk.size() <= expected.contentSizeBytes)
            assertTrue(expected.contentSizeBytes in 1..(4L * 1024 * 1024))
            bytes.write(response.chunk.toByteArray())
            chunks++
            assertEquals(bytes.size().toLong() == expected.contentSizeBytes, response.complete)
            if (response.complete) {
                val body = bytes.toByteArray()
                assertEquals(expected.contentSha256, sha256(body))
                return body.toString(Charsets.UTF_8) to chunks
            }
        }
        error("bounded backup read did not complete")
    }

    private fun preview(core: CoreControlV1ConnectedTestClient, command: ProfileUpdateCommand, lease: ProfileContentLease? = null): PreviewProfileUpdateResponse {
        val request = core.readEnvelope(ExecuteRequest.newBuilder().setPreviewProfileUpdate(
            PreviewProfileUpdateRequest.newBuilder().setCommand(command),
        ).build()).toBuilder()
        lease?.let { request.profileContentLease = it }
        return core.execute(request.build()).previewProfileUpdate
    }

    private fun mutate(core: CoreControlV1ConnectedTestClient, request: ExecuteRequest, lease: ProfileContentLease?, fence: OwnedDailyUseCoreFence, requireQuiet: () -> Unit): ExecuteResponse {
        val now = System.currentTimeMillis()
        val expires = now + 24L * 60 * 60 * 1000
        val reference = MutationRef.newBuilder()
            .setLogicalId("m1:$now:$expires:${UUID.randomUUID().toString().replace("-", "")}")
            .setOperation(Operation.forNumber(request.operationCase.number))
            .setPayloadFingerprint(AndroidControlV1MutationCanonicalizer.canonicalize(request).fingerprint)
            .setCreatedUnixMs(now).setExpiresUnixMs(expires).build()
        val envelope = core.readEnvelope(request).toBuilder().setMutationRef(reference)
        lease?.let { envelope.profileContentLease = it }
        requireQuiet(); fence.requireAcknowledgedSnapshot(catalog(core).stateVersion)
        fence.beginMutation(reference)
        val result = core.execute(envelope.build())
        val receipt = when (request.operationCase) {
            ExecuteRequest.OperationCase.SAVE_PROFILE -> result.saveProfile.mutation
            ExecuteRequest.OperationCase.UPSERT_RULE_OVERLAY -> result.upsertRuleOverlay.mutation
            ExecuteRequest.OperationCase.UPDATE_APP_VPN_SCOPE -> result.updateAppVpnScope.mutation
            ExecuteRequest.OperationCase.UPDATE_PROFILE_SUBSCRIPTION -> result.updateProfileSubscription.mutation
            ExecuteRequest.OperationCase.APPLY_PROFILE_UPDATE -> result.applyProfileUpdate.mutation
            ExecuteRequest.OperationCase.DELETE_PROFILE -> result.deleteProfile.mutation
            else -> error("unreviewed daily-use mutation remains unresolved")
        }
        fence.committed(receipt)
        return result
    }

    private fun saveFixtureProfile(core: CoreControlV1ConnectedTestClient, source: String, yaml: String,
        fence: OwnedDailyUseCoreFence, requireQuiet: () -> Unit): SaveProfileResponse {
        val lease = core.stageProfileContent(yaml)
        var primary: Throwable? = null
        try {
            val command = ExecuteRequest.newBuilder().setSaveProfile(SaveProfileRequest.newBuilder().setSourceName(source)
                .setContentDescriptor(lease.descriptor).setInitialRoutingPolicy(InitialRoutingPolicySelection.newBuilder()
                    .setBuiltIn(SelectBuiltInPolicyCommand.newBuilder().setRef(BuiltInPolicyRef.newBuilder()
                        .setId("smart-balanced-v1")
                        .setVersion(2))
                        .setExpectedProfileContentSha256(lease.descriptor.contentSha256)))).build()
            return mutate(core, command, lease, fence, requireQuiet).saveProfile
        } catch (failure: Throwable) { primary = failure; throw failure }
        finally { releaseLease(core, lease, primary, fence) }
    }

    private fun releaseLease(core: CoreControlV1ConnectedTestClient, lease: ProfileContentLease, primary: Throwable?, fence: OwnedDailyUseCoreFence) {
        val failure = runCatching {
            fence.requireOpen() // An unknown Core outcome cannot authorize another Core initializer or cleanup call.
            core.releaseProfileContent(lease)
        }.exceptionOrNull() ?: return
        if (primary == null) throw failure
        if (failure !== primary) primary.addSuppressed(failure)
    }

    private fun committed(result: RuntimeMutationResponse) {
        assertTrue(result.hasMutation())
        assertEquals(MutationState.MUTATION_STATE_COMMITTED, result.mutation.state)
        assertTrue(result.profileId.isNotBlank())
    }

    private fun assertStoredYAML(core: CoreControlV1ConnectedTestClient, profileID: String, expected: String) {
        val sha = sha256(expected.toByteArray(Charsets.UTF_8))
        val value = core.getProfileContent(profileID, sha)
        assertEquals(sha, value.contentSha256)
        assertTrue("fixture YAML bytes changed", value.content == expected)
    }

    private fun assertRestored(core: CoreControlV1ConnectedTestClient, profileID: String, yaml: String, before: RuntimeConfigResponse, scope: AppVpnScope) {
        assertStoredYAML(core, profileID, yaml)
        val after = runtime(core, profileID)
        assertEquals(before.ruleOverlaysList.map { it.toBuilder().clearProfileId().build() }, after.ruleOverlaysList.map { it.toBuilder().clearProfileId().build() })
        // A restored profile gets a new identity and therefore a new canonical policy digest.
        // Compare every policy setting after removing only that identity and its derived hash.
        fun settings(value: RoutingPolicyBundle) = value.toBuilder().clearProfileId().clearPolicySha256()
            .setRuntimePolicy(value.runtimePolicy.toBuilder().clearProfileId()).build()
        assertTrue(after.routingPolicy.policySha256.matches(Regex("sha256:[0-9a-f]{64}")))
        assertEquals(settings(before.routingPolicy), settings(after.routingPolicy))
        val actualScope = core.execute(core.readEnvelope(ExecuteRequest.newBuilder().setGetAppVpnScope(
            GetAppVpnScopeRequest.newBuilder().setProfileId(profileID),
        ).build())).getAppVpnScope.scope
        assertEquals(scope, actualScope)
    }

    private fun reopenedCore(context: Context): CoreControlV1ConnectedTestClient {
        val owner = AndroidProcessCoreRuntime<Context> { candidate ->
            AndroidCoreInitializer(
                dataDirProvider = { File(candidate.applicationContext.noBackupFilesDir, "netpilot").absolutePath },
                setupRuntime = { NetpilotRuntime.setup(candidate.applicationContext) },
                lifecycle = AndroidBinaryCoreLifecycleClient(executeCoreControlV1 = Netpilot::executeCoreControlV1),
            )
        }
        owner.ensureInitialized(context)
        return CoreControlV1ConnectedTestClient(context) { owner.ensureInitialized(context) }
    }

    private data class DailyCatalog(val first: String, val second: List<ProfileSummary>, val stateVersion: StateVersion)
    private fun catalog(core: CoreControlV1ConnectedTestClient): DailyCatalog {
        val profiles = mutableListOf<ProfileSummary>()
        var token = ""
        var active: String? = null
        var owner: StateVersion? = null
        val visited = HashSet<String>()
        repeat(32) {
            val page = core.listProfiles(ListProfilesRequest.newBuilder().setPageSize(256).setPageToken(token).build())
            if (active == null) active = page.activeProfileId else assertEquals(active, page.activeProfileId)
            if (owner == null) owner = page.stateVersion else assertEquals(owner, page.stateVersion)
            profiles.addAll(page.profilesList)
            token = page.nextPageToken
            if (token.isEmpty()) return DailyCatalog(requireNotNull(active), profiles, requireNotNull(owner))
            check(visited.add(token)) { "catalogue continuation repeated" }
        }
        error("catalogue exceeds bounded instrumentation inventory")
    }

    private fun sha256(bytes: ByteArray): String = "sha256:" + MessageDigest.getInstance("SHA-256").digest(bytes).toLowercaseHex()
}
