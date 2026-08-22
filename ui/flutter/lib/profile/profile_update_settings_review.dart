import 'package:flutter/material.dart';

import '../app_strings.dart';
import '../bridge/daily_use_models.dart';
import '../bridge/models.dart';

/// Displays only the exact Core preview. It never reads a backup or YAML body.
class ProfileUpdateSettingsReview extends StatelessWidget {
  const ProfileUpdateSettingsReview({
    super.key,
    required this.preview,
    required this.comparesExisting,
  });

  final ProfileUpdatePreviewView preview;
  final bool comparesExisting;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    String text(String zh, String en) => t.isZh ? zh : en;
    final before = preview.currentSettings;
    final after = preview.candidateSettings;
    if (after == null ||
        comparesExisting &&
            (before == null ||
                preview.overlayRulesChanged == null ||
                preview.appScopeSelectionChanged == null)) {
      return Text(
        text(
          '设置对比暂不可用，不能确认策略、附加规则和应用范围是否相同。',
          'Settings comparison is unavailable. Policy, extra rules, and application scope could not be compared.',
        ),
      );
    }

    String policyName(RoutingPolicyBundleView policy) {
      if (policy.mode == RoutingPolicyModeView.custom) return t.customStrategy;
      final ref = policy.builtIn;
      return ref == null
          ? text('策略未确认', 'Policy unconfirmed')
          : t.policyName(ref.id);
    }

