#!/usr/bin/env python3
"""Fail unless an APK is a signed, debuggable, single-ABI artifact."""

from __future__ import annotations

import argparse
from dataclasses import dataclass
from pathlib import Path
import struct
import subprocess
import sys
from zipfile import BadZipFile, ZipFile

try:
    from scripts.assert_android_legal_assets import (
        AndroidLegalAssetVerificationError,
        verify_android_legal_assets,
        verify_android_native_notices,
    )
    from scripts.assert_android_release import (
        AndroidReleaseVerificationError,
        SUPPORTED_ANDROID_ABIS,
        find_apkanalyzer,
        find_apksigner,
        run_apkanalyzer,
        sha256_file,
        verify_native_libraries,
    )
    from scripts.assert_mihomo_geodata_apk import (
        MihomoGeodataApkVerificationError,
        verify_mihomo_geodata_apk,
    )
except ModuleNotFoundError:  # Direct execution adds scripts/, not the repository root.
    from assert_android_legal_assets import (  # type: ignore[no-redef]
        AndroidLegalAssetVerificationError,
        verify_android_legal_assets,
        verify_android_native_notices,
    )
    from assert_android_release import (  # type: ignore[no-redef]
        AndroidReleaseVerificationError,
        SUPPORTED_ANDROID_ABIS,
        find_apkanalyzer,
        find_apksigner,
        run_apkanalyzer,
        sha256_file,
        verify_native_libraries,
    )
    from assert_mihomo_geodata_apk import (  # type: ignore[no-redef]
        MihomoGeodataApkVerificationError,
        verify_mihomo_geodata_apk,
    )


EXPECTED_MIN_SDK = 24
MAX_UNREFERENCED_ZIP_BYTES = 1024 * 1024
ZIP_LOCAL_FILE_HEADER = struct.Struct("<IHHHHHIIIHH")
ZIP_LOCAL_FILE_HEADER_SIGNATURE = 0x04034B50
# Flutter debug APKs execute the application kernel through the engine/JIT and
# therefore do not contain the release/profile-only AOT libapp.so.  The engine
# and NetPilot Go bridge are the two runtime libraries the debug device gate
# must bind to the explicitly selected ABI.
REQUIRED_DEBUG_NATIVE_LIBRARIES = frozenset({"libflutter.so", "libgojni.so"})


class AndroidDebugApkVerificationError(RuntimeError):
    """Raised when an APK cannot prove the requested debug artifact contract."""


@dataclass(frozen=True)
class AndroidDebugApkVerification:
    apk_sha256: str
    apk_size_bytes: int
    application_id: str
    abi: str
    min_sdk: int
    signed: bool
    unreferenced_zip_bytes: int
    matching_apk: Path | None


def verify_apk_signature(apksigner: Path, apk_path: Path) -> None:
    completed = subprocess.run(
        [str(apksigner), "verify", "--verbose", "--print-certs", str(apk_path)],
        check=False,
        capture_output=True,
        text=True,
    )
    if completed.returncode != 0:
        output = (completed.stdout + completed.stderr).strip()
        raise AndroidDebugApkVerificationError(
            "debug APK signature verification failed with exit code "
            f"{completed.returncode}: {output}"
        )


