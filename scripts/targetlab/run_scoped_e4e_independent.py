#!/usr/bin/env python3
"""Freeze and execute current-authority E4e L2 arms; never award acceptance."""
import argparse
import json
import os
from pathlib import Path
import re
import subprocess
import time

from run_scoped_authority_fair20 import ROOT, GO, canonical, digest, source_snapshot, write_report


CONTRACTS = {
    "proxy_to_direct": ("e4e_independent_native_contract.json", "7f47ecf236b3fea43dedc0cc920f987ef065cdab6593a0f1f90d0ce6a751978a"),
    "direct_to_proxy": ("e4e_independent_native_reverse_contract.json", "2f9fdaabb1efb82672ee0c7fd18ceeb338174609c01b0d690c2ffcbd30821ef6"),
}
NEGATIVE_CONTRACT = ("e4e_independent_native_negative_contract.json", "cee6cdcccaecb2d7c112c598268801d604f4a4382ca0b92c58f1e401f4374d00")
NEGATIVE_SCENARIOS = ("equal_paths", "origin_limited", "application_limited")


def frozen_contract(direction, negative_scenario=None):
    if negative_scenario is not None:
        if direction != "proxy_to_direct" or negative_scenario not in NEGATIVE_SCENARIOS:
            raise ValueError("one original forward negative scenario required")
        name, expected = NEGATIVE_CONTRACT
    else:
        name, expected = CONTRACTS[direction]
    path = ROOT / "scripts" / name
    raw = path.read_bytes()
    if digest(raw) != expected:
        raise ValueError("original E4e contract bytes changed; do not refresh its hash")
    spec = json.loads(raw)
    return path, raw, spec


def clean_environment(args, directory, contract):
    # An inherited child selector can bypass the parent sample schedule. All
    # lab controls below are owned by this explicit invocation, not the shell.
    env = {key: value for key, value in os.environ.items()
           if not key.startswith(("NETPILOT_E4E_", "NETPILOT_TRANSFER_LAB_", "NETPILOT_SCOPED_REPEATED_RESOURCE"))}
    env.update(GOTOOLCHAIN="local", GOENV="off", GOFLAGS="", CGO_ENABLED="1", GOMAXPROCS="2",
               NETPILOT_E4E_CONTRACT=str(contract), NETPILOT_E4E_OUTPUT=str(directory),
               NETPILOT_E4E_DIRECTION=args.direction, NETPILOT_E4E_MODE=args.mode,
               NETPILOT_E4E_RUN_ID=args.run_id)
    if getattr(args, "negative_scenario", None) is not None:
        env["NETPILOT_E4E_NEGATIVE_SCENARIO"] = args.negative_scenario
    return env


def execute_workload(argv, *, cwd, env, stdin, stdout, stderr, receipt):
    with subprocess.Popen(argv, cwd=cwd, env=env, stdin=stdin, stdout=stdout, stderr=stderr) as process:
        write_report(receipt / "workload-started.json", {
            "actual_parent_pid": process.pid, "argv": argv, "observed_unix_ns": time.time_ns(),
            "accepted_full_batch": False})
        code = process.wait()
        return argparse.Namespace(returncode=code, actual_pid=process.pid)


def retain_failure(receipt, args, stage, error, compile_exit=None, run_exit=None):
    failed = {"kind": "scoped-e4e-orchestration-failure-v1", "run_id": args.run_id,
              "mode": args.mode, "direction": args.direction, "failed_stage": stage,
              "negative_scenario": getattr(args, "negative_scenario", None),
              "exception_type": type(error).__name__, "exception_message": str(error)[:1200],
              "compile": compile_exit, "run": run_exit, "orchestration_exit": 1,
              "source_equal": None, "binary_equal": None, "accepted_full_batch": False,
              "android_accepted": False, "whole_goal_complete": False}
    write_report(receipt / "actual-exits.json", failed)
    directory = receipt / "run"
    directory.mkdir(mode=0o700, exist_ok=True)
    write_report(directory / "source-preflight.json", failed)
    return 1


