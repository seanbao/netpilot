import 'dart:convert';
import 'dart:typed_data';

import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_daily_use.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/daily_use_models.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as control;
import 'package:netpilot/bridge/gen/netpilot/v1/read_models.pb.dart' as pb;

final revision = 'sha256:${'a' * 64}';
const now = 1800000000000;

class _Transport {
  late control.ExecuteResponse Function(control.ExecuteRequest) respond;
  final requests = <control.ExecuteRequest>[];
  final leases = <ProfileContentLeaseView?>[];
  final handles = <NetPilotMutationHandle?>[];
  Future<control.ExecuteResponse> execute(common.Operation operation,
      control.ExecuteRequest request, control.ExecuteResponse_Result result,
      {bool mutation = false,
      Duration? timeout,
      NetPilotMutationHandle? resumeHandle,
      ProfileContentLeaseView? profileContentLease,
      void Function(control.ExecuteResponse)? validateMutationResult}) async {
    requests.add(request.clone());
    leases.add(profileContentLease);
    handles.add(resumeHandle);
    final response = respond(request);
    expect(response.whichResult(), result);
    validateMutationResult?.call(response);
    return response;
  }

  ControlV1DailyUseClient get client =>
      ControlV1DailyUseClient(execute, nowMs: () => now);
}

pb.ProfileContentLease _lease({int size = 5, int? expires}) =>
    pb.ProfileContentLease(
        opaqueToken: 'pc1:$now:${now + 60000}:${'a' * 32}',
        descriptor: pb.ProfileContentDescriptor(
            contentSizeBytes: Int64(size), contentSha256: revision),
        createdUnixMs: Int64(now),
        expiresUnixMs: Int64(expires ?? now + 60000));