def measure_unreferenced_zip_bytes(apk_path: Path) -> int:
    """Return bytes outside referenced ZIP entries and the central directory."""

    try:
        with apk_path.open("rb") as apk_file, ZipFile(apk_path) as archive:
            entries = sorted(archive.infolist(), key=lambda entry: entry.header_offset)
            previous_entry_end = 0
            unreferenced_bytes = 0
            for entry in entries:
                if entry.header_offset < previous_entry_end:
                    raise AndroidDebugApkVerificationError(
                        "debug APK ZIP entries overlap"
                    )
                unreferenced_bytes += entry.header_offset - previous_entry_end
                apk_file.seek(entry.header_offset)
                header = apk_file.read(ZIP_LOCAL_FILE_HEADER.size)
                if len(header) != ZIP_LOCAL_FILE_HEADER.size:
                    raise AndroidDebugApkVerificationError(
                        f"debug APK has a truncated local header for {entry.filename!r}"
                    )
                (
                    signature,
                    _version,
                    _flags,
                    _compression,
                    _modified_time,
                    _modified_date,
                    _crc,
                    _compressed_size,
                    _uncompressed_size,
                    filename_length,
                    extra_length,
                ) = ZIP_LOCAL_FILE_HEADER.unpack(header)
                if signature != ZIP_LOCAL_FILE_HEADER_SIGNATURE:
                    raise AndroidDebugApkVerificationError(
                        f"debug APK has an invalid local header for {entry.filename!r}"
                    )
                previous_entry_end = (
                    entry.header_offset
                    + ZIP_LOCAL_FILE_HEADER.size
                    + filename_length
                    + extra_length
                    + entry.compress_size
                )

            if archive.start_dir < previous_entry_end:
                raise AndroidDebugApkVerificationError(
                    "debug APK central directory overlaps a ZIP entry"
                )
            unreferenced_bytes += archive.start_dir - previous_entry_end
            return unreferenced_bytes
    except (BadZipFile, OSError, struct.error) as error:
        raise AndroidDebugApkVerificationError(
            f"cannot inspect debug APK ZIP layout: {error}"
        ) from error


