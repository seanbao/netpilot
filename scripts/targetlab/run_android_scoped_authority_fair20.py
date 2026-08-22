#!/usr/bin/env python3
"""Coordinate already-built owned peers and the existing opt-in Android driver.

Explicit invocation only. Never builds, installs, changes interfaces/routes or
retries business/Confirm. All peer plans are frozen before dispatch; peers use
one fixed port set serially, including through public NAT. Failures stop the
schedule and retain exact recovery checkpoints and original process exits.
"""
from __future__ import annotations

import argparse
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import select
import subprocess
import time

import android_scoped_authority_fair20 as A
import android_scoped_authority_fair20_remote_peer as Remote
import verify_android_scoped_authority_fair20_report as D
import verify_scoped_authority_fair20_report as V


def write(path, value):
    A.write_new(path, V.go_json(value, sort=True))


def exact_peer(path, directory):
    result = Path(path)
    if not result.is_absolute(): result = directory/result
    V.need(result.resolve().is_relative_to(directory.resolve()) and not result.is_symlink(), "owned_peer_file_only")
    return result


class Peer:
    def __init__(self, binary, plan, private_key, manifest_sha, directory):
        self.directory = directory; self.closed = False; self.close_sent = False; self.close_reply = None
        self.log = (directory.parent/(directory.name+"-stderr.log")).open("xb")
        self.process = subprocess.Popen([str(binary), "-plan", str(plan), "-private-key", str(private_key),
            "-expected-manifest-sha256", manifest_sha, "-out", str(directory), "-lifetime", "4h5m"],
            stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=self.log, bufsize=0)
        self.pending = bytearray()
        write(directory.parent/(directory.name+"-process.json"), {"pid": self.process.pid, "argv": self.process.args,
              "started_unix_ms": int(time.time()*1000), "formal_proof": False})
        try:
            self.ready = self.line(10)
            V.need(self.ready.get("event") == "ready" and self.ready.get("manifest_sha256") == manifest_sha and
                   self.ready["process"]["pid"] == self.process.pid, "owned_peer_actual_ready")
        except BaseException:
            if self.process.poll() is None: self.process.terminate()
            try: self.process.wait(timeout=5)
            except subprocess.TimeoutExpired: pass
            self.log.close()
            # The exact PID/argv and any peer cleanup receipt remain retained.
            raise

    def line(self, timeout):
        until = time.monotonic()+timeout
        while b"\n" not in self.pending:
            V.need(time.monotonic() < until, "owned_peer_control_timeout_or_exit")
            if select.select([self.process.stdout], [], [], max(0, until-time.monotonic()))[0]:
                piece = os.read(self.process.stdout.fileno(), 4096)
                V.need(piece and len(self.pending)+len(piece) <= 65536, "bounded_peer_control_line")
                self.pending.extend(piece)
        line, _, rest = self.pending.partition(b"\n"); self.pending = bytearray(rest)
        return V.json_bytes(line)

    def snapshot(self, name):
        self.process.stdin.write(V.go_json({"command": "snapshot", "name": name, "request_id": name})+b"\n"); self.process.stdin.flush()
        response = self.line(3)
        V.need(response.get("event") == "snapshot" and response.get("file") == "snapshot-"+name+".json" and response.get("request_id") == name, "exact_owned_peer_snapshot_reply")
        path = self.directory/("snapshot-"+name+".json")
        return A.bounded_file(path)

    def close(self):
        if self.closed: return
        if not self.close_sent and self.process.poll() is None:
            self.close_sent = True
            self.process.stdin.write(b'{"command":"close","request_id":"owned-close"}\n'); self.process.stdin.flush()
        if self.close_reply is None and self.process.poll() is None:
            self.close_reply = self.line(5)
            V.need(self.close_reply.get("event") == "closed" and self.close_reply.get("request_id") == "owned-close", "owned_peer_actual_close_reply")
        code = self.process.wait(timeout=5)
        V.need(code == 0, "owned_peer_original_exit")
        cleanup = V.read_json(self.directory/"cleanup.json")
        resources = cleanup["resources"]
        V.need(cleanup["cleanup_known"] is True and cleanup["stdin_reader_terminated"] is True and 0 <= cleanup["elapsed_ms"] <= 5000 and
               resources["close_requested"] is True and resources["close_completed"] is True and resources["active_connections"] == 0, "owned_peer_closed_zero_connections")
        self.closed = True; self.log.close()


