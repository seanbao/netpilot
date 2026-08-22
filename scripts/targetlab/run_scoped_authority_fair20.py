#!/usr/bin/env python3
"""Build, freeze and run the current-grant L2 experiment; never award acceptance."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import time

ROOT = Path(__file__).resolve().parents[2]
GO = Path("/usr/local/go/bin/go")
SOURCE_DIRS = ("cmd", "internal", "mobile", "third_party/mihomo", "contracts/netpilot/v1", "fixtures", "scripts")


def digest(data):
    return hashlib.sha256(data).hexdigest()


def canonical(value):
    encoded = json.dumps(value, ensure_ascii=False, separators=(",", ":"), sort_keys=True)
    for source, escaped in (("<", r"\u003c"), (">", r"\u003e"), ("&", r"\u0026"), ("\u2028", r"\u2028"), ("\u2029", r"\u2029")):
        encoded = encoded.replace(source, escaped)
    return encoded.encode()


def source_snapshot():
    paths = {ROOT / "go.mod", ROOT / "go.sum"}
    for name in SOURCE_DIRS:
        for path in (ROOT / name).rglob("*"):
            if "__pycache__" in path.parts or path.suffix in (".pyc", ".pyo"):
                continue
            if path.is_symlink():
                raise ValueError("source symlink requires explicit audit")
            if path.is_file():
                paths.add(path)
    return [{"path": path.relative_to(ROOT).as_posix(), "sha256": digest(path.read_bytes())}
            for path in sorted(paths)]


def write_report(path, value):
    temporary = path.with_name(path.name + ".pending")
    with temporary.open("xb") as output:
        os.chmod(temporary, 0o600)
        output.write(canonical(value))
        output.flush()
        os.fsync(output.fileno())
    os.replace(temporary, path)


def run(args):
    receipt = args.receipt.resolve()
    if not receipt.is_relative_to((ROOT / "tmp").resolve()) or receipt.exists():
        raise ValueError("fresh exact repository tmp receipt required")
    if not re.fullmatch(r"[0-9a-f]{16}", args.run_id):
        raise ValueError("fresh16hex run identity required")
    receipt.mkdir(mode=0o700, parents=False)
    env = dict(os.environ, GOTOOLCHAIN="local", CGO_ENABLED="1", GOMAXPROCS="2")
    version = subprocess.check_output([str(GO), "version"], env=env, text=True).strip()
    if version != "go version go1.25.5 linux/amd64":
        raise ValueError("frozen Go toolchain mismatch")
    before = source_snapshot()
    binary = receipt / "fair20-native.test"
    with (receipt / "compile.log").open("xb") as log:
        compiled = subprocess.run([str(GO), "test", "-c", "-tags", "netpilot_transfer_lab", "-o", str(binary), "./mobile/mihomo"], cwd=ROOT, env=env, stdout=log, stderr=subprocess.STDOUT)
    compile_finished = time.time_ns()
    if compiled.returncode:
        write_report(receipt / "compile-failed.json", {"exit": compiled.returncode, "compiled": False})
        return compiled.returncode
    if source_snapshot() != before:
        raise ValueError("source changed during actual compile")
    directory = receipt / "run"
    env.update(NETPILOT_FAIR20_CONTRACT=str(args.contract.resolve()), NETPILOT_FAIR20_EXTENSION=str(args.extension.resolve()),
               NETPILOT_FAIR20_MODE=args.mode, NETPILOT_FAIR20_OUTPUT=str(directory), NETPILOT_FAIR20_RUN_ID=args.run_id)
    started = time.time_ns()
    with (receipt / "run.log").open("xb") as log:
        executed = subprocess.run([str(binary), "-test.run=^TestScopedAuthorityFair20IndependentNativeArms$", "-test.v", "-test.timeout=4h5m"], cwd=ROOT, env=env, stdout=log, stderr=subprocess.STDOUT)
    finished = time.time_ns()
    after = source_snapshot()
    children = []
    if (directory / "summary.json").is_file():
        summary = json.loads((directory / "summary.json").read_bytes())
        for entry in summary["results"]:
            arm_directory = directory / f'{entry["scenario"]}-{entry["block"]}' / entry["arm"]
            if not (arm_directory / "result.json").is_file():
                continue
            arm = json.loads((arm_directory / "result.json").read_bytes())
            process = json.loads((arm_directory / f'child-process-{entry["arm"]}.json').read_bytes())
            if process["pid"] != arm["ActualPID"]:
                raise ValueError("actual child process identity differs")
            children.append({"scenario": entry["scenario"], "block": entry["block"], "arm": entry["arm"],
                             "pid": process["pid"], "exit": process["exit"], "argv": process["argv"],
                             "argv_isolated": process["argv"][:5], "namespace": arm["ActualNamespace"],
                             "interfaces": arm["ActualInterfaces"], "owned_ipv4": sorted(arm["ActualIPv4"])})
    preflight = {"schema_version": 1, "mode": args.mode, "go_version": "go1.25.5", "goos": "linux", "compile_excluded": True,
                 "source_files": before, "source_before_sha256": digest(canonical(before)), "source_after_sha256": digest(canonical(after)),
                 "test_binary": str(binary), "binary_sha256": digest(binary.read_bytes()),
                 "compile_finished_unix_ns": compile_finished, "run_started_unix_ns": started, "run_finished_unix_ns": finished,
                 "parent_namespace": os.readlink("/proc/self/ns/net"), "children": children,
                 "run_exit": executed.returncode, "accepted_full_batch": False}
    write_report(directory / "source-preflight.json", preflight)
    write_report(receipt / "actual-exits.json", {"compile": compiled.returncode, "run": executed.returncode, "source_equal": before == after,
                                               "mode": args.mode, "accepted_full_batch": False})
    print(json.dumps({"receipt": str(receipt), "compile": compiled.returncode, "run": executed.returncode, "source_equal": before == after,
                      "actual_children": len(children), "accepted_full_batch": False}))
    return executed.returncode if before == after else 1


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--receipt", type=Path, required=True)
    parser.add_argument("--run-id", required=True)
    parser.add_argument("--mode", choices=("smoke", "full"), required=True)
    parser.add_argument("--contract", type=Path, required=True)
    parser.add_argument("--extension", type=Path, required=True)
    args = parser.parse_args()
    return run(args)


if __name__ == "__main__":
    raise SystemExit(main())
