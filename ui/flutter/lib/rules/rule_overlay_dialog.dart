import 'package:flutter/material.dart';

import '../app_strings.dart';
import '../bridge/models.dart';
import '../widgets/presentation.dart';
import 'path_order_editor.dart';
import 'rule_overlay_editor.dart';

Future<RuleOverlayDraft?> showRuleOverlayDraftDialog({
  required BuildContext context,
  required RuleOverlayDraft draft,
  required List<PathRefView> availablePaths,
  bool Function()? isCurrent,
  String? title,
  String? submitLabel,
}) {
  final t = context.t;
  return showDialog<RuleOverlayDraft>(
    context: context,
    builder: (_) => RuleOverlayDialog(
      title: title ?? t.reviewRuleFromObservation,
      draft: draft,
      availablePaths: availablePaths,
      isCurrent: isCurrent,
      submitLabel: submitLabel,
    ),
  );
}

Future<RuleOverlayDraft?> showRuleOverlayEditDialog({
  required BuildContext context,
  required RuleOverlayView rule,
  required List<PathRefView> availablePaths,
  bool Function()? isCurrent,
}) {
  final t = context.t;
  return showRuleOverlayDraftDialog(
    context: context,
    title: t.editRule,
    draft: rule.toDraft(),
    availablePaths: availablePaths,
    isCurrent: isCurrent,
    submitLabel: t.editRule,
  );
}

const _matchKinds = <String>[
  'DOMAIN-SUFFIX',
  'DOMAIN',
  'DOMAIN-KEYWORD',
  'IP-CIDR',
  'IP-CIDR6',
  'MATCH',
];

const _strategies = <String>[
  'balanced',
  'latency_first',
  'bandwidth_first',
  'manual_order',
  'sticky',
];

class RuleOverlayDialog extends StatefulWidget {
  const RuleOverlayDialog({
    super.key,
    required this.title,
    required this.draft,
    required this.availablePaths,
    this.submitLabel,
    this.isCurrent,
  });

  final String title;
  final RuleOverlayDraft draft;
  final List<PathRefView> availablePaths;
  final String? submitLabel;

  /// Read-only validation supplied by the interaction owner.
  final bool Function()? isCurrent;

  @override
  State<RuleOverlayDialog> createState() => _RuleOverlayDialogState();
}

class _RuleOverlayDialogState extends State<RuleOverlayDialog> {
  late String _kind;
  late String _strategy;
  late int _cacheTtlSeconds;
  late String _pathMode;
  String? _fixedPathKey;
  late final TextEditingController _valueController;
  late final List<String> _pathKeys;
  String? _validationErrorKey;
  bool _reviewExpired = false;

  @override
  void initState() {
    super.initState();
    _kind =
        _matchKinds.contains(widget.draft.kind) ? widget.draft.kind : 'DOMAIN';
    _strategy = _strategies.contains(widget.draft.strategy)
        ? widget.draft.strategy
        : 'balanced';
    _cacheTtlSeconds = ruleCacheTtlOptions.contains(
      widget.draft.cacheTtlSeconds,
    )
        ? widget.draft.cacheTtlSeconds
        : 604800;
    _pathMode = widget.draft.fixedPath == null
        ? ruleOverlayCandidatePathMode
        : ruleOverlayFixedPathMode;
    _fixedPathKey = pathRefForKey(
          widget.draft.fixedPath?.key,
          widget.availablePaths,
        )?.key ??
        (widget.availablePaths.isEmpty
            ? null
            : widget.availablePaths.first.key);
    _valueController = TextEditingController(text: widget.draft.value);
    final draftPathKeys =
        widget.draft.candidatePaths.map((path) => path.key).toList();
    _pathKeys = draftPathKeys.isEmpty
        ? widget.availablePaths.map((path) => path.key).toList()
        : draftPathKeys;
  }

