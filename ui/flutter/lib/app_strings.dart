import 'package:flutter/widgets.dart';

import 'diagnostics/system_diagnostics.dart';

enum AppLanguage { en, zh }

AppLanguage appLanguageFromCode(String value) {
  final primaryTag = value.trim().toLowerCase().split('-').first;
  return primaryTag == 'en' ? AppLanguage.en : AppLanguage.zh;
}

extension AppLanguageCode on AppLanguage {
  String get code => this == AppLanguage.en ? 'en' : 'zh';
}

class AppStringsScope extends InheritedWidget {
  const AppStringsScope({
    super.key,
    required this.language,
    required this.onLanguageChanged,
    required super.child,
  });

  final AppLanguage language;
  final ValueChanged<AppLanguage> onLanguageChanged;

  AppStrings get strings => AppStrings(language);

  static AppStringsScope of(BuildContext context) {
    final scope = context.dependOnInheritedWidgetOfExactType<AppStringsScope>();
    assert(scope != null, 'AppStringsScope is missing');
    return scope!;
  }

  @override
  bool updateShouldNotify(AppStringsScope oldWidget) {
    return language != oldWidget.language;
  }
}

extension AppStringsContext on BuildContext {
  AppStrings get t => AppStringsScope.of(this).strings;
  AppLanguage get appLanguage => AppStringsScope.of(this).language;
  ValueChanged<AppLanguage> get setAppLanguage =>
      AppStringsScope.of(this).onLanguageChanged;
}

class AppStrings {
  const AppStrings(this.language);

  final AppLanguage language;

  bool get isZh => language == AppLanguage.zh;

  String get languageName => isZh ? '中文' : 'English';
  String get switchLanguage => isZh ? 'Switch to English' : '切换到中文';
  String get settings => isZh ? '设置' : 'Settings';
  String get closeSettings => isZh ? '关闭设置' : 'Close settings';
  String get quickSettings => isZh ? '快捷设置' : 'Quick Settings';
  String get quickSettingsHintTitle =>
      isZh ? '以后可从系统下拉启停' : 'Connect from the system shade next time';
  String get quickSettingsHintBody => isZh
      ? '把 NetPilot 添加到 Android 控制中心，无需先打开 App，也能启动或停止连接。'
      : 'Add NetPilot to Android Quick Settings to start or stop without opening the app first.';
  String get quickSettingsViewGuide => isZh ? '查看添加方法' : 'View setup';
  String get quickSettingsAcknowledge => isZh ? '知道了' : 'Got it';
  String get quickSettingsSettingsBenefit => isZh
      ? '添加后，无需打开 App，也可从系统下拉面板启动或停止连接。'
      : 'Once added, start or stop the connection from the system shade without opening the app.';
  String get quickSettingsSettingsSteps => isZh
      ? '添加方法：展开系统控制中心，进入“编辑磁贴”或铅笔入口，找到 NetPilot，并拖到常用区域。不同品牌的入口名称可能不同。'
      : 'To add it, expand Quick Settings, open Edit tiles (often a pencil icon), find NetPilot, and drag it into the active area. Labels vary by device.';
  String get quickSettingsSettingsBoundary => isZh
      ? '磁贴与 App 共用同一连接状态。这里记录“你已看过说明”，不代表系统已经确认磁贴位置。'
      : 'The tile and app share one connection state. Acknowledging this guide does not mean Android has confirmed where the tile is placed.';
  String get privacyAndData => isZh ? '数据与隐私' : 'Data and privacy';
  String get privacyLocalStorage => isZh
      ? '配置、规则和运行记录默认写入 App 私有存储。'
      : 'Profiles, rules, and runtime records are written to app-private storage by default.';
  String get privacyRemoteFlows => isZh
      ? '实际流量、DNS、配置中的远程规则来源、路径探测和你主动导出的诊断文件，可能访问远程端点或离开设备。'
      : 'Traffic, DNS, remote rule sources in a profile, path probes, and diagnostics you explicitly export may reach remote endpoints or leave the device.';
  String get privacyRedactionBoundary => isZh
      ? '普通界面和诊断摘要不展示节点密钥、订阅凭据或逐条域名；脱敏不等于匿名化。'
      : 'Ordinary screens and diagnostic summaries omit node secrets, subscription credentials, and per-record domains. Redaction is not anonymization.';
  String get diagnosticsData => isZh ? '诊断数据' : 'Diagnostic data';
  String get diagnosticsDataSettingsBody => isZh
      ? '可在“高级 > 诊断”选择摘要或完整连接证据、导出报告，并清除本机保留的诊断数据。'
      : 'In Advanced > Diagnostics, choose summary or full connection evidence, export a report, or clear retained diagnostics.';
  String get aboutNetPilot => isZh ? '关于 NetPilot' : 'About NetPilot';
  String get openSourceLicenses => isZh ? '开源许可证' : 'Open-source licenses';
  String get openSourceLicensesBody => isZh
      ? 'NetPilot 自有代码采用 GPL-3.0-only；完整许可证和第三方声明已包含在 App 中。'
      : 'NetPilot-owned code uses GPL-3.0-only. The complete license and third-party notices are included in the app.';
  String get licenseNoWarranty => isZh
      ? '本软件不提供任何担保；详情见 GPL-3.0-only。'
      : 'This software comes with no warranty; see GPL-3.0-only for details.';
  String get previewLabel => isZh ? '预览版' : 'Preview';
  String get previewStageNotice => isZh
      ? 'NetPilot 目前处于预览发布阶段，测试覆盖仍不全面。请勿用于关键生产网络；升级前请备份配置，并以实际访问结果为准。'
      : 'NetPilot is a preview release with incomplete test coverage. Do not use it on critical production networks; back up profiles before upgrades and verify with real traffic.';
  String get productAdvantage => isZh
      ? 'NetPilot 保留原配置的静态规则，并在明确边界内为后续新连接提供可解释的本地选路、快速回退和诊断。'
      : 'NetPilot preserves static profile rules and adds explainable local routing, bounded fallback, and diagnostics for new connections within explicit boundaries.';
  String get productBoundary => isZh
      ? 'NetPilot 不提供节点、订阅市场或代理服务；它管理你已有的有效配置。'
      : 'NetPilot does not provide nodes, a subscription marketplace, or a proxy service. It manages a valid profile you already have.';
  String get versionInformation => isZh ? '版本信息' : 'Version';
  String get versionInformationUnavailable =>
      isZh ? '版本信息暂不可用' : 'Version information unavailable';
  String versionInformationValue(String name, int? code) =>
      code == null ? name : '$name ($code)';
  String get control => isZh ? '控制' : 'Control';
  String get home => isZh ? '首页' : 'Home';
  String get advanced => isZh ? '高级' : 'Advanced';
  String get advancedWorkspace => isZh ? '高级工作区' : 'Advanced workspace';
  String get profiles => isZh ? 'Profile' : 'Profiles';
  String get policyAndPaths => isZh ? '策略与路径' : 'Policy & paths';
  String get policy => isZh ? '策略' : 'Policy';
  String get connectionProtected => isZh ? '连接已保护' : 'Connection protected';
  String get connectionStopped => isZh ? '尚未连接' : 'Not connected';
  String get homeReady => isZh ? '已准备' : 'Ready';
  String get connectionFailed => isZh ? '连接需要处理' : 'Connection needs attention';
  String get simpleHealthProfileRequired => isZh
      ? '导入可用配置后即可检查网络状态'
      : 'Import a working profile to check network status';
  String get simpleHealthReady => isZh
      ? '配置已就绪，连接后检查网络状态'
      : 'Profile ready; connect to check network status';
  String get simpleHealthPending =>
      isZh ? '正在建立连接，请稍候' : 'Establishing the connection';
  String get simpleHealthRunning => isZh
      ? 'VPN 运行资源已就绪；请以实际访问结果为准'
      : 'VPN runtime resources are ready; confirm with real traffic';
  String get simpleHealthRunningUnhealthy => isZh
      ? 'VPN 已连接，但部分运行资源尚未就绪'
      : 'VPN is connected, but some runtime resources are not ready';
  String get simpleHealthError => isZh
      ? '连接出现问题；可重试或进入高级诊断'
      : 'Connection problem; retry or open Advanced diagnostics';
  String get currentStrategy => isZh ? '当前策略' : 'Current strategy';
  String get chooseStrategy => isZh ? '选择策略' : 'Choose a strategy';
  String get chooseStrategyHint => isZh
      ? '选择适合当前任务的内置策略；高级参数可在“高级 > 策略”中调整。'
      : 'Choose a built-in strategy for the task. Advanced parameters remain under Advanced > Policy.';
  String get builtInStrategy => isZh ? '内置策略' : 'Built-in policy';
  String get customStrategy => isZh ? '自定义策略' : 'Custom policy';
  String get customStrategyDescription =>
      isZh ? '高级策略参数已经单独调整' : 'Advanced policy parameters have been customized';
  String get searchPaths => isZh ? '搜索路径' : 'Search paths';
  String get strategyLoading => isZh ? '正在加载策略' : 'Loading strategies';
  String get strategyLoadingBody =>
      isZh ? '正在读取 Core 中的当前策略' : 'Reading the current policy from Core';
  String get strategyUnavailable => isZh ? '策略暂时不可用' : 'Strategies unavailable';
  String get strategySyncRequired =>
      isZh ? '当前策略待同步' : 'Current policy needs sync';
  String get strategySyncRequiredBody => isZh
      ? '暂时无法确认当前策略，重新同步后再选择'
      : 'The current policy cannot be confirmed yet. Sync it before selecting another policy.';
  String get refreshStrategy => isZh ? '重新同步' : 'Sync again';
  String get viewStrategy => isZh ? '查看策略' : 'View policy';
  String get strategyProfileChanged => isZh
      ? '配置内容已经变化，请检查当前候选路径'
      : 'The profile changed. Review the current candidate paths.';
  String get strategyTemplateUnavailable => isZh
      ? '原内置策略版本暂时不可用，请重新选择'
      : 'The selected built-in policy version is unavailable. Choose another policy.';
  String get strategyMigrationRequired => isZh
      ? '当前策略正在迁移，请重新同步'
      : 'The current policy is being migrated. Sync it again.';
  String get strategyNeedsPath =>
      isZh ? '需在高级模式选择路径' : 'Choose a path in Advanced';
  String moreStrategies(int count) =>
      isZh ? '更多策略（$count）' : 'More strategies ($count)';
  String get collapseMoreStrategies =>
      isZh ? '收起更多策略' : 'Show fewer strategies';
  String get useThisStrategy => isZh ? '使用此策略' : 'Use this strategy';
  String get strategyChangeConfirm => isZh
      ? '将提交新的策略设置，并为后续新连接更新选路方案；VPN 不会因此中断。'
      : 'This updates routing for new connections without interrupting the VPN.';
  String get adaptiveRouting => isZh ? '自动选路' : 'Adaptive routing';
  String get adaptiveRoutingUnavailable =>
      isZh ? '选路状态待同步' : 'Routing status needs sync';
  String get adaptiveRoutingUnavailableBody => isZh
      ? '暂时无法确认统一策略模型，重新同步后会继续。'
      : 'The unified policy model cannot be confirmed yet. Sync to continue.';
  String get adaptiveRoutingInactive =>
      isZh ? '连接后自动选择合适路径' : 'Connect to choose a suitable path';
  String get adaptiveRoutingInactiveBody => isZh
      ? 'NetPilot 会在当前配置范围内为新连接选择最佳已知可用路径。'
      : 'NetPilot will choose the best known available path within this profile.';
  String get adaptiveRoutingLearning =>
      isZh ? '正在了解当前网络' : 'Learning this network';
  String get adaptiveRoutingLearningBody => isZh
      ? '先使用可用路径，并结合真实连接结果持续更新。'
      : 'Using an available path while learning from real connections.';
  String get adaptiveRoutingOptimized =>
      isZh ? '已自动优化' : 'Automatically optimized';
  String get adaptiveRoutingOptimizedBody => isZh
      ? '后续新连接会使用当前最佳已知路径。'
      : 'New connections will use the current best known path.';
  String get adaptiveRoutingUsingAvailablePath =>
      isZh ? '当前网络波动，正在使用可用路径' : 'Network changed; using an available path';
  String get adaptiveRoutingUsingAvailablePathBody => isZh
      ? '主路径未及时建立时，备用路径已在发送业务数据前接管。'
      : 'A backup path took over before application data was sent.';
  String get adaptiveRoutingNoEligiblePath =>
      isZh ? '允许的路径暂不可用' : 'Allowed paths are currently unavailable';
  String get adaptiveRoutingNoEligiblePathBody => isZh
      ? '保留上一份可用方案，并继续检测路径恢复情况。'
      : 'Keeping the previous usable plan while checking for recovery.';
  String get adaptiveRoutingRetainedPlan =>
      isZh ? '继续使用上一份可用方案' : 'Keeping the previous usable plan';
  String get adaptiveRoutingRetainedPlanBody => isZh
      ? '本次选路更新未完成，现有 VPN 连接不受影响。'
      : 'The latest routing refresh did not finish; the VPN remains available.';
  String get routingModelUpgrade =>
      isZh ? '策略模型可升级' : 'Policy model update available';
  String get routingModelUpgradeBody => isZh
      ? '已生成统一选路预览。升级后策略名称和选路行为保持不变；若提交失败，将继续使用当前版本。'
      : 'A unified-routing preview is ready. The policy name and behavior stay the same; a failed commit keeps the current version.';
  String routingModelVersion(int source, int target) => isZh
      ? '当前模型 v$source → 统一模型 v$target'
      : 'Current model v$source → unified model v$target';
  String get reviewUpgrade => isZh ? '查看升级' : 'Review update';
  String get applyUpgrade => isZh ? '完成升级' : 'Apply update';
  String get equivalentBehavior =>
      isZh ? '选路行为一致' : 'Equivalent routing behavior';
  String get unifiedPolicyModel => isZh ? '统一策略模型' : 'Unified policy model';
  String get policyModelState => isZh ? '模型状态' : 'Model state';
  String policyModelApplied(int version) =>
      isZh ? '统一模型 v$version 已应用' : 'Unified model v$version applied';
  String policyModelPreview(int source, int target) =>
      isZh ? '等待确认 v$source → v$target' : 'Review required v$source → v$target';
  String get adaptiveScope => isZh ? '自适应范围' : 'Adaptive scope';
  String get fallbackOnlyScope =>
      isZh ? '最终兜底与未知流量' : 'Final fallback and unknown traffic';
  String get selectedRulesScope =>
      isZh ? '最终兜底与已选择规则' : 'Final fallback and selected rules';
  String get routingExecution => isZh ? '执行方式' : 'Enforcement';
  String get automaticEnforcement => isZh ? '自动应用' : 'Automatic';
  String get observeOnlyEnforcement => isZh ? '仅观察' : 'Observe only';
  String allowedPathCount(int count) =>
      isZh ? '$count 条允许路径' : '$count allowed paths';
  String get preconnectFallbackEnabled =>
      isZh ? '连接建立前可快速切换' : 'Fast pre-connect fallback';
  String get fixedSinglePath => isZh ? '固定单一路径' : 'Fixed single path';
  String get currentRoutePlan => isZh ? '当前选路方案' : 'Current RoutePlan';
  String get routingDetails => isZh ? '选路详情' : 'Routing details';
  String get routingDetailsBody => isZh
      ? '查看统一策略模型和当前选路方案。'
      : 'View the unified policy model and current RoutePlan.';
  String get primaryPath => isZh ? '主路径' : 'Primary path';
  String get secondaryPath => isZh ? '备用路径' : 'Backup path';
  String get noSecondaryPath => isZh ? '未启用' : 'Not enabled';
  String get routeConfidence => isZh ? '置信度' : 'Confidence';
  String get routePlanGeneration => isZh ? '方案代次' : 'Plan generation';
  String get networkContext => isZh ? '网络上下文' : 'Network context';
  String get validUntil => isZh ? '有效至' : 'Valid until';
  String get routeConstraint => isZh ? '规则边界' : 'Rule boundary';
  String get routeReason => isZh ? '选择原因' : 'Selection reason';
  String routeReasonSummary(String reason) =>
      isZh ? '选择原因：$reason' : 'Selection reason: $reason';
  String get directRoute => isZh ? '直连' : 'Direct';
  String newConnectionRouteSummary(String primary, String? secondary) => isZh
      ? '新连接首选：$primary${secondary == null ? '' : ' · 备用：$secondary'}'
      : 'New connections prefer $primary${secondary == null ? '' : ' · Backup: $secondary'}';
  String retainedRouteSummary(String primary, String? secondary) => isZh
      ? '上一方案首选：$primary${secondary == null ? '' : ' · 备用：$secondary'}'
      : 'Previous plan prefers $primary${secondary == null ? '' : ' · Backup: $secondary'}';
  String recentFallbackRouteSummary(String winner) =>
      isZh ? '最近一次新连接：$winner已接管' : 'Latest new connection: $winner took over';
  String get routeReasonFixed =>
      isZh ? '由固定路径规则指定' : 'Selected by a fixed-path rule';
  String get routeReasonOnlyEligible =>
      isZh ? '当前只有这条路径可用' : 'This is the only currently eligible path';
  String get routeReasonBestKnown =>
      isZh ? '综合当前速度与可用性' : 'Best known balance of speed and availability';
  String get routeReasonPreference =>
      isZh ? '按你的路径偏好选择' : 'Selected from your path preference';
  String get routeReasonStablePrevious => isZh
      ? '保持上一条稳定路径，避免频繁切换'
      : 'Keeps the previous stable path to avoid churn';
  String get createCustomPolicy => isZh ? '创建自定义策略' : 'Create custom policy';
  String get createCustomPolicyConfirm => isZh
      ? '修改内置策略参数会创建独立的自定义策略，内置模板本身不会改变。'
      : 'Editing a built-in policy creates an independent custom policy; the template is unchanged.';
  String policyName(String id) => switch (id) {
        'smart-balanced-v1' => isZh ? '智能均衡' : 'Smart balance',
        'low-latency-v1' => isZh ? '低延迟' : 'Low latency',
        'stable-v1' => isZh ? '稳定优先' : 'Stable',
        'large-transfer-v1' => isZh ? '大流量' : 'Large transfer',
        'direct-first-v1' => isZh ? '直连优先' : 'Direct first',
        'proxy-first-v1' => isZh ? '代理优先' : 'Proxy first',
        _ => id,
      };
  String policyDescription(String id) => switch (id) {
        'smart-balanced-v1' =>
          isZh ? '自动兼顾速度与可用性' : 'Balances speed and availability',
        'low-latency-v1' =>
          isZh ? '优先选择响应更快的路径' : 'Prefers faster response paths',
        'stable-v1' =>
          isZh ? '减少频繁切换，失败后自动恢复' : 'Avoids churn and recovers after failures',
        'large-transfer-v1' =>
          isZh ? '优先选择高吞吐路径' : 'Prefers higher-throughput paths',
        'direct-first-v1' =>
          isZh ? '可直连时优先直连' : 'Prefers direct when available',
        'proxy-first-v1' =>
          isZh ? '优先使用所选代理路径' : 'Prefers the selected proxy path',
        _ => '',
      };
  String get rules => isZh ? '规则' : 'Rules';
  String get diagnostics => isZh ? '诊断' : 'Diagnostics';
  String get config => isZh ? '配置' : 'Config';
  String get netpilot => 'NetPilot';
  String get import => isZh ? '导入' : 'Import';
  String get importProfile => isZh ? '导入配置' : 'Import profile';
  String get savedProfiles => isZh ? '已保存配置' : 'Saved profiles';
  String get activeProfile => isZh ? '当前使用' : 'Active';
  String get switchProfile => isZh ? '切换配置' : 'Switch profile';
  String get renameProfile => isZh ? '重命名配置' : 'Rename profile';
  String get deleteProfile => isZh ? '删除配置' : 'Delete profile';
  String profileActions(String name) =>
      isZh ? '配置操作：$name' : 'Profile actions: $name';
  String get profileName => isZh ? '配置名称' : 'Profile name';
  String get profileCopyName => isZh ? '副本名称' : 'Copy name';
  String get profileNameRequired => isZh ? '请输入配置名称。' : 'Enter a profile name.';
  String get profileCopyNameMustDiffer =>
      isZh ? '副本名称需要与已有配置不同。' : 'Choose a different name for the copy.';
  String profileImportSource(String sourceName) =>
      isZh ? '导入来源：$sourceName' : 'Import source: $sourceName';
  String deleteProfileConfirm(String sourceName) => isZh
      ? '删除 $sourceName 后，这份 YAML、NetPilot 规则和路径学习记录都会被移除。'
      : 'Deleting $sourceName removes this YAML, NetPilot rules, and path-learning records.';
  String get profileSwitchBlocked => isZh
      ? 'VPN 运行或启动处理中，停止后再切换配置。'
      : 'Stop the VPN before switching profiles.';
  String get profileDraftBlocksSavedProfileActions => isZh
      ? '当前编辑器有未保存内容，请先保存或丢弃修改。'
      : 'Save or discard the unsaved editor content before managing saved profiles.';
  String get unsavedProfileStartWarning => isZh
      ? '编辑器中的未保存内容不会用于 VPN；现在启动仍使用当前已保存配置。'
      : 'Unsaved editor content is not used by the VPN. Starting now still uses the current saved profile.';
  String get profileCatalogLoading =>
      isZh ? '正在读取已保存配置' : 'Loading saved profiles';
  String get profileCatalogFailed =>
      isZh ? '暂时无法读取已保存配置' : 'Saved profiles are temporarily unavailable';
  String get profileCatalogFailedBody => isZh
      ? '本机服务尚未完成恢复，当前配置状态仍未知；NetPilot 不会把它当作未导入。请重试。'
      : 'The local service has not finished recovering, so the current profile is still unknown. NetPilot will not treat it as missing; please retry.';
  String get activeProfileHydrating =>
      isZh ? '正在恢复当前配置' : 'Restoring the active profile';
  String get activeProfileHydrationBody => isZh
      ? '已读取配置目录，正在校验解析详情、YAML 正文和运行时设置。完成前不会启动 VPN。'
      : 'The profile catalog is available. NetPilot is validating parsed detail, YAML content, and runtime settings before VPN start is enabled.';
  String get activeProfileHydrationFailed =>
      isZh ? '当前配置恢复失败' : 'Active profile restore failed';
  String get activeProfileHydrationFailedBody => isZh
      ? '已保存配置仍然存在，但正文或运行时设置未能完整恢复。可重试恢复，或从下方选择其他配置。'
      : 'The saved profile still exists, but its content or runtime settings could not be fully restored. Retry or select another profile below.';
  String get savedProfilesNeedSelection =>
      isZh ? '请选择一个已保存配置' : 'Select a saved profile';
  String get savedProfilesNeedSelectionBody => isZh
      ? '已读取配置目录，但没有可确认的当前配置。选择后才会加载正文和运行时设置。'
      : 'The profile catalog is available, but no active profile is confirmed. Select one to load its content and runtime settings.';
  String get retryProfileHydration => isZh ? '重试恢复' : 'Retry restore';
  String profileHydrationPhase(String phase) {
    if (!isZh) {
      return switch (phase) {
        'catalog' => 'catalog',
        'detail' => 'parsed profile',
        'content' => 'YAML content',
        'runtime' => 'runtime settings',
        _ => 'unknown stage',
      };
    }
    return switch (phase) {
      'catalog' => '配置目录',
      'detail' => '配置解析详情',
      'content' => 'YAML 正文',
      'runtime' => '运行时设置',
      _ => '未知阶段',
    };
  }

