import io
import struct
import unittest
from zipfile import ZIP_DEFLATED, ZipFile

from scripts.verify_apk_elf_alignment import load_alignments, verify_apk


def elf(wide=True, endian="<", aligns=(65536, 16384), extended=False):
    ident = b"\x7fELF" + bytes((2 if wide else 1, 1 if endian == "<" else 2, 1)) + bytes(9)
    header = struct.Struct(endian + ("HHIQQQIHHHHHH" if wide else "HHIIIIIHHHHHH"))
    program = struct.Struct(endian + ("IIQQQQQQ" if wide else "IIIIIIII"))
    section = struct.Struct(endian + ("IIQQQQIIQQ" if wide else "IIIIIIIIII"))
    size = len(ident) + header.size
    offset = size + 128
    entries = []
    for align in aligns:
        fields = (1, 5, 0, 0, 0, size, size, align) if wide else (1, 0, 0, 0, size, size, 5, align)
        entries.append(program.pack(*fields))
    shoff = offset + len(entries) * program.size
    return (ident + header.pack(3, 183 if wide else 40, 1, 0, offset, shoff if extended else 0,
                                0, size, program.size, 65535 if extended else len(entries),
                                section.size if extended else 0, int(extended), 0)
            + bytes(128) + b"".join(entries)
            + (section.pack(0, 0, 0, 0, 0, 0, 0, len(entries), 0, 0) if extended else b""))


def apk(entries):
    stream = io.BytesIO()
    with ZipFile(stream, "w", compression=ZIP_DEFLATED) as archive:
        for name, body in entries.items():
            archive.writestr(name, body)
    stream.seek(0)
    return stream


class ElfAlignmentTest(unittest.TestCase):
    def test_reads_every_header_for_both_classes_and_byte_orders(self):
        for wide in (False, True):
            for endian in ("<", ">"):
                for extended in (False, True):
                    with self.subTest(wide=wide, endian=endian, extended=extended):
                        body = elf(wide, endian, extended=extended)
                        self.assertEqual(load_alignments(io.BytesIO(body), len(body)), [65536, 16384])

    def test_checks_later_segments_in_nested_libraries(self):
        for wide in (False, True):
            archive = apk({"lib/one/ok.so": elf(), "assets/text.so": b"text",
                           "lib/two/nested/bad.so": elf(wide, aligns=(16384, 4096))})
            with self.assertRaisesRegex(ValueError, r"nested/bad.so.*PT_LOAD\[1\].*4096"):
                verify_apk(archive)

    def test_rejects_malformed_and_empty_inputs(self):
        body = elf()
        for invalid in (b"", b"garbage", body[:40], body[:-1], elf(aligns=()),
                        elf(aligns=(24576,)), elf(extended=True)[:-20]):
            with self.assertRaises(ValueError):
                verify_apk(apk({"lib/abi/app.so": invalid}))
        with self.assertRaisesRegex(ValueError, "no native"):
            verify_apk(apk({"assets/app.so": body}))

    def test_checks_segment_bounds_and_skips_non_load_headers(self):
        body = bytearray(elf(aligns=(16384, 1)))
        second = 64 + 128 + 56
        struct.pack_into("<I", body, second, 2)
        self.assertEqual(load_alignments(io.BytesIO(body), len(body)), [16384])
        struct.pack_into("<Q", body, 64 + 128 + 32, len(body) + 1)
        with self.assertRaisesRegex(ValueError, "bounds"):
            load_alignments(io.BytesIO(body), len(body))
