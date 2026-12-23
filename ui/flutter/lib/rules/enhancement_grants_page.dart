import 'dart:async';

import 'package:flutter/foundation.dart'
    show TargetPlatform, defaultTargetPlatform, kIsWeb, setEquals;
import 'package:flutter/material.dart';
import 'package:fixnum/fixnum.dart';
import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../home/routing_policy_presentation.dart';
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
import '../design/atlas_sections.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';
import '../design/experience_strings.dart';
import '../design/netpilot_haptics.dart';
import '../design/technical_details.dart';
import 'daily_rule_draft.dart';
import 'ordinary_traffic_scope.dart';
import 'routing_layout.dart';

part 'ordinary_traffic_setup_view.dart';
part 'ordinary_route_visuals.dart';
part 'daily_rule_selection.dart';
part 'grant_quick_presets.dart';
part 'ordinary_backup_picker.dart';
part 'restore_routing_view.dart';

String _grantEndpoint(BuildContext context, String host, int port,
    String protocol, String family) {
  return '${formatHostPort(host, port)} · ${protocol.toUpperCase()} · ${targetAddressFamily(context, family)}';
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
  'preview_enhancement_grant.review.background_scope',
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

typedef _GrantRuleKey = ({
  String space,
  int index,
  String fingerprint,
  String adapter,
  String adapterKind,
  bool adapterIsGroup,
});
typedef _GrantGroupCatalog = ({int total, Set<String> names});
typedef _GrantDraft = ({
  pb.PreviewEnhancementGrantRequest request,
  pb.ReadEnhancementGrantChoicesResponse? binding,
  EnhancementGrantAuthorityToken? authority,
  _GrantGroupCatalog? otherGroups,
});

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
      this.showPresetsFirst = false,
      this.currentPolicyName,
      this.currentPolicyId,
      this.onOpenRoutingPolicy,
      this.onOpenAppScope,
      this.restoreGrantSha256,
      this.ordinaryTraffic = false,
      this.onOrdinarySetupFinished,
      this.suggestedRule,
      this.openAdvanced,
      this.authority,
      this.authorityToken,
      this.observedRuntime,
      this.connectionControlsBuilder,
      this.haptics = const NetPilotHaptics(),
      this.nowMs,
      super.key})
      : assert(!ordinaryTraffic || initialTarget == null),
        assert(!targetOnly || initialTarget != null),
        assert(restoreGrantSha256 == null || !targetOnly && !ordinaryTraffic),
        assert(onOrdinarySetupFinished == null || ordinaryTraffic);
  final bool ordinaryTraffic;
  final VoidCallback? onOrdinarySetupFinished;
  final bool targetOnly;
  final bool showPresetsFirst;
  final String? currentPolicyName, currentPolicyId;
  final VoidCallback? onOpenRoutingPolicy, onOpenAppScope;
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

  /// Latest display-only status from the existing tunnel observer. Never a
  /// source of authority, permission choices or consent.
  final TunnelRuntimeView? observedRuntime;
  final ConnectionControlsBuilder? connectionControlsBuilder;
  final NetPilotHaptics haptics;
  final int Function()? nowMs;
  @override
  State<EnhancementGrantsPage> createState() => _EnhancementGrantsPageState();
}

class _EnhancementGrantsPageState extends State<EnhancementGrantsPage> {
  final _editorScrollController = ScrollController();
  final _savedPermissionsKey = GlobalKey();
  final _permissionDetailsKey = GlobalKey();
  final _firstPermissionFocus = FocusNode();
  final _presetFocus = {
    for (final preset in _GrantPreset.values) preset: FocusNode()
  };
  bool _editingBoundaries = false;
  bool _showGroupChoices = false;
  pb.ReadEnhancementGrantsResponse? _desired;
  pb.ReadEnhancementGrantChoicesResponse? _choices;
  pb.EnhancementGrantReview? _review;
  TunnelStatusView? _tunnel;
  pb.EnhancementGrantTargetChoice? _selectedTarget;
  pb.ReadEnhancementGrantChoicesResponse? _groups;
  final _otherGroups = <String>{};
  final _draftOtherGroups = <String>{};
  _GrantActivity? _activity;
  bool _waitingForEntrance = true;
  bool? _quickFirst;
  late final VoidCallback _cancelInitialRead;
  bool get _busy => _waitingForEntrance || _activity != null;
  common.MutationRef? _submittedGrant;
  common.MutationRef? _lastSaveFeedback;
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
  int _ownerEpoch = 0;
  int? _lastSourceReadUnixMs;
  _GrantInvalidation? _invalidation;
  bool get _snapshotStale => _invalidation != null;
  Timer? _deadlineTimer;
  StateSetter? _reviewSheetSetState;
  ModalRoute<void>? _reviewSheetRoute;
  String? _draftScopeLabel;
  String? _draftGroupName;
  _GrantRuleKey? _draftRuleKey;
  pb.EnhancementGrantTargetReference? _draftTargetRef;
  int _draftPageOffset = 0;
  // A preview may expire while the selected group/rule remains editable.
  // Require a fresh binding check before the next user-requested preview.
  bool _reviewNeedsRefresh = false;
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

  pb.EnhancementGrantRuleChoice? get _originalRule =>
      _selectedTarget?.rule ??
      _choices?.rules
          .where((r) => r.bindingOrdinal == _selectedRule)
          .singleOrNull;

  bool get _hasOriginalGroup =>
      _selectedGroup != null || _originalRule?.adapterIsGroup == true;
  bool get _directOrigin =>
      !_hasOriginalGroup &&
      _originalRule?.adapterKind.toLowerCase() == 'direct';
  bool get _directMatch {
    final rule = _originalRule;
    return _selectedTarget == null &&
        _selectedRule != null &&
        rule != null &&
        rule.ruleSpace == 'main' &&
        rule.kind.toUpperCase() == 'MATCH' &&
        rule.value.isEmpty &&
        rule.originalAdapter == 'DIRECT';
  }

  bool get _allowsTls =>
      (_selectedTarget == null || _selectedTarget!.target.protocol == 'tcp') &&
      !(_originalRule?.kind.toUpperCase() == 'NETWORK' &&
          _originalRule?.value.toLowerCase() == 'udp');

  Iterable<pb.EnhancementGrantGroupChoice> get _eligibleBackups {
    final groups = _groups;
    if (!_directOrigin ||
        groups == null ||
        groups.catalogIdentitySha256 != _choices?.catalogIdentitySha256 ||
        groups.configurationRevision != _choices?.configurationRevision ||
        groups.sourceStateVersion != _choices?.sourceStateVersion) {
      return const [];
    }
    return groups.groups
        .where(_directMatch ? _eligibleMatchBackup : _eligibleProxyBackup);
  }

  pb.EnhancementGrantGroupChoice? get _quickBackup {
    final candidates = _eligibleBackups;
    if (_directMatch) {
      // The catalog order is not a user preference. Never expand a
      // multi-group or unconfirmed draft into an implicit backup choice.
      final selected = _otherGroups.singleOrNull;
      if (selected != null) {
        return candidates.where((g) => g.name == selected).singleOrNull;
      }
      return _otherGroups.isEmpty && _draftOtherGroups.isEmpty
          ? candidates.singleOrNull
          : null;
    }
    return _preferredGroup(candidates) ?? candidates.firstOrNull;
  }

  bool get _fastestAvailable =>
      _hasScope && (!_directOrigin || _eligibleBackups.isNotEmpty);
  bool get _missingDirectBackup =>
      _directOrigin &&
      _directToProxy &&
      !_eligibleBackups.any((g) => _otherGroups.contains(g.name));

  bool get _backgroundScope =>
      !kIsWeb &&
      defaultTargetPlatform == TargetPlatform.android &&
      _hasScope &&
      _allowsTls &&
      (_selectedTarget == null || _selectedTarget!.target.kind == 'domain') &&
      (_selectedGroup != null ||
          (_originalRule?.kind.toUpperCase() == 'MATCH' &&
              _originalRule?.ruleSpace == 'main' &&
              (_hasOriginalGroup || _directOrigin)));

  bool get _backgroundPair =>
      _backgroundScope &&
      (_directOrigin
          ? _directToProxy && !_missingDirectBackup && _otherGroups.length == 1
          : _proxyToDirect);

  pb.EnhancementGrantPermissionIntent get _permissionIntent =>
      pb.EnhancementGrantPermissionIntent(
          withinOriginalGroup: _within,
          directToProxy: _directToProxy && !_missingDirectBackup,
          proxyToDirect: _proxyToDirect,
          otherGroupNames: _otherGroups.toList()..sort(),
          activeProbe: _activeProbe && _backgroundPair,
          backgroundHandshake: _activeProbe && _backgroundPair ? true : null,
          hedge: _hedge);

  bool get _fastestAllowsRace {
    if (!_hasScope || !_allowsTls) return false;
    if (_directOrigin) return _eligibleBackups.isNotEmpty;
    final group = _selectedGroup ?? _originalRule?.originalAdapter;
    final original = _groups?.groups.where((g) => g.name == group).singleOrNull;
    return !_hasOriginalGroup || original?.effectiveMemberCount != 0;
  }

  pb.EnhancementGrantPermissionIntent? _presetIntent(_GrantPreset preset,
      {pb.EnhancementGrantGroupChoice? chosen}) {
    final fastest = preset == _GrantPreset.fastest;
    if (fastest && !_fastestAvailable) return null;
    final backup = fastest ? (chosen ?? _quickBackup) : null;
    if (fastest && _directOrigin && backup == null) return null;
    return pb.EnhancementGrantPermissionIntent(
      withinOriginalGroup: _hasOriginalGroup,
      directToProxy: backup != null,
      proxyToDirect: fastest && !_directOrigin,
      otherGroupNames: [if (backup != null) backup.name],
      activeProbe: false,
      hedge: fastest && _fastestAllowsRace,
    );
  }

  _GrantPreset? get _selectedPreset {
    if (!_hasPermission) return _editingBoundaries ? _GrantPreset.custom : null;
    if (_hasScope && _draftOtherGroups.isEmpty) {
      final intent = _permissionIntent;
      for (final preset in [_GrantPreset.safe, _GrantPreset.fastest]) {
        if (intent == _presetIntent(preset)) return preset;
      }
    }
    return _GrantPreset.custom;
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
      _canReviewRule(row.rule);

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
    _cancelInitialRead = runAfterRouteTransition(context, () {
      setState(() => _waitingForEntrance = false);
      _load();
    });
  }

