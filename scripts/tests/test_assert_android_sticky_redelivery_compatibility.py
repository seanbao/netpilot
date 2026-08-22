from __future__ import annotations

import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[2]
VERIFIER = ROOT / "scripts/assert_android_sticky_redelivery_compatibility.py"
PACKAGE = "app.netpilot.android"
OLD_PID = 22751
MINIMUM_ABSENCE_MS = 175_000
CONTINUOUS_TOKEN = "cep1:" + "a" * 32


def queue_contract() -> str:
    return "\n".join(
        (
            "schema=netpilot.android-service-start-queue.v1",
            "service_start_queue_contract=passed",
            "service_start_queue_read_only=true",
            f"service_start_queue_component={PACKAGE}/.NetpilotVpnService",
            "service_start_queue_policy=empty_sticky",
            "service_start_queue_explicit_require_empty=true",
            "service_start_queue_explicit_require_empty_not_sticky=false",
            "service_start_queue_start_command_result=1",
            "service_start_queue_start_mode=sticky",
            "service_start_queue_delivered_start_count=0",
            "service_start_queue_delivered_start_ids=none",
            "service_start_queue_dxc_values=none",
            "service_start_queue_action_kinds=none",
            "service_start_queue_intent_actions=none",
            "",
        )
    )


def services_snapshot() -> str:
    return "\n".join(
        (
            "ACTIVITY MANAGER SERVICES (dumpsys activity services)",
            "  User 0 active services:",
            "  * ServiceRecord{abc123 u0 "
            f"{PACKAGE}/.NetpilotVpnService c:{PACKAGE}}}",
            f"    packageName={PACKAGE}",
            "    app=null",
            "    startRequested=true delayedStop=false stopIfKilled=false "
            "callStart=true lastStartId=2",
            " startCommandResult=1",
            "    restartReschedulingCount=0",
            "",
        )
    )


def api29_services_snapshot() -> str:
    return services_snapshot().replace(" startCommandResult=1\n", "")


def package_snapshot() -> str:
    return "\n".join(
        (
            f"Package [{PACKAGE}] (c196c73):",
            "  appId=10440",
            f"  pkg=Package{{646a9ff {PACKAGE}}}",
            "  User 0: ceDataInode=123 installed=true hidden=false "
            "suspended=false stopped=false notLaunched=false enabled=0",
            "  User 10: ceDataInode=456 installed=true hidden=false "
            "suspended=false stopped=true notLaunched=true enabled=0",
            "",
            "Queries:",
            "  system apps queryable:",
            "    User 0:",
            "      [android,com.oplus.athena]:",
            "",
        )
    )


