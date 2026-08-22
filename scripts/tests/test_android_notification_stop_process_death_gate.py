from pathlib import Path
import unittest
import xml.etree.ElementTree as ET


ROOT = Path(__file__).resolve().parents[2]


class AndroidNotificationStopProcessDeathGateStructureTest(unittest.TestCase):
    def test_gate_uses_exact_token_sigkill_and_never_directly_broadcasts_production_stop(self) -> None:
        shell = (ROOT / "scripts/android-notification-stop-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        debug = (
            ROOT
            / "ui/flutter/android/app/src/debug/kotlin/app/netpilot/android/"
            "NotificationStopProcessDeathDebug.kt"
        ).read_text(encoding="utf-8")

        transition = shell.split(
            'log "Seeding Core state and one canonical Stopped tunnel',
            1,
        )[1]
        self.assertNotIn("am force-stop", transition)
        self.assertNotIn("AndroidVpnNotificationStopReceiver", shell)
        self.assertIn("Process.killProcess(oldPID)", debug)
        self.assertIn("PendingIntent.FLAG_NO_CREATE", debug)
        self.assertIn("existing != null && existing == frameworkAction", debug)
        self.assertIn("frameworkAction.send()", debug)
        self.assertLess(debug.index("Process.killProcess(oldPID)"), debug.index("frameworkAction.send()"))
        dispatch = debug.split(
            "class NotificationStopProcessDeathDispatchReceiver : BroadcastReceiver() {", 1
        )[1]
        self.assertIn("val activityManagerExit = waitForActivityManagerExit(", dispatch)
        self.assertIn("getHistoricalProcessExitReasons(", debug)
        self.assertIn("ApplicationExitInfo.REASON_SIGNALED", debug)
        self.assertIn("candidate.status == OsConstants.SIGKILL", debug)
        self.assertLess(
            dispatch.index("Process.killProcess(oldPID)"),
            dispatch.index("val activityManagerExit = waitForActivityManagerExit("),
        )
        self.assertLess(
            dispatch.index("val activityManagerExit = waitForActivityManagerExit("),
            dispatch.index("frameworkAction.send()"),
        )
        self.assertIn("assert_android_notification_stop_process_death.py", shell)

    def test_debug_manifest_separates_dispatch_and_reopen_from_default_receiver_process(self) -> None:
        android = "{http://schemas.android.com/apk/res/android}"
        root = ET.parse(ROOT / "ui/flutter/android/app/src/debug/AndroidManifest.xml").getroot()
        applications = root.findall("application")
        self.assertEqual(1, len(applications))
        application = applications[0]
        main = ET.parse(ROOT / "ui/flutter/android/app/src/main/AndroidManifest.xml").getroot().find("application")
        self.assertIsNotNone(main)
        self.assertIsNone(application.get(android + "process"))
        self.assertIsNone(main.get(android + "process"))
        # Check each original component, not a package-wide permission count.
        # Unrelated debug components must not weaken or invalidate these owners.
        owners = {
            ".NativeRuntimeProcessDeathProbeReceiver": None,
            ".NativeRuntimeProcessDeathKillReceiver": ":native_runtime_killer",
            ".NotificationStopProcessDeathControlReceiver": None,
            ".NotificationStopProcessDeathDispatchReceiver": ":notification_stop_dispatch",
            ".NotificationStopProcessDeathProbeReceiver": ":notification_stop_probe",
        }
        for name, process in owners.items():
            with self.subTest(component=name):
                nodes = [node for node in application.findall("receiver") if node.get(android + "name") == name]
                self.assertEqual(1, len(nodes))
                node = nodes[0]
                self.assertEqual("true", node.get(android + "exported"))
                self.assertEqual("android.permission.DUMP", node.get(android + "permission"))
                self.assertEqual(process, node.get(android + "process"))
        providers = [node for node in application.findall("provider")
                     if node.get(android + "name") == ".NotificationStopProcessDeathDebugProvider"]
        self.assertEqual(1, len(providers))
        self.assertEqual("false", providers[0].get(android + "exported"))
        self.assertIsNone(providers[0].get(android + "process"))

    def test_both_connected_device_profiles_require_the_destructive_gate(self) -> None:
        makefile = (ROOT / "Makefile").read_text(encoding="utf-8")
        x64 = makefile.split("android-connected-test-x64:\n", 1)[1].split(
            "\nandroid-connected-test-api24-arm64:", 1
        )[0]
        api24 = makefile.split("android-connected-test-api24-arm64:\n", 1)[1].split(
            "\nandroid-connected-contract:", 1
        )[0]
        for target, contract in (
            (x64, "$(MAKE) android-connected-contract"),
            (api24, "$(MAKE) android-connected-contract-api24"),
        ):
            self.assertEqual(1, target.count("android-notification-stop-process-death-gate.sh"))
            self.assertEqual(2, target.count("scripts/android-install-debug-test.sh"))
            self.assertIn("--skip-build", target)
            self.assertIn("--already-reinstalled", target)
            self.assertIn("ANDROID_NOTIFICATION_STOP_PROCESS_DEATH_EVIDENCE", target)
            connected = target.index("connectedDebugAndroidTest")
            contract_index = target.index(contract, connected)
            reinstall = target.rindex("scripts/android-install-debug-test.sh")
            gate = target.index("android-notification-stop-process-death-gate.sh")
            self.assertLess(connected, contract_index)
            self.assertLess(contract_index, reinstall)
            self.assertLess(reinstall, gate)
            self.assertIn("--reuse-built-apks", target[reinstall:gate])
        self.assertLess(
            api24.index("android-notification-stop-process-death-gate.sh"),
            api24.index("device-after.txt"),
        )

    def test_gate_build_path_uses_ordered_main_then_test_installer(self) -> None:
        shell = (ROOT / "scripts/android-notification-stop-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        main = shell.split("pick_device\n", 1)[1]
        installer = main.index('run_logged install-debug-test "$INSTALL_DEBUG_TEST"')
        app_verify = main.index("run_logged verify-installed-debug-apk")
        self.assertLess(installer, app_verify)
        build = main[main.index("if ((RUN_BUILD)); then"):app_verify]
        self.assertIn('--aar-abi "$aar_abi"', build)
        self.assertIn('--target-platform "$flutter_target"', build)
        self.assertIn("install_arguments+=(--split-per-abi)", build)
        self.assertNotIn("installDebug installDebugAndroidTest", shell)

    def test_skip_build_reinstalls_existing_apks_unless_caller_just_did_so(self) -> None:
        shell = (ROOT / "scripts/android-notification-stop-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        self.assertIn("elif ((!APKS_ALREADY_REINSTALLED)); then", shell)
        self.assertIn("--reuse-built-apks", shell)
        self.assertIn('run_logged reinstall-existing-debug-test "$INSTALL_DEBUG_TEST"', shell)
        self.assertIn("--already-reinstalled requires --skip-build", shell)

    def test_destructive_prerequisites_fail_closed_on_oem_clear_or_appop_failure(self) -> None:
        shell = (ROOT / "scripts/android-notification-stop-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        reset = shell.split(
            'log "Resetting app/test packages and granting destructive gate prerequisites"',
            1,
        )[1].split(
            'log "Seeding Core state and one canonical Stopped tunnel',
            1,
        )[0]
        self.assertEqual(2, reset.count('grep -qxF "Success"'))
        self.assertIn("verify the device's USB-debugging security controls", reset)
        self.assertIn('appops set "$PACKAGE_NAME" ACTIVATE_VPN allow', reset)
        self.assertIn('appops get "$PACKAGE_NAME" ACTIVATE_VPN', reset)
        self.assertIn("ACTIVATE_VPN:[[:space:]]*allow", reset)
        self.assertNotIn("|| true", reset)

    def test_exit_cleans_durable_state_and_surfaces_cleanup_failure(self) -> None:
        shell = (ROOT / "scripts/android-notification-stop-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        cleanup = shell.split("cleanup() {", 1)[1].split("on_exit() {", 1)[0]
        self.assertIn('am force-stop "$TEST_PACKAGE_NAME"', cleanup)
        self.assertIn('am force-stop "$PACKAGE_NAME"', cleanup)
        self.assertIn('pm clear "$PACKAGE_NAME"', cleanup)
        self.assertIn('pm clear "$TEST_PACKAGE_NAME"', cleanup)
        self.assertEqual(2, cleanup.count('grep -qxF "Success"'))
        self.assertIn("ACTIVATE_VPN default", cleanup)
        on_exit = shell.split("on_exit() {", 1)[1].split("trap on_exit EXIT", 1)[0]
        self.assertIn("cleanup || cleanup_status=$?", on_exit)
        self.assertIn("status == 0 && cleanup_status != 0", on_exit)
        self.assertIn('exit "$status"', on_exit)

    def test_three_receivers_only_freeze_schedule_and_finish_shared_ingress(self) -> None:
        debug = (
            ROOT
            / "ui/flutter/android/app/src/debug/kotlin/app/netpilot/android/"
            "NotificationStopProcessDeathDebug.kt"
        ).read_text(encoding="utf-8")
        runtime = (
            ROOT
            / "ui/flutter/android/app/src/debug/kotlin/app/netpilot/android/"
            "NotificationStopProcessDeathDebugJobRuntime.kt"
        ).read_text(encoding="utf-8")
        ingress = runtime.split(
            "internal object NotificationStopProcessDeathDebugReceiverIngress {", 1
        )[1].split(
            "/** Completion owned by one JobService callback", 1
        )[0]

        receiver_names = (
            "NotificationStopProcessDeathControlReceiver",
            "NotificationStopProcessDeathDispatchReceiver",
            "NotificationStopProcessDeathProbeReceiver",
        )
        for index, name in enumerate(receiver_names):
            receiver = debug.split(f"class {name} : BroadcastReceiver() {{", 1)[1]
            next_name = receiver_names[index + 1] if index + 1 < len(receiver_names) else None
            if next_name is not None:
                receiver = receiver.split(f"class {next_name} : BroadcastReceiver() {{", 1)[0]
            else:
                receiver = receiver.split(
                    "internal fun executeNotificationStopProcessDeathDebugWork(", 1
                )[0]
            on_receive = receiver.split("internal companion object", 1)[0]
            self.assertIn("NotificationStopProcessDeathDebugReceiverIngress.receive(", on_receive)
            self.assertNotIn("goAsync()", on_receive)
            self.assertNotIn("Thread(", on_receive)

        self.assertIn("val pending = receiver.goAsync()", ingress)
        self.assertIn("val frozenIntent = Intent(intent)", ingress)
        self.assertIn("NotificationStopProcessDeathDebugJobScheduler.schedule(appContext, key)", ingress)
        self.assertIn("completion.applyAndFinish(", ingress)
        self.assertLess(
            ingress.index("NotificationStopProcessDeathDebugJobScheduler.schedule(appContext, key)"),
            ingress.index("completion.applyAndFinish("),
        )
        self.assertNotIn("executeNotificationStopProcessDeathDebugWork(", ingress)
        self.assertNotIn("Thread(", ingress)

    def test_jobservice_owns_heavy_work_and_host_broadcasts_have_hard_deadlines(self) -> None:
        runtime = (
            ROOT
            / "ui/flutter/android/app/src/debug/kotlin/app/netpilot/android/"
            "NotificationStopProcessDeathDebugJobRuntime.kt"
        ).read_text(encoding="utf-8")
        shell = (ROOT / "scripts/android-notification-stop-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        service = runtime.split(
            "abstract class NotificationStopProcessDeathDebugJobService(", 1
        )[1]

        self.assertIn("final override fun onStartJob(params: JobParameters): Boolean", service)
        self.assertIn("NotificationStopProcessDeathDebugProcessRuntime.admit(", service)
        self.assertIn("executeNotificationStopProcessDeathDebugWork(", service)
        self.assertIn("jobFinished(params, false)", runtime)
        self.assertIn("final override fun onStopJob(params: JobParameters): Boolean", service)
        self.assertIn("NotificationStopProcessDeathDebugProcessRuntime.stop(key)", service)
        self.assertNotIn("--receiver-foreground", shell)
        self.assertIn("ARM_BROADCAST_TIMEOUT_SECONDS=90", shell)
        self.assertIn("DISPATCH_BROADCAST_TIMEOUT_SECONDS=90", shell)
        self.assertIn("PROBE_BROADCAST_TIMEOUT_SECONDS=90", shell)
        self.assertIn("EVIDENCE_POLL_TIMEOUT_SECONDS=180", shell)
        self.assertIn("EVIDENCE_ADB_CALL_TIMEOUT_SECONDS=5", shell)
        self.assertNotIn("EVIDENCE_POLL_ATTEMPTS", shell)
        self.assertIn("EVIDENCE_POLL_INTERVAL_SECONDS=0.1", shell)
        self.assertIn("timeout --signal=TERM --kill-after=5s", shell)
        for marker in (
            'bounded_broadcast "$ARM_BROADCAST_TIMEOUT_SECONDS"',
            'bounded_broadcast "$DISPATCH_BROADCAST_TIMEOUT_SECONDS"',
            'bounded_broadcast "$PROBE_BROADCAST_TIMEOUT_SECONDS"',
        ):
            self.assertIn(marker, shell)

        owner = (
            ROOT
            / "ui/flutter/android/app/src/debug/kotlin/app/netpilot/android/"
            "NotificationStopProcessDeathDebugAsyncOwner.kt"
        ).read_text(encoding="utf-8")
        self.assertIn("const val DEFAULT_TIMEOUT_MS = 120_000L", owner)

    def test_broadcast_results_are_only_submission_watchdogs_and_durable_files_decide(self) -> None:
        shell = (ROOT / "scripts/android-notification-stop-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        main = shell.split('scenario_token="$(od ', 1)[1]

        self.assertNotIn("grep -q 'notification_stop_process_death_", main)
        self.assertNotIn("resultData", shell)
        ordered_markers = (
            'bounded_broadcast "$ARM_BROADCAST_TIMEOUT_SECONDS"',
            '"arm-seed" "$SEED_DEVICE_PATH" "$OUT_DIR/seed.json" "seed"',
            'bounded_broadcast "$DISPATCH_BROADCAST_TIMEOUT_SECONDS"',
            '"dispatch" "$DISPATCH_DEVICE_PATH" "$OUT_DIR/dispatch.json" "dispatch"',
            '"cold-receiver" "$RECEIVER_DEVICE_PATH" "$OUT_DIR/receiver.json" "receiver"',
            'bounded_broadcast "$PROBE_BROADCAST_TIMEOUT_SECONDS"',
            '"fresh-reopen" "$REOPEN_DEVICE_PATH" "$OUT_DIR/reopen.json" "reopen"',
            "run_logged verify-process-death-contract",
        )
        indexes = [main.index(marker) for marker in ordered_markers]
        self.assertEqual(sorted(indexes), indexes)
        self.assertIn(
            "Submitting exact receiver SIGKILL and fresh SQLite reopen from the third process",
            shell,
        )

    def test_token_poller_is_failure_first_and_requires_stage_completion_sentinels(self) -> None:
        shell = (ROOT / "scripts/android-notification-stop-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        poller = shell.split("wait_for_token_evidence() {", 1)[1].split(
            "\njson_positive_integer() {", 1
        )[0]
        matcher = shell.split("evidence_matches_token_and_completion() {", 1)[1].split(
            "\nfailure_matches_token() {", 1
        )[0]

        self.assertLess(
            poller.index('fail_if_current_token_failure "$stage" "$scenario_token"'),
            poller.index('pull_pending_private_json "$device_path" "$temporary"'),
        )
        self.assertGreaterEqual(
            poller.count('fail_if_current_token_failure "$stage" "$scenario_token"'),
            2,
        )
        self.assertIn('value.get("scenario_token") != sys.argv[2]', matcher)
        self.assertIn('value.get("schema_version") != 4', matcher)
        self.assertIn('value.get("scenario") != "notification_stop_process_death"', matcher)
        for sentinel in (
            'value.get("action_found_with_no_create") is True',
            '== "android-host-start-session-v1"',
            'get("operation") == "StartTunnel"',
            'get("state") == "Succeeded"',
            'get("phase") == "Stable"',
            'value.get("one_shot_consumed") is True',
            'value.get("activity_manager_exit_source")',
            'value.get("activity_manager_exit_observed_elapsed_ms")',
            '<= value["send_requested_elapsed_ms"]',
            '"OwnershipLossStopWonRace"',
            'value.get("receiver_process_confirmed_dead") is True',
        ):
            self.assertIn(sentinel, matcher)
        self.assertIn("2|3)", poller)
        self.assertIn('mv -f -- "$temporary" "$destination"', poller)
        self.assertIn('pull_pending_private_json "$TASK_DEVICE_PATH" "$task_temporary"', poller)
        self.assertIn('"$task_temporary" "$temporary" "$scenario_token" "$task_operation"', poller)
        task_matcher = shell.split("task_matches_token_operation_and_outcome() {", 1)[1].split(
            "\npull_pending_private_json() {", 1
        )[0]
        self.assertIn('task.get("kind") != "Success"', task_matcher)
        self.assertIn('task.get("operation") != sys.argv[4]', task_matcher)
        self.assertIn('outcome.get(field) != value', task_matcher)

    def test_token_poller_uses_one_wall_clock_deadline_and_bounds_every_adb_read(self) -> None:
        shell = (ROOT / "scripts/android-notification-stop-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        poller = shell.split("wait_for_token_evidence() {", 1)[1].split(
            "\njson_positive_integer() {", 1
        )[0]
        reader = shell.split("pull_pending_private_json() {", 1)[1].split(
            "\nfail_if_current_token_failure() {", 1
        )[0]
        bounded_adb = shell.split("bounded_evidence_adb_exec_out() {", 1)[1].split(
            "\nbounded_broadcast() {", 1
        )[0]

        self.assertIn(
            "local deadline_seconds=$((SECONDS + EVIDENCE_POLL_TIMEOUT_SECONDS))",
            poller,
        )
        self.assertIn("while ((SECONDS < deadline_seconds)); do", poller)
        self.assertNotIn("EVIDENCE_POLL_ATTEMPTS", poller)
        self.assertIn('local deadline_seconds="$3"', reader)
        self.assertIn("bounded_evidence_adb_exec_out", reader)
        self.assertNotIn("adb_exec_out run-as", reader)
        self.assertIn("local remaining_seconds=$((deadline_seconds - SECONDS))", bounded_adb)
        self.assertIn('if ((timeout_seconds > remaining_seconds)); then', bounded_adb)
        self.assertIn('timeout_seconds="$remaining_seconds"', bounded_adb)
        self.assertIn('timeout --signal=TERM --kill-after=', bounded_adb)
        self.assertEqual(4, poller.count('"$deadline_seconds"'))

    def test_private_json_pulls_validate_before_atomic_publish_and_collection_is_non_destructive(
        self,
    ) -> None:
        shell = (ROOT / "scripts/android-notification-stop-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        reader = shell.split("read_private_json() {", 1)[1].split(
            "\ncopy_private_if_present() {", 1
        )[0]
        collector = shell.split("collect_device_state() {", 1)[1].split("\ncleanup() {", 1)[0]

        self.assertIn('local temporary="${destination}.pull.$$"', reader)
        self.assertLess(reader.index("python3 -m json.tool"), reader.index('mv -f -- "$temporary"'))
        for artifact in ("bootstrap", "seed", "dispatch", "receiver", "reopen"):
            self.assertNotIn(f'"$OUT_DIR/{artifact}.json"', collector)
            self.assertIn(f'"$OUT_DIR/device-current-{artifact}.json"', collector)
        self.assertIn('"$OUT_DIR/device-current-failure.json"', collector)
        self.assertIn('"$OUT_DIR/device-current-task.json"', collector)

    def test_verifier_requires_post_send_cold_init_and_fresh_durable_stop_reopen(self) -> None:
        verifier = (
            ROOT / "scripts/assert_android_notification_stop_process_death.py"
        ).read_text(encoding="utf-8")
        for marker in (
            'terminal_kind == "OwnershipLossStopWonRace"',
            '"TUNNEL_STOP_REASON_RECOVERY"',
            'command.get("operation"), "StopTunnel"',
            "<= activity_manager_exit_observed",
            'activity_manager_exit_source == "historical_exit_info"',
            'initialized < send_requested',
            'receiver_process_confirmed_dead',
            'reopen_command.get("phase"), "Settled"',
            'reopen_command.get("state"), "Committed"',
            'reopen.get("tunnel_phase"), "Stopped"',
            'reopen_command.get(field), receiver_command.get(field)',
        ):
            self.assertIn(marker, verifier)

    def test_arm_requires_exact_stable_start_provenance_before_publication(self) -> None:
        debug = (
            ROOT
            / "ui/flutter/android/app/src/debug/kotlin/app/netpilot/android/"
            "NotificationStopProcessDeathDebug.kt"
        ).read_text(encoding="utf-8")
        provenance = (
            ROOT
            / "ui/flutter/android/app/src/debug/kotlin/app/netpilot/android/"
            "NotificationStopProcessDeathArmStartProvenance.kt"
        ).read_text(encoding="utf-8")
        verifier = (
            ROOT / "scripts/assert_android_notification_stop_process_death.py"
        ).read_text(encoding="utf-8")

        arm = debug.split("private fun arm(", 1)[1].split(
            "class NotificationStopProcessDeathDispatchReceiver", 1
        )[0]
        self.assertLess(arm.index("awaitStable("), arm.index("publishDurable(request)"))
        self.assertLess(arm.index("publishDurable(request)"), arm.index('.put("arm_start",'))
        for marker in (
            "AndroidHostCommandOperation.StartTunnel",
            "AndroidHostCommandEffectKind.PrepareStartArtifact",
            "AndroidHostCommandEffectKind.StartNativeTunnel",
            "AndroidHostCommandEffectState.Succeeded",
            "AndroidTunnelArtifactLifecyclePhase.Stable",
            "successor.updatedUnixMs > predecessor.updatedUnixMs",
            "startDesiredCursor(",
            "history.size == 2",
        ):
            self.assertIn(marker, provenance)
        for marker in (
            'START_CURSOR_DOMAIN = "android-host-start-session-v1"',
            'f"{START_CURSOR_DOMAIN}\\0{logical_id}"',
            '"StartTunnel"',
            '"PrepareStartArtifact"',
            '"StartNativeTunnel"',
            '"Succeeded"',
            '"Stable"',
            "did not strictly advance across start",
        ):
            self.assertIn(marker, verifier)


if __name__ == "__main__":
    unittest.main()
