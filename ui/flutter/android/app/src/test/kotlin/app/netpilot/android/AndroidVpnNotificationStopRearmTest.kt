package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVpnNotificationStopRearmTest {
    @Test
    fun `same still-current target is published once after both owner observations`() {
        val steps = mutableListOf<String>()
        val result = rearmFailedAndroidVpnNotificationStop(
            expectedTarget = ORIGINAL,
            currentTarget = { steps += "owner"; ORIGINAL },
            notificationTarget = { steps += "notification"; ORIGINAL },
            publishSameTarget = { steps += "publish-original" },
        )
        assertEquals(AndroidVpnNotificationStopRearmResult.Rearmed, result)
        assertEquals(listOf("owner", "notification", "owner", "publish-original"), steps)
    }

    @Test
    fun `replacement session is never adopted to repair an older Stop action`() {
        var notificationReads = 0
        var publications = 0
        val result = rearmFailedAndroidVpnNotificationStop(
            expectedTarget = ORIGINAL,
            currentTarget = { REPLACEMENT },
            notificationTarget = { notificationReads++; REPLACEMENT },
            publishSameTarget = { publications++ },
        )
        assertEquals(AndroidVpnNotificationStopRearmResult.NoLongerCurrent, result)
        assertEquals(0, notificationReads)
        assertEquals(0, publications)
    }

    @Test
    fun `retired or missing Service owner cannot rearm a retained notification`() {
        var publications = 0
        val result = rearmFailedAndroidVpnNotificationStop(
            expectedTarget = ORIGINAL,
            currentTarget = { null },
            notificationTarget = { ORIGINAL },
            publishSameTarget = { publications++ },
        )
        assertEquals(AndroidVpnNotificationStopRearmResult.NoLongerCurrent, result)
        assertEquals(0, publications)
    }

    @Test
    fun `newer notification is not overwritten even while old target was first observed`() {
        var publications = 0
        val result = rearmFailedAndroidVpnNotificationStop(
            expectedTarget = ORIGINAL,
            currentTarget = { ORIGINAL },
            notificationTarget = { REPLACEMENT },
            publishSameTarget = { publications++ },
        )
        assertEquals(AndroidVpnNotificationStopRearmResult.NoLongerCurrent, result)
        assertEquals(0, publications)
    }

    @Test
    fun `owner replacement during notification observation rejects the original action`() {
        var current = ORIGINAL
        var publications = 0
        val result = rearmFailedAndroidVpnNotificationStop(
            expectedTarget = ORIGINAL,
            currentTarget = { current },
            notificationTarget = { current = REPLACEMENT; ORIGINAL },
            publishSameTarget = { publications++ },
        )
        assertEquals(AndroidVpnNotificationStopRearmResult.NoLongerCurrent, result)
        assertEquals(0, publications)
    }

    @Test
    fun `failed re-publication reports exact failure without retry or fallback target`() {
        val failure = IllegalStateException("notify rejected")
        var publications = 0
        var current = ORIGINAL
        val result = rearmFailedAndroidVpnNotificationStop(
            expectedTarget = ORIGINAL,
            currentTarget = { current },
            notificationTarget = { ORIGINAL },
            publishSameTarget = {
                publications++
                current = REPLACEMENT
                throw failure
            },
        )
        assertTrue(result is AndroidVpnNotificationStopRearmResult.Failed)
        assertSame(failure, (result as AndroidVpnNotificationStopRearmResult.Failed).failure)
        assertEquals(1, publications)
        assertEquals(REPLACEMENT, current)
    }

    @Test
    fun `unreadable owner or notification remains a failed read without publication`() {
        for (ownerFails in listOf(true, false)) {
            val failure = IllegalStateException("original observation unavailable")
            var publications = 0
            val result = rearmFailedAndroidVpnNotificationStop(
                expectedTarget = ORIGINAL,
                currentTarget = { if (ownerFails) throw failure else ORIGINAL },
                notificationTarget = { throw failure },
                publishSameTarget = { publications++ },
            )
            assertSame(failure, (result as AndroidVpnNotificationStopRearmResult.Failed).failure)
            assertEquals(0, publications)
        }
    }

    private companion object {
        val ORIGINAL = AndroidVpnNotificationStopTarget("nst1:${"1".repeat(64)}")
        val REPLACEMENT = AndroidVpnNotificationStopTarget("nst1:${"2".repeat(64)}")
    }
}
