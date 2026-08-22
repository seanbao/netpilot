package app.netpilot.android

import app.netpilot.contract.v1.RuntimeObservation

/** Wire/storage shape only. Core target-event admission remains independent. */
internal fun runtimeTransferObservationIsValid(observation: RuntimeObservation): Boolean {
    if (!observation.hasTransfer()) return true
    return try {
        val transfer = observation.transfer
        requireValidRuntimeRouteAttemptBinding(transfer.attemptId, transfer.nativeOwnerEpoch)
        require(transfer.windowsCount in 1..8)
        require(observation.createdUnixSeconds > 0 && observation.observedUnixSeconds > 0)
        require(observation.network == "tcp" || observation.network == "udp")
        transfer.windowsList.forEachIndexed { index, window ->
            require(window.sequence > 0 && window.startedUnixNs > 0 && window.observedUnixNs > window.startedUnixNs && window.elapsedNs > 0)
            require(window.uploadStartBytes in 0..window.uploadEndBytes && window.uploadEndBytes <= observation.uploadBytes)
            require(window.downloadStartBytes in 0..window.downloadEndBytes && window.downloadEndBytes <= observation.downloadBytes)
            require(window.startedUnixNs / 1_000_000_000L >= observation.createdUnixSeconds)
            require(window.observedUnixNs / 1_000_000_000L <= observation.observedUnixSeconds)
            if (window.terminal) {
                require(observation.state == "closed" && index == transfer.windowsCount - 1)
                require(window.observedUnixNs / 1_000_000_000L <= observation.closedUnixSeconds)
                require(window.uploadEndBytes == observation.uploadBytes && window.downloadEndBytes == observation.downloadBytes)
            }
            if (index > 0) {
                val prior = transfer.getWindows(index - 1)
                require(prior.sequence != Long.MAX_VALUE && window.sequence == prior.sequence + 1)
                require(window.startedUnixNs == prior.observedUnixNs)
                require(window.uploadStartBytes == prior.uploadEndBytes && window.downloadStartBytes == prior.downloadEndBytes)
            }
        }
        true
    } catch (_: Exception) {
        false
    }
}
