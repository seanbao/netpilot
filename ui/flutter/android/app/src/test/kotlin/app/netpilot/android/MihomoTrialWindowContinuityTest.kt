package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class MihomoTrialWindowContinuityTest {
    @Test
    fun `stalled trial keeps contiguous native windows without forwarding every poll`() {
        val emissions = sample(trial = true)
        val sequences = emissions.flatMap { it.transferWindows }.map { it.sequence }.distinct().sorted()
        assertEquals("An eight-window native ring must not lose trial progress before the ten-second heartbeat",
            (1L..sequences.last()).toList(), sequences)
        assertTrue("The ten-second progress budget needs an observation while still active",
            emissions.any { it.transferWindows.last().sequence in 11L..14L })
        assertTrue("Do not turn passive sampling into per-second Core refreshes", emissions.size in 4..8)
        assertTrue(emissions.all { it.download == 16_384L && it.upload == 100L })
    }

    @Test
    fun `ordinary idle connections retain the existing ten-second heartbeat`() {
        assertEquals(listOf(1L, 11L, 21L), sample(trial = false).map { it.transferWindows.last().sequence })
    }

    @Test
    fun `invalid trial hint cannot opt into extra progress delivery`() {
        assertEquals(listOf(1L, 11L, 21L), sample(trial = true, identity = "invalid")
            .map { it.transferWindows.last().sequence })
    }

    @Test
    fun `trial hint without a native attempt binding retains ordinary cadence`() {
        assertEquals(listOf(1L, 11L, 21L), sample(trial = true, bound = false)
            .map { it.transferWindows.last().sequence })
    }

    @Test
    fun `trial progress hint cannot keep extra delivery alive indefinitely`() {
        val later = sample(trial = true, count = 90L)
            .map { it.transferWindows.last().sequence }.filter { it >= 60L }
        assertEquals(listOf(67L, 77L, 87L), later)
    }

    private fun sample(trial: Boolean, identity: String = "sha256:" + "a".repeat(64),
                       bound: Boolean = true, count: Long = 28L): List<RuntimeConnectionSnapshot> {
        var now = START / 1_000_000L
        val differ = MihomoConnectionSnapshotDiffer(nowMs = { now })
        return buildList {
            for (sequence in 1L..count) {
                now = START / 1_000_000L + sequence * 1_000L
                val windows = (maxOf(1L, sequence - 7L)..sequence).joinToString(",") { index ->
                    val start = START + (index - 1L) * 1_000_000_000L
                    """{"sequence":$index,"startedUnixNs":$start,"observedUnixNs":${start + 1_000_000_000L},"elapsedNs":1000000000,"uploadStartBytes":${if (index == 1L) 0 else 100},"uploadEndBytes":100,"downloadStartBytes":${if (index == 1L) 0 else 16384},"downloadEndBytes":16384}"""
                }
                val hint = if (trial) ",\"routeTransferTrialIdentitySha256\":\"$identity\"" else ""
                val binding = if (bound) ",\"routeAttemptId\":\"${"a".repeat(32)}:1\",\"routeAttemptOwnerEpoch\":\"rm1:${"b".repeat(32)}:1\"" else ""
                addAll(differ.accept("""{"connections":[{"id":"stalled","metadata":{"host":"download.example","network":"tcp"$binding$hint},"start":"2023-11-14T22:13:20.123Z","upload":100,"download":16384,"chains":["DIRECT"],"transferWindows":[$windows]}]}"""))
            }
        }
    }

    private companion object { const val START = 1_700_000_000_123_000_000L }
}
