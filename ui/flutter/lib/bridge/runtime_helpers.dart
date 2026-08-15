import 'dart:convert';

const runtimePreviewObservationLimit = 40;
const runtimePreviewMetricSampleLimit = 40;
const runtimePreviewChangeHistoryLimit = 20;
const runtimeBridgeObservationHardLimit = 200;
const runtimeBridgeMetricSampleHardLimit = 200;
const runtimeBridgeChangeHistoryHardLimit = 50;

String normalizeRuntimeLogLevel(String? value) {
  return switch (value?.trim().toLowerCase()) {
    'debug' => 'debug',
    'info' => 'info',
    _ => 'error',
  };
}

String normalizePathProbeError(String value) {
  final trimmed = value.trim();
  if (trimmed.isEmpty || !trimmed.startsWith('{')) {
    return trimmed;
  }
  final decoded = _tryDecodeJson(trimmed);
  if (decoded is! Map) {
    return trimmed;
  }
  for (final key in const ['message', 'error']) {
    final detail = decoded[key];
    if (detail is String && detail.trim().isNotEmpty) {
      return _canonicalPathProbeError(detail.trim());
    }
  }
  return _canonicalPathProbeError(trimmed);
}

int boundedRuntimeBridgeLimit(
  int? requested, {
  required int defaultLimit,
  required int hardLimit,
}) {
  final value = requested ?? defaultLimit;
  if (value <= 0) {
    return hardLimit;
  }
  return value > hardLimit ? hardLimit : value;
}

String _canonicalPathProbeError(String value) {
  final trimmed = value.trim();
  if (trimmed == 'An error occurred in the delay test') {
    return 'probe URL unreachable through this path';
  }
  return trimmed;
}

Object? _tryDecodeJson(String value) {
  try {
    return jsonDecode(value);
  } catch (_) {
    return null;
  }
}
