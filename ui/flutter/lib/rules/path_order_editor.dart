import 'package:flutter/material.dart';

import '../app_strings.dart';
import '../bridge/models.dart';
import 'runtime_policy_editor.dart';

const pathOrderSearchSemanticsIdentifier = 'netpilot.advanced.path_search';

List<PathRefView> filterAvailablePaths(
  List<PathRefView> paths,
  String query, {
  int limit = 256,
}) {
  final normalized = query.trim().toLowerCase();
  if (limit <= 0) return const [];
  return List<PathRefView>.unmodifiable(
    paths.where((path) {
      if (normalized.isEmpty) return true;
      return path.label.toLowerCase().contains(normalized) ||
          path.type.toLowerCase().contains(normalized);
    }).take(limit),
  );
}

class PathOrderEditor extends StatefulWidget {
  const PathOrderEditor({
    super.key,
    required this.paths,
    required this.selectedPaths,
    required this.enabled,
    required this.onChanged,
  });

  final List<PathRefView> paths;
  final List<PathRefView> selectedPaths;
  final bool enabled;
  final ValueChanged<List<PathRefView>> onChanged;

  @override
  State<PathOrderEditor> createState() => _PathOrderEditorState();
}

class _PathOrderEditorState extends State<PathOrderEditor> {
  final _search = TextEditingController();

  @override
  void dispose() {
    _search.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final selected = normalizePathSelection(
      selectedPaths: widget.selectedPaths,
      availablePaths: widget.paths,
    );
    final selectedKeys = selected.map((path) => path.key).toSet();
    final filtered = filterAvailablePaths(widget.paths, _search.text);
    final addable = filtered
        .where((path) => !selectedKeys.contains(path.key))
        .toList(growable: false);
    final addableCount =
        widget.paths.where((path) => !selectedKeys.contains(path.key)).length;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          t.candidatePathOrder,
          style: Theme.of(context).textTheme.labelLarge,
        ),
        const SizedBox(height: 6),
        if (selected.isEmpty)
          Text(t.noCandidatePaths)
        else
          for (var index = 0; index < selected.length; index++)
            _PathOrderRow(
              path: selected[index],
              index: index,
              total: selected.length,
              enabled: widget.enabled,
              onMoveUp: () =>
                  widget.onChanged(movePathSelection(selected, index, -1)),
              onMoveDown: () =>
                  widget.onChanged(movePathSelection(selected, index, 1)),
              onRemove: () {
                final next = [...selected]..removeAt(index);
                widget.onChanged(next);
              },
            ),
        const SizedBox(height: 8),
        if (addableCount == 0)
          Text(
            t.allAvailablePathsSelected,
            style: Theme.of(context).textTheme.bodySmall,
          )
        else ...[
          Text(t.availablePaths, style: Theme.of(context).textTheme.labelSmall),
          const SizedBox(height: 4),
        ],
        if (addableCount > 8) ...[
          Semantics(
            identifier: pathOrderSearchSemanticsIdentifier,
            textField: true,
            child: TextField(
              controller: _search,
              enabled: widget.enabled,
              decoration: InputDecoration(
                prefixIcon: const Icon(Icons.search),
                labelText: t.searchPaths,
                isDense: true,
              ),
              onChanged: (_) => setState(() {}),
            ),
          ),
          const SizedBox(height: 8),
        ],
        if (addable.isNotEmpty)
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              for (final path in addable)
                ActionChip(
                  avatar: const Icon(Icons.add, size: 18),
                  onPressed: widget.enabled
                      ? () => widget.onChanged([...selected, path])
                      : null,
                  label: Text(path.label),
                ),
            ],
          ),
      ],
    );
  }
}

class _PathOrderRow extends StatelessWidget {
  const _PathOrderRow({
    required this.path,
    required this.index,
    required this.total,
    required this.enabled,
    required this.onMoveUp,
    required this.onMoveDown,
    required this.onRemove,
  });

  final PathRefView path;
  final int index;
  final int total;
  final bool enabled;
  final VoidCallback onMoveUp;
  final VoidCallback onMoveDown;
  final VoidCallback onRemove;

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    return ListTile(
      dense: true,
      contentPadding: EdgeInsets.zero,
      leading: const Icon(Icons.route_outlined),
      title: Text('${index + 1}. ${path.label}'),
      trailing: PopupMenuButton<_PathOrderAction>(
        tooltip: t.pathActions(path.label),
        enabled: enabled,
        onSelected: (action) {
          switch (action) {
            case _PathOrderAction.moveUp:
              onMoveUp();
              break;
            case _PathOrderAction.moveDown:
              onMoveDown();
              break;
            case _PathOrderAction.remove:
              onRemove();
              break;
          }
        },
        itemBuilder: (context) => [
          if (index > 0)
            PopupMenuItem(
              value: _PathOrderAction.moveUp,
              child: ListTile(
                leading: const Icon(Icons.keyboard_arrow_up_outlined),
                title: Text(t.moveUp),
                contentPadding: EdgeInsets.zero,
              ),
            ),
          if (index < total - 1)
            PopupMenuItem(
              value: _PathOrderAction.moveDown,
              child: ListTile(
                leading: const Icon(Icons.keyboard_arrow_down_outlined),
                title: Text(t.moveDown),
                contentPadding: EdgeInsets.zero,
              ),
            ),
          PopupMenuItem(
            value: _PathOrderAction.remove,
            child: ListTile(
              leading: const Icon(Icons.remove_circle_outline),
              title: Text(t.removePath),
              contentPadding: EdgeInsets.zero,
            ),
          ),
        ],
      ),
    );
  }
}

enum _PathOrderAction { moveUp, moveDown, remove }
