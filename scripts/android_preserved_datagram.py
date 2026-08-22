#!/usr/bin/env python3
"""Owned IPv4 LAN datagram run and separate strict receipt verification.

The operator starts/calibrates targetlab on a genuinely reachable LAN address.
This tool never changes routes, firewall, SSH, tethering, VPN appops or installed
packages, and never uses adb reverse. Android owns only its UUID fixture Profile;
the external shell-UID client uses ordinary UDP/QUIC sockets. The run phase does
not award acceptance before the operator closes the server and supplies its
final independent protocol-evidence.json to verify. Failed runs are never replayed.
"""
from __future__ import annotations

import argparse
import hashlib
import importlib.util
import ipaddress
import json
import os
from pathlib import Path
import re
import shlex
import struct
import subprocess
import time
import traceback
from urllib.parse import urlsplit

try:
    from scripts.android_debug_build_evidence import canonical_source_identity
    from scripts.android_upgrade_retention import MAX_ARCHIVE, capture, verify_runtime_retention
    from scripts.android_host_gate_evidence import verify_receipt
    from scripts.android_instrumentation_quiet import assert_quiet, diagnostic_tar
except ModuleNotFoundError:
    from android_debug_build_evidence import canonical_source_identity
    from android_upgrade_retention import MAX_ARCHIVE, capture, verify_runtime_retention
    from android_host_gate_evidence import verify_receipt
    from android_instrumentation_quiet import assert_quiet, diagnostic_tar

ROOT = Path(__file__).resolve().parents[1]
PACKAGE = "app.netpilot.android"
RUN = re.compile(r"[0-9a-f]{16}")
SERIAL = re.compile(r"[A-Za-z0-9][A-Za-z0-9._:-]{0,127}")
RFC1918 = tuple(ipaddress.ip_network(value) for value in ("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"))
CLIENT_NAMES = [f"client-{phase}-{name}-{protocol}.json" for phase in ("cold", "warm")
                for name in ("alpha", "beta") for protocol in ("udp_receipt", "http3_quic")]


class DatagramGateError(RuntimeError):
    pass


def need(condition, label):
    if not condition:
        raise DatagramGateError(label)


def sha(raw):
    return hashlib.sha256(raw).hexdigest()


def read(path, limit=4 * 1024 * 1024):
    need(path.is_file() and not path.is_symlink() and 0 < path.stat().st_size <= limit, "bounded_regular_input_required")
    return path.read_bytes()


def write(path, raw):
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
    with os.fdopen(fd, "wb") as stream:
        stream.write(raw); stream.flush(); os.fsync(stream.fileno())


def encoded(value):
    return (json.dumps(value, sort_keys=True, indent=2) + "\n").encode()


def failure_detail(error, stage):
    # Locations only: no locals, source lines, JSON document or raw payload.
    frames = traceback.extract_tb(error.__traceback__, limit=12)
    detail = {"type": type(error).__name__[:128], "message": str(error)[:1024], "stage": stage[:64],
              "traceback": [{"path": frame.filename[:512], "line": frame.lineno,
                             "function": frame.name[:128]} for frame in frames]}
    while len(encoded(detail)) > 16 * 1024:
        detail["traceback"].pop(0)
    return detail


