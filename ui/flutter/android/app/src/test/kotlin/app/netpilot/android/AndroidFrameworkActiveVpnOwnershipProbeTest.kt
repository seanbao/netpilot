package app.netpilot.android

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidFrameworkActiveVpnOwnershipProbeTest {
    @Test
    fun `only an active VPN network owned by this application authorizes detached restore`() {
        val observations = listOf(
            AndroidActiveVpnOwnershipObservation(isVpn = false, ownerUid = APPLICATION_UID),
            AndroidActiveVpnOwnershipObservation(isVpn = true, ownerUid = OTHER_UID),
        )

        assertFalse(
            AndroidActiveVpnOwnershipPolicy.ownedBy(APPLICATION_UID, observations),
        )
        assertTrue(
            AndroidActiveVpnOwnershipPolicy.ownedBy(
                APPLICATION_UID,
                observations + AndroidActiveVpnOwnershipObservation(
                    isVpn = true,
                    ownerUid = APPLICATION_UID,
                ),
            ),
        )
    }

    private companion object {
        const val APPLICATION_UID = 10_559
        const val OTHER_UID = 10_588
    }
}
