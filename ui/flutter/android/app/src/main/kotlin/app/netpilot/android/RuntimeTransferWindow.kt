package app.netpilot.android

import app.netpilot.contract.v1.RuntimeTransferObservation
import app.netpilot.contract.v1.RuntimeTransferWindow as TransferWindowMessage
import java.util.Collections
import org.json.JSONArray
import org.json.JSONObject

/** Adapter-stream counters only. Neither file goodput nor application completion. */
internal data class RuntimeTransferWindow(
    val sequence: Long,
    val startedUnixNS: Long,
    val observedUnixNS: Long,
    val elapsedNS: Long,
    val uploadStartBytes: Long,
    val uploadEndBytes: Long,
    val downloadStartBytes: Long,
    val downloadEndBytes: Long,
    val terminal: Boolean,
)

internal data class RuntimeTransferCapture(
    val windows: List<RuntimeTransferWindow> = emptyList(),
    val issueCode: String = "",
)

internal fun RuntimeConnectionSnapshot.runtimeTransferObservation(): RuntimeTransferObservation? {
    val binding = routeAttemptBinding ?: return null
    if (routeAttemptBindingIssue.isNotEmpty() || transferWindowIssue.isNotEmpty() || transferWindows.isEmpty()) return null
    return RuntimeTransferObservation.newBuilder()
        .setNativeOwnerEpoch(binding.nativeOwnerEpoch)
        .setAttemptId(binding.attemptID)
        .addAllWindows(transferWindows.map { window ->
            TransferWindowMessage.newBuilder()
                .setSequence(window.sequence).setStartedUnixNs(window.startedUnixNS).setObservedUnixNs(window.observedUnixNS)
                .setElapsedNs(window.elapsedNS).setUploadStartBytes(window.uploadStartBytes).setUploadEndBytes(window.uploadEndBytes)
                .setDownloadStartBytes(window.downloadStartBytes).setDownloadEndBytes(window.downloadEndBytes)
                .setTerminal(window.terminal).build()
        }).build()
}

/** A malformed optional sample cannot hide ordinary connection lifecycle facts. */
internal fun parseRuntimeTransferWindows(connection: JSONObject, closed: Boolean): RuntimeTransferCapture {
    if (!connection.has("transferWindows")) return RuntimeTransferCapture()
    return try {
        val array = connection.get("transferWindows") as? JSONArray ?: error("not an array")
        require(array.length() in 1..8)
        val upload = connection.exactTransferInteger("upload")
        val download = connection.exactTransferInteger("download")
        require(upload >= 0L && download >= 0L)
        val windows = (0 until array.length()).map { index ->
            val item = array.get(index) as? JSONObject ?: error("not a window")
            val keys = item.keys().asSequence().toSet()
            require(keys.containsAll(TRANSFER_REQUIRED_KEYS) && keys.all { it in TRANSFER_REQUIRED_KEYS || it == "terminal" })
            RuntimeTransferWindow(
                sequence = item.exactTransferInteger("sequence"),
                startedUnixNS = item.exactTransferInteger("startedUnixNs"),
                observedUnixNS = item.exactTransferInteger("observedUnixNs"),
                elapsedNS = item.exactTransferInteger("elapsedNs"),
                uploadStartBytes = item.exactTransferInteger("uploadStartBytes"),
                uploadEndBytes = item.exactTransferInteger("uploadEndBytes"),
                downloadStartBytes = item.exactTransferInteger("downloadStartBytes"),
                downloadEndBytes = item.exactTransferInteger("downloadEndBytes"),
                terminal = if (item.has("terminal")) item.get("terminal") as? Boolean ?: error("not boolean") else false,
            ).also { window ->
                require(window.sequence > 0L && window.startedUnixNS > 0L && window.observedUnixNS > window.startedUnixNS && window.elapsedNS > 0L)
                require(window.uploadStartBytes in 0..window.uploadEndBytes && window.uploadEndBytes <= upload)
                require(window.downloadStartBytes in 0..window.downloadEndBytes && window.downloadEndBytes <= download)
                require(!window.terminal || closed && index == array.length() - 1)
            }
        }
        require(windows.zipWithNext().all { (before, after) ->
            before.sequence != Long.MAX_VALUE && after.sequence == before.sequence + 1L &&
                before.observedUnixNS == after.startedUnixNS &&
                before.uploadEndBytes == after.uploadStartBytes && before.downloadEndBytes == after.downloadStartBytes
        })
        RuntimeTransferCapture(Collections.unmodifiableList(windows))
    } catch (_: Exception) {
        // Fixed code only; never include the raw record, target or other JSON fields.
        RuntimeTransferCapture(issueCode = "invalid_transfer_windows")
    }
}

private fun JSONObject.exactTransferInteger(key: String): Long = when (val value = get(key)) {
    is Long -> value
    is Int -> value.toLong()
    else -> error("not an exact signed integer")
}

private val TRANSFER_REQUIRED_KEYS = setOf(
    "sequence", "startedUnixNs", "observedUnixNs", "elapsedNs", "uploadStartBytes", "uploadEndBytes",
    "downloadStartBytes", "downloadEndBytes",
)
