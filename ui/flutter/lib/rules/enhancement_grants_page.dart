import 'dart:async';

import 'package:flutter/foundation.dart' show setEquals;
import 'package:flutter/material.dart';
import 'package:fixnum/fixnum.dart';
import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/control_v1_enhancement_grants.dart';
import '../bridge/control_v1_errors.dart';
import '../bridge/gen/netpilot/v1/common.pb.dart' as common;
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import '../bridge/models.dart';
import '../bridge/target_evidence_models.dart';
import '../bridge/target_operation_intent_models.dart';
import '../bridge/control_v1_enhancement_target_cache.dart';
import '../activity/target_operation_coordinator.dart';
import '../activity/target_operation_pending_card.dart';
import '../activity/target_evidence_presentation.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';
import '../design/technical_details.dart';
import 'daily_rule_draft.dart';
import 'ordinary_traffic_scope.dart';

part 'ordinary_traffic_setup_view.dart';
part 'daily_rule_selection.dart';
part 'ordinary_backup_picker.dart';
part 'restore_routing_view.dart';

String _grantEndpoint(BuildContext context, String host, int port,
    String protocol, String family) {
  final addressFamily = switch (family) {
    'any' => targetText(context, '任意地址族', 'Any IP family'),
    'ipv4' => 'IPv4',
    'ipv6' => 'IPv6',
    _ => family,
  };
  return '${formatHostPort(host, port)} · ${protocol.toUpperCase()} · $addressFamily';
}

// Only fixed Core grant paths can be disclosed as additional technical details.
// Values/descriptions and unrecognized field names never enter this display.
const _knownGrantTechnicalFieldPaths = <String>{
  'preview_enhancement_grant',
  'preview_enhancement_grant.expected_configuration_revision',
  'preview_enhancement_grant.expected_state_version',
  'preview_enhancement_grant.review.capacity',
  'preview_enhancement_grant.review.capture_clock',
  'preview_enhancement_grant.review.capture_expired',
  'preview_enhancement_grant.review.capture_publication',
  'preview_enhancement_grant.review.capture_shape',
  'preview_enhancement_grant.review.catalog',
  'preview_enhancement_grant.review.clock',
  'preview_enhancement_grant.review.configuration',
  'preview_enhancement_grant.review.group_binding',
  'preview_enhancement_grant.review.imported_pending',
  'preview_enhancement_grant.review.lease.capture_binding_validation_declined',
  'preview_enhancement_grant.review.lease.capture_validation_declined',
  'preview_enhancement_grant.review.lease.catalog_absent',
  'preview_enhancement_grant.review.lease.catalog_capture_changed',
  'preview_enhancement_grant.review.lease.catalog_publication_changed',
  'preview_enhancement_grant.review.lease.collection_changed',
  'preview_enhancement_grant.review.lease.configuration_changed',
  'preview_enhancement_grant.review.lease.configuration_lookup_declined',
  'preview_enhancement_grant.review.lease.context_after_source',
  'preview_enhancement_grant.review.lease.context_before_source',
  'preview_enhancement_grant.review.lease.enhancement_reader_absent',
  'preview_enhancement_grant.review.lease.grant_clock_rollback',
  'preview_enhancement_grant.review.lease.grant_state_absent',
  'preview_enhancement_grant.review.lease.group_binding_changed',
  'preview_enhancement_grant.review.lease.group_lookup_declined',
  'preview_enhancement_grant.review.lease.group_native_rule_present',
  'preview_enhancement_grant.review.lease.lineage_changed',
  'preview_enhancement_grant.review.lease.native_rule_changed',
  'preview_enhancement_grant.review.lease.other_group_binding_changed',
  'preview_enhancement_grant.review.lease.other_group_lookup_declined',
  'preview_enhancement_grant.review.lease.permissions_changed',
  'preview_enhancement_grant.review.lease.reader_absent',
  'preview_enhancement_grant.review.lease.retained_review_changed',
  'preview_enhancement_grant.review.lease.review_absent',
  'preview_enhancement_grant.review.lease.review_clock_rollback',
  'preview_enhancement_grant.review.lease.review_digest_changed',
  'preview_enhancement_grant.review.lease.review_time_invalid',
  'preview_enhancement_grant.review.lease.route_catalog_validation_declined',
  'preview_enhancement_grant.review.lease.rule_binding_changed',
  'preview_enhancement_grant.review.lease.rule_lookup_declined',
  'preview_enhancement_grant.review.lease.rule_native_rule_absent',
  'preview_enhancement_grant.review.lease.scope_changed',
  'preview_enhancement_grant.review.lease.scope_digest_changed',
  'preview_enhancement_grant.review.lease.scope_unsupported',
  'preview_enhancement_grant.review.lease.slot_changed',
  'preview_enhancement_grant.review.lease.target_capture_unexpected',
  'preview_enhancement_grant.review.lease.target_validation_declined',
  'preview_enhancement_grant.review.native_source',
  'preview_enhancement_grant.review.state_absent',
  'preview_enhancement_grant.review.state_version',
  'read_enhancement_grant_choices',
  'read_enhancement_grant_choices.catalog_admission.artifact',
  'read_enhancement_grant_choices.catalog_admission.configuration',
  'read_enhancement_grant_choices.catalog_admission.policy',
  'read_enhancement_grant_choices.catalog_admission.state_version',
  'read_enhancement_grant_choices.catalog_reference.artifact',
  'read_enhancement_grant_choices.catalog_reference.configuration',
  'read_enhancement_grant_choices.catalog_reference.owner',
  'read_enhancement_grant_choices.catalog_reference.source',
  'read_enhancement_grant_choices.catalog_reference.state_version',
  'read_enhancement_grant_choices.choices.capture_clock',
  'read_enhancement_grant_choices.choices.capture_expired',
  'read_enhancement_grant_choices.choices.capture_publication',
  'read_enhancement_grant_choices.choices.capture_shape',
  'read_enhancement_grant_choices.choices.catalog',
  'read_enhancement_grant_choices.choices.configuration',
  'read_enhancement_grant_choices.choices.group_binding',
  'read_enhancement_grant_choices.choices.native_source',
  'read_enhancement_grant_choices.choices.native_validation',
  'read_enhancement_grant_choices.choices.page_offset',
  'read_enhancement_grant_choices.choices.parent_validation',
  'read_enhancement_grant_choices.choices.state_version',
  'read_enhancement_grant_choices.expected_configuration_revision',
  'read_enhancement_grant_choices.expected_state_version',
};
final _grantTechnicalFieldShape =
    RegExp(r'^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$');
List<String> _grantTechnicalFields(Object error) {
  if (error is! NetPilotControlV1Exception) return const [];
  final fields = error.fieldViolations.keys
      .where((field) =>
          field.length <= 128 &&
          _grantTechnicalFieldShape.hasMatch(field) &&
          _knownGrantTechnicalFieldPaths.contains(field))
      .toList()
    ..sort();
  return fields.take(4).toList(growable: false);
}

/// Synchronous identity of the already-observed source. This is only a UI
/// invalidation fence; Core still validates the exact reviewed CAS on send.
/// Telemetry generations and revisions of the same Host session are excluded.
final class EnhancementGrantAuthorityToken {
  const EnhancementGrantAuthorityToken._(this._profileContent, this._source);

  final String _profileContent;
  final (String, String, String, String, int, String, String) _source;

  static EnhancementGrantAuthorityToken? fromSnapshot({
    required String? profileId,
    required String? profileContentSha256,
    required RuntimeConfigView? config,
    required TunnelStatusView tunnel,
    bool authorityReady = true,
    bool stopInProgress = false,
  }) {
    final source = _sourceIdentity(config, tunnel);
    if (!authorityReady ||
        stopInProgress ||
        profileId == null ||
        profileContentSha256 == null ||
        profileContentSha256.isEmpty ||
        source == null ||
        source.$1 != profileId) {
      return null;
    }
    return EnhancementGrantAuthorityToken._(profileContentSha256, source);
  }

  static (String, String, String, String, int, String, String)? _sourceIdentity(
      RuntimeConfigView? config, TunnelStatusView tunnel) {
    final lifecycle = tunnel.lifecycle;
    final session = lifecycle.sessionCursor;
    final authority = tunnel.runtime.monitor?.routeAuthoritySource;
    if (config == null ||
        config.profileId.isEmpty ||
        config.configurationRevision.isEmpty ||
        lifecycle.state != TunnelLifecycleStateView.running ||
        lifecycle.profileId != config.profileId ||
        session == null ||
        authority == null ||
        authority.profileId != config.profileId ||
        authority.ownerEpoch.isEmpty ||
        authority.artifactSha256.isEmpty) {
      return null;
    }
    return (
      config.profileId,
      config.stateVersion.lineage,
      config.configurationRevision,
      session.opaqueId,
      session.generation,
      authority.ownerEpoch,
      authority.artifactSha256
    );
  }

  bool matchesSource(RuntimeConfigView config, TunnelStatusView tunnel) =>
      _source == _sourceIdentity(config, tunnel);

  @override
  bool operator ==(Object other) =>
      other is EnhancementGrantAuthorityToken &&
      _profileContent == other._profileContent &&
      _source == other._source;

  @override
  int get hashCode => Object.hash(_profileContent, _source);
}

/// An already-read disclosure, not a new assertion about the backend. Reopening
/// keeps its exact evidence and deadline; Confirm still validates the Core lease.
final class _GrantReviewSnapshot {
  const _GrantReviewSnapshot({
    required this.review,
    required this.draft,
    required this.binding,
    required this.authority,
    required this.authorityRevision,
    required this.draftRevision,
    required this.owner,
    required this.readAtUnixMs,
  });

  final pb.EnhancementGrantReview review;
  final pb.PreviewEnhancementGrantRequest draft;
  final Object? binding;
  final EnhancementGrantAuthorityToken? authority;
  final int authorityRevision;
  final int draftRevision;
  final (String, String, String)? owner;
  final int readAtUnixMs;
}

/// The original rule/group journey: read choices, review exact permissions,
/// explicitly confirm, then read desired and native context independently.
class EnhancementGrantsPage extends StatefulWidget {
  const EnhancementGrantsPage(
      {required this.client,
      required this.profileId,
      required this.profileName,
      required this.loadSource,
      required this.isCurrent,
      required this.operations,
      this.initialTarget,
      this.targetOnly = false,
      this.restoreGrantSha256,
      this.ordinaryTraffic = false,
      this.onOrdinarySetupFinished,
      this.suggestedRule,
      this.openAdvanced,
      this.authority,
      this.authorityToken,
      this.connectionControlsBuilder,
      this.nowMs,
      super.key})
      : assert(!ordinaryTraffic || initialTarget == null),
        assert(!targetOnly || initialTarget != null),
        assert(restoreGrantSha256 == null || !targetOnly && !ordinaryTraffic),
        assert(onOrdinarySetupFinished == null || ordinaryTraffic);
  final bool ordinaryTraffic;
  final VoidCallback? onOrdinarySetupFinished;
  final bool targetOnly;
  final String? restoreGrantSha256;
  final DailyRuleHint? suggestedRule;
  final Future<void> Function()? openAdvanced;
  final EnhancementGrantClientPort client;
  final String profileId;
  final String profileName;
  final Future<({RuntimeConfigView config, TunnelStatusView tunnel})> Function()
      loadSource;
  final bool Function() isCurrent;
  final TargetOperationCoordinator operations;
  final TargetIdentityView? initialTarget;
  final Listenable? authority;

  /// Reads controller memory only. A null token means authority is unknown.
  final EnhancementGrantAuthorityToken? Function()? authorityToken;
  final ConnectionControlsBuilder? connectionControlsBuilder;
  final int Function()? nowMs;
  @override
  State<EnhancementGrantsPage> createState() => _EnhancementGrantsPageState();
}

class _EnhancementGrantsPageState extends State<EnhancementGrantsPage> {
  final _editorScrollController = ScrollController();
  final _savedPermissionsKey = GlobalKey();
  final _withinPermissionFocus = FocusNode();
  pb.ReadEnhancementGrantsResponse? _desired;
  pb.ReadEnhancementGrantChoicesResponse? _choices;
  pb.EnhancementGrantReview? _review;
  TunnelStatusView? _tunnel;
  pb.EnhancementGrantTargetChoice? _selectedTarget;
  pb.ReadEnhancementGrantChoicesResponse? _groups;
  final _otherGroups = <String>{};
  final _draftOtherGroups = <String>{};
  _GrantActivity? _activity;
  bool get _busy => _activity != null;
  common.MutationRef? _submittedGrant;
  bool _within = false, _proxyToDirect = false, _directToProxy = false;
  bool _activeProbe = false, _hedge = false;
  String? _error;
  Object? _errorCause;
  String? _selectedGroup;
  int? _selectedRule;
  bool _ordinaryCatalogRead = false;
  DailyRuleDraft? _dailyDraft;
  List<pb.EnhancementGrantRuleChoice> _dailyRules = const [];
  _DailyRuleCatalog? _dailyRuleCatalog;
  bool _ordinaryPaused = false;
  bool _readOnConnect = false;
  bool _rules = false;
  bool _targets = false;
  int _readEpoch = 0;
  int? _lastSourceReadUnixMs;
  _GrantInvalidation? _invalidation;
  bool get _snapshotStale => _invalidation != null;
  Timer? _deadlineTimer;
  StateSetter? _reviewSheetSetState;
  String? _draftScopeLabel;
  String? _outcome;
  bool _reviewSheetOpen = false;
  _GrantReviewSnapshot? _reviewSnapshot;
  bool _outcomeSucceeded = false;
  bool _ordinarySetupSaved = false;
  int _authorityRevision = 0;
  int _draftRevision = 0;
  EnhancementGrantAuthorityToken? _lastObservedAuthority;
  EnhancementGrantAuthorityToken? _sourceAuthority;
  int get _nowMs =>
      widget.nowMs?.call() ?? DateTime.now().millisecondsSinceEpoch;
  bool get _current => mounted && widget.isCurrent();
  bool get _sourceCurrent =>
      _current &&
      (widget.authorityToken == null ||
          _sourceAuthority != null &&
              widget.authorityToken!() == _sourceAuthority);
  bool get _pending =>
      widget.operations.pending != null ||
      widget.operations.storageError != null;
  // Editing and the Core's read-only review do not use the single mutation
  // slot. Keep an older operation intact without making it block disclosure.
  // An unknown/failed slot read still fails closed; saving remains serialized.
  bool get _mayRead =>
      widget.operations.initialized &&
      !widget.operations.busy &&
      widget.operations.storageError == null &&
      widget.operations.snapshot != null &&
      widget.operations.store != null;
  bool get _mayReview => widget.operations.canCreate && !_pending;
  pb.EnhancementGrantSlot? get _restorableSlot {
    final grant = widget.restoreGrantSha256;
    final desired = _desired;
    if (grant == null ||
        desired == null ||
        desired.profileId != widget.profileId ||
        !_sourceCurrent ||
        _snapshotStale) {
      return null;
    }
    return desired.slots
        .where((slot) =>
            slot.desiredState == 'active' &&
            slot.record.identitySha256 == grant &&
            slot.record.source.configurationRevision ==
                desired.configurationRevision &&
            (slot.record.expiresAtUnixMs.toInt() == 0 ||
                slot.record.expiresAtUnixMs.toInt() > _nowMs))
        .singleOrNull;
  }

