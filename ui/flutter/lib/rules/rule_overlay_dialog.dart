import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../design/connection_controls.dart';
import '../design/atlas_sections.dart';
import 'routing_layout.dart';
import '../design/connection_choice_field.dart';
import '../design/experience_components.dart';
import '../design/technical_details.dart';
import '../widgets/presentation.dart';
import 'path_order_editor.dart';
import 'rule_overlay_editor.dart';
import 'rule_draft_store.dart';

Future<RuleOverlayDraft?> showRuleOverlayDraftDialog({
  required BuildContext context,
  required RuleOverlayDraft draft,
  required List<PathRefView> availablePaths,
  bool Function()? isCurrent,
  RuleDraftSession? draftSession,
  ConnectionControlsBuilder? connectionControlsBuilder,
  String? title,
  String? submitLabel,
}) {
  final t = context.t;
  return Navigator.of(context, rootNavigator: true).push<RuleOverlayDraft>(
    MaterialPageRoute<RuleOverlayDraft>(
      fullscreenDialog: true,
      builder: (context) => RuleOverlayDialog(
        title: title ?? t.reviewRuleFromObservation,
        draft: draft,
        availablePaths: availablePaths,
        isCurrent: isCurrent,
        draftSession: draftSession,
        submitLabel: submitLabel,
        connectionControlsBuilder: connectionControlsBuilder,
      ),
    ),
  );
}

Future<RuleOverlayDraft?> showRuleOverlayEditDialog({
  required BuildContext context,
  required RuleOverlayView rule,
  required List<PathRefView> availablePaths,
  bool Function()? isCurrent,
  RuleDraftSession? draftSession,
  ConnectionControlsBuilder? connectionControlsBuilder,
}) {
  final t = context.t;
  return showRuleOverlayDraftDialog(
    context: context,
    title: t.editRule,
    draft: rule.toDraft(),
    availablePaths: availablePaths,
    isCurrent: isCurrent,
    draftSession: draftSession,
    submitLabel: t.saveRule,
    connectionControlsBuilder: connectionControlsBuilder,
  );
}

const _matchKinds = <String>[
  'DOMAIN-SUFFIX',
  'DOMAIN',
  'DOMAIN-KEYWORD',
  'IP-CIDR',
  'IP-CIDR6',
  'MATCH',
];

const _strategies = <String>[
  'balanced',
  'latency_first',
  'bandwidth_first',
  'manual_order',
  'sticky',
];

class RuleOverlayDialog extends StatefulWidget {
  const RuleOverlayDialog({
    super.key,
    required this.title,
    required this.draft,
    required this.availablePaths,
    this.submitLabel,
    this.isCurrent,
    this.draftSession,
    this.connectionControlsBuilder,
  });

  final String title;
  final RuleOverlayDraft draft;
  final List<PathRefView> availablePaths;
  final String? submitLabel;

  /// Read-only validation supplied by the interaction owner.
  final bool Function()? isCurrent;
  final RuleDraftSession? draftSession;
  final ConnectionControlsBuilder? connectionControlsBuilder;

  @override
  State<RuleOverlayDialog> createState() => _RuleOverlayDialogState();
}

class _RuleOverlayDialogState extends State<RuleOverlayDialog> {
  late String _kind;
  late String _strategy;
  late int _cacheTtlSeconds;
  late String _pathMode;
  String? _fixedPathKey;
  late final TextEditingController _valueController;
  final _scrollController = ScrollController();
  late final List<String> _pathKeys;
  late List<PathRefView> _availablePaths;
  late RuleOverlayDraft _sourceDraft;
  Future<void> _pendingSave = Future.value();
  bool _loadingDraft = false;
  bool _loadFailed = false;
  bool _saveFailed = false;
  bool _restored = false;
  bool _saving = false;
  bool _closing = false;
  bool _submitting = false;
  bool _allowPop = false;
  bool _hasEditedInput = false;
  int _writeSequence = 0;
  final String _writerId =
      DateTime.now().microsecondsSinceEpoch.toRadixString(36);
  String? _validationErrorKey;
  bool _reviewExpired = false;