  @override
  void dispose() {
    _cancelInitialRead();
    _readEpoch++;
    _deadlineTimer?.cancel();
    _editorScrollController.dispose();
    _firstPermissionFocus.dispose();
    for (final focus in _presetFocus.values) {
      focus.dispose();
    }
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
        oldWidget.targetOnly != widget.targetOnly ||
        oldWidget.ordinaryTraffic != widget.ordinaryTraffic ||
        oldWidget.restoreGrantSha256 != widget.restoreGrantSha256 ||
        oldWidget.operations != widget.operations;
    if (ownerChanged) {
      _quickFirst = null;
      _ownerEpoch++;
      _readEpoch++;
      _retireEditedReview();
      _activity = null;
      _submittedGrant = null;
      _outcome = null;
      _outcomeSucceeded = false;
      _error = null;
      _errorCause = null;
      _desired = null;
    }
    final authorityChanged = _observeAuthority();
    if (oldWidget
            .observedRuntime?.monitor?.scopedEnhancement?.validUntilUnixMs !=
        widget.observedRuntime?.monitor?.scopedEnhancement?.validUntilUnixMs) {
      _scheduleDeadline();
    }
    if (!widget.isCurrent() || authorityChanged || ownerChanged) {
      _rememberScopeDraft();
      _clearOtherGroupSelection();
      _reviewNeedsRefresh = false;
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
        _clearScopeDraft();
        _draftOtherGroups.clear();
        _within =
            _proxyToDirect = _directToProxy = _activeProbe = _hedge = false;
        _editingBoundaries = _showGroupChoices = false;
        _tunnel = null;
        _lastSourceReadUnixMs = null;
        _ordinaryCatalogRead =
            _ordinaryPaused = _ordinarySetupSaved = _readOnConnect = false;
        _dailyDraft = null;
        _dailyRuleCatalog = null;
        _dailyRules = const [];
        _targets = widget.initialTarget != null;
        _rules = widget.ordinaryTraffic;
        final ownerEpoch = _ownerEpoch;
        final sheet = _reviewSheetRoute;
        WidgetsBinding.instance.addPostFrameCallback((_) {
          if (sheet != null && sheet.isActive) {
            sheet.navigator?.removeRoute(sheet);
          }
          if (_current && ownerEpoch == _ownerEpoch) unawaited(_load());
        });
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
    final choices = _choices;
    if (choices == null || !_hasScope) return;
    final target = _selectedTarget;
    final rule = _originalRule;
    _draftGroupName = _selectedGroup;
    _draftRuleKey = rule == null ? null : _ruleKey(rule);
    _draftTargetRef = target == null
        ? null
        : (pb.EnhancementGrantTargetReference(
            observationRef: target.observationRef,
            target: target.target.deepCopy(),
          )..freeze());
    _draftPageOffset = _choicePageOffset(choices);
    _draftScopeLabel = target != null
        ? '${formatHostPort(target.target.value, target.target.port)} · ${targetMatchedRuleTitle(context, target.rule.kind, target.rule.value)}'
        : rule != null
            ? '${targetMatchedRuleTitle(context, rule.kind, rule.value)} → ${rule.originalAdapter}'
            : _selectedGroup;
  }

  void _clearScopeDraft() {
    _draftGroupName = null;
    _draftRuleKey = null;
    _draftTargetRef = null;
    _draftScopeLabel = null;
    _draftPageOffset = 0;
    _reviewNeedsRefresh = false;
  }

  _GrantRuleKey _ruleKey(pb.EnhancementGrantRuleChoice rule) => (
        space: rule.ruleSpace,
        index: rule.ruleIndex,
        fingerprint: rule.ruleFingerprint,
        adapter: rule.originalAdapter,
        adapterKind: rule.adapterKind,
        adapterIsGroup: rule.adapterIsGroup,
      );

  int _choicePageOffset(pb.ReadEnhancementGrantChoicesResponse page) =>
      page.nextOffset -
      page.groups.length -
      page.rules.length -
      page.targets.length;

  Object? _findDraftScope(pb.ReadEnhancementGrantChoicesResponse choices) {
    if (_draftTargetRef case final ref?) {
      if (!choices.targetReviewSupported) return null;
      return _targetChoices(choices)
          .where((row) =>
              row.observationRef == ref.observationRef &&
              row.target == ref.target &&
              row.hasRule() &&
              _ruleKey(row.rule) == _draftRuleKey &&
              _canReviewRule(row.rule) &&
              row.validUntilUnixMs.toInt() > _nowMs)
          .singleOrNull;
    }
    if (_draftRuleKey != null) {
      return choices.rules
          .where((row) => _ruleKey(row) == _draftRuleKey && _canReviewRule(row))
          .singleOrNull;
    }
    return choices.groups
        .where((row) => row.name == _draftGroupName && _eligibleGroup(row))
        .singleOrNull;
  }

  void _clearOtherGroupSelection() {
    // Keep intent separately from the groups validated for Preview.
    _draftOtherGroups.addAll(_otherGroups);
    _otherGroups.clear();
  }

  _GrantGroupCatalog? get _otherGroupCatalog {
    final choices = _choices;
    final groups = _groups;
    if (choices == null ||
        groups == null ||
        choices.configurationRevision != groups.configurationRevision ||
        choices.sourceStateVersion != groups.sourceStateVersion ||
        choices.catalogIdentitySha256 != groups.catalogIdentitySha256) {
      return null;
    }
    return (
      total: groups.totalChoices,
      names: groups.groups.map((row) => row.name).toSet(),
    );
  }

  bool _restoreDraft(_GrantDraft draft) {
    final names = draft.request.permissions.otherGroupNames.toSet();
    if (draft.binding == null ||
        draft.binding != _knownSelectedBinding(draft.request) ||
        !setEquals(names, _draftOtherGroups)) {
      return false;
    }
    if (names.isNotEmpty) {
      final old = draft.otherGroups;
      final fresh = _otherGroupCatalog;
      if (old == null ||
          fresh == null ||
          old.total != fresh.total ||
          !setEquals(old.names, fresh.names)) {
        return false;
      }
    }
    _otherGroups.addAll(names);
    if (!_sameDraftInputs(draft.request, _previewDraft(_choices!))) {
      _otherGroups.clear();
      return false;
    }
    _draftOtherGroups.clear();
    return true;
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

  // Execution status describes the latest runtime sample only. It has no
  // bearing on an issued review or the lifetime of a saved permission.
  ScopedEnhancementExecutionStatusView? get _runtimeStatus {
    if (!_sourceCurrent || _snapshotStale) return null;
    // A foreground scope read can be newer than the home controller's
    // cached sample. Only compare observations inside the same authority.
    final observed = widget.observedRuntime;
    final local = _tunnel?.runtime;
    final newest = observed == null ||
            (local?.observedAt ?? 0) > (observed.observedAt ?? 0)
        ? local
        : observed;
    final sample = newest?.monitor?.scopedEnhancement;
    if (sample == null || !sample.installed) return sample;
    final owner = _knownOwner;
    return owner != null &&
            owner.$1 == widget.profileId &&
            sample.ownerEpoch == owner.$2 &&
            sample.artifactSha256 == owner.$3
        ? sample
        : null;
  }

  bool get _targetElapsed =>
      _selectedTarget != null &&
      _selectedTarget!.validUntilUnixMs.toInt() <= _nowMs;

  bool get _deadlineElapsed =>
      _review != null && _review!.validUntilUnixMs.toInt() <= _nowMs ||
      _targetElapsed;

  _GrantDraft? _captureDraft() {
    final choices = _choices;
    if (widget.ordinaryTraffic || choices == null || !_hasScope) return null;
    final request = _previewDraft(choices)..freeze();
    return (
      request: request,
      binding: _knownSelectedBinding(request),
      authority: _sourceAuthority,
      otherGroups: _otherGroupCatalog,
    );
  }

  void _invalidateSnapshot({_GrantInvalidation? reason}) {
    if (!mounted) return;
    final invalidation = !_sourceCurrent
        ? _GrantInvalidation.configuration
        : reason ??
            (!_deadlineElapsed
                ? _GrantInvalidation.configuration
                : _GrantInvalidation.expired);
    // Retire the exact review immediately, but keep the form interactive.
    // An expired observation must instead be selected again from fresh data.
    if (invalidation == _GrantInvalidation.expired &&
        !_targetElapsed &&
        _choices != null &&
        _hasScope) {
      setState(() {
        _review = null;
        _reviewSnapshot = null;
        _reviewNeedsRefresh = true;
      });
      _scheduleDeadline();
      _updateReviewSheet();
      return;
    }
    _reviewNeedsRefresh = false;
    _rememberScopeDraft();
    _clearOtherGroupSelection();
    _deadlineTimer?.cancel();
    _deadlineTimer = null;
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

  bool get _canRefreshExpiredDraft =>
      _reviewNeedsRefresh &&
      !_busy &&
      _sourceCurrent &&
      !_snapshotStale &&
      !_targetElapsed &&
      _mayRead &&
      _hasScope &&
      _hasPermission &&
      _tunnel?.lifecycle.state == TunnelLifecycleStateView.running &&
      _tunnel?.lifecycle.profileId == widget.profileId &&
      _tunnel?.runtime.monitor?.connectionState ==
          RuntimeMonitorConnectionStateView.connected &&
      _knownOwner?.$1 == widget.profileId;

  Future<void> _refreshAndPreview() async {
    if (_canRefreshExpiredDraft) await _load(previewAfterRefresh: true);
  }

  void _scheduleDeadline() {
    _deadlineTimer?.cancel();
    _deadlineTimer = null;
    if (!mounted || _snapshotStale) return;
    final sample = _runtimeStatus;
    final now = _nowMs;
    final deadlines = <int>[
      if (sample != null && sample.installed && sample.validUntilUnixMs > now)
        sample.validUntilUnixMs,
      if (_review != null) _review!.validUntilUnixMs.toInt(),
      if (_selectedTarget != null) _selectedTarget!.validUntilUnixMs.toInt(),
    ]..sort();
    if (deadlines.isEmpty) return;
    // One timer only, bounded to five minutes per wake. It never reads the
    // network, refreshes authority, probes or submits an operation.
    final delay = (deadlines.first - now).clamp(0, 300000);
    _deadlineTimer = Timer(Duration(milliseconds: delay), () {
      _deadlineTimer = null;
      if (!mounted) return;
      if (!_sourceCurrent || _deadlineElapsed) {
        _invalidateSnapshot();
      } else {
        // Retire only the stale display (including the UDP indicator). No
        // read, navigation, draft reset or implicit preview on a timer.
        setState(() {});
        _scheduleDeadline();
      }
    });
  }

  Future<pb.ReadEnhancementGrantChoicesResponse> _loadDraftPage(
      pb.ReadEnhancementGrantChoicesRequest request,
      pb.ReadEnhancementGrantChoicesResponse first,
      bool Function() isCurrent,
      bool Function() takePage) async {
    if (_draftScopeLabel == null ||
        _findDraftScope(first) != null ||
        first.nextOffset >= first.totalChoices) {
      return first;
    }
    Future<pb.ReadEnhancementGrantChoicesResponse?> readPage(int offset) async {
      if (!isCurrent() || !takePage()) return null;
      final next = request.deepCopy()
        ..offset = offset
        ..expectedStateVersion = first.sourceStateVersion.deepCopy();
      if (_targets) next.expectedChoicesRevision = first.choicesRevision;
      final page = await widget.client.choices(next);
      if (!isCurrent()) return null;
      if (page.sourceStateVersion != first.sourceStateVersion ||
          page.catalogIdentitySha256 != first.catalogIdentitySha256 ||
          page.totalChoices != first.totalChoices ||
          _choicePageOffset(page) != offset ||
          page.nextOffset <= offset ||
          page.nextOffset > first.totalChoices) {
        throw const FormatException('Permission scope changed between pages');
      }
      return page;
    }

    // Refresh the catalog from page zero, then try the user's last page first.
    final preferred = _draftPageOffset >= first.nextOffset &&
            _draftPageOffset < first.totalChoices
        ? await readPage(_draftPageOffset)
        : null;
    if (preferred != null && _findDraftScope(preferred) != null) {
      return preferred;
    }
    var offset = first.nextOffset;
    while (offset < first.totalChoices) {
      final page = preferred != null && _choicePageOffset(preferred) == offset
          ? preferred
          : await readPage(offset);
      if (page == null) break;
      if (_findDraftScope(page) != null) return page;
      offset = page.nextOffset;
    }
    return first;
  }

  Future<pb.ReadEnhancementGrantChoicesResponse?> _loadGrantGroups(
      pb.ReadEnhancementGrantChoicesRequest source,
      pb.ReadEnhancementGrantChoicesResponse choices,
      List<pb.EnhancementGrantRuleChoice> dailyRules,
      bool Function() isCurrent) async {
    if (!_targets && !_rules) return choices;
    if (widget.ordinaryTraffic) {
      final fallback = _ordinaryChoice(choices);
      if (fallback == null ||
          !fallback.adapterIsGroup &&
              fallback.originalAdapter != 'DIRECT' &&
              !dailyRules.any((r) => selectableDailyRule(r, fallback))) {
        return null;
      }
    }
    final request = pb.ReadEnhancementGrantChoicesRequest(
        profileId: source.profileId,
        expectedStateVersion: choices.sourceStateVersion,
        expectedConfigurationRevision: choices.configurationRevision,
        expectedArtifactSha256: source.expectedArtifactSha256,
        expectedOwnerEpoch: source.expectedOwnerEpoch,
        kind: pb.EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_GROUP,
        limit: 128);
    return widget.ordinaryTraffic
        ? ordinaryTrafficGroups(
            widget.client, request, choices.catalogIdentitySha256, isCurrent)
        : widget.client.choices(request);
  }

  Future<void> _load(
      {int? offset,
      bool previewAfterRefresh = false,
      _GrantPreset? fromPreset}) async {
    if (_busy || !_current) return;
    _observeAuthority();
    var preparePreview = false;
    // Includes the saved page when it is not page zero. Share the budget across source retries.
    var remainingDraftPages = 8;
    final previousChoices = _choices;
    final previousOwner = _knownOwner;
    final previousSession = _tunnel?.lifecycle.sessionCursor;
    final draft = offset == null && (previewAfterRefresh || _reviewNeedsRefresh)
        ? _captureDraft()
        : null;
    if (previewAfterRefresh && draft == null) return;
    final epoch = ++_readEpoch;
    final authorityRevision = _authorityRevision;
    final authorityAtRead = widget.authorityToken?.call();
    final draftRevision = _draftRevision;
    bool sourceUnchanged() =>
        widget.authorityToken == null ||
        authorityAtRead != null &&
            authorityRevision == _authorityRevision &&
            widget.authorityToken!() == authorityAtRead;
    _rememberScopeDraft();
    if (!previewAfterRefresh) _clearOtherGroupSelection();
    if (offset != null) _clearScopeDraft();
    _deadlineTimer?.cancel();
    _deadlineTimer = null;
    setState(() {
      _activity = _GrantActivity.loading;
      if (widget.ordinaryTraffic) {
        _ordinaryCatalogRead = false;
        _desired = null;
        _directToProxy = _proxyToDirect = _hedge = false;
        _otherGroups.clear();
      }
      // A failed source refresh must not leave the previous review actionable.
      // Core still enforces its CAS, but the page also requires a fresh review.
      _review = null;
      _reviewSnapshot = null;
      // Keep the disabled editor in place during a user-requested recheck.
      if (!previewAfterRefresh) {
        _choices = null;
        _selectedGroup = null;
        _selectedRule = null;
        _selectedTarget = null;
        _groups = null;
      }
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
      pb.ReadEnhancementGrantChoicesResponse? groups;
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
              offset: offset ?? 0,
              limit: _pageSize,
              target: _targets && widget.initialTarget != null
                  ? enhancementCacheTarget(widget.initialTarget!)
                  : null,
              expectedChoicesRevision: _targets && offset != null && offset > 0
                  ? previousChoices?.choicesRevision
                  : null);
          if (widget.ordinaryTraffic) {
            choices = await ordinaryTrafficRulePage(widget.client, request,
                () => _current && epoch == _readEpoch && sourceUnchanged(),
                onRules: (rows) => dailyRules = rows);
          } else {
            final page = await widget.client.choices(request);
            choices = offset != null
                ? page
                : await _loadDraftPage(
                    request,
                    page,
                    () => _current && epoch == _readEpoch && sourceUnchanged(),
                    () => remainingDraftPages-- > 0);
          }
          if (!_current || epoch != _readEpoch) return;
          if (!sourceUnchanged()) {
            _invalidateSnapshot();
            return;
          }
          // A group read can race a telemetry update just like a rule page.
          // Restart the complete catalog under the same single retry budget.
          if (choices != null) {
            groups = await _loadGrantGroups(request, choices, dailyRules,
                () => _current && epoch == _readEpoch && sourceUnchanged());
          }
          break;
        } on NetPilotControlV1Exception catch (e) {
          if (!_current || epoch != _readEpoch) return;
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
          choices = null;
          groups = null;
          dailyRules = const [];
          source = await widget.loadSource();
          sourceReadUnixMs = _nowMs;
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
        if (previewAfterRefresh) _clearOtherGroupSelection();
        _choices = usable ? choices : null;
        _groups = usable ? groups : null;
        _review = null;
        _selectedGroup = null;
        _selectedRule = null;
        _selectedTarget = null;
        if (_choices case final fresh? when !widget.ordinaryTraffic) {
          switch (_findDraftScope(fresh)) {
            case pb.EnhancementGrantGroupChoice(:final name):
              _selectedGroup = name;
            case pb.EnhancementGrantRuleChoice(:final bindingOrdinal):
              _selectedRule = bindingOrdinal;
            case final pb.EnhancementGrantTargetChoice target:
              _selectedTarget = target;
          }
          _constrainPermissionsToScope();
          final session = source.tunnel.lifecycle.sessionCursor;
          final restored = _hasScope &&
              draft != null &&
              authorityRevision == _authorityRevision &&
              draftRevision == _draftRevision &&
              draft.authority == currentAuthority &&
              previousOwner != null &&
              previousOwner == _knownOwner &&
              previousSession != null &&
              previousSession.opaqueId == session?.opaqueId &&
              previousSession.generation == session?.generation &&
              source.tunnel.runtime.monitor?.connectionState ==
                  RuntimeMonitorConnectionStateView.connected &&
              _restoreDraft(draft);
          preparePreview = previewAfterRefresh && restored;
          if (previewAfterRefresh &&
              !restored &&
              _hasScope &&
              _draftOtherGroups.isEmpty) {
            // A matching label is not evidence of the same group members.
            // Require the user to select a changed binding explicitly.
            _selectedGroup = null;
            _selectedRule = null;
            _selectedTarget = null;
          }
          if (_hasScope && _draftOtherGroups.isNotEmpty) {
            _editingBoundaries = true;
          }
        }
        _reviewNeedsRefresh = false;
        // A missing draft stays unselected until the user chooses a scope.
        if (!_targets &&
            !_rules &&
            offset == null &&
            _choices != null &&
            _draftScopeLabel == null &&
            !_hasPermission &&
            _draftOtherGroups.isEmpty) {
          _selectedGroup = _preferredGroup(_choices!.groups)?.name;
        }
        if (widget.targetOnly &&
            offset == null &&
            _draftScopeLabel == null &&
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
            preparePreview = _hasPermission &&
                _mayReview &&
                !_usesDailyRuleSelection(_dailyCatalog(rule),
                    hasDefaultPermissions: false);
          }
        }
        _error = null;
      });
      _scheduleDeadline();
    } catch (e) {
      if (mounted && epoch == _readEpoch) {
        if (previewAfterRefresh) {
          _scheduleDeadline();
        }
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
    if (preparePreview &&
        _current &&
        epoch == _readEpoch &&
        draftRevision == _draftRevision) {
      await _preview(
          fromPreset: fromPreset, sourceRechecked: previewAfterRefresh);
    }
  }

  void _changePermission(VoidCallback change) {
    setState(() {
      change();
      if (!_backgroundPair) _activeProbe = false;
      _retireEditedReview();
    });
    _scheduleDeadline();
  }

  Future<void> _chooseBackup({required bool preview}) async {
    final options = _eligibleBackups.toList(growable: false);
    final names = {
      for (final row in options) row.name: row.effectiveMemberCount
    };
    if (options.isEmpty || names.length != options.length) return;
    final revision = _draftRevision;
    final epoch = _readEpoch;
    final authority = _authorityRevision;
    final groups = _groups;
    final choice = await _pickOrdinaryBackup(context,
        groups: names.keys.toList(growable: false),
        selected: _quickBackup?.name,
        memberCounts: names);
    if (!mounted ||
        !_current ||
        _busy ||
        choice?.group == null ||
        _draftRevision != revision ||
        _readEpoch != epoch ||
        authority != _authorityRevision ||
        !_sourceCurrent ||
        _snapshotStale ||
        !identical(_groups, groups) ||
        !_directMatch) {
      return;
    }
    final picked =
        _eligibleBackups.where((g) => g.name == choice!.group).singleOrNull;
    if (picked == null || !options.contains(picked)) return;
    _selectPreset(_GrantPreset.fastest, preview: preview, chosen: picked);
  }

  void _selectPreset(_GrantPreset preset,
      {bool preview = false, pb.EnhancementGrantGroupChoice? chosen}) {
    if (_busy || !_mayRead || !_current) return;
    if (preset == _GrantPreset.custom) {
      setState(() => _editingBoundaries = true);
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (!mounted) return;
        if (_permissionDetailsKey.currentContext case final details?) {
          if (_firstPermissionFocus.context != null) {
            _firstPermissionFocus.requestFocus();
          }
          Scrollable.ensureVisible(details,
              duration: ExperienceMotion.transition(context));
        }
      });
      return;
    }
    if (!_sourceCurrent ||
        _snapshotStale ||
        !_hasScope ||
        (preset == _GrantPreset.safe && !_hasOriginalGroup)) {
      return;
    }
    if (_deadlineElapsed) {
      _invalidateSnapshot();
      if (!_reviewNeedsRefresh) return;
    }
    if (preset == _GrantPreset.fastest &&
        _directMatch &&
        chosen == null &&
        (_quickBackup == null || !preview && _eligibleBackups.length > 1)) {
      unawaited(_chooseBackup(preview: preview));
      return;
    }
    final intent = _presetIntent(preset, chosen: chosen);
    if (intent == null) return;
    setState(() {
      if (_permissionIntent != intent || _draftOtherGroups.isNotEmpty) {
        _retireEditedReview();
      }
      _editingBoundaries = false;
      _within = intent.withinOriginalGroup;
      _otherGroups
        ..clear()
        ..addAll(intent.otherGroupNames);
      _draftOtherGroups.clear();
      _proxyToDirect = intent.proxyToDirect;
      _directToProxy = intent.directToProxy;
      _activeProbe = intent.activeProbe && intent.backgroundHandshake;
      _hedge = intent.hedge;
    });
    _scheduleDeadline();
    if (preview) unawaited(_preview(fromPreset: preset));
  }

