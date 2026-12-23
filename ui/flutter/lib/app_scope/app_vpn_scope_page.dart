import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart' show ScrollCacheExtent;
import 'package:flutter/foundation.dart';

import '../app_strings.dart';
import '../app/netpilot_theme.dart';
import '../design/experience_components.dart';
import '../design/connection_controls.dart';
import '../bridge/gen/netpilot/v1/common.pb.dart' as common;
import '../bridge/control_v1_errors.dart';
import '../bridge/daily_use_models.dart';
import 'app_launcher_icon.dart';

typedef _IndexedApp = ({InstalledAppView app, String label, String package});

/// Edits one captured profile. Running updates use the Host's durable artifact
/// replacement path; the form never issues a separate implicit VPN Start.
class AppVpnScopePage extends StatefulWidget {
  const AppVpnScopePage(
      {super.key,
      required this.client,
      required this.profileId,
      this.initialSearchQuery,
      this.initialHighlightPackage,
      this.loadAppIcon,
      this.loadAppLabel,
      this.clearInstalledAppCaches,
      this.readLockdownEnabled,
      this.onSaved,
      this.savedActionBuilder,
      this.connectionControlsBuilder});
  final ConnectionControlsBuilder? connectionControlsBuilder;
  final DailyUseClientPort client;
  final String profileId;
  final String? initialSearchQuery;
  final String? initialHighlightPackage;
  final AppLauncherIconLoader? loadAppIcon;
  final Future<String?> Function(String)? loadAppLabel;
  final Future<void> Function({required bool includeInventory})?
      clearInstalledAppCaches;
  final Future<bool?> Function()? readLockdownEnabled;
  final Future<void> Function(RuntimeMutationCommit)? onSaved;

  /// Only after commit and readback. The profile owner can offer a permission
  /// review for this revision without resubmitting the scope edit.
  final Widget Function(String revision, Widget saved)? savedActionBuilder;

  @override
  State<AppVpnScopePage> createState() => _AppVpnScopePageState();
}