void main() {
  test('background check read and explicit disable carry exact source owner',
      () async {
    final transport = _Transport();
    final source = 'sha256:${'b' * 64}';
    transport.respond = (request) {
      final body = request.profileSubscriptionCheckSettings;
      expect(body.profileId, 'profile-a');
      expect(body.expectedUrlSha256, revision);
      expect(body.expectedSourceId, source);
      return control.ExecuteResponse(
        profileSubscriptionCheckSettings:
            pb.ProfileSubscriptionCheckSettingsResponse(
          profileId: body.profileId,
          urlSha256: body.expectedUrlSha256,
          sourceId: body.expectedSourceId,
          enabled: false,
        ),
      );
    };

    final initial = await transport.client
        .subscriptionCheckSettings('profile-a', revision, source);
    expect(initial!.enabled, isFalse);
    expect(initial.status, SubscriptionCheckStatusView.notChecked);
    expect(
        transport.requests.first.profileSubscriptionCheckSettings.hasEnabled(),
        isFalse);
    await transport.client.subscriptionCheckSettings(
        'profile-a', revision, source,
        enabled: false);
    final explicit = transport.requests.last.profileSubscriptionCheckSettings;
    expect(explicit.hasEnabled(), isTrue);
    expect(explicit.enabled, isFalse);
    expect(transport.handles, everyElement(isNull));
  });

  test('background check rejects a replaced source', () async {
    final transport = _Transport();
    transport.respond = (_) => control.ExecuteResponse(
          profileSubscriptionCheckSettings:
              pb.ProfileSubscriptionCheckSettingsResponse(
            profileId: 'profile-a',
            urlSha256: revision,
            sourceId: 'sha256:${'f' * 64}',
            enabled: true,
          ),
        );
    await expectLater(
        transport.client.subscriptionCheckSettings(
          'profile-a',
          revision,
          'sha256:${'b' * 64}',
          enabled: true,
        ),
        throwsFormatException);
  });

  test(
    'settings preview retains exact history policy and same-count change markers',
    () async {
      final transport = _Transport();
      final response = _settingsPreview();
      transport.respond =
          (_) => control.ExecuteResponse(previewProfileUpdate: response);
      final preview = await transport.client.previewProfileUpdate(
        ProfileUpdateView(
          profileId: 'profile-a',
          configurationRevision: revision,
          kind: ProfileUpdateKindView.revision,
          revisionId: revision,
        ),
      );
      expect(
        preview.currentSettings!.routingPolicy.builtIn!.id,
        'low-latency-v1',
      );
      expect(
        preview.candidateSettings!.routingPolicy.builtIn!.id,
        'smart-balanced-v1',
      );
      expect(preview.currentSettings!.overlayRuleCount, 1);
      expect(preview.candidateSettings!.overlayRuleCount, 1);
      expect(preview.overlayRulesChanged, isTrue);
      expect(preview.currentSettings!.appScopePackageCount, 1);
      expect(preview.candidateSettings!.appScopePackageCount, 1);
      expect(preview.appScopeSelectionChanged, isTrue);
      expect(
        transport.requests.single.whichOperation(),
        control.ExecuteRequest_Operation.previewProfileUpdate,
      );
    },
  );

  for (final fault in [
    'missing-after',
    'missing-before',
    'missing-rule-marker',
    'missing-scope-marker',
    'missing-built-in',
    'missing-runtime-enabled',
    'custom-with-built-in',
    'foreign-owner',
    'foreign-candidate-profile',
    'invalid-scope',
    'oversized-scope',
    'all-with-packages',
    'count-disagrees',
    'count-change-with-false-marker',
  ]) {
    test(
      'settings preview rejects $fault before an apply is possible',
      () async {
        final transport = _Transport();
        final response = _settingsPreview();
        switch (fault) {
          case 'missing-after':
            response.clearCandidateSettings();
            break;
          case 'missing-before':
            response.clearCurrentSettings();
            break;
          case 'missing-rule-marker':
            response.clearOverlayRulesChanged();
            break;
          case 'missing-scope-marker':
            response.clearAppScopeSelectionChanged();
            break;
          case 'missing-runtime-enabled':
            response.candidateSettings.routingPolicy.runtimePolicy
                .clearEnabled();
            break;
          case 'missing-built-in':
            response.candidateSettings.routingPolicy.clearBuiltIn();
            break;
          case 'custom-with-built-in':
            response.candidateSettings.routingPolicy.mode =
                pb.RoutingPolicyMode.ROUTING_POLICY_MODE_CUSTOM;
            break;
          case 'foreign-candidate-profile':
            response.profile.id = 'other';
            response.candidateSettings.routingPolicy.profileId = 'other';
            response.candidateSettings.routingPolicy.runtimePolicy.profileId =
                'other';
            break;
          case 'foreign-owner':
            response.candidateSettings.routingPolicy.profileId = 'other';
            break;
          case 'invalid-scope':
            response.candidateSettings.appScopeMode =
                pb.AppVpnScopeMode.APP_VPN_SCOPE_MODE_UNSPECIFIED;
            break;
          case 'oversized-scope':
            response.candidateSettings.appScopePackageCount = 513;
            break;
          case 'all-with-packages':
            response.candidateSettings.appScopeMode =
                pb.AppVpnScopeMode.APP_VPN_SCOPE_MODE_ALL;
            break;
          case 'count-disagrees':
            response.candidateSettings.overlayRuleCount = 2;
            break;
          case 'count-change-with-false-marker':
            response.currentSettings.overlayRuleCount = 0;
            response.overlayRulesChanged = false;
            break;
        }
        transport.respond =
            (_) => control.ExecuteResponse(previewProfileUpdate: response);
        await expectLater(
          transport.client.previewProfileUpdate(
            ProfileUpdateView(
              profileId: 'profile-a',
              configurationRevision: revision,
              kind: ProfileUpdateKindView.revision,
              revisionId: revision,
            ),
          ),
          throwsFormatException,
        );
        expect(transport.requests, hasLength(1));
        expect(
          transport.requests.single.whichOperation(),
          control.ExecuteRequest_Operation.previewProfileUpdate,
        );
      },
    );
  }

  test('backup joins bounded chunks and binds owner revision on every read',
      () async {
    final body = Uint8List.fromList(utf8.encode('{"large":"${'x' * 100000}"}'));
    final digest = 'sha256:${sha256.convert(body)}';
    final transport = _Transport();
    transport.respond = (request) {
      final read = request.getProfileRevision;
      expect(read.profileId, 'profile-a');
      expect(read.expectedConfigurationRevision, revision);
      expect(read.revisionId, 'saved-revision');
      final offset = read.offsetBytes.toInt();
      final end = (offset + read.maxChunkBytes).clamp(0, body.length);
      return control.ExecuteResponse(
          getProfileRevision: pb.GetProfileRevisionResponse(
              backupDescriptor: pb.ProfileContentDescriptor(
                  contentSizeBytes: Int64(body.length), contentSha256: digest),
              offsetBytes: Int64(offset),
              chunk: body.sublist(offset, end),
              complete: end == body.length));
    };
    expect(
        await transport.client
            .profileBackup('profile-a', revision, revisionId: 'saved-revision'),
        body);
    expect(transport.requests.length, 3);
  });

  for (final fault in ['offset', 'hash', 'early-complete', 'oversized']) {
    test('backup rejects $fault without returning a partial export', () async {
      final transport = _Transport();
      transport.respond = (_) => control.ExecuteResponse(
          getProfileRevision: pb.GetProfileRevisionResponse(
              backupDescriptor: pb.ProfileContentDescriptor(
                  contentSizeBytes: Int64(fault == 'oversized'
                      ? 4 * 1024 * 1024 + 1
                      : fault == 'early-complete'
                          ? 9
                          : 2),
                  contentSha256: fault == 'hash'
                      ? revision
                      : 'sha256:${sha256.convert(utf8.encode('{}'))}'),
              offsetBytes: Int64(fault == 'offset' ? 1 : 0),
              chunk: utf8.encode('{}'),
              complete: true));
      await expectLater(transport.client.profileBackup('profile-a', revision),
          throwsFormatException);
    });
  }

  test('lifecycle rejects another profile and telemetry-like revision',
      () async {
    final transport = _Transport();
    transport.respond = (_) => control.ExecuteResponse(
        getProfileLifecycle: pb.GetProfileLifecycleResponse(
            profileId: 'profile-b', configurationRevision: revision));
    await expectLater(
        transport.client.profileLifecycle('profile-a'), throwsFormatException);
    transport.respond = (_) => control.ExecuteResponse(
        getProfileLifecycle: pb.GetProfileLifecycleResponse(
            profileId: 'profile-a', configurationRevision: 'generation-4'));
    await expectLater(
        transport.client.profileLifecycle('profile-a'), throwsFormatException);
  });

  test(
      'subscription lease requires exact URL owner, live expiry and YAML bound',
      () async {
    final transport = _Transport();
    for (final bad in [
      pb.FetchProfileSubscriptionResponse(
          sourceUrlSha256: 'other', lease: _lease()),
      pb.FetchProfileSubscriptionResponse(
          sourceUrlSha256: revision, lease: _lease(expires: now)),
      pb.FetchProfileSubscriptionResponse(
          sourceUrlSha256: revision, lease: _lease(size: 1024 * 1024 + 1))
    ]) {
      transport.respond =
          (_) => control.ExecuteResponse(fetchProfileSubscription: bad);
      await expectLater(
          transport.client
              .fetchSubscription('https://example.com/config', revision),
          throwsFormatException);
    }
    transport.respond = (_) => control.ExecuteResponse(
        fetchProfileSubscription: pb.FetchProfileSubscriptionResponse(
            sourceUrlSha256: revision, lease: _lease()));
    expect(
        (await transport.client
                .fetchSubscription('https://example.com/config', revision))
            .descriptor
            .contentSizeBytes,
        5);
  });

  test(
      'resuming an update retains exact command and handle but does not replay body lease',
      () async {
    final transport = _Transport();
    final handle = NetPilotMutationHandle(common.MutationRef(
        logicalId: 'logical-update',
        operation: common.Operation.OPERATION_APPLY_PROFILE_UPDATE));
    final update = ProfileUpdateView(
        profileId: 'profile-a',
        configurationRevision: revision,
        kind: ProfileUpdateKindView.backup,
        sourceName: 'Restored',
        contentLease: ProfileContentLeaseView(
            opaqueToken: 'staged',
            descriptor: ProfileContentDescriptorView(
                contentSizeBytes: 5, contentSha256: revision),
            createdUnixMs: now,
            expiresUnixMs: now + 60000));
    transport.respond = (_) => throw NetPilotMutationPendingException(
        handle: handle, message: 'pending');
    await expectLater(transport.client.applyProfileUpdate(update),
        throwsA(isA<NetPilotMutationPendingException>()));
    transport.respond = (_) => control.ExecuteResponse(
        applyProfileUpdate: pb.RuntimeMutationResponse(
            profileId: 'profile-a',
            mutation: common.MutationReceipt(
                ref: handle.toProto(),
                state: common.MutationState.MUTATION_STATE_COMMITTED,
                stateVersion: common.StateVersion(
                    lineage: 's1:${'a' * 32}', generation: Int64(3)))));
    final result =
        await transport.client.applyProfileUpdate(update, resumeHandle: handle);
    expect(result.profileId, 'profile-a');
    expect(transport.requests[0].writeToBuffer(),
        transport.requests[1].writeToBuffer());
    expect(transport.leases, [update.contentLease, null]);
    expect(transport.handles, [null, handle]);
    final command = transport.requests.first.applyProfileUpdate.command;
    // Core/Kotlin omit absent proto3 scalars from canonical mutation JSON.
    // Explicit Dart empty setters would change the durable fingerprint.
    expect(command.hasRevisionId(), isFalse);
    expect(command.hasSubscriptionUrlSha256(), isFalse);
    expect(command.hasNewSubscriptionUrl(), isFalse);
  });

  for (final operation in ['profile update', 'subscription', 'app scope']) {
    test('original $operation replay preserves Core missing-target rejection',
        () async {
      final transport = _Transport();
      final handle = NetPilotMutationHandle(common.MutationRef(
          logicalId: 'original-command',
          operation: switch (operation) {
            'profile update' => common.Operation.OPERATION_APPLY_PROFILE_UPDATE,
            'subscription' =>
              common.Operation.OPERATION_UPDATE_PROFILE_SUBSCRIPTION,
            _ => common.Operation.OPERATION_UPDATE_APP_VPN_SCOPE,
          }));
      final update = ProfileUpdateView(
          profileId: 'profile-a',
          configurationRevision: revision,
          kind: ProfileUpdateKindView.revision,
          revisionId: revision);
      final scope = AppVpnScopeView(
          mode: 'include',
          packages: ['org.browser.app'],
          configurationRevision: revision);
      Future<RuntimeMutationCommit> send(NetPilotMutationHandle? resume) {
        // Each call constructs a fresh typed adapter. Recovery retains its
        // original command/handle outside the recreated client instance.
        final client = transport.client;
        return switch (operation) {
          'profile update' =>
            client.applyProfileUpdate(update, resumeHandle: resume),
          'subscription' => client.updateSubscription(
              'profile-a', revision, 'https://example.com/feed?token=fixture',
              resumeHandle: resume),
          _ =>
            client.updateAppVpnScope('profile-a', scope, resumeHandle: resume),
        };
      }

      transport.respond = (_) => throw NetPilotMutationPendingException(
          handle: handle, message: 'first reply lost');
      await expectLater(
          send(null), throwsA(isA<NetPilotMutationPendingException>()));
      const terminal = NetPilotControlV1Exception('target no longer exists',
          code: common.ErrorCode.ERROR_CODE_NOT_FOUND,
          origin: common.ErrorOrigin.ERROR_ORIGIN_CORE);
      transport.respond = (_) => throw terminal;
      await expectLater(send(handle), throwsA(same(terminal)));
      expect(transport.requests, hasLength(2));
      expect(transport.requests[0].writeToBuffer(),
          transport.requests[1].writeToBuffer());
      expect(transport.handles, [null, handle]);
      expect(transport.leases, [null, null]);
      expect(transport.requests.every((r) => !r.hasQueryMutation()), isTrue);
    });
  }

  test(
      'new subscription preview and pending recovery keep one reviewed command',
      () async {
    final transport = _Transport();
    const url = 'https://example.com/feed?token=fixture';
    final urlHash = 'sha256:${sha256.convert(utf8.encode(url))}';
    final update = ProfileUpdateView(
        kind: ProfileUpdateKindView.yaml,
        sourceName: 'Travel',
        newSubscriptionUrl: url,
        subscriptionUrlSha256: urlHash,
        contentLease: ProfileContentLeaseView(
            opaqueToken: 'staged',
            descriptor: ProfileContentDescriptorView(
                contentSizeBytes: 5, contentSha256: revision),
            createdUnixMs: now,
            expiresUnixMs: now + 60000));
    final preview = pb.PreviewProfileUpdateResponse(
        profile: pb.Profile(
            id: 'preview-only',
            sourceName: 'Travel',
            engine: 'mihomo',
            contentSha256: revision,
            contentSizeBytes: Int64(5)),
        preservesUserConfiguration: true,
        candidateSettings: _settingsSummary('preview-only'),
        overlayRulesChanged: false,
        appScopeSelectionChanged: false);
    transport.respond =
        (_) => control.ExecuteResponse(previewProfileUpdate: preview);
    // A new import must never claim it will preserve another profile's settings.
    await expectLater(
        transport.client.previewProfileUpdate(update), throwsFormatException);
    preview.preservesUserConfiguration = false;
    expect(
        (await transport.client.previewProfileUpdate(update))
            .preservesUserConfiguration,
        isFalse);
    final handle = NetPilotMutationHandle(common.MutationRef(
        logicalId: 'logical-subscription',
        operation: common.Operation.OPERATION_APPLY_PROFILE_UPDATE));
    transport.respond = (_) => throw NetPilotMutationPendingException(
        handle: handle, message: 'pending');
    await expectLater(transport.client.applyProfileUpdate(update),
        throwsA(isA<NetPilotMutationPendingException>()));
    transport.respond = (_) => control.ExecuteResponse(
        applyProfileUpdate: pb.RuntimeMutationResponse(
            profileId: 'created-profile',
            mutation: common.MutationReceipt(
                ref: handle.toProto(),
                state: common.MutationState.MUTATION_STATE_COMMITTED,
                stateVersion: common.StateVersion(
                    lineage: 's1:${'a' * 32}', generation: Int64(3)))));
    final result =
        await transport.client.applyProfileUpdate(update, resumeHandle: handle);
    expect(result.profileId, 'created-profile');
    final reviewed = transport.requests[1].previewProfileUpdate.command;
    final sent = transport.requests[2].applyProfileUpdate.command;
    expect(sent.writeToBuffer(), reviewed.writeToBuffer());
    expect(transport.requests[3].writeToBuffer(),
        transport.requests[2].writeToBuffer());
    expect(sent.newSubscriptionUrl, url);
    expect(sent.subscriptionUrlSha256, urlHash);
    expect(sent.hasProfileId(), isFalse);
    expect(sent.hasExpectedConfigurationRevision(), isFalse);
    expect(sent.hasExpectedRepairStateRevision(), isFalse);
    expect(transport.leases,
        [update.contentLease, update.contentLease, update.contentLease, null]);
    expect(transport.handles.last, same(handle));
  });

  test('global catalog explicitly requests bounded metadata, never bodies',
      () async {
    final transport = _Transport();
    transport.respond = (request) {
      expect(request.readRuleDraft.hasAllProfilesMetadata(), isTrue);
      expect(request.readRuleDraft.allProfilesMetadata, isTrue);
      expect(request.readRuleDraft.profileId, isEmpty);
      expect(request.readRuleDraft.hasRuleId(), isFalse);
      return control.ExecuteResponse(
          readRuleDraft: pb.ReadRuleDraftResponse(metadata: [
        pb.RuleDraftMetadata(
            profileId: 'deleted-profile',
            ruleId: '',
            writeId: 'write-1',
            updatedUnixMs: Int64(now),
            contentSizeBytes: 2,
            contentSha256: 'sha256:${sha256.convert(utf8.encode('{}'))}'),
      ]));
    };
    final metadata = await transport.client.ruleDraftMetadata();
    expect(metadata.single.profileId, 'deleted-profile');
    expect(metadata.single.contentSizeBytes, 2);
  });

  for (final fault in [
    'bodies',
    'duplicate',
    '257',
    '17-per-profile',
    'empty-owner',
    'empty-write',
    'too-large',
    'bad-hash',
    'bad-time'
  ]) {
    test('global metadata rejects $fault without partial results', () async {
      final transport = _Transport();
      final item = pb.RuleDraftMetadata(
          profileId: 'profile-a',
          ruleId: '',
          writeId: 'write-1',
          updatedUnixMs: Int64(now),
          contentSizeBytes: 2,
          contentSha256: revision);
      final response = pb.ReadRuleDraftResponse(metadata: [item]);
      switch (fault) {
        case 'bodies':
          response.documents.add(pb.RuleDraftDocument());
        case 'duplicate':
          response.metadata.add(item.clone());
        case '257':
          response.metadata.clear();
          response.metadata.addAll(List.generate(
              257,
              (i) => item.clone()
                ..profileId = 'profile-${i ~/ 16}'
                ..ruleId = 'rule-$i'));
        case '17-per-profile':
          response.metadata.clear();
          response.metadata.addAll(
              List.generate(17, (i) => item.clone()..ruleId = 'rule-$i'));
        case 'empty-owner':
          item.profileId = '';
        case 'empty-write':
          item.writeId = '';
        case 'too-large':
          item.contentSizeBytes = 48 * 1024 + 1;
        case 'bad-hash':
          item.contentSha256 = 'not-a-digest';
        case 'bad-time':
          item.updatedUnixMs = Int64(8640000000000001);
      }
      transport.respond =
          (_) => control.ExecuteResponse(readRuleDraft: response);
      await expectLater(
          transport.client.ruleDraftMetadata(), throwsFormatException);
    });
  }

  test('draft read rejects rebound owners and duplicate keys', () async {
    final transport = _Transport();
    final doc = pb.RuleDraftDocument(
        profileId: 'profile-b',
        ruleId: '',
        writeId: 'write-a',
        updatedUnixMs: Int64(now),
        json: utf8.encode('{}'));
    transport.respond = (_) => control.ExecuteResponse(
        readRuleDraft: pb.ReadRuleDraftResponse(documents: [doc]));
    await expectLater(
        transport.client.readRuleDrafts('profile-a'), throwsFormatException);
    doc.profileId = 'profile-a';
    transport.respond = (_) => control.ExecuteResponse(
        readRuleDraft: pb.ReadRuleDraftResponse(documents: [doc, doc]));
    await expectLater(
        transport.client.readRuleDrafts('profile-a'), throwsFormatException);
  });

  test('scope refuses empty include and malformed package inventory', () async {
    final transport = _Transport();
    transport.respond = (_) => control.ExecuteResponse(
        getAppVpnScope: pb.GetAppVpnScopeResponse(
            profileId: 'profile-a',
            configurationRevision: revision,
            scope: pb.AppVpnScope(
                mode: pb.AppVpnScopeMode.APP_VPN_SCOPE_MODE_INCLUDE)));
    await expectLater(
        transport.client.appVpnScope('profile-a'), throwsFormatException);
    transport.respond = (_) => control.ExecuteResponse(
        listInstalledApps: pb.ListInstalledAppsResponse(
            apps: [pb.InstalledApp(packageName: '', label: 'Broken')]));
    await expectLater(transport.client.installedApps(), throwsFormatException);
  });
}

