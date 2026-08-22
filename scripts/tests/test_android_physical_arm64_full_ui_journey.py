import hashlib
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import textwrap
import unittest

from scripts.tests.test_assert_android_full_ui_journey_evidence import (
    render as render_evidence_bundles,
)
from scripts.tests.test_assert_android_full_ui_journey_evidence import (
    valid_bundles as valid_evidence_bundles,
)
from scripts.tests.fake_android_subprocess import (
    sanitize_fake_android_subprocess_environment,
)


ROOT = Path(__file__).resolve().parents[2]
GATE = ROOT / "scripts/android-physical-arm64-full-ui-journey.sh"

STAGES = (
    "system_picker_import_cancelled_zero_profiles",
    "system_picker_import_confirmed_one_profile",
    "flutter_op126_preview_visible_zero_mutation",
    "vpn_consent_cancelled_start_retryable",
    "vpn_consent_waiting_flutter_cancel_available",
    "flutter_pending_start_cancelled_stopped",
    "first_start_consent_granted_running",
    "first_running_quick_settings_guide_acknowledged",
    "cycle_1_browser_baidu_page_render_success",
    "cycle_1_browser_baidu_exact_observation",
    "cycle_1_browser_google_page_render_success",
    "cycle_1_browser_google_exact_observation",
    "cycle_1_flutter_diagnostics_domains_visible",
    "cycle_1_flutter_stop_settled",
    "cycle_2_flutter_start_new_session",
    "cycle_2_browser_baidu_page_render_success",
    "cycle_2_browser_baidu_exact_observation",
    "cycle_2_browser_google_page_render_success",
    "cycle_2_browser_google_exact_observation",
    "cycle_2_flutter_diagnostics_domains_visible",
    "final_flutter_stop_settled",
    "system_picker_diagnostics_export_verified",
)


