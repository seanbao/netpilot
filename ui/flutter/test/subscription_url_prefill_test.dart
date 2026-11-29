import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/subscription_url_prefill.dart';

void main() {
  test('direct HTTPS prefill preserves the entered URL', () {
    for (final url in [
      'https://feed.example/订阅?token=a+b%2Bc',
      'HTTPS://feed.example/Work.yml',
      'https://host.example:443/work.yml',
    ]) {
      expect(parseInstallLinkPrefillInput(url), isNull);
      expect(parseSubscriptionPrefillInput('  $url  '),
          (url: url, suggestedName: null));
    }
  });

  test('both install schemes decode components once and preserve literal plus',
      () {
    const encoded =
        'https%3A%2F%2Ffeed.example%2F配置%3Fkey%3Da+b%2Bc%252Bd%26group%3D1';
    const url = 'https://feed.example/配置?key=a+b+c%2Bd&group=1';
    for (final scheme in ['clash', 'NetPilot', 'CLASH']) {
      final link =
          '$scheme://install-config/?name=%20旅%E8%A1%8C+1%20&url=$encoded';
      expect(parseInstallLinkPrefillInput(link),
          (url: url, suggestedName: '旅行+1'));
      expect(parseSubscriptionPrefillInput(link),
          (url: url, suggestedName: '旅行+1'));
      expect(
          parseSubscriptionPrefillInput(
              '$scheme://install-config?url=$encoded'),
          (url: url, suggestedName: null));
    }
  });

  test('the optional name is single-line and bounded in UTF-8 bytes', () {
    const url = 'https://feed.example/work';
    const link = 'clash://install-config?url=$url';
    final limit = '旅' * 85 + 'A';
    expect(parseSubscriptionPrefillInput('$link&name=$limit')?.suggestedName,
        limit);
    for (final name in [
      '$limit!',
      'line%0Abreak',
      '%0Dleading',
      '%7F',
      '%C2%85',
      'x%E2%80%A8y',
      'x%E2%80%A9y',
      '%FF',
      '%20',
      'first&name=second',
    ]) {
      expect(parseSubscriptionPrefillInput('$link&name=$name'),
          (url: url, suggestedName: null));
    }
  });

  test('malformed, ambiguous and oversized inputs cannot become candidates',
      () {
    const url = 'https://feed.example/work';
    const link = 'clash://install-config?url=$url';
    for (final input in [
      'notes',
      'http://example.com/profile.yaml',
      'https://example.com:8443/profile.yaml',
      'clash://install-config?url=http://example.com/profile.yaml',
      'netpilot://install-config?url=http%3A%2F%2Fexample.com%2Fprofile.yaml',
      'https://a.example\nhttps://b.example',
      'file:///config.yml',
      'clash://install-config?name=only',
      '$link&url=',
      '$link&url',
      '$link&url=$url',
      '$link#',
      '$link#outer',
      '$link&name=%G0',
      '$link&other=%',
      '$link&name=%0',
      'clash://install-config?url=%FF',
      'clash://install-config?url=https%253A%252F%252Ffeed.example',
      'clash://install-config?url=https://feed.example/%25GG',
      'clash://install-config?url=https://feed.example/%23fragment',
      'clash://install-config?url=https://u%40feed.example',
      'clash://install-config?url=https://feed.example/%0A',
      'clash://install-config?url=https://feed.example:65536/',
      for (final authority in [
        'elsewhere',
        'INSTALL-CONFIG',
        'install-config:80',
        'user@install-config',
        'install-config@x',
        'install-config/path'
      ])
        'netpilot://$authority?url=$url',
      'other://install-config?url=$url',
      'https://feed.example/${'a' * 4096}',
      'https://feed.example/${'旅' * 1400}',
      '$link&extra=${'a' * maxSubscriptionPrefillInputLength}',
      url.padLeft(maxSubscriptionPrefillInputLength + 1),
    ]) {
      expect(parseSubscriptionPrefillInput(input), isNull);
    }
    expect(
        parseSubscriptionPrefillInput(
                link.padRight(maxSubscriptionPrefillInputLength))
            ?.url,
        url);
  });
}