def run(args):
    if not re.fullmatch(r"[0-9a-f]{16}", args.run_id):
        raise ValueError("fresh 16-hex run identity required")
    receipt = args.receipt.resolve()
    if not receipt.is_relative_to((ROOT / "tmp").resolve()) or receipt.exists():
        raise ValueError("fresh absent repository tmp receipt required")
    negative_scenario = getattr(args, "negative_scenario", None)
    contract, contract_bytes, spec = frozen_contract(args.direction, negative_scenario)
    receipt.mkdir(mode=0o700, parents=False)
    directory = receipt / "run"
    env = clean_environment(args, directory, contract)
    try:
        version = subprocess.check_output([str(GO), "version"], env=env, text=True).strip()
        if version != "go version go1.25.5 linux/amd64":
            raise ValueError("frozen Go toolchain mismatch")
    except Exception as error:
        return retain_failure(receipt, args, "toolchain_query", error)
    try:
        before = source_snapshot()
    except Exception as error:
        return retain_failure(receipt, args, "initial_source_snapshot", error)
    binary = receipt / "scoped-e4e-native.test"
    compile_argv = [str(GO), "test", "-race", "-c", "-tags", "netpilot_transfer_lab", "-o", str(binary), "./mobile/mihomo"]
    write_report(receipt / "source-before.json", before)
    try:
        with (receipt / "compile.log").open("xb") as log:
            compiled = subprocess.run(compile_argv, cwd=ROOT, env=env, stdin=subprocess.DEVNULL,
                                      stdout=log, stderr=subprocess.STDOUT)
    except Exception as error:
        return retain_failure(receipt, args, "compile_start_or_wait", error)
    compile_finished = time.time_ns()
    try:
        after_compile = source_snapshot()
    except Exception as error:
        return retain_failure(receipt, args, "source_after_compile", error, compiled.returncode)
    if compiled.returncode or after_compile != before:
        write_report(receipt / "actual-exits.json", {
            "compile": compiled.returncode, "run": None, "source_equal": before == after_compile,
            "mode": args.mode, "direction": args.direction, "accepted_full_batch": False,
            "whole_goal_complete": False})
        write_report(receipt / "source-after.json", after_compile)
        return compiled.returncode or 1
    try:
        binary_before = digest(binary.read_bytes())
    except Exception as error:
        return retain_failure(receipt, args, "binary_before_read", error, compiled.returncode)
    test_name = "TestE4EIndependentNegativeNativeArms" if negative_scenario is not None else "TestE4EIndependentNativeArms"
    run_argv = [str(binary), "-test.run=^" + test_name + "$", "-test.v", "-test.timeout=52m"]
    started = time.time_ns()
    try:
        with (receipt / "run.log").open("xb") as log:
            executed = execute_workload(run_argv, cwd=ROOT, env=env, stdin=subprocess.DEVNULL,
                                        stdout=log, stderr=subprocess.STDOUT, receipt=receipt)
    except Exception as error:
        return retain_failure(receipt, args, "workload_start_or_wait", error, compiled.returncode)
    finished = time.time_ns()
    try:
        after = source_snapshot()
    except Exception as error:
        return retain_failure(receipt, args, "final_source_snapshot", error, compiled.returncode, executed.returncode)
    try:
        binary_after = digest(binary.read_bytes())
    except Exception as error:
        return retain_failure(receipt, args, "binary_after_read", error, compiled.returncode, executed.returncode)
    # Keep runner evidence even when the test failed before creating a manifest.
    directory.mkdir(mode=0o700, exist_ok=True)
    preflight = {
        "schema_version": 1, "kind": "scoped-e4e-actual-runner-v1", "run_id": args.run_id,
        "mode": args.mode, "direction": args.direction, "go_version": "go1.25.5", "goos": "linux",
        "negative_scenario": negative_scenario,
        "race_enabled": True, "compile_excluded": True, "compile_argv": compile_argv, "run_argv": run_argv,
        "actual_parent_pid": executed.actual_pid,
        "source_files": before, "source_before_sha256": digest(canonical(before)),
        "source_after_sha256": digest(canonical(after)), "test_binary": str(binary),
        "binary_sha256": binary_before, "binary_after_sha256": binary_after,
        "contract_path": str(contract), "contract_sha256": digest(contract_bytes),
        "planned_blocks": spec["paired_blocks"] if args.mode == "full" else 1,
        "minimum_valid_samples_per_arm_phase": spec["minimum_valid_samples_per_arm_phase"],
        "compile_finished_unix_ns": compile_finished, "run_started_unix_ns": started,
        "run_finished_unix_ns": finished, "parent_namespace": os.readlink("/proc/self/ns/net"),
        "compile_exit": compiled.returncode, "run_exit": executed.returncode,
        "accepted_full_batch": False, "android_accepted": False, "whole_goal_complete": False,
        "evidence_scope": "isolated Linux actual sockets; no Android TUN, public-network or full E4e acceptance",
    }
    write_report(directory / "source-preflight.json", preflight)
    write_report(receipt / "source-after.json", after)
    exits = {"compile": compiled.returncode, "run": executed.returncode, "source_equal": before == after,
             "binary_equal": binary_before == binary_after, "mode": args.mode, "direction": args.direction,
             "negative_scenario": negative_scenario,
             "accepted_full_batch": False, "whole_goal_complete": False}
    write_report(receipt / "actual-exits.json", exits)
    print(json.dumps({"receipt": str(receipt), **exits}))
    return executed.returncode if before == after and binary_before == binary_after else 1


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--receipt", type=Path, required=True)
    parser.add_argument("--run-id", required=True)
    parser.add_argument("--mode", choices=("smoke", "full"), required=True)
    parser.add_argument("--direction", choices=tuple(CONTRACTS), required=True)
    parser.add_argument("--negative-scenario", choices=NEGATIVE_SCENARIOS)
    return run(parser.parse_args())


if __name__ == "__main__":
    raise SystemExit(main())
