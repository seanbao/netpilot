#!/usr/bin/env python3
"""Bind a private Android YAML document to the repository test fixture.

The device document is never copied to the host and its contents are never
printed.  Only a byte count and SHA-256 digest are read through an explicitly
selected adb serial.
"""

from __future__ import annotations

import argparse
from dataclasses import dataclass
import hashlib
import os
from pathlib import Path, PurePosixPath
import re
import shlex
import stat
import subprocess
import tempfile


SCHEMA = "netpilot.android-private-yaml-device-source.v1"
DEVICE_PARENTS = frozenset(
    {
        PurePosixPath("/sdcard/Documents/clash"),
        PurePosixPath("/sdcard/Download"),
    }
)
SAFE_BASENAME = re.compile(
    r"[A-Za-z0-9][A-Za-z0-9._-]{0,199}\.(?:yaml|yml)(?:\.txt)?"
)
SAFE_SERIAL = re.compile(r"[A-Za-z0-9][A-Za-z0-9._:-]{0,127}")
SHA256 = re.compile(r"[0-9a-f]{64}")
POSITIVE_BYTES = re.compile(r"[1-9][0-9]*")
EVIDENCE_KEYS = (
    "private_yaml_device_source_schema",
    "private_yaml_device_path",
    "private_yaml_device_bytes",
    "private_yaml_device_sha256",
    "private_yaml_fixture_path",
    "private_yaml_fixture_bytes",
    "private_yaml_fixture_sha256",
    "private_yaml_source_chain_match",
)


class SourceBindingError(ValueError):
    """A fail-closed device-source binding failure."""


@dataclass(frozen=True)
class SourceEvidence:
    """Canonical device-to-fixture source evidence."""

    device_path: str
    device_bytes: int
    device_sha256: str
    fixture_bytes: int
    fixture_sha256: str
    matches: bool


def validate_device_path(raw_path: str) -> str:
    if "\x00" in raw_path:
        raise SourceBindingError("device YAML path contains a NUL byte")
    path = PurePosixPath(raw_path)
    if (
        not path.is_absolute()
        or path.parent not in DEVICE_PARENTS
        or path.name in {"", ".", ".."}
        or SAFE_BASENAME.fullmatch(path.name) is None
        or str(path) != raw_path
    ):
        raise SourceBindingError(
            "device YAML path must be one safe .yaml/.yml or .yaml.txt/.yml.txt file directly under "
            "/sdcard/Documents/clash or /sdcard/Download"
        )
    return raw_path


def validate_serial(serial: str) -> str:
    if SAFE_SERIAL.fullmatch(serial) is None:
        raise SourceBindingError("adb serial contains unsupported characters")
    return serial


def local_metadata(fixture: Path) -> tuple[int, str]:
    flags = os.O_RDONLY
    flags |= getattr(os, "O_CLOEXEC", 0)
    flags |= getattr(os, "O_NOFOLLOW", 0)
    try:
        descriptor = os.open(fixture, flags)
    except OSError as error:
        raise SourceBindingError(
            "private YAML fixture must be an accessible regular non-symbolic file"
        ) from error
    digest = hashlib.sha256()
    size = 0
    try:
        metadata = os.fstat(descriptor)
        if not stat.S_ISREG(metadata.st_mode):
            raise SourceBindingError("private YAML fixture must be a regular file")
        with os.fdopen(descriptor, "rb", closefd=False) as source:
            for chunk in iter(lambda: source.read(1024 * 1024), b""):
                size += len(chunk)
                digest.update(chunk)
    finally:
        os.close(descriptor)
    if size <= 0:
        raise SourceBindingError("private YAML fixture must not be empty")
    return size, digest.hexdigest()


