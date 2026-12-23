import 'package:flutter/widgets.dart';

import 'diagnostics/runtime_monitor_failure.dart';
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
    this.desktopPlatform,
    required super.child,
  });

  final AppLanguage language;
  final ValueChanged<AppLanguage> onLanguageChanged;

  final TargetPlatform? desktopPlatform;

  AppStrings get strings =>
      AppStrings(language, desktopPlatform: desktopPlatform);

  static AppStringsScope of(BuildContext context) {
    final scope = context.dependOnInheritedWidgetOfExactType<AppStringsScope>();
    assert(scope != null, 'AppStringsScope is missing');
    return scope!;
  }

  @override
  bool updateShouldNotify(AppStringsScope oldWidget) {
    return language != oldWidget.language ||
        desktopPlatform != oldWidget.desktopPlatform;
  }
}

extension AppStringsContext on BuildContext {
  AppStrings get t => AppStringsScope.of(this).strings;
  AppLanguage get appLanguage => AppStringsScope.of(this).language;
  ValueChanged<AppLanguage> get setAppLanguage =>
      AppStringsScope.of(this).onLanguageChanged;
}

class AppStrings {
  const AppStrings(this.language, {this.desktopPlatform});

  final TargetPlatform? desktopPlatform;
  bool get isDesktop =>
      desktopPlatform == TargetPlatform.linux ||
      desktopPlatform == TargetPlatform.windows;

  final AppLanguage language;

  bool get isZh => language == AppLanguage.zh;

  String get diagnosticKnown => isZh ? '当前结论' : 'What we know';
  String get diagnosticUnknown => isZh ? '仍未确认' : 'Still unknown';
  String get diagnosticNext => isZh ? '下一步' : 'Next step';
  String get diagnosticNoCurrentEvidence =>
      isZh ? '本次连接暂无访问记录。' : 'No access records for this connection yet.';
  String diagnosticCurrentEvidence(int observed, int receiving) => isZh
      ? '当前连接已记录 $observed 条访问，其中 $receiving 条有下行字节。'
      : 'The current connection has $observed observed connections; $receiving received bytes.';
  String get diagnosticTrafficUnknown => isZh
      ? '访问结果以实际业务收发为准。记录覆盖当前读取窗口。'
      : 'Verify access with real traffic. Records cover the current read window.';
  String get diagnosticNextTraffic => isZh
      ? '复现问题后刷新连接记录，再按目标筛选。'
      : 'Reproduce the issue, refresh records, and filter by destination.';
  String get diagnosticProtocolDetails =>
      isZh ? '协议与流量明细' : 'Protocol and traffic details';
  String get diagnosticConnectionDetails =>
      isZh ? '查看连接证据' : 'View connection evidence';
  String get diagnosticRuntimeDetails =>
      isZh ? '运行与系统明细' : 'Runtime and system details';
  String get routingLatestEvent => isZh ? '最近一次选路事件' : 'Latest routing event';
  String get routingEventUnavailable => isZh
      ? '当前配置和方案还没有对应的选路结果。'
      : 'No routing result matches the current configuration and plan yet.';
  String get routingEventBoundary => isZh
      ? '这是连接建立前的出口尝试结果，不代表网页或 App 访问成功，也不表示速度提升。'
      : 'This records an outbound attempt before the connection is established. It does not prove page or app success, or a speed gain.';
  String routingEventPaths(String recommended, String winner) => isZh
      ? '建议出口 $recommended → 建连选中 $winner'
      : 'Recommended $recommended → selected for connection $winner';
  String routingEventAttempts(int failed, bool hedged) => isZh
      ? '失败候选 $failed；${hedged ? "使用并行尝试" : "未使用并行尝试"}'
      : '$failed failed candidates; ${hedged ? "parallel attempts used" : "no parallel attempts"}';
  String get routingEventTrace => isZh ? '事件依据与时间' : 'Event basis and time';
  String get ruleDraftCleanupFailed => isZh
      ? '规则已提交，但本机草稿未能删除。恢复草稿前请核对已应用规则，避免重复应用。'
      : 'The rule was committed, but its local draft could not be deleted. Check applied rules before restoring it to avoid applying it again.';

  String get ruleDraftLoading =>
      isZh ? '正在读取此配置的草稿…' : 'Loading this profile’s draft…';
  String get ruleDraftLoadFailed => isZh
      ? '无法读取草稿。请重试；关闭不会覆盖已有草稿。'
      : 'Could not read the draft. Retry; closing will not overwrite it.';
  String get ruleDraftSaveFailed => isZh
      ? '草稿保存失败，当前输入尚不能在重启后恢复。请重试，或明确放弃草稿。'
      : 'Draft save failed. Current input cannot yet be restored after restart. Retry or discard the draft.';
  String get ruleDraftSaving => isZh ? '正在保存草稿…' : 'Saving draft…';
  String get ruleDraftRestored => isZh
      ? '已恢复此配置的草稿。尚未应用；修改会自动保存。'
      : 'Restored this profile’s draft. It is not applied; edits are saved automatically.';
  String get ruleDraftAutosave => isZh
      ? '草稿仅保存在本机，绑定此配置。应用前不会改变规则。'
      : 'Drafts stay on this device and belong to this profile. Rules change only after applying.';
  String get ruleDraftKeepAndClose => isZh ? '保留草稿并关闭' : 'Keep draft and close';
  String get ruleEditorTarget => isZh ? '匹配目标' : 'Match a target';
  String get ruleEditorRouting => isZh ? '访问方式' : 'Routing';
  String get ruleEditorAutomatic => isZh ? '自动选择' : 'Automatic';
  String get ruleEditorAutomaticHint => isZh
      ? '为匹配目标的后续连接，从所选路径中自动选择。'
      : 'Choose among the selected paths for future connections to this target.';
  String get ruleEditorFixedHint => isZh
      ? '后续连接只使用指定路径；失败时不会自动改走其他路径。'
      : 'Future connections use only this path, without switching to another on failure.';
  String get ruleEditorOptions =>
      isZh ? '选择偏好与记忆时间' : 'Preference and retention';
  String ruleEditorPathCount(int count) => isZh
      ? '已选 $count 条路径'
      : '${count == 1 ? '1 path' : '$count paths'} selected';
  String ruleEditorUnavailablePaths(int count) => isZh
      ? '$count 条路径已不可用，请重新选择'
      : '${count == 1 ? '1 path is' : '$count paths are'} unavailable; review the selection';
  String get ruleEditorOptionsHint => isZh
      ? '调整路径之间的选择偏好，以及选择结果的保留时间。'
      : 'Adjust how paths are compared and how long the choice is retained.';
  String get ruleDraftActions => isZh ? '草稿操作' : 'Draft actions';
  String get ruleDraftCloseUnsaved =>
      isZh ? '关闭，不保留未保存输入' : 'Close without unsaved input';
  String get ruleDraftDiscard => isZh ? '放弃草稿' : 'Discard draft';
  String get ruleDraftNeedsReview => isZh
      ? '此配置已变化。输入不会自动应用；请查看差异并重新确认。若已切换配置，请先回到原配置。'
      : 'This configuration changed. Input will not be applied automatically. Review changes first. If you switched profiles, return to the original profile first.';
  String get ruleDraftReview =>
      isZh ? '查看配置差异' : 'Review configuration changes';
  String get ruleDraftReviewBody => isZh
      ? '核对原来和现在的规则与出口，再继续编辑草稿。应用更改时仍需确认。'
      : 'Review the previous and current rules and exits, then continue editing. Applying the draft still requires confirmation.';
  String get ruleDraftAcceptReview =>
      isZh ? '确认差异并继续编辑' : 'Accept changes and continue editing';
  String get ruleDraftDeletedRule => isZh
      ? '原规则已删除。之后应用此草稿会重新创建规则。'
      : 'The original rule was deleted. Applying this draft will recreate it.';
  String get ruleDraftMissingPaths => isZh
      ? '草稿中有已移除的出口。请重新选择可用出口后应用。'
      : 'Some draft paths were removed. Choose available paths before applying.';
  String get ruleDrafts => isZh ? '本配置的规则草稿' : 'Rule drafts for this profile';
  String get ruleDraftRevisionUnavailable => isZh
      ? '当前内核未提供配置修订依据，暂不能恢复并应用草稿。'
      : 'The current Core has no configuration revision; restoring and applying drafts is unavailable.';
  String get ruleDraftsEmpty => isZh ? '没有待恢复的草稿' : 'No drafts to restore';
  String ruleDraftDifference(String label, String before, String after) => isZh
      ? '$label：\n原：${before.isEmpty ? "—" : before}\n现：${after.isEmpty ? "—" : after}\n'
      : '$label:\nBefore: ${before.isEmpty ? "—" : before}\nNow: ${after.isEmpty ? "—" : after}\n';

