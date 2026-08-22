#!/usr/bin/env python3
from __future__ import annotations

import argparse
import json
from pathlib import Path


class NativeRuntimeProcessKillEvidenceError(ValueError):
    pass


EXPECTED_FIELDS = {
    "schema_version",
    "ok",
    "scenario",
    "target_pid",
    "target_start_ticks",
    "target_process_name",
    "target_state_before_kill",
    "target_uid",
    "killer_pid",
    "killer_start_ticks",
    "killer_process_name",
    "kill_api",
    "kill_signal",
    "package_force_stopped",
    "kill_requested_unix_ms",
    "kill_requested_elapsed_ms",
    "kill_observed_unix_ms",
    "kill_observed_elapsed_ms",
    "target_exit_observed",
}


def _object(path: Path, label: str) -> dict[str, object]:
    try:
        value = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as error:
        raise NativeRuntimeProcessKillEvidenceError(
            f"cannot read {label} {path}: {error}"
        ) from error
    if not isinstance(value, dict):
        raise NativeRuntimeProcessKillEvidenceError(f"{label} is not a JSON object")
    return value


def _positive(value: object, label: str) -> int:
    if isinstance(value, bool) or not isinstance(value, int) or value <= 0:
        raise NativeRuntimeProcessKillEvidenceError(f"{label} is not a positive integer")
    return value


def verify_native_runtime_process_kill(
    *,
    freeze_path: Path,
    kill_evidence_path: Path,
    old_pid: int,
    app_uid: int,
    package: str,
) -> None:
    frozen = _object(freeze_path, "freeze evidence")
    evidence = _object(kill_evidence_path, "kill evidence")
    old_pid = _positive(old_pid, "expected old pid")
    app_uid = _positive(app_uid, "expected app uid")
    if not package or any(character.isspace() for character in package):
        raise NativeRuntimeProcessKillEvidenceError("expected package is invalid")
    if set(evidence) != EXPECTED_FIELDS:
        raise NativeRuntimeProcessKillEvidenceError(
            "kill evidence fields are not exact: "
            f"{sorted(evidence)} != {sorted(EXPECTED_FIELDS)}"
        )
    expected_start_ticks = _positive(
        frozen.get("old_process_start_ticks"),
        "frozen old-process start ticks",
    )
    frozen_unix_ms = _positive(frozen.get("frozen_unix_ms"), "freeze time")
    expected = {
        "schema_version": 1,
        "ok": True,
        "scenario": "native_runtime_process_death",
        "target_pid": old_pid,
        "target_start_ticks": expected_start_ticks,
        "target_process_name": package,
        "target_uid": app_uid,
        "killer_process_name": f"{package}:native_runtime_killer",
        "kill_api": "android.os.Process.killProcess",
        "kill_signal": "SIGKILL",
        "package_force_stopped": False,
        "target_exit_observed": True,
    }
    for field, expected_value in expected.items():
        if evidence.get(field) != expected_value:
            raise NativeRuntimeProcessKillEvidenceError(
                f"kill evidence {field} mismatch: "
                f"{evidence.get(field)!r} != {expected_value!r}"
            )
    state = evidence.get("target_state_before_kill")
    if state not in {"R", "S", "D", "I"}:
        raise NativeRuntimeProcessKillEvidenceError(
            f"kill evidence target state is not live and unstopped: {state!r}"
        )
    killer_pid = _positive(evidence.get("killer_pid"), "killer pid")
    if killer_pid == old_pid:
        raise NativeRuntimeProcessKillEvidenceError("killer reused the target process")
    _positive(evidence.get("killer_start_ticks"), "killer start ticks")
    requested_unix_ms = _positive(
        evidence.get("kill_requested_unix_ms"), "kill request time"
    )
    observed_unix_ms = _positive(
        evidence.get("kill_observed_unix_ms"), "kill observation time"
    )
    requested_elapsed_ms = _positive(
        evidence.get("kill_requested_elapsed_ms"), "kill request monotonic time"
    )
    observed_elapsed_ms = _positive(
        evidence.get("kill_observed_elapsed_ms"), "kill observation monotonic time"
    )
    if requested_unix_ms < frozen_unix_ms:
        raise NativeRuntimeProcessKillEvidenceError(
            "SIGKILL was requested before the repository freeze evidence"
        )
    unix_delta = observed_unix_ms - requested_unix_ms
    elapsed_delta = observed_elapsed_ms - requested_elapsed_ms
    if unix_delta < 0 or elapsed_delta < 0 or elapsed_delta > 5_000:
        raise NativeRuntimeProcessKillEvidenceError(
            "SIGKILL observation timing is invalid: "
            f"unix_delta={unix_delta}, elapsed_delta={elapsed_delta}"
        )


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser()
    parser.add_argument("--freeze", type=Path, required=True)
    parser.add_argument("--kill-evidence", type=Path, required=True)
    parser.add_argument("--old-pid", type=int, required=True)
    parser.add_argument("--app-uid", type=int, required=True)
    parser.add_argument("--package", required=True)
    return parser.parse_args()


def main() -> int:
    args = parse_args()
    try:
        verify_native_runtime_process_kill(
            freeze_path=args.freeze,
            kill_evidence_path=args.kill_evidence,
            old_pid=args.old_pid,
            app_uid=args.app_uid,
            package=args.package,
        )
    except NativeRuntimeProcessKillEvidenceError as error:
        print(f"android native runtime process kill: {error}", file=__import__("sys").stderr)
        return 1
    print("android_native_runtime_process_kill=passed")
    print("android_native_runtime_process_kill_api=android.os.Process.killProcess")
    print("android_native_runtime_process_kill_signal=SIGKILL")
    print("android_native_runtime_process_kill_package_force_stopped=false")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
