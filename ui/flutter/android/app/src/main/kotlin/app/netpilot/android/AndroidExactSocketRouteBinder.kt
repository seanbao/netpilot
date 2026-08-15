package app.netpilot.android

import android.net.Network
import android.net.VpnService
import android.os.ParcelFileDescriptor
import java.io.Closeable
import java.io.FileDescriptor

internal interface AndroidDuplicatedSocketDescriptor : Closeable {
    val fileDescriptor: FileDescriptor
}

/**
 * Exact, per-physical-runtime socket routing evidence.
 *
 * Unlike [AndroidMihomoPlatformBridge] telemetry, these counters are not process-cumulative. One
 * binder is created for one [AndroidAppliedRouteLeaseGate], so its snapshot cannot accidentally
 * mix a retired physical runtime with its replacement. [inFlightCount] makes every snapshot
 * internally accountable even while a protect/bind operation is still executing.
 */
internal data class AndroidExactSocketRouteTelemetrySnapshot(
    val totalAttemptCount: Long,
    val successCount: Long,
    val protectRejectedCount: Long,
    val bindOrDuplicateFailureCount: Long,
    val staleLeaseRejectedCount: Long,
    val invalidFdCount: Long,
    val inFlightCount: Long,
) {
    init {
        require(totalAttemptCount >= 0L) { "socket route attempt count is invalid" }
        require(successCount >= 0L) { "socket route success count is invalid" }
        require(protectRejectedCount >= 0L) {
            "socket route protect rejection count is invalid"
        }
        require(bindOrDuplicateFailureCount >= 0L) {
            "socket route bind/duplicate failure count is invalid"
        }
        require(staleLeaseRejectedCount >= 0L) {
            "socket route stale lease rejection count is invalid"
        }
        require(invalidFdCount >= 0L) { "socket route invalid fd count is invalid" }
        require(inFlightCount >= 0L) { "socket route in-flight count is invalid" }
        require(
            totalAttemptCount ==
                successCount +
                protectRejectedCount +
                bindOrDuplicateFailureCount +
                staleLeaseRejectedCount +
                invalidFdCount +
                inFlightCount,
        ) {
            "socket route telemetry outcomes do not account for every attempt"
        }
    }

    companion object {
        val EMPTY = AndroidExactSocketRouteTelemetrySnapshot(
            totalAttemptCount = 0L,
            successCount = 0L,
            protectRejectedCount = 0L,
            bindOrDuplicateFailureCount = 0L,
            staleLeaseRejectedCount = 0L,
            invalidFdCount = 0L,
            inFlightCount = 0L,
        )
    }
}

internal interface AndroidExactSocketRouteTelemetrySource {
    fun exactSocketRouteTelemetrySnapshot(): AndroidExactSocketRouteTelemetrySnapshot
}

/**
 * A function object keeps [AndroidVpnPhysicalUnderlayRuntime]'s existing `(Int) -> Boolean`
 * factory contract while making the exact gate-scoped telemetry discoverable.
 */
internal interface AndroidExactSocketRouteProtector :
    (Int) -> Boolean,
    AndroidExactSocketRouteTelemetrySource

/**
 * Protects and physically binds one not-yet-connected Mihomo socket inside an exact committed route
 * lease.
 *
 * The production factory uses [ParcelFileDescriptor.fromFd], which duplicates rather than adopts
 * the caller's descriptor (API 13+), and [Network.bindSocket] (API 23+). Closing the temporary
 * wrapper therefore closes only the duplicate. NetPilot supports API 24+, so no compatibility
 * branch is required.
 */
