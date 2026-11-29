import 'dart:convert';
import 'dart:ffi';
import 'dart:io';
import 'dart:isolate';
import 'dart:typed_data';

import 'package:ffi/ffi.dart';

import '../../bridge/control_v1_profile_file_adapter.dart'
    show controlV1ProfileContentMaxBytes;

/// Read from a pinned regular file. Checking the pathname and then opening it
/// would allow a rename to substitute a link, device or blocking FIFO.
Future<String?> readDesktopHandoffFile(File file) =>
    Isolate.run(() => using((arena) {
          if (Platform.isLinux) return _readLinux(file, arena);
          if (Platform.isWindows) return _readWindows(file, arena);
          return null;
        }));

String? _readBounded(File file) {
  final input = file.openSync();
  try {
    final length = input.lengthSync();
    if (length <= 0 || length > controlV1ProfileContentMaxBytes) return null;
    final bytes = Uint8List(length);
    var offset = 0;
    while (offset < length) {
      final count = input.readIntoSync(bytes, offset);
      if (count == 0) return null;
      offset += count;
    }
    // A growing file must not spend even one byte beyond the approved length.
    if (input.lengthSync() != length) return null;
    return decodeDesktopDocument(bytes);
  } finally {
    input.closeSync();
  }
}

/// Preserve the exact source bytes when the staging client re-encodes the text.
String decodeDesktopDocument(List<int> bytes) {
  final text = utf8.decode(bytes);
  final hadBom = bytes.length >= 3 &&
      bytes[0] == 0xef &&
      bytes[1] == 0xbb &&
      bytes[2] == 0xbf;
  return hadBom ? '\ufeff$text' : text;
}

String? _readLinux(File file, Arena arena) {
  final libc = DynamicLibrary.process();
  final openAt = libc.lookupFunction<
      Int32 Function(Int32, Pointer<Utf8>, Int32, VarArgs<(Uint32,)>),
      int Function(int, Pointer<Utf8>, int, int)>('openat');
  final close =
      libc.lookupFunction<Int32 Function(Int32), int Function(int)>('close');
  final arm = Abi.current() == Abi.linuxArm64 || Abi.current() == Abi.linuxArm;
  // O_PATH | O_CLOEXEC | O_NOFOLLOW. O_PATH never opens a device for I/O.
  final flags = 0x200000 | 0x80000 | (arm ? 0x8000 : 0x20000);
  final directory = arm ? 0x4000 : 0x10000;
  final parts = file.path.split('/').where((s) => s.isNotEmpty).toList();
  var fd = openAt(-1, '/'.toNativeUtf8(allocator: arena), flags | directory, 0);
  try {
    for (var i = 0; i < parts.length && fd >= 0; ++i) {
      final next = openAt(fd, parts[i].toNativeUtf8(allocator: arena),
          flags | (i + 1 < parts.length ? directory : 0), 0);
      close(fd);
      fd = next;
    }
    if (fd < 0) return null;
    final pinned = File('/proc/self/fd/$fd');
    if (pinned.statSync().mode & 0xf000 != 0x8000) return null; // S_ISREG
    return _readBounded(pinned);
  } finally {
    if (fd >= 0) close(fd);
  }
}

final _windowsDevice = RegExp(
    r'^(?:con|prn|aux|nul|conin\$|conout\$|(?:com|lpt)[1-9¹²³])(?:\.|$)',
    caseSensitive: false);

String? _readWindows(File file, Arena arena) {
  // Only local drive paths. Never open a UNC share, device namespace or ADS.
  final path = file.path.replaceAll('/', '\\');
  if (!RegExp(r'^[a-zA-Z]:\\').hasMatch(path)) return null;
  final parts = path.substring(3).split('\\');
  if (parts.any((s) =>
      s.isEmpty ||
      s.endsWith('.') ||
      s.endsWith(' ') ||
      s.contains(':') ||
      _windowsDevice.hasMatch(s))) {
    return null;
  }
  final kernel = DynamicLibrary.open('kernel32.dll');
  final driveType = kernel.lookupFunction<Uint32 Function(Pointer<Utf16>),
      int Function(Pointer<Utf16>)>('GetDriveTypeW');
  // Fixed, removable, optical or RAM disk. Reject mapped and unresolved
  // roots before CreateFileW can initiate SMB or WebDAV authentication.
  if (!const {
    2,
    3,
    5,
    6
  }.contains(driveType(path.substring(0, 3).toNativeUtf16(allocator: arena)))) {
    return null;
  }
  final open = kernel.lookupFunction<
      IntPtr Function(Pointer<Utf16>, Uint32, Uint32, Pointer<Void>, Uint32,
          Uint32, IntPtr),
      int Function(Pointer<Utf16>, int, int, Pointer<Void>, int, int,
          int)>('CreateFileW');
  final info = kernel.lookupFunction<
      Int32 Function(IntPtr, Int32, Pointer<Void>, Uint32),
      int Function(
          int, int, Pointer<Void>, int)>('GetFileInformationByHandleEx');
  final type =
      kernel.lookupFunction<Uint32 Function(IntPtr), int Function(int)>(
          'GetFileType');
  final close = kernel
      .lookupFunction<Int32 Function(IntPtr), int Function(int)>('CloseHandle');
  final attributes = arena<Uint32>(2); // FILE_ATTRIBUTE_TAG_INFO
  final handles = <int>[];
  try {
    var current = path.substring(0, 2);
    for (var i = 0; i < parts.length; ++i) {
      current += '\\${parts[i]}';
      // OPEN_EXISTING, OPEN_REPARSE_POINT | BACKUP_SEMANTICS, share-read
      // only. Keep every component pinned against rename or retargeting.
      final handle = open(current.toNativeUtf16(allocator: arena), 0x80, 1,
          nullptr, 3, 0x02200000, 0);
      if (handle == -1) return null;
      handles.add(handle);
      if (type(handle) != 1 ||
          info(handle, 9, attributes.cast(), 8) == 0 ||
          attributes.value & 0x440 != 0 ||
          (attributes.value & 0x10 != 0) != (i + 1 < parts.length)) {
        return null;
      }
    }
    return _readBounded(file);
  } finally {
    for (final handle in handles.reversed) {
      close(handle);
    }
  }
}
