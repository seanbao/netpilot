import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';

void main() {
  test('empty compiled preview has stable empty collections', () {
    const preview = CompiledProfilePreview.empty();

    expect(preview.hash, isNull);
    expect(preview.config, isNull);
    expect(preview.warnings, isEmpty);
    expect(preview.runtimeRules, isEmpty);
    expect(preview.hasPreview, isFalse);
  });

  test('compiled preview owns immutable warning and runtime-rule snapshots',
      () {
    final warnings = <String>['warning'];
    final runtimeRules = <CompiledRuntimeRuleView>[
      CompiledRuntimeRuleView.fromJson({
        'source': 'runtime',
        'source_id': 'rule-1',
        'match_kind': 'domain',
        'match_value': 'example.com',
        'path': const {'type': 'direct', 'name': 'DIRECT'},
        'reason': 'test',
      }),
    ];
    final preview = CompiledProfilePreview(
      hash: 'compiled',
      config: 'mode: rule\n',
      warnings: warnings,
      runtimeRules: runtimeRules,
    );

    warnings.clear();
    runtimeRules.clear();

    expect(preview.warnings, const ['warning']);
    expect(preview.runtimeRules, hasLength(1));
    expect(() => preview.warnings.clear(), throwsUnsupportedError);
    expect(() => preview.runtimeRules.clear(), throwsUnsupportedError);
  });

  test('workspace owns one typed catalog snapshot', () {
    final catalog = _profileList(
      profileIds: const ['a'],
      activeProfileId: 'a',
    );
    final workspace = ProfileWorkspaceSnapshot(
      profile: _profileFromSummary(catalog.profiles.single),
      catalog: catalog,
      runtimeConfig: _runtimeConfig('balanced', profileId: 'a'),
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: null,
    );

    expect(workspace.catalog, same(catalog));
    expect(workspace.profiles, same(catalog.profiles));
    expect(workspace.catalogStateVersion, catalog.stateVersion);
    expect(workspace.catalogActiveProfileId, 'a');
    expect(() => workspace.profiles.clear(), throwsUnsupportedError);
  });

  test('activateSavedProfile resets transient compile and probe state', () {
    final oldProbe = _probeResult('https://old.example');
    final profileList = _profileList(
      profileIds: const ['a', 'b'],
      activeProfileId: 'b',
    );
    final profile = _profileFromSummary(profileList.profiles.last);
    final workspace = ProfileWorkspaceSnapshot(
      profile: _profileFromSummary(profileList.profiles.first),
      catalog: profileList,
      runtimeConfig: _runtimeConfig('old'),
      compiledPreview: _compiledPreview('old-preview'),
      pathProbeResult: oldProbe,
    ).activateSavedProfile(
      profile: profile,
      profileList: profileList,
      runtimeConfig: _runtimeConfig('new'),
    );

    expect(workspace.profile?.id, 'b');
    expect(workspace.profiles, same(profileList.profiles));
    expect(workspace.runtimeConfig?.runtimePolicy.strategy, 'new');
    expect(workspace.compiledPreview.hasPreview, isFalse);
    expect(workspace.pathProbeResult, isNull);
    expect(workspace.editorBinding?.profileId, 'b');
  });

  test('activateProfileSummary refreshes its catalog and clears probes', () {
    final currentCatalog = _profileList(profileIds: const ['a']);
    final nextCatalog =
        _profileList(profileIds: const ['b'], activeProfileId: 'b');
    final nextSummary = nextCatalog.profiles.single;
    final workspace = ProfileWorkspaceSnapshot(
      profile: _profileFromSummary(currentCatalog.profiles.single),
      catalog: currentCatalog,
      runtimeConfig: _runtimeConfig('old'),
      compiledPreview: _compiledPreview('old-preview'),
      pathProbeResult: _probeResult('https://old.example'),
    ).activateProfileSummary(
      summary: nextSummary,
      profile: _profileFromSummary(nextSummary),
      runtimeConfig: _runtimeConfig('manual_order'),
      profileList: nextCatalog,
    );

    expect(workspace.profile?.id, 'b');
    expect(workspace.profiles, same(nextCatalog.profiles));
    expect(workspace.runtimeConfig?.runtimePolicy.strategy, 'manual_order');
    expect(workspace.compiledPreview.hasPreview, isFalse);
    expect(workspace.pathProbeResult, isNull);
    expect(workspace.editorBinding?.profileId, 'b');
  });

  test('runtime and path probe updates preserve profile workspace context', () {
    final profileList = _profileList(profileIds: const ['a']);
    final workspace = ProfileWorkspaceSnapshot(
      profile: _profileFromSummary(profileList.profiles.single),
      catalog: profileList,
      runtimeConfig: _runtimeConfig('old'),
      compiledPreview: _compiledPreview('compiled'),
      pathProbeResult: null,
    ).applyPathProbeResult(
      pathProbeResult: _probeResult('https://probe.example'),
      runtimeConfig: _runtimeConfig('latency_first'),
    );

    expect(workspace.profile?.id, 'a');
    expect(workspace.profiles, same(profileList.profiles));
    expect(workspace.compiledPreview.hash, 'compiled');
    expect(workspace.runtimeConfig?.runtimePolicy.strategy, 'latency_first');
    expect(workspace.pathProbeResult?.url, 'https://probe.example');
  });

  test('runtime state-version changes invalidate the previous path probe', () {
    final profileList = _profileList(profileIds: const ['a']);
    final probe = _probeResult('https://probe.example');
    final current = ProfileWorkspaceSnapshot(
      profile: _profileFromSummary(profileList.profiles.single),
      catalog: profileList,
      runtimeConfig: _runtimeConfig('balanced', generation: 1),
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: probe,
    );

    final sameVersion = current.updateRuntimeConfig(
      _runtimeConfig('latency_first', generation: 1),
    );
    final nextVersion = current.updateRuntimeConfig(
      _runtimeConfig('latency_first', generation: 2),
    );

    expect(sameVersion.pathProbeResult, same(probe));
    expect(nextVersion.pathProbeResult, isNull);
  });

  test('runtime telemetry preserves a probe until its configuration changes',
      () {
    final probe = _probeResult('https://probe.example');
    final current = ProfileWorkspaceSnapshot(
      profile:
          _profileFromSummary(_profileList(profileIds: ['a']).profiles.single),
      catalog: null,
      runtimeConfig: _runtimeConfig('balanced', generation: 4, profileId: 'a')
          .copyWith(configurationRevision: 'sha256:unchanged'),
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: probe,
    );

    final refreshed = current.updateRuntimeConfig(
      _runtimeConfig('balanced', generation: 9, profileId: 'a')
          .copyWith(configurationRevision: 'sha256:unchanged'),
    );
    final edited = refreshed.updateRuntimeConfig(
      _runtimeConfig('latency_first', generation: 10, profileId: 'a')
          .copyWith(configurationRevision: 'sha256:edited'),
    );

    expect(refreshed.pathProbeResult, same(probe));
    expect(edited.pathProbeResult, isNull);
  });

  test(
      'a selector revision change drops group latency and retains direct and node measurements',
      () {
    final config = _runtimeConfig('balanced', generation: 4, profileId: 'a')
        .copyWith(configurationRevision: 'sha256:unchanged');
    final probe = PathProbeResultView.fromJson({
      'profile_id': 'a',
      'results': [
        for (final type in ['direct', 'node', 'proxy_group'])
          {
            'path': {'type': type, 'name': type},
            'ok': true,
            'delay_ms': 20
          },
      ],
    });
    final current = ProfileWorkspaceSnapshot(
      profile:
          _profileFromSummary(_profileList(profileIds: ['a']).profiles.single),
      catalog: null,
      runtimeConfig: config,
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: probe,
    );
    final switched = current.updateRuntimeConfig(config.copyWith(
      stateVersion: _version(5),
      selectorOverrides: SelectorGroupOverridesView(
          controlRevision: BigInt.one,
          selections: const {'Gateway': 'Edge West'}),
    ));
    expect(switched.pathProbeResult?.results, probe.results.take(2).toList());
    expect(current.pathProbeResult?.results, hasLength(3));
  });

  test('runtime state-version changes invalidate the compiled draft preview',
      () {
    final profileList = _profileList(profileIds: const ['a']);
    final current = ProfileWorkspaceSnapshot(
      profile: _profileFromSummary(profileList.profiles.single),
      catalog: profileList,
      runtimeConfig: _runtimeConfig('balanced', generation: 1, profileId: 'a'),
      compiledPreview: _compiledPreview(
        'compiled',
        sourceStateVersion: _version(1),
      ),
      pathProbeResult: null,
    );

    final sameVersion = current.updateRuntimeConfig(
      _runtimeConfig('latency_first', generation: 1, profileId: 'a'),
    );
    final nextVersion = current.updateRuntimeConfig(
      _runtimeConfig('latency_first', generation: 2, profileId: 'a'),
    );

    expect(sameVersion.compiledPreview.hash, 'compiled');
    expect(nextVersion.compiledPreview.hasPreview, isFalse);
  });

  test('runtime config cannot attach to another active profile', () {
    final profileList = _profileList(
      profileIds: const ['a', 'b'],
      activeProfileId: 'b',
    );
    final current = ProfileWorkspaceSnapshot(
      profile: _profileFromSummary(profileList.profiles.last),
      catalog: profileList,
      runtimeConfig: _runtimeConfig('balanced', generation: 7, profileId: 'b'),
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: null,
    );

    expect(
      () => current.updateRuntimeConfig(
        _runtimeConfig('latency_first', generation: 8, profileId: 'a'),
      ),
      throwsStateError,
    );
  });

  test('runtime refresh cannot drop the current routing-policy projection', () {
    final profileList = _profileList(profileIds: const ['a']);
    final base = _runtimeConfig(
      'balanced',
      generation: 7,
      profileId: 'a',
    );
    final current = ProfileWorkspaceSnapshot(
      profile: _profileFromSummary(profileList.profiles.single),
      catalog: profileList,
      runtimeConfig: base.copyWith(
        routingPolicy: _routingPolicy(base.runtimePolicy),
      ),
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: null,
    );

    expect(
      () => current.updateRuntimeConfig(
        _runtimeConfig('latency_first', generation: 8, profileId: 'a'),
      ),
      throwsA(
        isA<StateError>().having(
          (error) => error.message,
          'message',
          'runtime config dropped the current routing-policy projection',
        ),
      ),
    );
  });

  test('profile catalog refresh preserves its editor-owned compiled preview',
      () {
    final currentCatalog = _catalog(
      generation: 1,
      sourceName: 'active.yaml',
      contentSha256: 'content',
    );
    final nextCatalog = _catalog(
      generation: 2,
      sourceName: 'active.yaml',
      contentSha256: 'content',
    );
    final current = ProfileWorkspaceSnapshot(
      profile: _profileFromSummary(currentCatalog.profiles.single),
      catalog: currentCatalog,
      runtimeConfig: _runtimeConfig('balanced', generation: 1, profileId: 'a'),
      compiledPreview: _compiledPreview(
        'compiled',
        sourceStateVersion: _version(1),
      ),
      pathProbeResult: null,
      editorBinding: ProfileEditorBinding(profileId: 'a'),
    );

    final updated = current.updateProfiles(nextCatalog);

    expect(updated.compiledPreview, same(current.compiledPreview));
    expect(updated.catalogStateVersion, nextCatalog.stateVersion);
  });

  test('compiled draft preview records the exact editor and base owner', () {
    final catalog = _catalog(
      generation: 3,
      sourceName: 'active.yaml',
      contentSha256: 'base-content',
    );
    final workspace = ProfileWorkspaceSnapshot(
      profile: _profileFromSummary(catalog.profiles.single),
      catalog: catalog,
      runtimeConfig: _runtimeConfig('balanced', generation: 3, profileId: 'a'),
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: null,
      editorBinding: ProfileEditorBinding(profileId: 'a'),
    );

    final updated = workspace.applyProfileArtifactPreview(
      preview: _artifactPreview(
        contentSha256: 'draft-content',
        baseProfileId: 'a',
        sourceStateVersion: _version(3),
      ),
      contentSha256: 'draft-content',
      sourceName: 'active.yaml',
      baseProfileContentSha256: 'base-content',
      smartRouting: true,
    );

    expect(updated.compiledPreview.contentSha256, 'draft-content');
    expect(updated.compiledPreview.sourceName, 'active.yaml');
    expect(updated.compiledPreview.baseProfileId, 'a');
    expect(
      updated.compiledPreview.baseProfileContentSha256,
      'base-content',
    );
    expect(updated.compiledPreview.sourceStateVersion, _version(3));
  });

  test('compiled draft preview rejects another editor base owner', () {
    final catalog = _catalog(
      generation: 3,
      sourceName: 'active.yaml',
      contentSha256: 'base-content',
    );
    final workspace = ProfileWorkspaceSnapshot(
      profile: _profileFromSummary(catalog.profiles.single),
      catalog: catalog,
      runtimeConfig: _runtimeConfig('balanced', generation: 3, profileId: 'a'),
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: null,
      editorBinding: ProfileEditorBinding(profileId: 'a'),
    );

    expect(
      () => workspace.applyProfileArtifactPreview(
        preview: _artifactPreview(
          contentSha256: 'draft-content',
          baseProfileId: 'b',
          sourceStateVersion: _version(3),
        ),
        contentSha256: 'draft-content',
        sourceName: 'active.yaml',
        baseProfileContentSha256: 'base-content',
        smartRouting: true,
      ),
      throwsStateError,
    );
  });

  test('rejects a path probe runtime snapshot for another profile', () {
    final profileList = _profileList(profileIds: const ['a']);
    final current = ProfileWorkspaceSnapshot(
      profile: _profileFromSummary(profileList.profiles.single),
      catalog: profileList,
      runtimeConfig: _runtimeConfig('balanced', profileId: 'a'),
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: null,
    );

    expect(
      () => current.applyPathProbeResult(
        pathProbeResult: _probeResult('https://probe.example'),
        runtimeConfig: _runtimeConfig('balanced', profileId: 'b'),
      ),
      throwsStateError,
    );
  });

  test('clearProfile consumes one empty latest catalog snapshot', () {
    final profileList = _profileList(profileIds: const ['a', 'b']);
    final emptyCatalog = ProfileListView.fromJson({
      'state_version': const {
        'lineage': 's1:11111111111111111111111111111111',
        'generation': 2,
      },
      'active_profile_id': '',
      'profiles': const [],
    });
    final workspace = ProfileWorkspaceSnapshot(
      profile: _profileFromSummary(profileList.profiles.first),
      catalog: profileList,
      runtimeConfig: _runtimeConfig('balanced'),
      compiledPreview: _compiledPreview('compiled'),
      pathProbeResult: _probeResult('https://probe.example'),
      editorBinding: ProfileEditorBinding(profileId: 'a'),
    ).clearProfile(profileList: emptyCatalog);

    expect(workspace.profile, isNull);
    expect(workspace.catalog, same(emptyCatalog));
    expect(workspace.profiles, isEmpty);
    expect(workspace.runtimeConfig, isNull);
    expect(workspace.compiledPreview.hasPreview, isFalse);
    expect(workspace.pathProbeResult, isNull);
    expect(workspace.editorBinding, isNull);
  });

  test('detaching editor binding starts a new draft without losing authority',
      () {
    final profileList = _profileList(profileIds: const ['a']);
    final runtimeConfig = _runtimeConfig('balanced');
    final probe = _probeResult('https://probe.example');
    final workspace = ProfileWorkspaceSnapshot(
      profile: _profileFromSummary(profileList.profiles.single),
      catalog: profileList,
      runtimeConfig: runtimeConfig,
      compiledPreview: _compiledPreview('compiled'),
      pathProbeResult: probe,
      editorBinding: ProfileEditorBinding(profileId: 'a'),
    ).detachEditorBinding();

    expect(workspace.profile?.id, 'a');
    expect(workspace.profiles, same(profileList.profiles));
    expect(workspace.runtimeConfig, same(runtimeConfig));
    expect(workspace.pathProbeResult, same(probe));
    expect(workspace.compiledPreview.hasPreview, isFalse);
    expect(workspace.editorBinding, isNull);
  });

  test('catalog identity survives hydration and transient workspace updates',
      () {
    final catalog = _catalog(
      generation: 4,
      sourceName: 'active-renamed.yaml',
      contentSha256: 'sha-active',
    );
    final hydrated = const ProfileWorkspaceSnapshot.empty()
        .updateProfiles(catalog)
        .activateProfileSummary(
          summary: catalog.profiles.single,
          profile: _profileFromSummary(catalog.profiles.single),
          runtimeConfig: _runtimeConfig('balanced', profileId: 'a'),
        )
        .clearPathProbe()
        .clearCompiledPreview()
        .detachEditorBinding();

    expect(hydrated.catalogStateVersion, catalog.stateVersion);
    expect(hydrated.catalogActiveProfileId, 'a');
    expect(hydrated.profile?.sourceName, 'active-renamed.yaml');
  });

  test('late older catalog cannot overwrite same-ID rename metadata', () {
    final renamedCatalog = _catalog(
      generation: 8,
      sourceName: 'renamed.yaml',
      contentSha256: 'same-content',
    );
    final staleCatalog = _catalog(
      generation: 7,
      sourceName: 'old-name.yaml',
      contentSha256: 'same-content',
    );
    final current = const ProfileWorkspaceSnapshot.empty().activateSavedProfile(
      profile: _profileFromSummary(renamedCatalog.profiles.single),
      profileList: renamedCatalog,
      runtimeConfig: _runtimeConfig('balanced', profileId: 'a'),
    );

    expect(
      () => current.updateProfiles(staleCatalog),
      throwsStateError,
    );
    expect(current.profile?.sourceName, 'renamed.yaml');
    expect(current.catalogStateVersion, renamedCatalog.stateVersion);
  });

  test('late older catalog cannot overwrite same-ID saved content metadata',
      () {
    final savedCatalog = _catalog(
      generation: 12,
      sourceName: 'saved.yaml',
      contentSha256: 'new-content',
    );
    final staleCatalog = _catalog(
      generation: 11,
      sourceName: 'saved.yaml',
      contentSha256: 'old-content',
    );
    final current = const ProfileWorkspaceSnapshot.empty().activateSavedProfile(
      profile: _profileFromSummary(savedCatalog.profiles.single),
      profileList: savedCatalog,
      runtimeConfig: _runtimeConfig('balanced', profileId: 'a'),
    );

    expect(() => current.updateProfiles(staleCatalog), throwsStateError);
    expect(current.profile?.contentSha256, 'new-content');
    expect(current.catalogStateVersion, savedCatalog.stateVersion);
  });

  test('catalog snapshots from another lineage are never merged', () {
    final currentCatalog = _catalog(
      generation: 3,
      sourceName: 'active.yaml',
      contentSha256: 'content',
    );
    final otherLineage = _catalog(
      generation: 99,
      sourceName: 'active.yaml',
      contentSha256: 'content',
      lineage: 's1:22222222222222222222222222222222',
    );
    final current =
        const ProfileWorkspaceSnapshot.empty().updateProfiles(currentCatalog);

    expect(() => current.updateProfiles(otherLineage), throwsStateError);
  });

  test('hydrated active profile cannot be cleared without a new catalog', () {
    final catalog = _catalog(
      generation: 5,
      sourceName: 'active.yaml',
      contentSha256: 'content',
    );
    final current = const ProfileWorkspaceSnapshot.empty().activateSavedProfile(
      profile: _profileFromSummary(catalog.profiles.single),
      profileList: catalog,
      runtimeConfig: _runtimeConfig('balanced', profileId: 'a'),
    );

    expect(() => current.clearProfile(), throwsStateError);
  });

  test('newer catalog cannot silently replace hydrated active content', () {
    final hydratedCatalog = _catalog(
      generation: 20,
      sourceName: 'active.yaml',
      contentSha256: 'old-content',
    );
    final changedCatalog = _catalog(
      generation: 21,
      sourceName: 'active.yaml',
      contentSha256: 'new-content',
    );
    final current = const ProfileWorkspaceSnapshot.empty().activateSavedProfile(
      profile: _profileFromSummary(hydratedCatalog.profiles.single),
      profileList: hydratedCatalog,
      runtimeConfig: _runtimeConfig('balanced', profileId: 'a'),
    );

    expect(() => current.updateProfiles(changedCatalog), throwsStateError);
    expect(current.profile?.contentSha256, 'old-content');
  });
}