class AndroidPhysicalArm64FullUiJourneyGateTest(unittest.TestCase):
    def _write_executable(self, path: Path, source: str) -> None:
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(textwrap.dedent(source).lstrip(), encoding="utf-8")
        path.chmod(0o755)

    def _fake_gate(
        self,
        *,
        omit_stage: str = "",
        browser_domain_override: str = "",
        source_contract_failure: bool = False,
        make_failure: bool = False,
        installer_failure: bool = False,
        cleanup_failure: bool = False,
        cleanup_evidence_mode: str = "valid",
        uninstall_failure: bool = False,
        screenshot_mode: str = "valid",
        display_id_mode: str = "valid",
        hierarchy_mode: str = "valid",
        private_yaml_source_mismatch: bool = False,
        private_yaml_fixture_drift_after_binding: bool = False,
        private_yaml_device_drift_after_binding: bool = False,
        ui_readiness_failure_phase: str = "",
        pass_marker_mode: str = "status",
    ) -> tuple[subprocess.CompletedProcess[str], str, Path]:
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        repo = Path(temporary.name)
        scripts = repo / "scripts"
        fake_bin = repo / "fake-bin"
        scripts.mkdir()
        fake_bin.mkdir()
        gate = scripts / GATE.name
        gate.write_text(GATE.read_text(encoding="utf-8"), encoding="utf-8")
        gate.chmod(0o755)
        shutil.copy2(
            ROOT / "scripts/redact_android_runtime_log.py",
            scripts / "redact_android_runtime_log.py",
        )
        (scripts / "env.sh").write_text("", encoding="utf-8")

        fixture = repo / ".private/clash-meta-android.yaml"
        aar = repo / "ui/flutter/android/app/libs/netpilot-standard-arm64-v8a.aar"
        app = repo / "ui/flutter/build/app/outputs/apk/debug/app-arm64-v8a-debug.apk"
        test = (
            repo
            / "ui/flutter/build/app/outputs/apk/androidTest/debug/"
            "app-debug-androidTest.apk"
        )
        evidence = (
            repo
            / "ui/flutter/build/app/outputs/apk/"
            "netpilot-standard-arm64-v8a-debug-build.evidence"
        )
        for path, body in (
            (fixture, "proxies: []\nrules: []\n"),
            (aar, "fake-aar\n"),
            (app, "fake-app\n"),
            (test, "fake-test\n"),
            (
                evidence,
                "\n".join(
                    (
                        f"source_sha256={'1' * 64}",
                        f"aar_sha256={'2' * 64}",
                        f"app_apk_sha256={'3' * 64}",
                        f"test_apk_sha256={'4' * 64}",
                    )
                )
                + "\n",
            ),
        ):
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(body, encoding="utf-8")

        calls = repo / "calls.txt"
        instrumentation_fixture = repo / "fake-instrumentation.txt"
        evidence_bundles = valid_evidence_bundles()
        if omit_stage:
            evidence_bundles = [
                bundle for bundle in evidence_bundles if bundle[0] != omit_stage
            ]
        if browser_domain_override:
            for stage, values in evidence_bundles:
                if not stage.endswith("_page_render_success"):
                    continue
                for index, (key, _) in enumerate(values):
                    if key == "browser_domain":
                        values[index] = (key, browser_domain_override)
                        break
        self.assertIn(
            pass_marker_mode,
            {"status", "bare", "missing", "duplicate"},
        )
        if pass_marker_mode in {"bare", "missing"}:
            for stage, values in evidence_bundles:
                if stage == "system_picker_diagnostics_export_verified":
                    values[:] = [
                        (key, value) for key, value in values if key != "journey"
                    ]
                    break
        elif pass_marker_mode == "duplicate":
            evidence_bundles[0][1].append(("journey", "passed"))
        pass_marker_lines = {
            "status": "",
            "bare": "netpilot_full_physical_ui_journey=passed\n",
            "missing": "",
            "duplicate": "",
        }
        instrumentation_fixture.write_text(
            render_evidence_bundles(evidence_bundles).replace(
                "OK (1 test)",
                f"{pass_marker_lines[pass_marker_mode]}OK (1 test)",
                1,
            ),
            encoding="utf-8",
        )
        self._write_executable(
            scripts / "android-install-debug-test.sh",
            """
            #!/usr/bin/env bash
            set -euo pipefail
            printf 'installer:%s\n' "$*" >>"$CALL_LOG"
            if [[ "${FAKE_INSTALLER_FAILURE:-0}" == "1" ]]; then
                exit 9
            fi
            """,
        )
        self._write_executable(
            scripts / "assert_android_device_contract.sh",
            """
            #!/usr/bin/env bash
            set -euo pipefail
            printf 'device-contract:%s\n' "$*" >>"$CALL_LOG"
            out=""
            same=""
            while (($#)); do
                case "$1" in
                    --out) out="$2"; shift 2 ;;
                    --same-as) same="$2"; shift 2 ;;
                    *) shift ;;
                esac
            done
            body=$'android_device_contract=passed\nandroid_device_serial=physical-serial\nandroid_device_api=36\nandroid_device_primary_abi=arm64-v8a\nandroid_device_build_fingerprint=vendor/device/build:user/release\nandroid_device_boot_id=11111111-2222-3333-4444-555555555555\nandroid_device_kind=physical\nandroid_device_hardware=physical\nandroid_device_product=device\nandroid_device_manufacturer=OPPO\nandroid_device_model=model'
            if [[ -n "$same" ]]; then
                [[ "$(cat "$same")" == "$body" ]]
            fi
            mkdir -p "$(dirname "$out")"
            printf '%s\n' "$body" >"$out"
            printf '%s\n' "$body"
            """,
        )
        self._write_executable(
            scripts / "assert_android_installed_apk_contract.sh",
            """
            #!/usr/bin/env bash
            set -euo pipefail
            printf 'installed-contract:%s\n' "$*" >>"$CALL_LOG"
            out=""
            while (($#)); do
                if [[ "$1" == "--out" ]]; then out="$2"; shift 2; else shift; fi
            done
            mkdir -p "$(dirname "$out")"
            printf 'installed_apk_contract=passed\n' >"$out"
            """,
        )
        python_passthrough = """
            from pathlib import Path
            import os
            import sys
            with Path(os.environ["CALL_LOG"]).open("a", encoding="utf-8") as handle:
                handle.write(f"{Path(sys.argv[0]).name}:{' '.join(sys.argv[1:])}\\n")
            if (
                Path(sys.argv[0]).name
                == "assert_android_full_ui_journey_source_contract.py"
                and os.environ.get("FAKE_SOURCE_CONTRACT_FAILURE") == "1"
            ):
                raise SystemExit(12)
            if (
                Path(sys.argv[0]).name
                == "assert_android_device_ui_ready.py"
                and os.environ.get("FAKE_UI_READINESS_FAILURE_PHASE")
                and "--out" in sys.argv
                and Path(sys.argv[sys.argv.index("--out") + 1]).name
                == "device-ui-readiness-"
                + os.environ["FAKE_UI_READINESS_FAILURE_PHASE"]
                + ".txt"
            ):
                raise SystemExit(18)
            if "--out" in sys.argv:
                out = Path(sys.argv[sys.argv.index("--out") + 1])
                out.parent.mkdir(parents=True, exist_ok=True)
                out.write_text("contract=passed\\n", encoding="utf-8")
            print("contract=passed")
        """
        for name in (
            "android_debug_build_evidence.py",
            "assert_android_device_ui_ready.py",
            "assert_android_live_yaml_test_asset.py",
            "assert_android_full_ui_journey_source_contract.py",
        ):
            (scripts / name).write_text(
                textwrap.dedent(python_passthrough).lstrip(),
                encoding="utf-8",
            )
        shutil.copy2(
            ROOT / "scripts/assert_android_full_ui_journey_evidence.py",
            scripts / "assert_android_full_ui_journey_evidence.py",
        )
        shutil.copy2(
            ROOT / "scripts/assert_android_full_ui_cleanup_evidence.py",
            scripts / "assert_android_full_ui_cleanup_evidence.py",
        )
        shutil.copy2(
            ROOT / "scripts/android_private_yaml_device_source.py",
            scripts / "android_private_yaml_device_source.py",
        )
        (scripts / "assert_android_instrumentation_one_test.py").write_text(
            textwrap.dedent(
                """\
                from pathlib import Path
                import sys

                output = Path(sys.argv[sys.argv.index("--output") + 1]).read_text(
                    encoding="utf-8"
                )
                ordered = [
                    sys.argv[index + 1]
                    for index, value in enumerate(sys.argv)
                    if value == "--ordered-status"
                ]
                cursor = 0
                for expected in ordered:
                    token = f"INSTRUMENTATION_STATUS: {expected}"
                    position = output.find(token, cursor)
                    if position < 0:
                        raise SystemExit(f"missing ordered status: {expected}")
                    cursor = position + len(token)
                if "OK (1 test)" not in output:
                    raise SystemExit("missing one-test result")
                print("android_instrumentation_one_test=passed")
                """
            ),
            encoding="utf-8",
        )
        self._write_executable(
            fake_bin / "make",
            """
            #!/usr/bin/env bash
            set -euo pipefail
            printf 'make:%s\n' "$*" >>"$CALL_LOG"
            if [[ "${FAKE_MAKE_FAILURE:-0}" == "1" ]]; then
                exit 10
            fi
            if [[ "${FAKE_PRIVATE_YAML_FIXTURE_DRIFT:-0}" == "1" ]]; then
                printf 'proxies: [drifted]\nrules: []\n' >"$FAKE_PRIVATE_YAML_FIXTURE"
            fi
            if [[ "${FAKE_PRIVATE_YAML_DEVICE_DRIFT:-0}" == "1" ]]; then
                : >"$FAKE_PRIVATE_YAML_DEVICE_DRIFT_MARKER"
            fi
            """,
        )
        self._write_executable(
            fake_bin / "adb",
            """
            #!/usr/bin/env bash
            set -euo pipefail
            printf 'adb:%s\n' "$*" >>"$CALL_LOG"
            if [[ "${1:-}" == "-s" ]]; then shift 2; fi
            case "${1:-}" in
                exec-out)
                    case "${FAKE_SCREENSHOT_MODE:-valid}" in
                        valid)
                            printf '\\211PNG\\r\\n\\032\\nfake-png'
                            ;;
                        warning_prefix)
                            printf '[Warning] Multiple displays were found.\\n'
                            printf '\\211PNG\\r\\n\\032\\nfake-png'
                            ;;
                        empty)
                            ;;
                        *)
                            exit 13
                            ;;
                    esac
                    ;;
                pull)
                    destination="${3:-}"
                    case "${FAKE_HIERARCHY_MODE:-valid}" in
                        valid)
                            printf '%s\n' \
                                '<hierarchy rotation="1"><node package="app.netpilot.android" text="Diagnostics" content-desc="fixture-secret" /></hierarchy>' \
                                >"$destination"
                            printf '1 file pulled\n'
                            ;;
                        sensitive)
                            printf '%s\n' \
                                '<hierarchy rotation="1"><node package="app.netpilot.android" resource-id="netpilot.config.scroll"><node package="app.netpilot.android" class="android.widget.EditText" text="fixture-secret-that-is-deliberately-longer-than-one-hundred-and-twenty-eight-characters-to-model-a-private-yaml-editor-with-credentials-and-node-material" /></node></hierarchy>' \
                                >"$destination"
                            printf '1 file pulled\n'
                            ;;
                        empty)
                            : >"$destination"
                            ;;
                        malformed)
                            printf '%s\n' '<hierarchy><node' >"$destination"
                            ;;
                        pull_failure)
                            exit 15
                            ;;
                        *)
                            exit 16
                            ;;
                    esac
                    ;;
                logcat)
                    printf 'NetPilot fake redacted log\\n'
                    ;;
                uninstall)
                    if [[ "${FAKE_UNINSTALL_FAILURE:-0}" == "1" ]]; then
                        printf 'Failure [DELETE_FAILED_INTERNAL_ERROR]\\n'
                        exit 8
                    fi
                    printf 'Success\\n'
                    ;;
                shell)
                    shift
                    case "$*" in
                        *"toybox stat -c %s"*"toybox sha256sum"*)
                            printf 'private_yaml_device_bytes=%s\\n' "$FAKE_DEVICE_BYTES"
                            if [[ -f "$FAKE_PRIVATE_YAML_DEVICE_DRIFT_MARKER" ]]; then
                                printf 'private_yaml_device_sha256=%064d\\n' 0
                            else
                                printf 'private_yaml_device_sha256=%s\\n' "$FAKE_DEVICE_SHA256"
                            fi
                            ;;
                        "getprop ro.build.version.sdk")
                            printf '36\\n'
                            ;;
                        "pm clear "*)
                            printf 'Success\\n'
                            ;;
                        "am instrument "*FullPhysicalUiJourneyCleanupInstrumentedTest*)
                            if [[ "${FAKE_CLEANUP_FAILURE:-0}" == "1" ]]; then
                                printf 'cleanup failed\\n'
                                exit 7
                            fi
                            printf 'NETPILOT_FULL_UI_FAILURE_CLEANUP_STOP=passed\\n'
                            printf 'NETPILOT_FULL_UI_CLEANUP_VERIFICATION=passed lifecycle=STOPPED fixture_count=0\\n'
                            case "${FAKE_CLEANUP_EVIDENCE_MODE:-valid}" in
                                valid)
                                    lifecycle=STOPPED
                                    fixture_count=0
                                    attempt_state=completed
                                    ;;
                                missing)
                                    printf 'OK (1 test)\\n'
                                    exit 0
                                    ;;
                                wrong_lifecycle)
                                    lifecycle=RUNNING
                                    fixture_count=0
                                    attempt_state=completed
                                    ;;
                                wrong_fixture)
                                    lifecycle=STOPPED
                                    fixture_count=1
                                    attempt_state=completed
                                    ;;
                                not_attempted)
                                    lifecycle=STOPPED
                                    fixture_count=0
                                    attempt_state=not_attempted
                                    ;;
                                *)
                                    exit 11
                                    ;;
                            esac
                            printf 'INSTRUMENTATION_STATUS: netpilot_full_ui_cleanup_verification=passed\\n'
                            printf 'INSTRUMENTATION_STATUS: netpilot_full_ui_cleanup_lifecycle=%s\\n' "$lifecycle"
                            printf 'INSTRUMENTATION_STATUS: netpilot_full_ui_cleanup_fixture_count=%s\\n' "$fixture_count"
                            printf 'INSTRUMENTATION_STATUS: netpilot_full_ui_cleanup_export_count=0\\n'
                            printf 'INSTRUMENTATION_STATUS: netpilot_full_ui_cleanup_export_obligation_count=0\\n'
                            printf 'INSTRUMENTATION_STATUS: netpilot_full_ui_cleanup_export_obligation_before=0\\n'
                            printf 'INSTRUMENTATION_STATUS: netpilot_full_ui_cleanup_export_attempt_state_before=%s\\n' "$attempt_state"
                            printf 'INSTRUMENTATION_STATUS: netpilot_full_ui_cleanup_export_attempt_state_after=%s\\n' "$attempt_state"
                            printf 'INSTRUMENTATION_STATUS: netpilot_full_ui_cleanup_export_binding_state=none\\n'
                            printf 'INSTRUMENTATION_STATUS: netpilot_full_ui_cleanup_export_media_delta_count=0\\n'
                            printf 'INSTRUMENTATION_STATUS: netpilot_full_ui_cleanup_export_media_verified_count=0\\n'
                            printf 'INSTRUMENTATION_STATUS: netpilot_full_ui_cleanup_export_media_deleted_count=0\\n'
                            printf 'INSTRUMENTATION_STATUS: netpilot_full_ui_cleanup_export_media_already_absent_count=0\\n'
                            printf 'INSTRUMENTATION_STATUS: netpilot_full_ui_cleanup_callback_to_media_uri_match=not_required\\n'
                            printf 'INSTRUMENTATION_STATUS: netpilot_full_ui_cleanup_callback_uri_unavailable_after_delete=not_required\\n'
                            printf 'INSTRUMENTATION_STATUS: netpilot_full_ui_cleanup_preexisting_document_deleted_count=0\\n'
                            printf 'INSTRUMENTATION_STATUS: netpilot_full_ui_cleanup_deleted_document_count=0\\n'
                            printf 'INSTRUMENTATION_STATUS_CODE: 2\\n'
                            printf 'INSTRUMENTATION_STATUS_CODE: 0\\n'
                            printf 'OK (1 test)\\n'
                            ;;
                        "am instrument "*)
                            cat "$FAKE_INSTRUMENTATION_OUTPUT"
                            ;;
                        "dumpsys SurfaceFlinger --display-id")
                            case "${FAKE_DISPLAY_ID_MODE:-valid}" in
                                valid)
                                    printf 'Display 4630946317637160339 (HWC display 0): port=147\\n'
                                    printf 'Display 4630946165954792596 (HWC display 3): port=148\\n'
                                    ;;
                                ambiguous)
                                    printf 'Display 4630946317637160339 (HWC display 0): port=147\\n'
                                    printf 'Display 4630946165954792596 (HWC display 0): port=148\\n'
                                    ;;
                                missing_primary)
                                    printf 'Display 4630946165954792596 (HWC display 3): port=148\\n'
                                    ;;
                                *)
                                    exit 14
                                    ;;
                            esac
                            ;;
                        "uiautomator dump /data/local/tmp/netpilot-full-ui-failure-window-"*".xml")
                            if [[ "${FAKE_HIERARCHY_MODE:-valid}" == "dump_failure" ]]; then
                                exit 17
                            fi
                            printf 'UI hierarchy dumped to a unique temporary path\n'
                            ;;
                        *)
                            printf 'ok\\n'
                            ;;
                    esac
                    ;;
            esac
            """,
        )

        out = repo / "evidence"
        fixture_body = fixture.read_bytes()
        fixture_sha256 = hashlib.sha256(fixture_body).hexdigest()
        environment = os.environ.copy()
        environment.update(
            {
                "PATH": f"{fake_bin}:{environment['PATH']}",
                "ADB_BIN": str(fake_bin / "adb"),
                "CALL_LOG": str(calls),
                "FAKE_INSTRUMENTATION_OUTPUT": str(instrumentation_fixture),
                "FAKE_SOURCE_CONTRACT_FAILURE": (
                    "1" if source_contract_failure else "0"
                ),
                "FAKE_MAKE_FAILURE": "1" if make_failure else "0",
                "FAKE_PRIVATE_YAML_FIXTURE_DRIFT": (
                    "1" if private_yaml_fixture_drift_after_binding else "0"
                ),
                "FAKE_PRIVATE_YAML_FIXTURE": str(fixture),
                "FAKE_PRIVATE_YAML_DEVICE_DRIFT": (
                    "1" if private_yaml_device_drift_after_binding else "0"
                ),
                "FAKE_PRIVATE_YAML_DEVICE_DRIFT_MARKER": str(
                    repo / "private-yaml-device-drift.marker"
                ),
                "FAKE_UI_READINESS_FAILURE_PHASE": ui_readiness_failure_phase,
                "FAKE_INSTALLER_FAILURE": "1" if installer_failure else "0",
                "FAKE_CLEANUP_FAILURE": "1" if cleanup_failure else "0",
                "FAKE_CLEANUP_EVIDENCE_MODE": cleanup_evidence_mode,
                "FAKE_UNINSTALL_FAILURE": "1" if uninstall_failure else "0",
                "FAKE_SCREENSHOT_MODE": screenshot_mode,
                "FAKE_DISPLAY_ID_MODE": display_id_mode,
                "FAKE_HIERARCHY_MODE": hierarchy_mode,
                "FAKE_DEVICE_BYTES": str(len(fixture_body)),
                "FAKE_DEVICE_SHA256": (
                    "0" * 64 if private_yaml_source_mismatch else fixture_sha256
                ),
                "INSTRUMENTATION_TIMEOUT_SECONDS": "20",
                "DIAGNOSTIC_ADB_TIMEOUT_SECONDS": "2",
            }
        )
        environment = sanitize_fake_android_subprocess_environment(environment)
        completed = subprocess.run(
            [
                "bash",
                str(gate),
                "--serial",
                "physical-serial",
                "--private-yaml-device-path",
                "/sdcard/Documents/clash/clash-meta-android.yaml",
                "--out",
                str(out),
                "--acknowledge-app-data-clear",
            ],
            cwd=repo,
            env=environment,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            timeout=30,
            check=False,
        )
        call_text = calls.read_text(encoding="utf-8") if calls.exists() else ""
        return completed, call_text, out

    def test_gate_requires_explicit_clear_acknowledgement(self) -> None:
        completed = subprocess.run(
            ["bash", str(GATE), "--serial", "physical-serial"],
            cwd=ROOT,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
        )

        self.assertEqual(2, completed.returncode)
        self.assertIn("--acknowledge-app-data-clear is required", completed.stderr)
        self.assertIn("destroys all saved NetPilot profiles", completed.stderr)

    def test_gate_rejects_symbolic_evidence_directory_before_device_access(
        self,
    ) -> None:
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            target = root / "target"
            target.mkdir()
            output = root / "evidence-link"
            output.symlink_to(target, target_is_directory=True)
            completed = subprocess.run(
                [
                    "bash",
                    str(GATE),
                    "--serial",
                    "physical-serial",
                    "--private-yaml-device-path",
                    "/sdcard/Documents/clash/clash-meta-android.yaml",
                    "--out",
                    str(output),
                    "--acknowledge-app-data-clear",
                ],
                cwd=ROOT,
                text=True,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                check=False,
            )

        self.assertEqual(2, completed.returncode)
        self.assertIn("must not be a symbolic link", completed.stderr)

    def test_source_has_one_install_one_clear_and_no_shell_network_probe(self) -> None:
        source = GATE.read_text(encoding="utf-8")
        self.assertIn("--reference-api29", source)
        self.assertIn("--already-reinstalled", source)
        self.assertIn("caller_ordered_reinstall", source)
        self.assertEqual(2, source.count("--confirm-device-install-ui"))
        self.assertIn('[[ "$DEVICE_API" != "29" ]]', source)
        self.assertIn("reference_api29", source)
        self.assertIn("api35_plus", source)
        self.assertIn("DEVICE_API < 35", source)
        self.assertIn('REFERENCE_API29_ARGUMENT="netpilotFullPhysicalUiReferenceApi29"', source)
        self.assertIn("prepare_reference_api29_picker_source", source)
        self.assertIn("android.intent.action.MEDIA_SCANNER_SCAN_FILE", source)
        self.assertIn(
            "reference_api29_media_publish_mode=existing_exact_row",
            source,
        )
        self.assertIn(
            'timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s"',
            source,
        )
        self.assertIn("mime_type=text/plain", source)
        self.assertIn("am force-stop com.google.android.documentsui", source)
        self.assertEqual(1, source.count('adb_shell pm clear "$PACKAGE_NAME"'))
        self.assertEqual(1, source.count('adb_shell pm clear "$TEST_PACKAGE_NAME"'))
        self.assertIn("same_app_state_between_steps=true", source)
        self.assertIn("browser_acceptance_source=android_action_view_ui", source)
        self.assertIn(
            "browser_page_render_proof=accessibility_site_feature_allowlist",
            source,
        )
        self.assertIn("assert_android_full_ui_journey_evidence.py", source)
        self.assertIn("assert_android_full_ui_cleanup_evidence.py", source)
        self.assertIn("--input \"$OUT_DIR/instrumentation.txt\"", source)
        self.assertIn("shell_l4_probe_used=false", source)
        self.assertIn("failure_cleanup_strategy=", source)
        self.assertIn('am force-stop "$TEST_PACKAGE_NAME"', source)
        self.assertIn('am force-stop "$PACKAGE_NAME"', source)
        self.assertIn("FullPhysicalFlutterUiJourneyInstrumentedTest", source)
        self.assertIn("FullPhysicalUiJourneyCleanupInstrumentedTest", source)
        self.assertIn('"$PRIVATE_YAML_SOURCE_TOOL"', source)
        source_contract = source.index('python3 "$SOURCE_CONTRACT"')
        device_contract = source.index(
            '"$DEVICE_CONTRACT" \\\n',
            source_contract,
        )
        ui_readiness = source.index(
            "assert_device_ui_ready before-build",
            device_contract,
        )
        source_binding = source.index(
            'python3 "$PRIVATE_YAML_SOURCE_TOOL"',
            ui_readiness,
        )
        build_branch = source.index("if ((RUN_BUILD)); then")
        after_build_binding = source.index(
            "private-yaml-device-after-aar-before-install.txt",
            build_branch,
        )
        before_install = source.index(
            "assert_device_ui_ready before-install",
            after_build_binding,
        )
        mutation = source.index("DEVICE_MUTATION_STARTED=1", before_install)
        before_pm_clear = source.index(
            "assert_device_ui_ready before-pm-clear",
            mutation,
        )
        pm_clear = source.index(
            'adb_shell pm clear "$PACKAGE_NAME"',
            before_pm_clear,
        )
        before_instrumentation = source.index(
            "assert_device_ui_ready before-instrumentation",
            pm_clear,
        )
        instrumentation = source.index(
            '"$ADB_BIN" -s "$ADB_SERIAL" shell am instrument -w -r',
            before_instrumentation,
        )
        self.assertEqual(
            [
                source_contract,
                device_contract,
                ui_readiness,
                source_binding,
                build_branch,
            ],
            sorted(
                [
                    source_contract,
                    device_contract,
                    ui_readiness,
                    source_binding,
                    build_branch,
                ]
            ),
        )
        self.assertIn(
            '--out "$OUT_DIR/device-ui-readiness-${phase}.txt"',
            source,
        )
        self.assertLess(source_binding, build_branch)
        self.assertLess(build_branch, after_build_binding)
        self.assertLess(after_build_binding, before_install)
        self.assertLess(before_install, mutation)
        self.assertLess(after_build_binding, mutation)
        self.assertLess(source_binding, mutation)
        self.assertLess(mutation, before_pm_clear)
        self.assertLess(before_pm_clear, pm_clear)
        self.assertLess(pm_clear, before_instrumentation)
        self.assertLess(before_instrumentation, instrumentation)
        self.assertEqual(
            2,
            source.count("assert_device_ui_ready before-install"),
        )
        self.assertIn("--verify-local-evidence", source)
        self.assertIn("--verify-device-evidence", source)
        self.assertIn(
            '--private-yaml-source-evidence "$PRIVATE_YAML_SOURCE_EVIDENCE"',
            source,
        )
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
        self.assertIn('cat "$PRIVATE_YAML_SOURCE_EVIDENCE"', source)
        self.assertIn(
            'cmp -s "$FROZEN_CANONICAL_BUILD_EVIDENCE" "$BUILD_EVIDENCE"',
            source,
        )
        for forbidden in (
            "curl ",
            "wget ",
            "openssl s_client",
            "ping ",
            "nslookup ",
            "dig ",
        ):
            self.assertNotIn(forbidden, source)

    def test_fake_gate_publishes_same_apk_session_artifact_and_ui_evidence(self) -> None:
        completed, calls, out = self._fake_gate()

        self.assertEqual(
            0,
            completed.returncode,
            f"stdout:\n{completed.stdout}\nstderr:\n{completed.stderr}",
        )
        summary = (out / "summary.txt").read_text(encoding="utf-8")
        structured_evidence = (
            out / "full-ui-evidence-contract.txt"
        ).read_text(encoding="utf-8")
        self.assertIn("android_physical_arm64_full_ui_journey=passed", summary)
        self.assertIn("same_app_state_between_steps=true", summary)
        self.assertIn("browser_acceptance_source=android_action_view_ui", summary)
        self.assertIn(
            "browser_page_render_proof=accessibility_site_feature_allowlist",
            summary,
        )
        self.assertIn(
            "android_physical_arm64_full_ui_journey_browser_page_render_evidence_count=4",
            summary,
        )
        self.assertIn(
            "android_physical_arm64_full_ui_journey_positive_download_observation_count=4",
            summary,
        )
        self.assertIn(
            "android_physical_arm64_full_ui_journey_artifact_evidence_count=13",
            summary,
        )
        self.assertIn(
            "android_physical_arm64_full_ui_journey_session_evidence_count=19",
            summary,
        )
        self.assertIn("structured_evidence_contract=passed", summary)
        self.assertIn(
            "diagnostics_export_evidence_level=full_connection_evidence",
            structured_evidence,
        )
        self.assertIn("final_stopped_evidence=passed", summary)
        self.assertIn("test_package_uninstall=passed", summary)
        self.assertIn("shell_l4_probe_used=false", summary)
        self.assertIn(f"android_physical_arm64_full_ui_journey_stage_count={len(STAGES)}", summary)
        self.assertEqual(2, calls.count("shell pm clear "))
        self.assertEqual(1, calls.count("installer:"))
        self.assertEqual(1, calls.count("make:"))
        self.assertEqual(1, calls.count("FullPhysicalUiJourneyCleanupInstrumentedTest"))
        for phase in (
            "before-build",
            "before-install",
            "before-pm-clear",
            "before-instrumentation",
        ):
            self.assertTrue(
                (out / f"device-ui-readiness-{phase}.txt").is_file(),
                phase,
            )
        self.assertTrue((out / "frozen-build-evidence.txt").is_file())
        frozen = (out / "frozen-build-evidence.txt").read_text(encoding="utf-8")
        self.assertIn(
            "private_yaml_device_path="
            "/sdcard/Documents/clash/clash-meta-android.yaml\n",
            frozen,
        )
        self.assertIn("private_yaml_device_bytes=22\n", frozen)
        self.assertIn("private_yaml_device_sha256=", frozen)
        self.assertIn("private_yaml_source_chain_match=true\n", frozen)
        source_evidence = (out / "private-yaml-device-source.txt").read_text(
            encoding="utf-8"
        )
        self.assertIn("private_yaml_device_bytes=22\n", source_evidence)
        run_marker = (out / "run-marker.txt").read_text(encoding="utf-8")
        self.assertIn("private_yaml_device_sha256=", run_marker)
        self.assertIn("private_yaml_source_chain_match=true\n", run_marker)
        self.assertIn(
            "android_physical_arm64_full_ui_journey_private_yaml_device_path="
            "/sdcard/Documents/clash/clash-meta-android.yaml\n",
            summary,
        )
        self.assertIn(
            "android_physical_arm64_full_ui_journey_private_yaml_source_chain_match=true\n",
            summary,
        )
        self.assertIn(
            "android_physical_arm64_full_ui_journey_private_yaml_device_bytes=22\n",
            summary,
        )
        self.assertIn(
            "android_physical_arm64_full_ui_journey_private_yaml_device_sha256=",
            summary,
        )
        self.assertTrue((out / "stage-evidence.txt").is_file())
        self.assertTrue((out / "full-ui-evidence-contract.txt").is_file())
        self.assertTrue(
            (out / "screenshot-exit.png")
            .read_bytes()
            .startswith(b"\x89PNG\r\n\x1a\n")
        )
        screenshot_contract = (out / "screenshot-exit-contract.txt").read_text(
            encoding="utf-8"
        )
        self.assertIn("screenshot_exit_png_contract=passed", screenshot_contract)
        self.assertIn(
            "screenshot_exit_display_id=4630946317637160339",
            screenshot_contract,
        )
        self.assertIn(
            "exec-out screencap -d 4630946317637160339 -p",
            calls,
        )
        self.assertIn("toybox stat -c %s", calls)
        self.assertIn("toybox sha256sum", calls)

    def test_private_yaml_source_mismatch_fails_before_build_or_mutation(self) -> None:
        completed, calls, out = self._fake_gate(private_yaml_source_mismatch=True)

        self.assertNotEqual(0, completed.returncode)
        self.assertNotIn("make:", calls)
        self.assertNotIn("installer:", calls)
        self.assertNotIn("shell pm clear ", calls)
        self.assertFalse((out / "frozen-build-evidence.txt").exists())
        source_evidence = (out / "private-yaml-device-source.txt").read_text(
            encoding="utf-8"
        )
        self.assertIn("private_yaml_source_chain_match=false\n", source_evidence)

    def test_private_yaml_fixture_drift_after_binding_fails_before_install(
        self,
    ) -> None:
        completed, calls, out = self._fake_gate(
            private_yaml_fixture_drift_after_binding=True,
        )

        self.assertNotEqual(0, completed.returncode)
        self.assertIn("make:", calls)
        self.assertNotIn("installer:", calls)
        self.assertNotIn("shell pm clear ", calls)
        self.assertIn("drifted from frozen", completed.stderr)
        self.assertFalse((out / "frozen-build-evidence.txt").exists())

    def test_private_yaml_device_drift_after_binding_fails_before_install(
        self,
    ) -> None:
        completed, calls, out = self._fake_gate(
            private_yaml_device_drift_after_binding=True,
        )

        self.assertNotEqual(0, completed.returncode)
        self.assertIn("make:", calls)
        self.assertNotIn("installer:", calls)
        self.assertNotIn("shell pm clear ", calls)
        self.assertIn("device private YAML drifted from frozen", completed.stderr)
        self.assertFalse((out / "frozen-build-evidence.txt").exists())

    def test_warning_prefixed_screencap_is_rejected_without_publishing_png(
        self,
    ) -> None:
        completed, calls, out = self._fake_gate(screenshot_mode="warning_prefix")

        self.assertNotEqual(0, completed.returncode)
        self.assertIn(
            "exec-out screencap -d 4630946317637160339 -p",
            calls,
        )
        self.assertFalse((out / "screenshot-exit.png").exists())
        contract = (out / "screenshot-exit-contract.txt").read_text(encoding="utf-8")
        self.assertIn("screenshot_exit_png_contract=failed", contract)
        self.assertIn("screenshot_exit_failure_reason=invalid_png_magic", contract)
        failure = (out / "failure-summary.txt").read_text(encoding="utf-8")
        self.assertIn("exit_screenshot_png_contract=failed", failure)

    def test_ambiguous_primary_display_fails_before_screencap(self) -> None:
        completed, calls, out = self._fake_gate(display_id_mode="ambiguous")

        self.assertNotEqual(0, completed.returncode)
        self.assertNotIn("exec-out screencap", calls)
        self.assertFalse((out / "screenshot-exit.png").exists())
        contract = (out / "screenshot-exit-contract.txt").read_text(encoding="utf-8")
        self.assertIn("screenshot_exit_png_contract=failed", contract)
        self.assertIn(
            "screenshot_exit_failure_reason=primary_display_id_not_unique",
            contract,
        )

    def test_missing_ui_stage_fails_and_runs_nonclearing_stop_cleanup(self) -> None:
        completed, calls, out = self._fake_gate(
            omit_stage="cycle_2_browser_google_page_render_success",
        )

        self.assertNotEqual(0, completed.returncode)
        self.assertIn("FullPhysicalUiJourneyCleanupInstrumentedTest", calls)
        self.assertEqual(2, calls.count("shell pm clear "))
        cleanup = (out / "failure-cleanup-result.txt").read_text(encoding="utf-8")
        self.assertIn("failure_cleanup_stop=passed", cleanup)
        failure = (out / "failure-summary.txt").read_text(encoding="utf-8")
        self.assertIn("failure_scene_capture=passed", failure)
        self.assertIn("failure_scene_capture_before_cleanup=passed", failure)
        self.assertIn("failure_scene_screenshot_png_contract=passed", failure)
        self.assertIn("failure_scene_hierarchy_contract=passed", failure)
        self.assertIn("failure_scene_hierarchy_remote_cleanup=passed", failure)
        self.assertIn("failure_force_stop_test=passed", failure)
        self.assertIn("failure_force_stop_target=passed", failure)
        self.assertIn("failure_test_package_uninstall=passed", failure)
        self.assertIn("instrumented_finally_completion=unverified", failure)
        self.assertIn("same_app_state_between_steps=true", failure)
        self.assertIn("shell_l4_probe_used=false", failure)
        self.assertTrue(
            (out / "screenshot-failure-before-cleanup.png")
            .read_bytes()
            .startswith(b"\x89PNG\r\n\x1a\n")
        )
        hierarchy = (
            out / "window-hierarchy-failure-before-cleanup.xml"
        ).read_text(encoding="utf-8")
        self.assertIn("<hierarchy", hierarchy)
        self.assertIn('package="app.netpilot.android"', hierarchy)
        self.assertNotIn("Diagnostics", hierarchy)
        self.assertNotIn("fixture-secret", hierarchy)
        self.assertIn("[redacted text chars=11]", hierarchy)
        self.assertIn("[redacted content-desc chars=14]", hierarchy)
        hierarchy_contract = (
            out / "window-hierarchy-failure-before-cleanup-contract.txt"
        ).read_text(encoding="utf-8")
        self.assertIn(
            "failure_scene_hierarchy_text_redaction=passed",
            hierarchy_contract,
        )
        self.assertIn(
            "failure_scene_hierarchy_redacted_attribute_count=2",
            hierarchy_contract,
        )

        call_lines = calls.splitlines()
        failure_screenshot = next(
            index
            for index, line in enumerate(call_lines)
            if "exec-out screencap -d 4630946317637160339 -p" in line
        )
        hierarchy_dump = next(
            index
            for index, line in enumerate(call_lines)
            if "shell uiautomator dump "
            "/data/local/tmp/netpilot-full-ui-failure-window-" in line
            and line.endswith(".xml")
        )
        hierarchy_pull = next(
            index
            for index, line in enumerate(call_lines)
            if "pull /data/local/tmp/netpilot-full-ui-failure-window-" in line
            and ".xml " in line
        )
        hierarchy_cleanup = max(
            index
            for index, line in enumerate(call_lines)
            if "shell rm -f "
            "/data/local/tmp/netpilot-full-ui-failure-window-" in line
            and line.endswith(".xml")
        )
        force_stop_test = next(
            index
            for index, line in enumerate(call_lines)
            if line.endswith("shell am force-stop app.netpilot.android.test")
        )
        force_stop_target = next(
            index
            for index, line in enumerate(call_lines)
            if line.endswith("shell am force-stop app.netpilot.android")
        )
        cleanup_call = next(
            index
            for index, line in enumerate(call_lines)
            if "FullPhysicalUiJourneyCleanupInstrumentedTest" in line
        )
        contract_capture = max(
            index
            for index, line in enumerate(call_lines)
            if line.startswith("installed-contract:")
        )
        uninstall = max(
            index
            for index, line in enumerate(call_lines)
            if line.endswith("uninstall app.netpilot.android.test")
        )
        self.assertLess(hierarchy_dump, hierarchy_pull)
        self.assertLess(hierarchy_pull, hierarchy_cleanup)
        self.assertLess(hierarchy_cleanup, failure_screenshot)
        self.assertLess(hierarchy_cleanup, force_stop_test)
        self.assertLess(failure_screenshot, force_stop_test)
        self.assertLess(force_stop_test, cleanup_call)
        self.assertLess(cleanup_call, force_stop_target)
        self.assertLess(cleanup_call, contract_capture)
        self.assertLess(contract_capture, uninstall)

    def test_pass_marker_must_be_one_exact_instrumentation_status(self) -> None:
        expected_counts = {
            "bare": "0",
            "missing": "0",
            "duplicate": "2",
        }
        for mode, count in expected_counts.items():
            with self.subTest(mode=mode):
                completed, calls, out = self._fake_gate(pass_marker_mode=mode)

                self.assertNotEqual(0, completed.returncode)
                self.assertIn(
                    "Full UI test must emit its exact instrumentation pass marker "
                    f"once; found {count}.",
                    completed.stderr,
                )
                self.assertIn("FullPhysicalUiJourneyCleanupInstrumentedTest", calls)
                self.assertFalse((out / "summary.txt").exists())

    def test_wrong_example_domain_fails_structured_evidence(self) -> None:
        completed, calls, out = self._fake_gate(
            browser_domain_override="www.example.com",
        )

        self.assertNotEqual(0, completed.returncode)
        self.assertIn("expected 'www.baidu.com'", completed.stderr)
        self.assertIn("FullPhysicalUiJourneyCleanupInstrumentedTest", calls)
        self.assertFalse((out / "summary.txt").exists())

    def test_invalid_pre_cleanup_hierarchy_is_rejected_without_blocking_cleanup(
        self,
    ) -> None:
        for hierarchy_mode in ("empty", "malformed"):
            with self.subTest(hierarchy_mode=hierarchy_mode):
                completed, calls, out = self._fake_gate(
                    omit_stage="cycle_2_browser_google_page_render_success",
                    hierarchy_mode=hierarchy_mode,
                )

                self.assertNotEqual(0, completed.returncode)
                self.assertIn("FullPhysicalUiJourneyCleanupInstrumentedTest", calls)
                self.assertIn(
                    "shell am force-stop app.netpilot.android.test",
                    calls,
                )
                self.assertIn("shell am force-stop app.netpilot.android", calls)
                self.assertFalse(
                    (out / "window-hierarchy-failure-before-cleanup.xml").exists()
                )
                hierarchy_contract = (
                    out
                    / "window-hierarchy-failure-before-cleanup-contract.txt"
                ).read_text(encoding="utf-8")
                self.assertIn(
                    "failure_scene_hierarchy_contract=failed",
                    hierarchy_contract,
                )
                self.assertIn(
                    "failure_scene_hierarchy_remote_cleanup=passed",
                    hierarchy_contract,
                )
                failure = (out / "failure-summary.txt").read_text(encoding="utf-8")
                self.assertIn("failure_scene_capture=failed", failure)
                self.assertIn("failure_scene_hierarchy_contract=failed", failure)
                self.assertIn("failure_scene_hierarchy_remote_cleanup=passed", failure)
                self.assertIn("failure_cleanup_stop=passed", failure)

    def test_sensitive_failure_hierarchy_is_redacted_without_raw_screenshot(
        self,
    ) -> None:
        completed, calls, out = self._fake_gate(
            omit_stage="cycle_2_browser_google_page_render_success",
            hierarchy_mode="sensitive",
        )

        self.assertNotEqual(0, completed.returncode)
        self.assertEqual(1, calls.count("exec-out screencap"))
        self.assertFalse((out / "screenshot-failure-before-cleanup.png").exists())
        hierarchy = (
            out / "window-hierarchy-failure-before-cleanup.xml"
        ).read_text(encoding="utf-8")
        self.assertNotIn("fixture-secret", hierarchy)
        self.assertIn("[redacted text chars=", hierarchy)
        hierarchy_contract = (
            out / "window-hierarchy-failure-before-cleanup-contract.txt"
        ).read_text(encoding="utf-8")
        self.assertIn(
            "failure_scene_hierarchy_sensitive_ui=true",
            hierarchy_contract,
        )
        failure = (out / "failure-summary.txt").read_text(encoding="utf-8")
        self.assertIn(
            "failure_scene_screenshot_png_contract=omitted_sensitive_ui",
            failure,
        )
        self.assertIn("failure_scene_sensitive_ui=true", failure)

    def test_installer_failure_still_force_stops_and_uninstalls_test_package(self) -> None:
        completed, calls, out = self._fake_gate(installer_failure=True)

        self.assertNotEqual(0, completed.returncode)
        self.assertIn("shell am force-stop app.netpilot.android.test", calls)
        self.assertIn("shell am force-stop app.netpilot.android", calls)
        self.assertIn("FullPhysicalUiJourneyCleanupInstrumentedTest", calls)
        self.assertIn("uninstall app.netpilot.android.test", calls)
        failure = (out / "failure-summary.txt").read_text(encoding="utf-8")
        self.assertIn("failure_test_package_uninstall=passed", failure)

    def test_host_build_failure_does_not_capture_or_mutate_device(self) -> None:
        completed, calls, out = self._fake_gate(make_failure=True)

        self.assertNotEqual(0, completed.returncode)
        self.assertNotIn("exec-out screencap", calls)
        self.assertNotIn(" logcat ", calls)
        self.assertNotIn("shell dumpsys", calls)
        self.assertNotIn("shell am force-stop", calls)
        self.assertNotIn("uninstall app.netpilot.android.test", calls)
        failure = (out / "failure-summary.txt").read_text(encoding="utf-8")
        self.assertIn("failure_cleanup_stop=not_run", failure)
        self.assertIn("failure_test_package_uninstall=not_run", failure)

    def test_readiness_rechecks_fence_install_clear_and_main_instrumentation(
        self,
    ) -> None:
        before_install, install_calls, _ = self._fake_gate(
            ui_readiness_failure_phase="before-install",
        )
        self.assertNotEqual(0, before_install.returncode)
        self.assertIn("make:", install_calls)
        self.assertNotIn("installer:", install_calls)
        self.assertNotIn("shell pm clear ", install_calls)
        self.assertNotIn(
            "FullPhysicalFlutterUiJourneyInstrumentedTest",
            install_calls,
        )

        before_clear, clear_calls, _ = self._fake_gate(
            ui_readiness_failure_phase="before-pm-clear",
        )
        self.assertNotEqual(0, before_clear.returncode)
        self.assertIn("installer:", clear_calls)
        self.assertNotIn("shell pm clear ", clear_calls)
        self.assertNotIn(
            "FullPhysicalFlutterUiJourneyInstrumentedTest",
            clear_calls,
        )

        before_instrumentation, instrumentation_calls, _ = self._fake_gate(
            ui_readiness_failure_phase="before-instrumentation",
        )
        self.assertNotEqual(0, before_instrumentation.returncode)
        self.assertEqual(2, instrumentation_calls.count("shell pm clear "))
        self.assertNotIn(
            "FullPhysicalFlutterUiJourneyInstrumentedTest",
            instrumentation_calls,
        )

    def test_source_contract_failure_does_not_read_private_device_state(self) -> None:
        completed, calls, out = self._fake_gate(source_contract_failure=True)

        self.assertNotEqual(0, completed.returncode)
        self.assertNotIn("adb:", calls)
        self.assertNotIn("device-contract:", calls)
        failure = (out / "failure-summary.txt").read_text(encoding="utf-8")
        self.assertIn("failure_contract_capture=not_run", failure)
        self.assertIn("failure_test_package_uninstall=not_run", failure)

    def test_uninstall_failure_never_publishes_pass_summary(self) -> None:
        completed, _, out = self._fake_gate(uninstall_failure=True)

        self.assertNotEqual(0, completed.returncode)
        self.assertFalse((out / "summary.txt").exists())
        failure = (out / "failure-summary.txt").read_text(encoding="utf-8")
        self.assertIn("failure_test_package_uninstall=failed", failure)

    def test_cleanup_plaintext_without_code_two_bundle_cannot_pass(self) -> None:
        completed, _, out = self._fake_gate(cleanup_evidence_mode="missing")

        self.assertNotEqual(0, completed.returncode)
        self.assertFalse((out / "summary.txt").exists())
        stderr = (out / "final-cleanup-evidence-contract.stderr.txt").read_text(
            encoding="utf-8"
        )
        self.assertIn("found 0", stderr)

    def test_cleanup_code_two_bundle_with_wrong_value_cannot_pass(self) -> None:
        completed, _, out = self._fake_gate(
            cleanup_evidence_mode="wrong_lifecycle",
        )

        self.assertNotEqual(0, completed.returncode)
        self.assertFalse((out / "summary.txt").exists())
        stderr = (out / "final-cleanup-evidence-contract.stderr.txt").read_text(
            encoding="utf-8"
        )
        self.assertIn("expected 'STOPPED'", stderr)

    def test_final_cleanup_without_completed_export_attempt_cannot_pass(self) -> None:
        completed, _, out = self._fake_gate(
            cleanup_evidence_mode="not_attempted",
        )

        self.assertNotEqual(0, completed.returncode)
        self.assertFalse((out / "summary.txt").exists())
        stderr = (out / "final-cleanup-evidence-contract.stderr.txt").read_text(
            encoding="utf-8"
        )
        self.assertIn("required completed export attempt", stderr)

    def test_make_target_default_does_not_emit_skip_build_or_dangling_line(
        self,
    ) -> None:
        completed = subprocess.run(
            [
                "make",
                "-n",
                "android-physical-arm64-full-ui-journey",
                "ANDROID_SERIAL=fake-physical-device",
                "ANDROID_PHYSICAL_ARM64_FULL_UI_ACK_APP_DATA_CLEAR=1",
                "ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH="
                "/sdcard/Documents/clash/clash-meta-android.yaml",
            ],
            cwd=ROOT,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
        )

        self.assertEqual(0, completed.returncode, completed.stderr)
        self.assertNotIn("--skip-build", completed.stdout)
        self.assertIn(
            "--acknowledge-app-data-clear\n",
            completed.stdout,
        )
        self.assertNotIn("--acknowledge-app-data-clear \\\n\n", completed.stdout)

    def test_make_target_explicit_one_emits_exactly_one_skip_build_argument(
        self,
    ) -> None:
        completed = subprocess.run(
            [
                "make",
                "-n",
                "android-physical-arm64-full-ui-journey",
                "ANDROID_SERIAL=fake-physical-device",
                "ANDROID_PHYSICAL_ARM64_FULL_UI_ACK_APP_DATA_CLEAR=1",
                "ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH="
                "/sdcard/Documents/clash/clash-meta-android.yaml",
                "ANDROID_PHYSICAL_ARM64_FULL_UI_SKIP_BUILD=1",
            ],
            cwd=ROOT,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
        )

        self.assertEqual(0, completed.returncode, completed.stderr)
        self.assertEqual(1, completed.stdout.count("--skip-build"))
        self.assertIn(
            "--acknowledge-app-data-clear --skip-build\n",
            completed.stdout,
        )

    def test_make_target_rejects_non_one_skip_build_before_running_gate(
        self,
    ) -> None:
        completed = subprocess.run(
            [
                "make",
                "android-physical-arm64-full-ui-journey",
                "ANDROID_SERIAL=fake-physical-device",
                "ANDROID_PHYSICAL_ARM64_FULL_UI_ACK_APP_DATA_CLEAR=1",
                "ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH="
                "/sdcard/Documents/clash/clash-meta-android.yaml",
                "ANDROID_PHYSICAL_ARM64_FULL_UI_SKIP_BUILD=0",
            ],
            cwd=ROOT,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
        )

        self.assertEqual(2, completed.returncode)
        self.assertIn(
            "ANDROID_PHYSICAL_ARM64_FULL_UI_SKIP_BUILD must be empty or 1.",
            completed.stderr,
        )
        self.assertNotIn(
            "scripts/android-physical-arm64-full-ui-journey.sh",
            completed.stdout,
        )

    def test_make_target_requires_private_yaml_device_path_before_gate(self) -> None:
        completed = subprocess.run(
            [
                "make",
                "android-physical-arm64-full-ui-journey",
                "ANDROID_SERIAL=fake-physical-device",
                "ANDROID_PHYSICAL_ARM64_FULL_UI_ACK_APP_DATA_CLEAR=1",
            ],
            cwd=ROOT,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
        )

        self.assertEqual(2, completed.returncode)
        self.assertIn(
            "ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH must select",
            completed.stderr,
        )
        self.assertNotIn(
            "scripts/android-physical-arm64-full-ui-journey.sh",
            completed.stdout,
        )

    def test_make_target_rejects_injectable_private_yaml_path_before_gate(
        self,
    ) -> None:
        unsafe_values = (
            '/sdcard/Documents/clash/profile.yaml"; printf injected; #',
            "$(error make_expansion_injected)",
        )
        for unsafe_value in unsafe_values:
            with self.subTest(value=unsafe_value):
                completed = subprocess.run(
                    [
                        "make",
                        "android-physical-arm64-full-ui-journey",
                        "ANDROID_SERIAL=fake-physical-device",
                        "ANDROID_PHYSICAL_ARM64_FULL_UI_ACK_APP_DATA_CLEAR=1",
                        "ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH="
                        f"{unsafe_value}",
                    ],
                    cwd=ROOT,
                    text=True,
                    stdout=subprocess.PIPE,
                    stderr=subprocess.PIPE,
                    check=False,
                )

                self.assertEqual(2, completed.returncode)
                self.assertNotIn("injected", completed.stdout)
                self.assertNotIn("make_expansion_injected", completed.stderr)
                self.assertIn(
                    "ANDROID_PHYSICAL_ARM64_PRIVATE_YAML_DEVICE_PATH must select",
                    completed.stderr,
                )
                self.assertNotIn(
                    "scripts/android-physical-arm64-full-ui-journey.sh",
                    completed.stdout,
                )

    def test_make_target_skip_build_does_not_bypass_clear_acknowledgement(
        self,
    ) -> None:
        completed = subprocess.run(
            [
                "make",
                "android-physical-arm64-full-ui-journey",
                "ANDROID_SERIAL=fake-physical-device",
                "ANDROID_PHYSICAL_ARM64_FULL_UI_SKIP_BUILD=1",
            ],
            cwd=ROOT,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
        )

        self.assertEqual(2, completed.returncode)
        self.assertIn(
            "Set ANDROID_PHYSICAL_ARM64_FULL_UI_ACK_APP_DATA_CLEAR=1",
            completed.stderr,
        )
        self.assertNotIn(
            "scripts/android-physical-arm64-full-ui-journey.sh",
            completed.stdout,
        )


if __name__ == "__main__":
    unittest.main()
