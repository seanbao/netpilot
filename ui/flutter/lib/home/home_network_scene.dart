import 'dart:math' as math;

import '../activity/target_address_input.dart';
import '../bridge/models.dart';
import '../bridge/target_evidence_models.dart';
import '../diagnostics/runtime_observation_panel_model.dart';
import '../diagnostics/runtime_session_scope.dart';

enum HomeNetworkNodeKind { proxy, group, observedExit }

enum HomeNetworkConnectionQuality { needsAttention, twoWay, unconfirmed }

final class HomeNetworkNode {
  const HomeNetworkNode._({
    required this.name,
    required this.kind,
    required this.protocol,
    this.selectorGroup,
  });

  final String name;
  final HomeNetworkNodeKind kind;
  final String protocol;
  final ProxyGroupView? selectorGroup;

  String get id => '${kind.name}:$name';
  bool get configured => kind != HomeNetworkNodeKind.observedExit;
}

int compareHomeSelectorPriority(HomeNetworkNode a, HomeNetworkNode b) =>
    (a.selectorGroup == null ? 1 : 0)
        .compareTo(b.selectorGroup == null ? 1 : 0);

final class HomeNetworkConnection {
  const HomeNetworkConnection._({
    required this.id,
    required this.target,
    required this.observation,
    required this.hops,
    required this.nodeIds,
    required this.exitNodeId,
    required this.direct,
    required this.quality,
    required this.transfer,
  });

  final String id;
  final TargetIdentityView target;
  final RuntimeObservationView observation;
  // A terminal row may be delivered later by the monitor. Its native close
  // and observation timestamps bound the time of the actual flow evidence.
  int get evidenceAt {
    final row = observation;
    if (row.active || row.closedAt <= 0) return row.lastEventAt;
    return row.observedAt > 0
        ? math.min(row.observedAt, row.closedAt)
        : row.closedAt;
  }

  final List<String> hops;
  final List<String> nodeIds;
  final String? exitNodeId;
  final bool direct;
  final HomeNetworkConnectionQuality quality;
  final HomeNetworkTransfer? transfer;
}

/// Rates of the adapter stream calculated over the retained native windows.
final class HomeNetworkTransfer {
  const HomeNetworkTransfer._({
    required this.averageDownloadBytesPerSecond,
    required this.peakDownloadBytesPerSecond,
    required this.averageUploadBytesPerSecond,
    required this.peakUploadBytesPerSecond,
    required this.latestWindow,
    required this.windowCount,
    required this.recentDownloadRateDropped,
  });

  final double averageDownloadBytesPerSecond, peakDownloadBytesPerSecond;
  final double averageUploadBytesPerSecond, peakUploadBytesPerSecond;
  final RuntimeTransferWindowView latestWindow;

  int? packetSampleAt(int nowMs) {
    final window = latestWindow;
    final ageMs = nowMs - window.observedUnixNs ~/ 1000000;
    final moved = window.uploadEndBytes > window.uploadStartBytes ||
        window.downloadEndBytes > window.downloadStartBytes;
    return moved && ageMs >= 0 && ageMs <= 12000 ? window.observedUnixNs : null;
  }

  final int windowCount;
  final bool recentDownloadRateDropped;
}

/// The configured inventory and the connections witnessed in this VPN session.
final class HomeNetworkScene {
  const HomeNetworkScene._(this.nodes, this.connections,
      [this.unresolvedSuspects = const {}]);

  final Set<String> unresolvedSuspects;

  final List<HomeNetworkNode> nodes;
  final List<HomeNetworkConnection> connections;

  List<HomeNetworkConnection> connectionsForNode(String nodeId) =>
      List.unmodifiable(connections
          .where((connection) => connection.nodeIds.contains(nodeId)));