  String get chooseProfileFile => isZh ? '选择 YAML 文件' : 'Choose YAML file';
  String get loadSampleProfile => isZh ? '载入示例' : 'Load sample';
  String get rawProfileYaml => isZh ? '原始 YAML（敏感）' : 'Raw YAML (sensitive)';
  String get rawProfileYamlBody => isZh
      ? '默认收起。打开后可查看或编辑节点名称、服务器地址和规则正文；截图或分享前请先检查。'
      : 'Collapsed by default. Expand to view or edit node names, server addresses, and rule text. Review it before screenshots or sharing.';
  String get previewAndImportProfile => isZh ? '预览并导入' : 'Preview and import';
  String get saveProfileChanges => isZh ? '保存修改' : 'Save changes';
  String get profileAlreadySaved => isZh ? '已保存' : 'Saved';
  String get profileSaveUnavailable => isZh ? '保存不可用' : 'Save unavailable';
  String get discardProfileChanges => isZh ? '丢弃修改' : 'Discard changes';
  String get previewProfileConfig => isZh ? '预览配置' : 'Preview configuration';
  String get profileEditorEmpty => isZh
      ? '编辑器为空，选择文件、载入示例或粘贴 YAML。'
      : 'The editor is empty. Choose a file, load the sample, or paste YAML.';
  String get profileEditorNewDraft =>
      isZh ? '新配置草稿尚未保存。' : 'This new profile draft has not been saved.';
  String get profileEditorSaved =>
      isZh ? '编辑内容与已保存配置一致。' : 'The editor matches the saved profile.';
  String get profileEditorModified =>
      isZh ? '当前配置有未保存的修改。' : 'The current profile has unsaved changes.';
  String get profileEditorInconsistent => isZh
      ? '编辑器与已保存配置的绑定不一致，请重新选择配置。'
      : 'The editor binding is inconsistent with the saved profile. Select the profile again.';
  String get importPreview => isZh ? '导入预览' : 'Import preview';
  String get confirmImport => isZh ? '确认导入' : 'Import';
  String get importReadyTitle => isZh ? '已通过导入检查' : 'Import checks passed';
  String get importReadyBody => isZh
      ? '可以保存。启动 VPN 时仍会根据当前设备执行兼容性与安全校验。'
      : 'This profile can be saved. Device compatibility and safety checks still run when the VPN starts.';
  String importAttentionTitle(int count) => isZh
      ? '可以导入，但有 $count 项需要确认'
      : 'Import available with $count item${count == 1 ? '' : 's'} to review';
  String get importAttentionBody => isZh
      ? '确认后可以保存；启动能力以设备兼容性校验为准。'
      : 'You can save this profile. Whether it can start depends on the device compatibility check.';
  String get importIssueNoProxyNodes => isZh
      ? '没有发现代理节点；仅直连配置仍可能可用。'
      : 'No proxy nodes were found. A direct-only profile may still work.';
  String get importIssueNoProxyGroups => isZh
      ? '没有发现代理组；依赖代理组的策略不可用。'
      : 'No proxy groups were found. Policies that require a proxy group will be unavailable.';
  String get importIssueNoStaticRules => isZh
      ? '没有发现静态规则；流量将依赖配置默认行为。'
      : 'No static rules were found. Traffic will rely on the profile default behavior.';
  String importIssueCompatibilityReview(int count) => isZh
      ? '还有 $count 项兼容性提醒；请查看技术详情。'
      : '$count additional compatibility warning${count == 1 ? '' : 's'} require technical review.';
  String importTechnicalDetails(int count) =>
      isZh ? '技术详情（$count）' : 'Technical details ($count)';
  String get profileCannotBeUsed => isZh
      ? '无法使用这份配置：YAML 内容无法解析或不受支持。请检查文件后重试。'
      : 'This profile cannot be used because its YAML could not be parsed or is unsupported. Check the file and try again.';
  String get importPreviewBody => isZh
      ? '确认后才会保存这份 YAML，并切换为当前配置。'
      : 'This YAML will be saved and activated only after confirmation.';
  String get exactDuplicateProfileFound =>
      isZh ? '已存在内容完全相同的配置：' : 'The same content is already saved as:';
  String get exactDuplicateImportBody => isZh
      ? '推荐直接使用已有配置。只有确实需要独立副本时才另存，并使用不同名称；取消不会更改任何配置。'
      : 'Use the existing profile unless you need an independent copy. '
          'Copies require a different name. Cancel makes no changes.';
  String get importAsCopy => isZh ? '另存为副本' : 'Import as copy';
  String get useExistingProfile => isZh ? '使用已有配置' : 'Use existing profile';
  String get compile => isZh ? '编译' : 'Compile';
  String get profileYaml => isZh ? 'Clash/mihomo YAML' : 'Clash/mihomo YAML';
  String get profileYamlHint => isZh
      ? '粘贴 Clash/mihomo YAML。NetPilot 会在此基础上叠加运行时规则。'
      : 'Paste a Clash/mihomo YAML profile. NetPilot overlays runtime rules on top.';
  String get noProfileTitle => isZh ? '先导入一个配置' : 'Import a profile first';
  String get profileSourceRequiredTitle =>
      isZh ? '准备一份配置' : 'Prepare a profile';
  String get profileSourceRequiredBody => isZh
      ? '配置可以由企业网络管理员提供，也可以从自有设备导出。选择 Clash/mihomo YAML 后，NetPilot 会先展示导入预览，确认后再保存。'
      : 'A profile can come from an enterprise network administrator or a self-managed device. After selecting a Clash/mihomo YAML, NetPilot previews it before saving.';
  String get noProfileBody => isZh
      ? '选择 Clash/mihomo YAML，或在配置页粘贴文本。导入后，日常只需选择策略并连接；如果企业内部服务质量下降，可以在高级页比较网关路径、查看规则并导出诊断信息。'
      : 'Choose a Clash/mihomo YAML file, or paste text on the Config tab. After import, daily use is choosing a policy and connecting. If an internal enterprise service degrades, use Advanced to compare gateway paths, inspect rules, and export diagnostics.';
  String get openConfig => isZh ? '打开配置' : 'Open config';
  String get importConfigFirst => isZh ? '先导入配置' : 'Import a profile first';
  String get configureRules =>
      isZh ? '配置 NetPilot 规则' : 'Configure NetPilot rules';
  String get connection => isZh ? '连接' : 'Connection';
  String get connect => isZh ? '连接' : 'Connect';
  String get connecting => isZh ? '正在连接' : 'Connecting';
  String get cancelConnection => isZh ? '取消连接' : 'Cancel connection';
  String get disconnect => isZh ? '断开' : 'Disconnect';
  String get disconnecting => isZh ? '正在断开' : 'Disconnecting';
  String get exportDiagnostics => isZh ? '导出日志' : 'Export log';
  String get diagnosticExportPrivacyTitle =>
      isZh ? '选择诊断证据范围' : 'Choose diagnostic evidence';
  String get diagnosticExportPrivacyBody => isZh
      ? '诊断日志会包含设备、系统和时间信息。可以根据接收方和排障目的选择摘要或完整连接证据。'
      : 'Diagnostics include device, system, and timing information. Choose a summary or full connection evidence based on the recipient and troubleshooting purpose.';
  String get diagnosticExportSummary =>
      isZh ? '诊断摘要（推荐）' : 'Diagnostic summary (recommended)';
  String get diagnosticExportSummaryBody => isZh
      ? '保留设备/系统状态、技术事件时间、计数、哈希和完整性信息；不导出逐条域名、目标地址、连接时间、探测目标、规则匹配值或原始会话标识。'
      : 'Keeps device/system state, technical event times, counts, hashes, and completeness metadata without per-record domains, target addresses, connection times, probe targets, rule match values, or raw session identifiers.';
  String get diagnosticExportFullEvidence =>
      isZh ? '完整连接证据' : 'Full connection evidence';
  String get diagnosticExportFullEvidenceBody => isZh
      ? '包含配置来源标识、域名、目标地址、连接时间、探测站点、规则匹配值、路由路径和 UI 会话标识。自由文本、隧道 opaque token，以及 URL 的路径、查询和片段仍不会导出。分享时可以同时确定接收方和保存时间。'
      : 'Includes profile source identifiers, domains, target addresses, connection times, probe origins, rule match values, routing paths, and UI session identifiers. Free text, tunnel opaque tokens, and URL paths, queries, and fragments remain excluded. The recipient and retention period can be defined when sharing.';
  String get diagnosticsExported =>
      isZh ? '诊断日志已导出' : 'Diagnostics log exported';
  String get diagnosticsExportCancelled =>
      isZh ? '已取消导出诊断日志' : 'Diagnostics log export cancelled';
  String get openSystemSettings => isZh ? '打开系统设置' : 'Open system settings';
  String get openBatterySettings => isZh ? '打开电池优化' : 'Open battery settings';
  String get systemSettingsOpened => isZh
      ? '已打开系统设置。请检查通知、后台运行和电池优化。'
      : 'System settings opened. Check notifications, background execution, and battery optimization.';
  String get batterySettingsOpened => isZh
      ? '已打开电池优化设置。请允许 NetPilot 后台运行后重试。'
      : 'Battery optimization settings opened. Allow NetPilot background execution, then retry.';
  String get sampleProfileLoaded => isZh
      ? '示例配置已载入，导入后可用于体验流程。'
      : 'Sample profile loaded. Import it to try the flow.';
  String get profileTextRequired => isZh
      ? '请先选择 YAML 文件，或粘贴 Clash/mihomo YAML。'
      : 'Choose a YAML file, or paste a Clash/mihomo YAML profile first.';
  String get startVpn => isZh ? '启动 VPN' : 'Start VPN';
  String get recoverTunnelSession => isZh ? '恢复 VPN 会话' : 'Recover VPN session';
  String get recoverTunnelSessionBody => isZh
      ? '检测到本地 VPN 会话记录已损坏。恢复操作会先保留损坏记录用于诊断，再重置会话；不会删除已保存的配置和规则。是否继续？'
      : 'The local VPN session record is corrupt. Recovery preserves the corrupt record for diagnostics, then resets the session without deleting saved profiles or rules. Continue?';
  String get cancelStart => isZh ? '取消启动' : 'Cancel start';
  String get retry => isZh ? '重试' : 'Retry';
  String get recheckStatus => isZh ? '重新检查状态' : 'Recheck status';
  String get profileRequired =>
      isZh ? '导入配置后可连接' : 'Import a profile to connect';
  String get stop => isZh ? '停止' : 'Stop';
  String get clearStatus => isZh ? '清除状态' : 'Clear status';
  String get smartRouting =>
      isZh ? '应用 NetPilot 动态规则' : 'Apply NetPilot dynamic rules';
  String get smartRoutingBody => isZh
      ? '这是动态规则总开关。开启后，手工固定/候选规则以及已启用的学习结果和缓存可参与路由；关闭后只使用导入 YAML 的静态规则。'
      : 'This is the master switch for dynamic rules. When enabled, manual fixed/candidate rules and enabled learning results may participate in routing. When disabled, only imported YAML rules apply.';
  String get readiness => isZh ? '运行准备' : 'Readiness';
  String get ready => isZh ? '就绪' : 'Ready';
  String get needsAction => isZh ? '待处理' : 'Needs action';
  String get profileReady => isZh ? '配置已导入' : 'Profile imported';
  String get profileMissing => isZh ? '未导入配置' : 'No profile imported';
  String get pathsReady => isZh ? '候选路径已生成' : 'Candidate paths ready';
  String get pathsMissing => isZh ? '候选路径未生成' : 'Candidate paths missing';
  String get notificationReady =>
      isZh ? '通知权限已就绪' : 'Notification permission ready';
  String get notificationMissing =>
      isZh ? '通知权限未授予' : 'Notification permission missing';
  String get notificationNotRequired =>
      isZh ? '当前系统不需要通知权限' : 'Notification permission is not required';
  String get notificationUnknown =>
      isZh ? '通知权限未检查' : 'Notification permission not checked';
  String get notificationPermissionTitle =>
      isZh ? '通知权限' : 'Notification permission';
  String get vpnReadyState => isZh ? 'VPN 可启动' : 'VPN can start';
  String get vpnRunningState => isZh ? 'VPN 运行中' : 'VPN running';
  String get vpnPendingState => isZh ? 'VPN 启动处理中' : 'VPN start pending';
  String get vpnErrorState => isZh ? 'VPN 需要处理' : 'VPN needs attention';
  String get tunnelAuthoritySyncing => isZh
      ? '正在同步 VPN 权威状态，确认前已暂停启动和配置操作。'
      : 'Synchronizing authoritative VPN state. Start and configuration actions are paused until it is confirmed.';
  String get tunnelAuthorityUnavailable => isZh
      ? '无法确认 VPN 当前状态，启动和配置操作保持锁定。请重试状态同步。'
      : 'The current VPN state could not be confirmed. Start and configuration actions remain locked; retry status synchronization.';
  String get tunnelStateSyncFailed => isZh
      ? 'VPN 状态同步异常，页面已恢复可操作。请重试；如果问题重复出现，请导出诊断日志。'
      : 'VPN status could not be synchronized. The page is interactive again. Retry; if the problem repeats, export diagnostics.';
  String get status => isZh ? '状态' : 'Status';
  String get profile => isZh ? '配置' : 'Profile';
  String get clashApi => isZh ? 'Clash API' : 'Clash API';
  String get elapsed => isZh ? '耗时' : 'Elapsed';
  String get startRequest => isZh ? '启动请求' : 'Start request';
  String get startLimit => isZh ? '启动阈值' : 'Start limit';
  String get lastError => isZh ? '最后错误' : 'Last error';
  String get serviceActive => isZh ? '服务' : 'Service';
  String get tunActive => isZh ? 'TUN' : 'TUN';
  String get commandServerActive => isZh ? '核心服务' : 'Core';
  String get runtimeMonitorActive => isZh ? '运行监控' : 'Monitor';
  String get androidRuntime => isZh ? 'Android 环境' : 'Android runtime';
  String get device => isZh ? '设备' : 'Device';
  String get deviceAbis => isZh ? 'ABI' : 'ABI';
  String get batteryOptimization => isZh ? '电池优化' : 'Battery optimization';
  String get batteryOptimizationIgnored => isZh ? '已忽略优化' : 'Ignored';
  String get batteryOptimizationMayRestrict =>
      isZh ? '可能限制后台' : 'May restrict background';
  String get active => isZh ? '活跃' : 'Active';
  String get inactive => isZh ? '未活跃' : 'Inactive';
  String get enabled => isZh ? '启用' : 'Enabled';
  String get disabled => isZh ? '关闭' : 'Disabled';
  String get notGenerated => isZh ? '未生成' : 'No entries';
  String get vpnStartupHelp => isZh ? '启动故障处理' : 'Startup troubleshooting';
  String get vpnStartupStatus => isZh ? '启动状态' : 'Startup status';
  String get runtimeAttention => isZh ? '运行状态需要处理' : 'Runtime needs attention';
  String get vpnStartupPending => isZh
      ? 'NetPilot 已发起启动请求，正在等待 Android VPN 服务响应。'
      : 'NetPilot requested VPN startup and is waiting for the Android VPN service.';
  String get vpnStartupWaitingPermission => isZh
      ? 'Android 正在请求系统 VPN 确认，请在弹窗中确认。确认后 NetPilot 会继续启动。'
      : 'Android is requesting VPN confirmation. Confirm in the system dialog and NetPilot will continue.';
  String get vpnStartupError => isZh
      ? '启动未完成。可以先导出诊断日志，再重试。'
      : 'Startup did not finish. Export the diagnostics log, then retry.';
  String vpnStartupNextStep(String status, String message) {
    if (status == 'waiting_permission') {
      return isZh
          ? '如果没有看到系统弹窗，请回到 NetPilot 或最近任务界面后再确认。'
          : 'If the system dialog is not visible, return to NetPilot or the recent apps view and confirm it.';
    }
    if (status != 'error') {
      return '';
    }
    if (message.startsWith('Android did not deliver VpnService start within')) {
      return isZh
          ? '请先重试一次；如果反复出现，检查系统后台限制、电池优化或前台服务权限，然后导出诊断日志。'
          : 'Retry once. If it repeats, check background restrictions, battery optimization, or foreground-service permission, then export the diagnostics log.';
    }
    if (message.startsWith('VPN startup did not finish within')) {
      return isZh
          ? '请检查导入配置和编译告警；如果配置无误，导出诊断日志后重试。'
          : 'Check the imported profile and compile warnings. If the profile is valid, export the diagnostics log and retry.';
    }
    if (message == 'vpn permission denied') {
      return isZh
          ? '重新启动后在系统弹窗中确认 VPN 连接。'
          : 'Start again and confirm the VPN connection in the system dialog.';
    }
    return isZh
        ? '处理后可以重试，或导出诊断日志继续排查。'
        : 'After fixing the issue, retry or export the diagnostics log for troubleshooting.';
  }

