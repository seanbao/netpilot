String formatDurationMs(int milliseconds) {
  if (milliseconds < 1000) {
    return '${milliseconds}ms';
  }
  final seconds = (milliseconds / 1000).round();
  if (seconds < 60) {
    return '${seconds}s';
  }
  final minutes = seconds ~/ 60;
  final remainder = seconds % 60;
  return '${minutes}m ${remainder}s';
}

String formatPercentRatio(double value) {
  final percent = value * 100;
  if (percent >= 99.95 || percent == percent.roundToDouble()) {
    return '${percent.round()}%';
  }
  return '${percent.toStringAsFixed(1)}%';
}

String formatThroughputBps(int bps) {
  if (bps >= 1000 * 1000) {
    return '${(bps / 1000 / 1000).toStringAsFixed(1)} Mbps';
  }
  if (bps >= 1000) {
    return '${(bps / 1000).toStringAsFixed(1)} Kbps';
  }
  return '$bps bps';
}

String formatByteCount(int bytes) {
  if (bytes >= 1024 * 1024) {
    return '${(bytes / 1024 / 1024).toStringAsFixed(1)} MB';
  }
  if (bytes >= 1024) {
    return '${(bytes / 1024).toStringAsFixed(1)} KB';
  }
  return '$bytes B';
}

String formatExpiresIn(
  int unixSeconds, {
  required String expiredLabel,
  DateTime? now,
}) {
  final nowSeconds = (now ?? DateTime.now()).millisecondsSinceEpoch ~/ 1000;
  final remaining = unixSeconds - nowSeconds;
  if (remaining <= 0) {
    return expiredLabel;
  }
  if (remaining < 3600) {
    return '${(remaining / 60).ceil()}m';
  }
  if (remaining < 86400) {
    return '${(remaining / 3600).ceil()}h';
  }
  return '${(remaining / 86400).ceil()}d';
}

String formatUnixTimestampMinute(int unixSeconds) {
  final value = DateTime.fromMillisecondsSinceEpoch(unixSeconds * 1000);
  String two(int input) => input.toString().padLeft(2, '0');
  return '${value.year}-${two(value.month)}-${two(value.day)} '
      '${two(value.hour)}:${two(value.minute)}';
}

String shortHash(String hash, {int length = 12}) {
  final cleaned = hash.trim();
  if (cleaned.length <= length) {
    return cleaned;
  }
  return cleaned.substring(0, length);
}
