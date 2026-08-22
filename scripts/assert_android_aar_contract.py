#!/usr/bin/env python3
"""Fail-closed structural and native-code contract for NetPilot gomobile AARs."""

from __future__ import annotations

import argparse
import hashlib
from pathlib import Path, PurePosixPath
import stat
import struct
import sys
import zipfile


MAX_ARCHIVE_ENTRY_BYTES = 512 * 1024 * 1024
MAX_ARCHIVE_TOTAL_BYTES = 1024 * 1024 * 1024

ABI_ELF_CONTRACTS: dict[str, tuple[int, int]] = {
    "armeabi-v7a": (1, 40),
    "arm64-v8a": (2, 183),
    "x86": (1, 3),
    "x86_64": (2, 62),
}

REQUIRED_CLASSES = frozenset(
    {
        "go/Seq.class",
        "io/nekohasekai/mihomo/Mihomo.class",
        "io/nekohasekai/mihomo/Platform.class",
        "io/nekohasekai/mihomo/ConnectionOwner.class",
        "io/nekohasekai/netpilot/Netpilot.class",
    }
)

FORBIDDEN_CLASS_PREFIXES = (
    "io/nekohasekai/libbox/",
)

REQUIRED_CLASS_TOKENS: dict[str, frozenset[bytes]] = {
    "io/nekohasekai/mihomo/Mihomo.class": frozenset(
        {
            b"availablePort",
            b"connectProbePathsJSON",
            b"connectionsJSON",
            b"installRoutePlanSnapshotJSON",
            b"init",
            b"loadConfig",
            b"reloadConfig",
            b"shutdown",
            b"startTun",
            b"stopTun",
            b"trafficJSON",
            b"routePlanSnapshotStatusJSON",
            b"routeAuthorityOwnerJSON",
            b"scopedEnhancementExecutionStatusJSON",
            b"clearRoutePlanSnapshot",
            b"updateSystemDNS",
            b"validateConfig",
            b"(Ljava/lang/String;Ljava/lang/String;Lio/nekohasekai/mihomo/Platform;)V",
            b"(ILjava/lang/String;Ljava/lang/String;Ljava/lang/String;I)V",
            b"(Ljava/lang/String;)V",
            b"(Ljava/lang/String;Ljava/lang/String;II)Ljava/lang/String;",
            b"(Ljava/lang/String;)Ljava/lang/String;",
            b"()Ljava/lang/String;",
        }
    ),
    "io/nekohasekai/mihomo/Platform.class": frozenset(
        {
            b"protectSocket",
            b"(I)Z",
            b"resolveConnectionOwner",
            b"(ILjava/lang/String;ILjava/lang/String;I)Lio/nekohasekai/mihomo/ConnectionOwner;",
        }
    ),
    "io/nekohasekai/mihomo/ConnectionOwner.class": frozenset(
        {b"getUID", b"setUID", b"getPackageName", b"setPackageName"}
    ),
}


class AarContractError(ValueError):
    """Raised when an AAR cannot be trusted by the Android build."""


def _validate_zip_entry_names(
    archive: zipfile.ZipFile,
    *,
    archive_label: str,
) -> dict[str, zipfile.ZipInfo]:
    entries: dict[str, zipfile.ZipInfo] = {}
    total_size = 0
    for info in archive.infolist():
        name = info.filename
        if name in entries:
            raise AarContractError(f"{archive_label} contains duplicate entry: {name}")
        if not name or "\\" in name or name.startswith("/"):
            raise AarContractError(f"{archive_label} contains unsafe entry name: {name!r}")
        parts = name.rstrip("/").split("/")
        if any(part in {"", ".", ".."} for part in parts):
            raise AarContractError(f"{archive_label} contains unsafe entry name: {name!r}")
        if PurePosixPath(name).is_absolute():
            raise AarContractError(f"{archive_label} contains absolute entry name: {name!r}")
        unix_mode = (info.external_attr >> 16) & 0xFFFF
        if unix_mode and stat.S_ISLNK(unix_mode):
            raise AarContractError(f"{archive_label} contains symbolic-link entry: {name}")
        if info.flag_bits & 0x1:
            raise AarContractError(f"{archive_label} contains encrypted entry: {name}")
        if info.file_size < 0 or info.file_size > MAX_ARCHIVE_ENTRY_BYTES:
            raise AarContractError(
                f"{archive_label} entry has unsupported uncompressed size: {name}"
            )
        total_size += info.file_size
        if total_size > MAX_ARCHIVE_TOTAL_BYTES:
            raise AarContractError(
                f"{archive_label} exceeds the uncompressed-size safety limit"
            )
        entries[name] = info
    return entries