  String diagnosticNextAction(
    String state, {
    String message = '',
  }) {
    switch (state) {
      case 'start_request_not_delivered':
        return isZh
            ? 'Android 服务还没有收到启动请求。请重试；如果反复出现，检查后台限制、电池优化、前台服务权限，并运行 make android-startup-diagnostics。'
            : 'The Android service has not received the start request. Retry; if it repeats, check background restrictions, battery optimization, foreground-service permission, and run make android-startup-diagnostics.';
      case 'waiting_system_vpn_confirmation':
        return isZh
            ? '请在系统 VPN 弹窗中确认。若没有看到弹窗，回到 NetPilot 或最近任务界面后再确认。'
            : 'Confirm in the system VPN dialog. If the dialog is hidden, return to NetPilot or the recent apps view and confirm it.';
      case 'vpn_core_start_timeout':
        return isZh
            ? 'Android 服务已进入启动流程，但 VPN 核心未完成。请检查导入配置、编译提示和系统 VPN 弹窗；必要时导出诊断日志后重试。'
            : 'The Android service entered startup, but the VPN core did not finish. Check the imported profile, compile warnings, and system VPN dialog; export the diagnostics log and retry if needed.';
      case 'vpn_permission_denied':
        return isZh
            ? '系统 VPN 弹窗被取消或拒绝。请重新启动，并在系统弹窗中确认 VPN 连接。'
            : 'The system VPN dialog was cancelled or denied. Start again and confirm the VPN connection in the system dialog.';
      case 'running_without_tun':
        return isZh
            ? '状态为运行中，但 TUN 未建立。请停止后重试，并导出诊断日志检查 Android VPN 建立过程。'
            : 'Status is running, but TUN is not active. Stop and retry, then export the diagnostics log to inspect Android VPN establishment.';
      case 'running_without_core':
        return isZh
            ? '状态为运行中，但核心服务不可用。请停止后重试；如果仍失败，检查 Mihomo 启动日志。'
            : 'Status is running, but the core service is unavailable. Stop and retry; if it still fails, inspect Mihomo startup logs.';
      case 'path_probe_all_failed':
        return isZh
            ? 'VPN 已运行，但所有候选路径探测失败。请在诊断页更换探测 URL，检查候选路径顺序、代理组或直连网络。'
            : 'VPN is running, but every candidate path probe failed. Try another probe URL in Diagnostics, then check candidate order, proxy groups, or direct connectivity.';
      case 'path_probe_partial_failure':
        return isZh
            ? '部分路径探测失败，但至少有路径可用。失败项仅作为路径级诊断明细；只有全部路径失败才需要按运行故障处理。'
            : 'Some path probes failed, but at least one path is usable. Treat this as path-level detail; only all-path failure needs runtime troubleshooting.';
      case 'running_data_plane_unverified':
        return isZh
            ? '真实设备数据面验证尚不完整。候选路径探测只验证 Mihomo 出站，不会经过应用 UID、Android VPN 路由、TUN 和虚拟 DNS；请用浏览器真实访问，并确认本次会话的实时连接有有效下行。'
            : 'Real device data-plane verification is incomplete. Candidate path probes validate Mihomo outbound paths but do not cross the app UID, Android VPN route, TUN, and virtual DNS boundary. Use a browser and confirm useful downstream traffic in this session.';
      case 'ready':
        return isZh
            ? 'VPN 运行状态正常。若某个站点仍不可用，请在诊断页查看运行观察并生成 NetPilot 规则。'
            : 'VPN appears healthy. If a site is still unavailable, inspect runtime observations in Diagnostics and create a NetPilot rule.';
      case 'stopped':
        return isZh
            ? 'VPN 当前未运行。导入配置后点击启动 VPN。'
            : 'VPN is not running. Import a profile, then start VPN.';
      case 'error':
        return isZh
            ? '启动或运行出现错误。请按页面提示处理，必要时导出诊断日志并运行 make android-startup-diagnostics。'
            : 'Startup or runtime hit an error. Follow the UI hint, then export the diagnostics log and run make android-startup-diagnostics if needed.';
      default:
        return message.isNotEmpty ? statusMessage(message) : '';
    }
  }

