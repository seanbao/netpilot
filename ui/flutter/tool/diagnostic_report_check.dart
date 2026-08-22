// ignore_for_file: avoid_print

import 'dart:io';

import 'package:netpilot/diagnostics/diagnostic_report_parser.dart';

void main(List<String> args) {
  if (args.length != 1) {
    stderr.writeln('usage: dart run tool/diagnostic_report_check.dart <file>');
    exitCode = 64;
    return;
  }

  final file = File(args.single);
  if (!file.existsSync()) {
    stderr.writeln('diagnostic report not found: ${args.single}');
    exitCode = 66;
    return;
  }

  final report = file.readAsStringSync();
  final fields = compiledRuntimeRuleSourceSummaryFields(report);
  for (final entry in fields.entries) {
    print('${entry.key}=${_singleLineValue(entry.value)}');
  }
}

String _singleLineValue(String value) {
  return value
      .replaceAll('\r', ' ')
      .replaceAll('\n', ' ')
      .replaceAll('=', ':')
      .trim();
}
