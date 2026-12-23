import 'dart:convert';
import 'package:fixnum/fixnum.dart';

import 'package:crypto/crypto.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as control;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as pb;

import 'control_v1_errors.dart';
import 'models.dart';

const _maximumReadableProfileBytes = 1024 * 1024;
const _maximumStoredProfileBytes = 1024 * 1024;
const _maximumProfileItems = 4096;
const _maximumProfileRuleItems = 8192;
final _profileContentSha256Pattern = RegExp(r'^sha256:[0-9a-f]{64}$');

LiveSelectorGroupsView controlV1LiveSelectorGroups(
    control.ReadLiveSelectorGroupsResponse snapshot) {
  Never invalid() => throw const NetPilotControlV1Exception(
      'live selector response has invalid owner or membership');
  if (!snapshot.tunnelRunning) {
    if (snapshot.ownerEpoch.isNotEmpty ||
        snapshot.proxyRevision != Int64.ZERO ||
        snapshot.groups.isNotEmpty) {
      invalid();
    }
    return LiveSelectorGroupsView.stopped();
  }
  final epoch = RegExp(r'^rm1:(?!0{32}:)[0-9a-f]{32}:([1-9][0-9]{0,18})$')
      .firstMatch(snapshot.ownerEpoch);
  if (epoch == null ||
      int.tryParse(epoch.group(1)!) == null ||
      snapshot.proxyRevision == Int64.ZERO) {
    invalid();
  }
  final groups = <String, LiveSelectorGroupView>{};
  final names = <String>{};
  for (final group in snapshot.groups) {
    final members = group.effectiveMembers;
    final unique = members.toSet();
    if (group.groupName.trim().isEmpty ||
        !names.add(group.groupName) ||
        group.now.trim().isEmpty ||
        members.isEmpty ||
        members.length > 512 ||
        unique.length != members.length ||
        members.any((member) => member.trim().isEmpty) ||
        (!unique.contains(group.now) && members.length != 512) ||
        (group.implicitGlobal && group.groupName != 'GLOBAL') ||
        group.memberLatencyMs.entries.any((delay) =>
            !unique.contains(delay.key) ||
            delay.value < 1 ||
            delay.value > 65535)) {
      invalid();
    }
    if (group.implicitGlobal) continue;
    groups[group.groupName] = LiveSelectorGroupView(
      name: group.groupName,
      now: group.now,
      defaultSelected: group.defaultSelected,
      effectiveMembers: members,
      usesProvider: group.usesProvider,
      memberLatencyMs: group.memberLatencyMs,
    );
  }
  return LiveSelectorGroupsView(
    tunnelRunning: true,
    ownerEpoch: snapshot.ownerEpoch,
    proxyRevision: BigInt.parse(snapshot.proxyRevision.toStringUnsigned()),
    groups: groups,
  );
}

ProfileView controlV1ProfileView(pb.Profile profile) {
  final contentSizeBytes = profile.contentSizeBytes.toInt();
  if (profile.id.trim().isEmpty ||
      profile.sourceName.trim().isEmpty ||
      profile.engine.trim().isEmpty ||
      contentSizeBytes <= 0 ||
      contentSizeBytes > _maximumStoredProfileBytes ||
      !_profileContentSha256Pattern.hasMatch(profile.contentSha256)) {
    throw const FormatException(
      'profile response omitted required identity fields',
    );
  }
  return ProfileView(
    id: profile.id,
    sourceName: profile.sourceName,
    configHash: profile.configHash,
    engine: profile.engine,
    nodes: profile.nodes
        .map(
          (node) => NodeView(
            displayName: node.displayName,
            type: node.type,
            endpointHash: node.endpointHash,
          ),
        )
        .toList(growable: false),
    proxyGroups: profile.proxyGroups
        .map((group) => ProxyGroupView(
              name: group.name,
              type: group.type,
              proxies: group.proxies,
              defaultSelected:
                  group.defaultSelected.isEmpty ? null : group.defaultSelected,
            ))
        .toList(growable: false),
    rules: profile.rules
        .map(
          (rule) => RouteRuleView(
            raw: rule.raw,
            kind: rule.kind,
            target: rule.target,
            policy: rule.policy,
          ),
        )
        .toList(growable: false),
    warnings: profile.warnings.toList(growable: false),
    contentSizeBytes: contentSizeBytes,
    contentSha256: profile.contentSha256,
  );
}

ProfileSummaryView controlV1ProfileSummaryView(pb.ProfileSummary summary) {
  final contentSizeBytes = summary.contentSizeBytes.toInt();
  if (summary.id.trim().isEmpty ||
      summary.sourceName.trim().isEmpty ||
      summary.engine.trim().isEmpty ||
      summary.importedUnixSeconds.isNegative ||
      summary.updatedUnixSeconds.isNegative ||
      contentSizeBytes <= 0 ||
      contentSizeBytes > _maximumStoredProfileBytes ||
      !_profileContentSha256Pattern.hasMatch(summary.contentSha256) ||
      summary.nodeCount > _maximumProfileItems ||
      summary.proxyGroupCount > _maximumProfileItems ||
      summary.ruleCount > _maximumProfileRuleItems ||
      summary.warningCount > _maximumProfileItems) {
    throw const FormatException(
      'profile summary response omitted required bounded metadata',
    );
  }
  return ProfileSummaryView(
    id: summary.id,
    sourceName: summary.sourceName,
    engine: summary.engine,
    configHash: summary.configHash,
    importedAt: summary.importedUnixSeconds.toInt(),
    updatedAt: summary.updatedUnixSeconds.toInt(),
    contentSizeBytes: contentSizeBytes,
    contentSha256: summary.contentSha256,
    nodeCount: summary.nodeCount,
    proxyGroupCount: summary.proxyGroupCount,
    ruleCount: summary.ruleCount,
    warningCount: summary.warningCount,
    active: summary.active,
  );
}

ProfileCatalogPageView controlV1ProfileCatalogPageView(
  pb.ListProfilesResponse response,
) {
  if (response.profiles.length > 256 || !response.hasStateVersion()) {
    throw const FormatException(
      'profile catalog page exceeds the supported contract',
    );
  }
  final summaries = response.profiles
      .map(controlV1ProfileSummaryView)
      .toList(growable: false);
  final activeSummaries = summaries.where((summary) => summary.active).toList();
  if (activeSummaries.length > 1 ||
      (response.activeProfileId.isEmpty && activeSummaries.isNotEmpty) ||
      (response.activeProfileId.isNotEmpty &&
          activeSummaries.isNotEmpty &&
          activeSummaries.single.id != response.activeProfileId)) {
    throw const FormatException(
      'profile catalog page has inconsistent active identity',
    );
  }
  return ProfileCatalogPageView(
    activeProfileId: response.activeProfileId,
    profiles: summaries,
    nextPageToken: response.nextPageToken,
    stateVersion: controlV1StateVersionView(response.stateVersion),
  );
}

ProfileContentView controlV1ProfileContentView(
  pb.GetProfileContentResponse response, {
  required String expectedProfileId,
  required String expectedContentSha256,
}) {
  final contentBytes = utf8.encode(response.content);
  final contentSizeBytes = response.contentSizeBytes.toInt();
  if (response.profileId != expectedProfileId ||
      response.contentSha256 != expectedContentSha256 ||
      !_profileContentSha256Pattern.hasMatch(response.contentSha256) ||
      contentSizeBytes <= 0 ||
      contentSizeBytes > _maximumReadableProfileBytes ||
      contentBytes.length != contentSizeBytes ||
      'sha256:${sha256.convert(contentBytes)}' != response.contentSha256 ||
      !response.hasStateVersion()) {
    throw const FormatException(
      'profile content response is inconsistent with its metadata fence',
    );
  }
  return ProfileContentView(
    profileId: response.profileId,
    contentSha256: response.contentSha256,
    contentSizeBytes: contentSizeBytes,
    content: response.content,
    stateVersion: controlV1StateVersionView(response.stateVersion),
  );
}

ProfileDetailView controlV1ProfileDetailView(
  pb.GetProfileDetailResponse response, {
  required String expectedProfileId,
  required String expectedContentSha256,
  CoreStateVersionView? minimumStateVersion,
}) {
  if (!response.hasProfile() ||
      !response.hasStateVersion() ||
      response.updatedUnixSeconds.isNegative) {
    throw const FormatException(
      'profile detail response omitted its typed snapshot',
    );
  }
  final profile = controlV1ProfileView(response.profile);
  final stateVersion = controlV1StateVersionView(response.stateVersion);
  if (profile.id != expectedProfileId ||
      profile.contentSha256 != expectedContentSha256 ||
      minimumStateVersion != null &&
          !stateVersion.covers(minimumStateVersion)) {
    throw const FormatException(
      'profile detail response is inconsistent with its request fences',
    );
  }
  return ProfileDetailView(
    profile: profile,
    updatedAt: response.updatedUnixSeconds.toInt(),
    stateVersion: stateVersion,
  );
}

BuiltInPolicyCatalogView controlV1BuiltInPolicyCatalogView(
  pb.ListBuiltInPoliciesResponse response, {
  required String expectedProfileId,
  required String expectedProfileContentSha256,
  CoreStateVersionView? minimumStateVersion,
}) {
  if (response.profileId != expectedProfileId ||
      response.profileContentSha256 != expectedProfileContentSha256 ||
      !_profileContentSha256Pattern.hasMatch(response.profileContentSha256) ||
      !_profileContentSha256Pattern.hasMatch(response.catalogSha256) ||
      !response.hasStateVersion() ||
      response.policies.isEmpty ||
      response.policies.length > 32) {
    throw const FormatException('built-in policy catalog identity is invalid');
  }
  final version = controlV1StateVersionView(response.stateVersion);
  if (minimumStateVersion != null && !version.covers(minimumStateVersion)) {
    throw const FormatException(
      'built-in policy catalog does not cover the requested state',
    );
  }
  var previousOrder = 0;
  final refs = <String>{};
  final policies = <BuiltInPolicyResolutionView>[];
  for (final value in response.policies) {
    final ref = _builtInPolicyRefView(value.ref);
    final key = '${ref.id}@${ref.version}';
    if (!refs.add(key) ||
        value.displayOrder <= previousOrder ||
        value.issues.length > 16) {
      throw const FormatException('built-in policy catalog order is invalid');
    }
    previousOrder = value.displayOrder;
    policies.add(
      BuiltInPolicyResolutionView(
        ref: ref,
        displayNameKey: value.displayNameKey,
        descriptionKey: value.descriptionKey,
        iconKey: value.iconKey,
        displayOrder: value.displayOrder,
        compatibility: _routingPolicyCompatibilityView(value.compatibility),
        resolved: value.hasResolved()
            ? _routingPolicyBundleView(value.resolved, expectedProfileId)
            : null,
        issues: value.issues.map(_routingPolicyIssueView).toList(),
        requiresProxyPathSelection: value.requiresProxyPathSelection,
      ),
    );
  }
  return BuiltInPolicyCatalogView(
    profileId: response.profileId,
    profileContentSha256: response.profileContentSha256,
    policies: policies,
    stateVersion: version,
    catalogSha256: response.catalogSha256,
  );
}

BuiltInPolicyRefView _builtInPolicyRefView(pb.BuiltInPolicyRef value) {
  if (!RegExp(r'^[a-z][a-z0-9-]{0,63}$').hasMatch(value.id) ||
      value.version <= 0) {
    throw const FormatException('built-in policy ref is invalid');
  }
  return BuiltInPolicyRefView(id: value.id, version: value.version);
}

RoutingPolicyIssueView _routingPolicyIssueView(pb.RoutingPolicyIssue value) {
  if (value.code.isEmpty || value.messageKey.isEmpty) {
    throw const FormatException('routing-policy issue is invalid');
  }
  return RoutingPolicyIssueView(
    code: value.code,
    messageKey: value.messageKey,
    field: value.field_3,
    path: value.hasPath() ? _runtimePathView(value.path) : null,
  );
}

RoutingPolicyImpactView controlV1RoutingPolicyImpactView(
  pb.RoutingPolicyImpact value,
) {
  if (value.issues.length > 16) {
    throw const FormatException('routing-policy impact has too many issues');
  }
  return RoutingPolicyImpactView(
    oldProfileContentSha256: value.oldProfileContentSha256,
    newProfileContentSha256: value.newProfileContentSha256,
    oldPolicySha256: value.oldPolicySha256,
    newPolicySha256: value.newPolicySha256,
    compatibility: _routingPolicyCompatibilityView(value.compatibility),
    issues: value.issues.map(_routingPolicyIssueView).toList(),
    requiresUserDecision: value.requiresUserDecision,
  );
}

/// Reuses the strict owner and presence validation for profile settings review.
RoutingPolicyBundleView controlV1RoutingPolicyBundleView(
  pb.RoutingPolicyBundle value,
  String expectedProfileId,
) =>
    _routingPolicyBundleView(value, expectedProfileId);

RoutingPolicyBundleView _routingPolicyBundleView(
  pb.RoutingPolicyBundle value,
  String expectedProfileId,
) {
  final migrationRequired = value.compatibility ==
          pb.RoutingPolicyCompatibility
              .ROUTING_POLICY_COMPATIBILITY_MIGRATION_REQUIRED &&
      value.migrationState ==
          pb.RoutingPolicyMigrationState
              .ROUTING_POLICY_MIGRATION_STATE_LEGACY_HOST_PREFERENCE_REQUIRED;
  if (value.profileId != expectedProfileId ||
      !value.hasRuntimePolicy() ||
      value.runtimePolicy.profileId != expectedProfileId ||
      !_profileContentSha256Pattern
          .hasMatch(value.resolvedProfileContentSha256) ||
      (!migrationRequired &&
          (!value.hasDynamicRulesEnabled() ||
              !_profileContentSha256Pattern.hasMatch(value.policySha256))) ||
      value.issues.length > 16) {
    throw const FormatException('routing-policy bundle is invalid');
  }
  return RoutingPolicyBundleView(
    profileId: value.profileId,
    mode: _routingPolicyModeView(value.mode),
    builtIn: value.hasBuiltIn() ? _builtInPolicyRefView(value.builtIn) : null,
    runtimePolicy: _runtimePolicyView(value.runtimePolicy),
    dynamicRulesEnabled:
        value.hasDynamicRulesEnabled() ? value.dynamicRulesEnabled : null,
    policySha256: value.policySha256,
    resolvedProfileContentSha256: value.resolvedProfileContentSha256,
    compatibility: _routingPolicyCompatibilityView(value.compatibility),
    issues: value.issues.map(_routingPolicyIssueView).toList(),
    migrationState: _routingPolicyMigrationStateView(value.migrationState),
  );
}

