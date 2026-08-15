package app.netpilot.android

import android.os.Build
import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Test

class AndroidTunBuilderConfiguratorTest {
    @Test
    fun alwaysSetsSessionAndMtu() {
        val target = RecordingTunBuilderBaseTarget()

        AndroidTunBuilderConfigurator.configure(
            target = target,
            mtu = 9000,
            sdkInt = Build.VERSION_CODES.N,
            androidM = Build.VERSION_CODES.M,
            androidQ = Build.VERSION_CODES.Q,
            underlyingNetwork = null,
        )

        assertEquals(
            listOf(
                "session:${AndroidTunBuilderConfigurator.SESSION_NAME}",
                "mtu:9000",
            ),
            target.calls,
        )
    }

    @Test
    fun minimumSupportedAndroidConfiguresUnderlyingNetworkButSkipsQMeteredPolicy() {
        val target = RecordingTunBuilderBaseTarget()

        AndroidTunBuilderConfigurator.configure(
            target = target,
            mtu = 1500,
            sdkInt = Build.VERSION_CODES.N,
            androidM = Build.VERSION_CODES.M,
            androidQ = Build.VERSION_CODES.Q,
            underlyingNetwork = "wifi",
        )

        assertEquals(
            listOf(
                "session:${AndroidTunBuilderConfigurator.SESSION_NAME}",
                "mtu:1500",
                "underlying:wifi",
            ),
            target.calls,
        )
    }

    @Test
    fun qAndAboveMarksVpnUnmetered() {
        val target = RecordingTunBuilderBaseTarget()

        AndroidTunBuilderConfigurator.configure(
            target = target,
            mtu = 1500,
            sdkInt = Build.VERSION_CODES.Q,
            androidM = Build.VERSION_CODES.M,
            androidQ = Build.VERSION_CODES.Q,
            underlyingNetwork = null,
        )

        assertEquals(
            listOf(
                "session:${AndroidTunBuilderConfigurator.SESSION_NAME}",
                "mtu:1500",
                "metered:false",
            ),
            target.calls,
        )
    }

    @Test
    fun mAndAboveSetsUnderlyingNetworkAfterMeteredBranch() {
        val target = RecordingTunBuilderBaseTarget()

        AndroidTunBuilderConfigurator.configure(
            target = target,
            mtu = 1500,
            sdkInt = Build.VERSION_CODES.Q,
            androidM = Build.VERSION_CODES.M,
            androidQ = Build.VERSION_CODES.Q,
            underlyingNetwork = "wifi",
        )

        assertEquals(
            listOf(
                "session:${AndroidTunBuilderConfigurator.SESSION_NAME}",
                "mtu:1500",
                "metered:false",
                "underlying:wifi",
            ),
            target.calls,
        )
    }

    @Test
    fun preMSkipsUnderlyingNetworkEvenWhenProvided() {
        val target = RecordingTunBuilderBaseTarget()

        AndroidTunBuilderConfigurator.configure(
            target = target,
            mtu = 1500,
            sdkInt = Build.VERSION_CODES.LOLLIPOP,
            androidM = Build.VERSION_CODES.M,
            androidQ = Build.VERSION_CODES.Q,
            underlyingNetwork = "wifi",
        )

        assertEquals(
            listOf(
                "session:${AndroidTunBuilderConfigurator.SESSION_NAME}",
                "mtu:1500",
            ),
            target.calls,
        )
    }

    @Test
    fun noUnderlyingNetworkSkipsUnderlyingCall() {
        val target = RecordingTunBuilderBaseTarget()

        AndroidTunBuilderConfigurator.configure(
            target = target,
            mtu = 1500,
            sdkInt = Build.VERSION_CODES.M,
            androidM = Build.VERSION_CODES.M,
            androidQ = Build.VERSION_CODES.Q,
            underlyingNetwork = null,
        )

        assertEquals(
            listOf(
                "session:${AndroidTunBuilderConfigurator.SESSION_NAME}",
                "mtu:1500",
            ),
            target.calls,
        )
    }

    @Test
    fun underlyingNetworkFailureIsLoggedAndFailsTunConfiguration() {
        val failure = IllegalStateException("bad network")
        val target = RecordingTunBuilderBaseTarget(underlyingFailure = failure)
        val warnings = mutableListOf<Pair<String, Throwable>>()

        val observed = runCatching {
            AndroidTunBuilderConfigurator.configure(
                target = target,
                mtu = 1500,
                sdkInt = Build.VERSION_CODES.M,
                androidM = Build.VERSION_CODES.M,
                androidQ = Build.VERSION_CODES.Q,
                underlyingNetwork = "wifi",
                logWarning = { message, error -> warnings += message to error },
            )
        }.exceptionOrNull()

        assertEquals(
            listOf(
                "session:${AndroidTunBuilderConfigurator.SESSION_NAME}",
                "mtu:1500",
                "underlying:wifi",
            ),
            target.calls,
        )
        assertEquals(listOf(AndroidTunBuilderConfigurator.UNDERLYING_NETWORK_WARNING), warnings.map { it.first })
        assertSame(failure, warnings.single().second)
        assertSame(failure, observed)
    }

    @Test(expected = IllegalStateException::class)
    fun meteredFailurePropagates() {
        AndroidTunBuilderConfigurator.configure(
            target = RecordingTunBuilderBaseTarget(meteredFailure = IllegalStateException("metered failed")),
            mtu = 1500,
            sdkInt = Build.VERSION_CODES.Q,
            androidM = Build.VERSION_CODES.M,
            androidQ = Build.VERSION_CODES.Q,
            underlyingNetwork = null,
        )
    }
}

private class RecordingTunBuilderBaseTarget(
    private val meteredFailure: Throwable? = null,
    private val underlyingFailure: Throwable? = null,
) : AndroidTunBuilderBaseTarget<String> {
    val calls = mutableListOf<String>()

    override fun setSession(name: String) {
        calls += "session:$name"
    }

    override fun setMtu(mtu: Int) {
        calls += "mtu:$mtu"
    }

    override fun setMetered(metered: Boolean) {
        calls += "metered:$metered"
        meteredFailure?.let { throw it }
    }

    override fun setUnderlyingNetworks(networks: List<String>) {
        calls += "underlying:${networks.joinToString(",")}"
        underlyingFailure?.let { throw it }
    }
}
