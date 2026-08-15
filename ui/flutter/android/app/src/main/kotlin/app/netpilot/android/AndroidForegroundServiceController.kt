package app.netpilot.android

internal class AndroidForegroundServiceController(
    private val sdkInt: Int,
    private val androidN: Int,
    private val androidUpsideDownCake: Int,
    private val stopForegroundRemoveFlag: Int,
    private val startBasic: () -> Unit,
    private val startTyped: (Int) -> Unit,
    private val stopLegacy: (Boolean) -> Unit,
    private val stopWithFlag: (Int) -> Unit,
) {
    fun start(specialUseType: Int, onFailure: (Throwable) -> Unit): Boolean {
        return runCatching {
            if (sdkInt >= androidUpsideDownCake) {
                startTyped(specialUseType)
            } else {
                startBasic()
            }
        }.onFailure(onFailure).isSuccess
    }

    fun stop() {
        if (sdkInt >= androidN) {
            stopWithFlag(stopForegroundRemoveFlag)
        } else {
            stopLegacy(true)
        }
    }
}
