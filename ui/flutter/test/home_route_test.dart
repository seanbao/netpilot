import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_route.dart';

void main() {
  test('HomeRoute exposes stable telemetry and advanced section indexes', () {
    expect(HomeRoute.home.index, 0);
    expect(HomeRoute.advancedProfiles.index, 1);
    expect(HomeRoute.advancedPolicy.index, 2);
    expect(HomeRoute.advancedRules.index, 3);
    expect(HomeRoute.advancedDiagnostics.index, 4);
    expect(HomeRoute.activity.index, 5);

    expect(HomeRoute.home.isAdvanced, isFalse);
    for (final route in HomeRoute.values.skip(1)) {
      expect(route.isAdvanced, isTrue);
      expect(
        HomeRoute.fromAdvancedSectionIndex(route.advancedSectionIndex),
        route,
      );
      expect(HomeRoute.fromIndex(route.index), route);
    }
  });

  test('HomeRoute rejects invalid external indexes', () {
    expect(() => HomeRoute.fromIndex(-1), throwsRangeError);
    expect(() => HomeRoute.fromIndex(6), throwsRangeError);
    expect(
      () => HomeRoute.fromAdvancedSectionIndex(-1),
      throwsRangeError,
    );
    expect(
      () => HomeRoute.fromAdvancedSectionIndex(5),
      throwsRangeError,
    );
  });
}
