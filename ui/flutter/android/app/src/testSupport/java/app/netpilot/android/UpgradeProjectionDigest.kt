package app.netpilot.android

import java.security.MessageDigest
import org.json.JSONObject

/** Test-only. Hash the original inline business bytes for both generations.
 * Keep JSON numbers, escaping and order intact. Re-serializing a JSONObject can
 * silently round unsigned counters or change escaped profile content. */
internal object UpgradeProjectionDigest {
    private const val INDEX = "runtime_target_evidence_index"
    private const val LEARNING = "runtime_target_learning"
    private const val CACHE = "runtime_scoped_target_cache"
    private const val ENTRIES = "\"Entries\":null"
    private val validDigest = Regex("[0-9a-f]{64}")

    fun sha256(raw: ByteArray, state: JSONObject, readRow: (String) -> ByteArray): String {
        val digest = MessageDigest.getInstance("SHA-256")
        if (!state.has(INDEX)) return hex(digest.digest(raw))

        val text = String(raw, Charsets.UTF_8)
        val suffix = text.lastIndexOf(",\"$INDEX\":")
        val cache = state.optJSONObject(CACHE)
        val index = state.getJSONObject(INDEX)
        check(index.keys().asSequence().all { it == "active" || it == "saved" || it == "recent" })
        check(index.has("active") && index.has("saved"))
        var from = 0
        check(suffix > 0 && text.endsWith("}}"))
        fun feed(value: String) = digest.update(value.toByteArray(Charsets.UTF_8))
        fun feedRows(name: String) {
            if (index.isNull(name)) {
                feed("null")
                return
            }
            val keys = index.getJSONArray(name)
            check(keys.length() <= 256)
            feed("[")
            for (i in 0 until keys.length()) {
                val key = keys.getString(i)
                check(validDigest.matches(key))
                val bytes = readRow(key)
                try {
                    check(hex(MessageDigest.getInstance("SHA-256").digest(bytes)) == "sha256:$key")
                    if (i > 0) feed(",")
                    digest.update(bytes)
                } finally {
                    bytes.fill(0)
                }
            }
            feed("]")
        }
        fun cacheList(owner: JSONObject, name: String) {
            check(owner.has("Entries") && owner.isNull("Entries"))
            val slot = text.indexOf(ENTRIES, from)
            check(slot in from until suffix)
            feed(text.substring(from, slot + ENTRIES.length - 4))
            from = slot + ENTRIES.length
            feedRows(name)
        }
        if (cache != null) {
            val begin = text.indexOf("\"$CACHE\":{")
            check(begin in 0 until suffix)
            feed(text.substring(0, begin))
            from = begin
            cacheList(cache, "active")
            if (cache.isNull("Saved")) check(index.isNull("saved")) else cacheList(cache.getJSONObject("Saved"), "saved")
        } else {
            check(index.isNull("active") && index.isNull("saved"))
        }
        if (index.has("recent")) {
            val ledger = state.getJSONObject(LEARNING)
            check(!ledger.has("recent_events") && index.getJSONArray("recent").length() in 1..256)
            val marker = "\"$LEARNING\":"
            val begin = text.indexOf(marker, from)
            check(begin in from until suffix)
            val end = objectEnd(text, begin + marker.length, suffix)
            feed(text.substring(from, end))
            feed(",\"recent_events\":")
            feedRows("recent")
            from = end
        }
        feed(text.substring(from, suffix))
        feed("}")
        return hex(digest.digest())
    }

    // The Go codec omits recent_events when empty and writes it last.
    // Nested objects and literal braces inside JSON strings must be skipped.
    private fun objectEnd(text: String, start: Int, limit: Int): Int {
        check(text[start] == '{')
        var depth = 0
        var quoted = false
        var escaped = false
        for (i in start until limit) {
            val c = text[i]
            when {
                escaped -> escaped = false
                quoted && c == '\\' -> escaped = true
                c == '"' -> quoted = !quoted
                !quoted && c == '{' -> depth++
                !quoted && c == '}' -> if (--depth == 0) return i
            }
        }
        error("Incomplete business projection")
    }

    private fun hex(bytes: ByteArray) = "sha256:" + bytes.joinToString("") { "%02x".format(it.toInt() and 255) }
}
