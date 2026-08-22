package app.netpilot.android

import app.netpilot.contract.v1.*
import com.google.protobuf.ByteString
import org.junit.Assert.*
import org.junit.Test

class AndroidDailyCoreOperationsTest {
    private val hash = "sha256:" + "1".repeat(64)
    private val profile = "profile_daily"

    @Test
    fun `scope and revision restore commit exact runtime consequences while subscription stays metadata only`() {
        val commands = listOf(
            ExecuteRequest.newBuilder().setUpdateAppVpnScope(UpdateAppVpnScopeRequest.newBuilder()
                .setProfileId(profile).setExpectedConfigurationRevision(hash)
                .setScope(AppVpnScope.newBuilder().setMode(AppVpnScopeMode.APP_VPN_SCOPE_MODE_ALL))).build(),
            ExecuteRequest.newBuilder().setApplyProfileUpdate(ApplyProfileUpdateRequest.newBuilder()
                .setCommand(ProfileUpdateCommand.newBuilder().setProfileId(profile)
                    .setExpectedConfigurationRevision(hash).setKind(ProfileUpdateKind.PROFILE_UPDATE_KIND_REVISION)
                    .setRevisionId(hash))).build(),
            ExecuteRequest.newBuilder().setUpdateProfileSubscription(UpdateProfileSubscriptionRequest.newBuilder()
                .setProfileId(profile).setExpectedConfigurationRevision(hash).setUrl("")).build(),
        )
        val commits = mutableListOf<AndroidCommittedCoreMutation>()
        commands.forEach { command ->
            val request = envelope(command)
            val adapter = AndroidCoreControlV1RuntimeOperations({}, { raw ->
                val forwarded = RequestEnvelope.parseFrom(raw)
                assertEquals(request, forwarded)
                val receipt = MutationReceipt.newBuilder().setRef(forwarded.mutationRef)
                    .setState(MutationState.MUTATION_STATE_COMMITTED)
                    .setStateVersion(StateVersion.newBuilder().setLineage("s1:" + "1".repeat(32)).setGeneration(2))
                    .setTerminalUnixMs(2).build()
                val runtime = RuntimeMutationResponse.newBuilder().setProfileId(profile).setMutation(receipt)
                val result = ExecuteResponse.newBuilder()
                when (command.operationCase) {
                    ExecuteRequest.OperationCase.UPDATE_APP_VPN_SCOPE -> result.setUpdateAppVpnScope(runtime)
                    ExecuteRequest.OperationCase.APPLY_PROFILE_UPDATE -> result.setApplyProfileUpdate(runtime)
                    else -> result.setUpdateProfileSubscription(runtime)
                }
                response(request, result.build()).toByteArray()
            }, onCommittedRuntimeMutation = commits::add)
            assertEquals(command.operationCase.number, adapter.execute(request).resultCase.number)
        }
        assertEquals(listOf(Operation.OPERATION_UPDATE_APP_VPN_SCOPE, Operation.OPERATION_APPLY_PROFILE_UPDATE), commits.map { it.operation })
        assertTrue(commits.all { it.profileID == profile && it.ref.payloadFingerprint ==
            AndroidControlV1MutationCanonicalizer.canonicalize(commands.first { command -> command.operationCase.coreRuntimeOperation() == it.operation }).fingerprint })
    }

    @Test
    fun `canonical scope enums preserve list order and omit empty lists while rule CAS is retained`() {
        val command = ExecuteRequest.newBuilder().setUpdateAppVpnScope(UpdateAppVpnScopeRequest.newBuilder()
            .setProfileId(profile).setExpectedConfigurationRevision(hash)
            .setScope(AppVpnScope.newBuilder().setMode(AppVpnScopeMode.APP_VPN_SCOPE_MODE_EXCLUDE)
                .addPackageNames("org.example.z").addPackageNames("org.example.a"))).build()
        assertEquals("""{"expected_configuration_revision":"$hash","profile_id":"$profile","scope":{"mode":"APP_VPN_SCOPE_MODE_EXCLUDE","package_names":["org.example.z","org.example.a"]}}""",
            AndroidControlV1MutationCanonicalizer.canonicalize(command).canonicalJSON)
        val all = command.toBuilder().setUpdateAppVpnScope(command.updateAppVpnScope.toBuilder()
            .setScope(AppVpnScope.newBuilder().setMode(AppVpnScopeMode.APP_VPN_SCOPE_MODE_ALL))).build()
        assertFalse(AndroidControlV1MutationCanonicalizer.canonicalize(all).canonicalJSON.contains("package_names"))
        val delete = ExecuteRequest.newBuilder().setDeleteRuleOverlay(DeleteRuleOverlayRequest.newBuilder()
            .setProfileId(profile).setRuleId("rule-1").setExpectedConfigurationRevision(hash)).build()
        assertTrue(AndroidControlV1MutationCanonicalizer.canonicalize(delete).canonicalJSON.contains("\"expected_configuration_revision\":\"$hash\""))
    }

