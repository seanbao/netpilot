import 'control_v1_daily_use.dart';
import 'gen/netpilot/v1/common.pb.dart' as common;
import 'gen/netpilot/v1/control.pb.dart' as pb;
import 'persistent_repair_models.dart';

class ControlV1PersistentRepairClient
    implements PersistentRepairPreviewClientPort {
  ControlV1PersistentRepairClient(this._execute);
  final DailyUseExecute _execute;
  @override
  Future<PersistentRepairPreviewView> preview(
      pb.PreviewRuntimePersistentRepairRequest request) async {
    final frozen = request.deepCopy()..freeze();
    validatePersistentRepairPreviewRequest(frozen);
    final result = await _execute(
        common.Operation.OPERATION_PREVIEW_RUNTIME_PERSISTENT_REPAIR,
        pb.ExecuteRequest(previewRuntimePersistentRepair: frozen),
        pb.ExecuteResponse_Result.previewRuntimePersistentRepair);
    return PersistentRepairPreviewView(
        frozen, result.previewRuntimePersistentRepair);
  }

  @override
  Future<PersistentRepairsView> readProfile(String profileId) async {
    final result = await _execute(
        common.Operation.OPERATION_READ_RUNTIME_PERSISTENT_REPAIRS,
        pb.ExecuteRequest(
            readRuntimePersistentRepairs:
                pb.ReadRuntimePersistentRepairsRequest(profileId: profileId)),
        pb.ExecuteResponse_Result.readRuntimePersistentRepairs);
    return PersistentRepairsView(
        profileId, result.readRuntimePersistentRepairs);
  }
}
