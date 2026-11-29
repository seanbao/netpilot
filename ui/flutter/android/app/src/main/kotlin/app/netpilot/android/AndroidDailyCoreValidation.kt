package app.netpilot.android

import app.netpilot.contract.v1.*
import java.net.URI
import java.security.MessageDigest

/** Bounded typed checks for configuration lifecycle operations; no configuration data is logged. */
internal object AndroidDailyCoreValidation {
    const val MAX_BACKUP_BYTES = 4L * 1024 * 1024
    private val SHA256 = Regex("sha256:[0-9a-f]{64}")

    fun request(request: ExecuteRequest) {
        AndroidProfileRepairInputValidation.request(request)
        when (request.operationCase) {
            ExecuteRequest.OperationCase.GET_PROFILE_LIFECYCLE -> profile(request.getProfileLifecycle.profileId)
            ExecuteRequest.OperationCase.GET_PROFILE_REVISION -> {
                val value = request.getProfileRevision
                profile(value.profileId); revision(value.expectedConfigurationRevision)
                requireData(value.revisionId.isEmpty() || SHA256.matches(value.revisionId), "revision_id")
                requireData(value.offsetBytes in 0..MAX_BACKUP_BYTES && value.maxChunkBytes in 1..(48 * 1024), "chunk")
            }
            ExecuteRequest.OperationCase.PREVIEW_PROFILE_UPDATE -> {
                requireData(request.previewProfileUpdate.hasCommand(), "command")
                update(request.previewProfileUpdate.command)
            }
            ExecuteRequest.OperationCase.APPLY_PROFILE_UPDATE -> {
                requireData(request.applyProfileUpdate.hasCommand(), "command")
                update(request.applyProfileUpdate.command)
            }
            ExecuteRequest.OperationCase.UPDATE_PROFILE_SUBSCRIPTION -> {
                val value = request.updateProfileSubscription
                profile(value.profileId); revision(value.expectedConfigurationRevision)
                requireData(value.hasUrl(), "subscription.url")
                requireData(value.url.isNotEmpty() || !value.trustedLanHttps, "subscription.url")
                if (value.url.isNotEmpty()) subscriptionUrl(value.url, value.trustedLanHttps)
            }
            ExecuteRequest.OperationCase.GET_APP_VPN_SCOPE -> profile(request.getAppVpnScope.profileId)
            ExecuteRequest.OperationCase.UPDATE_APP_VPN_SCOPE -> {
                val value = request.updateAppVpnScope
                profile(value.profileId); revision(value.expectedConfigurationRevision)
                requireData(value.hasScope(), "app_scope")
                scope(value.scope)
            }
            else -> Unit
        }
    }

    fun result(request: ExecuteRequest, result: ExecuteResponse) {
        AndroidProfileRepairInputValidation.result(request, result)
        when (request.operationCase) {
            ExecuteRequest.OperationCase.GET_PROFILE_LIFECYCLE -> {
                val value = result.getProfileLifecycle
                requireData(value.profileId == request.getProfileLifecycle.profileId, "profile_id")
                revision(value.configurationRevision)
                revision(value.repairStateRevision)
                requireData(value.revisionsCount <= 5 && value.revisionsList.map { it.revisionId }.distinct().size == value.revisionsCount, "revisions")
                value.revisionsList.forEach {
                    requireData(SHA256.matches(it.revisionId) && SHA256.matches(it.contentSha256) &&
                        it.savedUnixSeconds > 0 && it.sourceName.isNotBlank() && it.sourceName.length <= 256, "revision")
                }
                if (value.hasSubscription()) {
                    val sub = value.subscription
                    subscriptionUrl(sub.url, sub.trustedLanHttps)
                    val hash = "sha256:" + MessageDigest.getInstance("SHA-256").digest(sub.url.toByteArray(Charsets.UTF_8)).toLowercaseHex()
                    requireData(sub.urlSha256 == hash && sub.displayUrl.length <= 512 && sub.lastAppliedUnixSeconds >= 0 &&
                        (!sub.trustedLanHttps || SHA256.matches(sub.sourceId)) &&
                        (sub.lastContentSha256.isEmpty() || SHA256.matches(sub.lastContentSha256)), "subscription")
                }
            }
            ExecuteRequest.OperationCase.GET_PROFILE_REVISION -> {
                val value = result.getProfileRevision
                val command = request.getProfileRevision
                requireData(value.hasBackupDescriptor(), "backup_descriptor")
                descriptor(value.backupDescriptor, MAX_BACKUP_BYTES)
                val end = value.offsetBytes + value.chunk.size()
                requireData(value.offsetBytes == command.offsetBytes && value.chunk.size() <= command.maxChunkBytes &&
                    value.offsetBytes >= 0 && end >= value.offsetBytes && end <= value.backupDescriptor.contentSizeBytes &&
                    value.complete == (end == value.backupDescriptor.contentSizeBytes) &&
                    (value.complete || !value.chunk.isEmpty), "backup_chunk")
            }
            ExecuteRequest.OperationCase.PREVIEW_PROFILE_UPDATE -> {
                val value = result.previewProfileUpdate
                val command = request.previewProfileUpdate.command
                requireData(value.hasProfile() && (!command.hasProfileId() || value.profile.id == command.profileId), "preview.profile")
                requireData(value.expectedConfigurationRevision == command.expectedConfigurationRevision, "preview.configuration_revision")
                requireData(value.expectedRepairStateRevision == command.expectedRepairStateRevision &&
                    value.restoredRepairInputCount in 0..256 &&
                    (command.kind != ProfileUpdateKind.PROFILE_UPDATE_KIND_YAML || value.restoredRepairInputCount == 0), "preview.repair_state")
                requireData(value.preservesUserConfiguration == (command.kind == ProfileUpdateKind.PROFILE_UPDATE_KIND_YAML && command.hasProfileId()) &&
                    value.warningsCount <= 256 && value.warningsList.all { it.isNotBlank() && it.length <= 4096 }, "preview.impact")
            }
            ExecuteRequest.OperationCase.GET_APP_VPN_SCOPE -> {
                val value = result.getAppVpnScope
                requireData(value.profileId == request.getAppVpnScope.profileId && value.hasScope(), "app_scope.profile_id")
                revision(value.configurationRevision); scope(value.scope)
            }
            else -> Unit
        }
    }

