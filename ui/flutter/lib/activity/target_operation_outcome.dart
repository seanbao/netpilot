import 'package:flutter/material.dart';

import '../bridge/gen/netpilot/v1/common.pb.dart' as common;
import '../bridge/target_evidence_models.dart';
import 'target_evidence_presentation.dart';
import 'target_operation_coordinator.dart';

/// Presentation of the saved operation, never proof of native installation or
/// application recovery. Reads no new state and cannot submit or acknowledge.
enum TargetOperationOutcome {
  loading,
  storageUnavailable,
  notSent,
  temporarySaved,
  persistentSaved,
  persistentRemoved,
  persistentResumed,
  persistentPaused,
  repairInputDeleted,
  repairInputDeleteRejected,
  restoreSaved,
  routeRejected,
  learningCleared,
  clearRejected,
  enhancementCacheCleared,
  enhancementCacheRestored,
  enhancementCacheRejected,
  enhancementGrantSaved,
  enhancementGrantRevoked,
  enhancementGrantRejected,
  transferPaused,
  transferResumed,
  udpTransferPaused,
  udpTransferResumed,
  transferRejected,
  verificationEnded,
  verificationCancelled,
  verificationRejected,
  expired,
  unconfirmed;

  static TargetOperationOutcome from(TargetOperationCoordinator owner) {
    if (owner.storageError != null) return storageUnavailable;
    final intent = owner.pending;
    if (intent == null) return loading;
    if (owner.locallyUnsent) return notSent;
    if (intent.isTransferControl) {
      if (owner.transferControlCommit != null ||
          owner.transferControlStatus?.receipt.state ==
              common.MutationState.MUTATION_STATE_COMMITTED) {
        if (intent.transferControlCommand.target.protocol == 'udp') {
          return intent.transferControlCommand.paused
              ? udpTransferPaused
              : udpTransferResumed;
        }
        return intent.transferControlCommand.paused
            ? transferPaused
            : transferResumed;
      }
      if (owner.transferControlStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_REJECTED_TERMINAL) {
        return transferRejected;
      }
    } else if (intent.isEnhancementGrant) {
      if (owner.enhancementGrantCommit != null ||
          owner.enhancementGrantStatus?.receipt.state ==
              common.MutationState.MUTATION_STATE_COMMITTED) {
        return intent.isEnhancementGrantConfirm
            ? enhancementGrantSaved
            : enhancementGrantRevoked;
      }
      if (owner.enhancementGrantStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_REJECTED_TERMINAL) {
        return enhancementGrantRejected;
      }
    } else if (intent.isEnhancementCache) {
      if (owner.enhancementCacheCommit != null ||
          owner.enhancementCacheStatus?.receipt.state ==
              common.MutationState.MUTATION_STATE_COMMITTED) {
        return intent.isEnhancementCacheClear
            ? enhancementCacheCleared
            : enhancementCacheRestored;
      }
      if (owner.enhancementCacheStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_REJECTED_TERMINAL) {
        return enhancementCacheRejected;
      }
    } else if (intent.isTemporaryRoute) {
      if (owner.temporaryCommit != null ||
          owner.temporaryStatus?.receipt.state ==
              common.MutationState.MUTATION_STATE_COMMITTED) {
        return intent.isTemporaryApply ? temporarySaved : restoreSaved;
      }
      if (owner.temporaryStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_REJECTED_TERMINAL) {
        return routeRejected;
      }
    } else if (intent.isPersistentRepair) {
      if (owner.persistentCommit != null ||
          owner.persistentStatus?.receipt.state ==
              common.MutationState.MUTATION_STATE_COMMITTED) {
        if (intent.isPersistentToggle) {
          return intent.facts.persistentRepairEnabled.command.enabled
              ? persistentResumed
              : persistentPaused;
        }
        return intent.isPersistentApply ? persistentSaved : persistentRemoved;
      }
      if (owner.persistentStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_REJECTED_TERMINAL) {
        return routeRejected;
      }
    } else if (intent.isRepairInputDelete) {
      if (owner.repairInputCommit != null ||
          owner.repairInputStatus?.receipt.state ==
              common.MutationState.MUTATION_STATE_COMMITTED) {
        return repairInputDeleted;
      }
      if (owner.repairInputStatus?.receipt.state ==
          common.MutationState.MUTATION_STATE_REJECTED_TERMINAL) {
        return repairInputDeleteRejected;
      }
    } else if (intent.isClear) {
      if (owner.clearCommit != null ||
          owner.clearStatus?.status.state ==
              common.MutationState.MUTATION_STATE_COMMITTED) {
        return learningCleared;
      }
      if (owner.queryError is TargetClearRejectedException) {
        return clearRejected;
      }
    } else if (intent.isVerification &&
        owner.verificationReceipt?.terminal == true) {
      return switch (owner.verificationReceipt!.disposition) {
        'completed' => verificationEnded,
        'cancelled' => verificationCancelled,
        'rejected' => verificationRejected,
        _ => unconfirmed,
      };
    }
    return owner.outcomeExpired ? expired : unconfirmed;
  }

