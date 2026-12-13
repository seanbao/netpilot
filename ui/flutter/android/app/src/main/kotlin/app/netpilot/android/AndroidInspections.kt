package app.netpilot.android

import android.content.Context
import app.netpilot.contract.v1.ReadLiveSelectorGroupsResponse
import io.flutter.plugin.common.BasicMessageChannel
import io.flutter.plugin.common.BinaryMessenger
import io.flutter.plugin.common.StandardMessageCodec
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicBoolean

internal data class AndroidLiveConnectionRequest(
    val profileID: String,
    val session: AndroidTunnelSessionRef,
    val revision: Long,
    val artifactSHA256: String,
)

internal data class AndroidLiveConnectionOwner(val uid: Int, val packageName: String?)

internal data class AndroidLiveConnectionTelemetry(
    val producerEpoch: String,
    val capturedMs: Long,
    val upload: Long,
    val download: Long,
    val sessionUpload: Long,
    val sessionDownload: Long,
    val owners: Map<String, AndroidLiveConnectionOwner>,
    val activeCount: Int? = null,
)

/** On-demand Android presentation reads. Control-V1 remains the authority for scope and selection. */
internal object AndroidInspections {
    private const val CHANNEL = "netpilot/android-inspections"
    private val probing = AtomicBoolean()
    private val closing = ConcurrentHashMap<String, Boolean>() // true for a bulk close
    private val observationIdPattern = Regex("connection-[0-9a-f]{64}")
    private val producerEpochPattern = Regex("rm1:[0-9a-f]{32}:[1-9][0-9]{0,18}")

    fun register(messenger: BinaryMessenger, context: Context): AutoCloseable {
        // Creating the process provider registers a package receiver. First access belongs
        // to an inspection worker, never Flutter's main-thread channel registration.
        val apps by lazy { AndroidInstalledAppsProvider.production(context) }
        val owners by lazy { AndroidSystemConnectionOwnerProvider(context.applicationContext) }
        val icons by lazy { AndroidLauncherIcons(context, apps.iconCache) }
        val lanProxy by lazy { AndroidLanProxySharing.controller(context) }
        fun lanRequest(request: List<*>): Map<String, Any?>? = when (request.firstOrNull()) {
            "lanProxyStatus" -> if (request.size == 1) lanProxy.status().toWire() else null
            "setLanProxySharing" -> (request.getOrNull(1) as? Boolean)?.takeIf { request.size == 2 }
                ?.let { lanProxy.setEnabled(it).toWire() }
            else -> null
        }
        // FIFO delivery keeps a reconciliation read or explicit stop behind a timed-out write.
        val lanChannel = BasicMessageChannel(
            messenger, "netpilot/android-lan-sharing", StandardMessageCodec.INSTANCE, messenger.makeBackgroundTaskQueue(),
        )
        lanChannel.setMessageHandler { message, reply ->
            reply.reply(runCatching { (message as? List<*>)?.let(::lanRequest) }.getOrNull())
        }
        val queue = messenger.makeBackgroundTaskQueue(BinaryMessenger.TaskQueueOptions().setIsSerial(false))
        val channel = BasicMessageChannel(messenger, CHANNEL, StandardMessageCodec.INSTANCE, queue)
        channel.setMessageHandler { message, reply ->
            val result = runCatching {
                val request = message as? List<*> ?: return@runCatching null
                when (request.firstOrNull()) {
                    "clearInstalledAppCaches" -> if (request.size == 2 && request[1] is Boolean) {
                        if (request[1] == true) apps.clearCaches() else AndroidInstalledAppsProvider.trimIconCaches()
                        true
                    } else null
                    "installedAppKinds" -> if (request.size == 1) apps.installedAppKinds() else null
                    "packageForUid" -> if (request.size == 2) {
                        val uid = request[1] as? Int ?: return@runCatching null
                        // A shared UID may expose only one package to Android's visibility filter.
                        if (uid > 0) owners.packageNamesForUid(uid).singleOrNull() else null
                    } else null
                    "installedAppLabel" -> if (request.size == 2) {
                        (request[1] as? String)?.let(apps::launcherLabel)
                    } else null
                    "installedAppIcon" -> if (request.size == 3) {
                        val name = request[1] as? String ?: return@runCatching null
                        val uid = request[2]?.let { it as? Int ?: return@runCatching null }
                        icons.load(name, uid)
                    } else null
                    "subscriptionQuota", "clearSubscriptionQuota" -> if (request.size == 3) {
                        val profile = request[1] as? String ?: return@runCatching null
                        val source = request[2] as? String ?: return@runCatching null
                        if (request.first() == "clearSubscriptionQuota") {
                            AndroidSubscriptionQuotaSession.process.clear(profile, source)
                            null
                        } else AndroidSubscriptionQuotaSession.process.read(profile, source)?.wire()
                    } else null
                    "probeSelectorGroup" -> probeSelectorGroup(request)
                    "selectorProbeNetwork" -> if (request.size == 1) selectorProbeNetwork() else null
                    "liveConnectionTelemetry" -> {
                        if (request.size !in 6..7) return@runCatching null
                        val owner = liveConnectionOwner(request) ?: return@runCatching null
                        val epoch = request.getOrNull(6) as? String ?: ""
                        AndroidVpnProcessController.readLiveConnectionTelemetry(owner, epoch) { liveConnectionTelemetry(apps, it) }
                    }
                    "closeConnection" -> closeConnection(request).wireValue
                    "closeAllConnections" -> closeAllConnections(request)
                    "vpnLockdownEnabled" -> if (request.size == 1) {
                        AndroidVpnProcessController.activeService?.lockdownEnabled()
                    } else null
                    "stallHints" -> if (request.size == 1) AndroidStallHints.enabled(context) else null
                    "setStallHints" -> if (request.size == 2) {
                        val enabled = request[1] as? Boolean ?: return@runCatching null
                        AndroidStallHints.setEnabled(context, enabled)
                    } else null
                    "notificationLiveSpeed" -> if (request.size == 1) {
                        AndroidVpnNotificationSpeedPreference.enabled(context)
                    } else null
                    "setNotificationLiveSpeed" -> if (request.size == 2) {
                        val enabled = request[1] as? Boolean ?: return@runCatching null
                        AndroidVpnNotificationSpeedPreference.setEnabled(context, enabled)
                    } else null
                    "lanProxyStatus", "setLanProxySharing" -> lanRequest(request)
                    else -> null
                }
            }.getOrNull()
            reply.reply(result)
        }
        return AutoCloseable {
            lanChannel.setMessageHandler(null)
            channel.setMessageHandler(null)
        }
    }