def device_metadata(
    adb: str,
    serial: str,
    device_path: str,
    *,
    timeout_seconds: int,
) -> tuple[int, str]:
    quoted_path = shlex.quote(device_path)
    remote_command = (
        f"path={quoted_path}; "
        '[ -f "$path" ] && [ ! -L "$path" ] || exit 40; '
        'bytes="$(toybox stat -c %s -- "$path")" || exit 41; '
        'digest_line="$(toybox sha256sum -- "$path")" || exit 42; '
        'digest="${digest_line%% *}"; '
        "printf 'private_yaml_device_bytes=%s\\n"
        "private_yaml_device_sha256=%s\\n' \"$bytes\" \"$digest\""
    )
    try:
        completed = subprocess.run(
            [adb, "-s", serial, "shell", remote_command],
            check=False,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
            timeout=timeout_seconds,
        )
    except (OSError, subprocess.TimeoutExpired) as error:
        raise SourceBindingError(
            "could not read private YAML metadata through the selected adb"
        ) from error
    if completed.returncode != 0:
        raise SourceBindingError(
            "selected device did not provide regular-file private YAML metadata"
        )

    lines = completed.stdout.replace("\r\n", "\n").splitlines()
    expected_prefixes = (
        "private_yaml_device_bytes=",
        "private_yaml_device_sha256=",
    )
    if len(lines) != 2 or any(
        not line.startswith(prefix)
        for line, prefix in zip(lines, expected_prefixes)
    ):
        raise SourceBindingError("device private YAML metadata response was malformed")
    bytes_value = lines[0].removeprefix(expected_prefixes[0])
    digest = lines[1].removeprefix(expected_prefixes[1])
    if POSITIVE_BYTES.fullmatch(bytes_value) is None or SHA256.fullmatch(digest) is None:
        raise SourceBindingError("device private YAML metadata values were malformed")
    return int(bytes_value), digest


def render_evidence(
    *,
    device_path: str,
    device_bytes: int,
    device_sha256: str,
    fixture_bytes: int,
    fixture_sha256: str,
) -> str:
    matches = device_bytes == fixture_bytes and device_sha256 == fixture_sha256
    return "\n".join(
        (
            f"private_yaml_device_source_schema={SCHEMA}",
            f"private_yaml_device_path={device_path}",
            f"private_yaml_device_bytes={device_bytes}",
            f"private_yaml_device_sha256={device_sha256}",
            "private_yaml_fixture_path=external-private-yaml",
            f"private_yaml_fixture_bytes={fixture_bytes}",
            f"private_yaml_fixture_sha256={fixture_sha256}",
            f"private_yaml_source_chain_match={'true' if matches else 'false'}",
        )
    ) + "\n"


