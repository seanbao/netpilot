package app.netpilot.android

import android.content.Context
import io.flutter.plugin.common.BasicMessageChannel
import io.flutter.plugin.common.BinaryMessenger
import io.flutter.plugin.common.StandardMessageCodec
import java.util.concurrent.atomic.AtomicBoolean

/** On-demand Android presentation reads. Control-V1 remains the authority for scope and selection. */
internal object AndroidInspections {
    private const val CHANNEL = "netpilot/android-inspections"
    private val probing = AtomicBoolean()

    fun register(messenger: BinaryMessenger, context: Context): AutoCloseable {
        val apps = AndroidInstalledAppsProvider.production(context)
        val queue = messenger.makeBackgroundTaskQueue(BinaryMessenger.TaskQueueOptions().setIsSerial(false))
        val channel = BasicMessageChannel(messenger, CHANNEL, StandardMessageCodec.INSTANCE, queue)
        channel.setMessageHandler { message, reply ->
            val result = runCatching {
                val request = message as? List<*> ?: return@runCatching null
                when (request.firstOrNull()) {
                    "installedAppKinds" -> if (request.size == 1) apps.installedAppKinds() else null
                    "probeSelectorGroup" -> probeSelectorGroup(request)
                    else -> null
                }
            }.getOrNull()
            reply.reply(result)
        }
        return AutoCloseable { channel.setMessageHandler(null) }
    }

    private fun probeSelectorGroup(request: List<*>): Map<String, Int?>? {
        if (request.size != 7) return null
        val profile = request[1] as? String ?: return null
        val groupName = request[2] as? String ?: return null
        val ownerEpoch = request[3] as? String ?: return null
        val url = request[4] as? String ?: return null
        val timeout = (request[5] as? Int)?.takeIf { it in 1000..30_000 } ?: return null
        val expected = request[6] as? String ?: return null
        if (profile.isBlank() || groupName.isBlank() || ownerEpoch.isBlank()) return null
        val target = parseProbeTargetURL(url.ifBlank { DEFAULT_PATH_PROBE_URL }) ?: return null
        if (!probing.compareAndSet(false, true)) return null
        try {
            // Use the same durable/native authority and controller secret as OP202. OP167
            // provides the exact selector roster, including subscription-provided members.
            val access = AndroidPathProbeRuntimeAuthority.access()
            val session = access.sessionRef ?: return null
            if (access.vpnStatus != "running" || access.defaultProfileID != profile) return null
            val selectors = AndroidVpnProcessController.readLiveSelectorGroups(profile)
            if (!selectors.tunnelRunning || selectors.ownerEpoch != ownerEpoch) return null
            val group = selectors.groupsList.singleOrNull { it.groupName == groupName } ?: return null
            val members = group.effectiveMembersList
            // OP167 truncates larger rosters to 512. Keep controller fan-out bounded.
            if (members.isEmpty() || members.size >= 512) return null
            val delays = MihomoDelayProbeClient().probeGroup(
                MihomoDelayProbeRequest(
                    clashPort = access.clashPort,
                    tag = groupName,
                    targetURL = target.url,
                    timeoutMS = timeout,
                    expected = expectedStatusForURL(target.url, expected),
                    controllerSecret = AndroidMihomoControllerSecrets.secretFor(session),
                ),
            ) ?: return null
            val current = AndroidVpnProcessController.readLiveSelectorGroups(profile)
            val currentGroup = current.groupsList.singleOrNull { it.groupName == groupName } ?: return null
            if (!current.tunnelRunning || current.ownerEpoch != ownerEpoch ||
                current.proxyRevision != selectors.proxyRevision ||
                currentGroup.effectiveMembersList != members || currentGroup.now != group.now ||
                AndroidPathProbeRuntimeAuthority.access() != access
            ) return null
            return members.associateWith { delays[it] }
        } finally {
            probing.set(false)
        }
    }
}
