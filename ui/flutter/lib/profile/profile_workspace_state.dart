import '../bridge/models.dart';

class ProfileEditorBinding {
  ProfileEditorBinding({required String profileId})
      : profileId = profileId.trim() {
    if (this.profileId.isEmpty) {
      throw ArgumentError.value(profileId, 'profileId', 'must not be blank');
    }
  }

  final String profileId;

  @override
  bool operator ==(Object other) =>
      other is ProfileEditorBinding && other.profileId == profileId;

  @override
  int get hashCode => profileId.hashCode;
}

class ProfileWorkspaceSnapshot {
  const ProfileWorkspaceSnapshot({
    required this.profile,
    required this.catalog,
    required this.runtimeConfig,
    required this.compiledPreview,
    required this.pathProbeResult,
    this.editorBinding,
  });

  const ProfileWorkspaceSnapshot.empty()
      : profile = null,
        catalog = null,
        runtimeConfig = null,
        compiledPreview = const CompiledProfilePreview.empty(),
        pathProbeResult = null,
        editorBinding = null;

  final ProfileView? profile;
  final ProfileListView? catalog;
  final RuntimeConfigView? runtimeConfig;
  final CompiledProfilePreview compiledPreview;
  final PathProbeResultView? pathProbeResult;
  final ProfileEditorBinding? editorBinding;

  List<ProfileSummaryView> get profiles => catalog?.profiles ?? const [];
  CoreStateVersionView? get catalogStateVersion => catalog?.stateVersion;
  String get catalogActiveProfileId => catalog?.activeProfileId ?? '';

  ProfileWorkspaceSnapshot updateProfiles(ProfileListView profileList) {
    final catalog = _validateIncomingCatalog(profileList);
    final activeProfile = profile;
    if (activeProfile != null) {
      _requireHydratedProfileInCatalog(profileList, activeProfile);
    }
    return ProfileWorkspaceSnapshot(
      profile: activeProfile,
      catalog: catalog,
      runtimeConfig: runtimeConfig,
      compiledPreview: compiledPreview,
      pathProbeResult: pathProbeResult,
      editorBinding: editorBinding,
    );
  }

  ProfileWorkspaceSnapshot activateSavedProfile({
    required ProfileView profile,
    required ProfileListView profileList,
    required RuntimeConfigView runtimeConfig,
  }) {
    final catalog = _validateIncomingCatalog(profileList);
    _requireHydratedProfileInCatalog(
      catalog,
      profile,
    );
    return ProfileWorkspaceSnapshot(
      profile: profile,
      catalog: catalog,
      runtimeConfig: runtimeConfig,
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: null,
      editorBinding: ProfileEditorBinding(profileId: profile.id),
    );
  }

  ProfileWorkspaceSnapshot activateProfileSummary({
    required ProfileSummaryView summary,
    required ProfileView profile,
    required RuntimeConfigView runtimeConfig,
    ProfileListView? profileList,
  }) {
    final catalog =
        profileList == null ? null : _validateIncomingCatalog(profileList);
    final authoritativeSummary = catalog == null
        ? _requireSummaryMatchesCurrentCatalog(summary)
        : _requireSummaryMatchesCatalog(catalog, summary);
    _requireSummaryMatchesProfile(authoritativeSummary, profile);
    return ProfileWorkspaceSnapshot(
      profile: profile,
      catalog: catalog ?? this.catalog,
      runtimeConfig: runtimeConfig,
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: null,
      editorBinding: ProfileEditorBinding(profileId: authoritativeSummary.id),
    );
  }

