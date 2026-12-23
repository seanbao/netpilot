import 'dart:collection';
import 'dart:convert';

import '../json_helpers.dart';
import '../runtime_helpers.dart';
import 'state_version_models.dart';
import 'tunnel_models.dart';

const runtimePolicyPathLimit = 256;

enum RoutingPolicyModeView { builtIn, custom }

enum RoutingPolicyCompatibilityView {
  applicable,
  needsPathSelection,
  profileChanged,
  templateUnavailable,
  migrationRequired,
}

enum RoutingPolicyMigrationStateView {
  notRequired,
  legacyHostPreferenceRequired,
  adopted,
}

final class BuiltInPolicyRefView {
  const BuiltInPolicyRefView({required this.id, required this.version});

  final String id;
  final int version;
}

final class RoutingPolicyIssueView {
  const RoutingPolicyIssueView({
    required this.code,
    required this.messageKey,
    required this.field,
    this.path,
  });

  final String code;
  final String messageKey;
  final String field;
  final PathRefView? path;
}

final RegExp _routingPolicySHA256Pattern = RegExp(r'^sha256:[0-9a-f]{64}$');

final class RoutingPolicyImpactView {
  RoutingPolicyImpactView({
    required this.oldProfileContentSha256,
    required this.newProfileContentSha256,
    required this.oldPolicySha256,
    required this.newPolicySha256,
    required this.compatibility,
    required List<RoutingPolicyIssueView> issues,
    required this.requiresUserDecision,
  }) : issues = List<RoutingPolicyIssueView>.unmodifiable(issues) {
    if (!_routingPolicySHA256Pattern.hasMatch(oldProfileContentSha256) ||
        !_routingPolicySHA256Pattern.hasMatch(newProfileContentSha256) ||
        !_routingPolicySHA256Pattern.hasMatch(oldPolicySha256) ||
        (newPolicySha256.isNotEmpty &&
            !_routingPolicySHA256Pattern.hasMatch(newPolicySha256)) ||
        this.issues.length > 16 ||
        compatibility == RoutingPolicyCompatibilityView.applicable &&
            this.issues.isNotEmpty ||
        !requiresUserDecision && newPolicySha256.isEmpty) {
      throw const FormatException('routing-policy impact is inconsistent');
    }
  }

  final String oldProfileContentSha256;
  final String newProfileContentSha256;
  final String oldPolicySha256;
  final String newPolicySha256;
  final RoutingPolicyCompatibilityView compatibility;
  final List<RoutingPolicyIssueView> issues;
  final bool requiresUserDecision;

  bool get policyBytesChanged => oldPolicySha256 != newPolicySha256;
}

enum RoutingPolicyReconcileDecisionKind {
  acceptBuiltInResolution,
  acknowledgeCustomNeedsAttention,
}

final class RoutingPolicyReconcileDecisionView {
  RoutingPolicyReconcileDecisionView.acceptBuiltInResolution({
    required this.expectedCurrentPolicySha256,
    required this.expectedProfileContentSha256,
    required BuiltInPolicyRefView ref,
    this.selectedProxyPath,
  })  : kind = RoutingPolicyReconcileDecisionKind.acceptBuiltInResolution,
        builtInRef = ref,
        acknowledgeCustomNeedsAttention = false {
    _validate();
  }

  RoutingPolicyReconcileDecisionView.acknowledgeCustomNeedsAttention({
    required this.expectedCurrentPolicySha256,
  })  : kind =
            RoutingPolicyReconcileDecisionKind.acknowledgeCustomNeedsAttention,
        expectedProfileContentSha256 = '',
        builtInRef = null,
        selectedProxyPath = null,
        acknowledgeCustomNeedsAttention = true {
    _validate();
  }

  final RoutingPolicyReconcileDecisionKind kind;
  final String expectedCurrentPolicySha256;
  final String expectedProfileContentSha256;
  final BuiltInPolicyRefView? builtInRef;
  final PathRefView? selectedProxyPath;
  final bool acknowledgeCustomNeedsAttention;

  void _validate() {
    if (!_routingPolicySHA256Pattern.hasMatch(expectedCurrentPolicySha256) ||
        (kind == RoutingPolicyReconcileDecisionKind.acceptBuiltInResolution &&
            (builtInRef == null ||
                !_routingPolicySHA256Pattern
                    .hasMatch(expectedProfileContentSha256) ||
                acknowledgeCustomNeedsAttention)) ||
        (kind ==
                RoutingPolicyReconcileDecisionKind
                    .acknowledgeCustomNeedsAttention &&
            (builtInRef != null ||
                selectedProxyPath != null ||
                expectedProfileContentSha256.isNotEmpty ||
                !acknowledgeCustomNeedsAttention))) {
      throw const FormatException(
        'routing-policy reconcile decision is inconsistent',
      );
    }
  }

  List<Object?> get identity => <Object?>[
        kind.name,
        expectedCurrentPolicySha256,
        expectedProfileContentSha256,
        builtInRef?.id,
        builtInRef?.version,
        selectedProxyPath?.type,
        selectedProxyPath?.name,
        acknowledgeCustomNeedsAttention,
      ];

  @override
  bool operator ==(Object other) =>
      other is RoutingPolicyReconcileDecisionView &&
      kind == other.kind &&
      expectedCurrentPolicySha256 == other.expectedCurrentPolicySha256 &&
      expectedProfileContentSha256 == other.expectedProfileContentSha256 &&
      builtInRef?.id == other.builtInRef?.id &&
      builtInRef?.version == other.builtInRef?.version &&
      selectedProxyPath == other.selectedProxyPath &&
      acknowledgeCustomNeedsAttention == other.acknowledgeCustomNeedsAttention;

  @override
  int get hashCode => Object.hash(
        kind,
        expectedCurrentPolicySha256,
        expectedProfileContentSha256,
        builtInRef?.id,
        builtInRef?.version,
        selectedProxyPath,
        acknowledgeCustomNeedsAttention,
      );
}

final class RoutingPolicyBundleView {
  RoutingPolicyBundleView({
    required this.profileId,
    required this.mode,
    this.builtIn,
    required this.runtimePolicy,
    required this.dynamicRulesEnabled,
    required this.policySha256,
    required this.resolvedProfileContentSha256,
    required this.compatibility,
    required List<RoutingPolicyIssueView> issues,
    required this.migrationState,
  }) : issues = List.unmodifiable(issues) {
    if ((mode == RoutingPolicyModeView.builtIn) != (builtIn != null) ||
        profileId.trim().isEmpty ||
        resolvedProfileContentSha256.trim().isEmpty ||
        compatibility == RoutingPolicyCompatibilityView.applicable &&
            this.issues.isNotEmpty) {
      throw const FormatException('routing-policy bundle is inconsistent');
    }
  }

  final String profileId;
  final RoutingPolicyModeView mode;
  final BuiltInPolicyRefView? builtIn;
  final RuntimePolicyView runtimePolicy;
  final bool? dynamicRulesEnabled;
  final String policySha256;
  final String resolvedProfileContentSha256;
  final RoutingPolicyCompatibilityView compatibility;
  final List<RoutingPolicyIssueView> issues;
  final RoutingPolicyMigrationStateView migrationState;

  bool get authoritative =>
      dynamicRulesEnabled != null && policySha256.isNotEmpty;
}

enum AdaptiveRoutingScopeView { fallbackOnly, selectedRules, allRules }

enum AdaptiveRoutingEnforcementModeView { observe, enforce }

enum AdaptiveRoutingMigrationStateView {
  notRequired,
  previewRequired,
  applied,
}

final class AdaptiveRoutingPolicySummaryView {
  AdaptiveRoutingPolicySummaryView({
    required this.schemaVersion,
    required this.canonicalPolicySha256,
    required this.adaptiveScope,
    required this.enforcementMode,
    required this.optimizationEnabled,
    required this.allowedPathCount,
    required this.directAllowed,
    required this.proxyAllowed,
    required this.connectionFallbackEnabled,
    required this.maxParallelAttempts,
  }) {
    if (schemaVersion <= 0 ||
        !RegExp(r'^sha256:[0-9a-f]{64}$').hasMatch(canonicalPolicySha256) ||
        allowedPathCount <= 0 ||
        maxParallelAttempts < 1 ||
        maxParallelAttempts > 2 ||
        connectionFallbackEnabled != (maxParallelAttempts > 1)) {
      throw const FormatException(
        'adaptive-routing policy summary is invalid',
      );
    }
  }

  final int schemaVersion;
  final String canonicalPolicySha256;
  final AdaptiveRoutingScopeView adaptiveScope;
  final AdaptiveRoutingEnforcementModeView enforcementMode;
  final bool optimizationEnabled;
  final int allowedPathCount;
  final bool directAllowed;
  final bool proxyAllowed;
  final bool connectionFallbackEnabled;
  final int maxParallelAttempts;
}

final class AdaptiveRoutingMigrationPreviewView {
  AdaptiveRoutingMigrationPreviewView({
    required this.state,
    required this.sourceModelVersion,
    required this.targetModelVersion,
    this.targetBuiltIn,
    required this.currentCanonicalPolicySha256,
    required this.targetCanonicalPolicySha256,
    required this.behaviorEquivalent,
    this.selectedProxyPath,
  }) {
    final hashPattern = RegExp(r'^sha256:[0-9a-f]{64}$');
    if (sourceModelVersion <= 0 ||
        targetModelVersion <= 0 ||
        !hashPattern.hasMatch(currentCanonicalPolicySha256) ||
        !hashPattern.hasMatch(targetCanonicalPolicySha256) ||
        (state == AdaptiveRoutingMigrationStateView.previewRequired &&
            (targetBuiltIn == null ||
                targetModelVersion <= sourceModelVersion ||
                targetBuiltIn!.version != targetModelVersion)) ||
        (state == AdaptiveRoutingMigrationStateView.applied &&
            (targetBuiltIn != null ||
                targetModelVersion != sourceModelVersion ||
                selectedProxyPath != null)) ||
        (state == AdaptiveRoutingMigrationStateView.notRequired &&
            (targetBuiltIn != null ||
                targetModelVersion != sourceModelVersion ||
                selectedProxyPath != null)) ||
        (state != AdaptiveRoutingMigrationStateView.previewRequired &&
            selectedProxyPath != null) ||
        (selectedProxyPath != null && selectedProxyPath!.type == 'direct')) {
      throw const FormatException(
        'adaptive-routing migration preview is invalid',
      );
    }
  }

