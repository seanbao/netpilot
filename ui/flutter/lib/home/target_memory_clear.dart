import '../bridge/target_evidence_models.dart';

typedef ClearTargetMemory = Future<TargetMemoryClearOutcome> Function(
    TargetIdentityView target);

enum TargetMemoryClearOutcome {
  cleared,
  alreadyEmpty,
  ownershipChanged,
  failed;

  bool get confirmed => this == cleared || this == alreadyEmpty;

  String message(bool zh) => switch (this) {
        cleared => zh ? '测速记忆已重置' : 'Route memory reset',
        alreadyEmpty => zh
            ? '该目标暂无已学习记忆（已设防晚到结果）'
            : 'No learned memory for this target. Late results are blocked.',
        ownershipChanged => zh
            ? '配置或连接已变化，请重新选择目标'
            : 'The profile or connection changed. Select the target again.',
        failed => zh ? '未能确认测速记忆已重置' : 'Could not confirm the memory reset',
      };
}