RoutingPolicyModeView _routingPolicyModeView(pb.RoutingPolicyMode value) =>
    switch (value) {
      pb.RoutingPolicyMode.ROUTING_POLICY_MODE_BUILT_IN =>
        RoutingPolicyModeView.builtIn,
      pb.RoutingPolicyMode.ROUTING_POLICY_MODE_CUSTOM =>
        RoutingPolicyModeView.custom,
      _ => throw const FormatException('routing-policy mode is invalid'),
    };

RoutingPolicyCompatibilityView _routingPolicyCompatibilityView(
  pb.RoutingPolicyCompatibility value,
) =>
    switch (value) {
      pb.RoutingPolicyCompatibility.ROUTING_POLICY_COMPATIBILITY_APPLICABLE =>
        RoutingPolicyCompatibilityView.applicable,
      pb.RoutingPolicyCompatibility
            .ROUTING_POLICY_COMPATIBILITY_NEEDS_PATH_SELECTION =>
        RoutingPolicyCompatibilityView.needsPathSelection,
      pb.RoutingPolicyCompatibility
            .ROUTING_POLICY_COMPATIBILITY_PROFILE_CHANGED =>
        RoutingPolicyCompatibilityView.profileChanged,
      pb.RoutingPolicyCompatibility
            .ROUTING_POLICY_COMPATIBILITY_TEMPLATE_UNAVAILABLE =>
        RoutingPolicyCompatibilityView.templateUnavailable,
      pb.RoutingPolicyCompatibility
            .ROUTING_POLICY_COMPATIBILITY_MIGRATION_REQUIRED =>
        RoutingPolicyCompatibilityView.migrationRequired,
      _ => throw const FormatException(
          'routing-policy compatibility is invalid',
        ),
    };

RoutingPolicyMigrationStateView _routingPolicyMigrationStateView(
  pb.RoutingPolicyMigrationState value,
) =>
    switch (value) {
      pb.RoutingPolicyMigrationState
            .ROUTING_POLICY_MIGRATION_STATE_NOT_REQUIRED =>
        RoutingPolicyMigrationStateView.notRequired,
      pb.RoutingPolicyMigrationState
            .ROUTING_POLICY_MIGRATION_STATE_LEGACY_HOST_PREFERENCE_REQUIRED =>
        RoutingPolicyMigrationStateView.legacyHostPreferenceRequired,
      pb.RoutingPolicyMigrationState.ROUTING_POLICY_MIGRATION_STATE_ADOPTED =>
        RoutingPolicyMigrationStateView.adopted,
      _ => throw const FormatException(
          'routing-policy migration state is invalid',
        ),
    };

CompileResultView controlV1TunnelArtifactCompileResult(
  pb.PrepareTunnelArtifactResponse response,
) =>
    _controlV1TunnelArtifactCompileResult(
      configHash: response.configHash,
      configYaml: response.configYaml,
      warnings: response.warnings,
      runtimeRulesApplied: response.runtimeRulesApplied,
      executionSummary:
          response.hasExecutionSummary() ? response.executionSummary : null,
    );

CompileResultView controlV1ProfileArtifactPreviewCompileResult(
  pb.PreviewProfileArtifactResponse response,
) =>
    _controlV1TunnelArtifactCompileResult(
      configHash: response.configHash,
      configYaml: response.configYaml,
      warnings: response.warnings,
      runtimeRulesApplied: response.runtimeRulesApplied,
      executionSummary:
          response.hasExecutionSummary() ? response.executionSummary : null,
    );

CompileResultView _controlV1TunnelArtifactCompileResult({
  required String configHash,
  required String configYaml,
  required Iterable<String> warnings,
  required Iterable<pb.CompiledRuntimeRule> runtimeRulesApplied,
  required pb.TunnelArtifactExecutionSummary? executionSummary,
}) {
  final warningList = warnings.toList(growable: false);
  final ruleList = runtimeRulesApplied.toList(growable: false);
  if (warningList.length > 1024 ||
      ruleList.length > 2048 ||
      executionSummary == null ||
      executionSummary.whichEngine() !=
          pb.TunnelArtifactExecutionSummary_Engine.mihomo ||
      warningList.any(
        (warning) => warning.trim().isEmpty || warning.length > 2048,
      )) {
    throw const FormatException(
      'tunnel artifact compile metadata exceeds its typed bounds',
    );
  }
  final rules = ruleList.map((rule) {
    if (!rule.hasPath() ||
        rule.source.trim().isEmpty ||
        rule.source != rule.source.trim() ||
        rule.matchKind.trim().isEmpty ||
        rule.matchKind != rule.matchKind.trim() ||
        rule.source.length > 2048 ||
        rule.sourceId.length > 2048 ||
        rule.matchKind.length > 2048 ||
        rule.matchValue.length > 2048 ||
        rule.reason.length > 2048) {
      throw const FormatException(
        'applied runtime rule metadata is malformed',
      );
    }
    return CompiledRuntimeRuleView(
      source: rule.source,
      sourceId: rule.sourceId,
      matchKind: rule.matchKind,
      matchValue: rule.matchValue,
      path: _runtimePathView(rule.path),
      reason: rule.reason,
    );
  }).toList(growable: false);
  final mihomoExecutionSummary =
      _controlV1MihomoExecutionSummary(executionSummary.mihomo);
  return CompileResultView(
    configHash: configHash,
    configYaml: configYaml,
    warnings: warningList,
    runtimeRulesApplied: rules,
    executionSummary: mihomoExecutionSummary,
  );
}

MihomoExecutionSummaryView _controlV1MihomoExecutionSummary(
  pb.MihomoExecutionSummary summary,
) {
  final firstMatchRuleTarget =
      summary.hasFirstMatchRuleTarget() ? summary.firstMatchRuleTarget : null;
  if (summary.tunExecutionMode !=
          pb.TunnelArtifactTunExecutionMode
              .TUNNEL_ARTIFACT_TUN_EXECUTION_MODE_HOST_EXTERNAL_FD ||
      summary.configTunEnabled ||
      summary.configAutoRouteEnabled ||
      summary.configStrictRouteEnabled ||
      summary.configRouteAutoDetectInterfaceEnabled ||
      summary.hostStrictRouteEnabled && !summary.hostAutoRouteEnabled ||
      !summary.dnsHijackEnabled ||
      !const {'system', 'gvisor', 'mixed'}.contains(summary.tunStack) ||
      summary.tunMtu < 576 ||
      summary.tunMtu > 65535 ||
      (firstMatchRuleTarget != null &&
          (firstMatchRuleTarget.isEmpty ||
              firstMatchRuleTarget != firstMatchRuleTarget.trim() ||
              firstMatchRuleTarget.length > 1024))) {
    throw const FormatException(
      'typed Mihomo execution summary is invalid',
    );
  }
  return MihomoExecutionSummaryView(
    tunExecutionMode: TunnelTunExecutionModeView.hostExternalFd,
    hostAutoRouteEnabled: summary.hostAutoRouteEnabled,
    hostStrictRouteEnabled: summary.hostStrictRouteEnabled,
    configTunEnabled: summary.configTunEnabled,
    configAutoRouteEnabled: summary.configAutoRouteEnabled,
    configStrictRouteEnabled: summary.configStrictRouteEnabled,
    configRouteAutoDetectInterfaceEnabled:
        summary.configRouteAutoDetectInterfaceEnabled,
    dnsHijackEnabled: summary.dnsHijackEnabled,
    tunStack: summary.tunStack,
    tunMtu: summary.tunMtu,
    routeRuleCount: summary.routeRuleCount,
    proxyCount: summary.proxyCount,
    proxyGroupCount: summary.proxyGroupCount,
    firstMatchRuleTarget: firstMatchRuleTarget,
  );
}

control.SetSelectorGroupSelectionRequest
    controlV1SelectorGroupSelectionRequest({
  required String profileId,
  required String expectedConfigurationRevision,
  required BigInt expectedControlRevision,
  required SelectorGroupSelectionAction action,
  bool? closeExistingConnections,
}) {
  final validAction = switch (action) {
    SelectGroupMemberAction() =>
      action.groupName.trim().isNotEmpty && action.memberName.trim().isNotEmpty,
    ResetGroupSelectionAction() => action.groupName.trim().isNotEmpty,
    ResetAllGroupSelectionsAction() => true,
  };
  if (!_profileContentSha256Pattern.hasMatch(expectedConfigurationRevision) ||
      expectedControlRevision.isNegative ||
      expectedControlRevision.bitLength > 64 ||
      !validAction) {
    throw const NetPilotControlV1Exception(
        'selector override command is invalid');
  }
  final command = control.SetSelectorGroupSelectionRequest(
    profileId: profileId,
    expectedConfigurationRevision: expectedConfigurationRevision,
    expectedControlRevision: Int64.parseInt(expectedControlRevision.toString()),
    closeExistingConnections: closeExistingConnections,
  );
  switch (action) {
    case SelectGroupMemberAction():
      command.select = control.SelectGroupMember(
          groupName: action.groupName, memberName: action.memberName);
    case ResetGroupSelectionAction():
      command.resetGroup =
          control.ResetGroupSelection(groupName: action.groupName);
    case ResetAllGroupSelectionsAction():
      command.resetAll = control.ResetAllGroupSelections();
  }
  return command;
}

SelectorGroupSelectionCommit controlV1SelectorGroupSelectionCommit(
  control.SetSelectorGroupSelectionResponse response,
  control.SetSelectorGroupSelectionRequest command,
) {
  final controlRevision =
      BigInt.parse(response.controlRevision.toStringUnsigned());
  final expectedRevision =
      BigInt.parse(command.expectedControlRevision.toStringUnsigned());
  if (response.profileId != command.profileId ||
      !response.hasMutation() ||
      controlRevision != expectedRevision + BigInt.one ||
      !response.appliesToNewConnections ||
      response.closeExistingConnections != command.closeExistingConnections) {
    throw const NetPilotControlV1Exception(
        'selector override commit does not match its command');
  }
  return SelectorGroupSelectionCommit(
    profileId: response.profileId,
    handle: NetPilotMutationHandle(response.mutation.ref),
    stateVersion: controlV1StateVersionView(response.mutation.stateVersion),
    controlRevision: controlRevision,
    appliesToNewConnections: response.appliesToNewConnections,
    closeExistingConnections: response.closeExistingConnections,
  );
}

SelectorGroupOverridesView _selectorGroupOverridesView(
  pb.SelectorGroupOverridesSnapshot snapshot,
) {
  final selections = <String, String>{};
  for (final selection in snapshot.selections) {
    if (selections.containsKey(selection.groupName)) {
      throw const FormatException('selector override group is duplicated');
    }
    selections[selection.groupName] = selection.selectedMember;
  }
  return SelectorGroupOverridesView(
    controlRevision: BigInt.parse(snapshot.controlRevision.toStringUnsigned()),
    selections: selections,
  );
}

RuntimeConfigView controlV1RuntimeConfigView(
  pb.RuntimeConfigResponse response,
) {
  if (response.configurationRevision.isNotEmpty &&
      !RegExp(r'^sha256:[0-9a-f]{64}$')
          .hasMatch(response.configurationRevision)) {
    throw const FormatException('runtime configuration revision is invalid');
  }
  final profileId = response.profileId;
  if (profileId.trim().isEmpty ||
      profileId.trim() != profileId ||
      !response.hasStateVersion() ||
      !response.hasRuntimePolicy() ||
      response.observations.length > 200 ||
      response.metricSamples.length > 200 ||
      response.changeHistory.length > 50 ||
      response.observationTotal < response.observations.length ||
      response.metricSampleTotal < response.metricSamples.length ||
      response.changeHistoryTotal < response.changeHistory.length) {
    throw const FormatException(
      'runtime config response violates its typed snapshot bounds',
    );
  }
  _requireRuntimeProfile(response.runtimePolicy.profileId, profileId);
  if (!response.runtimePolicy.hasEnabled()) {
    throw const FormatException(
      'runtime policy omitted required enabled presence',
    );
  }
  for (final rule in response.ruleOverlays) {
    _requireRuntimeProfile(rule.profileId, profileId);
  }
  for (final cache in response.decisionCache) {
    _requireRuntimeProfile(cache.profileId, profileId);
  }
  for (final observation in response.observations) {
    _requireRuntimeProfile(observation.profileId, profileId);
  }
  for (final sample in response.metricSamples) {
    _requireRuntimeProfile(sample.profileId, profileId);
  }
  for (final change in response.changeHistory) {
    _requireRuntimeProfile(change.profileId, profileId);
    if (change.hasPreviousRuntimePolicy()) {
      _requireRuntimeProfile(change.previousRuntimePolicy.profileId, profileId);
    }
    if (change.hasPreviousRuleOverlay()) {
      _requireRuntimeProfile(change.previousRuleOverlay.profileId, profileId);
    }
    if (change.hasPreviousDecisionCache()) {
      _requireRuntimeProfile(change.previousDecisionCache.profileId, profileId);
    }
    for (final sample in change.previousMetricSamples) {
      _requireRuntimeProfile(sample.profileId, profileId);
    }
  }

  return RuntimeConfigView(
    profileId: profileId,
    stateVersion: controlV1StateVersionView(response.stateVersion),
    configurationRevision: response.configurationRevision,
    selectorOverrides: response.hasSelectorOverrides()
        ? _selectorGroupOverridesView(response.selectorOverrides)
        : null,
    runtimePolicy: _runtimePolicyView(response.runtimePolicy),
    routingPolicy: response.hasRoutingPolicy()
        ? _routingPolicyBundleView(response.routingPolicy, profileId)
        : null,
    adaptiveRoutingPolicy: response.hasAdaptiveRoutingPolicy()
        ? _adaptiveRoutingPolicySummaryView(response.adaptiveRoutingPolicy)
        : null,
    adaptiveRoutingMigration: response.hasAdaptiveRoutingMigration()
        ? _adaptiveRoutingMigrationPreviewView(
            response.adaptiveRoutingMigration,
          )
        : null,
    availablePaths:
        response.availablePaths.map(_runtimePathView).toList(growable: false),
    ruleOverlays:
        response.ruleOverlays.map(_runtimeRuleView).toList(growable: false),
    decisionCache:
        response.decisionCache.map(_decisionCacheView).toList(growable: false),
    observations: response.observations
        .map(_runtimeObservationView)
        .toList(growable: false),
    observationTotal: response.observationTotal,
    metricSamples:
        response.metricSamples.map(_metricSampleView).toList(growable: false),
    metricSampleTotal: response.metricSampleTotal,
    changeHistory:
        response.changeHistory.map(_runtimeChangeView).toList(growable: false),
    changeHistoryTotal: response.changeHistoryTotal,
  );
}

