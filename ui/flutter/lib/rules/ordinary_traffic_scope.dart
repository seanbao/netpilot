import '../bridge/control_v1_adapters.dart' show controlV1StateVersionView;
import '../bridge/control_v1_enhancement_grants.dart';
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;

const _ruleKind =
    pb.EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE;

/// Return the original page containing the sole terminal MATCH in main. All
/// pages must refer to one catalog, including when sub-rule bindings follow it.
Future<pb.ReadEnhancementGrantChoicesResponse?> ordinaryTrafficRulePage(
    EnhancementGrantClientPort client,
    pb.ReadEnhancementGrantChoicesRequest source,
    bool Function() isCurrent,
    {void Function(List<pb.EnhancementGrantRuleChoice>)? onRules}) async {
  var offset = 0, lastMain = -1, matches = 0;
  var version = source.expectedStateVersion;
  int? total;
  String? catalog;
  pb.ReadEnhancementGrantChoicesResponse? selected;
  int? selectedIndex;
  final all = <pb.EnhancementGrantRuleChoice>[];
  do {
    if (!isCurrent()) throw StateError('Configuration changed');
    final request = source.deepCopy()
      ..kind = _ruleKind
      ..expectedStateVersion = version.deepCopy()
      ..offset = offset
      ..limit = 128;
    final page = await client.choices(request);
    // First admission may advance Core's generation. Pin the returned version
    // for the entire catalogue, including any pages after the main MATCH.
    if (offset == 0 &&
        controlV1StateVersionView(page.sourceStateVersion)
            .covers(controlV1StateVersionView(version))) {
      version = page.sourceStateVersion.deepCopy();
    }
    if (!isCurrent() ||
        page.kind != _ruleKind ||
        page.profileId != source.profileId ||
        page.configurationRevision != source.expectedConfigurationRevision ||
        page.sourceStateVersion != version ||
        page.catalogIdentitySha256.isEmpty ||
        (catalog != null && catalog != page.catalogIdentitySha256) ||
        (total != null && total != page.totalChoices) ||
        page.totalChoices > 32768 ||
        page.groups.isNotEmpty ||
        page.targets.isNotEmpty ||
        page.rules.length > request.limit ||
        page.nextOffset != offset + page.rules.length ||
        page.nextOffset > page.totalChoices ||
        (page.rules.isEmpty && offset < page.totalChoices)) {
      throw const FormatException('Default rule catalog changed');
    }
    total = page.totalChoices;
    catalog = page.catalogIdentitySha256;
    for (var i = 0; i < page.rules.length; i++) {
      final rule = page.rules[i];
      if (rule.bindingOrdinal != offset + i) {
        throw const FormatException('Rule order changed');
      }
      if (rule.ruleSpace != 'main') continue;
      if (onRules != null) all.add(rule);
      if (rule.ruleIndex > lastMain) lastMain = rule.ruleIndex;
      if (rule.kind.toUpperCase() != 'MATCH') continue;
      matches++;
      if (rule.descriptorKnown &&
          !rule.disabled &&
          rule.disposition == 'route' &&
          rule.value.isEmpty &&
          rule.originalAdapter.isNotEmpty &&
          rule.adapterKind.isNotEmpty &&
          (rule.adapterKind.toUpperCase() == 'DIRECT') ==
              (rule.originalAdapter == 'DIRECT') &&
          !const {'REJECT', 'PASS', 'COMPATIBLE', 'DNS'}
              .contains(rule.adapterKind.toUpperCase()) &&
          rule.ruleFingerprint.isNotEmpty &&
          !const {
            'REJECT',
            'REJECT-DROP',
            'PASS',
            'COMPATIBLE',
            'GLOBAL',
            'DNS',
            'RE-MATCH'
          }.contains(rule.originalAdapter.toUpperCase())) {
        selected = page;
        selectedIndex = rule.ruleIndex;
      }
    }
    offset = page.nextOffset;
  } while (offset < total);
  onRules?.call(List.unmodifiable(all));
  return matches == 1 && selectedIndex == lastMain ? selected : null;
}

String dailyRuleKind(String kind) => kind.toUpperCase().replaceAll('-', '');