  factory HomeNetworkScene.build({
    ProfileView? profile,
    RuntimeConfigView? snapshot,
    RuntimeEvidenceOwner? owner,
    Set<String> closingObservationIds = const {},
  }) {
    final nodes = <String, HomeNetworkNode>{};
    final configuredByName = <String, HomeNetworkNode?>{};

    void addNode(String name, HomeNetworkNodeKind kind, String protocol,
        {ProxyGroupView? selectorGroup}) {
      if (name.trim().isEmpty) return;
      final node = HomeNetworkNode._(
          name: name,
          kind: kind,
          protocol: protocol,
          selectorGroup: selectorGroup);
      if (nodes.containsKey(node.id)) return;
      nodes[node.id] = node;
      configuredByName[name] = configuredByName.containsKey(name) ? null : node;
    }

    if (profile != null && (owner == null || profile.id == owner.profileId)) {
      for (final node in profile.nodes) {
        addNode(node.displayName, HomeNetworkNodeKind.proxy, node.type);
      }
      for (final group in profile.proxyGroups) {
        addNode(group.name, HomeNetworkNodeKind.group, group.type,
            selectorGroup: group.type.toLowerCase() == 'select' ? group : null);
      }
    }

    if (owner == null ||
        snapshot == null ||
        snapshot.profileId != owner.profileId ||
        !snapshot.stateVersion.covers(owner.artifact.sourceStateVersion)) {
      return HomeNetworkScene._(List.unmodifiable(nodes.values), const []);
    }

    final sessionKey = '${_idSegment(owner.session.opaqueId)}'
        '${owner.session.generation}:${owner.session.revision}:'
        '${_idSegment(owner.artifact.configSha256)}';
    final connections = <String, HomeNetworkConnection>{};
    for (final row in snapshot.observations) {
      final provenance = row.provenance;
      if (provenance == null ||
          provenance.producerKind != 'connection_monitor' ||
          row.profileId != owner.profileId ||
          !runtimeEvidenceProvenanceMatchesOwner(provenance, owner) ||
          row.id.isEmpty ||
          row.active && closingObservationIds.contains(row.id) ||
          !const {'tcp', 'udp'}.contains(row.network)) {
        continue;
      }
      final host = TargetAddressInput.parse(row.host);
      final destination = TargetAddressInput.parse(row.destination);
      final address = host ?? destination;
      final port = destination?.port ?? host?.port;
      if (address == null || port == null) continue;
      final target = TargetIdentityView(
        kind: address.kind,
        value: address.host,
        port: port,
        protocol: row.network,
        family: address.kind == 'domain' ? 'any' : address.kind,
      );
      final id = '$sessionKey${_idSegment(provenance.producerOpaqueId)}'
          '${provenance.producerGeneration}:${row.id}';
      final earlier = connections[id]?.observation;
      if (earlier != null && earlier.lastEventAt >= row.lastEventAt) {
        final firstResponse = earlier.lastEventAt == row.lastEventAt &&
            earlier.active &&
            row.active &&
            earlier.downloadBytes == 0 &&
            row.downloadBytes > 0;
        if (!firstResponse) continue;
      }

      final hops = runtimeResolvedPathHops(row);
      final direct = hops.lastOrNull?.toUpperCase() == 'DIRECT';
      final visited = <String>{};
      String? exitNodeId;
      for (final (index, hop) in hops.indexed) {
        if (_nonProxyAdapterNames.contains(hop.toUpperCase())) continue;
        final terminal = index == hops.length - 1;
        var node = configuredByName[hop];
        if (node == null &&
            terminal &&
            row.chain.any((name) => name.trim() == hop) &&
            hop.toUpperCase() != 'GLOBAL') {
          final observed = HomeNetworkNode._(
            name: hop,
            kind: HomeNetworkNodeKind.observedExit,
            protocol: '',
          );
          node = nodes.putIfAbsent(observed.id, () => observed);
        }
        if (node == null) continue;
        visited.add(node.id);
        if (terminal && node.kind != HomeNetworkNodeKind.group) {
          exitNodeId = node.id;
        }
      }

      connections[id] = HomeNetworkConnection._(
        id: id,
        target: target,
        observation: row,
        hops: hops,
        nodeIds: List.unmodifiable(visited),
        exitNodeId: exitNodeId,
        direct: direct,
        quality: row.suspect && !(row.active && row.downloadBytes > 0)
            ? HomeNetworkConnectionQuality.needsAttention
            : row.uploadBytes > 0 && row.downloadBytes > 0
                ? HomeNetworkConnectionQuality.twoWay
                : HomeNetworkConnectionQuality.unconfirmed,
        transfer: _transferRates(row, provenance),
      );
    }

    final successes =
        <(TargetIdentityView, String, String, String, int), int>{};
    (TargetIdentityView, String, String, String, int) path(
        HomeNetworkConnection line) {
      final row = line.observation;
      return (
        line.target,
        row.rule,
        line.hops.map(_idSegment).join(),
        row.provenance!.producerOpaqueId,
        row.provenance!.producerGeneration
      );
    }

    for (final line in connections.values) {
      if (line.quality == HomeNetworkConnectionQuality.twoWay) {
        successes.update(path(line), (at) => math.max(at, line.evidenceAt),
            ifAbsent: () => line.evidenceAt);
      }
    }
    return HomeNetworkScene._(
      List.unmodifiable(nodes.values),
      List.unmodifiable(connections.values),
      {
        for (final line in connections.values)
          if (line.quality == HomeNetworkConnectionQuality.needsAttention &&
              (successes[path(line)] ?? -1) <= line.evidenceAt)
            line.id
      },
    );
  }
}

// A length prefix allows arbitrary delimiters and Unicode in identity fields.
String _idSegment(String value) => '${value.length}:$value';

