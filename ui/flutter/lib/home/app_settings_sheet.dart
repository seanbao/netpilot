import 'dart:async';

import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../app_operation_state.dart';
import '../platform/desktop/desktop_proxy_tile.dart';
import '../bridge/models.dart';
import '../bridge/control_v1_transport.dart'
    show
        AndroidLanProxyOutcome,
        NetPilotAndroidInspections,
        NetPilotRuntimeInspections,
        writePlatformClipboardText;
import '../design/connection_controls.dart';
import '../design/netpilot_haptics.dart';
import '../design/netpilot_qr_code.dart';
import 'home_controller.dart';
import 'home_network_inspector.dart';
import '../design/experience_components.dart';

const appSettingsSemanticsIdentifier = 'netpilot.settings';
const appSettingsCloseSemanticsIdentifier = 'netpilot.settings.close';
const appSettingsQuickSettingsSemanticsIdentifier =
    'netpilot.settings.quick_settings';
const appSettingsPrivacySemanticsIdentifier = 'netpilot.settings.privacy';
const appSettingsOpenDiagnosticsSemanticsIdentifier =
    'netpilot.settings.diagnostics.open';
const appSettingsVersionSemanticsIdentifier = 'netpilot.settings.version';
const appSettingsLicensesSemanticsIdentifier = 'netpilot.settings.licenses';

enum _SettingsSheetAction { acknowledgeQuickSettings }

Future<void> showNetPilotSettingsSheet(
  BuildContext context, {
  HostApplicationDiagnosticsView? appDiagnostics,
  HomeController? controller,
  bool openQuickSettingsGuide = false,
  Future<void> Function()? onQuickSettingsAcknowledged,
  VoidCallback? onOpenDiagnostics,
}) async {
  final action = await showHomeNetworkInspectionSheet<_SettingsSheetAction>(
    context,
    barrierLabel: context.t.closeSettings,
    backgroundColor: NetPilotTheme.canvas,
    constraints: const BoxConstraints(maxWidth: 640),
    builder: (_) {
      AppSettingsSheet sheet(HostDiagnosticsView? diagnostics) =>
          AppSettingsSheet(
            appDiagnostics: diagnostics?.app ?? appDiagnostics,
            batteryOptimization: diagnostics?.android?.batteryOptimization,
            onOpenBatterySettings: controller?.openBatteryOptimizationSettings,
            batterySettingsFeedback: switch (
                controller?.state.operation.notice) {
              final message?
                  when {
                    UiMessageKind.batterySettingsOpened,
                    UiMessageKind.appDetailsBatterySettingsOpened,
                    UiMessageKind.systemBatterySettingsOpened,
                  }.contains(message.kind) =>
                message.text(context.t),
              _ => null,
            },
            androidInspections: controller?.androidInspections,
            runtimeInspections: controller?.runtimeInspections,
            openQuickSettingsGuide: openQuickSettingsGuide,
            onOpenDiagnostics: onOpenDiagnostics,
          );

      return controller == null
          ? sheet(null)
          : ListenableBuilder(
              listenable: controller.presentationChanges,
              builder: (context, _) => sheet(controller.state.hostDiagnostics),
            );
    },
  );
  if (!context.mounted) return;
  switch (action) {
    case _SettingsSheetAction.acknowledgeQuickSettings:
      await onQuickSettingsAcknowledged?.call();
    case null:
      break;
  }
}

class AppSettingsSheet extends StatelessWidget {
  const AppSettingsSheet({
    super.key,
    this.appDiagnostics,
    this.batteryOptimization,
    this.onOpenBatterySettings,
    this.batterySettingsFeedback,
    this.androidInspections,
    this.runtimeInspections,
    this.haptics = const NetPilotHaptics(),
    this.openQuickSettingsGuide = false,
    this.onOpenDiagnostics,
  });

