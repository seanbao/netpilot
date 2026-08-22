package app.netpilot.android

import org.junit.Assert.*
import org.junit.Test

class ScopedAuthorityReadFenceTest {
    private val expected = ScopedAuthorityReadFence.Identity("owner", "artifact", "network", 1, 2, 3, 4, 5, "rule", "proxy")
    private val fresh = ScopedAuthorityReadFence.Observation(true, true, 1, expected, 2_000)

    private fun assess(value: ScopedAuthorityReadFence.Observation = fresh, slotSame: Boolean = true,
        grantExpiry: Long = 0, now: Long = 1_000, identity: ScopedAuthorityReadFence.Identity = expected) =
        ScopedAuthorityReadFence.assess(value, identity, slotSame, grantExpiry, now)

    private fun rejects(field: String, action: () -> Unit) {
        val error = assertThrows(IllegalStateException::class.java) { action() }
        assertTrue(error.message, error.message!!.contains("$field=false"))
    }

    @Test fun `same known current source is ready with indefinite or live grant`() {
        assertEquals(ScopedAuthorityReadFence.Readiness.READY, assess().readiness)
        assertEquals(ScopedAuthorityReadFence.Readiness.READY, assess(grantExpiry = 1_001).readiness)
    }

    @Test fun `naturally expired same source may wait then fresh source becomes ready`() {
        for (current in listOf(false, true)) {
            assertEquals(ScopedAuthorityReadFence.Readiness.AWAIT_SAME_SOURCE_REFRESH,
                assess(fresh.copy(current = current, validUntilUnixMS = 999)).readiness)
            assertEquals(ScopedAuthorityReadFence.Readiness.AWAIT_SAME_SOURCE_REFRESH,
                assess(fresh.copy(current = current, validUntilUnixMS = 1_000)).readiness)
        }
        assertEquals(ScopedAuthorityReadFence.Readiness.READY, assess(fresh.copy(validUntilUnixMS = 3_000)).readiness)
    }

    @Test fun `same future source waits without readiness until independently current`() {
        val waiting = fresh.copy(current = false)
        assertEquals(ScopedAuthorityReadFence.Readiness.AWAIT_SAME_SOURCE_REFRESH,
            assess(waiting, grantExpiry = 1_500).readiness)
        assertEquals(ScopedAuthorityReadFence.Readiness.READY,
            assess(fresh, grantExpiry = 1_500, now = 1_001).readiness)
        assertEquals(2_000L, waiting.validUntilUnixMS)
        assertFalse(waiting.current)
    }

    @Test fun `persistently noncurrent same source never grants readiness`() {
        for (now in listOf(1_000L, 1_001L, 1_999L, 2_000L, 2_001L)) {
            assertEquals(ScopedAuthorityReadFence.Readiness.AWAIT_SAME_SOURCE_REFRESH,
                assess(fresh.copy(current = false), now = now).readiness)
        }
    }

    @Test fun `uninstalled or missing duplicate scope cannot wait at expiry`() {
        for (until in listOf(999L, 2_000L)) {
            rejects("installed") { assess(fresh.copy(installed = false, current = false, validUntilUnixMS = until)) }
            for (count in listOf(-1L, 0L, 2L)) {
                rejects("scope_count_one") { assess(fresh.copy(current = false, scopeCount = count, validUntilUnixMS = until)) }
            }
        }
    }

    @Test fun `every owner artifact network and native identity change rejects even at expiry`() {
        val changed = listOf(
            "owner_same" to expected.copy(ownerEpoch = "other"),
            "artifact_same" to expected.copy(artifactSHA256 = "other"),
            "network_context_same" to expected.copy(networkContextID = "other"),
            "android_network_generation_same" to expected.copy(androidNetworkGeneration = 2),
            "network_generation_same" to expected.copy(networkGeneration = 3),
            "dns_epoch_same" to expected.copy(dnsEpoch = 4),
            "route_epoch_same" to expected.copy(routeEpoch = 5),
            "native_epoch_same" to expected.copy(nativeEpoch = 6),
            "rule_revision_same" to expected.copy(ruleRevision = "other"),
            "proxy_revision_same" to expected.copy(proxyRevision = "other"),
        )
        for ((field, identity) in changed) {
            for (until in listOf(999L, 2_000L)) {
                rejects(field) { assess(fresh.copy(current = false, identity = identity, validUntilUnixMS = until)) }
            }
        }
    }