  final AdaptiveRoutingMigrationStateView state;
  final int sourceModelVersion;
  final int targetModelVersion;
  final BuiltInPolicyRefView? targetBuiltIn;
  final String currentCanonicalPolicySha256;
  final String targetCanonicalPolicySha256;
  final bool behaviorEquivalent;
  final PathRefView? selectedProxyPath;
}

final class BuiltInPolicyResolutionView {
  BuiltInPolicyResolutionView({
    required this.ref,
    required this.displayNameKey,
    required this.descriptionKey,
    required this.iconKey,
    required this.displayOrder,
    required this.compatibility,
    this.resolved,
    required List<RoutingPolicyIssueView> issues,
    required this.requiresProxyPathSelection,
  }) : issues = List.unmodifiable(issues);

  final BuiltInPolicyRefView ref;
  final String displayNameKey;
  final String descriptionKey;
  final String iconKey;
  final int displayOrder;
  final RoutingPolicyCompatibilityView compatibility;
  final RoutingPolicyBundleView? resolved;
  final List<RoutingPolicyIssueView> issues;
  final bool requiresProxyPathSelection;
}

final class BuiltInPolicyCatalogView {
  BuiltInPolicyCatalogView({
    required this.profileId,
    required this.profileContentSha256,
    required List<BuiltInPolicyResolutionView> policies,
    required this.stateVersion,
    required this.catalogSha256,
  }) : policies = List.unmodifiable(policies);

  final String profileId;
  final String profileContentSha256;
  final List<BuiltInPolicyResolutionView> policies;
  final CoreStateVersionView stateVersion;
  final String catalogSha256;
}

class NodeView {
  NodeView({
    required this.displayName,
    required this.type,
    required this.endpointHash,
  });

  final String displayName;
  final String type;
  final String endpointHash;

  factory NodeView.fromJson(Map<String, dynamic> json) {
    return NodeView(
      displayName: json['display_name'] as String? ?? '',
      type: json['type'] as String? ?? '',
      endpointHash: json['endpoint_hash'] as String? ?? '',
    );
  }
}

class ProxyGroupView {
  ProxyGroupView({
    required this.name,
    required this.type,
    List<String> proxies = const [],
    this.defaultSelected,
  }) : proxies = List.unmodifiable(proxies);

  final String name;
  final String type;
  final List<String> proxies;
  final String? defaultSelected;

  factory ProxyGroupView.fromJson(Map<String, dynamic> json) {
    return ProxyGroupView(
      name: json['name'] as String? ?? '',
      type: json['type'] as String? ?? '',
      proxies: jsonStringList(json['proxies']),
      defaultSelected: json['default_selected'] as String?,
    );
  }
}

final class LiveSelectorGroupView {
  LiveSelectorGroupView({
    required this.name,
    required this.now,
    required this.defaultSelected,
    required Iterable<String> effectiveMembers,
    required this.usesProvider,
    Map<String, int> memberLatencyMs = const {},
  })  : effectiveMembers = List.unmodifiable(effectiveMembers),
        memberLatencyMs = Map.unmodifiable(memberLatencyMs);

  final String name;
  final String now;
  final String defaultSelected;
  final List<String> effectiveMembers;
  final bool usesProvider;
  final Map<String, int> memberLatencyMs;

  String get effectiveDefault => effectiveMembers.contains(defaultSelected)
      ? defaultSelected
      : effectiveMembers.first;
}

final class LiveSelectorGroupsView {
  LiveSelectorGroupsView({
    required this.tunnelRunning,
    required this.ownerEpoch,
    required this.proxyRevision,
    Map<String, LiveSelectorGroupView> groups = const {},
  }) : groups = Map.unmodifiable(groups);

  LiveSelectorGroupsView.stopped()
      : this(tunnelRunning: false, ownerEpoch: '', proxyRevision: BigInt.zero);

  final bool tunnelRunning;
  final String ownerEpoch;
  final BigInt proxyRevision;
  // Only authored selectors are exposed to the picker.
  final Map<String, LiveSelectorGroupView> groups;
}

class RouteRuleView {
  RouteRuleView({
    required this.raw,
    required this.kind,
    required this.target,
    required this.policy,
  });

  final String raw;
  final String kind;
  final String target;
  final String policy;

  factory RouteRuleView.fromJson(Map<String, dynamic> json) {
    return RouteRuleView(
      raw: json['raw'] as String? ?? '',
      kind: json['kind'] as String? ?? '',
      target: json['target'] as String? ?? '',
      policy: json['policy'] as String? ?? '',
    );
  }
}

final class SelectorGroupOverridesView {
  SelectorGroupOverridesView({
    required this.controlRevision,
    required Map<String, String> selections,
  }) : selections = UnmodifiableMapView(Map.of(selections)) {
    if (controlRevision.isNegative ||
        controlRevision.bitLength > 64 ||
        (controlRevision == BigInt.zero && selections.isNotEmpty) ||
        selections.entries.any((selection) =>
            selection.key.trim().isEmpty || selection.value.trim().isEmpty)) {
      throw const FormatException('selector override snapshot is invalid');
    }
  }

  static final empty = SelectorGroupOverridesView(
    controlRevision: BigInt.zero,
    selections: const {},
  );

  final BigInt controlRevision;
  final Map<String, String> selections;

  factory SelectorGroupOverridesView.fromJson(Map<String, dynamic> json) {
    final selections = <String, String>{};
    for (final row in jsonMapList(json['selections'])) {
      final group = row['group_name'] as String;
      if (selections.containsKey(group)) {
        throw const FormatException('selector override group is duplicated');
      }
      selections[group] = row['selected_member'] as String;
    }
    return SelectorGroupOverridesView(
      controlRevision: BigInt.parse('${json['control_revision'] ?? 0}'),
      selections: selections,
    );
  }
}

sealed class SelectorGroupSelectionAction {
  const SelectorGroupSelectionAction();

  const factory SelectorGroupSelectionAction.select({
    required String groupName,
    required String memberName,
  }) = SelectGroupMemberAction;
  const factory SelectorGroupSelectionAction.resetGroup({
    required String groupName,
  }) = ResetGroupSelectionAction;
  const factory SelectorGroupSelectionAction.resetAll() =
      ResetAllGroupSelectionsAction;
}

final class SelectGroupMemberAction extends SelectorGroupSelectionAction {
  const SelectGroupMemberAction(
      {required this.groupName, required this.memberName});

  final String groupName;
  final String memberName;
}

final class ResetGroupSelectionAction extends SelectorGroupSelectionAction {
  const ResetGroupSelectionAction({required this.groupName});

  final String groupName;
}

final class ResetAllGroupSelectionsAction extends SelectorGroupSelectionAction {
  const ResetAllGroupSelectionsAction();
}

class RuntimeConfigView {
  RuntimeConfigView({
    this.profileId = '',
    required this.stateVersion,
    this.configurationRevision = '',
    SelectorGroupOverridesView? selectorOverrides,
    required this.runtimePolicy,
    this.routingPolicy,
    this.adaptiveRoutingPolicy,
    this.adaptiveRoutingMigration,
    required List<PathRefView> availablePaths,
    required List<RuleOverlayView> ruleOverlays,
    required List<DecisionCacheView> decisionCache,
    required List<RuntimeObservationView> observations,
    required this.observationTotal,
    required List<MetricSampleView> metricSamples,
    required this.metricSampleTotal,
    List<RuntimeChangeView> changeHistory = const [],
    int? changeHistoryTotal,
    RuntimeObservationCoverageView? observationCoverage,
    RuntimeMetricSampleCoverageView? metricSampleCoverage,
    RuntimeChangeCoverageView? changeHistoryCoverage,
  })  : selectorOverrides =
            selectorOverrides ?? SelectorGroupOverridesView.empty,
        availablePaths = List<PathRefView>.unmodifiable(availablePaths),
        ruleOverlays = List<RuleOverlayView>.unmodifiable(ruleOverlays),
        decisionCache = List<DecisionCacheView>.unmodifiable(decisionCache),
        observations = List<RuntimeObservationView>.unmodifiable(observations),
        metricSamples = List<MetricSampleView>.unmodifiable(metricSamples),
        changeHistory = List<RuntimeChangeView>.unmodifiable(changeHistory),
        changeHistoryTotal = changeHistoryTotal ?? changeHistory.length,
        observationCoverage = observationCoverage ??
            RuntimeObservationCoverageView.boundedProfileWindow(
              returnedCount: observations.length,
              sourceTotal: observationTotal,
            ),
        metricSampleCoverage = metricSampleCoverage ??
            RuntimeMetricSampleCoverageView.boundedProfileWindow(
              returnedCount: metricSamples.length,
              sourceTotal: metricSampleTotal,
            ),
        changeHistoryCoverage = changeHistoryCoverage ??
            RuntimeChangeCoverageView.boundedProfileWindow(
              returnedCount: changeHistory.length,
              sourceTotal: changeHistoryTotal ?? changeHistory.length,
            ) {
    final routingPolicy = this.routingPolicy;
    if (routingPolicy != null &&
        ((profileId.isNotEmpty && routingPolicy.profileId != profileId) ||
            !runtimePolicyViewsEqual(
              runtimePolicy,
              routingPolicy.runtimePolicy,
            ))) {
      throw const FormatException(
        'runtime config routing-policy projection is inconsistent',
      );
    }
    if (this.observationCoverage.returnedCount != this.observations.length ||
        (this.observationCoverage.scope ==
                RuntimeObservationCoverageScopeView.boundedProfileWindow &&
            (this.observationCoverage.sourceTotal != observationTotal ||
                this.observationCoverage.returnedCount !=
                    this.observations.length)) ||
        (this.observationCoverage.isExactOwnerSnapshot &&
            (this.observationCoverage.sourceTotal != observationTotal ||
                this.observations.any(
                      (observation) =>
                          observation.provenance?.owner !=
                          this.observationCoverage.owner,
                    )))) {
      throw const FormatException(
        'runtime config observation coverage is inconsistent',
      );
    }
    if (this.metricSampleCoverage.returnedCount != this.metricSamples.length ||
        (this.metricSampleCoverage.scope ==
                RuntimeMetricSampleCoverageScopeView.boundedProfileWindow &&
            this.metricSampleCoverage.sourceTotal != metricSampleTotal) ||
        (this.metricSampleCoverage.isExactOwnerSnapshot &&
            (this.metricSampleCoverage.sourceTotal != metricSampleTotal ||
                this.metricSamples.any(
                      (sample) =>
                          sample.provenance?.owner !=
                          this.metricSampleCoverage.owner,
                    )))) {
      throw const FormatException(
        'runtime config metric-sample coverage is inconsistent',
      );
    }
    if (this.changeHistoryTotal < this.changeHistory.length ||
        this.changeHistoryCoverage.returnedCount != this.changeHistory.length ||
        this.changeHistoryCoverage.sourceTotal != this.changeHistoryTotal ||
        (this.changeHistoryCoverage.isExactProfileSnapshot &&
            this.changeHistory.any(
                  (change) => change.profileId != profileId,
                ))) {
      throw const FormatException(
        'runtime config change-history coverage is inconsistent',
      );
    }
  }

