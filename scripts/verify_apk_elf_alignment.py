#!/usr/bin/env python3
"""Check the load-segment alignment of every native shared library in an APK."""

import argparse
from pathlib import Path
import struct
import sys
from zipfile import BadZipFile, ZipFile

PAGE_SIZE = 16 * 1024
PT_LOAD = 1
PN_XNUM = 0xffff


def load_alignments(stream, size):
    ident = stream.read(16)
    if len(ident) != 16 or ident[:4] != b"\x7fELF" or ident[6] != 1:
        raise ValueError("invalid ELF identification")
    if ident[4] not in (1, 2) or ident[5] not in (1, 2):
        raise ValueError("unknown ELF class or byte order")
    wide = ident[4] == 2
    endian = "<" if ident[5] == 1 else ">"
    header = struct.Struct(endian + ("HHIQQQIHHHHHH" if wide else "HHIIIIIHHHHHH"))
    program = struct.Struct(endian + ("IIQQQQQQ" if wide else "IIIIIIII"))

    def read_at(offset, layout):
        if offset < 0 or offset + layout.size > size:
            raise ValueError("header lies outside the ELF file")
        stream.seek(offset)
        data = stream.read(layout.size)
        if len(data) != layout.size:
            raise ValueError("truncated ELF header")
        return layout.unpack(data)

    kind, _, version, _, offset, shoff, _, ehsize, stride, count, shsize, _, _ = read_at(16, header)
    if kind != 3 or version != 1 or ehsize != 16 + header.size:
        raise ValueError("invalid shared-object header")
    if count == PN_XNUM:
        section = struct.Struct(endian + ("IIQQQQIIQQ" if wide else "IIIIIIIIII"))
        if shoff < ehsize or shsize < section.size:
            raise ValueError("missing extended program-header count")
        count = read_at(shoff, section)[7]  # sh_info in section zero
    if offset < ehsize or stride < program.size or offset + count * stride > size:
        raise ValueError("invalid ELF program-header table")
    alignments = []
    for index in range(count):
        fields = read_at(offset + index * stride, program)
        if fields[0] != PT_LOAD:
            continue
        if wide:
            _, _, file_offset, address, _, filesz, memsz, align = fields
        else:
            _, file_offset, address, _, filesz, memsz, _, align = fields
        if align < PAGE_SIZE or align & (align - 1):
            raise ValueError(f"PT_LOAD[{index}] has invalid p_align {align} (minimum {PAGE_SIZE})")
        if filesz > memsz or file_offset + filesz > size or address % align != file_offset % align:
            raise ValueError(f"PT_LOAD[{index}] has invalid segment bounds or address alignment")
        alignments.append(align)
    if not alignments:
        raise ValueError("no PT_LOAD segments")
    return alignments


def verify_apk(apk):
    results = {}
    with ZipFile(apk) as archive:
        for info in archive.infolist():
            name = info.filename
            if not (name.startswith("lib/") and name.endswith(".so")):
                continue
            if name in results:
                raise ValueError(f"duplicate native library: {name}")
            try:
                with archive.open(info) as stream:
                    results[name] = load_alignments(stream, info.file_size)
            except ValueError as error:
                raise ValueError(f"{name}: {error}") from error
    if not results:
        raise ValueError("APK contains no native shared libraries")
    return results


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("apk", type=Path)
    args = parser.parse_args()
    try:
        results = verify_apk(args.apk)
    except (OSError, BadZipFile, EOFError, ValueError, RuntimeError) as error:
        print(f"ELF alignment check failed: {error}", file=sys.stderr)
        return 1
    for name, alignments in sorted(results.items()):
        print(f"{name}: {len(alignments)} PT_LOAD segments, minimum p_align={min(alignments)}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
