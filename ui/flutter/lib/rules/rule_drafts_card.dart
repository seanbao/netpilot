import 'package:flutter/material.dart';

import '../activity/target_evidence_presentation.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../design/connection_controls.dart';
import 'persistent_repair_draft_store.dart';
import 'persistent_repair_drafts_card.dart';
import 'rule_draft_store.dart';

/// One inbox for local working documents. Reading or opening a draft grants no
/// route authority; the existing editors retain their review and write fences.
class RuleDraftsCard extends StatefulWidget {
  const RuleDraftsCard({
    super.key,
    required this.store,
    required this.profileId,
    required this.configurationRevision,
    required this.busy,
    required this.onResume,
    this.repairStore,
    this.connectionControlsBuilder,
    this.onContinue,
    this.refreshRevision = 0,
    this.hideWhenEmpty = false,
  });
  final RuleDraftStore? store;
  final String profileId;
  final String configurationRevision;
  final bool busy;
  final Future<void> Function(RuleOverlayDraft)? onResume;
  final PersistentRepairDraftStore? repairStore;
  final ConnectionControlsBuilder? connectionControlsBuilder;
  final ValueChanged<PersistentRepairDraft>? onContinue;
  final int refreshRevision;
  final bool hideWhenEmpty;

  @override
  State<RuleDraftsCard> createState() => _RuleDraftsCardState();
}

class _RuleDraftsCardState extends State<RuleDraftsCard> {
  Future<List<RuleDraftRecord>>? _rules;
  Future<List<PersistentRepairDraft>>? _repairs;
  int _generation = 0;
  bool? _routeCurrent;
  String text(String zh, String en) => targetText(context, zh, en);

  @override
  void initState() {
    super.initState();
    _reload();
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final current = ModalRoute.isCurrentOf(context) ?? true;
    final returned = _routeCurrent == false && current;
    _routeCurrent = current;
    // Editors may be opened by another section of this page. Re-read before
    // rendering its returned frame, even when configuration has not changed.
    if (returned) _reload();
  }

  @override
  void didUpdateWidget(RuleDraftsCard old) {
    super.didUpdateWidget(old);
    if (old.profileId != widget.profileId ||
        old.store != widget.store ||
        old.repairStore != widget.repairStore ||
        old.configurationRevision != widget.configurationRevision ||
        old.refreshRevision != widget.refreshRevision) {
      _reload();
    }
  }

  void _reload() {
    _generation++;
    _rules = widget.store == null
        ? null
        : _read(() => widget.store!.list(widget.profileId));
    _repairs = widget.repairStore == null
        ? null
        : _read(() => widget.repairStore!.list(widget.profileId));
  }

  Future<List<T>> _read<T>(Future<List<T>> Function() read) {
    final future = Future<List<T>>.sync(read);
    // A refresh can fail before the next frame subscribes FutureBuilder.
    // Observe immediately, while leaving the original failed future intact
    // so the corresponding source is still rendered as unavailable.
    future.then<void>((_) {}, onError: (Object _, StackTrace __) {});
    return future;
  }

  Future<void> _openRepair(PersistentRepairDraft draft) async {
    final profile = widget.profileId;
    final revision = widget.configurationRevision;
    final store = widget.repairStore!;
    final controls = widget.connectionControlsBuilder!;
    final resume = await Navigator.of(context).push<bool>(MaterialPageRoute(
        builder: (_) => PersistentRepairDraftEditorPage(
            store: store, draft: draft, connectionControlsBuilder: controls)));
    if (!mounted ||
        profile != widget.profileId ||
        revision != widget.configurationRevision ||
        store != widget.repairStore) {
      return;
    }
    setState(_reload);
    if (resume == true) widget.onContinue?.call(draft);
  }

  Widget _readState(String source, bool failed) => ListTile(
        leading: Icon(failed ? Icons.error_outline : Icons.hourglass_empty),
        title: Text(failed
            ? text('未能读取$source', 'Could not load $source')
            : text('正在读取$source…', 'Loading $source…')),
        subtitle: failed
            ? Text(
                text('已保存内容保留，请重试。', 'Saved content is retained. Try again.'))
            : null,
        trailing: failed
            ? TextButton(
                onPressed: () => setState(_reload),
                child: Text(context.t.retry))
            : null,
      );

