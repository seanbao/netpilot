class CompiledRuntimeRuleReportEntry {
  const CompiledRuntimeRuleReportEntry({
    required this.index,
    required this.source,
    required this.sourceId,
    required this.layer,
    required this.rollback,
    required this.sourceResolved,
    required this.sourceStale,
    required this.sourceActionAvailable,
    required this.sourceRecord,
  });

  final int index;
  final String source;
  final String sourceId;
  final String layer;
  final String rollback;
  final bool? sourceResolved;
  final bool? sourceStale;
  final bool? sourceActionAvailable;
  final String sourceRecord;

  bool get hasSourceState =>
      sourceResolved != null ||
      sourceStale != null ||
      sourceActionAvailable != null ||
      sourceRecord.isNotEmpty;
}

class DiagnosticReportConsistencyIssue {
  const DiagnosticReportConsistencyIssue({
    required this.index,
    required this.code,
    required this.message,
  });

  final int index;
  final String code;
  final String message;
}

Map<String, String> parseDiagnosticReportFields(String report) {
  final fields = <String, String>{};
  for (final rawLine in report.split('\n')) {
    final line = rawLine.trim();
    if (line.isEmpty) {
      continue;
    }
    final separator = line.indexOf('=');
    if (separator <= 0) {
      continue;
    }
    fields[line.substring(0, separator)] = line.substring(separator + 1);
  }
  return fields;
}

List<CompiledRuntimeRuleReportEntry> compiledRuntimeRuleReportEntries(
  String report,
) {
  final fields = parseDiagnosticReportFields(report);
  final indexes = <int>{};
  final pattern = RegExp(r'^compile_runtime_rule_(\d+)_');
  for (final key in fields.keys) {
    final match = pattern.firstMatch(key);
    if (match == null) {
      continue;
    }
    final index = int.tryParse(match.group(1) ?? '');
    if (index != null && index > 0) {
      indexes.add(index);
    }
  }
  final ordered = indexes.toList()..sort();
  return [
    for (final index in ordered)
      CompiledRuntimeRuleReportEntry(
        index: index,
        source: fields[_ruleKey(index, 'source')] ?? '',
        sourceId: fields[_ruleKey(index, 'source_id')] ?? '',
        layer: fields[_ruleKey(index, 'layer')] ?? '',
        rollback: fields[_ruleKey(index, 'rollback')] ?? '',
        sourceResolved: _boolField(fields[_ruleKey(index, 'source_resolved')]),
        sourceStale: _boolField(fields[_ruleKey(index, 'source_stale')]),
        sourceActionAvailable:
            _boolField(fields[_ruleKey(index, 'source_action_available')]),
        sourceRecord: fields[_ruleKey(index, 'source_record')] ?? '',
      ),
  ];
}

List<DiagnosticReportConsistencyIssue>
    compiledRuntimeRuleSourceConsistencyIssues(String report) {
  final issues = <DiagnosticReportConsistencyIssue>[];
  for (final entry in compiledRuntimeRuleReportEntries(report)) {
    void add(String code, String message) {
      issues.add(
        DiagnosticReportConsistencyIssue(
          index: entry.index,
          code: code,
          message: message,
        ),
      );
    }

    if (entry.sourceId.isEmpty && entry.hasSourceState) {
      add('source_state_without_source_id',
          'source state fields require a source_id');
    }

    if (entry.sourceResolved == true) {
      if (entry.sourceActionAvailable != true) {
        add('resolved_without_action',
            'resolved sources must expose an available action');
      }
      if (entry.sourceStale == true) {
        add('resolved_and_stale', 'a source cannot be both resolved and stale');
      }
      if (entry.sourceRecord.isEmpty) {
        add('resolved_without_record',
            'resolved sources must include source_record');
      }
    }

    if (entry.sourceStale == true) {
      if (entry.sourceResolved == true) {
        add('stale_and_resolved', 'stale sources must not be resolved');
      }
      if (entry.sourceActionAvailable == true) {
        add('stale_with_action', 'stale sources must not expose actions');
      }
      if (entry.sourceRecord.isNotEmpty) {
        add('stale_with_record',
            'stale sources must not include source_record');
      }
      if (entry.rollback == 'none') {
        add('stale_without_rollback',
            'stale sources must be actionable compiled rules');
      }
    }

    if (entry.sourceActionAvailable == true && entry.sourceResolved != true) {
      add('action_without_resolved',
          'available source actions require a resolved source');
    }

    if (entry.sourceRecord == 'decision_cache') {
      if (entry.layer != 'decision_cache') {
        add('decision_cache_record_layer_mismatch',
            'decision cache source records require decision_cache layer');
      }
      if (entry.rollback != 'clear_cache') {
        add('decision_cache_record_rollback_mismatch',
            'decision cache source records require clear_cache rollback');
      }
    }

    if (entry.sourceRecord == 'rule_overlay') {
      if (entry.layer != 'fixed_overlay' && entry.layer != 'rule_overlay') {
        add('rule_overlay_record_layer_mismatch',
            'rule overlay source records require fixed_overlay or rule_overlay layer');
      }
      if (entry.rollback != 'edit_rule') {
        add('rule_overlay_record_rollback_mismatch',
            'rule overlay source records require edit_rule rollback');
      }
    }
  }
  return issues;
}

Map<String, String> compiledRuntimeRuleSourceSummaryFields(String report) {
  final fields = parseDiagnosticReportFields(report);
  final entries = compiledRuntimeRuleReportEntries(report);
  final issues = [
    ...compiledRuntimeRuleSourceConsistencyIssues(report),
  ];
  final declaredRules = int.tryParse(fields['compile_runtime_rules'] ?? '');
  if (declaredRules != null && declaredRules != entries.length) {
    issues.insert(
      0,
      DiagnosticReportConsistencyIssue(
        index: 0,
        code: 'compiled_runtime_rule_count_mismatch',
        message:
            'declared $declaredRules compiled runtime rules but found ${entries.length} source entries',
      ),
    );
  }

  final status = issues.isNotEmpty
      ? 'inconsistent'
      : entries.isEmpty
          ? 'none'
          : 'ok';
  final summary = <String, String>{
    'compiled_rule_source_status': status,
    'compiled_rule_source_entries': '${entries.length}',
    'compiled_rule_source_issue_count': '${issues.length}',
  };
  if (declaredRules != null) {
    summary['compiled_rule_source_declared'] = '$declaredRules';
  }
  if (status == 'inconsistent') {
    summary['compiled_rule_source_interpretation'] =
        'compiled runtime rule source fields are inconsistent';
    summary['compiled_rule_source_next_action'] =
        'inspect source_id, source_resolved, source_stale, source_record, layer, and rollback fields before trusting rule rollback actions';
  } else if (status == 'ok') {
    summary['compiled_rule_source_interpretation'] =
        'compiled runtime rule source fields are internally consistent';
  } else {
    summary['compiled_rule_source_interpretation'] =
        'no compiled runtime rule source fields were exported';
  }
  for (var i = 0; i < issues.length; i += 1) {
    final prefix = 'compiled_rule_source_issue_${i + 1}';
    final issue = issues[i];
    summary['${prefix}_rule'] = '${issue.index}';
    summary['${prefix}_code'] = issue.code;
    summary['${prefix}_message'] = issue.message;
  }
  return summary;
}

String _ruleKey(int index, String suffix) {
  return 'compile_runtime_rule_${index}_$suffix';
}

bool? _boolField(String? value) {
  return switch (value) {
    'true' => true,
    'false' => false,
    _ => null,
  };
}
