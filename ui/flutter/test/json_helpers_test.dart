import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/bridge/json_helpers.dart';

void main() {
  test('jsonMapList accepts raw map lists and skips non-map entries', () {
    expect(
      jsonMapList([
        {'a': 1},
        {'b': 'two'},
        'ignored',
      ]),
      [
        {'a': 1},
        {'b': 'two'},
      ],
    );
    expect(jsonMapList('not a list'), isEmpty);
  });

  test('jsonStringList accepts only string entries', () {
    expect(jsonStringList(['a', 1, 'b', null]), ['a', 'b']);
    expect(jsonStringList({'a': 1}), isEmpty);
  });

  test('jsonInt handles common numeric bridge shapes', () {
    expect(jsonInt(12), 12);
    expect(jsonInt(12.4), 12);
    expect(jsonInt(12.5), 13);
    expect(jsonInt('42'), 42);
    expect(jsonInt('bad'), 0);
    expect(jsonInt(null), 0);
  });

  test('jsonDouble handles common numeric bridge shapes', () {
    expect(jsonDouble(12), 12.0);
    expect(jsonDouble(12.5), 12.5);
    expect(jsonDouble('3.14'), 3.14);
    expect(jsonDouble('bad'), 0);
    expect(jsonDouble(null), 0);
  });
}
