import '../bridge/models.dart';

enum RuntimePolicyEditorError {
  paths('paths');

  const RuntimePolicyEditorError(this.validationKey);

  final String validationKey;
}

bool runtimePoliciesEqual(
  RuntimePolicyView left,
  RuntimePolicyView right,
) =>
    runtimePolicyViewsEqual(left, right);

class RuntimePolicyBuildResult {
  const RuntimePolicyBuildResult._({this.policy, this.error});

  factory RuntimePolicyBuildResult.success(RuntimePolicyView policy) =>
      RuntimePolicyBuildResult._(policy: policy);

  factory RuntimePolicyBuildResult.failure(RuntimePolicyEditorError error) =>
      RuntimePolicyBuildResult._(error: error);

  final RuntimePolicyView? policy;
  final RuntimePolicyEditorError? error;

  bool get isValid => policy != null;
}

PathRefView? firstNonDirectPath(List<PathRefView> paths) {
  for (final path in paths) {
    if (path.type != 'direct') {
      return path;
    }
  }
  return null;
}

PathRefView directPathForPolicy(List<PathRefView> paths) {
  for (final path in paths) {
    if (path.type == 'direct') {
      return path;
    }
  }
  return PathRefView(type: 'direct', name: '');
}

List<PathRefView> normalizePathSelection({
  required List<PathRefView> selectedPaths,
  required List<PathRefView> availablePaths,
}) {
  final availableByKey = {
    for (final path in availablePaths) path.key: path,
  };
  final seen = <String>{};
  final selected = <PathRefView>[];
  for (final path in selectedPaths) {
    final available = availableByKey[path.key];
    if (available == null || !seen.add(path.key)) {
      continue;
    }
    selected.add(available);
  }
  return selected;
}

List<PathRefView> movePathSelection(
  List<PathRefView> selectedPaths,
  int index,
  int delta,
) {
  final nextIndex = index + delta;
  if (nextIndex < 0 || nextIndex >= selectedPaths.length) {
    return selectedPaths;
  }
  final next = [...selectedPaths];
  final item = next.removeAt(index);
  next.insert(nextIndex, item);
  return next;
}

RuntimePolicyBuildResult buildRuntimePolicyWithCandidatePaths({
  required RuntimePolicyView policy,
  required List<PathRefView> selectedPaths,
  required List<PathRefView> availablePaths,
}) {
  final normalized = normalizePathSelection(
    selectedPaths: selectedPaths,
    availablePaths: availablePaths,
  );
  if (normalized.isEmpty) {
    return RuntimePolicyBuildResult.failure(RuntimePolicyEditorError.paths);
  }
  return RuntimePolicyBuildResult.success(
    policy.copyWith(candidatePaths: normalized),
  );
}

RuntimePolicyBuildResult buildDirectProxyFallbackPolicy({
  required RuntimePolicyView policy,
  required List<PathRefView> availablePaths,
  required bool directFirst,
}) {
  final proxyPath = firstNonDirectPath(availablePaths);
  if (proxyPath == null) {
    return RuntimePolicyBuildResult.failure(RuntimePolicyEditorError.paths);
  }
  final directPath = directPathForPolicy(availablePaths);
  final candidatePaths =
      directFirst ? [directPath, proxyPath] : [proxyPath, directPath];
  return RuntimePolicyBuildResult.success(
    policy.copyWith(
      strategy: 'manual_order',
      candidatePaths: candidatePaths,
    ),
  );
}