def batch_from_plans(args, directory):
    """Offline TLS/material preparation. No source/build or device operations."""
    dns_ttl = getattr(args, "dns_answer_ttl_seconds", None)
    V.need(dns_ttl is None or type(dns_ttl) is int and 1 <= dns_ttl <= 60, "explicit_dns_answer_ttl_seconds_1_to_60")
    tls_identity = getattr(args, "tls_identity_evidence", False)
    V.need(type(tls_identity) is bool, "explicit_TLS_identity_boolean")
    pairs = A.planned(args.run_id, args.mode); entries = []; plans = {}
    (directory/"plans").mkdir(mode=0o700)
    ports = V.read_json(args.ports)
    names = ("business-public", "business-private", "business-refusal", "calibration-public", "calibration-private", "calibration-refusal", "proxy", "dns")
    V.need(set(ports) == set(names) and all(type(ports[name]) is int and 1 <= ports[name] <= 65535 for name in names), "explicit_frozen_peer_role_ports")
    for pair in pairs:
        out = directory/"plans"/pair["pair_id"]
        argv = [str(args.peer_binary), "-prepare-only", "-pair-id", pair["pair_id"], "-listen-ip", args.listen_ip,
                "-advertise-ip", args.advertise_ip, "-origin-ip", args.origin_ip, "-out", str(out)]
        for role in names: argv += ["-"+role+"-port", str(ports[role])]
        if args.control_advertise_ip:
            argv += ["-proxy-advertise-ip", args.control_advertise_ip, "-dns-advertise-ip", args.control_advertise_ip]
        if dns_ttl is not None:
            argv += ["-dns-answer-ttl-seconds", str(dns_ttl)]
        result = subprocess.run(argv, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=10, check=False)
        A.write_new(directory/"plans"/(pair["pair_id"]+"-prepare.stdout"), result.stdout)
        A.write_new(directory/"plans"/(pair["pair_id"]+"-prepare.stderr"), result.stderr)
        V.need(result.returncode == 0, "offline_owned_peer_plan_preparation")
        raw = A.bounded_file(out/"manifest.json"); peer = V.read_json(out/"peer.json")
        entry = {"pair_id": pair["pair_id"], "scenario": pair["scenario"], "block": pair["block"],
                 "manifest_base64": A.ENCODE(raw), "manifest_sha256": V.sha(raw), "direct_ipv4": args.advertise_ip,
                 "origin_ipv4": args.origin_ip, "ca_sha256": peer["ca_sha256"], "tls_leaf_sha256": peer["tls_leaf_sha256"]}
        A.validate_peer(entry, pair); entries.append(entry); plans[pair["pair_id"]] = out
    raw = A.prepare(args.run_id, args.mode, entries, A.bounded_file(args.contract), A.bounded_file(args.extension),
                    A.bounded_file(args.app_apk, 512*1024*1024), A.bounded_file(args.test_apk, 512*1024*1024), tls_identity_evidence=tls_identity)
    A.write_new(directory/"batch.json", raw)
    write(directory/"frozen-plan.json", {"global_run_id": args.run_id, "mode": args.mode, "pairs": pairs,
          "peer_binary_sha256": V.sha(A.bounded_file(args.peer_binary, 512*1024*1024)), "input_sha256": V.sha(raw), "formal_proof": False})
    return A.validate_batch(raw), plans


def optional_private(device, relative):
    result = subprocess.run(device.prefix+["shell", "-T", "run-as", "app.netpilot.android", "cat", relative], stdout=subprocess.PIPE,
                            stderr=subprocess.PIPE, timeout=3, check=False)
    if result.returncode:
        V.need(b"No such file or directory" in result.stderr, "actual_private_checkpoint_read_failed")
        return None
    V.need(len(result.stdout) <= 4*1024*1024, "bounded_original_checkpoint")
    return result.stdout


