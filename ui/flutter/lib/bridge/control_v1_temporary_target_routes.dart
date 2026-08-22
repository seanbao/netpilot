import 'control_v1_daily_use.dart';
import 'gen/netpilot/v1/common.pb.dart' as common;
import 'gen/netpilot/v1/control.pb.dart' as pb;
import 'target_evidence_models.dart';
import 'temporary_target_route_models.dart';

class ControlV1TemporaryTargetRouteClient
    implements TemporaryTargetRouteClientPort {
  ControlV1TemporaryTargetRouteClient(this._execute);
  final DailyUseExecute _execute;
  Future<TemporaryTargetRoutesView> _read(
      pb.ReadRuntimeTemporaryTargetRouteRequest request) async {
    final frozen = request.deepCopy()..freeze();
    validateTemporaryTargetReadRequest(frozen);
    final response = await _execute(
        common.Operation.OPERATION_READ_RUNTIME_TEMPORARY_TARGET_ROUTE,
        pb.ExecuteRequest(readRuntimeTemporaryTargetRoute: frozen),
        pb.ExecuteResponse_Result.readRuntimeTemporaryTargetRoute);
    return TemporaryTargetRoutesView(
        frozen, response.readRuntimeTemporaryTargetRoute);
  }

  @override
  Future<TemporaryTargetRoutesView> readTarget(
          String profileId, TargetIdentityView target) =>
      _read(pb.ReadRuntimeTemporaryTargetRouteRequest(
          targetSlot: pb.RuntimeTemporaryTargetSlotSelector(
              profileId: profileId,
              target: temporaryTargetIdentityProto(target))));
  @override
  Future<TemporaryTargetRoutesView> readRecord(
          String profileId, String recordId) =>
      _read(pb.ReadRuntimeTemporaryTargetRouteRequest(
          record: pb.RuntimeTemporaryTargetRecordSelector(
              profileId: profileId, recordId: recordId)));
  @override
  Future<TemporaryTargetRoutesView> readProfile(String profileId) =>
      _read(pb.ReadRuntimeTemporaryTargetRouteRequest(profileId: profileId));
  @override
  Future<TemporaryTargetPreviewView> preview(
      pb.PreviewRuntimeTemporaryTargetRouteRequest request) async {
    final frozen = request.deepCopy()..freeze();
    validateTemporaryTargetPreviewRequest(frozen);
    final response = await _execute(
        common.Operation.OPERATION_PREVIEW_RUNTIME_TEMPORARY_TARGET_ROUTE,
        pb.ExecuteRequest(previewRuntimeTemporaryTargetRoute: frozen),
        pb.ExecuteResponse_Result.previewRuntimeTemporaryTargetRoute);
    return TemporaryTargetPreviewView(
        frozen, response.previewRuntimeTemporaryTargetRoute);
  }
}
