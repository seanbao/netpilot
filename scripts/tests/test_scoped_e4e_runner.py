import argparse
import importlib.util
import json
import os
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch


LAB = Path(__file__).resolve().parents[1] / "targetlab"
sys.path.insert(0, str(LAB))
SPEC = importlib.util.spec_from_file_location("scoped_e4e_runner_under_test", LAB / "run_scoped_e4e_independent.py")
RUNNER = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(RUNNER)


class ScopedE4ERunnerTests(unittest.TestCase):
    def args(self, root, mode="smoke"):
        return argparse.Namespace(receipt=root / "tmp" / "fresh", run_id="0123456789abcdef",
                                  direction="proxy_to_direct", mode=mode)

    def test_inherited_child_or_legacy_lab_cannot_override_parent_schedule(self):
        args = argparse.Namespace(direction="direct_to_proxy", mode="full", run_id="0123456789abcdef")
        with patch.dict(os.environ, {"NETPILOT_E4E_CHILD_ARM": "raw_direct",
                                    "NETPILOT_E4E_NEGATIVE_SCENARIO": "equal_paths",
                                    "NETPILOT_TRANSFER_LAB_CHILD": "legacy",
                                    "NETPILOT_SCOPED_REPEATED_RESOURCE_DIR": "/unrelated",
                                    "GOFLAGS": "-run=Other", "GOENV": "/unrelated"}):
            env = RUNNER.clean_environment(args, Path("/receipt/run"), Path("/fixed/contract"))
        for key in ("NETPILOT_E4E_CHILD_ARM", "NETPILOT_E4E_NEGATIVE_SCENARIO",
                    "NETPILOT_TRANSFER_LAB_CHILD", "NETPILOT_SCOPED_REPEATED_RESOURCE_DIR"):
            self.assertNotIn(key, env)
        self.assertEqual(env["NETPILOT_E4E_DIRECTION"], "direct_to_proxy")
        self.assertEqual(env["NETPILOT_E4E_MODE"], "full")
        self.assertEqual(env["NETPILOT_E4E_RUN_ID"], "0123456789abcdef")
        self.assertEqual((env["GOENV"], env["GOFLAGS"], env["GOTOOLCHAIN"]), ("off", "", "local"))

    def test_changed_original_contract_is_rejected_without_refresh(self):
        with patch.object(Path, "read_bytes", return_value=b"changed contract"):
            with self.assertRaisesRegex(ValueError, "contract bytes changed"):
                RUNNER.frozen_contract("proxy_to_direct")

    def test_original_negative_contract_selection_keeps_samples_and_thresholds(self):
        for scenario in RUNNER.NEGATIVE_SCENARIOS:
            path, raw, spec = RUNNER.frozen_contract("proxy_to_direct", scenario)
            self.assertEqual(path.name, "e4e_independent_native_negative_contract.json")
            self.assertEqual(RUNNER.digest(raw), RUNNER.NEGATIVE_CONTRACT[1])
            self.assertEqual((spec["schema_version"], spec["paired_blocks"], len(spec["arms"])), (3, 20, 5))
            self.assertEqual((spec["request_deadline_seconds"], spec["arm_deadline_seconds"], spec["run_deadline_minutes"]), (24, 95, 50))
            self.assertEqual((spec["maximum_matched_median_deviation_percent"], spec["maximum_warm_regression_percent"]), (10, 10))
        for direction, scenario in (("direct_to_proxy", "equal_paths"), ("proxy_to_direct", "unknown")):
            with self.assertRaisesRegex(ValueError, "original forward negative"):
                RUNNER.frozen_contract(direction, scenario)

    def test_explicit_negative_is_owned_not_inherited(self):
        args = argparse.Namespace(direction="proxy_to_direct", mode="smoke", run_id="0123456789abcdef", negative_scenario="origin_limited")
        with patch.dict(os.environ, {"NETPILOT_E4E_NEGATIVE_SCENARIO": "application_limited", "NETPILOT_E4E_CHILD_ARM": "raw_direct"}):
            env = RUNNER.clean_environment(args, Path("/receipt/run"), Path("/fixed/negative"))
        self.assertEqual(env["NETPILOT_E4E_NEGATIVE_SCENARIO"], "origin_limited")
        self.assertNotIn("NETPILOT_E4E_CHILD_ARM", env)

    def test_invalid_identity_or_existing_receipt_never_runs_go(self):
        with tempfile.TemporaryDirectory(prefix="netpilot-e4e-runner-") as temporary:
            root = Path(temporary)
            (root / "tmp").mkdir()
            args = self.args(root)
            args.run_id = "invalid"
            with patch.object(RUNNER, "ROOT", root), patch.object(RUNNER.subprocess, "run") as invoked:
                with self.assertRaisesRegex(ValueError, "16-hex"):
                    RUNNER.run(args)
                invoked.assert_not_called()
            args.run_id = "0123456789abcdef"
            args.receipt.mkdir()
            with patch.object(RUNNER, "ROOT", root), patch.object(RUNNER.subprocess, "run") as invoked:
                with self.assertRaisesRegex(ValueError, "fresh absent"):
                    RUNNER.run(args)
                invoked.assert_not_called()

    def test_workload_start_retains_observed_process_identity_before_wait(self):
        with tempfile.TemporaryDirectory(prefix="netpilot-e4e-runner-") as temporary:
            receipt = Path(temporary)
            with patch.object(RUNNER.subprocess, "Popen") as popen:
                process = popen.return_value.__enter__.return_value
                process.pid = 54321
                process.wait.return_value = 4
                result = RUNNER.execute_workload(["retained-test-binary", "-test.v"], cwd=receipt,
                                                 env={}, stdin=RUNNER.subprocess.DEVNULL,
                                                 stdout=RUNNER.subprocess.DEVNULL,
                                                 stderr=RUNNER.subprocess.STDOUT, receipt=receipt)
            started = json.loads((receipt / "workload-started.json").read_bytes())
            self.assertEqual((result.actual_pid, result.returncode), (54321, 4))
            self.assertEqual(started["actual_parent_pid"], 54321)
            self.assertEqual(started["argv"], ["retained-test-binary", "-test.v"])
            self.assertFalse(started["accepted_full_batch"])
            process.wait.assert_called_once_with()

    def exercise(self, compile_exit=0, run_exit=0, changed_after_compile=False,
                 changed_after_run=False, changed_binary=False, missing_binary=False,
                 source_error=False, start_error=False, compile_start_error=False,
                 toolchain_error=False, mode="smoke", negative_scenario=None):
        with tempfile.TemporaryDirectory(prefix="netpilot-e4e-runner-") as temporary:
            root = Path(temporary)
            (root / "tmp").mkdir()
            args = self.args(root, mode)
            args.negative_scenario = negative_scenario
            original = [{"path": "go.mod", "sha256": "frozen"}]
            after_compile = [{"path": "go.mod", "sha256": "changed"}] if changed_after_compile else original
            after_run = [{"path": "go.mod", "sha256": "changed after run"}] if changed_after_run else original
            calls = []

            def actual_stub(argv, **kwargs):
                calls.append(argv)
                if len(calls) == 1 and compile_start_error:
                    raise OSError("test compiler start failed")
                if len(calls) == 1 and compile_exit == 0:
                    (args.receipt / "scoped-e4e-native.test").write_bytes(b"retained fake binary for runner unit test")
                elif len(calls) == 2:
                    if start_error:
                        raise OSError("test process start failed")
                    if changed_binary:
                        (args.receipt / "scoped-e4e-native.test").write_bytes(b"changed binary after workload")
                    if missing_binary:
                        (args.receipt / "scoped-e4e-native.test").unlink()
                return argparse.Namespace(returncode=compile_exit if len(calls) == 1 else run_exit, actual_pid=75301)

            with patch.object(RUNNER, "ROOT", root), \
                    patch.object(RUNNER, "frozen_contract", return_value=(root / "contract", b"fixed", {"paired_blocks": 20, "minimum_valid_samples_per_arm_phase": 20})), \
                    patch.object(RUNNER, "source_snapshot", side_effect=[original, after_compile, OSError("test source unreadable") if source_error else after_run]), \
                    patch.object(RUNNER.subprocess, "check_output", side_effect=OSError("test toolchain unavailable") if toolchain_error else None, return_value="go version go1.25.5 linux/amd64\n"), \
                    patch.object(RUNNER.subprocess, "run", side_effect=actual_stub), \
                    patch.object(RUNNER, "execute_workload", side_effect=actual_stub), \
                    patch("builtins.print"):
                result = RUNNER.run(args)
            exits = json.loads((args.receipt / "actual-exits.json").read_bytes())
            preflight_path = args.receipt / "run" / "source-preflight.json"
            preflight = json.loads(preflight_path.read_bytes()) if preflight_path.exists() else None
            return result, exits, preflight, calls

    def test_compile_failure_is_retained_and_no_workload_started(self):
        result, exits, preflight, calls = self.exercise(compile_exit=2)
        self.assertEqual(result, 2)
        self.assertEqual(exits["compile"], 2)
        self.assertIsNone(exits["run"])
        self.assertIsNone(preflight)
        self.assertEqual(len(calls), 1)
        self.assertFalse(exits["accepted_full_batch"])

    def test_source_drift_during_compile_blocks_run_even_if_compile_green(self):
        result, exits, preflight, calls = self.exercise(changed_after_compile=True)
        self.assertEqual(result, 1)
        self.assertFalse(exits["source_equal"])
        self.assertIsNone(exits["run"])
        self.assertIsNone(preflight)
        self.assertEqual(len(calls), 1)

    def test_smoke_keeps_original_minimum_and_never_grants_acceptance(self):
        result, exits, preflight, calls = self.exercise()
        self.assertEqual(result, 0)
        self.assertEqual((preflight["planned_blocks"], preflight["minimum_valid_samples_per_arm_phase"]), (1, 20))
        self.assertTrue(preflight["compile_excluded"])
        self.assertTrue(preflight["race_enabled"])
        self.assertEqual(preflight["actual_parent_pid"], 75301)
        self.assertIn("-race", calls[0])
        self.assertIn("-test.timeout=52m", calls[1])
        self.assertEqual(preflight["source_before_sha256"], preflight["source_after_sha256"])
        self.assertEqual(preflight["binary_sha256"], preflight["binary_after_sha256"])
        self.assertLessEqual(preflight["compile_finished_unix_ns"], preflight["run_started_unix_ns"])
        for report in (exits, preflight):
            self.assertFalse(report["accepted_full_batch"])
            self.assertFalse(report["whole_goal_complete"])

    def test_negative_workload_selector_and_scenario_are_not_positive_gain_run(self):
        result, exits, preflight, calls = self.exercise(negative_scenario="equal_paths")
        self.assertEqual(result, 0)
        self.assertIn("-test.run=^TestE4EIndependentNegativeNativeArms$", calls[1])
        self.assertEqual(preflight["negative_scenario"], "equal_paths")
        self.assertEqual(exits["negative_scenario"], "equal_paths")
        self.assertEqual((preflight["planned_blocks"], preflight["minimum_valid_samples_per_arm_phase"]), (1, 20))
        self.assertFalse(preflight["accepted_full_batch"])

    def test_actual_workload_failure_is_retained_not_promoted(self):
        result, exits, preflight, calls = self.exercise(run_exit=3, mode="full")
        self.assertEqual(result, 3)
        self.assertEqual((exits["compile"], exits["run"]), (0, 3))
        self.assertEqual(preflight["planned_blocks"], 20)
        self.assertEqual(preflight["run_exit"], 3)
        self.assertFalse(preflight["accepted_full_batch"])
        self.assertEqual(len(calls), 2)

    def test_source_drift_after_green_workload_is_retained_and_fails(self):
        result, exits, preflight, calls = self.exercise(changed_after_run=True)
        self.assertEqual(result, 1)
        self.assertEqual(exits["run"], 0)
        self.assertFalse(exits["source_equal"])
        self.assertNotEqual(preflight["source_before_sha256"], preflight["source_after_sha256"])
        self.assertFalse(preflight["accepted_full_batch"])

    def test_binary_drift_after_green_workload_is_retained_and_fails(self):
        result, exits, preflight, calls = self.exercise(changed_binary=True)
        self.assertEqual(result, 1)
        self.assertEqual(exits["run"], 0)
        self.assertFalse(exits["binary_equal"])
        self.assertNotEqual(preflight["binary_sha256"], preflight["binary_after_sha256"])
        self.assertFalse(preflight["accepted_full_batch"])

    def test_missing_binary_after_workload_retains_failure_phase(self):
        result, exits, preflight, calls = self.exercise(missing_binary=True)
        self.assertEqual(result, 1)
        self.assertEqual(exits["failed_stage"], "binary_after_read")
        self.assertEqual(exits["exception_type"], "FileNotFoundError")
        self.assertEqual((exits["compile"], exits["run"]), (0, 0))
        self.assertFalse(preflight["accepted_full_batch"])

    def test_source_read_exception_after_workload_retains_failure_phase(self):
        result, exits, preflight, calls = self.exercise(source_error=True)
        self.assertEqual(result, 1)
        self.assertEqual(exits["failed_stage"], "final_source_snapshot")
        self.assertEqual(exits["exception_type"], "OSError")
        self.assertFalse(preflight["accepted_full_batch"])

    def test_process_start_exception_retains_unknown_run_without_acceptance(self):
        result, exits, preflight, calls = self.exercise(start_error=True)
        self.assertEqual(result, 1)
        self.assertEqual(exits["failed_stage"], "workload_start_or_wait")
        self.assertEqual(exits["compile"], 0)
        self.assertIsNone(exits["run"])
        self.assertFalse(preflight["accepted_full_batch"])

    def test_toolchain_query_exception_is_retained_without_compile(self):
        result, exits, preflight, calls = self.exercise(toolchain_error=True)
        self.assertEqual(result, 1)
        self.assertEqual(exits["failed_stage"], "toolchain_query")
        self.assertIsNone(exits["compile"])
        self.assertIsNone(exits["run"])
        self.assertFalse(preflight["accepted_full_batch"])
        self.assertEqual(calls, [])

    def test_compiler_start_exception_retains_unknown_compile_and_run(self):
        result, exits, preflight, calls = self.exercise(compile_start_error=True)
        self.assertEqual(result, 1)
        self.assertEqual(exits["failed_stage"], "compile_start_or_wait")
        self.assertIsNone(exits["compile"])
        self.assertIsNone(exits["run"])
        self.assertFalse(preflight["accepted_full_batch"])
        self.assertEqual(len(calls), 1)


if __name__ == "__main__":
    unittest.main()