  bool get _hasScope => widget.targetOnly
      ? _selectedTarget?.target == enhancementCacheTarget(widget.initialTarget!)
      : _selectedGroup != null ||
          _selectedRule != null ||
          _selectedTarget != null;
  bool get _hasPermission =>
      _within ||
      _proxyToDirect ||
      _directToProxy ||
      _otherGroups.isNotEmpty ||
      _activeProbe ||
      _hedge;

  bool get _hasOriginalGroup => _selectedTarget?.rule.adapterIsGroup != false;

  _GrantPreset? get _selectedPreset {
    if (!_hasPermission) return null;
    if (!_within ||
        _proxyToDirect ||
        _directToProxy ||
        _otherGroups.isNotEmpty ||
        _draftOtherGroups.isNotEmpty ||
        _activeProbe != _hedge) {
      return _GrantPreset.custom;
    }
    return _activeProbe ? _GrantPreset.boost : _GrantPreset.safe;
  }

  Iterable<pb.EnhancementGrantTargetChoice> _targetChoices(
      pb.ReadEnhancementGrantChoicesResponse? choices) {
    final rows = choices?.targets ?? const <pb.EnhancementGrantTargetChoice>[];
    if (!widget.targetOnly) return rows;
    final target = enhancementCacheTarget(widget.initialTarget!);
    return rows.where((row) => row.hasTarget() && row.target == target);
  }

  bool _canSelectTargetChoice(pb.EnhancementGrantTargetChoice row) =>
      _choices?.targetReviewSupported == true &&
      row.hasRule() &&
      row.validUntilUnixMs.toInt() > _nowMs &&
      row.rule.descriptorKnown &&
      !row.rule.disabled &&
      row.rule.disposition == 'route';

  bool _isExactSavedSlot(pb.EnhancementGrantSlot slot) {
    final target = widget.initialTarget;
    if (target == null ||
        slot.profileId != widget.profileId ||
        !slot.hasRecord() ||
        !slot.record.scope.hasTarget()) {
      return false;
    }
    final saved = slot.record.scope.target;
    return saved.kind == target.kind &&
        saved.value == target.value &&
        saved.port == target.port &&
        saved.protocol == target.protocol &&
        saved.family == target.family;
  }

  @override
  void initState() {
    super.initState();
    _targets = widget.initialTarget != null;
    _rules = widget.ordinaryTraffic;
    _lastObservedAuthority = widget.authorityToken?.call();
    widget.operations.addListener(_operationChanged);
    widget.authority?.addListener(_authorityChanged);
    _load();
  }

  @override
  void dispose() {
    _readEpoch++;
    _deadlineTimer?.cancel();
    _editorScrollController.dispose();
    _withinPermissionFocus.dispose();
    widget.operations.removeListener(_operationChanged);
    widget.authority?.removeListener(_authorityChanged);
    super.dispose();
  }