    private fun liveConnectionOwner(request: List<*>): AndroidLiveConnectionRequest? {
        val profile = request[1] as? String ?: return null
        val session = request[2] as? String ?: return null
        val generation = (request[3] as? Number)?.toLong() ?: return null
        val revision = (request[4] as? Number)?.toLong() ?: return null
        val artifact = request[5] as? String ?: return null
        return AndroidLiveConnectionRequest(profile, AndroidTunnelSessionRef(session, generation), revision, artifact)
    }

    private fun closeConnection(request: List<*>): AndroidConnectionCloseResult {
        val failed = AndroidConnectionCloseResult.Failed
        if (request.size != 8) return failed
        val owner = liveConnectionOwner(request) ?: return failed
        val epoch = (request[6] as? String)?.takeIf(producerEpochPattern::matches) ?: return failed
        val observationId = (request[7] as? String)?.takeIf(observationIdPattern::matches) ?: return failed
        if (closing.putIfAbsent(epoch, false) != null) return failed
        try {
            val access = AndroidPathProbeRuntimeAuthority.access()
            val artifact = access.artifactOwner ?: return failed
            if (access.vpnStatus != "running" || access.defaultProfileID != owner.profileID ||
                artifact.sessionCursor.ref != owner.session || artifact.sessionCursor.revision != owner.revision ||
                artifact.artifact.configSHA256 != owner.artifactSHA256
            ) return failed
            val secret = AndroidMihomoControllerSecrets.secretFor(owner.session)
            // Resolve the scoped Core observation to the current monitor's active tracker in memory.
            val id = AndroidVpnProcessController.resolveLiveConnectionId(owner, epoch, observationId) ?: return failed
            return MihomoConnectionsSnapshotClient(access.clashPort, secret).closeConnection(id)
        } finally {
            closing.remove(epoch)
        }
    }

    private fun closeAllConnections(request: List<*>): Map<String, Any> {
        val failed = AndroidCloseAllConnectionsResult.Error.toWire()
        if (request.size != 2) return failed
        val epoch = (request[1] as? String)?.takeIf(producerEpochPattern::matches) ?: return failed
        when (closing.putIfAbsent(epoch, true)) {
            true -> return mapOf("status" to "partial") // The original call still owns the counts.
            false -> return failed
            null -> Unit
        }
        try {
            val access = AndroidPathProbeRuntimeAuthority.access()
            val artifact = access.artifactOwner ?: return failed
            if (access.vpnStatus != "running") return failed
            val cursor = artifact.sessionCursor
            val owner = AndroidLiveConnectionRequest(access.defaultProfileID, cursor.ref, cursor.revision,
                artifact.artifact.configSHA256)
            return AndroidVpnProcessController.closeAllConnections(owner, epoch).toWire()
        } catch (_: Exception) {
            return failed
        } finally {
            closing.remove(epoch)
        }
    }

    private fun liveConnectionTelemetry(apps: AndroidInstalledAppsProvider, snapshot: AndroidLiveConnectionTelemetry): Map<String, Any> {
        val owners = snapshot.owners.mapValues { (_, owner) ->
            val name = owner.packageName.orEmpty()
            val label = runCatching { apps.appLabelForPackage(name, owner.uid) }.getOrNull().orEmpty()
            listOf(owner.uid, name, label)
        }
        return mapOf(
            "producerEpoch" to snapshot.producerEpoch,
            "capturedMs" to snapshot.capturedMs,
            "hasTraffic" to (snapshot.sessionUpload > 0 || snapshot.sessionDownload > 0),
            "sessionUpload" to snapshot.sessionUpload,
            "sessionDownload" to snapshot.sessionDownload,
            "upload" to snapshot.upload,
            "download" to snapshot.download,
            "owners" to owners,
        ) + (snapshot.activeCount?.let { mapOf("activeCount" to it) } ?: emptyMap())
    }