  final String profileId;
  final CoreStateVersionView stateVersion;

  /// Core-issued editable-content identity; telemetry does not advance it.
  /// Empty is reserved for older Hosts and retains their StateVersion fence.
  final String configurationRevision;
  final SelectorGroupOverridesView selectorOverrides;
  final RuntimePolicyView runtimePolicy;
  final RoutingPolicyBundleView? routingPolicy;
  final AdaptiveRoutingPolicySummaryView? adaptiveRoutingPolicy;
  final AdaptiveRoutingMigrationPreviewView? adaptiveRoutingMigration;
  final List<PathRefView> availablePaths;
  final List<RuleOverlayView> ruleOverlays;
  final List<DecisionCacheView> decisionCache;
  final List<RuntimeObservationView> observations;
  final int observationTotal;
  final List<MetricSampleView> metricSamples;
  final int metricSampleTotal;
  final List<RuntimeChangeView> changeHistory;
  final int changeHistoryTotal;
  final RuntimeObservationCoverageView observationCoverage;
  final RuntimeMetricSampleCoverageView metricSampleCoverage;
  final RuntimeChangeCoverageView changeHistoryCoverage;

  bool hasSameConfiguration(RuntimeConfigView other) =>
      profileId.isNotEmpty &&
      profileId == other.profileId &&
      stateVersion.sameLineage(other.stateVersion) &&
      configurationRevision.isNotEmpty &&
      configurationRevision == other.configurationRevision;

  List<RuntimeObservationView> get suspectObservations =>
      observations.where((observation) => observation.suspect).toList();

  List<RuntimeObservationView> get activeObservations =>
      observations.where((observation) => observation.active).toList();

  /// Rebuilds one immutable runtime projection without dropping fields owned
  /// by another domain. In particular, diagnostics may replace retained
  /// evidence windows, but they must preserve Core's routing-policy bundle.
  RuntimeConfigView copyWith({
    String? profileId,
    CoreStateVersionView? stateVersion,
    String? configurationRevision,
    SelectorGroupOverridesView? selectorOverrides,
    RuntimePolicyView? runtimePolicy,
    RoutingPolicyBundleView? routingPolicy,
    AdaptiveRoutingPolicySummaryView? adaptiveRoutingPolicy,
    AdaptiveRoutingMigrationPreviewView? adaptiveRoutingMigration,
    List<PathRefView>? availablePaths,
    List<RuleOverlayView>? ruleOverlays,
    List<DecisionCacheView>? decisionCache,
    List<RuntimeObservationView>? observations,
    int? observationTotal,
    List<MetricSampleView>? metricSamples,
    int? metricSampleTotal,
    List<RuntimeChangeView>? changeHistory,
    int? changeHistoryTotal,
    RuntimeObservationCoverageView? observationCoverage,
    RuntimeMetricSampleCoverageView? metricSampleCoverage,
    RuntimeChangeCoverageView? changeHistoryCoverage,
  }) =>
      RuntimeConfigView(
        profileId: profileId ?? this.profileId,
        stateVersion: stateVersion ?? this.stateVersion,
        configurationRevision:
            configurationRevision ?? this.configurationRevision,
        selectorOverrides: selectorOverrides ?? this.selectorOverrides,
        runtimePolicy: runtimePolicy ?? this.runtimePolicy,
        routingPolicy: routingPolicy ?? this.routingPolicy,
        adaptiveRoutingPolicy:
            adaptiveRoutingPolicy ?? this.adaptiveRoutingPolicy,
        adaptiveRoutingMigration:
            adaptiveRoutingMigration ?? this.adaptiveRoutingMigration,
        availablePaths: availablePaths ?? this.availablePaths,
        ruleOverlays: ruleOverlays ?? this.ruleOverlays,
        decisionCache: decisionCache ?? this.decisionCache,
        observations: observations ?? this.observations,
        observationTotal: observationTotal ?? this.observationTotal,
        metricSamples: metricSamples ?? this.metricSamples,
        metricSampleTotal: metricSampleTotal ?? this.metricSampleTotal,
        changeHistory: changeHistory ?? this.changeHistory,
        changeHistoryTotal: changeHistoryTotal ?? this.changeHistoryTotal,
        observationCoverage: observationCoverage ?? this.observationCoverage,
        metricSampleCoverage: metricSampleCoverage ?? this.metricSampleCoverage,
        changeHistoryCoverage:
            changeHistoryCoverage ?? this.changeHistoryCoverage,
      );

  factory RuntimeConfigView.fromJson(Map<String, dynamic> json) {
    final observations = jsonMapList(
      json['observations'],
    ).map(RuntimeObservationView.fromJson).toList();
    final metricSamples = jsonMapList(
      json['metric_samples'],
    ).map(MetricSampleView.fromJson).toList();
    final changeHistory = jsonMapList(
      json['change_history'],
    ).map(RuntimeChangeView.fromJson).toList();
    final selectorOverrides = json['selector_overrides'];
    return RuntimeConfigView(
      profileId: json['profile_id'] as String? ?? '',
      stateVersion: CoreStateVersionView.fromJson(json['state_version']),
      configurationRevision: json['configuration_revision'] as String? ?? '',
      selectorOverrides: selectorOverrides is Map
          ? SelectorGroupOverridesView.fromJson(
              selectorOverrides.cast<String, dynamic>())
          : null,
      runtimePolicy: RuntimePolicyView.fromJson(
        (json['runtime_policy'] as Map?)?.cast<String, dynamic>() ?? const {},
      ),
      availablePaths: jsonMapList(
        json['available_paths'],
      ).map(PathRefView.fromJson).toList(),
      ruleOverlays: jsonMapList(
        json['rule_overlays'],
      ).map(RuleOverlayView.fromJson).toList(),
      decisionCache: jsonMapList(
        json['decision_cache'],
      ).map(DecisionCacheView.fromJson).toList(),
      observations: observations,
      observationTotal: jsonInt(json['observation_total']) == 0
          ? observations.length
          : jsonInt(json['observation_total']),
      metricSamples: metricSamples,
      metricSampleTotal: jsonInt(json['metric_sample_total']) == 0
          ? metricSamples.length
          : jsonInt(json['metric_sample_total']),
      changeHistory: changeHistory,
      changeHistoryTotal: jsonInt(json['change_history_total']) == 0
          ? changeHistory.length
          : jsonInt(json['change_history_total']),
    );
  }
}

enum RuntimeObservationCoverageScopeView {
  boundedProfileWindow,
  exactOwnerSnapshot,
}

/// Explicit completeness metadata for the observation projection carried by a
/// [RuntimeConfigView]. Legacy OP110 windows are never promoted to exact-owner
/// completeness merely because every returned record happens to match.
final class RuntimeObservationCoverageView {
  RuntimeObservationCoverageView.boundedProfileWindow({
    required this.returnedCount,
    required this.sourceTotal,
  })  : scope = RuntimeObservationCoverageScopeView.boundedProfileWindow,
        owner = null,
        matchedRetainedTotal = null,
        drainComplete = false,
        retentionSaturated = false,
        retentionSaturationKnown = false,
        snapshotStateVersion = null,
        snapshotId = null,
        snapshotAt = null,
        pageCount = 0 {
    if (returnedCount < 0 || sourceTotal < returnedCount || sourceTotal < 0) {
      throw const FormatException(
        'bounded runtime observation coverage is invalid',
      );
    }
  }

  RuntimeObservationCoverageView.exactOwnerSnapshot({
    required this.owner,
    required this.returnedCount,
    required this.sourceTotal,
    required int matchedRetainedTotal,
    required this.drainComplete,
    required this.retentionSaturated,
    required this.snapshotStateVersion,
    required this.snapshotId,
    required this.snapshotAt,
    required this.pageCount,
  })  : scope = RuntimeObservationCoverageScopeView.exactOwnerSnapshot,
        matchedRetainedTotal = matchedRetainedTotal,
        retentionSaturationKnown = true {
    if (owner == null ||
        returnedCount < 0 ||
        sourceTotal < returnedCount ||
        matchedRetainedTotal < returnedCount ||
        matchedRetainedTotal > sourceTotal ||
        !drainComplete ||
        returnedCount != matchedRetainedTotal ||
        snapshotStateVersion == null ||
        snapshotId == null ||
        !RegExp(r'^ros1_[A-Za-z0-9_-]{32}$').hasMatch(snapshotId!) ||
        snapshotAt == null ||
        snapshotAt! <= 0 ||
        pageCount <= 0) {
      throw const FormatException(
        'exact runtime observation coverage is invalid',
      );
    }
  }

  final RuntimeObservationCoverageScopeView scope;
  final RuntimeEvidenceOwner? owner;
  final int returnedCount;
  final int sourceTotal;
  final int? matchedRetainedTotal;
  final bool drainComplete;
  final bool retentionSaturated;
  final bool retentionSaturationKnown;
  final CoreStateVersionView? snapshotStateVersion;
  final String? snapshotId;
  final int? snapshotAt;
  final int pageCount;

  bool get isExactOwnerSnapshot =>
      scope == RuntimeObservationCoverageScopeView.exactOwnerSnapshot;

  bool get exactOwnerRetainedWindowComplete =>
      isExactOwnerSnapshot &&
      owner != null &&
      drainComplete &&
      returnedCount == matchedRetainedTotal;

