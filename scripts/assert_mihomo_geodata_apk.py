#!/usr/bin/env python3
"""Verify that an APK carries the checksum-pinned Mihomo GEO databases."""

from __future__ import annotations

import argparse
import hashlib
from pathlib import Path
import re
import sys
from zipfile import BadZipFile, ZipFile


ROOT = Path(__file__).resolve().parents[1]
DEFAULT_LOCK = (
    ROOT
    / "ui/flutter/android/app/src/main/assets/mihomo/geodata-lock.properties"
)
REQUIRED_ARTIFACTS = frozenset({"GeoSite.dat", "GeoIP.dat", "geoip.metadb"})
SHA256_PATTERN = re.compile(r"[0-9a-f]{64}")


class MihomoGeodataApkVerificationError(RuntimeError):
    """Raised when an APK cannot prove the offline GEO-data contract."""


def _load_properties(path: Path) -> tuple[bytes, dict[str, str]]:
    try:
        payload = path.read_bytes()
        text = payload.decode("utf-8")
    except (OSError, UnicodeDecodeError) as error:
        raise MihomoGeodataApkVerificationError(
            f"cannot read Mihomo geodata lock {path}: {error}"
        ) from error
    properties: dict[str, str] = {}
    for raw_line in text.splitlines():
        line = raw_line.strip()
        if not line or line.startswith("#"):
            continue
        if "=" not in line:
            raise MihomoGeodataApkVerificationError(
                f"invalid Mihomo geodata lock line: {raw_line!r}"
            )
        key, value = line.split("=", 1)
        key = key.strip()
        if not key or key in properties:
            raise MihomoGeodataApkVerificationError(
                f"invalid or duplicate Mihomo geodata lock key: {key!r}"
            )
        properties[key] = value.strip()
    return payload, properties


def _expected_contract(lock_path: Path) -> tuple[bytes, dict[str, tuple[int, str]]]:
    lock_payload, properties = _load_properties(lock_path)
    if properties.get("format") != "1":
        raise MihomoGeodataApkVerificationError(
            "unsupported Mihomo geodata lock format"
        )
    artifacts = {
        name.strip()
        for name in properties.get("artifacts", "").split(",")
        if name.strip()
    }
    if artifacts != REQUIRED_ARTIFACTS:
        raise MihomoGeodataApkVerificationError(
            "Mihomo geodata lock must contain exactly "
            f"{sorted(REQUIRED_ARTIFACTS)}, got {sorted(artifacts)}"
        )
    expected: dict[str, tuple[int, str]] = {}
    for name in sorted(artifacts):
        try:
            size = int(properties[f"{name}.size"])
            digest = properties[f"{name}.sha256"].lower()
        except (KeyError, ValueError) as error:
            raise MihomoGeodataApkVerificationError(
                f"invalid Mihomo geodata lock metadata for {name}"
            ) from error
        if size <= 0 or SHA256_PATTERN.fullmatch(digest) is None:
            raise MihomoGeodataApkVerificationError(
                f"invalid Mihomo geodata size or SHA-256 for {name}"
            )
        expected[name] = (size, digest)
    try:
        license_size = int(properties["license_size"])
        license_digest = properties["license_sha256"].lower()
    except (KeyError, ValueError) as error:
        raise MihomoGeodataApkVerificationError(
            "invalid Mihomo geodata license metadata"
        ) from error
    if license_size <= 0 or SHA256_PATTERN.fullmatch(license_digest) is None:
        raise MihomoGeodataApkVerificationError(
            "invalid Mihomo geodata license size or SHA-256"
        )
    expected["meta-rules-dat-LICENSE.txt"] = (license_size, license_digest)
    return lock_payload, expected


def verify_mihomo_geodata_apk(
    apk_path: Path,
    lock_path: Path = DEFAULT_LOCK,
) -> None:
    if not apk_path.is_file():
        raise MihomoGeodataApkVerificationError(f"APK does not exist: {apk_path}")
    lock_payload, expected = _expected_contract(lock_path)
    try:
        with ZipFile(apk_path) as archive:
            names = [entry.filename for entry in archive.infolist()]
            lower_names = {name.lower() for name in names}
            if "assets/mihomo/country.mmdb" in lower_names:
                raise MihomoGeodataApkVerificationError(
                    "APK contains retired Country.mmdb instead of full geoip.metadb"
                )
            packaged_lock = "assets/mihomo/geodata-lock.properties"
            if packaged_lock not in names or archive.read(packaged_lock) != lock_payload:
                raise MihomoGeodataApkVerificationError(
                    "APK Mihomo geodata lock is missing or differs from the source lock"
                )
            for name, (expected_size, expected_digest) in expected.items():
                entry_name = f"assets/mihomo/{name}"
                try:
                    info = archive.getinfo(entry_name)
                except KeyError as error:
                    raise MihomoGeodataApkVerificationError(
                        f"APK is missing Mihomo geodata asset: {entry_name}"
                    ) from error
                digest = hashlib.sha256()
                with archive.open(info) as handle:
                    for chunk in iter(lambda: handle.read(1024 * 1024), b""):
                        digest.update(chunk)
                if info.file_size != expected_size or digest.hexdigest() != expected_digest:
                    raise MihomoGeodataApkVerificationError(
                        f"APK Mihomo geodata asset size/SHA-256 mismatch: {entry_name}"
                    )
    except MihomoGeodataApkVerificationError:
        raise
    except (BadZipFile, OSError, RuntimeError) as error:
        raise MihomoGeodataApkVerificationError(
            f"APK is not a readable ZIP archive: {error}"
        ) from error


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--apk", type=Path, required=True)
    parser.add_argument("--lock", type=Path, default=DEFAULT_LOCK)
    args = parser.parse_args()
    try:
        verify_mihomo_geodata_apk(args.apk, args.lock)
    except MihomoGeodataApkVerificationError as error:
        print(f"Mihomo geodata APK contract: {error}", file=sys.stderr)
        return 1
    print("mihomo_geodata_apk_contract=passed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