  @override
  void dispose() {
    _valueController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final textScale = MediaQuery.textScalerOf(context).scale(1);
    final stacked = MediaQuery.sizeOf(context).width < 600 || textScale > 1.2;
    final kindField = SizedBox(
      width: stacked ? double.infinity : 160,
      child: DropdownButtonFormField<String>(
        isExpanded: true,
        initialValue: _kind,
        decoration: InputDecoration(
          labelText: t.match,
          border: const OutlineInputBorder(),
        ),
        items: [
          for (final kind in _matchKinds)
            DropdownMenuItem(
              value: kind,
              child: Text(t.matchKindLabel(kind)),
            ),
        ],
        onChanged: (value) => setState(() {
          _kind = value!;
          _validationErrorKey = null;
        }),
      ),
    );
    final valueField = _kind == 'MATCH'
        ? Text(t.matchAllTrafficHint)
        : TextField(
            controller: _valueController,
            decoration: InputDecoration(
              labelText: t.ruleMatchValueLabel(_kind),
              helperText: t.ruleMatchValueHint(_kind),
              helperMaxLines: 2,
              border: const OutlineInputBorder(),
            ),
            onChanged: (_) => setState(() {
              _validationErrorKey = null;
            }),
          );
    return AlertDialog(
      scrollable: true,
      title: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        mainAxisSize: MainAxisSize.min,
        children: [
          Text(widget.title),
          if (_reviewExpired) ...[
            const SizedBox(height: 12),
            DefaultTextStyle.merge(
              style: Theme.of(context).textTheme.bodyMedium,
              child: StatusBanner(
                message: t.ruleReviewExpiredInEditor,
                isError: true,
              ),
            ),
          ],
        ],
      ),
      content: SingleChildScrollView(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 520),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              if (stacked)
                Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    kindField,
                    const SizedBox(height: 12),
                    valueField,
                  ],
                )
              else
                Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    kindField,
                    const SizedBox(width: 8),
                    Expanded(child: valueField),
                  ],
                ),
              const SizedBox(height: 8),
              Align(
                alignment: Alignment.centerLeft,
                child: Text(
                  t.rulePathMode,
                  style: Theme.of(context).textTheme.labelLarge,
                ),
              ),
              const SizedBox(height: 4),
              Align(
                alignment: Alignment.centerLeft,
                child: SegmentedButton<String>(
                  segments: [
                    ButtonSegment(
                      value: ruleOverlayCandidatePathMode,
                      icon: const Icon(Icons.route_outlined),
                      label: Text(t.candidatePathMode),
                    ),
                    ButtonSegment(
                      value: ruleOverlayFixedPathMode,
                      icon: const Icon(Icons.push_pin_outlined),
                      label: Text(t.fixedPathMode),
                    ),
                  ],
                  selected: {_pathMode},
                  onSelectionChanged: (selected) => setState(() {
                    _pathMode = selected.first;
                    _validationErrorKey = null;
                  }),
                ),
              ),
              const SizedBox(height: 8),
              if (_pathMode == ruleOverlayCandidatePathMode) ...[
                DropdownButtonFormField<String>(
                  isExpanded: true,
                  initialValue: _strategy,
                  decoration: InputDecoration(
                    labelText: t.ruleStrategy,
                    border: const OutlineInputBorder(),
                  ),
                  items: [
                    for (final strategy in _strategies)
                      DropdownMenuItem(
                        value: strategy,
                        child: Text(t.strategy(strategy)),
                      ),
                  ],
                  onChanged: (value) => setState(() => _strategy = value!),
                ),
                const SizedBox(height: 8),
                DropdownButtonFormField<int>(
                  isExpanded: true,
                  initialValue: _cacheTtlSeconds,
                  decoration: InputDecoration(
                    labelText: t.cacheTtl,
                    border: const OutlineInputBorder(),
                  ),
                  items: [
                    for (final seconds in ruleCacheTtlOptions)
                      DropdownMenuItem(
                        value: seconds,
                        child: Text(t.cacheTtlLabel(seconds)),
                      ),
                  ],
                  onChanged: (value) => setState(() {
                    if (value != null) {
                      _cacheTtlSeconds = value;
                    }
                  }),
                ),
                const SizedBox(height: 8),
                PathOrderEditor(
                  paths: widget.availablePaths,
                  selectedPaths:
                      pathRefsForKeys(_pathKeys, widget.availablePaths),
                  enabled: true,
                  onChanged: (paths) => setState(() {
                    _pathKeys
                      ..clear()
                      ..addAll(paths.map((path) => path.key));
                    _validationErrorKey = null;
                  }),
                ),
              ] else
                DropdownButtonFormField<String>(
                  initialValue: _fixedPathKey,
                  decoration: InputDecoration(
                    labelText: t.fixedPath,
                    border: const OutlineInputBorder(),
                  ),
                  items: [
                    for (final path in widget.availablePaths)
                      DropdownMenuItem(
                        value: path.key,
                        child: Text(path.label),
                      ),
                  ],
                  onChanged: (value) => setState(() {
                    _fixedPathKey = value;
                    _validationErrorKey = null;
                  }),
                ),
              if (_validationErrorKey != null) ...[
                const SizedBox(height: 8),
                StatusBanner(
                  message: _validationMessage(context),
                  isError: true,
                ),
              ],
            ],
          ),
        ),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(t.cancel),
        ),
        FilledButton(
          onPressed: _submit,
          child: Text(widget.submitLabel ?? t.addRule),
        ),
      ],
    );
  }

  void _submit() {
    if (widget.isCurrent?.call() == false) {
      setState(() => _reviewExpired = true);
      return;
    }
    final result = buildRuleOverlayDraft(
      id: widget.draft.id,
      enabled: widget.draft.enabled,
      kind: _kind,
      value: _valueController.text,
      pathMode: _pathMode,
      strategy: _strategy,
      cacheTtlSeconds: _cacheTtlSeconds,
      candidatePathKeys: _pathKeys,
      fixedPathKey: _fixedPathKey,
      availablePaths: widget.availablePaths,
    );
    final draft = result.draft;
    if (draft == null) {
      setState(() {
        _validationErrorKey = result.error?.validationKey ?? 'value';
      });
      return;
    }
    Navigator.of(context).pop(draft);
  }

  String _validationMessage(BuildContext context) {
    final t = context.t;
    return switch (_validationErrorKey) {
      'paths' => t.rulePathRequired,
      'fixed_path' => t.fixedPathRequired,
      _ => t.ruleValueRequired,
    };
  }
}
