package app.netpilot.android

import org.json.JSONException
import org.json.JSONObject
import java.io.IOException
import java.io.InputStream
import java.net.HttpURLConnection
import java.net.Proxy
import java.net.URL
import java.net.URLEncoder
import java.nio.charset.StandardCharsets

internal data class MihomoDelayProbeRequest(
    val clashPort: Int,
    val tag: String,
    val targetURL: String,
    val timeoutMS: Int,
    val expected: String,
    val controllerSecret: String,
) {
    override fun toString(): String =
        "MihomoDelayProbeRequest(clashPort=$clashPort, tag=$tag, targetURL=[redacted], " +
            "timeoutMS=$timeoutMS, expected=$expected, controllerSecret=[redacted])"
}

internal data class MihomoDelayProbeResult(
    val success: Boolean,
    val latencyMS: Long = 0,
    val statusCode: Int = 0,
    val elapsedMS: Long = 0,
    val failureReason: String = "",
)

internal class MihomoDelayProbeClient(
    private val openConnection: (URL) -> HttpURLConnection = { url ->
        url.openConnection(Proxy.NO_PROXY) as HttpURLConnection
    },
    private val nowMs: () -> Long = { System.currentTimeMillis() },
) {
    fun probe(request: MihomoDelayProbeRequest): MihomoDelayProbeResult {
        val tag = request.tag.trim()
        if (tag.isBlank()) {
            return MihomoDelayProbeResult(success = false, failureReason = "empty path tag")
        }
        if (!CONTROLLER_SECRET_PATTERN.matches(request.controllerSecret)) {
            return MihomoDelayProbeResult(
                success = false,
                failureReason = "controller authorization unavailable",
            )
        }
        val started = nowMs()
        var connection: HttpURLConnection? = null
        return try {
            connection = openConnection(URL(delayEndpoint(request.copy(tag = tag))))
            connection.connectTimeout = request.timeoutMS
            connection.readTimeout = request.timeoutMS
            connection.instanceFollowRedirects = false
            connection.requestMethod = "GET"
            connection.setRequestProperty(
                "Authorization",
                "Bearer ${request.controllerSecret}",
            )
            val responseCode = connection.responseCode
            val body = if (responseCode in 200..299) {
                readBody(connection.inputStream, MAX_PATH_RESPONSE_CHARS)
            } else {
                connection.errorStream?.let { readBody(it, MAX_PATH_RESPONSE_CHARS) }.orEmpty()
            }
            if (responseCode in 200..299) {
                val delay = parseDelayMS(body)
                if (delay == null) {
                    MihomoDelayProbeResult(
                        success = false,
                        latencyMS = -1,
                        statusCode = responseCode,
                        elapsedMS = nowMs() - started,
                        failureReason = "missing delay",
                    )
                } else {
                    MihomoDelayProbeResult(
                        success = true,
                        latencyMS = delay,
                        statusCode = responseCode,
                        elapsedMS = nowMs() - started,
                    )
                }
            } else {
                MihomoDelayProbeResult(
                    success = false,
                    statusCode = responseCode,
                    elapsedMS = nowMs() - started,
                    failureReason = delayProbeFailureMessage(responseCode, body),
                )
            }
        } catch (error: Throwable) {
            MihomoDelayProbeResult(
                success = false,
                elapsedMS = nowMs() - started,
                failureReason = error.message ?: error.javaClass.simpleName,
            )
        } finally {
            connection?.disconnect()
        }
    }

    /** Uses the same authenticated delay controller for all members of a live selector. */
    fun probeGroup(request: MihomoDelayProbeRequest): Map<String, Int>? {
        if (!CONTROLLER_SECRET_PATTERN.matches(request.controllerSecret)) return null
        var connection: HttpURLConnection? = null
        return try {
            connection = openConnection(URL(delayEndpoint(request, "group") + "&selector-only=true"))
            connection.connectTimeout = 2000
            // The selector admits several waves within a 30-second batch deadline.
            connection.readTimeout = 30_000 + 1_500
            connection.instanceFollowRedirects = false
            connection.requestMethod = "GET"
            connection.setRequestProperty("Authorization", "Bearer ${request.controllerSecret}")
            when (connection.responseCode) {
                HttpURLConnection.HTTP_OK -> {
                    val body = JSONObject(readBody(connection.inputStream, MAX_GROUP_RESPONSE_CHARS))
                    if (body.length() > MAX_GROUP_MEMBERS) return null
                    buildMap {
                        for (key in body.keys()) {
                            val delay = body.opt(key) as? Int ?: return null
                            if (delay !in 0..65535) return null
                            if (delay > 0) put(key, delay)
                        }
                    }
                }
                HttpURLConnection.HTTP_GATEWAY_TIMEOUT -> emptyMap()
                else -> null
            }
        } catch (_: IOException) {
            null
        } catch (_: JSONException) {
            null
        } finally {
            connection?.disconnect()
        }
    }

    fun delayEndpoint(request: MihomoDelayProbeRequest): String =
        delayEndpoint(request.copy(tag = request.tag.trim()), "proxies")

    private fun delayEndpoint(request: MihomoDelayProbeRequest, collection: String): String {
        return "http://127.0.0.1:${request.clashPort}/$collection/${urlEncode(request.tag)}/delay" +
            "?url=${urlEncode(request.targetURL)}" +
            "&timeout=${request.timeoutMS}" +
            "&expected=${urlEncode(request.expected)}"
    }

    private fun parseDelayMS(body: String): Long? {
        val delay = runCatching { JSONObject(body).optLong("delay", -1) }.getOrDefault(-1)
        return delay.takeIf { it >= 0 }
    }

    private fun readBody(input: InputStream, limit: Int): String = input.bufferedReader().use { reader ->
        val output = StringBuilder()
        val buffer = CharArray(4096)
        while (true) {
            val count = reader.read(buffer, 0, minOf(buffer.size, limit - output.length + 1))
            if (count < 0) break
            if (count > limit - output.length) throw IOException("delay response exceeds its size limit")
            output.append(buffer, 0, count)
        }
        output.toString()
    }

    private companion object {
        val CONTROLLER_SECRET_PATTERN = Regex("[0-9a-f]{64}")
        const val MAX_PATH_RESPONSE_CHARS = 16 * 1024
        const val MAX_GROUP_RESPONSE_CHARS = 1024 * 1024
        const val MAX_GROUP_MEMBERS = 512
    }
}

private fun urlEncode(value: String): String {
    return URLEncoder.encode(value, StandardCharsets.UTF_8.toString())
        .replace("+", "%20")
}

internal fun delayProbeFailureMessage(responseCode: Int, body: String): String {
    val trimmed = body.trim()
    val parsed = runCatching { JSONObject(trimmed) }.getOrNull()
    val message = parsed?.optString("message")?.trim().orEmpty()
    val detail = message.ifBlank { parsed?.optString("error")?.trim().orEmpty() }
    if (detail.equals("An error occurred in the delay test", ignoreCase = true)) {
        return "probe URL unreachable through this path"
    }
    if (detail.isNotBlank()) {
        return detail.take(240)
    }
    if (trimmed.isNotBlank()) {
        return trimmed.take(240)
    }
    return if (responseCode == HttpURLConnection.HTTP_UNAVAILABLE) {
        "probe URL unreachable through this path"
    } else {
        "http $responseCode"
    }
}
