import '../bridge/models.dart';

enum ProfileImportReadiness { ready, attention, androidVpnBlocked }

enum ProfileImportIssue {
  noProxyNodes,
  noProxyGroups,
  noStaticRules,
  dnsOutboundReference,
  compatibilityReview,
}

final class ProfileImportPresentation {
  ProfileImportPresentation({
    required this.readiness,
    required Iterable<ProfileImportIssue> issues,
    required this.compatibilityWarningCount,
    required Iterable<String> knownTechnicalWarnings,
    this.ownerRules,
    this.localDirectDefault = false,
    this.directMatchOnly = false,
  })  : issues = List<ProfileImportIssue>.unmodifiable(issues),
        knownTechnicalWarnings =
            List<String>.unmodifiable(knownTechnicalWarnings);

  final ProfileImportReadiness readiness;
  final List<ProfileImportIssue> issues;
  final int compatibilityWarningCount;
  final List<String> knownTechnicalWarnings;
  final ProfileOwnerRuleWarning? ownerRules;
  final bool localDirectDefault;
  final bool directMatchOnly;

  int get technicalWarningCount =>
      knownTechnicalWarnings.length + compatibilityWarningCount;
}

const _ownerRuleCapabilityWarning =
    'profile contains PROCESS/UID routing rules or referenced classical rules that Core cannot audit; tunnel startup requires Host connection-owner resolution';
const profileOwnerRuleLocationsWarningPrefix = 'owner-rule-locations-v1:';
const _ownerRuleLookupDisabled = 'owner-rule-process-lookup-disabled';
const _dnsReference = 'dns-outbound-reference';
const _localDirectDefault = 'NetPilot local direct default';
const _structuralWarnings = <String>{
  'no proxies found',
  'no proxy-groups found',
  'no rules found',
};
const _knownTechnicalWarnings = <String>{
  ..._structuralWarnings,
  _ownerRuleCapabilityWarning,
  _ownerRuleLookupDisabled,
  _dnsReference,
  _localDirectDefault,
};

final class ProfileOwnerRuleWarning {
  const ProfileOwnerRuleWarning(this.count, this.locations);

  final int count;
  final List<ProfileOwnerRuleLocation> locations;
}

final class ProfileOwnerRuleLocation {
  const ProfileOwnerRuleLocation(this.kind, this.location, this.rootRuleIndex);

  final String kind;
  final String location;
  final int rootRuleIndex;

  bool get externalClassical => kind == 'CLASSICAL-RULE-SET';
  bool get needsDesktopPath => kind.startsWith('PROCESS-PATH');
  bool get isReferenced => !location.startsWith('rules[');
}

const _ownerRuleKinds = <String>{
  'PROCESS-NAME',
  'PROCESS-PATH',
  'PROCESS-NAME-REGEX',
  'PROCESS-PATH-REGEX',
  'PROCESS-NAME-WILDCARD',
  'PROCESS-PATH-WILDCARD',
  'UID',
  'CLASSICAL-RULE-SET',
};

final _ownerRuleLocation = RegExp(
  r'^(rules\[\d{1,6}\]|sub-rules\[referenced\]\.rules\[\d{1,6}\]'
  r'|rule-providers\[referenced\](?:\.payload\[\d{1,6}\])?)'
  r'(?:\.(?:(?:and|or|not)\[\d{1,6}\]|condition))*$',
);