def _open_verified_zip(path: Path, *, archive_label: str) -> zipfile.ZipFile:
    try:
        archive = zipfile.ZipFile(path)
    except (OSError, zipfile.BadZipFile) as error:
        raise AarContractError(f"{archive_label} is not a readable ZIP archive: {error}") from error
    try:
        bad_entry = archive.testzip()
    except (OSError, RuntimeError, zipfile.BadZipFile, zipfile.LargeZipFile) as error:
        archive.close()
        raise AarContractError(f"{archive_label} ZIP integrity check failed: {error}") from error
    if bad_entry is not None:
        archive.close()
        raise AarContractError(f"{archive_label} has a corrupt entry: {bad_entry}")
    return archive


def _verify_class_jar(payload: bytes) -> None:
    from io import BytesIO

    try:
        archive = zipfile.ZipFile(BytesIO(payload))
    except zipfile.BadZipFile as error:
        raise AarContractError(f"classes.jar is not a readable ZIP archive: {error}") from error
    with archive:
        try:
            bad_entry = archive.testzip()
        except (OSError, RuntimeError, zipfile.BadZipFile, zipfile.LargeZipFile) as error:
            raise AarContractError(f"classes.jar ZIP integrity check failed: {error}") from error
        if bad_entry is not None:
            raise AarContractError(f"classes.jar has a corrupt entry: {bad_entry}")
        entries = _validate_zip_entry_names(archive, archive_label="classes.jar")
        forbidden = sorted(
            name
            for name in entries
            if any(name.startswith(prefix) for prefix in FORBIDDEN_CLASS_PREFIXES)
        )
        if forbidden:
            raise AarContractError(
                "classes.jar contains deferred sing-box/libbox mobile API: "
                + ", ".join(forbidden)
            )
        missing = sorted(REQUIRED_CLASSES.difference(entries))
        if missing:
            raise AarContractError(
                "classes.jar is missing required gomobile classes: " + ", ".join(missing)
            )
        for name in sorted(REQUIRED_CLASSES):
            class_payload = archive.read(entries[name])
            if len(class_payload) < 8 or class_payload[:4] != b"\xca\xfe\xba\xbe":
                raise AarContractError(f"classes.jar entry is not a valid Java class: {name}")
            missing_tokens = sorted(
                token.decode("ascii", errors="replace")
                for token in REQUIRED_CLASS_TOKENS.get(name, frozenset())
                if token not in class_payload
            )
            if missing_tokens:
                raise AarContractError(
                    f"classes.jar entry is missing required mobile API in {name}: "
                    + ", ".join(missing_tokens)
                )


def _verify_elf(header: bytes, *, abi: str, entry_size: int) -> None:
    expected_class, expected_machine = ABI_ELF_CONTRACTS[abi]
    if entry_size < 24 or len(header) < 24:
        raise AarContractError(f"libgojni.so for {abi} is shorter than an ELF identification header")
    if header[:4] != b"\x7fELF":
        raise AarContractError(f"libgojni.so for {abi} does not have ELF magic")
    if header[4] != expected_class:
        raise AarContractError(
            f"libgojni.so for {abi} has ELF class {header[4]}, expected {expected_class}"
        )
    if header[5] != 1:
        raise AarContractError(f"libgojni.so for {abi} is not little-endian ELF")
    if header[6] != 1:
        raise AarContractError(f"libgojni.so for {abi} has an unsupported ELF version")
    minimum_size = 52 if expected_class == 1 else 64
    if entry_size < minimum_size or len(header) < minimum_size:
        raise AarContractError(f"libgojni.so for {abi} is shorter than an ELF header")
    elf_type, machine, version = struct.unpack_from("<HHI", header, 16)
    if elf_type != 3:
        raise AarContractError(
            f"libgojni.so for {abi} has ELF type {elf_type}, expected shared object (3)"
        )
    if machine != expected_machine:
        raise AarContractError(
            f"libgojni.so for {abi} has e_machine {machine}, expected {expected_machine}"
        )
    if version != 1:
        raise AarContractError(f"libgojni.so for {abi} has invalid ELF header version")


