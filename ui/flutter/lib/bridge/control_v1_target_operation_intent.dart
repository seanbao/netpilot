import 'control_v1_daily_use.dart';
import 'target_operation_intent_models.dart';
import 'gen/netpilot/v1/common.pb.dart' as common;
import 'gen/netpilot/v1/control.pb.dart' as pb;

/// A failed read is an error, never an empty slot. Writes are CAS operations
/// over metadata only and use neither MutationRef nor automatic transport replay.
class ControlV1TargetOperationIntentClient
    implements TargetOperationIntentClientPort {
  ControlV1TargetOperationIntentClient(this._execute);
  final DailyUseExecute _execute;

  Future<TargetOperationIntentSnapshotView> _run(
      pb.TargetOperationIntentRequest request) async {
    final response = (await _execute(
            common.Operation.OPERATION_TARGET_OPERATION_INTENT,
            pb.ExecuteRequest(targetOperationIntent: request),
            pb.ExecuteResponse_Result.targetOperationIntent))
        .targetOperationIntent;
    if (!response.hasSnapshot()) {
      throw const FormatException(
          'pending target operation response has no snapshot');
    }
    return TargetOperationIntentSnapshotView(response.snapshot);
  }

  @override
  Future<TargetOperationIntentSnapshotView> read() =>
      _run(pb.TargetOperationIntentRequest(read: true));

  @override
  Future<TargetOperationIntentSnapshotView> create(
      String expectedRevision, PendingTargetOperationView intent) async {
    if (!validTargetIntentRevision(expectedRevision)) {
      throw const FormatException(
          'pending target operation requires an observed revision');
    }
    final result = await _run(pb.TargetOperationIntentRequest(
        create_2: pb.CreateTargetOperationIntent(
            expectedRevision: expectedRevision, intent: intent.facts)));
    if (result.revision == expectedRevision ||
        result.intent?.facts != intent.facts) {
      throw const FormatException(
          'persisted target operation differs from the frozen command');
    }
    return result;
  }

  @override
  Future<TargetOperationIntentSnapshotView> delete(
      TargetOperationIntentSnapshotView expected) async {
    final intent = expected.intent;
    if (intent == null) {
      throw const FormatException(
          'conditional delete requires the exact pending intent');
    }
    final result = await _run(pb.TargetOperationIntentRequest(
        delete: pb.DeleteTargetOperationIntent(
            expectedRevision: expected.revision,
            expectedIntentId: intent.intentId,
            expectedIntentSha256: intent.contentSha256)));
    if (result.intent != null || result.revision == expected.revision) {
      throw const FormatException(
          'conditional target intent deletion was not confirmed');
    }
    return result;
  }
}
