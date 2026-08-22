import 'package:flutter/material.dart';
import '../activity/target_evidence_presentation.dart';
import '../activity/target_operation_coordinator.dart';
import '../bridge/control_v1_adapters.dart';
import '../bridge/gen/netpilot/v1/control.pb.dart' as pb;
import '../bridge/gen/netpilot/v1/read_models.pb.dart' as reads;
import '../bridge/models.dart';
import '../bridge/profile_repair_input_models.dart';
import '../design/connection_controls.dart';
import 'persistent_repair_draft_store.dart';
import 'persistent_repair_drafts_card.dart';

class RestoredRepairInputsPanel extends StatefulWidget {
  const RestoredRepairInputsPanel(
      {super.key,
      required this.profile,
      required this.configurationRevision,
      required this.client,
      required this.operations,
      required this.drafts,
      required this.connectionControlsBuilder,
      this.onDraftsChanged,
      required this.onContinue});
  final ProfileView profile;
  final String configurationRevision;
  final ProfileRepairInputClientPort client;
  final TargetOperationCoordinator operations;
  final PersistentRepairDraftStore drafts;
  final ConnectionControlsBuilder connectionControlsBuilder;
  final ValueChanged<PersistentRepairDraft> onContinue;
  final VoidCallback? onDraftsChanged;
  @override
  State<RestoredRepairInputsPanel> createState() =>
      _RestoredRepairInputsPanelState();
}

