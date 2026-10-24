import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_action_state.dart';
import 'package:netpilot/profile/profile_editor_state.dart';
import 'package:netpilot/profile/profile_import_action_coordinator.dart';
import 'package:netpilot/profile/profile_import_coordinator.dart';
import 'package:netpilot/profile/profile_import_state.dart';
import 'package:netpilot/profile/profile_workspace_state.dart';

void main() {
  test('import presentation owner requires the exact operation and tab', () {
    final operation = const UiOperationState.idle().begin(
      busyPhase: 'profile_import_save',
    );
    final owner = ProfileImportPresentationOwner.capture(
      operation: operation,
      tabIndex: 0,
    );

    expect(
      owner.matches(
        currentOperation: operation,
        currentTabIndex: 0,
      ),
      isTrue,
    );
    expect(
      owner.matches(
        currentOperation: operation,
        currentTabIndex: 3,
      ),
      isFalse,
    );
    expect(
      owner.matches(
        currentOperation: const UiOperationState.idle().begin(
          busyPhase: 'profile_import_save',
        ),
        currentTabIndex: 0,
      ),
      isFalse,
    );
  });

  test('inline import owner applies an unchanged exact result', () {
    const content = 'mixed-port: 7890';
    final owner = ProfileImportEditorOwner.inline(
      editor: _editor(content),
      editorContent: content,
      profileActionGeneration: 7,
    );
    final request = ProfileImportSaveRequest(
      content: content,
      sourceName: 'inline.yaml',
      nextTabIndex: 0,
    );
    final result = _importResult(
      content: content,
      sourceName: request.sourceName,
      nextTabIndex: request.nextTabIndex,
    );

    final reconciled = owner.reconcile(
      request: request,
      savedProfile: result.profile,
      savedStateVersion: result.stateVersion,
      update: result.update,
      currentEditorContent: content,
      currentProfileActionGeneration: 7,
    );

    expect(reconciled, same(result.update));
  });

  test('inline import owner keeps later text as a detached draft', () {
    const content = 'mixed-port: 7890';
    final owner = ProfileImportEditorOwner.inline(
      editor: _editor(content),
      editorContent: content,
      profileActionGeneration: 11,
    );
    final request = ProfileImportSaveRequest(
      content: content,
      sourceName: 'inline.yaml',
      nextTabIndex: 0,
    );
    final result = _importResult(
      content: content,
      sourceName: request.sourceName,
      nextTabIndex: request.nextTabIndex,
    );

    final reconciled = owner.reconcile(
      request: request,
      savedProfile: result.profile,
      savedStateVersion: result.stateVersion,
      update: result.update,
      currentEditorContent: 'mixed-port: 7891',
      currentProfileActionGeneration: 11,
    );

    expect(reconciled.workspace.profile, same(result.profile));
    expect(reconciled.workspace.editorBinding, isNull);
    expect(reconciled.editorContent, isNull);
  });

  test('picked import owner keeps a newer profile action detached', () {
    const editorContent = 'existing editor';
    const importedContent = 'file body';
    final owner = ProfileImportEditorOwner.picked(
      editor: _editor(editorContent),
      editorContent: editorContent,
      profileActionGeneration: 13,
    );
    final request = ProfileImportSaveRequest(
      contentLease: ProfileContentLeaseView(
        opaqueToken: 'picked-owner-token',
        descriptor: ProfileContentDescriptorView(
          contentSizeBytes: importedContent.length,
          contentSha256: profileEditorContentSha256(importedContent),
        ),
        createdUnixMs: 1700000000000,
        expiresUnixMs: 1700000060000,
      ),
      sourceName: 'picked.yaml',
      nextTabIndex: 2,
    );
    final result = _importResult(
      content: importedContent,
      sourceName: request.sourceName,
      nextTabIndex: request.nextTabIndex,
      hydrateEditorContent: true,
    );

    final reconciled = owner.reconcile(
      request: request,
      savedProfile: result.profile,
      savedStateVersion: result.stateVersion,
      update: result.update,
      currentEditorContent: editorContent,
      currentProfileActionGeneration: 14,
    );

    expect(reconciled.workspace.profile, same(result.profile));
    expect(reconciled.workspace.editorBinding, isNull);
    expect(reconciled.editorContent, isNull);
    expect(reconciled.nextTabIndex, 2);
  });

  test('import owner rejects a saved result for different source bytes', () {
    const content = 'mixed-port: 7890';
    final owner = ProfileImportEditorOwner.inline(
      editor: _editor(content),
      editorContent: content,
      profileActionGeneration: 17,
    );
    final request = ProfileImportSaveRequest(
      content: content,
      sourceName: 'inline.yaml',
      nextTabIndex: 0,
    );
    final result = _importResult(
      content: 'mixed-port: 7891',
      sourceName: request.sourceName,
      nextTabIndex: request.nextTabIndex,
    );

    expect(
      () => owner.reconcile(
        request: request,
        savedProfile: result.profile,
        savedStateVersion: result.stateVersion,
        update: result.update,
        currentEditorContent: content,
        currentProfileActionGeneration: 17,
      ),
      throwsStateError,
    );
  });

  test('inline import uses preview/save phases and preserves inline content',
      () async {
    final events = <String>[];
    final coordinator = _coordinator(events);

    await coordinator.importInline(
      content: 'mixed-port: 7890',
      startAction: _noopImportActionStart,
      settleAction: _noopImportActionSettle,
      ensureProfileText: (content) {
        events.add('ensure:$content');
        return true;
      },
      isActive: () => true,
      confirmPreview: (preview) async {
        events.add('confirm:${preview.profile.sourceName}');
        return ProfileImportSaveDecision('Family network');
      },
      saveProfileContent: (request) async {
        events.add(
          'save:${request.sourceName}:${request.nextTabIndex}:'
          '${request.content}',
        );
        return _profile('saved', request.sourceName);
      },
    );

    expect(events, const [
      'ensure:mixed-port: 7890',
      'run-start:profile_import_preview',
      'import:test-inline:mixed-port: 7890',
      'run-end:profile_import_preview',
      'confirm:test-inline',
      'run-start:profile_import_save',
      'save:Family network:0:mixed-port: 7890',
      'run-end:profile_import_save',
    ]);
  });

  test('inline import stops when text requirement fails', () async {
    final events = <String>[];
    final coordinator = _coordinator(events);

    await coordinator.importInline(
      content: '   ',
      startAction: _noopImportActionStart,
      settleAction: _noopImportActionSettle,
      ensureProfileText: (content) {
        events.add('ensure:$content');
        return false;
      },
      isActive: () => true,
      confirmPreview: (preview) async {
        events.add('confirm');
        return ProfileImportSaveDecision(preview.profile.sourceName);
      },
      saveProfileContent: (request) async {
        events.add('save');
        return _profile('saved', request.sourceName);
      },
    );

    expect(events, const ['ensure:   ']);
  });

  test('inline import failure still settles the winning interaction', () async {
    final events = <String>[];
    final importError = StateError('inline preview failed');
    final coordinator = _coordinator(
      events,
      importFailure: importError,
    );
    var starts = 0;
    var settles = 0;

    await expectLater(
      coordinator.importInline(
        content: 'mixed-port: 7890',
        startAction: () => starts += 1,
        settleAction: () async => settles += 1,
        ensureProfileText: (_) => true,
        isActive: () => true,
        confirmPreview: (preview) async =>
            ProfileImportSaveDecision(preview.profile.sourceName),
        saveProfileContent: (_) async => fail('failed preview must not save'),
      ),
      throwsA(same(importError)),
    );

    expect(starts, 1);
    expect(settles, 1);
  });

  test('start callback failure still settles the winning interaction',
      () async {
    final events = <String>[];
    final startError = StateError('profile action start failed');
    final coordinator = _coordinator(events);
    var settles = 0;

    await expectLater(
      coordinator.importInline(
        content: 'mixed-port: 7890',
        startAction: () => throw startError,
        settleAction: () async => settles += 1,
        ensureProfileText: (_) => fail('failed start must not inspect text'),
        isActive: () => true,
        confirmPreview: (_) async => fail('failed start must not preview'),
        saveProfileContent: (_) async => fail('failed start must not save'),
      ),
      throwsA(same(startError)),
    );

    expect(settles, 1);
  });

  test('picked file stays staged until save and releases after completion',
      () async {
    final events = <String>[];
    final coordinator = _coordinator(
      events,
      pickedSourceName: ' home.yaml ',
    );

    await coordinator.pickFile(
      tabIndexAfterImport: 2,
      startAction: _noopImportActionStart,
      settleAction: _noopImportActionSettle,
      isActive: () => true,
      confirmPreview: (preview) async {
        events.add('confirm:${preview.profile.sourceName}');
        return ProfileImportSaveDecision('Home network');
      },
      saveProfileContent: (request) async {
        events.add(
          'save:${request.sourceName}:${request.nextTabIndex}:'
          '${request.contentLease?.opaqueToken}',
        );
        return _profile('saved', request.sourceName);
      },
    );

    expect(events, const [
      'run-start:profile_file_picker',
      'pick',
      'run-end:profile_file_picker',
      'run-start:profile_import_preview',
      'import:home.yaml:lease-token',
      'run-end:profile_import_preview',
      'confirm:home.yaml',
      'run-start:profile_import_save',
      'save:Home network:2:lease-token',
      'run-end:profile_import_save',
      'release:lease-token',
    ]);
  });

  for (final outcome in ['cancel', 'superseded', 'confirm']) {
    test('shared file preview claims the editor only on confirmation: $outcome',
        () async {
      final events = <String>[];
      final editor = <String>[];
      final coordinator = _coordinator(events);
      var current = true;
      await coordinator.pickFile(
        tabIndexAfterImport: 0,
        startAfterConfirmation: true,
        startAction: () => editor.add('begin'),
        settleAction: () async => editor.add('settle'),
        isActive: () => current,
        confirmPreview: (preview) async {
          expect(editor, isEmpty);
          expect(events, contains('run-end:profile_import_preview'));
          current = outcome != 'superseded';
          return outcome == 'cancel'
              ? null
              : ProfileImportSaveDecision(preview.profile.sourceName);
        },
        saveProfileContent: (request) async {
          editor.add('save');
          return _profile('saved', request.sourceName);
        },
      );
      expect(editor, outcome == 'confirm' ? ['begin', 'save', 'settle'] : []);
      expect(events.last, 'release:lease-token');
    });
  }

  test('picker cancellation is a normal null result', () async {
    final events = <String>[];
    final coordinator = _coordinator(events, cancelPick: true);

    await coordinator.pickFile(
      tabIndexAfterImport: 0,
      startAction: _noopImportActionStart,
      settleAction: _noopImportActionSettle,
      isActive: () => true,
      confirmPreview: (preview) async {
        events.add('confirm');
        return ProfileImportSaveDecision(preview.profile.sourceName);
      },
      saveProfileContent: (request) async {
        events.add('save');
        return _profile('saved', request.sourceName);
      },
    );

    expect(events, const [
      'run-start:profile_file_picker',
      'pick',
      'run-end:profile_file_picker',
    ]);
  });

  test('overlapping import entry points share one active interaction',
      () async {
    final pickerStarted = Completer<void>();
    final releasePicker = Completer<void>();
    var pickerCalls = 0;
    var previewCalls = 0;
    var actionStarts = 0;
    var actionSettles = 0;
    var duplicateActionStarts = 0;
    var duplicateActionSettles = 0;
    final profileImport = ProfileImportCoordinator(
      inlineSourceName: 'test-inline',
      pickProfileFile: () async {
        pickerCalls += 1;
        if (!pickerStarted.isCompleted) {
          pickerStarted.complete();
        }
        await releasePicker.future;
        return null;
      },
      importProfile: (draft) async {
        previewCalls += 1;
        return _profile('preview', draft.sourceName);
      },
      listProfiles: () async => _profileList(const []),
    );
    final coordinator = ProfileImportActionCoordinator(
      profileImport: profileImport,
      runOperation: (action, {required busyPhase}) => action(),
      releaseContentLease: (_) async {},
    );

    final first = coordinator.pickFile(
      tabIndexAfterImport: 0,
      startAction: () => actionStarts += 1,
      settleAction: () async => actionSettles += 1,
      isActive: () => true,
      confirmPreview: (_) async => null,
      saveProfileContent: (_) async => null,
    );
    await pickerStarted.future;
    final duplicatePick = coordinator.pickFile(
      tabIndexAfterImport: 1,
      startAction: () => duplicateActionStarts += 1,
      settleAction: () async => duplicateActionSettles += 1,
      isActive: () => true,
      confirmPreview: (_) async => null,
      saveProfileContent: (_) async => null,
    );
    final overlappingInline = coordinator.importInline(
      content: 'mixed-port: 7890',
      startAction: () => duplicateActionStarts += 1,
      settleAction: () async => duplicateActionSettles += 1,
      ensureProfileText: (_) => true,
      isActive: () => true,
      confirmPreview: (_) async => null,
      saveProfileContent: (_) async => null,
    );
    expect(duplicatePick, same(first));
    expect(overlappingInline, same(first));
    await Future<void>.delayed(Duration.zero);

    expect(pickerCalls, 1);
    expect(previewCalls, 0);
    expect(actionStarts, 1);
    expect(actionSettles, 0);
    expect(duplicateActionStarts, 0);
    expect(duplicateActionSettles, 0);

    releasePicker.complete();
    await Future.wait([first, duplicatePick, overlappingInline]);
    expect(actionSettles, 1);

    await coordinator.importInline(
      content: 'mixed-port: 7891',
      startAction: () => actionStarts += 1,
      settleAction: () async => actionSettles += 1,
      ensureProfileText: (_) => true,
      isActive: () => true,
      confirmPreview: (_) async => null,
      saveProfileContent: (_) async => null,
    );
    expect(previewCalls, 1);
    expect(actionStarts, 2);
    expect(actionSettles, 2);
  });

  test('cancelled picked preview does not save and still releases lease',
      () async {
    final events = <String>[];
    final coordinator = _coordinator(events);

    await coordinator.pickFile(
      tabIndexAfterImport: 1,
      startAction: _noopImportActionStart,
      settleAction: _noopImportActionSettle,
      isActive: () => true,
      confirmPreview: (preview) async {
        events.add('confirm:${preview.profile.sourceName}');
        return null;
      },
      saveProfileContent: (request) async {
        events.add('save');
        return _profile('saved', request.sourceName);
      },
    );

    expect(events, const [
      'run-start:profile_file_picker',
      'pick',
      'run-end:profile_file_picker',
      'run-start:profile_import_preview',
      'import:home.yaml:lease-token',
      'run-end:profile_import_preview',
      'confirm:home.yaml',
      'release:lease-token',
    ]);
  });

  test('inactive page after pick skips preview but releases lease', () async {
    final events = <String>[];
    var active = true;
    final coordinator = _coordinator(
      events,
      afterPick: () => active = false,
    );

    await coordinator.pickFile(
      tabIndexAfterImport: 0,
      startAction: _noopImportActionStart,
      settleAction: _noopImportActionSettle,
      isActive: () => active,
      confirmPreview: (preview) async {
        events.add('confirm');
        return ProfileImportSaveDecision(preview.profile.sourceName);
      },
      saveProfileContent: (request) async {
        events.add('save');
        return _profile('saved', request.sourceName);
      },
    );

    expect(events, const [
      'run-start:profile_file_picker',
      'pick',
      'run-end:profile_file_picker',
      'release:lease-token',
    ]);
  });

  test('inactive page after picked preview skips save and releases lease',
      () async {
    final events = <String>[];
    var active = true;
    final coordinator = _coordinator(
      events,
      afterImport: () => active = false,
    );

    await coordinator.pickFile(
      tabIndexAfterImport: 0,
      startAction: _noopImportActionStart,
      settleAction: _noopImportActionSettle,
      isActive: () => active,
      confirmPreview: (preview) async {
        events.add('confirm');
        return ProfileImportSaveDecision(preview.profile.sourceName);
      },
      saveProfileContent: (request) async {
        events.add('save');
        return _profile('saved', request.sourceName);
      },
    );

    expect(events, const [
      'run-start:profile_file_picker',
      'pick',
      'run-end:profile_file_picker',
      'run-start:profile_import_preview',
      'import:home.yaml:lease-token',
      'run-end:profile_import_preview',
      'release:lease-token',
    ]);
  });

  test('picked preview failure is preserved and releases lease', () async {
    final events = <String>[];
    final coordinator = _coordinator(
      events,
      importFailure: StateError('invalid staged profile'),
    );

    await expectLater(
      coordinator.pickFile(
        tabIndexAfterImport: 0,
        startAction: _noopImportActionStart,
        settleAction: _noopImportActionSettle,
        isActive: () => true,
        confirmPreview: (preview) async {
          events.add('confirm');
          return ProfileImportSaveDecision(preview.profile.sourceName);
        },
        saveProfileContent: (request) async {
          events.add('save');
          return _profile('saved', request.sourceName);
        },
      ),
      throwsA(
        isA<StateError>().having(
          (error) => error.message,
          'message',
          'invalid staged profile',
        ),
      ),
    );

    expect(events, const [
      'run-start:profile_file_picker',
      'pick',
      'run-end:profile_file_picker',
      'run-start:profile_import_preview',
      'import:home.yaml:lease-token',
      'release:lease-token',
    ]);
  });

  test('inactive page after preview skips confirmation and save', () async {
    final events = <String>[];
    var active = true;
    final coordinator = _coordinator(
      events,
      afterImport: () => active = false,
    );

    await coordinator.importInline(
      content: 'mixed-port: 7890',
      startAction: _noopImportActionStart,
      settleAction: _noopImportActionSettle,
      ensureProfileText: (_) => true,
      isActive: () => active,
      confirmPreview: (preview) async {
        events.add('confirm');
        return ProfileImportSaveDecision(preview.profile.sourceName);
      },
      saveProfileContent: (request) async {
        events.add('save');
        return _profile('saved', request.sourceName);
      },
    );

    expect(events, const [
      'run-start:profile_import_preview',
      'import:test-inline:mixed-port: 7890',
      'run-end:profile_import_preview',
    ]);
  });

  test('exact duplicate cancellation does not save or change state', () async {
    final events = <String>[];
    final coordinator = _coordinator(
      events,
      existingProfiles: [_profile('existing', 'saved.yaml')],
    );

    await coordinator.importInline(
      content: 'mixed-port: 7890',
      startAction: _noopImportActionStart,
      settleAction: _noopImportActionSettle,
      ensureProfileText: (_) => true,
      isActive: () => true,
      confirmPreview: (preview) async {
        events.add(
          'duplicate:${preview.exactContentMatches.single.sourceName}',
        );
        return null;
      },
      saveProfileContent: (request) async {
        events.add('save');
        return _profile('saved', request.sourceName);
      },
    );

    expect(events, const [
      'run-start:profile_import_preview',
      'import:test-inline:mixed-port: 7890',
      'run-end:profile_import_preview',
      'duplicate:saved.yaml',
    ]);
  });

  test('exact duplicate saves only after explicit copy confirmation', () async {
    final events = <String>[];
    final coordinator = _coordinator(
      events,
      existingProfiles: [_profile('existing', 'saved.yaml')],
    );

    await coordinator.importInline(
      content: 'mixed-port: 7890',
      startAction: _noopImportActionStart,
      settleAction: _noopImportActionSettle,
      ensureProfileText: (_) => true,
      isActive: () => true,
      confirmPreview: (preview) async {
        events.add(
          'copy:${preview.exactContentMatches.single.sourceName}',
        );
        return ProfileImportSaveDecision('test-inline copy');
      },
      saveProfileContent: (request) async {
        events.add('save:${request.sourceName}');
        return _profile('saved', request.sourceName);
      },
    );

    expect(events, const [
      'run-start:profile_import_preview',
      'import:test-inline:mixed-port: 7890',
      'run-end:profile_import_preview',
      'copy:saved.yaml',
      'run-start:profile_import_save',
      'save:test-inline copy',
      'run-end:profile_import_save',
    ]);
  });

  test('picked exact duplicate uses existing profile and releases lease',
      () async {
    final events = <String>[];
    final coordinator = _coordinator(
      events,
      existingProfiles: [_profile('existing', 'saved.yaml')],
    );

    await coordinator.pickFile(
      tabIndexAfterImport: 0,
      startAction: _noopImportActionStart,
      settleAction: _noopImportActionSettle,
      isActive: () => true,
      confirmPreview: (preview) async {
        final match = preview.exactContentMatches.single;
        events.add('existing:${match.id}:${match.sourceName}');
        return ProfileImportUseExistingDecision(match.id);
      },
      saveProfileContent: (_) async => fail('existing profile must not save'),
      useExistingProfile: (summary) async {
        events.add('use:${summary.id}:${summary.sourceName}');
      },
    );

    expect(events, const [
      'run-start:profile_file_picker',
      'pick',
      'run-end:profile_file_picker',
      'run-start:profile_import_preview',
      'import:home.yaml:lease-token',
      'run-end:profile_import_preview',
      'existing:existing:saved.yaml',
      'run-start:profile_import_use_existing',
      'use:existing:saved.yaml',
      'run-end:profile_import_use_existing',
      'release:lease-token',
    ]);
  });

  test('duplicate copy rejects an existing name ignoring case', () async {
    final events = <String>[];
    final coordinator = _coordinator(
      events,
      existingProfiles: [_profile('existing', 'Saved profile')],
    );

    await expectLater(
      coordinator.importInline(
        content: 'mixed-port: 7890',
        startAction: _noopImportActionStart,
        settleAction: _noopImportActionSettle,
        ensureProfileText: (_) => true,
        isActive: () => true,
        confirmPreview: (_) async =>
            ProfileImportSaveDecision(' saved PROFILE '),
        saveProfileContent: (_) async => fail('conflicting copy must not save'),
      ),
      throwsStateError,
    );

    expect(events, const [
      'run-start:profile_import_preview',
      'import:test-inline:mixed-port: 7890',
      'run-end:profile_import_preview',
    ]);
  });

  test('catalog advancement during confirmation skips profile save', () async {
    final events = <String>[];
    var catalogGeneration = 1;
    final coordinator = _coordinator(
      events,
      catalogGeneration: () => catalogGeneration,
    );

    await coordinator.importInline(
      content: 'mixed-port: 7890',
      startAction: _noopImportActionStart,
      settleAction: _noopImportActionSettle,
      ensureProfileText: (_) => true,
      isActive: () => true,
      confirmPreview: (preview) async {
        events.add('confirm');
        catalogGeneration = 2;
        return ProfileImportSaveDecision(preview.profile.sourceName);
      },
      saveProfileContent: (request) async {
        events.add('save');
        return _profile('saved', request.sourceName);
      },
    );

    expect(events, const [
      'run-start:profile_import_preview',
      'import:test-inline:mixed-port: 7890',
      'run-end:profile_import_preview',
      'confirm',
      'run-start:profile_import_save',
      'run-end:profile_import_save',
    ]);
  });
}

