import 'package:flutter/material.dart';

import '../app/netpilot_theme.dart';
import '../design/connection_controls.dart';
import '../design/experience_components.dart';
import 'target_evidence_presentation.dart';

/// Edits only a local draft. Confirming returns names for a later explicit check;
/// Core still decides admission when that check is submitted.
class VerificationPathPicker extends StatefulWidget {
  const VerificationPathPicker(
      {super.key,
      required this.paths,
      required this.selected,
      required this.authority,
      required this.canEdit,
      required this.connectionControlsBuilder});
  final List<String> paths;
  final Set<String> selected;
  final Listenable authority;
  final bool Function() canEdit;
  final ConnectionControlsBuilder connectionControlsBuilder;

  @override
  State<VerificationPathPicker> createState() => _VerificationPathPickerState();
}

class _VerificationPathPickerState extends State<VerificationPathPicker> {
  late final _selected = {...widget.selected};
  String _search = '';
  String text(String zh, String en) => targetText(context, zh, en);

  @override
  Widget build(BuildContext context) => ListenableBuilder(
      listenable: widget.authority,
      builder: (context, _) {
        final editable = widget.canEdit();
        final paths = widget.paths
            .where((path) => path.toLowerCase().contains(_search.toLowerCase()))
            .toList();
        final type = Theme.of(context).textTheme;
        final keyboard = MediaQuery.viewInsetsOf(context).bottom;
        final inlineConfirm =
            keyboard > 0 && MediaQuery.sizeOf(context).height - keyboard < 320;
        final confirm = OverflowBar(
          alignment: MainAxisAlignment.end,
          spacing: 8,
          overflowSpacing: 4,
          children: [
            ExperienceStatusPill(
              label: text('已选 ${_selected.length}/8 条',
                  '${_selected.length}/8 selected'),
              tone: ExperienceTone.action,
            ),
            FilledButton(
              key: const Key('verification-paths-confirm'),
              onPressed: editable && _selected.isNotEmpty
                  ? () => Navigator.pop(
                      context, Set<String>.unmodifiable(_selected))
                  : null,
              child: Text(text('使用所选路径', 'Use selected paths'),
                  textAlign: TextAlign.center),
            ),
          ],
        );
        return Scaffold(
          appBar: AppBar(title: Text(text('选择检查路径', 'Choose check paths'))),
          body: Align(
            alignment: Alignment.topCenter,
            child: ConstrainedBox(
              constraints:
                  const BoxConstraints(maxWidth: ConnectionActionDock.maxWidth),
              child: CustomScrollView(
                key: const Key('verification-path-list'),
                keyboardDismissBehavior:
                    ScrollViewKeyboardDismissBehavior.onDrag,
                slivers: [
                  SliverPadding(
                    padding: NetPilotLayout.pagePadding.copyWith(bottom: 8),
                    sliver: SliverToBoxAdapter(
                      child: ExperienceSection(
                        radius: NetPilotRadii.hero,
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.stretch,
                          children: [
                            Padding(
                              padding: const EdgeInsets.all(14),
                              child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Text(
                                      editable
                                          ? text('选择要比较的路径。开始检查前不会发送请求。',
                                              'Choose paths to compare. No request is sent until you start the check.')
                                          : text('配置或连接已变化，请返回后重新打开检查。',
                                              'The configuration or connection changed. Go back and reopen the check.'),
                                      style: type.bodyMedium),
                                  const SizedBox(height: 10),
                                  TextField(
                                    key: const Key('verification-path-search'),
                                    onChanged: (value) =>
                                        setState(() => _search = value.trim()),
                                    decoration: InputDecoration(
                                      prefixIcon:
                                          const Icon(Icons.search, size: 20),
                                      hintText: text('搜索路径', 'Search paths'),
                                    ),
                                  ),
                                ],
                              ),
                            ),
                            const Divider(indent: 14, endIndent: 14),
                            ListTile(
                              key: const Key('verification-paths-automatic'),
                              leading: const ExperienceIconTile(
                                  Icons.alt_route_rounded,
                                  tone: ExperienceTone.action,
                                  size: 36),
                              title: Text(
                                  text('按当前规则检查', 'Check current rule paths'),
                                  style: type.titleSmall),
                              subtitle: Text(text('由当前规则和选路范围决定，最多两条路径',
                                  'Use the current rule and permitted scope, up to two paths')),
                              trailing: const Icon(Icons.chevron_right_rounded),
                              onTap: editable
                                  ? () => Navigator.pop(context, <String>{})
                                  : null,
                            ),
                          ],
                        ),
                      ),
                    ),
                  ),
                  if (inlineConfirm)
                    SliverToBoxAdapter(
                      child: Padding(
                        padding: NetPilotLayout.pagePadding,
                        child: confirm,
                      ),
                    ),
                  SliverPadding(
                    padding: NetPilotLayout.pagePadding.copyWith(top: 0),
                    sliver: paths.isEmpty
                        ? SliverToBoxAdapter(
                            child: ExperienceSection(
                              radius: NetPilotRadii.hero,
                              child: Padding(
                                padding: const EdgeInsets.all(14),
                                child:
                                    Text(text('没有匹配的路径', 'No matching paths')),
                              ),
                            ),
                          )
                        : SliverList.builder(
                            itemCount: paths.length,
                            itemBuilder: (context, index) {
                              final path = paths[index];
                              final selected = _selected.contains(path);
                              return Padding(
                                padding: const EdgeInsets.only(bottom: 6),
                                child: ExperienceSection(
                                  radius: NetPilotRadii.hero,
                                  tone: selected
                                      ? ExperienceTone.action
                                      : ExperienceTone.neutral,
                                  child: CheckboxListTile(
                                    key: ValueKey('verification-path-$path'),
                                    title: Text(path, style: type.titleSmall),
                                    controlAffinity:
                                        ListTileControlAffinity.leading,
                                    value: selected,
                                    onChanged: !editable ||
                                            _selected.length >= 8 && !selected
                                        ? null
                                        : (checked) => setState(() {
                                              if (checked == true) {
                                                _selected.add(path);
                                              } else {
                                                _selected.remove(path);
                                              }
                                            }),
                                  ),
                                ),
                              );
                            },
                          ),
                  ),
                ],
              ),
            ),
          ),
          bottomNavigationBar: ConnectionActionDock(
            keyboardInset: keyboard,
            controls: widget.connectionControlsBuilder(context,
                localOperationInProgress: false, compact: true),
            action: inlineConfirm ? null : confirm,
          ),
        );
      });
}
