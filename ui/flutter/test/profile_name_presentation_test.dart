import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/profile/profile_name_presentation.dart';

void main() {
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
