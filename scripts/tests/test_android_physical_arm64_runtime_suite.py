import os
from pathlib import Path
import subprocess
import tempfile
import time
import unittest


ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "scripts/android-physical-arm64-runtime-suite.sh"


def shell_function(source: str, name: str) -> str:
    return source.split(f"{name}() {{", 1)[1].split("\n}\n", 1)[0]


class AndroidPhysicalArm64RuntimeSuiteContractTest(unittest.TestCase):
    def test_required_physical_baseline_is_xiaomi_api29(self) -> None:
        source = SCRIPT.read_text(encoding="utf-8")

        self.assertIn("REQUIRED_PHYSICAL_DEVICE_API=29", source)
        self.assertIn("DEVICE_API != REQUIRED_PHYSICAL_DEVICE_API", source)
        self.assertIn("current Xiaomi physical arm64-v8a API 29 baseline", source)
        self.assertIn('!= "xiaomi"', source)
        self.assertIn("android_physical_arm64_runtime_suite_device_manufacturer=%s", source)
        self.assertIn(
            "android_physical_arm64_runtime_suite_required_physical_baseline=xiaomi_api29",
            source,
        )
        self.assertIn(
            "android_physical_arm64_runtime_suite_latest_android_compatibility="
            "build_api_branches_external_release_matrix",
            source,
        )
        self.assertIn(
            "android_physical_arm64_runtime_suite_xiaomi_autostart=passed",
            source,
        )
        self.assertIn('appops get "$PACKAGE_NAME" 10008', source)
        self.assertIn('appops set "$PACKAGE_NAME" 10008 allow', source)
        self.assertIn('require_xiaomi_autostart_permission "before-install"', source)
        self.assertIn('restore_xiaomi_autostart_permission "after-install"', source)
        self.assertIn('require_xiaomi_autostart_permission "after-install"', source)
        self.assertIn("XIAOMI_AUTOSTART_BASELINE_CONFIRMED", source)
        restore = shell_function(source, "restore_xiaomi_autostart_permission")
        require = shell_function(source, "require_xiaomi_autostart_permission")
        self.assertIn("for attempt in 1 2 3", restore)
        self.assertGreaterEqual(restore.count("sleep 1"), 2)
        self.assertIn('"${phase}-attempt-$attempt-stable"', restore)
        self.assertIn('"${phase}-attempt-$attempt-after" 1', restore)
        self.assertIn('[[ "$quiet" == "0" ]]', require)
        self.assertNotIn("requires Android API 35 or newer", source)

    def test_suite_runs_required_direct_and_oem_compatibility_before_ui_and_soak(
        self,
    ) -> None:
        source = SCRIPT.read_text(encoding="utf-8")

        self.assertEqual(1, source.count("run_logged build-arm64-aar make -C"))
        self.assertEqual(1, source.count("run_logged install-arm64-app-test"))
        build = source.index("run_logged build-arm64-aar")
        install = source.index("run_logged install-arm64-app-test")
        direct = source.index("\n    native_process_death_direct \\\n", install)
        workmanager = source.index(
            "\n    native_process_death_workmanager \\\n",
            direct,
        )
        sticky = source.index(
            "\n    native_process_death_sticky \\\n",
            workmanager,
        )
        permission = source.index("\n    permission \\\n", sticky)
        notification = source.index("\n    notification_stop \\\n", permission)
        live = source.index("\n    live_yaml \\\n", notification)
        cleanup = source.index('CURRENT_STAGE="final_cleanup"', live)
        self.assertEqual(
            [
                build,
                install,
                direct,
                workmanager,
                sticky,
                permission,
                notification,
                live,
                cleanup,
            ],
            sorted(
                [
                    build,
                    install,
                    direct,
                    workmanager,
                    sticky,
                    permission,
                    notification,
                    live,
                    cleanup,
                ]
            ),
        )
        self.assertIn(
            "required direct\n"
            "autonomous-recovery path and the compatibility probes",
            source,
        )
        self.assertIn("--force-deadline-watchdog", source)
        self.assertIn("--workmanager-fallback", source)
        self.assertIn("--sticky-authority-recovery", source)
        self.assertEqual(3, source.count('"$NATIVE_GATE"'))
        self.assertEqual(6, source.count("--skip-build \\\n"))
        self.assertIn("--skip-build \\\n    --already-installed", source)
        self.assertIn(
            "--skip-build \\\n    --already-reinstalled \\\n    --keep-test-package",
            source,
        )
        self.assertEqual(2, source.count("--already-reinstalled"))
        self.assertEqual(1, source.count("--confirm-device-install-ui"))
        self.assertNotIn("debug-apk-arm64", source)

    def test_required_direct_and_optional_oem_paths_have_exact_classification(
        self,
    ) -> None:
        source = SCRIPT.read_text(encoding="utf-8")

        native_paths = (
            (
                "direct",
                "01-native-process-death-direct",
                "direct_deadline_isolated",
                "--force-deadline-watchdog",
            ),
            (
                "workmanager",
                "02-native-process-death-workmanager",
                "workmanager_persistent",
                "--workmanager-fallback",
            ),
        )
        for suffix, evidence_dir, wake_mode, mode_flag in native_paths:
            stage = f"native_process_death_{suffix}"
            self.assertIn(f'[{stage}]="pending"', source)
            self.assertIn(f"native_process_death_{suffix}_status=%s", source)
            self.assertIn(f'"$OUT_DIR/{evidence_dir}/summary.txt"', source)
            stage_start = source.index(f"\n    {stage} \\\n")
            next_stage = (
                "native_process_death_workmanager"
                if suffix == "direct"
                else "native_process_death_sticky"
            )
            stage_end = source.index(f"\n    {next_stage} \\\n", stage_start)
            stage_call = source[stage_start:stage_end]
            self.assertIn(f'"$OUT_DIR/{evidence_dir}/summary.txt"', stage_call)
            self.assertIn(f'"$OUT_DIR/{evidence_dir}"', stage_call)
            self.assertIn(f'"{wake_mode}"', stage_call)
            self.assertIn(mode_flag, stage_call)
            self.assertEqual(
                1,
                stage_call.count(
                    '--recovery-timeout "$NATIVE_RECOVERY_TIMEOUT_SECONDS"'
                ),
            )
            self.assertIn("--skip-build", stage_call)
            self.assertIn('"$NATIVE_GATE"', stage_call)
            if suffix == "direct":
                self.assertIn(
                    f"android_physical_arm64_runtime_suite_{stage}=passed",
                    source,
                )
            else:
                self.assertIn(
                    f"android_physical_arm64_runtime_suite_{stage}=%s",
                    source,
                )
            self.assertIn(
                f"android_physical_arm64_runtime_suite_{stage}"
                f"_wake_evidence_mode={wake_mode}",
                source,
            )
            self.assertIn(
                f'"android_native_runtime_wake_evidence_mode='
                f'$expected_wake_evidence_mode"',
                source,
            )
            self.assertIn(
                '"android_native_runtime_oem_autostart_requirement=xiaomi_allowed"',
                source,
            )
        self.assertIn("run_workmanager_compatibility_stage", source)
        self.assertIn("WORKMANAGER_COMPATIBILITY_EXIT_STATUS=76", source)
        self.assertIn(
            "android_workmanager_redispatch_compatibility=oem_redispatch_unavailable",
            source,
        )
        self.assertIn(
            "android_workmanager_redispatch_product_gate=not_failed",
            source,
        )
        self.assertIn("require_workmanager_compatibility_classified", source)
        sticky_call_start = source.index("\n    native_process_death_sticky \\\n")
        sticky_call_end = source.index("\n    permission \\\n", sticky_call_start)
        sticky_call = source[sticky_call_start:sticky_call_end]
        self.assertIn("run_sticky_compatibility_stage", source[:sticky_call_start])
        self.assertIn('"$OUT_DIR/03-native-process-death-sticky/summary.txt"', sticky_call)
        self.assertIn('"$OUT_DIR/03-native-process-death-sticky"', sticky_call)
        self.assertIn('"sticky_authority_recovery"', sticky_call)
        self.assertIn("--sticky-authority-recovery", sticky_call)
        self.assertEqual(
            1,
            sticky_call.count(
                '--recovery-timeout "$NATIVE_RECOVERY_TIMEOUT_SECONDS"'
            ),
        )
        self.assertIn("--skip-build", sticky_call)
        self.assertIn('"$NATIVE_GATE"', sticky_call)
        self.assertIn("NATIVE_RECOVERY_TIMEOUT_SECONDS=180", source)
        self.assertEqual(
            3,
            source.count('--recovery-timeout "$NATIVE_RECOVERY_TIMEOUT_SECONDS"'),
        )
        self.assertIn(
            "android_sticky_redelivery_compatibility=oem_redelivery_unavailable",
            source,
        )
        self.assertIn("android_sticky_redelivery_product_gate=not_failed", source)
        self.assertIn("STICKY_COMPATIBILITY_EXIT_STATUS=75", source)
        self.assertIn(
            "elif ((command_status == STICKY_COMPATIBILITY_EXIT_STATUS)); then",
            source,
        )
        self.assertIn("require_sticky_compatibility_classified", source)
        self.assertIn(
            "android_physical_arm64_runtime_suite_native_process_death_sticky=%s",
            source,
        )
        self.assertIn(
            "android_physical_arm64_runtime_suite_native_process_death_sticky_required=false",
            source,
        )
        self.assertIn(
            "schema=netpilot.android-physical-arm64-runtime-suite.v3",
            source,
        )
        self.assertNotIn(
            "schema=netpilot.android-physical-arm64-runtime-suite.v2",
            source,
        )
        self.assertNotIn("native_process_death_status=%s", source)
        self.assertNotIn('"$OUT_DIR/01-native-process-death/summary.txt"', source)
        self.assertIn('checkpoint "before-$stage"', source)
        self.assertIn('checkpoint "after-$stage"', source)

    def test_sticky_compatibility_payload_is_exactly_three_ordered_lines(
        self,
    ) -> None:
        source = SCRIPT.read_text(encoding="utf-8")
        function_source = (
            "require_sticky_compatibility_unavailable() {"
            + shell_function(source, "require_sticky_compatibility_unavailable")
            + "\n}\n"
        )
        expected = [
            "schema=netpilot.android-sticky-redelivery-compatibility.v1",
            "android_sticky_redelivery_compatibility=oem_redelivery_unavailable",
            "android_sticky_redelivery_product_gate=not_failed",
        ]
        cases = (
            (expected, 0),
            ([*expected, "unexpected=true"], 1),
            ([expected[1], expected[0], expected[2]], 1),
            ([expected[0], expected[1]], 1),
            ([expected[0], expected[1], expected[1]], 1),
        )
        with tempfile.TemporaryDirectory() as directory:
            evidence = Path(directory)
            classification = evidence / "sticky-redelivery-compatibility.txt"
            for lines, expected_status in cases:
                classification.write_text(
                    "\n".join(lines) + "\n",
                    encoding="utf-8",
                )
                result = subprocess.run(
                    [
                        "bash",
                        "-c",
                        function_source
                        + 'require_sticky_compatibility_unavailable "$EVIDENCE"',
                    ],
                    env={"EVIDENCE": str(evidence)},
                    text=True,
                    stdout=subprocess.PIPE,
                    stderr=subprocess.PIPE,
                    check=False,
                )
                self.assertEqual(
                    expected_status,
                    result.returncode,
                    (lines, result.stderr),
                )

    def test_workmanager_compatibility_payload_is_exactly_three_ordered_lines(
        self,
    ) -> None:
        source = SCRIPT.read_text(encoding="utf-8")
        function_source = (
            "require_workmanager_redispatch_compatibility_unavailable() {"
            + shell_function(
                source,
                "require_workmanager_redispatch_compatibility_unavailable",
            )
            + "\n}\n"
        )
        expected = [
            "schema=netpilot.android-workmanager-redispatch-compatibility.v1",
            "android_workmanager_redispatch_compatibility=oem_redispatch_unavailable",
            "android_workmanager_redispatch_product_gate=not_failed",
        ]
        cases = (
            (expected, 0),
            ([*expected, "unexpected=true"], 1),
            ([expected[1], expected[0], expected[2]], 1),
            ([expected[0], expected[1]], 1),
            ([expected[0], expected[1], expected[1]], 1),
        )
        with tempfile.TemporaryDirectory() as directory:
            evidence = Path(directory)
            classification = evidence / "workmanager-redispatch-compatibility.txt"
            for lines, expected_status in cases:
                classification.write_text(
                    "\n".join(lines) + "\n",
                    encoding="utf-8",
                )
                result = subprocess.run(
                    [
                        "bash",
                        "-c",
                        function_source
                        + "require_workmanager_redispatch_compatibility_unavailable "
                        + '"$EVIDENCE"',
                    ],
                    env={"EVIDENCE": str(evidence)},
                    text=True,
                    stdout=subprocess.PIPE,
                    stderr=subprocess.PIPE,
                    check=False,
                )
                self.assertEqual(
                    expected_status,
                    result.returncode,
                    (lines, result.stderr),
                )

    def test_workmanager_compatibility_status_is_optional_but_fail_closed(
        self,
    ) -> None:
        source = SCRIPT.read_text(encoding="utf-8")
        runner = shell_function(source, "run_workmanager_compatibility_stage")
        self.assertIn(
            "command_status == WORKMANAGER_COMPATIBILITY_EXIT_STATUS",
            runner,
        )
        self.assertIn(
            'STAGE_STATUS["$stage"]="oem_redispatch_unavailable"',
            runner,
        )
        self.assertIn('return "$command_status"', runner)
        self.assertNotIn("STICKY_COMPATIBILITY_EXIT_STATUS", runner)
        self.assertIn(
            "android_physical_arm64_runtime_suite_"
            "native_process_death_workmanager_required=false",
            source,
        )
        self.assertIn(
            "android_physical_arm64_runtime_suite_"
            "native_process_death_workmanager_product_dependency=false",
            source,
        )
        self.assertIn(
            "android_physical_arm64_runtime_suite_"
            "native_process_death_direct_required=true",
            source,
        )

        validator = shell_function(
            source,
            "require_workmanager_redispatch_compatibility_unavailable",
        )
        exact = [
            "schema=netpilot.android-workmanager-redispatch-compatibility.v1",
            "android_workmanager_redispatch_compatibility=oem_redispatch_unavailable",
            "android_workmanager_redispatch_product_gate=not_failed",
        ]
        cases = (
            ("passed", 0, exact, 0, 0, "passed"),
            ("false-pass", 0, exact, 1, 1, ""),
            ("compat", 76, exact, 0, 0, "oem_redispatch_unavailable"),
            ("compat-malformed", 76, exact[:-1], 0, 1, ""),
            ("sticky-status", 75, exact, 0, 75, ""),
            ("ordinary-failure", 1, exact, 0, 1, ""),
        )
        with tempfile.TemporaryDirectory() as directory:
            temporary = Path(directory)
            for (
                name,
                command_status,
                classification_lines,
                pass_validation_status,
                expected_status,
                expected_stage_status,
            ) in cases:
                with self.subTest(name=name):
                    evidence = temporary / name
                    evidence.mkdir()
                    (evidence / "workmanager-redispatch-compatibility.txt").write_text(
                        "\n".join(classification_lines) + "\n",
                        encoding="utf-8",
                    )
                    result = subprocess.run(
                        [
                            "bash",
                            "-c",
                            "set -euo pipefail\n"
                            "WORKMANAGER_COMPATIBILITY_EXIT_STATUS=76\n"
                            "CURRENT_STAGE=preflight\n"
                            "declare -A STAGE_STATUS=("
                            "[native_process_death_workmanager]=pending)\n"
                            "write_state() { :; }\n"
                            "assert_device_ui_ready() { :; }\n"
                            "checkpoint() { :; }\n"
                            "log() { :; }\n"
                            "require_native_process_death_stage_passed() { "
                            'return "$PASS_VALIDATION_STATUS"; }\n'
                            "gate_command() { return \"$COMMAND_STATUS\"; }\n"
                            "require_workmanager_redispatch_compatibility_unavailable() {"
                            + validator
                            + "\n}\n"
                            "run_workmanager_compatibility_stage() {"
                            + runner
                            + "\n}\n"
                            "run_workmanager_compatibility_stage "
                            "native_process_death_workmanager "
                            '"$OUT_DIR/summary.txt" marker workmanager_persistent '
                            "gate_command\n"
                            "printf '%s\\n' "
                            '"${STAGE_STATUS[native_process_death_workmanager]}"\n',
                        ],
                        env={
                            **os.environ,
                            "OUT_DIR": str(evidence),
                            "COMMAND_STATUS": str(command_status),
                            "PASS_VALIDATION_STATUS": str(pass_validation_status),
                        },
                        text=True,
                        stdout=subprocess.PIPE,
                        stderr=subprocess.PIPE,
                        check=False,
                    )
                    self.assertEqual(expected_status, result.returncode, result.stderr)
                    if expected_status == 0:
                        self.assertEqual(expected_stage_status, result.stdout.strip())

    def test_suite_freezes_device_build_fixture_and_installed_apk_identity(self) -> None:
        source = SCRIPT.read_text(encoding="utf-8")

        self.assertIn("--same-as \"$OUT_DIR/device-before.txt\"", source)
        self.assertIn(
            'cmp -s "$FROZEN_CANONICAL_BUILD_EVIDENCE" "$BUILD_EVIDENCE"',
            source,
        )
        self.assertGreaterEqual(source.count('"$BUILD_EVIDENCE_TOOL"'), 3)
        self.assertIn('"$LIVE_YAML_ASSET_CONTRACT"', source)
        self.assertIn('"$PRIVATE_YAML_SOURCE_TOOL"', source)
        source_binding = source.index('python3 "$PRIVATE_YAML_SOURCE_TOOL"')
        build = source.index("run_logged build-arm64-aar")
        mutation = source.index("DEVICE_MUTATION_STARTED=1")
        self.assertLess(source_binding, build)
        self.assertLess(source_binding, mutation)
        self.assertIn(
            'cat "$PRIVATE_YAML_SOURCE_EVIDENCE"',
            source,
        )
        self.assertIn(
            "android_physical_arm64_runtime_suite_private_yaml_source_chain_match=true",
            source,
        )
        for field in (
            "android_physical_arm64_runtime_suite_private_yaml_device_path=",
            "android_physical_arm64_runtime_suite_private_yaml_device_sha256=",
            "android_physical_arm64_runtime_suite_private_yaml_device_bytes=",
        ):
            self.assertIn(field, source)
        self.assertIn(
            'FIXTURE_SHA256="$(private_yaml_source_value '
            'private_yaml_fixture_sha256)"',
            source,
        )
        self.assertIn(
            'FIXTURE_BYTES="$(private_yaml_source_value '
            'private_yaml_fixture_bytes)"',
            source,
        )
        self.assertNotIn('FIXTURE_SHA256="$(sha256sum "$PRIVATE_YAML"', source)
        self.assertNotIn('FIXTURE_BYTES="$(wc -c <"$PRIVATE_YAML"', source)
        self.assertIn("--verify-local-evidence", source)
        self.assertIn("--verify-device-evidence", source)
        self.assertIn(
            '--private-yaml-source-evidence "$PRIVATE_YAML_SOURCE_EVIDENCE"',
            source,
        )
        for token in (
            '--adb "$ADB_BIN"',
            '--serial "$ADB_SERIAL"',
            '--device-path "$PRIVATE_YAML_DEVICE_PATH"',
            '--fixture "$PRIVATE_YAML"',
            '--verify-device-evidence "$PRIVATE_YAML_SOURCE_EVIDENCE"',
        ):
            self.assertIn(token, source)
        checkpoint = source.split("checkpoint() {", 1)[1].split(
            "require_stage_passed() {", 1
        )[0]
        self.assertIn('"$DEVICE_CONTRACT"', checkpoint)
        self.assertIn("verify_private_yaml_asset_binding", checkpoint)
        self.assertEqual(2, checkpoint.count('"$INSTALLED_APK_CONTRACT"'))
        self.assertIn('"$APP_APK"', checkpoint)
        self.assertIn('"$TEST_APK"', checkpoint)
        self.assertIn('checkpoint "before-$stage"', source)
        self.assertIn('checkpoint "after-$stage"', source)

    def test_suite_rejects_skips_and_only_allows_verified_optional_sticky_absence(
        self,
    ) -> None:
        source = SCRIPT.read_text(encoding="utf-8")

        for marker in (
            "android_vpn_permission_e2e=passed",
            "android_live_yaml_smoke_arm64=passed",
            "android_notification_stop_process_death=passed",
            "android_native_runtime_process_death_gate=passed",
        ):
            self.assertIn(marker, source)
        self.assertIn('grep -qxF "$marker" "$summary"', source)
        self.assertIn(
            '"android_native_runtime_wake_evidence_mode='
            '$expected_wake_evidence_mode"',
            source,
        )
        self.assertIn('command_status=0', source)
        self.assertIn('STICKY_COMPATIBILITY_EXIT_STATUS=75', source)
        self.assertIn(
            'elif ((command_status == STICKY_COMPATIBILITY_EXIT_STATUS)); then',
            source,
        )
        self.assertIn('return "$command_status"', source)
        self.assertIn(
            "android_sticky_redelivery_compatibility=oem_redelivery_unavailable",
            source,
        )
        self.assertIn("android_sticky_redelivery_product_gate=not_failed", source)
        self.assertNotIn("--skip-", source.replace("--skip-build", ""))
        self.assertIn("run-state.txt", source)
        self.assertIn('STAGE_STATUS["$CURRENT_STAGE"]="failed"', source)
        self.assertIn("android_physical_arm64_runtime_suite=passed", source)
        self.assertIn(
            "android_physical_arm64_browser_uid_ui_acceptance="
            "not_run_required_separately",
            source,
        )

    def test_success_and_failure_cleanup_are_scoped_to_netpilot(self) -> None:
        source = SCRIPT.read_text(encoding="utf-8")

        for package in (
            'PACKAGE_NAME="app.netpilot.android"',
            'TEST_PACKAGE_NAME="app.netpilot.android.test"',
        ):
            self.assertIn(package, source)
        for marker in (
            'am force-stop "$PACKAGE_NAME"',
            'am force-stop "$TEST_PACKAGE_NAME"',
            'pm clear "$PACKAGE_NAME"',
            'pm clear "$TEST_PACKAGE_NAME"',
            'ACTIVATE_VPN default',
            'uninstall "$TEST_PACKAGE_NAME"',
        ):
            self.assertGreaterEqual(source.count(marker), 2, marker)
        self.assertIn("best_effort_cleanup", source)
        self.assertIn("SUITE_COMPLETED", source)
        self.assertIn("final-uninstall-test.txt", source)
        self.assertIn("installed-app-final.txt", source)
        for forbidden in (
            "svc wifi",
            "svc data",
            "private_dns",
            "screen_off_timeout",
            "settings put",
            "settings delete",
        ):
            self.assertNotIn(forbidden, source)

    def test_exit_cleanup_wraps_every_adb_call_in_a_hard_timeout(self) -> None:
        source = SCRIPT.read_text(encoding="utf-8")
        helper = shell_function(source, "exit_cleanup_adb")
        cleanup = shell_function(source, "best_effort_cleanup")

        self.assertIn("timeout --signal=TERM --kill-after=2s", helper)
        self.assertIn('"${EXIT_CLEANUP_ADB_TIMEOUT_SECONDS}s"', helper)
        self.assertIn('"$ADB_BIN" -s "$ADB_SERIAL" "$@"', helper)
        self.assertEqual(10, cleanup.count("exit_cleanup_adb "))
        self.assertNotIn("adb_shell ", cleanup)
        self.assertNotIn('"$ADB_BIN"', cleanup)
        for command in (
            "exit_cleanup_adb get-state",
            'exit_cleanup_adb shell am force-stop "$TEST_PACKAGE_NAME"',
            'exit_cleanup_adb shell am force-stop "$PACKAGE_NAME"',
            'exit_cleanup_adb shell pm clear "$PACKAGE_NAME"',
            'exit_cleanup_adb shell pm clear "$TEST_PACKAGE_NAME"',
            'exit_cleanup_adb shell appops set "$PACKAGE_NAME" 10008 allow',
            'exit_cleanup_adb shell appops get "$PACKAGE_NAME" 10008',
            'exit_cleanup_adb shell appops set "$PACKAGE_NAME" ACTIVATE_VPN default',
            'exit_cleanup_adb uninstall "$TEST_PACKAGE_NAME"',
        ):
            self.assertIn(command, cleanup)

    def test_exit_cleanup_times_out_unavailable_device_and_writes_safe_evidence(
        self,
    ) -> None:
        source = SCRIPT.read_text(encoding="utf-8")
        function_source = "\n".join(
            f"{name}() {{{shell_function(source, name)}\n}}\n"
            for name in (
                "write_exit_cleanup_evidence",
                "exit_cleanup_adb",
                "best_effort_cleanup",
            )
        )

        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            output = root / "evidence"
            output.mkdir()
            call_log = root / "adb-calls.txt"
            fake_adb = root / "fake-adb"
            fake_adb.write_text(
                "#!/usr/bin/env bash\n"
                "printf 'adb_called\\n' >>\"$ADB_CALL_LOG\"\n"
                "exec sleep 10\n",
                encoding="utf-8",
            )
            fake_adb.chmod(0o700)
            harness = (
                "set -euo pipefail\n"
                'ADB_BIN="$FAKE_ADB"\n'
                'ADB_SERIAL="test-device"\n'
                'OUT_DIR="$TEST_OUT"\n'
                'PACKAGE_NAME="app.netpilot.android"\n'
                'TEST_PACKAGE_NAME="app.netpilot.android.test"\n'
                "DEVICE_MUTATION_STARTED=1\n"
                "EXIT_CLEANUP_ADB_TIMEOUT_SECONDS=1\n"
                + function_source
                + "best_effort_cleanup\n"
            )
            started = time.monotonic()
            result = subprocess.run(
                ["bash", "-c", harness],
                env={
                    **os.environ,
                    "FAKE_ADB": str(fake_adb),
                    "ADB_CALL_LOG": str(call_log),
                    "TEST_OUT": str(output),
                },
                text=True,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                timeout=6,
                check=False,
            )
            elapsed = time.monotonic() - started

            self.assertEqual(0, result.returncode, result.stderr)
            self.assertLess(elapsed, 4)
            self.assertEqual("adb_called\n", call_log.read_text(encoding="utf-8"))
            evidence = (output / "final-cleanup-evidence.txt").read_text(
                encoding="utf-8"
            )
            self.assertEqual(
                "schema=netpilot.android-physical-arm64-runtime-suite-"
                "exit-cleanup.v1\n"
                "device_transport=unavailable\n"
                "cleanup_status=skipped_device_unavailable\n",
                evidence,
            )
            self.assertNotIn("test-device", evidence)
            cleanup_command_outputs = [
                path
                for path in output.glob("final-cleanup-*.txt")
                if path.name != "final-cleanup-evidence.txt"
            ]
            self.assertFalse(cleanup_command_outputs)

    def test_ui_readiness_and_yaml_binding_precede_build_and_device_mutation(
        self,
    ) -> None:
        source = SCRIPT.read_text(encoding="utf-8")

        execution_start = source.index('DEVICE_API="$(adb_shell')
        current_user = source.index(
            'current_android_user="$(adb_shell am get-current-user',
            execution_start,
        )
        device = source.index(
            '"$DEVICE_CONTRACT" \\\n',
            current_user,
        )
        physical = source.index(
            'grep -qxF "android_device_kind=physical"',
            device,
        )
        ui_ready = source.index("assert_device_ui_ready before-build", physical)
        source_binding = source.index('python3 "$PRIVATE_YAML_SOURCE_TOOL"', ui_ready)
        local_binding = source.index(
            'verify_private_yaml_local_binding "$OUT_DIR/'
            'private-yaml-local-before-build.txt"',
            source_binding,
        )
        build = source.index("run_logged build-arm64-aar", local_binding)
        after_build_binding = source.index(
            "private-yaml-device-after-aar-before-install.txt",
            build,
        )
        before_install = source.index(
            "assert_device_ui_ready before-install",
            after_build_binding,
        )
        mutation = source.index("DEVICE_MUTATION_STARTED=1", before_install)
        install = source.index("run_logged install-arm64-app-test", mutation)
        self.assertEqual(
            [
                current_user,
                device,
                physical,
                ui_ready,
                source_binding,
                local_binding,
                build,
                after_build_binding,
                before_install,
                mutation,
                install,
            ],
            sorted(
                [
                    current_user,
                    device,
                    physical,
                    ui_ready,
                    source_binding,
                    local_binding,
                    build,
                    after_build_binding,
                    before_install,
                    mutation,
                    install,
                ]
            ),
        )
        self.assertIn(
            '>"$OUT_DIR/current-android-user.txt"',
            source[current_user:device],
        )
        self.assertIn(
            'if [[ "$current_android_user" != "0" ]]',
            source[current_user:device],
        )
        self.assertIn(
            '--out "$OUT_DIR/device-ui-readiness-${phase}.txt"',
            source,
        )
        run_stage = source.split("run_stage() {", 1)[1].split(
            'DEVICE_API="$(adb_shell',
            1,
        )[0]
        stage_readiness = run_stage.index(
            'assert_device_ui_ready "before-${stage//_/-}"'
        )
        checkpoint = run_stage.index('checkpoint "before-$stage"')
        stage_command = run_stage.index('run_logged "stage-$stage"')
        self.assertLess(stage_readiness, checkpoint)
        self.assertLess(checkpoint, stage_command)

    def test_requires_explicit_serial_and_rejects_nonempty_evidence_directory(self) -> None:
        missing = subprocess.run(
            ["bash", str(SCRIPT), "--allow-app-data-reset"],
            cwd=ROOT,
            # A developer may have a live, explicitly selected device. This
            # negative case must never inherit it or the on-device YAML path.
            env={**os.environ, "ANDROID_SERIAL": "", "ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH": ""},
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
        )
        self.assertEqual(2, missing.returncode)
        self.assertIn("implicit device selection is forbidden", missing.stderr)

        with tempfile.TemporaryDirectory() as temporary:
            output = Path(temporary)
            (output / "stale.txt").write_text("stale", encoding="utf-8")
            stale = subprocess.run(
                [
                    "bash",
                    str(SCRIPT),
                    "--allow-app-data-reset",
                    "--serial",
                    "physical-serial",
                    "--private-yaml-device-path",
                    "/sdcard/Documents/clash/clash-meta-android.yaml",
                    "--out",
                    str(output),
                ],
                cwd=ROOT,
                text=True,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                check=False,
            )
        self.assertEqual(2, stale.returncode)
        self.assertIn("Evidence directory must be new or empty", stale.stderr)

        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            target = root / "target"
            target.mkdir()
            output = root / "evidence-link"
            output.symlink_to(target, target_is_directory=True)
            symbolic = subprocess.run(
                [
                    "bash",
                    str(SCRIPT),
                    "--allow-app-data-reset",
                    "--serial",
                    "physical-serial",
                    "--private-yaml-device-path",
                    "/sdcard/Documents/clash/clash-meta-android.yaml",
                    "--out",
                    str(output),
                ],
                cwd=ROOT,
                text=True,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                check=False,
            )
        self.assertEqual(2, symbolic.returncode)
        self.assertIn("must not be a symbolic link", symbolic.stderr)

    def test_make_target_requires_serial_and_routes_to_the_unified_suite(self) -> None:
        makefile = (ROOT / "Makefile").read_text(encoding="utf-8")
        self.assertIn("android-physical-arm64-runtime-suite", makefile.splitlines()[0])
        target = makefile.split("android-physical-arm64-runtime-suite:\n", 1)[1].split(
            "\nandroid-live-yaml-smoke-arm64-status:", 1
        )[0]
        self.assertIn('test -n "$$ANDROID_SERIAL"', target)
        self.assertIn("android-physical-arm64-runtime-suite.sh", target)
        self.assertIn('--serial "$$ANDROID_SERIAL"', target)
        self.assertIn(
            'os.environ.get("ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH"',
            target,
        )
        self.assertIn(
            '--private-yaml-device-path '
            '"$(ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH)"',
            target,
        )
        self.assertIn("ANDROID_PHYSICAL_ARM64_RUNTIME_SUITE_EVIDENCE", target)


if __name__ == "__main__":
    unittest.main()
