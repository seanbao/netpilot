#!/usr/bin/env python3
"""Fail-closed source contract for the physical Flutter UI acceptance journey."""

from __future__ import annotations

import argparse
import re
from pathlib import Path

from assert_architecture_boundaries import (
    _named_brace_scope, source_contains_tokens, source_call_scopes,
    source_code_tokens, source_named_argument_tokens,
)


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

PICKER_VISIBILITY_TOKENS = (
    '<package android:name="com.android.documentsui" />',
    '<package android:name="com.google.android.documentsui" />',
    '<package android:name="com.coloros.filemanager" />',
    '<action android:name="android.intent.action.OPEN_DOCUMENT" />',
    '<action android:name="android.intent.action.CREATE_DOCUMENT" />',
)

SEMANTICS_IDENTIFIERS = (
    "netpilot.pick_profile_file",
    "netpilot.import_preview.cancel",
    "netpilot.import_preview.confirm",
    "netpilot.nav.home",
    "netpilot.nav.profiles",
    "netpilot.nav.activity",
    "netpilot.activity.diagnostics",
    "netpilot.config.preview_profile_artifact",
    "netpilot.config.profile_artifact_preview",
    "netpilot.config.scroll",
    "netpilot.operation_error",
    "netpilot.start_tunnel",
    "netpilot.stop_tunnel",
    "netpilot.home.quick_settings_hint",
    "netpilot.home.quick_settings_hint.guide",
    "netpilot.settings.close",
    "netpilot.settings.quick_settings",
    "netpilot.diagnostics.runtime_connections",
    "netpilot.diagnostics.refresh_runtime_connections",
    "netpilot.diagnostics.runtime_filter",
    "netpilot.diagnostics.runtime_filter_results",
    "netpilot.diagnostics.runtime_filter_summary",
    "netpilot.diagnostics.runtime_filter_observation",
    "netpilot.diagnostics.scroll",
    "netpilot.diagnostics.export_diagnostics",
)

