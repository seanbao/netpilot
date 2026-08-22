#!/usr/bin/env python3
"""Verify a same-signer Release upgrade pair against an explicit device, read-only."""

from __future__ import annotations

import argparse
import os
from pathlib import Path
import re
import subprocess
import sys

try:
    from scripts.assert_android_release import (
        AndroidReleaseVerificationError,
        find_apkanalyzer,
        normalize_sha256,
        read_release_manifest_identity,
        sha256_file,
        verify_apk_release_signer,
    )
except ModuleNotFoundError:  # Direct execution adds scripts/, not the repository root.
    from assert_android_release import (  # type: ignore[no-redef]
        AndroidReleaseVerificationError,
        find_apkanalyzer,
        normalize_sha256,
        read_release_manifest_identity,
        sha256_file,
        verify_apk_release_signer,
    )


PACKAGE = "app.netpilot.android"
INSTALLED_APK_CHECK = Path(__file__).with_name("assert_android_installed_apk_contract.sh")


def verify_release_upgrade(
    base: Path, candidate: Path, serial: str, certificate_sha256: str, adb: str = "adb"
) -> dict[str, str]:
    if re.fullmatch(r"[A-Za-z0-9._:-]{1,128}", serial) is None:
        raise AndroidReleaseVerificationError("an explicit, valid Android serial is required")
    expected_signer = normalize_sha256(certificate_sha256, "expected release certificate SHA-256")
    base_sha256, candidate_sha256 = sha256_file(base), sha256_file(candidate)
    verify_apk_release_signer(base, expected_signer)
    verify_apk_release_signer(candidate, expected_signer)

    analyzer = find_apkanalyzer()
    base_package, _, base_version = read_release_manifest_identity(base, analyzer)
    candidate_package, _, candidate_version = read_release_manifest_identity(candidate, analyzer)
    if base_package != PACKAGE or candidate_package != PACKAGE:
        raise AndroidReleaseVerificationError(f"both APKs must have application ID {PACKAGE}")
    if candidate_version <= base_version:
        raise AndroidReleaseVerificationError(
            f"candidate versionCode must increase: base {base_version}, candidate {candidate_version}"
        )

    installed = subprocess.run(
        [str(INSTALLED_APK_CHECK), "--serial", serial, "--apk", str(base), "--package", PACKAGE],
        env={**os.environ, "ADB_BIN": adb},
        capture_output=True,
        text=True,
        check=False,
        timeout=120,
    )
    if installed.returncode != 0:
        raise AndroidReleaseVerificationError(
            f"installed base APK verification failed: {installed.stderr.strip()}"
        )
    receipt = installed.stdout.splitlines()
    if ("android_installed_apk_contract=passed" not in receipt or
            f"android_installed_apk_sha256={base_sha256}" not in receipt):
        raise AndroidReleaseVerificationError("installed APK check did not confirm the inspected base digest")
    if (sha256_file(base), sha256_file(candidate)) != (base_sha256, candidate_sha256):
        raise AndroidReleaseVerificationError("an APK changed during upgrade preflight")

    return {
        "android_release_upgrade_preflight": "passed",
        "android_release_upgrade_serial": serial,
        "android_release_upgrade_application_id": PACKAGE,
        "android_release_upgrade_certificate_sha256": expected_signer,
        "android_release_upgrade_base_version_code": str(base_version),
        "android_release_upgrade_base_sha256": base_sha256,
        "android_release_upgrade_candidate_version_code": str(candidate_version),
        "android_release_upgrade_candidate_sha256": candidate_sha256,
    }


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--serial", required=True)
    parser.add_argument("--base-apk", type=Path, required=True)
    parser.add_argument("--candidate-apk", type=Path, required=True)
    parser.add_argument("--expected-cert-sha256", default=os.environ.get("NETPILOT_ANDROID_CERT_SHA256", ""))
    parser.add_argument("--adb", default=os.environ.get("ADB_BIN", "adb"))
    args = parser.parse_args()
    try:
        evidence = verify_release_upgrade(
            args.base_apk, args.candidate_apk, args.serial, args.expected_cert_sha256, args.adb
        )
    except (AndroidReleaseVerificationError, OSError, subprocess.TimeoutExpired) as error:
        print(f"android release upgrade preflight: {error}", file=sys.stderr)
        return 1
    for key, value in evidence.items():
        print(f"{key}={value}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
