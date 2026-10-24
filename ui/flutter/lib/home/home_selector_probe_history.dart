import 'package:flutter/foundation.dart';

import '../bridge/models.dart';

typedef SelectorProbeScope = ({
  RuntimeEvidenceOwner owner,
  int profileEpoch,
  String profileHash,
  String configurationRevision,
  BigInt controlRevision,
  String ownerEpoch,
  BigInt proxyRevision,
  String network,
  String? routeNetwork,
  String url,
  String expected,
  int timeoutMs,
});

final class SelectorProbeBatch {
  SelectorProbeBatch(this.result, this.measuredAt);

  final PathProbeResultView result;
  final DateTime measuredAt;
  static const freshness = Duration(minutes: 5);

  bool isFresh(DateTime now) {
    final age = now.difference(measuredAt);
    return !age.isNegative && age < freshness;
  }

  late final readings = {
    for (final item in result.results)
      if (!item.ok || item.delayMs >= 0)
        (item.path.type == 'direct' ? 'DIRECT' : item.path.name): item,
  };
}

typedef SelectorProbeBatches = ({
  SelectorProbeBatch latest,
  SelectorProbeBatch? previous,
});

/// Owned by one HomeController. Recency follows manual measurement order.
final class SelectorProbeHistory extends ChangeNotifier {
  SelectorProbeScope? _scope;
  SelectorProbeScope? get scope => _scope;
  final _groups =
      <String, ({List<String> members, SelectorProbeBatches batches})>{};

  void reconcile(
      SelectorProbeScope? scope, Map<String, LiveSelectorGroupView> groups) {
    final previousCount = _groups.length;
    if (scope != _scope || scope == null) {
      _groups.clear();
    } else {
      _groups.removeWhere((name, entry) =>
          !listEquals(entry.members, groups[name]?.effectiveMembers));
    }
    if (_groups.isEmpty) _scope = null;
    if (_groups.length != previousCount) notifyListeners();
  }

  SelectorProbeBatches? lookup(
      SelectorProbeScope? scope, LiveSelectorGroupView group) {
    final entry = _groups[group.name];
    return scope != null &&
            scope == _scope &&
            entry != null &&
            listEquals(entry.members, group.effectiveMembers)
        ? entry.batches
        : null;
  }

  void record(SelectorProbeScope scope, LiveSelectorGroupView group,
      SelectorProbeBatch batch) {
    if (scope != _scope) {
      _groups.clear();
      _scope = scope;
    }
    final previous = lookup(scope, group)?.latest;
    _groups.remove(group.name);
    _groups[group.name] = (
      members: List.unmodifiable(group.effectiveMembers),
      batches: (latest: batch, previous: previous)
    );
    if (_groups.length > 8) _groups.remove(_groups.keys.first);
    notifyListeners();
  }
}
