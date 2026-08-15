import '../bridge/models.dart';

enum ProfileImportReadiness { ready, attention }

enum ProfileImportIssue {
  noProxyNodes,
  noProxyGroups,
  noStaticRules,
  compatibilityReview,
}

final class ProfileImportPresentation {
  ProfileImportPresentation({
    required this.readiness,
    required Iterable<ProfileImportIssue> issues,
    required this.compatibilityWarningCount,
    required this.technicalWarningCount,
  }) : issues = List<ProfileImportIssue>.unmodifiable(issues);

  final ProfileImportReadiness readiness;
  final List<ProfileImportIssue> issues;
  final int compatibilityWarningCount;
  final int technicalWarningCount;
}

ProfileImportPresentation profileImportPresentation(ProfileView profile) {
  final issues = <ProfileImportIssue>[];
  if (profile.nodes.isEmpty) {
    issues.add(ProfileImportIssue.noProxyNodes);
  }
  if (profile.proxyGroups.isEmpty) {
    issues.add(ProfileImportIssue.noProxyGroups);
  }
  if (profile.rules.isEmpty) {
    issues.add(ProfileImportIssue.noStaticRules);
  }

  final structuralWarningCount = issues.length;
  final compatibilityWarningCount =
      profile.warnings.length > structuralWarningCount
          ? profile.warnings.length - structuralWarningCount
          : 0;
  if (compatibilityWarningCount > 0) {
    issues.add(ProfileImportIssue.compatibilityReview);
  }
  return ProfileImportPresentation(
    readiness: issues.isEmpty && profile.warnings.isEmpty
        ? ProfileImportReadiness.ready
        : ProfileImportReadiness.attention,
    issues: issues,
    compatibilityWarningCount: compatibilityWarningCount,
    technicalWarningCount: profile.warnings.length,
  );
}
