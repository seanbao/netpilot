import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/diagnostics/diagnostic_report_parser.dart';

void main() {
  test('parses key value diagnostics and compiled rule source fields', () {
    const report = '''
NetPilot diagnostics
compile_runtime_rules=2
compile_runtime_rule_1_source=decision_cache
compile_runtime_rule_1_source_id=cache-1
compile_runtime_rule_1_source_resolved=true
compile_runtime_rule_1_source_stale=false
compile_runtime_rule_1_source_action_available=true
compile_runtime_rule_1_source_record=decision_cache
compile_runtime_rule_1_layer=decision_cache
compile_runtime_rule_1_rollback=clear_cache
compile_runtime_rule_2_source=fixed_overlay
compile_runtime_rule_2_source_id=missing-rule
compile_runtime_rule_2_source_resolved=false
compile_runtime_rule_2_source_stale=true
compile_runtime_rule_2_source_action_available=false
compile_runtime_rule_2_layer=fixed_overlay
compile_runtime_rule_2_rollback=edit_rule
''';

    final fields = parseDiagnosticReportFields(report);
    final entries = compiledRuntimeRuleReportEntries(report);
    final issues = compiledRuntimeRuleSourceConsistencyIssues(report);

    expect(fields['compile_runtime_rules'], '2');
    expect(entries, hasLength(2));
    expect(entries.first.sourceId, 'cache-1');
    expect(entries.first.sourceResolved, isTrue);
    expect(entries.first.sourceRecord, 'decision_cache');
    expect(entries.last.sourceId, 'missing-rule');
    expect(entries.last.sourceStale, isTrue);
    expect(issues, isEmpty);
  });

  test('flags inconsistent resolved source fields', () {
    const report = '''
compile_runtime_rule_1_source=decision_cache
compile_runtime_rule_1_source_id=cache-1
compile_runtime_rule_1_source_resolved=true
compile_runtime_rule_1_source_stale=true
compile_runtime_rule_1_source_action_available=false
compile_runtime_rule_1_layer=decision_cache
compile_runtime_rule_1_rollback=clear_cache
''';

    final codes = compiledRuntimeRuleSourceConsistencyIssues(report)
        .map((issue) => issue.code)
        .toSet();

    expect(codes, contains('resolved_without_action'));
    expect(codes, contains('resolved_and_stale'));
    expect(codes, contains('resolved_without_record'));
    expect(codes, contains('stale_and_resolved'));
  });

  test('flags stale sources with record or action fields', () {
    const report = '''
compile_runtime_rule_1_source=fixed_overlay
compile_runtime_rule_1_source_id=overlay-1
compile_runtime_rule_1_source_resolved=false
compile_runtime_rule_1_source_stale=true
compile_runtime_rule_1_source_action_available=true
compile_runtime_rule_1_source_record=rule_overlay
compile_runtime_rule_1_layer=fixed_overlay
compile_runtime_rule_1_rollback=edit_rule
''';

    final codes = compiledRuntimeRuleSourceConsistencyIssues(report)
        .map((issue) => issue.code)
        .toSet();

    expect(codes, contains('stale_with_action'));
    expect(codes, contains('stale_with_record'));
    expect(codes, contains('action_without_resolved'));
  });

  test('flags source record layer and rollback mismatches', () {
    const report = '''
compile_runtime_rule_1_source=decision_cache
compile_runtime_rule_1_source_id=cache-1
compile_runtime_rule_1_source_resolved=true
compile_runtime_rule_1_source_stale=false
compile_runtime_rule_1_source_action_available=true
compile_runtime_rule_1_source_record=decision_cache
compile_runtime_rule_1_layer=fixed_overlay
compile_runtime_rule_1_rollback=edit_rule
compile_runtime_rule_2_source=fixed_overlay
compile_runtime_rule_2_source_id=overlay-1
compile_runtime_rule_2_source_resolved=true
compile_runtime_rule_2_source_stale=false
compile_runtime_rule_2_source_action_available=true
compile_runtime_rule_2_source_record=rule_overlay
compile_runtime_rule_2_layer=decision_cache
compile_runtime_rule_2_rollback=clear_cache
''';

    final codes = compiledRuntimeRuleSourceConsistencyIssues(report)
        .map((issue) => issue.code)
        .toSet();

    expect(codes, contains('decision_cache_record_layer_mismatch'));
    expect(codes, contains('decision_cache_record_rollback_mismatch'));
    expect(codes, contains('rule_overlay_record_layer_mismatch'));
    expect(codes, contains('rule_overlay_record_rollback_mismatch'));
  });

  test('builds stable summary fields for offline diagnostics', () {
    const report = '''
compile_runtime_rules=1
compile_runtime_rule_1_source=decision_cache
compile_runtime_rule_1_source_id=cache-1
compile_runtime_rule_1_source_resolved=true
compile_runtime_rule_1_source_stale=false
compile_runtime_rule_1_source_action_available=true
compile_runtime_rule_1_source_record=decision_cache
compile_runtime_rule_1_layer=decision_cache
compile_runtime_rule_1_rollback=clear_cache
''';

    final fields = compiledRuntimeRuleSourceSummaryFields(report);

    expect(fields['compiled_rule_source_status'], 'ok');
    expect(fields['compiled_rule_source_declared'], '1');
    expect(fields['compiled_rule_source_entries'], '1');
    expect(fields['compiled_rule_source_issue_count'], '0');
    expect(
      fields['compiled_rule_source_interpretation'],
      'compiled runtime rule source fields are internally consistent',
    );
  });

  test('summary flags declared rule count mismatches', () {
    const report = '''
compile_runtime_rules=2
compile_runtime_rule_1_source=decision_cache
compile_runtime_rule_1_source_id=cache-1
compile_runtime_rule_1_source_resolved=true
compile_runtime_rule_1_source_stale=false
compile_runtime_rule_1_source_action_available=true
compile_runtime_rule_1_source_record=decision_cache
compile_runtime_rule_1_layer=decision_cache
compile_runtime_rule_1_rollback=clear_cache
''';

    final fields = compiledRuntimeRuleSourceSummaryFields(report);

    expect(fields['compiled_rule_source_status'], 'inconsistent');
    expect(fields['compiled_rule_source_declared'], '2');
    expect(fields['compiled_rule_source_entries'], '1');
    expect(fields['compiled_rule_source_issue_count'], '1');
    expect(
      fields['compiled_rule_source_issue_1_code'],
      'compiled_runtime_rule_count_mismatch',
    );
    expect(fields['compiled_rule_source_issue_1_rule'], '0');
  });
}
