import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart' show RenderAbstractViewport;
import 'package:crypto/crypto.dart';

import '../app_strings.dart';
import '../app/netpilot_theme.dart';
import '../design/atlas_sections.dart';
import '../design/experience_components.dart';
import '../design/netpilot_haptics.dart';
import '../design/technical_details.dart';
import '../diagnostics/value_formatters.dart' show formatUnixTimestampMinute;
import '../design/connection_controls.dart';
import '../bridge/control_v1_errors.dart';
import '../bridge/control_v1_transport.dart' show readPlatformClipboardText;
import '../bridge/android_launch_handoff.dart' show AndroidSubscriptionHandoff;
import '../bridge/daily_use_models.dart';
import '../bridge/models.dart';
import '../bridge/subscription_url_prefill.dart';
import '../bridge/gen/netpilot/v1/common.pb.dart' as common;
import '../config/config_widgets.dart' show ProfileImportAssessmentCard;
import 'profile_empty_panel.dart';
import 'profile_import_presentation.dart';
import 'profile_name_presentation.dart';
import 'profile_update_changes.dart';
import 'profile_update_settings_review.dart';
import 'subscription_share_button.dart';

enum ProfileMaintenanceSection { updates, backups, history }

/// Creation routes never offer replacement of an existing profile.
enum ProfileCreationSource { subscription, backup }

enum _PasteIssue { empty, unreadable, invalid }

enum _ProfileOperation {
  load,
  importSubscription,
  updateSubscription,
  editSubscription,
  subscriptionChecks,
  exportBackup,
  exportRawYaml,
  restoreBackup,
  restoreRevision,
  querySave,
}

typedef ProfileBackupExporter = Future<ExportDiagnosticsResultView> Function(
    String content, String fileName);

enum _SubscriptionCheckPhase { reading, saving, ready, unconfirmed }

class _SubscriptionChecks {
  const _SubscriptionChecks(this.source, this.phase,
      {this.lastConfirmed, this.changeNotConfirmed = false});

  final ProfileSubscriptionSource source;
  final _SubscriptionCheckPhase phase;
  final ProfileSubscriptionCheckSettingsView? lastConfirmed;
  final bool changeNotConfirmed;
}

/// The page retains the exact reviewed command until its durable outcome is
/// known. Refreshing after a commit never submits that command again.
class ProfileLifecyclePage extends StatefulWidget {
  const ProfileLifecyclePage(
      {super.key,
      required this.client,
      required this.profile,
      required this.pickFile,
      required this.releaseContent,
      required this.exportBackup,
      this.readSavedYaml,
      required this.onSaved,
      this.initialSection,
      this.reviewSubscriptionUpdate,
      this.creationSource,
      this.initialSubscription,
      this.scanSubscriptionQr,
      this.onConnectProfile,
      this.canChangeProfiles,
      this.authority,
      this.recoveringStartup = false,
      this.androidConnectionOwnerRulesAvailable = false,
      this.connectionControlsBuilder});
  final ProfileCreationSource? creationSource;
  final ({String url, String? name})? initialSubscription;
  final Future<AndroidSubscriptionHandoff?> Function(String language)?
      scanSubscriptionQr;
  final ProfileMaintenanceSection? initialSection;
  final ProfileSubscriptionReview? reviewSubscriptionUpdate;
  final ConnectionControlsBuilder? connectionControlsBuilder;
  final bool androidConnectionOwnerRulesAvailable;
  final bool recoveringStartup;
  final DailyUseClientPort client;
  final ProfileView? profile;
  final Future<PickedProfileView?> Function() pickFile;
  final Future<void> Function(ProfileContentLeaseView) releaseContent;
  final ProfileBackupExporter exportBackup;
  final Future<String> Function(ProfileView profile)? readSavedYaml;
  final Future<void> Function(RuntimeMutationCommit) onSaved;
  final Future<void> Function(ProfileView profile)? onConnectProfile;

  /// Live tunnel authority for actions that write the profile catalog.
  final bool Function()? canChangeProfiles;
  final Listenable? authority;

  @override
  State<ProfileLifecyclePage> createState() => _ProfileLifecyclePageState();
}

