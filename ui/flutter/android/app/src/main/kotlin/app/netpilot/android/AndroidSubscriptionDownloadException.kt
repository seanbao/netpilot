package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import java.io.EOFException
import java.io.IOException
import java.io.InterruptedIOException
import java.net.ConnectException
import java.net.NoRouteToHostException
import java.net.ProtocolException
import java.net.SocketException
import java.net.SocketTimeoutException
import java.net.UnknownHostException
import java.security.cert.CertPathValidatorException
import java.security.cert.CertificateException
import java.util.concurrent.CancellationException
import java.util.concurrent.ExecutionException
import java.util.concurrent.TimeoutException
import javax.net.ssl.SSLException
import javax.net.ssl.SSLHandshakeException
import javax.net.ssl.SSLPeerUnverifiedException

internal enum class AndroidSubscriptionDownloadPhase {
    PHYSICAL_NETWORK, URL_POLICY, DNS, ADDRESS_POLICY, HTTP_TRANSPORT,
    RESPONSE_HEADERS, PRIVATE_STORAGE, READ_BODY, BODY_VALIDATION, CORE_UPLOAD, LEASE_DELIVERY,
}

internal enum class AndroidSubscriptionFailureType {
    TIMEOUT, CANCELLED, INTERRUPTED, DNS, CONNECT, NO_ROUTE, SOCKET_TIMEOUT, SOCKET,
    TLS_HANDSHAKE, TLS_PEER, TLS, CERTIFICATE_PATH, CERTIFICATE, END_OF_STREAM, IO,
    CONTROL_V1, SECURITY, ARGUMENT, STATE, LINKAGE, PROTOCOL, OTHER,
}

/**
 * In-process support evidence consists only of fixed enum values. The public
 * control.v1 error message stays actionable and contains no implementation
 * details. Original exceptions, their messages and class names are not retained.
 */
internal class AndroidSubscriptionDownloadException private constructor(
    val phase: AndroidSubscriptionDownloadPhase,
    val failureTypes: List<AndroidSubscriptionFailureType>,
    val coreErrorCode: ErrorCode?,
) : AndroidControlV1OperationException(
    ErrorCode.ERROR_CODE_UNAVAILABLE,
    ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
    "subscription could not be downloaded; current configuration was kept",
    retryable = true,
) {
    /** Only fixed enums/codes cross control.v1; no source URL or throwable data. */
    fun safeMetadata(): Map<String, String> = buildMap {
        put("subscription_failure_phase", phase.name)
        put("subscription_failure_types", failureTypes.joinToString(",") { it.name })
        coreErrorCode?.let { put("subscription_core_error_code", it.name) }
    }

    companion object {
        fun from(phase: AndroidSubscriptionDownloadPhase, failure: Throwable): AndroidSubscriptionDownloadException {
            val types = mutableListOf<AndroidSubscriptionFailureType>()
            var current: Throwable? = failure
            var code: ErrorCode? = null
            // Causes can contain cycles or an unexpectedly long provider chain.
            // Inspect at most eight without copying any message or throwable.
            repeat(8) {
                val cause = current ?: return@repeat
                if (cause !is ExecutionException) types += classify(cause)
                if (cause is AndroidControlV1OperationException) code = cause.code
                current = cause.cause.takeUnless { it === cause }
            }
            return AndroidSubscriptionDownloadException(
                phase, types.ifEmpty { listOf(AndroidSubscriptionFailureType.OTHER) }.distinct(), code,
            )
        }

        private fun classify(failure: Throwable): AndroidSubscriptionFailureType = when (failure) {
            is TimeoutException -> AndroidSubscriptionFailureType.TIMEOUT
            is CancellationException -> AndroidSubscriptionFailureType.CANCELLED
            is InterruptedException -> AndroidSubscriptionFailureType.INTERRUPTED
            is UnknownHostException -> AndroidSubscriptionFailureType.DNS
            is ProtocolException -> AndroidSubscriptionFailureType.PROTOCOL
            is ConnectException -> AndroidSubscriptionFailureType.CONNECT
            is NoRouteToHostException -> AndroidSubscriptionFailureType.NO_ROUTE
            is SocketTimeoutException -> AndroidSubscriptionFailureType.SOCKET_TIMEOUT
            is SSLHandshakeException -> AndroidSubscriptionFailureType.TLS_HANDSHAKE
            is SSLPeerUnverifiedException -> AndroidSubscriptionFailureType.TLS_PEER
            is SSLException -> AndroidSubscriptionFailureType.TLS
            is CertPathValidatorException -> AndroidSubscriptionFailureType.CERTIFICATE_PATH
            is CertificateException -> AndroidSubscriptionFailureType.CERTIFICATE
            is SocketException -> AndroidSubscriptionFailureType.SOCKET
            is EOFException -> AndroidSubscriptionFailureType.END_OF_STREAM
            is InterruptedIOException -> AndroidSubscriptionFailureType.INTERRUPTED
            is IOException -> AndroidSubscriptionFailureType.IO
            is AndroidControlV1OperationException -> AndroidSubscriptionFailureType.CONTROL_V1
            is SecurityException -> AndroidSubscriptionFailureType.SECURITY
            is IllegalArgumentException -> AndroidSubscriptionFailureType.ARGUMENT
            is IllegalStateException -> AndroidSubscriptionFailureType.STATE
            is LinkageError -> AndroidSubscriptionFailureType.LINKAGE
            else -> AndroidSubscriptionFailureType.OTHER
        }
    }
}
