package app.netpilot.android

/**
 * Exact, process-local composition state for one Android VPN Service instance.
 *
 * Owner lease, immutable bound capability, presentation language, and foreground readiness are one
 * lifecycle aggregate. Publishing them as independent volatile fields permits impossible mixed
 * observations (for example, a new capability with an old foreground-ready bit). This handle
 * serializes every transition and returns coherent snapshots while deliberately retaining the
 * immutable capability after presentation retirement so ledger cleanup can still use it.
 */
internal class AndroidVpnServiceInstanceCompositionHandle<BindingT : Any, LeaseT : Any, CapabilityT : Any>(
    private val isExactBinding: (CapabilityT, BindingT, LeaseT) -> Boolean,
    private val disposeRejectedCapability: (CapabilityT) -> Unit,
) {
    private val lock = Any()
    private var ownerLease: LeaseT? = null
    private var capability: CapabilityT? = null
    private var languageTag: String? = null
    private var foregroundReady = false

    fun installOwnerLease(lease: LeaseT) = synchronized(lock) {
        val current = ownerLease
        check(current == null || current == lease) {
            "VPN Service instance attempted to rotate its owner lease"
        }
        ownerLease = lease
    }

    fun ownerLeaseOrNull(): LeaseT? = synchronized(lock) { ownerLease }

    fun requireOwnerLease(
        unavailableMessage: String = "VPN Service instance owner lease is unavailable",
    ): LeaseT = synchronized(lock) {
        checkNotNull(ownerLease) { unavailableMessage }
    }

    fun isExactOwnerLease(expected: LeaseT): Boolean = synchronized(lock) {
        ownerLease == expected
    }

    /**
     * Creates and publishes one immutable capability under the same owner fence.
     *
     * The factory runs while this handle is exclusively owned and must not call back into it. A
     * candidate which fails exact-binding validation is deterministically disposed and is never
     * observable. Factory failure leaves the handle unbound and retryable.
     */
    fun bindCapability(
        binding: BindingT,
        factory: (LeaseT) -> CapabilityT,
    ): CapabilityT = synchronized(lock) {
        val lease = checkNotNull(ownerLease) {
            "VPN Service instance cannot bind a capability before owner lease publication"
        }
        capability?.let { existing ->
            check(isExactBinding(existing, binding, lease)) {
                "VPN Service instance attempted to rotate its bound capability"
            }
            return@synchronized existing
        }
        val candidate = factory(lease)
        val validationFailure = try {
            if (isExactBinding(candidate, binding, lease)) {
                null
            } else {
                IllegalStateException(
                    "VPN Service instance capability did not match its exact binding",
                )
            }
        } catch (failure: Throwable) {
            failure
        }
        if (validationFailure != null) {
            try {
                disposeRejectedCapability(candidate)
            } catch (disposeFailure: Throwable) {
                if (validationFailure !== disposeFailure) {
                    validationFailure.addSuppressed(disposeFailure)
                }
            }
            throw validationFailure
        }
        capability = candidate
        candidate
    }

    fun capabilityOrNull(): CapabilityT? = synchronized(lock) { capability }

    fun requireCapability(
        unavailableMessage: String = "VPN Service instance bound capability is unavailable",
    ): CapabilityT = synchronized(lock) {
        checkNotNull(capability) { unavailableMessage }
    }

    fun hasCapability(): Boolean = synchronized(lock) { capability != null }

    fun isExactCapability(expected: CapabilityT): Boolean = synchronized(lock) {
        capability === expected
    }

    fun updateLanguageTag(expected: CapabilityT, value: String) = synchronized(lock) {
        require(value.isNotBlank()) { "VPN Service presentation language tag is required" }
        requireExactCapabilityLocked(expected)
        languageTag = value
    }

    fun markForegroundReady(expected: CapabilityT) = synchronized(lock) {
        requireExactCapabilityLocked(expected)
        check(languageTag != null) {
            "VPN Service foreground cannot become ready before presentation language publication"
        }
        foregroundReady = true
    }

    /** Clears only presentation state; immutable cleanup capability and lease remain retained. */
    fun clearPresentation() = synchronized(lock) {
        foregroundReady = false
        languageTag = null
    }

    fun languageTagOr(defaultValue: String): String = synchronized(lock) {
        languageTag ?: defaultValue
    }

    fun presentationFor(
        expected: CapabilityT,
    ): AndroidVpnServiceInstancePresentationSnapshot = synchronized(lock) {
        val exact = capability === expected
        AndroidVpnServiceInstancePresentationSnapshot(
            exactCapability = exact,
            languageTag = languageTag.takeIf { exact },
            foregroundReady = exact && foregroundReady,
        )
    }

    fun snapshot(): AndroidVpnServiceInstanceCompositionSnapshot<LeaseT, CapabilityT> =
        synchronized(lock) {
            AndroidVpnServiceInstanceCompositionSnapshot(
                ownerLease = ownerLease,
                capability = capability,
                languageTag = languageTag,
                foregroundReady = foregroundReady,
            )
        }

    private fun requireExactCapabilityLocked(expected: CapabilityT) {
        check(capability === expected) {
            "VPN Service presentation mutation used a stale capability"
        }
    }
}

internal data class AndroidVpnServiceInstancePresentationSnapshot(
    val exactCapability: Boolean,
    val languageTag: String?,
    val foregroundReady: Boolean,
) {
    init {
        check(!foregroundReady || exactCapability) {
            "foreground-ready presentation must retain its exact capability"
        }
        check(!foregroundReady || languageTag != null) {
            "foreground-ready presentation must retain its language tag"
        }
        check(exactCapability || languageTag == null) {
            "stale capability cannot observe presentation language"
        }
    }
}

internal data class AndroidVpnServiceInstanceCompositionSnapshot<LeaseT : Any, CapabilityT : Any>(
    val ownerLease: LeaseT?,
    val capability: CapabilityT?,
    val languageTag: String?,
    val foregroundReady: Boolean,
) {
    init {
        check(capability == null || ownerLease != null) {
            "VPN Service capability requires an owner lease"
        }
        check(!foregroundReady || capability != null) {
            "VPN Service foreground readiness requires a bound capability"
        }
        check(!foregroundReady || languageTag != null) {
            "VPN Service foreground readiness requires a language tag"
        }
    }
}
