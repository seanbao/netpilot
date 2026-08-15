package app.netpilot.android

import java.util.concurrent.ExecutorService

/**
 * Immutable capability for one exact durable VPN Service generation.
 *
 * The process composition, proof Store, ledger identity, recovery scheduler, and command-task
 * executor are bound once before ledger attach. An accepted command task captures this value so
 * those execution dependencies cannot drift after admission. Result presentation is a separate
 * phase and must revalidate the active Service lifecycle and owner fences before publishing.
 */
internal class AndroidPlatformVpnServiceBoundCapability private constructor(
    val processComposition: AndroidPlatformStateProcessComposition,
    val ownerLease: AndroidVpnServiceOwnerLease,
    val nativeRuntimeLedger: AndroidPlatformVpnServiceNativeRuntimeLedgerCoordinator,
    val commandTaskExecutor: ExecutorService,
) {
    val processEpoch: AndroidPlatformNativeRuntimeProcessEpoch =
        checkNotNull(processComposition.nativeRuntimeProcessEpoch) {
            "durable Host composition omitted its native process epoch"
        }
    val nativeRuntimeProofStore: AndroidPlatformNativeRuntimeProofStore =
        checkNotNull(processComposition.nativeRuntimeProofStore) {
            "durable Host composition omitted its native proof Store"
        }
    val recoveryWakeScheduler: AndroidPlatformDurableRecoveryWakeScheduler =
        processComposition.durableRecoveryWakeScheduler
    val serviceIdentity: AndroidPlatformNativeRuntimeServiceIdentity = nativeRuntimeLedger.identity

    init {
        check(ownerLease.generation > 0) {
            "durable Service capability generation must be positive"
        }
        check(serviceIdentity.processEpoch == processEpoch) {
            "durable Service capability crossed its process epoch"
        }
        check(serviceIdentity.serviceGeneration == ownerLease.generation) {
            "durable Service capability crossed its owner generation"
        }
    }

    fun nativeServiceCommandExecutor(
        nativeEffectPort: AndroidPlatformNativeEffectPort,
        timeSource: AndroidPlatformNativeTimeSource,
    ): AndroidPlatformNativeServiceCommandExecutor =
        processComposition.nativeServiceCommandExecutor(nativeEffectPort, timeSource)

    fun shutdownCommandTaskExecutor() {
        commandTaskExecutor.shutdownNow()
    }

    fun isExactBinding(
        composition: AndroidPlatformStateProcessComposition,
        lease: AndroidVpnServiceOwnerLease,
    ): Boolean = processComposition === composition && ownerLease == lease

    companion object {
        fun bind(
            processComposition: AndroidPlatformStateProcessComposition,
            ownerLease: AndroidVpnServiceOwnerLease,
            commandTaskExecutorFactory: () -> ExecutorService,
            clock: () -> Long,
            witnessFactory: (String) -> String,
        ): AndroidPlatformVpnServiceBoundCapability {
            val processEpoch = checkNotNull(processComposition.nativeRuntimeProcessEpoch) {
                "durable Host composition omitted its native process epoch"
            }
            val proofStore = checkNotNull(processComposition.nativeRuntimeProofStore) {
                "durable Host composition omitted its native proof Store"
            }
            val identity = AndroidPlatformNativeRuntimeServiceIdentity(
                processEpoch = processEpoch,
                serviceGeneration = ownerLease.generation,
            )
            val ledger = AndroidPlatformVpnServiceNativeRuntimeLedgerCoordinator(
                identity = identity,
                store = proofStore,
                clock = clock,
                witnessFactory = witnessFactory,
            )
            val commandTaskExecutor = commandTaskExecutorFactory()
            return try {
                AndroidPlatformVpnServiceBoundCapability(
                    processComposition = processComposition,
                    ownerLease = ownerLease,
                    nativeRuntimeLedger = ledger,
                    commandTaskExecutor = commandTaskExecutor,
                )
            } catch (failure: Throwable) {
                commandTaskExecutor.shutdownNow()
                throw failure
            }
        }
    }
}