def manifest_inputs(raw, run):
    need(RUN.fullmatch(run) is not None and len(raw) <= 256 * 1024, "exact_bounded_manifest_run_required")
    manifest = json.loads(raw)
    version = manifest.get("schema_version")
    need(manifest.get("run_id") == run and type(version) is int and version == 1, "extended_manifest_identity_required")
    need(not manifest.get("protocol_proxy_alias_ipv4"), "initial_preserved_slice_uses_original_rules_without_scoped_learning_alias")
    addresses = []
    for key in ("dns_addresses", "socks5_addresses"):
        endpoint = urlsplit("//" + manifest[key]["ipv4"])
        need(not endpoint.username and not endpoint.password and not endpoint.path and
             endpoint.port is not None and 0 < endpoint.port <= 65535, "numeric_LAN_control_endpoint_required")
        address = ipaddress.ip_address(endpoint.hostname)
        need(address.version == 4 and any(address in network for network in RFC1918), "actual_RFC1918_LAN_control_required_no_ADB_reverse")
        addresses.append(address)
    need(addresses[0] == addresses[1], "one_explicit_owned_LAN_peer_required")
    selected = [row for row in manifest["protocol_targets"] if row.get("scope") == "business" and
                row.get("address_family") == "ipv4" and row.get("name") in ("alpha", "beta") and
                row.get("protocol") in ("udp_receipt", "http3_quic")]
    expected = {(name, protocol) for name in ("alpha", "beta") for protocol in ("udp_receipt", "http3_quic")}
    need(len(selected) == 4 and {(row["name"], row["protocol"]) for row in selected} == expected,
         "exact_four_original_rule_datagram_targets_required")
    for row in selected:
        uri = urlsplit(row["url"])
        host = f'{row["name"]}.business.{row["protocol"].replace("_", "-")}.ipv4.{run}.targetlab.test'
        need(uri.scheme == ("udp" if row["protocol"] == "udp_receipt" else "https") and
             uri.hostname == host and uri.port is not None and 0 < uri.port <= 65535 and not uri.username and
             not uri.password and not uri.path and not uri.query and not uri.fragment,
             "exact_run_owned_business_authority_required")
        need(ipaddress.ip_address(row["advertise_ip"]) == addresses[0], "business_destination_differs_from_owned_LAN_peer")
    return manifest


def build_values(path):
    values = {}
    for line in read(path).decode().splitlines():
        if "=" in line:
            key, value = line.split("=", 1)
            need(key not in values, "duplicate_build_evidence_key")
            values[key] = value
    need(re.fullmatch(r"[0-9a-f]{64}", values.get("source_sha256", "")) is not None, "canonical_source_build_evidence_required")
    return values


def client_identity(binary, proof, expected_source):
    raw = read(binary, 128 * 1024 * 1024)
    need(raw[:5] == b"\x7fELF\x02" and raw[5] == 1 and len(raw) >= 20 and struct.unpack("<H", raw[18:20])[0] == 183,
         "Android_ARM64_ELF_workload_required")
    need(proof.get("source_sha256") == expected_source and proof.get("binary_sha256") == sha(raw) and
         proof.get("goos") == "android" and proof.get("goarch") == "arm64" and proof.get("status") == "built",
         "same_source_external_workload_build_proof_required")
    return raw


def module(name, path):
    spec = importlib.util.spec_from_file_location(name, path)
    need(spec is not None and spec.loader is not None, "required_existing_gate_module_unavailable")
    value = importlib.util.module_from_spec(spec); spec.loader.exec_module(value)
    return value