  void _selectScope(
      {String? group, int? rule, pb.EnhancementGrantTargetChoice? target}) {
    if (!_editingBoundaries &&
        (_selectedGroup != group ||
            _selectedRule != rule ||
            _selectedTarget != target)) {
      // A scenario was chosen for one binding. Changing the scope starts a
      // fresh scenario; only explicitly edited custom drafts carry forward.
      _within = _proxyToDirect = _directToProxy = _activeProbe = _hedge = false;
      _otherGroups.clear();
      _draftOtherGroups.clear();
    }
    _clearScopeDraft();
    // A different target or rule always needs a fresh, visible choice.
    _activeProbe = false;
    _selectedGroup = group;
    _selectedRule = rule;
    _selectedTarget = target;
    _showGroupChoices = false;
    _constrainPermissionsToScope();
    _clearOtherGroupSelection();
    _retireEditedReview();
  }

  void _constrainPermissionsToScope() {
    if (!_hasScope) return;
    if (!_hasOriginalGroup) _within = false;
    if (_directOrigin) {
      _proxyToDirect = false;
    } else {
      _directToProxy = false;
    }
    if (!_allowsTls) _hedge = false;
    if (!_backgroundPair) _activeProbe = false;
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
          permissions: _permissionIntent);

  (String, String, String)? get _knownOwner {
    final owner = _tunnel?.runtime.monitor?.routeAuthoritySource;
    return owner == null
        ? null
        : (owner.profileId, owner.ownerEpoch, owner.artifactSha256);
  }

