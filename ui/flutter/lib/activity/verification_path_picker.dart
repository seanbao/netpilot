import 'package:flutter/material.dart';
import '../design/connection_controls.dart';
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
        return Scaffold(
          appBar: AppBar(title: Text(text('选择检查路径', 'Choose check paths'))),
          body: CustomScrollView(
              key: const Key('verification-path-list'),
              slivers: [
                SliverToBoxAdapter(
                    child: Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: [
                      Padding(
                          padding: const EdgeInsets.fromLTRB(20, 8, 20, 12),
                          child: Text(editable
                              ? text('选择要比较的路径。开始检查前不会发送请求。',
                                  'Choose paths to compare. No request is sent until you start the check.')
                              : text('配置或连接已变化，请返回后重新打开检查。',
                                  'The configuration or connection changed. Go back and reopen the check.'))),
                      Padding(
                          padding: const EdgeInsets.symmetric(horizontal: 20),
                          child: TextField(
                              key: const Key('verification-path-search'),
                              onChanged: (value) =>
                                  setState(() => _search = value),
                              decoration: InputDecoration(
                                  prefixIcon: const Icon(Icons.search),
                                  hintText: text('搜索路径', 'Search paths')))),
                      const SizedBox(height: 8),
                      ListTile(
                          key: const Key('verification-paths-automatic'),
                          leading: const Icon(Icons.auto_awesome_outlined),
                          title:
                              Text(text('按当前规则检查', 'Check current rule paths')),
                          subtitle: Text(text('由当前规则和选路范围决定，最多两条路径',
                              'Use the current rule and permitted scope, up to two paths')),
                          onTap: editable
                              ? () => Navigator.pop(context, <String>{})
                              : null),
                    ])),
                if (paths.isEmpty)
                  SliverToBoxAdapter(
                      child: Padding(
                          padding: const EdgeInsets.all(20),
                          child: Text(text('没有匹配的路径', 'No matching paths'))))
                else
                  SliverPadding(
                      padding: const EdgeInsets.symmetric(horizontal: 8),
                      sliver: SliverList.builder(
                          itemCount: paths.length,
                          itemBuilder: (context, index) {
                            final path = paths[index];
                            return CheckboxListTile(
                                key: ValueKey('verification-path-$path'),
                                title: Text(path),
                                controlAffinity:
                                    ListTileControlAffinity.leading,
                                value: _selected.contains(path),
                                onChanged: !editable ||
                                        _selected.length >= 8 &&
                                            !_selected.contains(path)
                                    ? null
                                    : (selected) => setState(() {
                                          if (selected == true) {
                                            _selected.add(path);
                                          } else {
                                            _selected.remove(path);
                                          }
                                        }));
                          })),
              ]),
          bottomNavigationBar: SafeArea(
              top: false,
              child: Column(mainAxisSize: MainAxisSize.min, children: [
                Padding(
                    padding: const EdgeInsets.fromLTRB(20, 8, 20, 12),
                    child: Row(children: [
                      Expanded(
                          child: Text(text('已选 ${_selected.length}/8 条',
                              '${_selected.length}/8 selected'))),
                      const SizedBox(width: 12),
                      FilledButton(
                          key: const Key('verification-paths-confirm'),
                          onPressed: editable && _selected.isNotEmpty
                              ? () => Navigator.pop(
                                  context, Set<String>.unmodifiable(_selected))
                              : null,
                          child: Text(text('使用所选路径', 'Use selected paths'))),
                    ])),
                widget.connectionControlsBuilder(context,
                    localOperationInProgress: false, compact: true),
              ])),
        );
      });
}