class Device:
    def __init__(self, adb, serial, private):
        need(SERIAL.fullmatch(serial) is not None, "explicit_safe_device_serial_required")
        self.prefix = [adb, "-s", serial]; self.private = private; self.sequence = 0

    def call(self, arguments, *, body=None, timeout=15, optional=False):
        completed = subprocess.run(self.prefix + arguments, input=body, stdout=subprocess.PIPE,
                                   stderr=subprocess.PIPE, timeout=timeout, check=False)
        need(len(completed.stdout) <= 4 * 1024 * 1024, "bounded_device_reply_required")
        if completed.returncode != 0 and not optional:
            raise DatagramGateError("device_command_failed_no_mutation_replay")
        return completed

    def private_read(self, run, name, optional=False):
        need(RUN.fullmatch(run) is not None and re.fullmatch(r"(?:ready|warm-ready|android-report|client-results|cold-results)\.json", name),
             "exact_run_owned_read_required")
        path = f"files/datagramlab/{run}/{name}"
        absent = f"netpilot_owned_absent={path}\n".encode()
        # exec-out can report rc0 with cat's error on stdout. Shell protocol
        # carries the remote exit code; only this exact owned absence is pending.
        script = (f"for directory in files files/datagramlab files/datagramlab/{run}; do "
                  '[ ! -L "$directory" ] && [ -d "$directory" ] && '
                  '[ -r "$directory" ] && [ -x "$directory" ] || exit 45; done; '
                  f"file={shlex.quote(path)}; "
                  '[ ! -L "$file" ] || exit 45; '
                  f'if [ ! -e "$file" ]; then printf \'%s\\n\' {shlex.quote(absent.decode().rstrip())}; exit 44; fi; '
                  '[ -f "$file" ] && [ -r "$file" ] || exit 45; cat "$file"')
        result = self.call(["shell", "-T", "run-as " + PACKAGE + " sh -ec " + shlex.quote(script)], optional=True)
        try:
            need(len(result.stderr) <= 4 * 1024 * 1024, "bounded_owned_read_error_required")
            if result.returncode == 44 and result.stdout == absent and not result.stderr:
                need(optional, "required_owned_checkpoint_missing")
                return None
            need(result.returncode == 0 and not result.stderr, "run_owned_file_read_failed")
            value = json.loads(result.stdout)
            need(isinstance(value, list if name in ("client-results.json", "cold-results.json") else dict),
                 "owned_checkpoint_JSON_shape_invalid")
        except Exception as error:
            self.sequence += 1
            try:
                stem = f"private-read-failure-{self.sequence:04d}-{name}"
                write(self.private / (stem + ".stdout"), result.stdout)
                write(self.private / (stem + ".stderr"), result.stderr[:4 * 1024 * 1024])
            except Exception as retention_error:
                raise error from retention_error
            raise
        return result.stdout

    def stage_file(self, run, name, body, *, fresh_run=False):
        need(RUN.fullmatch(run) is not None and name in ("manifest.json", "cold-results.json", "client-results.json"),
             "exact_run_owned_stage_required")
        need(0 < len(body) <= 2 * 1024 * 1024, "bounded_stage_body_required")
        base = f"files/datagramlab/{run}"
        setup = (f"test ! -L files; test ! -L files/datagramlab; mkdir -p files/datagramlab; mkdir {base}; "
                 if fresh_run else f"test -d {base}; test ! -L {base}; ")
        script = ("umask 077; " + setup + f"test ! -e {base}/{name}; test ! -L {base}/{name}; "
                  f"test ! -e {base}/{name}.pending; cat > {base}/{name}.pending; mv {base}/{name}.pending {base}/{name}")
        self.call(["shell", "-T", "run-as app.netpilot.android sh -ec " + shlex.quote(script)], body=body)
        observed = self.call(["exec-out", "run-as", PACKAGE, "cat", base + "/" + name]).stdout
        need(observed == body, "owned_staged_bytes_readback_changed")

    def preflight(self, label):
        # Instrumentation can restart its target before the typed test runs.
        # Establish physical quiet from system reads first, never from that test.
        assert_quiet(self.prefix[0], self.prefix[2], self.private / ('quiet-' + label))
        args = ["shell", "am", "instrument", "-w", "-r", "-e", "netpilotPreservedUiPreflight", "true", "-e", "class",
                "app.netpilot.android.PreservedPhysicalUiAuthorizationInstrumentedTest#proveStoppedOwnerAndEmptyPendingSlotBeforePrivateCapture",
                "app.netpilot.android.test/androidx.test.runner.AndroidJUnitRunner"]
        result = self.call(args, timeout=60)
        write(self.private / (label + ".txt"), result.stdout + result.stderr)
        need(instrumentation_passed(result.stdout) and b"netpilot_preserved_ui_preflight=passed" in result.stdout,
             "stopped_owner_and_empty_user_pending_precondition_unproven")
        need(b"netpilot_preserved_vpn_permission=granted" in result.stdout,
             "external_condition_actual_VPN_permission_required_no_permission_reset_or_grant")