  @override
  void initState() {
    super.initState();
    _sourceDraft = widget.draft;
    _availablePaths = widget.availablePaths;
    _kind =
        _matchKinds.contains(widget.draft.kind) ? widget.draft.kind : 'DOMAIN';
    _strategy = _strategies.contains(widget.draft.strategy)
        ? widget.draft.strategy
        : 'balanced';
    _cacheTtlSeconds = ruleCacheTtlOptions.contains(
      widget.draft.cacheTtlSeconds,
    )
        ? widget.draft.cacheTtlSeconds
        : 604800;
    _pathMode = widget.draft.fixedPath == null
        ? ruleOverlayCandidatePathMode
        : ruleOverlayFixedPathMode;
    _fixedPathKey = pathRefForKey(
          widget.draft.fixedPath?.key,
          widget.availablePaths,
        )?.key ??
        (widget.availablePaths.isEmpty
            ? null
            : widget.availablePaths.first.key);
    _valueController = TextEditingController(text: widget.draft.value);
    final draftPathKeys =
        widget.draft.candidatePaths.map((path) => path.key).toList();
    _pathKeys = draftPathKeys.isEmpty
        ? widget.availablePaths.map((path) => path.key).toList()
        : draftPathKeys;
    if (widget.draftSession != null) unawaited(_loadDraft());
  }

  @override
  void dispose() {
    _valueController.dispose();
    _scrollController.dispose();
    super.dispose();
  }

  Future<void> _loadDraft() async {
    setState(() {
      _loadingDraft = true;
      _loadFailed = false;
    });
    try {
      final record = await widget.draftSession!.load();
      if (!mounted) return;
      if (record != null) {
        final input = record.input;
        if (!_matchKinds.contains(input.kind) ||
            !_strategies.contains(input.strategy) ||
            !ruleCacheTtlOptions.contains(input.cacheTtlSeconds)) {
          throw const FormatException('unsupported rule draft editor fields');
        }
        _sourceDraft = input;
        _kind = input.kind;
        _strategy = input.strategy;
        _cacheTtlSeconds = input.cacheTtlSeconds;
        _valueController.text = input.value;
        _pathMode = input.fixedPath == null
            ? ruleOverlayCandidatePathMode
            : ruleOverlayFixedPathMode;
        _fixedPathKey = input.fixedPath?.key;
        _pathKeys
          ..clear()
          ..addAll(input.candidatePaths.map((path) => path.key));
        _restored = true;
        _reviewExpired = !widget.draftSession!.isCurrent;
      }
    } catch (_) {
      if (mounted) _loadFailed = true;
    } finally {
      if (mounted) setState(() => _loadingDraft = false);
    }
  }

  RuleOverlayDraft _inputDraft() {
    final retainedPaths = <String, PathRefView>{
      for (final path in _sourceDraft.candidatePaths) path.key: path,
      if (_sourceDraft.fixedPath case final path?) path.key: path,
      for (final path in _availablePaths) path.key: path,
    };
    return RuleOverlayDraft(
      id: _sourceDraft.id,
      name: _sourceDraft.name,
      enabled: _sourceDraft.enabled,
      kind: _kind,
      value: _valueController.text,
      strategy: _strategy,
      cacheTtlSeconds: _cacheTtlSeconds,
      candidatePaths: [
        for (final key in _pathKeys)
          if (retainedPaths[key] case final path?) path
      ],
      fixedPath: _pathMode == ruleOverlayFixedPathMode
          ? retainedPaths[_fixedPathKey]
          : null,
    );
  }

  void _change(VoidCallback action) {
    _hasEditedInput = true;
    setState(action);
    unawaited(_saveInput());
  }