AdaptiveRoutingPolicySummaryView _adaptiveRoutingPolicySummaryView(
  pb.AdaptiveRoutingPolicySummary value,
) {
  if (!value.hasOptimizationEnabled() ||
      !value.hasDirectAllowed() ||
      !value.hasProxyAllowed() ||
      !value.hasConnectionFallbackEnabled()) {
    throw const FormatException(
      'adaptive-routing policy summary omitted required presence',
    );
  }
  return AdaptiveRoutingPolicySummaryView(
    schemaVersion: value.schemaVersion,
    canonicalPolicySha256: value.canonicalPolicySha256,
    adaptiveScope: switch (value.adaptiveScope) {
      pb.AdaptiveRoutingScope.ADAPTIVE_ROUTING_SCOPE_FALLBACK_ONLY =>
        AdaptiveRoutingScopeView.fallbackOnly,
      pb.AdaptiveRoutingScope.ADAPTIVE_ROUTING_SCOPE_SELECTED_RULES =>
        AdaptiveRoutingScopeView.selectedRules,
      pb.AdaptiveRoutingScope.ADAPTIVE_ROUTING_SCOPE_ALL_RULES =>
        AdaptiveRoutingScopeView.allRules,
      _ => throw const FormatException(
          'adaptive-routing scope is invalid',
        ),
    },
    enforcementMode: _adaptiveRoutingEnforcementModeView(
      value.enforcementMode,
    ),
    optimizationEnabled: value.optimizationEnabled,
    allowedPathCount: value.allowedPathCount,
    directAllowed: value.directAllowed,
    proxyAllowed: value.proxyAllowed,
    connectionFallbackEnabled: value.connectionFallbackEnabled,
    maxParallelAttempts: value.maxParallelAttempts,
  );
}

AdaptiveRoutingMigrationPreviewView _adaptiveRoutingMigrationPreviewView(
  pb.AdaptiveRoutingMigrationPreview value,
) {
  if (!value.hasBehaviorEquivalent()) {
    throw const FormatException(
      'adaptive-routing migration preview omitted required presence',
    );
  }
  return AdaptiveRoutingMigrationPreviewView(
    state: switch (value.state) {
      pb.AdaptiveRoutingMigrationState
            .ADAPTIVE_ROUTING_MIGRATION_STATE_NOT_REQUIRED =>
        AdaptiveRoutingMigrationStateView.notRequired,
      pb.AdaptiveRoutingMigrationState
            .ADAPTIVE_ROUTING_MIGRATION_STATE_PREVIEW_REQUIRED =>
        AdaptiveRoutingMigrationStateView.previewRequired,
      pb.AdaptiveRoutingMigrationState
            .ADAPTIVE_ROUTING_MIGRATION_STATE_APPLIED =>
        AdaptiveRoutingMigrationStateView.applied,
      _ => throw const FormatException(
          'adaptive-routing migration state is invalid',
        ),
    },
    sourceModelVersion: value.sourceModelVersion,
    targetModelVersion: value.targetModelVersion,
    targetBuiltIn: value.hasTargetBuiltIn()
        ? _builtInPolicyRefView(value.targetBuiltIn)
        : null,
    currentCanonicalPolicySha256: value.currentCanonicalPolicySha256,
    targetCanonicalPolicySha256: value.targetCanonicalPolicySha256,
    behaviorEquivalent: value.behaviorEquivalent,
    selectedProxyPath: value.hasSelectedProxyPath()
        ? _runtimePathView(value.selectedProxyPath)
        : null,
  );
}

AdaptiveRoutingEnforcementModeView _adaptiveRoutingEnforcementModeView(
  pb.AdaptiveRoutingEnforcementMode value,
) =>
    switch (value) {
      pb.AdaptiveRoutingEnforcementMode
            .ADAPTIVE_ROUTING_ENFORCEMENT_MODE_OBSERVE =>
        AdaptiveRoutingEnforcementModeView.observe,
      pb.AdaptiveRoutingEnforcementMode
            .ADAPTIVE_ROUTING_ENFORCEMENT_MODE_ENFORCE =>
        AdaptiveRoutingEnforcementModeView.enforce,
      _ => throw const FormatException(
          'adaptive-routing enforcement mode is invalid',
        ),
    };

void _requireRuntimeProfile(String actual, String expected) {
  if (actual != expected) {
    throw const FormatException(
      'runtime config contains data from another profile',
    );
  }
}

RuntimePolicyView _runtimePolicyView(pb.RuntimePolicy policy) {
  if (policy.cacheTtlSeconds.toInt() <= 0 ||
      policy.suspectThreshold <= 0 ||
      policy.probeTimeoutMs <= 0 ||
      policy.probeExpected.trim().isEmpty ||
      policy.bandwidthBytes.toInt() <= 0) {
    throw const FormatException('runtime policy contains invalid bounds');
  }
  return RuntimePolicyView(
    enabled: policy.enabled,
    candidatePaths:
        policy.candidatePaths.map(_runtimePathView).toList(growable: false),
    strategy: _runtimeStrategyName(policy.strategy),
    logLevel: _runtimeLogLevelName(policy.logLevel),
    cacheTtlSeconds: policy.cacheTtlSeconds.toInt(),
    suspectThreshold: policy.suspectThreshold,
    probeTimeoutMs: policy.probeTimeoutMs,
    probeExpected: policy.probeExpected,
    bandwidthBytes: policy.bandwidthBytes.toInt(),
  );
}

RuleOverlayView _runtimeRuleView(pb.RuleOverlay rule) {
  if (rule.id.trim().isEmpty || rule.cacheTtlSeconds.toInt() <= 0) {
    throw const FormatException('runtime rule contains invalid identity');
  }
  return RuleOverlayView(
    id: rule.id,
    name: rule.name,
    enabled: rule.enabled,
    kind: rule.kind,
    value: rule.value,
    strategy: _runtimeStrategyName(rule.strategy),
    cacheTtlSeconds: rule.cacheTtlSeconds.toInt(),
    candidatePaths:
        rule.candidatePaths.map(_runtimePathView).toList(growable: false),
    fixedPath: rule.hasFixedPath() ? _runtimePathView(rule.fixedPath) : null,
  );
}

DecisionCacheView _decisionCacheView(pb.DecisionCache cache) {
  if (cache.id.trim().isEmpty || !cache.hasSelectedPath()) {
    throw const FormatException('decision cache contains invalid identity');
  }
  return DecisionCacheView(
    id: cache.id,
    matchKind: cache.matchKind,
    matchValue: cache.matchValue,
    selectedPath: _runtimePathView(cache.selectedPath),
    strategy: _runtimeStrategyName(cache.strategy),
    reason: cache.reason,
    source: cache.source,
    sampleCount: cache.sampleCount,
    lastSampleAt: cache.lastSampleUnixSeconds.toInt(),
    confidence: cache.confidence,
    latencyMs: cache.latencyMs.toInt(),
    throughputBps: cache.throughputBps.toInt(),
    successRate: cache.successRate,
    expiresAt: cache.expiresUnixSeconds.toInt(),
  );
}

RuntimeObservationView _runtimeObservationView(pb.RuntimeObservation value) {
  if (value.id.trim().isEmpty || !value.hasProvenance()) {
    throw const FormatException(
      'runtime observation omitted its identity or provenance',
    );
  }
  final provenance = _runtimeEvidenceProvenanceView(value.provenance);
  if (provenance.profileId != value.profileId) {
    throw const FormatException('runtime observation provenance differs');
  }
  final transfer = value.hasTransfer() ? value.transfer : null;
  final decision = value.routeDecision;
  return RuntimeObservationView(
    id: value.id,
    profileId: value.profileId,
    state: value.state,
    network: value.network,
    host: value.host,
    destination: value.destination,
    rule: value.rule,
    outbound: value.outbound,
    outboundType: value.outboundType,
    chain: value.chain.toList(growable: false),
    uploadBytes: value.uploadBytes.toInt(),
    downloadBytes: value.downloadBytes.toInt(),
    createdAt: value.createdUnixSeconds.toInt(),
    observedAt: value.observedUnixSeconds.toInt(),
    closedAt: value.closedUnixSeconds.toInt(),
    suspect: value.suspect,
    reason: value.reason,
    provenance: provenance,
    routeSource: switch (value.routeSource) {
      pb.RuntimeRouteSource.RUNTIME_ROUTE_SOURCE_YAML =>
        RuntimeRouteSource.yaml,
      pb.RuntimeRouteSource.RUNTIME_ROUTE_SOURCE_NETPILOT =>
        RuntimeRouteSource.netpilot,
      _ => RuntimeRouteSource.unknown,
    },
    routeDecision: decision.originalAdapter.isEmpty
        ? null
        : RuntimeRouteDecisionView(
            originalAdapter: decision.originalAdapter,
            originalLeaf: decision.originalLeaf,
            reason: switch (decision.reason) {
              pb.RuntimeRouteChangeReason
                    .RUNTIME_ROUTE_CHANGE_REASON_FALLBACK =>
                RuntimeRouteChangeReason.fallback,
              pb.RuntimeRouteChangeReason
                    .RUNTIME_ROUTE_CHANGE_REASON_TRANSFER_COMPARISON =>
                RuntimeRouteChangeReason.transferComparison,
              pb.RuntimeRouteChangeReason.RUNTIME_ROUTE_CHANGE_REASON_TRIAL =>
                RuntimeRouteChangeReason.trial,
              _ => RuntimeRouteChangeReason.unknown,
            },
            grantSha256: decision.grantSha256,
            review: RuntimeRouteReview.read(
              network: value.network,
              basis: decision.selectionBasis.name
                  .replaceFirst('RUNTIME_ROUTE_SELECTION_BASIS_', '')
                  .toLowerCase(),
              count: decision.candidateCount,
              directCandidate: decision.directCandidate,
              directRaced: decision.directRaced,
              serverHelloUs: decision.serverHelloUs.toInt(),
              directMissingIpVersion: decision.directMissingIpVersion,
              selectionDetail: decision.selectionDetail.name
                  .replaceFirst('RUNTIME_SELECTION_DETAIL_', '')
                  .toLowerCase(),
              priorDeliveryGapMs: decision.priorDeliveryGapMs,
              tlsRaceSkip: decision.tlsRaceSkip.name
                  .replaceFirst('RUNTIME_TLS_RACE_SKIP_', '')
                  .toLowerCase(),
            ),
          ),
    transfer: transfer == null ||
            transfer.windows.isEmpty ||
            transfer.windows.length > 8
        ? null
        : RuntimeTransferObservationView(
            nativeOwnerEpoch: transfer.nativeOwnerEpoch,
            attemptId: transfer.attemptId,
            windows: [
              for (final window in transfer.windows)
                RuntimeTransferWindowView(
                  sequence: window.sequence.toInt(),
                  startedUnixNs: window.startedUnixNs.toInt(),
                  observedUnixNs: window.observedUnixNs.toInt(),
                  elapsedNs: window.elapsedNs.toInt(),
                  uploadStartBytes: window.uploadStartBytes.toInt(),
                  uploadEndBytes: window.uploadEndBytes.toInt(),
                  downloadStartBytes: window.downloadStartBytes.toInt(),
                  downloadEndBytes: window.downloadEndBytes.toInt(),
                  terminal: window.terminal,
                ),
            ],
          ),
  );
}

RuntimeObservationView controlV1RuntimeObservationView(
  pb.RuntimeObservation value,
) =>
    _runtimeObservationView(value);

MetricSampleView _metricSampleView(pb.MetricSample value) {
  if (!value.hasPath() || !value.hasProvenance()) {
    throw const FormatException(
      'runtime metric sample omitted its path or provenance',
    );
  }
  final provenance = _runtimeEvidenceProvenanceView(value.provenance);
  if (provenance.profileId != value.profileId) {
    throw const FormatException('runtime metric sample provenance differs');
  }
  return MetricSampleView(
    id: value.id,
    profileId: value.profileId,
    matchKind: value.matchKind,
    matchValue: value.matchValue,
    path: _runtimePathView(value.path),
    success: value.success,
    latencyMs: value.latencyMs.toInt(),
    throughputBps: value.throughputBps.toInt(),
    transferBytes: value.transferBytes.toInt(),
    failureReason: value.failureReason,
    recordedAt: value.recordedUnixSeconds.toInt(),
    provenance: provenance,
  );
}

MetricSampleView controlV1MetricSampleView(pb.MetricSample value) =>
    _metricSampleView(value);