def installed(args, directory, package, artifact, label):
    path = directory/(label+"-installed.txt")
    env = dict(os.environ, ADB_BIN=str(args.adb), ANDROID_INSTALLED_APK_HASH_MAX_ATTEMPTS="1")
    result = subprocess.run([str(A.ROOT/"scripts/assert_android_installed_apk_contract.sh"), "--serial", args.serial,
        "--apk", str(artifact), "--package", package, "--out", str(path)], env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=40, check=False)
    A.write_new(directory/(label+"-installed.stdout"), result.stdout); A.write_new(directory/(label+"-installed.stderr"), result.stderr)
    V.need(result.returncode == 0, "exact_current_installed_APK_required_no_install")
    return V.sha(A.bounded_file(path))


def provenance_inputs(args, directory, batch):
    spec = importlib.util.spec_from_file_location("netpilot_debug_build_evidence", A.ROOT/"scripts/android_debug_build_evidence.py")
    module = importlib.util.module_from_spec(spec)
    # The existing module has dataclasses that need the normal module registry.
    import sys
    sys.modules[spec.name] = module; spec.loader.exec_module(module)
    evidence = module.read_evidence(args.build_evidence)
    V.need(evidence["app_apk_sha256"] == batch["main_apk_sha256"] and evidence["test_apk_sha256"] == batch["test_apk_sha256"] and
           evidence["aar_abi"] == "arm64-v8a" and evidence["target_platform"] == "android-arm64", "frozen_current_build_tuple")
    A.write_new(directory/"build-evidence.txt", A.bounded_file(args.build_evidence))
    for source, name in ((args.source_before, "source-before.sha256"), (args.source_after, "source-after.sha256")):
        raw = A.bounded_file(source)
        V.need(raw.decode().split()[0] == evidence["source_sha256"], "frozen_build_before_after_source_equal")
        A.write_new(directory/name, raw)
    return evidence


def collect_terminal_checkpoints(device, directory, run_id, collected):
    """Retain original terminal evidence even when JUnit failed between polls."""
    failures = []; final_index = None
    for name in ("index.json", "schedule.json"):
        try:
            raw = device.read(f"no_backup/scoped-fair20/{run_id}/{name}")
            target = directory/"android"/name
            if target.exists():
                V.need(A.bounded_file(target) == raw, "original_terminal_checkpoint_archive_changed")
            else:
                A.write_new(target, raw)
            if name == "index.json": final_index = V.json_bytes(raw)
        except Exception as error:
            failures.append((name, error))
    if final_index is not None:
        try:
            arms = final_index["arms"]
            V.need(isinstance(arms, list), "original_terminal_index_arms")
        except Exception as error:
            failures.append(("index.json", error)); arms = []
        for number, entry in enumerate(arms):
            try:
                if entry["run_id"] not in collected:
                    data = device.read("no_backup/"+entry["private_checkpoint"])
                    V.need(V.sha(data) == entry["checkpoint_sha256"], "original_final_arm_checkpoint_hash")
                    A.write_new(directory/f"android/arms/{entry['run_id']}.json", data)
                    collected.add(entry["run_id"])
            except Exception as error:
                failures.append((f"arms[{number}]", error))
    return failures