  Future<bool> _saveInput() async {
    final session = widget.draftSession;
    if (session == null) return true;
    if (_loadingDraft || _loadFailed) return false;
    final input = _inputDraft();
    final saved = session.lastSaved;
    // Inspecting an empty new editor is not unfinished work. Preserve actual
    // edits (including deliberately cleared input) and prefilled suggestions.
    if (!session.hasUnacknowledgedWrite &&
        saved == null &&
        !_hasEditedInput &&
        input.id.isEmpty &&
        input.kind != 'MATCH' &&
        input.value.trim().isEmpty) {
      return true;
    }
    if (!session.hasUnacknowledgedWrite &&
        !_saving &&
        saved != null &&
        jsonEncode(saved.input.toJson()) == jsonEncode(input.toJson()) &&
        jsonEncode(saved.baseline.toJson()) ==
            jsonEncode(session.reviewedBaseline.toJson())) {
      if (mounted && _saveFailed) setState(() => _saveFailed = false);
      return true;
    }
    final sequence = ++_writeSequence;
    final record = RuleDraftRecord(
      baseline: session.reviewedBaseline,
      input: input,
      writeId: '$_writerId:$sequence',
      updatedAtMs: DateTime.now().millisecondsSinceEpoch,
    );
    if (mounted) {
      setState(() {
        _saving = true;
        _saveFailed = false;
      });
    }
    final write = _pendingSave.then((_) => session.save(record));
    _pendingSave = write.catchError((Object _) {});
    try {
      await write;
      if (mounted && sequence == _writeSequence) {
        setState(() => _saving = false);
      }
      return true;
    } catch (_) {
      if (mounted && sequence == _writeSequence) {
        setState(() {
          _saving = false;
          _saveFailed = true;
        });
      }
      return false;
    }
  }

  Future<void> _close({bool discard = false}) async {
    if (_closing || _submitting) return;
    setState(() => _closing = true);
    FocusScope.of(context).unfocus();
    try {
      await _pendingSave;
      if (discard) {
        await widget.draftSession?.discard();
      } else if (!_loadingDraft && !_loadFailed && !await _saveInput()) {
        return;
      }
      if (mounted) _finish();
    } catch (_) {
      if (mounted) setState(() => _saveFailed = true);
    } finally {
      if (mounted) setState(() => _closing = false);
    }
  }

  Future<void> _closeWithoutSaving() async {
    if (_closing || _submitting) return;
    setState(() => _closing = true);
    FocusScope.of(context).unfocus();
    await _pendingSave;
    if (!mounted) return;
    _finish();
  }

  Future<void> _showDraftActions() async {
    if (_closing ||
        _submitting ||
        _loadingDraft ||
        _loadFailed ||
        widget.draftSession == null) {
      return;
    }
    final t = context.t;
    final action = await showDialog<String>(
      context: context,
      builder: (dialogContext) => connectionAwareDialog(
        dialogContext,
        controlsBuilder: widget.connectionControlsBuilder,
        child: SimpleDialog(
          title: Text(t.ruleDraftActions),
          children: [
            SimpleDialogOption(
              onPressed: () => Navigator.pop(dialogContext, 'discard'),
              child: Text(t.ruleDraftDiscard),
            ),
            if (_saveFailed)
              SimpleDialogOption(
                onPressed: () => Navigator.pop(dialogContext, 'close_unsaved'),
                child: Text(t.ruleDraftCloseUnsaved),
              ),
            SimpleDialogOption(
              onPressed: () => Navigator.pop(dialogContext),
              child: Text(t.cancel),
            ),
          ],
        ),
      ),
    );
    if (!mounted || _closing || _submitting) return;
    if (action == 'discard') {
      await _close(discard: true);
    } else if (action == 'close_unsaved') {
      await _closeWithoutSaving();
    }
  }

  void _finish([RuleOverlayDraft? draft]) {
    setState(() => _allowPop = true);
    Navigator.of(context).pop(draft);
  }

  void _expireReview() {
    setState(() => _reviewExpired = true);
    FocusScope.of(context).unfocus();
    if (_scrollController.hasClients) _scrollController.jumpTo(0);
  }