def instrumentation_passed(raw):
    return (len(re.findall(rb"(?m)^OK \(1 test\)\r?$", raw)) == 1 and
            len(re.findall(rb"(?m)^INSTRUMENTATION_CODE: -1\r?$", raw)) == 1 and not any(
                marker in raw for marker in (b"FAILURES!!!", b"INSTRUMENTATION_FAILED", b"INSTRUMENTATION_ABORTED")))


def checked_command(argv, log, *, timeout=120, env=None):
    with log.open("xb") as output:
        os.chmod(log, 0o600)
        result = subprocess.run(argv, cwd=ROOT, stdout=output, stderr=subprocess.STDOUT, env=env, timeout=timeout, check=False)
    need(result.returncode == 0, "existing_source_or_installed_artifact_gate_failed")


def retain_failure_diagnostic(args, private, error, stage, secondary=()):
    """Keep the first error and a live read-only TAR; never start another test."""
    write(private / "failure-primary.json", encoded(failure_detail(error, stage)))
    for index, (later, later_stage) in enumerate(secondary, 1):
        write(private / f"failure-secondary-{index:02d}.json", encoded(failure_detail(later, later_stage)))
    try:
        diagnostic_tar(args.adb, args.serial, private / "failure-live-diagnostic")
    except Exception as capture_error:
        write(private / "failure-diagnostic-capture.json", encoded(failure_detail(
            capture_error, "readonly_unstable_TAR_capture")))


def wait_owned(device, run, name, instrument, seconds):
    until = time.monotonic() + seconds
    while time.monotonic() < until:
        raw = device.private_read(run, name, optional=True)
        if raw is not None:
            return raw
        need(instrument.poll() is None, "instrumentation_ended_before_owned_checkpoint")
        time.sleep(0.25)
    raise DatagramGateError("owned_checkpoint_wait_exhausted_no_replay")