  final HostApplicationDiagnosticsView? appDiagnostics;
  final AndroidBatteryOptimizationStateView? batteryOptimization;
  final VoidCallback? onOpenBatterySettings;
  final String? batterySettingsFeedback;
  final NetPilotAndroidInspections? androidInspections;
  final NetPilotRuntimeInspections? runtimeInspections;
  final NetPilotHaptics haptics;
  final bool openQuickSettingsGuide;
  final VoidCallback? onOpenDiagnostics;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final openBatterySettings = onOpenBatterySettings;
    final desktop = t.desktopPlatform == TargetPlatform.linux ||
        t.desktopPlatform == TargetPlatform.windows;
    final android = !kIsWeb &&
        !t.isDesktop &&
        Theme.of(context).platform == TargetPlatform.android;
    final lanInspections =
        runtimeInspections ?? (android ? androidInspections : null);
    return Semantics(
      identifier: appSettingsSemanticsIdentifier,
      container: true,
      child: SafeArea(
        top: false,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
          child: Align(
            alignment: Alignment.topCenter,
            heightFactor: 1,
            child: ConstrainedBox(
              constraints: BoxConstraints(
                maxWidth: 640,
                maxHeight: MediaQuery.sizeOf(context).height * .82,
              ),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Padding(
                    padding: const EdgeInsets.fromLTRB(4, 4, 4, 8),
                    child: HomeNetworkInspectionHeader(
                      icon: Icons.settings_outlined,
                      title: t.settings,
                      closeLabel: t.closeSettings,
                      closeIdentifier: appSettingsCloseSemanticsIdentifier,
                    ),
                  ),
                  Flexible(
                    child: SingleChildScrollView(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        spacing: 8,
                        children: [
                          const ExperienceSection(
                              child: _LanguageSettingsTile()),
                          ExperienceSection(
                            child: Column(children: [
                              if (desktop) ...[
                                const DesktopProxyTile(),
                                const Divider(
                                    height: 1, indent: 16, endIndent: 16),
                                const DesktopLaunchAtLoginTile(),
                                if (t.desktopPlatform ==
                                    TargetPlatform.windows) ...[
                                  const Divider(
                                      height: 1, indent: 16, endIndent: 16),
                                  const DesktopProtocolHandlersTile(),
                                ],
                              ] else
                                Semantics(
                                  identifier:
                                      appSettingsQuickSettingsSemanticsIdentifier,
                                  container: true,
                                  child: _SettingsDisclosureTile(
                                    icon: Icons.dashboard_customize_outlined,
                                    title: t.quickSettings,
                                    summary: t.quickSettingsSummary,
                                    initiallyExpanded: openQuickSettingsGuide,
                                    paragraphs: [
                                      t.quickSettingsSettingsBenefit,
                                      t.quickSettingsSettingsSteps,
                                      t.quickSettingsSettingsBoundary,
                                    ],
                                    action: openQuickSettingsGuide
                                        ? FilledButton(
                                            key: const Key(
                                                'quick-settings-guide-acknowledge'),
                                            onPressed: () => Navigator.of(
                                                    context)
                                                .pop(_SettingsSheetAction
                                                    .acknowledgeQuickSettings),
                                            child: Text(
                                                t.quickSettingsAcknowledge),
                                          )
                                        : null,
                                  ),
                                ),
                              if (android && openBatterySettings != null) ...[
                                const Divider(
                                    height: 1, indent: 16, endIndent: 16),
                                _BatterySettingsTile(
                                  state: batteryOptimization,
                                  onOpen: openBatterySettings,
                                  feedback: batterySettingsFeedback,
                                ),
                              ],
                              if (android && androidInspections != null) ...[
                                const Divider(
                                    height: 1, indent: 16, endIndent: 16),
                                _NotificationPreferenceTile(
                                    inspections: androidInspections!),
                                _NotificationPreferenceTile(
                                    inspections: androidInspections!,
                                    stallHints: true),
                              ],
                              if ((desktop || android) &&
                                  lanInspections != null) ...[
                                const Divider(
                                    height: 1, indent: 16, endIndent: 16),
                                _LanProxySharingTile(
                                  inspections: lanInspections,
                                  haptics: haptics,
                                ),
                              ],
                              const Divider(
                                  height: 1, indent: 16, endIndent: 16),
                              Semantics(
                                identifier:
                                    appSettingsPrivacySemanticsIdentifier,
                                container: true,
                                child: _SettingsDisclosureTile(
                                  icon: Icons.privacy_tip_outlined,
                                  title: t.privacyAndData,
                                  summary: t.privacySummary,
                                  paragraphs: [
                                    t.privacyLocalStorage,
                                    t.privacyRemoteFlows,
                                    t.privacyRedactionBoundary,
                                  ],
                                ),
                              ),
                              const Divider(
                                  height: 1, indent: 16, endIndent: 16),
                              if (onOpenDiagnostics != null)
                                Semantics(
                                  identifier:
                                      appSettingsOpenDiagnosticsSemanticsIdentifier,
                                  child: ListTile(
                                    dense: true,
                                    minTileHeight: 48,
                                    leading: const ExperienceIconTile(
                                      Icons.fact_check_outlined,
                                      tone: ExperienceTone.action,
                                      size: 32,
                                    ),
                                    title: Text(
                                        t.isZh ? '系统诊断' : 'System diagnostics'),
                                    subtitle: Text(t.diagnosticsDataSummary),
                                    trailing:
                                        const Icon(Icons.chevron_right_rounded),
                                    onTap: onOpenDiagnostics,
                                  ),
                                )
                              else
                                _SettingsDisclosureTile(
                                  icon: Icons.fact_check_outlined,
                                  title: t.diagnosticsData,
                                  summary: t.diagnosticsDataSummary,
                                  paragraphs: [t.diagnosticsDataSettingsBody],
                                ),
                            ]),
                          ),
                          ExperienceSection(
                            child: Column(children: [
                              Semantics(
                                identifier:
                                    appSettingsLicensesSemanticsIdentifier,
                                button: true,
                                child: ListTile(
                                  dense: true,
                                  minTileHeight: 48,
                                  leading: const ExperienceIconTile(
                                    Icons.gavel_outlined,
                                    size: 32,
                                  ),
                                  title: Text(t.openSourceLicenses),
                                  subtitle: Text(t.openSourceLicensesBody),
                                  trailing:
                                      const Icon(Icons.chevron_right_rounded),
                                  onTap: () => _showLicenses(context),
                                ),
                              ),
                              const Divider(
                                  height: 1, indent: 16, endIndent: 16),
                              Semantics(
                                identifier:
                                    appSettingsVersionSemanticsIdentifier,
                                container: true,
                                child: _SettingsDisclosureTile(
                                  icon: Icons.info_outline,
                                  title: t.aboutNetPilot,
                                  summary: _versionLabel(t),
                                  paragraphs: [
                                    t.previewStageNotice,
                                    t.productAdvantage,
                                    t.productBoundary,
                                  ],
                                ),
                              ),
                            ]),
                          ),
                        ],
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }

  void _showLicenses(BuildContext context) {
    final t = context.t;
    final controls = ConnectionControlsScope.maybeOf(context);
    final licenses = LicensePage(
      applicationName: 'NetPilot ${t.previewLabel}',
      applicationVersion: _versionValue(t),
      applicationLegalese: t.licenseNoWarranty,
    );
    Navigator.of(context).push<void>(MaterialPageRoute(
      builder: (context) => controls == null
          ? licenses
          : Scaffold(
              body: SafeArea(
                child: ConnectionPageBody(
                  controlsBuilder: controls,
                  localOperationInProgress: true,
                  // LicensePage uses BlockSemantics in its nested navigator.
                  // Keep that local to its content so the sibling session
                  // control remains exposed to assistive technology.
                  child: Semantics(
                    container: true,
                    explicitChildNodes: true,
                    child: licenses,
                  ),
                ),
              ),
            ),
    ));
  }

  String _versionLabel(AppStrings t) {
    final value = _versionValue(t);
    if (value == null) return t.versionInformationUnavailable;
    return '${t.versionInformation}：$value';
  }

  String? _versionValue(AppStrings t) {
    final name = appDiagnostics?.versionName?.trim() ?? '';
    final code = appDiagnostics?.versionCode;
    if (name.isEmpty) return null;
    return t.versionInformationValue(name, code);
  }
}

class _NotificationPreferenceTile extends StatefulWidget {
  const _NotificationPreferenceTile(
      {required this.inspections, this.stallHints = false});

  final bool stallHints;

  final NetPilotAndroidInspections inspections;

  @override
  State<_NotificationPreferenceTile> createState() =>
      _NotificationPreferenceTileState();
}

class _NotificationPreferenceTileState
    extends State<_NotificationPreferenceTile> {
  bool? _enabled;
  bool _checking = false;

  @override
  void initState() {
    super.initState();
    _confirm();
  }

  Future<void> _confirm([bool? requested]) async {
    if (_checking) return;
    setState(() => _checking = true);
    final current = widget.stallHints
        ? await widget.inspections.stallHints(requested)
        : requested == null
            ? await widget.inspections.readNotificationLiveSpeed()
            : await widget.inspections.setNotificationLiveSpeed(requested);
    if (mounted) {
      setState(() {
        _enabled = current;
        _checking = false;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final zh = context.t.isZh;
    final title = Text(widget.stallHints
        ? (zh ? '后台连接无响应提示' : 'Background stall hints')
        : (zh ? '通知栏实时网速' : 'Live speed in notification'));
    final icon = ExperienceIconTile(widget.stallHints
        ? Icons.notifications_none_rounded
        : Icons.speed_rounded);
    final enabled = _enabled;
    if (_checking || enabled == null) {
      return ListTile(
        leading: icon,
        title: title,
        subtitle: Semantics(
          liveRegion: true,
          child: Text(_checking
              ? (enabled == null
                  ? (zh ? '正在确认状态…' : 'Checking status…')
                  : (zh ? '正在应用设置…' : 'Applying setting…'))
              : (zh ? '状态待确认' : 'Status unconfirmed')),
        ),
        trailing: _checking
            ? null
            : TextButton(
                key: Key(widget.stallHints
                    ? 'stall-hints-retry'
                    : 'notification-live-speed-retry'),
                style: TextButton.styleFrom(minimumSize: const Size(48, 48)),
                onPressed: _confirm,
                child: Text(zh ? '重试' : 'Retry'),
              ),
      );
    }
    return SwitchListTile(
      key: Key(widget.stallHints ? 'stall-hints' : 'notification-live-speed'),
      title: title,
      secondary: icon,
      value: enabled,
      onChanged: _confirm,
    );
  }
}

class _BatterySettingsTile extends StatelessWidget {
  const _BatterySettingsTile(
      {required this.state, required this.onOpen, this.feedback});

  final String? feedback;

  final AndroidBatteryOptimizationStateView? state;
  final VoidCallback onOpen;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final status = switch (state) {
      AndroidBatteryOptimizationStateView.exempt => t.backgroundBatteryExempt,
      AndroidBatteryOptimizationStateView.notExempt =>
        t.backgroundBatteryOptimized,
      AndroidBatteryOptimizationStateView.notApplicable =>
        t.backgroundBatteryNotApplicable,
      null => t.backgroundBatteryUnavailable,
    };
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        ListTile(
          minTileHeight: 48,
          leading: const ExperienceIconTile(
            Icons.battery_saver_outlined,
            tone: ExperienceTone.action,
            size: 32,
          ),
          title: Text(t.backgroundReliability),
          subtitle:
              Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            Text(status),
            if (feedback case final message?)
              Semantics(liveRegion: true, child: Text(message)),
          ]),
        ),
        Padding(
          padding: const EdgeInsetsDirectional.only(end: 12, bottom: 4),
          child: Align(
            alignment: AlignmentDirectional.centerEnd,
            child: TextButton(
              onPressed: onOpen,
              style: TextButton.styleFrom(
                minimumSize: const Size.square(48),
                visualDensity: VisualDensity.standard,
              ),
              child: Text(t.openBackgroundBatterySettings),
            ),
          ),
        ),
      ],
    );
  }
}

class _LanProxySharingTile extends StatefulWidget {
  const _LanProxySharingTile({
    required this.inspections,
    required this.haptics,
  });

  final NetPilotRuntimeInspections inspections;
  final NetPilotHaptics haptics;

  @override
  State<_LanProxySharingTile> createState() => _LanProxySharingTileState();
}

class _LanProxySharingTileState extends State<_LanProxySharingTile>
    with WidgetsBindingObserver {
  AndroidLanProxyOutcome? _outcome;
  NetPilotQrMatrix? _matrix;
  Timer? _poll;
  bool _visible = false;
  bool _routeCurrent = false;
  bool _reading = false;
  bool _saving = false;
  int _edit = 0;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _routeCurrent = ModalRoute.isCurrentOf(context) ?? true;
    _syncVisibility(WidgetsBinding.instance.lifecycleState);
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) =>
      _syncVisibility(state);

  void _syncVisibility(AppLifecycleState? state) {
    final visible =
        _routeCurrent && (state == null || state == AppLifecycleState.resumed);
    if (_visible == visible) return;
    _visible = visible;
    _poll?.cancel();
    if (visible) unawaited(_read());
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _poll?.cancel();
    super.dispose();
  }

  Future<void> _read() async {
    if (!_visible || _reading || _saving) return;
    _reading = true;
    final edit = _edit;
    final current = await widget.inspections.readLanProxyStatus();
    _reading = false;
    if (!mounted) return;
    if (edit == _edit) _update(current);
    if (!_saving) _scheduleRead();
  }

  Future<void> _set(bool enabled) async {
    if (_saving) return;
    _poll?.cancel();
    setState(() {
      _edit++;
      _saving = true;
    });
    final current = await widget.inspections.setLanProxySharing(enabled);
    if (!mounted) return;
    _saving = false;
    _update(current);
    if (current.failure != null) unawaited(_read());
    _scheduleRead();
  }

  void _update(AndroidLanProxyOutcome current) {
    setState(() {
      final address = current.status?.address;
      if (_outcome?.status?.address != address) {
        _matrix =
            address == null ? null : NetPilotQrMatrix.encode('http://$address');
      }
      _outcome = current;
    });
  }

  void _scheduleRead() {
    _poll?.cancel();
    if (!_visible) return;
    final unconfirmed = _outcome?.failure != null;
    if (unconfirmed || _outcome?.status?.enabled == true) {
      _poll = Timer(Duration(seconds: unconfirmed ? 2 : 5), _read);
    }
  }

  Future<void> _copy(String value) async {
    unawaited(widget.haptics.selection());
    var copied = false;
    try {
      await writePlatformClipboardText(value);
      copied = true;
    } catch (_) {
      // Android may reject clipboard writes as the app loses focus.
    }
    if (!mounted) return;
    final zh = context.t.isZh;
    final message =
        copied ? (zh ? '已复制' : 'Copied') : (zh ? '复制失败' : 'Copy failed');
    ScaffoldMessenger.maybeOf(context)
      ?..hideCurrentSnackBar()
      ..showSnackBar(SnackBar(content: Text(message)));
  }

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final zh = t.isZh;
    final desktop = t.isDesktop;
    final status = _outcome?.status;
    final unconfirmed = _outcome?.failure != null;
    final address = _saving ? null : status?.address;
    final matrix = _matrix;
    final hint = switch (status?.reason) {
      'vpn_inactive' =>
        zh ? '请先连接本地代理或 TUN' : 'Connect the local proxy or TUN first',
      'no_lan_interface' =>
        zh ? '未检测到可用局域网网卡' : 'No eligible LAN interface found',
      'vpn_disconnected' => zh ? '请先连接 VPN' : 'Connect the VPN first',
      'no_lan_ipv4' =>
        zh ? '请先连接 Wi-Fi 或开启热点' : 'Connect to Wi-Fi or hotspot first',
      'start_failed' ||
      'bind_failed' =>
        zh ? '暂时无法启动共享代理' : 'Could not start the proxy',
      'link_changed' =>
        zh ? '网络已更改，共享已关闭' : 'Sharing stopped because the network changed',
      _ => null,
    };
    final copyStyle = OutlinedButton.styleFrom(
      minimumSize: const Size(48, 48),
      visualDensity: VisualDensity.standard,
      shape: const StadiumBorder(),
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (unconfirmed || _saving || status == null) ...[
          ListTile(
            leading: const ExperienceIconTile(Icons.lan_outlined),
            title: Text(zh ? '局域网共享代理' : 'LAN proxy sharing'),
            subtitle: Semantics(
                liveRegion: true,
                child: Text(unconfirmed
                    ? (zh ? '状态待确认' : 'Status unconfirmed')
                    : (zh ? '正在确认状态…' : 'Checking status…'))),
          ),
          if (unconfirmed)
            Align(
              alignment: AlignmentDirectional.centerEnd,
              child: OutlinedButton(
                style: copyStyle,
                onPressed: _saving ? null : () => _set(false),
                child: Text(zh ? '关闭共享' : 'Stop sharing'),
              ),
            ),
        ] else
          SwitchListTile(
            key: const Key('lan-proxy-sharing'),
            secondary: const ExperienceIconTile(Icons.lan_outlined),
            title: Text(zh ? '局域网共享代理' : 'LAN proxy sharing'),
            subtitle: Text(desktop
                ? (zh
                    ? '仅限同一受信任局域网内的设备使用'
                    : 'Only share with devices on a trusted LAN')
                : zh
                    ? '仅限受信任的同一 Wi-Fi 或热点设备使用'
                    : 'Only share on a trusted Wi-Fi or hotspot'),
            value: status.enabled,
            onChanged: _set,
          ),
        if (!_saving && hint != null)
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 0, 16, 12),
            child: Semantics(liveRegion: true, child: Text(hint)),
          ),
        if (address != null && matrix != null)
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 0, 16, 12),
            child: Column(
              spacing: 8,
              children: [
                if (status?.interfaceName case final name?)
                  Text(zh ? '共享接口 $name' : 'Sharing on $name'),
                Text('HTTP / SOCKS5: $address',
                    textAlign: TextAlign.center,
                    style: Theme.of(context).textTheme.titleSmall),
                if (t.desktopPlatform == TargetPlatform.windows &&
                    status?.enabled == true)
                  Text(
                      zh
                          ? '若局域网设备无法连接，请在 Windows 防火墙中允许 NetPilot 通过专用网络。'
                          : 'If LAN devices cannot connect, allow NetPilot on Private networks in Windows Firewall.',
                      textAlign: TextAlign.center),
                DecoratedBox(
                  decoration: BoxDecoration(
                    border: Border.all(color: NetPilotTheme.graphBorder),
                    borderRadius: BorderRadius.circular(NetPilotRadii.control),
                  ),
                  child: Padding(
                    padding: const EdgeInsets.all(4),
                    child: NetPilotQrCode(
                      dimension: 176,
                      matrix: matrix,
                      semanticLabel: zh ? '共享代理二维码' : 'Sharing proxy QR code',
                    ),
                  ),
                ),
                Text(
                    desktop
                        ? (zh
                            ? '在另一台设备的代理设置中填写此地址'
                            : "Enter this address in the other device's proxy settings")
                        : zh
                            ? '在另一台设备的 Wi-Fi 代理设置中填写此地址'
                            : "Enter this address in the other device's Wi-Fi proxy settings",
                    textAlign: TextAlign.center),
                Wrap(
                  alignment: WrapAlignment.center,
                  spacing: 8,
                  runSpacing: 4,
                  children: [
                    OutlinedButton.icon(
                      style: copyStyle,
                      onPressed: () => _copy(address),
                      icon: const Icon(Icons.copy_rounded),
                      label: Text(zh ? '复制地址' : 'Copy IP:Port'),
                    ),
                    OutlinedButton.icon(
                      style: copyStyle,
                      onPressed: () => _copy(
                          'export http_proxy=http://$address '
                          'https_proxy=http://$address all_proxy=socks5://$address'),
                      icon: const Icon(Icons.terminal_rounded),
                      label: Text(zh ? '复制代理命令' : 'Copy export cmd'),
                    ),
                  ],
                ),
              ],
            ),
          ),
      ],
    );
  }
}

