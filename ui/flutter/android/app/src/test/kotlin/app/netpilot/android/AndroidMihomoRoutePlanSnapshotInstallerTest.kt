package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidMihomoRoutePlanSnapshotInstallerTest {
    @Test
    fun `fixed operations are counted separately without granting automatic routing`() {
        val expected = expectation().copy(planCount = 2, droppedPlanCount = 0)
        val value = org.json.JSONObject(statusJSON(expected))
            .put("default_entry_absent", true).put("default_plan", org.json.JSONObject.NULL)
            .put("catalog_identity_sha256", "sha256:${"f".repeat(64)}")
            .put("template_count", 0).put("target_plan_count", 0).put("overlay_plan_count", 0)
            .put("fixed_operation_count", 2).put("enforcement_mode", "enforce")
            .put("automatic_routing_state", "migration_required")
        val native = FakeRoutePlanSnapshotNative(expected).apply { statusOverride = value.toString() }
        val installer = AndroidMihomoRoutePlanSnapshotInstaller(native)
        installer.install("{}", expected)
        assertEquals(2, installer.status().fixedOperationCount)
        assertEquals("migration_required", installer.status().automaticRoutingState)
        for (bad in listOf(-1, 0, 1, 1025, "2", 2.5, true, org.json.JSONObject.NULL)) {
            native.statusOverride = org.json.JSONObject(value.toString()).put("fixed_operation_count", bad).toString()
            assertFails { installer.status() }
        }
        native.statusOverride = org.json.JSONObject(value.toString()).apply { remove("fixed_operation_count") }.toString()
        assertFails { installer.status() }
        native.statusOverride = org.json.JSONObject(statusJSON(expected)).put("fixed_operation_count", 2).toString()
        assertFails { installer.status() }
    }
    @Test
    fun `missing legacy or bounded migration state preserves owned install validation`() {
        val expected = expectation()
        val epoch = "rm1:" + "a".repeat(32) + ":1"
        for (state in listOf(null, "legacy", "migration_required")) {
            val payload = org.json.JSONObject(statusJSON(expected)).put("owner_epoch", epoch)
            if (state != null) payload.put("automatic_routing_state", state)
            val native = FakeRoutePlanSnapshotNative(expected).apply { statusOverride = payload.toString() }
            val installer = AndroidMihomoRoutePlanSnapshotInstaller(native)
            val receipt = installer.installForOwner("{}", expected, epoch)
            assertEquals(epoch, receipt.ownerEpoch)
            assertEquals(state ?: "legacy", installer.status().automaticRoutingState)
            assertEquals("enforce", installer.status().defaultPlan?.enforcementMode)
        }
    }

    @Test
    fun `status cannot invent an automatic routing grant or malformed migration state`() {
        val native = FakeRoutePlanSnapshotNative(expectation())
        val installer = AndroidMihomoRoutePlanSnapshotInstaller(native)
        for (state in listOf("enabled", "authorized", "all_rules", "enforce", "", "MIGRATION_REQUIRED", true, 1, org.json.JSONObject.NULL)) {
            native.statusOverride = org.json.JSONObject(statusJSON(expectation())).put("automatic_routing_state", state).toString()
            assertFails { installer.status() }
            assertFails { installer.install("{}", expectation()) }
        }
        native.statusOverride = org.json.JSONObject().put("installed", false).put("automatic_routing_state", "migration_required").toString()
        assertFails { installer.status() }
    }

    @Test
    fun `transport comparison reason is retained without accepting invented improvement reasons`() {
        val native = FakeRoutePlanSnapshotNative(expectation())
        native.statusOverride = statusJSON(expectation()).replace("only_eligible_path", "target_transfer_preferred")
        val installer = AndroidMihomoRoutePlanSnapshotInstaller(native)
        assertEquals("target_transfer_preferred", installer.status().defaultPlan?.reasonCode)
        native.statusOverride = statusJSON(expectation()).replace("only_eligible_path", "download_completed_faster")
        assertFails { installer.status() }
    }

    @Test
    fun `persistent class is counted separately and cannot disappear from native status`() {
        val payload = checkNotNull(javaClass.classLoader?.getResourceAsStream("temporary_target_core/active.native-status.json"))
            .bufferedReader().use { it.readText() }
        // Native temporary fixture plus an explicit modeled persistent class.
        val value = org.json.JSONObject(payload)
        val total = value.getInt("plan_count") + 2
        value.put("persistent_plan_count", 2).put("plan_count", total)
            .put("source_plan_count", value.getInt("source_plan_count") + 2)
        val native = FakeRoutePlanSnapshotNative(expectation()).apply { statusOverride = value.toString() }
        val installer = AndroidMihomoRoutePlanSnapshotInstaller(native)
        val status = installer.status()
        assertEquals(2, status.persistentPlanCount)
        assertEquals(1, status.temporaryPlanCount)
        assertEquals(total, status.planCount)
        native.statusOverride = org.json.JSONObject(value.toString()).apply { remove("persistent_plan_count") }.toString()
        assertFails { installer.status() }
        for (bad in listOf(-1, 0, 1, 65)) {
            native.statusOverride = org.json.JSONObject(value.toString()).put("persistent_plan_count", bad).toString()
            assertFails { installer.status() }
        }
        val global = org.json.JSONObject(statusJSON(expectation())).put("persistent_plan_count", 1)
        native.statusOverride = global.toString()
        assertFails { installer.status() }
    }

    @Test
    fun `real native temporary collection status preserves exact total and rejects omitted class`() {
        val payload = checkNotNull(javaClass.classLoader?.getResourceAsStream("temporary_target_core/active.native-status.json"))
            .bufferedReader().use { it.readText() }
        val native = FakeRoutePlanSnapshotNative(expectation()).apply { statusOverride = payload }
        val installer = AndroidMihomoRoutePlanSnapshotInstaller(native)
        val status = installer.status()
        assertTrue(status.installed && status.defaultEntryAbsent)
        assertEquals(1, status.temporaryPlanCount)
        assertEquals(status.templateCount + status.targetPlanCount + status.overlayPlanCount + status.temporaryPlanCount, status.planCount)
        native.statusOverride = org.json.JSONObject(payload).apply { remove("temporary_plan_count") }.toString()
        assertFails { installer.status() }
        for (bad in listOf(-1, 0, 2, 17)) {
            native.statusOverride = org.json.JSONObject(payload).put("temporary_plan_count", bad).toString()
            assertFails { installer.status() }
        }
    }

    @Test
    fun `catalog only installation carries no global primary and counts actual plans`() {
        val expected = expectation().copy(planCount = 0, droppedPlanCount = 0)
        val native = FakeRoutePlanSnapshotNative(expected)
        val catalog = org.json.JSONObject(statusJSON(expected))
            .put("default_entry_absent", true)
            .put("default_plan", org.json.JSONObject.NULL)
            .put("catalog_identity_sha256", "sha256:${"f".repeat(64)}")
            .put("template_count", 0)
            .put("target_plan_count", 0)
            .put("overlay_plan_count", 0)
            .put("enforcement_mode", "enforce")
        native.statusOverride = catalog.toString()
        val installer = AndroidMihomoRoutePlanSnapshotInstaller(native)
        installer.install("{}", expected)
        val status = installer.status()
        assertTrue(status.defaultEntryAbsent)
        assertEquals(null, status.defaultPlan)
        assertEquals(0, status.planCount)
        assertEquals("enforce", status.enforcementMode)
        native.statusOverride = catalog.put("template_count", 1).toString()
        assertFails { installer.status() }
        native.statusOverride = catalog.put("template_count", 0).put("default_entry_absent", false).toString()
        assertFails { installer.status() }
    }

    @Test
    fun `install validates native receipt and fresh status against Core expectation`() {
        val expectation = expectation()
        val native = FakeRoutePlanSnapshotNative(expectation)
        val installer = AndroidMihomoRoutePlanSnapshotInstaller(native)

        val receipt = installer.install("{\"canonical\":true}", expectation)

        assertEquals(AndroidRoutePlanSnapshotInstallDisposition.Installed, receipt.disposition)
        assertEquals(expectation.generation, receipt.generation)
        assertEquals("{\"canonical\":true}", native.installedPayload)
        assertEquals(1, native.statusReads)
    }

    @Test
    fun `receipt or status mismatch fails closed`() {
        val expectation = expectation()
        val wrongReceipt = FakeRoutePlanSnapshotNative(
            expectation.copy(contentSHA256 = "sha256:${"d".repeat(64)}"),
        )
        assertFails {
            AndroidMihomoRoutePlanSnapshotInstaller(wrongReceipt)
                .install("{}", expectation)
        }

        val wrongStatus = FakeRoutePlanSnapshotNative(expectation).apply {
            statusOverride = statusJSON(expectation.copy(networkContextID = "network:other"))
        }
        assertFails {
            AndroidMihomoRoutePlanSnapshotInstaller(wrongStatus)
                .install("{}", expectation)
        }
    }

    @Test
    fun `setup review is optional and never becomes a validity extension`() {
        val expected = expectation()
        val native = FakeRoutePlanSnapshotNative(expected)
        val reader = AndroidMihomoRoutePlanSnapshotInstaller(native)
        val hard = reader.status().validUntilUnixMS
        assertEquals(hard, reader.status().nextReviewAfter(1L))
        val key = "scoped_review_at_unix_ms"
        fun statusWith(x: Any): AndroidRoutePlanSnapshotStatus {
            native.statusOverride = org.json.JSONObject(statusJSON(expected)).put(key, x).toString()
            return reader.status()
        }
        val early = hard - 5_550L
        val status = statusWith(early)
        assertEquals(hard, status.validUntilUnixMS)
        assertEquals(early, status.nextReviewAfter(early - 1L))
        assertEquals(hard, status.nextReviewAfter(early))
        assertEquals(hard, status.nextReviewAfter(early + 1L))
        for (x in listOf(-1L, 0, hard, hard + 1L, "123", 1.25, org.json.JSONObject.NULL, true)) {
            assertFails { statusWith(x) }
        }
    }

    @Test
    fun `status and clear preserve a bounded no-plan projection`() {
        val expectation = expectation()
        val native = FakeRoutePlanSnapshotNative(expectation)
        val installer = AndroidMihomoRoutePlanSnapshotInstaller(native)

        assertTrue(installer.status().installed)
        installer.clear()
        assertTrue(native.cleared)
        native.statusOverride = """{"installed":false}"""
        val empty = installer.status()
        assertFalse(empty.installed)
        assertEquals(0L, empty.generation)
        assertEquals(0, empty.planCount)
    }

    @Test
    fun `owned install verifies exact capture epoch in receipt and fresh status`() {
        val epoch = "rm1:" + "a".repeat(32) + ":1"
        val native = FakeRoutePlanSnapshotNative(expectation())
        val installer = AndroidMihomoRoutePlanSnapshotInstaller(native)
        assertEquals(epoch, installer.installForOwner("{}", expectation(), epoch).ownerEpoch)
        assertEquals(epoch, installer.status().ownerEpoch)
        native.ownedReceiptOverride = "rm1:" + "b".repeat(32) + ":1"
        assertFails { installer.installForOwner("{}", expectation(), epoch) }
        native.ownedReceiptOverride = null
        native.statusOverride = statusJSON(expectation())
        assertFails { installer.installForOwner("{}", expectation(), epoch) }
    }

    private fun expectation() = AndroidRoutePlanSnapshotExpectation(
        androidNetworkGeneration = 7L,
        networkGeneration = 3L,
        generation = 7L,
        contentSHA256 = "sha256:${"a".repeat(64)}",
        profileID = "profile-a",
        graphSHA256 = "sha256:${"b".repeat(64)}",
        policySHA256 = "sha256:${"c".repeat(64)}",
        networkContextID = "network:context-a",
        planCount = 3,
        droppedPlanCount = 1,
    )

    private fun assertFails(action: () -> Unit) {
        var failed = false
        try {
            action()
        } catch (_: IllegalArgumentException) {
            failed = true
        } catch (_: IllegalStateException) {
            failed = true
        }
        assertTrue(failed)
    }
}

