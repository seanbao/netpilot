package app.netpilot.android

import io.nekohasekai.mihomo.Mihomo
import org.json.JSONArray

internal enum class MihomoConnectProbeFailure(val wireValue: String) {
    PathUnavailable("path_unavailable"),
    Timeout("timeout"),
    Canceled("canceled"),
    ConnectionRefused("connection_refused"),
    CapacityUnavailable("capacity_unavailable"),
    ConnectFailed("connect_failed"),
    NativeUnavailable("native_unavailable"),
    InvalidNativeResult("invalid_native_result"),
    ;

    companion object {
        fun fromWire(value: String): MihomoConnectProbeFailure? = entries.firstOrNull {
            it.wireValue == value
        }
    }
}

internal data class MihomoConnectProbeRequest(
    val tags: List<String>,
    val host: String,
    val port: Int,
    val timeoutMS: Int,
) {
    init {
        require(tags.size in 1..2 && tags.distinct().size == tags.size)
        require(tags.all { it.isNotBlank() && it == it.trim() && it.length <= 512 })
        require(host.isNotBlank() && host == host.trim() && host.length <= 253)
        require(port in 1..65535)
        require(timeoutMS in 100..30_000)
    }
}

internal data class MihomoConnectProbeResult(
    val tag: String,
    val success: Boolean,
    val latencyMS: Long,
    val failure: MihomoConnectProbeFailure? = null,
)

internal class MihomoConnectProbeClient(
    private val nativeProbe: (String, String, Int, Int) -> String =
        Mihomo::connectProbePathsJSON,
) {
    fun probe(request: MihomoConnectProbeRequest): List<MihomoConnectProbeResult> {
        val tagsJSON = JSONArray().apply { request.tags.forEach(::put) }.toString()
        val payload = try {
            nativeProbe(tagsJSON, request.host, request.port, request.timeoutMS)
        } catch (_: Throwable) {
            return failedBatch(request.tags, MihomoConnectProbeFailure.NativeUnavailable)
        }
        return runCatching { decode(payload, request.tags) }
            .getOrElse {
                failedBatch(request.tags, MihomoConnectProbeFailure.InvalidNativeResult)
            }
    }

    private fun decode(payload: String, expectedTags: List<String>): List<MihomoConnectProbeResult> {
        val array = JSONArray(payload)
        require(array.length() == expectedTags.size)
        return expectedTags.mapIndexed { index, expectedTag ->
            val item = array.getJSONObject(index)
            val tag = item.getString("tag")
            val success = item.getBoolean("success")
            val latencyMS = item.getLong("latency_ms")
            val failureWire = item.optString("failure_code").trim()
            require(tag == expectedTag && latencyMS >= 0L)
            val failure = failureWire.takeIf(String::isNotEmpty)?.let { wire ->
                requireNotNull(MihomoConnectProbeFailure.fromWire(wire)).also {
                    require(
                        it != MihomoConnectProbeFailure.NativeUnavailable &&
                            it != MihomoConnectProbeFailure.InvalidNativeResult,
                    )
                }
            }
            require(success == (failure == null))
            MihomoConnectProbeResult(
                tag = tag,
                success = success,
                latencyMS = latencyMS,
                failure = failure,
            )
        }
    }

    private fun failedBatch(
        tags: List<String>,
        failure: MihomoConnectProbeFailure,
    ): List<MihomoConnectProbeResult> = tags.map { tag ->
        MihomoConnectProbeResult(
            tag = tag,
            success = false,
            latencyMS = 0L,
            failure = failure,
        )
    }
}
