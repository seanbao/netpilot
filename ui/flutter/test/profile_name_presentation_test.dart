import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/profile/profile_name_presentation.dart';

void main() {
  test('YAML document names are portable and omit URL credentials', () {
    expect(profileYamlFileName(r'C:\profiles\CON.YML'), '_CON.yaml');
    expect(profileYamlFileName('../...'), 'profile.yaml');
    expect(profileYamlFileName('https://feed.example/private?token=fixture'),
        'feed.example.yaml');
    expect(profileYamlFileName('配置' * 60), '${'配置' * 41}配.yaml');
  });
  test('profile presentation removes only bounded technical suffixes', () {
    expect(profilePresentationName('home.yaml'), 'home');
    expect(
      profilePresentationName('netpilot-l4b-api29.YAML.TXT'),
      'netpilot-l4b-api29',
    );
    expect(profilePresentationName('family network'), 'family network');
    expect(profilePresentationName('release.v2'), 'release.v2');
    expect(profilePresentationName('.yaml'), '.yaml');
    expect(profilePresentationName('  office.json  '), 'office');
    expect(profilePresentationName(''), '');
  });
}