void _noopImportActionStart() {}

Future<void> _noopImportActionSettle() async {}

ProfileImportActionCoordinator _coordinator(
  List<String> events, {
  String pickedSourceName = 'home.yaml',
  bool cancelPick = false,
  void Function()? afterPick,
  void Function()? afterImport,
  Object? importFailure,
  List<ProfileView> existingProfiles = const [],
  int Function()? catalogGeneration,
}) {
  final profileImport = ProfileImportCoordinator(
    inlineSourceName: 'test-inline',
    pickProfileFile: () async {
      events.add('pick');
      afterPick?.call();
      if (cancelPick) {
        return null;
      }
      return PickedProfileView(
        sourceName: pickedSourceName,
        contentLease: _lease,
      );
    },
    importProfile: (draft) async {
      events.add(
        'import:${draft.sourceName}:'
        '${draft.content ?? draft.contentLease?.opaqueToken}',
      );
      afterImport?.call();
      if (importFailure != null) {
        throw importFailure;
      }
      return _profile('preview', draft.sourceName);
    },
    listProfiles: () async => _profileList(
      existingProfiles,
      generation: catalogGeneration?.call() ?? 1,
    ),
  );
  return ProfileImportActionCoordinator(
    profileImport: profileImport,
    runOperation: (action, {required busyPhase}) async {
      events.add('run-start:$busyPhase');
      await action();
      events.add('run-end:$busyPhase');
    },
    releaseContentLease: (lease) async {
      events.add('release:${lease.opaqueToken}');
    },
  );
}

