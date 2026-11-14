package app.netpilot.android

import app.netpilot.contract.v1.ProfileSummary
import java.security.MessageDigest
import java.text.Normalizer

internal enum class AndroidAppWidgetAction(val label: Int, val description: Int) {
    Connect(R.string.widget_action_connect, R.string.widget_action_connect_description),
    Disconnect(R.string.widget_action_disconnect, R.string.widget_action_disconnect_description),
    Open(R.string.widget_action_open, R.string.widget_action_open_description),
}

internal data class AndroidAppWidgetPresentation(
    val status: Int = R.string.widget_state_needs_setup,
    val action: AndroidAppWidgetAction = AndroidAppWidgetAction.Open,
    val actionEnabled: Boolean = true,
    val hint: Int = R.string.widget_hint_open,
    val profileName: String? = null,
    val toggleKey: String? = null,
)

/** Widget presentation and stale tap routing over the Quick Settings authority projection. */
internal object AndroidAppWidgetControl {
    fun present(
        snapshot: AndroidQuickSettingsTileActionSnapshot,
        readiness: AndroidQuickSettingsTileStartReadiness,
        profile: Result<ProfileSummary?>,
    ): AndroidAppWidgetPresentation {
        val active = profile.getOrNull()
        val name = active?.sourceName?.let(::safeWidgetProfileName)
        return when (snapshot.phase) {
            AndroidQuickSettingsTilePhase.On -> AndroidAppWidgetPresentation(
                status = R.string.quick_settings_tile_state_on,
                action = AndroidAppWidgetAction.Disconnect,
                profileName = name,
                toggleKey = snapshot.stopTarget!!.value,
            )
            AndroidQuickSettingsTilePhase.Starting -> AndroidAppWidgetPresentation(
                status = R.string.quick_settings_tile_state_starting,
                action = AndroidAppWidgetAction.Connect,
                actionEnabled = false,
                hint = R.string.widget_hint_please_wait,
                profileName = name,
            )
            AndroidQuickSettingsTilePhase.Stopping -> AndroidAppWidgetPresentation(
                status = R.string.quick_settings_tile_state_stopping,
                action = AndroidAppWidgetAction.Disconnect,
                actionEnabled = false,
                hint = R.string.widget_hint_please_wait,
                profileName = name,
            )
            AndroidQuickSettingsTilePhase.Off -> when {
                readiness == AndroidQuickSettingsTileStartReadiness.VpnPermissionRequired ->
                    AndroidAppWidgetPresentation(hint = R.string.widget_hint_vpn_permission)
                readiness == AndroidQuickSettingsTileStartReadiness.NotificationPermissionRequired ->
                    AndroidAppWidgetPresentation(hint = R.string.widget_hint_notification_permission)
                profile.isFailure -> AndroidAppWidgetPresentation()
                active == null -> AndroidAppWidgetPresentation(hint = R.string.widget_hint_profile)
                else -> AndroidAppWidgetPresentation(
                    status = R.string.widget_state_off,
                    action = AndroidAppWidgetAction.Connect,
                    hint = R.string.widget_hint_ready,
                    profileName = name,
                    toggleKey = snapshot.startKey(active),
                )
            }
            AndroidQuickSettingsTilePhase.NeedsAttention -> AndroidAppWidgetPresentation()
        }
    }

    fun click(
        displayedKey: String,
        snapshot: AndroidQuickSettingsTileActionSnapshot,
        activeProfile: () -> ProfileSummary?,
        toggle: (AndroidQuickSettingsTileActionSnapshot, ProfileSummary?) -> AndroidQuickSettingsTileToggleResult,
    ): AndroidQuickSettingsTileToggleResult {
        when (snapshot.phase) {
            AndroidQuickSettingsTilePhase.NeedsAttention -> return AndroidQuickSettingsTileToggleResult.OpenApp(
                AndroidQuickSettingsTileOpenAppReason.NeedsAttention,
            )
            AndroidQuickSettingsTilePhase.On -> if (displayedKey == snapshot.stopTarget!!.value) {
                return toggle(snapshot, null)
            }
            AndroidQuickSettingsTilePhase.Off -> {
                val active = activeProfile() ?: return AndroidQuickSettingsTileToggleResult.OpenApp(
                    AndroidQuickSettingsTileOpenAppReason.NoActiveProfile,
                )
                if (displayedKey == snapshot.startKey(active)) return toggle(snapshot, active)
            }
            else -> Unit
        }
        return AndroidQuickSettingsTileToggleResult.NoChange(snapshot.phase)
    }

