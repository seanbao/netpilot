package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class RuntimeTransferWindowTest {
    @Test
    fun `production connection parser retains exact nanoseconds and separate direction counters`() {
        val snapshot = parseMihomoConnections(connection(window()), 100L).single()
        assertEquals("download.example", snapshot.host)
        assertEquals(listOf("actual-node", "original-group"), snapshot.chain)
        assertEquals("", snapshot.transferWindowIssue)
        val sample = snapshot.transferWindows.single()
        assertEquals(START, sample.startedUnixNS)
        assertEquals(START + 1_000_000_000L, sample.observedUnixNS)
        assertEquals(1_000_000_000L, sample.elapsedNS)
        assertEquals(100L, sample.uploadEndBytes - sample.uploadStartBytes)
        assertEquals(1_000L, sample.downloadEndBytes - sample.downloadStartBytes)
        assertFalse(sample.terminal)
    }

    @Test
    fun `invalid optional windows leave connection lifecycle available but never fabricate samples`() {
        val valid = window()
        val invalid = listOf(
            valid.replace("\"sequence\":1", "\"sequence\":0"),
            valid.replace("\"sequence\":1", "\"sequence\":9223372036854775808"),
            valid.replace("\"sequence\":1", "\"sequence\":1.0"),
            valid.replace("\"elapsedNs\":1000000000", "\"elapsedNs\":\"1000000000\""),
            valid.replace("\"elapsedNs\":1000000000", "\"elapsedNs\":0"),
            valid.replace("\"downloadEndBytes\":1000", "\"downloadEndBytes\":-1"),
            valid.replace("\"downloadEndBytes\":1000", "\"downloadEndBytes\":1001"),
            valid.replace("\"uploadStartBytes\":0", "\"uploadStartBytes\":101"),
            valid.replace("\"startedUnixNs\":$START,", ""),
            valid.dropLast(1) + ",\"url\":\"https://private.invalid/secret\"}",
            valid.replace("\"terminal\":false", "\"terminal\":true"),
        )
        for (candidate in invalid) {
            val snapshot = parseMihomoConnections(connection(candidate), 100L).single()
            assertEquals("connection-1", snapshot.id)
            assertEquals(1_000L, snapshot.download)
            assertEquals("invalid_transfer_windows", snapshot.transferWindowIssue)
            assertTrue(snapshot.transferWindows.isEmpty())
        }
    }

    @Test
    fun `retained prefix can be evicted but internal gaps overlapping windows and excessive history are rejected`() {
        assertEquals(8L, parseMihomoConnections(connection(window(sequence = 8)), 100L).single().transferWindows.single().sequence)
        val first = window(downloadEnd = 500)
        val next = window(sequence = 2, start = START + 1_000_000_000L, uploadStart = 100, downloadStart = 500)
        assertEquals(2, parseMihomoConnections(connection("$first,$next"), 100L).single().transferWindows.size)
        for (invalid in listOf(
            "$first," + next.replace("\"sequence\":2", "\"sequence\":3"),
            "$first," + next.replace("\"downloadStartBytes\":500", "\"downloadStartBytes\":400"),
            "$first," + next.replace("\"startedUnixNs\":${START + 1_000_000_000L}", "\"startedUnixNs\":$START"),
            List(9) { window() }.joinToString(","),
        )) {
            val result = parseMihomoConnections(connection(invalid), 100L).single()
            assertTrue(result.transferWindows.isEmpty())
            assertEquals("invalid_transfer_windows", result.transferWindowIssue)
        }
    }

    @Test
    fun `terminal window is retained only with explicit closed connection and old engines remain readable`() {
        val result = parseMihomoConnections(connection(window(terminal = true), closed = true), 100L).single()
        assertTrue(result.closed)
        assertTrue(result.transferWindows.single().terminal)
        val legacy = parseMihomoConnections(connection(null), 100L).single()
        assertTrue(legacy.transferWindows.isEmpty())
        assertEquals("", legacy.transferWindowIssue)
    }

    @Test
    fun `idle windows do not increase full telemetry frequency but later byte progress carries fresh windows`() {
        var now = 1_000L
        val differ = MihomoConnectionSnapshotDiffer(nowMs = { now })
        val first = differ.accept(connection(window(downloadEnd = 0), download = 0)).single()
        assertEquals("new", first.state)
        val idle = window(sequence = 2, start = START + 1_000_000_000L, uploadStart = 100, downloadEnd = 0)
        now += 1_000L
        assertTrue(differ.accept(connection(idle, download = 0)).isEmpty())
        val progress = window(sequence = 3, start = START + 2_000_000_000L, uploadStart = 100)
        now += 1_000L
        val next = differ.accept(connection(progress)).single()
        assertEquals("active", next.state)
        assertEquals(3L, next.transferWindows.single().sequence)
        assertEquals(1_000L, next.transferWindows.single().downloadEndBytes)
    }

    private fun connection(windows: String?, closed: Boolean = false, download: Long = 1_000L): String = """
        {"connections":[{"id":"connection-1","metadata":{"host":"download.example","network":"tcp"},
        "start":"2023-11-14T22:13:20.123Z","upload":100,"download":$download,"chains":["actual-node","original-group"]
        ${if (closed) ",\"closedAt\":\"2023-11-14T22:13:22.123Z\"" else ""}
        ${if (windows != null) ",\"transferWindows\":[$windows]" else ""}}]}
    """.trimIndent()

    private fun window(
        sequence: Long = 1L,
        start: Long = START,
        uploadStart: Long = 0L,
        downloadStart: Long = 0L,
        downloadEnd: Long = 1_000L,
        terminal: Boolean = false,
    ): String = """{"sequence":$sequence,"startedUnixNs":$start,"observedUnixNs":${start + 1_000_000_000L},"elapsedNs":1000000000,"uploadStartBytes":$uploadStart,"uploadEndBytes":100,"downloadStartBytes":$downloadStart,"downloadEndBytes":$downloadEnd,"terminal":$terminal}"""

    private companion object { const val START = 1_700_000_000_123_456_789L }
}
