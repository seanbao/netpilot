#!/usr/bin/env python3
"""Verify structured evidence emitted by the physical Flutter UI journey."""

from __future__ import annotations

import argparse
from dataclasses import dataclass
from pathlib import Path
import re
import sys
from typing import Mapping, Sequence


STATUS_PREFIX = "INSTRUMENTATION_STATUS: "
STATUS_CODE_PREFIX = "INSTRUMENTATION_STATUS_CODE: "
VALUE_PREFIX = "netpilot_full_physical_ui_"
STAGE_KEY = f"{VALUE_PREFIX}stage"
JOURNEY_KEY = f"{VALUE_PREFIX}journey"
STAGE_STATUS_CODE = 2
SHA256_PATTERN = re.compile(r"^[0-9a-f]{64}$")
PREFIXED_SHA256_PATTERN = re.compile(r"^sha256:[0-9a-f]{64}$")
POSITIVE_INTEGER_PATTERN = re.compile(r"^[1-9][0-9]*$")
NONNEGATIVE_INTEGER_PATTERN = re.compile(r"^(0|[1-9][0-9]*)$")
REQUESTED_EXPORT_FILE_NAME_PATTERN = re.compile(
    r"^netpilot-diagnostics-[0-9]{8}-[0-9]{6}\.txt$"
)
ACTUAL_EXPORT_FILE_NAME_PATTERN = re.compile(
    r"^netpilot-diagnostics-[0-9]{8}-[0-9]{6}\.(?:txt|plain)$"
)