RuntimeChangeView _runtimeChangeView(pb.RuntimeChange value) {
  if (value.id.trim().isEmpty) {
    throw const FormatException('runtime change omitted its identity');
  }
  return RuntimeChangeView(
    id: value.id,
    profileId: value.profileId,
    kind: value.kind,
    action: value.action,
    targetId: value.targetId,
    matchKind: value.matchKind,
    matchValue: value.matchValue,
    selectedPath: value.selectedPath,
    summary: value.summary,
    rollbackAction: value.rollbackAction,
    createdAt: value.createdUnixSeconds.toInt(),
    previousRuntimePolicy: value.hasPreviousRuntimePolicy()
        ? _runtimePolicyView(value.previousRuntimePolicy)
        : null,
    previousRuleOverlay: value.hasPreviousRuleOverlay()
        ? _runtimeRuleView(value.previousRuleOverlay)
        : null,
    previousDecisionCache: value.hasPreviousDecisionCache()
        ? _decisionCacheView(value.previousDecisionCache)
        : null,
    previousMetricSamples: value.previousMetricSamples
        .map(_metricSampleView)
        .toList(growable: false),
  );
}

RuntimeChangeView controlV1RuntimeChangeView(pb.RuntimeChange value) =>
    _runtimeChangeView(value);

PathRefView _runtimePathView(pb.PathRef path) {
  switch (path.type) {
    case pb.PathType.PATH_TYPE_DIRECT:
      if (path.name.isNotEmpty) {
        throw const FormatException('direct runtime path must be unnamed');
      }
      return PathRefView(type: 'direct', name: '');
    case pb.PathType.PATH_TYPE_PROXY_GROUP:
      if (path.name.trim().isEmpty) {
        throw const FormatException('proxy-group runtime path needs a name');
      }
      return PathRefView(type: 'proxy_group', name: path.name);
    case pb.PathType.PATH_TYPE_NODE:
      if (path.name.trim().isEmpty) {
        throw const FormatException('node runtime path needs a name');
      }
      return PathRefView(type: 'node', name: path.name);
    case pb.PathType.PATH_TYPE_UNSPECIFIED:
    default:
      throw const FormatException(
          'runtime path type is unspecified or unknown');
  }
}

String _runtimeStrategyName(pb.RuntimeStrategy value) {
  switch (value) {
    case pb.RuntimeStrategy.RUNTIME_STRATEGY_BALANCED:
      return 'balanced';
    case pb.RuntimeStrategy.RUNTIME_STRATEGY_MANUAL_ORDER:
      return 'manual_order';
    case pb.RuntimeStrategy.RUNTIME_STRATEGY_LATENCY_FIRST:
      return 'latency_first';
    case pb.RuntimeStrategy.RUNTIME_STRATEGY_BANDWIDTH_FIRST:
      return 'bandwidth_first';
    case pb.RuntimeStrategy.RUNTIME_STRATEGY_STICKY:
      return 'sticky';
    case pb.RuntimeStrategy.RUNTIME_STRATEGY_UNSPECIFIED:
    default:
      throw const FormatException('runtime strategy is unspecified or unknown');
  }
}

String _runtimeLogLevelName(pb.RuntimeLogLevel value) {
  switch (value) {
    case pb.RuntimeLogLevel.RUNTIME_LOG_LEVEL_ERROR:
      return 'error';
    case pb.RuntimeLogLevel.RUNTIME_LOG_LEVEL_INFO:
      return 'info';
    case pb.RuntimeLogLevel.RUNTIME_LOG_LEVEL_DEBUG:
      return 'debug';
    case pb.RuntimeLogLevel.RUNTIME_LOG_LEVEL_UNSPECIFIED:
    default:
      throw const FormatException(
          'runtime log level is unspecified or unknown');
  }
}

UiPreferencesView controlV1UiPreferencesView(
  pb.LoadUiPreferencesResponse response,
) {
  if (!response.hasPreferences()) {
    throw const FormatException(
      'loadUiPreferences response omitted required preference presence',
    );
  }
  return controlV1UiPreferencesMessageView(response.preferences);
}

UiPreferencesView controlV1UiPreferencesMessageView(
  pb.UiPreferences preferences,
) {
  if (!preferences.hasSmartRouting() ||
      preferences.languageTag.trim().isEmpty ||
      preferences.languageTag != preferences.languageTag.trim() ||
      preferences.languageTag.length > 63 ||
      !RegExp(r'^[A-Za-z]{2,8}(?:-[A-Za-z0-9]{1,8}){0,7}$')
          .hasMatch(preferences.languageTag) ||
      preferences.generation.isNegative ||
      !validProfileIntroductionSha256(preferences.profileIntroductionSha256)) {
    throw const FormatException(
      'UiPreferences omitted required canonical preference presence',
    );
  }
  return UiPreferencesView(
    language: preferences.languageTag,
    smartRouting: preferences.smartRouting,
    generation: preferences.generation.toInt(),
    quickSettingsHintAcknowledged: preferences.quickSettingsHintAcknowledged,
    startupSelfTestDisabled: preferences.startupSelfTestDisabled,
    profileIntroductionSha256: preferences.profileIntroductionSha256,
  );
}

HostTunnelSnapshotView controlV1HostTunnelSnapshotView(
  pb.TunnelStatusResponse response,
) =>
    controlV1TunnelStatusView(response);

NotificationPermissionView controlV1NotificationPermissionView(
  pb.NotificationPermissionStatusResponse response,
) {
  if (!response.hasGranted() ||
      !response.hasRequired() ||
      !response.hasRequested()) {
    throw const FormatException(
      'notification permission response omitted required presence',
    );
  }
  return NotificationPermissionView(
    granted: response.granted,
    required: response.required,
    requested: response.requested,
  );
}

TunnelStatusView controlV1TunnelStatusView(
  pb.TunnelStatusResponse response,
) {
  if (!response.hasLifecycle() ||
      !response.hasRuntime() ||
      !response.lifecycle.hasState() ||
      !response.lifecycle.hasSession() ||
      !response.lifecycle.hasHostStateVersion() ||
      !response.lifecycle.hasArtifactApply() ||
      !response.runtime.hasTransition()) {
    throw const FormatException(
      'tunnel status omitted a required typed lifecycle or runtime section',
    );
  }

  final lifecycle = response.lifecycle;
  final profileId = lifecycle.hasProfileId() ? lifecycle.profileId : null;
  if (profileId != null &&
      (profileId.isEmpty ||
          profileId.length > 256 ||
          profileId != profileId.trim() ||
          RegExp(r'[\u0000-\u001F\u007F]').hasMatch(profileId))) {
    throw const FormatException('tunnel lifecycle profile id is invalid');
  }

  final state = _tunnelLifecycleState(lifecycle.state);
  final session = _tunnelSessionIdentity(lifecycle.session);
  final artifactApply = _tunnelArtifactApply(lifecycle.artifactApply);
  final failure =
      lifecycle.hasFailure() ? _tunnelFailure(lifecycle.failure) : null;
  if ((state == TunnelLifecycleStateView.running ||
          state == TunnelLifecycleStateView.starting ||
          state == TunnelLifecycleStateView.awaitingAuthorization ||
          state == TunnelLifecycleStateView.stopping) &&
      session is! ActiveTunnelSessionIdentityView) {
    throw const FormatException(
      'active tunnel lifecycle omitted its durable session cursor',
    );
  }
  if (state == TunnelLifecycleStateView.failed && failure == null) {
    throw const FormatException(
      'failed tunnel lifecycle omitted its structured failure',
    );
  }
  if (session is CorruptTunnelSessionIdentityView &&
      state != TunnelLifecycleStateView.failed) {
    throw const FormatException(
      'corrupt tunnel identity requires a failed lifecycle',
    );
  }

  return TunnelStatusView(
    lifecycle: TunnelLifecycleView(
      state: state,
      session: session,
      hostStateVersion:
          controlV1HostStateVersionView(lifecycle.hostStateVersion),
      profileId: profileId,
      artifactApply: artifactApply,
      failure: failure,
    ),
    runtime: _tunnelRuntime(response.runtime),
  );
}

HostDiagnosticsView controlV1HostDiagnosticsView(
  pb.HostDiagnosticsResponse response,
) {
  if (!response.hasDiagnostics()) {
    throw const FormatException(
      'host diagnostics response omitted its typed snapshot',
    );
  }
  final diagnostics = response.diagnostics;
  if (diagnostics.hasObservedUnixMs() &&
      diagnostics.observedUnixMs.isNegative) {
    throw const FormatException(
      'host diagnostics observation time is negative',
    );
  }
  return HostDiagnosticsView(
    app: diagnostics.hasApp()
        ? _hostApplicationDiagnostics(diagnostics.app)
        : null,
    ui: diagnostics.hasUi() ? _uiHostDiagnostics(diagnostics.ui) : null,
    observedAt: diagnostics.hasObservedUnixMs()
        ? diagnostics.observedUnixMs.toInt()
        : null,
    collectionIssues:
        diagnostics.collectionIssues.map(_hostDiagnosticCollectionIssue),
    platform: switch (diagnostics.whichPlatform()) {
      pb.HostDiagnosticsSnapshot_Platform.android =>
        _androidHostDiagnostics(diagnostics.android),
      pb.HostDiagnosticsSnapshot_Platform.notSet => null,
    },
  );
}

TunnelSessionIdentityView _tunnelSessionIdentity(
  pb.TunnelSessionExpectation expectation,
) =>
    switch (expectation.whichCurrent()) {
      pb.TunnelSessionExpectation_Current.absent when expectation.absent =>
        const TunnelSessionIdentityView.absent(),
      pb.TunnelSessionExpectation_Current.session =>
        TunnelSessionIdentityView.session(
          _tunnelSessionCursor(expectation.session),
        ),
      pb.TunnelSessionExpectation_Current.corrupt =>
        TunnelSessionIdentityView.corrupt(
          _corruptTunnelSnapshot(expectation.corrupt),
        ),
      _ => throw const FormatException(
          'tunnel session expectation is missing or malformed',
        ),
    };

TunnelArtifactApplyView _tunnelArtifactApply(
  pb.TunnelArtifactApplySnapshot snapshot,
) {
  if (!snapshot.hasState() || !snapshot.hasRecoveryRequired()) {
    throw const FormatException(
      'artifact apply snapshot omitted required presence',
    );
  }
  final target = snapshot.hasTargetCoreStateVersion()
      ? controlV1StateVersionView(snapshot.targetCoreStateVersion)
      : null;
  final applied = snapshot.hasAppliedCoreStateVersion()
      ? controlV1StateVersionView(snapshot.appliedCoreStateVersion)
      : null;
  final desired = snapshot.hasDesiredArtifact()
      ? _tunnelArtifactIdentity(snapshot.desiredArtifact)
      : null;
  final appliedArtifact = snapshot.hasAppliedArtifact()
      ? _tunnelArtifactIdentity(snapshot.appliedArtifact)
      : null;
  final failure =
      snapshot.hasFailure() ? _tunnelFailure(snapshot.failure) : null;
  final state = switch (snapshot.state) {
    pb.TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_NOT_REQUIRED =>
      TunnelArtifactApplyStateView.notRequired,
    pb.TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_PENDING =>
      TunnelArtifactApplyStateView.pending,
    pb.TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_APPLIED =>
      TunnelArtifactApplyStateView.applied,
    pb.TunnelArtifactApplyState.TUNNEL_ARTIFACT_APPLY_STATE_FAILED =>
      TunnelArtifactApplyStateView.failed,
    _ => throw const FormatException(
        'artifact apply state is unspecified or unknown',
      ),
  };
  return TunnelArtifactApplyView.checked(
    state: state,
    targetCoreStateVersion: target,
    appliedCoreStateVersion: applied,
    desiredArtifact: desired,
    appliedArtifact: appliedArtifact,
    failure: failure,
    recoveryRequired: snapshot.recoveryRequired,
  );
}

TunnelRuntimeView _tunnelRuntime(pb.TunnelRuntimeSnapshot runtime) {
  final endpoint = runtime.hasControlEndpoint()
      ? TunnelControlEndpointView(
          host: runtime.controlEndpoint.hasHost()
              ? runtime.controlEndpoint.host
              : null,
          port: runtime.controlEndpoint.hasPort()
              ? runtime.controlEndpoint.port
              : null,
        )
      : null;
  if (endpoint?.port case final port? when port <= 0 || port > 65535) {
    throw const FormatException('tunnel control endpoint port is invalid');
  }
  if (endpoint?.host case final host?
      when host.isEmpty || host != host.trim()) {
    throw const FormatException('tunnel control endpoint host is invalid');
  }
  final transition = runtime.transition;
  if (!transition.hasPhase()) {
    throw const FormatException('tunnel transition omitted its phase');
  }
  return TunnelRuntimeView.withEvents(
    hostRuntimeActive:
        runtime.hasHostRuntimeActive() ? runtime.hostRuntimeActive : null,
    ingressActive: runtime.hasIngressActive() ? runtime.ingressActive : null,
    controlEndpointActive: runtime.hasControlEndpointActive()
        ? runtime.controlEndpointActive
        : null,
    nativeOwnerConfirmed:
        runtime.hasNativeOwnerConfirmed() ? runtime.nativeOwnerConfirmed : null,
    controlEndpoint: endpoint,
    monitor: runtime.hasMonitor() ? _runtimeMonitor(runtime.monitor) : null,
    events: runtime.events.map(_tunnelRuntimeEvent),
    observedAt:
        runtime.hasObservedUnixMs() ? runtime.observedUnixMs.toInt() : null,
    activeSince: runtime.hasActiveSinceUnixMs()
        ? runtime.activeSinceUnixMs.toInt()
        : null,
    activeElapsedMs:
        runtime.hasActiveElapsedMs() ? runtime.activeElapsedMs.toInt() : null,
    transition: TunnelTransitionView(
      phase: _tunnelTransitionPhase(transition.phase),
      startedAt: transition.hasStartedUnixMs()
          ? transition.startedUnixMs.toInt()
          : null,
      elapsedMs:
          transition.hasElapsedMs() ? transition.elapsedMs.toInt() : null,
      timeoutMs:
          transition.hasTimeoutMs() ? transition.timeoutMs.toInt() : null,
    ),
  );
}

