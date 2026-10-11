package app.netpilot.android

import android.app.Activity
import android.content.Intent
import android.os.Bundle
import android.widget.Toast

internal const val ANDROID_SHORTCUT_TOGGLE_ACTION = "app.netpilot.android.shortcut.TOGGLE_VPN"

internal fun submitAndroidShortcutToggle(
    submit: (() -> AndroidQuickSettingsTileToggleResult, (Result<AndroidQuickSettingsTileToggleResult>) -> Unit) -> Boolean,
    snapshot: () -> AndroidQuickSettingsTileActionSnapshot,
    toggle: (AndroidQuickSettingsTileActionSnapshot) -> AndroidQuickSettingsTileToggleResult,
    complete: (openApp: Boolean) -> Unit,
): Boolean = submit({ toggle(snapshot()) }) { result ->
    complete(result.isFailure || result.getOrNull() is AndroidQuickSettingsTileToggleResult.OpenApp)
}

/** Isolates the launcher's CLEAR_TASK flag from the live Flutter task. */
class AndroidShortcutActivity : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        if (savedInstanceState == null) {
            if (intent.action == ANDROID_SHORTCUT_TOGGLE_ACTION) {
                toggleVpn()
                return
            }
            AndroidLaunchHandoff.Shortcut.fromAction(intent.action)?.let { shortcut ->
                openMain(shortcut.action)
            }
        }
        finish()
    }

    private fun toggleVpn() {
        val control = AndroidQuickSettingsTileRuntimeControl(applicationContext)
        val accepted = submitAndroidShortcutToggle(
            AndroidQuickSettingsTileProcessRuntime::submitToggle, control::snapshot, control::toggle,
        ) { needsApp ->
            runOnUiThread {
                if (isFinishing || isDestroyed) return@runOnUiThread
                if (needsApp) openMain()
                finish()
            }
        }
        if (!accepted) {
            Toast.makeText(this, R.string.quick_settings_tile_busy_message, Toast.LENGTH_SHORT).show()
            finish()
        }
    }

    private fun openMain(action: String? = null) {
        startActivity(Intent(this, MainActivity::class.java).setAction(action).addFlags(
            Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP,
        ))
    }
}
