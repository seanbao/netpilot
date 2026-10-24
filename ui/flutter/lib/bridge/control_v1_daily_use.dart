import 'dart:convert';
import 'dart:typed_data';

import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'gen/netpilot/v1/common.pb.dart' as common;
import 'gen/netpilot/v1/control.pb.dart' as control;
import 'gen/netpilot/v1/read_models.pb.dart' as pb;
import 'control_v1_adapters.dart';
import 'control_v1_errors.dart';
import 'control_v1_profile_file_adapter.dart';
import 'daily_use_models.dart';
import 'models.dart';

typedef DailyUseExecute = Future<control.ExecuteResponse> Function(
  common.Operation operation,
  control.ExecuteRequest request,
  control.ExecuteResponse_Result result, {
  bool mutation,
  Duration? timeout,
  NetPilotMutationHandle? resumeHandle,
  ProfileContentLeaseView? profileContentLease,
  void Function(control.ExecuteResponse response)? validateMutationResult,
});

/// One operation family uses the existing negotiated, bounded transport and
/// durable mutation recovery.
class ControlV1DailyUseClient
    implements
        DailyUseClientPort,
        ProfileSubscriptionCheckClientPort,
        SubscriptionQuotaClientPort {
  ControlV1DailyUseClient(this._execute,
      {int Function()? nowMs,
      this.readSubscriptionQuota,
      this.clearSubscriptionQuota,
      Future<Map<String, bool>> Function()? readInstalledAppKinds,
      Future<bool> Function(common.Operation)? supportsOperation})
      : _supportsOperation = supportsOperation,
        _readInstalledAppKinds = readInstalledAppKinds,
        _nowMs = nowMs ?? (() => DateTime.now().millisecondsSinceEpoch);
  final DailyUseExecute _execute;
  final Future<void> Function(String, String)? clearSubscriptionQuota;

  @override
  Future<void> clearQuota(String profile, String source) async {
    await clearSubscriptionQuota?.call(profile, source);
  }

  final Future<SubscriptionQuotaView?> Function(String, String)?
      readSubscriptionQuota;
  final int Function() _nowMs;
  final Future<bool> Function(common.Operation)? _supportsOperation;
  final Future<Map<String, bool>> Function()? _readInstalledAppKinds;
  static const maxBackupBytes = 4 * 1024 * 1024;
  static final _package =
      RegExp(r'^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)+$');
  static final _revision = RegExp(r'^sha256:[0-9a-f]{64}$');

  @override
  Future<ProfileLifecycleView> profileLifecycle(String profileId) async {
    final result = (await _execute(
            common.Operation.OPERATION_GET_PROFILE_LIFECYCLE,
            control.ExecuteRequest(
                getProfileLifecycle:
                    pb.GetProfileLifecycleRequest(profileId: profileId)),
            control.ExecuteResponse_Result.getProfileLifecycle))
        .getProfileLifecycle;
    if (result.profileId != profileId ||
        !_revision.hasMatch(result.repairStateRevision) ||
        !_revision.hasMatch(result.configurationRevision) ||
        (result.subscription.trustedLanHttps &&
            !_revision.hasMatch(result.subscription.sourceId)) ||
        result.revisions.length > 5) {
      throw const FormatException('configuration lifecycle owner is invalid');
    }
    return ProfileLifecycleView(
        repairStateRevision: result.repairStateRevision,
        profileId: profileId,
        configurationRevision: result.configurationRevision,
        revisions: result.revisions.map((value) => ProfileRevisionView(
            id: value.revisionId,
            sourceName: value.sourceName,
            contentSha256: value.contentSha256,
            savedAt: value.savedUnixSeconds.toInt(),
            nodeCount: value.nodeCount,
            ruleCount: value.ruleCount)),
        subscription:
            !result.hasSubscription() || result.subscription.url.isEmpty
                ? null
                : ProfileSubscriptionView(
                    url: result.subscription.url,
                    displayUrl: result.subscription.displayUrl,
                    urlSha256: result.subscription.urlSha256,
                    sourceId: result.subscription.sourceId,
                    quota: result.subscription.sourceId.isEmpty
                        ? null
                        : await readSubscriptionQuota?.call(
                            profileId, result.subscription.sourceId),
                    trustedLanHttps: result.subscription.trustedLanHttps,
                    lastAppliedAt:
                        result.subscription.lastAppliedUnixSeconds.toInt()));
  }

  @override
  Future<Uint8List> profileBackup(
      String profileId, String configurationRevision,
      {String revisionId = ''}) async {
    if (!_revision.hasMatch(configurationRevision)) {
      throw const FormatException(
          'configuration backup requires an exact revision');
    }
    final output = BytesBuilder(copy: false);
    String? digest;
    int? total;
    for (var page = 0; page < 87; page++) {
      final response = (await _execute(
              common.Operation.OPERATION_GET_PROFILE_REVISION,
              control.ExecuteRequest(
                  getProfileRevision: pb.GetProfileRevisionRequest(
                      profileId: profileId,
                      revisionId: revisionId,
                      expectedConfigurationRevision: configurationRevision,
                      offsetBytes: Int64(output.length),
                      maxChunkBytes: 48 * 1024)),
              control.ExecuteResponse_Result.getProfileRevision))
          .getProfileRevision;
      final descriptor = response.backupDescriptor;
      final size = descriptor.contentSizeBytes.toInt();
      if (!response.hasBackupDescriptor() ||
          size <= 0 ||
          size > maxBackupBytes ||
          !_revision.hasMatch(descriptor.contentSha256) ||
          response.offsetBytes.toInt() != output.length ||
          response.chunk.isEmpty ||
          response.chunk.length > 48 * 1024 ||
          output.length + response.chunk.length > size ||
          (digest != null &&
              (digest != descriptor.contentSha256 || total != size))) {
        throw const FormatException(
            'configuration backup chunk is inconsistent');
      }
      digest = descriptor.contentSha256;
      total = size;
      output.add(response.chunk);
      if (response.complete) {
        final bytes = output.takeBytes();
        if (bytes.length != size ||
            'sha256:${sha256.convert(bytes)}' != digest) {
          throw const FormatException(
              'configuration backup integrity check failed');
        }
        utf8.decode(bytes); // Reject malformed UTF-8 before handing to the UI.
        return bytes;
      }
    }
    throw const FormatException(
        'configuration backup exceeded its chunk budget');
  }

  pb.ProfileUpdateCommand _update(ProfileUpdateView update) =>
      pb.ProfileUpdateCommand(
          expectedRepairStateRevision: update.repairStateRevision.isEmpty
              ? null
              : update.repairStateRevision,
          profileId: update.profileId,
          expectedConfigurationRevision: update.configurationRevision.isEmpty
              ? null
              : update.configurationRevision,
          kind: switch (update.kind) {
            ProfileUpdateKindView.yaml =>
              pb.ProfileUpdateKind.PROFILE_UPDATE_KIND_YAML,
            ProfileUpdateKindView.backup =>
              pb.ProfileUpdateKind.PROFILE_UPDATE_KIND_BACKUP,
            ProfileUpdateKindView.revision =>
              pb.ProfileUpdateKind.PROFILE_UPDATE_KIND_REVISION,
          },
          sourceName: update.sourceName.isEmpty ? null : update.sourceName,
          contentDescriptor: update.contentLease == null
              ? null
              : pb.ProfileContentDescriptor(
                  contentSizeBytes:
                      Int64(update.contentLease!.descriptor.contentSizeBytes),
                  contentSha256: update.contentLease!.descriptor.contentSha256),
          revisionId: update.revisionId.isEmpty ? null : update.revisionId,
          newSubscriptionUrl: update.newSubscriptionUrl.isEmpty
              ? null
              : update.newSubscriptionUrl,
          newSubscriptionTrustedLanHttps:
              update.newSubscriptionTrustedLanHttps ? true : null,
          expectedSubscriptionSourceId:
              update.expectedSubscriptionSourceId.isEmpty
                  ? null
                  : update.expectedSubscriptionSourceId,
          subscriptionUrlSha256: update.subscriptionUrlSha256.isEmpty
              ? null
              : update.subscriptionUrlSha256);

  @override
  Future<ProfileUpdatePreviewView> previewProfileUpdate(
    ProfileUpdateView update,
  ) async {
    final response = (await _execute(
      common.Operation.OPERATION_PREVIEW_PROFILE_UPDATE,
      control.ExecuteRequest(
        previewProfileUpdate: pb.PreviewProfileUpdateRequest(
          command: _update(update),
        ),
      ),
      control.ExecuteResponse_Result.previewProfileUpdate,
      profileContentLease: update.contentLease,
    ))
        .previewProfileUpdate;
    if (!response.hasProfile() ||
        (update.profileId != null && response.profile.id != update.profileId) ||
        response.preservesUserConfiguration !=
            (update.kind == ProfileUpdateKindView.yaml &&
                update.profileId != null) ||
        response.expectedRepairStateRevision != update.repairStateRevision ||
        response.restoredRepairInputCount > 256 ||
        (update.kind == ProfileUpdateKindView.yaml &&
            response.restoredRepairInputCount != 0) ||
        response.expectedConfigurationRevision !=
            update.configurationRevision) {
      throw const FormatException(
        'configuration preview owner is inconsistent',
      );
    }
    if (!response.hasCandidateSettings() ||
        response.hasCurrentSettings() != (update.profileId != null) ||
        !response.hasOverlayRulesChanged() ||
        !response.hasAppScopeSelectionChanged() ||
        (update.profileId == null &&
            (response.overlayRulesChanged ||
                response.appScopeSelectionChanged))) {
      throw const FormatException(
        'configuration preview omitted settings review',
      );
    }
    final current = response.hasCurrentSettings()
        ? _settingsSummary(response.currentSettings, update.profileId!)
        : null;
    final candidate = _settingsSummary(
      response.candidateSettings,
      response.profile.id,
    );
    if (candidate.overlayRuleCount != response.restoredRuleCount ||
        candidate.routingPolicy.resolvedProfileContentSha256 !=
            response.profile.contentSha256) {
      throw const FormatException(
        'configuration preview settings are inconsistent',
      );
    }
    if (current != null &&
        ((current.overlayRuleCount != candidate.overlayRuleCount &&
                !response.overlayRulesChanged) ||
            ((current.appScopeMode != candidate.appScopeMode ||
                    current.appScopePackageCount !=
                        candidate.appScopePackageCount) &&
                !response.appScopeSelectionChanged))) {
      throw const FormatException(
        'configuration preview change markers are inconsistent',
      );
    }
    return ProfileUpdatePreviewView(
      currentSettings: current,
      candidateSettings: candidate,
      overlayRulesChanged: response.overlayRulesChanged,
      appScopeSelectionChanged: response.appScopeSelectionChanged,
      repairStateRevision: response.expectedRepairStateRevision,
      restoredRepairInputCount: response.restoredRepairInputCount,
      profile: controlV1ProfileView(response.profile),
      configurationRevision: response.expectedConfigurationRevision,
      preservesUserConfiguration: response.preservesUserConfiguration,
      restoredRuleCount: response.restoredRuleCount,
      warnings: response.warnings,
    );
  }

  ProfileUpdateSettingsSummaryView _settingsSummary(
    pb.ProfileUpdateSettingsSummary value,
    String profileId,
  ) {
    final count = value.appScopePackageCount;
    final policy = value.routingPolicy;
    if (!value.hasRoutingPolicy() ||
        !policy.hasRuntimePolicy() ||
        !policy.runtimePolicy.hasEnabled() ||
        (policy.mode == pb.RoutingPolicyMode.ROUTING_POLICY_MODE_BUILT_IN &&
            !policy.hasBuiltIn()) ||
        (policy.mode == pb.RoutingPolicyMode.ROUTING_POLICY_MODE_CUSTOM &&
            policy.hasBuiltIn()) ||
        count > 512 ||
        (value.appScopeMode == pb.AppVpnScopeMode.APP_VPN_SCOPE_MODE_ALL &&
            count != 0) ||
        (value.appScopeMode == pb.AppVpnScopeMode.APP_VPN_SCOPE_MODE_INCLUDE &&
            count == 0)) {
      throw const FormatException('configuration preview settings are invalid');
    }
    final mode = switch (value.appScopeMode) {
      pb.AppVpnScopeMode.APP_VPN_SCOPE_MODE_ALL => 'all',
      pb.AppVpnScopeMode.APP_VPN_SCOPE_MODE_INCLUDE => 'include',
      pb.AppVpnScopeMode.APP_VPN_SCOPE_MODE_EXCLUDE => 'exclude',
      _ => throw const FormatException(
          'configuration preview scope is invalid',
        ),
    };
    return ProfileUpdateSettingsSummaryView(
      routingPolicy: controlV1RoutingPolicyBundleView(
        value.routingPolicy,
        profileId,
      ),
      overlayRuleCount: value.overlayRuleCount,
      appScopeMode: mode,
      appScopePackageCount: count,
    );
  }

  @override
  Future<RuntimeMutationCommit> applyProfileUpdate(ProfileUpdateView update,
      {NetPilotMutationHandle? resumeHandle}) async {
    final response = await _execute(
        common.Operation.OPERATION_APPLY_PROFILE_UPDATE,
        control.ExecuteRequest(
            applyProfileUpdate:
                pb.ApplyProfileUpdateRequest(command: _update(update))),
        control.ExecuteResponse_Result.applyProfileUpdate,
        mutation: true,
        resumeHandle: resumeHandle,
        profileContentLease: resumeHandle == null ? update.contentLease : null,
        validateMutationResult: (response) {
      _commit(response.applyProfileUpdate, update.profileId);
    });
    return _commit(response.applyProfileUpdate, update.profileId);
  }

  @override
  Future<RuntimeMutationCommit> updateSubscription(
      String profileId, String configurationRevision, String url,
      {bool trustedLanHttps = false,
      NetPilotMutationHandle? resumeHandle}) async {
    final response = await _execute(
        common.Operation.OPERATION_UPDATE_PROFILE_SUBSCRIPTION,
        control.ExecuteRequest(
            updateProfileSubscription: pb.UpdateProfileSubscriptionRequest(
                profileId: profileId,
                expectedConfigurationRevision: configurationRevision,
                url: url,
                trustedLanHttps: trustedLanHttps ? true : null)),
        control.ExecuteResponse_Result.updateProfileSubscription,
        mutation: true,
        resumeHandle: resumeHandle, validateMutationResult: (response) {
      _commit(response.updateProfileSubscription, profileId);
    });
    return _commit(response.updateProfileSubscription, profileId);
  }

  @override
  Future<ProfileContentLeaseView> fetchSubscription(
      String url, String urlSha256,
      {bool trustedLanHttps = false}) async {
    final response = (await _execute(
            common.Operation.OPERATION_FETCH_PROFILE_SUBSCRIPTION,
            control.ExecuteRequest(
                fetchProfileSubscription: pb.FetchProfileSubscriptionRequest(
                    url: url,
                    expectedUrlSha256: urlSha256,
                    trustedLanHttps: trustedLanHttps ? true : null)),
            control.ExecuteResponse_Result.fetchProfileSubscription,
            timeout: const Duration(seconds: 25)))
        .fetchProfileSubscription;
    if (response.sourceUrlSha256 != urlSha256 || !response.hasLease()) {
      throw const FormatException('subscription download owner is invalid');
    }
    return controlV1ProfileContentLease(response.lease,
        nowUnixMs: _nowMs(), maxContentBytes: controlV1ProfileContentMaxBytes);
  }

  @override
  Future<ProfileSubscriptionCheckSettingsView?> subscriptionCheckSettings(
    String profileId,
    String urlSha256,
    String sourceId, {
    bool? enabled,
  }) async {
    const operation =
        common.Operation.OPERATION_PROFILE_SUBSCRIPTION_CHECK_SETTINGS;
    final supported = _supportsOperation;
    if (supported != null && !await supported(operation)) return null;
    if (profileId.isEmpty ||
        profileId.length > 256 ||
        profileId != profileId.trim() ||
        !_revision.hasMatch(urlSha256) ||
        !_revision.hasMatch(sourceId)) {
      throw const FormatException('subscription check owner is invalid');
    }
    final result = (await _execute(
      operation,
      control.ExecuteRequest(
        profileSubscriptionCheckSettings:
            pb.ProfileSubscriptionCheckSettingsRequest(
          profileId: profileId,
          expectedUrlSha256: urlSha256,
          expectedSourceId: sourceId,
          enabled: enabled,
        ),
      ),
      control.ExecuteResponse_Result.profileSubscriptionCheckSettings,
    ))
        .profileSubscriptionCheckSettings;
    final status = switch (result.status) {
      pb.SubscriptionCheckStatus.SUBSCRIPTION_CHECK_STATUS_UNSPECIFIED =>
        SubscriptionCheckStatusView.notChecked,
      pb.SubscriptionCheckStatus.SUBSCRIPTION_CHECK_STATUS_UNCHANGED =>
        SubscriptionCheckStatusView.unchanged,
      pb.SubscriptionCheckStatus.SUBSCRIPTION_CHECK_STATUS_UPDATE_AVAILABLE =>
        SubscriptionCheckStatusView.updateAvailable,
      pb.SubscriptionCheckStatus.SUBSCRIPTION_CHECK_STATUS_CHECK_FAILED =>
        SubscriptionCheckStatusView.failed,
      _ => throw const FormatException('subscription check status is invalid'),
    };
    final checkedAt = result.lastCheckedUnixMs.toInt();
    if (result.profileId != profileId ||
        result.urlSha256 != urlSha256 ||
        result.sourceId != sourceId ||
        (enabled != null && result.enabled != enabled) ||
        checkedAt < 0 ||
        checkedAt > 8640000000000000 ||
        (checkedAt == 0) !=
            (status == SubscriptionCheckStatusView.notChecked) ||
        (!result.enabled && checkedAt != 0)) {
      throw const FormatException('subscription check result is inconsistent');
    }
    return ProfileSubscriptionCheckSettingsView(
      profileId: profileId,
      urlSha256: urlSha256,
      sourceId: sourceId,
      enabled: result.enabled,
      lastCheckedUnixMs: checkedAt,
      status: status,
    );
  }

  @override
  Future<AppVpnScopeView> appVpnScope(String profileId) async {
    final response = (await _execute(
            common.Operation.OPERATION_GET_APP_VPN_SCOPE,
            control.ExecuteRequest(
                getAppVpnScope: pb.GetAppVpnScopeRequest(profileId: profileId)),
            control.ExecuteResponse_Result.getAppVpnScope))
        .getAppVpnScope;
    if (response.profileId != profileId ||
        !_revision.hasMatch(response.configurationRevision) ||
        !response.hasScope() ||
        response.scope.packageNames.length > AppVpnScopeView.maxPackages ||
        response.scope.packageNames.toSet().length !=
            response.scope.packageNames.length ||
        response.scope.packageNames
            .any((name) => name.length > 255 || !_package.hasMatch(name)) ||
        (response.scope.mode == pb.AppVpnScopeMode.APP_VPN_SCOPE_MODE_ALL &&
            response.scope.packageNames.isNotEmpty) ||
        (response.scope.mode == pb.AppVpnScopeMode.APP_VPN_SCOPE_MODE_INCLUDE &&
            response.scope.packageNames.isEmpty)) {
      throw const FormatException('application VPN scope owner is invalid');
    }
    return AppVpnScopeView(
        mode: switch (response.scope.mode) {
          pb.AppVpnScopeMode.APP_VPN_SCOPE_MODE_ALL => 'all',
          pb.AppVpnScopeMode.APP_VPN_SCOPE_MODE_INCLUDE => 'include',
          pb.AppVpnScopeMode.APP_VPN_SCOPE_MODE_EXCLUDE => 'exclude',
          _ => throw const FormatException(
              'application VPN scope mode is invalid'),
        },
        packages: response.scope.packageNames,
        configurationRevision: response.configurationRevision);
  }

  @override
  Future<RuntimeMutationCommit> updateAppVpnScope(
      String profileId, AppVpnScopeView scope,
      {NetPilotMutationHandle? resumeHandle}) async {
    final mode = switch (scope.mode) {
      'all' => pb.AppVpnScopeMode.APP_VPN_SCOPE_MODE_ALL,
      'include' => pb.AppVpnScopeMode.APP_VPN_SCOPE_MODE_INCLUDE,
      'exclude' => pb.AppVpnScopeMode.APP_VPN_SCOPE_MODE_EXCLUDE,
      _ => throw const FormatException('application VPN scope mode is invalid'),
    };
    final response = await _execute(
        common.Operation.OPERATION_UPDATE_APP_VPN_SCOPE,
        control.ExecuteRequest(
            updateAppVpnScope: pb.UpdateAppVpnScopeRequest(
                profileId: profileId,
                expectedConfigurationRevision: scope.configurationRevision,
                scope:
                    pb.AppVpnScope(mode: mode, packageNames: scope.packages))),
        control.ExecuteResponse_Result.updateAppVpnScope,
        mutation: true,
        resumeHandle: resumeHandle, validateMutationResult: (response) {
      _commit(response.updateAppVpnScope, profileId);
    });
    return _commit(response.updateAppVpnScope, profileId);
  }

  @override
  Future<List<InstalledAppView>> installedApps() async {
    final response = (await _execute(
            common.Operation.OPERATION_LIST_INSTALLED_APPS,
            control.ExecuteRequest(
                listInstalledApps: pb.ListInstalledAppsRequest()),
            control.ExecuteResponse_Result.listInstalledApps))
        .listInstalledApps;
    if (response.apps.length > 512 ||
        response.apps.any((app) =>
            !_package.hasMatch(app.packageName) ||
            app.packageName.length > 255 ||
            app.label.trim().isEmpty ||
            app.label.length > 200) ||
        response.apps.map((app) => app.packageName).toSet().length !=
            response.apps.length) {
      throw const FormatException(
          'installed applications exceed the supported bounds');
    }
    var kinds = const <String, bool>{};
    try {
      kinds = await _readInstalledAppKinds?.call() ?? kinds;
    } catch (_) {
      // Classifications are best effort. The validated app inventory is enough
      // to edit the scope if Android cannot supply its flags.
    }
    return [
      for (final app in response.apps)
        InstalledAppView(
          packageName: app.packageName,
          label: app.label,
          isSystem: kinds[app.packageName],
        ),
    ];
  }

  static bool _draftIdentity(String value, {bool allowEmpty = false}) =>
      (allowEmpty || value.isNotEmpty) &&
      value.length <= 256 &&
      value == value.trim() &&
      !value.contains(RegExp(r'[\x00-\x1f\x7f-\x9f]'));

  @override
  Future<List<RuleDraftMetadataView>> ruleDraftMetadata() async {
    final response = (await _execute(
            common.Operation.OPERATION_READ_RULE_DRAFT,
            control.ExecuteRequest(
                readRuleDraft:
                    pb.ReadRuleDraftRequest(allProfilesMetadata: true)),
            control.ExecuteResponse_Result.readRuleDraft))
        .readRuleDraft;
    if (response.documents.isNotEmpty ||
        response.metadata.length > 256 ||
        response.metadata
                .map((doc) => (doc.profileId, doc.ruleId))
                .toSet()
                .length !=
            response.metadata.length) {
      throw const FormatException('invalid local draft catalog');
    }
    final counts = <String, int>{};
    return response.metadata.map((doc) {
      counts[doc.profileId] = (counts[doc.profileId] ?? 0) + 1;
      if (!_draftIdentity(doc.profileId) ||
          !_draftIdentity(doc.ruleId, allowEmpty: true) ||
          !_draftIdentity(doc.writeId) ||
          doc.updatedUnixMs <= Int64.ZERO ||
          doc.updatedUnixMs > Int64(8640000000000000) ||
          doc.contentSizeBytes < 1 ||
          doc.contentSizeBytes > 48 * 1024 ||
          !_revision.hasMatch(doc.contentSha256) ||
          counts[doc.profileId]! > 16) {
        throw const FormatException('invalid local draft metadata');
      }
      return RuleDraftMetadataView(
          profileId: doc.profileId,
          ruleId: doc.ruleId,
          writeId: doc.writeId,
          updatedAtMs: doc.updatedUnixMs.toInt(),
          contentSizeBytes: doc.contentSizeBytes,
          contentSha256: doc.contentSha256);
    }).toList(growable: false);
  }

  @override
  Future<List<RuleDraftDocumentView>> readRuleDrafts(String profileId,
      {String? ruleId}) async {
    final response = (await _execute(
            common.Operation.OPERATION_READ_RULE_DRAFT,
            control.ExecuteRequest(
                readRuleDraft: pb.ReadRuleDraftRequest(
                    profileId: profileId, ruleId: ruleId)),
            control.ExecuteResponse_Result.readRuleDraft))
        .readRuleDraft;
    if (response.metadata.isNotEmpty ||
        response.documents.length > 16 ||
        response.documents.map((doc) => doc.ruleId).toSet().length !=
            response.documents.length) {
      throw const FormatException('too many rule drafts');
    }
    return response.documents.map((doc) {
      if (doc.profileId != profileId ||
          (ruleId != null && doc.ruleId != ruleId) ||
          doc.json.isEmpty ||
          doc.json.length > 48 * 1024 ||
          doc.writeId.isEmpty ||
          doc.updatedUnixMs <= Int64.ZERO) {
        throw const FormatException('rule draft owner or size is invalid');
      }
      return RuleDraftDocumentView(
          profileId: doc.profileId,
          ruleId: doc.ruleId,
          writeId: doc.writeId,
          updatedAtMs: doc.updatedUnixMs.toInt(),
          json: doc.json);
    }).toList(growable: false);
  }

  @override
  Future<void> writeRuleDraft(
      RuleDraftDocumentView document, String expectedWriteId) async {
    final response = (await _execute(
            common.Operation.OPERATION_WRITE_RULE_DRAFT,
            control.ExecuteRequest(
                writeRuleDraft: pb.WriteRuleDraftRequest(
                    expectedWriteId: expectedWriteId,
                    document: pb.RuleDraftDocument(
                        profileId: document.profileId,
                        ruleId: document.ruleId,
                        writeId: document.writeId,
                        updatedUnixMs: Int64(document.updatedAtMs),
                        json: document.json))),
            control.ExecuteResponse_Result.writeRuleDraft))
        .writeRuleDraft
        .document;
    if (response.profileId != document.profileId ||
        response.ruleId != document.ruleId ||
        response.writeId != document.writeId ||
        response.updatedUnixMs.toInt() != document.updatedAtMs ||
        sha256.convert(response.json).toString() !=
            sha256.convert(document.json).toString()) {
      throw const FormatException('rule draft write receipt is inconsistent');
    }
  }

  @override
  Future<void> deleteRuleDraft(
      String profileId, String ruleId, String expectedWriteId) async {
    await _execute(
        common.Operation.OPERATION_DELETE_RULE_DRAFT,
        control.ExecuteRequest(
            deleteRuleDraft: pb.DeleteRuleDraftRequest(
                key: pb.RuleDraftKey(profileId: profileId, ruleId: ruleId),
                expectedWriteId: expectedWriteId)),
        control.ExecuteResponse_Result.deleteRuleDraft);
  }

  RuntimeMutationCommit _commit(
      pb.RuntimeMutationResponse response, String? profileId) {
    if (response.profileId.isEmpty ||
        (profileId != null && response.profileId != profileId) ||
        !response.hasMutation() ||
        !response.mutation.hasRef() ||
        response.mutation.state !=
            common.MutationState.MUTATION_STATE_COMMITTED ||
        !response.mutation.hasStateVersion()) {
      throw const FormatException(
          'configuration mutation omitted its committed receipt');
    }
    return RuntimeMutationCommit(
        profileId: response.profileId,
        handle: NetPilotMutationHandle(response.mutation.ref),
        stateVersion:
            controlV1StateVersionView(response.mutation.stateVersion));
  }
}
