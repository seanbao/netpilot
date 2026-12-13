import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';
import '../design/technical_details.dart';

const _nodeBrowserCloseIdentifier = 'netpilot.config.node_browser.close';
const _nodeDetailsCloseIdentifier = 'netpilot.config.node_details.close';

/// Inspect imported nodes while previewing a profile or before live traffic
/// arrives. Dot placement has no routing or health meaning.
class ConfiguredNodeField extends StatelessWidget {
  const ConfiguredNodeField({
    super.key,
    required this.nodes,
    this.onViewNodeConnections,
  });

  final List<NodeView> nodes;
  final ValueChanged<NodeView>? onViewNodeConnections;

  static final _endpointFingerprint = RegExp(r'^[0-9a-fA-F]{16,64}$');

  String _name(NodeView node, bool isZh) => node.displayName.trim().isEmpty
      ? (isZh ? '未命名节点' : 'Unnamed node')
      : node.displayName;

  Future<void> browse(BuildContext context,
      {List<ProxyGroupView> groups = const []}) async {
    final isZh = context.t.isZh;
    final searchLabel = groups.isEmpty
        ? isZh
            ? '搜索节点名称或类型'
            : 'Search names or types'
        : isZh
            ? '搜索节点或策略组'
            : 'Search nodes or groups';
    final controls = ConnectionControlsScope.maybeOf(context);
    final node = await showModalBottomSheet<NodeView>(
      context: context,
      useSafeArea: true,
      showDragHandle: false,
      backgroundColor: NetPilotTheme.canvas,
      constraints: const BoxConstraints(maxWidth: 640),
      isScrollControlled: true,
      builder: (sheetContext) => connectionAwareBottomSheet(
        sheetContext,
        controlsBuilder: controls,
        child: Padding(
          padding: EdgeInsets.only(
              bottom: controls == null
                  ? MediaQuery.viewInsetsOf(sheetContext).bottom
                  : 0),
          child: SafeArea(
            top: false,
            child: ConstrainedBox(
              constraints: BoxConstraints(
                  maxHeight: MediaQuery.sizeOf(sheetContext).height * .72),
              child: _NodeBrowserFilter(
                  label: searchLabel,
                  builder: (context, query, header, scroll) {
                    final matching = query.isEmpty
                        ? nodes
                        : nodes
                            .where((node) =>
                                _name(node, isZh)
                                    .toLowerCase()
                                    .contains(query) ||
                                node.type.toLowerCase().contains(query))
                            .toList(growable: false);
                    final groupMatches = query.isEmpty
                        ? groups
                        : groups
                            .where((group) =>
                                group.name.toLowerCase().contains(query) ||
                                group.type.toLowerCase().contains(query))
                            .toList(growable: false);
                    return SheetListLayout(
                      shrinkWrap: nodes.length + groups.length <= 6,
                      header: Column(
                          crossAxisAlignment: CrossAxisAlignment.stretch,
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            _ConfiguredNodeSheetHeading(
                              title: groups.isEmpty
                                  ? isZh
                                      ? '选择配置节点'
                                      : 'Choose a configured node'
                                  : isZh
                                      ? '节点与策略组'
                                      : 'Nodes and groups',
                              closeLabel: isZh ? '关闭节点列表' : 'Close node list',
                              closeIdentifier: _nodeBrowserCloseIdentifier,
                            ),
                            header,
                          ]),
                      builder: (shrinkWrap) => CustomScrollView(
                        controller: scroll,
                        shrinkWrap: shrinkWrap,
                        keyboardDismissBehavior:
                            ScrollViewKeyboardDismissBehavior.onDrag,
                        slivers: [
                          SliverList.builder(
                            itemCount: groupMatches.length,
                            itemBuilder: (context, index) {
                              final group = groupMatches[index];
                              final label = group.type;
                              return Padding(
                                key: ObjectKey(group),
                                padding:
                                    const EdgeInsets.fromLTRB(16, 0, 16, 8),
                                child: ExperienceSection(
                                    child: ExpansionTile(
                                  shape: const Border(),
                                  collapsedShape: const Border(),
                                  leading: const ExperienceIconTile(
                                      Icons.account_tree_outlined,
                                      tone: ExperienceTone.action,
                                      size: 38),
                                  title: Text(group.name,
                                      style: Theme.of(context)
                                          .textTheme
                                          .titleMedium),
                                  subtitle: Text(
                                      [
                                        isZh ? '策略组' : 'Group',
                                        if (label.isNotEmpty) label,
                                        if (group.proxies.isNotEmpty)
                                          isZh
                                              ? '${group.proxies.length} 个成员'
                                              : '${group.proxies.length} members',
                                      ].join(' · '),
                                      style: Theme.of(context)
                                          .textTheme
                                          .bodySmall),
                                  expandedCrossAxisAlignment:
                                      CrossAxisAlignment.stretch,
                                  childrenPadding:
                                      const EdgeInsets.fromLTRB(20, 0, 20, 16),
                                  children: [
                                    if (group.proxies.isEmpty)
                                      Text(isZh
                                          ? '配置未列出成员'
                                          : 'The profile lists no members.'),
                                    if (group.proxies.isNotEmpty)
                                      Container(
                                        padding: const EdgeInsets.symmetric(
                                            horizontal: 14, vertical: 6),
                                        decoration: BoxDecoration(
                                            color: NetPilotTheme.graphBlue,
                                            borderRadius:
                                                BorderRadius.circular(14)),
                                        child: Builder(
                                            builder: (context) =>
                                                Column(children: [
                                                  for (final member
                                                      in group.proxies)
                                                    Padding(
                                                        padding:
                                                            const EdgeInsets
                                                                .symmetric(
                                                                vertical: 7),
                                                        child: Row(children: [
                                                          const Icon(
                                                              Icons
                                                                  .subdirectory_arrow_right_rounded,
                                                              size: 18,
                                                              color:
                                                                  NetPilotTheme
                                                                      .brand),
                                                          const SizedBox(
                                                              width: 10),
                                                          Expanded(
                                                              child: Text(
                                                                  member,
                                                                  style: Theme.of(
                                                                          context)
                                                                      .textTheme
                                                                      .titleSmall))
                                                        ])),
                                                ])),
                                      ),
                                  ],
                                )),
                              );
                            },
                          ),
                          if (matching.isEmpty && groupMatches.isEmpty)
                            SliverToBoxAdapter(
                              child: Padding(
                                padding: const EdgeInsets.all(20),
                                child: Text(groups.isEmpty
                                    ? isZh
                                        ? '没有匹配的节点'
                                        : 'No matching nodes'
                                    : isZh
                                        ? '没有匹配的节点或策略组'
                                        : 'No matching nodes or groups'),
                              ),
                            ),
                          SliverList.builder(
                            itemCount: matching.length,
                            itemBuilder: (itemContext, index) {
                              final node = matching[index];
                              return Padding(
                                padding:
                                    const EdgeInsets.fromLTRB(16, 0, 16, 8),
                                child: ExperienceSection(
                                  child: ExperienceTactile(
                                    child: ListTile(
                                      leading: const ExperienceIconTile(
                                          Icons.dns_outlined),
                                      title: Text(_name(node, isZh),
                                          style: Theme.of(itemContext)
                                              .textTheme
                                              .titleMedium),
                                      subtitle: node.type.isEmpty
                                          ? null
                                          : Align(
                                              alignment: AlignmentDirectional
                                                  .centerStart,
                                              child: ExperienceStatusPill(
                                                label: node.type,
                                                monospace: true,
                                              ),
                                            ),
                                      trailing: const Icon(
                                          Icons.chevron_right_rounded),
                                      onTap: () async {
                                        FocusManager.instance.primaryFocus
                                            ?.unfocus();
                                        // Keep the filtered list and its scroll position below
                                        // the inspector. Leave it only to open live traffic.
                                        final traffic =
                                            await _inspect(context, node);
                                        if (traffic &&
                                            sheetContext.mounted &&
                                            ModalRoute.isCurrentOf(
                                                    sheetContext) ==
                                                true) {
                                          Navigator.pop(sheetContext, node);
                                        }
                                      },
                                    ),
                                  ),
                                ),
                              );
                            },
                          ),
                        ],
                      ),
                    );
                  }),
            ),
          ),
        ),
      ),
    );
    if (node != null && context.mounted) onViewNodeConnections?.call(node);
  }

  Future<bool> _inspect(BuildContext context, NodeView node) async {
    final t = context.t;
    final controls = ConnectionControlsScope.maybeOf(context);
    final showTraffic = onViewNodeConnections;
    final fingerprint = node.endpointHash.trim();
    final inspectTraffic = await showModalBottomSheet<bool>(
      context: context,
      useSafeArea: true,
      showDragHandle: false,
      backgroundColor: NetPilotTheme.canvas,
      constraints: const BoxConstraints(maxWidth: 640),
      isScrollControlled: true,
      builder: (sheetContext) => connectionAwareBottomSheet(
        sheetContext,
        controlsBuilder: controls,
        child: SafeArea(
          top: false,
          child: SingleChildScrollView(
            padding: const EdgeInsets.fromLTRB(12, 0, 12, 16),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: MainAxisSize.min,
              children: [
                _ConfiguredNodeSheetHeading(
                  title: _name(node, t.isZh),
                  closeLabel: t.isZh ? '关闭节点详情' : 'Close node details',
                  closeIdentifier: _nodeDetailsCloseIdentifier,
                  icon: Icons.dns_outlined,
                ),
                ExperienceSection(
                  padding: const EdgeInsets.all(14),
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      if (node.type.isNotEmpty) ...[
                        Container(
                            padding: const EdgeInsets.symmetric(
                                horizontal: 14, vertical: 14),
                            decoration: BoxDecoration(
                                borderRadius: BorderRadius.circular(14),
                                gradient: const LinearGradient(colors: [
                                  NetPilotTheme.graphBlue,
                                  NetPilotTheme.graphDeep
                                ])),
                            child: Wrap(
                                alignment: WrapAlignment.spaceBetween,
                                crossAxisAlignment: WrapCrossAlignment.center,
                                spacing: 10,
                                runSpacing: 8,
                                children: [
                                  Row(
                                      mainAxisSize: MainAxisSize.min,
                                      children: [
                                        const Icon(Icons.layers_outlined,
                                            size: 20,
                                            color: NetPilotTheme.navigation),
                                        const SizedBox(width: 10),
                                        Flexible(
                                            child: Text(
                                                t.isZh
                                                    ? '配置类型'
                                                    : 'Configured type',
                                                style: Theme.of(sheetContext)
                                                    .textTheme
                                                    .titleSmall)),
                                      ]),
                                  ExperienceStatusPill(
                                      label: node.type,
                                      monospace: true,
                                      tone: ExperienceTone.action),
                                ])),
                      ],
                      if (showTraffic != null) ...[
                        const SizedBox(height: 18),
                        FilledButton.icon(
                          key: const Key('configured-node-view-connections'),
                          onPressed: () => Navigator.pop(sheetContext, true),
                          icon: const Icon(Icons.alt_route_rounded),
                          label: Text(t.isZh ? '查看此节点流量' : 'View node traffic'),
                        ),
                      ],
                      if (_endpointFingerprint.hasMatch(fingerprint))
                        TechnicalDetails(fields: [
                          (
                            t.isZh ? '端点指纹' : 'Endpoint fingerprint',
                            fingerprint
                          ),
                        ]),
                    ],
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
    return inspectTraffic == true;
  }

  @override
  Widget build(BuildContext context) {
    if (nodes.isEmpty) return const SizedBox.shrink();
    final t = context.t;
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final title = t.isZh ? '配置节点' : 'Configured nodes';
    return ExperienceSection(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(14, 12, 14, 12),
        child: LayoutBuilder(builder: (context, constraints) {
          final largeText = MediaQuery.textScalerOf(context).scale(1) > 1.3;
          final columns = largeText || constraints.maxWidth < 250
              ? 1
              : constraints.maxWidth < 460
                  ? 2
                  : 3;
          final maxVisible = columns == 1
              ? 1
              : columns == 2
                  ? 4
                  : 6;
          final visible = nodes.take(maxVisible).toList(growable: false);
          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              OverflowBar(
                alignment: MainAxisAlignment.spaceBetween,
                overflowAlignment: OverflowBarAlignment.start,
                children: [
                  Wrap(
                    spacing: 8,
                    runSpacing: 4,
                    crossAxisAlignment: WrapCrossAlignment.center,
                    children: [
                      Semantics(
                        header: true,
                        child: Text(title, style: theme.textTheme.titleMedium),
                      ),
                      ExperienceStatusPill(
                        label: '${nodes.length}',
                        tone: ExperienceTone.action,
                      ),
                    ],
                  ),
                  if (visible.length < nodes.length)
                    TextButton(
                      key: const Key('configured-nodes-browse'),
                      onPressed: () => browse(context),
                      child: Text(t.isZh
                          ? '全部 ${nodes.length} 个 ›'
                          : 'All ${nodes.length} nodes ›'),
                    ),
                ],
              ),
              const SizedBox(height: 8),
              Wrap(
                spacing: 8,
                runSpacing: 8,
                children: [
                  for (final (index, node) in visible.indexed)
                    SizedBox(
                      width: columns == 1
                          ? constraints.maxWidth
                          : (constraints.maxWidth - (columns - 1) * 8) /
                              columns,
                      child: _ConfiguredNodePoint(
                        key: ValueKey(('configured-node-point', index)),
                        name: _name(node, t.isZh),
                        protocol: node.type,
                        borderColor: colors.outlineVariant,
                        onTap: () async {
                          if (await _inspect(context, node) &&
                              context.mounted) {
                            onViewNodeConnections?.call(node);
                          }
                        },
                      ),
                    ),
                ],
              ),
            ],
          );
        }),
      ),
    );
  }
}

/// Keep the input reachable while inspecting a long node list, and retain the
/// controllers until the sheet's closing animation has actually finished.
class _NodeBrowserFilter extends StatefulWidget {
  const _NodeBrowserFilter({required this.label, required this.builder});
  final String label;
  final Widget Function(BuildContext, String, Widget, ScrollController) builder;

  @override
  State<_NodeBrowserFilter> createState() => _NodeBrowserFilterState();
}

class _NodeBrowserFilterState extends State<_NodeBrowserFilter> {
  final _search = TextEditingController();
  final _scroll = ScrollController();
  String _query = '';

  @override
  void dispose() {
    _search.dispose();
    _scroll.dispose();
    super.dispose();
  }

  void _filter(String text) {
    final query = text.trim().toLowerCase();
    if (query != _query && _scroll.hasClients) _scroll.jumpTo(0);
    setState(() => _query = query);
  }

  @override
  Widget build(BuildContext context) {
    final header = Padding(
      padding: const EdgeInsets.fromLTRB(20, 4, 20, 8),
      child: Semantics(
        identifier: 'netpilot.config.node_browser.search',
        label: widget.label,
        child: TextField(
          key: const Key('configured-nodes-search'),
          controller: _search,
          enableIMEPersonalizedLearning: false,
          autocorrect: false,
          enableSuggestions: false,
          textInputAction: TextInputAction.search,
          decoration: InputDecoration(
            isDense: true,
            labelText: widget.label,
            prefixIcon: const Icon(Icons.search),
            suffixIcon: _search.text.isEmpty
                ? null
                : IconButton(
                    tooltip: context.t.isZh ? '清空搜索' : 'Clear search',
                    icon: const Icon(Icons.close_rounded),
                    onPressed: () {
                      _search.clear();
                      _filter('');
                    },
                  ),
          ),
          onChanged: _filter,
        ),
      ),
    );
    return widget.builder(context, _query, header, _scroll);
  }
}

class _ConfiguredNodeSheetHeading extends StatelessWidget {
  const _ConfiguredNodeSheetHeading({
    required this.title,
    required this.closeLabel,
    required this.closeIdentifier,
    this.icon,
  });

  final String title;
  final String closeLabel;
  final String closeIdentifier;
  final IconData? icon;

  @override
  Widget build(BuildContext context) {
    void close() => Navigator.of(context).pop();

    return ExperienceSheetHeader(
      icon: icon ?? Icons.dns_outlined,
      title: Text(title),
      trailing: Semantics(
        identifier: closeIdentifier,
        label: closeLabel,
        button: true,
        enabled: true,
        onTap: close,
        excludeSemantics: true,
        child: IconButton(
          tooltip: closeLabel,
          onPressed: close,
          icon: const Icon(Icons.close),
        ),
      ),
    );
  }
}

class _ConfiguredNodePoint extends StatelessWidget {
  const _ConfiguredNodePoint({
    super.key,
    required this.name,
    required this.protocol,
    required this.borderColor,
    required this.onTap,
  });

  final String name;
  final String protocol;
  final Color borderColor;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final tag = protocol.trim().toUpperCase();
    return Semantics(
      container: true,
      button: true,
      label: name,
      onTap: onTap,
      excludeSemantics: true,
      child: Tooltip(
        message: name,
        child: DecoratedBox(
          decoration: BoxDecoration(
            color: colors.surfaceContainerLow,
            borderRadius: BorderRadius.circular(NetPilotRadii.control),
            border: Border.all(color: borderColor),
          ),
          child: Material(
            color: Colors.transparent,
            child: InkWell(
              borderRadius: BorderRadius.circular(NetPilotRadii.control),
              onTap: onTap,
              child: ConstrainedBox(
                constraints: const BoxConstraints(
                  minHeight: NetPilotLayout.minimumTouchTarget,
                ),
                child: Padding(
                  padding:
                      const EdgeInsets.symmetric(horizontal: 9, vertical: 7),
                  child: Row(
                    children: [
                      Container(
                        width: 26,
                        height: 26,
                        decoration: BoxDecoration(
                          borderRadius: BorderRadius.circular(7),
                          color: NetPilotTheme.graphBlue,
                          border: Border.all(color: NetPilotTheme.graphBorder),
                        ),
                        child: const Icon(Icons.dns_outlined,
                            size: 14, color: NetPilotTheme.brand),
                      ),
                      const SizedBox(width: 8),
                      Expanded(
                        child: Column(
                          mainAxisSize: MainAxisSize.min,
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              name,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: theme.textTheme.labelMedium?.copyWith(
                                color: NetPilotTheme.graphInk,
                                fontWeight: FontWeight.w700,
                              ),
                            ),
                            if (tag.isNotEmpty)
                              Text(
                                tag,
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: theme.textTheme.labelSmall?.copyWith(
                                  fontSize: 10,
                                  fontFamily: 'monospace',
                                  color: colors.onSurfaceVariant,
                                ),
                              ),
                          ],
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
