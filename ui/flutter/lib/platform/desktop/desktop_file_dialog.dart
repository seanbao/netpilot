import 'dart:convert';
import 'dart:io';

import 'package:flutter/material.dart';

import '../../app_strings.dart';
import '../../bridge/control_v1_profile_file_adapter.dart';
import '../../bridge/control_v1_transport.dart'
    show DesktopWindowTransport, DesktopFileSelection;
import 'desktop_document_save.dart';
import 'desktop_handoff_file.dart';

typedef DesktopDocument = ({String name, String content});

/// User-selected desktop files stay in the GUI. Import bytes still enter Core
/// through its bounded content leases and the normal preview/confirmation.
class DesktopFileDialogs {
  DesktopFileDialogs(this.navigator,
      {this.choosePath = _chooseNativePath,
      this.writeDocument = saveDesktopDocument});
  final GlobalKey<NavigatorState> navigator;
  // null means the native facility was unavailable; empty means cancelled.
  final Future<DesktopFileSelection?> Function(String? suggestedSavePath)
      choosePath;
  final Future<File> Function(File, String,
      {required bool pickedForSave,
      required bool allowOverwrite}) writeDocument;

  Future<DesktopDocument?> pick() async {
    final path = (await choosePath(null))?.path;
    if (path == '') return null;
    final context = navigator.currentContext;
    if (context == null || !context.mounted) return null;
    final zh = context.t.isZh;
    String? error;
    if (path != null) {
      try {
        return await _readDocument(File(path), zh);
      } on FormatException catch (e) {
        error = e.message;
      } on FileSystemException catch (e) {
        error = e.osError?.message ?? e.message;
      }
    }
    if (!context.mounted) return null;
    return showDialog<DesktopDocument>(
        context: context,
        builder: (_) =>
            DesktopFileDialog(initialPath: path ?? '', initialError: error));
  }

  Future<File?> save(String name, String text) async {
    final home =
        Platform.environment[Platform.isWindows ? 'USERPROFILE' : 'HOME'];
    var directory = home == null ? Directory.current : Directory(home);
    final downloads = Directory.fromUri(directory.uri.resolve('Downloads/'));
    if (downloads.existsSync()) directory = downloads;
    String suggestion(String filename) =>
        File.fromUri(directory.uri.resolve(Uri.encodeComponent(filename))).path;
    var path = suggestion(name);
    var selected = await choosePath(path);
    FileSystemException? error;
    while (selected != null) {
      if (selected.path.isEmpty) return null;
      final file = File(selected.path);
      try {
        return await writeDocument(file, text,
            pickedForSave: true, allowOverwrite: selected.allowOverwrite);
      } on PortalReplacementUnavailable catch (e) {
        final context = navigator.currentContext;
        if (context == null || !context.mounted) return null;
        final retry = await showDialog<bool>(
            context: context,
            builder: (dialog) => AlertDialog(
                  content: Text(desktopSaveError(e, dialog.t.isZh)),
                  actions: [
                    TextButton(
                        onPressed: () => Navigator.pop(dialog, false),
                        child: Text(dialog.t.cancel)),
                    FilledButton(
                        onPressed: () => Navigator.pop(dialog, true),
                        child: Text(dialog.t.isZh ? '另存为…' : 'Save as…')),
                  ],
                ));
        if (retry != true) return null;
        final basename = file.uri.pathSegments.last;
        final dot = basename.lastIndexOf('.');
        final split = dot > 0 ? dot : basename.length;
        path = suggestion(basename.replaceRange(split, split, '-copy'));
        selected = await choosePath(path);
      } on FileSystemException catch (e) {
        error = e;
        break;
      }
    }
    final context = navigator.currentContext;
    if (context == null || !context.mounted) return null;
    return showDialog<File>(
      context: context,
      barrierDismissible: false,
      builder: (_) => DesktopFileDialog(
          saveText: text,
          initialPath: selected?.path ?? path,
          initialError:
              error == null ? null : desktopSaveError(error, context.t.isZh)),
    );
  }
}

class DesktopFileDialog extends StatefulWidget {
  const DesktopFileDialog(
      {super.key, this.saveText, this.initialPath = '', this.initialError});
  final String? saveText;
  final String initialPath;
  final String? initialError;

  @override
  State<DesktopFileDialog> createState() => _DesktopFileDialogState();
}

