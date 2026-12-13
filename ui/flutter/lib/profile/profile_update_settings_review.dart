import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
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
        comparesExisting
            ? text('暂时无法对比策略、附加规则和应用范围。',
                'Couldn’t compare policies, extra rules or app selection.')
            : text('未提供策略、附加规则和应用范围明细。',
                'No details on policies, extra rules or app selection.'),
        style: Theme.of(context).textTheme.bodySmall,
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
        String expected(String value) => value == 'auto'
            ? text('自动', 'Automatic')
            : isStandardProbeExpectation(value)
                ? value
                : text('自定义条件', 'Custom condition');
        parameterChanges.add(!isStandardProbeExpectation(old.probeExpected) &&
                !isStandardProbeExpectation(next.probeExpected)
            ? text('自定义检查条件已变化。', 'Custom check condition changed.')
            : '${t.probeExpected}: ${expected(old.probeExpected)} → ${expected(next.probeExpected)}');
      }
      change(
        text('带宽采样门槛（字节）', 'Bandwidth sample threshold (bytes)'),
        old.bandwidthBytes,
        next.bandwidthBytes,
      );
      change(text('日志级别', 'Log level'), old.logLevel, next.logLevel);
    }
    final old = comparesExisting ? before : null;
    // A rule or app selection may change without changing its count. Show
    // the count only once and always use the host's comparison for its badge.
    Widget summary(
        String id, String name, String? before, String current, bool? changed,
        {String unit = ''}) {
      final value =
          before == null || before == current ? current : '$before → $current';
      final theme = Theme.of(context).textTheme;
      final description = Text('$name · $value$unit',
          style: theme.bodyMedium?.copyWith(height: 1.35));
      final badge = Container(
        decoration: BoxDecoration(
          color: changed == true
              ? const Color(0xffeaf2ff)
              : const Color(0xfff1f5f9),
          borderRadius: BorderRadius.circular(8),
        ),
        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
        child: Text(
            switch (changed) {
              true => text('有变化', 'Changed'),
              false => text('未变化', 'Unchanged'),
              null => text('待确认', 'Unconfirmed'),
            },
            style: theme.labelMedium?.copyWith(
                fontWeight: FontWeight.w700,
                color: changed == true
                    ? NetPilotTheme.navigation
                    : NetPilotTheme.graphMuted)),
      );
      final stack = MediaQuery.textScalerOf(context).scale(1) > 1.25 ||
          MediaQuery.sizeOf(context).width < 340;
      return Padding(
          key: ValueKey('profile-setting-$id'),
          padding: const EdgeInsets.symmetric(vertical: 4),
          child: before == null
              ? description
              : stack
                  ? Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [description, const SizedBox(height: 4), badge])
                  : Row(children: [
                      Expanded(child: description),
                      const SizedBox(width: 8),
                      badge
                    ]));
    }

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
        summary(
            'policy',
            t.policy,
            oldPolicy == null ? null : policyName(oldPolicy),
            policyName(policy),
            policyChanged),
        summary(
            'rules',
            text('附加规则', 'Extra rules'),
            old?.overlayRuleCount.toString(),
            after.overlayRuleCount.toString(),
            preview.overlayRulesChanged,
            unit: text(' 条', '')),
        summary('apps', text('应用范围', 'Apps'), old == null ? null : scope(old),
            scope(after), preview.appScopeSelectionChanged),
        if (policy.compatibility != RoutingPolicyCompatibilityView.applicable ||
            policy.migrationState ==
                RoutingPolicyMigrationStateView.legacyHostPreferenceRequired ||
            policy.dynamicRulesEnabled == null ||
            policy.issues.isNotEmpty)
          Text(
            text(
              '策略仍需检查。连接前请到策略页处理兼容或迁移问题。',
              'This policy needs review. Resolve compatibility or migration in Policy before connecting.',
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