  ProfileWorkspaceSnapshot applyProfileArtifactPreview({
    required ProfileArtifactPreviewView preview,
    required String contentSha256,
    required String sourceName,
    required String? baseProfileContentSha256,
    required bool smartRouting,
  }) {
    if (sourceName.isEmpty || sourceName != sourceName.trim()) {
      throw StateError(
        'profile artifact preview source does not match the editor',
      );
    }
    if (preview.validUntilUnixSeconds < 0) {
      throw StateError('profile artifact preview deadline is invalid');
    }
    if (preview.contentDescriptor.contentSha256 != contentSha256) {
      throw StateError(
        'profile artifact preview content does not match the editor',
      );
    }
    final boundProfileId = editorBinding?.profileId;
    if (preview.baseProfileId != boundProfileId ||
        (boundProfileId != null &&
            (profile?.id != boundProfileId ||
                profile?.contentSha256 != baseProfileContentSha256)) ||
        (boundProfileId == null && baseProfileContentSha256 != null)) {
      throw StateError(
        'profile artifact preview base does not match the editor owner',
      );
    }
    final catalogVersion = catalogStateVersion;
    if (catalogVersion != null &&
        !preview.sourceStateVersion.covers(catalogVersion)) {
      throw StateError(
        'profile artifact preview does not cover the workspace catalog',
      );
    }
    return ProfileWorkspaceSnapshot(
      profile: profile,
      catalog: catalog,
      runtimeConfig: runtimeConfig,
      compiledPreview: CompiledProfilePreview.fromProfileArtifactPreview(
        preview,
        contentSha256: contentSha256,
        sourceName: sourceName,
        baseProfileContentSha256: baseProfileContentSha256,
        smartRouting: smartRouting,
      ),
      pathProbeResult: pathProbeResult,
      editorBinding: editorBinding,
    );
  }

  ProfileWorkspaceSnapshot updateRuntimeConfig(
      RuntimeConfigView runtimeConfig) {
    final currentRuntimeConfig = this.runtimeConfig;
    final activeProfileId = profile?.id ?? '';
    final incomingProfileId = runtimeConfig.profileId;
    final currentProfileId = currentRuntimeConfig?.profileId ?? '';
    if (incomingProfileId.isNotEmpty && incomingProfileId != activeProfileId) {
      throw StateError(
        'runtime config profile does not match the workspace',
      );
    }
    if (currentProfileId.isNotEmpty &&
        incomingProfileId.isNotEmpty &&
        currentProfileId != incomingProfileId) {
      throw StateError(
        'runtime config profile does not match the current runtime snapshot',
      );
    }
    if (currentRuntimeConfig?.routingPolicy != null &&
        runtimeConfig.routingPolicy == null) {
      throw StateError(
        'runtime config dropped the current routing-policy projection',
      );
    }
    final sameProfile =
        (incomingProfileId.isEmpty || incomingProfileId == activeProfileId) &&
            (currentProfileId.isEmpty ||
                incomingProfileId.isEmpty ||
                currentProfileId == incomingProfileId);
    final probeStillMatchesRuntime = currentRuntimeConfig != null &&
        sameProfile &&
        runtimeConfig.stateVersion.covers(currentRuntimeConfig.stateVersion) &&
        (currentRuntimeConfig.hasSameConfiguration(runtimeConfig) ||
            (currentRuntimeConfig.configurationRevision.isEmpty &&
                runtimeConfig.configurationRevision.isEmpty &&
                currentRuntimeConfig.stateVersion ==
                    runtimeConfig.stateVersion));
    return ProfileWorkspaceSnapshot(
      profile: profile,
      catalog: catalog,
      runtimeConfig: runtimeConfig,
      compiledPreview: !compiledPreview.hasPreview ||
              compiledPreview.sourceStateVersion == runtimeConfig.stateVersion
          ? compiledPreview
          : const CompiledProfilePreview.empty(),
      pathProbeResult: !probeStillMatchesRuntime
          ? null
          : currentRuntimeConfig.selectorOverrides.controlRevision ==
                  runtimeConfig.selectorOverrides.controlRevision
              ? pathProbeResult
              : pathProbeResult?.withoutGroupMeasurements(),
      editorBinding: editorBinding,
    );
  }

  ProfileWorkspaceSnapshot applyPathProbeResult({
    required PathProbeResultView pathProbeResult,
    required RuntimeConfigView runtimeConfig,
  }) {
    final activeProfileId = profile?.id ?? '';
    final resultProfileId = pathProbeResult.profileId;
    final runtimeProfileId = runtimeConfig.profileId;
    if (resultProfileId.isNotEmpty && resultProfileId != activeProfileId) {
      throw StateError(
          'path probe result profile does not match the workspace');
    }
    if (runtimeProfileId.isNotEmpty && runtimeProfileId != activeProfileId) {
      throw StateError('path probe profile does not match the workspace');
    }
    return ProfileWorkspaceSnapshot(
      profile: profile,
      catalog: catalog,
      runtimeConfig: runtimeConfig,
      compiledPreview: compiledPreview,
      pathProbeResult: pathProbeResult,
      editorBinding: editorBinding,
    );
  }