ProfileListView _profileList({
  required List<String> profileIds,
  String activeProfileId = '',
}) {
  return ProfileListView.fromJson({
    'state_version': const {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': 1,
    },
    'active_profile_id':
        activeProfileId.isEmpty ? profileIds.first : activeProfileId,
    'profiles': [
      for (final id in profileIds)
        {
          'id': id,
          'source_name': '$id.yaml',
          'engine': 'mihomo',
          'config_hash': 'profile-$id',
          'imported_at': 1,
          'updated_at': 2,
          'content_size_bytes': 16,
          'content_sha256': 'sha256:$id',
          'active': id ==
              (activeProfileId.isEmpty ? profileIds.first : activeProfileId),
        },
    ],
  });
}

ProfileListView _catalog({
  required int generation,
  required String sourceName,
  required String contentSha256,
  String lineage = 's1:11111111111111111111111111111111',
}) {
  return ProfileListView.fromJson({
    'state_version': {
      'lineage': lineage,
      'generation': generation,
    },
    'active_profile_id': 'a',
    'profiles': [
      {
        'id': 'a',
        'source_name': sourceName,
        'engine': 'mihomo',
        'config_hash': 'config-a',
        'imported_at': 1,
        'updated_at': generation,
        'content_sha256': contentSha256,
        'content_size_bytes': 128,
        'node_count': 0,
        'proxy_group_count': 0,
        'rule_count': 0,
        'warning_count': 0,
        'active': true,
      },
    ],
  });
}