ORDERED_STAGES = (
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

COLOROS_SEARCH_MAX_TEXT_LENGTH = 50
UUID_HEX_TEXT_LENGTH = 32


def require(source: str, needle: str, label: str) -> None:
    if needle not in source:
        raise ValueError(f"{label} is missing required source token: {needle}")


def require_code(source: str, fragment: str, label: str) -> None:
    if not source_contains_tokens(source, fragment):
        raise ValueError(f"{label} is missing required code structure: {fragment}")


def forbid(source: str, needle: str, label: str) -> None:
    if needle in source:
        raise ValueError(f"{label} contains forbidden source token: {needle}")


def method_body(source: str, signature: str, next_signature: str) -> str:
    try:
        return source.split(signature, 1)[1].split(next_signature, 1)[0]
    except IndexError as error:
        raise ValueError(f"could not isolate method body for {signature}") from error


def continued_shell_commands(source: str, invocation: str) -> list[str]:
    """Return each backslash-continued shell command containing ``invocation``."""

    lines = source.splitlines()
    commands: list[str] = []
    for index, line in enumerate(lines):
        if invocation not in line:
            continue
        command_lines = [line]
        while command_lines[-1].rstrip().endswith("\\"):
            index += 1
            if index >= len(lines):
                raise ValueError(
                    f"unterminated shell command containing: {invocation}"
                )
            command_lines.append(lines[index])
        commands.append("\n".join(command_lines))
    return commands


def validate(repo_root: Path) -> list[str]:
    test_path = repo_root / TEST_RELATIVE
    framework_path = repo_root / FRAMEWORK_RELATIVE
    gate_path = repo_root / GATE_RELATIVE
    private_yaml_source_path = repo_root / PRIVATE_YAML_SOURCE_RELATIVE
    live_yaml_asset_path = repo_root / LIVE_YAML_ASSET_RELATIVE
    device_ui_ready_path = repo_root / DEVICE_UI_READY_RELATIVE
    cleanup_path = repo_root / CLEANUP_RELATIVE
    evidence_path = repo_root / EVIDENCE_RELATIVE
    cleanup_evidence_path = repo_root / CLEANUP_EVIDENCE_RELATIVE
    fixture_documents_path = repo_root / FIXTURE_DOCUMENTS_RELATIVE
    diagnostics_page_path = repo_root / DIAGNOSTICS_PAGE_RELATIVE
    runtime_observations_panel_path = (
        repo_root / RUNTIME_OBSERVATIONS_PANEL_RELATIVE
    )
    runtime_observation_model_path = repo_root / RUNTIME_OBSERVATION_MODEL_RELATIVE
    app_strings_path = repo_root / APP_STRINGS_RELATIVE
    diagnostic_export_path = repo_root / DIAGNOSTIC_EXPORT_RELATIVE
    debug_manifest_path = repo_root / DEBUG_MANIFEST_RELATIVE
    main_manifest_path = repo_root / MAIN_MANIFEST_RELATIVE
    android_test_manifest_path = repo_root / ANDROID_TEST_MANIFEST_RELATIVE
    for path in (
        test_path,
        framework_path,
        gate_path,
        private_yaml_source_path,
        live_yaml_asset_path,
        device_ui_ready_path,
        cleanup_path,
        evidence_path,
        cleanup_evidence_path,
        fixture_documents_path,
        diagnostics_page_path,
        runtime_observations_panel_path,
        runtime_observation_model_path,
        app_strings_path,
        diagnostic_export_path,
        debug_manifest_path,
        main_manifest_path,
        android_test_manifest_path,
    ):
        if not path.is_file():
            raise ValueError(f"required full UI journey source is missing: {path}")

    test = test_path.read_text(encoding="utf-8")
    framework = framework_path.read_text(encoding="utf-8")
    gate = gate_path.read_text(encoding="utf-8")
    private_yaml_source = private_yaml_source_path.read_text(encoding="utf-8")
    live_yaml_asset = live_yaml_asset_path.read_text(encoding="utf-8")
    device_ui_ready = device_ui_ready_path.read_text(encoding="utf-8")
    cleanup = cleanup_path.read_text(encoding="utf-8")
    evidence = evidence_path.read_text(encoding="utf-8")
    cleanup_evidence = cleanup_evidence_path.read_text(encoding="utf-8")
    fixture_documents = fixture_documents_path.read_text(encoding="utf-8")
    diagnostics_page = diagnostics_page_path.read_text(encoding="utf-8")
    runtime_observations_panel = runtime_observations_panel_path.read_text(
        encoding="utf-8"
    )
    runtime_observation_model = runtime_observation_model_path.read_text(
        encoding="utf-8"
    )
    app_strings = app_strings_path.read_text(encoding="utf-8")
    diagnostic_export = diagnostic_export_path.read_text(encoding="utf-8")
    debug_manifest = debug_manifest_path.read_text(encoding="utf-8")
    non_debug_manifests = {
        "main manifest": main_manifest_path.read_text(encoding="utf-8"),
        "androidTest manifest": android_test_manifest_path.read_text(encoding="utf-8"),
    }
    for label, relative in (
        ("profile manifest", PROFILE_MANIFEST_RELATIVE),
        ("release manifest", RELEASE_MANIFEST_RELATIVE),
    ):
        path = repo_root / relative
        if path.is_file():
            non_debug_manifests[label] = path.read_text(encoding="utf-8")

    for identifier in SEMANTICS_IDENTIFIERS:
        require(test, f'"{identifier}"', "instrumented journey")
    for token in (
        "const diagnosticsPageScrollSemanticsIdentifier =",
        "'netpilot.diagnostics.scroll'",
        "identifier: diagnosticsPageScrollSemanticsIdentifier",
        "child: ListView(",
        "const diagnosticsOverviewSemanticsIdentifier =",
        "const diagnosticsCurrentConnectionSemanticsIdentifier =",
        "identifier: diagnosticsOverviewSemanticsIdentifier",
        "identifier: diagnosticsCurrentConnectionSemanticsIdentifier",
        "showExportAction: false",
    ):
        require_code(diagnostics_page, token, "DiagnosticsPage exact scroll owner")
    diagnostics_page_body = method_body(
        diagnostics_page,
        "class DiagnosticsPage extends StatelessWidget",
        "class DiagnosticsOverviewCard extends StatelessWidget",
    )
    diagnostics_section_positions = [
        diagnostics_page_body.index("DiagnosticsOverviewCard("),
        diagnostics_page_body.index("ReadinessCard("),
        diagnostics_page_body.index("_CurrentConnectionCard("),
        diagnostics_page_body.index("RuntimeObservationsPanel("),
        diagnostics_page_body.index("PathDiagnosticsPanel("),
    ]
    if diagnostics_section_positions != sorted(diagnostics_section_positions):
        raise ValueError(
            "DiagnosticsPage must prioritize overview and recommended actions before "
            "readiness, current connection, runtime observations, and path diagnostics"
        )
    for token in (
        "const runtimeObservationsFilterSemanticsIdentifier =",
        "'netpilot.diagnostics.runtime_filter'",
        "const runtimeObservationsFilterResultsSemanticsIdentifier =",
        "'netpilot.diagnostics.runtime_filter_results'",
        "const runtimeObservationsFilterSummarySemanticsIdentifier =",
        "'netpilot.diagnostics.runtime_filter_summary'",
        "const runtimeObservationResultSemanticsIdentifier =",
        "'netpilot.diagnostics.runtime_filter_observation'",
        "identifier: runtimeObservationsFilterSemanticsIdentifier",
        "textField: true",
        "onSetText: _setFilterTextFromSemantics",
        "child: TextField(",
        "identifier: filterResultsSemanticsIdentifier",
        "label: filterResultsHostLabel",
        "runtimeObservationsFilterSummarySemanticsIdentifier,",
        "const runtimeObservationDetailsSemanticsIdentifier =",
        "'netpilot.diagnostics.runtime_observation_details'",
        "container: true",
        "explicitChildNodes: true",
        "child: Column(",
    ):
        require_code(
            runtime_observations_panel,
            token,
            "RuntimeObservationsPanel exact filter semantics",
        )
    boundary = "RuntimeObservation exact Android accessibility title boundary"
    widget = _named_brace_scope(
        runtime_observations_panel, r"\bclass\s+_RuntimeObservationTile\s+extends\s+StatefulWidget\b",
    )
    runtime_observation_tile = _named_brace_scope(
        runtime_observations_panel, r"\bclass\s+_RuntimeObservationTileState\s+extends\s+State\s*<\s*_RuntimeObservationTile\s*>",
    )
    if widget is None or runtime_observation_tile is None:
        raise ValueError(f"{boundary} stateful disclosure is missing")
    require_code(widget, "State<_RuntimeObservationTile> createState() => _RuntimeObservationTileState();", boundary)
    for token in (
        "bool _expanded = false;",
        "void _toggle() => setState(() => _expanded = !_expanded);",
        "final observation = widget.observation;",
        "final identifier = _runtimeObservationSemanticsIdentifier(observation);",
        "final detailsIdentifier = identifier.replaceFirst(runtimeObservationResultSemanticsIdentifier, runtimeObservationDetailsSemanticsIdentifier,);",
        "final summarySemantics = [ '$stateAndProtocol · ${t.uploadTraffic} $upload · ' '${t.downloadTraffic} $download', if (observation.outbound.isNotEmpty) '${t.outbound}: ${observation.outbound}', ].join('\\n');",
    ):
        require_code(runtime_observation_tile, token, boundary)
    semantics = source_call_scopes(runtime_observation_tile, "Semantics")
    headers = [scope for scope in semantics if source_named_argument_tokens(scope).get("identifier") == source_code_tokens("identifier")]
    details = [scope for scope in semantics if source_named_argument_tokens(scope).get("identifier") == source_code_tokens("detailsIdentifier")]
    if len(headers) != 1 or len(details) != 1:
        raise ValueError(f"{boundary} requires one stable header and independent details")
    header, detail = headers[0], details[0]
    for scope, expected in (
        (header, {"identifier": "identifier", "container": "true", "button": "true", "expanded": "_expanded", "onTap": "_toggle",
                  "label": "[title, summarySemantics, if (observation.actionableFailure) t.suspectConnections,].join('\\n')",
                  "onTapHint": "_expanded ? localizations.expansionTileExpandedTapHint : localizations.expansionTileCollapsedTapHint"}),
        (detail, {"identifier": "detailsIdentifier", "container": "true", "explicitChildNodes": "true"}),
    ):
        arguments = source_named_argument_tokens(scope)
        if arguments.get("excludeSemantics") not in (None, source_code_tokens("false")):
            raise ValueError(f"{boundary} cannot hide accessible header/details")
        for name, value in expected.items():
            if arguments.get(name) != source_code_tokens(value):
                raise ValueError(f"{boundary} direct argument is missing: {name}")
    excludes = source_call_scopes(header, "ExcludeSemantics")
    list_tiles = source_call_scopes(header, "ListTile")
    if len(excludes) != 1 or len(list_tiles) != 1:
        raise ValueError(f"{boundary} must exclude only duplicate visual header semantics")
    if (source_named_argument_tokens(header).get("child") != source_code_tokens(f"ExcludeSemantics({excludes[0]})") or
            source_named_argument_tokens(excludes[0]).get("child") != source_code_tokens(f"ListTile({list_tiles[0]})") or
            source_named_argument_tokens(excludes[0]).get("excluding") not in (None, source_code_tokens("true")) or
            source_named_argument_tokens(list_tiles[0]).get("onTap") != source_code_tokens("_toggle")):
        raise ValueError(f"{boundary} visual and accessible header must share the same toggle")
    for hidden in ("ExcludeSemantics", "BlockSemantics", "Offstage", "Visibility", "Opacity"):
        if source_call_scopes(detail, hidden):
            raise ValueError(f"{boundary} expanded details cannot be hidden by {hidden}")
    columns = source_call_scopes(runtime_observation_tile, "Column")
    children = source_code_tokens(f"[Semantics({header}), if (_expanded) Semantics({detail}),]")
    if not any(source_named_argument_tokens(scope).get("children") == children and
               source_contains_tokens(runtime_observation_tile, f"return Column({scope});") for scope in columns):
        raise ValueError(f"{boundary} header and conditional expanded details must be independent row children")
    buttons = source_call_scopes(detail, "OutlinedButton.icon")
    if len(buttons) != 1 or source_named_argument_tokens(buttons[0]).get("onPressed") != source_code_tokens("() => widget.onReviewAndAddRule(ruleDraft)"):
        raise ValueError(f"{boundary} rule action must only open the original review callback")
    require(
        runtime_observations_panel,
        "import 'runtime_observation_panel_model.dart';",
        "RuntimeObservation resolved route model connection",
    )
    for token in (
        "identifier: identifier",
        "container: true",
        "expanded: _expanded",
        "child: ListTile(",
        "title: Text(title",
        "SelectableText(details.join('\\n'))",
        "final title = observation.host.isNotEmpty\n"
        "        ? observation.host\n"
        "        : observation.destination.isNotEmpty\n"
        "            ? observation.destination\n"
        "            : t.destination;",
        "${t.runtimeHost}: ${observation.host}",
        "observation.rule.isNotEmpty",
        "${t.matchedRule}: ${observation.rule}",
        "observation.outboundType.isNotEmpty",
        "${t.outboundType}: ${observation.outboundType}",
        "final resolvedPathHops = runtimeResolvedPathHops(observation);",
        "if (resolvedPathHops.isNotEmpty)",
        "${t.connectionChain}: ${resolvedPathHops.join(' → ')}",
        "if (ruleDraft != null)",
    ):
        (require if token.startswith("${") else require_code)(
            runtime_observation_tile,
            token,
            "RuntimeObservation exact Android accessibility title boundary",
        )
    # The journey extracts exact hosts from the owned summary header; it does not
    # derive a host from Mihomo's raw chain. Keep the UI's group-to-node route projection
    # connected to the same details rather than requiring the obsolete raw node-to-group text.
    resolved_path_hops = method_body(
        runtime_observation_model,
        "List<String> runtimeResolvedPathHops(",
        "List<String> runtimeActualRouteEvidence(",
    )
    for token in (
        "final normalized = value.trim();",
        "if (normalized.isEmpty) return;",
        "hops.last.toLowerCase() == normalized.toLowerCase()",
        "hops.add(normalized);",
        "final reversedChain = observation.chain.reversed",
        ".map((item) => item.trim())",
        ".where((item) => item.isNotEmpty)",
        "if (reversedChain.isEmpty ||",
        "reversedChain.first.toLowerCase() !=",
        "observation.outbound.trim().toLowerCase()",
        "append(observation.outbound);",
        "reversedChain.forEach(append);",
        "return List<String>.unmodifiable(hops);",
    ):
        require(
            resolved_path_hops,
            token,
            "RuntimeObservation resolved route direction and duplicate boundary",
        )
    for token in (
        "key: ValueKey<String>(",
        "_runtimeObservationElementIdentity(observation)",
        "String _runtimeObservationElementIdentity(",
        "if (observation.id.isNotEmpty)",
        "return observation.id;",
        "String _runtimeObservationSemanticsIdentifier(",
        "sha256.convert(",
        "utf8.encode(_runtimeObservationElementIdentity(observation))",
        "return '$runtimeObservationResultSemanticsIdentifier.$digest';",
    ):
        require(
            runtime_observations_panel,
            token,
            "RuntimeObservation stable business-keyed accessibility identity",
        )
    for token in (
        "_runtimeFilterResultsSemanticsIdentity(",
        "filterMode: _filterMode",
        "filterText: _filterText",
        "return '$runtimeObservationsFilterResultsSemanticsIdentifier.$digest';",
    ):
        require(
            runtime_observations_panel,
            token,
            "RuntimeObservation filter-keyed accessibility result identity",
        )
    runtime_filter_hosts = method_body(
        runtime_observations_panel,
        "String _runtimeObservationHostsSemanticsLabel(",
        "String _runtimeObservationSemanticsIdentifier(",
    )
    require(
        runtime_observations_panel,
        "final filterResultsHostLabel =\n"
        "        _runtimeObservationHostsSemanticsLabel(observations);",
        "RuntimeObservation result-derived atomic host semantics",
    )
    for token in (
        "final host = observation.host.trim();",
        "normalizedHosts.add(host.toLowerCase())",
        "hosts.add(host);",
        "return hosts.join('\\n');",
    ):
        require(
            runtime_filter_hosts,
            token,
            "RuntimeObservation result-derived atomic host semantics",
        )
    forbid(
        runtime_filter_hosts,
        "filterText",
        "RuntimeObservation result-derived atomic host semantics",
    )
    runtime_filter_summary_at = runtime_observations_panel.index(
        "identifier:\n                          "
        "runtimeObservationsFilterSummarySemanticsIdentifier"
    )
    runtime_filter_summary_end = runtime_observations_panel.index(
        "if (insight != null)", runtime_filter_summary_at
    )
    runtime_filter_summary = runtime_observations_panel[
        runtime_filter_summary_at:runtime_filter_summary_end
    ]
    require(
        runtime_filter_summary,
        "excludeSemantics: true",
        "RuntimeObservation atomic sibling filter summary",
    )
    forbid(
        runtime_filter_summary,
        "explicitChildNodes: true",
        "RuntimeObservation atomic sibling filter summary",
    )
    forbid(
        runtime_filter_summary,
        "_RuntimeObservationTile(",
        "RuntimeObservation atomic sibling filter summary",
    )
    runtime_panel_build = method_body(
        runtime_observations_panel,
        "Widget build(BuildContext context)",
        "RuntimeObservationPanelModel _panelData(",
    )
    runtime_panel_priority_positions = [
        runtime_panel_build.index(
            "identifier: runtimeObservationsFilterSemanticsIdentifier"
        ),
        runtime_panel_build.index(
            "identifier: filterResultsSemanticsIdentifier"
        ),
        runtime_panel_build.index("label: t.runtimeLearning"),
        runtime_panel_build.index("t.problemDomains"),
    ]
    if runtime_panel_priority_positions != sorted(runtime_panel_priority_positions):
        raise ValueError(
            "runtime observations must prioritize filter and results before summary metrics "
            "and problem-domain shortcuts"
        )
    require(
        app_strings,
        "? '筛选结果：$observations 条观察，$samples 条样本'",
        "AppStrings Chinese diagnostics filter result punctuation",
    )
    for token in (
        "final exact = exactObservations && exactMetricSamples;",
        "当前连接已完整读取：$scopedObservations 条连接记录、$scopedSamples 条测试样本。",
        "Current connection fully loaded: $scopedObservations connection records and ",
        "$scopedSamples test samples.",
    ):
        require(
            app_strings,
            token,
            "AppStrings localized exact-owner Core coverage",
        )
    for token in (
        "exactObservations: scope",
        ".observationCoverage.exactOwnerRetainedWindowComplete",
        "exactMetricSamples: scope",
        ".metricSampleCoverage.exactOwnerRetainedWindowComplete",
    ):
        require(
            runtime_observations_panel,
            token,
            "RuntimeObservationsPanel exact-owner Core coverage projection",
        )
    require(
        test,
        r'"""筛选结果：\s*(\d+)\s*条观察，\s*\d+\s*条样本"""',
        "runtime diagnostics Chinese filter count punctuation",
    )
    forbid(
        test,
        r"条观察、\s*",
        "runtime diagnostics stale Chinese enumeration-comma parser",
    )
    for token in (
        "String diagnosticExportFileName(DateTime now)",
        "'netpilot-diagnostics-${now.year}${two(now.month)}${two(now.day)}-'",
        "${two(now.second)}.txt';",
    ):
        require(
            diagnostic_export,
            token,
            "production diagnostics export filename",
        )
    require(
        fixture_documents,
        'private const val EXPORT_DISPLAY_NAME_SUFFIX = ".txt"',
        "physical UI export cleanup filename",
    )
    require(
        fixture_documents,
        'private const val EXPORT_PROVIDER_TEXT_PLAIN_SUFFIX = ".plain"',
        "physical UI provider filename normalization",
    )
    require(
        evidence,
        r'r"^netpilot-diagnostics-[0-9]{8}-[0-9]{6}\.txt$"',
        "structured diagnostics requested filename evidence",
    )
    require(
        evidence,
        r"^netpilot-diagnostics-[0-9]{8}-[0-9]{6}\.(?:txt|plain)$",
        "structured diagnostics provider filename evidence",
    )
    forbid(
        diagnostic_export,
        "${two(now.second)}.plain';",
        "production diagnostics requested filename",
    )
    stage_positions = []
    for stage in ORDERED_STAGES:
        require(test, f'"{stage}"', "instrumented journey")
        require(gate, f'"{stage}"', "host gate")
        stage_positions.append(test.index(f'"{stage}"'))
    if stage_positions != sorted(stage_positions):
        raise ValueError("instrumented journey stage constants are not in acceptance order")

    for token in (
        "PRIVATE_YAML_ASSET.endsWith(\".yaml\")",
        "selectExactSystemPickerFile",
        "saveSystemPickerExport",
        "awaitAuditedSystemPickerRoot",
        "requireAuditedDefaultSystemPickerResolver",
        "requireAuditedAccessibilitySystemPicker",
        "SUPPORTED_SYSTEM_PICKER_PACKAGES",
        "SUPPORTED_SYSTEM_PICKER_ACTIVITIES",
        "enterExactDocumentsUiPickerSearch",
        "openExactDocumentsUiDownloadsRoot",
        "DOCUMENTS_UI_ROOTS_LIST_RESOURCE_NAME",
        "DOCUMENTS_UI_DIRECTORY_LIST_RESOURCE_NAME",
        "DOCUMENTS_UI_ITEM_ROOT_RESOURCE_NAME",
        "DOCUMENTS_UI_ROOTS_BUTTON_LABELS",
        "DOCUMENTS_UI_DOWNLOADS_LABELS",
        "DocumentsUI exact Downloads root rejected ACTION_CLICK",
        "node.viewIdResourceName.isNullOrBlank()",
        "DOCUMENTS_UI_SEARCH_BUTTON_RESOURCE_NAME",
        "DOCUMENTS_UI_SEARCH_FIELD_RESOURCE_NAME",
        "DocumentsUI search field rejected exact filename ACTION_SET_TEXT",
        "hasAncestorResourceID(",
        'node.viewIdResourceName == "android:id/title"',
        "val exactSelectableRows = exact",
        ".mapNotNull { named ->",
        ".distinct()",
        "tapExactAccessibilityNode(",
        'command = "input tap $x $y"',
        "DOCUMENTS_UI_SAFE_SEARCH_TEXT",
        'command = "input text $displayName"',
        "executeUiAutomationShellCommand",
        '"com.coloros.filemanager"',
        "instrumentation.targetContext.packageManager",
        "queryIntentActivities(",
        "Intent(operationIntent).setPackage(packageName)",
        "Intent.ACTION_VIEW",
        "PackageManager.MATCH_DEFAULT_ONLY",
        "CATEGORY_BROWSABLE",
        "requireSupportedBrowserPackage(resolvedPackage)",
        "planAuditedBrowserLaunch",
        "resolverPackage = resolvedPackage",
        "resolverClass = resolvedClass",
        "launchAuditedBrowser",
        "isSystemResolver",
        "clickExactActiveWindowLabel",
        "BROWSER_JUST_ONCE_LABELS",
        "expectedLabels = BROWSER_JUST_ONCE_LABELS",
        "BROWSER_LAUNCH_ROUTE_SYSTEM_RESOLVER_JUST_ONCE",
        "BROWSER_CHOOSER_ACTION_LABEL_THEN_JUST_ONCE",
        "BROWSER_CHOOSER_PERSISTENCE_RESOLVER_UNCHANGED",
        '"browser_launch_route" to route',
        '"browser_chooser_action" to chooserAction',
        '"browser_chooser_persistence" to chooserPersistence',
        '"browser_resolver_identity_sha256" to resolverIdentitySHA256',
        '"browser_chooser_target_label_sha256" to targetLabelSHA256',
        '"browser_chooser_just_once_label_sha256" to justOnceLabelSHA256',
        "browser chooser Just once changed the persisted resolver package",
        "browser chooser Just once changed the persisted resolver activity",
        "buildBrowserSearchRequest",
        "awaitBrowserWebContentRenderSuccess",
        "unsupported default browser package",
        "page-render acceptance is fail-closed",
        '"com.microsoft.emmx"',
        '"com.android.chrome"',
        '"com.android.browser"',
        "ARG_REFERENCE_API29_FILE_NAME",
        "requireReferenceApi29FileName",
        "REFERENCE_API29_FILE_NAME",
        '"百度一下"',
        '"Google Search"',
        '"this site can\'t be reached"',
        '"无法访问此网站"',
        '"无法与网站建立安全连接"',
        'normalized.contains("err_")',
        '"browser_page_render_success" to "true"',
        '"browser_error_page_rejected" to "true"',
        '"browser_web_content_only" to "true"',
        '"browser_request_fingerprint"',
        '"browser_request_nonce_visible"',
        '"browser_accessibility_sha256"',
        '"browser_location_prompt_dismissed"',
        '"browser_xiaomi_navigation_retried"',
        '"browser_xiaomi_process_reset_before_launch"',
        '"browser_netpilot_task_foregrounded_after_xiaomi_reset"',
        '"reference_api29_positive_heartbeat_session_replaced"',
        "RuntimeEvidenceProducerKind.RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR",
        "provenance.tunnelSession == requireSessionCursor",
        "provenance.tunnelArtifact == running.lifecycle.artifactApply.appliedArtifact",
        "latestObservation.downloadBytes > 0L",
        "!latestObservation.suspect",
        "latestObservation.reason.isBlank()",
        "observation.createdUnixSeconds !in",
        "observation.observedUnixSeconds !in",
        "endpoint.port == HTTPS_PORT",
        '"observation_destination_port"',
        '"observation_download_bytes"',
        '"observation_progress_kind"',
        '"observation_request_started_unix_seconds"',
        '"observation_baseline_created_unix_seconds"',
        '"observation_baseline_observed_unix_seconds"',
        '"observation_baseline_upload_bytes"',
        '"observation_upload_bytes"',
        '"observation_upload_delta_bytes"',
        '"observation_baseline_download_bytes"',
        '"observation_download_delta_bytes"',
        '"observation_progress_witness_sha256"',
        '"observation_provenance_sha256"',
        '"observation_suspect"',
        '"observation_reason_empty"',
        "requestBaselineByIdentity",
        ".associateBy(::browserObservationIdentity)",
        "BROWSER_OBSERVATION_PROGRESS_NEW_IDENTITY",
        "BROWSER_OBSERVATION_PROGRESS_EXISTING_IDENTITY_DOWNLOAD",
        "observation.createdUnixSeconds != baselineObservation.createdUnixSeconds",
        "observation.observedUnixSeconds < baselineObservation.observedUnixSeconds",
        "observation.uploadBytes < baselineObservation.uploadBytes",
        "observation.downloadBytes <= baselineObservation.downloadBytes",
        "observation.downloadBytes - baselineObservation.downloadBytes",
        "sessionFingerprint(cursor)",
        "artifact.configSha256",
        "sha256Hex(observation.provenance.toByteArray())",
        "awaitFlutterSubtreeText",
        "terminalErrorSemanticsID = OPERATION_ERROR_ID",
        "scrollSemanticsID = CONFIG_SCROLL_ID",
        'text.contains("allow-lan:", ignoreCase = true)',
        'text.contains("dns:", ignoreCase = true)',
        "AndroidNetpilotActivityRequestProcessRuntime.acquire()",
        "AndroidActivityRequestTerminalOutcome.DiagnosticsExport",
        "openInputStream(exportedDocumentUri)",
        "sha256Fingerprint(exportedBytes)",
        '"export_document_deleted" to "true"',
        '"diagnostics_filter_action" to "ACTION_SET_TEXT"',
        '"diagnostics_filter_input_semantics_id" to RUNTIME_FILTER_ID',
        '"diagnostics_filter_results_semantics_id" to',
        '"diagnostics_filter_summary_semantics_id" to',
        '"diagnostics_filter_observation_semantics_id" to',
        '"diagnostics_filter_baidu_query" to baidu.query',
        '"diagnostics_filter_baidu_result_visible" to "true"',
        '"diagnostics_filter_baidu_result_sha256" to baidu.resultTextSHA256',
        '"diagnostics_filter_baidu_observation_count" to',
        '"diagnostics_filter_baidu_exact_host_visible" to "true"',
        '"diagnostics_filter_google_query" to google.query',
        '"diagnostics_filter_google_result_visible" to "true"',
        '"diagnostics_filter_google_result_sha256" to google.resultTextSHA256',
        '"diagnostics_filter_google_observation_count" to',
        '"diagnostics_filter_google_exact_host_visible" to "true"',
        '"diagnostics_filter_input_excluded_from_results" to',
        '"diagnostics_filter_clear_count" to clearCount.toString()',
        '"diagnostics_filter_switch_stable" to switchStable.toString()',
        "runtime_evidence_scope_exact_session_ref=false",
        "stopDurableVpnIfNeeded",
    ):
        require(test, token, "instrumented journey")

    for token in (
        "prepare_reference_api29_picker_source",
        "verify_reference_api29_export_cleanup",
        "android.intent.action.MEDIA_SCANNER_SCAN_FILE",
        "reference_api29_media_publish_mode=existing_exact_row",
        'timeout --signal=TERM --kill-after=2s "${DIAGNOSTIC_ADB_TIMEOUT_SECONDS}s"',
        "mime_type=text/plain",
        "am force-stop com.google.android.documentsui",
        'content://media/external/file/$row_id',
        'grep -qxF "No result found." "$query_path"',
        '! -e "/sdcard/Download/$display_name"',
        'REFERENCE_API29_HOST_EXPORT_CLEANUP_STATUS="passed"',
        'reference_api29_host_export_cleanup=%s',
    ):
        require(gate, token, "reference API 29 picker source preparation")

    browser_render_wait = method_body(
        test,
        "private fun awaitBrowserWebContentRenderSuccess(",
        "private fun auditedBrowserErrorMarker(",
    )
    xiaomi_location_prompt = method_body(
        test,
        "private fun dismissAuditedXiaomiBrowserLocationPromptIfPresent(",
        "private fun awaitBrowserWebContentRenderSuccess(",
    )
    xiaomi_browser_reset = method_body(
        test,
        "private fun resetAuditedXiaomiBrowserBeforeLaunch(",
        "private fun dismissAuditedXiaomiBrowserLocationPromptIfPresent(",
    )
    xiaomi_location_prompt_settlement = method_body(
        test,
        "private fun awaitAuditedXiaomiBrowserLocationPromptSettlement(",
        "private fun awaitBrowserWebContentRenderSuccess(",
    )
    browser_request_acceptance = method_body(
        test,
        "private fun openDefaultBrowserAndAwaitExactObservation(",
        "private fun browserObservationProgress(",
    )
    browser_error_marker = method_body(
        test,
        "private fun auditedBrowserErrorMarker(",
        "private fun normalizeBrowserAccessibilityText(",
    )
    browser_render_candidate = method_body(
        browser_render_wait,
        "val matchingWebContent = webContentTexts.mapNotNull { webContentText ->",
        "if (matchingWebContent.size",
    )
    browser_render_label = "request-bound browser render recovery acceptance"
    for token in (
        "val errorMarker = auditedBrowserErrorMarker(webContentText)",
        "if (errorMarker != null)",
        "lastAuditedError = BrowserPageErrorEvidence(",
        "accessibilitySha256 = sha256Hex(webContentText)",
        "if (webContentText.contains(requestMarker))",
        "requestBoundAuditedErrorObserved = true",
        "return@mapNotNull null",
        "if (!webContentText.contains(requestMarker)) return@mapNotNull null",
        "val normalized = normalizeBrowserAccessibilityText(webContentText)",
        "successMarkers.firstOrNull",
        "successMarker to webContentText",
    ):
        require(browser_render_candidate, token, browser_render_label)
    forbid(
        browser_render_candidate,
        "throw AssertionError",
        browser_render_label,
    )
    candidate_positions = [
        browser_render_candidate.index(
            "val errorMarker = auditedBrowserErrorMarker(webContentText)"
        ),
        browser_render_candidate.index("if (errorMarker != null)"),
        browser_render_candidate.index(
            "lastAuditedError = BrowserPageErrorEvidence("
        ),
        browser_render_candidate.index(
            "if (webContentText.contains(requestMarker))"
        ),
        browser_render_candidate.index(
            "requestBoundAuditedErrorObserved = true"
        ),
        browser_render_candidate.index("return@mapNotNull null"),
        browser_render_candidate.index(
            "if (!webContentText.contains(requestMarker)) return@mapNotNull null"
        ),
        browser_render_candidate.index(
            "val normalized = normalizeBrowserAccessibilityText(webContentText)"
        ),
        browser_render_candidate.index("successMarkers.firstOrNull"),
        browser_render_candidate.index("successMarker to webContentText"),
    ]
    if candidate_positions != sorted(candidate_positions):
        raise ValueError(
            f"{browser_render_label} does not reject an audited error in the same "
            "WebView before checking the current request marker and allowlisted "
            "success marker"
        )

    for token in (
        "var lastAuditedError: BrowserPageErrorEvidence? = null",
        "var locationPromptDismissed = false",
        "dismissAuditedXiaomiBrowserLocationPromptIfPresent(root)",
        "locationPromptDismissed = true",
        "locationPromptDismissed = locationPromptDismissed",
        "var requestBoundAuditedErrorObserved = false",
        "SystemClock.sleep(BROWSER_PAGE_RENDER_POLL_MS)",
        "val lastAuditedErrorSummary = lastAuditedError?.let { evidence ->",
        '" lastAuditedErrorMarker=${evidence.marker} "',
        '"lastAuditedErrorAccessibilitySha256=${evidence.accessibilitySha256}"',
        '"default browser WebView exposed no clean request-bound audited site marker for "',
        "lastAuditedErrorSummary,",
        "if (matchingWebContent.size > 1)",
        "default browser exposed ambiguous request-bound WebView content",
        "if (!requestBoundAuditedErrorObserved)",
        "matchingWebContent.singleOrNull()",
    ):
        require(browser_render_wait, token, browser_render_label)
    prompt_dismissal_at = browser_render_wait.index(
        "dismissAuditedXiaomiBrowserLocationPromptIfPresent(root)"
    )
    web_content_scan_at = browser_render_wait.index("val webContentTexts = allNodes(root)")
    if not prompt_dismissal_at < web_content_scan_at:
        raise ValueError(
            "audited Xiaomi browser location prompt must be handled before WebView "
            "page-render evidence is scanned"
        )
    for token in (
        "root.packageName?.toString() != XIAOMI_SYSTEM_BROWSER_PACKAGE",
        "XIAOMI_BROWSER_LOCATION_PROMPT_MARKERS.any",
        "promptNodes.size != 1",
        "XIAOMI_BROWSER_LOCATION_PROMPT_DOMAINS.filter",
        "promptDomains.size != 1",
        "label in XIAOMI_BROWSER_LOCATION_DENY_LABELS",
        "clickableSelfOrAncestor(node)",
        "denyActions.size != 1",
        "denyActions.single().performAction(AccessibilityNodeInfo.ACTION_CLICK)",
    ):
        require(
            xiaomi_location_prompt,
            token,
            "audited Xiaomi browser exact location-prompt denial",
        )
    for forbidden in (
        "input tap",
        "shell tap",
        "tapExactAccessibilityNode",
    ):
        forbid(
            xiaomi_location_prompt,
            forbidden,
            "audited Xiaomi browser exact location-prompt denial",
        )
    for token in (
        "browserPackage != XIAOMI_SYSTEM_BROWSER_PACKAGE",
        "XIAOMI_BROWSER_LOCATION_PROMPT_SETTLE_TIMEOUT_MS",
        "root.packageName?.toString() == XIAOMI_SYSTEM_BROWSER_PACKAGE",
        "dismissAuditedXiaomiBrowserLocationPromptIfPresent(root)",
        "SystemClock.sleep(BROWSER_PAGE_RENDER_POLL_MS)",
    ):
        require(
            xiaomi_location_prompt_settlement,
            token,
            "bounded Xiaomi browser location-prompt settlement",
        )
    for token in (
        "val preLaunchLocationPromptDismissed = instrumentation.uiAutomation",
        "val xiaomiBrowserProcessReset = resetAuditedXiaomiBrowserBeforeLaunch(",
        "val netPilotTaskForegroundedAfterXiaomiReset = if (xiaomiBrowserProcessReset)",
        "foregroundReferenceApi29Task(",
        "taskID = requireNotNull(referenceApi29NetPilotTaskID)",
        "?.let(::dismissAuditedXiaomiBrowserLocationPromptIfPresent)",
        "val browserLaunch = launchAuditedBrowser(",
        "val xiaomiNavigationRetry = if (",
        "browserPackage == XIAOMI_SYSTEM_BROWSER_PACKAGE &&",
        "browserLaunch.route == BROWSER_LAUNCH_ROUTE_DIRECT_DEFAULT",
        "Intent(intent).setClassName(",
        "browserLaunchPlan.resolverClass",
        "val initialPageRender = awaitBrowserWebContentRenderSuccess(",
        "xiaomiNavigationRetry = xiaomiNavigationRetry",
        "val postRenderLocationPromptDismissed =",
        "awaitAuditedXiaomiBrowserLocationPromptSettlement(",
        "val pageRender = initialPageRender.copy(",
        "preLaunchLocationPromptDismissed ||",
        "postRenderLocationPromptDismissed",
        '"browser_xiaomi_navigation_retried" to',
        '"browser_xiaomi_process_reset_before_launch" to',
        '"browser_netpilot_task_foregrounded_after_xiaomi_reset" to',
    ):
        require(
            browser_request_acceptance,
            token,
            "prelaunch and post-render Xiaomi browser prompt settlement",
        )
    prelaunch_prompt_at = browser_request_acceptance.index(
        "val preLaunchLocationPromptDismissed = instrumentation.uiAutomation"
    )
    browser_reset_at = browser_request_acceptance.index(
        "val xiaomiBrowserProcessReset = resetAuditedXiaomiBrowserBeforeLaunch("
    )
    netpilot_foreground_at = browser_request_acceptance.index(
        "val netPilotTaskForegroundedAfterXiaomiReset = if (xiaomiBrowserProcessReset)"
    )
    browser_launch_at = browser_request_acceptance.index(
        "val browserLaunch = launchAuditedBrowser("
    )
    initial_render_at = browser_request_acceptance.index(
        "val initialPageRender = awaitBrowserWebContentRenderSuccess("
    )
    post_render_settlement_at = browser_request_acceptance.index(
        "val postRenderLocationPromptDismissed ="
    )
    page_report_at = browser_request_acceptance.index("reportStage(")
    if not (
        browser_reset_at
        < netpilot_foreground_at
        < prelaunch_prompt_at
        < browser_launch_at
        < initial_render_at
        < post_render_settlement_at
        < page_report_at
    ):
        raise ValueError(
            "Xiaomi browser prompt settlement must run before launch and after render, "
            "then precede page evidence publication"
        )
    if test.count("referenceApi29NetPilotTaskID = if (referenceApi29)") != 4:
        raise ValueError(
            "all four browser journeys must bind the exact reference API 29 NetPilot task"
        )
    for token in (
        "browserPackage != XIAOMI_SYSTEM_BROWSER_PACKAGE",
        'command = "am force-stop $XIAOMI_SYSTEM_BROWSER_PACKAGE"',
        '"audited Xiaomi browser process reset failed: $output"',
        'output.contains("Error:")',
    ):
        require(
            xiaomi_browser_reset,
            token,
            "audited Xiaomi browser process-only reset",
        )
    for forbidden in (
        "pm clear",
        "clearApplicationUserData",
        "delete",
    ):
        forbid(
            xiaomi_browser_reset,
            forbidden,
            "audited Xiaomi browser process-only reset",
        )
    for token in (
        "var xiaomiNavigationRetried = false",
        "val requestBoundBaiduRewrite =",
        "domain.equals(GOOGLE_DOMAIN, ignoreCase = true)",
        "webContentText.contains(requestMarker)",
        "auditedBrowserErrorMarker(webContentText) == null",
        "BAIDU_PAGE_SUCCESS_MARKERS.any",
        "if (requestBoundBaiduRewrite && !xiaomiNavigationRetried)",
        "requireNotNull(xiaomiNavigationRetry)",
        "xiaomiNavigationRetried = true",
        "xiaomiNavigationRetried = xiaomiNavigationRetried",
    ):
        require(
            browser_render_wait,
            token,
            "bounded Xiaomi browser request-bound Google navigation retry",
        )
    rewrite_detection_at = browser_render_wait.index("val requestBoundBaiduRewrite =")
    retry_at = browser_render_wait.index(
        "if (requestBoundBaiduRewrite && !xiaomiNavigationRetried)"
    )
    normal_render_candidate_at = browser_render_wait.index(
        "var requestBoundAuditedErrorObserved = false"
    )
    if not rewrite_detection_at < retry_at < normal_render_candidate_at:
        raise ValueError(
            "Xiaomi Google rewrite recovery must run once before ordinary request-bound "
            "page acceptance"
        )
    forbid(
        browser_render_wait,
        "default browser WebView rendered an audited network error page",
        browser_render_label,
    )
    forbid(
        browser_render_wait,
        "lastText.take(",
        browser_render_label,
    )
    if browser_render_wait.count("requestBoundAuditedErrorObserved = true") != 1:
        raise ValueError(
            f"{browser_render_label} must mark a request-bound audited error "
            "exactly once inside its current-marker guard"
        )
    if browser_render_wait.count("var requestBoundAuditedErrorObserved = false") != 1:
        raise ValueError(
            f"{browser_render_label} must reset the request-bound audited-error "
            "fence exactly once per polling round"
        )
    recovery_loop_at = browser_render_wait.index(
        "while (SystemClock.elapsedRealtime() < deadline)"
    )
    round_error_fence_at = browser_render_wait.index(
        "var requestBoundAuditedErrorObserved = false"
    )
    candidate_collection_at = browser_render_wait.index(
        "val matchingWebContent = webContentTexts.mapNotNull { webContentText ->"
    )
    ambiguity_at = browser_render_wait.index("if (matchingWebContent.size > 1)")
    request_error_fence_at = browser_render_wait.index(
        "if (!requestBoundAuditedErrorObserved)"
    )
    clean_single_at = browser_render_wait.index("matchingWebContent.singleOrNull()")
    clean_return_at = browser_render_wait.index("return BrowserPageRenderEvidence(")
    if not (
        recovery_loop_at
        < round_error_fence_at
        < candidate_collection_at
        < ambiguity_at
        < request_error_fence_at
        < clean_single_at
        < clean_return_at
    ):
        raise ValueError(
            f"{browser_render_label} does not reset and apply the request-bound "
            "audited-error fence after ambiguity rejection and before clean success"
        )
    if browser_render_wait.count("throw AssertionError(") != 3:
        raise ValueError(
            f"{browser_render_label} must throw only for an unsupported domain, "
            "ambiguous clean matches, or the final deadline"
        )
    recovery_poll_at = browser_render_wait.index(
        "SystemClock.sleep(BROWSER_PAGE_RENDER_POLL_MS)"
    )
    error_summary_at = browser_render_wait.index(
        "val lastAuditedErrorSummary = lastAuditedError?.let { evidence ->"
    )
    deadline_failure_at = browser_render_wait.index(
        '"default browser WebView exposed no clean request-bound audited site marker for "'
    )
    if not recovery_poll_at < error_summary_at < deadline_failure_at:
        raise ValueError(
            f"{browser_render_label} does not defer audited-error failure evidence "
            "until after the bounded recovery loop"
        )

    for token in (
        "BROWSER_ERROR_CODE_PATTERN.find(webContentText)",
        "?.uppercase(Locale.ROOT)",
        "if (exactErrorCode != null) return exactErrorCode",
        "BROWSER_ERROR_PAGE_MARKERS.firstOrNull",
        'normalized.contains("err_")',
    ):
        require(browser_error_marker, token, browser_render_label)
    require(
        test,
        '"""\\bERR_[A-Z0-9_]+\\b"""',
        browser_render_label,
    )
    for forbidden in (
        "Runtime.getRuntime",
        "ProcessBuilder",
        "java.net.Socket",
        "HttpURLConnection",
        "externalTCPProbe",
        "requireSuccessfulExternalProbe",
        "accessibility root diverged from the audited default",
        "baselineObservationIDs",
        "reused a first-cycle observation identity",
        "reused the first Baidu observation identity",
    ):
        forbid(test, forbidden, "instrumented journey")

    picker_selection = method_body(
        test,
        "private fun selectExactSystemPickerFile(",
        "private fun isColorOsSearchResultPageReady(",
    )
    for token in (
        "if (systemPickerPackage == COLOROS_SYSTEM_PICKER_PACKAGE)",
        "require(displayName.length <= COLOROS_SEARCH_MAX_TEXT_LENGTH)",
        "isExactColorOsResultTitle(node, displayName)",
        "!browsingDownloads && !isColorOsSearchResultPageReady(current, displayName)",
        "awaitColorOsSearchResultPage(uiAutomation, displayName)",
        "continue",
        "val currentNodes = allNodes(current)",
        "lastColorOsTitleCandidateCount = currentNodes.count { node ->",
        "browsingDownloads = openColorOsDownloadsIfAvailable(uiAutomation, displayName)",
        "node.packageName?.toString() == COLOROS_SYSTEM_PICKER_PACKAGE &&",
        "node.isVisibleToUser && isExactColorOsResultTitle(node, displayName)",
        "val exact = currentNodes.filter",
        '"colorOsTitleCandidateCount=$lastColorOsTitleCandidateCount"',
    ):
        require(picker_selection, token, "ColorOS exact picker selection")
    if picker_selection.count("enterExactColorOsPickerSearch(") != 1:
        raise ValueError(
            "ColorOS exact picker selection must enter its exact search path exactly once"
        )
    result_guard_position = picker_selection.index(
        "!isColorOsSearchResultPageReady(current, displayName)"
    )
    result_reselection_position = picker_selection.index(
        "awaitColorOsSearchResultPage(uiAutomation, displayName)",
        result_guard_position,
    )
    result_continue_position = picker_selection.index(
        "continue",
        result_reselection_position,
    )
    exact_candidate_scan_position = picker_selection.index(
        "val exact = currentNodes.filter"
    )
    if not (
        result_guard_position
        < result_reselection_position
        < result_continue_position
        < exact_candidate_scan_position
    ):
        raise ValueError(
            "ColorOS result loop must verify the same current root, await its confirmed state and "
            "continue before scanning exact filename candidates"
        )

    for token in (
        "if (systemPickerPackage == COLOROS_SYSTEM_PICKER_PACKAGE && !browsingDownloads) {",
        "selectable.performAction(AccessibilityNodeInfo.ACTION_CLICK)",
        "tapExactAccessibilityNode(",
        "root = current,",
        "node = selectable,",
        "scrollColorOsFileList(uiAutomation, current)",
    ):
        require(picker_selection, token, "ColorOS exact Downloads row")
    for token in ("colorOsTitleNodes", "lastColorOsTitleCandidates", "colorOsTitleCandidates="):
        forbid(picker_selection, token, "ColorOS private title diagnostics")
    folder_selection = method_body(
        test, "private fun openColorOsDownloadsIfAvailable(", "private fun scrollColorOsFileList("
    )
    for token in (
        "root.packageName?.toString() == pkg",
        "it.isVisibleToUser && it.packageName?.toString() == pkg",
        'val downloadNames = setOf("Download", "下载")',
        'val folderIds = setOf(container, "$pkg:id/item_title", COLOROS_SEARCH_RESULT_TITLE_RESOURCE_ID)',
        "node.viewIdResourceName in folderIds",
        "node.text?.toString() in downloadNames",
        "check(folders.size <= 1)",
        "folderTappedAt == 0L && folder != null",
        "check(node.isEnabled && node.isVisibleToUser && node.packageName?.toString() == pkg)",
        "scanLimit && hasUniqueColorOsSearchControl(visible)",
        "isExactColorOsResultTitle(it, displayName)",
        "scrollColorOsFileList(uiAutomation, root)",
    ):
        require(folder_selection, token, "ColorOS guarded Downloads transition")
    downloads_swipe = method_body(
        test, "private fun scrollColorOsFileList(", "private fun isExactColorOsResultTitle("
    )
    for token in (
        "if (root.packageName?.toString() != COLOROS_SYSTEM_PICKER_PACKAGE) return",
        ".filter { it.isVisibleToUser && it.isEnabled && it.isScrollable }",
        ".maxByOrNull(::accessibilityNodeArea) ?: return",
        "val bounds = Rect().also(list::getBoundsInScreen)",
        "if (!bounds.intersect(Rect().also(root::getBoundsInScreen)) || bounds.height() < 8) return",
        "val x = bounds.centerX()",
        "val start = bounds.bottom - bounds.height() / 5",
        "val end = bounds.top + bounds.height() / 4",
        'executeUiAutomationShellCommand(uiAutomation, "input swipe $x $start $x $end 350")',
    ):
        require(downloads_swipe, token, "ColorOS bounded Downloads swipe")

    coloros_result_title = method_body(
        test,
        "private fun isExactColorOsResultTitle(",
        "private fun isColorOsSearchResultPageReady(",
    )
    for token in (
        "node.viewIdResourceName == COLOROS_SEARCH_RESULT_TITLE_RESOURCE_ID",
        "node.text",
        '?.replace("\\r", "")',
        '?.replace("\\n", "") == displayName',
    ):
        require(
            coloros_result_title,
            token,
            "ColorOS exact wrapped result title",
        )
    for forbidden in (
        "node.contentDescription",
        ".contains(",
        ".startsWith(",
        ".endsWith(",
        ".trim(",
        ".filter(",
        "Regex(",
    ):
        forbid(
            coloros_result_title,
            forbidden,
            "ColorOS exact wrapped result title",
        )

    coloros_result_category_state = method_body(
        test,
        "private fun isColorOsSearchResultPageReady(",
        "private fun hasUniqueColorOsSearchResult(",
    )
    for token in (
        "node.contentDescription?.toString() ==",
        "COLOROS_SEARCH_ALL_FILES_TAB_CONTENT_DESCRIPTION",
        "COLOROS_SEARCH_ARCHIVE_TAB_CONTENT_DESCRIPTION",
        "allFilesTabs.size > 1 || archiveTabs.size > 1",
        "root.packageName?.toString() != COLOROS_SYSTEM_PICKER_PACKAGE",
        "val allFilesTab = allFilesTabs.singleOrNull()",
        "val archiveTab = archiveTabs.singleOrNull()",
        "if (allFilesTab == null || archiveTab == null)",
        "return archiveTab?.isSelected != true && hasUniqueColorOsSearchResult(root, displayName)",
        "return allFilesTab.isSelected && !archiveTab.isSelected",
    ):
        require(
            coloros_result_category_state,
            token,
            "ColorOS same-root result category state",
        )
    if coloros_result_category_state.count(
        "node.contentDescription?.toString() =="
    ) != 2:
        raise ValueError(
            "ColorOS same-root result guard must use two unique contentDescription matches"
        )
    forbid(
        coloros_result_category_state,
        "node.text",
        "ColorOS same-root result category state",
    )

    tabless_result = method_body(
        test, "private fun hasUniqueColorOsSearchResult(", "private fun enterExactColorOsPickerSearch(",
    )
    for token in (
        "val nodes = allNodes(root)",
        "nodes.singleOrNull { it.viewIdResourceName == COLOROS_SEARCH_FIELD_RESOURCE_ID }",
        "if (field?.text?.toString() != displayName) return false",
        "isExactColorOsResultTitle(it, displayName) && it.isVisibleToUser",
        "check(titles.size <= 1)",
        "val title = titles.singleOrNull() ?: return false",
        "return clickableSelfOrAncestor(title) != null",
    ):
        require(tabless_result, token, "ColorOS exact result without search tabs")

    coloros_search = method_body(
        test,
        "private fun enterExactColorOsPickerSearch(",
        "private fun awaitColorOsSearchResultPage(",
    )
    for token in (
        "COLOROS_SEARCH_BUTTON_RESOURCE_ID",
        "COLOROS_SEARCH_BUTTON_CONTENT_DESCRIPTION",
        "COLOROS_SEARCH_FIELD_RESOURCE_ID",
        "COLOROS_SEARCH_FIELD_CLASS_NAME",
        "COLOROS_SEARCH_FIELD_HINT",
        "searchButtons.size > 1",
        "searchFields.size > 1",
        ".ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE",
        "awaitExactColorOsSearchText(",
        "awaitColorOsSearchResultPage(uiAutomation, displayName)",
    ):
        require(coloros_search, token, "ColorOS exact picker search")
    if coloros_search.count("AccessibilityNodeInfo.ACTION_SET_TEXT") != 2:
        raise ValueError(
            "ColorOS exact picker search must both expose and perform ACTION_SET_TEXT"
        )
    select_all_position = coloros_search.index(
        "awaitColorOsSearchResultPage(uiAutomation, displayName)"
    )
    set_text_position = coloros_search.index(
        "searchField.performAction("
    )
    await_exact_text_position = coloros_search.index(
        "awaitExactColorOsSearchText("
    )
    result_return_position = coloros_search.index(
        "return",
        select_all_position,
    )
    if not (
        set_text_position
        < await_exact_text_position
        < select_all_position
        < result_return_position
    ):
        raise ValueError(
            "ColorOS exact search must perform ACTION_SET_TEXT, verify the exact query, "
            "then verify the search results before accepting the file"
        )

    coloros_all_files_category = method_body(
        test,
        "private fun awaitColorOsSearchResultPage(",
        "private fun awaitExactColorOsSearchText(",
    )
    for token in (
        "COLOROS_SEARCH_ALL_FILES_TAB_CONTENT_DESCRIPTION",
        "COLOROS_SEARCH_ARCHIVE_TAB_CONTENT_DESCRIPTION",
        "node.contentDescription?.toString() ==",
        "allFilesTabs.size > 1 || archiveTabs.size > 1",
        "val allFilesTab = allFilesTabs.singleOrNull()",
        "val archiveTab = archiveTabs.singleOrNull()",
        "if (allFilesTab == null || archiveTab == null)",
        "if (archiveTab?.isSelected != true && hasUniqueColorOsSearchResult(root, displayName)) return",
        "if (allFilesTab.isSelected)",
        "allFilesTab.isEnabled",
        "assertFalse(",
        "archiveTab.isSelected",
        "if (!selectionRequested)",
        "allFilesTab.isClickable",
        "allFilesTab.performAction(AccessibilityNodeInfo.ACTION_CLICK)",
        "selectionRequested = true",
    ):
        require(
            coloros_all_files_category,
            token,
            "ColorOS 全部 exact search category",
        )
    if coloros_all_files_category.count(
        "node.contentDescription?.toString() =="
    ) != 2:
        raise ValueError(
            "ColorOS exact search categories must use two unique contentDescription matches"
        )
    if coloros_all_files_category.count("allFilesTab.isEnabled") != 2:
        raise ValueError(
            "ColorOS 全部 search category must verify enabled state before and after selection"
        )
    if coloros_all_files_category.count(
        "allFilesTab.performAction(AccessibilityNodeInfo.ACTION_CLICK)"
    ) != 1:
        raise ValueError(
            "ColorOS unselected 全部 search category must perform ACTION_CLICK exactly once"
        )
    forbid(
        coloros_all_files_category,
        "node.text",
        "ColorOS 全部 exact search category",
    )

    coloros_search_confirmation = method_body(
        test,
        "private fun awaitExactColorOsSearchText(",
        "private fun enterExactDocumentsUiPickerSearch(",
    )
    for token in (
        "COLOROS_SEARCH_FIELD_RESOURCE_ID",
        "fields.size > 1",
        "lastText == displayName",
    ):
        require(
            coloros_search_confirmation,
            token,
            "ColorOS exact picker search confirmation",
        )
    system_picker_selection = method_body(
        test,
        "private fun selectExactSystemPickerFile(",
        "private fun isExactColorOsResultTitle(",
    )
    for token in (
        "Build.VERSION.SDK_INT == Build.VERSION_CODES.Q",
        "openExactDocumentsUiDownloadsRoot(",
        "enterExactDocumentsUiPickerSearch(",
    ):
        require(
            system_picker_selection,
            token,
            "reference API 29 exact Downloads-root picker selection",
        )
    api29_branch = system_picker_selection.index(
        "Build.VERSION.SDK_INT == Build.VERSION_CODES.Q",
    )
    api29_downloads = system_picker_selection.index(
        "openExactDocumentsUiDownloadsRoot(",
        api29_branch,
    )
    generic_search = system_picker_selection.index(
        "enterExactDocumentsUiPickerSearch(",
        api29_downloads,
    )
    if not api29_branch < api29_downloads < generic_search:
        raise ValueError(
            "reference API 29 must use the exact Downloads root before the generic "
            "DocumentsUI search branch",
        )

    save_export = method_body(
        test,
        "private fun saveSystemPickerExport(",
        "private fun openExactColorOsExportDestination(",
    )
    for token in (
        "productionFileName: String",
        "DIAGNOSTICS_EXPORT_FILE_NAME.matches(productionFileName)",
        'awaitAuditedSystemPickerRoot(\n            uiAutomation,\n            "ACTION_CREATE_DOCUMENT"',
        "openExactColorOsExportDestination(",
        "val locationClickCount =",
        "productionFileName.removeSuffix(DIAGNOSTICS_EXPORT_FILE_NAME_SUFFIX)",
        "titleCandidates.size > 1",
        "node.text?.toString() == visibleFileName",
        "COLOROS_EXPORT_FILE_NAME_RESOURCE_ID",
        "isExactSystemPickerSaveAction(",
        "saveCandidates.size > 1",
        "save.performAction(AccessibilityNodeInfo.ACTION_CLICK)",
        "fileName = productionFileName",
        "visibleFileName = visibleFileName",
        "SYSTEM_PICKER_FLOW_LOCATION_THEN_FILENAME",
        "SYSTEM_PICKER_FLOW_DIRECT_FILENAME",
        "locationClickCount = locationClickCount",
        "DIAGNOSTICS_EXPORT_FILE_NAME_SUFFIX",
        "HIDDEN_EXTENSION_POLICY_NONE",
        "saveClickCount = 1",
    ):
        require(save_export, token, "exact system picker diagnostics Save")
    forbid(
        save_export,
        "registerExpectedExport",
        "exact system picker diagnostics Save",
    )

    coloros_export_destination = method_body(
        test,
        "private fun openExactColorOsExportDestination(",
        "private fun isExactColorOsAllFilesSaveDestination(",
    )
    for token in (
        "COLOROS_SYSTEM_PICKER_PACKAGE",
        "COLOROS_SYSTEM_PICKER_ACTIVITY",
        "productionFileName.removeSuffix(DIAGNOSTICS_EXPORT_FILE_NAME_SUFFIX)",
        "COLOROS_SAVE_LOCATION_PANEL_RESOURCE_ID",
        "COLOROS_SAVE_LOCATION_TITLE",
        "COLOROS_SAVE_LOCATION_CANCEL_RESOURCE_ID",
        "COLOROS_EXPORT_FILE_NAME_RESOURCE_ID",
        "COLOROS_EXPORT_SAVE_RESOURCE_ID",
        "matches.size > 1",
        "finalStageStable",
        "initialStageStable",
        "destinationClickAttempted = true",
        "destinations.single().performAction(",
        "AccessibilityNodeInfo.ACTION_CLICK",
        "mixed save-location and final editor frame; refusing to operate",
        "exact All Files destination rejected its single click",
        "if (destinationClickAttempted) return 1",
        "final editor appeared without the audited save-location transition",
    ):
        require(
            coloros_export_destination,
            token,
            "ColorOS two-stage diagnostics export destination",
        )
    if coloros_export_destination.count(
        "destinations.single().performAction("
    ) != 1:
        raise ValueError(
            "ColorOS two-stage diagnostics export must click its exact destination once"
        )
    for forbidden in (
        "input tap",
        "UiDevice",
        ".bounds",
        "clickableSelfOr",
    ):
        forbid(
            coloros_export_destination,
            forbidden,
            "ColorOS two-stage diagnostics export destination",
        )

    coloros_export_entry = method_body(
        test,
        "private fun isExactColorOsAllFilesSaveDestination(",
        "private fun isExactSystemPickerSaveAction(",
    )
    for token in (
        "node.packageName?.toString() == COLOROS_SYSTEM_PICKER_PACKAGE",
        "node.viewIdResourceName == COLOROS_SAVE_LOCATION_ENTRY_RESOURCE_ID",
        "node.isEnabled",
        "node.isClickable",
        "node.contentDescription?.toString() == COLOROS_ALL_FILES_LABEL",
        "COLOROS_SAVE_LOCATION_ENTRY_TITLE_RESOURCE_ID",
        "descendant.text?.toString() == COLOROS_ALL_FILES_LABEL",
        "== 1",
    ):
        require(
            coloros_export_entry,
            token,
            "ColorOS exact All Files save destination",
        )

    picker_save_action = method_body(
        test,
        "private fun isExactSystemPickerSaveAction(",
        "private fun awaitAuditedSystemPickerRoot(",
    )
    for token in (
        "if (!node.isEnabled || !node.isClickable) return false",
        "systemPickerPackage == COLOROS_SYSTEM_PICKER_PACKAGE",
        "node.viewIdResourceName == COLOROS_EXPORT_SAVE_RESOURCE_ID",
        "node.text?.toString() == COLOROS_SAVE_LABEL",
        "systemPickerActionResourceID(node)",
        "node.text?.toString() in DOCUMENT_SAVE_LABELS",
    ):
        require(
            picker_save_action,
            token,
            "audited exact system picker Save action",
        )

    for token in (
        '"com.coloros.filemanager:id/action_search"',
        '"com.coloros.filemanager:id/search_src_text"',
        '"com.coloros.filemanager:id/file_list_item_title"',
        '"com.oplus.filemanager.picker.PickerActivity"',
        '"com.coloros.filemanager:id/first_panel_container"',
        '"com.coloros.filemanager:id/action_cancel"',
        '"com.coloros.filemanager:id/item_container"',
        '"com.coloros.filemanager:id/item_title"',
        '"com.coloros.filemanager:id/edit_file_name"',
        '"com.coloros.filemanager:id/action_file_operate"',
        '"android.widget.EditText"',
        '"搜索"',
        '"全部"',
        '"压缩包"',
        '"搜索文件"',
        '"选择保存位置"',
        '"全部文件"',
        '"保存"',
        '"location_then_filename"',
        '"direct_filename"',
        'const val HIDDEN_EXTENSION_POLICY_NONE = "none"',
        'const val DIAGNOSTICS_EXPORT_FILE_NAME_SUFFIX = ".txt"',
        'Regex("^netpilot-diagnostics-[0-9]{8}-[0-9]{6}\\\\.txt$")',
    ):
        require(test, token, "ColorOS exact picker constants")

    picker_return = method_body(
        test,
        "private fun awaitSystemPickerReturnToNetPilot(",
        "private fun systemPickerActionResourceID(",
    )
    require(
        picker_return,
        "isExactColorOsResultTitle(node, selectedDisplayName)",
        "ColorOS post-selection exact title confirmation",
    )
    for forbidden in (
        "node.text?.toString() == selectedDisplayName",
        "node.contentDescription?.toString() == selectedDisplayName",
        "node.text?.toString()?.contains(selectedDisplayName)",
        "node.contentDescription?.toString()?.contains(selectedDisplayName)",
    ):
        forbid(
            picker_return,
            forbidden,
            "ColorOS post-selection exact title confirmation",
        )

    audited_picker_root = method_body(
        test,
        "private fun awaitAuditedSystemPickerRoot(",
        "private fun requireAuditedDefaultSystemPickerResolver(",
    )
    for token in (
        "canonicalActivityName(",
        "requireAuditedDefaultSystemPickerResolver(",
        "packageName != resolvedPackage",
        "requireAuditedAccessibilitySystemPicker(",
        "return AuditedSystemPickerRoot(",
        "packageName = packageName",
        "activityName = resolvedActivity",
    ):
        require(
            audited_picker_root,
            token,
            "audited picker package and Activity identity",
        )
    maximum_matches = re.findall(
        r"const val COLOROS_SEARCH_MAX_TEXT_LENGTH\s*=\s*([1-9][0-9]*)",
        test,
    )
    if maximum_matches != [str(COLOROS_SEARCH_MAX_TEXT_LENGTH)]:
        raise ValueError(
            "ColorOS exact picker search must retain one observed "
            f"{COLOROS_SEARCH_MAX_TEXT_LENGTH}-character maximum"
        )
    prefix_matches = re.findall(
        r'const val DISPLAY_NAME_PREFIX\s*=\s*"([^"]*)"',
        fixture_documents,
    )
    display_name_matches = re.findall(
        r'"\$DISPLAY_NAME_PREFIX"\s*\+\s*'
        r'"\$\{UUID\.randomUUID\(\)\.toString\(\)\.replace\("-", ""\)'
        r"\.take\(([1-9][0-9]*)\)\}\.(yaml|yml)\"",
        fixture_documents,
    )
    if len(prefix_matches) != 1 or len(display_name_matches) != 1:
        raise ValueError(
            "private fixture display name must use one bounded UUID YAML expression"
        )
    random_text_length = min(int(display_name_matches[0][0]), UUID_HEX_TEXT_LENGTH)
    suffix = "." + display_name_matches[0][1]
    private_yaml_display_name_max_length = (
        len(prefix_matches[0]) + random_text_length + len(suffix)
    )
    if private_yaml_display_name_max_length > COLOROS_SEARCH_MAX_TEXT_LENGTH:
        raise ValueError(
            "private fixture display name maximum "
            f"{private_yaml_display_name_max_length} exceeds ColorOS exact search maximum "
            f"{COLOROS_SEARCH_MAX_TEXT_LENGTH}"
        )

    for token in PICKER_VISIBILITY_TOKENS:
        require(debug_manifest, token, "debug target-UID picker visibility")
        for label, manifest in non_debug_manifests.items():
            forbid(manifest, token, label)

    acceptance = method_body(
        test,
        "fun privateYamlSystemPickerPreviewConsentBrowserRestartAndExportStayOneJourney()",
        "private fun requireDedicatedInvocationOrSkipBroadSuite",
    )
    if acceptance.count("bringNetPilotToFront(") != 2:
        raise ValueError(
            "both browser cycles must return through the API-profile-aware NetPilot task helper"
        )
    browser_return_helper = method_body(
        test,
        "private fun bringNetPilotToFront(",
        "private fun selectExactSystemPickerFile(",
    )
    for token in (
        "referenceApi29TaskID: Int?",
        "if (referenceApi29TaskID != null)",
        "foregroundReferenceApi29Task(",
        "taskID = referenceApi29TaskID",
        "Intent.FLAG_ACTIVITY_REORDER_TO_FRONT",
        "context.startActivity(intent)",
    ):
        require(
            browser_return_helper,
            token,
            "API-profile-aware NetPilot browser return",
        )
    terminal_stage_token = "stage = STAGE_DIAGNOSTICS_EXPORTED,"
    journey_pass_token = '"journey" to "passed"'
    journey_values = re.findall(r'"journey"\s+to\s+"([^"]*)"', acceptance)
    if journey_values != ["passed"]:
        raise ValueError(
            "instrumented journey must publish exactly one journey=passed value"
        )
    if acceptance.count(terminal_stage_token) != 1:
        raise ValueError(
            "instrumented journey must publish exactly one diagnostics export terminal stage"
        )
    terminal_report_start = acceptance.rfind("reportStage(")
    terminal_stage_index = acceptance.index(terminal_stage_token)
    journey_pass_index = acceptance.index(journey_pass_token)
    if not (
        terminal_report_start >= 0
        and terminal_report_start < terminal_stage_index < journey_pass_index
    ):
        raise ValueError(
            "instrumented journey pass marker must belong to the final reportStage call"
        )
    terminal_report = acceptance[terminal_report_start:].split(
        "\n                )",
        1,
    )[0]
    for token in (
        terminal_stage_token,
        "values = statusEvidence(finalStopped) + mapOf(",
        journey_pass_token,
    ):
        require(
            terminal_report,
            token,
            "instrumented journey terminal code=2 pass bundle",
        )
    pass_reporter = method_body(
        test,
        "private fun reportStage(",
        "private fun statusEvidence(",
    )
    for token in (
        "instrumentation.sendStatus(",
        "STAGE_STATUS_CODE",
        "putString(STAGE_STATUS_KEY, stage)",
        'putString("$STAGE_VALUE_PREFIX$key", value.take(MAX_STAGE_VALUE_LENGTH))',
    ):
        require(
            pass_reporter,
            token,
            "instrumented journey code=2 stage reporter",
        )
    for token in (
        'const val STAGE_STATUS_KEY = "netpilot_full_physical_ui_stage"',
        'const val STAGE_VALUE_PREFIX = "netpilot_full_physical_ui_"',
        "const val STAGE_STATUS_CODE = 2",
    ):
        require(test, token, "instrumented journey code=2 stage reporter")
    for token in (
        "reportJourneyPassed(",
        "PASS_STATUS_KEY",
        "PASS_STATUS_VALUE",
        "NETPILOT_FULL_PHYSICAL_UI_JOURNEY",
        'println("netpilot_full_physical_ui_journey=passed")',
    ):
        forbid(test, token, "instrumented journey terminal code=2 pass bundle")
    for token in (
        'PASS_STATUS_LINE="INSTRUMENTATION_STATUS: '
        'netpilot_full_physical_ui_journey=passed"',
        'awk -v marker="$PASS_STATUS_LINE"',
        "$0 == marker { count += 1 } END { print count + 0 }",
        'if [[ "$pass_status_count" != "1" ]]; then',
    ):
        require(gate, token, "host exact instrumentation pass status")
    forbid(
        gate,
        'grep -qF "netpilot_full_physical_ui_journey=passed"',
        "host exact instrumentation pass status",
    )
    for forbidden in (
        "pm clear",
        "client.startTunnel(",
        "client.stopTunnel(",
        "host.startTunnel(",
        "host.stopTunnel(",
        "HttpURLConnection",
        "java.net.Socket",
        "externalTCPProbe",
        "requireSuccessfulExternalProbe",
        "Runtime.getRuntime",
        "ProcessBuilder",
        "adb ",
        "shell ",
    ):
        forbid(acceptance, forbidden, "instrumented acceptance body")

    for token in (
        "val container = identified.singleOrNull()",
        "val actions = clickableSelfOrDescendants(container)",
        "val action = uniqueClickableActionOrNull(",
        "if (action != null &&\n"
        "                        action.performAction("
        "AccessibilityNodeInfo.ACTION_CLICK)\n"
        "                    )",
        "SystemClock.sleep(POLL_INTERVAL_MS)\n"
        "                    continue",
        "private fun uniqueClickableActionOrNull(\n"
        "        actions: List<AccessibilityNodeInfo>,\n"
        "        description: String,\n"
        "    ): AccessibilityNodeInfo? {\n"
        "        if (actions.size > 1) {",
        "return actions.singleOrNull()",
    ):
        require(test, token, "Flutter semantic control readiness wait")
    forbid(
        test,
        "if (actions.size != 1)",
        "Flutter semantic control readiness wait",
    )

    if acceptance.count("clickFlutterIdentifier(") < 14:
        raise ValueError("instrumented journey does not drive enough production Flutter actions")
    if acceptance.count("openDefaultBrowserAndAwaitExactObservation(") != 4:
        raise ValueError("instrumented journey must perform four browser UI visits across two sessions")
    if acceptance.count("pageRenderStage = STAGE_") != 4:
        raise ValueError(
            "instrumented journey must publish four ordered browser page-render stages"
        )
    if acceptance.count("selectExactSystemPickerFile(") != 2:
        raise ValueError(
            "instrumented journey must select the private YAML twice through the system picker"
        )
    if acceptance.count("profileFileReceiptLogicalIDs()") != 2:
        raise ValueError(
            "instrumented journey must fence both profile-picker OP211 receipt sets"
        )
    if acceptance.count("awaitCompletedProfileFileSelection(") != 2:
        raise ValueError(
            "instrumented journey must prove both picker Activity results and exact file receipts"
        )
    for token in (
        "val expectedProfileName = defaultProfileNameForImport(fixtureDisplayName)",
        "awaitFlutterSubtreeText(",
        "semanticsID = IMPORT_PREVIEW_PROFILE_NAME_ID",
        "text.lineSequence().any { line ->",
        "line.trim() == expectedProfileName",
        '"confirmed import must persist the exact Profile name shown to the user"',
        "expectedProfileName,\n                importedSummary.sourceName,",
        '"profile_name_sha256" to sha256Hex(expectedProfileName)',
    ):
        require(
            acceptance,
            token,
            "confirmed import user-visible Profile name binding",
        )
    forbid(
        acceptance,
        "assertEquals(fixtureDisplayName, importedSummary.sourceName)",
        "confirmed import user-visible Profile name binding",
    )
    for token in (
        'const val IMPORT_PREVIEW_PROFILE_NAME_ID =\n'
        '            "netpilot.import_preview.profile_name"',
        "const val MAX_PROFILE_SOURCE_SUFFIX_REMOVALS = 2",
        "val PROFILE_SOURCE_SUFFIXES = listOf(",
        '".config",',
        '".yaml",',
        '".json",',
        '".conf",',
        '".yml",',
        '".txt",',
        "private fun defaultProfileNameForImport(",
        "while (removedSuffixes < MAX_PROFILE_SOURCE_SUFFIX_REMOVALS)",
        "presented.lowercase(Locale.ROOT)",
        "PROFILE_SOURCE_SUFFIXES.firstOrNull(lower::endsWith)",
        "presented.dropLast(suffix.length).trimEnd()",
    ):
        require(
            test,
            token,
            "confirmed import default Profile name evidence",
        )
    if acceptance.count("refreshDiagnosticsAndRequireDomains(") != 2:
        raise ValueError("instrumented journey must prove Flutter diagnostics in both sessions")
    if acceptance.count("assertExactSuccessor(") != 6:
        raise ValueError(
            "instrumented journey must prove permission retry, Flutter Cancel, accepted Start, "
            "Stop, restart, and final Stop successors"
        )
    for token in (
        "enableInteractiveWindowRetrieval(uiAutomation)",
        "waitForAwaitingAuthorization(host, profileID)",
        "awaitFlutterWindowControl(",
        "clickFlutterWindowControl(",
        "semanticsID = STOP_TUNNEL_ID",
        "expectedLabels = FLUTTER_CANCEL_START_LABELS",
        "foregroundViewID = ANDROID_NEGATIVE_BUTTON_ID",
        '"cancel_semantics_id" to STOP_TUNNEL_ID',
        '"cancel_action_clickable" to "true"',
        '"framework_vpn_consent_pending" to "true"',
        '"flutter_cancel_window_active" to referenceApi29.toString()',
        '"reference_api29_separate_flutter_task"',
        '"interactive_non_active"',
        '"reference_api29_modal_reentry" to referenceApi29.toString()',
        '"reference_api29_separate_flutter_task" to referenceApi29.toString()',
        '"reference_api29_dialog_preserved_until_flutter_cancel" to',
        '"reference_api29_flutter_heartbeat_session_replaced" to',
        "foregroundReferenceApi29NetPilotInSeparateTask(",
        'controlLabel = "reference API 29 separate-task Home destination"',
        "waitForFlutterHeartbeatSessionChange(",
        '"flutter_cancel_clicked" to "true"',
        '"framework_vpn_consent_granted" to "false"',
        '"stale_framework_consent_closed" to "true"',
        '"reference_api29_dialog_process_lost" to referenceApi29.toString()',
        "abandonReferenceApi29VpnDialog(uiAutomation)",
        "viewID = ANDROID_NEGATIVE_BUTTON_ID",
        'actionLabel = "stale negative"',
    ):
        require(
            acceptance,
            token,
            "rendered Flutter pending-Start cancellation acceptance",
        )
    for token in (
        "private fun foregroundReferenceApi29NetPilotInSeparateTask(",
        '"am start -f 0x18000000 -n "',
        '"reference API 29 separate-task foreground reentry failed: $output"',
        'description = "reference API 29 separate-task Flutter reentry"',
    ):
        require(
            test,
            token,
            "reference API 29 separate-task Flutter reentry implementation",
        )
    forbid(
        test,
        '"am start -f 0x10000000 -n "',
        "reference API 29 separate-task Flutter reentry implementation",
    )
    stale_callback_acceptance = method_body(
        acceptance,
        "val flutterCancelledStatus = waitForStopped(host)",
        "val beforeAcceptedStart = readFlutterHeartbeat(context)",
    )
    for token in (
        "flutterCancelledStatus.lifecycle.hasHostStateVersion()",
        "val flutterCancelledLifecycle = flutterCancelledStatus.lifecycle",
        "previous = flutterCancelHeartbeatBaseline",
        "sha256Hex(flutterCancelledLifecycle.toByteArray())",
        "val flutterCancelledHeartbeatBeforeStale = waitForFlutterIdleHeartbeat(",
        "previous = flutterCancelledHeartbeatBeforeStale",
        "val stoppedAfterStaleFrameworkCallback = waitForStopped(host)",
        "val afterLifecycle = stoppedAfterStaleFrameworkCallback.lifecycle",
        "sha256Hex(afterLifecycle.toByteArray())",
        '"reference_api29_host_state_unchanged" to referenceApi29.toString()',
        '"reference_api29_original_activity_retired" to referenceApi29.toString()',
        "retireReferenceApi29OriginalActivity(",
        "stoppedAfterReferenceActivityRetirement",
        "flutterCancelledLifecycleSHA256,\n                " +
        "stoppedAfterStaleLifecycleSHA256",
        '"stale_callback_durable_lifecycle_unchanged" to "true"',
        '"stale_callback_lifecycle_before_sha256" to',
        '"stale_callback_lifecycle_after_sha256" to',
    ):
        require(
            stale_callback_acceptance,
            token,
            "stale VPN callback complete durable lifecycle acceptance",
        )
    for token in (
        "private fun retireReferenceApi29OriginalActivity(",
        "originalActivity.finish()",
        "originalActivity.isDestroyed",
        "private fun foregroundReferenceApi29Task(",
        "task.taskInfo.taskId == taskID",
        "exactTasks.single().moveToFront()",
    ):
        require(
            test,
            token,
            "reference API 29 exact Flutter task retirement and foreground implementation",
        )
    positive_start_acceptance = method_body(
        acceptance,
        'controlLabel = "retry Start"',
        "val firstRunning = waitForAppliedRunning(host, profileID)",
    )
    positive_click_position = positive_start_acceptance.index(
        "clickFrameworkVpnDialogButton("
    )
    positive_grant_position = positive_start_acceptance.index(
        "awaitVpnConsentGranted(context)"
    )
    positive_foreground_position = positive_start_acceptance.index(
        "foregroundReferenceApi29Task("
    )
    if not (
        positive_click_position
        < positive_grant_position
        < positive_foreground_position
    ):
        raise ValueError(
            "reference API 29 positive VPN consent must settle before the exact retained "
            "Flutter task is foregrounded"
        )
    for token in (
        "waitForFlutterIdleHeartbeatAllowingOneSessionReplacement(",
        "allowSessionReplacement = referenceApi29",
        '"reference_api29_positive_heartbeat_session_replaced" to',
    ):
        require(
            acceptance,
            token,
            "reference API 29 positive-Start heartbeat ownership acceptance",
        )
    positive_heartbeat_helper = method_body(
        test,
        "private fun waitForFlutterIdleHeartbeatAllowingOneSessionReplacement(",
        "private fun diagnosticsExportReceipts(",
    )
    for token in (
        "var replacementBaseline: FlutterHeartbeatSnapshot? = null",
        "heartbeat.sessionID == previous.sessionID",
        "allowSessionReplacement &&",
        "heartbeat.lastAt > previous.lastAt",
        "replacementBaseline = heartbeat",
        "heartbeat.sessionID != baseline.sessionID",
        "heartbeat.sequence > baseline.sequence",
        "heartbeat.tunnelStatus == expectedTunnelStatus",
        "!heartbeat.busy",
        '"Flutter heartbeat replaced its session more than once while "',
    ):
        require(
            positive_heartbeat_helper,
            token,
            "reference API 29 single heartbeat replacement implementation",
        )
    for token in (
        "val renderStartedElapsedMs = SystemClock.elapsedRealtime()",
        "XIAOMI_BROWSER_NAVIGATION_RETRY_GRACE_MS",
        "xiaomiNavigationRetry != null",
        "domain.lowercase(Locale.ROOT) in",
        "XIAOMI_BROWSER_NAVIGATION_RETRY_DOMAINS",
        "SystemClock.elapsedRealtime() - renderStartedElapsedMs >=",
        "xiaomiNavigationRetry.invoke()",
    ):
        require(
            browser_render_wait,
            token,
            "bounded Xiaomi browser navigation retry grace fallback",
        )
    stale_snapshot_position = stale_callback_acceptance.index(
        "val flutterCancelledLifecycle = flutterCancelledStatus.lifecycle"
    )
    stale_callback_api29_close_position = stale_callback_acceptance.index(
        "abandonReferenceApi29VpnDialog(uiAutomation)"
    )
    stale_callback_api35_close_position = stale_callback_acceptance.index(
        "clickFrameworkVpnDialogButton("
    )
    stale_callback_settled_position = stale_callback_acceptance.index(
        "val stoppedAfterStaleFrameworkCallback = waitForStopped(host)"
    )
    stale_complete_equality_position = stale_callback_acceptance.index(
        "val afterLifecycle = stoppedAfterStaleFrameworkCallback.lifecycle",
        stale_callback_settled_position,
    )
    stale_fingerprint_equality_position = stale_callback_acceptance.index(
        "stoppedAfterStaleLifecycleSHA256",
        stale_complete_equality_position,
    )
    stale_stage_evidence_position = stale_callback_acceptance.index(
        '"stale_callback_durable_lifecycle_unchanged" to "true"'
    )
    if not (
        stale_snapshot_position
        < stale_callback_api29_close_position
        < stale_callback_settled_position
        and stale_snapshot_position
        < stale_callback_api35_close_position
        < stale_callback_settled_position
        < stale_complete_equality_position
        < stale_fingerprint_equality_position
        < stale_stage_evidence_position
    ):
        raise ValueError(
            "stale VPN callback must snapshot the complete durable lifecycle before "
            "the framework denial, settle the callback, compare the full lifecycle and "
            "fingerprint, then publish its evidence"
        )
    for token in (
        "AccessibilityServiceInfo.FLAG_RETRIEVE_INTERACTIVE_WINDOWS",
        "uiAutomation.windows",
        'val FLUTTER_CANCEL_START_LABELS = setOf("取消连接", "Cancel connection")',
        "TUNNEL_LIFECYCLE_STATE_AWAITING_AUTHORIZATION",
        "TUNNEL_ARTIFACT_APPLY_STATE_PENDING",
    ):
        require(
            test,
            token,
            "non-active Flutter accessibility cancellation support",
        )
    for token in (
        "awaitExactDiagnosticsExportManifest(existingExportRefs)",
        "exportRequest.manifest.fileName",
        "FullPhysicalUiFixtureDocuments.captureExportBaseline(",
        "FullPhysicalUiFixtureDocuments.registerExportCleanupObligation(",
        "saveSystemPickerExport(",
        "expectedLogicalID = exportRequest.logicalID",
        "FullPhysicalUiFixtureDocuments.documentDisplayName(",
        "exported.fileName,\n                actualDocumentDisplayName",
        "FullPhysicalUiFixtureDocuments.recordExportCallbackCleanupObligation(",
        "FullPhysicalUiFixtureDocuments.providerNameNormalization(",
        "FullPhysicalUiFixtureDocuments.resolveVerifiedCreatedExport(",
        "FullPhysicalUiFixtureDocuments.bindExportCleanupObligation(",
        "FullPhysicalUiFixtureDocuments.registerExportUri(",
        "FullPhysicalUiFixtureDocuments.completeExportCleanupObligation(context)",
        "FullPhysicalUiFixtureDocuments.cleanupExportObligation(context)",
    ):
        require(
            acceptance,
            token,
            "manifest-bound collision-safe diagnostics export acceptance",
        )
    export_acceptance_order = [
        acceptance.index("awaitExactDiagnosticsExportManifest(existingExportRefs)"),
        acceptance.index("FullPhysicalUiFixtureDocuments.captureExportBaseline("),
        acceptance.index(
            "FullPhysicalUiFixtureDocuments.registerExportCleanupObligation("
        ),
        acceptance.index("saveSystemPickerExport("),
        acceptance.index("awaitCompletedDiagnosticsExport("),
        acceptance.index(
            "FullPhysicalUiFixtureDocuments.recordExportCallbackCleanupObligation("
        ),
        acceptance.index("FullPhysicalUiFixtureDocuments.documentDisplayName("),
        acceptance.index("FullPhysicalUiFixtureDocuments.resolveVerifiedCreatedExport("),
        acceptance.index("FullPhysicalUiFixtureDocuments.bindExportCleanupObligation("),
        acceptance.index("FullPhysicalUiFixtureDocuments.registerExportUri("),
        acceptance.index(
            "completed OP210 receipt did not report the provider's actual display name"
        ),
        acceptance.index("FullPhysicalUiFixtureDocuments.providerNameNormalization("),
    ]
    if export_acceptance_order != sorted(export_acceptance_order):
        raise ValueError(
            "diagnostics export acceptance must bind the manifest, Save, await its exact receipt, "
            "persist the callback-mapped exact MediaStore row before reading its actual name, "
            "then enforce receipt and provider-name policy"
        )
    for token in (
        '"export_request_identity_sha256" to\n'
        "                            sha256Hex(exportRequest.logicalID)",
        '"new_export_receipt_count" to\n'
        "                            exportRequest.newReceiptCount.toString()",
        '"system_picker_flow" to exportDocument.systemPickerFlow',
        '"location_click_count" to\n'
        "                            exportDocument.locationClickCount.toString()",
        '"visible_file_name" to exportDocument.visibleFileName',
        '"hidden_extension_policy" to\n'
        "                            exportDocument.hiddenExtensionPolicy",
        '"save_click_count" to exportDocument.saveClickCount.toString()',
        '"overwrite_prompt_seen" to "false"',
        '"picker_return_confirmed" to "true"',
        '"requested_file_name" to exportRequest.manifest.fileName',
        '"actual_document_display_name" to actualDocumentDisplayName',
        '"actual_display_name_matches_receipt" to "true"',
        '"provider_name_normalization" to providerNameNormalization',
        '"export_uri_identity_sha256" to\n'
        "                            sha256Hex(exportedDocumentUri.toString())",
        '"cleanup_uri_identity_sha256" to\n'
        "                            sha256Hex(verifiedExport.cleanupUri.toString())",
        '"callback_mapped_media_uri_count" to "1"',
        '"callback_cleanup_checkpoint" to\n'
        '                            "callback_uri_exact_media_uri_persisted_before_name"',
        '"exact_callback_row_query_count" to\n'
        "                            verifiedExport.exactCallbackRowQueryCount.toString()",
        '"exact_callback_row_identity" to',
        '"exact_callback_row_generation_added" to',
        '"exact_callback_row_creation_fence_kind" to',
        '"exact_callback_row_generation_after_baseline" to "true"',
        '"exact_callback_row_publish_state" to\n'
        '                            "published_non_pending"',
        '"exact_callback_row_verification" to',
        '"canonical_identity_generation_name_size_sha256"',
        '"canonical_identity_row_id_fence_name_size_sha256"',
        '"export_cleanup_strategy" to\n'
        '                            "callback_mapped_mediastore_uri"',
        '"callback_to_media_uri_match" to "true"',
        '"callback_uri_unavailable_after_delete" to "true"',
        '"preexisting_document_deleted_count" to "0"',
    ):
        require(
            acceptance,
            token,
            "structured diagnostics export closure stage evidence",
        )

    diagnostics_refresh = method_body(
        test,
        "private fun refreshDiagnosticsAndRequireDomains(",
        "private fun setDiagnosticsRuntimeFilterDomain(",
    )
    if diagnostics_refresh.count("awaitFlutterSubtreeText(") != 2:
        raise ValueError(
            "runtime diagnostics gate must separately reveal and verify full Core coverage"
        )
    if diagnostics_refresh.count("awaitFlutterIdentifierClickable(") != 2:
        raise ValueError(
            "runtime diagnostics gate must prove refresh clickable before and after refresh"
        )
    diagnostics_clickable_waits = re.findall(
        r"\bawaitFlutterIdentifierClickable\((.*?)\n        \)",
        diagnostics_refresh,
        re.DOTALL,
    )
    if len(diagnostics_clickable_waits) != 2:
        raise ValueError("could not isolate both runtime diagnostics clickable waits")
    for wait in diagnostics_clickable_waits:
        for name, value in (
            ("semanticsID", "REFRESH_RUNTIME_CONNECTIONS_ID"),
            ("scrollSemanticsID", "DIAGNOSTICS_SCROLL_ID"),
            ("terminalErrorSemanticsID", "OPERATION_ERROR_ID"),
            ("requiredRootPackage", "TARGET_PACKAGE"),
        ):
            if len(re.findall(rf"\b{name}\s*=\s*{value}\s*,", wait)) != 1:
                raise ValueError(
                    "runtime diagnostics clickable wait must bind its exact scroll "
                    f"owner and fail-closed identity: {name} = {value}"
                )
    if diagnostics_refresh.count(
        "terminalErrorSemanticsID = OPERATION_ERROR_ID"
    ) != 4:
        raise ValueError(
            "runtime diagnostics gate must fail on terminal UI errors at every wait boundary"
        )
    if diagnostics_refresh.count(
        "scrollSemanticsID = DIAGNOSTICS_SCROLL_ID"
    ) != 4:
        raise ValueError(
            "runtime diagnostics gate must use its exact scroll owner to reveal the "
            "panel, find refresh before and after clicking, and verify full Core coverage"
        )
    if diagnostics_refresh.count("requiredRootPackage = TARGET_PACKAGE") != 6:
        raise ValueError(
            "runtime diagnostics gate must fail fast when an unrelated package steals "
            "the audited NetPilot foreground"
        )
    for token in (
        '"Flutter runtime connection panel before explicit refresh"',
        "awaitNetPilotDiagnosticsForeground(uiAutomation)",
        '"runtime connection refresh before explicit refresh"',
        'controlLabel = "runtime connection refresh"',
        '"runtime connection refresh after explicit refresh"',
        '"Flutter exact-session runtime connection coverage"',
        "hasExactDrainedRuntimeEvidenceCoverage(text)",
        "val filteredDomains = domains.map { domain ->",
        "setDiagnosticsRuntimeFilterDomain(",
        "awaitDiagnosticsFilteredDomainResult(",
        "requireDiagnosticsFilterCleared(",
        "filteredDomains.associateBy",
        "inputExcludedFromResults = true",
        "switchStable = true",
    ):
        require(diagnostics_refresh, token, "runtime diagnostics refresh acceptance")
    forbid(
        diagnostics_refresh,
        "waitForFlutterIdleHeartbeat(",
        "runtime diagnostics refresh acceptance",
    )
    diagnostic_order = [
        diagnostics_refresh.index("awaitNetPilotDiagnosticsForeground(uiAutomation)"),
        diagnostics_refresh.index(
            '"Flutter runtime connection panel before explicit refresh"'
        ),
        diagnostics_refresh.index(
            '"runtime connection refresh before explicit refresh"'
        ),
        diagnostics_refresh.index('controlLabel = "runtime connection refresh"'),
        diagnostics_refresh.index(
            '"runtime connection refresh after explicit refresh"'
        ),
        diagnostics_refresh.index(
            '"Flutter exact-session runtime connection coverage"'
        ),
        diagnostics_refresh.index("val filteredDomains = domains.map { domain ->"),
        diagnostics_refresh.index("setDiagnosticsRuntimeFilterDomain("),
        diagnostics_refresh.index("awaitDiagnosticsFilteredDomainResult("),
        diagnostics_refresh.index("requireDiagnosticsFilterCleared("),
    ]
    if diagnostic_order != sorted(diagnostic_order):
        raise ValueError(
            "runtime diagnostics gate must reveal, prove clickable, click, await completion, "
            "then verify exact bounded coverage and exact filtered domain results"
        )
    forbid(
        diagnostics_refresh,
        '"Flutter exact-session runtime connection domains"',
        "runtime diagnostics isolated filter acceptance",
    )

    diagnostics_filter_domain = method_body(
        test,
        "private fun setDiagnosticsRuntimeFilterDomain(",
        "private fun requireDiagnosticsFilterCleared(",
    )
    for token in (
        "setDiagnosticsRuntimeFilterText(",
        "expectedText = domain",
        "text.equals(domain, ignoreCase = true)",
    ):
        require(
            diagnostics_filter_domain,
            token,
            "runtime diagnostics exact filter acceptance",
        )

    diagnostics_foreground_transition = method_body(
        test,
        "private fun awaitNetPilotDiagnosticsForeground(",
        "private fun requireDiagnosticsFilterCleared(",
    )
    for token in (
        "DIAGNOSTICS_FOREGROUND_TRANSITION_TIMEOUT_MS",
        "root.packageName?.toString() == TARGET_PACKAGE",
        "bounded transition window",
    ):
        require(
            diagnostics_foreground_transition,
            token,
            "runtime diagnostics bounded foreground transition acceptance",
        )
    require(
        test,
        "const val DIAGNOSTICS_FOREGROUND_TRANSITION_TIMEOUT_MS = 10_000L",
        "runtime diagnostics bounded foreground transition limit",
    )

    diagnostics_filter_clear = method_body(
        test,
        "private fun requireDiagnosticsFilterCleared(",
        "private fun setDiagnosticsRuntimeFilterText(",
    )
    for token in (
        "setDiagnosticsRuntimeFilterText(",
        'expectedText = ""',
        "filterText.isNotEmpty()",
        "awaitUniqueDiagnosticsFilterSummary(",
        "diagnosticsFilterSummaryQuery(text) in RUNTIME_FILTER_EMPTY_QUERY_LABELS",
        "(diagnosticsFilteredObservationCount(text) ?: 0L) >=",
        "unfilteredDomains.size.toLong()",
    ):
        require(
            diagnostics_filter_clear,
            token,
            "runtime diagnostics filter clearing acceptance",
        )
    forbid(
        diagnostics_filter_clear,
        "unfilteredDomains.all",
        "runtime diagnostics filter clearing acceptance",
    )

    diagnostics_filter_input = method_body(
        test,
        "private fun setDiagnosticsRuntimeFilterText(",
        "private fun awaitDiagnosticsFilteredDomainResult(",
    )
    for token in (
        "DIAGNOSTICS_FILTER_TIMEOUT_MS",
        "MAX_DIAGNOSTICS_FILTER_TEXT_LENGTH",
        "requireExpectedRootPackage(",
        "expectedPackage = TARGET_PACKAGE",
        "findNodesByViewID(root, RUNTIME_FILTER_ID)",
        "filterNodes.size > 1",
        "filter.actionList.any",
        "action.id == AccessibilityNodeInfo.ACTION_SET_TEXT",
        ".ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE",
        "filter.performAction(",
        "AccessibilityNodeInfo.ACTION_SET_TEXT",
        "AccessibilityNodeInfo.AccessibilityAction.ACTION_SHOW_ON_SCREEN.id",
        "if (!accepted)",
        "actionRequested && lastText == expectedText",
        "scrollExactDiagnosticsPage(",
        "scrollAttempts < MAX_DIAGNOSTICS_FILTER_SCROLL_ATTEMPTS",
        "initialDirection = AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD",
    ):
        require(
            diagnostics_filter_input,
            token,
            "runtime diagnostics exact filter acceptance",
        )
    forbid(
        diagnostics_filter_input,
        "RUNTIME_CONNECTIONS_ID",
        "runtime diagnostics exact filter acceptance",
    )

    diagnostics_filter_results = method_body(
        test,
        "private fun awaitDiagnosticsFilteredDomainResult(",
        "private fun throwIfFlutterTerminalOperationError(",
    )
    for token in (
        "findNodesByViewID(root, RUNTIME_FILTER_ID)",
        "runtimeFilterResultsSemanticsID(expectedFilterText)",
        "runtimeFilterResultsSemanticsID(domain)",
        "findNodesByViewID(root, expectedResultsID)",
        "findNodesByViewID(results, RUNTIME_FILTER_SUMMARY_ID)",
        "findRuntimeObservationNodes(results)",
        "val observations = findRuntimeObservationNodes(root)",
        "filterNodes.size > 1",
        "resultNodes.size > 1",
        "summaryNodes.size > 1",
        "findNodesByViewID(results, RUNTIME_FILTER_ID).isNotEmpty()",
        "input text cannot be accepted as result evidence",
        "diagnosticsFilterSummaryQuery(summary)",
        "?.equals(domain, ignoreCase = true) == true",
        "(diagnosticsFilteredObservationCount(summary) ?: 0L) > 0L",
        "val observationTexts = observations.map(::subtreeText)",
        "val atomicResultsText = nodeOwnText(results)",
        "val atomicExactHost = exactDiagnosticsDomainTokens(atomicResultsText)\n"
        "                        .firstOrNull { token ->\n"
        "                            token.equals(domain, ignoreCase = true)\n"
        "                        }",
        "if (atomicExactHost != null)",
        "return atomicExactHost",
        "exactDiagnosticsDomainTokens(text)",
        "token.equals(domain, ignoreCase = true)",
        "?.let { token -> index to token }",
        "if (exactHost != null)",
        "summary.performAction(\n"
        "                            AccessibilityNodeInfo.AccessibilityAction\n"
        "                                .ACTION_SHOW_ON_SCREEN.id,",
        "DIAGNOSTICS_FILTER_TIMEOUT_MS",
        "requireExpectedRootPackage(",
        "expectedPackage = TARGET_PACKAGE",
        "AccessibilityNodeInfo.AccessibilityAction.ACTION_SHOW_ON_SCREEN.id",
        "scrollExactDiagnosticsPage(",
        "scrollAttempts < MAX_DIAGNOSTICS_FILTER_SCROLL_ATTEMPTS",
        "RUNTIME_FILTER_RESULT_PATTERNS",
        "matches.size > 1",
        "filteredObservationCount > 0L",
    ):
        require(
            diagnostics_filter_results,
            token,
            "runtime diagnostics atomic result acceptance",
        )
    for token in (
        "private fun runtimeFilterResultsSemanticsID(filterText: String)",
        'val canonical = "$RUNTIME_FILTER_MODE_ALL\\u001f" +',
        "filterText.trim().lowercase(Locale.ROOT)",
        'return "$RUNTIME_FILTER_RESULTS_ID.${sha256Hex(canonical)}"',
        'const val RUNTIME_FILTER_MODE_ALL = "all"',
    ):
        require(
            test,
            token,
            "runtime diagnostics query-generation-bound result identity",
        )
    diagnostics_domain_tokens = method_body(
        test,
        "private fun exactDiagnosticsDomainTokens(",
        "private fun scrollExactDiagnosticsPage(",
    )
    for token in (
        "DIAGNOSTICS_DOMAIN_TOKEN_SEPARATOR",
        ".split(text)",
        ".filter(String::isNotBlank)",
    ):
        require(
            diagnostics_domain_tokens,
            token,
            "runtime diagnostics exact domain tokenization",
        )
    for token in (
        'val prefix = "$RUNTIME_FILTER_OBSERVATION_ID."',
        "node.viewIdResourceName?.startsWith(prefix) == true",
        "RUNTIME_FILTER_OBSERVATION_ID_PATTERN::matches",
        "identifiers.toSet().size != identifiers.size",
        "invalidIdentifiers.map(::sha256Hex)",
        '"^${Regex.escape(RUNTIME_FILTER_OBSERVATION_ID)}\\\\.[0-9a-f]{64}$"',
    ):
        require(
            test,
            token,
            "runtime diagnostics private identity-prefixed observation lookup",
        )
    require(
        test,
        'DIAGNOSTICS_DOMAIN_TOKEN_SEPARATOR = Regex("[^A-Za-z0-9._-]+")',
        "runtime diagnostics exact domain tokenization",
    )
    for forbidden in (
        "allDomains.filterNot",
        "otherDomains.none",
        "scrollOne(",
    ):
        forbid(
            diagnostics_filter_results,
            forbidden,
            "runtime diagnostics atomic result acceptance",
        )
    for forbidden in ("allDomains.filterNot", "otherDomains.none"):
        forbid(
            test,
            forbidden,
            "runtime diagnostics atomic result acceptance",
        )

    diagnostics_exact_scroll = method_body(
        test,
        "private fun scrollExactDiagnosticsPage(",
        "private fun throwIfFlutterTerminalOperationError(",
    )
    for token in (
        "attempt in 0 until MAX_DIAGNOSTICS_FILTER_SCROLL_ATTEMPTS",
        "findNodesByViewID(root, DIAGNOSTICS_SCROLL_ID)",
        "scrollNodes.size > 1",
        "val scrollOwner = scrollNodes.singleOrNull()",
        '?: return "exact diagnostics scroll owner missing"',
        "MAX_DIAGNOSTICS_FILTER_PRIMARY_SCROLL_ATTEMPTS",
        "initialDirection: Int = AccessibilityNodeInfo.ACTION_SCROLL_FORWARD",
        "initialDirection == AccessibilityNodeInfo.ACTION_SCROLL_FORWARD",
        "initialDirection == AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD",
        "val fallbackDirection =",
        "AccessibilityNodeInfo.ACTION_SCROLL_FORWARD",
        "AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD",
        "allNodes(scrollOwner)",
        "actionOwner.performAction(direction)",
        "val rootBounds = Rect().also(root::getBoundsInScreen)",
        "val visibleScrollBounds = Rect().also(scrollOwner::getBoundsInScreen)",
        "visibleScrollBounds.intersect(rootBounds)",
        "visibleScrollBounds.height() / 5",
        "visibleScrollBounds.centerX()",
        "injectExactDiagnosticsSwipe(",
        "DIAGNOSTICS_SWIPE_DURATION_MS",
        "MotionEvent.obtain(",
        "source = InputDevice.SOURCE_TOUCHSCREEN",
        "uiAutomation.injectInputEvent(event, true)",
        "MotionEvent.ACTION_DOWN",
        "MotionEvent.ACTION_MOVE",
        "MotionEvent.ACTION_UP",
        "MotionEvent.ACTION_CANCEL",
        "event.recycle()",
        "DIAGNOSTICS_SWIPE_STEPS",
    ):
        require(
            diagnostics_exact_scroll,
            token,
            "runtime diagnostics exact bounded viewport scroll acceptance",
        )
    forbid(
        diagnostics_exact_scroll,
        "scrollOne(",
        "runtime diagnostics exact bounded viewport scroll acceptance",
    )
    for forbidden in (
        "allNodes(root)",
        "input swipe",
        "executeUiAutomationShellCommand(",
    ):
        forbid(
            diagnostics_exact_scroll,
            forbidden,
            "runtime diagnostics exact bounded viewport scroll acceptance",
        )
    for name, expected, label in (
        (
            "MAX_DIAGNOSTICS_FILTER_PRIMARY_SCROLL_ATTEMPTS",
            "20",
            "runtime diagnostics exact primary-direction viewport scroll limit",
        ),
        (
            "MAX_DIAGNOSTICS_FILTER_SCROLL_ATTEMPTS",
            "24",
            "runtime diagnostics exact total viewport scroll limit",
        ),
        (
            "DIAGNOSTICS_SWIPE_DURATION_MS",
            "250",
            "runtime diagnostics exact bounded swipe duration",
        ),
        (
            "DIAGNOSTICS_SWIPE_STEPS",
            "8",
            "runtime diagnostics exact bounded swipe steps",
        ),
    ):
        matches = re.findall(
            rf"const val {name}\s*=\s*([1-9][0-9]*)",
            test,
        )
        if matches != [expected]:
            raise ValueError(
                f"{label} must be exactly {expected}, found {matches}"
            )

    expected_root_package = method_body(
        test,
        "private fun requireExpectedRootPackage(",
        "private fun hasExactDrainedRuntimeEvidenceCoverage(",
    )
    for token in (
        "if (expectedPackage == null) return",
        "actualPackage != expectedPackage",
        "lost its audited foreground package",
    ):
        require(
            expected_root_package,
            token,
            "runtime diagnostics foreign foreground fail-fast acceptance",
        )

    clickable_wait = method_body(
        test,
        "private fun awaitFlutterIdentifierClickable(",
        "private fun awaitFlutterSubtreeText(",
    )
    for token in (
        "scrollSemanticsID: String? = null",
        "require(scrollSemanticsID == null || scrollSemanticsID == DIAGNOSTICS_SCROLL_ID)",
        "var scrollAttempts = 0",
        "while (SystemClock.elapsedRealtime() < deadline)",
        "requireExpectedRootPackage(",
        "expectedPackage = requiredRootPackage",
        "if (terminalErrorSemanticsID != null)",
        "val terminalErrors = findNodesByViewID(root, terminalErrorSemanticsID)",
        "if (terminalErrors.size > 1)",
        "terminalErrors.singleOrNull()?.let { terminalError ->",
        "subtreeText(terminalError).take(500)",
        "val matches = findNodesByViewID(root, semanticsID)",
        "if (matches.size > 1)",
        "val match = matches.singleOrNull()",
        "if (scrollSemanticsID != null) {\n                        match.performAction(",
        "AccessibilityNodeInfo.AccessibilityAction.ACTION_SHOW_ON_SCREEN.id",
        "val actions = clickableSelfOrDescendants(match)",
        "if (actions.size > 1)",
        "if (actions.size == 1) return",
        "} else if (\n                    scrollSemanticsID != null &&",
        "scrollAttempts < MAX_DIAGNOSTICS_FILTER_SCROLL_ATTEMPTS",
        "lastScrollState = scrollExactDiagnosticsPage(",
        "attempt = scrollAttempts",
        "initialDirection = AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD",
        "scrollAttempts += 1",
        "SystemClock.sleep(POLL_INTERVAL_MS)",
    ):
        require(clickable_wait, token, "exact scroll owner clickable wait")
    if re.search(
        r"^        val deadline = SystemClock.elapsedRealtime\(\) "
        r"\+ FLUTTER_CONTROL_TIMEOUT_MS$",
        clickable_wait,
        re.MULTILINE,
    ) is None:
        raise ValueError(
            "exact scroll owner clickable wait must retain its existing bounded deadline"
        )
    for forbidden in (
        "scrollOne(",
        "allNodes(root)",
        "host.",
        "executeUiAutomationShellCommand(",
    ):
        forbid(clickable_wait, forbidden, "exact scroll owner clickable wait")
    clickable_guard_order = [
        clickable_wait.index("requireExpectedRootPackage("),
        clickable_wait.index("if (terminalErrorSemanticsID != null)"),
        clickable_wait.index("val matches = findNodesByViewID(root, semanticsID)"),
        clickable_wait.index("if (matches.size > 1)"),
        clickable_wait.index("val match = matches.singleOrNull()"),
        clickable_wait.index("if (actions.size > 1)"),
        clickable_wait.index("if (actions.size == 1) return"),
        clickable_wait.index("scrollSemanticsID != null &&"),
        clickable_wait.index("scrollAttempts < MAX_DIAGNOSTICS_FILTER_SCROLL_ATTEMPTS"),
        clickable_wait.index("lastScrollState = scrollExactDiagnosticsPage("),
        clickable_wait.index("scrollAttempts += 1"),
    ]
    if clickable_guard_order != sorted(clickable_guard_order):
        raise ValueError(
            "exact scroll owner clickable wait must verify identity and terminal errors "
            "before acting, and bound scrolling to its exact diagnostics owner"
        )

    subtree_text_wait = method_body(
        test,
        "private fun awaitFlutterSubtreeText(",
        "private fun clickFrameworkVpnDialogButton(",
    )
    for token in (
        'var lastRoot = "none"',
        "var lastScrollState = if (scrollSemanticsID == null)",
        "scrollNodes.size > 1",
        "val scrollOwner = scrollNodes.singleOrNull()",
        "if (scrollOwner == null)",
        "if (actionOwner == null)",
        "val accepted = actionOwner.performAction(direction)",
        "accepted &&\n"
        "                                direction == "
        "AccessibilityNodeInfo.ACTION_SCROLL_FORWARD",
        '"lastScrollState=$lastScrollState"',
    ):
        require(
            subtree_text_wait,
            token,
            "transition-safe exact scroll owner wait",
        )
    for forbidden in (
        "lost its exact scroll owner",
        "exact scroll owner does not expose action",
        "exact scroll owner rejected action",
    ):
        forbid(
            subtree_text_wait,
            forbidden,
            "transition-safe exact scroll owner wait",
        )
    exact_scroll_branch = subtree_text_wait[
        subtree_text_wait.index(
            "val scrollNodes = findNodesByViewID(root, scrollSemanticsID)"
        ) :
    ]
    if exact_scroll_branch.index("if (scrollOwner == null)") > (
        exact_scroll_branch.index("val direction =")
    ):
        raise ValueError(
            "transition-safe exact scroll owner wait consumes its scroll budget "
            "before the owner exists"
        )
    if exact_scroll_branch.index(
        "val accepted = actionOwner.performAction(direction)"
    ) > exact_scroll_branch.index("scrollForwardAttempts += 1"):
        raise ValueError(
            "transition-safe exact scroll owner wait consumes its forward budget "
            "before the exact action is accepted"
        )
    forbid(
        exact_scroll_branch,
        "scrollOne(",
        "transition-safe exact scroll owner branch",
    )

    diagnostics_coverage = method_body(
        test,
        "private fun hasExactDrainedRuntimeEvidenceCoverage(",
        "private fun waitForAppliedRunning(",
    )
    for token in (
        "RUNTIME_EVIDENCE_EXACT_COVERAGE_PATTERNS",
        "matches.size > 1",
        "matches.singleOrNull() ?: return false",
        "values.size != 2",
        "values.any { it == null }",
        "invalid exact drained Core coverage counts",
        "exactObservations >= 2L",
    ):
        require(
            diagnostics_coverage,
            token,
            "runtime diagnostics exact drained Core coverage acceptance",
        )
    forbid(
        diagnostics_coverage,
        "RUNTIME_EVIDENCE_BOUNDED_COVERAGE_PATTERNS",
        "runtime diagnostics exact drained Core coverage acceptance",
    )
    try:
        exact_coverage_patterns = test.split(
            "val RUNTIME_EVIDENCE_EXACT_COVERAGE_PATTERNS = listOf(", 1
        )[1].split("val RUNTIME_FILTER_RESULT_PATTERNS", 1)[0]
    except IndexError as error:
        raise ValueError(
            "could not isolate exact drained Core coverage patterns"
        ) from error
    if exact_coverage_patterns.count("Regex(") != 2:
        raise ValueError(
            "exact drained Core coverage must expose exactly two localized patterns"
        )
    for token in (
        r"当前连接已完整读取：\s*(\d+)",
        r"条连接记录、\s*(\d+)\s*条测试样本。(?=\r?\n|$)",
        r"Current\s+connection\s+fully\s+loaded:",
        r"connection\s+records",
        r"test\s+samples\.(?=\r?\n|$)",
    ):
        require(
            exact_coverage_patterns,
            token,
            "runtime diagnostics localized exact drained Core coverage patterns",
        )

    profile_receipts = method_body(
        test,
        "private fun profileFileReceipts()",
        "private fun profileFileReceiptLogicalIDs()",
    )
    require(
        profile_receipts,
        "receipt.ref.operation == AndroidActivityRequestOperation.PickProfileFile",
        "profile-picker OP211 receipt source",
    )
    export_manifest_acceptance = method_body(
        test,
        "private fun awaitExactDiagnosticsExportManifest(",
        "private fun awaitCompletedProfileFileSelection(",
    )
    for token in (
        "receipt.ref.logicalID !in excludedLogicalIDs",
        "candidates.size > 1",
        "receipt.state != AndroidActivityRequestState.Pending",
        "receipt.diagnosticsExportProgress",
        "!progress.ready",
        "progress.manifest",
        "DIAGNOSTICS_EXPORT_FILE_NAME.matches(manifest.fileName)",
        "logicalID = receipt.ref.logicalID",
        "manifest = manifest",
        "newReceiptCount = candidates.size",
    ):
        require(
            export_manifest_acceptance,
            token,
            "exact immutable diagnostics export manifest receipt",
        )
    profile_receipt_acceptance = method_body(
        test,
        "private fun awaitCompletedProfileFileSelection(",
        "private fun awaitCompletedDiagnosticsExport(",
    )
    for token in (
        "receipt.ref.logicalID !in excludedLogicalIDs",
        "candidates.size > 1",
        "receipt.state == AndroidActivityRequestState.Pending",
        "receipt.state != AndroidActivityRequestState.Completed",
        "receipt.terminalFailure",
        "AndroidActivityRequestTerminalOutcome.ProfileFile",
        "expectedSourceName",
        "outcome.result.sourceName",
        "descriptor.hasContentSizeBytes()",
        "expectedContentBytes",
        "descriptor.contentSizeBytes",
        "descriptor.hasContentSha256()",
        "expectedContentSHA256",
        "descriptor.contentSha256",
    ):
        require(
            profile_receipt_acceptance,
            token,
            "exact profile-picker OP211 receipt acceptance",
        )

    export_completion = method_body(
        test,
        "private fun awaitCompletedDiagnosticsExport(",
        "private fun failIfPostSavePickerBlocked(",
    )
    for token in (
        "expectedLogicalID: String",
        "receipt.ref.logicalID !in excludedLogicalIDs",
        "candidates.size > 1",
        "receipt.ref.logicalID != expectedLogicalID",
        "receipt.state == AndroidActivityRequestState.Pending",
        "failIfPostSavePickerBlocked(",
        "receipt.state == AndroidActivityRequestState.Completed",
        "AndroidActivityRequestTerminalOutcome.DiagnosticsExport",
        "awaitActivePackage(",
        "expectedPackage = TARGET_PACKAGE",
        '"NetPilot after completed diagnostics export"',
        "receipt.terminalFailure",
    ):
        require(
            export_completion,
            token,
            "exact diagnostics export completion receipt",
        )
    post_save_picker = method_body(
        test,
        "private fun failIfPostSavePickerBlocked(",
        "private fun assertExportBoundToFinalStoppedSession(",
    )
    for token in (
        "root.packageName?.toString() != systemPickerPackage",
        "DOCUMENT_OVERWRITE_LABELS",
        "collisionSignals.isNotEmpty()",
        "POST_SAVE_PICKER_STALL_TIMEOUT_MS",
        "productionFileName.removeSuffix(DIAGNOSTICS_EXPORT_FILE_NAME_SUFFIX)",
        "exactTitleStillVisible",
        "system picker remained active after diagnostics Save",
    ):
        require(
            post_save_picker,
            token,
            "post-Save picker collision and stall fence",
        )

    export_block = method_body(
        framework,
        "override fun launchDiagnosticsExport(",
        "override fun launchProfileFilePicker",
    )
    if export_block.count("activity.startActivityForResult(intent, requestCode)") != 1:
        raise ValueError(
            "production diagnostics export must launch ACTION_CREATE_DOCUMENT exactly once"
        )
    require(
        framework,
        "internal object AndroidDiagnosticsExportIntentCodec",
        "diagnostics export intent codec",
    )
    require(
        framework,
        "Intent(Intent.ACTION_CREATE_DOCUMENT)",
        "diagnostics export intent codec",
    )
    require(
        framework,
        'private const val TEXT_PLAIN_MEDIA_TYPE = "text/plain"',
        "diagnostics export intent codec",
    )
    require(
        export_block,
        "AndroidDiagnosticsExportIntentCodec.create(fileName, mediaType)",
        "diagnostics export framework",
    )
    require(export_block, "catch (_: ActivityNotFoundException)", "diagnostics export framework")
    require(
        test,
        '"ACTION_CREATE_DOCUMENT" -> AndroidDiagnosticsExportIntentCodec.create(',
        "physical UI production diagnostics intent audit",
    )

    for token in (
        'SCHEMA = "netpilot.android-private-yaml-device-source.v1"',
        "def local_metadata(fixture: Path) -> tuple[int, str]:",
        "private_yaml_fixture_bytes=",
        "private_yaml_fixture_sha256=",
        "private_yaml_source_chain_match=",
        "fixture_bytes, fixture_sha256 = local_metadata(args.fixture)",
        "def read_evidence(path: Path) -> SourceEvidence:",
        "def verify_local_fixture(fixture: Path, evidence_path: Path) -> SourceEvidence:",
        "def verify_device_source(",
        '"--verify-local-evidence",',
        '"--verify-device-evidence",',
        "local private YAML fixture drifted from frozen device-source evidence",
        "device_bytes != evidence.device_bytes",
        "or device_sha256 != evidence.device_sha256",
        "device private YAML drifted from frozen device-source evidence",
    ):
        require(
            private_yaml_source,
            token,
            "private YAML device-source helper",
        )
    for token in (
        "read_evidence(private_yaml_source_evidence_path)",
        "source_evidence.fixture_bytes",
        "or fixture_sha256 != source_evidence.fixture_sha256",
        "host private fixture differs from frozen device-source evidence",
        '"--private-yaml-source-evidence",',
    ):
        require(
            live_yaml_asset,
            token,
            "live YAML asset frozen source-metadata verifier",
        )
    for token in (
        'SCHEMA = "netpilot.android-device-ui-readiness.v1"',
        '["get-state"]',
        '["shell", "am", "get-current-user"]',
        '["shell", "dumpsys", "power"]',
        '["shell", "dumpsys", "activity", "activities"]',
        '["shell", "dumpsys", "trust"]',
        r"\s+\(current\):",
        "def _current_user(",
        "selected-device current user changed during the readiness check",
        'wakefulness != "Awake"',
        'keyguard_showing != "false" or aod_showing != "false"',
        "android_device_ui_ready=passed",
        "android_device_ui_check_mutated_device=false",
    ):
        require(
            device_ui_ready,
            token,
            "selected-device UI readiness helper",
        )

    helper_path_token = (
        'PRIVATE_YAML_SOURCE_TOOL="$REPO_ROOT/scripts/'
        'android_private_yaml_device_source.py"'
    )
    if gate.count(helper_path_token) != 1:
        raise ValueError(
            "host gate must bind exactly one canonical private YAML "
            "device-source helper path"
        )
    execution_start = gate.index(
        'log "Validating the fail-closed source contract before any device mutation."'
    )
    device_ui_path_token = (
        'DEVICE_UI_READY="$REPO_ROOT/scripts/assert_android_device_ui_ready.py"'
    )
    if gate.count(device_ui_path_token) != 1:
        raise ValueError(
            "host gate must bind exactly one canonical selected-device "
            "UI readiness helper path"
        )
    device_ui_commands = continued_shell_commands(
        gate,
        'python3 "$DEVICE_UI_READY"',
    )
    if len(device_ui_commands) != 1:
        raise ValueError(
            "host gate must define exactly one selected-device UI readiness command"
        )
    for token in (
        '--adb "$ADB_BIN"',
        '--serial "$ADB_SERIAL"',
        '--out "$OUT_DIR/device-ui-readiness-${phase}.txt"',
    ):
        require(
            device_ui_commands[0],
            token,
            "host gate selected-device UI readiness command",
        )
    readiness_phase_counts = {
        "before-build": 1,
        "before-install": 2,
        "before-pm-clear": 1,
        "before-instrumentation": 1,
    }
    readiness_phase_positions: dict[str, list[int]] = {}
    for phase, expected_count in readiness_phase_counts.items():
        token = f"assert_device_ui_ready {phase}"
        positions = [
            match.start()
            for match in re.finditer(re.escape(token), gate)
            if match.start() >= execution_start
        ]
        if len(positions) != expected_count:
            raise ValueError(
                "host gate must perform the exact selected-device UI readiness "
                f"phase count for {phase}: expected {expected_count}"
            )
        readiness_phase_positions[phase] = positions
    device_contract_position = gate.index(
        '"$DEVICE_CONTRACT" \\',
        execution_start,
    )
    physical_confirmation_position = gate.index(
        'grep -qxF "android_device_kind=physical" '
        '"$OUT_DIR/device-before.txt"',
        device_contract_position,
    )
    device_ui_invocation_position = readiness_phase_positions["before-build"][0]
    helper_invocation_token = 'python3 "$PRIVATE_YAML_SOURCE_TOOL"'
    helper_invocation_position = gate.find(
        helper_invocation_token,
        execution_start,
    )
    if helper_invocation_position < 0:
        raise ValueError(
            "host gate must invoke the private YAML device-source helper "
            "in its execution flow"
        )
    if not (
        device_contract_position
        < physical_confirmation_position
        < device_ui_invocation_position
        < helper_invocation_position
    ):
        raise ValueError(
            "host gate UI readiness must run after the physical device contract "
            "and before private YAML provenance, build, install, or pm clear"
        )
    build_position = gate.index(
        'make -C "$REPO_ROOT" android-aar-arm64',
        helper_invocation_position,
    )
    install_positions = [
        match.start()
        for match in re.finditer(re.escape('"$INSTALL_DEBUG_TEST" \\'), gate)
        if match.start() >= execution_start
    ]
    mutation_positions = [
        match.start()
        for match in re.finditer(
            re.escape("DEVICE_MUTATION_STARTED=1"),
            gate,
        )
        if match.start() >= execution_start
    ]
    before_install_positions = readiness_phase_positions["before-install"]
    if (
        len(install_positions) != 2
        or len(mutation_positions) != 2
        or not all(
            readiness < mutation < install
            for readiness, mutation, install in zip(
                before_install_positions,
                mutation_positions,
                install_positions,
                strict=True,
            )
        )
        or build_position >= before_install_positions[0]
    ):
        raise ValueError(
            "host gate UI readiness must be rechecked after any long build and "
            "immediately before either install branch mutates the device"
        )
    before_pm_clear_position = readiness_phase_positions["before-pm-clear"][0]
    main_pm_clear_position = gate.index(
        'adb_shell pm clear "$PACKAGE_NAME"',
        execution_start,
    )
    test_pm_clear_position = gate.index(
        'adb_shell pm clear "$TEST_PACKAGE_NAME"',
        execution_start,
    )
    if not (
        max(install_positions)
        < before_pm_clear_position
        < main_pm_clear_position
        < test_pm_clear_position
    ):
        raise ValueError(
            "host gate UI readiness must be rechecked after install and before "
            "the acknowledged pm clear operations"
        )
    before_instrumentation_position = readiness_phase_positions[
        "before-instrumentation"
    ][0]
    instrumentation_position = gate.index(
        '"$ADB_BIN" -s "$ADB_SERIAL" shell am instrument -w -r',
        before_instrumentation_position,
    )
    if not (
        test_pm_clear_position
        < before_instrumentation_position
        < instrumentation_position
    ):
        raise ValueError(
            "host gate UI readiness must be rechecked immediately before the "
            "uninterrupted physical UI instrumentation"
        )
    private_yaml_helper_commands = continued_shell_commands(
        gate,
        helper_invocation_token,
    )
    binding_argument_tokens = (
        '--adb "$ADB_BIN"',
        '--serial "$ADB_SERIAL"',
        '--device-path "$PRIVATE_YAML_DEVICE_PATH"',
        '--fixture "$PRIVATE_YAML"',
        '--out "$PRIVATE_YAML_SOURCE_EVIDENCE"',
    )
    if not any(
        all(token in command for token in binding_argument_tokens)
        for command in private_yaml_helper_commands
    ):
        raise ValueError(
            "host gate private YAML helper binding must use the explicit adb, "
            "serial, device path, fixture, and frozen evidence path"
        )
    if not any(
        '--verify-local-evidence "$PRIVATE_YAML_SOURCE_EVIDENCE"' in command
        and '--fixture "$PRIVATE_YAML"' in command
        for command in private_yaml_helper_commands
    ):
        raise ValueError(
            "host gate must revalidate the local fixture against frozen "
            "private YAML helper evidence"
        )
    device_verification_argument_tokens = (
        '--adb "$ADB_BIN"',
        '--serial "$ADB_SERIAL"',
        '--device-path "$PRIVATE_YAML_DEVICE_PATH"',
        '--fixture "$PRIVATE_YAML"',
        '--verify-device-evidence "$PRIVATE_YAML_SOURCE_EVIDENCE"',
    )
    if not any(
        all(token in command for token in device_verification_argument_tokens)
        for command in private_yaml_helper_commands
    ):
        raise ValueError(
            "host gate must revalidate the selected device YAML and local fixture "
            "against frozen private YAML helper evidence"
        )
    for operation_token in (
        'make -C "$REPO_ROOT" android-aar-arm64',
        '"$INSTALL_DEBUG_TEST" \\',
        'adb_shell pm clear "$PACKAGE_NAME"',
        'adb_shell pm clear "$TEST_PACKAGE_NAME"',
    ):
        operation_positions = [
            match.start()
            for match in re.finditer(re.escape(operation_token), gate)
            if match.start() >= execution_start
        ]
        if not operation_positions:
            raise ValueError(
                "host gate private YAML ordering could not find required "
                f"build/install/mutation token: {operation_token}"
            )
        if any(
            helper_invocation_position >= operation_position
            for operation_position in operation_positions
        ):
            raise ValueError(
                "host gate must invoke the private YAML device-source helper "
                "before every build, install, and pm clear operation"
            )

    fixture_sha_assignment = (
        'FIXTURE_SHA256="$(private_yaml_source_value '
        'private_yaml_fixture_sha256)"'
    )
    fixture_bytes_assignment = (
        'FIXTURE_BYTES="$(private_yaml_source_value private_yaml_fixture_bytes)"'
    )
    fixture_sha_assignments = re.findall(
        r"^FIXTURE_SHA256=(.*)$",
        gate,
        flags=re.MULTILINE,
    )
    fixture_bytes_assignments = re.findall(
        r"^FIXTURE_BYTES=(.*)$",
        gate,
        flags=re.MULTILINE,
    )
    if fixture_sha_assignments != [
        '""',
        '"$(private_yaml_source_value private_yaml_fixture_sha256)"',
    ]:
        raise ValueError(
            "host gate FIXTURE_SHA256 must have one empty declaration and "
            "one value sourced only from frozen private YAML helper metadata"
        )
    if fixture_bytes_assignments != [
        '""',
        '"$(private_yaml_source_value private_yaml_fixture_bytes)"',
    ]:
        raise ValueError(
            "host gate FIXTURE_BYTES must have one empty declaration and "
            "one value sourced only from frozen private YAML helper metadata"
        )
    fixture_sha_position = gate.index(fixture_sha_assignment, execution_start)
    fixture_bytes_position = gate.index(fixture_bytes_assignment, execution_start)
    first_build_position = min(
        gate.index('make -C "$REPO_ROOT" android-aar-arm64', execution_start),
        gate.index('"$INSTALL_DEBUG_TEST" \\', execution_start),
    )
    if not (
        helper_invocation_position
        < fixture_sha_position
        < first_build_position
        and helper_invocation_position
        < fixture_bytes_position
        < first_build_position
    ):
        raise ValueError(
            "host gate must consume helper fixture metadata after binding and "
            "before build/install"
        )

    device_binding = method_body(
        gate,
        "verify_private_yaml_device_binding() {",
        "verify_private_yaml_asset_binding() {",
    )
    for token in device_verification_argument_tokens:
        require(
            device_binding,
            token,
            "host gate selected-device private YAML revalidation",
        )
    asset_binding = method_body(
        gate,
        "verify_private_yaml_asset_binding() {",
        "verify_frozen_evidence() {",
    )
    require(
        asset_binding,
        "verify_private_yaml_device_binding",
        "host gate must revalidate selected-device YAML before every frozen "
        "live-asset cross-check",
    )
    device_revalidation_position = asset_binding.index(
        "verify_private_yaml_device_binding"
    )
    live_asset_position = asset_binding.index(
        'python3 "$LIVE_YAML_ASSET_CONTRACT"'
    )
    if device_revalidation_position >= live_asset_position:
        raise ValueError(
            "host gate must revalidate selected-device YAML before every frozen "
            "live-asset cross-check"
        )
    build_install_flow = gate[
        gate.index("if ((RUN_BUILD)); then", execution_start):
        gate.index("\nfi\n\nfor artifact in", execution_start)
    ]
    build_branch, reuse_branch = build_install_flow.split("\nelse\n", 1)
    for label, branch, revalidation_token in (
        (
            "build",
            build_branch,
            "private-yaml-device-after-aar-before-install.txt",
        ),
        (
            "reuse",
            reuse_branch,
            "private-yaml-device-before-reused-install.txt",
        ),
    ):
        try:
            revalidation_position = branch.index(revalidation_token)
            mutation_position = branch.index("DEVICE_MUTATION_STARTED=1")
            install_position = branch.index('"$INSTALL_DEBUG_TEST" \\')
        except ValueError as error:
            raise ValueError(
                f"host gate {label} branch is missing device-source "
                "revalidation, mutation boundary, or exact APK install"
            ) from error
        if not (
            revalidation_position < mutation_position < install_position
        ):
            raise ValueError(
                f"host gate {label} branch must revalidate selected-device YAML "
                "before installing APKs or declaring device mutation"
            )
    before_asset_position = gate.index(
        'verify_private_yaml_asset_binding "before"',
        execution_start,
    )
    first_pm_clear_position = gate.index(
        'adb_shell pm clear "$PACKAGE_NAME"',
        execution_start,
    )
    after_asset_position = gate.index(
        'verify_private_yaml_asset_binding "after"',
        first_pm_clear_position,
    )
    before_summary_asset_position = gate.index(
        'verify_private_yaml_asset_binding "before-summary"',
        after_asset_position,
    )
    summary_position = gate.index(
        'SUMMARY_TMP="$OUT_DIR/.summary.txt.tmp"',
        before_summary_asset_position,
    )
    if not (
        before_asset_position
        < first_pm_clear_position
        < after_asset_position
        < before_summary_asset_position
        < summary_position
    ):
        raise ValueError(
            "host gate must revalidate device YAML with frozen APK evidence "
            "before pm clear, after the UI journey, and before the pass summary"
        )

    live_yaml_commands = continued_shell_commands(
        gate,
        'python3 "$LIVE_YAML_ASSET_CONTRACT"',
    )
    if not live_yaml_commands:
        raise ValueError(
            "host gate must invoke the live YAML asset evidence contract"
        )
    for command in live_yaml_commands:
        for token in (
            '--fixture "$PRIVATE_YAML"',
            '--private-yaml-source-evidence "$PRIVATE_YAML_SOURCE_EVIDENCE"',
            '--test-apk "$TEST_APK"',
            '--app-apk "$APP_APK"',
            "--out ",
        ):
            require(
                command,
                token,
                "host gate live YAML asset frozen metadata cross-check",
            )

    freeze_start_token = 'cp "$BUILD_EVIDENCE" "$FROZEN_CANONICAL_BUILD_EVIDENCE"'
    freeze_end_token = 'FROZEN_BUILD_EVIDENCE_SHA256="$('
    try:
        freeze_start = gate.index(freeze_start_token, execution_start)
        freeze_end = gate.index(freeze_end_token, freeze_start)
    except ValueError as error:
        raise ValueError(
            "host gate is missing the canonical/private combined evidence freeze"
        ) from error
    frozen_combined_evidence = gate[freeze_start:freeze_end]
    canonical_cat = 'cat "$FROZEN_CANONICAL_BUILD_EVIDENCE"'
    private_yaml_cat = 'cat "$PRIVATE_YAML_SOURCE_EVIDENCE"'
    if (
        frozen_combined_evidence.count(canonical_cat) != 1
        or frozen_combined_evidence.count(private_yaml_cat) != 1
        or frozen_combined_evidence.index(canonical_cat)
        >= frozen_combined_evidence.index(private_yaml_cat)
    ):
        raise ValueError(
            "host gate frozen combined evidence must contain exactly one "
            "canonical build evidence followed by exactly one private YAML evidence"
        )

    frozen_evidence_verifier = method_body(
        gate,
        "verify_frozen_evidence() {",
        "capture_primary_display_png() {",
    )
    for token in (
        'cmp -s "$FROZEN_CANONICAL_BUILD_EVIDENCE" "$BUILD_EVIDENCE"',
        '"$PRIVATE_YAML_SOURCE_EVIDENCE_SHA256"',
        '"$FROZEN_BUILD_EVIDENCE_SHA256"',
        "Canonical build evidence changed during the full UI journey.",
        "Private YAML device-source evidence changed during the full UI journey.",
        "Frozen combined evidence changed during the full UI journey.",
    ):
        require(
            frozen_evidence_verifier,
            token,
            "host gate frozen canonical/private/combined drift verifier",
        )

    for token in (
        "--acknowledge-app-data-clear",
        "pm clear destroys all saved NetPilot profiles",
        "android_debug_build_evidence.py",
        "assert_android_device_contract.sh",
        "assert_android_installed_apk_contract.sh",
        "assert_android_live_yaml_test_asset.py",
        "assert_android_instrumentation_one_test.py",
        "assert_android_full_ui_journey_evidence.py",
        "assert_android_full_ui_cleanup_evidence.py",
        "source_sha256",
        "aar_sha256",
        "app_apk_sha256",
        "test_apk_sha256",
        "boot_id",
        "device_api",
        "device_abi",
        "same_app_state_between_steps=true",
        "browser_acceptance_source=android_action_view_ui",
        "browser_page_render_proof=accessibility_site_feature_allowlist",
        "full-ui-evidence-contract.txt",
        "final-cleanup-evidence-contract.txt",
        'am force-stop "$TEST_PACKAGE_NAME"',
        'am force-stop "$PACKAGE_NAME"',
        "final_cleanup_verification=passed",
        "test_package_uninstall=passed",
        'mv "$SUMMARY_TMP" "$OUT_DIR/summary.txt"',
        "shell_l4_probe_used=false",
        "failure_cleanup_strategy=",
        "capture_failure_scene()",
        "failure_scene_capture_before_cleanup=",
        "failure_scene_screenshot_png_contract=",
        "failure_scene_hierarchy_contract=",
        "failure_scene_hierarchy_remote_cleanup=",
        "capture_exit_screenshot()",
        "exit_screenshot_png_contract=",
    ):
        require(gate, token, "host gate")
    if gate.count('pm clear "$PACKAGE_NAME"') != 1:
        raise ValueError("host gate must clear main app state exactly once before the journey")
    if gate.count('pm clear "$TEST_PACKAGE_NAME"') != 1:
        raise ValueError("host gate must clear test app state exactly once before the journey")
    if gate.count('python3 "$CLEANUP_EVIDENCE_CONTRACT"') != 2:
        raise ValueError(
            "host gate must structurally verify both failure and final cleanup output"
        )
    completed_attempt_flag = "--require-completed-export-attempt"
    if gate.count(completed_attempt_flag) != 1:
        raise ValueError(
            "host gate must require one completed export attempt on final cleanup only"
        )
    failure_cleanup = method_body(
        gate,
        "run_failure_cleanup_stop() {",
        "run_final_cleanup_verification() {",
    )
    for token in (
        "terminating the stale test runner while preserving the target URI grant",
        "recovering the persistent export lease and invoking production Host Stop",
        "terminating the target only after export-lease recovery",
    ):
        require(
            failure_cleanup,
            token,
            "failure cleanup URI-grant preserving order",
        )
    force_stop_test_position = failure_cleanup.index(
        'adb_shell am force-stop "$TEST_PACKAGE_NAME"'
    )
    cleanup_instrumentation_position = failure_cleanup.index(
        '"$TEST_PACKAGE_NAME/$RUNNER"'
    )
    force_stop_target_position = failure_cleanup.index(
        'adb_shell am force-stop "$PACKAGE_NAME"'
    )
    if not (
        force_stop_test_position
        < cleanup_instrumentation_position
        < force_stop_target_position
    ):
        raise ValueError(
            "failure cleanup must stop only the stale test runner, recover the persisted "
            "export lease while the target URI grant remains valid, then stop the target"
        )
    forbid(
        failure_cleanup,
        completed_attempt_flag,
        "failure cleanup before export completion",
    )
    final_cleanup = method_body(
        gate,
        "run_final_cleanup_verification() {",
        "capture_final_contracts() {",
    )
    require(
        final_cleanup,
        completed_attempt_flag,
        "final cleanup completed export attempt receipt",
    )
    forbid(
        gate,
        "NETPILOT_FULL_UI_CLEANUP_VERIFICATION=passed",
        "host gate",
    )
    screenshot_capture = method_body(
        gate,
        "capture_primary_display_png() {",
        "capture_exit_screenshot() {",
    )
    for token in (
        "dumpsys SurfaceFlinger --display-id",
        r"'s/^Display \([0-9][0-9]*\) (HWC display 0):.*$/\1/p'",
        "primary_display_id_not_unique",
        'screencap -d "$display_id" -p',
        '[[ ! -s "$screenshot_tmp" ]]',
        "89504e470d0a1a0a",
        "invalid_png_magic",
        'mv "$screenshot_tmp" "$screenshot_path"',
        "printf '%s_png_contract=passed",
        "printf '%s_png_contract=failed",
    ):
        require(screenshot_capture, token, "fail-closed exit screenshot capture")
    if screenshot_capture.count('screencap -d "$display_id" -p') != 1:
        raise ValueError(
            "exit screenshot capture must invoke one explicit primary-display screencap"
        )
    if screenshot_capture.count("89504e470d0a1a0a") != 1:
        raise ValueError("exit screenshot capture must verify one exact PNG magic value")
    forbid(
        screenshot_capture,
        "exec-out screencap -p",
        "fail-closed exit screenshot capture",
    )
    for token in (
        'capture_primary_display_png "screenshot-exit" "screenshot_exit"',
        '"screenshot-failure-before-cleanup"',
        '"failure_scene_screenshot"',
    ):
        require(gate, token, "distinct pre-cleanup and exit screenshot capture")

    hierarchy_capture = method_body(
        gate,
        "capture_failure_scene_hierarchy() {",
        "capture_failure_scene() {",
    )
    for token in (
        '"/data/local/tmp/netpilot-full-ui-failure-window-$$.xml"',
        '"$OUT_DIR/window-hierarchy-failure-before-cleanup.xml"',
        'shell uiautomator dump "$remote_path"',
        'pull "$remote_path" "$hierarchy_tmp"',
        '[[ ! -s "$hierarchy_tmp" ]]',
        "tree = ET.parse(path)",
        "root = tree.getroot()",
        'root.tag != "hierarchy"',
        'list(root.iter("node"))',
        "if not nodes:",
        "if not packages:",
        '"content-desc"',
        '"state-description"',
        'node.set(attribute, f"[redacted {attribute} chars={len(value)}]")',
        "os.replace(redacted_path, path)",
        'node.attrib.get("resource-id", "") == "netpilot.config.scroll"',
        'node.attrib.get("class", "") == "android.widget.EditText"',
        'len(node.attrib.get("text", "")) > 128',
        "hierarchy_redacted_attribute_count=",
        "hierarchy_sensitive_ui=",
        "failure_scene_hierarchy_text_redaction=passed",
        "failure_scene_hierarchy_sensitive_ui=",
        'mv "$hierarchy_tmp" "$hierarchy_path"',
        "failure_scene_hierarchy_contract=passed",
        "failure_scene_hierarchy_contract=failed",
        "remote_final_cleanup_failed",
    ):
        require(hierarchy_capture, token, "pre-cleanup UI hierarchy capture")
    remote_cleanup_token = 'shell rm -f "$remote_path"'
    if hierarchy_capture.count(remote_cleanup_token) != 2:
        raise ValueError(
            "pre-cleanup UI hierarchy capture must make exactly two remote cleanup attempts"
        )
    remote_prepare_position = hierarchy_capture.index(remote_cleanup_token)
    dump_position = hierarchy_capture.index('shell uiautomator dump "$remote_path"')
    pull_position = hierarchy_capture.index('pull "$remote_path" "$hierarchy_tmp"')
    remote_final_position = hierarchy_capture.rindex(remote_cleanup_token)
    if not (
        remote_prepare_position
        < dump_position
        < pull_position
        < remote_final_position
    ):
        raise ValueError(
            "pre-cleanup UI hierarchy capture must remove stale state, dump, pull, "
            "then remove the remote artifact"
        )
    forbid(
        hierarchy_capture,
        "uiautomator dump --compressed",
        "pre-cleanup UI hierarchy capture",
    )

    failure_scene_capture = method_body(
        gate,
        "capture_failure_scene() {",
        "capture_exit_diagnostics() {",
    )
    for token in (
        "capture_failure_scene_screenshot",
        "capture_failure_scene_hierarchy",
        'FAILURE_SCENE_SCREENSHOT_CAPTURE_STATUS="omitted_hierarchy_unverified"',
        'FAILURE_SCENE_SCREENSHOT_CAPTURE_STATUS="omitted_sensitive_ui"',
        '[[ "$FAILURE_SCENE_SENSITIVE_UI_STATUS" == "true" ]]',
        'FAILURE_SCENE_CAPTURE_BEFORE_CLEANUP_STATUS="passed"',
        'FAILURE_SCENE_CAPTURE_STATUS="passed"',
        'FAILURE_SCENE_CAPTURE_STATUS="failed"',
        "failure-scene-capture-result.txt",
        "failure_scene_sensitive_ui=",
    ):
        require(failure_scene_capture, token, "pre-cleanup failure scene coordinator")

    failure_exit = method_body(gate, "on_exit() {", "trap on_exit EXIT")
    capture_before_cleanup = "capture_failure_scene || true"
    force_stop_cleanup = "run_failure_cleanup_stop || true"
    post_cleanup_diagnostics = "capture_exit_diagnostics || true"
    for token in (
        capture_before_cleanup,
        force_stop_cleanup,
        post_cleanup_diagnostics,
    ):
        require(failure_exit, token, "failure exit ordering")
    if not (
        failure_exit.index(capture_before_cleanup)
        < failure_exit.index(force_stop_cleanup)
        < failure_exit.index(post_cleanup_diagnostics)
    ):
        raise ValueError(
            "failure scene capture must precede force-stop cleanup and post-cleanup diagnostics"
        )
    for forbidden in (
        "curl ",
        "wget ",
        "openssl s_client",
        "nc ",
        "netcat ",
        "ping ",
        "getent ",
        "nslookup ",
        "dig ",
    ):
        forbid(gate, forbidden, "host gate")

    for token in (
        "runtimeRequiresStop(status)",
        "FullPhysicalUiFixtureDocuments.cleanupGateDocuments(context)",
        "FullPhysicalUiFixtureDocuments.remainingGateDocumentCount(context)",
        "instrumentation.sendStatus(",
        '"netpilot_full_ui_cleanup_verification"',
        '"netpilot_full_ui_cleanup_lifecycle"',
        '"netpilot_full_ui_cleanup_fixture_count"',
        '"netpilot_full_ui_cleanup_export_count"',
        '"netpilot_full_ui_cleanup_export_obligation_count"',
        '"netpilot_full_ui_cleanup_export_obligation_before"',
        '"netpilot_full_ui_cleanup_export_attempt_state_before"',
        '"netpilot_full_ui_cleanup_export_attempt_state_after"',
        '"netpilot_full_ui_cleanup_export_binding_state"',
        '"netpilot_full_ui_cleanup_export_media_delta_count"',
        '"netpilot_full_ui_cleanup_export_media_verified_count"',
        '"netpilot_full_ui_cleanup_export_media_deleted_count"',
        '"netpilot_full_ui_cleanup_export_media_already_absent_count"',
        '"netpilot_full_ui_cleanup_callback_to_media_uri_match"',
        '"netpilot_full_ui_cleanup_callback_uri_unavailable_after_delete"',
        '"netpilot_full_ui_cleanup_preexisting_document_deleted_count"',
        "CLEANUP_STATUS_CODE",
    ):
        require(cleanup, token, "cleanup instrumentation")

    for token in (
        "MediaStore.Downloads.EXTERNAL_CONTENT_URI",
        "Environment.DIRECTORY_DOWNLOADS",
        "deleteExactAndConfirm",
        "check(deleted == 1)",
        "check(!documentExists(context, uri))",
        "remainingGateDocumentCount(context) == 0",
    ):
        require(fixture_documents, token, "private fixture document owner")
    for token in (
        'private const val TRACKED_EXPORT_URIS = "tracked_export_uris"',
        "data class FullPhysicalUiExportBaseline(",
        "fun captureExportBaseline(",
        "fun registerExportCleanupObligation(",
        "fun recordExportCallbackCleanupObligation(",
        "fun bindExportCleanupObligation(",
        "fun cleanupExportObligation(",
        "fun deleteVerifiedExportAndConfirm(",
        "fun remainingExportCleanupObligationCount(",
        "fun resolveVerifiedCreatedExport(",
        "fun providerNameNormalization(",
        "MediaStore.getVersion(",
        "MediaStore.getGeneration(",
        "Build.VERSION.SDK_INT >= Build.VERSION_CODES.R",
        "currentMediaStoreCreationFence(context)",
        "mediaStoreCreationSequenceColumn()",
        "CREATION_FENCE_GENERATION_ADDED",
        "CREATION_FENCE_ROW_ID_AFTER_MAX_BASELINE",
        "MediaStore.getMediaUri(context, callbackUri)",
        "resolveExactCallbackMediaStoreUri(",
        "DocumentsContract.isDocumentUri(context, callbackUri)",
        "DocumentsContract.deleteDocument(context.contentResolver",
        "scanExactApi29CallbackFile(",
        "Os.fstat(it.fileDescriptor)",
        "MediaStore.MediaColumns.GENERATION_ADDED",
        "MediaStore.MediaColumns.IS_PENDING",
        "MediaStore.MediaColumns.VOLUME_NAME",
        "generationAdded > baseline.mediaStoreGeneration",
        "private fun documentMatches(",
        "expectedSha256",
        "MessageDigest.getInstance(\"SHA-256\")",
        "check(verifiedCandidates.size == rawCandidates.size)",
        "private data class MediaStoreRowIdentity(",
        "private fun requireMediaStoreRowIdentity(",
        "private fun awaitExactCallbackMediaStoreRow(",
        "private fun queryExactCallbackMediaStoreRow(",
        "EXPORT_CALLBACK_UNAVAILABLE_TIMEOUT_MS = 15_000L",
        "EXPORT_CALLBACK_UNAVAILABLE_POLL_INTERVAL_MS = 100L",
        "fun awaitCallbackUriInaccessibleAfterDelete(",
        "EXPORT_CLEANUP_BINDING_BOUND_ALREADY_ABSENT",
        "EXPORT_ATTEMPT_STATE_NOT_ATTEMPTED",
        "EXPORT_ATTEMPT_STATE_ACTIVE",
        "EXPORT_ATTEMPT_STATE_COMPLETED",
        "exportAttemptState(context) == EXPORT_ATTEMPT_STATE_NOT_ATTEMPTED",
        "permits exactly one diagnostics export attempt",
        "fun exactMediaStoreRowUnavailable(",
        "fun documentDisplayName(",
        "OpenableColumns.DISPLAY_NAME",
        "check(documentDisplayName(context, uri) == fileName)",
        ".remove(LEGACY_TRACKED_EXPORT_NAMES)",
    ):
        require(
            fixture_documents,
            token,
            "URI-only collision-safe diagnostics export cleanup",
        )
    if fixture_documents.count("MediaStore.getMediaUri(context, callbackUri)") != 1:
        raise ValueError(
            "URI-only collision-safe diagnostics export cleanup must use the platform callback "
            "mapping only inside the API 30+ resolver branch"
        )
    safe_provider_file_name = method_body(
        fixture_documents,
        "private fun requireSafeProviderFileName(",
        "private fun ByteArray.toHex()",
    )
    for token in (
        'fileName != "."',
        'fileName != ".."',
        "fileName == fileName.trim()",
        "fileName.toByteArray(Charsets.UTF_8).size <= 255",
        "!unsafeFileName.containsMatchIn(fileName)",
    ):
        require(
            safe_provider_file_name,
            token,
            "safe provider actual-name basename policy",
        )
    for token in (
        "\\\\u0000-\\\\u001f",
        "\\\\u007f-\\\\u009f",
    ):
        require(
            fixture_documents,
            token,
            "safe provider actual-name C0/C1 policy",
        )
    callback_binding = method_body(
        fixture_documents,
        "fun bindExportCleanupObligation(",
        "fun recordExportCallbackCleanupObligation(",
    )
    for token in (
        "resolveExactCallbackMediaStoreUri(",
        "requireMediaStoreRowIdentity(context, callbackMediaUri) ==",
        "requireMediaStoreRowIdentity(context, verified.mediaStoreUri)",
        "obligation.mediaStoreVolumeName == verified.mediaStoreVolumeName",
        "obligation.mediaStoreRowID == verified.mediaStoreRowID",
        "obligation.mediaStoreGenerationAdded == verified.mediaStoreGenerationAdded",
        "documentDisplayName(context, verified.cleanupUri) == verified.displayName",
        "verified.cleanupUri == callbackUri",
        "verified.mediaStoreGenerationAdded > baseline.mediaStoreGeneration",
        "requireDocumentCreationSequence(context, verified.mediaStoreUri) >",
        "baseline.mediaStoreGeneration",
        "documentMatches(",
        ".putString(EXPORT_OBLIGATION_CALLBACK_URI, callbackUri.toString())",
        ".putString(EXPORT_OBLIGATION_MEDIASTORE_URI, verified.mediaStoreUri.toString())",
        ".putString(EXPORT_OBLIGATION_ACTUAL_NAME, verified.displayName)",
        ".commit()",
    ):
        require(
            callback_binding,
            token,
            "persisted callback to MediaStore export binding",
        )
    callback_checkpoint = method_body(
        fixture_documents,
        "fun recordExportCallbackCleanupObligation(",
        "fun completeExportCleanupObligation(",
    )
    for token in (
        "obligation.callbackUri == null",
        "obligation.mediaStoreUri == null",
        "obligation.actualDisplayName == null",
        'callbackUri.scheme == "content"',
        "could not persist the exact diagnostics callback before MediaStore resolution",
        "resolveExactCallbackMediaStoreUri(",
        "awaitExactCallbackMediaStoreRow(",
        "val persistSnapshot: (ExactCallbackMediaStoreRowSnapshot) -> Unit = { snapshot ->",
        "api29CallbackMediaStoreSnapshot(",
        "AwaitedExactCallbackMediaStoreRow(snapshot = snapshot, queryCount = 1)",
        "onFirstVisibleRow = persistSnapshot",
        ".putString(EXPORT_OBLIGATION_CALLBACK_URI, callbackUri.toString())",
        ".putString(EXPORT_OBLIGATION_MEDIASTORE_URI, mediaStoreUri.toString())",
        "EXPORT_OBLIGATION_MEDIASTORE_VOLUME",
        "snapshot.identity.volumeName",
        "EXPORT_OBLIGATION_MEDIASTORE_ROW_ID",
        "snapshot.identity.id",
        "EXPORT_OBLIGATION_MEDIASTORE_GENERATION_ADDED",
        "snapshot.generationAdded",
        ".commit()",
    ):
        require(
            callback_checkpoint,
            token,
            "persisted exact callback row checkpoint before provider-name validation",
        )
    completion_guard = method_body(
        fixture_documents,
        "fun completeExportCleanupObligation(",
        "fun cleanupExportObligation(",
    )
    for token in (
        "val obligation = requireExportCleanupObligation(context)",
        "val exactMediaUri = requireNotNull(obligation.mediaStoreUri)",
        "exactMediaStoreRowUnavailable(context, exactMediaUri)",
        "obligation.callbackUri?.let",
        "awaitCallbackUriInaccessibleAfterDelete(context, callbackUri)",
        "completeAndClearExportCleanupObligation(context)",
    ):
        require(
            completion_guard,
            token,
            "fail-closed terminal export cleanup receipt",
        )
    resolved_export = method_body(
        fixture_documents,
        "fun resolveVerifiedCreatedExport(",
        "fun providerNameNormalization(",
    )
    for token in (
        "val mediaStoreUri = resolveExactCallbackMediaStoreUri(",
        "queryExactCallbackMediaStoreRow(context, mediaStoreUri)",
        "snapshot.isPending == 0",
        "snapshot.identity.volumeName",
        "snapshot.identity.id",
        "snapshot.displayName == actualDisplayName",
        "generationAdded > baseline.mediaStoreGeneration",
        "val verifiedContentUri = if (Build.VERSION.SDK_INT == Build.VERSION_CODES.Q)",
        "documentMatches(context, verifiedContentUri, expectedBytes, expectedSha256)",
        "cleanupUri = verifiedContentUri",
        "exactCallbackRowQueryCount =",
        "checkNotNull(obligation.exactCallbackRowQueryCount) + 1",
    ):
        require(
            resolved_export,
            token,
            "exact generation-fenced callback MediaStore row verification",
        )
    callback_media_resolver = method_body(
        fixture_documents,
        "private fun resolveExactCallbackMediaStoreUri(",
        "private fun recoverExportCallbackCheckpoint(",
    )
    for token in (
        "documentMatches(context, callbackUri, expectedBytes, expectedSha256)",
        "Build.VERSION.SDK_INT >= Build.VERSION_CODES.R",
        "MediaStore.getMediaUri(context, callbackUri)",
        "Build.VERSION.SDK_INT == Build.VERSION_CODES.Q",
        "CREATION_FENCE_ROW_ID_AFTER_MAX_BASELINE",
        "callbackUri.authority == DOWNLOADS_DOCUMENTS_AUTHORITY",
        "DocumentsContract.isDocumentUri(context, callbackUri)",
        "DocumentsContract.getDocumentId(callbackUri)",
        "DOWNLOADS_CREATED_DOCUMENT_ID.matches(callbackDocumentID)",
        "val callbackFileIdentity = requireOpenFileIdentity(context, callbackUri)",
        "requireCanonicalApi29DownloadsFile(",
        "scanExactApi29CallbackFile(",
        "ContentUris.parseId(scannedMediaStoreUri)",
        "scannedMediaStoreRowID > baseline.mediaStoreGeneration",
        "MediaStore.Files.getContentUri(MediaStore.VOLUME_EXTERNAL)",
        "scannedMediaStoreRowID,",
        "val callbackPathStat = Os.stat(callbackFile.path)",
        "OpenFileIdentity(",
        ") == callbackFileIdentity",
    ):
        require(
            callback_media_resolver,
            token,
            "API 29 exact callback MediaStore resolver",
        )
    for forbidden in (
        "DISPLAY_NAME} = ?",
        "DISPLAY_NAME} LIKE ?",
        "catch (_: SecurityException)",
        "catch (_: Throwable)",
    ):
        forbid(
            callback_media_resolver,
            forbidden,
            "API 29 exact callback MediaStore resolver",
        )
    api29_callback_file_mapping = method_body(
        fixture_documents,
        "private fun requireCanonicalApi29DownloadsFile(",
        "private fun requireOpenFileIdentity(",
    )
    for token in (
        'context.contentResolver.openFileDescriptor(callbackUri, "r")',
        'Os.readlink("/proc/self/fd/${it.fd}")',
        "File(rawPath).canonicalFile",
        "Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS)",
        "callbackFile.parentFile == downloadsDirectory",
        "callbackFile.name == expectedDisplayName && callbackFile.isFile",
        "MediaScannerConnection.scanFile(",
        "arrayOf(callbackFile.path)",
        'arrayOf("text/plain")',
        "CountDownLatch(1)",
        "AtomicReference<Uri?>()",
        "latch.await(EXPORT_CALLBACK_UNAVAILABLE_TIMEOUT_MS, TimeUnit.MILLISECONDS)",
        "scannedPath.get() == callbackFile.path",
        "uri.scheme == \"content\" && uri.authority == MediaStore.AUTHORITY",
    ):
        require(
            api29_callback_file_mapping,
            token,
            "API 29 exact callback file to MediaStore mapping",
        )
    api29_creation_fence = method_body(
        fixture_documents,
        "private fun currentMediaStoreCreationFence(",
        "fun registerExportCleanupObligation(",
    )
    for token in (
        "Build.VERSION.SDK_INT == Build.VERSION_CODES.Q",
        "MediaStore.Downloads.EXTERNAL_CONTENT_URI",
        '"fence-${UUID.randomUUID().toString().replace("-", "").take(20)}.yaml"',
        "MediaStore.MediaColumns.IS_PENDING, 1",
        "ContentUris.parseId(fenceUri)",
        "check(fenceID > 0)",
        "deleteExactAndConfirm(context, fenceUri)",
    ):
        require(
            api29_creation_fence,
            token,
            "API 29 exact sentinel row-id creation fence",
        )
    open_file_identity = method_body(
        fixture_documents,
        "private fun openFileIdentityOrNull(",
        "private fun awaitExactCallbackMediaStoreRow(",
    )
    for token in (
        'context.contentResolver.openFileDescriptor(uri, "r")',
        "catch (_: FileNotFoundException)",
        "Os.fstat(it.fileDescriptor)",
        "OpenFileIdentity(device = stat.st_dev, inode = stat.st_ino)",
    ):
        require(
            open_file_identity,
            token,
            "API 29 callback file identity",
        )
    for forbidden in ("catch (_: SecurityException)", "catch (_: Throwable)"):
        forbid(
            open_file_identity,
            forbidden,
            "API 29 callback file identity",
        )
    exact_row_publication = method_body(
        fixture_documents,
        "private fun awaitExactCallbackMediaStoreRow(",
        "private fun queryExactCallbackMediaStoreRow(",
    )
    for token in (
        "SystemClock.elapsedRealtime() + EXPORT_CALLBACK_UNAVAILABLE_TIMEOUT_MS",
        "var queryCount = 0",
        "do {",
        "queryCount += 1",
        "queryExactCallbackMediaStoreRow(context, mediaStoreUri)",
        "onFirstVisibleRow(snapshot)",
        "snapshot.identity == first.identity",
        "snapshot.generationAdded == first.generationAdded",
        "snapshot.isPending == 0",
        "SystemClock.sleep(EXPORT_CALLBACK_UNAVAILABLE_POLL_INTERVAL_MS)",
        "} while (SystemClock.elapsedRealtime() < deadline)",
        "did not become published and non-pending",
        "cleanup obligation retained",
    ):
        require(
            exact_row_publication,
            token,
            "bounded exact callback MediaStore row publication",
        )
    exact_row_query = method_body(
        fixture_documents,
        "private fun queryExactCallbackMediaStoreRow(",
        "private fun requireMediaStoreRowIdentity(",
    )
    for token in (
        "MediaStore.MediaColumns._ID",
        "MediaStore.MediaColumns.VOLUME_NAME",
        "val creationSequenceColumn = mediaStoreCreationSequenceColumn()",
        "creationSequenceColumn",
        "MediaStore.MediaColumns.IS_PENDING",
        "MediaStore.MediaColumns.DISPLAY_NAME",
        "catch (_: FileNotFoundException)",
        "check(!it.moveToNext())",
    ):
        require(
            exact_row_query,
            token,
            "direct exact callback MediaStore row query",
        )
    forbid(
        exact_row_query,
        "catch (_: SecurityException)",
        "fail-closed direct exact callback MediaStore row query",
    )
    persisted_export_cleanup = method_body(
        fixture_documents,
        "fun cleanupExportObligation(",
        "fun remainingExportCleanupObligationCount(",
    )
    for token in (
        "obligation.mediaStoreUri == null && obligation.callbackUri != null",
        "recoverExportCallbackCheckpoint(",
        "obligation = requireExportCleanupObligation(context)",
        "check(rawCandidates.size == 1)",
        "check(verifiedCandidates.size == rawCandidates.size)",
        "val persistedIdentity = MediaStoreRowIdentity(",
        "requireMediaStoreRowIdentity(context, exactMediaUri) ==",
        "persistedIdentity",
        "obligation.mediaStoreGenerationAdded",
        "obligation.actualDisplayName?.let",
        "refusing name-based discovery or deletion",
        "check(deleteIfPresentAndConfirm(context, uri))",
        "check(exactMediaStoreRowUnavailable(context, uri))",
        "cleanup obligation retained for an idempotent retry",
        "EXPORT_CLEANUP_BINDING_BOUND_ALREADY_ABSENT",
        "exactMediaStoreRowUnavailable(context, exactMediaUri)",
        "awaitCallbackUriInaccessibleAfterDelete(context, uri)",
    ):
        require(
            persisted_export_cleanup,
            token,
            "fail-closed persisted export cleanup obligation",
        )
    recovered_callback_checkpoint = method_body(
        fixture_documents,
        "private fun recoverExportCallbackCheckpoint(",
        "private fun requireCanonicalApi29DownloadsFile(",
    )
    for token in (
        "obligation.mediaStoreUri == null && obligation.callbackUri != null",
        "FullPhysicalUiExportBaseline(",
        "resolveExactCallbackMediaStoreUri(",
        "awaitExactCallbackMediaStoreRow(",
        ".putString(EXPORT_OBLIGATION_MEDIASTORE_URI, mediaStoreUri.toString())",
        "snapshot.identity.volumeName",
        "snapshot.identity.id",
        "snapshot.generationAdded",
        "EXPORT_OBLIGATION_EXACT_ROW_QUERY_COUNT",
        "published.queryCount",
    ):
        require(
            recovered_callback_checkpoint,
            token,
            "callback-only exact export cleanup checkpoint recovery",
        )
    delete_position = persisted_export_cleanup.index(
        "check(deleteIfPresentAndConfirm(context, uri))"
    )
    exact_absence_position = persisted_export_cleanup.index(
        "check(exactMediaStoreRowUnavailable(context, uri))",
        delete_position,
    )
    callback_absence_position = persisted_export_cleanup.index(
        "awaitCallbackUriInaccessibleAfterDelete(context, boundCallbackUri)",
        exact_absence_position,
    )
    terminal_receipt_position = persisted_export_cleanup.rindex(
        "completeAndClearExportCleanupObligation(context)"
    )
    if not (
        delete_position
        < exact_absence_position
        < callback_absence_position
        < terminal_receipt_position
    ):
        raise ValueError(
            "persisted export cleanup must prove exact row query/read absence before accepting "
            "callback inaccessibility and publishing its terminal receipt"
        )
    exact_row_unavailable = method_body(
        fixture_documents,
        "fun exactMediaStoreRowUnavailable(",
        "private fun callbackUriInaccessibleAfterDelete(",
    )
    for token in (
        "catch (_: FileNotFoundException)",
        "return !queryable && !readable",
    ):
        require(
            exact_row_unavailable,
            token,
            "fail-closed exact MediaStore row absence proof",
        )
    if exact_row_unavailable.count("catch (_: FileNotFoundException)") != 2:
        raise ValueError(
            "fail-closed exact MediaStore row absence proof must distinguish exactly two "
            "FileNotFoundException absence paths"
        )
    forbid(
        exact_row_unavailable,
        "catch (_: SecurityException)",
        "fail-closed exact MediaStore row absence proof",
    )
    callback_unavailable = method_body(
        fixture_documents,
        "private fun callbackUriInaccessibleAfterDelete(",
        "fun documentDisplayName(",
    )
    for token in (
        "catch (_: FileNotFoundException)",
        "catch (_: SecurityException)",
        "return !queryable && !readable",
        "fun awaitCallbackUriInaccessibleAfterDelete(",
        "SystemClock.sleep(EXPORT_CALLBACK_UNAVAILABLE_POLL_INTERVAL_MS)",
        "} while (SystemClock.elapsedRealtime() < deadline)",
    ):
        require(
            callback_unavailable,
            token,
            "bounded callback URI inaccessibility proof after exact delete",
        )
    if callback_unavailable.count("catch (_: FileNotFoundException)") != 2:
        raise ValueError(
            "callback URI inaccessibility proof must distinguish exactly two "
            "FileNotFoundException paths"
        )
    if callback_unavailable.count("catch (_: SecurityException)") != 2:
        raise ValueError(
            "callback URI inaccessibility proof must distinguish exactly two "
            "SecurityException paths"
        )
    for forbidden in (
        "runCatching",
        "getOrDefault(false)",
    ):
        forbid(
            callback_unavailable,
            forbidden,
            "exact row and callback URI unavailability proofs",
        )
    for forbidden in (
        "fun registerExpectedExport(",
        "trackedValues(context, TRACKED_EXPORT_NAMES)",
        "exactExportMediaStoreUris(context, fileName).forEach",
        "private fun exactExportMediaStoreUris(",
        "MediaStore.Files.getContentUri(MediaStore.VOLUME_EXTERNAL_PRIMARY)",
        "awaitUniqueNewExportMediaStoreUri(",
        "awaitUniqueUnboundExportMediaStoreUri(",
        "contentResolver.delete(exportedDocumentUri",
    ):
        forbid(
            fixture_documents,
            forbidden,
            "URI-only collision-safe diagnostics export cleanup",
        )
    for token in (
        'check(callbackUri == null || callbackUri.scheme == "content")',
        'check(mediaStoreUri == null || mediaStoreUri.scheme == "content")',
        "val exactMediaCheckpointParts = listOf(",
        "exactMediaCheckpointParts.all { it == null }",
        "exactMediaCheckpointParts.all { it != null }",
        "if (mediaStoreUri != null)",
        "check(callbackUri != null)",
        ".putString(EXPORT_ATTEMPT_STATE, EXPORT_ATTEMPT_STATE_ACTIVE)",
        ".putString(EXPORT_ATTEMPT_STATE, EXPORT_ATTEMPT_STATE_COMPLETED)",
        "active diagnostics export attempt omitted its cleanup obligation",
    ):
        require(
            fixture_documents,
            token,
            "persisted export URI lowercase content scheme",
        )
    export_cleanup = method_body(
        fixture_documents,
        "fun cleanupTrackedExportDocuments(",
        "fun remainingTrackedExportDocumentCount(",
    )
    for token in (
        "trackedValues(context, TRACKED_EXPORT_URIS)",
        "trackedDocumentAccessible(context, uri)",
        "DocumentsContract.deleteDocument(context.contentResolver, uri)",
        ".remove(TRACKED_EXPORT_URIS)",
    ):
        require(
            export_cleanup,
            token,
            "URI-only diagnostics export cleanup",
        )
    forbid(
        export_cleanup,
        "exactExportMediaStoreUris(",
        "URI-only diagnostics export cleanup",
    )
    verified_export_delete = method_body(
        fixture_documents,
        "fun deleteVerifiedExportAndConfirm(",
        "fun cleanupGateDocuments(",
    )
    for token in (
        "Build.VERSION.SDK_INT == Build.VERSION_CODES.Q",
        "DocumentsContract.deleteDocument(context.contentResolver, verified.cleanupUri)",
        "awaitCallbackUriInaccessibleAfterDelete(context, verified.cleanupUri)",
        "deleteExactAndConfirm(context, verified.mediaStoreUri)",
    ):
        require(
            verified_export_delete,
            token,
            "API 29 exact callback export deletion",
        )
    tracked_document_access = method_body(
        fixture_documents,
        "private fun trackedDocumentAccessible(",
        "fun captureExportBaseline(",
    )
    for token in (
        "documentExists(context, uri)",
        "catch (_: FileNotFoundException)",
        "catch (_: SecurityException)",
    ):
        require(
            tracked_document_access,
            token,
            "idempotent tracked callback URI retirement",
        )

    for token in (
        "INSTRUMENTATION_STATUS_CODE",
        "STAGE_STATUS_CODE = 2",
        "system_picker_import_cancelled_zero_profiles",
        "system_picker_diagnostics_export_verified",
        "browser_request_fingerprint",
        "browser_request_nonce_visible",
        "browser_web_content_only",
        "browser_location_prompt_dismissed",
        "com.android.browser",
        "observation_destination_port",
        "observation_progress_kind",
        "observation_request_started_unix_seconds",
        "observation_baseline_observed_unix_seconds",
        "observation_baseline_upload_bytes",
        "observation_upload_delta_bytes",
        "observation_download_delta_bytes",
        "observation_progress_witness_sha256",
        "observation_provenance_sha256",
        "export_document_deleted",
        "REQUESTED_EXPORT_FILE_NAME_PATTERN",
        "ACTUAL_EXPORT_FILE_NAME_PATTERN",
        "ACTUAL_EXPORT_FILE_NAME_PATTERN.fullmatch(export_file_name)",
        "audited provider display name",
        "export_request_identity_sha256",
        "new_export_receipt_count",
        "system_picker_flow",
        "location_click_count",
        "visible_file_name",
        "hidden_extension_policy",
        "save_click_count",
        "overwrite_prompt_seen",
        "picker_return_confirmed",
        "requested_file_name",
        "actual_document_display_name",
        "actual_display_name_matches_receipt",
        "provider_name_normalization",
        "export_uri_identity_sha256",
        "cleanup_uri_identity_sha256",
        "callback_mapped_media_uri_count",
        "callback_cleanup_checkpoint",
        "exact_callback_row_query_count",
        "exact_callback_row_identity",
        "exact_callback_row_generation_added",
        "exact_callback_row_creation_fence_kind",
        "exact_callback_row_generation_after_baseline",
        "exact_callback_row_publish_state",
        "published_non_pending",
        "exact_callback_row_verification",
        "canonical_identity_generation_name_size_sha256",
        "canonical_identity_row_id_fence_name_size_sha256",
        "export_cleanup_strategy",
        "callback_to_media_uri_match",
        "callback_uri_unavailable_after_delete",
        "preexisting_document_deleted_count",
        "diagnostics_filter_action",
        "diagnostics_filter_input_semantics_id",
        "diagnostics_filter_results_semantics_id",
        "DIAGNOSTICS_FILTER_SUMMARY_SEMANTICS_ID",
        "DIAGNOSTICS_FILTER_OBSERVATION_SEMANTICS_ID",
        "diagnostics_filter_summary_semantics_id",
        "diagnostics_filter_observation_semantics_id",
        'f"diagnostics_filter_{label}_query"',
        'f"diagnostics_filter_{label}_result_visible"',
        'f"diagnostics_filter_{label}_result_sha256"',
        'f"diagnostics_filter_{label}_observation_count"',
        'f"diagnostics_filter_{label}_exact_host_visible"',
        "DIAGNOSTICS_FILTER_DOMAINS",
        "diagnostics_filter_input_excluded_from_results",
        "diagnostics_filter_clear_count",
        "diagnostics_filter_switch_stable",
        "_verify_diagnostics_filter_bundle",
        "diagnostics_filter_evidence_count",
        "COLOROS_SYSTEM_PICKER_PACKAGE",
        "SYSTEM_PICKER_FLOW_LOCATION_THEN_FILENAME",
        "SYSTEM_PICKER_FLOW_DIRECT_FILENAME",
        "HIDDEN_EXTENSION_POLICY_NONE",
        "if exported_picker == COLOROS_SYSTEM_PICKER_PACKAGE:",
        "expected_visible_file_name",
        "artifact_evidence_count != 13",
        "session_evidence_count != 19",
        "_require_awaiting_authorization",
        "_require_exact_successor",
        "_verify_browser_launch_bundle",
        "BROWSER_LAUNCH_ROUTE_SYSTEM_RESOLVER_JUST_ONCE",
        "BROWSER_CHOOSER_PERSISTENCE_RESOLVER_UNCHANGED",
        "FLUTTER_CANCEL_START_LABELS",
        '"cancel_action_clickable"',
        '"framework_vpn_consent_pending"',
        '"flutter_cancel_clicked"',
        '"stale_framework_consent_closed"',
        '"stale_callback_durable_lifecycle_unchanged"',
        '"stale_callback_lifecycle_before_sha256"',
        '"stale_callback_lifecycle_after_sha256"',
        "stale_callback_lifecycle_before_sha256",
        "stale_callback_lifecycle_after_sha256",
        "stale Android VPN callback changed the durable lifecycle fingerprint",
        'JOURNEY_KEY = f"{VALUE_PREFIX}journey"',
        "terminal journey pass marker must appear exactly once across code=2",
        "terminal journey pass marker must belong to the final code=2 stage",
        '_require_exact(journey_bundle, "journey", "passed")',
        "schema=netpilot.android-full-ui-journey-evidence.v3",
        "diagnostics_export_requested_file_name=",
        "diagnostics_export_actual_file_name=",
        "diagnostics_export_provider_name_normalization=",
        "diagnostics_export_callback_mapped_media_uri_count=",
        "diagnostics_export_callback_cleanup_checkpoint=",
        "diagnostics_export_exact_callback_row_query_count=",
        "diagnostics_export_exact_callback_row_identity=",
        "diagnostics_export_exact_callback_row_generation_added=",
        "diagnostics_export_exact_callback_row_creation_fence_kind=",
        "diagnostics_export_exact_callback_row_generation_after_baseline=",
        "diagnostics_export_exact_callback_row_publish_state=",
        "diagnostics_export_exact_callback_row_verification=",
        "diagnostics_export_cleanup_strategy=",
        "diagnostics_export_callback_uri_unavailable_after_delete=",
    ):
        require(evidence, token, "structured evidence checker")
    for forbidden in (
        "new_export_media_uri_count",
        "verified_mediastore_delta",
        "hidden .txt policy",
        "schema=netpilot.android-full-ui-journey-evidence.v2",
        "schema=netpilot.android-full-ui-journey-evidence.v1",
        "preexisting_candidate_name_count",
        "mediastore_collection_query_count",
        "mediastore_collection_convergence",
    ):
        forbid(evidence, forbidden, "structured diagnostics success evidence v2")

    for token in (
        "STATUS_CODE = 2",
        'VERIFICATION_KEY = "netpilot_full_ui_cleanup_verification"',
        'LIFECYCLE_KEY = "netpilot_full_ui_cleanup_lifecycle"',
        'FIXTURE_COUNT_KEY = "netpilot_full_ui_cleanup_fixture_count"',
        'EXPORT_COUNT_KEY = "netpilot_full_ui_cleanup_export_count"',
        'EXPORT_OBLIGATION_COUNT_KEY = "netpilot_full_ui_cleanup_export_obligation_count"',
        'EXPORT_OBLIGATION_BEFORE_KEY = "netpilot_full_ui_cleanup_export_obligation_before"',
        'EXPORT_ATTEMPT_STATE_BEFORE_KEY = (',
        '"netpilot_full_ui_cleanup_export_attempt_state_before"',
        'EXPORT_ATTEMPT_STATE_AFTER_KEY = "netpilot_full_ui_cleanup_export_attempt_state_after"',
        "--require-completed-export-attempt",
        "require_completed_export_attempt",
        "required completed export attempt",
        'EXPORT_BINDING_STATE_KEY = "netpilot_full_ui_cleanup_export_binding_state"',
        "bound_callback_media_uri",
        "bound_already_absent",
        "class VerifiedFullUiCleanupEvidence:",
        'VERIFICATION_KEY: "passed"',
        'LIFECYCLE_KEY: "STOPPED"',
        'FIXTURE_COUNT_KEY: "0"',
        'EXPORT_COUNT_KEY: "0"',
        'EXPORT_OBLIGATION_COUNT_KEY: "0"',
        "schema=netpilot.android-full-ui-cleanup-evidence.v3",
        "f\"export_obligation_before={verified.export_obligation_before}\"",
        "f\"{verified.export_attempt_state_before}\"",
        "f\"{verified.export_attempt_state_after}\"",
        "f\"export_binding_state={verified.export_binding_state}\"",
        "f\"export_media_delta_count={verified.export_media_delta_count}\"",
        "f\"export_media_verified_count={verified.export_media_verified_count}\"",
        "f\"export_media_deleted_count={verified.export_media_deleted_count}\"",
        "f\"{verified.export_media_already_absent_count}\"",
        "f\"{verified.callback_to_media_uri_match}\"",
        "f\"{verified.callback_uri_unavailable_after_delete}\"",
        "f\"deleted_document_count={verified.deleted_document_count}\"",
        "expected exactly one code=2 cleanup verification bundle",
        "cleanup JUnit did not report exactly one terminal code=0",
        "cleanup JUnit did not report exactly one OK (1 test)",
    ):
        require(cleanup_evidence, token, "structured cleanup evidence checker")

    return [
        "android_full_ui_journey_source_contract=passed",
        f"android_full_ui_journey_semantics_count={len(SEMANTICS_IDENTIFIERS)}",
        f"android_full_ui_journey_stage_count={len(ORDERED_STAGES)}",
        "android_full_ui_journey_browser_source=android_action_view_ui",
        "android_full_ui_journey_browser_page_render_proof=accessibility_site_feature_allowlist",
        "android_full_ui_journey_browser_observation_progress="
        "new_identity_or_same_identity_download_delta",
        "android_full_ui_journey_browser_resolver="
        "audited_package_label_then_just_once_persistence_unchanged",
        "android_full_ui_journey_pending_start_cancel="
        "non_active_flutter_semantics_exact_successor_retry",
        "android_full_ui_journey_flutter_control_readiness="
        "zero_clickable_wait_unique_fail_closed",
        "android_full_ui_journey_pass_marker="
        "terminal_code_2_stage_bundle_exactly_once",
        "android_full_ui_journey_shell_l4_probe_used=false",
        "android_full_ui_journey_system_picker=audited_allowlist",
        "android_full_ui_journey_picker_visibility=debug_target_uid_only",
        "android_full_ui_journey_coloros_picker_search=exact_bounded_filename",
        "android_full_ui_journey_coloros_search_category="
        "verified_query_with_all_category_or_exact_result",
        "android_full_ui_journey_coloros_result_scan_guard="
        "same_root_category_or_unique_query_and_result",
        "android_full_ui_journey_coloros_result_title="
        "exact_resource_id_crlf_soft_wrap_normalization",
        "android_full_ui_journey_coloros_search_max_text_length="
        f"{COLOROS_SEARCH_MAX_TEXT_LENGTH}",
        "android_full_ui_journey_private_yaml_display_name_max_length="
        f"{private_yaml_display_name_max_length}",
        "android_full_ui_journey_exit_screenshot="
        "explicit_primary_display_png_magic_verified",
        "android_full_ui_journey_failure_scene="
        "pre_cleanup_primary_display_png_and_validated_uiautomator_hierarchy",
        "android_full_ui_journey_private_yaml_source_chain="
        "device_helper_fixture_metadata_frozen_apk_cross_checked",
        "android_full_ui_journey_private_yaml_device_revalidation="
        "frozen_metadata_requeried_before_install_journey_and_summary",
        "android_full_ui_journey_device_ui_readiness="
        "physical_confirmed_then_awake_unlocked_before_mutation",
        "android_full_ui_journey_profile_picker_receipt="
        "op211_exact_name_size_sha256_completed",
        "android_full_ui_journey_op126_preview="
        "exact_scroll_owner_bounded_visible_text_fail_fast_error",
        "android_full_ui_journey_diagnostics_scroll="
        "exact_owner_transition_wait_refresh_clickable_exact_drained_coverage",
        "android_full_ui_journey_diagnostics_domain_proof="
        "exact_filter_set_text_atomic_summary_exact_observation_clear_between_domains",
        "android_full_ui_journey_diagnostics_result_punctuation=chinese_comma",
        "android_full_ui_journey_diagnostics_export_filename="
        "immutable_requested_txt_provider_actual_display_name",
        "android_full_ui_journey_coloros_export="
        "audited_two_stage_exact_all_files_stem_and_save",
        "android_full_ui_journey_export_cleanup="
        "callback_checkpoint_exact_row_publication_identity_hash_bound",
        "android_full_ui_journey_export_stage_evidence="
        "requested_actual_exact_callback_row_and_cleanup_closure",
        "android_full_ui_journey_failure_cleanup_order="
        "test_runner_stop_then_grant_preserving_cleanup_then_target_stop",
        "android_full_ui_journey_export_launch_count=1",
    ]


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument(
        "--repo-root",
        type=Path,
        default=Path(__file__).resolve().parents[1],
    )
    parser.add_argument("--out", type=Path)
    args = parser.parse_args()

    try:
        lines = validate(args.repo_root.resolve())
    except (OSError, ValueError) as error:
        parser.error(str(error))
    output = "\n".join(lines) + "\n"
    if args.out is not None:
        args.out.parent.mkdir(parents=True, exist_ok=True)
        args.out.write_text(output, encoding="utf-8")
    print(output, end="")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
