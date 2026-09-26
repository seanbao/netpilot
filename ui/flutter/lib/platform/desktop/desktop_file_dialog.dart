import 'dart:convert';
import 'dart:io';

import 'package:flutter/material.dart';

import '../../app_strings.dart';
import '../../bridge/control_v1_profile_file_adapter.dart';

typedef DesktopDocument = ({String name, String content});

/// User-selected desktop files stay in the GUI. Import bytes still enter Core
/// through its bounded content leases and the normal preview/confirmation.
class DesktopFileDialogs {
  DesktopFileDialogs(this.navigator);
  final GlobalKey<NavigatorState> navigator;

  Future<DesktopDocument?> pick() => showDialog<DesktopDocument>(
        context: navigator.currentContext!,
        builder: (_) => const DesktopFileDialog(),
      );

  Future<File?> save(String name, String text) {
    final home =
        Platform.environment[Platform.isWindows ? 'USERPROFILE' : 'HOME'];
    var directory = home == null ? Directory.current : Directory(home);
    final downloads = Directory.fromUri(directory.uri.resolve('Downloads/'));
    if (downloads.existsSync()) directory = downloads;
    final path =
        File.fromUri(directory.uri.resolve(Uri.encodeComponent(name))).path;
    return showDialog<File>(
      context: navigator.currentContext!,
      barrierDismissible: false,
      builder: (_) => DesktopFileDialog(saveText: text, initialPath: path),
    );
  }
}

class DesktopFileDialog extends StatefulWidget {
  const DesktopFileDialog({super.key, this.saveText, this.initialPath = ''});
  final String? saveText;
  final String initialPath;

  @override
  State<DesktopFileDialog> createState() => _DesktopFileDialogState();
}

class _DesktopFileDialogState extends State<DesktopFileDialog> {
  late final _path = TextEditingController(text: widget.initialPath);
  final _content = TextEditingController();
  bool _paste = false;
  bool _busy = false;
  String? _error;

  @override
  void dispose() {
    _path.dispose();
    _content.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final zh = context.t.isZh;
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final saving = widget.saveText;
      if (_paste) {
        if (_content.text.trim().isEmpty ||
            utf8.encode(_content.text).length >
                controlV1ProfileContentMaxBytes) {
          throw FormatException(
              zh ? '请输入 1 MiB 以内的 YAML。' : 'Enter YAML of up to 1 MiB.');
        }
        Navigator.pop(
            context, (name: 'desktop-inline', content: _content.text));
        return;
      }
      final file = File(_path.text.trim());
      if (!file.isAbsolute) {
        throw FormatException(
            zh ? '请输入完整的文件路径。' : 'Enter an absolute file path.');
      }
      if (saving != null) {
        // Reserve the chosen name before writing so a pre-existing report,
        // source profile or other document cannot be truncated.
        await file.create(exclusive: true);
        await file.writeAsString(saving, flush: true);
        if (mounted) Navigator.pop(context, file);
        return;
      }
      if (await FileSystemEntity.type(file.path) != FileSystemEntityType.file) {
        throw FormatException(zh ? '请选择可读取的普通文件。' : 'Choose a readable file.');
      }
      final input = await file.open();
      late DesktopDocument document;
      try {
        final bytes = await input.read(controlV1ProfileTransferMaxBytes + 1);
        if (bytes.isEmpty || bytes.length > controlV1ProfileTransferMaxBytes) {
          throw FormatException(zh
              ? '文件须在 4 MiB 以内且有内容。'
              : 'Choose a nonempty file of up to 4 MiB.');
        }
        document =
            (name: file.uri.pathSegments.last, content: utf8.decode(bytes));
      } finally {
        await input.close();
      }
      if (mounted) Navigator.pop(context, document);
    } on FormatException catch (error) {
      if (mounted) setState(() => _error = error.message);
    } on FileSystemException catch (error) {
      if (mounted) {
        setState(() => _error = error.osError?.message ?? error.message);
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = context.t;
    final zh = t.isZh;
    final saving = widget.saveText != null;
    final pathLabel = zh ? '文件路径' : 'File path';
    return PopScope(
      canPop: !_busy,
      child: AlertDialog(
        title: Text(saving ? (zh ? '保存到文件' : 'Save to file') : t.importProfile),
        content: SizedBox(
            width: 480,
            child: SingleChildScrollView(
                child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                if (!saving) ...[
                  SegmentedButton<bool>(
                    segments: [
                      ButtonSegment(value: false, label: Text(pathLabel)),
                      ButtonSegment(
                          value: true,
                          label: Text(zh ? '粘贴 YAML' : 'Paste YAML'))
                    ],
                    selected: {_paste},
                    onSelectionChanged: _busy
                        ? null
                        : (v) => setState(() {
                              _paste = v.single;
                              _error = null;
                            }),
                  ),
                  const SizedBox(height: 16),
                ],
                TextField(
                  controller: _paste ? _content : _path,
                  enabled: !_busy,
                  autofocus: true,
                  autocorrect: false,
                  enableSuggestions: false,
                  minLines: _paste ? 5 : 1,
                  maxLines: _paste ? 9 : 1,
                  decoration: InputDecoration(
                      labelText: _paste ? 'YAML' : pathLabel,
                      errorText: _error,
                      helperText: saving
                          ? (zh ? '选择新文件名' : 'Choose a new filename')
                          : null),
                ),
              ],
            ))),
        actions: [
          TextButton(
              onPressed: _busy ? null : () => Navigator.pop(context),
              child: Text(t.cancel)),
          FilledButton(
              onPressed: _busy ? null : _submit,
              child: Text(
                  saving ? (zh ? '保存' : 'Save') : (zh ? '预览' : 'Preview'))),
        ],
      ),
    );
  }
}