    @Test fun `unknown identity cannot become a same source refresh wait`() {
        val unknown = listOf(expected.copy(ownerEpoch = ""), expected.copy(artifactSHA256 = ""),
            expected.copy(networkContextID = ""), expected.copy(androidNetworkGeneration = 0),
            expected.copy(networkGeneration = 0), expected.copy(dnsEpoch = 0), expected.copy(routeEpoch = 0),
            expected.copy(nativeEpoch = 0), expected.copy(ruleRevision = ""), expected.copy(proxyRevision = ""))
        for (identity in unknown) {
            rejects("observed_identity_known") { assess(fresh.copy(identity = identity, validUntilUnixMS = 999)) }
            rejects("expected_identity_known") { assess(fresh.copy(identity = identity, validUntilUnixMS = 999), identity = identity) }
        }
    }

    @Test fun `unknown clocks and expiry are rejected rather than treated as natural expiry`() {
        for (unknown in listOf(-1L, 0L)) {
            rejects("scope_expiry_known") { assess(fresh.copy(validUntilUnixMS = unknown)) }
            rejects("now_known") { assess(now = unknown) }
        }
        rejects("grant_expiry_known") { assess(fresh.copy(validUntilUnixMS = 999), grantExpiry = -1) }
    }

    @Test fun `revoked replaced absent or expired grant rejects before refresh waiting`() {
        for (until in listOf(999L, 2_000L)) {
            rejects("grant_slot_same") { assess(fresh.copy(current = false, validUntilUnixMS = until), slotSame = false) }
            for (expiry in listOf(999L, 1_000L)) {
                rejects("grant_unexpired") { assess(fresh.copy(current = false, validUntilUnixMS = until), grantExpiry = expiry) }
            }
        }
    }

    @Test fun `failure diagnostics retain predicate names and times without opaque identities`() {
        val observation = fresh.copy(current = false)
        val message = assess(observation).diagnostic
        val error = assertThrows(IllegalStateException::class.java) { assess(observation, slotSame = false) }
        assertTrue(error.message!!.contains("grant_slot_same=false"))
        assertTrue(error.message!!.contains("current=false"))
        assertTrue(message.contains("current=false"))
        assertTrue(message.contains("now_unix_ms=1000 scope_valid_until_unix_ms=2000 grant_expires_at_unix_ms=0"))
        assertFalse(message.contains("owner=owner"))
        assertFalse(message.contains("artifact=artifact"))
        assertFalse(message.contains("network=network"))
    }

    @Test fun `live held deadline reserves release time but completed held no longer limits operations`() {
        assertEquals(85_000L, ScopedAuthorityReadFence.operationDeadline(180_000, 90_000))
        assertEquals(60_000L, ScopedAuthorityReadFence.operationDeadline(60_000, 90_000))
        assertEquals(180_000L, ScopedAuthorityReadFence.operationDeadline(180_000, null))
        assertThrows(IllegalStateException::class.java) { ScopedAuthorityReadFence.operationDeadline(180_000, 5_000) }
    }

    @Test fun `read readiness keeps original eight seconds and never exceeds parent boundary`() {
        assertEquals(18_000L, ScopedAuthorityReadFence.readDeadline(10_000, 85_000))
        assertEquals(85_000L, ScopedAuthorityReadFence.readDeadline(80_000, 85_000))
        assertThrows(IllegalStateException::class.java) { ScopedAuthorityReadFence.readDeadline(85_000, 85_000) }
    }

    @Test fun `readiness waiting keeps the original absolute read held and trial boundaries`() {
        val parent = ScopedAuthorityReadFence.operationDeadline(180_000, 90_000)
        val originalReadUntil = ScopedAuthorityReadFence.readDeadline(10_000, parent)
        assertEquals(18_000L, originalReadUntil)
        assertEquals(ScopedAuthorityReadFence.Readiness.AWAIT_SAME_SOURCE_REFRESH,
            assess(fresh.copy(current = false)).readiness)
        assertEquals(originalReadUntil, ScopedAuthorityReadFence.readDeadline(17_999, originalReadUntil))
        assertThrows(IllegalStateException::class.java) { ScopedAuthorityReadFence.readDeadline(18_000, originalReadUntil) }
        assertEquals(85_000L, parent)
        assertEquals(85_000L, ScopedAuthorityReadFence.readDeadline(84_000, parent))
        val trial = ScopedAuthorityReadFence.isolationWindow(10_000, 1_000_000, 180_000, 1_060_000)
        assertEquals(70_000L, trial.absoluteDeadline)
        assertThrows(IllegalStateException::class.java) { ScopedAuthorityReadFence.checkIsolationWindow(trial, 70_000, 1_060_000) }
    }

