import 'dart:async';
import 'dart:math' as math;
import 'package:flutter/material.dart';
import '../design/atlas_sections.dart';
import 'activity_review_layout.dart';
import '../bridge/control_v1_adapters.dart';
import '../bridge/control_v1_errors.dart';
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import '../bridge/gen/netpilot/v1/read_models.pb.dart' as reads;
import '../bridge/models.dart';
import '../bridge/target_evidence_models.dart';
import '../bridge/target_operation_intent_models.dart';
import '../bridge/temporary_target_route_models.dart';
import '../bridge/scoped_temporary_target_authorization.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';
import 'target_evidence_presentation.dart';
import 'target_operation_coordinator.dart';
import 'target_operation_pending_card.dart';
import 'temporary_target_presentation.dart';
import 'persistent_repair_review_page.dart';
import 'verification_path_result.dart';
import '../bridge/persistent_repair_models.dart';

class TemporaryTargetRouteReviewPage extends StatefulWidget {
  const TemporaryTargetRouteReviewPage(
      {super.key,
      required this.client,
      required this.operations,
      required this.profile,
      required this.target,
      required this.configurationRevision,
      required this.slotRevision,
      this.observation,
      this.loadAuthoritySource,
      this.onOpenEnhancementGrant,
      required this.isCurrentOwner,
      required this.connectionControlsBuilder,
      required this.onChanged,
      this.authority,
      this.comparisonIdentitySHA256 = '',
      this.comparisonReference = '',
      this.comparisonSelectedCandidateReference = '',
      this.verifiedPath,
      this.nowMs});
  final TemporaryTargetRouteClientPort client;
  final TargetOperationCoordinator operations;
  final ProfileView profile;
  final TargetIdentityView target;
  final String configurationRevision, slotRevision;
  final pb.RuntimeTemporaryTargetObservationRef? observation;
  final TemporaryTargetAuthoritySource? loadAuthoritySource;
  final VoidCallback? onOpenEnhancementGrant;
  final bool Function() isCurrentOwner;
  final ConnectionControlsBuilder connectionControlsBuilder;
  final ValueChanged<CoreStateVersionView> onChanged;
  final Listenable? authority;
  final String comparisonIdentitySHA256;
  final String comparisonReference;
  final String comparisonSelectedCandidateReference;
  final reads.PathRef? verifiedPath;
  final int Function()? nowMs;
  @override
  State<TemporaryTargetRouteReviewPage> createState() =>
      _TemporaryTargetRouteReviewPageState();
}