def read_evidence(path: Path) -> SourceEvidence:
    flags = os.O_RDONLY
    flags |= getattr(os, "O_CLOEXEC", 0)
    flags |= getattr(os, "O_NOFOLLOW", 0)
    try:
        descriptor = os.open(path, flags)
    except OSError as error:
        raise SourceBindingError(
            "private YAML source evidence must be a regular non-symbolic file"
        ) from error
    try:
        metadata = os.fstat(descriptor)
        if not stat.S_ISREG(metadata.st_mode):
            raise SourceBindingError(
                "private YAML source evidence must be a regular file"
            )
        with os.fdopen(descriptor, "rb", closefd=False) as source:
            raw = source.read()
    finally:
        os.close(descriptor)
    try:
        lines = raw.decode("utf-8").splitlines()
    except UnicodeDecodeError as error:
        raise SourceBindingError(
            "private YAML source evidence must be canonical UTF-8"
        ) from error

    values: dict[str, str] = {}
    for line in lines:
        if not line or "=" not in line:
            raise SourceBindingError(
                "private YAML source evidence contains a malformed line"
            )
        key, value = line.split("=", 1)
        if key not in EVIDENCE_KEYS:
            raise SourceBindingError(
                f"private YAML source evidence contains an unknown key: {key}"
            )
        if key in values:
            raise SourceBindingError(
                f"private YAML source evidence contains a duplicate key: {key}"
            )
        if not value:
            raise SourceBindingError(
                f"private YAML source evidence contains an empty value: {key}"
            )
        values[key] = value
    missing = [key for key in EVIDENCE_KEYS if key not in values]
    if missing:
        raise SourceBindingError(
            "private YAML source evidence is missing required keys: "
            + ", ".join(missing)
        )
    if values["private_yaml_device_source_schema"] != SCHEMA:
        raise SourceBindingError("private YAML source evidence schema is unsupported")
    device_path = validate_device_path(values["private_yaml_device_path"])
    if values["private_yaml_fixture_path"] != "external-private-yaml":
        raise SourceBindingError(
            "private YAML source evidence fixture path is not canonical"
        )
    device_bytes_text = values["private_yaml_device_bytes"]
    fixture_bytes_text = values["private_yaml_fixture_bytes"]
    device_sha256 = values["private_yaml_device_sha256"]
    fixture_sha256 = values["private_yaml_fixture_sha256"]
    if (
        POSITIVE_BYTES.fullmatch(device_bytes_text) is None
        or POSITIVE_BYTES.fullmatch(fixture_bytes_text) is None
        or SHA256.fullmatch(device_sha256) is None
        or SHA256.fullmatch(fixture_sha256) is None
    ):
        raise SourceBindingError(
            "private YAML source evidence contains malformed identity values"
        )
    match_text = values["private_yaml_source_chain_match"]
    if match_text not in {"true", "false"}:
        raise SourceBindingError(
            "private YAML source evidence contains a malformed match marker"
        )
    device_bytes = int(device_bytes_text)
    fixture_bytes = int(fixture_bytes_text)
    actual_match = (
        device_bytes == fixture_bytes and device_sha256 == fixture_sha256
    )
    if (match_text == "true") != actual_match:
        raise SourceBindingError(
            "private YAML source evidence match marker is internally inconsistent"
        )
    return SourceEvidence(
        device_path=device_path,
        device_bytes=device_bytes,
        device_sha256=device_sha256,
        fixture_bytes=fixture_bytes,
        fixture_sha256=fixture_sha256,
        matches=actual_match,
    )


def verify_local_fixture(fixture: Path, evidence_path: Path) -> SourceEvidence:
    evidence = read_evidence(evidence_path)
    if not evidence.matches:
        raise SourceBindingError(
            "private YAML source evidence does not bind one matching device fixture"
        )
    fixture_bytes, fixture_sha256 = local_metadata(fixture)
    if (
        fixture_bytes != evidence.fixture_bytes
        or fixture_sha256 != evidence.fixture_sha256
    ):
        raise SourceBindingError(
            "local private YAML fixture drifted from frozen device-source evidence"
        )
    return evidence


def verify_device_source(
    *,
    adb: str,
    serial: str,
    device_path: str,
    fixture: Path,
    evidence_path: Path,
    timeout_seconds: int,
) -> SourceEvidence:
    evidence = verify_local_fixture(fixture, evidence_path)
    serial = validate_serial(serial)
    device_path = validate_device_path(device_path)
    if device_path != evidence.device_path:
        raise SourceBindingError(
            "selected device YAML path differs from frozen source evidence"
        )
    device_bytes, device_sha256 = device_metadata(
        adb,
        serial,
        device_path,
        timeout_seconds=timeout_seconds,
    )
    if (
        device_bytes != evidence.device_bytes
        or device_sha256 != evidence.device_sha256
    ):
        raise SourceBindingError(
            "device private YAML drifted from frozen device-source evidence"
        )
    return evidence


