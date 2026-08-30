#!/usr/bin/env python3
"""Fail closed unless one explicitly selected Android device is UI-ready.

The check is read-only. It never wakes, unlocks, launches, or otherwise
mutates the selected device. Only normalized readiness facts are persisted;
raw dumpsys output is neither printed nor written to evidence.
"""

from __future__ import annotations

import argparse
import hashlib
import os
from pathlib import Path
import re
import subprocess
import tempfile


SCHEMA = "netpilot.android-device-ui-readiness.v1"
SAFE_SERIAL = re.compile(r"[A-Za-z0-9][A-Za-z0-9._:-]{0,127}")
POSITIVE_INTEGER = re.compile(r"[1-9][0-9]*")
WAKEFULNESS = re.compile(r"(?m)^\s*mWakefulness=(\S+)\s*$")
KEYGUARD_SHOWING = re.compile(r"(?m)^\s*mKeyguardShowing=(true|false)\s*$")
AOD_SHOWING = re.compile(r"(?m)^\s*mAodShowing=(true|false)\s*$")


class DeviceUiReadinessError(RuntimeError):
    """Raised when selected-device UI readiness cannot be proven."""


def _run(
    adb: str,
    serial: str,
    arguments: list[str],
    *,
    timeout_seconds: int,
) -> str:
    try:
        completed = subprocess.run(
            [adb, "-s", serial, *arguments],
            check=False,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
            timeout=timeout_seconds,
        )
    except (OSError, subprocess.TimeoutExpired) as error:
        raise DeviceUiReadinessError(
            "selected-device UI readiness query could not complete"
        ) from error
    if completed.returncode != 0:
        raise DeviceUiReadinessError(
            "selected-device UI readiness query returned a failure"
        )
    return completed.stdout.replace("\r\n", "\n").replace("\r", "\n")


def _one_value(pattern: re.Pattern[str], body: str, label: str) -> str:
    matches = pattern.findall(body)
    if len(matches) != 1:
        raise DeviceUiReadinessError(
            f"selected-device {label} evidence was missing or ambiguous"
        )
    return matches[0]


def _device_locked(trust_dump: str, current_user: int) -> bool:
    user_pattern = re.compile(
        rf"(?m)^.*\(id={current_user},[^)]*\)\s+\(current\):"
        r".*?\bdeviceLocked="
        r"(0|1|true|false)\b.*$",
        re.IGNORECASE,
    )
    values = user_pattern.findall(trust_dump)
    if len(values) != 1:
        raise DeviceUiReadinessError(
            "selected-device current-user lock evidence was missing or ambiguous"
        )
    return values[0].lower() in {"1", "true"}


def _current_user(
    adb: str,
    serial: str,
    *,
    timeout_seconds: int,
) -> int:
    raw = _run(
        adb,
        serial,
        ["shell", "am", "get-current-user"],
        timeout_seconds=timeout_seconds,
    ).strip()
    if not POSITIVE_INTEGER.fullmatch(raw) and raw != "0":
        raise DeviceUiReadinessError("selected-device current user was malformed")
    return int(raw)