class _AppVpnScopePageState extends State<AppVpnScopePage>
    with WidgetsBindingObserver {
  final _scrollController = ScrollController();
  AppVpnScopeView? _baseline;
  Set<String> _baselinePackages = const {};
  List<_IndexedApp> _apps = const [];
  bool _hasAppKinds = false;
  int _selectedRevision = 0;
  (List<_IndexedApp>, String, bool, bool?, bool)? _visibleKey;
  int _visibleRevision = -1;
  List<InstalledAppView> _visible = const [];
  Map<String, int> _matchOrder = const {};
  Set<String> _packagesToAdd = {};
  int _totalApps = 0;
  Set<String> _installedPackages = const {};
  Map<String, int> _labelCounts = const {};
  final Set<String> _selected = {};
  String _mode = 'all';
  String get _initialQuery =>
      widget.initialHighlightPackage?.trim() ??
      widget.initialSearchQuery?.trim() ??
      '';
  late final _search = TextEditingController(text: _initialQuery);
  bool _selectedFirst = false;
  bool? _systemApps;
  bool _loading = true;
  bool _saving = false;
  bool _failed = false;
  bool _loadFailed = false;
  bool _inventoryFailed = false;
  bool? _loadingSinglePackage;
  bool get _inventoryLoading => _loadingSinglePackage != null;
  bool _fullInventoryLoaded = false;
  final _labelReads = <String, Future<String?>>{};
  final _resolvedLabels = <String, String>{};
  Timer? _labelSearch;
  int _labelSearchRevision = 0;
  int _inventoryGeneration = 0;
  bool _profileUnavailable = false;
  bool _saved = false;
  bool _leaveApproved = false;
  bool _showingLeavePrompt = false;
  int _readGeneration = 0;
  int _lockdownRead = 0;
  bool? _lockdownEnabled;
  ({AppVpnScopeView selection, NetPilotMutationHandle handle})? _pendingSave;

  bool get _editingBlocked =>
      (_loading && _baseline != null) || _saving || _pendingSave != null;
  bool get _dirty {
    final baseline = _baseline;
    return baseline != null &&
        (_mode != baseline.mode ||
            _mode != 'all' && !setEquals(_selected, _baselinePackages));
  }

  void _setBaseline(AppVpnScopeView scope) {
    _baseline = scope;
    _baselinePackages = scope.packages.toSet();
  }

  bool get _zh => context.appLanguage == AppLanguage.zh;
  String text(String zh, String en) => _zh ? zh : en;

  Future<T?> _showDialog<T>(
          {required BuildContext context, required WidgetBuilder builder}) =>
      showDialog<T>(
          context: context,
          builder: (context) => connectionAwareDialog(context,
              controlsBuilder: widget.connectionControlsBuilder,
              child: builder(context)));

  late final VoidCallback _cancelInitialRead;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _cancelInitialRead = runAfterRouteTransition(context, _load);
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) _refreshLockdown();
  }

  Future<void> _refreshLockdown() async {
    final read = widget.readLockdownEnabled;
    if (read == null) return;
    final generation = ++_lockdownRead;
    bool? enabled;
    try {
      enabled = await read();
    } catch (_) {
      // Inspection is optional when the VPN service is unavailable.
    }
    if (mounted && generation == _lockdownRead && _lockdownEnabled != enabled) {
      setState(() => _lockdownEnabled = enabled);
    }
  }

  @override
  void dispose() {
    _cancelInitialRead();
    _labelSearch?.cancel();
    AppLauncherIcon.clearCache();
    unawaited(widget.clearInstalledAppCaches?.call(includeInventory: false));
    WidgetsBinding.instance.removeObserver(this);
    _search.dispose();
    _scrollController.dispose();
    super.dispose();
  }

  Future<void> _load({bool refreshApps = false}) async {
    _refreshLockdown();
    final generation = ++_readGeneration;
    setState(() {
      _loading = true;
      _failed = false;
      _loadFailed = false;
      _profileUnavailable = false;
    });
    try {
      final scope = await widget.client.appVpnScope(widget.profileId);
      if (!mounted || generation != _readGeneration) return;
      setState(() {
        _setBaseline(scope);
        _selectedRevision++;
        _mode = scope.mode;
        _selected
          ..clear()
          ..addAll(scope.packages);
        _loading = false;
      });
      if (_mode != 'all' || _initialQuery.isNotEmpty) {
        unawaited(_loadInventory(refreshApps));
      } else if (refreshApps) {
        _inventoryGeneration++;
        _loadingSinglePackage = null;
        _fullInventoryLoaded = false;
        _labelReads.clear();
        _resolvedLabels.clear();
        _scheduleLabelSearch();
        AppLauncherIcon.clearCache();
        try {
          await widget.clearInstalledAppCaches?.call(includeInventory: true);
        } catch (_) {
          // The saved all-apps scope is available even if launcher inspection failed.
        }
      }
    } catch (_) {
      if (mounted && generation == _readGeneration) {
        setState(() {
          _loading = false;
          _failed = true;
          _loadFailed = true;
        });
      }
    }
  }

  Future<String?> _localizedLabel(String package) =>
      _labelReads.putIfAbsent(package, () async {
        final generation = _inventoryGeneration;
        try {
          final label = await widget.loadAppLabel?.call(package);
          if (mounted && generation == _inventoryGeneration && label != null) {
            _resolvedLabels[package] = label;
            if (label != package) {
              final query = _search.text.trim().toLowerCase();
              final matchesPackage = package.toLowerCase().contains(query);
              final newMatch =
                  !matchesPackage && label.toLowerCase().contains(query);
              if (matchesPackage || newMatch) {
                setState(() {
                  if (newMatch) _visibleKey = null;
                });
              }
            }
          }
          return label;
        } catch (_) {
          return null;
        }
      });

  void _scheduleLabelSearch() {
    _labelSearch?.cancel();
    final revision = ++_labelSearchRevision;
    final query = _search.text.trim().toLowerCase();
    if (query.isEmpty ||
        _mode == 'all' ||
        !_fullInventoryLoaded ||
        widget.loadAppLabel == null ||
        query == _initialQuery.toLowerCase() ||
        _installedPackages.contains(query)) {
      return;
    }
    // Unseen launcher labels can match a name search too. Resolve a few per
    // frame, only while the user still has this search open.
    _labelSearch = Timer(const Duration(milliseconds: 250), () async {
      final pending = _apps
          .where((entry) =>
              entry.app.label == entry.app.packageName &&
              !_resolvedLabels.containsKey(entry.app.packageName))
          .iterator;
      while (mounted && revision == _labelSearchRevision) {
        final batch = <Future<String?>>[];
        while (batch.length < 4 && pending.moveNext()) {
          batch.add(_localizedLabel(pending.current.app.packageName));
        }
        if (batch.isEmpty) return;
        await Future.wait(batch);
        if (!mounted || revision != _labelSearchRevision) return;
        await WidgetsBinding.instance.endOfFrame;
      }
    });
  }

  Future<void> _loadInventory(bool refresh) async {
    final singlePackage = _mode == 'all';
    if (!refresh &&
        (_fullInventoryLoaded ||
            _loadingSinglePackage == false ||
            (singlePackage &&
                (_initialQuery.isEmpty || _loadingSinglePackage == true)))) {
      return;
    }
    final generation = ++_inventoryGeneration;
    _labelSearch?.cancel();
    _labelSearchRevision++;
    setState(() => _loadingSinglePackage = singlePackage);
    try {
      if (refresh) {
        _labelReads.clear();
        _resolvedLabels.clear();
        AppLauncherIcon.clearCache();
        await widget.clearInstalledAppCaches?.call(includeInventory: true);
        if (!mounted || generation != _inventoryGeneration) return;
      }
      final apps = singlePackage
          ? [
              if (await _localizedLabel(_initialQuery) case final label?)
                InstalledAppView(packageName: _initialQuery, label: label)
            ]
          : await widget.client.installedApps();
      if (!mounted || generation != _inventoryGeneration) return;
      final labelCounts = <String, int>{};
      final indexed = [
        for (final app in apps)
          (
            app: app,
            label: app.label.trim().toLowerCase(),
            package: app.packageName.toLowerCase(),
          ),
      ];
      for (final entry in indexed) {
        labelCounts.update(entry.label, (count) => count + 1,
            ifAbsent: () => 1);
      }
      setState(() {
        _fullInventoryLoaded = !singlePackage;
        _inventoryFailed = false;
        _loadingSinglePackage = null;
        _apps = indexed;
        _installedPackages = {for (final app in apps) app.packageName};
        _labelCounts = labelCounts;
        _hasAppKinds = apps.any((app) => app.isSystem != null);
        if (!_hasAppKinds) _systemApps = null;
      });
      _scheduleLabelSearch();
    } catch (_) {
      if (mounted && generation == _inventoryGeneration) {
        setState(() {
          _inventoryFailed = true;
          _loadingSinglePackage = null;
        });
      }
    }
  }

  String get _unknownLockdownMessage => text(
      '未纳入 VPN 的应用使用系统网络。如果已开启“阻止未使用 VPN 的连接”，Android 会阻止这些应用联网。',
      'Apps outside the VPN use the system network unless “Block connections without VPN” is enabled. When enabled, Android blocks their connections.');

  String _confirmationMessage(String mode) {
    final reconnect = text('如果 VPN 正在运行，将短暂断开并以新的应用名单重新连接。',
        'If the VPN is running, it will briefly disconnect and reconnect with the new application list.');
    final review = widget.savedActionBuilder == null
        ? ''
        : text('已有的选路授权会暂停，需重新确认。',
            'Existing routing permissions pause until you review them.');
    final effect =
        [review, reconnect].where((s) => s.isNotEmpty).join(_zh ? '' : ' ');
    if (mode == 'all') return effect;
    final routing = switch (_lockdownEnabled) {
      true => text('锁定模式已开启，Android 会阻止未纳入 VPN 的应用联网。',
          'Lockdown is enabled. Android blocks connections from apps outside the VPN.'),
      false => text('未纳入 VPN 的应用使用系统网络。此设置不会为应用选择不同出口。',
          'Apps outside the VPN use the system network. This does not assign different outbound routes to apps.'),
      null => _unknownLockdownMessage,
    };
    return _zh ? '$effect$routing' : '$effect $routing';
  }

  Future<void> _save() async {
    FocusManager.instance.primaryFocus?.unfocus();
    final baseline = _baseline;
    if (baseline == null ||
        _loading ||
        _failed ||
        _editingBlocked ||
        !_dirty ||
        (_mode == 'include' && _selected.isEmpty)) {
      return;
    }
    final selection = AppVpnScopeView(
        mode: _mode,
        packages: _mode == 'all' ? const [] : (_selected.toList()..sort()),
        configurationRevision: baseline.configurationRevision);
    setState(() {
      _saving = true;
      _failed = false;
      _loadFailed = false;
      _saved = false;
    });
    final confirmed = await _showDialog<bool>(
        context: context,
        builder: (context) => AlertDialog(
              scrollable: true,
              title: Text(text('应用到此配置？', 'Apply to this profile?')),
              content: SingleChildScrollView(
                  child: Text(_confirmationMessage(selection.mode))),
              actions: [
                TextButton(
                    onPressed: () => Navigator.pop(context, false),
                    child: Text(text('取消', 'Cancel'))),
                FilledButton(
                    key: const Key('app-scope-confirm'),
                    onPressed: () => Navigator.pop(context, true),
                    child: Text(text('应用', 'Apply'))),
              ],
            ));
    if (!mounted) return;
    if (confirmed != true) {
      setState(() => _saving = false);
      return;
    }
    await _persistSelection(selection);
  }

  Future<void> _persistSelection(AppVpnScopeView selection,
      {NetPilotMutationHandle? resumeHandle}) async {
    FocusManager.instance.primaryFocus?.unfocus();
    setState(() {
      _saving = true;
      _failed = false;
      _loadFailed = false;
    });
    var commitConfirmed = false;
    try {
      final commit = await widget.client.updateAppVpnScope(
          widget.profileId, selection,
          resumeHandle: resumeHandle);
      commitConfirmed = true;
      // A confirmed commit is not submitted again if hydration fails.
      if (mounted) {
        setState(() {
          _pendingSave = null;
          _setBaseline(selection);
          _saved = true;
        });
      }
      await widget.onSaved?.call(commit);
      if (mounted) await _load();
    } on NetPilotMutationPendingException catch (error) {
      if (mounted) {
        setState(() {
          _pendingSave = (selection: selection, handle: error.handle);
          _failed = true;
        });
      }
    } catch (error) {
      // This catch belongs to the original typed update/replay, never a
      // QueryMutation NOT_FOUND. Only Core can establish a deleted target;
      // missing Host results and retryable/unclassified errors keep custody.
      final targetMissing = !commitConfirmed &&
          error is NetPilotControlV1Exception &&
          !error.retryable &&
          error.origin == common.ErrorOrigin.ERROR_ORIGIN_CORE &&
          error.code == common.ErrorCode.ERROR_CODE_NOT_FOUND;
      if (mounted) {
        setState(() {
          _profileUnavailable = targetMissing;
          if (targetMissing && resumeHandle != null ||
              error is NetPilotControlV1Exception &&
                  !error.retryable &&
                  const {
                    common.ErrorCode.ERROR_CODE_CONFLICT,
                    common.ErrorCode.ERROR_CODE_INVALID_ARGUMENT,
                    common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
                  }.contains(error.code)) {
            _pendingSave = null;
          }
          _failed = true;
        });
      }
    } finally {
      if (mounted) {
        setState(() => _saving = false);
        WidgetsBinding.instance.addPostFrameCallback((_) {
          if (mounted) scrollToStart(context, _scrollController);
        });
      }
    }
  }

  Future<bool> _confirmDiscard({required bool reload}) async =>
      await _showDialog<bool>(
          context: context,
          builder: (context) => AlertDialog(
                scrollable: true,
                title: Text(text('放弃未保存的选择？', 'Discard unsaved selection?')),
                content: Text(text('已保存的应用范围不会改变。',
                    'The saved application scope will stay unchanged.')),
                actions: [
                  TextButton(
                      onPressed: () => Navigator.pop(context, false),
                      child: Text(text('继续编辑', 'Keep editing'))),
                  FilledButton(
                      key: const Key('app-scope-discard'),
                      onPressed: () => Navigator.pop(context, true),
                      child: Text(reload
                          ? text('放弃并重新读取', 'Discard and reload')
                          : text('放弃选择', 'Discard selection'))),
                ],
              )) ??
      false;

  Future<void> _requestLeave() async {
    if (_editingBlocked || _showingLeavePrompt) return;
    _showingLeavePrompt = true;
    final discard = await _confirmDiscard(reload: false);
    _showingLeavePrompt = false;
    if (!mounted || !discard) return;
    setState(() => _leaveApproved = true);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) Navigator.of(context).pop();
    });
  }

  Future<void> _requestReload() async {
    FocusManager.instance.primaryFocus?.unfocus();
    if (_editingBlocked) return;
    if (_dirty && !await _confirmDiscard(reload: true)) return;
    if (mounted) {
      await _load(refreshApps: true);
    }
  }

  void _setAppSelected(InstalledAppView app, bool selected) {
    final package = app.packageName;
    if (_editingBlocked ||
        _selected.contains(package) == selected ||
        selected && _selected.length >= AppVpnScopeView.maxPackages) {
      return;
    }
    setState(() {
      if (selected) {
        _selected.add(package);
      } else {
        _selected.remove(package);
      }
      if (_visibleRevision == _selectedRevision) {
        // Only this row can move. Keep the original catalog order within
        // the selected and unselected groups.
        if (_visible.length < _totalApps) {
          if (selected) {
            _packagesToAdd.remove(package);
          } else {
            _packagesToAdd.add(package);
          }
        }
        if (_visibleKey?.$5 == true) {
          final rows = List.of(_visible)..remove(app);
          final index = rows.indexWhere((other) {
            final otherSelected = _selected.contains(other.packageName);
            return selected != otherSelected
                ? selected
                : _matchOrder[other.packageName]! > _matchOrder[package]!;
          });
          rows.insert(index < 0 ? rows.length : index, app);
          _visible = rows;
        }
        _visibleRevision++;
      }
      _selectedRevision++;
      _saved = false;
    });
  }

  void _clearSelected() {
    FocusManager.instance.primaryFocus?.unfocus();
    setState(() {
      _selected.clear();
      _selectedRevision++;
      _saved = false;
    });
  }

  void _selectMatching(Set<String> packages) {
    FocusManager.instance.primaryFocus?.unfocus();
    if (_editingBlocked ||
        _selected.union(packages).length > AppVpnScopeView.maxPackages) {
      return;
    }
    setState(() {
      _selectedRevision++;
      _selected.addAll(packages);
      _saved = false;
    });
  }

  void _updateVisibleApps(String query, {required bool exactPackage}) {
    final key = (_apps, query, exactPackage, _systemApps, _selectedFirst);
    if (key == _visibleKey && _selectedRevision == _visibleRevision) return;
    final missing = {...?_baseline?.packages, ..._selected}
        .where((p) => !_installedPackages.contains(p))
        .toList();
    final matching = [
      for (final entry in _apps)
        if ((_systemApps == null || entry.app.isSystem == _systemApps) &&
            (exactPackage
                ? (widget.initialHighlightPackage == null
                    ? entry.package == query
                    : entry.app.packageName == _initialQuery)
                : entry.label.contains(query) ||
                    entry.package.contains(query) ||
                    (_resolvedLabels[entry.app.packageName]
                            ?.toLowerCase()
                            .contains(query) ??
                        false)))
          entry.app,
      if (_systemApps == null)
        for (final name in missing)
          if (exactPackage
              ? (widget.initialHighlightPackage == null
                  ? name.toLowerCase() == query
                  : name == _initialQuery)
              : name.toLowerCase().contains(query))
            InstalledAppView(packageName: name, label: ''),
    ];
    _totalApps = _apps.length + missing.length;
    _packagesToAdd = {
      if (matching.length < _totalApps)
        for (final app in matching)
          if (!_selected.contains(app.packageName)) app.packageName,
    };
    _matchOrder = {
      if (_selectedFirst)
        for (final (index, app) in matching.indexed) app.packageName: index,
    };
    _visible = _selectedFirst
        ? [
            for (final app in matching)
              if (_selected.contains(app.packageName)) app,
            for (final app in matching)
              if (!_selected.contains(app.packageName)) app,
          ]
        : matching;
    _visibleKey = key;
    _visibleRevision = _selectedRevision;
  }

  @override
  Widget build(BuildContext context) {
    final query = _search.text.trim().toLowerCase();
    final initialQuery = _initialQuery.toLowerCase();
    final openedForApp = initialQuery.isNotEmpty;
    final showAppList = _baseline != null && (_mode != 'all' || openedForApp);
    _updateVisibleApps(query,
        exactPackage: openedForApp && query == initialQuery);
    final visible = _visible;
    final scopeModes = [
      ExperienceSectionHeading(text('范围模式', 'Scope mode')),
      _scopeModes(context),
    ];
    final atLimit = _selected.length >= AppVpnScopeView.maxPackages;
    final pending = _pendingSave;
    final settledSaved = _saved && !_failed && !_saving && !_loading && !_dirty;
    Widget afterSave(Widget button) {
      final builder = widget.savedActionBuilder;
      final revision = _baseline?.configurationRevision;
      if (!settledSaved ||
          builder == null ||
          revision == null ||
          revision.isEmpty) {
        return button;
      }
      return builder(revision, button);
    }

    final settledErrorAtAction = _failed &&
        pending == null &&
        _baseline != null &&
        (_saved || !_loadFailed);
    final errorFeedback = _failed
        ? Semantics(
            liveRegion: true,
            child: ExperienceMessage(
              key: const Key('app-scope-error'),
              icon: Icons.info_outline,
              title: pending != null
                  ? text('保存结果待确认', 'Save outcome unknown')
                  : text('需要处理', 'Needs attention'),
              body: pending != null
                  ? text('这次保存尚未确认。请查询同一次操作，不要重复保存。已选应用会保留，确认结果后才可离开。',
                      'This save is not confirmed. Check the same operation instead of saving again. Your selection is retained until the outcome is known.')
                  : _profileUnavailable
                      ? text('目标配置已不存在，本次保存未应用。可以返回并重新选择配置；不要重新提交原操作。',
                          'The target configuration no longer exists. This save was not applied. Return and choose a configuration; do not submit the original operation anew.')
                      : _saved
                          ? text('设置已保存，刷新失败。请重新读取以确认当前状态。',
                              'Settings were saved, but refresh failed. Reload to confirm the current state.')
                          : _loadFailed
                              ? text('暂时无法读取应用范围。已保存的设置不受影响，请重新读取。',
                                  'The application scope could not be loaded. Saved settings are unchanged. Reload to try again.')
                              : text('未能确认操作完成，选择仍保留在此页。重新读取当前配置后核对再试。',
                                  'Could not confirm completion. Your selection is still here. Reload and review the current configuration before trying again.'),
              action: pending != null
                  ? null
                  : TextButton(
                      onPressed: _saving ? null : _requestReload,
                      child: Text(text('重新读取配置', 'Reload configuration')),
                    ),
            ))
        : null;
    return PopScope(
      canPop: !_editingBlocked && (!_dirty || _leaveApproved),
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) _requestLeave();
      },
      child: Scaffold(
        appBar: AppBar(
            toolbarHeight:
                MediaQuery.textScalerOf(context).scale(1) > 1.3 ? 104 : 56,
            title: Text(text('VPN 应用范围', 'VPN application scope'))),
        body: SafeArea(
            child: ConnectionPageBody(
                controlsBuilder: widget.connectionControlsBuilder,
                localOperationInProgress: _loading || _editingBlocked,
                child: Align(
                  alignment: Alignment.topCenter,
                  child: ConstrainedBox(
                    constraints: const BoxConstraints(
                        maxWidth: NetPilotLayout.maximumContentWidth),
                    child: _loading && _baseline == null
                        ? Padding(
                            padding: NetPilotLayout.pagePadding,
                            child: ExperienceLoadFeedback(
                                label: text(
                                    '正在读取应用范围', 'Loading application scope')))
                        : Column(
                            crossAxisAlignment: CrossAxisAlignment.stretch,
                            children: [
                                Expanded(
                                    child: CustomScrollView(
                                  key: const Key('app-scope-scroll'),
                                  scrollCacheExtent:
                                      const ScrollCacheExtent.pixels(0),
                                  controller: _scrollController,
                                  keyboardDismissBehavior:
                                      ScrollViewKeyboardDismissBehavior.onDrag,
                                  slivers: [
                                    SliverPadding(
                                        padding: NetPilotLayout.pagePadding
                                            .copyWith(bottom: 0),
                                        sliver: SliverToBoxAdapter(
                                          child: Column(
                                            crossAxisAlignment:
                                                CrossAxisAlignment.stretch,
                                            children: [
                                              Row(children: [
                                                const ExperienceIconTile(
                                                    Icons.shield_outlined,
                                                    tone:
                                                        ExperienceTone.action),
                                                const SizedBox(width: 10),
                                                Expanded(
                                                    child: Text(
                                                        _mode == 'all'
                                                            ? text(
                                                                '选择哪些应用进入 VPN。VPN 内按当前配置选路。',
                                                                'Choose which apps use the VPN. Routing follows the active profile.')
                                                            : text(
                                                                '应用提示离线？登录等功能可能依赖其他应用，请一并检查它们的分流设置。',
                                                                'App says it’s offline? Check whether sign-in or other features rely on an app with different VPN settings.'),
                                                        style: Theme.of(context)
                                                            .textTheme
                                                            .bodyMedium
                                                            ?.copyWith(
                                                                color: NetPilotTheme
                                                                    .brandDeep))),
                                              ]),
                                              if (_loading)
                                                ExperienceLoadFeedback(
                                                    label: text(
                                                        '正在刷新', 'Refreshing'),
                                                    refreshing: true),
                                              if (errorFeedback != null &&
                                                  !settledErrorAtAction) ...[
                                                const SizedBox(height: 16),
                                                errorFeedback,
                                              ],
                                              if (_baseline != null &&
                                                  !openedForApp)
                                                ...scopeModes,
                                              ExperienceAnimatedSize(
                                                  child: _baseline != null &&
                                                          _lockdownEnabled !=
                                                              false &&
                                                          _mode != 'all'
                                                      ? ExperienceMessage(
                                                          icon: Icons
                                                              .lock_outline,
                                                          tone: ExperienceTone
                                                              .caution,
                                                          title: _lockdownEnabled ==
                                                                  null
                                                              ? _unknownLockdownMessage
                                                              : text(
                                                                  '系统已开启“阻止未使用 VPN 的连接”（锁定模式）：未走 VPN 的应用将被系统拦截，无法直连。',
                                                                  'Android "Block connections without VPN" (Lockdown) is enabled: apps outside the VPN are blocked by the system instead of using direct network.'),
                                                        )
                                                      : const SizedBox
                                                          .shrink()),
                                              if (showAppList) ...[
                                                ExperienceSectionHeading(text(
                                                    '应用名单', 'Applications')),
                                                if (_inventoryLoading)
                                                  Text(text('正在读取设备应用…',
                                                      'Loading device apps…'))
                                                else if (_inventoryFailed)
                                                  ExperienceMessage(
                                                    icon: Icons.info_outline,
                                                    title: text(
                                                        '无法刷新设备应用名单。仍可编辑已保存的应用。',
                                                        'Could not refresh device apps. You can still edit saved packages.'),
                                                    action: TextButton(
                                                        onPressed: () =>
                                                            _loadInventory(
                                                                true),
                                                        child: Text(text(
                                                            '重新读取设备应用',
                                                            'Retry device apps'))),
                                                  )
                                                else if (_apps.length >= 512)
                                                  Text(text(
                                                      '最多显示 512 个设备应用，已保存的包名也会列出。',
                                                      'Showing up to 512 device apps plus saved packages.')),
                                                _appListControls(
                                                  context,
                                                  hasAppKinds: _hasAppKinds,
                                                  total: _totalApps,
                                                  visible: visible.length,
                                                  packagesToAdd: _packagesToAdd,
                                                ),
                                                if (openedForApp &&
                                                    visible.isEmpty)
                                                  Padding(
                                                    padding: const EdgeInsets
                                                        .symmetric(vertical: 8),
                                                    child: Text(text(
                                                        '当前应用名单中没有匹配项',
                                                        'No matching app in the current list')),
                                                  ),
                                              ],
                                            ],
                                          ),
                                        )),
                                    if (showAppList)
                                      SliverPadding(
                                        padding: NetPilotLayout.pagePadding
                                            .copyWith(top: 0),
                                        sliver: SliverList.builder(
                                          itemCount: visible.length,
                                          itemBuilder: (context, index) {
                                            final app = visible[index];
                                            final package = app.packageName;
                                            final inventoryLabel =
                                                app.label.trim();
                                            if (inventoryLabel == package &&
                                                widget.loadAppLabel != null) {
                                              unawaited(
                                                  _localizedLabel(package));
                                            }
                                            final label =
                                                _resolvedLabels[package] ??
                                                    inventoryLabel;
                                            final highlighted = package ==
                                                    widget
                                                        .initialHighlightPackage
                                                        ?.trim() &&
                                                _installedPackages
                                                    .contains(package);
                                            final outline = highlighted
                                                ? RoundedRectangleBorder(
                                                    side: const BorderSide(
                                                        color: NetPilotTheme
                                                            .brand),
                                                    borderRadius:
                                                        BorderRadius.circular(
                                                            NetPilotRadii
                                                                .control))
                                                : null;
                                            final icon = AppLauncherIcon(
                                              packageName: _installedPackages
                                                      .contains(package)
                                                  ? package
                                                  : null,
                                              load: widget.loadAppIcon,
                                            );
                                            if (_mode == 'all') {
                                              return ListTile(
                                                shape: outline,
                                                key: ValueKey(
                                                    'app-scope-$package'),
                                                minTileHeight: NetPilotLayout
                                                    .minimumTouchTarget,
                                                leading: icon,
                                                trailing: highlighted
                                                    ? TextButton(
                                                        onPressed:
                                                            _editingBlocked
                                                                ? null
                                                                : () {
                                                                    _selectMode(
                                                                        'exclude');
                                                                    setState(
                                                                        () {
                                                                      _selected
                                                                        ..clear()
                                                                        ..add(
                                                                            package);
                                                                      _selectedRevision++;
                                                                      _saved =
                                                                          false;
                                                                    });
                                                                  },
                                                        child: Text(text(
                                                            '绕过 VPN',
                                                            'Bypass VPN')))
                                                    : null,
                                                title: Text(label.isEmpty
                                                    ? package
                                                    : label),
                                                subtitle: Text(label.isEmpty
                                                    ? text('使用 VPN', 'Uses VPN')
                                                    : '$package · ${text('使用 VPN', 'Uses VPN')}'),
                                              );
                                            }
                                            final showPackage = label.isEmpty ||
                                                label != inventoryLabel ||
                                                (_labelCounts[label
                                                            .toLowerCase()] ??
                                                        0) >
                                                    1 ||
                                                query.isNotEmpty &&
                                                    package
                                                        .toLowerCase()
                                                        .contains(query);
                                            return CheckboxListTile(
                                              tileColor:
                                                  _selected.contains(package)
                                                      ? NetPilotTheme.graphBlue
                                                      : null,
                                              shape: outline ??
                                                  RoundedRectangleBorder(
                                                      borderRadius:
                                                          BorderRadius.circular(
                                                              NetPilotRadii
                                                                  .control)),
                                              key: ValueKey(
                                                  'app-scope-${app.packageName}'),
                                              dense: true,
                                              visualDensity:
                                                  VisualDensity.standard,
                                              controlAffinity:
                                                  ListTileControlAffinity
                                                      .leading,
                                              secondary:
                                                  widget.loadAppIcon == null
                                                      ? null
                                                      : icon,
                                              value:
                                                  _selected.contains(package),
                                              title: Text(label.isNotEmpty
                                                  ? label
                                                  : !_installedPackages
                                                          .contains(package)
                                                      ? text('未在当前应用列表中找到',
                                                          'Not found in the current app list')
                                                      : text('应用名称未知',
                                                          'App name unavailable')),
                                              subtitle: showPackage
                                                  ? Text(package,
                                                      style: const TextStyle(
                                                          fontFamily:
                                                              'monospace'))
                                                  : null,
                                              onChanged: _editingBlocked ||
                                                      (atLimit &&
                                                          !_selected.contains(
                                                              package))
                                                  ? null
                                                  : (value) => _setAppSelected(
                                                      app, value == true),
                                            );
                                          },
                                        ),
                                      ),
                                    if (_baseline != null && openedForApp)
                                      SliverPadding(
                                        padding: NetPilotLayout.pagePadding
                                            .copyWith(top: 0),
                                        sliver: SliverToBoxAdapter(
                                          child: Column(
                                            crossAxisAlignment:
                                                CrossAxisAlignment.stretch,
                                            children: scopeModes,
                                          ),
                                        ),
                                      ),
                                  ],
                                )),
                                if (settledErrorAtAction &&
                                    errorFeedback != null)
                                  Flexible(
                                    child: SingleChildScrollView(
                                      primary: false,
                                      padding: const EdgeInsets.fromLTRB(
                                          16, 0, 16, 8),
                                      child: errorFeedback,
                                    ),
                                  ),
                                if (_baseline != null)
                                  ConnectionActionDock(
                                    contentWidth:
                                        NetPilotLayout.maximumContentWidth,
                                    controls: Padding(
                                      padding: const EdgeInsets.fromLTRB(
                                          12, 5, 12, 8),
                                      child: afterSave(FilledButton(
                                        key: const Key('app-scope-save'),
                                        style: settledSaved
                                            ? FilledButton.styleFrom(
                                                disabledBackgroundColor:
                                                    NetPilotTheme
                                                        .healthySurface,
                                                disabledForegroundColor:
                                                    NetPilotTheme.healthy,
                                              )
                                            : null,
                                        onPressed: _saving
                                            ? null
                                            : pending != null
                                                ? () => _persistSelection(
                                                    pending.selection,
                                                    resumeHandle:
                                                        pending.handle)
                                                : _failed ||
                                                        !_dirty ||
                                                        (_mode == 'include' &&
                                                            _selected.isEmpty)
                                                    ? null
                                                    : _save,
                                        child: settledSaved
                                            ? Semantics(
                                                identifier:
                                                    'netpilot.app_scope.saved',
                                                liveRegion: true,
                                                child: Text(
                                                  text(
                                                      '应用范围已保存', 'Scope saved'),
                                                  textAlign: TextAlign.center,
                                                ),
                                              )
                                            : Text(
                                                _saving
                                                    ? text('正在应用…', 'Applying…')
                                                    : pending != null
                                                        ? text('查询保存结果',
                                                            'Check save outcome')
                                                        : text('保存应用范围',
                                                            'Save application scope'),
                                                textAlign: TextAlign.center),
                                      )),
                                    ),
                                  ),
                              ]),
                  ),
                ))),
      ),
    );
  }

  Widget _appListControls(
    BuildContext context, {
    required bool hasAppKinds,
    required int total,
    required int visible,
    required Set<String> packagesToAdd,
  }) {
    final selected = _selected.length;
    const limit = AppVpnScopeView.maxPackages;
    final exceedsLimit = selected + packagesToAdd.length > limit;
    final theme = Theme.of(context);
    return ExperienceSection(
      padding: const EdgeInsets.all(12),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          TextField(
            key: const Key('app-scope-search'),
            enableIMEPersonalizedLearning: false,
            autocorrect: false,
            enableSuggestions: false,
            controller: _search,
            enabled: !_editingBlocked,
            textInputAction: TextInputAction.search,
            decoration: InputDecoration(
              filled: true,
              labelText: text('搜索应用或包名', 'Search app or package'),
              prefixIcon: const Icon(Icons.search),
              suffixIcon: _search.text.isEmpty
                  ? null
                  : IconButton(
                      key: const Key('app-scope-clear-search'),
                      tooltip: text('清空搜索', 'Clear search'),
                      onPressed: _editingBlocked
                          ? null
                          : () {
                              setState(_search.clear);
                              _scheduleLabelSearch();
                            },
                      icon: const Icon(Icons.close),
                    ),
            ),
            onChanged: (_) {
              setState(() {});
              _scheduleLabelSearch();
            },
          ),
          const SizedBox(height: 8),
          if (_mode != 'all')
            Semantics(
              liveRegion: true,
              child: Text(
                text('已选 $selected / 共 $total',
                    '$selected selected / $total apps'),
                style: theme.textTheme.titleSmall
                    ?.copyWith(color: NetPilotTheme.navigation),
              ),
            ),
          if (visible != total && _mode != 'all')
            Text(text('显示 $visible 个应用', '$visible apps shown'),
                style: theme.textTheme.bodySmall),
          Wrap(
            spacing: 6,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              if (hasAppKinds)
                for (final (kind, label) in [
                  (null, text('全部', 'All apps')),
                  (false, text('用户应用', 'User apps')),
                  (true, text('系统应用', 'System apps')),
                ])
                  ChoiceChip(
                    label: Text(label),
                    selected: _systemApps == kind,
                    onSelected: _editingBlocked
                        ? null
                        : (_) {
                            FocusManager.instance.primaryFocus?.unfocus();
                            setState(() => _systemApps = kind);
                          },
                    materialTapTargetSize: MaterialTapTargetSize.padded,
                  ),
              if (_mode != 'all') ...[
                FilterChip(
                  key: const Key('app-scope-selected-first'),
                  label: Text(text('已选置顶', 'Selected first')),
                  selected: _selectedFirst,
                  onSelected: _editingBlocked
                      ? null
                      : (value) {
                          FocusManager.instance.primaryFocus?.unfocus();
                          setState(() => _selectedFirst = value);
                        },
                  materialTapTargetSize: MaterialTapTargetSize.padded,
                ),
                if (selected > 0)
                  TextButton(
                    key: const Key('app-scope-clear-selected'),
                    onPressed: _editingBlocked ? null : _clearSelected,
                    child: Text(text('清空已选', 'Clear selected')),
                  ),
                if (packagesToAdd.isNotEmpty)
                  TextButton(
                    key: const Key('app-scope-select-matching'),
                    onPressed: _editingBlocked || exceedsLimit
                        ? null
                        : () => _selectMatching(packagesToAdd),
                    child: Text(text('全选当前筛选', 'Select matching')),
                  ),
              ],
            ],
          ),
          if (exceedsLimit || selected >= limit)
            Text(
              exceedsLimit
                  ? text('最多选择 $limit 个应用，请缩小搜索范围。',
                      'You can select up to $limit apps. Narrow your search.')
                  : text('已达到 $limit 个应用的上限。', '$limit app limit reached.'),
              style: theme.textTheme.bodySmall,
            ),
          if (_mode == 'include' && selected == 0)
            Text(text('至少选择一个应用。', 'Select at least one application.'),
                style: TextStyle(color: theme.colorScheme.error)),
          if (visible == 0)
            ExperienceMessage(
              icon: Icons.search_off,
              title: text('没有匹配的应用。', 'No matching applications.'),
              action:
                  _mode == 'all' || _search.text.isEmpty && _systemApps == null
                      ? null
                      : TextButton(
                          key: const Key('app-scope-reset-filters'),
                          onPressed: _editingBlocked
                              ? null
                              : () {
                                  FocusManager.instance.primaryFocus?.unfocus();
                                  setState(() {
                                    _search.clear();
                                    _systemApps = null;
                                  });
                                  _scheduleLabelSearch();
                                },
                          child: Text(text('清除筛选', 'Clear filters'))),
            ),
        ],
      ),
    );
  }

  Widget _scopeModes(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final modes = [
      (
        'all',
        Icons.apps_rounded,
        text('所有应用', 'All applications'),
        text('所有应用都纳入 VPN。', 'Every application uses the VPN.')
      ),
      (
        'include',
        Icons.playlist_add_check_rounded,
        text('仅选中的应用', 'Only selected applications'),
        _lockdownEnabled == true
            ? text('名单以外的应用将被系统阻止联网。',
                'Android blocks connections from applications outside this list.')
            : _lockdownEnabled == null
                ? text(
                    '仅名单内的应用纳入 VPN。', 'Only listed applications use the VPN.')
                : text('名单以外的应用使用系统网络。',
                    'Applications outside this list use the system network.')
      ),
      (
        'exclude',
        Icons.alt_route_rounded,
        text('绕过选中的应用', 'Bypass selected applications'),
        _lockdownEnabled == true
            ? text('名单内的应用将被系统阻止联网，其余纳入 VPN。',
                'Android blocks connections from listed applications. All others use the VPN.')
            : _lockdownEnabled == null
                ? text('名单内的应用不纳入 VPN，其余应用纳入 VPN。',
                    'Listed applications bypass the VPN. All others use it.')
                : text('名单内的应用使用系统网络，其余纳入 VPN。',
                    'Listed applications use the system network; all others use the VPN.')
      ),
    ];
    return LayoutBuilder(builder: (context, constraints) {
      const gap = 8.0;
      final horizontal = constraints.maxWidth >= 720 &&
          MediaQuery.textScalerOf(context).scale(1) <= 1.3;
      final tiles = [
        for (final (mode, icon, title, description) in modes)
          Semantics(
            checked: _mode == mode,
            inMutuallyExclusiveGroup: true,
            enabled: !_editingBlocked,
            label: '$title. $description',
            onTap: _editingBlocked ? null : () => _selectMode(mode),
            child: ExcludeSemantics(
              child: ExperienceSection(
                tone: _mode == mode
                    ? ExperienceTone.action
                    : ExperienceTone.neutral,
                borderColor: _mode == mode ? colors.primary : null,
                child: ExperienceTactile(
                  enabled: !_editingBlocked,
                  child: ListTile(
                    key: ValueKey('app-scope-mode-$mode'),
                    dense: true,
                    minTileHeight: NetPilotLayout.minimumTouchTarget,
                    minVerticalPadding: NetPilotSpacing.xs,
                    tileColor: _mode == mode ? colors.primaryContainer : null,
                    leading: Stack(clipBehavior: Clip.none, children: [
                      ExperienceIconTile(icon,
                          tone: _mode == mode
                              ? ExperienceTone.action
                              : ExperienceTone.neutral),
                      if (horizontal && _mode == mode)
                        const Positioned(
                            right: -4,
                            bottom: -4,
                            child: DecoratedBox(
                                decoration: BoxDecoration(
                                    color: Colors.white,
                                    shape: BoxShape.circle),
                                child: Icon(Icons.check_circle_rounded,
                                    size: 17,
                                    color: NetPilotTheme.navigation))),
                    ]),
                    trailing: horizontal
                        ? null
                        : Icon(
                            _mode == mode
                                ? Icons.radio_button_checked
                                : Icons.radio_button_off,
                            size: 19,
                            color: _mode == mode
                                ? colors.primary
                                : colors.onSurfaceVariant,
                          ),
                    title: Text(title,
                        style: theme.textTheme.titleSmall?.copyWith(
                            color: _mode == mode
                                ? NetPilotTheme.navigation
                                : NetPilotTheme.graphInk,
                            fontWeight: FontWeight.w700)),
                    subtitle: Padding(
                        padding: const EdgeInsets.only(top: 4),
                        child: Text(description,
                            style: theme.textTheme.bodySmall
                                ?.copyWith(color: NetPilotTheme.graphMuted))),
                    onTap: _editingBlocked ? null : () => _selectMode(mode),
                  ),
                ),
              ),
            ),
          ),
      ];
      if (!horizontal) {
        return Column(
          spacing: gap,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: tiles,
        );
      }
      // Measure each tile at its column width, including the leading icon,
      // before stretching the cards to the height of the tallest wrapped text.
      return Table(
        defaultVerticalAlignment: TableCellVerticalAlignment.intrinsicHeight,
        columnWidths: const {
          1: FixedColumnWidth(gap),
          3: FixedColumnWidth(gap)
        },
        children: [
          TableRow(children: [
            tiles[0],
            const SizedBox.shrink(),
            tiles[1],
            const SizedBox.shrink(),
            tiles[2],
          ]),
        ],
      );
    });
  }

  void _selectMode(String mode) {
    FocusManager.instance.primaryFocus?.unfocus();
    final needsInventory =
        _mode == 'all' && mode != 'all' && !_fullInventoryLoaded;
    setState(() {
      _mode = mode;
      _saved = false;
    });
    if (needsInventory) {
      unawaited(_loadInventory(false));
    } else {
      _scheduleLabelSearch();
    }
  }
}

/// Never checked automatically. The user sees the new set of apps first,
/// then chooses which (if any) routing permissions to grant again.
class AppScopeReviewAction extends StatelessWidget {
  const AppScopeReviewAction(
      {super.key, required this.connected, required this.onPressed});
  final bool connected;
  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) {
    final zh = context.appLanguage == AppLanguage.zh;
    return Semantics(
      identifier: 'netpilot.app_scope.saved',
      liveRegion: true,
      child: FilledButton.tonalIcon(
        key: const Key('app-scope-review'),
        onPressed: connected ? onPressed : null,
        icon: Icon(
            connected ? Icons.alt_route_rounded : Icons.info_outline_rounded),
        label: Text(
            connected
                ? (zh ? '范围已保存 · 重新确认选路授权' : 'Scope saved · Review routing')
                : (zh
                    ? '范围已保存 · 连接后请确认选路授权'
                    : 'Scope saved · Connect to review routing'),
            textAlign: TextAlign.center),
      ),
    );
  }
}
