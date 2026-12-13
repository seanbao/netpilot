"""Offline runner/peer protocol controls; no real child process, SDK or traffic."""
from __future__ import annotations

from copy import deepcopy
import io
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
from types import SimpleNamespace
import unittest
from unittest import mock

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "scripts/targetlab"))
import android_scoped_authority_fair20 as A
import run_android_scoped_authority_fair20 as R
import verify_scoped_authority_fair20_report as V


class OptionalPrivateReadControls(unittest.TestCase):
    relative = "no_backup/scoped-fair20/0123456789abcdef/index.json"

    def device(self):
        return SimpleNamespace(prefix=["offline-fake-adb", "-s", "owned-device"])

    def test_missing_file_uses_remote_exit_preserving_transport(self):
        # Recorded Android29 behavior: exec-out loses a remote nonzero exit;
        # shell -T retains it. Exercise the actual optional reader, not a stub.
        for diagnostic_stream in (False, True):
            with self.subTest(diagnostic_stream=diagnostic_stream):
                missing = b"cat: index.json: No such file or directory\n"

                def transport(argv, **kwargs):
                    tail = argv[3:]
                    if tail[0] == "exec-out":
                        return subprocess.CompletedProcess(argv, 0, missing if diagnostic_stream else b"", b"" if diagnostic_stream else missing)
                    self.assertEqual(tail, ["shell", "-T", "run-as", "app.netpilot.android", "cat", self.relative])
                    self.assertEqual(kwargs["timeout"], 3)
                    return subprocess.CompletedProcess(argv, 1, b"", missing)

                with mock.patch.object(R.subprocess, "run", side_effect=transport):
                    self.assertIsNone(R.optional_private(self.device(), self.relative))

    def test_success_keeps_original_bytes_and_exact_command(self):
        raw = b'{"stage":"original"}\n'
        with mock.patch.object(R.subprocess, "run", return_value=subprocess.CompletedProcess([], 0, raw, b"")) as read:
            self.assertEqual(raw, R.optional_private(self.device(), self.relative))
        self.assertEqual(read.call_args.args[0], self.device().prefix + ["shell", "-T", "run-as", "app.netpilot.android", "cat", self.relative])
        self.assertEqual(read.call_args.kwargs["timeout"], 3)

    def test_permission_transport_and_unknown_failures_are_not_absence(self):
        for error in (b"Permission denied\n", b"adb: device offline\n", b"unexpected remote read failure\n"):
            with self.subTest(error=error), mock.patch.object(R.subprocess, "run", return_value=subprocess.CompletedProcess([], 1, b"", error)):
                with self.assertRaisesRegex(V.Rejected, "actual_private_checkpoint_read_failed"):
                    R.optional_private(self.device(), self.relative)

    def test_empty_success_is_not_reclassified_as_missing(self):
        with mock.patch.object(R.subprocess, "run", return_value=subprocess.CompletedProcess([], 0, b"", b"")):
            raw = R.optional_private(self.device(), self.relative)
        self.assertEqual(raw, b"")
        with self.assertRaisesRegex(V.Rejected, "json_invalid"):
            V.json_bytes(raw)

    def test_read_bound_is_unchanged(self):
        with mock.patch.object(R.subprocess, "run", return_value=subprocess.CompletedProcess([], 0, b"x" * (4 * 1024 * 1024 + 1), b"")):
            with self.assertRaisesRegex(V.Rejected, "bounded_original_checkpoint"):
                R.optional_private(self.device(), self.relative)

    def test_observation_timeout_remains_unknown_with_original_budget(self):
        error = subprocess.TimeoutExpired("offline-fake-adb", 3, output=b"original partial", stderr=b"original error")
        with mock.patch.object(R.subprocess, "run", side_effect=error) as read:
            with self.assertRaises(subprocess.TimeoutExpired) as caught:
                R.optional_private(self.device(), self.relative)
        self.assertIs(caught.exception, error)
        self.assertEqual(caught.exception.stdout, b"original partial")
        self.assertEqual(read.call_args.kwargs["timeout"], 3)


