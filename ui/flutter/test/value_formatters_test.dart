import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/diagnostics/value_formatters.dart';

void main() {
  test('formats durations with compact units', () {
    expect(formatDurationMs(999), '999ms');
    expect(formatDurationMs(1000), '1s');
    expect(formatDurationMs(1499), '1s');
    expect(formatDurationMs(1500), '2s');
    expect(formatDurationMs(59 * 1000), '59s');
    expect(formatDurationMs(60 * 1000), '1m 0s');
    expect(formatDurationMs(125 * 1000), '2m 5s');
  });

  test('formats ratio percentages without noisy decimals', () {
    expect(formatPercentRatio(1), '100%');
    expect(formatPercentRatio(0.9995), '100%');
    expect(formatPercentRatio(0.5), '50%');
    expect(formatPercentRatio(0.1234), '12.3%');
  });

  test('formats throughput with decimal SI units', () {
    expect(formatThroughputBps(999), '999 bps');
    expect(formatThroughputBps(1000), '1.0 Kbps');
    expect(formatThroughputBps(1530), '1.5 Kbps');
    expect(formatThroughputBps(2 * 1000 * 1000), '2.0 Mbps');
  });

  test('formats byte counts with binary units', () {
    expect(formatByteCount(1023), '1023 B');
    expect(formatByteCount(1024), '1.0 KB');
    expect(formatByteCount(1536), '1.5 KB');
    expect(formatByteCount(2 * 1024 * 1024), '2.0 MB');
  });

  test('formats expiry relative to injected clock', () {
    final now = DateTime.fromMillisecondsSinceEpoch(1000 * 1000);
    expect(formatExpiresIn(999, expiredLabel: 'expired', now: now), 'expired');
    expect(formatExpiresIn(1000, expiredLabel: 'expired', now: now), 'expired');
    expect(formatExpiresIn(1001, expiredLabel: 'expired', now: now), '1m');
    expect(formatExpiresIn(3600, expiredLabel: 'expired', now: now), '44m');
    expect(formatExpiresIn(4600, expiredLabel: 'expired', now: now), '1h');
    expect(formatExpiresIn(90000, expiredLabel: 'expired', now: now), '2d');
  });

  test('formats local timestamps to minute precision', () {
    final value = DateTime(2026, 7, 7, 10, 24, 59);
    final unixSeconds = value.millisecondsSinceEpoch ~/ 1000;

    expect(formatUnixTimestampMinute(unixSeconds), '2026-07-07 10:24');
  });

  test('shortens hashes after trimming whitespace', () {
    expect(shortHash(' abcdef '), 'abcdef');
    expect(shortHash('1234567890abcdef'), '1234567890ab');
    expect(shortHash('1234567890abcdef', length: 8), '12345678');
  });
}