RuntimeConfigView _runtimeConfig(
  String strategy, {
  int generation = 1,
  String profileId = '',
}) {
  return RuntimeConfigView.fromJson({
    if (profileId.isNotEmpty) 'profile_id': profileId,
    'state_version': {
      'lineage': 's1:11111111111111111111111111111111',
      'generation': generation,
    },
    'runtime_policy': {
      'enabled': true,
      'strategy': strategy,
      'candidate_paths': [
        {'type': 'direct', 'name': 'DIRECT'},
      ],
    },
  });
}

RoutingPolicyBundleView _routingPolicy(RuntimePolicyView policy) =>
    RoutingPolicyBundleView(
      profileId: 'a',
      mode: RoutingPolicyModeView.builtIn,
      builtIn: const BuiltInPolicyRefView(
        id: 'smart-balanced-v1',
        version: 1,
      ),
      runtimePolicy: policy,
      dynamicRulesEnabled: true,
      policySha256:
          'sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',
      resolvedProfileContentSha256: 'sha256:a',
      compatibility: RoutingPolicyCompatibilityView.applicable,
      issues: const [],
      migrationState: RoutingPolicyMigrationStateView.adopted,
    );

ProfileView _profileFromSummary(ProfileSummaryView summary) {
  return ProfileView(
    id: summary.id,
    sourceName: summary.sourceName,
    configHash: summary.configHash,
    engine: summary.engine,
    nodes: const [],
    proxyGroups: const [],
    rules: const [],
    warnings: const [],
    contentSizeBytes: summary.contentSizeBytes,
    contentSha256: summary.contentSha256,
  );
}

