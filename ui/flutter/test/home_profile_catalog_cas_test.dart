import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/mock_bridge.dart';
import 'package:netpilot/bridge/mock_control_v1_client.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/netpilot_bridge.dart';
import 'package:netpilot/fixtures/sample_config.dart';
import 'package:netpilot/home/home_controller.dart';
import 'package:netpilot/profile/profile_editor_state.dart';

import 'support/control_v1_test_support.dart';

// The existing binary control.v1 host checks the whole catalog version,
// active identity and exact summary. These tests use that strict owner check;
// a runtime-only read deliberately leaves the displayed catalog unchanged.
void main() {
  setUp(MockBridge.reset);

  test('policy commit then active delete uses a fresh reviewed catalog',
      () async {
    final fixture = await _fixture();
    final controller = fixture.controller;
    final summary = controller.state.workspace.profiles
        .singleWhere((profile) => profile.id == fixture.ownedId);
    final runtimeVersion = await _commitPolicy(fixture);
    var confirmations = 0;

    await controller.deleteProfile(summary, confirmDelete: () async {
      confirmations++;
      expect(controller.state.workspace.catalogStateVersion, runtimeVersion);
      expect(fixture.client.catalogMinimums.last, runtimeVersion);
      return true;
    });

    expect(confirmations, 1);
    expect(fixture.client.deletedOwners.single.catalogStateVersion,
        runtimeVersion);
    expect(fixture.client.deletedOwners.single.summary, summary);
    final catalog = await fixture.bridge.listProfiles();
    expect(catalog.profiles.single.id, fixture.originalId);
    expect(
        controller.state.workspace.catalogStateVersion, catalog.stateVersion);
    expect(controller.state.workspace.profile?.id, fixture.originalId);
    expect(controller.state.operation.error, isNull);
  });

  test('policy commit then rename uses fresh catalog without losing typed text',
      () async {
    final fixture = await _fixture();
    final controller = fixture.controller;
    final summary = controller.state.workspace.profiles
        .singleWhere((profile) => profile.id == fixture.ownedId);
    final runtimeVersion = await _commitPolicy(fixture);
    final draft = '${controller.contentController.text}\n# keep my draft\n';

    await controller.renameProfile(summary, requestName: () async {
      expect(controller.state.workspace.catalogStateVersion, runtimeVersion);
      controller.contentController.text = draft;
      return 'owned-renamed.yaml';
    });

    expect(fixture.client.renamedOwners.single.catalogStateVersion,
        runtimeVersion);
    expect(
        controller.state.workspace.profile?.sourceName, 'owned-renamed.yaml');
    expect(controller.contentController.text, draft);
    expect(controller.state.profileEditor.hasUnsavedChanges, isTrue);
    expect(controller.state.operation.error, isNull);
  });

  test('policy commit then ordinary activation hydrates the current catalog',
      () async {
    final fixture = await _fixture();
    final controller = fixture.controller;
    final summary = controller.state.workspace.profiles
        .singleWhere((profile) => profile.id == fixture.originalId);
    final runtimeVersion = await _commitPolicy(fixture);

    await controller.selectProfile(summary);

    expect(fixture.client.activatedIds, [fixture.originalId]);
    expect(controller.state.workspace.profile?.id, fixture.originalId);
    expect(
        controller.state.workspace.catalogStateVersion!.covers(runtimeVersion),
        isTrue);
    expect(controller.state.operation.error, isNull);
  });

  for (final rename in [false, true]) {
    test(
        'external commit after ${rename ? 'rename' : 'delete'} review stays CAS '
        'conflict and retains the losing draft', () async {
      final fixture = await _fixture();
      final controller = fixture.controller;
      final summary = controller.state.workspace.profiles
          .singleWhere((profile) => profile.id == fixture.originalId);
      final runtimeVersion = await _commitPolicy(fixture);
      final draft = '${controller.contentController.text}\n# losing draft\n';
      Future<void> concurrentCommit() async {
        controller.contentController.text = draft;
        await fixture.bridge.upsertRuntimePolicy(
          fixture.ownedId,
          controller.state.runtimeConfig!.runtimePolicy.copyWith(
            strategy: 'bandwidth_first',
          ),
        );
      }

      if (rename) {
        await controller.renameProfile(summary, requestName: () async {
          await concurrentCommit();
          return 'must-not-rename.yaml';
        });
      } else {
        await controller.deleteProfile(summary, confirmDelete: () async {
          await concurrentCommit();
          return true;
        });
      }

      final owners =
          rename ? fixture.client.renamedOwners : fixture.client.deletedOwners;
      expect(owners.single.catalogStateVersion, runtimeVersion);
      expect(controller.state.operation.error, isNotNull);
      expect(controller.contentController.text, draft);
      expect(controller.state.profileEditor.hasUnsavedChanges, isTrue);
      final catalog = await fixture.bridge.listProfiles();
      expect(catalog.profiles, hasLength(2));
      expect(
          catalog.profiles
              .singleWhere((p) => p.id == fixture.originalId)
              .sourceName,
          'original.yaml');
      await pumpEventQueue();
      expect(owners, hasLength(1));
    });
  }

  test('changed target before refresh does not consume the old confirmation',
      () async {
    final fixture = await _fixture();
    final controller = fixture.controller;
    final summary = controller.state.workspace.profiles
        .singleWhere((profile) => profile.id == fixture.originalId);
    final before = await fixture.bridge.listProfiles();
    await fixture.bridge.renameProfile(
      ProfileCatalogMutationOwnerView(
        catalogStateVersion: before.stateVersion,
        catalogActiveProfileId: before.activeProfileId,
        summary: summary,
      ),
      'externally-renamed.yaml',
    );
    var confirmations = 0;

    await controller.deleteProfile(summary, confirmDelete: () async {
      confirmations++;
      return true;
    });

    expect(confirmations, 0);
    expect(fixture.client.deletedOwners, isEmpty);
    expect(
        controller.state.workspace.profiles
            .singleWhere((p) => p.id == fixture.originalId)
            .sourceName,
        'externally-renamed.yaml');
  });

  test('failed catalog read does not open review or manufacture an owner',
      () async {
    final fixture = await _fixture();
    final controller = fixture.controller;
    final summary = controller.state.workspace.profiles
        .singleWhere((profile) => profile.id == fixture.ownedId);
    final runtimeVersion = await _commitPolicy(fixture);
    final before = controller.state.workspace.catalog;
    fixture.client.failNextCatalog = true;
    var confirmations = 0;

    await controller.deleteProfile(summary, confirmDelete: () async {
      confirmations++;
      return true;
    });

    expect(confirmations, 0);
    expect(fixture.client.deletedOwners, isEmpty);
    expect(controller.state.workspace.catalog, same(before));
    expect(controller.state.runtimeConfig!.stateVersion, runtimeVersion);
    expect(controller.state.operation.error, isNotNull);
  });

  test('runtime advance during catalog read cannot publish the older owner',
      () async {
    final fixture = await _fixture();
    final controller = fixture.controller;
    final summary = controller.state.workspace.profiles
        .singleWhere((profile) => profile.id == fixture.ownedId);
    final before = controller.state.workspace.catalog;
    final pause = _PausedCatalog();
    fixture.client.pauseNextCatalog = pause;
    addTearDown(pause.release);
    var confirmations = 0;
    final deletion = controller.deleteProfile(summary, confirmDelete: () async {
      confirmations++;
      return true;
    });
    await pause.started.future;
    final runtimeVersion = await _commitPolicy(fixture);
    final newerNotice = controller.state.operation.notice;
    expect(newerNotice, isNotNull);
    pause.release();
    await deletion;

    expect(confirmations, 0);
    expect(fixture.client.deletedOwners, isEmpty);
    expect(controller.state.workspace.catalog, same(before));
    expect(controller.state.runtimeConfig!.stateVersion, runtimeVersion);
    // The older read cannot replace the newer policy operation with its error.
    expect(controller.state.operation.error, isNull);
    expect(controller.state.operation.notice, same(newerNotice));
  });

  test('a newer profile action cancels the waiting catalog review', () async {
    final fixture = await _fixture();
    final controller = fixture.controller;
    final summary = controller.state.workspace.profiles
        .singleWhere((profile) => profile.id == fixture.ownedId);
    final pause = _PausedCatalog();
    fixture.client.pauseNextCatalog = pause;
    addTearDown(pause.release);
    var confirmations = 0;
    final deletion = controller.deleteProfile(summary, confirmDelete: () async {
      confirmations++;
      return true;
    });
    await pause.started.future;
    controller.loadSampleProfile();
    pause.release();
    await deletion;

    expect(confirmations, 0);
    expect(fixture.client.deletedOwners, isEmpty);
    expect(controller.state.profileEditor.status, ProfileEditorStatus.newDraft);
    expect(controller.state.workspace.editorBinding, isNull);
    expect(controller.contentController.text, sampleConfig);
  });

  test('an unknown delete result is not retried or turned into a new mutation',
      () async {
    final fixture = await _fixture();
    final controller = fixture.controller;
    final summary = controller.state.workspace.profiles
        .singleWhere((profile) => profile.id == fixture.originalId);
    await _commitPolicy(fixture);
    fixture.client.loseNextDeleteResponse = true;

    await controller.deleteProfile(summary, confirmDelete: () async => true);
    await pumpEventQueue();

    expect(fixture.client.deletedOwners, hasLength(1));
    expect(fixture.client.deleteResumeHandles, [null]);
    expect(controller.state.operation.error, isNotNull);
    // The typed response was lost after COMMIT. The displayed record remains
    // unresolved; a read can observe its absence without sending another write.
    expect(controller.state.workspace.profiles.any((p) => p.id == summary.id),
        isTrue);
    expect(
        (await fixture.bridge.listProfiles())
            .profiles
            .any((p) => p.id == summary.id),
        isFalse);
    await controller.refreshRuntimeData(force: true);
    await pumpEventQueue();
    expect(fixture.client.deletedOwners, hasLength(1));
    expect(fixture.client.deleteResumeHandles, [null]);
  });
}

