import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../app_strings.dart';
import '../bridge/models.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';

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

  Future<void> _browse(BuildContext context) async {
    final isZh = context.t.isZh;
    final searchLabel = isZh ? '搜索节点名称或类型' : 'Search names or types';
    final controls = ConnectionControlsScope.maybeOf(context);
    var query = '';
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
            child: SizedBox(
              height: MediaQuery.sizeOf(sheetContext).height * .65,
              child: StatefulBuilder(builder: (context, setState) {
                final matching = query.isEmpty
                    ? nodes
                    : nodes
                        .where((node) =>
                            _name(node, isZh).toLowerCase().contains(query) ||
                            node.type.toLowerCase().contains(query))
                        .toList(growable: false);
                return Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    _ConfiguredNodeSheetHeading(
                      title: isZh ? '选择配置节点' : 'Choose a configured node',
                      closeLabel: isZh ? '关闭节点列表' : 'Close node list',
                      closeIdentifier: _nodeBrowserCloseIdentifier,
                    ),
                    Expanded(
                      child: CustomScrollView(
                        keyboardDismissBehavior:
                            ScrollViewKeyboardDismissBehavior.onDrag,
                        slivers: [
                          SliverToBoxAdapter(
                            child: Padding(
                              padding: const EdgeInsets.fromLTRB(20, 4, 20, 8),
                              child: Semantics(
                                identifier:
                                    'netpilot.config.node_browser.search',
                                label: searchLabel,
                                child: TextField(
                                  key: const Key('configured-nodes-search'),
                                  textInputAction: TextInputAction.search,
                                  decoration: InputDecoration(
                                    isDense: true,
                                    labelText: searchLabel,
                                    prefixIcon: const Icon(Icons.search),
                                  ),
                                  onChanged: (value) => setState(
                                      () => query = value.trim().toLowerCase()),
                                ),
                              ),
                            ),
                          ),
                          if (matching.isEmpty)
                            SliverToBoxAdapter(
                              child: Padding(
                                padding: const EdgeInsets.all(20),
                                child: Text(
                                    isZh ? '没有匹配的节点' : 'No matching nodes'),
                              ),
                            ),
                          SliverList.builder(
                            itemCount: matching.length,
                            itemBuilder: (itemContext, index) {
                              final node = matching[index];
                              return Padding(
                                padding:
                                    const EdgeInsets.fromLTRB(12, 0, 12, 6),
                                child: ExperienceSection(
                                  child: ExperienceTactile(
                                    child: ListTile(
                                      leading: const ExperienceIconTile(
                                          Icons.dns_outlined),
                                      title: Text(_name(node, isZh)),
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
                                      onTap: () =>
                                          Navigator.pop(sheetContext, node),
                                    ),
                                  ),
                                ),
                              );
                            },
                          ),
                        ],
                      ),
                    ),
                  ],
                );
              }),
            ),
          ),
        ),
      ),
    );
    if (node != null && context.mounted) await _inspect(context, node);
  }

  Future<void> _inspect(BuildContext context, NodeView node) async {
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
                        const SizedBox(height: 14),
                        Text(t.isZh ? '配置类型' : 'Configured type',
                            style:
                                Theme.of(sheetContext).textTheme.labelMedium),
                        Align(
                          alignment: AlignmentDirectional.centerStart,
                          child: ExperienceStatusPill(
                              label: node.type,
                              monospace: true,
                              tone: ExperienceTone.action),
                        ),
                      ],
                      if (_endpointFingerprint.hasMatch(fingerprint)) ...[
                        const SizedBox(height: 12),
                        Text(t.isZh ? '端点指纹' : 'Endpoint fingerprint',
                            style:
                                Theme.of(sheetContext).textTheme.labelMedium),
                        SelectableText(fingerprint,
                            style: const TextStyle(fontFamily: 'monospace')),
                      ],
                      if (showTraffic != null) ...[
                        const SizedBox(height: 18),
                        FilledButton.tonalIcon(
                          key: const Key('configured-node-view-connections'),
                          onPressed: () => Navigator.pop(sheetContext, true),
                          icon: const Icon(Icons.alt_route_rounded),
                          label: Text(t.isZh ? '查看此节点流量' : 'View node traffic'),
                        ),
                      ],
                    ],
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
    if (inspectTraffic == true && context.mounted) showTraffic?.call(node);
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
                      onPressed: () => _browse(context),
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
                        onTap: () => _inspect(context, node),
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