/// The edits for one save, relative to the permissions currently in force.
/// Only adding a DIRECT default rule needs a new choice of proxy group.
class DailyRuleChanges {
  DailyRuleChanges({
    required Set<int> saved,
    required Set<int> selected,
    required pb.EnhancementGrantRuleChoice defaultRule,
    required List<String> groups,
    required String? backup,
    this.updatedDirectRace,
  })  : additions =
            List.unmodifiable(selected.difference(saved).toList()..sort()),
        removals =
            List.unmodifiable(saved.difference(selected).toList()..sort()),
        _directDefault = defaultRule.originalAdapter == 'DIRECT'
            ? defaultRule.bindingOrdinal
            : null,
        backupGroup = groups.contains(backup) ? backup : null;

  final List<int> additions;
  final List<int> removals;
  final int? _directDefault;
  final String? backupGroup;

  /// Null leaves an existing grant untouched. A mode edit never selects a
  /// different backup or creates a new scope.
  final bool? updatedDirectRace;

  bool get isEmpty =>
      additions.isEmpty && removals.isEmpty && updatedDirectRace == null;
  bool get addsDirectDefault => additions.contains(_directDefault);
  bool get needsBackup => addsDirectDefault && backupGroup == null;
  bool get hasChangesWithoutDirectDefault =>
      removals.isNotEmpty || additions.any((rule) => rule != _directDefault);
}

bool confirmsDailyScopeChange(
  pb.ReadEnhancementGrantsResponse before,
  pb.ReadEnhancementGrantsResponse after,
  String scopeHash,
  pb.EnhancementGrantMutationResult result, {
  pb.EnhancementGrantReview? review,
}) {
  if (result.profileId != before.profileId ||
      after.profileId != before.profileId ||
      after.configurationRevision != before.configurationRevision ||
      after.collectionRevision == before.collectionRevision) {
    return false;
  }
  final changed =
      after.slots.where((s) => s.scopeSha256 == scopeHash).singleOrNull;
  if (changed == null ||
      changed.record.recordId != result.recordId ||
      changed.revision != result.revision ||
      changed.record.identitySha256 != result.recordSha256 ||
      changed.slotRevision != result.slotRevision ||
      changed.desiredState != result.desiredState ||
      review != null &&
          (changed.record.scope != review.scope ||
              changed.record.permissions != review.permissions)) {
    return false;
  }

  final unchanged = {
    for (final s in before.slots)
      if (s.scopeSha256 != scopeHash) s.scopeSha256: s
  };
  for (final slot in after.slots) {
    if (slot.scopeSha256 != scopeHash &&
        unchanged.remove(slot.scopeSha256) != slot) {
      return false;
    }
  }
  return unchanged.isEmpty;
}

bool dailyDomainRule(String kind, String value) {
  final type = dailyRuleKind(kind);
  if (type == 'RULESET') return value.isNotEmpty;
  if (type != 'DOMAIN' && type != 'DOMAINSUFFIX') return false;
  final host = value.toLowerCase();
  return host.contains('.') &&
      !host.endsWith('.local') &&
      !host.endsWith('.localhost') &&
      !host.endsWith('.lan') &&
      !host.endsWith('.home.arpa') &&
      RegExp(r'^[a-z0-9.-]+$').hasMatch(host) &&
      !RegExp(r'^[0-9.]+$').hasMatch(host);
}

bool selectableDailyRule(pb.EnhancementGrantRuleChoice rule,
        pb.EnhancementGrantRuleChoice fallback) =>
    rule.ruleSpace == 'main' &&
    rule.ruleIndex < fallback.ruleIndex &&
    !rule.disabled &&
    rule.descriptorKnown &&
    rule.disposition == 'route' &&
    rule.ruleFingerprint.isNotEmpty &&
    rule.adapterIsGroup &&
    !const {
      'GLOBAL',
      'DIRECT',
      'PASS',
      'REJECT',
      'REJECT-DROP',
      'COMPATIBLE',
      'DNS'
    }.contains(rule.originalAdapter.toUpperCase()) &&
    const {'SELECTOR', 'URLTEST', 'FALLBACK', 'LOADBALANCE'}
        .contains(rule.adapterKind.toUpperCase()) &&
    dailyDomainRule(rule.kind, rule.value);

