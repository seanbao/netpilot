import 'dart:collection';

import '../json_helpers.dart';

import 'runtime_models.dart';
import 'state_version_models.dart';

class ProfileView {
  ProfileView({
    required this.id,
    required this.sourceName,
    required this.configHash,
    required this.engine,
    required List<NodeView> nodes,
    required List<ProxyGroupView> proxyGroups,
    required List<RouteRuleView> rules,
    required List<String> warnings,
    this.contentSizeBytes = 0,
    this.contentSha256 = '',
  })  : nodes = UnmodifiableListView<NodeView>(
          List<NodeView>.of(nodes, growable: false),
        ),
        proxyGroups = UnmodifiableListView<ProxyGroupView>(
          List<ProxyGroupView>.of(proxyGroups, growable: false),
        ),
        rules = UnmodifiableListView<RouteRuleView>(
          List<RouteRuleView>.of(rules, growable: false),
        ),
        warnings = UnmodifiableListView<String>(
          List<String>.of(warnings, growable: false),
        );

  final String id;
  final String sourceName;
  final String configHash;
  final String engine;
  final List<NodeView> nodes;
  final List<ProxyGroupView> proxyGroups;
  final List<RouteRuleView> rules;
  final List<String> warnings;
  final int contentSizeBytes;
  final String contentSha256;

  factory ProfileView.fromJson(Map<String, dynamic> json) {
    return ProfileView(
      id: json['id'] as String? ?? '',
      sourceName: json['source_name'] as String? ?? 'inline',
      configHash: json['config_hash'] as String? ?? '',
      engine: json['engine'] as String? ?? '',
      nodes: jsonMapList(json['nodes']).map(NodeView.fromJson).toList(),
      proxyGroups: jsonMapList(
        json['proxy_groups'],
      ).map(ProxyGroupView.fromJson).toList(),
      rules: jsonMapList(json['rules']).map(RouteRuleView.fromJson).toList(),
      warnings: jsonStringList(json['warnings']),
      contentSizeBytes: jsonInt(json['content_size_bytes']),
      contentSha256: json['content_sha256'] as String? ?? '',
    );
  }
}

class ProfileSummaryView {
  ProfileSummaryView({
    required this.id,
    required this.sourceName,
    required this.engine,
    required this.configHash,
    required this.importedAt,
    required this.updatedAt,
    required this.contentSizeBytes,
    required this.contentSha256,
    required this.nodeCount,
    required this.proxyGroupCount,
    required this.ruleCount,
    required this.warningCount,
    required this.active,
  });

  final String id;
  final String sourceName;
  final String engine;
  final String configHash;
  final int importedAt;
  final int updatedAt;
  final int contentSizeBytes;
  final String contentSha256;
  final int nodeCount;
  final int proxyGroupCount;
  final int ruleCount;
  final int warningCount;
  final bool active;

  factory ProfileSummaryView.fromJson(Map<String, dynamic> json) {
    return ProfileSummaryView(
      id: json['id'] as String? ?? '',
      sourceName: json['source_name'] as String? ?? '',
      engine: json['engine'] as String? ?? '',
      configHash: json['config_hash'] as String? ?? '',
      importedAt: jsonInt(json['imported_at'] ?? json['imported_unix_seconds']),
      updatedAt: jsonInt(json['updated_at'] ?? json['updated_unix_seconds']),
      contentSizeBytes: jsonInt(json['content_size_bytes']),
      contentSha256: json['content_sha256'] as String? ?? '',
      nodeCount: jsonInt(json['node_count']),
      proxyGroupCount: jsonInt(json['proxy_group_count']),
      ruleCount: jsonInt(json['rule_count']),
      warningCount: jsonInt(json['warning_count']),
      active: json['active'] as bool? ?? false,
    );
  }

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is ProfileSummaryView &&
          id == other.id &&
          sourceName == other.sourceName &&
          engine == other.engine &&
          configHash == other.configHash &&
          importedAt == other.importedAt &&
          updatedAt == other.updatedAt &&
          contentSizeBytes == other.contentSizeBytes &&
          contentSha256 == other.contentSha256 &&
          nodeCount == other.nodeCount &&
          proxyGroupCount == other.proxyGroupCount &&
          ruleCount == other.ruleCount &&
          warningCount == other.warningCount &&
          active == other.active;