  ProfileWorkspaceSnapshot clearPathProbe() {
    if (pathProbeResult == null) {
      return this;
    }
    return ProfileWorkspaceSnapshot(
      profile: profile,
      catalog: catalog,
      runtimeConfig: runtimeConfig,
      compiledPreview: compiledPreview,
      pathProbeResult: null,
      editorBinding: editorBinding,
    );
  }

  ProfileWorkspaceSnapshot clearProfile({
    ProfileListView? profileList,
  }) {
    final catalog =
        profileList == null ? null : _validateIncomingCatalog(profileList);
    if (catalog != null && catalog.activeProfileId.isNotEmpty) {
      throw StateError(
        'cannot clear the hydrated profile while the catalog remains active',
      );
    }
    if (catalog == null &&
        profile != null &&
        catalogStateVersion != null &&
        catalogActiveProfileId.isNotEmpty) {
      throw StateError(
        'cannot clear a hydrated active profile without a new catalog',
      );
    }
    return ProfileWorkspaceSnapshot(
      profile: null,
      catalog: catalog ?? this.catalog,
      runtimeConfig: null,
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: null,
      editorBinding: null,
    );
  }

  ProfileWorkspaceSnapshot clearCompilePreview() {
    return ProfileWorkspaceSnapshot(
      profile: profile,
      catalog: catalog,
      runtimeConfig: runtimeConfig,
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: pathProbeResult,
      editorBinding: editorBinding,
    );
  }

  ProfileWorkspaceSnapshot clearCompiledPreview() {
    if (!compiledPreview.hasPreview) {
      return this;
    }
    return ProfileWorkspaceSnapshot(
      profile: profile,
      catalog: catalog,
      runtimeConfig: runtimeConfig,
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: pathProbeResult,
      editorBinding: editorBinding,
    );
  }

  ProfileWorkspaceSnapshot detachEditorBinding() {
    if (editorBinding == null && !compiledPreview.hasPreview) {
      return this;
    }
    return ProfileWorkspaceSnapshot(
      profile: profile,
      catalog: catalog,
      runtimeConfig: runtimeConfig,
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: pathProbeResult,
      editorBinding: null,
    );
  }

  ProfileListView _validateIncomingCatalog(ProfileListView incoming) {
    final currentVersion = catalogStateVersion;
    if (currentVersion != null &&
        !incoming.stateVersion.covers(currentVersion)) {
      throw StateError(
        incoming.stateVersion.sameLineage(currentVersion)
            ? 'profile catalog response is older than the workspace catalog'
            : 'profile catalog response belongs to another Core lineage',
      );
    }
    final ids = <String>{};
    for (final summary in incoming.profiles) {
      final id = summary.id;
      if (id.isEmpty || !ids.add(id)) {
        throw StateError('profile catalog contains a blank or duplicate ID');
      }
    }
    final activeProfileId = incoming.activeProfileId;
    if (activeProfileId.isNotEmpty && !ids.contains(activeProfileId)) {
      throw StateError(
        'profile catalog active identity is missing from its records',
      );
    }
    return incoming;
  }

  ProfileSummaryView _requireHydratedProfileInCatalog(
    ProfileListView catalog,
    ProfileView hydrated,
  ) {
    if (catalog.activeProfileId != hydrated.id) {
      throw StateError(
        'profile catalog active identity does not match the hydrated profile',
      );
    }
    final summary = _summaryById(catalog.profiles, hydrated.id);
    _requireSummaryMatchesProfile(summary, hydrated);
    return summary;
  }

  ProfileSummaryView _requireSummaryMatchesCatalog(
    ProfileListView catalog,
    ProfileSummaryView candidate,
  ) {
    if (catalog.activeProfileId != candidate.id) {
      throw StateError(
        'selected profile does not match the catalog active identity',
      );
    }
    final summary = _summaryById(catalog.profiles, candidate.id);
    _requireSameSummaryIdentity(summary, candidate);
    return summary;
  }

  ProfileSummaryView _requireSummaryMatchesCurrentCatalog(
    ProfileSummaryView candidate,
  ) {
    if (catalogStateVersion == null) {
      return candidate;
    }
    if (catalogActiveProfileId != candidate.id) {
      throw StateError(
        'selected profile does not match the workspace catalog identity',
      );
    }
    final summary = _summaryById(profiles, candidate.id);
    _requireSameSummaryIdentity(summary, candidate);
    return summary;
  }