  bool get supportsHealthyConclusion =>
      exactOwnerRetainedWindowComplete &&
      retentionSaturationKnown &&
      !retentionSaturated;
}

final class RuntimeObservationSnapshotView {
  RuntimeObservationSnapshotView({
    required this.owner,
    required List<RuntimeObservationView> observations,
    required this.coverage,
  }) : observations = List.unmodifiable(observations) {
    if (!coverage.isExactOwnerSnapshot ||
        coverage.owner != owner ||
        coverage.returnedCount != observations.length ||
        observations.any(
          (observation) =>
              observation.id.isEmpty ||
              observation.profileId != owner.profileId ||
              observation.provenance?.owner != owner,
        )) {
      throw const FormatException(
        'runtime observation snapshot is inconsistent',
      );
    }
  }

  final RuntimeEvidenceOwner owner;
  final List<RuntimeObservationView> observations;
  final RuntimeObservationCoverageView coverage;
}

enum RuntimeMetricSampleCoverageScopeView {
  boundedProfileWindow,
  exactOwnerSnapshot,
}

/// Completeness metadata for the metric-sample projection carried by a
/// [RuntimeConfigView].
final class RuntimeMetricSampleCoverageView {
  RuntimeMetricSampleCoverageView.boundedProfileWindow({
    required this.returnedCount,
    required this.sourceTotal,
  })  : scope = RuntimeMetricSampleCoverageScopeView.boundedProfileWindow,
        owner = null,
        matchedRetainedTotal = null,
        drainComplete = false,
        retentionSaturated = false,
        retentionSaturationKnown = false,
        snapshotStateVersion = null,
        snapshotId = null,
        snapshotAt = null,
        pageCount = 0 {
    if (returnedCount < 0 || sourceTotal < returnedCount || sourceTotal < 0) {
      throw const FormatException(
        'bounded runtime metric-sample coverage is invalid',
      );
    }
  }

  RuntimeMetricSampleCoverageView.exactOwnerSnapshot({
    required this.owner,
    required this.returnedCount,
    required this.sourceTotal,
    required int matchedRetainedTotal,
    required this.drainComplete,
    required this.retentionSaturated,
    required this.snapshotStateVersion,
    required this.snapshotId,
    required this.snapshotAt,
    required this.pageCount,
  })  : scope = RuntimeMetricSampleCoverageScopeView.exactOwnerSnapshot,
        matchedRetainedTotal = matchedRetainedTotal,
        retentionSaturationKnown = true {
    if (owner == null ||
        returnedCount < 0 ||
        sourceTotal < returnedCount ||
        matchedRetainedTotal < returnedCount ||
        matchedRetainedTotal > sourceTotal ||
        !drainComplete ||
        returnedCount != matchedRetainedTotal ||
        snapshotStateVersion == null ||
        snapshotId == null ||
        !RegExp(r'^rms1_[A-Za-z0-9_-]{32}$').hasMatch(snapshotId!) ||
        snapshotAt == null ||
        snapshotAt! <= 0 ||
        pageCount <= 0) {
      throw const FormatException(
        'exact runtime metric-sample coverage is invalid',
      );
    }
  }

  final RuntimeMetricSampleCoverageScopeView scope;
  final RuntimeEvidenceOwner? owner;
  final int returnedCount;
  final int sourceTotal;
  final int? matchedRetainedTotal;
  final bool drainComplete;
  final bool retentionSaturated;
  final bool retentionSaturationKnown;
  final CoreStateVersionView? snapshotStateVersion;
  final String? snapshotId;
  final int? snapshotAt;
  final int pageCount;

  bool get isExactOwnerSnapshot =>
      scope == RuntimeMetricSampleCoverageScopeView.exactOwnerSnapshot;

  bool get exactOwnerRetainedWindowComplete =>
      isExactOwnerSnapshot &&
      owner != null &&
      drainComplete &&
      returnedCount == matchedRetainedTotal;

  bool get supportsHealthyConclusion =>
      exactOwnerRetainedWindowComplete &&
      retentionSaturationKnown &&
      !retentionSaturated;
}

final class RuntimeMetricSampleSnapshotView {
  RuntimeMetricSampleSnapshotView({
    required this.owner,
    required List<MetricSampleView> samples,
    required this.coverage,
  }) : samples = List.unmodifiable(samples) {
    if (!coverage.isExactOwnerSnapshot ||
        coverage.owner != owner ||
        coverage.returnedCount != samples.length ||
        samples.any(
          (sample) =>
              sample.id.isEmpty ||
              sample.profileId != owner.profileId ||
              sample.provenance?.owner != owner,
        )) {
      throw const FormatException(
        'runtime metric-sample snapshot is inconsistent',
      );
    }
  }

  final RuntimeEvidenceOwner owner;
  final List<MetricSampleView> samples;
  final RuntimeMetricSampleCoverageView coverage;
}

enum RuntimeChangeCoverageScopeView {
  boundedProfileWindow,
  exactProfileSnapshot,
}

/// Runtime changes are durable profile history. They deliberately do not carry
/// or infer a tunnel owner.
final class RuntimeChangeCoverageView {
  RuntimeChangeCoverageView.boundedProfileWindow({
    required this.returnedCount,
    required this.sourceTotal,
  })  : scope = RuntimeChangeCoverageScopeView.boundedProfileWindow,
        profileId = null,
        drainComplete = false,
        retentionSaturated = false,
        retentionSaturationKnown = false,
        snapshotStateVersion = null,
        snapshotId = null,
        snapshotAt = null,
        pageCount = 0 {
    if (returnedCount < 0 || sourceTotal < returnedCount || sourceTotal < 0) {
      throw const FormatException(
        'bounded runtime-change coverage is invalid',
      );
    }
  }

  RuntimeChangeCoverageView.exactProfileSnapshot({
    required this.profileId,
    required this.returnedCount,
    required this.sourceTotal,
    required this.drainComplete,
    required this.retentionSaturated,
    required this.snapshotStateVersion,
    required this.snapshotId,
    required this.snapshotAt,
    required this.pageCount,
  })  : scope = RuntimeChangeCoverageScopeView.exactProfileSnapshot,
        retentionSaturationKnown = true {
    if (profileId == null ||
        profileId!.isEmpty ||
        profileId != profileId!.trim() ||
        returnedCount < 0 ||
        sourceTotal != returnedCount ||
        !drainComplete ||
        snapshotStateVersion == null ||
        snapshotId == null ||
        !RegExp(r'^rcs1_[A-Za-z0-9_-]{32}$').hasMatch(snapshotId!) ||
        snapshotAt == null ||
        snapshotAt! <= 0 ||
        pageCount <= 0) {
      throw const FormatException(
        'exact runtime-change coverage is invalid',
      );
    }
  }

  final RuntimeChangeCoverageScopeView scope;
  final String? profileId;
  final int returnedCount;
  final int sourceTotal;
  final bool drainComplete;
  final bool retentionSaturated;
  final bool retentionSaturationKnown;
  final CoreStateVersionView? snapshotStateVersion;
  final String? snapshotId;
  final int? snapshotAt;
  final int pageCount;

  bool get isExactProfileSnapshot =>
      scope == RuntimeChangeCoverageScopeView.exactProfileSnapshot;

  bool get exactRetainedWindowComplete =>
      isExactProfileSnapshot &&
      profileId != null &&
      drainComplete &&
      returnedCount == sourceTotal;
}

final class RuntimeChangeSnapshotView {
  RuntimeChangeSnapshotView({
    required this.profileId,
    required List<RuntimeChangeView> changes,
    required this.coverage,
  }) : changes = List.unmodifiable(changes) {
    if (!coverage.isExactProfileSnapshot ||
        coverage.profileId != profileId ||
        coverage.returnedCount != changes.length ||
        changes.any(
          (change) => change.id.isEmpty || change.profileId != profileId,
        )) {
      throw const FormatException(
        'runtime-change snapshot is inconsistent',
      );
    }
  }

  final String profileId;
  final List<RuntimeChangeView> changes;
  final RuntimeChangeCoverageView coverage;
}

class RuntimeChangeView {
  RuntimeChangeView({
    required this.id,
    this.profileId = '',
    required this.kind,
    required this.action,
    required this.targetId,
    required this.matchKind,
    required this.matchValue,
    required this.selectedPath,
    required this.summary,
    required this.rollbackAction,
    required this.createdAt,
    this.previousRuntimePolicy,
    this.previousRuleOverlay,
    this.previousDecisionCache,
    List<MetricSampleView> previousMetricSamples = const [],
  }) : previousMetricSamples =
            List<MetricSampleView>.unmodifiable(previousMetricSamples);

  final String id;
  final String profileId;
  final String kind;
  final String action;
  final String targetId;
  final String matchKind;
  final String matchValue;
  final String selectedPath;
  final String summary;
  final String rollbackAction;
  final int createdAt;
  final RuntimePolicyView? previousRuntimePolicy;
  final RuleOverlayView? previousRuleOverlay;
  final DecisionCacheView? previousDecisionCache;
  final List<MetricSampleView> previousMetricSamples;

  factory RuntimeChangeView.fromJson(Map<String, dynamic> json) {
    return RuntimeChangeView(
      id: json['id'] as String? ?? '',
      profileId: json['profile_id'] as String? ?? '',
      kind: json['kind'] as String? ?? '',
      action: json['action'] as String? ?? '',
      targetId: json['target_id'] as String? ?? '',
      matchKind: json['match_kind'] as String? ?? '',
      matchValue: json['match_value'] as String? ?? '',
      selectedPath: json['selected_path'] as String? ?? '',
      summary: json['summary'] as String? ?? '',
      rollbackAction: json['rollback_action'] as String? ?? '',
      createdAt: jsonInt(json['created_at']),
      previousRuntimePolicy: json['previous_runtime_policy'] is Map
          ? RuntimePolicyView.fromJson(
              (json['previous_runtime_policy'] as Map).cast<String, dynamic>(),
            )
          : null,
      previousRuleOverlay: json['previous_rule_overlay'] is Map
          ? RuleOverlayView.fromJson(
              (json['previous_rule_overlay'] as Map).cast<String, dynamic>(),
            )
          : null,
      previousDecisionCache: json['previous_decision_cache'] is Map
          ? DecisionCacheView.fromJson(
              (json['previous_decision_cache'] as Map).cast<String, dynamic>(),
            )
          : null,
      previousMetricSamples: jsonMapList(
        json['previous_metric_samples'],
      ).map(MetricSampleView.fromJson).toList(),
    );
  }
}

