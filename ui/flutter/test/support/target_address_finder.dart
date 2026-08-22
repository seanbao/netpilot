import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/target_evidence_presentation.dart';

Finder targetAddressFinder(String endpoint) {
  final host = endpoint.startsWith('[')
      ? endpoint.substring(1, endpoint.lastIndexOf(']'))
      : endpoint.substring(0, endpoint.lastIndexOf(':'));
  return find.descendant(
      of: find.byWidgetPredicate((widget) =>
          widget is TargetAddress && targetEndpoint(widget.target) == endpoint),
      matching: find.text(host));
}
