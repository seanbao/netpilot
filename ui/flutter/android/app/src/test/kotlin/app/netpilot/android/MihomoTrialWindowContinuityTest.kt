package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class MihomoTrialWindowContinuityTest {
    @Test
    fun `cursor forwards all windows carried by native trial progress frames`() {
        var now = START / 1_000_000L
        val cursor = MihomoConnectionDeltaCursor(nowMs = { now })
        val emissions = buildList {
            for (sequence in 1..28) {
                now = START / 1_000_000L + sequence * 1_000L
                if ((sequence - 1) % 4 != 0) {
                    assertTrue(cursor.accept("").snapshots.isEmpty())
                    continue
                }
                val windows = (maxOf(1, sequence - 7)..sequence).joinToString(",") { index ->
                    val start = START + (index - 1L) * 1_000_000_000L
                    """{"sequence":$index,"startedUnixNs":$start,"observedUnixNs":${start + 1_000_000_000L},"elapsedNs":1000000000,"uploadStartBytes":${if (index == 1) 0 else 100},"uploadEndBytes":100,"downloadStartBytes":${if (index == 1) 0 else 16384},"downloadEndBytes":16384}"""
                }
                val row = """{"connections":[{"id":"stalled","metadata":{"host":"download.example","network":"tcp",
                    "routeAttemptId":"${"a".repeat(32)}:1","routeAttemptOwnerEpoch":"rm1:${"b".repeat(32)}:1",
                    "routeTransferTrialIdentitySha256":"sha256:${"c".repeat(64)}"},"start":"2023-11-14T22:13:20.123Z",
                    "upload":100,"download":16384,"chains":["DIRECT"],"transferWindows":[$windows]}]}"""
                addAll(cursor.accept(mihomoTestFrame(sequence, row)).snapshots)
            }
        }
        val sequences = emissions.flatMap { it.transferWindows }.map { it.sequence }.distinct().sorted()
        assertEquals((1L..25L).toList(), sequences)
        assertEquals(listOf(1L, 5L, 9L, 13L, 17L, 21L, 25L), emissions.map { it.transferWindows.last().sequence })
        assertTrue(emissions.all { it.download == 16_384L && it.upload == 100L && it.routeAttemptBinding != null })
    }

    private companion object { const val START = 1_700_000_000_123_000_000L }
}
