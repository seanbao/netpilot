const _profileSourceSuffixes = <String>[
  '.config',
  '.yaml',
  '.json',
  '.conf',
  '.yml',
  '.txt',
];

/// Produces a concise home-facing label without changing the canonical
/// Profile source name used by hydration, mutations, and technical details.
String profilePresentationName(String sourceName) {
  final canonical = sourceName.trim();
  if (canonical.isEmpty) return canonical;

  var presented = canonical;
  for (var removedSuffixes = 0; removedSuffixes < 2; removedSuffixes += 1) {
    final lower = presented.toLowerCase();
    String? matchedSuffix;
    for (final suffix in _profileSourceSuffixes) {
      if (lower.endsWith(suffix)) {
        matchedSuffix = suffix;
        break;
      }
    }
    if (matchedSuffix == null) break;

    final candidate = presented
        .substring(0, presented.length - matchedSuffix.length)
        .trimRight();
    if (candidate.isEmpty) break;
    presented = candidate;
  }
  return presented;
}
