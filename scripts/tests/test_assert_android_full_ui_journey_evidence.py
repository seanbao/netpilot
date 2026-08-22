from pathlib import Path
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[2]
CHECKER = ROOT / "scripts/assert_android_full_ui_journey_evidence.py"
PREFIX = "netpilot_full_physical_ui_"
RUNNING = "TUNNEL_LIFECYCLE_STATE_RUNNING"
STOPPED = "TUNNEL_LIFECYCLE_STATE_STOPPED"
AWAITING = "TUNNEL_LIFECYCLE_STATE_AWAITING_AUTHORIZATION"
PRODUCER = "RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR"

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


def _owner(session_digit: str, generation: int) -> dict[str, str]:
    return {
        "lifecycle": RUNNING,
        "session_generation": str(generation),
        "session_revision": "1",
        "session_identity_sha256": session_digit * 64,
        "artifact_sha256": "a" * 64,
        "artifact_source_state": "lineage:1",
    }


def _stopped(session_digit: str, generation: int, revision: int) -> dict[str, str]:
    return {
        "lifecycle": STOPPED,
        "session_generation": str(generation),
        "session_revision": str(revision),
        "session_identity_sha256": session_digit * 64,
    }


def _awaiting(session_digit: str, generation: int) -> dict[str, str]:
    return {
        "lifecycle": AWAITING,
        "session_generation": str(generation),
        "session_revision": "1",
        "session_identity_sha256": session_digit * 64,
    }


