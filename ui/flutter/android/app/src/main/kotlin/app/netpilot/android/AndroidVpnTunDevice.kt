package app.netpilot.android

import android.content.pm.PackageManager.NameNotFoundException
import android.net.Network
import android.net.VpnService
import android.os.Build
import android.os.ParcelFileDescriptor
import app.netpilot.contract.v1.TunnelArtifactDNSCaptureMode

internal data class AndroidMihomoTunParameters(
    val stack: String,
    val gateway: String,
    val dnsHijack: String,
    val mtu: Int,
)

/** Derives both Android's VPN Builder plan and Mihomo's TUN input from one Host capability. */
internal object AndroidMihomoTunSpec {
    fun parameters(): AndroidMihomoTunParameters {
        val tun = AndroidTunnelArtifactHostExecutionCapabilityProvider.capability.tun
        require(tun.addressesCount > 0) { "Android Mihomo capability requires a TUN address" }
        require(tun.mtu > 0) { "Android Mihomo capability requires a positive MTU" }
        require(tun.stack.isNotBlank()) { "Android Mihomo capability requires a TUN stack" }
        return AndroidMihomoTunParameters(
            stack = tun.stack,
            gateway = tun.addressesList.joinToString(","),
            dnsHijack = when (tun.dnsCaptureMode) {
                TunnelArtifactDNSCaptureMode.TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_HIJACK ->
                    "0.0.0.0"
                else -> error(
                    "Android Mihomo capability requires an explicit DNS capture mode",
                )
            },
            mtu = tun.mtu,
        )
    }

    fun plan(sdkInt: Int, ownPackageName: String, appScope: AndroidAppVpnScope = AndroidAppVpnScope()): AndroidTunPlan {
        val tun = AndroidTunnelArtifactHostExecutionCapabilityProvider.capability.tun
        val addresses = tun.addressesList.map(::parsePrefix)
        return AndroidTunPlanner.plan(
            autoRoute = tun.autoRoute,
            sdkInt = sdkInt,
            ownPackageName = ownPackageName,
            inet4Addresses = addresses.filterNot { it.address.contains(':') },
            inet6Addresses = addresses.filter { it.address.contains(':') },
            dnsServers = tun.dnsAddressesList,
            inet4RouteAddresses = emptyList(),
            inet6RouteAddresses = emptyList(),
            inet4RouteRanges = emptyList(),
            inet6RouteRanges = emptyList(),
            includedPackages = appScope.includedPackages,
            excludedPackages = appScope.excludedPackages,
        )
    }

    private fun parsePrefix(value: String): AndroidTunRoutePrefixSpec {
        val separator = value.lastIndexOf('/')
        require(separator in 1 until value.lastIndex) { "invalid Android TUN prefix: $value" }
        val address = value.substring(0, separator)
        val prefix = value.substring(separator + 1).toIntOrNull()
            ?: error("invalid Android TUN prefix length: $value")
        val maximum = if (address.contains(':')) 128 else 32
        require(prefix in 0..maximum) { "invalid Android TUN prefix length: $value" }
        return AndroidTunRoutePrefixSpec(address, prefix)
    }
}

internal data class AndroidVpnTunResourceSnapshot(
    val open: Boolean,
    val owner: AndroidTunnelSessionRef?,
    val selfExcluded: Boolean,
    /** Exact generation of the currently open descriptor; null while no TUN is active. */
    val tunGeneration: Long? = null,
    /** Highest successfully reserved generation, retained after cancel or close for diagnostics. */
    val lastTunGeneration: Long = tunGeneration ?: 0L,
    /** Exact generation reserved for one not-yet-attached descriptor. */
    val pendingTunGeneration: Long? = null,
    /** Owner retained by an unfinished descriptor-close receipt. */
    val closingOwner: AndroidTunnelSessionRef? = null,
    /** TUN generation retained by an unfinished descriptor-close receipt. */
    val closingTunGeneration: Long? = null,
    /** True only while one caller is executing the close side effect for the receipt. */
    val closeAttemptInProgress: Boolean = false,
    /** Last descriptor whose owner successfully completed close in this VpnService instance. */
    val lastClosedTunGeneration: Long? = null,
) {
    fun hasClosingReceipt(): Boolean =
        closingOwner != null || closingTunGeneration != null || closeAttemptInProgress

    fun isDescriptorReleased(): Boolean =
        !open && owner == null && tunGeneration == null && !hasClosingReceipt()

    fun isFullyReleased(): Boolean = isDescriptorReleased() && pendingTunGeneration == null

    fun confirmsClosed(generation: Long): Boolean =
        lastClosedTunGeneration == generation && lastTunGeneration == generation && isFullyReleased()
}

