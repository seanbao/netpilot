enum HomeRoute {
  home,
  advancedProfiles,
  advancedPolicy,
  advancedRules,
  advancedDiagnostics,
  activity;

  bool get isAdvanced => this != HomeRoute.home;

  HomeRoute get primaryDestination => switch (this) {
        HomeRoute.home => HomeRoute.home,
        HomeRoute.activity ||
        HomeRoute.advancedDiagnostics =>
          HomeRoute.activity,
        _ => HomeRoute.advancedProfiles,
      };

  bool get isSecondary => this != primaryDestination;

  int get primaryDestinationIndex => switch (primaryDestination) {
        HomeRoute.home => 0,
        HomeRoute.activity => 1,
        _ => 2,
      };

  // Drill-down destinations follow their workspace for directional navigation.
  int get navigationOrder => switch (this) {
        HomeRoute.home => 0,
        HomeRoute.activity => 1,
        HomeRoute.advancedDiagnostics => 2,
        HomeRoute.advancedProfiles => 3,
        HomeRoute.advancedPolicy => 4,
        HomeRoute.advancedRules => 5,
      };

  int get advancedSectionIndex => switch (this) {
        HomeRoute.home => 0,
        HomeRoute.advancedProfiles => 0,
        HomeRoute.advancedPolicy => 1,
        HomeRoute.advancedRules => 2,
        HomeRoute.advancedDiagnostics => 3,
        HomeRoute.activity => 4,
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
        4 => HomeRoute.activity,
        _ => throw RangeError.range(
            value,
            0,
            4,
            'value',
            'invalid advanced workspace section index',
          ),
      };
}