  @override
  int get hashCode => Object.hash(
        id,
        sourceName,
        engine,
        configHash,
        importedAt,
        updatedAt,
        contentSizeBytes,
        contentSha256,
        nodeCount,
        proxyGroupCount,
        ruleCount,
        warningCount,
        active,
      );
}

/// Exact OP105 catalogue snapshot authorizing one rename/delete mutation.
final class ProfileCatalogMutationOwnerView {
  factory ProfileCatalogMutationOwnerView({
    required CoreStateVersionView catalogStateVersion,
    required String catalogActiveProfileId,
    required ProfileSummaryView summary,
  }) {
    if (catalogActiveProfileId.isEmpty ||
        summary.id.isEmpty ||
        summary.active != (summary.id == catalogActiveProfileId)) {
      throw const FormatException(
        'profile catalog mutation owner is inconsistent',
      );
    }
    return ProfileCatalogMutationOwnerView._(
      catalogStateVersion,
      catalogActiveProfileId,
      summary,
    );
  }

  const ProfileCatalogMutationOwnerView._(
    this.catalogStateVersion,
    this.catalogActiveProfileId,
    this.summary,
  );

  final CoreStateVersionView catalogStateVersion;
  final String catalogActiveProfileId;
  final ProfileSummaryView summary;

  @override
  bool operator ==(Object other) =>
      identical(this, other) ||
      other is ProfileCatalogMutationOwnerView &&
          catalogStateVersion == other.catalogStateVersion &&
          catalogActiveProfileId == other.catalogActiveProfileId &&
          summary == other.summary;

  @override
  int get hashCode => Object.hash(
        catalogStateVersion,
        catalogActiveProfileId,
        summary,
      );
}

class ProfileContentView {
  const ProfileContentView({
    required this.profileId,
    required this.contentSha256,
    required this.contentSizeBytes,
    required this.content,
    required this.stateVersion,
  });

  final String profileId;
  final String contentSha256;
  final int contentSizeBytes;
  final String content;
  final CoreStateVersionView stateVersion;

  factory ProfileContentView.fromJson(Map<String, dynamic> json) {
    return ProfileContentView(
      profileId: json['profile_id'] as String? ?? '',
      contentSha256: json['content_sha256'] as String? ?? '',
      contentSizeBytes: jsonInt(json['content_size_bytes']),
      content: json['content'] as String? ?? '',
      stateVersion: CoreStateVersionView.fromJson(json['state_version']),
    );
  }
}

class ProfileDetailView {
  const ProfileDetailView({
    required this.profile,
    required this.updatedAt,
    required this.stateVersion,
  });

  final ProfileView profile;
  final int updatedAt;
  final CoreStateVersionView stateVersion;

  factory ProfileDetailView.fromJson(Map<String, dynamic> json) {
    return ProfileDetailView(
      profile: ProfileView.fromJson(
        (json['profile'] as Map?)?.cast<String, dynamic>() ?? const {},
      ),
      updatedAt: jsonInt(json['updated_unix_seconds']),
      stateVersion: CoreStateVersionView.fromJson(json['state_version']),
    );
  }
}

class ProfileListView {
  ProfileListView({
    required this.activeProfileId,
    required List<ProfileSummaryView> profiles,
    required this.stateVersion,
  }) : profiles = UnmodifiableListView<ProfileSummaryView>(
          List<ProfileSummaryView>.of(profiles, growable: false),
        );

  final String activeProfileId;
  final List<ProfileSummaryView> profiles;
  final CoreStateVersionView stateVersion;

