package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidMihomoRoutePlanSnapshotInstallerTest {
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
        return statusOverride ?: statusJSON(expectation)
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