  Future<void> _reviewConfiguration() async {
    final session = widget.draftSession!;
    final current = session.currentBaseline();
    if (current == null ||
        current.profileId != session.reviewedBaseline.profileId) {
      _expireReview();
      return;
    }
    final before = session.reviewedBaseline;
    final t = context.t;
    final accepted = await showDialog<bool>(
        context: context,
        builder: (context) => connectionAwareDialog(context,
            controlsBuilder: widget.connectionControlsBuilder,
            child: AlertDialog(
              scrollable: true,
              title: Text(t.ruleDraftReview),
              content: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text(t.ruleDraftReviewBody),
                    const SizedBox(height: 12),
                    Text(t.ruleDraftDifference(
                        t.match,
                        _ruleDescription(before.originalRule),
                        _ruleDescription(current.originalRule))),
                    Text(t.ruleDraftDifference(
                        t.candidatePathMode,
                        before.availablePaths.map((p) => p.label).join(', '),
                        current.availablePaths.map((p) => p.label).join(', '))),
                    if (before.policySha256 != current.policySha256)
                      Text(t.ruleDraftDifference(
                          t.policy,
                          _policyDescription(before),
                          _policyDescription(current))),
                    if (before.profileContentSha256 !=
                        current.profileContentSha256)
                      Text(t.isZh
                          ? '配置文件内容已变化。'
                          : 'The profile file has changed.'),
                    TechnicalDetails(fields: [
                      (
                        t.isZh ? '原配置 SHA-256' : 'Previous profile SHA-256',
                        before.profileContentSha256
                      ),
                      (
                        t.isZh ? '现配置 SHA-256' : 'Current profile SHA-256',
                        current.profileContentSha256
                      ),
                      (
                        t.isZh ? '原策略 SHA-256' : 'Previous policy SHA-256',
                        before.policySha256
                      ),
                      (
                        t.isZh ? '现策略 SHA-256' : 'Current policy SHA-256',
                        current.policySha256
                      ),
                    ]),
                    if (before.originalRule != null &&
                        current.originalRule == null)
                      Text(t.ruleDraftDeletedRule),
                  ]),
              actions: [
                TextButton(
                    onPressed: () => Navigator.pop(context, false),
                    child: Text(t.cancel)),
                FilledButton(
                    onPressed: () => Navigator.pop(context, true),
                    child: Text(t.ruleDraftAcceptReview))
              ],
            )));
    if (!mounted || accepted != true) return;
    if (!session.adoptReview(current)) {
      _expireReview();
      return;
    }
    setState(() {
      _availablePaths = current.availablePaths;
      _reviewExpired = false;
    });
    await _saveInput();
  }

  String _policyDescription(RuleDraftBaseline baseline) {
    final policy = baseline.runtimePolicy;
    if (policy == null) {
      return context.t.isZh ? '未记录策略参数' : 'Policy parameters unavailable';
    }
    final t = context.t;
    return '${t.strategy(policy.strategy)} · ${t.cacheTtlLabel(policy.cacheTtlSeconds)} · ${policy.candidatePaths.map((path) => path.label).join(', ')}';
  }

  String _ruleDescription(RuleOverlayDraft? rule) => rule == null
      ? '—'
      : [
          matchTitle(context, rule.kind, rule.value),
          rule.enabled ? context.t.enabled : context.t.disabled,
          rule.fixedPath?.label ??
              rule.candidatePaths.map((p) => p.label).join(', '),
          context.t.strategy(rule.strategy),
        ].join(' · ');

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    final layout = AtlasPageLayout(MediaQuery.sizeOf(context).width);
    final editable = !_loadingDraft && !_loadFailed;
    final busy = _closing || _submitting;
    final closeLabel = widget.draftSession == null || !editable
        ? t.cancel
        : t.ruleDraftKeepAndClose;
    return PopScope(
      canPop: _allowPop || (widget.draftSession == null && !busy),
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) unawaited(_close());
      },
      child: Scaffold(
        appBar: AppBar(
          title: Text(widget.title),
          leading: IconButton(
            tooltip: closeLabel,
            onPressed: busy ? null : _close,
            icon: const Icon(Icons.close_rounded),
          ),
          actions: [
            if (widget.draftSession != null && editable)
              IconButton(
                tooltip: t.ruleDraftActions,
                onPressed: busy ? null : _showDraftActions,
                icon: const Icon(Icons.more_vert),
              ),
          ],
        ),
        body: SafeArea(
          top: false,
          child: ConnectionPageBody(
            controlsBuilder: widget.connectionControlsBuilder,
            localOperationInProgress: true,
            child: Column(
              children: [
                Expanded(
                  child: SingleChildScrollView(
                    controller: _scrollController,
                    keyboardDismissBehavior:
                        ScrollViewKeyboardDismissBehavior.onDrag,
                    child: Center(
                      child: ConstrainedBox(
                        constraints: const BoxConstraints(
                          maxWidth: NetPilotLayout.maximumContentWidth,
                        ),
                        child: Padding(
                          padding: layout.padding.copyWith(top: layout.gap),
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.stretch,
                            children: [
                              if (widget.draftSession != null) ...[
                                Padding(
                                    padding:
                                        EdgeInsets.only(bottom: layout.gap),
                                    child: Text(
                                      _loadingDraft
                                          ? t.ruleDraftLoading
                                          : _loadFailed
                                              ? t.ruleDraftLoadFailed
                                              : _saveFailed
                                                  ? t.ruleDraftSaveFailed
                                                  : _saving
                                                      ? t.ruleDraftSaving
                                                      : _restored
                                                          ? t.ruleDraftRestored
                                                          : t.ruleDraftAutosave,
                                      style:
                                          theme.textTheme.bodySmall?.copyWith(
                                        color: _loadFailed || _saveFailed
                                            ? theme.colorScheme.error
                                            : theme
                                                .colorScheme.onSurfaceVariant,
                                      ),
                                    )),
                                if (_loadingDraft) ...[
                                  const SizedBox(height: NetPilotSpacing.sm),
                                  const LinearProgressIndicator(),
                                ],
                                if (_loadFailed)
                                  Align(
                                    alignment: AlignmentDirectional.centerStart,
                                    child: TextButton(
                                      onPressed: busy ? null : _loadDraft,
                                      child: Text(t.retry),
                                    ),
                                  ),
                                if (_saveFailed)
                                  Align(
                                    alignment: AlignmentDirectional.centerStart,
                                    child: TextButton(
                                      onPressed: busy ? null : _saveInput,
                                      child: Text(t.retry),
                                    ),
                                  ),
                              ],
                              if (_reviewExpired) ...[
                                const SizedBox(height: NetPilotSpacing.sm),
                                StatusBanner(
                                  message: widget.draftSession == null
                                      ? t.ruleReviewExpiredInEditor
                                      : t.ruleDraftNeedsReview,
                                  isError: true,
                                ),
                              ],
                              if (editable)
                                ExcludeFocus(
                                  excluding: busy,
                                  child: AbsorbPointer(
                                    absorbing: busy,
                                    child: _editorFields(context),
                                  ),
                                ),
                            ],
                          ),
                        ),
                      ),
                    ),
                  ),
                ),
                ConnectionActionDock(
                  contentWidth: NetPilotLayout.maximumContentWidth,
                  controls: Padding(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 20,
                      vertical: NetPilotSpacing.sm,
                    ),
                    child: Column(
                      mainAxisSize: MainAxisSize.min,
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        if (_validationErrorKey != null) ...[
                          Text(
                            _validationMessage(context),
                            style: theme.textTheme.bodyMedium?.copyWith(
                              color: theme.colorScheme.error,
                            ),
                          ),
                          const SizedBox(height: NetPilotSpacing.xs),
                        ],
                        RoutingDockAction(
                            child: Semantics(
                          identifier: 'netpilot.rule_editor.submit',
                          child: FilledButton(
                            onPressed: !editable || busy
                                ? null
                                : _reviewExpired
                                    ? widget.draftSession == null
                                        ? null
                                        : _reviewConfiguration
                                    : _submit,
                            child: Text(
                                _reviewExpired && widget.draftSession != null
                                    ? t.ruleDraftReview
                                    : widget.submitLabel ?? t.addRule),
                          ),
                        )),
                      ],
                    ),
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  String get _selectionAuthority => jsonEncode([
        widget.draftSession?.reviewedBaseline.toJson(),
        widget.draftSession?.currentBaseline()?.toJson(),
        widget.isCurrent?.call() != false,
        _reviewExpired,
        _closing,
        _submitting,
        _loadingDraft,
        _loadFailed,
        _sourceDraft.id,
        _pathMode,
        _availablePaths.map((path) => path.key).toList(),
      ]);

  bool _selectionCurrent(String authority) =>
      !_closing &&
      !_submitting &&
      !_loadingDraft &&
      !_loadFailed &&
      _selectionAuthority == authority;

  Widget _editorFields(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    final selectionAuthority = _selectionAuthority;
    final kindField = ConnectionChoiceField<String>(
      selectionAuthority: selectionAuthority,
      isSelectionCurrent: () => _selectionCurrent(selectionAuthority),
      connectionControlsBuilder: widget.connectionControlsBuilder,
      initialValue: _kind,
      decoration: InputDecoration(labelText: t.match),
      items: [
        for (final kind in _matchKinds)
          ConnectionChoiceOption(
              value: kind, child: Text(t.matchKindLabel(kind))),
      ],
      onChanged: (value) => _change(() {
        _kind = value!;
        _validationErrorKey = null;
      }),
    );
    final valueField = _kind == 'MATCH'
        ? Text(t.matchAllTrafficHint)
        : Semantics(
            identifier: 'netpilot.rule_editor.target',
            child: TextField(
              controller: _valueController,
              enableIMEPersonalizedLearning: false,
              keyboardType: TextInputType.url,
              style: const TextStyle(fontFamily: 'monospace'),
              autocorrect: false,
              enableSuggestions: false,
              decoration: InputDecoration(
                labelText: t.ruleMatchValueLabel(_kind),
                helperText: t.ruleMatchValueHint(_kind),
                helperMaxLines: 3,
              ),
              onChanged: (_) => _change(() => _validationErrorKey = null),
            ),
          );
    final heading =
        theme.textTheme.titleLarge?.copyWith(fontSize: 18, height: 1.42);
    return RoutingColumns(
      primary: RoutingPanel(
        highlighted: true,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          spacing: NetPilotSpacing.sm,
          children: [
            Row(
              children: [
                const ExperienceIconTile(Icons.track_changes_rounded,
                    tone: ExperienceTone.action, size: 36),
                const SizedBox(width: 10),
                Expanded(
                    child: Semantics(
                        header: true,
                        child: Text(t.ruleEditorTarget, style: heading))),
              ],
            ),
            Align(
              alignment: AlignmentDirectional.centerStart,
              child: ExperienceStatusPill(
                label: _kind,
                monospace: true,
                tone: ExperienceTone.action,
              ),
            ),
            const SizedBox(height: 2),
            LayoutBuilder(builder: (context, constraints) {
              if (constraints.maxWidth < 600 ||
                  MediaQuery.textScalerOf(context).scale(1) > 1.3) {
                return Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    kindField,
                    const SizedBox(height: NetPilotSpacing.md),
                    valueField,
                  ],
                );
              }
              return Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  SizedBox(width: 200, child: kindField),
                  const SizedBox(width: NetPilotSpacing.md),
                  Expanded(child: valueField),
                ],
              );
            }),
          ],
        ),
      ),
      secondary: RoutingPanel(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Semantics(
                header: true, child: Text(t.ruleEditorRouting, style: heading)),
            const SizedBox(height: 12),
            Wrap(
              spacing: NetPilotSpacing.xs,
              runSpacing: NetPilotSpacing.xxs,
              children: [
                for (final (value, icon, label) in [
                  (
                    ruleOverlayCandidatePathMode,
                    Icons.alt_route_rounded,
                    t.ruleEditorAutomatic
                  ),
                  (
                    ruleOverlayFixedPathMode,
                    Icons.push_pin_outlined,
                    t.fixedPathMode
                  ),
                ])
                  ChoiceChip(
                    showCheckmark: false,
                    avatar: Icon(icon, size: 18),
                    label: Text(label),
                    selected: _pathMode == value,
                    onSelected: (_) => _change(() {
                      _pathMode = value;
                      _validationErrorKey = null;
                    }),
                  ),
              ],
            ),
            const SizedBox(height: NetPilotSpacing.sm),
            Text(
              _pathMode == ruleOverlayCandidatePathMode
                  ? t.ruleEditorAutomaticHint
                  : t.ruleEditorFixedHint,
              style: theme.textTheme.bodySmall?.copyWith(
                color: theme.colorScheme.onSurfaceVariant,
              ),
            ),
            const SizedBox(height: NetPilotSpacing.md),
            if (_pathMode == ruleOverlayCandidatePathMode) ...[
              _candidatePaths(context),
              const Divider(height: 16),
              ExpansionTile(
                key: const PageStorageKey('rule-editor-options'),
                tilePadding: EdgeInsets.zero,
                childrenPadding: const EdgeInsets.only(top: NetPilotSpacing.xs),
                title: Text(t.ruleEditorOptions),
                subtitle: Text(
                    '${t.strategy(_strategy)} · ${t.cacheTtlLabel(_cacheTtlSeconds)}'),
                children: [
                  Align(
                    alignment: AlignmentDirectional.centerStart,
                    child: Text(t.ruleEditorOptionsHint,
                        style: theme.textTheme.bodySmall),
                  ),
                  const SizedBox(height: NetPilotSpacing.md),
                  ConnectionChoiceField<String>(
                    selectionAuthority: selectionAuthority,
                    isSelectionCurrent: () =>
                        _selectionCurrent(selectionAuthority),
                    connectionControlsBuilder: widget.connectionControlsBuilder,
                    initialValue: _strategy,
                    decoration: InputDecoration(labelText: t.ruleStrategy),
                    items: [
                      for (final strategy in _strategies)
                        ConnectionChoiceOption(
                            value: strategy, child: Text(t.strategy(strategy))),
                    ],
                    onChanged: (value) => _change(() => _strategy = value!),
                  ),
                  const SizedBox(height: NetPilotSpacing.md),
                  ConnectionChoiceField<int>(
                    selectionAuthority: selectionAuthority,
                    isSelectionCurrent: () =>
                        _selectionCurrent(selectionAuthority),
                    connectionControlsBuilder: widget.connectionControlsBuilder,
                    initialValue: _cacheTtlSeconds,
                    decoration: InputDecoration(labelText: t.cacheTtl),
                    items: [
                      for (final seconds in ruleCacheTtlOptions)
                        ConnectionChoiceOption(
                            value: seconds,
                            child: Text(t.cacheTtlLabel(seconds))),
                    ],
                    onChanged: (value) => _change(() {
                      if (value != null) _cacheTtlSeconds = value;
                    }),
                  ),
                ],
              ),
            ] else
              ConnectionChoiceField<String>(
                selectionAuthority: selectionAuthority,
                isSelectionCurrent: () => _selectionCurrent(selectionAuthority),
                connectionControlsBuilder: widget.connectionControlsBuilder,
                initialValue:
                    _availablePaths.any((path) => path.key == _fixedPathKey)
                        ? _fixedPathKey
                        : null,
                decoration: InputDecoration(labelText: t.fixedPath),
                items: [
                  for (final path in _availablePaths)
                    ConnectionChoiceOption(
                        value: path.key, child: Text(path.label)),
                ],
                onChanged: (value) => _change(() {
                  _fixedPathKey = value;
                  _validationErrorKey = null;
                }),
              ),
          ],
        ),
      ),
    );
  }

  Widget _candidatePaths(BuildContext context) {
    final t = context.t;
    final theme = Theme.of(context);
    final selectionAuthority = _selectionAuthority;
    final keys = _pathKeys.toSet();
    final availableKeys = _availablePaths.map((path) => path.key).toSet();
    final missing = keys.difference(availableKeys).length;
    final paths = pathRefsForKeys(_pathKeys, _availablePaths);
    final preview = paths.take(3).map((path) => path.label).join(' · ');
    return ExpansionTile(
      key: const PageStorageKey('rule-editor-paths'),
      tilePadding: EdgeInsets.zero,
      childrenPadding: const EdgeInsets.only(top: NetPilotSpacing.xs),
      title: Text(t.candidatePaths),
      subtitle: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(keys.isEmpty
              ? t.noCandidatePaths
              : t.ruleEditorPathCount(keys.length)),
          if (missing > 0)
            Text(t.ruleEditorUnavailablePaths(missing),
                style: theme.textTheme.bodySmall
                    ?.copyWith(color: theme.colorScheme.error))
          else if (preview.isNotEmpty)
            Text('$preview${paths.length > 3 ? ' …' : ''}',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: theme.textTheme.bodySmall),
        ],
      ),
      children: [
        PathOrderEditor(
          selectionAuthority: selectionAuthority,
          isSelectionCurrent: () => _selectionCurrent(selectionAuthority),
          connectionControlsBuilder: widget.connectionControlsBuilder,
          paths: _availablePaths,
          selectedPaths: paths,
          enabled: true,
          onChanged: (paths) => _change(() {
            _pathKeys
              ..clear()
              ..addAll(paths.map((path) => path.key));
            _validationErrorKey = null;
          }),
        ),
      ],
    );
  }

  Future<void> _submit() async {
    if (_closing || _submitting || _loadingDraft || _loadFailed) return;
    setState(() => _submitting = true);
    FocusScope.of(context).unfocus();
    try {
      if (widget.isCurrent?.call() == false) {
        _expireReview();
        return;
      }
      final availableKeys = _availablePaths.map((path) => path.key).toSet();
      if ((_pathMode == ruleOverlayCandidatePathMode &&
              _pathKeys.any((key) => !availableKeys.contains(key))) ||
          (_pathMode == ruleOverlayFixedPathMode &&
              !availableKeys.contains(_fixedPathKey))) {
        setState(() => _validationErrorKey = 'missing_paths');
        return;
      }
      final result = buildRuleOverlayDraft(
        id: _sourceDraft.id,
        name: _sourceDraft.name,
        enabled: _sourceDraft.enabled,
        kind: _kind,
        value: _valueController.text,
        pathMode: _pathMode,
        strategy: _strategy,
        cacheTtlSeconds: _cacheTtlSeconds,
        candidatePathKeys: _pathKeys,
        fixedPathKey: _fixedPathKey,
        availablePaths: _availablePaths,
      );
      final draft = result.draft;
      if (draft == null) {
        setState(() {
          _validationErrorKey = result.error?.validationKey ?? 'value';
        });
        return;
      }
      if (!await _saveInput() || !mounted) return;
      if (widget.isCurrent?.call() == false) {
        _expireReview();
        return;
      }
      _finish(draft);
    } finally {
      if (mounted) setState(() => _submitting = false);
    }
  }

  String _validationMessage(BuildContext context) {
    final t = context.t;
    return switch (_validationErrorKey) {
      'missing_paths' => t.ruleDraftMissingPaths,
      'paths' => t.rulePathRequired,
      'path_limit' => t.candidatePathLimit(runtimePolicyPathLimit),
      'fixed_path' => t.fixedPathRequired,
      _ => t.ruleValueRequired,
    };
  }
}
