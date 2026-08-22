import 'dart:async';
import 'package:flutter/material.dart';
import '../activity/target_evidence_presentation.dart';
import '../design/connection_controls.dart';
import 'persistent_repair_draft_store.dart';
import 'persistent_repair_draft_session.dart';

/// This page has no route mutation or preview client. It can only save text,
/// discard its exact document, or return to the observed target workflow.
class PersistentRepairDraftEditorPage extends StatefulWidget {
  const PersistentRepairDraftEditorPage(
      {super.key,
      required this.store,
      required this.draft,
      required this.connectionControlsBuilder});
  final PersistentRepairDraftStore store;
  final PersistentRepairDraft draft;
  final ConnectionControlsBuilder connectionControlsBuilder;
  @override
  State<PersistentRepairDraftEditorPage> createState() =>
      _PersistentRepairDraftEditorPageState();
}

class _PersistentRepairDraftEditorPageState
    extends State<PersistentRepairDraftEditorPage> with WidgetsBindingObserver {
  late final PersistentRepairDraftSession _session;
  final _fields = List.generate(4, (_) => TextEditingController());
  PersistentRepairDraft? _base;
  bool _custom = false,
      _closing = false,
      _allowPop = false,
      _invalid = false,
      _missing = false;
  String text(String zh, String en) => targetText(context, zh, en);
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    _session = PersistentRepairDraftSession(
        widget.store, widget.draft.profileId, widget.draft.target)
      ..addListener(_changed);
    _load();
  }

  void _changed() {
    if (mounted) setState(() {});
  }

  Future<void> _load() async {
    try {
      final value = await _session.load();
      if (!mounted) return;
      setState(() {
        _base = value;
        _missing = value == null;
        if (value != null) {
          _custom = value.customScope;
          for (var i = 0; i < 4; i++) {
            _fields[i].text = value.fields[i];
          }
        }
      });
    } catch (_) {
      _changed();
    }
  }

  void _edit() {
    final base = _base;
    if (base == null || _closing) return;
    try {
      final value = PersistentRepairDraft(
          profileId: base.profileId,
          configurationRevision: base.configurationRevision,
          target: base.target,
          selectedPath: base.scopedRecipe == null ? base.selectedPath : null,
          scopedRecipe: base.scopedRecipe,
          fields: _fields.map((v) => v.text).toList(),
          customScope: _custom,
          writeId: PersistentRepairDraft.newWriteId(),
          updatedAtMs: DateTime.now().millisecondsSinceEpoch);
      _invalid = false;
      unawaited(_session.update(value).then((_) {}));
    } catch (_) {
      _invalid = true;
    }
    _changed();
  }

  Future<void> _close({bool resume = false}) async {
    if (_closing) return;
    setState(() => _closing = true);
    final saved = _missing || !_invalid && await _session.flush();
    if (!mounted) return;
    if (saved) {
      setState(() => _allowPop = true);
      Navigator.pop(context, resume);
    } else {
      setState(() => _closing = false);
    }
  }

  Future<void> _discard() async {
    final yes = await showDialog<bool>(
        context: context,
        builder: (context) => connectionAwareDialog(context,
            controlsBuilder: widget.connectionControlsBuilder,
            child: AlertDialog(
                title: Text(text('删除这份草稿？', 'Delete this draft?')),
                content: Text(text('只删除编辑内容，已应用的修复不受影响。',
                    'Only these edits are deleted. Applied repairs are unaffected.')),
                actions: [
                  TextButton(
                      onPressed: () => Navigator.pop(context, false),
                      child: Text(text('取消', 'Cancel'))),
                  TextButton(
                      onPressed: () => Navigator.pop(context, true),
                      child: Text(text('删除草稿', 'Delete draft')))
                ])));
    if (yes != true || !mounted) return;
    setState(() => _closing = true);
    try {
      await _session.discard();
      if (mounted) {
        setState(() => _allowPop = true);
        Navigator.pop(context, false);
      }
    } catch (_) {
      if (mounted) setState(() => _closing = false);
    }
  }

  Future<void> _leaveUnsaved() async {
    final yes = await showDialog<bool>(
        context: context,
        builder: (context) => connectionAwareDialog(context,
            controlsBuilder: widget.connectionControlsBuilder,
            child: AlertDialog(
                title: Text(text('放弃未保存的修改？', 'Discard unsaved changes?')),
                content: Text(text('最后成功保存的草稿会保留。',
                    'The last successfully saved draft remains.')),
                actions: [
                  TextButton(
                      onPressed: () => Navigator.pop(context, false),
                      child: Text(text('继续编辑', 'Keep editing'))),
                  TextButton(
                      onPressed: () => Navigator.pop(context, true),
                      child: Text(text('退出页面', 'Leave page')))
                ])));
    if (yes == true && mounted) {
      setState(() => _allowPop = true);
      Navigator.pop(context, false);
    }
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state != AppLifecycleState.resumed && _session.initialized) {
      unawaited(_session.flush().then((_) {}));
    }
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _session.removeListener(_changed);
    _session.dispose();
    for (final field in _fields) {
      field.dispose();
    }
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => PopScope<bool>(
      canPop: _allowPop,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) unawaited(_close());
      },
      child: Scaffold(
          appBar: AppBar(title: Text(text('编辑修复草稿', 'Edit repair draft'))),
          bottomNavigationBar: SafeArea(
              top: false,
              child: widget.connectionControlsBuilder(context,
                  localOperationInProgress: _closing, compact: true)),
          body: ListView(padding: const EdgeInsets.all(20), children: [
            Text(widget.draft.target.value,
                style: Theme.of(context).textTheme.headlineSmall),
            const SizedBox(height: 8),
            Text(text('这里只保留编辑内容。请在原应用重新访问，再查看目标记录并对照线路；完成后可继续审阅这份草稿。',
                'This page saves edits only. Retry in the original app, open the target record and compare routes, then review this draft.')),
            const SizedBox(height: 16),
            if (_session.loading) const LinearProgressIndicator(),
            if (_missing)
              Text(text('这份草稿已被删除，请返回刷新列表。',
                  'This draft was deleted. Go back and refresh the list.')),
            if (_session.error != null || _invalid) ...[
              Text(text('尚未保存。存储异常、输入过长或另一页面的修改需要先处理。',
                  'Not saved. Check storage, input size or changes from another editor.')),
              TextButton(
                  onPressed: _session.initialized
                      ? () async {
                          await _session.flush();
                        }
                      : _load,
                  child: Text(text('重试', 'Retry'))),
              TextButton(
                  onPressed: _leaveUnsaved,
                  child: Text(text('退出，保留已保存草稿', 'Leave with saved draft'))),
            ] else if (_base != null)
              Text(_session.saving
                  ? text('正在保存草稿…', 'Saving draft…')
                  : text('草稿已保存', 'Draft saved')),
            if (_base != null) ...[
              SwitchListTile(
                  contentPadding: EdgeInsets.zero,
                  title: Text(text('自定义匹配范围', 'Custom scope')),
                  value: _custom,
                  onChanged: _closing
                      ? null
                      : (v) {
                          setState(() => _custom = v);
                          _edit();
                        }),
              if (_custom)
                ...List.generate(
                    4,
                    (i) => Padding(
                        padding: const EdgeInsets.only(bottom: 12),
                        child: TextField(
                            key: ValueKey('repair-draft-field-$i'),
                            controller: _fields[i],
                            enabled: !_closing,
                            minLines: 1,
                            maxLines: 4,
                            decoration: InputDecoration(
                                helperMaxLines: 3,
                                labelText: [
                                  text('完整域名', 'Exact domains'),
                                  text('域名后缀', 'Domain suffixes'),
                                  text('地址段（CIDR）', 'Address prefixes (CIDR)'),
                                  text('订阅中已有的地址集名称',
                                      'Existing address provider names')
                                ][i],
                                helperText: text('每行一个；未完成的输入也可保留',
                                    'One per line; incomplete input can be saved')),
                            onChanged: (_) => _edit()))),
              Wrap(spacing: 12, runSpacing: 8, children: [
                FilledButton(
                    onPressed: _closing ? null : () => _close(resume: true),
                    child: Text(
                        text('查看目标并重新对照', 'Open target and compare again'))),
                OutlinedButton(
                    onPressed: _closing ? null : () => _close(),
                    child: Text(text('保存并返回', 'Save and return'))),
                TextButton(
                    onPressed: _closing ? null : _discard,
                    child: Text(text('删除草稿', 'Delete draft')))
              ]),
            ]
          ])));
}
