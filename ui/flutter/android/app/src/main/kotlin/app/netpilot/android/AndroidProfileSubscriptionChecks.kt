package app.netpilot.android

import android.content.Context
import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.FetchProfileSubscriptionRequest
import app.netpilot.contract.v1.GetProfileLifecycleRequest
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.PreviewProfileUpdateRequest
import app.netpilot.contract.v1.ProfileSubscriptionCheckSettingsRequest
import app.netpilot.contract.v1.ProfileSubscriptionCheckSettingsResponse
import app.netpilot.contract.v1.ProfileUpdateCommand
import app.netpilot.contract.v1.ProfileUpdateKind
import app.netpilot.contract.v1.SubscriptionCheckStatus
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.util.UUID
import java.util.concurrent.TimeUnit

private val subscriptionDigest = Regex("sha256:[0-9a-f]{64}")

internal class AndroidSubscriptionCheckOwner(
    val profileId: String,
    val sourceId: String,
    val urlSha256: String,
    val configurationRevision: String,
    val url: String,
    val trustedLanHttps: Boolean = false,
) {
    fun sameConfiguration(other: AndroidSubscriptionCheckOwner?): Boolean =
        other != null && profileId == other.profileId && sourceId == other.sourceId &&
            urlSha256 == other.urlSha256 && configurationRevision == other.configurationRevision &&
            trustedLanHttps == other.trustedLanHttps
}

internal interface AndroidSubscriptionCheckBackend {
    fun owner(profileId: String): AndroidSubscriptionCheckOwner?
    /** Returns the verified candidate digest, or null when Core found no change. */
    fun check(owner: AndroidSubscriptionCheckOwner, isCurrent: () -> Boolean): String?
}

internal class AndroidCoreSubscriptionCheckBackend(
    private val core: AndroidHostInternalCoreClient,
    private val fetcher: AndroidProfileSubscriptionFetcher,
    private val uploader: AndroidProfileContentUploader,
) : AndroidSubscriptionCheckBackend {
    override fun owner(profileId: String): AndroidSubscriptionCheckOwner? {
        val request = ExecuteRequest.newBuilder()
            .setGetProfileLifecycle(GetProfileLifecycleRequest.newBuilder().setProfileId(profileId)).build()
        val result = try {
            core.execute(Operation.OPERATION_GET_PROFILE_LIFECYCLE, request) { it.getProfileLifecycle }
        } catch (failure: AndroidDefinitiveHostInternalCoreException) {
            if (failure.code == ErrorCode.ERROR_CODE_NOT_FOUND) return null
            throw failure
        }
        check(result.profileId == profileId && subscriptionDigest.matches(result.configurationRevision))
        if (!result.hasSubscription()) return null
        val source = result.subscription
        check(subscriptionDigest.matches(source.sourceId) &&
            subscriptionSHA256(source.url.toByteArray(Charsets.UTF_8)) == source.urlSha256)
        return AndroidSubscriptionCheckOwner(profileId, source.sourceId, source.urlSha256,
            result.configurationRevision, source.url, source.trustedLanHttps)
    }

    override fun check(owner: AndroidSubscriptionCheckOwner, isCurrent: () -> Boolean): String? {
        check(!owner.trustedLanHttps && isCurrent())
        val downloaded = fetcher.fetch(FetchProfileSubscriptionRequest.newBuilder()
            .setUrl(owner.url).setExpectedUrlSha256(owner.urlSha256).build())
        check(downloaded.hasLease())
        val staged = AndroidPickedProfileFileActivityResult("subscription.yaml", downloaded.lease)
        try {
            check(isCurrent() && downloaded.sourceUrlSha256 == owner.urlSha256)
            val preview = core.previewSubscriptionUpdate(
                PreviewProfileUpdateRequest.newBuilder().setCommand(ProfileUpdateCommand.newBuilder()
                    .setProfileId(owner.profileId)
                    .setExpectedConfigurationRevision(owner.configurationRevision)
                    .setKind(ProfileUpdateKind.PROFILE_UPDATE_KIND_YAML)
                    .setContentDescriptor(staged.contentLease.descriptor)
                    .setSubscriptionUrlSha256(owner.urlSha256)
                    .setExpectedSubscriptionSourceId(owner.sourceId)).build(),
                staged.contentLease,
                isCurrent,
            )
            val digest = staged.contentLease.descriptor.contentSha256
            check(preview.profile.id == owner.profileId &&
                preview.expectedConfigurationRevision == owner.configurationRevision &&
                preview.preservesUserConfiguration && preview.profile.contentSha256 == digest)
            return digest.takeUnless { "subscription_content_unchanged" in preview.warningsList }
        } finally {
            uploader.release(staged)
        }
    }
}

