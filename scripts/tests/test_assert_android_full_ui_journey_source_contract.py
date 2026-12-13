from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[2]
CHECKER = ROOT / "scripts/assert_android_full_ui_journey_source_contract.py"
TEST_RELATIVE = Path(
    "ui/flutter/android/app/src/androidTest/kotlin/app/netpilot/android/"
    "FullPhysicalFlutterUiJourneyInstrumentedTest.kt"
)
FRAMEWORK_RELATIVE = Path(
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
    "AndroidFrameworkActivityRequestRuntime.kt"
)
GATE_RELATIVE = Path("scripts/android-physical-arm64-full-ui-journey.sh")
PRIVATE_YAML_SOURCE_RELATIVE = Path(
    "scripts/android_private_yaml_device_source.py"
)
LIVE_YAML_ASSET_RELATIVE = Path(
    "scripts/assert_android_live_yaml_test_asset.py"
)
DEVICE_UI_READY_RELATIVE = Path(
    "scripts/assert_android_device_ui_ready.py"
)
CLEANUP_RELATIVE = Path(
    "ui/flutter/android/app/src/androidTest/kotlin/app/netpilot/android/"
    "FullPhysicalUiJourneyCleanupInstrumentedTest.kt"
)
EVIDENCE_RELATIVE = Path("scripts/assert_android_full_ui_journey_evidence.py")
CLEANUP_EVIDENCE_RELATIVE = Path("scripts/assert_android_full_ui_cleanup_evidence.py")
FIXTURE_DOCUMENTS_RELATIVE = Path(
    "ui/flutter/android/app/src/androidTest/kotlin/app/netpilot/android/"
    "FullPhysicalUiFixtureDocuments.kt"
)
DIAGNOSTICS_PAGE_RELATIVE = Path(
    "ui/flutter/lib/diagnostics/diagnostics_page.dart"
)
RUNTIME_OBSERVATIONS_PANEL_RELATIVE = Path(
    "ui/flutter/lib/diagnostics/runtime_observations_panel.dart"
)
RUNTIME_OBSERVATION_MODEL_RELATIVE = Path(
    "ui/flutter/lib/diagnostics/runtime_observation_panel_model.dart"
)
APP_STRINGS_RELATIVE = Path("ui/flutter/lib/app_strings.dart")
DIAGNOSTIC_EXPORT_RELATIVE = Path(
    "ui/flutter/lib/diagnostics/diagnostic_export.dart"
)
DEBUG_MANIFEST_RELATIVE = Path(
    "ui/flutter/android/app/src/debug/AndroidManifest.xml"
)
MAIN_MANIFEST_RELATIVE = Path(
    "ui/flutter/android/app/src/main/AndroidManifest.xml"
)
PROFILE_MANIFEST_RELATIVE = Path(
    "ui/flutter/android/app/src/profile/AndroidManifest.xml"
)
RELEASE_MANIFEST_RELATIVE = Path(
    "ui/flutter/android/app/src/release/AndroidManifest.xml"
)
ANDROID_TEST_MANIFEST_RELATIVE = Path(
    "ui/flutter/android/app/src/androidTest/AndroidManifest.xml"
)