    private fun probeSelectorGroup(request: List<*>): Map<String, Any>? {
        if (request.size != 12) return null
        val owner = liveConnectionOwner(request) ?: return null
        val profile = owner.profileID
        val groupName = request[6] as? String ?: return null
        val ownerEpoch = request[7] as? String ?: return null
        val revision = (request[8] as? String)?.toULongOrNull()?.toLong() ?: return null
        val url = request[9] as? String ?: return null
        val timeout = (request[10] as? Int)?.takeIf { it in 1000..30_000 } ?: return null
        val expected = request[11] as? String ?: return null
        if (profile.isBlank() || groupName.isBlank() || ownerEpoch.isBlank()) return null
        val target = parseProbeTargetURL(url.ifBlank { DEFAULT_PATH_PROBE_URL }) ?: return null
        if (!probing.compareAndSet(false, true)) return null
        try {
            // Use the same durable/native authority and controller secret as OP202. OP167
            // provides the exact selector roster, including subscription-provided members.
            val access = AndroidPathProbeRuntimeAuthority.access()
            val session = access.sessionRef ?: return null
            if (access.vpnStatus != "running" || access.defaultProfileID != profile) return null
            val artifact = access.artifactOwner ?: return null
            if (session != owner.session || artifact.sessionCursor.ref != owner.session ||
                artifact.sessionCursor.revision != owner.revision || artifact.artifact.configSHA256 != owner.artifactSHA256
            ) return null
            val network = selectorProbeNetwork() ?: return null
            val result = verifiedSelectorGroupProbe(profile, groupName, ownerEpoch, revision,
                read = AndroidVpnProcessController::readLiveSelectorGroups,
                stillCurrent = { AndroidPathProbeRuntimeAuthority.access() == access && selectorProbeNetwork() == network },
            ) {
                MihomoDelayProbeClient().probeGroup(
                    MihomoDelayProbeRequest(
                        clashPort = access.clashPort,
                        tag = groupName,
                        targetURL = target.url,
                        timeoutMS = timeout,
                        expected = expectedStatusForURL(target.url, expected),
                        controllerSecret = AndroidMihomoControllerSecrets.secretFor(session),
                    ),
                )
            } ?: return null
            return result + ("network" to network)
        } finally {
            probing.set(false)
        }
    }
}

/** Each runtime monitor owns one poll. A stalled label lookup cannot block its successor. */
internal class AndroidTelemetryPolls {
    private val reading = AtomicBoolean()
    @Volatile private var latest: Map<String, Any>? = null

    fun read(epoch: String, sample: () -> Map<String, Any>?): Map<String, Any>? {
        if (!reading.compareAndSet(false, true)) return latest?.takeIf { it["producerEpoch"] == epoch }
        try {
            val value = sample()?.takeIf { it["producerEpoch"] == epoch }
            latest = value
            return value
        } finally {
            reading.set(false)
        }
    }
}

private fun selectorProbeNetwork(): String? {
    val route = AndroidVpnProcessController.physicalUnderlaySnapshot() ?: return null
    val epoch = route.physicalEpoch ?: return null
    val revision = route.networkRevision ?: return null
    val handle = route.networkHandle ?: return null
    if (!route.running || !route.ready || route.cleanupPending) return null
    return "${epoch.serviceGeneration}:${epoch.tunGeneration}:${route.monitorGeneration}:$revision:$handle"
}

/** Bind both full reads to the same runtime and return only the requested group's post-probe state. */
internal fun verifiedSelectorGroupProbe(
    profile: String,
    groupName: String,
    ownerEpoch: String,
    revision: Long,
    read: (String) -> ReadLiveSelectorGroupsResponse,
    stillCurrent: () -> Boolean,
    probe: () -> Map<String, Int>?,
): Map<String, Any>? {
    fun group(snapshot: ReadLiveSelectorGroupsResponse) =
        snapshot.takeIf { it.tunnelRunning && it.ownerEpoch == ownerEpoch && it.proxyRevision == revision }
            ?.groupsList?.singleOrNull { it.groupName == groupName && !it.implicitGlobal }

    val before = group(read(profile)) ?: return null
    if (before.effectiveMembersCount == 0 || !stillCurrent()) return null
    val delays = probe() ?: return null
    val current = read(profile)
    val after = group(current) ?: return null
    if (after.effectiveMembersList != before.effectiveMembersList || after.now != before.now || !stillCurrent()) return null
    return mapOf(
        "profileId" to profile,
        "selectors" to current.toBuilder().clearGroups().addGroups(after).build().toByteArray(),
        "delays" to after.effectiveMembersList.associateWith { delays[it] },
    )
}
