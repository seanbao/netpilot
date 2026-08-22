#!/usr/bin/env python3
"""Run one complete public host gate, or verify its source-bound receipt.

This is host validation evidence, not an APK, device or production-release pass.
The public source hash reproduces verify-local-no-device.sh byte for byte. A
second identity also binds validation inputs omitted by that older hash.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import stat
import subprocess
import sys
import time


SCHEMA = "netpilot.android-host-gate-evidence.v1"
IDENTITY_SCHEMA = "netpilot.host-validation-inputs.v1"
COMMAND = ("/usr/bin/make", "verify-local")
LOG_NAME = "host-gate.log"
RECEIPT_NAME = "receipt.json"
MAX_LOG_BYTES = 512 * 1024 * 1024
SHA = re.compile(r"[0-9a-f]{64}\Z")
RUN_ID = re.compile(r"verify-local-no-device\.[A-Za-z0-9]{6}\Z")

PUBLIC_FILES = (
    "Makefile", "go.mod", "go.sum", "ui/flutter/analysis_options.yaml",
    "ui/flutter/.metadata", "ui/flutter/pubspec.lock", "ui/flutter/pubspec.yaml",
    "ui/flutter/android/build.gradle.kts", "ui/flutter/android/gradlew",
    "ui/flutter/android/gradle/wrapper/gradle-wrapper.properties",
    "ui/flutter/android/settings.gradle.kts",
)
PUBLIC_TREES = (
    "cmd", "contracts", "fixtures", "internal", "mobile", "scripts",
    "third_party/mihomo", "ui/flutter/assets", "ui/flutter/lib",
    "ui/flutter/test", "ui/flutter/tool",
)
OPTIONAL_VALIDATION_INPUTS = (
    "docs", "README.md", "README_EN.md", "SOURCE.md", "LICENSE",
    "THIRD_PARTY_NOTICES.md", "NOTICE", "LEGAL.md", "PRIVACY.md", "CONTRIBUTING.md",
    ".gitignore", ".gitattributes",
    "netpilot-network-control-plane.md",
)
SELECTOR_ENV = (
    "MAKEFLAGS", "MFLAGS", "GNUMAKEFLAGS", "MAKEFILES", "MAKEOVERRIDES", "GOFLAGS",
    "NETPILOT_VERIFY_LOCAL_NO_DEVICE_ACTIVE",
    "NETPILOT_VERIFY_LOCAL_NO_DEVICE_SCRIPT_TEST_CHILD",
    "NETPILOT_VERIFY_LOCAL_BWRAP_BIN", "NETPILOT_VERIFY_LOCAL_TEST_HARNESS",
)


class HostGateError(RuntimeError):
    """A missing, stale, incomplete or inconsistent host verification receipt."""


def need(condition, label):
    if not condition:
        raise HostGateError(label)


def canonical_json(value):
    return (json.dumps(value, sort_keys=True, separators=(",", ":"), ensure_ascii=True) + "\n").encode()


def repository_root(path):
    path = Path(path).absolute()
    need(path == path.resolve() and path.is_dir(), "canonical_repository_root_required")
    return path


def file_identity(path):
    path = Path(path)
    before = path.lstat()
    need(stat.S_ISREG(before.st_mode), "regular_non_symbolic_input_required")
    digest, size = hashlib.sha256(), 0
    with path.open("rb") as stream:
        opened = os.fstat(stream.fileno())
        need((opened.st_dev, opened.st_ino) == (before.st_dev, before.st_ino), "input_replaced_before_read")
        for block in iter(lambda: stream.read(1024 * 1024), b""):
            digest.update(block)
            size += len(block)
        after = os.fstat(stream.fileno())
    last = path.lstat()
    def stamp(value):
        return (value.st_dev, value.st_ino, value.st_mode, value.st_size, value.st_mtime_ns, value.st_ctime_ns)
    need(stamp(before) == stamp(after) == stamp(last) and size == before.st_size,
         "input_changed_during_read")
    return {"sha256": digest.hexdigest(), "size": size, "mode": stat.S_IMODE(before.st_mode)}


def walk_files(root, relative, *, android=False):
    start = root / relative
    need(start.exists() and not start.is_symlink(), "required_validation_input_missing_or_symbolic")
    if start.is_file():
        return {relative}
    need(start.is_dir(), "validation_input_not_file_or_directory")
    result = set()
    for directory, names, files in os.walk(start, followlinks=False):
        parent = Path(directory)
        kept = []
        for name in names:
            candidate = parent / name
            parts = candidate.relative_to(start).parts
            excluded = (name in {".gradle", ".kotlin", "build"} or
                        any(parts[i:i + 2] == ("app", "libs") for i in range(len(parts) - 1))) if android else name == "__pycache__"
            if excluded:
                continue
            need(not candidate.is_symlink(), "symbolic_validation_directory")
            kept.append(name)
        names[:] = kept
        for name in files:
            if (android and name.endswith(".hprof")) or (not android and name.endswith((".pyc", ".pyo"))):
                continue
            candidate = parent / name
            need(not candidate.is_symlink() and candidate.is_file(), "nonregular_validation_file")
            result.add(candidate.relative_to(root).as_posix())
    return result


def checksum_line(name, digest):
    """GNU sha256sum -- filename format, including its escaped-name prefix."""
    raw = os.fsencode(name)
    escaped = any(value in raw for value in (b"\\", b"\n", b"\r"))
    if escaped:
        raw = raw.replace(b"\\", b"\\\\").replace(b"\n", b"\\n").replace(b"\r", b"\\r")
    return (b"\\" if escaped else b"") + digest.encode("ascii") + b"  " + raw + b"\n"


def current_identity(repo_root):
    root = repository_root(repo_root)
    public = set()
    for name in PUBLIC_FILES + PUBLIC_TREES:
        public.update(walk_files(root, name))
    public.update(walk_files(root, "ui/flutter/android", android=True))
    validation = public | walk_files(root, ".github")
    for name in OPTIONAL_VALIDATION_INPUTS:
        if (root / name).exists() or (root / name).is_symlink():
            validation.update(walk_files(root, name))
    need(0 < len(validation) <= 100_000, "validation_input_count_out_of_bounds")
    rows, source = [], hashlib.sha256()
    for name in sorted(validation, key=os.fsencode):
        identity = file_identity(root / name)
        rows.append({"path": name, **identity})
        if name in public:
            source.update(checksum_line(name, identity["sha256"]))
    return {
        "public_source_sha256": source.hexdigest(),
        "validation_inputs_sha256": hashlib.sha256(
            IDENTITY_SCHEMA.encode() + b"\0" + canonical_json(rows)).hexdigest(),
        "source_file_count": len(public), "validation_file_count": len(validation),
    }


def parse_gate_log(raw):
    need(isinstance(raw, bytes) and 0 < len(raw) <= MAX_LOG_BYTES and raw.endswith(b"\n") and b"\0" not in raw,
         "complete_bounded_gate_log_required")
    try:
        lines = raw.decode("utf-8").split("\n")
    except UnicodeDecodeError as error:
        raise HostGateError("gate_log_must_be_utf8") from error
    def one(key):
        matches = [(i, line[len(key) + 1:]) for i, line in enumerate(lines) if line.startswith(key + "=")]
        need(len(matches) == 1, "unique_" + key + "_required")
        return matches[0]
    start, start_value = one("verify_local_no_device_gate_start")
    # The assertion runs again at completion (and before Android work), so
    # validated can occur several times; the outer isolation declaration cannot.
    declared = [i for i, line in enumerate(lines) if line == "verify_local_no_device_isolation=linux_bubblewrap_v1"]
    validated = [i for i, line in enumerate(lines) if line == "verify_local_no_device_isolation=validated"]
    need(len(declared) == 1 and validated and all(
        not line.startswith("verify_local_no_device_isolation=") or line in {
            "verify_local_no_device_isolation=linux_bubblewrap_v1", "verify_local_no_device_isolation=validated"}
        for line in lines), "validated_public_bubblewrap_isolation_required")
    run, run_id = one("verify_local_no_device_run_id")
    source_start, first = one("verify_local_source_sha256_start")
    source_end, last = one("verify_local_source_sha256_end")
    complete, completion = one("verify_local_no_device_completion_gate")
    end, end_value = one("verify_local_no_device_gate_end")
    exit_at, exit_value = one("verify_local_no_device_gate_exit")
    need(start_value == end_value == "1" and exit_value == "0", "successful_complete_public_gate_required")
    need(RUN_ID.fullmatch(run_id) and completion == "netpilot-no-device-complete-v1:" + run_id,
         "completion_nonce_must_match_public_run")
    need(SHA.fullmatch(first) and first == last, "public_source_changed_during_gate")
    need(start < declared[0] < run < source_start < min(validated) <= max(validated) < complete < source_end < end < exit_at,
         "public_gate_marker_order_invalid")
    need(exit_at == len(lines) - 2, "public_gate_exit_must_close_log")
    need(not any(line.startswith("verify_local_no_device_completion_probe=") for line in lines),
         "probe_is_not_a_complete_host_gate")
    flags = [line.split("=", 1)[1] for line in lines if line.startswith("verify_local_no_device_go_flags=")]
    need(flags and all(value == "-p=1" for value in flags), "unselected_public_go_flags_required")
    return {"run_id": run_id, "completion_gate": completion, "public_source_sha256": first}


def read_json(path):
    need(file_identity(path)["size"] <= 1024 * 1024, "receipt_too_large")
    def pairs(items):
        result = {}
        for key, value in items:
            need(key not in result, "duplicate_receipt_key")
            result[key] = value
        return result
    try:
        return json.loads(Path(path).read_bytes(), object_pairs_hook=pairs,
                          parse_constant=lambda _: (_ for _ in ()).throw(HostGateError("nonfinite_receipt_number")))
    except (ValueError, UnicodeDecodeError) as error:
        raise HostGateError("invalid_receipt_json") from error


def _verify_receipt(repo_root: Path, evidence: Path) -> dict:
    root, path = repository_root(repo_root), Path(evidence).absolute()
    need(path == path.resolve(), "canonical_receipt_path_required")
    value = read_json(path)
    need(isinstance(value, dict) and set(value) == {
        "schema", "repo_root", "command", "identity_before", "identity_after", "log",
        "exit_code", "gate", "started_unix_ns", "finished_unix_ns", "verification_error"}, "receipt_fields_invalid")
    need(value["schema"] == SCHEMA and value["repo_root"] == str(root) and value["command"] == list(COMMAND),
         "exact_public_gate_receipt_required")
    need(type(value["exit_code"]) is int and value["exit_code"] == 0 and value["verification_error"] is None,
         "host_gate_process_did_not_succeed")
    need(type(value["started_unix_ns"]) is int and type(value["finished_unix_ns"]) is int and
         0 < value["started_unix_ns"] <= value["finished_unix_ns"], "gate_run_times_invalid")
    descriptor = value["log"]
    need(isinstance(descriptor, dict) and set(descriptor) == {"name", "sha256", "size"} and
         descriptor["name"] == LOG_NAME, "receipt_log_descriptor_invalid")
    log = path.parent / LOG_NAME
    actual = file_identity(log)
    need(type(descriptor["size"]) is int and actual["size"] <= MAX_LOG_BYTES and
         descriptor == {"name": LOG_NAME, "sha256": actual["sha256"], "size": actual["size"]}, "gate_log_changed")
    gate = parse_gate_log(log.read_bytes())
    need(value["gate"] == gate, "receipt_gate_summary_differs_from_log")
    identity = current_identity(root)
    need(value["identity_before"] == value["identity_after"] == identity and
         gate["public_source_sha256"] == identity["public_source_sha256"], "host_gate_source_or_validation_inputs_changed")
    return value


def verify_receipt(repo_root: Path, evidence: Path) -> dict:
    """Verify an existing receipt; never execute make or adopt an APK result."""
    try:
        return _verify_receipt(repo_root, evidence)
    except HostGateError:
        raise
    except (OSError, ValueError, TypeError, KeyError) as error:
        raise HostGateError("host_gate_evidence_unavailable_or_invalid") from error


def gate_environment(environment):
    need(not any(environment.get(name, "") for name in SELECTOR_ENV), "gate_selectors_or_test_overrides_forbidden")
    # No inherited make variables, Go flags, Python hooks, SDK overrides or
    # command lookup can replace the public gate's own curated environment.
    result = {key: environment[key] for key in ("HOME", "USER", "LOGNAME", "LANG", "LC_ALL", "TERM") if key in environment}
    result.update(PATH="/usr/bin:/bin", PYTHONDONTWRITEBYTECODE="1")
    return result


def run_gate(repo_root, out, *, runner=None, environment=None):
    root = repository_root(repo_root)
    selected_environment = gate_environment(os.environ if environment is None else environment)
    out = Path(out).absolute()
    need(out.parent.is_dir() and out.parent == out.parent.resolve() and not out.exists() and not out.is_symlink(),
         "fresh_canonical_evidence_directory_required")
    if out.is_relative_to(root):
        need(out.relative_to(root).parts[0] == "tmp", "evidence_must_not_change_validation_inputs")
    before = current_identity(root)
    out.mkdir(mode=0o700)
    log = out / LOG_NAME
    started, exit_code = time.time_ns(), None
    with log.open("xb") as stream:
        os.chmod(log, 0o600)
        result = (subprocess.run if runner is None else runner)(list(COMMAND), cwd=root,
            env=selected_environment, stdout=stream, stderr=subprocess.STDOUT, check=False)
        exit_code = result.returncode
        stream.flush()
        os.fsync(stream.fileno())
    need(type(exit_code) is int, "runner_exit_code_missing")
    after, error = None, None
    try:
        after = current_identity(root)
        gate = parse_gate_log(log.read_bytes())
        need(before == after and gate["public_source_sha256"] == before["public_source_sha256"],
             "host_gate_source_or_validation_inputs_changed")
    except (HostGateError, OSError) as failure:
        gate, error = None, str(failure) if isinstance(failure, HostGateError) else "validation_inputs_unavailable_after_gate"
    identity = file_identity(log)
    receipt = {"schema": SCHEMA, "repo_root": str(root), "command": list(COMMAND),
        "identity_before": before, "identity_after": after, "exit_code": exit_code, "gate": gate,
        "log": {"name": LOG_NAME, "sha256": identity["sha256"], "size": identity["size"]},
        "started_unix_ns": started, "finished_unix_ns": time.time_ns(), "verification_error": error}
    path = out / RECEIPT_NAME
    with path.open("xb") as stream:
        os.chmod(path, 0o600)
        stream.write(canonical_json(receipt))
        stream.flush()
        os.fsync(stream.fileno())
    verify_receipt(root, path)
    return path


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="mode", required=True)
    for mode in ("run", "verify"):
        child = commands.add_parser(mode)
        child.add_argument("--repo-root", type=Path, required=True)
        child.add_argument("--out" if mode == "run" else "--evidence", type=Path, required=True)
    args = parser.parse_args(argv)
    try:
        path = run_gate(args.repo_root, args.out) if args.mode == "run" else args.evidence
        if args.mode == "verify":
            verify_receipt(args.repo_root, path)
    except (HostGateError, OSError, ValueError, TypeError, KeyError) as error:
        label = str(error) if isinstance(error, HostGateError) else "host_gate_input_or_runner_unavailable"
        print("android_host_gate=failed:" + label, file=sys.stderr)
        return 1
    print("android_host_gate=verified")
    print("android_host_gate_receipt=" + str(path))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
