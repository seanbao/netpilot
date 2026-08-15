import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_operation_state.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/profile/profile_import_state.dart';

void main() {
  test('inline import draft uses the stable inline source name', () {
    final draft = inlineProfileImportDraft(
      content: 'mixed-port: 7890',
      sourceName: 'test-inline',
      nextTabIndex: 2,
    );

    expect(draft.content, 'mixed-port: 7890');
    expect(draft.sourceName, 'test-inline');
    expect(draft.nextTabIndex, 2);
  });

  test('picked import draft preserves the lease and normalizes source name',
      () {
    final draft = pickedProfileImportDraft(
      picked: const PickedProfileView(
        sourceName: ' home.yaml ',
        contentLease: _lease,
      ),
      fallbackSourceName: 'test-inline',
      nextTabIndex: 1,
    );
    final fallback = pickedProfileImportDraft(
      picked: const PickedProfileView(
        sourceName: '   ',
        contentLease: _lease,
      ),
      fallbackSourceName: 'test-inline',
      nextTabIndex: 0,
    );

    expect(draft.content, isNull);
    expect(draft.contentLease, same(_lease));
    expect(draft.sourceName, 'home.yaml');
    expect(draft.nextTabIndex, 1);
    expect(fallback.sourceName, 'test-inline');
  });

  test('confirmed import preview creates a save request with chosen name', () {
    final draft = pickedProfileImportDraft(
      picked: const PickedProfileView(
        sourceName: ' home.yaml ',
        contentLease: _lease,
      ),
      fallbackSourceName: 'test-inline',
      nextTabIndex: 2,
    );
    final request = confirmedProfileImportSaveRequest(
      draft: draft,
      decision: ProfileImportSaveDecision('  Family network  '),
    );

    expect(request?.content, isNull);
    expect(request?.contentLease, same(_lease));
    expect(request?.sourceName, 'Family network');
    expect(request?.nextTabIndex, 2);
  });

  test('cancelled import preview does not create a save request', () {
    final request = confirmedProfileImportSaveRequest(
      draft: inlineProfileImportDraft(
        content: 'mixed-port: 7890',
        sourceName: 'test-inline',
        nextTabIndex: 0,
      ),
      decision: null,
    );

    expect(request, isNull);
  });

  test('save decision rejects a blank chosen name', () {
    expect(
      () => ProfileImportSaveDecision('   '),
      throwsArgumentError,
    );
  });

  test('use-existing decision does not create a save request', () {
    final request = confirmedProfileImportSaveRequest(
      draft: inlineProfileImportDraft(
        content: 'mixed-port: 7890',
        sourceName: 'test-inline',
        nextTabIndex: 0,
      ),
      decision: ProfileImportUseExistingDecision('profile-a'),
    );

    expect(request, isNull);
  });

  test('copy name must differ from exact matches ignoring case', () {
    expect(
      profileImportCopyNameConflicts(
        sourceName: ' HOME ',
        exactContentMatches: [_summary('home')],
      ),
      isTrue,
    );
    expect(
      profileImportCopyNameConflicts(
        sourceName: 'Home copy',
        exactContentMatches: [_summary('home')],
      ),
      isFalse,
    );
  });

  test('use-existing decision rejects a blank profile id', () {
    expect(
      () => ProfileImportUseExistingDecision('   '),
      throwsArgumentError,
    );
  });

  test('save request still rejects an unsupported null decision', () {
    expect(
      confirmedProfileImportSaveRequest(
        draft: inlineProfileImportDraft(
          content: 'mixed-port: 7890',
          sourceName: 'test-inline',
          nextTabIndex: 0,
        ),
        decision: null,
      ),
      isNull,
    );
  });

  test('import busy phase constants preserve diagnostics labels', () {
    expect(profileFilePickerBusyPhase, 'profile_file_picker');
    expect(profileImportPreviewBusyPhase, 'profile_import_preview');
    expect(profileImportSaveBusyPhase, 'profile_import_save');
    expect(
      profileImportUseExistingBusyPhase,
      'profile_import_use_existing',
    );
  });

  test('draft and save request require exactly one content source', () {
    expect(
      () => ProfileImportDraft(
        sourceName: 'home.yaml',
        nextTabIndex: 0,
      ),
      throwsArgumentError,
    );
    expect(
      () => ProfileImportDraft(
        content: 'rules: []',
        contentLease: _lease,
        sourceName: 'home.yaml',
        nextTabIndex: 0,
      ),
      throwsArgumentError,
    );
    expect(
      () => ProfileImportSaveRequest(
        sourceName: 'home.yaml',
        nextTabIndex: 0,
      ),
      throwsArgumentError,
    );
    expect(
      () => ProfileImportSaveRequest(
        content: 'rules: []',
        contentLease: _lease,
        sourceName: 'home.yaml',
        nextTabIndex: 0,
      ),
      throwsArgumentError,
    );
  });

  test('current profile source name falls back to inline name', () {
    expect(
      currentProfileSourceName(
        null,
        fallbackSourceName: 'test-inline',
      ),
      'test-inline',
    );
    expect(
      currentProfileSourceName(
        _profile(sourceName: ' current.yaml '),
        fallbackSourceName: 'test-inline',
      ),
      'current.yaml',
    );
    expect(
      currentProfileSourceName(
        _profile(sourceName: ''),
        fallbackSourceName: 'test-inline',
      ),
      'test-inline',
    );
  });

  test('text requirement keeps state when content exists', () {
    const current = UiOperationState.idle();
    final update = profileTextRequirementUpdate(
      content: 'mixed-port: 7890',
      current: current,
    );

    expect(update.hasText, isTrue);
    expect(update.operation, same(current));
    expect(update.nextTabIndex, isNull);
  });

  test('text requirement reports profile text errors and opens config tab', () {
    const current = UiOperationState.idle();
    final update = profileTextRequirementUpdate(
      content: '   ',
      current: current,
    );

    expect(update.hasText, isFalse);
    expect(update.operation.error?.kind, UiMessageKind.profileTextRequired);
    expect(update.operation.notice, isNull);
    expect(update.nextTabIndex, configTabIndex);
  });
}

const _lease = ProfileContentLeaseView(
  opaqueToken: 'lease-token',
  descriptor: ProfileContentDescriptorView(
    contentSizeBytes: 9,
    contentSha256:
        'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
  ),
  createdUnixMs: 1735689600000,
  expiresUnixMs: 1735689900000,
);

ProfileView _profile({required String sourceName}) {
  return ProfileView.fromJson({
    'id': 'profile-a',
    'source_name': sourceName,
    'config_hash': 'hash-a',
  });
}

ProfileSummaryView _summary(String sourceName) => ProfileSummaryView(
      id: 'profile-a',
      sourceName: sourceName,
      engine: 'mihomo',
      configHash: 'hash-a',
      importedAt: 1,
      updatedAt: 1,
      contentSizeBytes: 9,
      contentSha256:
          'sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
      nodeCount: 0,
      proxyGroupCount: 0,
      ruleCount: 0,
      warningCount: 0,
      active: true,
    );