    private fun update(value: ProfileUpdateCommand) {
        val newSubscription = value.newSubscriptionUrl.isNotEmpty()
        if (newSubscription) {
            subscriptionUrl(value.newSubscriptionUrl, value.newSubscriptionTrustedLanHttps)
            val digest = MessageDigest.getInstance("SHA-256")
                .digest(value.newSubscriptionUrl.toByteArray(Charsets.UTF_8))
                .toLowercaseHex()
            requireData(!value.hasProfileId() && value.kind == ProfileUpdateKind.PROFILE_UPDATE_KIND_YAML &&
                value.sourceName.isNotBlank() && value.subscriptionUrlSha256 == "sha256:$digest", "profile_update.new_subscription")
        }
        requireData(!value.newSubscriptionTrustedLanHttps || newSubscription, "profile_update.new_subscription")
        requireData(value.expectedSubscriptionSourceId.isEmpty() || (value.hasProfileId() &&
            SHA256.matches(value.subscriptionUrlSha256) && SHA256.matches(value.expectedSubscriptionSourceId)), "profile_update.subscription_source_id")
        requireData(value.expectedRepairStateRevision.isEmpty() || (value.hasProfileId() &&
            value.kind != ProfileUpdateKind.PROFILE_UPDATE_KIND_YAML && SHA256.matches(value.expectedRepairStateRevision)), "profile_update.repair_state")
        if (value.hasProfileId()) { profile(value.profileId); revision(value.expectedConfigurationRevision) }
        else requireData(value.expectedConfigurationRevision.isEmpty() &&
            (value.kind == ProfileUpdateKind.PROFILE_UPDATE_KIND_BACKUP || newSubscription), "profile_update.owner")
        when (value.kind) {
            ProfileUpdateKind.PROFILE_UPDATE_KIND_YAML,
            ProfileUpdateKind.PROFILE_UPDATE_KIND_BACKUP -> {
                requireData(value.hasContentDescriptor() && value.revisionId.isEmpty(), "profile_update.content")
                descriptor(value.contentDescriptor, if (value.kind == ProfileUpdateKind.PROFILE_UPDATE_KIND_YAML) 1024L * 1024 else MAX_BACKUP_BYTES)
            }
            ProfileUpdateKind.PROFILE_UPDATE_KIND_REVISION -> requireData(value.hasProfileId() && !value.hasContentDescriptor() && SHA256.matches(value.revisionId), "profile_update.revision")
            else -> fail("profile_update.kind")
        }
        requireData(value.sourceName.isEmpty() || (value.sourceName.isNotBlank() && value.sourceName.length <= 256), "source_name")
        requireData(value.subscriptionUrlSha256.isEmpty() ||
            (value.kind == ProfileUpdateKind.PROFILE_UPDATE_KIND_YAML && SHA256.matches(value.subscriptionUrlSha256)), "subscription_url_sha256")
    }

    private fun profile(value: String) = requireData(value.isNotBlank() && value == value.trim() && value.length <= 256 && !value.any(Char::isISOControl), "profile_id")
    private fun revision(value: String) = requireData(SHA256.matches(value), "configuration_revision")
    private fun scope(value: AppVpnScope) {
        try { AndroidAppVpnScope.fromProto(value) } catch (_: IllegalArgumentException) { fail("app_scope") }
    }
    private fun descriptor(value: ProfileContentDescriptor, maximum: Long) = requireData(
        value.hasContentSizeBytes() && value.contentSizeBytes in 1..maximum && value.hasContentSha256() && SHA256.matches(value.contentSha256), "content_descriptor")
    private fun subscriptionUrl(value: String, trustedLan: Boolean) {
        if (trustedLan) {
            requireData(runCatching { subscriptionUri(value, true) }.isSuccess, "subscription.url")
            return
        }
        val uri = runCatching { URI(value) }.getOrNull()
        requireData(value.length <= 4096 && value == value.trim() && uri != null && uri.scheme.equals("https", ignoreCase = true) &&
            !uri.host.isNullOrBlank() && uri.userInfo == null && uri.fragment == null &&
            (uri.port == -1 || uri.port == 443), "subscription.url")
    }
    private fun requireData(valid: Boolean, field: String) { if (!valid) fail(field) }
    private fun fail(field: String): Nothing = throw AndroidControlV1ProviderDataException("daily_core.$field", "Core configuration lifecycle data is invalid")
}