def valid_files() -> dict[str, str]:
    freeze = {
        "schema_version": 1,
        "ok": True,
        "scenario": "native_runtime_process_death",
        "wake_evidence_mode": "sticky_authority_recovery",
        "freeze_phase": "frozen",
        "old_pid": OLD_PID,
    }
    timeline = [
        f"observed_unix_ms=1000 clock_status=0 pidof={OLD_PID} "
        "pidof_status=0",
        f"u0_a440 {OLD_PID} 1 S {PACKAGE}",
        "ps_status=0",
    ]
    for timestamp in range(1_100, 176_101, 1_000):
        timeline.extend(
            (
                f"observed_unix_ms={timestamp} clock_status=0 "
                "pidof=absent pidof_status=1",
                "ps_status=0",
            )
        )
    timeline.append("")
    thermal = "Thermal Status: 1\n"
    jobs = "\n".join(
        (
            "netpilot_app_uid=10440",
            "JobScheduler state:",
            "Pending queue:",
            "Active jobs:",
            "Idle contexts (0):",
            "",
        )
    )
    start_heartbeat = (
        "07-20 16:45:09.000 100 200 I NetpilotStickyCompatibility: "
        "app.netpilot continuous_evidence phase=start "
        f"token={CONTINUOUS_TOKEN}"
    )
    end_heartbeat = (
        "07-20 16:48:18.000 100 200 I NetpilotStickyCompatibility: "
        "app.netpilot continuous_evidence phase=end "
        f"token={CONTINUOUS_TOKEN}"
    )
    return {
        "freeze.json": json.dumps(freeze),
        "old-process-state-at-kill-boundary.txt": "\n".join(
            (
                "observed_process_state=S",
                "Name:\tnetpilot",
                "State:\tS (sleeping)",
                f"Pid:\t{OLD_PID}",
                "",
            )
        ),
        "service-start-queue-before-kill.txt": queue_contract(),
        "service-start-queue-after-quiesce.txt": queue_contract(),
        "recovery-wait-20s-services.txt": services_snapshot(),
        "recovery-wait-40s-services.txt": services_snapshot(),
        "recovery-wait-final-services.txt": services_snapshot(),
        "recovery-wait-20s-package.txt": package_snapshot(),
        "recovery-wait-40s-package.txt": package_snapshot(),
        "recovery-wait-final-package.txt": package_snapshot(),
        "recovery-wait-20s-thermal.txt": thermal,
        "recovery-wait-40s-thermal.txt": thermal,
        "recovery-wait-final-thermal.txt": thermal,
        "recovery-wait-20s-jobscheduler.txt": jobs,
        "recovery-wait-40s-jobscheduler.txt": jobs,
        "recovery-wait-final-jobscheduler.txt": jobs,
        "scheduler-environment-recovery-timeout.txt": (
            "scheduler_environment=ready\n"
        ),
        "continuous-evidence-health.txt": "\n".join(
            (
                "schema=netpilot.android-continuous-process-evidence.v1",
                f"continuous_evidence_token={CONTINUOUS_TOKEN}",
                "continuous_logcat_alive_before_stop=true",
                "continuous_process_timeline_alive_before_stop=true",
                "continuous_evidence_start_heartbeat_observed=true",
                "continuous_evidence_end_heartbeat_observed=true",
                "continuous_evidence_observation_end_unix_ms=176500",
                "",
            )
        ),
        "process-timeline.txt": "\n".join(timeline),
        "continuous-filtered-logcat.txt": "\n".join(
            (
                start_heartbeat,
                "07-20 16:45:10.929 100 200 I ActivityManager: "
                f"Start proc {OLD_PID}:{PACKAGE}/u0a440 for broadcast",
                "07-20 16:45:17.489 100 200 I ActivityManager: "
                f"Process {PACKAGE} (pid {OLD_PID}) has died: vis FGS",
                "07-20 16:45:18.000 100 200 I ActivityManager: "
                "Process unrelated.example (pid 99) has died: cached",
                end_heartbeat,
                "",
            )
        ),
    }


def insert_before_end_heartbeat(files: dict[str, str], line: str) -> None:
    marker = (
        "07-20 16:48:18.000 100 200 I NetpilotStickyCompatibility: "
        "app.netpilot continuous_evidence phase=end "
        f"token={CONTINUOUS_TOKEN}"
    )
    files["continuous-filtered-logcat.txt"] = files[
        "continuous-filtered-logcat.txt"
    ].replace(marker, f"{line}\n{marker}")