Future<_Fixture> _fixture() async {
  final client = _CatalogClient();
  final bridge = testNetPilotBridge(controlV1Client: client);
  final original =
      await bridge.saveProfile(sampleConfig, sourceName: 'original.yaml');
  final owned = await bridge.saveProfile(
    sampleConfig.replaceFirst('demo-vmess-1', 'owned-fake-node'),
    sourceName: 'owned.yaml',
  );
  final controller = HomeController(bridge: bridge);
  addTearDown(controller.dispose);
  await controller.start();
  expect(controller.state.workspace.profile?.id, owned.profileId);
  return _Fixture(
      client, bridge, controller, original.profileId, owned.profileId);
}

Future<CoreStateVersionView> _commitPolicy(_Fixture fixture) async {
  final controller = fixture.controller;
  final catalog = controller.state.workspace.catalog;
  await controller.updateRuntimePolicy(controller
      .state.runtimeConfig!.runtimePolicy
      .copyWith(strategy: 'latency_first'));
  await controller.refreshRuntimeData(force: true);
  final runtimeVersion = controller.state.runtimeConfig!.stateVersion;
  expect(controller.state.operation.error, isNull);
  expect(
      controller.state.runtimeConfig!.runtimePolicy.strategy, 'latency_first');
  expect(runtimeVersion.covers(catalog!.stateVersion), isTrue);
  expect(runtimeVersion, isNot(catalog.stateVersion));
  expect(controller.state.workspace.catalog, same(catalog));
  return runtimeVersion;
}