class _RestoredRepairInputsPanelState extends State<RestoredRepairInputsPanel>
    with WidgetsBindingObserver {
  ProfileRepairInputsView? _view;
  CoreStateVersionView? _minimum;
  bool _loading = false, _busy = false, _failed = false, _foreground = true;
  int _epoch = 0;
  String? _message;
  String text(String zh, String en) => targetText(context, zh, en);
  String pathName(reads.PathRef path) =>
      path.type == reads.PathType.PATH_TYPE_DIRECT ? 'DIRECT' : path.name;
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    widget.operations.addListener(_changed);
    _load();
  }

  void _changed() {
    if (mounted) setState(() {});
  }

  @override
  void didUpdateWidget(RestoredRepairInputsPanel old) {
    super.didUpdateWidget(old);
    if (old.operations != widget.operations) {
      old.operations.removeListener(_changed);
      widget.operations.addListener(_changed);
    }
    if (old.profile.id != widget.profile.id ||
        old.client != widget.client ||
        old.configurationRevision != widget.configurationRevision) {
      _epoch++;
      _loading = false;
      _view = null;
      _minimum = null;
      _message = null;
      _load();
    }
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    _foreground = state == AppLifecycleState.resumed;
    _epoch++;
    _loading = false;
    if (_foreground) {
      _load();
    } else if (mounted) {
      setState(() {});
    }
  }

  @override
  void dispose() {
    _epoch++;
    WidgetsBinding.instance.removeObserver(this);
    widget.operations.removeListener(_changed);
    super.dispose();
  }

  Future<void> _load() async {
    if (_loading || !_foreground) return;
    final epoch = ++_epoch;
    setState(() {
      _loading = true;
      _failed = false;
    });
    try {
      final incoming = await widget.client.read(widget.profile.id);
      if (!mounted || epoch != _epoch) return;
      if (_minimum != null && !incoming.sourceStateVersion.covers(_minimum!)) {
        throw const FormatException('restored input read precedes deletion');
      }
      setState(() => _view = incoming);
    } catch (_) {
      if (mounted && epoch == _epoch) setState(() => _failed = true);
    } finally {
      if (mounted && epoch == _epoch) setState(() => _loading = false);
    }
  }

  Future<void> _edit(pb.ProfileRepairInput input) async {
    final view = _view, epoch = _epoch;
    if (view == null || _busy || !_foreground || _failed) return;
    bool current() =>
        mounted && _foreground && _epoch == epoch && identical(_view, view);
    if (view.configurationRevision != widget.configurationRevision) {
      setState(() => _message = text('配置已变化，请刷新规则页后继续。',
          'Configuration changed. Refresh Rules to continue.'));
      return;
    }
    setState(() {
      _busy = true;
      _message = null;
    });
    var draftsMayHaveChanged = false;
    PersistentRepairDraft? draft;
    try {
      draft = await widget.drafts.load(view.profileId, input.target);
      if (!current()) return;
      if (draft != null) {
        setState(() => _message = text('这个目标已有草稿，已保留原内容。',
            'This target already has a draft. Its content was retained.'));
      } else {
        final paths = <reads.PathRef>[
          reads.PathRef(type: reads.PathType.PATH_TYPE_DIRECT),
          ...widget.profile.proxyGroups.map((p) => reads.PathRef(
              type: reads.PathType.PATH_TYPE_PROXY_GROUP, name: p.name)),
          ...widget.profile.nodes.map((p) => reads.PathRef(
              type: reads.PathType.PATH_TYPE_NODE, name: p.displayName)),
        ];
        final matching =
            paths.where((p) => pathName(p) == input.selectedPath).toList();
        final selected = input.hasScopedRecipe()
            ? null
            : matching.length == 1
                ? matching.single
                : await _choosePath(paths, input.selectedPath);
        if (!current() || !input.hasScopedRecipe() && selected == null) return;
        draft = PersistentRepairDraft(
            profileId: view.profileId,
            configurationRevision: view.configurationRevision,
            target: input.target,
            selectedPath: selected,
            scopedRecipe: input.hasScopedRecipe() ? input.scopedRecipe : null,
            fields: [
              input.scope.domains.join('\n'),
              input.scope.domainSuffixes.join('\n'),
              input.scope.addressPrefixes.join('\n'),
              input.scope.addressProviders.join('\n')
            ],
            customScope: true,
            writeId: PersistentRepairDraft.newWriteId(),
            updatedAtMs: DateTime.now().millisecondsSinceEpoch);
        // A failed reply can still follow a durable write. Refresh the list
        // even then, without retrying or overwriting the retained document.
        draftsMayHaveChanged = true;
        await widget.drafts.save(draft, expectedWriteId: '');
        if (!current()) return;
      }
      if (!mounted) return;
      draftsMayHaveChanged = true;
      final resume = await Navigator.of(context).push<bool>(MaterialPageRoute(
          builder: (_) => PersistentRepairDraftEditorPage(
              store: widget.drafts,
              draft: draft!,
              connectionControlsBuilder: widget.connectionControlsBuilder)));
      if (mounted && resume == true && current()) widget.onContinue(draft);
    } catch (_) {
      if (mounted) {
        setState(() => _message = text('未能确认草稿已保存。恢复条目仍在，请刷新草稿后查看。',
            'Draft save could not be confirmed. The restored input is retained; refresh drafts to check.'));
      }
    } finally {
      if (mounted) {
        setState(() => _busy = false);
        if (draftsMayHaveChanged) widget.onDraftsChanged?.call();
      }
    }
  }

  Future<reads.PathRef?> _choosePath(
      List<reads.PathRef> paths, String original) {
    var search = '';
    return showDialog<reads.PathRef>(
        context: context,
        builder: (dialogContext) => connectionAwareDialog(dialogContext,
            controlsBuilder: widget.connectionControlsBuilder,
            child: StatefulBuilder(
                builder: (context, update) => AlertDialog(
                        title: Text(text('为草稿选择线路', 'Choose a draft route')),
                        content: SizedBox(
                            width: 360,
                            height: ((120 + paths.length * 56.0) *
                                    MediaQuery.textScalerOf(context).scale(1))
                                .clamp(176.0, 320.0),
                            child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Tooltip(
                                      message: original,
                                      child: Text(
                                          text('原线路已不在当前配置中，请重新选择。',
                                              'The previous route is unavailable. Choose a current route.'),
                                          maxLines: 3,
                                          overflow: TextOverflow.ellipsis)),
                                  TextField(
                                      onChanged: (v) => update(
                                          () => search = v.toLowerCase()),
                                      decoration: InputDecoration(
                                          labelText:
                                              text('搜索线路', 'Search routes'))),
                                  Expanded(child: Builder(builder: (context) {
                                    final filtered = paths
                                        .where((p) => pathName(p)
                                            .toLowerCase()
                                            .contains(search))
                                        .toList();
                                    return ListView.builder(
                                        itemCount: filtered.length,
                                        itemBuilder: (context, i) => ListTile(
                                            title: Text(pathName(filtered[i])),
                                            onTap: () => Navigator.pop(
                                                context, filtered[i])));
                                  })),
                                ])),
                        actions: [
                          TextButton(
                              onPressed: () => Navigator.pop(context),
                              child: Text(text('取消', 'Cancel')))
                        ]))));
  }

  Future<void> _delete(pb.ProfileRepairInput input) async {
    final view = _view, epoch = _epoch, clock = Stopwatch()..start();
    if (view == null ||
        _busy ||
        !_foreground ||
        _failed ||
        !widget.operations.canCreate) {
      return;
    }
    bool current() =>
        mounted &&
        _foreground &&
        _epoch == epoch &&
        identical(_view, view) &&
        clock.elapsed < const Duration(seconds: 30);
    final yes = await showDialog<bool>(
        context: context,
        builder: (dialogContext) => connectionAwareDialog(dialogContext,
            controlsBuilder: widget.connectionControlsBuilder,
            child: AlertDialog(
                scrollable: true,
                title: Text(text('删除这份恢复配置？', 'Delete this restored input?')),
                content: Text(
                    '${input.target.value} · ${input.target.protocol.toUpperCase()} ${input.target.port} · ${input.target.family}\n${profileRepairInputPathLabel(input)}\n\n'
                    '${text('完整域名', 'Exact domains')}: ${input.scope.domains.join(', ')}\n'
                    '${text('域名后缀', 'Domain suffixes')}: ${input.scope.domainSuffixes.join(', ')}\n'
                    '${text('地址范围', 'Address prefixes')}: ${input.scope.addressPrefixes.join(', ')}\n'
                    '${text('地址集', 'Address providers')}: ${input.scope.addressProviders.join(', ')}\n\n'
                    '${text('只删除这份待验证配置。已有草稿和生效中的修复会保留。', 'Only this pending input is deleted. Existing drafts and active repairs are retained.')}'),
                actions: [
                  TextButton(
                      onPressed: () => Navigator.pop(dialogContext, false),
                      child: Text(text('取消', 'Cancel'))),
                  TextButton(
                      onPressed: () => Navigator.pop(dialogContext, true),
                      child: Text(text('删除恢复项', 'Delete input')))
                ])));
    if (yes != true || !current()) return;
    setState(() => _busy = true);
    try {
      final result = await widget.operations.deleteRepairInput(
          pb.DeleteProfileRepairInputRequest(
              profileId: view.profileId,
              expectedConfigurationRevision: view.configurationRevision,
              expectedInputsRevision: view.inputsRevision,
              inputSha256: input.identitySha256),
          input: input,
          profileDisplayName: widget.profile.sourceName,
          canSendReviewed: current);
      if (!mounted) return;
      _minimum = controlV1StateVersionView(result.mutation.stateVersion);
      await _load();
    } catch (_) {
      if (mounted) {
        setState(() => _message = text('请在待处理操作中查看这次删除的结果。',
            'Check the pending operation for this deletion’s result.'));
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final view = _view;
    if (!_loading && !_failed && view != null && view.inputs.isEmpty) {
      return const SizedBox.shrink();
    }
    return Card(
        child: ExpansionTile(
            title: Text(text('待验证的恢复项', 'Restored inputs to review')),
            subtitle: Text(_failed
                ? text('未能读取恢复项，请刷新重试。',
                    'Could not load restored inputs. Refresh to retry.')
                : _loading
                    ? text('正在读取…', 'Loading…')
                    : text('来自配置备份，尚未启用',
                        'From configuration backup; not enabled')),
            trailing: IconButton(
                tooltip: text('刷新恢复项', 'Refresh restored inputs'),
                onPressed: _loading || _busy ? null : _load,
                icon: const Icon(Icons.refresh)),
            children: [
          if (_loading) const LinearProgressIndicator(),
          if (_message != null)
            Padding(padding: const EdgeInsets.all(16), child: Text(_message!)),
          if (_failed)
            ListTile(
                title: Text(text('未能读取恢复项，原内容已保留。',
                    'Could not load restored inputs. Existing data is retained.'))),
          if (view != null)
            ...view.inputs.map((input) => ExpansionTile(
                    title: Text(input.target.value),
                    subtitle: Text(
                        '${profileRepairInputPathLabel(input)} · ${input.target.protocol.toUpperCase()} ${input.target.port}',
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis),
                    children: [
                      Padding(
                          padding: const EdgeInsets.symmetric(horizontal: 16),
                          child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Text('${text('域名', 'Domains')}: ${[
                                  ...input.scope.domains,
                                  ...input.scope.domainSuffixes.map((v) => text(
                                      '$v（含子域名）', '$v (including subdomains)'))
                                ].join('、')}'),
                                const SizedBox(height: 8),
                                Text(
                                    '${text('并且匹配地址', 'And matching addresses')}: ${[
                                  ...input.scope.addressPrefixes,
                                  ...input.scope.addressProviders
                                ].join('、')}'),
                                const SizedBox(height: 8),
                                Text(text('编辑为草稿后，需要重新对照线路并确认。',
                                    'After editing a draft, compare current routes and review it again.')),
                                Wrap(spacing: 8, children: [
                                  OutlinedButton(
                                      onPressed:
                                          _busy || _failed || !_foreground
                                              ? null
                                              : () => _edit(input),
                                      child: Text(text('编辑草稿', 'Edit draft'))),
                                  TextButton(
                                      onPressed: _busy ||
                                              _failed ||
                                              !_foreground ||
                                              !widget.operations.canCreate
                                          ? null
                                          : () => _delete(input),
                                      child:
                                          Text(text('删除恢复项', 'Delete input')))
                                ]),
                              ])),
                    ])),
        ]));
  }
}
