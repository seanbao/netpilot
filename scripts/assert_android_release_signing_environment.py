#!/usr/bin/env python3
"""Fail early unless production Android signing inputs are safely shaped."""

from __future__ import annotations

import argparse
import os
from pathlib import Path
import re
import stat
import shutil
import subprocess
import sys


REQUIRED_VARIABLES = (
    "NETPILOT_ANDROID_KEYSTORE",
    "NETPILOT_ANDROID_STORE_PASSWORD",
    "NETPILOT_ANDROID_KEY_ALIAS",
    "NETPILOT_ANDROID_KEY_PASSWORD",
    "NETPILOT_ANDROID_CERT_SHA256",
)


class SigningEnvironmentError(RuntimeError):
    """Raised when release signing authority is missing or unsafe."""


def verify_environment(environment: dict[str, str]) -> None:
    missing = [name for name in REQUIRED_VARIABLES if not environment.get(name, "").strip()]
    if missing:
        raise SigningEnvironmentError(
            "missing release signing environment variables: " + ", ".join(missing)
        )

    keystore = Path(environment["NETPILOT_ANDROID_KEYSTORE"])
    if not keystore.is_absolute():
        raise SigningEnvironmentError("NETPILOT_ANDROID_KEYSTORE must be an absolute path")
    if keystore.is_symlink():
        raise SigningEnvironmentError("release keystore must not be a symbolic link")
    if not keystore.is_file():
        raise SigningEnvironmentError("release keystore does not exist or is not a file")
    try:
        mode = keystore.stat().st_mode
    except OSError as error:
        raise SigningEnvironmentError(f"cannot inspect release keystore: {error}") from error
    if os.name == "posix" and mode & (stat.S_IRWXG | stat.S_IRWXO):
        raise SigningEnvironmentError(
            "release keystore must not be accessible by group or other users"
        )

    certificate = re.sub(r"[:\s]", "", environment["NETPILOT_ANDROID_CERT_SHA256"]).lower()
    if re.fullmatch(r"[0-9a-f]{64}", certificate) is None:
        raise SigningEnvironmentError(
            "NETPILOT_ANDROID_CERT_SHA256 must contain exactly 64 hexadecimal characters"
        )
    if "NETPILOT_ANDROID_KEYSTORE_TYPE" in environment and not environment[
        "NETPILOT_ANDROID_KEYSTORE_TYPE"
    ].strip():
        raise SigningEnvironmentError(
            "NETPILOT_ANDROID_KEYSTORE_TYPE must not be blank when configured"
        )


def verify_signing_authority(environment: dict[str, str]) -> str:
    """Use the configured JDK without passing passwords on the command line."""
    verify_environment(environment)
    java_home = environment.get("JAVA_HOME")
    java = str(Path(java_home) / "bin" / "java") if java_home else shutil.which("java")
    if not java or not Path(java).is_file():
        raise SigningEnvironmentError("JDK 17 is required for --verify-key")
    try:
        result = subprocess.run(
            [java, str(Path(__file__).with_name("AndroidReleaseSigningPreflight.java"))],
            env=environment,
            capture_output=True,
            text=True,
            timeout=30,
            check=False,
        )
    except (OSError, subprocess.TimeoutExpired) as error:
        raise SigningEnvironmentError("signing authority preflight could not complete") from error
    if result.returncode != 0:
        # Never forward JVM/provider diagnostics; only allow our fixed stage names.
        stage = re.search(
            r"failed at (keystore_open|private_key_access|certificate_type|certificate_validity|certificate_pin|production_identity)\b",
            result.stderr,
        )
        detail = stage.group(1) if stage else "jdk_execution"
        raise SigningEnvironmentError(f"signing authority verification failed at {detail}")
    expected = (
        "android_release_signing_private_key=verified\n"
        "android_release_signing_certificate_validity=verified\n"
        "android_release_signing_certificate_pin=verified\n"
    )
    if result.stdout != expected:
        raise SigningEnvironmentError("signing authority preflight returned invalid evidence")
    return result.stdout


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--verify-key", action="store_true", help="verify existing private key and certificate using JDK 17")
    arguments = parser.parse_args()
    try:
        verify_environment(dict(os.environ))
        authority = verify_signing_authority(dict(os.environ)) if arguments.verify_key else ""
    except SigningEnvironmentError as error:
        print(f"android release signing environment: {error}", file=sys.stderr)
        return 2
    print("android_release_signing_environment=passed")
    print("android_release_signing_keystore_file=verified")
    print("android_release_signing_certificate_pin=well_formed")
    if authority:
        print(authority, end="")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