    String scope(
      ProfileUpdateSettingsSummaryView settings,
    ) =>
        switch (settings.appScopeMode) {
          'all' => text('所有应用', 'All applications'),
          'include' => text(
              '仅选中的 ${settings.appScopePackageCount} 个应用',
              'Only ${settings.appScopePackageCount} selected ${settings.appScopePackageCount == 1 ? 'application' : 'applications'}',
            ),
          'exclude' => text(
              '绕过选中的 ${settings.appScopePackageCount} 个应用',
              'Bypass ${settings.appScopePackageCount} selected ${settings.appScopePackageCount == 1 ? 'application' : 'applications'}',
            ),
          _ => text('范围未知', 'Unknown scope'),
        };
    String status(bool? changed) => switch (changed) {
          true => text('（设置已变化）', ' (settings changed)'),
          false => text('（未变化）', ' (unchanged)'),
          null => text('（变化待确认）', ' (change unconfirmed)'),
        };
    final oldPolicy = comparesExisting ? before?.routingPolicy : null;
    final policy = after.routingPolicy;
    final policyChanged = oldPolicy != null &&
        (oldPolicy.mode != policy.mode ||
            oldPolicy.builtIn?.id != policy.builtIn?.id ||
            oldPolicy.builtIn?.version != policy.builtIn?.version ||
            oldPolicy.dynamicRulesEnabled != policy.dynamicRulesEnabled ||
            !runtimePolicyViewsEqual(
              oldPolicy.runtimePolicy,
              policy.runtimePolicy,
            ));
    final parameterChanges = <String>[];
    if (oldPolicy != null && policyChanged) {
      final old = oldPolicy.runtimePolicy;
      final next = policy.runtimePolicy;
      void change(String label, Object? left, Object? right) {
        if (left != right) {
          parameterChanges.add(
            '$label: ${left ?? text('无', 'None')} → ${right ?? text('无', 'None')}',
          );
        }
      }

      String enabled(bool? value) => value == null
          ? text('待确认', 'Unconfirmed')
          : value
              ? t.enabled
              : t.disabled;
      change(
        text('模板版本', 'Template version'),
        oldPolicy.builtIn?.version,
        policy.builtIn?.version,
      );
      change(
        text('自动选路', 'Automatic routing'),
        enabled(old.enabled),
        enabled(next.enabled),
      );
      change(
        text('附加规则开关', 'Extra rules'),
        enabled(oldPolicy.dynamicRulesEnabled),
        enabled(policy.dynamicRulesEnabled),
      );
      change(
        text('选择偏好', 'Selection preference'),
        t.strategy(old.strategy),
        t.strategy(next.strategy),
      );
      final pathsChanged = old.candidatePaths.length !=
              next.candidatePaths.length ||
          Iterable<int>.generate(old.candidatePaths.length).any(
            (index) =>
                next.candidatePaths[index].key != old.candidatePaths[index].key,
          );
      if (pathsChanged) {
        parameterChanges.add(
          text(
            '候选路径: ${old.candidatePaths.length} → ${next.candidatePaths.length}（选择或顺序已变化）',
            'Candidate paths: ${old.candidatePaths.length} → ${next.candidatePaths.length} (selection or order changed)',
          ),
        );
      }
      change(
        text('记忆时间（秒）', 'Retention (seconds)'),
        old.cacheTtlSeconds,
        next.cacheTtlSeconds,
      );
      change(t.suspectThreshold, old.suspectThreshold, next.suspectThreshold);
      change(
        text('探测超时（毫秒）', 'Probe timeout (milliseconds)'),
        old.probeTimeoutMs,
        next.probeTimeoutMs,
      );
      if (old.probeExpected != next.probeExpected) {
        bool standard(String value) =>
            value == 'auto' ||
            RegExp(r'^[1-5][0-9]{2}(?:[-,][1-5][0-9]{2})*$').hasMatch(value);
        String expected(String value) => value == 'auto'
            ? text('自动', 'Automatic')
            : standard(value)
                ? value
                : text('自定义条件', 'Custom condition');
        parameterChanges.add(!standard(old.probeExpected) &&
                !standard(next.probeExpected)
            ? text('自定义检查条件已变化。', 'Custom check condition changed.')
            : '${t.probeExpected}: ${expected(old.probeExpected)} → ${expected(next.probeExpected)}${status(true)}');
      }
      change(
        text('带宽采样门槛（字节）', 'Bandwidth sample threshold (bytes)'),
        old.bandwidthBytes,
        next.bandwidthBytes,
      );
      change(text('日志级别', 'Log level'), old.logLevel, next.logLevel);
    }
    final old = comparesExisting ? before : null;
    return Column(
      key: const Key('profile-update-settings-review'),
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(
          text('将应用的设置', 'Settings to apply'),
          style: Theme.of(context).textTheme.titleSmall,
        ),
        const SizedBox(height: 6),
        Text(
          oldPolicy == null
              ? '${t.policy}: ${policyName(policy)}'
              : '${t.policy}: ${policyName(oldPolicy)} → ${policyName(policy)}${status(policyChanged)}',
        ),
        Text(
          old == null
              ? text(
                  '附加规则: ${after.overlayRuleCount} 条',
                  'Extra rules: ${after.overlayRuleCount}',
                )
              : text(
                  '附加规则: ${old.overlayRuleCount} → ${after.overlayRuleCount} 条${status(preview.overlayRulesChanged)}',
                  'Extra rules: ${old.overlayRuleCount} → ${after.overlayRuleCount}${status(preview.overlayRulesChanged)}',
                ),
        ),
        Text(
          old == null
              ? text(
                  '应用范围: ${scope(after)}',
                  'Application scope: ${scope(after)}',
                )
              : text(
                  '应用范围: ${scope(old)} → ${scope(after)}${status(preview.appScopeSelectionChanged)}',
                  'Application scope: ${scope(old)} → ${scope(after)}${status(preview.appScopeSelectionChanged)}',
                ),
        ),
        if (policy.compatibility != RoutingPolicyCompatibilityView.applicable ||
            policy.migrationState ==
                RoutingPolicyMigrationStateView.legacyHostPreferenceRequired ||
            policy.dynamicRulesEnabled == null ||
            policy.issues.isNotEmpty)
          Text(
            text(
              '策略仍需检查。“未变化”仅指设置；连接前请到策略页面处理兼容或迁移状态。',
              'This policy needs review. “Unchanged” refers only to settings. Resolve compatibility or migration in Policy before connecting.',
            ),
          ),
        if (parameterChanges.isNotEmpty)
          ExpansionTile(
            key: const Key('profile-update-policy-settings-details'),
            tilePadding: EdgeInsets.zero,
            expandedCrossAxisAlignment: CrossAxisAlignment.start,
            title: Text(text('查看策略参数变化', 'View policy parameter changes')),
            children: parameterChanges.map((change) => Text(change)).toList(),
          ),
      ],
    );
  }
}
