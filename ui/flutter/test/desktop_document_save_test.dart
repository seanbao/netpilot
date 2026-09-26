import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/platform/desktop/desktop_document_save.dart';

void main() {
  late Directory directory;
  setUp(() =>
      directory = Directory.systemTemp.createTempSync('netpilot-save-test-'));
  tearDown(() => directory.deleteSync(recursive: true));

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
