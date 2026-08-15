package app.netpilot.android

import android.annotation.SuppressLint
import android.content.SharedPreferences
import android.view.MotionEvent
import app.netpilot.contract.v1.UiPointerEventKind

internal class AndroidInputDiagnostics(
    private val prefs: SharedPreferences,
    private val nowMs: () -> Long = { System.currentTimeMillis() },
) {
    // Keep the platform Editor API here; diagnostics intentionally avoids a new KTX runtime edge.
    @SuppressLint("UseKtx")
    fun recordMotionAction(action: Int) {
        val kind = motionActionKind(action) ?: return
        val now = nowMs()
        val countKey = when (kind) {
            POINTER_DOWN -> ANDROID_INPUT_POINTER_DOWN_COUNT
            POINTER_UP -> ANDROID_INPUT_POINTER_UP_COUNT
            else -> ANDROID_INPUT_POINTER_CANCEL_COUNT
        }
        val lastAtKey = when (kind) {
            POINTER_DOWN -> ANDROID_INPUT_LAST_POINTER_DOWN_AT
            POINTER_UP -> ANDROID_INPUT_LAST_POINTER_UP_AT
            else -> ANDROID_INPUT_LAST_POINTER_CANCEL_AT
        }
        prefs.edit()
            .putLong(countKey, prefs.getLong(countKey, 0L) + 1L)
            .putLong(lastAtKey, now)
            .putLong(ANDROID_INPUT_LAST_POINTER_AT, now)
            .putString(ANDROID_INPUT_LAST_POINTER_KIND, kind)
            .apply()
    }

    fun capturePreviousSession(editor: SharedPreferences.Editor, now: Long) {
        val lastInputAt = prefs.getLong(ANDROID_INPUT_LAST_POINTER_AT, 0L)
        editor
            .putLong(
                ANDROID_PREVIOUS_SESSION_INPUT_POINTER_DOWN_COUNT,
                prefs.getLong(ANDROID_INPUT_POINTER_DOWN_COUNT, 0L),
            )
            .putLong(
                ANDROID_PREVIOUS_SESSION_INPUT_POINTER_UP_COUNT,
                prefs.getLong(ANDROID_INPUT_POINTER_UP_COUNT, 0L),
            )
            .putLong(
                ANDROID_PREVIOUS_SESSION_INPUT_POINTER_CANCEL_COUNT,
                prefs.getLong(ANDROID_INPUT_POINTER_CANCEL_COUNT, 0L),
            )
            .putLong(ANDROID_PREVIOUS_SESSION_INPUT_LAST_POINTER_AT, lastInputAt)
            .putString(
                ANDROID_PREVIOUS_SESSION_INPUT_LAST_POINTER_KIND,
                prefs.getString(ANDROID_INPUT_LAST_POINTER_KIND, "") ?: "",
            )
            .putLong(
                ANDROID_PREVIOUS_SESSION_SINCE_LAST_INPUT_MS,
                if (lastInputAt > 0L && now >= lastInputAt) now - lastInputAt else 0L,
            )
            .putLong(ANDROID_INPUT_POINTER_DOWN_COUNT, 0L)
            .putLong(ANDROID_INPUT_POINTER_UP_COUNT, 0L)
            .putLong(ANDROID_INPUT_POINTER_CANCEL_COUNT, 0L)
            .putLong(ANDROID_INPUT_LAST_POINTER_DOWN_AT, 0L)
            .putLong(ANDROID_INPUT_LAST_POINTER_UP_AT, 0L)
            .putLong(ANDROID_INPUT_LAST_POINTER_CANCEL_AT, 0L)
            .putLong(ANDROID_INPUT_LAST_POINTER_AT, 0L)
            .putString(ANDROID_INPUT_LAST_POINTER_KIND, "")
    }

    fun snapshot(): AndroidInputDiagnosticsSnapshot {
        val now = nowMs()
        val currentAt = prefs.getLong(ANDROID_INPUT_LAST_POINTER_AT, 0L)
        val previousAt = prefs.getLong(ANDROID_PREVIOUS_SESSION_INPUT_LAST_POINTER_AT, 0L)
        return AndroidInputDiagnosticsSnapshot(
            current = AndroidPointerInputSnapshot(
                pointerDownCount = prefs.getLong(ANDROID_INPUT_POINTER_DOWN_COUNT, 0L)
                    .coerceAtLeast(0),
                pointerUpCount = prefs.getLong(ANDROID_INPUT_POINTER_UP_COUNT, 0L)
                    .coerceAtLeast(0),
                pointerCancelCount = prefs.getLong(ANDROID_INPUT_POINTER_CANCEL_COUNT, 0L)
                    .coerceAtLeast(0),
                lastPointerDownUnixMs = prefs.positiveLong(ANDROID_INPUT_LAST_POINTER_DOWN_AT),
                lastPointerUpUnixMs = prefs.positiveLong(ANDROID_INPUT_LAST_POINTER_UP_AT),
                lastPointerCancelUnixMs = prefs.positiveLong(ANDROID_INPUT_LAST_POINTER_CANCEL_AT),
                lastPointerUnixMs = currentAt.takeIf { it > 0 },
                lastPointerKind = prefs.getString(ANDROID_INPUT_LAST_POINTER_KIND, "")
                    .toPointerEventKind(),
                lastPointerAgeMs = currentAt.takeIf { it > 0 }
                    ?.let { (now - it).coerceAtLeast(0) },
            ),
            previous = AndroidPointerInputSnapshot(
                pointerDownCount =
                    prefs.getLong(ANDROID_PREVIOUS_SESSION_INPUT_POINTER_DOWN_COUNT, 0L)
                        .coerceAtLeast(0),
                pointerUpCount =
                    prefs.getLong(ANDROID_PREVIOUS_SESSION_INPUT_POINTER_UP_COUNT, 0L)
                        .coerceAtLeast(0),
                pointerCancelCount =
                    prefs.getLong(ANDROID_PREVIOUS_SESSION_INPUT_POINTER_CANCEL_COUNT, 0L)
                        .coerceAtLeast(0),
                lastPointerDownUnixMs = null,
                lastPointerUpUnixMs = null,
                lastPointerCancelUnixMs = null,
                lastPointerUnixMs = previousAt.takeIf { it > 0 },
                lastPointerKind = prefs.getString(
                    ANDROID_PREVIOUS_SESSION_INPUT_LAST_POINTER_KIND,
                    "",
                ).toPointerEventKind(),
                lastPointerAgeMs = prefs.getLong(
                    ANDROID_PREVIOUS_SESSION_SINCE_LAST_INPUT_MS,
                    0L,
                ).coerceAtLeast(0).takeIf { previousAt > 0 },
            ),
        )
    }

    companion object {
        private const val POINTER_DOWN = "down"
        private const val POINTER_UP = "up"
        private const val POINTER_CANCEL = "cancel"

        private const val ANDROID_INPUT_POINTER_DOWN_COUNT = "android_input_pointer_down_count"
        private const val ANDROID_INPUT_POINTER_UP_COUNT = "android_input_pointer_up_count"
        private const val ANDROID_INPUT_POINTER_CANCEL_COUNT = "android_input_pointer_cancel_count"
        private const val ANDROID_INPUT_LAST_POINTER_DOWN_AT = "android_input_last_pointer_down_at"
        private const val ANDROID_INPUT_LAST_POINTER_UP_AT = "android_input_last_pointer_up_at"
        private const val ANDROID_INPUT_LAST_POINTER_CANCEL_AT = "android_input_last_pointer_cancel_at"
        private const val ANDROID_INPUT_LAST_POINTER_AT = "android_input_last_pointer_at"
        private const val ANDROID_INPUT_LAST_POINTER_KIND = "android_input_last_pointer_kind"
        private const val ANDROID_PREVIOUS_SESSION_INPUT_POINTER_DOWN_COUNT =
            "android_previous_session_input_pointer_down_count"
        private const val ANDROID_PREVIOUS_SESSION_INPUT_POINTER_UP_COUNT =
            "android_previous_session_input_pointer_up_count"
        private const val ANDROID_PREVIOUS_SESSION_INPUT_POINTER_CANCEL_COUNT =
            "android_previous_session_input_pointer_cancel_count"
        private const val ANDROID_PREVIOUS_SESSION_INPUT_LAST_POINTER_AT =
            "android_previous_session_input_last_pointer_at"
        private const val ANDROID_PREVIOUS_SESSION_INPUT_LAST_POINTER_KIND =
            "android_previous_session_input_last_pointer_kind"
        private const val ANDROID_PREVIOUS_SESSION_SINCE_LAST_INPUT_MS =
            "android_previous_session_since_last_input_ms"

        private fun motionActionKind(action: Int): String? {
            return when (action) {
                MotionEvent.ACTION_DOWN -> POINTER_DOWN
                MotionEvent.ACTION_UP -> POINTER_UP
                MotionEvent.ACTION_CANCEL -> POINTER_CANCEL
                else -> null
            }
        }

        private fun SharedPreferences.positiveLong(key: String): Long? =
            getLong(key, 0L).takeIf { it > 0 }

        private fun String?.toPointerEventKind(): UiPointerEventKind? = when (this) {
            POINTER_DOWN -> UiPointerEventKind.UI_POINTER_EVENT_KIND_DOWN
            POINTER_UP -> UiPointerEventKind.UI_POINTER_EVENT_KIND_UP
            POINTER_CANCEL -> UiPointerEventKind.UI_POINTER_EVENT_KIND_CANCEL
            else -> null
        }
    }
}
