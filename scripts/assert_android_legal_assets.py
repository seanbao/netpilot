#!/usr/bin/env python3
"""Verify that an Android APK carries NetPilot's exact legal/source documents."""

from __future__ import annotations

import argparse
from pathlib import Path
import sys
from zipfile import BadZipFile, ZipFile


REPOSITORY = Path(__file__).resolve().parents[1]
LEGAL_ASSETS = {
    "assets/flutter_assets/assets/legal/LICENSE.txt": "LICENSE",
    "assets/flutter_assets/assets/legal/THIRD_PARTY_NOTICES.md": "THIRD_PARTY_NOTICES.md",
    "assets/flutter_assets/assets/legal/SOURCE.md": "SOURCE.md",
    "assets/flutter_assets/assets/legal/PRIVACY.md": "PRIVACY.md",
}


class AndroidLegalAssetVerificationError(RuntimeError):
    """Raised when an APK omits or changes a required legal asset."""


def verify_android_legal_assets(
    apk: Path,
    repository: Path = REPOSITORY,
) -> None:
    if not apk.is_file():
        raise AndroidLegalAssetVerificationError(f"APK is missing: {apk}")
    try:
        with ZipFile(apk) as archive:
            names = archive.namelist()
            for asset, source_relative in LEGAL_ASSETS.items():
                if names.count(asset) != 1:
                    raise AndroidLegalAssetVerificationError(
                        f"APK must contain exactly one {asset}; found {names.count(asset)}"
                    )
                source = repository / source_relative
                if not source.is_file():
                    raise AndroidLegalAssetVerificationError(
                        f"legal source file is missing: {source_relative}"
                    )
                if archive.read(asset) != source.read_bytes():
                    raise AndroidLegalAssetVerificationError(
                        f"APK legal asset differs from source: {asset}"
                    )
    except (BadZipFile, KeyError, OSError) as error:
        raise AndroidLegalAssetVerificationError(
            f"cannot inspect APK legal assets: {error}"
        ) from error


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--apk", type=Path, required=True)
    parser.add_argument("--repository", type=Path, default=REPOSITORY)
    args = parser.parse_args()
    try:
        verify_android_legal_assets(args.apk, args.repository)
    except AndroidLegalAssetVerificationError as error:
        print(f"android legal assets: {error}", file=sys.stderr)
        return 1
    print("android_legal_assets=verified")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())