  String get vpnStartupServiceActive => isZh
      ? 'Android 服务已经收到启动请求。'
      : 'The Android service received the start request.';
  String get vpnStartupServiceInactive => isZh
      ? 'Android 服务还没有收到启动请求。'
      : 'The Android service has not received the start request yet.';
  String get vpnStartupWatchdog => isZh
      ? '超过启动阈值后会自动转为错误，避免一直停留在启动中。'
      : 'After the start limit, NetPilot marks this as an error instead of staying pending.';
  String get startupEvents => isZh ? '启动事件' : 'Startup events';
  String get running => isZh ? '运行中' : 'Running';
  String get starting => isZh ? '启动中' : 'Starting';
  String get stopped => isZh ? '已停止' : 'Stopped';
  String get stopping => isZh ? '停止中' : 'Stopping';
  String get waitingPermission => isZh ? '等待系统确认' : 'Waiting for confirmation';
  String get error => isZh ? '错误' : 'Error';
  String get unknown => isZh ? '未知' : 'Unknown';
  String get notConfigured => isZh ? '未配置' : 'Not configured';
  String get startTimeout => isZh
      ? 'VPN 启动请求仍未送达 Android 服务。请检查系统后台限制、前台服务权限或 Android 日志。'
      : 'The VPN start request was not delivered to the Android service. Check background restrictions, foreground service permission, or Android logs.';
  String get startupSettlementTimeout => isZh
      ? 'VPN 未能在 135 秒内完成启动，本次尝试已停止。请重试并导出诊断日志。'
      : 'The VPN did not finish starting within 135 seconds, so this attempt was stopped. Retry and export diagnostics.';
  String get vpnStartRequested => isZh
      ? '正在请求 Android 启动 VPN 服务'
      : 'Requesting Android to start the VPN service';
  String get startRequestReceived =>
      isZh ? '已收到启动请求' : 'Start request received';
  String get startServiceRequested =>
      isZh ? '已请求启动 Android VPN 服务' : 'Android VPN service start requested';
  String get vpnServiceCreated =>
      isZh ? 'Android VPN 服务已创建' : 'Android VPN service created';
  String get vpnServiceStartCommandReceived => isZh
      ? 'Android VPN 服务已收到启动命令'
      : 'Android VPN service received the start command';
  String get foregroundServiceActive =>
      isZh ? '前台服务已启动' : 'Foreground service is active';
  String get startingVpn => isZh ? '正在启动 VPN' : 'Starting VPN';
  String get startWatchdogFired =>
      isZh ? '启动超时保护已触发' : 'Startup watchdog fired';
  String get tunnelStartupWatchdogFired =>
      isZh ? 'VPN 核心启动超时保护已触发' : 'VPN core startup watchdog fired';
  String get staleTunnelStartupIgnored =>
      isZh ? '已忽略过期的 VPN 启动结果' : 'Ignored stale VPN startup result';
  String get staleVpnStartRequestIgnored =>
      isZh ? '已忽略过期的 VPN 启动请求' : 'Ignored stale VPN start request';
  String get startCancelled => isZh ? '启动已取消' : 'Start cancelled';
  String get mockEvent => isZh ? '模拟事件' : 'Mock event';
  String get vpnStartNotDelivered => isZh
      ? 'Android 没有在 15 秒内启动 VPN 服务。请检查系统后台限制、前台服务权限或重试。'
      : 'Android did not start the VPN service within 15 seconds. Check background restrictions, foreground service permission, or retry.';
  String get vpnStartupNotFinished => isZh
      ? 'VPN 核心在 45 秒内未完成启动。请检查导入配置、系统 VPN 弹窗、前台服务限制或重试。'
      : 'VPN core did not finish startup within 45 seconds. Check the imported profile, system VPN dialog, foreground service restrictions, or retry.';
  String get vpnPermissionWaiting =>
      isZh ? '等待系统确认 VPN 连接' : 'Waiting for system VPN confirmation';
  String get vpnPermissionDenied =>
      isZh ? '系统 VPN 弹窗已取消或被拒绝' : 'System VPN dialog was cancelled or denied';
  String get vpnPermissionMissingConfig => isZh
      ? '系统 VPN 弹窗返回时启动配置已丢失，请重新启动。'
      : 'The system VPN dialog returned after the pending start config was lost. Start again.';
  String get vpnRunningMessage => isZh ? 'VPN 已运行' : 'VPN is running';
  String get vpnStoppingMessage => isZh ? '正在停止 VPN' : 'Stopping VPN';
  String get vpnStoppedMessage => isZh ? 'VPN 已停止' : 'VPN is stopped';
  String get notificationPermissionDenied => isZh
      ? '未授予通知权限。VPN 仍会尝试启动，但你可能看不到前台通知和通知里的停止入口。'
      : 'Notification permission was not granted. VPN will still start, but the foreground notification and stop action may be hidden.';
  String get overview => isZh ? '概览' : 'Overview';
  String get nodes => isZh ? '节点' : 'Nodes';
  String get groups => isZh ? '代理组' : 'Groups';
  String get staticRules => isZh ? '静态规则' : 'Static rules';
  String get engine => isZh ? '引擎' : 'Engine';
  String get configHash => isZh ? '配置哈希' : 'Config hash';
  String get effectiveLayers => isZh ? '生效层级' : 'Effective layers';
  String get effectiveLayersBody => isZh
      ? '查看手工规则、导入规则与执行默认的生效顺序。'
      : 'View precedence for manual rules, imported rules, and execution defaults.';
  String get engineDefaults => isZh ? '执行层默认' : 'Execution defaults';
  String get netpilotRules => isZh ? 'NetPilot 规则' : 'NetPilot Rules';
  String get newRule => isZh ? '新建规则' : 'New rule';
  String get newRuleBody => isZh
      ? '按域名或 IP 匹配，并选择固定路径或候选路径。'
      : 'Match a domain or IP and choose a fixed or candidate path.';
  String get noNetpilotRules =>
      isZh ? '还没有 NetPilot 规则' : 'No NetPilot rules yet';
  String get noNetpilotRulesBody => isZh
      ? '需要固定或候选路径时再新建；导入 YAML 的静态规则继续生效。'
      : 'Create one when a fixed or candidate path is needed. Imported YAML rules remain active.';
  String existingRules(int count) =>
      isZh ? '已有规则（$count）' : 'Existing rules ($count)';
  String get fixedRuleOverlays => isZh ? '固定路径规则' : 'Fixed path rules';
  String get candidateRuleOverlays => isZh ? '候选路径规则' : 'Candidate path rules';
  String get netpilotOverride =>
      isZh ? '自动学习与动态选路' : 'Automatic learning and routing';
  String get netpilotOverrideBody => isZh
      ? '开启后，NetPilot 根据探测和真实连接样本更新路径健康，为后续新连接重新排序。关闭后保持原配置路径；手工固定路径规则仍可生效。'
      : 'When enabled, NetPilot learns path health from probes and real connections and reorders subsequent new connections. When disabled, it keeps the profile path; manual fixed-path rules can still apply.';
  String get clearCache => isZh ? '清除学习记录' : 'Clear learning records';
  String get clearAllCache => isZh ? '清除全部学习记录' : 'Clear all learning records';
  String get clearAllCacheConfirm => isZh
      ? '清除全部路径学习记录和相关运行样本后，NetPilot 会重新了解当前网络。'
      : 'After clearing path-learning records and related runtime samples, NetPilot will learn this network again.';
  String get cancel => isZh ? '取消' : 'Cancel';
  String get clearCacheEntry => isZh ? '清除此学习记录' : 'Clear this learning record';
  String get commonPolicies => isZh ? '常用策略' : 'Common policies';
  String get directThenProxy =>
      isZh ? '直连优先 · 建连失败用代理' : 'Direct first · proxy on connect failure';
  String get proxyThenDirect =>
      isZh ? '代理优先 · 建连失败用直连' : 'Proxy first · direct on connect failure';
  String get selectionStrategy => isZh ? '选择策略' : 'Selection strategy';
  String get rulePathMode => isZh ? '路径模式' : 'Path mode';
  String get candidatePathMode => isZh ? '候选路径' : 'Candidate paths';
  String get fixedPathMode => isZh ? '固定路径' : 'Fixed path';
  String get fixedPath => isZh ? '固定路径' : 'Fixed path';
  String get candidatePathOrder => isZh ? '候选路径顺序' : 'Candidate path order';
  String get candidatePaths => isZh ? '候选路径' : 'Candidate paths';
  String get availablePaths => isZh ? '可添加路径' : 'Available paths';
  String get noCandidatePaths =>
      isZh ? '至少选择一条候选路径。' : 'Select at least one candidate path.';
  String get globalPathRequired =>
      isZh ? '请至少保留一条全局候选路径。' : 'Keep at least one global candidate path.';
  String get moveUp => isZh ? '上移' : 'Move up';
  String get moveDown => isZh ? '下移' : 'Move down';
  String get removePath => isZh ? '移除路径' : 'Remove path';
  String get cacheTtl => isZh ? '缓存有效期' : 'Cache TTL';
  String get suspectThreshold => isZh ? '失败确认次数' : 'Failure threshold';
  String get probeTimeout => isZh ? '探测超时' : 'Probe timeout';
  String get probeExpected => isZh ? '期望状态码' : 'Expected status';
  String get bandwidthBytes => isZh ? '带宽采样门槛' : 'Bandwidth sample threshold';
  String get match => isZh ? '匹配' : 'Match';
  String get value => isZh ? '值' : 'Value';
  String get ruleStrategy => isZh ? '规则策略' : 'Rule strategy';
  String get addRule => isZh ? '添加规则' : 'Add rule';
  String get createRuleFromObservation => isZh ? '生成规则' : 'Create rule';
  String get reviewRuleFromObservation =>
      isZh ? '确认生成规则' : 'Review generated rule';
  String get ruleValueRequired => isZh ? '请填写匹配值。' : 'Enter a match value.';
  String get rulePathRequired => isZh
      ? '请至少为这条规则选择一条候选路径。'
      : 'Select at least one candidate path for this rule.';
  String get fixedPathRequired =>
      isZh ? '请为这条规则选择固定路径。' : 'Select a fixed path for this rule.';
  String get editRule => isZh ? '编辑规则' : 'Edit rule';
  String get enableRule => isZh ? '启用规则' : 'Enable rule';
  String get disableRule => isZh ? '停用规则' : 'Disable rule';
  String get deleteRule => isZh ? '删除规则' : 'Delete rule';
  String deleteRuleConfirm(String ruleTitle) => isZh
      ? '删除 $ruleTitle 后，这条 NetPilot 动态规则将不再参与路径选择。'
      : 'After deleting $ruleTitle, this NetPilot dynamic rule will no longer participate in path selection.';
  String get decisionCache => isZh ? '路径学习记录' : 'Path learning';
  String get runtimeChangeHistory => isZh ? '最近变更' : 'Recent changes';
  String get rollbackHint => isZh ? '回退线索' : 'Rollback hint';
  String get noRuntimeChangeAction =>
      isZh ? '当前无可直接执行的操作' : 'No direct action is available now';
  String get selectedPath => isZh ? '选择路径' : 'Selected path';
  String get decisionReason => isZh ? '选择原因' : 'Decision reason';
  String get cacheSource => isZh ? '来源' : 'Source';
  String get sampleCount => isZh ? '样本数' : 'Samples';
  String get lastSample => isZh ? '最近样本' : 'Last sample';
  String get strategyLabel => isZh ? '策略' : 'Strategy';
  String get successRate => isZh ? '成功率' : 'Success';
  String get confidence => isZh ? '置信度' : 'Confidence';
  String get latency => isZh ? '延迟' : 'Latency';
  String get throughput => isZh ? '吞吐量' : 'Throughput';
  String get expiresIn => isZh ? '有效期' : 'Expires';
  String get expired => isZh ? '已过期' : 'Expired';
  String get noRuntimeConfig => isZh
      ? '导入配置后可以设置候选路径、策略和规则覆写。'
      : 'Import a profile to set candidate paths, strategy, and rule overlays.';
  String get pathDiagnostics => isZh ? '路径诊断' : 'Path Diagnostics';
  String get pathList => isZh ? '路径列表' : 'Path list';
  String get diagnosticOverview => isZh ? '诊断总览' : 'Diagnostics overview';
  String get diagnosticErrors => isZh ? '问题' : 'Issues';
  String get diagnosticWarnings => isZh ? '提醒' : 'Warnings';
  String get diagnosticOk => isZh ? '正常' : 'OK';
  String get diagnosticStatusCheck => isZh ? '运行状态' : 'Runtime status';
  String get diagnosticStatusRunningOk => isZh
      ? 'VPN、TUN、Mihomo 控制面和运行监控均已启动；这只证明资源就绪，不代表 DNS 或真实流量已经可用。'
      : 'VPN, TUN, the Mihomo control plane, and runtime monitoring are running; this proves resource readiness, not working DNS or real traffic.';
  String diagnosticStatusProblem(String status) =>
      isZh ? '当前状态：$status。' : 'Current status: $status.';
  String get diagnosticConfigCheck => isZh ? '配置检查' : 'Profile check';
  String get diagnosticConfigNoPaths => isZh
      ? '没有可用候选路径，无法进行路径诊断或覆写。'
      : 'No candidate paths are available for diagnostics or override.';
  String get diagnosticConfigCandidateMissing => isZh
      ? '全局候选路径为空，会回退到配置里可发现的路径。'
      : 'Global candidate paths are empty; NetPilot will fall back to discovered paths.';
  String diagnosticConfigWarnings(int count) => isZh
      ? '编译配置时有 $count 条警告。'
      : 'Profile compilation produced $count warning(s).';
  String get diagnosticConfigOk => isZh
      ? '配置已导入，候选路径可用。'
      : 'Profile imported and candidate paths are available.';
  String get diagnosticNotificationDenied => isZh
      ? '通知权限未授予，可能影响前台服务提示和停止入口。'
      : 'Notification permission is denied, which may affect foreground-service visibility and stop controls.';
  String get diagnosticOverrideDisabled => isZh
      ? 'NetPilot 规则总开关已关闭，当前按导入 YAML 的静态规则执行。'
      : 'The NetPilot-rules master switch is off; routing follows the imported YAML rules.';
  String get diagnosticLearningDisabled => isZh
      ? '自动学习与动态选路已关闭；NetPilot 保持原配置路径，新样本不会用于重新排序。'
      : 'Automatic learning and routing are off. NetPilot keeps the profile path and does not use new samples to reorder it.';
  String get diagnosticPathCheck => isZh ? '路径探测' : 'Path probe';
  String get diagnosticPathNotRun => isZh
      ? '还没有执行路径探测。遇到无法访问时，先对目标 URL 探测所有候选路径。'
      : 'No path probe has run yet. When a site fails, probe the target URL through all candidate paths first.';
  String diagnosticPathOk(int ok, int total) => isZh
      ? '$ok/$total 条候选路径可访问当前 URL。'
      : '$ok/$total candidate paths can reach the current URL.';
  String diagnosticPathPartial(int ok, int total) => isZh
      ? '$ok/$total 条候选路径可访问当前 URL，失败项只代表这些路径不适合该 URL。'
      : '$ok/$total candidate paths can reach the current URL; failed items are path-level mismatches.';
  String diagnosticPathAllFailed(int total) => isZh
      ? '0/$total 条候选路径可访问当前 URL。'
      : '0/$total candidate paths can reach the current URL.';
  String diagnosticPathTruncated(int ok, int tested, int total) => isZh
      ? '已探测 $tested/$total 条候选路径，其中 $ok 条通过；未探测路径的结果未知。'
      : 'Probed $tested/$total candidate paths; $ok tested paths passed. Unprobed path results are unknown.';
  String get diagnosticRuntimeCheck => isZh ? '实时连接' : 'Live connections';
  String diagnosticRuntimeSuspect(int count) => isZh
      ? '发现 $count 条可疑连接：有上行但没有有效下行。'
      : 'Found $count suspect connection(s): upload without useful downstream traffic.';
  String diagnosticRuntimeDataStale(int ageSeconds) => isZh
      ? '运行数据最近更新在 ${_formatSeconds(ageSeconds)} 前，可能是上一次运行留下的历史记录。'
      : 'Runtime data was last updated ${_formatSeconds(ageSeconds)} ago and may be from an earlier run.';
  String get diagnosticRuntimeDataStaleSummary => isZh
      ? '运行数据可能已陈旧，可能是上一次运行留下的历史记录。'
      : 'Runtime data may be stale and may be from an earlier run.';
  String diagnosticRuntimeFailedSamples(int count) =>
      isZh ? '最近有 $count 条失败样本。' : 'There are $count recent failed sample(s).';
  String diagnosticRuntimeActive(int count) => isZh
      ? '$count 条连接仍在传输或等待关闭。'
      : '$count connection(s) are still active or waiting to close.';
  String diagnosticRuntimeMonitorReportFailures(int count, String error) => isZh
      ? '运行监控有 $count 次写入失败${error.isEmpty ? '' : '：$error'}。'
      : 'Runtime monitor had $count report failure(s)${error.isEmpty ? '' : ': $error'}.';
  String diagnosticRuntimeMonitorDroppedEvents(int count) => isZh
      ? '运行监控丢弃了 $count 批连接事件，说明短时间内连接事件过多，NetPilot 已优先保护 VPN 和页面响应。'
      : 'Runtime monitor dropped $count connection event batch(es), which means connection events were too frequent; NetPilot prioritized VPN and UI responsiveness.';
  String get diagnosticRuntimeNoData => isZh
      ? 'VPN 正在运行，但暂未记录到经过 NetPilot 的连接。'
      : 'VPN is running, but no NetPilot connection has been recorded yet.';
  String get diagnosticRuntimeOk => isZh
      ? '没有发现可疑连接或失败样本。'
      : 'No suspect connections or failed samples found.';
  String get diagnosticUiCheck => isZh ? '页面响应' : 'UI responsiveness';
  String get diagnosticPreviousUiSession =>
      isZh ? '上次页面会话' : 'Previous UI session';
  String diagnosticMoreChecks(int count) =>
      isZh ? '查看其余 $count 项检查' : 'View $count more checks';
  String get diagnosticUiHeartbeatOk => isZh
      ? '当前页面会话心跳正常，未记录到明显前台卡顿。'
      : 'Current UI session heartbeat is healthy; no obvious foreground stall recorded.';
  String diagnosticUiHeartbeatStalled(int foregroundGapMs, int lagMs) => isZh
      ? '记录到页面心跳异常：前台最大停跳 ${_formatMs(foregroundGapMs)}，事件循环最大延迟 ${_formatMs(lagMs)}。'
      : 'UI heartbeat stall recorded: max foreground gap ${_formatMs(foregroundGapMs)}, max event-loop lag ${_formatMs(lagMs)}.';
  String diagnosticUiHeartbeatWatchdogStalled(
    int count,
    int ageMs,
    String tunnelStatus,
  ) =>
      isZh
          ? 'Android 原生 watchdog 记录到 Flutter 前台心跳停摆 $count 次，最近一次超过 ${_formatMs(ageMs)}，当时 VPN 状态为 ${tunnelStatus.isEmpty ? 'unknown' : tunnelStatus}。这更像 Flutter 事件循环或页面渲染卡死。'
          : 'The native Android watchdog recorded $count Flutter foreground heartbeat stall(s), latest over ${_formatMs(ageMs)}, with VPN status ${tunnelStatus.isEmpty ? 'unknown' : tunnelStatus}. This points to a Flutter event-loop or rendering freeze.';
  String diagnosticUiFrameJank(
    int slowFrames,
    int frozenFrames,
    int maxTotalMs,
  ) =>
      isZh
          ? '记录到 Flutter 长帧：慢帧 $slowFrames 次，严重长帧 $frozenFrames 次，单帧最大耗时 ${_formatMs(maxTotalMs)}。这更像页面渲染压力，而不是 VPN 核心线程阻塞。'
          : 'Flutter long frames recorded: $slowFrames slow frame(s), $frozenFrames severe frame(s), max frame ${_formatMs(maxTotalMs)}. This points to UI rendering pressure rather than VPN core thread blocking.';
  String diagnosticUiPreviousFrameJank(
    int slowFrames,
    int frozenFrames,
    int maxTotalMs,
  ) =>
      isZh
          ? '上一次页面会话记录到 Flutter 长帧：慢帧 $slowFrames 次，严重长帧 $frozenFrames 次，单帧最大耗时 ${_formatMs(maxTotalMs)}。'
          : 'Previous UI session recorded Flutter long frames: $slowFrames slow frame(s), $frozenFrames severe frame(s), max frame ${_formatMs(maxTotalMs)}.';
  String diagnosticUiPreviousSessionInterrupted(
    int restartGapMs,
    int foregroundGapMs,
    int lagMs,
  ) =>
      isZh
          ? '上一次页面会话可能异常中断：重开间隔 ${_formatMs(restartGapMs)}，前台最大停跳 ${_formatMs(foregroundGapMs)}，事件循环最大延迟 ${_formatMs(lagMs)}。'
          : 'Previous UI session may have been interrupted: restart gap ${_formatMs(restartGapMs)}, max foreground gap ${_formatMs(foregroundGapMs)}, max event-loop lag ${_formatMs(lagMs)}.';
  String diagnosticUiPreviousSessionUnclean(
    int restartGapMs,
    int sinceLastForegroundMs,
    String tunnelStatus,
  ) =>
      isZh
          ? '上一次页面会话没有正常退出标记，最后记录 VPN 为 $tunnelStatus；重开间隔 ${_formatMs(restartGapMs)}，距离上次前台心跳 ${_formatMs(sinceLastForegroundMs)}。如果你是页面无响应后手动关闭应用，这条只能作为强关前后时序旁证，不能单独证明卡死根因。'
          : 'Previous UI session has no clean shutdown marker, and VPN was last recorded as $tunnelStatus; restart gap ${_formatMs(restartGapMs)}, time since last foreground heartbeat ${_formatMs(sinceLastForegroundMs)}. If you manually closed the app after it became unresponsive, this is only timing evidence around the force close and does not prove the freeze cause by itself.';
  String diagnosticUiPreviousInputEvents(
    int downCount,
    int upCount,
    int sinceLastInputMs,
    String kind,
  ) =>
      isZh
          ? '上一次页面会话记录到触摸输入：按下 $downCount 次，抬起 $upCount 次，最后一次输入类型为 ${kind.isEmpty ? 'unknown' : kind}，距离会话中断约 ${_formatMs(sinceLastInputMs)}。如果你当时点击页面但没有响应，这能区分“触摸已到达 Flutter”还是“系统/窗口层没有分发输入”。'
          : 'Previous UI session recorded touch input: $downCount down event(s), $upCount up event(s), last input kind ${kind.isEmpty ? 'unknown' : kind}, about ${_formatMs(sinceLastInputMs)} before session interruption. If you tapped while the page did not respond, this helps distinguish whether input reached Flutter or was blocked by the system/window layer.';
  String diagnosticAndroidPreviousInputEvents(
    int downCount,
    int upCount,
    int sinceLastInputMs,
    String kind,
  ) =>
      isZh
          ? '上一次 Android 原生窗口记录到触摸输入：按下 $downCount 次，抬起 $upCount 次，最后一次输入类型为 ${kind.isEmpty ? 'unknown' : kind}，距离会话中断约 ${_formatMs(sinceLastInputMs)}。如果 Flutter 输入计数没有同步增长，卡顿更可能发生在 Android 收到输入之后、Flutter 处理或渲染之前。'
          : 'The previous native Android window recorded touch input: $downCount down event(s), $upCount up event(s), last input kind ${kind.isEmpty ? 'unknown' : kind}, about ${_formatMs(sinceLastInputMs)} before session interruption. If Flutter input counters did not also advance, the freeze is more likely after Android received input and before Flutter handled or rendered it.';
  String diagnosticAndroidMainThreadStalled(int count, int lagMs) => isZh
      ? 'Android 主线程 watchdog 记录到 $count 次无响应，最近一次持续 ${_formatMs(lagMs)}。这说明卡顿发生在原生 Android 主线程，而不只是 Flutter 页面逻辑。'
      : 'Android main-thread watchdog recorded $count stall(s), latest duration ${_formatMs(lagMs)}. This means the freeze happened on the native Android main thread, not only in Flutter UI logic.';
  String diagnosticAndroidMainThreadTeardownStall(int count, int lagMs) => isZh
      ? 'Android 主线程 watchdog 记录到 $count 次无响应，最近一次持续 ${_formatMs(lagMs)}；堆栈位于 Flutter Surface/窗口销毁路径。如果你刚刚手动关闭应用，这更可能是关闭或切后台时的窗口销毁卡顿，不能单独证明 15:35 开始的页面卡死根因。'
      : 'Android main-thread watchdog recorded $count stall(s), latest duration ${_formatMs(lagMs)}; the stack is in Flutter Surface/window teardown. If you had just manually closed the app, this is more likely a close/background teardown stall and does not by itself prove the original UI freeze cause.';
  String diagnosticAndroidMainThreadPending(int lagMs) => isZh
      ? 'Android 主线程 watchdog 当前仍在等待响应，已等待 ${_formatMs(lagMs)}。'
      : 'Android main-thread watchdog is still waiting for an acknowledgement, pending for ${_formatMs(lagMs)}.';
  String diagnosticAndroidProcessExit(String reason, String description) {
    final detail = description.trim();
    final isVendorStop = processExitLooksLikeVendorStop(
      reason: reason,
      description: detail,
    );
    final vendorStopNote = isVendorStop
        ? (isZh
            ? '如果这是你在页面无响应后手动关闭应用，这条记录只能说明上一会话如何结束，不能单独证明卡死根因。'
            : 'If you manually closed the app after it became unresponsive, this only explains how the previous session ended; it does not prove the original freeze cause by itself.')
        : '';
    if (isZh) {
      return detail.isEmpty
          ? 'Android 系统记录到上一次进程退出原因：$reason。'
          : 'Android 系统记录到上一次进程退出原因：$reason；描述：$detail。$vendorStopNote';
    }
    return detail.isEmpty
        ? 'Android recorded previous process exit reason: $reason.'
        : 'Android recorded previous process exit reason: $reason; description: $detail. $vendorStopNote';
  }

