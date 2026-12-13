import 'dart:convert';

import 'package:crypto/crypto.dart';
import 'package:flutter/material.dart';

import '../app_strings.dart';
import '../activity/target_evidence_presentation.dart';
import '../bridge/daily_use_models.dart';
import '../bridge/control_v1_transport.dart' show writePlatformClipboardText;
import '../bridge/models.dart';
import '../design/atlas_sections.dart';
import '../design/connection_controls.dart';
import '../profile/profile_empty_panel.dart';
import '../design/experience_components.dart';
import '../profile/profile_name_presentation.dart';
import 'persistent_repair_draft_store.dart';
import 'rule_draft_store.dart';

/// Local working documents have no profile or rule mutation authority here.
class LocalDraftsPage extends StatefulWidget {
  const LocalDraftsPage(
      {super.key,
      required this.client,
      required this.profiles,
      required this.connectionControlsBuilder});
  final DailyUseClientPort client;
  final List<ProfileSummaryView> profiles;
  final ConnectionControlsBuilder connectionControlsBuilder;
  @override
  State<LocalDraftsPage> createState() => _LocalDraftsPageState();
}

class _LocalDraftsPageState extends State<LocalDraftsPage> {
  List<RuleDraftMetadataView>? _entries;
  bool _loading = false, _failed = false;
  int _epoch = 0;
  String text(String zh, String en) => targetText(context, zh, en);
  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void didUpdateWidget(LocalDraftsPage old) {
    super.didUpdateWidget(old);
    if (old.client != widget.client) _load();
  }

  Future<void> _load() async {
    final epoch = ++_epoch;
    setState(() {
      _loading = true;
      _failed = false;
      _entries = null;
    });
    try {
      final entries = await widget.client.ruleDraftMetadata();
      if (!mounted || epoch != _epoch) return;
      setState(() => _entries = entries);
    } catch (_) {
      if (mounted && epoch == _epoch) setState(() => _failed = true);
    } finally {
      if (mounted && epoch == _epoch) setState(() => _loading = false);
    }
  }

  String _ownerName(String id) {
    final matches = widget.profiles.where((p) => p.id == id).toList();
    return matches.length == 1
        ? profilePresentationName(matches.single.sourceName)
        : text('原配置当前不可用', 'Original profile unavailable');
  }

  String _savedTime(int timestamp) {
    try {
      final date = DateTime.fromMillisecondsSinceEpoch(timestamp).toLocal();
      return '${MaterialLocalizations.of(context).formatCompactDate(date)} · ${TimeOfDay.fromDateTime(date).format(context)}';
    } catch (_) {
      return text('时间不可用', 'Time unavailable');
    }
  }