class _TemporaryTargetRouteReviewPageState
    extends State<TemporaryTargetRouteReviewPage> with WidgetsBindingObserver {
  TemporaryTargetPreviewView? _choices, _review;
  TargetOperationIntentSnapshotView? _completedIntent;
  pb.RuntimeTemporaryTargetScopedCandidate? _selected;
  pb.RuntimeTemporaryTargetScopedReference? _scopedReference;
  String? _error;
  bool _busy = false, _foreground = true, _submitted = false;
  int _duration = 900, _generation = 0, _receivedAt = 0, _leaseBudget = 0;
  late String _slotRevision;
  Stopwatch? _leaseClock;
  Timer? _expiry;
  int _expiryGeneration = 0;
  int get _now => widget.nowMs?.call() ?? DateTime.now().millisecondsSinceEpoch;
  String text(String zh, String en) => targetText(context, zh, en);
  bool get _canApply =>
      !_busy &&
      _foreground &&
      !_submitted &&
      widget.isCurrentOwner() &&
      widget.operations.canCreate &&
      _review != null &&
      _review!.canApplyAt(_now) &&
      _now >= _receivedAt &&
      (_leaseClock?.elapsedMilliseconds ?? _leaseBudget) < _leaseBudget;

  int get _remainingReviewMs {
    final review = _review;
    if (review == null) return 0;
    return math.max(
        0,
        math.min(
            _leaseBudget - (_leaseClock?.elapsedMilliseconds ?? _leaseBudget),
            review.facts.previewValidUntilUnixMs.toInt() - _now));
  }

  void _cancelExpiry() {
    _expiryGeneration++;
    _expiry?.cancel();
    _expiry = null;
  }

  // Preserve the visible per-second countdown, but retain at most one local
  // timer only while this exact foreground review can still expire. This
  // never fetches, renews, restores consent or changes the original clocks.
  void _syncExpiry() {
    _cancelExpiry();
    if (!mounted ||
        !_foreground ||
        _submitted ||
        !widget.isCurrentOwner() ||
        _review == null) {
      return;
    }
    final remaining = _remainingReviewMs;
    if (remaining <= 0 || _now < _receivedAt) return;
    final generation = _expiryGeneration;
    final reviewed = _review;
    _expiry = Timer(Duration(milliseconds: math.min(remaining, 1000)), () {
      if (!mounted ||
          generation != _expiryGeneration ||
          !_foreground ||
          _submitted ||
          !widget.isCurrentOwner() ||
          _review != reviewed) {
        return;
      }
      _expiry = null;
      setState(() {});
      _syncExpiry();
    });
  }

  @override
  void initState() {
    super.initState();
    _slotRevision = widget.slotRevision;
    WidgetsBinding.instance.addObserver(this);
    widget.authority?.addListener(_authorityChanged);
    widget.operations.addListener(_changed);
    _loadChoices();
  }

  @override
  void dispose() {
    _generation++;
    _cancelExpiry();
    WidgetsBinding.instance.removeObserver(this);
    widget.authority?.removeListener(_authorityChanged);
    widget.operations.removeListener(_changed);
    super.dispose();
  }

  void _changed() {
    if (!mounted) return;
    setState(() {});
    _syncExpiry();
  }

  void _authorityChanged() {
    if (!mounted) return;
    if (!widget.isCurrentOwner()) {
      _generation++;
      _review = null;
      _leaseClock = null;
      if (!widget.operations.busy) _busy = false;
    }
    _syncExpiry();
    setState(() {});
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    _foreground = state == AppLifecycleState.resumed;
    if (!_foreground) _cancelExpiry();
    if (!_foreground && !_submitted) {
      _generation++;
      if (!widget.operations.busy) _busy = false;
      _review = null;
      _leaseClock = null;
    }
    if (mounted) {
      setState(() {});
      _syncExpiry();
    }
  }

  pb.PreviewRuntimeTemporaryTargetRouteRequest _request(
          {pb.RuntimeTemporaryTargetScopedCandidate? selected,
          String selectedReference = ''}) =>
      pb.PreviewRuntimeTemporaryTargetRouteRequest(
          profileId: widget.profile.id,
          expectedConfigurationRevision: widget.configurationRevision,
          expectedSlotRevision: _slotRevision,
          scoped: _scopedReference,
          selectedCandidateReference:
              selected?.candidateReference ?? selectedReference,
          // Listing grants no applyable lease or verification. F13 joins its
          // completed diagnostic job to a specific selected opaque branch.
          comparisonReference: selected == null && selectedReference.isEmpty ||
                  widget.comparisonReference.isEmpty
              ? null
              : widget.comparisonReference,
          durationSeconds: _duration);
  Future<void> _loadChoices() async {
    if (_busy || !widget.isCurrentOwner() || _submitted) return;
    _cancelExpiry();
    final generation = ++_generation;
    setState(() {
      _busy = true;
      _error = null;
      _review = null;
      _selected = null;
      _scopedReference = null;
    });
    try {
      final current =
          await widget.client.readTarget(widget.profile.id, widget.target);
      if (!mounted || generation != _generation || !widget.isCurrentOwner()) {
        return;
      }
      if (!current.isFreshAt(_now) ||
          current.facts.configurationRevision != widget.configurationRevision) {
        throw const FormatException('configuration changed');
      }
      _slotRevision = current.facts.slotRevision;
      if (widget.comparisonReference.isNotEmpty) {
        final selected = widget.comparisonSelectedCandidateReference;
        if (selected.isEmpty || widget.comparisonIdentitySHA256.isEmpty) {
          throw const TemporaryTargetAuthorizationUnavailable('comparison');
        }
        // The completed job owns its original private source. Re-reading an
        // expired observation here would discard a valid comparison while the
        // user reads its results. Only Core/Native can prepare a new short
        // preview from that immutable job; these DTOs grant no execution.
        final value =
            await widget.client.preview(_request(selectedReference: selected));
        if (!mounted || generation != _generation || !widget.isCurrentOwner()) {
          return;
        }
        if (!value.isScoped ||
            value.scopedContext.target !=
                temporaryTargetIdentityProto(widget.target) ||
            value.selectedScopedCandidate?.candidateReference != selected ||
            value.scopedContext.verifiedAddresses.length != 1 ||
            value.scopedContext.verifiedAddresses.single
                    .verificationIdentitySha256 !=
                widget.comparisonIdentitySHA256) {
          throw const TemporaryTargetAuthorizationUnavailable('comparison');
        }
        setState(() {
          _choices = value;
          _selected = value.selectedScopedCandidate;
        });
        return;
      }
      final grants = widget.operations.enhancementGrantClient;
      final loadSource = widget.loadAuthoritySource;
      if (grants == null || loadSource == null) {
        throw const TemporaryTargetAuthorizationUnavailable('authorization');
      }
      if (widget.comparisonIdentitySHA256.isNotEmpty &&
          widget.comparisonReference.isEmpty) {
        throw const TemporaryTargetAuthorizationUnavailable('comparison');
      }
      final reference = await readTemporaryTargetScopedReference(
          client: grants,
          loadSource: loadSource,
          profile: widget.profile,
          target: widget.target,
          configurationRevision: widget.configurationRevision,
          nowMs: () => _now);
      if (!mounted || generation != _generation || !widget.isCurrentOwner()) {
        return;
      }
      _scopedReference = reference;
      final value = await widget.client.preview(_request());
      if (!mounted || generation != _generation || !widget.isCurrentOwner()) {
        return;
      }
      final selectedReference = widget.comparisonSelectedCandidateReference;
      if (selectedReference.isNotEmpty &&
          !value.scopedCandidates
              .any((c) => c.candidateReference == selectedReference)) {
        throw const TemporaryTargetAuthorizationUnavailable('comparison');
      }
      setState(() {
        _choices = value;
        if (selectedReference.isNotEmpty) {
          _selected = value.scopedCandidates
              .singleWhere((c) => c.candidateReference == selectedReference);
        }
      });
    } catch (error) {
      if (mounted && generation == _generation) {
        setState(() {
          _error = error is TemporaryTargetAuthorizationUnavailable
              ? error.reason
              : widget.comparisonReference.isNotEmpty
                  ? 'comparison'
                  : 'read';
          _choices = null;
        });
      }
    } finally {
      if (mounted && generation == _generation) {
        setState(() {
          _busy = false;
        });
      }
    }
  }

  Future<void> _preview() async {
    if (_busy ||
        _selected == null ||
        !widget.operations.canCreate ||
        !widget.isCurrentOwner() ||
        _submitted) {
      return;
    }
    _cancelExpiry();
    final generation = ++_generation;
    final request = _request(selected: _selected);
    setState(() {
      _busy = true;
      _error = null;
      _review = null;
    });
    try {
      final review = await widget.client.preview(request);
      if (!mounted ||
          generation != _generation ||
          !widget.isCurrentOwner() ||
          !_foreground) {
        return;
      }
      final now = _now;
      setState(() {
        _review = review;
        _receivedAt = now;
        _leaseBudget = math.max(
            0,
            math.min(
                30000, review.facts.previewValidUntilUnixMs.toInt() - now));
        _leaseClock = Stopwatch()..start();
      });
      _syncExpiry();
    } catch (_) {
      if (mounted && generation == _generation) {
        setState(() {
          _error =
              widget.comparisonReference.isNotEmpty ? 'comparison' : 'preview';
        });
      }
    } finally {
      if (mounted && generation == _generation) {
        setState(() {
          _busy = false;
        });
      }
    }
  }

  Future<void> _apply() async {
    if (!_canApply) return;
    final reviewed = _review!;
    bool current() =>
        mounted &&
        _foreground &&
        widget.isCurrentOwner() &&
        _review == reviewed &&
        reviewed.canApplyAt(_now) &&
        _now >= _receivedAt &&
        (_leaseClock?.elapsedMilliseconds ?? _leaseBudget) < _leaseBudget;
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final result = await widget.operations.changeTemporaryRoute(
          reviewed.applyCommand(),
          reviewedScopedContext: reviewed.facts.scoped,
          reviewedDurationSeconds: reviewed.facts.durationSeconds,
          profileDisplayName: widget.profile.sourceName,
          canSendReviewed: current);
      if (!mounted) return;
      final completed = widget.operations.snapshot;
      final intent = completed?.intent;
      if (intent?.isTemporaryApply == true &&
          intent!.temporaryCommand.command == reviewed.applyCommand() &&
          intent.temporaryCommand.handle.toProto() == result.mutation.ref) {
        _completedIntent = completed;
      }
      setState(() {
        _submitted = true;
        _review = null;
      });
      widget.onChanged(controlV1StateVersionView(result.mutation.stateVersion));
    } on NetPilotMutationPendingException {
      if (mounted) {
        setState(() {
          _submitted = true;
          _review = null;
          _error = 'pending';
        });
      }
    } catch (_) {
      if (mounted) {
        setState(() {
          _review = null;
          _error = 'apply';
        });
      }
    } finally {
      if (mounted) {
        setState(() {
          _busy = false;
        });
        _syncExpiry();
      }
    }
  }

  Future<void> _completeAndReturn() async {
    final reviewed = _completedIntent;
    if (_busy || reviewed == null) return;
    setState(() => _busy = true);
    try {
      // Acknowledge only the immutable result shown on this page. A replaced
      // intent or an uncertain delete remains recoverable through the coordinator.
      await widget.operations.dismissReviewed(reviewed);
      if (mounted) Navigator.of(context).pop();
    } catch (_) {
      if (mounted) setState(() => _error = 'acknowledge');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _persistentReview() async {
    final client = widget.operations.persistentReader,
        path = widget.verifiedPath;
    final scoped = _scopedReference;
    final scopedComparison =
        widget.comparisonReference.isNotEmpty && _choices?.isScoped == true;
    if (client is! PersistentRepairPreviewClientPort ||
        (!scopedComparison && scoped == null
            ? path == null || widget.observation == null
            : _selected == null ||
                _choices == null ||
                widget.comparisonReference.isEmpty) ||
        _busy ||
        _submitted ||
        !_foreground ||
        !widget.isCurrentOwner() ||
        !widget.operations.canCreate) {
      return;
    }
    _generation++;
    setState(() {
      _review = null;
      _leaseClock = null;
    });
    _cancelExpiry();
    await Navigator.of(context).push<void>(MaterialPageRoute(
        builder: (_) => PersistentRepairReviewPage(
            draftStore: widget.operations.persistentDrafts,
            client: client,
            operations: widget.operations,
            profile: widget.profile,
            configurationRevision: widget.configurationRevision,
            observation:
                scopedComparison || scoped != null ? null : widget.observation,
            comparisonIdentity: widget.comparisonIdentitySHA256,
            selectedPath: scopedComparison || scoped != null ? null : path,
            scopedReference: scoped,
            scopedContext: scopedComparison || scoped != null
                ? _choices!.facts.scoped
                : null,
            scopedCandidate:
                scopedComparison || scoped != null ? _selected : null,
            comparisonReference: widget.comparisonReference,
            nowMs: widget.nowMs,
            isCurrentOwner: widget.isCurrentOwner,
            authority: widget.authority,
            connectionControlsBuilder: widget.connectionControlsBuilder,
            onChanged: widget.onChanged)));
    if (mounted) setState(() {});
  }

  @override
  Widget build(BuildContext context) {
    final review = _review;
    final remaining = _remainingReviewMs;
    final Widget? action = _completedIntent != null
        ? FilledButton(
            key: const Key('temporary-complete-return'),
            onPressed: _busy ? null : _completeAndReturn,
            child: Text(text('完成，查看目标', 'Done, view target')))
        : review != null
            ? FilledButton(
                key: const Key('temporary-apply-confirm'),
                onPressed: _canApply ? _apply : null,
                child: Text(text('确认临时使用', 'Use temporarily')))
            : !_submitted
                ? FilledButton(
                    key: const Key('temporary-preview'),
                    onPressed: _busy ||
                            _selected == null ||
                            !widget.operations.canCreate ||
                            !widget.isCurrentOwner()
                        ? null
                        : _preview,
                    child: Text(text('预览这次修改', 'Review this change')))
                : null;
    return Scaffold(
        appBar: activityReviewBar(context, text('临时换线', 'Temporary routing')),
        bottomNavigationBar: ConnectionActionDock(
            contentWidth: 1100,
            action: action,
            controls: widget.connectionControlsBuilder(context,
                localOperationInProgress: _busy, compact: true)),
        body: ExperiencePageContent(
            child: ListView(
                key: const Key('temporary-route-review-scroll'),
                padding: activityReviewPadding(context),
                children: [
              ActivityReviewColumns(overview: [
                ExperienceSection(
                  radius: 22,
                  padding: const EdgeInsets.all(18),
                  child: Column(
                    spacing: 4,
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Row(children: [
                        const ExperienceIconTile(Icons.alt_route_rounded,
                            size: 36, tone: ExperienceTone.action),
                        const SizedBox(width: 10),
                        Expanded(
                            child: Text(targetEndpoint(widget.target),
                                style: Theme.of(context)
                                    .textTheme
                                    .titleLarge
                                    ?.copyWith(fontFamily: 'monospace'))),
                      ]),
                      const SizedBox(height: 8),
                      Align(
                        alignment: AlignmentDirectional.centerStart,
                        child: ExperienceStatusPill(
                            label: targetProtocol(context, widget.target),
                            monospace: true,
                            tone: ExperienceTone.action),
                      ),
                      ExpansionTile(
                          key: const Key('temporary-review-profile'),
                          tilePadding: EdgeInsets.zero,
                          title: Text(text('查看当前配置', 'Current configuration')),
                          children: [
                            Align(
                                alignment: Alignment.centerLeft,
                                child: Text(widget.profile.sourceName))
                          ]),
                    ],
                  ),
                ),
                const SizedBox(height: 12),
                AtlasNote(
                    text('生效范围', 'Scope'),
                    text('为这个目标临时指定一条获准线路。到期或选择“恢复自动”后，后续新连接恢复自动选路。',
                        'Temporarily select one permitted route for this target. New connections return to automatic routing when it expires or you restore automatic routing.')),
              ], details: [
                TargetOperationPendingCard(
                    coordinator: widget.operations,
                    connectionControlsBuilder:
                        widget.connectionControlsBuilder),
                if (!widget.isCurrentOwner())
                  ExperienceMessage(
                      icon: Icons.info_outline,
                      title: text('当前配置已变化', 'Configuration changed'),
                      body: text('保留本次操作记录。返回目标详情重新读取后，再发起新的选择。',
                          'This operation’s record is retained. Return to target details and reload before choosing again.')),
                if (_error != null)
                  ExperienceMessage(
                      key: const Key('temporary-route-error'),
                      icon: Icons.info_outline,
                      title: text('需要重新确认', 'Review required'),
                      body: switch (_error) {
                        'pending' => text('回复未能确认结果。请在操作恢复中查询这一次操作，不要重新提交。',
                            'The reply did not confirm the outcome. Query this operation in recovery instead of resubmitting.'),
                        'apply' => text('这次操作未能确认完成。原操作记录会保留；请先查询结果，再重新读取目标。',
                            'This action was not confirmed complete. Its recovery record is retained; query it before reloading the target.'),
                        'acknowledge' => text(
                            '换线结果已收到，但操作记录未能收妥。请查看操作恢复；无需重新换线。',
                            'The routing result was received, but its recovery record could not be acknowledged. Check operation recovery; there is no need to submit routing again.'),
                        'authorization' || 'conflicting_owner' => text(
                            '这个目标没有唯一且当前有效的明确授权。请先审阅并确认增强授权，再刷新临时线路。',
                            'This target has no unique current explicit authorization. Review and confirm enhancement permissions, then refresh temporary routes.'),
                        'observation' => text('当前没有可用的实际连接引用。请在原应用中访问目标后再刷新。',
                            'No current actual connection reference is available. Access this target in the original app, then refresh.'),
                        'comparison' => text(
                            '原对照验证引用不可用。本次地址范围不能确认，请重新执行获准的对照验证。',
                            'The original diagnostic comparison reference is unavailable. This address scope cannot be confirmed; run an authorized comparison again.'),
                        _ => text('配置、网络或目标记录可能已变化。请刷新线路，必要时返回并重新读取目标证据。',
                            'The configuration, network, or target record may have changed. Refresh routes, or return and reload target evidence.'),
                      }),
                if ((_error == 'authorization' ||
                        _error == 'conflicting_owner') &&
                    widget.onOpenEnhancementGrant != null)
                  TextButton.icon(
                      key: const Key('temporary-open-authorization'),
                      onPressed: _busy ? null : widget.onOpenEnhancementGrant,
                      icon: const Icon(Icons.fact_check_outlined),
                      label: Text(
                          text('审阅增强授权', 'Review enhancement permissions'))),
                if (_submitted)
                  ExperienceMessage(
                      key: const Key('temporary-route-submitted'),
                      icon: Icons.history,
                      title: _completedIntent == null
                          ? text('正在确认换线结果', 'Checking routing result')
                          : text('临时换线已保存', 'Temporary route saved'),
                      body: text('返回目标详情查看是否已生效及后续使用记录。提交回执不代表网站或下载任务已经恢复。',
                          'Return to target details for installation status and later use. A submission receipt does not establish website or download recovery.')),
                if (_selected case final candidate? when _submitted) ...[
                  const SizedBox(height: 8),
                  VerificationRouteLane(
                    role: text('临时线路', 'Temporary route'),
                    path: temporaryScopedCandidateLabel(context, candidate),
                    status: text('后续新连接的实际使用情况待核对',
                        'Awaiting use evidence from new connections'),
                    viaNode: candidate.direction != 'direct',
                  ),
                ],
                if (!_submitted && review == null) ...[
                  if (widget.comparisonIdentitySHA256.isNotEmpty &&
                      (widget.verifiedPath != null ||
                          (_scopedReference != null ||
                                  _choices?.isScoped == true) &&
                              _selected != null &&
                              widget.comparisonReference.isNotEmpty) &&
                      widget.operations.persistentReader
                          is PersistentRepairPreviewClientPort &&
                      widget.operations.persistentClient != null)
                    Align(
                        alignment: Alignment.centerLeft,
                        child: TextButton.icon(
                            key: const Key('open-persistent-review'),
                            icon: const Icon(Icons.bookmark_add_outlined),
                            onPressed: !_busy &&
                                    _foreground &&
                                    widget.isCurrentOwner() &&
                                    widget.operations.canCreate
                                ? _persistentReview
                                : null,
                            label: Text(
                                text('审阅长期修复', 'Review persistent repair')))),
                  ExperienceSection(
                      radius: 22,
                      padding: const EdgeInsets.fromLTRB(16, 6, 16, 16),
                      child: Column(
                          crossAxisAlignment: CrossAxisAlignment.stretch,
                          children: [
                            Row(children: [
                              Expanded(
                                  child: Text(text('选择线路', 'Choose a route'),
                                      style: Theme.of(context)
                                          .textTheme
                                          .titleMedium)),
                              TextButton(
                                  onPressed: _busy ? null : _loadChoices,
                                  child: Text(text('刷新', 'Refresh')))
                            ]),
                            Text(text(
                                widget.comparisonReference.isEmpty
                                    ? '“可选”表示明确授权允许使用，还没有证明访问成功。以下线路由当前连接实际准备，确认时会再次核对。'
                                    : '本次仅预览对照验证中的备选线路。原失败记录、域名和地址将在预览及确认时重新核对。',
                                widget.comparisonReference.isEmpty
                                    ? 'Selectable means explicitly permitted; access remains unverified. These branches were actually prepared for the current connection and are checked again at confirmation.'
                                    : 'This review uses the alternate from the comparison. The original failure, domain and address are cross-checked at preview and confirmation.')),
                            if (!_busy &&
                                _error == null &&
                                _choices != null &&
                                _choices!.scopedCandidates.isEmpty)
                              Padding(
                                  padding: const EdgeInsets.only(top: 14),
                                  child: ActivityEmptyState(
                                    icon: Icons.alt_route_rounded,
                                    title:
                                        text('暂无可选线路', 'No selectable routes'),
                                    body: text('当前没有符合条件的获准线路。可稍后刷新。',
                                        'No permitted route qualifies right now. Refresh to check again.'),
                                  )),
                            if (_busy)
                              const Padding(
                                  padding: EdgeInsets.symmetric(vertical: 20),
                                  child: LinearProgressIndicator()),
                            for (final candidate in (_choices
                                        ?.scopedCandidates ??
                                    const <pb
                                        .RuntimeTemporaryTargetScopedCandidate>[])
                                .where((c) =>
                                    widget.comparisonSelectedCandidateReference
                                        .isEmpty ||
                                    c.candidateReference ==
                                        widget
                                            .comparisonSelectedCandidateReference)) ...[
                              const SizedBox(height: 8),
                              VerificationRouteLane(
                                key: ValueKey(
                                    'temporary-candidate-${candidate.candidateReference}'),
                                role: text('获准备选', 'Permitted alternative'),
                                path: temporaryScopedCandidateLabel(
                                    context, candidate),
                                status: widget.comparisonReference.isNotEmpty
                                    ? text('预览时核对原对照验证',
                                        'Original comparison will be checked at preview')
                                    : text('点路线后可以预览使用范围',
                                        'Select the route to review its scope'),
                                selected: _selected == candidate,
                                tone: _selected == candidate
                                    ? ExperienceTone.action
                                    : ExperienceTone.neutral,
                                viaNode: candidate.direction != 'direct',
                                onTap: !_busy &&
                                        widget.operations.canCreate &&
                                        widget.isCurrentOwner()
                                    ? () =>
                                        setState(() => _selected = candidate)
                                    : null,
                              ),
                            ],
                            const Divider(height: 28),
                            Text(text('持续时间', 'Duration'),
                                style: Theme.of(context).textTheme.titleMedium),
                            const SizedBox(height: 8),
                            Wrap(spacing: 8, runSpacing: 8, children: [
                              for (final duration in [300, 900, 1800])
                                ChoiceChip(
                                    label: Text(text('${duration ~/ 60} 分钟',
                                        '${duration ~/ 60} min')),
                                    selected: _duration == duration,
                                    onSelected: _busy
                                        ? null
                                        : (_) => setState(() {
                                              _duration = duration;
                                            }))
                            ]),
                          ])),
                ],
                if (review != null) ...[
                  ExperienceSection(
                      child: Padding(
                          padding: const EdgeInsets.all(16),
                          child: Column(
                              crossAxisAlignment: CrossAxisAlignment.stretch,
                              children: [
                                ExperienceSectionHeading(
                                    text('确认临时使用', 'Confirm temporary route'),
                                    compact: true),
                                const SizedBox(height: 16),
                                Text(temporaryScopeLabel(
                                    context,
                                    temporaryScopedMatchScope(
                                        review.facts.scoped))),
                                const SizedBox(height: 12),
                                RouteComparisonStrip(
                                  original: VerificationRouteLane(
                                    key: const Key(
                                        'temporary-preview-original-route'),
                                    role: text('原配置线路', 'Original route'),
                                    comparison: true,
                                    tone: ExperienceTone.action,
                                    path: review.facts.scoped.originalAdapter,
                                    status: text('来自绑定的访问记录',
                                        'From the bound access record'),
                                    recorded:
                                        review.facts.scoped.hasObservation(),
                                    viaNode:
                                        review.facts.scoped.originalDirection !=
                                            'direct',
                                  ),
                                  selected: VerificationRouteLane(
                                    key: const Key(
                                        'temporary-preview-selected-route'),
                                    comparison: true,
                                    role: text('临时线路 · 待确认',
                                        'Temporary route · Awaiting confirmation'),
                                    path: temporaryScopedCandidateLabel(context,
                                        review.facts.scoped.selectedCandidate),
                                    status: text(
                                        '持续 ${review.facts.durationSeconds ~/ 60} 分钟 · 仅后续新连接',
                                        '${review.facts.durationSeconds ~/ 60} minutes · new connections only'),
                                    tone: remaining > 0
                                        ? ExperienceTone.positive
                                        : ExperienceTone.caution,
                                    viaNode: review.facts.scoped
                                            .selectedCandidate.direction !=
                                        'direct',
                                  ),
                                ),
                                if (review.facts.replacesRecordId.isNotEmpty)
                                  Text(text('这将替换这个目标现有的临时选择。',
                                      'This replaces the target’s existing temporary selection.')),
                                const SizedBox(height: 12),
                                Text(text('不会重放已发送的请求。已有下载可能需要在原应用中重试。',
                                    'Already-sent requests are not replayed. Existing downloads may need a retry in the original app.')),
                                const SizedBox(height: 12),
                                Text(
                                    remaining > 0
                                        ? text(
                                            '请在 ${(remaining / 1000).ceil()} 秒内确认',
                                            'Confirm within ${(remaining / 1000).ceil()} seconds')
                                        : text('预览已过期，请重新预览',
                                            'Preview expired; review again'),
                                    key: const Key('temporary-preview-expiry')),
                              ]))),
                  TextButton(
                      onPressed: _busy
                          ? null
                          : () => setState(() {
                                _cancelExpiry();
                                _review = null;
                                _leaseClock = null;
                              }),
                      child: Text(text('重新选择', 'Choose again'))),
                ],
                const SizedBox(height: 12),
                if (_completedIntent == null)
                  TextButton(
                      onPressed: () => Navigator.of(context).pop(),
                      child: Text(text('返回目标详情', 'Back to target details'))),
              ]),
            ])));
  }
}
