import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/diagnostics/domain_filter.dart';

void main() {
  test('normalizes domains, URLs, ports, and leading dots', () {
    expect(domainFilterHost('https://www.google.com/search?q=x'),
        'www.google.com');
    expect(domainFilterHost('google.com:443'), 'google.com');
    expect(domainFilterHost('.qq.com'), 'qq.com');
    expect(domainFilterHost(' [2001:db8::1] '), '2001:db8::1');
  });

  test('builds stable unique filter terms', () {
    expect(domainFilterTerms(' https://www.google.com/path '),
        ['https://www.google.com/path', 'www.google.com']);
    expect(domainFilterTerms('google'), ['google']);
  });

  test('classifies keyword queries without treating IPs as keywords', () {
    expect(isKeywordDomainQuery('google'), isTrue);
    expect(isKeywordDomainQuery('www.google.com'), isFalse);
    expect(isKeywordDomainQuery('1.2.3.4'), isFalse);
  });

  test('matches probe hosts and parent domain terms', () {
    expect(
      domainHostMatchesTerms(
        'https://www.google.com/generate_204',
        ['google.com'],
      ),
      isTrue,
    );
    expect(
      domainHostMatchesTerms(
        'google.com',
        ['www.google.com'],
      ),
      isTrue,
    );
    expect(
      domainHostMatchesTerms(
        'https://www.google.com/generate_204',
        ['baidu.com'],
      ),
      isFalse,
    );
  });
}
