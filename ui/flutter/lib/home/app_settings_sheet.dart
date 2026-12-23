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
import '../design/atlas_sections.dart';
import '../design/relief_background.dart';
import '../design/connection_controls.dart';
import '../design/netpilot_haptics.dart';
import '../design/netpilot_qr_code.dart';
import '../design/netpilot_mark.dart';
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
    backgroundColor: const Color(0xfff6fbff),
    constraints: BoxConstraints(maxWidth: context.t.isDesktop ? 988 : 640),
    builder: (context) {
      if (openQuickSettingsGuide && _isAndroid(context)) {
        return const _QuickSettingsGuide();
      }
      AppSettingsSheet sheet(HostDiagnosticsView? diagnostics) =>
          AppSettingsSheet(
            appDiagnostics: diagnostics?.app ?? appDiagnostics,
            batteryOptimization: diagnostics?.android?.batteryOptimization,
            onOpenBatterySettings: controller?.openBatteryOptimizationSettings,
            onOpenAppSettings: controller?.openAppSettings,
            batterySettingsFeedback: switch (
                controller?.state.operation.notice) {
              final message?
                  when {
                    UiMessageKind.batterySettingsOpened,
                    UiMessageKind.appDetailsBatterySettingsOpened,
                    UiMessageKind.systemBatterySettingsOpened,
                    UiMessageKind.appDetailsSettingsOpened,
                    UiMessageKind.systemSettingsOpened,
                  }.contains(message.kind) =>
                message.text(context.t),
              _ => null,
            },
            startupChecksEnabled: controller?.startupChecksEnabled,
            savingStartupChecks: controller?.savingStartupChecks ?? false,
            onChangeStartupChecks:
                controller != null && controller.supportsPathProbes
                    ? controller.updateStartupChecks
                    : null,
            androidInspections: controller?.androidInspections,
            runtimeInspections: controller?.runtimeInspections,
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

bool _isAndroid(BuildContext context) =>
    !kIsWeb &&
    !context.t.isDesktop &&
    Theme.of(context).platform == TargetPlatform.android;

class AppSettingsSheet extends StatelessWidget {
  const AppSettingsSheet({
    super.key,
    this.appDiagnostics,
    this.batteryOptimization,
    this.onOpenBatterySettings,
    this.onOpenAppSettings,
    this.batterySettingsFeedback,
    this.androidInspections,
    this.startupChecksEnabled,
    this.savingStartupChecks = false,
    this.onChangeStartupChecks,
    this.runtimeInspections,
    this.haptics = const NetPilotHaptics(),
    this.openQuickSettingsGuide = false,
    this.onOpenDiagnostics,
  });

  final HostApplicationDiagnosticsView? appDiagnostics;
  final AndroidBatteryOptimizationStateView? batteryOptimization;
  final VoidCallback? onOpenBatterySettings;
  final VoidCallback? onOpenAppSettings;
  final String? batterySettingsFeedback;
  final NetPilotAndroidInspections? androidInspections;
  final bool? startupChecksEnabled;
  final bool savingStartupChecks;
  final Future<void> Function(bool?)? onChangeStartupChecks;
  final NetPilotRuntimeInspections? runtimeInspections;
  final NetPilotHaptics haptics;
  final bool openQuickSettingsGuide;
  final VoidCallback? onOpenDiagnostics;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final openBatterySettings = onOpenBatterySettings;
    final desktop = t.isDesktop;
    final android = _isAndroid(context);
    final lanInspections =
        runtimeInspections ?? (android ? androidInspections : null);
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final controls = <Widget>[
      const _LanguageSettingsTile(),
      if (desktop) ...[
        const DesktopProxyTile(),
        const DesktopLaunchAtLoginTile(),
        if (t.desktopPlatform == TargetPlatform.windows)
          const DesktopProtocolHandlersTile(),
      ] else if (android)
        Semantics(
          identifier: appSettingsQuickSettingsSemanticsIdentifier,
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
          ),
        ),
      if (android && openBatterySettings != null)
        _BatterySettingsTile(
          state: batteryOptimization,
          onOpen: openBatterySettings,
          onOpenAppSettings: onOpenAppSettings,
          feedback: batterySettingsFeedback,
        ),
      if (onChangeStartupChecks != null)
        _StartupChecksTile(
          enabled: startupChecksEnabled,
          saving: savingStartupChecks,
          onChange: onChangeStartupChecks!,
        ),
      if (android && androidInspections != null) ...[
        _NotificationPreferenceTile(inspections: androidInspections!),
        _NotificationPreferenceTile(
            inspections: androidInspections!, stallHints: true),
      ],
      if ((desktop || android) && lanInspections != null)
        _LanProxySharingTile(inspections: lanInspections, haptics: haptics),
    ];
    final data = <Widget>[
      if (onOpenDiagnostics != null)
        Semantics(
          identifier: appSettingsOpenDiagnosticsSemanticsIdentifier,
          child: ListTile(
            leading: const _SettingsIcon(Icons.fact_check_outlined),
            title: Text(t.diagnostics),
            subtitle: Text(t.isZh ? '运行状态与诊断记录' : 'Status and logs'),
            trailing: const Icon(Icons.chevron_right_rounded, size: 20),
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
      Semantics(
        identifier: appSettingsPrivacySemanticsIdentifier,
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
      Semantics(
        identifier: appSettingsLicensesSemanticsIdentifier,
        button: true,
        child: ListTile(
          leading: const _SettingsIcon(Icons.gavel_outlined),
          title: Text(t.openSourceLicenses),
          subtitle: Text(t.openSourceLicensesBody),
          trailing: const Icon(Icons.chevron_right_rounded, size: 20),
          onTap: () => _showLicenses(context),
        ),
      ),
    ];
    final about = Semantics(
      identifier: appSettingsVersionSemanticsIdentifier,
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
    );
    return Semantics(
      identifier: appSettingsSemanticsIdentifier,
      container: true,
      child: AtlasWorkspaceBackdrop(
          child: SafeArea(
        top: false,
        child: Align(
          alignment: Alignment.topCenter,
          heightFactor: 1,
          child: ConstrainedBox(
            constraints: BoxConstraints(
              maxWidth: desktop ? 988 : 640,
              maxHeight: MediaQuery.sizeOf(context).height * .92,
            ),
            child: LayoutBuilder(builder: (context, constraints) {
              final width = constraints.maxWidth;
              final layout = AtlasPageLayout(width);
              final scale = MediaQuery.textScalerOf(context).scale(1);
              final largeText = scale > 1.15;
              final split = width >= (desktop ? 860 : 620) && !largeText;
              // Set the sheet height before laying out the panels. Opening
              // a disclosure or changing languages must not move the header.
              final panelHeight = split || controls.length <= 2 ? 640.0 : 920.0;
              return SizedBox(
                height: desktop
                    ? (split ? 572.0 : 744.0)
                    : panelHeight * scale.clamp(1.0, 1.2),
                child: Padding(
                  padding: EdgeInsets.symmetric(horizontal: layout.inset),
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Padding(
                        padding: const EdgeInsets.only(bottom: 8),
                        child: Row(children: [
                          Expanded(
                              child: Semantics(
                                  header: true,
                                  child: Text(t.settings,
                                      style: theme.textTheme.headlineSmall
                                          ?.copyWith(
                                              fontSize: 23, height: 1.3)))),
                          HomeNetworkInspectionCloseButton(
                            label: t.closeSettings,
                            identifier: appSettingsCloseSemanticsIdentifier,
                          ),
                        ]),
                      ),
                      Flexible(
                        fit: FlexFit.tight,
                        child: ListTileTheme.merge(
                          contentPadding: EdgeInsets.zero,
                          dense: false,
                          minTileHeight: largeText ? 56 : 62,
                          minLeadingWidth: 34,
                          minVerticalPadding: largeText ? 6 : 10,
                          horizontalTitleGap: 12,
                          titleTextStyle: theme.textTheme.titleMedium
                              ?.copyWith(fontSize: 15, height: 1.36),
                          subtitleTextStyle: theme.textTheme.bodySmall
                              ?.copyWith(
                                  height: 1.45, color: colors.onSurfaceVariant),
                          child: _SettingsPanels(
                            split: split,
                            gap: layout.gap,
                            controls: layout.group(context, controls,
                                title: desktop
                                    ? (t.isZh
                                        ? '代理与偏好'
                                        : 'Proxy and preferences')
                                    : (t.isZh
                                        ? '显示与交互'
                                        : 'Display and controls')),
                            data: Column(
                              crossAxisAlignment: CrossAxisAlignment.stretch,
                              children: [
                                layout.group(context, data,
                                    title: t.isZh ? '应用与数据' : 'App and data'),
                                SizedBox(height: layout.gap),
                                Material(
                                  color: colors.primaryContainer,
                                  borderRadius:
                                      BorderRadius.circular(layout.radius),
                                  clipBehavior: Clip.antiAlias,
                                  child: Padding(
                                    padding: EdgeInsets.symmetric(
                                        horizontal: layout.cardInset,
                                        vertical: 6),
                                    child: about,
                                  ),
                                ),
                              ],
                            ),
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
              );
            }),
          ),
        ),
      )),
    );
  }

  void _showLicenses(BuildContext context) {
    final t = context.t;
    final controls = ConnectionControlsScope.maybeOf(context);
    final licenses = LicensePage(
      applicationIcon: const Padding(
          padding: EdgeInsets.only(top: 12), child: NetPilotHeroEmblem()),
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

class _SettingsPanels extends StatefulWidget {
  const _SettingsPanels({
    required this.split,
    required this.gap,
    required this.controls,
    required this.data,
  });

  final bool split;
  final double gap;
  final Widget controls;
  final Widget data;

  @override
  State<_SettingsPanels> createState() => _SettingsPanelsState();
}

class _SettingsPanelsState extends State<_SettingsPanels> {
  // Moving between one and two scroll views must keep active switches and
  // pending platform calls alive across a fold.
  final _controls = GlobalKey();
  final _data = GlobalKey();

  @override
  Widget build(BuildContext context) {
    final controls = KeyedSubtree(key: _controls, child: widget.controls);
    final data = KeyedSubtree(key: _data, child: widget.data);
    Widget panel(Widget child) => SingleChildScrollView(
          primary: widget.split ? false : null,
          padding: const EdgeInsets.only(bottom: 16),
          child: child,
        );
    if (!widget.split) {
      return panel(Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [controls, SizedBox(height: widget.gap), data],
      ));
    }
    return Row(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
      Expanded(child: panel(controls)),
      SizedBox(width: widget.gap),
      Expanded(child: panel(data)),
    ]);
  }
}

class _QuickSettingsGuide extends StatelessWidget {
  const _QuickSettingsGuide();

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    final steps = [
      (Icons.swipe_down_rounded, t.quickSettingsSettingsBenefit),
      (Icons.edit_outlined, t.quickSettingsSettingsSteps),
      (Icons.power_settings_new_rounded, t.quickSettingsSettingsBoundary),
    ];
    return Semantics(
        identifier: appSettingsQuickSettingsSemanticsIdentifier,
        container: true,
        child: SafeArea(
            top: false,
            child: AtlasWorkspaceBackdrop(
              child: Padding(
                  padding: const EdgeInsets.fromLTRB(18, 0, 18, 18),
                  child: Column(
                      mainAxisSize: MainAxisSize.min,
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        Row(children: [
                          Expanded(
                              child: Semantics(
                                  header: true,
                                  child: Text(t.quickSettings,
                                      style: theme.textTheme.titleLarge))),
                          HomeNetworkInspectionCloseButton(
                              label: t.closeSettings,
                              identifier: appSettingsCloseSemanticsIdentifier),
                        ]),
                        const SizedBox(height: 8),
                        Flexible(
                            child: SingleChildScrollView(
                                child: Column(
                                    crossAxisAlignment:
                                        CrossAxisAlignment.stretch,
                                    children: [
                              Material(
                                  color: Colors.white,
                                  borderRadius: BorderRadius.circular(20),
                                  child: Padding(
                                      padding: const EdgeInsets.symmetric(
                                          horizontal: 16, vertical: 8),
                                      child: Column(children: [
                                        for (final (icon, description) in steps)
                                          Padding(
                                              padding:
                                                  const EdgeInsets.symmetric(
                                                      vertical: 10),
                                              child: Row(children: [
                                                _SettingsIcon(icon),
                                                const SizedBox(width: 12),
                                                Expanded(
                                                    child: Text(description,
                                                        style: theme.textTheme
                                                            .bodyMedium
                                                            ?.copyWith(
                                                                height: 1.45))),
                                              ])),
                                      ]))),
                              const SizedBox(height: 14),
                              FilledButton(
                                key: const Key(
                                    'quick-settings-guide-acknowledge'),
                                onPressed: () => Navigator.of(context).pop(
                                    _SettingsSheetAction
                                        .acknowledgeQuickSettings),
                                child: Text(t.quickSettingsAcknowledge),
                              )
                            ]))),
                      ])),
            )));
  }
}

class _SettingsIcon extends StatelessWidget {
  const _SettingsIcon(this.icon);
  final IconData icon;

  @override
  Widget build(BuildContext context) {
    return ExcludeSemantics(
        child: ExperienceIconTile(icon, size: 34, tone: ExperienceTone.action));
  }
}

class _StartupChecksTile extends StatelessWidget {
  const _StartupChecksTile(
      {required this.enabled, required this.saving, required this.onChange});
  final bool? enabled;
  final bool saving;
  final Future<void> Function(bool?) onChange;

  @override
  Widget build(BuildContext context) {
    final zh = context.t.isZh;
    final value = enabled;
    final title = Text(zh ? '连接后自动检查网络' : 'Check network on connect');
    const icon = _SettingsIcon(Icons.network_check_rounded);
    return Semantics(
      identifier: 'netpilot.settings.startup_checks',
      container: true,
      child: value == null
          ? ListTile(
              leading: icon,
              title: title,
              subtitle: Text(saving
                  ? (zh ? '正在确认…' : 'Checking…')
                  : (zh
                      ? '状态待确认，已暂停自动检查'
                      : 'Checks paused until the setting is confirmed')),
              trailing: TextButton(
                key: const Key('startup-checks-retry'),
                onPressed: saving ? null : () => onChange(null),
                child: Text(zh ? '重试' : 'Retry'),
              ),
            )
          : SwitchListTile(
              key: const Key('startup-checks'),
              secondary: icon,
              title: title,
              value: value,
              subtitle: Text(saving
                  ? (zh ? '正在保存…' : 'Saving…')
                  : value
                      ? (zh
                          ? '每次连接后，最多用 4 条线路访问 cp.cloudflare.com。'
                          : 'Contact cp.cloudflare.com on up to four paths after connecting.')
                      : (zh
                          ? '已关闭。仍可手动测速，智能选路不受影响。'
                          : 'Off. Manual tests and smart routing still work.')),
              onChanged: saving ? null : onChange,
            ),
    );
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
        ? (zh ? '连接超时提醒' : 'Timeout alerts')
        : (zh ? '通知栏实时网速' : 'Speed in notification'));
    final icon = _SettingsIcon(widget.stallHints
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
      subtitle: widget.stallHints
          ? Text(zh
              ? '后台连接超时且有备用线路时，静默提醒 4 秒。'
              : 'Show a silent 4-second notification if a connection times out and a backup is available.')
          : null,
      value: enabled,
      onChanged: _confirm,
    );
  }
}

class _BatterySettingsTile extends StatelessWidget {
  const _BatterySettingsTile({
    required this.state,
    required this.onOpen,
    required this.onOpenAppSettings,
    this.feedback,
  });

  final AndroidBatteryOptimizationStateView? state;
  final VoidCallback onOpen;
  final VoidCallback? onOpenAppSettings;
  final String? feedback;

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
    final theme = Theme.of(context);
    final hintStyle = theme.textTheme.bodySmall
        ?.copyWith(height: 1.45, color: theme.colorScheme.onSurfaceVariant);
    final actionStyle = TextButton.styleFrom(
      padding: const EdgeInsets.symmetric(horizontal: 8),
      minimumSize: const Size(48, 48),
      visualDensity: VisualDensity.standard,
      textStyle: theme.textTheme.labelLarge,
    );
    return Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      ListTile(
        leading: const _SettingsIcon(Icons.battery_saver_outlined),
        title: Text(t.backgroundReliability),
        subtitle: Text(status),
      ),
      if (feedback case final message?)
        Semantics(liveRegion: true, child: Text(message, style: hintStyle))
      else if (onOpenAppSettings != null)
        Text(
          t.isZh
              ? '切网后仍离线？在「应用详情」的耗电管理中检查后台运行权限。放宽限制可能增加耗电。'
              : 'Still offline after a network change? Check background use under App info → Battery. Fewer limits may increase battery use.',
          style: hintStyle,
        ),
      Wrap(spacing: 4, children: [
        TextButton(
          onPressed: onOpen,
          style: actionStyle,
          child: Text(t.openBackgroundBatterySettings),
        ),
        if (onOpenAppSettings case final openAppSettings?)
          TextButton(
            onPressed: openAppSettings,
            style: actionStyle,
            child: Text(t.isZh ? '应用详情' : 'App info'),
          ),
      ]),
    ]);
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
    if (visible) {
      unawaited(_read());
    } else {
      // A hidden window can return on a different network. Discard both
      // the displayed address and any read or write from the previous view.
      setState(() {
        _edit++;
        _outcome = null;
        _matrix = null;
      });
    }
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
    if (edit != _edit) {
      if (_outcome == null) unawaited(_read());
      return;
    }
    _update(current);
    if (!_saving) _scheduleRead();
  }

  Future<void> _set(bool enabled) async {
    if (_saving || !_visible) return;
    _poll?.cancel();
    setState(() {
      _edit++;
      _saving = true;
    });
    final edit = _edit;
    final current = await widget.inspections.setLanProxySharing(enabled);
    if (!mounted) return;
    _saving = false;
    if (edit != _edit) {
      unawaited(_read());
      return;
    }
    _update(current);
    if (enabled && current.status?.address != null && context.t.isDesktop) {
      // Reveal the new endpoint after an explicit toggle. Status polls
      // and delayed responses from a superseded edit never take focus.
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (!mounted || !_visible || edit != _edit || _matrix == null) return;
        unawaited(Scrollable.ensureVisible(context,
            duration: const Duration(milliseconds: 200),
            curve: Curves.easeOut,
            alignmentPolicy: ScrollPositionAlignmentPolicy.keepVisibleAtEnd));
      });
    }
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
    if (!_visible || _saving || _outcome?.status?.address == null) return;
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
            leading: const _SettingsIcon(Icons.lan_outlined),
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
            secondary: const _SettingsIcon(Icons.lan_outlined),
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
  });

  final IconData icon;
  final String title;
  final String summary;
  final List<String> paragraphs;
  final bool initiallyExpanded;

  @override
  Widget build(BuildContext context) {
    return ExpansionTile(
      initiallyExpanded: initiallyExpanded,
      // Measure the expanded content first. Otherwise the bottom rows can
      // open entirely below the viewport, with only the chevron changing.
      expansionAnimationStyle: AnimationStyle.noAnimation,
      onExpansionChanged: (expanded) {
        if (!expanded) return;
        WidgetsBinding.instance.addPostFrameCallback((_) {
          if (!context.mounted) return;
          final viewport = Scrollable.maybeOf(context);
          if (viewport == null) return;
          final taller =
              (context.size?.height ?? 0) > viewport.position.viewportDimension;
          Scrollable.ensureVisible(
            context,
            alignmentPolicy: taller
                ? ScrollPositionAlignmentPolicy.explicit
                : ScrollPositionAlignmentPolicy.keepVisibleAtEnd,
            duration: ExperienceMotion.transition(context),
            curve: ExperienceMotion.curve,
          );
        });
      },
      tilePadding: EdgeInsets.zero,
      leading: _SettingsIcon(icon),
      title: Text(title),
      subtitle: Text(summary),
      shape: const Border(),
      collapsedShape: const Border(),
      childrenPadding: const EdgeInsets.only(top: 4, bottom: 16),
      expandedCrossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        for (var index = 0; index < paragraphs.length; index += 1) ...[
          Text(paragraphs[index],
              style: Theme.of(context)
                  .textTheme
                  .bodyMedium
                  ?.copyWith(height: 1.6)),
          if (index + 1 < paragraphs.length) const SizedBox(height: 8),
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
      padding: const EdgeInsets.symmetric(vertical: 8),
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
                const _SettingsIcon(Icons.language_rounded),
                const SizedBox(width: 12),
                Flexible(
                  child: Text(
                    t.languageSetting,
                    style: Theme.of(context)
                        .textTheme
                        .titleMedium
                        ?.copyWith(fontSize: 15, height: 1.36),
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