  Future<void> _open(RuleDraftMetadataView entry) async {
    final client = widget.client;
    await Navigator.of(context).push<void>(MaterialPageRoute(
        builder: (_) => _LocalDraftDetailPage(
            client: client,
            metadata: entry,
            ownerName: _ownerName(entry.profileId),
            connectionControlsBuilder: widget.connectionControlsBuilder)));
    if (mounted && client == widget.client) await _load();
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final entries = _entries;
    final note = AtlasNote(
      text('草稿保存在本机', 'Saved on this device'),
      text('删除配置后，草稿仍会保留。你可以查看、复制或丢弃草稿。要应用规则，请回到原配置重新审阅。',
          'Drafts remain here after you delete a profile. View, copy or discard them here. To apply a rule, review it in its original profile.'),
    );
    return Scaffold(
      appBar: AppBar(
        backgroundColor: colors.surface,
        shape: const Border(),
        title: Text(text('本机草稿', 'Local drafts'),
            style: theme.textTheme.headlineSmall),
        actions: [
          IconButton(
              tooltip: text('刷新草稿', 'Refresh drafts'),
              onPressed: _loading ? null : _load,
              icon: const Icon(Icons.refresh_rounded)),
        ],
      ),
      bottomNavigationBar: ConnectionActionDock(
          controls: widget.connectionControlsBuilder(context,
              localOperationInProgress: false, compact: true)),
      body: SafeArea(child: ExperiencePageContent(
        child: LayoutBuilder(builder: (context, bounds) {
          final layout = AtlasPageLayout(bounds.maxWidth);
          final width = bounds.maxWidth - layout.inset * 2;
          final split =
              layout.split && MediaQuery.textScalerOf(context).scale(1) <= 1.5;
          final gap = SizedBox(height: layout.gap);
          return ListView(
            padding: layout.padding.copyWith(top: layout.gap),
            children: [
              if (_loading)
                ExperienceLoadFeedback(
                    label: text('正在读取草稿…', 'Loading drafts…'))
              else if (_failed)
                ExperienceMessage(
                  icon: Icons.sync_problem_rounded,
                  title: text('未能读取本机草稿，已保存内容保留。请重试。',
                      'Local drafts could not be loaded. Saved content is retained. Try again.'),
                  action: TextButton.icon(
                      onPressed: _load,
                      icon: const Icon(Icons.refresh),
                      label: Text(text('重试', 'Retry'))),
                )
              else if (entries != null && entries.isEmpty)
                Wrap(spacing: layout.gap, runSpacing: layout.gap, children: [
                  SizedBox(
                    width: split ? (width - layout.gap) * .55 : width,
                    child: ProfileEmptyPanel(
                      icon: Icons.edit_note_rounded,
                      title: text('暂无未完成的草稿', 'No unfinished drafts'),
                      body: text('保存的规则草稿和修复草稿会显示在这里。',
                          'Saved rule and repair drafts will appear here.'),
                      action: FilledButton.tonalIcon(
                          onPressed: _load,
                          icon: const Icon(Icons.sync_rounded),
                          label: Text(text('重新检查', 'Check again'))),
                    ),
                  ),
                  SizedBox(
                      width: split ? (width - layout.gap) * .45 : width,
                      child: note),
                ])
              else if (entries != null) ...[
                note,
                gap,
                Text(
                    text('共 ${entries.length} 份草稿（最多 256 份）',
                        '${entries.length} drafts (capacity: 256)'),
                    style: theme.textTheme.titleMedium),
                gap,
                for (var i = 0; i < entries.length; i += split ? 2 : 1) ...[
                  Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
                    Expanded(child: _entry(entries[i], layout)),
                    if (split) ...[
                      SizedBox(width: layout.gap),
                      Expanded(
                          child: i + 1 < entries.length
                              ? _entry(entries[i + 1], layout)
                              : const SizedBox.shrink()),
                    ],
                  ]),
                  gap,
                ],
              ],
            ],
          );
        }),
      )),
    );
  }

  Widget _entry(RuleDraftMetadataView entry, AtlasPageLayout layout) {
    final repair = isPersistentRepairDraftKey(entry.ruleId);
    return layout.group(context, [
      AtlasEntry(
        buttonKey: ValueKey((entry.profileId, entry.ruleId)),
        icon: repair ? Icons.healing_outlined : Icons.rule_outlined,
        title: _ownerName(entry.profileId),
        description:
            '${repair ? text('修复草稿', 'Repair draft') : text('规则草稿', 'Rule draft')} · ${_savedTime(entry.updatedAtMs)}',
        onPressed: () => _open(entry),
      )
    ]);
  }
}

class _LocalDraftDetailPage extends StatefulWidget {
  const _LocalDraftDetailPage(
      {required this.client,
      required this.metadata,
      required this.ownerName,
      required this.connectionControlsBuilder});
  final DailyUseClientPort client;
  final RuleDraftMetadataView metadata;
  final String ownerName;
  final ConnectionControlsBuilder connectionControlsBuilder;
  @override
  State<_LocalDraftDetailPage> createState() => _LocalDraftDetailPageState();
}

