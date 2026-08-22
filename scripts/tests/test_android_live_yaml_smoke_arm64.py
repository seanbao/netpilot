import os
from pathlib import Path
import subprocess
import tempfile
import textwrap
import unittest


ROOT = Path(__file__).resolve().parents[2]


class AndroidLiveYamlSmokeArm64GateTest(unittest.TestCase):
    def _write_executable(self, path: Path, content: str) -> None:
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(textwrap.dedent(content).lstrip(), encoding="utf-8")
        path.chmod(0o755)

    def _run_fake_gate(
        self,
        options: list[str],
        *,
        logcat_exit_early: bool = False,
        logcat_exit_before_stop_term: bool = False,
        logcat_ignore_term: bool = False,
        logcat_term_by_signal: bool = False,
    ) -> tuple[subprocess.CompletedProcess[str], str, Path]:
        temp_directory = tempfile.TemporaryDirectory()
        self.addCleanup(temp_directory.cleanup)
        repo = Path(temp_directory.name)
        scripts = repo / "scripts"
        fake_bin = repo / "fake-bin"
        scripts.mkdir()
        fake_bin.mkdir()

        gate = scripts / "android-live-yaml-smoke-arm64.sh"
        gate_source = (
            ROOT / "scripts/android-live-yaml-smoke-arm64.sh"
        ).read_text(encoding="utf-8")
        if logcat_exit_before_stop_term:
            race_boundary = """\
    if continuous_logcat_process_is_running; then
        was_running=1
    fi
"""
            self.assertEqual(1, gate_source.count(race_boundary))
            gate_source = gate_source.replace(
                race_boundary,
                race_boundary
                + """\
    # Test-only injection into the temporary gate copy: retire the exact
    # process after the first liveness proof but before the production TERM.
    kill -TERM -- "-$pgid" >/dev/null 2>&1 || true
    for _ in {1..20}; do
        continuous_logcat_exact_process_is_running || break
        sleep 0.05
    done
""",
                1,
            )
        gate.write_text(gate_source, encoding="utf-8")
        (scripts / "redact_android_runtime_log.py").write_text(
            (ROOT / "scripts/redact_android_runtime_log.py").read_text(
                encoding="utf-8"
            ),
            encoding="utf-8",
        )
        (scripts / "env.sh").write_text("", encoding="utf-8")

        fixture = repo / ".private/clash-meta-android.yaml"
        app_apk = repo / "ui/flutter/build/app/outputs/apk/debug/app-arm64-v8a-debug.apk"
        test_apk = (
            repo
            / "ui/flutter/build/app/outputs/apk/androidTest/debug/"
            "app-debug-androidTest.apk"
        )
        aar = repo / "ui/flutter/android/app/libs/netpilot-standard-arm64-v8a.aar"
        evidence = (
            repo
            / "ui/flutter/build/app/outputs/apk/"
            "netpilot-standard-arm64-v8a-debug-build.evidence"
        )
        for path, content in (
            (fixture, "proxies: []\n"),
            (app_apk, "fake app apk\n"),
            (test_apk, "fake test apk\n"),
            (aar, "fake aar\n"),
            (evidence, f"source_sha256={'a' * 64}\n"),
        ):
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(content, encoding="utf-8")

        call_log = repo / "calls.log"
        self._write_executable(
            scripts / "android-install-debug-test.sh",
            """
            #!/usr/bin/env bash
            set -euo pipefail
            printf 'installer:%s\n' "$*" >>"$CALL_LOG"
            """,
        )
        contract_stub = """
            #!/usr/bin/env bash
            set -euo pipefail
            name="$(basename "$0")"
            printf '%s:%s\n' "$name" "$*" >>"$CALL_LOG"
            out=""
            while (($#)); do
                case "$1" in
                    --out)
                        out="$2"
                        shift 2
                        ;;
                    *)
                        shift
                        ;;
                esac
            done
            if [[ -n "$out" ]]; then
                mkdir -p "$(dirname "$out")"
                if [[ "$name" == "assert_android_device_contract.sh" ]]; then
                    printf 'android_device_kind=physical\nandroid_device_api=36\nandroid_device_abi=arm64-v8a\n' >"$out"
                else
                    printf 'installed_apk_contract=passed\n' >"$out"
                fi
            fi
        """
        self._write_executable(
            scripts / "assert_android_device_contract.sh",
            contract_stub,
        )
        self._write_executable(
            scripts / "assert_android_installed_apk_contract.sh",
            contract_stub,
        )
        python_contract_stub = """
            import os
            from pathlib import Path
            import sys

            name = Path(sys.argv[0]).name
            with Path(os.environ["CALL_LOG"]).open("a", encoding="utf-8") as handle:
                handle.write(f"{name}:{' '.join(sys.argv[1:])}\\n")
            if "--out" in sys.argv:
                output = Path(sys.argv[sys.argv.index("--out") + 1])
                output.parent.mkdir(parents=True, exist_ok=True)
                output.write_text("contract=passed\\n", encoding="utf-8")
            print("contract=passed")
        """
        for name in (
            "android_debug_build_evidence.py",
            "assert_android_live_yaml_test_asset.py",
            "assert_android_instrumentation_one_test.py",
            "assert_android_live_yaml_retirement_logcat.py",
        ):
            (scripts / name).write_text(
                textwrap.dedent(python_contract_stub).lstrip(),
                encoding="utf-8",
            )
        self._write_executable(
            fake_bin / "make",
            """
            #!/usr/bin/env bash
            set -euo pipefail
            printf 'make:%s\n' "$*" >>"$CALL_LOG"
            """,
        )
        self._write_executable(
            fake_bin / "controlled-adb",
            """
            #!/usr/bin/env bash
            set -euo pipefail
            printf 'adb:%s\n' "$*" >>"$CALL_LOG"
            if [[ "${1:-}" == "-s" ]]; then
                shift 2
            fi
            case "${1:-}" in
                shell)
                    shift
                    if [[ "${1:-}" == "getprop" && "${2:-}" == "ro.build.version.sdk" ]]; then
                        printf '36\n'
                    elif [[ "${1:-}" == "pm" && "${2:-}" == "clear" ]]; then
                        printf 'Success\n'
                    elif [[ "${1:-}" == "appops" && "${2:-}" == "get" ]]; then
                        printf 'ACTIVATE_VPN: allow\n'
                    elif [[ "${1:-}" == "am" && "${2:-}" == "instrument" ]]; then
                        for stage in \
                            cycle_1_resources_ready \
                            cycle_1_protect_exercised \
                            smart_routing_soak_started \
                            smart_routing_soak_crossed_35s \
                            smart_routing_soak_crossed_70s \
                            smart_routing_soak_completed_90s \
                            cycle_2_resources_ready \
                            cycle_2_protect_exercised \
                            policy_builtin_smart_balanced_v1 \
                            policy_builtin_low_latency_v1 \
                            policy_builtin_stable_v1 \
                            policy_builtin_large_transfer_v1 \
                            policy_builtin_direct_first_v1 \
                            policy_builtin_proxy_first_v1 \
                            policy_custom_direct_manual \
                            policy_custom_proxy_latency; do
                            printf 'INSTRUMENTATION_STATUS: netpilot_live_data_plane_stage=%s\n' "$stage"
                        done
                        if [[ " $* " == *" netpilotExpectedMidStartNetworkRecovery true "* ]]; then
                            printf 'INSTRUMENTATION_STATUS: netpilot_live_data_plane_stage=mid_start_network_recovery_observed\n'
                        fi
                        printf 'OK (1 test)\n'
                    fi
                    ;;
                uninstall)
                    printf 'Success\n'
                    ;;
                logcat)
                    if [[ " $* " != *" -d "* ]]; then
                        if [[ "${FAKE_LOGCAT_EXIT_EARLY:-0}" == "1" ]]; then
                            exit 23
                        fi
                        if [[ "${FAKE_LOGCAT_TERM_BY_SIGNAL:-0}" == "1" ]]; then
                            trap - TERM INT
                        elif [[ "${FAKE_LOGCAT_IGNORE_TERM:-0}" == "1" ]]; then
                            trap ':' TERM INT
                        else
                            trap 'exit 0' TERM INT
                        fi
                        printf '08-20 12:00:00.000  100  101 I AccessibilityNodeInfoDumper: password: fixture-secret\n'
                        printf '08-20 12:00:00.001  100  101 I NetPilot: safe lifecycle marker\n'
                        while :; do
                            sleep 1 || true
                        done
                    fi
                    ;;
            esac
            """,
        )
        self._write_executable(
            fake_bin / "adb",
            """
            #!/usr/bin/env bash
            printf 'path-adb-fallback-used:%s\n' "$*" >>"$CALL_LOG"
            exit 97
            """,
        )

        out = repo / "evidence"
        environment = os.environ.copy()
        environment["PATH"] = f"{fake_bin}:{environment['PATH']}"
        environment["ADB_BIN"] = str(fake_bin / "controlled-adb")
        environment["CALL_LOG"] = str(call_log)
        environment["INSTRUMENTATION_TIMEOUT_SECONDS"] = "10"
        environment["FAKE_LOGCAT_EXIT_EARLY"] = (
            "1" if logcat_exit_early else "0"
        )
        environment["FAKE_LOGCAT_IGNORE_TERM"] = (
            "1" if logcat_ignore_term else "0"
        )
        environment["FAKE_LOGCAT_TERM_BY_SIGNAL"] = (
            "1" if logcat_term_by_signal else "0"
        )
        environment.pop("ANDROID_SERIAL", None)
        completed = subprocess.run(
            [
                "bash",
                str(gate),
                "--allow-app-data-reset",
                "--serial",
                "physical-serial",
                "--out",
                str(out),
                *options,
            ],
            cwd=repo,
            env=environment,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            timeout=20,
            check=False,
        )
        calls = call_log.read_text(encoding="utf-8") if call_log.exists() else ""
        return completed, calls, out

    def test_gate_builds_installs_and_proves_one_real_arm64_device_run(self) -> None:
        script = (
            ROOT / "scripts/android-live-yaml-smoke-arm64.sh"
        ).read_text(encoding="utf-8")

        self.assertIn(
            'PRIVATE_YAML="${NETPILOT_PRIVATE_YAML:-$REPO_ROOT/.private/clash-meta-android.yaml}"',
            script,
        )
        self.assertNotIn('cat "$PRIVATE_YAML"', script)
        self.assertIn('make -C "$REPO_ROOT" android-aar-arm64', script)
        self.assertNotIn('make -C "$REPO_ROOT" debug-apk-arm64', script)
        self.assertIn(
            'APP_APK="$REPO_ROOT/ui/flutter/build/app/outputs/apk/debug/'
            'app-arm64-v8a-debug.apk"',
            script,
        )
        self.assertNotIn(
            'APP_APK="$REPO_ROOT/ui/flutter/build/app/outputs/flutter-apk/',
            script,
        )
        self.assertIn("--aar-abi arm64-v8a", script)
        self.assertIn("--target-platform android-arm64", script)
        self.assertIn("--split-per-abi", script)
        self.assertIn("android_debug_build_evidence.py", script)
        self.assertIn('verify \\\n    "${build_evidence_args[@]}"', script)
        self.assertIn('cp "$BUILD_EVIDENCE" "$OUT_DIR/build-evidence.txt"', script)
        self.assertIn(
            'cmp -s "$BUILD_EVIDENCE" "$OUT_DIR/build-evidence.txt"',
            script,
        )
        self.assertIn('tee "$OUT_DIR/build-evidence-before.txt"', script)
        self.assertIn('tee "$OUT_DIR/build-evidence-after.txt"', script)
        self.assertGreaterEqual(script.count('"${build_evidence_args[@]}"'), 2)
        self.assertIn("private_yaml_sha256_after", script)
        self.assertIn("private_yaml_bytes_after", script)
        self.assertIn("Private live YAML changed during the live YAML gate.", script)
        self.assertIn('out "$OUT_DIR/live-yaml-asset-after.txt"', script)
        self.assertGreaterEqual(script.count('"$LIVE_YAML_ASSET_CONTRACT"'), 2)
        self.assertIn('pm clear "$PACKAGE_NAME"', script)
        self.assertIn('pm clear "$TEST_PACKAGE_NAME"', script)
        self.assertEqual(2, script.count('grep -qxF "Success"'))
        self.assertIn("verify the device's USB-debugging security controls", script)
        self.assertIn('uninstall "$TEST_PACKAGE_NAME"', script)
        self.assertIn("--skip-build", script)
        self.assertIn("--already-reinstalled", script)
        self.assertIn("--keep-test-package", script)
        self.assertIn("--expect-mid-start-network-recovery", script)
        self.assertIn("--reuse-built-apks", script)
        self.assertIn(
            '"$INSTALL_DEBUG_TEST" "${install_args[@]}" --reuse-built-apks',
            script,
        )
        self.assertIn(
            "--already-reinstalled requires --skip-build.",
            script,
        )
        self.assertIn(
            "--keep-test-package requires --skip-build.",
            script,
        )
        self.assertIn(
            'adb_shell am force-stop "$TEST_PACKAGE_NAME"',
            script,
        )
        self.assertIn(
            "test_package_cleanup=force_stopped_retained",
            script,
        )
        self.assertIn("ACTIVATE_VPN allow", script)
        self.assertIn("ACTIVATE_VPN:[[:space:]]*allow", script)
        self.assertIn('appops get "$PACKAGE_NAME" ACTIVATE_VPN', script)
        self.assertIn("android.permission.POST_NOTIFICATIONS", script)
        self.assertIn("--expected-abi arm64-v8a", script)
        self.assertIn("android_device_kind=physical", script)
        self.assertIn("--same-as", script)
        self.assertNotIn("--expected-api 24", script)
        self.assertIn('RUN_MARKER="$OUT_DIR/run-marker.txt"', script)
        self.assertIn('tee "$OUT_DIR/instrumentation.txt"', script)
        self.assertIn('ADB_BIN="${ADB_BIN:-adb}"', script)
        self.assertIn('export ADB="$ADB_BIN"', script)
        self.assertIn('ADB_DEVICE=("$ADB_BIN" -s "$ADB_SERIAL")', script)
        self.assertIn("export ADB_BIN", script)
        self.assertNotIn('adb -s "$ADB_SERIAL"', script)
        self.assertIn('CONTINUOUS_LOGCAT="$OUT_DIR/continuous-logcat.txt"', script)
        self.assertIn(
            "setsid --fork --wait bash -c",
            script,
        )
        self.assertIn("continuous_logcat_is_running", script)
        self.assertIn("continuous_logcat_started_alive=true", script)
        self.assertIn("continuous_logcat_start_scope=tail_1_then_follow", script)
        self.assertIn("logcat -T 1 -v threadtime", script)
        self.assertIn("redact_log_evidence", script)
        self.assertIn("redact_android_runtime_log.py", script)
        self.assertIn("continuous_logcat_pgid", script)
        self.assertIn("continuous_logcat_term_sent", script)
        self.assertIn("continuous_logcat_forced_kill", script)
        self.assertNotIn("logcat -c", script)
        self.assertIn("start_continuous_logcat", script)
        self.assertIn("stop_continuous_logcat", script)
        self.assertIn(
            '"$stream_status" == 0 || "$stream_status" == 15 || '
            '"$stream_status" == 143',
            script,
        )
        self.assertIn('trap cleanup EXIT', script)
        self.assertLess(
            script.index("start_continuous_logcat\n\nlog \"Running exact private YAML"),
            script.index('"${ADB_DEVICE[@]}" shell am instrument -w -r'),
        )
        self.assertIn('-e netpilotRetirementRunId "$RETIREMENT_RUN_ID"', script)
        self.assertIn("assert_android_live_yaml_retirement_logcat.py", script)
        self.assertIn('--logcat "$CONTINUOUS_LOGCAT"', script)
        self.assertIn('--run-id "$RETIREMENT_RUN_ID"', script)
        self.assertIn('tee "$OUT_DIR/retirement-logcat-contract.txt"', script)
        self.assertIn("capture_device_data_plane_evidence", script)
        self.assertIn("connectivity-after-instrumentation.txt", script)
        self.assertIn("vpn-after-instrumentation.txt", script)
        self.assertIn("ip-route-after-instrumentation.txt", script)
        self.assertIn("data-plane-logcat.txt", script)
        self.assertIn("assert_android_instrumentation_one_test.py", script)
        self.assertIn("assert_android_live_yaml_test_asset.py", script)
        self.assertIn("-e netpilotLiveYamlSmoke true", script)
        self.assertIn('-e netpilotLiveYamlSha256 "$private_yaml_sha256"', script)
        self.assertIn('-e netpilotLiveYamlBytes "$private_yaml_bytes"', script)
        self.assertIn(
            '-e netpilotExpectedMidStartNetworkRecovery true',
            script,
        )
        self.assertIn('"${REQUIRED_DATA_PLANE_STAGES[@]:0:6}"', script)
        self.assertIn('"mid_start_network_recovery_observed"', script)
        self.assertIn('"${REQUIRED_DATA_PLANE_STAGES[@]:6}"', script)
        self.assertIn(
            '-e class "$TEST_CLASS#$TEST_NAME"',
            script,
        )
        self.assertIn("start-data-stop-start-data-stop", script)
        self.assertIn("raw_ipv4_tcp,dns_tcp,http_response,tls_https_response,live_connections", script)
        self.assertIn(
            "android_live_yaml_smoke_breakpoints=tun,underlay,system_dns,socket_protect",
            script,
        )
        self.assertIn(
            "android_live_yaml_smoke_builtin_policy_matrix=6_of_6_data_plane_passed",
            script,
        )
        self.assertIn(
            "android_live_yaml_smoke_custom_policy_matrix=2_of_2_data_plane_passed",
            script,
        )
        self.assertIn(
            "android_live_yaml_smoke_mid_start_network_recovery=passed",
            script,
        )
        for stage in (
            "cycle_1_resources_ready",
            "cycle_1_protect_exercised",
            "smart_routing_soak_started",
            "smart_routing_soak_crossed_35s",
            "smart_routing_soak_crossed_70s",
            "smart_routing_soak_completed_90s",
            "cycle_2_resources_ready",
            "cycle_2_protect_exercised",
            "policy_builtin_smart_balanced_v1",
            "policy_builtin_low_latency_v1",
            "policy_builtin_stable_v1",
            "policy_builtin_large_transfer_v1",
            "policy_builtin_direct_first_v1",
            "policy_builtin_proxy_first_v1",
            "policy_custom_direct_manual",
            "policy_custom_proxy_latency",
        ):
            self.assertIn(stage, script)
        self.assertIn(
            "android_live_yaml_smoke_smart_routing_soak=90s_crosses_35s_and_70s",
            script,
        )
        self.assertIn(
            '--ordered-status "$DATA_PLANE_STAGE_STATUS_KEY=$stage"',
            script,
        )
        self.assertIn(
            "android_live_yaml_browser_interactive_acceptance=not_run_required_separately",
            script,
        )
        self.assertGreaterEqual(
            script.count('"$INSTALLED_APK_CONTRACT"'),
            4,
        )

    def test_reuse_only_options_reject_implicit_build_mode(self) -> None:
        gate = ROOT / "scripts/android-live-yaml-smoke-arm64.sh"
        for option, expected in (
            (
                "--already-reinstalled",
                "--already-reinstalled requires --skip-build.",
            ),
            (
                "--keep-test-package",
                "--keep-test-package requires --skip-build.",
            ),
        ):
            with self.subTest(option=option):
                completed = subprocess.run(
                    ["bash", str(gate), "--allow-app-data-reset", option],
                    cwd=ROOT,
                    text=True,
                    stdout=subprocess.PIPE,
                    stderr=subprocess.PIPE,
                    check=False,
                )
                self.assertEqual(completed.returncode, 2)
                self.assertIn(expected, completed.stderr)

    def test_default_skip_and_already_reinstalled_modes_execute_distinct_paths(self) -> None:
        cases = (
            ([], True, True, False, False),
            (["--skip-build"], False, True, True, False),
            (
                [
                    "--skip-build",
                    "--already-reinstalled",
                    "--keep-test-package",
                ],
                False,
                False,
                False,
                True,
            ),
        )
        for options, expects_make, expects_install, expects_reuse, keeps_test in cases:
            with self.subTest(options=options):
                completed, calls, out = self._run_fake_gate(options)
                self.assertEqual(
                    completed.returncode,
                    0,
                    msg=f"stdout:\n{completed.stdout}\nstderr:\n{completed.stderr}",
                )
                self.assertEqual("make:" in calls, expects_make)
                self.assertEqual("installer:" in calls, expects_install)
                self.assertEqual("--reuse-built-apks" in calls, expects_reuse)
                self.assertEqual(
                    calls.count("android_debug_build_evidence.py:"),
                    2,
                )
                self.assertEqual(
                    calls.count("assert_android_installed_apk_contract.sh:"),
                    4,
                )
                self.assertEqual(
                    calls.count("assert_android_live_yaml_retirement_logcat.py:"),
                    1,
                )
                self.assertNotIn("path-adb-fallback-used", calls)
                self.assertIn(
                    "adb:-s physical-serial logcat -T 1 -v threadtime",
                    calls,
                )
                self.assertLess(
                    calls.index("adb:-s physical-serial logcat -T 1 -v threadtime"),
                    calls.index(
                        "adb:-s physical-serial shell am instrument -w -r"
                    ),
                )
                self.assertIn(
                    "-e netpilotRetirementRunId l4a-",
                    calls,
                )
                self.assertTrue((out / "continuous-logcat.txt").exists())
                continuous_logcat = (out / "continuous-logcat.txt").read_text(
                    encoding="utf-8"
                )
                self.assertNotIn("fixture-secret", continuous_logcat)
                self.assertIn("[redacted sensitive log line]", continuous_logcat)
                self.assertIn("safe lifecycle marker", continuous_logcat)
                self.assertIn(
                    "log_evidence_redaction=passed",
                    (out / "continuous-logcat-redaction.txt").read_text(
                        encoding="utf-8"
                    ),
                )
                self.assertIn(
                    "continuous_logcat_cleared=false",
                    (out / "continuous-logcat-capture.txt").read_text(
                        encoding="utf-8"
                    ),
                )
                self.assertIn(
                    "continuous_logcat=stopped",
                    (out / "continuous-logcat-capture.txt").read_text(
                        encoding="utf-8"
                    ),
                )
                self.assertIn(
                    "continuous_logcat_was_running_at_stop=1",
                    (out / "continuous-logcat-capture.txt").read_text(
                        encoding="utf-8"
                    ),
                )
                self.assertIn(
                    "continuous_logcat_term_sent=1",
                    (out / "continuous-logcat-capture.txt").read_text(
                        encoding="utf-8"
                    ),
                )
                self.assertIn(
                    "continuous_logcat_forced_kill=0",
                    (out / "continuous-logcat-capture.txt").read_text(
                        encoding="utf-8"
                    ),
                )
                if keeps_test:
                    self.assertNotIn(
                        "uninstall app.netpilot.android.test",
                        calls,
                    )
                    self.assertIn(
                        "shell am force-stop app.netpilot.android.test",
                        calls,
                    )
                    self.assertIn(
                        "test_package_cleanup=force_stopped_retained",
                        (out / "test-package-cleanup.txt").read_text(
                            encoding="utf-8"
                        ),
                    )
                else:
                    self.assertIn(
                        "uninstall app.netpilot.android.test",
                        calls,
                    )

    def test_expected_mid_start_network_recovery_mode_is_forwarded_and_required(self) -> None:
        completed, calls, out = self._run_fake_gate(
            ["--skip-build", "--expect-mid-start-network-recovery"]
        )
        self.assertEqual(
            0,
            completed.returncode,
            f"stdout:\n{completed.stdout}\nstderr:\n{completed.stderr}",
        )
        self.assertIn(
            "-e netpilotExpectedMidStartNetworkRecovery true",
            calls,
        )
        self.assertIn(
            "android_live_yaml_smoke_mid_start_network_recovery=passed",
            (out / "summary.txt").read_text(encoding="utf-8"),
        )

    def test_gate_accepts_util_linux_raw_sigterm_collector_status(self) -> None:
        completed, calls, out = self._run_fake_gate(
            ["--skip-build"],
            logcat_term_by_signal=True,
        )
        self.assertEqual(
            0,
            completed.returncode,
            f"stdout:\n{completed.stdout}\nstderr:\n{completed.stderr}",
        )
        self.assertNotIn("path-adb-fallback-used", calls)
        capture = (out / "continuous-logcat-capture.txt").read_text(
            encoding="utf-8"
        )
        self.assertIn("continuous_logcat_was_running_at_stop=1", capture)
        self.assertIn("continuous_logcat_term_sent=1", capture)
        self.assertIn("continuous_logcat_forced_kill=0", capture)
        self.assertIn("continuous_logcat_exit_status=15", capture)

    def test_gate_fails_closed_when_collector_exits_before_owned_term(self) -> None:
        completed, calls, out = self._run_fake_gate(
            ["--skip-build"],
            logcat_exit_before_stop_term=True,
        )
        self.assertEqual(
            1,
            completed.returncode,
            f"stdout:\n{completed.stdout}\nstderr:\n{completed.stderr}",
        )
        self.assertNotIn("path-adb-fallback-used", calls)
        capture = (out / "continuous-logcat-capture.txt").read_text(
            encoding="utf-8"
        )
        self.assertIn("continuous_logcat_was_running_at_stop=1", capture)
        self.assertIn("continuous_logcat_term_sent=0", capture)
        self.assertIn("continuous_logcat_forced_kill=0", capture)
        self.assertIn("continuous_logcat_exit_status=0", capture)

    def test_gate_fails_closed_when_continuous_logcat_exits_or_ignores_stop(self) -> None:
        cases = (
            (
                "early_exit",
                {"logcat_exit_early": True},
                ("continuous_logcat=failed_to_start", "continuous_logcat_was_running_at_stop=0"),
            ),
            ("forced_kill", {"logcat_ignore_term": True}, ("forced_kill=1",)),
        )
        for name, kwargs, evidence_options in cases:
            with self.subTest(name=name):
                completed, calls, out = self._run_fake_gate(
                    ["--skip-build"],
                    **kwargs,
                )
                self.assertEqual(completed.returncode, 1)
                self.assertNotIn("path-adb-fallback-used", calls)
                capture = (out / "continuous-logcat-capture.txt").read_text(
                    encoding="utf-8"
                )
                self.assertTrue(
                    any(evidence in capture for evidence in evidence_options),
                    capture,
                )
                process_table = subprocess.run(
                    ["ps", "-eo", "args="],
                    text=True,
                    stdout=subprocess.PIPE,
                    stderr=subprocess.PIPE,
                    check=True,
                ).stdout
                self.assertNotIn(
                    str(out.parent / "fake-bin/controlled-adb"),
                    process_table,
                )

    def test_instrumentation_enforces_exact_fixture_real_protocols_and_restart(self) -> None:
        source = (
            ROOT
            / "ui/flutter/android/app/src/androidTest/kotlin/app/netpilot/android/"
            "LiveClashMetaAndroidInstrumentedTest.kt"
        ).read_text(encoding="utf-8")

        self.assertIn("LIVE_YAML_SHA256_ARGUMENT", source)
        self.assertIn("MID_START_NETWORK_RECOVERY_ARGUMENT", source)
        self.assertIn("assertExpectedMidStartNetworkRecovery(", source)
        self.assertIn("MAX_EXPECTED_NETWORK_RECOVERY_REJECTIONS", source)
        self.assertIn("mid_start_network_recovery_observed", source)
        self.assertIn("expectedRouteFailureBaseline", source)
        self.assertIn("AndroidExactSocketRouteTelemetrySnapshot.EMPTY", source)
        self.assertIn("bytes.sha256Hex()", source)
        self.assertIn('label = "raw IPv4 TCP"', source)
        self.assertIn('label = "hostname DNS plus TCP"', source)
        self.assertIn('label = "HTTP response"', source)
        self.assertIn('label = "TLS HTTPS response"', source)
        self.assertIn("runDataPlaneCycle(", source)
        self.assertIn("cycle = 1,", source)
        self.assertIn("cycle = 2,", source)
        self.assertIn(
            '"durable save reused the content-derived preview identity"',
            source,
        )
        self.assertIn('Regex("profile_[0-9a-f]{32}")', source)
        self.assertIn("core.listProfiles(", source)
        self.assertIn("core.getProfileContent(", source)
        self.assertIn('"sha256:${savedContent.content.toByteArray', source)
        self.assertNotIn(
            '"fresh import and durable save resolved to different profiles"',
            source,
        )
        self.assertIn("smartRouting = true", source)
        self.assertNotIn("smartRouting = false", source)
        self.assertIn("runSmartRoutingDeadlineSoak(", source)
        self.assertIn("runRoutingPolicyMatrix(", source)
        self.assertIn("runRoutingPolicyDataPlaneCase(", source)
        self.assertIn("BUILT_IN_POLICY_CASES", source)
        self.assertIn("CUSTOM_POLICY_CASES", source)
        self.assertIn("RoutingPolicyMode.ROUTING_POLICY_MODE_BUILT_IN", source)
        self.assertIn("RoutingPolicyMode.ROUTING_POLICY_MODE_CUSTOM", source)
        self.assertIn("requireSuccessfulExternalProbe(", source)
        self.assertIn("requireSuccessfulInProcessHTTPSProbe(", source)
        self.assertIn("requireWithBoundedInProcessHTTPSEofRetry(", source)
        self.assertIn("requireSuccessfulInProcessHTTPSProbeAttempt(", source)
        self.assertIn("hasEofCause(failure)", source)
        self.assertIn("current is EOFException", source)
        self.assertIn("IN_PROCESS_HTTPS_MAX_ATTEMPTS = 3", source)
        self.assertIn("IN_PROCESS_HTTPS_TIMEOUT_MS = 50_000L", source)
        self.assertIn('connection.setRequestProperty("Connection", "close")', source)
        self.assertIn("label = \"$label attempt $attempt\"", source)
        self.assertIn("NETPILOT_IN_PROCESS_HTTPS_RETRY", source)
        self.assertIn("SMART_ROUTING_SOAK_MS = 90_000L", source)
        self.assertIn("FIRST_TELEMETRY_DEADLINE_MS = 35_000L", source)
        self.assertIn("SECOND_TELEMETRY_DEADLINE_MS = 70_000L", source)
        self.assertIn("smart_routing_soak_crossed_35s", source)
        self.assertIn("smart_routing_soak_crossed_70s", source)
        self.assertIn("smart_routing_soak_completed_90s", source)
        self.assertIn("RUNTIME_MONITOR_CONNECTION_STATE_CONNECTED", source)
        self.assertIn("resources.runtimeMonitorActive", source)
        self.assertIn("assertAndroidVpnDataPlaneReady(", source)
        self.assertIn("AndroidVpnProcessController.nativeRuntimeResourceEvidence()", source)
        self.assertIn("AndroidVpnProcessController.physicalUnderlaySnapshot()", source)
        self.assertIn("AndroidMihomoPlatformBridge.telemetrySnapshot()", source)
        self.assertIn(
            "protection.attemptCount > readyBefore.protection.attemptCount",
            source,
        )
        self.assertIn("readyBefore.protection.withoutOwnerCount", source)
        self.assertIn("readyBefore.protection.failureCount", source)
        self.assertIn("route.socketRouteTelemetry.totalAttemptCount >", source)
        self.assertIn("route.socketRouteTelemetry.successCount >", source)
        self.assertIn("telemetry.protectRejectedCount", source)
        self.assertIn("telemetry.bindOrDuplicateFailureCount", source)
        self.assertIn("telemetry.staleLeaseRejectedCount", source)
        self.assertIn("telemetry.invalidFdCount", source)
        self.assertIn("assertCleanMihomoRetirement(", source)
        self.assertEqual(3, source.count("assertCleanMihomoRetirement("))
        self.assertIn(
            """val firstRetiredProtection = assertCleanMihomoRetirement(
                label = "first Stop",
                cycle = 1,
                runID = retirementEvidenceRunID,
                context = context,
                baseline = firstRetirementBaseline,
            )""",
            source,
        )
        self.assertIn(
            """assertCleanMihomoRetirement(
                label = "second Stop",
                cycle = 2,
                runID = retirementEvidenceRunID,
                context = context,
                baseline = secondRetirementBaseline,
            )""",
            source,
        )
        self.assertIn("requireRetirementEvidenceRunID(arguments)", source)
        self.assertIn("NETPILOT_RETIREMENT_MARKER", source)
        self.assertIn("NETPILOT_RETIREMENT_QUIET_SAMPLE", source)
        self.assertIn("RETIREMENT_PHASE_BEGIN", source)
        self.assertIn("RETIREMENT_PHASE_QUIET_BEGIN", source)
        self.assertIn("RETIREMENT_PHASE_END", source)
        self.assertEqual(5, source.count("logRetirementEvidenceMarker("))
        self.assertIn("service_generation=$serviceGeneration", source)
        self.assertIn("elapsed_ms=$elapsedMs", source)
        self.assertIn("pid=$processID", source)
        self.assertIn("Process.myPid()", source)
        self.assertIn("SystemClock.elapsedRealtime()", source)
        self.assertIn('label = "first Stop to second Start"', source)
        self.assertIn("MIHOMO_RETIREMENT_QUIESCENCE_MS = 1_000L", source)
        self.assertIn("PHYSICAL_RETIREMENT_MINIMUM_QUIET_SAMPLES = 25", source)
        self.assertIn("PHYSICAL_RETIREMENT_MAX_SAMPLE_GAP_MS = 1_000L", source)
        self.assertIn(
            "actualQuietWindowMs >= PHYSICAL_RETIREMENT_QUIET_WINDOW_MS",
            source,
        )
        self.assertIn(
            "sampleCount >= PHYSICAL_RETIREMENT_MINIMUM_QUIET_SAMPLES",
            source,
        )
        self.assertIn(
            "maximumSampleGapMs <= PHYSICAL_RETIREMENT_MAX_SAMPLE_GAP_MS",
            source,
        )
        self.assertIn("sample_gap_ms=$sampleGapMs", source)
        self.assertIn("max_gap_ms=$maximumSampleGapMs", source)
        self.assertIn(
            "protection.generation == baseline.protection.generation",
            source,
        )
        self.assertNotIn(
            "protection.attemptCount == baseline.protection.attemptCount",
            source,
        )
        self.assertNotIn(
            "protection.successCount == baseline.protection.successCount",
            source,
        )
        self.assertNotIn("inherited socket-protection failures", source)
        self.assertIn("DATA_PLANE_STAGE_STATUS_KEY", source)
        self.assertIn("dataPlaneSummary()", source)
        self.assertIn("ParcelFileDescriptor.AutoCloseInputStream", source)
        self.assertNotIn("FileInputStream(descriptor.fileDescriptor)", source)
        self.assertIn("encodedUiAutomationShellCommand(body)", source)
        self.assertIn("NETPILOT_EXTERNAL_PROBE_START", source)
        self.assertIn("NETPILOT_EXTERNAL_PROBE_UID", source)
        self.assertIn("NETPILOT_EXTERNAL_PROBE_COMMAND_RC", source)
        self.assertIn("NETPILOT_EXTERNAL_PROBE_END", source)
        self.assertIn("externalUid == SHELL_UID", source)
        self.assertIn("toybox timeout -s KILL", source)
        self.assertIn("toybox nc -w 15 -q 2", source)
        self.assertNotIn("toybox nc -z", source)
        self.assertIn("resolveReachableRawIPv4ProbeHost", source)
        self.assertIn("filterIsInstance<Inet4Address>()", source)
        self.assertIn('RAW_IPV4_DISCOVERY_HOST = "www.baidu.com"', source)
        self.assertIn("durationMs <=", source)
        self.assertIn("shellSingleQuote", source)
        self.assertIn("requireObservedInProcessHTTPSProbe(", source)
        self.assertIn("status in 200..399", source)
        self.assertIn('label = "second Start"', source)
        self.assertIn("assertRunningAppliedArtifactBound(", source)
        self.assertIn("authority.host.artifactLifecycle.applied", source)
        self.assertIn("actualConfig.toByteArray(Charsets.UTF_8).sha256Hex()", source)
        self.assertIn("apply.appliedArtifact.configSha256", source)
        self.assertIn("OP109 is a pure projection", source)
        self.assertIn("val expectedBusinessConfig = bindBusinessConfig(", source)
        self.assertIn("val secondSourceStateVersion = runtime.runtimeStateVersion(profileID)", source)
        self.assertIn("val secondShapeProjection = client.prepareTunnelArtifact(", source)
        self.assertIn('label = "post-soak private-YAML OP109 projection"', source)
        self.assertIn("val actualBusinessConfig = bindBusinessConfig(", source)
        self.assertIn("expectedBusinessConfig.normalizedSizeBytes", source)
        self.assertIn("actualBusinessConfig.normalizedSizeBytes", source)
        self.assertIn("expectedBusinessConfig.normalizedSHA256", source)
        self.assertIn("actualBusinessConfig.normalizedSHA256", source)
        self.assertIn("ROOT_CONTROLLER_LINE", source)
        self.assertIn("ROOT_SECRET_LINE", source)
        self.assertIn("Every other byte remains in the normalized digest", source)
        self.assertNotIn("but it is not claimed as the later Start's", source)
        self.assertIn("observation.id !in observationIDsBefore", source)
        self.assertIn("observation.hasProvenance()", source)
        self.assertIn(
            "observation.provenance.profileId == profileID",
            source,
        )
        self.assertIn(
            "observation.provenance.tunnelSession == expectedSession",
            source,
        )
        self.assertIn(
            "observation.provenance.tunnelArtifact == expectedArtifact",
            source,
        )
        self.assertIn(
            "RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR",
            source,
        )
        self.assertIn("observation.provenance.producer.generation > 0L", source)
        self.assertIn("probeStartedUnixSeconds", source)
        self.assertIn("observationMatchesProbe(", source)
        self.assertIn("observationCreatedUnixSeconds", source)
        self.assertIn("observationObservedUnixSeconds", source)
        self.assertIn("expectedPort = port", source)
        self.assertIn("expectedPort = 80", source)
        self.assertIn("expectedPort = 443", source)
        self.assertIn("destinationPort(observationDestination)", source)
        self.assertNotIn("observationMatchesHost(", source)
        self.assertIn(
            "NETPILOT_BROWSER_INTERACTIVE_ACCEPTANCE=not_run_required_separately",
            source,
        )
        self.assertNotIn('!config.contains("raw.githubusercontent.com")', source)

    def test_make_exposes_serial_bound_arm64_live_yaml_gate(self) -> None:
        makefile = (ROOT / "Makefile").read_text(encoding="utf-8")
        self.assertIn("android-live-yaml-smoke-arm64", makefile.splitlines()[0])
        target = makefile.split("android-live-yaml-smoke-arm64:\n", 1)[1].split(
            "\nandroid-verify-x64:", 1
        )[0]
        self.assertIn('test -n "$$ANDROID_SERIAL"', target)
        self.assertIn("android-live-yaml-smoke-arm64.sh", target)
        self.assertIn('--serial "$$ANDROID_SERIAL"', target)
        self.assertNotIn("android-live-yaml-smoke-x64", target)
        self.assertNotIn("API 24", target)
        x64_target = makefile.split("android-live-yaml-smoke-x64:\n", 1)[1].split(
            "\nandroid-live-yaml-smoke-arm64:", 1
        )[0]
        for stage in (
            "smart_routing_soak_started",
            "smart_routing_soak_crossed_35s",
            "smart_routing_soak_crossed_70s",
            "smart_routing_soak_completed_90s",
        ):
            self.assertIn(
                f'--ordered-status "netpilot_live_data_plane_stage={stage}"',
                x64_target,
            )
        self.assertIn(
            "$(ENV) && set -euo pipefail;",
            x64_target.split("assert_android_instrumentation_one_test.py", 1)[0],
        )
        status = makefile.split("android-live-yaml-smoke-arm64-status:\n", 1)[1].split(
            "\nandroid-verify-x64:", 1
        )[0]
        self.assertIn("not_run_by_host_gate", status)
        self.assertIn("not_run_required_separately", status)


if __name__ == "__main__":
    unittest.main()