  String diagnosticAndroidRuntimeDiagnosticsPartial(int count, String error) => isZh
      ? 'Android 运行诊断采集有 $count 个模块失败${error.isEmpty ? '' : '，最近错误：$error'}。当前状态仍可导出，但部分环境或卡顿证据可能缺失。'
      : 'Android runtime diagnostics had $count module failure(s)${error.isEmpty ? '' : '; latest error: $error'}. The current status can still be exported, but some environment or freeze evidence may be missing.';
  String get diagnosticFilterSuspectAction =>
      isZh ? '在实时连接中查看可疑项。' : 'Inspect suspect items in Live connections.';
  String get diagnosticExportAction => isZh
      ? '导出诊断日志后继续排查。'
      : 'Export the diagnostics log for further troubleshooting.';
  String get problemDomains => isZh ? '问题域名' : 'Problem domains';
  String problemDomainChip(
    String host,
    int suspects,
    int failedSamples,
    int active,
  ) {
    final parts = <String>[];
    if (suspects > 0) {
      parts.add(isZh ? '可疑$suspects' : 'suspect $suspects');
    }
    if (failedSamples > 0) {
      parts.add(isZh ? '失败$failedSamples' : 'failed $failedSamples');
    }
    if (active > 0) {
      parts.add(isZh ? '活跃$active' : 'active $active');
    }
    return parts.isEmpty ? host : '$host · ${parts.join(' · ')}';
  }