    @Test
    fun `portable backup can exceed one MiB while YAML cannot and response chunks are correlated`() {
        val descriptor = ProfileContentDescriptor.newBuilder().setContentSizeBytes(2L * 1024 * 1024).setContentSha256(hash)
        val backup = ProfileUpdateCommand.newBuilder().setKind(ProfileUpdateKind.PROFILE_UPDATE_KIND_BACKUP).setContentDescriptor(descriptor)
        AndroidDailyCoreValidation.request(ExecuteRequest.newBuilder().setPreviewProfileUpdate(PreviewProfileUpdateRequest.newBuilder().setCommand(backup)).build())
        assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidDailyCoreValidation.request(ExecuteRequest.newBuilder().setPreviewProfileUpdate(PreviewProfileUpdateRequest.newBuilder()
                .setCommand(backup.setProfileId(profile).setExpectedConfigurationRevision(hash).setKind(ProfileUpdateKind.PROFILE_UPDATE_KIND_YAML))).build())
        }
        val read = ExecuteRequest.newBuilder().setGetProfileRevision(GetProfileRevisionRequest.newBuilder()
            .setProfileId(profile).setExpectedConfigurationRevision(hash).setMaxChunkBytes(20).setOffsetBytes(3)).build()
        val result = GetProfileRevisionResponse.newBuilder().setBackupDescriptor(descriptor.setContentSizeBytes(6))
            .setOffsetBytes(3).setChunk(ByteString.copyFromUtf8("abc")).setComplete(true)
        AndroidDailyCoreValidation.result(read, ExecuteResponse.newBuilder().setGetProfileRevision(result).build())
        assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidDailyCoreValidation.result(read, ExecuteResponse.newBuilder().setGetProfileRevision(result.setOffsetBytes(2)).build())
        }
        assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidDailyCoreValidation.result(read, ExecuteResponse.newBuilder().setGetProfileRevision(result.setOffsetBytes(3).setComplete(false)).build())
        }
    }

    @Test
    fun `scope responses from another profile are rejected before reaching UI`() {
        val read = ExecuteRequest.newBuilder().setGetAppVpnScope(GetAppVpnScopeRequest.newBuilder().setProfileId(profile)).build()
        val response = ExecuteResponse.newBuilder().setGetAppVpnScope(GetAppVpnScopeResponse.newBuilder()
            .setProfileId("another").setConfigurationRevision(hash)
            .setScope(AppVpnScope.newBuilder().setMode(AppVpnScopeMode.APP_VPN_SCOPE_MODE_ALL))).build()
        assertThrows(AndroidControlV1ProviderDataException::class.java) { AndroidDailyCoreValidation.result(read, response) }
    }

    @Test
    fun `new subscription source is validated and participates in exact mutation identity`() {
        val url = "https://example.com/feed?token=fixture"
        val urlHash = "sha256:" + java.security.MessageDigest.getInstance("SHA-256")
            .digest(url.toByteArray(Charsets.UTF_8)).toLowercaseHex()
        val command = ProfileUpdateCommand.newBuilder()
            .setKind(ProfileUpdateKind.PROFILE_UPDATE_KIND_YAML).setSourceName("Travel")
            .setContentDescriptor(ProfileContentDescriptor.newBuilder().setContentSizeBytes(12).setContentSha256(hash))
            .setNewSubscriptionUrl(url).setSubscriptionUrlSha256(urlHash).build()
        fun request(value: ProfileUpdateCommand) = ExecuteRequest.newBuilder()
            .setApplyProfileUpdate(ApplyProfileUpdateRequest.newBuilder().setCommand(value)).build()
        AndroidDailyCoreValidation.request(request(command))
        val canonical = AndroidControlV1MutationCanonicalizer.canonicalize(request(command))
        assertEquals("""{"command":{"content_descriptor":{"content_sha256":"$hash","content_size_bytes":12},"kind":"PROFILE_UPDATE_KIND_YAML","new_subscription_url":"$url","source_name":"Travel","subscription_url_sha256":"$urlHash"}}""", canonical.canonicalJSON)
        val changed = command.toBuilder().setNewSubscriptionUrl("https://example.com/other").build()
        assertNotEquals(canonical.fingerprint, AndroidControlV1MutationCanonicalizer.canonicalize(request(changed)).fingerprint)
        for (bad in listOf(changed, command.toBuilder().setProfileId(profile).setExpectedConfigurationRevision(hash).build(),
            command.toBuilder().clearNewSubscriptionUrl().build(), command.toBuilder().setKind(ProfileUpdateKind.PROFILE_UPDATE_KIND_BACKUP).build())) {
            assertThrows(AndroidControlV1ProviderDataException::class.java) { AndroidDailyCoreValidation.request(request(bad)) }
        }
        val preview = ExecuteRequest.newBuilder().setPreviewProfileUpdate(PreviewProfileUpdateRequest.newBuilder().setCommand(command)).build()
        val result = ExecuteResponse.newBuilder().setPreviewProfileUpdate(PreviewProfileUpdateResponse.newBuilder()
            .setProfile(Profile.newBuilder().setId("new-profile")).setPreservesUserConfiguration(false)).build()
        AndroidDailyCoreValidation.result(preview, result)
        assertThrows(AndroidControlV1ProviderDataException::class.java) { AndroidDailyCoreValidation.result(preview,
            result.toBuilder().setPreviewProfileUpdate(result.previewProfileUpdate.toBuilder().setPreservesUserConfiguration(true)).build()) }
    }

    private fun envelope(command: ExecuteRequest): RequestEnvelope = RequestEnvelope.newBuilder()
        .setProtocolVersion(1).setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT).setRequestId("daily-core")
        .setExecute(command).setMutationRef(MutationRef.newBuilder().setLogicalId("m1:1:2:" + "1".repeat(32))
            .setCreatedUnixMs(1).setExpiresUnixMs(2).setOperation(command.operationCase.coreRuntimeOperation()!!)
            .setPayloadFingerprint(AndroidControlV1MutationCanonicalizer.canonicalize(command).fingerprint)).build()

    private fun response(request: RequestEnvelope, result: ExecuteResponse) = ResponseEnvelope.newBuilder()
        .setProtocolVersion(1).setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT).setRequestId(request.requestId)
        .setCompletedUnixMs(2).setExecute(result).build()
}