RuntimeMonitorStatusView _runtimeMonitor(pb.RuntimeMonitorStatus monitor) {
  if (!monitor.hasConnectionState()) {
    throw const FormatException(
      'runtime monitor omitted its connection state',
    );
  }
  return RuntimeMonitorStatusView(
    connectionState: _runtimeMonitorState(monitor.connectionState),
    eventCount: monitor.eventCount.toInt(),
    observationReports: monitor.observationReports.toInt(),
    observationsReported: monitor.observationsReported.toInt(),
    metricReports: monitor.metricReports.toInt(),
    metricSamplesReported: monitor.metricSamplesReported.toInt(),
    successfulMetricSamplesSkipped:
        monitor.successfulMetricSamplesSkipped.toInt(),
    skippedEventCount: monitor.skippedEventCount.toInt(),
    probeQueued: monitor.probeQueued.toInt(),
    probeRun: monitor.probeRun.toInt(),
    reportFailures: monitor.reportFailures.toInt(),
    lastError: monitor.lastError,
    pendingEventBatches: monitor.pendingEventBatches.toInt(),
    droppedEventBatches: monitor.droppedEventBatches.toInt(),
    routeAuthoritySource: monitor.hasRouteAuthoritySource()
        ? _routeAuthoritySourceView(monitor.routeAuthoritySource)
        : null,
    sessionNodeTraffic: monitor.hasSessionNodeTraffic()
        ? Map.unmodifiable({
            for (final entry in monitor.sessionNodeTraffic.nodes.entries)
              entry.key: (
                upload: entry.value.uploadBytes.toInt(),
                download: entry.value.downloadBytes.toInt(),
              ),
          })
        : null,
    scopedEnhancement: monitor.hasScopedEnhancement()
        ? _scopedEnhancementStatusView(monitor.scopedEnhancement)
        : null,
    adaptiveRoutePlan: monitor.hasAdaptiveRoutePlan()
        ? _adaptiveRoutePlanStatusView(monitor.adaptiveRoutePlan)
        : null,
    adaptiveRoutePlanOutcome: monitor.hasAdaptiveRoutePlanOutcome()
        ? _adaptiveRoutePlanOutcomeView(monitor.adaptiveRoutePlanOutcome)
        : null,
    adaptiveRoutePlanRefreshState: switch (
        monitor.adaptiveRoutePlanRefreshState) {
      pb.AdaptiveRoutePlanRefreshState.ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_IDLE =>
        AdaptiveRoutePlanRefreshStateView.idle,
      pb.AdaptiveRoutePlanRefreshState
            .ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_READY =>
        AdaptiveRoutePlanRefreshStateView.ready,
      pb.AdaptiveRoutePlanRefreshState
            .ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_NO_ELIGIBLE_PATH =>
        AdaptiveRoutePlanRefreshStateView.noEligiblePath,
      pb.AdaptiveRoutePlanRefreshState
            .ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_FAILED =>
        AdaptiveRoutePlanRefreshStateView.failed,
      pb.AdaptiveRoutePlanRefreshState
              .ADAPTIVE_ROUTE_PLAN_REFRESH_STATE_UNSPECIFIED
          when !monitor.hasAdaptiveRoutePlan() &&
              !monitor.hasAdaptiveRoutePlanOutcome() =>
        AdaptiveRoutePlanRefreshStateView.idle,
      _ => throw const FormatException(
          'adaptive RoutePlan refresh state is invalid',
        ),
    },
  );
}

RouteAuthoritySourceView _routeAuthoritySourceView(pb.RouteAuthoritySource s) {
  if (!RegExp(r'^rm1:[0-9a-f]{32}:[1-9][0-9]{0,18}$').hasMatch(s.ownerEpoch) ||
      !RegExp(r'^sha256:[0-9a-f]{64}$').hasMatch(s.artifactSha256)) {
    throw const FormatException('native route authority source is invalid');
  }
  if (s.profileId.isEmpty) {
    throw const FormatException('native source profile is missing');
  }
  return RouteAuthoritySourceView(
      ownerEpoch: s.ownerEpoch,
      artifactSha256: s.artifactSha256,
      profileId: s.profileId);
}

ScopedEnhancementExecutionStatusView _scopedEnhancementStatusView(
    pb.ScopedEnhancementExecutionStatus s) {
  final hash = RegExp(r'^sha256:[0-9a-f]{64}$');
  final owner = RegExp(r'^rm1:[0-9a-f]{32}:[1-9][0-9]{0,18}$');
  final empty = !s.current &&
      s.scopeCount == 0 &&
      s.ownerEpoch.isEmpty &&
      s.loadedArtifactSha256.isEmpty &&
      s.validUntilUnixMs == Int64.ZERO &&
      s.networkContextId.isEmpty &&
      s.androidNetworkGeneration == Int64.ZERO &&
      s.networkGeneration == Int64.ZERO &&
      s.dnsEpoch == Int64.ZERO &&
      s.routeEpoch == Int64.ZERO &&
      s.nativeEpoch == Int64.ZERO &&
      s.ruleRevision.isEmpty &&
      s.proxyRevision.isEmpty;
  final loaded = s.scopeCount > 0 &&
      s.scopeCount <= 64 &&
      owner.hasMatch(s.ownerEpoch) &&
      hash.hasMatch(s.loadedArtifactSha256) &&
      s.validUntilUnixMs > Int64.ZERO &&
      RegExp(r'^network:[0-9a-f]{32}$').hasMatch(s.networkContextId) &&
      s.androidNetworkGeneration > Int64.ZERO &&
      s.networkGeneration > Int64.ZERO &&
      s.dnsEpoch > Int64.ZERO &&
      s.routeEpoch > Int64.ZERO &&
      s.nativeEpoch != Int64.ZERO &&
      hash.hasMatch(s.ruleRevision) &&
      hash.hasMatch(s.proxyRevision);
  if (!s.hasInstalled() ||
      !s.hasCurrent() ||
      !s.hasTcpOnly() ||
      s.tcpOnly == s.udpEnabled ||
      !s.current && (s.udpEnabled || s.udpSniffBlocked) ||
      !(s.installed ? loaded : empty)) {
    throw const FormatException(
        'scoped enhancement collection status is invalid');
  }
  return ScopedEnhancementExecutionStatusView(
      installed: s.installed,
      current: s.current,
      scopeCount: s.scopeCount,
      ownerEpoch: s.ownerEpoch,
      artifactSha256: s.loadedArtifactSha256,
      validUntilUnixMs: s.validUntilUnixMs.toInt(),
      tcpOnly: s.tcpOnly,
      udpEnabled: s.udpEnabled,
      udpSniffBlocked: s.udpSniffBlocked);
}

AdaptiveRoutePlanStatusView _adaptiveRoutePlanStatusView(
  pb.AdaptiveRoutePlanStatus value,
) {
  if (!value.hasInstalled()) {
    throw const FormatException(
      'adaptive RoutePlan status omitted installed presence',
    );
  }
  if (!value.installed) {
    return AdaptiveRoutePlanStatusView(installed: false);
  }
  if (value.defaultEntryAbsent) {
    if (value.hasPrimary() ||
        value.hasSecondary() ||
        value.confidenceBps != 0 ||
        value.hedgeDelayMs != 0 ||
        value.eligibleCandidateCount != 0 ||
        value.constraintClass.value != 0 ||
        value.constraintSource.value != 0 ||
        value.reason.value != 0) {
      throw const FormatException(
          'catalog-only status contains a global route');
    }
    return AdaptiveRoutePlanStatusView(
        installed: true,
        defaultEntryAbsent: true,
        profileId: value.profileId,
        profileContentSha256: value.profileContentSha256,
        canonicalPolicySha256: value.canonicalPolicySha256,
        networkContextId: value.networkContextId,
        generation: value.generation.toInt(),
        planCount: value.planCount,
        droppedPlanCount: value.droppedPlanCount,
        validUntilUnixMs: value.validUntilUnixMs.toInt(),
        catalogIdentitySha256: value.catalogIdentitySha256,
        templateCount: value.templateCount,
        targetPlanCount: value.targetPlanCount,
        overlayPlanCount: value.overlayPlanCount,
        temporaryPlanCount: value.temporaryPlanCount,
        persistentPlanCount: value.persistentPlanCount,
        fixedOperationCount: value.fixedOperationCount,
        enforcementMode: switch (value.enforcementMode) {
          pb.AdaptiveRoutingEnforcementMode
                .ADAPTIVE_ROUTING_ENFORCEMENT_MODE_ENFORCE =>
            AdaptiveRouteEnforcementModeView.enforce,
          pb.AdaptiveRoutingEnforcementMode
                .ADAPTIVE_ROUTING_ENFORCEMENT_MODE_OBSERVE =>
            AdaptiveRouteEnforcementModeView.observe,
          _ => throw const FormatException(
              'catalog-only enforcement mode is invalid'),
        });
  }
  if (value.catalogIdentitySha256.isNotEmpty ||
      value.templateCount != 0 ||
      value.targetPlanCount != 0 ||
      value.overlayPlanCount != 0 ||
      value.temporaryPlanCount != 0 ||
      value.persistentPlanCount != 0 ||
      value.fixedOperationCount != 0) {
    throw const FormatException(
        'default route status contains catalog-only fields');
  }
  if (!value.hasPrimary()) {
    throw const FormatException('installed adaptive RoutePlan omitted primary');
  }
  return AdaptiveRoutePlanStatusView(
    installed: true,
    profileId: value.profileId,
    profileContentSha256: value.profileContentSha256,
    canonicalPolicySha256: value.canonicalPolicySha256,
    networkContextId: value.networkContextId,
    generation: value.generation.toInt(),
    planCount: value.planCount,
    droppedPlanCount: value.droppedPlanCount,
    primary: _adaptiveRoutePathView(value.primary),
    secondary:
        value.hasSecondary() ? _adaptiveRoutePathView(value.secondary) : null,
    confidenceBps: value.confidenceBps,
    validUntilUnixMs: value.validUntilUnixMs.toInt(),
    hedgeDelayMs: value.hedgeDelayMs,
    eligibleCandidateCount: value.eligibleCandidateCount,
    constraintClass: switch (value.constraintClass) {
      pb.AdaptiveRouteConstraintClass.ADAPTIVE_ROUTE_CONSTRAINT_CLASS_FIXED =>
        AdaptiveRouteConstraintClassView.fixed,
      pb.AdaptiveRouteConstraintClass
            .ADAPTIVE_ROUTE_CONSTRAINT_CLASS_ADAPTIVE =>
        AdaptiveRouteConstraintClassView.adaptive,
      pb.AdaptiveRouteConstraintClass
            .ADAPTIVE_ROUTE_CONSTRAINT_CLASS_FALLBACK =>
        AdaptiveRouteConstraintClassView.fallback,
      _ => throw const FormatException(
          'adaptive RoutePlan constraint class is invalid',
        ),
    },
    constraintSource: switch (value.constraintSource) {
      pb.AdaptiveRouteConstraintSource
            .ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_FIXED_OVERLAY =>
        AdaptiveRouteConstraintSourceView.fixedOverlay,
      pb.AdaptiveRouteConstraintSource
            .ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_SELECTED_RULE =>
        AdaptiveRouteConstraintSourceView.selectedRule,
      pb.AdaptiveRouteConstraintSource
            .ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_IMPORTED_RULE =>
        AdaptiveRouteConstraintSourceView.importedRule,
      pb.AdaptiveRouteConstraintSource
            .ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_PROFILE_FALLBACK =>
        AdaptiveRouteConstraintSourceView.profileFallback,
      pb.AdaptiveRouteConstraintSource
            .ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_ENGINE_MODE =>
        AdaptiveRouteConstraintSourceView.engineMode,
      pb.AdaptiveRouteConstraintSource
            .ADAPTIVE_ROUTE_CONSTRAINT_SOURCE_RESOLUTION_MISSING =>
        AdaptiveRouteConstraintSourceView.resolutionMissing,
      _ => throw const FormatException(
          'adaptive RoutePlan constraint source is invalid',
        ),
    },
    enforcementMode: switch (value.enforcementMode) {
      pb.AdaptiveRoutingEnforcementMode
            .ADAPTIVE_ROUTING_ENFORCEMENT_MODE_OBSERVE =>
        AdaptiveRouteEnforcementModeView.observe,
      pb.AdaptiveRoutingEnforcementMode
            .ADAPTIVE_ROUTING_ENFORCEMENT_MODE_ENFORCE =>
        AdaptiveRouteEnforcementModeView.enforce,
      _ => throw const FormatException(
          'adaptive RoutePlan enforcement mode is invalid',
        ),
    },
    reason: switch (value.reason) {
      pb.AdaptiveRoutePlanReason.ADAPTIVE_ROUTE_PLAN_REASON_FIXED_PATH =>
        AdaptiveRoutePlanReasonView.fixedPath,
      pb.AdaptiveRoutePlanReason
            .ADAPTIVE_ROUTE_PLAN_REASON_ONLY_ELIGIBLE_PATH =>
        AdaptiveRoutePlanReasonView.onlyEligiblePath,
      pb.AdaptiveRoutePlanReason
            .ADAPTIVE_ROUTE_PLAN_REASON_HIGHEST_WEIGHTED_SCORE =>
        AdaptiveRoutePlanReasonView.highestWeightedScore,
      pb.AdaptiveRoutePlanReason
            .ADAPTIVE_ROUTE_PLAN_REASON_PREFERENCE_TIE_BREAK =>
        AdaptiveRoutePlanReasonView.preferenceTieBreak,
      pb.AdaptiveRoutePlanReason
            .ADAPTIVE_ROUTE_PLAN_REASON_PREVIOUS_PLAN_HYSTERESIS =>
        AdaptiveRoutePlanReasonView.previousPlanHysteresis,
      pb.AdaptiveRoutePlanReason
            .ADAPTIVE_ROUTE_PLAN_REASON_TARGET_TRANSFER_PREFERRED =>
        AdaptiveRoutePlanReasonView.targetTransferPreferred,
      _ => throw const FormatException(
          'adaptive RoutePlan reason is invalid',
        ),
    },
  );
}

