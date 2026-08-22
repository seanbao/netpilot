import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/target_address_input.dart';

void main() {
  test('an address yields the canonical host and an optional port', () {
    for (final (text, host, kind, port) in [
      (' Company.Example. ', 'company.example', 'domain', null),
      ('company.example 8443', 'company.example', 'domain', 8443),
      (
        'HTTPS://Example.test/path?q=term#anchor',
        'example.test',
        'domain',
        443
      ),
      ('http://Example.test/path', 'example.test', 'domain', 80),
      ('[2001:0DB8:0:0:0:0:0:1]:9443', '2001:db8::1', 'ipv6', 9443),
      ('2001:db8::443', '2001:db8::443', 'ipv6', null),
      ('https://[::ffff:c000:211]:4443', '192.0.2.17', 'ipv4', 4443),
      ('::192.0.2.17', '::c000:211', 'ipv6', null),
    ]) {
      final parsed = TargetAddressInput.parse(text)!;
      expect((parsed.host, parsed.kind, parsed.port), (host, kind, port),
          reason: text);
    }
  });

  test('ambiguous or invalid addresses never become a check destination', () {
    for (final text in [
      '443',
      'https://',
      'http://user@example.test/path',
      'https://@example.test',
      'https://example.test:',
      'https://example.test:0',
      'https://example.test:65536',
      'https://example.test:abc',
      'http://example.test\\path',
      'ftp://example.test',
      'example.test/path',
      'https://2001:db8::1/path',
      '[fe80::1%wlan0]',
      '[example.test]:443',
      '192.0.2.17\u0000example.test',
    ]) {
      expect(TargetAddressInput.parse(text), isNull, reason: text);
    }
  });
}
