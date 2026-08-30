part of 'mock_bridge.dart';

Map<String, dynamic> _mockProfile(String sourceName, String content) {
  final contentBytes = utf8.encode(content);
  return {
    'id': _mockProfileID(content),
    'source_name': sourceName,
    'config_hash': _mockProfileHash(content),
    'content_size_bytes': contentBytes.length,
    'content_sha256': 'sha256:${sha256.convert(contentBytes)}',
    'engine': 'mihomo',
    'nodes': _mockNodes(content),
    'proxy_groups': _mockGroups(content),
    'rules': const [],
    'warnings': _mockWarnings(content),
  };
}

String _mockProfileID(String content) {
  return 'mock_${content.hashCode & 0x7fffffff}';
}

String _mockProfileHash(String content) {
  return ((content.hashCode & 0x7fffffff).toRadixString(16)).padLeft(12, '0');
}

List<String> _mockWarnings(String content) {
  if (!content.contains('unsupported-demo')) {
    return const [];
  }
  return const ['skip proxy "unsupported-demo": unsupported type "tuic"'];
}

String _mockCompiledConfig(String content) {
  final groups = _mockGroups(content);
  final nodes = _mockNodes(content);
  final defaultPath = _mockDefaultPath(nodes: nodes, groups: groups);
  final lines = <String>[
    'mode: rule',
    'log-level: info',
    'allow-lan: false',
    'tun:',
    '  enable: false',
    '  stack: system',
    '  mtu: 9000',
    '  auto-route: false',
    '  strict-route: false',
    '  auto-detect-interface: false',
    '  dns-hijack:',
    '    - any:53',
    '    - tcp://any:53',
    'dns:',
    '  enable: true',
    '  enhanced-mode: fake-ip',
    '  nameserver:',
    '    - 223.5.5.5',
    'proxies:',
  ];
  for (final node in nodes) {
    final name = _mockYamlScalar(node['display_name']!);
    if (node['type'] == 'vmess') {
      lines.addAll([
        '  - name: $name',
        '    type: vmess',
        '    server: example.invalid',
        '    port: 443',
        '    uuid: 00000000-0000-0000-0000-000000000001',
        '    alterId: 0',
        '    cipher: auto',
      ]);
    } else {
      lines.addAll([
        '  - name: $name',
        '    type: ss',
        '    server: example.invalid',
        '    port: 443',
        '    cipher: aes-128-gcm',
        '    password: mock-password',
      ]);
    }
  }
  lines.add('proxy-groups:');
  for (final group in groups) {
    lines.addAll([
      '  - name: ${_mockYamlScalar(group['name']!)}',
      '    type: ${group['name'] == 'AUTO' ? 'url-test' : 'select'}',
      '    proxies:',
      for (final node in nodes)
        '      - ${_mockYamlScalar(node['display_name']!)}',
      '      - DIRECT',
    ]);
  }
  lines.addAll([
    'rules:',
    '  - ${_mockYamlScalar('DOMAIN-SUFFIX,fixed.example,AUTO')}',
    '  - ${_mockYamlScalar('MATCH,$defaultPath')}',
  ]);
  return '${lines.join('\n')}\n';
}

Map<String, dynamic> _mockMihomoExecutionSummary(String content) {
  final groups = _mockGroups(content);
  final nodes = _mockNodes(content);
  return {
    'tun_execution_mode': 'host_external_fd',
    'host_auto_route_enabled': true,
    'host_strict_route_enabled': true,
    'config_tun_enabled': false,
    'config_auto_route_enabled': false,
    'config_strict_route_enabled': false,
    'config_route_auto_detect_interface_enabled': false,
    'dns_hijack_enabled': true,
    'tun_stack': 'system',
    'tun_mtu': 9000,
    'route_rule_count': 2,
    'proxy_count': nodes.length,
    'proxy_group_count': groups.length,
    'first_match_rule_target': _mockDefaultPath(nodes: nodes, groups: groups),
  };
}

String _mockDefaultPath({
  required List<Map<String, String>> nodes,
  required List<Map<String, dynamic>> groups,
}) {
  return groups.any((group) => group['name'] == 'SELECT')
      ? 'SELECT'
      : groups.isNotEmpty
          ? groups.first['name']!
          : nodes.isNotEmpty
              ? nodes.first['display_name']!
              : 'DIRECT';
}