CompiledProfilePreview _compiledPreview(
  String hash, {
  CoreStateVersionView? sourceStateVersion,
}) {
  return CompiledProfilePreview(
    hash: hash,
    config: '{}',
    warnings: const [],
    runtimeRules: const [],
    sourceStateVersion: sourceStateVersion,
  );
}

CoreStateVersionView _version(int generation) => CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: generation,
    );

ProfileArtifactPreviewView _artifactPreview({
  required String contentSha256,
  required String? baseProfileId,
  required CoreStateVersionView sourceStateVersion,
}) =>
    ProfileArtifactPreviewView(
      contentDescriptor: ProfileContentDescriptorView(
        contentSizeBytes: 128,
        contentSha256: contentSha256,
      ),
      baseProfileId: baseProfileId,
      sourceStateVersion: sourceStateVersion,
      validUntilUnixSeconds: 0,
      result: CompileResultView(
        configHash: 'compiled',
        configYaml: 'mode: rule\n',
        warnings: [],
        runtimeRulesApplied: [],
      ),
    );

PathProbeResultView _probeResult(String url) {
  return PathProbeResultView.fromJson({
    'url': url,
    'expected': '200-599',
    'results': [
      {
        'path': {'type': 'direct', 'name': 'DIRECT'},
        'tag': 'direct',
        'ok': true,
        'delay_ms': 20,
      },
    ],
  });
}
