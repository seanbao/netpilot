import argparse
from contextlib import ExitStack
import copy
import json
import os
from pathlib import Path
import shlex
import struct
import subprocess
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import patch

from scripts.android_preserved_datagram import (
    CLIENT_NAMES, DatagramGateError, Device, client_identity, encoded,
    instrumentation_passed, manifest_inputs, read, run_case, sha, verify_case, wait_owned,
)
from scripts.android_host_gate_evidence import HostGateError
from scripts.android_upgrade_retention import MAX_ARCHIVE, RetentionError


RUN = "1" * 16


def manifest():
    return {"schema_version": 1, "run_id": RUN,
            "dns_addresses": {"ipv4": "192.168.50.2:34567"},
            "socks5_addresses": {"ipv4": "192.168.50.2:34568"},
            "protocol_targets": [{"scope": "business", "address_family": "ipv4", "name": name,
                "protocol": protocol, "advertise_ip": "192.168.50.2",
                "url": ("udp" if protocol == "udp_receipt" else "https") + "://" +
                       f"{name}.business.{protocol.replace('_', '-')}.ipv4.{RUN}.targetlab.test:34569"}
                for name in ("alpha", "beta") for protocol in ("udp_receipt", "http3_quic")]}


class AndroidPreservedDatagramTest(unittest.TestCase):
    def test_stale_host_proof_fails_before_consuming_peer_or_touching_device(self):
        with tempfile.TemporaryDirectory() as directory:
            out = Path(directory) / "must-remain-absent"
            args = SimpleNamespace(out=out, host_gate_evidence=Path(directory) / "stale.json")
            with patch("scripts.android_preserved_datagram.verify_receipt", side_effect=HostGateError("changed_inputs")), \
                 patch("scripts.android_preserved_datagram.Device") as device, \
                 patch("scripts.android_preserved_datagram.checked_command") as command, \
                 self.assertRaises(HostGateError):
                run_case(args)
            self.assertFalse(out.exists())
            device.assert_not_called()
            command.assert_not_called()

    def test_manifest_requires_real_LAN_UDP_peer_and_exact_original_rule_matrix(self):
        self.assertEqual(RUN, manifest_inputs(encoded(manifest()), RUN)["run_id"])
        for endpoint in ("127.0.0.1:34567", "0.0.0.0:34567", "203.0.113.1:34567", "example.invalid:34567"):
            changed = manifest(); changed["dns_addresses"]["ipv4"] = endpoint
            with self.subTest(endpoint=endpoint), self.assertRaises((DatagramGateError, ValueError)):
                manifest_inputs(encoded(changed), RUN)
        for mutate in (lambda value: value["protocol_targets"].pop(),
                       lambda value: value["protocol_targets"].append(value["protocol_targets"][0]),
                       lambda value: value.update(protocol_proxy_alias_ipv4="198.51.100.2"),
                       lambda value: value["protocol_targets"][0].update(url="udp://foreign.invalid:34569")):
            changed = manifest(); mutate(changed)
            with self.assertRaises(DatagramGateError): manifest_inputs(encoded(changed), RUN)

    def test_manifest_accepts_actual_producer_integer_version_one(self):
        # targetlab initialManifest publishes schema_version=1. This is separate
        # from the protocol evidence's datagram_trace_version=2 packet format.
        value = manifest()
        accepted = manifest_inputs(encoded(value), RUN)
        self.assertIs(type(accepted["schema_version"]), int)
        self.assertEqual(1, accepted["schema_version"])
        self.assertEqual(value, accepted)

    def test_manifest_rejects_missing_unknown_or_non_integer_version(self):
        missing = object()
        versions = [
            ("missing", missing), ("null", None),
            ("boolean_true", True), ("boolean_false", False),
            ("float_one", 1.0), ("float_two", 2.0),
            ("string_one", "1"), ("string_two", "2"),
            ("unknown_zero", 0), ("unknown_two", 2),
            ("unknown_three", 3), ("unknown_negative", -1),
            ("array", [1]), ("object", {"version": 1}),
        ]
        for label, version in versions:
            changed = manifest()
            if version is missing:
                changed.pop("schema_version")
            else:
                changed["schema_version"] = version
            with self.subTest(version=label), self.assertRaisesRegex(
                    DatagramGateError, "extended_manifest_identity_required"):
                manifest_inputs(encoded(changed), RUN)

    def test_only_same_source_ARM64_client_is_admitted(self):
        with tempfile.TemporaryDirectory() as directory:
            binary = Path(directory) / "client"
            raw = b"\x7fELF\x02\x01" + b"\0" * 12 + struct.pack("<H", 183) + b"synthetic-host-only"
            binary.write_bytes(raw)
            proof = {"status": "built", "source_sha256": "a" * 64,
                     "binary_sha256": sha(raw), "goos": "android", "goarch": "arm64"}
            self.assertEqual(raw, client_identity(binary, proof, "a" * 64))
            for changed in ({**proof, "source_sha256": "b" * 64}, {**proof, "binary_sha256": "b" * 64},
                            {**proof, "goos": "linux"}, {**proof, "goarch": "amd64"}):
                with self.assertRaises(DatagramGateError): client_identity(binary, changed, "a" * 64)

    def test_exact_fresh_stage_uses_quoted_owned_path_and_never_exposes_body_in_shell_command(self):
        with tempfile.TemporaryDirectory() as directory:
            device = Device("NEVER_EXECUTED_ADB", "HOST_ONLY", Path(directory))
            raw = b'{"run_id":"' + RUN.encode() + b'","mock":"`never execute`"}'
            calls = []
            def fake(arguments, **kwargs):
                calls.append((arguments, kwargs))
                return subprocess.CompletedProcess([], 0, stdout=raw if arguments[:2] == ["exec-out", "run-as"] else b"", stderr=b"")
            device.call = fake
            device.stage_file(RUN, "manifest.json", raw, fresh_run=True)
            command = calls[0][0][-1]
            script = shlex.split(command)[-1]
            self.assertIn(f"mkdir files/datagramlab/{RUN};", script)
            self.assertIn("test ! -e", script)
            self.assertNotIn("never execute", command)
            self.assertEqual(raw, calls[0][1]["body"])
            with self.assertRaises(DatagramGateError): device.stage_file(RUN, "../user-file", raw)

    def test_missing_VPN_permission_or_instrumentation_failure_is_not_a_pass(self):
        self.assertTrue(instrumentation_passed(b"OK (1 test)\r\nINSTRUMENTATION_CODE: -1\r\n"))
        self.assertFalse(instrumentation_passed(b"OK (1 test)\n"))
        self.assertFalse(instrumentation_passed(b"OK (1 test)\nINSTRUMENTATION_ABORTED"))
        with tempfile.TemporaryDirectory() as directory:
            device = Device("NEVER_EXECUTED_ADB", "HOST_ONLY", Path(directory))
            device.call = lambda *args, **kwargs: subprocess.CompletedProcess([], 0,
                stdout=b"INSTRUMENTATION_STATUS: netpilot_preserved_ui_preflight=passed\n"
                       b"INSTRUMENTATION_STATUS: netpilot_preserved_vpn_permission=required\nOK (1 test)\nINSTRUMENTATION_CODE: -1\n", stderr=b"")
            with patch("scripts.android_preserved_datagram.assert_quiet"), \
                    self.assertRaisesRegex(DatagramGateError, "actual_VPN_permission_required"):
                device.preflight("permission-read")

    def owned_read_transport(self, root, *, after_call=None):
        """Execute only the read-only shell in a host temp tree; never invoke adb.

        The legacy branch reproduces the captured device's exec-out behavior:
        missing warm-ready.json returned rc0, 83 error bytes on stdout, no stderr.
        Only the non-secret run ID is replaced with this host test's identity.
        """
        real_run = subprocess.run
        calls = []
        def run(argv, **kwargs):
            calls.append(argv)
            if argv[3:5] == ["exec-out", "run-as"]:
                result = subprocess.CompletedProcess(argv, 0,
                    stdout=f"cat: files/datagramlab/{RUN}/warm-ready.json: No such file or directory\n".encode(), stderr=b"")
            else:
                self.assertEqual(["shell", "-T"], argv[3:5])
                command = shlex.split(argv[5])
                self.assertEqual(["run-as", "app.netpilot.android", "sh", "-ec"], command[:4])
                self.assertEqual(5, len(command))
                result = real_run(["/bin/sh", "-ec", command[4]], cwd=root,
                    stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=2, check=False)
            if after_call is not None: after_call(len(calls))
            return result
        return run, calls

    def test_captured_exec_out_missing_is_not_checkpoint_content(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory); (root / f"files/datagramlab/{RUN}").mkdir(parents=True)
            device = Device("NEVER_EXECUTED_ADB", "HOST_ONLY", root)
            transport, calls = self.owned_read_transport(root)
            with patch("scripts.android_preserved_datagram.subprocess.run", side_effect=transport):
                self.assertIsNone(device.private_read(RUN, "warm-ready.json", optional=True))
                with self.assertRaises(DatagramGateError): device.private_read(RUN, "warm-ready.json")
            self.assertTrue(all(call[3:5] == ["shell", "-T"] for call in calls))

    def test_early_owned_absence_then_ready_keeps_original_poll_budget(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory); parent = root / f"files/datagramlab/{RUN}"; parent.mkdir(parents=True)
            raw = encoded({"run_id": RUN, "note": "No such file remains ordinary JSON text"})
            def publish(count):
                if count == 1: (parent / "ready.json").write_bytes(raw)
            transport, calls = self.owned_read_transport(root, after_call=publish)
            device = Device("NEVER_EXECUTED_ADB", "HOST_ONLY", root)
            instrument = SimpleNamespace(poll=lambda: None)
            with patch("scripts.android_preserved_datagram.subprocess.run", side_effect=transport), \
                    patch("scripts.android_preserved_datagram.time.monotonic", side_effect=[0, 0, 0.25]), \
                    patch("scripts.android_preserved_datagram.time.sleep") as sleep:
                self.assertEqual(raw, wait_owned(device, RUN, "ready.json", instrument, 120))
            self.assertEqual(2, len(calls)); sleep.assert_called_once_with(0.25)

    def test_private_read_permission_transport_and_unframed_errors_are_terminal(self):
        cases = [(1, b"", b"run-as: permission denied"), (1, b"", b"device offline"),
                 (0, b"cat: No such file or directory\n", b""),
                 (44, b"", b""), (44, b"netpilot_owned_absent=foreign\n", b""),
                 (44, f"netpilot_owned_absent=files/datagramlab/{RUN}/ready.json\n".encode(), b"permission denied")]
        for code, stdout, stderr in cases:
            with self.subTest(code=code, stdout=stdout, stderr=stderr), tempfile.TemporaryDirectory() as directory:
                device = Device("NEVER_EXECUTED_ADB", "HOST_ONLY", Path(directory))
                with patch("scripts.android_preserved_datagram.subprocess.run",
                        return_value=subprocess.CompletedProcess([], code, stdout=stdout, stderr=stderr)), \
                        self.assertRaises((DatagramGateError, json.JSONDecodeError)):
                    device.private_read(RUN, "ready.json", optional=True)

    def test_owned_read_rejects_missing_parent_symlink_and_non_regular_checkpoint(self):
        for kind in ("missing_parent", "parent_symlink", "symlink", "dangling_symlink", "directory", "fifo"):
            with self.subTest(kind=kind), tempfile.TemporaryDirectory() as directory:
                root = Path(directory); parent = root / f"files/datagramlab/{RUN}"; parent.mkdir(parents=True)
                file = parent / "ready.json"
                if kind == "missing_parent": parent.rmdir()
                elif kind == "parent_symlink":
                    parent.rmdir(); target = root / "elsewhere"; target.mkdir(); parent.symlink_to(target, target_is_directory=True)
                elif kind in ("symlink", "dangling_symlink"):
                    target = root / "target.json"
                    if kind == "symlink": target.write_bytes(b"{}")
                    file.symlink_to(target)
                elif kind == "directory": file.mkdir()
                else: os.mkfifo(file)
                transport, _ = self.owned_read_transport(root)
                device = Device("NEVER_EXECUTED_ADB", "HOST_ONLY", root)
                with patch("scripts.android_preserved_datagram.subprocess.run", side_effect=transport), \
                        self.assertRaises((DatagramGateError, json.JSONDecodeError)):
                    device.private_read(RUN, "ready.json", optional=True)

    def test_invalid_checkpoint_is_terminal_and_original_bytes_remain_private(self):
        for raw in (b"", b'{"unfinished":', b"[]"):
            with self.subTest(raw=raw), tempfile.TemporaryDirectory() as directory:
                root = Path(directory); parent = root / f"files/datagramlab/{RUN}"; parent.mkdir(parents=True)
                (parent / "ready.json").write_bytes(raw)
                transport, _ = self.owned_read_transport(root)
                device = Device("NEVER_EXECUTED_ADB", "HOST_ONLY", root)
                with patch("scripts.android_preserved_datagram.subprocess.run", side_effect=transport), \
                        self.assertRaises((DatagramGateError, json.JSONDecodeError)):
                    device.private_read(RUN, "ready.json", optional=True)
                retained = list(root.glob("private-read-failure-*.stdout"))
                self.assertEqual(1, len(retained)); self.assertEqual(raw, retained[0].read_bytes())
                self.assertEqual(0o600, retained[0].stat().st_mode & 0o777)

    def coordination_run(self, root, *, primary=None, report_failure=None, client_failure=None, wait_failure=None,
                         quiet_failure=None, diagnostic_failure=None, passed=False):
        """Exercise the real run_case finally order with no SDK or network calls."""
        server = root / "server"; server.mkdir()
        manifest_raw = encoded(manifest()); (server / "manifest.json").write_bytes(manifest_raw)
        for name in ("calibration.json", "protocol-calibration.json"):
            (server / name).write_bytes(encoded({"run_id": RUN, "passed": True}))
        app = root / "app.apk"; app.write_bytes(b"host-only-app")
        helper = root / "helper.apk"; helper.write_bytes(b"host-only-helper")
        proof = root / "client.json"; proof.write_bytes(b"{}")
        build = root / "build.txt"; build.write_text("source_sha256=" + "a" * 64 + "\n")
        args = SimpleNamespace(out=root / "run", host_gate_evidence=root / "host.json", build_evidence=build,
            server_directory=server, run=RUN, client_build_evidence=proof, client_binary=root / "client",
            adb="NEVER_EXECUTED_ADB", serial="HOST_ONLY", expected_api=29, app_apk=app, test_apk=helper, aar=root / "aar")
        staged = []; clients = []; preflights = []; launched = []
        args.observed_preflight_labels = preflights; args.observed_launched_commands = launched
        class FakeDevice:
            prefix = ["NEVER_EXECUTED_ADB", "-s", "HOST_ONLY"]
            def __init__(self, *unused): pass
            def preflight(self, label): preflights.append(label)
            def stage_file(self, run, name, body, **unused): staged.append((name, body))
            def private_read(self, run, name, **unused):
                if report_failure is not None: raise report_failure
                return encoded({"passed": passed, "temporary_deleted": True,
                    "original_profiles_policy_preferences_and_pending_preserved": True})
            def call(self, arguments, **unused):
                if arguments[:2] == ["shell", "getprop"]:
                    body = b"29" if arguments[-1] == "ro.build.version.sdk" else b"arm64-v8a"
                elif arguments[:2] == ["shell", "sha256sum"]:
                    body = (sha(b"host-only-client" if arguments[-1].endswith("/client") else manifest_raw) + "  owned\n").encode()
                elif len(arguments) > 1 and arguments[0] == "shell" and arguments[1].endswith("/client"):
                    clients.append(arguments)
                    if client_failure is not None: raise client_failure
                    if not passed: raise AssertionError("this failure regression must never launch successful client workloads")
                    body = encoded({"passed": True, "run_id": RUN, "manifest_sha256": sha(manifest_raw), "uid": 2000})
                else: body = b"host-only-device-read"
                return subprocess.CompletedProcess([], 0, stdout=body, stderr=b"")
        class FakeInstrument:
            def __init__(self, argv, *, stdout, **unused):
                self.pid = 12345; launched.append(argv)
                self.returncode = None
                stdout.write(b"OK (1 test)\nINSTRUMENTATION_CODE: -1\n" if passed else b"FAILURES!!!\nTests run: 1, Failures: 1\n"); stdout.flush()
            def poll(self): return self.returncode
            def wait(self, *, timeout):
                self.timeout = timeout
                if wait_failure is not None: raise wait_failure
                self.returncode = 0; return self.returncode
        gate = {"gate": {"run_id": RUN}, "log": {"sha256": "b" * 64}, "identity_after": {"validation_inputs_sha256": "c" * 64}}
        ready = encoded({"run_id": RUN, "dns": "172.19.0.2:53", "address_family": "ipv4", "control_family": "ipv4", "learning_expected": False})
        with ExitStack() as stack:
            for name, kwargs in [("verify_receipt", {"return_value": gate}), ("checked_command", {}),
                    ("assert_quiet", {"side_effect": quiet_failure} if quiet_failure is not None else {}),
                    ("diagnostic_tar", {"side_effect": diagnostic_failure} if diagnostic_failure is not None else {}),
                    ("client_identity", {"return_value": b"host-only-client"}), ("Device", {"new": FakeDevice}),
                    ("capture", {"return_value": {}}), ("verify_runtime_retention", {}), ("subprocess.Popen", {"new": FakeInstrument}),
                    ("wait_owned", {"side_effect": primary} if primary is not None else {"return_value": ready})]:
                stack.enter_context(patch("scripts.android_preserved_datagram." + name, **kwargs))
            try:
                with patch("builtins.print"): run_case(args)
            except Exception as error: caught = error
            else:
                if not passed: self.fail("an Android failure must never produce a successful run")
                caught = None
        return args, caught, staged, clients

    def test_primary_read_failure_survives_later_android_failure(self):
        with tempfile.TemporaryDirectory() as directory:
            primary = json.JSONDecodeError("captured checkpoint was not JSON", "DO_NOT_DUMP_PAYLOAD", 0)
            args, caught, staged, clients = self.coordination_run(Path(directory), primary=primary)
            self.assertIs(primary, caught)
            self.assertEqual([], clients); self.assertFalse(any(name == "client-results.json" for name, _ in staged))
            diagnostic = (args.out / ".private/failure-primary.json").read_bytes()
            self.assertLessEqual(len(diagnostic), 16 * 1024)
            self.assertNotIn(b"DO_NOT_DUMP_PAYLOAD", diagnostic)
            self.assertEqual("JSONDecodeError", json.loads(diagnostic)["type"])
            secondary = list((args.out / ".private").glob("failure-secondary-*.json"))
            self.assertEqual(1, len(secondary))
            self.assertIn("instrumentation_did_not_complete", secondary[0].read_text())
            self.assertFalse((args.out / "run-result.json").exists()); self.assertFalse((args.out / "verified.json").exists())

    def test_primary_is_not_replaced_by_report_read_failure(self):
        with tempfile.TemporaryDirectory() as directory:
            primary = DatagramGateError("original_host_read_failed")
            args, caught, _, _ = self.coordination_run(Path(directory), primary=primary,
                report_failure=DatagramGateError("later_report_read_failed"))
            self.assertIs(primary, caught)
            secondary = list((args.out / ".private").glob("failure-secondary-*.json"))
            self.assertEqual(2, len(secondary))
            self.assertTrue(any("later_report_read_failed" in path.read_text() for path in secondary))

    def test_late_quiet_failure_keeps_staging_distinct_from_actual_workload_launch(self):
        with tempfile.TemporaryDirectory() as directory:
            primary = RuntimeError("later_target_became_active")
            args, caught, _, clients = self.coordination_run(Path(directory), quiet_failure=primary)
            self.assertIs(primary, caught)
            self.assertEqual([], args.observed_launched_commands); self.assertEqual([], clients)
            self.assertFalse(json.loads((args.out/"started.json").read_bytes())["instrumentation_launched"])
            self.assertEqual("before_workload_system_quiet", json.loads(
                (args.out/".private/failure-primary.json").read_bytes())["stage"])
            self.assertFalse((args.out/".private/workload-launch.json").exists())

    def test_original_failure_survives_readonly_diagnostic_failure_without_second_preflight(self):
        with tempfile.TemporaryDirectory() as directory:
            primary = RuntimeError("first_owned_checkpoint_error")
            args, caught, _, _ = self.coordination_run(Path(directory), primary=primary,
                diagnostic_failure=OSError("later_readonly_TAR_transport_error"))
            self.assertIs(primary, caught)
            self.assertEqual(["before-preflight"], args.observed_preflight_labels)
            self.assertEqual("first_owned_checkpoint_error", json.loads(
                (args.out/".private/failure-primary.json").read_bytes())["message"])
            self.assertEqual("readonly_unstable_TAR_capture", json.loads(
                (args.out/".private/failure-diagnostic-capture.json").read_bytes())["stage"])
            self.assertFalse((args.out/"run-result.json").exists())

    def test_primary_survives_later_instrument_wait_error(self):
        with tempfile.TemporaryDirectory() as directory:
            primary = DatagramGateError("original_host_read_failed")
            args, caught, _, _ = self.coordination_run(Path(directory), primary=primary,
                wait_failure=OSError("later_wait_failed"))
            self.assertIs(primary, caught)
            secondary = list((args.out / ".private").glob("failure-secondary-*.json"))
            self.assertEqual(2, len(secondary))
            self.assertTrue(any(json.loads(path.read_text())["stage"] == "instrumentation_wait" for path in secondary))

    def test_client_primary_keeps_original_partial_result_cleanup_then_fails(self):
        with tempfile.TemporaryDirectory() as directory:
            primary = DatagramGateError("original_external_client_failed")
            args, caught, staged, clients = self.coordination_run(Path(directory), client_failure=primary)
            self.assertIs(primary, caught); self.assertEqual(1, len(clients))
            self.assertEqual([b"[]\n"], [body for name, body in staged if name == "client-results.json"])
            self.assertFalse((args.out / "run-result.json").exists())

    def test_original_success_still_requires_eight_clients_and_separate_peer_join(self):
        with tempfile.TemporaryDirectory() as directory:
            args, caught, staged, clients = self.coordination_run(Path(directory), passed=True)
            self.assertIsNone(caught); self.assertEqual(8, len(clients))
            self.assertEqual(1, sum(name == "cold-results.json" for name, _ in staged))
            self.assertEqual(1, sum(name == "client-results.json" for name, _ in staged))
            result = json.loads((args.out / "run-result.json").read_text())
            self.assertEqual("completed_pending_independent_peer_join", result["run_status"])
            self.assertFalse(result["full_l4a_l4b_acceptance"])
            self.assertFalse((args.out / "verified.json").exists())

    def verifier_fixture(self, root):
        out, server = root / "run", root / "server"
        private = out / ".private"; private.mkdir(parents=True); server.mkdir()
        raw = encoded(manifest())
        state = {"run": RUN, "run_status": "completed_pending_independent_peer_join", "source_sha256": "a" * 64,
                 "app_apk_sha256": "b" * 64, "test_apk_sha256": "c" * 64,
                 "client_sha256": "d" * 64, "manifest_sha256": sha(raw)}
        (out / "run-result.json").write_bytes(encoded(state)); (private / "manifest.json").write_bytes(raw)
        (private / "candidate-build-evidence.txt").write_text("\n".join(f"{key}={state[key]}" for key in
            ("source_sha256", "app_apk_sha256", "test_apk_sha256")))
        (private / "client-build.json").write_bytes(encoded({"source_sha256": state["source_sha256"], "binary_sha256": state["client_sha256"]}))
        (private / "android-report.json").write_bytes(b"{}")
        for name in CLIENT_NAMES: (private / name).write_bytes(b"{}")
        for name in ("before-retention.json", "after-retention.json"): (private / name).write_bytes(b"{}")
        (server / "manifest.json").write_bytes(raw)
        (server / "cleanup.json").write_bytes(encoded({"run_id": RUN, "fixture_closed": True}))
        (server / "protocol-evidence.json").write_bytes(b"{}")
        return argparse.Namespace(out=out, server_directory=server, run=RUN)

    def test_verify_delegates_unchanged_strict_v2_join_and_runtime_retention(self):
        with tempfile.TemporaryDirectory() as directory:
            args = self.verifier_fixture(Path(directory))
            audit = SimpleNamespace(audit_directory=lambda *args, **kwargs: None)
            with patch("scripts.android_preserved_datagram.module", return_value=audit), \
                    patch.object(audit, "audit_directory", return_value={"passed_scoped_receipt_audit": True}) as joined, \
                    patch("scripts.android_preserved_datagram.verify_runtime_retention") as retained, \
                    patch("builtins.print"):
                verify_case(args)
            self.assertEqual({"require_quic_source_trace": True}, joined.call_args.kwargs)
            retained.assert_called_once_with({}, {}, "b" * 64)
            result = json.loads((args.out / "verified.json").read_text())
            self.assertFalse(result["full_l4a_l4b_acceptance"])
            self.assertFalse(result["enhancement_effectiveness_acceptance"])

    def test_failed_strict_join_remains_failed_with_original_receipt_and_no_acceptance(self):
        with tempfile.TemporaryDirectory() as directory:
            args = self.verifier_fixture(Path(directory))
            result = {"passed_scoped_receipt_audit": False, "issues": ["synthetic packet multiplicity mismatch"]}
            audit = SimpleNamespace(audit_directory=lambda *args, **kwargs: copy.deepcopy(result))
            with patch("scripts.android_preserved_datagram.module", return_value=audit), \
                    patch("scripts.android_preserved_datagram.verify_runtime_retention") as retained:
                with self.assertRaisesRegex(DatagramGateError, "strict_datagram_receipt_join_failed"):
                    verify_case(args)
            retained.assert_not_called()
            self.assertFalse((args.out / "verified.json").exists())
            self.assertEqual(result, json.loads((args.out / ".private/strict-datagram-join.json").read_text()))

    def aggregate_retention_fixture(self):
        # Synthetic projected history, not a device capture or packet-join proof.
        return {"evidence_version": 2, "profile_bodies_verified": True,
                "serial": "HOST_ONLY", "installed_apk_sha256": "b" * 64,
                "core_schema": 1, "captured_unix_ms": 100, "profile_count": 1, "rule_count": 1,
                "lineage_sha256": "c" * 64, "preferences_sha256": "d" * 64,
                "host_lineage_sha256": "e" * 64, "routing_policy_handoff_sha256": "f" * 64,
                "private_documents": {"target_intent": {"state": "absent"}},
                "protected_configuration": {"profiles": {"original": "retained"}}, "core_identity": {},
                "core_history": {"runtime_history": {"rows": {
                    f"{i:064x}": {"payload_sha256": "a" * 64} for i in range(30000)}}},
                "host_history": {}, "metadata_counters": {},
                "protected_authority": {kind: {"present": False, "rows": {}}
                                        for kind in ("grant", "persistent", "temporary")}}

    def test_verify_accepts_large_aggregate_projections_with_original_retention(self):
        with tempfile.TemporaryDirectory() as directory:
            args = self.verifier_fixture(Path(directory)); projection = self.aggregate_retention_fixture()
            raw = encoded(projection); self.assertGreater(len(raw), 4 * 1024 * 1024)
            for name in ("before-retention.json", "after-retention.json"):
                (args.out / ".private" / name).write_bytes(raw)
            checker = SimpleNamespace(audit_directory=lambda *a, **k: {"passed_scoped_receipt_audit": True})
            # Only packet audit is stubbed. The real unchanged runtime-retention
            # verifier must accept every original aggregate history row.
            with patch("scripts.android_preserved_datagram.module", return_value=checker), patch("builtins.print"):
                verify_case(args)
            self.assertEqual("passed", json.loads((args.out / "verified.json").read_bytes())["owned_original_rule_ipv4_UDP_QUIC_slice"])

    def test_large_projection_does_not_weaken_original_retention_failure(self):
        with tempfile.TemporaryDirectory() as directory:
            args = self.verifier_fixture(Path(directory)); before = self.aggregate_retention_fixture(); after = copy.deepcopy(before)
            after["protected_configuration"]["profiles"]["original"] = "changed"
            for name, value in (("before-retention.json", before), ("after-retention.json", after)):
                (args.out / ".private" / name).write_bytes(encoded(value))
            checker = SimpleNamespace(audit_directory=lambda *a, **k: {"passed_scoped_receipt_audit": True})
            with patch("scripts.android_preserved_datagram.module", return_value=checker), self.assertRaises(RetentionError):
                verify_case(args)
            self.assertFalse((args.out / "verified.json").exists())
            self.assertTrue(json.loads((args.out / ".private/strict-datagram-join.json").read_bytes())["passed_scoped_receipt_audit"])

    def test_small_record_limit_and_artifact_ceiling_are_still_enforced(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "record.json"
            path.write_bytes(b"x" * (4 * 1024 * 1024 + 1))
            with self.assertRaisesRegex(DatagramGateError, "bounded_regular_input_required"): read(path)
            with path.open("wb") as stream: stream.truncate(MAX_ARCHIVE + 1)
            with self.assertRaisesRegex(DatagramGateError, "bounded_regular_input_required"): read(path, MAX_ARCHIVE)


if __name__ == "__main__":
    unittest.main()
