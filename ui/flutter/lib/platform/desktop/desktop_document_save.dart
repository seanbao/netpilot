import 'dart:convert';
import 'dart:ffi';
import 'dart:io';
import 'dart:isolate';
import 'dart:math';

import 'package:ffi/ffi.dart';
import 'package:flutter/foundation.dart' show visibleForTesting;

/// A Linux save chooser can authorize replacement of an existing document.
Future<File> saveDesktopDocument(File file, String text,
    {bool pickedForSave = false, bool allowOverwrite = false}) async {
  final path = file.absolute.path;
  await Isolate.run(() => stageAndPublishDesktopDocument(path, text,
      pickedForSave: pickedForSave, allowOverwrite: allowOverwrite));
  return file;
}

@visibleForTesting
void stageAndPublishDesktopDocument(String path, String text,
    {void Function()? beforePublish,
    void Function(int)? beforeWrite,
    bool allowAnonymousFile = true,
    bool pickedForSave = false,
    bool allowOverwrite = false,
    String? runtimeDirectory}) {
  if (path.contains('\x00')) {
    throw FileSystemException('Invalid export path', path);
  }
  using((arena) {
    final bytes = utf8.encode(text);
    final data = arena<Uint8>(max(1, bytes.length));
    data.asTypedList(bytes.length).setAll(0, bytes);
    if (Platform.isWindows) {
      _saveWindows(path, data, bytes.length, arena, beforePublish);
    } else {
      _savePosix(path, data, bytes.length, arena, beforePublish,
          allowAnonymousFile: allowAnonymousFile,
          pickedForSave: pickedForSave,
          allowOverwrite: allowOverwrite,
          beforeWrite: beforeWrite,
          runtimeDirectory: runtimeDirectory);
    }
  });
}

final _libc = DynamicLibrary.process();
typedef _FdOp = Int32 Function(Int32);

final class PortalReplacementUnavailable extends FileSystemException {
  PortalReplacementUnavailable(String path, OSError cause)
      : super('Atomic replacement is unavailable', path, cause);
}

String desktopSaveError(FileSystemException error, bool zh) {
  if (error is PortalReplacementUnavailable) {
    return zh
        ? '此位置无法安全替换原文件。请选择新文件名。'
        : 'This location cannot replace the original safely. Choose a new filename.';
  }
  final code = error.osError?.errorCode;
  if (Platform.isWindows ? (code == 80 || code == 183) : code == 17) {
    return zh
        ? '文件已存在。请选择新文件名。'
        : 'File already exists. Choose a new filename.';
  }
  return error.osError?.message ?? error.message;
}

Never _posixError(String operation, String path, {bool portalReplace = false}) {
  final errno = _libc
      .lookupFunction<Pointer<Int32> Function(), Pointer<Int32> Function()>(
          Platform.isMacOS ? '__error' : '__errno_location')();
  final code = errno.value;
  final strerror = _libc.lookupFunction<Pointer<Utf8> Function(Int32),
      Pointer<Utf8> Function(int)>('strerror');
  final cause = OSError(strerror(code).toDartString(), code);
  if (portalReplace) throw PortalReplacementUnavailable(path, cause);
  throw FileSystemException(operation, path, cause);
}

final _openAt = _libc.lookupFunction<
    Int32 Function(Int32, Pointer<Utf8>, Int32, VarArgs<(Uint32,)>),
    int Function(int, Pointer<Utf8>, int, int)>('openat');
final _close = _libc.lookupFunction<_FdOp, int Function(int)>('close');

void _writePosix(int fd, Pointer<Uint8> data, int length, String path,
    void Function(int)? beforeWrite) {
  final write = _libc.lookupFunction<
      IntPtr Function(Int32, Pointer<Uint8>, Size),
      int Function(int, Pointer<Uint8>, int)>('write');
  final sync = _libc.lookupFunction<_FdOp, int Function(int)>('fsync');
  beforeWrite?.call(fd);
  var offset = 0;
  while (offset < length) {
    final n = write(fd, data + offset, length - offset);
    if (n <= 0) _posixError('Write document', path);
    offset += n;
  }
  if (sync(fd) != 0) _posixError('Flush document', path);
}

