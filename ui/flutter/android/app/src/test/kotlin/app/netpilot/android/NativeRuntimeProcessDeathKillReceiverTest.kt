package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class NativeRuntimeProcessDeathKillReceiverTest {
    @Test
    fun processIdentityParserUsesLinuxStartTimeAndExactFourFieldUid() {
        val statTail = (listOf("S") + (1..18).map(Int::toString) + listOf("54321", "0"))
            .joinToString(" ")
        assertEquals(
            54321L,
            NativeRuntimeProcessIdentityReader.parseStartTicks(
                "123 (app.netpilot process) $statTail",
            ),
        )
        val status = """
            Name: app.netpilot
            State: S (sleeping)
            Uid: 10135 10135 10135 10135
        """.trimIndent()
        assertEquals('S', NativeRuntimeProcessIdentityReader.parseState(status))
        assertEquals(10135, NativeRuntimeProcessIdentityReader.parseUID(status))
    }

    @Test
    fun processIdentityParserRejectsUidTransitionsAndMalformedStat() {
        assertThrows(IllegalArgumentException::class.java) {
            NativeRuntimeProcessIdentityReader.parseUID(
                "Uid: 10135 10136 10135 10135",
            )
        }
        assertThrows(IllegalArgumentException::class.java) {
            NativeRuntimeProcessIdentityReader.parseStartTicks("123 malformed")
        }
    }
}