def write_atomic(path: Path, body: str) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    if path.parent.is_symlink():
        raise SourceBindingError(
            "evidence output parent must not be a symbolic link"
        )
    if path.is_symlink():
        raise SourceBindingError("evidence output must not be a symbolic link")
    temporary_path: Path | None = None
    directory_descriptor: int | None = None
    try:
        directory_descriptor = os.open(
            path.parent,
            os.O_RDONLY | getattr(os, "O_DIRECTORY", 0),
        )
        with tempfile.NamedTemporaryFile(
            mode="w",
            encoding="utf-8",
            dir=path.parent,
            prefix=f".{path.name}.",
            delete=False,
        ) as temporary:
            temporary_path = Path(temporary.name)
            os.fchmod(temporary.fileno(), 0o600)
            temporary.write(body)
            temporary.flush()
            os.fsync(temporary.fileno())
        os.replace(temporary_path, path)
        os.fsync(directory_descriptor)
    finally:
        if directory_descriptor is not None:
            os.close(directory_descriptor)
        if temporary_path is not None and temporary_path.exists():
            temporary_path.unlink()


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description="Compare safe Android private-YAML metadata with a local fixture."
    )
    parser.add_argument("--adb", default=os.environ.get("ADB_BIN", "adb"))
    parser.add_argument("--serial")
    parser.add_argument("--device-path")
    parser.add_argument("--fixture", required=True, type=Path)
    parser.add_argument("--out", type=Path)
    parser.add_argument(
        "--verify-local-evidence",
        type=Path,
        help="Verify the current local fixture against frozen source evidence.",
    )
    parser.add_argument(
        "--verify-device-evidence",
        type=Path,
        help=(
            "Verify the selected device YAML and current local fixture against "
            "frozen source evidence."
        ),
    )
    parser.add_argument("--timeout-seconds", type=int, default=20)
    return parser.parse_args()


def main() -> int:
    args = parse_args()
    try:
        if (
            args.verify_local_evidence is not None
            and args.verify_device_evidence is not None
        ):
            raise SourceBindingError(
                "select exactly one private YAML evidence verification mode"
            )
        if args.verify_local_evidence is not None:
            if args.serial is not None or args.device_path is not None or args.out is not None:
                raise SourceBindingError(
                    "local verification accepts only --fixture and "
                    "--verify-local-evidence"
                )
            evidence = verify_local_fixture(
                args.fixture,
                args.verify_local_evidence,
            )
            print("android_private_yaml_local_fixture=verified")
            print(f"private_yaml_fixture_bytes={evidence.fixture_bytes}")
            print(f"private_yaml_fixture_sha256={evidence.fixture_sha256}")
            return 0
        if args.verify_device_evidence is not None:
            if args.serial is None or args.device_path is None or args.out is not None:
                raise SourceBindingError(
                    "device verification requires --serial and --device-path "
                    "and forbids --out"
                )
            if args.timeout_seconds <= 0:
                raise SourceBindingError("timeout must be a positive integer")
            evidence = verify_device_source(
                adb=args.adb,
                serial=args.serial,
                device_path=args.device_path,
                fixture=args.fixture,
                evidence_path=args.verify_device_evidence,
                timeout_seconds=args.timeout_seconds,
            )
            print("android_private_yaml_device_source=verified")
            print(f"private_yaml_device_bytes={evidence.device_bytes}")
            print(f"private_yaml_device_sha256={evidence.device_sha256}")
            print(f"private_yaml_fixture_bytes={evidence.fixture_bytes}")
            print(f"private_yaml_fixture_sha256={evidence.fixture_sha256}")
            return 0
        if args.serial is None or args.device_path is None or args.out is None:
            raise SourceBindingError(
                "device binding requires --serial, --device-path, and --out"
            )
        if args.timeout_seconds <= 0:
            raise SourceBindingError("timeout must be a positive integer")
        serial = validate_serial(args.serial)
        device_path = validate_device_path(args.device_path)
        fixture_bytes, fixture_sha256 = local_metadata(args.fixture)
        source_bytes, source_sha256 = device_metadata(
            args.adb,
            serial,
            device_path,
            timeout_seconds=args.timeout_seconds,
        )
        evidence = render_evidence(
            device_path=device_path,
            device_bytes=source_bytes,
            device_sha256=source_sha256,
            fixture_bytes=fixture_bytes,
            fixture_sha256=fixture_sha256,
        )
        write_atomic(args.out, evidence)
        if source_bytes != fixture_bytes or source_sha256 != fixture_sha256:
            raise SourceBindingError(
                "device private YAML does not match the external private fixture"
            )
    except (OSError, SourceBindingError) as error:
        print(f"android private YAML source binding failed: {error}", file=os.sys.stderr)
        return 1

    print(evidence, end="")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