internal class AndroidExactSocketRouteBinder<Owner : Any, NetworkValue : Any>(
    private val leaseGate: AndroidAppliedRouteLeaseGate<Owner, NetworkValue>,
    private val protectSocket: (Int) -> Boolean,
    private val duplicateSocket: (Int) -> AndroidDuplicatedSocketDescriptor,
    private val bindSocket: (NetworkValue, FileDescriptor) -> Unit,
) : AndroidExactSocketRouteTelemetrySource {
    private enum class Outcome {
        SUCCESS,
        PROTECT_REJECTED,
        BIND_OR_DUPLICATE_FAILURE,
        STALE_LEASE_REJECTED,
        INVALID_FD,
    }

    private val telemetry = Telemetry()

    fun protectAndBind(
        lease: AndroidAppliedRouteLease<Owner, NetworkValue>?,
        fd: Int,
    ): Boolean {
        telemetry.beginAttempt()
        var outcome = Outcome.BIND_OR_DUPLICATE_FAILURE
        try {
            outcome = when {
                fd < 0 -> Outcome.INVALID_FD
                lease == null -> Outcome.STALE_LEASE_REJECTED
                else -> when (
                    val use = leaseGate.use(lease) { committed ->
                        protectAndBindInsideLease(
                            fd = fd,
                            network = committed.network,
                        )
                    }
                ) {
                    AndroidAppliedRouteLeaseUse.Rejected -> Outcome.STALE_LEASE_REJECTED
                    is AndroidAppliedRouteLeaseUse.Accepted -> use.value
                }
            }
            return outcome == Outcome.SUCCESS
        } finally {
            telemetry.finishAttempt(outcome)
        }
    }

    fun protectAndBindCurrent(
        expectedOwner: Owner,
        fd: Int,
    ): Boolean = protectAndBind(leaseGate.currentLease(expectedOwner), fd)

    fun protectorForOwner(expectedOwner: Owner): AndroidExactSocketRouteProtector =
        object : AndroidExactSocketRouteProtector {
            override fun invoke(fd: Int): Boolean =
                protectAndBindCurrent(expectedOwner, fd)

            override fun exactSocketRouteTelemetrySnapshot():
                AndroidExactSocketRouteTelemetrySnapshot =
                this@AndroidExactSocketRouteBinder.exactSocketRouteTelemetrySnapshot()
        }

    override fun exactSocketRouteTelemetrySnapshot(): AndroidExactSocketRouteTelemetrySnapshot =
        telemetry.snapshot()

    private fun protectAndBindInsideLease(
        fd: Int,
        network: NetworkValue,
    ): Outcome {
        val protected = try {
            protectSocket(fd)
        } catch (_: Throwable) {
            return Outcome.PROTECT_REJECTED
        }
        if (!protected) return Outcome.PROTECT_REJECTED
        return try {
            duplicateSocket(fd).use { duplicate ->
                bindSocket(network, duplicate.fileDescriptor)
            }
            Outcome.SUCCESS
        } catch (_: Throwable) {
            Outcome.BIND_OR_DUPLICATE_FAILURE
        }
    }

    private class Telemetry {
        private val lock = Any()
        private var totalAttemptCount = 0L
        private var successCount = 0L
        private var protectRejectedCount = 0L
        private var bindOrDuplicateFailureCount = 0L
        private var staleLeaseRejectedCount = 0L
        private var invalidFdCount = 0L
        private var inFlightCount = 0L

        fun beginAttempt() {
            synchronized(lock) {
                totalAttemptCount = increment(totalAttemptCount, "attempt")
                inFlightCount = increment(inFlightCount, "in-flight")
            }
        }

        fun finishAttempt(outcome: Outcome) {
            synchronized(lock) {
                check(inFlightCount > 0L) {
                    "socket route attempt completed without an in-flight receipt"
                }
                inFlightCount -= 1L
                when (outcome) {
                    Outcome.SUCCESS ->
                        successCount = increment(successCount, "success")
                    Outcome.PROTECT_REJECTED ->
                        protectRejectedCount =
                            increment(protectRejectedCount, "protect rejection")
                    Outcome.BIND_OR_DUPLICATE_FAILURE ->
                        bindOrDuplicateFailureCount =
                            increment(
                                bindOrDuplicateFailureCount,
                                "bind/duplicate failure",
                            )
                    Outcome.STALE_LEASE_REJECTED ->
                        staleLeaseRejectedCount =
                            increment(staleLeaseRejectedCount, "stale lease rejection")
                    Outcome.INVALID_FD ->
                        invalidFdCount = increment(invalidFdCount, "invalid fd")
                }
            }
        }

        fun snapshot(): AndroidExactSocketRouteTelemetrySnapshot = synchronized(lock) {
            AndroidExactSocketRouteTelemetrySnapshot(
                totalAttemptCount = totalAttemptCount,
                successCount = successCount,
                protectRejectedCount = protectRejectedCount,
                bindOrDuplicateFailureCount = bindOrDuplicateFailureCount,
                staleLeaseRejectedCount = staleLeaseRejectedCount,
                invalidFdCount = invalidFdCount,
                inFlightCount = inFlightCount,
            )
        }

        private fun increment(current: Long, label: String): Long {
            check(current != Long.MAX_VALUE) {
                "socket route $label counter exhausted"
            }
            return current + 1L
        }
    }

    companion object {
        fun <Owner : Any> forVpnService(
            leaseGate: AndroidAppliedRouteLeaseGate<Owner, Network>,
            vpnService: VpnService,
        ): AndroidExactSocketRouteBinder<Owner, Network> =
            AndroidExactSocketRouteBinder(
                leaseGate = leaseGate,
                protectSocket = vpnService::protect,
                duplicateSocket = { fd ->
                    AndroidParcelFileDescriptorDuplicate(ParcelFileDescriptor.fromFd(fd))
                },
                bindSocket = { network, duplicate ->
                    network.bindSocket(duplicate)
                },
            )
    }
}

private class AndroidParcelFileDescriptorDuplicate(
    private val descriptor: ParcelFileDescriptor,
) : AndroidDuplicatedSocketDescriptor {
    override val fileDescriptor: FileDescriptor
        get() = descriptor.fileDescriptor

    override fun close() {
        descriptor.close()
    }
}
