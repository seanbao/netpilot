package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidLanProxyControllerTest {
    @Test fun `initial WLAN seed enables sharing before the first network callback`() {
        val address = AndroidLanAddress("wlan0", "192.168.1.20", 24, 7)
        val link = Triple(address.interfaceName, address.ip, address.prefixLength)
        var registrations = 0
        var seeds = 0
        var releases = 0
        val fake = Fixture { changed ->
            AndroidLanProxySharing.ObservedLinks(changed,
                registerLinks = { registrations++; AutoCloseable { releases++ } },
                currentLinks = { seeds++; mapOf(101L to setOf(link)) },
                registerTethering = null,
                resolve = { networks, _ ->
                    listOf(address.copy(networkHandle = networks.entries.singleOrNull { link in it.value }?.key))
                })
        }
        fake.running()
        assertEquals(0, registrations)
        assertEquals(0, seeds)
        assertEquals(AndroidLanProxyEndpoint(address.ip, 42200), fake.controller.setEnabled(true).endpoint)
        assertEquals(1, registrations)
        assertEquals(1, seeds)
        fake.controller.setEnabled(false)
        assertEquals(1, releases)
    }

    @Test fun `selects only Wi-Fi hotspot and Ethernet private IPv4 addresses`() {
        val wifi = AndroidLanAddress("wlan0", "192.168.1.20", 24, 7, 101)
        val hotspot = AndroidLanAddress("ap0", "192.168.43.1", 24, 7)
        val ethernet = AndroidLanAddress("eth0", "169.254.8.19", 24, 7, 102)
        for (address in listOf(wifi, hotspot, ethernet, AndroidLanAddress("ap_br0", "10.0.0.1", 24, 7))) {
            assertEquals(address, AndroidLanAddressResolver.select(listOf(address)))
        }
        assertEquals(hotspot, AndroidLanAddressResolver.select(listOf(ethernet, hotspot, wifi)))
        assertNull(AndroidLanAddressResolver.select(listOf(wifi, hotspot.copy(ip = wifi.ip))))
        assertNull(AndroidLanAddressResolver.select(listOf(wifi, wifi.copy(interfaceName = "rmnet0"))))
        assertNull(AndroidLanAddressResolver.select(listOf(wifi.copy(networkHandle = null))))
        val tetheredWlan = wifi.copy(interfaceName = "wlan1", networkHandle = null, tethered = true)
        assertEquals(tetheredWlan, AndroidLanAddressResolver.select(listOf(tetheredWlan, wifi.copy(ip = "10.0.0.2"))))
        assertNull(AndroidLanAddressResolver.select(listOf(wifi.copy(pointToPoint = true))))
        assertNull(AndroidLanAddressResolver.select(listOf(
            AndroidLanAddress("tun0", "192.168.1.20", 24, 7),
            AndroidLanAddress("lo", "127.0.0.1", 24, 7),
            AndroidLanAddress("rmnet0", "10.0.0.1", 24, 7),
            AndroidLanAddress("ccmni0", "172.16.1.2", 24, 7),
            AndroidLanAddress("wlan0", "8.8.8.8", 24, 7),
            AndroidLanAddress("wlan0", "100.64.0.1", 24, 7),
            AndroidLanAddress("wlan0", "172.32.0.1", 24, 7),
            AndroidLanAddress("wlan0", "192.168.1.256", 24, 7),
            AndroidLanAddress("wlan0", "0.0.0.0", 24, 7),
            AndroidLanAddress("wlan0", "::ffff:192.168.1.20", 24, 7),
        )))
    }

    @Test fun `running starts closed and opt-in and opt-out take effect synchronously`() {
        val fake = Fixture()
        fake.running()
        assertFalse(fake.controller.status().enabled)
        assertTrue(fake.events.isEmpty())
        assertNull(fake.tick)
        assertEquals(0, fake.registrations)
        val active = fake.controller.setEnabled(true)
        assertEquals(1, fake.registrations)
        assertEquals(0, fake.releases)
        assertEquals(AndroidLanProxyEndpoint("192.168.1.20", 42200), active.endpoint)
        assertEquals(listOf("start:1:192.168.1.20"), fake.events)
        assertEquals(true, active.toWire()["active"])
        assertEquals("wlan0", active.toWire()["interface"])
        val off = fake.controller.setEnabled(false)
        assertFalse(off.enabled)
        assertNull(off.endpoint)
        assertNull(fake.tick)
        assertEquals("stop:1", fake.events.last())
        assertEquals(1, fake.releases)
        fake.controller.status()
        assertEquals(1, fake.registrations)
    }

    @Test fun `VPN disconnect stops immediately and fences late and replacement callbacks`() {
        val fake = Fixture()
        fake.running()
        fake.controller.setEnabled(true)
        fake.controller.onVpnStopped(fake.owner, 1)
        assertEquals(1, fake.releases)
        assertEquals("stop:1", fake.events.last())
        assertFalse(fake.controller.status().enabled)
        assertNull(fake.tick)

        assertEquals("vpn_disconnected", fake.controller.setEnabled(true).reason)
        fake.controller.onVpnRunning(fake.owner, 1) // The native shutdown may still be in flight.
        assertNull(fake.controller.status().endpoint)
        val successor = Any()
        fake.running(successor, 2)
        fake.controller.onVpnStopped(fake.owner)
        assertFalse(fake.controller.status().enabled)
        assertEquals("stop:1", fake.events.last())
        assertTrue(fake.controller.setEnabled(true).enabled)
    }

    @Test fun `consent cannot be deferred across a disconnected VPN or missing LAN`() {
        val fake = Fixture()
        fake.address = null
        assertFalse(fake.controller.setEnabled(true).enabled)
        fake.running()
        assertEquals("no_lan_ipv4", fake.controller.setEnabled(true).reason)
        assertEquals(1, fake.releases)
        fake.address = AndroidLanAddress("ap0", "192.168.43.1", 24, 8)
        assertFalse(fake.controller.status().enabled)
        assertTrue(fake.events.isEmpty())
    }

    @Test fun `address prefix interface index and Android network handle each fence consent`() {
        val home = AndroidLanAddress("wlan0", "192.168.1.20", 24, 7, 101)
        for (changed in listOf(null, home.copy(ip = "192.168.1.21"), home.copy(interfaceName = "ap0"),
            home.copy(prefixLength = 25), home.copy(interfaceIndex = 8), home.copy(networkHandle = 303))) {
            val fake = Fixture()
            fake.address = home
            fake.running()
            assertTrue(fake.controller.setEnabled(true).enabled)
            val stale = checkNotNull(fake.tick)
            fake.address = changed
            stale()
            assertEquals(1, fake.releases)
            fake.address = home.copy(networkHandle = 404)
            stale()
            assertFalse(fake.controller.status().enabled)
            assertNull(fake.controller.status().endpoint)
            assertNull(fake.tick)
            assertEquals(listOf("start:1:192.168.1.20", "stop:1"), fake.events)
        }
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
        assertEquals(fake.registrations, fake.releases)
        assertEquals("stop:2", fake.events.last())
        assertNull(fake.controller.status().endpoint)
        assertFalse(fake.controller.status().enabled)
        assertNull(fake.tick)
    }

    @Test fun `failed bind leaves consent off and the listener closed`() {
        val fake = Fixture()
        fake.running()
        fake.failBind = true
        val status = fake.controller.setEnabled(true)
        assertEquals("bind_failed", status.reason)
        assertEquals(1, fake.releases)
        assertFalse(status.enabled)
        assertNull(status.endpoint)
        assertNull(fake.tick)
        assertEquals("stop:1", fake.events.last())
    }

    @Test fun `address loss retires the endpoint only through the current watcher`() {
        val fake = Fixture()
        fake.running()
        fake.controller.setEnabled(true)
        val retiredWatcher = checkNotNull(fake.tick)
        val retiredCallback = checkNotNull(fake.callback)
        fake.controller.setEnabled(false)
        fake.controller.setEnabled(true)
        retiredCallback(AndroidLanAddressLoss(lostNetwork = 101))
        assertTrue(fake.controller.status().enabled)

        fake.address = null
        val size = fake.events.size
        retiredWatcher()
        assertEquals(size, fake.events.size)
        checkNotNull(fake.tick).invoke()
        assertEquals("stop:1", fake.events.last())
        assertEquals("link_changed", fake.controller.status().reason)
        assertNull(fake.controller.status().endpoint)
    }

    @Test fun `a reused address cannot keep clients from a lost link`() {
        val fake = Fixture()
        fake.running()
        fake.controller.setEnabled(true)
        val watcher = checkNotNull(fake.addressWatcher)
        watcher(AndroidLanAddressLoss(lostNetwork = 999))
        assertTrue(fake.controller.status().enabled)
        watcher(AndroidLanAddressLoss(lostNetwork = 101))
        assertEquals("stop:1", fake.events.last())
        assertNull(fake.controller.status().endpoint)

        watcher(AndroidLanAddressLoss())
        assertNull(fake.tick)
        assertFalse(fake.controller.status().enabled)
        assertEquals("stop:1", fake.events.last())
    }

    @Test fun `a transient callback invalidates consent even when the address has returned by readback`() {
        val fake = Fixture()
        fake.running()
        fake.controller.setEnabled(true)
        checkNotNull(fake.addressWatcher)(AndroidLanAddressLoss(changedNetwork = 101))
        assertFalse(fake.controller.status().enabled)
        assertEquals("link_changed", fake.controller.status().reason)
        assertNull(fake.nativeEndpoint)
    }

    @Test fun `a newly available hotspot does not displace current Wi-Fi consent`() {
        val fake = Fixture()
        fake.running()
        assertEquals("wlan0", fake.controller.setEnabled(true).interfaceName)
        fake.otherAddress = AndroidLanAddress("ap0", "192.168.43.1", 24, 8)
        checkNotNull(fake.tick)()
        assertEquals("wlan0", fake.controller.status().interfaceName)
        fake.address = null
        checkNotNull(fake.tick)()
        assertFalse(fake.controller.status().enabled)
        assertEquals("ap0", fake.controller.setEnabled(true).interfaceName)
    }

    @Test fun `status checks the actual listener and closes endpoints without current consent`() {
        val fake = Fixture()
        fake.running()
        fake.nativeEndpoint = AndroidLanProxyEndpoint("192.168.1.20", 12345)
        assertFalse(fake.controller.status().enabled)
        assertNull(fake.nativeEndpoint)
        assertTrue(fake.controller.setEnabled(true).enabled)
        fake.nativeEndpoint = null
        assertFalse(fake.controller.status().enabled)
        assertNull(fake.tick)
    }

    private class Fixture(observe: (((AndroidLanAddressLoss) -> Unit) -> AndroidLanAddressObservation)? = null) {
        val owner = Any()
        var nativeSession = 0L
        var nativeEndpoint: AndroidLanProxyEndpoint? = null
        var address: AndroidLanAddress? = AndroidLanAddress("wlan0", "192.168.1.20", 24, 7, 101)
        var otherAddress: AndroidLanAddress? = null
        var addressWatcher: ((AndroidLanAddressLoss) -> Unit)? = null
        var callback: ((AndroidLanAddressLoss) -> Unit)? = null
        var registrations = 0
        var releases = 0
        val tick: (() -> Unit)?
            get() = addressWatcher?.let { watcher -> { watcher(AndroidLanAddressLoss()) } }
        var failBind = false
        val events = mutableListOf<String>()

        val controller = AndroidLanProxyController(
            currentNativeSession = { nativeSession },
            nativeEndpoint = { nativeEndpoint },
            startProxy = { session, ip ->
                events += "start:$session:$ip"
                check(!failBind)
                AndroidLanProxyEndpoint(ip, 42200).also { nativeEndpoint = it }
            },
            stopProxy = { session ->
                events += "stop:$session"
                nativeEndpoint = null
            },
            observeAddresses = observe ?: { changed ->
                registrations++
                callback = changed
                object : AndroidLanAddressObservation {
                    override fun addresses() = listOfNotNull(address, otherAddress)
                    override fun watchFallback(address: AndroidLanAddress, poll: () -> Unit): AutoCloseable {
                        addressWatcher = { loss -> if (loss == AndroidLanAddressLoss()) poll() else changed(loss) }
                        return AutoCloseable { addressWatcher = null }
                    }
                    override fun close() {
                        releases++
                        callback = null
                    }
                }
            },
        )

        fun running(service: Any = owner, sessionID: Long = 1) {
            nativeSession = sessionID
            controller.onVpnRunning(service, sessionID)
        }
    }
}