def valid_bundles() -> list[tuple[str, list[tuple[str, str]]]]:
    cycle_1 = _owner("5", 5)
    cycle_2 = _owner("7", 7)
    observation_index = 0
    page_index = 0
    bundles: list[tuple[str, list[tuple[str, str]]]] = []
    for stage in STAGES:
        values: dict[str, str] = {}
        if stage == "system_picker_import_cancelled_zero_profiles":
            values = {
                "system_picker_package": "com.coloros.filemanager",
                "catalog_generation": "1",
                "profile_count": "0",
            }
        elif stage == "system_picker_import_confirmed_one_profile":
            values = {
                "system_picker_package": "com.coloros.filemanager",
                "profile_id_sha256": "b" * 64,
                "profile_content_sha256": "sha256:" + "c" * 64,
                "catalog_generation": "2",
            }
        elif stage == "flutter_op126_preview_visible_zero_mutation":
            values = {
                "preview_text_sha256": "d" * 64,
                "catalog_generation": "2",
            }
        elif stage == "vpn_consent_cancelled_start_retryable":
            values = _stopped("2", 2, 1)
        elif stage == "vpn_consent_waiting_flutter_cancel_available":
            values = _awaiting("3", 3) | {
                "cancel_semantics_id": "netpilot.stop_tunnel",
                "cancel_label": "取消连接",
                "cancel_action_clickable": "true",
                "framework_vpn_consent_pending": "true",
                "flutter_cancel_window_active": "false",
                "accessibility_window_scope": "interactive_non_active",
            }
        elif stage == "flutter_pending_start_cancelled_stopped":
            values = _stopped("4", 4, 1) | {
                "flutter_cancel_clicked": "true",
                "flutter_stopped_status": "stopped",
                "flutter_stopped_busy": "false",
                "framework_vpn_consent_granted": "false",
                "stale_framework_consent_closed": "true",
                "stale_callback_durable_lifecycle_unchanged": "true",
                "stale_callback_lifecycle_before_sha256": "e" * 64,
                "stale_callback_lifecycle_after_sha256": "e" * 64,
            }
        elif stage == "first_start_consent_granted_running":
            values = cycle_1.copy() | {
                "reference_api29_positive_heartbeat_session_replaced": "false",
            }
        elif stage == "first_running_quick_settings_guide_acknowledged":
            values = cycle_1.copy() | {
                "hint_semantics_id": "netpilot.home.quick_settings_hint",
                "guide_semantics_id":
                    "netpilot.home.quick_settings_hint.guide",
                "settings_semantics_id": "netpilot.settings.quick_settings",
                "host_acknowledgement_persisted": "true",
                "hint_absent_after_acknowledgement": "true",
                "stop_action_clickable": "true",
                "system_tile_configuration_claimed": "false",
            }
        elif stage == "cycle_1_flutter_diagnostics_domains_visible":
            values = cycle_1.copy() | _diagnostics_filter_evidence()
        elif stage == "cycle_1_flutter_stop_settled":
            values = _stopped("6", 6, 1)
        elif stage == "cycle_2_flutter_start_new_session":
            values = cycle_2.copy()
        elif stage == "cycle_2_flutter_diagnostics_domains_visible":
            values = cycle_2.copy() | _diagnostics_filter_evidence()
        elif stage == "final_flutter_stop_settled":
            values = _stopped("8", 8, 1)
        elif stage == "system_picker_diagnostics_export_verified":
            values = _stopped("8", 8, 1) | {
                "journey": "passed",
                "diagnostics_export_evidence_level":
                    "full_connection_evidence",
                "system_picker_package": "com.coloros.filemanager",
                "export_file_name": "netpilot-diagnostics-20260719-171918.plain",
                "export_sha256": "sha256:" + "e" * 64,
                "export_bytes": "4096",
                "export_document_deleted": "true",
                "export_request_identity_sha256": "6" * 64,
                "new_export_receipt_count": "1",
                "system_picker_flow": "location_then_filename",
                "location_click_count": "1",
                "visible_file_name": "netpilot-diagnostics-20260719-171918",
                "hidden_extension_policy": ".txt",
                "save_click_count": "1",
                "overwrite_prompt_seen": "false",
                "picker_return_confirmed": "true",
                "requested_file_name": "netpilot-diagnostics-20260719-171918.txt",
                "actual_document_display_name":
                    "netpilot-diagnostics-20260719-171918.plain",
                "actual_display_name_matches_receipt": "true",
                "provider_name_normalization": "text_plain_mime_subtype",
                "export_uri_identity_sha256": "7" * 64,
                "cleanup_uri_identity_sha256": "8" * 64,
                "callback_mapped_media_uri_count": "1",
                "callback_cleanup_checkpoint":
                    "callback_uri_exact_media_uri_persisted_before_name",
                "exact_callback_row_query_count": "2",
                "exact_callback_row_identity": "external_primary:7932",
                "exact_callback_row_generation_added": "27",
                "exact_callback_row_creation_fence_kind": "generation_added",
                "exact_callback_row_generation_after_baseline": "true",
                "exact_callback_row_publish_state": "published_non_pending",
                "exact_callback_row_verification":
                    "canonical_identity_generation_name_size_sha256",
                "export_cleanup_strategy": "callback_mapped_mediastore_uri",
                "callback_to_media_uri_match": "true",
                "callback_uri_unavailable_after_delete": "true",
                "preexisting_document_deleted_count": "0",
                "second_running_artifact_sha256": "a" * 64,
            }
        elif stage.endswith("_page_render_success"):
            page_index += 1
            domain = "www.baidu.com" if "_baidu_" in stage else "www.google.com"
            values = (
                cycle_1.copy() if stage.startswith("cycle_1_") else cycle_2.copy()
            )
            values.update(
                {
                    "browser_page_render_success": "true",
                    "browser_package": "com.android.chrome",
                    "browser_domain": domain,
                    "browser_page_marker": "site-feature",
                    "browser_accessibility_sha256": (
                        "5" if domain == "www.baidu.com" else "6"
                    )
                    * 64,
                    "browser_error_page_rejected": "true",
                    "browser_request_fingerprint": f"{page_index + 8:x}" * 64,
                    "browser_request_nonce_visible": "true",
                    "browser_web_content_only": "true",
                    "browser_location_prompt_dismissed": "false",
                    "browser_xiaomi_navigation_retried": "false",
                    "browser_xiaomi_process_reset_before_launch": "false",
                    "browser_netpilot_task_foregrounded_after_xiaomi_reset": "false",
                    "browser_launch_route": "direct_default",
                    "browser_chooser_action": "not_required",
                    "browser_chooser_persistence": "existing_default_unchanged",
                    "browser_resolver_identity_sha256": "none",
                    "browser_chooser_target_label_sha256": "none",
                    "browser_chooser_just_once_label_sha256": "none",
                }
            )
        elif stage.endswith("_exact_observation"):
            observation_index += 1
            domain = "www.baidu.com" if "_baidu_" in stage else "www.google.com"
            values = (
                cycle_1.copy() if stage.startswith("cycle_1_") else cycle_2.copy()
            )
            values.update(
                {
                    "observation_id_sha256": f"{observation_index:x}" * 64,
                    "browser_request_fingerprint": f"{page_index + 8:x}" * 64,
                    "browser_domain": domain,
                    "observation_host": domain,
                    "observation_destination": f"203.0.113.{observation_index}:443",
                    "observation_destination_port": "443",
                    "observation_created_unix_seconds": "1784449738",
                    "observation_observed_unix_seconds": "1784449739",
                    "observation_request_started_unix_seconds": "1784449738",
                    "observation_progress_kind": "new_identity",
                    "observation_baseline_created_unix_seconds": "0",
                    "observation_baseline_observed_unix_seconds": "0",
                    "observation_baseline_upload_bytes": "0",
                    "observation_upload_bytes": "512",
                    "observation_upload_delta_bytes": "512",
                    "observation_baseline_download_bytes": "0",
                    "observation_download_delta_bytes": "2048",
                    "observation_download_bytes": "2048",
                    "observation_progress_witness_sha256":
                        f"{observation_index + 4:x}" * 64,
                    "observation_suspect": "false",
                    "observation_reason_empty": "true",
                    "producer_kind": PRODUCER,
                    "producer_generation": str(observation_index),
                    "observation_provenance_sha256":
                        f"{observation_index + 8:x}" * 64,
                    "producer_identity_sha256": f"{observation_index + 4:x}" * 64,
                }
            )
        bundles.append((stage, list(values.items())))
    return bundles