internal data class AndroidSubscriptionCheckRecord(
    val profileId: String,
    val sourceId: String,
    val authorization: String,
    val lastCheckedUnixMs: Long = 0,
    val configurationRevision: String = "",
    val status: SubscriptionCheckStatus = SubscriptionCheckStatus.SUBSCRIPTION_CHECK_STATUS_UNSPECIFIED,
    val notifiedDigest: String = "",
    val lastAttemptUnixMs: Long = 0,
)

internal interface AndroidSubscriptionCheckStore {
    fun load(): List<AndroidSubscriptionCheckRecord>
    fun save(records: List<AndroidSubscriptionCheckRecord>)
}

/** The scheduler database and this app-private file contain no download URL or YAML. */
internal class AndroidFileSubscriptionCheckStore(context: Context) : AndroidSubscriptionCheckStore {
    private val file = File(context.noBackupFilesDir, "netpilot-subscription-checks/checks.json")

    override fun load(): List<AndroidSubscriptionCheckRecord> {
        if (!file.exists()) return emptyList()
        check(file.isFile && file.length() <= MAX_BYTES)
        val bytes = file.inputStream().use { stream ->
            val buffer = ByteArray(MAX_BYTES + 1)
            var size = 0
            while (size < buffer.size) {
                val count = stream.read(buffer, size, buffer.size - size)
                if (count < 0) break
                size += count
            }
            buffer.copyOf(size)
        }
        check(bytes.size <= MAX_BYTES)
        val json = JSONArray(bytes.toString(Charsets.UTF_8))
        check(json.length() <= MAX_RECORDS)
        val records = (0 until json.length()).map { index ->
            val entry = json.getJSONObject(index)
            val status = requireNotNull(SubscriptionCheckStatus.forNumber(entry.getInt("status")))
            AndroidSubscriptionCheckRecord(entry.getString("profile"), entry.getString("source"),
                entry.getString("authorization"), entry.getLong("checked"), entry.getString("revision"),
                status, entry.getString("notified"), entry.optLong("attempt", 0))
        }
        check(records.all { validProfileId(it.profileId) && subscriptionDigest.matches(it.sourceId) &&
            runCatching { UUID.fromString(it.authorization).toString() == it.authorization }.getOrDefault(false) &&
            it.lastAttemptUnixMs >= 0 && it.lastCheckedUnixMs >= 0 && (it.configurationRevision.isEmpty() || subscriptionDigest.matches(it.configurationRevision)) &&
            (it.notifiedDigest.isEmpty() || subscriptionDigest.matches(it.notifiedDigest)) } &&
            records.map { it.profileId }.distinct().size == records.size)
        return records
    }

    override fun save(records: List<AndroidSubscriptionCheckRecord>) {
        check(records.size <= MAX_RECORDS)
        val bytes = JSONArray(records.map { entry -> JSONObject().put("profile", entry.profileId)
            .put("source", entry.sourceId).put("authorization", entry.authorization)
            .put("attempt", entry.lastAttemptUnixMs).put("checked", entry.lastCheckedUnixMs).put("revision", entry.configurationRevision)
            .put("status", entry.status.number).put("notified", entry.notifiedDigest) })
            .toString().toByteArray(Charsets.UTF_8)
        check(bytes.size <= MAX_BYTES)
        replacePrivateWorkingSnapshot(file, bytes)
    }

    private companion object {
        const val MAX_RECORDS = 256 // Core's saved-profile limit.
        const val MAX_BYTES = 384 * 1024
    }
}

internal fun validProfileId(id: String) = id.isNotBlank() && id.length <= 256 &&
    id == id.trim() && id.none(Char::isISOControl)

