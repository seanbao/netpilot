package app.netpilot.android

import io.nekohasekai.mihomo.Mihomo
import org.json.JSONObject

private const val ROUTE_SNAPSHOT_MAX_BYTES = 1024 * 1024
private const val ROUTE_SNAPSHOT_MAX_PLANS = 4_096
private const val ROUTE_SNAPSHOT_MAX_SOURCE_PLANS = 8_192
private const val ROUTE_SNAPSHOT_MAX_PROFILE_ID = 256
private const val ROUTE_SNAPSHOT_MAX_CONTEXT_ID = 256

internal enum class AndroidRoutePlanSnapshotInstallDisposition(val wireValue: String) {
    Installed("installed"),
    Idempotent("idempotent"),
    ;

    companion object {
        fun fromWire(value: String): AndroidRoutePlanSnapshotInstallDisposition? = entries.firstOrNull {
            it.wireValue == value
        }
    }
}

internal data class AndroidRoutePlanSnapshotExpectation(
    val androidNetworkGeneration: Long,
    val networkGeneration: Long,
    val generation: Long,
    val contentSHA256: String,
    val profileID: String,
    val graphSHA256: String,
    val policySHA256: String,
    val networkContextID: String,
    val planCount: Int,
    val droppedPlanCount: Int,
) {
    init {
        require(androidNetworkGeneration >= 0L)
        require(networkGeneration > 0L && generation > 0L)
        require(contentSHA256.isCanonicalRouteSnapshotSHA256())
        require(graphSHA256.isCanonicalRouteSnapshotSHA256())
        require(policySHA256.isCanonicalRouteSnapshotSHA256())
        require(profileID.isValidRouteSnapshotText(ROUTE_SNAPSHOT_MAX_PROFILE_ID))
        require(networkContextID.isValidRouteSnapshotText(ROUTE_SNAPSHOT_MAX_CONTEXT_ID))
        require(planCount in 0..ROUTE_SNAPSHOT_MAX_PLANS)
        require(droppedPlanCount in 0..ROUTE_SNAPSHOT_MAX_SOURCE_PLANS - planCount)
    }
}

internal data class AndroidRoutePlanSnapshotInstallReceipt(
    val generation: Long,
    val contentSHA256: String,
    val planCount: Int,
    val disposition: AndroidRoutePlanSnapshotInstallDisposition,
    val ownerEpoch: String = "",
)

internal data class AndroidRoutePlanSnapshotStatus(
    val installed: Boolean,
    // Read-only compatibility/migration state; it never represents a grant.
    val automaticRoutingState: String = "legacy",
    val defaultEntryAbsent: Boolean = false,
    val catalogIdentitySHA256: String = "",
    val templateCount: Int = 0,
    val targetPlanCount: Int = 0,
    val temporaryPlanCount: Int = 0,
    val persistentPlanCount: Int = 0,
    val fixedOperationCount: Int = 0,
    val enforcementMode: String = "",
    val overlayPlanCount: Int = 0,
    val androidNetworkGeneration: Long = 0L,
    val networkGeneration: Long = 0L,
    val generation: Long = 0L,
    val contentSHA256: String = "",
    val defaultPlan: AndroidRoutePlanDefaultStatus? = null,
    val profileID: String = "",
    val profileContentSHA256: String = "",
    val graphSHA256: String = "",
    val policySHA256: String = "",
    val networkContextID: String = "",
    val planCount: Int = 0,
    val droppedPlanCount: Int = 0,
    val sourcePlanCount: Int = 0,
    val validUntilUnixMS: Long = 0L,
    val ownerEpoch: String = "",
    val scopedReviewAtUnixMS: Long? = null,
) {
    // Only arm an early review if the verified installation predates it.
    // A non-advancing replacement cannot cause a zero-delay rebuild loop.
    fun nextReviewAfter(publication: Long): Long =
        scopedReviewAtUnixMS?.takeIf { it > publication } ?: validUntilUnixMS
}

internal data class AndroidRoutePlanStatusPath(
    val type: String,
    val name: String,
)

internal data class AndroidRoutePlanDefaultStatus(
    val confidenceBPS: Int,
    val constraintClass: String,
    val constraintSource: String,
    val eligibleCandidateCount: Int,
    val enforcementMode: String,
    val hedgeDelayMS: Int,
    val primary: AndroidRoutePlanStatusPath,
    val reasonCode: String,
    val secondary: AndroidRoutePlanStatusPath?,
    val validUntilUnixMS: Long,
)

internal interface AndroidMihomoRoutePlanSnapshotNativePort {
    fun install(payload: String): String
    fun installForOwner(payload: String, ownerEpoch: String): String =
        throw IllegalStateException("native route snapshot owner API is required")
    fun status(): String
    fun clear()
}