  @override
  Widget build(BuildContext context) => FutureBuilder<List<RuleDraftRecord>>(
        future: _rules,
        builder: (context, rules) => FutureBuilder<List<PersistentRepairDraft>>(
          future: _repairs,
          builder: (context, repairs) {
            final rulesReady = _rules == null ||
                (rules.connectionState == ConnectionState.done &&
                    !rules.hasError);
            final repairsReady = _repairs == null ||
                (repairs.connectionState == ConnectionState.done &&
                    !repairs.hasError);
            // FutureBuilder retains old data during replacement. Never show it
            // as the next profile's draft list or as a successful empty read.
            final ruleRecords = _rules != null && rulesReady
                ? rules.data!
                    .where((r) => r.profileId == widget.profileId)
                    .toList()
                : <RuleDraftRecord>[];
            final repairRecords = _repairs != null && repairsReady
                ? repairs.data!
                    .where((r) => r.profileId == widget.profileId)
                    .toList()
                : <PersistentRepairDraft>[];
            ruleRecords.sort((a, b) => b.updatedAtMs.compareTo(a.updatedAtMs));
            repairRecords
                .sort((a, b) => b.updatedAtMs.compareTo(a.updatedAtMs));
            final loading = (_rules != null &&
                    rules.connectionState != ConnectionState.done) ||
                (_repairs != null &&
                    repairs.connectionState != ConnectionState.done);
            final canResumeRule = !widget.busy &&
                widget.configurationRevision.isNotEmpty &&
                widget.onResume != null;
            final canResumeRepair = !widget.busy &&
                widget.connectionControlsBuilder != null &&
                widget.onContinue != null;
            if (widget.hideWhenEmpty &&
                rulesReady &&
                repairsReady &&
                ruleRecords.isEmpty &&
                repairRecords.isEmpty) {
              return const SizedBox.shrink();
            }
            return Card(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  ListTile(
                    title: Text(text('待继续的草稿', 'Drafts to continue'),
                        style: Theme.of(context).textTheme.titleMedium),
                    trailing: IconButton(
                        tooltip: text('刷新草稿', 'Refresh drafts'),
                        onPressed: loading ? null : () => setState(_reload),
                        icon: const Icon(Icons.refresh_rounded, size: 20)),
                  ),
                  if (!rulesReady)
                    _readState(text('规则草稿', 'rule drafts'), rules.hasError),
                  if (!repairsReady)
                    _readState(text('修复草稿', 'repair drafts'), repairs.hasError),
                  if (rulesReady &&
                      repairsReady &&
                      ruleRecords.isEmpty &&
                      repairRecords.isEmpty)
                    Padding(
                      padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
                      child: Text(text('暂无未完成的草稿', 'No unfinished drafts')),
                    ),
                  for (final record in ruleRecords)
                    ListTile(
                      leading: const Icon(Icons.rule_outlined),
                      title: Text('${record.input.kind} ${record.input.value}',
                          maxLines: 2, overflow: TextOverflow.ellipsis),
                      subtitle: Text(widget.configurationRevision.isEmpty
                          ? context.t.ruleDraftRevisionUnavailable
                          : text(
                              '规则草稿 · 继续编辑', 'Rule draft · Continue editing')),
                      trailing: const Icon(Icons.chevron_right),
                      enabled: canResumeRule,
                      onTap: !canResumeRule
                          ? null
                          : () async {
                              final generation = _generation;
                              await widget.onResume!(record.input);
                              if (mounted && generation == _generation) {
                                setState(_reload);
                              }
                            },
                    ),
                  for (final draft in repairRecords)
                    ListTile(
                      leading: const Icon(Icons.healing_outlined),
                      title: Text(draft.target.value,
                          maxLines: 2, overflow: TextOverflow.ellipsis),
                      subtitle: Text(
                          '${draft.target.protocol.toUpperCase()} ${draft.target.port} · ${text('修复草稿，需重新对照线路', 'Repair draft; compare routes again')}'),
                      trailing: const Icon(Icons.chevron_right),
                      enabled: canResumeRepair,
                      onTap: canResumeRepair ? () => _openRepair(draft) : null,
                    ),
                ],
              ),
            );
          },
        ),
      );
}