def run_case(args):
    # Finish the long, isolated host gate BEFORE starting the short-lived LAN
    # peer. Its original log and all current validation inputs are rechecked.
    host_gate = verify_receipt(ROOT, args.host_gate_evidence)
    need(not args.out.exists() and not args.out.is_symlink(), "fresh_evidence_directory_required")
    args.out.mkdir(parents=True, mode=0o700); private = args.out / ".private"; private.mkdir(mode=0o700)
    source = build_values(args.build_evidence)
    manifest_raw = read(args.server_directory / "manifest.json", 256 * 1024)
    manifest = manifest_inputs(manifest_raw, args.run)
    for name in ("calibration.json", "protocol-calibration.json"):
        raw = read(args.server_directory / name)
        value = json.loads(raw)
        need(value.get("run_id") == args.run and value.get("passed") is True, "owned_server_host_calibration_required_not_device_reachability")
        write(private / name, raw)
    client_proof = json.loads(read(args.client_build_evidence))
    client = client_identity(args.client_binary, client_proof, source["source_sha256"])
    write(private / "manifest.json", manifest_raw); write(private / "client-build.json", encoded(client_proof))
    write(private / "candidate-build-evidence.txt", read(args.build_evidence))
    write(private / "host-gate-receipt.json", encoded(host_gate))
    checked_command(["python3", "scripts/android_debug_build_evidence.py", "verify", "--repo-root", str(ROOT),
        "--evidence", str(args.build_evidence), "--aar-abi", "arm64-v8a", "--target-platform", "android-arm64", "--split-per-abi",
        "--aar", str(args.aar), "--app-apk", str(args.app_apk), "--test-apk", str(args.test_apk)], private / "build-evidence.txt")
    env = dict(os.environ, ADB_BIN=args.adb, ANDROID_INSTALLED_APK_HASH_MAX_ATTEMPTS="1")
    for package, artifact, label in ((PACKAGE, args.app_apk, "app"), (PACKAGE + ".test", args.test_apk, "test")):
        checked_command([str(ROOT / "scripts/assert_android_installed_apk_contract.sh"), "--serial", args.serial,
            "--apk", str(artifact), "--package", package, "--out", str(private / (label + "-installed.txt"))],
            private / (label + "-installed.log"), env=env)
    device = Device(args.adb, args.serial, private)
    need(not (args.server_directory / "cleanup.json").exists(), "peer_already_closed_before_device_run_new_run_required")
    checked_command([str(ROOT / "scripts/assert_android_device_contract.sh"), "--serial", args.serial,
        "--expected-api", str(args.expected_api), "--expected-abi", "arm64-v8a",
        "--out", str(private / "device-before.txt")], private / "device-before.log", env=env)
    device.call(["get-state"])
    api = device.call(["shell", "getprop", "ro.build.version.sdk"]).stdout.decode().strip()
    abi = device.call(["shell", "getprop", "ro.product.cpu.abi"]).stdout.decode().strip()
    need(api == str(args.expected_api) and abi == "arm64-v8a", "explicit_reference_API_ARM64_required")
    boot = device.call(["exec-out", "cat", "/proc/sys/kernel/random/boot_id"]).stdout.strip()
    device.preflight("before-preflight")
    before = capture(args.adb, args.serial, private / "before-data.tar")
    write(private / "before-retention.json", encoded(before))
    # Fresh paths contain only this run's manifest/client; failed older runs are
    # retained and cannot be resumed or replaced through a new run invocation.
    remote = f"/data/local/tmp/netpilot-datagram-{args.run}"
    device.call(["shell", "-T", "sh -ec " + shlex.quote(f"umask 077; mkdir {remote}")])
    for name, raw in (("client", client), ("manifest.json", manifest_raw)):
        script = f"umask 077; test ! -e {remote}/{name}; cat > {remote}/{name}; chmod {'700' if name == 'client' else '600'} {remote}/{name}"
        device.call(["shell", "-T", "sh -ec " + shlex.quote(script)], body=raw)
        observed = device.call(["shell", "sha256sum", remote + "/" + name]).stdout.decode().split()[0]
        need(observed == sha(raw), "external_workload_staged_hash_differs")
    device.stage_file(args.run, "manifest.json", manifest_raw, fresh_run=True)
    app_sha, test_sha = sha(read(args.app_apk, 512 * 1024 * 1024)), sha(read(args.test_apk, 512 * 1024 * 1024))
    state = {"run": args.run, "source_sha256": source["source_sha256"], "app_apk_sha256": app_sha,
             "test_apk_sha256": test_sha, "manifest_sha256": sha(manifest_raw), "client_sha256": sha(client),
             "device_api": int(api), "device_abi": abi, "boot_id_sha256": sha(boot),
             "host_gate_run_id": host_gate["gate"]["run_id"],
             "host_gate_log_sha256": host_gate["log"]["sha256"],
             "host_validation_inputs_sha256": host_gate["identity_after"]["validation_inputs_sha256"],
             "run_status": "staged_pending_workload_launch", "instrumentation_launched": False,
             "receipt_join": "not_run", "full_l4a_l4b_acceptance": False}
    write(args.out / "started.json", encoded(state))
    instrument_log = (private / "instrumentation.txt").open("xb"); os.chmod(private / "instrumentation.txt", 0o600)
    command = device.prefix + ["shell", "am", "instrument", "-w", "-r", "-e", "netpilotDatagramVpn", "true",
        "-e", "netpilotDatagramRun", args.run, "-e", "netpilotDatagramManifestSha256", sha(manifest_raw),
        "-e", "netpilotDatagramApkSha256", app_sha, "-e", "netpilotDatagramFamily", "ipv4",
        "-e", "netpilotDatagramControlFamily", "ipv4", "-e", "netpilotDatagramAddressScope", "lan-ula",
        "-e", "class", "app.netpilot.android.AndroidDatagramVpnInstrumentedTest#externalDatagramsTraverseTheRealSystemVpn",
        "app.netpilot.android.test/androidx.test.runner.AndroidJUnitRunner"]
    try:
        assert_quiet(args.adb, args.serial, private / "quiet-before-workload")
    except Exception as error:
        instrument_log.close()
        retain_failure_diagnostic(args, private, error, "before_workload_system_quiet")
        raise
    try:
        instrument = subprocess.Popen(command, stdout=instrument_log, stderr=subprocess.STDOUT)
    except Exception as error:
        instrument_log.close()
        retain_failure_diagnostic(args, private, error, "workload_process_launch")
        raise
    state["instrumentation_launched"] = True
    rows = []; failure = None; failure_stage = None; secondary = []; ready = False
    def remember(error, stage):
        nonlocal failure, failure_stage
        if failure is None: failure, failure_stage = error, stage
        else: secondary.append((error, stage))
    stage = "workload_launch_receipt"
    try:
        write(private / "workload-launch.json", encoded({"command": command,
            "actual_host_adb_process_pid": instrument.pid, "instrumentation_launched": True,
            "recorded_unix_ns": time.time_ns(), "completion_or_Android_acceptance_established": False}))
        stage = "ready_checkpoint"
        announced = json.loads(wait_owned(device, args.run, "ready.json", instrument, 120))
        need(announced.get("run_id") == args.run and announced.get("dns") == "172.19.0.2:53" and
             announced.get("address_family") == announced.get("control_family") == "ipv4" and
             announced.get("learning_expected") is False, "actual_original_rule_VPN_ready_checkpoint_required")
        ready = True
        for phase in ("cold", "warm"):
            if phase == "warm":
                stage = "warm_checkpoint"
                warm = json.loads(wait_owned(device, args.run, "warm-ready.json", instrument, 30))
                need(warm.get("run_id") == args.run and warm.get("learning_expected") is False,
                     "actual_warm_phase_checkpoint_required")
            for name in ("alpha", "beta"):
                for protocol in ("udp_receipt", "http3_quic"):
                    stage = f"{phase}_external_workload"
                    result = device.call(["shell", remote + "/client", "-manifest", remote + "/manifest.json",
                        "-dns", announced["dns"], "-target", name, "-protocol", protocol, "-family", "ipv4"],
                        timeout=40, optional=True)
                    write(private / f"client-{phase}-{name}-{protocol}.json", result.stdout)
                    row = json.loads(result.stdout)
                    need(result.returncode == 0 and row.get("passed") is True and row.get("run_id") == args.run and
                         row.get("manifest_sha256") == sha(manifest_raw) and row.get("uid") == 2000,
                         "ordinary_external_workload_failed_no_request_retry")
                    rows.append(row)
            if phase == "cold":
                stage = "cold_result_publication"
                device.stage_file(args.run, "cold-results.json", encoded(rows))
    except Exception as error:
        remember(error, stage)
    finally:
        # A partial result intentionally fails Android's exact count assertion
        # promptly, letting its original finally Stop/delete only its own Profile.
        if ready and instrument.poll() is None:
            try:
                device.stage_file(args.run, "client-results.json", encoded(rows))
            except Exception as error:
                remember(error, "partial_result_publication")
        try:
            instrument.wait(timeout=240)
        except subprocess.TimeoutExpired:
            remember(DatagramGateError("instrumentation_outcome_unknown_original_checkpoint_retained"), "instrumentation_wait")
        except Exception as error: remember(error, "instrumentation_wait")
        try: instrument_log.close()
        except Exception as error: remember(error, "instrumentation_log_close")
    try:
        need(instrument.poll() == 0 and instrumentation_passed(read(private / "instrumentation.txt")),
             "instrumentation_did_not_complete_with_one_passed_test_owned_checkpoint_retained")
    except Exception as error: remember(error, "instrumentation_outcome")
    try:
        raw_report = device.private_read(args.run, "android-report.json", optional=True)
        if raw_report is not None: write(private / "android-report.json", raw_report)
        need(raw_report is not None, "actual_Android_report_missing")
        report = json.loads(raw_report)
    except Exception as error: remember(error, "android_report_read")
    if failure is None:
        try:
            need(report.get("passed") is True and report.get("temporary_deleted") is True and
                 report.get("original_profiles_policy_preferences_and_pending_preserved") is True,
                 "Android_owned_cleanup_and_original_data_proof_missing")
        except Exception as error: remember(error, "android_owned_cleanup")
    if failure is not None:
        try:
            retain_failure_diagnostic(args, private, failure, failure_stage, secondary)
        except Exception as retention_error:
            raise failure from retention_error
        raise failure
    try:
        device.preflight("after-preflight")
        after = capture(args.adb, args.serial, private / "after-data.tar")
        write(private / "after-retention.json", encoded(after))
        verify_runtime_retention(before, after, app_sha)
        need(device.call(["exec-out", "cat", "/proc/sys/kernel/random/boot_id"]).stdout.strip() == boot,
             "device_rebooted_during_owned_runtime_slice")
        for package, artifact, label in ((PACKAGE, args.app_apk, "app"), (PACKAGE + ".test", args.test_apk, "test")):
            checked_command([str(ROOT / "scripts/assert_android_installed_apk_contract.sh"), "--serial", args.serial,
                "--apk", str(artifact), "--package", package, "--out", str(private / (label + "-installed-after.txt"))],
                private / (label + "-installed-after.log"), env=env)
        checked_command([str(ROOT / "scripts/assert_android_device_contract.sh"), "--serial", args.serial,
            "--expected-api", str(args.expected_api), "--expected-abi", "arm64-v8a",
            "--same-as", str(private / "device-before.txt"), "--out", str(private / "device-after.txt")],
            private / "device-after.log", env=env)
        # Delete only the two exact shell-owned temporary files whose full hashes
        # were read back above. App-private checkpoints remain as acceptance evidence.
        for name, raw in (("client", client), ("manifest.json", manifest_raw)):
            observed = device.call(["shell", "sha256sum", remote + "/" + name]).stdout.decode().split()[0]
            need(observed == sha(raw), "shell_fixture_changed_refuse_cleanup")
        cleanup = (f"test ! -L {remote}; test \"$(find {remote} -mindepth 1 -maxdepth 1 | wc -l)\" -eq 2; "
                   f"rm {remote}/client {remote}/manifest.json; rmdir {remote}")
        device.call(["shell", "-T", "sh -ec " + shlex.quote(cleanup)])
        verify_receipt(ROOT, args.host_gate_evidence)
    except Exception as error:
        retain_failure_diagnostic(args, private, error, "after_workload_retention_or_owned_cleanup")
        raise
    state.update(run_status="completed_pending_independent_peer_join", strict_runtime_retention="passed",
                 external_workloads=8, android_owned_profile_cleanup="passed")
    write(args.out / "run-result.json", encoded(state))
    print(json.dumps(state, sort_keys=True))