class DailyRuleHint {
  const DailyRuleHint(this.space, this.index, this.fingerprint, this.adapter);
  final String space, fingerprint, adapter;
  final int index;
  bool matches(pb.EnhancementGrantRuleChoice r) =>
      r.ruleSpace == space &&
      r.ruleIndex == index &&
      r.ruleFingerprint == fingerprint &&
      r.originalAdapter == adapter;
}

bool dailyBindingMatches(
        pb.EnhancementGrantRuleBinding b, pb.EnhancementGrantRuleChoice r) =>
    b.bindingOrdinal == r.bindingOrdinal &&
    b.ruleSpace == r.ruleSpace &&
    b.ruleFingerprint == r.ruleFingerprint &&
    b.originalAdapter == r.originalAdapter &&
    dailyRuleKind(b.kind) == dailyRuleKind(r.kind) &&
    b.value == r.value;

/// Keep the complete group descriptors used for review, including groups on
/// later pages. A group name on its own is insufficient to approve its use.
Future<pb.ReadEnhancementGrantChoicesResponse> ordinaryTrafficGroups(
    EnhancementGrantClientPort client,
    pb.ReadEnhancementGrantChoicesRequest request,
    String catalog,
    bool Function() isCurrent) async {
  var offset = 0;
  final names = <String>{};
  pb.ReadEnhancementGrantChoicesResponse? result;
  do {
    if (!isCurrent()) throw StateError('Configuration changed');
    final page = await client.choices(request.deepCopy()..offset = offset);
    if (!isCurrent() ||
        page.kind != request.kind ||
        page.profileId != request.profileId ||
        page.configurationRevision != request.expectedConfigurationRevision ||
        page.sourceStateVersion != request.expectedStateVersion ||
        page.catalogIdentitySha256 != catalog ||
        page.totalChoices > 4096 ||
        (result != null && result.totalChoices != page.totalChoices) ||
        page.groups.length > request.limit ||
        page.nextOffset != offset + page.groups.length ||
        page.nextOffset > page.totalChoices ||
        (page.groups.isEmpty && offset < page.totalChoices) ||
        page.groups.any((g) => g.name.isEmpty || !names.add(g.name))) {
      throw const FormatException('Default route groups changed');
    }
    if (result == null) {
      result = page.deepCopy();
    } else {
      result.groups.addAll(page.groups);
      result.nextOffset = page.nextOffset;
    }
    offset = page.nextOffset;
  } while (offset < result.totalChoices);
  return result..freeze();
}

bool ordinaryBindingMatches(pb.EnhancementGrantRuleBinding binding,
        pb.EnhancementGrantRuleChoice rule) =>
    binding.ruleSpace == rule.ruleSpace &&
    binding.bindingOrdinal == rule.bindingOrdinal &&
    binding.ruleFingerprint == rule.ruleFingerprint &&
    binding.kind.toUpperCase() == 'MATCH' &&
    binding.value == rule.value &&
    binding.originalAdapter == rule.originalAdapter;

/// Includes custom or pending default-rule permissions so the simple setup
/// never silently replaces a user's more detailed permission for the same rule.
List<pb.EnhancementGrantSlot> ordinaryTrafficSlots(
        pb.ReadEnhancementGrantsResponse desired) =>
    desired.slots
        .where((s) =>
            s.profileId == desired.profileId &&
            s.record.scope.hasRule() &&
            s.record.scope.rule.ruleSpace == 'main' &&
            s.record.scope.rule.kind.toUpperCase() == 'MATCH' &&
            s.desiredState != 'revoked' &&
            s.desiredState != 'expired')
        .toList();

bool simpleOrdinaryPermission(pb.EnhancementGrantSlot slot) {
  return slot.desiredState == 'active' && ordinaryPermissionShape(slot);
}

