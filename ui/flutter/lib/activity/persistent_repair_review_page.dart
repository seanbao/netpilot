import 'dart:async';
import 'dart:math' as math;

import 'package:flutter/material.dart';

import '../design/atlas_sections.dart';
import 'activity_review_layout.dart';
import '../bridge/control_v1_adapters.dart';
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import '../bridge/gen/netpilot/v1/read_models.pb.dart' as reads;
import '../bridge/models.dart';
import '../bridge/persistent_repair_models.dart';
import '../bridge/scoped_persistent_repair_validation.dart';
import '../bridge/target_operation_intent_models.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';
import '../rules/persistent_repairs_panel.dart';
import '../rules/persistent_repair_draft_store.dart';
import '../rules/persistent_repair_draft_session.dart';
import 'target_evidence_presentation.dart';
import 'target_operation_coordinator.dart';
import 'target_operation_pending_card.dart';
import 'verification_path_result.dart';

/// Saving starts from a completed, fixed-address comparison. Editing a scope
/// invalidates the lease and acknowledgements; recovery never resubmits it.
class PersistentRepairReviewPage extends StatefulWidget {
  const PersistentRepairReviewPage(
      {super.key,
      required this.client,
      required this.operations,
      required this.profile,
      required this.configurationRevision,
      this.observation,
      required this.comparisonIdentity,
      this.selectedPath,
      this.scopedReference,
      this.scopedContext,
      this.scopedCandidate,
      this.comparisonReference = '',
      required this.isCurrentOwner,
      required this.connectionControlsBuilder,
      required this.onChanged,
      this.draftStore,
      this.authority,
      this.nowMs})
      : assert(scopedContext == null
            ? scopedReference == null &&
                observation != null &&
                selectedPath != null
            : observation == null &&
                selectedPath == null &&
                scopedCandidate != null &&
                comparisonReference != '');
  final PersistentRepairPreviewClientPort client;
  final TargetOperationCoordinator operations;
  final ProfileView profile;
  final String configurationRevision, comparisonIdentity;
  final pb.RuntimeTemporaryTargetObservationRef? observation;
  final reads.PathRef? selectedPath;
  final pb.RuntimeTemporaryTargetScopedReference? scopedReference;
  final pb.RuntimeTemporaryTargetScopedContext? scopedContext;
  final pb.RuntimeTemporaryTargetScopedCandidate? scopedCandidate;
  final String comparisonReference;
  final bool Function() isCurrentOwner;
  final ConnectionControlsBuilder connectionControlsBuilder;
  final ValueChanged<CoreStateVersionView> onChanged;
  final Listenable? authority;
  final int Function()? nowMs;
  final PersistentRepairDraftStore? draftStore;
  @override
  State<PersistentRepairReviewPage> createState() =>
      _PersistentRepairReviewPageState();
}