def verify_case(args):
    state = json.loads(read(args.out / "run-result.json"))
    private = args.out / ".private"
    need(state.get("run_status") == "completed_pending_independent_peer_join" and state.get("run") == args.run,
         "completed_original_run_required_no_device_replay")
    source = build_values(private / "candidate-build-evidence.txt")
    need(source.get("source_sha256") == state.get("source_sha256") and
         source.get("app_apk_sha256") == state.get("app_apk_sha256") and
         source.get("test_apk_sha256") == state.get("test_apk_sha256"), "run_differs_from_frozen_candidate_artifacts")
    client_proof = json.loads(read(private / "client-build.json"))
    need(client_proof.get("source_sha256") == state["source_sha256"] and
         client_proof.get("binary_sha256") == state["client_sha256"], "run_workload_differs_from_frozen_build")
    manifest_raw = read(args.server_directory / "manifest.json", 256 * 1024)
    manifest_inputs(manifest_raw, args.run)
    need(sha(manifest_raw) == state["manifest_sha256"] and read(private / "manifest.json") == manifest_raw,
         "actual_final_peer_manifest_differs_from_original_run")
    cleanup = json.loads(read(args.server_directory / "cleanup.json"))
    need(cleanup.get("run_id") == args.run and cleanup.get("fixture_closed") is True, "operator_owned_peer_must_be_closed_with_original_receipts")
    audit = private / "strict-join"
    need(not audit.exists(), "strict_join_already_attempted_new_evidence_required")
    audit.mkdir(mode=0o700); (audit / "server").mkdir(mode=0o700)
    write(audit / "android-report.json", read(private / "android-report.json"))
    for name in CLIENT_NAMES: write(audit / name, read(private / name))
    write(audit / "server/manifest.json", manifest_raw)
    write(audit / "server/protocol-evidence.json", read(args.server_directory / "protocol-evidence.json", 64 * 1024 * 1024))
    verifier = module("netpilot_existing_datagram_verifier", ROOT / "scripts/targetlab/verify_datagram_forwarding.py")
    result = verifier.audit_directory(audit, require_quic_source_trace=True)
    write(private / "strict-datagram-join.json", encoded(result))
    need(result.get("passed_scoped_receipt_audit") is True, "existing_strict_datagram_receipt_join_failed_original_failure_retained")
    # Aggregate retained-history projections are not small protocol records.
    # Reuse the original private-artifact ceiling only at these two read points.
    before, after = (json.loads(read(private / name, MAX_ARCHIVE)) for name in ("before-retention.json", "after-retention.json"))
    verify_runtime_retention(before, after, state["app_apk_sha256"])
    receipt = {**state, "receipt_join": "passed_existing_strict_v2_packet_verifier",
               "owned_original_rule_ipv4_UDP_QUIC_slice": "passed", "full_l4a_l4b_acceptance": False,
               "IPv6_acceptance": False, "enhancement_effectiveness_acceptance": False}
    write(args.out / "verified.json", encoded(receipt)); print(json.dumps(receipt, sort_keys=True))


