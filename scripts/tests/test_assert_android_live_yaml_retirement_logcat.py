from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[2]
CONTRACT = ROOT / "scripts/assert_android_live_yaml_retirement_logcat.py"
RUN_ID = "l4a-20260720T010203Z-0123456789abcdef"
PID = 4812


def log_line(pid: int, message: str, tag: str = "NetpilotRetirementProof") -> str:
    return f"07-20 01:02:03.456  {pid:5d}  4901 I {tag}: {message}"


def marker(
    cycle: int,
    phase: str,
    generation: int,
    *,
    run_id: str = RUN_ID,
    pid: int = PID,
    prefix_pid: int | None = None,
    elapsed_ms: int | None = None,
) -> str:
    default_elapsed_ms = {
        (1, "retirement_begin"): 1_000,
        (1, "quiet_begin"): 2_000,
        (1, "retirement_end"): 12_000,
        (2, "retirement_begin"): 13_000,
        (2, "quiet_begin"): 14_000,
        (2, "retirement_end"): 24_000,
    }
    exact_elapsed_ms = (
        default_elapsed_ms[(cycle, phase)]
        if elapsed_ms is None
        else elapsed_ms
    )
    return log_line(
        pid if prefix_pid is None else prefix_pid,
        "NETPILOT_RETIREMENT_MARKER "
        f"run_id={run_id} cycle={cycle} phase={phase} "
        f"service_generation={generation} elapsed_ms={exact_elapsed_ms} pid={pid}",
    )


def valid_logcat(
    *,
    cycle_1_quiet: list[str] | None = None,
    cycle_2_quiet: list[str] | None = None,
) -> str:
    return "\n".join(
        [
            log_line(120, "historical noise", tag="Other"),
            marker(1, "retirement_begin", 41),
            log_line(PID, "Mihomo StopTun completed"),
            marker(1, "quiet_begin", 41),
            *(cycle_1_quiet or [log_line(PID, "context canceled")]),
            marker(1, "retirement_end", 41),
            marker(2, "retirement_begin", 42),
            log_line(PID, "Mihomo Shutdown completed"),
            marker(2, "quiet_begin", 42),
            *(cycle_2_quiet or [log_line(PID, "retirement remains quiet")]),
            marker(2, "retirement_end", 42),
        ]
    ) + "\n"


