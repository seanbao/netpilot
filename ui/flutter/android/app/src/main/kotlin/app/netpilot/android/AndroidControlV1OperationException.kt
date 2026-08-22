package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.FieldViolation

/** Stable typed failure propagated across Android control.v1 provider boundaries. */
internal open class AndroidControlV1OperationException(
    val code: ErrorCode,
    val origin: ErrorOrigin,
    override val message: String,
    val retryable: Boolean = false,
    val violations: List<FieldViolation> = emptyList(),
) : IllegalStateException(message)