  pb.ReadEnhancementGrantChoicesResponse? _knownSelectedBinding(
          pb.PreviewEnhancementGrantRequest draft) =>
      _selectionProof(draft, _choices, _groups);

  pb.ReadEnhancementGrantChoicesResponse? _selectionProof(
      pb.PreviewEnhancementGrantRequest draft,
      pb.ReadEnhancementGrantChoicesResponse? choices,
      pb.ReadEnhancementGrantChoicesResponse? groups) {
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
      final rows = groups?.groups.where((row) => row.name == name).toList();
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

  Future<void> _preview(
      {_GrantPreset? fromPreset, bool sourceRechecked = false}) async {
    if (_busy ||
        !_sourceCurrent ||
        !_mayRead ||
        _snapshotStale ||
        _choices == null ||
        !_hasPermission ||
        _missingDirectBackup ||
        !_hasScope) {
      return;
    }
    if (_deadlineElapsed) {
      _invalidateSnapshot();
      if (!_reviewNeedsRefresh) return;
    }
    final c = _choices!;
    final request = _previewDraft(c)..freeze();
    final epoch = _readEpoch;
    bool currentPreview() => _current && epoch == _readEpoch;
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
        await _showReview(retained);
      } else {
        _invalidateSnapshot();
      }
      return;
    }
    // Re-read on a deliberate Preview tap when the source has aged. Never
    // silently replace a retained review, even if the runtime sample rolls over.
    final source = _tunnel?.runtime.monitor?.scopedEnhancement;
    if (!sourceRechecked &&
        !widget.ordinaryTraffic &&
        (_reviewNeedsRefresh ||
            source != null &&
                source.installed &&
                source.validUntilUnixMs <= _nowMs)) {
      await _load(previewAfterRefresh: true, fromPreset: fromPreset);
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
    _updateReviewSheet();
    _GrantReviewSnapshot? snapshotToShow;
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
        if (!currentPreview()) return;
        // Preview is read-only. A newer telemetry generation may justify one
        // fresh read and preview of the SAME selected binding and permissions.
        // Never retry Confirm, unknown transport outcomes or unchanged state.
        if (error.code != common.ErrorCode.ERROR_CODE_CONFLICT ||
            error.origin != common.ErrorOrigin.ERROR_ORIGIN_CORE ||
            bindingAtSend == null ||
            (request.permissions.otherGroupNames.isNotEmpty &&
                _otherGroupCatalog == null)) {
          rethrow;
        }
        if (_draftRevision != draftRevision ||
            _choices == null ||
            !_sameDraftInputs(request, _previewDraft(_choices!)) ||
            bindingAtSend != _knownSelectedBinding(request)) {
          return;
        }
        final source = await widget.loadSource();
        if (!currentPreview()) return;
        final sourceReadUnixMs = _nowMs;
        if (!_sourceCurrent ||
            _snapshotStale ||
            _deadlineElapsed ||
            _authorityRevision != originalAuthorityRevision) {
          _invalidateSnapshot();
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
        final offset = _choicePageOffset(c);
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
            limit: _pageSize,
            target: targetKind && widget.initialTarget != null
                ? enhancementCacheTarget(widget.initialTarget!)
                : null,
            expectedChoicesRevision:
                targetKind && offset > 0 ? c.choicesRevision : null);
        final fresh = widget.ordinaryTraffic
            ? await ordinaryTrafficRulePage(
                widget.client,
                refreshRequest,
                () =>
                    currentPreview() &&
                    _sourceCurrent &&
                    _draftRevision == draftRevision)
            : await widget.client.choices(refreshRequest);
        if (!currentPreview()) return;
        if (fresh == null) {
          _invalidateSnapshot();
          return;
        }
        if (_draftRevision != draftRevision ||
            _choices == null ||
            !_sameDraftInputs(request, _previewDraft(_choices!)) ||
            bindingAtSend != _knownSelectedBinding(request)) {
          return;
        }
        // A telemetry generation may change while the picker is open.
        // Re-read the original rule and the exact selected backup descriptors
        // at the SAME new generation before the sole read-only retry. Never
        // infer that a name, code or group count is proof of identity.
        final needsGroups = request.permissions.otherGroupNames.isNotEmpty;
        final refreshedGroups = needsGroups
            ? await _loadGrantGroups(
                refreshRequest,
                fresh,
                _dailyRules,
                () =>
                    currentPreview() &&
                    _sourceCurrent &&
                    _draftRevision == draftRevision)
            : request.hasGroup()
                ? fresh
                : null;
        if (!currentPreview() ||
            _draftRevision != draftRevision ||
            _choices == null ||
            !_sameDraftInputs(request, _previewDraft(_choices!)) ||
            bindingAtSend != _knownSelectedBinding(request)) {
          return;
        }
        if (needsGroups &&
            (refreshedGroups == null ||
                refreshedGroups.kind !=
                    pb.EnhancementGrantChoiceKind
                        .ENHANCEMENT_GRANT_CHOICE_KIND_GROUP ||
                refreshedGroups.profileId != fresh.profileId ||
                refreshedGroups.sourceStateVersion !=
                    fresh.sourceStateVersion ||
                refreshedGroups.configurationRevision !=
                    fresh.configurationRevision ||
                refreshedGroups.catalogIdentitySha256 !=
                    fresh.catalogIdentitySha256)) {
          rethrow;
        }
        final sameBinding =
            _selectionProof(request, fresh, refreshedGroups) == bindingAtSend;
        // A changed group must remain visibly pending for explicit review.
        if (needsGroups && !sameBinding) rethrow;
        if (!_sourceCurrent ||
            _snapshotStale ||
            _deadlineElapsed ||
            _authorityRevision != originalAuthorityRevision ||
            fresh.profileId != c.profileId ||
            fresh.kind != c.kind ||
            fresh.configurationRevision != c.configurationRevision ||
            fresh.sourceStateVersion != refreshRequest.expectedStateVersion ||
            fresh.catalogIdentitySha256 != c.catalogIdentitySha256 ||
            !sameBinding ||
            (request.hasTarget() &&
                bindingAtSend.targets.single.validUntilUnixMs.toInt() <=
                    _nowMs)) {
          _invalidateSnapshot();
          return;
        }
        // Publish only the read snapshot whose complete source and selected
        // binding passed the same checks above. Returning from review must not
        // send this older page snapshot's CAS again. Keep authority and the
        // explicit scope/permissions unchanged; Core still checks its exact CAS.
        final refreshed = fresh.deepCopy()..freeze();
        setState(() {
          _choices = refreshed;
          if (refreshedGroups != null) {
            _groups = refreshedGroups.deepCopy()..freeze();
          }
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
      if (!currentPreview()) return;
      // A callback from a previous frame can still edit while Preview awaits.
      // An edit (including ABA) retires this reply, never the user's new draft.
      if (_draftRevision != draftRevision ||
          _choices == null ||
          !_sameDraftInputs(reviewedRequest, _previewDraft(_choices!)) ||
          reviewedBinding != _knownSelectedBinding(reviewedRequest)) {
        return;
      }
      if (review.permissions.backgroundHandshake !=
              reviewedRequest.permissions.backgroundHandshake ||
          review.permissions.activeProbe !=
              reviewedRequest.permissions.activeProbe) {
        _invalidateSnapshot();
        return;
      }
      if (widget.ordinaryTraffic) {
        final rule = _ordinaryChoice(_choices);
        if (rule == null ||
            !review.scope.hasRule() ||
            !ordinaryBindingMatches(review.scope.rule, rule) ||
            !review.permissions.hasHedge() ||
            review.permissions.hedge != reviewedRequest.permissions.hedge ||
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
          !_deadlineElapsed &&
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
          _reviewNeedsRefresh = false;
          _review = snapshot.review;
          _reviewSnapshot = snapshot;
          _error = null;
        });
        _scheduleDeadline();
        snapshotToShow = snapshot;
      } else if (_current) {
        _invalidateSnapshot(
            reason:
                _deadlineElapsed || review.validUntilUnixMs.toInt() <= _nowMs
                    ? _GrantInvalidation.expired
                    : _GrantInvalidation.configuration);
      }
    } catch (e) {
      if (mounted && epoch == _readEpoch) {
        setState(() {
          _error = _readFailureMessage(e, preview: true);
          _errorCause = e;
        });
      }
    } finally {
      if (mounted && epoch == _readEpoch) {
        setState(() {
          _activity = null;
        });
        _updateReviewSheet();
      }
    }
    if (snapshotToShow != null && !widget.ordinaryTraffic) {
      await _showReview(snapshotToShow);
      if (mounted &&
          fromPreset != null &&
          _selectedPreset == fromPreset &&
          !_outcomeSucceeded &&
          ModalRoute.isCurrentOf(context) == true) {
        _presetFocus[fromPreset]!.requestFocus();
      }
    }
  }