internal object AndroidMihomoRoutePlanSnapshotNative : AndroidMihomoRoutePlanSnapshotNativePort {
    override fun install(payload: String): String = Mihomo.installRoutePlanSnapshotJSON(payload)
    override fun installForOwner(payload: String, ownerEpoch: String): String =
        Mihomo.installRoutePlanSnapshotForOwnerJSON(payload, ownerEpoch)
    override fun status(): String = Mihomo.routePlanSnapshotStatusJSON()
    override fun clear() = Mihomo.clearRoutePlanSnapshot()
}

/** Validates both the atomic install receipt and a fresh native status read. */
internal class AndroidMihomoRoutePlanSnapshotInstaller(
    private val native: AndroidMihomoRoutePlanSnapshotNativePort =
        AndroidMihomoRoutePlanSnapshotNative,
) {
    fun install(
        canonicalPayload: String,
        expectation: AndroidRoutePlanSnapshotExpectation,
    ): AndroidRoutePlanSnapshotInstallReceipt = installValidated(canonicalPayload, expectation, null)

    fun installForOwner(
        canonicalPayload: String,
        expectation: AndroidRoutePlanSnapshotExpectation,
        ownerEpoch: String,
    ): AndroidRoutePlanSnapshotInstallReceipt {
        require(Regex("rm1:[0-9a-f]{32}:[1-9][0-9]{0,18}").matches(ownerEpoch))
        return installValidated(canonicalPayload, expectation, ownerEpoch)
    }

    private fun installValidated(
        canonicalPayload: String,
        expectation: AndroidRoutePlanSnapshotExpectation,
        ownerEpoch: String?,
    ): AndroidRoutePlanSnapshotInstallReceipt {
        require(
            canonicalPayload.isNotEmpty() &&
                canonicalPayload.toByteArray(Charsets.UTF_8).size <= ROUTE_SNAPSHOT_MAX_BYTES &&
                canonicalPayload.none { it == '\u0000' },
        ) { "RoutePlanSnapshot payload is outside bounds" }
        val receipt = decodeReceipt(if (ownerEpoch == null) native.install(canonicalPayload) else native.installForOwner(canonicalPayload, ownerEpoch))
        require(ownerEpoch == null || receipt.ownerEpoch == ownerEpoch)
        require(
            receipt.generation == expectation.generation &&
                receipt.contentSHA256 == expectation.contentSHA256 &&
                receipt.planCount == expectation.planCount,
        ) { "RoutePlanSnapshot native receipt differs from Core expectation" }
        val status = status()
        require(status.matches(expectation) && (ownerEpoch == null || status.ownerEpoch == ownerEpoch)) {
            "RoutePlanSnapshot native status differs from Core expectation"
        }
        return receipt
    }

    fun status(): AndroidRoutePlanSnapshotStatus = decodeStatus(native.status())

    fun clear() = native.clear()

    private fun decodeReceipt(payload: String): AndroidRoutePlanSnapshotInstallReceipt {
        val value = JSONObject(payload)
        value.requireExactKeys(RECEIPT_KEYS + "owner_epoch", optional = setOf("owner_epoch"))
        val disposition = requireNotNull(
            AndroidRoutePlanSnapshotInstallDisposition.fromWire(value.getString("disposition")),
        ) { "RoutePlanSnapshot receipt disposition is unsupported" }
        val generation = value.getLong("generation")
        val contentSHA256 = value.getString("content_sha256")
        val planCount = value.getInt("plan_count")
        require(generation > 0L && contentSHA256.isCanonicalRouteSnapshotSHA256())
        require(planCount in 0..ROUTE_SNAPSHOT_MAX_PLANS)
        return AndroidRoutePlanSnapshotInstallReceipt(
            generation = generation,
            contentSHA256 = contentSHA256,
            planCount = planCount,
            disposition = disposition,
            ownerEpoch = value.optString("owner_epoch", ""),
        )
    }

    private fun decodeStatus(payload: String): AndroidRoutePlanSnapshotStatus {
        val value = JSONObject(payload)
        val installed = value.getBoolean("installed")
        if (!installed) {
            value.requireExactKeys(setOf("installed"))
            return AndroidRoutePlanSnapshotStatus(installed = false)
        }
        val optional = setOf("owner_epoch", "default_entry_absent", "catalog_identity_sha256", "template_count", "target_plan_count", "temporary_plan_count", "persistent_plan_count", "fixed_operation_count", "enforcement_mode", "overlay_plan_count", "automatic_routing_state", "scoped_review_at_unix_ms")
        value.requireExactKeys(STATUS_KEYS + optional, optional = optional)
        val automaticRoutingState = if (value.has("automatic_routing_state")) {
            requireNotNull(value.get("automatic_routing_state") as? String) {
                "RoutePlanSnapshot automatic routing state must be a string"
            }.also { require(it in setOf("legacy", "migration_required")) }
        } else {
            "legacy"
        }
        val status = AndroidRoutePlanSnapshotStatus(
            installed = true,
            automaticRoutingState = automaticRoutingState,
            defaultEntryAbsent = value.optBoolean("default_entry_absent", false),
            catalogIdentitySHA256 = value.optString("catalog_identity_sha256", ""),
            templateCount = value.optInt("template_count", 0),
            targetPlanCount = value.optInt("target_plan_count", 0),
            temporaryPlanCount = value.optInt("temporary_plan_count", 0),
            persistentPlanCount = value.optInt("persistent_plan_count", 0),
            fixedOperationCount = if (value.has("fixed_operation_count")) {
                val count = value.get("fixed_operation_count")
                require(count is Number && count.toDouble() == count.toInt().toDouble())
                count.toInt()
            } else { 0 },
            enforcementMode = value.optString("enforcement_mode", ""),
            overlayPlanCount = value.optInt("overlay_plan_count", 0),
            ownerEpoch = value.optString("owner_epoch", ""),
            androidNetworkGeneration = value.getLong("android_network_generation"),
            networkGeneration = value.getLong("network_generation"),
            generation = value.getLong("generation"),
            contentSHA256 = value.getString("content_sha256"),
            defaultPlan = value.optJSONObject("default_plan")?.let(::decodeDefaultPlan),
            profileID = value.getString("profile_id"),
            profileContentSHA256 = value.getString("profile_content_sha256"),
            graphSHA256 = value.getString("graph_sha256"),
            policySHA256 = value.getString("policy_sha256"),
            networkContextID = value.getString("network_context_id"),
            planCount = value.getInt("plan_count"),
            droppedPlanCount = value.getInt("dropped_plan_count"),
            sourcePlanCount = value.getInt("source_plan_count"),
            validUntilUnixMS = value.getLong("valid_until_unix_ms"),
            scopedReviewAtUnixMS = if (value.has("scoped_review_at_unix_ms")) {
                val raw = value.get("scoped_review_at_unix_ms")
                require(raw is Int || raw is Long)
                (raw as Number).toLong()
            } else null,
        )
        require(status.androidNetworkGeneration >= 0L)
        require(status.networkGeneration > 0L && status.generation > 0L)
        require(status.contentSHA256.isCanonicalRouteSnapshotSHA256())
        require(status.graphSHA256.isCanonicalRouteSnapshotSHA256())
        require(status.policySHA256.isCanonicalRouteSnapshotSHA256())
        require(status.profileContentSHA256.isCanonicalRouteSnapshotSHA256())
        require(status.profileID.isValidRouteSnapshotText(ROUTE_SNAPSHOT_MAX_PROFILE_ID))
        require(status.networkContextID.isValidRouteSnapshotText(ROUTE_SNAPSHOT_MAX_CONTEXT_ID))
        require(status.planCount in (if (status.defaultEntryAbsent) 0 else 1)..ROUTE_SNAPSHOT_MAX_PLANS)
        require(status.droppedPlanCount in 0..ROUTE_SNAPSHOT_MAX_SOURCE_PLANS - status.planCount)
        require(status.sourcePlanCount in status.planCount..ROUTE_SNAPSHOT_MAX_SOURCE_PLANS)
        require(status.defaultEntryAbsent == (status.defaultPlan == null))
        if (status.defaultEntryAbsent) {
            require(status.catalogIdentitySHA256.isCanonicalRouteSnapshotSHA256())
            require(status.enforcementMode in ENFORCEMENT_MODES)
            require(status.overlayPlanCount in 0..ROUTE_SNAPSHOT_MAX_PLANS)
            require(status.planCount == status.templateCount + status.targetPlanCount + status.overlayPlanCount + status.temporaryPlanCount + status.persistentPlanCount + status.fixedOperationCount)
        }
        require(status.temporaryPlanCount in 0..16)
        require(status.defaultEntryAbsent || status.temporaryPlanCount == 0)
        require(status.persistentPlanCount in 0..64)
        require(status.defaultEntryAbsent || status.persistentPlanCount == 0)
        require(status.fixedOperationCount in 0..1024)
        require(status.defaultEntryAbsent || status.fixedOperationCount == 0)
        require(status.templateCount in 0..256 && status.targetPlanCount in 0..1024)
        require(status.templateCount + status.targetPlanCount <= status.planCount)
        require(status.validUntilUnixMS > 0L)
        status.scopedReviewAtUnixMS?.let { require(it > 0L && it < status.validUntilUnixMS) }
        status.defaultPlan?.let { require(status.validUntilUnixMS <= it.validUntilUnixMS) }
        return status
    }

    private fun decodeDefaultPlan(value: JSONObject): AndroidRoutePlanDefaultStatus {
        value.requireExactKeys(DEFAULT_PLAN_KEYS_WITH_OPTIONAL_SECONDARY, optional = setOf("secondary"))
        val status = AndroidRoutePlanDefaultStatus(
            confidenceBPS = value.getInt("confidence_bps"),
            constraintClass = value.getString("constraint_class"),
            constraintSource = value.getString("constraint_source"),
            eligibleCandidateCount = value.getInt("eligible_candidate_count"),
            enforcementMode = value.getString("enforcement_mode"),
            hedgeDelayMS = value.getInt("hedge_delay_ms"),
            primary = decodePath(value.getJSONObject("primary")),
            reasonCode = value.getString("reason_code"),
            secondary = value.optJSONObject("secondary")?.let(::decodePath),
            validUntilUnixMS = value.getLong("valid_until_unix_ms"),
        )
        require(status.confidenceBPS in 0..10_000)
        require(status.constraintClass in CONSTRAINT_CLASSES)
        require(status.constraintSource in CONSTRAINT_SOURCES)
        require(status.eligibleCandidateCount in 1..ROUTE_SNAPSHOT_MAX_PLANS)
        require(status.enforcementMode in ENFORCEMENT_MODES)
        require(status.hedgeDelayMS in 0..30_000)
        require(status.reasonCode in REASON_CODES)
        require(status.validUntilUnixMS > 0L)
        require((status.secondary != null) == (status.hedgeDelayMS > 0))
        return status
    }

    private fun decodePath(value: JSONObject): AndroidRoutePlanStatusPath {
        value.requireExactKeys(PATH_KEYS)
        val path = AndroidRoutePlanStatusPath(
            type = value.getString("type"),
            name = value.getString("name"),
        )
        require(path.type in PATH_TYPES)
        require(path.name == path.name.trim() && path.name.length <= 512)
        require((path.type == "direct") == path.name.isEmpty())
        return path
    }

    private fun JSONObject.requireExactKeys(
        expected: Set<String>,
        optional: Set<String> = emptySet(),
    ) {
        val actual = mutableSetOf<String>()
        val iterator = keys()
        while (iterator.hasNext()) actual += iterator.next()
        require(actual.containsAll(expected - optional) && expected.containsAll(actual)) {
            "RoutePlanSnapshot JSON fields differ"
        }
    }

    private companion object {
        val RECEIPT_KEYS = setOf("content_sha256", "disposition", "generation", "plan_count")
        val STATUS_KEYS = setOf(
            "android_network_generation",
            "content_sha256",
            "default_plan",
            "dropped_plan_count",
            "generation",
            "graph_sha256",
            "installed",
            "network_context_id",
            "network_generation",
            "plan_count",
            "policy_sha256",
            "profile_id",
            "profile_content_sha256",
            "source_plan_count",
            "valid_until_unix_ms",
        )
        val DEFAULT_PLAN_KEYS_WITH_OPTIONAL_SECONDARY = setOf(
            "confidence_bps",
            "constraint_class",
            "constraint_source",
            "eligible_candidate_count",
            "enforcement_mode",
            "hedge_delay_ms",
            "primary",
            "reason_code",
            "secondary",
            "valid_until_unix_ms",
        )
        val PATH_KEYS = setOf("name", "type")
        val PATH_TYPES = setOf("direct", "proxy_group", "node")
        val CONSTRAINT_CLASSES = setOf("fixed", "adaptive", "fallback")
        val CONSTRAINT_SOURCES = setOf(
            "fixed_overlay",
            "selected_rule",
            "imported_rule",
            "profile_fallback",
            "engine_mode",
            "resolution_missing",
        )
        val ENFORCEMENT_MODES = setOf("observe", "enforce")
        val REASON_CODES = setOf(
            "fixed_path",
            "only_eligible_path",
            "highest_weighted_score",
            "preference_tie_break",
            "previous_plan_hysteresis",
            "target_transfer_preferred",
        )
    }
}

internal fun AndroidRoutePlanSnapshotStatus.matches(
    expectation: AndroidRoutePlanSnapshotExpectation,
): Boolean = installed &&
    androidNetworkGeneration == expectation.androidNetworkGeneration &&
    networkGeneration == expectation.networkGeneration &&
    generation == expectation.generation &&
    contentSHA256 == expectation.contentSHA256 &&
    profileID == expectation.profileID &&
    graphSHA256 == expectation.graphSHA256 &&
    policySHA256 == expectation.policySHA256 &&
    networkContextID == expectation.networkContextID &&
    planCount == expectation.planCount &&
    droppedPlanCount == expectation.droppedPlanCount

private fun String.isCanonicalRouteSnapshotSHA256(): Boolean =
    matches(Regex("sha256:[0-9a-f]{64}"))

private fun String.isValidRouteSnapshotText(maxLength: Int): Boolean =
    isNotBlank() && this == trim() && length <= maxLength && none(Char::isISOControl)