  String get probePresetCloudflare =>
      isZh ? 'Cloudflare 204' : 'Cloudflare 204';
  String get probePresetBaidu => isZh ? '百度' : 'Baidu';
  String get probePresetExample => isZh ? '示例站点' : 'Example site';
  String get connectionSelfTest => isZh ? '候选出口探测' : 'Candidate egress probe';
  String get runSelfTest => isZh ? '探测' : 'Probe';
  String get selfTestChecking =>
      isZh ? '正在探测候选出口' : 'Probing candidate egress paths';
  String get selfTestNotRun =>
      isZh ? '尚未探测候选出口' : 'Candidate egress not probed';
  String get selfTestUnavailable => isZh
      ? '启动 VPN 后可探测候选出口'
      : 'Candidate egress probing is available after VPN starts';
  String selfTestSummary(int ok, int total) =>
      isZh ? '$ok/$total 条候选路径通过探测' : '$ok/$total candidate paths passed';
  String selfTestFailed(int total) =>
      isZh ? '0/$total 条候选路径通过探测' : '0/$total candidate paths passed';
  String selfTestTruncated(int tested, int total, int ok) => isZh
      ? '已探测 $tested/$total 条候选路径，其中 $ok 条通过；其余路径未探测'
      : 'Probed $tested/$total candidate paths; $ok tested paths passed; remaining paths were not probed';
  String get connectionSelfTestScopeNotice => isZh
      ? '这里只验证 Mihomo 候选出口；不代表浏览器、Android VPN 路由、TUN 或 DNS 已可用。探测会向填写的远程端点发起请求。'
      : 'This checks Mihomo candidate egress only; it does not prove browser, Android VPN routing, TUN, or DNS availability. A probe sends a request to the entered remote endpoint.';
  String get probePaths => isZh ? '探测路径' : 'Probe paths';
  String get probeUrl => isZh ? '探测 URL' : 'Probe URL';
  String get samplesRecorded => isZh ? '已写入样本' : 'Samples recorded';
  String get samplesNotRecorded => isZh ? '未写入样本' : 'Samples not recorded';
  String get startupSelfTestSamplesNotRecorded => isZh
      ? '启动时的候选出口探测未写入样本；点“探测路径”会写入样本并更新缓存。'
      : 'The startup candidate-egress probe did not record samples; tap Probe paths to record samples and update cache.';
  String get routingReloaded => isZh ? '路由已重载' : 'Routing reloaded';
  String get routingReloadNotApplied =>
      isZh ? '路由未重载' : 'Routing reload not applied';
  String get runtimeApplyCommitted => isZh
      ? '运行配置变更已提交，正在确认应用状态'
      : 'Runtime change committed; checking apply status';
  String get runtimeApplyStatusTitle =>
      isZh ? '运行配置应用状态' : 'Runtime apply status';
  String get runtimeApplyPending => isZh
      ? '运行配置变更已提交，等待运行中的 VPN 应用'
      : 'Runtime change committed; waiting for the running VPN to apply it';
  String runtimeApplyPendingDetail(String error) => error.isEmpty
      ? runtimeApplyPending
      : isZh
          ? '$runtimeApplyPending：$error'
          : '$runtimeApplyPending: $error';
  String get runtimeApplyApplied =>
      isZh ? '运行配置变更已应用到运行中的 VPN' : 'Runtime change applied to the running VPN';
  String get runtimeApplyNotRequired => isZh
      ? '运行配置变更已提交；当前 VPN 无需应用'
      : 'Runtime change committed; the current VPN does not require an apply';
  String runtimeApplyFailed(String detail) => isZh
      ? '运行配置变更已提交，但运行中的 VPN 应用失败${detail.isEmpty ? '' : '：$detail'}'
      : 'Runtime change committed, but the running VPN failed to apply it${detail.isEmpty ? '' : ': $detail'}';
  String runtimeApplyCommittedRefreshFailed(String detail) => isZh
      ? '运行配置变更已提交，但权威状态刷新失败${detail.isEmpty ? '' : '：$detail'}'
      : 'Runtime change committed, but authoritative state refresh failed${detail.isEmpty ? '' : ': $detail'}';
  String get routingCacheUpdated => isZh ? '路径学习已更新' : 'Route learning updated';
  String get routingCacheUnchanged =>
      isZh ? '路径学习没有产生新的排序' : 'Path learning did not change the order';
  String get routingCacheUpdatedNotReloaded => isZh
      ? '路径学习已更新，将用于后续新连接'
      : 'Route learning updated for subsequent new connections';
  String get pathSource => isZh ? '路径来源' : 'Path source';
  String get sourceId => isZh ? '来源 ID' : 'Source ID';
  String get compiledRuleSourceStale => isZh
      ? '来源记录已变化：此预览可能来自旧规则或旧缓存。重新编译后可更新操作入口。'
      : 'Source record changed: this preview may come from an older rule or cache. Recompile to refresh actions.';
  String get pathDelayTestFailed =>
      isZh ? '路径无法访问当前探测 URL' : 'Probe URL is unreachable through this path';
  String get runtimeObservations => isZh ? '运行观察' : 'Runtime observations';
  String get runtimeConnections => isZh ? '实时连接' : 'Live connections';
  String get runtimeLearning => isZh ? '自动学习' : 'Runtime learning';
  String get runtimeLogLevel => isZh ? '连接日志等级' : 'Connection log level';
  String get expertParameters => isZh ? '专家参数' : 'Expert parameters';
  String get expertParametersBody => isZh
      ? '连接日志、失败判定和探测采样；通常无需修改。'
      : 'Connection logs, failure classification, and probe sampling. Usually no changes are needed.';
  String get activeConnections => isZh ? '活跃连接' : 'Active connections';
  String get suspectConnections => isZh ? '可疑连接' : 'Suspect connections';
  String get recentSamples => isZh ? '最近样本' : 'Recent samples';
  String get refreshRuntimeData => isZh ? '刷新连接' : 'Refresh connections';
  String get clearRuntimeDiagnostics => isZh ? '清除诊断数据' : 'Clear diagnostics';
  String get clearRuntimeDiagnosticsConfirm => isZh
      ? '将清除实时连接、最近样本和路径学习记录。NetPilot 会重新了解当前网络，适合在重新复现问题前使用。'
      : 'This clears live connections, recent samples, and path-learning records. NetPilot will learn this network again; use it before reproducing an issue.';
  String get runtimeRealtimeHint => isZh
      ? '近实时显示经过 NetPilot 的连接；连接建立后会出现，关闭后补齐结果。'
      : 'Near-real-time connections through NetPilot. New connections appear first, then update when closed.';
  String runtimeLastRefresh(String value) => isZh
      ? '近实时连接日志 · 最近刷新 $value'
      : 'Near-real-time connection log · refreshed $value';
  String get runtimeDataFilter => isZh ? '筛选运行数据' : 'Filter runtime data';
  String get runtimeDataFilterHint => isZh
      ? '域名、CIDR、规则类型、出口或失败原因'
      : 'Domain, CIDR, rule type, outbound, or failure reason';
  String get runtimeFilterAll => isZh ? '全部' : 'All';
  String get runtimeFilterSuspect => isZh ? '可疑' : 'Suspect';
  String get runtimeFilterActive => isZh ? '活跃' : 'Active';
  String get runtimeFilterObservations => isZh ? '连接' : 'Connections';
  String get runtimeFilterSamples => isZh ? '样本' : 'Samples';
  String get clearRuntimeDataFilter => isZh ? '清除筛选' : 'Clear filter';
  String runtimeFilterResult(int observations, int samples) => isZh
      ? '筛选结果：$observations 条观察，$samples 条样本'
      : 'Filtered: $observations observations, $samples samples';
  String runtimeFilterSemanticsSummary(
    String query,
    int displayedObservations,
    int matchingObservations,
    int displayedSamples,
    int matchingSamples,
  ) {
    final normalizedQuery = query.trim();
    final queryLabel =
        normalizedQuery.isEmpty ? (isZh ? '未设置' : 'none') : normalizedQuery;
    final result = runtimeFilterResult(matchingObservations, matchingSamples);
    final coverage = runtimeFilterCoverage(
      displayedObservations,
      matchingObservations,
      displayedSamples,
      matchingSamples,
    );
    return isZh
        ? '筛选查询：$queryLabel；$result；$coverage'
        : 'Filter query: $queryLabel; $result; $coverage';
  }

  String runtimeFilterCoverage(
    int displayedObservations,
    int matchingObservations,
    int displayedSamples,
    int matchingSamples,
  ) =>
      isZh
          ? '当前显示 $displayedObservations/$matchingObservations 条匹配连接，'
              '$displayedSamples/$matchingSamples 条匹配样本。'
          : 'Showing $displayedObservations/$matchingObservations matching '
              'connections and $displayedSamples/$matchingSamples matching samples.';
  String runtimeShowMore(int observations, int samples) => isZh
      ? '显示更多（剩余 $observations 条连接、$samples 条样本）'
      : 'Show more ($observations connections and $samples samples remaining)';
  String runtimeEvidenceLoadedCoverage(
    int scopedObservations,
    int returnedObservations,
    int totalObservations,
    int scopedSamples,
    int returnedSamples,
    int totalSamples, {
    bool exactObservations = false,
    bool exactMetricSamples = false,
  }) {
    final exact = exactObservations && exactMetricSamples;
    if (isZh) {
      return exact
          ? '当前会话精确命中 $scopedObservations 条连接、$scopedSamples 条样本；'
              '已排尽当前 owner 的 Core 保留快照。'
          : '当前会话命中 $scopedObservations 条连接、$scopedSamples 条样本；'
              '本次查询从 Core 返回 $returnedObservations/$totalObservations 条连接、'
              '$returnedSamples/$totalSamples 条样本。筛选只作用于本次已返回的有界数据。';
    }
    return exact
        ? 'Exact current-session matches: $scopedObservations connections and '
            '$scopedSamples samples. The retained Core snapshots for this '
            'owner were fully drained.'
        : 'Current-session matches: $scopedObservations connections and '
            '$scopedSamples samples. This query returned '
            '$returnedObservations/$totalObservations connections and '
            '$returnedSamples/$totalSamples samples from Core. Filters apply '
            'only to the returned bounded data.';
  }

  String runtimeChangeLoadedCoverage(
    int returned,
    int total, {
    required bool exact,
    required bool retentionSaturated,
  }) {
    if (isZh) {
      final scope = exact ? '已排尽当前 profile 的保留变更' : '当前仅为有界变更窗口';
      final retention = retentionSaturated ? '；保留池已满，更早变更可能已淘汰' : '';
      return '$scope：$returned/$total$retention。';
    }
    final scope = exact
        ? 'Fully drained retained profile changes'
        : 'Bounded change window';
    final retention = retentionSaturated
        ? '; retention is saturated and older changes may be evicted'
        : '';
    return '$scope: $returned/$total$retention.';
  }