    fun finishClick(
        result: AndroidQuickSettingsTileToggleResult,
        refreshAll: (() -> Unit) -> Unit,
        openApp: (AndroidQuickSettingsTileToggleResult.OpenApp) -> Unit,
        finish: () -> Unit,
    ) {
        if (result is AndroidQuickSettingsTileToggleResult.NoChange) {
            // Hold the asynchronous broadcast until the launcher has the current views.
            refreshAll(finish)
            return
        }
        try {
            if (result is AndroidQuickSettingsTileToggleResult.OpenApp) openApp(result)
        } finally {
            finish()
        }
    }

    // Only the digest leaves the process. Old launcher intents also fail this comparison.
    private fun AndroidQuickSettingsTileActionSnapshot.startKey(active: ProfileSummary): String {
        val baseline = checkNotNull(startBaseline)
        val cursor = baseline.expectedTunnel
        val identity = listOf(
            "netpilot-widget-start-v2",
            baseline.hostStateVersion.lineage,
            cursor?.ref?.token.orEmpty(),
            cursor?.ref?.generation?.toString().orEmpty(),
            cursor?.revision?.toString().orEmpty(),
            cursor?.updatedUnixMs?.toString().orEmpty(),
            active.id,
            active.contentSha256,
            active.updatedUnixSeconds.toString(),
        ).joinToString("\u0000")
        val digest = MessageDigest.getInstance("SHA-256").digest(identity.toByteArray(Charsets.UTF_8))
        return "start2:${digest.toLowercaseHex()}"
    }
}

/** Only a plain, bounded catalogue label can leave the app for display on the launcher. */
internal fun safeWidgetProfileName(value: String): String? {
    val label = Normalizer.normalize(value, Normalizer.Form.NFKC).trim()
    if (!WIDGET_LABEL.matches(label) || CREDENTIAL_WORD.containsMatchIn(label) ||
        CREDENTIAL_PREFIX.containsMatchIn(label) ||
        OPAQUE_TOKEN.findAll(label).any { token -> token.value.any(Char::isDigit) }
    ) return null
    if (label.codePointCount(0, label.length) <= WIDGET_LABEL_LIMIT) return label
    return label.substring(0, label.offsetByCodePoints(0, WIDGET_LABEL_LIMIT - 1)).trimEnd() + "…"
}

private const val WIDGET_LABEL_LIMIT = 40
private val WIDGET_LABEL = Regex(
    "[\\p{L}\\p{M}\\p{N}][\\p{L}\\p{M}\\p{N} _'’()·-]*(?:\\.(?i:yml|yaml))?",
)
private val CREDENTIAL_WORD = Regex(
    "(?i)(?:^|[ ('’_-])(?:token|api[ _-]*key|password|passwd|secret|bearer|authorization|credential|jwt)" +
        "(?:$|[ .)'’_0-9-])|口令|密码|令牌|密钥",
)
private val CREDENTIAL_PREFIX = Regex("(?i)\\b(?:sk|pk|ghp|github_pat|xox[baprs])[-_][a-z0-9_-]{12,}")
private val OPAQUE_TOKEN = Regex("(?i)[a-z0-9_-]{20,}")

/** Tracks only successful pushes. The caller serializes reads and writes to the widget host. */
internal class AndroidAppWidgetUpdates {
    private val displayed = mutableMapOf<Int, AndroidAppWidgetPresentation>()

    fun refresh(
        ids: IntArray,
        force: Boolean,
        read: () -> AndroidAppWidgetPresentation,
        push: (Int, AndroidAppWidgetPresentation) -> Boolean,
    ) {
        if (ids.isEmpty()) return
        val presentation = read()
        for (id in ids) {
            if ((force || displayed[id] != presentation) && push(id, presentation)) {
                displayed[id] = presentation
            }
        }
    }

    fun forget(ids: IntArray) = ids.forEach { displayed.remove(it) }
}