class _PersistentRepairReviewPageState extends State<PersistentRepairReviewPage>
    with WidgetsBindingObserver {
  final _fields = List.generate(4, (_) => TextEditingController());
  PersistentRepairPreviewView? _review;
  TargetOperationIntentSnapshotView? _completed;
  CoreStateVersionView? _committedVersion;
  pb.RuntimePersistentRepairMutationResult? _committedResult;
  String? _recordId, _error;
  bool _advanced = false, _expandedAck = false, _priorityAck = false;
  bool _withinAck = false,
      _otherAck = false,
      _directionAck = false,
      _persistentAck = false;
  bool get _scoped => widget.scopedContext != null;
  pb.RuntimeTargetIdentity get _target =>
      widget.scopedContext?.target ?? widget.observation!.target;
  bool get _within =>
      widget.scopedCandidate!.rootName == widget.scopedContext!.originalAdapter;
  bool get _directToProxy =>
      widget.scopedContext!.originalDirection == 'direct' &&
      widget.scopedCandidate!.direction == 'proxy';
  bool get _proxyToDirect =>
      widget.scopedContext!.originalDirection == 'proxy' &&
      widget.scopedCandidate!.direction == 'direct';
  bool get _permissionReady =>
      !_scoped ||
      (_within ? _withinAck : _otherAck) &&
          (!(_directToProxy || _proxyToDirect) || _directionAck);
  bool _busy = false,
      _foreground = true,
      _submitted = false,
      _scopeInitialized = false;
  int _generation = 0, _receivedAt = 0, _budget = 0;
  Stopwatch? _clock;
  Timer? _timer;
  PersistentRepairDraftSession? _draft;
  PersistentRepairDraft? _restoredDraft;
  pb.RuntimeScopedPersistentPathRecipe? _draftRecipe;
  bool _closing = false, _allowPop = false, _draftInputError = false;
  bool get _draftReady => _draft == null || _draft!.initialized;
  bool get _draftNeedsReview =>
      _scoped && _draftRecipe == null && _draftInputError;
  String get _draftStatusText {
    final draft = _draft!;
    if (draft.loading) return text('正在读取草稿…', 'Loading draft…');
    if (draft.saving) return text('正在保存草稿…', 'Saving draft…');
    if (draft.error != null || _draftInputError && !_draftNeedsReview) {
      return text(
          '草稿尚未保存；请重试或减少输入内容。', 'Draft not saved. Retry or shorten the input.');
    }
    if (_scoped && _draftRecipe == null) {
      return text('首次方案预览前，新修改尚未保存。确认所需权限并刷新方案后，才能保存草稿。',
          'New edits are not saved before the first preview. Confirm the required permissions and refresh the proposal to save a draft.');
    }
    return text('编辑内容会自动保存，可从规则页继续。',
        'Edits are saved automatically. Continue from Rules.');
  }

  int get _now => widget.nowMs?.call() ?? DateTime.now().millisecondsSinceEpoch;
  String text(String zh, String en) => targetText(context, zh, en);
  bool get _leaseCurrent =>
      mounted &&
      _foreground &&
      widget.isCurrentOwner() &&
      _review != null &&
      _review!.canApplyAt(_now) &&
      _now >= _receivedAt &&
      (_clock?.elapsedMilliseconds ?? _budget) < _budget;
  bool get _canSave =>
      !_busy &&
      !_submitted &&
      _draftReady &&
      !_draftInputError &&
      _leaseCurrent &&
      widget.operations.canCreate &&
      (!_review!.scopeExpanded || _expandedAck) &&
      (!_scoped || _persistentAck) &&
      (_review!.facts.potentialPriorityChanges.isEmpty || _priorityAck);

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    widget.authority?.addListener(_authorityChanged);
    widget.operations.addListener(_changed);
    if (widget.draftStore case final store?) {
      _draft = PersistentRepairDraftSession(store, widget.profile.id, _target)
        ..addListener(_changed);
      _initializeDraft();
    } else {
      _preview();
    }
    _timer = Timer.periodic(const Duration(seconds: 1), (_) {
      if (mounted && _foreground && _review != null) setState(() {});
    });
  }

  void _changed() {
    if (mounted) setState(() {});
  }

  Future<void> _initializeDraft() async {
    try {
      final value = await _draft!.load();
      if (!mounted) return;
      setState(() {
        _error = null;
        _restoredDraft = value;
        _draftRecipe = value?.scopedRecipe;
        if (value != null) {
          _advanced = value.customScope;
          for (var i = 0; i < 4; i++) {
            _fields[i].text = value.fields[i];
          }
          _scopeInitialized = true;
        }
      });
      // Persisted text is never a retained preview. Restoration requires the
      // user's fresh review of the current comparison and collection.
      if (value == null) await _preview();
    } catch (_) {
      if (mounted) setState(() => _error = 'draftLoad');
    }
  }

  void _queueDraft() {
    final draft = _draft;
    if (draft == null || !draft.initialized || _submitted) return;
    if (_scoped && _draftRecipe == null) {
      // A scoped recipe must come from a current native review. Until then,
      // keep raw input editable, but never mistake an empty write queue for a
      // saved draft or fabricate a recipe just to persist it.
      final saved = draft.saved;
      _draftInputError = _advanced != (saved?.customScope ?? false) ||
          List.generate(_fields.length,
                  (i) => _fields[i].text != (saved?.fields[i] ?? ''))
              .any((changed) => changed);
      _changed();
      return;
    }
    try {
      final value = PersistentRepairDraft(
          profileId: widget.profile.id,
          configurationRevision: widget.configurationRevision,
          target: _target,
          selectedPath: _scoped ? null : widget.selectedPath,
          scopedRecipe: _scoped ? _draftRecipe : null,
          fields: _fields.map((v) => v.text).toList(),
          customScope: _advanced,
          writeId: PersistentRepairDraft.newWriteId(),
          updatedAtMs: _now);
      _draftInputError = false;
      unawaited(draft.update(value).then((_) {}));
    } catch (_) {
      _draftInputError = true;
    }
    _changed();
  }

  Future<void> _close() async {
    if (_closing) return;
    setState(() {
      _closing = true;
      _invalidate();
    });
    final okay = !_draftInputError && (_draft == null || await _draft!.flush());
    if (!mounted) return;
    if (!okay) {
      setState(() {
        _closing = false;
        // Closing invalidated the local preview and its eventual finally
        // cannot release busy. Keep edits usable when the draft stays here,
        // without releasing an actual mutation owned by the coordinator.
        if (!widget.operations.busy) _busy = false;
        _error = 'draft';
      });
      return;
    }
    setState(() => _allowPop = true);
    Navigator.of(context).pop();
  }

  Future<void> _closeUnsaved() async {
    final leave = await showDialog<bool>(
        context: context,
        builder: (context) => connectionAwareDialog(context,
            controlsBuilder: widget.connectionControlsBuilder,
            child: AlertDialog(
                title: Text(text('放弃未保存的修改？', 'Discard unsaved changes?')),
                content: Text(text('已保存的草稿会保留。本页尚未保存的修改可能丢失。',
                    'Saved drafts remain. Changes not saved from this page may be lost.')),
                actions: [
                  TextButton(
                      onPressed: () => Navigator.pop(context, false),
                      child: Text(text('继续编辑', 'Keep editing'))),
                  TextButton(
                      onPressed: () => Navigator.pop(context, true),
                      child: Text(text('退出页面', 'Leave page')))
                ])));
    if (leave == true && mounted) {
      setState(() => _allowPop = true);
      Navigator.of(context).pop();
    }
  }

  void _invalidate() {
    _generation++;
    _review = null;
    _clock = null;
    _expandedAck = false;
    _priorityAck = false;
    _persistentAck = false;
  }

  void _authorityChanged() {
    if (!mounted) return;
    if (!widget.isCurrentOwner()) {
      _invalidate();
      if (!widget.operations.busy) _busy = false;
    }
    setState(() {});
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    _foreground = state == AppLifecycleState.resumed;
    if (!_foreground && !_submitted) {
      _withinAck = _otherAck = _directionAck = false;
      _invalidate();
      if (!widget.operations.busy) _busy = false;
    }
    _changed();
  }

  @override
  void dispose() {
    _generation++;
    _timer?.cancel();
    WidgetsBinding.instance.removeObserver(this);
    widget.authority?.removeListener(_authorityChanged);
    widget.operations.removeListener(_changed);
    _draft?.removeListener(_changed);
    _draft?.dispose();
    for (final field in _fields) {
      field.dispose();
    }
    super.dispose();
  }

  List<String> _values(int index) => _fields[index]
      .text
      .split(RegExp(r'[\r\n]+'))
      .map((v) => v.trim())
      .where((v) => v.isNotEmpty)
      .toSet()
      .toList()
    ..sort();
  pb.RuntimePersistentRepairScope _scope() => pb.RuntimePersistentRepairScope(
      domains: _values(0),
      domainSuffixes: _values(1),
      addressPrefixes: _values(2),
      addressProviders: _values(3));

  Future<void> _preview() async {
    if (_busy ||
        !_permissionReady ||
        !_draftReady ||
        _closing ||
        _submitted ||
        !_foreground ||
        !widget.isCurrentOwner() ||
        !widget.operations.canCreate) {
      return;
    }
    _invalidate();
    final generation = _generation;
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final scope = _advanced ? _scope() : null;
      if (scope != null) validatePersistentRepairScope(scope);
      final current = await widget.client.readProfile(widget.profile.id);
      if (!mounted ||
          generation != _generation ||
          !_foreground ||
          !widget.isCurrentOwner()) {
        return;
      }
      final age = _now - current.facts.observedAtUnixMs.toInt();
      if (age < 0 ||
          age >= 5000 ||
          current.facts.configurationRevision != widget.configurationRevision) {
        throw const FormatException('persistent repair collection changed');
      }
      final value = await widget.client.preview(
          pb.PreviewRuntimePersistentRepairRequest(
              profileId: widget.profile.id,
              expectedConfigurationRevision: widget.configurationRevision,
              expectedCollectionRevision: current.facts.collectionRevision,
              observation: _scoped ? null : widget.observation,
              comparisonIdentitySha256:
                  _scoped ? null : widget.comparisonIdentity,
              selectedPath: _scoped ? null : widget.selectedPath,
              scoped: widget.scopedReference,
              comparisonReference: _scoped ? widget.comparisonReference : null,
              selectedCandidateReference:
                  widget.scopedCandidate?.candidateReference,
              persistentPermissions: _scoped
                  ? pb.RuntimeScopedPersistentPermissionIntent(
                      withinOriginalGroup: _within && _withinAck,
                      allowSelectedOtherRoot: !_within && _otherAck,
                      directToProxy: _directToProxy && _directionAck,
                      proxyToDirect: _proxyToDirect && _directionAck)
                  : null,
              scope: scope));
      if (!mounted ||
          generation != _generation ||
          !_foreground ||
          !widget.isCurrentOwner()) {
        return;
      }
      setState(() {
        _review = value;
        if (value.isScoped) _draftRecipe = value.facts.scoped.recipe;
        _receivedAt = _now;
        _budget = math.max(
            0,
            math.min(
                30000, value.facts.validUntilUnixMs.toInt() - _receivedAt));
        _clock = Stopwatch()..start();
        if (!_scopeInitialized || !_advanced) {
          final s = value.scope;
          final lists = [
            s.domains,
            s.domainSuffixes,
            s.addressPrefixes,
            s.addressProviders
          ];
          for (var i = 0; i < _fields.length; i++) {
            _fields[i].text = lists[i].join('\n');
          }
          _scopeInitialized = true;
        }
      });
      _queueDraft();
    } catch (_) {
      if (mounted && generation == _generation) {
        setState(() => _error = 'review');
      }
    } finally {
      if (mounted && generation == _generation) setState(() => _busy = false);
    }
  }

  Future<void> _save() async {
    if (!_canSave) return;
    final review = _review!;
    final command = review.applyCommand(
        acknowledgeExpandedScope: _expandedAck,
        acknowledgePersistent: _persistentAck,
        acknowledgePriority: _priorityAck);
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      if (_draftInputError || _draft != null && !await _draft!.flush()) {
        if (mounted) setState(() => _error = 'draft');
        return;
      }
      if (!mounted) return;
      if (!_leaseCurrent || !identical(_review, review)) {
        setState(() => _error = 'review');
        return;
      }
      final result = await widget.operations.changePersistentRepair(command,
          reviewed: review.isScoped ? null : review.facts.reviewed,
          scoped: review.isScoped ? review.facts.scoped : null,
          priorityChanges: review.facts.potentialPriorityChanges,
          profileDisplayName: widget.profile.sourceName,
          canSendReviewed: () => _leaseCurrent && identical(_review, review));
      if (!mounted) return;
      final completed = widget.operations.snapshot,
          intent = widget.operations.pending;
      if (intent?.isPersistentApply == true &&
          intent!.persistentCommand.command == command &&
          intent.persistentCommand.handle.toProto() == result.mutation.ref) {
        _completed = completed;
      }
      _committedVersion =
          controlV1StateVersionView(result.mutation.stateVersion);
      _recordId = result.result.recordId;
      _committedResult = result.result;
      _submitted = true;
      widget.onChanged(_committedVersion!);
    } catch (_) {
      if (mounted) {
        // A pending durable record blocks another save. Its exact receipt can
        // be queried through the global recovery entry on any page.
        _submitted = widget.operations.pending != null ||
            widget.operations.storageError != null;
        _error = 'save';
      }
    } finally {
      if (mounted) {
        setState(() {
          _invalidate();
          _busy = false;
        });
      }
    }
  }

  Future<void> _done() async {
    final completed = _completed;
    if (_busy || completed == null) return;
    setState(() => _busy = true);
    try {
      await _draft?.discard();
      await widget.operations.dismissReviewed(completed);
      if (mounted) Navigator.of(context).pop();
    } catch (_) {
      if (mounted) setState(() => _error = 'acknowledge');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Widget _scopeSummary(pb.RuntimePersistentRepairScope scope) =>
      Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Text(text('匹配以下任一域名', 'Match any of these domains'),
            style: Theme.of(context).textTheme.labelLarge),
        SelectableText(
            [
              ...scope.domains,
              ...scope.domainSuffixes
                  .map((v) => text('$v（含子域名）', '$v (including subdomains)'))
            ].join(text('、', ', ')),
            style: const TextStyle(fontFamily: 'monospace')),
        const SizedBox(height: 12),
        Text(text('并且匹配以下任一地址', 'And match any of these addresses'),
            style: Theme.of(context).textTheme.labelLarge),
        SelectableText(
            [
              ...scope.addressPrefixes,
              ...scope.addressProviders
                  .map((v) => text('地址集：$v', 'Address set: $v'))
            ].join(text('、', ', ')),
            style: const TextStyle(fontFamily: 'monospace')),
      ]);

  @override
  Widget build(BuildContext context) {
    final review = _review?.facts;
    final path = _scoped
        ? '${widget.scopedCandidate!.rootName} → ${widget.scopedCandidate!.leafName} (native)'
        : widget.selectedPath!.type == reads.PathType.PATH_TYPE_DIRECT
            ? text('直连', 'Direct')
            : widget.selectedPath!.name;
    final original = widget.scopedContext?.originalAdapter;
    final action = !_submitted
        ? FilledButton(
            key: const Key('persistent-save'),
            onPressed: _canSave ? _save : null,
            child: Text(text('保存长期修复', 'Save persistent repair')))
        : _completed != null
            ? FilledButton(
                key: const Key('persistent-done'),
                onPressed: _busy ? null : _done,
                child: Text(text('完成', 'Done')))
            : null;
    final comparison = RouteComparisonStrip(
      original: VerificationRouteLane(
        role: text('原路径', 'Original route'),
        path: original ?? text('未记录', 'Not recorded'),
        status: original == null
            ? text('此记录未提供原线路', 'Original path unavailable in this record')
            : text('来自原配置', 'From the original configuration'),
        tone: original == null ? ExperienceTone.neutral : ExperienceTone.action,
        comparison: true,
      ),
      selected: VerificationRouteLane(
        role: text('新路径', 'New route'),
        path: path,
        status: text('仅后续新连接', 'New connections only'),
        tone: ExperienceTone.positive,
        comparison: true,
      ),
    );
    return PopScope<void>(
        canPop: _allowPop || _draft == null,
        onPopInvokedWithResult: (didPop, _) {
          if (!didPop) unawaited(_close());
        },
        child: Scaffold(
          appBar:
              activityReviewBar(context, text('保存访问修复', 'Save access repair')),
          bottomNavigationBar: ConnectionActionDock(
              contentWidth: 1100,
              action: action,
              controls: widget.connectionControlsBuilder(context,
                  localOperationInProgress: _busy || _closing, compact: true)),
          body: ExperiencePageContent(
              child: SingleChildScrollView(
                  key: const Key('persistent-review-scroll'),
                  padding: activityReviewPadding(context),
                  child: ActivityReviewColumns(overview: [
                    ExperienceSection(
                      radius: 22,
                      padding: const EdgeInsets.all(18),
                      child: Column(
                        spacing: 6,
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: [
                          Text(_target.value,
                              style: Theme.of(context)
                                  .textTheme
                                  .titleLarge
                                  ?.copyWith(fontFamily: 'monospace')),
                          Text(
                              '$path · ${_target.protocol.toUpperCase()} ${_target.port}',
                              style: const TextStyle(fontFamily: 'monospace')),
                          const SizedBox(height: 8),
                          if (_draftReady) comparison,
                        ],
                      ),
                    ),
                    const SizedBox(height: 12),
                    AtlasNote(
                        text('长期修复', 'Persistent repair'),
                        text('为已验证的访问范围保留这条线路。原订阅继续作为基础，修复仅影响后续新连接。',
                            'Keep this route for the verified scope. Original subscription rules remain the baseline; only new connections use the repair.')),
                  ], details: [
                    if (_scoped && !_submitted) ...[
                      ExperienceSection(
                          radius: 22,
                          padding: const EdgeInsets.all(16),
                          child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                CheckboxListTile(
                                    key: const Key(
                                        'persistent-required-permission'),
                                    contentPadding: EdgeInsets.zero,
                                    title: Text(_within
                                        ? text('确认长期使用原策略组内这个分支',
                                            'Confirm this branch within the original group')
                                        : text('确认长期使用所选其他线路',
                                            'Confirm the selected other route')),
                                    value: _within ? _withinAck : _otherAck,
                                    onChanged: _busy
                                        ? null
                                        : (value) => setState(() {
                                              _invalidate();
                                              if (_within) {
                                                _withinAck = value == true;
                                              } else {
                                                _otherAck = value == true;
                                              }
                                            })),
                                if (_directToProxy || _proxyToDirect)
                                  CheckboxListTile(
                                      key: const Key(
                                          'persistent-required-direction'),
                                      contentPadding: EdgeInsets.zero,
                                      title: Text(_directToProxy
                                          ? text('确认此范围由直连改为代理',
                                              'Confirm DIRECT to proxy for this scope')
                                          : text('确认此范围由代理改为直连',
                                              'Confirm proxy to DIRECT for this scope')),
                                      value: _directionAck,
                                      onChanged: _busy
                                          ? null
                                          : (value) => setState(() {
                                                _invalidate();
                                                _directionAck = value == true;
                                              })),
                                Text(text(
                                    '仅确认所选实际分支所需的长期权限。临时授权或一次诊断不代表同意长期保存。',
                                    'Confirms only the long-term permissions needed for this branch. Temporary consent or one diagnostic does not authorize a durable repair.')),
                              ])),
                      const SizedBox(height: 12),
                    ],
                    TargetOperationPendingCard(
                        coordinator: widget.operations,
                        connectionControlsBuilder:
                            widget.connectionControlsBuilder),
                    if (_draft != null) ...[
                      const SizedBox(height: 12),
                      Text(_draftStatusText),
                      if (_restoredDraft != null && _review == null)
                        Text(text('已恢复编辑内容。请刷新方案，重新审阅当前配置和线路对照。',
                            'Edits restored. Refresh the proposal and review the current configuration and route comparison.')),
                      if (_restoredDraft != null &&
                          (_restoredDraft!.configurationRevision !=
                                  widget.configurationRevision ||
                              (!_scoped &&
                                  _restoredDraft!.selectedPath !=
                                      widget.selectedPath) ||
                              (_scoped &&
                                  _review != null &&
                                  _restoredDraft!.scopedRecipe !=
                                      _review!.facts.scoped.recipe)))
                        Text(text('草稿所依据的配置或线路已变化，旧审阅不再适用。',
                            'The draft’s configuration or route changed; its previous review no longer applies.')),
                      if (!_draft!.initialized && !_draft!.loading)
                        TextButton(
                            onPressed: _initializeDraft,
                            child: Text(text('重试读取草稿', 'Retry loading draft'))),
                      if (_draft!.error != null && _draft!.initialized)
                        TextButton(
                            onPressed: () async {
                              await _draft!.flush();
                            },
                            child: Text(text('重试保存草稿', 'Retry saving draft'))),
                      if (_error == 'draft' || _error == 'draftLoad')
                        TextButton(
                            onPressed: _closeUnsaved,
                            child: Text(
                                text('退出，保留已保存草稿', 'Leave with saved draft'))),
                    ],
                    if (!widget.isCurrentOwner())
                      Padding(
                          padding: const EdgeInsets.symmetric(vertical: 12),
                          child: Text(text('当前配置或网络已变化，请返回并重新验证。',
                              'The configuration or network changed. Go back and verify again.'))),
                    if (_error != null)
                      Padding(
                          padding: const EdgeInsets.symmetric(vertical: 12),
                          child: Text(_draftNeedsReview
                              ? text('输入尚未保存。请刷新方案，或明确放弃未保存的修改后退出。',
                                  'Your input is not saved. Refresh the proposal, or explicitly discard unsaved changes to leave.')
                              : _error == 'draft' || _error == 'draftLoad'
                                  ? text('草稿保存状态未确认，请重试，或退出并保留已保存的版本。',
                                      'Draft saving is unconfirmed. Retry, or leave with the saved version.')
                                  : _error == 'review'
                                      ? text(
                                          '未能生成当前修复方案。检查填写范围后刷新；验证过期时需返回重新对照线路。',
                                          'A current review could not be created. Check the scope and refresh; if verification expired, compare the routes again.')
                                      : _error == 'acknowledge'
                                          ? text('保存结果已收到，操作记录仍待确认。请查看上方操作记录。',
                                              'The save receipt was received; its recovery record still needs acknowledgement. Review the operation above.')
                                          : text(
                                              '本次操作结果未能确认。请查询上方操作记录，查询不会再次提交。',
                                              'This operation’s outcome could not be confirmed. Check the record above; checking does not resubmit.'))),
                    if (!_draftReady)
                      Padding(
                        padding: const EdgeInsets.only(top: 8),
                        child: comparison,
                      ),
                    if (!_submitted) ...[
                      if (review != null)
                        ExperienceSection(
                            padding: const EdgeInsets.all(16),
                            child: Semantics(
                                explicitChildNodes: true,
                                child: Column(
                                    crossAxisAlignment:
                                        CrossAxisAlignment.start,
                                    children: [
                                      ExperienceSectionHeading(
                                          text('审阅生效范围', 'Review scope'),
                                          compact: true),
                                      const SizedBox(height: 16),
                                      _scopeSummary(_review!.scope),
                                      if (_review!.isScoped) ...[
                                        const SizedBox(height: 12),
                                        Text(scopedPersistentRecipeLabel(
                                            review.scoped.recipe)),
                                        Text(text(
                                            '嵌套策略组仍由 Native 处理；不展平、不按显示名称推断执行权限。',
                                            'Nested groups retain native behavior. Display names do not grant execution authority.')),
                                        CheckboxListTile(
                                            key: const Key(
                                                'persistent-durable-ack'),
                                            contentPadding: EdgeInsets.zero,
                                            value: _persistentAck,
                                            onChanged: _busy
                                                ? null
                                                : (value) => setState(() =>
                                                    _persistentAck =
                                                        value == true),
                                            title: Text(text('确认长期保存这份修复',
                                                'Confirm saving this durable repair'))),
                                      ],
                                      const SizedBox(height: 12),
                                      Text(text(
                                          '仅 ${_review!.target.protocol.toUpperCase()} ${_review!.target.port} · 后续新连接',
                                          '${_review!.target.protocol.toUpperCase()} ${_review!.target.port} only · New connections')),
                                      if (_review!.scopeExpanded)
                                        CheckboxListTile(
                                            key: const Key(
                                                'persistent-expanded-ack'),
                                            contentPadding: EdgeInsets.zero,
                                            value: _expandedAck,
                                            onChanged: _busy
                                                ? null
                                                : (v) => setState(() =>
                                                    _expandedAck = v == true),
                                            title: Text(text('确认扩大范围',
                                                'Confirm expanded scope')),
                                            subtitle: Text(text(
                                                '新增范围尚未逐项验证，我已检查域名与地址的组合。',
                                                'The added scope was not individually verified. I reviewed the domain and address combination.'))),
                                      if (review.potentialPriorityChanges
                                          .isNotEmpty) ...[
                                        const Divider(height: 24),
                                        Text(
                                            text('可能优先于以下修复',
                                                'May take priority over these repairs'),
                                            style: Theme.of(context)
                                                .textTheme
                                                .titleSmall),
                                        ...review.potentialPriorityChanges.map(
                                            (v) => Padding(
                                                padding:
                                                    const EdgeInsets.symmetric(
                                                        vertical: 8),
                                                child: Column(
                                                    crossAxisAlignment:
                                                        CrossAxisAlignment
                                                            .start,
                                                    children: [
                                                      Text(v.hasScoped()
                                                          ? scopedPersistentRecipeLabel(
                                                              v.scoped.recipe)
                                                          : v.selectedPath ==
                                                                  'DIRECT'
                                                              ? text('直连',
                                                                  'Direct')
                                                              : v.selectedPath),
                                                      _scopeSummary(
                                                          v.hasScoped()
                                                              ? v.scoped.scope
                                                              : v.scope)
                                                    ]))),
                                        CheckboxListTile(
                                            key: const Key(
                                                'persistent-priority-ack'),
                                            contentPadding: EdgeInsets.zero,
                                            value: _priorityAck,
                                            onChanged: _busy
                                                ? null
                                                : (v) => setState(() =>
                                                    _priorityAck = v == true),
                                            title: Text(text('确认以上优先级变化',
                                                'Confirm these priority changes'))),
                                      ],
                                    ]))),
                      const SizedBox(height: 12),
                      ExperienceSection(
                          key: const Key('persistent-scope-settings'),
                          radius: 22,
                          child: ExpansionTile(
                              leading: const ExperienceIconTile(
                                  Icons.tune_rounded,
                                  size: 32),
                              childrenPadding:
                                  const EdgeInsets.fromLTRB(16, 0, 16, 12),
                              key: const Key('persistent-advanced'),
                              title: Text(text('调整范围', 'Adjust scope')),
                              subtitle: Text(text('默认只包含已验证的域名与地址',
                                  'Defaults to the verified domain and address')),
                              children: [
                                SwitchListTile(
                                    title:
                                        Text(text('自定义匹配范围', 'Custom scope')),
                                    value: _advanced,
                                    onChanged: _busy || !_draftReady || _closing
                                        ? null
                                        : (v) => setState(() {
                                              _advanced = v;
                                              _invalidate();
                                              _queueDraft();
                                            })),
                                if (_advanced)
                                  ...List.generate(
                                      4,
                                      (i) => Padding(
                                          padding:
                                              const EdgeInsets.only(bottom: 12),
                                          child: TextField(
                                            key:
                                                ValueKey('persistent-scope-$i'),
                                            controller: _fields[i],
                                            enabled: !_busy &&
                                                _draftReady &&
                                                !_closing,
                                            minLines: 1,
                                            maxLines: 4,
                                            decoration: InputDecoration(
                                                helperMaxLines: 3,
                                                labelText: [
                                                  text('完整域名', 'Exact domains'),
                                                  text('域名后缀',
                                                      'Domain suffixes'),
                                                  text('地址段（CIDR）',
                                                      'Address prefixes (CIDR)'),
                                                  text('订阅中已有的地址集名称',
                                                      'Existing address provider names')
                                                ][i],
                                                helperText: text(
                                                    '每行一个；修改后需重新审阅',
                                                    'One per line; review again after editing')),
                                            onChanged: (_) {
                                              setState(_invalidate);
                                              _queueDraft();
                                            },
                                          ))),
                              ])),
                      if (review != null && !_leaseCurrent)
                        Text(text('本次审阅已过期，请刷新方案。',
                            'This review expired. Refresh the proposal.')),
                      const SizedBox(height: 16),
                      Wrap(spacing: 12, runSpacing: 8, children: [
                        OutlinedButton(
                            key: const Key('persistent-preview'),
                            onPressed: !_busy &&
                                    _permissionReady &&
                                    _draftReady &&
                                    !_closing &&
                                    _foreground &&
                                    widget.isCurrentOwner() &&
                                    widget.operations.canCreate
                                ? _preview
                                : null,
                            child: Text(_busy
                                ? text('正在读取…', 'Reading…')
                                : text('刷新方案', 'Refresh proposal'))),
                      ]),
                    ],
                    if (_submitted) ...[
                      const SizedBox(height: 16),
                      Text(
                          _completed == null
                              ? text('结果待确认', 'Outcome unconfirmed')
                              : text('修复已保存', 'Repair saved'),
                          style: Theme.of(context).textTheme.titleLarge),
                      const SizedBox(height: 8),
                      Text(text('查看实际生效状态，再到原应用重试。连接使用记录不能证明下载或应用操作已完成。',
                          'Check runtime activation, then retry in the original app. Connection records do not establish download or app completion.')),
                      if (_recordId != null)
                        PersistentRepairsPanel(
                            client: widget.client,
                            profileId: widget.profile.id,
                            recordId: _recordId,
                            minimumVersion: _committedVersion,
                            minimumResult: _committedResult),
                    ],
                  ]))),
        ));
  }
}
