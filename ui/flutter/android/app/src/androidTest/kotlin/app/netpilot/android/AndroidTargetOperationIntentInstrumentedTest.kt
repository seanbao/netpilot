package app.netpilot.android

import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.*
import java.io.File
import java.util.UUID
import org.junit.Assert.*
import org.junit.Test
import org.junit.runner.RunWith

/** Exercises Android's real Os/fsync and file locks, without native/Core commands. */
@RunWith(AndroidJUnit4::class)
class AndroidTargetOperationIntentInstrumentedTest {
    @Test
    fun productionGlobalSlotCanBeReadWithoutChangingAnExistingIntent() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val file = File(context.noBackupFilesDir, "netpilot-target-intent/intent.pb")
        val before = file.takeIf { it.exists() }?.readBytes()
        try {
            val snapshot = Wire(file).execute(read()).snapshot
            assertTrue(AndroidTargetOperationIntentValidation.revision(snapshot.revision))
            if (snapshot.hasIntent()) {
                AndroidTargetOperationIntentValidation.intent(snapshot.intent)
            }
        } finally {
            // Read may establish the private directory/lock, but must never
            // rewrite, clear, or manufacture the user's global pending record.
            if (before == null) assertFalse("read created a pending record", file.exists())
            else assertArrayEquals("global pending record changed", before, file.readBytes())
        }
    }

    @Test
    fun isolatedPrivateSlotSurvivesReloadAndExactConditionalDeleteOnAndroid() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val directory = File(context.noBackupFilesDir, "target-intent-probe-${UUID.randomUUID()}")
        val file = File(directory, "intent.pb")
        try {
            // No injected syncDirectory: these calls use Android Os.open /
            // Os.fstat / Os.fsync and FileChannel.lock in production storage.
            val wire = Wire(file)
            for (intent in listOf(clearMetadata(), temporaryMetadata(true), temporaryMetadata(false), verificationMetadata(false), verificationMetadata(true))) {
                val empty = wire.execute(read()).snapshot
                assertFalse(empty.hasIntent())
                val create = TargetOperationIntentRequest.newBuilder().setCreate(
                    CreateTargetOperationIntent.newBuilder().setExpectedRevision(empty.revision).setIntent(intent),
                ).build()
                val saved = wire.execute(create).snapshot
                val savedBytes = file.readBytes()
                assertEquals(intent, saved.intent)
                val reloaded = Wire(file).execute(read()).snapshot
                assertEquals(saved, reloaded)
                assertEquals(saved, Wire(file).execute(create).snapshot)
                assertArrayEquals(savedBytes, file.readBytes())
                val delete = TargetOperationIntentRequest.newBuilder().setDelete(
                    DeleteTargetOperationIntent.newBuilder().setExpectedRevision(saved.revision)
                        .setExpectedIntentId(saved.intent.intentId)
                        .setExpectedIntentSha256(AndroidTargetOperationIntentStore.intentSHA256(saved.intent)),
                ).build()
                val deleted = Wire(file).execute(delete).snapshot
                assertFalse(deleted.hasIntent())
                assertNotEquals(saved.revision, deleted.revision)
                assertEquals(deleted, Wire(file).execute(read()).snapshot)
                assertEquals(deleted, Wire(file).execute(delete).snapshot)
            }
        } finally {
            // Only this test's unique directory is removed. The global slot,
            // profile/catalog, tunnel, journals and application data remain intact.
            if (directory.exists()) assertTrue(directory.deleteRecursively())
        }
    }

    private fun verificationMetadata(rulePaths: Boolean): TargetOperationIntent {
        val now = System.currentTimeMillis()
        val nonce = UUID.randomUUID().toString().replace("-", "")
        val begin = ruleSelectionMetadataBegin(now, nonce).toBuilder()
            .setUseRulePaths(rulePaths).apply { if (!rulePaths) addCandidateTags("DIRECT") }.build()
        return TargetOperationIntent.newBuilder().setIntentId("toi1_$nonce").setCreatedUnixMs(now)
            .setProfileDisplayName("Isolated verification metadata; never executed").setVerification(begin).build()
    }

    private fun read() = TargetOperationIntentRequest.newBuilder().setRead(true).build()

    private fun clearMetadata(): TargetOperationIntent {
        val now = System.currentTimeMillis()
        val expires = now + 30L * 24 * 60 * 60 * 1000
        val nonce = UUID.randomUUID().toString().replace("-", "")
        val command = ClearRuntimeTargetEvidenceRequest.newBuilder().setProfileId("instrumentation-metadata-only")
            .setExpectedConfigurationRevision("sha256:" + "a".repeat(64))
            .setExpectedScopeIdentitySha256("sha256:" + "b".repeat(64))
            .setExpectedScopeEpoch(1).setExpectedTargetEpoch(1)
            .setTarget(RuntimeTargetIdentity.newBuilder().setKind("domain").setValue("example.test")
                .setPort(443).setProtocol("tcp").setFamily("any")).build()
        val fingerprint = AndroidControlV1MutationCanonicalizer.canonicalize(
            ExecuteRequest.newBuilder().setClearRuntimeTargetEvidence(command).build(),
        ).fingerprint
        return TargetOperationIntent.newBuilder().setIntentId("toi1_$nonce").setCreatedUnixMs(now)
            .setProfileDisplayName("Instrumentation metadata only")
            .setClear(PendingTargetClearIntent.newBuilder().setCommand(command).setMutationRef(
                MutationRef.newBuilder().setOperation(Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE)
                    .setLogicalId("m1:$now:$expires:$nonce").setCreatedUnixMs(now).setExpiresUnixMs(expires)
                    .setPayloadFingerprint(fingerprint),
            )).build()
    }

    private fun temporaryMetadata(apply: Boolean): TargetOperationIntent {
        val now = System.currentTimeMillis()
        val expires = now + 60_000L
        val nonce = UUID.randomUUID().toString().replace("-", "")
        val profile = "instrumentation-metadata-only"
        val hash = "sha256:" + "a".repeat(64)
        val target = RuntimeTargetIdentity.newBuilder().setKind("domain").setValue("example.test")
            .setPort(443).setProtocol("tcp").setFamily("any").build()
        val scope = RuntimeTemporaryTargetMatchScope.newBuilder().setExactTarget(target).build()
        val path = PathRef.newBuilder().setType(PathType.PATH_TYPE_DIRECT).build()
        val command = if (apply) ExecuteRequest.newBuilder().setApplyRuntimeTemporaryTargetRoute(
            ApplyRuntimeTemporaryTargetRouteRequest.newBuilder().setProfileId(profile)
                .setPreviewId("ttrp1:" + "a".repeat(32)).setPreviewSha256(hash).setExpectedSlotRevision(hash),
        ).build() else ExecuteRequest.newBuilder().setRevokeRuntimeTemporaryTargetRoute(
            RevokeRuntimeTemporaryTargetRouteRequest.newBuilder().setProfileId(profile)
                .setRecordId("ttr1:" + "a".repeat(32)).setExpectedRecordRevision(-1L)
                .setExpectedRecordSha256(hash).setExpectedSlotRevision(hash),
        ).build()
        val ref = MutationRef.newBuilder()
            .setOperation(if (apply) Operation.OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE else Operation.OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE)
            .setLogicalId("m1:$now:$expires:$nonce").setCreatedUnixMs(now).setExpiresUnixMs(expires)
            .setPayloadFingerprint(AndroidControlV1MutationCanonicalizer.canonicalize(command).fingerprint).build()
        val intent = TargetOperationIntent.newBuilder().setIntentId("toi1_$nonce").setCreatedUnixMs(now)
            .setProfileDisplayName("Temporary metadata only; never executed")
        if (apply) intent.setTemporaryRouteApply(PendingTemporaryTargetRouteApplyIntent.newBuilder()
            .setCommand(command.applyRuntimeTemporaryTargetRoute).setMutationRef(ref)
            .setReviewedScope(scope).setReviewedPath(path).setReviewedDurationSeconds(300))
        else intent.setTemporaryRouteRevoke(PendingTemporaryTargetRouteRevokeIntent.newBuilder()
            .setCommand(command.revokeRuntimeTemporaryTargetRoute).setMutationRef(ref)
            .setReviewedScope(scope).setReviewedPath(path))
        return intent.build()
    }

    /** Same typed dispatcher and store, with unrelated side effects forbidden. */
    private class Wire(file: File) {
        private val dispatcher = AndroidControlV1Dispatcher(
            providers = AndroidControlV1ReadProviders(
                uiPreferences = AndroidUiPreferencesProvider { error("unexpected preferences read") },
                notificationPermission = AndroidNotificationPermissionStatusProvider { error("unexpected permission read") },
                tunnelStatus = AndroidTunnelStatusProvider { error("metadata must not use current tunnel") },
                targetOperationIntents = AndroidTargetOperationIntentStore(file),
            ), hostInfo = AndroidControlV1HostInfo("Android instrumentation", "not-used", 11),
        )
        private var sequence = 0
        init {
            val negotiated = exchange(envelope().setNegotiate(NegotiateRequest.newBuilder()
                .addSupportedProtocolVersions(1).setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                .setClientName("netpilot-intent-probe").setClientVersion("1").setPlatform(Platform.PLATFORM_ANDROID)
                .addRequestedOperations(Operation.OPERATION_TARGET_OPERATION_INTENT)))
            assertTrue(negotiated.negotiate.operationsList.single().enabled)
        }
        fun execute(request: TargetOperationIntentRequest): TargetOperationIntentResponse {
            val response = exchange(envelope().setExecute(ExecuteRequest.newBuilder().setTargetOperationIntent(request)))
            assertFalse("OP227 failed: ${response.error.code}/${response.error.message}", response.hasError())
            assertTrue(response.execute.hasTargetOperationIntent())
            return response.execute.targetOperationIntent
        }
        private fun envelope() = RequestEnvelope.newBuilder().setProtocolVersion(1)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT).setRequestId("intent-probe-${++sequence}")
            .setDeadlineUnixMs(System.currentTimeMillis() + 10_000)
        private fun exchange(request: RequestEnvelope.Builder): ResponseEnvelope =
            ResponseEnvelope.parseFrom(dispatcher.exchange(request.build().toByteArray()))
    }
}
