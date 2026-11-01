import 'dart:typed_data';

import 'models.dart';
import 'control_v1_errors.dart';
import 'subscription_url_prefill.dart';

class ProfileRevisionView {
  const ProfileRevisionView(
      {required this.id,
      required this.sourceName,
      required this.contentSha256,
      required this.savedAt,
      required this.nodeCount,
      required this.ruleCount});
  final String id;
  final String sourceName;
  final String contentSha256;
  final int savedAt;
  final int nodeCount;
  final int ruleCount;
}

typedef SubscriptionQuotaView = ({
  int? remaining,
  int? total,
  DateTime? expires,
  DateTime captured,
});

abstract interface class SubscriptionQuotaClientPort {
  Future<void> clearQuota(String profile, String source);
}

class ProfileSubscriptionView {
  const ProfileSubscriptionView(
      {required this.url,
      required this.displayUrl,
      required this.urlSha256,
      required this.lastAppliedAt,
      this.sourceId = '',
      this.quota,
      this.trustedLanHttps = false});
  final String url;
  final String displayUrl;
  final String urlSha256;
  final int lastAppliedAt;
  final String sourceId;
  final bool trustedLanHttps;
  final SubscriptionQuotaView? quota;
}

enum SubscriptionCheckStatusView {
  notChecked,
  unchanged,
  updateAvailable,
  failed
}

typedef ProfileSubscriptionSource = ({
  String profileId,
  String urlSha256,
  String sourceId,
});

typedef ProfileSubscriptionReview = ({
  ProfileSubscriptionSource source,
  bool requireAvailableUpdate,
});

class ProfileSubscriptionCheckSettingsView {
  const ProfileSubscriptionCheckSettingsView({
    required this.profileId,
    required this.urlSha256,
    required this.sourceId,
    required this.enabled,
    required this.lastCheckedUnixMs,
    required this.status,
  });

  final String profileId;
  final String urlSha256;
  final String sourceId;
  final bool enabled;
  final int lastCheckedUnixMs;
  final SubscriptionCheckStatusView status;

  bool get hasAvailableUpdate =>
      enabled &&
      lastCheckedUnixMs > 0 &&
      status == SubscriptionCheckStatusView.updateAvailable;

  ProfileSubscriptionSource get source =>
      (profileId: profileId, urlSha256: urlSha256, sourceId: sourceId);
}

/// Optional Android Host settings. A null read means the Host lacks this operation.
abstract interface class ProfileSubscriptionCheckClientPort {
  Future<ProfileSubscriptionCheckSettingsView?> subscriptionCheckSettings(
    String profileId,
    String urlSha256,
    String sourceId, {
    bool? enabled,
  });
}

class ProfileLifecycleView {
  ProfileLifecycleView(
      {required this.profileId,
      required this.configurationRevision,
      required Iterable<ProfileRevisionView> revisions,
      this.repairStateRevision = '',
      this.subscription})
      : revisions = List.unmodifiable(revisions);
  final String profileId;
  final String configurationRevision;
  final String repairStateRevision;
  final List<ProfileRevisionView> revisions;
  final ProfileSubscriptionView? subscription;

  ProfileSubscriptionSource? get httpsSubscriptionSource {
    final value = subscription;
    if (value == null ||
        value.sourceId.isEmpty ||
        value.urlSha256.isEmpty ||
        subscriptionPrefillUri(value.url)?.scheme != 'https') {
      return null;
    }
    return (
      profileId: profileId,
      urlSha256: value.urlSha256,
      sourceId: value.sourceId
    );
  }
}

enum ProfileUpdateKindView { yaml, backup, revision }

/// Immutable command retained unchanged from preview through confirmation.
class ProfileUpdateView {
  const ProfileUpdateView(
      {this.profileId,
      this.configurationRevision = '',
      this.repairStateRevision = '',
      required this.kind,
      this.sourceName = '',
      this.contentLease,
      this.revisionId = '',
      this.newSubscriptionUrl = '',
      this.newSubscriptionTrustedLanHttps = false,
      this.expectedSubscriptionSourceId = '',
      this.subscriptionUrlSha256 = ''});
  final String? profileId;
  final String configurationRevision;
  final String repairStateRevision;
  final ProfileUpdateKindView kind;
  final String sourceName;
  final ProfileContentLeaseView? contentLease;
  final String revisionId;
  final String subscriptionUrlSha256;
  final String newSubscriptionUrl;
  final bool newSubscriptionTrustedLanHttps;
  final String expectedSubscriptionSourceId;
}