  ProfileSummaryView? get activeSummary {
    if (activeProfileId.isNotEmpty) {
      for (final summary in profiles) {
        if (summary.id == activeProfileId) {
          return summary;
        }
      }
      return null;
    }
    for (final summary in profiles) {
      if (summary.active) {
        return summary;
      }
    }
    return null;
  }

  factory ProfileListView.fromJson(Map<String, dynamic> json) {
    return ProfileListView(
      activeProfileId: json['active_profile_id'] as String? ?? '',
      profiles: jsonMapList(
        json['profiles'],
      ).map(ProfileSummaryView.fromJson).toList(),
      stateVersion: CoreStateVersionView.fromJson(json['state_version']),
    );
  }
}

/// One OP105 response page.
///
/// A page deliberately exposes no [ProfileListView.activeSummary]-style
/// conclusion: the globally active summary may be present on a later page.
final class ProfileCatalogPageView {
  ProfileCatalogPageView({
    required this.activeProfileId,
    required List<ProfileSummaryView> profiles,
    required this.nextPageToken,
    required this.stateVersion,
  }) : profiles = UnmodifiableListView<ProfileSummaryView>(
          List<ProfileSummaryView>.of(profiles, growable: false),
        );

  final String activeProfileId;
  final List<ProfileSummaryView> profiles;
  final String nextPageToken;
  final CoreStateVersionView stateVersion;
}

class ProfileContentDescriptorView {
  const ProfileContentDescriptorView({
    required this.contentSizeBytes,
    required this.contentSha256,
  });

  final int contentSizeBytes;
  final String contentSha256;
}

class ProfileContentLeaseView {
  const ProfileContentLeaseView({
    required this.opaqueToken,
    required this.descriptor,
    required this.createdUnixMs,
    required this.expiresUnixMs,
  });

  final String opaqueToken;
  final ProfileContentDescriptorView descriptor;
  final int createdUnixMs;
  final int expiresUnixMs;
}

class ProfileArtifactPreviewView {
  const ProfileArtifactPreviewView({
    required this.contentDescriptor,
    required this.baseProfileId,
    required this.sourceStateVersion,
    required this.validUntilUnixSeconds,
    required this.result,
    this.routingPolicyImpact,
  });

  final ProfileContentDescriptorView contentDescriptor;
  final String? baseProfileId;
  final CoreStateVersionView sourceStateVersion;
  final int validUntilUnixSeconds;
  final CompileResultView result;
  final RoutingPolicyImpactView? routingPolicyImpact;
}

class PickedProfileView {
  const PickedProfileView({
    required this.sourceName,
    required this.contentLease,
  });

  final String sourceName;
  final ProfileContentLeaseView contentLease;
}

class UiPreferencesView {
  const UiPreferencesView({
    required this.language,
    required this.smartRouting,
    required this.generation,
    this.quickSettingsHintAcknowledged = false,
    this.startupSelfTestDisabled = false,
    this.profileIntroductionSha256 = '',
  });

  final String language;
  final bool smartRouting;
  final int generation;
  final bool quickSettingsHintAcknowledged;
  final bool startupSelfTestDisabled;
  final String profileIntroductionSha256;
}

final _profileIntroductionSha256Pattern = RegExp(r'^[0-9a-f]{64}$');

bool validProfileIntroductionSha256(String value) =>
    value.isEmpty ||
    value.length == 64 && _profileIntroductionSha256Pattern.hasMatch(value);

class NotificationPermissionView {
  NotificationPermissionView({
    required this.granted,
    required this.required,
    required this.requested,
  });

  final bool granted;
  final bool required;
  final bool requested;

  factory NotificationPermissionView.fromJson(Map<String, dynamic> json) {
    return NotificationPermissionView(
      granted: json['granted'] as bool? ?? true,
      required: json['required'] as bool? ?? false,
      requested: json['requested'] as bool? ?? false,
    );
  }
}

class ExportDiagnosticsResultView {
  const ExportDiagnosticsResultView({
    required this.exported,
    required this.fileName,
    required this.uri,
  });

  final bool exported;
  final String fileName;
  final String uri;
}
