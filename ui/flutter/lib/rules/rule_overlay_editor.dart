import '../bridge/models.dart';

const ruleOverlayCandidatePathMode = 'candidate';
const ruleOverlayFixedPathMode = 'fixed';
const ruleCacheTtlOptions = <int>[
  3600,
  86400,
  604800,
  2592000,
];

enum RuleOverlayEditorError {
  value('value'),
  paths('paths'),
  pathLimit('path_limit'),
  fixedPath('fixed_path');

  const RuleOverlayEditorError(this.validationKey);

  final String validationKey;
}

class RuleOverlayBuildResult {
  const RuleOverlayBuildResult._({this.draft, this.error});

  factory RuleOverlayBuildResult.success(RuleOverlayDraft draft) =>
      RuleOverlayBuildResult._(draft: draft);

  factory RuleOverlayBuildResult.failure(RuleOverlayEditorError error) =>
      RuleOverlayBuildResult._(error: error);

  final RuleOverlayDraft? draft;
  final RuleOverlayEditorError? error;

  bool get isValid => draft != null;
}

bool ruleOverlayKindRequiresValue(String kind) => kind != 'MATCH';

String normalizeRuleOverlayValue(String kind, String value) {
  return ruleOverlayKindRequiresValue(kind) ? value.trim() : '';
}

List<PathRefView> pathRefsForKeys(
  Iterable<String> keys,
  List<PathRefView> availablePaths,
) {
  final byKey = {
    for (final path in availablePaths) path.key: path,
  };
  return [
    for (final key in keys)
      if (byKey[key] != null) byKey[key]!,
  ];
}

PathRefView? pathRefForKey(String? key, List<PathRefView> availablePaths) {
  if (key == null) {
    return null;
  }
  for (final path in availablePaths) {
    if (path.key == key) {
      return path;
    }
  }
  return null;
}

RuleOverlayBuildResult buildRuleOverlayDraft({
  String id = '',
  String name = '',
  bool enabled = true,
  required String kind,
  required String value,
  required String pathMode,
  required String strategy,
  required int cacheTtlSeconds,
  required Iterable<String> candidatePathKeys,
  required String? fixedPathKey,
  required List<PathRefView> availablePaths,
}) {
  final normalizedValue = normalizeRuleOverlayValue(kind, value);
  if (ruleOverlayKindRequiresValue(kind) && normalizedValue.isEmpty) {
    return RuleOverlayBuildResult.failure(RuleOverlayEditorError.value);
  }

  final isFixedPath = pathMode == ruleOverlayFixedPathMode;
  final fixedPath = pathRefForKey(fixedPathKey, availablePaths);
  final candidatePaths = pathRefsForKeys(candidatePathKeys, availablePaths);
  if (isFixedPath) {
    if (fixedPath == null) {
      return RuleOverlayBuildResult.failure(RuleOverlayEditorError.fixedPath);
    }
  } else if (candidatePaths.isEmpty) {
    return RuleOverlayBuildResult.failure(RuleOverlayEditorError.paths);
  } else if (candidatePaths.length > runtimePolicyPathLimit) {
    return RuleOverlayBuildResult.failure(RuleOverlayEditorError.pathLimit);
  }

  return RuleOverlayBuildResult.success(
    RuleOverlayDraft(
      id: id,
      name: name,
      enabled: enabled,
      kind: kind,
      value: normalizedValue,
      strategy: strategy,
      cacheTtlSeconds: cacheTtlSeconds,
      candidatePaths: isFixedPath ? const [] : candidatePaths,
      fixedPath: isFixedPath ? fixedPath : null,
    ),
  );
}
