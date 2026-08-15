import '../control_v1_host_commands.dart';
import 'profile_models.dart';
import 'state_version_models.dart';
import 'tunnel_models.dart';

/// One atomic durable observation of the Android Host authority.
final class HostDurableSnapshotView {
  HostDurableSnapshotView({
    required this.hostStateVersion,
    required this.preferences,
    required this.tunnelLifecycle,
    required List<HostCommandReceiptView> nonterminalPublicCommands,
    required this.dedupeFloorUnixMs,
    required this.capturedUnixMs,
  }) : nonterminalPublicCommands = List.unmodifiable(
          nonterminalPublicCommands,
        );

  final HostStateVersionView hostStateVersion;
  final UiPreferencesView preferences;
  final TunnelLifecycleView tunnelLifecycle;
  final List<HostCommandReceiptView> nonterminalPublicCommands;
  final int dedupeFloorUnixMs;
  final int capturedUnixMs;
}

/// Atomic durable Host authority plus the volatile runtime sampled after it.
final class HostSnapshotView {
  const HostSnapshotView({
    required this.durable,
    required this.runtime,
  });

  final HostDurableSnapshotView durable;
  final TunnelRuntimeView runtime;

  TunnelStatusView get tunnel => TunnelStatusView(
        lifecycle: durable.tunnelLifecycle,
        runtime: runtime,
      );
}
