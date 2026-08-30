package app.netpilot.android

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class RuntimeRouteAttemptBindingTest {
    @Test
    fun `production parser retains native attempt identity alongside exact transfer windows`() {
        val snapshot = parseMihomoConnections(connection(metadata()), 100L).single()
        assertEquals(RuntimeRouteAttemptBinding(ATTEMPT, OWNER), snapshot.routeAttemptBinding)
        assertEquals("", snapshot.routeAttemptBindingIssue)
        assertEquals(1_000L, snapshot.transferWindows.single().downloadEndBytes)
        assertEquals("actual-leaf", snapshot.chain.single())
        // Both generations retain their exact spelling beyond double precision.
        assertTrue(snapshot.routeAttemptBinding!!.nativeOwnerEpoch.endsWith("9007199254740993"))
        assertTrue(snapshot.routeAttemptBinding.attemptID.endsWith("18446744073709551615"))
    }

    @Test
    fun `lifecycle mapper forwards exact typed transfer and drops invalid optional capture`() {
        val snapshot = parseMihomoConnections(connection(metadata()), 1_700_000_002_000L).single()
        val message = RuntimeConnectionEventMapper.lifecycleObservation("profile-1", snapshot, false, 1_700_000_002_000L)
        assertTrue(message.hasTransfer())
        assertEquals(ATTEMPT, message.transfer.attemptId)
        assertEquals(OWNER, message.transfer.nativeOwnerEpoch)
        assertEquals(1_700_000_000_000_000_000L, message.transfer.windowsList.single().startedUnixNs)
        val decoded = app.netpilot.contract.v1.RuntimeObservation.parseFrom(message.toByteArray())
        assertEquals(message, decoded)
        assertTrue(runtimeTransferObservationIsValid(decoded))
        val malformed = decoded.toBuilder().setTransfer(decoded.transfer.toBuilder().setWindows(0,
            decoded.transfer.getWindows(0).toBuilder().setElapsedNs(0))).build()
        assertTrue(!runtimeTransferObservationIsValid(malformed))
        val lost = snapshot.copy(routeAttemptBinding = null)
        val ordinary = RuntimeConnectionEventMapper.lifecycleObservation("profile-1", lost, false, 1_700_000_002_000L)
        assertTrue(!ordinary.hasTransfer())
        assertEquals(1_000L, ordinary.downloadBytes)
        val backwardsClock = RuntimeConnectionEventMapper.lifecycleObservation("profile-1", snapshot, false, 1_600_000_000_000L)
        assertTrue(!backwardsClock.hasTransfer())
        assertEquals(1_000L, backwardsClock.downloadBytes)
    }

    @Test
    fun `malformed link never hides counters or borrows current owner`() {
        val invalid = listOf(
            metadata().apply { remove("routeAttemptId") },
            metadata().apply { remove("routeAttemptOwnerEpoch") },
            metadata().put("routeAttemptId", 1),
            metadata().put("routeAttemptId", JSONObject.NULL),
            metadata().put("routeAttemptId", ATTEMPT.replace("18446744073709551615", "18446744073709551616")),
            metadata().put("routeAttemptId", "a".repeat(32) + ":01"),
            metadata().put("routeAttemptId", "a".repeat(32) + ":0"),
            metadata().put("routeAttemptId", " $ATTEMPT"),
            metadata().put("routeAttemptId", "https://private.invalid/secret"),
            metadata().put("routeAttemptOwnerEpoch", "rm1:" + "b".repeat(32) + ":9223372036854775808"),
            metadata().put("routeAttemptOwnerEpoch", "rm1:" + "0".repeat(32) + ":1"),
            metadata().put("routeAttemptOwnerEpoch", "rm1:" + "b".repeat(32) + ":01"),
            metadata().put("routeAttemptOwnerEpoch", ""),
        )
        for (value in invalid) {
            val snapshot = parseMihomoConnections(connection(value), 100L).single()
            assertNull(snapshot.routeAttemptBinding)
            assertEquals("invalid_route_attempt_binding", snapshot.routeAttemptBindingIssue)
            assertEquals("connection-1", snapshot.id)
            assertEquals(1_000L, snapshot.download)
            assertEquals(1, snapshot.transferWindows.size)
        }
    }

    @Test
    fun `legacy and unbound snapshots do not infer or inherit a prior attempt`() {
        val cursor = MihomoConnectionDeltaCursor(nowMs = { 1_000L })
        assertEquals(OWNER, cursor.accept(mihomoTestFrame(1, connection(metadata()))).snapshots.single().routeAttemptBinding!!.nativeOwnerEpoch)
        val unbound = metadata().apply { remove("routeAttemptId"); remove("routeAttemptOwnerEpoch") }
        val next = cursor.accept(mihomoTestFrame(2, connection(unbound))).snapshots.single()
        assertNull(next.routeAttemptBinding)
        assertEquals("", next.routeAttemptBindingIssue)
        assertEquals(1_000L, next.download)
        assertEquals(1, next.transferWindows.size)
        assertTrue(cursor.accept("").snapshots.isEmpty())
    }

    private fun metadata(): JSONObject = JSONObject()
        .put("host", "download.example").put("network", "tcp")
        .put("routeAttemptId", ATTEMPT).put("routeAttemptOwnerEpoch", OWNER)
        .put("routeOwnerEpoch", "rm1:" + "c".repeat(32) + ":2")

    private fun connection(metadata: JSONObject): String = """
        {"connections":[{"id":"connection-1","metadata":$metadata,"start":"2023-11-14T22:13:20Z",
        "upload":0,"download":1000,"chains":["actual-leaf"],"transferWindows":[{
        "sequence":1,"startedUnixNs":1700000000000000000,"observedUnixNs":1700000001000000000,
        "elapsedNs":1000000000,"uploadStartBytes":0,"uploadEndBytes":0,"downloadStartBytes":0,"downloadEndBytes":1000}]}]}
    """.trimIndent()

    private companion object {
        val ATTEMPT = "a".repeat(32) + ":18446744073709551615"
        val OWNER = "rm1:" + "b".repeat(32) + ":9007199254740993"
    }
}