  @override
  void didUpdateWidget(covariant EnhancementGrantsPage oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.authority != widget.authority) {
      oldWidget.authority?.removeListener(_authorityChanged);
      widget.authority?.addListener(_authorityChanged);
    }
    if (oldWidget.operations != widget.operations) {
      oldWidget.operations.removeListener(_operationChanged);
      widget.operations.addListener(_operationChanged);
    }
    final ownerChanged = oldWidget.profileId != widget.profileId ||
        oldWidget.initialTarget != widget.initialTarget ||
        oldWidget.restoreGrantSha256 != widget.restoreGrantSha256 ||
        oldWidget.operations != widget.operations;
    if (ownerChanged) {
      _submittedGrant = null;
      _outcome = null;
      _outcomeSucceeded = false;
      _error = null;
      _errorCause = null;
      _desired = null;
    }
    final authorityChanged = _observeAuthority();
    if (!widget.isCurrent() || authorityChanged || ownerChanged) {
      _rememberScopeDraft();
      _deadlineTimer?.cancel();
      _invalidation = _GrantInvalidation.configuration;
      _sourceAuthority = null;
      _review = null;
      _choices = null;
      _groups = null;
      _selectedGroup = null;
      _selectedRule = null;
      _selectedTarget = null;
      if (ownerChanged) {
        _draftScopeLabel = null;
      }
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) _updateReviewSheet();
      });
    }
  }

  void _operationChanged() {
    if (mounted) setState(() {});
    _updateReviewSheet();
  }

  void _updateReviewSheet() {
    if (mounted) _reviewSheetSetState?.call(() {});
  }

  void _rememberScopeDraft() {
    final target = _selectedTarget;
    final rule = _choices?.rules
        .where((r) => r.bindingOrdinal == _selectedRule)
        .firstOrNull;
    _draftScopeLabel = target != null
        ? '${formatHostPort(target.target.value, target.target.port)} · ${targetMatchedRuleTitle(context, target.rule.kind, target.rule.value)}'
        : rule != null
            ? '${targetMatchedRuleTitle(context, rule.kind, rule.value)} → ${rule.originalAdapter}'
            : _selectedGroup ?? _draftScopeLabel;
    _clearOtherGroupSelection();
  }

  void _clearOtherGroupSelection() {
    // Names preserve the user's intent only. They are never rebound to new
    // descriptors or used by Preview without another explicit checkbox action.
    _draftOtherGroups.addAll(_otherGroups);
    _otherGroups.clear();
  }

  bool _mayChooseOtherGroup(String name) =>
      _otherGroups.contains(name) ||
      _draftOtherGroups.contains(name) ||
      _otherGroups.length + _draftOtherGroups.length < 16;

  void _authorityChanged() {
    if (!mounted) return;
    final previous = _lastObservedAuthority;
    final changed = _observeAuthority();
    if (!widget.isCurrent() || changed) {
      _invalidateSnapshot(reason: _GrantInvalidation.configuration);
    }
    if (widget.ordinaryTraffic &&
        changed &&
        previous == null &&
        _lastObservedAuthority != null &&
        _current) {
      _readOnConnect = true;
      _readOrdinaryAfterConnect();
    }
  }

  void _readOrdinaryAfterConnect() {
    if (!_readOnConnect || _busy || !_current) return;
    _readOnConnect = false;
    scheduleMicrotask(() {
      if (_current && !_busy && _lastObservedAuthority != null) {
        unawaited(_load());
      }
    });
  }

  bool _observeAuthority() {
    if (widget.authorityToken == null) return false;
    final current = widget.authorityToken!();
    if (current == _lastObservedAuthority) return false;
    _lastObservedAuthority = current;
    _authorityRevision++;
    return true;
  }

  bool get _deadlineElapsed {
    final actual = _tunnel?.runtime.monitor?.scopedEnhancement;
    final sourceRead = _lastSourceReadUnixMs;
    // A declaration already stale when read cannot attest Current, but fresh
    // choices can still support an explicit new review. A deadline that elapses
    // while this page holds the snapshot invalidates that page's choices.
    return actual?.installed == true &&
            sourceRead != null &&
            actual!.validUntilUnixMs > sourceRead &&
            actual.validUntilUnixMs <= _nowMs ||
        _review != null && _review!.validUntilUnixMs.toInt() <= _nowMs ||
        _selectedTarget != null &&
            _selectedTarget!.validUntilUnixMs.toInt() <= _nowMs;
  }

  void _invalidateSnapshot({_GrantInvalidation? reason}) {
    final invalidation = reason ??
        (!_current || !_deadlineElapsed
            ? _GrantInvalidation.configuration
            : _GrantInvalidation.expired);
    _rememberScopeDraft();
    _deadlineTimer?.cancel();
    _deadlineTimer = null;
    if (!mounted) return;
    setState(() {
      _invalidation = invalidation;
      _sourceAuthority = null;
      _review = null;
      _choices = null;
      _selectedGroup = null;
      _selectedRule = null;
      _selectedTarget = null;
      _groups = null;
    });
    _updateReviewSheet();
  }

  void _scheduleDeadline() {
    _deadlineTimer?.cancel();
    _deadlineTimer = null;
    if (!mounted || _snapshotStale) return;
    final actual = _tunnel?.runtime.monitor?.scopedEnhancement;
    final sourceRead = _lastSourceReadUnixMs;
    final deadlines = <int>[
      if (actual?.installed == true &&
          sourceRead != null &&
          actual!.validUntilUnixMs > sourceRead)
        actual.validUntilUnixMs,
      if (_review != null) _review!.validUntilUnixMs.toInt(),
      if (_selectedTarget != null) _selectedTarget!.validUntilUnixMs.toInt(),
    ]..sort();
    if (deadlines.isEmpty) return;
    // One timer only, bounded to five minutes per wake. It never reads the
    // network, refreshes authority, probes or submits an operation.
    final delay = (deadlines.first - _nowMs).clamp(0, 300000);
    _deadlineTimer = Timer(Duration(milliseconds: delay), () {
      _deadlineTimer = null;
      if (!mounted) return;
      if (!_current || _deadlineElapsed) {
        _invalidateSnapshot();
      } else {
        _scheduleDeadline();
      }
    });
  }

  Future<void> _load({int offset = 0}) async {
    if (_busy) return;
    _observeAuthority();
    var prepareOrdinary = false;
    final previousChoices = _choices;
    final epoch = ++_readEpoch;
    final authorityRevision = _authorityRevision;
    final authorityAtRead = widget.authorityToken?.call();
    bool sourceUnchanged() =>
        widget.authorityToken == null ||
        authorityAtRead != null &&
            authorityRevision == _authorityRevision &&
            widget.authorityToken!() == authorityAtRead;
    _rememberScopeDraft();
    setState(() {
      _activity = _GrantActivity.loading;
      if (widget.ordinaryTraffic) {
        _ordinaryCatalogRead = false;
        _desired = null;
        _directToProxy = _proxyToDirect = false;
        _otherGroups.clear();
      }
      // A failed source refresh must not leave the previous review actionable.
      // Core still enforces its CAS, but the page also requires a fresh review.
      _review = null;
      _choices = null;
      _selectedGroup = null;
      _selectedRule = null;
      _selectedTarget = null;
      _groups = null;
      _error = null;
    });
    _updateReviewSheet();
    try {
      final desired = await widget.client.read(widget.profileId);
      if (!_current || epoch != _readEpoch) return;
      setState(() {
        _desired = desired;
      });
      if (!sourceUnchanged()) {
        _invalidateSnapshot();
        return;
      }
      var source = await widget.loadSource();
      var sourceReadUnixMs = _nowMs;
      pb.ReadEnhancementGrantChoicesResponse? choices;
      List<pb.EnhancementGrantRuleChoice> dailyRules = const [];
      // One read-only retry can absorb a telemetry generation advancing between
      // reads. Each attempt re-reads the actual Core/Host source; it never
      // retries Preview/Confirm or reconstructs consent from an old review.
      for (var attempt = 0; attempt < 2; attempt++) {
        if (!_current || epoch != _readEpoch) return;
        if (!sourceUnchanged()) {
          _invalidateSnapshot();
          return;
        }
        if (source.config.profileId != widget.profileId) {
          throw StateError(
              'Configuration changed; return to the original configuration');
        }
        if (widget.restoreGrantSha256 != null) break;
        final authority = source.tunnel.runtime.monitor?.routeAuthoritySource;
        if (!(authority != null &&
            authority.profileId == widget.profileId &&
            source.tunnel.lifecycle.state ==
                TunnelLifecycleStateView.running)) {
          break;
        }
        try {
          final request = pb.ReadEnhancementGrantChoicesRequest(
              profileId: widget.profileId,
              expectedStateVersion: common.StateVersion(
                  lineage: source.config.stateVersion.lineage,
                  generation: Int64(source.config.stateVersion.generation)),
              expectedConfigurationRevision:
                  source.config.configurationRevision,
              expectedArtifactSha256: authority.artifactSha256,
              expectedOwnerEpoch: authority.ownerEpoch,
              kind: _targets
                  ? pb.EnhancementGrantChoiceKind
                      .ENHANCEMENT_GRANT_CHOICE_KIND_TARGET
                  : _rules
                      ? pb.EnhancementGrantChoiceKind
                          .ENHANCEMENT_GRANT_CHOICE_KIND_RULE
                      : pb.EnhancementGrantChoiceKind
                          .ENHANCEMENT_GRANT_CHOICE_KIND_GROUP,
              offset: offset,
              limit: 32,
              target: _targets && widget.initialTarget != null
                  ? enhancementCacheTarget(widget.initialTarget!)
                  : null,
              expectedChoicesRevision: _targets && offset > 0
                  ? previousChoices?.choicesRevision
                  : null);
          choices = widget.ordinaryTraffic
              ? await ordinaryTrafficRulePage(widget.client, request,
                  () => _current && epoch == _readEpoch && sourceUnchanged(),
                  onRules: (rows) => dailyRules = rows)
              : await widget.client.choices(request);
          break;
        } on NetPilotControlV1Exception catch (e) {
          if (attempt != 0 ||
              !{
                common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
                common.ErrorCode.ERROR_CODE_CONFLICT,
                common.ErrorCode.ERROR_CODE_UNAVAILABLE
              }.contains(e.code)) {
            rethrow;
          }
          if (!sourceUnchanged()) {
            _invalidateSnapshot();
            return;
          }
          source = await widget.loadSource();
          sourceReadUnixMs = _nowMs;
        }
      }
      if (!_current || epoch != _readEpoch) return;
      if (!sourceUnchanged()) {
        _invalidateSnapshot();
        return;
      }
      pb.ReadEnhancementGrantChoicesResponse? groups;
      if (choices != null) {
        if (!_targets && !_rules) {
          groups = choices;
        } else if (!widget.ordinaryTraffic ||
            _ordinaryChoice(choices)?.originalAdapter == 'DIRECT') {
          final authority = source.tunnel.runtime.monitor?.routeAuthoritySource;
          if (authority != null) {
            final groupRequest = pb.ReadEnhancementGrantChoicesRequest(
                profileId: widget.profileId,
                expectedStateVersion: choices.sourceStateVersion,
                expectedConfigurationRevision: choices.configurationRevision,
                expectedArtifactSha256: authority.artifactSha256,
                expectedOwnerEpoch: authority.ownerEpoch,
                kind: pb.EnhancementGrantChoiceKind
                    .ENHANCEMENT_GRANT_CHOICE_KIND_GROUP,
                limit: 128);
            groups = widget.ordinaryTraffic
                ? await ordinaryTrafficGroups(
                    widget.client,
                    groupRequest,
                    choices.catalogIdentitySha256,
                    () => _current && epoch == _readEpoch && sourceUnchanged())
                : await widget.client.choices(groupRequest);
          }
        }
      }
      if (!_current || epoch != _readEpoch) return;
      if (!sourceUnchanged() ||
          (widget.ordinaryTraffic &&
              choices != null &&
              (desired.configurationRevision != choices.configurationRevision ||
                  (groups != null &&
                      (groups.sourceStateVersion !=
                              choices.sourceStateVersion ||
                          groups.catalogIdentitySha256 !=
                              choices.catalogIdentitySha256))))) {
        _invalidateSnapshot();
        return;
      }
      setState(() {
        _desired = desired;
        _tunnel = source.tunnel;
        _lastSourceReadUnixMs = sourceReadUnixMs;
        final currentAuthority = widget.authorityToken?.call();
        final usable = (widget.authorityToken == null ||
                authorityRevision == _authorityRevision &&
                    authorityAtRead != null &&
                    currentAuthority == authorityAtRead &&
                    currentAuthority?.matchesSource(
                            source.config, source.tunnel) ==
                        true) &&
            (widget.restoreGrantSha256 == null ||
                desired.configurationRevision ==
                    source.config.configurationRevision);
        _invalidation = usable ? null : _GrantInvalidation.configuration;
        _sourceAuthority = usable ? currentAuthority : null;
        _choices = usable ? choices : null;
        _groups = usable ? groups : null;
        _review = null;
        _selectedGroup = null;
        _selectedRule = null;
        _selectedTarget = null;
        // Prefill only an unambiguous actual rule match. Permissions and the
        // review still require action, and a changed match must be selected
        // explicitly when carrying forward any entered permission.
        if (widget.targetOnly &&
            offset == 0 &&
            !_hasPermission &&
            _choices?.targetReviewSupported == true &&
            _choices!.totalChoices == 1) {
          final choice = _targetChoices(_choices).singleOrNull;
          if (choice != null && _canSelectTargetChoice(choice)) {
            _selectedTarget = choice;
          }
        }
        if (widget.ordinaryTraffic) {
          _dailyRules = usable ? dailyRules : const [];
          _ordinaryCatalogRead = usable &&
              source.tunnel.lifecycle.state ==
                  TunnelLifecycleStateView.running &&
              source.tunnel.runtime.monitor?.routeAuthoritySource?.profileId ==
                  widget.profileId;
          _ordinaryPaused =
              source.config.adaptiveRoutingPolicy?.optimizationEnabled ==
                      false ||
                  source.config.routingPolicy?.dynamicRulesEnabled == false;
          final rule = _ordinaryChoice(_choices);
          if (rule != null &&
              desired.configurationRevision == choices!.configurationRevision &&
              desired.profileId == widget.profileId &&
              ordinaryTrafficSlots(desired).isEmpty &&
              !_ordinaryPaused) {
            _selectedRule = rule.bindingOrdinal;
            if (rule.originalAdapter == 'DIRECT') {
              final candidates = _ordinaryGroupNames;
              if (candidates.length == 1 &&
                  groups?.nextOffset == groups?.totalChoices) {
                _otherGroups.add(candidates.single);
                _directToProxy = true;
              }
            } else {
              _proxyToDirect = true;
            }
            prepareOrdinary = _hasPermission &&
                _mayReview &&
                !_usesDailyRuleSelection(rule,
                    hasOptions:
                        dailyRules.any((r) => selectableDailyRule(r, rule)),
                    hasDefaultPermissions: false);
          }
        }
        _error = null;
      });
      _scheduleDeadline();
    } catch (e) {
      if (mounted && epoch == _readEpoch) {
        setState(() {
          _error = _readFailureMessage(e, preview: false);
          _errorCause = e;
        });
      }
    } finally {
      if (mounted && epoch == _readEpoch) setState(() => _activity = null);
      _updateReviewSheet();
      if (mounted && widget.ordinaryTraffic) _readOrdinaryAfterConnect();
    }
    if (prepareOrdinary && _current && epoch == _readEpoch) await _preview();
  }

  void _changePermission(VoidCallback change) {
    setState(() {
      change();
      _retireEditedReview();
    });
    _scheduleDeadline();
  }

  void _selectPreset(_GrantPreset preset) {
    if (preset == _GrantPreset.custom) {
      _withinPermissionFocus.requestFocus();
      if (_withinPermissionFocus.context case final permission?) {
        Scrollable.ensureVisible(
          permission,
          duration: ExperienceMotion.transition(context),
          curve: ExperienceMotion.curve,
        );
      }
      return;
    }
    if (!_hasOriginalGroup) return;
    _changePermission(() {
      _within = true;
      _otherGroups.clear();
      _draftOtherGroups.clear();
      _proxyToDirect = false;
      _directToProxy = false;
      _activeProbe = preset == _GrantPreset.boost;
      _hedge = _activeProbe;
    });
  }

  void _retireEditedReview() {
    _draftRevision++;
    _review = null;
    _reviewSnapshot = null;
  }

  pb.PreviewEnhancementGrantRequest _previewDraft(
          pb.ReadEnhancementGrantChoicesResponse choices) =>
      pb.PreviewEnhancementGrantRequest(
          profileId: widget.profileId,
          expectedStateVersion: choices.sourceStateVersion.deepCopy(),
          expectedConfigurationRevision: choices.configurationRevision,
          catalogIdentitySha256: choices.catalogIdentitySha256,
          group: _selectedGroup == null
              ? null
              : pb.EnhancementGrantGroupReference(groupName: _selectedGroup),
          rule: _selectedRule == null
              ? null
              : pb.EnhancementGrantRuleReference(bindingOrdinal: _selectedRule),
          target: _selectedTarget == null
              ? null
              : pb.EnhancementGrantTargetReference(
                  observationRef: _selectedTarget!.observationRef,
                  target: _selectedTarget!.target.deepCopy()),
          permissions: pb.EnhancementGrantPermissionIntent(
              withinOriginalGroup: _within,
              directToProxy: _directToProxy,
              proxyToDirect: _proxyToDirect,
              otherGroupNames: _otherGroups.toList()..sort(),
              activeProbe: _activeProbe,
              hedge: _hedge));

  (String, String, String)? get _knownOwner {
    final owner = _tunnel?.runtime.monitor?.routeAuthoritySource;
    return owner == null
        ? null
        : (owner.profileId, owner.ownerEpoch, owner.artifactSha256);
  }

  Object? _knownSelectedBinding(pb.PreviewEnhancementGrantRequest draft) {
    final choices = _choices;
    if (choices == null) return null;
    final proof = pb.ReadEnhancementGrantChoicesResponse(kind: choices.kind);
    if (draft.hasGroup()) {
      final rows = choices.groups
          .where((row) => row.name == draft.group.groupName)
          .toList();
      if (rows.length != 1) return null;
      proof.groups.add(rows.single.deepCopy());
    } else if (draft.hasRule()) {
      final rows = choices.rules
          .where((row) => row.bindingOrdinal == draft.rule.bindingOrdinal)
          .toList();
      if (rows.length != 1) return null;
      proof.rules.add(rows.single.deepCopy());
    } else {
      final rows = choices.targets
          .where((row) =>
              row.observationRef == draft.target.observationRef &&
              row.target == draft.target.target)
          .toList();
      if (rows.length != 1) return null;
      proof.targets.add(rows.single.deepCopy());
    }
    // Names alone cannot attest an explicitly selected other group's dynamic
    // descriptor. Keep each already-read descriptor in the same frozen proof.
    for (final name in draft.permissions.otherGroupNames) {
      final rows = _groups?.groups.where((row) => row.name == name).toList();
      if (rows == null || rows.length != 1) return null;
      proof.groups.add(rows.single.deepCopy());
    }
    return proof..freeze();
  }

  bool _sameDraftInputs(pb.PreviewEnhancementGrantRequest original,
      pb.PreviewEnhancementGrantRequest draft) {
    // A harmless global generation can advance after issuance. This comparison
    // is disclosure-only; no outgoing Core request CAS is changed or weakened.
    return original.profileId == draft.profileId &&
        original.expectedStateVersion.lineage ==
            draft.expectedStateVersion.lineage &&
        original.expectedConfigurationRevision ==
            draft.expectedConfigurationRevision &&
        original.catalogIdentitySha256 == draft.catalogIdentitySha256 &&
        original.hasGroup() == draft.hasGroup() &&
        original.hasRule() == draft.hasRule() &&
        original.hasTarget() == draft.hasTarget() &&
        (!draft.hasGroup() || original.group == draft.group) &&
        (!draft.hasRule() || original.rule == draft.rule) &&
        (!draft.hasTarget() || original.target == draft.target) &&
        original.permissions == draft.permissions;
  }

  bool _sameKnownReviewDraft(_GrantReviewSnapshot snapshot,
          pb.PreviewEnhancementGrantRequest draft) =>
      snapshot.authorityRevision == _authorityRevision &&
      snapshot.draftRevision == _draftRevision &&
      snapshot.authority == _sourceAuthority &&
      snapshot.owner != null &&
      snapshot.owner == _knownOwner &&
      _sameDraftInputs(snapshot.draft, draft) &&
      snapshot.binding != null &&
      snapshot.binding == _knownSelectedBinding(draft);

  Future<void> _preview() async {
    if (_busy ||
        !_sourceCurrent ||
        !_mayRead ||
        _snapshotStale ||
        _choices == null ||
        !_hasPermission ||
        !_hasScope) {
      return;
    }
    if (_deadlineElapsed) {
      _invalidateSnapshot();
      return;
    }
    final c = _choices!;
    final request = _previewDraft(c)..freeze();
    final draftRevision = _draftRevision;
    final bindingAtSend = _knownSelectedBinding(request);
    final retained = _reviewSnapshot;
    if (_review != null &&
        retained != null &&
        identical(_review, retained.review)) {
      if (_sameKnownReviewDraft(retained, request)) {
        if (widget.ordinaryTraffic) return;
        // Back did not edit the draft. Show the same immutable snapshot without
        // refreshing its source, obtaining another lease or renewing its expiry.
        await _showReview(retained.review);
      } else {
        _invalidateSnapshot();
      }
      return;
    }
    setState(() {
      _activity = _GrantActivity.previewing;
      _error = null;
      _review = null;
      _reviewSnapshot = null;
      _outcome = null;
      _outcomeSucceeded = false;
    });
    try {
      final originalAuthorityRevision = _authorityRevision;
      final originalAuthority = _sourceAuthority;
      final originalOwner = _tunnel?.runtime.monitor?.routeAuthoritySource;
      var reviewedRequest = request;
      var reviewedBinding = bindingAtSend;
      late final pb.EnhancementGrantReview review;
      try {
        review = await widget.client.preview(request);
      } on NetPilotControlV1Exception catch (error) {
        // Preview is read-only. A newer telemetry generation may justify one
        // fresh read and preview of the SAME selected binding and permissions.
        // Never retry Confirm, unknown transport outcomes or unchanged state.
        if (error.code != common.ErrorCode.ERROR_CODE_CONFLICT ||
            error.origin != common.ErrorOrigin.ERROR_ORIGIN_CORE ||
            // Other-group dynamic descriptors are not rebound implicitly.
            // Keep the selected permissions/draft and require explicit refresh.
            request.permissions.otherGroupNames.isNotEmpty) {
          rethrow;
        }
        if (_draftRevision != draftRevision ||
            _choices == null ||
            !_sameDraftInputs(request, _previewDraft(_choices!)) ||
            bindingAtSend != _knownSelectedBinding(request)) {
          return;
        }
        final source = await widget.loadSource();
        final sourceReadUnixMs = _nowMs;
        if (!_sourceCurrent ||
            _snapshotStale ||
            _deadlineElapsed ||
            _authorityRevision != originalAuthorityRevision) {
          if (_current) _invalidateSnapshot();
          return;
        }
        final owner = source.tunnel.runtime.monitor?.routeAuthoritySource;
        if (source.config.profileId != widget.profileId ||
            source.config.configurationRevision != c.configurationRevision ||
            source.config.stateVersion.lineage !=
                c.sourceStateVersion.lineage ||
            source.tunnel.lifecycle.state != TunnelLifecycleStateView.running ||
            source.tunnel.lifecycle.profileId != widget.profileId ||
            originalOwner == null ||
            owner == null ||
            owner.profileId != originalOwner.profileId ||
            owner.ownerEpoch != originalOwner.ownerEpoch ||
            owner.artifactSha256 != originalOwner.artifactSha256 ||
            originalAuthority != null &&
                !originalAuthority.matchesSource(
                    source.config, source.tunnel)) {
          _invalidateSnapshot();
          return;
        }
        if (Int64(source.config.stateVersion.generation) <=
            c.sourceStateVersion.generation) {
          rethrow;
        }
        final offset =
            c.nextOffset - c.groups.length - c.rules.length - c.targets.length;
        final targetKind = c.kind ==
            pb.EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_TARGET;
        final refreshRequest = pb.ReadEnhancementGrantChoicesRequest(
            profileId: widget.profileId,
            expectedStateVersion: common.StateVersion(
                lineage: source.config.stateVersion.lineage,
                generation: Int64(source.config.stateVersion.generation)),
            expectedConfigurationRevision: c.configurationRevision,
            expectedArtifactSha256: owner.artifactSha256,
            expectedOwnerEpoch: owner.ownerEpoch,
            kind: c.kind,
            offset: offset,
            limit: 32,
            target: targetKind && widget.initialTarget != null
                ? enhancementCacheTarget(widget.initialTarget!)
                : null,
            expectedChoicesRevision:
                targetKind && offset > 0 ? c.choicesRevision : null);
        final fresh = widget.ordinaryTraffic
            ? await ordinaryTrafficRulePage(widget.client, refreshRequest,
                () => _sourceCurrent && _draftRevision == draftRevision)
            : await widget.client.choices(refreshRequest);
        if (fresh == null) {
          if (_current) _invalidateSnapshot();
          return;
        }
        if (_draftRevision != draftRevision ||
            _choices == null ||
            !_sameDraftInputs(request, _previewDraft(_choices!)) ||
            bindingAtSend != _knownSelectedBinding(request)) {
          return;
        }
        bool sameSelection() {
          if (request.hasGroup()) {
            final old = c.groups
                .where((v) => v.name == request.group.groupName)
                .toList();
            final next = fresh.groups
                .where((v) => v.name == request.group.groupName)
                .toList();
            return old.length == 1 &&
                next.length == 1 &&
                old.single == next.single;
          }
          if (request.hasRule()) {
            final old = c.rules
                .where((v) => v.bindingOrdinal == request.rule.bindingOrdinal)
                .toList();
            final next = fresh.rules
                .where((v) => v.bindingOrdinal == request.rule.bindingOrdinal)
                .toList();
            return old.length == 1 &&
                next.length == 1 &&
                old.single == next.single;
          }
          final old = c.targets
              .where((v) =>
                  v.observationRef == request.target.observationRef &&
                  v.target == request.target.target)
              .toList();
          final next = fresh.targets
              .where((v) =>
                  v.observationRef == request.target.observationRef &&
                  v.target == request.target.target)
              .toList();
          return old.length == 1 &&
              next.length == 1 &&
              old.single == next.single &&
              old.single.validUntilUnixMs.toInt() > _nowMs;
        }

        if (!_sourceCurrent ||
            _snapshotStale ||
            _deadlineElapsed ||
            _authorityRevision != originalAuthorityRevision ||
            fresh.catalogIdentitySha256 != c.catalogIdentitySha256 ||
            !sameSelection()) {
          if (_current) _invalidateSnapshot();
          return;
        }
        // Publish only the read snapshot whose complete source and selected
        // binding passed the same checks above. Returning from review must not
        // send this older page snapshot's CAS again. Keep authority and the
        // explicit scope/permissions unchanged; Core still checks its exact CAS.
        final refreshed = fresh.deepCopy()..freeze();
        setState(() {
          _choices = refreshed;
          _tunnel = source.tunnel;
          _lastSourceReadUnixMs = sourceReadUnixMs;
        });
        _scheduleDeadline();
        final next = request.deepCopy()
          ..expectedStateVersion = refreshed.sourceStateVersion.deepCopy()
          ..freeze();
        reviewedRequest = next;
        reviewedBinding = _knownSelectedBinding(next);
        review = await widget.client.preview(next);
      }
      // A callback from a previous frame can still edit while Preview awaits.
      // An edit (including ABA) retires this reply, never the user's new draft.
      if (_draftRevision != draftRevision ||
          _choices == null ||
          !_sameDraftInputs(reviewedRequest, _previewDraft(_choices!)) ||
          reviewedBinding != _knownSelectedBinding(reviewedRequest)) {
        return;
      }
      if (widget.ordinaryTraffic) {
        final rule = _ordinaryChoice(_choices);
        if (rule == null ||
            !review.scope.hasRule() ||
            !ordinaryBindingMatches(review.scope.rule, rule) ||
            review.collectionRevision != _desired?.collectionRevision) {
          _invalidateSnapshot();
          return;
        }
      }
      final selectedTarget = _selectedTarget;
      if (selectedTarget != null &&
          (!review.scope.hasTarget() ||
              review.scope.target.rule.ruleSpace !=
                  selectedTarget.rule.ruleSpace ||
              review.scope.target.rule.bindingOrdinal !=
                  selectedTarget.rule.bindingOrdinal ||
              review.scope.target.rule.ruleFingerprint !=
                  selectedTarget.rule.ruleFingerprint ||
              review.scope.target.rule.originalAdapter !=
                  selectedTarget.rule.originalAdapter)) {
        throw const FormatException(
            'review changed the actual observed first match');
      }
      if (_sourceCurrent &&
          !_snapshotStale &&
          review.validUntilUnixMs.toInt() > _nowMs) {
        final snapshot = _GrantReviewSnapshot(
            review: review.deepCopy()..freeze(),
            draft: reviewedRequest,
            binding: reviewedBinding,
            authority: _sourceAuthority,
            authorityRevision: _authorityRevision,
            draftRevision: draftRevision,
            owner: _knownOwner,
            readAtUnixMs: _nowMs);
        setState(() {
          _review = snapshot.review;
          _reviewSnapshot = snapshot;
          _error = null;
        });
        _scheduleDeadline();
        // Present the reviewed evidence independently of the long editor.
        // Confirmation remains a second, explicit action with a fixed footer.
        setState(() => _activity = null);
        if (!widget.ordinaryTraffic) await _showReview(snapshot.review);
      } else if (_current) {
        _invalidateSnapshot(
            reason: review.validUntilUnixMs.toInt() <= _nowMs
                ? _GrantInvalidation.expired
                : _GrantInvalidation.configuration);
      }
    } catch (e) {
      if (mounted) {
        setState(() {
          _error = _readFailureMessage(e, preview: true);
          _errorCause = e;
        });
      }
    } finally {
      if (mounted) {
        setState(() {
          _activity = null;
        });
        _updateReviewSheet();
      }
    }
  }

  Future<void> _showReview(pb.EnhancementGrantReview displayedReview) async {
    if (!mounted || _reviewSheetOpen) return;
    final readAt = _reviewSnapshot;
    final readAtText =
        readAt != null && identical(readAt.review, displayedReview)
            ? DateTime.fromMillisecondsSinceEpoch(readAt.readAtUnixMs)
                .toLocal()
                .toIso8601String()
                .replaceFirst('T', ' ')
                .split('.')
                .first
            : null;
    _reviewSheetOpen = true;
    try {
      await showModalBottomSheet<void>(
          context: context,
          isScrollControlled: true,
          useSafeArea: true,
          showDragHandle: false,
          backgroundColor: NetPilotTheme.canvas,
          constraints: const BoxConstraints(maxWidth: 760),
          isDismissible: false,
          enableDrag: false,
          builder: (sheetContext) =>
              StatefulBuilder(builder: (context, update) {
                _reviewSheetSetState = update;
                final zh = context.appLanguage == AppLanguage.zh;
                String s(String cn, String en) => zh ? cn : en;
                final usable = identical(_review, displayedReview) &&
                    !_snapshotStale &&
                    !_deadlineElapsed &&
                    _sourceCurrent &&
                    displayedReview.validUntilUnixMs.toInt() > _nowMs;
                final review = displayedReview;
                final pendingSnapshot = widget.operations.snapshot;
                final until = DateTime.fromMillisecondsSinceEpoch(
                        review.validUntilUnixMs.toInt())
                    .toLocal()
                    .toIso8601String()
                    .replaceFirst('T', ' ')
                    .split('.')
                    .first;
                return PopScope(
                    canPop: !_busy,
                    child: SizedBox(
                        height: MediaQuery.sizeOf(context).height * .88,
                        child: Column(children: [
                          if (widget.connectionControlsBuilder
                              case final controls?)
                            controls(context,
                                localOperationInProgress: _busy, compact: true),
                          ExperienceSheetHeader(
                            icon: Icons.fact_check_outlined,
                            title: Text(
                              s('审阅并保存授权', 'Review and save permission'),
                              key: const Key('grant-review-sheet'),
                            ),
                            trailing: IconButton(
                              key: const Key('grant-review-close'),
                              tooltip: s('返回编辑', 'Return to editing'),
                              onPressed: _busy
                                  ? null
                                  : () => Navigator.pop(sheetContext),
                              icon: const Icon(Icons.close),
                            ),
                          ),
                          Expanded(
                              child: SingleChildScrollView(
                                  padding: NetPilotLayout.pagePadding,
                                  child: ExperienceSection(
                                      padding: const EdgeInsets.all(14),
                                      child: Column(
                                          crossAxisAlignment:
                                              CrossAxisAlignment.start,
                                          children: [
                                            if (widget.operations.pending
                                                        ?.isEnhancementGrant ==
                                                    true &&
                                                !_ownsGrant(
                                                    widget.operations.pending,
                                                    displayedReview:
                                                        displayedReview))
                                              TargetOperationPendingCard(
                                                  coordinator:
                                                      widget.operations,
                                                  connectionControlsBuilder: widget
                                                      .connectionControlsBuilder),
                                            Text(review.scope.hasGroup()
                                                ? review.scope.group.name
                                                : review.scope.hasRule()
                                                    ? '${targetMatchedRuleTitle(context, review.scope.rule.kind, review.scope.rule.value)} → ${review.scope.rule.originalAdapter}'
                                                    : '${_grantEndpoint(context, review.scope.target.value, review.scope.target.port, review.scope.target.protocol, review.scope.target.family)}\n${targetMatchedRuleTitle(context, review.scope.target.rule.kind, review.scope.target.rule.value)} → ${review.scope.target.rule.originalAdapter}'),
                                            if (review.hasOriginalGroup())
                                              Text(
                                                  '${s('原组候选', 'Original group candidates')}: ${review.originalGroup.effectiveMemberCount}'),
                                            if (review.scope.hasTarget()) ...[
                                              Text(s(
                                                  '只在此精确目标实际命中已审阅原规则时增强；其他目标、端口、协议、地址族或不同原规则命中不包含。',
                                                  'Enhance only this exact target when it matches the reviewed original rule; other targets, ports, protocols, families or original matches are excluded.')),
                                              Text(s(
                                                  '此目标范围优先，规则和组权限不合并。目标授权无效、过期或执行未确认时，保留原配置行为，不借更宽权限换路。',
                                                  'This target scope takes precedence; rule and group permissions are not combined. Invalid, expired or unconfirmed target execution keeps original native behavior without borrowing broader permission.'))
                                            ],
                                            const SizedBox(height: 12),
                                            Text(
                                                '${s('原组内', 'Within original group')}: ${review.permissions.withinOriginalGroup ? s('允许', 'Allowed') : s('不允许', 'Not allowed')}'),
                                            Text(
                                                '${s('其他组', 'Other groups')}: ${review.permissions.otherGroups.isEmpty ? s('无', 'None') : review.permissions.otherGroups.map((g) => g.name).join(', ')}'),
                                            Text(
                                                '${s('代理 → 直连', 'Proxy → DIRECT')}: ${review.permissions.proxyToDirect ? s('允许', 'Allowed') : s('不允许', 'Not allowed')}'),
                                            Text(
                                                '${s('直连 → 代理', 'DIRECT → proxy')}: ${review.permissions.directToProxy ? s('允许', 'Allowed') : s('不允许', 'Not allowed')}'),
                                            Text(
                                                '${s('主动探测', 'Active probes')} · ${review.permissions.activeProbe ? s('允许', 'Allowed') : s('不允许', 'Not allowed')}'),
                                            Text(
                                                '${s('并发回退', 'Hedged fallback')} · ${review.permissions.hedge ? s('允许', 'Allowed') : s('不允许', 'Not allowed')}'),
                                            if (review
                                                    .permissions.activeProbe ||
                                                review.permissions.hedge)
                                              Text(s(
                                                  '当前 Android 换线执行器仅支持逐一尝试线路。主动探测与并发回退许可会随本次授权保存。',
                                                  'Android currently tries scoped paths one at a time. Probing and hedging permissions are saved with this grant.')),
                                            const SizedBox(height: 12),
                                            Text(s(
                                                '未保存前不会授权。授权只影响后续新连接，不迁移已建立连接，也不重放请求。配置、网络或成员变化可能要求重新审阅。',
                                                'Nothing is granted before saving. Permission affects future connections only; existing connections are not migrated and requests are not replayed. Configuration, network or member changes may require a fresh review.')),
                                            Text(
                                                '${s('此次审阅期限截至', 'This review deadline')}: $until',
                                                key: const Key(
                                                    'grant-review-deadline'),
                                                style: const TextStyle(
                                                    fontFamily: 'monospace')),
                                            if (readAtText != null)
                                              Text(
                                                  '${s('审阅读取时间', 'Review read at')}: $readAtText',
                                                  key: const Key(
                                                      'grant-review-read-at'),
                                                  style: const TextStyle(
                                                      fontFamily: 'monospace')),
                                            Text(
                                                s('这是已读取的审阅快照。再次打开保留原内容与期限；保存时会重新核对来源。',
                                                    'This is the previously read review snapshot. Reopening keeps its evidence and deadline; saving revalidates the source.'),
                                                key: const Key(
                                                    'grant-review-snapshot')),
                                            Text(s('这是本次确认的期限，不代表已改善访问。',
                                                'This is the confirmation deadline, not evidence of improved access.')),
                                            if (review.scope.hasRule() ||
                                                review.scope.hasTarget())
                                              TechnicalDetails(fields: [
                                                (
                                                  s('原始规则写法',
                                                      'Original rule spelling'),
                                                  review.scope.hasRule()
                                                      ? '${review.scope.rule.kind} ${review.scope.rule.value}'
                                                          .trimRight()
                                                      : '${review.scope.target.rule.kind} ${review.scope.target.rule.value}'
                                                          .trimRight()
                                                ),
                                              ]),
                                          ])))),
                          ConnectionActionDock(
                              controls: Padding(
                                  padding:
                                      const EdgeInsets.fromLTRB(16, 6, 16, 10),
                                  child: Column(
                                      mainAxisSize: MainAxisSize.min,
                                      crossAxisAlignment:
                                          CrossAxisAlignment.stretch,
                                      children: [
                                        if (_busy)
                                          const LinearProgressIndicator(
                                              key: Key('grant-save-busy')),
                                        if (_error != null)
                                          _errorFeedback('grant-save-error'),
                                        if (_outcome != null)
                                          Text(_outcome!,
                                              key: const Key(
                                                  'grant-save-outcome')),
                                        if (!usable && _outcome == null)
                                          Text(
                                              s('此次审阅已失效。返回编辑并刷新，重新选择范围后预览；不会自动保存。',
                                                  'This review is no longer valid. Return to editing, refresh, select the scope and review again; nothing is saved automatically.'),
                                              key: const Key(
                                                  'grant-review-invalid')),
                                        if (usable && _pending)
                                          Text(
                                              s('仅预览，尚未保存。上一条操作仍待处理，保存授权暂不可用；原记录保留，不会重发。',
                                                  'Preview only — not saved. Saving is blocked while the previous operation remains pending. Its record is retained and nothing is resent.'),
                                              key: const Key(
                                                  'grant-review-save-blocked')),
                                        if (_pending && !_busy)
                                          OutlinedButton(
                                              key: const Key(
                                                  'grant-review-query'),
                                              onPressed: () => _queryPending(
                                                  pendingSnapshot,
                                                  displayedReview:
                                                      displayedReview),
                                              child: Text(s('查询原操作结果',
                                                  'Query original outcome'))),
                                        if (usable)
                                          FilledButton(
                                              key: const Key('grant-confirm'),
                                              onPressed: !_busy && _mayReview
                                                  ? () => _submit(pb.ExecuteRequest(
                                                      confirmEnhancementGrant: pb
                                                          .ConfirmEnhancementGrantRequest(
                                                              profileId: widget
                                                                  .profileId,
                                                              reviewId: review
                                                                  .reviewId,
                                                              reviewSha256: review
                                                                  .reviewSha256,
                                                              expectedCollectionRevision:
                                                                  review
                                                                      .collectionRevision,
                                                              expectedSlotRevision:
                                                                  review
                                                                      .slotRevision)))
                                                  : null,
                                              child: Text(s('确认并保存授权',
                                                  'Confirm and save permission'))),
                                        if (_outcomeSucceeded &&
                                            !_busy &&
                                            !_pending)
                                          FilledButton(
                                              key: const Key('grant-save-done'),
                                              onPressed: () =>
                                                  _viewSavedPermissions(
                                                      sheetContext),
                                              child: Text(s('完成，查看已保存授权',
                                                  'Done — view saved permissions')))
                                      ])))
                        ])));
              }));
    } finally {
      _reviewSheetSetState = null;
      _reviewSheetOpen = false;
    }
  }

  void _viewSavedPermissions(BuildContext sheetContext) {
    Navigator.pop(sheetContext);
    if (!_editorScrollController.hasClients) return;
    // The editor retains its old scroll position behind the review. Start at
    // the list header so its lazy children are laid out before locating it.
    _editorScrollController.jumpTo(0);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted) return;
      final savedContext = _savedPermissionsKey.currentContext;
      if (savedContext != null) {
        unawaited(Scrollable.ensureVisible(savedContext,
            duration: ExperienceMotion.inspection(context)));
      }
    });
  }

  void _markOrdinarySetupSaved() {
    final finish = widget.onOrdinarySetupFinished;
    if (finish == null || !_current || _ordinarySetupSaved) return;
    setState(() => _ordinarySetupSaved = true);
    finish();
  }

  bool _ownsGrant(PendingTargetOperationView? intent,
      {pb.EnhancementGrantReview? displayedReview}) {
    if (!_current ||
        intent == null ||
        !intent.isEnhancementGrant ||
        intent.profileId != widget.profileId) {
      return false;
    }
    if (widget.targetOnly && intent.endpoint != widget.initialTarget) {
      return false;
    }
    final ref = intent.enhancementGrantCommand.handle.toProto();
    if (_submittedGrant != null && _submittedGrant != ref) return false;
    if (widget.restoreGrantSha256 case final digest?) {
      return intent.isEnhancementGrantRevoke &&
          intent.facts.enhancementGrantRevoke.reviewedRecord.identitySha256 ==
              digest;
    }
    if (displayedReview != null) {
      return intent.isEnhancementGrantConfirm &&
          intent.facts.enhancementGrantConfirm.reviewed == displayedReview;
    }
    if (_submittedGrant == ref) return true;
    if (!widget.targetOnly) return false;
    if (intent.isEnhancementGrantRevoke) {
      final record = intent.facts.enhancementGrantRevoke.reviewedRecord;
      return _desired?.slots.any((slot) =>
              _isExactSavedSlot(slot) &&
              slot.record.recordId == record.recordId &&
              (slot.record.identitySha256 == record.identitySha256 ||
                  slot.desiredState == 'revoked')) ==
          true;
    }
    return true;
  }

  Future<void> _finishConfirmedGrantOutcome(
      TargetOperationIntentSnapshotView? reviewed,
      {pb.EnhancementGrantReview? displayedReview}) async {
    if (reviewed == null ||
        !_ownsGrant(reviewed.intent, displayedReview: displayedReview)) {
      return;
    }
    final operations = widget.operations;
    final intent = reviewed.intent!;
    final receipt = operations.enhancementGrantCommit?.mutation ??
        operations.enhancementGrantStatus?.receipt;
    if (!operations.isReviewedIntent(reviewed) ||
        receipt == null ||
        receipt.ref != intent.enhancementGrantCommand.handle.toProto() ||
        !operations.canDismiss) {
      return;
    }
    final committed =
        receipt.state == common.MutationState.MUTATION_STATE_COMMITTED;
    final rejected =
        receipt.state == common.MutationState.MUTATION_STATE_REJECTED_TERMINAL;
    final revoking = intent.isEnhancementGrantRevoke;
    String s(String zh, String en) => context.t.isZh ? zh : en;
    final String message;
    if (committed) {
      message = revoking
          ? s('授权已撤销。', 'Permission revoked.')
          : context.t.savedReroutingPermission;
    } else if (rejected) {
      message = revoking
          ? s('撤销授权被拒绝。请核对已保存的授权记录。',
              'Revocation was rejected. Check the saved permission record.')
          : s('授权未保存：原操作已明确拒绝。请重新审阅，不会自动重发。',
              'Permission was not saved: the original operation was rejected. Review again; it will not be resent automatically.');
    } else if (operations.outcomeExpired) {
      message = revoking
          ? s('原回执已失效，撤销结果无法确认。请核对已保存的授权记录。',
              'The original receipt is unavailable. Revocation is unconfirmed. Check the saved permission record.')
          : s('原回执已失效，保存结果无法确认。请核对已保存的授权记录。',
              'The original receipt is unavailable. Saving is unconfirmed. Check the saved permission record.');
    } else {
      return;
    }
    setState(() {
      _outcomeSucceeded = committed;
      _outcome = message;
      _review = null;
      _error = null;
    });
    _updateReviewSheet();
    if (!committed && !rejected) return;
    await operations.dismissReviewed(reviewed);
    if (committed && !revoking) _markOrdinarySetupSaved();
  }

  String _operationFailureMessage(TargetOperationIntentSnapshotView? reviewed,
      {pb.EnhancementGrantReview? displayedReview}) {
    final zh = context.appLanguage == AppLanguage.zh;
    final operations = widget.operations;
    final intent = reviewed?.intent;
    final receipt = operations.enhancementGrantCommit?.mutation ??
        operations.enhancementGrantStatus?.receipt;
    final state = reviewed != null &&
            operations.isReviewedIntent(reviewed) &&
            _ownsGrant(intent, displayedReview: displayedReview) &&
            receipt?.ref == intent!.enhancementGrantCommand.handle.toProto()
        ? receipt?.state
        : null;
    if (intent != null &&
        state == common.MutationState.MUTATION_STATE_COMMITTED) {
      final action = intent.isEnhancementGrantRevoke
          ? (zh ? '授权已撤销' : 'Permission was revoked')
          : (zh ? '授权已保存' : 'Permission was saved');
      return zh
          ? '$action，但本机待处理记录整理失败。不会重发；可查询原操作并再次整理。'
          : '$action, but local pending-record cleanup failed. Nothing is resent; query the original operation to retry cleanup.';
    }
    if (state == common.MutationState.MUTATION_STATE_REJECTED_TERMINAL) {
      return zh
          ? '原操作已明确拒绝，但本机待处理记录整理失败。不会重发。'
          : 'The original operation was rejected, but local pending-record cleanup failed. Nothing is resent.';
    }
    return _pending
        ? (zh
            ? '结果待确认，仅查询原操作，不会重新提交。'
            : 'Outcome is unconfirmed. Query the original operation only; it will not be resubmitted.')
        : (zh
            ? '未能完成授权操作。请刷新状态并重新审阅，不会自动提交。'
            : 'The permission action could not be completed. Refresh its state and review again; nothing is submitted automatically.');
  }

  String _readFailureMessage(Object error, {required bool preview}) {
    final zh = context.appLanguage == AppLanguage.zh;
    String s(String cn, String en) => zh ? cn : en;
    final task = preview
        ? s('预览未完成', 'Preview did not complete')
        : s('读取未完成', 'Read did not complete');
    final unchanged =
        s('本次未保存或更改授权。', 'This did not save or change permission.');
    if (error is NetPilotControlV1Exception) {
      final guidance = switch (error.code) {
        common.ErrorCode.ERROR_CODE_FAILED_PRECONDITION => s(
            '当前连接的规则来源尚未确认。请确认已连接此配置，再刷新并重新选择范围。',
            'The rule source for this connection is unconfirmed. Connect this configuration, then refresh and select the scope again.'),
        common.ErrorCode.ERROR_CODE_CONFLICT => preview &&
                (_desired?.slots.any(
                      (slot) => slot.desiredState == 'imported_pending_review',
                    ) ??
                    false)
            ? s(
                '若此范围已有“导入后待审阅”记录，请先明确结束本配置的该条待审阅状态，再重新选择范围并预览；撤销历史会保留，来源配置的授权不受影响。其他配置或连接变化请刷新后重新选择。',
                'If this scope has an imported pending-review record, explicitly end that local pending review first, then select the scope and preview again. Revocation history is retained and source-configuration permissions are unaffected. Refresh and reselect for other configuration or connection changes.',
              )
            : s(
                '配置、连接或审阅已变化。请刷新并重新选择范围后预览。',
                'The configuration, connection or review changed. Refresh, select the scope and preview again.',
              ),
        common.ErrorCode.ERROR_CODE_INVALID_ARGUMENT => s(
            '所选范围或许可未通过检查。请检查选择后重新预览。',
            'The selected scope or permissions failed validation. Check the selections and preview again.'),
        common.ErrorCode.ERROR_CODE_NOT_FOUND => s('配置或所选范围已不存在。请返回，重新选择当前配置。',
            'The configuration or selected scope no longer exists. Return and select the current configuration.'),
        common.ErrorCode.ERROR_CODE_PERMISSION_DENIED => s(
            '当前条件不允许读取或审阅此范围。请返回确认配置和连接权限。',
            'This scope cannot be read or reviewed with the current permissions. Return and check the configuration and connection permissions.'),
        common.ErrorCode.ERROR_CODE_CANCELLED => s('本次任务已取消。需要继续时请刷新并重新预览。',
            'This task was cancelled. Refresh and preview again when ready.'),
        common.ErrorCode.ERROR_CODE_PERSISTENCE_FAILED => s(
            '本机记录暂时无法读取或保存。请保留现有记录，稍后刷新。',
            'Local records cannot currently be read or saved. Keep the existing records and refresh later.'),
        common.ErrorCode.ERROR_CODE_PROTOCOL_MISMATCH ||
        common.ErrorCode.ERROR_CODE_UNSUPPORTED_OPERATION =>
          s('当前应用版本无法完成此项操作。请检查应用版本或功能支持情况。',
              'This app version cannot complete the action. Check the app version and supported features.'),
        _ => error.origin == common.ErrorOrigin.ERROR_ORIGIN_TRANSPORT
            ? s('与本机服务的通信暂时不可用。请稍后刷新；不会自动重试。',
                'Communication with the local service is unavailable. Refresh later; no automatic retry will follow.')
            : error.origin == common.ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST
                ? s('系统连接状态暂时不可读。请确认 VPN 状态后刷新。',
                    'The system connection state is unavailable. Check the VPN state and refresh.')
                : s('服务暂时不可用或未及时返回。请稍后刷新并重新预览。',
                    'The service is unavailable or did not respond in time. Refresh and preview again later.'),
      };
      return '$task${zh ? '。' : '. '}$guidance $unchanged';
    }
    return '$task${zh ? '。' : '. '}${s('请刷新状态并重新预览。', 'Refresh the state and preview again.')} $unchanged';
  }

  Widget _errorFeedback(String identifier) {
    final zh = context.appLanguage == AppLanguage.zh;
    return Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
      Expanded(
          child: Text(_error!,
              key: Key(identifier),
              maxLines: 4,
              overflow: TextOverflow.ellipsis)),
      if (_errorCause != null)
        IconButton(
            key: Key('$identifier-details'),
            tooltip: zh ? '查看技术详情' : 'View technical details',
            onPressed: () => _showErrorDetails(_errorCause!),
            icon: const Icon(Icons.info_outline, size: 20)),
    ]);
  }

  Future<void> _showErrorDetails(Object error) async {
    final zh = context.appLanguage == AppLanguage.zh;
    final fields = _grantTechnicalFields(error);
    final details = error is NetPilotControlV1Exception
        ? '${error.message}\ncode: ${error.code?.name ?? 'unspecified'}\norigin: ${error.origin?.name ?? 'unspecified'}'
        : error.toString();
    await showDialog<void>(
        context: context,
        builder: (dialogContext) {
          final dialog = AlertDialog(
              scrollable: true,
              title: Text(zh ? '技术详情' : 'Technical details'),
              content: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    if (_error != null) Text(_error!),
                    const SizedBox(height: 12),
                    SelectableText(details,
                        key: const Key('grant-error-technical-text')),
                    if (fields.isNotEmpty) ...[
                      const SizedBox(height: 12),
                      Text(zh ? '校验字段' : 'Validation fields'),
                      SelectableText(fields.join('\n'),
                          key: const Key('grant-error-technical-fields')),
                    ],
                  ]),
              actions: [
                TextButton(
                    onPressed: () => Navigator.pop(dialogContext),
                    child: Text(zh ? '关闭' : 'Close')),
              ]);
          final controls = widget.connectionControlsBuilder;
          return controls == null
              ? dialog
              : connectionAwareDialog(dialogContext,
                  controlsBuilder: controls, child: dialog);
        });
  }

  Future<void> _revokeSavedSlot(pb.EnhancementGrantSlot displayed) async {
    if (_busy || !_current || !_mayReview || _desired == null) return;
    if (widget.targetOnly && !_isExactSavedSlot(displayed)) return;
    if (widget.restoreGrantSha256 != null && _restorableSlot != displayed) {
      return;
    }
    if ((widget.ordinaryTraffic ||
            widget.targetOnly ||
            widget.restoreGrantSha256 != null) &&
        (ModalRoute.isCurrentOf(context) == false ||
            !_desired!.slots.any((s) => s == displayed))) {
      return;
    }
    final epoch = _readEpoch;
    final profileId = widget.profileId;
    final record = displayed.record.deepCopy();
    final command = pb.ExecuteRequest(
      revokeEnhancementGrant: pb.RevokeEnhancementGrantRequest(
        profileId: profileId,
        recordId: record.recordId,
        expectedRecordRevision: record.revision,
        expectedRecordSha256: record.identitySha256,
        expectedCollectionRevision: _desired!.collectionRevision,
        expectedSlotRevision: displayed.slotRevision,
      ),
    );
    if (displayed.desiredState == 'imported_pending_review') {
      final zh = context.appLanguage == AppLanguage.zh;
      String s(String cn, String en) => zh ? cn : en;
      final accepted = await showDialog<bool>(
        context: context,
        builder: (dialogContext) {
          final dialog = AlertDialog(
            key: const Key('grant-end-imported-dialog'),
            scrollable: true,
            title: Text(
              s('结束此配置的待审阅状态？', 'End pending review for this configuration?'),
            ),
            content: Text(
              s(
                '配置：${widget.profileName}\n\n仅结束本机此配置的待审阅状态，并保留撤销历史。这条历史记录目前不会执行；来源配置的授权不受影响。\n\n如需启用相同范围，请之后从当前配置重新选择、预览并明确确认。不会自动保存新授权。',
                'Configuration: ${widget.profileName}\n\nEnd only this configuration’s local pending review and retain the revocation history. This historical record does not execute; permissions on the source configuration are unaffected.\n\nTo enable the same scope, select it again from the current configuration, preview it and explicitly confirm. No new permission is saved automatically.',
              ),
            ),
            actions: [
              TextButton(
                onPressed: () => Navigator.pop(dialogContext, false),
                child: Text(s('取消', 'Cancel')),
              ),
              FilledButton(
                key: const Key('grant-end-imported-confirm'),
                onPressed: () => Navigator.pop(dialogContext, true),
                child: Text(s('结束待审阅', 'End pending review')),
              ),
            ],
          );
          final controls = widget.connectionControlsBuilder;
          return controls == null
              ? dialog
              : connectionAwareDialog(
                  dialogContext,
                  controlsBuilder: controls,
                  child: dialog,
                );
        },
      );
      if (accepted != true ||
          !_current ||
          widget.profileId != profileId ||
          epoch != _readEpoch) {
        return;
      }
    }
    await _submit(command, record: record);
  }

  Future<void> _submit(pb.ExecuteRequest command,
      {pb.EnhancementGrantRecord? record}) async {
    if (_busy || !_current || !_mayReview) return;
    if (command.hasConfirmEnhancementGrant() &&
        (!_sourceCurrent ||
            _snapshotStale ||
            _review == null ||
            _deadlineElapsed)) {
      _invalidateSnapshot();
      return;
    }
    final review = _review;
    final epoch = _readEpoch;
    common.MutationRef? submitted;
    TargetOperationIntentSnapshotView? submittedSnapshot() {
      final snapshot = widget.operations.snapshot;
      final intent = snapshot?.intent;
      return submitted != null &&
              intent?.isEnhancementGrant == true &&
              intent!.enhancementGrantCommand.handle.toProto() == submitted
          ? snapshot
          : null;
    }

    setState(() {
      _activity = command.hasRevokeEnhancementGrant()
          ? _GrantActivity.revoking
          : _GrantActivity.saving;
      _error = null;
      _outcomeSucceeded = false;
      _outcome = null;
      _reviewSnapshot = null;
    });
    _updateReviewSheet();
    try {
      await widget.operations.changeEnhancementGrant(command,
          reviewed: command.hasConfirmEnhancementGrant() ? review : null,
          reviewedRecord: record,
          onPrepared: (ref) => _submittedGrant = submitted = ref,
          profileDisplayName: widget.profileName,
          canSendReviewed: () =>
              _current &&
              epoch == _readEpoch &&
              (!widget.ordinaryTraffic ||
                  ModalRoute.isCurrentOf(context) != false) &&
              (widget.restoreGrantSha256 == null ||
                  record != null &&
                      ModalRoute.isCurrentOf(context) != false &&
                      _restorableSlot?.record.identitySha256 ==
                          record.identitySha256) &&
              (!command.hasConfirmEnhancementGrant() ||
                  _sourceCurrent &&
                      !_snapshotStale &&
                      review != null &&
                      review.validUntilUnixMs.toInt() > _nowMs &&
                      !_deadlineElapsed));
      if (!mounted) return;
      await _finishConfirmedGrantOutcome(submittedSnapshot(),
          displayedReview:
              command.hasConfirmEnhancementGrant() ? review : null);
      if (mounted) {
        setState(() {
          _review = null;
          _error = null;
        });
      }
    } catch (e) {
      if (mounted) {
        setState(() {
          _error = _operationFailureMessage(submittedSnapshot());
          _errorCause = e;
        });
      }
    } finally {
      if (mounted) {
        setState(() {
          _activity = null;
          _review = null;
        });
        _updateReviewSheet();
      }
    }
    if (_current && !_pending && _outcome != null) await _load();
  }

  Future<void> _queryPending(TargetOperationIntentSnapshotView? reviewed,
      {pb.EnhancementGrantReview? displayedReview}) async {
    if (_busy || !_pending) return;
    setState(() => _activity = _GrantActivity.querying);
    _updateReviewSheet();
    try {
      await widget.operations.refresh();
      await _finishConfirmedGrantOutcome(reviewed,
          displayedReview: displayedReview);
      if (mounted && !_pending) setState(() => _error = null);
    } catch (e) {
      if (mounted) {
        setState(() {
          _error = _operationFailureMessage(reviewed,
              displayedReview: displayedReview);
          _errorCause = e;
        });
      }
    } finally {
      if (mounted) setState(() => _activity = null);
      _updateReviewSheet();
    }
    if (_current && !_pending && _outcome != null) await _load();
  }

  Widget _contextCallout(Widget child) => ExperienceSection(
        tone: ExperienceTone.caution,
        padding: const EdgeInsets.all(10),
        child: child,
      );

  String _grantClock(int time) => DateTime.fromMillisecondsSinceEpoch(time)
      .toLocal()
      .toIso8601String()
      .replaceFirst('T', ' ')
      .split('.')
      .first;

  Widget _contextOverview(TargetIdentityView? exactTarget) {
    final pendingSnapshot = widget.operations.snapshot;
    final zh = context.t.isZh;
    String s(String cn, String en) => zh ? cn : en;
    final actual = _tunnel?.runtime.monitor?.scopedEnhancement;
    final installed = actual?.installed == true;
    final expired = installed && actual!.validUntilUnixMs <= _nowMs;
    final current = widget.isCurrent() && !_snapshotStale;
    final effective = current && installed && !expired && actual!.current;
    final uninstalled = current && actual != null && !installed;
    final transport = actual?.udpEnabled == true
        ? s(' · TCP 与 UDP/QUIC', ' · TCP & UDP/QUIC')
        : actual?.tcpOnly == true
            ? s(' · 仅 TCP', ' · TCP only')
            : '';
    final status = ExperienceStatusPill(
      tone: effective
          ? ExperienceTone.positive
          : uninstalled
              ? ExperienceTone.neutral
              : ExperienceTone.caution,
      label: effective
          ? '${s('上下文有效', 'Context valid')}$transport'
          : uninstalled
              ? s('未加载', 'Not loaded')
              : s('待确认', 'Unconfirmed'),
      dot: true,
      maxLines: 2,
    );
    final theme = Theme.of(context);
    Widget timestamp(Key key, String label, int time) {
      return Text.rich(
        key: key,
        TextSpan(
          text: '$label: ',
          children: [
            TextSpan(
                text: _grantClock(time),
                style: const TextStyle(fontFamily: 'monospace')),
          ],
        ),
        style: theme.textTheme.bodySmall?.copyWith(
          color: theme.colorScheme.onSurfaceVariant,
        ),
      );
    }

    return ExperienceSection(
      tone: ExperienceTone.action,
      padding: const EdgeInsets.all(14),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        spacing: 8,
        children: [
          LayoutBuilder(builder: (context, constraints) {
            final wide = constraints.maxWidth >= 540 &&
                MediaQuery.textScalerOf(context).scale(1) <= 1.3;
            return Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              spacing: 10,
              children: [
                const ExperienceIconTile(Icons.auto_fix_high_rounded,
                    tone: ExperienceTone.action, size: 36),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    spacing: 4,
                    children: [
                      if (exactTarget != null)
                        Text(
                          exactTarget.family == 'any'
                              ? '${targetEndpoint(exactTarget)} · ${exactTarget.protocol.toUpperCase()}'
                              : _grantEndpoint(
                                  context,
                                  exactTarget.value,
                                  exactTarget.port,
                                  exactTarget.protocol,
                                  exactTarget.family),
                          style: theme.textTheme.titleLarge
                              ?.copyWith(fontFamily: 'monospace'),
                        ),
                      Text(widget.profileName,
                          style: exactTarget == null
                              ? theme.textTheme.titleMedium
                              : theme.textTheme.bodySmall),
                      if (!wide) status,
                    ],
                  ),
                ),
                if (wide) Flexible(child: status),
              ],
            );
          }),
          if (exactTarget != null)
            Text(s('针对这个目标单独授权，变更用于后续新连接。撤销后，匹配的规则或代理组仍可允许自动选路。',
                'Changes to this target’s permission affect future connections. After revocation, matching rule or proxy group permissions may still apply.'))
          else
            Text(s('未授权时按原配置运行。授权只影响后续新连接；已建立连接不迁移，也不重放请求。',
                'Without permission, the original configuration applies. Permission affects future connections only; existing connections and requests are not replayed.')),
          if (exactTarget != null &&
              !_busy &&
              _current &&
              !_targetChoices(_choices).any(_canSelectTargetChoice))
            Text(
                s('要取得当前匹配记录，请连接这份配置，在原应用访问此目标，再点“刷新”。',
                    'For a current match, connect this profile, visit this target in the original app, then tap Refresh.'),
                key: const Key('grant-target-refresh-guide')),
          if (exactTarget == null && !_snapshotStale)
            Text(
              !current
                  ? s('最近读取的快照已失效，当前执行上下文未确认',
                      'The last-read snapshot is stale; current execution context is unconfirmed')
                  : actual == null
                      ? s('当前执行上下文未确认', 'Current execution context unavailable')
                      : !installed
                          ? s('上次刷新时，这份配置的换线设置尚未加载。',
                              'Rerouting settings for this profile weren’t loaded at the last refresh.')
                          : expired
                              ? s('最近读取的集合声明已到期，当前执行上下文未确认',
                                  'The last-read collection declaration expired; current execution context is unconfirmed')
                              : effective
                                  ? s('最近读取时增强集合上下文有效$transport。具体授权和访问结果仍需分别核实。',
                                      'Collection context was valid at the last read$transport. Individual permission and access results require separate evidence.')
                                  : s('最近读取时集合已加载，但执行上下文未确认',
                                      'A collection was loaded at the last read, but its execution context was unconfirmed'),
              key: const Key('grant-context-snapshot'),
              style: theme.textTheme.bodySmall?.copyWith(
                color: status.tone.palette(theme.colorScheme).$2,
              ),
            ),
          if (effective && actual.udpSniffBlocked)
            Text(s('部分 UDP/QUIC 流量的目标识别受限。',
                'Target identification is limited for some UDP/QUIC traffic.')),
          if (exactTarget == null &&
              (_lastSourceReadUnixMs != null || installed))
            DecoratedBox(
              decoration: BoxDecoration(
                color: NetPilotTheme.fieldSurface,
                border: Border.all(color: NetPilotTheme.hairline),
                borderRadius: BorderRadius.circular(NetPilotRadii.control),
              ),
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 6),
                child: Wrap(
                  spacing: 20,
                  runSpacing: 4,
                  children: [
                    if (_lastSourceReadUnixMs case final readAt?)
                      timestamp(const Key('grant-last-read'),
                          s('最近读取（本机时间）', 'Last read (device time)'), readAt),
                    if (installed)
                      timestamp(
                          const Key('grant-status-deadline'),
                          s('集合声明期限截至', 'Collection declaration deadline'),
                          actual!.validUntilUnixMs),
                  ],
                ),
              ),
            ),
          if (exactTarget == null && !_snapshotStale)
            Text(
                s('这是最近读取的快照，不是实时执行证明。连接、网络或配置变化后请手动刷新。',
                    'This is the last-read snapshot, not live execution proof. Refresh after connection, network or configuration changes.'),
                style: theme.textTheme.bodySmall),
          if (_snapshotStale &&
              (exactTarget == null ||
                  _lastSourceReadUnixMs != null ||
                  _draftScopeLabel != null))
            _contextCallout(
              Text(
                  s('当前执行上下文未确认。请检查连接状态，刷新并重新预览；不会自动提交授权。',
                      'Current execution context is unconfirmed. Check the connection, refresh and review again; no permission is submitted automatically.'),
                  key: const Key('grant-snapshot-stale')),
            ),
          if (!widget.isCurrent())
            Text(s(
                '配置已改变，请返回重新打开。', 'Configuration changed. Return and reopen.')),
          if (_pending)
            _contextCallout(Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(widget.operations.confirmedTerminal
                    ? s('原操作结果已确认，本机待处理记录尚未整理。仍可编辑并预览范围，保存授权需先处理原记录；不会重新提交原操作。',
                        'The original outcome is confirmed, but its local pending record remains. Editing and scope previews are available; saving waits for that record to be resolved. The original action is not resent.')
                    : s('上一条操作结果待确认。仍可编辑并预览范围，保存授权需先处理原记录；查询不会重发原操作。',
                        'The previous outcome is unconfirmed. Editing and scope previews are available; saving waits for that record to be resolved. Queries do not resend the original action.')),
                OutlinedButton(
                    onPressed:
                        _busy ? null : () => _queryPending(pendingSnapshot),
                    child: Text(s('查询操作结果', 'Query outcome'))),
              ],
            )),
        ],
      ),
    );
  }

  Widget _savedSlot(pb.EnhancementGrantSlot slot, {required bool enabled}) {
    final zh = context.t.isZh;
    String s(String cn, String en) => zh ? cn : en;
    final (state, tone) = switch (slot.desiredState) {
      'active' => (s('已授权', 'Authorized'), ExperienceTone.positive),
      'needs_review' => (s('需重新审阅', 'Review required'), ExperienceTone.caution),
      'imported_pending_review' => (
          s('导入后待审阅', 'Imported; review required'),
          ExperienceTone.caution
        ),
      'revoked' => (s('已撤销', 'Revoked'), ExperienceTone.neutral),
      'expired' => (s('已到期', 'Expired'), ExperienceTone.caution),
      _ => (s('状态未知', 'Unknown state'), ExperienceTone.neutral),
    };
    final scope = slot.record.scope;
    final permissions = slot.record.permissions;
    final permissionFlags = [
      (s('原组内', 'Within original group'), permissions.withinOriginalGroup),
      (s('跨组', 'Across groups'), permissions.otherGroups.isNotEmpty),
      (s('直连→代理', 'Direct → proxy'), permissions.directToProxy),
      (s('代理→直连', 'Proxy → direct'), permissions.proxyToDirect),
      (s('主动探测', 'Active probes'), permissions.activeProbe),
      (s('并发回退', 'Hedging'), permissions.hedge),
    ];
    final theme = Theme.of(context);
    final imported = slot.desiredState == 'imported_pending_review';
    final title = scope.hasGroup()
        ? scope.group.name
        : scope.hasRule()
            ? targetMatchedRuleTitle(context, scope.rule.kind, scope.rule.value)
            : _grantEndpoint(context, scope.target.value, scope.target.port,
                scope.target.protocol, scope.target.family);
    return ExperienceSection(
      padding: const EdgeInsets.fromLTRB(14, 12, 14, 10),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        spacing: 7,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            spacing: 10,
            children: [
              ExperienceIconTile(
                scope.hasGroup()
                    ? Icons.account_tree_outlined
                    : scope.hasRule()
                        ? Icons.rule_rounded
                        : Icons.route_outlined,
                tone: tone,
              ),
              Expanded(
                child: Wrap(
                  crossAxisAlignment: WrapCrossAlignment.center,
                  spacing: 8,
                  runSpacing: 4,
                  children: [
                    Text(title,
                        style: theme.textTheme.titleSmall?.copyWith(
                            fontFamily: scope.hasGroup() ? null : 'monospace')),
                    ExperienceStatusPill(
                      label: slot.desiredState == 'active'
                          ? s('已授权', 'Saved')
                          : state,
                      tone: tone,
                      maxLines: 2,
                    ),
                  ],
                ),
              ),
            ],
          ),
          if (permissionFlags.any((permission) => permission.$2))
            Wrap(
              spacing: 6,
              runSpacing: 5,
              children: [
                for (final (label, allowed) in permissionFlags)
                  if (allowed)
                    ExperienceStatusPill(
                        label: label,
                        icon: slot.desiredState == 'active'
                            ? Icons.check_rounded
                            : Icons.history,
                        tone: slot.desiredState == 'active'
                            ? ExperienceTone.action
                            : ExperienceTone.neutral),
              ],
            ),
          ExpansionTile(
            key: PageStorageKey(
                ('saved-permissions', slot.profileId, slot.scopeSha256)),
            tilePadding: EdgeInsets.zero,
            dense: true,
            minTileHeight: 48,
            expandedCrossAxisAlignment: CrossAxisAlignment.stretch,
            title: Text(s('全部权限明细', 'All permission details')),
            children: [
              for (final (label, allowed) in permissionFlags)
                Text(
                    '$label · ${allowed ? s('允许', 'Allowed') : s('不允许', 'Not allowed')}'),
              if (permissions.otherGroups.isNotEmpty)
                Text(permissions.otherGroups
                    .map((group) => group.name)
                    .join(', ')),
              ExperienceInfoStrip(
                  child: Text(
                [
                  '${s('保存状态', 'Saved state')}: $state',
                  if (slot.desiredState == 'active')
                    context.t.savedReroutingPermission,
                ].join('\n'),
              )),
            ],
          ),
          if (imported)
            _contextCallout(Text(s(
                '本机待审阅记录不会执行。审阅相同范围前，先明确结束此配置的待审阅状态，再从当前配置重新选择并预览。保留撤销历史，来源配置的授权不受影响。',
                'This local pending-review record does not execute. Before reviewing the same scope, explicitly end its pending review for this configuration, then select and preview from the current configuration. Revocation history is retained; source-configuration permissions are unaffected.'))),
          if (slot.desiredState != 'revoked')
            Align(
              alignment: AlignmentDirectional.centerEnd,
              child: TextButton.icon(
                style: TextButton.styleFrom(
                  side: BorderSide(color: theme.colorScheme.outlineVariant),
                ),
                onPressed: enabled ? () => _revokeSavedSlot(slot) : null,
                icon: Icon(
                    imported
                        ? Icons.playlist_remove_rounded
                        : Icons.undo_rounded,
                    size: 17),
                label: Text(imported
                    ? s('结束待审阅', 'End pending review')
                    : s('撤销', 'Revoke')),
              ),
            ),
        ],
      ),
    );
  }

  Widget _permissionDetails({required bool enabled}) {
    String s(String zh, String en) => context.t.isZh ? zh : en;
    final draftOtherGroups = _draftOtherGroups.toList()..sort();
    return ExperienceSection(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(12, 8, 12, 6),
            child: ExperienceSectionHeading(
              s('权限明细', 'Permission details'),
              compact: true,
            ),
          ),
          ExperienceSelectionRow.divider,
          ExperienceSelectionRow.checkbox(
              key: const Key('grant-within'),
              focusNode: _withinPermissionFocus,
              disabledReason: !_hasOriginalGroup
                  ? s('此范围没有可授权的原策略组。',
                      'This scope has no original group to authorize.')
                  : null,
              value: _within,
              onChanged: enabled && _hasOriginalGroup
                  ? (v) => _changePermission(() => _within = v ?? false)
                  : null,
              title: Text(s('允许在原组有效候选内自动改善',
                  'Allow automatic improvement within original group candidates'))),
          ExperienceSelectionRow.divider,
          ExperienceSelectionRow.checkbox(
              value: _proxyToDirect,
              onChanged: enabled
                  ? (v) => _changePermission(() => _proxyToDirect = v ?? false)
                  : null,
              title: Text(s('单独允许代理 → 直连', 'Separately allow proxy → DIRECT'))),
          ExperienceSelectionRow.divider,
          ExperienceSelectionRow.checkbox(
              value: _directToProxy,
              onChanged: enabled
                  ? (v) => _changePermission(() => _directToProxy = v ?? false)
                  : null,
              title: Text(s('单独允许直连 → 代理', 'Separately allow DIRECT → proxy'))),
          ExperienceSelectionRow.divider,
          ExperienceSelectionRow.checkbox(
              key: const Key('grant-active-probe'),
              value: _activeProbe,
              onChanged: enabled
                  ? (v) => _changePermission(() => _activeProbe = v ?? false)
                  : null,
              title: Text(s('允许主动探测', 'Allow active probing'))),
          ExperienceSelectionRow.divider,
          ExperienceSelectionRow.checkbox(
              key: const Key('grant-hedge'),
              value: _hedge,
              onChanged: enabled
                  ? (v) => _changePermission(() => _hedge = v ?? false)
                  : null,
              title: Text(s('允许并发回退', 'Allow hedged fallback'))),
          if (_draftOtherGroups.isNotEmpty) ...[
            Text(
                '${s('此前选择的其他组', 'Previously selected other groups')}: ${draftOtherGroups.join(', ')}\n${s('这里只保留草稿。请从当前列表重新勾选；本次预览仅包含当前勾选，不会自动保存。', 'This is a draft only. Select again from the current list; the next preview includes only currently checked groups and nothing is saved automatically.')}',
                key: const Key('grant-other-group-draft')),
            Align(
                alignment: Alignment.centerRight,
                child: TextButton(
                    key: const Key('grant-clear-other-group-draft'),
                    onPressed: enabled
                        ? () => setState(() => _draftOtherGroups.clear())
                        : null,
                    child: Text(s('清除跨组草稿', 'Clear other-group draft')))),
          ],
          if (_draftOtherGroups.isNotEmpty &&
              _otherGroups.length + _draftOtherGroups.length >= 16)
            Text(s('跨组选择与草稿合计最多16组。可先清除不再需要的草稿，再增加其他组。',
                'Other-group selections and drafts are limited to 16 groups. Clear drafts you no longer need before adding other groups.')),
          ExperienceSelectionRow.divider,
          ExpansionTile(
              key: const PageStorageKey<String>('grant-other-groups'),
              title: Text(s('单独允许使用其他组', 'Separately allow other groups')),
              subtitle: Text(s('不勾选就不允许跨组；组列表不是权限',
                  'Unchecked groups are not permitted; a group list is not permission')),
              children: [
                for (final group
                    in _groups?.groups ?? <pb.EnhancementGrantGroupChoice>[])
                  if (group.name !=
                      (_selectedTarget?.rule.originalAdapter ??
                          _selectedGroup ??
                          (_selectedRule == null
                              ? null
                              : _choices?.rules
                                  .where(
                                      (r) => r.bindingOrdinal == _selectedRule)
                                  .firstOrNull
                                  ?.originalAdapter)))
                    ExperienceSelectionRow.checkbox(
                        value: _otherGroups.contains(group.name),
                        disabledReason: enabled
                            ? s('已达到跨组选择上限。',
                                'The other-group limit has been reached.')
                            : null,
                        title: Text(group.name),
                        onChanged: enabled && _mayChooseOtherGroup(group.name)
                            ? (value) => _changePermission(() {
                                  if (value == true &&
                                      !_mayChooseOtherGroup(group.name)) {
                                    return;
                                  }
                                  // Editing one group resolves only its
                                  // reference; other draft names remain.
                                  _draftOtherGroups.remove(group.name);
                                  if (value == true) {
                                    _otherGroups.add(group.name);
                                  } else {
                                    _otherGroups.remove(group.name);
                                  }
                                })
                            : null)
              ]),
        ],
      ),
    );
  }

  String? _previewRequirement(List<pb.EnhancementGrantTargetChoice> targets) {
    String s(String zh, String en) => context.t.isZh ? zh : en;
    final progress = switch (_activity) {
      _GrantActivity.loading => s('正在读取授权范围…', 'Reading permission scope…'),
      _GrantActivity.previewing =>
        s('正在预览授权范围…', 'Previewing permission scope…'),
      _GrantActivity.querying =>
        s('正在查询操作结果…', 'Querying the operation receipt…'),
      _GrantActivity.revoking => s('正在撤销授权…', 'Revoking permission…'),
      _GrantActivity.saving => s('正在保存授权…', 'Saving permission…'),
      null => null,
    };
    if (progress != null) return progress;
    if (!widget.isCurrent()) {
      return s('配置已变化，请返回重新打开', 'The profile changed. Go back and reopen it.');
    }
    if (!_mayRead) {
      return s('请先查询本机操作状态', 'Check the local operation status first.');
    }
    if (widget.authorityToken != null && widget.authorityToken!() == null) {
      return s('连接此配置后刷新范围', 'Connect this profile and refresh the scope.');
    }
    if (_invalidation == _GrantInvalidation.expired) {
      return s('审阅已过期，请刷新范围并重新预览',
          'The review expired. Refresh the scope and preview again.');
    }
    if (_snapshotStale) {
      return s('配置已变化，请刷新', 'The configuration changed. Refresh the scope.');
    }
    if (_choices == null) return s('请刷新授权范围', 'Refresh the permission scope.');
    if (_targets && !_hasScope) {
      if (!targets.any(_canSelectTargetChoice)) {
        return s('访问此目标后刷新范围', 'Visit this target and refresh the scope.');
      }
      return s('先选一条目标匹配记录', 'Choose a matching target record first.');
    }
    if (!_hasScope) {
      return _rules
          ? s('先选一条规则', 'Choose a rule first.')
          : s('先选一个策略组', 'Choose a proxy group first.');
    }
    if (!_hasPermission) return s('至少允许一项行为', 'Allow at least one action.');
    return null;
  }

  @override
  Widget build(BuildContext context) {
    if (widget.ordinaryTraffic) return _ordinaryPage();
    if (widget.restoreGrantSha256 != null) return _restoreRoutingPage(context);
    final zh = context.appLanguage == AppLanguage.zh;
    String s(String cn, String en) => zh ? cn : en;
    final exactTarget = widget.targetOnly ? widget.initialTarget! : null;
    final allSlots = _desired?.slots ?? const <pb.EnhancementGrantSlot>[];
    final savedSlots = exactTarget == null
        ? allSlots
        : allSlots.where(_isExactSavedSlot).toList();
    final targetChoices = _targetChoices(_choices).toList();
    final enabled = !_busy && _mayRead && widget.isCurrent();
    final mutationEnabled = enabled && _mayReview;
    final previewReason = _previewRequirement(targetChoices);
    final waitingForTarget = exactTarget != null &&
        !_busy &&
        _draftScopeLabel == null &&
        !_hasPermission &&
        !targetChoices.any(_canSelectTargetChoice);
    return Scaffold(
        appBar: AppBar(
            title: Text(exactTarget == null
                ? context.t.reroutingPermissionsTitle
                : s('目标换线授权', 'Target rerouting permission'))),
        body: Column(children: [
          if (widget.connectionControlsBuilder case final controls?)
            controls(context, localOperationInProgress: _busy, compact: true),
          if (_outcome != null && !_reviewSheetOpen)
            ExperienceInfoStrip(
                child: Semantics(
                    liveRegion: true,
                    child:
                        Text(_outcome!, key: const Key('grant-page-outcome')))),
          Expanded(
              child: ExperiencePageContent(
                  child: ListView(
                      controller: _editorScrollController,
                      padding: const EdgeInsets.all(16),
                      children: [
                // Keep the small summary and saved-list anchor in one lazy child,
                // so returning to it also works with large text or long summaries.
                Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      TargetOperationPendingCard(
                          coordinator: widget.operations,
                          connectionControlsBuilder:
                              widget.connectionControlsBuilder),
                      _contextOverview(exactTarget),
                      ExperienceSectionHeading(
                        key: _savedPermissionsKey,
                        exactTarget == null
                            ? s('已保存的授权', 'Saved permissions')
                            : s('此目标的授权记录', 'Permissions for this target'),
                        trailing: IconButton(
                          tooltip: s('刷新', 'Refresh'),
                          onPressed: enabled ? _load : null,
                          icon: const Icon(Icons.refresh),
                        ),
                      ),
                    ]),
                if (exactTarget != null &&
                    _desired != null &&
                    savedSlots.isEmpty)
                  Text(s('此目标尚无单独的授权记录。',
                      'No individual permission is saved for this target.'))
                else if (exactTarget == null && savedSlots.isEmpty)
                  Text(s('没有本版明确确认的授权。旧设置不会自动授予权限。',
                      'No explicitly confirmed current-version permissions. Older settings do not grant permission.')),
                for (final slot in savedSlots)
                  Padding(
                    padding: const EdgeInsets.only(bottom: 8),
                    child: _savedSlot(slot, enabled: mutationEnabled),
                  ),
                if (exactTarget != null && widget.openAdvanced != null)
                  Align(
                    alignment: AlignmentDirectional.centerStart,
                    child: TextButton(
                      onPressed:
                          !_busy && _current ? widget.openAdvanced : null,
                      child: Text(s('管理此配置的全部授权',
                          'Manage all permissions for this profile')),
                    ),
                  ),
                if (!waitingForTarget) ...[
                  const Divider(height: 32),
                  Text(
                      exactTarget == null
                          ? s('在原配置上授权',
                              'Authorize on the original configuration')
                          : s('审阅此目标的授权', 'Review permission for this target'),
                      style: Theme.of(context).textTheme.titleMedium),
                  const SizedBox(height: 8),
                  if (_draftScopeLabel != null && !_hasScope)
                    Text(
                        '${s('草稿范围', 'Draft scope')}: $_draftScopeLabel\n${s('许可意图已保留。请重新选择范围；跨组许可需重新勾选，再预览并确认保存。', 'Permission intent is retained. Select the scope again and reselect any other groups, then preview and confirm saving.')}',
                        key: const Key('grant-draft-scope')),
                  if (exactTarget == null)
                    ExperienceSegmentedControl<int>(
                        segments: [
                          ButtonSegment(
                              value: 0, label: Text(s('策略组', 'Groups'))),
                          ButtonSegment(
                              value: 1, label: Text(s('实际规则', 'Actual rules'))),
                          ButtonSegment(
                              value: 2, label: Text(s('具体目标', 'Targets'))),
                        ],
                        selected: _targets
                            ? 2
                            : _rules
                                ? 1
                                : 0,
                        onChanged: enabled
                            ? (v) {
                                setState(() {
                                  _rememberScopeDraft();
                                  _retireEditedReview();
                                  _choices = null;
                                  _groups = null;
                                  _selectedGroup = null;
                                  _selectedRule = null;
                                  _selectedTarget = null;
                                  _targets = v == 2;
                                  _rules = v == 1;
                                });
                                _load();
                              }
                            : null),
                  if (_choices == null)
                    Padding(
                        padding: const EdgeInsets.symmetric(vertical: 12),
                        child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                  _busy
                                      ? s('正在读取当前范围信息…',
                                          'Reading current scope information…')
                                      : _snapshotStale
                                          ? s('范围信息已失效。请刷新后重新选择；许可意图已保留，跨组许可需重新勾选，不会自动保存。',
                                              'Scope information is no longer valid. Refresh and select again; permission intent is retained, other groups must be reselected and nothing is saved automatically.')
                                          : s('当前范围来源尚未确认。请检查连接状态后刷新范围。',
                                              'The current scope source is unconfirmed. Check the connection state, then refresh the scope.'),
                                  key: const Key('grant-choices-status')),
                              const SizedBox(height: 8),
                              OutlinedButton.icon(
                                  key: const Key('grant-refresh-scope'),
                                  onPressed: enabled ? () => _load() : null,
                                  icon: const Icon(Icons.refresh),
                                  label: Text(s('刷新范围', 'Refresh scope'))),
                            ])),
                  if (exactTarget == null && !_targets && !_rules)
                    RadioGroup<String>(
                        groupValue: _selectedGroup,
                        onChanged: (v) {
                          if (enabled) {
                            setState(() {
                              _selectedGroup = v;
                              _selectedRule = null;
                              _retireEditedReview();
                              _selectedTarget = null;
                              _clearOtherGroupSelection();
                            });
                          }
                        },
                        child: ExperienceSelectionRow.group([
                          for (final g in _choices?.groups ??
                              <pb.EnhancementGrantGroupChoice>[])
                            ExperienceSelectionRow.radio<String>(
                                value: g.name,
                                enabled: enabled,
                                title: Text(g.name),
                                subtitle: Text([
                                  if (g.rawSelected.isNotEmpty)
                                    s('配置所选成员 ${g.rawSelected}',
                                        'Profile selection: ${g.rawSelected}'),
                                  s('${g.effectiveMemberCount} 个可用成员',
                                      '${g.effectiveMemberCount} available members'),
                                ].join(' · ')))
                        ])),
                  if (exactTarget == null && _rules)
                    RadioGroup<int>(
                        groupValue: _selectedRule,
                        onChanged: (v) {
                          if (enabled) {
                            setState(() {
                              _selectedRule = v;
                              _selectedGroup = null;
                              _retireEditedReview();
                              _selectedTarget = null;
                              _clearOtherGroupSelection();
                            });
                          }
                        },
                        child: ExperienceSelectionRow.group([
                          for (final r in _choices?.rules ??
                              <pb.EnhancementGrantRuleChoice>[])
                            ExperienceSelectionRow.radio<int>(
                                value: r.bindingOrdinal,
                                disabledReason: enabled
                                    ? s('仅可选择已启用且能识别原策略组的规则。',
                                        'Choose an enabled rule with a known original group.')
                                    : null,
                                enabled: enabled &&
                                    r.descriptorKnown &&
                                    !r.disabled &&
                                    r.adapterIsGroup,
                                title: Text(targetMatchedRuleTitle(
                                    context, r.kind, r.value)),
                                subtitle: Text(
                                    '${r.originalAdapter} · ${s('原配置出口', 'original egress')}'))
                        ])),
                  if (_choices != null &&
                      _choices!.nextOffset != 0 &&
                      _choices!.nextOffset < _choices!.totalChoices)
                    OutlinedButton(
                        onPressed: enabled
                            ? () => _load(offset: _choices!.nextOffset)
                            : null,
                        child: Text(s('下一页', 'Next page'))),
                  if (_targets) ...[
                    Text(s('仅使用真实访问记录的精确目标与实际原规则；不会根据域名后缀、共享 IP 或默认端口推断。',
                        'Use exact targets and actual original matches from real access records; never infer from domain suffixes, shared IP or a default port.')),
                    if (exactTarget == null &&
                        !_busy &&
                        (_choices?.targetReviewSupported != true ||
                            targetChoices.isEmpty))
                      Text(s('尚未取得此目标可审阅的真实匹配记录。请在连接此配置后访问目标，再重新读取；不会自动探测补齐。',
                          'No reviewable actual match is available. Access the target while this configuration is connected, then reload; no automatic probe will fill the gap.')),
                    RadioGroup<String>(
                        groupValue: _selectedTarget?.observationRef,
                        onChanged: (ref) {
                          if (!enabled) return;
                          setState(() {
                            _selectedTarget = targetChoices
                                .singleWhere((t) => t.observationRef == ref);
                            if (!_hasOriginalGroup) _within = false;
                            _selectedGroup = null;
                            _selectedRule = null;
                            _retireEditedReview();
                            _clearOtherGroupSelection();
                          });
                          _scheduleDeadline();
                        },
                        child: ExperienceSelectionRow.group([
                          for (final t in targetChoices)
                            ExperienceSelectionRow.radio<String>(
                                value: t.observationRef,
                                disabledReason: enabled
                                    ? s('此匹配记录已失效或缺少可用的原规则。请刷新范围。',
                                        'This match expired or lacks a usable original rule. Refresh the scope.')
                                    : null,
                                enabled: enabled && _canSelectTargetChoice(t),
                                title: Text(_grantEndpoint(
                                    context,
                                    t.target.value,
                                    t.target.port,
                                    t.target.protocol,
                                    t.target.family)),
                                subtitle: Text(
                                    '${targetMatchedRuleTitle(context, t.rule.kind, t.rule.value)} → ${t.rule.originalAdapter}\n${s('实际观察', 'Observed')}: ${_grantClock(t.issuedAtUnixMs.toInt())}'))
                        ])),
                  ],
                  Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        _GrantPresetBar(
                          key: const Key('grant-preset-bar'),
                          selected: _selectedPreset,
                          enabled: enabled,
                          hasOriginalGroup: _hasOriginalGroup,
                          onSelect: _selectPreset,
                        ),
                        const SizedBox(height: 8),
                        _permissionDetails(enabled: enabled),
                      ]),
                  const SizedBox(height: 12),
                ],
              ]))),
        ]),
        // The next action and its local result never depend on the editor's
        // scroll position. Inserting a failure cannot push it off the phone.
        bottomNavigationBar: ConnectionActionDock(
            contentWidth: NetPilotLayout.maximumContentWidth,
            controls: Padding(
                padding: const EdgeInsets.fromLTRB(16, 8, 16, 12),
                child: Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      if (_error != null)
                        KeyedSubtree(
                            key: const Key('grant-error'),
                            child: _errorFeedback('grant-preview-error')),
                      if (_busy)
                        const LinearProgressIndicator(
                            key: Key('grant-preview-busy')),
                      if (previewReason != null)
                        Text(previewReason,
                            key: const Key('grant-preview-reason'),
                            style: Theme.of(context).textTheme.bodySmall),
                      OutlinedButton(
                          key: const Key('grant-preview'),
                          onPressed: previewReason == null ? _preview : null,
                          child: Text(s('预览授权范围', 'Preview permission scope'))),
                    ]))));
  }
}