def original_android_quiescence(device, directory, batch):
    """Read only existing original checkpoints; transport exit is not this proof."""
    def retain(name, raw):
        path = directory/"android/quiescence-originals"/(V.sha(raw)+"-"+name)
        if path.exists():
            V.need(A.bounded_file(path) == raw, "original_quiescence_archive_changed")
        else:
            A.write_new(path, raw)
        return str(path.relative_to(directory))

    raw = device.read(f"no_backup/scoped-fair20/{batch['global_run_id']}/index.json")
    index_path = retain("index.json", raw); index = V.json_bytes(raw)
    V.need(type(index.get("schema_version")) is int and index["schema_version"] == 1 and index.get("global_run_id") == batch["global_run_id"] and
           index.get("mode") == batch["mode"] and index.get("input_sha256") == V.sha(A.bounded_file(directory/"batch.json")),
           "original_Android_terminal_index_identity")
    V.need(index.get("stage") in ("original_failure_and_remaining_not_started_cells_retained",
           "smoke_complete_not_formal_twenty_samples" if batch["mode"] == "smoke" else "full_dispatch_complete_external_formal_audit_required"),
           "original_Android_terminal_index_required")
    entries = index.get("arms"); V.need(isinstance(entries, list), "original_Android_terminal_arms_required")
    peers = {peer["pair_id"]: peer for peer in batch["pairs"]}; seen = set(); retained = []
    for entry in entries:
        pair, arm, run = entry.get("pair_id"), entry.get("arm"), entry.get("run_id")
        V.need(pair in peers and arm in V.ARMS and run == A.arm_id(batch["global_run_id"], pair, arm) and run not in seen and
               entry.get("private_checkpoint") == f"scoped-public-learning/{run}/checkpoint.json", "original_Android_terminal_arm_identity")
        seen.add(run)
        body = device.read("no_backup/"+entry["private_checkpoint"])
        path = retain(run+".json", body); report = V.json_bytes(body)
        V.need(entry.get("state") in ("completed", "failed") and entry.get("checkpoint_sha256") == V.sha(body) and
               all(entry.get(key, False) is False for key in ("arm_worker_alive", "cleanup_worker_alive")) and
               type(report.get("schema_version")) is int and report["schema_version"] == 1 and report.get("run_id") == run and report.get("global_run_id") == batch["global_run_id"] and
               report.get("pair_id") == pair and report.get("arm") == arm and report.get("manifest_sha256") == peers[pair]["manifest_sha256"] and
               report.get("cleanup") == "passed" and report.get("original_profiles_preserved") is True,
               "original_Android_arm_terminal_cleanup_required")
        final = report.get("final_runtime_diagnostic", {})
        V.need(final.get("lifecycle_state") == "TUNNEL_LIFECYCLE_STATE_STOPPED" and
               all(final.get(key) is False for key in ("host_runtime_active", "ingress_active", "control_endpoint_active", "service_present",
                   "data_plane_resources_present", "native_resources_present", "worker_operation_active", "worker_restart_required", "public_worker_busy")) and
               final.get("data_plane_resources_known") is True and final.get("native_resources_known") is True and
               type(final.get("worker_accepted_operations")) is int and final["worker_accepted_operations"] == 0,
               "original_Android_stopped_known_zero_resources_required")
        retained.append({"run_id": run, "checkpoint_sha256": V.sha(body), "archive": path})
    # An empty original terminal index is only possible before the first arm.
    V.need(entries or index["stage"] == "original_failure_and_remaining_not_started_cells_retained",
           "original_Android_success_requires_arm_receipts")
    return {"index_sha256": V.sha(raw), "index_archive": index_path, "arms": retained, "no_started_arms": not entries}


def await_original_android_quiescence(instrumentation, original_exit, device, directory, batch, host):
    """Keep this controller/SDK lock and peers while original Android state is unknown."""
    checkpointed = False; wait_seconds = 190
    while True:
        try:
            if original_exit is None:
                original_exit = instrumentation.wait(timeout=wait_seconds)
            host["android_quiescence_evidence"] = original_android_quiescence(device, directory, batch)
            host["android_quiescent"] = True
            return original_exit
        except BaseException as observation_error:
            # No timeout, lost ADB connection, missing terminal page or interrupted
            # observation can authorize CLOSE or release the owning parent/lock.
            host["android_quiescent"] = False
            host["quiescence_observation_failure_class"] = type(observation_error).__name__
            if not checkpointed:
                checkpointed = True
                pid = getattr(instrumentation, "pid", None)
                try:
                    write(directory/"original-instrumentation-unknown.json", dict(host,
                        original_host_pid=pid if type(pid) is int else None, original_transport_exit=original_exit,
                        observed_unix_ms=int(time.time()*1000), terminal_and_cleanup_known=False,
                        peer_CLOSE_authorized=False, Android_business_deadlines_unchanged=True))
                except BaseException as checkpoint_error:
                    host["quiescence_checkpoint_failure_class"] = type(checkpoint_error).__name__
            wait_seconds = 30
            if original_exit is not None:
                try: time.sleep(1)
                except BaseException: pass  # An interrupted observation cannot release unknown ownership.


