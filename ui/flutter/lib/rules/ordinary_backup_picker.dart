part of 'enhancement_grants_page.dart';

class _OrdinaryBackupButton extends StatelessWidget {
  const _OrdinaryBackupButton(
      {super.key, required this.group, required this.onPressed});
  final String? group;
  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) {
    final zh = context.t.isZh;
    return OutlinedButton(
      onPressed: onPressed,
      child: Row(children: [
        const Icon(Icons.alt_route_rounded, size: 20),
        const SizedBox(width: 8),
        Expanded(
            child: Text(
                group == null
                    ? (zh ? '选择备用代理组' : 'Choose a backup group')
                    : (zh ? '备用代理组 · $group' : 'Backup group · $group'),
                maxLines: 2,
                overflow: TextOverflow.ellipsis)),
        const Icon(Icons.expand_more),
      ]),
    );
  }
}

/// Dismissing the picker returns null. Keeping YAML is an explicit choice.
class _DefaultRouteChoice {
  const _DefaultRouteChoice.useGroup(String name, {this.race = false})
      : group = name;
  const _DefaultRouteChoice.keepYaml()
      : group = null,
        race = false;
  final String? group;
  final bool race;
}

Future<_DefaultRouteChoice?> _pickOrdinaryBackup(
  BuildContext context, {
  required List<String> groups,
  required String? selected,
  DailyRuleChanges? saveChanges,
  Map<String, int> memberCounts = const {},
}) =>
    showModalBottomSheet<_DefaultRouteChoice>(
      context: context,
      useSafeArea: true,
      isScrollControlled: true,
      showDragHandle: true,
      constraints: const BoxConstraints(maxWidth: 640),
      builder: (_) => _OrdinaryBackupPicker(
          groups: groups,
          initial: selected,
          saveChanges: saveChanges,
          memberCounts: memberCounts),
    );

class _OrdinaryBackupPicker extends StatefulWidget {
  const _OrdinaryBackupPicker(
      {required this.groups,
      required this.initial,
      required this.memberCounts,
      required this.saveChanges});
  final List<String> groups;
  final Map<String, int> memberCounts;
  final String? initial;
  final DailyRuleChanges? saveChanges;

  @override
  State<_OrdinaryBackupPicker> createState() => _OrdinaryBackupPickerState();
}

class _OrdinaryBackupPickerState extends State<_OrdinaryBackupPicker> {
  late _DefaultRouteChoice? choice = widget.initial == null
      ? null
      : _DefaultRouteChoice.useGroup(widget.initial!);
  final _searchFieldKey = GlobalKey();
  final _search = TextEditingController();

  @override
  void dispose() {
    _search.dispose();
    super.dispose();
  }

  void choose(_DefaultRouteChoice value) {
    if (widget.saveChanges == null) {
      Navigator.of(context).pop(value);
    } else {
      FocusScope.of(context).unfocus();
      setState(() => choice = value);
    }
  }

