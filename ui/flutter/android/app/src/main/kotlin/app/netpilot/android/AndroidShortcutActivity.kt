package app.netpilot.android

import android.app.Activity
import android.content.Intent
import android.os.Bundle

/** Isolates the launcher's CLEAR_TASK flag from the live Flutter task. */
class AndroidShortcutActivity : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        if (savedInstanceState == null) {
            AndroidLaunchHandoff.Shortcut.fromAction(intent.action)?.let { shortcut ->
                startActivity(
                    Intent(this, MainActivity::class.java)
                        .setAction(shortcut.action)
                        .addFlags(
                            Intent.FLAG_ACTIVITY_NEW_TASK or
                                Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP,
                        ),
                )
            }
        }
        finish()
    }
}