AdaptiveRoutePathView _adaptiveRoutePathView(pb.PathRef value) {
  final path = _runtimePathView(value);
  return AdaptiveRoutePathView(type: path.type, name: path.name);
}

AdaptiveRoutePlanOutcomeView _adaptiveRoutePlanOutcomeView(
  pb.AdaptiveRoutePlanOutcome value,
) {
  if (!value.hasHedged()) {
    throw const FormatException(
      'adaptive RoutePlan outcome omitted hedged presence',
    );
  }
  return AdaptiveRoutePlanOutcomeView(
    generation: value.generation.toInt(),
    recommendedAdapter: value.recommendedAdapter,
    winnerAdapter: value.winnerAdapter,
    failedCandidateCount: value.failedCandidateCount,
    hedged: value.hedged,
    observedUnixMs: value.observedUnixMs.toInt(),
  );
}

TunnelRuntimeEventView _tunnelRuntimeEvent(pb.TunnelRuntimeEvent event) {
  if (!event.hasKind() || !event.hasObservedUnixMs()) {
    throw const FormatException(
      'tunnel runtime event omitted required typed evidence',
    );
  }
  return TunnelRuntimeEventView(
    kind: _tunnelRuntimeEventKind(event.kind),
    observedAt: event.observedUnixMs.toInt(),
    detail: event.detail,
    lifecycleState: event.hasLifecycleState()
        ? _tunnelLifecycleState(event.lifecycleState)
        : null,
  );
}

TunnelFailureView _tunnelFailure(common.StructuredError error) {
  if (!error.hasCode() ||
      !error.hasOrigin() ||
      !error.hasMessage() ||
      error.message.isEmpty ||
      error.message != error.message.trim()) {
    throw const FormatException('structured tunnel failure is malformed');
  }
  final violations = <String, String>{};
  for (final violation in error.fieldViolations) {
    if (violation.field_1.isEmpty ||
        violations.containsKey(violation.field_1)) {
      throw const FormatException(
        'structured tunnel failure has invalid field violations',
      );
    }
    violations[violation.field_1] = violation.description;
  }
  return TunnelFailureView.remoteWithDetails(
    code: error.code.value,
    origin: error.origin.value,
    message: error.message,
    retryable: error.retryable,
    fieldViolations: violations,
    metadata: error.metadata,
  );
}

TunnelLifecycleStateView _tunnelLifecycleState(
  pb.TunnelLifecycleState state,
) =>
    switch (state) {
      pb.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED =>
        TunnelLifecycleStateView.stopped,
      pb.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_AWAITING_AUTHORIZATION =>
        TunnelLifecycleStateView.awaitingAuthorization,
      pb.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STARTING =>
        TunnelLifecycleStateView.starting,
      pb.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_RUNNING =>
        TunnelLifecycleStateView.running,
      pb.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPING =>
        TunnelLifecycleStateView.stopping,
      pb.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_FAILED =>
        TunnelLifecycleStateView.failed,
      _ => throw const FormatException(
          'tunnel lifecycle state is unspecified or unknown',
        ),
    };

TunnelTransitionPhaseView _tunnelTransitionPhase(
  pb.TunnelTransitionPhase phase,
) =>
    switch (phase) {
      pb.TunnelTransitionPhase.TUNNEL_TRANSITION_PHASE_IDLE =>
        TunnelTransitionPhaseView.idle,
      pb.TunnelTransitionPhase
            .TUNNEL_TRANSITION_PHASE_REQUESTING_HOST_RUNTIME =>
        TunnelTransitionPhaseView.requestingHostRuntime,
      pb.TunnelTransitionPhase.TUNNEL_TRANSITION_PHASE_AWAITING_AUTHORIZATION =>
        TunnelTransitionPhaseView.awaitingAuthorization,
      pb.TunnelTransitionPhase.TUNNEL_TRANSITION_PHASE_STARTING_RUNTIME =>
        TunnelTransitionPhaseView.startingRuntime,
      pb.TunnelTransitionPhase.TUNNEL_TRANSITION_PHASE_STOPPING_RUNTIME =>
        TunnelTransitionPhaseView.stoppingRuntime,
      pb.TunnelTransitionPhase.TUNNEL_TRANSITION_PHASE_RECOVERING =>
        TunnelTransitionPhaseView.recovering,
      _ => throw const FormatException(
          'tunnel transition phase is unspecified or unknown',
        ),
    };

TunnelRuntimeEventKindView _tunnelRuntimeEventKind(
  pb.TunnelRuntimeEventKind kind,
) =>
    switch (kind) {
      pb.TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_LIFECYCLE_CHANGED =>
        TunnelRuntimeEventKindView.lifecycleChanged,
      pb.TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_START_REQUESTED =>
        TunnelRuntimeEventKindView.startRequested,
      pb.TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_START_DELIVERED =>
        TunnelRuntimeEventKindView.startDelivered,
      pb.TunnelRuntimeEventKind
            .TUNNEL_RUNTIME_EVENT_KIND_AUTHORIZATION_REQUESTED =>
        TunnelRuntimeEventKindView.authorizationRequested,
      pb.TunnelRuntimeEventKind
            .TUNNEL_RUNTIME_EVENT_KIND_AUTHORIZATION_DENIED =>
        TunnelRuntimeEventKindView.authorizationDenied,
      pb.TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_START_TIMED_OUT =>
        TunnelRuntimeEventKindView.startTimedOut,
      pb.TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_STOP_REQUESTED =>
        TunnelRuntimeEventKindView.stopRequested,
      pb.TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_STOPPED =>
        TunnelRuntimeEventKindView.stopped,
      pb.TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_RUNTIME_FAILED =>
        TunnelRuntimeEventKindView.runtimeFailed,
      pb.TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_MONITOR_FAILED =>
        TunnelRuntimeEventKindView.monitorFailed,
      pb.TunnelRuntimeEventKind.TUNNEL_RUNTIME_EVENT_KIND_RECOVERY_REQUIRED =>
        TunnelRuntimeEventKindView.recoveryRequired,
      _ => throw const FormatException(
          'tunnel runtime event kind is unspecified or unknown',
        ),
    };

RuntimeMonitorConnectionStateView _runtimeMonitorState(
  pb.RuntimeMonitorConnectionState state,
) =>
    switch (state) {
      pb.RuntimeMonitorConnectionState.RUNTIME_MONITOR_CONNECTION_STATE_NEW =>
        RuntimeMonitorConnectionStateView.fresh,
      pb.RuntimeMonitorConnectionState
            .RUNTIME_MONITOR_CONNECTION_STATE_STARTING =>
        RuntimeMonitorConnectionStateView.starting,
      pb.RuntimeMonitorConnectionState
            .RUNTIME_MONITOR_CONNECTION_STATE_CONNECTED =>
        RuntimeMonitorConnectionStateView.connected,
      pb.RuntimeMonitorConnectionState
            .RUNTIME_MONITOR_CONNECTION_STATE_FAILED =>
        RuntimeMonitorConnectionStateView.failed,
      pb.RuntimeMonitorConnectionState
            .RUNTIME_MONITOR_CONNECTION_STATE_STOPPED =>
        RuntimeMonitorConnectionStateView.stopped,
      _ => throw const FormatException(
          'runtime monitor connection state is unspecified or unknown',
        ),
    };

HostApplicationDiagnosticsView _hostApplicationDiagnostics(
  pb.HostApplicationDiagnostics app,
) =>
    HostApplicationDiagnosticsView(
      applicationId: app.hasApplicationId() ? app.applicationId : null,
      versionName: app.hasVersionName() ? app.versionName : null,
      versionCode: app.hasVersionCode() ? app.versionCode.toInt() : null,
    );

UiHostDiagnosticsView _uiHostDiagnostics(pb.UiHostDiagnostics ui) =>
    UiHostDiagnosticsView(
      currentSession: ui.hasCurrentSession()
          ? _uiSessionDiagnostics(ui.currentSession)
          : null,
      currentFrames:
          ui.hasCurrentFrames() ? _uiFrameDiagnostics(ui.currentFrames) : null,
      currentInput: ui.hasCurrentInput()
          ? _pointerInputDiagnostics(ui.currentInput)
          : null,
      previousSession: ui.hasPreviousSession()
          ? _uiSessionDiagnostics(ui.previousSession)
          : null,
      previousFrames: ui.hasPreviousFrames()
          ? _uiFrameDiagnostics(ui.previousFrames)
          : null,
      previousInput: ui.hasPreviousInput()
          ? _pointerInputDiagnostics(ui.previousInput)
          : null,
      watchdog: ui.hasWatchdog() ? _uiWatchdogDiagnostics(ui.watchdog) : null,
      telemetryOwner: ui.hasTelemetryOwner()
          ? _uiTelemetryOwnerDiagnostics(ui.telemetryOwner)
          : null,
    );

UiTelemetryOwnerDiagnosticsView _uiTelemetryOwnerDiagnostics(
  pb.UiTelemetryOwnerDiagnostics owner,
) {
  if (!owner.hasState() ||
      owner.state ==
          pb.UiTelemetryOwnerState.UI_TELEMETRY_OWNER_STATE_UNSPECIFIED ||
      !owner.hasOwnerGeneration() ||
      owner.ownerGeneration <= 0 ||
      (owner.hasActiveClaimId() && owner.activeClaimId <= 0)) {
    throw const FormatException(
      'UI telemetry owner diagnostics are missing their typed identity',
    );
  }
  return UiTelemetryOwnerDiagnosticsView(
    state: switch (owner.state) {
      pb.UiTelemetryOwnerState.UI_TELEMETRY_OWNER_STATE_OPEN =>
        UiTelemetryOwnerStateView.open,
      pb.UiTelemetryOwnerState.UI_TELEMETRY_OWNER_STATE_POISONED =>
        UiTelemetryOwnerStateView.poisoned,
      pb.UiTelemetryOwnerState.UI_TELEMETRY_OWNER_STATE_CLOSED =>
        UiTelemetryOwnerStateView.closed,
      _ => throw const FormatException(
          'UI telemetry owner state is unspecified or unknown',
        ),
    },
    ownerGeneration: owner.ownerGeneration.toInt(),
    activeClaimId:
        owner.hasActiveClaimId() ? owner.activeClaimId.toInt() : null,
    lastTerminal: owner.hasLastTerminal()
        ? _uiTelemetryTerminalKind(owner.lastTerminal)
        : null,
    acceptedCount: owner.acceptedCount.toInt(),
    rejectedCount: owner.rejectedCount.toInt(),
    startTimeoutCount: owner.startTimeoutCount.toInt(),
    runningTimeoutCount: owner.runningTimeoutCount.toInt(),
    lateCompletionCount: owner.lateCompletionCount.toInt(),
    laneRotationCount: owner.laneRotationCount.toInt(),
    laneExhaustionCount: owner.laneExhaustionCount.toInt(),
    terminalCallbackErrorCount: owner.terminalCallbackErrorCount.toInt(),
  );
}

UiTelemetryTerminalKindView _uiTelemetryTerminalKind(
  pb.UiTelemetryTerminalKind kind,
) =>
    switch (kind) {
      pb.UiTelemetryTerminalKind.UI_TELEMETRY_TERMINAL_KIND_SUCCEEDED =>
        UiTelemetryTerminalKindView.succeeded,
      pb.UiTelemetryTerminalKind.UI_TELEMETRY_TERMINAL_KIND_ACTION_FAILED =>
        UiTelemetryTerminalKindView.actionFailed,
      pb.UiTelemetryTerminalKind
            .UI_TELEMETRY_TERMINAL_KIND_START_DEADLINE_EXCEEDED =>
        UiTelemetryTerminalKindView.startDeadlineExceeded,
      pb.UiTelemetryTerminalKind
            .UI_TELEMETRY_TERMINAL_KIND_RUNNING_DEADLINE_EXCEEDED_OUTCOME_UNKNOWN =>
        UiTelemetryTerminalKindView.runningDeadlineExceededOutcomeUnknown,
      pb.UiTelemetryTerminalKind
            .UI_TELEMETRY_TERMINAL_KIND_RUNNING_DEADLINE_UNAVAILABLE_BEFORE_ACTION =>
        UiTelemetryTerminalKindView.runningDeadlineUnavailableBeforeAction,
      pb.UiTelemetryTerminalKind.UI_TELEMETRY_TERMINAL_KIND_REJECTED_CAPACITY =>
        UiTelemetryTerminalKindView.rejectedCapacity,
      pb.UiTelemetryTerminalKind
            .UI_TELEMETRY_TERMINAL_KIND_REJECTED_DEADLINE_LANE =>
        UiTelemetryTerminalKindView.rejectedDeadlineLane,
      pb.UiTelemetryTerminalKind
            .UI_TELEMETRY_TERMINAL_KIND_REJECTED_EXECUTION_LANE =>
        UiTelemetryTerminalKindView.rejectedExecutionLane,
      pb.UiTelemetryTerminalKind
            .UI_TELEMETRY_TERMINAL_KIND_REJECTED_SYNCHRONOUS_EXECUTION =>
        UiTelemetryTerminalKindView.rejectedSynchronousExecution,
      pb.UiTelemetryTerminalKind
            .UI_TELEMETRY_TERMINAL_KIND_REJECTED_OWNER_POISONED =>
        UiTelemetryTerminalKindView.rejectedOwnerPoisoned,
      pb.UiTelemetryTerminalKind
            .UI_TELEMETRY_TERMINAL_KIND_REJECTED_OWNER_CLOSED =>
        UiTelemetryTerminalKindView.rejectedOwnerClosed,
      pb.UiTelemetryTerminalKind
            .UI_TELEMETRY_TERMINAL_KIND_CLOSED_BEFORE_START =>
        UiTelemetryTerminalKindView.closedBeforeStart,
      pb.UiTelemetryTerminalKind
            .UI_TELEMETRY_TERMINAL_KIND_CLOSED_OUTCOME_UNKNOWN =>
        UiTelemetryTerminalKindView.closedOutcomeUnknown,
      _ => throw const FormatException(
          'UI telemetry terminal kind is unspecified or unknown',
        ),
    };