  String get languageName => isZh ? '中文' : 'English';
  String get languageSetting => isZh ? '语言' : 'Language';
  String get switchLanguage => isZh ? 'Switch to English' : '切换到中文';
  String get settings => isZh ? '设置' : 'Settings';
  String get routingWorkspaceTitle => isZh ? '智能选路' : 'Smart routing';
  String get rulesWorkspaceTitle => isZh ? '覆盖规则' : 'Rule overrides';
  String get appScopeTitle => isZh ? '应用分流' : 'App VPN scope';
  String get rankingPreference => isZh ? '排序偏好' : 'Ranking preference';
  String get reroutingPermissionsTitle =>
      isZh ? '换线授权' : 'Rerouting permissions';
  String get savedReroutingPermission => isZh
      ? '换线授权已保存。后续连接是否使用了它，可在「访问」中查看。'
      : 'Permission saved. Check Access to see whether a new connection used it.';
  String get reviewReroutingPermission =>
      isZh ? '查看换线授权' : 'Review rerouting permissions';
  String get reroutingPermissionUnavailable => isZh
      ? '这次操作没有可用的换线授权。请核对目标和命中的规则，再刷新线路。'
      : 'No permission is available for this action. Check the destination and matched rule, then refresh the routes.';
  String get reroutingPermissionConflict => isZh
      ? '暂时无法确定该用哪份授权。请刷新目标记录，核对匹配的规则和授权范围。'
      : 'Could not determine which permission applies. Refresh the destination record and check the rule and permission scope.';
  String get technicalDetails => isZh ? '技术细节' : 'Technical details';
  String get openStatusDetails => isZh ? '状态说明' : 'Status details';
  String get closeSettings => isZh ? '关闭设置' : 'Close settings';
  String get closeStrategy => isZh ? '关闭策略选择' : 'Close strategy chooser';
  String get helpCenter => isZh ? '使用帮助' : 'Help';
  String get helpCenterSummary => isZh
      ? '快速掌握连接控制、访问排查与配置管理'
      : 'Master connection controls, access checks, and profile setup';
  String get closeHelp => isZh ? '关闭帮助' : 'Close help';
  String get helpGettingStarted => isZh ? '开始使用' : 'Getting started';
  String get helpGettingStartedSummary =>
      isZh ? '导入、连接与验证' : 'Import, connect and verify';
  String get helpStepImport => isZh
      ? '在「配置」添加 Clash/Mihomo YAML、HTTPS 订阅或备份。预览后确认保存。'
      : 'In Setup, add a Clash/Mihomo YAML, HTTPS subscription, or backup. Review it before saving.';
  String get helpStepChooseStrategy => isZh
      ? '在「连接」核对配置。智能选线需要单独授权。'
      : 'Check your profile in Connect. Smart routing needs separate permission.';
  String get helpStepStart => isDesktop
      ? (isZh
          ? '点「连接」，在应用的代理设置中填入 NetPilot 显示的地址。'
          : 'Connect, then enter the address shown by NetPilot in your application’s proxy settings.')
      : isZh
          ? '点「连接」，按 Android 提示授予 VPN 权限。连接后在常用应用里试一次。'
          : 'Tap Connect and approve the Android VPN prompt if it appears. Then try using one of your apps.';
  String get helpStepVerify => isZh
      ? '回到线路图点开目标，核对实际出口。遇到连接问题，打开「访问 > 系统诊断」。'
      : 'Tap a destination on the map to see the actual exit. For connection problems, open Access > System diagnostics.';
  String get helpUnderstandStatus => isZh ? '读懂线路图' : 'Reading the route map';
  String get helpUnderstandStatusSummary =>
      isZh ? '线路标记与访问状态' : 'Colors, route choices and alerts';
  String get helpStatusAuthority => isDesktop
      ? (isZh
          ? '代理就绪后，请用已设置代理的应用验证访问。'
          : 'When the proxy is ready, test access in an app configured to use it.')
      : isZh
          ? '「VPN 已连接」表示本机 VPN 正在运行。网站是否可用，请在原应用确认。'
          : 'VPN connected means the local VPN is running. Verify access in the original app.';
  String get helpStatusRuntimeBoundary => isZh
      ? '点开目标，对比原配置与实际出口。紫色表示这次连接改走了其他线路。'
      : 'Tap a destination to compare the original and actual exits. Purple marks a change of route.';
  String get helpStatusZeroReroutes => isZh
      ? '只统计近期实际改选的连接。原出口胜出时计数也可能为 0。点开选线筛选看原因，再核对新连接命中的规则。'
      : 'Only recent changes count. The original exit can win and leave the count at zero. Tap Smart routes for details and check the rule for a new connection.';
  String get helpStatusEvidenceBoundary => isZh
      ? '「仅见发送」可能是单向上报。若显示「需关注」，点开目标查看原因，再回原应用验证。'
      : 'Sent only can be normal for one-way reports. For an alert, open the destination to see why, then retry in the app.';
  String get helpRoutingAndYaml =>
      isZh ? 'YAML 与 NetPilot 选路' : 'YAML and NetPilot routing';
  String get helpRoutingAndYamlSummary =>
      isZh ? '原配置与授权的关系' : 'Profile rules and permissions';
  String get helpRoutingYaml => isZh
      ? '节点、策略组、DNS 和规则来自配置。源文件保持不变。'
      : 'The profile supplies nodes, groups, DNS and rules. Your source file stays unchanged.';
  String get helpRoutingRules => isZh
      ? '「其余流量」对应 MATCH。前面的规则已匹配时，请查看实际命中的规则。'
      : 'Remaining traffic means MATCH. If an earlier rule matched, review that rule instead.';
  String get helpRoutingPlan => isZh
      ? '原配置默认决定出口。只有明确授权的规则、目标或策略组才可调整新连接。跨组与直连/代理互切需独立授权。拒绝、固定路径和本地访问边界始终有效。'
      : 'The profile sets the exit by default. Only explicitly authorized rules, destinations or groups can adapt new connections. Switching groups or crossing between direct and proxy needs separate permission. Reject rules, fixed exits and local access limits still apply.';
  String get helpRoutingPriority => isZh
      ? '授权同时命中时，精确目标优先，其次是规则，最后是策略组。每次只用一份授权。撤销规则授权后，组授权仍可能适用。'
      : 'Only one permission applies. An exact destination takes precedence over a rule, and a rule over a group. After you revoke a rule, its group permission may still apply.';
  String get helpRoutingComparisons => isZh
      ? '允许并发尝试后，最多两条线路可竞速 TLS 握手。符合条件的普通 TCP 连接命中 MATCH 后还可并行建连。备选代理可见目标，目标可能看到直连 IP。应用请求只发一次。QUIC 按顺序尝试。后台比较默认关闭，需另行授权。'
      : 'With your permission, two paths can race TLS handshakes. Eligible plain TCP connections matching MATCH can also try two paths in parallel. The backup proxy can see the destination, which may see your direct IP. Only one path carries the app request. QUIC retries are sequential. Background checks are off by default and need separate permission.';
  String get helpRoutingTiming => isZh
      ? '选路只影响新连接。应用复用长连接时，出口可能保持不变。编辑规则可能重新加载配置。'
      : 'Routing decisions apply to new connections. An app can reuse an open connection. Editing rules may reload the profile.';
  String get helpStrategiesAndRules => isZh ? '策略与规则' : 'Strategies and rules';
  String get helpStrategiesAndRulesSummary =>
      isZh ? '固定出口、候选范围与回退' : 'Fixed exits, candidate routes and fallback';
  String get helpStrategies => isZh
      ? '排序偏好不会增加授权。TCP 可在发送业务数据前尝试备用线路。普通 UDP 会话沿用一条路径。仅 QUIC 初始握手可在关闭原套接字后依次重试，遇到 0-RTT 即停止重试。'
      : 'Preferences do not expand permission. TCP can try a backup before sending app data. Ordinary UDP keeps one association. Only a QUIC Initial may retry after the old socket closes. Seeing 0-RTT disables the retry.';
  String get helpFixedRule => isZh
      ? '手动切换节点只改变组的默认成员，智能选路仍可改选。需要指定出口时，使用固定规则。'
      : 'Picking a node changes the group default. Smart routing can still pick another approved path. Use a fixed rule to require one exit.';
  String get helpCandidateRule => isZh
      ? '候选表示允许尝试。是否实际比较，以连接记录为准。'
      : 'A candidate is eligible for a trial. Check the connection record to see which paths were actually tried.';
  String get helpExpertParameters => isZh
      ? '在「配置」管理智能选路和覆盖规则。只想调整优先顺序时，修改排序偏好即可。'
      : 'Use Setup for smart routing and rule overrides. Adjust ranking preferences to change the order.';
  String get helpDiagnosticsAndRecovery =>
      isZh ? '访问遇到问题' : 'Trouble connecting';
  String get helpDiagnosticsAndRecoverySummary =>
      isZh ? '检查目标、DNS 与 VPN' : 'Check destinations, DNS or the VPN';
  String get helpDiagnosticsReproduce => isZh
      ? '在原应用重试，打开「访问」找到该域名。'
      : 'Retry in the app, then find its domain under Access.';
  String get helpDiagnosticsRefresh => isZh
      ? '选中目标，核对实际出口和命中规则。点「检查访问」并确认后发起检查。'
      : 'Select the destination to see its exit and rule. Open Check access and confirm the check.';
  String get helpDiagnosticsProbe => isZh
      ? '域名无法解析时，打开「DNS 解析」查看结果。连接异常时，查看「设置 → 系统诊断」。'
      : 'Use DNS lookups for name resolution issues. For connection problems, open Settings → System diagnostics.';
  String get helpDiagnosticsExport => isZh
      ? '需要分享诊断时，优先导出摘要。完整记录可能包含域名和 IP 地址。'
      : 'Share a summary first. Full diagnostics may contain domains and IP addresses.';
  String get helpGlossary => isZh ? '术语表' : 'Glossary';
  String get helpGlossarySummary =>
      isZh ? '配置、内核与网络术语' : 'Profiles, network terms and the core';
  String get helpGlossaryProfile =>
      isZh ? '保存在 NetPilot 中的连接设置。' : 'Connection settings saved in NetPilot.';
  String get helpGlossaryYaml => isZh
      ? '记录节点、策略组、DNS 和规则的文件格式。'
      : 'A file format for nodes, groups, DNS and rules.';
  String get helpGlossaryMihomo => isZh
      ? '执行代理、DNS 解析和规则匹配的内核。'
      : 'The engine that handles proxies, DNS and rule matching.';
  String get helpGlossaryTun => isZh
      ? '将设备流量引入本地代理的虚拟网络接口。'
      : 'A virtual network interface that directs traffic to the local proxy.';
  String get helpGlossaryRoutePlan => isZh
      ? '为新连接安排的主线路与备用线路。'
      : 'Primary and backup routes for new connections.';
  String get helpNewConnection => isZh ? '新连接' : 'New connection';
  String get helpGlossaryNewConnection => isZh
      ? '应用重新建立的连接。已有连接通常继续使用原线路。'
      : 'A connection opened by an app. Existing connections usually keep their route.';
  String get quickSettings => isZh ? '快捷设置' : 'Quick Settings';
  String get quickSettingsSummary => isZh ? '在控制中心开关 VPN' : 'Add the VPN tile';
  String get quickSettingsHintTitle =>
      isZh ? '从控制中心开关 VPN' : 'Control your VPN from Quick Settings';
  String get quickSettingsHintBody => isZh
      ? '添加 NetPilot 磁贴，下拉控制中心就能连接或断开 VPN。'
      : 'Add the NetPilot tile to Android Quick Settings to connect or disconnect anytime without opening the app.';
  String get quickSettingsViewGuide => isZh ? '查看添加方法' : 'View setup';
  String get quickSettingsAcknowledge => isZh ? '知道了' : 'Got it';
  String get quickSettingsSettingsBenefit =>
      isZh ? '下拉并展开系统控制中心。' : 'Swipe down to expand Quick Settings.';
  String get quickSettingsSettingsSteps => isZh
      ? '点“编辑”或铅笔图标，将 NetPilot 拖到常用区域。'
      : 'Tap Edit or the pencil icon. Drag NetPilot to your active tiles.';
  String get quickSettingsSettingsBoundary => isZh
      ? '保存后，点 NetPilot 磁贴即可连接或断开 VPN。'
      : 'Save, then tap the NetPilot tile to connect or disconnect.';
  String get privacyAndData => isZh ? '数据与隐私' : 'Data and privacy';
  String get privacySummary =>
      isZh ? '了解本地存储、远程访问与导出边界' : 'Storage, requests and exports';
  String get privacyLocalStorage => isZh
      ? '配置、规则和运行记录默认写入 App 私有存储。'
      : 'Profiles, rules, and runtime records are written to app-private storage by default.';
  String get privacyRemoteFlows => isZh
      ? '连接后可能用 Cloudflare 的测速地址做启动自检，可在设置中关闭。自检独立于后台比较。应用流量、DNS、订阅、远程规则和测速也可能访问外部服务。'
      : 'Startup checks may contact a Cloudflare test URL. You can turn them off in Settings, separately from background comparison. App traffic, DNS, subscriptions, remote rules and path tests may also contact external services.';
  String get privacyRedactionBoundary => isZh
      ? '原始 YAML 展开后可能显示节点密钥或订阅凭据；访问记录、系统诊断和完整诊断导出可能显示逐条域名、目标地址与路由证据。摘要导出不含这些逐条连接字段；脱敏不等于匿名化。'
      : 'Expanded raw YAML may reveal node secrets or subscription credentials. Access records, System diagnostics, and full exports may show per-record domains, target addresses, and routing evidence. Summary exports omit those connection-level fields. Redaction is not anonymization.';
  String get diagnosticsData => isZh ? '诊断数据' : 'Diagnostic data';
  String get diagnosticsDataSummary =>
      isZh ? '导出或清理本机诊断记录' : 'Export or clear local diagnostic records';
  String get diagnosticsDataSettingsBody => isZh
      ? '在「系统诊断」查看记录、选择导出范围，或清理当前配置的诊断记录。'
      : 'In System diagnostics, review records, export a summary or full connection evidence, or clear diagnostics for the current profile.';
  String get openConnectionDiagnostics =>
      isZh ? '打开系统诊断' : 'Open System diagnostics';
  String get aboutNetPilot => isZh ? '关于 NetPilot' : 'About NetPilot';
  String get openSourceLicenses => isZh ? '开源许可证' : 'Open-source licenses';
  String get openSourceLicensesBody => isZh
      ? 'NetPilot GPL-3.0-only · 第三方许可证'
      : 'NetPilot GPL-3.0-only · Third-party licenses';
  String get licenseNoWarranty => isZh
      ? '本软件不提供任何担保；详情见 GPL-3.0-only。'
      : 'This software comes with no warranty; see GPL-3.0-only for details.';
  String get previewLabel => isZh ? '预览版' : 'Preview';
  String get previewStageNotice => isZh
      ? '预览版测试覆盖仍不全面。升级前请备份配置，勿用于关键生产网络。'
      : 'Preview testing is incomplete. Back up profiles before upgrading and avoid critical production networks.';
  String get productAdvantage => isZh
      ? 'NetPilot 的目标是让所有网络请求走最合适的路径，帮助你获得最好的网络体验。'
      : 'NetPilot uses connection history to choose routes within your permissions.';
  String get productBoundary => isZh
      ? 'NetPilot 不提供节点、订阅市场或代理服务。'
      : 'NetPilot does not sell subscriptions or provide nodes or proxy services.';
  String get versionInformation => isZh ? '版本信息' : 'Version';
  String get versionInformationUnavailable =>
      isZh ? '版本信息暂不可用' : 'Version information unavailable';
  String versionInformationValue(String name, int? code) =>
      code == null ? name : '$name ($code)';
  String get control => isZh ? '控制' : 'Control';
  String get home => isZh ? '首页' : 'Home';
  String get advanced => isZh ? '高级' : 'Advanced';
  String get advancedWorkspace => isZh ? '高级工作区' : 'Advanced workspace';
  String get profiles => isZh ? '配置' : 'Profiles';
  String get policyAndPaths => isZh ? '策略与路径' : 'Policy & paths';
  String get policy => isZh ? '策略' : 'Policy';
  String get connectionRunning => isDesktop
      ? (isZh ? '本地代理已连接' : 'Local proxy connected')
      : isZh
          ? 'VPN 已连接'
          : 'VPN connected';
  String get connectionNeedsAttention => isZh ? '连接需检查' : 'Check connection';
  String get connectionStatusUnconfirmed => isDesktop
      ? (isZh ? '暂时无法读取代理状态' : 'Could not read proxy status')
      : isZh
          ? '暂时无法读取 VPN 状态'
          : 'Could not read VPN status';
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
  String get simpleHealthStopping =>
      isZh ? '正在断开连接，请稍候' : 'Disconnecting, please wait';
  String get connectionStopAwaitingConfirmation =>
      isZh ? '断开结果待确认' : 'Disconnection pending confirmation';
  String get connectionStopAwaitingConfirmationBody => isDesktop
      ? (isZh
          ? '请重新检查桌面代理的断开状态。'
          : 'Check the desktop proxy to confirm disconnection.')
      : isZh
          ? '点“重新检查状态”。如果仍待确认，请打开系统设置中的 VPN。如果 NetPilot 仍显示已连接，点它并选择“断开连接”。'
          : 'Tap Recheck status. If the result is still pending, open VPN in Android Settings. If NetPilot is connected there, tap it and choose Disconnect.';
  String get simpleHealthRunning => isDesktop
      ? (isZh
          ? '本地代理已就绪，可在应用中验证访问'
          : 'Local proxy ready. Check access in your application.')
      : isZh
          ? 'VPN 运行资源已就绪；请以实际访问结果为准'
          : 'VPN runtime resources are ready; confirm with real traffic';
  String get simpleHealthRunningUnhealthy => isDesktop
      ? (isZh
          ? '本地代理的运行状态待确认'
          : 'The local proxy is awaiting runtime confirmation.')
      : isZh
          ? 'VPN 状态待确认，请查看系统诊断'
          : 'VPN status unconfirmed. Check system diagnostics.';
  String get simpleHealthError => isZh
      ? '连接出现问题；可重试或查看系统诊断'
      : 'Connection problem; retry or open System diagnostics';
  String get whyThisStatus => isZh ? '为什么是这个状态？' : 'Why this status?';
  String get currentStatusExplanation =>
      isZh ? '当前状态说明' : 'Current status explained';
  String get currentStatusExplanationSummary => isZh
      ? '结论、判断依据、选路范围和下一步都来自本机刚确认的状态。'
      : 'The conclusion, evidence, routing scope, and next step come from the current authoritative snapshot.';
  String get closeStatusExplanation =>
      isZh ? '关闭状态说明' : 'Close status explanation';
  String get statusConclusion => isZh ? '当前结论' : 'Conclusion';
  String get statusEvidence => isZh ? '判断依据' : 'Evidence';
  String get statusDetails => isZh ? '依据与选路' : 'Evidence & routing';
  String get statusRoutingScope => isZh ? '当前选路范围' : 'Routing scope';
  String get statusEffectTiming => isZh ? '何时生效' : 'When it applies';
  String get statusNextStep => isZh ? '下一步' : 'Next step';
  String get viewStatusGuide => isZh ? '查看状态指南' : 'View status guide';
  String get viewRuntimeEvidence => isZh ? '查看运行证据' : 'View runtime evidence';
  String get statusProfileAuthoritySyncing =>
      isZh ? '正在读取当前配置' : 'Reading the current profile';
  String get statusEvidenceProfileSync => isDesktop
      ? (isZh
          ? '正在核对已保存的配置和桌面代理状态。'
          : 'Checking the saved profile and desktop proxy status.')
      : isZh
          ? '正在核对本机保存的配置与 Android 当前运行状态；同步完成前不会把“没有配置”当作最终结论。'
          : 'Checking the saved profile against Android\'s current runtime state. NetPilot does not treat “no profile” as final until synchronization finishes.';
  String get statusEvidenceProfileRequired => isDesktop
      ? (isZh ? '导入配置后即可启动本地代理。' : 'Import a profile to start the local proxy.')
      : isZh
          ? '本机当前没有已保存的配置，因此还不能生成或启动 VPN。'
          : 'There is no saved profile on this device, so the VPN cannot be prepared or started yet.';
  String get statusEvidenceReady => isDesktop
      ? (isZh
          ? '配置已就绪，桌面代理已停止。'
          : 'The profile is ready and the desktop proxy is stopped.')
      : isZh
          ? '配置和运行设置已读取完成；Android 当前确认 VPN 已停止。'
          : 'The profile and runtime settings are loaded, and Android currently confirms that the VPN is stopped.';
  String get statusEvidencePreparing => isZh
      ? '已收到连接请求，正在完成连接前的检查；尚未确认连接建立。'
      : 'The connection request was received and checks are in progress. A connection has not yet been confirmed.';
  String get statusEvidencePending => isDesktop
      ? (isZh
          ? '桌面服务正在处理连接请求。'
          : 'The desktop service is processing the connection request.')
      : isZh
          ? 'Android 正在处理 VPN 授权、启动或停止；这只表示操作仍在进行，不代表网络已经可用。'
          : 'Android is processing VPN authorization, startup, or shutdown. This only means the operation is in progress; it does not prove network access.';
  String get statusEvidenceRunning => isDesktop
      ? (isZh
          ? '桌面服务已确认本地代理和 Mihomo 正在运行。'
          : 'The desktop service confirms that the local listener and Mihomo are running.')
      : isZh
          ? 'Android 已确认系统 VPN 接口和本机代理内核均已就绪；这证明 NetPilot 正在接管流量，但不保证每个目标都可访问。'
          : 'Android confirms that both the system VPN interface and local proxy engine are ready. NetPilot is handling traffic, but individual targets may still be unreachable.';
  String get statusEvidenceRunningIncomplete => isDesktop
      ? (isZh
          ? '桌面代理的运行资源尚未全部就绪。'
          : 'The desktop proxy is waiting for its runtime resources.')
      : isZh
          ? 'Android 报告 VPN 正在运行，但系统 VPN 接口或本机代理内核尚未全部确认就绪。'
          : 'Android reports the VPN as running, but the system VPN interface or local proxy engine is not yet fully confirmed ready.';
  String get statusEvidenceError => isDesktop
      ? (isZh
          ? '桌面服务报告连接失败，可打开系统诊断查看。'
          : 'The desktop service reported a connection failure. Open System diagnostics for details.')
      : isZh
          ? 'Android 报告 VPN 启动、运行或停止过程失败；进入诊断可查看原因、系统限制和恢复入口。'
          : 'Android reports a failure while starting, running, or stopping the VPN. Diagnostics shows the cause, system restrictions, and recovery actions.';
  String statusEvidenceWithTime(String evidence, String time) => isZh
      ? '$evidence\n状态更新时间：$time'
      : '$evidence\nAuthoritative status time: $time';
  String get statusRoutingUnknown => isZh
      ? '运行设置尚未确认，暂时不能判断 NetPilot 与 YAML 的当前介入范围。'
      : 'No confirmed runtime-settings snapshot is available, so the current NetPilot/YAML intervention scope is unknown.';
  String get statusEffectUnknown => isZh
      ? '等待运行设置同步后，才能确认本次状态对应的生效边界。'
      : 'Wait for runtime settings to synchronize before confirming when changes apply.';
  String get statusNextWaitForProfile => isZh
      ? '等待当前配置同步完成；如果失败，使用页面上的重试入口。'
      : 'Wait for the current Profile to synchronize. Use the page retry action if it fails.';
  String get statusNextImportProfile => isZh
      ? '导入 YAML 文件、HTTPS 订阅或配置备份，预览核对后即可保存。'
      : 'Import a YAML file, HTTPS subscription, or backup, then review and save.';
  String get statusNextStart => isDesktop
      ? (isZh ? '点按「连接」启动本地代理。' : 'Select Connect to start the local proxy.')
      : isZh
          ? '点按「连接」即可开始使用；如系统请求 VPN 授权，请确认。'
          : 'Tap Connect to start, and approve VPN access if prompted.';
  String get statusNextPending => isDesktop
      ? (isZh
          ? '等待桌面代理完成当前操作。'
          : 'Wait for the desktop proxy to finish the current operation.')
      : isZh
          ? '请稍候当前操作完成；如果系统请求 VPN 授权，请处理弹窗。'
          : 'Wait for the current step to finish. If Android requests VPN permission, respond to the dialog.';
  String get statusNextVerifyTraffic => isZh
      ? '现在可以开始访问网站或应用，是否畅通以实际访问为准。'
      : 'Open a site or app now—actual reachability is confirmed by real traffic.';
  String get statusNextOpenDiagnostics => isZh
      ? '进入诊断查看缺失资源、系统限制和最近连接证据，然后重新检查。'
      : 'Open Diagnostics to inspect missing resources, system restrictions, and recent connection evidence, then recheck.';
  String get statusNextRecover => isZh
      ? '先进入诊断确认失败原因；按页面建议重试、恢复会话或调整系统设置。'
      : 'Open Diagnostics to confirm the cause, then retry, recover the session, or adjust system settings as directed.';
  String get currentStrategy => isZh ? '当前策略' : 'Current strategy';
  String get chooseStrategy => isZh ? '选择策略' : 'Choose a strategy';
  String get chooseStrategyHint => isZh
      ? '预设调整获准范围内的选择偏好，不授予改路权限。换线授权、安全边界和高级参数都在“配置 → 智能选路”管理。'
      : 'Presets adjust preferences within permitted scope and do not grant rerouting permission. Manage rerouting permissions, boundaries and advanced parameters in Setup → Smart routing.';
  String get builtInStrategy => isZh ? '内置策略' : 'Built-in policy';
  String get customStrategy => isZh ? '自定义策略' : 'Custom policy';
  String get customStrategyDescription =>
      isZh ? '高级策略参数已经单独调整' : 'Advanced policy parameters have been customized';
  String get searchPaths => isZh ? '搜索路径' : 'Search paths';
  String get strategyLoading => isZh ? '正在加载策略' : 'Loading strategies';
  String get strategyLoadingBody =>
      isZh ? '正在读取本机保存的当前策略' : 'Reading the current saved policy';
  String get strategyUnavailable => isZh ? '策略暂时不可用' : 'Strategies unavailable';
  String get strategyCatalogRetryHint => isZh
      ? '暂时无法读取可选策略，请重试。当前策略保持不变。'
      : 'Available policies could not be read. Retry to load them; your current policy is unchanged.';
  String get strategySelectionProfileChanged => isZh
      ? '配置已变化，请关闭此窗口后重新选择策略。'
      : 'The profile changed. Close this window and choose a policy again.';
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
      ? '当前策略版本正在更新，请重新同步'
      : 'The current policy is being migrated. Sync it again.';
  String get strategyNeedsPath =>
      isZh ? '需在策略设置中选择路径' : 'Choose a path in strategy settings';
  String moreStrategies(int count) =>
      isZh ? '更多策略（$count）' : 'More strategies ($count)';
  String get collapseMoreStrategies =>
      isZh ? '收起更多策略' : 'Show fewer strategies';
  String get useThisStrategy => isZh ? '使用此策略' : 'Use this strategy';
  String get strategyChangeConfirm => isDesktop
      ? (isZh
          ? '仅对已授权的新连接生效。不会改变授权或中断现有连接。'
          : 'Applies to new connections within existing permissions. Current connections stay active.')
      : isZh
          ? '将保存新的策略参数，仅在已获准范围内影响后续新连接；不会新增改路授权，也不会中断 VPN。'
          : 'Save these strategy parameters for future connections within the existing permitted scope. This does not grant rerouting permission or interrupt the VPN.';
  String get adaptiveRouting => isZh ? '自动选路' : 'Adaptive routing';
  String get automaticRerouting => isZh ? '自动换线' : 'Automatic rerouting';
  String get keepYamlForNow => isZh ? '暂按原配置' : 'Use original rules for now';
  String get reopenAutomaticRerouting => isZh
      ? '之后可在首页「$automaticRerouting」中设置。'
      : 'You can set it up later under $automaticRerouting on Home.';
  String get adaptiveRoutingDisabled =>
      isZh ? '已关闭，仅执行导入 YAML' : 'Off; imported YAML only';
  String get adaptiveRoutingDisabledBody => isZh
      ? 'NetPilot 规则和自动选路方案不参与实际选路；原始 YAML 文件不会被修改。'
      : 'NetPilot rules and adaptive routing plans do not affect routing. The imported YAML file is never modified.';
  String get adaptiveRoutingUnavailable =>
      isZh ? '选路信息尚未读取完成' : 'Routing information is not ready';
  String get adaptiveRoutingUnavailableBody => isZh
      ? '当前无法确认实际使用的策略；重新同步前不会显示成功。'
      : 'The active policy cannot be confirmed. NetPilot will not show success until synchronization completes.';
  String get adaptiveRoutingInactive =>
      isZh ? '连接后生成选路方案' : 'Connect to build a routing plan';
  String get adaptiveRoutingInactiveBody => isZh
      ? '先按原配置运行。明确授权的范围可根据目标证据调整后续新连接；开启选路不等于授予权限，拒绝、固定路径和本地访问边界不会被覆盖。'
      : 'Start with the original profile. Explicitly authorized scopes may adapt future connections using destination evidence; enabling routing does not grant permission. Rejection, fixed paths and local access boundaries remain enforced.';
  String get adaptiveRoutingLearning =>
      isZh ? '正在使用初始选路方案' : 'Using the initial routing plan';
  String get adaptiveRoutingLearningBody => isZh
      ? '当前证据不足以比较全部路径。未授权流量继续按原配置运行；明确授权的范围内才会在有限预算中学习后续新连接。'
      : 'There is not enough evidence to compare every path yet. Unauthorized traffic follows the original profile; only explicitly authorized scopes learn from future connections within a finite budget.';
  String get adaptiveRoutingOptimized =>
      isZh ? '当前选路方案已生成' : 'Current routing plan is ready';
  String get adaptiveRoutingOptimizedBody => isZh
      ? '已为后续新连接选出首选和备用路径；目标是否可访问仍以实际连接结果为准。'
      : 'Primary and backup paths are selected for subsequent connections. Actual reachability still depends on real connection results.';
  String get adaptiveRoutingUsingAvailablePath =>
      isZh ? '最近一次连接使用了备用路径' : 'The latest connection used a backup path';
  String get adaptiveRoutingUsingAvailablePathBody => isZh
      ? '本次建连选择了备用路径；目标或应用是否可访问，仍需通过实际访问确认。'
      : 'A backup path was selected for this connection attempt. Actual target or application access still needs to be confirmed.';
  String get adaptiveRoutingNoEligiblePath =>
      isZh ? '本次没有符合条件的候选路径' : 'No candidate path is eligible for this update';
  String get adaptiveRoutingNoEligiblePathBody => isZh
      ? '不会安装空方案；若上一方案仍有效则暂时保留，否则不自动改路。请检查候选路径和规则允许范围。'
      : 'No empty plan is installed. An unexpired previous plan is retained; otherwise routing is not changed automatically. Review candidate paths.';
  String get adaptiveRoutingRetainedPlan =>
      isZh ? '本次选路方案更新失败' : 'The routing-plan update failed';
  String get adaptiveRoutingRetainedPlanBody => isZh
      ? '继续使用未过期的上一方案，已有连接不变；请在诊断中查看失败原因。'
      : 'The unexpired previous plan remains in use and existing connections are unchanged. Check Diagnostics for the failure.';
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
  String get fallbackOnlyScope => isZh ? '仅其余流量' : 'Remaining traffic only';
  String get selectedRulesScope =>
      isZh ? '已选规则和其余流量' : 'Selected rules and remaining traffic';
  String get routingExecution => isZh ? '是否实际改路' : 'Routing action';
  String get automaticEnforcement => isZh ? '按方案选择路径' : 'Apply the plan';
  String get observeOnlyEnforcement =>
      isZh ? '只记录，不改路' : 'Observe without rerouting';
  String allowedPathCount(int count) =>
      isZh ? '$count 条允许路径' : '$count allowed paths';
  String get preconnectFallbackEnabled =>
      isZh ? '发送业务数据前可换备用路径' : 'Backup may be used before application data';
  String get fixedSinglePath => isZh ? '固定单一路径' : 'Fixed single path';
  String get currentRoutePlan => isZh ? '当前选路方案' : 'Current routing plan';
  String get routingDetails => isZh ? '选路详情' : 'Routing details';
  String get routingDetailsBody => isZh
      ? '查看统一策略模型和当前选路方案。'
      : 'View the unified policy model and current RoutePlan.';
  String get primaryPath => isZh ? '主路径' : 'Primary path';
  String get secondaryPath => isZh ? '备用路径' : 'Backup path';
  String get noSecondaryPath => isZh ? '未启用' : 'Not enabled';
  String get routeConfidence => isZh ? '路径证据充分度' : 'Path evidence confidence';
  String get routePlanGeneration => isZh ? '方案版本' : 'Plan version';
  String get networkContext => isZh ? '适用网络标识' : 'Network context ID';
  String get validUntil => isZh ? '有效至' : 'Valid until';
  String get routeConstraint => isZh ? '允许调整的范围' : 'Allowed routing scope';
  String get routeReason => isZh ? '首选原因' : 'Reason for preference';
  String routeReasonSummary(String reason) =>
      isZh ? '选择原因：$reason' : 'Selection reason: $reason';
  String get directRoute => isZh ? '直连' : 'Direct';
  String newConnectionRouteSummary(String primary, String? secondary) => isZh
      ? '新连接首选：$primary${secondary == null ? '' : ' · 备用：$secondary'}'
      : 'New connections prefer $primary${secondary == null ? '' : ' · Backup: $secondary'}';
  String retainedRouteSummary(String primary, String? secondary) => isZh
      ? '上一方案首选：$primary${secondary == null ? '' : ' · 备用：$secondary'}'
      : 'Previous plan prefers $primary${secondary == null ? '' : ' · Backup: $secondary'}';
  String recentFallbackRouteSummary(String winner) => isZh
      ? '最近一次新连接：已改用 $winner'
      : 'Latest new connection: switched to $winner';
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
        _ => isZh ? '未知策略' : 'Unknown policy',
      };
  String policyDescription(String id) => switch (id) {
        'smart-balanced-v1' =>
          isZh ? '自动兼顾速度与可用性' : 'Balances speed and availability',
        'low-latency-v1' =>
          isZh ? '优先选择响应更快的路径' : 'Prefers faster response paths',
        'stable-v1' => isZh
            ? '减少频繁切换，为新连接尝试获准备用路径'
            : 'Avoids frequent switching and tries allowed backup paths for new connections',
        'large-transfer-v1' =>
          isZh ? '优先选择高吞吐路径' : 'Prefers higher-throughput paths',
        'direct-first-v1' =>
          isZh ? '可直连时优先直连' : 'Prefers direct when available',
        'proxy-first-v1' =>
          isZh ? '优先使用所选代理路径' : 'Prefers the selected proxy path',
        _ => '',
      };
  String get rules => isZh ? '规则' : 'Rules';
  String get diagnostics => isZh ? '系统诊断' : 'System diagnostics';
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
      ? '删除 $sourceName 后，这份 YAML、NetPilot 规则和路径学习记录都会被移除。本机草稿会保留，可在“本机草稿”中查看或丢弃。'
      : 'Deleting $sourceName removes this YAML, NetPilot rules, and path-learning records. Local drafts are kept; read or discard them in Local drafts.';
  String get profileSwitchBlocked => isDesktop
      ? (isZh ? '先断开当前连接，再切换配置。' : 'Disconnect before switching profiles.')
      : isZh
          ? 'VPN 运行或启动处理中，停止后再切换配置。'
          : 'Stop the VPN before switching profiles.';
  String get profileDraftBlocksSavedProfileActions => isZh
      ? '当前编辑器有未保存内容，请先保存或丢弃修改。'
      : 'Save or discard the unsaved editor content before managing saved profiles.';
  String get unsavedProfileStartWarning => isDesktop
      ? (isZh
          ? '连接将使用已保存的配置，不包含未保存的修改。'
          : 'Connecting uses the saved profile. Unsaved edits stay in the editor.')
      : isZh
          ? '编辑器中的未保存内容不会用于 VPN；现在启动仍使用当前已保存配置。'
          : 'Unsaved editor content is not used by the VPN. Starting now still uses the current saved profile.';
  String get initialConfigurationAndStatus => isDesktop
      ? (isZh ? '正在读取配置和代理状态' : 'Checking profiles and proxy status')
      : (isZh ? '正在读取配置和 VPN 状态' : 'Checking profiles and VPN status');
  String get initialTunnelStatus => isDesktop
      ? (isZh ? '正在确认代理状态' : 'Checking proxy status')
      : (isZh ? '正在确认 VPN 状态' : 'Checking VPN status');
  String get profileCatalogLoading =>
      isZh ? '正在读取已保存配置' : 'Loading saved profiles';
  String get profileCatalogFailed =>
      isZh ? '暂时无法读取已保存配置' : 'Saved profiles are temporarily unavailable';
  String get profileCatalogFailedBody => isZh
      ? '本机服务尚未完成恢复，当前配置状态仍未知；NetPilot 不会把它当作未导入。请重试。'
      : 'The local service has not finished recovering, so the current profile is still unknown. NetPilot will not treat it as missing; please retry.';
  String get activeProfileHydrating =>
      isZh ? '正在恢复当前配置' : 'Restoring the active profile';
  String get activeProfileHydrationBody =>
      isZh ? '正在核对配置和连接设置。' : 'Checking profile and connection settings.';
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

  String get chooseProfileFile => isDesktop
      ? (isZh ? '打开文件或粘贴 YAML' : 'Open file or paste YAML')
      : isZh
          ? '选择 YAML 文件'
          : 'Choose YAML file';
  String get loadSampleProfile => isZh ? '载入示例' : 'Load sample';
  String get rawProfileYaml => isZh ? '原始 YAML（敏感）' : 'Raw YAML (sensitive)';
  String get rawProfileYamlBody => isZh
      ? '默认收起。打开后可查看或编辑节点名称、服务器地址和规则正文；截图或分享前请先检查。'
      : 'Collapsed by default. Expand to view or edit node names, server addresses, and rule text. Review it before screenshots or sharing.';
  String get previewAndImportProfile => isZh ? '预览并导入' : 'Preview and import';
  String get saveProfileChanges => isZh ? '保存修改' : 'Save changes';
  String get profileSaveImpactTitle => isZh ? '保存前影响确认' : 'Review save impact';
  String get profileSaveImpactSummary => isZh
      ? '以下内容来自当前草稿的实际配置检查和策略影响预览；确认前不会保存。'
      : 'The following results come from an actual configuration check and policy-impact preview of this draft. Nothing is saved until you confirm.';
  String get profileSaveArtifactImpact => isZh ? '配置检查' : 'Configuration check';
  String get profileSaveArtifactImpactBody => isDesktop
      ? (isZh
          ? '当前草稿已通过桌面端检查，将保存已核对的版本。'
          : 'This draft passed the desktop checks. Saving keeps the version you reviewed.')
      : isZh
          ? '草稿已按当前 Android 运行条件生成并检查通过；保存时会提交刚刚检查的同一版本。'
          : 'The draft was generated and validated for the current Android runtime. Saving commits the exact version that was checked.';
  String get profileSavePolicyImpact => isZh ? '策略结果' : 'Policy outcome';
  String get profileSavePolicyEvidenceUnavailable => isZh
      ? '当前配置仍使用兼容模式，暂时无法比较这次修改对统一策略的影响；保存后请重新检查策略。'
      : 'This profile still uses compatibility mode, so the effect on the unified policy cannot be compared yet. Review the policy after saving.';
  String get profileSavePolicyUnchanged => isZh
      ? '当前策略与草稿仍兼容，策略内容无需变化。'
      : 'The current policy remains compatible with the draft and its policy bytes do not change.';
  String get profileSavePolicyReResolved => isZh
      ? '已按新配置重新计算当前策略；确认后会同时保存配置和对应的策略结果。'
      : 'The current policy was recalculated against the new profile. Confirming saves the profile and its corresponding policy result together.';
  String get profileSaveCustomNeedsAttention => isZh
      ? '自定义策略引用的部分路径已变化；确认后可以保存，但策略会标记为“需要检查”，连接前应重新选择候选路径。'
      : 'Some paths referenced by the custom policy changed. You may save after acknowledgment, but the policy is marked Needs review until candidate paths are corrected.';
  String get profileSavePolicyIncompatible => isZh
      ? '当前策略无法对这份草稿形成可保存结果。请先恢复 YAML 中需要的路径，或放弃修改后重新选择策略。'
      : 'The current policy cannot produce a savable result for this draft. Restore required YAML paths or discard the edit and choose another policy.';
  String get profileSavePolicyStale => isZh
      ? '预览完成后策略又发生了变化，不能继续保存。关闭后重新预览以核对最新状态。'
      : 'The policy changed after this preview, so saving cannot continue. Close and preview again to check the latest state.';
  String get profileSaveRuntimeImpact => isDesktop
      ? (isZh ? '当前代理' : 'Current proxy')
      : isZh
          ? '当前 VPN'
          : 'Current VPN';
  String get profileSaveRuntimeStopped => isDesktop
      ? (isZh ? '下次连接时使用新配置。' : 'The next connection will use this version.')
      : isZh
          ? 'VPN 当前已停止，不需要更新运行中的配置；下次启动将使用新版本。'
          : 'The VPN is stopped, so no running configuration needs to be updated. The next start uses the new version.';
  String get profileSaveRuntimeBlocked => isDesktop
      ? (isZh
          ? '请先断开代理，等状态稳定后再保存。'
          : 'Disconnect and wait for the proxy to stop before saving.')
      : isZh
          ? 'VPN 正在运行、停止或恢复，当前不能安全保存。请先断开，并等待状态稳定后重试。'
          : 'The VPN is running, stopping, or recovering, so this draft cannot be saved safely. Disconnect it, wait for a stable state, then try again.';
  String get profileSaveSourceFileImpact => isZh ? '原始文件' : 'Source file';
  String get profileSaveSourceFileImpactBody => isZh
      ? '只更新 NetPilot App 私有存储中的配置；不会回写你最初选择的 YAML 文件。'
      : 'Only the Profile in NetPilot app-private storage is updated. The originally selected YAML file is never rewritten.';
  String get profileSavePolicyIssues =>
      isZh ? '需要处理的策略项' : 'Policy items to review';
  String profileSavePolicyIssue(String code) => isZh
      ? '策略提示：${routingPolicyIssue(code)}'
      : 'Policy issue: ${routingPolicyIssue(code)}';
  String profileSavePolicyIssueWithPath(String code, String path) => isZh
      ? '策略提示：${routingPolicyIssue(code)}（路径：$path）'
      : 'Policy issue: ${routingPolicyIssue(code)} (path: $path)';
  String routingPolicyIssue(String code) => switch (code) {
        'routing_policy.template_unavailable' => isZh
            ? '原内置策略版本已不可用，请重新选择策略'
            : 'The original built-in policy version is unavailable; choose a policy again',
        'routing_policy.path_unavailable' => isZh
            ? '策略引用的路径已不在新配置中'
            : 'A path referenced by the policy is no longer in the new profile',
        'routing_policy.proxy_path_unavailable' => isZh
            ? '所选代理路径已不在新配置中'
            : 'The selected proxy path is no longer in the new profile',
        'routing_policy.proxy_path_required' =>
          isZh ? '此策略需要选择一个代理路径' : 'This policy requires a proxy path',
        _ => isZh
            ? '存在未分类的策略问题，原始代码可在诊断报告中查看'
            : 'An unclassified policy issue exists; its original code is available in the exported diagnostics',
      };
  String get profileSaveTechnicalEvidence =>
      isZh ? '用于核对的技术标识' : 'Technical identifiers for verification';
  String get profileSaveTechnicalEvidenceSummary =>
      isZh ? '查看草稿配置和策略指纹' : 'View draft configuration and policy fingerprints';
  String get profileSaveOldPolicyHash =>
      isZh ? '当前策略指纹' : 'Current policy fingerprint';
  String get profileSaveNewPolicyHash =>
      isZh ? '草稿策略指纹' : 'Draft policy fingerprint';
  String get saveAndUpdateStrategy =>
      isZh ? '保存并更新策略' : 'Save and update policy';
  String get confirmSaveProfile => isZh ? '确认保存' : 'Save';
  String get profileAlreadySaved => isZh ? '已保存' : 'Saved';
  String get profileSaveUnavailable => isZh ? '保存不可用' : 'Save unavailable';
  String get discardProfileChanges => isZh ? '丢弃修改' : 'Discard changes';
  String get previewProfileConfig => isZh ? '预览配置' : 'Preview configuration';
  String get profileEditorEmpty => isZh
      ? '当前尚无内容，请选择本地 YAML 文件或直接粘贴配置文本。'
      : 'Editor is empty—choose a local YAML file or paste configuration text.';
  String get profileEditorNewDraft =>
      isZh ? '新配置草稿尚未保存。' : 'This new profile draft has not been saved.';
  String get unsavedProfileDraft =>
      isZh ? '有一份未保存的配置' : 'You have an unsaved profile';
  String get resumeProfileDraft => isZh ? '继续编辑配置' : 'Continue editing';
  String get resumeProfileDraftBody => isZh
      ? '返回「配置」继续编辑，预览无误后保存即可生效。'
      : 'Return to Setup to continue editing, then preview and save.';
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
  String get importReadyBody => isDesktop
      ? (isZh
          ? '保存后即可连接本地代理。智能选路可在连接后授权。'
          : 'Save this profile to start the local proxy. You can allow smart routing after connecting.')
      : isZh
          ? '可以保存。启动 VPN 时会检查设备兼容性，连接后可选择自动选路的范围。'
          : 'You can save this profile. NetPilot checks device compatibility at startup. After connecting, you can choose which traffic may use automatic routing.';
  String importAttentionTitle(int count) => isZh
      ? '可以导入，但有 $count 项需要确认'
      : 'Import available with $count item${count == 1 ? '' : 's'} to review';
  String get importAttentionBody => isZh
      ? '确认后可以保存；启动能力以设备兼容性校验为准。'
      : 'You can save this profile. Whether it can start depends on the device compatibility check.';
  String get importOwnerRulesReviewTitle =>
      isZh ? '此配置包含按应用选路的规则' : 'This profile routes by application';
  String get importOwnerRulesReviewBody => isZh
      ? 'Android 会按实际连接识别 UID 或唯一应用包名。规则需要应用归属但系统无法确认时，会拦截该连接。'
      : 'Android resolves the UID or unique app package for each connection. If a rule requires an owner that cannot be verified, the connection is blocked.';
  String get importVpnBlockedTitle => isZh
      ? '此配置无法在 Android 上连接 VPN'
      : 'This profile cannot start the Android VPN';
  String get importVpnBlockedBody => isZh
      ? '此设备无法识别规则所需的连接所属应用，或检查外部经典规则集的匹配条件。保留原文件，在副本中替换相关规则或使用内容可检查的规则集，然后重新导入。'
      : 'This device cannot identify the app that owns a connection or inspect the matching conditions in an external classical rule set. Keep the original file, replace the affected rules or use a verifiable rule set in a copy, and import the copy again.';
  String importOwnerRuleLocation(String kind, String location, int? reference) {
    final path = reference == null ? location : 'rules[$reference] → $location';
    return '$kind · $path';
  }

  String get importExternalClassicalRuleSet =>
      isZh ? '无法检查的外部经典规则集' : 'Unverified external classical rule set';
  String importMoreOwnerRuleLocations(int count) =>
      isZh ? '另有 $count 项未显示。' : '$count additional findings.';
  String importOtherTechnicalWarnings(int count) => isZh
      ? '另有 $count 项配置检查提示。'
      : '$count additional configuration warning${count == 1 ? '' : 's'}.';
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
  String importTechnicalDetails(int count) => count == 0
      ? (isZh ? '配置详情' : 'Profile details')
      : (isZh ? '技术详情（$count）' : 'Technical details ($count)');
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
      isZh ? '导入连接配置' : 'Import a connection profile';
  String get profileSourceRequiredBody => isZh
      ? '从 YAML 文件或 HTTPS 订阅添加配置，预览后保存。然后返回这里连接。'
      : 'Add a YAML file or HTTPS subscription, review it, and save. Then return here to connect.';
  String get noProfileBody => isZh
      ? '在“配置”中导入 YAML、HTTPS 订阅或备份。原配置决定默认选路，访问记录帮助检查具体目标。'
      : 'Import a YAML file, HTTPS subscription, or backup in Setup. The profile sets default routes. See Access to inspect individual targets.';
  String get openConfig => isZh ? '打开配置' : 'Open config';
  String get importConfigFirst => isZh ? '先导入配置' : 'Import a profile first';
  String get configureRules =>
      isZh ? '配置 NetPilot 规则' : 'Configure NetPilot rules';
  String get connection => isZh ? '连接' : 'Connection';
  String get connect => isZh ? '连接' : 'Connect';
  String get preparingConnection => isZh ? '准备连接' : 'Preparing connection';
  String get connecting => isZh ? '正在连接' : 'Connecting';
  String get cancelConnection => isZh ? '取消连接' : 'Cancel connection';
  String get disconnect => isZh ? '断开' : 'Disconnect';
  String get disconnecting => isZh ? '正在断开' : 'Disconnecting';
  String get exportDiagnostics => isZh ? '导出诊断' : 'Export diagnostics';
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
      ? '包含配置标识、域名、目标地址、连接时间、探测站点、规则匹配值、仅在本报告内有效的路由别名和页面会话标识。配置来源名称、自由文本、VPN 会话内部标识，以及 URL 的路径、查询和片段仍不会导出。分享前请自行确认接收方和保存期限。'
      : 'Includes profile IDs, domains, target addresses, connection times, probe origins, rule match values, report-local route aliases, and UI session identifiers. Profile source names, free text, internal VPN session tokens, and URL paths, queries, and fragments remain excluded. Confirm the recipient and retention period before sharing.';
  String get diagnosticsExported =>
      isZh ? '诊断日志已导出' : 'Diagnostics log exported';
  String get diagnosticsExportCancelled =>
      isZh ? '已取消导出诊断日志' : 'Diagnostics log export cancelled';
  String get openSystemSettings => isZh ? '打开系统设置' : 'Open system settings';
  String get openBatterySettings => isZh ? '打开电池优化' : 'Open battery settings';
  String get openBackgroundBatterySettings =>
      isZh ? '打开电池设置' : openBatterySettings;
  String get backgroundReliability => isZh ? '后台保活' : 'Background reliability';
  String get backgroundBatteryExempt =>
      isZh ? '已获电池优化豁免' : 'Exempt from battery optimization';
  String get backgroundBatteryOptimized =>
      isZh ? '可能受省电策略限制' : 'Battery optimized';
  String get backgroundBatteryNotApplicable => isZh ? '不适用' : 'Not applicable';
  String get backgroundBatteryUnavailable =>
      isZh ? '暂无法读取状态' : 'Status unavailable';
  String get systemSettingsOpened => isZh
      ? '已打开系统设置。请检查通知、后台运行和电池优化。'
      : 'System settings opened. Check notifications, background execution, and battery optimization.';
  String get batterySettingsOpened => isZh
      ? '已打开电池优化设置。请允许 NetPilot 后台运行后重试。'
      : 'Battery optimization settings opened. Allow NetPilot background execution, then retry.';
  String get appDetailsSettingsOpened => isZh
      ? '已打开 NetPilot 应用详情。可在此查看通知和后台运行设置。'
      : 'NetPilot app details opened. Check notifications and background usage here.';
  String get appDetailsBatterySettingsOpened => isZh
      ? '已打开 NetPilot 应用详情。点按“电池”可查看后台用电设置。'
      : 'NetPilot app details opened. Select Battery to review background usage.';
  String get systemBatterySettingsOpened => isZh
      ? '已打开系统设置。在“应用”中找到 NetPilot，再查看电池设置。'
      : 'System settings opened. Find NetPilot under Apps, then open Battery.';
  String get sampleProfileLoaded => isZh
      ? '示例配置已载入，导入后可用于体验流程。'
      : 'Sample profile loaded. Import it to try the flow.';
  String get profileTextRequired => isZh
      ? '请先选择 YAML 文件，或粘贴 Clash/mihomo YAML。'
      : 'Choose a YAML file, or paste a Clash/mihomo YAML profile first.';
  String get startVpn => isDesktop
      ? (isZh ? '启动代理' : 'Start proxy')
      : isZh
          ? '启动 VPN'
          : 'Start VPN';
  String get recoverTunnelSession => isDesktop
      ? (isZh ? '恢复代理会话' : 'Recover proxy session')
      : isZh
          ? '恢复 VPN 会话'
          : 'Recover VPN session';
  String get recoverTunnelSessionBody => isDesktop
      ? (isZh
          ? '代理会话记录已损坏。将保留副本供诊断，再重置会话。配置和规则不受影响。继续吗？'
          : 'Keep a diagnostic copy and reset the damaged proxy session? Saved profiles and rules will be preserved.')
      : isZh
          ? '检测到本地 VPN 会话记录已损坏。恢复操作会先保留损坏记录用于诊断，再重置会话；不会删除已保存的配置和规则。是否继续？'
          : 'The local VPN session record is corrupt. Recovery preserves the corrupt record for diagnostics, then resets the session without deleting saved profiles or rules. Continue?';
  String get stopAndRecoverTunnel => isZh ? '停止并恢复' : 'Stop and recover';
  String get stopAndRecoverTunnelBody => isDesktop
      ? (isZh
          ? '停止当前代理并清理残留状态？配置和规则将保留，完成后需要手动连接。'
          : 'Stop the proxy and clear the remaining session state? Saved profiles and rules will remain. Reconnect manually when ready.')
      : isZh
          ? '这次 VPN 会话仍有待清理的运行状态。将停止这次会话并由系统确认清理结果；不会自动重新连接，已保存的配置和规则会保留。是否继续？'
          : 'This VPN session still has runtime state awaiting cleanup. Stop this session and let the system confirm cleanup. Saved profiles and rules remain, and NetPilot will not reconnect automatically. Continue?';
  String get cancelStart => isZh ? '取消启动' : 'Cancel start';
  String get retry => isZh ? '重试' : 'Retry';
  String get recheckStatus => isZh ? '重新检查状态' : 'Recheck status';
  String get profileRequired =>
      isZh ? '导入配置后可连接' : 'Import a profile to connect';
  String get stop => isZh ? '停止' : 'Stop';
  String get clearStatus => isZh ? '清除状态' : 'Clear status';
  String get smartRouting =>
      isZh ? '允许 NetPilot 参与选路' : 'Allow NetPilot routing';
  String get smartRoutingBody => isZh
      ? '原配置规则默认决定出口。开启选路不等于授权；自动调整仅限已明确授权的范围，拒绝、固定路径和本地访问边界仍有效。关闭后仅按导入配置执行，原文件不会被改写。'
      : 'Original profile rules control routing by default. Turning routing on does not grant authorization; adaptation is limited to explicitly authorized scopes, with rejection, fixed paths and local access boundaries enforced. When off, only the imported profile is used and its source is not rewritten.';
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
  String get vpnReadyState => isDesktop
      ? (isZh ? '本地代理可启动' : 'Local proxy can start')
      : isZh
          ? 'VPN 可启动'
          : 'VPN can start';
  String get vpnRunningState => isDesktop
      ? (isZh ? '本地代理运行中' : 'Local proxy running')
      : isZh
          ? 'VPN 运行中'
          : 'VPN running';
  String get vpnPendingState => isDesktop
      ? (isZh ? '本地代理正在启动' : 'Local proxy start pending')
      : isZh
          ? 'VPN 启动处理中'
          : 'VPN start pending';
  String get vpnErrorState => isDesktop
      ? (isZh ? '本地代理需要处理' : 'Local proxy needs attention')
      : isZh
          ? 'VPN 需要处理'
          : 'VPN needs attention';
  String get tunnelAuthoritySyncing => isDesktop
      ? (isZh
          ? '正在核对本地代理状态，完成后即可操作。'
          : 'Checking the local proxy before allowing changes.')
      : isZh
          ? '正在向 Android 确认 VPN 当前状态；完成前已暂停启动和配置操作。'
          : 'Synchronizing authoritative VPN state. Start and configuration actions are paused until it is confirmed.';
  String get tunnelAuthorityUnavailable => isDesktop
      ? (isZh
          ? '无法确认本地代理状态。请刷新后重试。'
          : 'Unable to confirm the local proxy status. Refresh to try again.')
      : isZh
          ? '无法确认 VPN 当前状态，启动和配置操作保持锁定。请重试状态同步。'
          : 'The current VPN state could not be confirmed. Start and configuration actions remain locked; retry status synchronization.';
  String get tunnelStateSyncFailed => isDesktop
      ? (isZh
          ? '代理状态同步中断，请重试。若问题持续，请导出诊断。'
          : 'Proxy status could not be synced. Retry or export diagnostics if this continues.')
      : isZh
          ? 'VPN 状态同步异常，页面已恢复可操作。请重试；如果问题重复出现，请导出诊断日志。'
          : 'VPN status could not be synchronized. The page is interactive again. Retry; if the problem repeats, export diagnostics.';
  String get status => isZh ? '状态' : 'Status';
  String get profile => isZh ? '配置' : 'Profile';
  String get clashApi => isZh ? '本机代理控制接口' : 'Local proxy control API';
  String get elapsed => isZh ? '耗时' : 'Elapsed';
  String get startRequest => isZh ? '启动请求' : 'Start request';
  String get startLimit => isZh ? '最长等待时间' : 'Maximum wait';
  String get lastError => isZh ? '最近失败原因' : 'Latest failure';
  String get serviceActive => isDesktop
      ? (isZh ? '桌面代理服务' : 'Desktop proxy service')
      : isZh
          ? 'Android VPN 服务'
          : 'Android VPN service';
  String get tunActive => isDesktop
      ? (isZh ? '本地代理监听' : 'Local proxy listener')
      : isZh
          ? '系统 VPN 接口'
          : 'System VPN interface';
  String get commandServerActive => isZh ? '本机代理内核' : 'Local proxy engine';
  String get runtimeMonitorActive => isZh ? '连接记录' : 'Connection monitoring';
  String get androidRuntime => isZh ? 'Android 环境' : 'Android runtime';
  String get device => isZh ? '设备' : 'Device';
  String get deviceAbis => isZh ? 'CPU 架构' : 'CPU architecture';
  String get batteryOptimization => isZh ? '电池优化' : 'Battery optimization';
  String get batteryOptimizationIgnored =>
      isZh ? '不受电池优化限制' : 'Not restricted by battery optimization';
  String get batteryOptimizationMayRestrict =>
      isZh ? '后台运行可能被系统限制' : 'Background operation may be restricted';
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
            ? 'Android 服务还没有收到启动请求。请重试；如果反复出现，检查后台运行限制、电池优化和通知权限，再导出诊断日志。'
            : 'The Android service has not received the start request. Retry; if it repeats, check background restrictions, battery optimization, and notification permission, then export diagnostics.';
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
        if (isDesktop) {
          return isZh
              ? '本地代理未在监听。请重新连接。'
              : 'The local proxy listener is inactive. Reconnect to start it.';
        }
        return isZh
            ? '状态为运行中，但系统 VPN 接口尚未建立。请停止后重试；如果仍失败，请导出诊断日志。'
            : 'Status is running, but the system VPN interface is not active. Stop and retry; if it still fails, export diagnostics.';
      case 'running_without_core':
        return isZh
            ? '状态为运行中，但本机代理内核不可用。请停止后重试；如果仍失败，请导出诊断日志。'
            : 'Status is running, but the local proxy engine is unavailable. Stop and retry; if it still fails, export diagnostics.';
      case 'path_probe_all_failed':
        return isZh
            ? 'VPN 已运行，但所有候选路径探测失败。请在诊断页更换探测 URL，检查候选路径顺序、代理组或直连网络。'
            : 'VPN is running, but every candidate path probe failed. Try another probe URL in Diagnostics, then check candidate order, proxy groups, or direct connectivity.';
      case 'path_probe_partial_failure':
        return isZh
            ? '部分候选路径通过了本次探测，其他路径未通过。特定目标仍可能无法访问，请结合该目标的实际连接记录排查。'
            : 'Some candidate paths passed this probe and others did not. A specific target may still be unreachable; check its actual connection records.';
      case 'running_data_plane_unverified':
        if (isDesktop) {
          return isZh
              ? '请让应用通过此代理访问一个地址，然后刷新连接记录。'
              : 'Open a destination in an app configured to use the proxy, then refresh connection records.';
        }
        return isZh
            ? '当前还没有观察到属于本次 VPN 的双向连接。候选路径探测只检查单条出口，不代表设备上的 App 流量、系统 VPN 转发和 DNS 都正常；请实际访问目标后刷新连接记录。'
            : 'No bidirectional connection belonging to this VPN has been observed yet. Candidate path probes check one outbound only; they do not prove app traffic, system VPN forwarding, or DNS. Access the target, then refresh connection records.';
      case 'ready':
        if (isDesktop) {
          return isZh
              ? '本次代理会话已记录到双向流量。'
              : 'This proxy session recorded traffic in both directions.';
        }
        return isZh
            ? '本次 VPN 已记录到至少一条双向连接，说明数据面能够传输；这不代表每个目标都可访问。若特定目标仍不可用，请筛选该目标的连接记录并探测候选路径。'
            : 'This VPN recorded at least one bidirectional connection, showing that its data plane can carry traffic. This does not mean every target is reachable. If a target still fails, filter its connection records and probe candidate paths.';
      case 'stopped':
        if (isDesktop) return statusNextStart;
        return isZh
            ? 'VPN 未运行。请在连接页选择配置并连接。'
            : 'VPN is off. Choose a profile on the Connect tab and connect.';
      case 'error':
        return isZh
            ? '启动或运行出现错误。请按页面提示处理；如果仍无法恢复，请导出诊断日志。'
            : 'Startup or runtime hit an error. Follow the on-screen guidance; export diagnostics if recovery still fails.';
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
      ? '超过最长等待时间后会标记为错误，避免一直停留在“正在连接”。'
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
      ? '135 秒内未能确认 VPN 启动结果。请先核对当前状态，不要重复连接。'
      : 'VPN startup could not be confirmed within 135 seconds. Check the current status first; do not start another connection.';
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
  String get startingVpn => isDesktop
      ? (isZh ? '正在启动代理' : 'Starting proxy')
      : isZh
          ? '正在启动 VPN'
          : 'Starting VPN';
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
  String get notificationPermissionInterrupted => isZh
      ? '通知权限请求已中断。点按“连接”可重试。'
      : 'The notification permission request was interrupted. Tap Connect to try again.';
  String get notificationPermissionTimedOut => isZh
      ? '等待通知授权超时。点按“连接”可重试。'
      : 'The notification permission request timed out. Tap Connect to try again.';
  String get overview => isZh ? '概览' : 'Overview';
  String get nodes => isZh ? '节点' : 'Nodes';
  String get groups => isZh ? '代理组' : 'Groups';
  String get staticRules => isZh ? '静态规则' : 'Static rules';
  String get engine => isZh ? '引擎' : 'Engine';
  String get configHash => isZh ? '配置内容指纹' : 'Profile content fingerprint';
  String get effectiveLayers => isZh ? '生效层级' : 'Effective layers';
  String get effectiveLayersBody => isZh
      ? '查看 NetPilot 规则、导入规则、匹配后的选路方案和默认处理顺序。'
      : 'View the order of NetPilot rules, imported rules, post-match routing plans, and default handling.';
  String get engineDefaults => isZh ? '执行层默认' : 'Execution defaults';
  String get runtimeRoutePlanLayer =>
      isZh ? '规则匹配后的选路方案' : 'Routing plan after rule matching';
  String get routingInterventionTitle =>
      isZh ? 'NetPilot 如何介入 YAML' : 'How NetPilot works with YAML';
  String get viewRoutingGuide =>
      isZh ? '查看完整选路指南' : 'View the full routing guide';
  String get routingInterventionScope => isZh ? '介入范围' : 'Intervention scope';
  String routingInterventionSummary(bool enabled) => enabled
      ? (isZh
          ? '原配置默认决定出口；只有明确授权的范围才可调整新连接，候选列表本身不授予权限。'
          : 'Original profile rules control routing by default. Only explicitly authorized scopes may adapt new connections; candidates alone do not grant permission.')
      : (isZh
          ? '当前仅执行导入 YAML；NetPilot 规则和自动选路方案均不参与实际选路。'
          : 'Only imported YAML currently executes; NetPilot rules and RoutePlan do not affect routing.');
  String get routingInterventionYamlTitle =>
      isZh ? '导入 YAML 是基础' : 'Imported YAML is the base';
  String get routingInterventionYamlBody => isZh
      ? '节点、代理组、DNS 和原规则组成运行配置；Android 负责系统 VPN 接口和本机代理内核，不回写原文件。'
      : 'Nodes, groups, DNS, and original rules form the runtime configuration. Android owns the system VPN interface and local proxy engine; the source file is never rewritten.';
  String get routingInterventionRulesTitle =>
      isZh ? '显式 NetPilot 规则' : 'Explicit NetPilot rules';
  String routingInterventionRulesBody(
    bool enabled,
    int fixedCount,
    int candidateCount,
  ) =>
      enabled
          ? (isZh
              ? '$fixedCount 条固定、$candidateCount 条候选规则排在 YAML 规则之前；未命中时继续执行原 YAML。'
              : '$fixedCount fixed and $candidateCount candidate rules run before YAML rules. Unmatched traffic continues through the original YAML.')
          : (isZh
              ? '$fixedCount 条固定、$candidateCount 条候选规则已保存但未参与执行。'
              : '$fixedCount fixed and $candidateCount candidate rules are saved but not executing.');
  String get routingInterventionPlanTitle =>
      isZh ? '运行中的自动选路方案' : 'Active routing plan';
  String routingInterventionPlanBody(bool enabled, bool learningEnabled) {
    if (!enabled) {
      return isZh
          ? '没有可执行的自动选路方案；本机代理内核保持 YAML 规则命中的原路径。'
          : 'No executable RoutePlan is installed; Mihomo keeps the path selected by YAML.';
    }
    if (learningEnabled) {
      return isZh
          ? '未授权流量保持原配置的实际出口和组算法；只有明确授权的规则、目标或组，才可根据目标证据调整后续新连接。跨组与直连/代理互切需独立授权。'
          : 'Unauthorized traffic keeps the original profile outlet and group algorithm. Only explicitly authorized rules, targets or groups may adapt future connections using destination evidence; cross-group and DIRECT/proxy changes require separate permission.';
    }
    return isZh
        ? '未授权流量继续按原配置运行；明确授权的范围内不按网络质量重新排序，而使用你设置的候选顺序。固定规则不受影响，候选列表不授予权限。'
        : 'Unauthorized traffic still follows the original profile. Within explicitly authorized scopes, configured candidate order is used without network-quality reordering. Fixed rules are unchanged; a candidate list does not grant permission.';
  }

  String get routingInterventionEffectTitle =>
      isZh ? '何时生效' : 'When changes apply';
  String routingInterventionEffectBody(bool enabled) => enabled
      ? (isZh
          ? '路径健康和顺序变化通常不会中断 VPN；规则条件、固定路径或首选路径变化时可能重新载入运行配置。均只影响新连接。'
          : 'Path-health and ordering changes normally do not interrupt the VPN. Rule conditions, fixed paths, or preferred paths may reload the runtime configuration. All changes affect only new connections.')
      : (isZh
          ? '关闭后会移除运行中的自动选路方案；后续连接只按导入 YAML 选路。'
          : 'Turning this off clears the installed RoutePlan; subsequent connections follow imported YAML only.');
  String routingInterventionHomeSummary(
    bool enabled,
    int fixedCount,
    int candidateCount,
  ) {
    if (!enabled) {
      return isZh ? '关闭，仅执行导入 YAML' : 'Off; imported YAML only';
    }
    if (fixedCount == 0 && candidateCount == 0) {
      return isZh
          ? '原配置规则默认决定出口；自动调整仅限已明确授权的范围'
          : 'Original profile rules control routing by default; automatic adaptation is limited to explicitly authorized scopes';
    }
    return isZh
        ? '已配置 $fixedCount 条固定、$candidateCount 条候选规则；原配置规则默认决定出口，自动调整仅限已明确授权的范围'
        : '$fixedCount fixed and $candidateCount candidate rules configured; original profile rules control routing by default, and automatic adaptation is limited to explicitly authorized scopes';
  }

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
      isZh ? '根据网络质量自动排序' : 'Reorder by network quality';
  String get netpilotOverrideBody => isZh
      ? '开启后，按实际连接表现调整已授权线路的顺序。关闭后保留候选顺序。原规则和固定线路始终有效。此设置不会扩大换线范围，也不会授权主动探测。'
      : 'When on, NetPilot ranks approved paths using real connections. When off, it keeps the candidate order. Rules and pinned paths still apply. This setting does not expand routing permissions and does not authorize active probes.';
  String get clearCache => isZh ? '清除学习记录' : 'Clear learning records';
  String get clearAllCache => isZh ? '清除全部学习记录' : 'Clear all learning records';
  String get clearAllCacheConfirm => isZh
      ? '清除全部路径学习记录和相关运行样本后，NetPilot 会重新了解当前网络。'
      : 'After clearing path-learning records and related runtime samples, NetPilot will learn this network again.';
  String get cancel => isZh ? '取消' : 'Cancel';
  String get close => isZh ? '关闭' : 'Close';
  String get clearCacheEntry => isZh ? '清除此学习记录' : 'Clear this learning record';
  String get commonPolicies => isZh ? '常用策略' : 'Common policies';
  String get directThenProxy =>
      isZh ? '直连优先 · TCP 建连失败尝试代理' : 'Direct first · retry TCP via proxy';
  String get proxyThenDirect =>
      isZh ? '代理优先 · TCP 建连失败尝试直连' : 'Proxy first · retry TCP directly';
  String get selectionStrategy => isZh ? '选择策略' : 'Selection strategy';
  String get rulePathMode => isZh ? '路径模式' : 'Path mode';
  String get candidatePathMode => isZh ? '候选线路' : 'Candidate paths';
  String get fixedPathMode => isZh ? '固定线路' : 'Fixed path';
  String get fixedPath => isZh ? '固定路径' : 'Fixed path';
  String get candidatePathOrder => isZh ? '候选路径顺序' : 'Candidate path order';
  String get candidatePaths => isZh ? '候选路径' : 'Candidate paths';
  String get availablePaths => isZh ? '添加其他路径' : 'Add another path';
  String candidatePathLimit(int limit) => isZh
      ? '最多选择 $limit 条候选路径。请先移除一条，再添加其他路径。'
      : 'Select up to $limit candidate paths. Remove one before adding another.';
  String get allAvailablePathsSelected => isZh
      ? '所有可用路径均已加入候选顺序。'
      : 'All available paths are already in the candidate order.';
  String pathActions(String path) =>
      isZh ? '$path 的路径操作' : 'Path actions for $path';
  String get noCandidatePaths =>
      isZh ? '至少选择一条候选路径。' : 'Select at least one candidate path.';
  String get globalPathRequired =>
      isZh ? '请至少保留一条全局候选路径。' : 'Keep at least one global candidate path.';
  String get moveUp => isZh ? '上移' : 'Move up';
  String get moveDown => isZh ? '下移' : 'Move down';
  String get removePath => isZh ? '移除路径' : 'Remove path';
  String get cacheTtl => isZh ? '缓存有效期' : 'Cache TTL';
  String get suspectThreshold =>
      isZh ? '路径降级所需失败次数' : 'Failures before lowering path priority';
  String get probeTimeout => isZh ? '探测超时' : 'Probe timeout';
  String get probeExpected => isZh ? '期望状态码' : 'Expected status';
  String get bandwidthBytes => isZh ? '带宽采样门槛' : 'Bandwidth sample threshold';
  String get match => isZh ? '匹配' : 'Match';
  String get value => isZh ? '匹配内容' : 'Match value';
  String ruleMatchValueLabel(String kind) => switch (kind) {
        'DOMAIN-SUFFIX' => isZh ? '域名后缀' : 'Domain suffix',
        'DOMAIN' => isZh ? '精确域名' : 'Exact domain',
        'DOMAIN-KEYWORD' => isZh ? '域名关键词' : 'Domain keyword',
        'IP-CIDR' => isZh ? 'IPv4 网段' : 'IPv4 network',
        'IP-CIDR6' => isZh ? 'IPv6 网段' : 'IPv6 network',
        _ => isZh ? '匹配内容' : 'Match value',
      };
  String ruleMatchValueHint(String kind) => switch (kind) {
        'DOMAIN-SUFFIX' => isZh
            ? '例如 example.com；同时匹配其子域名'
            : 'Example: example.com; also matches subdomains',
        'DOMAIN' => isZh
            ? '例如 api.example.com；只匹配该完整域名'
            : 'Example: api.example.com; matches only that exact domain',
        'DOMAIN-KEYWORD' => isZh
            ? '例如 google；匹配域名中包含的文字'
            : 'Example: google; matches text contained in a domain',
        'IP-CIDR' => isZh ? '例如 192.0.2.0/24' : 'Example: 192.0.2.0/24',
        'IP-CIDR6' => isZh ? '例如 2001:db8::/32' : 'Example: 2001:db8::/32',
        _ => '',
      };
  String get matchAllTrafficHint => isZh
      ? 'MATCH 不需要填写内容；它会匹配前面规则都未命中的其余流量。'
      : 'MATCH needs no value. It matches all remaining traffic not matched by earlier rules.';
  String get ruleStrategy => isZh ? '规则策略' : 'Rule strategy';
  String get addRule => isZh ? '添加规则' : 'Add rule';
  String get saveRule => isZh ? '保存规则' : 'Save rule';
  String get createRuleFromObservation => isZh ? '生成规则' : 'Create rule';
  String get reviewRuleFromObservation =>
      isZh ? '确认生成规则' : 'Review generated rule';
  String get ruleReviewExpiredInEditor => isZh
      ? '配置或运行状态已更新，这条规则尚未保存。可复制输入后关闭，再重新打开编辑；关闭不会保留输入。'
      : 'The profile or runtime state changed; this rule is not saved. Copy your input, close, and reopen the editor. Closing will not retain the input.';
  String get ruleReviewExpired => isZh
      ? '配置或运行状态已更新，这条规则未保存。请重新打开规则编辑。'
      : 'The profile or runtime state changed. This rule was not saved. Reopen the rule editor.';
  String get ruleValueRequired =>
      isZh ? '请填写这条规则的匹配内容。' : 'Enter this rule’s match value.';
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
  String get rollbackHint => isZh ? '可恢复操作' : 'Available recovery';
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
      ? '导入并保存配置后，即可在此管理选路策略、候选路径与规则。'
      : 'Import and save a profile to manage routing policies, candidate paths, and rules here.';
  String get pathDiagnostics => isZh ? '路径诊断' : 'Path Diagnostics';
  String get pathList => isZh ? '路径列表' : 'Path list';
  String get diagnosticOverview => isZh ? '诊断总览' : 'Diagnostics overview';
  String get diagnosticErrors => isZh ? '问题' : 'Issues';
  String get diagnosticWarnings => isZh ? '提醒' : 'Warnings';
  String get diagnosticOk => isZh ? '正常' : 'OK';
  String get diagnosticStatusCheck => isZh ? '运行状态' : 'Runtime status';
  String get diagnosticStatusRunningOk => isDesktop
      ? (isZh
          ? '本地代理监听、代理内核和连接记录均已启动。'
          : 'The local proxy listener, engine, and connection monitoring are running.')
      : isZh
          ? 'Android VPN 接口、本机代理内核和连接记录均已启动；这只证明本机资源就绪，不代表每个 DNS 请求或网站都可访问。'
          : 'The Android VPN interface, local proxy engine, and connection monitoring are running. This proves local readiness, not that every DNS request or site is reachable.';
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
      ? 'NetPilot 选路已关闭，当前只按导入 YAML 执行。'
      : 'NetPilot routing is off; only the imported YAML currently executes.';
  String get diagnosticLearningDisabled => isZh
      ? '网络质量自动排序已关闭；NetPilot 按你设置的候选顺序选择，新样本不会改变顺序。'
      : 'Network-quality reordering is off. NetPilot uses your configured candidate order, and new samples do not change it.';
  String get diagnosticPathCheck => isZh ? '路径探测' : 'Path probe';
  String get diagnosticPathNotRun => isZh
      ? '还没有执行路径探测。遇到无法访问时，可在访问页按当前规则检查目标 URL，并结合实际访问结果排障。'
      : 'No path probe has run yet. If access fails, open Access and check the target URL using its current rules, then compare the result with actual access.';
  String diagnosticPathOk(int ok, int total) => isZh
      ? '$ok/$total 条线路通过上次测试。'
      : '$ok/$total routes passed the last test.';
  String diagnosticPathPartial(int ok, int total) => isZh
      ? '$total 条线路中 ${total - ok} 条未通过上次测试。'
      : '${total - ok} of $total routes failed the last test.';
  String diagnosticPathAllFailed(int total) => isZh
      ? '已测的 $total 条线路均未通过测试。'
      : 'None of the $total tested routes passed for this address.';
  String diagnosticPathTruncated(int ok, int tested, int total) => isZh
      ? '已探测 $tested/$total 条候选路径，其中 $ok 条通过；未探测路径的结果未知。'
      : 'Probed $tested/$total candidate paths; $ok tested paths passed. Unprobed path results are unknown.';
  String get diagnosticRuntimeCheck => isZh ? '实时连接' : 'Live connections';
  String diagnosticRuntimeSuspect(int count, int targetCount) => isZh
      ? '$targetCount 个目标有 $count 条连接报错。'
      : 'Connection errors · $count across $targetCount destinations.';
  String get diagnosticRuntimeInconclusive => isZh
      ? '现有记录不足以判断访问结果。仅发送数据也可能是正常行为。'
      : 'The result is uncertain. One-way traffic can be normal.';
  String get runtimeReplyObserved =>
      isZh ? '此连接已收到下行数据。' : 'This connection received data.';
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
  String diagnosticStoppingOwnerDetached(int ageSeconds) => isZh
      ? 'Android 已移除 VPN，NetPilot 也没有系统 VPN 接口或本机代理内核，但“正在断开”已持续 ${_formatSeconds(ageSeconds)}。这是状态恢复未完成，不是 VPN 仍在传输。'
      : 'Android removed the VPN and NetPilot has no system VPN interface or local proxy engine, but “Disconnecting” has remained for ${_formatSeconds(ageSeconds)}. State recovery did not finish; the VPN is not carrying traffic.';
  String get diagnosticStoppingOwnerDetachedAction => isZh
      ? 'NetPilot 会通过持久化恢复任务替换异常进程。若仍看到此状态，请重新打开应用并导出诊断日志。'
      : 'NetPilot will replace the unhealthy process through its durable recovery job. If this state remains, reopen the app and export diagnostics.';
  String diagnosticRuntimeMonitorReportFailures(int count, String error) {
    final countLabel = isZh
        ? '连接记录有 $count 次处理失败。'
        : 'Connection monitoring had $count processing failure(s). ';
    final detail = _monitorFailureDetail(runtimeMonitorFailureKind(error));
    if (detail != null) {
      return isZh
          ? '$countLabel最近一次，$detail$runtimeTelemetryDegraded'
          : 'Connection monitoring recorded $count ${count == 1 ? 'failure' : 'failures'}. Most recently, $detail $runtimeTelemetryDegraded';
    }
    final impact = isZh
        ? 'VPN 可继续运行，但本次诊断或自动选路证据可能不完整。'
        : 'The VPN can continue, but diagnostics or routing evidence may be incomplete.';
    return '$countLabel$impact';
  }

  String? _monitorFailureDetail(RuntimeMonitorFailureKind kind) {
    String label(String zh, String en) => isZh ? zh : en;
    return switch (kind) {
      RuntimeMonitorFailureKind.catalogSourceUnavailable => label(
          '未能读取或确认当前线路信息。',
          'the current route information could not be verified.'),
      RuntimeMonitorFailureKind.catalogStateChanged => label('线路配置或授权状态与记录不一致。',
          'the route configuration or permission no longer matched the record.'),
      RuntimeMonitorFailureKind.catalogCapacity =>
        label('线路记录已达到容量上限。', 'the route catalog reached its capacity limit.'),
      RuntimeMonitorFailureKind.planningSnapshotMismatch => label(
          '未能取得与连接记录匹配的选路配置。',
          'no routing configuration matching the connection record was available.'),
      RuntimeMonitorFailureKind.routePlanSourceUnavailable =>
        label('选路数据不可用或已过期。', 'routing data was unavailable or out of date.'),
      RuntimeMonitorFailureKind.routePlanScheduling =>
        label('未能安排选路更新。', 'a routing update could not be scheduled.'),
      RuntimeMonitorFailureKind.routePlanRetryExhausted =>
        label('选路更新无法继续重试。', 'the routing update could not be retried.'),
      RuntimeMonitorFailureKind.admissionRejected =>
        label('监控任务未能启动。', 'a monitoring task could not start.'),
      RuntimeMonitorFailureKind.startDeadlineExceeded =>
        label('监控任务等待启动超时。', 'a monitoring task timed out before starting.'),
      RuntimeMonitorFailureKind.runningDeadlineExceeded => label(
          '监控任务超时，结果尚未确认。',
          'a monitoring task timed out with an unknown outcome.'),
      RuntimeMonitorFailureKind.deadlineUnavailable => label('监控任务无法设置超时，未执行。',
          'a monitoring task could not set a time limit and did not run.'),
      RuntimeMonitorFailureKind.eventActionFailed =>
        label('连接事件处理失败。', 'a connection event could not be processed.'),
      RuntimeMonitorFailureKind.probeActionFailed =>
        label('线路检查任务未完成。', 'a route check did not finish.'),
      RuntimeMonitorFailureKind.metricActionFailed =>
        label('线路指标处理失败。', 'route measurements could not be processed.'),
      RuntimeMonitorFailureKind.observationReportFailed => label(
          '未能确认连接记录已保存。', 'saving connection records could not be confirmed.'),
      RuntimeMonitorFailureKind.targetReportFailed => label(
          '未能确认目标记录已保存。', 'saving destination records could not be confirmed.'),
      RuntimeMonitorFailureKind.dnsReportFailed =>
        label('未能确认 DNS 记录已保存。', 'saving DNS records could not be confirmed.'),
      RuntimeMonitorFailureKind.monitorDisconnected =>
        label('连接监控已断开。', 'the connection monitor disconnected.'),
      RuntimeMonitorFailureKind.shutdownReportFailed => label(
          '停止监控时未能确认最后一批记录已保存。',
          'the final batch of records could not be confirmed at shutdown.'),
      RuntimeMonitorFailureKind.missing ||
      RuntimeMonitorFailureKind.unknown =>
        null,
    };
  }

  String diagnosticRuntimeMonitorDroppedEvents(int count) => isZh
      ? '运行监控丢弃了 $count 批连接事件，说明短时间内连接事件过多，NetPilot 已优先保护 VPN 和页面响应。'
      : 'Runtime monitor dropped $count connection event batch(es), which means connection events were too frequent; NetPilot prioritized VPN and UI responsiveness.';
  String get diagnosticRuntimeNoData => isZh
      ? 'VPN 正在运行，但暂未记录到经过 NetPilot 的连接。'
      : 'VPN is running, but no NetPilot connection has been recorded yet.';
  String get diagnosticRuntimeOk => isZh
      ? '没有发现需要核对的 TCP 关闭记录或明确失败样本。'
      : 'No TCP closures requiring review or explicit failed samples were found.';
  String get diagnosticUiCheck => isZh ? '页面响应' : 'UI responsiveness';
  String get diagnosticPreviousUiSession =>
      isZh ? '上次页面会话' : 'Previous UI session';
  String diagnosticMoreChecks(int count) =>
      isZh ? '查看其余 $count 项检查' : 'View $count more checks';
  String get diagnosticUiHeartbeatOk => isZh
      ? '本次已记录的页面心跳样本未显示明显延迟；未采样时段的响应状态仍未知。'
      : 'Recorded heartbeat samples for this UI session show no obvious delay; responsiveness during unsampled intervals remains unknown.';
  String get diagnosticUiHeartbeatUnavailable => isZh
      ? '当前页面的持续心跳监测未确认，无法据此判断页面响应是否正常。已有诊断记录继续保留。'
      : 'Continuous heartbeat monitoring for the current UI is unconfirmed, so it cannot establish current responsiveness. Existing diagnostics are retained.';
  String diagnosticUiHeartbeatHistory(int gapMs, int lagMs) => isZh
      ? '保留的页面心跳记录早于本次 Android 页面会话：前台间隔最长 ${_formatMs(gapMs)}，事件处理延迟最长 ${_formatMs(lagMs)}。这不能说明当前页面卡顿。'
      : 'Retained UI heartbeat records predate this Android UI session: longest foreground gap ${_formatMs(gapMs)}, longest event delay ${_formatMs(lagMs)}. They do not establish a current UI stall.';
  String diagnosticUiHeartbeatWatchdogHistory(
          int count, int ageMs, bool historical) =>
      isZh
          ? '页面心跳监控累计保留 $count 次中断记录，最近一次间隔 ${_formatMs(ageMs)}；${historical ? '最近记录属于历史会话' : '无法确认最近记录属于本次会话'}。这不能证明当前页面卡死。'
          : 'UI heartbeat monitoring retains $count interruption record(s), latest gap ${_formatMs(ageMs)}; ${historical ? 'the latest record belongs to an earlier session' : 'the latest record cannot be attributed to this session'}. This does not prove a current UI freeze.';
  String diagnosticUiRetainedFrameJank(
          int slowFrames, int frozenFrames, int maxTotalMs) =>
      isZh
          ? '保留的页面绘制记录有 $slowFrames 个慢帧、$frozenFrames 个严重卡顿帧，最长 ${_formatMs(maxTotalMs)}；这些记录未确认属于当前页面会话。'
          : 'Retained rendering records contain $slowFrames slow frame(s), $frozenFrames severely delayed frame(s), longest ${_formatMs(maxTotalMs)}; they cannot be attributed to the current UI session.';
  String diagnosticUiHeartbeatStalled(int foregroundGapMs, int lagMs) => isZh
      ? '记录到页面响应异常：前台状态最长中断 ${_formatMs(foregroundGapMs)}，页面事件处理最大延迟 ${_formatMs(lagMs)}。'
      : 'A UI responsiveness interruption was recorded: foreground state paused for up to ${_formatMs(foregroundGapMs)}, with page event processing delayed by up to ${_formatMs(lagMs)}.';
  String diagnosticUiHeartbeatWatchdogStalled(
    int count,
    int ageMs,
    String tunnelStatus,
  ) =>
      isZh
          ? 'Android 页面心跳监控累计记录到 $count 次中断，最近一次属于本次页面会话，间隔超过 ${_formatMs(ageMs)}，当时 VPN 状态为 ${statusLabel(tunnelStatus)}。心跳中断不能单独证明页面事件处理或渲染卡死的根因。'
          : 'Android UI heartbeat monitoring recorded $count interruption(s) in total, latest in this UI session over ${_formatMs(ageMs)}, with VPN status ${statusLabel(tunnelStatus)}. A heartbeat interruption alone does not prove an event-processing or rendering freeze or its cause.';
  String diagnosticUiFrameJank(
    int slowFrames,
    int frozenFrames,
    int maxTotalMs,
  ) =>
      isZh
          ? '记录到页面绘制卡顿：慢帧 $slowFrames 次，严重卡顿 $frozenFrames 次，单帧最长 ${_formatMs(maxTotalMs)}。这说明页面绘制有压力，不代表 VPN 转发线程被阻塞。'
          : 'Page-rendering stalls recorded: $slowFrames slow frame(s), $frozenFrames severe stall(s), longest frame ${_formatMs(maxTotalMs)}. This indicates UI rendering pressure, not necessarily a blocked VPN forwarding thread.';
  String diagnosticUiPreviousFrameJank(
    int slowFrames,
    int frozenFrames,
    int maxTotalMs,
  ) =>
      isZh
          ? '上一次页面会话记录到绘制卡顿：慢帧 $slowFrames 次，严重卡顿 $frozenFrames 次，单帧最长 ${_formatMs(maxTotalMs)}。'
          : 'The previous UI session recorded rendering stalls: $slowFrames slow frame(s), $frozenFrames severe stall(s), longest frame ${_formatMs(maxTotalMs)}.';
  String diagnosticUiPreviousSessionInterrupted(
    int restartGapMs,
    int foregroundGapMs,
    int lagMs,
  ) =>
      isZh
          ? '上一次页面会话可能异常中断：重新打开间隔 ${_formatMs(restartGapMs)}，前台状态最长中断 ${_formatMs(foregroundGapMs)}，页面事件处理最大延迟 ${_formatMs(lagMs)}。'
          : 'The previous UI session may have been interrupted: reopened after ${_formatMs(restartGapMs)}, foreground state paused for up to ${_formatMs(foregroundGapMs)}, and page event processing was delayed by up to ${_formatMs(lagMs)}.';
  String diagnosticUiPreviousSessionUnclean(
    int restartGapMs,
    int sinceLastForegroundMs,
    String tunnelStatus,
  ) =>
      isZh
          ? '上次未记录正常退出，VPN 当时为${statusLabel(tunnelStatus)}。应用在 ${_formatMs(restartGapMs)} 后重开，距前台更新 ${_formatMs(sinceLastForegroundMs)}。仅凭这条记录无法判断是否卡顿。'
          : 'No clean exit was recorded. VPN status was ${statusLabel(tunnelStatus)}. The app reopened after ${_formatMs(restartGapMs)}, ${_formatMs(sinceLastForegroundMs)} after the last foreground update. This alone cannot confirm a freeze.';
  String diagnosticUiPreviousInputEvents(
    int downCount,
    int upCount,
    int sinceLastInputMs,
    String kind,
  ) =>
      isZh
          ? '上一次页面会话记录到触摸输入：按下 $downCount 次，抬起 $upCount 次，最后一次输入为 ${pointerEventKind(kind)}，距离会话中断约 ${_formatMs(sinceLastInputMs)}。如果你当时点击页面但没有响应，这能区分“页面已收到触摸”还是“Android 没有分发输入”。'
          : 'Previous UI session recorded touch input: $downCount down event(s), $upCount up event(s), last input ${pointerEventKind(kind)}, about ${_formatMs(sinceLastInputMs)} before session interruption. If you tapped while the page did not respond, this helps distinguish whether input reached the page or was blocked by Android.';
  String diagnosticAndroidPreviousInputEvents(
    int downCount,
    int upCount,
    int sinceLastInputMs,
    String kind,
  ) =>
      isZh
          ? '上一次 Android 窗口记录到触摸输入：按下 $downCount 次，抬起 $upCount 次，最后一次输入为 ${pointerEventKind(kind)}，距离会话中断约 ${_formatMs(sinceLastInputMs)}。如果页面输入计数没有同步增长，卡顿更可能发生在 Android 收到输入之后、页面处理或渲染之前。'
          : 'The previous Android window recorded touch input: $downCount down event(s), $upCount up event(s), last input ${pointerEventKind(kind)}, about ${_formatMs(sinceLastInputMs)} before session interruption. If page input counters did not also advance, the freeze is more likely after Android received input and before the page handled or rendered it.';

  String pointerEventKind(String value) => switch (value.toLowerCase()) {
        'down' => isZh ? '按下' : 'down',
        'up' => isZh ? '抬起' : 'up',
        'move' => isZh ? '移动' : 'move',
        'cancel' => isZh ? '取消' : 'cancel',
        _ => unknown,
      };
  String diagnosticAndroidMainThreadStallHistory(
          int count, int lagMs, bool historical) =>
      isZh
          ? 'Android 主线程监控累计保留 $count 次延迟记录，最近一次 ${_formatMs(lagMs)}；${historical ? '最近记录早于本次页面会话' : '无法确认最近记录属于本次页面会话'}。这不能说明当前主线程卡顿。'
          : 'Android main-thread monitoring retains $count delay record(s), latest ${_formatMs(lagMs)}; ${historical ? 'the latest record predates this UI session' : 'the latest record cannot be attributed to this UI session'}. This does not establish a current main-thread stall.';
  String diagnosticAndroidMainThreadStalled(int count, int lagMs) => isZh
      ? 'Android 主线程监控累计记录到 $count 次响应延迟，最近一次属于本次页面会话，至少 ${_formatMs(lagMs)}。需结合时间和堆栈核对原因。'
      : 'Android main-thread monitoring recorded $count response delay(s) in total, latest in this UI session at least ${_formatMs(lagMs)}. Correlate its timing and stack to investigate the cause.';
  String diagnosticAndroidMainThreadTeardownStall(int count, int lagMs) => isZh
      ? 'Android 主线程无响应监控记录到 $count 次卡顿，最近一次持续 ${_formatMs(lagMs)}；发生在页面窗口销毁过程中。如果你刚刚手动关闭应用，这更可能是关闭或切到后台时的卡顿，不能单独证明最初页面无响应的根因。'
      : 'Android main-thread responsiveness monitoring recorded $count stall(s), latest lasting ${_formatMs(lagMs)}, during page-window teardown. If you had just closed or backgrounded the app, this does not by itself prove what caused the original unresponsive page.';
  String diagnosticAndroidMainThreadPending(int lagMs) => isZh
      ? 'Android 主线程无响应监控仍在等待页面恢复，已等待 ${_formatMs(lagMs)}。'
      : 'Android main-thread responsiveness monitoring is still waiting for the page to recover after ${_formatMs(lagMs)}.';
  String diagnosticAndroidProcessExit(String reason, String description) {
    final detail = description.trim();
    final reasonLabel = androidProcessExitReason(reason);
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
          ? 'Android 记录到上一次 App 进程退出：$reasonLabel。'
          : 'Android 记录到上一次 App 进程退出：$reasonLabel。设备还提供了附加描述，原始内容见诊断报告。$vendorStopNote';
    }
    return detail.isEmpty
        ? 'Android recorded the previous app-process exit: $reasonLabel.'
        : 'Android recorded the previous app-process exit: $reasonLabel. The device also provided a technical description, available in exported diagnostics. $vendorStopNote';
  }

  String androidProcessExitReason(String value) =>
      switch (value.toLowerCase()) {
        'exit_self' => isZh ? 'App 自行退出' : 'The app exited itself',
        'signaled' =>
          isZh ? '进程收到系统信号' : 'The process received a system signal',
        'low_memory' => isZh ? '系统内存不足' : 'The system was low on memory',
        'crash' => isZh ? 'App 崩溃' : 'App crash',
        'crash_native' => isZh ? '本机代码崩溃' : 'Native-code crash',
        'anr' => isZh ? 'App 长时间无响应（ANR）' : 'App not responding (ANR)',
        'initialization_failure' =>
          isZh ? 'App 初始化失败' : 'App initialization failure',
        'permission_change' => isZh ? '系统权限变化' : 'System permission changed',
        'excessive_resource_usage' =>
          isZh ? '资源占用过高' : 'Excessive resource use',
        'user_requested' ||
        'user_stopped' =>
          isZh ? '用户或系统请求停止' : 'User or system requested a stop',
        'dependency_died' =>
          isZh ? '依赖的系统进程退出' : 'A dependent system process exited',
        'freezer' =>
          isZh ? '系统冻结后台进程' : 'The system froze the background process',
        'other' => isZh ? '其他系统原因' : 'Another system reason',
        _ => unknown,
      };

  String diagnosticAndroidRuntimeDiagnosticsPartial(int count, String error) {
    final detail = error.isEmpty
        ? ''
        : bridgeError(error).replaceFirst(RegExp(r'[。.]$'), '');
    return isZh
        ? 'Android 运行诊断有 $count 项未采集完成${detail.isEmpty ? '' : '：$detail'}。当前状态仍可导出，但部分设备环境或卡顿证据可能缺失。'
        : 'Android runtime diagnostics did not finish $count item(s)${detail.isEmpty ? '' : ': $detail'}. The current status can still be exported, but some device-environment or freeze evidence may be missing.';
  }

  String get diagnosticFilterSuspectAction =>
      isZh ? '查看报错连接' : 'Review connection errors';
  String get diagnosticExportAction => isZh
      ? '导出诊断日志后继续排查。'
      : 'Export the diagnostics log for further troubleshooting.';
  String get problemDomains => isZh ? '需关注目标' : 'Targets to review';
  String problemDomainChip(
    String host,
    int suspects,
    int failedSamples,
    int active,
  ) {
    final parts = <String>[];
    if (suspects > 0) {
      parts.add(isZh ? '待核对$suspects' : 'review $suspects');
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
  String get selfTestUnavailable => isDesktop
      ? (isZh ? '连接后可以测试候选出口' : 'Connect to test available routes')
      : isZh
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
      ? '这里只验证单条候选出口；不代表浏览器流量、Android VPN 转发或 DNS 已可用。探测会向填写的远程地址发起请求。'
      : 'This checks Mihomo candidate egress only; it does not prove browser, Android VPN routing, TUN, or DNS availability. A probe sends a request to the entered remote endpoint.';
  String get probePaths => isZh ? '探测路径' : 'Probe paths';
  String get probeUrl => isZh ? '探测 URL' : 'Probe URL';
  String get samplesRecorded => isZh ? '已写入样本' : 'Samples recorded';
  String get samplesNotRecorded => isZh ? '未写入样本' : 'Samples not recorded';
  String get startupSelfTestSamplesNotRecorded => isZh
      ? '启动时的候选出口探测未写入样本；点“探测路径”会写入样本并更新缓存。'
      : 'The startup candidate-egress probe did not record samples; tap Probe paths to record samples and update cache.';
  String get routingReloaded => isZh
      ? '运行配置已更新，将用于后续新连接'
      : 'Runtime configuration updated for subsequent connections';
  String get routingReloadNotApplied =>
      isZh ? '运行配置尚未应用' : 'Runtime configuration not yet applied';
  String get runtimeApplyCommitted => isZh
      ? '运行配置变更已提交，正在确认应用状态'
      : 'Runtime change committed; checking apply status';
  String get runtimeApplyStatusTitle =>
      isZh ? '运行配置应用状态' : 'Runtime apply status';
  String get runtimeApplyPending => isZh
      ? '运行配置变更已提交，等待运行中的 VPN 应用'
      : 'Runtime change committed; waiting for the running VPN to apply it';
  String runtimeApplyPendingDetail(String error) {
    if (error.isEmpty) return runtimeApplyPending;
    final detail = statusMessage(error);
    return isZh
        ? '$runtimeApplyPending：$detail'
        : '$runtimeApplyPending: $detail';
  }

  String get runtimeApplyApplied =>
      isZh ? '运行配置变更已应用到运行中的 VPN' : 'Runtime change applied to the running VPN';
  String get runtimeApplyNotRequired => isZh
      ? '运行配置变更已提交；当前 VPN 无需应用'
      : 'Runtime change committed; the current VPN does not require an apply';
  String runtimeApplyFailed(String detail) {
    final safeDetail = detail.isEmpty ? '' : statusMessage(detail);
    return isZh
        ? '运行配置变更已提交，但运行中的 VPN 应用失败${safeDetail.isEmpty ? '' : '：$safeDetail'}'
        : 'Runtime change committed, but the running VPN failed to apply it${safeDetail.isEmpty ? '' : ': $safeDetail'}';
  }

  String runtimeApplyCommittedRefreshFailed(String detail) {
    final safeDetail = detail.isEmpty ? '' : bridgeError(detail);
    return isZh
        ? '运行配置变更已提交，但最新状态刷新失败${safeDetail.isEmpty ? '' : '：$safeDetail'}'
        : 'Runtime change committed, but the latest status refresh failed${safeDetail.isEmpty ? '' : ': $safeDetail'}';
  }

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
  String get suspectConnections => isZh ? '需核对记录' : 'Records to review';
  String get recentSamples => isZh ? '最近样本' : 'Recent samples';
  String get refreshRuntimeData => isZh ? '刷新连接' : 'Refresh connections';
  String get clearRuntimeDiagnostics => isZh ? '清除诊断数据' : 'Clear diagnostics';
  String get clearRuntimeDiagnosticsConfirm => isZh
      ? '将清除当前配置的连接记录、最近样本和诊断路径缓存。后续连接会产生新的诊断记录。'
      : 'This clears connection records, recent samples and cached diagnostic paths for the current profile. New connections will generate new records.';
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
  String get runtimeFilterSuspect => isZh ? '待核对' : 'Needs review';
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
          ? '当前连接已完整读取：$scopedObservations 条连接记录、$scopedSamples 条测试样本。'
          : '当前连接匹配 $scopedObservations 条连接记录、$scopedSamples 条测试样本；'
              '本次只读取了 $returnedObservations/$totalObservations 条连接记录和'
              '$returnedSamples/$totalSamples 条样本，筛选结果不代表未读取的数据。';
    }
    return exact
        ? 'Current connection fully loaded: $scopedObservations connection records and '
            '$scopedSamples test samples.'
        : 'Current connection matches $scopedObservations connection records and '
            '$scopedSamples test samples. This request loaded '
            '$returnedObservations/$totalObservations connection records and '
            '$returnedSamples/$totalSamples samples; filters do not represent unloaded data.';
  }

  String runtimeChangeLoadedCoverage(
    int returned,
    int total, {
    required bool exact,
    required bool retentionSaturated,
  }) {
    if (isZh) {
      final scope = exact ? '当前配置的保留变更已全部读取' : '当前只显示最近一部分变更';
      final retention = retentionSaturated ? '；记录空间已满，更早变更可能已被移除' : '';
      return '$scope：$returned/$total$retention。';
    }
    final scope = exact
        ? 'All retained changes for the current profile are loaded'
        : 'Only a recent subset of changes is shown';
    final retention = retentionSaturated
        ? '; record storage is full and older changes may have been removed'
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
          ? '当前没有可确认的 VPN 会话；已隐藏 $observations 条历史连接和 $samples 条历史样本，避免误当成本次结果。'
          : 'No current VPN session can be confirmed; $observations historical '
              'connections and $samples historical samples are hidden.';
    }
    return isZh
        ? '另有 $observations 条连接和 $samples 条样本与当前会话或已应用配置不完全一致，已排除。'
        : '$observations connections and $samples samples did not exactly '
            'match the current VPN session or applied configuration and were excluded.';
  }

  String get domainInsightTitle => isZh ? '访问问题摘要' : 'Access issue summary';
  String get domainActivityTitle => isZh ? '访问记录摘要' : 'Access activity summary';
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
      ? '这个域名仍有活跃连接。连接保持打开是正常现象。'
      : 'This domain has active connections. Connections can stay open during normal use.';
  String get domainInsightSuspectTraffic => isZh
      ? '部分连接报告了错误。请查看具体原因，并结合路径探测判断。'
      : 'Some connections reported errors. Check the reported reasons and path probe results.';
  String get domainInsightFailedSamples => isZh
      ? '有连接尝试失败，暂未记录到成功样本。请核对当时使用的线路。'
      : 'Some attempts failed. No successful samples were recorded. Check the paths used for those attempts.';
  String domainInsightCachedFailedPath(String path) => isZh
      ? '路径学习记录曾选择 $path，但该路径最近有失败记录，建议清除学习记录或调整规则。'
      : 'Path learning previously selected $path, but that path has recent failures. Clear the learning record or adjust the rule.';
  String get domainInsightReachableElsewhere => isZh
      ? '已有成功路径记录。若浏览器仍失败，通常是浏览器实际命中的路径和成功路径不同，或静态 YAML 规则优先级不符合预期。'
      : 'A successful path exists. If the browser still fails, it may be using a different path than the successful one, or the YAML rule priority is not what you expect.';
  String get domainInsightNoClearFailure => isZh
      ? '没有看到明确失败。如访问受阻，可刷新记录或对该 URL 执行路径探测。'
      : 'No clear failure was observed. If access is affected, refresh the records or run a path probe for this URL.';
  String get domainInsightOverrideDisabled => isZh
      ? 'NetPilot 选路已关闭：手工规则和自动选路方案不会改变当前 YAML 路由。'
      : 'NetPilot routing is off: manual rules and RoutePlan do not change the active YAML routing.';
  String domainInsightProbeEvidence(int ok, int failed) =>
      isZh ? '路径探测：$ok 条成功，$failed 条失败' : 'Path probe: $ok ok, $failed failed';
  String domainInsightActiveEvidence(int count) =>
      isZh ? '活跃连接：$count 条' : 'Active connections: $count';
  String domainInsightActualRoute(Iterable<String> parts) {
    final route = parts.join(' → ');
    return isZh ? '实际连接证据：$route' : 'Actual connection evidence: $route';
  }

  String domainInsightFixedPathBoundary(String path) => isZh
      ? '固定路径锁定到 YAML 出口 $path；如果它是代理组，组内仍按 YAML 自身策略选择实际节点，NetPilot 不会改选其他出口。'
      : 'The fixed path is locked to YAML outbound $path. If it is a proxy group, YAML still selects the concrete node inside that group; NetPilot does not switch to another outbound.';

  String domainInsightFailedSample(String path, String reason) => isZh
      ? '失败样本：$path${reason.isEmpty ? '' : '，$reason'}'
      : 'Failed sample: $path${reason.isEmpty ? '' : ', $reason'}';
  String domainInsightCachePath(String path, String reason) => isZh
      ? '缓存选择：$path${reason.isEmpty ? '' : '，$reason'}'
      : 'Cache selected: $path${reason.isEmpty ? '' : ', $reason'}';
  String get noFilteredRuntimeData =>
      isZh ? '没有匹配的运行观察或样本。' : 'No matching runtime observations or samples.';
  String get noRuntimeObservations => isDesktop
      ? (isZh
          ? '暂无连接记录。让应用通过 NetPilot 联网后刷新。'
          : 'No records yet. Use NetPilot for a request, then refresh.')
      : isZh
          ? '暂无运行观察。启动 VPN 后会记录连接结果。'
          : 'No runtime observations yet. Start the VPN to record connection results.';
  String get traffic => isZh ? '流量' : 'Traffic';
  String get uploadTraffic => isZh ? '上行' : 'Upload';
  String get downloadTraffic => isZh ? '下行' : 'Download';
  String get trafficAssessment => isZh ? '判定' : 'Assessment';
  String runtimeUploadOnlyAssessment({
    required bool active,
    required bool suspect,
    required String network,
  }) =>
      active
          ? (isZh
              ? '连接仍在进行，暂未收到下行，不能据此判定失败。'
              : 'The connection is still active. No download has arrived yet, so this alone does not prove failure.')
          : network.toLowerCase() == 'udp'
              ? (isZh
                  ? 'UDP 连接已关闭且没有下行；UDP 允许单向报文，也可能是并发竞速，不能仅凭字节方向判定失败。'
                  : 'The UDP connection closed without download. UDP permits one-way datagrams and raced attempts, so byte direction alone does not prove failure.')
              : suspect
                  ? (isZh
                      ? '此连接报告了错误。仅凭上行流量无法判断访问结果，请查看具体原因。'
                      : 'This connection reported an error. Check the recorded reason. Uploads alone cannot establish the outcome.')
                  : network.isEmpty
                      ? (isZh
                          ? '连接已关闭且没有下行，但本条记录没有传输协议信息；不能据此判断 TCP 失败或 UDP 异常。'
                          : 'The connection closed without download, but its transport was not recorded. This does not establish either a TCP failure or a UDP fault.')
                      : (isZh
                          ? '连接关闭前仅见上行。单向上报、请求取消或并发连接都可能出现这种情况。'
                          : 'Only uploads were observed before close. One-way reporting, cancelled requests and parallel connections can all produce this pattern.');
  String runtimeReturnedTrafficSummary({
    required int classified,
    required int sourceTotal,
    required int uploadOnly,
    required int activeUploadOnly,
    required int closedUploadOnly,
    required int downloadOnly,
    required int bidirectional,
    required int noTraffic,
    required int tcp,
    required int udp,
    required int unknownTransport,
  }) =>
      isZh
          ? '已返回 $classified/$sourceTotal 条连接。传输协议：TCP $tcp 条、UDP $udp 条、未记录 $unknownTransport 条。'
              '流量形态：仅上行 $uploadOnly 条（进行中 $activeUploadOnly、已关闭 $closedUploadOnly），'
              '仅下行 $downloadOnly 条、双向 $bidirectional 条、无流量 $noTraffic 条。'
              '进行中仅上行不能判定失败；已关闭记录也必须结合协议和明确失败证据判断。'
          : 'Returned $classified/$sourceTotal connections. Transport: $tcp TCP, $udp UDP, '
              '$unknownTransport not recorded. Traffic shape: $uploadOnly upload-only '
              '($activeUploadOnly active, $closedUploadOnly closed), $downloadOnly download-only, '
              '$bidirectional bidirectional, and $noTraffic with no traffic. Upload-only does not prove failure by itself; '
              'closed records still require transport and explicit failure evidence.';
  String get connectionState => isZh ? '状态' : 'State';
  String get transportProtocol => isZh ? '传输协议' : 'Transport';
  String runtimeTransportProtocol(String network) {
    switch (network.toLowerCase()) {
      case 'tcp':
        return 'TCP';
      case 'udp':
        return 'UDP';
      default:
        return isZh ? '未记录' : 'Not recorded';
    }
  }

  String runtimeConnectionState(String state) {
    switch (state) {
      case 'new':
        return isZh ? '新建' : 'New';
      case 'active':
        return isZh ? '传输中' : 'Active';
      case 'closed':
        return isZh ? '已关闭' : 'Closed';
      default:
        return unknown;
    }
  }

  String get destination => isZh ? '目标' : 'Destination';
  String get runtimeHost => isZh ? '主机' : 'Host';
  String get matchedRule => isZh ? '匹配规则' : 'Matched rule';
  String get routingExplanationEvidenceBoundary => isZh
      ? '规则层级是配置预估；下方“匹配规则、出口、连接链路”来自实际连接时，才属于运行证据。'
      : 'The rule layer is a configuration estimate. Matched rule, outbound, and connection-chain fields are runtime evidence only when they come from an actual connection.';
  String get outbound => isZh ? '出口' : 'Outbound';
  String get outboundType => isZh ? '出口类型' : 'Outbound type';
  String get connectionChain => isZh ? '连接链路' : 'Connection chain';
  String get reason => isZh ? '原因' : 'Reason';
  String get observedAt => isZh ? '观察时间' : 'Observed';
  String get vpnRequired => isDesktop
      ? (isZh ? '连接后可用' : 'Available when connected')
      : isZh
          ? '启动 VPN 后可用'
          : 'Available after VPN starts';
  String get compiledConfigHash =>
      isZh ? '当前运行配置指纹' : 'Current runtime configuration fingerprint';
  String get previewArtifactHash =>
      isZh ? '预览配置指纹' : 'Preview configuration fingerprint';
  String get lastCompile => isZh ? '最近编译' : 'Last compile';
  String get lastCompileError => isZh ? '最近编译错误' : 'Last compile error';
  String get executionPreview => isZh ? '运行方式预览' : 'Runtime behavior preview';
  String get tunExecutionMode =>
      isZh ? '系统 VPN 接口由谁创建' : 'System VPN interface owner';
  String get hostExternalFdTun => isZh
      ? 'Android 创建并交给代理内核'
      : 'Created by Android and passed to the proxy engine';
  String get mihomoConfigTun =>
      isZh ? '代理内核是否另建 VPN 接口' : 'Proxy engine creates another VPN interface';
  String get hostAutoRoute =>
      isZh ? 'Android 自动接管流量' : 'Android captures traffic automatically';
  String get hostStrictRoute =>
      isZh ? 'Android 严格路由' : 'Android strict routing';
  String get mihomoAutoRoute =>
      isZh ? '代理内核是否再次接管路由' : 'Proxy engine captures routes again';
  String get mihomoStrictRoute =>
      isZh ? '代理内核严格路由' : 'Proxy engine strict routing';
  String get mihomoAutoDetectInterface => isZh
      ? '代理内核自动选择出口网卡'
      : 'Proxy engine auto-selects the outbound interface';
  String get tunStackAndMtu => isZh ? 'VPN 网络栈 / MTU' : 'VPN stack / MTU';
  String tunStackAndMtuValue(String stack, int mtu) {
    final stackLabel = switch (stack.toLowerCase()) {
      'system' => isZh ? '系统网络栈' : 'System stack',
      'gvisor' => 'gVisor',
      'mixed' => isZh ? '混合网络栈' : 'Mixed stack',
      _ => unknown,
    };
    return isZh ? '$stackLabel / $mtu 字节' : '$stackLabel / $mtu bytes';
  }

  String get dnsHijack => isZh ? 'DNS 请求接管' : 'DNS request capture';
  String get firstMatchRuleTarget =>
      isZh ? '其余流量出口（MATCH）' : 'Remaining traffic outbound (MATCH)';
  String get routeRuleCount => isZh ? '路由规则' : 'Route rules';
  String get previewArtifactConfig => isZh
      ? '生成的运行配置（技术预览）'
      : 'Generated runtime configuration (technical preview)';
  String get runtimeRulesApplied => isZh
      ? '运行配置中的 NetPilot 规则'
      : 'NetPilot rules in the runtime configuration';
  String get importedProfile => isZh ? '已导入配置' : 'Imported profile';
  String get rawProfile => isZh ? '原始配置' : 'Raw profile';
  String get profileWarnings => isZh ? '导入提示' : 'Import warnings';
  String get compileWarnings => isZh ? '编译提示' : 'Compile warnings';
  String get previewWarnings => isZh ? '预览提示' : 'Preview warnings';
  String profileWarning(String value) {
    final warning = value.trim();
    if (warning.startsWith('owner-rule-locations-v1:')) {
      return importVpnBlockedTitle;
    }
    switch (warning) {
      case 'dns-outbound-reference':
        return isZh
            ? '请检查 DNS 地址中 # 后的名称。策略组改名后，这里也要同步修改。网卡名可保留。'
            : 'Check the name after # in DNS addresses. If you renamed a proxy group, update it here too. Interface names can stay.';
      case 'owner-rule-process-lookup-disabled':
        return isZh
            ? '该配置的 find-process-mode 关闭了应用归属查询。'
            : 'The profile disables application owner lookup through find-process-mode.';
      case 'no proxies found':
        return isZh
            ? '未找到代理节点；仅直连配置仍可能可用。'
            : 'No proxy nodes were found; a direct-only profile may still work.';
      case 'no proxy-groups found':
        return isZh
            ? '未找到代理组；引用代理组的规则将无法使用。'
            : 'No proxy groups were found; rules that reference a group cannot work.';
      case 'no rules found':
        return isZh
            ? '未找到静态规则；流量将依赖配置的默认处理方式。'
            : 'No static rules were found; traffic will use the profile\'s default handling.';
      case 'profile contains PROCESS/UID routing rules or referenced classical rules that Core cannot audit; tunnel startup requires Host connection-owner resolution':
        return isZh
            ? '配置包含按进程、应用 UID 或外部经典规则集匹配的规则；启动时必须由 Android 确认连接所属应用，确认失败时不会继续启动。'
            : 'The profile contains process, app-UID, or referenced classical rules. Android must resolve connection ownership at startup; startup will not continue if that check fails.';
    }
    final unsupportedType = RegExp(
      r'''unsupported type ["']?([^"'\s]+)''',
    ).firstMatch(warning);
    if (unsupportedType != null) {
      final type = unsupportedType.group(1)!;
      return isZh
          ? '配置包含当前版本不支持的节点类型“$type”；该节点不会参与运行。'
          : 'The profile contains unsupported node type “$type”; that node will not be used.';
    }
    return isZh ? '配置检查提示：$warning' : 'Configuration check: $warning';
  }

  String get nodeList => isZh ? '节点列表' : 'Node list';
  String get nodeListBody => isZh
      ? '地址指纹用于区分同名节点；这里不显示真实服务器地址。'
      : 'The endpoint fingerprint distinguishes nodes with the same name; the real server address is not shown here.';
  String nodeTechnicalSummary(String type, String endpointFingerprint) => isZh
      ? '协议：$type · 地址指纹：$endpointFingerprint'
      : 'Protocol: $type · Endpoint fingerprint: $endpointFingerprint';
  String get staticRuleList => isZh ? '静态规则列表' : 'Static rule list';
  String staticRuleMatchSummary(String matchValue, String outbound) => isZh
      ? '匹配内容：$matchValue · 出口：$outbound'
      : 'Match value: $matchValue · Outbound: $outbound';
  String staticRuleFallbackSummary(String outbound) =>
      isZh ? '默认出口：$outbound' : 'Default outbound: $outbound';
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
        return isZh ? '$seconds 秒' : '${seconds}s';
    }
  }

  String suspectThresholdLabel(int count) {
    return isZh ? '$count 次' : '$count times';
  }

  String probeTimeoutLabel(int milliseconds) {
    if (milliseconds >= 1000) {
      final seconds = milliseconds ~/ 1000;
      return isZh ? '$seconds 秒' : '${seconds}s';
    }
    return isZh ? '$milliseconds 毫秒' : '${milliseconds}ms';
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
        return isZh
            ? '错误：仅记录失败或待核对连接'
            : 'Error: failed connections or records needing review only';
      default:
        return unknown;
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

  String ruleDistributionLabel(String kind) {
    final zh = isZh;
    return switch (kind) {
      '' => zh ? '其他' : 'Other',
      'DOMAIN' => zh ? '精确域名' : 'Exact domain',
      'DOMAIN-SUFFIX' => zh ? '域名后缀' : 'Domain suffix',
      'DOMAIN-KEYWORD' => zh ? '域名关键词' : 'Domain keyword',
      'DOMAIN-REGEX' => zh ? '域名正则' : 'Domain regex',
      'DOMAIN-WILDCARD' => zh ? '通配域名' : 'Wildcard domain',
      'IP-CIDR' => zh ? 'IP 网段' : 'IP range',
      'IP-SUFFIX' => zh ? 'IP 后缀' : 'IP suffix',
      'IP-ASN' => zh ? '自治系统' : 'Autonomous system',
      'GEOIP' => zh ? 'IP 地区' : 'IP region',
      'GEOSITE' => zh ? '站点分类' : 'Site category',
      'GEOIP/SITE' => zh ? '地理规则' : 'Geographic rules',
      'SRC-GEOIP' => zh ? '来源 IP 地区' : 'Source IP region',
      'SRC-IP-ASN' => zh ? '来源自治系统' : 'Source autonomous system',
      'SRC-IP-SUFFIX' => zh ? '来源 IP 后缀' : 'Source IP suffix',
      'FINAL' => zh ? '其余流量' : 'Remaining traffic',
      'PROCESS-NAME' => zh ? '进程名称' : 'Process name',
      'PROCESS-PATH' => zh ? '进程路径' : 'Process path',
      'PROCESS-NAME-REGEX' => zh ? '进程名称正则' : 'Process name regex',
      'PROCESS-PATH-REGEX' => zh ? '进程路径正则' : 'Process path regex',
      'PROCESS-NAME-WILDCARD' => zh ? '通配进程名称' : 'Wildcard process name',
      'PROCESS-PATH-WILDCARD' => zh ? '通配进程路径' : 'Wildcard process path',
      'SRC-IP-CIDR' => zh ? '来源 IP 网段' : 'Source IP range',
      'DST-PORT' => zh ? '目标端口' : 'Destination port',
      'SRC-PORT' => zh ? '来源端口' : 'Source port',
      'NETWORK' => zh ? '网络协议' : 'Network protocol',
      'DSCP' => zh ? '差分服务代码点' : 'Differentiated services code point',
      'UID' => zh ? '用户标识' : 'User ID',
      'IN-PORT' => zh ? '入站端口' : 'Inbound port',
      'IN-TYPE' => zh ? '入站类型' : 'Inbound type',
      'IN-USER' => zh ? '入站用户' : 'Inbound user',
      'IN-NAME' => zh ? '入站名称' : 'Inbound name',
      'REMATCH-NAME' => zh ? '重新匹配名称' : 'Rematch name',
      'AND' => zh ? '全部条件匹配' : 'All conditions',
      'OR' => zh ? '任一条件匹配' : 'Any condition',
      'NOT' => zh ? '反向匹配' : 'Negated condition',
      'SUB-RULE' => zh ? '子规则' : 'Subrule',
      'RULE-SET' => zh ? '规则集' : 'Rule set',
      'RULE' => zh ? '未标明类型' : 'Unspecified type',
      _ => zh ? '规则类型（$kind）' : kind,
    };
  }

  String matchKindLabel(String value) {
    final kind = value.trim().toUpperCase();
    return switch (kind) {
      '' => unknown,
      'IP-CIDR' => 'IP CIDR',
      'IP-CIDR6' => 'IPv6 CIDR',
      'MATCH' => isZh ? '其余流量（MATCH）' : 'Remaining traffic (MATCH)',
      _ => ruleDistributionLabel(kind),
    };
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
        return isZh ? '均衡' : 'Balanced';
      default:
        return unknown;
    }
  }

  String get connectionSampling => isZh ? '新连接取样' : 'New connection sample';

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
      case 'only_eligible_path':
        return isZh
            ? '只有一条候选路径符合当前条件'
            : 'Only one candidate path is currently eligible';
      case 'fixed_path':
        return isZh ? '由固定路径规则指定' : 'Selected by a fixed-path rule';
      case 'interaction_history_preferred':
        return isZh
            ? '在当前网络下，这个目标之前多次通过这条线路更快收到响应。'
            : 'This route repeatedly responded faster for this destination on the current network.';
      case 'post_hello_reply_preferred':
        return isZh
            ? '之前的线路多次在握手后长时间等待，暂时优先使用有后续回包的线路。'
            : 'After repeated waits following the handshake, NetPilot temporarily favors the route that returned more data.';
      case 'short_connection_exploration':
        return isZh
            ? '用新连接比较已授权线路，暂不能判断哪条更快。'
            : 'New connections help compare authorized routes. It’s too early to tell which is faster.';
      case 'highest_weighted_score':
        return isZh ? '当前综合评分最高' : 'Highest current weighted score';
      case 'preference_tie_break':
        return isZh ? '评分相同时按路径偏好选择' : 'Preference order broke a score tie';
      case 'previous_plan_hysteresis':
        return isZh ? '保留上一方案，避免频繁切换' : 'Kept the previous plan to avoid churn';
      case 'original_rule_preferred':
        return isZh ? '优先使用原规则路径' : 'Preferred the original rule path';
      case 'transfer_trial_collecting':
        return isZh
            ? '保持当前路径，等待下载比较完成'
            : 'Keeping the current path while transfer comparison completes';
      case 'transfer_baseline_collecting':
        return isZh
            ? '记录这条线路的下载速度，供后续比较'
            : 'Measuring download speed on this path for comparison';
      case 'transfer_trial_ended':
        return isZh
            ? '试用已结束，继续使用原有路径'
            : 'Trial ended; keeping the established transfer path';
      case 'transfer_consistency_preferred':
        return isZh
            ? '多次采样的下载中位速率更高'
            : 'Higher median download rate across repeated samples';
      case 'transfer_baseline_retained':
        return isZh
            ? '未证实下载更快，保持现有路径'
            : 'No confirmed transfer improvement; keeping the established path';
      case 'target_transfer_preferred':
        return isZh
            ? '根据这个目标的持续传输表现选择路径'
            : 'Selected using sustained transfer observations for this target';
      default:
        return isZh
            ? '未分类原因（原始详情见诊断报告）'
            : 'Unclassified reason (see exported diagnostics for the original value)';
    }
  }

  String runtimeChangeSummary(String value) {
    final summary = value.trim();
    RegExpMatch? match;

    match = RegExp(r'^selected_path=(.*?) strategy=(\S+) samples=(\d+)$')
        .firstMatch(summary);
    if (match != null) {
      final path = match.group(1)!;
      final selectedStrategy = strategy(match.group(2)!);
      final samples = match.group(3)!;
      return isZh
          ? '根据 $samples 条样本选择 $path；策略：$selectedStrategy'
          : 'Selected $path from $samples samples; strategy: $selectedStrategy';
    }

    match = RegExp(r'^removed_path=(.*)$').firstMatch(summary);
    if (match != null) {
      return isZh
          ? '移除了 ${match.group(1)!} 的学习结果'
          : 'Removed the learned result for ${match.group(1)!}';
    }

    match = RegExp(r'^expired_path=(.*)$').firstMatch(summary);
    if (match != null) {
      return isZh
          ? '${match.group(1)!} 的学习结果已过期'
          : 'The learned result for ${match.group(1)!} expired';
    }

    match = RegExp(
      r'^enabled=(true|false) strategy=(\S+) candidates=(\d+) log_level=(\S+) ttl=(\d+)s$',
    ).firstMatch(summary);
    if (match != null) {
      final enabledLabel = match.group(1) == 'true' ? enabled : disabled;
      final selectedStrategy = strategy(match.group(2)!);
      final candidates = match.group(3)!;
      final logLevel = runtimeLogLevelLabel(match.group(4)!);
      final ttl = cacheTtlLabel(int.parse(match.group(5)!));
      return isZh
          ? '$enabledLabel；$selectedStrategy；$candidates 条候选路径；$logLevel；有效期 $ttl'
          : '$enabledLabel; $selectedStrategy; $candidates candidate paths; $logLevel; valid for $ttl';
    }

    match = RegExp(
      r'^enabled=(true|false) match=(.*?) paths=(\d+) mode=(\S+) strategy=(\S+)$',
    ).firstMatch(summary);
    if (match != null) {
      final enabledLabel = match.group(1) == 'true' ? enabled : disabled;
      final ruleMatch = match.group(2)!;
      final paths = match.group(3)!;
      final mode = match.group(4) == 'fixed_path'
          ? (isZh ? '固定路径' : 'fixed path')
          : (isZh ? '候选路径' : 'candidate paths');
      final selectedStrategy = strategy(match.group(5)!);
      return isZh
          ? '$enabledLabel；匹配 $ruleMatch；$paths 条$mode；$selectedStrategy'
          : '$enabledLabel; matches $ruleMatch; $paths $mode; $selectedStrategy';
    }

    match = RegExp(r'^removed_caches=(\d+) removed_samples=(\d+)$')
        .firstMatch(summary);
    if (match != null) {
      return isZh
          ? '清除了 ${match.group(1)!} 条路径学习和 ${match.group(2)!} 条测试样本'
          : 'Cleared ${match.group(1)!} learned routes and ${match.group(2)!} test samples';
    }

    match =
        RegExp(r'^restored_path=(.*?) source_change=.*$').firstMatch(summary);
    if (match != null) {
      return isZh
          ? '恢复了 ${match.group(1)!} 的路径学习'
          : 'Restored learned routing for ${match.group(1)!}';
    }

    match = RegExp(
      r'^removed_observations=(\d+) removed_samples=(\d+) removed_caches=(\d+)$',
    ).firstMatch(summary);
    if (match != null) {
      return isZh
          ? '清除了 ${match.group(1)!} 条连接记录、${match.group(2)!} 条测试样本和 ${match.group(3)!} 条路径学习'
          : 'Cleared ${match.group(1)!} connection records, ${match.group(2)!} test samples, and ${match.group(3)!} learned routes';
    }

    return isZh
        ? '详细变更可在诊断报告中查看'
        : 'Detailed changes are available in the exported diagnostics';
  }

  String relativeExpiry(int unixSeconds, {DateTime? now}) {
    final nowSeconds = (now ?? DateTime.now()).millisecondsSinceEpoch ~/ 1000;
    final remaining = unixSeconds - nowSeconds;
    if (remaining <= 0) {
      return expired;
    }
    if (remaining < 3600) {
      final minutes = (remaining / 60).ceil();
      return isZh ? '$minutes 分钟' : '$minutes min';
    }
    if (remaining < 86400) {
      final hours = (remaining / 3600).ceil();
      return isZh ? '$hours 小时' : '$hours hr';
    }
    final days = (remaining / 86400).ceil();
    return isZh ? '$days 天' : '$days days';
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
        return unknown;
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
        return unknown;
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
        return unknown;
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
        return isZh ? '无可用恢复说明' : 'No recovery guidance available';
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
        return unknown;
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
        return unknown;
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
        return isZh
            ? '路径探测未完成。导出诊断可查看原始原因。'
            : 'The path probe did not finish; the original cause is available in the exported diagnostics';
    }
  }

  String runtimeFailureReason(String value) {
    final normalized = _stripErrorPrefix(value).toLowerCase();
    switch (normalized) {
      case 'closed without downstream traffic':
      case 'closed_without_downstream_traffic':
        return isZh
            ? '连接关闭前仅见上行，不等同于确定失败'
            : 'Only uploads were observed before close. The outcome is uncertain.';
      case 'active_without_downstream_traffic':
      case 'sustained_without_downstream_traffic':
      case 'zero_download_stall':
      case 'zero_download_stall_fallback_recorded':
        return isZh
            ? '采样时仅见上行，访问结果未知'
            : 'Only uploads were observed at sampling time. The outcome is unknown.';
      case 'canceled':
      case 'cancelled':
      case 'cancelled_before_admission':
      case 'context canceled':
      case 'context cancelled':
        return isZh ? '已取消，访问结果未知' : 'Cancelled. The outcome is unknown.';
      case 'inactive':
      case 'vpn_inactive':
      case 'capacity_unavailable':
      case 'native_unavailable':
      case 'invalid_native_result':
        return isZh ? '未获取到有效结果' : 'No valid result was available.';
      case 'pre-connect candidate failed before winner':
        return isZh
            ? '并发尝试中的这条候选路径未胜出；其他路径可能已经成功'
            : 'This candidate lost a concurrent connection race; another path may have succeeded';
      case 'connection refused':
        return isZh ? '连接被拒绝' : 'The connection was refused';
      case 'tcp_response_timeout':
        return isZh
            ? '等待 TLS 首次响应超时'
            : 'Timed out waiting for the first TLS response';
      case 'quic_initial_timeout':
        return isZh
            ? '等待 QUIC 首次响应超时'
            : 'Timed out waiting for the first QUIC response';
      case 'deadline exceeded':
      case 'timeout':
        return isZh ? '连接或探测超时' : 'Connection or probe timed out';
      case '':
        return unknown;
      default:
        return isZh
            ? '未分类失败（原始详情见诊断报告）'
            : 'Unclassified failure (see exported diagnostics for the original value)';
    }
  }

  String get operationFailedWithDiagnostics => isZh
      ? '操作未完成，NetPilot 未将其视为成功。请重试；若仍失败，请导出诊断日志。'
      : 'The operation did not finish, and NetPilot did not treat it as successful. Retry; if it still fails, export diagnostics.';
  String get profileFilePickerUnavailable => isZh
      ? '暂时无法打开系统文件选择器。请回到 NetPilot 后重试。'
      : 'The system file picker could not open. Return to NetPilot and try again.';
  String get profileFilePickerTimedOut => isZh
      ? '等待选择文件超时。请重新选择文件。'
      : 'Timed out waiting for a file. Please select the file again.';
  String get profileFilePickerExpired => isZh
      ? '本次文件选择已过期。请重新选择文件。'
      : 'This file selection expired. Please select the file again.';
  String get profileFileTypeUnsupported => isZh
      ? '仅支持 .yaml 或 .yml 配置文件。'
      : 'Only .yaml or .yml profile files are supported.';
  String get profileFileSourceInvalid => isZh
      ? '请选择包含 UTF-8 YAML 文本的配置文件。'
      : 'Choose a profile file containing UTF-8 YAML text.';
  String get profileFilePermissionDenied => isZh
      ? 'Android 拒绝读取所选文件。请在系统「文件」里重新选择。'
      : 'Android denied access to the selected file. Select it again in the system file picker.';
  String get profileFileReadFailed => isZh
      ? '无法读取所选文件。请确认文件可以打开，再重新选择。'
      : 'Could not read the selected file. Check that it opens, then select it again.';
  String get profileFileReadTimedOut => isZh
      ? '读取文件超时。请先下载到手机，再从本机导入。'
      : 'Reading the file timed out. Download it to your phone, then import the local copy.';
  String get profileFileTooLarge => isZh
      ? '所选文件超过 4 MiB，无法读取。YAML 配置最多 1 MiB；NetPilot 配置备份请使用“从备份恢复”，最多 4 MiB。当前配置未更改。'
      : 'The selected file exceeds 4 MiB and cannot be read. YAML configurations are limited to 1 MiB. Use “Restore backup” for NetPilot configuration backups, up to 4 MiB. The current configuration is unchanged.';
  String get profileBackupFileTooLarge => isZh
      ? '所选备份超过 4 MiB，无法读取。请选择不超过 4 MiB 的 NetPilot 配置备份；当前配置未更改。'
      : 'The selected backup exceeds 4 MiB and cannot be read. Select a NetPilot configuration backup no larger than 4 MiB; the current configuration is unchanged.';
  String get tunnelStatusReadWarning => isZh
      ? '连接状态暂时未读到，不代表操作失败。当前显示的是上次已确认状态；请刷新确认，启动请求仍会按原回执恢复。'
      : 'Connection status could not be read yet; this does not mean the operation failed. The last confirmed state is shown. Refresh to confirm; any pending start will recover its original receipt.';
  String get runtimeTelemetryDegraded => isZh
      ? '诊断记录或选路依据可能不完整，请刷新。'
      : 'Diagnostics or routing evidence may be incomplete. Refresh to check again.';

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
        return isZh
            ? '无法确认当前配置，请重新选择配置后再试。'
            : 'The current profile could not be identified. Select it again and retry.';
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
            ? '本机代理控制服务当前不可用，请确认 VPN 已启动并完成初始化。'
            : 'The local proxy control service is unavailable. Check that the VPN has started and finished initializing.';
      case 'profile content or profile_id is required':
        return isZh
            ? '无法确认要使用的配置内容，请重新选择或导入配置。'
            : 'The profile content could not be identified. Select or import the profile again.';
      case 'runtime apply outcome has invalid state-version metadata':
      case 'not-required artifact apply snapshot is inconsistent':
      case 'pending artifact apply snapshot is inconsistent':
      case 'applied artifact snapshot is inconsistent':
      case 'failed artifact apply snapshot is inconsistent':
      case 'desired artifact does not identify the target state version':
      case 'applied artifact does not identify the applied state version':
        return tunnelStateSyncFailed;
      default:
        if (value.contains('parse clash yaml:')) {
          final parseDetail = value
              .substring(value.indexOf('parse clash yaml:') +
                  'parse clash yaml:'.length)
              .trim();
          if (parseDetail.contains('empty document')) {
            return isZh ? 'YAML 文件没有内容。' : 'The YAML file is empty.';
          }
          if (parseDetail.contains('document exceeds') &&
              parseDetail.contains('byte limit')) {
            return isZh
                ? 'YAML 文件超过 4 MB，当前版本无法导入。'
                : 'The YAML file is larger than 4 MB and cannot be imported by this version.';
          }
          if (parseDetail.contains('not valid UTF-8')) {
            return isZh
                ? 'YAML 文件不是有效的 UTF-8 文本，请转换编码后重试。'
                : 'The YAML file is not valid UTF-8 text. Convert its encoding and try again.';
          }
          if (parseDetail.contains('multiple documents') ||
              parseDetail.contains('trailing document')) {
            return isZh
                ? '一个文件中包含多份 YAML 文档；当前只支持单份配置。'
                : 'The file contains multiple YAML documents; only one profile per file is supported.';
          }
          if (parseDetail.contains('document root must be a mapping')) {
            return isZh
                ? 'YAML 顶层必须是“键: 值”形式的配置对象。'
                : 'The YAML root must be a key-value configuration object.';
          }
          final duplicate = RegExp(r'mapping contains duplicate key "([^"]+)"')
              .firstMatch(parseDetail);
          if (duplicate != null) {
            return isZh
                ? 'YAML 中重复定义了键“${duplicate.group(1)}”，请只保留一处。'
                : 'The YAML key “${duplicate.group(1)}” is defined more than once; keep only one definition.';
          }
          if (parseDetail.contains('unresolved alias') ||
              parseDetail.contains('recursive alias') ||
              parseDetail.contains('alias expansion')) {
            return isZh
                ? 'YAML 中的锚点或别名无法安全展开，请检查引用关系。'
                : 'A YAML anchor or alias could not be expanded safely. Check its references.';
          }
          if (parseDetail.contains('nesting exceeds') ||
              parseDetail.contains('node limit') ||
              parseDetail.contains('item limit') ||
              parseDetail.contains('scalar exceeds')) {
            return isZh
                ? 'YAML 结构过深或内容规模超过当前安全限制，请精简后重试。'
                : 'The YAML is too deeply nested or exceeds current safety limits. Reduce it and try again.';
          }
          final line = RegExp(r'line (\d+)').firstMatch(parseDetail)?.group(1);
          return isZh
              ? 'YAML${line == null ? '' : ' 第 $line 行'}格式错误，请检查缩进、冒号和列表符号。'
              : 'The YAML${line == null ? '' : ' near line $line'} is malformed. Check indentation, colons, and list markers.';
        }
        if (value.startsWith('open app settings failed:')) {
          return isZh
              ? '无法打开 Android 应用设置，请从系统设置中手动找到 NetPilot。原始原因可在诊断报告中查看。'
              : 'Android app settings could not be opened. Find NetPilot manually in system settings; the original cause is available in exported diagnostics.';
        }
        if (value.startsWith('vpn permission request failed:')) {
          return isZh
              ? '无法打开 Android VPN 授权弹窗。请重试；若仍失败，请从系统设置检查 VPN 权限。'
              : 'The Android VPN authorization dialog could not be opened. Retry; if it still fails, check VPN permission in system settings.';
        }
        if (value.startsWith('bridge request timed out:')) {
          return isZh
              ? '本机操作等待超时，页面已恢复可操作；NetPilot 未将该操作视为成功。请重试，若仍失败请导出诊断日志。'
              : 'The local operation timed out and the page is interactive again. NetPilot did not treat it as successful. Retry, then export diagnostics if it persists.';
        }
        return operationFailedWithDiagnostics;
    }
  }

  String statusMessage(String value) {
    if (value.startsWith('event: ') ||
        value.startsWith('metric: ') ||
        value.startsWith('probe: ') ||
        value.startsWith('runtime catalog: ')) {
      final detail = _monitorFailureDetail(runtimeMonitorFailureKind(value));
      if (detail == null) return runtimeTelemetryDegraded;
      return isZh
          ? '$detail$runtimeTelemetryDegraded'
          : '${detail[0].toUpperCase()}${detail.substring(1)} $runtimeTelemetryDegraded';
    }
    if (value ==
            'runtime planning snapshot did not cover the reported Core state' ||
        value == 'runtime planning context differs from local snapshot' ||
        value.contains('Core state changed') ||
        value.contains('StateVersion')) {
      return isZh
          ? '连接记录写入后配置状态发生了变化；NetPilot 已放弃使用旧数据生成选路结果，请刷新后重试。'
          : 'Configuration state changed after connection data was recorded. NetPilot discarded the stale routing result; refresh and try again.';
    }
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
      return isZh
          ? '无法打开 Android VPN 授权弹窗。请重试；若仍失败，请从系统设置检查 VPN 权限。'
          : 'The Android VPN authorization dialog could not be opened. Retry; if it still fails, check VPN permission in system settings.';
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
      return isZh
          ? 'Android 未能启动 VPN 所需的前台服务。请检查通知权限和后台运行限制后重试。'
          : 'Android could not start the foreground service required by the VPN. Check notification permission and background restrictions, then retry.';
    }
    if (value.startsWith('request VPN start failed:')) {
      return isZh
          ? 'Android 未接受 VPN 启动请求。请重试；若仍失败，请检查系统 VPN 和后台运行限制。'
          : 'Android did not accept the VPN start request. Retry; if it still fails, check system VPN and background restrictions.';
    }
    if (value.startsWith('request VPN stop failed:')) {
      return isZh
          ? 'Android 未接受 VPN 停止请求。NetPilot 不会假定已经断开；请重试或从系统 VPN 设置中断开。'
          : 'Android did not accept the VPN stop request. NetPilot will not assume it disconnected; retry or disconnect it from system VPN settings.';
    }
    if (value.startsWith('missing Mihomo config') ||
        value.startsWith('missing mihomo config')) {
      return isZh
          ? '缺少代理运行配置，请重新检查或导入 YAML。'
          : 'The proxy runtime configuration is missing. Recheck or import the YAML profile.';
    }
    if (value.startsWith('reload requested:')) {
      return isZh
          ? '已请求应用运行配置变更；只影响后续新连接'
          : 'Requested the runtime configuration change for subsequent connections';
    }
    if (value == 'reload skipped: inactive service') {
      return isZh
          ? 'VPN 当前未运行，无需更新现有连接；下次连接时使用新配置'
          : 'The VPN is not running, so no active connection needs updating. The next connection will use the new configuration.';
    }
    if (value.startsWith('reload compile failed:')) {
      return isZh
          ? '新配置未能通过运行检查，当前 VPN 保留原配置；请查看诊断日志。'
          : 'The new configuration failed its runtime check. The VPN kept the previous configuration; review diagnostics.';
    }
    if (value.startsWith('reload apply failed:')) {
      return isZh
          ? '新配置未能应用，当前 VPN 未将其视为成功；请重试或重新连接。'
          : 'The new configuration was not applied, and the VPN did not treat it as successful. Retry or reconnect.';
    }
    if (value.startsWith('reload applied:')) {
      return isZh
          ? '运行配置变更已应用，将影响后续新连接'
          : 'The runtime configuration change is applied and will affect subsequent connections';
    }
    return operationFailedWithDiagnostics;
  }

  String _formatMs(int value) {
    if (value >= 86400000) {
      final days = (value / 86400000).toStringAsFixed(1);
      return isZh ? '$days 天' : '${days}d';
    }
    if (value >= 3600000) {
      final hours = (value / 3600000).toStringAsFixed(1);
      return isZh ? '$hours 小时' : '${hours}h';
    }
    if (value >= 60000) {
      final minutes = (value / 60000).toStringAsFixed(1);
      return isZh ? '$minutes 分钟' : '${minutes}m';
    }
    if (value >= 1000) {
      final seconds = (value / 1000).toStringAsFixed(1);
      return isZh ? '$seconds 秒' : '${seconds}s';
    }
    return isZh ? '$value 毫秒' : '${value}ms';
  }

  String _formatSeconds(int value) {
    if (value >= 86400) {
      final days = (value / 86400).toStringAsFixed(1);
      return isZh ? '$days 天' : '${days}d';
    }
    if (value >= 3600) {
      final hours = (value / 3600).toStringAsFixed(1);
      return isZh ? '$hours 小时' : '${hours}h';
    }
    if (value >= 60) {
      final minutes = (value / 60).toStringAsFixed(1);
      return isZh ? '$minutes 分钟' : '${minutes}m';
    }
    return isZh ? '$value 秒' : '${value}s';
  }
}
