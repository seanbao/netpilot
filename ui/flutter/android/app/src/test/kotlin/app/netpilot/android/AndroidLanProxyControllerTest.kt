package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidLanProxyControllerTest {
    @Test fun `selects only Wi-Fi hotspot and Ethernet private IPv4 addresses`() {
        val wifi = AndroidLanAddress("wlan0", "192.168.1.20")
        val hotspot = AndroidLanAddress("ap0", "192.168.43.1")
        val ethernet = AndroidLanAddress("eth0", "169.254.8.19")
        for (address in listOf(wifi, hotspot, ethernet, AndroidLanAddress("ap_br0", "10.0.0.1"))) {
            assertEquals(address, AndroidLanAddressResolver.select(listOf(address)))
        }
        assertEquals(wifi, AndroidLanAddressResolver.select(listOf(ethernet, hotspot, wifi)))
        assertNull(AndroidLanAddressResolver.select(listOf(
            AndroidLanAddress("tun0", "192.168.1.20"),
            AndroidLanAddress("lo", "127.0.0.1"),
            AndroidLanAddress("rmnet0", "10.0.0.1"),
            AndroidLanAddress("ccmni0", "172.16.1.2"),
            AndroidLanAddress("wlan0", "8.8.8.8"),
            AndroidLanAddress("wlan0", "100.64.0.1"),
            AndroidLanAddress("wlan0", "172.32.0.1"),
            AndroidLanAddress("wlan0", "192.168.1.256"),
            AndroidLanAddress("wlan0", "0.0.0.0"),
            AndroidLanAddress("wlan0", "::ffff:192.168.1.20"),
        )))
    }

    @Test fun `running starts closed and opt-in and opt-out take effect synchronously`() {
        val fake = Fixture()
        fake.running()
        assertFalse(fake.controller.status().enabled)
        assertTrue(fake.events.isEmpty())
        assertNull(fake.tick)
        val active = fake.controller.setEnabled(true)
        assertEquals(AndroidLanProxyEndpoint("192.168.1.20", 42200), active.endpoint)
        assertEquals(listOf("start:1:192.168.1.20"), fake.events)
        assertEquals(true, active.toWire()["active"])
        val off = fake.controller.setEnabled(false)
        assertFalse(off.enabled)
        assertNull(off.endpoint)
        assertNull(fake.tick)
        assertEquals("stop:1", fake.events.last())
    }

    @Test fun `VPN disconnect stops immediately and fences late and replacement callbacks`() {
        val fake = Fixture()
        fake.running()
        fake.controller.setEnabled(true)
        fake.controller.onVpnStopped(fake.owner, 1)
        assertEquals("stop:1", fake.events.last())
        assertFalse(fake.controller.status().enabled)
        assertNull(fake.tick)

        assertEquals("vpn_disconnected", fake.controller.setEnabled(true).reason)
        fake.controller.onVpnRunning(fake.owner, 1) // The native shutdown may still be in flight.
        assertNull(fake.controller.status().endpoint)
        val successor = Any()
        fake.running(successor, 2)
        fake.controller.onVpnStopped(fake.owner)
        assertEquals("start:2:192.168.1.20", fake.events.last())
        assertTrue(fake.controller.status().enabled)
    }

    @Test fun `disconnected and missing LAN show honest state and changes close before rebind`() {
        val fake = Fixture()
        fake.address = null
        assertEquals("vpn_disconnected", fake.controller.setEnabled(true).reason)
        fake.running()
        val unavailable = fake.controller.status()
        assertEquals("no_lan_ipv4", unavailable.reason)
        assertNull(unavailable.endpoint)
        assertNull(unavailable.toWire()["ip"])
        assertTrue(fake.events.isEmpty())

        fake.address = AndroidLanAddress("ap0", "192.168.43.1")
        fake.tick?.invoke()
        assertEquals("192.168.43.1", fake.controller.status().endpoint?.ip)
        fake.address = AndroidLanAddress("eth0", "10.0.0.7")
        fake.tick?.invoke()
        assertEquals(listOf("stop:1", "start:1:10.0.0.7"), fake.events.takeLast(2))
        fake.address = null
        fake.tick?.invoke()
        assertEquals("stop:1", fake.events.last())
        assertEquals("no_lan_ipv4", fake.controller.status().reason)
    }

    @Test fun `native teardown and app-wide revoke clear sharing and any pending opt-in`() {
        val fake = Fixture()
        fake.running()
        fake.controller.setEnabled(true)
        fake.nativeSession = 0
        assertFalse(fake.controller.status().enabled)
        assertNull(fake.tick)

        fake.controller.setEnabled(true)
        fake.running(sessionID = 2)
        fake.controller.onVpnRevoked()
        assertEquals("stop:2", fake.events.last())
        assertNull(fake.controller.status().endpoint)
        assertFalse(fake.controller.status().enabled)
        assertNull(fake.tick)
    }

    @Test fun `failed rebind withdraws the old endpoint`() {
        val fake = Fixture()
        fake.running()
        fake.controller.setEnabled(true)
        fake.address = AndroidLanAddress("ap0", "192.168.43.1")
        fake.failBind = true
        fake.tick?.invoke()
        assertEquals("bind_failed", fake.controller.status().reason)
        assertNull(fake.controller.status().endpoint)
        assertEquals(listOf("stop:1", "start:1:192.168.43.1", "stop:1"), fake.events.takeLast(3))
    }

    @Test fun `address loss retires the endpoint only through the current watcher`() {
        val fake = Fixture()
        fake.running()
        fake.controller.setEnabled(true)
        val retiredWatcher = checkNotNull(fake.tick)
        fake.controller.setEnabled(false)
        fake.controller.setEnabled(true)

        fake.address = null
        val size = fake.events.size
        retiredWatcher()
        assertEquals(size, fake.events.size)
        checkNotNull(fake.tick).invoke()
        assertEquals("stop:1", fake.events.last())
        assertEquals("no_lan_ipv4", fake.controller.status().reason)
        assertNull(fake.controller.status().endpoint)
    }

    @Test fun `a reused address cannot keep clients from a lost link`() {
        val fake = Fixture()
        fake.running()
        fake.controller.setEnabled(true)
        val address = checkNotNull(fake.address)
        checkNotNull(fake.addressWatcher).invoke(AndroidLanAddressLoss(addresses = setOf(address)))
        assertEquals("stop:1", fake.events.last())
        assertNull(fake.controller.status().endpoint)

        checkNotNull(fake.tick).invoke()
        assertEquals("start:1:${address.ip}", fake.events.last())
        assertEquals(address.ip, fake.controller.status().endpoint?.ip)
    }

    private class Fixture {
        val owner = Any()
        var nativeSession = 0L
        var address: AndroidLanAddress? = AndroidLanAddress("wlan0", "192.168.1.20")
        var addressWatcher: ((AndroidLanAddressLoss) -> Unit)? = null
        val tick: (() -> Unit)?
            get() = addressWatcher?.let { watcher -> { watcher(AndroidLanAddressLoss()) } }
        var failBind = false
        val events = mutableListOf<String>()

        val controller = AndroidLanProxyController(
            resolveAddress = { address },
            currentNativeSession = { nativeSession },
            startProxy = { session, ip ->
                events += "start:$session:$ip"
                check(!failBind)
                AndroidLanProxyEndpoint(ip, 42200)
            },
            stopProxy = { session -> events += "stop:$session" },
            watchAddresses = { action ->
                addressWatcher = action
                AutoCloseable { addressWatcher = null }
            },
        )

        fun running(service: Any = owner, sessionID: Long = 1) {
            nativeSession = sessionID
            controller.onVpnRunning(service, sessionID)
        }
    }
}
