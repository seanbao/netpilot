import 'package:flutter/material.dart';
import '../app/netpilot_theme.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';
import 'target_verification_page.dart';
import 'target_evidence_presentation.dart';
import 'target_operation_coordinator.dart';
import 'target_operation_outcome.dart';
import 'temporary_target_presentation.dart';
import '../bridge/target_operation_intent_models.dart';
import '../bridge/profile_repair_input_models.dart';

String _pendingScope(BuildContext context, PendingTargetOperationView pending) {
  final endpoint = pending.endpoint;
  if (endpoint != null) {
    return pending.isEnhancementGrant
        ? '${targetEndpoint(endpoint)} · ${targetProtocol(context, endpoint)}'
        : targetEndpoint(endpoint);
  }
  if (pending.isEnhancementGrant) {
    final scope = pending.enhancementGrantScope;
    return scope.hasGroup()
        ? '${targetText(context, '策略组', 'Group')}: ${scope.group.name}'
        : '${scope.rule.kind} ${scope.rule.value} → ${scope.rule.originalAdapter}';
  }
  return pending.isEnhancementCacheClear
      ? targetText(context, '这个配置的全部增强学习记录',
          'All enhancement learning for this configuration')
      : targetText(context, '原保存快照的学习历史',
          'Learning history in the original saved snapshot');
}

/// Compact, global entry. Details are disclosed on demand; no fake progress
/// value, no dismissal that means cancel, and no dependence on active profile.
class TargetOperationPendingCard extends StatelessWidget {
  const TargetOperationPendingCard(
      {super.key,
      required this.coordinator,
      this.connectionControlsBuilder,
      this.showVerificationLink = true,
      this.inlineDetails = false,
      this.newCheckEntry = false,
      this.compact = false});
  final TargetOperationCoordinator coordinator;
  final bool showVerificationLink;
  final bool newCheckEntry;
  final bool inlineDetails;