EXPECTED_STAGES = (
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

PAGE_STAGES = {
    "cycle_1_browser_baidu_page_render_success": "www.baidu.com",
    "cycle_1_browser_google_page_render_success": "www.google.com",
    "cycle_2_browser_baidu_page_render_success": "www.baidu.com",
    "cycle_2_browser_google_page_render_success": "www.google.com",
}
OBSERVATION_STAGES = {
    "cycle_1_browser_baidu_exact_observation": "www.baidu.com",
    "cycle_1_browser_google_exact_observation": "www.google.com",
    "cycle_2_browser_baidu_exact_observation": "www.baidu.com",
    "cycle_2_browser_google_exact_observation": "www.google.com",
}
SUPPORTED_BROWSER_PACKAGES = frozenset(
    (
        "com.microsoft.emmx",
        "com.microsoft.emmx.beta",
        "com.microsoft.emmx.dev",
        "com.microsoft.emmx.canary",
        "com.android.chrome",
        "com.chrome.beta",
        "com.chrome.dev",
        "com.chrome.canary",
        "org.chromium.chrome",
        "com.android.browser",
    )
)
SUPPORTED_SYSTEM_PICKER_PACKAGES = frozenset(
    (
        "com.android.documentsui",
        "com.google.android.documentsui",
        "com.coloros.filemanager",
    )
)
COLOROS_SYSTEM_PICKER_PACKAGE = "com.coloros.filemanager"
SYSTEM_PICKER_FLOW_LOCATION_THEN_FILENAME = "location_then_filename"
SYSTEM_PICKER_FLOW_DIRECT_FILENAME = "direct_filename"
HIDDEN_EXTENSION_POLICY_NONE = "none"
DIAGNOSTICS_EXPORT_FILE_NAME_SUFFIX = ".txt"
PROVIDER_NAME_NORMALIZATION_EXACT = "exact_manifest"
PROVIDER_NAME_NORMALIZATION_TEXT_PLAIN_SUBTYPE = "text_plain_mime_subtype"
EXPORT_CLEANUP_STRATEGY = "callback_mapped_mediastore_uri"
RUNNING_LIFECYCLE = "TUNNEL_LIFECYCLE_STATE_RUNNING"
STOPPED_LIFECYCLE = "TUNNEL_LIFECYCLE_STATE_STOPPED"
AWAITING_AUTHORIZATION_LIFECYCLE = (
    "TUNNEL_LIFECYCLE_STATE_AWAITING_AUTHORIZATION"
)
PRODUCER_KIND = "RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR"
BROWSER_LAUNCH_ROUTE_DIRECT_DEFAULT = "direct_default"
BROWSER_LAUNCH_ROUTE_SYSTEM_RESOLVER_JUST_ONCE = "system_resolver_just_once"
BROWSER_CHOOSER_ACTION_NOT_REQUIRED = "not_required"
BROWSER_CHOOSER_ACTION_LABEL_THEN_JUST_ONCE = "app_label_then_just_once"
BROWSER_CHOOSER_PERSISTENCE_EXISTING_DEFAULT = "existing_default_unchanged"
BROWSER_CHOOSER_PERSISTENCE_RESOLVER_UNCHANGED = "resolver_component_unchanged"
BROWSER_CHOOSER_EVIDENCE_NONE = "none"
FLUTTER_CANCEL_START_LABELS = frozenset(("取消连接", "Cancel connection"))
OBSERVATION_PROGRESS_NEW_IDENTITY = "new_identity"
OBSERVATION_PROGRESS_EXISTING_IDENTITY_DOWNLOAD = (
    "existing_identity_download_progress"
)
OBSERVATION_TO_PAGE_STAGE = {
    "cycle_1_browser_baidu_exact_observation":
        "cycle_1_browser_baidu_page_render_success",
    "cycle_1_browser_google_exact_observation":
        "cycle_1_browser_google_page_render_success",
    "cycle_2_browser_baidu_exact_observation":
        "cycle_2_browser_baidu_page_render_success",
    "cycle_2_browser_google_exact_observation":
        "cycle_2_browser_google_page_render_success",
}
DIAGNOSTICS_FILTER_INPUT_SEMANTICS_ID = "netpilot.diagnostics.runtime_filter"
DIAGNOSTICS_FILTER_RESULTS_SEMANTICS_ID = (
    "netpilot.diagnostics.runtime_filter_results"
)
DIAGNOSTICS_FILTER_SUMMARY_SEMANTICS_ID = (
    "netpilot.diagnostics.runtime_filter_summary"
)
DIAGNOSTICS_FILTER_OBSERVATION_SEMANTICS_ID = (
    "netpilot.diagnostics.runtime_filter_observation"
)
DIAGNOSTICS_FILTER_DOMAINS = (
    ("baidu", "www.baidu.com"),
    ("google", "www.google.com"),
)


class FullUiJourneyEvidenceError(RuntimeError):
    """Raised when journey stage evidence is incomplete or cross-wired."""


@dataclass(frozen=True)
class StatusBundle:
    stage: str
    values: Mapping[str, str]


@dataclass(frozen=True)
class VerifiedFullUiJourneyEvidence:
    stage_count: int
    session_evidence_count: int
    artifact_evidence_count: int
    browser_page_render_evidence_count: int
    positive_download_observation_count: int
    diagnostics_filter_evidence_count: int
    cycle_1_session_identity_sha256: str
    cycle_2_session_identity_sha256: str
    final_stopped_session_identity_sha256: str
    diagnostics_export_evidence_level: str
    diagnostics_export_requested_file_name: str
    diagnostics_export_actual_file_name: str
    diagnostics_export_actual_display_name_matches_receipt: str
    diagnostics_export_provider_name_normalization: str
    diagnostics_export_callback_mapped_media_uri_count: str
    diagnostics_export_callback_cleanup_checkpoint: str
    diagnostics_export_exact_callback_row_query_count: int
    diagnostics_export_exact_callback_row_identity: str
    diagnostics_export_exact_callback_row_generation_added: int
    diagnostics_export_exact_callback_row_creation_fence_kind: str
    diagnostics_export_exact_callback_row_generation_after_baseline: str
    diagnostics_export_exact_callback_row_publish_state: str
    diagnostics_export_exact_callback_row_verification: str
    diagnostics_export_cleanup_strategy: str
    diagnostics_export_callback_to_media_uri_match: str
    diagnostics_export_callback_uri_unavailable_after_delete: str
    diagnostics_export_preexisting_document_deleted_count: str


def _parse_status_bundles(output: str) -> tuple[StatusBundle, ...]:
    pending: list[tuple[str, str]] = []
    stage_bundles: list[StatusBundle] = []
    for raw_line in output.splitlines():
        line = raw_line.rstrip("\r")
        if line.startswith(STATUS_PREFIX):
            payload = line[len(STATUS_PREFIX) :]
            if "=" in payload:
                key, value = payload.split("=", 1)
            else:
                key, value = "", payload
            pending.append((key, value))
            continue
        if not line.startswith(STATUS_CODE_PREFIX):
            continue
        raw_code = line[len(STATUS_CODE_PREFIX) :].strip()
        try:
            status_code = int(raw_code)
        except ValueError as error:
            raise FullUiJourneyEvidenceError(
                f"malformed instrumentation status code: {raw_code!r}"
            ) from error
        if status_code == STAGE_STATUS_CODE:
            if not pending:
                raise FullUiJourneyEvidenceError(
                    "code=2 instrumentation stage bundle has no status values"
                )
            values: dict[str, str] = {}
            for key, value in pending:
                if not key:
                    raise FullUiJourneyEvidenceError(
                        "code=2 instrumentation stage bundle contains a malformed status line"
                    )
                if key in values:
                    raise FullUiJourneyEvidenceError(
                        f"code=2 instrumentation stage bundle duplicates key: {key}"
                    )
                values[key] = value
            stage = values.get(STAGE_KEY, "")
            if not stage:
                raise FullUiJourneyEvidenceError(
                    f"code=2 instrumentation stage bundle omitted {STAGE_KEY}"
                )
            stage_bundles.append(StatusBundle(stage=stage, values=values))
        pending = []
    return tuple(stage_bundles)


def _key(name: str) -> str:
    return f"{VALUE_PREFIX}{name}"


def _require_value(bundle: StatusBundle, name: str) -> str:
    key = _key(name)
    value = bundle.values.get(key)
    if value is None or not value.strip():
        raise FullUiJourneyEvidenceError(
            f"stage {bundle.stage} omitted non-empty evidence: {key}"
        )
    return value


def _require_exact(bundle: StatusBundle, name: str, expected: str) -> str:
    value = _require_value(bundle, name)
    if value != expected:
        raise FullUiJourneyEvidenceError(
            f"stage {bundle.stage} has {name}={value!r}, expected {expected!r}"
        )
    return value


def _require_pattern(
    bundle: StatusBundle,
    name: str,
    pattern: re.Pattern[str],
    label: str,
) -> str:
    value = _require_value(bundle, name)
    if pattern.fullmatch(value) is None:
        raise FullUiJourneyEvidenceError(
            f"stage {bundle.stage} has non-canonical {label}: {name}={value!r}"
        )
    return value


def _require_sha256(bundle: StatusBundle, name: str) -> str:
    return _require_pattern(bundle, name, SHA256_PATTERN, "SHA-256")


def _require_prefixed_sha256(bundle: StatusBundle, name: str) -> str:
    return _require_pattern(bundle, name, PREFIXED_SHA256_PATTERN, "prefixed SHA-256")


def _require_positive_integer(bundle: StatusBundle, name: str) -> int:
    value = _require_pattern(bundle, name, POSITIVE_INTEGER_PATTERN, "positive integer")
    return int(value)


def _require_nonnegative_integer(bundle: StatusBundle, name: str) -> int:
    value = _require_pattern(
        bundle,
        name,
        NONNEGATIVE_INTEGER_PATTERN,
        "non-negative integer",
    )
    return int(value)


def _require_session(bundle: StatusBundle) -> tuple[str, str, str]:
    generation = _require_positive_integer(bundle, "session_generation")
    revision = _require_nonnegative_integer(bundle, "session_revision")
    identity = _require_sha256(bundle, "session_identity_sha256")
    return str(generation), str(revision), identity


def _require_running_owner(bundle: StatusBundle) -> tuple[tuple[str, str, str], tuple[str, str]]:
    _require_exact(bundle, "lifecycle", RUNNING_LIFECYCLE)
    session = _require_session(bundle)
    artifact = _require_sha256(bundle, "artifact_sha256")
    source_state = _require_value(bundle, "artifact_source_state")
    if ":" not in source_state:
        raise FullUiJourneyEvidenceError(
            f"stage {bundle.stage} has malformed artifact_source_state={source_state!r}"
        )
    lineage, generation = source_state.rsplit(":", 1)
    if not lineage or POSITIVE_INTEGER_PATTERN.fullmatch(generation) is None:
        raise FullUiJourneyEvidenceError(
            f"stage {bundle.stage} has malformed artifact_source_state={source_state!r}"
        )
    return session, (artifact, source_state)


def _require_stopped(bundle: StatusBundle) -> tuple[str, str, str]:
    _require_exact(bundle, "lifecycle", STOPPED_LIFECYCLE)
    return _require_session(bundle)


def _require_awaiting_authorization(
    bundle: StatusBundle,
) -> tuple[str, str, str]:
    _require_exact(bundle, "lifecycle", AWAITING_AUTHORIZATION_LIFECYCLE)
    return _require_session(bundle)


def _require_exact_successor(
    label: str,
    previous: tuple[str, str, str],
    successor: tuple[str, str, str],
) -> None:
    previous_generation = int(previous[0])
    successor_generation = int(successor[0])
    successor_revision = int(successor[1])
    if successor_generation != previous_generation + 1:
        raise FullUiJourneyEvidenceError(
            f"{label} did not advance session generation exactly once: "
            f"previous={previous_generation} successor={successor_generation}"
        )
    if successor_revision != 1:
        raise FullUiJourneyEvidenceError(
            f"{label} successor did not begin at revision 1: "
            f"revision={successor_revision}"
        )
    if successor[2] == previous[2]:
        raise FullUiJourneyEvidenceError(
            f"{label} reused the previous opaque session identity"
        )


def _verify_browser_launch_bundle(bundle: StatusBundle) -> None:
    route = _require_value(bundle, "browser_launch_route")
    if route == BROWSER_LAUNCH_ROUTE_DIRECT_DEFAULT:
        _require_exact(
            bundle,
            "browser_chooser_action",
            BROWSER_CHOOSER_ACTION_NOT_REQUIRED,
        )
        _require_exact(
            bundle,
            "browser_chooser_persistence",
            BROWSER_CHOOSER_PERSISTENCE_EXISTING_DEFAULT,
        )
        for key in (
            "browser_resolver_identity_sha256",
            "browser_chooser_target_label_sha256",
            "browser_chooser_just_once_label_sha256",
        ):
            _require_exact(bundle, key, BROWSER_CHOOSER_EVIDENCE_NONE)
        return
    if route != BROWSER_LAUNCH_ROUTE_SYSTEM_RESOLVER_JUST_ONCE:
        raise FullUiJourneyEvidenceError(
            f"stage {bundle.stage} has unsupported browser_launch_route={route!r}"
        )
    _require_exact(
        bundle,
        "browser_chooser_action",
        BROWSER_CHOOSER_ACTION_LABEL_THEN_JUST_ONCE,
    )
    _require_exact(
        bundle,
        "browser_chooser_persistence",
        BROWSER_CHOOSER_PERSISTENCE_RESOLVER_UNCHANGED,
    )
    _require_sha256(bundle, "browser_resolver_identity_sha256")
    _require_sha256(bundle, "browser_chooser_target_label_sha256")
    _require_sha256(bundle, "browser_chooser_just_once_label_sha256")


def _destination_has_https_port(destination: str) -> bool:
    candidate = destination.strip()
    if not candidate:
        return False
    if candidate.startswith("["):
        closing = candidate.rfind("]")
        return closing > 0 and candidate[closing + 1 :] == ":443"
    if ":" not in candidate:
        return False
    return candidate.rsplit(":", 1)[1] == "443"


def _verify_page_bundle(
    bundle: StatusBundle,
    expected_domain: str,
) -> tuple[tuple[tuple[str, str, str], tuple[str, str]], str]:
    owner = _require_running_owner(bundle)
    _verify_browser_launch_bundle(bundle)
    _require_exact(bundle, "browser_page_render_success", "true")
    browser_package = _require_value(bundle, "browser_package")
    if browser_package not in SUPPORTED_BROWSER_PACKAGES:
        raise FullUiJourneyEvidenceError(
            f"stage {bundle.stage} used unsupported browser package: {browser_package}"
        )
    _require_exact(bundle, "browser_domain", expected_domain)
    _require_value(bundle, "browser_page_marker")
    _require_sha256(bundle, "browser_accessibility_sha256")
    _require_exact(bundle, "browser_error_page_rejected", "true")
    request_fingerprint = _require_sha256(bundle, "browser_request_fingerprint")
    _require_exact(bundle, "browser_request_nonce_visible", "true")
    _require_exact(bundle, "browser_web_content_only", "true")
    location_prompt_dismissed = _require_value(
        bundle,
        "browser_location_prompt_dismissed",
    )
    if location_prompt_dismissed not in {"true", "false"}:
        raise FullUiJourneyEvidenceError(
            f"stage {bundle.stage} has invalid browser location-prompt evidence: "
            f"{location_prompt_dismissed!r}"
        )
    if browser_package != "com.android.browser" and location_prompt_dismissed == "true":
        raise FullUiJourneyEvidenceError(
            f"stage {bundle.stage} attributes Xiaomi-browser location-prompt handling "
            f"to unsupported package {browser_package}"
        )
    xiaomi_navigation_retried = _require_value(
        bundle,
        "browser_xiaomi_navigation_retried",
    )
    if xiaomi_navigation_retried not in {"true", "false"}:
        raise FullUiJourneyEvidenceError(
            f"stage {bundle.stage} has invalid Xiaomi-browser navigation retry evidence: "
            f"{xiaomi_navigation_retried!r}"
        )
    if xiaomi_navigation_retried == "true" and browser_package != "com.android.browser":
        raise FullUiJourneyEvidenceError(
            f"stage {bundle.stage} attributed the bounded Xiaomi navigation retry to "
            f"unsupported browser {browser_package}"
        )
    _require_exact(
        bundle,
        "browser_xiaomi_process_reset_before_launch",
        "true" if browser_package == "com.android.browser" else "false",
    )
    _require_exact(
        bundle,
        "browser_netpilot_task_foregrounded_after_xiaomi_reset",
        "true" if browser_package == "com.android.browser" else "false",
    )
    if _key("observation_id_sha256") in bundle.values:
        raise FullUiJourneyEvidenceError(
            f"page-render stage {bundle.stage} contains observation evidence"
        )
    return owner, request_fingerprint


def _verify_observation_bundle(
    bundle: StatusBundle,
    expected_domain: str,
) -> tuple[
    tuple[str, str, str],
    tuple[str, str],
    str,
    str,
    str,
]:
    session, artifact = _require_running_owner(bundle)
    observation_id = _require_sha256(bundle, "observation_id_sha256")
    request_fingerprint = _require_sha256(bundle, "browser_request_fingerprint")
    _require_exact(bundle, "browser_domain", expected_domain)
    observation_host = bundle.values.get(_key("observation_host"), "")
    destination = _require_value(bundle, "observation_destination")
    if (
        observation_host.lower().rstrip(".") != expected_domain
        and expected_domain not in destination.lower()
    ):
        raise FullUiJourneyEvidenceError(
            f"stage {bundle.stage} observation is not bound to {expected_domain}: "
            f"host={observation_host!r} destination={destination!r}"
        )
    if not _destination_has_https_port(destination):
        raise FullUiJourneyEvidenceError(
            f"stage {bundle.stage} did not prove HTTPS destination port 443: "
            f"{destination!r}"
        )
    _require_exact(bundle, "observation_destination_port", "443")
    created_unix_seconds = _require_positive_integer(
        bundle,
        "observation_created_unix_seconds",
    )
    observed_unix_seconds = _require_positive_integer(
        bundle,
        "observation_observed_unix_seconds",
    )
    request_started_unix_seconds = _require_positive_integer(
        bundle,
        "observation_request_started_unix_seconds",
    )
    if observed_unix_seconds < request_started_unix_seconds:
        raise FullUiJourneyEvidenceError(
            f"stage {bundle.stage} observation predates its browser request"
        )
    download_bytes = _require_positive_integer(bundle, "observation_download_bytes")
    progress_kind = _require_value(bundle, "observation_progress_kind")
    if progress_kind not in {
        OBSERVATION_PROGRESS_NEW_IDENTITY,
        OBSERVATION_PROGRESS_EXISTING_IDENTITY_DOWNLOAD,
    }:
        raise FullUiJourneyEvidenceError(
            f"stage {bundle.stage} has unsupported observation progress kind: "
            f"{progress_kind!r}"
        )
    baseline_download_bytes = _require_nonnegative_integer(
        bundle,
        "observation_baseline_download_bytes",
    )
    baseline_created_unix_seconds = _require_nonnegative_integer(
        bundle,
        "observation_baseline_created_unix_seconds",
    )
    baseline_observed_unix_seconds = _require_nonnegative_integer(
        bundle,
        "observation_baseline_observed_unix_seconds",
    )
    if observed_unix_seconds < baseline_observed_unix_seconds:
        raise FullUiJourneyEvidenceError(
            f"stage {bundle.stage} observation time regressed from its baseline"
        )
    baseline_upload_bytes = _require_nonnegative_integer(
        bundle,
        "observation_baseline_upload_bytes",
    )
    upload_bytes = _require_nonnegative_integer(
        bundle,
        "observation_upload_bytes",
    )
    upload_delta_bytes = _require_nonnegative_integer(
        bundle,
        "observation_upload_delta_bytes",
    )
    if (
        baseline_upload_bytes + upload_delta_bytes != upload_bytes
    ):
        raise FullUiJourneyEvidenceError(
            f"stage {bundle.stage} observation upload delta does not reconcile: "
            f"baseline={baseline_upload_bytes} delta={upload_delta_bytes} "
            f"upload={upload_bytes}"
        )
    download_delta_bytes = _require_positive_integer(
        bundle,
        "observation_download_delta_bytes",
    )
    if baseline_download_bytes + download_delta_bytes != download_bytes:
        raise FullUiJourneyEvidenceError(
            f"stage {bundle.stage} observation download delta does not reconcile: "
            f"baseline={baseline_download_bytes} delta={download_delta_bytes} "
            f"download={download_bytes}"
        )
    if (
        progress_kind == OBSERVATION_PROGRESS_NEW_IDENTITY
        and (
            baseline_created_unix_seconds != 0
            or baseline_observed_unix_seconds != 0
            or baseline_upload_bytes != 0
            or baseline_download_bytes != 0
        )
    ):
        raise FullUiJourneyEvidenceError(
            f"stage {bundle.stage} new identity has a non-zero observation baseline"
        )
    if (
        progress_kind == OBSERVATION_PROGRESS_EXISTING_IDENTITY_DOWNLOAD
        and (
            baseline_created_unix_seconds != created_unix_seconds
            or baseline_observed_unix_seconds <= 0
        )
    ):
        raise FullUiJourneyEvidenceError(
            f"stage {bundle.stage} existing identity has an invalid lifecycle baseline"
        )
    progress_witness = _require_sha256(
        bundle,
        "observation_progress_witness_sha256",
    )
    _require_exact(bundle, "observation_suspect", "false")
    _require_exact(bundle, "observation_reason_empty", "true")
    _require_exact(bundle, "producer_kind", PRODUCER_KIND)
    _require_positive_integer(bundle, "producer_generation")
    _require_sha256(bundle, "observation_provenance_sha256")
    _require_sha256(bundle, "producer_identity_sha256")
    if _key("browser_page_render_success") in bundle.values:
        raise FullUiJourneyEvidenceError(
            f"observation stage {bundle.stage} contains page-render evidence"
        )
    return (
        session,
        artifact,
        observation_id,
        request_fingerprint,
        progress_witness,
    )


def _require_same_cycle_owner(
    cycle: int,
    owners: Sequence[tuple[tuple[str, str, str], tuple[str, str]]],
) -> tuple[tuple[str, str, str], tuple[str, str]]:
    first = owners[0]
    for owner in owners[1:]:
        if owner[0] != first[0]:
            raise FullUiJourneyEvidenceError(
                f"cycle {cycle} evidence is not bound to one exact running session"
            )
        if owner[1] != first[1]:
            raise FullUiJourneyEvidenceError(
                f"cycle {cycle} evidence is not bound to one exact applied artifact"
            )
    return first


def _verify_diagnostics_filter_bundle(
    bundle: StatusBundle,
) -> tuple[str, str]:
    _require_exact(bundle, "diagnostics_filter_action", "ACTION_SET_TEXT")
    _require_exact(
        bundle,
        "diagnostics_filter_input_semantics_id",
        DIAGNOSTICS_FILTER_INPUT_SEMANTICS_ID,
    )
    _require_exact(
        bundle,
        "diagnostics_filter_results_semantics_id",
        DIAGNOSTICS_FILTER_RESULTS_SEMANTICS_ID,
    )
    _require_exact(
        bundle,
        "diagnostics_filter_summary_semantics_id",
        DIAGNOSTICS_FILTER_SUMMARY_SEMANTICS_ID,
    )
    _require_exact(
        bundle,
        "diagnostics_filter_observation_semantics_id",
        DIAGNOSTICS_FILTER_OBSERVATION_SEMANTICS_ID,
    )
    result_hashes: list[str] = []
    for label, domain in DIAGNOSTICS_FILTER_DOMAINS:
        _require_exact(bundle, f"diagnostics_filter_{label}_query", domain)
        visible = _require_value(
            bundle,
            f"diagnostics_filter_{label}_result_visible",
        )
        if visible != "true":
            raise FullUiJourneyEvidenceError(
                f"stage {bundle.stage} diagnostics filter did not prove {domain} "
                "in its independent result subtree"
            )
        result_hashes.append(
            _require_sha256(
                bundle,
                f"diagnostics_filter_{label}_result_sha256",
            )
        )
        observation_count = _require_nonnegative_integer(
            bundle,
            f"diagnostics_filter_{label}_observation_count",
        )
        if observation_count <= 0:
            raise FullUiJourneyEvidenceError(
                f"stage {bundle.stage} {domain} result subtree has no "
                "filtered observation"
            )
        _require_exact(
            bundle,
            f"diagnostics_filter_{label}_exact_host_visible",
            "true",
        )
    if len(set(result_hashes)) != len(result_hashes):
        raise FullUiJourneyEvidenceError(
            f"stage {bundle.stage} reused one result subtree for both domain filters"
        )
    _require_exact(
        bundle,
        "diagnostics_filter_input_excluded_from_results",
        "true",
    )
    _require_exact(bundle, "diagnostics_filter_clear_count", "2")
    _require_exact(bundle, "diagnostics_filter_switch_stable", "true")
    return result_hashes[0], result_hashes[1]


def verify_full_ui_journey_evidence(output: str) -> VerifiedFullUiJourneyEvidence:
    bundles = _parse_status_bundles(output)
    actual_stages = tuple(bundle.stage for bundle in bundles)
    if actual_stages != EXPECTED_STAGES:
        raise FullUiJourneyEvidenceError(
            "code=2 stage sequence mismatch: "
            f"expected={EXPECTED_STAGES!r} actual={actual_stages!r}"
        )
    by_stage = {bundle.stage: bundle for bundle in bundles}
    if len(by_stage) != len(bundles):
        raise FullUiJourneyEvidenceError("code=2 stage sequence contains a duplicate stage")

    journey_bundles = tuple(
        bundle for bundle in bundles if JOURNEY_KEY in bundle.values
    )
    if len(journey_bundles) != 1:
        raise FullUiJourneyEvidenceError(
            "terminal journey pass marker must appear exactly once across code=2 "
            f"stage bundles; found {len(journey_bundles)}"
        )
    journey_bundle = journey_bundles[0]
    if journey_bundle.stage != EXPECTED_STAGES[-1]:
        raise FullUiJourneyEvidenceError(
            "terminal journey pass marker must belong to the final code=2 stage "
            f"bundle {EXPECTED_STAGES[-1]!r}, found {journey_bundle.stage!r}"
        )
    _require_exact(journey_bundle, "journey", "passed")

    cancelled_import = by_stage["system_picker_import_cancelled_zero_profiles"]
    confirmed_import = by_stage["system_picker_import_confirmed_one_profile"]
    cancelled_picker = _require_value(cancelled_import, "system_picker_package")
    confirmed_picker = _require_value(confirmed_import, "system_picker_package")
    if cancelled_picker not in SUPPORTED_SYSTEM_PICKER_PACKAGES:
        raise FullUiJourneyEvidenceError(
            f"imports used unsupported system picker package: {cancelled_picker}"
        )
    if confirmed_picker != cancelled_picker:
        raise FullUiJourneyEvidenceError(
            "cancelled and confirmed imports used different system picker packages"
        )
    _require_exact(cancelled_import, "profile_count", "0")
    _require_sha256(confirmed_import, "profile_id_sha256")

    page_results = {
        stage: _verify_page_bundle(by_stage[stage], domain)
        for stage, domain in PAGE_STAGES.items()
    }
    request_fingerprints = tuple(result[1] for result in page_results.values())
    if len(set(request_fingerprints)) != len(request_fingerprints):
        raise FullUiJourneyEvidenceError(
            "browser page stages reused a request fingerprint"
        )

    observation_results = {
        stage: _verify_observation_bundle(by_stage[stage], domain)
        for stage, domain in OBSERVATION_STAGES.items()
    }
    for observation_stage, page_stage in OBSERVATION_TO_PAGE_STAGE.items():
        if (
            observation_results[observation_stage][3]
            != page_results[page_stage][1]
        ):
            raise FullUiJourneyEvidenceError(
                f"observation stage {observation_stage} is not bound to its "
                f"request-specific page-render stage {page_stage}"
            )
    progress_witnesses = tuple(
        result[4] for result in observation_results.values()
    )
    if len(set(progress_witnesses)) != len(progress_witnesses):
        raise FullUiJourneyEvidenceError(
            "browser observation stages reused a request-progress witness"
        )

    rejected_start = _require_stopped(
        by_stage["vpn_consent_cancelled_start_retryable"]
    )
    pending_flutter_cancel_bundle = by_stage[
        "vpn_consent_waiting_flutter_cancel_available"
    ]
    pending_flutter_cancel = _require_awaiting_authorization(
        pending_flutter_cancel_bundle
    )
    _require_exact(
        pending_flutter_cancel_bundle,
        "cancel_semantics_id",
        "netpilot.stop_tunnel",
    )
    cancel_label = _require_value(pending_flutter_cancel_bundle, "cancel_label")
    if cancel_label not in FLUTTER_CANCEL_START_LABELS:
        raise FullUiJourneyEvidenceError(
            "pending Flutter Cancel start stage has an unsupported localized label: "
            f"{cancel_label!r}"
        )
    _require_exact(
        pending_flutter_cancel_bundle,
        "cancel_action_clickable",
        "true",
    )
    _require_exact(
        pending_flutter_cancel_bundle,
        "framework_vpn_consent_pending",
        "true",
    )
    reference_api29_reentry = (
        pending_flutter_cancel_bundle.values.get(
            _key("reference_api29_modal_reentry"),
            "false",
        )
        == "true"
    )
    _require_exact(
        pending_flutter_cancel_bundle,
        "flutter_cancel_window_active",
        "true" if reference_api29_reentry else "false",
    )
    _require_exact(
        pending_flutter_cancel_bundle,
        "accessibility_window_scope",
        "reference_api29_separate_flutter_task"
        if reference_api29_reentry
        else "interactive_non_active",
    )
    if reference_api29_reentry:
        _require_exact(
            pending_flutter_cancel_bundle,
            "reference_api29_separate_flutter_task",
            "true",
        )
        _require_exact(
            pending_flutter_cancel_bundle,
            "reference_api29_dialog_preserved_until_flutter_cancel",
            "true",
        )
        _require_exact(
            pending_flutter_cancel_bundle,
            "reference_api29_flutter_heartbeat_session_replaced",
            "true",
        )
    flutter_cancelled_bundle = by_stage[
        "flutter_pending_start_cancelled_stopped"
    ]
    flutter_cancelled = _require_stopped(flutter_cancelled_bundle)
    _require_exact(flutter_cancelled_bundle, "flutter_cancel_clicked", "true")
    _require_exact(flutter_cancelled_bundle, "flutter_stopped_status", "stopped")
    _require_exact(flutter_cancelled_bundle, "flutter_stopped_busy", "false")
    _require_exact(
        flutter_cancelled_bundle,
        "framework_vpn_consent_granted",
        "false",
    )
    _require_exact(
        flutter_cancelled_bundle,
        "stale_framework_consent_closed",
        "true",
    )
    if reference_api29_reentry:
        _require_exact(
            flutter_cancelled_bundle,
            "reference_api29_dialog_process_lost",
            "true",
        )
        _require_exact(
            flutter_cancelled_bundle,
            "reference_api29_host_state_unchanged",
            "true",
        )
        _require_exact(
            flutter_cancelled_bundle,
            "reference_api29_original_activity_retired",
            "true",
        )
    _require_exact(
        flutter_cancelled_bundle,
        "stale_callback_durable_lifecycle_unchanged",
        "true",
    )
    stale_callback_lifecycle_before_sha256 = _require_sha256(
        flutter_cancelled_bundle,
        "stale_callback_lifecycle_before_sha256",
    )
    stale_callback_lifecycle_after_sha256 = _require_sha256(
        flutter_cancelled_bundle,
        "stale_callback_lifecycle_after_sha256",
    )
    if (
        stale_callback_lifecycle_before_sha256
        != stale_callback_lifecycle_after_sha256
    ):
        raise FullUiJourneyEvidenceError(
            "stale Android VPN callback changed the durable lifecycle fingerprint"
        )
    _require_exact_successor(
        "retry Start awaiting Flutter cancellation",
        rejected_start,
        pending_flutter_cancel,
    )
    _require_exact_successor(
        "Flutter Cancel pending Start",
        pending_flutter_cancel,
        flutter_cancelled,
    )
    cycle_1_running = _require_running_owner(
        by_stage["first_start_consent_granted_running"]
    )
    positive_heartbeat_replaced = _require_value(
        by_stage["first_start_consent_granted_running"],
        "reference_api29_positive_heartbeat_session_replaced",
    )
    if positive_heartbeat_replaced not in {"true", "false"}:
        raise FullUiJourneyEvidenceError(
            "first Running stage has invalid reference API 29 heartbeat replacement evidence"
        )
    if not reference_api29_reentry and positive_heartbeat_replaced != "false":
        raise FullUiJourneyEvidenceError(
            "non-reference journey attributed a positive-Start heartbeat replacement to API 29"
        )
    _require_exact_successor(
        "Start after Flutter pending cancellation",
        flutter_cancelled,
        cycle_1_running[0],
    )
    quick_settings_bundle = by_stage[
        "first_running_quick_settings_guide_acknowledged"
    ]
    quick_settings_owner = _require_running_owner(quick_settings_bundle)
    for key, expected in (
        ("hint_semantics_id", "netpilot.home.quick_settings_hint"),
        (
            "guide_semantics_id",
            "netpilot.home.quick_settings_hint.guide",
        ),
        ("settings_semantics_id", "netpilot.settings.quick_settings"),
        ("host_acknowledgement_persisted", "true"),
        ("hint_absent_after_acknowledgement", "true"),
        ("stop_action_clickable", "true"),
        ("system_tile_configuration_claimed", "false"),
    ):
        _require_exact(quick_settings_bundle, key, expected)
    cycle_1_diagnostics = _require_running_owner(
        by_stage["cycle_1_flutter_diagnostics_domains_visible"]
    )
    _verify_diagnostics_filter_bundle(
        by_stage["cycle_1_flutter_diagnostics_domains_visible"]
    )
    cycle_1_owner = _require_same_cycle_owner(
        1,
        (
            cycle_1_running,
            quick_settings_owner,
            page_results["cycle_1_browser_baidu_page_render_success"][0],
            observation_results["cycle_1_browser_baidu_exact_observation"][:2],
            page_results["cycle_1_browser_google_page_render_success"][0],
            observation_results["cycle_1_browser_google_exact_observation"][:2],
            cycle_1_diagnostics,
        ),
    )

    first_stopped_session = _require_stopped(
        by_stage["cycle_1_flutter_stop_settled"]
    )
    _require_exact_successor(
        "cycle 1 Flutter Stop",
        cycle_1_owner[0],
        first_stopped_session,
    )

    cycle_2_running = _require_running_owner(
        by_stage["cycle_2_flutter_start_new_session"]
    )
    cycle_2_diagnostics = _require_running_owner(
        by_stage["cycle_2_flutter_diagnostics_domains_visible"]
    )
    _verify_diagnostics_filter_bundle(
        by_stage["cycle_2_flutter_diagnostics_domains_visible"]
    )
    cycle_2_owner = _require_same_cycle_owner(
        2,
        (
            cycle_2_running,
            page_results["cycle_2_browser_baidu_page_render_success"][0],
            observation_results["cycle_2_browser_baidu_exact_observation"][:2],
            page_results["cycle_2_browser_google_page_render_success"][0],
            observation_results["cycle_2_browser_google_exact_observation"][:2],
            cycle_2_diagnostics,
        ),
    )
    _require_exact_successor(
        "cycle 2 Flutter Start",
        first_stopped_session,
        cycle_2_owner[0],
    )

    final_stopped_session = _require_stopped(
        by_stage["final_flutter_stop_settled"]
    )
    _require_exact_successor(
        "final Flutter Stop",
        cycle_2_owner[0],
        final_stopped_session,
    )

    exported = by_stage["system_picker_diagnostics_export_verified"]
    exported_session = _require_stopped(exported)
    if exported_session != final_stopped_session:
        raise FullUiJourneyEvidenceError(
            "diagnostics export is not bound to the final stopped session"
        )
    diagnostics_export_evidence_level = _require_exact(
        exported,
        "diagnostics_export_evidence_level",
        "full_connection_evidence",
    )
    exported_picker = _require_value(exported, "system_picker_package")
    if exported_picker != cancelled_picker:
        raise FullUiJourneyEvidenceError(
            "diagnostics export used a different system picker package"
        )
    export_file_name = _require_value(exported, "export_file_name")
    if ACTUAL_EXPORT_FILE_NAME_PATTERN.fullmatch(export_file_name) is None:
        raise FullUiJourneyEvidenceError(
            "diagnostics export receipt filename is not an audited provider display name: "
            f"{export_file_name!r}"
        )
    _require_sha256(exported, "export_request_identity_sha256")
    _require_exact(exported, "new_export_receipt_count", "1")
    system_picker_flow = _require_value(exported, "system_picker_flow")
    location_click_count = _require_nonnegative_integer(
        exported,
        "location_click_count",
    )
    visible_file_name = _require_value(exported, "visible_file_name")
    hidden_extension_policy = _require_value(
        exported,
        "hidden_extension_policy",
    )
    _require_exact(exported, "save_click_count", "1")
    _require_exact(exported, "overwrite_prompt_seen", "false")
    _require_exact(exported, "picker_return_confirmed", "true")
    requested_file_name = _require_pattern(
        exported,
        "requested_file_name",
        REQUESTED_EXPORT_FILE_NAME_PATTERN,
        "production diagnostics export filename",
    )
    actual_document_display_name = _require_value(
        exported,
        "actual_document_display_name",
    )
    actual_display_name_matches_receipt = _require_exact(
        exported,
        "actual_display_name_matches_receipt",
        "true",
    )
    provider_name_normalization = _require_value(
        exported,
        "provider_name_normalization",
    )
    _require_sha256(exported, "export_uri_identity_sha256")
    _require_sha256(exported, "cleanup_uri_identity_sha256")
    callback_mapped_media_uri_count = _require_exact(
        exported,
        "callback_mapped_media_uri_count",
        "1",
    )
    callback_cleanup_checkpoint = _require_exact(
        exported,
        "callback_cleanup_checkpoint",
        "callback_uri_exact_media_uri_persisted_before_name",
    )
    exact_callback_row_query_count = _require_positive_integer(
        exported,
        "exact_callback_row_query_count",
    )
    exact_callback_row_identity = _require_pattern(
        exported,
        "exact_callback_row_identity",
        re.compile(r"^external_primary:[1-9][0-9]*$"),
        "canonical exact callback MediaStore row identity",
    )
    exact_callback_row_generation_added = _require_positive_integer(
        exported,
        "exact_callback_row_generation_added",
    )
    exact_callback_row_creation_fence_kind = _require_value(
        exported,
        "exact_callback_row_creation_fence_kind",
    )
    verification_by_fence = {
        "generation_added": "canonical_identity_generation_name_size_sha256",
        "row_id_after_max_baseline":
            "canonical_identity_row_id_fence_name_size_sha256",
    }
    if exact_callback_row_creation_fence_kind not in verification_by_fence:
        raise FullUiJourneyEvidenceError(
            "diagnostics export used an unsupported MediaStore creation fence: "
            f"{exact_callback_row_creation_fence_kind!r}"
        )
    exact_callback_row_generation_after_baseline = _require_exact(
        exported,
        "exact_callback_row_generation_after_baseline",
        "true",
    )
    exact_callback_row_publish_state = _require_exact(
        exported,
        "exact_callback_row_publish_state",
        "published_non_pending",
    )
    exact_callback_row_verification = _require_exact(
        exported,
        "exact_callback_row_verification",
        verification_by_fence[exact_callback_row_creation_fence_kind],
    )
    export_cleanup_strategy = _require_exact(
        exported,
        "export_cleanup_strategy",
        EXPORT_CLEANUP_STRATEGY,
    )
    callback_to_media_uri_match = _require_exact(
        exported,
        "callback_to_media_uri_match",
        "true",
    )
    callback_uri_unavailable_after_delete = _require_exact(
        exported,
        "callback_uri_unavailable_after_delete",
        "true",
    )
    preexisting_document_deleted_count = _require_exact(
        exported,
        "preexisting_document_deleted_count",
        "0",
    )
    if export_file_name != actual_document_display_name:
        raise FullUiJourneyEvidenceError(
            "diagnostics export receipt filename differs from the provider display name: "
            f"receipt={export_file_name!r} actual={actual_document_display_name!r}"
        )
    if actual_document_display_name == requested_file_name:
        expected_name_normalization = PROVIDER_NAME_NORMALIZATION_EXACT
    elif actual_document_display_name == (
        requested_file_name[: -len(DIAGNOSTICS_EXPORT_FILE_NAME_SUFFIX)] + ".plain"
    ):
        expected_name_normalization = PROVIDER_NAME_NORMALIZATION_TEXT_PLAIN_SUBTYPE
    else:
        raise FullUiJourneyEvidenceError(
            "diagnostics export provider display name is outside the audited text/plain policy: "
            f"actual={actual_document_display_name!r} "
            f"requested={requested_file_name!r}"
        )
    if provider_name_normalization != expected_name_normalization:
        raise FullUiJourneyEvidenceError(
            "diagnostics export provider-name normalization evidence is inconsistent: "
            f"reported={provider_name_normalization!r} "
            f"expected={expected_name_normalization!r}"
        )
    if exported_picker == COLOROS_SYSTEM_PICKER_PACKAGE:
        if system_picker_flow != SYSTEM_PICKER_FLOW_LOCATION_THEN_FILENAME:
            raise FullUiJourneyEvidenceError(
                "ColorOS diagnostics export did not prove location_then_filename flow"
            )
        if location_click_count != 1:
            raise FullUiJourneyEvidenceError(
                "ColorOS diagnostics export did not click one exact save location"
            )
        if hidden_extension_policy != DIAGNOSTICS_EXPORT_FILE_NAME_SUFFIX:
            raise FullUiJourneyEvidenceError(
                "ColorOS diagnostics export did not prove the controlled requested-name "
                "suffix before provider actual-name normalization"
            )
        expected_visible_file_name = requested_file_name[
            : -len(DIAGNOSTICS_EXPORT_FILE_NAME_SUFFIX)
        ]
    else:
        if system_picker_flow != SYSTEM_PICKER_FLOW_DIRECT_FILENAME:
            raise FullUiJourneyEvidenceError(
                "non-ColorOS diagnostics export did not prove direct_filename flow"
            )
        if location_click_count != 0:
            raise FullUiJourneyEvidenceError(
                "non-ColorOS diagnostics export unexpectedly clicked a save location"
            )
        if hidden_extension_policy != HIDDEN_EXTENSION_POLICY_NONE:
            raise FullUiJourneyEvidenceError(
                "non-ColorOS diagnostics export unexpectedly hid an extension"
            )
        expected_visible_file_name = requested_file_name
    if visible_file_name != expected_visible_file_name:
        raise FullUiJourneyEvidenceError(
            "diagnostics export visible filename differs from its audited picker policy: "
            f"visible={visible_file_name!r} expected={expected_visible_file_name!r}"
        )
    _require_prefixed_sha256(exported, "export_sha256")
    _require_positive_integer(exported, "export_bytes")
    _require_exact(exported, "export_document_deleted", "true")
    if _require_sha256(exported, "second_running_artifact_sha256") != cycle_2_owner[1][0]:
        raise FullUiJourneyEvidenceError(
            "diagnostics export second-running artifact differs from cycle 2 evidence"
        )

    artifact_evidence_count = sum(
        _key("artifact_sha256") in bundle.values for bundle in bundles
    )
    if artifact_evidence_count != 13:
        raise FullUiJourneyEvidenceError(
            "expected exactly thirteen cycle-bound applied-artifact evidence values, "
            f"found {artifact_evidence_count}"
        )
    session_evidence_count = sum(
        _key("session_identity_sha256") in bundle.values for bundle in bundles
    )
    if session_evidence_count != 19:
        raise FullUiJourneyEvidenceError(
            "expected exactly nineteen session-bound stage evidence values, "
            f"found {session_evidence_count}"
        )
    return VerifiedFullUiJourneyEvidence(
        stage_count=len(bundles),
        session_evidence_count=session_evidence_count,
        artifact_evidence_count=artifact_evidence_count,
        browser_page_render_evidence_count=len(PAGE_STAGES),
        positive_download_observation_count=len(OBSERVATION_STAGES),
        diagnostics_filter_evidence_count=2,
        cycle_1_session_identity_sha256=cycle_1_owner[0][2],
        cycle_2_session_identity_sha256=cycle_2_owner[0][2],
        final_stopped_session_identity_sha256=final_stopped_session[2],
        diagnostics_export_evidence_level=diagnostics_export_evidence_level,
        diagnostics_export_requested_file_name=requested_file_name,
        diagnostics_export_actual_file_name=actual_document_display_name,
        diagnostics_export_actual_display_name_matches_receipt=(
            actual_display_name_matches_receipt
        ),
        diagnostics_export_provider_name_normalization=provider_name_normalization,
        diagnostics_export_callback_mapped_media_uri_count=(
            callback_mapped_media_uri_count
        ),
        diagnostics_export_callback_cleanup_checkpoint=(
            callback_cleanup_checkpoint
        ),
        diagnostics_export_exact_callback_row_query_count=(
            exact_callback_row_query_count
        ),
        diagnostics_export_exact_callback_row_identity=exact_callback_row_identity,
        diagnostics_export_exact_callback_row_generation_added=(
            exact_callback_row_generation_added
        ),
        diagnostics_export_exact_callback_row_creation_fence_kind=(
            exact_callback_row_creation_fence_kind
        ),
        diagnostics_export_exact_callback_row_generation_after_baseline=(
            exact_callback_row_generation_after_baseline
        ),
        diagnostics_export_exact_callback_row_publish_state=(
            exact_callback_row_publish_state
        ),
        diagnostics_export_exact_callback_row_verification=(
            exact_callback_row_verification
        ),
        diagnostics_export_cleanup_strategy=export_cleanup_strategy,
        diagnostics_export_callback_to_media_uri_match=callback_to_media_uri_match,
        diagnostics_export_callback_uri_unavailable_after_delete=(
            callback_uri_unavailable_after_delete
        ),
        diagnostics_export_preexisting_document_deleted_count=(
            preexisting_document_deleted_count
        ),
    )


def _result_lines(verified: VerifiedFullUiJourneyEvidence) -> tuple[str, ...]:
    return (
        "schema=netpilot.android-full-ui-journey-evidence.v3",
        "android_full_ui_journey_evidence_contract=passed",
        f"stage_count={verified.stage_count}",
        f"session_evidence_count={verified.session_evidence_count}",
        f"artifact_evidence_count={verified.artifact_evidence_count}",
        "browser_page_render_evidence_count="
        f"{verified.browser_page_render_evidence_count}",
        "positive_download_observation_count="
        f"{verified.positive_download_observation_count}",
        "diagnostics_filter_evidence_count="
        f"{verified.diagnostics_filter_evidence_count}",
        "cycle_1_session_identity_sha256="
        f"{verified.cycle_1_session_identity_sha256}",
        "cycle_2_session_identity_sha256="
        f"{verified.cycle_2_session_identity_sha256}",
        "final_stopped_session_identity_sha256="
        f"{verified.final_stopped_session_identity_sha256}",
        "diagnostics_export_evidence_level="
        f"{verified.diagnostics_export_evidence_level}",
        "diagnostics_export_requested_file_name="
        f"{verified.diagnostics_export_requested_file_name}",
        "diagnostics_export_actual_file_name="
        f"{verified.diagnostics_export_actual_file_name}",
        "diagnostics_export_actual_display_name_matches_receipt="
        f"{verified.diagnostics_export_actual_display_name_matches_receipt}",
        "diagnostics_export_provider_name_normalization="
        f"{verified.diagnostics_export_provider_name_normalization}",
        "diagnostics_export_callback_mapped_media_uri_count="
        f"{verified.diagnostics_export_callback_mapped_media_uri_count}",
        "diagnostics_export_callback_cleanup_checkpoint="
        f"{verified.diagnostics_export_callback_cleanup_checkpoint}",
        "diagnostics_export_exact_callback_row_query_count="
        f"{verified.diagnostics_export_exact_callback_row_query_count}",
        "diagnostics_export_exact_callback_row_identity="
        f"{verified.diagnostics_export_exact_callback_row_identity}",
        "diagnostics_export_exact_callback_row_generation_added="
        f"{verified.diagnostics_export_exact_callback_row_generation_added}",
        "diagnostics_export_exact_callback_row_creation_fence_kind="
        f"{verified.diagnostics_export_exact_callback_row_creation_fence_kind}",
        "diagnostics_export_exact_callback_row_generation_after_baseline="
        f"{verified.diagnostics_export_exact_callback_row_generation_after_baseline}",
        "diagnostics_export_exact_callback_row_publish_state="
        f"{verified.diagnostics_export_exact_callback_row_publish_state}",
        "diagnostics_export_exact_callback_row_verification="
        f"{verified.diagnostics_export_exact_callback_row_verification}",
        "diagnostics_export_cleanup_strategy="
        f"{verified.diagnostics_export_cleanup_strategy}",
        "diagnostics_export_callback_to_media_uri_match="
        f"{verified.diagnostics_export_callback_to_media_uri_match}",
        "diagnostics_export_callback_uri_unavailable_after_delete="
        f"{verified.diagnostics_export_callback_uri_unavailable_after_delete}",
        "diagnostics_export_preexisting_document_deleted_count="
        f"{verified.diagnostics_export_preexisting_document_deleted_count}",
    )


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser()
    parser.add_argument("--input", type=Path, required=True)
    parser.add_argument("--out", type=Path)
    return parser.parse_args()


def main() -> int:
    args = parse_args()
    try:
        output = args.input.read_text(encoding="utf-8")
        verified = verify_full_ui_journey_evidence(output)
    except (OSError, UnicodeDecodeError, FullUiJourneyEvidenceError) as error:
        print(f"android full UI journey evidence contract: {error}", file=sys.stderr)
        return 1
    rendered = "\n".join(_result_lines(verified)) + "\n"
    if args.out is not None:
        try:
            args.out.parent.mkdir(parents=True, exist_ok=True)
            args.out.write_text(rendered, encoding="utf-8")
        except OSError as error:
            print(
                f"android full UI journey evidence contract: cannot write {args.out}: {error}",
                file=sys.stderr,
            )
            return 1
    print(rendered, end="")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