class RuntimeReloadView {
  RuntimeReloadView({
    required this.smartRouting,
    required this.reloadAttempted,
    required this.reloadApplied,
    required this.reloadReason,
    this.tunnelStatus,
  });

  final bool smartRouting;
  final bool reloadAttempted;
  final bool reloadApplied;
  final String reloadReason;
  final TunnelStatusView? tunnelStatus;

  factory RuntimeReloadView.fromJson(Map<String, dynamic> json) {
    return RuntimeReloadView(
      smartRouting: json['smart_routing'] as bool? ?? true,
      reloadAttempted: json['reload_attempted'] as bool? ?? false,
      reloadApplied: json['reload_applied'] as bool? ?? false,
      reloadReason: json['reload_reason'] as String? ?? '',
    );
  }
}

final _probeStatusPattern = RegExp(r'^[1-5][0-9]{2}(?:[-,][1-5][0-9]{2})*$');

bool isStandardProbeExpectation(String value) =>
    value == 'auto' || _probeStatusPattern.hasMatch(value);

class RuntimePolicyView {
  RuntimePolicyView({
    required this.enabled,
    required List<PathRefView> candidatePaths,
    required this.strategy,
    required this.logLevel,
    required this.cacheTtlSeconds,
    required this.suspectThreshold,
    required this.probeTimeoutMs,
    required this.probeExpected,
    required this.bandwidthBytes,
  }) : candidatePaths = List<PathRefView>.unmodifiable(candidatePaths);

  final bool enabled;
  final List<PathRefView> candidatePaths;
  final String strategy;
  final String logLevel;
  final int cacheTtlSeconds;
  final int suspectThreshold;
  final int probeTimeoutMs;
  final String probeExpected;
  final int bandwidthBytes;

  factory RuntimePolicyView.fromJson(Map<String, dynamic> json) {
    final cacheTtlSeconds = jsonInt(json['cache_ttl_seconds']);
    final suspectThreshold = jsonInt(json['suspect_threshold']);
    final probeTimeoutMs = jsonInt(json['probe_timeout_ms']);
    final bandwidthBytes = jsonInt(json['bandwidth_bytes']);
    return RuntimePolicyView(
      enabled: json['enabled'] as bool? ?? true,
      candidatePaths: jsonMapList(
        json['candidate_paths'],
      ).map(PathRefView.fromJson).toList(),
      strategy: json['strategy'] as String? ?? 'balanced',
      logLevel: normalizeRuntimeLogLevel(json['log_level'] as String?),
      cacheTtlSeconds: cacheTtlSeconds > 0 ? cacheTtlSeconds : 604800,
      suspectThreshold: suspectThreshold > 0 ? suspectThreshold : 2,
      probeTimeoutMs: probeTimeoutMs > 0 ? probeTimeoutMs : 5000,
      probeExpected: json['probe_expected'] as String? ?? 'auto',
      bandwidthBytes: bandwidthBytes > 0 ? bandwidthBytes : 512 * 1024,
    );
  }

  RuntimePolicyView copyWith({
    bool? enabled,
    List<PathRefView>? candidatePaths,
    String? strategy,
    String? logLevel,
    int? cacheTtlSeconds,
    int? suspectThreshold,
    int? probeTimeoutMs,
    String? probeExpected,
    int? bandwidthBytes,
  }) {
    return RuntimePolicyView(
      enabled: enabled ?? this.enabled,
      candidatePaths: candidatePaths ?? this.candidatePaths,
      strategy: strategy ?? this.strategy,
      logLevel: logLevel ?? this.logLevel,
      cacheTtlSeconds: cacheTtlSeconds ?? this.cacheTtlSeconds,
      suspectThreshold: suspectThreshold ?? this.suspectThreshold,
      probeTimeoutMs: probeTimeoutMs ?? this.probeTimeoutMs,
      probeExpected: probeExpected ?? this.probeExpected,
      bandwidthBytes: bandwidthBytes ?? this.bandwidthBytes,
    );
  }

  Map<String, dynamic> toJson() => {
        'enabled': enabled,
        'candidate_paths': candidatePaths.map((path) => path.toJson()).toList(),
        'strategy': strategy,
        'log_level': logLevel,
        'cache_ttl_seconds': cacheTtlSeconds,
        'suspect_threshold': suspectThreshold,
        'probe_timeout_ms': probeTimeoutMs,
        'probe_expected': probeExpected,
        'bandwidth_bytes': bandwidthBytes,
      };
}

bool runtimePolicyViewsEqual(
  RuntimePolicyView left,
  RuntimePolicyView right,
) {
  if (left.enabled != right.enabled ||
      left.strategy != right.strategy ||
      left.logLevel != right.logLevel ||
      left.cacheTtlSeconds != right.cacheTtlSeconds ||
      left.suspectThreshold != right.suspectThreshold ||
      left.probeTimeoutMs != right.probeTimeoutMs ||
      left.probeExpected != right.probeExpected ||
      left.bandwidthBytes != right.bandwidthBytes ||
      left.candidatePaths.length != right.candidatePaths.length) {
    return false;
  }
  for (var index = 0; index < left.candidatePaths.length; index += 1) {
    if (left.candidatePaths[index].key != right.candidatePaths[index].key) {
      return false;
    }
  }
  return true;
}

class PathRefView {
  PathRefView({required this.type, required this.name});

  final String type;
  final String name;

  String get key => '$type:$name';
  String get label => type == 'direct' ? 'DIRECT' : name;

  factory PathRefView.fromJson(Map<String, dynamic> json) {
    return PathRefView(
      type: json['type'] as String? ?? 'direct',
      name: json['name'] as String? ?? '',
    );
  }

  Map<String, dynamic> toJson() => {
        'type': type,
        if (name.isNotEmpty) 'name': name,
      };
}

class RuleOverlayView {
  RuleOverlayView({
    required this.id,
    this.name = '',
    required this.enabled,
    required this.kind,
    required this.value,
    required this.strategy,
    required this.cacheTtlSeconds,
    required List<PathRefView> candidatePaths,
    required this.fixedPath,
  }) : candidatePaths = List<PathRefView>.unmodifiable(candidatePaths);

  final String id;
  final String name;
  final bool enabled;
  final String kind;
  final String value;
  final String strategy;
  final int cacheTtlSeconds;
  final List<PathRefView> candidatePaths;
  final PathRefView? fixedPath;

  factory RuleOverlayView.fromJson(Map<String, dynamic> json) {
    final cacheTtlSeconds = jsonInt(json['cache_ttl_seconds']);
    return RuleOverlayView(
      id: json['id'] as String? ?? '',
      name: json['name'] as String? ?? '',
      enabled: json['enabled'] as bool? ?? true,
      kind: json['kind'] as String? ?? '',
      value: json['value'] as String? ?? '',
      strategy: json['strategy'] as String? ?? 'balanced',
      cacheTtlSeconds: cacheTtlSeconds > 0 ? cacheTtlSeconds : 604800,
      candidatePaths: jsonMapList(
        json['candidate_paths'],
      ).map(PathRefView.fromJson).toList(),
      fixedPath: json['fixed_path'] is Map
          ? PathRefView.fromJson(
              (json['fixed_path'] as Map).cast<String, dynamic>(),
            )
          : null,
    );
  }

  RuleOverlayDraft toDraft({bool? enabled}) {
    return RuleOverlayDraft(
      id: id,
      name: name,
      enabled: enabled ?? this.enabled,
      kind: kind,
      value: value,
      strategy: strategy,
      cacheTtlSeconds: cacheTtlSeconds,
      candidatePaths: candidatePaths,
      fixedPath: fixedPath,
    );
  }
}

class RuleOverlayDraft {
  RuleOverlayDraft({
    this.id = '',
    this.name = '',
    this.enabled = true,
    required this.kind,
    required this.value,
    required this.strategy,
    this.cacheTtlSeconds = 604800,
    required Iterable<PathRefView> candidatePaths,
    this.fixedPath,
    this.expectedConfigurationRevision = '',
  }) : candidatePaths = List<PathRefView>.unmodifiable(candidatePaths);

  final String id;
  final String name;
  final bool enabled;
  final String kind;
  final String value;
  final String strategy;
  final int cacheTtlSeconds;
  final List<PathRefView> candidatePaths;
  final PathRefView? fixedPath;
  final String expectedConfigurationRevision;

  RuleOverlayDraft copyWithConfigurationRevision(String revision) =>
      RuleOverlayDraft(
        id: id,
        name: name,
        enabled: enabled,
        kind: kind,
        value: value,
        strategy: strategy,
        cacheTtlSeconds: cacheTtlSeconds,
        candidatePaths: candidatePaths,
        fixedPath: fixedPath,
        expectedConfigurationRevision: revision,
      );

  Map<String, dynamic> toJson() => {
        if (id.isNotEmpty) 'id': id,
        if (expectedConfigurationRevision.isNotEmpty)
          'expected_configuration_revision': expectedConfigurationRevision,
        if (name.isNotEmpty) 'name': name,
        'enabled': enabled,
        'kind': kind,
        'value': value,
        'strategy': strategy,
        'cache_ttl_seconds': cacheTtlSeconds,
        'candidate_paths': candidatePaths.map((path) => path.toJson()).toList(),
        if (fixedPath != null) 'fixed_path': fixedPath!.toJson(),
      };
}

class DecisionCacheView {
  DecisionCacheView({
    this.id = '',
    required this.matchKind,
    required this.matchValue,
    required this.selectedPath,
    required this.strategy,
    required this.reason,
    required this.source,
    required this.sampleCount,
    required this.lastSampleAt,
    required this.confidence,
    required this.latencyMs,
    required this.throughputBps,
    required this.successRate,
    required this.expiresAt,
  });

  final String id;
  final String matchKind;
  final String matchValue;
  final PathRefView selectedPath;
  final String strategy;
  final String reason;
  final String source;
  final int sampleCount;
  final int lastSampleAt;
  final double confidence;
  final int latencyMs;
  final int throughputBps;
  final double successRate;
  final int expiresAt;

