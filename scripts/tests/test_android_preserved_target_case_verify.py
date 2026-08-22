"""CLI boundary tests use a stub whole API; they do not prove retention."""
import contextlib
import hashlib
import io
import json
from pathlib import Path
import tempfile
from types import SimpleNamespace
import unittest
from unittest import mock

from scripts import android_preserved_target_case_verify as C


class TargetCaseVerifyEntryTest(unittest.TestCase):
    def setUp(self):
        self.directory = tempfile.TemporaryDirectory()
        self.addCleanup(self.directory.cleanup)
        self.root = Path(self.directory.name)
        self.output = self.root/"case"
        self.output.mkdir()
        self.peer = self.root/"peer"
        self.peer.mkdir()
        self.binding = self.root/"binding.json"
        self.value = {"run": "c"*32, "candidate": {"sourceV2": "a"*64, "app": {"sha256": "b"*64}}}
        self.binding.write_text(json.dumps(self.value))
        self.args = C.parser().parse_args(self.argv())
        self.calls = []

    def argv(self):
        result = ["--case", "temporary_ui", "--repo-root", str(C.ROOT),
                  "--binding", str(self.binding), "--binding-sha256",
                  hashlib.sha256(self.binding.read_bytes()).hexdigest(),
                  "--out-dir", str(self.output), "--peer-directory", str(self.peer)]
        for name in ("before-projection", "after-projection", "before-archive", "after-archive",
                     "workload-log", "actual-report"):
            file = self.root/name
            if not file.exists():
                file.write_bytes(b"synthetic CLI input; whole API is stubbed")
            result += ["--"+name, str(file)]
        return result

    def module(self, change=None):
        def function(**kwargs):
            self.calls.append(kwargs)
            result = {"schema": "netpilot.preserved-target-whole-case.v1", "run": "c"*32,
                      "case": kwargs["case"], "whole_retention_pass": True,
                      "original_strict_runtime_retention": {"status": "passed"},
                      "sourceV2": "a"*64, "appApkSha256": "b"*64}
            if change:
                change(result)
            return result
        return SimpleNamespace(SUPPORTED_PRESERVED_TARGET_CASES=C.CASES,
                               verify_preserved_target_case=function)

    def test_stub_whole_result_writes_exclusive_candidate_bound_file(self):
        with mock.patch.object(C, "load_whole_verifier", return_value=self.module()):
            C.verify(self.args)
        self.assertEqual(1, len(self.calls))
        self.assertEqual(self.value, self.calls[0]["binding"])
        self.assertEqual(self.args.before_archive, self.calls[0]["before_archive"])
        self.assertTrue(json.loads((self.output/"verified.json").read_text())["whole_retention_pass"])

    def test_wrong_binding_sha_never_calls_whole(self):
        self.args.binding_sha256 = "c"*64
        with mock.patch.object(C, "load_whole_verifier") as load, self.assertRaises(C.VerificationEntryError):
            C.verify(self.args)
        load.assert_not_called()

    def test_duplicate_binding_field_rejected(self):
        self.binding.write_bytes(b'{"candidate":{},"candidate":{}}')
        self.args.binding_sha256 = hashlib.sha256(self.binding.read_bytes()).hexdigest()
        with self.assertRaises(C.VerificationEntryError):
            C.verify(self.args)

    def test_unimplemented_whole_api_cannot_create_pass_file(self):
        with mock.patch.object(C, "load_whole_verifier", return_value=SimpleNamespace()), self.assertRaises(C.VerificationEntryError):
            C.verify(self.args)
        self.assertFalse((self.output/"verified.json").exists())

    def test_component_false_or_other_case_or_candidate_is_rejected(self):
        for key, value in (("whole_retention_pass", False), ("case", "persistent_ui"),
                           ("schema", "component_only"), ("run", "d"*32),
                           ("original_strict_runtime_retention", None),
                           ("sourceV2", "d"*64), ("appApkSha256", "d"*64)):
            with self.subTest(key=key), mock.patch.object(C, "load_whole_verifier", return_value=self.module(lambda result: result.update({key: value}))), self.assertRaises(C.VerificationEntryError):
                C.verify(self.args)
            self.assertFalse((self.output/"verified.json").exists())

    def test_existing_pass_is_preserved_without_rerunning_verifier(self):
        output = self.output/"verified.json"
        output.write_bytes(b"original")
        with mock.patch.object(C, "load_whole_verifier", return_value=self.module()), self.assertRaises(C.VerificationEntryError):
            C.verify(self.args)
        self.assertEqual([], self.calls)
        self.assertEqual(b"original", output.read_bytes())

    def test_symlink_input_is_rejected_before_whole(self):
        real = self.root/"original"
        real.write_bytes(b"unchanged")
        self.args.actual_report.unlink()
        self.args.actual_report.symlink_to(real)
        with mock.patch.object(C, "load_whole_verifier", return_value=self.module()), self.assertRaises(C.VerificationEntryError):
            C.verify(self.args)
        self.assertEqual([], self.calls)

    def test_binding_change_during_whole_does_not_emit_pass(self):
        def change(_):
            self.binding.write_text('{"changed":true}')
        with mock.patch.object(C, "load_whole_verifier", return_value=self.module(change)), self.assertRaises(C.VerificationEntryError):
            C.verify(self.args)
        self.assertFalse((self.output/"verified.json").exists())

    def test_failure_does_not_print_private_exception(self):
        module = self.module()
        module.verify_preserved_target_case = mock.Mock(side_effect=ValueError("private-secret"))
        stderr = io.StringIO()
        with mock.patch.object(C, "load_whole_verifier", return_value=module), contextlib.redirect_stderr(stderr):
            result = C.main(self.argv())
        self.assertEqual(1, result)
        self.assertEqual("preserved_target_case_verification=failed\n", stderr.getvalue())
        self.assertFalse((self.output/"verified.json").exists())


if __name__ == "__main__":
    unittest.main()