class AndroidLiveYamlRetirementLogcatContractTest(unittest.TestCase):
    def run_contract(
        self,
        text: str,
        *,
        run_id: str = RUN_ID,
    ) -> subprocess.CompletedProcess[str]:
        with tempfile.TemporaryDirectory() as temp_directory:
            logcat = Path(temp_directory) / "continuous-logcat.txt"
            logcat.write_text(text, encoding="utf-8")
            return subprocess.run(
                [
                    sys.executable,
                    str(CONTRACT),
                    "--logcat",
                    str(logcat),
                    "--run-id",
                    run_id,
                ],
                cwd=ROOT,
                text=True,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                check=False,
            )

    def test_accepts_two_exact_quiet_windows_and_generic_context_canceled(self) -> None:
        completed = self.run_contract(valid_logcat())

        self.assertEqual(completed.returncode, 0, msg=completed.stderr)
        self.assertIn("retirement_logcat_contract=passed", completed.stdout)
        self.assertIn(f"retirement_logcat_run_id={RUN_ID}", completed.stdout)
        self.assertIn(f"retirement_logcat_pid={PID}", completed.stdout)
        self.assertIn(
            "retirement_logcat_cycle_1_service_generation=41",
            completed.stdout,
        )
        self.assertIn(
            "retirement_logcat_cycle_2_service_generation=42",
            completed.stdout,
        )

    def test_rejects_missing_duplicate_or_out_of_order_markers(self) -> None:
        source = valid_logcat().splitlines()
        out_of_order = source.copy()
        out_of_order[1], out_of_order[3] = out_of_order[3], out_of_order[1]
        cases = {
            "missing": "\n".join(source[:-1]) + "\n",
            "duplicate": "\n".join(source + [source[-1]]) + "\n",
            "out_of_order": "\n".join(out_of_order) + "\n",
        }
        for name, text in cases.items():
            with self.subTest(name=name):
                completed = self.run_contract(text)
                self.assertEqual(completed.returncode, 1)
                self.assertIn("each cycle marker once and in order", completed.stderr)

    def test_rejects_pid_or_per_cycle_generation_drift(self) -> None:
        cases = {
            "pid": valid_logcat().replace(
                marker(1, "retirement_end", 41),
                marker(1, "retirement_end", 41, pid=PID + 1),
            ),
            "generation": valid_logcat().replace(
                marker(2, "quiet_begin", 42),
                marker(2, "quiet_begin", 99),
            ),
            "prefix_pid": valid_logcat().replace(
                marker(1, "quiet_begin", 41),
                marker(1, "quiet_begin", 41, prefix_pid=PID + 1),
            ),
        }
        for name, text in cases.items():
            with self.subTest(name=name):
                completed = self.run_contract(text)
                self.assertEqual(completed.returncode, 1)
                self.assertIn("retirement_logcat_contract=failed", completed.stderr)

    def test_rejects_short_quiet_window_elapsed_rollback_or_generation_rollback(self) -> None:
        cases = {
            "short_quiet": valid_logcat().replace(
                marker(1, "retirement_end", 41),
                marker(1, "retirement_end", 41, elapsed_ms=11_999),
            ),
            "elapsed_rollback": valid_logcat().replace(
                marker(1, "quiet_begin", 41),
                marker(1, "quiet_begin", 41, elapsed_ms=999),
            ),
            "generation_rollback": valid_logcat()
            .replace(marker(2, "retirement_begin", 42), marker(2, "retirement_begin", 40))
            .replace(marker(2, "quiet_begin", 42), marker(2, "quiet_begin", 40))
            .replace(marker(2, "retirement_end", 42), marker(2, "retirement_end", 40)),
        }
        for name, text in cases.items():
            with self.subTest(name=name):
                completed = self.run_contract(text)
                self.assertEqual(completed.returncode, 1)
                self.assertIn("retirement_logcat_contract=failed", completed.stderr)

    def test_rejects_explicit_teardown_errors_from_exact_pid_in_quiet_window(self) -> None:
        errors = (
            "VpnService.protect rejected socket",
            "mihomo platform is unavailable",
            "mihomo platform unavailable",
            "Mihomo runtime shutdown failed",
            "network monitor stop failed",
            "physical route clear failed",
            "close exact VPN TUN failed",
            "durable owner-free cleanup checkpoint failed",
            "VPN Service cleanup worker failed",
        )
        for error in errors:
            with self.subTest(error=error):
                completed = self.run_contract(
                    valid_logcat(cycle_1_quiet=[log_line(PID, error)])
                )
                self.assertEqual(completed.returncode, 1)
                self.assertIn("quiet interval", completed.stderr)
                self.assertIn(error.casefold(), completed.stderr.casefold())

    def test_ignores_same_error_from_another_pid_and_outside_quiet_window(self) -> None:
        text = valid_logcat(
            cycle_1_quiet=[
                log_line(PID + 99, "VpnService.protect rejected socket"),
                log_line(PID, "context canceled"),
            ]
        ).replace(
            marker(2, "retirement_begin", 42),
            log_line(PID, "Mihomo runtime shutdown failed")
            + "\n"
            + marker(2, "retirement_begin", 42),
        )

        completed = self.run_contract(text)

        self.assertEqual(completed.returncode, 0, msg=completed.stderr)

    def test_rejects_missing_target_run_and_unsafe_run_id(self) -> None:
        missing = self.run_contract(valid_logcat(), run_id="another-safe-run")
        unsafe = self.run_contract(valid_logcat(), run_id="unsafe run id")

        self.assertEqual(missing.returncode, 1)
        self.assertIn("actual=()", missing.stderr)
        self.assertEqual(unsafe.returncode, 1)
        self.assertIn("not a safe", unsafe.stderr)


if __name__ == "__main__":
    unittest.main()
