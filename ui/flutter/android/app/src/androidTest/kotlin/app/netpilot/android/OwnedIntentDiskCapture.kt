package app.netpilot.android

import android.os.FileObserver
import java.io.File
import java.security.MessageDigest

/** The original grant observer, shared without a producer callback, sleep, ACK or write. */
internal class OwnedIntentDiskCapture(private val file: File) : FileObserver(file.parentFile!!.path, FileObserver.MOVED_TO) {
    private val lock = Any()
    private val rows = linkedMapOf<String, ByteArray>()
    private var error = false
    private var stopped = false
    override fun onEvent(event: Int, path: String?) {
        if (path != file.name || event and FileObserver.MOVED_TO == 0) return
        runCatching {
            check(file.isFile && file.length() in 40..(40L * 1024))
            val raw = file.readBytes()
            check(raw.size in 40..40 * 1024)
            val sha = MessageDigest.getInstance("SHA-256").digest(raw)
                .joinToString("") { "%02x".format(it.toInt() and 255) }
            synchronized(lock) {
                if (!stopped && !rows.containsKey(sha)) {
                    check(rows.size < 16)
                    rows[sha] = raw
                }
            }
        }.onFailure { synchronized(lock) { error = true } }
    }
    fun containsCurrentBytes(): Boolean = runCatching {
        check(file.isFile && file.length() in 40..(40L * 1024))
        val raw = file.readBytes()
        val sha = MessageDigest.getInstance("SHA-256").digest(raw)
            .joinToString("") { "%02x".format(it.toInt() and 255) }
        synchronized(lock) { !error && rows.containsKey(sha) }
    }.getOrDefault(false)
    fun finish(): List<Pair<String, ByteArray>> {
        stopWatching()
        return synchronized(lock) {
            stopped = true
            rows.map { it.key to it.value.copyOf() }
        }
    }
    fun failureObserved(): Boolean = synchronized(lock) { error }
}