class _ProfileLifecyclePageState extends State<ProfileLifecyclePage>
    with WidgetsBindingObserver {
  ProfileLifecycleView? _lifecycle;
  _SubscriptionChecks? _subscriptionChecks;
  ProfileMaintenanceSection _section = ProfileMaintenanceSection.updates;
  String? _profileId;
  String? _sourceName;
  String? _pendingSourceName;
  int _ownerEpoch = 0;
  int? _pendingOwnerEpoch;
  bool _reloadAfterBusy = false;
  bool _busy = false;
  bool _initialLoadScheduled = true;
  final _outcomeKey = GlobalKey();
  String? _message;
  bool _failed = false;
  bool _profileUnavailable = false;
  ProfileUpdateView? _pendingUpdate;
  ({
    String profileId,
    String revision,
    String url,
    bool trustedLanHttps
  })? _pendingSubscription;
  NetPilotMutationHandle? _pendingHandle;
  final _importName = _SubscriptionImportController();
  final _importUrl = _SubscriptionImportController();
  late TextEditingValue _previousImportUrl;
  bool _importNameWasEdited = false;
  bool _importLinkUnwrapped = false;
  Object? _clipboardRead;
  _PasteIssue? _pasteIssue;
  bool _importTrustedLanHttps = false;
  String? _importTrustedLanUrl;
  bool _scanningSubscriptionQr = false;
  String? _createdProfileName;
  String? _createdProfileId;

  String _t(String zh, String en) =>
      context.appLanguage == AppLanguage.zh ? zh : en;

  bool get _profileMutationBlocked => widget.canChangeProfiles?.call() == false;

  Widget _profileMutationHint() => ExperienceInfoStrip(
        child: Text(widget.recoveringStartup
            ? _t(
                '正在确认配置和待处理操作…', 'Checking the profile and pending operations…')
            : _t('VPN 断开后可修改配置。',
                'Changes are available once the VPN is confirmed disconnected.')),
      );

  Future<T?> _showDialog<T>(
          {required BuildContext context, required WidgetBuilder builder}) =>
      showDialog<T>(
          context: context,
          builder: (context) => connectionAwareDialog(context,
              controlsBuilder: widget.connectionControlsBuilder,
              child: builder(context)));

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _profileId = widget.profile?.id;
    _sourceName = widget.profile?.sourceName;
    if (widget.profile == null) _section = ProfileMaintenanceSection.backups;
    _section = widget.initialSection ?? _section;
    final initialSubscription = widget.initialSubscription;
    if (initialSubscription != null &&
        _subscriptionUri(initialSubscription.url) != null) {
      _importUrl.text = initialSubscription.url;
      _importName.text = initialSubscription.name ?? '';
    }
    _previousImportUrl = _importUrl.value;
    _importUrl.addListener(_onImportUrlEdit);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted) return;
      _initialLoadScheduled = false;
      if (widget.creationSource == null) {
        unawaited(_loadInitial());
      }
    });
  }

  bool get _canPasteSubscription =>
      widget.creationSource == ProfileCreationSource.subscription &&
      _importUrl.text.isEmpty &&
      !_profileMutationBlocked &&
      !_scanningSubscriptionQr &&
      !_busy &&
      _pendingHandle == null &&
      _createdProfileName == null;

  Future<void> _pasteClipboardSubscription() async {
    if (!_canPasteSubscription || _clipboardRead != null) return;
    // Never cache clipboard contents across app switches. A later edit, even
    // one followed by Clear, invalidates the in-flight result.
    final epoch = _ownerEpoch;
    final token = Object();
    setState(() {
      _clipboardRead = token;
      _pasteIssue = null;
    });
    SubscriptionPrefillCandidate? candidate;
    _PasteIssue? issue;
    var unwrapped = false;
    try {
      final copied =
          await readPlatformClipboardText().timeout(const Duration(seconds: 5));
      if (copied == null || copied.trim().isEmpty) {
        issue = _PasteIssue.empty;
      } else {
        candidate = parseSubscriptionPrefillInput(copied);
        if (candidate == null) {
          issue = _PasteIssue.invalid;
        } else {
          unwrapped = candidate.url != copied.trim();
        }
      }
    } catch (_) {
      issue = _PasteIssue.unreadable;
    }
    if (!mounted || _clipboardRead != token) return;
    setState(() => _clipboardRead = null);
    if (epoch != _ownerEpoch ||
        !_canPasteSubscription ||
        ModalRoute.isCurrentOf(context) == false) {
      return;
    }
    if (candidate == null) {
      setState(() => _pasteIssue = issue);
      return;
    }
    _prefillSubscription(candidate, unwrapped: unwrapped);
    unawaited(const NetPilotHaptics().selectionClick());
  }

  void _setImportUrl(String url) {
    // The controller notifies synchronously. Record our own replacement before
    // listeners run so it cannot be confused with a second user edit.
    _previousImportUrl = TextEditingValue(
      text: url,
      selection: TextSelection.collapsed(offset: url.length),
    );
    _importUrl.value = _previousImportUrl;
  }

  void _prefillSubscription(SubscriptionPrefillCandidate candidate,
      {bool unwrapped = false}) {
    // Replace suggestions from earlier links, never a name the user typed.
    if (!_importNameWasEdited || _importName.text.trim().isEmpty) {
      _importName.text = candidate.suggestedName ?? '';
      _importNameWasEdited = false;
    }
    _setImportUrl(candidate.url);
    _subscriptionUrlEdited(unwrapped: unwrapped);
  }

  void _subscriptionUrlEdited({bool unwrapped = false}) => setState(() {
        _clipboardRead = null;
        _pasteIssue = null;
        // A failed download described the previous URL, not this edit.
        if (!_busy &&
            _pendingHandle == null &&
            _createdProfileName == null &&
            _failed) {
          _message = null;
          _failed = false;
        }
        _importLinkUnwrapped = unwrapped;
        if (_importTrustedLanUrl != _importUrl.text.trim()) {
          _importTrustedLanHttps = false;
          _importTrustedLanUrl = null;
        }
      });

  void _onImportUrlEdit() {
    final oldValue = _previousImportUrl;
    final next = _importUrl.value;
    _previousImportUrl = next;
    if (oldValue.text == next.text) return;
    final selection = oldValue.selection;
    final replacesField = oldValue.text.trim().isEmpty ||
        (selection.isValid &&
            selection.start == 0 &&
            selection.end == oldValue.text.length);
    if (next.composing.isCollapsed && replacesField) {
      final link = parseInstallLinkPrefillInput(next.text);
      if (link != null) {
        _prefillSubscription(link, unwrapped: true);
        return;
      }
    }
    if (!_importNameWasEdited && (replacesField || next.text.isEmpty)) {
      _importName.clear();
    }
    _subscriptionUrlEdited();
  }

  String _submitImportUrl(String text) {
    final trimmed = text.trim();
    if (RegExp(r'^(clash|netpilot)://', caseSensitive: false)
        .hasMatch(trimmed)) {
      final link = parseInstallLinkPrefillInput(text);
      if (link != null) {
        _prefillSubscription(link, unwrapped: true);
        return link.url;
      }
    }
    return trimmed;
  }

  Future<void> _scanSubscriptionQr() async {
    final scan = widget.scanSubscriptionQr;
    if (scan == null ||
        _scanningSubscriptionQr ||
        _profileMutationBlocked ||
        _busy ||
        _pendingHandle != null) {
      return;
    }
    FocusScope.of(context).unfocus();
    unawaited(const NetPilotHaptics().selection());
    final epoch = _ownerEpoch;
    final previous = _importUrl.text;
    setState(() {
      _clipboardRead = null;
      _pasteIssue = null;
      _scanningSubscriptionQr = true;
    });
    try {
      final result =
          await scan(context.appLanguage == AppLanguage.zh ? 'zh' : 'en');
      if (result == null ||
          !mounted ||
          epoch != _ownerEpoch ||
          previous != _importUrl.text ||
          _profileMutationBlocked ||
          _busy ||
          _pendingHandle != null ||
          ModalRoute.isCurrentOf(context) == false) {
        return;
      }
      _prefillSubscription((url: result.url, suggestedName: result.name));
    } catch (_) {
      if (mounted) {
        ScaffoldMessenger.maybeOf(context)?.showSnackBar(
            SnackBar(content: Text(_t('无法打开扫码', 'Could not open QR scanner'))));
      }
    } finally {
      if (mounted) setState(() => _scanningSubscriptionQr = false);
    }
  }

  Future<void> _loadInitial() async {
    final epoch = _ownerEpoch;
    final requested = widget.reviewSubscriptionUpdate;
    await _run(_load, operation: _ProfileOperation.load);
    if (!mounted || epoch != _ownerEpoch || requested == null) return;
    final checks = _currentSubscriptionChecks;
    if (_lifecycle?.httpsSubscriptionSource == requested.source &&
        (!requested.requireAvailableUpdate ||
            (checks?.phase == _SubscriptionCheckPhase.ready &&
                checks?.source == requested.source &&
                checks?.lastConfirmed?.hasAvailableUpdate == true))) {
      await _run(_checkSubscription,
          operation: _ProfileOperation.updateSubscription);
    }
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _importName.dispose();
    _importUrl.dispose();
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state != AppLifecycleState.resumed && _clipboardRead != null) {
      setState(() => _clipboardRead = null);
    }
    if (state == AppLifecycleState.resumed &&
        widget.creationSource == null &&
        _section == ProfileMaintenanceSection.updates &&
        _lifecycle?.subscription?.sourceId.isNotEmpty == true &&
        _pendingHandle == null &&
        !_busy) {
      unawaited(_refreshSubscriptionCheckSettings());
    }
  }

  @override
  void didUpdateWidget(ProfileLifecyclePage oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.profile?.id != widget.profile?.id ||
        oldWidget.client != widget.client) {
      _ownerEpoch++;
      _profileId = widget.profile?.id;
      _sourceName = widget.profile?.sourceName;
      _lifecycle = null;
      _subscriptionChecks = null;
      _subscriptionCheckRequest++;
      if (_busy) {
        _reloadAfterBusy = true;
      } else {
        unawaited(_run(_load, operation: _ProfileOperation.load));
      }
    } else if (oldWidget.profile?.sourceName != widget.profile?.sourceName &&
        widget.profile?.id == _profileId) {
      _sourceName = widget.profile?.sourceName;
    }
  }

  Future<void> _load() async {
    final id = _profileId;
    final epoch = _ownerEpoch;
    final lifecycle =
        id == null ? null : await widget.client.profileLifecycle(id);
    if (lifecycle != null && lifecycle.profileId != id) {
      throw const FormatException(
          'configuration lifecycle belongs to another profile');
    }
    if (!mounted || epoch != _ownerEpoch) return;
    setState(() => _lifecycle = lifecycle);
    if (widget.creationSource == null) {
      await _refreshSubscriptionCheckSettings();
    }
  }

  int _subscriptionCheckRequest = 0;

  ProfileSubscriptionSource? get _subscriptionCheckSource {
    final lifecycle = _lifecycle;
    final subscription = lifecycle?.subscription;
    if (widget.client is! ProfileSubscriptionCheckClientPort ||
        lifecycle == null ||
        subscription == null ||
        subscription.trustedLanHttps ||
        subscription.sourceId.isEmpty) {
      return null;
    }
    return (
      profileId: lifecycle.profileId,
      urlSha256: subscription.urlSha256,
      sourceId: subscription.sourceId,
    );
  }

  _SubscriptionChecks? get _currentSubscriptionChecks {
    final state = _subscriptionChecks;
    return state?.source == _subscriptionCheckSource ? state : null;
  }

  bool _ownsSubscriptionCheck(ProfileSubscriptionSource source, int request) =>
      mounted &&
      request == _subscriptionCheckRequest &&
      source == _subscriptionCheckSource;

  Future<ProfileSubscriptionCheckSettingsView?> _requestSubscriptionChecks(
      ProfileSubscriptionSource source,
      {bool? enabled}) async {
    final client = widget.client as ProfileSubscriptionCheckClientPort;
    final result = await client.subscriptionCheckSettings(
        source.profileId, source.urlSha256, source.sourceId,
        enabled: enabled);
    if (result != null &&
        (result.profileId != source.profileId ||
            result.urlSha256 != source.urlSha256 ||
            result.sourceId != source.sourceId ||
            (enabled != null && result.enabled != enabled))) {
      throw const FormatException('subscription check result did not match');
    }
    return result;
  }

  Future<void> _refreshSubscriptionCheckSettings() async {
    final source = _subscriptionCheckSource;
    final request = ++_subscriptionCheckRequest;
    final previous = _currentSubscriptionChecks?.lastConfirmed;
    if (source == null) {
      setState(() => _subscriptionChecks = null);
      return;
    }
    setState(() => _subscriptionChecks = _SubscriptionChecks(
        source, _SubscriptionCheckPhase.reading,
        lastConfirmed: previous));
    await _readSubscriptionChecks(source, request, previous);
  }

  Future<void> _readSubscriptionChecks(
    ProfileSubscriptionSource source,
    int request,
    ProfileSubscriptionCheckSettingsView? previous, {
    bool? requestedValue,
  }) async {
    _SubscriptionChecks? next;
    try {
      final settings = await _requestSubscriptionChecks(source);
      if (settings != null) {
        next = _SubscriptionChecks(
          source,
          _SubscriptionCheckPhase.ready,
          lastConfirmed: settings,
          changeNotConfirmed:
              requestedValue != null && settings.enabled != requestedValue,
        );
      } else if (previous != null) {
        next = _SubscriptionChecks(source, _SubscriptionCheckPhase.unconfirmed,
            lastConfirmed: previous);
      }
    } catch (_) {
      next = _SubscriptionChecks(source, _SubscriptionCheckPhase.unconfirmed,
          lastConfirmed: previous);
    }
    if (!_ownsSubscriptionCheck(source, request)) return;
    setState(() => _subscriptionChecks = next);
  }

  Future<void> _setSubscriptionChecks(bool enabled) async {
    final current = _currentSubscriptionChecks;
    final previous = current?.lastConfirmed;
    if (current == null ||
        current.phase != _SubscriptionCheckPhase.ready ||
        previous == null ||
        previous.enabled == enabled) {
      return;
    }
    final source = current.source;
    final request = ++_subscriptionCheckRequest;
    setState(() => _subscriptionChecks = _SubscriptionChecks(
        source, _SubscriptionCheckPhase.saving,
        lastConfirmed: previous));
    try {
      final settings =
          await _requestSubscriptionChecks(source, enabled: enabled);
      if (!_ownsSubscriptionCheck(source, request)) return;
      if (settings == null) {
        throw const FormatException('subscription check write not confirmed');
      }
      setState(() => _subscriptionChecks = _SubscriptionChecks(
          source, _SubscriptionCheckPhase.ready,
          lastConfirmed: settings));
    } catch (_) {
      if (!_ownsSubscriptionCheck(source, request)) return;
      await _readSubscriptionChecks(source, request, previous,
          requestedValue: enabled);
    }
  }

  void _selectionChanged() {
    if (!mounted) return;
    setState(() {
      _failed = true;
      _message = _t('当前配置已变化。这次预览未应用；请针对当前配置重新预览。',
          'The selected configuration changed. This preview was not applied; review the current configuration again.');
    });
  }

  Future<void> _releaseQuietly(ProfileContentLeaseView? lease) async {
    if (lease == null) return;
    try {
      await widget.releaseContent(lease);
    } catch (_) {/* Host lease expiry remains the fallback. */}
  }

  void _clearPending() {
    _pendingHandle = null;
    _pendingUpdate = null;
    _pendingSubscription = null;
    _pendingSourceName = null;
    _pendingOwnerEpoch = null;
  }

  // Only a non-retryable Core failure returned by replaying the original
  // typed mutation establishes this missing-target rejection. A missing
  // journal query, Host lookup or unclassified error remains unresolved.
  bool _coreTargetMissing(Object error) =>
      error is NetPilotControlV1Exception &&
      !error.retryable &&
      error.origin == common.ErrorOrigin.ERROR_ORIGIN_CORE &&
      error.code == common.ErrorCode.ERROR_CODE_NOT_FOUND;

  bool _terminalRejection(Object error) =>
      _coreTargetMissing(error) &&
          (_pendingUpdate?.profileId != null || _pendingSubscription != null) ||
      error is NetPilotControlV1Exception &&
          !error.retryable &&
          const {
            common.ErrorCode.ERROR_CODE_CONFLICT,
            common.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
            common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
          }.contains(error.code);

  static final _ruleField = RegExp(
      r'^profile_lifecycle\.(?:sub-rules\[([0-9]{1,6})\]\.)?rules\[([0-9]{1,6})\]$');
  static final _proxyGroupField = RegExp(
      r'^profile_lifecycle\.proxy-groups(?:\[([0-9]{1,6})\](?:\.(proxies|use|empty-fallback)(?:\[([0-9]{1,6})\])?)?)?$');

  String? _configurationFieldMessage(NetPilotControlV1Exception error) {
    for (final field in error.fieldViolations.keys) {
      if (field == 'profile_lifecycle.backup_size') {
        return _t('配置与需要保留的设置合计超过 4 MiB 备份上限。请减少附加规则或缩小配置后重新预览。',
            'The configuration and retained settings exceed the 4 MiB backup limit. Reduce extra rules or use a smaller configuration, then preview again.');
      }
      final group = _proxyGroupField.firstMatch(field);
      if (group != null) return _proxyGroupMessage(group);
      final match = _ruleField.firstMatch(field);
      if (match == null) continue;
      final rule = int.parse(match[2]!) + 1;
      final block = match[1];
      if (block == null) {
        return _t('请检查主规则列表中的第 $rule 条规则，确认引用的出口或子规则已在配置中定义。',
            'Check main rule $rule. Verify that the referenced outbound or sub-rule is defined in the configuration.');
      }
      final table = int.parse(block) + 1;
      return _t('请检查第 $table 个子规则块中的第 $rule 条规则，确认引用的出口或子规则已在配置中定义。',
          'Check rule $rule in sub-rule block $table. Verify that the referenced outbound or sub-rule is defined in the configuration.');
    }
    return null;
  }

  String _proxyGroupMessage(RegExpMatch match) {
    final groupIndex = match[1];
    if (groupIndex == null) {
      return _t('请确认 proxy-groups 是代理组列表。',
          'Check that proxy-groups contains a list of proxy groups.');
    }
    final group = int.parse(groupIndex) + 1;
    final entryIndex = match[3];
    final entry = entryIndex == null ? null : int.parse(entryIndex) + 1;
    return switch ((match[2], entry)) {
      ('proxies', final int entry) => _t(
          '请检查第 $group 个代理组中 proxies 的第 $entry 项，确认引用的节点或代理组已定义。',
          'Check proxies entry $entry in proxy group $group. Verify that the named proxy or group is defined.'),
      ('use', final int entry) => _t(
          '请检查第 $group 个代理组中 use 的第 $entry 项，确认引用的提供者已在 proxy-providers 中定义。',
          'Check use entry $entry in proxy group $group. Verify that the named provider is defined in proxy-providers.'),
      ('empty-fallback', _) => _t(
          '请检查第 $group 个代理组的 empty-fallback，选择已有节点或内置出口。',
          'Check empty-fallback in proxy group $group. Choose an existing proxy or built-in outbound.'),
      _ => _t('请检查第 $group 个代理组的 YAML 结构和选项类型。',
          'Check the YAML structure and option types of proxy group $group.'),
    };
  }

  String _failureMessage(Object error, _ProfileOperation operation) {
    if (_pendingHandle != null) {
      return _t('暂时无法确认是否已保存。已保留你的选择，点「查询保存结果」可继续查看这次保存。',
          'The query has not confirmed the save outcome yet. Your selection is still here. Tap “Check save outcome” to try again.');
    }
    if (operation == _ProfileOperation.restoreBackup &&
        error is ProfileFilePickerTimedOut) {
      return context.t.profileFilePickerTimedOut;
    }
    if (operation == _ProfileOperation.restoreBackup &&
        error is ProfileFilePickerExpired) {
      return context.t.profileFilePickerExpired;
    }
    if (operation == _ProfileOperation.restoreBackup &&
        error is NetPilotControlV1Exception &&
        error.origin == common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST) {
      final fileFailure = switch (error.activityRequestBrokerCode) {
        'ACTIVITY_REF_EXPIRED' => context.t.profileFilePickerExpired,
        'PROFILE_FILE_TOO_LARGE' => context.t.profileBackupFileTooLarge,
        'PROFILE_FILE_SOURCE_INVALID' => _t(
            '所选文件类型或内容无法读取。请重新选择 YAML 或 NetPilot 配置备份，当前配置未更改。',
            'The selected file type or content cannot be read. Select a YAML file or NetPilot backup again; the current configuration is unchanged.'),
        'PROFILE_FILE_PERMISSION_DENIED' =>
          context.t.profileFilePermissionDenied,
        'PROFILE_FILE_READ_TIMEOUT' => _t('读取所选文件超时。请确认文件可访问后重新选择，当前配置未更改。',
            'Reading the selected file timed out. Check that the file is accessible and select it again; the current configuration is unchanged.'),
        'PROFILE_FILE_READ_FAILED' || 'PROFILE_FILE_READER_UNAVAILABLE' => _t(
            '未能读取所选文件。请确认文件可访问后重新选择，当前配置未更改。',
            'The selected file could not be read. Check that it is accessible and select it again; the current configuration is unchanged.'),
        'PROFILE_FILE_PICKER_UNAVAILABLE' || 'ACTIVITY_NOT_RESUMED' => _t(
            '暂时无法完成文件选择。请回到应用后重新选择，当前配置未更改。',
            'File selection could not complete. Return to the app and select the file again; the current configuration is unchanged.'),
        _ => null,
      };
      if (fileFailure != null) return fileFailure;
    }
    if (operation == _ProfileOperation.load) {
      return _t('暂时无法读取配置状态。请刷新重试，已保存的配置不受影响。',
          'Configuration state could not be loaded. Refresh to try again; saved configurations are unaffected.');
    }
    if (operation == _ProfileOperation.subscriptionChecks) {
      return _t('未能确认后台检查设置。请刷新查看当前状态。',
          'Could not confirm background check settings. Refresh to read the current setting.');
    }
    if ((operation == _ProfileOperation.importSubscription ||
            operation == _ProfileOperation.updateSubscription) &&
        error is NetPilotControlV1Exception) {
      final message = switch (error.subscriptionHttpFailure) {
        SubscriptionHttpFailure.auth => _t('订阅链接鉴权失败，请检查链接是否已过期。',
            'Subscription authentication failed. Check whether the link has expired.'),
        SubscriptionHttpFailure.notFound => _t('找不到该订阅，请检查链接是否正确。',
            'Subscription not found. Check that the link is correct.'),
        SubscriptionHttpFailure.rateLimited => _t('订阅请求过于频繁，请稍后重试。',
            'Too many subscription requests. Try again later.'),
        SubscriptionHttpFailure.serverError => _t('订阅服务器暂时无法处理请求，请稍后重试。',
            'The subscription server could not complete the request. Try again later.'),
        null => null,
      };
      if (message != null) return message;
    }
    if (operation == _ProfileOperation.exportBackup) {
      if (error is NetPilotControlV1Exception &&
          (error.code == common.ErrorCode.ERROR_CODE_CONFLICT ||
              error.code == common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION)) {
        return _t('配置已变化或暂时无法导出。请刷新当前配置后重新导出备份。',
            'The configuration changed or cannot be exported yet. Refresh the current configuration and export the backup again.');
      }
      return _t('未能确认备份已导出。请检查保存位置后重试，当前配置不受影响。',
          'The backup export could not be confirmed. Check the save location and try again; the current configuration is unaffected.');
    }
    if (operation == _ProfileOperation.exportRawYaml) {
      return _t('未能确认原 YAML 已导出。请检查当前配置和保存位置。',
          'YAML export could not be confirmed. Check the current profile and save location.');
    }
    if (_profileUnavailable) {
      return _t('目标配置已不存在，本次保存未应用。可以返回并重新选择配置；不要重新提交原操作。',
          'The target configuration no longer exists. This save was not applied. Return and choose a configuration; do not submit the original operation anew.');
    }
    if (error is FormatException ||
        error is NetPilotControlV1Exception &&
            error.code == common.ErrorCode.ERROR_CODE_INVALID_ARGUMENT) {
      if (error is NetPilotControlV1Exception &&
          error.origin == common.ErrorOrigin.ERROR_ORIGIN_CORE) {
        final detail = _configurationFieldMessage(error);
        if (detail != null) return detail;
      }
      return switch (operation) {
        _ProfileOperation.importSubscription ||
        _ProfileOperation.updateSubscription =>
          _t('订阅地址或内容未通过检查。这次内容未应用；请检查 HTTPS 地址和来源提供的配置。',
              'The subscription URL or content failed validation. This content was not applied. Check the HTTPS URL and the configuration supplied by the source.'),
        _ProfileOperation.editSubscription => _t('订阅地址未保存。请输入有效的 HTTPS 地址后重试。',
            'The subscription URL was not saved. Enter a valid HTTPS URL and try again.'),
        _ProfileOperation.restoreBackup => _t(
            '备份的格式或完整性检查未通过。这次内容未应用；请重新选择完整、兼容的备份文件。',
            'The backup failed its format or integrity check. This content was not applied. Select a complete, compatible backup file again.'),
        _ => _t('这次内容未通过检查，未应用到配置。请刷新后重新预览。',
            'This content failed validation and was not applied. Refresh and preview again.'),
      };
    }
    if (error is NetPilotControlV1Exception &&
        (error.code == common.ErrorCode.ERROR_CODE_CONFLICT ||
            error.code == common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION)) {
      if (operation == _ProfileOperation.editSubscription) {
        return _t('配置已变化，订阅地址未保存。请刷新当前配置后重新编辑地址。',
            'The configuration changed and the subscription URL was not saved. Refresh the current configuration and edit the URL again.');
      }
      return _t('配置已发生变化或应用条件不满足，这次操作未应用。请刷新当前配置并重新预览；不要重复应用旧预览。',
          'The configuration changed or apply requirements were not met. This operation was not applied. Refresh and preview again; do not reapply the old preview.');
    }
    return switch (operation) {
      _ProfileOperation.importSubscription => _t('订阅导入未完成。请检查网络和订阅地址，再重新下载并预览。',
          'Subscription import did not complete. Check the network and subscription URL, then download and preview again.'),
      _ProfileOperation.updateSubscription => _t(
          '订阅更新未完成，当前配置仍保留。请检查网络和订阅地址，稍后重新检查更新。',
          'Subscription update did not complete. The current configuration is retained. Check the network and subscription URL, then check for updates again later.'),
      _ProfileOperation.editSubscription => _t('订阅地址未能保存。请刷新确认当前地址后重试。',
          'The subscription URL could not be saved. Refresh to check the current URL, then try again.'),
      _ProfileOperation.restoreBackup => _t('备份恢复未完成，当前配置仍保留。请检查备份文件，再重新选择并预览。',
          'Backup restore did not complete. The current configuration is retained. Check the backup file, then select and preview it again.'),
      _ProfileOperation.restoreRevision => _t('历史版本恢复未完成，当前配置仍保留。请刷新历史版本后重新预览。',
          'The previous version could not be restored. The current configuration is retained. Refresh the version history and preview again.'),
      _ => _t('暂时无法确认保存结果。请刷新查看当前配置。',
          'The save outcome could not be confirmed. Refresh to inspect the current configuration.'),
    };
  }

  // The trigger may be far from the result, especially after a file picker
  // closes or the keyboard hides. Leave a visible card in place.
  void _revealOutcome() {
    if (_message == null) return;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted ||
          _busy ||
          _message == null ||
          ModalRoute.isCurrentOf(context) == false) {
        return;
      }
      final target = _outcomeKey.currentContext;
      final render = target?.findRenderObject();
      if (target == null || render == null || !render.attached) return;
      final position = Scrollable.of(target).position;
      final viewport = RenderAbstractViewport.of(render);
      if (position.pixels >= viewport.getOffsetToReveal(render, 1).offset &&
          position.pixels <= viewport.getOffsetToReveal(render, 0).offset) {
        return;
      }
      unawaited(Scrollable.ensureVisible(target,
          alignment:
              position.viewportDimension < render.paintBounds.height ? 0 : .3,
          duration: ExperienceMotion.transition(context),
          curve: ExperienceMotion.curve));
    });
  }

  // Reveal the retry button together with a failed import on short screens.
  Widget _outcome({Widget? action}) => Column(
          key: _outcomeKey,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (_message != null) ...[
              if (action != null) const SizedBox(height: 8),
              Semantics(
                  key: const Key('profile-maintenance-outcome'),
                  liveRegion: true,
                  child: ExperienceMessage(
                    tone: _failed
                        ? ExperienceTone.caution
                        : ExperienceTone.positive,
                    icon: _failed
                        ? Icons.info_outline
                        : Icons.check_circle_outline,
                    title: _failed
                        ? _t('需要处理', 'Needs attention')
                        : _t('操作结果', 'Operation result'),
                    body: _message,
                  )),
            ],
            if (action != null) ...[const SizedBox(height: 16), action],
          ]);

  Future<void> _run(Future<void> Function() action,
      {required _ProfileOperation operation}) async {
    if (_busy) return;
    final epoch = _ownerEpoch;
    setState(() {
      _busy = true;
      _message = null;
      _failed = false;
      _profileUnavailable = false;
    });
    try {
      await action();
    } on NetPilotMutationPendingException catch (error) {
      _pendingHandle = error.handle;
      if (mounted) {
        setState(() {
          _failed = true;
          _message = _t('保存结果待确认。请查询这次操作的结果，避免重复保存。',
              'The save outcome is pending. Check this operation before saving again.');
        });
      }
    } catch (error) {
      _profileUnavailable = _coreTargetMissing(error) &&
          (_pendingUpdate?.profileId != null || _pendingSubscription != null);
      if (_pendingHandle != null && _terminalRejection(error)) {
        final retained = _pendingUpdate?.contentLease;
        _clearPending();
        await _releaseQuietly(retained);
      } else if (_pendingHandle == null) {
        _clearPending();
      }
      // A file export has no configuration commit to reconcile for a new owner.
      final exporting = operation == _ProfileOperation.exportBackup ||
          operation == _ProfileOperation.exportRawYaml;
      if (mounted && (!exporting || epoch == _ownerEpoch)) {
        setState(() {
          _failed = true;
          _message = _failureMessage(error, operation);
        });
      }
    } finally {
      if (mounted) {
        setState(() => _busy = false);
        _revealOutcome();
        if (_reloadAfterBusy) {
          _reloadAfterBusy = false;
          // Preserve the action outcome while loading the newly selected owner.
          try {
            await _load();
          } catch (_) {/* Refresh remains available. */}
        }
      }
    }
  }

  Future<void> _committed(RuntimeMutationCommit commit) async {
    final ownsSelection =
        _pendingOwnerEpoch == null || _pendingOwnerEpoch == _ownerEpoch;
    final retained =
        _pendingHandle == null ? null : _pendingUpdate?.contentLease;
    final reviewedSourceName = _pendingSourceName;
    final createdProfile = widget.creationSource != null &&
        _pendingUpdate != null &&
        _pendingUpdate!.profileId == null;
    _clearPending();
    if (createdProfile) {
      _createdProfileId = commit.profileId;
      _createdProfileName =
          reviewedSourceName ?? widget.profile?.sourceName ?? '';
      _setImportUrl('');
    }
    if (ownsSelection) {
      _profileId = commit.profileId;
      _sourceName = reviewedSourceName ?? _sourceName;
      _lifecycle = null;
      _ownerEpoch++;
    }
    await _releaseQuietly(retained);
    if (mounted) {
      setState(() {
        _message = ownsSelection
            ? _t('配置已保存。正在更新显示与连接状态。',
                'Configuration saved. Refreshing the displayed and connection state.')
            : _t('先前配置的保存结果已确认。正在刷新当前所选配置。',
                'The earlier configuration save is confirmed. Refreshing the current selection.');
      });
    }
    try {
      await widget.onSaved(commit);
      await _load();
    } catch (_) {
      if (mounted) {
        setState(() {
          _failed = true;
          _message = _t('配置已保存，但状态刷新失败。请刷新查看，勿重复保存。',
              'Configuration was saved, but refresh failed. Refresh to inspect it; do not save again.');
        });
      }
    }
  }

  Future<bool> _confirm(
          {required String title,
          required Widget content,
          String? confirmLabel,
          bool changesProfile = false}) async =>
      await _showDialog<bool>(
          context: context,
          builder: (context) {
            Widget dialog(BuildContext context) {
              final blocked = changesProfile && _profileMutationBlocked;
              return AlertDialog(
                scrollable: true,
                insetPadding:
                    const EdgeInsets.symmetric(horizontal: 16, vertical: 20),
                titlePadding: const EdgeInsets.fromLTRB(20, 20, 20, 8),
                contentPadding: const EdgeInsets.fromLTRB(20, 4, 20, 12),
                actionsPadding: const EdgeInsets.fromLTRB(12, 6, 14, 14),
                title: Text(title),
                // AlertDialog already scrolls its body. Keep one viewport so a
                // drag starting over a detail row can reach the whole review.
                content: SizedBox(
                  width: changesProfile ? 468 : null,
                  child: changesProfile
                      ? Column(
                          crossAxisAlignment: CrossAxisAlignment.stretch,
                          mainAxisSize: MainAxisSize.min,
                          spacing: 12,
                          children: [
                            if (blocked) _profileMutationHint(),
                            content
                          ],
                        )
                      : content,
                ),
                actions: [
                  TextButton(
                      onPressed: () => Navigator.pop(context, false),
                      child: Text(_t('取消', 'Cancel'))),
                  FilledButton(
                      onPressed:
                          blocked ? null : () => Navigator.pop(context, true),
                      child: Text(confirmLabel ?? _t('确认应用', 'Apply'))),
                ],
              );
            }

            final authority = widget.authority;
            return changesProfile && authority != null
                ? ListenableBuilder(
                    listenable: authority,
                    builder: (context, _) => dialog(context),
                  )
                : dialog(context);
          }) ??
      false;

  Future<void> _review(ProfileUpdateView command) async {
    final epoch = _ownerEpoch;
    // Only the exact replacement owner can supply a baseline. A create or
    // restore-as-new must never describe the selected profile as deleted.
    final before = command.profileId != null &&
            command.profileId == _profileId &&
            command.profileId == widget.profile?.id
        ? widget.profile
        : null;
    bool reviewOwnerIsCurrent() =>
        epoch == _ownerEpoch &&
        (before == null ||
            widget.profile?.id == before.id &&
                widget.profile?.contentSha256 == before.contentSha256 &&
                widget.profile?.configHash == before.configHash);
    final preview = await widget.client.previewProfileUpdate(command);
    if (!mounted) return;
    if (!reviewOwnerIsCurrent()) {
      _selectionChanged();
      return;
    }
    if (command.profileId != null &&
        command.kind == ProfileUpdateKindView.yaml &&
        command.subscriptionUrlSha256.isNotEmpty &&
        preview.warnings.length == 1 &&
        preview.warnings.single == 'subscription_content_unchanged') {
      await _load();
      if (!mounted || !reviewOwnerIsCurrent()) return;
      setState(() => _message = _t('订阅内容与当前配置相同。',
          'The subscription matches the current configuration.'));
      return;
    }
    final changes =
        profileUpdateChanges(before: before, after: preview.profile);
    final compatibility = profileImportPresentation(preview.profile,
        androidConnectionOwnerRulesAvailable:
            widget.androidConnectionOwnerRulesAvailable);
    final creation = command.profileId == null;
    final requiresGrantReview = preview.warnings.any(const {
      'current_enhancement_grants_require_review',
      'restored_enhancement_inputs_require_review',
    }.contains);
    final extraRules = preview.restoredRuleCount == 1
        ? '1 extra rule'
        : '${preview.restoredRuleCount} extra rules';
    final accepted = await _confirm(
        changesProfile: true,
        title: widget.creationSource != null
            ? _t('导入预览', 'Import preview')
            : _t('确认配置变化', 'Review configuration changes'),
        confirmLabel:
            widget.creationSource != null ? _t('保存配置', 'Save profile') : null,
        content: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            mainAxisSize: MainAxisSize.min,
            children: [
              _reviewIdentity(preview.profile.sourceName,
                  creation: creation, requiresGrantReview: requiresGrantReview),
              const SizedBox(height: 12),
              if (compatibility.ownerRules != null ||
                  compatibility.readiness ==
                      ProfileImportReadiness.androidVpnBlocked) ...[
                ProfileImportAssessmentCard(presentation: compatibility),
                const SizedBox(height: 12),
              ],
              _metadataReview(changes, isCreation: creation),
              const SizedBox(height: 12),
              Text(
                  command.newSubscriptionUrl.isNotEmpty
                      ? _t('一并保存订阅地址。使用默认选路策略，不继承其他配置的自定义规则。',
                          'Saves the subscription URL and uses default routing. Custom rules from other profiles are not inherited.')
                      : preview.preservesUserConfiguration
                          ? _t('保留当前策略、覆盖规则和应用分流。',
                              'Keeps your policies, rule overrides and app selection.')
                          : _t(
                              command.kind == ProfileUpdateKindView.revision
                                  ? '恢复历史版本中的策略、${preview.restoredRuleCount} 条附加规则和应用范围。'
                                  : '恢复备份中的策略、${preview.restoredRuleCount} 条附加规则和应用范围。',
                              command.kind == ProfileUpdateKindView.revision
                                  ? 'Restore the previous version’s policy, $extraRules, and application scope.'
                                  : 'Restore the backup’s policy, $extraRules, and application scope.'),
                  style: Theme.of(context)
                      .textTheme
                      .bodySmall
                      ?.copyWith(height: 1.5, color: NetPilotTheme.graphMuted)),
              const SizedBox(height: 12),
              ProfileUpdateSettingsReview(
                  preview: preview,
                  comparesExisting: command.profileId != null),
              if (preview.restoredRepairInputCount > 0) ...[
                const SizedBox(height: 12),
                Text(_t(
                    '同时恢复 ${preview.restoredRepairInputCount} 条访问修复配置。恢复后请到规则页重新对照线路并确认，才能生效。',
                    'Restore ${preview.restoredRepairInputCount} access repair inputs. In Rules, compare current routes and review them before enabling.')),
              ],
              if (preview.warnings.isNotEmpty) ...[
                const SizedBox(height: 12),
                ...preview.warnings
                    .where((v) =>
                        v != 'restored_repairs_require_verification' &&
                        v != 'subscription_content_unchanged')
                    .take(12)
                    .map((warning) => Text(switch (warning) {
                          'routing_policy_requires_review' => _t('当前策略需要重新确认。',
                              'Review the current routing policy.'),
                          'current_enhancement_grants_require_review'
                              when command.kind == ProfileUpdateKindView.yaml =>
                            _t('更新后，范围已变化的增强授权将暂停。请在规则页重新审阅并确认。',
                                'The update pauses routing permissions whose scope changed. Review them again in Rules.'),
                          'current_enhancement_grants_require_review' => _t(
                              '恢复会暂停此配置已生效的增强授权。请在规则页重新审阅并确认。',
                              'Restoring pauses active enhancement permissions for this configuration. Review and confirm them again in Rules.'),
                          'restored_enhancement_inputs_require_review' => _t(
                              command.profileId != null
                                  ? '恢复的增强记录需要重新审阅。若要审阅相同范围，先在规则页明确结束此配置的待审阅状态，再重新选择、预览并确认。'
                                  : '历史增强来源仅作为待审阅记录保留。若要审阅相同范围，先到规则页明确结束此配置的待审阅状态，再从当前配置重新选择、预览并确认；撤销历史会保留，来源配置的授权不受影响。恢复备份不会自动授权。',
                              command.profileId != null
                                  ? 'Restored enhancement records require review. To review the same scope, first end its pending review in Rules, then select, preview and confirm it again.'
                                  : 'Historical enhancement records are retained for review. To review the same scope, first explicitly end its local pending review in Rules, then select, preview and confirm from the current configuration. Revocation history is retained and source-configuration permissions are unaffected. Restoring a backup does not grant permission.'),
                          _ => warning,
                        }))
              ],
            ]));
    if (!accepted || !mounted) {
      if (mounted &&
          reviewOwnerIsCurrent() &&
          command.expectedSubscriptionSourceId.isNotEmpty) {
        await _load();
      }
      return;
    }
    if (!reviewOwnerIsCurrent()) {
      _selectionChanged();
      return;
    }
    if (_profileMutationBlocked) return;
    _pendingOwnerEpoch = epoch;
    _pendingSourceName = preview.profile.sourceName;
    _pendingUpdate = command;
    try {
      await _committed(await widget.client.applyProfileUpdate(command));
    } on NetPilotMutationPendingException catch (error) {
      _pendingHandle = error.handle;
      rethrow;
    }
  }

  Widget _reviewIdentity(String sourceName,
      {required bool creation, required bool requiresGrantReview}) {
    final title = profilePresentationName(sourceName);
    final theme = Theme.of(context).textTheme;
    return Container(
        key: const Key('profile-update-impact'),
        padding: const EdgeInsets.all(14),
        decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(16),
            gradient: const LinearGradient(
                colors: [Color(0xffeaf3ff), Color(0xfff1edff)])),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Row(children: [
            ExperienceIconTile(
                creation ? Icons.note_add_outlined : Icons.history_rounded,
                tone: ExperienceTone.action,
                size: 36),
            const SizedBox(width: 10),
            Expanded(
                child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                  Text(
                      creation
                          ? _t('添加独立配置', 'New profile')
                          : _t('更新后可恢复当前版本', 'Current version will be kept'),
                      style: theme.labelMedium
                          ?.copyWith(color: NetPilotTheme.navigation)),
                  if (title.isNotEmpty)
                    Text(title,
                        style: theme.titleMedium
                            ?.copyWith(fontWeight: FontWeight.w800)),
                ])),
          ]),
          if (!creation) ...[
            const SizedBox(height: 8),
            Text(
                _t('应用时 VPN 可能短暂断开。',
                    'Applying changes may briefly interrupt the VPN.'),
                style: theme.bodySmall),
          ],
          if (requiresGrantReview) ...[
            const SizedBox(height: 8),
            Text(_t('增强授权需要重新审阅', 'Routing permissions require review'),
                style:
                    theme.labelLarge?.copyWith(color: NetPilotTheme.caution)),
          ]
        ]));
  }

  Widget _metadataReview(ProfileUpdateChanges changes,
      {required bool isCreation}) {
    final theme = Theme.of(context).textTheme;
    Widget metric(String id, String name, ProfileMetadataChanges section,
        IconData icon, Color accent,
        {bool ordered = false}) {
      final compare = changes.comparesExisting;
      final before = section.beforeCount;
      final count = compare && before != section.afterCount
          ? '$before → ${section.afterCount}'
          : '${section.afterCount}';
      final edits = [
        if (section.addedCount > 0)
          _t('新增 ${section.addedCount}', '${section.addedCount} added'),
        if (section.removedCount > 0)
          _t('移除 ${section.removedCount}', '${section.removedCount} removed'),
        if (section.changedCount > 0)
          ordered
              ? _t('${section.changedCount} 个位置变化',
                  '${section.changedCount} ${section.changedCount == 1 ? 'position' : 'positions'} changed')
              : _t('修改 ${section.changedCount}',
                  '${section.changedCount} modified'),
      ];
      return Padding(
          key: ValueKey('profile-review-$id'),
          padding: const EdgeInsets.symmetric(vertical: 9),
          child: Row(children: [
            Icon(icon, size: 18, color: accent),
            const SizedBox(width: 10),
            Expanded(
                flex: 7,
                child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(name, style: theme.labelLarge),
                      if (compare && edits.isNotEmpty)
                        Text(edits.join(' · '),
                            style: theme.bodySmall?.copyWith(
                                color: NetPilotTheme.graphMuted, height: 1.5)),
                    ])),
            const SizedBox(width: 8),
            Expanded(
                flex: count.length < 5 ? 2 : 4,
                child: Text(count,
                    textAlign: TextAlign.end,
                    style: theme.titleMedium?.copyWith(
                        color: NetPilotTheme.graphInk,
                        fontWeight: FontWeight.w800))),
          ]));
    }

    Widget row(ProfileMetadataChange change) {
      final prefix = change.position == null
          ? switch (change.kind) {
              ProfileMetadataChangeKind.added => _t('新增', 'Added'),
              ProfileMetadataChangeKind.removed => _t('移除', 'Removed'),
              ProfileMetadataChangeKind.changed => _t('修改', 'Modified'),
            }
          : _t('位置 ${change.position}', 'Position ${change.position}');
      final value = change.before == null
          ? change.after!
          : change.after == null
              ? '${change.before} → ${_t('无', 'none')}'
              : '${change.before} → ${change.after}';
      return Padding(
        padding: const EdgeInsets.only(top: 6),
        child: Text(
            '$prefix: $value${change.endpointChanged ? _t('（端点变化）', ' (endpoint changed)') : ''}${change.otherRuleFieldsChanged ? _t('（其他规则字段变化）', ' (other rule fields changed)') : ''}'),
      );
    }

    final sections = [
      (_t('节点', 'Nodes'), changes.nodes),
      (_t('代理组', 'Proxy groups'), changes.groups),
      (_t('导入规则', 'Imported rules'), changes.rules),
    ];
    return Column(
      key: const Key('profile-update-metadata-review'),
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (!isCreation && !changes.comparesExisting) ...[
          Text(_t('当前配置的对比快照不可用，仅显示新内容。请先核对来源。',
              'The current comparison snapshot is unavailable. Only new content is shown; check the source first.')),
          const SizedBox(height: 8),
        ],
        Container(
            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 2),
            decoration: BoxDecoration(
                color: const Color(0xfff5f8fc),
                borderRadius: BorderRadius.circular(16)),
            child: Column(children: [
              metric('nodes', sections[0].$1, changes.nodes, Icons.dns_outlined,
                  NetPilotTheme.navigation),
              const Divider(height: 1, color: NetPilotTheme.hairline),
              metric('groups', sections[1].$1, changes.groups,
                  Icons.hub_outlined, NetPilotTheme.healthy),
              const Divider(height: 1, color: NetPilotTheme.hairline),
              metric('rules', sections[2].$1, changes.rules,
                  Icons.alt_route_rounded, NetPilotTheme.selectedRoute,
                  ordered: true),
            ])),
        if (changes.comparesExisting && changes.hasProjectedChanges) ...[
          const SizedBox(height: 8),
          Text(
              _t('仅摘要节点、代理组和导入规则，其他配置需核对源文件。',
                  'Summary covers nodes, groups and imported rules. Check the source file for other changes.'),
              style: theme.bodySmall
                  ?.copyWith(color: NetPilotTheme.graphMuted, height: 1.5)),
        ],
        if (changes.comparesExisting && !changes.hasProjectedChanges) ...[
          const SizedBox(height: 8),
          Text(changes.contentChanged == true
              ? _t('上述元数据相同，但其他配置内容已变化。应用前请核对来源提供的完整配置。',
                  'The metadata above is unchanged, but other configuration content changed. Check the complete source configuration before applying.')
              : changes.contentChanged == false
                  ? _t('上述元数据与原始 YAML 内容相同；策略、附加规则和应用范围单独比较。',
                      'The metadata above and original YAML are unchanged. Policy, extra rules, and application scope are compared separately.')
                  : _t('这三项相同。其他内容无法比较，请核对源文件。',
                      'These items match. Other content could not be compared. Check the source file.')),
        ],
        if (changes.hasProjectedChanges)
          ExpansionTile(
            key: const Key('profile-update-metadata-details'),
            tilePadding: EdgeInsets.zero,
            childrenPadding: const EdgeInsets.only(bottom: 8),
            expandedCrossAxisAlignment: CrossAxisAlignment.start,
            title: Text(
                _t('查看明细（每类最多 3 条）', 'View details (up to 3 per section)'),
                style: theme.labelLarge
                    ?.copyWith(color: NetPilotTheme.navigation)),
            children: [
              for (final (name, section) in sections)
                if (section.rowCount > 0) ...[
                  Padding(
                    padding: const EdgeInsets.only(top: 8),
                    child: Text(name,
                        style: Theme.of(context).textTheme.titleSmall),
                  ),
                  ...section.rows.map(row),
                  if (section.hiddenCount > 0)
                    Text(_t('另有 ${section.hiddenCount} 条变化未展开。',
                        '${section.hiddenCount} more changed entries are not shown.')),
                ],
              if (changes.comparesExisting) ...[
                const SizedBox(height: 8),
                Text(
                    _t('比较节点名称、类型和端点，代理组名称和类型，以及导入规则内容和顺序。',
                        'Compares node names, types and endpoints, group names and types, and the contents and order of imported rules.'),
                    style: theme.bodySmall),
                if (changes.rules.rowCount > 0)
                  Text(
                      _t('按完整规则统计增删。明细按位置比较，插入或移动规则也会影响后续位置。',
                          'Additions and removals count whole rules. Inserting or moving rules can shift later positions.'),
                      style: theme.bodySmall),
              ],
            ],
          ),
      ],
    );
  }

  Future<void> _withContent(Future<ProfileContentLeaseView?> Function() acquire,
      Future<void> Function(ProfileContentLeaseView) action) async {
    final epoch = _ownerEpoch;
    final source = widget.profile;
    final release = widget.releaseContent;
    bool ownsSource() =>
        mounted &&
        epoch == _ownerEpoch &&
        widget.profile?.contentSha256 == source?.contentSha256 &&
        widget.profile?.configHash == source?.configHash;
    final ProfileContentLeaseView? lease;
    try {
      lease = await acquire();
    } catch (_) {
      if (ownsSource()) rethrow;
      return;
    }
    if (lease == null) return;
    try {
      if (!ownsSource()) {
        if (mounted) _selectionChanged();
        return;
      }
      await action(lease);
    } finally {
      // A pending durable mutation owns its pinned body until reconciliation.
      if (_pendingUpdate?.contentLease != lease || _pendingHandle == null) {
        try {
          await release(lease);
        } catch (_) {/* Lease expires. */}
      }
    }
  }

  Future<void> _backup() async {
    final epoch = _ownerEpoch;
    final state = _lifecycle;
    if (state == null) return;
    if (!await _confirm(
        title: _t('导出配置备份', 'Export configuration backup'),
        content: Text(_t(
            '备份包含节点凭据、策略、覆盖规则和应用分流设置。文件未加密，请选择可信的保存位置。订阅地址和运行记录不包含在内。',
            'This unencrypted backup includes node credentials, policies, overlay rules, and application VPN settings. Choose a trusted location. Subscription URLs and runtime records are excluded.')),
        confirmLabel: _t('选择保存位置', 'Choose location'))) {
      return;
    }
    if (!mounted || epoch != _ownerEpoch) {
      if (mounted) _selectionChanged();
      return;
    }
    final bytes = await widget.client
        .profileBackup(state.profileId, state.configurationRevision);
    if (!mounted || epoch != _ownerEpoch) {
      if (mounted) _selectionChanged();
      return;
    }
    final exported = await widget.exportBackup(utf8.decode(bytes),
        'netpilot-backup-${DateTime.now().millisecondsSinceEpoch}.txt');
    if (mounted && epoch == _ownerEpoch && exported.exported) {
      setState(
          () => _message = _t('配置备份已导出。', 'Configuration backup exported.'));
    }
  }

  Future<void> _exportRawYaml() async {
    final profile = widget.profile;
    final read = widget.readSavedYaml;
    if (profile == null || read == null) return;
    final epoch = _ownerEpoch;
    bool current() =>
        mounted &&
        epoch == _ownerEpoch &&
        widget.readSavedYaml != null &&
        widget.profile?.contentSha256 == profile.contentSha256 &&
        widget.profile?.sourceName == profile.sourceName;

    final confirmed = await _confirm(
        title: _t('导出原 YAML', 'Export raw YAML'),
        content: Text(_t('原 YAML 文件包含代理服务器地址和凭据。文件未加密，请选择可信的保存位置。',
            'The raw YAML file contains proxy server addresses and credentials. It is unencrypted. Choose a trusted save location.')),
        confirmLabel: _t('选择保存位置', 'Choose location'));
    if (!confirmed || !current()) return;
    final yaml = await read(profile);
    if (!current()) return;
    final result = await widget.exportBackup(
        yaml, profileYamlFileName(profile.sourceName));
    if (!current()) return;
    setState(() => _message = result.exported
        ? _t('原 YAML 已导出。', 'Raw YAML exported.')
        : _t('已取消导出原 YAML。', 'YAML export cancelled.'));
  }

  Future<void> _restoreBackup() async {
    if (_createdProfileName != null || _profileMutationBlocked) return;
    final epoch = _ownerEpoch;
    await _withContent(() async => (await widget.pickFile())?.contentLease,
        (lease) async {
      if (_profileMutationBlocked) return;
      bool replace = false;
      if (widget.creationSource == null && _lifecycle != null) {
        final choice = await _showDialog<bool>(
            context: context,
            builder: (context) => SimpleDialog(
                    title: Text(_t('恢复到哪里？', 'Restore destination')),
                    children: [
                      SimpleDialogOption(
                          onPressed: () => Navigator.pop(context, false),
                          child: Text(
                              _t('创建一份新配置', 'Create a new configuration'))),
                      SimpleDialogOption(
                          onPressed: () => Navigator.pop(context, true),
                          child: Text(
                              _t('替换当前配置', 'Replace current configuration')))
                    ]));
        if (choice == null || !mounted) return;
        if (epoch != _ownerEpoch) {
          _selectionChanged();
          return;
        }
        replace = choice;
      }
      await _review(ProfileUpdateView(
          kind: ProfileUpdateKindView.backup,
          repairStateRevision: replace ? _lifecycle!.repairStateRevision : '',
          profileId: replace ? _lifecycle!.profileId : null,
          configurationRevision:
              replace ? _lifecycle!.configurationRevision : '',
          contentLease: lease));
    });
  }

  Future<void> _editSubscription() async {
    final state = _lifecycle;
    if (state == null || _profileMutationBlocked) return;
    final epoch = _ownerEpoch;
    final source = state.subscription;
    final choice = await _showDialog<({String url, bool trustedLanHttps})>(
        context: context,
        builder: (_) => _SubscriptionUrlDialog(
            initialUrl: source?.url ?? '',
            connectionControlsBuilder: widget.connectionControlsBuilder,
            initialTrustedLanHttps: source?.trustedLanHttps ?? false));
    // Cancel and Back are read-only. The host invalidates the old quota
    // when an updated subscription is committed.
    if (!mounted || choice == null) return;
    if (epoch != _ownerEpoch) {
      _selectionChanged();
      return;
    }
    if (_profileMutationBlocked) return;
    _pendingOwnerEpoch = epoch;
    _pendingSubscription = (
      profileId: state.profileId,
      revision: state.configurationRevision,
      url: choice.url,
      trustedLanHttps: choice.trustedLanHttps,
    );
    await _committed(await widget.client.updateSubscription(
        state.profileId, state.configurationRevision, choice.url,
        trustedLanHttps: choice.trustedLanHttps));
  }

  Future<void> _checkSubscription() async {
    final state = _lifecycle;
    final source = state?.subscription;
    if (state == null || source == null) return;
    await _withContent(
        () => widget.client.fetchSubscription(source.url, source.urlSha256,
            trustedLanHttps: source.trustedLanHttps),
        (lease) => _review(ProfileUpdateView(
            profileId: state.profileId,
            configurationRevision: state.configurationRevision,
            kind: ProfileUpdateKindView.yaml,
            sourceName: _sourceName ?? 'subscription.yaml',
            contentLease: lease,
            expectedSubscriptionSourceId: source.sourceId,
            subscriptionUrlSha256: source.urlSha256)));
  }

  Future<void> _importSubscription() async {
    if (_createdProfileName != null || _profileMutationBlocked) return;
    final url = _submitImportUrl(_importUrl.text);
    final uri = _subscriptionUri(url);
    if (uri == null) {
      setState(() {
        _failed = true;
        _message =
            _t('请输入有效的 HTTPS 订阅地址。', 'Enter a valid HTTPS subscription URL.');
      });
      return;
    }
    final name =
        _importName.text.trim().isEmpty ? uri.host : _importName.text.trim();
    if (utf8.encode(name).length > 256 ||
        name.contains(RegExp(r'[\x00-\x1f\x7f]'))) {
      setState(() {
        _failed = true;
        _message =
            _t('请使用更短的单行配置名称。', 'Use a shorter, single-line profile name.');
      });
      return;
    }
    final trustedLanHttps =
        _importTrustedLanHttps && _importTrustedLanUrl == url;
    final hash = 'sha256:${sha256.convert(utf8.encode(url))}';
    await _withContent(
        () => widget.client
            .fetchSubscription(url, hash, trustedLanHttps: trustedLanHttps),
        (lease) => _review(ProfileUpdateView(
              kind: ProfileUpdateKindView.yaml,
              sourceName: name,
              contentLease: lease,
              newSubscriptionUrl: url,
              newSubscriptionTrustedLanHttps: trustedLanHttps,
              subscriptionUrlSha256: hash,
            )));
  }

  Future<void> _resume() async {
    final handle = _pendingHandle;
    if (handle == null || _profileMutationBlocked) return;
    final update = _pendingUpdate;
    final subscription = _pendingSubscription;
    if (update != null) {
      await _committed(
          await widget.client.applyProfileUpdate(update, resumeHandle: handle));
    } else if (subscription != null) {
      await _committed(await widget.client.updateSubscription(
          subscription.profileId, subscription.revision, subscription.url,
          trustedLanHttps: subscription.trustedLanHttps, resumeHandle: handle));
    }
  }

  @override
  Widget build(BuildContext context) {
    final state = _lifecycle;
    final blocked = _busy || _pendingHandle != null;
    final colors = Theme.of(context).colorScheme;
    return PopScope(
      canPop: !_busy && _pendingHandle == null,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop && !_busy && _pendingHandle != null) {
          setState(() => _message = _t('保存结果尚未确认。请先查询本次操作的结果，再返回；不要重新保存。',
              'The save outcome is still unknown. Check this operation before leaving; do not save again.'));
          _revealOutcome();
        }
      },
      child: Scaffold(
        appBar: AppBar(
          backgroundColor: colors.surface,
          shape: const Border(),
          titleTextStyle: Theme.of(context).textTheme.headlineSmall?.copyWith(
              fontSize: MediaQuery.sizeOf(context).width >= 720 ? 24 : 21,
              color: colors.onSurface),
          toolbarHeight:
              MediaQuery.textScalerOf(context).scale(1) > 1.3 ? 104 : 64,
          title: Text(switch (widget.creationSource) {
            ProfileCreationSource.subscription =>
              _t('从订阅导入', 'Import subscription'),
            ProfileCreationSource.backup => _t('从备份添加', 'Add from backup'),
            null => _t('管理当前配置', 'Manage current profile'),
          }),
          actions: [
            if (widget.creationSource == null || _createdProfileName != null)
              IconButton(
                tooltip: _t('刷新', 'Refresh'),
                onPressed: blocked
                    ? null
                    : () => _run(_load, operation: _ProfileOperation.load),
                icon: const Icon(Icons.refresh),
              )
          ],
        ),
        body: SafeArea(
          child: ConnectionPageBody(
            controlsBuilder: widget.connectionControlsBuilder,
            compact: true,
            localOperationInProgress: blocked,
            child: Align(
              alignment: Alignment.topCenter,
              child: ConstrainedBox(
                constraints: const BoxConstraints(
                    maxWidth: NetPilotLayout.maximumContentWidth),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    ExperienceProgressSlot(
                        busy: _busy, label: _t('正在处理…', 'Working…')),
                    Expanded(
                        child: ListView(
                      key: const Key('profile-maintenance-scroll'),
                      padding: NetPilotLayout.pagePadding.copyWith(
                          top: NetPilotLayout.pagePadding.top -
                              ExperienceProgressSlot.height),
                      children: [
                        if (_profileMutationBlocked) ...[
                          _profileMutationHint(),
                          const SizedBox(height: 12),
                        ],
                        if (widget.creationSource != null)
                          ..._creationContent(blocked ||
                              _profileMutationBlocked ||
                              _scanningSubscriptionQr)
                        else
                          _maintenanceContent(state, blocked),
                      ],
                    )),
                    if (_pendingHandle != null)
                      ConnectionActionDock(
                          contentWidth: NetPilotLayout.maximumContentWidth,
                          controls: Padding(
                            padding: const EdgeInsets.fromLTRB(12, 5, 12, 8),
                            child: FilledButton.icon(
                              key: const Key('profile-maintenance-resume'),
                              onPressed: _busy || _profileMutationBlocked
                                  ? null
                                  : () => _run(_resume,
                                      operation: _ProfileOperation.querySave),
                              icon: const Icon(Icons.manage_search),
                              label: Text(_t('查询保存结果', 'Check save outcome')),
                            ),
                          )),
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }

  Widget _maintenanceContent(ProfileLifecycleView? state, bool blocked) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final profile = widget.profile;
    return LayoutBuilder(builder: (context, bounds) {
      final layout = AtlasPageLayout(
          bounds.maxWidth + NetPilotLayout.pagePadding.horizontal);
      final split =
          layout.split && MediaQuery.textScalerOf(context).scale(1) <= 1.5;
      final width = bounds.maxWidth -
          (layout.inset - NetPilotLayout.pagePadding.left) * 2;
      final left = split ? (width - layout.gap) * .43 : width;
      return Wrap(
        alignment: WrapAlignment.center,
        spacing: layout.gap,
        runSpacing: layout.gap,
        children: [
          SizedBox(
              width: left,
              child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Container(
                      decoration: BoxDecoration(
                        borderRadius: BorderRadius.circular(layout.radius),
                        gradient: LinearGradient(
                            begin: Alignment.topLeft,
                            end: Alignment.bottomRight,
                            colors: [
                              colors.surfaceContainerLowest,
                              colors.primaryContainer
                            ]),
                      ),
                      padding: EdgeInsets.fromLTRB(layout.cardInset,
                          layout.cardVertical, layout.cardInset, 10),
                      child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Row(children: [
                              const ExperienceIconTile(Icons.folder_outlined,
                                  tone: ExperienceTone.action, size: 44),
                              const SizedBox(width: 12),
                              Expanded(
                                  child: Column(
                                      crossAxisAlignment:
                                          CrossAxisAlignment.start,
                                      children: [
                                    Text(_t('已保存的配置', 'Saved configuration'),
                                        style: theme.textTheme.bodySmall
                                            ?.copyWith(
                                                color:
                                                    colors.onSurfaceVariant)),
                                    const SizedBox(height: 4),
                                    Text(
                                        _sourceName == null
                                            ? _t('还没有当前配置',
                                                'No current configuration')
                                            : profilePresentationName(
                                                _sourceName!),
                                        style: theme.textTheme.headlineSmall),
                                  ])),
                            ]),
                            if (profile != null &&
                                profile.id == state?.profileId) ...[
                              const SizedBox(height: 18),
                              Row(children: [
                                for (final (count, label) in [
                                  (profile.nodes.length, _t('代理节点', 'Nodes')),
                                  (
                                    profile.proxyGroups.length,
                                    _t('策略组', 'Groups')
                                  ),
                                  (profile.rules.length, _t('规则', 'Rules')),
                                ])
                                  Expanded(
                                      child: Column(children: [
                                    Text('$count',
                                        style: theme.textTheme.headlineSmall),
                                    const SizedBox(height: 4),
                                    Text(label,
                                        textAlign: TextAlign.center,
                                        style: theme.textTheme.bodySmall
                                            ?.copyWith(
                                                color:
                                                    colors.onSurfaceVariant)),
                                  ]))
                              ]),
                            ],
                            if (state != null &&
                                state.configurationRevision.isNotEmpty)
                              ExpansionTile(
                                key: ValueKey(state.configurationRevision),
                                tilePadding: EdgeInsets.zero,
                                minTileHeight: 48,
                                title: Text(
                                    _t('配置修订', 'Configuration revision'),
                                    style: theme.textTheme.labelLarge?.copyWith(
                                        color: colors.onSurfaceVariant)),
                                children: [
                                  SelectableText(state.configurationRevision,
                                      style: theme.textTheme.bodySmall
                                          ?.copyWith(fontFamily: 'monospace'))
                                ],
                              ),
                          ]),
                    ),
                    if (_message != null) ...[
                      const SizedBox(height: 16),
                      _outcome(),
                    ],
                    SizedBox(height: layout.gap),
                    Material(
                      color: colors.surfaceContainerLowest,
                      borderRadius: BorderRadius.circular(layout.radius),
                      child: Padding(
                          padding: const EdgeInsets.all(6),
                          child: Wrap(
                            spacing: 2,
                            runSpacing: 4,
                            alignment: WrapAlignment.spaceEvenly,
                            children: [
                              for (final (section, label, icon) in [
                                (
                                  ProfileMaintenanceSection.updates,
                                  _t('更新', 'Updates'),
                                  Icons.sync_rounded
                                ),
                                (
                                  ProfileMaintenanceSection.backups,
                                  _t('备份', 'Backups'),
                                  Icons.inventory_2_outlined
                                ),
                                (
                                  ProfileMaintenanceSection.history,
                                  _t('历史版本', 'History'),
                                  Icons.history_rounded
                                ),
                              ])
                                Semantics(
                                  selected: _section == section,
                                  button: true,
                                  child: TextButton.icon(
                                    key: ValueKey(
                                        'profile-maintenance-tab-${section.name}'),
                                    style: TextButton.styleFrom(
                                      minimumSize: Size(split ? left - 12 : 48,
                                          split ? 56 : 48),
                                      foregroundColor: _section == section
                                          ? colors.primary
                                          : colors.onSurface,
                                      backgroundColor: _section == section
                                          ? colors.primaryContainer
                                          : Colors.transparent,
                                      padding: EdgeInsets.symmetric(
                                          horizontal: split ? 16 : 8,
                                          vertical: 10),
                                      alignment: split
                                          ? AlignmentDirectional.centerStart
                                          : Alignment.center,
                                      textStyle: theme.textTheme.titleMedium,
                                    ),
                                    onPressed: () =>
                                        setState(() => _section = section),
                                    icon: Icon(icon, size: 20),
                                    label: split
                                        ? Row(children: [
                                            Expanded(child: Text(label)),
                                            const Icon(
                                                Icons.chevron_right_rounded,
                                                size: 19),
                                          ])
                                        : Text(label),
                                  ),
                                ),
                            ],
                          )),
                    ),
                  ])),
          SizedBox(
              width: split ? width - layout.gap - left : width,
              child: AnimatedSwitcher(
                  duration: ExperienceMotion.transition(context),
                  switchInCurve: ExperienceMotion.curve,
                  switchOutCurve: ExperienceMotion.curve,
                  layoutBuilder: experienceSwitchLayout,
                  child: Column(
                      key: ValueKey(_section),
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: switch (_section) {
                        ProfileMaintenanceSection.updates =>
                          _subscriptionContent(state, blocked),
                        ProfileMaintenanceSection.backups =>
                          _backupContent(state, blocked),
                        ProfileMaintenanceSection.history =>
                          _historyContent(state, blocked),
                      }))),
        ],
      );
    });
  }

  List<Widget> _creationContent(bool blocked) {
    final input = _importUrl.text.trim();
    final pasteError = switch (_pasteIssue) {
      _PasteIssue.empty => _t('剪贴板里没有文字。', 'No text on the clipboard.'),
      _PasteIssue.unreadable => _t('无法读取剪贴板，请手动输入链接。',
          'Could not read the clipboard. Enter the link manually.'),
      _PasteIssue.invalid =>
        _t('请复制一条有效的 HTTPS 订阅链接。', 'Copy one valid HTTPS subscription link.'),
      null => null,
    };
    final validUrl = _subscriptionUri(input) != null ||
        parseInstallLinkPrefillInput(input) != null;
    final createdId = _createdProfileId;
    final loaded = widget.profile;
    final connect = !_failed && loaded != null && loaded.id == createdId
        ? widget.onConnectProfile
        : null;
    final actionStyle = FilledButton.styleFrom(
      minimumSize: const Size(64, 52),
      textStyle: Theme.of(context).textTheme.titleMedium,
    );
    return [
      if (_createdProfileName == null &&
          widget.creationSource == ProfileCreationSource.subscription) ...[
        _ImportLayout(
          icon: Icons.link_rounded,
          title: _t('HTTPS 订阅', 'HTTPS subscription'),
          description: _t('粘贴服务商提供的 Clash/Mihomo 订阅链接，或输入 YAML 文件的下载地址。',
              'Copy a Clash/Mihomo subscription link from your provider or enter a direct YAML URL.'),
          note: AtlasNote(
              _t('先预览，再保存', 'Preview before saving'),
              _t('下载后可检查节点和规则。订阅链接可能包含访问凭据，请勿公开分享。',
                  'Review nodes and rules after downloading. Keep the URL private as it may contain credentials.')),
          form:
              Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            TextField(
              key: const Key('subscription-import-url'),
              autofocus:
                  widget.initialSubscription == null && _importUrl.text.isEmpty,
              controller: _importUrl,
              onSubmitted: _submitImportUrl,
              enabled: !blocked,
              keyboardType: TextInputType.url,
              textInputAction: TextInputAction.next,
              autocorrect: false,
              enableSuggestions: false,
              enableIMEPersonalizedLearning: false,
              minLines: 1,
              maxLines: 4,
              decoration: InputDecoration(
                  constraints: const BoxConstraints(minHeight: 52),
                  prefixIcon: const Icon(Icons.link_rounded),
                  suffixIcon: _importUrl.text.isEmpty
                      ? null
                      : IconButton(
                          tooltip: _t('清空订阅地址', 'Clear subscription URL'),
                          onPressed: blocked ? null : _importUrl.clear,
                          icon: const Icon(Icons.close_rounded),
                        ),
                  errorMaxLines: 3,
                  counterText: '',
                  errorText: input.isNotEmpty && !validUrl
                      ? _subscriptionUrlError(input, context.t.isZh)
                      : pasteError,
                  helperText: _importLinkUnwrapped
                      ? _t('已提取订阅地址，请核对后再下载。',
                          'Subscription URL extracted. Review it before downloading.')
                      : null,
                  helperMaxLines: 4,
                  labelText: _t('HTTPS 订阅地址', 'HTTPS subscription URL')),
            ),
            Wrap(
              crossAxisAlignment: WrapCrossAlignment.center,
              spacing: 4,
              children: [
                if (_importUrl.text.isEmpty)
                  TextButton.icon(
                    key: const Key('subscription-import-clipboard'),
                    onPressed: blocked || _clipboardRead != null
                        ? null
                        : _pasteClipboardSubscription,
                    style: TextButton.styleFrom(
                        minimumSize: const Size(48, 48),
                        visualDensity: VisualDensity.standard),
                    icon: const Icon(Icons.content_paste_rounded),
                    label: Text(_clipboardRead == null
                        ? _t('粘贴链接', 'Paste link')
                        : _t('读取中…', 'Reading…')),
                  ),
                if (widget.scanSubscriptionQr != null)
                  TextButton.icon(
                    key: const Key('subscription-import-scan-qr'),
                    onPressed: blocked || _scanningSubscriptionQr
                        ? null
                        : _scanSubscriptionQr,
                    style: TextButton.styleFrom(
                        minimumSize: const Size(48, 48),
                        visualDensity: VisualDensity.standard),
                    icon: const Icon(Icons.qr_code_scanner_rounded),
                    label: Text(_t('扫码导入', 'Scan QR')),
                  ),
                IntrinsicWidth(
                  child: SubscriptionShareButton(
                    url: _importUrl.text.trim(),
                    enabled: !blocked,
                    connectionControlsBuilder: widget.connectionControlsBuilder,
                  ),
                ),
              ],
            ),
            const SizedBox(height: 12),
            TextField(
              key: const Key('subscription-import-name'),
              controller: _importName,
              onChanged: (_) => _importNameWasEdited = true,
              enabled: !blocked,
              textInputAction: TextInputAction.done,
              decoration: InputDecoration(
                  constraints: const BoxConstraints(minHeight: 52),
                  prefixIcon: const Icon(Icons.description_outlined),
                  labelText: _t('配置名称（可选）', 'Profile name (optional)')),
            ),
            const SizedBox(height: 8),
            _TrustedLanSubscriptionChoice(
                value: _importTrustedLanHttps,
                onChanged:
                    blocked || _subscriptionUri(_importUrl.text.trim()) == null
                        ? null
                        : (value) => setState(() {
                              _importTrustedLanHttps = value;
                              _importTrustedLanUrl =
                                  value ? _importUrl.text.trim() : null;
                            })),
          ]),
          action: _outcome(
              action: FilledButton.icon(
            style: actionStyle,
            key: const Key('subscription-import-download'),
            onPressed: blocked || !validUrl
                ? null
                : () {
                    FocusScope.of(context).unfocus();
                    _run(_importSubscription,
                        operation: _ProfileOperation.importSubscription);
                  },
            icon: const Icon(Icons.cloud_download_outlined),
            label: Text(_t('下载并预览', 'Download and preview')),
          )),
        ),
      ] else if (_createdProfileName == null) ...[
        _ImportLayout(
          icon: Icons.restore_rounded,
          title: _t('NetPilot 备份', 'NetPilot backup'),
          description: _t('选择 NetPilot 导出的 .txt 备份文件，预览后保存为独立配置。现有配置会保留。',
              'Select a NetPilot backup (.txt) and preview it before saving a separate profile. Existing profiles are kept.'),
          note: AtlasNote(
              _t('备份范围', 'Backup scope'),
              _t('订阅地址和运行记录不包含在备份中。请只打开来源可信的备份文件。',
                  'Backups exclude subscription URLs and runtime records. Only open files you trust.')),
          form:
              Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            Text(_t('随配置恢复', 'Restored with the profile'),
                style: Theme.of(context).textTheme.titleLarge),
            const SizedBox(height: 10),
            for (final (icon, label) in [
              (Icons.dns_outlined, _t('节点与凭据', 'Nodes and credentials')),
              (
                Icons.route_outlined,
                _t('选路策略与覆盖规则', 'Routing policies and overlay rules')
              ),
              (Icons.apps_rounded, _t('应用分流设置', 'Application VPN settings')),
            ])
              Padding(
                padding: const EdgeInsets.symmetric(vertical: 10),
                child: Row(children: [
                  ExperienceIconTile(icon,
                      tone: ExperienceTone.action, size: 36),
                  const SizedBox(width: 12),
                  Expanded(
                      child: Text(label,
                          style: Theme.of(context).textTheme.bodyLarge)),
                ]),
              ),
          ]),
          action: _outcome(
              action: FilledButton.icon(
            style: actionStyle,
            key: const Key('backup-import-pick'),
            onPressed: blocked
                ? null
                : () => _run(_restoreBackup,
                    operation: _ProfileOperation.restoreBackup),
            icon: const Icon(Icons.file_open_outlined),
            label: Text(_t('选择备份并预览', 'Choose backup and preview')),
          )),
        ),
      ] else ...[
        ExperienceMessage(
          icon: Icons.check_circle_outline,
          tone: ExperienceTone.positive,
          title: _t('配置已保存', 'Profile saved'),
          body: _createdProfileName!.isEmpty
              ? null
              : profilePresentationName(_createdProfileName!),
          action: FilledButton.icon(
            key: const Key('profile-creation-finish'),
            onPressed: blocked
                ? null
                : () {
                    Navigator.of(context).pop();
                    if (connect != null && loaded != null) {
                      unawaited(connect(loaded));
                    }
                  },
            icon: Icon(connect == null
                ? Icons.check_rounded
                : Icons.power_settings_new_rounded),
            label: Text(connect == null
                ? _t('完成', 'Done')
                : _t('连接此配置', 'Connect this profile')),
          ),
        ),
      ],
      if (_message != null && _createdProfileName != null && _failed) ...[
        const SizedBox(height: 12),
        _outcome(),
      ],
    ];
  }

  Widget _quotaReadout(SubscriptionQuotaView quota) {
    String gb(int bytes) => (bytes / 1000000000).toStringAsFixed(2);
    final captured = quota.captured.toLocal();
    final checked = TimeOfDay.fromDateTime(captured);
    final time = MaterialLocalizations.of(context)
        .formatTimeOfDay(checked, alwaysUse24HourFormat: true);
    final age = DateTime.now().difference(captured);
    return Padding(
      key: const Key('subscription-session-quota'),
      padding: const EdgeInsets.only(bottom: 12),
      child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          spacing: 4,
          children: [
            if ((quota.remaining, quota.total) case (final left?, final total?)
                when total > 0) ...[
              Text(_t('剩余 ${gb(left)} GB / 总计 ${gb(total)} GB',
                  '${gb(left)} GB left / ${gb(total)} GB total')),
              ClipRRect(
                  borderRadius: BorderRadius.circular(4),
                  child: LinearProgressIndicator(
                    value: left / total,
                    minHeight: 4,
                    color: NetPilotTheme.brand,
                    backgroundColor: NetPilotTheme.hairline,
                  )),
            ],
            if (quota.expires?.toLocal() case final date?)
              Text(_t('到期日 ${date.year}年${date.month}月${date.day}日',
                  'Expires ${MaterialLocalizations.of(context).formatCompactDate(date)}')),
            Text(
                _t(!age.isNegative && age.inMinutes == 0 ? '刚才检查' : '检查于 $time',
                    'Checked $time'),
                style: Theme.of(context).textTheme.labelSmall),
          ]),
    );
  }

  List<Widget> _subscriptionContent(ProfileLifecycleView? state, bool blocked) {
    final checks = _currentSubscriptionChecks;
    final settings = checks?.lastConfirmed;
    final trustedLan = state?.subscription?.trustedLanHttps == true;
    final currentSettings =
        checks?.phase == _SubscriptionCheckPhase.ready ? settings : null;
    final updateAvailable = currentSettings?.hasAvailableUpdate == true;
    return [
      ExperienceSectionHeading(
        _t('订阅更新', 'Subscription updates'),
        trailing: updateAvailable
            ? ExperienceStatusPill(
                key: const Key('profile-subscription-update'),
                label: _t('发现更新', 'Update available'),
                tone: ExperienceTone.caution,
              )
            : null,
      ),
      if (state == null && (_busy || _initialLoadScheduled))
        ExperienceLoadFeedback(
            label: _t('正在读取配置状态…', 'Reading configuration state…'))
      else if (state == null)
        ExperienceMessage(
          icon: Icons.description_outlined,
          title: _profileId == null
              ? _t('需要已保存的配置', 'A saved configuration is required')
              : _t('暂未读取配置状态', 'Configuration state not loaded'),
          body: _t('先导入或恢复配置；已有配置暂时未显示时，可刷新重新读取。',
              'Import or restore a configuration first. If an existing configuration is missing here, refresh to reload it.'),
        )
      else if (state.subscription == null)
        ProfileEmptyPanel(
          icon: Icons.link_rounded,
          title: _t('尚未设置订阅地址', 'No subscription URL configured'),
          body: _t('添加 HTTPS 订阅后，可检查节点和规则变化。每次更新都需要你确认。',
              'Add an HTTPS subscription to check for node and rule changes. You review each update before applying it.'),
          action: FilledButton.icon(
            onPressed: blocked || _profileMutationBlocked
                ? null
                : () => _run(_editSubscription,
                    operation: _ProfileOperation.editSubscription),
            icon: const Icon(Icons.add_link_rounded),
            label: Text(_t('添加订阅地址', 'Add subscription URL')),
          ),
        )
      else
        ExperienceMessage(
          icon: Icons.cloud_download_outlined,
          title: state.subscription!.displayUrl,
          body: trustedLan
              ? _t('请连接信任的 Wi-Fi 或以太网，再手动检查此订阅。应用前会先展示配置变化。',
                  'Join trusted Wi-Fi or Ethernet to check this subscription manually. Review changes before applying.')
              : _t('手动检查 HTTPS 来源，查看变化后再应用。检查失败会保留当前配置。',
                  'Check the HTTPS source manually, then review changes before applying. A failed check preserves this configuration.'),
          action:
              Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
            if (state.subscription?.quota case final quota?)
              _quotaReadout(quota),
            if (state.subscription != null &&
                state.subscription!.lastAppliedAt > 0) ...[
              Text(
                  _t('上次应用：', 'Last applied: ') +
                      formatUnixTimestampMinute(
                          state.subscription!.lastAppliedAt),
                  style: const TextStyle(fontFamily: 'monospace')),
              const SizedBox(height: 12),
            ],
            if (settings != null)
              SwitchListTile(
                key: const Key('subscription-background-checks'),
                contentPadding: EdgeInsets.zero,
                title:
                    Text(_t('后台检查订阅更新', 'Check for updates in the background')),
                subtitle: Text(switch (checks!.phase) {
                  _SubscriptionCheckPhase.reading =>
                    _t('正在读取后台检查状态…', 'Reading background check status…'),
                  _SubscriptionCheckPhase.saving =>
                    _t('正在确认更改…', 'Confirming the change…'),
                  _SubscriptionCheckPhase.unconfirmed =>
                    _t('显示上次确认的状态。', 'Showing the last confirmed setting.'),
                  _SubscriptionCheckPhase.ready => _t('有网络时定期检查。发现变化后，仍需审阅确认。',
                      'Check periodically when connected. Review and confirm any changes before applying.'),
                }),
                value: settings.enabled,
                onChanged: blocked || currentSettings == null
                    ? null
                    : (enabled) => _run(() => _setSubscriptionChecks(enabled),
                        operation: _ProfileOperation.subscriptionChecks),
              ),
            if (checks?.phase == _SubscriptionCheckPhase.unconfirmed) ...[
              Semantics(
                liveRegion: true,
                child: Text(_t('暂时无法确认后台检查状态。',
                    'Background check status is unavailable.')),
              ),
              Align(
                alignment: AlignmentDirectional.centerStart,
                child: TextButton.icon(
                  key: const Key('subscription-background-recheck'),
                  onPressed: blocked ? null : _refreshSubscriptionCheckSettings,
                  icon: const Icon(Icons.refresh),
                  label: Text(
                      _t('重新读取后台检查状态', 'Read background check status again')),
                ),
              ),
            ],
            if (checks?.changeNotConfirmed == true)
              Semantics(
                liveRegion: true,
                child: Text(_t('已读取当前设置，尚未确认请求的更改。',
                    'The current setting was read. The requested change is unconfirmed.')),
              ),
            if (currentSettings != null &&
                currentSettings.enabled &&
                currentSettings.lastCheckedUnixMs > 0) ...[
              Text(switch (currentSettings.status) {
                SubscriptionCheckStatusView.unchanged =>
                  _t('最近一次检查未发现变化。', 'The last check found no changes.'),
                SubscriptionCheckStatusView.updateAvailable => _t(
                    '发现订阅变化，可以查看预览。',
                    'Subscription changes are available for review.'),
                SubscriptionCheckStatusView.failed => _t('最近一次后台检查失败。可手动重试。',
                    'The last background check failed. You can try again manually.'),
                SubscriptionCheckStatusView.notChecked => '',
              }),
              Text(
                  _t('上次检查：', 'Last checked: ') +
                      formatUnixTimestampMinute(
                          currentSettings.lastCheckedUnixMs ~/ 1000),
                  style: const TextStyle(fontFamily: 'monospace')),
              const SizedBox(height: 12),
            ],
            if (state.subscription != null)
              FilledButton.icon(
                onPressed: blocked
                    ? null
                    : () => _run(_checkSubscription,
                        operation: _ProfileOperation.updateSubscription),
                icon: const Icon(Icons.sync),
                label: Text(updateAvailable
                    ? _t('查看订阅更新', 'Review subscription update')
                    : _t('检查更新', 'Check for updates')),
              ),
            if (state.subscription case final source?
                when source.url != source.displayUrl)
              SubscriptionShareButton(
                url: source.url,
                enabled: !blocked,
                connectionControlsBuilder: widget.connectionControlsBuilder,
              ),
            TextButton(
                onPressed: blocked || _profileMutationBlocked
                    ? null
                    : () => _run(_editSubscription,
                        operation: _ProfileOperation.editSubscription),
                child: Text(_t('编辑地址', 'Edit URL'))),
          ]),
        ),
    ];
  }

  List<Widget> _backupContent(ProfileLifecycleView? state, bool blocked) => [
        ExperienceSectionHeading(_t('备份与恢复', 'Backup and restore')),
        ExperienceMessage(
          icon: Icons.save_alt,
          tone: ExperienceTone.action,
          title: _t('保存一份备份', 'Keep a backup'),
          body: _t('每份备份包含一份已保存配置及其策略、规则和应用范围。',
              'Each backup contains one saved configuration, its policies, rules, and application scope.'),
          action: Wrap(
              alignment: WrapAlignment.end,
              spacing: 8,
              runSpacing: 4,
              children: [
                OutlinedButton.icon(
                  onPressed: blocked || state == null
                      ? null
                      : () => _run(_backup,
                          operation: _ProfileOperation.exportBackup),
                  icon: const Icon(Icons.file_upload_outlined),
                  label: Text(_t('导出备份', 'Export backup')),
                ),
                if (widget.profile != null)
                  OutlinedButton.icon(
                    key: const Key('profile-export-raw-yaml'),
                    onPressed: blocked || widget.readSavedYaml == null
                        ? null
                        : () => _run(_exportRawYaml,
                            operation: _ProfileOperation.exportRawYaml),
                    icon: const Icon(Icons.file_download_outlined),
                    label: Text(_t('导出原 YAML', 'Export raw YAML')),
                  ),
              ]),
        ),
        const SizedBox(height: 16),
        ExperienceMessage(
          icon: Icons.restore,
          tone: ExperienceTone.action,
          title: _t('从已有备份恢复', 'Recover from a backup'),
          body: _t('选择文件后，决定创建新配置或替换当前配置，并在应用前查看变化。',
              'Choose a file, decide whether to create or replace a configuration, and review the changes before applying.'),
          action: OutlinedButton.icon(
            onPressed: blocked || _profileMutationBlocked
                ? null
                : () => _run(_restoreBackup,
                    operation: _ProfileOperation.restoreBackup),
            icon: const Icon(Icons.file_open_outlined),
            label: Text(_t('从备份恢复', 'Restore backup')),
          ),
        ),
      ];

  List<Widget> _historyContent(ProfileLifecycleView? state, bool blocked) => [
        ExperienceSectionHeading(
          _t('可恢复版本', 'Versions to restore'),
          trailing: state == null || state.revisions.isEmpty
              ? null
              : ExperienceStatusPill(
                  label: _t('${state.revisions.length} 份',
                      '${state.revisions.length} ${state.revisions.length == 1 ? 'version' : 'versions'}'),
                ),
        ),
        if (state == null)
          ExperienceMessage(
              icon: Icons.sync_problem,
              title: _t('历史版本尚未读取', 'History is not loaded'),
              body: _t('请先读取当前配置，再查看可以恢复的历史版本。',
                  'Load the current configuration to see available previous versions.'))
        else if (state.revisions.isEmpty)
          ProfileEmptyPanel(
              icon: Icons.history_rounded,
              title: _t('还没有可恢复的版本', 'No versions to restore yet'),
              body: _t('修改配置后，这里会保留先前版本。',
                  'Previous versions appear here after configuration changes.'),
              action: OutlinedButton.icon(
                onPressed: () => setState(
                    () => _section = ProfileMaintenanceSection.backups),
                icon: const Icon(Icons.inventory_2_outlined),
                label: Text(_t('前往备份', 'Open backups')),
              )),
        if (state != null)
          for (final revision in state.revisions)
            Padding(
              padding: const EdgeInsets.only(bottom: 8),
              child: ExperienceSection(
                radius: 22,
                padding: const EdgeInsets.fromLTRB(18, 18, 18, 8),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  spacing: 10,
                  children: [
                    Row(spacing: 8, children: [
                      const ExperienceIconTile(Icons.history,
                          tone: ExperienceTone.action),
                      Expanded(
                          child: Text(
                              profilePresentationName(revision.sourceName),
                              style: Theme.of(context).textTheme.titleLarge)),
                    ]),
                    Text(
                      '${formatUnixTimestampMinute(revision.savedAt)} · ${revision.nodeCount} ${_t('节点', 'nodes')} · ${revision.ruleCount} ${_t('附加规则', 'overlay rules')}',
                    ),
                    Align(
                      alignment: AlignmentDirectional.centerEnd,
                      child: TextButton.icon(
                        style: TextButton.styleFrom(
                            backgroundColor:
                                Theme.of(context).colorScheme.primaryContainer),
                        onPressed: blocked || _profileMutationBlocked
                            ? null
                            : () => _run(
                                () => _review(ProfileUpdateView(
                                      profileId: state.profileId,
                                      configurationRevision:
                                          state.configurationRevision,
                                      kind: ProfileUpdateKindView.revision,
                                      repairStateRevision:
                                          state.repairStateRevision,
                                      revisionId: revision.id,
                                    )),
                                operation: _ProfileOperation.restoreRevision),
                        icon: const Icon(Icons.restore),
                        label: Text(_t('预览并恢复', 'Preview and restore')),
                      ),
                    ),
                    if (revision.id.isNotEmpty ||
                        revision.contentSha256.isNotEmpty)
                      TechnicalDetails(key: ValueKey(revision.id), fields: [
                        if (revision.id.isNotEmpty)
                          (_t('修订编号', 'Revision ID'), revision.id),
                        if (revision.contentSha256.isNotEmpty)
                          ('SHA-256', revision.contentSha256),
                      ]),
                  ],
                ),
              ),
            ),
      ];
}