bool _singleFileGrant(String path, String? runtimeDirectory) {
  final uid =
      _libc.lookupFunction<Uint32 Function(), int Function()>('getuid')();
  final roots = {
    '/run/user/$uid',
    runtimeDirectory ?? Platform.environment['XDG_RUNTIME_DIR']
  };
  for (final root in roots.whereType<String>()) {
    if (!root.startsWith('/')) continue;
    final prefix = '$root/doc/';
    if (!path.startsWith(prefix)) continue;
    final parts = path.substring(prefix.length).split('/');
    if (parts.length == 2 &&
        RegExp(r'^[A-Za-z0-9_-]+$').hasMatch(parts.first) &&
        parts.last.isNotEmpty &&
        parts.last != '.' &&
        parts.last != '..') {
      return true;
    }
  }
  return false;
}

void _savePosix(String path, Pointer<Uint8> data, int length, Arena arena,
    void Function()? beforePublish,
    {required bool allowAnonymousFile,
    required bool pickedForSave,
    required bool allowOverwrite,
    required void Function(int)? beforeWrite,
    required String? runtimeDirectory}) {
  final parent = File(path).parent;
  final target = path.toNativeUtf8(allocator: arena);
  const privateMode = 0x180; // 0600
  final arm = Abi.current() == Abi.linuxArm64 || Abi.current() == Abi.linuxArm;
  final directoryFlag = Platform.isMacOS ? 0x100000 : (arm ? 0x4000 : 0x10000);
  final noFollow = Platform.isMacOS ? 0x100 : (arm ? 0x8000 : 0x20000);
  final closeOnExec = Platform.isMacOS ? 0x1000000 : 0x80000;
  final selected = Platform.isLinux && pickedForSave;
  final portal = selected && _singleFileGrant(path, runtimeDirectory);
  final replace = selected && allowOverwrite;
  if (replace &&
      FileSystemEntity.typeSync(path, followLinks: false) !=
          FileSystemEntityType.file) {
    throw FileSystemException('Expected a regular document', path);
  }
  if (Platform.isLinux && allowAnonymousFile && !replace && !portal) {
    // O_TMPFILE | O_WRONLY: an unnamed private inode on this volume. Closing
    // its only descriptor also cleans up a failed or interrupted export.
    final fd = _openAt(-1, parent.path.toNativeUtf8(allocator: arena),
        0x400001 | directoryFlag | closeOnExec, privateMode);
    if (fd >= 0) {
      try {
        _writePosix(fd, data, length, path, beforeWrite);
        beforePublish?.call();
        final link = _libc.lookupFunction<
            Int32 Function(Int32, Pointer<Utf8>, Int32, Pointer<Utf8>, Int32),
            int Function(
                int, Pointer<Utf8>, int, Pointer<Utf8>, int)>('linkat');
        // procfs identifies the open inode. AT_SYMLINK_FOLLOW applies only to
        // that source, and linkat fails atomically for every occupied destination.
        final source = '/proc/self/fd/$fd'.toNativeUtf8(allocator: arena);
        if (link(-1, source, -1, target, 0x400) != 0) {
          _posixError('Publish export', path);
        }
      } finally {
        if (_close(fd) != 0) _posixError('Close staging file', path);
      }
      return;
    }
  }

  // A document portal accepts a sibling temporary file but need not allow
  // subdirectories. Elsewhere keep the staging file in a private directory.
  final stage = portal ? parent : parent.createTempSync('.netpilot-save-');
  final stageName = stage.path.toNativeUtf8(allocator: arena);
  final name =
      (portal ? _stagingName() : 'document').toNativeUtf8(allocator: arena);
  // O_PATH can pin a portal directory with search-only permissions.
  final directory = _openAt(-1, stageName,
      directoryFlag | noFollow | closeOnExec | (portal ? 0x200000 : 0), 0);
  if (directory < 0) {
    _posixError('Open export directory', stage.path,
        portalReplace: portal && replace);
  }
  final unlink = _libc.lookupFunction<
      Int32 Function(Int32, Pointer<Utf8>, Int32),
      int Function(int, Pointer<Utf8>, int)>('unlinkat');
  final rmdir = _libc.lookupFunction<Int32 Function(Pointer<Utf8>),
      int Function(Pointer<Utf8>)>('rmdir');
  var owned = false;
  try {
    final chmod = _libc.lookupFunction<Int32 Function(Int32, Uint32),
        int Function(int, int)>('fchmod');
    if (!portal && chmod(directory, 0x1c0) != 0) {
      _posixError('Secure private export directory', stage.path);
    }
    final flags =
        Platform.isMacOS ? 0x0a01 : 0x00c1; // O_WRONLY | O_CREAT | O_EXCL
    final fd = _openAt(directory, name, flags | closeOnExec, privateMode);
    if (fd < 0) {
      _posixError('Create staging file', path,
          portalReplace: portal && replace);
    }
    owned = true;
    try {
      _writePosix(fd, data, length, path, beforeWrite);
    } finally {
      if (_close(fd) != 0) _posixError('Close staging file', path);
    }
    beforePublish?.call();
    final rename = _libc.lookupFunction<
        Int32 Function(Int32, Pointer<Utf8>, Int32, Pointer<Utf8>, Uint32),
        int Function(int, Pointer<Utf8>, int, Pointer<Utf8>,
            int)>(Platform.isMacOS ? 'renameatx_np' : 'renameat2');
    if (replace &&
        FileSystemEntity.typeSync(path, followLinks: false) !=
            FileSystemEntityType.file) {
      throw FileSystemException(
          'Selected document changed before replacement', path);
    }
    // An unoccupied name still requires RENAME_EXCL / RENAME_NOREPLACE.
    final renameFlags = replace ? 0 : (Platform.isMacOS ? 4 : 1);
    final destDir = portal ? directory : -1;
    final destName = portal
        ? File(path).uri.pathSegments.last.toNativeUtf8(allocator: arena)
        : target;
    if (rename(directory, name, destDir, destName, renameFlags) != 0) {
      _posixError('Publish export', path, portalReplace: portal && replace);
    }
    owned = false;
  } finally {
    try {
      if (owned && unlink(directory, name, 0) != 0) {
        _posixError('Remove staging file', path,
            portalReplace: portal && replace);
      }
    } finally {
      _close(directory);
      if (!portal && rmdir(stageName) != 0) {
        _posixError('Remove private export directory', stage.path);
      }
    }
  }
}

