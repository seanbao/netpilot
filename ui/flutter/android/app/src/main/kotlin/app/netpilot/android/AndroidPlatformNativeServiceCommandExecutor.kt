package app.netpilot.android

internal sealed interface AndroidPlatformNativeServiceCommandResult {
    data class Committed(
        val authority: AndroidPlatformStateAuthority,
        val kind: AndroidHostCommandEffectKind,
        val effect: AndroidHostCommandEffect,
    ) : AndroidPlatformNativeServiceCommandResult

    data class Replayed(
        val authority: AndroidPlatformStateAuthority,
        val rewokeReadySuccessor: Boolean,
    ) : AndroidPlatformNativeServiceCommandResult

    data class RetryableRejected(
        val authority: AndroidPlatformStateAuthority,
        val detail: String,
    ) : AndroidPlatformNativeServiceCommandResult
}

/**
 * Production-neutral command boundary after Intent decoding.
 *
 * Admission performs the first Repository read. [nativeWorker] must perform its own exact-claim
 * read before artifacts or runtime work are released; the executor never turns the admitted
 * capability into direct runtime authority.
 */
internal class AndroidPlatformNativeServiceCommandExecutor(
    private val admission: AndroidPlatformNativeServiceAdmission,
    private val nativeWorker: AndroidPlatformNativeOutboxWorker,
) {
    @Synchronized
    fun execute(
        ticket: AndroidPlatformNativeServiceDispatchTicket,
    ): AndroidPlatformNativeServiceCommandResult {
        val capability = admission.admit(ticket)
        return when (val result = nativeWorker.execute(capability.claim)) {
            is AndroidPlatformNativeOutboxWorkerResult.Committed ->
                AndroidPlatformNativeServiceCommandResult.Committed(
                    result.authority,
                    result.kind,
                    result.effect,
                )
            is AndroidPlatformNativeOutboxWorkerResult.Replayed ->
                AndroidPlatformNativeServiceCommandResult.Replayed(
                    result.authority,
                    result.rewokeReadySuccessor,
                )
            is AndroidPlatformNativeOutboxWorkerResult.RetryableRejected ->
                AndroidPlatformNativeServiceCommandResult.RetryableRejected(
                    result.authority,
                    result.detail,
                )
        }
    }
}