UiSessionDiagnosticsView _uiSessionDiagnostics(
  pb.UiSessionDiagnostics session,
) =>
    UiSessionDiagnosticsView(
      sessionId: session.hasSessionId() ? session.sessionId : null,
      sequence: session.hasSequence() ? session.sequence.toInt() : null,
      startedAt:
          session.hasStartedUnixMs() ? session.startedUnixMs.toInt() : null,
      lastHeartbeatAt: session.hasLastHeartbeatUnixMs()
          ? session.lastHeartbeatUnixMs.toInt()
          : null,
      lastForegroundAt: session.hasLastForegroundUnixMs()
          ? session.lastForegroundUnixMs.toInt()
          : null,
      heartbeatCount:
          session.hasHeartbeatCount() ? session.heartbeatCount.toInt() : null,
      lastHeartbeatGapMs: session.hasLastHeartbeatGapMs()
          ? session.lastHeartbeatGapMs.toInt()
          : null,
      maxHeartbeatGapMs: session.hasMaxHeartbeatGapMs()
          ? session.maxHeartbeatGapMs.toInt()
          : null,
      lastEventLoopLagMs: session.hasLastEventLoopLagMs()
          ? session.lastEventLoopLagMs.toInt()
          : null,
      maxEventLoopLagMs: session.hasMaxEventLoopLagMs()
          ? session.maxEventLoopLagMs.toInt()
          : null,
      maxForegroundGapMs: session.hasMaxForegroundGapMs()
          ? session.maxForegroundGapMs.toInt()
          : null,
      tabIndex: session.hasTabIndex() ? session.tabIndex : null,
      busy: session.hasBusy() ? session.busy : null,
      busyPhase: session.hasBusyPhase() ? session.busyPhase : null,
      runtimeRefreshInProgress: session.hasRuntimeRefreshInProgress()
          ? session.runtimeRefreshInProgress
          : null,
      startupSelfTestInProgress: session.hasStartupSelfTestInProgress()
          ? session.startupSelfTestInProgress
          : null,
      exportDiagnosticsInProgress: session.hasExportDiagnosticsInProgress()
          ? session.exportDiagnosticsInProgress
          : null,
      lifecycle:
          session.hasLifecycle() ? _uiLifecycleState(session.lifecycle) : null,
      tunnelState: session.hasTunnelState()
          ? _tunnelLifecycleState(session.tunnelState)
          : null,
      cleanShutdown: session.hasCleanShutdown() ? session.cleanShutdown : null,
      endedAt: session.hasEndedUnixMs() ? session.endedUnixMs.toInt() : null,
      endReason: session.hasEndReason() ? session.endReason : null,
      restartGapMs:
          session.hasRestartGapMs() ? session.restartGapMs.toInt() : null,
      sinceLastForegroundMs: session.hasSinceLastForegroundMs()
          ? session.sinceLastForegroundMs.toInt()
          : null,
    );

UiFrameDiagnosticsView _uiFrameDiagnostics(pb.UiFrameDiagnostics frames) =>
    UiFrameDiagnosticsView(
      frameCount: frames.hasFrameCount() ? frames.frameCount.toInt() : null,
      slowFrameCount:
          frames.hasSlowFrameCount() ? frames.slowFrameCount.toInt() : null,
      frozenFrameCount:
          frames.hasFrozenFrameCount() ? frames.frozenFrameCount.toInt() : null,
      maxBuildMs: frames.hasMaxBuildMs() ? frames.maxBuildMs.toInt() : null,
      maxRasterMs: frames.hasMaxRasterMs() ? frames.maxRasterMs.toInt() : null,
      maxTotalMs: frames.hasMaxTotalMs() ? frames.maxTotalMs.toInt() : null,
      lastSlowFrameAt: frames.hasLastSlowFrameUnixMs()
          ? frames.lastSlowFrameUnixMs.toInt()
          : null,
    );

PointerInputDiagnosticsView _pointerInputDiagnostics(
  pb.PointerInputDiagnostics input,
) =>
    PointerInputDiagnosticsView(
      pointerDownCount:
          input.hasPointerDownCount() ? input.pointerDownCount.toInt() : null,
      pointerUpCount:
          input.hasPointerUpCount() ? input.pointerUpCount.toInt() : null,
      pointerCancelCount: input.hasPointerCancelCount()
          ? input.pointerCancelCount.toInt()
          : null,
      lastPointerDownAt: input.hasLastPointerDownUnixMs()
          ? input.lastPointerDownUnixMs.toInt()
          : null,
      lastPointerUpAt: input.hasLastPointerUpUnixMs()
          ? input.lastPointerUpUnixMs.toInt()
          : null,
      lastPointerCancelAt: input.hasLastPointerCancelUnixMs()
          ? input.lastPointerCancelUnixMs.toInt()
          : null,
      lastPointerAt:
          input.hasLastPointerUnixMs() ? input.lastPointerUnixMs.toInt() : null,
      lastPointerKind: input.hasLastPointerKind()
          ? _uiPointerEventKind(input.lastPointerKind)
          : null,
      lastPointerAgeMs:
          input.hasLastPointerAgeMs() ? input.lastPointerAgeMs.toInt() : null,
    );

UiWatchdogDiagnosticsView _uiWatchdogDiagnostics(
  pb.UiWatchdogDiagnostics watchdog,
) =>
    UiWatchdogDiagnosticsView(
      stallCount: watchdog.hasStallCount() ? watchdog.stallCount.toInt() : null,
      lastStallAt: watchdog.hasLastStallUnixMs()
          ? watchdog.lastStallUnixMs.toInt()
          : null,
      lastStallAgeMs:
          watchdog.hasLastStallAgeMs() ? watchdog.lastStallAgeMs.toInt() : null,
      maxStallAgeMs:
          watchdog.hasMaxStallAgeMs() ? watchdog.maxStallAgeMs.toInt() : null,
      lastStallSessionId:
          watchdog.hasLastStallSessionId() ? watchdog.lastStallSessionId : null,
      lastStallLifecycle: watchdog.hasLastStallLifecycle()
          ? _uiLifecycleState(watchdog.lastStallLifecycle)
          : null,
      lastStallTunnelState: watchdog.hasLastStallTunnelState()
          ? _tunnelLifecycleState(watchdog.lastStallTunnelState)
          : null,
      lastStallBusyPhase:
          watchdog.hasLastStallBusyPhase() ? watchdog.lastStallBusyPhase : null,
    );

AndroidHostDiagnosticsView _androidHostDiagnostics(
  pb.AndroidHostDiagnostics android,
) =>
    AndroidHostDiagnosticsView(
      os: android.hasOs()
          ? AndroidOsDiagnosticsView(
              sdkInt: android.os.hasSdkInt() ? android.os.sdkInt : null,
              release: android.os.hasRelease() ? android.os.release : null,
            )
          : null,
      device: android.hasDevice()
          ? AndroidDeviceDiagnosticsView(
              manufacturer: android.device.hasManufacturer()
                  ? android.device.manufacturer
                  : null,
              model: android.device.hasModel() ? android.device.model : null,
              brand: android.device.hasBrand() ? android.device.brand : null,
              supportedAbis: android.device.supportedAbis,
            )
          : null,
      batteryOptimization: android.hasBatteryOptimization()
          ? _androidBatteryOptimization(android.batteryOptimization)
          : null,
      mainLooper: android.hasMainLooper()
          ? _androidMainLooperDiagnostics(android.mainLooper)
          : null,
      nativeInput: android.hasNativeInput()
          ? _pointerInputDiagnostics(android.nativeInput)
          : null,
      previousNativeInput: android.hasPreviousNativeInput()
          ? _pointerInputDiagnostics(android.previousNativeInput)
          : null,
      recentApplicationExits: android.recentApplicationExits.map(
        (exit) => AndroidApplicationExitInfoView(
          reason: exit.reason,
          reasonCode: exit.reasonCode,
          timestamp: exit.timestampUnixMs.toInt(),
          importance: exit.importance,
          status: exit.status,
          pssKb: exit.pssKb.toInt(),
          rssKb: exit.rssKb.toInt(),
          description: exit.description,
        ),
      ),
      vpnDataPlane: android.hasVpnDataPlane()
          ? _androidVpnDataPlaneDiagnostics(android.vpnDataPlane)
          : null,
      vpnContinuity: android.hasVpnContinuity()
          ? _androidVpnContinuity(android.vpnContinuity)
          : null,
    );

AndroidVpnContinuityDiagnosticsView _androidVpnContinuity(
  pb.AndroidVpnContinuityDiagnostics value,
) =>
    AndroidVpnContinuityDiagnosticsView(
      current: value.hasCurrent() ? _continuitySample(value.current) : null,
      previous: value.hasPrevious() ? _continuitySample(value.previous) : null,
    );

AndroidVpnContinuitySampleView _continuitySample(
  pb.AndroidVpnContinuitySample sample,
) =>
    AndroidVpnContinuitySampleView(
      sampledUnixMs: sample.sampledUnixMs.toInt(),
      startedUnixMs: sample.startedUnixMs.toInt(),
      readerSupported: sample.readerSupported,
      readerExited: sample.readerExited,
      tcpAcceptExited: sample.tcpAcceptExited,
      readFailures: sample.readFailures,
      tcpAcceptFailures: sample.tcpAcceptFailures,
      readBatches: sample.readBatches.toInt(),
      awaitingUnderlay: sample.awaitingUnderlay,
      awaitingPlan: sample.awaitingPlan,
      underlayChanges: sample.underlayChanges.toInt(),
      handoffExpired: sample.handoffExpired.toInt(),
      handoffResumed: sample.handoffResumed.toInt(),
      wakeRefreshes: sample.wakeRefreshes.toInt(),
      dnsUdpReceived: sample.dnsUdpReceived.toInt(),
      dnsUdpWritten: sample.dnsUdpWritten.toInt(),
      dnsUdpDeadlines: sample.dnsUdpDeadlines.toInt(),
      dnsUdpWriteErrors: sample.dnsUdpWriteErrors.toInt(),
      dnsUdpHandoffFailed: sample.dnsUdpHandoffFailed.toInt(),
      dnsUdpServerFailure: sample.dnsUdpServerFailure.toInt(),
    );

AndroidVpnDataPlaneDiagnosticsView _androidVpnDataPlaneDiagnostics(
  pb.AndroidVpnDataPlaneDiagnostics value,
) {
  final resourceRevision =
      value.hasResourceRevision() ? value.resourceRevision.toInt() : null;
  final exactPhysicalRoute = value.hasExactPhysicalRoute()
      ? _androidVpnExactRouteDiagnostics(value.exactPhysicalRoute)
      : null;
  final serviceBinding = value.hasServiceBinding()
      ? _androidVpnServiceDiagnosticsBinding(value.serviceBinding)
      : null;
  if (serviceBinding != null) {
    if (serviceBinding.resourceRouteAtomic && serviceBinding.servicePresent) {
      if (serviceBinding.resourceRevision == null ||
          resourceRevision == null ||
          exactPhysicalRoute == null) {
        throw const FormatException(
          'atomic VPN Service diagnostics omitted resource or route evidence',
        );
      }
      if (serviceBinding.resourceRevision != resourceRevision) {
        throw const FormatException(
          'VPN Service and data-plane resource revisions differ',
        );
      }
    }
    if (!serviceBinding.servicePresent &&
        (resourceRevision != null || exactPhysicalRoute != null)) {
      throw const FormatException(
        'absent VPN Service diagnostics retained data-plane owner evidence',
      );
    }
    if (exactPhysicalRoute != null &&
        exactPhysicalRoute.serviceGeneration != null &&
        exactPhysicalRoute.serviceGeneration !=
            serviceBinding.serviceGeneration) {
      throw const FormatException(
        'VPN Service and physical route generations differ',
      );
    }
    if (exactPhysicalRoute != null &&
        value.hasNetworkMonitorRunning() &&
        exactPhysicalRoute.running != null &&
        exactPhysicalRoute.running != value.networkMonitorRunning) {
      throw const FormatException(
        'VPN resource and physical route monitor states differ',
      );
    }
  }
  return AndroidVpnDataPlaneDiagnosticsView(
    resourceRevision: resourceRevision,
    tunOpen: value.hasTunOpen() ? value.tunOpen : null,
    networkMonitorRunning:
        value.hasNetworkMonitorRunning() ? value.networkMonitorRunning : null,
    networkReady: value.hasNetworkReady() ? value.networkReady : null,
    establishedVpnUnderlayApplied: value.hasEstablishedVpnUnderlayApplied()
        ? value.establishedVpnUnderlayApplied
        : null,
    systemDnsPublished:
        value.hasSystemDnsPublished() ? value.systemDnsPublished : null,
    lastAcceptedNetworkRevision: value.hasLastAcceptedNetworkRevision()
        ? value.lastAcceptedNetworkRevision.toInt()
        : null,
    publishedSystemDnsServers: value.publishedSystemDnsServers,
    socketProtectorAttached: value.hasSocketProtectorAttached()
        ? value.socketProtectorAttached
        : null,
    socketProtectorGeneration: value.hasSocketProtectorGeneration()
        ? value.socketProtectorGeneration.toInt()
        : null,
    protectAttemptCount: value.hasProtectAttemptCount()
        ? value.protectAttemptCount.toInt()
        : null,
    protectSuccessCount: value.hasProtectSuccessCount()
        ? value.protectSuccessCount.toInt()
        : null,
    protectFailureCount: value.hasProtectFailureCount()
        ? value.protectFailureCount.toInt()
        : null,
    protectWithoutOwnerCount: value.hasProtectWithoutOwnerCount()
        ? value.protectWithoutOwnerCount.toInt()
        : null,
    owningAppRoutedInsideVpn: value.hasOwningAppRoutedInsideVpn()
        ? value.owningAppRoutedInsideVpn
        : null,
    exactPhysicalRoute: exactPhysicalRoute,
    serviceBinding: serviceBinding,
  );
}

