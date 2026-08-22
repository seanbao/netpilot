from __future__ import annotations

import copy
import json
from pathlib import Path
import tempfile
import unittest

from scripts.assert_android_native_runtime_process_kill import (
    NativeRuntimeProcessKillEvidenceError,
    verify_native_runtime_process_kill,
)


class NativeRuntimeProcessKillEvidenceTest(unittest.TestCase):
    def test_accepts_exact_independent_same_app_sigkill(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            freeze, kill = self._write_fixture(Path(directory))
            verify_native_runtime_process_kill(
                freeze_path=freeze,
                kill_evidence_path=kill,
                old_pid=101,
                app_uid=10135,
                package="app.netpilot.android",
            )

    def test_rejects_force_stop_pid_reuse_wrong_domain_and_invalid_timing(self) -> None:
        mutations = {
            "force-stop": {"package_force_stopped": True},
            "pid-reuse": {"target_start_ticks": 54322},
            "wrong-domain": {"killer_process_name": "app.netpilot.android"},
            "wrong-api": {"kill_api": "run-as kill"},
            "stopped": {"target_state_before_kill": "T"},
            "late": {"kill_observed_elapsed_ms": 26_001},
        }
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            freeze, baseline = self._write_fixture(root)
            baseline_value = json.loads(baseline.read_text(encoding="utf-8"))
            for name, mutation in mutations.items():
                with self.subTest(name=name):
                    candidate = root / f"kill-{name}.json"
                    value = copy.deepcopy(baseline_value)
                    value.update(mutation)
                    candidate.write_text(json.dumps(value), encoding="utf-8")
                    with self.assertRaises(NativeRuntimeProcessKillEvidenceError):
                        verify_native_runtime_process_kill(
                            freeze_path=freeze,
                            kill_evidence_path=candidate,
                            old_pid=101,
                            app_uid=10135,
                            package="app.netpilot.android",
                        )

    @staticmethod
    def _write_fixture(root: Path) -> tuple[Path, Path]:
        freeze = root / "freeze.json"
        kill = root / "kill.json"
        freeze.write_text(
            json.dumps(
                {
                    "old_pid": 101,
                    "old_process_start_ticks": 54321,
                    "frozen_unix_ms": 1_700_000_000_000,
                }
            ),
            encoding="utf-8",
        )
        kill.write_text(
            json.dumps(
                {
                    "schema_version": 1,
                    "ok": True,
                    "scenario": "native_runtime_process_death",
                    "target_pid": 101,
                    "target_start_ticks": 54321,
                    "target_process_name": "app.netpilot.android",
                    "target_state_before_kill": "S",
                    "target_uid": 10135,
                    "killer_pid": 202,
                    "killer_start_ticks": 54330,
                    "killer_process_name": "app.netpilot.android:native_runtime_killer",
                    "kill_api": "android.os.Process.killProcess",
                    "kill_signal": "SIGKILL",
                    "package_force_stopped": False,
                    "kill_requested_unix_ms": 1_700_000_000_100,
                    "kill_requested_elapsed_ms": 20_000,
                    "kill_observed_unix_ms": 1_700_000_000_120,
                    "kill_observed_elapsed_ms": 20_020,
                    "target_exit_observed": True,
                }
            ),
            encoding="utf-8",
        )
        return freeze, kill


if __name__ == "__main__":
    unittest.main()
