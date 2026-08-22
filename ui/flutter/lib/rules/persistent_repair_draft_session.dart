import 'package:flutter/foundation.dart';
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'persistent_repair_draft_store.dart';

/// One editor's conditional write queue. On an uncertain response, retry the
/// identical attempted write before publishing newer input; never adopt a
/// concurrent editor's baseline just because the UI refreshed a list.
class PersistentRepairDraftSession extends ChangeNotifier {
  PersistentRepairDraftSession(
      this.store, this.profileId, pb.RuntimeTargetIdentity target)
      : target = target.deepCopy()..freeze();
  final PersistentRepairDraftStore store;
  final String profileId;
  final pb.RuntimeTargetIdentity target;
  PersistentRepairDraft? saved, _desired, _attempted;
  Future<bool>? _running;
  Object? error;
  bool initialized = false, loading = false, _disposed = false;
  bool get saving => _running != null;
  bool get dirty => _desired != null || _attempted != null;
  void _notify() {
    if (!_disposed) notifyListeners();
  }

  Future<PersistentRepairDraft?> load() async {
    if (loading || saving || dirty) {
      throw StateError('cannot reload an active draft write');
    }
    loading = true;
    error = null;
    _notify();
    try {
      final value = await store.load(profileId, target);
      if (value != null &&
          (value.profileId != profileId || value.target != target)) {
        throw const FormatException('draft belongs to another target');
      }
      saved = value;
      initialized = true;
      return value;
    } catch (e) {
      error = e;
      rethrow;
    } finally {
      loading = false;
      _notify();
    }
  }

  Future<bool> update(PersistentRepairDraft value) {
    if (!initialized ||
        value.profileId != profileId ||
        value.target != target) {
      throw StateError('draft editor not loaded for this target');
    }
    _desired = value;
    return flush();
  }

  Future<bool> flush() {
    if (!initialized) return Future.value(false);
    if (_running != null) return _running!;
    final work = _pump();
    _running = work;
    _notify();
    return work;
  }

  Future<bool> _pump() async {
    // Allow flush to publish its in-flight future even for an empty queue.
    await Future<void>.value();
    error = null;
    try {
      while (_attempted != null || _desired != null) {
        final next = _attempted ?? _desired!;
        _attempted = next;
        await store.save(next, expectedWriteId: saved?.writeId ?? '');
        saved = next;
        _attempted = null;
        if (identical(_desired, next)) _desired = null;
        _notify();
      }
      return true;
    } catch (e) {
      error = e;
      return false;
    } finally {
      _running = null;
      _notify();
    }
  }

  Future<void> discard() async {
    if (!await flush()) {
      throw StateError('draft write outcome must be recovered before deletion');
    }
    final value = saved;
    if (value == null) return;
    try {
      await store.remove(value);
      if (identical(saved, value)) saved = null;
    } catch (e) {
      error = e;
      rethrow;
    } finally {
      _notify();
    }
  }

  @override
  void dispose() {
    _disposed = true;
    super.dispose();
  }
}
