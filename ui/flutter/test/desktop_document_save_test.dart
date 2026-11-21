import 'dart:ffi';
import 'dart:io';

import 'package:ffi/ffi.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/platform/desktop/desktop_document_save.dart';
import 'package:netpilot/platform/desktop/desktop_file_dialog.dart';

void main() {
  late Directory directory;
  setUp(() =>
      directory = Directory.systemTemp.createTempSync('netpilot-save-test-'));
  tearDown(() => directory.deleteSync(recursive: true));

  test(
      'Zenity confirms an existing destination and exclusively creates a new one',
      () async {
    final target = File('${directory.path}/report.txt');
    var confirm = false;
    final questions = <String>[];
    Future<ProcessResult> zenity(String program, List<String> args) async {
      expect(program, 'zenity');
      if (args.contains('--question')) {
        questions.add(args.singleWhere((a) => a.startsWith('--text=')));
        return ProcessResult(1, confirm ? 0 : 1, '', '');
      }
      expect(args, containsAll(['--file-selection', '--save']));
      return ProcessResult(1, 0, '${target.path}\n', '');
    }

    Future<({String path, bool allowOverwrite})?> choose() =>
        chooseFallbackPath(target.path, {'DISPLAY': ':fixture'}, zenity);
    final create = (await choose())!;
    expect(create, (path: target.path, allowOverwrite: false));
    expect(questions, isEmpty);
    target.writeAsStringSync('claimed after selection');
    await expectLater(
        saveDesktopDocument(target, 'new',
            pickedForSave: true, allowOverwrite: create.allowOverwrite),
        throwsA(isA<FileSystemException>()));
    expect(await choose(), (path: '', allowOverwrite: false));
    expect(target.readAsStringSync(), 'claimed after selection');
    confirm = true;
    final replace = (await choose())!;
    expect(replace, (path: target.path, allowOverwrite: true));
    expect(questions, [contains(target.path), contains(target.path)]);
    await saveDesktopDocument(target, 'confirmed',
        pickedForSave: true, allowOverwrite: replace.allowOverwrite);
    expect(target.readAsStringSync(), 'confirmed');
  }, skip: !Platform.isLinux);

  test('a destination claimed after flush survives publication and cleanup',
      () {
    final target = File.fromUri(directory.uri.resolve('report.txt'));
    expect(
        () => stageAndPublishDesktopDocument(target.path, 'private report',
                beforePublish: () {
              expect(target.existsSync(), isFalse);
              target.writeAsStringSync('claimed by another writer',
                  flush: true);
            }),
        throwsA(isA<FileSystemException>()));
    expect(target.readAsStringSync(), 'claimed by another writer');
    expect(directory.listSync().map((e) => e.path), [target.path]);
  });

  test(
      'a selected regular document is replaced atomically and links are refused',
      () {
    final target = File('${directory.path}/report.txt')
      ..writeAsStringSync('old');
    final original = target.openSync();
    addTearDown(original.closeSync);
    stageAndPublishDesktopDocument(target.path, 'replacement',
        pickedForSave: true,
        allowOverwrite: true,
        beforePublish: () => expect(target.readAsStringSync(), 'old'));
    expect(target.readAsStringSync(), 'replacement');
    expect(original.readSync(8), 'old'.codeUnits);
    final link = Link('${directory.path}/link')..createSync(target.path);
    expect(
        () => stageAndPublishDesktopDocument(link.path, 'bad',
            pickedForSave: true, allowOverwrite: true),
        throwsA(isA<FileSystemException>()));
    final victim = File('${directory.path}/victim')
      ..writeAsStringSync('untouched');
    expect(
        () => stageAndPublishDesktopDocument(target.path, 'bad',
                pickedForSave: true, allowOverwrite: true, beforePublish: () {
              target.deleteSync();
              Link(target.path).createSync(victim.path);
            }),
        throwsA(isA<FileSystemException>()));
    expect(victim.readAsStringSync(), 'untouched');
  }, skip: !Platform.isLinux);

  test(
      'a single-file grant replaces a regular file only by publishing a sibling',
      () {
    final parent = Directory('${directory.path}/doc/a11ce')
      ..createSync(recursive: true);
    final target = File('${parent.path}/report.txt')
      ..writeAsStringSync('long original content');
    final original = target.openSync();
    addTearDown(original.closeSync);
    stageAndPublishDesktopDocument(target.path, 'new',
        pickedForSave: true,
        allowOverwrite: true,
        runtimeDirectory: directory.path, beforePublish: () {
      expect(target.readAsStringSync(), 'long original content');
      final stage =
          parent.listSync().singleWhere((entry) => entry.path != target.path);
      expect((stage as File).readAsStringSync(), 'new');
    });
    expect(original.readSync(64), 'long original content'.codeUnits);
    expect(target.readAsStringSync(), 'new');
    expect(parent.listSync().map((entry) => entry.path), [target.path]);
    final victim = File('${directory.path}/victim')
      ..writeAsStringSync('unchanged');
    expect(
        () => stageAndPublishDesktopDocument(target.path, 'bad',
                pickedForSave: true,
                allowOverwrite: true,
                runtimeDirectory: directory.path, beforePublish: () {
              target.deleteSync();
              Link(target.path).createSync(victim.path);
            }),
        throwsA(isA<FileSystemException>()));
    expect(victim.readAsStringSync(), 'unchanged');
  }, skip: !Platform.isLinux);

  test(
      'a portal refusing atomic replacement preserves the original and explains recovery',
      () {
    final parent = Directory('${directory.path}/doc/abc')
      ..createSync(recursive: true);
    final target = File('${parent.path}/export')..writeAsStringSync('original');
    expect(Process.runSync('chmod', ['0500', parent.path]).exitCode, 0);
    addTearDown(() => Process.runSync('chmod', ['0700', parent.path]));
    expect(
        () => stageAndPublishDesktopDocument(target.path, 'replacement',
            pickedForSave: true,
            allowOverwrite: true,
            runtimeDirectory: directory.path),
        throwsA(isA<FileSystemException>()
            .having((e) => desktopSaveError(e, false), 'English',
                contains('Choose a new filename'))
            .having((e) => desktopSaveError(e, true), 'Chinese',
                contains('请选择新文件名'))));
    expect(target.readAsStringSync(), 'original');
    expect(parent.listSync().map((entry) => entry.path), [target.path]);
  }, skip: !Platform.isLinux);

  for (final portal in [false, true]) {
    test(
        'chooser create intent survives early and late collisions (portal=$portal)',
        () {
      final parent = portal
          ? (Directory('${directory.path}/doc/grant')
            ..createSync(recursive: true))
          : directory;
      final target = File('${parent.path}/export');
      void create({void Function()? beforePublish}) =>
          stageAndPublishDesktopDocument(target.path, 'first',
              pickedForSave: true,
              allowOverwrite: false,
              runtimeDirectory: directory.path,
              beforePublish: beforePublish);
      final collision = throwsA(isA<FileSystemException>().having(
          (e) => desktopSaveError(e, false),
          'collision',
          contains('File already exists')));
      expect(
          () =>
              create(beforePublish: () => target.writeAsStringSync('claimed')),
          collision);
      expect(create, collision);
      expect(target.readAsStringSync(), 'claimed');
      expect(parent.listSync().map((entry) => entry.path), [target.path]);
      target.deleteSync();
      create();
      expect(target.readAsStringSync(), 'first');
    }, skip: !Platform.isLinux);
  }

  for (final (device, operation) in [
    ('/dev/full', 'Write'),
    ('/dev/null', 'Flush')
  ]) {
    test(
        'portal staging ${operation.toLowerCase()} failure leaves every original byte intact',
        () {
      final parent = Directory('${directory.path}/doc/grant')
        ..createSync(recursive: true);
      final original = List.generate(4096, (i) => i % 256);
      final target = File('${parent.path}/export')..writeAsBytesSync(original);
      final libc = DynamicLibrary.process();
      final open = libc.lookupFunction<
          Int32 Function(Pointer<Utf8>, Int32, VarArgs<(Uint32,)>),
          int Function(Pointer<Utf8>, int, int)>('open');
      final dup2 = libc.lookupFunction<Int32 Function(Int32, Int32),
          int Function(int, int)>('dup2');
      final close = libc
          .lookupFunction<Int32 Function(Int32), int Function(int)>('close');
      expect(
          () => stageAndPublishDesktopDocument(target.path, 'replacement',
              pickedForSave: true,
              allowOverwrite: true,
              runtimeDirectory: directory.path,
              beforeWrite: (fd) => using((arena) {
                    // Redirect only the staging descriptor. The real syscalls now
                    // return ENOSPC during write or EINVAL during fsync.
                    final faulty =
                        open(device.toNativeUtf8(allocator: arena), 1, 0);
                    expect(faulty, greaterThanOrEqualTo(0));
                    try {
                      expect(dup2(faulty, fd), fd);
                    } finally {
                      close(faulty);
                    }
                  })),
          throwsA(isA<FileSystemException>()
              .having((e) => e.message, 'operation', '$operation document')));
      expect(target.readAsBytesSync(), original);
      expect(parent.listSync().map((entry) => entry.path), [target.path]);
    }, skip: !Platform.isLinux);
  }

  test('concurrent exports publish one complete document and remove staging',
      () async {
    final target = File.fromUri(directory.uri.resolve('report.txt'));
    final texts = List.generate(5, (i) => 'report $i · 中文\n' * 8192);
    final writers = texts.map((text) async {
      try {
        await saveDesktopDocument(target, text);
        return text;
      } on FileSystemException {
        return null;
      }
    }).toList();
    final winners = (await Future.wait(writers)).whereType<String>().toList();
    expect(winners, hasLength(1));
    expect(target.readAsStringSync(), winners.single);
    expect(directory.listSync().map((e) => e.path), [target.path]);
  });

  test('named private staging publishes exclusively and removes its own file',
      () {
    final target = File.fromUri(directory.uri.resolve('report.txt'));
    stageAndPublishDesktopDocument(target.path, 'first',
        allowAnonymousFile: false);
    expect(target.readAsStringSync(), 'first');
    expect(
        () => stageAndPublishDesktopDocument(target.path, 'second',
            allowAnonymousFile: false),
        throwsA(isA<FileSystemException>()));
    expect(target.readAsStringSync(), 'first');
    expect(directory.listSync().map((entry) => entry.path), [target.path]);
  });

  test(
      'occupied destination entries survive failures, including directories and links',
      () async {
    final existing = File.fromUri(directory.uri.resolve('existing'))
      ..writeAsStringSync('original');
    final folder = Directory.fromUri(directory.uri.resolve('folder'))
      ..createSync();
    final targets = [existing.path, folder.path];
    if (!Platform.isWindows) {
      // A dangling link also occupies its name even though File.exists is false.
      for (final name in ['existing', 'missing']) {
        final link = Link.fromUri(directory.uri.resolve('link-$name'))
          ..createSync(name);
        targets.add(link.path);
      }
    }
    for (final path in targets) {
      await expectLater(saveDesktopDocument(File(path), 'new'),
          throwsA(isA<FileSystemException>()));
    }
    expect(existing.readAsStringSync(), 'original');
    expect(folder.listSync(), isEmpty);
    expect(directory.listSync(followLinks: false).map((e) => e.path),
        unorderedEquals(targets));
    if (!Platform.isWindows) {
      expect(Link.fromUri(directory.uri.resolve('link-missing')).targetSync(),
          'missing');
      expect(Link.fromUri(directory.uri.resolve('link-existing')).targetSync(),
          'existing');
    }
  });
}