/** Serializes opt-in writes and lets the worker commit only against its original authorization. */
internal class AndroidProfileSubscriptionChecks(
    private val store: AndroidSubscriptionCheckStore,
    private val backend: AndroidSubscriptionCheckBackend,
    private val schedule: () -> Unit,
    private val notifyUpdate: (AndroidSubscriptionCheckOwner) -> Boolean,
    private val cancelNotification: (String) -> Unit,
    private val nowMs: () -> Long = System::currentTimeMillis,
) {
    private val lock = Any()

    fun settings(request: ProfileSubscriptionCheckSettingsRequest): ProfileSubscriptionCheckSettingsResponse =
        synchronized(lock) {
            require(validProfileId(request.profileId) && subscriptionDigest.matches(request.expectedUrlSha256) &&
                subscriptionDigest.matches(request.expectedSourceId))
            val owner = matchingOwner(request)
            check(!owner.trustedLanHttps || !request.enabled) { "LAN subscriptions can only be checked manually" }
            val records = store.load()
            val existing = records.firstOrNull { it.profileId == owner.profileId }
            val current = existing?.takeIf { !owner.trustedLanHttps && it.sourceId == owner.sourceId }
            val enabled = if (request.hasEnabled()) request.enabled else current != null
            val record = when {
                request.hasEnabled() && enabled -> {
                    schedule()
                    matchingOwner(request)
                    current ?: AndroidSubscriptionCheckRecord(owner.profileId, owner.sourceId, UUID.randomUUID().toString())
                        .also { store.save(records.filterNot { old -> old.profileId == owner.profileId } + it) }
                }
                request.hasEnabled() -> {
                    if (existing != null) store.save(records - existing)
                    cancelNotification(owner.profileId)
                    null
                }
                else -> current
            }
            val observation = record?.takeIf { it.configurationRevision == owner.configurationRevision }
            ProfileSubscriptionCheckSettingsResponse.newBuilder().setProfileId(owner.profileId)
                .setUrlSha256(owner.urlSha256).setSourceId(owner.sourceId).setEnabled(enabled)
                .setLastCheckedUnixMs(observation?.lastCheckedUnixMs ?: 0)
                .setStatus(observation?.status ?: SubscriptionCheckStatus.SUBSCRIPTION_CHECK_STATUS_UNSPECIFIED)
                .build()
        }

    private fun matchingOwner(request: ProfileSubscriptionCheckSettingsRequest): AndroidSubscriptionCheckOwner {
        val owner = backend.owner(request.profileId)
        check(owner != null && owner.sourceId == request.expectedSourceId && owner.urlSha256 == request.expectedUrlSha256) {
            "subscription source changed; refresh before continuing"
        }
        return owner
    }

    fun runDueChecks(isStopped: () -> Boolean) {
        val now = nowMs()
        if (now <= 0) return
        fun age(timestamp: Long) = if (timestamp in 1..now) now - timestamp else Long.MAX_VALUE
        val due = synchronized(lock) { store.load() }.filter {
            val interval = if (it.status == SubscriptionCheckStatus.SUBSCRIPTION_CHECK_STATUS_CHECK_FAILED) RETRY_AFTER_MS else CHECK_AFTER_MS
            age(it.lastCheckedUnixMs) >= interval && age(it.lastAttemptUnixMs) >= RETRY_AFTER_MS
        }.sortedByDescending { minOf(age(it.lastCheckedUnixMs), age(it.lastAttemptUnixMs)) }.take(MAX_CHECKS_PER_RUN)
        for (record in due) {
            if (isStopped()) return
            val claimed = synchronized(lock) {
                val records = store.load()
                if (record !in records) return@synchronized null
                record.copy(lastAttemptUnixMs = now).also { store.save(records - record + it) }
            } ?: continue
            checkOne(claimed, isStopped)
        }
    }

    private fun checkOne(record: AndroidSubscriptionCheckRecord, isStopped: () -> Boolean) {
        fun current() = !isStopped() && synchronized(lock) { record in store.load() }
        if (!current()) return
        val owner = runCatching { backend.owner(record.profileId) }.getOrElse { return }
        if (owner == null || owner.trustedLanHttps || owner.sourceId != record.sourceId) {
            synchronized(lock) {
                val records = store.load()
                if (record in records) {
                    store.save(records - record)
                    cancelNotification(record.profileId)
                }
            }
            return
        }
        val outcome = runCatching { backend.check(owner, ::current) }
        if (!current() || !owner.sameConfiguration(runCatching { backend.owner(record.profileId) }.getOrNull())) return
        val digest = outcome.getOrNull()
        val status = when {
            outcome.isFailure -> SubscriptionCheckStatus.SUBSCRIPTION_CHECK_STATUS_CHECK_FAILED
            digest == null -> SubscriptionCheckStatus.SUBSCRIPTION_CHECK_STATUS_UNCHANGED
            else -> SubscriptionCheckStatus.SUBSCRIPTION_CHECK_STATUS_UPDATE_AVAILABLE
        }
        synchronized(lock) {
            val records = store.load()
            if (isStopped() || record !in records) return
            val completedAt = nowMs()
            if (completedAt <= 0) return
            val updated = record.copy(lastCheckedUnixMs = completedAt,
                configurationRevision = owner.configurationRevision, status = status,
                notifiedDigest = if (outcome.isSuccess && digest == null) "" else record.notifiedDigest)
            store.save(records - record + updated)
            if (digest == null && outcome.isSuccess) cancelNotification(record.profileId)
            if (digest != null && digest != record.notifiedDigest && notifyUpdate(owner)) {
                store.save(records - record + updated.copy(notifiedDigest = digest))
            }
        }
    }

    private companion object {
        const val MAX_CHECKS_PER_RUN = 8
        val CHECK_AFTER_MS = TimeUnit.HOURS.toMillis(24)
        val RETRY_AFTER_MS = TimeUnit.HOURS.toMillis(6)
    }
}