enum _GrantActivity { loading, previewing, querying, revoking, saving }

enum _GrantInvalidation { configuration, expired }

enum _GrantPreset { safe, boost, custom }

class _GrantPresetBar extends StatelessWidget {
  const _GrantPresetBar({
    super.key,
    required this.selected,
    required this.enabled,
    required this.hasOriginalGroup,
    required this.onSelect,
  });

  final _GrantPreset? selected;
  final bool enabled, hasOriginalGroup;
  final ValueChanged<_GrantPreset> onSelect;

  @override
  Widget build(BuildContext context) {
    String text(String zh, String en) => context.t.isZh ? zh : en;
    final theme = Theme.of(context);
    final options = [
      (
        _GrantPreset.safe,
        const Key('grant-preset-safe'),
        Icons.shield_outlined,
        text('仅组内换线（推荐）', 'Within-group rerouting (Recommended)'),
        text('允许后续新连接在原策略组内换线。',
            'Allow new connections to use another member of the original group.'),
      ),
      (
        _GrantPreset.boost,
        const Key('grant-preset-boost'),
        Icons.bolt_rounded,
        text('允许主动探测与备用尝试', 'Active probing & backup attempts'),
        text('保存主动探测与并发回退许可。当前 Android 在授权范围内依次尝试线路。',
            'Save active probing and hedged fallback permissions. Android currently tries authorized paths in sequence.'),
      ),
      (
        _GrantPreset.custom,
        const Key('grant-preset-custom'),
        Icons.tune_rounded,
        text('专业自定义', 'Custom'),
        text('逐项选择此范围的选路权限', 'Choose permissions for this scope'),
      ),
    ];
    final cards = options.map((option) {
      final (preset, key, icon, title, body) = option;
      final available = hasOriginalGroup || preset == _GrantPreset.custom;
      final active = available && selected == preset;
      final canSelect = available && enabled;
      return Semantics(
        key: key,
        button: true,
        enabled: canSelect,
        selected: active,
        child: ExperienceSection(
          tone: active ? ExperienceTone.action : ExperienceTone.neutral,
          child: InkWell(
            onTap: canSelect ? () => onSelect(preset) : null,
            child: ColoredBox(
              color: available
                  ? Colors.transparent
                  : theme.colorScheme.surfaceContainerLow,
              child: Padding(
                padding: const EdgeInsets.all(10),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    ExperienceIconTile(
                        available ? icon : Icons.lock_outline_rounded,
                        size: 30,
                        tone: active
                            ? ExperienceTone.action
                            : ExperienceTone.neutral),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(title,
                              style: theme.textTheme.titleSmall?.copyWith(
                                color: active
                                    ? theme.colorScheme.primary
                                    : available
                                        ? theme.colorScheme.onSurface
                                        : theme.colorScheme.onSurfaceVariant,
                                fontWeight: FontWeight.w700,
                              )),
                          const SizedBox(height: 2),
                          Text(body,
                              style: theme.textTheme.bodySmall?.copyWith(
                                color: theme.colorScheme.onSurfaceVariant,
                              )),
                        ],
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
      );
    }).toList();
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        LayoutBuilder(builder: (context, constraints) {
          final inline = constraints.maxWidth >=
              660 * MediaQuery.textScalerOf(context).scale(1);
          if (inline) {
            return IntrinsicHeight(
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  for (final (index, card) in cards.indexed) ...[
                    if (index > 0) const SizedBox(width: 8),
                    Expanded(child: card),
                  ],
                ],
              ),
            );
          }
          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              for (final (index, card) in cards.indexed) ...[
                if (index > 0) const SizedBox(height: 6),
                card,
              ],
            ],
          );
        }),
        if (!hasOriginalGroup)
          Padding(
            padding: const EdgeInsets.only(top: 6),
            child: Text(
                text('原配置使用固定出口。同组预设需要原出口是策略组。',
                    'The configured exit is fixed. These presets require an original proxy group.'),
                style: theme.textTheme.bodySmall),
          ),
      ],
    );
  }
}