/// Bounded Core projection; excludes YAML, credentials, rule targets and app IDs.
class ProfileUpdateSettingsSummaryView {
  const ProfileUpdateSettingsSummaryView({
    required this.routingPolicy,
    required this.overlayRuleCount,
    required this.appScopeMode,
    required this.appScopePackageCount,
  });

  final RoutingPolicyBundleView routingPolicy;
  final int overlayRuleCount;
  final String appScopeMode;
  final int appScopePackageCount;
}

class ProfileUpdatePreviewView {
  ProfileUpdatePreviewView(
      {required this.profile,
      required this.configurationRevision,
      required this.preservesUserConfiguration,
      required this.restoredRuleCount,
      this.currentSettings,
      this.candidateSettings,
      this.overlayRulesChanged,
      this.appScopeSelectionChanged,
      this.repairStateRevision = '',
      this.restoredRepairInputCount = 0,
      required Iterable<String> warnings})
      : warnings = List.unmodifiable(warnings);
  final ProfileView profile;
  final String configurationRevision;
  final bool preservesUserConfiguration;
  final int restoredRuleCount;
  final ProfileUpdateSettingsSummaryView? currentSettings;
  final ProfileUpdateSettingsSummaryView? candidateSettings;
  final bool? overlayRulesChanged;
  final bool? appScopeSelectionChanged;
  final String repairStateRevision;
  final int restoredRepairInputCount;
  final List<String> warnings;
}

class AppVpnScopeView {
  AppVpnScopeView(
      {required this.mode,
      required Iterable<String> packages,
      this.configurationRevision = ''})
      : packages = List.unmodifiable(packages);
  static const maxPackages = 512;
  final String mode;
  final List<String> packages;
  final String configurationRevision;
}

class InstalledAppView {
  const InstalledAppView({
    required this.packageName,
    required this.label,
    this.isSystem,
  });
  final String packageName;
  final String label;
  final bool? isSystem;
}

class RuleDraftDocumentView {
  RuleDraftDocumentView(
      {required this.profileId,
      required this.ruleId,
      required this.writeId,
      required this.updatedAtMs,
      required List<int> json})
      : json = Uint8List.fromList(json).asUnmodifiableView();
  final String profileId;
  final String ruleId;
  final String writeId;
  final int updatedAtMs;
  final Uint8List json;
}

class RuleDraftMetadataView {
  const RuleDraftMetadataView(
      {required this.profileId,
      required this.ruleId,
      required this.writeId,
      required this.updatedAtMs,
      required this.contentSizeBytes,
      required this.contentSha256});
  final String profileId, ruleId, writeId, contentSha256;
  final int updatedAtMs, contentSizeBytes;
}

abstract interface class DailyUseClientPort {
  Future<ProfileLifecycleView> profileLifecycle(String profileId);
  Future<Uint8List> profileBackup(
      String profileId, String configurationRevision,
      {String revisionId = ''});
  Future<ProfileUpdatePreviewView> previewProfileUpdate(
      ProfileUpdateView update);
  Future<RuntimeMutationCommit> applyProfileUpdate(ProfileUpdateView update,
      {NetPilotMutationHandle? resumeHandle});
  Future<RuntimeMutationCommit> updateSubscription(
      String profileId, String configurationRevision, String url,
      {bool trustedLanHttps = false, NetPilotMutationHandle? resumeHandle});
  Future<ProfileContentLeaseView> fetchSubscription(
      String url, String urlSha256,
      {bool trustedLanHttps = false});
  Future<AppVpnScopeView> appVpnScope(String profileId);
  Future<RuntimeMutationCommit> updateAppVpnScope(
      String profileId, AppVpnScopeView scope,
      {NetPilotMutationHandle? resumeHandle});
  Future<List<InstalledAppView>> installedApps();

  /// All local identities, without document bodies; maximum 256 entries.
  Future<List<RuleDraftMetadataView>> ruleDraftMetadata();
  Future<List<RuleDraftDocumentView>> readRuleDrafts(String profileId,
      {String? ruleId});
  Future<void> writeRuleDraft(
      RuleDraftDocumentView document, String expectedWriteId);
  Future<void> deleteRuleDraft(
      String profileId, String ruleId, String expectedWriteId);
}

abstract interface class DailyUseClientProvider {
  DailyUseClientPort? get dailyUse;
}
