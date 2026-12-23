package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.HostDurableSnapshot
import app.netpilot.contract.v1.HostSnapshotResponse
import app.netpilot.contract.v1.MutationState
import app.netpilot.contract.v1.UiPreferences

internal fun interface AndroidControlV1HostSnapshotProvider {
    fun hostSnapshot(): HostSnapshotResponse
}

internal object UnsupportedAndroidControlV1HostSnapshotProvider :
    AndroidControlV1HostSnapshotProvider {
    override fun hostSnapshot(): HostSnapshotResponse = throw AndroidControlV1OperationException(
        code = ErrorCode.ERROR_CODE_UNSUPPORTED_OPERATION,
        origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
        message = "durable platform-state snapshot provider is not enabled",
    )
}

/**
 * OP219 projection over one durable Repository authority followed by one volatile runtime sample.
 *
 * The durable source is captured exactly once. In particular, lifecycle and command witnesses are
 * projected from that captured value instead of invoking the independent OP214/OP217 providers,
 * either of which could observe a later HostStateVersion.
 */
internal class AndroidRepositoryControlV1HostSnapshotProvider(
    private val durableSource: () -> AndroidPlatformHostSnapshotProjection,
    private val runtimeTunnelStatus: () -> AndroidTunnelRuntimeSnapshot,
    private val nativeRuntimeConfirmed: (AndroidTunnelSessionRef) -> Boolean,
    private val clock: () -> Long = System::currentTimeMillis,
) : AndroidControlV1HostSnapshotProvider {
    constructor(
        repository: AndroidPlatformStateRepository,
        runtimeTunnelStatus: () -> AndroidTunnelRuntimeSnapshot,
        nativeRuntimeConfirmed: (AndroidTunnelSessionRef) -> Boolean,
        clock: () -> Long = System::currentTimeMillis,
    ) : this(
        durableSource = repository::hostSnapshotProjection,
        runtimeTunnelStatus = runtimeTunnelStatus,
        nativeRuntimeConfirmed = nativeRuntimeConfirmed,
        clock = clock,
    )

    override fun hostSnapshot(): HostSnapshotResponse {
        val source = durableSnapshot()
        val capturedUnixMs = positiveClock()
        if (source.dedupeFloorUnixMs <= 0) {
            invalid(
                "get_host_snapshot.durable.dedupe_floor_unix_ms",
                "durable host command dedupe floor must be positive",
            )
        }
        val preferences = source.control.preferences ?: invalid(
            "get_host_snapshot.durable.preferences",
            "platform preferences are not installed",
        )
        val witness = AndroidControlV1HostCommandProtoMapper.hostStateVersion(
            source.control.hostStateVersion,
        )
        val lifecycle = AndroidTunnelStatusProjector.lifecycle(source.control)
        val commands = source.commands.asSequence()
            .filter { record -> record.ref.operation in PUBLIC_OPERATIONS }
            // Terminal records can never become non-terminal. Avoid validating or exporting
            // unrelated retained outcomes; only expiry projection is needed for live records.
            .filter { record -> !record.state.terminal }
            .map { record ->
                ProjectedCommand(
                    record = record,
                    receipt = AndroidControlV1HostCommandProtoMapper.receipt(
                        record = record,
                        witness = source.control.hostStateVersion,
                        observedUnixMs = capturedUnixMs,
                        replayed = false,
                    ),
                )
            }
            // receipt() first freezes expiry at capturedUnixMs. An expired durable live record is
            // therefore excluded instead of leaking as a non-terminal recovery obligation.
            .filter { item -> item.receipt.state in NONTERMINAL_STATES }
            .sortedWith(
                compareByDescending<ProjectedCommand> { it.record.createdUnixMs }
                    .thenBy { it.record.ref.logicalID },
            )
            .toList()
        if (commands.size > MAX_NONTERMINAL_PUBLIC_COMMANDS) {
            invalid(
                "get_host_snapshot.durable.nonterminal_public_commands",
                "durable host snapshot exceeds the $MAX_NONTERMINAL_PUBLIC_COMMANDS-command limit",
            )
        }
        if (
            lifecycle.hostStateVersion != witness ||
            commands.any { item -> item.receipt.hostStateVersion != witness }
        ) {
            invalid(
                "get_host_snapshot.durable.host_state_version",
                "nested durable HostStateVersion witnesses do not match the snapshot root",
            )
        }

        val durable = HostDurableSnapshot.newBuilder()
            .setHostStateVersion(witness)
            .setPreferences(
                UiPreferences.newBuilder()
                    .setLanguageTag(preferences.languageTag)
                    .setSmartRouting(preferences.smartRouting)
                    .setGeneration(preferences.generation)
                    .setStartupSelfTestDisabled(preferences.startupSelfTestDisabled)
                    .setQuickSettingsHintAcknowledged(
                        preferences.quickSettingsHintAcknowledged,
                    )
                    .apply {
                        if (preferences.profileIntroductionSha256.isNotEmpty()) {
                            setProfileIntroductionSha256(preferences.profileIntroductionSha256)
                        }
                    },
            )
            .setTunnelLifecycle(lifecycle)
            .addAllNonterminalPublicCommands(commands.map(ProjectedCommand::receipt))
            .setDedupeFloorUnixMs(source.dedupeFloorUnixMs)
            .setCapturedUnixMs(capturedUnixMs)
            .build()

        // Volatile evidence is sampled only after the durable message is complete. It can never
        // alter lifecycle intent or any HostStateVersion-bearing field above.
        val runtimeObservation = runtimeTunnelStatus()
        val nativeConfirmed = source.control.tunnelSession?.let { session ->
            runCatching { nativeRuntimeConfirmed(session.ref) }.getOrNull()
        }
        val response = HostSnapshotResponse.newBuilder()
            .setDurable(durable)
            .setRuntime(
                AndroidTunnelStatusProjector.runtime(
                    runtimeObservation.copy(nativeOwnerConfirmed = nativeConfirmed),
                ),
            )
            .build()
        if (response.serializedSize > AndroidControlV1Dispatcher.MAX_RESPONSE_BYTES) {
            invalid(
                "get_host_snapshot",
                "host snapshot exceeds the control.v1 response limit",
            )
        }
        return response
    }

    private fun durableSnapshot(): AndroidPlatformHostSnapshotProjection = try {
        durableSource()
    } catch (_: AndroidPlatformStateStoreCorruptException) {
        throw AndroidControlV1OperationException(
            code = ErrorCode.ERROR_CODE_PERSISTENCE_FAILED,
            origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            message = "durable Android SQLite authority is corrupt",
            retryable = false,
        )
    } catch (_: AndroidPlatformStateBootstrapRequiredException) {
        throw AndroidControlV1OperationException(
            code = ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            message = "Android platform state has not been bootstrapped",
            retryable = false,
        )
    } catch (_: AndroidPlatformStateStoreException) {
        throw AndroidControlV1OperationException(
            code = ErrorCode.ERROR_CODE_PERSISTENCE_FAILED,
            origin = ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            message = "durable Android SQLite authority could not be read",
            retryable = true,
        )
    }

    private fun positiveClock(): Long {
        val value = clock()
        if (value <= 0) {
            invalid("get_host_snapshot.durable.captured_unix_ms", "platform clock must be positive")
        }
        return value
    }

    private fun invalid(field: String, message: String): Nothing =
        throw AndroidControlV1ProviderDataException(field, message)

    private data class ProjectedCommand(
        val record: AndroidHostCommandRecord,
        val receipt: app.netpilot.contract.v1.HostCommandReceipt,
    )

    private companion object {
        const val MAX_NONTERMINAL_PUBLIC_COMMANDS = 256
        val PUBLIC_OPERATIONS = setOf(
            AndroidHostCommandOperation.UpdateUiPreferences,
            AndroidHostCommandOperation.ApplyTunnelPreferences,
            AndroidHostCommandOperation.StartTunnel,
            AndroidHostCommandOperation.StopTunnel,
            AndroidHostCommandOperation.RecoverTunnelSession,
        )
        val NONTERMINAL_STATES = setOf(
            MutationState.MUTATION_STATE_RESERVED,
            MutationState.MUTATION_STATE_RUNNING,
            MutationState.MUTATION_STATE_UNKNOWN,
        )
    }
}