def run(args):
    selection_diagnostics = A.validate_selection_diagnostics(args.mode, getattr(args, "selection_diagnostics", False))
    remote_requested = Remote.configured(args)
    directory = args.receipt.absolute()
    V.need(directory.resolve().is_relative_to((A.ROOT/"tmp").resolve()) and not directory.exists(), "fresh_repository_tmp_receipt")
    A.public_ipv4(args.advertise_ip)
    directory.mkdir(mode=0o700)
    batch, plans = batch_from_plans(args, directory)
    evidence = provenance_inputs(args, directory, batch)
    if args.prepare_only:
        write(directory/"preparation-result.json", {"input_sha256": V.sha(A.bounded_file(directory/"batch.json")), "planned_pairs": len(plans),
             "selection_diagnostics": selection_diagnostics, "device_dispatched": False, "formal_proof": False})
        return 0
    device = A.DeviceFiles(args.adb, args.serial)
    main_proof = installed(args, directory, "app.netpilot.android", args.app_apk, "main")
    test_proof = installed(args, directory, "app.netpilot.android.test", args.test_apk, "test")
    first = A.planned(args.run_id, args.mode)[0]; peer = None; instrumentation = None; original_exit = None
    host = {"schema_version": 1, "global_run_id": args.run_id, "input_sha256": V.sha(A.bounded_file(directory/"batch.json")),
            "evidence_level": "actual_Android_system_TUN_controlled_nonlocal_IPv4", "device_serial": args.serial,
            "installed_main_sha256": batch["main_apk_sha256"], "installed_test_sha256": batch["test_apk_sha256"],
            "main_installed_proof_sha256": main_proof, "test_installed_proof_sha256": test_proof,
            "build_source_sha256": evidence["source_sha256"], "selection_diagnostics": selection_diagnostics, "formal_proof": False}
    stages = []; collected = set(); health_staged = set(); receipt_staged = set(); snapshots = CounterLike()
    current_pair = None; remote = None; health_baselines = {}; instrumentation_began = None; output = errors = None
    def start(pair_id):
        entry = next(p for p in batch["pairs"] if p["pair_id"] == pair_id); plan = plans[pair_id]
        active = (remote.open(entry, directory/"peer"/pair_id) if remote else
                  Peer(args.peer_binary, plan/"plan.json", plan/"owned-leaf-key.pem", entry["manifest_sha256"], directory/"peer"/pair_id))
        try:
            V.need(A.bounded_file(active.directory/"manifest.json") == A.bounded_file(plan/"manifest.json"), "actual_peer_frozen_manifest_byte_equality")
            # The new producer is still unreachable by Android: the first batch
            # or previous pair ACK is staged only after start() returns.
            baseline = active.snapshot("baseline-"+pair_id)
            value = V.json_bytes(baseline)
            V.need(value["pair_id"] == pair_id and value["manifest_sha256"] == entry["manifest_sha256"] and
                   value["source_receipts"] == [] and value["proxy_receipts"] == [], "fresh_peer_empty_before_all_pair_arms")
            health_baselines[pair_id] = baseline
        except BaseException:
            active.close()
            raise
        return active
    try:
        (directory/"peer").mkdir(mode=0o700)
        if remote_requested:
            host["peer_transport_kind"] = "ssh-exec-v1"
            remote = Remote.RemoteBatch(args, directory, batch, plans)
            remote.prepare()
        peer = start(first["pair_id"]); current_pair = first["pair_id"]
        stages.append(device.stage(args.run_id, "batch", A.bounded_file(directory/"batch.json")))
        host["started_unix_ms"] = int(time.time()*1000)
        args_command = A.instrumentation_argv(args.adb, args.serial, args.run_id, args.mode, host["input_sha256"],
                                              selection_diagnostics=selection_diagnostics)
        output = (directory/"instrumentation.txt").open("xb"); errors = (directory/"instrumentation.stderr").open("xb")
        A.write_new(directory/"instrumentation-start.marker", str(host["started_unix_ms"]).encode()+b"\n")
        instrumentation_began = time.monotonic()
        instrumentation = subprocess.Popen(args_command, stdout=output, stderr=errors)
        host["instrumentation_argv"] = args_command
        deadline = instrumentation_began+14400
        while instrumentation.poll() is None:
            V.need(time.monotonic() < deadline, "original_whole_matrix_deadline")
            raw = optional_private(device, f"no_backup/scoped-fair20/{args.run_id}/index.json")
            if raw is None: time.sleep(0.1); continue
            index = V.json_bytes(raw)
            for entry in index["arms"]:
                if entry["state"] == "completed" and entry["run_id"] not in collected:
                    data = device.read("no_backup/"+entry["private_checkpoint"])
                    V.need(V.sha(data) == entry["checkpoint_sha256"], "original_terminal_checkpoint_hash")
                    A.write_new(directory/f"android/arms/{entry['run_id']}.json", data); collected.add(entry["run_id"])
                V.need(entry["state"] not in ("cleanup_unknown", "owned_worker_unknown", "failed"), "original_arm_failed_no_next_dispatch")
            pending = index["arms"][-1] if index["arms"] else None
            if pending and pending["state"] == "not_started":
                if pending["pair_id"] != current_pair:
                    V.need(current_pair in receipt_staged, "previous_owned_peer_must_be_closed_before_next_pair")
                    peer = start(pending["pair_id"]); current_pair = pending["pair_id"]
                data = optional_private(device, "no_backup/"+pending["private_checkpoint"])
                if data:
                    report = V.json_bytes(data)
                    if report["checkpoint"] == "awaiting_owned_native_health_receipt_snapshot_before_business" and pending["run_id"] not in health_staged:
                        number = snapshots.next(pending["run_id"])
                        snapshot_raw = peer.snapshot("health-"+pending["run_id"]+"-"+str(number)); snapshot = V.json_bytes(snapshot_raw)
                        health_rows = [s for s in snapshot["source_receipts"] if s["response"].get("scope") == "health_check"]
                        if len(health_rows) >= 2 and {s["response"]["egress"] for s in health_rows} == {"DIRECT", "CONTROLLED_PROXY"}:
                            envelope = V.json_bytes(A.raw_bundle(batch, current_pair, V.go_json(snapshot["source_receipts"]), V.go_json(snapshot["proxy_receipts"]), arm_run=pending["run_id"]))
                            envelope["causal_health"] = {"schema_version": 1,
                                "baseline_snapshot_base64": A.ENCODE(health_baselines[current_pair]),
                                "baseline_snapshot_sha256": V.sha(health_baselines[current_pair]),
                                "pre_business_snapshot_base64": A.ENCODE(snapshot_raw),
                                "pre_business_snapshot_sha256": V.sha(snapshot_raw),
                                "awaiting_checkpoint_base64": A.ENCODE(data), "awaiting_checkpoint_sha256": V.sha(data),
                                "producer_process": peer.ready["process"]}
                            D.causal_health(envelope, batch["global_run_id"], current_pair, pending["run_id"], envelope["manifest_sha256"])
                            body = V.go_json(envelope, sort=True)
                            A.write_new(directory/f"staged/health-{pending['run_id']}.json", body)
                            stages.append(device.stage(args.run_id, "health/"+pending["run_id"], body)); health_staged.add(pending["run_id"])
                            if remote: remote.event("health_staged", current_pair, arm_run_id=pending["run_id"], snapshot_sha256=V.sha(snapshot_raw))
            if current_pair and index["stage"] == f"pair_{current_pair}_awaiting_independent_peer_receipts" and current_pair not in receipt_staged:
                finished_pair = current_pair
                peer.close(); snapshot = V.read_json(peer.directory/"final-receipts.json")
                body = A.raw_bundle(batch, finished_pair, V.go_json(snapshot["source_receipts"]), V.go_json(snapshot["proxy_receipts"]),
                                    cleanup_raw=A.bounded_file(peer.directory/"cleanup.json"))
                A.write_new(directory/f"staged/receipts-{finished_pair}.json", body)
                pair_ids = [p["pair_id"] for p in A.planned(args.run_id, args.mode)]
                number = pair_ids.index(finished_pair)+1
                # Start and verify the next exact peer BEFORE releasing Android
                # from its old pair receipt wait. Its first calibration cannot race
                # host polling or borrow the previous pair's server/certificate.
                if number < len(pair_ids):
                    peer = start(pair_ids[number]); current_pair = pair_ids[number]
                stages.append(device.stage(args.run_id, "receipts/"+finished_pair, body)); receipt_staged.add(finished_pair)
                if remote: remote.event("receipts_staged", finished_pair)
            time.sleep(0.1)
        original_exit = instrumentation.wait(); output.close(); errors.close()
        host["instrumentation_elapsed_ms"] = int((time.monotonic()-instrumentation_began)*1000)
        V.need(original_exit == 0, "original_instrumentation_process_exit")
        # ADB can exit zero for failed/skipped JUnit runs. Check the retained
        # original testcase before taking any successful-matrix cleanup path.
        host["instrumentation_one_test_passed"] = False
        junit_failure = None
        try:
            D.instrumentation_verdict(directory)
            host["instrumentation_one_test_passed"] = True
        except V.Rejected as error:
            junit_failure = error
        archive_failures = collect_terminal_checkpoints(device, directory, args.run_id, collected)
        if archive_failures:
            host["terminal_checkpoint_archive_failures"] = [{"checkpoint": name, "failure_class": type(error).__name__}
                                                          for name, error in archive_failures]
        if junit_failure is not None: raise junit_failure
        if archive_failures: raise archive_failures[0][1]
        if remote: remote.finish()
    except BaseException as error:
        host["orchestration_failure_class"] = type(error).__name__
        host["orchestration_failure_message"] = str(error)
        if instrumentation is not None:
            original_exit = await_original_android_quiescence(instrumentation, original_exit, device, directory, batch, host)
            try:
                archive_failures = collect_terminal_checkpoints(device, directory, args.run_id, collected)
            except BaseException as archive_error:
                archive_failures = [("terminal_archive", archive_error)]
            if archive_failures:
                host.setdefault("terminal_checkpoint_archive_failures", []).extend(
                    {"checkpoint": name, "failure_class": type(failure).__name__} for name, failure in archive_failures)
        raise
    finally:
        for stream in (output, errors):
            if stream is not None and not stream.closed: stream.close()
        host["instrumentation_exit"] = original_exit; host["finished_unix_ms"] = int(time.time()*1000)
        if instrumentation_began is not None and "instrumentation_elapsed_ms" not in host:
            host["instrumentation_elapsed_ms"] = int((time.monotonic()-instrumentation_began)*1000)
        if peer:
            try: peer.close()
            except BaseException as error: host["peer_cleanup_failure_class"] = type(error).__name__
        if remote and remote.active and remote.active is not peer:
            # Constructor failures retain their actual SSH handle. Observe the
            # same close once; never launch a replacement peer on timeout.
            try: remote.active.close()
            except BaseException as error: host["remote_peer_cleanup_failure_class"] = type(error).__name__
        write(directory/"physical-preflight.json", host); write(directory/"staging-receipts.json", stages)
    return 0