private class FakeRoutePlanSnapshotNative(
    private val expectation: AndroidRoutePlanSnapshotExpectation,
) : AndroidMihomoRoutePlanSnapshotNativePort {
    var installedPayload = ""
    var statusReads = 0
    var cleared = false
    var statusOverride: String? = null
    var ownedReceiptOverride: String? = null
    private var ownerEpoch = ""

    override fun installForOwner(payload: String, ownerEpoch: String): String {
        val receipt = org.json.JSONObject(install(payload))
        this.ownerEpoch = ownerEpoch
        return receipt.put("owner_epoch", ownedReceiptOverride ?: ownerEpoch).toString()
    }

    override fun install(payload: String): String {
        installedPayload = payload
        return """{
          "content_sha256":"${expectation.contentSHA256}",
          "disposition":"installed",
          "generation":${expectation.generation},
          "plan_count":${expectation.planCount}
        }"""
    }

    override fun status(): String {
        statusReads += 1
        return statusOverride ?: org.json.JSONObject(statusJSON(expectation)).apply {
            if (ownerEpoch.isNotEmpty()) put("owner_epoch", ownerEpoch)
        }.toString()
    }

    override fun clear() {
        cleared = true
    }
}

private fun statusJSON(expectation: AndroidRoutePlanSnapshotExpectation): String = """{
  "installed":true,
              "valid_until_unix_ms":4102444800000,
  "android_network_generation":${expectation.androidNetworkGeneration},
  "network_generation":${expectation.networkGeneration},
  "generation":${expectation.generation},
  "content_sha256":"${expectation.contentSHA256}",
  "default_plan":{
    "confidence_bps":0,
    "constraint_class":"fallback",
    "constraint_source":"profile_fallback",
    "eligible_candidate_count":1,
    "enforcement_mode":"enforce",
    "hedge_delay_ms":0,
    "primary":{"name":"","type":"direct"},
    "reason_code":"only_eligible_path",
    "valid_until_unix_ms":4102444800000
  },
  "profile_id":"${expectation.profileID}",
  "profile_content_sha256":"sha256:${"e".repeat(64)}",
  "graph_sha256":"${expectation.graphSHA256}",
  "policy_sha256":"${expectation.policySHA256}",
  "network_context_id":"${expectation.networkContextID}",
  "plan_count":${expectation.planCount},
  "dropped_plan_count":${expectation.droppedPlanCount},
  "source_plan_count":${expectation.planCount + expectation.droppedPlanCount}
}"""