class PeerProtocolControls(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory(prefix="netpilot-fair20-runner-control-")
        self.addCleanup(self.temporary.cleanup)
        self.root = Path(self.temporary.name)
        self.counter = 0

    def peer(self, ready_change=None):
        self.counter += 1
        directory = self.root / f"peer-{self.counter}"
        process = mock.Mock()
        process.pid = 23456
        process.stdin = io.BytesIO()
        process.poll.return_value = None
        process.wait.return_value = 0
        ready = {"event": "ready", "manifest_sha256": "a" * 64, "process": {"pid": process.pid}}
        if ready_change:
            ready_change(ready)

        def popen(argv, **kwargs):
            process.args = argv
            directory.mkdir(mode=0o700)
            return process

        with mock.patch.object(R.subprocess, "Popen", side_effect=popen), mock.patch.object(R.Peer, "line", return_value=ready):
            peer = R.Peer(self.root / "synthetic-peer", self.root / "plan.json", self.root / "owned-leaf-key.pem", "a" * 64, directory)
        self.addCleanup(peer.log.close)
        return peer, process

    def cleanup_receipt(self, peer, change=None):
        value = {"schema_version": 1, "pair_id": "0" * 16, "cleanup_known": True,
                 "stdin_reader_terminated": True, "elapsed_ms": 12,
                 "resources": {"close_requested": True, "close_completed": True, "active_connections": 0}}
        if change:
            change(value)
        (peer.directory / "cleanup.json").write_bytes(V.go_json(value))

    def test_snapshot_uses_actual_file_and_request_identity_without_invented_name_field(self):
        peer, process = self.peer()
        name = "health-0123456789abcdef-1"
        original = b'{"source_receipts":[],"proxy_receipts":[],"snapshot_name":"original"}\n'
        (peer.directory / ("snapshot-" + name + ".json")).write_bytes(original)
        response = {"event": "snapshot", "file": "snapshot-" + name + ".json", "request_id": name}
        with mock.patch.object(peer, "line", return_value=response) as read:
            self.assertEqual(original, peer.snapshot(name))
        read.assert_called_once_with(3)
        self.assertEqual({"command": "snapshot", "name": name, "request_id": name}, json.loads(process.stdin.getvalue()))

    def test_snapshot_rejects_another_file_or_request_even_if_expected_file_exists(self):
        for error in ("file", "request_id", "event"):
            with self.subTest(error=error):
                peer, _ = self.peer()
                name = "health-0123456789abcdef-1"
                (peer.directory / ("snapshot-" + name + ".json")).write_bytes(b"[]")
                response = {"event": "snapshot", "file": "snapshot-" + name + ".json", "request_id": name}
                response[error] = "wrong"
                with mock.patch.object(peer, "line", return_value=response), self.assertRaisesRegex(V.Rejected, "exact_owned_peer_snapshot_reply"):
                    peer.snapshot(name)

    def test_close_sent_once_and_marked_closed_only_after_terminal_zero_resources(self):
        peer, process = self.peer()
        self.cleanup_receipt(peer)
        with mock.patch.object(peer, "line", return_value={"event": "closed", "request_id": "owned-close"}) as read:
            peer.close()
            peer.close()
        self.assertTrue(peer.closed)
        self.assertTrue(peer.log.closed)
        self.assertEqual([{"command": "close", "request_id": "owned-close"}], [json.loads(line) for line in process.stdin.getvalue().splitlines()])
        process.wait.assert_called_once_with(timeout=5)
        read.assert_called_once_with(5)

    def test_unknown_close_keeps_exact_process_and_requeries_without_resending(self):
        peer, process = self.peer()
        self.cleanup_receipt(peer)
        with mock.patch.object(peer, "line", side_effect=[V.Rejected("owned_peer_control_timeout_or_exit"),
                               {"event": "closed", "request_id": "owned-close"}]) as read:
            with self.assertRaises(V.Rejected):
                peer.close()
            self.assertFalse(peer.closed)
            self.assertTrue(peer.close_sent)
            self.assertIs(peer.process, process)
            self.assertFalse(peer.log.closed)
            process.wait.assert_not_called()
            peer.close()
        self.assertTrue(peer.closed)
        self.assertEqual(2, read.call_count)
        self.assertEqual(1, len(process.stdin.getvalue().splitlines()))

    def test_exit_observation_timeout_retains_original_reply_and_only_waits_again(self):
        peer, process = self.peer()
        self.cleanup_receipt(peer)
        process.wait.side_effect = [subprocess.TimeoutExpired("synthetic-peer", 5), 0]
        with mock.patch.object(peer, "line", return_value={"event": "closed", "request_id": "owned-close"}) as read:
            with self.assertRaises(subprocess.TimeoutExpired):
                peer.close()
            self.assertFalse(peer.closed)
            self.assertIs(peer.process, process)
            peer.close()
        self.assertTrue(peer.closed)
        read.assert_called_once()
        self.assertEqual(1, len(process.stdin.getvalue().splitlines()))
        self.assertEqual(2, process.wait.call_count)

    def test_cleanup_unknown_reader_resources_or_frozen_deadline_cannot_mark_closed(self):
        changes = {
            "unknown": lambda c: c.update(cleanup_known=False),
            "reader": lambda c: c.update(stdin_reader_terminated=False),
            "not_requested": lambda c: c["resources"].update(close_requested=False),
            "not_complete": lambda c: c["resources"].update(close_completed=False),
            "active": lambda c: c["resources"].update(active_connections=1),
            "late": lambda c: c.update(elapsed_ms=5001),
            "negative_time": lambda c: c.update(elapsed_ms=-1),
        }
        for name, change in changes.items():
            with self.subTest(name=name):
                peer, process = self.peer()
                self.cleanup_receipt(peer, change)
                with mock.patch.object(peer, "line", return_value={"event": "closed", "request_id": "owned-close"}), self.assertRaisesRegex(V.Rejected, "owned_peer_closed_zero_connections"):
                    peer.close()
                self.assertFalse(peer.closed)
                self.assertIs(peer.process, process)
                self.assertTrue(peer.close_sent)


class PreparationAndBarrierControls(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory(prefix="netpilot-fair20-prepare-control-")
        self.addCleanup(self.temporary.cleanup)
        self.root = Path(self.temporary.name)

    def prepare_all_pair_plans(self, dns_ttl=None, tls_identity=None):
        directory = self.root / (f"receipt-tls-{tls_identity}" if tls_identity is not None else "receipt" if dns_ttl is None else f"receipt-ttl-{dns_ttl}")
        directory.mkdir()
        paths = {}
        for name in ("ports", "contract", "extension", "app_apk", "test_apk", "peer_binary"):
            paths[name] = self.root / name
            paths[name].write_bytes(("synthetic-" + name).encode())
        names = ("business-public", "business-private", "business-refusal", "calibration-public", "calibration-private", "calibration-refusal", "proxy", "dns")
        paths["ports"].write_text(json.dumps(dict(zip(names, range(24000, 24008)))))
        args = SimpleNamespace(run_id="0123456789abcdef", mode="full", listen_ip="10.101.4.134",
                               advertise_ip="93.184.216.34", origin_ip="10.101.4.134", control_advertise_ip="10.101.4.134", **paths)
        if dns_ttl is not None:
            args.dns_answer_ttl_seconds = dns_ttl
        if tls_identity is not None:
            args.tls_identity_evidence = tls_identity
        calls, original = [], {}

        def prepare_peer(argv, **kwargs):
            self.assertTrue((directory / "plans").is_dir(), "plans must exist before the first Go call")
            self.assertIn("-prepare-only", argv)
            self.assertNotIn("-plan", argv)
            if dns_ttl is None:
                self.assertNotIn("-dns-answer-ttl-seconds", argv)
            else:
                self.assertEqual(1, argv.count("-dns-answer-ttl-seconds"))
                self.assertEqual(str(dns_ttl), argv[argv.index("-dns-answer-ttl-seconds") + 1])
            pair = argv[argv.index("-pair-id") + 1]
            out = Path(argv[argv.index("-out") + 1])
            self.assertFalse(out.exists())
            out.mkdir(mode=0o700)
            raw = V.go_json({"schema_version": 1, "run_id": pair, "ca_pem": "synthetic public material for " + pair}) + b"\n"
            public = {"ca_sha256": V.sha("ca/" + pair), "tls_leaf_sha256": V.sha("leaf/" + pair)}
            (out / "manifest.json").write_bytes(raw)
            (out / "peer.json").write_bytes(V.go_json(public))
            (out / "plan.json").write_bytes(V.go_json({"pair_id": pair}))
            original[pair] = raw
            calls.append(argv)
            return SimpleNamespace(returncode=0, stdout=b'{"event":"prepared"}\n', stderr=b"")

        def check_raw_peer(entry, pair):
            self.assertEqual(pair["pair_id"], entry["pair_id"])
            self.assertEqual(original[pair["pair_id"]], V.b64(entry["manifest_base64"]))
            self.assertEqual(V.sha(original[pair["pair_id"]]), entry["manifest_sha256"])

        def preserve_preparation(global_run, mode, entries, *_, tls_identity_evidence=False):
            self.assertIs(False if tls_identity is None else tls_identity, tls_identity_evidence)
            return V.go_json({"global_run_id": global_run, "mode": mode, "pairs": deepcopy(entries)})

        with mock.patch.object(R.subprocess, "run", side_effect=prepare_peer), mock.patch.object(R.subprocess, "Popen", side_effect=AssertionError("no real peer start in prepare")), \
                mock.patch.object(A, "validate_peer", side_effect=check_raw_peer), mock.patch.object(A, "prepare", side_effect=preserve_preparation), \
                mock.patch.object(A, "validate_batch", side_effect=V.json_bytes), mock.patch.object(A, "DeviceFiles", side_effect=AssertionError("no device in offline preparation")):
            batch, plans = R.batch_from_plans(args, directory)
        self.assertEqual(60, len(calls))
        self.assertEqual(60, len(plans))
        self.assertEqual(60, len({p["manifest_sha256"] for p in batch["pairs"]}))
        self.assertEqual(60, len({p["ca_sha256"] for p in batch["pairs"]}))
        self.assertEqual(60, len({p["tls_leaf_sha256"] for p in batch["pairs"]}))
        self.assertEqual([p["pair_id"] for p in A.planned(args.run_id)], [argv[argv.index("-pair-id") + 1] for argv in calls])
        for pair, path in plans.items():
            self.assertEqual(original[pair], (path / "manifest.json").read_bytes())

    def test_all_pair_plans_prepare_once_after_parent_exists_and_keep_raw_material(self):
        self.prepare_all_pair_plans()

    def test_explicit_dns_ttl_is_frozen_into_each_prepare_command(self):
        for ttl in (1, 60):
            with self.subTest(ttl=ttl):
                self.prepare_all_pair_plans(ttl)

    def test_TLS_identity_optin_is_forwarded_once_for_the_whole_frozen_batch(self):
        self.prepare_all_pair_plans(tls_identity=True)
        self.prepare_all_pair_plans(tls_identity=False)

    def test_invalid_TLS_identity_flag_fails_before_any_plans_or_commands(self):
        for flag in (1, "true", None):
            with self.subTest(flag=flag), mock.patch.object(A, "planned", side_effect=AssertionError("no plans before validation")), \
                    mock.patch.object(R.subprocess, "run", side_effect=AssertionError("no command before validation")):
                with self.assertRaisesRegex(V.Rejected, "explicit_TLS_identity_boolean"):
                    R.batch_from_plans(SimpleNamespace(tls_identity_evidence=flag), self.root / "not-created")

    def test_selection_diagnostics_full_or_nonboolean_fails_before_any_resources(self):
        for mode, flag, label in (("full", True, "selection_diagnostics_smoke_only"),
                                  ("smoke", 1, "explicit_selection_diagnostics_boolean"),
                                  ("smoke", "true", "explicit_selection_diagnostics_boolean"),
                                  ("smoke", None, "explicit_selection_diagnostics_boolean")):
            with self.subTest(mode=mode, flag=flag), \
                    mock.patch.object(R.Remote, "configured", side_effect=AssertionError("no peer configuration before validation")), \
                    mock.patch.object(R, "batch_from_plans", side_effect=AssertionError("no plans before validation")), \
                    mock.patch.object(R.subprocess, "Popen", side_effect=AssertionError("no process before validation")), \
                    mock.patch.object(R.subprocess, "run", side_effect=AssertionError("no command before validation")), \
                    mock.patch.object(A, "DeviceFiles", side_effect=AssertionError("no device before validation")):
                with self.assertRaisesRegex(V.Rejected, label):
                    R.run(SimpleNamespace(mode=mode, selection_diagnostics=flag))

    def test_selection_diagnostics_CLI_default_and_explicit_smoke(self):
        argv = ["fair20-runner", "--mode", "smoke", "--prepare-only"]
        for name in ("receipt", "peer-binary", "ports", "contract", "extension", "app-apk", "test-apk", "build-evidence", "source-before", "source-after",
                     "run-id", "listen-ip", "advertise-ip", "origin-ip"):
            argv += ["--"+name, "synthetic-"+name]
        for extra, enabled in (([], False), (["--selection-diagnostics"], True)):
            with self.subTest(enabled=enabled), mock.patch.object(sys, "argv", argv+extra), mock.patch.object(R, "run", return_value=0) as run:
                self.assertEqual(0, R.main())
                self.assertIs(enabled, run.call_args.args[0].selection_diagnostics)

    def test_invalid_explicit_dns_ttl_fails_before_plans_or_any_command(self):
        for ttl in (0, 61, -1, True, "60"):
            with self.subTest(ttl=ttl), mock.patch.object(A, "planned", side_effect=AssertionError("no schedule before validation")), \
                    mock.patch.object(R.subprocess, "run", side_effect=AssertionError("no command before validation")):
                with self.assertRaisesRegex(V.Rejected, "explicit_dns_answer_ttl_seconds_1_to_60"):
                    R.batch_from_plans(SimpleNamespace(dns_answer_ttl_seconds=ttl), self.root / "not-created")
        self.assertFalse((self.root / "not-created").exists())

    def test_next_peer_is_ready_before_previous_receipt_releases_Android_barrier(self):
        class BarrierObserved(Exception):
            pass

        (self.root / "tmp").mkdir()
        receipt = self.root / "tmp" / "receipt"
        pairs = A.planned("0123456789abcdef", "smoke")
        events, plan_paths = [], {}
        entries = [{"pair_id": p["pair_id"], "manifest_sha256": V.sha("manifest/" + p["pair_id"])} for p in pairs]
        batch = {"global_run_id": "0123456789abcdef", "mode": "smoke", "pairs": entries,
                 "main_apk_sha256": "a" * 64, "test_apk_sha256": "b" * 64}
        first, second = pairs[0]["pair_id"], pairs[1]["pair_id"]
        test = self

        def fake_prepare(args, directory):
            for pair in pairs:
                path = directory / "plans" / pair["pair_id"]
                path.mkdir(parents=True)
                (path / "manifest.json").write_bytes(("manifest/" + pair["pair_id"]).encode())
                plan_paths[pair["pair_id"]] = path
            (directory / "batch.json").write_bytes(V.go_json(batch))
            return batch, plan_paths

        class DummyPeer:
            def __init__(self, binary, plan, key, manifest_sha, directory):
                self.directory = directory
                self.pair = directory.name
                directory.mkdir()
                raw = (Path(plan).parent / "manifest.json").read_bytes()
                (directory / "manifest.json").write_bytes(raw)
                test.assertEqual(V.sha(raw), manifest_sha)
                self.manifest_sha = manifest_sha
                self.closed = False
                events.append(("ready", self.pair))

            def snapshot(self, name):
                test.assertFalse(self.closed)
                test.assertEqual("baseline-" + self.pair, name)
                test.assertNotIn(("baseline", self.pair), events)
                events.append(("baseline", self.pair))
                return V.go_json({"schema_version": 1, "pair_id": self.pair,
                    "manifest_sha256": self.manifest_sha, "snapshot_name": name,
                    "source_receipts": [], "proxy_receipts": [],
                    "resources": {"close_requested": False, "close_completed": False, "active_connections": 0}})

            def close(self):
                if self.closed:
                    return
                self.closed = True
                (self.directory / "final-receipts.json").write_bytes(V.go_json({"source_receipts": [], "proxy_receipts": []}))
                (self.directory / "cleanup.json").write_bytes(V.go_json({"pair_id": self.pair, "cleanup_known": True,
                    "stdin_reader_terminated": True, "elapsed_ms": 1,
                    "resources": {"close_requested": True, "close_completed": True, "active_connections": 0}}))
                events.append(("closed", self.pair))

        class DummyDevice:
            def stage(self, global_run, relative, body):
                events.append(("stage", relative))
                if relative == "batch":
                    test.assertLess(events.index(("baseline", first)), len(events) - 1)
                if relative == "receipts/" + first:
                    test.assertLess(events.index(("ready", second)), len(events) - 1)
                    test.assertLess(events.index(("baseline", second)), len(events) - 1)
                    raise BarrierObserved()
                return {"relative": relative}

            def read(self, relative):
                if relative.endswith("index.json"):
                    return V.go_json({"schema_version": 1, "global_run_id": batch["global_run_id"], "mode": batch["mode"],
                        "input_sha256": V.sha(V.go_json(batch)), "stage": "original_failure_and_remaining_not_started_cells_retained", "arms": []})
                if relative.endswith("schedule.json"): return b"{}"
                raise AssertionError("no original arm was started in the barrier control")

        process = mock.Mock()
        process.poll.return_value = None
        process.wait.return_value = 0

        def instrumentation(argv, **kwargs):
            self.assertIn("instrument", argv)
            self.addCleanup(kwargs["stdout"].close)
            self.addCleanup(kwargs["stderr"].close)
            return process

        args = SimpleNamespace(receipt=receipt, advertise_ip="93.184.216.34", run_id=batch["global_run_id"], mode="smoke",
                               prepare_only=False, adb=self.root / "synthetic-adb", serial="synthetic-device",
                               app_apk=self.root / "app.apk", test_apk=self.root / "test.apk", peer_binary=self.root / "peer")
        index = V.go_json({"arms": [], "stage": "pair_" + first + "_awaiting_independent_peer_receipts"})
        with mock.patch.object(A, "ROOT", self.root), mock.patch.object(R, "batch_from_plans", side_effect=fake_prepare), \
                mock.patch.object(R, "provenance_inputs", return_value={"source_sha256": "c" * 64}), mock.patch.object(R, "installed", return_value="d" * 64), \
                mock.patch.object(A, "DeviceFiles", return_value=DummyDevice()), mock.patch.object(R, "Peer", DummyPeer), \
                mock.patch.object(R, "optional_private", return_value=index), mock.patch.object(R.subprocess, "Popen", side_effect=instrumentation), \
                mock.patch.object(R.subprocess, "run", side_effect=AssertionError("no real command")), mock.patch.object(R.time, "sleep"):
            with self.assertRaises(BarrierObserved):
                R.run(args)
        self.assertLess(events.index(("ready", first)), events.index(("baseline", first)))
        self.assertLess(events.index(("baseline", first)), events.index(("stage", "batch")))
        self.assertLess(events.index(("closed", first)), events.index(("ready", second)))
        self.assertLess(events.index(("ready", second)), events.index(("baseline", second)))
        self.assertLess(events.index(("baseline", second)), events.index(("stage", "receipts/" + first)))
        self.assertLess(events.index(("ready", second)), events.index(("stage", "receipts/" + first)))
        self.assertTrue((receipt / "physical-preflight.json").is_file())
        self.assertEqual(1, process.wait.call_count)


class InstrumentationTerminalControls(unittest.TestCase):
    def setUp(self):
        repository = Path(self.enterContext(tempfile.TemporaryDirectory()))
        (repository / "scripts").mkdir()
        verifier = Path("scripts/assert_android_instrumentation_one_test.py")
        shutil.copyfile(ROOT / verifier, repository / verifier)
        self.receipt_root = repository / "tmp"
        self.receipt_root.mkdir()
        self.enterContext(mock.patch.object(A, "ROOT", repository))

    def terminal_output(self, verdict):
        identity = (f"INSTRUMENTATION_STATUS: class={R.D.CLASS}\n"
                    "INSTRUMENTATION_STATUS: numtests=1\n"
                    f"INSTRUMENTATION_STATUS: test={R.D.TEST}\n")
        code, result = {
            "pass": ("0", "OK (1 test)"),
            "fail": ("-2", "FAILURES!!!\nTests run: 1,  Failures: 1"),
            "skip": ("-3", "OK (1 test)"),
            "zero": ("0", "OK (0 tests)"),
        }[verdict]
        return (identity + "INSTRUMENTATION_STATUS_CODE: 1\n" + identity +
                f"INSTRUMENTATION_STATUS_CODE: {code}\n{result}\nINSTRUMENTATION_CODE: -1\n").encode()

    def stopped_arm(self, batch, pair):
        arm = "scoped_netpilot"; run = A.arm_id(batch["global_run_id"], pair["pair_id"], arm)
        final = dict.fromkeys(("host_runtime_active", "ingress_active", "control_endpoint_active", "service_present",
            "data_plane_resources_present", "native_resources_present", "worker_operation_active", "worker_restart_required", "public_worker_busy"), False)
        final.update(lifecycle_state="TUNNEL_LIFECYCLE_STATE_STOPPED", data_plane_resources_known=True,
                     native_resources_known=True, worker_accepted_operations=0)
        report = {"schema_version": 1, "global_run_id": batch["global_run_id"], "run_id": run, "pair_id": pair["pair_id"], "arm": arm,
                  "manifest_sha256": batch["pairs"][0]["manifest_sha256"], "experiment_passed": False, "cleanup": "passed",
                  "failure_class": "IllegalStateException", "original_profiles_preserved": True, "final_runtime_diagnostic": final}
        raw = V.go_json(report)
        entry = {"pair_id": pair["pair_id"], "arm": arm, "run_id": run, "state": "failed",
                 "private_checkpoint": f"scoped-public-learning/{run}/checkpoint.json", "checkpoint_sha256": V.sha(raw)}
        return raw, entry

    def run_terminal(self, verdict, *, archive_error=False, host_read_failure=False, missing_JUnit=False, selection_diagnostics=None):
        temporary = tempfile.TemporaryDirectory(prefix="fair20-terminal-control-", dir=self.receipt_root)
        self.addCleanup(temporary.cleanup)
        receipt = Path(temporary.name) / "receipt"
        pair = A.planned("0123456789abcdef", "smoke")[0]
        entry = {"pair_id": pair["pair_id"], "manifest_sha256": V.sha(b"manifest")}
        batch = {"global_run_id": "0123456789abcdef", "mode": "smoke", "pairs": [entry],
                 "main_apk_sha256": "a" * 64, "test_apk_sha256": "b" * 64}
        events = []

        def prepare(args, directory):
            plan = directory / "plans" / pair["pair_id"]
            plan.mkdir(parents=True)
            (plan / "manifest.json").write_bytes(b"manifest")
            (directory / "batch.json").write_bytes(V.go_json(batch))
            return batch, {pair["pair_id"]: plan}

        peer = mock.Mock(closed=False)
        peer.snapshot.return_value = V.go_json({"pair_id": pair["pair_id"], "manifest_sha256": entry["manifest_sha256"],
                                                "source_receipts": [], "proxy_receipts": []})

        def open_peer(actual, directory):
            self.assertEqual(actual, entry)
            directory.mkdir()
            (directory / "manifest.json").write_bytes(b"manifest")
            peer.directory = directory
            return peer

        def close_peer():
            if not peer.closed:
                if host_read_failure:
                    self.assertTrue(transport_terminal[0] and final_checkpoint_ready[0], "CLOSE before original Android quiescence")
                events.append("close")
                peer.closed = True
                (peer.directory / "final-receipts.json").write_bytes(V.go_json({"source_receipts": [], "proxy_receipts": []}))
                (peer.directory / "cleanup.json").write_bytes(V.go_json({"pair_id": pair["pair_id"], "cleanup_known": True,
                    "stdin_reader_terminated": True, "elapsed_ms": 1,
                    "resources": {"close_requested": True, "close_completed": True, "active_connections": 0}}))

        peer.close.side_effect = close_peer
        remote = mock.Mock(active=peer)
        remote.open.side_effect = open_peer

        def finish():
            events.append("finish")
            V.need(peer.closed, "no_unknown_remote_peer_on_finish")

        remote.finish.side_effect = finish
        process = mock.Mock()
        process.pid = 23456
        process.wait.return_value = 0
        # PASS traverses the normal pair receipt barrier. Failed Android output
        # terminates before that barrier, even though its ADB transport exits 0.
        process.poll.side_effect = None if host_read_failure else [None, 0] if verdict == "pass" else [0, 0]
        if host_read_failure: process.poll.return_value = None
        original_output = self.terminal_output(verdict)
        if missing_JUnit: original_output = original_output.split(b"INSTRUMENTATION_STATUS_CODE: 1\n")[0]+b"INSTRUMENTATION_STATUS_CODE: 1\n"
        transport_terminal = [not host_read_failure]; final_checkpoint_ready = [False]

        def instrumentation(argv, **kwargs):
            self.assertIn("instrument", argv)
            kwargs["stdout"].write(original_output); kwargs["stdout"].flush()
            marker_ns = (receipt / "instrumentation-start.marker").stat().st_mtime_ns
            os.utime(receipt / "instrumentation.txt", ns=(marker_ns + 1_000_000, marker_ns + 1_000_000))
            return process

        wait_calls = []
        if host_read_failure:
            def wait_original(timeout=None):
                wait_calls.append(timeout); self.assertFalse(peer.closed)
                if len(wait_calls) == 1:
                    events.append("190s_observation_timeout")
                    raise subprocess.TimeoutExpired("same-original-instrumentation", timeout)
                self.assertTrue((receipt/"original-instrumentation-unknown.json").is_file())
                events.append("original_transport_terminal"); transport_terminal[0] = True
                return 255 if missing_JUnit else 0
            process.wait.side_effect = wait_original

        device = mock.Mock()
        device.stage.side_effect = lambda global_run, relative, body: {"relative": relative}
        arm_run = A.arm_id(batch["global_run_id"], pair["pair_id"], "scoped_netpilot")
        failed_arm, terminal_entry = self.stopped_arm(batch, pair)
        terminal_arms = [terminal_entry] if verdict == "fail" else []
        index_reads = []; remaining_archive_errors = [1 if archive_error else 0]
        final_index = {"schema_version": 1, "global_run_id": batch["global_run_id"], "mode": batch["mode"],
                       "input_sha256": V.sha(V.go_json(batch)), "stage": "original_failure_and_remaining_not_started_cells_retained", "arms": terminal_arms}

        def read_private(relative):
            if relative.endswith("index.json"):
                index_reads.append(relative)
                if host_read_failure and len(index_reads) <= 2:
                    unknown = deepcopy(final_index); unknown["arms"][0]["state"] = "owned_worker_unknown" if len(index_reads)==1 else "cleanup_unknown"
                    events.append(unknown["arms"][0]["state"]); self.assertFalse(peer.closed)
                    return V.go_json(unknown)
                final_checkpoint_ready[0] = True; events.append("original_Android_terminal_checkpoint")
                return V.go_json(final_index)
            if relative.endswith("schedule.json"):
                return b"{}"
            self.assertEqual(relative, "no_backup/" + terminal_arms[0]["private_checkpoint"])
            if remaining_archive_errors[0]:
                remaining_archive_errors[0] -= 1
                raise OSError("synthetic original checkpoint read failure")
            return failed_arm

        device.read.side_effect = read_private
        args = SimpleNamespace(receipt=receipt, advertise_ip="93.184.216.34", run_id=batch["global_run_id"], mode="smoke",
                               prepare_only=False, adb=receipt / "synthetic-adb", serial="synthetic-device",
                               app_apk=receipt / "app.apk", test_apk=receipt / "test.apk", peer_binary=receipt / "peer")
        if selection_diagnostics is not None:
            args.selection_diagnostics = selection_diagnostics
        index = V.go_json({"arms": [], "stage": f"pair_{pair['pair_id']}_awaiting_independent_peer_receipts"})
        failure = None
        def poll_private(*_):
            if host_read_failure: raise V.Rejected("original_host_checkpoint_observation_failed")
            return index
        with mock.patch.object(R.Remote, "configured", return_value=True), mock.patch.object(R.Remote, "RemoteBatch", return_value=remote), \
                mock.patch.object(A, "planned", return_value=[pair]), mock.patch.object(R, "batch_from_plans", side_effect=prepare), \
                mock.patch.object(R, "provenance_inputs", return_value={"source_sha256": "c" * 64}), mock.patch.object(R, "installed", return_value="d" * 64), \
                mock.patch.object(A, "DeviceFiles", return_value=device), mock.patch.object(R, "optional_private", side_effect=poll_private), \
                mock.patch.object(R.subprocess, "Popen", side_effect=instrumentation) as popen, mock.patch.object(R.subprocess, "run", side_effect=AssertionError("no real command")), \
                mock.patch.object(R.time, "sleep"):
            try:
                self.assertEqual(0, R.run(args))
            except V.Rejected as error:
                failure = error
        self.assertEqual(original_output, (receipt / "instrumentation.txt").read_bytes())
        popen.assert_called_once()
        if host_read_failure:
            self.assertEqual([190, 30], wait_calls)
            self.assertEqual("original_host_checkpoint_observation_failed", str(failure))
            self.assertTrue(host_read_failure and V.read_json(receipt/"original-instrumentation-unknown.json")["peer_CLOSE_authorized"] is False)
        else: process.wait.assert_called_once_with()
        self.assertEqual(1, events.count("close"))
        self.assertEqual(1, remote.open.call_count)
        host = V.read_json(receipt / "physical-preflight.json")
        self.assertIs(selection_diagnostics is True, host["selection_diagnostics"])
        self.assertEqual(popen.call_args.args[0], host["instrumentation_argv"])
        self.assertIs(selection_diagnostics is True, R.D.verify_instrumentation_argv(host, batch, host["input_sha256"]))
        self.assertEqual(255 if missing_JUnit else 0, host["instrumentation_exit"])
        self.assertEqual(verdict == "pass", host.get("instrumentation_one_test_passed", False))
        self.assertEqual(V.go_json(final_index), (receipt / "android/index.json").read_bytes())
        self.assertEqual(b"{}", (receipt / "android/schedule.json").read_bytes())
        if verdict == "fail" and not archive_error:
            self.assertEqual(failed_arm, (receipt / "android/arms" / (arm_run + ".json")).read_bytes())
        return failure, remote, device, events, receipt

    def test_live_original_survives_190s_checkpoint_until_terminal_before_one_CLOSE(self):
        failure, remote, device, events, receipt = self.run_terminal("fail", host_read_failure=True)
        remote.finish.assert_not_called()
        self.assertLess(events.index("190s_observation_timeout"), events.index("original_transport_terminal"))
        self.assertLess(events.index("cleanup_unknown"), events.index("close"))
        self.assertTrue(V.read_json(receipt/"physical-preflight.json")["android_quiescent"])
        self.assertEqual(["batch"], [call.args[1] for call in device.stage.call_args_list])

    def test_transport_exit_without_JUnit_waits_for_original_Android_terminal_resources(self):
        _, remote, _, events, receipt = self.run_terminal("fail", host_read_failure=True, missing_JUnit=True)
        remote.finish.assert_not_called()
        self.assertLess(events.index("original_transport_terminal"), events.index("owned_worker_unknown"))
        self.assertLess(events.index("original_Android_terminal_checkpoint"), events.index("close"))
        self.assertNotIn(b"INSTRUMENTATION_CODE:", (receipt/"instrumentation.txt").read_bytes())
        self.assertGreaterEqual(len(list((receipt/"android/quiescence-originals").glob('*index.json'))), 3)

    def test_Android_quiescence_rejects_unknown_identity_hash_or_resources_even_with_transport_terminal(self):
        pair = A.planned("0123456789abcdef", "smoke")[0]
        batch = {"global_run_id": "0123456789abcdef", "mode": "smoke",
                 "pairs": [{"pair_id": pair["pair_id"], "manifest_sha256": V.sha(b"manifest")} ]}
        raw, entry = self.stopped_arm(batch, pair)
        index = {"schema_version": 1, "global_run_id": batch["global_run_id"], "mode": batch["mode"],
                 "input_sha256": V.sha(V.go_json(batch)), "stage": "original_failure_and_remaining_not_started_cells_retained", "arms": [entry]}
        for fault in ("wrong_run", "wrong_input", "wrong_arm", "unknown_worker", "unknown_cleanup", "wrong_hash", "cleanup_pending",
                      "missing_diagnostic", "native_unknown", "native_present", "worker_active", "worker_count", "worker_explicitly_alive"):
            with self.subTest(fault=fault), tempfile.TemporaryDirectory(dir=self.receipt_root) as temporary:
                directory = Path(temporary); (directory/"batch.json").write_bytes(V.go_json(batch))
                changed = deepcopy(index); report = V.json_bytes(raw)
                if fault == "wrong_run": changed["global_run_id"] = "f"*16
                elif fault == "wrong_input": changed["input_sha256"] = "f"*64
                elif fault == "wrong_arm": changed["arms"][0]["run_id"] = "f"*16
                elif fault == "unknown_worker": changed["arms"][0]["state"] = "owned_worker_unknown"
                elif fault == "unknown_cleanup": changed["arms"][0]["state"] = "cleanup_unknown"
                elif fault == "wrong_hash": changed["arms"][0]["checkpoint_sha256"] = "f"*64
                elif fault == "cleanup_pending": report["cleanup"] = "pending"
                elif fault == "missing_diagnostic": report.pop("final_runtime_diagnostic")
                elif fault == "native_unknown": report["final_runtime_diagnostic"]["native_resources_known"] = False
                elif fault == "native_present": report["final_runtime_diagnostic"]["native_resources_present"] = True
                elif fault == "worker_active": report["final_runtime_diagnostic"]["worker_operation_active"] = True
                elif fault == "worker_count": report["final_runtime_diagnostic"]["worker_accepted_operations"] = 1
                elif fault == "worker_explicitly_alive": changed["arms"][0]["arm_worker_alive"] = True
                body = V.go_json(report)
                if fault != "wrong_hash": changed["arms"][0]["checkpoint_sha256"] = V.sha(body)
                device = mock.Mock()
                device.read.side_effect = lambda relative: V.go_json(changed) if relative.endswith("index.json") else body
                with self.assertRaises(V.Rejected): R.original_android_quiescence(device, directory, batch)

    def test_adb_exit_zero_fail_skip_or_zero_tests_never_enter_success_path(self):
        for verdict in ("fail", "skip", "zero"):
            with self.subTest(verdict=verdict):
                failure, remote, device, _, receipt = self.run_terminal(verdict)
                self.assertIsInstance(failure, V.Rejected)
                self.assertEqual("original_one_test_identity_verdict_and_marker", str(failure))
                remote.finish.assert_not_called()
                self.assertEqual(["batch"], [call.args[1] for call in device.stage.call_args_list])

    def test_terminal_archive_failure_preserves_original_junit_failure_and_cleanup(self):
        failure, remote, _, _, receipt = self.run_terminal("fail", archive_error=True)
        self.assertEqual("original_one_test_identity_verdict_and_marker", str(failure))
        remote.finish.assert_not_called()
        self.assertEqual([{"checkpoint": "arms[0]", "failure_class": "OSError"}],
                         V.read_json(receipt / "physical-preflight.json")["terminal_checkpoint_archive_failures"])
        self.assertTrue((receipt / "android/index.json").is_file())
        self.assertTrue((receipt / "android/schedule.json").is_file())

    def test_current_one_pass_keeps_receipt_barrier_and_original_cleanup(self):
        failure, remote, device, events, _ = self.run_terminal("pass")
        self.assertIsNone(failure)
        remote.finish.assert_called_once_with()
        self.assertLess(events.index("close"), events.index("finish"))
        self.assertEqual(["batch", "receipts/" + A.planned("0123456789abcdef", "smoke")[0]["pair_id"]],
                         [call.args[1] for call in device.stage.call_args_list])

    def test_explicit_selection_diagnostics_dispatch_and_provenance_agree(self):
        for enabled in (False, True):
            with self.subTest(enabled=enabled):
                failure, remote, _, _, receipt = self.run_terminal("pass", selection_diagnostics=enabled)
                self.assertIsNone(failure)
                host = V.read_json(receipt/"physical-preflight.json")
                self.assertEqual(int(enabled), host["instrumentation_argv"].count("netpilotScopedFair20SelectionCapture"))
                remote.finish.assert_called_once_with()


if __name__ == "__main__":
    unittest.main()