// Only the bounded scanner coordinates have a presentation contract. A
// malformed or newer detail warning falls back to the existing blocking notice.
ProfileOwnerRuleWarning? _parseOwnerRuleWarning(String warning) {
  if (warning.length > 1400) return null;
  final payload =
      warning.substring(profileOwnerRuleLocationsWarningPrefix.length);
  final parts = payload.split('|');
  if (parts.length != 2) return null;
  final count = int.tryParse(parts[0]);
  if (count == null || count <= 0) return null;
  final rows = parts[1].isEmpty ? const <String>[] : parts[1].split(',');
  if (rows.length > 6 || rows.length > count) return null;
  final locations = <ProfileOwnerRuleLocation>[];
  for (final row in rows) {
    final fields = row.split('@');
    if (fields.length != 3 || !_ownerRuleKinds.contains(fields.first)) {
      return null;
    }
    final location = fields[1];
    final rootIndex = int.tryParse(fields[2]);
    if (rootIndex == null ||
        rootIndex < 0 ||
        rootIndex > 999999 ||
        location.length > 180 ||
        _ownerRuleLocation.firstMatch(location)?.end != location.length) {
      return null;
    }
    if (location.startsWith('rules[') &&
        !location.startsWith('rules[$rootIndex]')) {
      return null;
    }
    locations.add(ProfileOwnerRuleLocation(fields.first, location, rootIndex));
  }
  return ProfileOwnerRuleWarning(count, List.unmodifiable(locations));
}

ProfileImportPresentation profileImportPresentation(ProfileView profile,
    {bool androidConnectionOwnerRulesAvailable = false}) {
  final issues = <ProfileImportIssue>[];
  // Only the parsed policy can establish this. A missing section alone,
  // the filename or a substring of the pasted YAML is never sufficient.
  final directMatchOnly = profile.nodes.isEmpty &&
      profile.proxyGroups.isEmpty &&
      profile.rules.length == 1 &&
      profile.rules.single.kind == 'MATCH' &&
      profile.rules.single.policy == 'DIRECT' &&
      profile.warnings.every((warning) =>
          warning == 'no proxies found' ||
          warning == 'no proxy-groups found' ||
          warning == _dnsReference);
  if (profile.nodes.isEmpty && !directMatchOnly) {
    issues.add(ProfileImportIssue.noProxyNodes);
  }
  if (profile.proxyGroups.isEmpty && !directMatchOnly) {
    issues.add(ProfileImportIssue.noProxyGroups);
  }
  if (profile.rules.isEmpty) {
    issues.add(ProfileImportIssue.noStaticRules);
  }

  final warnings = profile.warnings
      .where((warning) =>
          !warning.startsWith(profileOwnerRuleLocationsWarningPrefix))
      .toList(growable: false);
  final knownWarnings =
      warnings.where(_knownTechnicalWarnings.contains).toList(growable: false);
  final localDirectDefault = warnings.contains(_localDirectDefault);
  final hasOwnerRules = warnings.contains(_ownerRuleCapabilityWarning);
  ProfileOwnerRuleWarning? ownerRules;
  if (hasOwnerRules) {
    for (final warning in profile.warnings) {
      if (warning.startsWith(profileOwnerRuleLocationsWarningPrefix)) {
        ownerRules = _parseOwnerRuleWarning(warning);
        break;
      }
    }
  }
  final androidVpnBlocked = hasOwnerRules &&
      (!androidConnectionOwnerRulesAvailable ||
          warnings.contains(_ownerRuleLookupDisabled) ||
          (ownerRules?.locations.any(
                  (rule) => rule.externalClassical || rule.needsDesktopPath) ??
              false));
  if (warnings.contains(_dnsReference)) {
    issues.add(ProfileImportIssue.dnsOutboundReference);
  }
  final compatibilityWarningCount = warnings.length - knownWarnings.length;
  if (compatibilityWarningCount > 0) {
    issues.add(ProfileImportIssue.compatibilityReview);
  }
  return ProfileImportPresentation(
    readiness: androidVpnBlocked
        ? ProfileImportReadiness.androidVpnBlocked
        : issues.isEmpty && !hasOwnerRules
            ? ProfileImportReadiness.ready
            : ProfileImportReadiness.attention,
    issues: issues,
    compatibilityWarningCount: compatibilityWarningCount,
    knownTechnicalWarnings: knownWarnings,
    ownerRules: ownerRules,
    localDirectDefault: localDirectDefault,
    directMatchOnly: directMatchOnly,
  );
}