  ({String title, String detail}) copy(BuildContext context) {
    String text(String zh, String en) => targetText(context, zh, en);
    return switch (this) {
      udpTransferPaused => (
          title: text('UDP 评估暂停设置已保存', 'UDP assessment pause saved'),
          detail: text('已为此目标保存暂停 UDP 速率采样及速率选路的设置。',
              'The saved setting pauses UDP sampling and rate-based routing for this target.')
        ),
      udpTransferResumed => (
          title: text('UDP 评估恢复设置已保存', 'UDP assessment resume saved'),
          detail: text('新 UDP 关联可在当前授权范围内重新进行下载评估。',
              'New UDP associations can resume download assessment within the current permission.')
        ),
      transferPaused => (
          title: text('停止试用设置已保存', 'Stop-trial setting saved'),
          detail: text(
              '已保存这个 TCP 目标后续传输试用的暂停设置，当前原生执行是否已更新仍需另行确认。已有连接、原规则、学习历史和增强授权不变；不重放请求。',
              'The pause setting for future transfer trials of this TCP target is saved; current native application still needs separate confirmation. Existing connections, rules, history and permissions are unchanged; requests are not replayed.')
        ),
      transferResumed => (
          title: text('恢复自动评估设置已保存', 'Resume-assessment setting saved'),
          detail: text(
              '解除暂停的设置已保存，当前原生执行是否已更新仍需另行确认。新连接仍需当前来源、授权、合格样本与预算；不会从历史恢复权限，也不保证下载已改善。',
              'The unpause setting is saved; current native application still needs separate confirmation. New connections require current sources, permissions, samples and budgets; history cannot revive permission or prove improvement.')
        ),
      transferRejected => (
          title: text('下载试用操作未被接受', 'Download trial action rejected'),
          detail: text('配置或控制版本可能已变化。原请求不会重发；处理此回执后重新读取并审阅这个目标。',
              'Configuration or control revision may have changed. The original request will not be resubmitted; resolve this receipt, then read and review this target again.')
        ),
      enhancementGrantSaved => (
          title: text('增强授权已保存', 'Enhancement permission saved'),
          detail: text('仅保存原审阅范围的授权。是否正在执行或已改善该目标，需要当前执行与访问结果分别证明。',
              'Permission was saved only for the original reviewed scope. Current execution and improved access require separate evidence.')
        ),
      enhancementGrantRevoked => (
          title: text('增强授权已撤销', 'Enhancement permission revoked'),
          detail: text('这条授权已撤销；后续连接遵守当前原配置及其他有效授权。已有连接不迁移，不重放请求。',
              'This permission was revoked. Future connections follow the current original configuration and other valid permissions; established connections are not migrated or replayed.')
        ),
      enhancementGrantRejected => (
          title: text('授权操作未被接受', 'Permission action rejected'),
          detail: text('原操作不会重发。处理此回执后，重新读取并审阅当前范围；不会从旧记录恢复权限。',
              'The original action will not be resubmitted. Resolve this receipt, then read and review the current scope; old records cannot restore permission.')
        ),
      enhancementCacheCleared => (
          title: text('增强学习记录已清除', 'Enhancement learning cleared'),
          detail: text('已清除审核范围内的学习记录。原配置、授权和已有连接保持原状；后续新连接按当前规则与授权重新评估。',
              'Learning in the reviewed scope was cleared. Configuration, permissions and existing connections remain unchanged; future connections are reassessed under current rules and permissions.')
        ),
      enhancementCacheRestored => (
          title: text('学习历史已恢复', 'Learning history restored'),
          detail: text('仅恢复原快照中仍未过期的历史，不延长有效期，不恢复授权，也不证明当前出口或访问已恢复。',
              'Only unexpired history in the original snapshot was restored. Deadlines and permissions are not renewed; current routing or access recovery is not established.')
        ),
      enhancementCacheRejected => (
          title: text('学习记录操作未被接受', 'Learning action rejected'),
          detail: text('可能是记录已变化或原快照已过期。原请求不会重发；处理此回执后重新读取并审阅。',
              'Records may have changed or the original snapshot expired. This request will not be resubmitted; resolve its receipt, then read and review again.')
        ),
      repairInputDeleted => (
          title: text('恢复条目已删除', 'Restored input deleted'),
          detail: text('已删除这份待验证配置。已有草稿和生效中的修复保持原状。',
              'This pending input was deleted. Existing drafts and active repairs are unchanged.')
        ),
      repairInputDeleteRejected => (
          title: text('条目已变化，未删除', 'Input changed; deletion rejected'),
          detail: text('重新读取规则页，再选择要删除的恢复条目。',
              'Refresh Rules, then select the restored input to delete.')
        ),
      loading => (
          title: text('正在读取操作记录', 'Reading operation record'),
          detail: text('读取后可继续处理这个目标。',
              'Target actions will be available after this check.')
        ),
      storageUnavailable => (
          title: text('操作记录暂不可用', 'Operation record unavailable'),
          detail: text('请重试读取。已有记录会保留，暂时不能发起新的目标操作。',
              'Retry the read. Existing records are retained; new target actions are paused.')
        ),
      notSent => (
          title: text('操作尚未发送', 'Operation was not sent'),
          detail: text('这次请求没有发出。完成后可重新选择目标并审阅。',
              'The request was not sent. You can finish here, then review the target again.')
        ),
      persistentSaved => (
          title: text('长期修复已保存', 'Persistent repair saved'),
          detail: text('在规则页查看是否已生效及后续使用记录，再到原应用重试访问。',
              'Check activation and subsequent uses in Rules, then retry access in the original app.')
        ),
      persistentRemoved => (
          title: text('长期修复已撤销', 'Persistent repair removed'),
          detail: text('在规则页确认运行中的修复已移除。已有连接不会因此重建。',
              'Confirm runtime removal in Rules. Existing connections are not recreated.')
        ),
      persistentResumed => (
          title: text('长期修复已启用', 'Persistent repair enabled'),
          detail: text('原范围和优先级已保留。请在规则页确认当前是否生效；依赖变化时需要重新审阅。',
              'Scope and priority are retained. Check activation in Rules; changed dependencies require a new review.')
        ),
      persistentPaused => (
          title: text('长期修复已停用', 'Persistent repair disabled'),
          detail: text('设置已保留，可稍后启用。请在规则页确认运行中的修复已移除。',
              'The setting is retained for later. Confirm runtime removal in Rules.')
        ),
      temporarySaved => (
          title: text('临时线路设置已保存', 'Temporary route setting saved'),
          detail: text('返回目标详情查看线路是否已生效，再到原应用中重试访问。',
              'Check installation in target details, then retry access in the original app.')
        ),
      restoreSaved => (
          title: text('恢复自动的设置已保存', 'Automatic routing setting saved'),
          detail: text('返回目标详情确认临时线路已移除。已有连接仍由原应用处理。',
              'Check removal of the temporary route in target details. Existing connections remain with the original app.')
        ),
      routeRejected => (
          title: text('线路修改未被接受', 'Routing change rejected'),
          detail: text('这次设置没有保存。请重新读取目标，再审阅当前可用的线路。',
              'This setting was not saved. Reload the target and review the routes currently available.')
        ),
      learningCleared => (
          title: text('目标学习记录已清除', 'Target learning records cleared'),
          detail: text('只清除这个目标的学习记录，已有线路设置仍然保留。',
              'Only this target’s learning records were cleared. Existing routing settings are retained.')
        ),
      clearRejected => (
          title: text('清除记录未被接受', 'Clearing records rejected'),
          detail: text('请重新读取这个目标，再决定是否清除其学习记录。',
              'Reload this target before deciding whether to clear its learning records.')
        ),
      verificationEnded => (
          title: text('访问验证已结束', 'Access verification ended'),
          detail: text('查看验证详情，了解各条线路的检查结果。',
              'Open verification details for each route’s check results.')
        ),
      verificationCancelled => (
          title: text('访问验证已取消', 'Access verification cancelled'),
          detail: text('本次验证已结束，可以查看已经返回的检查结果。',
              'This verification ended. You can review results that already returned.')
        ),
      verificationRejected => (
          title: text('访问验证未被接受', 'Access verification rejected'),
          detail: text('查看验证详情，重新核对目标与可用线路。',
              'Open verification details to review the target and available routes.')
        ),
      expired => (
          title: text('结果已无法确认', 'Outcome no longer available'),
          detail: text('可查询的结果已过期或被清理。此前操作可能已经执行，请重新检查目标状态。',
              'The result expired or was removed. The operation may have run; inspect the target’s current state.')
        ),
      unconfirmed => (
          title: text('操作结果待确认', 'Operation outcome unconfirmed'),
          detail: text('查询这一次操作的结果。返回或查询都不会重新提交请求。',
              'Check this operation’s result. Going back or checking will not resubmit the request.')
        ),
    };
  }
}