const _nonProxyAdapterNames = {
  'DIRECT',
  'REJECT',
  'REJECT-DROP',
  'COMPATIBLE',
  'PASS',
  'PASS-RULE',
};
const _nanosecondsPerSecond = 1000000000;
final _attemptIdPattern = RegExp(r'^[0-9a-f]{32}:[1-9][0-9]{0,19}$');

HomeNetworkTransfer? _transferRates(
  RuntimeObservationView observation,
  RuntimeEvidenceProvenanceView provenance,
) {
  final capture = observation.transfer;
  if (capture == null ||
      capture.nativeOwnerEpoch !=
          '${provenance.producerOpaqueId}:${provenance.producerGeneration}' ||
      !_attemptIdPattern.hasMatch(capture.attemptId) ||
      capture.windows.isEmpty ||
      capture.windows.length > 8 ||
      observation.createdAt <= 0 ||
      observation.observedAt <= 0) {
    return null;
  }

  final windows = capture.windows;
  var elapsed = 0.0;
  var peakUpload = 0.0;
  var peakDownload = 0.0;
  RuntimeTransferWindowView? previous;
  for (final (index, window) in windows.indexed) {
    if (window.sequence <= 0 ||
        window.elapsedNs <= 0 ||
        window.startedUnixNs <= 0 ||
        window.observedUnixNs <= window.startedUnixNs ||
        window.startedUnixNs ~/ _nanosecondsPerSecond < observation.createdAt ||
        window.observedUnixNs ~/ _nanosecondsPerSecond >
            observation.observedAt ||
        window.uploadStartBytes < 0 ||
        window.uploadEndBytes < window.uploadStartBytes ||
        window.uploadEndBytes > observation.uploadBytes ||
        window.downloadStartBytes < 0 ||
        window.downloadEndBytes < window.downloadStartBytes ||
        window.downloadEndBytes > observation.downloadBytes ||
        (window.terminal &&
            (observation.active ||
                index != windows.length - 1 ||
                window.observedUnixNs ~/ _nanosecondsPerSecond >
                    observation.closedAt ||
                window.uploadEndBytes != observation.uploadBytes ||
                window.downloadEndBytes != observation.downloadBytes)) ||
        (previous != null &&
            (window.sequence != previous.sequence + 1 ||
                previous.observedUnixNs != window.startedUnixNs ||
                previous.uploadEndBytes != window.uploadStartBytes ||
                previous.downloadEndBytes != window.downloadStartBytes))) {
      return null;
    }
    final seconds = window.elapsedNs / _nanosecondsPerSecond;
    elapsed += seconds;
    peakUpload = math.max(peakUpload,
        (window.uploadEndBytes - window.uploadStartBytes) / seconds);
    peakDownload = math.max(peakDownload,
        (window.downloadEndBytes - window.downloadStartBytes) / seconds);
    previous = window;
  }

  return HomeNetworkTransfer._(
    averageDownloadBytesPerSecond:
        (windows.last.downloadEndBytes - windows.first.downloadStartBytes) /
            elapsed,
    peakDownloadBytesPerSecond: peakDownload,
    averageUploadBytesPerSecond:
        (windows.last.uploadEndBytes - windows.first.uploadStartBytes) /
            elapsed,
    peakUploadBytesPerSecond: peakUpload,
    latestWindow: windows.last,
    windowCount: windows.length,
    recentDownloadRateDropped: _showsDownloadDrop(observation, windows),
  );
}

bool _showsDownloadDrop(
  RuntimeObservationView observation,
  List<RuntimeTransferWindowView> windows,
) {
  if (!observation.active ||
      windows.length < 4 ||
      observation.observedAt -
              windows.last.observedUnixNs ~/ _nanosecondsPerSecond >
          12) {
    return false;
  }
  final recent = windows.sublist(windows.length - 4);
  if (recent.any((window) => window.elapsedNs < _nanosecondsPerSecond)) {
    return false;
  }
  final earlierBytes =
      recent[1].downloadEndBytes - recent[0].downloadStartBytes;
  if (earlierBytes < 64 * 1024) return false;
  double rate(RuntimeTransferWindowView w) =>
      (w.downloadEndBytes - w.downloadStartBytes) *
      _nanosecondsPerSecond /
      w.elapsedNs;
  final earlier = earlierBytes *
      _nanosecondsPerSecond /
      (recent[0].elapsedNs + recent[1].elapsedNs);
  // Both recent windows must stay slow. At zero/near-zero progress, ongoing
  // upstream demand distinguishes a stalled transfer from an idle open socket.
  return recent.skip(2).every((w) {
    final latest = rate(w);
    return latest < earlier * .5 &&
        latest < 512 * 1024 &&
        (latest >= 1024 || w.uploadEndBytes > w.uploadStartBytes);
  });
}
