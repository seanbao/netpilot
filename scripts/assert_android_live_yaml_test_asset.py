#!/usr/bin/env python3
"""Bind the private live YAML test asset to one exact host fixture.

The fixture must exist only in the androidTest APK. The production application APK must
never contain it. Only hashes and byte counts are emitted; private YAML content is not read
into logs.
"""

from __future__ import annotations

import argparse
from dataclasses import dataclass
import hashlib
from pathlib import Path
import sys
import zipfile

try:
    from scripts.android_private_yaml_device_source import (
        SourceBindingError,
        read_evidence,
    )
except ModuleNotFoundError:
    from android_private_yaml_device_source import (  # type: ignore[no-redef]
        SourceBindingError,
        read_evidence,
    )


ASSET_PATH = "assets/clash-meta-android.yaml"


class LiveYamlAssetVerificationError(RuntimeError):
    """Raised when APK contents are not bound to the exact private fixture."""


@dataclass(frozen=True)
class VerifiedLiveYamlAsset:
    fixture_sha256: str
    fixture_bytes: int
    asset_path: str


def _read_required_file(path: Path, *, label: str) -> bytes:
    try:
        if not path.is_file():
            raise LiveYamlAssetVerificationError(f"{label} is missing or not a file: {path}")
        content = path.read_bytes()
    except OSError as error:
        raise LiveYamlAssetVerificationError(f"cannot read {label} {path}: {error}") from error
    if not content:
        raise LiveYamlAssetVerificationError(f"{label} is empty: {path}")
    return content


def _apk_entry_names(path: Path, *, label: str) -> set[str]:
    try:
        if not path.is_file():
            raise LiveYamlAssetVerificationError(f"{label} is missing or not a file: {path}")
        with zipfile.ZipFile(path) as archive:
            return set(archive.namelist())
    except (OSError, zipfile.BadZipFile) as error:
        raise LiveYamlAssetVerificationError(f"cannot inspect {label} {path}: {error}") from error


def verify_live_yaml_asset(
    *,
    fixture_path: Path,
    private_yaml_source_evidence_path: Path | None = None,
    test_apk_path: Path,
    app_apk_path: Path,
) -> VerifiedLiveYamlAsset:
    source_evidence = None
    if private_yaml_source_evidence_path is not None:
        try:
            source_evidence = read_evidence(private_yaml_source_evidence_path)
        except SourceBindingError as error:
            raise LiveYamlAssetVerificationError(
                "private YAML source evidence is invalid"
            ) from error
        if not source_evidence.matches:
            raise LiveYamlAssetVerificationError(
                "private YAML source evidence does not bind matching device and fixture bytes"
            )

    fixture = _read_required_file(fixture_path, label="private live YAML fixture")
    fixture_sha256 = hashlib.sha256(fixture).hexdigest()
    if source_evidence is not None and (
        len(fixture) != source_evidence.fixture_bytes
        or fixture_sha256 != source_evidence.fixture_sha256
    ):
        raise LiveYamlAssetVerificationError(
            "host private fixture differs from frozen device-source evidence: "
            f"frozen_sha256={source_evidence.fixture_sha256} "
            f"current_sha256={fixture_sha256} "
            f"frozen_bytes={source_evidence.fixture_bytes} "
            f"current_bytes={len(fixture)}"
        )
    app_entries = _apk_entry_names(app_apk_path, label="application APK")
    if ASSET_PATH in app_entries:
        raise LiveYamlAssetVerificationError(
            f"production application APK must not contain private fixture {ASSET_PATH}"
        )

    try:
        if not test_apk_path.is_file():
            raise LiveYamlAssetVerificationError(
                f"androidTest APK is missing or not a file: {test_apk_path}"
            )
        with zipfile.ZipFile(test_apk_path) as archive:
            names = archive.namelist()
            if names.count(ASSET_PATH) != 1:
                raise LiveYamlAssetVerificationError(
                    "androidTest APK must contain exactly one private fixture at "
                    f"{ASSET_PATH}; found {names.count(ASSET_PATH)}"
                )
            packaged = archive.read(ASSET_PATH)
    except (OSError, KeyError, zipfile.BadZipFile) as error:
        raise LiveYamlAssetVerificationError(
            f"cannot read private fixture from androidTest APK {test_apk_path}: {error}"
        ) from error

    packaged_sha256 = hashlib.sha256(packaged).hexdigest()
    if packaged != fixture:
        raise LiveYamlAssetVerificationError(
            "androidTest APK private fixture differs from the exact host fixture: "
            f"host_sha256={fixture_sha256} packaged_sha256={packaged_sha256} "
            f"host_bytes={len(fixture)} packaged_bytes={len(packaged)}"
        )
    return VerifiedLiveYamlAsset(
        fixture_sha256=fixture_sha256,
        fixture_bytes=len(fixture),
        asset_path=ASSET_PATH,
    )


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser()
    parser.add_argument("--fixture", type=Path, required=True)
    parser.add_argument(
        "--private-yaml-source-evidence",
        type=Path,
    )
    parser.add_argument("--test-apk", type=Path, required=True)
    parser.add_argument("--app-apk", type=Path, required=True)
    parser.add_argument("--out", type=Path)
    return parser.parse_args()


def main() -> int:
    args = parse_args()
    try:
        verified = verify_live_yaml_asset(
            fixture_path=args.fixture,
            private_yaml_source_evidence_path=args.private_yaml_source_evidence,
            test_apk_path=args.test_apk,
            app_apk_path=args.app_apk,
        )
    except LiveYamlAssetVerificationError as error:
        print(f"android live YAML asset contract: {error}", file=sys.stderr)
        return 1
    output = (
        "android_live_yaml_test_asset=passed\n"
        f"android_live_yaml_asset_path={verified.asset_path}\n"
        f"android_live_yaml_fixture_bytes={verified.fixture_bytes}\n"
        f"android_live_yaml_fixture_sha256={verified.fixture_sha256}\n"
        "android_live_yaml_production_apk_private_fixture=absent\n"
    )
    if args.out is not None:
        try:
            args.out.parent.mkdir(parents=True, exist_ok=True)
            args.out.write_text(output, encoding="utf-8")
        except OSError as error:
            print(f"cannot write live YAML asset evidence {args.out}: {error}", file=sys.stderr)
            return 1
    print(output, end="")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