pb.ProfileUpdateSettingsSummary _settingsSummary(
  String profileId, {
  String preset = 'smart-balanced-v1',
  int overlays = 0,
  pb.AppVpnScopeMode scope = pb.AppVpnScopeMode.APP_VPN_SCOPE_MODE_ALL,
  int packages = 0,
}) =>
    pb.ProfileUpdateSettingsSummary(
      routingPolicy: pb.RoutingPolicyBundle(
        profileId: profileId,
        mode: pb.RoutingPolicyMode.ROUTING_POLICY_MODE_BUILT_IN,
        builtIn: pb.BuiltInPolicyRef(id: preset, version: 2),
        runtimePolicy: pb.RuntimePolicy(
          profileId: profileId,
          enabled: true,
          candidatePaths: [pb.PathRef(type: pb.PathType.PATH_TYPE_DIRECT)],
          strategy: preset == 'low-latency-v1'
              ? pb.RuntimeStrategy.RUNTIME_STRATEGY_LATENCY_FIRST
              : pb.RuntimeStrategy.RUNTIME_STRATEGY_BALANCED,
          logLevel: pb.RuntimeLogLevel.RUNTIME_LOG_LEVEL_INFO,
          cacheTtlSeconds: Int64(604800),
          suspectThreshold: 2,
          probeTimeoutMs: 5000,
          probeExpected: 'auto',
          bandwidthBytes: Int64(524288),
        ),
        dynamicRulesEnabled: true,
        policySha256: revision,
        resolvedProfileContentSha256: revision,
        compatibility: pb
            .RoutingPolicyCompatibility.ROUTING_POLICY_COMPATIBILITY_APPLICABLE,
        migrationState: pb
            .RoutingPolicyMigrationState.ROUTING_POLICY_MIGRATION_STATE_ADOPTED,
      ),
      overlayRuleCount: overlays,
      appScopeMode: scope,
      appScopePackageCount: packages,
    );

pb.PreviewProfileUpdateResponse _settingsPreview() =>
    pb.PreviewProfileUpdateResponse(
      profile: pb.Profile(
        id: 'profile-a',
        sourceName: 'owned-history',
        engine: 'mihomo',
        contentSha256: revision,
        contentSizeBytes: Int64(5),
      ),
      expectedConfigurationRevision: revision,
      restoredRuleCount: 1,
      currentSettings: _settingsSummary(
        'profile-a',
        preset: 'low-latency-v1',
        overlays: 1,
        scope: pb.AppVpnScopeMode.APP_VPN_SCOPE_MODE_EXCLUDE,
        packages: 1,
      ),
      candidateSettings: _settingsSummary(
        'profile-a',
        overlays: 1,
        scope: pb.AppVpnScopeMode.APP_VPN_SCOPE_MODE_EXCLUDE,
        packages: 1,
      ),
      overlayRulesChanged: true,
      appScopeSelectionChanged: true,
    );
