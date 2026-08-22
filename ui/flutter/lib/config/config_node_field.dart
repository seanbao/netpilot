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
                    Padding(
                      padding: const EdgeInsets.fromLTRB(20, 12, 20, 4),
                      child: _ConfiguredNodeSheetHeading(
                        title: isZh ? '选择配置节点' : 'Choose a configured node',
                        closeLabel: isZh ? '关闭节点列表' : 'Close node list',
                        closeIdentifier: _nodeBrowserCloseIdentifier,
                      ),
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
                              return ListTile(
                                leading: const ExperienceIconTile(
                                    Icons.dns_outlined),
                                title: Text(_name(node, isZh)),
                                subtitle:
                                    node.type.isEmpty ? null : Text(node.type),
                                trailing:
                                    const Icon(Icons.chevron_right_rounded),
                                onTap: () => Navigator.pop(sheetContext, node),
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
      isScrollControlled: true,
      builder: (sheetContext) => connectionAwareBottomSheet(
        sheetContext,
        controlsBuilder: controls,
        child: SafeArea(
          top: false,
          child: SingleChildScrollView(
            padding: const EdgeInsets.fromLTRB(20, 12, 20, 20),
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
                if (node.type.isNotEmpty) ...[
                  const SizedBox(height: 14),
                  Text(t.isZh ? '配置类型' : 'Configured type',
                      style: Theme.of(sheetContext).textTheme.labelMedium),
                  Text(node.type),
                ],
                if (_endpointFingerprint.hasMatch(fingerprint)) ...[
                  const SizedBox(height: 12),
                  Text(t.isZh ? '端点指纹' : 'Endpoint fingerprint',
                      style: Theme.of(sheetContext).textTheme.labelMedium),
                  SelectableText(fingerprint),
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
        ),
      ),
    );
    if (inspectTraffic == true && context.mounted) showTraffic?.call(node);
  }

  @override
  Widget build(BuildContext context) {
    if (nodes.isEmpty) return const SizedBox.shrink();
    final t = context.t;
    final title = t.isZh ? '配置节点' : 'Configured nodes';
    return ExperienceSection(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(18, 16, 18, 10),
        child: LayoutBuilder(builder: (context, constraints) {
          final largeText = MediaQuery.textScalerOf(context).scale(1) > 1.3;
          final columns = largeText || constraints.maxWidth < 250
              ? 1
              : constraints.maxWidth < 425
                  ? 3
                  : constraints.maxWidth < 560
                      ? 4
                      : 6;
          final visible = nodes.take(columns).toList(growable: false);
          return Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              OverflowBar(
                alignment: MainAxisAlignment.spaceBetween,
                overflowAlignment: OverflowBarAlignment.start,
                children: [
                  Semantics(
                    header: true,
                    child: Text(title,
                        style: Theme.of(context).textTheme.titleMedium),
                  ),
                  if (visible.length < nodes.length)
                    TextButton(
                      key: const Key('configured-nodes-browse'),
                      onPressed: () => _browse(context),
                      child: Text(t.isZh
                          ? '全部 ${nodes.length} 个'
                          : 'All ${nodes.length} nodes'),
                    ),
                ],
              ),
              const SizedBox(height: 8),
              const Divider(),
              const SizedBox(height: 4),
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  for (final (index, node) in visible.indexed)
                    Expanded(
                        child: _ConfiguredNodePoint(
                      key: ValueKey(('configured-node-point', index)),
                      name: _name(node, t.isZh),
                      onTap: () => _inspect(context, node),
                    )),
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

    return Row(children: [
      if (icon case final icon?) ...[
        ExperienceIconTile(icon, tone: ExperienceTone.action, size: 44),
        const SizedBox(width: NetPilotSpacing.sm),
      ],
      Expanded(
        child: Semantics(
          header: true,
          child: Text(title, style: Theme.of(context).textTheme.titleLarge),
        ),
      ),
      Semantics(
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
    ]);
  }
}

class _ConfiguredNodePoint extends StatelessWidget {
  const _ConfiguredNodePoint({
    super.key,
    required this.name,
    required this.onTap,
  });

  final String name;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => Semantics(
        button: true,
        label: name,
        onTap: onTap,
        excludeSemantics: true,
        child: Tooltip(
          message: name,
          child: InkWell(
            onTap: onTap,
            child: Padding(
              padding: const EdgeInsets.symmetric(vertical: 12, horizontal: 6),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Container(
                    width: 34,
                    height: 34,
                    decoration: BoxDecoration(
                      shape: BoxShape.circle,
                      color: NetPilotTheme.graphBlue,
                      border: Border.all(color: NetPilotTheme.graphBorder),
                    ),
                    child: const Icon(Icons.dns_outlined,
                        size: 16, color: NetPilotTheme.brand),
                  ),
                  const SizedBox(height: 8),
                  Text(name,
                      textAlign: TextAlign.center,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: Theme.of(context)
                          .textTheme
                          .labelSmall
                          ?.copyWith(color: NetPilotTheme.graphInk)),
                ],
              ),
            ),
          ),
        ),
      );
}