/// Keep the field subtree in place when the display folds with the IME open.
class _ImportLayout extends StatelessWidget {
  const _ImportLayout({
    required this.icon,
    required this.title,
    required this.description,
    required this.note,
    required this.form,
    required this.action,
  });

  final IconData icon;
  final String title, description;
  final Widget note, form, action;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    return LayoutBuilder(builder: (context, constraints) {
      final layout = AtlasPageLayout(
          constraints.maxWidth + NetPilotLayout.pagePadding.horizontal);
      final split = layout.split;
      final inset = layout.inset - NetPilotLayout.pagePadding.left;
      final width =
          (constraints.maxWidth - inset * 2).clamp(0.0, split ? 1000.0 : 530.0);
      final introWidth = split ? (width - layout.gap) * .42 : width;
      final formWidth = split ? width - introWidth - layout.gap : width;
      final radius = BorderRadius.circular(layout.radius);
      final padding = EdgeInsets.symmetric(
          horizontal: layout.cardInset, vertical: layout.cardVertical);
      return Wrap(
        alignment: WrapAlignment.center,
        spacing: layout.gap,
        runSpacing: layout.gap,
        children: [
          SizedBox(
            width: introWidth,
            child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Container(
                    decoration: BoxDecoration(
                      gradient: LinearGradient(
                        begin: Alignment.topLeft,
                        end: Alignment.bottomRight,
                        colors: [
                          colors.surfaceContainerLowest,
                          colors.primaryContainer
                        ],
                      ),
                      borderRadius: radius,
                    ),
                    padding: padding,
                    child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Row(children: [
                            ExperienceIconTile(icon,
                                tone: ExperienceTone.action,
                                size: split ? 44 : 38),
                            const SizedBox(width: 12),
                            Expanded(
                                child: Semantics(
                                    header: true,
                                    child: Text(title,
                                        style: theme.textTheme.headlineSmall
                                            ?.copyWith(
                                                fontSize: split ? 21 : 18,
                                                height: 1.35)))),
                          ]),
                          SizedBox(height: split ? 20 : 10),
                          Text(description,
                              style: theme.textTheme.bodyLarge?.copyWith(
                                  color: colors.onSurfaceVariant,
                                  height: 1.55)),
                        ]),
                  ),
                  if (split) ...[SizedBox(height: layout.gap), note],
                ]),
          ),
          SizedBox(
            width: formWidth,
            child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Material(
                    color: colors.surfaceContainerLowest,
                    borderRadius: radius,
                    child: Padding(
                        padding: padding,
                        child: Column(
                            crossAxisAlignment: CrossAxisAlignment.stretch,
                            children: [
                              form,
                              action,
                            ])),
                  ),
                  if (!split) ...[SizedBox(height: layout.gap), note],
                ]),
          ),
        ],
      );
    });
  }
}