def verify_android_aar(aar_path: Path, *, expected_abi: str) -> dict[str, str | int]:
    if expected_abi not in ABI_ELF_CONTRACTS:
        supported = ", ".join(sorted(ABI_ELF_CONTRACTS))
        raise AarContractError(
            f"unsupported expected ABI {expected_abi!r}; supported ABIs: {supported}"
        )
    if not aar_path.is_file():
        raise AarContractError(f"AAR does not exist or is not a regular file: {aar_path}")
    if aar_path.is_symlink():
        raise AarContractError(f"AAR must not be a symbolic link: {aar_path}")
    if aar_path.stat().st_size <= 0:
        raise AarContractError(f"AAR is empty: {aar_path}")

    archive = _open_verified_zip(aar_path, archive_label="AAR")
    with archive:
        entries = _validate_zip_entry_names(archive, archive_label="AAR")
        for required in ("AndroidManifest.xml", "classes.jar"):
            info = entries.get(required)
            if info is None or info.is_dir() or info.file_size <= 0:
                raise AarContractError(f"AAR is missing non-empty required entry: {required}")

        native_entries = {
            name
            for name, info in entries.items()
            if name.startswith("jni/") and not info.is_dir()
        }
        expected_native = f"jni/{expected_abi}/libgojni.so"
        if native_entries != {expected_native}:
            actual = ", ".join(sorted(native_entries)) or "none"
            raise AarContractError(
                f"AAR native entries must be exactly {expected_native}; found: {actual}"
            )
        libgojni_entries = {
            name for name, info in entries.items() if not info.is_dir() and name.endswith("/libgojni.so")
        }
        if libgojni_entries != {expected_native}:
            actual = ", ".join(sorted(libgojni_entries)) or "none"
            raise AarContractError(
                f"AAR must contain exactly one libgojni.so for {expected_abi}; found: {actual}"
            )

        _verify_class_jar(archive.read(entries["classes.jar"]))
        native_info = entries[expected_native]
        with archive.open(native_info) as native_file:
            _verify_elf(native_file.read(64), abi=expected_abi, entry_size=native_info.file_size)

    digest = hashlib.sha256()
    with aar_path.open("rb") as aar_file:
        for chunk in iter(lambda: aar_file.read(1024 * 1024), b""):
            digest.update(chunk)
    return {
        "abi": expected_abi,
        "aar_size_bytes": aar_path.stat().st_size,
        "aar_sha256": digest.hexdigest(),
        "native_entry": f"jni/{expected_abi}/libgojni.so",
    }


def parse_args(argv: list[str]) -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description="Verify one ABI-specific NetPilot gomobile AAR before Android compilation."
    )
    parser.add_argument("--aar", required=True, type=Path, help="AAR file to verify")
    parser.add_argument(
        "--expected-abi",
        required=True,
        choices=sorted(ABI_ELF_CONTRACTS),
        help="The only Android ABI permitted in the AAR",
    )
    return parser.parse_args(argv)


def main(argv: list[str] | None = None) -> int:
    args = parse_args(sys.argv[1:] if argv is None else argv)
    try:
        result = verify_android_aar(args.aar, expected_abi=args.expected_abi)
    except (AarContractError, OSError, zipfile.BadZipFile) as error:
        print(f"Android AAR contract failed: {error}", file=sys.stderr)
        return 1
    print("android_aar_contract=passed")
    print(f"aar={args.aar.resolve()}")
    for key in ("abi", "native_entry", "aar_size_bytes", "aar_sha256"):
        print(f"{key}={result[key]}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
