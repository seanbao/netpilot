#!/usr/bin/env python3
"""Generate or verify the deterministic NetPilot bridge v1 descriptor."""

from __future__ import annotations

import argparse
import base64
from dataclasses import dataclass
import hashlib
import ipaddress
import json
import math
from pathlib import Path
import re
import subprocess
import sys
import tempfile
from typing import Any, Iterable


FINGERPRINT_PATTERN = re.compile(r"^sha256:[0-9a-f]{64}$")
STATE_LINEAGE_PATTERN = re.compile(r"^s1:[0-9a-f]{32}$")
HOST_STATE_LINEAGE_PATTERN = re.compile(r"^h1:[0-9a-f]{32}$")
TRACEPARENT_PATTERN = re.compile(
    r"^00-([0-9a-f]{32})-([0-9a-f]{16})-([0-9a-f]{2})$"
)
TRACESTATE_KEY_PATTERN = re.compile(
    r"^(?:[a-z][a-z0-9_\-*/]{0,255}|[a-z0-9][a-z0-9_\-*/]{0,240}@[a-z][a-z0-9_\-*/]{0,13})$"
)
REQUEST_KINDS = frozenset(("negotiate", "execute", "cancel"))
RESPONSE_KINDS = frozenset(("negotiate", "execute", "cancel", "error"))
EXPECTED_FIXTURE_COUNT = 223
EXPECTED_TYPED_OPERATIONS = frozenset(
    (
        "importProfile",
        "saveProfile",
        "listProfiles",
        "getProfileContent",
        "getProfileDetail",
        "listBuiltInPolicies",
        "adoptLegacyRoutingPolicyAuthority",
        "putProfileContent",
        "previewProfileArtifact",
        "activateProfile",
        "renameProfile",
        "deleteProfile",
        "prepareTunnelArtifact",
        "getRuntimeConfig",
        "listRuntimeObservations",
        "listRuntimeMetricSamples",
        "listRuntimeChanges",
        "upsertRuntimePolicy",
        "upsertRuleOverlay",
        "deleteRuleOverlay",
        "clearDecisionCache",
        "restoreDecisionCache",
        "clearRuntimeDiagnostics",
        "queryMutation",
        "listMutations",
        "reconcileExpiredDecisionCaches",
        "reportMetricSamples",
        "reportRuntimeObservations",
        "reportRuntimeDnsEvidence",
        "readRuntimeDnsEvidence",
        "recoverRuntimeDns",
        "verifyRuntimeTarget",
        "targetOperationIntent",
        "reportRuntimeTargetEvidence",
        "readRuntimeTargetEvidence",
        "clearRuntimeTargetEvidence",
        "setRuntimeTargetTransferPaused",
        "setSelectorGroupSelection",
        "readLiveSelectorGroups",
        "planRuntimePaths",
        "initializeCore",
        "flushCore",
        "closeCore",
        "redactText",
        "getTunnelStatus",
        "getHostDiagnostics",
        "getHostSnapshot",
        "loadUiPreferences",
        "getNotificationPermissionStatus",
        "updateUiPreferences",
        "applyTunnelPreferences",
        "startTunnel",
        "stopTunnel",
        "recoverTunnelSession",
        "queryHostCommand",
        "listHostCommands",
        "reportUiHeartbeat",
        "reportUiSessionEnd",
        "probePaths",
        "ensureNotificationPermission",
        "openAppSettings",
        "exportDiagnostics",
        "pickProfileFile",
        "readEnhancementGrantChoices",
        "previewEnhancementGrant",
        "confirmEnhancementGrant",
        "revokeEnhancementGrant",
        "readEnhancementGrants",
        "readRuntimeEnhancementTargetCache",
        "clearRuntimeEnhancementTargetCache",
        "restoreRuntimeEnhancementTargetCache",
    )
)
STRICT_EXECUTE_PAIR_OPERATIONS = frozenset(
    ("initializeCore", "flushCore", "closeCore", "redactText", "readLiveSelectorGroups")
)
MUTATION_OPERATIONS = {
    "saveProfile": "OPERATION_SAVE_PROFILE",
    "activateProfile": "OPERATION_ACTIVATE_PROFILE",
    "renameProfile": "OPERATION_RENAME_PROFILE",
    "deleteProfile": "OPERATION_DELETE_PROFILE",
    "upsertRuntimePolicy": "OPERATION_UPSERT_RUNTIME_POLICY",
    "upsertRuleOverlay": "OPERATION_UPSERT_RULE_OVERLAY",
    "deleteRuleOverlay": "OPERATION_DELETE_RULE_OVERLAY",
    "clearDecisionCache": "OPERATION_CLEAR_DECISION_CACHE",
    "restoreDecisionCache": "OPERATION_RESTORE_DECISION_CACHE",
    "clearRuntimeDiagnostics": "OPERATION_CLEAR_RUNTIME_DIAGNOSTICS",
    "clearRuntimeTargetEvidence": "OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE",
    "adoptLegacyRoutingPolicyAuthority": "OPERATION_ADOPT_LEGACY_ROUTING_POLICY_AUTHORITY",
    "confirmEnhancementGrant": "OPERATION_CONFIRM_ENHANCEMENT_GRANT",
    "revokeEnhancementGrant": "OPERATION_REVOKE_ENHANCEMENT_GRANT",
    "clearRuntimeEnhancementTargetCache": "OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE",
    "restoreRuntimeEnhancementTargetCache": "OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE",
    "setRuntimeTargetTransferPaused": "OPERATION_SET_RUNTIME_TARGET_TRANSFER_PAUSED",
    "setSelectorGroupSelection": "OPERATION_SET_SELECTOR_GROUP_SELECTION",
    "applyRuntimeTemporaryTargetRoute": "OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE",
    "revokeRuntimeTemporaryTargetRoute": "OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE",
}
HOST_COMMAND_OPERATIONS = {
    "updateUiPreferences": "OPERATION_UPDATE_UI_PREFERENCES",
    "applyTunnelPreferences": "OPERATION_APPLY_TUNNEL_PREFERENCES",
    "startTunnel": "OPERATION_START_TUNNEL",
    "stopTunnel": "OPERATION_STOP_TUNNEL",
    "recoverTunnelSession": "OPERATION_RECOVER_TUNNEL_SESSION",
}
ACTIVITY_REQUEST_OPERATIONS = {
    "ensureNotificationPermission": "OPERATION_ENSURE_NOTIFICATION_PERMISSION",
    "openAppSettings": "OPERATION_OPEN_APP_SETTINGS",
    "exportDiagnostics": "OPERATION_EXPORT_DIAGNOSTICS",
    "pickProfileFile": "OPERATION_PICK_PROFILE_FILE",
}
ACTIVITY_OPERATION_NUMBERS = {
    "OPERATION_ENSURE_NOTIFICATION_PERMISSION": 207,
    "OPERATION_OPEN_APP_SETTINGS": 208,
    "OPERATION_EXPORT_DIAGNOSTICS": 210,
    "OPERATION_PICK_PROFILE_FILE": 211,
}
ACTIVITY_MAX_LIFETIME_MS = {
    "OPERATION_ENSURE_NOTIFICATION_PERMISSION": 120_000,
    "OPERATION_OPEN_APP_SETTINGS": 120_000,
    "OPERATION_EXPORT_DIAGNOSTICS": 120_000,
    "OPERATION_PICK_PROFILE_FILE": 300_000,
}
ACTIVITY_LOGICAL_ID_PATTERN = re.compile(
    r"^a1:([0-9]+):([1-9][0-9]*):([1-9][0-9]*):([0-9a-f]{32})$"
)
ACTIVITY_REQUEST_STATES = frozenset(
    (
        "ACTIVITY_REQUEST_STATE_PENDING",
        "ACTIVITY_REQUEST_STATE_COMPLETED",
        "ACTIVITY_REQUEST_STATE_CANCELLED",
        "ACTIVITY_REQUEST_STATE_EXPIRED",
        "ACTIVITY_REQUEST_STATE_FAILED",
    )
)
UI_LIFECYCLE_STATES = frozenset(
    (
        "UI_LIFECYCLE_STATE_RESUMED",
        "UI_LIFECYCLE_STATE_INACTIVE",
        "UI_LIFECYCLE_STATE_PAUSED",
        "UI_LIFECYCLE_STATE_DETACHED",
        "UI_LIFECYCLE_STATE_HIDDEN",
    )
)
UI_POINTER_EVENT_KINDS = frozenset(
    (
        "UI_POINTER_EVENT_KIND_DOWN",
        "UI_POINTER_EVENT_KIND_UP",
        "UI_POINTER_EVENT_KIND_CANCEL",
    )
)
TUNNEL_STATES = frozenset(
    (
        "TUNNEL_LIFECYCLE_STATE_STOPPED",
        "TUNNEL_LIFECYCLE_STATE_AWAITING_AUTHORIZATION",
        "TUNNEL_LIFECYCLE_STATE_STARTING",
        "TUNNEL_LIFECYCLE_STATE_RUNNING",
        "TUNNEL_LIFECYCLE_STATE_STOPPING",
        "TUNNEL_LIFECYCLE_STATE_FAILED",
    )
)
UI_TELEMETRY_DISPOSITIONS = frozenset(
    (
        "UI_TELEMETRY_DISPOSITION_ACCEPTED",
        "UI_TELEMETRY_DISPOSITION_PERSISTED",
        "UI_TELEMETRY_DISPOSITION_COALESCED",
        "UI_TELEMETRY_DISPOSITION_ENDED",
        "UI_TELEMETRY_DISPOSITION_ALREADY_ENDED",
        "UI_TELEMETRY_DISPOSITION_STALE",
        "UI_TELEMETRY_DISPOSITION_REJECTED_ENDED",
    )
)
SETTINGS_DESTINATIONS = frozenset(
    (
        "SETTINGS_DESTINATION_APPLICATION_DETAILS",
        "SETTINGS_DESTINATION_BATTERY_OPTIMIZATION",
    )
)
ACTIVITY_TERMINAL_OUTCOMES = {
    "ACTIVITY_REQUEST_STATE_COMPLETED": "completed",
    "ACTIVITY_REQUEST_STATE_CANCELLED": "cancelled",
    "ACTIVITY_REQUEST_STATE_EXPIRED": "expired",
}
MAX_DIAGNOSTICS_EXPORT_BYTES = 4 * 1024 * 1024
MAX_DIAGNOSTICS_CHUNK_BYTES = 48 * 1024
MAX_PROFILE_CONTENT_BYTES = 1024 * 1024
MAX_PROFILE_CONTENT_CHUNK_BYTES = 48 * 1024
SUPPORTED_MUTATION_OPERATIONS = frozenset(
    (*MUTATION_OPERATIONS.values(), *HOST_COMMAND_OPERATIONS.values())
)
RUNTIME_MATCH_KINDS = frozenset(
    (
        "RUNTIME_MATCH_KIND_MATCH",
        "RUNTIME_MATCH_KIND_DOMAIN",
        "RUNTIME_MATCH_KIND_DOMAIN_SUFFIX",
        "RUNTIME_MATCH_KIND_DOMAIN_KEYWORD",
        "RUNTIME_MATCH_KIND_IP_CIDR",
        "RUNTIME_MATCH_KIND_IP_CIDR6",
    )
)
RUNTIME_STRATEGIES = frozenset(
    (
        "RUNTIME_STRATEGY_BALANCED",
        "RUNTIME_STRATEGY_MANUAL_ORDER",
        "RUNTIME_STRATEGY_LATENCY_FIRST",
        "RUNTIME_STRATEGY_BANDWIDTH_FIRST",
        "RUNTIME_STRATEGY_STICKY",
    )
)
RUNTIME_LOG_LEVELS = frozenset(
    (
        "RUNTIME_LOG_LEVEL_ERROR",
        "RUNTIME_LOG_LEVEL_INFO",
        "RUNTIME_LOG_LEVEL_DEBUG",
    )
)
PATH_TYPES = frozenset(
    (
        "PATH_TYPE_DIRECT",
        "PATH_TYPE_PROXY_GROUP",
        "PATH_TYPE_NODE",
    )
)
LISTABLE_MUTATION_STATES = frozenset(
    (
        "MUTATION_STATE_RESERVED",
        "MUTATION_STATE_RUNNING",
        "MUTATION_STATE_COMMITTED",
        "MUTATION_STATE_REJECTED_TERMINAL",
        "MUTATION_STATE_UNKNOWN",
        "MUTATION_STATE_OUTCOME_EVICTED",
        "MUTATION_STATE_EXPIRED",
    )
)
TERMINAL_MUTATION_STATES = frozenset(
    (
        "MUTATION_STATE_COMMITTED",
        "MUTATION_STATE_REJECTED_TERMINAL",
        "MUTATION_STATE_OUTCOME_EVICTED",
        "MUTATION_STATE_EXPIRED",
    )
)
MUTATION_LOGICAL_ID_PATTERN = re.compile(
    r"^m1:([1-9][0-9]*):([1-9][0-9]*):([0-9a-f]{32})$"
)
RUNTIME_EVIDENCE_ID_PATTERN = re.compile(r"^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$")
RUNTIME_CHANGE_ID_PATTERN = re.compile(r"^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$")
RUNTIME_EVIDENCE_SESSION_PATTERN = re.compile(r"^[0-9a-f]{64}$")
RUNTIME_EVIDENCE_PRODUCER_PATTERN = re.compile(
    r"^(rm1|ap1|mp1|sp1):([0-9a-f]{32})$"
)
RUNTIME_OBSERVATION_PAGE_TOKEN_PATTERN = re.compile(
    r"^roc1_[A-Za-z0-9_-]{32}$"
)
RUNTIME_OBSERVATION_SNAPSHOT_ID_PATTERN = re.compile(
    r"^ros1_[A-Za-z0-9_-]{32}$"
)
RUNTIME_METRIC_SAMPLE_PAGE_TOKEN_PATTERN = re.compile(
    r"^rmc1_[A-Za-z0-9_-]{32}$"
)
RUNTIME_METRIC_SAMPLE_SNAPSHOT_ID_PATTERN = re.compile(
    r"^rms1_[A-Za-z0-9_-]{32}$"
)
RUNTIME_CHANGE_PAGE_TOKEN_PATTERN = re.compile(
    r"^rcc1_[A-Za-z0-9_-]{32}$"
)
RUNTIME_CHANGE_SNAPSHOT_ID_PATTERN = re.compile(
    r"^rcs1_[A-Za-z0-9_-]{32}$"
)
MAX_RUNTIME_OBSERVATION_PAGE_SIZE = 32
MAX_RUNTIME_METRIC_SAMPLE_PAGE_SIZE = 32
MAX_RUNTIME_CHANGE_PAGE_SIZE = 32
RUNTIME_EVIDENCE_PRODUCER_KINDS = frozenset(
    (
        "RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR",
        "RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE",
        "RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE",
        "RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST",
    )
)
RUNTIME_EVIDENCE_PRODUCER_PREFIXES = {
    "RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR": "rm1",
    "RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE": "ap1",
    "RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE": "mp1",
    "RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST": "sp1",
}
MUTATION_RECOVERY_HORIZON_MS = 30 * 24 * 60 * 60 * 1000


class BridgeContractVerificationError(RuntimeError):
    """Raised when a bridge schema artifact or fixture is not canonical."""


@dataclass(frozen=True)
class ContractPaths:
    repository: Path

    @property
    def contracts(self) -> Path:
        return self.repository / "contracts"

    @property
    def schema(self) -> Path:
        return self.contracts / "netpilot" / "v1"

    @property
    def descriptor(self) -> Path:
        return self.schema / "schema.pb"

    @property
    def fingerprint(self) -> Path:
        return self.schema / "schema.fingerprint"

    @property
    def source_fingerprint(self) -> Path:
        return self.schema / "schema-source.sha256"

    @property
    def toolchain(self) -> Path:
        return self.schema / "toolchain.json"

    @property
    def testdata(self) -> Path:
        return self.schema / "testdata"


@dataclass(frozen=True)
class ContractVerification:
    descriptor_sha256: str
    source_sha256: str
    proto_count: int
    fixture_count: int


def _sha256_bytes(value: bytes) -> str:
    return hashlib.sha256(value).hexdigest()


def discover_proto_files(contracts: Path) -> tuple[Path, ...]:
    files = tuple(sorted(contracts.glob("netpilot/v1/*.proto")))
    if not files:
        raise BridgeContractVerificationError("no netpilot/v1 protobuf sources found")
    return files


def canonical_source_bytes(contracts: Path, proto_files: Iterable[Path]) -> bytes:
    output = bytearray()
    for path in sorted(proto_files):
        try:
            relative = path.relative_to(contracts).as_posix()
            content = path.read_bytes()
        except (OSError, ValueError) as error:
            raise BridgeContractVerificationError(f"cannot read protobuf source {path}: {error}") from error
        output.extend(relative.encode("utf-8"))
        output.append(0)
        output.extend(content)
        output.append(0)
    return bytes(output)


def canonical_source_sha256(contracts: Path, proto_files: Iterable[Path]) -> str:
    return _sha256_bytes(canonical_source_bytes(contracts, proto_files))


def expected_protoc_version(toolchain_path: Path) -> str:
    try:
        toolchain = json.loads(toolchain_path.read_text(encoding="utf-8"))
        version = toolchain["descriptor_generator"]["version"]
    except (OSError, KeyError, TypeError, json.JSONDecodeError) as error:
        raise BridgeContractVerificationError(f"invalid toolchain file {toolchain_path}: {error}") from error
    if not isinstance(version, str) or not version:
        raise BridgeContractVerificationError("descriptor generator version is empty")
    return version


def protoc_version(protoc: str) -> str:
    try:
        completed = subprocess.run(
            [protoc, "--version"],
            check=False,
            capture_output=True,
            text=True,
        )
    except OSError as error:
        raise BridgeContractVerificationError(f"cannot execute {protoc}: {error}") from error
    version = completed.stdout.strip()
    if completed.returncode != 0 or not version:
        detail = (completed.stdout + completed.stderr).strip()
        raise BridgeContractVerificationError(f"{protoc} --version failed: {detail}")
    return version


def generate_descriptor(contracts: Path, proto_files: Iterable[Path], output: Path, protoc: str) -> None:
    relative_files = []
    for path in sorted(proto_files):
        try:
            relative_files.append(path.relative_to(contracts).as_posix())
        except ValueError as error:
            raise BridgeContractVerificationError(f"protobuf source is outside {contracts}: {path}") from error
    command = [
        protoc,
        "--proto_path=.",
        "--fatal_warnings",
        "--include_imports",
        f"--descriptor_set_out={output}",
        *relative_files,
    ]
    completed = subprocess.run(
        command,
        cwd=contracts,
        check=False,
        capture_output=True,
        text=True,
    )
    if completed.returncode != 0:
        detail = (completed.stdout + completed.stderr).strip()
        raise BridgeContractVerificationError(
            f"protoc descriptor generation failed with exit code {completed.returncode}:\n{detail}"
        )


def _read_expected_hash(path: Path, *, fingerprint: bool) -> str:
    try:
        value = path.read_text(encoding="utf-8").strip()
    except OSError as error:
        raise BridgeContractVerificationError(f"cannot read {path}: {error}") from error
    pattern = FINGERPRINT_PATTERN if fingerprint else re.compile(r"^[0-9a-f]{64}$")
    if pattern.fullmatch(value) is None:
        raise BridgeContractVerificationError(f"invalid hash in {path}")
    return value.removeprefix("sha256:")


def _envelope_kind(payload: dict[str, Any], allowed: frozenset[str], path: Path) -> str:
    kinds = sorted(key for key in allowed if key in payload)
    if len(kinds) != 1:
        raise BridgeContractVerificationError(
            f"{path} must contain exactly one of {sorted(allowed)}, found {kinds}"
        )
    return kinds[0]


def _integer(value: Any, field: str, path: Path, *, positive: bool = False) -> int:
    if isinstance(value, bool):
        raise BridgeContractVerificationError(f"{path} {field} must be an integer")
    try:
        parsed = int(value)
    except (TypeError, ValueError) as error:
        raise BridgeContractVerificationError(
            f"{path} {field} must be an integer"
        ) from error
    if isinstance(value, float) and value != parsed:
        raise BridgeContractVerificationError(f"{path} {field} must be an integer")
    if positive and parsed <= 0:
        raise BridgeContractVerificationError(f"{path} {field} must be positive")
    return parsed


def _validate_mutation_ref(
    value: Any,
    path: Path,
    field: str,
    *,
    expected_operation: str | None = None,
) -> dict[str, Any]:
    if not isinstance(value, dict):
        raise BridgeContractVerificationError(f"{path} {field} must be an object")
    logical_id = value.get("logicalId")
    operation = value.get("operation")
    fingerprint = value.get("payloadFingerprint")
    match = (
        MUTATION_LOGICAL_ID_PATTERN.fullmatch(logical_id)
        if isinstance(logical_id, str)
        else None
    )
    if match is None or match.group(3) == "0" * 32:
        raise BridgeContractVerificationError(
            f"{path} {field}.logicalId is not canonical"
        )
    created = _integer(
        value.get("createdUnixMs"), f"{field}.createdUnixMs", path, positive=True
    )
    expires = _integer(
        value.get("expiresUnixMs"), f"{field}.expiresUnixMs", path, positive=True
    )
    if (
        int(match.group(1)) != created
        or int(match.group(2)) != expires
        or expires <= created
        or expires - created > MUTATION_RECOVERY_HORIZON_MS
    ):
        raise BridgeContractVerificationError(
            f"{path} {field}.logicalId does not bind its recovery timestamps"
        )
    if operation not in SUPPORTED_MUTATION_OPERATIONS:
        raise BridgeContractVerificationError(
            f"{path} {field}.operation is not a supported mutation"
        )
    if expected_operation is not None and operation != expected_operation:
        raise BridgeContractVerificationError(
            f"{path} {field}.operation does not match the execute operation"
        )
    if not isinstance(fingerprint, str) or FINGERPRINT_PATTERN.fullmatch(fingerprint) is None:
        raise BridgeContractVerificationError(
            f"{path} {field}.payloadFingerprint is not canonical SHA-256"
        )
    return value


def _validate_list_mutations_request(value: Any, path: Path) -> None:
    if not isinstance(value, dict):
        raise BridgeContractVerificationError(
            f"{path} execute.listMutations must be an object"
        )
    states = value.get("states", [])
    if not isinstance(states, list) or any(
        not isinstance(state, str) or state not in LISTABLE_MUTATION_STATES
        for state in states
    ):
        raise BridgeContractVerificationError(
            f"{path} execute.listMutations.states contains an unsupported state"
        )
    if len(states) != len(set(states)):
        raise BridgeContractVerificationError(
            f"{path} execute.listMutations.states contains duplicates"
        )
    page_size = _integer(
        value.get("pageSize", 0), "execute.listMutations.pageSize", path
    )
    if page_size < 0 or page_size > 256:
        raise BridgeContractVerificationError(
            f"{path} execute.listMutations.pageSize is outside 0..256"
        )
    page_token = value.get("pageToken", "")
    if not isinstance(page_token, str) or len(page_token) > 512:
        raise BridgeContractVerificationError(
            f"{path} execute.listMutations.pageToken is invalid"
        )


def _require_nonempty_string(value: Any, path: Path, field: str) -> str:
    if not isinstance(value, str) or not value.strip():
        raise BridgeContractVerificationError(f"{path} {field} must be non-empty")
    return value


def _require_safe_document_basename(value: Any, path: Path, field: str) -> str:
    file_name = _require_nonempty_string(value, path, field)
    try:
        encoded = file_name.encode("utf-8")
    except UnicodeEncodeError as error:
        raise BridgeContractVerificationError(
            f"{path} {field} is not a safe document basename"
        ) from error
    if (
        file_name != file_name.strip()
        or file_name in {".", ".."}
        or len(encoded) > 255
        or re.search(r"[\x00-\x1f\x7f-\x9f\\/:*?\"<>|]", file_name)
    ):
        raise BridgeContractVerificationError(
            f"{path} {field} is not a safe document basename"
        )
    return file_name


def _require_exact_object_keys(
    value: Any,
    path: Path,
    field: str,
    expected: frozenset[str],
) -> dict[str, Any]:
    if not isinstance(value, dict) or set(value) != expected:
        raise BridgeContractVerificationError(
            f"{path} {field} may contain only {sorted(expected)}"
        )
    return value


def _validate_state_version(value: Any, path: Path, field: str) -> dict[str, Any]:
    version = _require_exact_object_keys(
        value,
        path,
        field,
        frozenset(("lineage", "generation")),
    )
    lineage = version.get("lineage")
    if not isinstance(lineage, str) or STATE_LINEAGE_PATTERN.fullmatch(lineage) is None:
        raise BridgeContractVerificationError(
            f"{path} {field}.lineage is not canonical"
        )
    _integer(version.get("generation"), f"{field}.generation", path, positive=True)
    return version


def _validate_host_state_version(value: Any, path: Path, field: str) -> dict[str, Any]:
    version = _require_exact_object_keys(
        value,
        path,
        field,
        frozenset(("lineage", "generation")),
    )
    lineage = version.get("lineage")
    if (
        not isinstance(lineage, str)
        or HOST_STATE_LINEAGE_PATTERN.fullmatch(lineage) is None
    ):
        raise BridgeContractVerificationError(
            f"{path} {field}.lineage is not canonical"
        )
    _integer(version.get("generation"), f"{field}.generation", path, positive=True)
    return version


def _validate_tunnel_session_expectation(value: Any, path: Path, field: str) -> str:
    if not isinstance(value, dict) or len(value) != 1:
        raise BridgeContractVerificationError(
            f"{path} {field} must select exactly one session identity"
        )
    kind, identity = next(iter(value.items()))
    if kind == "absent":
        if identity is not True:
            raise BridgeContractVerificationError(
                f"{path} {field}.absent must be true"
            )
        return kind
    if kind == "corrupt":
        corrupt = _require_exact_object_keys(
            identity,
            path,
            f"{field}.corrupt",
            frozenset(("sha256", "sizeBytes")),
        )
        sha256 = corrupt.get("sha256")
        if not isinstance(sha256, str) or re.fullmatch(r"[0-9a-f]{64}", sha256) is None:
            raise BridgeContractVerificationError(
                f"{path} {field}.corrupt.sha256 is not canonical SHA-256"
            )
        size_bytes = _integer(
            corrupt.get("sizeBytes"),
            f"{field}.corrupt.sizeBytes",
            path,
        )
        if size_bytes < 0:
            raise BridgeContractVerificationError(
                f"{path} {field}.corrupt.sizeBytes must be non-negative"
            )
        return kind
    if kind != "session":
        raise BridgeContractVerificationError(
            f"{path} {field} has an unsupported session identity"
        )
    cursor = _require_exact_object_keys(
        identity,
        path,
        f"{field}.session",
        frozenset(("ref", "revision", "updatedUnixMs")),
    )
    ref = _require_exact_object_keys(
        cursor.get("ref"),
        path,
        f"{field}.session.ref",
        frozenset(("opaqueId", "generation")),
    )
    opaque_id = ref.get("opaqueId")
    if not isinstance(opaque_id, str) or re.fullmatch(r"[0-9a-f]{64}", opaque_id) is None:
        raise BridgeContractVerificationError(
            f"{path} {field}.session.ref.opaqueId is not canonical"
        )
    _integer(ref.get("generation"), f"{field}.session.ref.generation", path, positive=True)
    _integer(cursor.get("revision"), f"{field}.session.revision", path, positive=True)
    _integer(
        cursor.get("updatedUnixMs"),
        f"{field}.session.updatedUnixMs",
        path,
        positive=True,
    )
    return kind


def _validate_path_ref(value: Any, path: Path, field: str) -> None:
    if not isinstance(value, dict) or set(value) - {"type", "name"}:
        raise BridgeContractVerificationError(
            f"{path} {field} must contain only type and optional name"
        )
    path_type = value.get("type")
    if path_type not in PATH_TYPES:
        raise BridgeContractVerificationError(
            f"{path} {field}.type must be a supported non-unspecified path type"
        )
    if path_type != "PATH_TYPE_DIRECT":
        _require_nonempty_string(value.get("name"), path, f"{field}.name")


def _sha256_fingerprint(value: bytes) -> str:
    return "sha256:" + hashlib.sha256(value).hexdigest()


def _validate_ui_telemetry_request(
    operation: str, value: Any, path: Path
) -> None:
    heartbeat_fields = frozenset(
        (
            "sessionId",
            "sequence",
            "clientUnixMs",
            "tabIndex",
            "busy",
            "busyPhase",
            "runtimeRefreshInProgress",
            "startupSelfTestInProgress",
            "exportDiagnosticsInProgress",
            "lifecycle",
            "tunnelState",
            "eventLoopLagMs",
            "maxEventLoopLagMs",
            "skippedCount",
            "frameCount",
            "frameSlowCount",
            "frameFrozenCount",
            "frameMaxBuildMs",
            "frameMaxRasterMs",
            "frameMaxTotalMs",
            "frameLastSlowUnixMs",
            "inputPointerDownCount",
            "inputPointerUpCount",
            "inputPointerCancelCount",
            "inputLastPointerDownUnixMs",
            "inputLastPointerUpUnixMs",
            "inputLastPointerCancelUnixMs",
            "inputLastPointerUnixMs",
            "inputLastPointerKind",
            "reason",
        )
    )
    session_end_fields = frozenset(
        ("sessionId", "sequence", "clientUnixMs", "lifecycle", "tunnelState", "reason")
    )
    expected = heartbeat_fields if operation == "reportUiHeartbeat" else session_end_fields
    request = _require_exact_object_keys(value, path, f"execute.{operation}", expected)
    _require_nonempty_string(request["sessionId"], path, f"execute.{operation}.sessionId")
    _integer(request["sequence"], f"execute.{operation}.sequence", path, positive=True)
    _integer(request["clientUnixMs"], f"execute.{operation}.clientUnixMs", path, positive=True)
    if request["lifecycle"] not in UI_LIFECYCLE_STATES:
        raise BridgeContractVerificationError(
            f"{path} execute.{operation}.lifecycle must be non-unspecified"
        )
    if request["tunnelState"] not in TUNNEL_STATES:
        raise BridgeContractVerificationError(
            f"{path} execute.{operation}.tunnelState must be non-unspecified"
        )
    if not isinstance(request["reason"], str):
        raise BridgeContractVerificationError(
            f"{path} execute.{operation}.reason must be a string"
        )
    if operation != "reportUiHeartbeat":
        return
    for name in (
        "busy",
        "runtimeRefreshInProgress",
        "startupSelfTestInProgress",
        "exportDiagnosticsInProgress",
    ):
        if not isinstance(request[name], bool):
            raise BridgeContractVerificationError(
                f"{path} execute.{operation}.{name} must be boolean"
            )
    if not isinstance(request["busyPhase"], str):
        raise BridgeContractVerificationError(
            f"{path} execute.{operation}.busyPhase must be a string"
        )
    if request["inputLastPointerKind"] not in UI_POINTER_EVENT_KINDS:
        raise BridgeContractVerificationError(
            f"{path} execute.{operation}.inputLastPointerKind must be non-unspecified"
        )
    tab_index = _integer(request["tabIndex"], f"execute.{operation}.tabIndex", path)
    if tab_index < 0:
        raise BridgeContractVerificationError(
            f"{path} execute.{operation}.tabIndex must be non-negative"
        )
    for name in heartbeat_fields - {
        "sessionId",
        "clientUnixMs",
        "tabIndex",
        "busy",
        "busyPhase",
        "runtimeRefreshInProgress",
        "startupSelfTestInProgress",
        "exportDiagnosticsInProgress",
        "lifecycle",
        "tunnelState",
        "inputLastPointerKind",
        "reason",
    }:
        parsed = _integer(request[name], f"execute.{operation}.{name}", path)
        if parsed < 0:
            raise BridgeContractVerificationError(
                f"{path} execute.{operation}.{name} must be non-negative"
            )


def _validate_probe_paths_request(value: Any, path: Path) -> None:
    request = _require_exact_object_keys(
        value,
        path,
        "execute.probePaths",
        frozenset(("profileId", "url", "timeoutMs", "expected", "recordSamples", "maxPaths")),
    )
    _require_nonempty_string(request["profileId"], path, "execute.probePaths.profileId")
    url = _require_nonempty_string(request["url"], path, "execute.probePaths.url")
    if re.fullmatch(r"https?://[^\s/]+(?:/[^\s]*)?", url) is None:
        raise BridgeContractVerificationError(
            f"{path} execute.probePaths.url must be an absolute HTTP(S) URL"
        )
    timeout_ms = _integer(request["timeoutMs"], "execute.probePaths.timeoutMs", path)
    if timeout_ms < 1000 or timeout_ms > 30000:
        raise BridgeContractVerificationError(
            f"{path} execute.probePaths.timeoutMs is outside 1000..30000"
        )
    _require_nonempty_string(request["expected"], path, "execute.probePaths.expected")
    if not isinstance(request["recordSamples"], bool):
        raise BridgeContractVerificationError(
            f"{path} execute.probePaths.recordSamples must be boolean"
        )
    max_paths = _integer(request["maxPaths"], "execute.probePaths.maxPaths", path)
    if max_paths < 1 or max_paths > 64:
        raise BridgeContractVerificationError(
            f"{path} execute.probePaths.maxPaths is outside 1..64"
        )


def _validate_activity_ref(
    value: Any,
    path: Path,
    field: str,
    *,
    expected_operation: str,
) -> dict[str, Any]:
    ref = _require_exact_object_keys(
        value,
        path,
        field,
        frozenset(("logicalId", "operation", "payloadFingerprint", "createdUnixMs", "expiresUnixMs")),
    )
    if ref["operation"] != expected_operation:
        raise BridgeContractVerificationError(
            f"{path} {field}.operation does not match the execute operation"
        )
    fingerprint = ref["payloadFingerprint"]
    if not isinstance(fingerprint, str) or FINGERPRINT_PATTERN.fullmatch(fingerprint) is None:
        raise BridgeContractVerificationError(f"{path} {field}.payloadFingerprint is invalid")
    created = _integer(ref["createdUnixMs"], f"{field}.createdUnixMs", path, positive=True)
    expires = _integer(ref["expiresUnixMs"], f"{field}.expiresUnixMs", path, positive=True)
    if expires <= created:
        raise BridgeContractVerificationError(f"{path} {field} has a non-positive lifetime")
    if expires - created > ACTIVITY_MAX_LIFETIME_MS[expected_operation]:
        raise BridgeContractVerificationError(
            f"{path} {field} lifetime exceeds the operation limit"
        )
    logical_id = ref["logicalId"]
    match = ACTIVITY_LOGICAL_ID_PATTERN.fullmatch(logical_id) if isinstance(logical_id, str) else None
    operation_number = ACTIVITY_OPERATION_NUMBERS[expected_operation]
    if (
        match is None
        or tuple(map(int, match.groups()[:3])) != (operation_number, created, expires)
        or match.group(4) == "0" * 32
    ):
        raise BridgeContractVerificationError(f"{path} {field}.logicalId is not canonical")
    return ref


def _validate_diagnostics_manifest(value: Any, path: Path, field: str) -> dict[str, Any]:
    manifest = _require_exact_object_keys(
        value,
        path,
        field,
        frozenset(("fileName", "mediaType", "contentSizeBytes", "contentSha256", "chunkCount")),
    )
    _require_safe_document_basename(
        manifest["fileName"], path, f"{field}.fileName"
    )
    if manifest["mediaType"] != "text/plain; charset=utf-8":
        raise BridgeContractVerificationError(f"{path} {field}.mediaType is unsupported")
    size = _integer(manifest["contentSizeBytes"], f"{field}.contentSizeBytes", path, positive=True)
    if size > MAX_DIAGNOSTICS_EXPORT_BYTES:
        raise BridgeContractVerificationError(f"{path} {field}.contentSizeBytes exceeds 4 MiB")
    content_hash = manifest["contentSha256"]
    if not isinstance(content_hash, str) or FINGERPRINT_PATTERN.fullmatch(content_hash) is None:
        raise BridgeContractVerificationError(f"{path} {field}.contentSha256 is invalid")
    chunks = _integer(manifest["chunkCount"], f"{field}.chunkCount", path, positive=True)
    if chunks > 128 or chunks > size:
        raise BridgeContractVerificationError(f"{path} {field}.chunkCount is invalid")
    return manifest


def _canonical_diagnostics_manifest(manifest: dict[str, Any]) -> bytes:
    source = {
        "chunk_count": _integer(manifest["chunkCount"], "manifest.chunkCount", Path("manifest")),
        "content_sha256": manifest["contentSha256"],
        "content_size_bytes": _integer(manifest["contentSizeBytes"], "manifest.contentSizeBytes", Path("manifest")),
        "file_name": manifest["fileName"],
        "media_type": manifest["mediaType"],
    }
    return json.dumps(source, ensure_ascii=False, separators=(",", ":"), sort_keys=True).encode("utf-8")


def _validate_diagnostics_chunk(value: Any, path: Path, field: str) -> tuple[int, bytes]:
    chunk = _require_exact_object_keys(
        value,
        path,
        field,
        frozenset(("index", "data", "dataSha256")),
    )
    index = _integer(chunk["index"], f"{field}.index", path)
    if index < 0:
        raise BridgeContractVerificationError(f"{path} {field}.index must be non-negative")
    encoded = chunk["data"]
    if not isinstance(encoded, str):
        raise BridgeContractVerificationError(f"{path} {field}.data must be base64")
    try:
        data = base64.b64decode(encoded, validate=True)
    except ValueError as error:
        raise BridgeContractVerificationError(f"{path} {field}.data must be canonical base64") from error
    if not data or len(data) > MAX_DIAGNOSTICS_CHUNK_BYTES:
        raise BridgeContractVerificationError(f"{path} {field}.data is outside 1..48 KiB")
    if chunk["dataSha256"] != _sha256_fingerprint(data):
        raise BridgeContractVerificationError(f"{path} {field}.dataSha256 does not match data")
    return index, data


def _validate_activity_request(
    operation: str, value: Any, path: Path
) -> tuple[dict[str, Any], str]:
    if not isinstance(value, dict):
        raise BridgeContractVerificationError(f"{path} execute.{operation} must be an object")
    allowed_actions = {"begin", "query"}
    if operation == "exportDiagnostics":
        allowed_actions.add("appendChunk")
    if set(value) - allowed_actions:
        raise BridgeContractVerificationError(
            f"{path} execute.{operation} contains unsupported action fields"
        )
    action = _envelope_kind(value, frozenset(allowed_actions), path)
    body = value[action]
    if not isinstance(body, dict):
        raise BridgeContractVerificationError(f"{path} execute.{operation}.{action} must be an object")
    ref = _validate_activity_ref(
        body.get("ref"),
        path,
        f"execute.{operation}.{action}.ref",
        expected_operation=ACTIVITY_REQUEST_OPERATIONS[operation],
    )
    if action == "query":
        _require_exact_object_keys(body, path, f"execute.{operation}.query", frozenset(("ref",)))
        return ref, action
    if operation in {"ensureNotificationPermission", "pickProfileFile"}:
        _require_exact_object_keys(body, path, f"execute.{operation}.begin", frozenset(("ref",)))
        expected_fingerprint = _sha256_fingerprint(b"{}")
    elif operation == "openAppSettings":
        begin = _require_exact_object_keys(
            body,
            path,
            "execute.openAppSettings.begin",
            frozenset(("ref", "destination")),
        )
        if begin["destination"] not in SETTINGS_DESTINATIONS:
            raise BridgeContractVerificationError(
                f"{path} execute.openAppSettings.begin.destination is not caller-selectable"
            )
        intent = json.dumps(
            {"destination": begin["destination"]}, separators=(",", ":"), sort_keys=True
        ).encode("utf-8")
        expected_fingerprint = _sha256_fingerprint(intent)
    elif action == "begin":
        begin = _require_exact_object_keys(
            body,
            path,
            "execute.exportDiagnostics.begin",
            frozenset(("ref", "manifest", "firstChunk")),
        )
        manifest = _validate_diagnostics_manifest(
            begin["manifest"], path, "execute.exportDiagnostics.begin.manifest"
        )
        index, _ = _validate_diagnostics_chunk(
            begin["firstChunk"], path, "execute.exportDiagnostics.begin.firstChunk"
        )
        if index != 0:
            raise BridgeContractVerificationError(
                f"{path} execute.exportDiagnostics.begin.firstChunk.index must be zero"
            )
        expected_fingerprint = _sha256_fingerprint(_canonical_diagnostics_manifest(manifest))
    else:
        append = _require_exact_object_keys(
            body,
            path,
            "execute.exportDiagnostics.appendChunk",
            frozenset(("ref", "chunk")),
        )
        _validate_diagnostics_chunk(
            append["chunk"], path, "execute.exportDiagnostics.appendChunk.chunk"
        )
        return ref, action
    if ref["payloadFingerprint"] != expected_fingerprint:
        raise BridgeContractVerificationError(
            f"{path} execute.{operation}.{action}.ref does not bind the canonical intent"
        )
    return ref, action


def _validate_ui_telemetry_pair(
    operation: str,
    request_body: dict[str, Any],
    response_body: Any,
    response_path: Path,
) -> None:
    response = _require_exact_object_keys(
        response_body,
        response_path,
        f"execute.{operation}",
        frozenset(("receipt",)),
    )
    receipt = response["receipt"]
    if not isinstance(receipt, dict):
        raise BridgeContractVerificationError(
            f"{response_path} execute.{operation}.receipt must be an object"
        )
    required = {"sessionId", "acceptedSequence", "disposition", "acceptedUnixMs"}
    allowed = required | {"durableSequence", "endedSequence"}
    if not required.issubset(receipt) or set(receipt) - allowed:
        raise BridgeContractVerificationError(
            f"{response_path} execute.{operation}.receipt has an invalid shape"
        )
    if receipt["sessionId"] != request_body["sessionId"]:
        raise BridgeContractVerificationError(
            f"{response_path} execute.{operation}.receipt changed sessionId"
        )
    requested_sequence = _integer(
        request_body["sequence"], f"execute.{operation}.sequence", response_path, positive=True
    )
    accepted_sequence = _integer(
        receipt["acceptedSequence"],
        f"execute.{operation}.receipt.acceptedSequence",
        response_path,
        positive=True,
    )
    disposition = receipt["disposition"]
    if disposition not in UI_TELEMETRY_DISPOSITIONS:
        raise BridgeContractVerificationError(
            f"{response_path} execute.{operation}.receipt.disposition is unsupported"
        )
    _integer(
        receipt["acceptedUnixMs"],
        f"execute.{operation}.receipt.acceptedUnixMs",
        response_path,
        positive=True,
    )
    advances = {
        "UI_TELEMETRY_DISPOSITION_ACCEPTED",
        "UI_TELEMETRY_DISPOSITION_PERSISTED",
        "UI_TELEMETRY_DISPOSITION_COALESCED",
        "UI_TELEMETRY_DISPOSITION_ENDED",
    }
    if disposition in advances and accepted_sequence != requested_sequence:
        raise BridgeContractVerificationError(
            f"{response_path} execute.{operation}.receipt did not accept the request sequence"
        )
    durable_required = disposition in {
        "UI_TELEMETRY_DISPOSITION_PERSISTED",
        "UI_TELEMETRY_DISPOSITION_ENDED",
        "UI_TELEMETRY_DISPOSITION_ALREADY_ENDED",
    }
    if durable_required != ("durableSequence" in receipt):
        raise BridgeContractVerificationError(
            f"{response_path} execute.{operation}.receipt has inconsistent durableSequence"
        )
    if "durableSequence" in receipt:
        durable = _integer(
            receipt["durableSequence"],
            f"execute.{operation}.receipt.durableSequence",
            response_path,
            positive=True,
        )
        if durable > accepted_sequence:
            raise BridgeContractVerificationError(
                f"{response_path} execute.{operation}.receipt durableSequence exceeds admission"
            )
    ended_required = disposition in {
        "UI_TELEMETRY_DISPOSITION_ENDED",
        "UI_TELEMETRY_DISPOSITION_ALREADY_ENDED",
        "UI_TELEMETRY_DISPOSITION_REJECTED_ENDED",
    }
    if ended_required != ("endedSequence" in receipt):
        raise BridgeContractVerificationError(
            f"{response_path} execute.{operation}.receipt has inconsistent endedSequence"
        )
    if "endedSequence" in receipt:
        ended = _integer(
            receipt["endedSequence"],
            f"execute.{operation}.receipt.endedSequence",
            response_path,
            positive=True,
        )
        if disposition == "UI_TELEMETRY_DISPOSITION_ENDED" and ended != requested_sequence:
            raise BridgeContractVerificationError(
                f"{response_path} execute.{operation}.receipt endedSequence changed"
            )
    if operation == "reportUiSessionEnd" and disposition not in {
        "UI_TELEMETRY_DISPOSITION_ENDED",
        "UI_TELEMETRY_DISPOSITION_ALREADY_ENDED",
        "UI_TELEMETRY_DISPOSITION_STALE",
    }:
        raise BridgeContractVerificationError(
            f"{response_path} reportUiSessionEnd has a non-terminal disposition"
        )


def _validate_probe_paths_pair(
    request_body: dict[str, Any], response_body: Any, response_path: Path
) -> None:
    expected_fields = frozenset(
        (
            "profileId",
            "url",
            "timeoutMs",
            "expected",
            "pathSource",
            "pathCount",
            "pathCountTotal",
            "maxPaths",
            "pathsTruncated",
            "recordSamples",
            "sampleMode",
            "samplesRecorded",
            "sampleCount",
            "sampleError",
            "cacheUpdated",
            "reloadRequested",
            "results",
            "provenance",
        )
    )
    response = _require_exact_object_keys(
        response_body, response_path, "execute.probePaths", expected_fields
    )
    for name in ("profileId", "url", "timeoutMs", "expected", "maxPaths", "recordSamples"):
        if response[name] != request_body[name]:
            raise BridgeContractVerificationError(
                f"{response_path} execute.probePaths changed {name}"
            )
    if response["pathSource"] not in {
        "PATH_PROBE_SOURCE_REQUEST",
        "PATH_PROBE_SOURCE_AVAILABLE_PATHS",
        "PATH_PROBE_SOURCE_RULE_OVERLAY_FIXED",
        "PATH_PROBE_SOURCE_RULE_OVERLAY",
        "PATH_PROBE_SOURCE_RUNTIME_POLICY",
        "PATH_PROBE_SOURCE_UNAVAILABLE",
    }:
        raise BridgeContractVerificationError(
            f"{response_path} execute.probePaths.pathSource is unsupported"
        )
    expected_mode = (
        "PATH_PROBE_SAMPLE_MODE_MANUAL"
        if request_body["recordSamples"]
        else "PATH_PROBE_SAMPLE_MODE_STARTUP_SELF_TEST"
    )
    if response["sampleMode"] != expected_mode:
        raise BridgeContractVerificationError(
            f"{response_path} execute.probePaths.sampleMode changed"
        )
    expected_producer_kind = (
        "RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE"
        if request_body["recordSamples"]
        else "RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST"
    )
    _validate_runtime_evidence_provenance(
        response["provenance"],
        response_path,
        "execute.probePaths.provenance",
        expected_profile_id=response["profileId"],
        allowed_kinds=frozenset((expected_producer_kind,)),
    )
    for name in ("pathsTruncated", "recordSamples", "samplesRecorded", "cacheUpdated", "reloadRequested"):
        if not isinstance(response[name], bool):
            raise BridgeContractVerificationError(
                f"{response_path} execute.probePaths.{name} must be boolean"
            )
    results = response["results"]
    if not isinstance(results, list):
        raise BridgeContractVerificationError(
            f"{response_path} execute.probePaths.results must be a list"
        )
    path_count = _integer(response["pathCount"], "execute.probePaths.pathCount", response_path)
    path_count_total = _integer(
        response["pathCountTotal"], "execute.probePaths.pathCountTotal", response_path
    )
    if path_count != len(results) or path_count_total < path_count:
        raise BridgeContractVerificationError(
            f"{response_path} execute.probePaths path counts are inconsistent"
        )
    for index, result in enumerate(results):
        if not isinstance(result, dict) or set(result) - {
            "path", "tag", "elapsedMs", "ok", "expected", "statusCode", "delayMs", "error"
        }:
            raise BridgeContractVerificationError(
                f"{response_path} execute.probePaths.results[{index}] has an invalid shape"
            )
        required = {"path", "tag", "elapsedMs", "ok", "expected"}
        if not required.issubset(result):
            raise BridgeContractVerificationError(
                f"{response_path} execute.probePaths.results[{index}] is incomplete"
            )
        _validate_path_ref(result["path"], response_path, f"execute.probePaths.results[{index}].path")
        if not isinstance(result["ok"], bool):
            raise BridgeContractVerificationError(
                f"{response_path} execute.probePaths.results[{index}].ok must be boolean"
            )
        for name in ("elapsedMs", "statusCode", "delayMs"):
            if name in result and _integer(result[name], f"results[{index}].{name}", response_path) < 0:
                raise BridgeContractVerificationError(
                    f"{response_path} execute.probePaths.results[{index}].{name} is negative"
                )


def _validate_activity_receipt(
    value: Any,
    response_path: Path,
    field: str,
    expected_ref: dict[str, Any],
    expected_operation: str,
) -> tuple[dict[str, Any], str]:
    if not isinstance(value, dict):
        raise BridgeContractVerificationError(f"{response_path} {field} must be an object")
    required = {"ref", "state", "replayed", "updatedUnixMs"}
    allowed = required | {"terminalUnixMs", "terminalError"}
    if not required.issubset(value) or set(value) - allowed:
        raise BridgeContractVerificationError(f"{response_path} {field} has an invalid shape")
    ref = _validate_activity_ref(
        value["ref"], response_path, f"{field}.ref", expected_operation=expected_operation
    )
    if ref != expected_ref:
        raise BridgeContractVerificationError(f"{response_path} {field}.ref changed")
    state = value["state"]
    if state not in ACTIVITY_REQUEST_STATES:
        raise BridgeContractVerificationError(f"{response_path} {field}.state is unsupported")
    if not isinstance(value["replayed"], bool):
        raise BridgeContractVerificationError(f"{response_path} {field}.replayed must be boolean")
    updated = _integer(value["updatedUnixMs"], f"{field}.updatedUnixMs", response_path, positive=True)
    created = _integer(ref["createdUnixMs"], f"{field}.ref.createdUnixMs", response_path, positive=True)
    expires = _integer(ref["expiresUnixMs"], f"{field}.ref.expiresUnixMs", response_path, positive=True)
    if updated < created:
        raise BridgeContractVerificationError(f"{response_path} {field}.updatedUnixMs predates its ref")
    terminal = state != "ACTIVITY_REQUEST_STATE_PENDING"
    if terminal != ("terminalUnixMs" in value):
        raise BridgeContractVerificationError(f"{response_path} {field} has inconsistent terminal time")
    if terminal:
        terminal_time = _integer(
            value["terminalUnixMs"], f"{field}.terminalUnixMs", response_path, positive=True
        )
        if terminal_time != updated:
            raise BridgeContractVerificationError(
                f"{response_path} {field} terminal and update times differ"
            )
        expired = state == "ACTIVITY_REQUEST_STATE_EXPIRED"
        if (expired and terminal_time < expires) or (not expired and terminal_time >= expires):
            raise BridgeContractVerificationError(
                f"{response_path} {field} violates expiry-priority ordering"
            )
    elif updated >= expires:
        raise BridgeContractVerificationError(
            f"{response_path} {field} pending update reached its expiry"
        )
    has_error = "terminalError" in value
    if has_error != (state == "ACTIVITY_REQUEST_STATE_FAILED"):
        raise BridgeContractVerificationError(f"{response_path} {field} has inconsistent terminalError")
    if has_error:
        _validate_structured_error(value["terminalError"], response_path, f"{field}.terminalError")
    return value, state


def _validate_activity_fence(value: Any, path: Path, field: str) -> tuple[int, int]:
    fence = _require_exact_object_keys(
        value, path, field, frozenset(("activityGeneration", "resumeSequence"))
    )
    return (
        _integer(fence["activityGeneration"], f"{field}.activityGeneration", path, positive=True),
        _integer(fence["resumeSequence"], f"{field}.resumeSequence", path, positive=True),
    )


def _validate_activity_pair(
    operation: str,
    request_body: dict[str, Any],
    response_body: Any,
    request_path: Path,
    response_path: Path,
) -> None:
    expected_ref, action = _validate_activity_request(operation, request_body, request_path)
    if not isinstance(response_body, dict) or "receipt" not in response_body:
        raise BridgeContractVerificationError(
            f"{response_path} execute.{operation} response has no receipt"
        )
    _, state = _validate_activity_receipt(
        response_body["receipt"],
        response_path,
        f"execute.{operation}.receipt",
        expected_ref,
        ACTIVITY_REQUEST_OPERATIONS[operation],
    )
    outcomes = {name for name in ("completed", "cancelled", "expired") if name in response_body}
    expected_outcome = ACTIVITY_TERMINAL_OUTCOMES.get(state)
    if expected_outcome is None:
        if outcomes:
            raise BridgeContractVerificationError(
                f"{response_path} execute.{operation} has an outcome for {state}"
            )
    elif outcomes != {expected_outcome}:
        raise BridgeContractVerificationError(
            f"{response_path} execute.{operation} outcome does not match {state}"
        )
    allowed = {"receipt", "completed", "cancelled", "expired"}
    if operation == "openAppSettings":
        allowed.add("activity")
        activity = response_body.get("activity")
        required = {
            "requestedDestination", "launchedDestination", "requested", "launched", "launchFence"
        }
        if not isinstance(activity, dict) or not required.issubset(activity) or set(activity) - (required | {"resumedFence"}):
            raise BridgeContractVerificationError(
                f"{response_path} execute.openAppSettings.activity has an invalid shape"
            )
        if activity["requestedDestination"] not in SETTINGS_DESTINATIONS:
            raise BridgeContractVerificationError(
                f"{response_path} execute.openAppSettings.activity requested an invalid destination"
            )
        if not isinstance(activity["requested"], bool) or not isinstance(activity["launched"], bool):
            raise BridgeContractVerificationError(
                f"{response_path} execute.openAppSettings.activity flags must be boolean"
            )
        launch_fence = _validate_activity_fence(
            activity["launchFence"], response_path, "execute.openAppSettings.activity.launchFence"
        )
        if action == "begin" and activity["requestedDestination"] != request_body["begin"]["destination"]:
            raise BridgeContractVerificationError(
                f"{response_path} execute.openAppSettings changed destination"
            )
        if state == "ACTIVITY_REQUEST_STATE_COMPLETED":
            if not activity["requested"] or not activity["launched"] or "resumedFence" not in activity:
                raise BridgeContractVerificationError(
                    f"{response_path} completed settings request lacks launch/resume proof"
                )
            resumed_fence = _validate_activity_fence(
                activity["resumedFence"], response_path, "execute.openAppSettings.activity.resumedFence"
            )
            if resumed_fence <= launch_fence:
                raise BridgeContractVerificationError(
                    f"{response_path} completed settings request has no newer resume fence"
                )
        elif "resumedFence" in activity:
            raise BridgeContractVerificationError(
                f"{response_path} pending settings request has a resume fence"
            )
        if expected_outcome == "completed":
            _require_exact_object_keys(
                response_body["completed"], response_path, "execute.openAppSettings.completed", frozenset()
            )
    elif operation == "exportDiagnostics":
        allowed.add("progress")
        progress = _require_exact_object_keys(
            response_body.get("progress"),
            response_path,
            "execute.exportDiagnostics.progress",
            frozenset(("manifest", "chunksReceived", "bytesReceived")),
        )
        manifest = _validate_diagnostics_manifest(
            progress["manifest"], response_path, "execute.exportDiagnostics.progress.manifest"
        )
        chunks = _integer(progress["chunksReceived"], "progress.chunksReceived", response_path)
        received = _integer(progress["bytesReceived"], "progress.bytesReceived", response_path)
        if chunks < 0 or chunks > _integer(manifest["chunkCount"], "manifest.chunkCount", response_path):
            raise BridgeContractVerificationError(
                f"{response_path} execute.exportDiagnostics.progress chunks are invalid"
            )
        if received < 0 or received > _integer(manifest["contentSizeBytes"], "manifest.contentSizeBytes", response_path):
            raise BridgeContractVerificationError(
                f"{response_path} execute.exportDiagnostics.progress bytes are invalid"
            )
        if expected_outcome == "completed":
            completed = _require_exact_object_keys(
                response_body["completed"],
                response_path,
                "execute.exportDiagnostics.completed",
                frozenset(("fileName", "destinationUri", "bytesWritten", "contentSha256")),
            )
            _require_safe_document_basename(
                completed["fileName"],
                response_path,
                "execute.exportDiagnostics.completed.fileName",
            )
            if (
                completed["contentSha256"] != manifest["contentSha256"]
                or _integer(completed["bytesWritten"], "completed.bytesWritten", response_path)
                != _integer(manifest["contentSizeBytes"], "manifest.contentSizeBytes", response_path)
            ):
                raise BridgeContractVerificationError(
                    f"{response_path} execute.exportDiagnostics.completed content does not match manifest"
                )
            _require_nonempty_string(
                completed["destinationUri"], response_path, "execute.exportDiagnostics.completed.destinationUri"
            )
    elif operation == "ensureNotificationPermission" and expected_outcome == "completed":
        completed = _require_exact_object_keys(
            response_body["completed"],
            response_path,
            "execute.ensureNotificationPermission.completed",
            frozenset(("granted", "required", "requested", "permanentlyDenied")),
        )
        if any(not isinstance(completed[name], bool) for name in completed):
            raise BridgeContractVerificationError(
                f"{response_path} notification permission result flags must be boolean"
            )
    elif operation == "pickProfileFile" and expected_outcome == "completed":
        completed = _require_exact_object_keys(
            response_body["completed"],
            response_path,
            "execute.pickProfileFile.completed",
            frozenset(("sourceName", "contentLease")),
        )
        source_name = _require_nonempty_string(
            completed["sourceName"], response_path, "completed.sourceName"
        )
        try:
            source_name_bytes = source_name.encode("utf-8")
        except UnicodeEncodeError as error:
            raise BridgeContractVerificationError(
                f"{response_path} execute.pickProfileFile.completed.sourceName is unsafe"
            ) from error
        if (
            source_name != source_name.strip()
            or len(source_name_bytes) > 255
            or re.search(r"[\x00-\x1f\x7f-\x9f\\/:*?\"<>|]", source_name)
        ):
            raise BridgeContractVerificationError(
                f"{response_path} execute.pickProfileFile.completed.sourceName is unsafe"
            )
        _validate_profile_content_lease(
            completed["contentLease"],
            response_path,
            "execute.pickProfileFile.completed.contentLease",
        )
    if expected_outcome == "cancelled":
        cancelled = _require_exact_object_keys(
            response_body["cancelled"], response_path, f"execute.{operation}.cancelled", frozenset(("reason",))
        )
        _require_nonempty_string(cancelled["reason"], response_path, f"execute.{operation}.cancelled.reason")
    if expected_outcome == "expired":
        expired = _require_exact_object_keys(
            response_body["expired"], response_path, f"execute.{operation}.expired", frozenset(("expiredUnixMs",))
        )
        expired_at = _integer(
            expired["expiredUnixMs"],
            f"execute.{operation}.expired.expiredUnixMs",
            response_path,
            positive=True,
        )
        if expired_at != _integer(expected_ref["expiresUnixMs"], "ref.expiresUnixMs", response_path):
            raise BridgeContractVerificationError(
                f"{response_path} execute.{operation}.expired differs from its ref"
            )
    if set(response_body) - allowed:
        raise BridgeContractVerificationError(
            f"{response_path} execute.{operation} response contains unsupported fields"
        )


def _validate_runtime_policy_command(value: Any, path: Path, field: str) -> None:
    command = _require_exact_object_keys(
        value,
        path,
        field,
        frozenset(
            (
                "enabled",
                "candidatePaths",
                "strategy",
                "logLevel",
                "cacheTtlSeconds",
                "suspectThreshold",
                "probeTimeoutMs",
                "probeExpected",
                "bandwidthBytes",
            )
        ),
    )
    if not isinstance(command["enabled"], bool):
        raise BridgeContractVerificationError(f"{path} {field}.enabled must be boolean")
    candidate_paths = command["candidatePaths"]
    if not isinstance(candidate_paths, list) or not candidate_paths:
        raise BridgeContractVerificationError(
            f"{path} {field}.candidatePaths must be a non-empty list"
        )
    for index, candidate in enumerate(candidate_paths):
        _validate_path_ref(candidate, path, f"{field}.candidatePaths[{index}]")
    if command["strategy"] not in RUNTIME_STRATEGIES:
        raise BridgeContractVerificationError(
            f"{path} {field}.strategy must be non-unspecified"
        )
    if command["logLevel"] not in RUNTIME_LOG_LEVELS:
        raise BridgeContractVerificationError(
            f"{path} {field}.logLevel must be non-unspecified"
        )
    for numeric_field in (
        "cacheTtlSeconds",
        "suspectThreshold",
        "probeTimeoutMs",
        "bandwidthBytes",
    ):
        _integer(
            command[numeric_field],
            f"{field}.{numeric_field}",
            path,
            positive=True,
        )
    _require_nonempty_string(command["probeExpected"], path, f"{field}.probeExpected")


def _validate_rule_overlay_command(value: Any, path: Path, field: str) -> None:
    if not isinstance(value, dict):
        raise BridgeContractVerificationError(f"{path} {field} must be an object")
    allowed = frozenset(
        (
            "name",
            "enabled",
            "kind",
            "value",
            "candidatePaths",
            "strategy",
            "cacheTtlSeconds",
            "fixedPath",
        )
    )
    if set(value) - allowed:
        raise BridgeContractVerificationError(
            f"{path} {field} may contain only {sorted(allowed)}"
        )
    required = {"enabled", "kind", "value", "strategy", "cacheTtlSeconds"}
    missing = required - set(value)
    if missing:
        raise BridgeContractVerificationError(
            f"{path} {field} is missing required fields {sorted(missing)}"
        )
    if value["kind"] not in RUNTIME_MATCH_KINDS:
        raise BridgeContractVerificationError(
            f"{path} {field}.kind must be non-unspecified"
        )
    if not isinstance(value["value"], str) or (
        value["kind"] != "RUNTIME_MATCH_KIND_MATCH" and not value["value"].strip()
    ):
        raise BridgeContractVerificationError(
            f"{path} {field}.value is invalid for its match kind"
        )
    if not isinstance(value["enabled"], bool):
        raise BridgeContractVerificationError(f"{path} {field}.enabled must be boolean")
    if value["strategy"] not in RUNTIME_STRATEGIES:
        raise BridgeContractVerificationError(
            f"{path} {field}.strategy must be non-unspecified"
        )
    _integer(
        value["cacheTtlSeconds"],
        f"{field}.cacheTtlSeconds",
        path,
        positive=True,
    )
    candidates = value.get("candidatePaths", [])
    if not isinstance(candidates, list):
        raise BridgeContractVerificationError(f"{path} {field}.candidatePaths must be a list")
    for index, candidate in enumerate(candidates):
        _validate_path_ref(candidate, path, f"{field}.candidatePaths[{index}]")
    fixed_path = value.get("fixedPath")
    if fixed_path is not None:
        _validate_path_ref(fixed_path, path, f"{field}.fixedPath")
    if not candidates and fixed_path is None:
        raise BridgeContractVerificationError(
            f"{path} {field} must select at least one candidate or fixed path"
        )


def _validate_runtime_mutation_request(
    operation: str, value: Any, path: Path
) -> None:
    if not isinstance(value, dict):
        raise BridgeContractVerificationError(
            f"{path} execute.{operation} must be an object"
        )
    _require_nonempty_string(
        value.get("profileId"), path, f"execute.{operation}.profileId"
    )

    if operation == "upsertRuntimePolicy":
        request = _require_exact_object_keys(
            value,
            path,
            "execute.upsertRuntimePolicy",
            frozenset(("profileId", "policy")),
        )
        _validate_runtime_policy_command(
            request["policy"], path, "execute.upsertRuntimePolicy.policy"
        )
        return

    if operation == "upsertRuleOverlay":
        actions = [name for name in ("create", "update") if name in value]
        if len(actions) != 1:
            raise BridgeContractVerificationError(
                f"{path} execute.upsertRuleOverlay must contain exactly one of create or update"
            )
        action = actions[0]
        _require_exact_object_keys(
            value,
            path,
            "execute.upsertRuleOverlay",
            frozenset(("profileId", action)),
        )
        if action == "create":
            _validate_rule_overlay_command(
                value[action], path, "execute.upsertRuleOverlay.create"
            )
            return
        update = _require_exact_object_keys(
            value[action],
            path,
            "execute.upsertRuleOverlay.update",
            frozenset(("ruleId", "rule")),
        )
        _require_nonempty_string(
            update["ruleId"], path, "execute.upsertRuleOverlay.update.ruleId"
        )
        _validate_rule_overlay_command(
            update["rule"], path, "execute.upsertRuleOverlay.update.rule"
        )
        return

    if operation == "deleteRuleOverlay":
        request = _require_exact_object_keys(
            value,
            path,
            "execute.deleteRuleOverlay",
            frozenset(("profileId", "ruleId")),
        )
        _require_nonempty_string(
            request["ruleId"], path, "execute.deleteRuleOverlay.ruleId"
        )
        return

    if operation == "clearDecisionCache":
        scopes = [name for name in ("all", "match") if name in value]
        if len(scopes) != 1:
            raise BridgeContractVerificationError(
                f"{path} execute.clearDecisionCache must contain exactly one of all or match"
            )
        scope = scopes[0]
        _require_exact_object_keys(
            value,
            path,
            "execute.clearDecisionCache",
            frozenset(("profileId", scope)),
        )
        if scope == "all":
            _require_exact_object_keys(
                value[scope],
                path,
                "execute.clearDecisionCache.all",
                frozenset(),
            )
            return
        match = _require_exact_object_keys(
            value[scope],
            path,
            "execute.clearDecisionCache.match",
            frozenset(("matchKind", "matchValue")),
        )
        if match["matchKind"] not in RUNTIME_MATCH_KINDS:
            raise BridgeContractVerificationError(
                f"{path} execute.clearDecisionCache.match.matchKind must not be unspecified"
            )
        _require_nonempty_string(
            match["matchValue"], path, "execute.clearDecisionCache.match.matchValue"
        )
        return

    if operation == "restoreDecisionCache":
        request = _require_exact_object_keys(
            value,
            path,
            "execute.restoreDecisionCache",
            frozenset(("profileId", "runtimeChangeId")),
        )
        _require_nonempty_string(
            request["runtimeChangeId"],
            path,
            "execute.restoreDecisionCache.runtimeChangeId",
        )
        return

    if operation == "clearRuntimeDiagnostics":
        _require_exact_object_keys(
            value,
            path,
            "execute.clearRuntimeDiagnostics",
            frozenset(("profileId",)),
        )
        return

    raise BridgeContractVerificationError(
        f"{path} execute.{operation} is not a supported runtime mutation"
    )


def _validate_target_identity(value: Any, path: Path) -> None:
    value = _require_exact_object_keys(value, path, "target", frozenset(("kind", "value", "port", "protocol", "family")))
    if (value["kind"] not in {"domain", "ipv4", "ipv6"} or
            value["protocol"] not in {"tcp", "udp"} or value["family"] not in {"any", "ipv4", "ipv6"} or
            not isinstance(value["value"], str) or not 1 <= len(value["value"]) <= 253 or
            not 1 <= _integer(value["port"], "target.port", path) <= 65535):
        raise BridgeContractVerificationError(f"{path} invalid target identity")


def _validate_target_intent_document(value: Any, path: Path) -> None:
    if not isinstance(value, dict) or set(value) - {"intentId", "createdUnixMs", "profileDisplayName", "clear", "verification", "enhancementCacheClear", "enhancementCacheRestore", "enhancementGrantConfirm", "enhancementGrantRevoke", "temporaryRouteApply", "temporaryRouteRevoke"}:
        raise BridgeContractVerificationError(f"{path} target intent has unknown fields")
    if not re.fullmatch(r"toi1_[0-9a-f]{32}", value.get("intentId", "")):
        raise BridgeContractVerificationError(f"{path} invalid target intent identity")
    created = _integer(value.get("createdUnixMs"), "intent.createdUnixMs", path, positive=True)
    label = value.get("profileDisplayName", "")
    if not isinstance(label, str) or label != label.strip() or len(label.encode()) > 160 or any(ord(c) < 32 or ord(c) == 127 for c in label):
        raise BridgeContractVerificationError(f"{path} invalid target intent display metadata")
    budget_kib = 36 if "temporaryRouteApply" in value or "temporaryRouteRevoke" in value else (32 if "enhancementGrantConfirm" in value or "enhancementGrantRevoke" in value else 16)
    if len(json.dumps(value, ensure_ascii=False).encode()) > budget_kib * 1024:
        raise BridgeContractVerificationError(f"{path} target intent exceeds storage budget")
    action = _envelope_kind(value, frozenset(("clear", "verification", "enhancementCacheClear", "enhancementCacheRestore", "enhancementGrantConfirm", "enhancementGrantRevoke", "temporaryRouteApply", "temporaryRouteRevoke")), path)
    if action == "verification":
        _validate_target_verification_request({"begin": value[action]}, path)
        return
    if action in {"temporaryRouteApply", "temporaryRouteRevoke"}:
        # A frozen display is not a lease, even after storage or expiration.
        # The retained command/ref alone is queried/replayed; never remint a
        # current grant or fill a legacy PathRef from this display.
        try:
            from scripts.scoped_temporary_target_contract import (ScopedTemporaryTargetContractError,
                validate_scoped_temporary_context, validate_scoped_temporary_target_request)
        except ModuleNotFoundError:
            from scoped_temporary_target_contract import (ScopedTemporaryTargetContractError,
                validate_scoped_temporary_context, validate_scoped_temporary_target_request)
        applying = action == "temporaryRouteApply"
        keys = {"command", "mutationRef", "reviewedScopedContext"}
        if applying:
            keys.add("reviewedDurationSeconds")
        pending = _require_exact_object_keys(value[action], path, "intent.temporary", frozenset(keys))
        operation = "applyRuntimeTemporaryTargetRoute" if applying else "revokeRuntimeTemporaryTargetRoute"
        try:
            validate_scoped_temporary_target_request(operation, pending["command"])
            display_value = pending["reviewedScopedContext"]
            # New apply intents compact only the selected display branch; old
            # full reviewed displays remain readable, not executable authority.
            compact = isinstance(display_value, dict) and isinstance(display_value.get("candidates"), list) and len(display_value["candidates"]) == 1 and "selectedCandidate" in display_value
            display = validate_scoped_temporary_context(display_value, narrowed=not applying or compact)
        except ScopedTemporaryTargetContractError as error:
            raise BridgeContractVerificationError(f"{path} invalid scoped temporary intent: {error}") from error
        command = pending["command"]
        if display["grant"]["profileId"] != command["profileId"] or "selectedCandidate" not in display:
            raise BridgeContractVerificationError(f"{path} pending scoped display changed the selected profile/branch")
        if applying and _integer(pending["reviewedDurationSeconds"], "intent.temporary.duration", path) not in {300, 900, 1800}:
            raise BridgeContractVerificationError(f"{path} invalid scoped temporary intent duration")
        expected = "OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE" if applying else "OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE"
        ref = _validate_mutation_ref(pending["mutationRef"], path, "intent.temporary.mutationRef", expected_operation=expected)
        canonical = {re.sub(r"(?<!^)(?=[A-Z])", "_", key).lower():
            (_integer(item, key, path) if key == "expectedRecordRevision" else item) for key, item in command.items()}
        fingerprint = _sha256_fingerprint(json.dumps(canonical, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode())
        if int(ref["createdUnixMs"]) != created or ref["payloadFingerprint"] != fingerprint:
            raise BridgeContractVerificationError(f"{path} scoped temporary intent changed the original command/ref")
        return
    if action in {"enhancementGrantConfirm", "enhancementGrantRevoke"}:
        confirming = action == "enhancementGrantConfirm"
        display_key = "reviewed" if confirming else "reviewedRecord"
        pending = _require_exact_object_keys(value[action], path, "intent.grant", frozenset(("command", "mutationRef", display_key)))
        operation = "confirmEnhancementGrant" if confirming else "revokeEnhancementGrant"
        command = pending["command"]
        _validate_enhancement_grant_request(operation, command, path)
        ref = _validate_mutation_ref(pending["mutationRef"], path, "intent.grant.mutationRef", expected_operation=MUTATION_OPERATIONS[operation])
        canonical = {re.sub(r"(?<!^)(?=[A-Z])", "_", k).lower(): (_integer(v, k, path) if k == "expectedRecordRevision" else v) for k, v in command.items()}
        if int(ref["createdUnixMs"]) != created or ref["payloadFingerprint"] != _sha256_fingerprint(json.dumps(canonical, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode()):
            raise BridgeContractVerificationError(f"{path} grant intent changed its frozen command or reference")
        display = pending[display_key]
        _validate_frozen_grant_display(display, confirming, path)
        if confirming:
            pairs = {"profileId": "profileId", "reviewId": "reviewId", "reviewSha256": "reviewSha256", "collectionRevision": "expectedCollectionRevision", "slotRevision": "expectedSlotRevision"}
            if any(display.get(a) != command.get(b) for a, b in pairs.items()):
                raise BridgeContractVerificationError(f"{path} saved review differs from original confirmation")
        elif display["source"].get("profileId") != command["profileId"] or display.get("recordId") != command["recordId"] or _integer(display.get("revision"), "record.revision", path) != _integer(command["expectedRecordRevision"], "record.expectedRevision", path) or display.get("identitySha256") != command["expectedRecordSha256"]:
            raise BridgeContractVerificationError(f"{path} saved record differs from original revocation")
        return
    if action in {"enhancementCacheClear", "enhancementCacheRestore"}:
        pending = _require_exact_object_keys(value[action], path, "intent.cache", frozenset(("command", "mutationRef")))
        operation = "clearRuntimeEnhancementTargetCache" if action == "enhancementCacheClear" else "restoreRuntimeEnhancementTargetCache"
        _validate_scoped_cache_request(operation, pending["command"], path)
        ref = _validate_mutation_ref(pending["mutationRef"], path, "intent.cache.mutationRef", expected_operation=MUTATION_OPERATIONS[operation])
        canonical = {re.sub(r"(?<!^)(?=[A-Z])", "_", k).lower(): v for k, v in pending["command"].items()}
        if int(ref["createdUnixMs"]) != created or ref["payloadFingerprint"] != _sha256_fingerprint(json.dumps(canonical, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode()):
            raise BridgeContractVerificationError(f"{path} cache intent does not bind its exact command")
        return
    clear = _require_exact_object_keys(value[action], path, "intent.clear", frozenset(("command", "mutationRef")))
    command = clear["command"]
    _validate_target_clear_request(command, path)
    ref = _validate_mutation_ref(clear["mutationRef"], path, "intent.clear.mutationRef", expected_operation="OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE")
    canonical = {
        "expected_configuration_revision": command["expectedConfigurationRevision"],
        "expected_scope_epoch": int(command["expectedScopeEpoch"]),
        "expected_scope_identity_sha256": command["expectedScopeIdentitySha256"],
        "expected_target_epoch": int(command["expectedTargetEpoch"]),
        "profile_id": command["profileId"],
        "target": command["target"],
    }
    if int(ref["createdUnixMs"]) != created or ref["payloadFingerprint"] != _sha256_fingerprint(json.dumps(canonical, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode()):
        raise BridgeContractVerificationError(f"{path} target clear intent does not bind its exact command")


def _validate_frozen_grant_display(value: Any, confirming: bool, path: Path) -> None:
    # Historical metadata is deliberately accepted after expiry, but never
    # normalized into a new request or treated as execution authority.
    allowed = ({"profileId", "reviewId", "reviewSha256", "configurationRevision", "collectionRevision", "slotRevision", "scopeSha256", "validUntilUnixMs", "scope", "permissions", "originalGroup", "replacesRecordId", "replacesRecordRevision", "replacesState"} if confirming else
               {"schemaVersion", "recordId", "revision", "identitySha256", "source", "scope", "permissions", "origin", "reviewSha256", "createdAtUnixMs", "expiresAtUnixMs"})
    if not isinstance(value, dict) or set(value) - allowed:
        raise BridgeContractVerificationError(f"{path} reviewed display includes unknown authority fields")
    p = value.get("permissions")
    required = {"withinOriginalGroup", "directToProxy", "proxyToDirect", "activeProbe", "hedge"}
    if not isinstance(p, dict) or not required <= set(p) or set(p) - required - {"otherGroups", "backgroundHandshake"} or any(type(p[k]) is not bool for k in required) or not _valid_background_permission(p, "otherGroups"):
        raise BridgeContractVerificationError(f"{path} reviewed independent permissions are incomplete")
    groups = p.get("otherGroups", [])
    if not isinstance(groups, list) or len(groups) > 16:
        raise BridgeContractVerificationError(f"{path} reviewed groups exceed budget")
    def group(g):
        if not isinstance(g, dict) or set(g) != {"name", "semanticSha256", "memberSetSha256"} or not isinstance(g.get("name"), str) or not g["name"] or any(FINGERPRINT_PATTERN.fullmatch(str(g[k])) is None for k in ("semanticSha256", "memberSetSha256")):
            raise BridgeContractVerificationError(f"{path} reviewed group binding is invalid")
    for g in groups:
        group(g)
    if len({g["name"] for g in groups}) != len(groups):
        raise BridgeContractVerificationError(f"{path} reviewed groups are repeated")
    scope = value.get("scope")
    if not isinstance(scope, dict) or len(scope) != 1 or not set(scope) <= {"group", "rule", "target"}:
        raise BridgeContractVerificationError(f"{path} reviewed scope is not exact")
    if "group" in scope:
        group(scope["group"])
    else:
        r = scope["rule"] if "rule" in scope else None
        if "target" in scope:
            t = scope["target"]
            if not isinstance(t, dict) or set(t) != {"kind", "value", "port", "protocol", "family", "rule"}:
                raise BridgeContractVerificationError(f"{path} reviewed target is invalid")
            _validate_target_identity({k: t[k] for k in ("kind", "value", "port", "protocol", "family")}, path)
            r = t["rule"]
        if not isinstance(r, dict) or set(r) - {"ruleSpace", "bindingOrdinal", "ruleFingerprint", "kind", "value", "originalAdapterType", "originalAdapter", "originalAdapterSha256", "originalGroup"} or not r.get("ruleSpace") or not r.get("kind") or not r.get("originalAdapter") or r.get("originalAdapterType") not in {"direct", "node", "group"} or any(FINGERPRINT_PATTERN.fullmatch(str(r.get(k, ""))) is None for k in ("ruleFingerprint", "originalAdapterSha256")):
            raise BridgeContractVerificationError(f"{path} reviewed actual rule binding is invalid")
        if "originalGroup" in r:
            group(r["originalGroup"])
    if confirming:
        for k in ("reviewSha256", "configurationRevision", "collectionRevision", "slotRevision", "scopeSha256"):
            if FINGERPRINT_PATTERN.fullmatch(str(value.get(k, ""))) is None:
                raise BridgeContractVerificationError(f"{path} saved review lacks {k}")
        _integer(value.get("validUntilUnixMs"), "review.validUntil", path, positive=True)
    else:
        s = value.get("source")
        if _integer(value.get("schemaVersion", 0), "record.schema", path) != 1 or _integer(value.get("revision", 0), "record.revision", path) <= 0 or not isinstance(s, dict) or set(s) != {"profileId", "contentSha256", "configurationRevision"} or not s["profileId"] or any(FINGERPRINT_PATTERN.fullmatch(str(s[k])) is None for k in ("contentSha256", "configurationRevision")) or FINGERPRINT_PATTERN.fullmatch(str(value.get("identitySha256", ""))) is None:
            raise BridgeContractVerificationError(f"{path} saved record identity is invalid")


def _target_intent_revision(value: Any) -> bool:
    return isinstance(value, str) and (value == "pti1_empty" or re.fullmatch(r"pti1_[0-9a-f]{32}", value) is not None)


def _validate_target_intent_request(value: Any, path: Path) -> None:
    if not isinstance(value, dict) or len(value) != 1:
        raise BridgeContractVerificationError(f"{path} target intent requires one action")
    action = _envelope_kind(value, frozenset(("read", "create", "delete")), path)
    if action == "read":
        if value[action] is not True:
            raise BridgeContractVerificationError(f"{path} target intent read must be true")
        return
    required = {"expectedRevision", "intent"} if action == "create" else {"expectedRevision", "expectedIntentId", "expectedIntentSha256"}
    body = _require_exact_object_keys(value[action], path, "targetIntent." + action, frozenset(required))
    if not _target_intent_revision(body["expectedRevision"]):
        raise BridgeContractVerificationError(f"{path} target intent requires an observed revision")
    if action == "create":
        _validate_target_intent_document(body["intent"], path)
    elif (body["expectedRevision"] == "pti1_empty" or not re.fullmatch(r"toi1_[0-9a-f]{32}", body["expectedIntentId"]) or not FINGERPRINT_PATTERN.fullmatch(body["expectedIntentSha256"])):
        raise BridgeContractVerificationError(f"{path} target intent delete requires exact identity and bytes")


def _validate_target_intent_pair(request: Any, response: Any, path: Path) -> None:
    _validate_target_intent_request(request, path)
    response = _require_exact_object_keys(response, path, "targetIntent.response", frozenset(("snapshot",)))
    snapshot = response["snapshot"]
    if not isinstance(snapshot, dict) or set(snapshot) - {"revision", "intent"} or not _target_intent_revision(snapshot.get("revision")):
        raise BridgeContractVerificationError(f"{path} target intent response has no valid snapshot")
    if "intent" in snapshot:
        if snapshot["revision"] == "pti1_empty":
            raise BridgeContractVerificationError(f"{path} empty revision cannot contain an intent")
        _validate_target_intent_document(snapshot["intent"], path)
    if "create" in request and (snapshot.get("intent") != request["create"]["intent"] or snapshot["revision"] == request["create"]["expectedRevision"]):
        raise BridgeContractVerificationError(f"{path} target intent create changed its frozen input")
    if "delete" in request and ("intent" in snapshot or snapshot["revision"] == request["delete"]["expectedRevision"]):
        raise BridgeContractVerificationError(f"{path} target intent delete is not confirmed")


def _validate_target_clear_request(value: Any, path: Path) -> None:
    value = _require_exact_object_keys(value, path, "target.clear", frozenset(("profileId", "expectedConfigurationRevision", "expectedScopeIdentitySha256", "expectedScopeEpoch", "target", "expectedTargetEpoch")))
    _require_nonempty_string(value["profileId"], path, "target.profileId")
    for key in ("expectedConfigurationRevision", "expectedScopeIdentitySha256"):
        if not isinstance(value[key], str) or FINGERPRINT_PATTERN.fullmatch(value[key]) is None:
            raise BridgeContractVerificationError(f"{path} target clear requires exact {key}")
    for key in ("expectedScopeEpoch", "expectedTargetEpoch"):
        _integer(value[key], key, path, positive=True)
    _validate_target_identity(value["target"], path)


def _validate_target_clear_result(command: Any, result: Any, path: Path) -> None:
    result = _require_exact_object_keys(result, path, "target.clear.result", frozenset(("configurationRevision", "scopeIdentitySha256", "scopeEpoch", "target", "previousTargetEpoch", "targetEpoch", "appliesToNewConnections")))
    for actual, expected in (("configurationRevision", "expectedConfigurationRevision"), ("scopeIdentitySha256", "expectedScopeIdentitySha256"), ("scopeEpoch", "expectedScopeEpoch"), ("previousTargetEpoch", "expectedTargetEpoch"), ("target", "target")):
        if result[actual] != command[expected]:
            raise BridgeContractVerificationError(f"{path} clear result changed {actual}")
    if not result["appliesToNewConnections"] or _integer(result["targetEpoch"], "targetEpoch", path) <= _integer(result["previousTargetEpoch"], "previousTargetEpoch", path):
        raise BridgeContractVerificationError(f"{path} clear result did not advance only the target epoch")


def _validate_target_read_request(value: Any, path: Path) -> None:
    if not isinstance(value, dict) or len(value) != 1 or not set(value) <= {"firstPage", "pageToken"}:
        raise BridgeContractVerificationError(f"{path} target read requires exactly one selector")
    if "pageToken" in value:
        _require_nonempty_string(value["pageToken"], path, "target.pageToken")
        return
    first = value["firstPage"]
    if not isinstance(first, dict) or "profileId" not in first or set(first) - {"profileId", "target", "pageSize", "minimumStateVersion", "networkContext"}:
        raise BridgeContractVerificationError(f"{path} invalid target first page")
    _require_nonempty_string(first["profileId"], path, "target.profileId")
    if "target" in first:
        _validate_target_identity(first["target"], path)
    if not 0 <= _integer(first.get("pageSize", 0), "target.pageSize", path) <= (2 if "target" in first else 8):
        raise BridgeContractVerificationError(f"{path} target page exceeds the bounded response budget")
    if "minimumStateVersion" in first:
        _validate_state_version(first["minimumStateVersion"], path, "target.minimumStateVersion")


def _validate_target_read_pair(request: Any, response: Any, path: Path) -> None:
    if not isinstance(response, dict):
        raise BridgeContractVerificationError(f"{path} missing target response")
    _validate_state_version(response.get("sourceStateVersion"), path, "target.sourceStateVersion")
    status = response.get("scopeStatus")
    if status not in {"uninitialized", "disabled", "stale_configuration", "retained", "current", "network_changed"} or bool(response.get("currentNetworkVerified")) != (status == "current"):
        raise BridgeContractVerificationError(f"{path} target retained scope was presented as current")
    if not response.get("retention", {}).get("retainedScopeOnly"):
        raise BridgeContractVerificationError(f"{path} target retention boundary missing")
    selected = response.get("selectedTarget")
    control = response.get("transferControl")
    if selected is not None:
        _validate_target_identity(selected, path)
        if not isinstance(control, dict) or set(control) != {"revision", "paused"} or not isinstance(control["paused"], bool):
            raise BridgeContractVerificationError(f"{path} exact target requires independent explicit transfer control")
        revision = control["revision"]
        if not isinstance(revision, str) or re.fullmatch(r"0|[1-9][0-9]*", revision) is None or int(revision) > (1 << 64) - 1:
            raise BridgeContractVerificationError(f"{path} transfer control revision is invalid")
    elif control is not None:
        raise BridgeContractVerificationError(f"{path} list page cannot supply transfer control")
    items = response.get("items", [])
    offset = _integer(response.get("offset", 0), "target.offset", path)
    total = _integer(response.get("totalRetainedItems", 0), "target.totalRetainedItems", path)
    if not isinstance(items, list) or len(items) > (2 if selected else 8) or not 0 <= offset <= offset+len(items) <= total <= 4096 or bool(response.get("complete")) != (offset+len(items) == total) or bool(response.get("complete")) == bool(response.get("nextPageToken")):
        raise BridgeContractVerificationError(f"{path} target page range or completion is inconsistent")
    first = request.get("firstPage")
    if first and (offset != 0 or response.get("profileId") != first.get("profileId") or selected != first.get("target")):
        raise BridgeContractVerificationError(f"{path} target first-page owner changed")
    for item in items:
        target = item.get("target", {})
        _validate_target_identity(target.get("target"), path)
        _integer(target.get("epoch"), "target.epoch", path, positive=True)
        if ("detail" in item) != bool(selected) or selected and target["target"] != selected:
            raise BridgeContractVerificationError(f"{path} target detail identity changed")
        if "recentResult" in target:
            recent = target["recentResult"]
            recent_path = recent.get("path", {})
            level, source = recent.get("level"), recent.get("source")
            outcome = recent.get("outcome")
            snapshot = _integer(response.get("snapshotUnixMs"), "target.snapshotUnixMs", path, positive=True)
            observed = _integer(recent.get("observedAtUnixMs"), "target.recent.observed", path, positive=True)
            until = _integer(recent.get("validUntilUnixMs"), "target.recent.until", path, positive=True)
            count = _integer(recent.get("sameTimeCount"), "target.recent.count", path, positive=True)
            generation = _integer(recent_path.get("graphGeneration"), "target.recent.graphGeneration", path, positive=True)
            name, code, verification = recent_path.get("name", ""), recent.get("failureCode", ""), recent.get("verificationId", "")
            valid = (recent_path.get("type") in {"direct", "proxy_group", "node"}
                     and isinstance(name, str) and (not name if recent_path["type"] == "direct" else 0 < len(name) <= 1024)
                     and generation <= (1 << 64)-1
                     and level in {"dns", "dial", "bidirectional", "tls", "http", "application"}
                     and source in {"passive", "active_probe", "application_feedback"}
                     and (source != "passive" or level in {"dns", "dial", "bidirectional"})
                     and (source != "active_probe" or level != "application")
                     and outcome in {"success", "failure", "unknown", "cancelled"}
                     and isinstance(code, str) and (bool(re.fullmatch(r"[a-z][a-z0-9_]{0,255}", code)) if outcome == "failure" else not code)
                     and observed <= snapshot < until <= (1 << 53)-1
                     and count <= min(4096, _integer(target.get("retainedEventCount", 0), "target.retainedEventCount", path))
                     and isinstance(verification, str) and (not verification if level in {"dial", "bidirectional"} else bool(re.fullmatch(r"[A-Za-z0-9:_.-]{1,256}", verification))))
            if not valid:
                raise BridgeContractVerificationError(f"{path} target recent result is not a bounded admitted observation")
        detail = item.get("detail", {})
        if "rawEvent" in detail and "observation" in detail and detail["rawEvent"].get("attemptId") != detail["observation"].get("attemptId"):
            raise BridgeContractVerificationError(f"{path} target raw fact differs from admitted observation")


def _validate_dns_capture(value: Any, path: Path) -> None:
    if not isinstance(value, dict) or set(value) != {"captureId", "ownerEpoch", "artifactSha256", "androidNetworkGeneration", "networkGeneration", "dnsEpoch", "networkContextId", "dnsContextId"}:
        raise BridgeContractVerificationError(f"{path} DNS capture fields missing")
    if not re.fullmatch(r"[0-9a-f]{32}", value["captureId"]) or value["captureId"] == "0"*32 or not re.fullmatch(r"rm1:[0-9a-f]{32}:[1-9][0-9]{0,18}", value["ownerEpoch"]) or FINGERPRINT_PATTERN.fullmatch(value["artifactSha256"]) is None:
        raise BridgeContractVerificationError(f"{path} DNS capture source is not canonical")
    generations = [_integer(value[k], k, path, positive=True) for k in ("androidNetworkGeneration", "networkGeneration", "dnsEpoch")]
    if any(g > (1 << 63)-1 for g in generations):
        raise BridgeContractVerificationError(f"{path} DNS generation out of range")
    network = f"dns-network-v1:{generations[0]}:{generations[1]}"
    if value["networkContextId"] != network or value["dnsContextId"] != f"{network}:dns:{generations[2]}":
        raise BridgeContractVerificationError(f"{path} DNS context was relabeled")


def _validate_dns_buffer(value: Any, path: Path) -> None:
    if not isinstance(value, dict) or value.get("evidenceKind") != "native_dns_and_pre_match_facts_only":
        raise BridgeContractVerificationError(f"{path} DNS loss boundary missing")
    epoch = value.get("bufferEpoch", "")
    if not re.fullmatch(r"[0-9a-f]{32}", epoch) or epoch == "0"*32:
        raise BridgeContractVerificationError(f"{path} invalid DNS buffer epoch")
    n = lambda key: _integer(value.get(key, 0), key, path)
    first, last, retained = n("firstSequence"), n("lastSequence"), n("retained")
    drops = sum(n(k) for k in ("droppedCapacity", "droppedContended", "droppedInvalid", "droppedSequenceExhausted"))
    if not 0 < n("capacity") <= 512 or retained > n("capacity") or n("maxBatchBytes") != 262144 or n("acknowledgedThrough") > n("bufferLastSequence") or drops+n("bufferLastSequence") > n("offered"):
        raise BridgeContractVerificationError(f"{path} DNS buffer counters or capacity invalid")
    if first == 0 or last == 0:
        if first != 0 or last != 0 or retained != 0 or value.get("batchToken") or value.get("pendingBatch"):
            raise BridgeContractVerificationError(f"{path} empty DNS batch hid retained entries")
    elif not first <= last < first+128 or last > n("bufferLastSequence") or n("acknowledgedThrough") >= first or retained < last-first+1 or not value.get("pendingBatch") or value.get("batchToken") != f"{epoch}:{first}:{last}":
        raise BridgeContractVerificationError(f"{path} DNS batch identity invalid")


def _validate_target_verification_request(value: Any, path: Path) -> None:
    def check(ok, reason):
        if not ok: raise BridgeContractVerificationError(f"{path} target verification {reason}")
    check(isinstance(value, dict) and len(value) == 1 and set(value) <= {"context", "begin", "query", "cancel"}, "action missing")
    action = next(iter(value)); body = value[action]
    if action == "context":
        check(isinstance(body, dict) and set(body) == {"profileId"} and bool(body["profileId"]), "context must be read only")
        return
    ticket = body.get("ticket", {}) if action == "begin" else body
    check({"verificationId", "source"} <= set(ticket) <= {"verificationId", "source", "routeSnapshotSha256", "routeSnapshotGeneration"}, "ticket incomplete")
    _validate_dns_capture(ticket.get("source"), path)
    snapshot = ticket.get("routeSnapshotSha256", "")
    generation = _integer(ticket.get("routeSnapshotGeneration", 0), "routeSnapshotGeneration", path)
    empty_snapshot = snapshot == "" and generation == 0
    check(re.fullmatch(r"[A-Za-z0-9._:-]{1,64}", ticket.get("verificationId", "")) and
          (empty_snapshot or FINGERPRINT_PATTERN.fullmatch(snapshot) and 0 < generation <= (1 << 64)-1), "ticket invalid")
    if action == "begin":
        check(set(body) <= {"ticket", "profileId", "target", "candidateTags", "timeoutMs", "deadlineUnixMs", "httpContract", "fixedDestinationIp", "useRulePaths", "scopedCaptureReference", "scopedSelectedCandidateReference", "verificationMode"}, "unexpected authority or credential")
        mode = body.get("verificationMode")
        quic = mode in ("quic_handshake", "http3")
        check("verificationMode" not in body or quic and (("httpContract" in body) == (mode == "http3")), "invalid QUIC verification mode or HTTP contract")
        refs = (body.get("scopedCaptureReference", ""), body.get("scopedSelectedCandidateReference", ""))
        scoped = any(refs)
        if scoped:
            check(not quic and all(isinstance(ref, str) and ref and ref == ref.strip() and len(ref.encode()) <= 256 and not any(ord(c) < 32 for c in ref) for ref in refs) and
                  empty_snapshot and not body.get("candidateTags") and not body.get("useRulePaths") and not body.get("fixedDestinationIp"), "scoped references borrow legacy authority")
        else:
            check(not empty_snapshot, "legacy Begin requires its actual snapshot")
        target = body.get("target", {})
        fixed = body.get("fixedDestinationIp", "")
        check(isinstance(fixed, str) and (not fixed or target.get("kind") == "domain" and len(fixed) <= 45 and re.fullmatch(r"[0-9a-f:.]+", fixed) and (":" in fixed or "." in fixed)), "fixed address syntax invalid")
        check(target.get("kind") in {"domain", "ipv4", "ipv6"} and target.get("protocol") == ("udp" if quic else "tcp") and 0 < int(target.get("port", 0)) <= 65535, "target invalid")
        if quic:
            _validate_target_identity(target, path)
        paths = body.get("candidateTags", [])
        check(isinstance(body.get("useRulePaths", False), bool) and isinstance(paths, list) and (len(paths) == 0 if scoped or body.get("useRulePaths") else 1 <= len(paths) <= 8) and len(set(paths)) == len(paths) and all(isinstance(p,str) and p and len(p.encode()) <= 512 for p in paths), "candidate budget invalid")
        check(100 <= int(body.get("timeoutMs", 0)) <= 15000 and int(body.get("deadlineUnixMs", 0)) > 0, "deadline budget invalid")
        if "httpContract" in body:
            http = body["httpContract"]
            check(set(http) <= {"path", "statusCode", "bodySha256", "bodyLimit"} and http.get("path", "").startswith("/") and not http.get("path", "").startswith("//") and not any(c in http["path"] for c in "?#%") and 200 <= int(http.get("statusCode", 0)) <= 299 and re.fullmatch(r"[0-9a-f]{64}",http.get("bodySha256", "")) and 0 <= int(http.get("bodyLimit",0)) <= 65536, "HTTP contract invalid")


def _validate_target_verification_pair(request: Any, response: Any, path: Path) -> None:
    def check(ok, reason):
        if not ok: raise BridgeContractVerificationError(f"{path} target verification {reason}")
    action = next(iter(request)); body = request[action]
    if action == "context":
        check(response.get("manualScope") == "manual_target_no_app_identity", "manual scope missing")
        check(response.get("profileId") == body["profileId"] and response.get("disposition") in {"ready", "unavailable"} and bool(response.get("context")) == (response.get("disposition") == "ready") and not response.get("ticket") and not response.get("results") and "verificationMode" not in response, "context read invalid")
        if response.get("context"):
            ctx = response["context"]; _validate_dns_capture(ctx.get("source"), path)
            check(ctx.get("profileId") == body["profileId"] and
                  ((ctx.get("routeSnapshotSha256", "") == "" and int(ctx.get("routeSnapshotGeneration",0)) == 0) or
                   FINGERPRINT_PATTERN.fullmatch(ctx.get("routeSnapshotSha256", "")) and int(ctx.get("routeSnapshotGeneration",0)) > 0) and
                  int(ctx.get("validUntilUnixMs",0)) > 0, "context identity invalid")
        return
    ticket = body["ticket"] if action == "begin" else body
    disposition = response.get("disposition")
    check(response.get("ticket") == ticket and disposition in {"running", "completed", "cancelled", "rejected", "not_found", "unknown"}, "ticket or outcome changed")
    before = disposition == "cancelled" and response.get("reasonCode") == "cancelled_before_admission"
    scoped = not ticket.get("routeSnapshotSha256") and int(ticket.get("routeSnapshotGeneration", 0)) == 0
    rejected_before = disposition == "rejected" and int(response.get("startedUnixNs", 0)) == 0 and int(response.get("endedUnixNs", 0)) == 0 and not response.get("results") and not response.get("fixedDestinationIp") and not response.get("comparisonIdentitySha256")
    mode = response.get("verificationMode")
    quic = mode in ("quic_handshake", "http3")
    protocol = response.get("target", {}).get("protocol")
    if "verificationMode" in response:
        check(quic and protocol == "udp" and not scoped and not before and
              not response.get("comparisonIdentitySha256"), "invalid QUIC result authority")
    if protocol == "udp":
        check(quic or rejected_before, "UDP result missing its verification mode")
    expected_scope = "manual_target_observed_native_context" if scoped and not before and not rejected_before and disposition not in {"not_found", "unknown"} else "manual_target_no_app_identity"
    check(response.get("manualScope") == expected_scope or scoped and disposition == "unknown" and response.get("manualScope") == "manual_target_observed_native_context", "manual scope missing")
    if action == "begin" and not before:
        check(response.get("profileId") == body.get("profileId") and response.get("target") == body.get("target") and (scoped or response.get("fixedDestinationIp", "") == body.get("fixedDestinationIp", "")), "origin changed")
        check(mode == body.get("verificationMode") or rejected_before and mode is None, "verification mode changed")
    check(not response.get("nativeCallsPending") or disposition == "running" and response.get("reasonCode") == "cleanup_pending", "cleanup falsely completed")
    check(0 <= int(response.get("dnsExchanges", 0)) <= 4 and len(response.get("results", [])) <= 8, "budget exceeded")
    if action == "begin" and body.get("useRulePaths"):
        selected = response.get("results", [])
        check(len(selected) <= 2 and (not selected or selected[0].get("path") == response.get("originalAdapter") and FINGERPRINT_PATTERN.fullmatch(response.get("planIdentitySha256", ""))), "rule selection invalid")
    if scoped:
        check(len(response.get("results", [])) <= 2 and int(response.get("dnsExchanges", 0)) == 0, "scoped comparison exceeded fixed actor budget")
        if action == "begin" and response.get("comparisonIdentitySha256"):
            check(any(row.get("path") == body.get("scopedSelectedCandidateReference") for row in response.get("results", [])), "scoped selected branch changed")
    transport_layers = (
        {"quic_handshake", "http3"} if mode == "http3"
        else {"quic_handshake"} if quic
        else {"tls", "http"}
    )
    adapter_outcome = "returned_packet_connection" if quic else "returned_connection"
    allowed_outcomes = {adapter_outcome, "verified", "unknown", "failed"}
    paths = set()
    for row in response.get("results", []):
        check(row.get("path") not in paths and isinstance(row.get("path"), str) and bool(row.get("path")) and
              (bool(row.get("actualAdapter")) if scoped else row.get("path") == row.get("actualAdapter")) and row.get("target") == response.get("target"), "path or target relabeled"); paths.add(row.get("path"))
        check(0 <= int(row.get("readBytes",0)) <= 131072 and 0 <= int(row.get("writtenBytes",0)) <= 32768 and 0 <= int(row.get("bodyBytes",0)) <= 65537, "stream budget exceeded")
        layers = row.get("layers", [])
        if scoped and any(l.get("name") == "adapter" and l.get("outcome") == "returned_connection" for l in layers):
            chain = row.get("actualChain", [])
            check(isinstance(chain, list) and 1 <= len(chain) <= 8 and all(isinstance(x, str) and x and len(x.encode()) <= 512 for x in chain) and chain[-1] == row.get("actualAdapter"), "scoped actual chain missing")
        check(1 <= len(layers) <= 4, "layers missing")
        for layer in layers:
            check(layer.get("name") in {"check", "adapter"} | transport_layers and layer.get("outcome") in allowed_outcomes, "unsupported layer")
            check(layer.get("outcome") != "verified" or layer.get("name") in transport_layers, "adapter promoted to success")
            if quic:
                check(layer.get("outcome") != adapter_outcome or layer.get("name") == "adapter" and not layer.get("failure"), "packet adapter outcome is invalid")
                if layer.get("outcome") == "verified":
                    check(row.get("contextValid") is True and not layer.get("failure"), "QUIC proof has no valid context")
        handshake = any(l.get("name") == "quic_handshake" and l.get("outcome") == "verified" for l in layers)
        if handshake:
            alpn = row.get("negotiatedAlpn")
            check(isinstance(alpn, str) and 1 <= len(alpn.encode()) <= 255 and
                  re.fullmatch(r"[0-9a-f]{64}", row.get("certificateSha256", "")), "QUIC handshake proof incomplete")
            if "quicHandshakeMs" in row:
                check(0 <= _integer(row["quicHandshakeMs"], "quicHandshakeMs", path) <= 15000, "QUIC handshake timing invalid")
        else:
            check(not {"negotiatedAlpn", "quicHandshakeMs"}.intersection(row), "QUIC handshake facts without proof")
        http3 = any(l.get("name") == "http3" and l.get("outcome") == "verified" for l in layers)
        if http3:
            check(handshake and row.get("negotiatedAlpn") == "h3" and row.get("bodyComplete") and
                  re.fullmatch(r"[0-9a-f]{64}", row.get("httpContractId", "")) and
                  re.fullmatch(r"[0-9a-f]{64}", row.get("bodySha256", "")) and
                  200 <= int(row.get("httpStatus", 0)) <= 299, "HTTP/3 proof incomplete")
            if action == "begin":
                contract = body["httpContract"]
                check(row.get("httpStatus") == contract["statusCode"] and row.get("bodySha256") == contract["bodySha256"] and
                      int(row.get("bodyBytes", 0)) <= contract.get("bodyLimit", 0), "HTTP/3 proof differs from its contract")
        if mode == "quic_handshake":
            check(not any(row.get(field) for field in ("httpContractId", "httpStatus", "bodyBytes", "bodyComplete", "bodySha256")), "handshake contains HTTP facts")
        tls = any(l.get("name") == "tls" and l.get("outcome") == "verified" for l in layers)
        if tls: check(re.fullmatch(r"[0-9a-f]{64}", row.get("certificateSha256", "")), "TLS identity missing")
        http = any(l.get("name") == "http" and l.get("outcome") == "verified" for l in layers)
        if http: check(tls and row.get("bodyComplete") and re.fullmatch(r"[0-9a-f]{64}",row.get("httpContractId", "")) and re.fullmatch(r"[0-9a-f]{64}",row.get("bodySha256", "")) and 200 <= int(row.get("httpStatus",0)) <= 299, "HTTP proof incomplete")
        if action == "begin": check((scoped or body.get("useRulePaths") or row.get("path") in body["candidateTags"]) and (body.get("httpContract") or not row.get("httpContractId") and all(l.get("name") != "http" for l in layers)), "request authority expanded")


def _validate_dns_request(operation: str, value: Any, path: Path) -> None:
    if operation == "readRuntimeDnsEvidence":
        if not isinstance(value, dict) or len(value) != 1 or not set(value) <= {"firstPage", "pageToken"}:
            raise BridgeContractVerificationError(f"{path} DNS page selector missing")
        if "pageToken" in value:
            _require_nonempty_string(value["pageToken"], path, "dns.pageToken")
        else:
            first = value["firstPage"]
            _require_nonempty_string(first.get("profileId"), path, "dns.profileId")
            if not 0 <= _integer(first.get("pageSize", 0), "dns.pageSize", path) <= 8:
                raise BridgeContractVerificationError(f"{path} DNS page exceeds budget")
        return
    if operation == "recoverRuntimeDns":
        if not isinstance(value, dict) or len(value) != 1 or not set(value) <= {"begin", "query", "cancel"}:
            raise BridgeContractVerificationError(f"{path} DNS recovery action missing")
        action = next(iter(value)); body = value[action]; ticket = body.get("ticket") if action == "begin" else body
        _validate_dns_capture(ticket.get("source"), path)
        _require_nonempty_string(ticket.get("recoveryId"), path, "dns.recoveryId")
        if action == "begin" and (body.get("candidateId") != "configured_default" or not 1 <= _integer(body.get("maxExchanges", 0), "maxExchanges", path) <= 4 or _integer(body.get("queryType", 0), "queryType", path) not in {1, 28}):
            raise BridgeContractVerificationError(f"{path} DNS recovery exceeded configured candidate budget")
        return
    scope = value.get("reportScope", {}); capture = scope.get("currentCaptureSource")
    _validate_dns_capture(capture, path)
    provenance = value.get("provenance", {}); producer = provenance.get("producer", {})
    if capture["ownerEpoch"] != f'{producer.get("opaqueId")}:{producer.get("generation")}' or capture["artifactSha256"] != "sha256:"+provenance.get("tunnelArtifact", {}).get("configSha256", "") or scope.get("profileId") != provenance.get("profileId"):
        raise BridgeContractVerificationError(f"{path} DNS prepared capture differs from reporter")
    buffer = value.get("bufferSnapshot"); _validate_dns_buffer(buffer, path)
    entries = value.get("entries", [])
    first = int(buffer.get("firstSequence", 0)); last = int(buffer.get("lastSequence", 0))
    if not isinstance(entries, list) or len(entries) > 8 or bool(entries) != bool(first):
        raise BridgeContractVerificationError(f"{path} DNS report row budget differs")
    for i, entry in enumerate(entries):
        sequence = _integer(entry.get("sequence"), "dns.sequence", path, positive=True)
        if not first <= sequence <= last or i and sequence != int(entries[i-1]["sequence"])+1:
            raise BridgeContractVerificationError(f"{path} DNS sequence not in exact native batch")
        _validate_dns_capture(entry.get("event", {}).get("source"), path)


def _validate_dns_pair(operation: str, request: Any, response: Any, path: Path) -> None:
    if operation == "recoverRuntimeDns":
        action = next(iter(request)); ticket = request[action]["ticket"] if action == "begin" else request[action]
        if response.get("ticket") != ticket or response.get("disposition") not in {"running", "applied", "not_applied", "rejected", "cancelled", "not_found", "unknown"} or response.get("cacheApplied", False) != (response.get("disposition") == "applied"):
            raise BridgeContractVerificationError(f"{path} DNS recovery changed ticket or outcome semantics")
        return
    _validate_state_version(response.get("sourceStateVersion"), path, "dns.sourceStateVersion")
    if FINGERPRINT_PATTERN.fullmatch(response.get("configurationRevision", "")) is None:
        raise BridgeContractVerificationError(f"{path} missing actual DNS commit revision")
    if operation == "reportRuntimeDnsEvidence":
        for field in ("reportScope", "provenance", "evidenceBatchId", "bufferSnapshot"):
            if response.get(field) != request.get(field):
                raise BridgeContractVerificationError(f"{path} DNS response relabeled {field}")
        receipts = response.get("receipts", []); entries = request.get("entries", [])
        if len(receipts) != len(entries):
            raise BridgeContractVerificationError(f"{path} DNS receipt count differs")
        counts = {key: 0 for key in ("accepted", "duplicate", "ignored", "rejected")}
        for receipt, entry in zip(receipts, entries):
            event = entry["event"]
            if receipt.get("sequence") != entry.get("sequence") or receipt.get("operationId") != event.get("operationId") or receipt.get("stage") != event.get("stage") or receipt.get("disposition") not in counts:
                raise BridgeContractVerificationError(f"{path} DNS receipt changed event identity")
            counts[receipt["disposition"]] += 1
        if any(_integer(response.get(key+"Count", 0), key, path) != count for key, count in counts.items()):
            raise BridgeContractVerificationError(f"{path} DNS disposition counts differ from receipts")
        return
    records = response.get("records", []); buffers = response.get("bufferSnapshots", [])
    offset = _integer(response.get("offset", 0), "offset", path); total = _integer(response.get("totalRetainedRecords", 0), "total", path)
    if len(records) > 8 or len(buffers) > 4 or not 0 <= offset <= offset+len(records) <= total <= 256 or bool(response.get("complete")) != (offset+len(records) == total) or bool(response.get("complete")) == bool(response.get("nextPageToken")) or not response.get("historicalScopeOnly") or response.get("recordLimit") != 256 or int(response.get("retentionMs", 0)) != 300000:
        raise BridgeContractVerificationError(f"{path} DNS page range or historical boundary differs")
    first = request.get("firstPage")
    if first and (offset != 0 or first.get("profileId") != response.get("profileId")):
        raise BridgeContractVerificationError(f"{path} DNS first-page owner changed")
    for record in records:
        scope = record.get("reportScope", {}); event = record.get("event", {})
        if scope.get("profileId") != response.get("profileId") or scope.get("currentCaptureSource") != event.get("source"):
            raise BridgeContractVerificationError(f"{path} DNS retained fact lost original capture")
        _validate_dns_capture(event.get("source"), path)
    for buffer in buffers:
        _validate_dns_buffer(buffer.get("snapshot"), path)


def _validate_runtime_evidence_request(
    operation: str, value: Any, path: Path
) -> None:
    items_field = "samples" if operation == "reportMetricSamples" else "observations"
    if not isinstance(value, dict):
        raise BridgeContractVerificationError(f"{path} execute.{operation} must be an object")
    request_value = value
    if operation == "reportRuntimeObservations" and "receiptOnly" in value:
        if not isinstance(value["receiptOnly"], bool):
            raise BridgeContractVerificationError(f"{path} execute.{operation}.receiptOnly must be boolean")
        request_value = {key: item for key, item in value.items() if key != "receiptOnly"}
    request = _require_exact_object_keys(
        request_value,
        path,
        f"execute.{operation}",
        frozenset(
            (
                "profileId",
                "evidenceBatchId",
                items_field,
                "observationLimit",
                "metricSampleLimit",
                "provenance",
            )
        ),
    )
    profile_id = _require_nonempty_string(
        request["profileId"], path, f"execute.{operation}.profileId"
    )
    batch_id = _require_nonempty_string(
        request["evidenceBatchId"], path, f"execute.{operation}.evidenceBatchId"
    )
    if RUNTIME_EVIDENCE_ID_PATTERN.fullmatch(batch_id) is None:
        raise BridgeContractVerificationError(
            f"{path} execute.{operation}.evidenceBatchId is invalid"
        )
    allowed_kinds = (
        frozenset(
            (
                "RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR",
                "RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE",
                "RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE",
            )
        )
        if operation == "reportMetricSamples"
        else frozenset(("RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR",))
    )
    _validate_runtime_evidence_provenance(
        request["provenance"],
        path,
        f"execute.{operation}.provenance",
        expected_profile_id=profile_id,
        allowed_kinds=allowed_kinds,
    )
    for limit in ("observationLimit", "metricSampleLimit"):
        parsed = _integer(request[limit], f"execute.{operation}.{limit}", path, positive=True)
        if parsed > 200:
            raise BridgeContractVerificationError(
                f"{path} execute.{operation}.{limit} exceeds 200"
            )
    items = request[items_field]
    if not isinstance(items, list) or not items:
        raise BridgeContractVerificationError(
            f"{path} execute.{operation}.{items_field} must be a non-empty list"
        )
    seen_ids: set[str] = set()
    for index, item in enumerate(items):
        field = f"execute.{operation}.{items_field}[{index}]"
        if not isinstance(item, dict):
            raise BridgeContractVerificationError(f"{path} {field} must be an object")
        if "provenance" in item:
            raise BridgeContractVerificationError(
                f"{path} {field}.provenance must be absent on ingestion"
            )
        item_id = _require_nonempty_string(item.get("id"), path, f"{field}.id")
        if RUNTIME_EVIDENCE_ID_PATTERN.fullmatch(item_id) is None:
            raise BridgeContractVerificationError(f"{path} {field}.id is invalid")
        if item_id in seen_ids:
            raise BridgeContractVerificationError(
                f"{path} execute.{operation} repeats evidence item ID {item_id}"
            )
        seen_ids.add(item_id)
        if item.get("profileId") != profile_id:
            raise BridgeContractVerificationError(
                f"{path} {field}.profileId does not match its batch"
            )
        if operation == "reportMetricSamples":
            context_id = item.get("networkContextId")
            generation = item.get("routePlanGeneration")
            source = item.get("attemptSource")
            if context_id is not None:
                _require_nonempty_string(context_id, path, f"{field}.networkContextId")
            if generation is not None:
                _integer(generation, f"{field}.routePlanGeneration", path, positive=True)
            if source is not None and source not in {
                "FLOW_ATTEMPT_SOURCE_PASSIVE",
                "FLOW_ATTEMPT_SOURCE_WARM_PROBE",
                "FLOW_ATTEMPT_SOURCE_REACTIVE_PROBE",
                "FLOW_ATTEMPT_SOURCE_HALF_OPEN",
            }:
                raise BridgeContractVerificationError(
                    f"{path} {field}.attemptSource is unsupported"
                )


def _validate_runtime_evidence_owner(
    value: Any,
    path: Path,
    field: str,
) -> dict[str, Any]:
    owner = _require_exact_object_keys(
        value,
        path,
        field,
        frozenset(("profileId", "tunnelSession", "tunnelArtifact")),
    )
    profile_id = _require_nonempty_string(
        owner["profileId"],
        path,
        f"{field}.profileId",
    )
    if len(profile_id.encode("utf-8")) > 256 or any(
        ord(character) < 0x20 or 0x7F <= ord(character) <= 0x9F
        for character in profile_id
    ):
        raise BridgeContractVerificationError(
            f"{path} {field}.profileId is invalid"
        )
    session = _require_exact_object_keys(
        owner["tunnelSession"],
        path,
        f"{field}.tunnelSession",
        frozenset(("ref", "revision", "updatedUnixMs")),
    )
    ref = _require_exact_object_keys(
        session["ref"],
        path,
        f"{field}.tunnelSession.ref",
        frozenset(("opaqueId", "generation")),
    )
    opaque_session = ref["opaqueId"]
    if (
        not isinstance(opaque_session, str)
        or RUNTIME_EVIDENCE_SESSION_PATTERN.fullmatch(opaque_session) is None
        or set(opaque_session) == {"0"}
    ):
        raise BridgeContractVerificationError(
            f"{path} {field}.tunnelSession.ref.opaqueId is invalid"
        )
    _integer(
        ref["generation"],
        f"{field}.tunnelSession.ref.generation",
        path,
        positive=True,
    )
    _integer(
        session["revision"],
        f"{field}.tunnelSession.revision",
        path,
        positive=True,
    )
    _integer(
        session["updatedUnixMs"],
        f"{field}.tunnelSession.updatedUnixMs",
        path,
        positive=True,
    )
    artifact = _validate_tunnel_artifact_identity(
        owner["tunnelArtifact"],
        path,
        f"{field}.tunnelArtifact",
    )
    if "smartRouting" not in artifact:
        raise BridgeContractVerificationError(
            f"{path} {field}.tunnelArtifact.smartRouting must be present"
        )
    return owner


def _validate_list_runtime_observations_request(
    value: Any,
    path: Path,
) -> dict[str, Any]:
    if not isinstance(value, dict):
        raise BridgeContractVerificationError(
            f"{path} execute.listRuntimeObservations must be an object"
        )
    selectors = [selector for selector in ("start", "pageToken") if selector in value]
    if len(selectors) != 1 or len(value) != 1:
        raise BridgeContractVerificationError(
            f"{path} execute.listRuntimeObservations must select exactly one page cursor"
        )
    if selectors[0] == "pageToken":
        token = value["pageToken"]
        if (
            not isinstance(token, str)
            or RUNTIME_OBSERVATION_PAGE_TOKEN_PATTERN.fullmatch(token) is None
        ):
            raise BridgeContractVerificationError(
                f"{path} execute.listRuntimeObservations.pageToken is invalid"
            )
        return {"selector": "pageToken", "pageToken": token}

    start = value["start"]
    if not isinstance(start, dict) or set(start) - {
        "owner",
        "pageSize",
        "minimumStateVersion",
    } or "owner" not in start or "pageSize" not in start:
        raise BridgeContractVerificationError(
            f"{path} execute.listRuntimeObservations.start is malformed"
        )
    owner = _validate_runtime_evidence_owner(
        start["owner"],
        path,
        "execute.listRuntimeObservations.start.owner",
    )
    page_size = _integer(
        start["pageSize"],
        "execute.listRuntimeObservations.start.pageSize",
        path,
    )
    if page_size < 0 or page_size > MAX_RUNTIME_OBSERVATION_PAGE_SIZE:
        raise BridgeContractVerificationError(
            f"{path} execute.listRuntimeObservations.start.pageSize exceeds "
            f"{MAX_RUNTIME_OBSERVATION_PAGE_SIZE}"
        )
    minimum = None
    if "minimumStateVersion" in start:
        minimum = _validate_state_version(
            start["minimumStateVersion"],
            path,
            "execute.listRuntimeObservations.start.minimumStateVersion",
        )
    return {
        "selector": "start",
        "owner": owner,
        "pageSize": page_size or MAX_RUNTIME_OBSERVATION_PAGE_SIZE,
        "minimumStateVersion": minimum,
    }


def _validate_runtime_observation_projection(
    value: Any,
    path: Path,
    field: str,
    owner: dict[str, Any],
) -> str:
    allowed = {
        "id",
        "profileId",
        "state",
        "host",
        "destination",
        "rule",
        "outbound",
        "outboundType",
        "chain",
        "uploadBytes",
        "downloadBytes",
        "createdUnixSeconds",
        "observedUnixSeconds",
        "closedUnixSeconds",
        "suspect",
        "reason",
        "provenance",
        "routeSource",
        "routeDecision",
    }
    if not isinstance(value, dict) or set(value) - allowed:
        raise BridgeContractVerificationError(f"{path} {field} is malformed")
    if value.get("routeSource", "RUNTIME_ROUTE_SOURCE_UNSPECIFIED") not in (
        "RUNTIME_ROUTE_SOURCE_UNSPECIFIED",
        "RUNTIME_ROUTE_SOURCE_YAML",
        "RUNTIME_ROUTE_SOURCE_NETPILOT",
    ):
        raise BridgeContractVerificationError(f"{path} {field}.routeSource is invalid")
    if "routeDecision" in value:
        decision = value["routeDecision"]
        if not isinstance(decision, dict) or set(decision) - {"originalAdapter", "originalLeaf", "reason", "grantSha256"}:
            raise BridgeContractVerificationError(f"{path} {field}.routeDecision is malformed")
        _require_nonempty_string(decision.get("originalAdapter"), path, f"{field}.routeDecision.originalAdapter")
        if "originalLeaf" in decision:
            _require_nonempty_string(decision["originalLeaf"], path, f"{field}.routeDecision.originalLeaf")
        if value.get("routeSource") not in ("RUNTIME_ROUTE_SOURCE_YAML", "RUNTIME_ROUTE_SOURCE_NETPILOT"):
            raise BridgeContractVerificationError(f"{path} {field}.routeDecision requires an observed source")
        if value["routeSource"] != "RUNTIME_ROUTE_SOURCE_NETPILOT" and set(decision) & {"reason", "grantSha256"}:
            raise BridgeContractVerificationError(f"{path} {field}.routeDecision presents a change on an original route")
        if "reason" in decision and decision["reason"] not in (
            "RUNTIME_ROUTE_CHANGE_REASON_UNSPECIFIED", "RUNTIME_ROUTE_CHANGE_REASON_FALLBACK",
            "RUNTIME_ROUTE_CHANGE_REASON_TRANSFER_COMPARISON", "RUNTIME_ROUTE_CHANGE_REASON_TRIAL",
        ):
            raise BridgeContractVerificationError(f"{path} {field}.routeDecision.reason is invalid")
        if "grantSha256" in decision and (not isinstance(decision["grantSha256"], str) or
            not FINGERPRINT_PATTERN.fullmatch(decision["grantSha256"])):
            raise BridgeContractVerificationError(f"{path} {field}.routeDecision.grantSha256 is invalid")
    observation_id = _require_nonempty_string(
        value.get("id"),
        path,
        f"{field}.id",
    )
    if RUNTIME_EVIDENCE_ID_PATTERN.fullmatch(observation_id) is None:
        raise BridgeContractVerificationError(f"{path} {field}.id is invalid")
    if value.get("profileId") != owner["profileId"]:
        raise BridgeContractVerificationError(
            f"{path} {field}.profileId does not match its page owner"
        )
    provenance = _validate_runtime_evidence_provenance(
        value.get("provenance"),
        path,
        f"{field}.provenance",
        expected_profile_id=owner["profileId"],
        allowed_kinds=RUNTIME_EVIDENCE_PRODUCER_KINDS,
    )
    provenance_owner = {
        "profileId": provenance["profileId"],
        "tunnelSession": provenance["tunnelSession"],
        "tunnelArtifact": provenance["tunnelArtifact"],
    }
    if provenance_owner != owner:
        raise BridgeContractVerificationError(
            f"{path} {field}.provenance does not match its exact page owner"
        )
    for numeric in (
        "uploadBytes",
        "downloadBytes",
        "createdUnixSeconds",
        "observedUnixSeconds",
        "closedUnixSeconds",
    ):
        if numeric in value and _integer(
            value[numeric],
            f"{field}.{numeric}",
            path,
        ) < 0:
            raise BridgeContractVerificationError(
                f"{path} {field}.{numeric} must be non-negative"
            )
    if "suspect" in value and not isinstance(value["suspect"], bool):
        raise BridgeContractVerificationError(
            f"{path} {field}.suspect must be boolean"
        )
    if "chain" in value and (
        not isinstance(value["chain"], list)
        or any(not isinstance(item, str) for item in value["chain"])
    ):
        raise BridgeContractVerificationError(
            f"{path} {field}.chain must be a string list"
        )
    return json.dumps(
        (provenance, observation_id),
        sort_keys=True,
        separators=(",", ":"),
    )


def _validate_list_runtime_observations_response(
    value: Any,
    path: Path,
) -> dict[str, Any]:
    required = {
        "owner",
        "observations",
        "sourceTotal",
        "matchedTotal",
        "stateVersion",
        "snapshotId",
        "snapshotUnixMs",
        "sourceRetentionSaturated",
    }
    allowed = required | {"nextPageToken"}
    if (
        not isinstance(value, dict)
        or not required.issubset(value)
        or set(value) - allowed
    ):
        raise BridgeContractVerificationError(
            f"{path} execute.listRuntimeObservations response is incomplete"
        )
    owner = _validate_runtime_evidence_owner(
        value["owner"],
        path,
        "execute.listRuntimeObservations.owner",
    )
    state_version = _validate_state_version(
        value["stateVersion"],
        path,
        "execute.listRuntimeObservations.stateVersion",
    )
    source_version = owner["tunnelArtifact"]["sourceStateVersion"]
    if (
        source_version["lineage"] != state_version["lineage"]
        or _integer(
            source_version["generation"],
            "execute.listRuntimeObservations.owner.tunnelArtifact."
            "sourceStateVersion.generation",
            path,
            positive=True,
        )
        > _integer(
            state_version["generation"],
            "execute.listRuntimeObservations.stateVersion.generation",
            path,
            positive=True,
        )
    ):
        raise BridgeContractVerificationError(
            f"{path} execute.listRuntimeObservations owner is outside its Core snapshot"
        )
    source_total = _integer(
        value["sourceTotal"],
        "execute.listRuntimeObservations.sourceTotal",
        path,
    )
    matched_total = _integer(
        value["matchedTotal"],
        "execute.listRuntimeObservations.matchedTotal",
        path,
    )
    observations = value["observations"]
    if (
        source_total < 0
        or matched_total < 0
        or matched_total > source_total
        or not isinstance(observations, list)
        or len(observations) > matched_total
    ):
        raise BridgeContractVerificationError(
            f"{path} execute.listRuntimeObservations totals are inconsistent"
        )
    identities = [
        _validate_runtime_observation_projection(
            observation,
            path,
            f"execute.listRuntimeObservations.observations[{index}]",
            owner,
        )
        for index, observation in enumerate(observations)
    ]
    order_keys = [
        (
            -_integer(
                observation.get("observedUnixSeconds", 0),
                f"execute.listRuntimeObservations.observations[{index}].observedUnixSeconds",
                path,
            ),
            -_integer(
                observation.get("createdUnixSeconds", 0),
                f"execute.listRuntimeObservations.observations[{index}].createdUnixSeconds",
                path,
            ),
            observation["id"],
            observation["provenance"]["producer"]["opaqueId"],
            _integer(
                observation["provenance"]["producer"]["generation"],
                f"execute.listRuntimeObservations.observations[{index}].provenance.producer.generation",
                path,
                positive=True,
            ),
            observation["provenance"]["producer"]["kind"],
        )
        for index, observation in enumerate(observations)
    ]
    if len(set(identities)) != len(identities):
        raise BridgeContractVerificationError(
            f"{path} execute.listRuntimeObservations repeats an observation identity"
        )
    if order_keys != sorted(order_keys):
        raise BridgeContractVerificationError(
            f"{path} execute.listRuntimeObservations observations are not canonically ordered"
        )
    next_token = value.get("nextPageToken")
    if next_token is not None and (
        not isinstance(next_token, str)
        or RUNTIME_OBSERVATION_PAGE_TOKEN_PATTERN.fullmatch(next_token) is None
        or not observations
        or matched_total <= len(observations)
    ):
        raise BridgeContractVerificationError(
            f"{path} execute.listRuntimeObservations.nextPageToken is invalid"
        )
    snapshot_id = value["snapshotId"]
    if (
        not isinstance(snapshot_id, str)
        or RUNTIME_OBSERVATION_SNAPSHOT_ID_PATTERN.fullmatch(snapshot_id) is None
    ):
        raise BridgeContractVerificationError(
            f"{path} execute.listRuntimeObservations.snapshotId is invalid"
        )
    _integer(
        value["snapshotUnixMs"],
        "execute.listRuntimeObservations.snapshotUnixMs",
        path,
        positive=True,
    )
    if not isinstance(value["sourceRetentionSaturated"], bool):
        raise BridgeContractVerificationError(
            f"{path} execute.listRuntimeObservations.sourceRetentionSaturated "
            "must be boolean"
        )
    return {
        "owner": owner,
        "sourceTotal": source_total,
        "matchedTotal": matched_total,
        "stateVersion": state_version,
        "snapshotId": snapshot_id,
        "snapshotUnixMs": value["snapshotUnixMs"],
        "sourceRetentionSaturated": value["sourceRetentionSaturated"],
        "nextPageToken": next_token,
        "identities": identities,
        "orderKeys": order_keys,
        "observationCount": len(observations),
        "itemCount": len(observations),
        "drainTotal": matched_total,
    }


def _validate_list_runtime_observations_pair(
    request: Any,
    response: Any,
    request_path: Path,
    response_path: Path,
) -> None:
    validated_request = _validate_list_runtime_observations_request(
        request,
        request_path,
    )
    validated_response = _validate_list_runtime_observations_response(
        response,
        response_path,
    )
    if validated_request["selector"] != "start":
        return
    if validated_response["owner"] != validated_request["owner"]:
        raise BridgeContractVerificationError(
            f"{response_path} execute.listRuntimeObservations changed its exact owner"
        )
    if (
        validated_response["observationCount"]
        > validated_request["pageSize"]
    ):
        raise BridgeContractVerificationError(
            f"{response_path} execute.listRuntimeObservations exceeded pageSize"
        )
    minimum = validated_request["minimumStateVersion"]
    state_version = validated_response["stateVersion"]
    if minimum is not None and (
        minimum["lineage"] != state_version["lineage"]
        or _integer(
            minimum["generation"],
            "execute.listRuntimeObservations.start.minimumStateVersion.generation",
            request_path,
            positive=True,
        )
        > _integer(
            state_version["generation"],
            "execute.listRuntimeObservations.stateVersion.generation",
            response_path,
            positive=True,
        )
    ):
        raise BridgeContractVerificationError(
            f"{response_path} execute.listRuntimeObservations snapshot does not "
            "cover its minimum StateVersion"
        )


def _validate_exact_owner_runtime_page_request(
    value: Any,
    path: Path,
    *,
    operation: str,
    token_pattern: re.Pattern[str],
    max_page_size: int,
) -> dict[str, Any]:
    field = f"execute.{operation}"
    if not isinstance(value, dict):
        raise BridgeContractVerificationError(f"{path} {field} must be an object")
    selectors = [selector for selector in ("start", "pageToken") if selector in value]
    if len(selectors) != 1 or len(value) != 1:
        raise BridgeContractVerificationError(
            f"{path} {field} must select exactly one page cursor"
        )
    if selectors[0] == "pageToken":
        token = value["pageToken"]
        if not isinstance(token, str) or token_pattern.fullmatch(token) is None:
            raise BridgeContractVerificationError(f"{path} {field}.pageToken is invalid")
        return {"selector": "pageToken", "pageToken": token}
    start = value["start"]
    if (
        not isinstance(start, dict)
        or set(start) - {"owner", "pageSize", "minimumStateVersion"}
        or "owner" not in start
        or "pageSize" not in start
    ):
        raise BridgeContractVerificationError(f"{path} {field}.start is malformed")
    owner = _validate_runtime_evidence_owner(
        start["owner"],
        path,
        f"{field}.start.owner",
    )
    page_size = _integer(start["pageSize"], f"{field}.start.pageSize", path)
    if page_size < 0 or page_size > max_page_size:
        raise BridgeContractVerificationError(
            f"{path} {field}.start.pageSize exceeds {max_page_size}"
        )
    minimum = None
    if "minimumStateVersion" in start:
        minimum = _validate_state_version(
            start["minimumStateVersion"],
            path,
            f"{field}.start.minimumStateVersion",
        )
    return {
        "selector": "start",
        "owner": owner,
        "pageSize": page_size or max_page_size,
        "minimumStateVersion": minimum,
    }


def _validate_runtime_profile_id(value: Any, path: Path, field: str) -> str:
    profile_id = _require_nonempty_string(value, path, field)
    if (
        profile_id != profile_id.strip()
        or len(profile_id.encode("utf-8")) > 256
        or any(ord(character) < 0x20 or 0x7F <= ord(character) <= 0x9F for character in profile_id)
    ):
        raise BridgeContractVerificationError(f"{path} {field} is invalid")
    return profile_id


def _validate_list_runtime_metric_samples_request(
    value: Any,
    path: Path,
) -> dict[str, Any]:
    return _validate_exact_owner_runtime_page_request(
        value,
        path,
        operation="listRuntimeMetricSamples",
        token_pattern=RUNTIME_METRIC_SAMPLE_PAGE_TOKEN_PATTERN,
        max_page_size=MAX_RUNTIME_METRIC_SAMPLE_PAGE_SIZE,
    )


def _validate_runtime_change_page_request(
    value: Any,
    path: Path,
) -> dict[str, Any]:
    field = "execute.listRuntimeChanges"
    if not isinstance(value, dict):
        raise BridgeContractVerificationError(f"{path} {field} must be an object")
    selectors = [selector for selector in ("start", "pageToken") if selector in value]
    if len(selectors) != 1 or len(value) != 1:
        raise BridgeContractVerificationError(
            f"{path} {field} must select exactly one page cursor"
        )
    if selectors[0] == "pageToken":
        token = value["pageToken"]
        if (
            not isinstance(token, str)
            or RUNTIME_CHANGE_PAGE_TOKEN_PATTERN.fullmatch(token) is None
        ):
            raise BridgeContractVerificationError(f"{path} {field}.pageToken is invalid")
        return {"selector": "pageToken", "pageToken": token}
    start = value["start"]
    if (
        not isinstance(start, dict)
        or set(start) - {"profileId", "pageSize", "minimumStateVersion"}
        or "profileId" not in start
        or "pageSize" not in start
    ):
        raise BridgeContractVerificationError(f"{path} {field}.start is malformed")
    profile_id = _validate_runtime_profile_id(
        start["profileId"],
        path,
        f"{field}.start.profileId",
    )
    page_size = _integer(start["pageSize"], f"{field}.start.pageSize", path)
    if page_size < 0 or page_size > MAX_RUNTIME_CHANGE_PAGE_SIZE:
        raise BridgeContractVerificationError(
            f"{path} {field}.start.pageSize exceeds {MAX_RUNTIME_CHANGE_PAGE_SIZE}"
        )
    minimum = None
    if "minimumStateVersion" in start:
        minimum = _validate_state_version(
            start["minimumStateVersion"],
            path,
            f"{field}.start.minimumStateVersion",
        )
    return {
        "selector": "start",
        "profileId": profile_id,
        "pageSize": page_size or MAX_RUNTIME_CHANGE_PAGE_SIZE,
        "minimumStateVersion": minimum,
    }


def _validate_runtime_metric_sample_projection(
    value: Any,
    path: Path,
    field: str,
    owner: dict[str, Any],
) -> tuple[str, tuple[Any, ...]]:
    allowed = {
        "id",
        "profileId",
        "matchKind",
        "matchValue",
        "path",
        "success",
        "latencyMs",
        "throughputBps",
        "transferBytes",
        "failureReason",
        "recordedUnixSeconds",
        "provenance",
    }
    if not isinstance(value, dict) or set(value) - allowed:
        raise BridgeContractVerificationError(f"{path} {field} is malformed")
    sample_id = _require_nonempty_string(value.get("id"), path, f"{field}.id")
    if RUNTIME_EVIDENCE_ID_PATTERN.fullmatch(sample_id) is None:
        raise BridgeContractVerificationError(f"{path} {field}.id is invalid")
    if value.get("profileId") != owner["profileId"]:
        raise BridgeContractVerificationError(
            f"{path} {field}.profileId does not match its page owner"
        )
    provenance = _validate_runtime_evidence_provenance(
        value.get("provenance"),
        path,
        f"{field}.provenance",
        expected_profile_id=owner["profileId"],
        allowed_kinds=frozenset(
            (
                "RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR",
                "RUNTIME_EVIDENCE_PRODUCER_KIND_AUTOMATIC_PROBE",
                "RUNTIME_EVIDENCE_PRODUCER_KIND_MANUAL_PROBE",
            )
        ),
    )
    provenance_owner = {
        "profileId": provenance["profileId"],
        "tunnelSession": provenance["tunnelSession"],
        "tunnelArtifact": provenance["tunnelArtifact"],
    }
    if provenance_owner != owner:
        raise BridgeContractVerificationError(
            f"{path} {field}.provenance does not match its exact page owner"
        )
    _validate_path_ref(value.get("path"), path, f"{field}.path")
    if not isinstance(value.get("success"), bool):
        raise BridgeContractVerificationError(f"{path} {field}.success must be boolean")
    for numeric in (
        "latencyMs",
        "throughputBps",
        "transferBytes",
        "recordedUnixSeconds",
    ):
        if numeric in value and _integer(value[numeric], f"{field}.{numeric}", path) < 0:
            raise BridgeContractVerificationError(
                f"{path} {field}.{numeric} must be non-negative"
            )
    producer = provenance["producer"]
    identity = json.dumps(
        (producer, sample_id),
        sort_keys=True,
        separators=(",", ":"),
    )
    order_key = (
        -_integer(
            value.get("recordedUnixSeconds", 0),
            f"{field}.recordedUnixSeconds",
            path,
        ),
        sample_id,
        producer["opaqueId"],
        _integer(producer["generation"], f"{field}.provenance.producer.generation", path, positive=True),
        producer["kind"],
    )
    return identity, order_key


def _validate_runtime_change_text(
    value: Any,
    path: Path,
    field: str,
) -> str:
    text = _require_nonempty_string(value, path, field)
    if text != text.strip() or any(
        ord(character) < 0x20 or 0x7F <= ord(character) <= 0x9F
        for character in text
    ):
        raise BridgeContractVerificationError(f"{path} {field} is non-canonical")
    return text


def _validate_runtime_policy_rollback_projection(
    value: Any,
    path: Path,
    field: str,
    profile_id: str,
) -> None:
    required = {"profileId", "enabled", "candidatePaths", "strategy"}
    allowed = required | {
        "logLevel",
        "cacheTtlSeconds",
        "suspectThreshold",
        "probeTimeoutMs",
        "probeExpected",
        "bandwidthBytes",
    }
    if (
        not isinstance(value, dict)
        or not required.issubset(value)
        or set(value) - allowed
        or value["profileId"] != profile_id
        or not isinstance(value["enabled"], bool)
    ):
        raise BridgeContractVerificationError(
            f"{path} {field} is malformed or belongs to another profile"
        )
    candidates = value["candidatePaths"]
    if not isinstance(candidates, list) or not candidates:
        raise BridgeContractVerificationError(
            f"{path} {field}.candidatePaths must be non-empty"
        )
    for index, candidate in enumerate(candidates):
        _validate_path_ref(candidate, path, f"{field}.candidatePaths[{index}]")
    if value["strategy"] not in RUNTIME_STRATEGIES:
        raise BridgeContractVerificationError(
            f"{path} {field}.strategy is unsupported"
        )
    if "logLevel" in value and value["logLevel"] not in RUNTIME_LOG_LEVELS:
        raise BridgeContractVerificationError(
            f"{path} {field}.logLevel is unsupported"
        )
    for numeric in (
        "cacheTtlSeconds",
        "suspectThreshold",
        "probeTimeoutMs",
        "bandwidthBytes",
    ):
        if numeric in value and _integer(value[numeric], f"{field}.{numeric}", path) < 0:
            raise BridgeContractVerificationError(
                f"{path} {field}.{numeric} must be non-negative"
            )
    if "probeExpected" in value and not isinstance(value["probeExpected"], str):
        raise BridgeContractVerificationError(
            f"{path} {field}.probeExpected must be a string"
        )


def _validate_rule_overlay_rollback_projection(
    value: Any,
    path: Path,
    field: str,
    profile_id: str,
) -> None:
    required = {"id", "profileId", "enabled", "kind", "value", "strategy"}
    allowed = required | {
        "name",
        "candidatePaths",
        "cacheTtlSeconds",
        "fixedPath",
        "createdUnixSeconds",
        "updatedUnixSeconds",
    }
    if (
        not isinstance(value, dict)
        or not required.issubset(value)
        or set(value) - allowed
        or value["profileId"] != profile_id
        or not isinstance(value["enabled"], bool)
    ):
        raise BridgeContractVerificationError(
            f"{path} {field} is malformed or belongs to another profile"
        )
    overlay_id = _validate_runtime_change_text(value["id"], path, f"{field}.id")
    if RUNTIME_EVIDENCE_ID_PATTERN.fullmatch(overlay_id) is None:
        raise BridgeContractVerificationError(f"{path} {field}.id is invalid")
    _validate_runtime_change_text(value["kind"], path, f"{field}.kind")
    _validate_runtime_change_text(value["value"], path, f"{field}.value")
    if value["strategy"] not in RUNTIME_STRATEGIES:
        raise BridgeContractVerificationError(
            f"{path} {field}.strategy is unsupported"
        )
    if "name" in value and not isinstance(value["name"], str):
        raise BridgeContractVerificationError(f"{path} {field}.name must be a string")
    candidates = value.get("candidatePaths", [])
    if not isinstance(candidates, list):
        raise BridgeContractVerificationError(
            f"{path} {field}.candidatePaths must be a list"
        )
    for index, candidate in enumerate(candidates):
        _validate_path_ref(candidate, path, f"{field}.candidatePaths[{index}]")
    if "fixedPath" in value:
        _validate_path_ref(value["fixedPath"], path, f"{field}.fixedPath")
    for numeric in (
        "cacheTtlSeconds",
        "createdUnixSeconds",
        "updatedUnixSeconds",
    ):
        if numeric in value and _integer(value[numeric], f"{field}.{numeric}", path) < 0:
            raise BridgeContractVerificationError(
                f"{path} {field}.{numeric} must be non-negative"
            )


def _validate_decision_cache_rollback_projection(
    value: Any,
    path: Path,
    field: str,
    profile_id: str,
) -> None:
    required = {
        "id",
        "profileId",
        "matchKind",
        "matchValue",
        "selectedPath",
        "strategy",
    }
    allowed = required | {
        "reason",
        "confidence",
        "latencyMs",
        "throughputBps",
        "successRate",
        "source",
        "sampleCount",
        "lastSampleUnixSeconds",
        "createdUnixSeconds",
        "updatedUnixSeconds",
        "expiresUnixSeconds",
    }
    if (
        not isinstance(value, dict)
        or not required.issubset(value)
        or set(value) - allowed
        or value["profileId"] != profile_id
    ):
        raise BridgeContractVerificationError(
            f"{path} {field} is malformed or belongs to another profile"
        )
    cache_id = _validate_runtime_change_text(value["id"], path, f"{field}.id")
    if RUNTIME_EVIDENCE_ID_PATTERN.fullmatch(cache_id) is None:
        raise BridgeContractVerificationError(f"{path} {field}.id is invalid")
    _validate_runtime_change_text(
        value["matchKind"],
        path,
        f"{field}.matchKind",
    )
    _validate_runtime_change_text(
        value["matchValue"],
        path,
        f"{field}.matchValue",
    )
    _validate_path_ref(value["selectedPath"], path, f"{field}.selectedPath")
    if value["strategy"] not in RUNTIME_STRATEGIES:
        raise BridgeContractVerificationError(
            f"{path} {field}.strategy is unsupported"
        )
    for text in ("reason", "source"):
        if text in value and not isinstance(value[text], str):
            raise BridgeContractVerificationError(
                f"{path} {field}.{text} must be a string"
            )
    for ratio in ("confidence", "successRate"):
        if ratio in value:
            parsed = value[ratio]
            if (
                isinstance(parsed, bool)
                or not isinstance(parsed, (int, float))
                or not math.isfinite(parsed)
                or parsed < 0
                or parsed > 1
            ):
                raise BridgeContractVerificationError(
                    f"{path} {field}.{ratio} must be within 0..1"
                )
    for numeric in (
        "latencyMs",
        "throughputBps",
        "sampleCount",
        "lastSampleUnixSeconds",
        "createdUnixSeconds",
        "updatedUnixSeconds",
        "expiresUnixSeconds",
    ):
        if numeric in value and _integer(value[numeric], f"{field}.{numeric}", path) < 0:
            raise BridgeContractVerificationError(
                f"{path} {field}.{numeric} must be non-negative"
            )


def _validate_runtime_change_projection(
    value: Any,
    path: Path,
    field: str,
    profile_id: str,
) -> tuple[str, tuple[Any, ...]]:
    allowed = {
        "id",
        "profileId",
        "kind",
        "action",
        "targetId",
        "matchKind",
        "matchValue",
        "selectedPath",
        "summary",
        "rollbackAction",
        "previousRuntimePolicy",
        "previousRuleOverlay",
        "previousDecisionCache",
        "previousMetricSamples",
        "createdUnixSeconds",
    }
    if not isinstance(value, dict) or set(value) - allowed:
        raise BridgeContractVerificationError(f"{path} {field} is malformed")
    change_id = _validate_runtime_change_text(value.get("id"), path, f"{field}.id")
    if RUNTIME_CHANGE_ID_PATTERN.fullmatch(change_id) is None:
        raise BridgeContractVerificationError(f"{path} {field}.id is invalid")
    if value.get("profileId") != profile_id:
        raise BridgeContractVerificationError(
            f"{path} {field}.profileId does not match its page profile"
        )
    _validate_runtime_change_text(value.get("kind"), path, f"{field}.kind")
    _validate_runtime_change_text(value.get("action"), path, f"{field}.action")
    created = _integer(
        value.get("createdUnixSeconds", 0),
        f"{field}.createdUnixSeconds",
        path,
    )
    if created < 0:
        raise BridgeContractVerificationError(
            f"{path} {field}.createdUnixSeconds must be non-negative"
        )
    if "previousRuntimePolicy" in value:
        _validate_runtime_policy_rollback_projection(
            value["previousRuntimePolicy"],
            path,
            f"{field}.previousRuntimePolicy",
            profile_id,
        )
    if "previousRuleOverlay" in value:
        _validate_rule_overlay_rollback_projection(
            value["previousRuleOverlay"],
            path,
            f"{field}.previousRuleOverlay",
            profile_id,
        )
    if "previousDecisionCache" in value:
        _validate_decision_cache_rollback_projection(
            value["previousDecisionCache"],
            path,
            f"{field}.previousDecisionCache",
            profile_id,
        )
    previous_samples = value.get("previousMetricSamples", [])
    if not isinstance(previous_samples, list):
        raise BridgeContractVerificationError(
            f"{path} {field}.previousMetricSamples must be a list"
        )
    seen_samples: set[str] = set()
    for index, sample in enumerate(previous_samples):
        sample_field = f"{field}.previousMetricSamples[{index}]"
        if not isinstance(sample, dict):
            raise BridgeContractVerificationError(
                f"{path} {sample_field} must be an object"
            )
        provenance = sample.get("provenance")
        if not isinstance(provenance, dict):
            raise BridgeContractVerificationError(
                f"{path} {sample_field}.provenance must be an object"
            )
        owner = {
            "profileId": profile_id,
            "tunnelSession": provenance.get("tunnelSession"),
            "tunnelArtifact": provenance.get("tunnelArtifact"),
        }
        identity, _ = _validate_runtime_metric_sample_projection(
            sample,
            path,
            sample_field,
            owner,
        )
        if identity in seen_samples:
            raise BridgeContractVerificationError(
                f"{path} {sample_field} duplicates a rollback metric sample"
            )
        seen_samples.add(identity)
    return change_id, (-created, change_id)


def _validate_exact_owner_runtime_page_response(
    value: Any,
    path: Path,
    *,
    operation: str,
    items_field: str,
    token_pattern: re.Pattern[str],
    snapshot_pattern: re.Pattern[str],
    item_validator: Any,
) -> dict[str, Any]:
    field = f"execute.{operation}"
    required = {
        "owner",
        items_field,
        "sourceTotal",
        "matchedTotal",
        "stateVersion",
        "snapshotId",
        "snapshotUnixMs",
        "sourceRetentionSaturated",
    }
    allowed = required | {"nextPageToken"}
    if not isinstance(value, dict) or not required.issubset(value) or set(value) - allowed:
        raise BridgeContractVerificationError(f"{path} {field} response is incomplete")
    owner = _validate_runtime_evidence_owner(value["owner"], path, f"{field}.owner")
    state_version = _validate_state_version(value["stateVersion"], path, f"{field}.stateVersion")
    source_version = owner["tunnelArtifact"]["sourceStateVersion"]
    if (
        source_version["lineage"] != state_version["lineage"]
        or _integer(source_version["generation"], f"{field}.owner.tunnelArtifact.sourceStateVersion.generation", path, positive=True)
        > _integer(state_version["generation"], f"{field}.stateVersion.generation", path, positive=True)
    ):
        raise BridgeContractVerificationError(f"{path} {field} owner is outside its Core snapshot")
    source_total = _integer(value["sourceTotal"], f"{field}.sourceTotal", path)
    matched_total = _integer(value["matchedTotal"], f"{field}.matchedTotal", path)
    items = value[items_field]
    if (
        source_total < 0
        or matched_total < 0
        or matched_total > source_total
        or not isinstance(items, list)
        or len(items) > matched_total
    ):
        raise BridgeContractVerificationError(f"{path} {field} totals are inconsistent")
    validated = [
        item_validator(item, path, f"{field}.{items_field}[{index}]", owner)
        for index, item in enumerate(items)
    ]
    identities = [item[0] for item in validated]
    order_keys = [item[1] for item in validated]
    if len(set(identities)) != len(identities):
        raise BridgeContractVerificationError(f"{path} {field} repeats an item identity")
    if order_keys != sorted(order_keys):
        raise BridgeContractVerificationError(f"{path} {field} items are not canonically ordered")
    next_token = value.get("nextPageToken")
    if next_token is not None and (
        not isinstance(next_token, str)
        or token_pattern.fullmatch(next_token) is None
        or not items
        or matched_total <= len(items)
    ):
        raise BridgeContractVerificationError(f"{path} {field}.nextPageToken is invalid")
    snapshot_id = value["snapshotId"]
    if not isinstance(snapshot_id, str) or snapshot_pattern.fullmatch(snapshot_id) is None:
        raise BridgeContractVerificationError(f"{path} {field}.snapshotId is invalid")
    _integer(value["snapshotUnixMs"], f"{field}.snapshotUnixMs", path, positive=True)
    if not isinstance(value["sourceRetentionSaturated"], bool):
        raise BridgeContractVerificationError(
            f"{path} {field}.sourceRetentionSaturated must be boolean"
        )
    return {
        "owner": owner,
        "sourceTotal": source_total,
        "matchedTotal": matched_total,
        "stateVersion": state_version,
        "snapshotId": snapshot_id,
        "snapshotUnixMs": value["snapshotUnixMs"],
        "sourceRetentionSaturated": value["sourceRetentionSaturated"],
        "nextPageToken": next_token,
        "identities": identities,
        "orderKeys": order_keys,
        "itemCount": len(items),
        "drainTotal": matched_total,
    }


def _validate_runtime_change_page_response(
    value: Any,
    path: Path,
) -> dict[str, Any]:
    field = "execute.listRuntimeChanges"
    required = {
        "profileId",
        "changes",
        "sourceTotal",
        "stateVersion",
        "snapshotId",
        "snapshotUnixMs",
        "sourceRetentionSaturated",
    }
    allowed = required | {"nextPageToken"}
    if not isinstance(value, dict) or not required.issubset(value) or set(value) - allowed:
        raise BridgeContractVerificationError(f"{path} {field} response is incomplete")
    profile_id = _validate_runtime_profile_id(value["profileId"], path, f"{field}.profileId")
    state_version = _validate_state_version(value["stateVersion"], path, f"{field}.stateVersion")
    source_total = _integer(value["sourceTotal"], f"{field}.sourceTotal", path)
    changes = value["changes"]
    if source_total < 0 or not isinstance(changes, list) or len(changes) > source_total:
        raise BridgeContractVerificationError(f"{path} {field} totals are inconsistent")
    validated = [
        _validate_runtime_change_projection(
            change,
            path,
            f"{field}.changes[{index}]",
            profile_id,
        )
        for index, change in enumerate(changes)
    ]
    identities = [item[0] for item in validated]
    order_keys = [item[1] for item in validated]
    if len(set(identities)) != len(identities):
        raise BridgeContractVerificationError(f"{path} {field} repeats a change identity")
    if order_keys != sorted(order_keys):
        raise BridgeContractVerificationError(f"{path} {field} changes are not canonically ordered")
    next_token = value.get("nextPageToken")
    if next_token is not None and (
        not isinstance(next_token, str)
        or RUNTIME_CHANGE_PAGE_TOKEN_PATTERN.fullmatch(next_token) is None
        or not changes
        or source_total <= len(changes)
    ):
        raise BridgeContractVerificationError(f"{path} {field}.nextPageToken is invalid")
    snapshot_id = value["snapshotId"]
    if (
        not isinstance(snapshot_id, str)
        or RUNTIME_CHANGE_SNAPSHOT_ID_PATTERN.fullmatch(snapshot_id) is None
    ):
        raise BridgeContractVerificationError(f"{path} {field}.snapshotId is invalid")
    _integer(value["snapshotUnixMs"], f"{field}.snapshotUnixMs", path, positive=True)
    if not isinstance(value["sourceRetentionSaturated"], bool):
        raise BridgeContractVerificationError(
            f"{path} {field}.sourceRetentionSaturated must be boolean"
        )
    return {
        "profileId": profile_id,
        "sourceTotal": source_total,
        "stateVersion": state_version,
        "snapshotId": snapshot_id,
        "snapshotUnixMs": value["snapshotUnixMs"],
        "sourceRetentionSaturated": value["sourceRetentionSaturated"],
        "nextPageToken": next_token,
        "identities": identities,
        "orderKeys": order_keys,
        "itemCount": len(changes),
        "drainTotal": source_total,
    }


def _validate_list_runtime_metric_samples_response(
    value: Any,
    path: Path,
) -> dict[str, Any]:
    return _validate_exact_owner_runtime_page_response(
        value,
        path,
        operation="listRuntimeMetricSamples",
        items_field="samples",
        token_pattern=RUNTIME_METRIC_SAMPLE_PAGE_TOKEN_PATTERN,
        snapshot_pattern=RUNTIME_METRIC_SAMPLE_SNAPSHOT_ID_PATTERN,
        item_validator=_validate_runtime_metric_sample_projection,
    )


def _validate_runtime_page_pair(
    request: Any,
    response: Any,
    request_path: Path,
    response_path: Path,
    *,
    operation: str,
    request_validator: Any,
    response_validator: Any,
    selector_key: str,
) -> None:
    validated_request = request_validator(request, request_path)
    validated_response = response_validator(response, response_path)
    if validated_request["selector"] != "start":
        return
    if validated_response[selector_key] != validated_request[selector_key]:
        raise BridgeContractVerificationError(
            f"{response_path} execute.{operation} changed its first-page selector"
        )
    if validated_response["itemCount"] > validated_request["pageSize"]:
        raise BridgeContractVerificationError(
            f"{response_path} execute.{operation} exceeded pageSize"
        )
    minimum = validated_request["minimumStateVersion"]
    state_version = validated_response["stateVersion"]
    if minimum is not None and (
        minimum["lineage"] != state_version["lineage"]
        or _integer(minimum["generation"], f"execute.{operation}.start.minimumStateVersion.generation", request_path, positive=True)
        > _integer(state_version["generation"], f"execute.{operation}.stateVersion.generation", response_path, positive=True)
    ):
        raise BridgeContractVerificationError(
            f"{response_path} execute.{operation} snapshot does not cover its minimum StateVersion"
        )


def _validate_list_runtime_metric_samples_pair(
    request: Any,
    response: Any,
    request_path: Path,
    response_path: Path,
) -> None:
    _validate_runtime_page_pair(
        request,
        response,
        request_path,
        response_path,
        operation="listRuntimeMetricSamples",
        request_validator=_validate_list_runtime_metric_samples_request,
        response_validator=_validate_list_runtime_metric_samples_response,
        selector_key="owner",
    )


def _validate_list_runtime_changes_pair(
    request: Any,
    response: Any,
    request_path: Path,
    response_path: Path,
) -> None:
    _validate_runtime_page_pair(
        request,
        response,
        request_path,
        response_path,
        operation="listRuntimeChanges",
        request_validator=_validate_runtime_change_page_request,
        response_validator=_validate_runtime_change_page_response,
        selector_key="profileId",
    )


def _validate_runtime_policy_snapshot(
    value: Any, path: Path, field: str, expected_profile_id: str
) -> dict[str, Any]:
    if not isinstance(value, dict):
        raise BridgeContractVerificationError(f"{path} {field} must be an object")
    allowed = {
        "profileId",
        "enabled",
        "candidatePaths",
        "strategy",
        "logLevel",
        "cacheTtlSeconds",
        "suspectThreshold",
        "probeTimeoutMs",
        "probeExpected",
        "bandwidthBytes",
    }
    required = {
        "profileId",
        "enabled",
        "candidatePaths",
        "strategy",
        "logLevel",
        "suspectThreshold",
        "probeTimeoutMs",
        "probeExpected",
    }
    if not required.issubset(value) or set(value) - allowed:
        raise BridgeContractVerificationError(f"{path} {field} is incomplete")
    if value["profileId"] != expected_profile_id or not isinstance(value["enabled"], bool):
        raise BridgeContractVerificationError(f"{path} {field} profile/enabled is invalid")
    candidates = value["candidatePaths"]
    if not isinstance(candidates, list) or not candidates:
        raise BridgeContractVerificationError(f"{path} {field}.candidatePaths must be non-empty")
    for index, candidate in enumerate(candidates):
        _validate_path_ref(candidate, path, f"{field}.candidatePaths[{index}]")
    if value["strategy"] not in RUNTIME_STRATEGIES or value["logLevel"] not in RUNTIME_LOG_LEVELS:
        raise BridgeContractVerificationError(f"{path} {field} strategy/logLevel is invalid")
    _integer(value["suspectThreshold"], f"{field}.suspectThreshold", path, positive=True)
    _integer(value["probeTimeoutMs"], f"{field}.probeTimeoutMs", path, positive=True)
    _require_nonempty_string(value["probeExpected"], path, f"{field}.probeExpected")
    return value


def _validate_plan_runtime_paths_request(value: Any, path: Path) -> None:
    request = _require_exact_object_keys(
        value,
        path,
        "execute.planRuntimePaths",
        frozenset(("context", "host")),
    )
    _require_nonempty_string(request["host"], path, "execute.planRuntimePaths.host")
    context = request["context"]
    if not isinstance(context, dict) or set(context) != {
        "profileId", "expectedStateVersion", "networkContext"
    }:
        raise BridgeContractVerificationError(
            f"{path} execute.planRuntimePaths.context is incomplete"
        )
    _require_nonempty_string(
        context["profileId"], path, "execute.planRuntimePaths.context.profileId"
    )
    _validate_state_version(
        context["expectedStateVersion"],
        path,
        "execute.planRuntimePaths.context.expectedStateVersion",
    )
    network = context["networkContext"]
    required_network = {
        "androidNetworkGeneration", "revision", "transport", "metered",
        "ipv4Available", "ipv6Available", "dnsEpoch", "routeEpoch",
    }
    if not isinstance(network, dict) or set(network) != required_network:
        raise BridgeContractVerificationError(
            f"{path} execute.planRuntimePaths.context.networkContext is incomplete"
        )
    for field in ("androidNetworkGeneration", "revision", "dnsEpoch", "routeEpoch"):
        _integer(
            network[field], f"execute.planRuntimePaths.context.networkContext.{field}",
            path, positive=True,
        )
    if network["transport"] not in {
        "RUNTIME_NETWORK_TRANSPORT_WIFI", "RUNTIME_NETWORK_TRANSPORT_ETHERNET",
        "RUNTIME_NETWORK_TRANSPORT_CELLULAR", "RUNTIME_NETWORK_TRANSPORT_OTHER",
    } or not isinstance(network["metered"], bool) or not isinstance(network["ipv4Available"], bool) or not isinstance(network["ipv6Available"], bool) or not (
        network["ipv4Available"] or network["ipv6Available"]
    ):
        raise BridgeContractVerificationError(
            f"{path} execute.planRuntimePaths.context.networkContext capabilities are invalid"
        )


def _validate_get_profile_content_request(value: Any, path: Path) -> dict[str, str]:
    request = _require_exact_object_keys(
        value,
        path,
        "execute.getProfileContent",
        frozenset(("profileId", "expectedContentSha256")),
    )
    profile_id = request["profileId"]
    expected_hash = request["expectedContentSha256"]
    try:
        profile_id_bytes = profile_id.encode("utf-8") if isinstance(profile_id, str) else b""
    except UnicodeEncodeError as error:
        raise BridgeContractVerificationError(
            f"{path} execute.getProfileContent profileId is not valid UTF-8"
        ) from error
    if (
        not isinstance(profile_id, str)
        or not profile_id
        or profile_id != profile_id.strip()
        or len(profile_id_bytes) > 256
        or not isinstance(expected_hash, str)
        or FINGERPRINT_PATTERN.fullmatch(expected_hash) is None
    ):
        raise BridgeContractVerificationError(
            f"{path} execute.getProfileContent content fence is invalid"
        )
    return request


def _validate_get_profile_detail_request(
    value: Any,
    path: Path,
) -> dict[str, Any]:
    if not isinstance(value, dict):
        raise BridgeContractVerificationError(
            f"{path} execute.getProfileDetail must be an object"
        )
    required = {"profileId", "expectedContentSha256"}
    allowed = required | {"minimumStateVersion"}
    if not required.issubset(value) or set(value) - allowed:
        raise BridgeContractVerificationError(
            f"{path} execute.getProfileDetail is incomplete"
        )
    profile_id = value["profileId"]
    expected_hash = value["expectedContentSha256"]
    try:
        profile_id_bytes = (
            profile_id.encode("utf-8") if isinstance(profile_id, str) else b""
        )
    except UnicodeEncodeError as error:
        raise BridgeContractVerificationError(
            f"{path} execute.getProfileDetail profileId is not valid UTF-8"
        ) from error
    if (
        not isinstance(profile_id, str)
        or not profile_id
        or profile_id != profile_id.strip()
        or len(profile_id_bytes) > 256
        or not isinstance(expected_hash, str)
        or FINGERPRINT_PATTERN.fullmatch(expected_hash) is None
    ):
        raise BridgeContractVerificationError(
            f"{path} execute.getProfileDetail content fence is invalid"
        )
    minimum = value.get("minimumStateVersion")
    if minimum is not None:
        _validate_state_version(
            minimum,
            path,
            "execute.getProfileDetail.minimumStateVersion",
        )
    return value


def _validate_profile_content_descriptor(
    value: Any,
    path: Path,
    field: str,
) -> dict[str, Any]:
    descriptor = _require_exact_object_keys(
        value,
        path,
        field,
        frozenset(("contentSizeBytes", "contentSha256")),
    )
    size = _integer(
        descriptor["contentSizeBytes"],
        f"{field}.contentSizeBytes",
        path,
        positive=True,
    )
    if size > MAX_PROFILE_CONTENT_BYTES:
        raise BridgeContractVerificationError(
            f"{path} {field}.contentSizeBytes is outside 1..1 MiB"
        )
    content_hash = descriptor["contentSha256"]
    if (
        not isinstance(content_hash, str)
        or FINGERPRINT_PATTERN.fullmatch(content_hash) is None
    ):
        raise BridgeContractVerificationError(
            f"{path} {field}.contentSha256 is not canonical SHA-256"
        )
    return {
        "contentSizeBytes": size,
        "contentSha256": content_hash,
    }


def _validate_profile_content_lease(
    value: Any,
    path: Path,
    field: str,
) -> dict[str, Any]:
    lease = _require_exact_object_keys(
        value,
        path,
        field,
        frozenset(
            (
                "opaqueToken",
                "descriptor",
                "createdUnixMs",
                "expiresUnixMs",
            )
        ),
    )
    token = _require_nonempty_string(
        lease["opaqueToken"], path, f"{field}.opaqueToken"
    )
    try:
        token_bytes = token.encode("utf-8")
    except UnicodeEncodeError as error:
        raise BridgeContractVerificationError(
            f"{path} {field}.opaqueToken is not valid UTF-8"
        ) from error
    if token != token.strip() or len(token_bytes) > 512:
        raise BridgeContractVerificationError(
            f"{path} {field}.opaqueToken is invalid"
        )
    descriptor = _validate_profile_content_descriptor(
        lease["descriptor"], path, f"{field}.descriptor"
    )
    created = _integer(
        lease["createdUnixMs"], f"{field}.createdUnixMs", path, positive=True
    )
    expires = _integer(
        lease["expiresUnixMs"], f"{field}.expiresUnixMs", path, positive=True
    )
    if expires <= created:
        raise BridgeContractVerificationError(
            f"{path} {field} has a non-positive lifetime"
        )
    return {
        "opaqueToken": token,
        "descriptor": descriptor,
        "createdUnixMs": created,
        "expiresUnixMs": expires,
    }


def _validate_import_or_save_profile_request(
    payload: dict[str, Any],
    operation: str,
    value: Any,
    path: Path,
) -> tuple[dict[str, Any], dict[str, Any]]:
    required = {"sourceName", "contentDescriptor"}
    allowed = set(required)
    if operation == "saveProfile":
        allowed.update(("profileId", "expectedProfileContentSha256"))
    if (
        not isinstance(value, dict)
        or not required.issubset(value)
        or set(value) - allowed
    ):
        raise BridgeContractVerificationError(
            f"{path} execute.{operation} must use sourceName plus contentDescriptor "
            "and must not carry raw content"
        )
    source_name = _require_nonempty_string(
        value["sourceName"], path, f"execute.{operation}.sourceName"
    )
    try:
        source_name_bytes = source_name.encode("utf-8")
    except UnicodeEncodeError as error:
        raise BridgeContractVerificationError(
            f"{path} execute.{operation}.sourceName is not valid UTF-8"
        ) from error
    if source_name != source_name.strip() or len(source_name_bytes) > 255:
        raise BridgeContractVerificationError(
            f"{path} execute.{operation}.sourceName is invalid"
        )
    descriptor = _validate_profile_content_descriptor(
        value["contentDescriptor"],
        path,
        f"execute.{operation}.contentDescriptor",
    )
    if "profileContentLease" not in payload:
        raise BridgeContractVerificationError(
            f"{path} execute.{operation} has no RequestEnvelope.profileContentLease"
        )
    lease = _validate_profile_content_lease(
        payload["profileContentLease"], path, "profileContentLease"
    )
    if lease["descriptor"] != descriptor:
        raise BridgeContractVerificationError(
            f"{path} execute.{operation}.contentDescriptor does not match "
            "RequestEnvelope.profileContentLease.descriptor"
        )

    profile_id = value.get("profileId")
    expected_hash = value.get("expectedProfileContentSha256")
    if operation == "saveProfile":
        if profile_id is None and expected_hash is not None:
            raise BridgeContractVerificationError(
                f"{path} execute.saveProfile expected content fence has no profileId"
            )
        if profile_id is not None:
            _require_nonempty_string(
                profile_id, path, "execute.saveProfile.profileId"
            )
            if (
                not isinstance(expected_hash, str)
                or FINGERPRINT_PATTERN.fullmatch(expected_hash) is None
            ):
                raise BridgeContractVerificationError(
                    f"{path} execute.saveProfile update has no canonical expected content fence"
                )
    return descriptor, lease


def _validate_preview_profile_artifact_request(
    payload: dict[str, Any],
    value: Any,
    path: Path,
) -> tuple[dict[str, Any], dict[str, Any]]:
    required = {
        "sourceName",
        "contentDescriptor",
        "minimumStateVersion",
        "target",
        "smartRouting",
        "hostExecutionCapability",
    }
    allowed = required | {
        "baseProfileId",
        "expectedBaseProfileContentSha256",
        "clashApi",
    }
    if (
        not isinstance(value, dict)
        or not required.issubset(value)
        or set(value) - allowed
    ):
        raise BridgeContractVerificationError(
            f"{path} execute.previewProfileArtifact has an invalid staged-draft shape"
        )
    source_name = _require_nonempty_string(
        value["sourceName"], path, "execute.previewProfileArtifact.sourceName"
    )
    try:
        source_name_bytes = source_name.encode("utf-8")
    except UnicodeEncodeError as error:
        raise BridgeContractVerificationError(
            f"{path} execute.previewProfileArtifact.sourceName is not valid UTF-8"
        ) from error
    if source_name != source_name.strip() or len(source_name_bytes) > 512:
        raise BridgeContractVerificationError(
            f"{path} execute.previewProfileArtifact.sourceName is invalid"
        )
    descriptor = _validate_profile_content_descriptor(
        value["contentDescriptor"],
        path,
        "execute.previewProfileArtifact.contentDescriptor",
    )
    if "profileContentLease" not in payload:
        raise BridgeContractVerificationError(
            f"{path} execute.previewProfileArtifact has no RequestEnvelope.profileContentLease"
        )
    lease = _validate_profile_content_lease(
        payload["profileContentLease"], path, "profileContentLease"
    )
    if lease["descriptor"] != descriptor:
        raise BridgeContractVerificationError(
            f"{path} execute.previewProfileArtifact.contentDescriptor does not match "
            "RequestEnvelope.profileContentLease.descriptor"
        )
    base_profile_id = value.get("baseProfileId")
    expected_hash = value.get("expectedBaseProfileContentSha256")
    if (base_profile_id is None) != (expected_hash is None):
        raise BridgeContractVerificationError(
            f"{path} execute.previewProfileArtifact base fields must be supplied together"
        )
    if base_profile_id is not None:
        base_profile_id = _require_nonempty_string(
            base_profile_id,
            path,
            "execute.previewProfileArtifact.baseProfileId",
        )
        if (
            base_profile_id != base_profile_id.strip()
            or len(base_profile_id.encode("utf-8")) > 256
            or not isinstance(expected_hash, str)
            or FINGERPRINT_PATTERN.fullmatch(expected_hash) is None
        ):
            raise BridgeContractVerificationError(
                f"{path} execute.previewProfileArtifact base fence is invalid"
            )
    _validate_state_version(
        value["minimumStateVersion"],
        path,
        "execute.previewProfileArtifact.minimumStateVersion",
    )
    if value["target"] != "TUNNEL_ARTIFACT_TARGET_MIHOMO":
        raise BridgeContractVerificationError(
            f"{path} execute.previewProfileArtifact target must be Mihomo"
        )
    if not isinstance(value["smartRouting"], bool):
        raise BridgeContractVerificationError(
            f"{path} execute.previewProfileArtifact.smartRouting must be boolean"
        )
    _validate_tunnel_artifact_host_execution_capability(
        value["hostExecutionCapability"],
        path,
        "execute.previewProfileArtifact.hostExecutionCapability",
    )
    return descriptor, lease


def _validate_put_profile_content_request(
    value: Any,
    path: Path,
) -> dict[str, Any]:
    actions = frozenset(("begin", "append", "query", "finalize", "release"))
    if not isinstance(value, dict) or set(value) - actions:
        raise BridgeContractVerificationError(
            f"{path} execute.putProfileContent contains unsupported action fields"
        )
    action = _envelope_kind(value, actions, path)
    body = value[action]
    field = f"execute.putProfileContent.{action}"
    expected_keys = {"lease"}
    if action == "append":
        expected_keys.update(("offsetBytes", "chunk", "chunkSha256"))
    request = _require_exact_object_keys(
        body, path, field, frozenset(expected_keys)
    )
    lease = _validate_profile_content_lease(
        request["lease"], path, f"{field}.lease"
    )
    result: dict[str, Any] = {
        "action": action,
        "lease": lease,
        "bytesEnd": 0,
    }
    if action != "append":
        return result

    offset = _integer(
        request["offsetBytes"], f"{field}.offsetBytes", path
    )
    if offset < 0:
        raise BridgeContractVerificationError(
            f"{path} {field}.offsetBytes must be non-negative"
        )
    encoded = request["chunk"]
    if not isinstance(encoded, str):
        raise BridgeContractVerificationError(
            f"{path} {field}.chunk must be base64"
        )
    try:
        chunk = base64.b64decode(encoded, validate=True)
    except ValueError as error:
        raise BridgeContractVerificationError(
            f"{path} {field}.chunk must be canonical base64"
        ) from error
    if base64.b64encode(chunk).decode("ascii") != encoded:
        raise BridgeContractVerificationError(
            f"{path} {field}.chunk must be canonical base64"
        )
    if not chunk or len(chunk) > MAX_PROFILE_CONTENT_CHUNK_BYTES:
        raise BridgeContractVerificationError(
            f"{path} {field}.chunk is outside 1..48 KiB"
        )
    if request["chunkSha256"] != _sha256_fingerprint(chunk):
        raise BridgeContractVerificationError(
            f"{path} {field}.chunkSha256 does not match chunk"
        )
    bytes_end = offset + len(chunk)
    if bytes_end > lease["descriptor"]["contentSizeBytes"]:
        raise BridgeContractVerificationError(
            f"{path} {field} exceeds its 1 MiB content descriptor"
        )
    result["bytesEnd"] = bytes_end
    return result


def _validate_list_built_in_policies_request(value: Any, path: Path) -> None:
    required = {"profileId", "expectedProfileContentSha256"}
    allowed = required | {"minimumStateVersion"}
    if not isinstance(value, dict) or not required.issubset(value) or set(value) - allowed:
        raise BridgeContractVerificationError(
            f"{path} execute.listBuiltInPolicies has an invalid shape"
        )
    request = value
    profile_id = _require_nonempty_string(
        request["profileId"], path, "execute.listBuiltInPolicies.profileId"
    )
    if profile_id != profile_id.strip() or len(profile_id.encode("utf-8")) > 256:
        raise BridgeContractVerificationError(
            f"{path} execute.listBuiltInPolicies.profileId is invalid"
        )
    if FINGERPRINT_PATTERN.fullmatch(request["expectedProfileContentSha256"]) is None:
        raise BridgeContractVerificationError(
            f"{path} execute.listBuiltInPolicies expected content hash is invalid"
        )
    if "minimumStateVersion" in request:
        _validate_state_version(
            request["minimumStateVersion"],
            path,
            "execute.listBuiltInPolicies.minimumStateVersion",
        )


def _validate_adopt_routing_policy_authority_request(value: Any, path: Path) -> None:
    required = {
        "expectedCatalogStateVersion",
        "legacySmartRouting",
        "legacyPreferencesGeneration",
        "legacyHostStateVersion",
    }
    request = _require_exact_object_keys(
        value,
        path,
        "execute.adoptLegacyRoutingPolicyAuthority",
        frozenset(required),
    )
    _validate_state_version(
        request["expectedCatalogStateVersion"],
        path,
        "execute.adoptLegacyRoutingPolicyAuthority.expectedCatalogStateVersion",
    )
    if not isinstance(request["legacySmartRouting"], bool):
        raise BridgeContractVerificationError(
            f"{path} execute.adoptLegacyRoutingPolicyAuthority.legacySmartRouting must be boolean"
        )
    if _integer(
        request["legacyPreferencesGeneration"],
        "execute.adoptLegacyRoutingPolicyAuthority.legacyPreferencesGeneration",
        path,
        positive=True,
    ) > 0x7FFFFFFFFFFFFFFF:
        raise BridgeContractVerificationError(
            f"{path} execute.adoptLegacyRoutingPolicyAuthority generation is out of range"
        )
    host_version = _validate_host_state_version(
        request["legacyHostStateVersion"],
        path,
        "execute.adoptLegacyRoutingPolicyAuthority.legacyHostStateVersion",
    )
    if _integer(
        host_version["generation"],
        "execute.adoptLegacyRoutingPolicyAuthority.legacyHostStateVersion.generation",
        path,
        positive=True,
    ) > 0x7FFFFFFFFFFFFFFF:
        raise BridgeContractVerificationError(
            f"{path} execute.adoptLegacyRoutingPolicyAuthority host version is invalid"
        )


def _valid_background_permission(p: dict, field: str) -> bool:
    value = p.get("backgroundHandshake", False)
    return type(value) is bool and (not value or (p["activeProbe"] and (
        p["proxyToDirect"] or p["directToProxy"] and isinstance(p.get(field), list) and len(p[field]) == 1
    )))


def _validate_enhancement_grant_request(operation: str, value: Any, path: Path) -> None:
    fields = {
        "readEnhancementGrantChoices": {"profileId", "expectedStateVersion", "expectedConfigurationRevision", "expectedArtifactSha256", "expectedOwnerEpoch", "kind", "offset", "limit", "target", "expectedChoicesRevision"},
        "previewEnhancementGrant": {"profileId", "expectedStateVersion", "expectedConfigurationRevision", "catalogIdentitySha256", "permissions", "group", "rule", "target"},
        "confirmEnhancementGrant": {"profileId", "reviewId", "reviewSha256", "expectedSlotRevision", "expectedCollectionRevision"},
        "revokeEnhancementGrant": {"profileId", "recordId", "expectedRecordRevision", "expectedRecordSha256", "expectedSlotRevision", "expectedCollectionRevision"},
        "readEnhancementGrants": {"profileId"},
    }[operation]
    if not isinstance(value, dict) or set(value) - fields:
        raise BridgeContractVerificationError(f"{path} {operation} has unknown authority fields")
    _require_nonempty_string(value.get("profileId"), path, "enhancement.profileId")
    if operation == "readEnhancementGrants":
        return
    for key in fields & {"expectedConfigurationRevision", "expectedArtifactSha256", "catalogIdentitySha256", "reviewSha256", "expectedRecordSha256", "expectedSlotRevision", "expectedCollectionRevision"}:
        if FINGERPRINT_PATTERN.fullmatch(str(value.get(key, ""))) is None:
            raise BridgeContractVerificationError(f"{path} enhancement requires exact {key}")
    if "expectedStateVersion" in fields:
        _validate_state_version(value.get("expectedStateVersion"), path, "enhancement.expectedStateVersion")
    if operation == "readEnhancementGrantChoices":
        _require_nonempty_string(value.get("expectedOwnerEpoch"), path, "enhancement.owner")
        kind = value.get("kind")
        offset = _integer(value.get("offset", 0), "enhancement.offset", path)
        if kind not in {"ENHANCEMENT_GRANT_CHOICE_KIND_GROUP", "ENHANCEMENT_GRANT_CHOICE_KIND_RULE", "ENHANCEMENT_GRANT_CHOICE_KIND_TARGET"} or not 1 <= _integer(value.get("limit", 0), "enhancement.limit", path) <= 128 or not 0 <= offset <= (256 if kind == "ENHANCEMENT_GRANT_CHOICE_KIND_TARGET" else 8192 if kind == "ENHANCEMENT_GRANT_CHOICE_KIND_GROUP" else 32768):
            raise BridgeContractVerificationError(f"{path} enhancement choices require a bounded current page")
        if kind == "ENHANCEMENT_GRANT_CHOICE_KIND_TARGET":
            if "target" in value:
                _validate_target_identity(value["target"], path)
            if offset and "expectedChoicesRevision" not in value or "expectedChoicesRevision" in value and FINGERPRINT_PATTERN.fullmatch(str(value["expectedChoicesRevision"])) is None:
                raise BridgeContractVerificationError(f"{path} target choices continuation has no exact visible-list revision")
        elif {"target", "expectedChoicesRevision"} & set(value):
            raise BridgeContractVerificationError(f"{path} target filters cannot change group/rule choices")
    elif operation == "previewEnhancementGrant":
        scopes = set(value) & {"group", "rule", "target"}
        if len(scopes) != 1:
            raise BridgeContractVerificationError(f"{path} enhancement requires one current group/rule/actual-match target reference")
        p = value.get("permissions")
        required = {"withinOriginalGroup", "directToProxy", "proxyToDirect", "activeProbe", "hedge"}
        if not isinstance(p, dict) or not required <= set(p) or set(p) - required - {"otherGroupNames", "backgroundHandshake"} or any(type(p[k]) is not bool for k in required) or not _valid_background_permission(p, "otherGroupNames"):
            raise BridgeContractVerificationError(f"{path} every independent permission must be explicit, including false")
        names = p.get("otherGroupNames", [])
        if not isinstance(names, list) or len(names) > 16 or any(not isinstance(n, str) or not n for n in names) or len(set(names)) != len(names):
            raise BridgeContractVerificationError(f"{path} invalid explicit other-group list")
        scope = next(iter(scopes))
        if scope == "group":
            g = _require_exact_object_keys(value[scope], path, "enhancement.group", frozenset(("groupName",)))
            _require_nonempty_string(g["groupName"], path, "enhancement.groupName")
        elif scope == "rule":
            r = _require_exact_object_keys(value[scope], path, "enhancement.rule", frozenset(("bindingOrdinal",)))
            if not 0 <= _integer(r["bindingOrdinal"], "enhancement.ordinal", path) < 32768:
                raise BridgeContractVerificationError(f"{path} actual occurrence ordinal is invalid")
        else:
            t = _require_exact_object_keys(value[scope], path, "enhancement.target", frozenset(("observationRef", "target")))
            if not isinstance(t["observationRef"], str) or not t["observationRef"] or t["observationRef"] != t["observationRef"].strip() or len(t["observationRef"].encode()) > 256:
                raise BridgeContractVerificationError(f"{path} an actual native observed-match reference is required")
            _validate_target_identity(t["target"], path)
    elif operation == "confirmEnhancementGrant":
        if re.fullmatch(r"egrp1:[0-9a-f]{32}", str(value.get("reviewId", ""))) is None:
            raise BridgeContractVerificationError(f"{path} confirmation must reference a private current review")
    elif re.fullmatch(r"egr1:[0-9a-f]{32}", str(value.get("recordId", ""))) is None or _integer(value.get("expectedRecordRevision", 0), "enhancement.recordRevision", path) <= 0:
        raise BridgeContractVerificationError(f"{path} revocation must use the exact record ID/revision")


def _validate_enhancement_grant_pair(operation: str, request: dict[str, Any], response: dict[str, Any], request_path: Path, response_path: Path) -> None:
    q, r = request["execute"][operation], response["execute"][operation]
    _validate_enhancement_grant_request(operation, q, request_path)
    if not isinstance(r, dict):
        raise BridgeContractVerificationError(f"{response_path} enhancement response is not typed")
    if operation in {"confirmEnhancementGrant", "revokeEnhancementGrant"}:
        _require_exact_object_keys(r, response_path, "enhancement.mutation", frozenset(("mutation", "result")))
        receipt = _validate_mutation_receipt(r["mutation"], response_path, "enhancement.receipt", expected_ref=request["mutationRef"])
        if receipt["state"] != "MUTATION_STATE_COMMITTED":
            raise BridgeContractVerificationError(f"{response_path} enhancement fixture needs a normal terminal commit")
        v = r["result"]
        expected_state = "active" if operation == "confirmEnhancementGrant" else "revoked"
        if v.get("profileId") != q["profileId"] or v.get("desiredState") != expected_state or re.fullmatch(r"egr1:[0-9a-f]{32}", str(v.get("recordId", ""))) is None or "executionCurrent" in v:
            raise BridgeContractVerificationError(f"{response_path} desired receipt claims execution or changes scope owner")
        for key in ("recordSha256", "slotRevision"):
            if FINGERPRINT_PATTERN.fullmatch(str(v.get(key, ""))) is None:
                raise BridgeContractVerificationError(f"{response_path} enhancement receipt omitted exact {key}")
        for key in ("revision", "collectionEpoch"):
            _integer(v.get(key), key, response_path, positive=True)
        if operation == "revokeEnhancementGrant" and v["recordId"] != q["recordId"]:
            raise BridgeContractVerificationError(f"{response_path} revoke changed exact record ID")
        canonical = {re.sub(r"(?<!^)(?=[A-Z])", "_", k).lower(): (_integer(v, k, request_path) if k == "expectedRecordRevision" else v) for k, v in q.items()}
        if request["mutationRef"]["payloadFingerprint"] != _sha256_fingerprint(json.dumps(canonical, sort_keys=True, separators=(",", ":")).encode()):
            raise BridgeContractVerificationError(f"{request_path} enhancement mutation fingerprint differs from Core reference-only payload")
    elif operation == "previewEnhancementGrant":
        v = _require_exact_object_keys(r, response_path, "enhancement.preview", frozenset(("review",)))["review"]
        if v.get("profileId") != q["profileId"] or v.get("configurationRevision") != q["expectedConfigurationRevision"] or re.fullmatch(r"egrp1:[0-9a-f]{32}", str(v.get("reviewId", ""))) is None:
            raise BridgeContractVerificationError(f"{response_path} review source changed")
        for key in ("reviewSha256", "slotRevision", "collectionRevision", "scopeSha256"):
            if FINGERPRINT_PATTERN.fullmatch(str(v.get(key, ""))) is None:
                raise BridgeContractVerificationError(f"{response_path} review omitted exact {key}")
        completed = _integer(response["completedUnixMs"], "completed", response_path)
        until = _integer(v.get("validUntilUnixMs"), "reviewUntil", response_path)
        if not completed < until <= completed + 30_000:
            raise BridgeContractVerificationError(f"{response_path} review renewed or exceeded native lifetime")
        scope = "group" if "group" in q else "rule" if "rule" in q else "target"
        if set(v.get("scope", {})) != {scope}:
            raise BridgeContractVerificationError(f"{response_path} review widened requested scope")
        if scope == "rule" and _integer(v["scope"][scope].get("bindingOrdinal", 0), "ordinal", response_path) != _integer(q[scope]["bindingOrdinal"], "ordinal", request_path):
            raise BridgeContractVerificationError(f"{response_path} review changed actual occurrence")
        if scope == "target":
            t = v["scope"][scope]
            if not isinstance(t, dict) or set(t) != {"kind", "value", "port", "protocol", "family", "rule"}:
                raise BridgeContractVerificationError(f"{response_path} target review lacks its actual matched rule")
            identity = {k: t[k] for k in ("kind", "value", "port", "protocol", "family")}
            _validate_target_identity(identity, response_path)
            if identity != q[scope]["target"] or not isinstance(t["rule"], dict) or FINGERPRINT_PATTERN.fullmatch(str(t["rule"].get("ruleFingerprint", ""))) is None:
                raise BridgeContractVerificationError(f"{response_path} target review changes exact identity or invents matching")
        p = v.get("permissions", {})
        if p.get("backgroundHandshake", False) is not q["permissions"].get("backgroundHandshake", False):
            raise BridgeContractVerificationError(f"{response_path} review changed background network permission")
        for key in ("withinOriginalGroup", "directToProxy", "proxyToDirect", "activeProbe", "hedge"):
            if p.get(key) is not q["permissions"][key]:
                raise BridgeContractVerificationError(f"{response_path} review inferred independent permission")
    else:
        if r.get("profileId") != q["profileId"] or "executionCurrent" in r or "lease" in r:
            raise BridgeContractVerificationError(f"{response_path} metadata read claims execution or changes owner")
        _validate_state_version(r.get("sourceStateVersion"), response_path, "enhancement.sourceStateVersion")
        if operation == "readEnhancementGrantChoices":
            if r.get("kind") != q["kind"] or type(r.get("targetReviewSupported", False)) is not bool or FINGERPRINT_PATTERN.fullmatch(str(r.get("catalogIdentitySha256", ""))) is None:
                raise BridgeContractVerificationError(f"{response_path} invalid capability or missing native catalog")
            row_key = "groups" if q["kind"] == "ENHANCEMENT_GRANT_CHOICE_KIND_GROUP" else "rules" if q["kind"] == "ENHANCEMENT_GRANT_CHOICE_KIND_RULE" else "targets"
            if any(r.get(k, []) for k in ("groups", "rules", "targets") if k != row_key):
                raise BridgeContractVerificationError(f"{response_path} native choices widened its requested kind")
            rows = r.get(row_key, [])
            total, next_offset = _integer(r.get("totalChoices", 0), "total", response_path), _integer(r.get("nextOffset", 0), "next", response_path)
            offset, limit = _integer(q.get("offset", 0), "offset", request_path), _integer(q["limit"], "limit", request_path)
            if not isinstance(rows, list) or len(rows) > limit or next_offset != offset + len(rows) or next_offset > total or next_offset < total and not rows:
                raise BridgeContractVerificationError(f"{response_path} native choices page is not bounded/continuous")
            if row_key == "targets":
                if total > 256 or r.get("targetReviewSupported") is not True or FINGERPRINT_PATTERN.fullmatch(str(r.get("choicesRevision", ""))) is None or "expectedChoicesRevision" in q and q["expectedChoicesRevision"] != r["choicesRevision"]:
                    raise BridgeContractVerificationError(f"{response_path} target choices changed its read fence or claims unavailable support")
                refs = set()
                for t in rows:
                    if not isinstance(t, dict) or set(t) != {"observationRef", "target", "rule", "issuedAtUnixMs", "validUntilUnixMs"} or not isinstance(t["observationRef"], str) or not t["observationRef"] or t["observationRef"] in refs:
                        raise BridgeContractVerificationError(f"{response_path} target choices reference missing or repeated")
                    refs.add(t["observationRef"])
                    _validate_target_identity(t["target"], response_path)
                    if "target" in q and t["target"] != q["target"] or not isinstance(t["rule"], dict) or FINGERPRINT_PATTERN.fullmatch(str(t["rule"].get("ruleFingerprint", ""))) is None:
                        raise BridgeContractVerificationError(f"{response_path} target choice loses exact target or actual rule")
                    issued, until = _integer(t["issuedAtUnixMs"], "target.issued", response_path), _integer(t["validUntilUnixMs"], "target.until", response_path)
                    if not 0 < issued <= _integer(response["completedUnixMs"], "completed", response_path) < until:
                        raise BridgeContractVerificationError(f"{response_path} target observation reference expired")
            elif r.get("choicesRevision", ""):
                raise BridgeContractVerificationError(f"{response_path} group/rule choices claim a target-list fence")


SCOPED_CACHE_OPERATIONS = frozenset(("readRuntimeEnhancementTargetCache", "clearRuntimeEnhancementTargetCache", "restoreRuntimeEnhancementTargetCache"))


def _validate_scoped_cache_request(operation: str, value: Any, path: Path) -> None:
    if operation == "readRuntimeEnhancementTargetCache":
        if not isinstance(value, dict) or len(value) != 1 or not set(value) <= {"first", "pageToken"}:
            raise BridgeContractVerificationError(f"{path} scoped cache read needs one first/cursor selector")
        if "pageToken" in value:
            if re.fullmatch(r"recpc1_[A-Za-z0-9_-]{32}", str(value["pageToken"])) is None:
                raise BridgeContractVerificationError(f"{path} scoped cache cursor is invalid")
            return
        first = value["first"]
        if not isinstance(first, dict) or set(first) - {"profileId", "target", "pageSize", "minimumStateVersion"} or not _scoped_f8_text(first.get("profileId")):
            raise BridgeContractVerificationError(f"{path} scoped cache first page identity is invalid")
        if "target" in first:
            _validate_target_identity(first["target"], path)
        if not 1 <= _integer(first.get("pageSize", 0), "cache.pageSize", path) <= (2 if "target" in first else 8):
            raise BridgeContractVerificationError(f"{path} scoped cache first page exceeds its bound")
        if "minimumStateVersion" in first:
            _validate_state_version(first["minimumStateVersion"], path, "cache.minimumStateVersion")
        return
    allowed = {
        "clearRuntimeEnhancementTargetCache": {"profileId", "expectedCacheRevision", "target", "all"},
        "restoreRuntimeEnhancementTargetCache": {"profileId", "expectedCacheRevision", "snapshotId"},
    }[operation]
    if not isinstance(value, dict) or set(value) - allowed or not isinstance(value.get("profileId"), str) or not value["profileId"] or value["profileId"] != value["profileId"].strip() or len(value["profileId"]) > 256:
        raise BridgeContractVerificationError(f"{path} scoped cache command has invalid identity or executable fields")
    if "target" in value:
        _validate_target_identity(value["target"], path)
    if operation == "clearRuntimeEnhancementTargetCache":
        if len(set(value) & {"target", "all"}) != 1 or "all" in value and value["all"] != {}:
            raise BridgeContractVerificationError(f"{path} scoped cache clear needs one explicit scope")
    for key in (("expectedCacheRevision", "snapshotId") if operation == "restoreRuntimeEnhancementTargetCache" else ("expectedCacheRevision",)):
        if FINGERPRINT_PATTERN.fullmatch(str(value.get(key, ""))) is None:
            raise BridgeContractVerificationError(f"{path} scoped cache omitted exact {key}")


def _scoped_f8_object(value: Any, allowed: set[str], path: Path, field: str) -> dict[str, Any]:
    if not isinstance(value, dict) or set(value) - allowed:
        raise BridgeContractVerificationError(f"{path} {field} has unknown/executable fields or is not an object")
    return value


def _scoped_f8_check(condition: bool, path: Path, field: str) -> None:
    if not condition:
        raise BridgeContractVerificationError(f"{path} scoped transfer {field} is malformed or misleading")


def _scoped_f8_text(value: Any, limit: int = 256) -> bool:
    return isinstance(value, str) and bool(value) and value == value.strip() and len(value.encode("utf-8")) <= limit and not any(ord(c) < 32 or 127 <= ord(c) <= 159 for c in value)


def _validate_scoped_f8_source(value: Any, path: Path) -> None:
    v = _scoped_f8_object(value, {"configurationRevision", "catalogIdentitySha256", "recordSha256", "scopeSha256", "ruleSpace", "bindingOrdinal", "ruleFingerprint", "originalAdapter", "networkContextId", "dnsContextId", "publication"}, path, "source")
    _scoped_f8_check(all(_scoped_f8_text(v.get(k)) for k in ("configurationRevision", "ruleSpace", "ruleFingerprint", "originalAdapter", "networkContextId", "dnsContextId")) and all(FINGERPRINT_PATTERN.fullmatch(str(v.get(k, ""))) for k in ("catalogIdentitySha256", "recordSha256", "scopeSha256")), path, "source.identity")
    _scoped_f8_check(0 <= _integer(v.get("bindingOrdinal", 0), "bindingOrdinal", path) <= 2**32 - 1, path, "source.ordinal")
    p = _scoped_f8_object(v.get("publication"), {"ownerEpoch", "artifactSha256", "nativeEpoch", "ruleRevision", "proxyRevision"}, path, "publication")
    _scoped_f8_check(all(_scoped_f8_text(p.get(k)) for k in ("ownerEpoch", "ruleRevision", "proxyRevision")) and FINGERPRINT_PATTERN.fullmatch(str(p.get("artifactSha256", ""))) is not None and 0 < _integer(p.get("nativeEpoch", 0), "nativeEpoch", path) <= 2**64 - 1, path, "publication")


def _validate_scoped_f8_path(value: Any, path: Path) -> None:
    v = _scoped_f8_object(value, {"identityKind", "candidateIdentity", "direction", "sampleCount", "trialSampleCount", "lowerBytesPerSecond", "upperBytesPerSecond", "firstObservedUnixMs", "lastObservedUnixMs", "minSampleDurationMs", "maxSampleDurationMs", "consistentIdentity", "adapterChain", "requestedAddress", "destinationIsFakeIp"}, path, "path")
    count = _integer(v.get("sampleCount", 0), "sampleCount", path)
    lower, upper = (_integer(v.get(k, 0), k, path) for k in ("lowerBytesPerSecond", "upperBytesPerSecond"))
    first, last = (_integer(v.get(k, 0), k, path) for k in ("firstObservedUnixMs", "lastObservedUnixMs"))
    minimum, maximum = (_integer(v.get(k, 0), k, path) for k in ("minSampleDurationMs", "maxSampleDurationMs"))
    chain = v.get("adapterChain", [])
    _scoped_f8_check(v.get("identityKind") == "scoped_branch" and _scoped_f8_text(v.get("candidateIdentity")) and v.get("direction") in ("direct", "proxy") and 1 <= count <= 24 and 0 <= _integer(v.get("trialSampleCount", 0), "trialSampleCount", path) <= count and 0 < lower <= upper <= 2**64 - 1 and 0 < first <= last <= 8640000000000000 and 0 < minimum <= maximum <= 2**64 - 1 and isinstance(chain, list) and len(chain) <= 8 and all(_scoped_f8_text(c) for c in chain) and (not v.get("requestedAddress") or _scoped_f8_text(v["requestedAddress"], 64)) and all(type(v.get(k, False)) is bool for k in ("consistentIdentity", "destinationIsFakeIp")), path, "path")


def _validate_scoped_f8_transfer(value: Any, path: Path) -> None:
    v = _scoped_f8_object(value, {"state", "createdAtUnixMs", "validUntilUnixMs", "comparisonIdentitySha256", "historicalOnly", "paths", "trial", "withdrawal", "reviewContinuation", "current", "requestedDestinationRelation", "reviewPaths", "adoptions"}, path, "history")
    states = {"no_qualified_samples", "collecting", "trial_issued", "trial_expired", "trial_stopped", "incomparable", "comparison_ready", "preference_retired", "expired"}
    valid_hash = lambda x: x is None or isinstance(x, str) and (not x or FINGERPRINT_PATTERN.fullmatch(x) is not None)
    _scoped_f8_check(v.get("historicalOnly") is True and v.get("state") in states and 0 < _integer(v.get("createdAtUnixMs", 0), "createdAt", path) < _integer(v.get("validUntilUnixMs", 0), "validUntil", path) <= 8640000000000000 and valid_hash(v.get("comparisonIdentitySha256")) and v.get("requestedDestinationRelation", "") in ("", "same", "changed", "unobserved"), path, "history")
    for key, cap in (("paths", 8), ("reviewPaths", 2)):
        rows = v.get(key, [])
        _scoped_f8_check(isinstance(rows, list) and len(rows) <= cap, path, key)
        for p in rows:
            _validate_scoped_f8_path(p, path)
        _scoped_f8_check(len({p["candidateIdentity"] for p in rows}) == len(rows), path, key + ".unique")
    trial = v.get("trial")
    if trial is not None:
        trial = _scoped_f8_object(trial, {"identitySha256", "decisionTrialIdentitySha256", "baselineIdentity", "candidateIdentity", "issuedAtUnixMs", "validUntilUnixMs", "maxNewConnections", "maxConcurrentConnections", "dialTimeoutMs"}, path, "trial")
        _scoped_f8_check(all(FINGERPRINT_PATTERN.fullmatch(str(trial.get(k, ""))) for k in ("identitySha256", "decisionTrialIdentitySha256")) and all(_scoped_f8_text(trial.get(k)) for k in ("baselineIdentity", "candidateIdentity")) and trial["baselineIdentity"] != trial["candidateIdentity"] and 0 < _integer(trial.get("issuedAtUnixMs", 0), "issuedAt", path) < _integer(trial.get("validUntilUnixMs", 0), "trialUntil", path) <= 8640000000000000 and 1 <= _integer(trial.get("maxNewConnections", 0), "issuedCeiling", path) <= 3 and _integer(trial.get("maxConcurrentConnections", 0), "concurrent", path) == 1 and 1 <= _integer(trial.get("dialTimeoutMs", 0), "dialBudget", path) <= 2000, path, "trial")
    if "withdrawal" in v:
        w = _scoped_f8_object(v["withdrawal"], {"reasonCode", "attemptId", "comparisonIdentitySha256", "observedAtUnixMs"}, path, "withdrawal")
        _scoped_f8_check(_scoped_f8_text(w.get("reasonCode")) and 0 < _integer(w.get("observedAtUnixMs", 0), "withdrawalAt", path) <= 8640000000000000 and (not w.get("attemptId") or _scoped_f8_text(w["attemptId"])) and valid_hash(w.get("comparisonIdentitySha256")), path, "withdrawal")
    if "reviewContinuation" in v:
        c = _scoped_f8_object(v["reviewContinuation"], {"generation", "phase", "currentComparisonIdentitySha256", "requestedDestinationRelation", "firstRetiredAtUnixMs", "validUntilUnixMs", "comparisonValidUntilUnixMs", "latest", "pending", "lastWithdrawalIdentitySha256", "lastWithdrawalGeneration", "lastWithdrawalAtUnixMs"}, path, "continuation")
        _scoped_f8_check(0 < _integer(c.get("generation", 0), "generation", path) <= 2**32 - 1 and c.get("phase") in ("collecting", "comparison_ready", "incomparable", "expired") and valid_hash(c.get("currentComparisonIdentitySha256")) and valid_hash(c.get("lastWithdrawalIdentitySha256")) and c.get("requestedDestinationRelation", "") in ("", "same", "changed", "unobserved"), path, "continuation")
        for k in ("firstRetiredAtUnixMs", "validUntilUnixMs", "comparisonValidUntilUnixMs", "lastWithdrawalAtUnixMs"):
            _scoped_f8_check(0 <= _integer(c.get(k, 0), k, path) <= 8640000000000000, path, "continuation.time")
        for key, cap in (("latest", 2), ("pending", 8)):
            rows = c.get(key, [])
            _scoped_f8_check(isinstance(rows, list) and len(rows) <= cap, path, "continuation." + key)
            for p in rows:
                if key == "latest":
                    p = _scoped_f8_object(p, {"source", "sealedGeneration", "path"}, path, "cohort")
                    _scoped_f8_check(p.get("source") in ("initial_baseline", "initial_trial", "first_review", "ordinary_review"), path, "cohort")
                    p = p.get("path")
                _validate_scoped_f8_path(p, path)
    adoptions = v.get("adoptions", [])
    _scoped_f8_check(isinstance(adoptions, list) and len(adoptions) <= 16, path, "adoptions")
    comparison_bases = {"target_transfer_preferred", "transfer_consistency_preferred", "transfer_baseline_retained"}
    bases = comparison_bases | {"short_connection_exploration", "post_hello_reply_preferred", "interaction_history_preferred", "fixed_path", "only_eligible_path", "highest_weighted_score", "preference_tie_break", "previous_plan_hysteresis", "original_rule_preferred", "transfer_trial_collecting", "transfer_baseline_collecting", "transfer_trial_ended"}
    ids = set()
    for a in adoptions:
        a = _scoped_f8_object(a, {"attemptId", "stage", "candidateIdentity", "observedAtUnixMs", "selection", "adapterChain", "uploadBytes", "downloadBytes"}, path, "adoption")
        s = _scoped_f8_object(a.get("selection"), {"rankBasis", "actualAttemptLane", "selectedCandidateIdentity", "comparisonIdentitySha256", "trialIdentitySha256"}, path, "selection")
        chain = a.get("adapterChain", [])
        _scoped_f8_check(_scoped_f8_text(a.get("attemptId")) and a["attemptId"] not in ids and _scoped_f8_text(a.get("candidateIdentity")) and a.get("stage") in ("adapter_error", "adapter_return", "transport_opened", "transport_progress", "transport_closed") and 0 < _integer(a.get("observedAtUnixMs", 0), "useAt", path) <= 8640000000000000 and isinstance(chain, list) and len(chain) <= 8 and all(_scoped_f8_text(x) for x in chain) and s.get("rankBasis") in bases and s.get("actualAttemptLane") in ("rank_selected", "ordered_prebusiness_fallback", "trial_candidate", "trial_restore_baseline") and _scoped_f8_text(s.get("selectedCandidateIdentity")) and valid_hash(s.get("comparisonIdentitySha256")) and valid_hash(s.get("trialIdentitySha256")), path, "adoption")
        ids.add(a["attemptId"])
        _scoped_f8_check(s["actualAttemptLane"] != "rank_selected" or s["selectedCandidateIdentity"] == a["candidateIdentity"], path, "actual_rank_actor")
        _scoped_f8_check(not s.get("comparisonIdentitySha256") or s["rankBasis"] in comparison_bases and s["actualAttemptLane"] == "rank_selected" and s["selectedCandidateIdentity"] == a["candidateIdentity"], path, "comparison_actor")
        _scoped_f8_check(s["actualAttemptLane"] not in ("trial_candidate", "trial_restore_baseline") or bool(s.get("trialIdentitySha256")), path, "trial_actor")
        for k in ("uploadBytes", "downloadBytes"):
            n = _integer(a.get(k, 0), k, path)
            _scoped_f8_check(0 <= n <= 2**64 - 1 and (a["stage"] not in ("adapter_error", "adapter_return", "transport_opened") or n == 0), path, "byte_layer")
    _scoped_f8_check(v["state"] != "no_qualified_samples" or not v.get("paths") and trial is None and not v.get("comparisonIdentitySha256") and bool(adoptions), path, "no_samples")
    _scoped_f8_check(v["state"] != "comparison_ready" or bool(v.get("comparisonIdentitySha256")) and bool(v.get("requestedDestinationRelation")), path, "comparison")
    if "current" in v:
        c = _scoped_f8_object(v["current"], {"sourceCurrent", "permissionCurrent", "receiptCustodyCurrent", "observedAtUnixMs", "trial"}, path, "current")
        _scoped_f8_check(all(type(c[k]) is bool for k in ("sourceCurrent", "permissionCurrent", "receiptCustodyCurrent") if k in c) and 0 < _integer(c.get("observedAtUnixMs", 0), "readAt", path) <= 8640000000000000, path, "current")
        if "trial" in c:
            b = _scoped_f8_object(c["trial"], {"identitySha256", "observedAtUnixMs", "usedConnections", "activeConnections", "remainingConnections", "retired"}, path, "budget")
            _scoped_f8_check(trial is not None and b.get("identitySha256") == trial["identitySha256"] and 0 < _integer(b.get("observedAtUnixMs", 0), "budgetAt", path) <= 8640000000000000 and ("retired" not in b or type(b["retired"]) is bool), path, "budget.identity")
            keys = ("usedConnections", "activeConnections", "remainingConnections")
            _scoped_f8_check(not any(k in b for k in keys) or all(k in b for k in keys), path, "budget.presence")
            if all(k in b for k in keys):
                used, active, remaining = (_integer(b[k], k, path) for k in keys)
                ceiling = _integer(trial["maxNewConnections"], "ceiling", path)
                _scoped_f8_check("retired" in b and 0 <= used <= ceiling and 0 <= active <= min(used, 1) and 0 <= remaining <= ceiling - used and (not b["retired"] or remaining == 0), path, "budget")


def _validate_scoped_packet_evidence(row: dict[str, Any], captured: int, path: Path) -> None:
    protocol = row["target"]["protocol"]
    if "lastTlsHelloRace" in row:
        r = _scoped_f8_object(row["lastTlsHelloRace"], {"primaryCandidateIdentity", "secondaryCandidateIdentity", "winnerCandidateIdentity", "winnerAttemptId", "clientHelloToServerHelloUs", "observedAtUnixMs"}, path, "tlsHelloRace")
        actors = (r.get("primaryCandidateIdentity"), r.get("secondaryCandidateIdentity"))
        _scoped_f8_check(protocol == "tcp" and all(_scoped_f8_text(a) for a in actors) and actors[0] != actors[1]
                         and r.get("winnerCandidateIdentity") in actors and _scoped_f8_text(r.get("winnerAttemptId"))
                         and 0 < _integer(r.get("clientHelloToServerHelloUs", 0), "wait", path) <= 6_000_000
                         and 0 < _integer(r.get("observedAtUnixMs", 0), "observed", path) <= captured, path, "tlsHelloRace")
    limit = row.get("datagramAttemptLimit", 0)
    truncated, attempts = row.get("datagramAttemptsTruncated", False), row.get("datagramAttempts", [])
    _scoped_f8_check(type(limit) is int and limit in (0, 16) and type(truncated) is bool and isinstance(attempts, list)
                     and len(attempts) <= limit and (not (attempts or truncated) or protocol == "udp" and limit == 16), path, "datagramLimit")
    seen = set()
    for fact in attempts:
        a = _scoped_f8_object(fact, {"identityKind", "attemptId", "candidateIdentity", "stage", "peerIp", "peerPort", "sentBytes", "receivedBytes", "startedAtUnixMs", "observedAtUnixMs", "validUntilUnixMs", "adapterChain", "firstReplyElapsedMs", "quicInitialState", "quicInitialFallbackUsed", "quicInitialAttemptCount"}, path, "datagram")
        stage, attempt, chain = a.get("stage"), a.get("attemptId"), a.get("adapterChain", [])
        matched = stage == "matched_bidirectional"
        actors = [r for r in row["paths"] if r.get("candidateIdentity") == a.get("candidateIdentity")]
        _scoped_f8_check(stage in ("adapter_error", "matched_bidirectional", "quic_initial_timeout") and
                         a.get("identityKind") == "scoped_branch" and _scoped_f8_text(attempt) and attempt not in seen and
                         any(r.get("level") == ("bidirectional" if matched else "dial") for r in actors) and
                         len({json.dumps(r.get("path"), sort_keys=True) for r in actors}) == 1 and
                         isinstance(chain, list) and len(chain) <= 8 and all(_scoped_f8_text(x) for x in chain), path, "datagram.actor")
        seen.add(attempt)
        start, observed, until, sent, received, elapsed = (_integer(a.get(k, 0), k, path) for k in ("startedAtUnixMs", "observedAtUnixMs", "validUntilUnixMs", "sentBytes", "receivedBytes", "firstReplyElapsedMs"))
        state, count, fallback = a.get("quicInitialState", ""), a.get("quicInitialAttemptCount", 0), a.get("quicInitialFallbackUsed", False)
        quic = state in ("quic_v1_initial", "quic_v2_initial")
        _scoped_f8_check(0 < start <= observed <= captured < until <= 8640000000000000 and 0 <= elapsed <= 120000 and
                         0 <= sent < 2**64 and 0 <= received < 2**64 and type(count) is int and 0 <= count <= 3 and
                         (quic or state in ("", "non_quic")) and type(fallback) is bool and (not fallback or quic and count >= 2), path, "datagram.time")
        if stage == "adapter_error":
            _scoped_f8_check(not any((sent, received, elapsed, chain, count, state, a.get("peerIp"), a.get("peerPort"))), path, "datagram.setup")
            continue
        try:
            peer = ipaddress.ip_address(a.get("peerIp"))
        except ValueError as err:
            raise BridgeContractVerificationError(f"{path} invalid datagram peer") from err
        private = tuple(map(ipaddress.ip_network, ("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7")))
        target = row["target"]
        _scoped_f8_check(str(peer) == a["peerIp"] and "%" not in str(peer) and not any(peer in n for n in private)
                         and not (peer.is_loopback or peer.is_link_local or peer.is_multicast or peer.is_unspecified or str(peer) == "255.255.255.255")
                         and target["family"] in ("any", f"ipv{peer.version}") and a.get("peerPort") == target["port"]
                         and (target["kind"] == "domain" or target["value"] == str(peer)) and sent > 0 and
                         (received > 0 if matched else received == elapsed == 0 and quic and count in (1, 2) and bool(chain)), path, "datagram.peer")
    v = row.get("transfer")
    if v is None:
        return
    reasons = ("udp_upload_dominant", "quic_initial_timeout")
    withdrawal = v.get("withdrawal", {})
    if protocol == "tcp":
        _scoped_f8_check(withdrawal.get("reasonCode") not in reasons, path, "tcp.withdrawal")
        return
    paths = v.get("paths", [])
    ready, retired = v["state"] == "comparison_ready", v["state"] == "preference_retired"
    _scoped_f8_check((ready or retired or v["state"] == "collecting" and bool(paths)) and
                     not any(k in v for k in ("trial", "reviewContinuation")) and not v.get("adoptions") and
                     not v.get("reviewPaths") and "trial" not in v.get("current", {}) and
                     retired == ("withdrawal" in v) and ready == bool(v.get("comparisonIdentitySha256")) and
                     (not ready or sum(x["sampleCount"] == 3 for x in paths) >= 2) and
                     (not retired or withdrawal.get("reasonCode") in reasons and _scoped_f8_text(withdrawal.get("attemptId")) and
                      int(v["createdAtUnixMs"]) <= int(withdrawal["observedAtUnixMs"]) <= captured < int(v["validUntilUnixMs"])) and
                     all(1 <= x["sampleCount"] <= 3 and not x.get("trialSampleCount") and
                         3000 <= int(x["minSampleDurationMs"]) <= int(x["maxSampleDurationMs"]) <= 8000 and
                         int(x["minSampleDurationMs"]) % 1000 == int(x["maxSampleDurationMs"]) % 1000 == 0 and
                         int(x["lastObservedUnixMs"]) <= captured for x in paths), path, "udp.transfer")


def _validate_scoped_cache_pair(operation: str, request: dict[str, Any], response: dict[str, Any], request_path: Path, response_path: Path) -> None:
    q, r = request["execute"][operation], response["execute"][operation]
    _validate_scoped_cache_request(operation, q, request_path)
    if operation == "readRuntimeEnhancementTargetCache":
        first = q.get("first")
        if not isinstance(r, dict) or set(r) - {"profileId", "sourceStateVersion", "cacheRevision", "entries", "totalEntries", "nextOffset", "savedSnapshotId", "restoreValidUntilUnixMs", "readRevision", "savedTargets", "snapshotId", "snapshotUnixMs", "offset", "nextPageToken", "complete", "selectedTarget"} or not _scoped_f8_text(r.get("profileId")) or first is not None and r.get("profileId") != first["profileId"] or any(FINGERPRINT_PATTERN.fullmatch(str(r.get(k, ""))) is None for k in ("cacheRevision", "readRevision")):
            raise BridgeContractVerificationError(f"{response_path} scoped cache read changed identity or claims authority")
        _validate_state_version(r.get("sourceStateVersion"), response_path, "cache.sourceStateVersion")
        captured = _integer(r.get("snapshotUnixMs", 0), "cache.snapshotUnixMs", response_path, positive=True)
        completed = _integer(response["completedUnixMs"], "cache.completed", response_path, positive=True)
        if re.fullmatch(r"recps1_[A-Za-z0-9_-]{32}", str(r.get("snapshotId", ""))) is None or captured > completed:
            raise BridgeContractVerificationError(f"{response_path} scoped snapshot identity/time invalid")
        rows = r.get("entries", [])
        offset, total, next_offset = _integer(r.get("offset", 0), "cache.offset", response_path), _integer(r.get("totalEntries", 0), "cache.total", response_path), _integer(r.get("nextOffset", 0), "cache.next", response_path)
        limit = _integer(first["pageSize"], "cache.pageSize", request_path) if first is not None else (2 if "selectedTarget" in r else 8)
        cursor = r.get("nextPageToken", "")
        if not isinstance(rows, list) or len(rows) > limit or not 0 <= offset <= next_offset <= total <= 256 or next_offset != offset + len(rows) or first is not None and offset != 0 or r.get("complete", False) != (next_offset == total) or bool(cursor) == r.get("complete", False) or cursor and re.fullmatch(r"recpc1_[A-Za-z0-9_-]{32}", cursor) is None:
            raise BridgeContractVerificationError(f"{response_path} scoped cache page is not bounded/continuous")
        if first is not None and first.get("target") != r.get("selectedTarget"):
            raise BridgeContractVerificationError(f"{response_path} scoped page changed selected target")
        if "selectedTarget" in r:
            _validate_target_identity(r["selectedTarget"], response_path)
        if len({row.get("id") for row in rows if isinstance(row, dict)}) != len(rows):
            raise BridgeContractVerificationError(f"{response_path} scoped page repeats an entry")
        for row in rows:
            if not isinstance(row, dict) or set(row) - {"id", "recordId", "target", "observedAtUnixMs", "validUntilUnixMs", "paths", "source", "transfer", "datagramAttempts", "datagramAttemptLimit", "datagramAttemptsTruncated", "lastTlsHelloRace"} or FINGERPRINT_PATTERN.fullmatch(str(row.get("id", ""))) is None or re.fullmatch(r"egr1:[0-9a-f]{32}", str(row.get("recordId", ""))) is None:
                raise BridgeContractVerificationError(f"{response_path} scoped cache row has invalid identities or authority")
            _validate_target_identity(row.get("target"), response_path)
            if "selectedTarget" in r and row.get("target") != r["selectedTarget"]:
                raise BridgeContractVerificationError(f"{response_path} scoped row changed selected target")
            _validate_scoped_f8_source(row.get("source"), response_path)
            if "transfer" in row:
                _validate_scoped_f8_transfer(row["transfer"], response_path)
                transfer = row["transfer"]
                if _integer(transfer.get("createdAtUnixMs", 0), "cache.transfer.created", response_path) > captured or any(_integer(a.get("observedAtUnixMs", 0), "cache.adoption.observed", response_path) > captured for a in transfer.get("adoptions", [])):
                    raise BridgeContractVerificationError(f"{response_path} scoped transfer has future facts")
                current = transfer.get("current")
                if current is not None:
                    if _integer(current.get("observedAtUnixMs", 0), "cache.current.observed", response_path) != captured:
                        raise BridgeContractVerificationError(f"{response_path} scoped current facet is not the captured read")
                    if "trial" in current and abs(_integer(current["trial"].get("observedAtUnixMs", 0), "cache.current.trial.observed", response_path) - captured) > 1000:
                        raise BridgeContractVerificationError(f"{response_path} scoped budget is not from captured read")
            paths = row.get("paths", [])
            _scoped_f8_check(isinstance(paths, list) and 1 <= len(paths) <= 48, response_path, "cache.paths")
            pairs, candidates = set(), set()
            for item in paths:
                item = _scoped_f8_object(item, {"path", "level", "summary", "retainedEventCount", "identityKind", "candidateIdentity"}, response_path, "cache.path")
                key = (item.get("candidateIdentity"), item.get("level"))
                _scoped_f8_check(item.get("identityKind") == "scoped_branch" and _scoped_f8_text(item.get("candidateIdentity")) and key not in pairs and item.get("level") in ("dns", "dial", "bidirectional", "tls", "http", "application"), response_path, "cache.path.identity")
                pairs.add(key)
                candidates.add(item["candidateIdentity"])
            _scoped_f8_check(len(candidates) <= 8, response_path, "cache.candidates")
            _validate_scoped_packet_evidence(row, captured, response_path)
            observed, until = _integer(row.get("observedAtUnixMs"), "cache.observed", response_path, positive=True), _integer(row.get("validUntilUnixMs"), "cache.until", response_path, positive=True)
            if not observed <= captured < until:
                raise BridgeContractVerificationError(f"{response_path} scoped cache publishes expired evidence")
        saved, until = r.get("savedSnapshotId", ""), _integer(r.get("restoreValidUntilUnixMs", 0), "cache.restoreUntil", response_path)
        if bool(saved) != bool(until) or saved and (FINGERPRINT_PATTERN.fullmatch(saved) is None or until <= captured):
            raise BridgeContractVerificationError(f"{response_path} scoped cache undo reference is malformed/expired")
        targets = r.get("savedTargets", [])
        if not isinstance(targets, list) or len(targets) > 256 or bool(saved) != bool(targets) or len({json.dumps(t, sort_keys=True) for t in targets}) != len(targets):
            raise BridgeContractVerificationError(f"{response_path} scoped cache saved scope is missing, duplicated or unbounded")
        for target in targets:
            _validate_target_identity(target, response_path)
        return
    _require_exact_object_keys(r, response_path, "cache.mutation", frozenset(("mutation", "result")))
    receipt = _validate_mutation_receipt(r["mutation"], response_path, "cache.receipt", expected_ref=request["mutationRef"])
    result = r["result"]
    if receipt["state"] != "MUTATION_STATE_COMMITTED" or not isinstance(result, dict) or set(result) - {"profileId", "snapshotId", "affectedTargets"} or result.get("profileId") != q["profileId"] or not 0 <= _integer(result.get("affectedTargets", 0), "cache.affected", response_path) <= 256:
        raise BridgeContractVerificationError(f"{response_path} scoped cache receipt is invalid or claims authority")
    snapshot = result.get("snapshotId", "")
    if snapshot and FINGERPRINT_PATTERN.fullmatch(snapshot) is None or operation == "restoreRuntimeEnhancementTargetCache" and snapshot != q["snapshotId"]:
        raise BridgeContractVerificationError(f"{response_path} scoped cache changed its recorded undo reference")
    canonical = {re.sub(r"(?<!^)(?=[A-Z])", "_", k).lower(): v for k, v in q.items()}
    if request["mutationRef"]["payloadFingerprint"] != _sha256_fingerprint(json.dumps(canonical, sort_keys=True, separators=(",", ":")).encode()):
        raise BridgeContractVerificationError(f"{request_path} scoped cache fingerprint differs from exact Core payload")


def _validate_selector_override_request(value: Any, ref: dict[str, Any], path: Path) -> None:
    actions = {"select", "resetGroup", "resetAll"}
    required = {"profileId", "expectedConfigurationRevision", "expectedControlRevision"}
    optional = {"closeExistingConnections"}
    if not isinstance(value, dict) or not required <= value.keys() or value.keys() - (required | optional | actions):
        raise BridgeContractVerificationError(f"{path} selector override fields are invalid")
    selected = actions & value.keys()
    if len(selected) != 1:
        raise BridgeContractVerificationError(f"{path} selector override requires exactly one action")
    action = selected.pop()
    names = {"select": {"groupName", "memberName"}, "resetGroup": {"groupName"}, "resetAll": set()}[action]
    argument = _require_exact_object_keys(value[action], path, action, frozenset(names))
    for name in names:
        _require_nonempty_string(argument[name], path, f"{action}.{name}")
    _validate_runtime_profile_id(value["profileId"], path, "profileId")
    configuration = value["expectedConfigurationRevision"]
    revision = value["expectedControlRevision"]
    if not isinstance(configuration, str) or FINGERPRINT_PATTERN.fullmatch(configuration) is None:
        raise BridgeContractVerificationError(f"{path} selector override requires a configuration fingerprint")
    if not isinstance(revision, str) or re.fullmatch(r"0|[1-9][0-9]{0,19}", revision) is None or int(revision) > (1 << 64) - 1:
        raise BridgeContractVerificationError(f"{path} selector override requires an explicit uint64 revision")
    if "closeExistingConnections" in value and not isinstance(value["closeExistingConnections"], bool):
        raise BridgeContractVerificationError(f"{path} closeExistingConnections must be boolean")

    def snake_case(key: str) -> str:
        return re.sub(r"(?<!^)(?=[A-Z])", "_", key).lower()

    canonical = {snake_case(key): item for key, item in value.items()}
    canonical["expected_control_revision"] = int(revision)
    canonical[snake_case(action)] = {snake_case(key): item for key, item in argument.items()}
    encoded = json.dumps(canonical, ensure_ascii=False, sort_keys=True, separators=(",", ":"))
    for character in "<>&\u2028\u2029":
        encoded = encoded.replace(character, f"\\u{ord(character):04x}")
    if ref["payloadFingerprint"] != _sha256_fingerprint(encoded.encode("utf-8")):
        raise BridgeContractVerificationError(f"{path} selector override fingerprint differs from canonical payload")


def _validate_live_selector_request(value: Any, path: Path) -> None:
    if not isinstance(value, dict) or set(value) - {"profileId"}:
        raise BridgeContractVerificationError(f"{path} live selector request may contain only profileId")
    profile = value.get("profileId", "")
    if not isinstance(profile, str) or profile and (
        profile != profile.strip() or len(profile.encode("utf-16-le", errors="surrogatepass")) > 512
        or any(ord(character) < 32 or ord(character) == 127 for character in profile)
    ):
        raise BridgeContractVerificationError(f"{path} live selector profile ID is invalid")


def _validate_live_selector_response(value: Any, path: Path) -> None:
    def check(condition: bool, message: str) -> None:
        if not condition:
            raise BridgeContractVerificationError(f"{path} live selector {message}")

    check(isinstance(value, dict) and not set(value) - {"tunnelRunning", "ownerEpoch", "proxyRevision", "groups"}, "response fields invalid")
    running = value.get("tunnelRunning", False)
    groups = value.get("groups", [])
    check(type(running) is bool and isinstance(groups, list), "response shape invalid")
    if not running:
        check(not groups and not {"ownerEpoch", "proxyRevision"}.intersection(value), "stopped response exposes runtime state")
        return
    owner = value.get("ownerEpoch", "")
    revision = value.get("proxyRevision")
    check(isinstance(owner, str) and re.fullmatch(r"rm1:(?!0{32}:)[0-9a-f]{32}:[1-9][0-9]{0,18}", owner)
          and int(owner.rsplit(":", 1)[1]) < 1 << 63, "owner epoch invalid")
    check(isinstance(revision, str) and re.fullmatch(r"[1-9][0-9]{0,19}", revision)
          and int(revision) < 1 << 64, "proxy revision invalid")
    previous = ""
    for group in groups:
        check(isinstance(group, dict) and not set(group) - {"groupName", "now", "defaultSelected", "effectiveMembers", "usesProvider", "implicitGlobal", "memberLatencyMs"}, "group fields invalid")
        name = _require_nonempty_string(group.get("groupName"), path, "liveSelector.groupName")
        current = _require_nonempty_string(group.get("now"), path, "liveSelector.now")
        check(name > previous and isinstance(group.get("defaultSelected", ""), str), "group ordering or default invalid")
        previous = name
        members = group.get("effectiveMembers", [])
        check(isinstance(members, list) and 1 <= len(members) <= 512 and
              all(isinstance(member, str) and member.strip() for member in members) and
              len(set(members)) == len(members) and (current in members or len(members) == 512), "effective members invalid")
        check(type(group.get("usesProvider", False)) is bool and type(group.get("implicitGlobal", False)) is bool and
              (not group.get("implicitGlobal") or name == "GLOBAL"), "group flags invalid")
        delays = group.get("memberLatencyMs", {})
        check(isinstance(delays, dict) and set(delays) <= set(members) and
              all(type(delay) is int and 1 <= delay <= 65535 for delay in delays.values()), "member latency invalid")


def _validate_execute_request_semantics(
    payload: dict[str, Any], execute: dict[str, Any], operation: str, path: Path
) -> None:
    expected_mutation_operation = MUTATION_OPERATIONS.get(operation) or HOST_COMMAND_OPERATIONS.get(operation)
    if expected_mutation_operation is not None:
        if "mutationRef" not in payload:
            raise BridgeContractVerificationError(
                f"{path} mutation execute request has no mutationRef"
            )
        _validate_mutation_ref(
            payload["mutationRef"],
            path,
            "mutationRef",
            expected_operation=expected_mutation_operation,
        )
    elif "mutationRef" in payload:
        raise BridgeContractVerificationError(
            f"{path} non-mutation execute request must not contain mutationRef"
        )

    if operation in {"importProfile", "saveProfile"}:
        _validate_import_or_save_profile_request(
            payload, operation, execute[operation], path
        )
    elif operation == "previewProfileArtifact":
        _validate_preview_profile_artifact_request(
            payload, execute[operation], path
        )
    elif "profileContentLease" in payload:
        raise BridgeContractVerificationError(
            f"{path} RequestEnvelope.profileContentLease is only valid for OP103/104/126"
        )

    if operation in SCOPED_CACHE_OPERATIONS:
        _validate_scoped_cache_request(operation, execute[operation], path)
    elif operation in {"readEnhancementGrantChoices", "previewEnhancementGrant", "confirmEnhancementGrant", "revokeEnhancementGrant", "readEnhancementGrants"}:
        _validate_enhancement_grant_request(operation, execute[operation], path)
    elif operation == "queryMutation":
        request = execute[operation]
        if not isinstance(request, dict) or "ref" not in request:
            raise BridgeContractVerificationError(
                f"{path} execute.queryMutation has no ref"
            )
        _validate_mutation_ref(request["ref"], path, "execute.queryMutation.ref")
    elif operation == "queryHostCommand":
        request = execute[operation]
        if not isinstance(request, dict) or "ref" not in request:
            raise BridgeContractVerificationError(
                f"{path} execute.queryHostCommand has no ref"
            )
        _validate_mutation_ref(request["ref"], path, "execute.queryHostCommand.ref")
    elif operation == "listMutations":
        _validate_list_mutations_request(execute[operation], path)
    elif operation == "listHostCommands":
        _validate_list_mutations_request(execute[operation], path)
    elif operation in {"reportUiHeartbeat", "reportUiSessionEnd"}:
        _validate_ui_telemetry_request(operation, execute[operation], path)
    elif operation == "probePaths":
        _validate_probe_paths_request(execute[operation], path)
    elif operation in ACTIVITY_REQUEST_OPERATIONS:
        _validate_activity_request(operation, execute[operation], path)
    elif operation in {"reportMetricSamples", "reportRuntimeObservations"}:
        _validate_runtime_evidence_request(operation, execute[operation], path)
    elif operation == "listRuntimeObservations":
        _validate_list_runtime_observations_request(execute[operation], path)
    elif operation == "listRuntimeMetricSamples":
        _validate_list_runtime_metric_samples_request(execute[operation], path)
    elif operation == "listRuntimeChanges":
        _validate_runtime_change_page_request(execute[operation], path)
    elif operation == "planRuntimePaths":
        _validate_plan_runtime_paths_request(execute[operation], path)
    elif operation == "verifyRuntimeTarget":
        _validate_target_verification_request(execute[operation], path)
    elif operation == "targetOperationIntent":
        _validate_target_intent_request(execute[operation], path)
    elif operation in {"reportRuntimeDnsEvidence", "readRuntimeDnsEvidence", "recoverRuntimeDns"}:
        _validate_dns_request(operation, execute[operation], path)
    elif operation == "readRuntimeTargetEvidence":
        _validate_target_read_request(execute[operation], path)
    elif operation == "clearRuntimeTargetEvidence":
        _validate_target_clear_request(execute[operation], path)
    elif operation == "setRuntimeTargetTransferPaused":
        q = execute[operation]
        q = _require_exact_object_keys(q, path, "execute.setRuntimeTargetTransferPaused", frozenset(("profileId", "target", "expectedConfigurationRevision", "expectedControlRevision", "paused")))
        _validate_target_identity(q["target"], path)
        if q["target"]["protocol"] not in ("tcp", "udp") or not isinstance(q["paused"], bool) or FINGERPRINT_PATTERN.fullmatch(q["expectedConfigurationRevision"]) is None or not q["profileId"]:
            raise BridgeContractVerificationError(f"{path} transfer control requires exact target/configuration/explicit paused")
        revision = q["expectedControlRevision"]
        if not isinstance(revision, str) or re.fullmatch(r"0|[1-9][0-9]*", revision) is None or int(revision) > (1 << 64) - 1:
            raise BridgeContractVerificationError(f"{path} expectedControlRevision is not canonical uint64")
    elif operation == "setSelectorGroupSelection":
        _validate_selector_override_request(execute[operation], payload["mutationRef"], path)
    elif operation == "readLiveSelectorGroups":
        _validate_live_selector_request(execute[operation], path)
    elif operation == "getProfileContent":
        _validate_get_profile_content_request(execute[operation], path)
    elif operation == "getProfileDetail":
        _validate_get_profile_detail_request(execute[operation], path)
    elif operation == "putProfileContent":
        _validate_put_profile_content_request(execute[operation], path)
    elif operation == "listBuiltInPolicies":
        _validate_list_built_in_policies_request(execute[operation], path)
    elif operation == "adoptLegacyRoutingPolicyAuthority":
        _validate_adopt_routing_policy_authority_request(execute[operation], path)
    elif operation in {
        "upsertRuntimePolicy",
        "upsertRuleOverlay",
        "deleteRuleOverlay",
        "clearDecisionCache",
        "restoreDecisionCache",
        "clearRuntimeDiagnostics",
    }:
        _validate_runtime_mutation_request(operation, execute[operation], path)


def _validate_mutation_receipt(
    value: Any,
    path: Path,
    field: str,
    *,
    expected_ref: dict[str, Any] | None = None,
) -> dict[str, Any]:
    if not isinstance(value, dict) or "ref" not in value:
        raise BridgeContractVerificationError(f"{path} {field} has no ref")
    ref = _validate_mutation_ref(value["ref"], path, f"{field}.ref")
    if expected_ref is not None and ref != expected_ref:
        raise BridgeContractVerificationError(
            f"{path} {field}.ref does not match the request mutation ref"
        )
    state = value.get("state")
    if state not in LISTABLE_MUTATION_STATES and state != "MUTATION_STATE_NOT_FOUND":
        raise BridgeContractVerificationError(
            f"{path} {field}.state is not a supported mutation state"
        )
    version = value.get("stateVersion")
    if version is not None:
        _validate_state_version(version, path, f"{field}.stateVersion")
    terminal_unix_ms = _integer(value.get("terminalUnixMs", 0), f"{field}.terminalUnixMs", path)
    terminal = state in TERMINAL_MUTATION_STATES
    if terminal and (version is None or terminal_unix_ms <= 0):
        raise BridgeContractVerificationError(
            f"{path} {field} has incomplete terminal metadata"
        )
    if not terminal and terminal_unix_ms != 0:
        raise BridgeContractVerificationError(
            f"{path} {field} has terminal time for a non-terminal state"
        )
    expires = _integer(ref["expiresUnixMs"], f"{field}.ref.expiresUnixMs", path)
    if terminal_unix_ms > expires:
        raise BridgeContractVerificationError(
            f"{path} {field}.terminalUnixMs exceeds the recovery expiry"
        )
    return value


def _validate_host_command_receipt(
    value: Any,
    path: Path,
    field: str,
    *,
    expected_ref: dict[str, Any],
) -> None:
    if not isinstance(value, dict) or "ref" not in value:
        raise BridgeContractVerificationError(f"{path} {field} has no ref")
    ref = _validate_mutation_ref(value["ref"], path, f"{field}.ref")
    if ref != expected_ref:
        raise BridgeContractVerificationError(
            f"{path} {field}.ref does not match the request mutation ref"
        )
    state = value.get("state")
    if state not in LISTABLE_MUTATION_STATES:
        raise BridgeContractVerificationError(
            f"{path} {field}.state is not a supported durable state"
        )
    phase = value.get("phase")
    if phase not in {
        "HOST_COMMAND_PHASE_PREPARING",
        "HOST_COMMAND_PHASE_WAITING_EXTERNAL",
        "HOST_COMMAND_PHASE_DISPATCHED",
        "HOST_COMMAND_PHASE_SETTLED",
    }:
        raise BridgeContractVerificationError(
            f"{path} {field}.phase is not a supported host-command phase"
        )
    updated = _integer(value.get("updatedUnixMs"), f"{field}.updatedUnixMs", path, positive=True)
    terminal = state in TERMINAL_MUTATION_STATES
    terminal_at = _integer(value.get("terminalUnixMs", 0), f"{field}.terminalUnixMs", path)
    if terminal != (terminal_at > 0) or terminal != (phase == "HOST_COMMAND_PHASE_SETTLED"):
        raise BridgeContractVerificationError(
            f"{path} {field} has inconsistent terminal metadata"
        )
    if terminal_at > _integer(ref["expiresUnixMs"], f"{field}.ref.expiresUnixMs", path):
        raise BridgeContractVerificationError(
            f"{path} {field}.terminalUnixMs exceeds the recovery expiry"
        )
    has_error = "terminalError" in value
    if state == "MUTATION_STATE_REJECTED_TERMINAL":
        if not has_error:
            raise BridgeContractVerificationError(f"{path} {field} rejected without terminalError")
        _validate_structured_error(value["terminalError"], path, f"{field}.terminalError")
    elif has_error:
        raise BridgeContractVerificationError(f"{path} {field} has an unexpected terminalError")
    if updated > (terminal_at or updated):
        raise BridgeContractVerificationError(f"{path} {field}.updatedUnixMs exceeds terminal time")


def _validate_structured_error(value: Any, path: Path, field: str) -> None:
    if not isinstance(value, dict) or not value.get("code") or not value.get("origin"):
        raise BridgeContractVerificationError(
            f"{path} {field} is an incomplete structured error"
        )


def validate_fixture(path: Path, expected_fingerprint: str, protocol_version: int = 1) -> None:
    try:
        payload = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as error:
        raise BridgeContractVerificationError(f"invalid fixture {path}: {error}") from error
    if not isinstance(payload, dict):
        raise BridgeContractVerificationError(f"fixture {path} must be a JSON object")
    if payload.get("protocolVersion") != protocol_version:
        raise BridgeContractVerificationError(f"fixture {path} has the wrong protocolVersion")
    if payload.get("schemaFingerprint") != expected_fingerprint:
        raise BridgeContractVerificationError(f"fixture {path} has a stale schemaFingerprint")
    nested_fingerprints = _nested_values(payload, "schemaFingerprint")
    if any(value != expected_fingerprint for value in nested_fingerprints):
        raise BridgeContractVerificationError(f"fixture {path} has a stale nested schemaFingerprint")
    if not isinstance(payload.get("requestId"), str) or not payload["requestId"].strip():
        raise BridgeContractVerificationError(f"fixture {path} has no requestId")
    _validate_trace_context(payload.get("traceContext"), path)

    if path.name.endswith(".request.json"):
        if "deadlineUnixMs" not in payload:
            raise BridgeContractVerificationError(f"fixture {path} has no deadlineUnixMs")
        kind = _envelope_kind(payload, REQUEST_KINDS, path)
        if kind == "execute":
            execute = payload[kind]
            if not isinstance(execute, dict):
                raise BridgeContractVerificationError(f"fixture {path} execute must be an object")
            operation = _envelope_kind(execute, frozenset(execute.keys()), path)
            _validate_execute_request_semantics(payload, execute, operation, path)
        elif "mutationRef" in payload:
            raise BridgeContractVerificationError(
                f"{path} non-execute request must not contain mutationRef"
            )
        elif "profileContentLease" in payload:
            raise BridgeContractVerificationError(
                f"{path} non-execute request must not contain profileContentLease"
            )
        return
    if path.name.endswith(".response.json"):
        if "completedUnixMs" not in payload:
            raise BridgeContractVerificationError(f"fixture {path} has no completedUnixMs")
        kind = _envelope_kind(payload, RESPONSE_KINDS, path)
        if kind == "error":
            _validate_structured_error(payload[kind], path, "error")
        elif kind == "execute":
            execute = payload[kind]
            if not isinstance(execute, dict):
                raise BridgeContractVerificationError(f"fixture {path} execute must be an object")
            _envelope_kind(execute, frozenset(execute.keys()), path)
        return
    raise BridgeContractVerificationError(
        f"fixture {path} must end with .request.json or .response.json"
    )


def _validate_trace_context(value: Any, path: Path) -> None:
    if value is None:
        return
    if not isinstance(value, dict) or set(value) - {"traceparent", "tracestate"}:
        raise BridgeContractVerificationError(f"fixture {path} has an invalid traceContext shape")
    traceparent = value.get("traceparent")
    if not isinstance(traceparent, str):
        raise BridgeContractVerificationError(f"fixture {path} has no traceContext.traceparent")
    match = TRACEPARENT_PATTERN.fullmatch(traceparent)
    if match is None or match.group(1) == "0" * 32 or match.group(2) == "0" * 16:
        raise BridgeContractVerificationError(f"fixture {path} has an invalid W3C traceparent")

    if "tracestate" not in value:
        return
    tracestate = value["tracestate"]
    if not isinstance(tracestate, str) or not tracestate or len(tracestate) > 512 or not tracestate.isascii():
        raise BridgeContractVerificationError(f"fixture {path} has an invalid W3C tracestate")
    members = tracestate.split(",")
    if len(members) > 32:
        raise BridgeContractVerificationError(f"fixture {path} has too many W3C tracestate members")
    seen_keys: set[str] = set()
    for member in members:
        if member.count("=") != 1:
            raise BridgeContractVerificationError(f"fixture {path} has an invalid W3C tracestate member")
        key, member_value = member.split("=", 1)
        key = key.strip()
        member_value = member_value.strip()
        if (
            TRACESTATE_KEY_PATTERN.fullmatch(key) is None
            or key in seen_keys
            or not member_value
            or len(member_value) > 256
            or any(character in ",=" or not 0x20 <= ord(character) <= 0x7E for character in member_value)
        ):
            raise BridgeContractVerificationError(f"fixture {path} has an invalid W3C tracestate member")
        seen_keys.add(key)


def fixture_files(testdata: Path) -> tuple[Path, ...]:
    files = tuple(sorted(testdata.rglob("*.json")))
    if not files:
        raise BridgeContractVerificationError(f"no canonical fixtures found under {testdata}")
    return files


def validate_fixture_trace_correlation(fixtures: Iterable[Path]) -> None:
    requests: dict[str, dict[str, Any]] = {}
    responses: dict[str, dict[str, Any]] = {}
    for path in fixtures:
        payload = json.loads(path.read_text(encoding="utf-8"))
        request_id = payload["requestId"]
        if path.name.endswith(".request.json"):
            requests[request_id] = payload
        elif path.name.endswith(".response.json"):
            responses[request_id] = payload
    for request_id in sorted(requests.keys() & responses.keys()):
        request_context = requests[request_id].get("traceContext")
        response_context = responses[request_id].get("traceContext")
        if (request_context is None) != (response_context is None):
            raise BridgeContractVerificationError(
                f"paired fixtures for {request_id} do not preserve traceContext presence"
            )
        if request_context is None:
            continue
        request_trace_id = TRACEPARENT_PATTERN.fullmatch(request_context["traceparent"]).group(1)
        response_trace_id = TRACEPARENT_PATTERN.fullmatch(response_context["traceparent"]).group(1)
        if request_trace_id != response_trace_id:
            raise BridgeContractVerificationError(
                f"paired fixtures for {request_id} do not preserve the W3C trace ID"
            )


def _paired_fixtures(
    fixtures: Iterable[Path],
) -> tuple[dict[str, tuple[Path, dict[str, Any]]], dict[str, tuple[Path, dict[str, Any]]]]:
    requests: dict[str, tuple[Path, dict[str, Any]]] = {}
    responses: dict[str, tuple[Path, dict[str, Any]]] = {}
    for path in fixtures:
        payload = json.loads(path.read_text(encoding="utf-8"))
        request_id = payload["requestId"]
        target = requests if path.name.endswith(".request.json") else responses
        if request_id in target:
            raise BridgeContractVerificationError(
                f"duplicate {'request' if target is requests else 'response'} fixture for {request_id}"
            )
        target[request_id] = (path, payload)
    return requests, responses


def _runtime_evidence_items(operation: str, request: dict[str, Any]) -> list[Any]:
    field = "samples" if operation == "reportMetricSamples" else "observations"
    items = request.get(field)
    if not isinstance(items, list):
        return []
    return items


def _validate_runtime_evidence_pair(
    operation: str,
    request: Any,
    response: Any,
    request_path: Path,
    response_path: Path,
) -> None:
    if not isinstance(request, dict) or not isinstance(response, dict):
        raise BridgeContractVerificationError(
            f"paired {operation} fixtures must be objects"
        )
    _validate_runtime_evidence_request(operation, request, request_path)
    allowed = {
        "evidenceBatchId",
        "runtimeConfig",
        "acceptedCount",
        "ignoredCount",
        "duplicateCount",
        "provenance",
    }
    if operation == "reportMetricSamples":
        allowed |= {
            "executableRouteChanged",
            "committedStateVersion",
            "committedUnixSeconds",
            "nextDecisionExpiryUnixSeconds",
        }
    receipt_only = operation == "reportRuntimeObservations" and request.get("receiptOnly", False)
    if receipt_only:
        allowed = (allowed - {"runtimeConfig"}) | {"receipt"}
    projection_field = "receipt" if receipt_only else "runtimeConfig"
    required = {"evidenceBatchId", projection_field, "acceptedCount", "provenance"}
    if operation == "reportMetricSamples":
        required |= {"executableRouteChanged", "committedStateVersion"}
    if not required.issubset(response) or set(response) - allowed:
        raise BridgeContractVerificationError(
            f"{response_path} execute.{operation} response is incomplete"
        )
    if response["evidenceBatchId"] != request["evidenceBatchId"]:
        raise BridgeContractVerificationError(
            f"{response_path} execute.{operation} changed evidenceBatchId"
        )
    if response["provenance"] != request["provenance"]:
        raise BridgeContractVerificationError(
            f"{response_path} execute.{operation} changed provenance"
        )
    items = _runtime_evidence_items(operation, request)
    counts = []
    for field in ("acceptedCount", "ignoredCount", "duplicateCount"):
        count = _integer(
            response.get(field, 0), f"execute.{operation}.{field}", response_path
        )
        if count < 0 or count > 0xFFFFFFFF:
            raise BridgeContractVerificationError(
                f"{response_path} execute.{operation}.{field} is out of range"
            )
        counts.append(count)
    if sum(counts) != len(items):
        raise BridgeContractVerificationError(
            f"{response_path} execute.{operation} count sum does not match item count"
        )
    runtime = response[projection_field]
    if not isinstance(runtime, dict) or runtime.get("profileId") != request["profileId"]:
        raise BridgeContractVerificationError(
            f"{response_path} execute.{operation} {projection_field} profile does not match"
        )
    if receipt_only and set(runtime) != {"profileId", "committedStateVersion"}:
        raise BridgeContractVerificationError(f"{response_path} observation receipt fields differ")
    version_field = "committedStateVersion" if receipt_only else "stateVersion"
    runtime_state = _validate_state_version(
        runtime.get(version_field),
        response_path,
        f"execute.{operation}.{projection_field}.{version_field}",
    )
    source_state = request["provenance"]["tunnelArtifact"]["sourceStateVersion"]
    if (
        source_state["lineage"] != runtime_state["lineage"]
        or _integer(
            source_state["generation"],
            f"execute.{operation}.provenance.tunnelArtifact.sourceStateVersion.generation",
            request_path,
            positive=True,
        )
        > _integer(
            runtime_state["generation"],
            f"execute.{operation}.runtimeConfig.stateVersion.generation",
            response_path,
            positive=True,
        )
    ):
        raise BridgeContractVerificationError(
            f"{response_path} execute.{operation} provenance is outside the Core snapshot"
        )
    if receipt_only:
        return
    policy = runtime.get("runtimePolicy")
    if not isinstance(policy, dict) or policy.get("profileId") != request["profileId"]:
        raise BridgeContractVerificationError(
            f"{response_path} execute.{operation} runtime policy profile does not match"
        )
    if operation == "reportMetricSamples":
        if not isinstance(response.get("executableRouteChanged"), bool):
            raise BridgeContractVerificationError(
                f"{response_path} execute.reportMetricSamples executableRouteChanged must be boolean"
            )
        committed_state = _validate_state_version(
            response.get("committedStateVersion"),
            response_path,
            "execute.reportMetricSamples.committedStateVersion",
        )
        if committed_state != runtime_state:
            raise BridgeContractVerificationError(
                f"{response_path} execute.reportMetricSamples StateVersion values disagree"
            )
        committed = 0
        if "committedUnixSeconds" in response:
            committed = _integer(
                response["committedUnixSeconds"],
                "execute.reportMetricSamples.committedUnixSeconds",
                response_path,
                positive=True,
            )
        if "nextDecisionExpiryUnixSeconds" in response:
            expiry = _integer(
                response["nextDecisionExpiryUnixSeconds"],
                "execute.reportMetricSamples.nextDecisionExpiryUnixSeconds",
                response_path,
                positive=True,
            )
            if committed and expiry <= committed:
                raise BridgeContractVerificationError(
                    f"{response_path} execute.reportMetricSamples next expiry does not follow commit"
                )


def _path_in(paths: Any, expected: Any) -> bool:
    return isinstance(paths, list) and any(path == expected for path in paths)


def _validate_tunnel_artifact_host_execution_capability(
    value: Any,
    path: Path,
    field: str,
) -> dict[str, Any]:
    expected_fields = {
        "capabilityId",
        "revision",
        "platform",
        "ingressMode",
        "tun",
        "routeAutoDetectInterface",
        "ruleSetPolicy",
        "ownerRuleResolution",
    }
    if not isinstance(value, dict) or set(value) != expected_fields:
        raise BridgeContractVerificationError(
            f"{path} {field} host execution capability is incomplete"
        )
    capability_id = value.get("capabilityId")
    if (
        not isinstance(capability_id, str)
        or re.fullmatch(r"[a-z0-9]+(?:[._-][a-z0-9]+)*", capability_id) is None
        or len(capability_id) > 128
    ):
        raise BridgeContractVerificationError(
            f"{path} {field} host execution capability ID is invalid"
        )
    revision = _integer(value.get("revision"), f"{field}.revision", path, positive=True)
    if revision > 0xFFFFFFFF:
        raise BridgeContractVerificationError(
            f"{path} {field} host execution capability revision is out of range"
        )
    if value.get("platform") not in {
        "PLATFORM_ANDROID",
        "PLATFORM_LINUX",
        "PLATFORM_MACOS",
        "PLATFORM_WINDOWS",
    }:
        raise BridgeContractVerificationError(
            f"{path} {field} host execution capability platform is unsupported"
        )
    if value.get("ingressMode") != "TUNNEL_ARTIFACT_INGRESS_MODE_TUN":
        raise BridgeContractVerificationError(
            f"{path} {field} host execution capability ingress mode is unsupported"
        )
    if value.get("ruleSetPolicy") not in {
        "TUNNEL_ARTIFACT_RULE_SET_POLICY_SELF_CONTAINED",
        "TUNNEL_ARTIFACT_RULE_SET_POLICY_ENGINE_MANAGED_REMOTE",
    }:
        raise BridgeContractVerificationError(
            f"{path} {field} host execution capability rule-set policy is unsupported"
        )
    if value.get("ownerRuleResolution") not in {
        "TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNAVAILABLE",
        "TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_PROCESS_AND_UID",
    }:
        raise BridgeContractVerificationError(
            f"{path} {field} host execution capability owner-rule resolution is unsupported"
        )
    if not isinstance(value.get("routeAutoDetectInterface"), bool):
        raise BridgeContractVerificationError(
            f"{path} {field} host execution capability route policy is incomplete"
        )

    tun = value.get("tun")
    expected_tun_fields = {
        "addresses",
        "mtu",
        "dnsCaptureMode",
        "dnsAddresses",
        "autoRoute",
        "strictRoute",
        "stack",
    }
    if not isinstance(tun, dict) or set(tun) != expected_tun_fields:
        raise BridgeContractVerificationError(
            f"{path} {field} host execution capability TUN policy is incomplete"
        )
    if tun.get("dnsCaptureMode") != "TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_HIJACK":
        raise BridgeContractVerificationError(
            f"{path} {field} host execution capability DNS mode is unsupported"
        )
    if tun.get("stack") not in {"system", "gvisor", "mixed"}:
        raise BridgeContractVerificationError(
            f"{path} {field} host execution capability TUN stack is unsupported"
        )
    if not isinstance(tun.get("autoRoute"), bool) or not isinstance(
        tun.get("strictRoute"), bool
    ):
        raise BridgeContractVerificationError(
            f"{path} {field} host execution capability route flags are incomplete"
        )
    if tun["strictRoute"] and not tun["autoRoute"]:
        raise BridgeContractVerificationError(
            f"{path} {field} host execution capability strict route requires auto route"
        )
    mtu = _integer(tun.get("mtu"), f"{field}.tun.mtu", path, positive=True)
    if mtu < 576 or mtu > 65535:
        raise BridgeContractVerificationError(
            f"{path} {field} host execution capability MTU is out of range"
        )

    raw_addresses = tun.get("addresses")
    raw_dns_addresses = tun.get("dnsAddresses")
    if (
        not isinstance(raw_addresses, list)
        or not 1 <= len(raw_addresses) <= 8
        or not isinstance(raw_dns_addresses, list)
        or not 1 <= len(raw_dns_addresses) <= 8
        or any(not isinstance(item, str) for item in raw_addresses)
        or any(not isinstance(item, str) for item in raw_dns_addresses)
        or len(set(raw_addresses)) != len(raw_addresses)
        or len(set(raw_dns_addresses)) != len(raw_dns_addresses)
    ):
        raise BridgeContractVerificationError(
            f"{path} {field} host execution capability addresses are invalid"
        )
    try:
        addresses = [ipaddress.ip_interface(item) for item in raw_addresses]
        dns_addresses = [ipaddress.ip_address(item) for item in raw_dns_addresses]
    except (TypeError, ValueError) as error:
        raise BridgeContractVerificationError(
            f"{path} {field} host execution capability address is invalid"
        ) from error
    if any(address.version == 6 for address in addresses) and mtu < 1280:
        raise BridgeContractVerificationError(
            f"{path} {field} host execution capability IPv6 MTU is too small"
        )
    if any(
        not any(
            dns.version == address.version and dns in address.network
            for address in addresses
        )
        for dns in dns_addresses
    ):
        raise BridgeContractVerificationError(
            f"{path} {field} host execution capability DNS address is outside its TUN"
        )
    return value


def _validate_plan_runtime_paths_pair(
    request: Any,
    response: Any,
    request_path: Path,
    response_path: Path,
) -> None:
    if not isinstance(request, dict) or not isinstance(response, dict):
        raise BridgeContractVerificationError("paired planRuntimePaths fixtures must be objects")
    _validate_plan_runtime_paths_request(request, request_path)
    required = {
        "profileId", "sourceStateVersion", "paths", "source", "matchKey", "probePolicy",
        "primary", "hedgeDelayMs", "confidenceBps", "reasonCode", "validUntilUnixMs",
        "routePlanGeneration", "graphGeneration", "graphSha256", "policySha256",
        "eligibleCandidateCount", "networkContextId",
    }
    allowed = required | {"secondary"}
    if not required.issubset(response) or set(response) - allowed:
        raise BridgeContractVerificationError(
            f"{response_path} execute.planRuntimePaths response is incomplete"
        )
    context = request["context"]
    if response["profileId"] != context["profileId"]:
        raise BridgeContractVerificationError(
            f"{response_path} execute.planRuntimePaths profileId does not echo context"
        )
    source_state = _validate_state_version(
        response["sourceStateVersion"],
        response_path,
        "execute.planRuntimePaths.sourceStateVersion",
    )
    if source_state != context["expectedStateVersion"]:
        raise BridgeContractVerificationError(
            f"{response_path} execute.planRuntimePaths source StateVersion does not echo context"
        )
    paths = response["paths"]
    if not isinstance(paths, list) or not 1 <= len(paths) <= 8:
        raise BridgeContractVerificationError(
            f"{response_path} execute.planRuntimePaths.paths must contain 1-8 candidates"
        )
    canonical_paths: list[tuple[str, str]] = []
    for index, path in enumerate(paths):
        _validate_path_ref(path, response_path, f"execute.planRuntimePaths.paths[{index}]")
        canonical_paths.append((path["type"], path.get("name", "")))
    if len(set(canonical_paths)) != len(canonical_paths):
        raise BridgeContractVerificationError(
            f"{response_path} execute.planRuntimePaths paths contain duplicates"
        )
    _validate_path_ref(response["primary"], response_path, "execute.planRuntimePaths.primary")
    if response["primary"] != paths[0]:
        raise BridgeContractVerificationError(
            f"{response_path} execute.planRuntimePaths primary is not paths[0]"
        )
    hedge_delay = _integer(
        response["hedgeDelayMs"], "execute.planRuntimePaths.hedgeDelayMs", response_path
    )
    secondary = response.get("secondary")
    if secondary is None:
        if hedge_delay != 0:
            raise BridgeContractVerificationError(
                f"{response_path} execute.planRuntimePaths hedge exists without secondary"
            )
    else:
        _validate_path_ref(secondary, response_path, "execute.planRuntimePaths.secondary")
        if len(paths) < 2 or secondary != paths[1] or not 1 <= hedge_delay <= 2000:
            raise BridgeContractVerificationError(
                f"{response_path} execute.planRuntimePaths secondary/hedge is inconsistent"
            )
    confidence = _integer(
        response["confidenceBps"], "execute.planRuntimePaths.confidenceBps", response_path
    )
    eligible = _integer(
        response["eligibleCandidateCount"],
        "execute.planRuntimePaths.eligibleCandidateCount",
        response_path,
        positive=True,
    )
    if confidence > 10_000 or not len(paths) <= eligible <= 256:
        raise BridgeContractVerificationError(
            f"{response_path} execute.planRuntimePaths confidence or eligible count is invalid"
        )
    for field in ("routePlanGeneration", "graphGeneration", "validUntilUnixMs"):
        _integer(response[field], f"execute.planRuntimePaths.{field}", response_path, positive=True)
    for field in ("graphSha256", "policySha256"):
        if not isinstance(response[field], str) or FINGERPRINT_PATTERN.fullmatch(response[field]) is None:
            raise BridgeContractVerificationError(
                f"{response_path} execute.planRuntimePaths.{field} is not canonical SHA-256"
            )
    _require_nonempty_string(
        response["networkContextId"], response_path, "execute.planRuntimePaths.networkContextId"
    )
    if response["reasonCode"] not in {
        "ROUTE_PLAN_REASON_CODE_FIXED_PATH",
        "ROUTE_PLAN_REASON_CODE_ONLY_ELIGIBLE_PATH",
        "ROUTE_PLAN_REASON_CODE_HIGHEST_WEIGHTED_SCORE",
        "ROUTE_PLAN_REASON_CODE_PREFERENCE_TIE_BREAK",
        "ROUTE_PLAN_REASON_CODE_PREVIOUS_PLAN_HYSTERESIS",
    }:
        raise BridgeContractVerificationError(
            f"{response_path} execute.planRuntimePaths reasonCode is unsupported"
        )
    source = response["source"]
    if source not in {
        "RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY",
        "RUNTIME_PATH_PLAN_SOURCE_AVAILABLE_PATHS",
        "RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY_FIXED",
        "RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY",
    }:
        raise BridgeContractVerificationError(
            f"{response_path} execute.planRuntimePaths source is unspecified or unsupported"
        )
    match_key = response["matchKey"]
    if (
        not isinstance(match_key, dict)
        or match_key.get("kind") not in RUNTIME_MATCH_KINDS
        or not isinstance(match_key.get("value"), str)
        or not match_key["value"].strip()
    ):
        raise BridgeContractVerificationError(
            f"{response_path} execute.planRuntimePaths matchKey is invalid"
        )
    probe = response["probePolicy"]
    if not isinstance(probe, dict) or set(probe) != {
        "enabled", "logLevel", "suspectThreshold", "probeTimeoutMs", "probeExpected"
    } or not isinstance(probe["enabled"], bool) or probe["logLevel"] not in RUNTIME_LOG_LEVELS:
        raise BridgeContractVerificationError(
            f"{response_path} execute.planRuntimePaths probePolicy is invalid"
        )
    suspect = _integer(
        probe["suspectThreshold"], "execute.planRuntimePaths.probePolicy.suspectThreshold",
        response_path, positive=True,
    )
    timeout = _integer(
        probe["probeTimeoutMs"], "execute.planRuntimePaths.probePolicy.probeTimeoutMs",
        response_path, positive=True,
    )
    _require_nonempty_string(
        probe["probeExpected"], response_path, "execute.planRuntimePaths.probePolicy.probeExpected"
    )
    if suspect > 10 or not 1_000 <= timeout <= 30_000:
        raise BridgeContractVerificationError(
            f"{response_path} execute.planRuntimePaths probePolicy bounds are invalid"
        )


def _validate_get_profile_content_pair(
    request: Any,
    response: Any,
    request_path: Path,
    response_path: Path,
) -> None:
    response_fields = {
        "profileId",
        "contentSha256",
        "contentSizeBytes",
        "content",
        "stateVersion",
    }
    request = _validate_get_profile_content_request(request, request_path)
    if not isinstance(response, dict) or set(response) != response_fields:
        raise BridgeContractVerificationError(
            f"{response_path} execute.getProfileContent response is incomplete"
        )
    profile_id = request["profileId"]
    expected_hash = request["expectedContentSha256"]
    if response["profileId"] != profile_id or response["contentSha256"] != expected_hash:
        raise BridgeContractVerificationError(
            f"{response_path} execute.getProfileContent changed its profile or content fence"
        )
    content = response["content"]
    if not isinstance(content, str):
        raise BridgeContractVerificationError(
            f"{response_path} execute.getProfileContent content must be UTF-8 text"
        )
    try:
        raw = content.encode("utf-8")
    except UnicodeEncodeError as error:
        raise BridgeContractVerificationError(
            f"{response_path} execute.getProfileContent content is not valid UTF-8"
        ) from error
    size = _integer(
        response["contentSizeBytes"],
        "execute.getProfileContent.contentSizeBytes",
        response_path,
    )
    if size != len(raw) or size > MAX_PROFILE_CONTENT_BYTES:
        raise BridgeContractVerificationError(
            f"{response_path} execute.getProfileContent byte size is inconsistent"
        )
    if _sha256_fingerprint(raw) != expected_hash:
        raise BridgeContractVerificationError(
            f"{response_path} execute.getProfileContent SHA-256 is inconsistent"
        )
    _validate_state_version(
        response["stateVersion"],
        response_path,
        "execute.getProfileContent.stateVersion",
    )


def _validate_get_profile_detail_pair(
    request: Any,
    response: Any,
    request_path: Path,
    response_path: Path,
) -> None:
    request = _validate_get_profile_detail_request(request, request_path)
    response = _require_exact_object_keys(
        response,
        response_path,
        "execute.getProfileDetail",
        frozenset(("profile", "updatedUnixSeconds", "stateVersion")),
    )
    profile = response["profile"]
    required_profile_fields = {
        "id",
        "sourceName",
        "configHash",
        "engine",
        "contentSizeBytes",
        "contentSha256",
    }
    allowed_profile_fields = required_profile_fields | {
        "nodes",
        "proxyGroups",
        "rules",
        "warnings",
    }
    if (
        not isinstance(profile, dict)
        or not required_profile_fields.issubset(profile)
        or set(profile) - allowed_profile_fields
    ):
        raise BridgeContractVerificationError(
            f"{response_path} execute.getProfileDetail.profile is incomplete"
        )
    if (
        profile["id"] != request["profileId"]
        or profile["contentSha256"] != request["expectedContentSha256"]
    ):
        raise BridgeContractVerificationError(
            f"{response_path} execute.getProfileDetail changed its profile or content fence"
        )
    for field in ("sourceName", "configHash", "engine"):
        _require_nonempty_string(
            profile[field],
            response_path,
            f"execute.getProfileDetail.profile.{field}",
        )
    size = _integer(
        profile["contentSizeBytes"],
        "execute.getProfileDetail.profile.contentSizeBytes",
        response_path,
        positive=True,
    )
    if (
        size > MAX_PROFILE_CONTENT_BYTES
        or not isinstance(profile["contentSha256"], str)
        or FINGERPRINT_PATTERN.fullmatch(profile["contentSha256"]) is None
    ):
        raise BridgeContractVerificationError(
            f"{response_path} execute.getProfileDetail profile descriptor is invalid"
        )
    for field in ("nodes", "proxyGroups", "rules", "warnings"):
        if field in profile and not isinstance(profile[field], list):
            raise BridgeContractVerificationError(
                f"{response_path} execute.getProfileDetail.profile.{field} must be a list"
            )
    if _integer(
        response["updatedUnixSeconds"],
        "execute.getProfileDetail.updatedUnixSeconds",
        response_path,
    ) < 0:
        raise BridgeContractVerificationError(
            f"{response_path} execute.getProfileDetail.updatedUnixSeconds is negative"
        )
    state_version = _validate_state_version(
        response["stateVersion"],
        response_path,
        "execute.getProfileDetail.stateVersion",
    )
    minimum = request.get("minimumStateVersion")
    if minimum is not None and (
        state_version["lineage"] != minimum["lineage"]
        or _integer(
            state_version["generation"],
            "execute.getProfileDetail.stateVersion.generation",
            response_path,
            positive=True,
        )
        < _integer(
            minimum["generation"],
            "execute.getProfileDetail.minimumStateVersion.generation",
            request_path,
            positive=True,
        )
    ):
        raise BridgeContractVerificationError(
            f"{response_path} execute.getProfileDetail does not cover its minimum StateVersion"
        )


def _validate_put_profile_content_pair(
    request: Any,
    response: Any,
    request_path: Path,
    response_path: Path,
) -> None:
    validated = _validate_put_profile_content_request(request, request_path)
    result = _require_exact_object_keys(
        response,
        response_path,
        "execute.putProfileContent",
        frozenset(("lease", "state", "bytesReceived", "replayed")),
    )
    response_lease = _validate_profile_content_lease(
        result["lease"], response_path, "execute.putProfileContent.lease"
    )
    if response_lease != validated["lease"]:
        raise BridgeContractVerificationError(
            f"{response_path} execute.putProfileContent changed its exact lease"
        )
    state = result["state"]
    if state not in {
        "PUT_PROFILE_CONTENT_STATE_UPLOADING",
        "PUT_PROFILE_CONTENT_STATE_COMPLETE",
        "PUT_PROFILE_CONTENT_STATE_RELEASED",
    }:
        raise BridgeContractVerificationError(
            f"{response_path} execute.putProfileContent.state is unsupported"
        )
    received = _integer(
        result["bytesReceived"],
        "execute.putProfileContent.bytesReceived",
        response_path,
    )
    size = response_lease["descriptor"]["contentSizeBytes"]
    if received < 0 or received > size:
        raise BridgeContractVerificationError(
            f"{response_path} execute.putProfileContent.bytesReceived exceeds its descriptor"
        )
    if not isinstance(result["replayed"], bool):
        raise BridgeContractVerificationError(
            f"{response_path} execute.putProfileContent.replayed must be boolean"
        )
    action = validated["action"]
    if action == "begin" and (
        state != "PUT_PROFILE_CONTENT_STATE_UPLOADING" or received != 0
    ):
        raise BridgeContractVerificationError(
            f"{response_path} execute.putProfileContent begin must start at zero"
        )
    if action == "append" and received < validated["bytesEnd"]:
        raise BridgeContractVerificationError(
            f"{response_path} execute.putProfileContent append did not acknowledge its chunk"
        )
    if action == "finalize" and (
        state != "PUT_PROFILE_CONTENT_STATE_COMPLETE" or received != size
    ):
        raise BridgeContractVerificationError(
            f"{response_path} execute.putProfileContent finalize is not complete"
        )
    if action == "release" and state != "PUT_PROFILE_CONTENT_STATE_RELEASED":
        raise BridgeContractVerificationError(
            f"{response_path} execute.putProfileContent release is not released"
        )


def _validate_execute_pair(
    request_path: Path,
    request: dict[str, Any],
    response_path: Path,
    response: dict[str, Any],
) -> None:
    request_execute = request["execute"]
    response_execute = response["execute"]
    request_operation = _envelope_kind(
        request_execute, frozenset(request_execute.keys()), request_path
    )
    response_operation = _envelope_kind(
        response_execute, frozenset(response_execute.keys()), response_path
    )
    if response_operation != request_operation:
        raise BridgeContractVerificationError(
            f"paired fixtures for {request['requestId']} changed execute operation "
            f"from {request_operation} to {response_operation}"
        )

    if request_operation in {"importProfile", "saveProfile"}:
        _validate_import_or_save_profile_request(
            request,
            request_operation,
            request_execute[request_operation],
            request_path,
        )
    elif request_operation == "previewProfileArtifact":
        _validate_preview_profile_artifact_request(
            request,
            request_execute[request_operation],
            request_path,
        )

    if request_operation in SCOPED_CACHE_OPERATIONS:
        _validate_scoped_cache_pair(request_operation, request, response, request_path, response_path)
        return
    if request_operation == "readLiveSelectorGroups":
        _validate_live_selector_response(response_execute[response_operation], response_path)
        return
    if request_operation in {"readEnhancementGrantChoices", "previewEnhancementGrant", "confirmEnhancementGrant", "revokeEnhancementGrant", "readEnhancementGrants"}:
        _validate_enhancement_grant_pair(request_operation, request, response, request_path, response_path)
        return

    if request_operation in {"initializeCore", "flushCore", "closeCore"}:
        _validate_core_lifecycle_pair(
            request_operation,
            request_execute[request_operation],
            response_execute[response_operation],
            request_path,
            response_path,
        )
        return

    if request_operation == "redactText":
        _validate_redact_text_pair(
            request_execute[request_operation],
            response_execute[response_operation],
            request_path,
            response_path,
        )
        return

    if request_operation in {"reportMetricSamples", "reportRuntimeObservations"}:
        _validate_runtime_evidence_pair(
            request_operation,
            request_execute[request_operation],
            response_execute[response_operation],
            request_path,
            response_path,
        )
        return

    if request_operation == "listRuntimeObservations":
        _validate_list_runtime_observations_pair(
            request_execute[request_operation],
            response_execute[response_operation],
            request_path,
            response_path,
        )
        return
    if request_operation == "listRuntimeMetricSamples":
        _validate_list_runtime_metric_samples_pair(
            request_execute[request_operation],
            response_execute[response_operation],
            request_path,
            response_path,
        )
        return
    if request_operation == "listRuntimeChanges":
        _validate_list_runtime_changes_pair(
            request_execute[request_operation],
            response_execute[response_operation],
            request_path,
            response_path,
        )
        return

    if request_operation == "planRuntimePaths":
        _validate_plan_runtime_paths_pair(
            request_execute[request_operation],
            response_execute[response_operation],
            request_path,
            response_path,
        )
        return

    if request_operation == "getProfileContent":
        _validate_get_profile_content_pair(
            request_execute[request_operation],
            response_execute[response_operation],
            request_path,
            response_path,
        )
        return

    if request_operation == "getProfileDetail":
        _validate_get_profile_detail_pair(
            request_execute[request_operation],
            response_execute[response_operation],
            request_path,
            response_path,
        )
        return

    if request_operation == "putProfileContent":
        _validate_put_profile_content_pair(
            request_execute[request_operation],
            response_execute[response_operation],
            request_path,
            response_path,
        )
        return

    if request_operation in {"reportUiHeartbeat", "reportUiSessionEnd"}:
        _validate_ui_telemetry_pair(
            request_operation,
            request_execute[request_operation],
            response_execute[response_operation],
            response_path,
        )
        return

    if request_operation == "probePaths":
        _validate_probe_paths_pair(
            request_execute[request_operation],
            response_execute[response_operation],
            response_path,
        )
        return

    if request_operation in ACTIVITY_REQUEST_OPERATIONS:
        _validate_activity_pair(
            request_operation,
            request_execute[request_operation],
            response_execute[response_operation],
            request_path,
            response_path,
        )
        return

    if request_operation == "getTunnelStatus":
        request_body = request_execute[request_operation]
        response_body = response_execute[response_operation]
        if request_body != {}:
            raise BridgeContractVerificationError(
                f"{request_path} execute.getTunnelStatus must be an empty object"
            )
        _validate_tunnel_status_snapshot(
            response_body,
            response_path,
            "execute.getTunnelStatus",
        )
        return

    if request_operation == "getHostSnapshot":
        _validate_host_snapshot_pair(
            request_execute[request_operation],
            response_execute[response_operation],
            request_path,
            response_path,
        )
        return

    if request_operation == "getHostDiagnostics":
        request_body = request_execute[request_operation]
        response_body = response_execute[response_operation]
        if request_body != {}:
            raise BridgeContractVerificationError(
                f"{request_path} execute.getHostDiagnostics must be an empty object"
            )
        if not isinstance(response_body, dict) or set(response_body) != {"diagnostics"}:
            raise BridgeContractVerificationError(
                f"{response_path} execute.getHostDiagnostics must contain only diagnostics"
            )
        diagnostics = response_body["diagnostics"]
        allowed_fields = {
            "app",
            "ui",
            "observedUnixMs",
            "collectionIssues",
            "android",
        }
        if not isinstance(diagnostics, dict) or set(diagnostics) - allowed_fields:
            raise BridgeContractVerificationError(
                f"{response_path} execute.getHostDiagnostics.diagnostics must contain only typed presence-aware sections"
            )
        for section in ("app", "ui", "android"):
            if section in diagnostics and not isinstance(diagnostics[section], dict):
                raise BridgeContractVerificationError(
                    f"{response_path} execute.getHostDiagnostics.diagnostics.{section} must be an object"
                )
        ui = diagnostics.get("ui")
        if isinstance(ui, dict):
            allowed_ui_fields = {
                "currentSession",
                "currentFrames",
                "currentInput",
                "previousSession",
                "previousFrames",
                "previousInput",
                "watchdog",
                "telemetryOwner",
            }
            if set(ui) - allowed_ui_fields:
                raise BridgeContractVerificationError(
                    f"{response_path} execute.getHostDiagnostics.diagnostics.ui contains unsupported fields"
                )
            telemetry_owner = ui.get("telemetryOwner")
            if telemetry_owner is not None:
                owner_field = (
                    "execute.getHostDiagnostics.diagnostics.ui.telemetryOwner"
                )
                counter_fields = {
                    "acceptedCount",
                    "rejectedCount",
                    "startTimeoutCount",
                    "runningTimeoutCount",
                    "lateCompletionCount",
                    "laneRotationCount",
                    "laneExhaustionCount",
                    "terminalCallbackErrorCount",
                }
                allowed_owner_fields = {
                    "state",
                    "ownerGeneration",
                    "activeClaimId",
                    "lastTerminal",
                    *counter_fields,
                }
                if (
                    not isinstance(telemetry_owner, dict)
                    or set(telemetry_owner) - allowed_owner_fields
                    or telemetry_owner.get("state")
                    not in {
                        "UI_TELEMETRY_OWNER_STATE_OPEN",
                        "UI_TELEMETRY_OWNER_STATE_POISONED",
                        "UI_TELEMETRY_OWNER_STATE_CLOSED",
                    }
                ):
                    raise BridgeContractVerificationError(
                        f"{response_path} {owner_field} is malformed"
                    )
                _integer(
                    telemetry_owner.get("ownerGeneration"),
                    f"{owner_field}.ownerGeneration",
                    response_path,
                    positive=True,
                )
                if "activeClaimId" in telemetry_owner:
                    _integer(
                        telemetry_owner["activeClaimId"],
                        f"{owner_field}.activeClaimId",
                        response_path,
                        positive=True,
                    )
                last_terminal = telemetry_owner.get("lastTerminal")
                terminal_kinds = {
                    "UI_TELEMETRY_TERMINAL_KIND_SUCCEEDED",
                    "UI_TELEMETRY_TERMINAL_KIND_ACTION_FAILED",
                    "UI_TELEMETRY_TERMINAL_KIND_START_DEADLINE_EXCEEDED",
                    "UI_TELEMETRY_TERMINAL_KIND_RUNNING_DEADLINE_EXCEEDED_OUTCOME_UNKNOWN",
                    "UI_TELEMETRY_TERMINAL_KIND_RUNNING_DEADLINE_UNAVAILABLE_BEFORE_ACTION",
                    "UI_TELEMETRY_TERMINAL_KIND_REJECTED_CAPACITY",
                    "UI_TELEMETRY_TERMINAL_KIND_REJECTED_DEADLINE_LANE",
                    "UI_TELEMETRY_TERMINAL_KIND_REJECTED_EXECUTION_LANE",
                    "UI_TELEMETRY_TERMINAL_KIND_REJECTED_SYNCHRONOUS_EXECUTION",
                    "UI_TELEMETRY_TERMINAL_KIND_REJECTED_OWNER_POISONED",
                    "UI_TELEMETRY_TERMINAL_KIND_REJECTED_OWNER_CLOSED",
                    "UI_TELEMETRY_TERMINAL_KIND_CLOSED_BEFORE_START",
                    "UI_TELEMETRY_TERMINAL_KIND_CLOSED_OUTCOME_UNKNOWN",
                }
                if last_terminal is not None and last_terminal not in terminal_kinds:
                    raise BridgeContractVerificationError(
                        f"{response_path} {owner_field}.lastTerminal is malformed"
                    )
                for counter in counter_fields:
                    if counter in telemetry_owner:
                        parsed = _integer(
                            telemetry_owner[counter],
                            f"{owner_field}.{counter}",
                            response_path,
                        )
                        if parsed < 0:
                            raise BridgeContractVerificationError(
                                f"{response_path} {owner_field}.{counter} must be non-negative"
                            )
        if "observedUnixMs" in diagnostics:
            _integer(
                diagnostics["observedUnixMs"],
                "execute.getHostDiagnostics.diagnostics.observedUnixMs",
                response_path,
            )
        issues = diagnostics.get("collectionIssues", [])
        if not isinstance(issues, list):
            raise BridgeContractVerificationError(
                f"{response_path} execute.getHostDiagnostics.diagnostics.collectionIssues must be a list"
            )
        for index, issue in enumerate(issues):
            issue_field = (
                "execute.getHostDiagnostics.diagnostics.collectionIssues"
                f"[{index}]"
            )
            if not isinstance(issue, dict) or set(issue) != {
                "section",
                "code",
                "message",
                "retryable",
            }:
                raise BridgeContractVerificationError(
                    f"{response_path} {issue_field} is malformed"
                )
            if (
                not isinstance(issue["section"], str)
                or issue["section"] == "HOST_DIAGNOSTIC_SECTION_UNSPECIFIED"
                or not issue["section"].startswith("HOST_DIAGNOSTIC_SECTION_")
                or not isinstance(issue["code"], str)
                or issue["code"] == "ERROR_CODE_UNSPECIFIED"
                or not issue["code"].startswith("ERROR_CODE_")
                or not isinstance(issue["message"], str)
                or not issue["message"].strip()
                or not isinstance(issue["retryable"], bool)
            ):
                raise BridgeContractVerificationError(
                    f"{response_path} {issue_field} is malformed"
                )
        return

    if request_operation == "prepareTunnelArtifact":
        request_body = request_execute[request_operation]
        response_body = response_execute[response_operation]
        if not isinstance(request_body, dict) or not isinstance(response_body, dict):
            raise BridgeContractVerificationError(
                f"paired prepareTunnelArtifact fixtures for {request['requestId']} must be objects"
            )
        minimum = _validate_state_version(
            request_body.get("minimumStateVersion"),
            request_path,
            "execute.prepareTunnelArtifact.minimumStateVersion",
        )
        source = _validate_state_version(
            response_body.get("sourceStateVersion"),
            response_path,
            "execute.prepareTunnelArtifact.sourceStateVersion",
        )
        request_capability = _validate_tunnel_artifact_host_execution_capability(
            request_body.get("hostExecutionCapability"),
            request_path,
            "execute.prepareTunnelArtifact.hostExecutionCapability",
        )
        response_capability = _validate_tunnel_artifact_host_execution_capability(
            response_body.get("hostExecutionCapability"),
            response_path,
            "execute.prepareTunnelArtifact.hostExecutionCapability",
        )
        if response_capability != request_capability:
            raise BridgeContractVerificationError(
                f"{response_path} prepareTunnelArtifact host execution capability "
                "does not echo its request"
            )
        if (
            request_body.get("profileId") != response_body.get("profileId")
            or request_body.get("target") != response_body.get("target")
        ):
            raise BridgeContractVerificationError(
                f"{response_path} prepareTunnelArtifact changed profile or target"
            )
        if (
            source["lineage"] != minimum["lineage"]
            or _integer(source["generation"], "sourceStateVersion.generation", response_path)
            < _integer(minimum["generation"], "minimumStateVersion.generation", request_path)
        ):
            raise BridgeContractVerificationError(
                f"{response_path} prepareTunnelArtifact source does not cover its minimum version"
            )
        config = response_body.get("configYaml")
        config_hash = response_body.get("configHash")
        if not isinstance(config, str) or not config:
            raise BridgeContractVerificationError(
                f"{response_path} prepareTunnelArtifact config is empty"
            )
        if not isinstance(config_hash, str) or re.fullmatch(r"[0-9a-f]{64}", config_hash) is None:
            raise BridgeContractVerificationError(
                f"{response_path} prepareTunnelArtifact config hash is invalid"
            )
        if "validUntilUnixSeconds" in response_body:
            valid_until = _integer(
                response_body["validUntilUnixSeconds"],
                "execute.prepareTunnelArtifact.validUntilUnixSeconds",
                response_path,
            )
            if valid_until < 0:
                raise BridgeContractVerificationError(
                    f"{response_path} prepareTunnelArtifact validUntilUnixSeconds "
                    "must be non-negative"
                )
        return

    if request_operation == "previewProfileArtifact":
        request_body = request_execute[request_operation]
        response_body = response_execute[response_operation]
        if not isinstance(request_body, dict) or not isinstance(response_body, dict):
            raise BridgeContractVerificationError(
                f"paired previewProfileArtifact fixtures for {request['requestId']} must be objects"
            )
        request_descriptor, _ = _validate_preview_profile_artifact_request(
            request,
            request_body,
            request_path,
        )
        response_descriptor = _validate_profile_content_descriptor(
            response_body.get("contentDescriptor"),
            response_path,
            "execute.previewProfileArtifact.contentDescriptor",
        )
        if response_descriptor != request_descriptor:
            raise BridgeContractVerificationError(
                f"{response_path} previewProfileArtifact changed its content descriptor"
            )
        if response_body.get("baseProfileId") != request_body.get("baseProfileId"):
            raise BridgeContractVerificationError(
                f"{response_path} previewProfileArtifact changed its optional base profile"
            )
        minimum = _validate_state_version(
            request_body.get("minimumStateVersion"),
            request_path,
            "execute.previewProfileArtifact.minimumStateVersion",
        )
        source = _validate_state_version(
            response_body.get("sourceStateVersion"),
            response_path,
            "execute.previewProfileArtifact.sourceStateVersion",
        )
        if (
            source["lineage"] != minimum["lineage"]
            or _integer(
                source["generation"],
                "sourceStateVersion.generation",
                response_path,
            )
            < _integer(
                minimum["generation"],
                "minimumStateVersion.generation",
                request_path,
            )
        ):
            raise BridgeContractVerificationError(
                f"{response_path} previewProfileArtifact source does not cover its minimum version"
            )
        if request_body.get("target") != response_body.get("target"):
            raise BridgeContractVerificationError(
                f"{response_path} previewProfileArtifact changed its target"
            )
        request_capability = _validate_tunnel_artifact_host_execution_capability(
            request_body.get("hostExecutionCapability"),
            request_path,
            "execute.previewProfileArtifact.hostExecutionCapability",
        )
        response_capability = _validate_tunnel_artifact_host_execution_capability(
            response_body.get("hostExecutionCapability"),
            response_path,
            "execute.previewProfileArtifact.hostExecutionCapability",
        )
        if response_capability != request_capability:
            raise BridgeContractVerificationError(
                f"{response_path} previewProfileArtifact host capability does not echo its request"
            )
        config = response_body.get("configYaml")
        config_hash = response_body.get("configHash")
        if (
            not isinstance(config, str)
            or not config
            or not isinstance(config_hash, str)
            or re.fullmatch(r"[0-9a-f]{64}", config_hash) is None
        ):
            raise BridgeContractVerificationError(
                f"{response_path} previewProfileArtifact config projection is invalid"
            )
        if "validUntilUnixSeconds" in response_body:
            valid_until = _integer(
                response_body["validUntilUnixSeconds"],
                "execute.previewProfileArtifact.validUntilUnixSeconds",
                response_path,
            )
            if valid_until < 0:
                raise BridgeContractVerificationError(
                    f"{response_path} previewProfileArtifact deadline must be non-negative"
                )
        return

    if request_operation == "reconcileExpiredDecisionCaches":
        _validate_reconcile_expired_decision_caches_pair(
            request_execute[request_operation],
            response_execute[response_operation],
            request_path,
            response_path,
        )
        return

    if request_operation == "adoptLegacyRoutingPolicyAuthority":
        request_ref = _validate_mutation_ref(
            request.get("mutationRef"),
            request_path,
            "mutationRef",
            expected_operation=MUTATION_OPERATIONS[request_operation],
        )
        body = response_execute[response_operation]
        if not isinstance(body, dict) or set(body) != {"mutation", "adoptionWitnessSha256"}:
            raise BridgeContractVerificationError(
                f"{response_path} adoption response must contain mutation and witness"
            )
        if FINGERPRINT_PATTERN.fullmatch(body["adoptionWitnessSha256"]) is None:
            raise BridgeContractVerificationError(
                f"{response_path} adoption witness is not a canonical SHA-256"
            )
        receipt = _validate_mutation_receipt(
            body["mutation"],
            response_path,
            f"execute.{response_operation}.mutation",
            expected_ref=request_ref,
        )
        if receipt.get("state") != "MUTATION_STATE_COMMITTED":
            raise BridgeContractVerificationError(
                f"{response_path} successful adoption response is not committed"
            )
        return

    if request_operation == "verifyRuntimeTarget":
        _validate_target_verification_pair(request_execute[request_operation], response_execute[response_operation], response_path)
        return

    if request_operation == "targetOperationIntent":
        _validate_target_intent_pair(request_execute[request_operation], response_execute[response_operation], response_path)
        return

    if request_operation in {"reportRuntimeDnsEvidence", "readRuntimeDnsEvidence", "recoverRuntimeDns"}:
        _validate_dns_pair(request_operation, request_execute[request_operation], response_execute[response_operation], response_path)
        return

    if request_operation == "readRuntimeTargetEvidence":
        _validate_target_read_pair(request_execute[request_operation], response_execute[response_operation], response_path)
        return

    expected_mutation_operation = MUTATION_OPERATIONS.get(request_operation)
    if expected_mutation_operation is not None:
        request_ref = _validate_mutation_ref(
            request.get("mutationRef"),
            request_path,
            "mutationRef",
            expected_operation=expected_mutation_operation,
        )
        body = response_execute[response_operation]
        expected_fields = {"profileId", "mutation", "result"} if request_operation in {"clearRuntimeTargetEvidence", "setRuntimeTargetTransferPaused"} else {"profileId", "mutation"}
        if request_operation == "setSelectorGroupSelection":
            q = request_execute[request_operation]
            expected_fields |= {"controlRevision", "appliesToNewConnections"}
            if q.get("closeExistingConnections"):
                expected_fields.add("closeExistingConnections")
        if not isinstance(body, dict) or set(body) != expected_fields:
            expected_label = (
                "profileId and mutation"
                if expected_fields == {"profileId", "mutation"}
                else str(sorted(expected_fields))
            )
            raise BridgeContractVerificationError(
                f"{response_path} committed mutation response must contain only {expected_label}"
            )
        if request_operation == "clearRuntimeTargetEvidence":
            _validate_target_clear_result(request_execute[request_operation], body["result"], response_path)
        if request_operation == "setRuntimeTargetTransferPaused":
            q = request_execute[request_operation]
            r = body["result"]
            if set(r) != {"configurationRevision", "previousControlRevision", "controlRevision", "target", "paused", "appliesToNewConnections"} or r["configurationRevision"] != q["expectedConfigurationRevision"] or r["previousControlRevision"] != q["expectedControlRevision"] or int(r["controlRevision"]) != int(q["expectedControlRevision"])+1 or r["target"] != q["target"] or r["paused"] != q["paused"] or r["appliesToNewConnections"] is not True:
                raise BridgeContractVerificationError(f"{response_path} transfer control result differs from exact command")
        if request_operation == "setSelectorGroupSelection":
            if (body["controlRevision"] != str(int(q["expectedControlRevision"]) + 1)
                or body["appliesToNewConnections"] is not True
                or body.get("closeExistingConnections", False) is not q.get("closeExistingConnections", False)):
                raise BridgeContractVerificationError(f"{response_path} selector override result differs from committed intent")
        profile_id = body["profileId"]
        if not isinstance(profile_id, str) or not profile_id.strip():
            raise BridgeContractVerificationError(
                f"{response_path} committed mutation response has no profileId"
            )
        if request_operation != "saveProfile":
            request_body = request_execute[request_operation]
            requested_profile_id = (
                request_body.get("profileId")
                if isinstance(request_body, dict)
                else None
            )
            if profile_id != requested_profile_id:
                raise BridgeContractVerificationError(
                    f"{response_path} committed mutation response profileId does not "
                    "match the request"
                )
        receipt = _validate_mutation_receipt(
            body["mutation"],
            response_path,
            f"execute.{response_operation}.mutation",
            expected_ref=request_ref,
        )
        if receipt.get("state") != "MUTATION_STATE_COMMITTED":
            raise BridgeContractVerificationError(
                f"{response_path} successful mutation response is not committed"
            )
        return

    expected_host_operation = HOST_COMMAND_OPERATIONS.get(request_operation)
    if expected_host_operation is not None:
        request_ref = _validate_mutation_ref(
            request.get("mutationRef"),
            request_path,
            "mutationRef",
            expected_operation=expected_host_operation,
        )
        body = response_execute[response_operation]
        if not isinstance(body, dict) or "command" not in body:
            raise BridgeContractVerificationError(
                f"{response_path} host command response has no command receipt"
            )
        expected_fields = {
            "updateUiPreferences": ({"preferences", "command"}, {"preferences", "command"}),
            "applyTunnelPreferences": (
                {"preferences", "command", "tunnel"},
                {"preferences", "command", "tunnel"},
            ),
            "startTunnel": ({"command", "tunnel"}, {"command", "tunnel"}),
            "stopTunnel": ({"command", "tunnel"}, {"command", "tunnel"}),
            "recoverTunnelSession": (
                {"command", "tunnel"},
                {"command", "tunnel", "evidence"},
            ),
        }
        required, allowed = expected_fields[request_operation]
        if not required.issubset(body) or set(body) - allowed:
            raise BridgeContractVerificationError(
                f"{response_path} execute.{response_operation} has malformed response fields"
            )
        _validate_host_command_receipt(
            body["command"],
            response_path,
            f"execute.{response_operation}.command",
            expected_ref=request_ref,
        )
        if request_operation != "updateUiPreferences":
            _validate_tunnel_status_snapshot(
                body["tunnel"],
                response_path,
                f"execute.{response_operation}.tunnel",
            )
        return

    if request_operation == "queryMutation":
        request_body = request_execute[request_operation]
        request_ref = _validate_mutation_ref(
            request_body.get("ref") if isinstance(request_body, dict) else None,
            request_path,
            "execute.queryMutation.ref",
        )
        response_body = response_execute[response_operation]
        if not isinstance(response_body, dict) or "receipt" not in response_body:
            raise BridgeContractVerificationError(
                f"{response_path} queryMutation response has no receipt"
            )
        if set(response_body) - {"receipt", "committedProfileId", "terminalError", "targetClear", "enhancementTargetCache"}:
            raise BridgeContractVerificationError(
                f"{response_path} queryMutation response may contain only receipt "
                "committedProfileId and terminalError"
            )
        receipt = _validate_mutation_receipt(
            response_body["receipt"],
            response_path,
            "execute.queryMutation.receipt",
            expected_ref=request_ref,
        )
        state = receipt["state"]
        expects_scoped_cache = request_ref["operation"] in {"OPERATION_CLEAR_RUNTIME_ENHANCEMENT_TARGET_CACHE", "OPERATION_RESTORE_RUNTIME_ENHANCEMENT_TARGET_CACHE"} and state == "MUTATION_STATE_COMMITTED"
        if ("enhancementTargetCache" in response_body) != expects_scoped_cache:
            raise BridgeContractVerificationError(f"{response_path} query scoped cache receipt is inconsistent")
        if expects_scoped_cache:
            result = response_body["enhancementTargetCache"]
            if not isinstance(result, dict) or set(result) - {"profileId", "snapshotId", "affectedTargets"} or result.get("profileId") != response_body.get("committedProfileId") or not 0 <= _integer(result.get("affectedTargets", 0), "cache.affected", response_path) <= 256:
                raise BridgeContractVerificationError(f"{response_path} query scoped cache identity/count differs from its terminal result")
            if result.get("snapshotId") and FINGERPRINT_PATTERN.fullmatch(str(result["snapshotId"])) is None:
                raise BridgeContractVerificationError(f"{response_path} query scoped cache has invalid undo reference")
        expects_target_clear = request_ref["operation"] == "OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE" and state == "MUTATION_STATE_COMMITTED"
        if ("targetClear" in response_body) != expects_target_clear:
            raise BridgeContractVerificationError(f"{response_path} query target-clear receipt is inconsistent")
        committed_profile_id = response_body.get("committedProfileId")
        if state == "MUTATION_STATE_COMMITTED":
            if (
                not isinstance(committed_profile_id, str)
                or not committed_profile_id.strip()
                or committed_profile_id != committed_profile_id.strip()
                or len(committed_profile_id) > 256
            ):
                raise BridgeContractVerificationError(
                    f"{response_path} committed queryMutation has no valid committedProfileId"
                )
        elif committed_profile_id is not None:
            raise BridgeContractVerificationError(
                f"{response_path} non-committed queryMutation unexpectedly has committedProfileId"
            )
        has_terminal_error = "terminalError" in response_body
        if state == "MUTATION_STATE_REJECTED_TERMINAL":
            if not has_terminal_error:
                raise BridgeContractVerificationError(
                    f"{response_path} rejected queryMutation has no terminalError"
                )
            _validate_structured_error(
                response_body["terminalError"],
                response_path,
                "execute.queryMutation.terminalError",
            )
        elif has_terminal_error:
            raise BridgeContractVerificationError(
                f"{response_path} non-rejected queryMutation unexpectedly has terminalError"
            )
        return

    if request_operation == "queryHostCommand":
        request_body = request_execute[request_operation]
        request_ref = _validate_mutation_ref(
            request_body.get("ref") if isinstance(request_body, dict) else None,
            request_path,
            "execute.queryHostCommand.ref",
        )
        response_body = response_execute[response_operation]
        if not isinstance(response_body, dict) or set(response_body) != {"command"}:
            raise BridgeContractVerificationError(
                f"{response_path} queryHostCommand response must contain only command"
            )
        _validate_host_command_receipt(
            response_body["command"],
            response_path,
            "execute.queryHostCommand.command",
            expected_ref=request_ref,
        )
        return

    if request_operation == "listMutations":
        request_body = request_execute[request_operation]
        response_body = response_execute[response_operation]
        if not isinstance(request_body, dict) or not isinstance(response_body, dict):
            raise BridgeContractVerificationError(
                f"paired listMutations fixtures for {request['requestId']} must be objects"
            )
        requested_states = set(request_body.get("states", []))
        mutations = response_body.get("mutations", [])
        if not isinstance(mutations, list):
            raise BridgeContractVerificationError(
                f"{response_path} execute.listMutations.mutations must be a list"
            )
        logical_ids: set[str] = set()
        for index, raw_receipt in enumerate(mutations):
            receipt = _validate_mutation_receipt(
                raw_receipt,
                response_path,
                f"execute.listMutations.mutations[{index}]",
            )
            state = receipt["state"]
            if requested_states and state not in requested_states:
                raise BridgeContractVerificationError(
                    f"{response_path} listMutations returned {state} outside the request filter"
                )
            logical_id = receipt["ref"]["logicalId"]
            if logical_id in logical_ids:
                raise BridgeContractVerificationError(
                    f"{response_path} listMutations returned duplicate logical ID {logical_id}"
                )
            logical_ids.add(logical_id)
        _validate_state_version(
            response_body.get("snapshotVersion"),
            response_path,
            "execute.listMutations.snapshotVersion",
        )
        for field in ("dedupeFloorUnixMs", "snapshotUnixMs"):
            _integer(
                response_body.get(field),
                f"execute.listMutations.{field}",
                response_path,
                positive=True,
            )


def _validate_core_lifecycle_pair(
    operation: str,
    request: Any,
    response: Any,
    request_path: Path,
    response_path: Path,
) -> None:
    expected_states = {
        "initializeCore": "CORE_LIFECYCLE_STATE_INITIALIZED",
        "flushCore": "CORE_LIFECYCLE_STATE_FLUSHED",
        "closeCore": "CORE_LIFECYCLE_STATE_CLOSED",
    }
    if operation == "initializeCore":
        if not isinstance(request, dict) or set(request) != {"dataDir"}:
            raise BridgeContractVerificationError(
                f"{request_path} execute.initializeCore request must contain only dataDir"
            )
        data_dir = request["dataDir"]
        if (
            not isinstance(data_dir, str)
            or not data_dir.strip()
            or data_dir != data_dir.strip()
            or len(data_dir) > 4096
            or any(ord(character) < 32 or ord(character) == 127 for character in data_dir)
        ):
            raise BridgeContractVerificationError(
                f"{request_path} execute.initializeCore dataDir is invalid"
            )
    elif not isinstance(request, dict) or request:
        raise BridgeContractVerificationError(
            f"{request_path} execute.{operation} request must be empty"
        )
    expected_state = expected_states[operation]
    if not isinstance(response, dict) or set(response) != {"state"}:
        raise BridgeContractVerificationError(
            f"{response_path} execute.{operation} response must contain only state"
        )
    if response["state"] != expected_state:
        raise BridgeContractVerificationError(
            f"{response_path} execute.{operation} state must be {expected_state}"
        )


def _validate_redact_text_pair(
    request: Any,
    response: Any,
    request_path: Path,
    response_path: Path,
) -> None:
    if not isinstance(request, dict) or set(request) != {"text"}:
        raise BridgeContractVerificationError(
            f"{request_path} execute.redactText request must contain only text"
        )
    if not isinstance(response, dict) or set(response) != {"text"}:
        raise BridgeContractVerificationError(
            f"{response_path} execute.redactText response must contain only text"
        )
    original = request["text"]
    redacted = response["text"]
    if not isinstance(original, str) or not original:
        raise BridgeContractVerificationError(
            f"{request_path} execute.redactText original text is empty or invalid"
        )
    if not isinstance(redacted, str) or not redacted:
        raise BridgeContractVerificationError(
            f"{response_path} execute.redactText response text is empty or invalid"
        )
    secrets = {original}
    for match in re.finditer(
        r"(?i)(?:password|passwd|secret|token|api[_-]?key|authorization)\s*[:=]\s*([^\s,;]+)",
        original,
    ):
        secrets.add(match.group(1))
    if any(secret and secret in redacted for secret in secrets):
        raise BridgeContractVerificationError(
            f"{response_path} execute.redactText leaked the original secret"
        )

def _validate_reconcile_expired_decision_caches_pair(
    request: Any,
    response: Any,
    request_path: Path,
    response_path: Path,
) -> None:
    if not isinstance(request, dict) or set(request) != {"profileId"}:
        raise BridgeContractVerificationError(
            f"{request_path} reconcileExpiredDecisionCaches request must contain only profileId"
        )
    profile_id = request.get("profileId")
    if not isinstance(profile_id, str) or not profile_id.strip() or profile_id != profile_id.strip():
        raise BridgeContractVerificationError(
            f"{request_path} reconcileExpiredDecisionCaches profileId is invalid"
        )
    allowed = {
        "profileId",
        "changed",
        "expiredDecisionCount",
        "stateVersion",
        "committedUnixSeconds",
        "nextDecisionExpiryUnixSeconds",
    }
    required = {"profileId", "changed", "expiredDecisionCount", "stateVersion"}
    if (
        not isinstance(response, dict)
        or not required.issubset(response)
        or set(response) - allowed
        or response.get("profileId") != profile_id
        or not isinstance(response.get("changed"), bool)
    ):
        raise BridgeContractVerificationError(
            f"{response_path} reconcileExpiredDecisionCaches response is incomplete"
        )
    changed = response["changed"]
    expired = _integer(
        response["expiredDecisionCount"],
        "execute.reconcileExpiredDecisionCaches.expiredDecisionCount",
        response_path,
    )
    if expired < 0 or expired > 0xFFFFFFFF or changed != (expired > 0):
        raise BridgeContractVerificationError(
            f"{response_path} reconcileExpiredDecisionCaches changed/count disagree"
        )
    _validate_state_version(
        response["stateVersion"],
        response_path,
        "execute.reconcileExpiredDecisionCaches.stateVersion",
    )
    has_commit = "committedUnixSeconds" in response
    if has_commit != changed:
        raise BridgeContractVerificationError(
            f"{response_path} reconcileExpiredDecisionCaches commit presence disagrees with changed"
        )
    committed = _integer(
        response["committedUnixSeconds"],
        "execute.reconcileExpiredDecisionCaches.committedUnixSeconds",
        response_path,
        positive=True,
    ) if has_commit else 0
    if "nextDecisionExpiryUnixSeconds" in response:
        next_expiry = _integer(
            response["nextDecisionExpiryUnixSeconds"],
            "execute.reconcileExpiredDecisionCaches.nextDecisionExpiryUnixSeconds",
            response_path,
            positive=True,
        )
        if committed > 0 and next_expiry <= committed:
            raise BridgeContractVerificationError(
                f"{response_path} reconcileExpiredDecisionCaches next deadline does not follow commit"
            )


def _validate_tunnel_status_snapshot(
    value: Any,
    path: Path,
    field: str,
) -> None:
    if not isinstance(value, dict) or set(value) != {"lifecycle", "runtime"}:
        raise BridgeContractVerificationError(
            f"{path} {field} must contain only lifecycle and runtime"
        )
    lifecycle = value["lifecycle"]
    runtime = value["runtime"]
    if not isinstance(lifecycle, dict) or set(lifecycle) - {
        "state",
        "session",
        "hostStateVersion",
        "profileId",
        "artifactApply",
        "failure",
    }:
        raise BridgeContractVerificationError(
            f"{path} {field}.lifecycle is malformed"
        )
    state = lifecycle.get("state")
    if state not in TUNNEL_STATES:
        raise BridgeContractVerificationError(
            f"{path} {field}.lifecycle.state must be non-unspecified"
        )
    _validate_tunnel_artifact_apply_snapshot(
        lifecycle.get("artifactApply"),
        path,
        f"{field}.lifecycle.artifactApply",
    )
    required_lifecycle = {"state", "session", "hostStateVersion", "artifactApply"}
    if not required_lifecycle.issubset(lifecycle):
        raise BridgeContractVerificationError(
            f"{path} {field}.lifecycle must contain state, session, hostStateVersion, and artifactApply"
        )
    session_kind = _validate_tunnel_session_expectation(
        lifecycle["session"],
        path,
        f"{field}.lifecycle.session",
    )
    _validate_host_state_version(
        lifecycle["hostStateVersion"],
        path,
        f"{field}.lifecycle.hostStateVersion",
    )
    if state in {
        "TUNNEL_LIFECYCLE_STATE_AWAITING_AUTHORIZATION",
        "TUNNEL_LIFECYCLE_STATE_STARTING",
        "TUNNEL_LIFECYCLE_STATE_RUNNING",
        "TUNNEL_LIFECYCLE_STATE_STOPPING",
    } and session_kind != "session":
        raise BridgeContractVerificationError(
            f"{path} {field}.lifecycle active state requires a session cursor"
        )
    if session_kind == "corrupt" and state != "TUNNEL_LIFECYCLE_STATE_FAILED":
        raise BridgeContractVerificationError(
            f"{path} {field}.lifecycle corrupt session requires FAILED state"
        )
    if state == "TUNNEL_LIFECYCLE_STATE_FAILED" and "failure" not in lifecycle:
        raise BridgeContractVerificationError(
            f"{path} {field}.lifecycle FAILED state requires a structured failure"
        )
    if "failure" in lifecycle:
        _validate_structured_error(
            lifecycle["failure"],
            path,
            f"{field}.lifecycle.failure",
        )
    if "profileId" in lifecycle:
        profile_id = lifecycle["profileId"]
        if (
            session_kind != "session"
            or not isinstance(profile_id, str)
            or not profile_id
            or profile_id != profile_id.strip()
            or len(profile_id) > 256
        ):
            raise BridgeContractVerificationError(
                f"{path} {field}.lifecycle.profileId is invalid"
            )

    if not isinstance(runtime, dict) or set(runtime) - {
        "hostRuntimeActive",
        "ingressActive",
        "controlEndpointActive",
        "nativeOwnerConfirmed",
        "controlEndpoint",
        "monitor",
        "events",
        "observedUnixMs",
        "activeSinceUnixMs",
        "activeElapsedMs",
        "transition",
    }:
        raise BridgeContractVerificationError(f"{path} {field}.runtime is malformed")
    for flag in (
        "hostRuntimeActive",
        "ingressActive",
        "controlEndpointActive",
        "nativeOwnerConfirmed",
    ):
        if flag in runtime and not isinstance(runtime[flag], bool):
            raise BridgeContractVerificationError(
                f"{path} {field}.runtime.{flag} must be boolean"
            )
    for timestamp in ("observedUnixMs", "activeSinceUnixMs", "activeElapsedMs"):
        if timestamp in runtime:
            parsed = _integer(runtime[timestamp], f"{field}.runtime.{timestamp}", path)
            if parsed < 0:
                raise BridgeContractVerificationError(
                    f"{path} {field}.runtime.{timestamp} must be non-negative"
                )


    endpoint = runtime.get("controlEndpoint")
    if endpoint is not None:
        if not isinstance(endpoint, dict) or set(endpoint) - {"host", "port"}:
            raise BridgeContractVerificationError(
                f"{path} {field}.runtime.controlEndpoint is malformed"
            )
        if "host" in endpoint and (
            not isinstance(endpoint["host"], str)
            or not endpoint["host"]
            or endpoint["host"] != endpoint["host"].strip()
        ):
            raise BridgeContractVerificationError(
                f"{path} {field}.runtime.controlEndpoint.host is invalid"
            )
        if "port" in endpoint:
            port = _integer(endpoint["port"], f"{field}.runtime.controlEndpoint.port", path)
            if port <= 0 or port > 65535:
                raise BridgeContractVerificationError(
                    f"{path} {field}.runtime.controlEndpoint.port is invalid"
                )
    transition = runtime.get("transition")
    if (
        not isinstance(transition, dict)
        or set(transition) - {"phase", "startedUnixMs", "elapsedMs", "timeoutMs"}
        or transition.get("phase")
        not in {
            "TUNNEL_TRANSITION_PHASE_IDLE",
            "TUNNEL_TRANSITION_PHASE_REQUESTING_HOST_RUNTIME",
            "TUNNEL_TRANSITION_PHASE_AWAITING_AUTHORIZATION",
            "TUNNEL_TRANSITION_PHASE_STARTING_RUNTIME",
            "TUNNEL_TRANSITION_PHASE_STOPPING_RUNTIME",
            "TUNNEL_TRANSITION_PHASE_RECOVERING",
        }
    ):
        raise BridgeContractVerificationError(
            f"{path} {field}.runtime.transition is missing or malformed"
        )
    for timing in ("startedUnixMs", "elapsedMs", "timeoutMs"):
        if timing in transition:
            parsed = _integer(
                transition[timing],
                f"{field}.runtime.transition.{timing}",
                path,
            )
            if parsed < 0:
                raise BridgeContractVerificationError(
                    f"{path} {field}.runtime.transition.{timing} must be non-negative"
                )
    events = runtime.get("events", [])
    if not isinstance(events, list):
        raise BridgeContractVerificationError(
            f"{path} {field}.runtime.events must be a list"
        )
    event_kinds = {
        "TUNNEL_RUNTIME_EVENT_KIND_LIFECYCLE_CHANGED",
        "TUNNEL_RUNTIME_EVENT_KIND_START_REQUESTED",
        "TUNNEL_RUNTIME_EVENT_KIND_START_DELIVERED",
        "TUNNEL_RUNTIME_EVENT_KIND_AUTHORIZATION_REQUESTED",
        "TUNNEL_RUNTIME_EVENT_KIND_AUTHORIZATION_DENIED",
        "TUNNEL_RUNTIME_EVENT_KIND_START_TIMED_OUT",
        "TUNNEL_RUNTIME_EVENT_KIND_STOP_REQUESTED",
        "TUNNEL_RUNTIME_EVENT_KIND_STOPPED",
        "TUNNEL_RUNTIME_EVENT_KIND_RUNTIME_FAILED",
        "TUNNEL_RUNTIME_EVENT_KIND_MONITOR_FAILED",
        "TUNNEL_RUNTIME_EVENT_KIND_RECOVERY_REQUIRED",
    }
    for index, event in enumerate(events):
        event_field = f"{field}.runtime.events[{index}]"
        if not isinstance(event, dict) or set(event) - {
            "kind",
            "observedUnixMs",
            "lifecycleState",
            "detail",
        }:
            raise BridgeContractVerificationError(f"{path} {event_field} is malformed")
        if event.get("kind") not in event_kinds:
            raise BridgeContractVerificationError(
                f"{path} {event_field}.kind is missing or unsupported"
            )
        _integer(
            event.get("observedUnixMs"),
            f"{event_field}.observedUnixMs",
            path,
            positive=True,
        )
        if "lifecycleState" in event and event["lifecycleState"] not in TUNNEL_STATES:
            raise BridgeContractVerificationError(
                f"{path} {event_field}.lifecycleState is unsupported"
            )
        if "detail" in event and not isinstance(event["detail"], str):
            raise BridgeContractVerificationError(
                f"{path} {event_field}.detail must be a string"
            )


def _validate_host_snapshot_pair(
    request: Any,
    response: Any,
    request_path: Path,
    response_path: Path,
) -> None:
    if not isinstance(request, dict) or request:
        raise BridgeContractVerificationError(
            f"{request_path} execute.getHostSnapshot must be an empty object"
        )
    body = _require_exact_object_keys(
        response,
        response_path,
        "execute.getHostSnapshot",
        frozenset(("durable", "runtime")),
    )
    durable = _require_exact_object_keys(
        body["durable"],
        response_path,
        "execute.getHostSnapshot.durable",
        frozenset(
            (
                "hostStateVersion",
                "preferences",
                "tunnelLifecycle",
                "nonterminalPublicCommands",
                "dedupeFloorUnixMs",
                "capturedUnixMs",
            )
        ),
    )
    root_version = _validate_host_state_version(
        durable["hostStateVersion"],
        response_path,
        "execute.getHostSnapshot.durable.hostStateVersion",
    )
    preferences = _require_exact_object_keys(
        durable["preferences"],
        response_path,
        "execute.getHostSnapshot.durable.preferences",
        frozenset(("languageTag", "smartRouting", "generation")),
    )
    language_tag = preferences["languageTag"]
    if (
        not isinstance(language_tag, str)
        or not language_tag
        or language_tag != language_tag.strip()
        or len(language_tag) > 64
        or any(ord(character) < 32 or ord(character) == 127 for character in language_tag)
        or not isinstance(preferences["smartRouting"], bool)
    ):
        raise BridgeContractVerificationError(
            f"{response_path} execute.getHostSnapshot.durable.preferences is invalid"
        )
    _integer(
        preferences["generation"],
        "execute.getHostSnapshot.durable.preferences.generation",
        response_path,
        positive=True,
    )
    _integer(
        durable["dedupeFloorUnixMs"],
        "execute.getHostSnapshot.durable.dedupeFloorUnixMs",
        response_path,
        positive=True,
    )
    _integer(
        durable["capturedUnixMs"],
        "execute.getHostSnapshot.durable.capturedUnixMs",
        response_path,
        positive=True,
    )

    _validate_tunnel_status_snapshot(
        {
            "lifecycle": durable["tunnelLifecycle"],
            "runtime": body["runtime"],
        },
        response_path,
        "execute.getHostSnapshot",
    )
    lifecycle_version = durable["tunnelLifecycle"].get("hostStateVersion")
    if lifecycle_version != root_version:
        raise BridgeContractVerificationError(
            f"{response_path} execute.getHostSnapshot mixes durable HostStateVersion values"
        )

    commands = durable["nonterminalPublicCommands"]
    if not isinstance(commands, list) or len(commands) > 256:
        raise BridgeContractVerificationError(
            f"{response_path} execute.getHostSnapshot non-terminal command inventory exceeds 256"
        )
    recoverable_states = {
        "MUTATION_STATE_RESERVED",
        "MUTATION_STATE_RUNNING",
        "MUTATION_STATE_UNKNOWN",
    }
    public_operations = set(HOST_COMMAND_OPERATIONS.values())
    logical_ids: set[str] = set()
    previous_order: tuple[int, str] | None = None
    for index, raw_command in enumerate(commands):
        field = f"execute.getHostSnapshot.durable.nonterminalPublicCommands[{index}]"
        if not isinstance(raw_command, dict) or "ref" not in raw_command:
            raise BridgeContractVerificationError(
                f"{response_path} {field} has no command identity"
            )
        ref = _validate_mutation_ref(raw_command["ref"], response_path, f"{field}.ref")
        _validate_host_command_receipt(
            raw_command,
            response_path,
            field,
            expected_ref=ref,
        )
        if ref["operation"] not in public_operations:
            raise BridgeContractVerificationError(
                f"{response_path} {field} is not a public Host command"
            )
        if raw_command.get("state") not in recoverable_states:
            raise BridgeContractVerificationError(
                f"{response_path} {field} is not non-terminal"
            )
        if raw_command.get("replayed", False) is not False:
            raise BridgeContractVerificationError(
                f"{response_path} {field} must not be replayed"
            )
        command_version = _validate_host_state_version(
            raw_command.get("hostStateVersion"),
            response_path,
            f"{field}.hostStateVersion",
        )
        if command_version != root_version:
            raise BridgeContractVerificationError(
                f"{response_path} execute.getHostSnapshot mixes durable HostStateVersion values"
            )
        logical_id = ref["logicalId"]
        if logical_id in logical_ids:
            raise BridgeContractVerificationError(
                f"{response_path} execute.getHostSnapshot returned duplicate command logical ID"
            )
        logical_ids.add(logical_id)
        order = (
            _integer(ref["createdUnixMs"], f"{field}.ref.createdUnixMs", response_path),
            logical_id,
        )
        if previous_order is not None and (
            order[0] > previous_order[0]
            or (order[0] == previous_order[0] and order[1] <= previous_order[1])
        ):
            raise BridgeContractVerificationError(
                f"{response_path} execute.getHostSnapshot commands are not deterministically ordered"
            )
        previous_order = order


def _validate_tunnel_artifact_identity(
    value: Any, path: Path, field: str
) -> dict[str, Any]:
    if not isinstance(value, dict) or set(value) - {
        "configSha256",
        "sourceStateVersion",
        "smartRouting",
    }:
        raise BridgeContractVerificationError(f"{path} {field} is malformed")
    config_sha256 = value.get("configSha256")
    if not isinstance(config_sha256, str) or re.fullmatch(r"[0-9a-f]{64}", config_sha256) is None:
        raise BridgeContractVerificationError(
            f"{path} {field}.configSha256 is not canonical SHA-256"
        )
    _validate_state_version(
        value.get("sourceStateVersion"), path, f"{field}.sourceStateVersion"
    )
    if "smartRouting" in value and not isinstance(value["smartRouting"], bool):
        raise BridgeContractVerificationError(
            f"{path} {field}.smartRouting must be boolean"
        )
    return value


def _validate_runtime_evidence_provenance(
    value: Any,
    path: Path,
    field: str,
    *,
    expected_profile_id: str,
    allowed_kinds: frozenset[str],
) -> dict[str, Any]:
    provenance = _require_exact_object_keys(
        value,
        path,
        field,
        frozenset(("profileId", "tunnelSession", "tunnelArtifact", "producer")),
    )
    if provenance["profileId"] != expected_profile_id:
        raise BridgeContractVerificationError(
            f"{path} {field}.profileId does not match its operation"
        )
    session = _require_exact_object_keys(
        provenance["tunnelSession"],
        path,
        f"{field}.tunnelSession",
        frozenset(("ref", "revision", "updatedUnixMs")),
    )
    ref = _require_exact_object_keys(
        session["ref"],
        path,
        f"{field}.tunnelSession.ref",
        frozenset(("opaqueId", "generation")),
    )
    opaque_session = ref["opaqueId"]
    if (
        not isinstance(opaque_session, str)
        or RUNTIME_EVIDENCE_SESSION_PATTERN.fullmatch(opaque_session) is None
        or set(opaque_session) == {"0"}
    ):
        raise BridgeContractVerificationError(
            f"{path} {field}.tunnelSession.ref.opaqueId is invalid"
        )
    _integer(
        ref["generation"],
        f"{field}.tunnelSession.ref.generation",
        path,
        positive=True,
    )
    _integer(
        session["revision"],
        f"{field}.tunnelSession.revision",
        path,
        positive=True,
    )
    _integer(
        session["updatedUnixMs"],
        f"{field}.tunnelSession.updatedUnixMs",
        path,
        positive=True,
    )
    artifact = _validate_tunnel_artifact_identity(
        provenance["tunnelArtifact"],
        path,
        f"{field}.tunnelArtifact",
    )
    if "smartRouting" not in artifact:
        raise BridgeContractVerificationError(
            f"{path} {field}.tunnelArtifact.smartRouting must be present"
        )
    producer = _require_exact_object_keys(
        provenance["producer"],
        path,
        f"{field}.producer",
        frozenset(("opaqueId", "generation", "kind")),
    )
    opaque_producer = producer["opaqueId"]
    producer_match = (
        RUNTIME_EVIDENCE_PRODUCER_PATTERN.fullmatch(opaque_producer)
        if isinstance(opaque_producer, str)
        else None
    )
    if producer_match is None or set(producer_match.group(2)) == {"0"}:
        raise BridgeContractVerificationError(
            f"{path} {field}.producer.opaqueId is invalid"
        )
    _integer(
        producer["generation"],
        f"{field}.producer.generation",
        path,
        positive=True,
    )
    kind = producer["kind"]
    if kind not in RUNTIME_EVIDENCE_PRODUCER_KINDS or kind not in allowed_kinds:
        raise BridgeContractVerificationError(
            f"{path} {field}.producer.kind is invalid for this operation"
        )
    if producer_match.group(1) != RUNTIME_EVIDENCE_PRODUCER_PREFIXES[kind]:
        raise BridgeContractVerificationError(
            f"{path} {field}.producer.opaqueId does not match its kind"
        )
    return provenance


def _validate_tunnel_artifact_apply_snapshot(
    value: Any, path: Path, field: str
) -> None:
    if not isinstance(value, dict):
        raise BridgeContractVerificationError(f"{path} {field} must be an object")
    if set(value) - {
        "state",
        "targetCoreStateVersion",
        "appliedCoreStateVersion",
        "desiredArtifact",
        "appliedArtifact",
        "failure",
        "recoveryRequired",
    }:
        raise BridgeContractVerificationError(
            f"{path} {field} contains unsupported fields"
        )

    state = value.get("state")
    supported_states = {
        "TUNNEL_ARTIFACT_APPLY_STATE_NOT_REQUIRED",
        "TUNNEL_ARTIFACT_APPLY_STATE_PENDING",
        "TUNNEL_ARTIFACT_APPLY_STATE_APPLIED",
        "TUNNEL_ARTIFACT_APPLY_STATE_FAILED",
    }
    if state not in supported_states:
        raise BridgeContractVerificationError(
            f"{path} {field}.state is missing or unsupported"
        )

    if "recoveryRequired" not in value:
        raise BridgeContractVerificationError(
            f"{path} {field}.recoveryRequired must be present"
        )
    recovery_required = value["recoveryRequired"]
    if not isinstance(recovery_required, bool):
        raise BridgeContractVerificationError(
            f"{path} {field}.recoveryRequired must be boolean"
        )
    has_target = "targetCoreStateVersion" in value
    has_applied = "appliedCoreStateVersion" in value
    has_desired_artifact = "desiredArtifact" in value
    has_applied_artifact = "appliedArtifact" in value
    has_failure = "failure" in value
    target = _validate_state_version(
        value["targetCoreStateVersion"], path, f"{field}.targetCoreStateVersion"
    ) if has_target else None
    applied = _validate_state_version(
        value["appliedCoreStateVersion"], path, f"{field}.appliedCoreStateVersion"
    ) if has_applied else None
    desired_artifact = _validate_tunnel_artifact_identity(
        value["desiredArtifact"], path, f"{field}.desiredArtifact"
    ) if has_desired_artifact else None
    applied_artifact = _validate_tunnel_artifact_identity(
        value["appliedArtifact"], path, f"{field}.appliedArtifact"
    ) if has_applied_artifact else None
    if has_failure:
        _validate_structured_error(value["failure"], path, f"{field}.failure")

    if state == "TUNNEL_ARTIFACT_APPLY_STATE_NOT_REQUIRED":
        if (
            has_applied
            or has_desired_artifact
            or has_applied_artifact
            or has_failure
            or recovery_required
        ):
            raise BridgeContractVerificationError(
                f"{path} {field} NOT_REQUIRED may contain only an optional target"
            )
        return

    if target is None:
        raise BridgeContractVerificationError(
            f"{path} {field}.targetCoreStateVersion is required"
        )
    if state != "TUNNEL_ARTIFACT_APPLY_STATE_FAILED" and recovery_required:
        raise BridgeContractVerificationError(
            f"{path} {field}.recoveryRequired is valid only for FAILED"
        )
    if applied is not None:
        if applied["lineage"] != target["lineage"]:
            raise BridgeContractVerificationError(
                f"{path} {field} target and applied lineages must match"
            )
        applied_generation = _integer(
            applied["generation"], f"{field}.appliedCoreStateVersion.generation", path
        )
        target_generation = _integer(
            target["generation"], f"{field}.targetCoreStateVersion.generation", path
        )
        equal_generation_is_valid = applied == target and (
            state == "TUNNEL_ARTIFACT_APPLY_STATE_APPLIED"
            or (
                state == "TUNNEL_ARTIFACT_APPLY_STATE_FAILED"
                and recovery_required
            )
        )
        if applied_generation > target_generation or (
            applied_generation == target_generation and not equal_generation_is_valid
        ):
            raise BridgeContractVerificationError(
                f"{path} {field}.appliedCoreStateVersion must be below target unless an exact applied owner requires recovery"
            )

    if desired_artifact is not None and desired_artifact["sourceStateVersion"] != target:
        raise BridgeContractVerificationError(
            f"{path} {field}.desiredArtifact must target targetCoreStateVersion"
        )
    if applied_artifact is not None and (
        applied is None or applied_artifact["sourceStateVersion"] != applied
    ):
        raise BridgeContractVerificationError(
            f"{path} {field}.appliedArtifact must match appliedCoreStateVersion"
        )

    if state == "TUNNEL_ARTIFACT_APPLY_STATE_APPLIED":
        if (
            applied != target
            or desired_artifact is None
            or applied_artifact is None
            or desired_artifact != applied_artifact
            or has_failure
        ):
            raise BridgeContractVerificationError(
                f"{path} {field} APPLIED requires one exact desired/applied artifact and no failure"
            )
        return

    if state == "TUNNEL_ARTIFACT_APPLY_STATE_FAILED":
        if not has_failure:
            raise BridgeContractVerificationError(
                f"{path} {field} FAILED requires a structured failure"
            )
        return

    # PENDING may preserve the previous applied artifact and a retryable failure,
    # but it is never terminal.
    if has_failure and value["failure"].get("retryable") is not True:
        raise BridgeContractVerificationError(
            f"{path} {field} PENDING failure must be explicitly retryable"
        )


def _validate_negotiate_pair(
    request_path: Path,
    request: dict[str, Any],
    response_path: Path,
    response: dict[str, Any],
) -> None:
    request_body = request.get("negotiate")
    response_body = response.get("negotiate")
    if not isinstance(request_body, dict) or not isinstance(response_body, dict):
        raise BridgeContractVerificationError("paired negotiate fixtures must be objects")
    operations = response_body.get("operations", [])
    if not isinstance(operations, list):
        raise BridgeContractVerificationError(
            f"{response_path} negotiate.operations must be a list"
        )
    seen: set[str] = set()
    advertised_tunnel_artifact_operations: set[str] = set()
    advertised_op125 = False
    advertised_op127 = False
    advertised_runtime_page_reads: set[str] = set()
    for index, operation in enumerate(operations):
        if not isinstance(operation, dict):
            raise BridgeContractVerificationError(
                f"{response_path} negotiate.operations[{index}] must be an object"
            )
        operation_name = operation.get("operation")
        if not isinstance(operation_name, str) or operation_name in seen:
            raise BridgeContractVerificationError(
                f"{response_path} negotiate operation inventory is invalid"
            )
        seen.add(operation_name)
        capability = operation.get("tunnelArtifactHostExecutionCapability")
        if operation_name == "OPERATION_READ_LIVE_SELECTOR_GROUPS":
            enabled = operation.get("enabled", False)
            bounds = tuple(
                _integer(operation.get(bound, 0), bound, response_path)
                for bound in ("maxRequestBytes", "maxResponseBytes")
            )
            if (
                operation.get("owner") != "OPERATION_OWNER_PLATFORM_HOST"
                or operation.get("mutationRefRequired", False) is not False
                or operation.get("cancellable", False) is not False
                or type(enabled) is not bool
                or (not all(bound > 0 for bound in bounds) if enabled else any(bounds))
            ):
                raise BridgeContractVerificationError(
                    f"{response_path} OP167 negotiation does not preserve its Host-owned read contract"
                )
        if operation_name == "OPERATION_PUT_PROFILE_CONTENT":
            advertised_op125 = bool(operation.get("enabled"))
            max_request = _integer(
                operation.get("maxRequestBytes"),
                f"negotiate.operations[{index}].maxRequestBytes",
                response_path,
                positive=True,
            )
            if (
                not advertised_op125
                or operation.get("owner") != "OPERATION_OWNER_CORE"
                or operation.get("mutationRefRequired") is True
                or max_request < MAX_PROFILE_CONTENT_CHUNK_BYTES
                or max_request > 64 * 1024
            ):
                raise BridgeContractVerificationError(
                    f"{response_path} OP125 negotiation does not preserve the "
                    "Core-owned 48 KiB chunk boundary"
                )
        if operation_name == "OPERATION_LIST_RUNTIME_OBSERVATIONS":
            advertised_op127 = operation.get("enabled") is True
            if (
                not advertised_op127
                or operation.get("owner") != "OPERATION_OWNER_CORE"
                or operation.get("mutationRefRequired") is True
                or not isinstance(operation.get("cancellable", False), bool)
            ):
                raise BridgeContractVerificationError(
                    f"{response_path} OP127 negotiation does not preserve its "
                    "Core-owned read contract"
                )
            for bound in ("maxRequestBytes", "maxResponseBytes"):
                _integer(
                    operation.get(bound),
                    f"negotiate.operations[{index}].{bound}",
                    response_path,
                    positive=True,
                )
            advertised_runtime_page_reads.add(operation_name)
        if operation_name in {
            "OPERATION_LIST_RUNTIME_METRIC_SAMPLES",
            "OPERATION_LIST_RUNTIME_CHANGES",
        }:
            if (
                operation.get("enabled") is not True
                or operation.get("owner") != "OPERATION_OWNER_CORE"
                or operation.get("mutationRefRequired") is True
                or not isinstance(operation.get("cancellable", False), bool)
            ):
                raise BridgeContractVerificationError(
                    f"{response_path} {operation_name} negotiation does not preserve "
                    "its Core-owned read contract"
                )
            for bound in ("maxRequestBytes", "maxResponseBytes"):
                _integer(
                    operation.get(bound),
                    f"negotiate.operations[{index}].{bound}",
                    response_path,
                    positive=True,
                )
            advertised_runtime_page_reads.add(operation_name)
        if operation_name in {
            "OPERATION_PREPARE_TUNNEL_ARTIFACT",
            "OPERATION_PREVIEW_PROFILE_ARTIFACT",
        }:
            advertised = bool(operation.get("enabled"))
            if advertised:
                advertised_tunnel_artifact_operations.add(operation_name)
                validated = _validate_tunnel_artifact_host_execution_capability(
                    capability,
                    response_path,
                    f"negotiate.operations[{index}].tunnelArtifactHostExecutionCapability",
                )
                platform = response_body.get("platform", request_body.get("platform"))
                if validated.get("platform") != platform:
                    raise BridgeContractVerificationError(
                        f"{response_path} {operation_name} host execution capability platform "
                        "does not match negotiation"
                    )
            elif capability is not None:
                raise BridgeContractVerificationError(
                    f"{response_path} disabled {operation_name} advertised a host execution capability"
                )
        elif capability is not None:
            raise BridgeContractVerificationError(
                f"{response_path} non-artifact operation advertised a tunnel capability"
            )
    requested = request_body.get("requestedOperations", [])
    for artifact_operation in (
        "OPERATION_PREPARE_TUNNEL_ARTIFACT",
        "OPERATION_PREVIEW_PROFILE_ARTIFACT",
    ):
        if (
            isinstance(requested, list)
            and artifact_operation in requested
            and operations
            and artifact_operation not in advertised_tunnel_artifact_operations
        ):
            raise BridgeContractVerificationError(
                f"{response_path} negotiation omitted the requested "
                f"{artifact_operation} host execution capability"
            )
    if (
        isinstance(requested, list)
        and "OPERATION_PUT_PROFILE_CONTENT" in requested
        and not advertised_op125
    ):
        raise BridgeContractVerificationError(
            f"{response_path} negotiation omitted the requested OP125 content staging capability"
        )
    if (
        isinstance(requested, list)
        and "OPERATION_LIST_RUNTIME_OBSERVATIONS" in requested
        and not advertised_op127
    ):
        raise BridgeContractVerificationError(
            f"{response_path} negotiation omitted the requested OP127 exact-owner read capability"
        )
    for runtime_page_operation in (
        "OPERATION_LIST_RUNTIME_METRIC_SAMPLES",
        "OPERATION_LIST_RUNTIME_CHANGES",
    ):
        if (
            isinstance(requested, list)
            and runtime_page_operation in requested
            and runtime_page_operation not in advertised_runtime_page_reads
        ):
            raise BridgeContractVerificationError(
                f"{response_path} negotiation omitted the requested "
                f"{runtime_page_operation} read capability"
            )


def validate_fixture_pair_semantics(fixtures: Iterable[Path]) -> None:
    requests, responses = _paired_fixtures(fixtures)
    for request_id, (request_path, request) in requests.items():
        execute = request.get("execute")
        if not isinstance(execute, dict):
            continue
        operation = _envelope_kind(execute, frozenset(execute), request_path)
        if operation in STRICT_EXECUTE_PAIR_OPERATIONS and request_id not in responses:
            raise BridgeContractVerificationError(
                f"{request_path} execute.{operation} did not preserve requestId correlation"
            )
    for request_id, (response_path, response) in responses.items():
        execute = response.get("execute")
        if not isinstance(execute, dict):
            continue
        operation = _envelope_kind(execute, frozenset(execute), response_path)
        if operation in STRICT_EXECUTE_PAIR_OPERATIONS and request_id not in requests:
            raise BridgeContractVerificationError(
                f"{response_path} execute.{operation} did not preserve requestId correlation"
            )
    for request_id in sorted(requests.keys() & responses.keys()):
        request_path, request = requests[request_id]
        response_path, response = responses[request_id]
        request_kind = _envelope_kind(request, REQUEST_KINDS, request_path)
        response_kind = _envelope_kind(response, RESPONSE_KINDS, response_path)
        if response_kind == "error":
            continue
        if request_kind != response_kind:
            raise BridgeContractVerificationError(
                f"paired fixtures for {request_id} changed envelope kind "
                f"from {request_kind} to {response_kind}"
            )
        if request_kind == "execute":
            _validate_execute_pair(request_path, request, response_path, response)
        elif request_kind == "negotiate":
            _validate_negotiate_pair(request_path, request, response_path, response)


def _validate_runtime_page_fixture_family(
    fixtures: Iterable[Path],
    *,
    operation: str,
    operation_label: str,
    request_validator: Any,
    response_validator: Any,
    fixed_fields: tuple[str, ...],
) -> None:
    """Validate one typed stable-page fixture family as a frozen drain."""
    requests, responses = _paired_fixtures(tuple(fixtures))
    first_pages: list[tuple[Path, dict[str, Any], Path, dict[str, Any]]] = []
    continuations: dict[str, tuple[Path, dict[str, Any], Path, dict[str, Any]]] = {}
    for request_id, (request_path, envelope) in requests.items():
        execute = envelope.get("execute")
        request = (
            execute.get(operation)
            if isinstance(execute, dict)
            else None
        )
        if request is None:
            continue
        paired = responses.get(request_id)
        if paired is None:
            raise BridgeContractVerificationError(
                f"{request_path} {operation_label} fixture omitted its correlated response"
            )
        response_path, response_envelope = paired
        response_execute = response_envelope.get("execute")
        response = (
            response_execute.get(operation)
            if isinstance(response_execute, dict)
            else None
        )
        validated = request_validator(request, request_path)
        if validated["selector"] == "start":
            first_pages.append(
                (request_path, request, response_path, response)
            )
            continue
        token = validated["pageToken"]
        if token in continuations:
            raise BridgeContractVerificationError(
                f"{request_path} {operation_label} fixture repeats continuation token {token}"
            )
        continuations[token] = (
            request_path,
            request,
            response_path,
            response,
        )

    if not first_pages:
        return
    consumed_tokens: set[str] = set()
    for (
        first_request_path,
        first_request,
        first_response_path,
        first_response,
    ) in first_pages:
        first_request_metadata = request_validator(first_request, first_request_path)
        first_metadata = response_validator(first_response, first_response_path)
        fixed = {
            key: first_metadata[key]
            for key in fixed_fields
        }
        page_size = first_request_metadata["pageSize"]
        identities = list(first_metadata["identities"])
        order_keys = list(first_metadata["orderKeys"])
        token = first_metadata["nextPageToken"]
        chain_tokens: set[str] = set()
        while token is not None:
            if token in chain_tokens:
                raise BridgeContractVerificationError(
                    f"{first_response_path} {operation_label} fixture continuation loops"
                )
            chain_tokens.add(token)
            consumed_tokens.add(token)
            continuation = continuations.get(token)
            if continuation is None:
                raise BridgeContractVerificationError(
                    f"{first_response_path} {operation_label} fixture continuation {token} is missing"
                )
            (
                continuation_request_path,
                _,
                continuation_response_path,
                continuation_response,
            ) = continuation
            metadata = response_validator(continuation_response, continuation_response_path)
            for key, expected in fixed.items():
                if metadata[key] != expected:
                    raise BridgeContractVerificationError(
                        f"{continuation_response_path} {operation_label} continuation changed "
                        f"frozen {key}"
                    )
            if metadata["itemCount"] > page_size:
                raise BridgeContractVerificationError(
                    f"{continuation_response_path} {operation_label} continuation exceeded "
                    f"the first-page size bound"
                )
            identities.extend(metadata["identities"])
            order_keys.extend(metadata["orderKeys"])
            token = metadata["nextPageToken"]
            if continuation_request_path == first_request_path:
                raise BridgeContractVerificationError(
                    f"{continuation_request_path} {operation_label} continuation aliases its first page"
                )
        if len(identities) != len(set(identities)):
            raise BridgeContractVerificationError(
                f"{first_response_path} {operation_label} fixture repeats an identity across pages"
            )
        if order_keys != sorted(order_keys):
            raise BridgeContractVerificationError(
                f"{first_response_path} {operation_label} fixture is not canonically ordered across pages"
            )
        if len(identities) != first_metadata["drainTotal"]:
            raise BridgeContractVerificationError(
                f"{first_response_path} {operation_label} fixture does not drain its declared total"
            )
    orphaned = set(continuations) - consumed_tokens
    if orphaned:
        raise BridgeContractVerificationError(
            f"{operation_label} fixture has orphaned continuation tokens: {sorted(orphaned)}"
        )


def validate_runtime_observation_fixture_family(
    fixtures: Iterable[Path],
) -> None:
    _validate_runtime_page_fixture_family(
        fixtures,
        operation="listRuntimeObservations",
        operation_label="OP127",
        request_validator=_validate_list_runtime_observations_request,
        response_validator=_validate_list_runtime_observations_response,
        fixed_fields=(
            "owner",
            "sourceTotal",
            "matchedTotal",
            "stateVersion",
            "snapshotId",
            "snapshotUnixMs",
            "sourceRetentionSaturated",
        ),
    )


def validate_runtime_metric_sample_fixture_family(
    fixtures: Iterable[Path],
) -> None:
    _validate_runtime_page_fixture_family(
        fixtures,
        operation="listRuntimeMetricSamples",
        operation_label="OP128",
        request_validator=_validate_list_runtime_metric_samples_request,
        response_validator=_validate_list_runtime_metric_samples_response,
        fixed_fields=(
            "owner",
            "sourceTotal",
            "matchedTotal",
            "stateVersion",
            "snapshotId",
            "snapshotUnixMs",
            "sourceRetentionSaturated",
        ),
    )


def validate_runtime_change_fixture_family(
    fixtures: Iterable[Path],
) -> None:
    _validate_runtime_page_fixture_family(
        fixtures,
        operation="listRuntimeChanges",
        operation_label="OP129",
        request_validator=_validate_runtime_change_page_request,
        response_validator=_validate_runtime_change_page_response,
        fixed_fields=(
            "profileId",
            "sourceTotal",
            "stateVersion",
            "snapshotId",
            "snapshotUnixMs",
            "sourceRetentionSaturated",
        ),
    )


def validate_diagnostics_export_fixture_family(fixtures: Iterable[Path]) -> None:
    """Validate OP210 invariants that span its begin/append/query fixtures."""
    requests, responses = _paired_fixtures(tuple(fixtures))
    expected_ref: dict[str, Any] | None = None
    expected_manifest: dict[str, Any] | None = None
    raw_chunks: list[tuple[int, bytes, Path]] = []
    progress_events: list[tuple[int, int, int, dict[str, Any], Path, str]] = []

    for request_id, (request_path, request) in requests.items():
        execute = request.get("execute")
        if not isinstance(execute, dict) or "exportDiagnostics" not in execute:
            continue
        request_body = execute["exportDiagnostics"]
        ref, action = _validate_activity_request(
            "exportDiagnostics", request_body, request_path
        )
        if expected_ref is None:
            expected_ref = ref
        elif ref != expected_ref:
            raise BridgeContractVerificationError(
                f"{request_path} OP210 fixture family changed its activity ref"
            )

        action_body = request_body[action]
        if action == "begin":
            manifest = _validate_diagnostics_manifest(
                action_body["manifest"],
                request_path,
                "execute.exportDiagnostics.begin.manifest",
            )
            if expected_manifest is None:
                expected_manifest = manifest
            elif manifest != expected_manifest:
                raise BridgeContractVerificationError(
                    f"{request_path} OP210 fixture family rewrote its manifest"
                )
            index, data = _validate_diagnostics_chunk(
                action_body["firstChunk"],
                request_path,
                "execute.exportDiagnostics.begin.firstChunk",
            )
            raw_chunks.append((index, data, request_path))
        elif action == "appendChunk":
            index, data = _validate_diagnostics_chunk(
                action_body["chunk"],
                request_path,
                "execute.exportDiagnostics.appendChunk.chunk",
            )
            raw_chunks.append((index, data, request_path))

        paired = responses.get(request_id)
        if paired is None:
            continue
        response_path, response = paired
        response_execute = response.get("execute")
        response_body = (
            response_execute.get("exportDiagnostics")
            if isinstance(response_execute, dict)
            else None
        )
        _validate_activity_pair(
            "exportDiagnostics",
            request_body,
            response_body,
            request_path,
            response_path,
        )
        progress = response_body["progress"]
        receipt = response_body["receipt"]
        progress_events.append(
            (
                _integer(
                    receipt["updatedUnixMs"],
                    "receipt.updatedUnixMs",
                    response_path,
                    positive=True,
                ),
                _integer(
                    progress["chunksReceived"],
                    "progress.chunksReceived",
                    response_path,
                ),
                _integer(
                    progress["bytesReceived"],
                    "progress.bytesReceived",
                    response_path,
                ),
                progress["manifest"],
                response_path,
                receipt["state"],
            )
        )

    if expected_ref is None:
        return
    if expected_manifest is None:
        raise BridgeContractVerificationError(
            "OP210 fixture family has no begin request or immutable manifest"
        )

    chunk_count = _integer(
        expected_manifest["chunkCount"], "manifest.chunkCount", Path("manifest")
    )
    chunks: dict[int, bytes] = {}
    for index, data, path in raw_chunks:
        if index >= chunk_count:
            raise BridgeContractVerificationError(
                f"{path} OP210 chunk index {index} exceeds manifest chunkCount"
            )
        previous = chunks.get(index)
        if previous is not None and previous != data:
            raise BridgeContractVerificationError(
                f"{path} OP210 chunk index {index} has conflicting replay content"
            )
        chunks[index] = data
    if set(chunks) != set(range(chunk_count)):
        raise BridgeContractVerificationError(
            "OP210 fixture family does not cover every manifest chunk index"
        )
    aggregate = b"".join(chunks[index] for index in range(chunk_count))
    expected_size = _integer(
        expected_manifest["contentSizeBytes"],
        "manifest.contentSizeBytes",
        Path("manifest"),
    )
    if len(aggregate) != expected_size:
        raise BridgeContractVerificationError(
            "OP210 fixture chunks do not match the manifest aggregate size"
        )
    if _sha256_fingerprint(aggregate) != expected_manifest["contentSha256"]:
        raise BridgeContractVerificationError(
            "OP210 fixture chunks do not match the manifest aggregate SHA-256"
        )

    previous_chunks = -1
    previous_bytes = -1
    for _, chunks_received, bytes_received, manifest, path, state in sorted(
        progress_events, key=lambda event: event[0]
    ):
        if manifest != expected_manifest:
            raise BridgeContractVerificationError(
                f"{path} OP210 progress rewrote the immutable manifest"
            )
        if chunks_received < previous_chunks or bytes_received < previous_bytes:
            raise BridgeContractVerificationError(
                f"{path} OP210 progress is not monotonic"
            )
        if state == "ACTIVITY_REQUEST_STATE_COMPLETED" and (
            chunks_received != chunk_count or bytes_received != expected_size
        ):
            raise BridgeContractVerificationError(
                f"{path} OP210 completed before all manifest bytes were received"
            )
        previous_chunks = chunks_received
        previous_bytes = bytes_received


def validate_profile_content_fixture_family(fixtures: Iterable[Path]) -> None:
    """Validate the canonical OP125 lease and its 1 MiB begin/finalize coverage."""
    requests, responses = _paired_fixtures(tuple(fixtures))
    expected_lease: dict[str, Any] | None = None
    actions: set[str] = set()

    for request_id, (request_path, request) in requests.items():
        execute = request.get("execute")
        if not isinstance(execute, dict) or "putProfileContent" not in execute:
            continue
        validated = _validate_put_profile_content_request(
            execute["putProfileContent"], request_path
        )
        lease = validated["lease"]
        if lease["descriptor"]["contentSizeBytes"] != MAX_PROFILE_CONTENT_BYTES:
            raise BridgeContractVerificationError(
                f"{request_path} canonical OP125 manifest must cover exactly 1 MiB"
            )
        if expected_lease is None:
            expected_lease = lease
        elif lease != expected_lease:
            raise BridgeContractVerificationError(
                f"{request_path} canonical OP125 fixture family changed its exact lease"
            )
        actions.add(validated["action"])

        paired = responses.get(request_id)
        if paired is None:
            raise BridgeContractVerificationError(
                f"{request_path} canonical OP125 request has no response"
            )
        response_path, response = paired
        response_execute = response.get("execute")
        response_body = (
            response_execute.get("putProfileContent")
            if isinstance(response_execute, dict)
            else None
        )
        _validate_put_profile_content_pair(
            execute["putProfileContent"],
            response_body,
            request_path,
            response_path,
        )

    if expected_lease is None:
        return
    if not {"begin", "finalize"}.issubset(actions):
        raise BridgeContractVerificationError(
            "canonical OP125 fixture family must cover begin and finalize"
        )


def update_fixture_fingerprint(path: Path, fingerprint: str) -> None:
    payload = json.loads(path.read_text(encoding="utf-8"))
    if not isinstance(payload, dict):
        raise BridgeContractVerificationError(f"fixture {path} must be a JSON object")
    _replace_nested_values(payload, "schemaFingerprint", fingerprint)
    payload["schemaFingerprint"] = fingerprint
    path.write_text(json.dumps(payload, indent=2, sort_keys=True) + "\n", encoding="utf-8")


def _nested_values(value: Any, key: str) -> tuple[Any, ...]:
    values: list[Any] = []
    if isinstance(value, dict):
        for nested_key, nested_value in value.items():
            if nested_key == key:
                values.append(nested_value)
            values.extend(_nested_values(nested_value, key))
    elif isinstance(value, list):
        for nested_value in value:
            values.extend(_nested_values(nested_value, key))
    return tuple(values)


def _replace_nested_values(value: Any, key: str, replacement: Any) -> None:
    if isinstance(value, dict):
        for nested_key, nested_value in value.items():
            if nested_key == key:
                value[nested_key] = replacement
            else:
                _replace_nested_values(nested_value, key, replacement)
    elif isinstance(value, list):
        for nested_value in value:
            _replace_nested_values(nested_value, key, replacement)


def validate_route_plan_schema_sync(repository: Path) -> None:
    """Check pinned source declarations; this is not native integration evidence."""
    def code(relative: str) -> str:
        source = (repository / relative).read_text(encoding="utf-8")
        # Mask literals before comments so raw-string decoys and URL text cannot
        # manufacture declarations or change the named helper's boundaries.
        return re.sub(
            r'""".*?"""|`[^`]*`|"(?:\\.|[^"\\])*"|/\*.*?\*/|//[^\n]*',
            lambda match: re.sub(r"[^\n]", " ", match[0]), source, flags=re.S,
        )

    def literal(source: str, reference: str, pattern: str, label: str) -> int:
        matches = re.findall(pattern, source, flags=re.M)
        if len(re.findall(reference, source, flags=re.M)) != 1 or len(matches) != 1:
            raise BridgeContractVerificationError(
                f"RoutePlanSnapshot schema sync: {label} requires one positive decimal literal"
            )
        return int(matches[0])

    core = literal(
        code("internal/routing/route_plan_snapshot.go"),
        r"^[ \t]*RoutePlanSnapshotSchemaVersion\b",
        r"^[ \t]*RoutePlanSnapshotSchemaVersion[ \t]+uint32[ \t]*=[ \t]*([1-9][0-9]*)[ \t]*$",
        "Core declaration",
    )
    android = literal(
        code("ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidHostInternalRuntimeCore.kt"),
        r"\bresponse\.schemaVersion\b",
        r"^[ \t]*require\([ \t]*response\.schemaVersion[ \t]*==[ \t]*([1-9][0-9]*)[ \t]*\)[ \t]*$",
        "Android response guard",
    )
    mock = code("ui/flutter/android/app/src/test/kotlin/app/netpilot/android/AndroidHostInternalRuntimeCoreTest.kt")
    definitions = list(re.finditer(
        r"^([ \t]*)private[ \t]+fun[ \t]+snapshotResponse\(request:[ \t]*RequestEnvelope\):[ \t]*BuildRoutePlanSnapshotResponse[ \t]*\{[ \t]*$",
        mock, flags=re.M,
    ))
    if len(re.findall(r"\bfun[ \t]+snapshotResponse[ \t]*\(", mock)) != 1 or len(definitions) != 1:
        raise BridgeContractVerificationError("RoutePlanSnapshot schema sync: ambiguous or missing snapshotResponse helper")
    definition = definitions[0]
    tail = mock[definition.end():]
    end = re.search(rf"(?m)^{re.escape(definition[1])}\}}[ \t]*$", tail)
    if end is None:
        raise BridgeContractVerificationError("RoutePlanSnapshot schema sync: missing snapshotResponse boundary")
    body = tail[:end.start()]
    if re.search(rf"(?m)^{re.escape(definition[1])}(?:private[ \t]+)?fun\b", body):
        raise BridgeContractVerificationError("RoutePlanSnapshot schema sync: ambiguous snapshotResponse boundary")
    fixture = literal(
        body, r"\.setSchemaVersion[ \t]*\(",
        r"^[ \t]*\.setSchemaVersion\([ \t]*([1-9][0-9]*)[ \t]*\)[ \t]*$",
        "snapshotResponse mock",
    )
    if core > 0xFFFFFFFF or android != core or fixture != core:
        raise BridgeContractVerificationError(
            f"RoutePlanSnapshot schema sync: Core={core}, Android={android}, mock={fixture}"
        )


def validate_scoped_udp_evidence_schema(contracts: Path) -> None:
    """Keep packet-window counters private and pin the complete TLS observation."""
    def declarations(file: str, name: str) -> list[str]:
        source = re.sub(r"/\*.*?\*/|//[^\n]*", "", (contracts / file).read_text(), flags=re.S)
        match = re.search(r"\bmessage\s+" + name + r"\s*\{([^{}]*)\}", source)
        if not match:
            raise BridgeContractVerificationError(f"missing scoped evidence message {name}")
        return [" ".join(line.split()) for line in match[1].split(";") if line.strip()]

    entry = declarations("control.proto", "RuntimeEnhancementTargetCacheEntry")
    if len(entry) != 14 or entry[-1] != "RuntimeEnhancementTLSHelloRace last_tls_hello_race = 14":
        raise BridgeContractVerificationError("scoped cache TLS race must be a single message at tag 14")
    expected = [
        "string primary_candidate_identity = 1", "string secondary_candidate_identity = 2",
        "string winner_candidate_identity = 3", "string winner_attempt_id = 4",
        "uint64 client_hello_to_server_hello_us = 5", "int64 observed_at_unix_ms = 6",
    ]
    if declarations("read_models.proto", "RuntimeEnhancementTLSHelloRace") != expected:
        raise BridgeContractVerificationError("scoped TLS race evidence fields changed")


def verify_bridge_contract(repository: Path, protoc: str = "protoc", update: bool = False) -> ContractVerification:
    validate_route_plan_schema_sync(repository)
    paths = ContractPaths(repository.resolve())
    proto_files = discover_proto_files(paths.contracts)
    validate_scoped_udp_evidence_schema(paths.schema)
    expected_version = expected_protoc_version(paths.toolchain)
    actual_version = protoc_version(protoc)
    if actual_version != expected_version:
        raise BridgeContractVerificationError(
            f"protoc version {actual_version!r} does not match pinned {expected_version!r}"
        )
    source_sha = canonical_source_sha256(paths.contracts, proto_files)

    with tempfile.TemporaryDirectory(prefix="netpilot-bridge-contract-") as directory:
        generated = Path(directory) / "schema.pb"
        generate_descriptor(paths.contracts, proto_files, generated, protoc)
        generated_bytes = generated.read_bytes()
    descriptor_sha = _sha256_bytes(generated_bytes)
    fingerprint = f"sha256:{descriptor_sha}"

    if update:
        paths.descriptor.write_bytes(generated_bytes)
        paths.fingerprint.write_text(fingerprint + "\n", encoding="utf-8")
        paths.source_fingerprint.write_text(source_sha + "\n", encoding="utf-8")
        if paths.testdata.exists():
            for fixture in sorted(paths.testdata.rglob("*.json")):
                update_fixture_fingerprint(fixture, fingerprint)
    else:
        try:
            committed_descriptor = paths.descriptor.read_bytes()
        except OSError as error:
            raise BridgeContractVerificationError(f"cannot read {paths.descriptor}: {error}") from error
        if committed_descriptor != generated_bytes:
            raise BridgeContractVerificationError(
                "schema.pb differs from the pinned deterministic protoc output; run with --update"
            )
        if _read_expected_hash(paths.fingerprint, fingerprint=True) != descriptor_sha:
            raise BridgeContractVerificationError("schema.fingerprint does not match schema.pb")
        if _read_expected_hash(paths.source_fingerprint, fingerprint=False) != source_sha:
            raise BridgeContractVerificationError(
                "schema-source.sha256 does not match protobuf sources; run with --update"
            )

    fixtures = fixture_files(paths.testdata)
    if len(fixtures) != EXPECTED_FIXTURE_COUNT:
        raise BridgeContractVerificationError(
            f"canonical fixture count is {len(fixtures)}, want {EXPECTED_FIXTURE_COUNT}"
        )
    for fixture in fixtures:
        validate_fixture(fixture, fingerprint)
    validate_fixture_trace_correlation(fixtures)
    validate_fixture_pair_semantics(fixtures)
    validate_runtime_observation_fixture_family(fixtures)
    validate_runtime_metric_sample_fixture_family(fixtures)
    validate_runtime_change_fixture_family(fixtures)
    validate_diagnostics_export_fixture_family(fixtures)
    validate_profile_content_fixture_family(fixtures)
    execute_operations = set()
    for fixture in fixtures:
        payload = json.loads(fixture.read_text(encoding="utf-8"))
        execute = payload.get("execute")
        if isinstance(execute, dict):
            execute_operations.update(execute.keys())
    missing = EXPECTED_TYPED_OPERATIONS - execute_operations
    if missing:
        raise BridgeContractVerificationError(
            f"canonical fixtures do not cover typed operations: {sorted(missing)}"
        )
    return ContractVerification(descriptor_sha, source_sha, len(proto_files), len(fixtures))


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument(
        "--repository",
        type=Path,
        default=Path(__file__).resolve().parents[1],
    )
    parser.add_argument("--protoc", default="protoc")
    parser.add_argument(
        "--update",
        action="store_true",
        help="regenerate descriptor and hashes using the pinned protoc",
    )
    args = parser.parse_args()
    try:
        result = verify_bridge_contract(args.repository, args.protoc, args.update)
    except (BridgeContractVerificationError, OSError, json.JSONDecodeError) as error:
        print(f"bridge contract: {error}", file=sys.stderr)
        return 1
    print("bridge_contract=passed")
    print(f"descriptor_sha256={result.descriptor_sha256}")
    print(f"source_sha256={result.source_sha256}")
    print(f"proto_files={result.proto_count}")
    print(f"canonical_fixtures={result.fixture_count}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