/// Import inputs are displayed in the form and omitted from widget diagnostics.
class _SubscriptionImportController extends TextEditingController {
  @override
  String toString() => 'Subscription import field';
}

Uri? _subscriptionUri(String url) =>
    subscriptionPrefillUri(url, allowInternationalHost: true);

String _subscriptionUrlError(String value, bool zh) {
  // Installation links wrap the URL and have their own larger input limit.
  if (value.startsWith(RegExp(r'https://', caseSensitive: false)) &&
      (value.length > 4096 || utf8.encode(value).length > 4096)) {
    return zh
        ? '订阅地址超过 4096 字节，请向服务商获取较短的完整链接。'
        : 'This URL exceeds 4096 bytes. Ask your provider for a shorter, complete link.';
  }
  return zh ? '请输入有效的 HTTPS 订阅地址。' : 'Enter a valid HTTPS subscription URL.';
}

/// The input owns its controller until the route actually unmounts, including
/// the exit transition while a pending-save or tunnel status update rebuilds.
class _SubscriptionUrlDialog extends StatefulWidget {
  const _SubscriptionUrlDialog(
      {required this.initialUrl,
      required this.initialTrustedLanHttps,
      this.connectionControlsBuilder});
  final String initialUrl;
  final bool initialTrustedLanHttps;
  final ConnectionControlsBuilder? connectionControlsBuilder;