ProfileView _profile(String id, String sourceName) {
  return ProfileView.fromJson({
    'id': id,
    'source_name': sourceName,
    'config_hash': 'hash-$id',
    'content_size_bytes': 9,
    'content_sha256':
        'sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef',
  });
}

ProfileListView _profileList(
  List<ProfileView> profiles, {
  int generation = 1,
}) {
  return ProfileListView(
    activeProfileId: '',
    profiles: [
      for (final profile in profiles)
        ProfileSummaryView(
          id: profile.id,
          sourceName: profile.sourceName,
          engine: profile.engine,
          configHash: profile.configHash,
          importedAt: 1,
          updatedAt: 1,
          contentSizeBytes: profile.contentSizeBytes,
          contentSha256: profile.contentSha256,
          nodeCount: profile.nodes.length,
          proxyGroupCount: profile.proxyGroups.length,
          ruleCount: profile.rules.length,
          warningCount: profile.warnings.length,
          active: false,
        ),
    ],
    stateVersion: CoreStateVersionView(
      lineage: 's1:11111111111111111111111111111111',
      generation: generation,
    ),
  );
}

const _lease = ProfileContentLeaseView(
  opaqueToken: 'lease-token',
  descriptor: ProfileContentDescriptorView(
    contentSizeBytes: 9,
    contentSha256:
        'sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef',
  ),
  createdUnixMs: 1700000000000,
  expiresUnixMs: 1700000060000,
);

