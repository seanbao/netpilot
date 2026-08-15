package app.netpilot.android

/** Exact result of settling one foreground-acknowledged provisional notification start. */
internal enum class AndroidVpnServiceNotificationStartSettlement {
    PreservedDurableOwner,
    ConsumedByNewerStart,
    DeferredUntilNextFrameworkStart,
    StoppedTransientOwner,
    FinalizedDeferredDurableOwner,
    NotProvisional,
}

/**
 * Linearizes retained-owner transitions and the independent Android start-ID fence.
 *
 * Lock order is always start-ID fence, then admission gate. This closes the race where a rejected
 * notification observed an owner, that owner published owner-free, and the notification then
 * resolved transparently after the old owner's one allowed finalization attempt had already lost.
 */
internal class AndroidVpnServiceNotificationStartCoordinator(
    private val admission: AndroidVpnServiceDurableAdmissionGate,
    private val startIds: AndroidVpnServiceStartIdFence,
) {
    fun promote(
        lease: AndroidVpnServiceDurableAdmissionLease,
        token: AndroidVpnServiceNotificationStartToken,
    ): Boolean = startIds.withState {
        admission.withExactNotificationLease(lease) {
            if (!startIds.promoteNotificationStart(token)) {
                false
            } else {
                check(admission.promoteNotification(lease)) {
                    "notification owner promotion lost its exact admission"
                }
                true
            }
        } ?: false
    }

    fun admitServiceStart(
        isCurrentService: Boolean,
        startID: Int,
        source: AndroidVpnServiceDurableStartSource,
    ): AndroidVpnServiceDurableAdmissionLease? = startIds.withState {
        admission.admitServiceStart(isCurrentService, startID, source)
    }

    fun complete(
        lease: AndroidVpnServiceDurableAdmissionLease,
        token: AndroidVpnServiceNotificationStartToken,
        finalizeOwnerFree: () -> Unit,
    ): AndroidVpnServiceNotificationStartSettlement? =
        startIds.withState {
            admission.withExactNotificationLease(lease) { ownerActive ->
                check(admission.completeNotification(lease)) {
                    "notification completion lost its exact admission"
                }
                settleLocked(token, ownerActive, finalizeOwnerFree)
            }
        }

    /** Handles accepted-before-action failures as provisional unless the exact token was promoted. */
    fun fail(
        startID: Int,
        token: AndroidVpnServiceNotificationStartToken,
        finalizeOwnerFree: () -> Unit,
    ): AndroidVpnServiceNotificationStartSettlement =
        startIds.withState {
            admission.withNotificationFailureState(startID) { _, ownerActive ->
                settleLocked(token, ownerActive, finalizeOwnerFree)
            }
        }

    fun rejectBeforeAdmission(
        token: AndroidVpnServiceNotificationStartToken,
        finalizeOwnerFree: () -> Unit,
    ): AndroidVpnServiceNotificationStartSettlement =
        startIds.withState {
            admission.withOwnerState { ownerActive ->
                settleLocked(token, ownerActive, finalizeOwnerFree)
            }
        }

    /** Committed Stop makes the retained owner-free fact visible before consuming the exact start. */
    fun commit(
        lease: AndroidVpnServiceDurableAdmissionLease,
        token: AndroidVpnServiceNotificationStartToken,
        finalizeOwnerFree: () -> Unit,
    ): AndroidVpnServiceNotificationStartSettlement? =
        startIds.withState {
            admission.withExactNotificationLease(lease) {
                check(admission.completeNotification(lease)) {
                    "committed notification lost its exact admission"
                }
                admission.releaseDurableOwner()
                settleLocked(token, ownerActive = false, finalizeOwnerFree)
            }
        }

    /** Owner-free publication and its only finalization attempt form one cross-fence transaction. */
    fun releaseOwnerAndFinalize(
        durableStartID: Int,
        finalize: () -> Unit,
    ): Boolean = startIds.withState {
        admission.withOwnerState {
            admission.releaseDurableOwner()
            startIds.finalizeIfLatest(durableStartID, finalize)
        }
    }

    private fun settleLocked(
        token: AndroidVpnServiceNotificationStartToken,
        ownerActive: Boolean,
        finalizeOwnerFree: () -> Unit,
    ): AndroidVpnServiceNotificationStartSettlement {
        if (ownerActive) {
            return when (startIds.resolveNotificationStart(token)) {
                AndroidVpnServiceNotificationStartResolution.NotPending ->
                    AndroidVpnServiceNotificationStartSettlement.NotProvisional
                AndroidVpnServiceNotificationStartResolution.Resolved ->
                    AndroidVpnServiceNotificationStartSettlement.PreservedDurableOwner
                AndroidVpnServiceNotificationStartResolution.ResolvedAndFinalizedDurableOwner ->
                    AndroidVpnServiceNotificationStartSettlement.FinalizedDeferredDurableOwner
            }
        }
        return when (startIds.finalizeOwnerFreeNotification(token, finalizeOwnerFree)) {
            AndroidVpnServiceOwnerFreeNotificationFinalization.NotPending ->
                AndroidVpnServiceNotificationStartSettlement.NotProvisional
            AndroidVpnServiceOwnerFreeNotificationFinalization.Consumed ->
                AndroidVpnServiceNotificationStartSettlement.ConsumedByNewerStart
            AndroidVpnServiceOwnerFreeNotificationFinalization.Deferred ->
                AndroidVpnServiceNotificationStartSettlement.DeferredUntilNextFrameworkStart
            AndroidVpnServiceOwnerFreeNotificationFinalization.Finalized ->
                AndroidVpnServiceNotificationStartSettlement.StoppedTransientOwner
        }
    }
}