  Future<void> _showReview(_GrantReviewSnapshot initial) async {
    if (!mounted || _reviewSheetOpen) return;
    var displayed = initial;
    final ownerEpoch = _ownerEpoch;
    _reviewSheetOpen = true;
    try {
      await showModalBottomSheet<void>(
          context: context,
          sheetAnimationStyle:
              ExperienceMotion.inspection(context) == Duration.zero
                  ? AnimationStyle.noAnimation
                  : null,
          isScrollControlled: true,
          useSafeArea: true,
          showDragHandle: false,
          backgroundColor: NetPilotTheme.canvas,
          constraints: const BoxConstraints(maxWidth: 1040),
          isDismissible: false,
          enableDrag: false,
          builder: (sheetContext) =>
              StatefulBuilder(builder: (context, update) {
                final route = ModalRoute.of<void>(sheetContext);
                if (!mounted || ownerEpoch != _ownerEpoch) {
                  WidgetsBinding.instance.addPostFrameCallback((_) {
                    if (route != null && route.isActive) {
                      route.navigator?.removeRoute(route);
                    }
                  });
                  return const SizedBox.shrink();
                }
                _reviewSheetRoute = route;
                _reviewSheetSetState = update;
                final zh = context.appLanguage == AppLanguage.zh;
                String s(String cn, String en) => zh ? cn : en;
                if (_reviewSnapshot case final fresh?
                    when identical(_review, fresh.review)) {
                  displayed = fresh;
                }
                final review = displayed.review;
                final usable = identical(_review, review) &&
                    !_snapshotStale &&
                    !_deadlineElapsed &&
                    _sourceCurrent &&
                    review.validUntilUnixMs.toInt() > _nowMs;
                final refreshable = _canRefreshExpiredDraft;
                final refreshing = _activity == _GrantActivity.loading ||
                    _activity == _GrantActivity.previewing;
                final invalidNote = refreshable
                    ? s('已保留选择。请重新预览后确认。',
                        'Choices kept. Review again before confirming.')
                    : _choices != null && _draftOtherGroups.isNotEmpty
                        ? s('请返回编辑并核对其他组。',
                            'Return to editing to review the other groups.')
                        : _choices != null && !_hasScope
                            ? s('未找到原选范围，请返回编辑并重新选择。',
                                'Previous scope not found. Return to editing and choose again.')
                            : s('预览已失效，请返回编辑。',
                                'This preview is no longer valid. Return to editing.');
                final pendingSnapshot = widget.operations.snapshot;
                final until = _grantClock(review.validUntilUnixMs.toInt());
                final readAtText = _grantClock(displayed.readAtUnixMs);
                final viewport = MediaQuery.sizeOf(context);
                final shortScreen = viewport.height <= 480;
                final session = widget.connectionControlsBuilder?.call(context,
                    localOperationInProgress: _busy, compact: true);
                final inlineSession =
                    session != null && shortScreen && viewport.width >= 560;
                final close = IconButton(
                  key: const Key('grant-review-close'),
                  tooltip: s('返回编辑', 'Return to editing'),
                  onPressed: !_busy || refreshing
                      ? () => Navigator.pop(sheetContext)
                      : null,
                  icon: const Icon(Icons.close),
                );
                return PopScope(
                    canPop: !_busy || refreshing,
                    onPopInvokedWithResult: (popped, _) {
                      if (popped &&
                          mounted &&
                          ownerEpoch == _ownerEpoch &&
                          (_activity == _GrantActivity.loading ||
                              _activity == _GrantActivity.previewing)) {
                        setState(() {
                          _readEpoch++;
                          _activity = null;
                        });
                        _scheduleDeadline();
                      }
                    },
                    child: SizedBox(
                        height: viewport.height * (shortScreen ? .98 : .88),
                        child: Column(children: [
                          if (session != null && !inlineSession) session,
                          ExperienceSheetHeader(
                            icon: Icons.verified_user_outlined,
                            title: Text(
                              shortScreen
                                  ? s('授权预览', 'Review')
                                  : s('审阅并保存授权', 'Review and save permission'),
                              key: const Key('grant-review-sheet'),
                            ),
                            trailing: inlineSession
                                ? Row(
                                    mainAxisSize: MainAxisSize.min,
                                    children: [
                                        SizedBox(width: 320, child: session),
                                        close,
                                      ])
                                : close,
                          ),
                          Expanded(
                              child: SingleChildScrollView(
                                  padding:
                                      const EdgeInsets.fromLTRB(18, 8, 18, 20),
                                  child: Column(
                                      crossAxisAlignment:
                                          CrossAxisAlignment.stretch,
                                      children: [
                                        if (widget.operations.pending
                                                    ?.isEnhancementGrant ==
                                                true &&
                                            !_ownsGrant(
                                                widget.operations.pending,
                                                displayedReview: review))
                                          TargetOperationPendingCard(
                                              coordinator: widget.operations,
                                              connectionControlsBuilder: widget
                                                  .connectionControlsBuilder),
                                        _GrantReviewSummary(
                                            review: review,
                                            ranking: _rankingContext(
                                                crossesOrRaces:
                                                    review.permissions.hedge ||
                                                        review.permissions
                                                            .directToProxy ||
                                                        review.permissions
                                                            .proxyToDirect)),
                                        const SizedBox(height: 12),
                                        ExperienceInfoStrip(
                                            child: Column(
                                                crossAxisAlignment:
                                                    CrossAxisAlignment.start,
                                                children: [
                                              Text(
                                                  '${s('预览有效至', 'Preview valid until')} $until',
                                                  key: const Key(
                                                      'grant-review-deadline'),
                                                  style: Theme.of(context)
                                                      .textTheme
                                                      .labelLarge),
                                              Text(
                                                  '${s('读取于', 'Read at')} $readAtText',
                                                  key: const Key(
                                                      'grant-review-read-at'),
                                                  style: Theme.of(context)
                                                      .textTheme
                                                      .bodySmall),
                                              Text(
                                                  s('保存时会核对线路。预览到期后仍保留你的选择。',
                                                      'Paths are checked when saving. Your choices stay in the editor when this preview expires.'),
                                                  key: const Key(
                                                      'grant-review-snapshot')),
                                            ])),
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
                                      ]))),
                          ConnectionActionDock(
                              controls: Padding(
                                  padding:
                                      const EdgeInsets.fromLTRB(16, 6, 16, 10),
                                  child: Column(
                                      mainAxisSize: MainAxisSize.min,
                                      crossAxisAlignment:
                                          CrossAxisAlignment.stretch,
                                      children: [
                                        ExperienceProgressSlot(
                                          busy: _busy,
                                          indicatorKey:
                                              const Key('grant-save-busy'),
                                          label: context.t.operationInProgress,
                                        ),
                                        if (_error != null)
                                          _errorFeedback('grant-save-error'),
                                        if (_outcome != null)
                                          Text(_outcome!,
                                              key: const Key(
                                                  'grant-save-outcome')),
                                        if (!usable &&
                                            !_busy &&
                                            _outcome == null)
                                          Semantics(
                                            liveRegion: true,
                                            child: Text(invalidNote,
                                                key: const Key(
                                                    'grant-review-invalid')),
                                          ),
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
                                                  displayedReview: review),
                                              child: Text(s('查询原操作结果',
                                                  'Query original outcome'))),
                                        if ((refreshable || refreshing) &&
                                            _outcome == null)
                                          FilledButton(
                                              key: const Key(
                                                  'grant-refresh-preview'),
                                              onPressed: refreshable
                                                  ? _refreshAndPreview
                                                  : null,
                                              child: Text(
                                                  s('重新预览', 'Review again')))
                                        else if (usable)
                                          RoutingDockAction(
                                              child: FilledButton(
                                                  key: const Key(
                                                      'grant-confirm'),
                                                  onPressed: !_busy &&
                                                          _mayReview
                                                      ? () =>
                                                          _confirmReview(review)
                                                      : null,
                                                  child: Text(
                                                      review.permissions
                                                              .backgroundHandshake
                                                          ? s('保存并允许后台比较',
                                                              'Allow checks and save')
                                                          : s('确认并保存授权',
                                                              'Confirm and save permission'),
                                                      textAlign:
                                                          TextAlign.center))),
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
      _reviewSheetRoute = null;
      _reviewSheetSetState = null;
      _reviewSheetOpen = false;
    }
  }

  void _confirmReview(pb.EnhancementGrantReview review) {
    if (!identical(_review, review)) return;
    unawaited(_submit(pb.ExecuteRequest(
        confirmEnhancementGrant: pb.ConfirmEnhancementGrantRequest(
            profileId: widget.profileId,
            reviewId: review.reviewId,
            reviewSha256: review.reviewSha256,
            expectedCollectionRevision: review.collectionRevision,
            expectedSlotRevision: review.slotRevision))));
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
    if (committed && !revoking) _confirmSaveHaptic(receipt.ref);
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
    final ownerEpoch = _ownerEpoch;
    await operations.dismissReviewed(reviewed);
    if (mounted && ownerEpoch == _ownerEpoch && committed && !revoking) {
      _markOrdinarySetupSaved();
    }
  }

  void _confirmSaveHaptic(common.MutationRef ref) {
    if (_lastSaveFeedback == ref) return;
    _lastSaveFeedback = ref;
    unawaited(widget.haptics.mediumImpact());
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
      if (intent.isEnhancementGrantConfirm) _confirmSaveHaptic(receipt!.ref);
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
      if (preview &&
          error.fieldViolations.containsKey(
              'preview_enhancement_grant.review.background_scope')) {
        return s('后台比较只适用于默认规则 MATCH。请选择这条规则或关闭后台比较后重试。',
            'Background comparison requires the default MATCH rule. Choose that rule or turn off background comparison and try again.');
      }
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
    final ownerEpoch = _ownerEpoch;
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
                      identical(_review, review) &&
                      review.validUntilUnixMs.toInt() > _nowMs &&
                      !_deadlineElapsed));
      if (!mounted || ownerEpoch != _ownerEpoch) return;
      await _finishConfirmedGrantOutcome(submittedSnapshot(),
          displayedReview:
              command.hasConfirmEnhancementGrant() ? review : null);
      if (mounted && ownerEpoch == _ownerEpoch) {
        setState(() {
          _review = null;
          _error = null;
        });
      }
    } catch (e) {
      if (mounted && ownerEpoch == _ownerEpoch) {
        setState(() {
          _error = _operationFailureMessage(submittedSnapshot());
          _errorCause = e;
        });
      }
    } finally {
      if (mounted && ownerEpoch == _ownerEpoch) {
        setState(() {
          _activity = null;
          _review = null;
        });
        _updateReviewSheet();
      }
    }
    if (_current &&
        ownerEpoch == _ownerEpoch &&
        !_pending &&
        _outcome != null) {
      await _load();
    }
  }

  Future<void> _queryPending(TargetOperationIntentSnapshotView? reviewed,
      {pb.EnhancementGrantReview? displayedReview}) async {
    if (_busy || !_pending) return;
    final ownerEpoch = _ownerEpoch;
    setState(() => _activity = _GrantActivity.querying);
    _updateReviewSheet();
    try {
      await widget.operations.refresh();
      if (!mounted || ownerEpoch != _ownerEpoch) return;
      await _finishConfirmedGrantOutcome(reviewed,
          displayedReview: displayedReview);
      if (mounted && ownerEpoch == _ownerEpoch && !_pending) {
        setState(() => _error = null);
      }
    } catch (e) {
      if (mounted && ownerEpoch == _ownerEpoch) {
        setState(() {
          _error = _operationFailureMessage(reviewed,
              displayedReview: displayedReview);
          _errorCause = e;
        });
      }
    } finally {
      if (mounted && ownerEpoch == _ownerEpoch) {
        setState(() => _activity = null);
      }
      _updateReviewSheet();
    }
    if (_current &&
        ownerEpoch == _ownerEpoch &&
        !_pending &&
        _outcome != null) {
      await _load();
    }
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
    final actual = _runtimeStatus;
    final installed = actual != null && actual.installed;
    final effective =
        installed && actual.current && actual.validUntilUnixMs > _nowMs;
    final transport = actual?.udpEnabled == true
        ? s(' · TCP 与 UDP/QUIC', ' · TCP & UDP/QUIC')
        : actual?.tcpOnly == true
            ? s(' · 仅 TCP', ' · TCP only')
            : '';
    final summary = effective
        ? s('已加载$transport', 'Loaded$transport')
        : installed && actual.current
            ? s('上次记录$transport', 'Last observed$transport')
            : actual != null && !installed
                ? s('尚未加载', 'Not loaded')
                : s('暂无最新数据', 'No recent data');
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

    return RoutingPanel(
      highlighted: true,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        spacing: 8,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            spacing: 10,
            children: [
              const ExperienceIconTile(Icons.verified_user_outlined,
                  tone: ExperienceTone.action, size: 38),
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
                            ? theme.textTheme.titleLarge
                                ?.copyWith(fontSize: 18, height: 1.42)
                            : theme.textTheme.bodySmall),
                    if (exactTarget == null)
                      Text(
                          s('只有新连接会按授权选路，已有连接保持原线路。',
                              'Permissions apply to new connections. Existing connections keep their path.'),
                          style: theme.textTheme.bodySmall?.copyWith(
                              color: theme.colorScheme.onSurfaceVariant)),
                  ],
                ),
              ),
            ],
          ),
          if (exactTarget != null)
            Text(s('针对这个目标单独授权，变更用于后续新连接。撤销后，匹配的规则或代理组仍可允许自动选路。',
                'Changes to this target’s permission affect future connections. After revocation, matching rule or proxy group permissions may still apply.')),
          if (exactTarget != null &&
              !_busy &&
              _current &&
              !_targetChoices(_choices).any(_canSelectTargetChoice))
            Text(
                s('要取得当前匹配记录，请连接这份配置，在原应用访问此目标，再点“刷新”。',
                    'For a current match, connect this profile, visit this target in the original app, then tap Refresh.'),
                key: const Key('grant-target-refresh-guide')),
          if (exactTarget == null && _lastSourceReadUnixMs != null)
            ExpansionTile(
              key: const Key('grant-runtime-details'),
              tilePadding: EdgeInsets.zero,
              childrenPadding: const EdgeInsets.only(bottom: 8),
              expandedCrossAxisAlignment: CrossAxisAlignment.start,
              minTileHeight: 48,
              dense: true,
              shape: const Border(),
              collapsedShape: const Border(),
              expansionAnimationStyle: AnimationStyle(
                  duration: ExperienceMotion.inspection(context)),
              title: Wrap(
                spacing: 10,
                runSpacing: 4,
                crossAxisAlignment: WrapCrossAlignment.center,
                children: [
                  Text(s('运行详情', 'Runtime details'),
                      style: theme.textTheme.labelLarge),
                  Text(summary,
                      key: const Key('grant-context-snapshot'),
                      style: theme.textTheme.bodySmall?.copyWith(
                          color: effective
                              ? ExperienceTone.positive
                                  .palette(theme.colorScheme)
                                  .$2
                              : theme.colorScheme.onSurfaceVariant)),
                ],
              ),
              children: [
                Text(
                    s('内核定期核对可用线路。运行状态更新不会撤销已保存的授权。',
                        'NetPilot rechecks available paths. Status updates do not revoke saved permissions.'),
                    style: theme.textTheme.bodySmall),
                const SizedBox(height: 8),
                timestamp(const Key('grant-last-read'),
                    s('范围读取时间', 'Scope read at'), _lastSourceReadUnixMs!),
                if (installed)
                  timestamp(
                      const Key('grant-status-deadline'),
                      s('本次运行状态有效至', 'Runtime sample valid until'),
                      actual.validUntilUnixMs),
              ],
            ),
          if (effective && actual.udpSniffBlocked)
            Text(s('部分 UDP/QUIC 流量的目标识别受限。',
                'Target identification is limited for some UDP/QUIC traffic.')),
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

  String _groupAfterRevoke(String name) => context.appLanguage == AppLanguage.zh
      ? '撤销这条规则后，「$name」的组授权仍保留，新连接仍可能自动选路。'
      : 'The “$name” group permission will remain. New connections may still use smart routing after you revoke this rule.';

  Widget _savedSlot(pb.EnhancementGrantSlot slot,
      {required bool enabled, bool groupRemains = false}) {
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
    final matchBackup = reviewedMatchBackup(scope, permissions);
    final permissionFlags = [
      (s('原组内', 'Within original group'), permissions.withinOriginalGroup),
      (
        matchBackup == null
            ? s('跨组', 'Across groups')
            : s('备用组内优选', 'Backup group selection'),
        permissions.otherGroups.isNotEmpty
      ),
      (s('直连→代理', 'Direct → proxy'), permissions.directToProxy),
      (s('代理→直连', 'Proxy → direct'), permissions.proxyToDirect),
      (
        permissions.activeProbe && !permissions.backgroundHandshake
            ? s('旧探测许可未启用', 'Legacy probe permission is inactive')
            : s('后台比较线路', 'Background comparison'),
        permissions.backgroundHandshake
      ),
      (s('并发尝试', 'Parallel attempts'), permissions.hedge),
    ];
    final theme = Theme.of(context);
    final imported = slot.desiredState == 'imported_pending_review';
    final title = scope.hasGroup()
        ? scope.group.name
        : scope.hasRule()
            ? targetMatchedRuleTitle(context, scope.rule.kind, scope.rule.value)
            : _grantEndpoint(context, scope.target.value, scope.target.port,
                scope.target.protocol, scope.target.family);
    return RoutingPanel(
      padding: const EdgeInsets.fromLTRB(18, 16, 18, 10),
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
              if (matchBackup != null)
                Text(s('直连与「$matchBackup」的所有可用节点',
                    'DIRECT and all eligible nodes in $matchBackup'))
              else if (permissions.otherGroups.isNotEmpty)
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
          if (groupRemains)
            Text(_groupAfterRevoke(scope.rule.originalAdapter),
                key: ValueKey(('grant-group-remains', slot.record.recordId)),
                style: theme.textTheme.bodySmall?.copyWith(
                    color: theme.colorScheme.onSurfaceVariant, height: 1.5)),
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

  Widget _rankingContext(
      {required bool crossesOrRaces, bool canNavigate = true}) {
    final name = widget.currentPolicyName?.trim();
    if (name == null || name.isEmpty) return const SizedBox.shrink();
    return _GrantRankingContext(
      name: name,
      mismatch:
          crossesOrRaces && isConservativeRoutingPolicy(widget.currentPolicyId),
      onOpen:
          canNavigate && !_busy && _current ? widget.onOpenRoutingPolicy : null,
    );
  }

  Widget _permissionDetails({required bool enabled}) {
    String s(String zh, String en) => context.t.isZh ? zh : en;
    final draftOtherGroups = _draftOtherGroups.toList()..sort();
    return ExperienceSection(
      key: _permissionDetailsKey,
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
              focusNode: _hasOriginalGroup ? _firstPermissionFocus : null,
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
              focusNode: _hasScope && !_hasOriginalGroup && !_directOrigin
                  ? _firstPermissionFocus
                  : null,
              onChanged: enabled && _hasScope && !_directOrigin
                  ? (v) => _changePermission(() => _proxyToDirect = v ?? false)
                  : null,
              title: Text(s('单独允许代理 → 直连', 'Separately allow proxy → DIRECT'))),
          ExperienceSelectionRow.divider,
          ExperienceSelectionRow.checkbox(
              value: _directToProxy,
              focusNode: _directOrigin ? _firstPermissionFocus : null,
              onChanged: enabled && _eligibleBackups.isNotEmpty
                  ? (v) => _changePermission(() => _directToProxy = v ?? false)
                  : null,
              title: Text(s('单独允许直连 → 代理', 'Separately allow DIRECT → proxy'))),
          ExperienceSelectionRow.divider,
          ExperienceSelectionRow.checkbox(
              key: const Key('grant-active-probe'),
              value: _activeProbe && _backgroundPair,
              onChanged: enabled && _backgroundPair
                  ? (v) => _changePermission(() => _activeProbe = v ?? false)
                  : null,
              title: Text(s('后台比较线路', 'Compare paths in the background')),
              subtitle: Text(!_backgroundScope
                  ? s('仅支持 Android 上命中默认规则 MATCH 的 TLS 连接。',
                      'Only for TLS connections using the default MATCH rule on Android.')
                  : !_backgroundPair
                      ? s('先允许在直连与代理之间切换。',
                          'Allow switching between DIRECT and a proxy first.')
                      : s('仅比较响应慢的 MATCH 目标，可能查询 DNS。目标可见直连 IP。',
                          'Only for repeated delays on MATCH. May query DNS and expose your direct IP.'))),
          ExperienceSelectionRow.divider,
          ExperienceSelectionRow.checkbox(
              key: const Key('grant-hedge'),
              value: _hedge,
              onChanged: enabled && _allowsTls
                  ? (v) => _changePermission(() => _hedge = v ?? false)
                  : null,
              title: Text(s('允许并发尝试', 'Allow parallel attempts')),
              subtitle: Text(_allowsTls
                  ? s('可竞速 TLS 握手。符合条件的 MATCH 连接也可并行建连。备选代理可见目标。',
                      'Allow TLS racing and parallel TCP setup on eligible MATCH connections. The backup proxy can see the destination.')
                  : s('UDP 和 QUIC 不并行发送。',
                      'UDP and QUIC do not send in parallel.'))),
          if (_choices != null && _draftOtherGroups.isNotEmpty) ...[
            Text(
                '${s('此前选择的其他组', 'Previously selected other groups')}: ${draftOtherGroups.join(', ')}\n${s('请从当前列表重新勾选。', 'Select again from the current list.')}',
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
          if (_choices != null &&
              _draftOtherGroups.isNotEmpty &&
              _otherGroups.length + _draftOtherGroups.length >= 16)
            Text(s('跨组选择与草稿合计最多16组。可先清除不再需要的草稿，再增加其他组。',
                'Other-group selections and drafts are limited to 16 groups. Clear drafts you no longer need before adding other groups.')),
          ExperienceSelectionRow.divider,
          ExpansionTile(
              key: const PageStorageKey<String>('grant-other-groups'),
              title: Text(s('单独允许使用其他组', 'Separately allow other groups')),
              subtitle: Text(_directMatch
                  ? s('选一个备用组并允许直连转代理，即可比较该组所有可用节点。选多个组时仅尝试各组当前出口。',
                      'Allow DIRECT to use a proxy and select one group to compare all eligible nodes. With multiple groups, only their current exits are used.')
                  : s('仅允许使用勾选的组。', 'Only checked groups are allowed.')),
              children: [
                for (final group
                    in _groups?.groups ?? <pb.EnhancementGrantGroupChoice>[])
                  if (group.name !=
                      (_originalRule?.originalAdapter ?? _selectedGroup))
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
    final blocker = !widget.isCurrent()
        ? s('配置已变化，请返回重新打开', 'The profile changed. Go back and reopen it.')
        : !_mayRead
            ? s('请先查询本机操作状态', 'Check the local operation status first.')
            : widget.authorityToken != null && widget.authorityToken!() == null
                ? s('连接此配置后刷新范围', 'Connect this profile and refresh the scope.')
                : null;
    if (_snapshotStale) {
      final scope = _draftScopeLabel;
      if (blocker == null && _invalidation == _GrantInvalidation.expired) {
        return scope == null
            ? s('请重新读取匹配记录。', 'Reload the matching record.')
            : s('请重新选择“$scope”的匹配记录。', 'Choose a new match for $scope.');
      }
      final notice = blocker ??
          s('连接或配置已变化，请刷新范围。',
              'The connection or configuration changed. Refresh the scope.');
      return scope == null
          ? notice
          : '$notice\n${s('草稿范围', 'Draft scope')}: $scope';
    }
    if (blocker != null) return blocker;
    if (_choices == null) return s('请刷新授权范围', 'Refresh the permission scope.');
    if (!_hasScope && _draftScopeLabel != null) {
      return s('原选范围已变化，请重新选择。',
          'The previous scope changed. Choose a scope again.');
    }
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
    if (!_hasPermission) {
      if (_desired?.slots.any((slot) => slot.desiredState == 'active') ==
          true) {
        return s('如需新增或修改授权，请选择允许的操作。',
            'Choose actions to add or edit a permission.');
      }
      return s('至少允许一项行为', 'Allow at least one action.');
    }
    if (_missingDirectBackup) {
      return s('请选择可用的备用代理组', 'Choose an eligible backup proxy group.');
    }
    return null;
  }

  static const _pageSize = 32;

  // MATCH is commonly at the end of the actual rule list. Jump only to
  // a page. Its contents still come from Core and require explicit selection.
  Widget _rulePageControls(
      pb.ReadEnhancementGrantChoicesResponse choices, bool enabled) {
    final count = choices.totalChoices;
    final offset = _choicePageOffset(choices);
    if (count <= _pageSize ||
        choices.rules.isEmpty ||
        offset < 0 ||
        offset >= count) {
      return const SizedBox.shrink();
    }
    final zh = context.t.isZh;
    final last = (count - 1) ~/ _pageSize * _pageSize;
    final end = offset + choices.rules.length;
    final labels = MaterialLocalizations.of(context);
    Widget jump(IconData icon, String tooltip, String key, int position) =>
        IconButton(
            key: Key('grant-rule-$key'),
            tooltip: tooltip,
            icon: Icon(icon, size: 20),
            onPressed: enabled &&
                    position >= 0 &&
                    position < count &&
                    position != offset
                ? () => _load(offset: position)
                : null);
    return Padding(
        padding: const EdgeInsets.symmetric(vertical: 4),
        child: Row(children: [
          Expanded(
              child: Text(
                  zh
                      ? '规则 ${offset + 1}–$end / $count'
                      : 'Rules ${offset + 1}–$end of $count',
                  style: Theme.of(context).textTheme.bodyMedium)),
          if (offset > _pageSize)
            jump(Icons.first_page_rounded, labels.firstPageTooltip, 'first', 0),
          if (offset > 0)
            jump(Icons.chevron_left_rounded, labels.previousPageTooltip,
                'previous', offset - _pageSize),
          if (end < last)
            jump(Icons.chevron_right_rounded, labels.nextPageTooltip, 'next',
                end),
          if (offset < last)
            TextButton.icon(
                key: const Key('grant-rule-last'),
                onPressed: enabled ? () => _load(offset: last) : null,
                icon: const Icon(Icons.last_page_rounded, size: 20),
                label: Text(zh ? '末页' : 'Last page')),
        ]));
  }

  Widget _emptyScope(IconData icon, String message) {
    final theme = Theme.of(context);
    return RoutingPanel(
      child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
        ExperienceIconTile(icon, size: 36, tone: ExperienceTone.action),
        const SizedBox(width: 12),
        Expanded(
            child: Text(message,
                style: theme.textTheme.bodyMedium?.copyWith(
                  height: 1.55,
                  color: theme.colorScheme.onSurfaceVariant,
                ))),
      ]),
    );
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
    final savedScopes = {
      for (final slot in savedSlots)
        if (slot.desiredState == 'active') slot.record.scope.whichScope(),
    };
    final rulesWithGroup =
        savedScopes.contains(pb.EnhancementGrantScope_Scope.group) &&
                savedScopes.contains(pb.EnhancementGrantScope_Scope.rule)
            ? rulesWithSavedGroup(_desired!, _nowMs)
            : const <String>{};
    final targetChoices = _targetChoices(_choices).toList();
    final enabled = !_busy && _mayRead && widget.isCurrent();
    final mutationEnabled = enabled && _mayReview;
    final previewReason = _previewRequirement(targetChoices);
    final previewEnabled = previewReason == null;
    final reviewOtherGroups = enabled &&
        _sourceCurrent &&
        !_snapshotStale &&
        _hasScope &&
        _draftOtherGroups.isNotEmpty;
    final footerNotice = reviewOtherGroups
        ? s('请核对其他组选项。', 'Review the other group choices.')
        : previewReason;
    final waitingForTarget = exactTarget != null &&
        !_busy &&
        _draftScopeLabel == null &&
        !_hasPermission &&
        !targetChoices.any(_canSelectTargetChoice);
    // Commit the editor's position only once the saved slots and the choice
    // catalog belong to the same finished read. Keep it there during refresh.
    if (!_waitingForEntrance && _activity != _GrantActivity.loading) {
      _quickFirst = !waitingForTarget &&
          (savedSlots.isEmpty ||
              widget.showPresetsFirst && !_outcomeSucceeded) &&
          !_pending &&
          (_choices != null || _draftScopeLabel != null);
    }
    final theme = Theme.of(context);
    final layout = AtlasPageLayout(MediaQuery.sizeOf(context).width);
    final editor = <Widget>[
      Text(
          exactTarget == null
              ? s('快速授权', 'Quick authorization')
              : s('审阅此目标的授权', 'Review permission for this target'),
          style:
              theme.textTheme.titleLarge?.copyWith(fontSize: 18, height: 1.42)),
      const SizedBox(height: 10),
      if (exactTarget == null)
        ExperienceSegmentedControl<int>(
            segments: [
              ButtonSegment(value: 0, label: Text(s('策略组', 'Groups'))),
              ButtonSegment(value: 1, label: Text(s('实际规则', 'Actual rules'))),
              ButtonSegment(value: 2, label: Text(s('具体目标', 'Targets'))),
            ],
            selected: _targets
                ? 2
                : _rules
                    ? 1
                    : 0,
            onChanged: enabled
                ? (v) {
                    setState(() {
                      _selectScope();
                      _choices = null;
                      _groups = null;
                      _targets = v == 2;
                      _rules = v == 1;
                    });
                    _load();
                  }
                : null),
      if (_choices == null)
        Padding(
            padding: const EdgeInsets.symmetric(vertical: 12),
            child:
                Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              if (!_snapshotStale) ...[
                Text(
                    _busy
                        ? s('正在读取当前范围信息…', 'Reading current scope information…')
                        : s('当前范围来源尚未确认。请检查连接状态后刷新范围。',
                            'The current scope source is unconfirmed. Check the connection state, then refresh the scope.'),
                    key: const Key('grant-choices-status')),
                const SizedBox(height: 8),
              ],
              OutlinedButton.icon(
                  key: const Key('grant-refresh-scope'),
                  onPressed: enabled ? () => _load() : null,
                  icon: const Icon(Icons.refresh),
                  label: Text(s('刷新范围', 'Refresh scope'))),
            ])),
      ExperienceAnimatedSize(
          child: exactTarget == null && !_targets && !_rules
              ? RadioGroup<String>(
                  groupValue: _selectedGroup,
                  onChanged: (v) {
                    if (enabled) {
                      setState(() => _selectScope(group: v));
                    }
                  },
                  child: ExperienceSelectionRow.group([
                    for (final g in _choices?.groups ??
                        <pb.EnhancementGrantGroupChoice>[])
                      if (_showGroupChoices ||
                          _selectedGroup == null ||
                          g.name == _selectedGroup)
                        ExperienceSelectionRow.radio<String>(
                            value: g.name,
                            enabled: enabled && _eligibleGroup(g),
                            title: Text(g.name),
                            subtitle: Text([
                              if (g.rawSelected.isNotEmpty)
                                s('配置所选成员 ${g.rawSelected}',
                                    'Profile selection: ${g.rawSelected}'),
                              s('${g.effectiveMemberCount} 个可用成员',
                                  '${g.effectiveMemberCount} available members'),
                            ].join(' · ')))
                  ]))
              : const SizedBox.shrink()),
      if (exactTarget == null &&
          !_targets &&
          !_rules &&
          _selectedGroup != null &&
          (_choices?.groups.length ?? 0) > 1 &&
          !_showGroupChoices)
        Align(
            alignment: AlignmentDirectional.centerStart,
            child: TextButton.icon(
              icon: const Icon(Icons.expand_more),
              label: Text(s('更换策略组', 'Change proxy group')),
              onPressed: enabled
                  ? () => setState(() => _showGroupChoices = true)
                  : null,
            )),
      if (exactTarget == null && _rules && _choices != null)
        _rulePageControls(_choices!, enabled),
      if (exactTarget == null && _rules)
        RadioGroup<int>(
            groupValue: _selectedRule,
            onChanged: (v) {
              if (enabled) {
                setState(() => _selectScope(rule: v));
              }
            },
            child: ExperienceSelectionRow.group([
              for (final r
                  in _choices?.rules ?? <pb.EnhancementGrantRuleChoice>[])
                ExperienceSelectionRow.radio<int>(
                    value: r.bindingOrdinal,
                    disabledReason: enabled
                        ? s('请选择有明确出口且已启用的路由规则。',
                            'Choose an enabled routing rule with a known exit.')
                        : null,
                    enabled: enabled && _canReviewRule(r),
                    title:
                        Text(targetMatchedRuleTitle(context, r.kind, r.value)),
                    subtitle: Text(
                        '${r.originalAdapter} · ${s('原配置出口', 'original egress')}'))
            ])),
      if (_choices != null &&
          _choices!.nextOffset != 0 &&
          _choices!.nextOffset < _choices!.totalChoices)
        OutlinedButton(
            onPressed:
                enabled ? () => _load(offset: _choices!.nextOffset) : null,
            child: Text(s('下一页', 'Next page'))),
      if (_targets) ...[
        Padding(
          padding: const EdgeInsets.only(bottom: 10),
          child: Text(
              s('仅使用真实访问记录的精确目标与实际原规则；不会根据域名后缀、共享 IP 或默认端口推断。',
                  'Use exact targets and actual original matches from real access records; never infer from domain suffixes, shared IP or a default port.'),
              style: theme.textTheme.bodyMedium?.copyWith(height: 1.55)),
        ),
        if (exactTarget == null &&
            !_busy &&
            (_choices?.targetReviewSupported != true || targetChoices.isEmpty))
          _emptyScope(
              Icons.manage_search_rounded,
              s('尚未取得此目标可审阅的真实匹配记录。请在连接此配置后访问目标，再重新读取；不会自动探测补齐。',
                  'No reviewable actual match is available. Access the target while this configuration is connected, then reload; no automatic probe will fill the gap.')),
        RadioGroup<String>(
            groupValue: _selectedTarget?.observationRef,
            onChanged: (ref) {
              if (!enabled) return;
              setState(() => _selectScope(
                  target: targetChoices
                      .singleWhere((t) => t.observationRef == ref)));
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
                    title: Text(_grantEndpoint(context, t.target.value,
                        t.target.port, t.target.protocol, t.target.family)),
                    subtitle: Text(
                        '${targetMatchedRuleTitle(context, t.rule.kind, t.rule.value)} → ${t.rule.originalAdapter}\n${s('实际观察', 'Observed')}: ${_grantClock(t.issuedAtUnixMs.toInt())}'))
            ])),
      ],
      Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
        _rankingContext(
            crossesOrRaces: _selectedPreset == _GrantPreset.fastest ||
                _hedge ||
                _directToProxy ||
                _proxyToDirect),
        _GrantPresetBar(
          key: const Key('grant-preset-bar'),
          selected: _selectedPreset,
          focusNodes: _presetFocus,
          enabled: enabled,
          hasScope: _hasScope && _sourceCurrent && !_snapshotStale,
          hasOriginalGroup: _hasOriginalGroup,
          fastestAvailable: _fastestAvailable,
          directOrigin: _directOrigin,
          directMatch: _directMatch,
          backup: _quickBackup?.name,
          memberCount: _quickBackup?.effectiveMemberCount,
          allowsRace: _fastestAllowsRace,
          onSelect: _selectPreset,
        ),
        ExperienceAnimatedSize(
            child: _editingBoundaries
                ? Padding(
                    padding: const EdgeInsets.only(top: 8),
                    child:
                        _permissionDetails(enabled: enabled && !_snapshotStale),
                  )
                : const SizedBox.shrink()),
      ]),
      const SizedBox(height: 12),
    ];
    final savedHeading = Row(key: _savedPermissionsKey, children: [
      Expanded(
          child: Semantics(
              header: true,
              child: Text(
                exactTarget == null
                    ? s('已保存的授权', 'Saved permissions')
                    : s('此目标的授权记录', 'Permissions for this target'),
                style: theme.textTheme.titleMedium
                    ?.copyWith(fontSize: 16, height: 1.44),
              ))),
      IconButton(
        tooltip: s('刷新', 'Refresh'),
        onPressed: enabled ? _load : null,
        icon: const Icon(Icons.refresh),
      ),
    ]);
    final manageAll = exactTarget != null && widget.openAdvanced != null
        ? Align(
            alignment: AlignmentDirectional.centerStart,
            child: TextButton(
              onPressed: !_busy && _current ? widget.openAdvanced : null,
              child: Text(
                  s('管理此配置的全部授权', 'Manage all permissions for this profile')),
            ),
          )
        : null;
    // Keep long histories lazy. A single record fits alongside its scope.
    final compactHistory = savedSlots.length <= 1;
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
                      padding: layout.padding.copyWith(top: layout.gap),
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
                      if (_quickFirst == null)
                        ExperienceLoadFeedback(
                            label: s('正在读取授权范围…', 'Reading permission scope…')),
                      if (_quickFirst == true) ...editor,
                      if (compactHistory)
                        RoutingColumns(
                          primary: _contextOverview(exactTarget),
                          secondary: Column(
                            crossAxisAlignment: CrossAxisAlignment.stretch,
                            children: [
                              savedHeading,
                              if (_desired != null && savedSlots.isEmpty)
                                _emptyScope(
                                    Icons.shield_outlined,
                                    exactTarget != null
                                        ? s('此目标尚无单独的授权记录。',
                                            'No individual permission is saved for this target.')
                                        : s('没有本版明确确认的授权。旧设置不会自动授予权限。',
                                            'No explicitly confirmed current-version permissions. Older settings do not grant permission.')),
                              if (savedSlots.isNotEmpty)
                                _savedSlot(savedSlots.first,
                                    enabled: mutationEnabled),
                              if (manageAll != null) manageAll,
                            ],
                          ),
                        )
                      else ...[
                        _contextOverview(exactTarget),
                        savedHeading,
                        if (savedScopes.length > 1)
                          Padding(
                            padding: const EdgeInsets.only(bottom: 10),
                            child: Row(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                const Icon(Icons.layers_outlined,
                                    size: 18,
                                    color: NetPilotTheme.selectedRoute),
                                const SizedBox(width: 6),
                                Expanded(
                                    child: Text(
                                  savedScopes.contains(
                                          pb.EnhancementGrantScope_Scope.target)
                                      ? s('同时命中时，目标优先，其次是规则和策略组。权限不叠加。',
                                          'Target first, then rule, then group. Permissions do not combine.')
                                      : s('同时命中时，规则优先于策略组，权限不叠加。',
                                          'A matching rule takes priority over its group. Permissions do not combine.'),
                                  key: const Key('grant-scope-priority'),
                                  style: theme.textTheme.bodySmall?.copyWith(
                                      height: 1.5,
                                      color:
                                          theme.colorScheme.onSurfaceVariant),
                                )),
                              ],
                            ),
                          ),
                      ],
                    ]),
                if (!compactHistory) ...[
                  for (final slot in savedSlots)
                    Padding(
                      padding: const EdgeInsets.only(bottom: 8),
                      child: _savedSlot(slot,
                          enabled: mutationEnabled,
                          groupRemains:
                              rulesWithGroup.contains(slot.record.recordId)),
                    ),
                  if (manageAll != null) manageAll,
                ],
                if (!waitingForTarget && _quickFirst == false) ...[
                  const Divider(height: 32),
                  ...editor,
                ],
              ]))),
        ]),
        // The next action and its local result never depend on the editor's
        // scroll position. Inserting a failure cannot push it off the phone.
        bottomNavigationBar: ConnectionActionDock(
            contentWidth: NetPilotLayout.maximumContentWidth,
            controls: Padding(
                padding: const EdgeInsets.fromLTRB(
                    16, 8 - ExperienceProgressSlot.height, 16, 12),
                child: Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      if (_error != null)
                        KeyedSubtree(
                            key: const Key('grant-error'),
                            child: _errorFeedback('grant-preview-error')),
                      ExperienceProgressSlot(
                        busy: _busy,
                        indicatorKey: const Key('grant-preview-busy'),
                        label: context.t.operationInProgress,
                      ),
                      RoutingDockAction(
                          notice: _snapshotStale &&
                                  !_busy &&
                                  previewReason != null
                              ? Semantics(
                                  key: const Key('grant-snapshot-stale'),
                                  liveRegion: true,
                                  child: Text(
                                    previewReason,
                                    key: _draftScopeLabel == null
                                        ? null
                                        : const Key('grant-draft-scope'),
                                    maxLines: 3,
                                    overflow: TextOverflow.ellipsis,
                                    style:
                                        Theme.of(context).textTheme.bodySmall,
                                  ))
                              : footerNotice != null
                                  ? Text(footerNotice,
                                      key: reviewOtherGroups
                                          ? const Key(
                                              'grant-other-group-review')
                                          : const Key('grant-preview-reason'),
                                      style: theme.textTheme.bodySmall
                                          ?.copyWith(
                                              color: theme.colorScheme
                                                  .onSurfaceVariant))
                                  : null,
                          child: OutlinedButton(
                              key: const Key('grant-preview'),
                              onPressed: previewEnabled ? _preview : null,
                              style: previewEnabled
                                  ? OutlinedButton.styleFrom(
                                      backgroundColor:
                                          Theme.of(context).colorScheme.primary,
                                      foregroundColor: Theme.of(context)
                                          .colorScheme
                                          .onPrimary)
                                  : null,
                              child: Text(
                                  s('预览授权范围', 'Preview permission scope')))),
                    ]))));
  }
}

enum _GrantActivity { loading, previewing, querying, revoking, saving }

enum _GrantInvalidation { configuration, expired }