class _SettingsDisclosureTile extends StatelessWidget {
  const _SettingsDisclosureTile({
    required this.icon,
    required this.title,
    required this.summary,
    required this.paragraphs,
    this.initiallyExpanded = false,
    this.action,
  });

  final IconData icon;
  final String title;
  final String summary;
  final List<String> paragraphs;
  final bool initiallyExpanded;
  final Widget? action;

  @override
  Widget build(BuildContext context) {
    return ExpansionTile(
      dense: true,
      minTileHeight: 48,
      initiallyExpanded: initiallyExpanded,
      leading: ExperienceIconTile(
        icon,
        tone:
            initiallyExpanded ? ExperienceTone.action : ExperienceTone.neutral,
        size: 32,
      ),
      title: Text(title),
      subtitle: Text(summary),
      shape: const Border(),
      collapsedShape: const Border(),
      childrenPadding: const EdgeInsets.fromLTRB(16, 0, 16, 12),
      expandedCrossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        for (var index = 0; index < paragraphs.length; index += 1) ...[
          Text(paragraphs[index],
              style: Theme.of(context).textTheme.bodyMedium),
          if (index + 1 < paragraphs.length) const SizedBox(height: 8),
        ],
        if (action != null) ...[
          const SizedBox(height: 12),
          Align(alignment: AlignmentDirectional.centerEnd, child: action),
        ],
      ],
    );
  }
}

class _LanguageSettingsTile extends StatelessWidget {
  const _LanguageSettingsTile();

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final current = context.appLanguage;
    final selector = ExperienceSegmentedControl<AppLanguage>(
      segments: const [
        ButtonSegment(value: AppLanguage.zh, label: Text('中文')),
        ButtonSegment(value: AppLanguage.en, label: Text('English')),
      ],
      selected: current,
      onChanged: context.setAppLanguage,
    );

    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 8),
      child: SizedBox(
        width: double.infinity,
        child: Wrap(
          alignment: WrapAlignment.spaceBetween,
          crossAxisAlignment: WrapCrossAlignment.center,
          spacing: 12,
          runSpacing: 8,
          children: [
            Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                const ExperienceIconTile(
                  Icons.language_rounded,
                  tone: ExperienceTone.action,
                  size: 32,
                ),
                const SizedBox(width: 12),
                Flexible(
                  child: Text(
                    t.languageSetting,
                    style: Theme.of(context).textTheme.titleMedium,
                  ),
                ),
              ],
            ),
            selector,
          ],
        ),
      ),
    );
  }
}
