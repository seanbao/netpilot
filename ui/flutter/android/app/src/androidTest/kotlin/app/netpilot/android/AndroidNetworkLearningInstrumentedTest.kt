package app.netpilot.android

import android.net.ConnectivityManager
import android.net.Network
import android.os.Build
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.concurrent.ArrayBlockingQueue
import java.util.concurrent.TimeUnit
import org.junit.runner.RunWith

/** Register the production physical-link callback twice. No VPN, profile, or application traffic. */
@RunWith(AndroidJUnit4::class)
class AndroidNetworkLearningInstrumentedTest {
    @Test
    fun currentPhysicalLinkProducesOnlyShadowDiagnostics() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        AndroidNetpilotApplicationStorageRuntime.ensureReady(context.noBackupFilesDir)
        val manager = checkNotNull(context.getSystemService(ConnectivityManager::class.java))
        val sdk = Build.VERSION.SDK_INT
        fun publication(owner: Long): AndroidPhysicalNetworkReady<Network> {
            val ready = ArrayBlockingQueue<AndroidPhysicalNetworkReady<Network>>(1)
            val registration = AndroidPhysicalNetworkRegistration(
                manager, owner,
                AndroidPhysicalNetworkListener { update ->
                    if (update is AndroidPhysicalNetworkReady) ready.offer(update)
                },
                readBootIdentity = { readAndroidUnderlayBootIdentity(context.contentResolver) },
            )
            return registration.use {
                it.register()
                checkNotNull(ready.poll(10, TimeUnit.SECONDS)) {
                    "Expected a validated physical link from the Android network callback"
                }
            }
        }
        val ready = publication(1)
        val digest = checkNotNull(ready.learningLink).environment(ready.transport)
        assertTrue("missing shadow environment", Regex("sha256:[0-9a-f]{64}").matches(digest))
        if (sdk < 33) assertTrue(ready.stableUnderlaySHA256.isEmpty())
        assertTrue(ready.stableUnderlaySHA256 != digest)
        val observer = AndroidNetworkLearning.process
        val before = observer.snapshot()
        observer.observe(ready)
        val after = observer.snapshot()
        assertEquals(before.getValue("learningHostReady") + 1, after.getValue("learningHostReady"))
        assertEquals(before.getValue("learningHostEnvironmentCold") + 1, after.getValue("learningHostEnvironmentCold"))
        assertEquals(before.getValue("learningHostBridgeFailures"), after.getValue("learningHostBridgeFailures"))
        if (sdk < 33) {
            assertEquals(before.getValue("learningHostProofUnsupported") + 1, after.getValue("learningHostProofUnsupported"))
        }
        assertTrue(after.keys.all { Regex("learningHost[A-Za-z]+").matches(it) })
        assertTrue(after.values.all { it >= 0L })
        val delta = after.mapValues { (key, value) -> value - before.getValue(key) }
        val active = when (ready.transport) {
            AndroidRoutingNetworkTransport.WIFI -> "Wifi"
            AndroidRoutingNetworkTransport.CELLULAR -> "Cellular"
            AndroidRoutingNetworkTransport.ETHERNET -> "Other"
            AndroidRoutingNetworkTransport.OTHER -> error("Unexpected physical network transport")
        }
        for (group in listOf("Wifi", "Cellular", "Other")) {
            val expected = if (group == active) 1L else 0L
            assertEquals(expected, delta.getValue("learningHost${group}Ready"))
            assertEquals(expected, delta.getValue("learningHost${group}EnvironmentCold"))
            for (outcome in listOf("Unavailable", "Match", "Weak")) {
                assertEquals(0L, delta.getValue("learningHost${group}Environment$outcome"))
            }
        }
        // Re-registration is a new owner, not a forced Wi-Fi/cellular handoff.
        val next = publication(2)
        observer.observe(next)
        val repeated = observer.snapshot()
        observer.observe(ready)
        assertEquals("late old-owner callback changed the counters", repeated, observer.snapshot())
        assertEquals(after.getValue("learningHostReady") + 1, repeated.getValue("learningHostReady"))
        assertEquals(after.getValue("learningHostBridgeFailures"), repeated.getValue("learningHostBridgeFailures"))
        val same = checkNotNull(next.learningLink).environment(next.transport) == digest
        val outcome = when {
            !same -> "Cold"
            ready.stableUnderlaySHA256.isNotEmpty() && ready.stableUnderlaySHA256 == next.stableUnderlaySHA256 -> "Match"
            else -> "Weak"
        }
        val key = "learningHostEnvironment$outcome"
        assertEquals(after.getValue(key) + 1, repeated.getValue(key))
        if (sdk < 33) assertTrue(next.stableUnderlaySHA256.isEmpty())
        val second = repeated.mapValues { (key, value) -> value - after.getValue(key) }
        InstrumentationRegistry.getInstrumentation().sendStatus(2, android.os.Bundle().apply {
            putString("netpilot_network_learning", org.json.JSONObject(delta).toString())
            putString("netpilot_network_reobservation", org.json.JSONObject(second).toString())
        })
    }
}
