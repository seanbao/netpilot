import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';

void main() {
  const zh = AppStrings(AppLanguage.zh);
  const en = AppStrings(AppLanguage.en);

  test('actual connection evidence keeps one user-directed route', () {
    const route = [
      'DomainSuffix,openai.com',
      'OpenAI',
      'tokyo-reality',
    ];

    expect(
      zh.domainInsightActualRoute(route),
      '实际连接证据：DomainSuffix,openai.com → OpenAI → tokyo-reality',
    );
    expect(
      en.domainInsightActualRoute(route),
      'Actual connection evidence: DomainSuffix,openai.com → OpenAI → tokyo-reality',
    );
    expect(zh.domainInsightFixedPathBoundary('OpenAI'),
        contains('NetPilot 不会改选其他出口'));
  });
  const internalValue = '__internal_machine_value__';

  test('unknown machine values never become user-facing labels', () {
    final labels = <String>[
      zh.policyName(internalValue),
      zh.runtimeConnectionState(internalValue),
      zh.matchKindLabel(internalValue),
      zh.strategy(internalValue),
      zh.runtimeLogLevelLabel(internalValue),
      zh.cacheReason(internalValue),
      zh.cacheSourceValue(internalValue),
      zh.runtimeChangeKind(internalValue),
      zh.runtimeChangeAction(internalValue),
      zh.runtimeRollbackAction(internalValue),
      zh.runtimeRuleSourceValue(internalValue),
      zh.pathSourceLabel(internalValue),
    ];

    expect(labels, everyElement(isNot(contains(internalValue))));
  });

  test('unknown errors keep the failure boundary without leaking internals',
      () {
    expect(zh.bridgeError(internalValue), isNot(contains(internalValue)));
    expect(zh.statusMessage(internalValue), isNot(contains(internalValue)));
    expect(zh.pathProbeError(internalValue), isNot(contains(internalValue)));
    expect(
      zh.runtimeFailureReason(internalValue),
      '未分类失败（原始详情见诊断报告）',
    );
    expect(
      zh.statusMessage(
        'event: terminal=RejectedCapacity claim=secret; $internalValue',
      ),
      isNot(contains('secret')),
    );
    expect(
      zh.runtimeApplyFailed(internalValue),
      isNot(contains(internalValue)),
    );
    expect(
      zh.diagnosticAndroidProcessExit('other', internalValue),
      isNot(contains(internalValue)),
    );
  });

  test('known errors explain the user action precisely', () {
    expect(
      zh.bridgeError(
          'parse clash yaml: yaml: line 12: did not find expected key'),
      'YAML 第 12 行格式错误，请检查缩进、冒号和列表符号。',
    );
    expect(
      zh.runtimeFailureReason('closed without downstream traffic'),
      contains('不等同于确定失败'),
    );
    expect(
      en.runtimeFailureReason('pre-connect candidate failed before winner'),
      contains('another path may have succeeded'),
    );
  });

  test('routing copy states the YAML boundary and avoids success overclaim',
      () {
    expect(zh.adaptiveRoutingInactiveBody, contains('先按原配置运行'));
    expect(zh.adaptiveRoutingInactiveBody, contains('明确授权'));
    expect(zh.adaptiveRoutingInactiveBody, contains('拒绝、固定路径和本地访问边界不会被覆盖'));
    expect(en.adaptiveRoutingInactiveBody, contains('destination evidence'));
    expect(
        en.adaptiveRoutingInactiveBody,
        contains(
            'Rejection, fixed paths and local access boundaries remain enforced'));
    expect(zh.adaptiveRoutingInactiveBody, contains('新连接'));
    expect(zh.adaptiveRoutingOptimized, isNot(contains('已自动优化')));
    expect(zh.adaptiveRoutingOptimizedBody, contains('仍以实际连接结果为准'));
  });

  test('transport and fallback copy does not imply TCP behavior for UDP', () {
    expect(zh.directThenProxy, contains('TCP 建连失败尝试代理'));
    expect(zh.proxyThenDirect, contains('TCP 建连失败尝试直连'));
    expect(zh.helpStrategies, contains('普通 UDP 会话沿用一条路径'));
    expect(zh.helpStrategies, contains('关闭原套接字后依次重试'));
    expect(zh.helpStrategies, contains('遇到 0-RTT 即停止重试'));
    expect(en.helpStrategies, contains('Ordinary UDP keeps one association'));
    expect(en.helpStrategies, contains('after the old socket closes'));
    expect(en.helpStrategies, contains('0-RTT disables the retry'));
  });

  test('privacy copy names each surface instead of hiding visible evidence',
      () {
    expect(zh.privacyRedactionBoundary, contains('原始 YAML'));
    expect(zh.privacyRedactionBoundary, contains('访问记录'));
    expect(zh.privacyRedactionBoundary, contains('系统诊断'));
    expect(zh.privacyRedactionBoundary, contains('完整诊断导出'));
    expect(zh.privacyRedactionBoundary, contains('摘要导出'));
    expect(zh.diagnosticExportFullEvidenceBody, isNot(contains('opaque')));
    expect(zh.diagnosticExportFullEvidenceBody, contains('分享前请自行确认'));
  });

  test('compatibility field names do not become user-facing behavior claims',
      () {
    expect(zh.routingReloaded, isNot(contains('重载')));
    expect(
      zh.statusMessage('reload applied: compatibility field'),
      '运行配置变更已应用，将影响后续新连接',
    );
    expect(zh.bridgeError('profile_id is required'), isNot(contains('ID')));
  });

  test('runtime history summaries are localized and hide internal ids', () {
    expect(
      zh.runtimeChangeSummary(
        'selected_path=AUTO strategy=balanced samples=2',
      ),
      '根据 2 条样本选择 AUTO；策略：均衡',
    );
    expect(
      zh.runtimeChangeSummary(
        'restored_path=DIRECT source_change=private-change-id',
      ),
      '恢复了 DIRECT 的路径学习',
    );
    expect(
      zh.runtimeChangeSummary(internalValue),
      isNot(contains(internalValue)),
    );
  });

  test('retained transfer baseline copy is localized without a speed claim',
      () {
    expect(
      zh.cacheReason('transfer_baseline_retained'),
      '未证实下载更快，保持现有路径',
    );
    expect(
      en.cacheReason('transfer_baseline_retained'),
      'No confirmed transfer improvement; keeping the established path',
    );
    for (final strings in [zh, en]) {
      expect(
        strings.cacheReason('transfer_baseline_retained'),
        isNot(contains('transfer_baseline_retained')),
      );
      expect(
        strings.cacheReason('transfer_baseline_retained'),
        isNot(strings.cacheReason('target_transfer_preferred')),
      );
    }
  });

  test('relative expiry uses the selected language', () {
    final now = DateTime.fromMillisecondsSinceEpoch(1000 * 1000);
    expect(zh.relativeExpiry(1060, now: now), '1 分钟');
    expect(en.relativeExpiry(4600, now: now), '1 hr');
  });

  test('Chinese diagnostic narratives use readable localized time units', () {
    final message = zh.diagnosticUiPreviousSessionUnclean(
      11100,
      1172900,
      'running',
    );

    expect(message, contains('11.1 秒'));
    expect(message, contains('19.5 分钟'));
    expect(message, isNot(contains('1172.9s')));
  });

  test('known profile warnings explain their effect', () {
    expect(
      zh.profileWarning('no proxies found'),
      '未找到代理节点；仅直连配置仍可能可用。',
    );
    expect(
      zh.profileWarning('unsupported type "tuic"'),
      '配置包含当前版本不支持的节点类型“tuic”；该节点不会参与运行。',
    );
  });
}
