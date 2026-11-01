part of 'desktop_control_v1_transport.dart';

/// Presentation-only inspections over the authenticated desktop connection.
mixin DesktopRuntimeInspections implements NetPilotRuntimeInspections {
  Map<String, Object?>? _lanConsent;
  DesktopProxySnapshot? get latestSnapshot;

  @override
  Future<LiveConnectionTelemetrySnapshot?> readLiveConnectionTelemetry(
      String ownerEpoch,
      {RuntimeEvidenceOwner? owner}) async {
    final snapshot = latestSnapshot;
    return snapshot != null && snapshot.owner == ownerEpoch
        ? snapshot.telemetry
        : null;
  }

  Future<Object?> exchangeInspection(
      String channel, Map<String, Object?> request,
      {Duration timeout = const Duration(seconds: 12)});

  @override
  Future<String?> readSelectorProbeNetwork() async {
    try {
      final reply = await exchangeInspection('S', {'network_only': true});
      if (reply case {'network': final String network}
          when network.isNotEmpty) {
        return network;
      }
    } catch (_) {
      // A lost daemon cannot confirm cached measurements.
    }
    return null;
  }

  @override
  Future<SelectorGroupProbe?> probeSelectorGroup({
    required RuntimeEvidenceOwner owner,
    required String groupName,
    required LiveSelectorGroupView group,
    required String ownerEpoch,
    required BigInt proxyRevision,
    required String url,
    required int timeoutMs,
    required String expected,
  }) async {
    if (group.name != groupName ||
        group.effectiveMembers.isEmpty ||
        group.effectiveMembers.length > 256 ||
        proxyRevision <= BigInt.zero) {
      return null;
    }
    final budget = timeoutMs.clamp(1000, 15000);
    final waves = (group.effectiveMembers.length + 15) ~/ 16;
    final batchMs = (waves * budget).clamp(budget, 30000);
    final Object? reply;
    try {
      reply = await exchangeInspection(
          'S',
          {
            'owner_epoch': ownerEpoch,
            'profile_id': owner.profileId,
            'group': groupName,
            'proxy_revision': proxyRevision.toString(),
            'selected': group.now,
            'members': group.effectiveMembers,
            'url': url,
            'expected': expected,
            'timeout_ms': budget,
          },
          timeout: Duration(milliseconds: batchMs + 5000));
    } on TimeoutException {
      return null;
    } on FormatException {
      return null;
    } on StateError {
      return null;
    } on SocketException {
      return null;
    }
    if (reply
        case {
          'owner_epoch': final String epoch,
          'group': final String name,
          'results': final Map results,
          'network': final String network
        }
        when epoch == ownerEpoch &&
            name == groupName &&
            results.length == group.effectiveMembers.length) {
      final delays = <String, int?>{};
      for (final member in group.effectiveMembers) {
        final value = results[member];
        if (value is! int || value < -1) return null;
        delays[member] = value < 0 ? null : value;
      }
      return (
        selectors: LiveSelectorGroupsView(
            tunnelRunning: true,
            ownerEpoch: epoch,
            proxyRevision: proxyRevision,
            groups: {groupName: group}),
        delays: delays,
        network: network.isEmpty ? null : network
      );
    }
    return null;
  }

  @override
  Future<LiveConnectionCloseResult> closeConnection(RuntimeEvidenceOwner owner,
      String producerEpoch, String observationId) async {
    try {
      return switch (await exchangeInspection('K', {
        'owner_epoch': producerEpoch,
        'profile_id': owner.profileId,
        'id': observationId
      })) {
        {'status': 'closed'} => LiveConnectionCloseResult.closed,
        {'status': 'not_found'} => LiveConnectionCloseResult.alreadyClosed,
        _ => LiveConnectionCloseResult.failed,
      };
    } catch (_) {
      return LiveConnectionCloseResult.failed;
    }
  }

  @override
  Future<LiveConnectionsCloseResult> closeAllConnections(
      String ownerEpoch) async {
    try {
      final reply = await exchangeInspection(
          'K', {'owner_epoch': ownerEpoch, 'all': true});
      return switch (reply) {
        {'status': 'closed', 'closed_count': final int count} when count >= 0 =>
          LiveConnectionsCloseResult.closed,
        _ => LiveConnectionsCloseResult.error,
      };
    } catch (_) {
      return LiveConnectionsCloseResult.error;
    }
  }

  @override
  Future<SubscriptionQuotaView?> readSubscriptionQuota(
      String profile, String source) async {
    try {
      return decodeSubscriptionQuota(await exchangeInspection('U', {
        'action': 'read',
        'profile_id': profile,
        'source_url_sha256': source
      }));
    } catch (_) {
      return null;
    }
  }

  @override
  Future<void> clearSubscriptionQuota(String profile, String source) async {
    if (await exchangeInspection('U', {
          'action': 'clear',
          'profile_id': profile,
          'source_url_sha256': source
        }) !=
        true) {
      throw StateError('Desktop subscription quota clear failed');
    }
  }

  @override
  Future<AndroidLanProxyOutcome> readLanProxyStatus() => _lanSharing(null);

  @override
  Future<AndroidLanProxyOutcome> setLanProxySharing(bool enabled) =>
      _lanSharing(enabled);

  Future<AndroidLanProxyOutcome> _lanSharing(bool? enabled) async {
    try {
      // Bind the click to the interface and owner offered by the last read.
      if (enabled != null && _lanConsent == null) {
        final current = await readLanProxyStatus();
        if (enabled || current.failure != null) return current;
      }
      final consent = _lanConsent;
      if (enabled != null && consent == null) {
        return (status: null, failure: AndroidLanProxyFailure.unavailable);
      }
      final reply = await exchangeInspection(
          'L',
          enabled == null
              ? {'action': 'status'}
              : {'action': 'set', 'enabled': enabled, 'consent': consent});
      if (reply case {'consent': final Map<String, Object?> consent}) {
        final status = decodeLanProxyStatus(reply);
        if (status != null) {
          _lanConsent = consent;
          return (status: status, failure: null);
        }
      }
    } on TimeoutException {
      return (status: null, failure: AndroidLanProxyFailure.timeout);
    } catch (_) {
      // Keep the last consent for retries until the daemon confirms its state.
    }
    return (status: null, failure: AndroidLanProxyFailure.unavailable);
  }
}