String _mockYamlScalar(String value) => "'${value.replaceAll("'", "''")}'";

List<Map<String, String>> _mockNodes(String content) {
  final nodes = <Map<String, String>>[];
  var inProxies = false;
  String? currentName;
  for (final rawLine in content.split('\n')) {
    final line = rawLine.trim();
    if (line == 'proxies:') {
      inProxies = true;
      continue;
    }
    if (line == 'proxy-groups:') {
      break;
    }
    if (!inProxies) {
      continue;
    }
    if (line.startsWith('- name:')) {
      currentName = line.substring('- name:'.length).trim();
      continue;
    }
    if (currentName != null && line.startsWith('type:')) {
      final type = line.substring('type:'.length).trim();
      nodes.add({
        'id': 'mock_$currentName',
        'engine': 'mihomo',
        'type': type,
        'display_name': currentName,
        'endpoint_hash': 'mock',
      });
      currentName = null;
    }
  }
  return nodes;
}

Map<String, dynamic> _emptyUiPreferences() {
  return {
    'smart_routing': true,
    'language': 'zh',
  };
}

TunnelStatusView _emptyMockTunnelStatus() => TunnelStatusView(
      lifecycle: TunnelLifecycleView(
        state: TunnelLifecycleStateView.stopped,
        session: const TunnelSessionIdentityView.absent(),
        hostStateVersion: HostStateVersionView(
          lineage: _mockHostStateLineage,
          generation: _mockHostGeneration,
        ),
        artifactApply: const TunnelArtifactApplyView.notRequired(),
      ),
      runtime: const TunnelRuntimeView(
        transition: TunnelTransitionView(
          phase: TunnelTransitionPhaseView.idle,
        ),
      ),
    );

HostDiagnosticsView _emptyMockHostDiagnostics() => HostDiagnosticsView(
      app: const HostApplicationDiagnosticsView(
        applicationId: 'app.netpilot.android',
        versionName: '0.1.0',
        versionCode: 1,
      ),
      ui: const UiHostDiagnosticsView(
        currentSession: UiSessionDiagnosticsView(
          startedAt: 0,
          lastHeartbeatAt: 0,
          lastForegroundAt: 0,
          heartbeatCount: 0,
          lastHeartbeatGapMs: 0,
          maxHeartbeatGapMs: 0,
          lastEventLoopLagMs: 0,
          maxEventLoopLagMs: 0,
          maxForegroundGapMs: 0,
          busy: false,
          runtimeRefreshInProgress: false,
          startupSelfTestInProgress: false,
          exportDiagnosticsInProgress: false,
          cleanShutdown: false,
          endedAt: 0,
          sinceLastForegroundMs: 0,
        ),
        currentFrames: UiFrameDiagnosticsView(
          frameCount: 0,
          slowFrameCount: 0,
          frozenFrameCount: 0,
          maxBuildMs: 0,
          maxRasterMs: 0,
          maxTotalMs: 0,
          lastSlowFrameAt: 0,
        ),
        currentInput: PointerInputDiagnosticsView(
          pointerDownCount: 0,
          pointerUpCount: 0,
          pointerCancelCount: 0,
          lastPointerDownAt: 0,
          lastPointerUpAt: 0,
          lastPointerCancelAt: 0,
          lastPointerAt: 0,
          lastPointerAgeMs: 0,
        ),
        watchdog: UiWatchdogDiagnosticsView(
          stallCount: 0,
          lastStallAt: 0,
          lastStallAgeMs: 0,
          maxStallAgeMs: 0,
        ),
        telemetryOwner: UiTelemetryOwnerDiagnosticsView(
          state: UiTelemetryOwnerStateView.open,
          ownerGeneration: 1,
        ),
      ),
      platform: AndroidHostDiagnosticsView(
        os: const AndroidOsDiagnosticsView(sdkInt: 35, release: '15'),
        device: AndroidDeviceDiagnosticsView(
          manufacturer: 'Mock',
          model: 'Pixel',
          brand: 'mock',
          supportedAbis: ['arm64-v8a'],
        ),
        batteryOptimization: AndroidBatteryOptimizationStateView.notExempt,
        mainLooper: const AndroidMainLooperDiagnosticsView(
          sessionStartedAt: 1000,
          lastPingAt: 2400,
          lastAckAt: 2401,
          pending: false,
          pendingLagMs: 0,
          lastLagMs: 1,
          maxLagMs: 3,
          stallCount: 0,
          lastStallAt: 0,
          lastStallLagMs: 0,
        ),
        nativeInput: const PointerInputDiagnosticsView(
          pointerDownCount: 0,
          pointerUpCount: 0,
          pointerCancelCount: 0,
          lastPointerDownAt: 0,
          lastPointerUpAt: 0,
          lastPointerCancelAt: 0,
          lastPointerAt: 0,
          lastPointerAgeMs: 0,
        ),
        previousNativeInput: const PointerInputDiagnosticsView(
          pointerDownCount: 0,
          pointerUpCount: 0,
          pointerCancelCount: 0,
          lastPointerAt: 0,
          lastPointerAgeMs: 0,
        ),
      ),
    );

