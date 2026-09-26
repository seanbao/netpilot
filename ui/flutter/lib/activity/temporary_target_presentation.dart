import 'package:flutter/material.dart';
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import '../bridge/gen/netpilot/v1/read_models.pb.dart' as reads;
import '../bridge/temporary_target_route_models.dart';
import 'target_evidence_presentation.dart';

String temporaryPathLabel(BuildContext context, reads.PathRef path) =>
    path.type == reads.PathType.PATH_TYPE_DIRECT
        ? targetText(context, '直连', 'Direct')
        : path.name;
String temporaryScopedCandidateLabel(
    BuildContext context, pb.RuntimeTemporaryTargetScopedCandidate candidate) {
  final chain = candidate.adapterChain.join(' → ');
  return chain.isEmpty
      ? candidate.direction == 'direct'
          ? targetText(context, '直连', 'Direct')
          : candidate.leafName
      : chain;
}

String temporaryRecordPathLabel(
        BuildContext context, pb.RuntimeTemporaryTargetRouteRecord record) =>
    record.hasScoped()
        ? temporaryScopedCandidateLabel(
            context, record.scoped.source.selectedCandidate)
        : temporaryPathLabel(context, record.selectedPath.path);

pb.RuntimeTemporaryTargetMatchScope temporaryRecordScope(
        pb.RuntimeTemporaryTargetRouteRecord record) =>
    record.hasScoped()
        ? temporaryScopedMatchScope(record.scoped.source)
        : record.matchScope;

String temporaryScopeLabel(
    BuildContext context, pb.RuntimeTemporaryTargetMatchScope scope) {
  final target =
      temporaryTargetIdentityView(validateTemporaryTargetScope(scope));
  final base = '${targetEndpoint(target)} · ${targetProtocol(context, target)}';
  return scope.hasDomainAndVerifiedAddresses()
      ? '$base\n${targetText(context, '并且仅限已核验的地址', 'AND only the verified addresses')}: ${scope.domainAndVerifiedAddresses.addresses.map((a) => a.address).join(', ')}'
      : base;
}

String temporaryTimeLabel(BuildContext context, int unixMs) {
  final value = DateTime.fromMillisecondsSinceEpoch(unixMs).toLocal();
  final locale = MaterialLocalizations.of(context);
  return '${locale.formatShortDate(value)} ${locale.formatTimeOfDay(TimeOfDay.fromDateTime(value), alwaysUse24HourFormat: true)}';
}

String temporaryDialLabel(BuildContext context, String outcome) =>
    switch (outcome) {
      'returned_connection' => targetText(
          context, '已分配连接，访问结果待确认', 'Connection allocated; access unconfirmed'),
      'returned_packet_connection' => targetText(context, '已创建 UDP 会话，收发待确认',
          'UDP association created; traffic unconfirmed'),
      'failed' => targetText(context, '连接未建立', 'Connection failed'),
      'cancelled' => targetText(context, '连接已取消', 'Connection canceled'),
      'deadline' =>
        targetText(context, '连接尝试超时', 'Connection attempt timed out'),
      _ => targetText(context, '已记录连接尝试', 'Connection attempt recorded'),
    };
