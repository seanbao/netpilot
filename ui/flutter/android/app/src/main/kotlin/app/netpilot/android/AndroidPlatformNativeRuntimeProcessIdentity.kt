package app.netpilot.android

import java.security.SecureRandom

/** Supplies exactly the entropy owned by one Linux application process. */
internal fun interface AndroidPlatformNativeRuntimeEntropy {
    fun generate(sizeBytes: Int): ByteArray
}

/**
 * Process-lifetime native identity with no filesystem or Android dependency.
 *
 * Composition rebuilds and test resets deliberately do not rotate this value. A different value
 * means a different Linux app process and is therefore strong evidence that every native handle
 * from the former epoch is gone.
 */
internal class AndroidPlatformNativeRuntimeProcessIdentity(
    private val entropy: AndroidPlatformNativeRuntimeEntropy = secureEntropy(),
) {
    private val ownedEpoch by lazy(LazyThreadSafetyMode.SYNCHRONIZED) {
        val bytes = entropy.generate(ENTROPY_BYTES)
        require(bytes.size == ENTROPY_BYTES) {
            "native runtime process entropy has the wrong size"
        }
        AndroidPlatformNativeRuntimeProcessEpoch(
            "pe1:" + bytes.toLowercaseHex(),
        )
    }

    fun epoch(): AndroidPlatformNativeRuntimeProcessEpoch = ownedEpoch

    private companion object {
        const val ENTROPY_BYTES = 32

        fun secureEntropy(): AndroidPlatformNativeRuntimeEntropy {
            val random by lazy(LazyThreadSafetyMode.SYNCHRONIZED, ::SecureRandom)
            return AndroidPlatformNativeRuntimeEntropy { sizeBytes ->
                require(sizeBytes > 0) { "native runtime entropy size must be positive" }
                ByteArray(sizeBytes).also(random::nextBytes)
            }
        }
    }
}

/** The only production identity owner; process-composition reset cannot replace it. */
internal object AndroidNetpilotNativeRuntimeProcessIdentity {
    private val identity = AndroidPlatformNativeRuntimeProcessIdentity()

    fun epoch(): AndroidPlatformNativeRuntimeProcessEpoch = identity.epoch()
}