final class _Fixture {
  const _Fixture(
      this.client, this.bridge, this.controller, this.originalId, this.ownedId);

  final _CatalogClient client;
  final NetPilotBridge bridge;
  final HomeController controller;
  final String originalId;
  final String ownedId;
}

final class _PausedCatalog {
  final started = Completer<void>();
  final _released = Completer<void>();

  void release() {
    if (!_released.isCompleted) _released.complete();
  }
}

final class _CatalogClient extends MockNetPilotControlV1Client {
  _CatalogClient() : super(hostBinding: testControlV1HostBinding());

  final catalogMinimums = <CoreStateVersionView?>[];
  final deletedOwners = <ProfileCatalogMutationOwnerView>[];
  final renamedOwners = <ProfileCatalogMutationOwnerView>[];
  final activatedIds = <String>[];
  final deleteResumeHandles = <NetPilotMutationHandle?>[];
  bool failNextCatalog = false;
  bool loseNextDeleteResponse = false;
  _PausedCatalog? pauseNextCatalog;

  @override
  Future<ProfileListView> listProfiles({
    CoreStateVersionView? minimumStateVersion,
  }) async {
    catalogMinimums.add(minimumStateVersion);
    if (failNextCatalog) {
      failNextCatalog = false;
      throw StateError('catalog read failed');
    }
    final catalog = await super.listProfiles(
      minimumStateVersion: minimumStateVersion,
    );
    final pause = pauseNextCatalog;
    pauseNextCatalog = null;
    if (pause != null) {
      pause.started.complete();
      await pause._released.future;
    }
    return catalog;
  }

  @override
  Future<ProfileMutationCommit> activateProfile(
    String profileId, {
    NetPilotMutationHandle? resumeHandle,
  }) {
    activatedIds.add(profileId);
    return super.activateProfile(profileId, resumeHandle: resumeHandle);
  }

  @override
  Future<ProfileMutationCommit> renameProfile(
    ProfileCatalogMutationOwnerView owner,
    String sourceName, {
    NetPilotMutationHandle? resumeHandle,
  }) {
    renamedOwners.add(owner);
    return super.renameProfile(owner, sourceName, resumeHandle: resumeHandle);
  }

  @override
  Future<ProfileMutationCommit> deleteProfile(
    ProfileCatalogMutationOwnerView owner, {
    NetPilotMutationHandle? resumeHandle,
  }) async {
    deletedOwners.add(owner);
    deleteResumeHandles.add(resumeHandle);
    final commit = await super.deleteProfile(owner, resumeHandle: resumeHandle);
    if (loseNextDeleteResponse) {
      loseNextDeleteResponse = false;
      throw NetPilotMutationPendingException(
        handle: commit.handle,
        message: 'delete response lost after commit',
      );
    }
    return commit;
  }
}
