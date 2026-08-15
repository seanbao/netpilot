package app.netpilot.android

import android.util.Log

internal object NetpilotLog {
    private const val ERROR = 0
    private const val INFO = 1
    private const val DEBUG = 2

    @Volatile
    private var level = ERROR

    fun setLevel(value: String?) {
        level = when (value?.trim()?.lowercase()) {
            "debug" -> DEBUG
            "info" -> INFO
            else -> ERROR
        }
    }

    fun d(tag: String, message: String) {
        if (level >= DEBUG) {
            Log.d(tag, sanitizeNetpilotLogText(message))
        }
    }

    fun i(tag: String, message: String) {
        if (level >= INFO) {
            Log.i(tag, sanitizeNetpilotLogText(message))
        }
    }

    /** Always-on, sanitized metadata used to attribute Android framework lifecycle callbacks. */
    fun audit(tag: String, message: String) {
        Log.i(tag, sanitizeNetpilotLogText(message))
    }

    fun w(tag: String, message: String, error: Throwable? = null) {
        if (level >= INFO) {
            if (error == null) {
                Log.w(tag, sanitizeNetpilotLogText(message))
            } else {
                Log.w(
                    tag,
                    sanitizeNetpilotLogText(
                        "$message\n${Log.getStackTraceString(error)}",
                    ),
                )
            }
        }
    }

    fun e(tag: String, message: String, error: Throwable? = null) {
        if (error == null) {
            Log.e(tag, sanitizeNetpilotLogText(message))
        } else {
            Log.e(
                tag,
                sanitizeNetpilotLogText(
                    "$message\n${Log.getStackTraceString(error)}",
                ),
            )
        }
    }
}

internal fun sanitizeNetpilotLogText(value: String): String = redactHttpUrlSecrets(value)