  ProfileSummaryView _summaryById(
    List<ProfileSummaryView> summaries,
    String profileId,
  ) {
    final matches = summaries
        .where((summary) => summary.id == profileId)
        .toList(growable: false);
    if (matches.length != 1) {
      throw StateError(
        'profile catalog returned ${matches.length} summaries for $profileId',
      );
    }
    return matches.single;
  }

  void _requireSummaryMatchesProfile(
    ProfileSummaryView summary,
    ProfileView profile,
  ) {
    if (summary.id != profile.id ||
        summary.sourceName != profile.sourceName ||
        summary.engine != profile.engine ||
        summary.configHash != profile.configHash ||
        summary.contentSha256 != profile.contentSha256 ||
        summary.contentSizeBytes != profile.contentSizeBytes ||
        summary.nodeCount != profile.nodes.length ||
        summary.proxyGroupCount != profile.proxyGroups.length ||
        summary.ruleCount != profile.rules.length ||
        summary.warningCount != profile.warnings.length) {
      throw StateError(
        'hydrated profile identity does not match the catalog summary',
      );
    }
  }

  void _requireSameSummaryIdentity(
    ProfileSummaryView authoritative,
    ProfileSummaryView candidate,
  ) {
    if (authoritative.id != candidate.id ||
        authoritative.sourceName != candidate.sourceName ||
        authoritative.engine != candidate.engine ||
        authoritative.configHash != candidate.configHash ||
        authoritative.importedAt != candidate.importedAt ||
        authoritative.updatedAt != candidate.updatedAt ||
        authoritative.contentSha256 != candidate.contentSha256 ||
        authoritative.contentSizeBytes != candidate.contentSizeBytes ||
        authoritative.nodeCount != candidate.nodeCount ||
        authoritative.proxyGroupCount != candidate.proxyGroupCount ||
        authoritative.ruleCount != candidate.ruleCount ||
        authoritative.warningCount != candidate.warningCount ||
        authoritative.active != candidate.active) {
      throw StateError('profile summary identity does not match the catalog');
    }
  }
}

class CompiledProfilePreview {
  CompiledProfilePreview({
    required this.hash,
    required this.config,
    required List<String> warnings,
    required List<CompiledRuntimeRuleView> runtimeRules,
    this.executionSummary,
    this.contentSha256,
    this.sourceName,
    this.baseProfileId,
    this.baseProfileContentSha256,
    this.sourceStateVersion,
    this.smartRouting,
    this.validUntilUnixSeconds,
  })  : warnings = List<String>.unmodifiable(warnings),
        runtimeRules = List<CompiledRuntimeRuleView>.unmodifiable(runtimeRules);

  const CompiledProfilePreview.empty()
      : hash = null,
        config = null,
        warnings = const [],
        runtimeRules = const [],
        executionSummary = null,
        contentSha256 = null,
        sourceName = null,
        baseProfileId = null,
        baseProfileContentSha256 = null,
        sourceStateVersion = null,
        smartRouting = null,
        validUntilUnixSeconds = null;

  factory CompiledProfilePreview.fromProfileArtifactPreview(
    ProfileArtifactPreviewView preview, {
    required String contentSha256,
    required String sourceName,
    required String? baseProfileContentSha256,
    required bool smartRouting,
  }) {
    final result = preview.result;
    return CompiledProfilePreview(
      hash: result.configHash,
      config: result.configYaml,
      warnings: result.warnings,
      runtimeRules: result.runtimeRulesApplied,
      executionSummary: result.executionSummary,
      contentSha256: contentSha256,
      sourceName: sourceName,
      baseProfileId: preview.baseProfileId,
      baseProfileContentSha256: baseProfileContentSha256,
      sourceStateVersion: preview.sourceStateVersion,
      smartRouting: smartRouting,
      validUntilUnixSeconds: preview.validUntilUnixSeconds,
    );
  }

  final String? hash;
  final String? config;
  final List<String> warnings;
  final List<CompiledRuntimeRuleView> runtimeRules;
  final MihomoExecutionSummaryView? executionSummary;
  final String? contentSha256;
  final String? sourceName;
  final String? baseProfileId;
  final String? baseProfileContentSha256;
  final CoreStateVersionView? sourceStateVersion;
  final bool? smartRouting;
  final int? validUntilUnixSeconds;

  bool get hasPreview =>
      (hash ?? '').isNotEmpty ||
      (config ?? '').isNotEmpty ||
      warnings.isNotEmpty ||
      runtimeRules.isNotEmpty ||
      executionSummary != null;
}