/** Single-use identity ticket allocated before one Android VPN establish attempt. */
internal class AndroidVpnTunGenerationReservation internal constructor(
    val tunGeneration: Long,
) {
    init {
        require(tunGeneration > 0L) { "reserved Android TUN generation must be positive" }
    }
}

/**
 * Lock-protected ownership state for one Android TUN descriptor.
 *
 * A close first captures an exact descriptor/owner/generation receipt under the lock, executes the
 * close side effect outside the lock, and only clears ownership after that side effect succeeds.
 * A failed close retains the receipt so the same owner can retry it without losing cleanup
 * authority. While a receipt exists, ownership and generation mutation fail closed.
 *
 * A generation is consumed when it is reserved, before establish, and is never rolled back.
 */
internal class AndroidVpnTunResource<Descriptor : Any>(
    private val closeDescriptor: (Descriptor) -> Unit,
) {
    private class ClosingReceipt<Descriptor>(
        val descriptor: Descriptor,
        val owner: AndroidTunnelSessionRef,
        val tunGeneration: Long,
        var attemptInProgress: Boolean,
    )

    internal constructor(
        initialLastTunGeneration: Long,
        closeDescriptor: (Descriptor) -> Unit,
    ) : this(closeDescriptor) {
        require(initialLastTunGeneration >= 0L) {
            "initial Android TUN generation must not be negative"
        }
        lastTunGeneration = initialLastTunGeneration
    }

    private val lock = Any()
    private var descriptor: Descriptor? = null
    private var owner: AndroidTunnelSessionRef? = null
    private var selfExcluded = false
    private var tunGeneration: Long? = null
    private var lastTunGeneration = 0L
    private var lastClosedTunGeneration: Long? = null
    private var pendingReservation: AndroidVpnTunGenerationReservation? = null
    private var closingReceipt: ClosingReceipt<Descriptor>? = null

    fun snapshot(): AndroidVpnTunResourceSnapshot = synchronized(lock) {
        val receipt = closingReceipt
        AndroidVpnTunResourceSnapshot(
            open = descriptor != null,
            owner = owner,
            selfExcluded = selfExcluded,
            tunGeneration = tunGeneration,
            lastTunGeneration = lastTunGeneration,
            pendingTunGeneration = pendingReservation?.tunGeneration,
            closingOwner = receipt?.owner,
            closingTunGeneration = receipt?.tunGeneration,
            closeAttemptInProgress = receipt?.attemptInProgress == true,
            lastClosedTunGeneration = lastClosedTunGeneration,
        )
    }

    fun reserveTunGeneration(): AndroidVpnTunGenerationReservation = synchronized(lock) {
        check(closingReceipt == null) {
            "cannot reserve an Android TUN generation while descriptor close is pending"
        }
        check(pendingReservation == null) {
            "an Android TUN generation reservation is already pending"
        }
        check(lastTunGeneration != Long.MAX_VALUE) {
            "Android TUN generation exhausted"
        }
        val generation = lastTunGeneration + 1L
        lastTunGeneration = generation
        AndroidVpnTunGenerationReservation(generation).also {
            pendingReservation = it
        }
    }

    fun cancelTunGenerationReservation(
        reservation: AndroidVpnTunGenerationReservation,
    ): Boolean = synchronized(lock) {
        if (pendingReservation !== reservation) {
            false
        } else {
            pendingReservation = null
            true
        }
    }

    fun attach(
        descriptor: Descriptor,
        owner: AndroidTunnelSessionRef?,
        selfExcluded: Boolean,
    ) {
        val reservation = try {
            reserveTunGeneration()
        } catch (failure: Throwable) {
            closeRejectedCandidate(descriptor, failure)
        }
        attach(reservation, descriptor, owner, selfExcluded)
    }

    fun attach(
        reservation: AndroidVpnTunGenerationReservation,
        descriptor: Descriptor,
        owner: AndroidTunnelSessionRef?,
        selfExcluded: Boolean,
    ) {
        val rejection = synchronized(lock) {
            when {
                pendingReservation !== reservation ||
                    reservation.tunGeneration != lastTunGeneration ->
                    IllegalStateException("Android TUN generation reservation is stale")
                closingReceipt != null -> {
                    pendingReservation = null
                    IllegalStateException(
                        "cannot attach an Android TUN while descriptor close is pending",
                    )
                }
                this.descriptor != null -> {
                    pendingReservation = null
                    IllegalStateException(
                        "cannot attach a replacement Android TUN before the current descriptor is closed",
                    )
                }
                else -> {
                    pendingReservation = null
                    tunGeneration = reservation.tunGeneration
                    this.descriptor = descriptor
                    this.owner = owner
                    this.selfExcluded = selfExcluded
                    null
                }
            }
        }
        if (rejection == null) return
        closeRejectedCandidate(descriptor, rejection)
    }

    fun claimOwner(owner: AndroidTunnelSessionRef) = synchronized(lock) {
        check(closingReceipt == null) {
            "cannot claim Android TUN ownership while descriptor close is pending"
        }
        check(descriptor != null && tunGeneration != null) {
            "cannot claim Android TUN ownership without an active descriptor"
        }
        this.owner = owner
    }

    fun closeOwnedBy(acceptedOwners: Set<AndroidTunnelSessionRef>): Result<Unit> {
        val receipt = synchronized(lock) {
            val activeDescriptor = descriptor
                ?: return Result.failure(
                    IllegalStateException("cannot close Android TUN without an active descriptor"),
                )
            val activeOwner = owner
                ?: return Result.failure(
                    IllegalStateException("cannot close Android TUN without an exact owner"),
                )
            val activeGeneration = tunGeneration
                ?: return Result.failure(
                    IllegalStateException("active Android TUN has no exact generation"),
                )
            if (activeOwner !in acceptedOwners) {
                return Result.failure(
                    IllegalStateException("Android TUN close owner does not match"),
                )
            }

            val retained = closingReceipt
            if (retained != null) {
                if (
                    retained.descriptor !== activeDescriptor ||
                    retained.owner != activeOwner ||
                    retained.tunGeneration != activeGeneration
                ) {
                    return Result.failure(
                        IllegalStateException("Android TUN close receipt is inconsistent"),
                    )
                }
                if (retained.attemptInProgress) {
                    return Result.failure(
                        IllegalStateException("Android TUN close attempt is already in progress"),
                    )
                }
                retained.attemptInProgress = true
                retained
            } else {
                ClosingReceipt(
                    descriptor = activeDescriptor,
                    owner = activeOwner,
                    tunGeneration = activeGeneration,
                    attemptInProgress = true,
                ).also {
                    closingReceipt = it
                }
            }
        }

        val closeFailure = runCatching { closeDescriptor(receipt.descriptor) }.exceptionOrNull()
        if (closeFailure != null) {
            synchronized(lock) {
                if (closingReceipt === receipt) {
                    receipt.attemptInProgress = false
                }
            }
            return Result.failure(closeFailure)
        }

        val commitFailure = synchronized(lock) {
            if (
                closingReceipt !== receipt ||
                descriptor !== receipt.descriptor ||
                owner != receipt.owner ||
                tunGeneration != receipt.tunGeneration
            ) {
                receipt.attemptInProgress = false
                IllegalStateException(
                    "Android TUN ownership changed while committing a successful close",
                )
            } else {
                lastClosedTunGeneration = receipt.tunGeneration
                descriptor = null
                owner = null
                selfExcluded = false
                tunGeneration = null
                closingReceipt = null
                null
            }
        }
        return if (commitFailure != null) {
            Result.failure(commitFailure)
        } else {
            Result.success(Unit)
        }
    }

    private fun closeRejectedCandidate(
        descriptor: Descriptor,
        failure: Throwable,
    ): Nothing {
        runCatching { closeDescriptor(descriptor) }.onFailure(failure::addSuppressed)
        throw failure
    }
}