  /// A persistent entry on everyday pages. Target-specific blocking guidance
  /// remains on the action page; opening this entry only discloses the record.
  final bool compact;
  final ConnectionControlsBuilder? connectionControlsBuilder;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
      listenable: coordinator,
      builder: (context, _) {
        String text(String zh, String en) => targetText(context, zh, en);
        final pending = coordinator.pending;
        // A global warning is for a real unresolved action or read error.
        // The action page still explains why its controls are loading.
        if ((coordinator.initialized || (compact && !newCheckEntry)) &&
            pending == null &&
            coordinator.storageError == null) {
          return const SizedBox.shrink();
        }
        final failed = coordinator.storageError != null;
        final outcome = TargetOperationOutcome.from(coordinator).copy(context);
        if (inlineDetails) {
          return Align(
              alignment: AlignmentDirectional.centerStart,
              child: TextButton.icon(
                  key: const Key('pending-target-operation'),
                  onPressed: coordinator.busy ? null : () => _details(context),
                  icon: Icon(
                      failed ? Icons.error_outline : Icons.history_outlined,
                      size: 18),
                  label: Text(failed
                      ? text('重试读取检查记录', 'Retry reading check record')
                      : pending?.isEnhancementGrant == true
                          ? text('核对授权结果', 'Check permission outcome')
                          : text('处理检查记录', 'Review check record'))));
        }
        if (compact && !newCheckEntry) {
          final colors = Theme.of(context).colorScheme;
          final surface = failed
              ? colors.errorContainer
              : Color.lerp(colors.surfaceContainerLowest,
                  NetPilotTheme.cautionSurface, .55)!;
          final border = failed
              ? NetPilotTheme.problemBorder
              : NetPilotTheme.cautionBorder;
          return Padding(
            padding: const EdgeInsets.fromLTRB(16, 6, 16, 2),
            child: Material(
              color: surface,
              shape: RoundedRectangleBorder(
                borderRadius: BorderRadius.circular(NetPilotRadii.control),
                side: BorderSide(color: border),
              ),
              clipBehavior: Clip.antiAlias,
              child: Semantics(
                identifier: 'netpilot.pending-operation',
                child: InkWell(
                  key: const Key('pending-target-operation'),
                  onTap: coordinator.busy ? null : () => _details(context),
                  child: ConstrainedBox(
                    constraints: const BoxConstraints(minHeight: 48),
                    child: Padding(
                      padding: const EdgeInsets.symmetric(
                          horizontal: 12, vertical: 8),
                      child: Row(children: [
                        ExperienceIconTile(
                          failed
                              ? Icons.error_outline_rounded
                              : Icons.history_rounded,
                          tone: failed
                              ? ExperienceTone.error
                              : ExperienceTone.caution,
                          size: 30,
                        ),
                        const SizedBox(width: 10),
                        Expanded(
                          child: Column(
                            mainAxisSize: MainAxisSize.min,
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(outcome.title,
                                  maxLines: 2,
                                  overflow: TextOverflow.ellipsis,
                                  style: Theme.of(context)
                                      .textTheme
                                      .labelLarge
                                      ?.copyWith(color: colors.onSurface)),
                              if (pending != null)
                                Text(_pendingScope(context, pending),
                                    maxLines: 1,
                                    overflow: TextOverflow.ellipsis,
                                    style: Theme.of(context)
                                        .textTheme
                                        .bodySmall
                                        ?.copyWith(
                                            color: colors.onSurfaceVariant)),
                            ],
                          ),
                        ),
                        const SizedBox(width: 8),
                        Text(
                            failed ? text('重试', 'Retry') : text('查看', 'Review'),
                            style: Theme.of(context)
                                .textTheme
                                .labelLarge
                                ?.copyWith(
                                    color: coordinator.busy
                                        ? colors.onSurfaceVariant
                                        : colors.primary)),
                        const SizedBox(width: 2),
                        Icon(Icons.chevron_right_rounded,
                            size: 18,
                            color: coordinator.busy
                                ? colors.onSurfaceVariant
                                : colors.primary),
                      ]),
                    ),
                  ),
                ),
              ),
            ),
          );
        }
        return Padding(
            padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
            child: Material(
              color: failed
                  ? Theme.of(context).colorScheme.errorContainer
                  : ExperienceColors.cautionSurface,
              borderRadius: BorderRadius.circular(12),
              child: ListTile(
                key: const Key('pending-target-operation'),
                dense: true,
                contentPadding: const EdgeInsets.symmetric(horizontal: 12),
                horizontalTitleGap: 10,
                minLeadingWidth: 20,
                leading: Icon(
                    failed ? Icons.error_outline : Icons.history_outlined,
                    size: 20,
                    color: failed
                        ? Theme.of(context).colorScheme.error
                        : ExperienceColors.caution),
                title: Text(
                    newCheckEntry && pending != null && !failed
                        ? text(
                            '先核对上一条操作', 'Review the previous operation first')
                        : outcome.title,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis),
                subtitle: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                          pending == null
                              ? text('确认记录后可继续目标操作',
                                  'Target actions wait for this check')
                              : _pendingScope(context, pending),
                          maxLines:
                              pending?.isEnhancementGrant == true ? null : 1,
                          overflow: TextOverflow.ellipsis),
                      if (pending != null && pending.isEnhancementGrant)
                        Text(
                            '${text('配置', 'Configuration')}: ${pending.profileDisplayName.isEmpty ? pending.profileId : pending.profileDisplayName}'),
                      if (newCheckEntry)
                        Text(failed
                            ? text('重试读取记录后，才能开始新的检查。',
                                'Read the operation record before starting a new check.')
                            : pending != null
                                ? text('核对并处理这条记录后，可开始新的检查。',
                                    'Review and resolve this record before starting a new check.')
                                : text('记录读取完成后，可开始新的检查。',
                                    'A new check can start once the record is loaded.')),
                    ]),
                trailing: TextButton(
                    onPressed:
                        coordinator.busy ? null : () => _details(context),
                    child: Text(failed
                        ? text('重试', 'Retry')
                        : newCheckEntry
                            ? text('核对操作', 'Review operation')
                            : text('查看', 'Review'))),
              ),
            ));
      });

  Future<void> _details(BuildContext context) => showDetails(context,
      coordinator: coordinator,
      connectionControlsBuilder: connectionControlsBuilder,
      showVerificationLink: showVerificationLink);

  static Future<void> showDetails(
    BuildContext context, {
    required TargetOperationCoordinator coordinator,
    ConnectionControlsBuilder? connectionControlsBuilder,
    bool showVerificationLink = true,
  }) async {
    if (coordinator.pending == null) {
      await coordinator.refresh();
      return;
    }
    await showDialog<void>(
        context: context,
        builder: (dialogContext) => ListenableBuilder(
              listenable: coordinator,
              builder: (context, _) {
                String text(String zh, String en) =>
                    targetText(context, zh, en);
                final pending = coordinator.pending;
                final reviewed = coordinator.snapshot;
                final confirmed = coordinator.confirmedTerminal;
                final unsent = coordinator.locallyUnsent;
                final state = TargetOperationOutcome.from(coordinator);
                final expired = state == TargetOperationOutcome.expired;
                final outcome = state.copy(context);
                final error = coordinator.queryError != null ||
                    coordinator.storageError != null;
                final content = AlertDialog(
                    scrollable: true,
                    title: Text(outcome.title),
                    content: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          if (pending != null) ...[
                            Text(
                                pending.isTemporaryRoute
                                    ? temporaryScopeLabel(
                                        context, pending.reviewedScope)
                                    : _pendingScope(context, pending),
                                key: const Key('pending-outcome-target'),
                                style: Theme.of(context).textTheme.titleMedium),
                            const SizedBox(height: 16),
                          ],
                          Text(outcome.detail,
                              key: const Key('pending-outcome-detail')),
                          if (confirmed) ...[
                            const SizedBox(height: 12),
                            Text(text('此结果只说明本次操作，不代表网站或下载已恢复。',
                                'Completing this operation does not establish website or download recovery.')),
                          ],
                          if (error &&
                              coordinator.storageError == null &&
                              !unsent) ...[
                            const SizedBox(height: 12),
                            Text(text('这次查询未能取得更新。此前的操作记录仍然保留。',
                                'This check could not retrieve an update. The earlier operation record is retained.')),
                          ],
                          if (showVerificationLink &&
                              pending?.isVerification == true &&
                              coordinator.verificationClient != null &&
                              connectionControlsBuilder != null)
                            TextButton.icon(
                                key: const Key('pending-open-verification'),
                                icon: const Icon(Icons.fact_check_outlined),
                                label: Text(text(
                                    '查看验证详情', 'View verification details')),
                                onPressed: () {
                                  final original = pending!;
                                  final nav = Navigator.of(dialogContext);
                                  nav.pop();
                                  nav.push<void>(MaterialPageRoute(
                                      builder: (_) =>
                                          TargetVerificationPage.historical(
                                            client:
                                                coordinator.verificationClient!,
                                            profileID: original.profileId,
                                            profileDisplayName:
                                                original.profileDisplayName,
                                            targetOperations: coordinator,
                                            connectionControlsBuilder:
                                                connectionControlsBuilder,
                                            initialCommand:
                                                original.verificationCommand,
                                          )));
                                }),
                          if (pending != null) ...[
                            const SizedBox(height: 12),
                            ExpansionTile(
                              key: const Key('pending-outcome-details'),
                              tilePadding: EdgeInsets.zero,
                              title: Text(text('查看操作详情', 'Operation details')),
                              children: [
                                Align(
                                    alignment: Alignment.centerLeft,
                                    child: Column(
                                      crossAxisAlignment:
                                          CrossAxisAlignment.start,
                                      children: [
                                        if (!pending.isTemporaryRoute &&
                                            pending.endpoint != null) ...[
                                          Text(
                                              '${pending.target.protocol.toUpperCase()} · ${pending.target.family == 'any' ? text('不限地址族', 'Any address family') : pending.target.family.toUpperCase()}'),
                                          const SizedBox(height: 8),
                                        ],
                                        Text(
                                            '${text('配置', 'Configuration')}: ${pending.profileDisplayName.isEmpty ? pending.profileId : pending.profileDisplayName}'),
                                        const SizedBox(height: 8),
                                        Text(pending.isEnhancementGrant
                                            ? pending.isEnhancementGrantConfirm
                                                ? text('确认换线授权',
                                                    'Confirm rerouting permission')
                                                : text('撤销换线授权',
                                                    'Revoke rerouting permission')
                                            : pending.isEnhancementCache
                                                ? pending
                                                        .isEnhancementCacheClear
                                                    ? text('操作：清除增强学习记录',
                                                        'Action: clear enhancement learning')
                                                    : text('操作：恢复原快照历史',
                                                        'Action: restore original snapshot history')
                                                : pending.isClear
                                                    ? text('操作：清除这个目标的学习记录',
                                                        'Action: clear this target’s learned records')
                                                    : pending.isTemporaryApply
                                                        ? text('操作：临时指定线路',
                                                            'Action: use a temporary route')
                                                        : pending
                                                                .isTemporaryRevoke
                                                            ? text('操作：恢复自动选择',
                                                                'Action: restore automatic routing')
                                                            : pending
                                                                    .isPersistentRepair
                                                                ? text(
                                                                    pending
                                                                            .isPersistentToggle
                                                                        ? (pending.facts.persistentRepairEnabled.command.enabled
                                                                            ? '操作：启用长期修复'
                                                                            : '操作：停用长期修复')
                                                                        : pending
                                                                                .isPersistentApply
                                                                            ? '操作：保存长期修复'
                                                                            : '操作：撤销长期修复',
                                                                    pending
                                                                            .isPersistentToggle
                                                                        ? (pending.facts.persistentRepairEnabled.command.enabled
                                                                            ? 'Action: enable persistent repair'
                                                                            : 'Action: disable persistent repair')
                                                                        : pending
                                                                                .isPersistentApply
                                                                            ? 'Action: save persistent repair'
                                                                            : 'Action: remove persistent repair')
                                                                : pending
                                                                        .isRepairInputDelete
                                                                    ? text(
                                                                        '操作：删除待验证的恢复配置',
                                                                        'Action: delete a restored input')
                                                                    : text(
                                                                        '操作：单目标访问验证',
                                                                        'Action: verify access to one target')),
                                        if (pending.isRepairInputDelete) ...[
                                          Text(
                                              '${text('线路', 'Route')}: ${profileRepairInputPathLabel(pending.facts.profileRepairInputDelete.input)}'),
                                          Text(text('仅删除待验证配置，不改变已有草稿和生效中的修复。',
                                              'Only the pending input is deleted; existing drafts and active repairs are retained.')),
                                        ],
                                        if (pending.isEnhancementGrant) ...[
                                          if (pending.isEnhancementGrantRevoke)
                                            Text(
                                                '${text('授权记录', 'Permission record')}: ${pending.facts.enhancementGrantRevoke.reviewedRecord.recordId}'),
                                          if (pending.enhancementGrantScope
                                              .hasTarget())
                                            Text(
                                                '${pending.enhancementGrantScope.target.rule.kind} ${pending.enhancementGrantScope.target.rule.value} → ${pending.enhancementGrantScope.target.rule.originalAdapter}'),
                                          Text(
                                              '${text('审阅时的组内许可', 'Reviewed within-group permission')}: ${pending.enhancementGrantPermissions.withinOriginalGroup}'),
                                          Text(
                                              '${text('审阅时的其他组', 'Reviewed other groups')}: ${pending.enhancementGrantPermissions.otherGroups.map((g) => g.name).join(', ')}'),
                                          Text(
                                              '${text('代理 → 直连', 'Proxy → DIRECT')}: ${pending.enhancementGrantPermissions.proxyToDirect}'),
                                          Text(
                                              '${text('直连 → 代理', 'DIRECT → proxy')}: ${pending.enhancementGrantPermissions.directToProxy}'),
                                          Text(
                                              '${text('后台比较 / 并发尝试', 'Background comparison / parallel attempts')}: ${pending.enhancementGrantPermissions.backgroundHandshake} / ${pending.enhancementGrantPermissions.hedge}'),
                                          Text(text(
                                              '这些是原审阅的历史信息，不是当前权限、执行或访问成功证明。恢复这里只查询原操作，不会重新授权。',
                                              'This is historical review metadata, not proof of current permission, execution or successful access. Recovery only queries the original action; it cannot grant permission again.')),
                                        ],
                                        if (pending.isPersistentRepair) ...[
                                          Text(
                                              '${text('审核时的线路', 'Reviewed route')}: ${pending.persistentPathLabel}'),
                                          Text('${text('域名', 'Domains')}: ${[
                                            ...pending.persistentScope.domains,
                                            ...pending
                                                .persistentScope.domainSuffixes
                                                .map((v) => text('$v（含子域名）',
                                                    '$v (including subdomains)'))
                                          ].join('、')}'),
                                          Text(
                                              '${text('并且匹配地址', 'And matching addresses')}: ${[
                                            ...pending.persistentScope
                                                .addressPrefixes,
                                            ...pending.persistentScope
                                                .addressProviders
                                          ].join('、')}'),
                                          Text(text('仅后续新连接 · 不修改订阅原文',
                                              'New connections only · Subscription content is retained')),
                                        ],
                                        if (pending.isTemporaryRoute) ...[
                                          Text(
                                              '${text('审核时的线路', 'Reviewed route')}: ${pending.reviewedScopedContext == null ? temporaryPathLabel(context, pending.reviewedPath) : temporaryScopedCandidateLabel(context, pending.reviewedScopedContext!.selectedCandidate)}'),
                                          if (pending.isTemporaryApply)
                                            Text(text(
                                                '持续 ${pending.reviewedDurationSeconds ~/ 60} 分钟 · 仅后续新连接',
                                                '${pending.reviewedDurationSeconds ~/ 60} minutes · new connections only')),
                                        ],
                                        const SizedBox(height: 8),
                                        Text(text(
                                            '完成或移除记录只关闭这条待处理记录，不会撤销线路修改、取消请求或重试下载。',
                                            'Finishing or removing this record only closes this pending item. It does not undo routing changes, cancel requests, or retry downloads.')),
                                      ],
                                    )),
                              ],
                            ),
                          ],
                          if ((coordinator.canEndUnconfirmed ||
                                  (expired && coordinator.canDismiss)) &&
                              reviewed != null)
                            TextButton.icon(
                                key: const Key('pending-end-unconfirmed'),
                                style: TextButton.styleFrom(
                                    foregroundColor: Theme.of(context)
                                        .colorScheme
                                        .onSurfaceVariant),
                                icon:
                                    const Icon(Icons.delete_outline, size: 18),
                                onPressed: () async {
                                  final accepted = await showDialog<bool>(
                                      context: dialogContext,
                                      builder: (confirmContext) {
                                        final confirm = AlertDialog(
                                            scrollable: true,
                                            title: Text(text('移除记录，结果仍未确认',
                                                'Remove record with outcome unconfirmed')),
                                            content: Text(text(
                                                '先前操作可能已经执行。这里只移除这条恢复记录，不会取消请求、撤销更改或重试。移除后可以从访问记录重新检查目标。',
                                                'The earlier operation may already have run. This only removes its recovery record; it does not cancel, undo, or retry it. You can inspect the target again from activity records.')),
                                            actions: [
                                              TextButton(
                                                  onPressed: () =>
                                                      Navigator.pop(
                                                          confirmContext,
                                                          false),
                                                  child: Text(text(
                                                      '保留记录', 'Keep record'))),
                                              FilledButton(
                                                  key: const Key(
                                                      'pending-confirm-end-unconfirmed'),
                                                  onPressed: () =>
                                                      Navigator.pop(
                                                          confirmContext, true),
                                                  child: Text(text('确认移除记录',
                                                      'Confirm removal')))
                                            ]);
                                        final controls =
                                            connectionControlsBuilder;
                                        return controls == null
                                            ? confirm
                                            : connectionAwareDialog(
                                                confirmContext,
                                                controlsBuilder: controls,
                                                child: confirm);
                                      });
                                  if (accepted != true) return;
                                  try {
                                    if (expired) {
                                      await coordinator
                                          .dismissReviewed(reviewed);
                                    } else {
                                      await coordinator
                                          .endUnconfirmedReviewed(reviewed);
                                    }
                                    if (dialogContext.mounted) {
                                      Navigator.pop(dialogContext);
                                    }
                                  } catch (_) {
                                    /* Exact metadata remains on a CAS or storage failure. */
                                  }
                                },
                                label: Text(text(
                                    '移除待确认记录', 'Remove unconfirmed record'))),
                        ]),
                    actions: [
                      TextButton(
                          onPressed: () => Navigator.pop(dialogContext),
                          child: Text(text('返回', 'Back'))),
                      if (pending != null &&
                          (coordinator.storageError != null ||
                              (!confirmed && !unsent && !expired)))
                        FilledButton(
                            key: const Key('pending-query-result'),
                            onPressed:
                                coordinator.busy ? null : coordinator.refresh,
                            child: Text(coordinator.storageError != null
                                ? text('重试读取', 'Retry read')
                                : text('查询结果', 'Check result'))),
                      if (coordinator.canDismiss &&
                          !expired &&
                          reviewed != null)
                        FilledButton(
                            key: const Key('pending-target-dismiss'),
                            onPressed: () async {
                              try {
                                await coordinator.dismissReviewed(reviewed);
                                if (dialogContext.mounted) {
                                  Navigator.pop(dialogContext);
                                }
                              } catch (_) {
                                /* The coordinator retains storage failure and the old record. */
                              }
                            },
                            child: Text(text('完成', 'Done'))),
                    ]);
                final controls = connectionControlsBuilder;
                return controls == null
                    ? content
                    : connectionAwareDialog(context,
                        controlsBuilder: controls, child: content);
              },
            ));
  }
}
