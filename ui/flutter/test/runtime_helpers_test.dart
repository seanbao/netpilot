import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/runtime_helpers.dart';

void main() {
  test('normalizeRuntimeLogLevel accepts only supported runtime levels', () {
    expect(normalizeRuntimeLogLevel('debug'), 'debug');
    expect(normalizeRuntimeLogLevel(' INFO '), 'info');
    expect(normalizeRuntimeLogLevel('trace'), 'error');
    expect(normalizeRuntimeLogLevel(null), 'error');
  });

  test('normalizePathProbeError unwraps bridge JSON error messages', () {
    expect(
      normalizePathProbeError(
          '{"message":"An error occurred in the delay test"}'),
      'probe URL unreachable through this path',
    );
    expect(
      normalizePathProbeError('{"error":"timeout"}'),
      'timeout',
    );
    expect(normalizePathProbeError(' timeout '), 'timeout');
    expect(normalizePathProbeError('{broken'), '{broken');
  });

  test('boundedRuntimeBridgeLimit clamps request sizes', () {
    expect(
      boundedRuntimeBridgeLimit(null, defaultLimit: 20, hardLimit: 200),
      20,
    );
    expect(
      boundedRuntimeBridgeLimit(0, defaultLimit: 20, hardLimit: 200),
      200,
    );
    expect(
      boundedRuntimeBridgeLimit(500, defaultLimit: 20, hardLimit: 200),
      200,
    );
    expect(
      boundedRuntimeBridgeLimit(80, defaultLimit: 20, hardLimit: 200),
      80,
    );
  });
}