class CounterLike:
    def __init__(self): self.values = {}
    def next(self, key): self.values[key] = self.values.get(key, 0)+1; return self.values[key]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("receipt", "peer-binary", "ports", "contract", "extension", "app-apk", "test-apk", "build-evidence", "source-before", "source-after"):
        parser.add_argument("--"+name, type=Path, required=True)
    for name in ("run-id", "listen-ip", "advertise-ip", "origin-ip"):
        parser.add_argument("--"+name, required=True)
    parser.add_argument("--mode", choices=("smoke", "full"), required=True)
    parser.add_argument("--dns-answer-ttl-seconds", type=int, metavar="1..60", help="Freeze an explicit owned peer DNS answer TTL; omission preserves its existing default")
    parser.add_argument("--tls-identity-evidence", action="store_true", help="Freeze physical v2 TCP TLS identity sniffing in this batch; default remains v1")
    parser.add_argument("--selection-diagnostics", action="store_true", help="Capture scoped cold selection diagnostics for smoke only; disabled by default")
    parser.add_argument("--control-advertise-ip"); parser.add_argument("--prepare-only", action="store_true")
    parser.add_argument("--peer-ssh-host"); parser.add_argument("--peer-remote-root")
    parser.add_argument("--peer-known-hosts", type=Path); parser.add_argument("--remote-peer-binary", type=Path)
    parser.add_argument("--remote-peer-build-provenance", type=Path)
    parser.add_argument("--adb", type=Path); parser.add_argument("--serial")
    args = parser.parse_args()
    V.need(args.prepare_only or args.adb is not None and args.serial is not None, "explicit_device_only_for_actual_dispatch")
    return run(args)


if __name__ == "__main__":
    raise SystemExit(main())
