import 'dart:async';
import 'dart:io';
import 'dart:math';
import 'package:fixnum/fixnum.dart';
import 'package:flutter/foundation.dart' show listEquals;
import 'package:flutter/material.dart';
import '../app_strings.dart';
import '../app/netpilot_theme.dart';
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import '../bridge/models.dart';
import '../bridge/target_evidence_models.dart';
import '../bridge/target_verification_models.dart';
import '../bridge/temporary_target_route_models.dart';
import '../bridge/scoped_temporary_target_authorization.dart';
import '../bridge/target_operation_intent_models.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';
import '../design/relief_background.dart';
import '../design/spatial_interaction.dart';
import 'target_address_input.dart';
import 'target_evidence_presentation.dart';
import 'verification_path_result.dart';
import 'verification_rule_explanation.dart';
import 'target_operation_coordinator.dart';
import 'target_operation_pending_card.dart';

/// Opens the ordinary verification form with an optional exact target.
Future<void> showNewTargetVerification(
  BuildContext context, {
  required TargetVerificationClientPort client,
  required ProfileView profile,
  required TargetOperationCoordinator operations,
  required ConnectionControlsBuilder connectionControlsBuilder,
  required bool Function() isCurrentOwner,
  TunnelStatusView? Function()? readTunnelStatus,
  Listenable? authority,
  TargetIdentityView? target,
  bool? observedQuic,
  String address = '',
}) {
  FocusScope.of(context).unfocus();
  return Navigator.of(context).push<void>(MaterialPageRoute(
      builder: (_) => TargetVerificationPage(
            client: client,
            profile: profile,
            initialAddress: address,
            initialTarget: target,
            observedQuic: observedQuic,
            targetOperations: operations,
            connectionControlsBuilder: connectionControlsBuilder,
            authority: authority,
            isCurrentOwner: isCurrentOwner,
            readTunnelStatus: readTunnelStatus,
          )));
}

/// One explicit target check. Navigation never replays a saved request, and
/// the shared live connection control remains reachable during every state.
class TargetVerificationPage extends StatefulWidget {
  const TargetVerificationPage(
      {super.key,
      required this.client,
      required ProfileView this.profile,
      required this.targetOperations,
      required this.connectionControlsBuilder,
      required this.isCurrentOwner,
      this.readTunnelStatus,
      this.authority,
      this.initialTarget,
      this.observedQuic,
      this.initialAddress = '',
      this.initialFixedDestinationIP = '',
      this.initialOriginalPath = '',
      this.allowComparisonReview = false,
      this.temporaryClient,
      this.loadTemporaryAuthoritySource,
      this.onOpenEnhancementGrant,
      this.reviewedConfigurationRevision = '',
      this.nowMs,
      this.initialCommand,
      this.historicalOnly = false})
      : _historicalProfileID = '',
        _historicalProfileName = '';
  const TargetVerificationPage.historical({
    super.key,
    required this.client,
    required String profileID,
    required String profileDisplayName,
    required this.targetOperations,
    required this.connectionControlsBuilder,
    required this.initialCommand,
  })  : profile = null,
        _historicalProfileID = profileID,
        _historicalProfileName = profileDisplayName,
        historicalOnly = true,
        isCurrentOwner = _noCurrentOwner,
        readTunnelStatus = null,
        authority = null,
        initialFixedDestinationIP = '',
        initialOriginalPath = '',
        initialAddress = '',
        allowComparisonReview = false,
        temporaryClient = null,
        loadTemporaryAuthoritySource = null,
        onOpenEnhancementGrant = null,
        reviewedConfigurationRevision = '',
        nowMs = null,
        observedQuic = null,
        initialTarget = null;
  static bool _noCurrentOwner() => false;
  final String _historicalProfileID, _historicalProfileName;
  String get profileID => profile?.id ?? _historicalProfileID;
  String get profileDisplayName =>
      profile?.sourceName ?? _historicalProfileName;
  final TargetVerificationClientPort client;
  final ProfileView? profile;
  final TargetOperationCoordinator targetOperations;
  final ConnectionControlsBuilder connectionControlsBuilder;
  final bool Function() isCurrentOwner;
  final TunnelStatusView? Function()? readTunnelStatus;
  final Listenable? authority;
  final TargetIdentityView? initialTarget;
  final bool? observedQuic;

  /// Unsubmitted text carried from the access search; validated only on Start.
  final String initialAddress;
  final String initialFixedDestinationIP, initialOriginalPath;
  final bool allowComparisonReview;
  final TemporaryTargetRouteClientPort? temporaryClient;
  final TemporaryTargetAuthoritySource? loadTemporaryAuthoritySource;
  final VoidCallback? onOpenEnhancementGrant;
  final String reviewedConfigurationRevision;
  final int Function()? nowMs;
  final TargetVerificationCommandView? initialCommand;
  final bool historicalOnly;
  @override
  State<TargetVerificationPage> createState() => _TargetVerificationPageState();
}