  String runtimeEvidenceExcluded(
    int observations,
    int samples, {
    required bool hasCurrentOwner,
  }) {
    if (!hasCurrentOwner) {
      return isZh
          ? '当前没有可核对的隧道 owner；已隐藏 $observations 条历史连接和 $samples 条历史样本。'
          : 'No current tunnel owner is available; $observations historical '
              'connections and $samples historical samples are hidden.';
    }
    return isZh
        ? '另有 $observations 条连接和 $samples 条样本与当前会话或已应用配置不完全一致，已排除。'
        : '$observations connections and $samples samples did not exactly '
            'match the current session or applied artifact and were excluded.';
  }

  String get domainInsightTitle => isZh ? '访问问题摘要' : 'Access issue summary';
  String domainInsightFor(String host) => isZh ? '目标：$host' : 'Target: $host';
  String domainInsightCounts(int observations, int samples, int caches) => isZh
      ? '$observations 条连接，$samples 条样本，$caches 条缓存'
      : '$observations connections, $samples samples, $caches cache entries';
  String domainInsightKeywordQuery(String value) => isZh
      ? '当前输入 "$value" 是关键词筛选，会匹配相关域名，但不能直接判断某个具体服务是否可访问。请输入完整域名，例如 service.example。'
      : 'The input "$value" is a keyword filter. It can match related domains, but it cannot diagnose a specific service directly. Enter a complete domain such as service.example.';
  String domainInsightMatchedHosts(String hosts) =>
      isZh ? '实际匹配域名：$hosts' : 'Matched hosts: $hosts';
  String get domainInsightNoData => isZh
      ? '还没有这个域名的运行数据。请先在浏览器复现失败，或把上方探测 URL 改成这个站点后执行路径探测。'
      : 'No runtime data for this domain yet. Reproduce the failure in the browser, or set the probe URL above to this site and run path diagnostics.';
  String get domainInsightAllProbeFailed => isZh
      ? '路径探测显示所有候选路径都无法访问该 URL，优先检查 YAML 里的路径顺序、代理组和直连网络。'
      : 'Path diagnostics show every candidate path failed for this URL. Check YAML path order, proxy groups, and direct connectivity first.';
  String get domainInsightIncompleteAllProbeFailed => isZh
      ? '已探测路径全部失败，但探测覆盖不完整；其余路径结果未知。'
      : 'Every probed path failed, but probe coverage is incomplete; remaining path results are unknown.';
  String get domainInsightIncompleteProbe => isZh
      ? '候选路径探测覆盖不完整，不能把已测路径的结果当作全部候选路径的结论。'
      : 'Candidate-path probe coverage is incomplete; tested path results do not represent every candidate path.';
  String get domainInsightPartialProbeFailed => isZh
      ? '路径探测显示只有部分路径失败，可以把规则或缓存调整到成功路径。'
      : 'Path diagnostics show only some paths failed. Route this domain to one of the successful paths.';
  String get domainInsightActiveConnections => isZh
      ? '这个域名有连接仍在进行。如果页面卡住，通常说明请求已进入 NetPilot，但尚未收到有效下行或尚未关闭。'
      : 'This domain has active connections. If the page is stuck, the request has entered NetPilot but has not received useful downstream traffic or has not closed yet.';
  String get domainInsightSuspectTraffic => isZh
      ? '运行观察显示连接有上行但没有下行，通常表示当前出口路径无法完成访问或被对端关闭。'
      : 'Runtime observations show upload without downstream traffic, which usually means the selected outbound cannot complete the request or the peer closed it.';
  String get domainInsightFailedSamples => isZh
      ? '最近样本对这个域名均失败，当前选择的路径大概率不可用。'
      : 'Recent samples for this domain failed, so the selected path is likely unavailable.';
  String domainInsightCachedFailedPath(String path) => isZh
      ? '路径学习记录曾选择 $path，但该路径最近有失败记录，建议清除学习记录或调整规则。'
      : 'Path learning previously selected $path, but that path has recent failures. Clear the learning record or adjust the rule.';
  String get domainInsightReachableElsewhere => isZh
      ? '已有成功路径记录。若浏览器仍失败，通常是浏览器实际命中的路径和成功路径不同，或静态 YAML 规则优先级不符合预期。'
      : 'A successful path exists. If the browser still fails, it may be using a different path than the successful one, or the YAML rule priority is not what you expect.';
  String get domainInsightNoClearFailure => isZh
      ? '没有看到明确失败。请刷新运行数据、复现访问失败，或对该 URL 执行路径探测。'
      : 'No clear failure is visible. Refresh runtime data, reproduce the failure, or run path diagnostics for this URL.';
  String get domainInsightOverrideDisabled => isZh
      ? '动态规则总开关已关闭：手工规则、缓存和学习结果都不会改变当前 YAML 路由。'
      : 'The dynamic-rules master switch is off: manual rules, cache, and learning results do not change the active YAML routing.';
  String domainInsightProbeEvidence(int ok, int failed) =>
      isZh ? '路径探测：$ok 条成功，$failed 条失败' : 'Path probe: $ok ok, $failed failed';
  String domainInsightActiveEvidence(int count) =>
      isZh ? '活跃连接：$count 条' : 'Active connections: $count';
  String domainInsightRecentPath(String path) =>
      isZh ? '最近出口：$path' : 'Latest outbound: $path';
  String domainInsightFailedSample(String path, String reason) => isZh
      ? '失败样本：$path${reason.isEmpty ? '' : '，$reason'}'
      : 'Failed sample: $path${reason.isEmpty ? '' : ', $reason'}';
  String domainInsightCachePath(String path, String reason) => isZh
      ? '缓存选择：$path${reason.isEmpty ? '' : '，$reason'}'
      : 'Cache selected: $path${reason.isEmpty ? '' : ', $reason'}';
  String get noFilteredRuntimeData =>
      isZh ? '没有匹配的运行观察或样本。' : 'No matching runtime observations or samples.';
  String get noRuntimeObservations => isZh
      ? '暂无运行观察。启动 VPN 后会记录连接结果。'
      : 'No runtime observations yet. Start the VPN to record connection results.';
  String get traffic => isZh ? '流量' : 'Traffic';
  String get connectionState => isZh ? '状态' : 'State';
  String runtimeConnectionState(String state) {
    switch (state) {
      case 'new':
        return isZh ? '新建' : 'New';
      case 'active':
        return isZh ? '传输中' : 'Active';
      case 'closed':
        return isZh ? '已关闭' : 'Closed';
      default:
        return state.isEmpty ? (isZh ? '未知' : 'Unknown') : state;
    }
  }

  String get destination => isZh ? '目标' : 'Destination';
  String get runtimeHost => isZh ? '主机' : 'Host';
  String get matchedRule => isZh ? '匹配规则' : 'Matched rule';
  String get outbound => isZh ? '出口' : 'Outbound';
  String get outboundType => isZh ? '出口类型' : 'Outbound type';
  String get connectionChain => isZh ? '连接链路' : 'Connection chain';
  String get reason => isZh ? '原因' : 'Reason';
  String get observedAt => isZh ? '观察时间' : 'Observed';
  String get vpnRequired => isZh ? '启动 VPN 后可用' : 'Available after VPN starts';
  String get compiledConfigHash => isZh ? '编译配置哈希' : 'Compiled config hash';
  String get previewArtifactHash => isZh ? '预览产物哈希' : 'Preview artifact hash';
  String get lastCompile => isZh ? '最近编译' : 'Last compile';
  String get lastCompileError => isZh ? '最近编译错误' : 'Last compile error';
  String get executionPreview => isZh ? '执行预览' : 'Execution preview';
  String get tunExecutionMode => isZh ? 'TUN 执行模式' : 'TUN execution mode';
  String get hostExternalFdTun => isZh ? 'Host 外部 FD' : 'Host external FD';
  String get mihomoConfigTun =>
      isZh ? 'Mihomo 配置内置 TUN' : 'Mihomo config-owned TUN';
  String get hostAutoRoute => isZh ? 'Host 自动路由' : 'Host auto route';
  String get hostStrictRoute => isZh ? 'Host 严格路由' : 'Host strict route';
  String get mihomoAutoRoute => isZh ? 'Mihomo 自动路由' : 'Mihomo auto route';
  String get mihomoStrictRoute => isZh ? 'Mihomo 严格路由' : 'Mihomo strict route';
  String get mihomoAutoDetectInterface =>
      isZh ? 'Mihomo 自动检测接口' : 'Mihomo auto-detect interface';
  String get tunStackAndMtu => isZh ? 'TUN 栈 / MTU' : 'TUN stack / MTU';
  String get dnsHijack => isZh ? 'DNS 劫持' : 'DNS hijack';
  String get firstMatchRuleTarget =>
      isZh ? '首条 MATCH 路径' : 'First MATCH target';
  String get routeRuleCount => isZh ? '路由规则' : 'Route rules';
  String get previewArtifactConfig =>
      isZh ? '配置产物预览' : 'Configuration artifact preview';
  String get runtimeRulesApplied => isZh ? '已注入运行时规则' : 'Applied runtime rules';
  String get importedProfile => isZh ? '已导入配置' : 'Imported profile';
  String get rawProfile => isZh ? '原始配置' : 'Raw profile';
  String get profileWarnings => isZh ? '导入提示' : 'Import warnings';
  String get compileWarnings => isZh ? '编译提示' : 'Compile warnings';
  String get previewWarnings => isZh ? '预览提示' : 'Preview warnings';
  String get nodeList => isZh ? '节点列表' : 'Node list';
  String get staticRuleList => isZh ? '静态规则列表' : 'Static rule list';
  String get succeeded => isZh ? '成功' : 'Succeeded';
  String get failed => isZh ? '失败' : 'failed';
  String get emptyBridgeResponse =>
      isZh ? '平台通道没有返回数据。' : 'The platform bridge returned no data.';
  String get bridgeRequestFailed =>
      isZh ? '平台通道请求失败。' : 'The platform bridge request failed.';

  String cacheTtlLabel(int seconds) {
    switch (seconds) {
      case 3600:
        return isZh ? '1 小时' : '1 hour';
      case 86400:
        return isZh ? '1 天' : '1 day';
      case 604800:
        return isZh ? '7 天' : '7 days';
      case 2592000:
        return isZh ? '30 天' : '30 days';
      default:
        return isZh ? '${seconds}s' : '${seconds}s';
    }
  }

  String suspectThresholdLabel(int count) {
    return isZh ? '$count 次' : '$count times';
  }

  String probeTimeoutLabel(int milliseconds) {
    if (milliseconds >= 1000) {
      return '${milliseconds ~/ 1000}s';
    }
    return '${milliseconds}ms';
  }

  String probeExpectedLabel(String value) {
    switch (value) {
      case 'auto':
        return isZh ? '自动' : 'Auto';
      default:
        return value;
    }
  }

  String runtimeLogLevelLabel(String value) {
    switch (value) {
      case 'debug':
        return isZh ? '调试：记录全部连接生命周期' : 'Debug: all connection lifecycle';
      case 'info':
        return isZh ? '信息：记录关闭后的连接结果' : 'Info: closed connection results';
      case 'error':
      default:
        return isZh
            ? '错误：仅记录可疑或失败连接'
            : 'Error: suspect or failed connections only';
    }
  }

  String bandwidthBytesLabel(int bytes) {
    if (bytes >= 1024 * 1024) {
      return '${bytes ~/ 1024 ~/ 1024} MB';
    }
    if (bytes >= 1024) {
      return '${bytes ~/ 1024} KB';
    }
    return '$bytes B';
  }

  String matchKindLabel(String value) {
    switch (value) {
      case 'DOMAIN-SUFFIX':
        return isZh ? '域名后缀' : 'Domain suffix';
      case 'DOMAIN':
        return isZh ? '完整域名' : 'Exact domain';
      case 'DOMAIN-KEYWORD':
        return isZh ? '域名关键词' : 'Domain keyword';
      case 'IP-CIDR':
        return isZh ? 'IP CIDR' : 'IP CIDR';
      case 'IP-CIDR6':
        return isZh ? 'IPv6 CIDR' : 'IPv6 CIDR';
      case 'MATCH':
        return isZh ? '全部流量' : 'All traffic';
      default:
        return value;
    }
  }

  String strategy(String value) {
    switch (value) {
      case 'latency_first':
        return isZh ? '延迟优先' : 'Latency first';
      case 'bandwidth_first':
        return isZh ? '带宽优先' : 'Bandwidth first';
      case 'manual_order':
        return isZh ? '手动顺序' : 'Manual order';
      case 'sticky':
        return isZh ? '缓存优先' : 'Sticky';
      case 'balanced':
      default:
        return isZh ? '均衡' : 'Balanced';
    }
  }

  String cacheReason(String value) {
    switch (value) {
      case 'first successful path in configured order':
        return isZh
            ? '按候选顺序选择首个成功路径'
            : 'First successful path in candidate order';
      case 'lowest measured latency':
        return isZh ? '延迟最低' : 'Lowest measured latency';
      case 'highest measured throughput':
        return isZh ? '吞吐量最高' : 'Highest measured throughput';
      case 'highest balanced score':
        return isZh ? '综合评分最高' : 'Highest balanced score';
      case 'manually fixed path':
        return isZh ? '手动固定路径' : 'Manually fixed path';
      case 'first candidate before runtime metrics':
        return isZh
            ? '运行指标不足，使用首个候选路径'
            : 'First candidate before runtime metrics';
      case 'mock cache':
        return isZh ? '模拟缓存' : 'Mock cache';
      default:
        return value;
    }
  }

  String cacheSourceValue(String value) {
    switch (value) {
      case 'runtime':
        return isZh ? '运行时样本' : 'Runtime samples';
      case 'manual':
        return isZh ? '手动配置' : 'Manual';
      case 'mock':
        return isZh ? '模拟数据' : 'Mock';
      default:
        return value;
    }
  }

