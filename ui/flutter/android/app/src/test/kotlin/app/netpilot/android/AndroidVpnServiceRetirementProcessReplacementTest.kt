package app.netpilot.android

import java.util.ArrayDeque
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVpnServiceRetirementProcessReplacementTest {
    @Test
    fun `confirmed successor baton strictly precedes process replacement`() {
        val events = mutableListOf<String>()
        val scheduled = ArrayDeque<() -> Unit>()
        val owner = AndroidVpnServiceRetirementProcessReplacementOwner(
            armSuccessorBaton = { events += "arm" },
            schedule = { delayMs, action ->
                events += "schedule:$delayMs"
                scheduled += action
                true
            },
            replaceCurrentProcess = { events += "replace" },
            replacementDelayMs = 17L,
        )

        assertTrue(owner.request("VPN permission revoked"))
        assertEquals(listOf("arm", "schedule:17"), events)

        scheduled.removeFirst().invoke()

        assertEquals(listOf("arm", "schedule:17", "replace"), events)
        assertFalse(owner.request("duplicate terminal"))
    }

    @Test
    fun `baton arm failure retries before replacing`() {
        val events = mutableListOf<String>()
        val scheduled = ArrayDeque<Pair<Long, () -> Unit>>()
        var arms = 0
        val owner = AndroidVpnServiceRetirementProcessReplacementOwner(
            armSuccessorBaton = {
                arms += 1
                events += "arm:$arms"
                if (arms == 1) error("injected JobScheduler rejection")
            },
            schedule = { delayMs, action ->
                scheduled += delayMs to action
                true
            },
            replaceCurrentProcess = { events += "replace" },
            reportFailure = { message, _ -> events += "report:$message" },
            armRetryDelayMs = 11L,
            replacementDelayMs = 13L,
        )

        assertTrue(owner.request("cleanup outcome unknown"))
        assertEquals(11L, scheduled.first().first)
        assertFalse("replace" in events)

        scheduled.removeFirst().second.invoke()
        assertEquals(13L, scheduled.first().first)
        assertFalse("replace" in events)

        scheduled.removeFirst().second.invoke()
        assertEquals("replace", events.last())
        assertEquals(2, arms)
    }

    @Test
    fun `process is retained when no successor baton can be proven`() {
        val scheduled = ArrayDeque<() -> Unit>()
        var replacements = 0
        val owner = AndroidVpnServiceRetirementProcessReplacementOwner(
            armSuccessorBaton = { error("injected persistent rejection") },
            schedule = { _, action ->
                scheduled += action
                true
            },
            replaceCurrentProcess = { replacements += 1 },
            maxArmAttempts = 2,
        )

        assertTrue(owner.request("cleanup failed"))
        scheduled.removeFirst().invoke()

        assertEquals(0, replacements)
        assertTrue(scheduled.isEmpty())
    }

    @Test
    fun `handler rejection replaces synchronously only after baton confirmation`() {
        val events = mutableListOf<String>()
        val owner = AndroidVpnServiceRetirementProcessReplacementOwner(
            armSuccessorBaton = { events += "arm" },
            schedule = { _, _ ->
                events += "rejected"
                false
            },
            replaceCurrentProcess = { events += "replace" },
        )

        assertTrue(owner.request("handler rejected"))

        assertEquals(listOf("arm", "rejected", "replace"), events)
    }
}