/** Owns the Android PFD, builder configuration, exact session owner, and self-exclusion state. */
internal class AndroidVpnTunDevice(
    private val service: VpnService,
    private val ownerProvider: () -> AndroidTunnelSessionRef?,
    private val logWarning: (String, Throwable) -> Unit,
    private val logError: (String, Throwable) -> Unit,
    private val sdkInt: Int = Build.VERSION.SDK_INT,
    private val androidM: Int = Build.VERSION_CODES.M,
    private val androidQ: Int = Build.VERSION_CODES.Q,
) {
    private val resource = AndroidVpnTunResource<ParcelFileDescriptor> { it.close() }

    @Volatile
    var appScope: AndroidAppVpnScope = AndroidAppVpnScope()
        private set

    fun prepareAppScope(scope: AndroidAppVpnScope) {
        check(!isOpen) { "application selection requires re-establishing the VPN" }
        appScope = scope
    }

    val isOpen: Boolean
        get() = resource.snapshot().open

    val selfExcluded: Boolean
        get() = resource.snapshot().selfExcluded

    /** Complete read-only resource proof used by the durable exact-owner runtime. */
    fun resourceSnapshot(): AndroidVpnTunResourceSnapshot = resource.snapshot()

    fun reserveTunGeneration(): AndroidVpnTunGenerationReservation =
        resource.reserveTunGeneration()

    fun cancelTunGenerationReservation(
        reservation: AndroidVpnTunGenerationReservation,
    ): Boolean = resource.cancelTunGenerationReservation(reservation)

    /**
     * Establishes the TUN against the exact candidate admitted by the physical-underlay bootstrap
     * gate. The coordinator commits VpnService underlay and Mihomo DNS immediately afterwards.
     */
    fun openWithExactUnderlay(
        reservation: AndroidVpnTunGenerationReservation,
        underlyingNetwork: Network,
    ): Int {
        var candidate: ParcelFileDescriptor? = null
        try {
            requireOpenPreconditions()
            val builder = service.Builder()
            val parameters = AndroidMihomoTunSpec.parameters()
            AndroidTunBuilderConfigurator.configure(
                target = AndroidVpnBuilderBaseTarget(builder),
                mtu = parameters.mtu,
                sdkInt = sdkInt,
                androidM = androidM,
                androidQ = androidQ,
                underlyingNetwork = underlyingNetwork,
                logWarning = logWarning,
            )
            val plan = AndroidMihomoTunSpec.plan(sdkInt, service.packageName, appScope)
            val application = AndroidTunPlanApplier.apply(
                plan = plan,
                target = AndroidVpnBuilderTunPlanTarget(builder),
                isMissingPackage = { it is NameNotFoundException },
            )
            val descriptor = builder.establish() ?: error("android: VPN establish returned null")
            candidate = descriptor
            val owner = checkNotNull(ownerProvider()) {
                "exact Android TUN establish requires a durable operation owner"
            }
            candidate = null
            resource.attach(reservation, descriptor, owner, application.selfExcluded)
            return descriptor.fd
        } catch (failure: Throwable) {
            resource.cancelTunGenerationReservation(reservation)
            candidate?.let { descriptor ->
                runCatching(descriptor::close).onFailure(failure::addSuppressed)
            }
            throw failure
        }
    }

    private fun requireOpenPreconditions() {
        check(!resource.snapshot().open) {
            "android: cannot establish a replacement VPN before closing the current TUN"
        }
    }

    fun claimOwner(owner: AndroidTunnelSessionRef) {
        resource.claimOwner(owner)
    }

    fun closeOwnedBy(acceptedOwners: Set<AndroidTunnelSessionRef>): Boolean {
        return resource.closeOwnedBy(acceptedOwners)
            .onFailure { error -> logError("close exact VPN TUN failed", error) }
            .isSuccess
    }
}