class AndroidFullUiJourneySourceContractTest(unittest.TestCase):
    def test_current_source_passes(self) -> None:
        completed = subprocess.run(
            [
                "python3",
                str(CHECKER),
                "--repo-root",
                str(ROOT),
            ],
            cwd=ROOT,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
        )

        self.assertEqual(0, completed.returncode, completed.stderr)
        self.assertIn("android_full_ui_journey_source_contract=passed", completed.stdout)
        self.assertIn(
            "android_full_ui_journey_browser_source=android_action_view_ui",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_browser_page_render_proof="
            "accessibility_site_feature_allowlist",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_browser_observation_progress="
            "new_identity_or_same_identity_download_delta",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_browser_resolver="
            "audited_package_label_then_just_once_persistence_unchanged",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_pending_start_cancel="
            "non_active_flutter_semantics_exact_successor_retry",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_flutter_control_readiness="
            "zero_clickable_wait_unique_fail_closed",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_pass_marker="
            "terminal_code_2_stage_bundle_exactly_once",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_shell_l4_probe_used=false",
            completed.stdout,
        )
        self.assertIn("android_full_ui_journey_export_launch_count=1", completed.stdout)
        self.assertIn(
            "android_full_ui_journey_picker_visibility=debug_target_uid_only",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_coloros_picker_search=exact_bounded_filename",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_coloros_search_category="
            "verified_query_with_all_category_or_exact_result",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_coloros_result_scan_guard="
            "same_root_category_or_unique_query_and_result",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_coloros_result_title="
            "exact_resource_id_crlf_soft_wrap_normalization",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_coloros_search_max_text_length=50",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_private_yaml_display_name_max_length=42",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_profile_picker_receipt="
            "op211_exact_name_size_sha256_completed",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_op126_preview="
            "exact_scroll_owner_bounded_visible_text_fail_fast_error",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_diagnostics_scroll="
            "exact_owner_transition_wait_refresh_clickable_"
            "exact_drained_coverage",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_diagnostics_domain_proof="
            "exact_filter_set_text_atomic_summary_exact_observation_"
            "clear_between_domains",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_diagnostics_result_punctuation=chinese_comma",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_diagnostics_export_filename="
            "immutable_requested_txt_provider_actual_display_name",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_coloros_export="
            "audited_two_stage_exact_all_files_stem_and_save",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_export_cleanup="
            "callback_checkpoint_exact_row_publication_identity_hash_bound",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_export_stage_evidence="
            "requested_actual_exact_callback_row_and_cleanup_closure",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_failure_cleanup_order="
            "test_runner_stop_then_grant_preserving_cleanup_then_target_stop",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_exit_screenshot="
            "explicit_primary_display_png_magic_verified",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_failure_scene="
            "pre_cleanup_primary_display_png_and_validated_uiautomator_hierarchy",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_private_yaml_source_chain="
            "device_helper_fixture_metadata_frozen_apk_cross_checked",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_private_yaml_device_revalidation="
            "frozen_metadata_requeried_before_install_journey_and_summary",
            completed.stdout,
        )
        self.assertIn(
            "android_full_ui_journey_device_ui_readiness="
            "physical_confirmed_then_awake_unlocked_before_mutation",
            completed.stdout,
        )
        self.assertIn("android_full_ui_journey_stage_count=22", completed.stdout)

    def test_diagnostics_export_explicitly_selects_full_evidence(self) -> None:
        source = (ROOT / TEST_RELATIVE).read_text(encoding="utf-8")
        acceptance = source.split(
            "fun privateYamlSystemPickerPreviewConsentBrowserRestartAndExportStayOneJourney()",
            1,
        )[1].split("private fun requireDedicatedInvocationOrSkipBroadSuite", 1)[0]

        self.assertIn(
            '"netpilot.diagnostics.export.full_connection_evidence"',
            source,
        )
        self.assertEqual(
            1,
            acceptance.count("semanticsID = EXPORT_DIAGNOSTICS_FULL_EVIDENCE_ID"),
        )
        export_action = acceptance.index("semanticsID = EXPORT_DIAGNOSTICS_ID")
        full_evidence_choice = acceptance.index(
            "semanticsID = EXPORT_DIAGNOSTICS_FULL_EVIDENCE_ID"
        )
        op210_manifest = acceptance.index(
            "awaitExactDiagnosticsExportManifest(existingExportRefs)"
        )
        self.assertLess(export_action, full_evidence_choice)
        self.assertLess(full_evidence_choice, op210_manifest)
        self.assertIn(
            '"\\ndiagnostics_export_evidence_level='
            '$DIAGNOSTICS_EXPORT_FULL_EVIDENCE_LEVEL\\n"',
            source,
        )
        self.assertIn(
            '"diagnostics_export_evidence_level" to\n'
            "                            DIAGNOSTICS_EXPORT_FULL_EVIDENCE_LEVEL",
            acceptance,
        )

        evidence_contract = (ROOT / EVIDENCE_RELATIVE).read_text(encoding="utf-8")
        self.assertIn(
            '"diagnostics_export_evidence_level",\n'
            '        "full_connection_evidence",',
            evidence_contract,
        )

    def test_flutter_control_click_waits_for_transient_disabled_state(
        self,
    ) -> None:
        source = (ROOT / TEST_RELATIVE).read_text(encoding="utf-8")

        self.assertIn(
            "private fun uniqueClickableActionOrNull(",
            source,
        )
        self.assertIn("if (actions.size > 1)", source)
        self.assertIn("return actions.singleOrNull()", source)
        self.assertNotIn("if (actions.size != 1)", source)
        self.assertIn(
            "val action = uniqueClickableActionOrNull(",
            source,
        )
        self.assertIn(
            "if (action != null &&\n"
            "                        action.performAction("
            "AccessibilityNodeInfo.ACTION_CLICK)\n"
            "                    )",
            source,
        )
        self.assertIn(
            "SystemClock.sleep(POLL_INTERVAL_MS)\n"
            "                    continue",
            source,
        )

        _, repo = self._copied_repo()
        test = repo / TEST_RELATIVE
        copied = test.read_text(encoding="utf-8")
        guarded = (
            "private fun uniqueClickableActionOrNull(\n"
            "        actions: List<AccessibilityNodeInfo>,\n"
            "        description: String,\n"
            "    ): AccessibilityNodeInfo? {\n"
            "        if (actions.size > 1) {"
        )
        self.assertIn(guarded, copied)
        test.write_text(
            copied.replace(
                guarded,
                guarded.replace(
                    "if (actions.size > 1)",
                    "if (actions.size != 1)",
                ),
                1,
            ),
            encoding="utf-8",
        )

        completed = self._run(repo)

        self.assertEqual(2, completed.returncode)
        self.assertIn(
            "Flutter semantic control readiness wait",
            completed.stderr,
        )

    def test_rejects_non_instrumentation_or_ambiguous_pass_markers(self) -> None:
        test_mutations = (
            (
                '"journey" to "passed",',
                '"journey" to "complete",',
            ),
            (
                '"journey" to "passed",',
                '"journey" to "passed",\n                        "journey" to "passed",',
            ),
            (
                "stage = STAGE_DIAGNOSTICS_EXPORTED,",
                "stage = STAGE_FINAL_FLUTTER_STOPPED,",
            ),
            (
                'putString("$STAGE_VALUE_PREFIX$key", value.take(MAX_STAGE_VALUE_LENGTH))',
                'putString(key, value.take(MAX_STAGE_VALUE_LENGTH))',
            ),
            (
                'const val STAGE_VALUE_PREFIX = "netpilot_full_physical_ui_"',
                'const val STAGE_VALUE_PREFIX = "netpilot_full_ui_"',
            ),
        )
        for original, replacement in test_mutations:
            with self.subTest(original=original):
                _, repo = self._copied_repo()
                test = repo / TEST_RELATIVE
                source = test.read_text(encoding="utf-8")
                self.assertIn(original, source)
                test.write_text(
                    source.replace(original, replacement, 1),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(
                    "instrumented journey",
                    completed.stderr,
                )

        gate_mutations = (
            (
                'PASS_STATUS_LINE="INSTRUMENTATION_STATUS: '
                'netpilot_full_physical_ui_journey=passed"',
                'PASS_STATUS_LINE="netpilot_full_physical_ui_journey=passed"',
            ),
            (
                'if [[ "$pass_status_count" != "1" ]]; then',
                'if [[ "$pass_status_count" == "0" ]]; then',
            ),
        )
        for original, replacement in gate_mutations:
            with self.subTest(original=original):
                _, repo = self._copied_repo()
                gate = repo / GATE_RELATIVE
                source = gate.read_text(encoding="utf-8")
                self.assertIn(original, source)
                gate.write_text(
                    source.replace(original, replacement, 1),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(
                    "host exact instrumentation pass status",
                    completed.stderr,
                )

        evidence_mutations = (
            (
                'JOURNEY_KEY = f"{VALUE_PREFIX}journey"',
                'JOURNEY_KEY = "journey"',
            ),
            (
                '_require_exact(journey_bundle, "journey", "passed")',
                '_require_exact(journey_bundle, "journey", "complete")',
            ),
        )
        for original, replacement in evidence_mutations:
            with self.subTest(original=original):
                _, repo = self._copied_repo()
                evidence = repo / EVIDENCE_RELATIVE
                source = evidence.read_text(encoding="utf-8")
                self.assertIn(original, source)
                evidence.write_text(
                    source.replace(original, replacement, 1),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn("structured evidence checker", completed.stderr)

    def test_rejects_flutter_cancel_and_non_persistent_browser_mutations(self) -> None:
        mutations = (
            (
                "            clickFlutterWindowControl(\n",
                "            awaitFlutterWindowControl(\n",
                "rendered Flutter pending-Start cancellation acceptance",
            ),
            (
                '"stale_framework_consent_closed" to "true"',
                '"stale_framework_consent_closed" to "false"',
                "rendered Flutter pending-Start cancellation acceptance",
            ),
            (
                "val afterLifecycle = stoppedAfterStaleFrameworkCallback.lifecycle",
                "val afterLifecycle = flutterCancelledLifecycle",
                "stale VPN callback complete durable lifecycle acceptance",
            ),
            (
                "sha256Hex(afterLifecycle.toByteArray())",
                "flutterCancelledLifecycleSHA256",
                "stale VPN callback complete durable lifecycle acceptance",
            ),
            (
                "browser chooser Just once changed the persisted resolver package",
                "browser chooser selection accepted a changed resolver package",
                "instrumented journey",
            ),
            (
                "expectedLabels = BROWSER_JUST_ONCE_LABELS",
                "expectedLabels = BROWSER_ALWAYS_LABELS",
                "instrumented journey",
            ),
        )
        for original, replacement, expected_error in mutations:
            with self.subTest(original=original):
                _, repo = self._copied_repo()
                test = repo / TEST_RELATIVE
                source = test.read_text(encoding="utf-8")
                self.assertIn(original, source)
                test.write_text(
                    source.replace(original, replacement, 1),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(expected_error, completed.stderr)

    def test_rejects_exact_runtime_coverage_contract_drift(self) -> None:
        mutations = (
            (
                "hasExactDrainedRuntimeEvidenceCoverage(text)",
                "hasBoundedFullRuntimeEvidenceCoverage(text)",
                "runtime diagnostics refresh acceptance",
            ),
            (
                "exactObservations >= 2L",
                "exactObservations >= 1L",
                "runtime diagnostics exact drained Core coverage acceptance",
            ),
            (
                "if (matches.size > 1) {\n"
                "            throw AssertionError(\n"
                '                "Flutter runtime connection panel exposed ambiguous Core coverage',
                "if (matches.size > 2) {\n"
                "            throw AssertionError(\n"
                '                "Flutter runtime connection panel exposed ambiguous Core coverage',
                "runtime diagnostics exact drained Core coverage acceptance",
            ),
            (
                "invalid exact drained Core coverage counts",
                "invalid exact Core coverage counts",
                "runtime diagnostics exact drained Core coverage acceptance",
            ),
            (
                r"当前连接已完整读取：\s*(\d+)",
                r"当前连接已读取：\s*(\d+)",
                "runtime diagnostics localized exact drained Core coverage patterns",
            ),
            (
                r"条测试样本。(?=\r?\n|$)",
                r"条测试样本[。.]?",
                "runtime diagnostics localized exact drained Core coverage patterns",
            ),
            (
                r"test\s+samples\.(?=\r?\n|$)",
                r"test\s+samples\.?",
                "runtime diagnostics localized exact drained Core coverage patterns",
            ),
        )
        for original, replacement, expected_error in mutations:
            with self.subTest(original=original):
                _, repo = self._copied_repo()
                test = repo / TEST_RELATIVE
                source = test.read_text(encoding="utf-8")
                self.assertIn(original, source)
                test.write_text(
                    source.replace(original, replacement, 1),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(expected_error, completed.stderr)

        string_mutations = (
            (
                "当前连接已完整读取：$scopedObservations 条连接记录、$scopedSamples 条测试样本。",
                "当前连接已读取：$scopedObservations 条连接记录、$scopedSamples 条测试样本。",
            ),
            (
                "final exact = exactObservations && exactMetricSamples;",
                "final exact = exactObservations || exactMetricSamples;",
            ),
        )
        for original, replacement in string_mutations:
            with self.subTest(original=original):
                _, repo = self._copied_repo()
                strings = repo / APP_STRINGS_RELATIVE
                source = strings.read_text(encoding="utf-8")
                self.assertIn(original, source)
                strings.write_text(
                    source.replace(original, replacement, 1),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(
                    "AppStrings localized exact-owner Core coverage",
                    completed.stderr,
                )

        _, repo = self._copied_repo()
        panel = repo / RUNTIME_OBSERVATIONS_PANEL_RELATIVE
        source = panel.read_text(encoding="utf-8")
        original = ".metricSampleCoverage.exactOwnerRetainedWindowComplete"
        self.assertIn(original, source)
        panel.write_text(
            source.replace(original, ".metricSampleCoverage.isExactOwnerSnapshot", 1),
            encoding="utf-8",
        )

        completed = self._run(repo)

        self.assertEqual(2, completed.returncode)
        self.assertIn(
            "RuntimeObservationsPanel exact-owner Core coverage projection",
            completed.stderr,
        )

    def test_observation_evidence_structure_accepts_formatting_and_comments(self) -> None:
        _, repo = self._copied_repo()
        panel = repo / RUNTIME_OBSERVATIONS_PANEL_RELATIVE
        source = panel.read_text(encoding="utf-8")
        mutations = (
            ("final identifier = _runtimeObservationSemanticsIdentifier(observation);", "final identifier /* owner */ =\n _runtimeObservationSemanticsIdentifier ( observation );"),
            ("label: [\n            title,\n            summarySemantics,\n            if (observation.actionableFailure) t.suspectConnections,\n          ].join('\\n')", "label /* summary */ : [ title , summarySemantics , if ( observation.actionableFailure ) t.suspectConnections , ]\n .join ( '\\n' )"),
            ("SelectableText(details.join('\\n'))", "SelectableText ( details . join ( '\\n' ) )"),
            ("final title = observation.host.isNotEmpty\n        ? observation.host", "final title = observation . host . isNotEmpty /* host first */\n ? observation . host"),
        )
        for original, replacement in mutations:
            self.assertIn(original, source)
            source = source.replace(original, replacement, 1)
        panel.write_text(source, encoding="utf-8")
        completed = self._run(repo)
        self.assertEqual(0, completed.returncode, completed.stderr)

    def test_observation_evidence_cannot_borrow_owner_from_comments_or_siblings(self) -> None:
        for replacement in (
            "container: false, // container: true",
            "container: false, child: Semantics(container: true),",
        ):
            with self.subTest(replacement=replacement):
                _, repo = self._copied_repo()
                panel = repo / RUNTIME_OBSERVATIONS_PANEL_RELATIVE
                source = panel.read_text(encoding="utf-8")
                start = source.index("class _RuntimeObservationTile")
                before, tile = source[:start], source[start:]
                self.assertIn("container: true,", tile)
                tile = tile.replace("container: true,", replacement, 1)
                panel.write_text(before + tile, encoding="utf-8")
                completed = self._run(repo)
                self.assertEqual(2, completed.returncode)
                self.assertIn("exact Android accessibility title boundary", completed.stderr)

    def test_disclosure_requires_real_toggle_and_accessible_independent_details(self) -> None:
        mutations = (
            ("expanded: _expanded,", "expanded: false,"),
            ("onTap: _toggle,\n              leading:", "onTap: null,\n              leading:"),
            ("identifier: detailsIdentifier,", "identifier: detailsIdentifier, excludeSemantics: true,"),
            ("if (_expanded)\n          Semantics(", "if (!_expanded)\n          Semantics("),
            ("SelectableText(details.join('\\n'))", "ExcludeSemantics(child: SelectableText(details.join('\\n')))"),
            ("SelectableText(details.join('\\n'))", "Offstage(offstage: true, child: SelectableText(details.join('\\n')))"),
            ("onPressed: () => widget.onReviewAndAddRule(ruleDraft)", "onPressed: null"),
        )
        for original, replacement in mutations:
            with self.subTest(original=original, replacement=replacement):
                _, repo = self._copied_repo()
                panel = repo / RUNTIME_OBSERVATIONS_PANEL_RELATIVE
                source = panel.read_text(encoding="utf-8")
                self.assertIn(original, source)
                panel.write_text(source.replace(original, replacement, 1), encoding="utf-8")
                completed = self._run(repo)
                self.assertEqual(2, completed.returncode)
                self.assertIn("RuntimeObservation exact Android accessibility title boundary", completed.stderr)

    def test_rejects_disconnected_observation_titles_and_resolved_route_details(self) -> None:
        mutations = (
            (
                RUNTIME_OBSERVATIONS_PANEL_RELATIVE,
                "final title = observation.host.isNotEmpty\n        ? observation.host",
                "final title = observation.host.isNotEmpty\n        ? observation.destination",
                "exact Android accessibility title boundary",
            ),
            (
                RUNTIME_OBSERVATIONS_PANEL_RELATIVE,
                "label: [\n            title,\n            summarySemantics,\n            if (observation.actionableFailure) t.suspectConnections,\n          ].join('\\n')",
                "label: ([title, ...details]).join('\\n')",
                "exact Android accessibility title boundary",
            ),
            (
                RUNTIME_OBSERVATIONS_PANEL_RELATIVE,
                "if (observation.actionableFailure) t.suspectConnections",
                "if (observation.suspect) t.suspectConnections",
                "exact Android accessibility title boundary",
            ),
            (
                RUNTIME_OBSERVATIONS_PANEL_RELATIVE,
                "SelectableText(details.join('\\n'))",
                "SelectableText(observation.outbound)",
                "exact Android accessibility title boundary",
            ),
            (
                RUNTIME_OBSERVATIONS_PANEL_RELATIVE,
                "final resolvedPathHops = runtimeResolvedPathHops(observation);",
                "final resolvedPathHops = observation.chain;",
                "exact Android accessibility title boundary",
            ),
            (
                RUNTIME_OBSERVATIONS_PANEL_RELATIVE,
                "if (resolvedPathHops.isNotEmpty)",
                "if (observation.chain.isNotEmpty)",
                "exact Android accessibility title boundary",
            ),
            (
                RUNTIME_OBSERVATIONS_PANEL_RELATIVE,
                "${t.connectionChain}: ${resolvedPathHops.join(' → ')}",
                "${t.connectionChain}: ${observation.chain.join(' → ')}",
                "exact Android accessibility title boundary",
            ),
            (
                RUNTIME_OBSERVATION_MODEL_RELATIVE,
                "final reversedChain = observation.chain.reversed",
                "final reversedChain = observation.chain",
                "resolved route direction and duplicate boundary",
            ),
            (
                RUNTIME_OBSERVATION_MODEL_RELATIVE,
                "hops.last.toLowerCase() == normalized.toLowerCase()",
                "hops.last.toLowerCase() != normalized.toLowerCase()",
                "resolved route direction and duplicate boundary",
            ),
            (
                RUNTIME_OBSERVATION_MODEL_RELATIVE,
                "reversedChain.first.toLowerCase() !=",
                "reversedChain.first.toLowerCase() ==",
                "resolved route direction and duplicate boundary",
            ),
            (
                RUNTIME_OBSERVATIONS_PANEL_RELATIVE,
                "final host = observation.host.trim();",
                "final host = observation.chain.join(' → ');",
                "result-derived atomic host semantics",
            ),
            (
                RUNTIME_OBSERVATIONS_PANEL_RELATIVE,
                "final filterResultsHostLabel =\n"
                "        _runtimeObservationHostsSemanticsLabel(observations);",
                "final filterResultsHostLabel = _filterText;",
                "result-derived atomic host semantics",
            ),
        )
        for relative, original, replacement, expected in mutations:
            with self.subTest(relative=relative, original=original):
                _, repo = self._copied_repo()
                path = repo / relative
                source = path.read_text(encoding="utf-8")
                self.assertIn(original, source)
                path.write_text(source.replace(original, replacement, 1), encoding="utf-8")

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(expected, completed.stderr)

    def _copied_repo(self) -> tuple[tempfile.TemporaryDirectory[str], Path]:
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        repo = Path(temporary.name)
        for relative in (
            TEST_RELATIVE,
            FRAMEWORK_RELATIVE,
            GATE_RELATIVE,
            PRIVATE_YAML_SOURCE_RELATIVE,
            LIVE_YAML_ASSET_RELATIVE,
            DEVICE_UI_READY_RELATIVE,
            CLEANUP_RELATIVE,
            EVIDENCE_RELATIVE,
            CLEANUP_EVIDENCE_RELATIVE,
            FIXTURE_DOCUMENTS_RELATIVE,
            DIAGNOSTICS_PAGE_RELATIVE,
            RUNTIME_OBSERVATIONS_PANEL_RELATIVE,
            RUNTIME_OBSERVATION_MODEL_RELATIVE,
            APP_STRINGS_RELATIVE,
            DIAGNOSTIC_EXPORT_RELATIVE,
            DEBUG_MANIFEST_RELATIVE,
            MAIN_MANIFEST_RELATIVE,
            PROFILE_MANIFEST_RELATIVE,
            RELEASE_MANIFEST_RELATIVE,
            ANDROID_TEST_MANIFEST_RELATIVE,
        ):
            if not (ROOT / relative).is_file():
                continue
            destination = repo / relative
            destination.parent.mkdir(parents=True, exist_ok=True)
            shutil.copy2(ROOT / relative, destination)
        return temporary, repo

    def _run(self, repo: Path) -> subprocess.CompletedProcess[str]:
        return subprocess.run(
            ["python3", str(CHECKER), "--repo-root", str(repo)],
            cwd=ROOT,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
        )

    def test_rejects_private_yaml_helper_path_and_execution_order_mutations(
        self,
    ) -> None:
        mutations = (
            (
                'PRIVATE_YAML_SOURCE_TOOL="$REPO_ROOT/scripts/'
                'android_private_yaml_device_source.py"',
                'PRIVATE_YAML_SOURCE_TOOL="$REPO_ROOT/scripts/'
                'missing_private_yaml_device_source.py"',
                "must bind exactly one canonical private YAML device-source helper path",
            ),
            (
                'log "Validating the fail-closed source contract before any device mutation."',
                'log "Validating the fail-closed source contract before any device mutation."\n'
                'make -C "$REPO_ROOT" android-aar-arm64',
                "before every build, install, and pm clear operation",
            ),
        )
        for original, replacement, expected_error in mutations:
            with self.subTest(original=original):
                _, repo = self._copied_repo()
                gate = repo / GATE_RELATIVE
                source = gate.read_text(encoding="utf-8")
                self.assertIn(original, source)
                gate.write_text(
                    source.replace(original, replacement, 1),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(expected_error, completed.stderr)

    def test_rejects_device_ui_readiness_path_output_and_order_mutations(
        self,
    ) -> None:
        mutations = (
            (
                'DEVICE_UI_READY="$REPO_ROOT/scripts/'
                'assert_android_device_ui_ready.py"',
                'DEVICE_UI_READY="$REPO_ROOT/scripts/'
                'missing_android_device_ui_ready.py"',
                "canonical selected-device UI readiness helper path",
            ),
            (
                '--out "$OUT_DIR/device-ui-readiness-${phase}.txt"',
                '--out "$OUT_DIR/device-ui-readiness-unbound.txt"',
                "host gate selected-device UI readiness command",
            ),
        )
        for original, replacement, expected_error in mutations:
            with self.subTest(original=original):
                _, repo = self._copied_repo()
                gate = repo / GATE_RELATIVE
                source = gate.read_text(encoding="utf-8")
                self.assertIn(original, source)
                gate.write_text(
                    source.replace(original, replacement, 1),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(expected_error, completed.stderr)

        _, repo = self._copied_repo()
        gate = repo / GATE_RELATIVE
        source = gate.read_text(encoding="utf-8")
        readiness_line = "assert_device_ui_ready before-build\n"
        readiness_start = source.index(readiness_line)
        without_readiness = (
            source[:readiness_start]
            + source[readiness_start + len(readiness_line) :]
        )
        early_position = without_readiness.index(
            'log "Binding the run to one physical arm64 device and exact boot session."'
        )
        gate.write_text(
            without_readiness[:early_position]
            + readiness_line
            + without_readiness[early_position:],
            encoding="utf-8",
        )

        completed = self._run(repo)

        self.assertEqual(2, completed.returncode)
        self.assertIn(
            "UI readiness must run after the physical device contract",
            completed.stderr,
        )

        phase_mutations = (
            (
                "assert_device_ui_ready before-install",
                "assert_device_ui_ready missing-before-install",
                "exact selected-device UI readiness phase count for before-install",
            ),
            (
                "assert_device_ui_ready before-pm-clear",
                "assert_device_ui_ready missing-before-pm-clear",
                "exact selected-device UI readiness phase count for before-pm-clear",
            ),
            (
                "assert_device_ui_ready before-instrumentation",
                "assert_device_ui_ready missing-before-instrumentation",
                "exact selected-device UI readiness phase count for before-instrumentation",
            ),
        )
        for original, replacement, expected_error in phase_mutations:
            with self.subTest(original=original):
                _, repo = self._copied_repo()
                gate = repo / GATE_RELATIVE
                source = gate.read_text(encoding="utf-8")
                self.assertIn(original, source)
                gate.write_text(
                    source.replace(original, replacement, 1),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(expected_error, completed.stderr)

    def test_rejects_private_yaml_fixture_metadata_assignment_mutations(
        self,
    ) -> None:
        mutations = (
            (
                'FIXTURE_SHA256="$(private_yaml_source_value '
                'private_yaml_fixture_sha256)"',
                'FIXTURE_SHA256="$(sha256sum "$PRIVATE_YAML" | awk \'{print $1}\')"',
                "FIXTURE_SHA256 must have one empty declaration",
            ),
            (
                'FIXTURE_BYTES="$(private_yaml_source_value '
                'private_yaml_fixture_bytes)"',
                'FIXTURE_BYTES="$(wc -c <"$PRIVATE_YAML")"',
                "FIXTURE_BYTES must have one empty declaration",
            ),
        )
        for original, replacement, expected_error in mutations:
            with self.subTest(original=original):
                _, repo = self._copied_repo()
                gate = repo / GATE_RELATIVE
                source = gate.read_text(encoding="utf-8")
                self.assertIn(original, source)
                gate.write_text(
                    source.replace(original, replacement, 1),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(expected_error, completed.stderr)

    def test_rejects_private_yaml_local_and_live_asset_cross_check_mutations(
        self,
    ) -> None:
        mutations = (
            (
                GATE_RELATIVE,
                '--verify-local-evidence "$PRIVATE_YAML_SOURCE_EVIDENCE"',
                '--verify-local-evidence "$OUT_DIR/unbound-source-evidence.txt"',
                "revalidate the local fixture against frozen private YAML helper evidence",
            ),
            (
                GATE_RELATIVE,
                '--verify-device-evidence "$PRIVATE_YAML_SOURCE_EVIDENCE"',
                '--verify-device-evidence "$OUT_DIR/unbound-source-evidence.txt"',
                "revalidate the selected device YAML and local fixture",
            ),
            (
                GATE_RELATIVE,
                '--private-yaml-source-evidence "$PRIVATE_YAML_SOURCE_EVIDENCE"',
                '--private-yaml-source-evidence "$OUT_DIR/unbound-source-evidence.txt"',
                "host gate live YAML asset frozen metadata cross-check",
            ),
            (
                LIVE_YAML_ASSET_RELATIVE,
                "or fixture_sha256 != source_evidence.fixture_sha256",
                "or fixture_sha256 != source_evidence.device_sha256",
                "live YAML asset frozen source-metadata verifier",
            ),
            (
                PRIVATE_YAML_SOURCE_RELATIVE,
                "or device_sha256 != evidence.device_sha256",
                "or device_sha256 != evidence.fixture_sha256",
                "private YAML device-source helper",
            ),
        )
        for relative, original, replacement, expected_error in mutations:
            with self.subTest(relative=relative, original=original):
                _, repo = self._copied_repo()
                path = repo / relative
                source = path.read_text(encoding="utf-8")
                self.assertIn(original, source)
                path.write_text(
                    source.replace(original, replacement, 1),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(expected_error, completed.stderr)

    def test_rejects_device_yaml_revalidation_removal_or_late_install(
        self,
    ) -> None:
        mutations = (
            (
                'verify_private_yaml_device_binding \\\n'
                '        "$OUT_DIR/private-yaml-device-${checkpoint_name}.txt"',
                'verify_private_yaml_local_binding \\\n'
                '        "$OUT_DIR/private-yaml-local-${checkpoint_name}.txt"',
                "revalidate selected-device YAML before every frozen live-asset",
            ),
            (
                'verify_private_yaml_device_binding \\\n'
                '        "$OUT_DIR/private-yaml-device-after-aar-before-install.txt"\n'
                "    assert_device_ui_ready before-install\n"
                "    DEVICE_MUTATION_STARTED=1",
                "    assert_device_ui_ready before-install\n"
                "    DEVICE_MUTATION_STARTED=1\n"
                '    verify_private_yaml_device_binding \\\n'
                '        "$OUT_DIR/private-yaml-device-after-aar-before-install.txt"',
                "before installing APKs",
            ),
        )
        for original, replacement, expected_error in mutations:
            with self.subTest(original=original):
                _, repo = self._copied_repo()
                gate = repo / GATE_RELATIVE
                source = gate.read_text(encoding="utf-8")
                self.assertIn(original, source)
                gate.write_text(
                    source.replace(original, replacement, 1),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(expected_error, completed.stderr)

    def test_rejects_frozen_private_yaml_evidence_mutations(self) -> None:
        mutations = (
            (
                'cat "$PRIVATE_YAML_SOURCE_EVIDENCE"',
                'cat "$OUT_DIR/private-yaml-unbound.txt"',
                "frozen combined evidence must contain exactly one canonical build evidence",
            ),
            (
                'cmp -s "$FROZEN_CANONICAL_BUILD_EVIDENCE" "$BUILD_EVIDENCE"',
                'cmp -s "$FROZEN_CANONICAL_BUILD_EVIDENCE" '
                '"$FROZEN_CANONICAL_BUILD_EVIDENCE"',
                "host gate frozen canonical/private/combined drift verifier",
            ),
            (
                '"$PRIVATE_YAML_SOURCE_EVIDENCE_SHA256"',
                '"$FROZEN_BUILD_EVIDENCE_SHA256"',
                "host gate frozen canonical/private/combined drift verifier",
            ),
            (
                "Frozen combined evidence changed during the full UI journey.",
                "Frozen combined evidence was not checked.",
                "host gate frozen canonical/private/combined drift verifier",
            ),
        )
        for original, replacement, expected_error in mutations:
            with self.subTest(original=original):
                _, repo = self._copied_repo()
                gate = repo / GATE_RELATIVE
                source = gate.read_text(encoding="utf-8")
                self.assertIn(original, source)
                gate.write_text(
                    source.replace(original, replacement, 1),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(expected_error, completed.stderr)

    def test_rejects_duplicate_system_picker_export_launch(self) -> None:
        _, repo = self._copied_repo()
        framework = repo / FRAMEWORK_RELATIVE
        source = framework.read_text(encoding="utf-8")
        needle = "activity.startActivityForResult(intent, requestCode)"
        framework.write_text(
            source.replace(needle, f"{needle}\n            {needle}", 1),
            encoding="utf-8",
        )

        completed = self._run(repo)

        self.assertEqual(2, completed.returncode)
        self.assertIn("must launch ACTION_CREATE_DOCUMENT exactly once", completed.stderr)

    def test_rejects_two_stage_export_and_cleanup_safety_mutations(self) -> None:
        mutations = (
            (
                TEST_RELATIVE,
                "destinationClickAttempted = true",
                "destinationClickAttempted = false",
                "ColorOS two-stage diagnostics export destination",
            ),
            (
                TEST_RELATIVE,
                "receipt.ref.logicalID != expectedLogicalID",
                "receipt.ref.logicalID == expectedLogicalID",
                "exact diagnostics export completion receipt",
            ),
            (
                TEST_RELATIVE,
                '"picker_return_confirmed" to "true"',
                '"picker_return_confirmed" to "false"',
                "structured diagnostics export closure stage evidence",
            ),
            (
                TEST_RELATIVE,
                "newReceiptCount = candidates.size",
                "newReceiptCount = 0",
                "exact immutable diagnostics export manifest receipt",
            ),
            (
                FIXTURE_DOCUMENTS_RELATIVE,
                'private const val EXPORT_DISPLAY_NAME_SUFFIX = ".txt"',
                'private const val EXPORT_DISPLAY_NAME_SUFFIX = ".plain"',
                "physical UI export cleanup filename",
            ),
            (
                FIXTURE_DOCUMENTS_RELATIVE,
                ".remove(LEGACY_TRACKED_EXPORT_NAMES)",
                ".putStringSet(LEGACY_TRACKED_EXPORT_NAMES, emptySet())",
                "URI-only collision-safe diagnostics export cleanup",
            ),
            (
                EVIDENCE_RELATIVE,
                r'r"^netpilot-diagnostics-[0-9]{8}-[0-9]{6}\.txt$"',
                r'r"^netpilot-diagnostics-[0-9]{8}-[0-9]{6}\.plain$"',
                "structured diagnostics requested filename evidence",
            ),
            (
                FIXTURE_DOCUMENTS_RELATIVE,
                "return requireNotNull(MediaStore.getMediaUri(context, callbackUri))",
                "return callbackUri",
                "URI-only collision-safe diagnostics export cleanup",
            ),
            (
                FIXTURE_DOCUMENTS_RELATIVE,
                'fileName != "."',
                "true",
                "safe provider actual-name basename policy",
            ),
            (
                FIXTURE_DOCUMENTS_RELATIVE,
                'fileName != ".."',
                "true",
                "safe provider actual-name basename policy",
            ),
            (
                FIXTURE_DOCUMENTS_RELATIVE,
                r"\\u007f-\\u009f",
                r"\\u007f",
                "safe provider actual-name C0/C1 policy",
            ),
            (
                FIXTURE_DOCUMENTS_RELATIVE,
                "snapshot.identity == first.identity",
                "snapshot.identity != first.identity",
                "bounded exact callback MediaStore row publication",
            ),
            (
                FIXTURE_DOCUMENTS_RELATIVE,
                "check(rawCandidates.size == 1)",
                "check(rawCandidates.size <= 1)",
                "fail-closed persisted export cleanup obligation",
            ),
            (
                FIXTURE_DOCUMENTS_RELATIVE,
                "catch (_: FileNotFoundException)",
                "catch (_: Throwable)",
                "idempotent tracked callback URI retirement",
            ),
            (
                EVIDENCE_RELATIVE,
                "if exported_picker == COLOROS_SYSTEM_PICKER_PACKAGE:",
                "if exported_picker != COLOROS_SYSTEM_PICKER_PACKAGE:",
                "structured evidence checker",
            ),
            (
                EVIDENCE_RELATIVE,
                "schema=netpilot.android-full-ui-journey-evidence.v3",
                "schema=netpilot.android-full-ui-journey-evidence.v2",
                "structured evidence checker",
            ),
            (
                DIAGNOSTIC_EXPORT_RELATIVE,
                "${two(now.second)}.txt';",
                "${two(now.second)}.plain';",
                "production diagnostics export filename",
            ),
        )
        for relative, original, replacement, expected_error in mutations:
            with self.subTest(relative=relative, original=original):
                _, repo = self._copied_repo()
                path = repo / relative
                source = path.read_text(encoding="utf-8")
                self.assertIn(original, source)
                path.write_text(
                    source.replace(original, replacement, 1),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(expected_error, completed.stderr)

    def test_rejects_exact_row_publication_and_process_death_window_mutations(self) -> None:
        mutations = (
            (
                FIXTURE_DOCUMENTS_RELATIVE,
                "SystemClock.sleep(EXPORT_CALLBACK_UNAVAILABLE_POLL_INTERVAL_MS)",
                "Thread.yield()",
                "bounded exact callback MediaStore row publication",
            ),
            (
                FIXTURE_DOCUMENTS_RELATIVE,
                "did not become published and non-pending",
                "permanent pending accepted",
                "bounded exact callback MediaStore row publication",
            ),
            (
                FIXTURE_DOCUMENTS_RELATIVE,
                "snapshot.generationAdded == first.generationAdded",
                "snapshot.generationAdded != first.generationAdded",
                "bounded exact callback MediaStore row publication",
            ),
            (
                TEST_RELATIVE,
                "FullPhysicalUiFixtureDocuments.recordExportCallbackCleanupObligation(",
                "FullPhysicalUiFixtureDocuments.skipExportCallbackCleanupCheckpoint(",
                "manifest-bound collision-safe diagnostics export acceptance",
            ),
            (
                FIXTURE_DOCUMENTS_RELATIVE,
                ".putString(EXPORT_OBLIGATION_MEDIASTORE_URI, mediaStoreUri.toString())",
                ".remove(EXPORT_OBLIGATION_MEDIASTORE_URI)",
                "persisted exact callback row checkpoint before provider-name validation",
            ),
            (
                FIXTURE_DOCUMENTS_RELATIVE,
                'check(mediaStoreUri == null || mediaStoreUri.scheme == "content")',
                "check(mediaStoreUri == null)",
                "persisted export URI lowercase content scheme",
            ),
            (
                FIXTURE_DOCUMENTS_RELATIVE,
                "exportAttemptState(context) == EXPORT_ATTEMPT_STATE_NOT_ATTEMPTED",
                "exportAttemptState(context) != EXPORT_ATTEMPT_STATE_ACTIVE",
                "URI-only collision-safe diagnostics export cleanup",
            ),
        )
        for relative, original, replacement, expected_error in mutations:
            with self.subTest(relative=relative, original=original):
                _, repo = self._copied_repo()
                path = repo / relative
                source = path.read_text(encoding="utf-8")
                self.assertIn(original, source)
                path.write_text(
                    source.replace(original, replacement, 1),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(expected_error, completed.stderr)

    def test_rejects_shell_probe_substitution_for_browser_ui(self) -> None:
        _, repo = self._copied_repo()
        test = repo / TEST_RELATIVE
        source = test.read_text(encoding="utf-8")
        test.write_text(
            source.replace(
                "val request = buildBrowserSearchRequest(domain, cycle)",
                'Runtime.getRuntime().exec("ping www.baidu.com")\n'
                "        val request = buildBrowserSearchRequest(domain, cycle)",
                1,
            ),
            encoding="utf-8",
        )

        completed = self._run(repo)

        self.assertEqual(2, completed.returncode)
        self.assertIn("Runtime.getRuntime", completed.stderr)

    def test_rejects_second_main_app_clear(self) -> None:
        _, repo = self._copied_repo()
        gate = repo / GATE_RELATIVE
        source = gate.read_text(encoding="utf-8")
        needle = 'adb_shell pm clear "$PACKAGE_NAME"'
        gate.write_text(
            source.replace(needle, f"{needle}\n{needle}", 1),
            encoding="utf-8",
        )

        completed = self._run(repo)

        self.assertEqual(2, completed.returncode)
        self.assertIn("must clear main app state exactly once", completed.stderr)

    def test_rejects_exit_screenshot_without_explicit_display_id(self) -> None:
        _, repo = self._copied_repo()
        gate = repo / GATE_RELATIVE
        source = gate.read_text(encoding="utf-8")
        gate.write_text(
            source.replace(
                'screencap -d "$display_id" -p',
                "screencap -p",
                1,
            ),
            encoding="utf-8",
        )

        completed = self._run(repo)

        self.assertEqual(2, completed.returncode)
        self.assertIn(
            "fail-closed exit screenshot capture is missing required source token",
            completed.stderr,
        )

    def test_rejects_exit_screenshot_without_png_magic_verification(self) -> None:
        _, repo = self._copied_repo()
        gate = repo / GATE_RELATIVE
        source = gate.read_text(encoding="utf-8")
        gate.write_text(
            source.replace("89504e470d0a1a0a", "0000000000000000", 1),
            encoding="utf-8",
        )

        completed = self._run(repo)

        self.assertEqual(2, completed.returncode)
        self.assertIn(
            "fail-closed exit screenshot capture is missing required source token",
            completed.stderr,
        )

    def test_rejects_pre_cleanup_failure_scene_contract_mutations(self) -> None:
        mutations = (
            (
                "            capture_failure_scene || true\n"
                "            run_failure_cleanup_stop || true",
                "            run_failure_cleanup_stop || true\n"
                "            capture_failure_scene || true",
                "failure scene capture must precede force-stop cleanup",
            ),
            (
                "capture_failure_scene || true",
                "capture_failure_scene",
                "failure exit ordering is missing required source token",
            ),
            (
                'shell uiautomator dump "$remote_path"',
                'shell true "$remote_path"',
                "pre-cleanup UI hierarchy capture is missing required source token",
            ),
            (
                'shell rm -f "$remote_path"',
                'shell true "$remote_path"',
                "must make exactly two remote cleanup attempts",
            ),
            (
                '"$OUT_DIR/window-hierarchy-failure-before-cleanup.xml"',
                '"$OUT_DIR/screenshot-exit.png"',
                "pre-cleanup UI hierarchy capture is missing required source token",
            ),
            (
                'node.set(attribute, f"[redacted {attribute} chars={len(value)}]")',
                "node.set(attribute, value)",
                "pre-cleanup UI hierarchy capture is missing required source token",
            ),
        )
        for original, replacement, expected_error in mutations:
            with self.subTest(original=original):
                _, repo = self._copied_repo()
                gate = repo / GATE_RELATIVE
                source = gate.read_text(encoding="utf-8")
                self.assertIn(original, source)
                gate.write_text(
                    source.replace(original, replacement, 1),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(expected_error, completed.stderr)

    def test_rejects_binding_actual_picker_root_to_resolver_package(self) -> None:
        _, repo = self._copied_repo()
        test = repo / TEST_RELATIVE
        source = test.read_text(encoding="utf-8")
        needle = "if (packageName != resolvedPackage) {"
        self.assertIn(needle, source)
        test.write_text(
            source.replace(
                needle,
                "if (false) {",
                1,
            ),
            encoding="utf-8",
        )

        completed = self._run(repo)

        self.assertEqual(2, completed.returncode)
        self.assertIn(
            "audited picker package and Activity identity",
            completed.stderr,
        )

    def test_rejects_picker_visibility_missing_from_debug_target_manifest(self) -> None:
        _, repo = self._copied_repo()
        manifest = repo / DEBUG_MANIFEST_RELATIVE
        source = manifest.read_text(encoding="utf-8")
        manifest.write_text(
            source.replace(
                '<package android:name="com.coloros.filemanager" />',
                "",
                1,
            ),
            encoding="utf-8",
        )

        completed = self._run(repo)

        self.assertEqual(2, completed.returncode)
        self.assertIn("debug target-UID picker visibility", completed.stderr)

    def test_rejects_picker_visibility_leaked_into_main_manifest(self) -> None:
        _, repo = self._copied_repo()
        manifest = repo / MAIN_MANIFEST_RELATIVE
        source = manifest.read_text(encoding="utf-8")
        manifest.write_text(
            source.replace(
                "</manifest>",
                "    <queries>\n"
                '        <package android:name="com.coloros.filemanager" />\n'
                "    </queries>\n"
                "</manifest>",
                1,
            ),
            encoding="utf-8",
        )

        completed = self._run(repo)

        self.assertEqual(2, completed.returncode)
        self.assertIn("main manifest contains forbidden source token", completed.stderr)

    def test_rejects_picker_visibility_left_in_android_test_manifest(self) -> None:
        _, repo = self._copied_repo()
        manifest = repo / ANDROID_TEST_MANIFEST_RELATIVE
        source = manifest.read_text(encoding="utf-8")
        manifest.write_text(
            source.replace(
                "</manifest>",
                "    <queries>\n"
                '        <package android:name="com.coloros.filemanager" />\n'
                "    </queries>\n"
                "</manifest>",
                1,
            ),
            encoding="utf-8",
        )

        completed = self._run(repo)

        self.assertEqual(2, completed.returncode)
        self.assertIn("androidTest manifest contains forbidden source token", completed.stderr)

    def test_rejects_instrumentation_package_manager_visibility_query(self) -> None:
        _, repo = self._copied_repo()
        test = repo / TEST_RELATIVE
        source = test.read_text(encoding="utf-8")
        test.write_text(
            source.replace(
                "instrumentation.targetContext.packageManager",
                "instrumentation.context.packageManager",
                1,
            ),
            encoding="utf-8",
        )

        completed = self._run(repo)

        self.assertEqual(2, completed.returncode)
        self.assertIn("instrumentation.targetContext.packageManager", completed.stderr)

    def test_rejects_missing_final_structured_cleanup_verification(self) -> None:
        _, repo = self._copied_repo()
        gate = repo / GATE_RELATIVE
        source = gate.read_text(encoding="utf-8")
        needle = 'python3 "$CLEANUP_EVIDENCE_CONTRACT"'
        gate.write_text(
            source.replace(needle, 'python3 "$EVIDENCE_CONTRACT"', 1),
            encoding="utf-8",
        )

        completed = self._run(repo)

        self.assertEqual(2, completed.returncode)
        self.assertIn(
            "structurally verify both failure and final cleanup output",
            completed.stderr,
        )

    def test_rejects_browser_error_page_check_removal(self) -> None:
        _, repo = self._copied_repo()
        test = repo / TEST_RELATIVE
        source = test.read_text(encoding="utf-8")
        test.write_text(
            source.replace(
                'normalized.contains("err_")',
                'normalized.contains("disabled_err_marker")',
                1,
            ),
            encoding="utf-8",
        )

        completed = self._run(repo)

        self.assertEqual(2, completed.returncode)
        self.assertIn('normalized.contains("err_")', completed.stderr)

    def test_rejects_browser_error_recovery_contract_mutations(self) -> None:
        mutations = (
            (
                "error_then_clean_remains_recoverable",
                "                        return@mapNotNull null\n"
                "                    }\n"
                "                    if (!webContentText.contains(requestMarker))",
                "                        throw AssertionError(\"transient browser error\")\n"
                "                    }\n"
                "                    if (!webContentText.contains(requestMarker))",
            ),
            (
                "error_and_success_in_one_webview_is_rejected",
                "                        return@mapNotNull null\n"
                "                    }\n"
                "                    if (!webContentText.contains(requestMarker))",
                "                        Unit\n"
                "                    }\n"
                "                    if (!webContentText.contains(requestMarker))",
            ),
            (
                "cross_webview_current_error_and_clean_success_is_fenced",
                "if (!requestBoundAuditedErrorObserved)",
                "if (matchingWebContent.isNotEmpty())",
            ),
            (
                "stale_unbound_error_does_not_block_clean_success",
                "if (webContentText.contains(requestMarker))",
                "if (webContentText.isNotBlank())",
            ),
            (
                "request_bound_error_fence_resets_each_poll_round",
                "var requestBoundAuditedErrorObserved = false",
                "requestBoundAuditedErrorObserved = false",
            ),
            (
                "stale_success_without_current_request_marker_is_rejected",
                "if (!webContentText.contains(requestMarker)) return@mapNotNull null",
                "if (webContentText.isEmpty()) return@mapNotNull null",
            ),
            (
                "error_only_wait_reports_after_deadline",
                "val lastAuditedErrorSummary = lastAuditedError?.let { evidence ->",
                "val lastAuditedErrorSummary = null?.let { evidence ->",
            ),
            (
                "error_only_wait_keeps_hashed_evidence",
                "                lastAuditedErrorSummary,",
                "                \"audited error evidence discarded\",",
            ),
            (
                "specific_err_code_is_preserved",
                "BROWSER_ERROR_CODE_PATTERN.find(webContentText)",
                "null",
            ),
            (
                "specific_err_code_allows_digits",
                '"""\\bERR_[A-Z0-9_]+\\b"""',
                '"""\\bERR_[A-Z_]+\\b"""',
            ),
            (
                "ambiguous_clean_matches_fail",
                "if (matchingWebContent.size > 1)",
                "if (matchingWebContent.size > 2)",
            ),
        )
        for case, original, replacement in mutations:
            with self.subTest(case=case):
                _, repo = self._copied_repo()
                test = repo / TEST_RELATIVE
                source = test.read_text(encoding="utf-8")
                self.assertIn(original, source)
                test.write_text(
                    source.replace(original, replacement, 1),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(
                    "request-bound browser render recovery acceptance",
                    completed.stderr,
                )

    def test_rejects_zero_download_browser_observation_acceptance(self) -> None:
        _, repo = self._copied_repo()
        test = repo / TEST_RELATIVE
        source = test.read_text(encoding="utf-8")
        test.write_text(
            source.replace(
                "latestObservation.downloadBytes > 0L",
                "latestObservation.downloadBytes >= 0L",
                1,
            ),
            encoding="utf-8",
        )

        completed = self._run(repo)

        self.assertEqual(2, completed.returncode)
        self.assertIn("latestObservation.downloadBytes > 0L", completed.stderr)

    def test_rejects_non_increasing_reused_browser_observation_acceptance(self) -> None:
        _, repo = self._copied_repo()
        test = repo / TEST_RELATIVE
        source = test.read_text(encoding="utf-8")
        test.write_text(
            source.replace(
                "observation.downloadBytes <= baselineObservation.downloadBytes",
                "observation.downloadBytes < baselineObservation.downloadBytes",
                1,
            ),
            encoding="utf-8",
        )

        completed = self._run(repo)

        self.assertEqual(2, completed.returncode)
        self.assertIn(
            "observation.downloadBytes <= baselineObservation.downloadBytes",
            completed.stderr,
        )

    def test_rejects_coloros_exact_search_contract_mutations(self) -> None:
        mutations = (
            (
                "enterExactColorOsPickerSearch(",
                "enterUnboundedColorOsPickerSearch(",
                "must enter its exact search path exactly once",
            ),
            (
                '"com.coloros.filemanager:id/action_search"',
                '"com.coloros.filemanager:id/action_search_disabled"',
                "ColorOS exact picker constants",
            ),
            (
                '"com.coloros.filemanager:id/search_src_text"',
                '"com.coloros.filemanager:id/search_src_text_disabled"',
                "ColorOS exact picker constants",
            ),
            (
                "AccessibilityNodeInfo.ACTION_SET_TEXT",
                "AccessibilityNodeInfo.ACTION_CLICK",
                "must both expose and perform ACTION_SET_TEXT",
            ),
            (
                ".ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE",
                ".ACTION_ARGUMENT_SET_TEXT_DISABLED",
                "ColorOS exact picker search is missing required source token",
            ),
            (
                "lastText == displayName",
                "lastText.contains(displayName)",
                "ColorOS exact picker search confirmation is missing required source token",
            ),
            (
                "require(displayName.length <= COLOROS_SEARCH_MAX_TEXT_LENGTH)",
                "require(displayName.isNotEmpty())",
                "ColorOS exact picker selection is missing required source token",
            ),
            (
                '"全部"',
                '"全部文件"',
                "ColorOS exact picker constants",
            ),
            (
                '"压缩包"',
                '"归档"',
                "ColorOS exact picker constants",
            ),
            (
                "allFilesTabs.size > 1 || archiveTabs.size > 1",
                "allFilesTabs.size > 1 && archiveTabs.size > 1",
                "is missing required source token: "
                "allFilesTabs.size > 1 || archiveTabs.size > 1",
            ),
            (
                "allFilesTab.performAction(AccessibilityNodeInfo.ACTION_CLICK)",
                "allFilesTab.performAction(AccessibilityNodeInfo.ACTION_FOCUS)",
                "ColorOS 全部 exact search category is missing required source token",
            ),
        )
        for original, replacement, expected_error in mutations:
            with self.subTest(original=original):
                _, repo = self._copied_repo()
                test = repo / TEST_RELATIVE
                source = test.read_text(encoding="utf-8")
                self.assertIn(original, source)
                test.write_text(
                    source.replace(original, replacement, 1),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(expected_error, completed.stderr)

    def test_rejects_coloros_category_selection_before_query_is_verified(self) -> None:
        mutations = (
            (
                "        val searchFieldDeadline =",
                "        awaitColorOsSearchResultPage(uiAutomation, displayName)\n\n"
                "        val searchFieldDeadline =",
            ),
            (
                "                        awaitExactColorOsSearchText(",
                "                        "
                "awaitColorOsSearchResultPage(uiAutomation, displayName)\n"
                "                        awaitExactColorOsSearchText(",
            ),
        )
        for insertion, replacement in mutations:
            with self.subTest(insertion=insertion):
                _, repo = self._copied_repo()
                test = repo / TEST_RELATIVE
                source = test.read_text(encoding="utf-8")
                call = (
                    "                        "
                    "awaitColorOsSearchResultPage(uiAutomation, displayName)\n"
                )
                self.assertEqual(1, source.count(call))
                source = source.replace(call, "", 1)
                self.assertIn(insertion, source)
                test.write_text(
                    source.replace(insertion, replacement, 1),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(
                    "perform ACTION_SET_TEXT, verify the exact query, then verify",
                    completed.stderr,
                )

    def test_rejects_unbound_coloros_downloads_row_or_swipe(self) -> None:
        cases = (
            ("exactColorOsDownloadsRow", "check(folders.size <= 1)",
             "check(folders.size <= 2)", "ColorOS guarded Downloads transition"),
            ("exactColorOsDownloadsRow", "node.viewIdResourceName in folderIds",
             "true", "ColorOS guarded Downloads transition"),
            ("exactColorOsDownloadsRow", "node.text?.toString() in downloadNames",
             "true", "ColorOS guarded Downloads transition"),
            ("openColorOsDownloadsIfAvailable", "scanLimit && hasUniqueColorOsSearchControl(visible)",
             "scanLimit", "ColorOS guarded Downloads transition"),
            ("openColorOsDownloadsIfAvailable", "isExactColorOsResultTitle(it, displayName)",
             "true", "ColorOS guarded Downloads transition"),
            ("scrollColorOsFileList", "if (root.packageName?.toString() != COLOROS_SYSTEM_PICKER_PACKAGE) return",
             "if (false) return", "ColorOS bounded Downloads swipe"),
            ("scrollColorOsFileList", "val end = bounds.top + bounds.height() / 4",
             "val end = 1", "ColorOS bounded Downloads swipe"),
            ("selectExactSystemPickerFile",
             "systemPickerPackage == COLOROS_SYSTEM_PICKER_PACKAGE && !browsingDownloads) {",
             "systemPickerPackage == COLOROS_SYSTEM_PICKER_PACKAGE) {", "ColorOS exact Downloads row"),
        )
        for method, original, mutated, expected in cases:
            with self.subTest(method=method, original=original):
                _, repo = self._copied_repo()
                path = repo / TEST_RELATIVE
                source = path.read_text(encoding="utf-8")
                start = source.index(f"private fun {method}(")
                stop = source.index("    private fun ", start + 1)
                body = source[start:stop]
                self.assertEqual(1, body.count(original))
                path.write_text(source[:start] + body.replace(original, mutated) + source[stop:], encoding="utf-8")
                result = self._run(repo)
                self.assertEqual(2, result.returncode, result.stderr)
                self.assertIn(expected, result.stderr)

    def test_rejects_coloros_result_category_guard_mutations(self) -> None:
        mutations = (
            (
                "lastColorOsTitleCandidateCount = currentNodes.count { node ->",
                "val lastColorOsTitleCandidates = currentNodes.map { it.text }\n"
                "                    lastColorOsTitleCandidateCount = currentNodes.count { node ->",
                "ColorOS private title diagnostics",
            ),
            (
                "node.isVisibleToUser && isExactColorOsResultTitle(node, displayName)",
                "isExactColorOsResultTitle(node, displayName)",
                "ColorOS exact picker selection is missing required source token",
            ),
            (
                "!isColorOsSearchResultPageReady(current, displayName)",
                "!isColorOsSearchResultPageReady(root, displayName)",
                "ColorOS exact picker selection is missing required source token",
            ),
            (
                "return allFilesTab.isSelected && !archiveTab.isSelected",
                "return allFilesTab.isSelected || !archiveTab.isSelected",
                "ColorOS same-root result category state is missing required source token",
            ),
            (
                "awaitColorOsSearchResultPage(uiAutomation, displayName)",
                "enterExactColorOsPickerSearch(uiAutomation, displayName)",
                "ColorOS exact picker selection is missing required source token",
            ),
            (
                "                    awaitColorOsSearchResultPage(uiAutomation, displayName)\n"
                "                    SystemClock.sleep(POLL_INTERVAL_MS)\n"
                "                    continue\n",
                "                    awaitColorOsSearchResultPage(uiAutomation, displayName)\n"
                "                    SystemClock.sleep(POLL_INTERVAL_MS)\n"
                "                    break\n",
                "ColorOS result loop must verify the same current root, await its confirmed state and "
                "continue before scanning exact filename candidates",
            ),
        )
        for original, replacement, expected_error in mutations:
            with self.subTest(original=original):
                _, repo = self._copied_repo()
                test = repo / TEST_RELATIVE
                source = test.read_text(encoding="utf-8")
                self.assertIn(original, source)
                test.write_text(
                    source.replace(original, replacement, 1),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(expected_error, completed.stderr)

    def test_rejects_coloros_exact_candidate_scan_before_same_root_guard(self) -> None:
        _, repo = self._copied_repo()
        test = repo / TEST_RELATIVE
        source = test.read_text(encoding="utf-8")
        guard = (
            "                if (\n"
            "                    systemPickerPackage == COLOROS_SYSTEM_PICKER_PACKAGE &&\n"
            "                    !browsingDownloads && !isColorOsSearchResultPageReady(current, displayName)\n"
            "                ) {\n"
            "                    awaitColorOsSearchResultPage(uiAutomation, displayName)\n"
            "                    SystemClock.sleep(POLL_INTERVAL_MS)\n"
            "                    continue\n"
            "                }\n"
        )
        self.assertEqual(1, source.count(guard))
        source = source.replace(guard, "", 1)
        exact_acceptance = "                if (exactSelectableRows.size > 1) {"
        self.assertIn(exact_acceptance, source)
        test.write_text(
            source.replace(
                exact_acceptance,
                guard + exact_acceptance,
                1,
            ),
            encoding="utf-8",
        )

        completed = self._run(repo)

        self.assertEqual(2, completed.returncode)
        self.assertIn(
            "continue before scanning exact filename candidates",
            completed.stderr,
        )

    def test_rejects_coloros_wrapped_result_title_mutations(self) -> None:
        mutations = (
            (
                "if (field?.text?.toString() != displayName) return false",
                "if (field == null) return false",
                "ColorOS exact result without search tabs",
            ),
            (
                "val title = titles.singleOrNull() ?: return false",
                "val title = titles.firstOrNull() ?: return false",
                "ColorOS exact result without search tabs",
            ),
            (
                "return archiveTab?.isSelected != true && hasUniqueColorOsSearchResult(root, displayName)",
                "return true",
                "ColorOS same-root result category state",
            ),
            (
                "if (archiveTab?.isSelected != true && hasUniqueColorOsSearchResult(root, displayName)) return",
                "return",
                "ColorOS 全部 exact search category",
            ),
            (
                '"com.coloros.filemanager:id/file_list_item_title"',
                '"com.coloros.filemanager:id/file_list_item_title_disabled"',
                "ColorOS exact picker constants",
            ),
            (
                "isExactColorOsResultTitle(node, displayName)",
                "node.text?.toString() == displayName",
                "ColorOS exact picker selection is missing required source token",
            ),
            (
                '?.replace("\\n", "") == displayName',
                "?.contains(displayName) == true",
                "ColorOS exact wrapped result title is missing required source token",
            ),
            (
                "isExactColorOsResultTitle(node, selectedDisplayName)",
                "node.text?.toString() == selectedDisplayName",
                "ColorOS post-selection exact title confirmation is missing required source token",
            ),
            (
                "lastColorOsTitleCandidateCount = currentNodes.count { node ->",
                "lastColorOsTitleCandidateCount = 0",
                "ColorOS exact picker selection is missing required source token",
            ),
        )
        for original, replacement, expected_error in mutations:
            with self.subTest(original=original):
                _, repo = self._copied_repo()
                test = repo / TEST_RELATIVE
                source = test.read_text(encoding="utf-8")
                self.assertIn(original, source)
                test.write_text(
                    source.replace(original, replacement, 1),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(expected_error, completed.stderr)

    def test_rejects_private_yaml_name_longer_than_coloros_search_limit(self) -> None:
        _, repo = self._copied_repo()
        fixture = repo / FIXTURE_DOCUMENTS_RELATIVE
        source = fixture.read_text(encoding="utf-8")
        self.assertIn(".take(20)", source)
        fixture.write_text(
            source.replace(".take(20)", ".take(40)", 1),
            encoding="utf-8",
        )

        completed = self._run(repo)

        self.assertEqual(2, completed.returncode)
        self.assertIn(
            "exceeds ColorOS exact search maximum 50",
            completed.stderr,
        )

    def test_rejects_profile_picker_receipt_acceptance_mutations(self) -> None:
        mutations = (
            (
                "awaitCompletedProfileFileSelection(",
                "awaitCompletedProfileFileSelectionDisabled(",
                "must prove both picker Activity results and exact file receipts",
            ),
            (
                "outcome.result.sourceName,",
                '"unchecked-source-name",',
                "exact profile-picker OP211 receipt acceptance",
            ),
            (
                "receipt.state == AndroidActivityRequestState.Pending",
                "receipt.state == AndroidActivityRequestState.Completed",
                "exact profile-picker OP211 receipt acceptance",
            ),
            (
                "descriptor.contentSha256,",
                '"sha256:" + "0".repeat(64),',
                "exact profile-picker OP211 receipt acceptance",
            ),
        )
        for original, replacement, expected_error in mutations:
            with self.subTest(original=original):
                _, repo = self._copied_repo()
                test = repo / TEST_RELATIVE
                source = test.read_text(encoding="utf-8")
                self.assertIn(original, source)
                test.write_text(
                    source.replace(original, replacement, 1),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(expected_error, completed.stderr)

    def test_rejects_confirmed_profile_name_binding_mutations(self) -> None:
        mutations = (
            (
                "defaultProfileNameForImport(fixtureDisplayName)",
                "fixtureDisplayName",
            ),
            (
                "expectedProfileName,\n                importedSummary.sourceName,",
                "fixtureDisplayName,\n                importedSummary.sourceName,",
            ),
        )
        for original, replacement in mutations:
            with self.subTest(original=original):
                _, repo = self._copied_repo()
                test = repo / TEST_RELATIVE
                source = test.read_text(encoding="utf-8")
                self.assertIn(original, source)
                test.write_text(
                    source.replace(original, replacement, 1),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(
                    "confirmed import user-visible Profile name binding",
                    completed.stderr,
                )

    def test_diagnostics_refresh_clickable_waits_bind_exact_scroll_owner(self) -> None:
        source = (ROOT / TEST_RELATIVE).read_text(encoding="utf-8")
        refresh = source.split(
            "private fun refreshDiagnosticsAndRequireDomains(", 1
        )[1].split("private fun setDiagnosticsRuntimeFilterDomain(", 1)[0]
        waits = refresh.split("awaitFlutterIdentifierClickable(")[1:]

        self.assertEqual(2, len(waits))
        for index, wait in enumerate(waits):
            with self.subTest(wait=index):
                arguments = wait.split("\n        )", 1)[0]
                self.assertIn(
                    "scrollSemanticsID = DIAGNOSTICS_SCROLL_ID", arguments
                )

    def _assert_rejects_journey_method_mutation(
        self,
        signature: str,
        next_signature: str,
        original: str,
        replacement: str,
        expected_error: str,
    ) -> None:
        _, repo = self._copied_repo()
        test = repo / TEST_RELATIVE
        source = test.read_text(encoding="utf-8")
        prefix, remainder = source.split(signature, 1)
        method, suffix = remainder.split(next_signature, 1)
        self.assertIn(original, method)
        test.write_text(
            prefix + signature + method.replace(original, replacement, 1)
            + next_signature + suffix,
            encoding="utf-8",
        )

        completed = self._run(repo)

        self.assertEqual(2, completed.returncode, completed.stdout)
        self.assertIn(expected_error, completed.stderr)

    def test_rejects_clickable_wait_identity_and_error_guard_mutations(self) -> None:
        mutations = (
            ("expectedPackage = requiredRootPackage", "expectedPackage = null"),
            ("if (terminalErrorSemanticsID != null)", "if (false)"),
            ("if (terminalErrors.size > 1)", "if (false)"),
            (
                "terminalErrors.singleOrNull()?.let { terminalError ->",
                "terminalErrors.firstOrNull()?.let { terminalError ->",
            ),
            ("if (matches.size > 1)", "if (false)"),
            ("val match = matches.singleOrNull()", "val match = matches.firstOrNull()"),
            ("if (actions.size > 1)", "if (false)"),
            ("if (actions.size == 1) return", "if (actions.isNotEmpty()) return"),
        )
        for original, replacement in mutations:
            with self.subTest(original=original):
                self._assert_rejects_journey_method_mutation(
                    "private fun awaitFlutterIdentifierClickable(",
                    "private fun awaitFlutterSubtreeText(",
                    original,
                    replacement,
                    "exact scroll owner clickable wait",
                )

    def test_rejects_each_diagnostics_refresh_wait_scroll_binding_mutation(self) -> None:
        source = (ROOT / TEST_RELATIVE).read_text(encoding="utf-8")
        signature = "private fun refreshDiagnosticsAndRequireDomains("
        next_signature = "private fun setDiagnosticsRuntimeFilterDomain("
        refresh = source.split(signature, 1)[1].split(next_signature, 1)[0]
        waits = refresh.split("awaitFlutterIdentifierClickable(")[1:]
        self.assertEqual(2, len(waits))
        for index, wait in enumerate(waits):
            original = "awaitFlutterIdentifierClickable(" + wait.split(
                "\n        )", 1
            )[0] + "\n        )"
            for replacement in (
                "scrollSemanticsID = CONFIG_SCROLL_ID",
                "scrollSemanticsID = null",
                "unusedScrollSemanticsID = DIAGNOSTICS_SCROLL_ID",
            ):
                with self.subTest(wait=index, replacement=replacement):
                    self._assert_rejects_journey_method_mutation(
                        signature,
                    next_signature,
                    original,
                    original.replace(
                        "scrollSemanticsID = DIAGNOSTICS_SCROLL_ID", replacement
                    ),
                        "runtime diagnostics clickable wait must bind its exact scroll owner",
                    )

    def test_rejects_clickable_wait_scroll_scope_and_budget_mutations(self) -> None:
        mutations = (
            (
                "require(scrollSemanticsID == null || scrollSemanticsID == DIAGNOSTICS_SCROLL_ID)",
                "require(true)",
            ),
            (
                "AccessibilityNodeInfo.AccessibilityAction.ACTION_SHOW_ON_SCREEN.id",
                "AccessibilityNodeInfo.ACTION_ACCESSIBILITY_FOCUS",
            ),
            (
                "if (scrollSemanticsID != null) {\n                        match.performAction(",
                "if (true) {\n                        match.performAction(",
            ),
            (
                "} else if (\n                    scrollSemanticsID != null &&",
                "}\n                if (scrollSemanticsID != null &&",
            ),
            (
                "scrollAttempts < MAX_DIAGNOSTICS_FILTER_SCROLL_ATTEMPTS",
                "scrollAttempts <= MAX_DIAGNOSTICS_FILTER_SCROLL_ATTEMPTS",
            ),
            (
                "lastScrollState = scrollExactDiagnosticsPage(",
                "lastScrollState = scrollUnauditedPage(",
            ),
            ("attempt = scrollAttempts", "attempt = 0"),
            (
                "initialDirection = AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD",
                "initialDirection = AccessibilityNodeInfo.ACTION_SCROLL_FORWARD",
            ),
            ("scrollAttempts += 1", "scrollAttempts += 0"),
            (
                "lastScrollState = scrollExactDiagnosticsPage(",
                "scrollOne(root, AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD)\n"
                "                    lastScrollState = scrollExactDiagnosticsPage(",
            ),
            (
                "val deadline = SystemClock.elapsedRealtime() + FLUTTER_CONTROL_TIMEOUT_MS",
                "val deadline = SystemClock.elapsedRealtime() + FLUTTER_CONTROL_TIMEOUT_MS * 2",
            ),
        )
        for original, replacement in mutations:
            with self.subTest(original=original):
                self._assert_rejects_journey_method_mutation(
                    "private fun awaitFlutterIdentifierClickable(",
                    "private fun awaitFlutterSubtreeText(",
                    original,
                    replacement,
                    "exact scroll owner clickable wait",
                )

    def test_rejects_exact_diagnostics_scroll_owner_fallback_mutations(self) -> None:
        mutations = (
            (
                "findNodesByViewID(root, DIAGNOSTICS_SCROLL_ID)",
                "findNodesByViewID(root, CONFIG_SCROLL_ID)",
            ),
            ("if (scrollNodes.size > 1)", "if (false)"),
            (
                "val scrollOwner = scrollNodes.singleOrNull()",
                "val scrollOwner = scrollNodes.firstOrNull()",
            ),
            ('?: return "exact diagnostics scroll owner missing"', "?: root"),
            (
                "val actionOwner = allNodes(scrollOwner)",
                "val actionOwner = allNodes(root)",
            ),
            (
                "val actionOwner = allNodes(scrollOwner)",
                "scrollOne(root, direction)\n"
                "        val actionOwner = allNodes(scrollOwner)",
            ),
        )
        for original, replacement in mutations:
            with self.subTest(original=original):
                self._assert_rejects_journey_method_mutation(
                    "private fun scrollExactDiagnosticsPage(",
                    "private fun throwIfFlutterTerminalOperationError(",
                    original,
                    replacement,
                    (
                        "runtime diagnostics atomic result acceptance"
                        if "scrollOne(" in replacement
                        else "runtime diagnostics exact bounded viewport scroll acceptance"
                    ),
                )

    def test_rejects_diagnostics_scroll_mutations(self) -> None:
        source_mutations = (
            (
                "scrollSemanticsID = DIAGNOSTICS_SCROLL_ID",
                "scrollSemanticsID = CONFIG_SCROLL_ID",
                "must use its exact scroll owner to reveal the panel",
            ),
            (
                '"runtime connection refresh after explicit refresh"',
                '"runtime connection refresh without completion proof"',
                "runtime diagnostics refresh acceptance",
            ),
        )
        for original, replacement, expected_error in source_mutations:
            with self.subTest(original=original):
                _, repo = self._copied_repo()
                test = repo / TEST_RELATIVE
                source = test.read_text(encoding="utf-8")
                self.assertIn(original, source)
                test.write_text(
                    source.replace(original, replacement, 1),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(expected_error, completed.stderr)

        transition_wait_mutations = (
            (
                "if (scrollOwner == null) {",
                "if (scrollOwner != null) {",
                "transition-safe exact scroll owner wait",
            ),
            (
                '"lastScrollState=$lastScrollState"',
                '"lastScrollState=unavailable"',
                "transition-safe exact scroll owner wait",
            ),
            (
                "accepted &&\n"
                "                                direction == "
                "AccessibilityNodeInfo.ACTION_SCROLL_FORWARD",
                "direction == AccessibilityNodeInfo.ACTION_SCROLL_FORWARD",
                "transition-safe exact scroll owner wait",
            ),
            (
                "val scrollOwner = scrollNodes.singleOrNull()",
                "scrollOne(root, direction)\n"
                "                    val scrollOwner = scrollNodes.singleOrNull()",
                "transition-safe exact scroll owner branch",
            ),
        )
        for original, replacement, expected_error in transition_wait_mutations:
            with self.subTest(original=original):
                _, repo = self._copied_repo()
                test = repo / TEST_RELATIVE
                source = test.read_text(encoding="utf-8")
                self.assertIn(original, source)
                test.write_text(
                    source.replace(original, replacement, 1),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(expected_error, completed.stderr)

        _, repo = self._copied_repo()
        diagnostics = repo / DIAGNOSTICS_PAGE_RELATIVE
        source = diagnostics.read_text(encoding="utf-8")
        self.assertIn("'netpilot.diagnostics.scroll'", source)
        diagnostics.write_text(
            source.replace(
                "'netpilot.diagnostics.scroll'",
                "'netpilot.diagnostics.scroll.disabled'",
                1,
            ),
            encoding="utf-8",
        )

        completed = self._run(repo)

        self.assertEqual(2, completed.returncode)
        self.assertIn("DiagnosticsPage exact scroll owner", completed.stderr)

    def test_rejects_diagnostics_exact_filter_result_mutations(self) -> None:
        source_mutations = (
            (
                "findNodesByViewID(root, RUNTIME_FILTER_ID)",
                "findNodesByViewID(root, RUNTIME_CONNECTIONS_ID)",
                "runtime diagnostics exact filter acceptance",
            ),
            (
                "findNodesByViewID(results, RUNTIME_FILTER_SUMMARY_ID)",
                "findNodesByViewID(results, RUNTIME_FILTER_RESULTS_ID)",
                "runtime diagnostics atomic result acceptance",
            ),
            (
                "val observations = findRuntimeObservationNodes(root)",
                "val observations = findRuntimeObservationNodes(results)",
                "runtime diagnostics atomic result acceptance",
            ),
            (
                "val exposesSetText = filter.actionList.any { action ->\n"
                "                        action.id == "
                "AccessibilityNodeInfo.ACTION_SET_TEXT\n"
                "                    }",
                "val exposesSetText = filter.actionList.any { action ->\n"
                "                        action.id == "
                "AccessibilityNodeInfo.ACTION_CLICK\n"
                "                    }",
                "runtime diagnostics exact filter acceptance",
            ),
            (
                'text.equals(domain, ignoreCase = true)',
                'text.contains(domain, ignoreCase = true)',
                "runtime diagnostics exact filter acceptance",
            ),
            (
                "(diagnosticsFilteredObservationCount(text) ?: 0L) >=\n"
                "                unfilteredDomains.size.toLong()",
                "(diagnosticsFilteredObservationCount(text) ?: 0L) >= 0L",
                "runtime diagnostics filter clearing acceptance",
            ),
            (
                "diagnosticsFilterSummaryQuery(summary)\n"
                "                ?.equals(domain, ignoreCase = true) == true",
                "diagnosticsFilterSummaryQuery(summary)\n"
                "                ?.contains(domain, ignoreCase = true) == true",
                "runtime diagnostics atomic result acceptance",
            ),
            (
                "(diagnosticsFilteredObservationCount(summary) ?: 0L) > 0L",
                "(diagnosticsFilteredObservationCount(summary) ?: 0L) >= 0L",
                "runtime diagnostics atomic result acceptance",
            ),
            (
                "val atomicExactHost = "
                "exactDiagnosticsDomainTokens(atomicResultsText)\n"
                "                        .firstOrNull { token ->\n"
                "                            token.equals(domain, ignoreCase = true)\n"
                "                        }",
                "val atomicExactHost = "
                "exactDiagnosticsDomainTokens(atomicResultsText)\n"
                "                        .firstOrNull { token ->\n"
                "                            token.contains(domain, ignoreCase = true)\n"
                "                        }",
                "runtime diagnostics atomic result acceptance",
            ),
            (
                r'"""筛选结果：\s*(\d+)\s*条观察，\s*\d+\s*条样本"""',
                r'"""筛选结果：\s*(\d+)\s*条观察、\s*\d+\s*条样本"""',
                "runtime diagnostics Chinese filter count punctuation",
            ),
            (
                "findNodesByViewID(root, DIAGNOSTICS_SCROLL_ID)",
                "findNodesByViewID(root, CONFIG_SCROLL_ID)",
                "runtime diagnostics exact bounded viewport scroll acceptance",
            ),
            (
                "initialDirection = AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD",
                "initialDirection = AccessibilityNodeInfo.ACTION_SCROLL_FORWARD",
                "runtime diagnostics exact filter acceptance",
            ),
            (
                "filter.performAction(\n"
                "                        AccessibilityNodeInfo.AccessibilityAction."
                "ACTION_SHOW_ON_SCREEN.id,",
                "filter.performAction(\n"
                "                        AccessibilityNodeInfo.ACTION_CLICK,",
                "runtime diagnostics exact filter acceptance",
            ),
            (
                "summary.performAction(\n"
                "                            AccessibilityNodeInfo.AccessibilityAction\n"
                "                                .ACTION_SHOW_ON_SCREEN.id,",
                "summary.performAction(\n"
                "                            AccessibilityNodeInfo.ACTION_CLICK,",
                "runtime diagnostics atomic result acceptance",
            ),
            (
                "const val MAX_DIAGNOSTICS_FILTER_SCROLL_ATTEMPTS = 24",
                "const val MAX_DIAGNOSTICS_FILTER_SCROLL_ATTEMPTS = 240",
                "runtime diagnostics exact total viewport scroll limit",
            ),
            (
                "actualPackage != expectedPackage",
                "actualPackage == expectedPackage",
                "runtime diagnostics foreign foreground fail-fast acceptance",
            ),
        )
        for original, replacement, expected_error in source_mutations:
            with self.subTest(original=original):
                if original == (
                    "initialDirection = AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD"
                ):
                    self._assert_rejects_journey_method_mutation(
                        "private fun setDiagnosticsRuntimeFilterText(",
                        "private fun awaitDiagnosticsFilteredDomainResult(",
                        original,
                        replacement,
                        expected_error,
                    )
                    continue
                _, repo = self._copied_repo()
                test = repo / TEST_RELATIVE
                source = test.read_text(encoding="utf-8")
                self.assertIn(original, source)
                test.write_text(
                    source.replace(original, replacement, 1),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(expected_error, completed.stderr)

        _, repo = self._copied_repo()
        test = repo / TEST_RELATIVE
        source = test.read_text(encoding="utf-8")
        marker = "    private fun awaitDiagnosticsFilteredDomainResult("
        self.assertIn(marker, source)
        test.write_text(
            source.replace(
                marker,
                "    private fun forbiddenRichSubtreeDomainExclusion() {\n"
                "        val otherDomains = emptyList<String>()\n"
                "        otherDomains.none { false }\n"
                "    }\n\n" + marker,
                1,
            ),
            encoding="utf-8",
        )

        completed = self._run(repo)

        self.assertEqual(2, completed.returncode)
        self.assertIn(
            "runtime diagnostics atomic result acceptance",
            completed.stderr,
        )

        panel_mutations = (
            "netpilot.diagnostics.runtime_filter_results",
            "netpilot.diagnostics.runtime_filter_summary",
            "netpilot.diagnostics.runtime_filter_observation",
            "netpilot.diagnostics.runtime_observation_details",
        )
        for identifier in panel_mutations:
            with self.subTest(identifier=identifier):
                _, repo = self._copied_repo()
                panel = repo / RUNTIME_OBSERVATIONS_PANEL_RELATIVE
                source = panel.read_text(encoding="utf-8")
                literal = f"'{identifier}'"
                self.assertIn(literal, source)
                panel.write_text(
                    source.replace(
                        literal,
                        "'netpilot.diagnostics.runtime_filter'",
                        1,
                    ),
                    encoding="utf-8",
                )

                completed = self._run(repo)

                self.assertEqual(2, completed.returncode)
                self.assertIn(
                    "RuntimeObservationsPanel exact filter semantics",
                    completed.stderr,
                )

        _, repo = self._copied_repo()
        panel = repo / RUNTIME_OBSERVATIONS_PANEL_RELATIVE
        source = panel.read_text(encoding="utf-8")
        observation_boundary = "onTap: _toggle,\n          onTapHint: _expanded"
        self.assertIn(observation_boundary, source)
        panel.write_text(
            source.replace(observation_boundary,
                           "onTap: null,\n          onTapHint: _expanded", 1),
            encoding="utf-8",
        )

        completed = self._run(repo)

        self.assertEqual(2, completed.returncode)
        self.assertIn(
            "RuntimeObservation exact Android accessibility title boundary",
            completed.stderr,
        )

        _, repo = self._copied_repo()
        app_strings = repo / APP_STRINGS_RELATIVE
        source = app_strings.read_text(encoding="utf-8")
        original = "? '筛选结果：$observations 条观察，$samples 条样本'"
        self.assertIn(original, source)
        app_strings.write_text(
            source.replace(
                original,
                "? '筛选结果：$observations 条观察、$samples 条样本'",
                1,
            ),
            encoding="utf-8",
        )

        completed = self._run(repo)

        self.assertEqual(2, completed.returncode)
        self.assertIn(
            "AppStrings Chinese diagnostics filter result punctuation",
            completed.stderr,
        )


if __name__ == "__main__":
    unittest.main()
