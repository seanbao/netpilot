#!/usr/bin/env python3
"""Verify the signing and packaging contracts of a release APK."""

from __future__ import annotations

import argparse
from dataclasses import dataclass
import hashlib
import os
from pathlib import Path
import re
import shutil
import struct
import subprocess
import sys
from zipfile import BadZipFile, ZIP_DEFLATED, ZipFile

try:
    from scripts.assert_android_legal_assets import (
        AndroidLegalAssetVerificationError,
        verify_android_legal_assets,
        verify_android_native_notices,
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
    from assert_mihomo_geodata_apk import (  # type: ignore[no-redef]
        MihomoGeodataApkVerificationError,
        verify_mihomo_geodata_apk,
    )


CERT_DIGEST_PATTERN = re.compile(
    r"^Signer #(?P<signer>[1-9][0-9]*) certificate SHA-256 digest: (?P<digest>[0-9A-Fa-f:]+)$",
    re.MULTILINE,
)
CERT_DN_PATTERN = re.compile(
    r"^Signer #(?P<signer>[1-9][0-9]*) certificate DN: (?P<dn>.+)$",
    re.MULTILINE,
)
SIGNATURE_SCHEME_PATTERN = re.compile(
    r"^Verified using v(?P<version>[2-9]) scheme .*: true$",
    re.MULTILINE,
)
FLUTTER_VERSION_PATTERN = re.compile(
    r"^version:\s*(?P<name>[^+\s]+)\+(?P<code>[1-9][0-9]*)\s*$",
    re.MULTILINE,
)
DEX_INSTANCE_FIELDS_PATTERN = re.compile(
    r"^  Instance fields[ \t]+-\n(.*?)^  Direct methods[ \t]+-",
    re.MULTILINE | re.DOTALL,
)
DEX_MEMBER_NAME_PATTERN = re.compile(r"^      name[ \t]+: '([^']+)'$", re.MULTILINE)
ABI_ELF_CONTRACTS: dict[str, tuple[int, int]] = {
    "armeabi-v7a": (1, 40),
    "arm64-v8a": (2, 183),
    "x86_64": (2, 62),
}
FLUTTER_SPLIT_ABI_VERSION_CODES = {
    "armeabi-v7a": 1,
    "arm64-v8a": 2,
    "x86_64": 4,
}
SUPPORTED_ANDROID_ABIS = frozenset(ABI_ELF_CONTRACTS)
REQUIRED_NATIVE_LIBRARIES = {"libapp.so", "libflutter.so", "libgojni.so"}


class AndroidReleaseVerificationError(RuntimeError):
    """Raised when an APK is not a trusted release artifact."""


@dataclass(frozen=True)
class AndroidReleaseVerification:
    certificate_sha256: str
    certificate_dn: str
    apk_sha256: str
    apk_size_bytes: int
    debuggable: bool
    application_id: str
    version_name: str
    version_code: int
    abi: str


def normalize_sha256(value: str, label: str = "SHA-256") -> str:
    normalized = re.sub(r"[:\s]", "", value).lower()
    if re.fullmatch(r"[0-9a-f]{64}", normalized) is None:
        raise AndroidReleaseVerificationError(
            f"{label} must contain exactly 64 hexadecimal characters"
        )
    return normalized


def parse_apksigner_output(output: str, expected_certificate_sha256: str) -> tuple[str, str]:
    expected = normalize_sha256(expected_certificate_sha256, "expected certificate SHA-256")
    digests = {
        int(match.group("signer")): normalize_sha256(
            match.group("digest"), "signer certificate SHA-256"
        )
        for match in CERT_DIGEST_PATTERN.finditer(output)
    }
    dns = {
        int(match.group("signer")): match.group("dn").strip()
        for match in CERT_DN_PATTERN.finditer(output)
    }
    if set(digests) != {1} or set(dns) != {1}:
        raise AndroidReleaseVerificationError(
            f"expected exactly one APK signer, got digest signers={sorted(digests)} DN signers={sorted(dns)}"
        )
    actual = digests[1]
    if actual != expected:
        raise AndroidReleaseVerificationError(
            f"release certificate SHA-256 mismatch: got {actual}, expected {expected}"
        )
    certificate_dn = dns[1]
    if "android debug" in certificate_dn.lower():
        raise AndroidReleaseVerificationError(
            f"debug certificate is forbidden for release artifacts: {certificate_dn}"
        )
    if not SIGNATURE_SCHEME_PATTERN.search(output):
        raise AndroidReleaseVerificationError(
            "APK must verify with Android APK Signature Scheme v2 or newer"
        )
    return actual, certificate_dn


def find_android_build_tool(tool_name: str) -> Path:
    executable = shutil.which(tool_name)
    if executable:
        return Path(executable)
    sdk_root = os.environ.get("ANDROID_SDK_ROOT") or os.environ.get("ANDROID_HOME")
    if sdk_root:
        candidates = sorted(
            Path(sdk_root).glob(f"build-tools/*/{tool_name}"),
            key=lambda path: tuple(int(part) for part in re.findall(r"[0-9]+", path.parent.name)),
            reverse=True,
        )
        if candidates:
            return candidates[0]
    raise AndroidReleaseVerificationError(
        f"{tool_name} is unavailable; install Android SDK build-tools or configure ANDROID_SDK_ROOT"
    )


def find_apksigner() -> Path:
    return find_android_build_tool("apksigner")


def find_apkanalyzer() -> Path:
    executable = shutil.which("apkanalyzer")
    if executable:
        return Path(executable)
    sdk_root = os.environ.get("ANDROID_SDK_ROOT") or os.environ.get("ANDROID_HOME")
    if sdk_root:
        candidates = sorted(
            Path(sdk_root).glob("cmdline-tools/*/bin/apkanalyzer"),
            reverse=True,
        )
        if candidates:
            return candidates[0]
    raise AndroidReleaseVerificationError(
        "apkanalyzer is unavailable; install Android SDK command-line tools or configure ANDROID_SDK_ROOT"
    )


def verify_not_debuggable(apk_path: Path, apkanalyzer: Path) -> None:
    value = run_apkanalyzer(apkanalyzer, apk_path, "manifest", "debuggable").lower()
    if value == "true":
        raise AndroidReleaseVerificationError("release APK must not be debuggable")
    if value != "false":
        raise AndroidReleaseVerificationError(
            f"apkanalyzer returned an unexpected debuggable value: {value!r}"
        )


def run_apkanalyzer(apkanalyzer: Path, apk_path: Path, *arguments: str) -> str:
    completed = subprocess.run(
        [str(apkanalyzer), *arguments, str(apk_path)],
        check=False,
        capture_output=True,
        text=True,
    )
    output = (completed.stdout + completed.stderr).strip()
    if completed.returncode != 0:
        raise AndroidReleaseVerificationError(
            f"apkanalyzer {' '.join(arguments)} failed with exit code "
            f"{completed.returncode}: {output}"
        )
    return output


def verify_control_v1_protobuf_fields(apk_path: Path, dexdump: Path | None = None) -> None:
    dexdump = dexdump or find_android_build_tool("dexdump")
    result = subprocess.run(
        [str(dexdump), str(apk_path)],
        check=False,
        capture_output=True,
        encoding="utf-8",
        errors="replace",
    )
    if result.returncode != 0:
        raise AndroidReleaseVerificationError(
            f"dexdump failed with exit code {result.returncode}: {result.stderr.strip()}"
        )
    assert_control_v1_protobuf_fields(result.stdout)


def assert_control_v1_protobuf_fields(dexdump_output: str) -> None:
    # Protobuf Lite reads these instance fields by name even when R8 renames their classes.
    fields_by_class = [
        set(DEX_MEMBER_NAME_PATTERN.findall(block))
        for block in DEX_INSTANCE_FIELDS_PATTERN.findall(dexdump_output)
    ]
    common_fields = {"protocolVersion_", "schemaFingerprint_", "requestId_"}
    envelopes = {
        "RequestEnvelope": common_fields | {"requestCase_", "request_"},
        "ResponseEnvelope": common_fields | {"responseCase_", "response_"},
    }
    missing = [
        envelope
        for envelope, required in envelopes.items()
        if not any(required <= fields for fields in fields_by_class)
    ]
    if missing:
        raise AndroidReleaseVerificationError(
            f"release APK DEX is missing Protobuf Lite fields for {', '.join(missing)}"
        )


def expected_flutter_version(pubspec: Path) -> tuple[str, int]:
    try:
        content = pubspec.read_text(encoding="utf-8")
    except OSError as error:
        raise AndroidReleaseVerificationError(
            f"could not read Flutter version contract: {pubspec}: {error}"
        ) from error
    match = FLUTTER_VERSION_PATTERN.search(content)
    if match is None:
        raise AndroidReleaseVerificationError(
            f"Flutter pubspec must define version as NAME+POSITIVE_CODE: {pubspec}"
        )
    return match.group("name"), int(match.group("code"))


def flutter_split_version_code(base_version_code: int, abi: str) -> int:
    try:
        abi_version_code = FLUTTER_SPLIT_ABI_VERSION_CODES[abi]
    except KeyError as error:
        raise AndroidReleaseVerificationError(
            f"Flutter split-per-ABI versioning does not support ABI: {abi}"
        ) from error
    split_version_code = abi_version_code * 1000 + base_version_code
    if split_version_code > 2_100_000_000:
        raise AndroidReleaseVerificationError(
            "Flutter split-per-ABI version code exceeds the Android maximum: "
            f"{split_version_code}"
        )
    return split_version_code


def read_release_manifest_identity(apk_path: Path, apkanalyzer: Path) -> tuple[str, str, int]:
    verify_not_debuggable(apk_path, apkanalyzer)
    application_id = run_apkanalyzer(
        apkanalyzer, apk_path, "manifest", "application-id"
    )
    version_name = run_apkanalyzer(
        apkanalyzer, apk_path, "manifest", "version-name"
    )
    version_code_text = run_apkanalyzer(
        apkanalyzer, apk_path, "manifest", "version-code"
    )
    try:
        version_code = int(version_code_text)
    except ValueError as error:
        raise AndroidReleaseVerificationError(
            f"release APK has an invalid version code: {version_code_text!r}"
        ) from error
    return application_id, version_name, version_code


def verify_manifest_contract(
    apk_path: Path,
    apkanalyzer: Path,
    expected_application_id: str,
    expected_version_name: str,
    expected_version_code: int,
) -> tuple[str, str, int]:
    application_id, version_name, version_code = read_release_manifest_identity(apk_path, apkanalyzer)
    if application_id != expected_application_id:
        raise AndroidReleaseVerificationError(
            f"release application ID mismatch: got {application_id!r}, "
            f"expected {expected_application_id!r}"
        )
    if version_name != expected_version_name or version_code != expected_version_code:
        raise AndroidReleaseVerificationError(
            f"release version mismatch: got {version_name}+{version_code}, "
            f"expected {expected_version_name}+{expected_version_code}"
        )
    return application_id, version_name, version_code


def verify_native_library_elf(
    header: bytes,
    *,
    abi: str,
    entry_size: int,
    entry_name: str,
) -> None:
    expected_class, expected_machine = ABI_ELF_CONTRACTS[abi]
    if entry_size < 24 or len(header) < 24:
        raise AndroidReleaseVerificationError(
            f"release APK native library is shorter than an ELF identification header: {entry_name}"
        )
    if header[:4] != b"\x7fELF":
        raise AndroidReleaseVerificationError(
            f"release APK native library does not have ELF magic: {entry_name}"
        )
    if header[4] != expected_class:
        raise AndroidReleaseVerificationError(
            f"release APK native library has ELF class {header[4]}, "
            f"expected {expected_class}: {entry_name}"
        )
    if header[5] != 1:
        raise AndroidReleaseVerificationError(
            f"release APK native library is not little-endian ELF: {entry_name}"
        )
    if header[6] != 1:
        raise AndroidReleaseVerificationError(
            f"release APK native library has an unsupported ELF identification version: {entry_name}"
        )
    minimum_size = 52 if expected_class == 1 else 64
    if entry_size < minimum_size or len(header) < minimum_size:
        raise AndroidReleaseVerificationError(
            f"release APK native library is shorter than an ELF header: {entry_name}"
        )
    elf_type, machine, version = struct.unpack_from("<HHI", header, 16)
    if elf_type != 3:
        raise AndroidReleaseVerificationError(
            f"release APK native library is not a shared object; "
            f"ELF type is {elf_type}, expected 3: {entry_name}"
        )
    if machine != expected_machine:
        raise AndroidReleaseVerificationError(
            f"release APK native library has e_machine {machine}, "
            f"expected {expected_machine}: {entry_name}"
        )
    if version != 1:
        raise AndroidReleaseVerificationError(
            f"release APK native library has invalid ELF header version: {entry_name}"
        )


def verify_native_libraries(
    apk_path: Path,
    expected_abi: str | None,
    *,
    required_libraries: set[str] | frozenset[str] | None = None,
    require_compressed: bool = False,
) -> str:
    required = REQUIRED_NATIVE_LIBRARIES if required_libraries is None else required_libraries
    try:
        with ZipFile(apk_path) as archive:
            entries = archive.infolist()
            names = [entry.filename for entry in entries]
            if len(names) != len(set(names)):
                raise AndroidReleaseVerificationError(
                    "release APK contains duplicate ZIP entries"
                )
            abis = {
                parts[1]
                for name in names
                if len(parts := name.split("/")) == 3
                and parts[0] == "lib"
                and parts[1]
                and parts[2]
            }
            if len(abis) != 1:
                raise AndroidReleaseVerificationError(
                    f"release APK must contain exactly one ABI directory, got {sorted(abis)}"
                )
            abi = next(iter(abis))
            if abi not in SUPPORTED_ANDROID_ABIS:
                raise AndroidReleaseVerificationError(
                    f"release APK contains unsupported ABI: {abi}"
                )
            if expected_abi and abi != expected_abi:
                raise AndroidReleaseVerificationError(
                    f"release ABI mismatch: got {abi}, expected {expected_abi}"
                )
            missing = {
                library
                for library in required
                if f"lib/{abi}/{library}" not in names
            }
            if missing:
                raise AndroidReleaseVerificationError(
                    f"release APK is missing required {abi} native libraries: {sorted(missing)}"
                )
            native_entries = sorted(
                [
                    entry
                    for entry in entries
                    if entry.filename.startswith(f"lib/{abi}/")
                    and entry.filename.endswith(".so")
                    and not entry.is_dir()
                ],
                key=lambda entry: entry.filename,
            )
            for entry in native_entries:
                if require_compressed and entry.compress_type != ZIP_DEFLATED:
                    raise AndroidReleaseVerificationError(
                        f"expected compressed native library: {entry.filename}"
                    )
                with archive.open(entry) as native_file:
                    header = native_file.read(64)
                verify_native_library_elf(
                    header,
                    abi=abi,
                    entry_size=entry.file_size,
                    entry_name=entry.filename,
                )
            return abi
    except AndroidReleaseVerificationError:
        raise
    except (BadZipFile, OSError, RuntimeError) as error:
        raise AndroidReleaseVerificationError(
            f"release APK is not a readable ZIP archive: {error}"
        ) from error


def sha256_file(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as handle:
        for chunk in iter(lambda: handle.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def verify_apk_release_signer(
    apk_path: Path, expected_certificate_sha256: str, apksigner: Path | None = None
) -> tuple[str, str]:
    if not apk_path.is_file():
        raise AndroidReleaseVerificationError(f"release APK does not exist: {apk_path}")
    if not expected_certificate_sha256.strip():
        raise AndroidReleaseVerificationError(
            "expected release certificate is required via --expected-cert-sha256 or NETPILOT_ANDROID_CERT_SHA256"
        )
    apksigner = apksigner or find_apksigner()
    completed = subprocess.run(
        [str(apksigner), "verify", "--verbose", "--print-certs", str(apk_path)],
        check=False,
        capture_output=True,
        text=True,
    )
    output = completed.stdout + completed.stderr
    if completed.returncode != 0:
        raise AndroidReleaseVerificationError(
            f"apksigner rejected release APK with exit code {completed.returncode}: {output.strip()}"
        )
    return parse_apksigner_output(output, expected_certificate_sha256)


def verify_android_release(
    apk_path: Path,
    expected_certificate_sha256: str,
    apksigner: Path | None = None,
    apkanalyzer: Path | None = None,
    expected_application_id: str = "app.netpilot.android",
    expected_version_name: str | None = None,
    expected_version_code: int | None = None,
    expected_abi: str | None = None,
    flutter_split_per_abi: bool = False,
    require_compressed_native: bool = False,
) -> AndroidReleaseVerification:
    if not apk_path.is_file():
        raise AndroidReleaseVerificationError(f"release APK does not exist: {apk_path}")
    apk_sha256 = sha256_file(apk_path)
    certificate_sha256, certificate_dn = verify_apk_release_signer(
        apk_path, expected_certificate_sha256, apksigner
    )
    abi = verify_native_libraries(
        apk_path, expected_abi, require_compressed=require_compressed_native
    )
    if expected_version_name is None or expected_version_code is None:
        pubspec_name, pubspec_code = expected_flutter_version(
            Path(__file__).resolve().parents[1] / "ui" / "flutter" / "pubspec.yaml"
        )
        expected_version_name = expected_version_name or pubspec_name
        expected_version_code = expected_version_code or pubspec_code
    if flutter_split_per_abi:
        expected_version_code = flutter_split_version_code(expected_version_code, abi)
    analyzer = apkanalyzer or find_apkanalyzer()
    application_id, version_name, version_code = verify_manifest_contract(
        apk_path,
        analyzer,
        expected_application_id,
        expected_version_name,
        expected_version_code,
    )
    if sha256_file(apk_path) != apk_sha256:
        raise AndroidReleaseVerificationError("release APK changed during verification")
    return AndroidReleaseVerification(
        certificate_sha256=certificate_sha256,
        certificate_dn=certificate_dn,
        apk_sha256=apk_sha256,
        apk_size_bytes=apk_path.stat().st_size,
        debuggable=False,
        application_id=application_id,
        version_name=version_name,
        version_code=version_code,
        abi=abi,
    )


def check_arm64_upgrade_version(pubspec: Path, previous_version_code: int) -> tuple[str, int]:
    """Validate the same split version that Flutter will put in both ARM64 APKs."""
    if not 1 <= previous_version_code <= 2_100_000_000:
        raise AndroidReleaseVerificationError("invalid previous ARM64 version code")
    name, base = expected_flutter_version(pubspec)
    candidate = flutter_split_version_code(base, "arm64-v8a")
    if candidate <= previous_version_code:
        raise AndroidReleaseVerificationError(
            f"ARM64 versionCode {candidate} must exceed {previous_version_code}. "
            "Increase the build number in ui/flutter/pubspec.yaml."
        )
    return name, candidate


def main() -> int:
    parser = argparse.ArgumentParser()
    action = parser.add_mutually_exclusive_group(required=True)
    action.add_argument("--apk", type=Path)
    action.add_argument("--check-arm64-after", type=int, metavar="PREVIOUS_VERSION_CODE",
                        help="Check the next split ARM64 version before signing.")
    parser.add_argument(
        "--expected-cert-sha256",
        default=os.environ.get("NETPILOT_ANDROID_CERT_SHA256", ""),
    )
    parser.add_argument("--expected-application-id", default="app.netpilot.android")
    parser.add_argument("--expected-abi", choices=sorted(SUPPORTED_ANDROID_ABIS))
    parser.add_argument("--require-compressed-native", action="store_true")
    parser.add_argument(
        "--expected-build-number",
        type=int,
        help="Flutter --build-number before any split ABI offset. Defaults to pubspec.yaml.",
    )
    parser.add_argument(
        "--flutter-split-per-abi",
        action="store_true",
        help="Expect Flutter's ABI-specific versionCode override for a split APK.",
    )
    args = parser.parse_args()
    if args.expected_build_number is not None and not 1 <= args.expected_build_number <= 2_100_000_000:
        parser.error("--expected-build-number must be a positive Android version code")
    try:
        if args.check_arm64_after is not None:
            if args.expected_build_number is not None:
                parser.error("preflight uses only the version defined in pubspec.yaml")
            name, code = check_arm64_upgrade_version(
                Path(__file__).resolve().parents[1] / "ui/flutter/pubspec.yaml",
                args.check_arm64_after,
            )
            print(f"android_arm64_release_version={name}")
            print(f"android_arm64_release_version_code={code}")
            return 0
        result = verify_android_release(
            args.apk,
            args.expected_cert_sha256,
            expected_application_id=args.expected_application_id,
            expected_version_code=args.expected_build_number,
            require_compressed_native=args.require_compressed_native,
            expected_abi=args.expected_abi,
            flutter_split_per_abi=args.flutter_split_per_abi,
        )
        verify_control_v1_protobuf_fields(args.apk)
        verify_mihomo_geodata_apk(args.apk)
        verify_android_legal_assets(args.apk)
        verify_android_native_notices(args.apk, result.abi)
        if sha256_file(args.apk) != result.apk_sha256:
            raise AndroidReleaseVerificationError("release APK changed during asset verification")
    except (
        AndroidReleaseVerificationError,
        AndroidLegalAssetVerificationError,
        MihomoGeodataApkVerificationError,
        OSError,
    ) as error:
        print(f"android release contract: {error}", file=sys.stderr)
        return 1
    print("android_release_contract=passed")
    print(f"android_release_apk={args.apk}")
    print(f"android_release_apk_size_bytes={result.apk_size_bytes}")
    print(f"android_release_apk_sha256={result.apk_sha256}")
    print(f"android_release_certificate_sha256={result.certificate_sha256}")
    print(f"android_release_certificate_dn={result.certificate_dn}")
    print(f"android_release_debuggable={str(result.debuggable).lower()}")
    print(f"android_release_application_id={result.application_id}")
    print(f"android_release_version={result.version_name}+{result.version_code}")
    print(f"android_release_abi={result.abi}")
    print("android_release_control_v1_protobuf_fields=verified")
    print("android_release_mihomo_geodata=verified")
    print("android_release_legal_assets=verified")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