    @Test fun `each new resource reserves its original read phase before using at most twenty four seconds`() {
        val nominal = ScopedAuthorityReadFence.resourceBudget(10_000, 85_000, 24_000)
        assertEquals(24_000, nominal.timeoutMS)
        assertEquals(34_000L, nominal.absoluteDeadline)
        val clamped = ScopedAuthorityReadFence.resourceBudget(70_000, 85_000, 24_000)
        assertEquals(7_000, clamped.timeoutMS)
        assertEquals(77_000L, clamped.absoluteDeadline)
        assertThrows(IllegalStateException::class.java) { ScopedAuthorityReadFence.resourceBudget(77_000, 85_000, 24_000) }
        assertThrows(IllegalStateException::class.java) { ScopedAuthorityReadFence.resourceBudget(78_000, 85_000, 24_000) }
    }

    @Test fun `held ninety seconds and small control twenty four seconds remain maxima under earlier global limit`() {
        val held = ScopedAuthorityReadFence.resourceBudget(10_000, 60_000, 90_000, 0)
        assertEquals(50_000, held.timeoutMS)
        assertEquals(60_000L, held.absoluteDeadline)
        val small = ScopedAuthorityReadFence.resourceBudget(10_000, 180_000, 24_000)
        assertEquals(24_000, small.timeoutMS)
        assertThrows(IllegalStateException::class.java) { ScopedAuthorityReadFence.resourceBudget(60_000, 60_000, 90_000, 0) }
    }

    @Test fun `child setup DNS and transfer consume one absolute budget without renewing it`() {
        val deadline = ScopedAuthorityReadFence.childDeadline(1_000, 24_000, 10_000)
        assertEquals(10_000L, deadline)
        assertEquals(10_000L, ScopedAuthorityReadFence.childDeadline(4_000, 24_000, deadline))
        assertEquals(10_000L, ScopedAuthorityReadFence.childDeadline(9_999, 24_000, deadline))
        assertThrows(IllegalStateException::class.java) { ScopedAuthorityReadFence.childDeadline(10_000, 24_000, deadline) }
        assertThrows(IllegalStateException::class.java) { ScopedAuthorityReadFence.childDeadline(1_000, 0, deadline) }
        assertEquals(Long.MAX_VALUE, ScopedAuthorityReadFence.childDeadline(Long.MAX_VALUE - 1, 24_000, Long.MAX_VALUE))
    }

    @Test fun `isolation preserves the original sixty second trial window and fails explicitly at expiry`() {
        val window = ScopedAuthorityReadFence.isolationWindow(10_000, 1_000_000, 180_000, 1_060_000)
        assertEquals(70_000L, window.absoluteDeadline)
        ScopedAuthorityReadFence.checkIsolationWindow(window, 69_999, 1_059_999)
        assertThrows(IllegalStateException::class.java) { ScopedAuthorityReadFence.checkIsolationWindow(window, 70_000, 1_059_999) }
        assertThrows(IllegalStateException::class.java) { ScopedAuthorityReadFence.checkIsolationWindow(window, 60_000, 1_060_000) }
        assertThrows(IllegalStateException::class.java) { ScopedAuthorityReadFence.isolationWindow(10_000, 1_000_000, 180_000, 1_000_000) }
        assertThrows(IllegalStateException::class.java) { ScopedAuthorityReadFence.isolationWindow(10_000, 0, 180_000, 1_060_000) }
        assertThrows(IllegalStateException::class.java) { ScopedAuthorityReadFence.isolationWindow(10_000, 1_000_000, 180_000, 0) }
    }

    @Test fun `isolation with absent trial adds no trial or held deadline after held completion`() {
        val window = ScopedAuthorityReadFence.isolationWindow(70_000, 1_000_000, 180_000, null)
        assertEquals(180_000L, window.absoluteDeadline)
        assertNull(window.trialValidUntilUnixMS)
        ScopedAuthorityReadFence.checkIsolationWindow(window, 170_000, 1_200_000)
        assertEquals(178_000L, ScopedAuthorityReadFence.readDeadline(170_000,
            minOf(window.absoluteDeadline, ScopedAuthorityReadFence.operationDeadline(180_000, null))))
    }
}