class _TargetVerificationPageState extends State<TargetVerificationPage>
    with WidgetsBindingObserver {
  final _host = TextEditingController(),
      _port = TextEditingController(text: '443');
  final _httpPath = TextEditingController();
  final _httpHash = TextEditingController(),
      _httpStatus = TextEditingController(text: '200');
  final _httpLimit = TextEditingController(text: '65536');
  final _fixedAddress = TextEditingController();
  final _form = GlobalKey<FormState>();
  final _addressFocus = FocusNode(debugLabel: 'Check destination');
  final _contextFeedback = GlobalKey();
  final _inputFeedback = GlobalKey();
  final _settingsController = ExpansibleController();
  final _routeEvidenceController = ExpansibleController();
  final _routeEvidenceKey = GlobalKey();
  String? _focusedRoute;
  Duration get _settingsAnimation => ExperienceMotion.transition(context);
  TargetVerificationCommandView? _command;
  TargetVerificationReceiptView? _receipt;
  TemporaryTargetPreviewView? _scopedChoices;
  String? _scopedSelected;
  bool _loadingScoped = false;
  int _scopedGeneration = 0;
  Timer? _scopedTicker;
  late final _scopedClock = ValueNotifier<int>(_now);
  int _checkSequence = 0;
  int get _now => widget.nowMs?.call() ?? DateTime.now().millisecondsSinceEpoch;
  bool _comparisonSelected = false;
  bool _quic = false, _editedEndpoint = false;
  String? _ordinaryHost, _ordinaryPort;
  ({
    bool enabled,
    String path,
    String hash,
    String status,
    String limit
  })? _ordinaryHttp;
  late (String?, int?) _lastEndpoint;
  bool _clearedOverrides = false;
  bool _showPresets = false;
  bool get _comparisonAvailable =>
      widget.allowComparisonReview &&
      widget.initialTarget?.kind == 'domain' &&
      widget.initialTarget?.protocol == 'tcp' &&
      widget.client is ScopedTargetVerificationClientPort &&
      widget.temporaryClient != null &&
      widget.loadTemporaryAuthoritySource != null;
  // Saved commands keep their original mode even when the current source or
  // comparison capability is unavailable. Only unsubmitted input can switch.
  bool get _scopedEntry => _command?.isScoped ?? _comparisonSelected;
  bool get _currentScopedChoices =>
      _scopedChoices != null &&
      scopedTemporaryTargetContextIsCurrentAt(
          _scopedChoices!.scopedContext, Int64(_now));
  String? _error, _contextReason;
  bool _starting = false,
      _querying = false,
      _cancelling = false,
      _http = false,
      _openingRepair = false,
      _finishing = false,
      _foreground = true;
  bool _notSent = false;
  int _polls = 0;
  Timer? _poll;
  String text(String zh, String en) => targetText(context, zh, en);
  bool get _busy =>
      _starting ||
      _querying ||
      _cancelling ||
      _openingRepair ||
      _finishing ||
      _loadingScoped;
  bool get _unsupportedRecent =>
      _command == null &&
      widget.initialTarget != null &&
      !canVerifyObservedTarget(widget.initialTarget!,
          observedQuic: widget.observedQuic);
  bool get _recordedUDP => widget.initialTarget?.protocol == 'udp';
  bool _matchesRecordedUDPEndpoint(String? host, int? port) =>
      _recordedUDP &&
      host == widget.initialTarget!.value &&
      port == widget.initialTarget!.port;
  bool get _checkingQUIC => _command == null
      ? _quic && !_scopedEntry
      : _command!.verificationMode != null;
  bool get _editable => !_busy && _command == null;
  bool get _needsConnection {
    final lifecycle = widget.readTunnelStatus?.call()?.lifecycle;
    return lifecycle != null &&
        (!lifecycle.state.isRunning ||
            lifecycle.profileId != null &&
                lifecycle.profileId != widget.profileID);
  }

  bool get _newAllowed =>
      _editable &&
      !_needsConnection &&
      !widget.historicalOnly &&
      widget.profile != null &&
      !_unsupportedRecent &&
      widget.isCurrentOwner() &&
      widget.targetOperations.canCreate &&
      (!_scopedEntry || _scopedSelected != null);
  bool get _hasSavedCommand {
    final pending = widget.targetOperations.pending;
    return _command != null &&
        pending?.isVerification == true &&
        pending!.verificationCommand.facts == _command!.facts;
  }

  bool get _canReviewAgain =>
      !widget.historicalOnly &&
      !_busy &&
      widget.isCurrentOwner() &&
      widget.targetOperations.canCreate;
  bool get _canFinish =>
      !_busy &&
      _receipt?.terminal == true &&
      _hasSavedCommand &&
      widget.targetOperations.canDismiss;

  bool get _canReviewRepair =>
      !_busy &&
      widget.allowComparisonReview &&
      widget.isCurrentOwner() &&
      !widget.historicalOnly &&
      _receipt?.terminal == true &&
      _receipt!.facts.comparisonIdentitySha256.isNotEmpty &&
      _command!.target == widget.initialTarget &&
      (_command!.isScoped ||
          !_scopedEntry &&
              _command!.facts.fixedDestinationIp ==
                  widget.initialFixedDestinationIP) &&
      (widget.targetOperations.canCreate ||
          _hasSavedCommand && widget.targetOperations.canDismiss);

  Future<void> _finish(TargetOperationIntentSnapshotView reviewed) async {
    if (!_canFinish ||
        reviewed.intent?.verificationCommand.facts != _command!.facts) {
      return;
    }
    _poll?.cancel();
    setState(() {
      _finishing = true;
      _error = null;
    });
    try {
      await widget.targetOperations.dismissReviewed(reviewed);
      if (mounted) await Navigator.of(context).maybePop();
    } catch (_) {
      if (mounted) {
        setState(() => _error = text('未能结束这条检查记录，请核对记录后重试。',
            'This check record could not be closed. Review the record and retry.'));
      }
    } finally {
      if (mounted) setState(() => _finishing = false);
    }
  }

  Widget _finishAction() {
    // Capture the displayed record. A replacement must not be acknowledged by
    // a click on the old result, even if it arrives before the next frame.
    final reviewed = widget.targetOperations.snapshot!;
    return FilledButton.icon(
      key: const Key('verification-finish'),
      onPressed: _canFinish ? () => _finish(reviewed) : null,
      icon: const Icon(Icons.check, size: 18),
      label:
          Text(text('完成并返回', 'Done and return'), textAlign: TextAlign.center),
    );
  }

  void _reviewAgain() {
    if (!_canReviewAgain) return;
    _poll?.cancel();
    setState(() {
      _checkSequence++;
      if (_comparisonSelected) _restoreOrdinaryDraft();
      _command = null;
      _receipt = null;
      _notSent = false;
      _error = null;
      _contextReason = null;
      _polls = 0;
      _comparisonSelected = false;
      _focusedRoute = null;
      _scopedGeneration++;
      _scopedChoices = null;
      _scopedSelected = null;
    });
    _scopedTicker?.cancel();
  }

  void _selectComparison(bool selected) {
    if (_command != null ||
        _starting ||
        _querying ||
        _cancelling ||
        _openingRepair ||
        _finishing ||
        !widget.isCurrentOwner() ||
        selected && !_comparisonAvailable ||
        selected == _comparisonSelected) {
      return;
    }
    FocusScope.of(context).unfocus();
    setState(() {
      _scopedGeneration++;
      _loadingScoped = false;
      _scopedChoices = null;
      _scopedSelected = null;
      _contextReason = null;
      _error = null;
      if (selected) {
        _ordinaryHost = _host.text;
        _ordinaryPort = _port.text;
        // Comparing a recorded route is a separate request. Never copy a
        // custom GET to the record's host or to an alternative path.
        _ordinaryHttp = (
          enabled: _http,
          path: _httpPath.text,
          hash: _httpHash.text,
          status: _httpStatus.text,
          limit: _httpLimit.text
        );
        _clearHttp();
        _host.text = widget.initialTarget!.value;
        _port.text = '${widget.initialTarget!.port}';
      } else {
        _restoreOrdinaryDraft();
      }
      _comparisonSelected = selected;
    });
    _syncScopedClock();
    if (selected) _loadScopedChoices();
  }

  void _restoreOrdinaryDraft() {
    _host.text = _ordinaryHost ?? _host.text;
    _port.text = _ordinaryPort ?? _port.text;
    if (_ordinaryHttp case final draft?) {
      _http = draft.enabled;
      _httpPath.text = draft.path;
      _httpHash.text = draft.hash;
      _httpStatus.text = draft.status;
      _httpLimit.text = draft.limit;
      _ordinaryHttp = null;
    }
    _lastEndpoint = _endpoint;
  }

  void _syncScopedClock() {
    _scopedTicker?.cancel();
    if (!_foreground || !_comparisonSelected || _command != null) return;
    _scopedClock.value = _now;
    _scopedTicker = Timer.periodic(const Duration(seconds: 1), (_) {
      _scopedClock.value = _now;
    });
  }

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    widget.authority?.addListener(_changed);
    widget.targetOperations.addListener(_changed);
    // Resuming an operation is an explicit navigation action. A pending
    // check must not replace the target supplied by a new-check entry.
    _command = widget.initialCommand;
    final target = _command?.target ?? widget.initialTarget;
    _quic = target?.protocol == 'udp' && !_unsupportedRecent;
    if (target != null) {
      _host.text = target.value;
      _port.text = '${target.port}';
    } else {
      _host.text = widget.initialAddress;
      _splitAddress();
    }
    _lastEndpoint = _endpoint;
    _showPresets = _host.text.isEmpty;
    if (_command == null) {
      _fixedAddress.text = widget.initialFixedDestinationIP;
    }
    if (_command != null) {
      _fixedAddress.text = _command!.facts.fixedDestinationIp;
      if (_hasSavedCommand) {
        _receipt = widget.targetOperations.verificationReceipt;
        _notSent = widget.targetOperations.locallyUnsent;
      }
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) _query();
      });
    }
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    _foreground = state == AppLifecycleState.resumed;
    _syncScopedClock();
    if (!_foreground) {
      _poll?.cancel();
    } else {
      _schedule();
    }
  }

  void _changed() {
    if (!mounted) return;
    final pending = widget.targetOperations.pending;
    if (_command != null &&
        pending?.isVerification == true &&
        pending!.verificationCommand.facts == _command!.facts) {
      final receipt = widget.targetOperations.verificationReceipt;
      if (receipt != null &&
          !(_receipt?.terminal == true && !receipt.terminal)) {
        _receipt = receipt;
      }
      _notSent = widget.targetOperations.locallyUnsent;
    }
    setState(() {});
  }

  Future<void> _loadScopedChoices() async {
    final profile = widget.profile;
    final target = widget.initialTarget;
    final client = widget.temporaryClient;
    final loadSource = widget.loadTemporaryAuthoritySource;
    final grants = widget.targetOperations.enhancementGrantClient;
    if (!_scopedEntry ||
        _loadingScoped ||
        _command != null ||
        profile == null ||
        target == null ||
        client == null ||
        loadSource == null ||
        !widget.isCurrentOwner()) {
      return;
    }
    final generation = ++_scopedGeneration;
    setState(() {
      _loadingScoped = true;
      _scopedChoices = null;
      _scopedSelected = null;
      _contextReason = null;
      _error = null;
    });
    try {
      if (grants == null ||
          widget.client is! ScopedTargetVerificationClientPort) {
        throw const TemporaryTargetAuthorizationUnavailable('authorization');
      }
      final current = await client.readTarget(profile.id, target);
      if (!current.isFreshAt(_now) ||
          current.facts.configurationRevision !=
              widget.reviewedConfigurationRevision) {
        throw const TemporaryTargetAuthorizationUnavailable('source');
      }
      final reference = await readTemporaryTargetScopedReference(
          client: grants,
          loadSource: loadSource,
          profile: profile,
          target: target,
          configurationRevision: widget.reviewedConfigurationRevision,
          nowMs: () => _now);
      if (!mounted ||
          generation != _scopedGeneration ||
          !widget.isCurrentOwner() ||
          !_foreground) {
        return;
      }
      final choices = await client.preview(
          pb.PreviewRuntimeTemporaryTargetRouteRequest(
              profileId: profile.id,
              expectedConfigurationRevision:
                  widget.reviewedConfigurationRevision,
              expectedSlotRevision: current.facts.slotRevision,
              scoped: reference,
              durationSeconds: 900));
      if (!mounted ||
          generation != _scopedGeneration ||
          !widget.isCurrentOwner() ||
          !_foreground) {
        return;
      }
      if (!choices.isScoped ||
          choices.scopedContext.target !=
              temporaryTargetIdentityProto(target) ||
          choices.selectedScopedCandidate != null) {
        throw const FormatException('candidate-only scoped comparison differs');
      }
      _scopedClock.value = _now;
      setState(() => _scopedChoices = choices);
    } catch (error) {
      if (mounted && generation == _scopedGeneration) {
        setState(() => _contextReason =
            error is TemporaryTargetAuthorizationUnavailable
                ? error.reason
                : 'source_revoked');
      }
    } finally {
      if (mounted && generation == _scopedGeneration) {
        setState(() => _loadingScoped = false);
      }
    }
  }

  @override
  void dispose() {
    _poll?.cancel();
    _scopedTicker?.cancel();
    _scopedClock.dispose();
    _scopedGeneration++;
    _addressFocus.dispose();
    _settingsController.dispose();
    _routeEvidenceController.dispose();
    WidgetsBinding.instance.removeObserver(this);
    widget.authority?.removeListener(_changed);
    widget.targetOperations.removeListener(_changed);
    for (final c in [
      _host,
      _fixedAddress,
      _port,
      _httpPath,
      _httpHash,
      _httpStatus,
      _httpLimit
    ]) {
      c.dispose();
    }
    super.dispose();
  }

  void _splitAddress() {
    final address = TargetAddressInput.parse(_host.text);
    if (address?.port case final port?) {
      _host.text = address!.host;
      _port.text = '$port';
    }
  }

  Future<void> _start() async {
    if (!_newAllowed || _form.currentState == null) return;
    // Optional fields remain mounted and validated even when folded away.
    // Reopen their section so an invalid custom value is never silently used.
    final invalid = _form.currentState!.validateGranularly();
    if (invalid.isNotEmpty) {
      final expand = !_settingsController.isExpanded &&
          invalid.any(
              (field) => field.widget.key != const Key('verification-host'));
      if (expand) _settingsController.expand();
      setState(
          () => _error = text('请检查标记的设置。', 'Review the highlighted fields.'));
      if (expand) {
        // Measure the invalid field after the expansion has its final height.
        final duration = _settingsAnimation;
        await WidgetsBinding.instance.endOfFrame;
        if (duration != Duration.zero) await Future<void>.delayed(duration);
      }
      await WidgetsBinding.instance.endOfFrame;
      if (!mounted || _command != null || !invalid.first.mounted) return;
      await Scrollable.ensureVisible(invalid.first.context,
          alignment: 0.15, duration: ExperienceMotion.transition(context));
      return;
    }
    final address = TargetAddressInput.parse(_host.text);
    final port = address?.port ?? int.tryParse(_port.text);
    if (address == null || port == null || port < 1 || port > 65535) return;
    final target =
        _checkingQUIC && _matchesRecordedUDPEndpoint(address.host, port)
            ? widget.initialTarget!
            : address.target(port, protocol: _checkingQUIC ? 'udp' : 'tcp');
    FocusScope.of(context).unfocus();
    setState(() {
      _starting = true;
      _error = null;
      _contextReason = null;
      _notSent = false;
    });
    TargetVerificationCommandView? command;
    try {
      if (_scopedEntry && !await _recheckScopedIntention()) return;
      final current = await widget.client.context(widget.profileID);
      if (!mounted || !widget.isCurrentOwner()) return;
      if (!current.ready) {
        setState(() => _contextReason = current.reasonCode);
        return;
      }
      // A live native capture can support a scoped comparison even without
      // the route snapshot needed to issue an ordinary rule-path ticket.
      if (!_scopedEntry &&
          (current.facts.context.routeSnapshotSha256.isEmpty ||
              current.facts.context.routeSnapshotGeneration <= Int64.ZERO)) {
        setState(() => _contextReason = 'route_snapshot_unavailable');
        return;
      }
      final rng = Random.secure();
      final id =
          'tv1:${List.generate(16, (_) => rng.nextInt(256).toRadixString(16).padLeft(2, '0')).join()}';
      final httpContract = !_http
          ? null
          : TargetVerificationHTTPContractView(
              path: _httpPath.text,
              statusCode: int.parse(_httpStatus.text),
              bodySha256: _httpHash.text.trim().toLowerCase(),
              bodyLimit: int.parse(_httpLimit.text));
      if (_scopedEntry) {
        command = (widget.client as ScopedTargetVerificationClientPort)
            .prepareScoped(
                context: current,
                choices: _scopedChoices!,
                selectedCandidateReference: _scopedSelected!,
                verificationId: id,
                httpContract: httpContract);
      } else {
        const budgetMs = 15000;
        try {
          command = widget.client.prepare(
              context: current,
              verificationId: id,
              target: target,
              timeoutMs: budgetMs,
              candidateTags: const [],
              useRulePaths: true,
              fixedDestinationIp: _fixedAddress.text.trim(),
              verificationMode: !_checkingQUIC
                  ? null
                  : _http
                      ? TargetVerificationMode.http3
                      : TargetVerificationMode.quicHandshake,
              httpContract: httpContract);
        } on FormatException {
          // Keep the client's admission checks and original time budget.
          if (current.validUntilUnixMs - _now >= budgetMs) rethrow;
          setState(() => _contextReason = 'route_snapshot_ending');
          return;
        }
      }
      setState(() {
        _command = command;
        _polls = 0;
      });
      _syncScopedClock();
      final receipt = await widget.client.begin(command,
          persistBeforeBegin: (frozen) async {
        if (!mounted || !widget.isCurrentOwner()) {
          throw StateError('Reviewed owner changed before persistence');
        }
        await widget.targetOperations.persistVerificationBeforeBegin(frozen,
            profileDisplayName: widget.profileDisplayName);
        if (!mounted || !widget.isCurrentOwner()) {
          throw StateError('Reviewed owner changed before first Execute');
        }
      });
      _record(command, receipt);
    } on TargetVerificationNotSentException {
      if (command != null) {
        widget.targetOperations.recordVerificationNotSent(command);
      }
      if (mounted) {
        setState(() {
          _notSent = true;
          _error = widget.targetOperations.storageError != null
              ? text('验证没有发出，但恢复记录的写入状态尚未确认。请先重新读取恢复记录。',
                  'The check was not sent, but recovery storage is unconfirmed. Reload the recovery record first.')
              : _hasSavedCommand
                  ? text('验证没有发出。可以结束这条操作跟踪后重新审阅。',
                      'The check was not sent. End this operation’s tracking before reviewing again.')
                  : text('验证没有发出，可以重新编辑目标。',
                      'The check was not sent. You can edit the target again.');
        });
      }
    } catch (_) {
      if (mounted) {
        setState(() => _error = command == null
            ? text('未能准备这次验证。请核对输入与当前连接。',
                'This check could not be prepared. Check the input and current connection.')
            : _hasSavedCommand
                ? text('暂时无法确认结果。原请求已保存，查询不会重新执行验证。',
                    'The result is unconfirmed. The saved request can be queried without running it again.')
                : text('未取得可确认的回执，恢复记录也尚未确认。请先重新读取操作记录。',
                    'No confirmed receipt or recovery record is available. Reload the operation record first.'));
      }
    } finally {
      if (mounted) {
        setState(() => _starting = false);
        if (_command == null && (_contextReason != null || _error != null)) {
          // Start stays docked while the form scrolls. Its failure may be
          // below the fold, even when the button itself is still in view.
          WidgetsBinding.instance.addPostFrameCallback((_) {
            if (!mounted ||
                !_foreground ||
                _starting ||
                _command != null ||
                ModalRoute.of(context)?.isCurrent == false) {
              return;
            }
            final message = _contextFeedback.currentContext ??
                _inputFeedback.currentContext;
            if (message != null) {
              unawaited(Scrollable.ensureVisible(message,
                  alignment: .15,
                  duration: ExperienceMotion.transition(context)));
            }
          });
        }
        _schedule();
      }
    }
  }

  Future<bool> _recheckScopedIntention() async {
    final before = _scopedChoices?.scopedContext;
    final intended = before?.candidates
        .where((c) => c.candidateReference == _scopedSelected)
        .firstOrNull;
    if (before == null || intended == null) return false;
    // Editing a GET contract is a draft, not an execution lease. The single
    // explicit Start re-reads actual current facts without sending a probe.
    // A new address, rule, path object or selection must be reviewed again.
    await _loadScopedChoices();
    if (!mounted ||
        !_foreground ||
        !widget.isCurrentOwner() ||
        !_currentScopedChoices) {
      return false;
    }
    final after = _scopedChoices!.scopedContext;
    final matches = after.candidates
        .where((candidate) =>
            candidate.direction == intended.direction &&
            candidate.rootName == intended.rootName &&
            candidate.rootRuntimeIdentity == intended.rootRuntimeIdentity &&
            candidate.leafName == intended.leafName &&
            listEquals(candidate.adapterChain, intended.adapterChain) &&
            listEquals(candidate.generations, intended.generations))
        .toList();
    if (before.target != after.target ||
        before.publication != after.publication ||
        before.networkContextId != after.networkContextId ||
        before.dnsContextId != after.dnsContextId ||
        before.grant.recordId != after.grant.recordId ||
        before.grant.recordRevision != after.grant.recordRevision ||
        before.grant.recordSha256 != after.grant.recordSha256 ||
        before.grant.slotRevision != after.grant.slotRevision ||
        before.grant.scopeSha256 != after.grant.scopeSha256 ||
        before.ruleFingerprint != after.ruleFingerprint ||
        before.originalAdapter != after.originalAdapter ||
        before.observation.destinationIp != after.observation.destinationIp ||
        matches.length != 1 ||
        matches.single.candidateReference == after.originalCandidateReference) {
      setState(() {
        _scopedSelected = null;
        _contextReason = 'source_changed';
        _error = text('当前地址、规则或路径发生变化，请重新选择并审阅；检查设置已保留。',
            'The address, rule, or path changed. Select and review it again; your check settings are preserved.');
      });
      return false;
    }
    setState(() => _scopedSelected = matches.single.candidateReference);
    return true;
  }

  void _record(TargetVerificationCommandView command,
      TargetVerificationReceiptView receipt) {
    widget.targetOperations.recordVerificationReceipt(command, receipt);
    if (!mounted || _command?.facts != command.facts) return;
    setState(() {
      if (!(_receipt?.terminal == true && !receipt.terminal)) {
        _receipt = receipt;
      }
      _error = null;
    });
  }

  Future<void> _query({bool automatic = false}) async {
    final command = _command;
    if (command == null || _querying || _cancelling || _notSent) return;
    if (automatic &&
        (!mounted ||
            !_foreground ||
            ModalRoute.of(context)?.isCurrent != true)) {
      return;
    }
    setState(() => _querying = true);
    try {
      _record(command, await widget.client.query(command));
    } catch (_) {
      if (mounted) {
        setState(() => _error = text('结果查询暂不可用，原操作仍被保留。',
            'The result cannot be read yet. The original operation is retained.'));
      }
    } finally {
      if (mounted) {
        setState(() => _querying = false);
        _schedule();
      }
    }
  }

  Future<void> _cancel() async {
    final command = _command;
    if (command == null ||
        _cancelling ||
        _receipt?.terminal == true ||
        _notSent) {
      return;
    }
    _poll?.cancel();
    setState(() {
      _cancelling = true;
      _error = null;
    });
    try {
      _record(command, await widget.client.cancel(command));
    } catch (_) {
      if (mounted) {
        setState(() => _error = text('取消请求尚未确认。请查询原请求的状态。',
            'Cancellation is unconfirmed. Query the original request status.'));
      }
    } finally {
      if (mounted) {
        setState(() => _cancelling = false);
        _schedule();
      }
    }
  }

  void _schedule() {
    _poll?.cancel();
    if (!mounted ||
        !_foreground ||
        _command == null ||
        _notSent ||
        _receipt?.terminal == true ||
        _busy ||
        _polls >= 24) {
      return;
    }
    _poll = Timer(const Duration(milliseconds: 800), () {
      _polls++;
      _query(automatic: true);
    });
  }

  @override
  Widget build(BuildContext context) {
    const contentWidth = 1040.0;
    final keyboard = MediaQuery.viewInsetsOf(context).bottom;
    final input = _command == null;
    final inlineStart = input &&
        keyboard > 0 &&
        MediaQuery.sizeOf(context).height - keyboard < 320;
    final Widget? action = switch (input) {
      true when !inlineStart => _startAction(),
      false when _canFinish => _finishAction(),
      false when _receipt?.terminal != true && !_notSent => OutlinedButton.icon(
          key: const Key('verification-cancel'),
          onPressed: _cancelling ? null : _cancel,
          icon: const Icon(Icons.close, size: 18),
          label: Text(
            _cancelling
                ? text('请求取消…', 'Requesting cancellation…')
                : text('取消本次检查', 'Cancel this check'),
            textAlign: TextAlign.center,
          ),
        ),
      _ => null,
    };
    return Scaffold(
        appBar: AppBar(
          backgroundColor: Theme.of(context).scaffoldBackgroundColor,
          titleTextStyle: Theme.of(context).textTheme.titleLarge?.copyWith(
                fontSize: 21,
                fontWeight: FontWeight.w700,
              ),
          title: Text(_command == null
              ? text('检查访问', 'Check access')
              : text('检查结果', 'Check results')),
          actions: [
            if (_command != null)
              IconButton(
                  key: const Key('verification-query'),
                  tooltip: text('重新读取结果', 'Reload results'),
                  onPressed: _querying || _cancelling || _notSent
                      ? null
                      : () => _query(),
                  icon: const Icon(Icons.refresh)),
          ],
        ),
        bottomNavigationBar: ConnectionActionDock(
          contentWidth: contentWidth,
          keyboardInset: keyboard,
          action: action,
          controls: widget.connectionControlsBuilder(context,
              localOperationInProgress: _busy, compact: true),
        ),
        body: AtlasWorkspaceBackdrop(
            child: Align(
                alignment: Alignment.topCenter,
                child: ConstrainedBox(
                    constraints: const BoxConstraints(maxWidth: contentWidth),
                    child: AnimatedSwitcher(
                        key: ValueKey(_checkSequence),
                        duration: ExperienceMotion.inspection(context),
                        switchInCurve: ExperienceMotion.curve,
                        switchOutCurve: ExperienceMotion.curve,
                        layoutBuilder: experienceSwitchLayout,
                        child: KeyedSubtree(
                            // A new step starts at its heading. Receipt updates stay in
                            // the same result step and preserve the reader's position.
                            key: ValueKey(_command == null
                                ? 'check-input'
                                : 'check-result'),
                            // Keep every field mounted while the fixed Start action
                            // can submit from any scroll position.
                            child: SingleChildScrollView(
                                key: const Key('target-verification-scroll'),
                                keyboardDismissBehavior:
                                    ScrollViewKeyboardDismissBehavior.onDrag,
                                padding: NetPilotLayout.pagePadding,
                                child: Column(
                                    crossAxisAlignment:
                                        CrossAxisAlignment.stretch,
                                    children: [
                                      if (_command == null)
                                        TargetOperationPendingCard(
                                            newCheckEntry: true,
                                            coordinator:
                                                widget.targetOperations,
                                            connectionControlsBuilder: widget
                                                .connectionControlsBuilder),
                                      if (_command == null)
                                        InputDecorationTheme(
                                          data: InputDecorationTheme.of(context)
                                              .copyWith(
                                            constraints: const BoxConstraints(
                                                minHeight:
                                                    kMinInteractiveDimension),
                                          ),
                                          child: _input(),
                                        )
                                      else
                                        _result(),
                                      if (inlineStart) ...[
                                        const SizedBox(height: 12),
                                        _startAction(),
                                      ],
                                      if (_contextReason != null &&
                                          (!_scopedEntry ||
                                              _command != null)) ...[
                                        const SizedBox(height: 12),
                                        ..._contextMessages(),
                                      ],
                                      if (_command == null &&
                                          _error != null) ...[
                                        const SizedBox(height: 12),
                                        Semantics(
                                            key: _inputFeedback,
                                            liveRegion: true,
                                            child: _errorMessage()),
                                      ],
                                      if (!_newAllowed &&
                                          _command == null &&
                                          !widget.isCurrentOwner()) ...[
                                        const SizedBox(height: 12),
                                        ExperienceInfoStrip(
                                          child: Text(text('配置或连接已变化，请返回后重新打开。',
                                              'The configuration or connection changed. Go back and reopen this page.')),
                                        ),
                                      ],
                                      const SizedBox(height: 16),
                                    ]))))))));
  }

  Widget _startAction() {
    final button = SizedBox(
      width: double.infinity,
      child: SpatialPress(
          enabled: _newAllowed,
          baseColor: Theme.of(context).colorScheme.primaryContainer,
          child: SizedBox(
              width: double.infinity,
              child: FilledButton.icon(
                  key: const Key('verification-start'),
                  onPressed: _newAllowed ? _start : null,
                  icon: const Icon(Icons.monitor_heart_outlined, size: 20),
                  label: Text(_starting
                      ? text('准备检查…', 'Preparing…')
                      : text('开始检查', 'Start check'))))),
    );
    if (!_needsConnection) return button;
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(_reason('profile_not_running'), textAlign: TextAlign.center),
        button,
      ],
    );
  }

  Widget _errorMessage() => ExperienceMessage(
      key: const Key('verification-error'),
      icon: Icons.error_outline,
      title: text('需要确认', 'Needs review'),
      body: _error);

  String _settingsSummary(int? addressPort) {
    final kind = _checkingQUIC
        ? (_http ? 'QUIC / HTTP/3' : 'QUIC / UDP')
        : _http
            ? text('连接、证书与指定内容', 'Connection, certificate and content')
            : text('连接与证书', 'Connection and certificate');
    final portText = addressPort?.toString() ?? _port.text;
    final port = text('端口 $portText', 'Port $portText');
    final fixed = _scopedEntry ? '' : _fixedAddress.text.trim();
    return '$port · $kind${fixed.isEmpty ? '' : '\n${text('固定地址', 'Fixed address')}: $fixed'}';
  }

  (String?, int?) get _endpoint {
    final address = TargetAddressInput.parse(_host.text);
    return (address?.host, address?.port ?? int.tryParse(_port.text));
  }

  String? _validateFixedAddress(String? value) {
    final ip = value?.trim() ?? '';
    if (ip.isEmpty) return null;
    final parsed = InternetAddress.tryParse(ip);
    if (TargetAddressInput.parse(_host.text)?.kind != 'domain' ||
        parsed == null ||
        parsed.address != ip ||
        ip.contains('%')) {
      return text('固定地址仅用于域名目标，请输入标准 IP 地址。',
          'Use a canonical IP address with a domain target.');
    }
    final port = _endpoint.$2;
    if (port == null || port < 1 || port > 65535) return null; // Port field.
    final family = parsed.type == InternetAddressType.IPv4 ? 'ipv4' : 'ipv6';
    try {
      // Only the optional fixed IP must be a canonical public literal.
      // Native still checks the active network's synthetic address pool.
      validateScopedTemporaryTargetIdentity(pb.RuntimeTargetIdentity(
          kind: family,
          family: family,
          value: ip,
          protocol: _checkingQUIC ? 'udp' : 'tcp',
          port: port));
      return null;
    } on FormatException {
      return text('请使用公网 IP，或留空按配置解析。',
          'Use a public IP or leave blank for configured DNS.');
    }
  }

  void _clearHttp() {
    _http = false;
    _httpPath.clear();
    _httpHash.clear();
    _httpStatus.text = '200';
    _httpLimit.text = '65536';
  }

  void _onEndpointChanged({bool preset = false}) {
    final next = _endpoint;
    setState(() {
      _editedEndpoint = true;
      _error = null;
      _contextReason = null;
      // A fixed IP and a known response belong to one destination. Compare
      // parsed endpoints so reformatting the same address preserves edits.
      if (preset || _lastEndpoint != next) {
        _lastEndpoint = next;
        _clearedOverrides |= _fixedAddress.text.isNotEmpty || _http;
        _fixedAddress.clear();
        _clearHttp();
      }
      if (preset) _quic = false;
    });
  }

  void _useProbePreset(String host) {
    FocusScope.of(context).unfocus();
    _host.value = TextEditingValue(
        text: host, selection: TextSelection.collapsed(offset: host.length));
    _port.text = '443';
    _onEndpointChanged(preset: true);
  }

  Widget _endpointBadge(String endpoint, {Key? textKey}) {
    final type = Theme.of(context).textTheme;
    return DecoratedBox(
      decoration: BoxDecoration(
        color: NetPilotTheme.graphBlue,
        borderRadius: BorderRadius.circular(NetPilotRadii.control),
        border: Border.all(color: NetPilotTheme.hairline),
      ),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            const Icon(Icons.language_rounded,
                size: 19, color: NetPilotTheme.brand),
            const SizedBox(width: 8),
            Expanded(
              child: Text.rich(
                TextSpan(children: [
                  TextSpan(text: '${text('检查目标', 'Endpoint')}: '),
                  TextSpan(
                      text: endpoint,
                      style: const TextStyle(fontFamily: 'monospace')),
                ]),
                key: textKey,
                style:
                    type.labelLarge?.copyWith(color: NetPilotTheme.engineNavy),
              ),
            ),
          ],
        ),
      ),
    );
  }

  // Keep both groups mounted across rotations and folds. The same scroll
  // view owns all fields, so focus and validation survive a width change.
  Widget _checkColumns({
    required List<Widget> overview,
    required List<Widget> details,
  }) =>
      LayoutBuilder(builder: (context, constraints) {
        const gap = 16.0;
        final width = constraints.maxWidth;
        final split =
            width >= 690 && MediaQuery.textScalerOf(context).scale(1) <= 1.3;
        final first = split ? (width - gap) * .46 : width;
        Widget section(String key, double size, List<Widget> children) =>
            SizedBox(
              key: Key(key),
              width: size,
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: children,
              ),
            );
        return Wrap(
          spacing: gap,
          runSpacing: 12,
          children: [
            section('verification-overview', first, overview),
            section('verification-details', split ? width - first - gap : width,
                details),
          ],
        );
      });

  Widget _sectionHeading(String title) => Semantics(
        header: true,
        child: Text(title, style: Theme.of(context).textTheme.titleLarge),
      );

  // A preview of the requested check, never a claim about an observed exit.
  Widget _checkPlan() {
    Widget step(IconData icon, String label) => Expanded(
          child: Column(children: [
            ExperienceIconTile(icon, tone: ExperienceTone.action, size: 36),
            const SizedBox(height: 5),
            Text(label,
                textAlign: TextAlign.center,
                style: Theme.of(context).textTheme.labelMedium),
          ]),
        );
    return ExcludeSemantics(
      child: Stack(children: [
        const Positioned(
          top: 17,
          left: 0,
          right: 0,
          child: FractionallySizedBox(
            widthFactor: 2 / 3,
            child: Divider(height: 2, thickness: 2, color: Color(0x503f83ed)),
          ),
        ),
        Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
          step(
              context
                          .dependOnInheritedWidgetOfExactType<AppStringsScope>()
                          ?.strings
                          .isDesktop ==
                      true
                  ? Icons.computer_rounded
                  : Icons.phone_android_rounded,
              text('本机', 'Device')),
          step(
              Icons.alt_route_rounded,
              _scopedEntry
                  ? text('对比路径', 'Compare paths')
                  : text('当前规则', 'Current rules')),
          step(Icons.language_rounded,
              '${_checkingQUIC ? 'QUIC' : 'TLS'} · ${_endpoint.$2}'),
        ]),
      ]),
    );
  }

  Widget _input() {
    final address = TargetAddressInput.parse(_host.text);
    final addressPort = address?.port;
    final effectivePort = addressPort ?? int.tryParse(_port.text);
    final endpoint = address == null ||
            effectivePort == null ||
            effectivePort < 1 ||
            effectivePort > 65535 ||
            _unsupportedRecent
        ? null
        : targetEndpoint(address.target(effectivePort,
            protocol: _checkingQUIC ? 'udp' : 'tcp'));
    return Form(
        key: _form,
        child: _checkColumns(overview: [
          ExperienceSection(
            radius: NetPilotRadii.hero,
            child: Column(children: [
              Padding(
                padding: const EdgeInsets.all(16),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Wrap(
                      alignment: WrapAlignment.spaceBetween,
                      crossAxisAlignment: WrapCrossAlignment.center,
                      children: [
                        _sectionHeading(text('检查目标', 'Destination')),
                        if (!_unsupportedRecent && !_scopedEntry)
                          TextButton.icon(
                            key: const Key('verification-presets'),
                            onPressed: _editable
                                ? () =>
                                    setState(() => _showPresets = !_showPresets)
                                : null,
                            icon: Icon(
                                _showPresets
                                    ? Icons.expand_less
                                    : Icons.expand_more,
                                size: 18),
                            label: Text(text('常用目标', 'Presets')),
                          ),
                      ],
                    ),
                    const SizedBox(height: 10),
                    TextFormField(
                        key: const Key('verification-host'),
                        focusNode: _addressFocus,
                        controller: _host,
                        enabled:
                            _editable && !_unsupportedRecent && !_scopedEntry,
                        autocorrect: false,
                        enableSuggestions: false,
                        keyboardType: TextInputType.url,
                        textInputAction: TextInputAction.done,
                        style: const TextStyle(fontFamily: 'monospace'),
                        decoration: InputDecoration(
                            prefixIcon:
                                const Icon(Icons.language_rounded, size: 19),
                            suffixIcon: _editable &&
                                    !_unsupportedRecent &&
                                    !_scopedEntry &&
                                    _host.text.isNotEmpty
                                ? IconButton(
                                    key:
                                        const Key('verification-clear-address'),
                                    tooltip: text('清空地址', 'Clear address'),
                                    onPressed: () {
                                      _host.clear();
                                      _onEndpointChanged();
                                      _addressFocus.requestFocus();
                                    },
                                    icon: const Icon(Icons.clear_rounded,
                                        size: 19))
                                : null,
                            labelText: text('目标地址', 'Target address'),
                            hintStyle: Theme.of(context)
                                .textTheme
                                .bodyMedium
                                ?.copyWith(color: NetPilotTheme.graphMuted),
                            hintText: _host.text.isEmpty
                                ? text('域名、IP 或网址', 'Domain, IP or URL')
                                : null),
                        onChanged: (_) => _onEndpointChanged(),
                        onFieldSubmitted: (_) => setState(_splitAddress),
                        validator: (value) => TargetAddressInput.parse(
                                    value ?? '') ==
                                null
                            ? text('请输入有效的域名、IP 或 HTTP(S) 网址。',
                                'Enter a valid domain, IP address, or HTTP(S) URL.')
                            : null),
                    if (_showPresets &&
                        _editable &&
                        !_unsupportedRecent &&
                        !_scopedEntry) ...[
                      const SizedBox(height: 4),
                      Wrap(
                        spacing: 6,
                        runSpacing: 0,
                        children: [
                          for (final (name, host) in const [
                            ('Cloudflare', 'www.cloudflare.com'),
                            ('GitHub', 'github.com'),
                            ('Baidu', 'www.baidu.com'),
                          ])
                            ActionChip(
                              padding:
                                  const EdgeInsets.symmetric(horizontal: 2),
                              labelPadding:
                                  const EdgeInsets.symmetric(horizontal: 5),
                              labelStyle:
                                  Theme.of(context).textTheme.labelMedium,
                              label: Text.rich(TextSpan(children: [
                                TextSpan(text: '$name · '),
                                const TextSpan(
                                    text: '443',
                                    style: TextStyle(fontFamily: 'monospace')),
                              ])),
                              backgroundColor:
                                  address?.host == host && effectivePort == 443
                                      ? NetPilotTheme.graphBlue
                                      : NetPilotTheme.fieldSurface,
                              onPressed: () => _useProbePreset(host),
                            ),
                        ],
                      ),
                    ],
                    if (!_unsupportedRecent &&
                        !_scopedEntry &&
                        (_checkingQUIC ||
                            effectivePort == 443 ||
                            _editedEndpoint)) ...[
                      const SizedBox(height: 8),
                      _protocolChoice(
                          locked: !_editedEndpoint &&
                              _matchesRecordedUDPEndpoint(
                                  address?.host, effectivePort)),
                    ],
                    ExperienceAnimatedSize(
                        child: _checkingQUIC
                            ? Padding(
                                padding: const EdgeInsets.only(top: 8),
                                child: _quicScope())
                            : const SizedBox.shrink()),
                    if (endpoint != null &&
                        MediaQuery.textScalerOf(context).scale(1) <= 1.3) ...[
                      const SizedBox(height: 16),
                      _checkPlan(),
                    ],
                    if (!_unsupportedRecent) ...[
                      const SizedBox(height: 14),
                      Row(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            const Icon(Icons.shield_outlined,
                                size: 17, color: NetPilotTheme.brand),
                            const SizedBox(width: 7),
                            Expanded(
                                child: Text(
                                    text('点「开始检查」后才会连接目标。',
                                        'Only Start check connects to the destination.'),
                                    style: Theme.of(context)
                                        .textTheme
                                        .bodySmall
                                        ?.copyWith(
                                            color: NetPilotTheme.graphMuted))),
                          ]),
                    ],
                    if (_clearedOverrides && !_scopedEntry)
                      Padding(
                        padding: const EdgeInsets.only(top: 8),
                        child: Text(
                            text('已重置目标的固定 IP 和内容检查。',
                                'Fixed IP and content check reset for this destination.'),
                            style: Theme.of(context).textTheme.bodySmall),
                      ),
                    if (_unsupportedRecent)
                      Padding(
                          padding: const EdgeInsets.only(top: 12),
                          child: ExperienceInfoStrip(
                            child: Text(text('这条 UDP 记录没有可用于主动检查的 QUIC 线索。',
                                'This UDP record has no QUIC indication for an active check.')),
                          )),
                  ],
                ),
              ),
            ]),
          ),
        ], details: [
          if (!_scopedEntry || endpoint != null)
            ExperienceSection(
              radius: NetPilotRadii.hero,
              child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Padding(
                      padding: const EdgeInsets.fromLTRB(16, 16, 16, 4),
                      child: _sectionHeading(text('检查范围', 'Check scope')),
                    ),
                    if (endpoint != null)
                      Padding(
                        padding: EdgeInsets.fromLTRB(
                            16, 8, 16, _scopedEntry ? 16 : 4),
                        child: _endpointBadge(endpoint,
                            textKey:
                                const Key('verification-entered-endpoint')),
                      ),
                    if (!_scopedEntry) ...[
                      ListTile(
                        key: const Key('verification-current-path'),
                        leading: const ExperienceIconTile(
                          Icons.alt_route_rounded,
                          tone: ExperienceTone.action,
                          size: 36,
                        ),
                        contentPadding: const EdgeInsets.symmetric(
                            horizontal: 16, vertical: 4),
                        title: Text(
                            text('按当前规则检查', 'Use current routing rules'),
                            style: Theme.of(context).textTheme.titleSmall),
                        subtitle: Text(_checkingQUIC
                            ? text('检查 QUIC 握手和证书 · 最多 15 秒',
                                'Check QUIC and its certificate · Up to 15 seconds')
                            : endpoint != null && effectivePort != 443
                                ? text('目标端口需支持 TLS 并提供可信证书 · 最多 15 秒',
                                    'This port must support TLS with a trusted certificate · Up to 15 seconds')
                                : text('检查 TLS 连接与证书 · 最多 15 秒',
                                    'Check TLS and the certificate · Up to 15 seconds')),
                      ),
                    ],
                  ]),
            ),
          ExperienceAnimatedSize(
              child: _scopedEntry || _comparisonAvailable
                  ? Padding(
                      padding: const EdgeInsets.only(top: 12),
                      child: _pathPicker())
                  : const SizedBox.shrink()),
          const SizedBox(height: 12),
          ExperienceSection(
            radius: NetPilotRadii.hero,
            child: ExpansionTile(
              key: const Key('verification-settings'),
              controller: _settingsController,
              expansionAnimationStyle: AnimationStyle(
                  duration: _settingsAnimation,
                  reverseDuration: _settingsAnimation),
              maintainState: true,
              leading: const ExperienceIconTile(Icons.tune_rounded, size: 32),
              title: Text(text('检查选项', 'Check options'),
                  style: Theme.of(context).textTheme.titleSmall),
              subtitle: Text(_settingsSummary(addressPort)),
              childrenPadding: const EdgeInsets.fromLTRB(16, 12, 16, 16),
              children: [
                if (addressPort == null) ...[
                  TextFormField(
                      key: const Key('verification-port'),
                      controller: _port,
                      onChanged: (_) => _onEndpointChanged(),
                      enabled:
                          _editable && !_unsupportedRecent && !_scopedEntry,
                      keyboardType: TextInputType.number,
                      decoration: InputDecoration(
                          labelText: text('端口', 'Port'),
                          suffixText:
                              _checkingQUIC ? 'QUIC / UDP' : 'TLS / TCP'),
                      validator: (v) {
                        final n = int.tryParse(v ?? '');
                        return n == null || n < 1 || n > 65535
                            ? text('端口为 1–65535', 'Port must be 1–65535')
                            : null;
                      }),
                  const SizedBox(height: 16),
                ],
                if (!_scopedEntry)
                  TextFormField(
                      key: const Key('verification-fixed-address'),
                      controller: _fixedAddress,
                      onChanged: (_) =>
                          setState(() => _clearedOverrides = false),
                      enabled: _editable && !_unsupportedRecent,
                      autocorrect: false,
                      enableSuggestions: false,
                      decoration: InputDecoration(
                          labelText:
                              text('固定目标 IP（可选）', 'Fixed IP (optional)')),
                      validator: _validateFixedAddress),
                if (!_scopedEntry)
                  Padding(
                      padding: const EdgeInsets.symmetric(vertical: 12),
                      child: Text(
                          text('仅填真实公网 IP，仍校验原域名证书。留空按配置解析。',
                              'Use a real public IP. The original domain certificate is still checked. Leave blank for configured DNS.'),
                          style:
                              Theme.of(context).textTheme.bodySmall?.copyWith(
                                    color: Theme.of(context)
                                        .colorScheme
                                        .onSurfaceVariant,
                                  ))),
                ExperienceInfoStrip(
                  child: Text(text('使用系统信任证书，不携带 Cookie、登录凭据或原业务请求。',
                      'Uses system certificate trust without cookies, credentials, or the original application request.')),
                ),
                SwitchListTile(
                    contentPadding: EdgeInsets.zero,
                    title: Text(_checkingQUIC
                        ? text('同时验证已知 HTTP/3 内容',
                            'Also verify known HTTP/3 content')
                        : text('同时验证已知 HTTP 内容',
                            'Also verify known HTTP content')),
                    subtitle: Text(_checkingQUIC
                        ? text(
                            '仅通过 QUIC（ALPN h3）验证 HTTP/3，不回退到 TCP。需要已知路径、状态码和内容 SHA-256。',
                            'Uses HTTP/3 over QUIC (ALPN h3) only. TCP fallback is disabled. Requires a known path, status, and content SHA-256.')
                        : text('需要已知路径、状态码和内容 SHA-256',
                            'Requires a known path, status, and content SHA-256')),
                    value: _http,
                    onChanged: _editable && !_unsupportedRecent
                        ? (v) => setState(() {
                              _clearedOverrides = false;
                              _http = v;
                            })
                        : null),
                ExperienceAnimatedSize(
                    child: _http
                        ? Column(
                            crossAxisAlignment: CrossAxisAlignment.stretch,
                            children: [
                                TextFormField(
                                    key: const Key('verification-http-path'),
                                    controller: _httpPath,
                                    enabled: _editable,
                                    decoration: InputDecoration(
                                        labelText: text('GET 路径', 'GET path'),
                                        hintText: '/health'),
                                    validator: (v) {
                                      final uri = Uri.tryParse(v ?? '');
                                      return !_http ||
                                              uri != null &&
                                                  v!.startsWith('/') &&
                                                  !v.startsWith('//') &&
                                                  // Android and Core compare the decoded path.
                                                  !v.contains('%') &&
                                                  uri.path == v &&
                                                  !uri.hasQuery &&
                                                  !uri.hasFragment &&
                                                  !uri.hasAuthority &&
                                                  v.length <= 1024
                                          ? null
                                          : text('填写不含查询参数或百分号编码的路径，如 /health',
                                              'Use a path like /health without query parameters or percent encoding.');
                                    }),
                                const SizedBox(height: 12),
                                TextFormField(
                                    key: const Key('verification-http-sha'),
                                    controller: _httpHash,
                                    enabled: _editable,
                                    autocorrect: false,
                                    decoration: InputDecoration(
                                        labelText: text('预期内容 SHA-256',
                                            'Expected content SHA-256')),
                                    validator: (v) => !_http ||
                                            RegExp(r'^[0-9a-fA-F]{64}$')
                                                .hasMatch(v?.trim() ?? '')
                                        ? null
                                        : text('填写已知内容的 64 位 SHA-256',
                                            'Provide the known content’s 64-character SHA-256.')),
                                const SizedBox(height: 12),
                                TextFormField(
                                    controller: _httpStatus,
                                    enabled: _editable,
                                    keyboardType: TextInputType.number,
                                    decoration: InputDecoration(
                                        labelText: _checkingQUIC
                                            ? text('预期 HTTP/3 状态码',
                                                'Expected HTTP/3 status')
                                            : text('预期 HTTP 状态码',
                                                'Expected HTTP status')),
                                    validator: (v) {
                                      final n = int.tryParse(v ?? '');
                                      return !_http ||
                                              n != null && n >= 200 && n <= 299
                                          ? null
                                          : text('仅支持 200–299',
                                              'Only 200–299 is supported.');
                                    }),
                                const SizedBox(height: 12),
                                TextFormField(
                                    controller: _httpLimit,
                                    enabled: _editable,
                                    keyboardType: TextInputType.number,
                                    decoration: InputDecoration(
                                        labelText: text('内容上限（字节）',
                                            'Content limit (bytes)')),
                                    validator: (v) {
                                      final n = int.tryParse(v ?? '');
                                      return !_http ||
                                              n != null && n >= 0 && n <= 65536
                                          ? null
                                          : text('范围为 0–65536',
                                              'Must be 0–65536.');
                                    }),
                              ])
                        : const SizedBox.shrink()),
                if (_scopedEntry) ...[
                  const SizedBox(height: 12),
                  Text(text('两条路径检查同一个目标，最多 15 秒。',
                      'Both paths check the same destination for up to 15 seconds.')),
                ],
              ],
            ),
          ),
        ]));
  }

  Widget _protocolChoice({required bool locked}) {
    if (locked) {
      return const Align(
        alignment: AlignmentDirectional.centerStart,
        child: ExperienceStatusPill(
          label: 'QUIC / UDP',
          tone: ExperienceTone.action,
        ),
      );
    }
    final colors = Theme.of(context).colorScheme;
    return Wrap(
      spacing: 8,
      runSpacing: 4,
      children: [
        for (final (quic, label, key) in const [
          (false, 'TLS / TCP', 'verification-protocol-tcp'),
          (true, 'QUIC / UDP', 'verification-protocol-quic'),
        ])
          ChoiceChip(
            key: Key(key),
            label: Text(label),
            selected: _checkingQUIC == quic,
            selectedColor: colors.primaryContainer,
            backgroundColor: colors.surfaceContainerLow,
            labelStyle: TextStyle(
                color: _checkingQUIC == quic
                    ? colors.onPrimaryContainer
                    : colors.onSurface),
            onSelected: _editable ? (_) => setState(() => _quic = quic) : null,
          ),
      ],
    );
  }

  Widget _quicScope() => ExperienceInfoStrip(
        child: Text(text('使用系统信任证书验证 QUIC TLS 1.3 握手与 ALPN h3。',
            'Verifies the QUIC TLS 1.3 handshake and ALPN h3 using system trust.')),
      );

  Widget _pathPicker() =>
      Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        if (_scopedEntry) ...[
          TextButton.icon(
              key: const Key('verification-use-current-rules'),
              onPressed: _command == null && widget.isCurrentOwner()
                  ? () => _selectComparison(false)
                  : null,
              icon: const Icon(Icons.arrow_back),
              label: Text(text('返回当前规则检查', 'Back to current rules'))),
          _scopedPathPicker(),
        ] else ...[
          if (_endpoint !=
                  (widget.initialTarget!.value, widget.initialTarget!.port) ||
              _checkingQUIC)
            Padding(
              padding: const EdgeInsets.only(bottom: 6),
              child: Text(
                  text('仅可对比原记录 ${targetEndpoint(widget.initialTarget!)} · TCP',
                      'Comparison is limited to the recorded ${targetEndpoint(widget.initialTarget!)} · TCP'),
                  style: Theme.of(context).textTheme.bodySmall),
            ),
          FilledButton.tonalIcon(
              key: const Key('verification-compare-paths'),
              onPressed: _editable && widget.isCurrentOwner()
                  ? () => _selectComparison(true)
                  : null,
              icon: const Icon(Icons.compare_arrows),
              label:
                  Text(text('选择备选线路对比', 'Choose an alternative to compare'))),
        ],
      ]);

  List<Widget> _contextMessages() => [
        Semantics(
            key: _command == null ? _contextFeedback : null,
            liveRegion: true,
            child: ExperienceMessage(
                key: const Key('verification-context-reason'),
                icon: Icons.info_outline_rounded,
                title: text('暂时无法检查', 'Verification is unavailable'),
                body: _reason(_contextReason!))),
        if (_command == null &&
            {'authorization', 'conflicting_owner'}.contains(_contextReason) &&
            widget.onOpenEnhancementGrant != null)
          TextButton.icon(
              key: const Key('verification-open-authorization'),
              onPressed: _editable && widget.isCurrentOwner()
                  ? widget.onOpenEnhancementGrant
                  : null,
              icon: const Icon(Icons.tune),
              label: Text(context.t.reviewReroutingPermission)),
      ];

  Widget _scopedPathPicker() {
    final scoped = _scopedChoices?.scopedContext;
    final alternatives = scoped?.candidates
            .where((c) =>
                c.candidateReference != scoped.originalCandidateReference)
            .toList() ??
        <pb.RuntimeTemporaryTargetScopedCandidate>[];
    return ExperienceSection(
        key: const Key('verification-scoped-path-picker'),
        radius: NetPilotRadii.hero,
        child: Padding(
            padding: const EdgeInsets.all(16),
            child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Text(
                      text('选择一条已授权的备选线路',
                          'Compare the original and one alternative'),
                      style: Theme.of(context).textTheme.titleMedium),
                  const SizedBox(height: 8),
                  if (_loadingScoped)
                    Text(text('正在读取备选线路…', 'Reading current choices…')),
                  if (_contextReason != null) ...[
                    ..._contextMessages(),
                    const SizedBox(height: 8),
                  ],
                  if (scoped != null) ...[
                    VerificationRouteLane(
                      role:
                          text('原线路 · 来自访问记录', 'Original path · Access record'),
                      path: scoped.originalAdapter,
                      status: text('目标 IP ${scoped.observation.destinationIp}',
                          'Observed destination ${scoped.observation.destinationIp}'),
                      recorded: true,
                      viaNode:
                          verificationChainUsesNode([scoped.originalAdapter]),
                    ),
                    const SizedBox(height: 8),
                    ValueListenableBuilder<int>(
                      valueListenable: _scopedClock,
                      builder: (_, now, __) =>
                          scopedTemporaryTargetContextIsCurrentAt(
                                  scoped, Int64(now))
                              ? const SizedBox.shrink()
                              : Text(text('记录已过期。开始前会重新核对，无法确认时仅保留设置。',
                                  'This source expired. Start will recheck it; without current facts your settings are kept and no probe is sent.')),
                    ),
                    for (final candidate in alternatives) ...[
                      const SizedBox(height: 8),
                      VerificationRouteLane(
                          key: ValueKey(
                              'verification-scoped-choice-${candidate.candidateReference}'),
                          role: text('备选线路 · 待检查',
                              'Permitted alternative · Awaiting check'),
                          path: candidate.rootName,
                          status: candidate.adapterChain.join(' → '),
                          viaNode:
                              verificationChainUsesNode(candidate.adapterChain),
                          tone: _scopedSelected == candidate.candidateReference
                              ? ExperienceTone.action
                              : ExperienceTone.neutral,
                          selected:
                              _scopedSelected == candidate.candidateReference,
                          // Selecting a displayed path edits intent only.
                          // Start revalidates its exact current Native object.
                          onTap: _editable && widget.isCurrentOwner()
                              ? () => setState(() => _scopedSelected =
                                  candidate.candidateReference)
                              : null),
                    ],
                    if (alternatives.isEmpty)
                      Text(text('暂无已授权的备选线路。',
                          'The current authorization has no alternative to compare.')),
                  ],
                  ExperienceInfoStrip(
                    child: Text(text('选择线路不会发起检查，也不会切换线路。',
                        'Selecting a path starts no check and does not change routing.')),
                  ),
                  TextButton.icon(
                      key: const Key('verification-reload-scoped'),
                      onPressed: _editable && widget.isCurrentOwner()
                          ? _loadScopedChoices
                          : null,
                      icon: const Icon(Icons.refresh),
                      label: Text(text('刷新备选线路', 'Reload choices'))),
                ])));
  }

  Widget _result() {
    final receipt = _receipt;
    final status = receipt?.disposition;
    final colors = Theme.of(context).colorScheme;
    final typography = Theme.of(context).textTheme;
    final title = _notSent
        ? text('检查尚未发出', 'Check was not sent')
        : switch (status) {
            'completed' => text('检查完成', 'Check complete'),
            'cancelled' => text('检查已取消', 'Check cancelled'),
            'rejected' => text('未能开始检查', 'Check could not start'),
            'running' => receipt!.cleanupPending
                ? text('正在等待连接清理', 'Waiting for connection cleanup')
                : _command!.facts.useRulePaths
                    ? text('按当前规则检查中', 'Checking the configured current path')
                    : text('正在检查所选线路', 'Checking selected paths'),
            _ => text('结果待确认', 'Result unconfirmed')
          };
    final summary = _notSent
        ? (_hasSavedCommand
            ? text('没有发出检查请求。处理检查记录后可重新编辑。',
                'No check was sent. Review the check record before editing again.')
            : text('没有发出检查请求。恢复记录确认后可重新编辑。',
                'No check was sent. You can edit again once recovery storage is confirmed.'))
        : receipt == null
            ? text('正在查询这次检查的结果。', 'Reading this check’s result.')
            : status == 'completed' && receipt.reasonCode == 'checks_finished'
                ? null
                : _reason(receipt.reasonCode);
    final results = receipt?.results ?? <pb.RuntimeTargetVerificationResult>[];
    final current = widget.isCurrentOwner() && !widget.historicalOnly;
    final original = results.where(_isOriginalPath).singleOrNull;
    final alternative = results.where((row) => row != original).singleOrNull;
    final originalConclusion =
        original == null ? null : VerificationPathConclusion.from(original);
    final originalLabel = originalConclusion?.label(context) ?? '';
    final alternativeConclusion = alternative == null || original == null
        ? null
        : VerificationPathConclusion.from(alternative);
    final resultTone = switch (status) {
      'rejected' => ExperienceTone.error,
      'cancelled' => ExperienceTone.caution,
      'running' => ExperienceTone.action,
      'completed'
          when results
              .any((row) => VerificationPathConclusion.from(row).failed) =>
        ExperienceTone.caution,
      'completed'
          when results.isNotEmpty &&
              results.every(
                  (row) => VerificationPathConclusion.from(row).verified) =>
        ExperienceTone.positive,
      _ => ExperienceTone.neutral,
    };
    final recoveryAvailable = status == 'completed' &&
        current &&
        originalConclusion?.failed == true &&
        alternativeConclusion?.verified == true &&
        _canReviewRepair;
    final retryInApp = status == 'completed' &&
        current &&
        originalConclusion?.verified == true;
    final tlsHint = status != 'completed' || !current || recoveryAvailable
        ? null
        : switch (originalConclusion) {
            VerificationPathConclusion.tlsIncomplete => text(
                '请确认端口 ${_command!.target.port} 支持 TLS，或回到原应用重试。',
                'Check whether port ${_command!.target.port} supports TLS, or retry in the original app.'),
            VerificationPathConclusion.tlsTimedOut => text('尚未确认能否访问。请稍后重试。',
                'Access is still unconfirmed. Try again later.'),
            VerificationPathConclusion.identityFailed => text('请核对目标地址和证书有效性。',
                'Check the destination and the validity of its certificate.'),
            _ => null,
          };
    final Widget? nextAction = _canReviewRepair
        ? FilledButton.icon(
            key: const Key('verification-review-repair'),
            onPressed: _reviewRepair,
            icon: const Icon(Icons.route_outlined),
            label: Text(text('查看修复方案', 'Review repair options')),
          )
        : (!_notSent && receipt?.outcomeUnknown == true)
            ? OutlinedButton.icon(
                key: const Key('verification-follow-up-query'),
                onPressed: _querying || _cancelling ? null : () => _query(),
                icon: const Icon(Icons.manage_search_outlined),
                label: Text(text('查询本次结果', 'Check this result')),
              )
            : null;
    final String? nextTitle, nextBody;
    if (recoveryAvailable) {
      nextTitle = text('备选线路通过了本次检查', 'The alternative passed this check');
      nextBody = text('原线路检查失败。可以审阅备选线路、作用范围和恢复方式。',
          'The original path failed. Review the alternative, its scope and how to restore the original routing.');
    } else if (retryInApp) {
      nextTitle = text('回到原应用重试', 'Retry in the original app');
      nextBody = text('$originalLabel。若仍提示离线，请检查登录状态、服务提示和应用分流。',
          '$originalLabel. Still offline? Check sign-in, service messages and which apps use the VPN.');
    } else if (tlsHint != null) {
      nextTitle = originalLabel;
      nextBody = tlsHint;
    } else if (status == 'completed' &&
        current &&
        originalConclusion?.failed == true) {
      nextTitle = text('原线路未通过本次检查', 'The original path failed this check');
      nextBody = text('$originalLabel。查看线路依据，确认连接在哪一步中断。',
          '$originalLabel. Open the path evidence to see where the check failed.');
    } else {
      nextTitle = null;
      nextBody = _canReviewRepair
          ? text('可根据本次对照审阅线路、作用范围和恢复方式。',
              'Use this comparison to review paths, their scope and how to restore the original routing.')
          : summary;
    }
    final useSpatialComparison = results.length == 2 &&
        results[0].path != results[1].path &&
        MediaQuery.sizeOf(context).width >= 340 &&
        MediaQuery.textScalerOf(context).scale(1) <= 1.3;
    final focused = useSpatialComparison
        ? results.where((row) => row.path == _focusedRoute).firstOrNull ??
            results.first
        : null;
    final outcome =
        recoveryAvailable ? alternativeConclusion : originalConclusion;
    return _checkColumns(overview: [
      ExperienceSection(
        key: const Key('verification-next-step'),
        radius: NetPilotRadii.hero,
        child: Padding(
          padding: const EdgeInsets.all(14),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Wrap(
                crossAxisAlignment: WrapCrossAlignment.center,
                spacing: 8,
                runSpacing: 6,
                children: [
                  ExperienceIconTile(
                    outcome?.icon ?? Icons.info_outline_rounded,
                    tone: outcome?.tone ?? resultTone,
                    size: 38,
                  ),
                  ExperienceStatusPill(
                      label: title, tone: resultTone, dot: true, maxLines: 2),
                  if (_checkingQUIC)
                    const ExperienceStatusPill(
                        label: 'QUIC / UDP', tone: ExperienceTone.action),
                ],
              ),
              const SizedBox(height: 12),
              if (nextTitle != null) ...[
                Text(nextTitle,
                    style: typography.titleLarge
                        ?.copyWith(fontSize: 19, height: 1.3)),
              ],
              if (nextBody != null) ...[
                const SizedBox(height: 5),
                Text(nextBody,
                    style: typography.bodyMedium?.copyWith(
                        color: colors.onSurfaceVariant, height: 1.5)),
              ],
              if (nextTitle != null || nextBody != null)
                const Divider(height: 26),
              ExperienceAnimatedSize(
                  child: _endpointBadge(targetEndpoint(_command!.target))),
              if (_command!.facts.fixedDestinationIp.isNotEmpty)
                Padding(
                  padding: const EdgeInsets.only(top: 5),
                  child: Text.rich(
                      TextSpan(children: [
                        TextSpan(text: text('固定地址：', 'Fixed address: ')),
                        TextSpan(
                            text: _command!.facts.fixedDestinationIp,
                            style: const TextStyle(fontFamily: 'monospace')),
                      ]),
                      style: typography.bodySmall),
                ),
              if (nextAction != null) ...[
                const SizedBox(height: 6),
                Align(
                    alignment: AlignmentDirectional.centerEnd,
                    child: nextAction),
              ],
            ],
          ),
        ),
      ),
      if (_error != null) ...[
        const SizedBox(height: 12),
        _errorMessage(),
      ],
      if (!_hasSavedCommand ||
          _notSent ||
          receipt == null ||
          receipt.outcomeUnknown ||
          widget.targetOperations.storageError != null ||
          widget.targetOperations.queryError != null)
        TargetOperationPendingCard(
            coordinator: widget.targetOperations,
            inlineDetails: _hasSavedCommand,
            showVerificationLink: !_hasSavedCommand,
            connectionControlsBuilder: widget.connectionControlsBuilder),
      const SizedBox(height: 12),
      if (_canReviewAgain)
        Align(
            alignment: Alignment.centerLeft,
            child: TextButton.icon(
                key: const Key('verification-review-again'),
                onPressed: _reviewAgain,
                icon: const Icon(Icons.edit_outlined, size: 18),
                label: Text(text('重新编辑目标', 'Edit target again')))),
      if (!widget.isCurrentOwner() || widget.historicalOnly)
        Padding(
            padding: const EdgeInsets.only(top: 8),
            child: ExperienceInfoStrip(
              child: Text(text('这里是原请求记录，尚未用当前连接重新验证。',
                  'These are the original request records; they have not been reverified on the current connection.')),
            )),
    ], details: [
      if (results.length == 1 &&
          results.single.layers.isNotEmpty &&
          results.single.contextValid &&
          status == 'completed') ...[
        _checkStages(results.single),
        const SizedBox(height: 12),
      ],
      if (focused != null) ...[
        Semantics(
            header: true,
            child: Text(text('线路对照', 'Compare paths'),
                style: Theme.of(context).textTheme.titleMedium)),
        const SizedBox(height: 6),
        ExperienceInfoStrip(
          child: Text(text('点线路查看检查结果。实线表示有实际线路记录，虚线表示缺少该记录。',
              'Tap a path for check details. Solid lines have a route record. Dashed lines are missing that record.')),
        ),
        const SizedBox(height: 8),
        SpatialDeck(
          key: const Key('verification-spatial-deck'),
          height: 74 + MediaQuery.textScalerOf(context).scale(140),
          initialId: focused.path,
          onFocused: (id) => setState(() => _focusedRoute = id as String),
          panels: [
            for (final row in results)
              (id: row.path, child: _comparisonFace(row))
          ],
        ),
        ExperienceSection(
            radius: NetPilotRadii.hero,
            child: ExpansionTile(
              key: _routeEvidenceKey,
              controller: _routeEvidenceController,
              expansionAnimationStyle:
                  AnimationStyle(duration: _settingsAnimation),
              leading: const ExperienceIconTile(Icons.receipt_long_outlined,
                  size: 32),
              title: Text(text('所选线路的依据', 'Evidence for the selected path')),
              subtitle: Text(_routeName(focused)),
              children: [_pathResult(focused, showRoute: false)],
            )),
        const SizedBox(height: 16),
      ] else if (results.isNotEmpty) ...[
        ExperienceSection(
            key: const Key('verification-path-results'),
            radius: NetPilotRadii.hero,
            child: Column(children: [
              for (var index = 0; index < results.length; index++) ...[
                if (index > 0)
                  const Divider(height: 1, indent: 16, endIndent: 16),
                _pathResult(results[index]),
              ],
            ])),
        const SizedBox(height: 16),
      ],
      if (receipt?.facts.hasRuleExplanation() == true) ...[
        VerificationRuleExplanationCard(
          explanation: receipt!.facts.ruleExplanation,
          currentOwner: widget.isCurrentOwner() && !widget.historicalOnly,
        ),
        const SizedBox(height: 12),
      ],
      ExperienceSection(
          key: const Key('verification-check-details-section'),
          radius: NetPilotRadii.hero,
          child: ExpansionTile(
              key: const Key('verification-check-details'),
              expansionAnimationStyle:
                  AnimationStyle(duration: _settingsAnimation),
              leading: const ExperienceIconTile(Icons.info_outline_rounded),
              title: Text(text('检查说明', 'About this check')),
              childrenPadding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
              expandedCrossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                ExperienceInfoStrip(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    spacing: 6,
                    children: [
                      Text(text('返回或刷新只读取这次检查，不会重新发送。完成并返回仅结束这条检查记录，不会改变连接和选路。',
                          'Back and refresh only read this check; they never run it again. Done and return closes this check record without changing the connection or routes.')),
                      Text(text('检查只说明本次连接、证书或指定内容的结果，不能代替应用任务的完成情况。',
                          'These results cover this connection, certificate or specified content, not completion of the app’s task.')),
                    ],
                  ),
                ),
                const SizedBox(height: 12),
                Text(_command!.isScoped
                    ? text(
                        '固定观察地址：${receipt?.facts.fixedDestinationIp.isNotEmpty == true ? receipt!.facts.fixedDestinationIp : '待原生回执确认'}；证书身份：${_command!.target.value}',
                        'Observed destination: ${receipt?.facts.fixedDestinationIp.isNotEmpty == true ? receipt!.facts.fixedDestinationIp : 'awaiting native receipt'}; certificate identity: ${_command!.target.value}')
                    : _command!.facts.fixedDestinationIp.isEmpty
                        ? text('解析方式：按各线路配置，目标地址可能不同。',
                            'Resolution: configured per path; destination addresses may differ.')
                        : text(
                            '固定目标：${_command!.facts.fixedDestinationIp}；证书身份：${_command!.target.value}',
                            'Fixed destination: ${_command!.facts.fixedDestinationIp}; certificate identity: ${_command!.target.value}')),
                const SizedBox(height: 12),
                SelectableText(
                    [
                      "${text('配置 ID', 'Profile ID')}: ${_command!.profileId}",
                      "${text('检查编号', 'Check ID')}: ${_command!.verificationId}",
                      "${text('运行归属代次', 'Runtime owner epoch')}: ${_command!.facts.ticket.source.ownerEpoch}",
                      "${text('路由摘要', 'Route digest')}: ${_command!.facts.ticket.routeSnapshotSha256}",
                    ].join('\n'),
                    style: typography.bodySmall?.copyWith(
                        color: colors.onSurfaceVariant,
                        fontFamily: 'monospace')),
                const SizedBox(height: 8),
                Text(
                  text(
                      '仅此目标的新验证连接。每条路径最多读取 128 KiB、写入 32 KiB；这些限制从适配器返回连接后开始，不包含代理握手开销。',
                      'Only new verification connections for this target. Per path: up to 128 KiB read and 32 KiB written after the adapter returns a connection; proxy-handshake overhead is excluded.'),
                  style: typography.bodySmall
                      ?.copyWith(color: colors.onSurfaceVariant),
                ),
              ])),
    ]);
  }

  Widget _checkStages(pb.RuntimeTargetVerificationResult result) {
    final theme = Theme.of(context);
    Widget stage(pb.RuntimeTargetVerificationLayer layer) {
      // An adapter can return a handle before the end-to-end connection
      // succeeds. Only explicitly verified stages receive a green check.
      final (icon, color) = switch (layer.outcome) {
        'verified' => (Icons.check_rounded, NetPilotTheme.healthy),
        'failed' => (Icons.error_outline_rounded, theme.colorScheme.error),
        _ => (Icons.info_outline_rounded, theme.colorScheme.onSurfaceVariant),
      };
      final label = switch ((layer.outcome, layer.failure)) {
        ('returned_connection', _) => text('已获取连接通道', 'Connection handle only'),
        ('unknown', 'timeout') => text('超时，待确认', 'Timed out, unconfirmed'),
        _ => _outcome(layer.outcome),
      };
      return Padding(
        padding: const EdgeInsets.symmetric(vertical: 9),
        child: Row(children: [
          Icon(icon, color: color, size: 19),
          const SizedBox(width: 9),
          Expanded(
              child:
                  Text(_layer(layer.name), style: theme.textTheme.titleSmall)),
          const SizedBox(width: 8),
          Flexible(
              child: Text(label,
                  textAlign: TextAlign.end,
                  style: theme.textTheme.bodyMedium?.copyWith(color: color))),
        ]),
      );
    }

    return ExperienceSection(
      radius: NetPilotRadii.hero,
      padding: const EdgeInsets.fromLTRB(16, 16, 16, 10),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        _sectionHeading(text('检查过程', 'Check stages')),
        const SizedBox(height: 8),
        for (final layer in result.layers) stage(layer),
      ]),
    );
  }

  Future<void> _reviewRepair() async {
    final receipt = _receipt;
    if (!_canReviewRepair || receipt == null) {
      return;
    }
    final operations = widget.targetOperations;
    setState(() {
      _openingRepair = true;
      _error = null;
    });
    try {
      if (_hasSavedCommand) {
        final reviewed = operations.snapshot;
        if (reviewed == null || !operations.canDismiss) return;
        await operations.dismissReviewed(reviewed);
      }
      if (mounted && widget.isCurrentOwner() && operations.canCreate) {
        Navigator.of(context).pop(
            TargetVerificationReceiptView(receipt.facts, command: _command));
      }
    } catch (_) {
      if (mounted) {
        setState(() {
          _error = text('验证记录尚未收妥，请重试。',
              'The verification record could not be settled. Retry.');
        });
      }
    } finally {
      if (mounted) {
        setState(() {
          _openingRepair = false;
        });
      }
    }
  }

  bool _isOriginalPath(pb.RuntimeTargetVerificationResult row) =>
      _command!.isScoped
          ? row.path != _command!.facts.scopedSelectedCandidateReference
          : row.path == _receipt?.facts.originalAdapter;

  String _routeName(pb.RuntimeTargetVerificationResult row) {
    if (!_command!.isScoped) return row.path;
    if (row.actualAdapter.isNotEmpty) return row.actualAdapter;
    final original = _receipt?.facts.originalAdapter;
    if (_isOriginalPath(row) && original?.isNotEmpty == true) return original!;
    return text('线路名称待确认', 'Path name unconfirmed');
  }

  Widget _comparisonFace(pb.RuntimeTargetVerificationResult row) {
    final conclusion = VerificationPathConclusion.from(row);
    return VerificationRouteLane(
      key: ValueKey(('route-face', row.path)),
      path: _routeName(row),
      role: _isOriginalPath(row)
          ? text('原线路', 'Original path')
          : text('备选线路', 'Alternative path'),
      status: conclusion.label(context),
      tone: conclusion.tone,
      recorded: row.actualChain.isNotEmpty,
      viaNode: verificationChainUsesNode(row.actualChain),
      actionLabel: text('查看线路依据', 'See path evidence'),
      onTap: () {
        _routeEvidenceController.expand();
        WidgetsBinding.instance.addPostFrameCallback((_) {
          final anchor = _routeEvidenceKey.currentContext;
          if (mounted && anchor != null) {
            unawaited(Scrollable.ensureVisible(anchor,
                duration: ExperienceMotion.transition(context), alignment: .1));
          }
        });
      },
    );
  }

  Widget _pathResult(pb.RuntimeTargetVerificationResult row,
          {bool showRoute = true}) =>
      VerificationPathResultCard(
          result: row,
          grouped: true,
          showRoute: showRoute,
          pathLabel: _routeName(row),
          pathRole: _command!.isScoped
              ? row.path == _command!.facts.scopedSelectedCandidateReference
                  ? text('对比路径', 'Comparison path')
                  : text('原规则', 'Original rule')
              : _command!.facts.useRulePaths
                  ? row.path == _receipt?.facts.originalAdapter
                      ? text('原规则', 'Original rule')
                      : text('对比路径', 'Comparison path')
                  : null,
          layerLabel: _layer,
          outcomeLabel: _outcome,
          reasonLabel: _reason);
  String _layer(String name) => switch (name) {
        'adapter' => _checkingQUIC
            ? text('UDP 通道', 'UDP association')
            : text('线路准备', 'Path connection'),
        'tls' => text('TLS 握手与证书', 'TLS handshake and certificate'),
        'http' => text('指定内容', 'Specified content'),
        'quic_handshake' => text('QUIC 握手', 'QUIC handshake'),
        'http3' => text('HTTP/3 内容', 'HTTP/3 content'),
        _ => text('检查', 'Check')
      };
  String _outcome(String value) => switch (value) {
        'returned_connection' => text('已获取连接通道', 'Connection object returned'),
        'returned_packet_connection' =>
          text('已获取数据报通道', 'Packet connection returned'),
        'verified' => text('本项通过', 'This check passed'),
        'failed' => text('本项失败', 'This check failed'),
        _ => text('尚未确认', 'Unconfirmed')
      };
  String _reason(String reason) => switch (reason) {
        'checks_finished' => text('各条路径的检查已结束。', 'The path checks have ended.'),
        'admitted' => text('正在等待检查结果。', 'Waiting for check results.'),
        'cleanup_pending' => text('已请求结束，但部分连接尚未完成清理。',
            'Completion was requested, but some connections have not finished cleanup.'),
        'candidate_not_authorized' => text('所选路径不在这个目标的当前许可范围内。请核对规则。',
            'A selected path is not authorized for this target. Check its routing rules.'),
        'authorization' => context.t.reroutingPermissionUnavailable,
        'conflicting_owner' => context.t.reroutingPermissionConflict,
        'source' || 'observation' => text('暂无可用的原线路记录。保持连接，在原应用重试后刷新备选线路。',
            'No current original-path observation is available. Retry the original app while connected, then reload choices.'),
        'rule_rejected' =>
          text('此目标被当前规则拒绝。', 'The current rules reject this target.'),
        'udp_unsupported' =>
          text('该出口不支持 UDP', 'This path does not support UDP'),
        'rule_context_unsupported' => text('当前检查无法安全判定这条规则或其所需上下文，请查看原规则与诊断。',
            'This check cannot safely evaluate the rule or its required context. Review the original rule and diagnostics.'),
        'certificate_invalid' => text('目标证书或名称校验失败。',
            'The target certificate or name failed validation.'),
        'contract_mismatch' => text('响应状态或内容与已知预期不一致。',
            'The response status or content differs from the known expectation.'),
        'context_changed' || 'source_changed' || 'source_revoked' => text(
            '连接、DNS 或规则范围已变化，请重新审阅后发起新验证。',
            'The connection, DNS, or routing context changed. Review it before a new check.'),
        'timeout' || 'deadline_elapsed' || 'route_snapshot_expired' => text(
            '本次时间范围已结束，不能据此认定目标永久不可用。',
            'The time window ended; this does not establish permanent unavailability.'),
        'cancelled_before_admission' =>
          text('验证在开始前已被取消。', 'Verification was cancelled before it started.'),
        'canceled' ||
        'cancelled' =>
          text('验证已取消。', 'Verification was cancelled.'),
        'rate_limited' || 'capacity_exhausted' => text('当前验证预算已用完，请稍后再试。',
            'The current verification budget is exhausted. Try again later.'),
        'transport_failed' => text('这一步未能完成网络交换。',
            'The network exchange did not complete at this step.'),
        'runtime_owner_unavailable' || 'profile_not_running' => text(
            '请先连接这个配置，再开始验证。',
            'Connect this configuration before verifying it.'),
        'route_snapshot_unavailable' => text(
            '暂无可用于检查的选路信息。请保持 VPN 连接，待选路信息更新后重试。',
            'No current route information is available for this check. Keep the VPN connected and retry after routing updates.'),
        'route_snapshot_ending' => text('选路信息的剩余有效期不足 15 秒。请稍后重试。',
            'The route information expires in less than 15 seconds. Try again shortly.'),
        'native_receipt_uncertain' || 'receipt_unavailable' => text(
            '没有取得可确认的原回执。可继续查询，不会自动重新验证。',
            'The original receipt is unconfirmed. Query again without automatically rerunning the check.'),
        _ => text('当前状态：$reason', 'Current status: $reason'),
      };
}
