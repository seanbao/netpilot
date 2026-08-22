#!/usr/bin/env python3
"""Collect one exact run-owned target-app UI manifest without changing device data.

The raw document can contain private original profile labels. It is exclusively
created with mode 0600; stdout contains only fixed status/count facts. This does
not certify a data-plane, complete UI journey or the strict upgrade-retention gate.
"""
from __future__ import annotations

import argparse
import json
import os
from pathlib import Path
import re
import subprocess

RUN = re.compile(r"[0-9a-f]{32}")
SERIAL = re.compile(r"[A-Za-z0-9][A-Za-z0-9._:-]{0,127}")
PACKAGE = "app.netpilot.android"
MAX_BYTES = 2 * 1024 * 1024


class PreservedUiEvidenceError(RuntimeError):
    pass


def validate_manifest(manifest: dict, run: str) -> dict:
    if (not RUN.fullmatch(run) or not isinstance(manifest, dict)
            or manifest.get("schema") != "preserved-ui-v1" or manifest.get("run") != run):
        raise PreservedUiEvidenceError("manifest is not the exact expected preservation run")
    if manifest.get("cleanupVerified") is not True or manifest.get("cleanupFailedSteps") != []:
        raise PreservedUiEvidenceError("run-owned cleanup remains incomplete; private evidence retained")
    if manifest.get("fullNativeResourceGateAccepted") is not False:
        raise PreservedUiEvidenceError("UI manifest cannot assert full native resource acceptance")
    profiles = manifest.get("originalProfiles")
    if not isinstance(profiles, list) or not 1 <= len(profiles) <= 256:
        raise PreservedUiEvidenceError("original profile evidence is missing or outside its bound")
    return {"preserved_ui_owned_manifest": "verified_private_target_storage",
            "original_profile_count": len(profiles), "full_native_resource_gate_accepted": False}


def collect(adb: str, serial: str, run: str, out: Path) -> dict:
    if not RUN.fullmatch(run) or not SERIAL.fullmatch(serial):
        raise PreservedUiEvidenceError("explicit device/run identity is invalid")
    if out.exists() or out.is_symlink():
        raise PreservedUiEvidenceError("manifest output already exists; refuse replacement")
    if not out.parent.is_dir() or out.parent.is_symlink():
        raise PreservedUiEvidenceError("private manifest directory must already exist without a symlink")
    try:
        completed = subprocess.run(
            [adb, "-s", serial, "exec-out", "run-as", PACKAGE, "cat",
             f"no_backup/preserved-ui/{run}/manifest.json"],
            stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=False, timeout=15)
    except (OSError, subprocess.TimeoutExpired):
        raise PreservedUiEvidenceError("target-app manifest read could not complete") from None
    if completed.returncode != 0 or not 1 <= len(completed.stdout) <= MAX_BYTES:
        raise PreservedUiEvidenceError("target-app manifest read failed or exceeded its bound")
    fd = os.open(out, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
    with os.fdopen(fd, "wb") as stream:
        stream.write(completed.stdout)
        stream.flush()
        os.fsync(stream.fileno())
    try:
        value = json.loads(completed.stdout)
    except (ValueError, UnicodeDecodeError):
        raise PreservedUiEvidenceError("target-app manifest is invalid; private bytes retained") from None
    return validate_manifest(value, run)


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--serial", required=True)
    parser.add_argument("--run", required=True)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--adb", default=os.environ.get("ADB_BIN", "adb"))
    args = parser.parse_args()
    try:
        print(json.dumps(collect(args.adb, args.serial, args.run, args.out), sort_keys=True))
    except PreservedUiEvidenceError as failure:
        print("preserved UI manifest failed: " + str(failure), file=os.sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