  factory DecisionCacheView.fromJson(Map<String, dynamic> json) {
    return DecisionCacheView(
      id: json['id'] as String? ?? '',
      matchKind: json['match_kind'] as String? ?? '',
      matchValue: json['match_value'] as String? ?? '',
      selectedPath: PathRefView.fromJson(
        (json['selected_path'] as Map?)?.cast<String, dynamic>() ?? const {},
      ),
      strategy: json['strategy'] as String? ?? '',
      reason: json['reason'] as String? ?? '',
      source: json['source'] as String? ?? '',
      sampleCount: jsonInt(json['sample_count']),
      lastSampleAt: jsonInt(json['last_sample_at']),
      confidence: jsonDouble(json['confidence']),
      latencyMs: jsonInt(json['latency_ms']),
      throughputBps: jsonInt(json['throughput_bps']),
      successRate: jsonDouble(json['success_rate']),
      expiresAt: jsonInt(json['expires_at']),
    );
  }

  Map<String, dynamic> toJson() => {
        if (id.isNotEmpty) 'id': id,
        'match_kind': matchKind,
        if (matchValue.isNotEmpty) 'match_value': matchValue,
        'selected_path': selectedPath.toJson(),
        if (strategy.isNotEmpty) 'strategy': strategy,
        if (reason.isNotEmpty) 'reason': reason,
        if (source.isNotEmpty) 'source': source,
        if (sampleCount > 0) 'sample_count': sampleCount,
        if (lastSampleAt > 0) 'last_sample_at': lastSampleAt,
        if (confidence > 0) 'confidence': confidence,
        if (latencyMs > 0) 'latency_ms': latencyMs,
        if (throughputBps > 0) 'throughput_bps': throughputBps,
        if (successRate > 0) 'success_rate': successRate,
        if (expiresAt > 0) 'expires_at': expiresAt,
      };
}

/// Exact tunnel owner shared by bridge transport, refresh, and diagnostics.
/// Producer is deliberately excluded because one owner may span monitor
/// generations.
final class RuntimeEvidenceOwner {
  RuntimeEvidenceOwner({
    required this.profileId,
    required this.session,
    required this.artifact,
  }) {
    if (profileId.isEmpty ||
        profileId != profileId.trim() ||
        utf8.encode(profileId).length > 256 ||
        profileId.runes.any((value) => value < 0x20 || value == 0x7f) ||
        !RegExp(r'^[0-9a-f]{64}$').hasMatch(session.opaqueId) ||
        RegExp(r'^0{64}$').hasMatch(session.opaqueId) ||
        artifact.smartRouting == null) {
      throw const FormatException('runtime evidence owner is invalid');
    }
  }

  final String profileId;
  final TunnelSessionCursorView session;
  final TunnelArtifactIdentityView artifact;

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is RuntimeEvidenceOwner &&
          profileId == other.profileId &&
          session == other.session &&
          artifact == other.artifact;

  @override
  int get hashCode => Object.hash(profileId, session, artifact);
}

final class RuntimeEvidenceProvenanceView {
  RuntimeEvidenceProvenanceView({
    required this.profileId,
    required this.tunnelSession,
    required this.tunnelArtifact,
    required this.producerOpaqueId,
    required this.producerGeneration,
    required this.producerKind,
  }) {
    final producer = RegExp(
      r'^(rm1|ap1|mp1|sp1):([0-9a-f]{32})$',
    ).firstMatch(producerOpaqueId);
    const prefixes = {
      'connection_monitor': 'rm1',
      'automatic_probe': 'ap1',
      'manual_probe': 'mp1',
      'startup_self_test': 'sp1',
    };
    if (profileId.isEmpty ||
        profileId != profileId.trim() ||
        !RegExp(r'^[0-9a-f]{64}$').hasMatch(tunnelSession.opaqueId) ||
        RegExp(r'^0{64}$').hasMatch(tunnelSession.opaqueId) ||
        tunnelArtifact.smartRouting == null ||
        producerGeneration <= 0 ||
        producer == null ||
        RegExp(r'^0{32}$').hasMatch(producer.group(2)!) ||
        prefixes[producerKind] != producer.group(1)) {
      throw const FormatException('runtime evidence provenance is invalid');
    }
  }

  final String profileId;
  final TunnelSessionCursorView tunnelSession;
  final TunnelArtifactIdentityView tunnelArtifact;
  final String producerOpaqueId;
  final int producerGeneration;
  final String producerKind;

  RuntimeEvidenceOwner get owner => RuntimeEvidenceOwner(
        profileId: profileId,
        session: tunnelSession,
        artifact: tunnelArtifact,
      );

  factory RuntimeEvidenceProvenanceView.fromJson(Object? value) {
    if (value is! Map) {
      throw const FormatException('runtime evidence provenance is required');
    }
    final json = value.cast<String, dynamic>();
    final producer = (json['producer'] as Map?)?.cast<String, dynamic>();
    if (producer == null) {
      throw const FormatException('runtime evidence producer is required');
    }
    return RuntimeEvidenceProvenanceView(
      profileId: json['profile_id'] as String? ?? '',
      tunnelSession: TunnelSessionCursorView.fromJson(json['tunnel_session']),
      tunnelArtifact:
          TunnelArtifactIdentityView.fromJson(json['tunnel_artifact']),
      producerOpaqueId: producer['opaque_id'] as String? ?? '',
      producerGeneration: jsonInt(producer['generation']),
      producerKind: producer['kind'] as String? ?? '',
    );
  }

  Map<String, Object> toJson() => {
        'profile_id': profileId,
        'tunnel_session': tunnelSession.toJson(),
        'tunnel_artifact': tunnelArtifact.toJson(),
        'producer': {
          'opaque_id': producerOpaqueId,
          'generation': producerGeneration,
          'kind': producerKind,
        },
      };
}

enum RuntimeRouteSource { unknown, yaml, netpilot }

enum RuntimeRouteChangeReason { unknown, fallback, transferComparison, trial }

/// Evidence for this connection only. A candidate need not have been dialed.
enum RuntimeSelectionBasis {
  scoped('scoped'),
  original('original'),
  onlyEligible('only_eligible'),
  ranked('ranked'),
  stable('stable'),
  collecting('collecting'),
  trialEnded('trial_ended'),
  transferRetained('transfer_retained'),
  tlsRace('tls_race'),
  fallback('fallback'),
  exploration('exploration'),
  transfer('transfer'),
  fixed('fixed');

  const RuntimeSelectionBasis(this.wire);
  final String wire;
}

/// Display-only reason from a single TCP connection. Unknown extensions are
/// discarded so an older client never exports arbitrary native error text.
enum RuntimeTlsRaceSkip {
  disabled('disabled'),
  noStandby('no_standby'),
  serialPlan('serial_plan'),
  transferActive('transfer_active'),
  measuredLead('measured_lead'),
  unsupportedPath('unsupported_path'),
  nonTls('non_tls'),
  incomplete('incomplete'),
  unsupportedHello('unsupported_hello'),
  trailingData('trailing_data'),
  primaryReady('primary_ready');

  const RuntimeTlsRaceSkip(this.wire);
  final String wire;
}

/// Optional evidence projected from one sealed ticket. Unknown producer
/// values never enter the UI or diagnostic reports.
enum RuntimeSelectionDetail {
  cold('cold'),
  learning('learning'),
  waiting('waiting'),
  cooldown('cooldown'),
  budget('budget'),
  window('window'),
  opening('opening'),
  discovery('discovery'),
  confirmation('confirmation'),
  recheck('recheck'),
  recent('recent'),
  history('history'),
  service('service'),
  stalled('stalled'),
  bulk('bulk'),
  datagram('datagram'),
  quicTrial('quic_trial'),
  quicRecovery('quic_recovery'),
  quicComparison('quic_comparison'),
  earlyReview('early_review'),
  batchWait('batch_wait'),
  costGuard('cost_guard'),
  shortPair('short_pair'),
  tcpConnectRace('tcp_connect_race'),
  interactive('interactive'),
  segments('segments'),
  historyPaused('history_paused'),
  historyExpired('history_expired'),
  historyContext('history_context');

  const RuntimeSelectionDetail(this.wire);
  final String wire;
  bool get hasDeliveryComparison =>
      this == recent || this == history || this == shortPair;
  bool get deferredTrial => this == batchWait || this == costGuard;
  bool get heldHistory =>
      this == historyPaused || this == historyExpired || this == historyContext;
  bool matches(String network, RuntimeSelectionBasis basis) {
    final tcp = network == 'tcp', udp = network == 'udp';
    final normal = basis == RuntimeSelectionBasis.ranked ||
        basis == RuntimeSelectionBasis.original ||
        basis == RuntimeSelectionBasis.stable;
    return switch (this) {
      cold => (tcp || udp) && basis == RuntimeSelectionBasis.original,
      learning => tcp && basis == RuntimeSelectionBasis.original,
      waiting || cooldown || budget || window => normal && (tcp || udp),
      opening ||
      discovery ||
      confirmation ||
      recheck ||
      service ||
      earlyReview =>
        tcp && basis == RuntimeSelectionBasis.exploration,
      history ||
      recent ||
      shortPair ||
      tcpConnectRace =>
        tcp && basis == RuntimeSelectionBasis.ranked,
      batchWait || costGuard => tcp && normal,
      interactive || segments => tcp &&
          (basis == RuntimeSelectionBasis.ranked ||
              basis == RuntimeSelectionBasis.stable),
      historyPaused ||
      historyExpired ||
      historyContext =>
        tcp && basis == RuntimeSelectionBasis.original,
      stalled => tcp &&
          (basis == RuntimeSelectionBasis.ranked ||
              basis == RuntimeSelectionBasis.exploration),
      bulk => tcp && basis == RuntimeSelectionBasis.collecting,
      datagram => udp && basis == RuntimeSelectionBasis.original,
      quicTrial ||
      quicRecovery =>
        udp && basis == RuntimeSelectionBasis.exploration,
      quicComparison => udp && normal,
    };
  }
}

final class RuntimeRouteReview {
  const RuntimeRouteReview._(
      this.basis,
      this.count,
      this.directCandidate,
      this.directRaced,
      this.serverHelloUs,
      this.directMissingIpVersion,
      this.tlsRaceSkip,
      this.detail,
      this.priorDeliveryGapMs);