class _LocalDraftDetailPageState extends State<_LocalDraftDetailPage> {
  RuleDraftDocumentView? _document;
  String? _content, _message;
  bool _loading = true, _deleting = false, _copying = false, _failed = false;
  String text(String zh, String en) => targetText(context, zh, en);
  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    final expected = widget.metadata;
    try {
      final docs = await widget.client
          .readRuleDrafts(expected.profileId, ruleId: expected.ruleId);
      if (docs.length != 1) throw const FormatException('draft slot changed');
      final doc = docs.single;
      if (doc.profileId != expected.profileId ||
          doc.ruleId != expected.ruleId ||
          doc.writeId != expected.writeId ||
          doc.updatedAtMs != expected.updatedAtMs ||
          doc.json.length != expected.contentSizeBytes ||
          'sha256:${sha256.convert(doc.json)}' != expected.contentSha256) {
        throw const FormatException('draft changed after catalog read');
      }
      final content = utf8.decode(doc.json);
      if (!mounted) return;
      setState(() {
        _document = doc;
        _content = content;
      });
    } catch (_) {
      if (mounted) {
        setState(() {
          _failed = true;
          _message = text('这份草稿已变化或暂时无法读取。请返回刷新列表，原内容不会被覆盖。',
              'This draft changed or cannot be read. Go back and refresh the list. Existing content is not overwritten.');
        });
      }
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _copy() async {
    final content = _content;
    if (content == null || _copying || _deleting) return;
    setState(() => _copying = true);
    try {
      await writePlatformClipboardText(content);
      if (mounted) {
        setState(() => _message = text('草稿内容已复制，请只粘贴到可信位置。',
            'Draft content copied. Paste it only into a trusted location.'));
      }
    } catch (_) {
      if (mounted) {
        setState(() => _message =
            text('未能复制草稿，请重试。', 'The draft could not be copied. Try again.'));
      }
    } finally {
      if (mounted) setState(() => _copying = false);
    }
  }

  Future<void> _discard() async {
    final document = _document;
    if (document == null || _deleting || _copying) return;
    final confirmed = await showDialog<bool>(
        context: context,
        builder: (context) => connectionAwareDialog(context,
            controlsBuilder: widget.connectionControlsBuilder,
            child: AlertDialog(
                title: Text(text('丢弃这份草稿？', 'Discard this draft?')),
                content: Text(text('只删除刚刚查看的草稿，已保存配置和已应用规则不受影响。后来保存的新内容会保留。',
                    'Only this reviewed draft is deleted. Saved profiles and applied rules are unaffected. Newer edits are retained.')),
                actions: [
                  TextButton(
                      onPressed: () => Navigator.pop(context, false),
                      child: Text(text('取消', 'Cancel'))),
                  FilledButton(
                      onPressed: () => Navigator.pop(context, true),
                      child: Text(text('丢弃草稿', 'Discard draft'))),
                ])));
    if (confirmed != true || !mounted) return;
    setState(() {
      _deleting = true;
      _message = null;
    });
    try {
      // Never adopt a refreshed write ID during this confirmation.
      await widget.client.deleteRuleDraft(
          document.profileId, document.ruleId, document.writeId);
      if (mounted) {
        setState(() => _deleting = false);
        Navigator.pop(context);
      }
    } catch (_) {
      if (mounted) {
        setState(() {
          _message = text('未能确认这次丢弃结果。请返回刷新列表；如果有较新的内容，它会保留。',
              'Discard could not be confirmed. Go back and refresh the list. Newer content is retained.');
        });
      }
    } finally {
      if (mounted) setState(() => _deleting = false);
    }
  }

  List<Widget> _readableContent() {
    final doc = _document;
    if (doc == null) return [];
    try {
      final json = (jsonDecode(_content!) as Map).cast<String, dynamic>();
      final lines = <String>[];
      if (isPersistentRepairDraftKey(doc.ruleId)) {
        final draft = PersistentRepairDraft.fromJson(json);
        if (draft.profileId != doc.profileId ||
            draft.key != doc.ruleId ||
            draft.writeId != doc.writeId ||
            draft.updatedAtMs != doc.updatedAtMs) {
          throw const FormatException('draft envelope mismatch');
        }
        lines.add(
            '${draft.target.protocol.toUpperCase()} ${draft.target.value}:${draft.target.port} (${draft.target.family})');
        final recipe = draft.scopedRecipe;
        if (recipe == null) {
          lines.add(text(
              '保存的线路：${draft.selectedPath.name.isEmpty ? 'DIRECT' : draft.selectedPath.name}',
              'Saved path: ${draft.selectedPath.name.isEmpty ? 'DIRECT' : draft.selectedPath.name}'));
        } else {
          lines.add(text('原线路：${recipe.originalRoot.name}',
              'Original path: ${recipe.originalRoot.name}'));
          lines.add(text('所选线路：${recipe.selectedRoot.name}',
              'Selected path: ${recipe.selectedRoot.name}'));
          if (recipe.hasFirstMember()) {
            lines.add(text('首个成员：${recipe.firstMember.name}',
                'First member: ${recipe.firstMember.name}'));
          }
          lines.add(text('组内后续路径仍由原生内核决定。',
              'Further paths inside groups follow the native engine.'));
        }
        lines.add(text('自定义匹配范围：${draft.customScope ? '是' : '否'}',
            'Custom scope: ${draft.customScope ? 'yes' : 'no'}'));
        final labels = [
          text('完整域名', 'Exact domains'),
          text('域名后缀', 'Domain suffixes'),
          text('地址段', 'Address prefixes'),
          text('地址集', 'Address provider names')
        ];
        for (var i = 0; i < 4; i++) {
          lines.add('${labels[i]}\n${draft.fields[i]}');
        }
      } else {
        final record = RuleDraftRecord.fromJson(json);
        if (record.profileId != doc.profileId ||
            record.ruleId != doc.ruleId ||
            record.writeId != doc.writeId ||
            record.updatedAtMs != doc.updatedAtMs) {
          throw const FormatException('draft envelope mismatch');
        }
        if (record.input.name.isNotEmpty) lines.add(record.input.name);
        final kind = record.input.kind.replaceAll('_', '-').toUpperCase();
        lines.add('${context.t.matchKindLabel(kind)} ${record.input.value}');
        lines.add(text('启用：${record.input.enabled ? '是' : '否'}',
            'Enabled: ${record.input.enabled ? 'yes' : 'no'}'));
        final fixed = record.input.fixedPath;
        if (fixed != null) {
          lines.add(text('固定线路：${fixed.label}', 'Fixed path: ${fixed.label}'));
        }
        if (record.input.candidatePaths.isNotEmpty || fixed == null) {
          lines.add(text(
              '候选线路（按顺序）：\n${record.input.candidatePaths.map((p) => p.label).join('\n')}',
              'Candidate paths (in order):\n${record.input.candidatePaths.map((p) => p.label).join('\n')}'));
        }
        lines.add(text('缓存期限：${record.input.cacheTtlSeconds} 秒',
            'Cache duration: ${record.input.cacheTtlSeconds} seconds'));
        final strategy = context.t.strategy(record.input.strategy);
        lines.add(text('策略：$strategy', 'Strategy: $strategy'));
      }
      return [
        for (final line in lines)
          Padding(
              padding: const EdgeInsets.only(bottom: 16),
              child: SelectableText(line,
                  style: const TextStyle(fontFamily: 'monospace')))
      ];
    } catch (_) {
      return [
        Text(text('当前版本无法解释这份草稿的编辑字段。你仍可复制原始内容留存，或明确丢弃。',
            'This version cannot interpret the draft fields. Copy its original content to keep it, or explicitly discard it.'))
      ];
    }
  }

  @override
  Widget build(BuildContext context) => PopScope(
      canPop: !_deleting,
      child: Scaffold(
          appBar: AppBar(
              backgroundColor: Theme.of(context).colorScheme.surface,
              shape: const Border(),
              title: Text(text('查看本机草稿', 'Read local draft'),
                  style: Theme.of(context).textTheme.headlineSmall)),
          bottomNavigationBar: ConnectionActionDock(
              controls: widget.connectionControlsBuilder(context,
                  localOperationInProgress: _deleting, compact: true)),
          body: ExperiencePageContent(
              child: ListView(
                  padding: AtlasPageLayout(MediaQuery.sizeOf(context).width)
                      .padding
                      .copyWith(top: 14),
                  children: [
                ExperienceMessage(
                  icon: Icons.description_outlined,
                  tone: ExperienceTone.action,
                  title: widget.ownerName,
                  body: text('这里只查看已保存的编辑内容，不会应用规则。原配置不可用时，请复制需要保留的内容。',
                      'This page only reads saved edits and cannot apply rules. If the original profile is unavailable, copy any content you need to keep.'),
                ),
                const SizedBox(height: 20),
                if (_loading) Text(text('正在读取内容…', 'Loading content…')),
                if (_failed && _message != null) Text(_message!),
                if (!_loading && _document != null) ...[
                  ExperienceSection(
                    radius: 22,
                    padding: const EdgeInsets.all(18),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        ..._readableContent(),
                        ExpansionTile(
                            title: Text(text('完整保存内容（只读）',
                                'Complete saved content (read only)')),
                            children: [
                              Padding(
                                  padding: const EdgeInsets.all(12),
                                  child: SelectableText(_content!,
                                      style: const TextStyle(
                                          fontFamily: 'monospace')))
                            ]),
                      ],
                    ),
                  ),
                  if (_message != null)
                    Semantics(liveRegion: true, child: Text(_message!)),
                  const SizedBox(height: 12),
                  Wrap(spacing: 12, runSpacing: 8, children: [
                    OutlinedButton.icon(
                        key: const Key('local-draft-copy'),
                        onPressed: _copying || _deleting ? null : _copy,
                        icon: const Icon(Icons.copy_outlined),
                        label: Text(text('复制草稿内容', 'Copy draft content'))),
                    TextButton(
                        key: const Key('local-draft-discard'),
                        style: TextButton.styleFrom(
                            foregroundColor:
                                Theme.of(context).colorScheme.error),
                        onPressed: _deleting || _copying ? null : _discard,
                        child: Text(text('丢弃草稿', 'Discard draft'))),
                  ]),
                ],
              ]))));
}