def build_client(args):
    need(not args.out.exists(), "fresh_client_build_directory_required")
    args.out.mkdir(parents=True, mode=0o700)
    expected = build_values(args.build_evidence)["source_sha256"]
    need(canonical_source_identity(ROOT).sha256 == expected, "current_source_differs_from_frozen_Android_candidate")
    binary = args.out / "datagram-client"
    command = ["go", "build", "-trimpath", "-o", str(binary), "./scripts/targetlab/datagram-client"]
    env = dict(os.environ, GOOS="android", GOARCH="arm64", CGO_ENABLED="0", GOENV="off", GOFLAGS="")
    checked_command(command, args.out / "build.log", env=env, timeout=900)
    need(canonical_source_identity(ROOT).sha256 == expected, "source_changed_during_external_workload_build")
    proof = {"status": "built", "source_sha256": expected, "binary_sha256": sha(read(binary, 128 * 1024 * 1024)),
             "goos": "android", "goarch": "arm64", "command": command}
    write(args.out / "build-evidence.json", encoded(proof)); print(json.dumps(proof, sort_keys=True))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    modes = parser.add_subparsers(dest="mode", required=True)
    client = modes.add_parser("build-client")
    client.add_argument("--build-evidence", type=Path, required=True); client.add_argument("--out", type=Path, required=True)
    run = modes.add_parser("run")
    for name in ("app-apk", "test-apk", "aar", "build-evidence", "host-gate-evidence", "server-directory", "client-binary", "client-build-evidence", "out"):
        run.add_argument("--" + name, type=Path, required=True)
    run.add_argument("--serial", required=True); run.add_argument("--run", required=True)
    run.add_argument("--adb", default=os.environ.get("ADB_BIN", "adb")); run.add_argument("--expected-api", type=int, default=29)
    verify = modes.add_parser("verify")
    verify.add_argument("--run", required=True); verify.add_argument("--out", type=Path, required=True)
    verify.add_argument("--server-directory", type=Path, required=True)
    args = parser.parse_args(); os.umask(0o077)
    try:
        {"build-client": build_client, "run": run_case, "verify": verify_case}[args.mode](args)
        return 0
    except Exception as failure:
        # Raw test/client/server output stays in the private evidence directory.
        label = str(failure) if isinstance(failure, DatagramGateError) else type(failure).__name__
        print("preserved datagram gate failed: " + label, file=os.sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