  final RuntimeSelectionBasis basis;
  final int count;
  final bool directCandidate;
  final bool directRaced;
  final int serverHelloUs;
  final int directMissingIpVersion;
  final RuntimeTlsRaceSkip? tlsRaceSkip;
  final RuntimeSelectionDetail? detail;
  final int priorDeliveryGapMs;

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is RuntimeRouteReview &&
          basis == other.basis &&
          count == other.count &&
          directCandidate == other.directCandidate &&
          directRaced == other.directRaced &&
          serverHelloUs == other.serverHelloUs &&
          directMissingIpVersion == other.directMissingIpVersion &&
          tlsRaceSkip == other.tlsRaceSkip &&
          detail == other.detail &&
          priorDeliveryGapMs == other.priorDeliveryGapMs;

  @override
  int get hashCode => Object.hash(
      basis,
      count,
      directCandidate,
      directRaced,
      serverHelloUs,
      directMissingIpVersion,
      tlsRaceSkip,
      detail,
      priorDeliveryGapMs);

  static RuntimeRouteReview? read({
    required String network,
    required String basis,
    required int count,
    required bool directCandidate,
    required bool directRaced,
    required int serverHelloUs,
    int directMissingIpVersion = 0,
    String tlsRaceSkip = '',
    String selectionDetail = '',
    int priorDeliveryGapMs = 0,
  }) {
    if (count < 1 || count > 8) return null;
    final label =
        RuntimeSelectionBasis.values.where((v) => v.wire == basis).firstOrNull;
    if (label == null) return null;
    if (label == RuntimeSelectionBasis.tlsRace) {
      if (network.toLowerCase() != 'tcp' ||
          count < 2 ||
          directRaced && !directCandidate ||
          serverHelloUs < 0 ||
          serverHelloUs > 120000000) {
        return null;
      }
    } else if (directRaced || serverHelloUs != 0) {
      return null;
    }
    final detail = count >= 2 && selectionDetail.isNotEmpty
        ? RuntimeSelectionDetail.values
            .where((v) =>
                v.wire == selectionDetail &&
                v.matches(network.toLowerCase(), label) &&
                (v != RuntimeSelectionDetail.tcpConnectRace ||
                    directCandidate &&
                        tlsRaceSkip == RuntimeTlsRaceSkip.nonTls.wire))
            .firstOrNull
        : null;
    return RuntimeRouteReview._(
        label,
        count,
        directCandidate,
        directRaced,
        serverHelloUs,
        !directCandidate &&
                (directMissingIpVersion == 4 || directMissingIpVersion == 6)
            ? directMissingIpVersion
            : 0,
        label != RuntimeSelectionBasis.tlsRace &&
                network.toLowerCase() == 'tcp' &&
                tlsRaceSkip.isNotEmpty
            ? RuntimeTlsRaceSkip.values
                .where((v) => v.wire == tlsRaceSkip)
                .firstOrNull
            : null,
        detail,
        detail?.hasDeliveryComparison == true &&
                priorDeliveryGapMs > 0 &&
                priorDeliveryGapMs <= 30000
            ? priorDeliveryGapMs
            : 0);
  }
}

final class RuntimeRouteDecisionView {
  const RuntimeRouteDecisionView({
    required this.originalAdapter,
    this.originalLeaf = '',
    this.reason = RuntimeRouteChangeReason.unknown,
    this.grantSha256 = '',
    this.review,
  });

  final RuntimeRouteReview? review;
  final String originalAdapter;
  final String originalLeaf;
  final RuntimeRouteChangeReason reason;
  final String grantSha256;
}

// The raw flags and reasons remain available for export. A cancelled check,
// unavailable observer or upload-only sample is not a remote failure.
bool _noReplyReason(String value) => const {
      'active_without_downstream_traffic',
      'closed_without_downstream_traffic',
      'closed without downstream traffic',
      'sustained_without_downstream_traffic',
      'zero_download_stall',
      'zero_download_stall_fallback_recorded',
    }.contains(value.trim().toLowerCase());

bool _inconclusiveRuntimeReason(String value) => const {
      'canceled',
      'cancelled',
      'cancelled_before_admission',
      'context canceled',
      'context cancelled',
      'inactive',
      'vpn_inactive',
      'capacity_unavailable',
      'native_unavailable',
      'invalid_native_result',
    }.contains(value.trim().toLowerCase());

class RuntimeObservationView {
  RuntimeObservationView({
    this.id = '',
    this.profileId = '',
    required this.state,
    this.network = '',
    required this.host,
    required this.destination,
    required this.rule,
    required this.outbound,
    required this.outboundType,
    required List<String> chain,
    required this.uploadBytes,
    required this.downloadBytes,
    required this.createdAt,
    required this.observedAt,
    required this.closedAt,
    required this.suspect,
    required this.reason,
    this.provenance,
    this.transfer,
    this.routeSource = RuntimeRouteSource.unknown,
    this.routeDecision,
  }) : chain = List<String>.unmodifiable(chain);

  final String id;
  final String profileId;
  final String state;
  final String network;
  final String host;
  final String destination;
  final String rule;
  final String outbound;
  final String outboundType;
  final List<String> chain;
  final int uploadBytes;
  final int downloadBytes;
  final int createdAt;
  final int observedAt;
  final int closedAt;
  final bool suspect;
  final String reason;
  final RuntimeEvidenceProvenanceView? provenance;
  final RuntimeTransferObservationView? transfer;
  final RuntimeRouteSource routeSource;
  final RuntimeRouteDecisionView? routeDecision;

  int get lastEventAt => observedAt > 0
      ? observedAt
      : closedAt > 0
          ? closedAt
          : createdAt;

  bool get active => state != 'closed';

  // A byte counter alone cannot say whether the application expected a reply.
  // Older Android, desktop and restored records use different reason strings.
  bool get noReplySignal =>
      _noReplyReason(reason) ||
      reason.trim().isEmpty &&
          suspect &&
          (uploadBytes > 0 || downloadBytes > 0);

  bool get recoveredReply => noReplySignal && downloadBytes > 0;

  bool get actionableFailure =>
      suspect &&
      reason.trim().isNotEmpty &&
      !noReplySignal &&
      !_inconclusiveRuntimeReason(reason);

  factory RuntimeObservationView.fromJson(Map<String, dynamic> json) {
    final original = json['route_original_adapter'] as String? ?? '';
    return RuntimeObservationView(
      id: json['id'] as String? ?? '',
      profileId: json['profile_id'] as String? ?? '',
      state: json['state'] as String? ?? 'closed',
      network: json['network'] as String? ?? '',
      host: json['host'] as String? ?? '',
      destination: json['destination'] as String? ?? '',
      rule: json['rule'] as String? ?? '',
      outbound: json['outbound'] as String? ?? '',
      outboundType: json['outbound_type'] as String? ?? '',
      chain: jsonStringList(json['chain']),
      uploadBytes: jsonInt(json['upload_bytes']),
      downloadBytes: jsonInt(json['download_bytes']),
      createdAt: jsonInt(json['created_at']),
      observedAt: jsonInt(json['observed_at']),
      closedAt: jsonInt(json['closed_at']),
      suspect: json['suspect'] as bool? ?? false,
      reason: json['reason'] as String? ?? '',
      routeSource: switch (json['route_source']) {
        'yaml' => RuntimeRouteSource.yaml,
        'netpilot' => RuntimeRouteSource.netpilot,
        _ => RuntimeRouteSource.unknown,
      },
      routeDecision: original.isEmpty
          ? null
          : RuntimeRouteDecisionView(
              originalAdapter: original,
              originalLeaf: json['route_original_leaf'] as String? ?? '',
              reason: switch (json['route_change_reason']) {
                'fallback' => RuntimeRouteChangeReason.fallback,
                'transfer_comparison' =>
                  RuntimeRouteChangeReason.transferComparison,
                'trial' => RuntimeRouteChangeReason.trial,
                _ => RuntimeRouteChangeReason.unknown,
              },
              grantSha256: json['route_grant_sha256'] as String? ?? '',
              review: RuntimeRouteReview.read(
                network: json['network'] as String? ?? '',
                basis: json['route_selection_basis'] as String? ?? '',
                count: jsonInt(json['route_candidate_count']),
                directCandidate: json['route_direct_candidate'] == true,
                directRaced: json['route_direct_raced'] == true,
                serverHelloUs: jsonInt(json['route_server_hello_us']),
                directMissingIpVersion:
                    jsonInt(json['route_direct_missing_ip_version']),
                selectionDetail: json['route_selection_detail'] is String
                    ? json['route_selection_detail'] as String
                    : '',
                priorDeliveryGapMs:
                    jsonInt(json['route_prior_delivery_gap_ms']),
                tlsRaceSkip: json['route_tls_race_skip'] is String
                    ? json['route_tls_race_skip'] as String
                    : '',
              ),
            ),
      provenance: json['provenance'] == null
          ? null
          : RuntimeEvidenceProvenanceView.fromJson(json['provenance']),
    );
  }
}

/// Retained adapter stream samples attached to one observed connection.
final class RuntimeTransferObservationView {
  RuntimeTransferObservationView({
    required this.nativeOwnerEpoch,
    required this.attemptId,
    required List<RuntimeTransferWindowView> windows,
  }) : windows = List.unmodifiable(windows);

  final String nativeOwnerEpoch;
  final String attemptId;
  final List<RuntimeTransferWindowView> windows;
}

final class RuntimeTransferWindowView {
  const RuntimeTransferWindowView({
    required this.sequence,
    required this.startedUnixNs,
    required this.observedUnixNs,
    required this.elapsedNs,
    required this.uploadStartBytes,
    required this.uploadEndBytes,
    required this.downloadStartBytes,
    required this.downloadEndBytes,
    required this.terminal,
  });

  final int sequence, startedUnixNs, observedUnixNs, elapsedNs;
  final int uploadStartBytes, uploadEndBytes;
  final int downloadStartBytes, downloadEndBytes;
  final bool terminal;
}

class MetricSampleView {
  MetricSampleView({
    this.id = '',
    this.profileId = '',
    required this.matchKind,
    required this.matchValue,
    required this.path,
    required this.success,
    required this.latencyMs,
    required this.throughputBps,
    required this.transferBytes,
    required this.failureReason,
    required this.recordedAt,
    this.provenance,
  });

  final String id;
  final String profileId;
  final String matchKind;
  final String matchValue;
  final PathRefView path;
  final bool success;
  final int latencyMs;
  final int throughputBps;
  final int transferBytes;
  final String failureReason;
  final int recordedAt;
  final RuntimeEvidenceProvenanceView? provenance;