ProfileEditorSnapshot _editor(String content) => ProfileEditorSnapshot(
      status: ProfileEditorStatus.newDraft,
      contentSha256: profileEditorContentSha256(content),
    );

({
  ProfileView profile,
  CoreStateVersionView stateVersion,
  ProfileActionStateUpdate update,
}) _importResult({
  required String content,
  required String sourceName,
  required int nextTabIndex,
  bool hydrateEditorContent = false,
}) {
  const profileId = 'saved-import';
  final contentSha256 = profileEditorContentSha256(content);
  final profile = ProfileView(
    id: profileId,
    sourceName: sourceName,
    configHash: 'hash-saved-import',
    engine: 'mihomo',
    nodes: const [],
    proxyGroups: const [],
    rules: const [],
    warnings: const [],
    contentSizeBytes: content.length,
    contentSha256: contentSha256,
  );
  final stateVersion = CoreStateVersionView(
    lineage: 's1:22222222222222222222222222222222',
    generation: 2,
  );
  final catalog = ProfileListView(
    activeProfileId: profileId,
    profiles: [
      ProfileSummaryView(
        id: profileId,
        sourceName: sourceName,
        engine: 'mihomo',
        configHash: 'hash-saved-import',
        importedAt: 1,
        updatedAt: 2,
        contentSizeBytes: content.length,
        contentSha256: contentSha256,
        nodeCount: 0,
        proxyGroupCount: 0,
        ruleCount: 0,
        warningCount: 0,
        active: true,
      ),
    ],
    stateVersion: stateVersion,
  );
  final update = ProfileActionStateUpdate(
    workspace: ProfileWorkspaceSnapshot(
      profile: profile,
      catalog: catalog,
      runtimeConfig: null,
      compiledPreview: const CompiledProfilePreview.empty(),
      pathProbeResult: null,
      editorBinding: ProfileEditorBinding(profileId: profileId),
    ),
    editorContent: hydrateEditorContent ? content : null,
    nextTabIndex: nextTabIndex,
  );
  return (
    profile: profile,
    stateVersion: stateVersion,
    update: update,
  );
}