String _stagingName() {
  final random = Random.secure();
  final nonce = List.generate(
      16, (_) => random.nextInt(256).toRadixString(16).padLeft(2, '0')).join();
  return '.netpilot-save-$nonce';
}

final _kernel = DynamicLibrary.open('kernel32.dll');

Never _windowsError(String operation, String path) {
  final code = _kernel
      .lookupFunction<Uint32 Function(), int Function()>('GetLastError')();
  throw FileSystemException(operation, path, OSError(operation, code));
}

/// FILE_RENAME_INFO. FileName is an inline, variable-length UTF-16 buffer.
final class _RenameInfo extends Struct {
  @Uint32()
  external int flags;
  external Pointer<Void> rootDirectory;
  @Uint32()
  external int nameBytes;
  @Uint16()
  external int firstCharacter;
}

final class _SecurityAttributes extends Struct {
  @Uint32()
  external int length;
  external Pointer<Void> descriptor;
  @Int32()
  external int inheritHandle;
}

Pointer<_SecurityAttributes> _ownerOnlySecurity(Arena arena, String path) {
  final convert = DynamicLibrary.open('advapi32.dll').lookupFunction<
          Int32 Function(
              Pointer<Utf16>, Uint32, Pointer<Pointer<Void>>, Pointer<Uint32>),
          int Function(
              Pointer<Utf16>, int, Pointer<Pointer<Void>>, Pointer<Uint32>)>(
      'ConvertStringSecurityDescriptorToSecurityDescriptorW');
  final descriptor = arena<Pointer<Void>>();
  if (convert('D:P(A;;FA;;;OW)'.toNativeUtf16(allocator: arena), 1, descriptor,
          nullptr) ==
      0) {
    _windowsError('Secure staging file', path);
  }
  final free = _kernel.lookupFunction<Pointer<Void> Function(Pointer<Void>),
      Pointer<Void> Function(Pointer<Void>)>('LocalFree');
  arena.using(descriptor.value, free);
  return arena<_SecurityAttributes>()
    ..ref.length = sizeOf<_SecurityAttributes>()
    ..ref.descriptor = descriptor.value;
}

