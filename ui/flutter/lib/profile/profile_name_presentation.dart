import '../bridge/models.dart';
import '../diagnostics/value_formatters.dart';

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

/// Only ambiguous menu labels need a second line. Identical imports can even
/// share a filename and fingerprint, so keep their catalog positions distinct.
Map<String, String> profileMenuSubtitles(List<ProfileSummaryView> profiles) {
  final byName = <String, List<ProfileSummaryView>>{};
  for (final profile in profiles) {
    (byName[profilePresentationName(profile.sourceName)] ??= []).add(profile);
  }
  final subtitles = <String, String>{};
  for (final entries in byName.values.where((group) => group.length > 1)) {
    final bySource = <String, List<ProfileSummaryView>>{};
    for (final entry in entries) {
      final hash = shortHash(entry.contentSha256.split(':').last);
      final source =
          [entry.sourceName.trim(), if (hash.isNotEmpty) hash].join(' · ');
      (bySource[source] ??= []).add(entry);
    }
    for (final MapEntry(:key, :value) in bySource.entries) {
      for (final (i, entry) in value.indexed) {
        subtitles[entry.id] =
            value.length == 1 ? key : '$key · ${i + 1}/${value.length}';
      }
    }
  }
  return subtitles;
}
