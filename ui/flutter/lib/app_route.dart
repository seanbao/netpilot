enum HomeRoute {
  home,
  advancedProfiles,
  advancedPolicy,
  advancedRules,
  advancedDiagnostics;

  bool get isAdvanced => this != HomeRoute.home;

  int get advancedSectionIndex => switch (this) {
        HomeRoute.home => 0,
        HomeRoute.advancedProfiles => 0,
        HomeRoute.advancedPolicy => 1,
        HomeRoute.advancedRules => 2,
        HomeRoute.advancedDiagnostics => 3,
      };

  static HomeRoute fromIndex(int value) {
    if (value < 0 || value >= HomeRoute.values.length) {
      throw RangeError.range(
        value,
        0,
        HomeRoute.values.length - 1,
        'value',
        'invalid HomeRoute index',
      );
    }
    return HomeRoute.values[value];
  }

  static HomeRoute fromAdvancedSectionIndex(int value) => switch (value) {
        0 => HomeRoute.advancedProfiles,
        1 => HomeRoute.advancedPolicy,
        2 => HomeRoute.advancedRules,
        3 => HomeRoute.advancedDiagnostics,
        _ => throw RangeError.range(
            value,
            0,
            3,
            'value',
            'invalid advanced workspace section index',
          ),
      };
}