class _DesktopFileDialogState extends State<DesktopFileDialog> {
  late final _path = TextEditingController(text: widget.initialPath);
  final _content = TextEditingController();
  bool _paste = false;
  bool _busy = false;
  late String? _error = widget.initialError;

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
        await saveDesktopDocument(file, saving);
        if (mounted) Navigator.pop(context, file);
        return;
      }
      final document = await _readDocument(file, zh);
      if (mounted) Navigator.pop(context, document);
    } on FormatException catch (error) {
      if (mounted) setState(() => _error = error.message);
    } on FileSystemException catch (error) {
      if (mounted) {
        setState(() => _error = widget.saveText != null
            ? desktopSaveError(error, zh)
            : error.osError?.message ?? error.message);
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

Future<DesktopDocument> _readDocument(File file, bool zh) async {
  if (!file.isAbsolute ||
      await FileSystemEntity.type(file.path) != FileSystemEntityType.file) {
    throw FormatException(zh ? '请选择可读取的普通文件。' : 'Choose a readable file.');
  }
  final input = await file.open();
  try {
    final bytes = await input.read(controlV1ProfileTransferMaxBytes + 1);
    if (bytes.isEmpty || bytes.length > controlV1ProfileTransferMaxBytes) {
      throw FormatException(
          zh ? '文件须在 4 MiB 以内且有内容。' : 'Choose a nonempty file of up to 4 MiB.');
    }
    return (
      name: file.uri.pathSegments.last,
      content: decodeDesktopDocument(bytes)
    );
  } finally {
    await input.close();
  }
}

Future<DesktopFileSelection?> _chooseNativePath(
    String? suggestedSavePath) async {
  if (Platform.isLinux || Platform.isWindows) {
    const window = DesktopWindowTransport(name: 'netpilot/desktop-window');
    final path = await window.chooseFile(suggestedSavePath);
    if (path != null) return path;
  }
  final env = Platform.environment;
  if (env.containsKey('FLUTTER_TEST')) return null;
  return chooseFallbackPath(
      suggestedSavePath,
      env,
      (program, args) => Process.run(program, args,
          environment: {'NETPILOT_DIALOG_SAVE_PATH': suggestedSavePath ?? ''},
          stdoutEncoding: utf8));
}

@visibleForTesting
Future<DesktopFileSelection?> chooseFallbackPath(
    String? suggestedSavePath,
    Map<String, String> env,
    Future<ProcessResult> Function(String, List<String>) run) async {
  final saving = suggestedSavePath != null;
  final choices = <(String, List<String>)>[];
  if (Platform.isLinux &&
      ((env['DISPLAY'] ?? '').isNotEmpty ||
          (env['WAYLAND_DISPLAY'] ?? '').isNotEmpty)) {
    choices.add((
      'zenity',
      [
        '--file-selection',
        '--title=NetPilot',
        if (saving) ...['--save', '--filename=$suggestedSavePath'] else
          '--file-filter=YAML (*.yaml *.yml) | *.yaml *.yml',
        '--file-filter=All files | *',
      ]
    ));
    choices.add((
      'kdialog',
      [
        saving ? '--getsavefilename' : '--getopenfilename',
        suggestedSavePath ?? '',
        '*.yaml *.yml|YAML profiles\n*|All files',
        '--title',
        'NetPilot',
      ]
    ));
  } else if (Platform.isWindows && (env['SystemRoot'] ?? '').isNotEmpty) {
    const dialog = r"""
$ErrorActionPreference = 'Stop'
if (![Environment]::UserInteractive) { exit 2 }
[Console]::OutputEncoding = [Text.UTF8Encoding]::new($false)
Add-Type -AssemblyName System.Windows.Forms
if ($env:NETPILOT_DIALOG_SAVE_PATH) {
  $d = New-Object Windows.Forms.SaveFileDialog
  $d.InitialDirectory = [IO.Path]::GetDirectoryName($env:NETPILOT_DIALOG_SAVE_PATH)
  $d.FileName = [IO.Path]::GetFileName($env:NETPILOT_DIALOG_SAVE_PATH)
} else {
  $d = New-Object Windows.Forms.OpenFileDialog
}
try {
  $d.Title = 'NetPilot'
  $d.Filter = 'YAML files (*.yaml;*.yml)|*.yaml;*.yml|All files (*.*)|*.*'
  if ($env:NETPILOT_DIALOG_SAVE_PATH -and $d.FileName -notmatch '\.ya?ml$') { $d.FilterIndex = 2 }
  if ($d.ShowDialog() -eq 'OK') { [Console]::Write($d.FileName) } else { exit 1 }
} finally { $d.Dispose() }
""";
    choices.add((
      '${env['SystemRoot']}\\System32\\WindowsPowerShell\\v1.0\\powershell.exe',
      [
        '-NoProfile',
        '-NonInteractive',
        '-WindowStyle',
        'Hidden',
        '-STA',
        '-Command',
        dialog
      ]
    ));
  }
  for (final (program, args) in choices) {
    try {
      final result = await run(program, args);
      if (result.exitCode == 1 && result.stderr.toString().trim().isEmpty) {
        return (path: '', allowOverwrite: false);
      }
      if (result.exitCode == 0) {
        final path =
            result.stdout.toString().replaceFirst(RegExp(r'\r?\n$'), '');
        if (path.isEmpty || File(path).isAbsolute) {
          // Zenity returns only the filename. Ask once for this exact path
          // if it exists, so a file appearing after selection has no implicit
          // overwrite consent.
          if (program == 'zenity' &&
              saving &&
              path.isNotEmpty &&
              FileSystemEntity.typeSync(path, followLinks: false) ==
                  FileSystemEntityType.file) {
            final question = Platform.localeName.startsWith('zh')
                ? '替换现有文件“$path”？'
                : 'Replace the existing file “$path”?';
            final answer = await run(program, [
              '--question',
              '--default-cancel',
              '--no-markup',
              '--text=$question'
            ]);
            return answer.exitCode == 0
                ? (path: path, allowOverwrite: true)
                : (path: '', allowOverwrite: false);
          }
          return (path: path, allowOverwrite: false);
        }
      }
    } on ProcessException {
      continue;
    }
  }
  return null;
}
