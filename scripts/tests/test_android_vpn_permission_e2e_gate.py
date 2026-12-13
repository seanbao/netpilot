import os
from pathlib import Path
import subprocess
import tempfile
import textwrap
import unittest

from fake_android_subprocess import sanitize_fake_android_subprocess_environment


REPO_ROOT = Path(__file__).resolve().parents[2]


class AndroidVpnPermissionEndToEndGateTest(unittest.TestCase):
    def test_gate_revokes_consent_and_requires_one_non_skipped_real_test(self) -> None:
        script = (REPO_ROOT / "scripts/android-vpn-permission-e2e-gate.sh").read_text(
            encoding="utf-8",
        )

        pre_run = script.split(
            'log "Clearing durable app/test state and revoking prior VPN consent."',
            1,
        )[1].split(
            'log "Running real Flutter Start, consent, Stop, restart, and final Stop lifecycle."',
            1,
        )[0]
        self.assertIn('appops set "$PACKAGE_NAME" ACTIVATE_VPN default', pre_run)
        self.assertIn('appops-before.txt', pre_run)
        self.assertIn(
            '"$ADB_BIN" -s "$ADB_SERIAL" shell am instrument -w -r',
            script,
        )
        self.assertIn('-e "$TEST_ARGUMENT" true', script)
        self.assertIn('-e class "$TEST_CLASS#$TEST_NAME"', script)
        self.assertIn('INSTRUMENTATION_TIMEOUT_SECONDS:-900', script)
        self.assertIn(
            'TEST_CLASS="app.netpilot.android.VpnPermissionFlutterEndToEndInstrumentedTest"',
            script,
        )
        self.assertIn("assert_android_instrumentation_one_test.py", script)
        self.assertIn('RUN_MARKER="$OUT_DIR/run-marker.txt"', script)
        self.assertIn('flutter_start_button_clicked', script)
        self.assertIn('system_dialog_positive_button_clicked', script)
        self.assertIn('op214_applied_artifacts_identical', script)
        self.assertIn('flutter_heartbeat_running_busy_false', script)
        self.assertIn('flutter_stop_button_clicked', script)
        self.assertIn('flutter_stopped_successor_busy_false', script)
        self.assertIn('flutter_restart_button_clicked', script)
        self.assertIn('flutter_restart_running_busy_false', script)
        self.assertIn('flutter_final_stop_button_clicked', script)
        self.assertIn('flutter_final_stopped_successor_busy_false', script)
        self.assertIn(
            'ordered_stage_args+=(--ordered-status "$STAGE_STATUS_KEY=$stage")',
            script,
        )
        self.assertIn('android_vpn_permission_e2e=passed', script)
        self.assertGreaterEqual(script.count('"$INSTALLED_APK_CONTRACT"'), 4)
        self.assertIn("android_vpn_permission_e2e_app_apk_sha256", script)
        self.assertIn("android_vpn_permission_e2e_test_apk_sha256", script)
        self.assertIn("android_vpn_permission_e2e_source_sha256", script)
        self.assertIn("android_vpn_permission_e2e_aar_sha256", script)
        self.assertIn('cp "$BUILD_EVIDENCE" "$OUT_DIR/build-evidence.txt"', script)
        self.assertIn(
            'cmp -s "$BUILD_EVIDENCE" "$OUT_DIR/build-evidence.txt"',
            script,
        )
        post_run_verification = script.split(
            'log "Revalidating the immutable build-evidence snapshot after instrumentation."',
            1,
        )[1]
        self.assertIn('python3 "$BUILD_EVIDENCE_TOOL"', post_run_verification)
        self.assertIn("verify \\", post_run_verification)
        self.assertIn("build-evidence-after.txt", post_run_verification)
        self.assertLess(
            script.index(
                'log "Revalidating the immutable build-evidence snapshot after instrumentation."'
            ),
            script.index("android_vpn_permission_e2e=passed"),
        )
        self.assertEqual(2, script.count('"$INSTALL_DEBUG_TEST" \\'))
        install_sections = script.split('"$INSTALL_DEBUG_TEST" \\')[1:]
        for install_section in install_sections:
            self.assertIn('--serial "$ADB_SERIAL"', install_section.split("fi", 1)[0])
        self.assertIn('export ANDROID_SERIAL="$ADB_SERIAL"', script)
        self.assertIn("--same-as", script)
        self.assertIn("--require-physical", script)

        instrumented_test = (
            REPO_ROOT
            / "ui/flutter/android/app/src/androidTest/kotlin/app/netpilot/android/"
            "VpnPermissionFlutterEndToEndInstrumentedTest.kt"
        ).read_text(encoding="utf-8")
        self.assertIn("VPN_DIALOG_TIMEOUT_MS = 180_000L", instrumented_test)
        self.assertIn("VPN_CONSENT_VISIBLE_TIMEOUT_MS = 60_000L", instrumented_test)
        self.assertIn("FLUTTER_CONTROL_BUTTON_TIMEOUT_MS = 180_000L", instrumented_test)
        self.assertIn("grantNotificationPermission", instrumented_test)
        self.assertIn('append(" --esal dart_entrypoint_args netpilot-ui-heartbeat")', instrumented_test)
        self.assertIn("clickFlutterStart(instrumentation.uiAutomation)", instrumented_test)
        self.assertIn("clickFlutterStop(instrumentation.uiAutomation)", instrumented_test)
        self.assertIn("val actions = clickableSelfOrDescendants(identifiedControl)", instrumented_test)
        clickable_search = instrumented_test.split("private fun clickableSelfOrDescendants(", 1)[1]
        self.assertIn("queue.add(root)", clickable_search.split("while (queue.isNotEmpty())", 1)[0])
        self.assertIn("actions.size > 1", instrumented_test)
        self.assertIn("actions.singleOrNull()", instrumented_test)
        self.assertIn("AccessibilityNodeInfo.ACTION_CLICK", instrumented_test)
        self.assertNotIn("input swipe", instrumented_test)
        consent_wait = instrumented_test.split(
            "private fun awaitFrameworkVpnConsentVisible",
            1,
        )[1].split("private fun clickFlutterStart", 1)[0]
        self.assertIn("SystemClock.elapsedRealtime()", consent_wait)
        self.assertIn("VpnService.prepare(context)", consent_wait)
        self.assertIn("SystemClock.sleep(minOf(POLL_INTERVAL_MS, remaining))", consent_wait)
        self.assertIn("last prepare Intent=$lastPrepare", consent_wait)
        self.assertIn('STAGE_FLUTTER_START_CLICKED = "flutter_start_button_clicked"', instrumented_test)
        acceptance_body = instrumented_test.split(
            "fun ungrantedConsentFlutterStartStopRestartAndFinalStopRemainUsable()",
            1,
        )[1].split("private fun requireDedicatedInvocationOrSkipBroadSuite", 1)[0]
        self.assertNotIn("client.startTunnel(", acceptance_body)
        self.assertNotIn("client.stopTunnel(", acceptance_body)
        self.assertIn('label = "Flutter Stop"', acceptance_body)
        self.assertIn('label = "Flutter restart"', acceptance_body)
        self.assertIn('label = "final Flutter Stop"', acceptance_body)
        self.assertIn("assertRunningAppliedArtifactBound(", acceptance_body)
        self.assertEqual(2, acceptance_body.count("assertRunningAppliedArtifactBound("))
        self.assertIn("firstAppliedBinding.ownerCursor", acceptance_body)
        self.assertIn("secondAppliedBinding.ownerCursor", acceptance_body)
        self.assertIn(
            "Flutter restart retained the first running artifact owner cursor",
            acceptance_body,
        )
        self.assertIn(
            "val secondStartMinimum =",
            acceptance_body,
        )
        self.assertIn(
            "minimumSourceStateVersion = secondStartMinimum",
            acceptance_body,
        )
        self.assertIn(
            "secondAppliedBinding.sourceStateVersion.covers(",
            acceptance_body,
        )
        self.assertIn("Production Flutter Start compiles", instrumented_test)
        self.assertIn(
            "val preflightClashPort = allocateLoopbackClashPort(PREFLIGHT_CLASH_PORT)",
            acceptance_body,
        )
        self.assertIn("clashPort = preflightClashPort", acceptance_body)
        self.assertIn(
            "controllerSecret = TEST_MIHOMO_CONTROLLER_SECRET",
            acceptance_body,
        )
        self.assertIn(
            "assertHostOwnedControllerProjection(prepared.configYaml, preflightClashPort)",
            acceptance_body,
        )
        self.assertLess(
            acceptance_body.index(
                "assertHostOwnedControllerProjection(prepared.configYaml, preflightClashPort)"
            ),
            acceptance_body.index("Mihomo.validateConfig(prepared.configYaml)"),
        )
        controller_projection = instrumented_test.split(
            "private fun assertHostOwnedControllerProjection",
            1,
        )[1].split("private fun waitForFlutterStopped", 1)[0]
        self.assertIn("external-controller:", controller_projection)
        self.assertIn('"127.0.0.1:$clashPort"', controller_projection)
        self.assertIn("TEST_MIHOMO_CONTROLLER_SECRET", controller_projection)
        self.assertIn("val artifactLifecycle = authority.host.artifactLifecycle", instrumented_test)
        self.assertIn("apply.appliedArtifact.configSha256", instrumented_test)
        running_binding = instrumented_test.split(
            "private fun assertRunningAppliedArtifactBound",
            1,
        )[1].split("private fun waitForFlutterStopped", 1)[0]
        self.assertIn("authoritySessionCursor", running_binding)
        self.assertIn(
            "appliedSourceStateVersion.covers(minimumSourceStateVersion)",
            running_binding,
        )
        self.assertIn(
            "assertEquals(appliedSourceStateVersion, appliedOwner.artifact.sourceStateVersion)",
            running_binding,
        )
        self.assertIn("appliedSourceStateVersion.toProto()", running_binding)
        self.assertIn("apply.hasTargetCoreStateVersion()", running_binding)
        self.assertIn("apply.hasAppliedCoreStateVersion()", running_binding)
        self.assertIn("apply.targetCoreStateVersion", running_binding)
        self.assertIn("apply.appliedCoreStateVersion", running_binding)
        self.assertIn("assertHostOwnedAppliedController(actualConfig)", running_binding)
        self.assertLess(
            running_binding.index("assertHostOwnedAppliedController(actualConfig)"),
            running_binding.index("Mihomo.validateConfig(actualConfig)"),
        )
        self.assertIn("artifactLifecycle.durableCursor", running_binding)
        self.assertIn("appliedOwner.sessionCursor", running_binding)
        self.assertIn("assertAndroidCursorMatchesOp214(", running_binding)
        self.assertIn("apply.desiredArtifact,", running_binding)
        self.assertIn("apply.appliedArtifact,", running_binding)

        flutter_controls = (
            REPO_ROOT / "ui/flutter/lib/widgets/tunnel_presentation.dart"
        ).read_text(encoding="utf-8")
        self.assertIn(
            "tunnelStartSemanticsIdentifier = 'netpilot.start_tunnel'",
            flutter_controls,
        )
        self.assertIn(
            "tunnelStopSemanticsIdentifier = 'netpilot.stop_tunnel'",
            flutter_controls,
        )
        flutter_control_test = (
            REPO_ROOT / "ui/flutter/test/advanced_workspace_test.dart"
        ).read_text(encoding="utf-8")
        self.assertIn(
            "find.bySemanticsIdentifier(tunnelStartSemanticsIdentifier)",
            flutter_control_test,
        )
        self.assertIn(
            "find.bySemanticsIdentifier(tunnelStopSemanticsIdentifier)",
            flutter_control_test,
        )
        self.assertIn("await tester.tap(stop)", flutter_control_test)
        self.assertIn('FLUTTER_START_SEMANTICS_ID = "netpilot.start_tunnel"', instrumented_test)
        self.assertIn('FLUTTER_STOP_SEMANTICS_ID = "netpilot.stop_tunnel"', instrumented_test)
        self.assertLess(
            instrumented_test.index(".saveProfile(SOURCE_NAME, source)"),
            instrumented_test.index("activity = launchMainActivity"),
        )
        self.assertIn("am start -W", instrumented_test)
        self.assertIn("encodedUiAutomationShellCommand", instrumented_test)
        self.assertIn(".executeShellCommand(", instrumented_test)
        self.assertIn("netpilot_activity_launch_rc", instrumented_test)
        self.assertIn("ParcelFileDescriptor.AutoCloseInputStream", instrumented_test)
        self.assertNotIn(
            "instrumentation.targetContext.startActivity(launchIntent)",
            instrumented_test,
        )

    def test_physical_gate_fails_fast_on_locked_or_sleeping_devices(self) -> None:
        script = (REPO_ROOT / "scripts/android-vpn-permission-e2e-gate.sh").read_text(
            encoding="utf-8",
        )

        self.assertIn("assert_physical_device_awake_and_unlocked()", script)
        self.assertIn("shell dumpsys power", script)
        self.assertIn("shell dumpsys window policy", script)
        self.assertIn("shell dumpsys trust", script)
        self.assertIn("mWakefulness=Awake", script)
        self.assertIn("Device locked:", script)
        self.assertIn("mShowingLockscreen=true", script)
        self.assertIn("mShowingLockscreen=false", script)
        self.assertIn("refusing to mutate app or VPN state", script)
        pre_build = script.index(
            "assert_physical_device_awake_and_unlocked pre-build"
        )
        install = script.index('if ((RUN_BUILD)); then', pre_build)
        pre_instrumentation = script.index(
            "assert_physical_device_awake_and_unlocked pre-instrumentation"
        )
        instrument = script.index(
            '"$ADB_BIN" -s "$ADB_SERIAL" shell am instrument -w -r',
        )
        self.assertLess(pre_build, install)
        self.assertLess(pre_instrumentation, instrument)

    def test_exit_trap_captures_private_evidence_before_bounded_cleanup(self) -> None:
        script = (REPO_ROOT / "scripts/android-vpn-permission-e2e-gate.sh").read_text(
            encoding="utf-8",
        )

        self.assertIn("umask 077", script)
        self.assertIn('chmod 700 "$OUT_DIR"', script)
        self.assertIn("DIAGNOSTIC_ADB_TIMEOUT_SECONDS", script)
        self.assertIn("capture_exit_diagnostics()", script)
        self.assertIn("capture_exit_screenshot", script)
        self.assertIn("exec-out screencap -p", script)
        self.assertIn("uiautomator dump --compressed", script)
        self.assertIn("uiautomator-exit.xml", script)
        self.assertIn("logcat-exit.txt", script)
        self.assertIn("'NetpilotVpnService:V'", script)
        self.assertIn("'*:S'", script)
        self.assertIn("redact_android_runtime_log.py", script)
        self.assertIn("logcat-exit-redaction.txt", script)
        self.assertIn("private_configuration_content_captured=false", script)
        for evidence in (
            "vpn-management-exit.txt",
            "connectivity-exit.txt",
            "window-exit.txt",
            "activity-exit.txt",
            "appops-exit.txt",
            "device-after.txt",
        ):
            self.assertIn(evidence, script)
        self.assertIn("shell dumpsys vpn_management", script)
        self.assertIn("shell dumpsys connectivity", script)
        self.assertIn("shell dumpsys window", script)
        self.assertIn("shell dumpsys activity activities", script)
        on_exit = script.split("on_exit() {", 1)[1].split(
            "assert_physical_device_awake_and_unlocked()",
            1,
        )[0]
        self.assertLess(
            on_exit.index('capture_exit_diagnostics "$exit_status"'),
            on_exit.index("cleanup ||"),
        )
        self.assertIn('exit "$exit_status"', on_exit)
        self.assertIn("trap on_exit EXIT", script)

        cleanup = script.split("cleanup() {", 1)[1].split("on_exit() {", 1)[0]
        self.assertIn('force-stop "$TEST_PACKAGE_NAME"', cleanup)
        self.assertIn('force-stop "$PACKAGE_NAME"', cleanup)
        self.assertIn("VPN_APPOP_RESTORE_MODE", cleanup)
        self.assertIn("DIAGNOSTIC_ADB_TIMEOUT_SECONDS", cleanup)
        self.assertIn('>"$OUT_DIR/cleanup.txt"', cleanup)
        self.assertIn('return "$cleanup_status"', cleanup)
        self.assertIn("exit_status == 0 && cleanup_status != 0", on_exit)
        self.assertLess(
            script.index("snapshot_vpn_appop_for_cleanup"),
            script.index('adb_shell pm clear "$PACKAGE_NAME"'),
        )
        self.assertIn('grep -qxF "Success" "$OUT_DIR/pm-clear-app.txt"', script)
        self.assertIn('grep -qxF "Success" "$OUT_DIR/pm-clear-test.txt"', script)

    def test_api29_absent_package_can_be_snapshotted_without_pm_path(self) -> None:
        script = (REPO_ROOT / "scripts/android-vpn-permission-e2e-gate.sh").read_text(
            encoding="utf-8",
        )
        snapshot_function = "snapshot_vpn_appop_for_cleanup() {" + script.split(
            "snapshot_vpn_appop_for_cleanup() {",
            1,
        )[1].split("\ncleanup() {", 1)[0]

        with tempfile.TemporaryDirectory() as temporary:
            result = subprocess.run(
                ["bash", "-c", textwrap.dedent(
                    f"""\
                    set -euo pipefail
                    PACKAGE_NAME=app.netpilot.android
                    OUT_DIR={temporary!s}
                    VPN_APPOP_RESTORE_MODE=unexpected
                    VPN_APPOP_SNAPSHOT_TAKEN=0
                    adb_shell() {{
                        if [[ "$*" == "pm list packages app.netpilot.android" ]]; then
                            return 0
                        fi
                        printf 'unexpected adb command: %s\\n' "$*" >&2
                        return 97
                    }}
                    {snapshot_function}
                    snapshot_vpn_appop_for_cleanup
                    printf 'restore=%s snapshot=%s\\n' \\
                        "$VPN_APPOP_RESTORE_MODE" "$VPN_APPOP_SNAPSHOT_TAKEN"
                    """
                )],
                cwd=REPO_ROOT,
                text=True,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                timeout=10,
                check=False,
            )

            self.assertEqual(0, result.returncode, result.stdout + result.stderr)
            self.assertIn("restore=default snapshot=1", result.stdout)
            self.assertEqual(
                "vpn_appop_restore_mode=default\n",
                (Path(temporary) / "appops-restore-plan.txt").read_text(
                    encoding="utf-8",
                ),
            )
            self.assertIn(
                "package not installed before gate",
                (Path(temporary) / "appops-original.txt").read_text(
                    encoding="utf-8",
                ),
            )

    def test_locked_physical_device_stops_before_install_and_emits_exit_evidence(
        self,
    ) -> None:
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            fake_adb = root / "adb"
            calls = root / "adb-calls.txt"
            out = root / "evidence"
            fake_adb.write_text(
                textwrap.dedent(
                    """\
                    #!/usr/bin/env bash
                    set -euo pipefail
                    printf '%s\\n' "$*" >>"$FAKE_ADB_CALLS"
                    if [[ "$1" == "-s" ]]; then
                        shift 2
                    fi
                    case "$1" in
                        get-state)
                            echo device
                            ;;
                        exec-out)
                            printf 'fake-png'
                            ;;
                        pull)
                            printf '<hierarchy rotation="0"/>' >"$3"
                            ;;
                        logcat)
                            echo '07-18 NetpilotVpnService: permission test'
                            ;;
                        shell)
                            shift
                            case "$*" in
                                "getprop ro.build.version.sdk") echo 36 ;;
                                "getprop ro.product.cpu.abi") echo arm64-v8a ;;
                                "getprop ro.build.fingerprint") echo vendor/device/build:user/release ;;
                                "cat /proc/sys/kernel/random/boot_id")
                                    echo 11111111-2222-3333-4444-555555555555
                                    ;;
                                "getprop ro.kernel.qemu"|"getprop ro.boot.qemu") echo 0 ;;
                                "getprop ro.hardware") echo physical-hardware ;;
                                "getprop ro.product.device") echo physical-device ;;
                                "getprop ro.product.manufacturer") echo OPPO ;;
                                "getprop ro.product.model") echo physical-model ;;
                                "dumpsys power")
                                    echo 'mWakefulness=Awake'
                                    echo 'mInteractive=true'
                                    ;;
                                "dumpsys window policy")
                                    echo 'isStatusBarKeyguard=true'
                                    ;;
                                "dumpsys window")
                                    echo 'mShowingLockscreen=true'
                                    ;;
                                "dumpsys trust")
                                    echo 'Device locked: true'
                                    ;;
                                "uiautomator dump --compressed "*)
                                    echo 'UI hierarchy dumped'
                                    ;;
                                "appops get "*)
                                    echo 'ACTIVATE_VPN: default'
                                    ;;
                                *) echo ok ;;
                            esac
                            ;;
                        *)
                            echo ok
                            ;;
                    esac
                    """
                ),
                encoding="utf-8",
            )
            fake_adb.chmod(0o755)
            environment = os.environ.copy()
            environment.update(
                {
                    "ADB_BIN": str(fake_adb),
                    "FAKE_ADB_CALLS": str(calls),
                    "DIAGNOSTIC_ADB_TIMEOUT_SECONDS": "2",
                }
            )
            environment = sanitize_fake_android_subprocess_environment(environment)

            result = subprocess.run(
                [
                    str(REPO_ROOT / "scripts/android-vpn-permission-e2e-gate.sh"),
                    "--serial",
                    "physical-serial",
                    "--destructive-test-device",
                    "physical-serial",
                    "--out",
                    str(out),
                    "--expected-abi",
                    "arm64-v8a",
                    "--require-physical",
                    "--skip-build",
                ],
                cwd=REPO_ROOT,
                env=environment,
                text=True,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                timeout=30,
                check=False,
            )

            self.assertEqual(1, result.returncode, result.stdout + result.stderr)
            self.assertIn("Physical device is locked.", result.stderr)
            adb_calls = calls.read_text(encoding="utf-8")
            self.assertNotIn(" install ", f" {adb_calls} ")
            self.assertNotIn("force-stop", adb_calls)
            self.assertNotIn("appops set", adb_calls)
            for evidence in (
                "screenshot-exit.png",
                "uiautomator-exit.xml",
                "logcat-exit.txt",
                "vpn-management-exit.txt",
                "connectivity-exit.txt",
                "window-exit.txt",
                "activity-exit.txt",
                "appops-exit.txt",
                "device-after.txt",
                "cleanup.txt",
            ):
                self.assertTrue((out / evidence).exists(), evidence)
            self.assertIn(
                "cleanup_status=0",
                (out / "cleanup.txt").read_text(encoding="utf-8"),
            )
            self.assertIn(
                "cleanup_stop=skipped_no_device_mutation",
                (out / "cleanup.txt").read_text(encoding="utf-8"),
            )

    def test_already_installed_requires_skip_build_and_reuses_verified_bytes(
        self,
    ) -> None:
        script_path = REPO_ROOT / "scripts/android-vpn-permission-e2e-gate.sh"
        script = script_path.read_text(encoding="utf-8")

        self.assertIn("--already-installed", script)
        self.assertIn("if ((ALREADY_INSTALLED && RUN_BUILD)); then", script)
        already_installed = script.split(
            "elif ((ALREADY_INSTALLED)); then",
            1,
        )[1].split(
            "\nelse\n",
            1,
        )[0]
        self.assertNotIn('"$INSTALL_DEBUG_TEST"', already_installed)
        self.assertIn('python3 "$BUILD_EVIDENCE_TOOL"', already_installed)
        self.assertIn("verify \\", already_installed)
        self.assertIn('"${BUILD_EVIDENCE_ARGS[@]}"', already_installed)
        self.assertIn("build-evidence-before.txt", already_installed)
        installed_verification = script.split(
            'log "Verifying device-installed app/test APK bytes against the exact local artifacts."',
            1,
        )[1].split(
            'log "Clearing durable app/test state and revoking prior VPN consent."',
            1,
        )[0]
        self.assertEqual(2, installed_verification.count('"$INSTALLED_APK_CONTRACT"'))

        rejected = subprocess.run(
            [str(script_path), "--serial", "synthetic-test-device", "--destructive-test-device", "synthetic-test-device", "--already-installed"],
            cwd=REPO_ROOT,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            timeout=10,
            check=False,
        )
        self.assertEqual(2, rejected.returncode)
        self.assertIn("--already-installed requires --skip-build.", rejected.stderr)

    def test_connected_client_retries_read_only_deadlines_inside_host_budget(self) -> None:
        client = (
            REPO_ROOT
            / "ui/flutter/android/app/src/androidTest/kotlin/app/netpilot/android/"
            "ProductionControlV1ConnectedTestClient.kt"
        ).read_text(encoding="utf-8")

        await_terminal = client.split(
            "private fun awaitHostCommandTerminal",
            1,
        )[1].split("private fun queryHostCommand", 1)[0]
        query = client.split("private fun queryHostCommand", 1)[1].split(
            "private fun exchangeValidated",
            1,
        )[0]
        deadline_policy = client.split(
            "private fun StructuredError.retryableHostCommandQueryDeadline",
            1,
        )[1].split("private fun envelope", 1)[0]

        self.assertIn("HOST_COMMAND_TIMEOUT_MS", await_terminal)
        self.assertIn("queryHostCommand(initial.ref, queryBudget)", await_terminal)
        self.assertIn("retryableQueryDeadlines += 1", await_terminal)
        self.assertIn("exchangeValidated(request)", query)
        self.assertIn("retryableHostCommandQueryDeadline()", query)
        self.assertIn("return null", query)
        self.assertIn("retryable", deadline_policy)
        self.assertIn("ERROR_CODE_DEADLINE_EXCEEDED", deadline_policy)
        self.assertIn("ERROR_ORIGIN_TRANSPORT", deadline_policy)

    def test_make_exposes_and_runs_the_gate_after_the_ordinary_contract(self) -> None:
        makefile = (REPO_ROOT / "Makefile").read_text(encoding="utf-8")
        connected = makefile.split("android-connected-test-x64:\n", 1)[1].split(
            "\nandroid-connected-test-api24-arm64:",
            1,
        )[0]
        self.assertLess(
            connected.index("$(MAKE) android-connected-contract"),
            connected.index("android-vpn-permission-e2e-gate.sh"),
        )
        target = makefile.split("android-vpn-permission-e2e-x64:\n", 1)[1].split(
            "\nandroid-vpn-permission-e2e-arm64:",
            1,
        )[0]
        self.assertIn("android-vpn-permission-e2e-gate.sh", target)
        self.assertIn("--expected-abi x86_64", target)
        arm64_target = makefile.split("android-vpn-permission-e2e-arm64:\n", 1)[1].split(
            "\nandroid-live-yaml-smoke-x64:",
            1,
        )[0]
        self.assertIn("$(require-android-reset-scope)", arm64_target)
        self.assertIn("--expected-abi arm64-v8a", arm64_target)
        self.assertIn("--require-physical", arm64_target)

        api24_target = makefile.split("android-connected-test-api24-arm64:\n", 1)[1].split(
            "\nandroid-connected-contract:",
            1,
        )[0]
        self.assertIn("android-vpn-permission-e2e-gate.sh", api24_target)
        self.assertIn("--expected-abi arm64-v8a", api24_target)
        self.assertIn("--require-physical", api24_target)
        self.assertIn("--skip-build", api24_target)
        self.assertIn(
            '$(ANDROID_API24_ARM64_EVIDENCE)/vpn-permission-e2e',
            api24_target,
        )
        installer_sections = api24_target.split("scripts/android-install-debug-test.sh")[1:]
        self.assertEqual(2, len(installer_sections))
        for installer_section in installer_sections:
            self.assertIn(
                '--serial "$$ANDROID_SERIAL"',
                "\n".join(installer_section.splitlines()[:5]),
            )


if __name__ == "__main__":
    unittest.main()
