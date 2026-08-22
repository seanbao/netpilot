"""Synthetic receipts/mock runners only: never execute the complete host gate."""

import hashlib
import contextlib
import io
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest import mock

from scripts import android_host_gate_evidence as gate


def synthetic_log(source, run="verify-local-no-device.Ab12Xy"):
    return ("/usr/bin/bash -p scripts/verify-local-no-device.sh\n"
            "verify_local_no_device_gate_start=1\n"
            "verify_local_no_device_isolation=linux_bubblewrap_v1\n"
            f"verify_local_no_device_run_id={run}\n"
            f"verify_local_source_sha256_start={source}\n"
            "verify_local_no_device_isolation=validated\n"
            "verify_local_no_device_go_flags=-p=1\n"
            "synthetic fixture body, not an executed host gate\n"
            "verify_local_no_device_isolation=validated\n"
            "verify_local_no_device_go_flags=-p=1\n"
            f"verify_local_no_device_completion_gate=netpilot-no-device-complete-v1:{run}\n"
            f"verify_local_source_sha256_end={source}\n"
            "verify_local_no_device_gate_end=1\n"
            "verify_local_no_device_gate_exit=0\n").encode()


class Fixture(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.base = Path(temporary.name)
        self.root = self.base / "repo"
        self.root.mkdir()
        for name in gate.PUBLIC_FILES:
            self.write(name, "fixture " + name)
        for name in gate.PUBLIC_TREES:
            self.write(name + "/fixture.txt", "fixture " + name)
        self.write("ui/flutter/android/app/src/main/runtime.kt", "runtime")
        self.write(".github/workflows/quality.yml", "full validation")
        self.write("ui/flutter/test/goldens/current.png", b"synthetic golden")
        for name in ("LEGAL.md", "PRIVACY.md", "CONTRIBUTING.md"):
            self.write(name, name)
        self.out = self.base / "evidence"

    def write(self, relative, value):
        path = self.root / relative
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(value.encode() if isinstance(value, str) else value)
        return path

    def mock_run(self, *, code=0, body=None, change=None):
        def runner(command, **kwargs):
            self.assertEqual(command, list(gate.COMMAND))
            self.assertEqual(kwargs["cwd"], self.root)
            self.assertFalse(kwargs["check"])
            self.assertEqual(kwargs["stderr"], subprocess.STDOUT)
            kwargs["stdout"].write(body or synthetic_log(gate.current_identity(self.root)["public_source_sha256"]))
            if change is not None:
                change()
            return subprocess.CompletedProcess(command, code)
        return runner

    def receipt(self):
        return gate.run_gate(self.root, self.out, runner=self.mock_run(), environment={})

    def rewrite(self, path, value):
        path.write_bytes(gate.canonical_json(value))


class IdentityTest(Fixture):
    def test_python_hash_matches_gnu_manifest_format_and_order(self):
        for name in ("space name", "slash\\name", "new\nline", "carriage\rname", "中文"):
            self.write("fixtures/" + name, name)
        identity = gate.current_identity(self.root)
        # Independently execute only the hashing pipeline from the public
        # script, not its entrypoint, isolation setup, make, or any gate suite.
        script = """{
          printf '%%s\\0' %s
          find %s -type f ! -path '*/__pycache__/*' ! -name '*.pyc' ! -name '*.pyo' -print0
          find ui/flutter/android -type f ! -path '*/.gradle/*' ! -path '*/.kotlin/*' ! -path '*/build/*' ! -path '*/app/libs/*' ! -name '*.hprof' -print0
        } | LC_ALL=C sort -zu | xargs -0 sha256sum -- | sha256sum
        """ % (" ".join(gate.PUBLIC_FILES), " ".join(gate.PUBLIC_TREES))
        actual = subprocess.run(["/bin/bash", "-euo", "pipefail", "-c", script],
                                cwd=self.root, capture_output=True, check=True).stdout.split()[0].decode()
        self.assertEqual(actual, identity["public_source_sha256"])

    def test_all_source_and_validation_inputs_invalidate_the_receipt(self):
        receipt = self.receipt()
        for name in ("Makefile", "internal/fixture.txt", "scripts/fixture.txt",
                     "ui/flutter/test/fixture.txt", "ui/flutter/test/goldens/current.png",
                     "ui/flutter/android/app/src/main/runtime.kt", "ui/flutter/android/build.gradle.kts",
                     ".github/workflows/quality.yml", "LEGAL.md", "PRIVACY.md", "CONTRIBUTING.md"):
            with self.subTest(name=name):
                path = self.root / name
                old = path.read_bytes()
                path.write_bytes(old + b" changed")
                with self.assertRaises(gate.HostGateError):
                    gate.verify_receipt(self.root, receipt)
                path.write_bytes(old)
                gate.verify_receipt(self.root, receipt)

    def test_modes_are_bound_even_when_public_content_hash_is_unchanged(self):
        before = gate.current_identity(self.root)
        path = self.root / "scripts/fixture.txt"
        path.chmod(0o755)
        after = gate.current_identity(self.root)
        self.assertEqual(before["public_source_sha256"], after["public_source_sha256"])
        self.assertNotEqual(before["validation_inputs_sha256"], after["validation_inputs_sha256"])

    def test_generated_and_private_roots_do_not_invalidate_validation(self):
        before = gate.current_identity(self.root)
        for name in ("tmp/local-evidence/log", ".private/source.yaml", ".git/index",
                     "ui/flutter/build/output.apk", "ui/flutter/.dart_tool/package_config.json",
                     "ui/flutter/android/.gradle/state", "ui/flutter/android/app/build/output",
                     "ui/flutter/android/app/libs/local.aar", "ui/flutter/android/app/profile.hprof",
                     "scripts/__pycache__/cache.pyc", "mobile/cache.pyo"):
            self.write(name, "generated or private")
        self.assertEqual(before, gate.current_identity(self.root))

    def test_symbolic_source_and_missing_validation_roots_fail_closed(self):
        path = self.root / "scripts/fixture.txt"
        path.unlink()
        path.symlink_to(self.root / "Makefile")
        with self.assertRaises(gate.HostGateError):
            gate.current_identity(self.root)
        path.unlink()
        path.write_text("restored")
        (self.root / ".github/workflows/quality.yml").unlink()
        (self.root / ".github/workflows").rmdir()
        (self.root / ".github").rmdir()
        with self.assertRaises(gate.HostGateError):
            gate.current_identity(self.root)


class ParserTest(unittest.TestCase):
    def test_accepts_complete_public_gate_with_repeated_validated_checks(self):
        result = gate.parse_gate_log(synthetic_log("a" * 64))
        self.assertEqual(result["run_id"], "verify-local-no-device.Ab12Xy")
        self.assertEqual(result["public_source_sha256"], "a" * 64)

    def test_missing_duplicate_malformed_or_selected_records_fail_closed(self):
        good = synthetic_log("a" * 64)
        changes = {
            "missing completion": good.replace(b"verify_local_no_device_completion_gate=", b"not_completion="),
            "duplicate run": good.replace(b"verify_local_no_device_run_id=", b"verify_local_no_device_run_id=verify-local-no-device.Ab12Xy\nverify_local_no_device_run_id="),
            "foreign nonce": good.replace(b"complete-v1:verify-local-no-device.Ab12Xy", b"complete-v1:verify-local-no-device.Other1"),
            "changed source": good.replace(b"sha256_end=" + b"a" * 64, b"sha256_end=" + b"b" * 64),
            "probe": good.replace(b"completion_gate=", b"completion_probe="),
            "missing isolation": good.replace(b"isolation=validated", b"isolation=unvalidated"),
            "failed gate": good.replace(b"gate_exit=0", b"gate_exit=7"),
            "selected tests": good.replace(b"go_flags=-p=1", b"go_flags=-run=Selected"),
            "missing go flags": good.replace(b"verify_local_no_device_go_flags=-p=1\n", b""),
            "truncated log": good[:-1],
            "trailing output": good + b"another gate may have started\n",
            "binary log": good + b"\0\n",
            "invalid text": b"\xff" + good,
        }
        completion = next(line for line in good.splitlines(keepends=True) if b"completion_gate=" in line)
        changes["duplicate completion"] = good.replace(completion, completion + completion)
        source_end = next(line for line in good.splitlines(keepends=True) if b"sha256_end=" in line)
        changes["wrong order"] = good.replace(completion + source_end, source_end + completion)
        for name, raw in changes.items():
            with self.subTest(name=name), self.assertRaises(gate.HostGateError):
                gate.parse_gate_log(raw)


class ReceiptTest(Fixture):
    def test_mock_execution_binds_exact_command_complete_log_and_current_inputs(self):
        path = self.receipt()
        value = gate.verify_receipt(self.root, path)
        self.assertEqual(value["command"], ["/usr/bin/make", "verify-local"])
        self.assertEqual(value["exit_code"], 0)
        self.assertEqual(value["identity_before"], value["identity_after"])
        self.assertEqual(value["gate"]["completion_gate"],
                         "netpilot-no-device-complete-v1:" + value["gate"]["run_id"])
        self.assertEqual(hashlib.sha256((self.out / gate.LOG_NAME).read_bytes()).hexdigest(), value["log"]["sha256"])
        with self.assertRaises(gate.HostGateError):
            gate.run_gate(self.root, self.out, runner=self.mock_run(), environment={})

    def test_nonzero_real_exit_is_recorded_and_cannot_be_relabelled_success(self):
        with self.assertRaises(gate.HostGateError):
            gate.run_gate(self.root, self.out, runner=self.mock_run(code=19), environment={})
        value = json.loads((self.out / gate.RECEIPT_NAME).read_bytes())
        self.assertEqual(value["exit_code"], 19)
        self.assertTrue((self.out / gate.LOG_NAME).read_bytes().endswith(b"gate_exit=0\n"))
        with self.assertRaises(gate.HostGateError):
            gate.verify_receipt(self.root, self.out / gate.RECEIPT_NAME)

    def test_source_or_validation_changes_during_execution_are_not_a_pass(self):
        for name in ("internal/fixture.txt", ".github/workflows/quality.yml"):
            with self.subTest(name=name):
                self.out = self.base / ("changed-" + name.split("/")[0].lstrip("."))
                with self.assertRaises(gate.HostGateError):
                    gate.run_gate(self.root, self.out, environment={},
                        runner=self.mock_run(change=lambda: self.write(name, "changed during gate")))
                value = json.loads((self.out / gate.RECEIPT_NAME).read_bytes())
                self.assertEqual(value["exit_code"], 0)
                self.assertNotEqual(value["identity_before"], value["identity_after"])

    def test_tampered_log_foreign_root_and_untrusted_receipt_fields_fail(self):
        path = self.receipt()
        original = json.loads(path.read_bytes())
        for key, value in (("exit_code", True), ("command", ["make", "verify-local-inner"]),
                           ("gate", {"passed": True}), ("repo_root", str(self.base)),
                           ("identity_after", {})):
            with self.subTest(key=key):
                modified = dict(original, **{key: value})
                self.rewrite(path, modified)
                with self.assertRaises(gate.HostGateError):
                    gate.verify_receipt(self.root, path)
        self.rewrite(path, dict(original, passed=True))
        with self.assertRaises(gate.HostGateError):
            gate.verify_receipt(self.root, path)
        self.rewrite(path, original)
        with (self.out / gate.LOG_NAME).open("ab") as stream:
            stream.write(b"tampered\n")
        with self.assertRaises(gate.HostGateError):
            gate.verify_receipt(self.root, path)

    def test_selectors_and_injected_hooks_never_reach_a_runner(self):
        for key in gate.SELECTOR_ENV:
            runner = mock.Mock()
            with self.subTest(key=key), self.assertRaises(gate.HostGateError):
                gate.run_gate(self.root, self.out, runner=runner, environment={key: "not-empty"})
            runner.assert_not_called()
        selected = gate.gate_environment({"PATH": "/injected", "PYTHONPATH": "/hooks", "GOENV": "/chosen",
                                          "MAKELEVEL": "4", "HOME": str(self.base)})
        self.assertEqual(selected["PATH"], "/usr/bin:/bin")
        for key in ("PYTHONPATH", "GOENV", "MAKELEVEL"):
            self.assertNotIn(key, selected)

    def test_missing_symbolic_or_duplicate_json_receipts_are_evidence_errors(self):
        with self.assertRaises(gate.HostGateError):
            gate.verify_receipt(self.root, self.base / "missing.json")
        path = self.receipt()
        symbolic = self.base / "linked.json"
        symbolic.symlink_to(path)
        with self.assertRaises(gate.HostGateError):
            gate.verify_receipt(self.root, symbolic)
        raw = path.read_bytes()
        path.write_bytes(raw[:-2] + b',"schema":"duplicate"}\n')
        with self.assertRaises(gate.HostGateError):
            gate.verify_receipt(self.root, path)

    def test_cli_verification_never_executes_make_or_accepts_boolean_pass(self):
        path = self.receipt()
        with mock.patch.object(gate.subprocess, "run", side_effect=AssertionError("must not execute make")), contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(gate.main(["verify", "--repo-root", str(self.root), "--evidence", str(path)]), 0)
        with self.assertRaises(SystemExit), contextlib.redirect_stderr(io.StringIO()):
            gate.main(["verify", "--repo-root", str(self.root), "--evidence", str(path), "--passed"])


if __name__ == "__main__":
    unittest.main()
