import '../bridge/models.dart';

typedef HostDiagnosticsLoader = Future<HostDiagnosticsView> Function();
typedef HostDiagnosticsSnapshotApplier = void Function(
  HostDiagnosticsView? diagnostics,
);

/// Owns the publication order of page-level OP218 diagnostics reads.
///
/// OP218 is a point-in-time observation, so a failed latest read cannot leave
/// an older payload presented as current. Each request supersedes every older
/// request before it awaits I/O; only the latest active request may publish a
/// snapshot or the explicit unavailable state (`null`).
final class HostDiagnosticsSyncCoordinator {
  int _generation = 0;

  Future<void> sync({
    required HostDiagnosticsLoader loadDiagnostics,
    required bool Function() isActive,
    required HostDiagnosticsSnapshotApplier applySnapshot,
  }) async {
    final generation = ++_generation;
    late final HostDiagnosticsView diagnostics;
    try {
      diagnostics = await loadDiagnostics();
    } catch (_) {
      if (_accepts(generation, isActive)) {
        applySnapshot(null);
      }
      return;
    }
    if (_accepts(generation, isActive)) {
      applySnapshot(diagnostics);
    }
  }

  bool _accepts(int generation, bool Function() isActive) =>
      isActive() && generation == _generation;
}