  bool get noReplySignal => _noReplyReason(failureReason);
  bool get confirmedSuccess => success && failureReason.trim().isEmpty;
  // The bridge also decodes a missing success field as false. Require an
  // independent reason before classifying an old sample as a failure.
  bool get actionableFailure =>
      !success &&
      failureReason.trim().isNotEmpty &&
      !noReplySignal &&
      !_inconclusiveRuntimeReason(failureReason);
  bool get inconclusive => !confirmedSuccess && !actionableFailure;

  factory MetricSampleView.fromJson(Map<String, dynamic> json) {
    return MetricSampleView(
      id: json['id'] as String? ?? '',
      profileId: json['profile_id'] as String? ?? '',
      matchKind: json['match_kind'] as String? ?? '',
      matchValue: json['match_value'] as String? ?? '',
      path: PathRefView.fromJson(
        (json['path'] as Map?)?.cast<String, dynamic>() ?? const {},
      ),
      success: json['success'] as bool? ?? false,
      latencyMs: jsonInt(json['latency_ms']),
      throughputBps: jsonInt(json['throughput_bps']),
      transferBytes: jsonInt(json['transfer_bytes']),
      failureReason: json['failure_reason'] as String? ?? '',
      recordedAt: jsonInt(json['recorded_at']),
      provenance: json['provenance'] == null
          ? null
          : RuntimeEvidenceProvenanceView.fromJson(json['provenance']),
    );
  }

  Map<String, dynamic> toJson() => {
        if (id.isNotEmpty) 'id': id,
        if (profileId.isNotEmpty) 'profile_id': profileId,
        'match_kind': matchKind,
        if (matchValue.isNotEmpty) 'match_value': matchValue,
        'path': path.toJson(),
        'success': success,
        if (latencyMs > 0) 'latency_ms': latencyMs,
        if (throughputBps > 0) 'throughput_bps': throughputBps,
        if (transferBytes > 0) 'transfer_bytes': transferBytes,
        if (failureReason.isNotEmpty) 'failure_reason': failureReason,
        if (recordedAt > 0) 'recorded_at': recordedAt,
        if (provenance != null) 'provenance': provenance!.toJson(),
      };
}

class CompiledRuntimeRuleView {
  CompiledRuntimeRuleView({
    required this.source,
    required this.sourceId,
    required this.matchKind,
    required this.matchValue,
    required this.path,
    required this.reason,
  });

  final String source;
  final String sourceId;
  final String matchKind;
  final String matchValue;
  final PathRefView path;
  final String reason;

  factory CompiledRuntimeRuleView.fromJson(Map<String, dynamic> json) {
    return CompiledRuntimeRuleView(
      source: json['source'] as String? ?? '',
      sourceId: json['source_id'] as String? ?? '',
      matchKind: json['match_kind'] as String? ?? '',
      matchValue: json['match_value'] as String? ?? '',
      path: PathRefView.fromJson(
        (json['path'] as Map?)?.cast<String, dynamic>() ?? const {},
      ),
      reason: json['reason'] as String? ?? '',
    );
  }
}

enum TunnelTunExecutionModeView {
  hostExternalFd,
}

class MihomoExecutionSummaryView {
  const MihomoExecutionSummaryView({
    required this.tunExecutionMode,
    required this.hostAutoRouteEnabled,
    required this.hostStrictRouteEnabled,
    required this.configTunEnabled,
    required this.configAutoRouteEnabled,
    required this.configStrictRouteEnabled,
    required this.configRouteAutoDetectInterfaceEnabled,
    required this.dnsHijackEnabled,
    required this.tunStack,
    required this.tunMtu,
    required this.routeRuleCount,
    required this.proxyCount,
    required this.proxyGroupCount,
    required this.firstMatchRuleTarget,
  });

  final TunnelTunExecutionModeView tunExecutionMode;
  final bool hostAutoRouteEnabled;
  final bool hostStrictRouteEnabled;
  final bool configTunEnabled;
  final bool configAutoRouteEnabled;
  final bool configStrictRouteEnabled;
  final bool configRouteAutoDetectInterfaceEnabled;
  final bool dnsHijackEnabled;
  final String tunStack;
  final int tunMtu;
  final int routeRuleCount;
  final int proxyCount;
  final int proxyGroupCount;
  final String? firstMatchRuleTarget;

  factory MihomoExecutionSummaryView.fromJson(Map<String, dynamic> json) {
    final mode = switch (json['tun_execution_mode']) {
      'host_external_fd' => TunnelTunExecutionModeView.hostExternalFd,
      _ => throw const FormatException(
          'Mihomo execution summary has an invalid TUN execution mode',
        ),
    };
    final stack = json['tun_stack'] as String? ?? '';
    final mtu = json['tun_mtu'] as int? ?? 0;
    final hostAutoRouteEnabled =
        json['host_auto_route_enabled'] as bool? ?? false;
    final hostStrictRouteEnabled =
        json['host_strict_route_enabled'] as bool? ?? false;
    final configTunEnabled = json['config_tun_enabled'] as bool? ?? false;
    final configAutoRouteEnabled =
        json['config_auto_route_enabled'] as bool? ?? false;
    final configStrictRouteEnabled =
        json['config_strict_route_enabled'] as bool? ?? false;
    final configRouteAutoDetectInterfaceEnabled =
        json['config_route_auto_detect_interface_enabled'] as bool? ?? false;
    final dnsHijackEnabled = json['dns_hijack_enabled'] as bool? ?? false;
    final routeRuleCount = json['route_rule_count'] as int? ?? 0;
    final proxyCount = json['proxy_count'] as int? ?? 0;
    final proxyGroupCount = json['proxy_group_count'] as int? ?? 0;
    final firstMatchRuleTarget = json['first_match_rule_target'] as String?;
    if (!_validMihomoExecutionSummaryIdentity(
          mode: mode,
          stack: stack,
          mtu: mtu,
          firstMatchRuleTarget: firstMatchRuleTarget,
        ) ||
        configTunEnabled ||
        configAutoRouteEnabled ||
        configStrictRouteEnabled ||
        configRouteAutoDetectInterfaceEnabled ||
        hostStrictRouteEnabled && !hostAutoRouteEnabled ||
        !dnsHijackEnabled ||
        routeRuleCount < 0 ||
        proxyCount < 0 ||
        proxyGroupCount < 0) {
      throw const FormatException(
        'Mihomo execution summary has invalid typed values',
      );
    }
    return MihomoExecutionSummaryView(
      tunExecutionMode: mode,
      hostAutoRouteEnabled: hostAutoRouteEnabled,
      hostStrictRouteEnabled: hostStrictRouteEnabled,
      configTunEnabled: configTunEnabled,
      configAutoRouteEnabled: configAutoRouteEnabled,
      configStrictRouteEnabled: configStrictRouteEnabled,
      configRouteAutoDetectInterfaceEnabled:
          configRouteAutoDetectInterfaceEnabled,
      dnsHijackEnabled: dnsHijackEnabled,
      tunStack: stack,
      tunMtu: mtu,
      routeRuleCount: routeRuleCount,
      proxyCount: proxyCount,
      proxyGroupCount: proxyGroupCount,
      firstMatchRuleTarget: firstMatchRuleTarget,
    );
  }

  Map<String, dynamic> toJson() => {
        'tun_execution_mode': 'host_external_fd',
        'host_auto_route_enabled': hostAutoRouteEnabled,
        'host_strict_route_enabled': hostStrictRouteEnabled,
        'config_tun_enabled': configTunEnabled,
        'config_auto_route_enabled': configAutoRouteEnabled,
        'config_strict_route_enabled': configStrictRouteEnabled,
        'config_route_auto_detect_interface_enabled':
            configRouteAutoDetectInterfaceEnabled,
        'dns_hijack_enabled': dnsHijackEnabled,
        'tun_stack': tunStack,
        'tun_mtu': tunMtu,
        'route_rule_count': routeRuleCount,
        'proxy_count': proxyCount,
        'proxy_group_count': proxyGroupCount,
        if (firstMatchRuleTarget case final value?)
          'first_match_rule_target': value,
      };
}

class CompileResultView {
  CompileResultView({
    required this.configHash,
    required this.configYaml,
    required Iterable<String> warnings,
    required Iterable<CompiledRuntimeRuleView> runtimeRulesApplied,
    this.executionSummary,
  })  : warnings = List<String>.unmodifiable(warnings),
        runtimeRulesApplied =
            List<CompiledRuntimeRuleView>.unmodifiable(runtimeRulesApplied);

  final String configHash;
  final String configYaml;
  final List<String> warnings;
  final List<CompiledRuntimeRuleView> runtimeRulesApplied;
  final MihomoExecutionSummaryView? executionSummary;

  factory CompileResultView.fromJson(Map<String, dynamic> json) {
    final executionSummary = json['execution_summary'];
    final executionSummaryMap = executionSummary is Map
        ? executionSummary.cast<String, dynamic>()
        : null;
    final mihomo = executionSummaryMap?['mihomo'];
    final mihomoMap =
        mihomo is Map ? mihomo.cast<String, dynamic>() : executionSummaryMap;
    return CompileResultView(
      configHash: json['config_hash'] as String? ?? '',
      configYaml: json['config_yaml'] as String? ?? '',
      warnings: jsonStringList(json['warnings']),
      runtimeRulesApplied: jsonMapList(
        json['runtime_rules_applied'],
      ).map(CompiledRuntimeRuleView.fromJson).toList(),
      executionSummary: mihomoMap == null
          ? null
          : MihomoExecutionSummaryView.fromJson(mihomoMap),
    );
  }
}

bool _validMihomoExecutionSummaryIdentity({
  required TunnelTunExecutionModeView mode,
  required String stack,
  required int mtu,
  required String? firstMatchRuleTarget,
}) {
  return mode == TunnelTunExecutionModeView.hostExternalFd &&
      const {'system', 'gvisor', 'mixed'}.contains(stack) &&
      mtu >= 576 &&
      mtu <= 65535 &&
      (firstMatchRuleTarget == null ||
          (firstMatchRuleTarget.isNotEmpty &&
              firstMatchRuleTarget == firstMatchRuleTarget.trim() &&
              firstMatchRuleTarget.length <= 1024));
}