  @override
  Widget build(BuildContext context) {
    final zh = context.t.isZh;
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final changes = widget.saveChanges;
    final additions = changes?.additions.length ?? 0;
    final removals = changes?.removals.length ?? 0;
    String ruleCount(int count) => '$count ${count == 1 ? 'rule' : 'rules'}';
    final otherChanges = removals > 0
        ? (zh ? '仅保存其他更改' : 'Save only the other changes')
        : (zh
            ? '仅保存其余 ${additions - 1} 条规则'
            : 'Save the other ${ruleCount(additions - 1)}');
    final save = removals > 0
        ? (zh ? '确认并保存更改' : 'Confirm and save changes')
        : (zh
            ? '确认并保存 $additions 条规则'
            : 'Confirm and save ${ruleCount(additions)}');
    final selected = choice?.group;
    final keepYaml = choice != null && selected == null;
    final query = _search.text.trim().toLowerCase();
    final names = widget.groups
        .where((name) => name.toLowerCase().contains(query))
        .toList();
    return Padding(
      padding: EdgeInsets.only(bottom: MediaQuery.viewInsetsOf(context).bottom),
      child: SafeArea(
        top: false,
        child: ConstrainedBox(
          constraints:
              BoxConstraints(maxHeight: MediaQuery.sizeOf(context).height * .8),
          child: SheetListLayout(
            shrinkWrap: names.length <= compactSheetListLimit,
            builder: (shrinkWrap) => CustomScrollView(
              shrinkWrap: shrinkWrap,
              keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
              slivers: [
                SliverToBoxAdapter(
                  child: ListTile(
                    title: Text(
                      zh ? '选择备用代理组' : 'Choose a backup group',
                      style: theme.textTheme.titleMedium?.copyWith(
                        color: NetPilotTheme.graphInk,
                        fontWeight: FontWeight.w800,
                      ),
                    ),
                    subtitle: Text(
                        zh
                            ? '在直连和组内所有可用节点中按目标择优。组内默认选择不变，参与握手的代理可见连接目标。'
                            : 'Compare direct access with all eligible nodes in the group for each destination. The group default stays unchanged. A proxy can see the destination during a handshake.',
                        style: theme.textTheme.bodySmall?.copyWith(
                            color: NetPilotTheme.graphMuted, height: 1.4)),
                    trailing: IconButton(
                      key: const Key('backup-group-close'),
                      tooltip:
                          MaterialLocalizations.of(context).closeButtonTooltip,
                      icon: const Icon(Icons.close),
                      onPressed: () => Navigator.of(context).pop(),
                    ),
                  ),
                ),
                if (changes?.hasChangesWithoutDirectDefault == true)
                  SliverToBoxAdapter(
                    child: Padding(
                      padding: const EdgeInsets.fromLTRB(16, 8, 16, 4),
                      child: ExperienceSection(
                        child: ListTile(
                          key: const Key('backup-keep-default'),
                          leading: Icon(keepYaml
                              ? Icons.radio_button_checked
                              : Icons.radio_button_unchecked),
                          title: Text(zh
                              ? '其余流量沿用 YAML 直连'
                              : 'Keep remaining traffic on YAML default'),
                          subtitle: Text(otherChanges),
                          selected: keepYaml,
                          selectedColor: NetPilotTheme.healthy,
                          selectedTileColor: NetPilotTheme.healthySurface,
                          onTap: () =>
                              choose(const _DefaultRouteChoice.keepYaml()),
                        ),
                      ),
                    ),
                  ),
                if (widget.groups.length > 5)
                  SliverToBoxAdapter(
                    key: _searchFieldKey,
                    child: Padding(
                      padding: const EdgeInsets.symmetric(
                          horizontal: 16, vertical: 8),
                      child: TextField(
                        key: const Key('backup-group-search'),
                        controller: _search,
                        decoration: InputDecoration(
                          labelText: zh ? '查找代理组' : 'Find a proxy group',
                          prefixIcon: const Icon(Icons.search),
                          suffixIcon: _search.text.isEmpty
                              ? null
                              : IconButton(
                                  key: const Key('backup-clear-search'),
                                  tooltip: zh ? '清除搜索' : 'Clear search',
                                  icon: const Icon(Icons.close),
                                  onPressed: () => setState(_search.clear),
                                ),
                        ),
                        onChanged: (_) => setState(() {}),
                      ),
                    ),
                  ),
                if (names.isEmpty)
                  SliverToBoxAdapter(
                      child: ListTile(
                          title: Text(zh ? '没有匹配的代理组' : 'No matching groups'))),
                SliverList.builder(
                  itemCount: names.length,
                  itemBuilder: (context, index) {
                    final group = names[index];
                    final groupSelected = group == selected;
                    final row = Padding(
                      padding: const EdgeInsets.symmetric(horizontal: 12),
                      child: ListTile(
                        key: ValueKey('backup-group-$group'),
                        leading: Icon(groupSelected
                            ? Icons.radio_button_checked
                            : Icons.radio_button_unchecked),
                        selected: groupSelected,
                        selectedColor: NetPilotTheme.selectedRoute,
                        selectedTileColor: NetPilotTheme.selectedRouteSurface,
                        shape: RoundedRectangleBorder(
                            borderRadius: BorderRadius.circular(16)),
                        title: Text(group),
                        subtitle: switch (widget.memberCounts[group]) {
                          final int count => Text(zh
                              ? '$count 个成员'
                              : count == 1
                                  ? '1 member'
                                  : '$count members'),
                          _ => null
                        },
                        onTap: () => choose(_DefaultRouteChoice.useGroup(group,
                            race: groupSelected && choice!.race)),
                      ),
                    );
                    if (!groupSelected || changes == null) return row;
                    return Column(children: [
                      row,
                      Padding(
                        padding: const EdgeInsets.symmetric(horizontal: 20),
                        child: _DirectRaceSwitch(
                          value: choice!.race,
                          onChanged: (v) => choose(
                              _DefaultRouteChoice.useGroup(group, race: v)),
                        ),
                      ),
                    ]);
                  },
                ),
              ],
            ),
            footer: changes == null
                ? null
                : DecoratedBox(
                    decoration: BoxDecoration(
                      color: colors.surfaceContainerLowest,
                      border:
                          Border(top: BorderSide(color: colors.outlineVariant)),
                    ),
                    child: Padding(
                      padding: const EdgeInsets.fromLTRB(16, 8, 16, 12),
                      child: Column(
                          crossAxisAlignment: CrossAxisAlignment.stretch,
                          children: [
                            if (selected != null)
                              Padding(
                                padding: const EdgeInsets.only(bottom: 4),
                                child: Text(
                                  zh
                                      ? '${choice!.race ? "TLS 握手竞速" : "按顺序尝试"} · $selected'
                                      : '${choice!.race ? "TLS racing" : "Sequential attempts"} · $selected',
                                  style: theme.textTheme.labelLarge,
                                  maxLines: 2,
                                  overflow: TextOverflow.ellipsis,
                                ),
                              ),
                            if (removals > 0)
                              Padding(
                                padding: const EdgeInsets.only(bottom: 4),
                                child: Text(
                                  zh
                                      ? '将撤销 $removals 条规则的自动换线授权'
                                      : 'Rerouting permissions to revoke · $removals',
                                  style: theme.textTheme.bodySmall,
                                ),
                              ),
                            FilledButton(
                              key: const Key('backup-confirm-save'),
                              onPressed: choice == null
                                  ? null
                                  : () => Navigator.of(context).pop(choice),
                              child: Text(keepYaml ? otherChanges : save),
                            ),
                          ]),
                    ),
                  ),
          ),
        ),
      ),
    );
  }
}