  @override
  State<_SubscriptionUrlDialog> createState() => _SubscriptionUrlDialogState();
}

class _SubscriptionUrlDialogState extends State<_SubscriptionUrlDialog> {
  late final _controller = _SubscriptionImportController()
    ..text = widget.initialUrl;
  late bool _trustedLanHttps = widget.initialTrustedLanHttps;
  String? _addressError;

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    String text(String zh, String en) =>
        context.appLanguage == AppLanguage.zh ? zh : en;
    final existing = widget.initialUrl.isNotEmpty;
    final empty = _controller.text.trim().isEmpty;
    final removing = existing && empty;
    void resetAddressState() => setState(() {
          _trustedLanHttps = false;
          _addressError = null;
        });
    void saveAddress() {
      final url = _controller.text.trim();
      if (url.isNotEmpty && _subscriptionUri(url) == null) {
        setState(
            () => _addressError = _subscriptionUrlError(url, context.t.isZh));
        return;
      }
      Navigator.pop(context, (url: url, trustedLanHttps: _trustedLanHttps));
    }

    return AlertDialog(
      scrollable: true,
      title: Text(text('此配置的订阅地址', 'Profile subscription URL')),
      content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(removing
                ? text('移除订阅后，已保存的配置仍会保留。',
                    'Removing this subscription keeps the saved profile.')
                : text('订阅地址可能包含访问凭据，请勿公开分享。',
                    'Keep this URL private. It may contain credentials.')),
            const SizedBox(height: 12),
            TextField(
                controller: _controller,
                onChanged: (_) => resetAddressState(),
                // Validate the full UTF-8 address. A character limiter would
                // silently turn a long pasted token into a different URL.
                enableIMEPersonalizedLearning: false,
                autocorrect: false,
                enableSuggestions: false,
                keyboardType: TextInputType.url,
                decoration: InputDecoration(
                    labelText: text('HTTPS 订阅地址', 'HTTPS subscription URL'),
                    suffixIcon: _controller.text.isEmpty
                        ? null
                        : IconButton(
                            tooltip: text('清空订阅地址', 'Clear subscription URL'),
                            onPressed: () {
                              _controller.clear();
                              resetAddressState();
                            },
                            icon: const Icon(Icons.close_rounded),
                          ),
                    counterText: '',
                    errorMaxLines: 4,
                    errorText: _addressError),
                minLines: 1,
                maxLines: 4),
            SubscriptionShareButton(
              url: _controller.text.trim(),
              connectionControlsBuilder: widget.connectionControlsBuilder,
            ),
            _TrustedLanSubscriptionChoice(
                value: _trustedLanHttps,
                onChanged: _subscriptionUri(_controller.text.trim()) == null
                    ? null
                    : (value) => setState(() => _trustedLanHttps = value)),
          ]),
      actions: [
        TextButton(
            onPressed: () => Navigator.pop(context),
            child: Text(text('取消', 'Cancel'))),
        FilledButton(
            onPressed: !existing && empty ? null : saveAddress,
            child: Text(removing
                ? text('移除订阅', 'Remove subscription')
                : text('保存地址', 'Save URL'))),
      ],
    );
  }
}

class _TrustedLanSubscriptionChoice extends StatelessWidget {
  const _TrustedLanSubscriptionChoice(
      {required this.value, required this.onChanged});

  final bool value;
  final ValueChanged<bool>? onChanged;

  @override
  Widget build(BuildContext context) {
    final zh = context.appLanguage == AppLanguage.zh;
    final change = onChanged;
    return CheckboxListTile(
      key: const Key('subscription-trusted-lan'),
      contentPadding: EdgeInsets.zero,
      value: value,
      title: Text(zh ? '此地址位于可信局域网' : 'This URL is on a trusted local network'),
      subtitle: Text(
        zh
            ? '仅通过 Wi-Fi 或以太网手动检查。服务器需提供 Android 信任的 HTTPS 证书。'
            : 'Check manually over Wi-Fi or Ethernet. The server needs an HTTPS certificate Android trusts.',
        style: Theme.of(context).textTheme.bodySmall?.copyWith(
              color: Theme.of(context).colorScheme.onSurfaceVariant,
              height: 1.45,
            ),
      ),
      onChanged: change == null ? null : (value) => change(value ?? false),
    );
  }
}