void _saveWindows(String path, Pointer<Uint8> data, int length, Arena arena,
    void Function()? beforePublish) {
  final create = _kernel.lookupFunction<
      IntPtr Function(Pointer<Utf16>, Uint32, Uint32, Pointer<Void>, Uint32,
          Uint32, IntPtr),
      int Function(Pointer<Utf16>, int, int, Pointer<Void>, int, int,
          int)>('CreateFileW');
  final write = _kernel.lookupFunction<
      Int32 Function(
          IntPtr, Pointer<Uint8>, Uint32, Pointer<Uint32>, Pointer<Void>),
      int Function(int, Pointer<Uint8>, int, Pointer<Uint32>,
          Pointer<Void>)>('WriteFile');
  final flush =
      _kernel.lookupFunction<Int32 Function(IntPtr), int Function(int)>(
          'FlushFileBuffers');
  final close = _kernel
      .lookupFunction<Int32 Function(IntPtr), int Function(int)>('CloseHandle');
  final setInfo = _kernel.lookupFunction<
      Int32 Function(IntPtr, Int32, Pointer<Void>, Uint32),
      int Function(int, int, Pointer<Void>, int)>('SetFileInformationByHandle');
  final stage = File.fromUri(File(path).parent.uri.resolve(_stagingName()));
  // GENERIC_WRITE | DELETE, zero sharing, CREATE_NEW. No other handle can
  // read, replace, or delete the staging file before publication.
  final handle = create(stage.path.toNativeUtf16(allocator: arena), 0x40010000,
      0, _ownerOnlySecurity(arena, path).cast(), 1, 0x80, 0);
  if (handle == -1) _windowsError('Create staging file', path);
  var published = false;
  try {
    final written = arena<Uint32>();
    var offset = 0;
    while (offset < length) {
      final chunk = min(length - offset, 1 << 30);
      if (write(handle, data + offset, chunk, written, nullptr) == 0 ||
          written.value == 0) {
        _windowsError('Write staging file', path);
      }
      offset += written.value;
    }
    if (flush(handle) == 0) _windowsError('Flush staging file', path);

    beforePublish?.call();
    final encoded = path.codeUnits;
    final size = sizeOf<_RenameInfo>() + encoded.length * sizeOf<Uint16>();
    final buffer = arena<Uint8>(size);
    final info = buffer.cast<_RenameInfo>().ref;
    info.flags = 0; // ReplaceIfExists = FALSE
    info.rootDirectory = nullptr;
    info.nameBytes = encoded.length * 2;
    final nameOffset = sizeOf<IntPtr>() * 2 + sizeOf<Uint32>();
    (buffer + nameOffset)
        .cast<Uint16>()
        .asTypedList(encoded.length)
        .setAll(0, encoded);
    const fileRenameInfo = 3;
    if (setInfo(handle, fileRenameInfo, buffer.cast(), size) == 0) {
      _windowsError('Publish export', path);
    }
    published = true;
  } finally {
    try {
      if (!published) {
        final remove = arena<Uint8>()..value = 1;
        const fileDispositionInfo = 4;
        if (setInfo(handle, fileDispositionInfo, remove.cast(), 1) == 0) {
          _windowsError('Remove staging file', path);
        }
      }
    } finally {
      close(handle);
    }
  }
}