List<Map<String, dynamic>> _mockGroups(String content) {
  final groups = <Map<String, dynamic>>[];
  var inGroups = false;
  var readingProxies = false;
  for (final rawLine in content.split('\n')) {
    final line = rawLine.trim();
    if (line == 'proxy-groups:') {
      inGroups = true;
      continue;
    }
    if (line == 'rules:') {
      break;
    }
    if (!inGroups) {
      continue;
    }
    if (line.startsWith('- name:')) {
      groups.add({
        'name': line.substring('- name:'.length).trim(),
        'type': 'select',
        'proxies': <String>[],
      });
      readingProxies = false;
    } else if (groups.isNotEmpty && line.startsWith('type:')) {
      groups.last['type'] = line.substring('type:'.length).trim();
    } else if (groups.isNotEmpty && line.startsWith('default-selected:')) {
      groups.last['default_selected'] =
          line.substring('default-selected:'.length).trim();
    } else if (groups.isNotEmpty && line.startsWith('proxies:')) {
      final inline = line.substring('proxies:'.length).trim();
      readingProxies = inline.isEmpty;
      if (inline.startsWith('[') && inline.endsWith(']') && inline != '[]') {
        groups.last['proxies'] = inline
            .substring(1, inline.length - 1)
            .split(',')
            .map((name) => name.trim())
            .toList();
      }
    } else if (readingProxies && line.startsWith('- ')) {
      (groups.last['proxies'] as List<String>).add(line.substring(2).trim());
    } else if (line.isNotEmpty && !line.startsWith('#')) {
      readingProxies = false;
      if (groups.isNotEmpty &&
          (line.startsWith('use:') ||
              RegExp(r'^include-all(?:-providers|-proxies)?:\s*true$')
                  .hasMatch(line))) {
        groups.last['dynamic_members'] = true;
      }
    }
  }
  return groups;
}

List<Map<String, dynamic>> _limitedMockList(
  List<Map<String, dynamic>> values,
  int limit,
) {
  if (limit > 0 && values.length > limit) {
    return values.sublist(values.length - limit);
  }
  return values;
}

List<Map<String, dynamic>> _filterMockObservationsForLogLevel(
  List<Map<String, dynamic>> values,
  String logLevel,
) {
  switch (normalizeRuntimeLogLevel(logLevel)) {
    case 'debug':
      return values;
    case 'info':
      return values.where((value) {
        return value['suspect'] == true ||
            (value['reason'] as String? ?? '').trim().isNotEmpty ||
            (value['state'] as String? ?? '').trim().toLowerCase() == 'closed';
      }).toList();
    default:
      return values.where((value) {
        return value['suspect'] == true ||
            (value['reason'] as String? ?? '').trim().isNotEmpty;
      }).toList();
  }
}

List<Map<String, dynamic>> _filterMockMetricSamplesForLogLevel(
  List<Map<String, dynamic>> values,
  String logLevel,
) {
  switch (normalizeRuntimeLogLevel(logLevel)) {
    case 'debug':
    case 'info':
      return values;
    default:
      return values.where((value) {
        return value['success'] != true ||
            (value['failure_reason'] as String? ?? '').trim().isNotEmpty;
      }).toList();
  }
}