AndroidVpnServiceDiagnosticsBindingView _androidVpnServiceDiagnosticsBinding(
  pb.AndroidVpnServiceDiagnosticsBinding value,
) {
  final serviceGeneration =
      value.hasServiceGeneration() ? value.serviceGeneration.toInt() : null;
  final resourceRevision =
      value.hasResourceRevision() ? value.resourceRevision.toInt() : null;
  final tunnelSession = value.hasTunnelSession()
      ? _tunnelSessionCursor(value.tunnelSession)
      : null;
  final capturedAt =
      value.hasCapturedUnixMs() ? value.capturedUnixMs.toInt() : null;
  if (!value.servicePresent &&
      (serviceGeneration != null ||
          resourceRevision != null ||
          tunnelSession != null)) {
    throw const FormatException(
      'absent VPN Service diagnostics binding retained owner evidence',
    );
  }
  if (value.servicePresent && serviceGeneration == null) {
    throw const FormatException(
      'present VPN Service diagnostics omitted its generation',
    );
  }
  if (serviceGeneration != null && serviceGeneration <= 0) {
    throw const FormatException(
      'VPN Service diagnostics generation is invalid',
    );
  }
  if (resourceRevision != null &&
      (resourceRevision < 0 || resourceRevision.isOdd)) {
    throw const FormatException(
      'VPN Service diagnostic resource revision is not stable',
    );
  }
  if (capturedAt != null && capturedAt <= 0) {
    throw const FormatException(
      'VPN Service diagnostic capture timestamp is invalid',
    );
  }
  if (value.resourceRouteAtomic &&
      (capturedAt == null ||
          (value.servicePresent && resourceRevision == null))) {
    throw const FormatException(
      'atomic VPN Service diagnostics omitted capture metadata',
    );
  }
  return AndroidVpnServiceDiagnosticsBindingView(
    servicePresent: value.servicePresent,
    serviceGeneration: serviceGeneration,
    tunnelSession: tunnelSession,
    resourceRevision: resourceRevision,
    resourceRouteAtomic: value.resourceRouteAtomic,
    capturedAt: capturedAt,
  );
}

AndroidVpnExactRouteDiagnosticsView _androidVpnExactRouteDiagnostics(
  pb.AndroidVpnExactRouteDiagnostics value,
) =>
    AndroidVpnExactRouteDiagnosticsView(
      serviceGeneration:
          value.hasServiceGeneration() ? value.serviceGeneration.toInt() : null,
      tunGeneration:
          value.hasTunGeneration() ? value.tunGeneration.toInt() : null,
      monitorGeneration:
          value.hasMonitorGeneration() ? value.monitorGeneration.toInt() : null,
      transactionStateRevision: value.hasTransactionStateRevision()
          ? value.transactionStateRevision.toInt()
          : null,
      networkRevision:
          value.hasNetworkRevision() ? value.networkRevision.toInt() : null,
      commitRevision:
          value.hasCommitRevision() ? value.commitRevision.toInt() : null,
      routeGateGeneration: value.hasRouteGateGeneration()
          ? value.routeGateGeneration.toInt()
          : null,
      networkHandle:
          value.hasNetworkHandle() ? value.networkHandle.toInt() : null,
      dnsServers: value.dnsServers,
      running: value.hasRunning() ? value.running : null,
      ready: value.hasReady() ? value.ready : null,
      cleanupPending: value.hasCleanupPending() ? value.cleanupPending : null,
      coordinatorPhase:
          value.hasCoordinatorPhase() ? value.coordinatorPhase : null,
      failureStage: value.hasFailureStage() ? value.failureStage : null,
      failureKind: value.hasFailureKind() ? value.failureKind : null,
      failureDetail: value.hasFailureDetail() ? value.failureDetail : null,
      sessionGeneration:
          value.hasSessionGeneration() ? value.sessionGeneration.toInt() : null,
      sessionRevision:
          value.hasSessionRevision() ? value.sessionRevision.toInt() : null,
      exactOwnerConsistent:
          value.hasExactOwnerConsistent() ? value.exactOwnerConsistent : null,
      exactTunGenerationConsistent: value.hasExactTunGenerationConsistent()
          ? value.exactTunGenerationConsistent
          : null,
      readyInvariantsSatisfied: value.hasReadyInvariantsSatisfied()
          ? value.readyInvariantsSatisfied
          : null,
      routeAttemptCount:
          value.hasRouteAttemptCount() ? value.routeAttemptCount.toInt() : null,
      routeSuccessCount:
          value.hasRouteSuccessCount() ? value.routeSuccessCount.toInt() : null,
      protectRejectedCount: value.hasProtectRejectedCount()
          ? value.protectRejectedCount.toInt()
          : null,
      bindFailureCount:
          value.hasBindFailureCount() ? value.bindFailureCount.toInt() : null,
      staleLeaseRejectedCount: value.hasStaleLeaseRejectedCount()
          ? value.staleLeaseRejectedCount.toInt()
          : null,
      invalidFdRejectedCount: value.hasInvalidFdRejectedCount()
          ? value.invalidFdRejectedCount.toInt()
          : null,
    );

AndroidMainLooperDiagnosticsView _androidMainLooperDiagnostics(
  pb.AndroidMainLooperDiagnostics looper,
) =>
    AndroidMainLooperDiagnosticsView(
      sessionStartedAt: looper.hasSessionStartedUnixMs()
          ? looper.sessionStartedUnixMs.toInt()
          : null,
      lastPingAt:
          looper.hasLastPingUnixMs() ? looper.lastPingUnixMs.toInt() : null,
      lastAckAt:
          looper.hasLastAckUnixMs() ? looper.lastAckUnixMs.toInt() : null,
      pending: looper.hasPending() ? looper.pending : null,
      pendingLagMs:
          looper.hasPendingLagMs() ? looper.pendingLagMs.toInt() : null,
      lastLagMs: looper.hasLastLagMs() ? looper.lastLagMs.toInt() : null,
      maxLagMs: looper.hasMaxLagMs() ? looper.maxLagMs.toInt() : null,
      stallCount: looper.hasStallCount() ? looper.stallCount.toInt() : null,
      lastStallAt:
          looper.hasLastStallUnixMs() ? looper.lastStallUnixMs.toInt() : null,
      lastStallLagMs:
          looper.hasLastStallLagMs() ? looper.lastStallLagMs.toInt() : null,
      lastStallStack: looper.hasLastStallStack() ? looper.lastStallStack : null,
    );

HostDiagnosticCollectionIssueView _hostDiagnosticCollectionIssue(
  pb.HostDiagnosticCollectionIssue issue,
) =>
    HostDiagnosticCollectionIssueView(
      section: switch (issue.section) {
        pb.HostDiagnosticSection.HOST_DIAGNOSTIC_SECTION_APPLICATION =>
          HostDiagnosticSectionView.application,
        pb.HostDiagnosticSection.HOST_DIAGNOSTIC_SECTION_UI =>
          HostDiagnosticSectionView.ui,
        pb.HostDiagnosticSection.HOST_DIAGNOSTIC_SECTION_PLATFORM =>
          HostDiagnosticSectionView.platform,
        _ => throw const FormatException(
            'host diagnostic issue section is unspecified or unknown',
          ),
      },
      code: issue.code.value,
      message: issue.message,
      retryable: issue.retryable,
    );

UiLifecycleStateView _uiLifecycleState(pb.UiLifecycleState state) =>
    switch (state) {
      pb.UiLifecycleState.UI_LIFECYCLE_STATE_RESUMED =>
        UiLifecycleStateView.resumed,
      pb.UiLifecycleState.UI_LIFECYCLE_STATE_INACTIVE =>
        UiLifecycleStateView.inactive,
      pb.UiLifecycleState.UI_LIFECYCLE_STATE_PAUSED =>
        UiLifecycleStateView.paused,
      pb.UiLifecycleState.UI_LIFECYCLE_STATE_DETACHED =>
        UiLifecycleStateView.detached,
      pb.UiLifecycleState.UI_LIFECYCLE_STATE_HIDDEN =>
        UiLifecycleStateView.hidden,
      _ => throw const FormatException(
          'UI lifecycle state is unspecified or unknown',
        ),
    };

UiPointerEventKindView _uiPointerEventKind(pb.UiPointerEventKind kind) =>
    switch (kind) {
      pb.UiPointerEventKind.UI_POINTER_EVENT_KIND_DOWN =>
        UiPointerEventKindView.down,
      pb.UiPointerEventKind.UI_POINTER_EVENT_KIND_UP =>
        UiPointerEventKindView.up,
      pb.UiPointerEventKind.UI_POINTER_EVENT_KIND_CANCEL =>
        UiPointerEventKindView.cancel,
      _ => throw const FormatException(
          'UI pointer event kind is unspecified or unknown',
        ),
    };

AndroidBatteryOptimizationStateView _androidBatteryOptimization(
  pb.AndroidBatteryOptimizationState state,
) =>
    switch (state) {
      pb.AndroidBatteryOptimizationState
            .ANDROID_BATTERY_OPTIMIZATION_STATE_NOT_APPLICABLE =>
        AndroidBatteryOptimizationStateView.notApplicable,
      pb.AndroidBatteryOptimizationState
            .ANDROID_BATTERY_OPTIMIZATION_STATE_EXEMPT =>
        AndroidBatteryOptimizationStateView.exempt,
      pb.AndroidBatteryOptimizationState
            .ANDROID_BATTERY_OPTIMIZATION_STATE_NOT_EXEMPT =>
        AndroidBatteryOptimizationStateView.notExempt,
      _ => throw const FormatException(
          'Android battery optimization state is unspecified or unknown',
        ),
    };

TunnelSessionCursorView _tunnelSessionCursor(pb.TunnelSessionCursor cursor) {
  if (!cursor.hasRef()) {
    throw const FormatException('tunnel session cursor omitted its ref');
  }
  return TunnelSessionCursorView(
    opaqueId: cursor.ref.opaqueId,
    generation: cursor.ref.generation.toInt(),
    revision: cursor.revision.toInt(),
    updatedAt: cursor.updatedUnixMs.toInt(),
  );
}

TunnelArtifactIdentityView _tunnelArtifactIdentity(
  pb.TunnelArtifactIdentity artifact,
) {
  if (!artifact.hasSourceStateVersion()) {
    throw const FormatException(
      'tunnel artifact omitted its source state version',
    );
  }
  return TunnelArtifactIdentityView(
    configSha256: artifact.configSha256,
    sourceStateVersion: controlV1StateVersionView(
      artifact.sourceStateVersion,
    ),
    smartRouting: artifact.hasSmartRouting() ? artifact.smartRouting : null,
    routingPolicySha256: artifact.routingPolicySha256,
  );
}

RuntimeEvidenceProvenanceView _runtimeEvidenceProvenanceView(
  pb.RuntimeEvidenceProvenance provenance,
) {
  if (!provenance.hasTunnelSession() ||
      !provenance.hasTunnelArtifact() ||
      !provenance.hasProducer() ||
      !provenance.tunnelArtifact.hasSmartRouting()) {
    throw const FormatException(
      'runtime evidence provenance omitted required fields',
    );
  }
  final producerKind = switch (provenance.producer.kind) {
    pb.RuntimeEvidenceProducerKind
          .RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR =>
      'connection_monitor',
    pb.RuntimeEvidenceProducerKind
          .RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE =>
      'automatic_probe',
    pb.RuntimeEvidenceProducerKind
          .RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE =>
      'manual_probe',
    pb.RuntimeEvidenceProducerKind
          .RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST =>
      'startup_self_test',
    _ => throw const FormatException(
        'runtime evidence producer kind is unspecified or unknown',
      ),
  };
  return RuntimeEvidenceProvenanceView(
    profileId: provenance.profileId,
    tunnelSession: _tunnelSessionCursor(provenance.tunnelSession),
    tunnelArtifact: _tunnelArtifactIdentity(provenance.tunnelArtifact),
    producerOpaqueId: provenance.producer.opaqueId,
    producerGeneration: provenance.producer.generation.toInt(),
    producerKind: producerKind,
  );
}

RuntimeEvidenceOwner controlV1RuntimeEvidenceOwnerView(
  pb.RuntimeEvidenceOwner owner,
) {
  if (!owner.hasTunnelSession() ||
      !owner.hasTunnelArtifact() ||
      !owner.tunnelArtifact.hasSmartRouting()) {
    throw const FormatException(
      'runtime evidence owner omitted required fields',
    );
  }
  return RuntimeEvidenceOwner(
    profileId: owner.profileId,
    session: _tunnelSessionCursor(owner.tunnelSession),
    artifact: _tunnelArtifactIdentity(owner.tunnelArtifact),
  );
}

CorruptTunnelSnapshotView _corruptTunnelSnapshot(
  pb.CorruptTunnelSnapshot snapshot,
) {
  return CorruptTunnelSnapshotView(
    sha256: snapshot.sha256,
    sizeBytes: snapshot.sizeBytes.toInt(),
  );
}

CoreStateVersionView controlV1StateVersionView(common.StateVersion version) {
  return CoreStateVersionView(
    lineage: version.lineage,
    generation: version.generation.toInt(),
  );
}

HostStateVersionView controlV1HostStateVersionView(
  pb.HostStateVersion version,
) {
  return HostStateVersionView(
    lineage: version.lineage,
    generation: version.generation.toInt(),
  );
}