def _diagnostics_filter_evidence() -> dict[str, str]:
    return {
        "diagnostics_filter_action": "ACTION_SET_TEXT",
        "diagnostics_filter_input_semantics_id":
            "netpilot.diagnostics.runtime_filter",
        "diagnostics_filter_results_semantics_id":
            "netpilot.diagnostics.runtime_filter_results",
        "diagnostics_filter_summary_semantics_id":
            "netpilot.diagnostics.runtime_filter_summary",
        "diagnostics_filter_observation_semantics_id":
            "netpilot.diagnostics.runtime_filter_observation",
        "diagnostics_filter_baidu_query": "www.baidu.com",
        "diagnostics_filter_baidu_result_visible": "true",
        "diagnostics_filter_baidu_result_sha256": "8" * 64,
        "diagnostics_filter_baidu_observation_count": "1",
        "diagnostics_filter_baidu_exact_host_visible": "true",
        "diagnostics_filter_google_query": "www.google.com",
        "diagnostics_filter_google_result_visible": "true",
        "diagnostics_filter_google_result_sha256": "9" * 64,
        "diagnostics_filter_google_observation_count": "1",
        "diagnostics_filter_google_exact_host_visible": "true",
        "diagnostics_filter_input_excluded_from_results": "true",
        "diagnostics_filter_clear_count": "2",
        "diagnostics_filter_switch_stable": "true",
    }


def render(bundles: list[tuple[str, list[tuple[str, str]]]]) -> str:
    lines = [
        "INSTRUMENTATION_STATUS: class=app.netpilot.android.Test",
        "INSTRUMENTATION_STATUS: test=journey",
        "INSTRUMENTATION_STATUS: numtests=1",
        "INSTRUMENTATION_STATUS_CODE: 1",
    ]
    for stage, values in bundles:
        lines.append(f"INSTRUMENTATION_STATUS: {PREFIX}stage={stage}")
        lines.extend(
            f"INSTRUMENTATION_STATUS: {PREFIX}{key}={value}"
            for key, value in values
        )
        lines.append("INSTRUMENTATION_STATUS_CODE: 2")
    lines.extend(
        (
            "INSTRUMENTATION_STATUS: class=app.netpilot.android.Test",
            "INSTRUMENTATION_STATUS: test=journey",
            "INSTRUMENTATION_STATUS_CODE: 0",
            "OK (1 test)",
            "INSTRUMENTATION_CODE: -1",
        )
    )
    return "\n".join(lines) + "\n"