  String runtimeChangeKind(String value) {
    switch (value) {
      case 'runtime_policy':
        return isZh ? '运行策略' : 'Runtime policy';
      case 'rule_overlay':
        return isZh ? 'NetPilot 规则' : 'NetPilot rule';
      case 'decision_cache':
        return isZh ? '路径学习' : 'Path learning';
      case 'runtime_diagnostics':
        return isZh ? '诊断数据' : 'Diagnostics data';
      default:
        return value;
    }
  }

  String runtimeChangeAction(String value) {
    switch (value) {
      case 'create':
        return isZh ? '新增' : 'Created';
      case 'update':
        return isZh ? '更新' : 'Updated';
      case 'delete':
        return isZh ? '删除' : 'Deleted';
      case 'learn':
        return isZh ? '学习' : 'Learned';
      case 'remove':
        return isZh ? '移除' : 'Removed';
      case 'clear':
        return isZh ? '清除' : 'Cleared';
      case 'clear_all':
        return isZh ? '清除全部' : 'Cleared all';
      case 'clear_match':
        return isZh ? '清除匹配项' : 'Cleared match';
      default:
        return value;
    }
  }

  String runtimeRollbackAction(String value) {
    switch (value) {
      case 'restore_policy':
        return isZh ? '恢复旧策略' : 'Restore previous policy';
      case 'edit_policy':
        return isZh ? '调整策略' : 'Edit policy';
      case 'restore_rule':
        return isZh ? '恢复旧规则' : 'Restore previous rule';
      case 'delete_rule':
        return isZh ? '删除新规则' : 'Delete new rule';
      case 'edit_rule':
        return isZh ? '编辑规则' : 'Edit rule';
      case 'recreate_rule':
        return isZh ? '重新创建规则' : 'Recreate rule';
      case 'clear_cache':
        return isZh ? '清除此学习记录' : 'Clear this learning record';
      case 'restore_cache':
        return isZh ? '恢复旧学习记录' : 'Restore previous learning record';
      case 'learn_again':
        return isZh ? '等待重新学习' : 'Learn again';
      case 'collect_again':
        return isZh ? '重新采集诊断' : 'Collect again';
      default:
        return value;
    }
  }

  String runtimeRuleSourceValue(String value) {
    switch (value) {
      case 'fixed_overlay':
        return isZh ? '固定路径规则' : 'Fixed-path rule';
      case 'decision_cache':
        return isZh ? '路径学习' : 'Path learning';
      case 'overlay_primary':
        return isZh ? '规则候选首选' : 'Rule primary candidate';
      default:
        return value;
    }
  }

  String pathSourceLabel(String value) {
    switch (value) {
      case 'request':
        return isZh ? '手动指定' : 'Manual request';
      case 'rule_overlay_fixed':
        return isZh ? '固定路径规则' : 'Fixed-path rule';
      case 'rule_overlay':
        return isZh ? 'NetPilot 规则' : 'NetPilot rule';
      case 'runtime_policy':
        return isZh ? '运行策略' : 'Runtime policy';
      case 'available_paths':
        return isZh ? '可用路径' : 'Available paths';
      case 'unavailable':
        return isZh ? '不可用' : 'Unavailable';
      default:
        return value;
    }
  }

  String statusLabel(String value) {
    switch (value) {
      case 'running':
        return running;
      case 'starting':
        return starting;
      case 'stopping':
        return stopping;
      case 'awaiting_authorization':
      case 'waiting_permission':
        return waitingPermission;
      case 'stopped':
        return stopped;
      case 'failed':
      case 'error':
        return error;
      default:
        return unknown;
    }
  }

  String routingCacheStatus({
    required bool cacheUpdated,
    required bool reloadRequested,
  }) {
    if (cacheUpdated && reloadRequested) {
      return routingReloaded;
    }
    if (cacheUpdated) {
      return routingCacheUpdatedNotReloaded;
    }
    return routingCacheUnchanged;
  }

  String pathProbeSampleStatus({
    required bool recordSamples,
    required bool samplesRecorded,
    required int sampleCount,
    String sampleError = '',
  }) {
    if (samplesRecorded) {
      return '$samplesRecordedLabel: $sampleCount';
    }
    if (!recordSamples) {
      return startupSelfTestSamplesNotRecorded;
    }
    if (sampleError.trim().isNotEmpty) {
      return '$samplesNotRecorded: ${pathProbeError(sampleError)}';
    }
    return samplesNotRecorded;
  }

  String get samplesRecordedLabel => samplesRecorded;

  String pathProbeError(String value) {
    final normalized = _stripErrorPrefix(value);
    switch (normalized) {
      case '':
        return failed;
      case 'timeout':
      case 'SocketTimeoutException':
        return isZh ? '探测超时' : 'Probe timed out';
      case 'An error occurred in the delay test':
      case 'probe URL unreachable through this path':
        return pathDelayTestFailed;
      case 'missing delay':
        return isZh ? '探测响应缺少延迟数据' : 'Probe response has no delay data';
      case 'empty path tag':
        return isZh ? '路径标签为空' : 'Path tag is empty';
      default:
        if (normalized.startsWith('http ')) {
          return isZh ? '探测接口返回 $normalized' : 'Probe API returned $normalized';
        }
        return normalized;
    }
  }

  String errorMessage(Object error) {
    return bridgeError(_stripErrorPrefix(error.toString()));
  }

  String _stripErrorPrefix(String value) {
    return value
        .replaceFirst(RegExp(r'^Bad state:\s*'), '')
        .replaceFirst(RegExp(r'^FormatException:\s*'), '')
        .replaceFirst(RegExp(r'^Exception:\s*'), '')
        .trim();
  }

  String bridgeError(String value) {
    switch (value) {
      case 'empty bridge response':
        return emptyBridgeResponse;
      case 'bridge request failed':
        return bridgeRequestFailed;
      case 'control.v1 platform bootstrap failed':
        return isZh
            ? '本机服务暂时未就绪。当前配置仍保存在本机，请稍后重试；NetPilot 不会把它当作未导入。'
            : 'The local service is not ready yet. Saved profiles remain on this device; retry shortly. NetPilot will not treat them as missing.';
      case 'file selection cancelled':
        return isZh ? '已取消选择文件。' : 'File selection was cancelled.';
      case 'selected file is unavailable':
        return isZh ? '选择的文件不可用。' : 'The selected file is unavailable.';
      case 'probe URL must be http or https and include a host':
        return isZh
            ? '探测 URL 必须是包含主机名的 http 或 https 地址。'
            : 'Probe URL must be an http or https URL with a host.';
      case 'selected file is empty':
        return isZh ? '选择的文件为空。' : 'The selected file is empty.';
      case 'failed to read selected file':
        return isZh ? '读取选择的文件失败。' : 'Failed to read the selected file.';
      case 'another file picker request is active':
        return isZh
            ? '已有一个文件选择请求正在进行。'
            : 'Another file picker request is active.';
      case 'another notification permission request is active':
        return isZh
            ? '已有一个通知权限请求正在进行。'
            : 'Another notification permission request is active.';
      case 'VPN is not running':
        return isZh ? '请先启动 VPN。' : 'Start VPN first.';
      case 'profile_id is required':
        return isZh ? '缺少配置 ID。' : 'Profile ID is required.';
      case 'current routing policy is unavailable':
        return isZh
            ? '当前策略状态尚未同步，请重新同步后再试。'
            : 'The current policy has not synced yet. Sync it and try again.';
      case 'selected built-in policy could not be confirmed':
        return isZh
            ? '策略提交后未能确认当前状态，请重新同步。'
            : 'The selected policy could not be confirmed after commit. Sync it again.';
      case 'profile content could not be imported':
        return profileCannotBeUsed;
      case 'clash API is unavailable':
        return isZh
            ? 'Clash API 当前不可用，请确认 VPN 已启动。'
            : 'Clash API is unavailable. Check that VPN is running.';
      case 'profile content or profile_id is required':
        return isZh
            ? '缺少配置内容或配置 ID。'
            : 'Profile content or profile ID is required.';
      case 'runtime apply outcome has invalid state-version metadata':
      case 'not-required artifact apply snapshot is inconsistent':
      case 'pending artifact apply snapshot is inconsistent':
      case 'applied artifact snapshot is inconsistent':
      case 'failed artifact apply snapshot is inconsistent':
      case 'desired artifact does not identify the target state version':
      case 'applied artifact does not identify the applied state version':
        return tunnelStateSyncFailed;
      default:
        if (value.startsWith('open app settings failed:')) {
          final detail =
              value.substring('open app settings failed:'.length).trim();
          return isZh
              ? '打开系统设置失败：$detail'
              : 'Failed to open system settings: $detail';
        }
        if (value.startsWith('vpn permission request failed:')) {
          final detail =
              value.substring('vpn permission request failed:'.length).trim();
          return isZh
              ? '打开系统 VPN 弹窗失败：$detail'
              : 'Failed to open the system VPN dialog: $detail';
        }
        if (value.startsWith('bridge request timed out:')) {
          final detail =
              value.substring('bridge request timed out:'.length).trim();
          return isZh
              ? '平台通道请求超时：$detail。页面已恢复可操作，请导出诊断日志继续排查。'
              : 'Platform bridge request timed out: $detail. The page is interactive again; export diagnostics to continue troubleshooting.';
        }
        return value;
    }
  }

  String statusMessage(String value) {
    if (value == 'request received') {
      return startRequestReceived;
    }
    if (value == 'requesting VPN start') {
      return vpnStartRequested;
    }
    if (value == 'start service requested') {
      return startServiceRequested;
    }
    if (value == 'service created') {
      return vpnServiceCreated;
    }
    if (value.startsWith('onStartCommand action=')) {
      return vpnServiceStartCommandReceived;
    }
    if (value == 'foreground service active') {
      return foregroundServiceActive;
    }
    if (value == 'starting VPN') {
      return startingVpn;
    }
    if (value == 'start request watchdog fired') {
      return startWatchdogFired;
    }
    if (value == 'tunnel startup watchdog fired') {
      return tunnelStartupWatchdogFired;
    }
    if (value == 'stale tunnel startup ignored') {
      return staleTunnelStartupIgnored;
    }
    if (value.startsWith('stale tunnel startup failed:')) {
      return staleTunnelStartupIgnored;
    }
    if (value == 'stale VPN start request ignored') {
      return staleVpnStartRequestIgnored;
    }
    if (value == 'start cancelled') {
      return startCancelled;
    }
    if (value == 'mock') {
      return mockEvent;
    }
    if (value.startsWith('Android did not deliver VpnService start within')) {
      return vpnStartNotDelivered;
    }
    if (value.startsWith('VPN startup did not finish within')) {
      return vpnStartupNotFinished;
    }
    if (value == 'waiting for VPN permission') {
      return vpnPermissionWaiting;
    }
    if (value == 'vpn permission denied') {
      return vpnPermissionDenied;
    }
    if (value == 'vpn permission result missing pending config') {
      return vpnPermissionMissingConfig;
    }
    if (value.startsWith('vpn permission request failed:')) {
      final detail =
          value.substring('vpn permission request failed:'.length).trim();
      return isZh
          ? '打开系统 VPN 弹窗失败：$detail'
          : 'Failed to open the system VPN dialog: $detail';
    }
    if (value == 'VPN running') {
      return vpnRunningMessage;
    }
    if (value == 'stopping VPN') {
      return vpnStoppingMessage;
    }
    if (value == 'stopped') {
      return vpnStoppedMessage;
    }
    if (value.startsWith('start foreground failed:')) {
      final detail = value.substring('start foreground failed:'.length).trim();
      return isZh
          ? '启动前台服务失败：$detail'
          : 'Failed to start foreground service: $detail';
    }
    if (value.startsWith('request VPN start failed:')) {
      final detail = value.substring('request VPN start failed:'.length).trim();
      return isZh
          ? '请求启动 VPN 服务失败：$detail'
          : 'Failed to request VPN service start: $detail';
    }
    if (value.startsWith('request VPN stop failed:')) {
      final detail = value.substring('request VPN stop failed:'.length).trim();
      return isZh
          ? '请求停止 VPN 服务失败：$detail'
          : 'Failed to request VPN service stop: $detail';
    }
    if (value.startsWith('missing Mihomo config') ||
        value.startsWith('missing mihomo config')) {
      return isZh ? '缺少 Mihomo 配置' : 'Missing Mihomo config';
    }
    if (value.startsWith('reload requested:')) {
      final detail = value.substring('reload requested:'.length).trim();
      return isZh ? '已请求重载路由：$detail' : 'Routing reload requested: $detail';
    }
    if (value == 'reload skipped: inactive service') {
      return isZh
          ? 'VPN 服务未运行，已跳过重载'
          : 'Reload skipped because the VPN service is inactive';
    }
    if (value.startsWith('reload compile failed:')) {
      final detail = value.substring('reload compile failed:'.length).trim();
      return isZh ? '重载前编译配置失败：$detail' : 'Reload compile failed: $detail';
    }
    if (value.startsWith('reload apply failed:')) {
      final detail = value.substring('reload apply failed:'.length).trim();
      return isZh ? '应用重载失败：$detail' : 'Reload apply failed: $detail';
    }
    if (value.startsWith('reload applied:')) {
      final detail = value.substring('reload applied:'.length).trim();
      return isZh ? '路由重载已应用：$detail' : 'Routing reload applied: $detail';
    }
    return value;
  }

  String _formatMs(int value) {
    if (value >= 1000) {
      return '${(value / 1000).toStringAsFixed(1)}s';
    }
    return '${value}ms';
  }

  String _formatSeconds(int value) {
    if (value >= 86400) {
      return '${(value / 86400).toStringAsFixed(1)}d';
    }
    if (value >= 3600) {
      return '${(value / 3600).toStringAsFixed(1)}h';
    }
    if (value >= 60) {
      return '${(value / 60).toStringAsFixed(1)}m';
    }
    return '${value}s';
  }
}