def collect_readiness(
    adb: str,
    serial: str,
    *,
    timeout_seconds: int,
) -> dict[str, str]:
    if SAFE_SERIAL.fullmatch(serial) is None:
        raise DeviceUiReadinessError("adb serial contains unsupported characters")

    state = _run(
        adb,
        serial,
        ["get-state"],
        timeout_seconds=timeout_seconds,
    ).strip()
    if state != "device":
        raise DeviceUiReadinessError("selected Android device is not online")

    current_user = _current_user(
        adb,
        serial,
        timeout_seconds=timeout_seconds,
    )

    power = _run(
        adb,
        serial,
        ["shell", "dumpsys", "power"],
        timeout_seconds=timeout_seconds,
    )
    wakefulness_values = WAKEFULNESS.findall(power)
    # ColorOS appends the numeric wakefulness enum after the framework's text.
    # Accept that extra field only when it independently confirms Awake.
    if len(wakefulness_values) != 1 and wakefulness_values != ["Awake", "1"]:
        raise DeviceUiReadinessError(
            "selected-device wakefulness evidence was missing or ambiguous"
        )
    wakefulness = wakefulness_values[0]
    if wakefulness != "Awake":
        raise DeviceUiReadinessError("selected-device screen is not awake")

    activities = _run(
        adb,
        serial,
        ["shell", "dumpsys", "activity", "activities"],
        timeout_seconds=timeout_seconds,
    )
    keyguard_showing = _one_value(
        KEYGUARD_SHOWING,
        activities,
        "keyguard",
    )
    aod_showing = _one_value(AOD_SHOWING, activities, "AOD")
    if keyguard_showing != "false" or aod_showing != "false":
        raise DeviceUiReadinessError(
            "selected-device keyguard or always-on display is showing"
        )

    trust = _run(
        adb,
        serial,
        ["shell", "dumpsys", "trust"],
        timeout_seconds=timeout_seconds,
    )
    if _device_locked(trust, current_user):
        raise DeviceUiReadinessError("selected-device current user is locked")
    if (
        _current_user(
            adb,
            serial,
            timeout_seconds=timeout_seconds,
        )
        != current_user
    ):
        raise DeviceUiReadinessError(
            "selected-device current user changed during the readiness check"
        )

    return {
        "schema": SCHEMA,
        "serial_sha256": hashlib.sha256(serial.encode("utf-8")).hexdigest(),
        "current_user": str(current_user),
        "wakefulness": wakefulness,
        "keyguard_showing": keyguard_showing,
        "aod_showing": aod_showing,
        "device_locked": "false",
    }


def render_evidence(values: dict[str, str]) -> str:
    return "\n".join(
        (
            "android_device_ui_ready=passed",
            f"android_device_ui_readiness_schema={values['schema']}",
            f"android_device_ui_serial_sha256={values['serial_sha256']}",
            f"android_device_ui_current_user={values['current_user']}",
            f"android_device_ui_wakefulness={values['wakefulness']}",
            f"android_device_ui_keyguard_showing={values['keyguard_showing']}",
            f"android_device_ui_aod_showing={values['aod_showing']}",
            f"android_device_ui_device_locked={values['device_locked']}",
            "android_device_ui_check_mutated_device=false",
        )
    ) + "\n"


def write_atomic(path: Path, body: str) -> None:
    if path.exists() and not path.is_file():
        raise DeviceUiReadinessError("readiness evidence output must be a file")
    if path.is_symlink():
        raise DeviceUiReadinessError(
            "readiness evidence output must not be a symbolic link"
        )
    path.parent.mkdir(parents=True, exist_ok=True)
    if path.parent.is_symlink():
        raise DeviceUiReadinessError(
            "readiness evidence parent must not be a symbolic link"
        )

    temporary_path: Path | None = None
    directory_fd: int | None = None
    try:
        with tempfile.NamedTemporaryFile(
            mode="w",
            encoding="utf-8",
            dir=path.parent,
            prefix=f".{path.name}.",
            delete=False,
        ) as temporary:
            temporary_path = Path(temporary.name)
            os.chmod(temporary.fileno(), 0o600)
            temporary.write(body)
            temporary.flush()
            os.fsync(temporary.fileno())
        os.replace(temporary_path, path)
        directory_fd = os.open(path.parent, os.O_RDONLY | os.O_DIRECTORY)
        os.fsync(directory_fd)
    finally:
        if directory_fd is not None:
            os.close(directory_fd)
        if temporary_path is not None and temporary_path.exists():
            temporary_path.unlink()


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description="Prove that one selected Android device is awake and unlocked."
    )
    parser.add_argument("--adb", default=os.environ.get("ADB_BIN", "adb"))
    parser.add_argument("--serial", required=True)
    parser.add_argument("--out", required=True, type=Path)
    parser.add_argument("--timeout-seconds", type=int, default=15)
    return parser.parse_args()


def main() -> int:
    args = parse_args()
    try:
        if args.timeout_seconds <= 0:
            raise DeviceUiReadinessError("timeout must be a positive integer")
        evidence = render_evidence(
            collect_readiness(
                args.adb,
                args.serial,
                timeout_seconds=args.timeout_seconds,
            )
        )
        write_atomic(args.out, evidence)
    except DeviceUiReadinessError as error:
        print(f"android device UI readiness failed: {error}", file=os.sys.stderr)
        return 1
    print(evidence, end="")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