class AndroidStickyRedeliveryCompatibilityTest(unittest.TestCase):
    def run_verifier(
        self,
        files: dict[str, str],
        *,
        old_pid: int = OLD_PID,
        minimum_absence_ms: int = MINIMUM_ABSENCE_MS,
        device_api: int = 35,
    ) -> subprocess.CompletedProcess[str]:
        with tempfile.TemporaryDirectory() as temporary:
            evidence_dir = Path(temporary)
            for filename, body in files.items():
                (evidence_dir / filename).write_text(body, encoding="utf-8")
            return subprocess.run(
                (
                    sys.executable,
                    str(VERIFIER),
                    "--evidence-dir",
                    str(evidence_dir),
                    "--package",
                    PACKAGE,
                    "--old-pid",
                    str(old_pid),
                    "--minimum-absence-ms",
                    str(minimum_absence_ms),
                    "--device-api",
                    str(device_api),
                ),
                cwd=ROOT,
                text=True,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                check=False,
            )

    def assert_rejected(self, files: dict[str, str]) -> None:
        completed = self.run_verifier(files)
        self.assertEqual("", completed.stdout)
        self.assertEqual(1, completed.returncode, completed.stderr)
        self.assertIn(
            "Android sticky-redelivery compatibility evidence failed:",
            completed.stderr,
        )

    def test_accepts_exact_bounded_oem_non_redelivery_evidence(self) -> None:
        completed = self.run_verifier(valid_files())

        self.assertEqual(0, completed.returncode, completed.stderr)
        self.assertEqual(
            "\n".join(
                (
                    "schema=netpilot.android-sticky-redelivery-compatibility.v1",
                    "android_sticky_redelivery_compatibility="
                    "oem_redelivery_unavailable",
                    "android_sticky_redelivery_product_gate=not_failed",
                    "",
                )
            ),
            completed.stdout,
        )

    def test_api29_accepts_legacy_sticky_state_then_exact_service_disappearance(
        self,
    ) -> None:
        files = valid_files()
        files["recovery-wait-20s-services.txt"] = api29_services_snapshot()
        files["recovery-wait-40s-services.txt"] = api29_services_snapshot()
        files["recovery-wait-final-services.txt"] = (
            "ACTIVITY MANAGER SERVICES (dumpsys activity services)\n  (nothing)\n"
        )
        files["scheduler-environment-recovery-timeout.txt"] = (
            "scheduler_environment=ready\n"
            "scheduler_environment_warning=android_thermal_status_unavailable_api29\n"
        )
        for filename in (
            "recovery-wait-20s-thermal.txt",
            "recovery-wait-40s-thermal.txt",
            "recovery-wait-final-thermal.txt",
        ):
            files[filename] = "Thermal Status: -2147483648\n"
        for filename in (
            "recovery-wait-20s-jobscheduler.txt",
            "recovery-wait-40s-jobscheduler.txt",
            "recovery-wait-final-jobscheduler.txt",
        ):
            files[filename] = files[filename].replace(
                "Idle contexts (0):",
                "Concurrency:",
            ).replace(
                "JobScheduler state:",
                "JobScheduler state:\n  In thermal throttling?: false",
            )
        completed = self.run_verifier(files, device_api=29)
        self.assertEqual(0, completed.returncode, completed.stderr)

        files["recovery-wait-20s-services.txt"] = files[
            "recovery-wait-20s-services.txt"
        ].replace("stopIfKilled=false", "stopIfKilled=true")
        rejected = self.run_verifier(files, device_api=29)
        self.assertEqual(1, rejected.returncode)

    def test_rejects_each_mutated_freeze_authority_field(self) -> None:
        for field, value in (
            ("schema_version", 2),
            ("schema_version", 1.0),
            ("ok", False),
            ("ok", 1),
            ("scenario", "other"),
            ("wake_evidence_mode", "workmanager_persistent"),
            ("freeze_phase", "quiesced"),
            ("old_pid", OLD_PID + 1),
        ):
            with self.subTest(field=field):
                files = valid_files()
                freeze = json.loads(files["freeze.json"])
                freeze[field] = value
                files["freeze.json"] = json.dumps(freeze)
                self.assert_rejected(files)

    def test_rejects_duplicate_freeze_json_keys(self) -> None:
        files = valid_files()
        files["freeze.json"] = files["freeze.json"][:-1] + ', "ok": true}'
        self.assert_rejected(files)

    def test_rejects_non_live_or_mismatched_kill_boundary_states(self) -> None:
        for state in ("T", "t", "Z", "X", "x", "missing", "Q"):
            with self.subTest(state=state):
                files = valid_files()
                files["old-process-state-at-kill-boundary.txt"] = "\n".join(
                    (
                        f"observed_process_state={state}",
                        f"State:\t{state} (mutated)",
                        f"Pid:\t{OLD_PID}",
                        "",
                    )
                )
                self.assert_rejected(files)

        for label, body in (
            (
                "status-state",
                "observed_process_state=S\nState:\tR (running)\n"
                f"Pid:\t{OLD_PID}\n",
            ),
            (
                "status-pid",
                "observed_process_state=S\nState:\tS (sleeping)\n"
                f"Pid:\t{OLD_PID + 1}\n",
            ),
        ):
            with self.subTest(label=label):
                files = valid_files()
                files["old-process-state-at-kill-boundary.txt"] = body
                self.assert_rejected(files)

    def test_rejects_mutated_queue_contract_before_or_after_quiesce(self) -> None:
        for filename in (
            "service-start-queue-before-kill.txt",
            "service-start-queue-after-quiesce.txt",
        ):
            for original, replacement in (
                (
                    "service_start_queue_policy=empty_sticky",
                    "service_start_queue_policy=empty_not_sticky_isolated_fallback",
                ),
                (
                    "service_start_queue_start_command_result=1",
                    "service_start_queue_start_command_result=2",
                ),
                (
                    "service_start_queue_delivered_start_count=0",
                    "service_start_queue_delivered_start_count=1",
                ),
            ):
                with self.subTest(filename=filename, original=original):
                    files = valid_files()
                    files[filename] = files[filename].replace(original, replacement)
                    self.assert_rejected(files)

    def test_rejects_each_mutated_service_state_at_every_checkpoint(self) -> None:
        mutations = (
            ("app=null", "app=ProcessRecord{live}"),
            ("startRequested=true", "startRequested=false"),
            ("stopIfKilled=false", "stopIfKilled=true"),
            ("callStart=true", "callStart=false"),
            ("startCommandResult=1", "startCommandResult=2"),
        )
        for filename in (
            "recovery-wait-20s-services.txt",
            "recovery-wait-40s-services.txt",
            "recovery-wait-final-services.txt",
        ):
            for original, replacement in mutations:
                with self.subTest(filename=filename, original=original):
                    files = valid_files()
                    files[filename] = files[filename].replace(original, replacement)
                    self.assert_rejected(files)

    def test_rejects_uninstalled_or_stopped_user_zero_at_every_checkpoint(
        self,
    ) -> None:
        for filename in (
            "recovery-wait-20s-package.txt",
            "recovery-wait-40s-package.txt",
            "recovery-wait-final-package.txt",
        ):
            for original, replacement in (
                ("installed=true", "installed=false"),
                ("stopped=false", "stopped=true"),
            ):
                with self.subTest(filename=filename, original=original):
                    files = valid_files()
                    files[filename] = files[filename].replace(
                        original,
                        replacement,
                        1,
                    )
                    self.assert_rejected(files)

    def test_rejects_timeline_without_old_pid_or_with_a_replacement(self) -> None:
        files = valid_files()
        files["process-timeline.txt"] = files["process-timeline.txt"].replace(
            f"pidof={OLD_PID} pidof_status=0",
            "pidof=absent pidof_status=1",
        ).replace(
            f"u0_a440 {OLD_PID} 1 S {PACKAGE}\n",
            "",
        )
        self.assert_rejected(files)

        files = valid_files()
        files["process-timeline.txt"] = files["process-timeline.txt"].replace(
            "observed_unix_ms=176100 clock_status=0 "
            "pidof=absent pidof_status=1",
            "observed_unix_ms=176100 clock_status=0 "
            "pidof=33333 pidof_status=0",
        )
        self.assert_rejected(files)

    def test_accepts_pre_kill_pidof_ps_toctou_for_the_old_pid(self) -> None:
        files = valid_files()
        files["process-timeline.txt"] = files["process-timeline.txt"].replace(
            f"pidof={OLD_PID} pidof_status=0",
            "pidof=absent pidof_status=1",
            1,
        )
        completed = self.run_verifier(files)
        self.assertEqual(0, completed.returncode, completed.stderr)

    def test_rejects_short_or_malformed_process_timeline(self) -> None:
        completed = self.run_verifier(valid_files(), minimum_absence_ms=175_001)
        self.assertEqual(1, completed.returncode)
        self.assertEqual("", completed.stdout)

        files = valid_files()
        files["process-timeline.txt"] = files["process-timeline.txt"].replace(
            "observed_unix_ms=176100",
            "observed_unix_ms=not-a-time",
        )
        self.assert_rejected(files)

    def test_rejects_a_gapped_process_timeline(self) -> None:
        files = valid_files()
        for timestamp in (2_100, 3_100):
            files["process-timeline.txt"] = files["process-timeline.txt"].replace(
                f"observed_unix_ms={timestamp} clock_status=0 "
                "pidof=absent pidof_status=1\n"
                "ps_status=0\n",
                "",
            )
        self.assert_rejected(files)

    def test_rejects_pidof_absent_when_ps_still_shows_a_package_process(
        self,
    ) -> None:
        files = valid_files()
        files["process-timeline.txt"] = files["process-timeline.txt"].replace(
            "observed_unix_ms=1100 clock_status=0 "
            "pidof=absent pidof_status=1\n",
            "observed_unix_ms=1100 clock_status=0 "
            "pidof=absent pidof_status=1\n"
            f"u0_a440 33001 1 S {PACKAGE}\n",
        )
        self.assert_rejected(files)

    def test_rejects_failed_timeline_commands_or_stale_observation_end(self) -> None:
        for original, replacement in (
            ("clock_status=0", "clock_status=1"),
            ("ps_status=0", "ps_status=255"),
        ):
            with self.subTest(original=original):
                files = valid_files()
                files["process-timeline.txt"] = files[
                    "process-timeline.txt"
                ].replace(original, replacement, 1)
                self.assert_rejected(files)

        files = valid_files()
        files["continuous-evidence-health.txt"] = files[
            "continuous-evidence-health.txt"
        ].replace(
            "continuous_evidence_observation_end_unix_ms=176500",
            "continuous_evidence_observation_end_unix_ms=180000",
        )
        self.assert_rejected(files)

    def test_rejects_a_weakened_minimum_absence_contract(self) -> None:
        completed = self.run_verifier(
            valid_files(),
            minimum_absence_ms=174_999,
        )
        self.assertEqual(1, completed.returncode)
        self.assertEqual("", completed.stdout)

    def test_rejects_a_scheduled_service_restart_at_any_checkpoint(self) -> None:
        for filename in (
            "recovery-wait-20s-services.txt",
            "recovery-wait-40s-services.txt",
            "recovery-wait-final-services.txt",
        ):
            with self.subTest(filename=filename):
                files = valid_files()
                files[filename] = files[filename].replace(
                    "restartReschedulingCount=0",
                    "restartReschedulingCount=4",
                )
                self.assert_rejected(files)

    def test_accepts_aosp_zero_restart_omission_and_rejects_aosp_restart(
        self,
    ) -> None:
        files = valid_files()
        for filename in (
            "recovery-wait-20s-services.txt",
            "recovery-wait-40s-services.txt",
            "recovery-wait-final-services.txt",
        ):
            files[filename] = files[filename].replace(
                "    restartReschedulingCount=0\n",
                "",
            )
        completed = self.run_verifier(files)
        self.assertEqual(0, completed.returncode, completed.stderr)

        files = valid_files()
        files["recovery-wait-final-services.txt"] += (
            "    restartCount=1 restartDelay=+1s0ms "
            "nextRestartTime=+1s0ms crashCount=1\n"
        )
        self.assert_rejected(files)

    def test_rejects_a_contradictory_final_checkpoint(self) -> None:
        files = valid_files()
        files["recovery-wait-final-package.txt"] = files[
            "recovery-wait-final-package.txt"
        ].replace("stopped=false", "stopped=true", 1)
        self.assert_rejected(files)

    def test_rejects_missing_exact_old_pid_death_log(self) -> None:
        files = valid_files()
        files["continuous-filtered-logcat.txt"] = files[
            "continuous-filtered-logcat.txt"
        ].replace(
            f"(pid {OLD_PID}) has died",
            f"(pid {OLD_PID + 1}) has died",
        )
        self.assert_rejected(files)

    def test_rejects_new_package_process_after_death(self) -> None:
        files = valid_files()
        insert_before_end_heartbeat(
            files,
            "07-20 16:45:18.100 100 200 I ActivityManager: "
            f"Start proc 33001:{PACKAGE}/u0a440 for service",
        )
        self.assert_rejected(files)

    def test_rejects_any_verified_service_start_after_death(self) -> None:
        for kind in ("sticky_recovery", "durable_dispatch"):
            with self.subTest(kind=kind):
                files = valid_files()
                insert_before_end_heartbeat(
                    files,
                    "07-20 16:45:18.100 33001 33001 I "
                    "NetpilotVpnService: netpilot_verified_service_start "
                    "schema=1 pid=33001 start_id=3 flags=0 "
                    f"redelivered=false retry=false kind={kind}",
                )
                self.assert_rejected(files)

    def test_rejects_missing_or_misordered_continuous_heartbeats(self) -> None:
        files = valid_files()
        files["continuous-filtered-logcat.txt"] = files[
            "continuous-filtered-logcat.txt"
        ].replace("phase=end", "phase=missing")
        self.assert_rejected(files)

        files = valid_files()
        start_line, old_start, death, unrelated, end_line = files[
            "continuous-filtered-logcat.txt"
        ].splitlines()
        files["continuous-filtered-logcat.txt"] = "\n".join(
            (start_line, old_start, end_line, death, unrelated, "")
        )
        self.assert_rejected(files)

    def test_rejects_unhealthy_continuous_evidence_contract(self) -> None:
        for key in (
            "continuous_logcat_alive_before_stop",
            "continuous_process_timeline_alive_before_stop",
            "continuous_evidence_start_heartbeat_observed",
            "continuous_evidence_end_heartbeat_observed",
        ):
            with self.subTest(key=key):
                files = valid_files()
                files["continuous-evidence-health.txt"] = files[
                    "continuous-evidence-health.txt"
                ].replace(f"{key}=true", f"{key}=false")
                self.assert_rejected(files)

    def test_rejects_blocked_or_incomplete_scheduler_environment(self) -> None:
        files = valid_files()
        files["recovery-wait-40s-thermal.txt"] = "Thermal Status: 2\n"
        self.assert_rejected(files)

        files = valid_files()
        files["recovery-wait-final-jobscheduler.txt"] = "\n".join(
            (
                "netpilot_app_uid=10440",
                "  JOB ns:u0a440/3: app.netpilot.android/"
                "androidx.work.impl.background.systemjob.SystemJobService",
                "    Restricted due to: thermal.",
                "Pending queue:",
                "Active jobs:",
                "Idle contexts (0):",
                "",
            )
        )
        self.assert_rejected(files)

        files = valid_files()
        files["recovery-wait-20s-jobscheduler.txt"] = "adb: transport error\n"
        self.assert_rejected(files)

        files = valid_files()
        files["scheduler-environment-recovery-timeout.txt"] = (
            "scheduler_environment=blocked\n"
            "scheduler_environment_kind=thermal\n"
        )
        self.assert_rejected(files)

    def test_allows_only_one_empty_trailing_partial_process_sample(self) -> None:
        files = valid_files()
        files["process-timeline.txt"] += (
            "observed_unix_ms=176400 clock_status=0 "
            "pidof=absent pidof_status=1\n"
        )
        completed = self.run_verifier(files)
        self.assertEqual(0, completed.returncode, completed.stderr)

        files = valid_files()
        files["process-timeline.txt"] += (
            "observed_unix_ms=176400 clock_status=0 "
            "pidof=absent pidof_status=1\n"
            f"u0_a440 33001 1 S {PACKAGE}\n"
        )
        self.assert_rejected(files)

    def test_rejects_a_missing_required_evidence_file(self) -> None:
        for filename in (
            "freeze.json",
            "service-start-queue-after-quiesce.txt",
            "recovery-wait-40s-services.txt",
            "recovery-wait-40s-package.txt",
            "recovery-wait-final-services.txt",
            "recovery-wait-final-package.txt",
            "recovery-wait-final-thermal.txt",
            "recovery-wait-final-jobscheduler.txt",
            "scheduler-environment-recovery-timeout.txt",
            "continuous-evidence-health.txt",
            "process-timeline.txt",
            "continuous-filtered-logcat.txt",
        ):
            with self.subTest(filename=filename):
                files = valid_files()
                del files[filename]
                self.assert_rejected(files)

if __name__ == "__main__":
    unittest.main()