def verify_android_debug_apk(
    apk_path: Path,
    *,
    expected_abi: str,
    apkanalyzer: Path | None = None,
    apksigner: Path | None = None,
    expected_application_id: str = "app.netpilot.android",
    expected_min_sdk: int = EXPECTED_MIN_SDK,
    matching_apk_path: Path | None = None,
) -> AndroidDebugApkVerification:
    if expected_abi not in SUPPORTED_ANDROID_ABIS:
        raise AndroidDebugApkVerificationError(
            f"unsupported expected debug APK ABI: {expected_abi}"
        )
    if not apk_path.is_file():
        raise AndroidDebugApkVerificationError(f"debug APK does not exist: {apk_path}")

    apk_sha256 = sha256_file(apk_path)
    analyzer = apkanalyzer or find_apkanalyzer()
    debuggable = run_apkanalyzer(analyzer, apk_path, "manifest", "debuggable").lower()
    if debuggable != "true":
        raise AndroidDebugApkVerificationError(
            "debug APK must declare android:debuggable=true; "
            f"got {debuggable!r}"
        )
    application_id = run_apkanalyzer(
        analyzer,
        apk_path,
        "manifest",
        "application-id",
    )
    if application_id != expected_application_id:
        raise AndroidDebugApkVerificationError(
            f"debug application ID mismatch: got {application_id!r}, "
            f"expected {expected_application_id!r}"
        )
    min_sdk_text = run_apkanalyzer(analyzer, apk_path, "manifest", "min-sdk")
    try:
        min_sdk = int(min_sdk_text)
    except ValueError as error:
        raise AndroidDebugApkVerificationError(
            f"debug APK has an invalid min SDK: {min_sdk_text!r}"
        ) from error
    if min_sdk != expected_min_sdk:
        raise AndroidDebugApkVerificationError(
            f"debug APK min SDK mismatch: got {min_sdk}, expected {expected_min_sdk}"
        )
    try:
        abi = verify_native_libraries(
            apk_path,
            expected_abi,
            required_libraries=REQUIRED_DEBUG_NATIVE_LIBRARIES,
        )
    except AndroidReleaseVerificationError as error:
        raise AndroidDebugApkVerificationError(
            str(error)
            .replace("release APK", "debug APK")
            .replace("release ABI", "debug ABI")
        ) from error
    unreferenced_zip_bytes = measure_unreferenced_zip_bytes(apk_path)
    if unreferenced_zip_bytes > MAX_UNREFERENCED_ZIP_BYTES:
        raise AndroidDebugApkVerificationError(
            "debug APK contains "
            f"{unreferenced_zip_bytes} unreferenced ZIP bytes; maximum allowed is "
            f"{MAX_UNREFERENCED_ZIP_BYTES}"
        )
    signer = apksigner or find_apksigner()
    verify_apk_signature(signer, apk_path)

    if matching_apk_path is not None:
        if not matching_apk_path.is_file():
            raise AndroidDebugApkVerificationError(
                f"matching Gradle install APK does not exist: {matching_apk_path}"
            )
        try:
            matching_is_primary = apk_path.samefile(matching_apk_path)
        except OSError as error:
            raise AndroidDebugApkVerificationError(
                "cannot prove that the Flutter APK and Gradle install APK are "
                f"distinct files: {apk_path}, {matching_apk_path}: {error}"
            ) from error
        if matching_is_primary:
            raise AndroidDebugApkVerificationError(
                "Flutter APK and Gradle install APK must be distinct files: "
                f"{apk_path}, {matching_apk_path}"
            )
        matching_sha256 = sha256_file(matching_apk_path)
        if matching_sha256 != apk_sha256:
            raise AndroidDebugApkVerificationError(
                "Flutter APK and Gradle install APK differ: "
                f"{apk_path}={apk_sha256}, {matching_apk_path}={matching_sha256}"
            )

    if sha256_file(apk_path) != apk_sha256:
        raise AndroidDebugApkVerificationError("debug APK changed during verification")
    return AndroidDebugApkVerification(
        apk_sha256=apk_sha256,
        apk_size_bytes=apk_path.stat().st_size,
        application_id=application_id,
        abi=abi,
        min_sdk=min_sdk,
        signed=True,
        unreferenced_zip_bytes=unreferenced_zip_bytes,
        matching_apk=matching_apk_path,
    )


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--apk", type=Path, required=True)
    parser.add_argument(
        "--expected-abi",
        choices=sorted(SUPPORTED_ANDROID_ABIS),
        required=True,
    )
    parser.add_argument("--expected-application-id", default="app.netpilot.android")
    parser.add_argument("--expected-min-sdk", type=int, default=EXPECTED_MIN_SDK)
    parser.add_argument("--matching-apk", type=Path)
    args = parser.parse_args()
    try:
        result = verify_android_debug_apk(
            args.apk,
            expected_abi=args.expected_abi,
            expected_application_id=args.expected_application_id,
            expected_min_sdk=args.expected_min_sdk,
            matching_apk_path=args.matching_apk,
        )
        verify_mihomo_geodata_apk(args.apk)
        verify_android_legal_assets(args.apk)
        verify_android_native_notices(args.apk, result.abi)
        if sha256_file(args.apk) != result.apk_sha256:
            raise AndroidDebugApkVerificationError("debug APK changed during asset verification")
        if args.matching_apk and sha256_file(args.matching_apk) != result.apk_sha256:
            raise AndroidDebugApkVerificationError("matching APK changed during asset verification")
    except (
        AndroidDebugApkVerificationError,
        AndroidLegalAssetVerificationError,
        AndroidReleaseVerificationError,
        MihomoGeodataApkVerificationError,
        OSError,
    ) as error:
        print(f"android debug contract: {error}", file=sys.stderr)
        return 1

    print("android_debug_contract=passed")
    print(f"android_debug_apk={args.apk}")
    print(f"android_debug_apk_size_bytes={result.apk_size_bytes}")
    print(f"android_debug_apk_sha256={result.apk_sha256}")
    print(f"android_debug_application_id={result.application_id}")
    print(f"android_debug_abi={result.abi}")
    print(f"android_debug_min_sdk={result.min_sdk}")
    print(f"android_debug_signed={str(result.signed).lower()}")
    print(
        "android_debug_unreferenced_zip_bytes="
        f"{result.unreferenced_zip_bytes}"
    )
    print("android_debug_mihomo_geodata=verified")
    print("android_debug_legal_assets=verified")
    if result.matching_apk is not None:
        print(f"android_debug_matching_apk={result.matching_apk}")
        print(f"android_debug_matching_apk_sha256={result.apk_sha256}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