class AndroidFullUiJourneyEvidenceTest(unittest.TestCase):
    def _run(
        self,
        bundles: list[tuple[str, list[tuple[str, str]]]],
    ) -> subprocess.CompletedProcess[str]:
        with tempfile.TemporaryDirectory() as temporary:
            output = Path(temporary) / "instrumentation.txt"
            result = Path(temporary) / "evidence.txt"
            output.write_text(render(bundles), encoding="utf-8")
            completed = subprocess.run(
                [
                    "python3",
                    str(CHECKER),
                    "--input",
                    str(output),
                    "--out",
                    str(result),
                ],
                cwd=ROOT,
                text=True,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                check=False,
            )
            if result.exists():
                self.assertEqual(completed.stdout, result.read_text(encoding="utf-8"))
            return completed

    @staticmethod
    def _mutate(
        bundles: list[tuple[str, list[tuple[str, str]]]],
        stage: str,
        key: str,
        value: str,
    ) -> None:
        for actual_stage, values in bundles:
            if actual_stage != stage:
                continue
            for index, (actual_key, _) in enumerate(values):
                if actual_key == key:
                    values[index] = (key, value)
                    return
            values.append((key, value))
            return
        raise AssertionError(f"stage not found: {stage}")

    @staticmethod
    def _delete(
        bundles: list[tuple[str, list[tuple[str, str]]]],
        stage: str,
        key: str,
    ) -> None:
        for actual_stage, values in bundles:
            if actual_stage != stage:
                continue
            retained = [
                (actual_key, value)
                for actual_key, value in values
                if actual_key != key
            ]
            if len(retained) == len(values):
                raise AssertionError(f"key not found: {stage}.{key}")
            values[:] = retained
            return
        raise AssertionError(f"stage not found: {stage}")

    def test_accepts_exact_22_stage_bundles(self) -> None:
        completed = self._run(valid_bundles())

        self.assertEqual(0, completed.returncode, completed.stderr)
        self.assertIn(
            "schema=netpilot.android-full-ui-journey-evidence.v3",
            completed.stdout,
        )
        self.assertIn("android_full_ui_journey_evidence_contract=passed", completed.stdout)
        self.assertIn("stage_count=22", completed.stdout)
        self.assertIn("session_evidence_count=19", completed.stdout)
        self.assertIn("artifact_evidence_count=13", completed.stdout)
        self.assertIn("browser_page_render_evidence_count=4", completed.stdout)
        self.assertIn("positive_download_observation_count=4", completed.stdout)
        self.assertIn("diagnostics_filter_evidence_count=2", completed.stdout)
        self.assertIn(
            "diagnostics_export_evidence_level=full_connection_evidence",
            completed.stdout,
        )
        self.assertIn(
            "diagnostics_export_requested_file_name="
            "netpilot-diagnostics-20260719-171918.txt",
            completed.stdout,
        )
        self.assertIn(
            "diagnostics_export_actual_file_name="
            "netpilot-diagnostics-20260719-171918.plain",
            completed.stdout,
        )
        self.assertIn(
            "diagnostics_export_provider_name_normalization=text_plain_mime_subtype",
            completed.stdout,
        )
        self.assertIn(
            "diagnostics_export_callback_mapped_media_uri_count=1",
            completed.stdout,
        )
        self.assertIn(
            "diagnostics_export_callback_cleanup_checkpoint="
            "callback_uri_exact_media_uri_persisted_before_name",
            completed.stdout,
        )
        self.assertIn(
            "diagnostics_export_exact_callback_row_query_count=2",
            completed.stdout,
        )
        self.assertIn(
            "diagnostics_export_exact_callback_row_identity=external_primary:7932",
            completed.stdout,
        )
        self.assertIn(
            "diagnostics_export_exact_callback_row_publish_state="
            "published_non_pending",
            completed.stdout,
        )
        self.assertIn(
            "diagnostics_export_cleanup_strategy=callback_mapped_mediastore_uri",
            completed.stdout,
        )
        self.assertIn(
            "diagnostics_export_callback_uri_unavailable_after_delete=true",
            completed.stdout,
        )

    def test_rejects_missing_terminal_journey_pass_marker(self) -> None:
        bundles = valid_bundles()
        self._delete(
            bundles,
            "system_picker_diagnostics_export_verified",
            "journey",
        )

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn(
            "terminal journey pass marker must appear exactly once across code=2 "
            "stage bundles; found 0",
            completed.stderr,
        )

    def test_rejects_wrong_terminal_journey_pass_value(self) -> None:
        bundles = valid_bundles()
        self._mutate(
            bundles,
            "system_picker_diagnostics_export_verified",
            "journey",
            "complete",
        )

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn("has journey='complete', expected 'passed'", completed.stderr)

    def test_rejects_missing_or_non_full_diagnostics_export_level(self) -> None:
        terminal_stage = "system_picker_diagnostics_export_verified"
        bundles = valid_bundles()
        self._delete(
            bundles,
            terminal_stage,
            "diagnostics_export_evidence_level",
        )

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn(
            "omitted non-empty evidence: "
            "netpilot_full_physical_ui_diagnostics_export_evidence_level",
            completed.stderr,
        )

        bundles = valid_bundles()
        self._mutate(
            bundles,
            terminal_stage,
            "diagnostics_export_evidence_level",
            "summary",
        )

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn(
            "has diagnostics_export_evidence_level='summary', expected "
            "'full_connection_evidence'",
            completed.stderr,
        )

    def test_rejects_journey_pass_marker_on_non_final_bundle(self) -> None:
        bundles = valid_bundles()
        self._delete(
            bundles,
            "system_picker_diagnostics_export_verified",
            "journey",
        )
        self._mutate(
            bundles,
            "final_flutter_stop_settled",
            "journey",
            "passed",
        )

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn(
            "terminal journey pass marker must belong to the final code=2 stage bundle",
            completed.stderr,
        )

    def test_rejects_journey_pass_marker_across_multiple_bundles(self) -> None:
        bundles = valid_bundles()
        self._mutate(
            bundles,
            "final_flutter_stop_settled",
            "journey",
            "passed",
        )

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn(
            "terminal journey pass marker must appear exactly once across code=2 "
            "stage bundles; found 2",
            completed.stderr,
        )

    def test_accepts_audited_system_resolver_just_once_page_evidence(self) -> None:
        bundles = valid_bundles()
        stage = "cycle_1_browser_baidu_page_render_success"
        for key, value in (
            ("browser_launch_route", "system_resolver_just_once"),
            ("browser_chooser_action", "app_label_then_just_once"),
            ("browser_chooser_persistence", "resolver_component_unchanged"),
            ("browser_resolver_identity_sha256", "a" * 64),
            ("browser_chooser_target_label_sha256", "b" * 64),
            ("browser_chooser_just_once_label_sha256", "c" * 64),
        ):
            self._mutate(bundles, stage, key, value)

        completed = self._run(bundles)

        self.assertEqual(0, completed.returncode, completed.stderr)

    def test_accepts_audited_xiaomi_browser_location_prompt_dismissal(self) -> None:
        bundles = valid_bundles()
        stage = "cycle_1_browser_baidu_page_render_success"
        self._mutate(bundles, stage, "browser_package", "com.android.browser")
        self._mutate(bundles, stage, "browser_location_prompt_dismissed", "true")
        self._mutate(
            bundles,
            stage,
            "browser_xiaomi_process_reset_before_launch",
            "true",
        )
        self._mutate(
            bundles,
            stage,
            "browser_netpilot_task_foregrounded_after_xiaomi_reset",
            "true",
        )

        completed = self._run(bundles)

        self.assertEqual(0, completed.returncode, completed.stderr)

    def test_rejects_xiaomi_location_prompt_evidence_from_other_browser(self) -> None:
        bundles = valid_bundles()
        stage = "cycle_1_browser_baidu_page_render_success"
        self._mutate(bundles, stage, "browser_location_prompt_dismissed", "true")

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn("attributes Xiaomi-browser location-prompt", completed.stderr)

    def test_accepts_bounded_xiaomi_navigation_retry_for_both_domains(self) -> None:
        for stage in (
            "cycle_1_browser_baidu_page_render_success",
            "cycle_1_browser_google_page_render_success",
        ):
            with self.subTest(stage=stage):
                bundles = valid_bundles()
                self._mutate(bundles, stage, "browser_package", "com.android.browser")
                self._mutate(
                    bundles,
                    stage,
                    "browser_xiaomi_process_reset_before_launch",
                    "true",
                )
                self._mutate(
                    bundles,
                    stage,
                    "browser_netpilot_task_foregrounded_after_xiaomi_reset",
                    "true",
                )
                self._mutate(
                    bundles,
                    stage,
                    "browser_xiaomi_navigation_retried",
                    "true",
                )

                completed = self._run(bundles)

                self.assertEqual(0, completed.returncode, completed.stderr)

    def test_rejects_xiaomi_navigation_retry_for_other_browser(self) -> None:
        bundles = valid_bundles()
        stage = "cycle_1_browser_google_page_render_success"
        self._mutate(bundles, stage, "browser_xiaomi_navigation_retried", "true")

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn("bounded Xiaomi navigation retry", completed.stderr)

    def test_rejects_cosmetic_flutter_cancel_stage(self) -> None:
        bundles = valid_bundles()
        self._mutate(
            bundles,
            "vpn_consent_waiting_flutter_cancel_available",
            "cancel_action_clickable",
            "false",
        )

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn("expected 'true'", completed.stderr)

    def test_accepts_explicit_reference_api29_separate_task_reentry(self) -> None:
        bundles = valid_bundles()
        stage = "vpn_consent_waiting_flutter_cancel_available"
        self._mutate(bundles, stage, "reference_api29_modal_reentry", "true")
        self._mutate(bundles, stage, "flutter_cancel_window_active", "true")
        self._mutate(
            bundles,
            stage,
            "accessibility_window_scope",
            "reference_api29_separate_flutter_task",
        )
        self._mutate(
            bundles,
            stage,
            "reference_api29_separate_flutter_task",
            "true",
        )
        self._mutate(
            bundles,
            stage,
            "reference_api29_dialog_preserved_until_flutter_cancel",
            "true",
        )
        self._mutate(
            bundles,
            stage,
            "reference_api29_flutter_heartbeat_session_replaced",
            "true",
        )
        self._mutate(
            bundles,
            "flutter_pending_start_cancelled_stopped",
            "reference_api29_dialog_process_lost",
            "true",
        )
        self._mutate(
            bundles,
            "flutter_pending_start_cancelled_stopped",
            "reference_api29_host_state_unchanged",
            "true",
        )
        self._mutate(
            bundles,
            "flutter_pending_start_cancelled_stopped",
            "reference_api29_original_activity_retired",
            "true",
        )
        self._mutate(
            bundles,
            "first_start_consent_granted_running",
            "reference_api29_positive_heartbeat_session_replaced",
            "true",
        )

        completed = self._run(bundles)

        self.assertEqual(0, completed.returncode, completed.stderr)

    def test_rejects_api29_positive_heartbeat_replacement_without_reference_path(self) -> None:
        bundles = valid_bundles()
        self._mutate(
            bundles,
            "first_start_consent_granted_running",
            "reference_api29_positive_heartbeat_session_replaced",
            "true",
        )

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn("non-reference journey attributed", completed.stderr)

    def test_rejects_non_successor_flutter_cancelled_session(self) -> None:
        bundles = valid_bundles()
        self._mutate(
            bundles,
            "flutter_pending_start_cancelled_stopped",
            "session_generation",
            "5",
        )

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn(
            "Flutter Cancel pending Start did not advance session generation exactly once",
            completed.stderr,
        )

    def test_rejects_unproven_or_changed_stale_callback_lifecycle(self) -> None:
        mutations = (
            (
                "stale_callback_durable_lifecycle_unchanged",
                "false",
                "expected 'true'",
            ),
            (
                "stale_callback_lifecycle_before_sha256",
                "not-a-hash",
                "non-canonical SHA-256",
            ),
            (
                "stale_callback_lifecycle_after_sha256",
                "f" * 64,
                "changed the durable lifecycle fingerprint",
            ),
        )
        for key, value, expected_error in mutations:
            with self.subTest(key=key):
                bundles = valid_bundles()
                self._mutate(
                    bundles,
                    "flutter_pending_start_cancelled_stopped",
                    key,
                    value,
                )

                completed = self._run(bundles)

                self.assertEqual(1, completed.returncode)
                self.assertIn(expected_error, completed.stderr)

    def test_rejects_missing_stale_callback_lifecycle_evidence(self) -> None:
        for key in (
            "stale_callback_durable_lifecycle_unchanged",
            "stale_callback_lifecycle_before_sha256",
            "stale_callback_lifecycle_after_sha256",
        ):
            with self.subTest(key=key):
                bundles = valid_bundles()
                self._delete(
                    bundles,
                    "flutter_pending_start_cancelled_stopped",
                    key,
                )

                completed = self._run(bundles)

                self.assertEqual(1, completed.returncode)
                self.assertIn(f"omitted non-empty evidence: {PREFIX}{key}", completed.stderr)

    def test_rejects_persistent_browser_chooser_evidence(self) -> None:
        bundles = valid_bundles()
        stage = "cycle_1_browser_baidu_page_render_success"
        for key, value in (
            ("browser_launch_route", "system_resolver_just_once"),
            ("browser_chooser_action", "app_label_then_just_once"),
            ("browser_chooser_persistence", "default_changed"),
            ("browser_resolver_identity_sha256", "a" * 64),
            ("browser_chooser_target_label_sha256", "b" * 64),
            ("browser_chooser_just_once_label_sha256", "c" * 64),
        ):
            self._mutate(bundles, stage, key, value)

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn("expected 'resolver_component_unchanged'", completed.stderr)

    def test_rejects_www_example_com_page_false_positive(self) -> None:
        bundles = valid_bundles()
        self._mutate(
            bundles,
            "cycle_1_browser_baidu_page_render_success",
            "browser_domain",
            "www.example.com",
        )

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn("expected 'www.baidu.com'", completed.stderr)

    def test_rejects_diagnostics_input_text_without_independent_result(self) -> None:
        bundles = valid_bundles()
        self._mutate(
            bundles,
            "cycle_1_flutter_diagnostics_domains_visible",
            "diagnostics_filter_baidu_result_visible",
            "false",
        )

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn(
            "diagnostics filter did not prove www.baidu.com in its independent result subtree",
            completed.stderr,
        )

    def test_rejects_diagnostics_domain_echo_without_observation(self) -> None:
        bundles = valid_bundles()
        self._mutate(
            bundles,
            "cycle_1_flutter_diagnostics_domains_visible",
            "diagnostics_filter_baidu_observation_count",
            "0",
        )

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn(
            "www.baidu.com result subtree has no filtered observation",
            completed.stderr,
        )

    def test_rejects_diagnostics_filter_scope_or_switch_instability(self) -> None:
        mutations = (
            (
                "diagnostics_filter_action",
                "ACTION_CLICK",
                "expected 'ACTION_SET_TEXT'",
            ),
            (
                "diagnostics_filter_results_semantics_id",
                "netpilot.diagnostics.runtime_filter",
                "expected 'netpilot.diagnostics.runtime_filter_results'",
            ),
            (
                "diagnostics_filter_summary_semantics_id",
                "netpilot.diagnostics.runtime_filter_results",
                "expected 'netpilot.diagnostics.runtime_filter_summary'",
            ),
            (
                "diagnostics_filter_observation_semantics_id",
                "netpilot.diagnostics.runtime_filter_results",
                "expected 'netpilot.diagnostics.runtime_filter_observation'",
            ),
            (
                "diagnostics_filter_google_query",
                "www.example.com",
                "expected 'www.google.com'",
            ),
            (
                "diagnostics_filter_google_result_sha256",
                "not-a-hash",
                "non-canonical SHA-256",
            ),
            (
                "diagnostics_filter_baidu_exact_host_visible",
                "false",
                "expected 'true'",
            ),
            (
                "diagnostics_filter_google_exact_host_visible",
                "false",
                "expected 'true'",
            ),
            (
                "diagnostics_filter_input_excluded_from_results",
                "false",
                "expected 'true'",
            ),
            (
                "diagnostics_filter_clear_count",
                "1",
                "expected '2'",
            ),
            (
                "diagnostics_filter_switch_stable",
                "false",
                "expected 'true'",
            ),
        )
        for key, value, expected_error in mutations:
            with self.subTest(key=key):
                bundles = valid_bundles()
                self._mutate(
                    bundles,
                    "cycle_2_flutter_diagnostics_domains_visible",
                    key,
                    value,
                )

                completed = self._run(bundles)

                self.assertEqual(1, completed.returncode)
                self.assertIn(expected_error, completed.stderr)

    def test_rejects_unsupported_system_picker_package(self) -> None:
        bundles = valid_bundles()
        for stage in (
            "system_picker_import_cancelled_zero_profiles",
            "system_picker_import_confirmed_one_profile",
            "system_picker_diagnostics_export_verified",
        ):
            self._mutate(
                bundles,
                stage,
                "system_picker_package",
                "com.example.filepicker",
            )

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn("unsupported system picker package", completed.stderr)

    def test_rejects_unapproved_diagnostics_export_filename(self) -> None:
        bundles = valid_bundles()
        self._mutate(
            bundles,
            "system_picker_diagnostics_export_verified",
            "export_file_name",
            "netpilot-diagnostics-20260719-171918.log",
        )

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn("audited provider display name", completed.stderr)

    def test_accepts_non_coloros_direct_filename_export_evidence(self) -> None:
        bundles = valid_bundles()
        for stage in (
            "system_picker_import_cancelled_zero_profiles",
            "system_picker_import_confirmed_one_profile",
            "system_picker_diagnostics_export_verified",
        ):
            self._mutate(
                bundles,
                stage,
                "system_picker_package",
                "com.android.documentsui",
            )
        export_stage = "system_picker_diagnostics_export_verified"
        for key, value in (
            ("system_picker_flow", "direct_filename"),
            ("location_click_count", "0"),
            ("visible_file_name", "netpilot-diagnostics-20260719-171918.txt"),
            ("hidden_extension_policy", "none"),
            ("export_file_name", "netpilot-diagnostics-20260719-171918.txt"),
            (
                "actual_document_display_name",
                "netpilot-diagnostics-20260719-171918.txt",
            ),
            ("provider_name_normalization", "exact_manifest"),
        ):
            self._mutate(bundles, export_stage, key, value)

        completed = self._run(bundles)

        self.assertEqual(0, completed.returncode, completed.stderr)

    def test_accepts_api29_exact_row_id_creation_fence(self) -> None:
        bundles = valid_bundles()
        stage = "system_picker_diagnostics_export_verified"
        self._mutate(
            bundles,
            stage,
            "exact_callback_row_creation_fence_kind",
            "row_id_after_max_baseline",
        )
        self._mutate(
            bundles,
            stage,
            "exact_callback_row_verification",
            "canonical_identity_row_id_fence_name_size_sha256",
        )

        completed = self._run(bundles)

        self.assertEqual(0, completed.returncode, completed.stderr)

    def test_rejects_incomplete_or_inconsistent_export_closure_evidence(self) -> None:
        mutations = (
            ("export_request_identity_sha256", "not-a-hash", "non-canonical SHA-256"),
            ("new_export_receipt_count", "2", "expected '1'"),
            (
                "system_picker_flow",
                "direct_filename",
                "did not prove location_then_filename flow",
            ),
            (
                "location_click_count",
                "0",
                "did not click one exact save location",
            ),
            (
                "visible_file_name",
                "netpilot-diagnostics-20260719-171918.txt",
                "visible filename differs",
            ),
            (
                "hidden_extension_policy",
                "none",
                "did not prove the controlled requested-name suffix",
            ),
            ("save_click_count", "0", "expected '1'"),
            ("overwrite_prompt_seen", "true", "expected 'false'"),
            ("picker_return_confirmed", "false", "expected 'true'"),
            (
                "requested_file_name",
                "netpilot-diagnostics-20260719-171919.txt",
                "outside the audited text/plain policy",
            ),
            (
                "actual_document_display_name",
                "netpilot-diagnostics-20260719-171918 (1).txt",
                "receipt filename differs",
            ),
            (
                "actual_display_name_matches_receipt",
                "false",
                "expected 'true'",
            ),
            (
                "provider_name_normalization",
                "exact_manifest",
                "normalization evidence is inconsistent",
            ),
            ("export_uri_identity_sha256", "not-a-hash", "non-canonical SHA-256"),
            ("cleanup_uri_identity_sha256", "not-a-hash", "non-canonical SHA-256"),
            ("callback_mapped_media_uri_count", "2", "expected '1'"),
            (
                "callback_cleanup_checkpoint",
                "missing",
                "expected 'callback_uri_exact_media_uri_persisted_before_name'",
            ),
            (
                "exact_callback_row_query_count",
                "0",
                "non-canonical positive integer",
            ),
            (
                "exact_callback_row_identity",
                "external:7932",
                "canonical exact callback MediaStore row identity",
            ),
            (
                "exact_callback_row_generation_added",
                "0",
                "non-canonical positive integer",
            ),
            (
                "exact_callback_row_creation_fence_kind",
                "timestamp",
                "unsupported MediaStore creation fence",
            ),
            (
                "exact_callback_row_generation_after_baseline",
                "false",
                "expected 'true'",
            ),
            (
                "exact_callback_row_publish_state",
                "pending",
                "expected 'published_non_pending'",
            ),
            (
                "exact_callback_row_verification",
                "collection_unique",
                "expected 'canonical_identity_generation_name_size_sha256'",
            ),
            (
                "export_cleanup_strategy",
                "callback_uri_delete",
                "expected 'callback_mapped_mediastore_uri'",
            ),
            ("callback_to_media_uri_match", "false", "expected 'true'"),
            (
                "callback_uri_unavailable_after_delete",
                "false",
                "expected 'true'",
            ),
            ("preexisting_document_deleted_count", "1", "expected '0'"),
        )
        for key, value, expected_error in mutations:
            with self.subTest(key=key):
                bundles = valid_bundles()
                self._mutate(
                    bundles,
                    "system_picker_diagnostics_export_verified",
                    key,
                    value,
                )

                completed = self._run(bundles)

                self.assertEqual(1, completed.returncode)
                self.assertIn(expected_error, completed.stderr)

    def test_rejects_different_allowed_actual_picker_for_export(self) -> None:
        bundles = valid_bundles()
        self._mutate(
            bundles,
            "system_picker_diagnostics_export_verified",
            "system_picker_package",
            "com.android.documentsui",
        )

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn("export used a different system picker package", completed.stderr)

    def test_rejects_reused_browser_request_fingerprint(self) -> None:
        bundles = valid_bundles()
        self._mutate(
            bundles,
            "cycle_2_browser_google_page_render_success",
            "browser_request_fingerprint",
            "9" * 64,
        )

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn("reused a request fingerprint", completed.stderr)

    def test_rejects_browser_chrome_text_without_web_content_scope(self) -> None:
        bundles = valid_bundles()
        self._mutate(
            bundles,
            "cycle_1_browser_google_page_render_success",
            "browser_web_content_only",
            "false",
        )

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn("expected 'true'", completed.stderr)

    def test_rejects_retained_diagnostics_export_document(self) -> None:
        bundles = valid_bundles()
        self._mutate(
            bundles,
            "system_picker_diagnostics_export_verified",
            "export_document_deleted",
            "false",
        )

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn("expected 'true'", completed.stderr)

    def test_rejects_observation_for_wrong_domain(self) -> None:
        bundles = valid_bundles()
        self._mutate(
            bundles,
            "cycle_2_browser_google_exact_observation",
            "observation_host",
            "www.example.com",
        )

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn("observation is not bound to www.google.com", completed.stderr)

    def test_rejects_non_https_destination_port(self) -> None:
        bundles = valid_bundles()
        self._mutate(
            bundles,
            "cycle_1_browser_google_exact_observation",
            "observation_destination",
            "203.0.113.8:80",
        )

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn("destination port 443", completed.stderr)

    def test_rejects_duplicate_evidence_key_in_one_bundle(self) -> None:
        bundles = valid_bundles()
        for stage, values in bundles:
            if stage == "cycle_1_browser_baidu_page_render_success":
                values.append(("browser_domain", "www.baidu.com"))
                break

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn("duplicates key", completed.stderr)

    def test_rejects_stage_without_code_2_bundle(self) -> None:
        bundles = valid_bundles()
        del bundles[8]

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn("stage sequence mismatch", completed.stderr)

    def test_allows_reused_observation_identity_with_unique_request_progress(self) -> None:
        bundles = valid_bundles()
        self._mutate(
            bundles,
            "cycle_2_browser_baidu_exact_observation",
            "observation_id_sha256",
            "1" * 64,
        )

        completed = self._run(bundles)

        self.assertEqual(0, completed.returncode, completed.stderr)

    def test_allows_existing_identity_with_monotonic_download_progress(self) -> None:
        bundles = valid_bundles()
        stage = "cycle_1_browser_google_exact_observation"
        for key, value in (
            ("observation_progress_kind", "existing_identity_download_progress"),
            ("observation_baseline_created_unix_seconds", "1784449738"),
            ("observation_baseline_observed_unix_seconds", "1784449738"),
            ("observation_baseline_upload_bytes", "256"),
            ("observation_upload_delta_bytes", "256"),
            ("observation_baseline_download_bytes", "1024"),
            ("observation_download_delta_bytes", "1024"),
        ):
            self._mutate(bundles, stage, key, value)

        completed = self._run(bundles)

        self.assertEqual(0, completed.returncode, completed.stderr)

    def test_rejects_reused_request_progress_witness(self) -> None:
        bundles = valid_bundles()
        self._mutate(
            bundles,
            "cycle_2_browser_baidu_exact_observation",
            "observation_progress_witness_sha256",
            "5" * 64,
        )

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn("reused a request-progress witness", completed.stderr)

    def test_rejects_observation_not_bound_to_page_request(self) -> None:
        bundles = valid_bundles()
        self._mutate(
            bundles,
            "cycle_1_browser_google_exact_observation",
            "browser_request_fingerprint",
            "9" * 64,
        )

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn("not bound to its request-specific page-render stage", completed.stderr)

    def test_rejects_non_reconciling_observation_download_delta(self) -> None:
        bundles = valid_bundles()
        self._mutate(
            bundles,
            "cycle_1_browser_google_exact_observation",
            "observation_download_delta_bytes",
            "1024",
        )

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn("download delta does not reconcile", completed.stderr)

    def test_rejects_observation_that_predates_its_browser_request(self) -> None:
        bundles = valid_bundles()
        self._mutate(
            bundles,
            "cycle_1_browser_google_exact_observation",
            "observation_request_started_unix_seconds",
            "1784449740",
        )

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn("predates its browser request", completed.stderr)

    def test_rejects_artifact_cross_wiring_within_cycle(self) -> None:
        bundles = valid_bundles()
        self._mutate(
            bundles,
            "cycle_2_browser_google_exact_observation",
            "artifact_sha256",
            "f" * 64,
        )

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn("one exact applied artifact", completed.stderr)

    def test_rejects_cycle_2_session_reuse(self) -> None:
        bundles = valid_bundles()
        for stage in (
            "cycle_2_flutter_start_new_session",
            "cycle_2_browser_baidu_page_render_success",
            "cycle_2_browser_baidu_exact_observation",
            "cycle_2_browser_google_page_render_success",
            "cycle_2_browser_google_exact_observation",
            "cycle_2_flutter_diagnostics_domains_visible",
        ):
            self._mutate(bundles, stage, "session_generation", "5")
            self._mutate(bundles, stage, "session_identity_sha256", "5" * 64)

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn(
            "cycle 2 Flutter Start did not advance session generation exactly once",
            completed.stderr,
        )

    def test_rejects_unidentified_producer(self) -> None:
        bundles = valid_bundles()
        self._mutate(
            bundles,
            "cycle_1_browser_baidu_exact_observation",
            "producer_generation",
            "0",
        )

        completed = self._run(bundles)

        self.assertEqual(1, completed.returncode)
        self.assertIn("positive integer", completed.stderr)


if __name__ == "__main__":
    unittest.main()
