package app.netpilot.android

import app.netpilot.contract.v1.ExecuteResponse
import app.netpilot.contract.v1.FetchProfileSubscriptionResponse
import app.netpilot.contract.v1.RequestEnvelope

internal data class AndroidSubscriptionQuota(
    val upload: Long?, val download: Long?, val total: Long?, val expire: Long?, val capturedMs: Long,
) {
    // Subtract separately to avoid overflowing when both counters approach Long.MAX_VALUE.
    val remaining: Long? get() = if (total != null && total > 0 && upload != null && download != null)
        ((total - upload).coerceAtLeast(0) - download).coerceAtLeast(0) else null

    fun wire() = mapOf("remaining" to remaining, "total" to total, "expire" to expire, "capturedMs" to capturedMs)

    companion object {
        private val fieldNames = setOf("upload", "download", "total", "expire")

        fun parse(header: String?, capturedMs: Long): AndroidSubscriptionQuota? {
            if (header.isNullOrBlank() || header.length > 4096) return null
            val fields = mutableMapOf<String, Long>()
            for (part in header.split(';')) {
                val name = part.substringBefore('=').trim().lowercase()
                if (name !in fieldNames) continue
                val raw = part.substringAfter('=', "").trim()
                if (raw.isEmpty() || raw.any { it !in '0'..'9' }) return null
                val value = raw.toLongOrNull() ?: return null
                if (fields.put(name, value) != null) return null
            }
            // Dart DateTime accepts at most 100 million days from the Unix epoch.
            val expire = fields["expire"]?.takeIf { it in 1..8_640_000_000_000L }
            return AndroidSubscriptionQuota(fields["upload"], fields["download"], fields["total"], expire, capturedMs)
                .takeIf { it.remaining != null || expire != null }
        }
    }
}

/** Only a delivered manual download and its exact Core lease can supply presentation data. */
internal class AndroidSubscriptionQuotaSession {
    private class Capture(val hash: String, val quota: AndroidSubscriptionQuota?, val expiresMs: Long) {
        var owner: Pair<String, String>? = null
    }
    private data class Saved(val source: String, val quota: AndroidSubscriptionQuota)
    private val staged = mutableMapOf<String, Capture>()
    private val created = mutableMapOf<String, Capture>()
    private val saved = mutableMapOf<String, Saved>()

    @Synchronized fun stage(result: FetchProfileSubscriptionResponse, quota: AndroidSubscriptionQuota?) {
        staged.values.removeAll { it.expiresMs <= System.currentTimeMillis() }
        staged[result.lease.opaqueToken] = Capture(result.sourceUrlSha256, quota, result.lease.expiresUnixMs)
    }

    @Synchronized fun read(profile: String, source: String): AndroidSubscriptionQuota? =
        saved[profile]?.takeIf { it.source == source }?.quota

    private fun bind(profile: String, source: String, capture: Capture) {
        val quota = capture.quota
        if (source.isNotEmpty() && quota != null) saved[profile] = Saved(source, quota)
        else saved.remove(profile)
    }

    @Synchronized fun clear(profile: String, source: String) {
        if (saved[profile]?.source == source) saved.remove(profile)
        staged.values.removeAll { it.owner == (profile to source) }
    }

    private fun forget(profile: String) {
        staged.values.removeAll { it.owner?.first == profile }
        saved.remove(profile)
        created.remove(profile)
    }

    @Synchronized fun observe(request: RequestEnvelope, result: ExecuteResponse) {
        when {
            result.hasPreviewProfileUpdate() -> {
                val cmd = request.execute.previewProfileUpdate.command
                val token = request.profileContentLease.opaqueToken
                val capture = staged[token] ?: return
                if (!cmd.hasProfileId() || cmd.subscriptionUrlSha256 != capture.hash || cmd.expectedSubscriptionSourceId.isEmpty()) return
                val owner = cmd.profileId to cmd.expectedSubscriptionSourceId
                if (capture.owner != null && capture.owner != owner) return
                capture.owner = owner
                // An unchanged check finishes at preview. A changed download needs confirmation.
                if (result.previewProfileUpdate.warningsList == listOf("subscription_content_unchanged")) {
                    staged.remove(token)
                    bind(cmd.profileId, cmd.expectedSubscriptionSourceId, capture)
                } else if (saved[cmd.profileId]?.source == cmd.expectedSubscriptionSourceId) {
                    saved.remove(cmd.profileId)
                }
            }
            result.hasApplyProfileUpdate() -> {
                val cmd = request.execute.applyProfileUpdate.command
                val capture = staged.remove(request.profileContentLease.opaqueToken) ?: return
                if (cmd.subscriptionUrlSha256 != capture.hash) return
                val profile = result.applyProfileUpdate.profileId
                if (cmd.hasProfileId()) {
                    if (capture.owner == (profile to cmd.expectedSubscriptionSourceId)) bind(profile, cmd.expectedSubscriptionSourceId, capture)
                } else if (cmd.newSubscriptionUrl.isNotEmpty() && capture.quota != null) created[profile] = capture
            }
            result.hasGetProfileLifecycle() -> {
                val lifecycle = result.getProfileLifecycle
                val profile = lifecycle.profileId
                if (profile != request.execute.getProfileLifecycle.profileId) return
                val source = lifecycle.subscription
                if (saved[profile]?.source != source.sourceId) saved.remove(profile)
                val capture = created.remove(profile) ?: return
                if (capture.hash == source.urlSha256) bind(profile, source.sourceId, capture)
            }
            result.hasUpdateProfileSubscription() -> forget(result.updateProfileSubscription.profileId)
            result.hasDeleteProfile() -> forget(result.deleteProfile.profileId)
            result.hasPutProfileContent() && request.execute.putProfileContent.hasRelease() ->
                staged.remove(request.execute.putProfileContent.release.lease.opaqueToken)
        }
    }

    companion object { val process = AndroidSubscriptionQuotaSession() }
}
