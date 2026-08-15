import 'tunnel_models.dart';

/// Presence-aware compare-and-set expectation for one durable tunnel snapshot.
///
/// An absent expectation is different from an omitted expectation. The latter
/// is never representable here, so callers cannot accidentally issue an
/// unfenced lifecycle command.
sealed class TunnelSessionExpectationView {
  const TunnelSessionExpectationView();

  const factory TunnelSessionExpectationView.absent() =
      AbsentTunnelSessionExpectationView;

  const factory TunnelSessionExpectationView.session(
    TunnelSessionCursorView session,
  ) = SessionTunnelSessionExpectationView;

  const factory TunnelSessionExpectationView.corrupt(
    CorruptTunnelSnapshotView snapshot,
  ) = CorruptTunnelSessionExpectationView;
}

final class AbsentTunnelSessionExpectationView
    extends TunnelSessionExpectationView {
  const AbsentTunnelSessionExpectationView();
}

final class SessionTunnelSessionExpectationView
    extends TunnelSessionExpectationView {
  const SessionTunnelSessionExpectationView(this.session);

  final TunnelSessionCursorView session;
}

final class CorruptTunnelSessionExpectationView
    extends TunnelSessionExpectationView {
  const CorruptTunnelSessionExpectationView(this.snapshot);

  final CorruptTunnelSnapshotView snapshot;
}

enum TunnelStopReasonView {
  user,
  startTimeout,
  recovery,
}

enum HostCommandPhaseView {
  preparing,
  waitingExternal,
  dispatched,
  settled,
}

/// Durable platform-host projection returned alongside a Host command.
///
/// This intentionally excludes Android diagnostics and service counters. A
/// mutation response is an authority snapshot, not a replacement for the
/// independently bounded `getTunnelStatus` read.
typedef HostTunnelSnapshotView = TunnelStatusView;

final class TunnelSessionRecoveryEvidenceView {
  const TunnelSessionRecoveryEvidenceView({
    required this.id,
    required this.snapshot,
  });

  final String id;
  final CorruptTunnelSnapshotView snapshot;
}