bool ordinaryPermissionShape(pb.EnhancementGrantSlot slot) {
  final p = slot.record.permissions;
  final scope = slot.record.scope;
  if (!scope.hasRule() ||
      scope.rule.ruleSpace != 'main' ||
      !(scope.rule.kind.toUpperCase() == 'MATCH' && scope.rule.value.isEmpty ||
          dailyDomainRule(scope.rule.kind, scope.rule.value)) ||
      slot.record.origin != 'explicit_review_confirm' ||
      !p.hasWithinOriginalGroup() ||
      !p.hasDirectToProxy() ||
      !p.hasProxyToDirect() ||
      !p.hasHedge() ||
      !p.hasActiveProbe() ||
      p.activeProbe) {
    return false;
  }
  final rule = scope.rule;
  if (rule.originalAdapter == 'DIRECT') {
    return !p.withinOriginalGroup &&
        (!p.hedge ||
            rule.kind.toUpperCase() == 'MATCH' &&
                !rule.hasOriginalGroup() &&
                rule.originalAdapterType == 'direct') &&
        p.directToProxy &&
        !p.proxyToDirect &&
        p.otherGroups.length == 1;
  }
  return p.proxyToDirect &&
      p.withinOriginalGroup == p.hedge &&
      !p.directToProxy &&
      p.otherGroups.isEmpty &&
      (!p.withinOriginalGroup ||
          rule.originalAdapterType == 'group' &&
              rule.hasOriginalGroup() &&
              rule.originalGroup.name == rule.originalAdapter);
}

/// Only the reviewed main MATCH,DIRECT shape can offer the eligible
/// members of a whole backup group. A target or multi-group permission
/// must not borrow that description.
String? reviewedMatchBackup(pb.EnhancementGrantScope scope,
    pb.EnhancementGrantPermissions permissions) {
  final rule = scope.rule;
  if (!scope.hasRule() ||
      rule.ruleSpace != 'main' ||
      rule.kind.toUpperCase() != 'MATCH' ||
      rule.value.isNotEmpty ||
      rule.originalAdapter != 'DIRECT' ||
      rule.originalAdapterType != 'direct' ||
      rule.hasOriginalGroup() ||
      permissions.withinOriginalGroup ||
      !permissions.directToProxy) {
    return null;
  }
  return permissions.otherGroups.singleOrNull?.name;
}

/// Core confirms a new permanent record. Never turn a time-limited grant
/// into a permanent one, or edit a different group that shares a label.
bool editableDirectRace(pb.EnhancementGrantSlot slot, List<String> groups) {
  final record = slot.record, rule = record.scope.rule;
  return simpleOrdinaryPermission(slot) &&
      rule.kind.toUpperCase() == 'MATCH' &&
      rule.originalAdapter == 'DIRECT' &&
      rule.originalAdapterType == 'direct' &&
      !rule.hasOriginalGroup() &&
      record.expiresAtUnixMs.toInt() == 0 &&
      groups.contains(record.permissions.otherGroups.single.name);
}

bool currentOrdinaryPermission(pb.EnhancementGrantSlot slot,
        pb.ReadEnhancementGrantsResponse desired, int nowMs) =>
    simpleOrdinaryPermission(slot) &&
    slot.record.source.profileId == desired.profileId &&
    slot.record.source.configurationRevision == desired.configurationRevision &&
    (slot.record.expiresAtUnixMs.toInt() == 0 ||
        slot.record.expiresAtUnixMs.toInt() > nowMs);

/// For the revoke explanation only. A saved group may still apply after
/// removing the rule. Core alone decides whether a new connection can use it.
Set<String> rulesWithSavedGroup(
    pb.ReadEnhancementGrantsResponse desired, int nowMs) {
  bool current(pb.EnhancementGrantSlot slot) {
    final r = slot.record;
    final until = r.expiresAtUnixMs.toInt();
    return slot.desiredState == 'active' &&
        slot.profileId == desired.profileId &&
        r.origin == 'explicit_review_confirm' &&
        r.source.profileId == desired.profileId &&
        r.source.configurationRevision == desired.configurationRevision &&
        (until == 0 || until > nowMs);
  }

  // Match the reviewed group including its member set. A subscription
  // update can leave historical permissions under the same display name.
  final groups = {
    for (final slot in desired.slots)
      if (slot.record.scope.hasGroup() && current(slot))
        (slot.record.source.contentSha256, slot.record.scope.group),
  };
  if (groups.isEmpty) return const {};
  final ids = <String>{};
  for (final slot in desired.slots) {
    final r = slot.record;
    if (!r.scope.hasRule() || !current(slot)) continue;
    final rule = r.scope.rule;
    if (rule.hasOriginalGroup() &&
        rule.originalAdapter == rule.originalGroup.name &&
        groups.contains((r.source.contentSha256, rule.originalGroup))) {
      ids.add(r.recordId);
    }
  }
  return ids;
}
