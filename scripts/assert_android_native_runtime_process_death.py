#!/usr/bin/env python3
"""Validate cross-PID Android native-ledger death and cold-recovery evidence."""

from __future__ import annotations

import argparse
from dataclasses import dataclass
import json
from pathlib import Path
import re
import sys
from typing import Any


SCENARIO = "native_runtime_process_death"
EPOCH_PATTERN = re.compile(r"pe1:[0-9a-f]{64}\Z")
SHA256_PATTERN = re.compile(r"sha256:[0-9a-f]{64}\Z")
EFFECT_PATTERN = re.compile(r"e1:[0-9a-f]{32}\Z")
UUID_PATTERN = re.compile(
    r"[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\Z"
)
MAIN_ACTIVITY_PATTERN = re.compile(
    r"app\.netpilot\.android/(?:app\.netpilot\.android\.)?\.?(?:MainActivity)\b"
)
PACKAGE_NAME = "app.netpilot.android"
WORKMANAGER_JOB_SERVICE = (
    "app.netpilot.android/androidx.work.impl.background.systemjob.SystemJobService"
)
WORKMANAGER_JOB_NAMESPACE = "androidx.work.systemjobscheduler"
DEADLINE_JOB_COMPONENTS = {
    1_313_865_985: (
        "app.netpilot.android/"
        "app.netpilot.android.AndroidPlatformDurableRecoveryDeadlineJobServiceA"
    ),
    1_313_865_986: (
        "app.netpilot.android/"
        "app.netpilot.android.AndroidPlatformDurableRecoveryDeadlineJobServiceB"
    ),
}
DEADLINE_JOB_SLOTS = {
    "a": 1_313_865_985,
    "b": 1_313_865_986,
}
WORKMANAGER_WAKE_EVIDENCE_MODE = "workmanager_persistent"
DIRECT_DEADLINE_WAKE_EVIDENCE_MODE = "direct_deadline_isolated"
STICKY_AUTHORITY_WAKE_EVIDENCE_MODE = "sticky_authority_recovery"
FREEZE_PHASE_FROZEN = "frozen"
RECOVERY_WORK_TAG = "netpilot-durable-recovery"
WORK_INFO_STATES = {"enqueued", "running", "succeeded", "failed", "blocked", "cancelled"}


class NativeRuntimeProcessDeathVerificationError(RuntimeError):
    """Raised when evidence does not prove the native-ledger recovery contract."""


@dataclass(frozen=True)
class NativeRuntimeProcessDeathVerification:
    old_pid: int
    new_pid: int
    profile_id: str
    old_epoch: str
    new_epoch: str
    old_revision: int
    new_revision: int
    new_pid_observed_unix_ms: int
    composition_epoch_initialized_unix_ms: int
    persistent_wake_invoked_unix_ms: int
    replacement_invoked_unix_ms: int | None
    new_receipt_recorded_unix_ms: int
    probe_published_unix_ms: int
    old_lease_until_unix_ms: int
    old_exact_work_uuid: str
    wake_evidence_mode: str
    persistent_wake_kind: str
    persistent_wake_work_uuid: str | None
    replacement_work_uuid: str | None
    first_new_pid_worker_invoked_unix_ms: int | None
    jobscheduler_exact_uuid_linked: bool
    deadline_watchdog_required: bool
    deadline_invocation_recorded_unix_ms: int | None
    deadline_job_id: int | None
    deadline_slot: str | None
    deadline_ordinal: int | None
    workmanager_suppressed_job_count: int
    deadline_watchdog_suppressed_job_count: int
    sticky_recovery_start_id: int | None
    sticky_recovery_kind: str | None


@dataclass(frozen=True)
class _JobSchedulerJob:
    user_id: int
    namespace: str | None
    job_id: int
    component: str


def _load_object(path: Path, label: str) -> dict[str, Any]:
    try:
        value = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as error:
        raise NativeRuntimeProcessDeathVerificationError(
            f"cannot read {label} {path}: {error}"
        ) from error
    if not isinstance(value, dict):
        raise NativeRuntimeProcessDeathVerificationError(f"{label} must be a JSON object")
    return value


def _object(value: Any, label: str) -> dict[str, Any]:
    if not isinstance(value, dict):
        raise NativeRuntimeProcessDeathVerificationError(f"{label} must be an object")
    return value


def _positive_int(value: Any, label: str) -> int:
    if isinstance(value, bool) or not isinstance(value, int) or value <= 0:
        raise NativeRuntimeProcessDeathVerificationError(
            f"{label} must be a positive integer, got {value!r}"
        )
    return value


def _nonnegative_int(value: Any, label: str) -> int:
    if isinstance(value, bool) or not isinstance(value, int) or value < 0:
        raise NativeRuntimeProcessDeathVerificationError(
            f"{label} must be a non-negative integer, got {value!r}"
        )
    return value


def _array(value: Any, label: str) -> list[Any]:
    if not isinstance(value, list):
        raise NativeRuntimeProcessDeathVerificationError(f"{label} must be an array")
    return value


def _canonical(value: Any, pattern: re.Pattern[str], label: str) -> str:
    if not isinstance(value, str) or pattern.fullmatch(value) is None:
        raise NativeRuntimeProcessDeathVerificationError(
            f"{label} is not canonical: {value!r}"
        )
    return value


def _require_equal(actual: Any, expected: Any, label: str) -> None:
    if actual != expected:
        raise NativeRuntimeProcessDeathVerificationError(
            f"{label} is {actual!r}, expected {expected!r}"
        )


def _receipt(value: Any, label: str) -> tuple[dict[str, Any], dict[str, Any]]:
    receipt = _object(value, label)
    key = _object(receipt.get("key"), f"{label}.key")
    _canonical(key.get("effect_id"), EFFECT_PATTERN, f"{label}.key.effect_id")
    _positive_int(key.get("attempt"), f"{label}.key.attempt")
    _canonical(
        key.get("claim_fingerprint"), SHA256_PATTERN, f"{label}.key.claim_fingerprint"
    )
    _require_equal(key.get("kind"), "reload_native_tunnel", f"{label}.key.kind")
    _canonical(key.get("process_epoch"), EPOCH_PATTERN, f"{label}.key.process_epoch")
    _positive_int(key.get("service_generation"), f"{label}.key.service_generation")
    _require_equal(receipt.get("origin"), "service_dispatch", f"{label}.origin")
    _require_equal(receipt.get("phase"), "succeeded", f"{label}.phase")
    _positive_int(receipt.get("resource_revision"), f"{label}.resource_revision")
    _positive_int(receipt.get("recorded_unix_ms"), f"{label}.recorded_unix_ms")
    if not isinstance(receipt.get("external_witness_id"), str) or not receipt["external_witness_id"]:
        raise NativeRuntimeProcessDeathVerificationError(
            f"{label}.external_witness_id is missing"
        )
    _object(receipt.get("outcome_owner"), f"{label}.outcome_owner")
    return receipt, key


def _string_set(value: Any, label: str) -> set[str]:
    values = _array(value, label)
    if any(not isinstance(item, str) or not item for item in values):
        raise NativeRuntimeProcessDeathVerificationError(
            f"{label} must contain only non-empty strings"
        )
    result = set(values)
    if len(result) != len(values):
        raise NativeRuntimeProcessDeathVerificationError(f"{label} contains duplicates")
    return result


def _work_info(value: Any, label: str, *, periodic: bool) -> dict[str, Any]:
    info = _object(value, label)
    work_uuid = _canonical(info.get("uuid"), UUID_PATTERN, f"{label}.uuid")
    state = info.get("state")
    if not isinstance(state, str):
        raise NativeRuntimeProcessDeathVerificationError(f"{label}.state must be a string")
    _nonnegative_int(info.get("run_attempt_count"), f"{label}.run_attempt_count")
    tags = _string_set(info.get("tags"), f"{label}.tags")
    _require_equal(info.get("periodic"), periodic, f"{label}.periodic")
    return {"uuid": work_uuid, "state": state, "tags": tags}


def _tagged_work_infos(value: Any, label: str) -> list[dict[str, Any]]:
    parsed = []
    for index, raw in enumerate(_array(value, label)):
        info = _object(raw, f"{label}[{index}]")
        periodic = info.get("periodic")
        if not isinstance(periodic, bool):
            raise NativeRuntimeProcessDeathVerificationError(
                f"{label}[{index}].periodic must be a boolean"
            )
        parsed.append(_work_info(info, f"{label}[{index}]", periodic=periodic))
        if parsed[-1]["state"] not in WORK_INFO_STATES:
            raise NativeRuntimeProcessDeathVerificationError(
                f"{label}[{index}].state is invalid"
            )
        if RECOVERY_WORK_TAG not in parsed[-1]["tags"]:
            raise NativeRuntimeProcessDeathVerificationError(
                f"{label}[{index}] is missing the recovery tag"
            )
    uuids = [info["uuid"] for info in parsed]
    if len(set(uuids)) != len(uuids):
        raise NativeRuntimeProcessDeathVerificationError(f"{label} contains duplicate UUIDs")
    return parsed


def _workmanager_quiesce_evidence(
    value: Any,
    *,
    exact_uuid: str,
    periodic_uuid: str,
    quiesce_request_elapsed_realtime_ms: int,
    quiesced_elapsed_realtime_ms: int,
) -> int:
    evidence = _object(value, "WorkManager quiesce evidence")
    expected_fields = {
        "exact_uuid",
        "periodic_uuid",
        "cancel_started_elapsed_realtime_ms",
        "cancel_completed_elapsed_realtime_ms",
        "before_tagged_work_infos",
        "after_tagged_work_infos",
    }
    if set(evidence) != expected_fields:
        raise NativeRuntimeProcessDeathVerificationError(
            "WorkManager quiesce evidence fields are not exact"
        )
    _require_equal(evidence.get("exact_uuid"), exact_uuid, "quiesce exact UUID")
    _require_equal(evidence.get("periodic_uuid"), periodic_uuid, "quiesce periodic UUID")
    cancel_started = _positive_int(
        evidence.get("cancel_started_elapsed_realtime_ms"),
        "WorkManager cancellation monotonic start",
    )
    cancel_completed = _positive_int(
        evidence.get("cancel_completed_elapsed_realtime_ms"),
        "WorkManager cancellation monotonic completion",
    )
    if not (
        quiesce_request_elapsed_realtime_ms
        <= cancel_started
        <= cancel_completed
        <= quiesced_elapsed_realtime_ms
    ):
        raise NativeRuntimeProcessDeathVerificationError(
            "WorkManager quiesce monotonic cancellation timeline is invalid"
        )
    before = _tagged_work_infos(
        evidence.get("before_tagged_work_infos"),
        "pre-quiesce tagged WorkInfo",
    )
    unfinished_before = [
        info for info in before if info["state"] not in {"succeeded", "failed", "cancelled"}
    ]
    if not {exact_uuid, periodic_uuid}.issubset(
        {info["uuid"] for info in unfinished_before}
    ):
        raise NativeRuntimeProcessDeathVerificationError(
            "pre-quiesce unfinished WorkInfo set omits the required recovery pair"
        )
    after = _tagged_work_infos(
        evidence.get("after_tagged_work_infos"),
        "post-quiesce tagged WorkInfo",
    )
    after_by_uuid = {info["uuid"]: info for info in after}
    labels = {
        exact_uuid: "exact",
        periodic_uuid: "periodic",
    }
    for before_info in unfinished_before:
        uuid = before_info["uuid"]
        label = labels.get(uuid, f"additional {uuid}")
        info = after_by_uuid.get(uuid)
        if info is None or info["state"] != "cancelled":
            raise NativeRuntimeProcessDeathVerificationError(
                f"post-quiesce {label} WorkInfo is not cancelled"
            )
    unfinished_after = [
        info for info in after if info["state"] not in {"succeeded", "failed", "cancelled"}
    ]
    if unfinished_after:
        raise NativeRuntimeProcessDeathVerificationError(
            "post-quiesce tagged WorkInfo remains unfinished"
        )
    return len(unfinished_before)


def _workmanager_competing_quiesce_evidence(
    value: Any,
    *,
    exact_uuid: str,
    periodic_uuid: str,
    quiesce_request_elapsed_realtime_ms: int,
    quiesced_elapsed_realtime_ms: int,
) -> int:
    evidence = _object(value, "WorkManager competing quiesce evidence")
    expected_fields = {
        "exact_uuid",
        "periodic_uuid",
        "cancel_started_elapsed_realtime_ms",
        "cancel_completed_elapsed_realtime_ms",
        "cancelled_competing_uuids",
        "before_tagged_work_infos",
        "after_tagged_work_infos",
    }
    if set(evidence) != expected_fields:
        raise NativeRuntimeProcessDeathVerificationError(
            "WorkManager competing quiesce evidence fields are not exact"
        )
    _require_equal(evidence.get("exact_uuid"), exact_uuid, "competing quiesce exact UUID")
    _require_equal(
        evidence.get("periodic_uuid"),
        periodic_uuid,
        "competing quiesce periodic UUID",
    )
    cancel_started = _positive_int(
        evidence.get("cancel_started_elapsed_realtime_ms"),
        "competing WorkManager cancellation monotonic start",
    )
    cancel_completed = _positive_int(
        evidence.get("cancel_completed_elapsed_realtime_ms"),
        "competing WorkManager cancellation monotonic completion",
    )
    if not (
        quiesce_request_elapsed_realtime_ms
        <= cancel_started
        <= cancel_completed
        <= quiesced_elapsed_realtime_ms
    ):
        raise NativeRuntimeProcessDeathVerificationError(
            "WorkManager competing quiesce monotonic cancellation timeline is invalid"
        )
    before = _tagged_work_infos(
        evidence.get("before_tagged_work_infos"),
        "pre-competing-quiesce tagged WorkInfo",
    )
    unfinished_before = [
        info for info in before if info["state"] not in {"succeeded", "failed", "cancelled"}
    ]
    required = {exact_uuid, periodic_uuid}
    unfinished_before_uuids = {info["uuid"] for info in unfinished_before}
    if not required.issubset(unfinished_before_uuids):
        raise NativeRuntimeProcessDeathVerificationError(
            "pre-competing-quiesce unfinished WorkInfo set omits the required recovery pair"
        )
    raw_cancelled = _array(
        evidence.get("cancelled_competing_uuids"),
        "cancelled competing UUIDs",
    )
    cancelled = [
        _canonical(value, UUID_PATTERN, f"cancelled competing UUIDs[{index}]")
        for index, value in enumerate(raw_cancelled)
    ]
    if len(cancelled) != len(set(cancelled)):
        raise NativeRuntimeProcessDeathVerificationError(
            "cancelled competing UUIDs contain duplicates"
        )
    expected_cancelled = unfinished_before_uuids - required
    if set(cancelled) != expected_cancelled:
        raise NativeRuntimeProcessDeathVerificationError(
            "cancelled competing UUIDs do not equal the additional unfinished WorkInfo set"
        )
    after = _tagged_work_infos(
        evidence.get("after_tagged_work_infos"),
        "post-competing-quiesce tagged WorkInfo",
    )
    after_by_uuid = {info["uuid"]: info for info in after}
    for uuid in required:
        info = after_by_uuid.get(uuid)
        if info is None or info["state"] in {"succeeded", "failed", "cancelled"}:
            raise NativeRuntimeProcessDeathVerificationError(
                f"post-competing-quiesce required WorkInfo {uuid} is not preserved"
            )
    for uuid in expected_cancelled:
        info = after_by_uuid.get(uuid)
        if info is None or info["state"] != "cancelled":
            raise NativeRuntimeProcessDeathVerificationError(
                f"post-competing-quiesce additional WorkInfo {uuid} is not cancelled"
            )
    unfinished_after = {
        info["uuid"]
        for info in after
        if info["state"] not in {"succeeded", "failed", "cancelled"}
    }
    if unfinished_after != required:
        raise NativeRuntimeProcessDeathVerificationError(
            "post-competing-quiesce unfinished WorkInfo set is not the required pair"
        )
    return len(expected_cancelled)


def _required_workmanager_system_jobs(
    value: Any,
    *,
    exact_uuid: str,
    exact_generation: int,
    periodic_uuid: str,
    periodic_generation: int,
) -> tuple[str, int, int]:
    evidence = _object(value, "required WorkManager system jobs")
    if set(evidence) != {"namespace", "exact", "periodic"}:
        raise NativeRuntimeProcessDeathVerificationError(
            "required WorkManager system job fields are not exact"
        )
    namespace = evidence.get("namespace")
    _require_equal(
        namespace,
        WORKMANAGER_JOB_NAMESPACE,
        "required WorkManager system job namespace",
    )

    def required_job(
        kind: str,
        *,
        expected_uuid: str,
        expected_generation: int,
    ) -> int:
        job = _object(evidence.get(kind), f"required {kind} WorkManager system job")
        if set(job) != {"work_uuid", "generation", "job_id"}:
            raise NativeRuntimeProcessDeathVerificationError(
                f"required {kind} WorkManager system job fields are not exact"
            )
        _require_equal(
            _canonical(
                job.get("work_uuid"),
                UUID_PATTERN,
                f"required {kind} WorkManager system job UUID",
            ),
            expected_uuid,
            f"required {kind} WorkManager system job UUID",
        )
        _require_equal(
            _nonnegative_int(
                job.get("generation"),
                f"required {kind} WorkManager system job generation",
            ),
            expected_generation,
            f"required {kind} WorkManager system job generation",
        )
        return _nonnegative_int(
            job.get("job_id"),
            f"required {kind} WorkManager system job ID",
        )

    exact_job_id = required_job(
        "exact",
        expected_uuid=exact_uuid,
        expected_generation=exact_generation,
    )
    periodic_job_id = required_job(
        "periodic",
        expected_uuid=periodic_uuid,
        expected_generation=periodic_generation,
    )
    if exact_job_id == periodic_job_id:
        raise NativeRuntimeProcessDeathVerificationError(
            "required WorkManager system jobs share one job ID"
        )
    assert isinstance(namespace, str)
    return namespace, exact_job_id, periodic_job_id


def _deadline_watchdog_quiesce_evidence(
    value: Any,
    *,
    quiesce_request_elapsed_realtime_ms: int,
    quiesced_elapsed_realtime_ms: int,
) -> int:
    evidence = _object(value, "deadline watchdog quiesce evidence")
    expected_fields = {
        "before_pending_job_ids",
        "cancelled_job_ids",
        "after_pending_job_ids",
        "cancel_started_elapsed_realtime_ms",
        "cancel_completed_elapsed_realtime_ms",
    }
    if set(evidence) != expected_fields:
        raise NativeRuntimeProcessDeathVerificationError(
            "deadline watchdog quiesce evidence fields are not exact"
        )

    def job_ids(field: str) -> list[int]:
        values = [
            _positive_int(item, f"deadline watchdog quiesce {field}[{index}]")
            for index, item in enumerate(
                _array(evidence.get(field), f"deadline watchdog quiesce {field}")
            )
        ]
        if len(values) != len(set(values)):
            raise NativeRuntimeProcessDeathVerificationError(
                f"deadline watchdog quiesce {field} contains duplicate job IDs"
            )
        return values

    expected_job_ids = list(DEADLINE_JOB_COMPONENTS)
    before = job_ids("before_pending_job_ids")
    cancelled = job_ids("cancelled_job_ids")
    after = job_ids("after_pending_job_ids")
    _require_equal(
        before,
        expected_job_ids,
        "deadline watchdog pre-quiesce pending job IDs",
    )
    _require_equal(
        cancelled,
        expected_job_ids,
        "deadline watchdog cancelled job IDs",
    )
    _require_equal(after, [], "deadline watchdog post-quiesce pending job IDs")
    cancel_started = _positive_int(
        evidence.get("cancel_started_elapsed_realtime_ms"),
        "deadline watchdog cancellation monotonic start",
    )
    cancel_completed = _positive_int(
        evidence.get("cancel_completed_elapsed_realtime_ms"),
        "deadline watchdog cancellation monotonic completion",
    )
    if not (
        quiesce_request_elapsed_realtime_ms
        <= cancel_started
        <= cancel_completed
        <= quiesced_elapsed_realtime_ms
    ):
        raise NativeRuntimeProcessDeathVerificationError(
            "deadline watchdog quiesce monotonic cancellation timeline is invalid"
        )
    return len(before)


def _worker_invocation(value: Any, label: str) -> dict[str, Any]:
    invocation = _object(value, label)
    expected_keys = {
        "recorded_unix_ms",
        "pid",
        "work_uuid",
        "run_attempt_count",
        "tags",
        "target",
    }
    if set(invocation) != expected_keys:
        raise NativeRuntimeProcessDeathVerificationError(
            f"{label} fields are not exact: {sorted(invocation)}"
        )
    recorded_unix_ms = _positive_int(
        invocation.get("recorded_unix_ms"), f"{label}.recorded_unix_ms"
    )
    pid = _positive_int(invocation.get("pid"), f"{label}.pid")
    work_uuid = _canonical(invocation.get("work_uuid"), UUID_PATTERN, f"{label}.work_uuid")
    run_attempt_count = _nonnegative_int(
        invocation.get("run_attempt_count"), f"{label}.run_attempt_count"
    )
    tags = _string_set(invocation.get("tags"), f"{label}.tags")
    target = _object(invocation.get("target"), f"{label}.target")
    scope = target.get("scope")
    if scope == "all_native_effects":
        if set(target) != {"scope"}:
            raise NativeRuntimeProcessDeathVerificationError(
                f"{label}.target all-effects fields are not exact"
            )
        parsed_target: dict[str, Any] = {"scope": scope}
    elif scope == "exact_effect":
        expected_target_keys = {
            "scope",
            "effect_id",
            "next_attempt",
            "lease_until_unix_ms",
        }
        if set(target) != expected_target_keys:
            raise NativeRuntimeProcessDeathVerificationError(
                f"{label}.target exact-effect fields are not exact"
            )
        parsed_target = {
            "scope": scope,
            "effect_id": _canonical(
                target.get("effect_id"), EFFECT_PATTERN, f"{label}.target.effect_id"
            ),
            "next_attempt": _positive_int(
                target.get("next_attempt"), f"{label}.target.next_attempt"
            ),
            "lease_until_unix_ms": _positive_int(
                target.get("lease_until_unix_ms"),
                f"{label}.target.lease_until_unix_ms",
            ),
        }
    else:
        raise NativeRuntimeProcessDeathVerificationError(
            f"{label}.target.scope is invalid: {scope!r}"
        )
    return {
        "recorded_unix_ms": recorded_unix_ms,
        "pid": pid,
        "work_uuid": work_uuid,
        "run_attempt_count": run_attempt_count,
        "tags": tags,
        "target": parsed_target,
    }


def _verified_service_start(value: Any, label: str) -> dict[str, Any]:
    start = _object(value, label)
    expected = {
        "ordinal",
        "pid",
        "start_id",
        "framework_flags",
        "redelivered",
        "retry",
        "kind",
        "recorded_unix_ms",
        "recorded_elapsed_realtime_ms",
    }
    if set(start) != expected:
        raise NativeRuntimeProcessDeathVerificationError(
            f"{label} fields are not exact: {sorted(start)}"
        )
    parsed = {
        "ordinal": _positive_int(start.get("ordinal"), f"{label}.ordinal"),
        "pid": _positive_int(start.get("pid"), f"{label}.pid"),
        "start_id": _positive_int(start.get("start_id"), f"{label}.start_id"),
        "framework_flags": _nonnegative_int(
            start.get("framework_flags"), f"{label}.framework_flags"
        ),
        "recorded_unix_ms": _positive_int(
            start.get("recorded_unix_ms"), f"{label}.recorded_unix_ms"
        ),
        "recorded_elapsed_realtime_ms": _nonnegative_int(
            start.get("recorded_elapsed_realtime_ms"),
            f"{label}.recorded_elapsed_realtime_ms",
        ),
        "redelivered": start.get("redelivered"),
        "retry": start.get("retry"),
        "kind": start.get("kind"),
    }
    if not isinstance(parsed["redelivered"], bool) or not isinstance(parsed["retry"], bool):
        raise NativeRuntimeProcessDeathVerificationError(
            f"{label} redelivered/retry fields must be booleans"
        )
    if parsed["redelivered"] != bool(parsed["framework_flags"] & 0x1):
        raise NativeRuntimeProcessDeathVerificationError(
            f"{label} redelivery boolean contradicts START_FLAG_REDELIVERY"
        )
    if parsed["retry"] != bool(parsed["framework_flags"] & 0x2):
        raise NativeRuntimeProcessDeathVerificationError(
            f"{label} retry boolean contradicts START_FLAG_RETRY"
        )
    if parsed["kind"] not in {
        "durable_dispatch",
        "durable_recovery",
        "notification_stop",
        "sticky_recovery",
    }:
        raise NativeRuntimeProcessDeathVerificationError(
            f"{label}.kind is invalid: {parsed['kind']!r}"
        )
    return parsed


def _read_jobscheduler_evidence(path: Path, label: str) -> str:
    try:
        value = path.read_text(encoding="utf-8", errors="replace")
    except OSError as error:
        raise NativeRuntimeProcessDeathVerificationError(
            f"cannot read {label} {path}: {error}"
        ) from error
    if not value.strip():
        raise NativeRuntimeProcessDeathVerificationError(f"{label} is empty")
    return value


_JOB_HEADER_PATTERN = re.compile(
    r"(?m)^  JOB (?:(?P<namespace>[^:\s]+):)?#?"
    r"(?P<uid>u\d+a\d+|\d+)/(?P<job_id>-?\d+):"
)


def _normalized_component(value: str) -> str:
    package, separator, class_name = value.partition("/")
    if not separator:
        return value
    if class_name.startswith("."):
        class_name = package + class_name
    return f"{package}/{class_name}"


def _snapshot_uid(value: str) -> int:
    markers = re.findall(r"(?m)^netpilot_app_uid=(.*)$", value)
    if len(markers) != 1 or not re.fullmatch(r"[1-9]\d*", markers[0]):
        raise NativeRuntimeProcessDeathVerificationError("ambiguous JobScheduler app uid")
    return int(markers[0])


def _contains_component(text: str, component: str) -> bool:
    # JobScheduler may decorate a flattened component with a tag/namespace.
    # An unrelated package ending with the target package is not a match.
    return re.search(r"(?<![\w./])" + re.escape(component) + r"(?![\w.$/])", text) is not None


def _recovery_job(
    block: str, app_uid: int, label: str
) -> _JobSchedulerJob | None:
    # Job IDs are per UID. Another package may even use the same service class.
    # Exclude a colliding slot only when header, Source and Service all agree.
    line = block.partition("\n")[0]
    services = re.findall(r"(?m)^[ \t]+Service:(.*)$", block)
    component = _normalized_component(services[0].strip()) if services else ""
    if not (
        any(f"/{slot}:" in line for slot in DEADLINE_JOB_COMPONENTS)
        or component == WORKMANAGER_JOB_SERVICE
        or component in DEADLINE_JOB_COMPONENTS.values()
        or _contains_component(line, WORKMANAGER_JOB_SERVICE)
        or any(_contains_component(line, name) for name in DEADLINE_JOB_COMPONENTS.values())
    ):
        return None
    invalid = NativeRuntimeProcessDeathVerificationError(
        f"{label} has ambiguous recovery job ownership"
    )
    header = _JOB_HEADER_PATTERN.match(line)
    sources = re.findall(r"(?m)^[ \t]+Source:(.*)$", block)
    if header is None or len(sources) != 1 or len(services) != 1:
        raise invalid
    source = re.fullmatch(r"\s+uid=(\S+)\s+user=(\d+)\s+pkg=([\w.]+)\s*", sources[0])
    if source is None or source[1] != header["uid"]:
        raise invalid
    uid = source[1]
    if uid.isdecimal():
        owner = int(uid)
    else:
        # Android's u<user>a<app-index> form for ordinary application UIDs.
        encoded = re.fullmatch(r"u(\d+)a(\d+)", uid)
        if encoded is None or int(encoded[2]) >= 10_000:
            raise invalid
        owner = int(encoded[1]) * 100_000 + 10_000 + int(encoded[2])
    # On newer platforms a job tag may precede the namespace.
    displayed = re.sub(r"^#[^#\s]+#", "", line.split()[-1])
    if header["namespace"]:
        displayed = displayed.removeprefix(f"@{header['namespace']}@")
    if (
        owner // 100_000 != int(source[2])
        or not re.fullmatch(re.escape(source[3]) + r"/[\w.$]+", component)
        or _normalized_component(displayed) != component
        or (owner == app_uid) != (source[3] == PACKAGE_NAME)
    ):
        raise invalid
    if owner != app_uid:
        return None
    job_id = int(header["job_id"])
    if component in DEADLINE_JOB_COMPONENTS.values() and job_id not in DEADLINE_JOB_COMPONENTS:
        raise NativeRuntimeProcessDeathVerificationError(f"{label} deadline job has an unknown slot")
    return _JobSchedulerJob(int(source[2]), header["namespace"], job_id, component)


def _jobscheduler_jobs(
    value: str,
    label: str,
    *,
    allow_empty: bool = False,
) -> list[_JobSchedulerJob]:
    return [
        job
        for job, _block in _jobscheduler_job_blocks(
            value,
            label,
            allow_empty=allow_empty,
        )
    ]


def _jobscheduler_job_blocks(
    value: str,
    label: str,
    *,
    allow_empty: bool = False,
) -> list[tuple[_JobSchedulerJob, str]]:
    app_uid = _snapshot_uid(value)
    pending_queue = re.search(r"(?m)^Pending queue:\s*$", value)
    top_level_end = pending_queue.start() if pending_queue is not None else len(value)
    headers = list(re.finditer(r"(?m)^  JOB .*", value[:top_level_end]))
    jobs: list[tuple[_JobSchedulerJob, str]] = []
    for index, line in enumerate(headers):
        end = headers[index + 1].start() if index + 1 < len(headers) else top_level_end
        block = value[line.start():end]
        job = _recovery_job(block, app_uid, label)
        if job is not None:
            jobs.append((job, block))
    if not jobs and not allow_empty:
        raise NativeRuntimeProcessDeathVerificationError(
            f"{label} contains no parseable top-level jobs"
        )
    return jobs


def _require_no_workmanager_quiescence_slots(value: str, label: str) -> None:
    top_level = [
        job
        for job in _jobscheduler_jobs(value, label, allow_empty=True)
        if job.component == WORKMANAGER_JOB_SERVICE
    ]
    if top_level:
        raise NativeRuntimeProcessDeathVerificationError(
            f"{label} still contains app "
            "SystemJobService jobs in the top-level Job store"
        )

    pending = re.search(
        r"(?ms)^Pending queue:\s*\n(?P<body>.*?)(?=^Active jobs:\s*$)",
        value,
    )
    active = re.search(
        r"(?ms)^Active jobs:\s*\n(?P<body>.*?)(?=^[A-Za-z][^\n]*:\s*$|\Z)",
        value,
    )
    if pending is None or active is None:
        raise NativeRuntimeProcessDeathVerificationError(
            f"{label} is missing Pending queue or Active jobs"
        )
    for section_name, body in (
        ("Pending queue", pending.group("body")),
        ("Active jobs", active.group("body")),
    ):
        if _contains_component(body, WORKMANAGER_JOB_SERVICE):
            raise NativeRuntimeProcessDeathVerificationError(
                f"{label} still contains app "
                f"SystemJobService jobs in {section_name}"
            )


def _require_workmanager_recovery_slots(
    value: str,
    label: str,
    *,
    namespace: str,
    exact_job_id: int,
    periodic_job_id: int,
    device_api: int,
) -> None:
    workmanager_blocks = [
        (job, block)
        for job, block in _jobscheduler_job_blocks(
            value,
            label,
            allow_empty=True,
        )
        if job.component == WORKMANAGER_JOB_SERVICE
    ]
    if len(workmanager_blocks) != 2:
        raise NativeRuntimeProcessDeathVerificationError(
            f"{label} must preserve exactly two WorkManager recovery jobs, "
            f"got {len(workmanager_blocks)}"
        )
    expected_jobs = {
        exact_job_id: "exact",
        periodic_job_id: "periodic",
    }
    matched_indexes: set[int] = set()
    expected_namespace = None if device_api < 34 else namespace
    for job_id, kind in expected_jobs.items():
        matches = [
            index
            for index, (job, _block) in enumerate(workmanager_blocks)
            if job.namespace == expected_namespace and job.job_id == job_id
        ]
        if len(matches) != 1:
            raise NativeRuntimeProcessDeathVerificationError(
                f"{label} does not preserve exactly one {kind} WorkManager "
                f"system job {expected_namespace}:{job_id}"
            )
        matched_indexes.add(matches[0])
    if len(matched_indexes) != 2:
        raise NativeRuntimeProcessDeathVerificationError(
            f"{label} maps the exact and periodic WorkManager identities to the same job"
        )


def _require_deadline_job_mapping(
    jobs: list[_JobSchedulerJob],
    label: str,
) -> None:
    found = 0
    for job_id, expected_component in DEADLINE_JOB_COMPONENTS.items():
        matches = [job for job in jobs if job.job_id == job_id]
        if not matches:
            continue
        if len(matches) != 1:
            raise NativeRuntimeProcessDeathVerificationError(
                f"{label} must contain one top-level deadline job {job_id}, got {len(matches)}"
            )
        job = matches[0]
        if job.namespace is not None:
            raise NativeRuntimeProcessDeathVerificationError(
                f"{label} deadline job {job_id} is unexpectedly namespaced"
            )
        _require_equal(
            job.component,
            expected_component,
            f"{label} deadline job {job_id} component",
        )
        found += 1
    if found == 0:
        raise NativeRuntimeProcessDeathVerificationError(
            f"{label} contains no top-level deadline watchdog job"
        )


def _require_no_deadline_jobs(value: str, label: str, *, device_api: int) -> None:
    jobs = _jobscheduler_jobs(value, label, allow_empty=True)
    components = set(DEADLINE_JOB_COMPONENTS.values())
    top_level = [
        job
        for job in jobs
        if job.job_id in DEADLINE_JOB_COMPONENTS or job.component in components
    ]
    if top_level:
        raise NativeRuntimeProcessDeathVerificationError(
            f"{label} still contains top-level deadline watchdog jobs"
        )
    current_end = r"^Concurrency:" if device_api == 29 else r"^Idle contexts \("
    current = re.search(
        rf"(?ms)^Pending queue:\s*\n(?P<body>.*?)(?={current_end})",
        value,
    )
    if current is None:
        raise NativeRuntimeProcessDeathVerificationError(
            f"{label} is missing the current pending/active JobScheduler sections"
        )
    # Current slots may use either flattened class spelling.
    components.update(
        component.replace(f"/{PACKAGE_NAME}.", "/.")
        for component in DEADLINE_JOB_COMPONENTS.values()
    )
    if any(_contains_component(current.group("body"), component) for component in components):
        raise NativeRuntimeProcessDeathVerificationError(
            f"{label} still contains pending/active deadline watchdog jobs"
        )


def _deadline_invocation(value: Any, label: str) -> dict[str, Any]:
    invocation = _object(value, label)
    expected_keys = {
        "recorded_unix_ms",
        "pid",
        "job_id",
        "slot",
        "token",
        "ordinal",
        "rearm_confirmed",
    }
    if set(invocation) != expected_keys:
        raise NativeRuntimeProcessDeathVerificationError(
            f"{label} fields are not exact: {sorted(invocation)}"
        )
    slot = invocation.get("slot")
    if slot not in DEADLINE_JOB_SLOTS:
        raise NativeRuntimeProcessDeathVerificationError(
            f"{label}.slot is invalid: {slot!r}"
        )
    job_id = _positive_int(invocation.get("job_id"), f"{label}.job_id")
    _require_equal(job_id, DEADLINE_JOB_SLOTS[slot], f"{label} slot/job mapping")
    ordinal = _positive_int(invocation.get("ordinal"), f"{label}.ordinal")
    expected_parity = 1 if slot == "a" else 0
    if ordinal % 2 != expected_parity:
        raise NativeRuntimeProcessDeathVerificationError(
            f"{label}.ordinal does not alternate with slot {slot}"
        )
    _require_equal(invocation.get("rearm_confirmed"), True, f"{label}.rearm_confirmed")
    return {
        "recorded_unix_ms": _positive_int(
            invocation.get("recorded_unix_ms"), f"{label}.recorded_unix_ms"
        ),
        "pid": _positive_int(invocation.get("pid"), f"{label}.pid"),
        "job_id": job_id,
        "slot": slot,
        "token": _canonical(invocation.get("token"), UUID_PATTERN, f"{label}.token"),
        "ordinal": ordinal,
    }


def _persistent_restart_suppression(
    value: Any,
    label: str,
    *,
    wake_evidence_mode: str,
) -> dict[str, int]:
    evidence = _object(value, label)
    expected = {
        "schema_version",
        "scenario",
        "wake_evidence_mode",
        "suppressed_callback_count",
        "production_mode",
        "selected_mode",
        "pid",
        "recorded_unix_ms",
        "recorded_elapsed_realtime_ms",
    }
    if set(evidence) != expected:
        raise NativeRuntimeProcessDeathVerificationError(
            f"{label} fields are not exact: {sorted(evidence)}"
        )
    _require_equal(evidence.get("schema_version"), 1, f"{label}.schema_version")
    _require_equal(evidence.get("scenario"), SCENARIO, f"{label}.scenario")
    _require_equal(
        evidence.get("wake_evidence_mode"),
        wake_evidence_mode,
        f"{label}.wake_evidence_mode",
    )
    _require_equal(
        evidence.get("production_mode"),
        "sticky",
        f"{label}.production_mode",
    )
    _require_equal(
        evidence.get("selected_mode"),
        "not_sticky",
        f"{label}.selected_mode",
    )
    return {
        "suppressed_callback_count": _positive_int(
            evidence.get("suppressed_callback_count"),
            f"{label}.suppressed_callback_count",
        ),
        "pid": _positive_int(evidence.get("pid"), f"{label}.pid"),
        "recorded_unix_ms": _positive_int(
            evidence.get("recorded_unix_ms"),
            f"{label}.recorded_unix_ms",
        ),
        "recorded_elapsed_realtime_ms": _positive_int(
            evidence.get("recorded_elapsed_realtime_ms"),
            f"{label}.recorded_elapsed_realtime_ms",
        ),
    }


def _require_deadline_process_start(
    path: Path,
    new_pid: int,
    slot: str,
) -> None:
    try:
        activity_manager = path.read_text(encoding="utf-8", errors="replace")
    except OSError as error:
        raise NativeRuntimeProcessDeathVerificationError(
            f"cannot read new-PID ActivityManager start log {path}: {error}"
        ) from error
    expected_component = DEADLINE_JOB_COMPONENTS[DEADLINE_JOB_SLOTS[slot]]
    package, class_name = expected_component.split("/", 1)
    short_class_name = class_name.removeprefix(package)
    component = (
        re.escape(package)
        + r"/(?:"
        + re.escape(class_name)
        + "|"
        + re.escape(short_class_name)
        + ")"
    )
    start_pattern = re.compile(
        rf"(?im)^.*\bActivityManager\b.*\bStart proc\s+{new_pid}:"
        rf"{re.escape(PACKAGE_NAME)}(?:/|:)\S*.*\bfor service\s+\{{{component}\}}"
    )
    if start_pattern.search(activity_manager) is None:
        raise NativeRuntimeProcessDeathVerificationError(
            "new PID ActivityManager start reason is not the attributed deadline JobService"
        )


def _require_sticky_authority_process_start(path: Path, new_pid: int) -> None:
    try:
        activity_manager = path.read_text(encoding="utf-8", errors="replace")
    except OSError as error:
        raise NativeRuntimeProcessDeathVerificationError(
            f"cannot read new-PID ActivityManager start log {path}: {error}"
        ) from error
    start_pattern = re.compile(
        rf"(?im)^.*\bActivityManager\b.*\bStart proc\s+{new_pid}:"
        rf"{re.escape(PACKAGE_NAME)}(?:/|:)\S*.*\bfor service\s+"
        r"\{(?P<component>[^}\s]+)\}"
    )
    components = [
        _normalized_component(match.group("component"))
        for match in start_pattern.finditer(activity_manager)
    ]
    if len(components) != 1:
        raise NativeRuntimeProcessDeathVerificationError(
            "new PID must have exactly one parseable ActivityManager Service hosting source"
        )
    expected = f"{PACKAGE_NAME}/{PACKAGE_NAME}.NetpilotVpnService"
    forbidden = {
        WORKMANAGER_JOB_SERVICE,
        *DEADLINE_JOB_COMPONENTS.values(),
    }
    if components[0] in forbidden:
        raise NativeRuntimeProcessDeathVerificationError(
            "new PID was created by a Worker/direct-deadline JobService, "
            "not START_STICKY"
        )
    if components[0] != expected:
        raise NativeRuntimeProcessDeathVerificationError(
            "new PID ActivityManager hosting source is not NetpilotVpnService"
        )


def _require_workmanager_process_start(
    path: Path,
    *,
    new_pid: int,
    old_exact_work_uuid: str,
    old_exact_work_generation: int,
) -> None:
    try:
        lines = path.read_text(encoding="utf-8", errors="replace").splitlines()
    except OSError as error:
        raise NativeRuntimeProcessDeathVerificationError(
            f"cannot read new-PID WorkManager start log {path}: {error}"
        ) from error
    start_pattern = re.compile(
        rf"\bActivityManager\b.*\bStart proc\s+{new_pid}:"
        rf"{re.escape(PACKAGE_NAME)}(?:/|:)\S*.*\bfor service\s+"
        r"\{(?P<component>[^}\s]+)\}"
    )
    starts = [
        (index, _normalized_component(match.group("component")))
        for index, line in enumerate(lines)
        if (match := start_pattern.search(line)) is not None
    ]
    if len(starts) != 1 or starts[0][1] != WORKMANAGER_JOB_SERVICE:
        raise NativeRuntimeProcessDeathVerificationError(
            "new PID ActivityManager hosting source is not exactly SystemJobService"
        )
    callback_pattern = re.compile(
        rf"\s{new_pid}\s+\d+\s+\w\s+WM-SystemJobService:\s+"
        rf"onStartJob for WorkGenerationalId\(workSpecId="
        rf"{re.escape(old_exact_work_uuid)}, generation={old_exact_work_generation}\)"
    )
    callback_indexes = [
        index for index, line in enumerate(lines) if callback_pattern.search(line)
    ]
    if not callback_indexes or min(callback_indexes) <= starts[0][0]:
        raise NativeRuntimeProcessDeathVerificationError(
            "new PID SystemJobService did not receive the frozen exact WorkSpec"
        )


def verify_native_runtime_process_death(
    *,
    seed_path: Path,
    freeze_path: Path,
    probe_path: Path,
    process_observation_path: Path,
    activity_log_path: Path,
    jobscheduler_before_kill_path: Path,
    jobscheduler_after_new_pid_path: Path,
    old_pid: int,
    new_pid: int,
    require_deadline_watchdog: bool = False,
    require_workmanager_fallback: bool = False,
    jobscheduler_after_quiesce_responsive_1_path: Path | None = None,
    jobscheduler_after_quiesce_responsive_2_path: Path | None = None,
    jobscheduler_after_freeze_path: Path | None = None,
    process_start_log_path: Path | None = None,
    device_api: int = 35,
) -> NativeRuntimeProcessDeathVerification:
    if require_deadline_watchdog and require_workmanager_fallback:
        raise NativeRuntimeProcessDeathVerificationError(
            "deadline and WorkManager fallback modes are mutually exclusive"
        )
    if isinstance(device_api, bool) or device_api < 29:
        raise NativeRuntimeProcessDeathVerificationError(
            f"device API is invalid: {device_api!r}"
        )
    wake_evidence_mode = (
        DIRECT_DEADLINE_WAKE_EVIDENCE_MODE
        if require_deadline_watchdog
        else (
            WORKMANAGER_WAKE_EVIDENCE_MODE
            if require_workmanager_fallback
            else STICKY_AUTHORITY_WAKE_EVIDENCE_MODE
        )
    )
    uses_two_phase_isolation = True
    quiesces_workmanager = wake_evidence_mode in {
        STICKY_AUTHORITY_WAKE_EVIDENCE_MODE,
        DIRECT_DEADLINE_WAKE_EVIDENCE_MODE,
    }
    quiesces_deadline_watchdog = wake_evidence_mode in {
        STICKY_AUTHORITY_WAKE_EVIDENCE_MODE,
        WORKMANAGER_WAKE_EVIDENCE_MODE,
    }
    seed = _load_object(seed_path, "seed evidence")
    frozen = _load_object(freeze_path, "old-process freeze evidence")
    probe = _load_object(probe_path, "recovery probe")
    process_observation = _load_object(
        process_observation_path,
        "host process observation",
    )
    jobscheduler_before_kill = _read_jobscheduler_evidence(
        jobscheduler_before_kill_path,
        "pre-kill JobScheduler evidence",
    )
    jobscheduler_after_new_pid = _read_jobscheduler_evidence(
        jobscheduler_after_new_pid_path,
        "post-new-PID JobScheduler evidence",
    )
    required_isolation_paths = {
        "first responsive post-quiesce JobScheduler snapshot": (
            jobscheduler_after_quiesce_responsive_1_path
        ),
        "second responsive post-quiesce JobScheduler snapshot": (
            jobscheduler_after_quiesce_responsive_2_path
        ),
        "frozen post-quiesce JobScheduler snapshot": jobscheduler_after_freeze_path,
        "new-PID ActivityManager start log": process_start_log_path,
    }
    frozen_deadline_job_ids: set[int] = set()
    missing = [label for label, path in required_isolation_paths.items() if path is None]
    if missing:
        raise NativeRuntimeProcessDeathVerificationError(
            f"{wake_evidence_mode} two-phase isolation verification is missing inputs: "
            + ", ".join(missing)
        )
    old_pid = _positive_int(old_pid, "old pid")
    new_pid = _positive_int(new_pid, "new pid")
    if old_pid == new_pid:
        raise NativeRuntimeProcessDeathVerificationError(f"process did not change: pid={old_pid}")

    _require_equal(seed.get("scenario"), SCENARIO, "seed scenario")
    if wake_evidence_mode == STICKY_AUTHORITY_WAKE_EVIDENCE_MODE:
        assert process_start_log_path is not None
        _require_sticky_authority_process_start(process_start_log_path, new_pid)
    _require_equal(
        seed.get("wake_evidence_mode"),
        wake_evidence_mode,
        "seed wake evidence mode",
    )
    profile_id = seed.get("profile_id")
    if not isinstance(profile_id, str) or not profile_id:
        raise NativeRuntimeProcessDeathVerificationError("seed profile_id is missing")

    _require_equal(frozen.get("ok"), True, "freeze ok")
    _require_equal(frozen.get("scenario"), SCENARIO, "freeze scenario")
    _require_equal(
        frozen.get("wake_evidence_mode"),
        wake_evidence_mode,
        "freeze wake evidence mode",
    )
    _require_equal(frozen.get("old_pid"), old_pid, "freeze old_pid")
    _require_equal(frozen.get("freeze_phase"), FREEZE_PHASE_FROZEN, "freeze phase")
    frozen_unix_ms = _positive_int(frozen.get("frozen_unix_ms"), "process freeze time")
    suppression_field = "persistent_restart_suppression"
    persistent_restart_suppression: dict[str, int] | None = None
    if wake_evidence_mode in {
        DIRECT_DEADLINE_WAKE_EVIDENCE_MODE,
        WORKMANAGER_WAKE_EVIDENCE_MODE,
    }:
        persistent_restart_suppression = _persistent_restart_suppression(
            frozen.get(suppression_field),
            f"{wake_evidence_mode} persistent restart suppression",
            wake_evidence_mode=wake_evidence_mode,
        )
        _require_equal(
            persistent_restart_suppression["pid"],
            old_pid,
            f"{wake_evidence_mode} persistent restart suppression old pid",
        )
        if persistent_restart_suppression["recorded_unix_ms"] > frozen_unix_ms:
            raise NativeRuntimeProcessDeathVerificationError(
                f"{wake_evidence_mode} persistent restart suppression was recorded "
                "after freeze"
            )
    elif suppression_field in frozen:
        raise NativeRuntimeProcessDeathVerificationError(
            f"{wake_evidence_mode} freeze evidence unexpectedly contains "
            "persistent restart suppression"
        )
    quiesce_ready_unix_ms: int | None = None
    quiesce_action_requested_unix_ms: int | None = None
    quiesced_unix_ms: int | None = None
    freeze_action_requested_unix_ms: int | None = None
    quiesce_request_elapsed_realtime_ms: int | None = None
    quiesced_elapsed_realtime_ms: int | None = None
    if uses_two_phase_isolation:
        quiesce_ready_unix_ms = _positive_int(
            frozen.get("quiesce_ready_unix_ms"),
            "isolated quiesce-ready time",
        )
        quiesce_action_requested_unix_ms = _positive_int(
            frozen.get("quiesce_action_requested_unix_ms"),
            "isolated quiesce action request time",
        )
        quiesced_unix_ms = _positive_int(
            frozen.get("quiesced_unix_ms"),
            "isolated quiesced time",
        )
        freeze_action_requested_unix_ms = _positive_int(
            frozen.get("freeze_action_requested_unix_ms"),
            "isolated freeze action request time",
        )
        quiesce_ready_elapsed_realtime_ms = _positive_int(
            frozen.get("quiesce_ready_elapsed_realtime_ms"),
            "isolated quiesce-ready monotonic time",
        )
        quiesce_request_elapsed_realtime_ms = _positive_int(
            frozen.get("quiesce_action_requested_elapsed_realtime_ms"),
            "isolated quiesce request monotonic time",
        )
        quiesced_elapsed_realtime_ms = _positive_int(
            frozen.get("quiesced_elapsed_realtime_ms"),
            "isolated quiesced monotonic time",
        )
        freeze_request_elapsed_realtime_ms = _positive_int(
            frozen.get("freeze_action_requested_elapsed_realtime_ms"),
            "isolated freeze request monotonic time",
        )
        frozen_elapsed_realtime_ms = _positive_int(
            frozen.get("frozen_elapsed_realtime_ms"),
            "isolated frozen monotonic time",
        )
        if not (
            quiesce_ready_elapsed_realtime_ms
            <= quiesce_request_elapsed_realtime_ms
            <= quiesced_elapsed_realtime_ms
            <= freeze_request_elapsed_realtime_ms
            <= frozen_elapsed_realtime_ms
        ):
            raise NativeRuntimeProcessDeathVerificationError(
                "isolated application handshake monotonic timeline is invalid"
            )
        if (
            persistent_restart_suppression is not None
            and persistent_restart_suppression["recorded_elapsed_realtime_ms"]
            > frozen_elapsed_realtime_ms
        ):
            raise NativeRuntimeProcessDeathVerificationError(
                f"{wake_evidence_mode} persistent restart suppression monotonic "
                "time is after freeze"
            )
    old_epoch = _canonical(
        frozen.get("old_process_epoch"), EPOCH_PATTERN, "freeze old_process_epoch"
    )
    _require_equal(frozen.get("old_host_effect_state"), "claimed", "old Host effect state")
    old_attempt = _positive_int(frozen.get("old_attempt"), "old attempt")
    _require_equal(
        frozen.get("old_lease_owner"), f"android-durable-host:{old_epoch}", "old lease owner"
    )
    old_lease_until_unix_ms = _positive_int(
        frozen.get("old_lease_until_unix_ms"), "old lease deadline"
    )

    common_observation_fields = {
        "schema_version",
        "wake_source",
        "wake_evidence_mode",
        "app_uid",
        "old_pid",
        "new_pid",
        "kill_requested_unix_ms",
        "old_pid_exit_observed_unix_ms",
        "new_pid_observed_unix_ms",
        "first_probe_broadcast_unix_ms",
        "probe_broadcast_count",
        "debug_recover_broadcast_count",
    }
    two_phase_observation_fields = {
        "workmanager_quiesce_broadcast_unix_ms",
        "workmanager_quiescence_confirmed_unix_ms",
        "freeze_broadcast_unix_ms",
    }
    if wake_evidence_mode == STICKY_AUTHORITY_WAKE_EVIDENCE_MODE:
        mode_observation_fields = two_phase_observation_fields | {
            "sticky_recovery_recorded_unix_ms",
            "sticky_recovery_attribution_observed_unix_ms",
            "sticky_recovery_start_id",
            "sticky_recovery_framework_flags",
            "sticky_recovery_kind",
        }
    elif require_deadline_watchdog:
        mode_observation_fields = two_phase_observation_fields | {
            "deadline_invocation_recorded_unix_ms",
            "deadline_attribution_observed_unix_ms",
        }
    else:
        mode_observation_fields = two_phase_observation_fields | {
            "workmanager_system_job_attribution_observed_unix_ms",
            "worker_attribution_observed_unix_ms",
        }
    expected_observation_fields = common_observation_fields | mode_observation_fields
    if set(process_observation) != expected_observation_fields:
        raise NativeRuntimeProcessDeathVerificationError(
            "process observation fields are not exact for "
            f"{wake_evidence_mode}: {sorted(process_observation)}"
        )
    _require_equal(process_observation.get("schema_version"), 1, "process observation schema")
    expected_wake_source = {
        STICKY_AUTHORITY_WAKE_EVIDENCE_MODE: "android_start_sticky",
        WORKMANAGER_WAKE_EVIDENCE_MODE: "os_persistent_recovery",
        DIRECT_DEADLINE_WAKE_EVIDENCE_MODE: "direct_deadline_jobscheduler",
    }[wake_evidence_mode]
    _require_equal(
        process_observation.get("wake_source"),
        expected_wake_source,
        "process wake source",
    )
    _require_equal(
        process_observation.get("wake_evidence_mode"),
        wake_evidence_mode,
        "process wake evidence mode",
    )
    _require_equal(process_observation.get("old_pid"), old_pid, "observed old pid")
    _require_equal(process_observation.get("new_pid"), new_pid, "observed new pid")
    _positive_int(process_observation.get("app_uid"), "observed app uid")
    kill_requested_unix_ms = _positive_int(
        process_observation.get("kill_requested_unix_ms"), "kill request time"
    )
    old_pid_exit_observed_unix_ms = _positive_int(
        process_observation.get("old_pid_exit_observed_unix_ms"),
        "old pid exit observation time",
    )
    new_pid_observed_unix_ms = _positive_int(
        process_observation.get("new_pid_observed_unix_ms"),
        "new pid observation time",
    )
    worker_attribution_observed_unix_ms: int | None = None
    workmanager_system_job_attribution_observed_unix_ms: int | None = None
    sticky_recovery_recorded_unix_ms: int | None = None
    sticky_recovery_attribution_observed_unix_ms: int | None = None
    sticky_recovery_start_id: int | None = None
    sticky_recovery_framework_flags: int | None = None
    sticky_recovery_kind: str | None = None
    if wake_evidence_mode == STICKY_AUTHORITY_WAKE_EVIDENCE_MODE:
        sticky_recovery_recorded_unix_ms = _positive_int(
            process_observation.get("sticky_recovery_recorded_unix_ms"),
            "START_STICKY recovery record time",
        )
        sticky_recovery_attribution_observed_unix_ms = _positive_int(
            process_observation.get("sticky_recovery_attribution_observed_unix_ms"),
            "START_STICKY recovery attribution observation time",
        )
        sticky_recovery_start_id = _positive_int(
            process_observation.get("sticky_recovery_start_id"),
            "START_STICKY recovery start ID",
        )
        sticky_recovery_framework_flags = _nonnegative_int(
            process_observation.get("sticky_recovery_framework_flags"),
            "START_STICKY recovery framework flags",
        )
        if sticky_recovery_framework_flags != 0:
            raise NativeRuntimeProcessDeathVerificationError(
                "START_STICKY Authority callback framework flags are not zero"
            )
        sticky_recovery_kind = process_observation.get("sticky_recovery_kind")
        _require_equal(
            sticky_recovery_kind,
            "sticky_recovery",
            "host START_STICKY recovery kind",
        )
    elif not require_deadline_watchdog:
        workmanager_system_job_attribution_observed_unix_ms = _positive_int(
            process_observation.get(
                "workmanager_system_job_attribution_observed_unix_ms"
            ),
            "SystemJobService attribution observation time",
        )
        worker_attribution_observed_unix_ms = _positive_int(
            process_observation.get("worker_attribution_observed_unix_ms"),
            "Worker attribution observation time",
        )
    first_probe_broadcast_unix_ms = _positive_int(
        process_observation.get("first_probe_broadcast_unix_ms"),
        "first probe broadcast time",
    )
    _positive_int(process_observation.get("probe_broadcast_count"), "probe broadcast count")
    _require_equal(
        process_observation.get("debug_recover_broadcast_count"),
        0,
        "debug recover broadcast count",
    )
    deadline_invocation_observed_unix_ms: int | None = None
    deadline_attribution_observed_unix_ms: int | None = None
    if uses_two_phase_isolation:
        assert quiesce_ready_unix_ms is not None
        assert quiesce_action_requested_unix_ms is not None
        assert quiesced_unix_ms is not None
        assert freeze_action_requested_unix_ms is not None
        quiesce_broadcast_unix_ms = _positive_int(
            process_observation.get("workmanager_quiesce_broadcast_unix_ms"),
            "WorkManager quiesce broadcast time",
        )
        quiescence_confirmed_unix_ms = _positive_int(
            process_observation.get("workmanager_quiescence_confirmed_unix_ms"),
            "WorkManager quiescence confirmation time",
        )
        freeze_broadcast_unix_ms = _positive_int(
            process_observation.get("freeze_broadcast_unix_ms"),
            "freeze broadcast time",
        )
        if not (
            quiesce_ready_unix_ms
            <= quiesce_broadcast_unix_ms
            <= quiesce_action_requested_unix_ms
            <= quiesced_unix_ms
            <= quiescence_confirmed_unix_ms
            <= freeze_broadcast_unix_ms
            <= freeze_action_requested_unix_ms
            <= frozen_unix_ms
            <= kill_requested_unix_ms
        ):
            raise NativeRuntimeProcessDeathVerificationError(
                "isolated competing-wake quiesce and freeze timeline is invalid"
            )
    if require_deadline_watchdog:
        deadline_invocation_observed_unix_ms = _positive_int(
            process_observation.get("deadline_invocation_recorded_unix_ms"),
            "deadline invocation record time",
        )
        deadline_attribution_observed_unix_ms = _positive_int(
            process_observation.get("deadline_attribution_observed_unix_ms"),
            "deadline attribution observation time",
        )
        if not (
            kill_requested_unix_ms
            <= deadline_invocation_observed_unix_ms
            <= deadline_attribution_observed_unix_ms
            <= first_probe_broadcast_unix_ms
        ):
            raise NativeRuntimeProcessDeathVerificationError(
                "deadline watchdog attribution timeline is invalid"
            )
    observed_timeline = (
        kill_requested_unix_ms
        <= old_pid_exit_observed_unix_ms
        <= new_pid_observed_unix_ms
    )
    if require_deadline_watchdog:
        observed_timeline = observed_timeline and (
            new_pid_observed_unix_ms <= first_probe_broadcast_unix_ms
        )
    elif wake_evidence_mode == WORKMANAGER_WAKE_EVIDENCE_MODE:
        assert workmanager_system_job_attribution_observed_unix_ms is not None
        assert worker_attribution_observed_unix_ms is not None
        observed_timeline = observed_timeline and (
            new_pid_observed_unix_ms
            <= workmanager_system_job_attribution_observed_unix_ms
            <= worker_attribution_observed_unix_ms
            <= first_probe_broadcast_unix_ms
        )
    else:
        assert sticky_recovery_recorded_unix_ms is not None
        assert sticky_recovery_attribution_observed_unix_ms is not None
        observed_timeline = observed_timeline and (
            kill_requested_unix_ms
            <= sticky_recovery_recorded_unix_ms
            <= sticky_recovery_attribution_observed_unix_ms
            <= first_probe_broadcast_unix_ms
        )
    # This is an absolute recovery deadline, independent of the relative
    # attribution timeline below. Check it first so a late PID observation is
    # not misclassified merely because its dependent timestamps are late too.
    if new_pid_observed_unix_ms >= old_lease_until_unix_ms:
        raise NativeRuntimeProcessDeathVerificationError(
            "new PID was not observed before the old claim lease expired"
        )
    if not observed_timeline:
        raise NativeRuntimeProcessDeathVerificationError(
            "autonomous PID observation did not precede the first read-only probe"
        )
    old_revision = _positive_int(frozen.get("old_resource_revision"), "old revision")
    if old_revision % 2 != 0:
        raise NativeRuntimeProcessDeathVerificationError("old terminal revision is not stable")
    _require_equal(frozen.get("old_runtime_lifecycle"), "foreground_ready", "old lifecycle")
    _require_equal(frozen.get("old_runtime_stable"), True, "old runtime stable")
    _object(frozen.get("old_observed_owner"), "old observed owner")
    old_receipt, old_key = _receipt(frozen.get("old_receipt"), "freeze old_receipt")
    _require_equal(old_key.get("process_epoch"), old_epoch, "old receipt epoch")
    _require_equal(old_key.get("attempt"), old_attempt, "old receipt attempt")
    _require_equal(old_receipt.get("resource_revision"), old_revision, "old receipt revision")
    _require_equal(
        frozen.get("old_observed_owner"),
        old_receipt.get("outcome_owner"),
        "old terminal owner",
    )
    if old_receipt.get("recovery_authorization_fingerprint") is not None:
        raise NativeRuntimeProcessDeathVerificationError(
            "old first-attempt receipt unexpectedly has recovery authorization"
        )
    old_receipt_time = _positive_int(
        old_receipt.get("recorded_unix_ms"), "old receipt time"
    )
    if old_receipt_time > kill_requested_unix_ms:
        raise NativeRuntimeProcessDeathVerificationError(
            "old terminal receipt was recorded after the kill request"
        )
    freeze_fence_opened_unix_ms = (
        quiesce_ready_unix_ms
        if uses_two_phase_isolation
        else frozen_unix_ms
    )
    assert freeze_fence_opened_unix_ms is not None
    if old_receipt_time > freeze_fence_opened_unix_ms:
        raise NativeRuntimeProcessDeathVerificationError(
            "old terminal receipt was recorded after the process-death fence opened"
        )
    _canonical(
        frozen.get("old_commit_fence_fingerprint"),
        SHA256_PATTERN,
        "old commit fence fingerprint",
    )
    workmanager = _object(frozen.get("workmanager"), "freeze WorkManager evidence")
    effect_id = _canonical(
        workmanager.get("effect_id"), EFFECT_PATTERN, "freeze WorkManager effect id"
    )
    _require_equal(effect_id, old_key.get("effect_id"), "freeze WorkManager effect id")
    _require_equal(
        workmanager.get("exact_unique_work_name"),
        f"netpilot-durable-recovery-effect-v1:{effect_id}",
        "exact unique Work name",
    )
    exact_infos = _array(
        workmanager.get("exact_effect_work_infos"),
        "exact effect WorkInfo list",
    )
    if len(exact_infos) != 1:
        raise NativeRuntimeProcessDeathVerificationError(
            f"exact effect WorkInfo must be unique, got {len(exact_infos)}"
        )
    exact_info = _work_info(exact_infos[0], "exact effect WorkInfo", periodic=False)
    if exact_info["state"] not in {"enqueued", "running", "blocked"}:
        raise NativeRuntimeProcessDeathVerificationError(
            f"exact effect WorkInfo is not armed: {exact_info['state']!r}"
        )
    required_exact_tags = {
        "netpilot-durable-recovery",
        f"netpilot-durable-recovery-effect:{effect_id}",
    }
    if not required_exact_tags.issubset(exact_info["tags"]):
        raise NativeRuntimeProcessDeathVerificationError(
            "exact effect WorkInfo tags do not bind the old effect"
        )
    old_exact_work_uuid = exact_info["uuid"]
    old_exact_work_generation = _nonnegative_int(
        _object(exact_infos[0], "exact effect WorkInfo").get("generation"),
        "exact effect WorkInfo.generation",
    )
    if wake_evidence_mode == WORKMANAGER_WAKE_EVIDENCE_MODE:
        assert process_start_log_path is not None
        _require_workmanager_process_start(
            process_start_log_path,
            new_pid=new_pid,
            old_exact_work_uuid=old_exact_work_uuid,
            old_exact_work_generation=old_exact_work_generation,
        )
    _require_equal(
        workmanager.get("periodic_unique_work_name"),
        "netpilot-durable-recovery-safety-net-v1",
        "periodic unique Work name",
    )
    periodic_infos = _array(
        workmanager.get("periodic_safety_net_work_infos"),
        "periodic safety-net WorkInfo list",
    )
    if len(periodic_infos) != 1:
        raise NativeRuntimeProcessDeathVerificationError(
            f"periodic safety-net WorkInfo must be unique, got {len(periodic_infos)}"
        )
    periodic_info = _work_info(
        periodic_infos[0], "periodic safety-net WorkInfo", periodic=True
    )
    if periodic_info["state"] not in {"enqueued", "running", "blocked"}:
        raise NativeRuntimeProcessDeathVerificationError(
            f"periodic safety-net WorkInfo is not armed: {periodic_info['state']!r}"
        )
    if not {
        "netpilot-durable-recovery",
        "netpilot-durable-recovery-safety-net",
    }.issubset(periodic_info["tags"]):
        raise NativeRuntimeProcessDeathVerificationError(
            "periodic safety-net WorkInfo tags are incomplete"
        )
    periodic_work_uuid = periodic_info["uuid"]
    periodic_work_generation = _nonnegative_int(
        _object(periodic_infos[0], "periodic safety-net WorkInfo").get("generation"),
        "periodic safety-net WorkInfo.generation",
    )
    required_workmanager_namespace: str | None = None
    exact_system_job_id: int | None = None
    periodic_system_job_id: int | None = None
    if wake_evidence_mode == WORKMANAGER_WAKE_EVIDENCE_MODE:
        (
            required_workmanager_namespace,
            exact_system_job_id,
            periodic_system_job_id,
        ) = _required_workmanager_system_jobs(
            workmanager.get("required_system_jobs"),
            exact_uuid=old_exact_work_uuid,
            exact_generation=old_exact_work_generation,
            periodic_uuid=periodic_work_uuid,
            periodic_generation=periodic_work_generation,
        )
    elif "required_system_jobs" in workmanager:
        raise NativeRuntimeProcessDeathVerificationError(
            f"{wake_evidence_mode} WorkManager evidence unexpectedly contains "
            "required system job mapping"
        )
    workmanager_suppressed_job_count = 0
    deadline_watchdog_suppressed_job_count = 0
    if quiesces_workmanager:
        assert quiesce_request_elapsed_realtime_ms is not None
        assert quiesced_elapsed_realtime_ms is not None
        workmanager_suppressed_job_count = _workmanager_quiesce_evidence(
            frozen.get("workmanager_quiesce"),
            exact_uuid=old_exact_work_uuid,
            periodic_uuid=periodic_work_uuid,
            quiesce_request_elapsed_realtime_ms=quiesce_request_elapsed_realtime_ms,
            quiesced_elapsed_realtime_ms=quiesced_elapsed_realtime_ms,
        )
        if "workmanager_competing_quiesce" in frozen:
            raise NativeRuntimeProcessDeathVerificationError(
                f"{wake_evidence_mode} freeze evidence unexpectedly contains "
                "WorkManager competing quiesce evidence"
            )
    else:
        if "workmanager_quiesce" in frozen:
            raise NativeRuntimeProcessDeathVerificationError(
                f"{wake_evidence_mode} freeze evidence unexpectedly contains "
                "WorkManager quiesce evidence"
            )
        assert quiesce_request_elapsed_realtime_ms is not None
        assert quiesced_elapsed_realtime_ms is not None
        workmanager_suppressed_job_count = _workmanager_competing_quiesce_evidence(
            frozen.get("workmanager_competing_quiesce"),
            exact_uuid=old_exact_work_uuid,
            periodic_uuid=periodic_work_uuid,
            quiesce_request_elapsed_realtime_ms=quiesce_request_elapsed_realtime_ms,
            quiesced_elapsed_realtime_ms=quiesced_elapsed_realtime_ms,
        )
    if quiesces_deadline_watchdog:
        assert quiesce_request_elapsed_realtime_ms is not None
        assert quiesced_elapsed_realtime_ms is not None
        deadline_watchdog_suppressed_job_count = (
            _deadline_watchdog_quiesce_evidence(
                frozen.get("deadline_watchdog_quiesce"),
                quiesce_request_elapsed_realtime_ms=(
                    quiesce_request_elapsed_realtime_ms
                ),
                quiesced_elapsed_realtime_ms=quiesced_elapsed_realtime_ms,
            )
        )
    elif "deadline_watchdog_quiesce" in frozen:
        raise NativeRuntimeProcessDeathVerificationError(
            f"{wake_evidence_mode} freeze evidence unexpectedly contains "
            "deadline watchdog quiesce evidence"
        )

    app_uid = process_observation.get("app_uid")
    if _snapshot_uid(jobscheduler_before_kill) != app_uid:
        raise NativeRuntimeProcessDeathVerificationError(
            "pre-kill JobScheduler evidence is not bound to the app uid"
        )
    before_jobs = _jobscheduler_jobs(
        jobscheduler_before_kill, "pre-kill JobScheduler evidence", allow_empty=True
    )
    prekill_workmanager_jobs = [
        job for job in before_jobs if job.component == WORKMANAGER_JOB_SERVICE
    ]
    if not prekill_workmanager_jobs:
        raise NativeRuntimeProcessDeathVerificationError(
            "pre-kill JobScheduler evidence has no app SystemJobService backing"
        )
    jobscheduler_exact_uuid_linked = False
    if wake_evidence_mode == WORKMANAGER_WAKE_EVIDENCE_MODE:
        assert required_workmanager_namespace is not None
        assert exact_system_job_id is not None
        assert periodic_system_job_id is not None
        for kind, job_id in (
            ("exact", exact_system_job_id),
            ("periodic", periodic_system_job_id),
        ):
            matches = [
                job
                for job in prekill_workmanager_jobs
                if job.namespace == (
                    None if device_api < 34 else required_workmanager_namespace
                )
                and job.job_id == job_id
            ]
            if len(matches) != 1:
                raise NativeRuntimeProcessDeathVerificationError(
                    "pre-kill JobScheduler evidence does not contain exactly one "
                    f"required {kind} WorkManager system job"
                )
        jobscheduler_exact_uuid_linked = True
    else:
        jobscheduler_exact_uuid_linked = old_exact_work_uuid in jobscheduler_before_kill
    if _snapshot_uid(jobscheduler_after_new_pid) != app_uid:
        raise NativeRuntimeProcessDeathVerificationError(
            "post-new-PID JobScheduler evidence is not bound to the app uid"
        )
    if wake_evidence_mode == WORKMANAGER_WAKE_EVIDENCE_MODE:
        after_jobs = _jobscheduler_jobs(
            jobscheduler_after_new_pid, "post-new-PID JobScheduler evidence", allow_empty=True
        )
        if not any(job.component == WORKMANAGER_JOB_SERVICE for job in after_jobs):
            raise NativeRuntimeProcessDeathVerificationError(
                "post-new-PID JobScheduler evidence has no app SystemJobService backing"
            )
    if uses_two_phase_isolation:
        _require_deadline_job_mapping(before_jobs, "pre-kill JobScheduler evidence")
        quiesce_paths = (
            (
                "first responsive post-quiesce JobScheduler snapshot",
                jobscheduler_after_quiesce_responsive_1_path,
            ),
            (
                "second responsive post-quiesce JobScheduler snapshot",
                jobscheduler_after_quiesce_responsive_2_path,
            ),
            (
                "frozen post-quiesce JobScheduler snapshot",
                jobscheduler_after_freeze_path,
            ),
        )
        for label, path in quiesce_paths:
            assert path is not None
            snapshot = _read_jobscheduler_evidence(path, label)
            if _snapshot_uid(snapshot) != app_uid:
                raise NativeRuntimeProcessDeathVerificationError(
                    f"{label} is not bound to the app uid"
                )
            if quiesces_workmanager:
                _require_no_workmanager_quiescence_slots(snapshot, label)
            else:
                assert required_workmanager_namespace is not None
                assert exact_system_job_id is not None
                assert periodic_system_job_id is not None
                _require_workmanager_recovery_slots(
                    snapshot,
                    label,
                    namespace=required_workmanager_namespace,
                    exact_job_id=exact_system_job_id,
                    periodic_job_id=periodic_system_job_id,
                    device_api=device_api,
                )
            if not quiesces_deadline_watchdog:
                jobs = _jobscheduler_jobs(snapshot, label)
                # The direct watchdog is a rolling A/B chain. Its initial arm publishes both
                # slots, then every accepted callback confirms the alternate slot before the
                # current job finishes. A quiescence snapshot must therefore retain at least
                # one correctly mapped direct baton; requiring both would reject a healthy chain
                # between callbacks.
                _require_deadline_job_mapping(jobs, label)
                if label == "frozen post-quiesce JobScheduler snapshot":
                    frozen_deadline_job_ids = {
                        job.job_id
                        for job in jobs
                        if job.job_id in DEADLINE_JOB_COMPONENTS
                    }
            else:
                _require_no_deadline_jobs(snapshot, label, device_api=device_api)

    _require_equal(probe.get("ok"), True, "probe ok")
    _require_equal(probe.get("scenario"), SCENARIO, "probe scenario")
    _require_equal(
        probe.get("wake_evidence_mode"),
        wake_evidence_mode,
        "probe wake evidence mode",
    )
    _require_equal(probe.get("profile_id"), profile_id, "probe profile_id")
    _require_equal(probe.get("old_pid"), old_pid, "probe old_pid")
    _require_equal(probe.get("new_pid"), new_pid, "probe new_pid")
    _require_equal(
        probe.get("probe_used_preexisting_composition"),
        True,
        "probe preexisting composition",
    )
    probe_published_unix_ms = _positive_int(
        probe.get("probe_published_unix_ms"), "probe publication time"
    )
    if probe_published_unix_ms < first_probe_broadcast_unix_ms:
        raise NativeRuntimeProcessDeathVerificationError(
            "probe evidence predates the first read-only probe broadcast"
        )
    _require_equal(probe.get("old_process_epoch"), old_epoch, "probe old epoch")
    new_epoch = _canonical(
        probe.get("new_process_epoch"), EPOCH_PATTERN, "probe new_process_epoch"
    )
    if new_epoch == old_epoch:
        raise NativeRuntimeProcessDeathVerificationError("native process epoch did not rotate")

    retained_old_receipt, retained_old_key = _receipt(
        probe.get("old_receipt"), "probe old_receipt"
    )
    _require_equal(retained_old_key, old_key, "retained old receipt key")
    _require_equal(retained_old_receipt.get("phase"), "succeeded", "retained old phase")

    new_receipt, new_key = _receipt(probe.get("new_receipt"), "probe new_receipt")
    _require_equal(new_key.get("process_epoch"), new_epoch, "new receipt epoch")
    _require_equal(new_key.get("attempt"), old_attempt + 1, "new receipt attempt")
    _require_equal(new_key.get("effect_id"), old_key.get("effect_id"), "recovery effect id")
    if new_key == old_key:
        raise NativeRuntimeProcessDeathVerificationError("recovery reused the old receipt key")
    _canonical(
        new_receipt.get("recovery_authorization_fingerprint"),
        SHA256_PATTERN,
        "new recovery authorization fingerprint",
    )
    new_receipt_time = _positive_int(
        new_receipt.get("recorded_unix_ms"), "new receipt time"
    )
    if new_receipt_time < kill_requested_unix_ms:
        raise NativeRuntimeProcessDeathVerificationError(
            "attempt+1 recovery receipt predates the process kill"
        )
    if new_receipt_time >= old_lease_until_unix_ms:
        raise NativeRuntimeProcessDeathVerificationError(
            "attempt+1 recovery did not complete before the old claim lease expired"
        )
    if new_receipt_time > probe_published_unix_ms:
        raise NativeRuntimeProcessDeathVerificationError(
            "probe publication predates the attempt+1 recovery receipt"
        )

    worker_invocations = [
        _worker_invocation(value, f"Worker invocation[{index}]")
        for index, value in enumerate(
            _array(
                probe.get("durable_recovery_worker_invocations"),
                "durable recovery Worker invocations",
            )
        )
    ]
    new_pid_invocations_before_probe = [
        invocation
        for invocation in worker_invocations
        if invocation["pid"] == new_pid
        and kill_requested_unix_ms <= invocation["recorded_unix_ms"]
        and invocation["recorded_unix_ms"] < first_probe_broadcast_unix_ms
    ]
    new_pid_invocations_in_evidence = [
        invocation
        for invocation in worker_invocations
        if invocation["pid"] == new_pid
        and kill_requested_unix_ms <= invocation["recorded_unix_ms"]
        and invocation["recorded_unix_ms"] <= probe_published_unix_ms
    ]
    if (
        wake_evidence_mode == WORKMANAGER_WAKE_EVIDENCE_MODE
        and not new_pid_invocations_before_probe
    ):
        raise NativeRuntimeProcessDeathVerificationError(
            "no new-PID WorkManager Worker invocation preceded the first probe"
        )
    first_new_pid_worker_invoked_unix_ms = (
        min(invocation["recorded_unix_ms"] for invocation in new_pid_invocations_in_evidence)
        if new_pid_invocations_in_evidence
        else None
    )
    deadline_invocations = [
        _deadline_invocation(value, f"deadline invocation[{index}]")
        for index, value in enumerate(
            _array(
                probe.get("durable_recovery_deadline_invocations"),
                "durable recovery deadline invocations",
            )
        )
    ]

    deadline_job_id: int | None = None
    deadline_slot: str | None = None
    deadline_ordinal: int | None = None
    if require_deadline_watchdog:
        assert deadline_invocation_observed_unix_ms is not None
        new_pid_deadline_invocations = [
            invocation
            for invocation in deadline_invocations
            if invocation["pid"] == new_pid
            and kill_requested_unix_ms <= invocation["recorded_unix_ms"]
            and invocation["recorded_unix_ms"] < first_probe_broadcast_unix_ms
        ]
        if not new_pid_deadline_invocations:
            raise NativeRuntimeProcessDeathVerificationError(
                "no new-PID deadline JobService invocation preceded the first probe"
            )
        if min(
            invocation["recorded_unix_ms"]
            for invocation in new_pid_deadline_invocations
        ) != deadline_invocation_observed_unix_ms:
            raise NativeRuntimeProcessDeathVerificationError(
                "host deadline attribution does not identify the first new-PID invocation"
            )
        attributed = [
            invocation
            for invocation in new_pid_deadline_invocations
            if invocation["recorded_unix_ms"] == deadline_invocation_observed_unix_ms
        ]
        if len(attributed) != 1:
            raise NativeRuntimeProcessDeathVerificationError(
                "deadline attribution must identify exactly one new-PID invocation"
            )
        invocation = attributed[0]
        if invocation["recorded_unix_ms"] >= new_receipt_time:
            raise NativeRuntimeProcessDeathVerificationError(
                "deadline JobService invocation did not precede the terminal receipt"
            )
        deadline_job_id = invocation["job_id"]
        deadline_slot = invocation["slot"]
        deadline_ordinal = invocation["ordinal"]
        if deadline_job_id not in frozen_deadline_job_ids:
            raise NativeRuntimeProcessDeathVerificationError(
                "attributed deadline JobService was not present in the frozen OS baton set"
            )
        start_log_path = process_start_log_path
        assert start_log_path is not None
        _require_deadline_process_start(start_log_path, new_pid, deadline_slot)

    def exact_invocation_matches(
        invocation: dict[str, Any], *, next_attempt: int, work_uuid: str | None
    ) -> bool:
        target = invocation["target"]
        if (
            target.get("scope") != "exact_effect"
            or target.get("effect_id") != effect_id
            or target.get("next_attempt") != next_attempt
        ):
            return False
        if work_uuid is not None and invocation["work_uuid"] != work_uuid:
            return False
        return required_exact_tags.issubset(invocation["tags"])

    replacement_invoked_unix_ms: int | None
    persistent_wake_work_uuid: str | None
    replacement_work_uuid: str | None
    if wake_evidence_mode == STICKY_AUTHORITY_WAKE_EVIDENCE_MODE:
        service_starts = [
            _verified_service_start(value, f"verified Service start[{index}]")
            for index, value in enumerate(
                _array(
                    probe.get("verified_service_start_callbacks"),
                    "verified Service start callbacks",
                )
            )
        ]
        sticky_recovery = _verified_service_start(
            probe.get("sticky_recovery"),
            "selected START_STICKY recovery",
        )
        if service_starts.count(sticky_recovery) != 1:
            raise NativeRuntimeProcessDeathVerificationError(
                "selected START_STICKY recovery is not unique in the process "
                "callback evidence"
            )
        assert sticky_recovery_recorded_unix_ms is not None
        assert sticky_recovery_start_id is not None
        assert sticky_recovery_framework_flags is not None
        assert sticky_recovery_kind is not None
        _require_equal(sticky_recovery["pid"], new_pid, "START_STICKY recovery pid")
        _require_equal(
            sticky_recovery["start_id"],
            sticky_recovery_start_id,
            "START_STICKY recovery start ID",
        )
        _require_equal(
            sticky_recovery["framework_flags"],
            sticky_recovery_framework_flags,
            "START_STICKY recovery framework flags",
        )
        _require_equal(
            sticky_recovery["kind"],
            sticky_recovery_kind,
            "START_STICKY recovery kind",
        )
        _require_equal(
            sticky_recovery["framework_flags"],
            0,
            "START_STICKY recovery framework flags",
        )
        _require_equal(
            sticky_recovery["redelivered"],
            False,
            "START_STICKY recovery redelivered flag",
        )
        _require_equal(
            sticky_recovery["retry"],
            False,
            "START_STICKY recovery retry flag",
        )
        _require_equal(
            sticky_recovery["recorded_unix_ms"],
            sticky_recovery_recorded_unix_ms,
            "START_STICKY recovery record time",
        )
        if sticky_recovery_recorded_unix_ms >= new_receipt_time:
            raise NativeRuntimeProcessDeathVerificationError(
                "verified START_STICKY recovery did not precede the terminal "
                "recovery receipt"
            )
        background_invocation_times = [
            invocation["recorded_unix_ms"]
            for invocation in (*worker_invocations, *deadline_invocations)
            if invocation["pid"] == new_pid
            and invocation["recorded_unix_ms"] >= kill_requested_unix_ms
        ]
        if any(
            recorded_unix_ms < sticky_recovery_recorded_unix_ms
            for recorded_unix_ms in background_invocation_times
        ):
            raise NativeRuntimeProcessDeathVerificationError(
                "a new-PID Worker/direct-deadline invocation preceded START_STICKY "
                "recovery"
            )
        persistent_wake_kind = STICKY_AUTHORITY_WAKE_EVIDENCE_MODE
        persistent_wake_invoked_unix_ms = sticky_recovery_recorded_unix_ms
        persistent_wake_work_uuid = None
        replacement_invoked_unix_ms = None
        replacement_work_uuid = None
        _require_equal(
            probe.get("persistent_wake_kind"),
            persistent_wake_kind,
            "probe persistent wake kind",
        )
        _require_equal(
            probe.get("persistent_wake_work_uuid"),
            None,
            "probe persistent wake Work UUID",
        )
    elif require_deadline_watchdog:
        violating_workers = [
            invocation
            for invocation in new_pid_invocations_in_evidence
            if invocation["recorded_unix_ms"] <= new_receipt_time
        ]
        if violating_workers:
            raise NativeRuntimeProcessDeathVerificationError(
                "terminal receipt did not strictly precede every new-PID WorkManager "
                "Worker invocation"
            )
        assert deadline_invocation_observed_unix_ms is not None
        persistent_wake_kind = "direct_deadline"
        persistent_wake_invoked_unix_ms = deadline_invocation_observed_unix_ms
        persistent_wake_work_uuid = None
        replacement_invoked_unix_ms = None
        replacement_work_uuid = None
        _require_equal(
            probe.get("persistent_wake_kind"),
            persistent_wake_kind,
            "probe persistent wake kind",
        )
        _require_equal(
            probe.get("persistent_wake_work_uuid"),
            None,
            "probe persistent wake Work UUID",
        )
    else:
        replacement_invocations = [
            invocation
            for invocation in new_pid_invocations_before_probe
            if invocation["work_uuid"] != old_exact_work_uuid
            and exact_invocation_matches(
                invocation,
                next_attempt=old_attempt + 1,
                work_uuid=None,
            )
        ]
        if not replacement_invocations:
            raise NativeRuntimeProcessDeathVerificationError(
                "no attempt+1 replacement Work UUID ran in the new PID before the first probe"
            )
        replacement_invocation = min(
            replacement_invocations,
            key=lambda value: value["recorded_unix_ms"],
        )
        replacement_work_uuid = replacement_invocation["work_uuid"]
        replacement_invoked_unix_ms = replacement_invocation["recorded_unix_ms"]
        if replacement_invoked_unix_ms > new_receipt_time:
            raise NativeRuntimeProcessDeathVerificationError(
                "attempt+1 recovery receipt predates its replacement Worker invocation"
            )
        persistent_wake_kind = "system_job_service"
        persistent_wake_work_uuid = old_exact_work_uuid
        assert workmanager_system_job_attribution_observed_unix_ms is not None
        persistent_wake_invoked_unix_ms = (
            workmanager_system_job_attribution_observed_unix_ms
        )
        _require_equal(
            probe.get("persistent_wake_kind"),
            WORKMANAGER_WAKE_EVIDENCE_MODE,
            "probe persistent wake kind",
        )
        _require_equal(
            probe.get("persistent_wake_work_uuid"),
            replacement_work_uuid,
            "probe persistent wake Work UUID",
        )
        assert worker_attribution_observed_unix_ms is not None
        if replacement_invoked_unix_ms > worker_attribution_observed_unix_ms:
            raise NativeRuntimeProcessDeathVerificationError(
                "host claimed replacement Worker attribution before it was recorded"
            )

    runtime = _object(probe.get("runtime"), "runtime")
    _require_equal(runtime.get("process_epoch"), new_epoch, "runtime epoch")
    _require_equal(runtime.get("lifecycle"), "foreground_ready", "runtime lifecycle")
    _require_equal(runtime.get("stable"), True, "runtime stable")
    _require_equal(
        runtime.get("service_generation"), new_key.get("service_generation"), "service generation"
    )
    composition_epoch_initialized_unix_ms = _positive_int(
        runtime.get("process_started_unix_ms"),
        "composition epoch initialization time",
    )
    # Despite its persisted wire name, process_started_unix_ms is the composition epoch
    # activation time, not the Linux process birth time.  `pidof` polling may observe the
    # fresh PID either before or after this value.  Do not impose an order between them;
    # bind both independently to the post-kill, pre-probe, pre-expiry recovery evidence.
    if composition_epoch_initialized_unix_ms < kill_requested_unix_ms:
        raise NativeRuntimeProcessDeathVerificationError(
            "new composition epoch was initialized before the process kill"
        )
    if (
        not require_deadline_watchdog
        and replacement_invoked_unix_ms is not None
        and composition_epoch_initialized_unix_ms > replacement_invoked_unix_ms
    ):
        raise NativeRuntimeProcessDeathVerificationError(
            "attempt+1 replacement Worker ran before the new composition epoch initialized"
        )
    if composition_epoch_initialized_unix_ms > new_receipt_time:
        raise NativeRuntimeProcessDeathVerificationError(
            "attempt+1 recovery receipt predates the new composition epoch"
        )
    if composition_epoch_initialized_unix_ms >= old_lease_until_unix_ms:
        raise NativeRuntimeProcessDeathVerificationError(
            "new composition epoch was not initialized before the old claim lease expired"
        )
    runtime_updated_unix_ms = _positive_int(
        runtime.get("updated_unix_ms"), "runtime update time"
    )
    if runtime_updated_unix_ms < composition_epoch_initialized_unix_ms:
        raise NativeRuntimeProcessDeathVerificationError(
            "runtime update predates the new composition epoch"
        )
    if runtime_updated_unix_ms < new_receipt_time:
        raise NativeRuntimeProcessDeathVerificationError(
            "runtime update predates the attempt+1 recovery receipt"
        )
    if runtime_updated_unix_ms > probe_published_unix_ms:
        raise NativeRuntimeProcessDeathVerificationError(
            "probe publication predates the recovered runtime snapshot"
        )
    new_revision = _positive_int(runtime.get("resource_revision"), "new revision")
    if new_revision % 2 != 0 or new_revision <= old_revision:
        raise NativeRuntimeProcessDeathVerificationError(
            f"native resource revision did not advance stably: {old_revision} -> {new_revision}"
        )
    _require_equal(
        runtime.get("observed_owner"), new_receipt.get("outcome_owner"), "recovered owner"
    )
    _require_equal(
        new_receipt.get("outcome_owner"),
        old_receipt.get("outcome_owner"),
        "recovery desired owner",
    )

    effect = _object(probe.get("host_effect"), "host effect")
    _require_equal(effect.get("effect_id"), new_key.get("effect_id"), "Host effect id")
    _require_equal(effect.get("kind"), "reload_native_tunnel", "Host effect kind")
    _require_equal(effect.get("state"), "succeeded", "Host effect state")
    _require_equal(effect.get("attempt"), old_attempt + 1, "Host effect attempt")
    _require_equal(
        effect.get("lease_owner"), f"android-durable-host:{new_epoch}", "new lease owner"
    )
    _require_equal(effect.get("last_proof_outcome"), "succeeded", "Host proof outcome")
    fence = _canonical(
        probe.get("commit_fence_fingerprint"), SHA256_PATTERN, "current commit fence"
    )
    _require_equal(
        effect.get("last_proof_native_runtime_fence_fingerprint"), fence, "Host proof fence"
    )

    checks = _object(probe.get("checks"), "checks")
    if wake_evidence_mode == STICKY_AUTHORITY_WAKE_EVIDENCE_MODE:
        mode_check_fields = {
            "verified_sticky_recovery_in_new_pid",
            "sticky_recovery_preceded_terminal_receipt",
        }
        other_mode_check_fields = {
            "frozen_persistent_worker_invoked_in_new_pid",
            "replacement_worker_invoked_in_new_pid",
            "direct_deadline_invoked_in_new_pid",
            "terminal_before_any_new_pid_worker_invocation",
        }
    elif require_deadline_watchdog:
        mode_check_fields = {
            "direct_deadline_invoked_in_new_pid",
            "terminal_before_any_new_pid_worker_invocation",
        }
        other_mode_check_fields = {
            "frozen_persistent_worker_invoked_in_new_pid",
            "replacement_worker_invoked_in_new_pid",
            "verified_sticky_recovery_in_new_pid",
            "sticky_recovery_preceded_terminal_receipt",
        }
    else:
        mode_check_fields = {
            "replacement_worker_invoked_in_new_pid",
        }
        other_mode_check_fields = {
            "frozen_persistent_worker_invoked_in_new_pid",
            "direct_deadline_invoked_in_new_pid",
            "terminal_before_any_new_pid_worker_invocation",
            "verified_sticky_recovery_in_new_pid",
            "sticky_recovery_preceded_terminal_receipt",
        }
    if not mode_check_fields.issubset(checks) or other_mode_check_fields.intersection(checks):
        raise NativeRuntimeProcessDeathVerificationError(
            f"probe checks do not match {wake_evidence_mode} evidence mode"
        )
    false_checks = sorted(key for key, value in checks.items() if value is not True)
    if false_checks:
        raise NativeRuntimeProcessDeathVerificationError(
            f"in-process exact invariant checks failed: {false_checks}"
        )
    status = _object(probe.get("status"), "status")
    _require_equal(status.get("status"), "running", "service status")
    for field in ("service_active", "tun_active", "command_server_active"):
        _require_equal(status.get(field), True, f"status {field}")

    try:
        activity_log = activity_log_path.read_text(encoding="utf-8", errors="replace")
    except OSError as error:
        raise NativeRuntimeProcessDeathVerificationError(
            f"cannot read activity log {activity_log_path}: {error}"
        ) from error
    if MAIN_ACTIVITY_PATTERN.search(activity_log):
        raise NativeRuntimeProcessDeathVerificationError(
            "MainActivity appeared in the native process-death gate"
        )

    return NativeRuntimeProcessDeathVerification(
        old_pid=old_pid,
        new_pid=new_pid,
        profile_id=profile_id,
        old_epoch=old_epoch,
        new_epoch=new_epoch,
        old_revision=old_revision,
        new_revision=new_revision,
        new_pid_observed_unix_ms=new_pid_observed_unix_ms,
        composition_epoch_initialized_unix_ms=composition_epoch_initialized_unix_ms,
        persistent_wake_invoked_unix_ms=persistent_wake_invoked_unix_ms,
        replacement_invoked_unix_ms=replacement_invoked_unix_ms,
        new_receipt_recorded_unix_ms=new_receipt_time,
        probe_published_unix_ms=probe_published_unix_ms,
        old_lease_until_unix_ms=old_lease_until_unix_ms,
        old_exact_work_uuid=old_exact_work_uuid,
        wake_evidence_mode=wake_evidence_mode,
        persistent_wake_kind=persistent_wake_kind,
        persistent_wake_work_uuid=persistent_wake_work_uuid,
        replacement_work_uuid=replacement_work_uuid,
        first_new_pid_worker_invoked_unix_ms=first_new_pid_worker_invoked_unix_ms,
        jobscheduler_exact_uuid_linked=jobscheduler_exact_uuid_linked,
        deadline_watchdog_required=require_deadline_watchdog,
        deadline_invocation_recorded_unix_ms=deadline_invocation_observed_unix_ms,
        deadline_job_id=deadline_job_id,
        deadline_slot=deadline_slot,
        deadline_ordinal=deadline_ordinal,
        workmanager_suppressed_job_count=workmanager_suppressed_job_count,
        deadline_watchdog_suppressed_job_count=(
            deadline_watchdog_suppressed_job_count
        ),
        sticky_recovery_start_id=sticky_recovery_start_id,
        sticky_recovery_kind=sticky_recovery_kind,
    )


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser()
    parser.add_argument("--seed", type=Path, required=True)
    parser.add_argument("--freeze", type=Path, required=True)
    parser.add_argument("--probe", type=Path, required=True)
    parser.add_argument("--process-observation", type=Path, required=True)
    parser.add_argument("--activity-log", type=Path, required=True)
    parser.add_argument("--jobscheduler-before-kill", type=Path, required=True)
    parser.add_argument("--jobscheduler-after-new-pid", type=Path, required=True)
    parser.add_argument("--old-pid", type=int, required=True)
    parser.add_argument("--new-pid", type=int, required=True)
    parser.add_argument("--require-deadline-watchdog", action="store_true")
    parser.add_argument("--require-workmanager-fallback", action="store_true")
    parser.add_argument(
        "--jobscheduler-after-quiesce-responsive-1",
        type=Path,
    )
    parser.add_argument("--jobscheduler-after-quiesce-responsive-2", type=Path)
    parser.add_argument("--jobscheduler-after-freeze", type=Path)
    parser.add_argument("--process-start-log", type=Path)
    parser.add_argument("--device-api", type=int, default=35)
    return parser.parse_args()


def main() -> int:
    args = parse_args()
    try:
        result = verify_native_runtime_process_death(
            seed_path=args.seed,
            freeze_path=args.freeze,
            probe_path=args.probe,
            process_observation_path=args.process_observation,
            activity_log_path=args.activity_log,
            jobscheduler_before_kill_path=args.jobscheduler_before_kill,
            jobscheduler_after_new_pid_path=args.jobscheduler_after_new_pid,
            old_pid=args.old_pid,
            new_pid=args.new_pid,
            require_deadline_watchdog=args.require_deadline_watchdog,
            require_workmanager_fallback=args.require_workmanager_fallback,
            jobscheduler_after_quiesce_responsive_1_path=(
                args.jobscheduler_after_quiesce_responsive_1
            ),
            jobscheduler_after_quiesce_responsive_2_path=(
                args.jobscheduler_after_quiesce_responsive_2
            ),
            jobscheduler_after_freeze_path=args.jobscheduler_after_freeze,
            process_start_log_path=args.process_start_log,
            device_api=args.device_api,
        )
    except NativeRuntimeProcessDeathVerificationError as error:
        print(f"android native runtime process-death gate: {error}", file=sys.stderr)
        return 1
    print("android_native_runtime_process_death_gate=passed")
    print(f"android_native_runtime_old_pid={result.old_pid}")
    print(f"android_native_runtime_new_pid={result.new_pid}")
    print(
        "android_native_runtime_new_pid_observed_unix_ms="
        f"{result.new_pid_observed_unix_ms}"
    )
    print(
        "android_native_runtime_composition_epoch_initialized_unix_ms="
        f"{result.composition_epoch_initialized_unix_ms}"
    )
    print(
        "android_native_runtime_persistent_wake_invoked_unix_ms="
        f"{result.persistent_wake_invoked_unix_ms}"
    )
    print(
        "android_native_runtime_replacement_invoked_unix_ms="
        f"{result.replacement_invoked_unix_ms if result.replacement_invoked_unix_ms is not None else 'absent'}"
    )
    print(
        "android_native_runtime_new_receipt_recorded_unix_ms="
        f"{result.new_receipt_recorded_unix_ms}"
    )
    print(
        "android_native_runtime_probe_published_unix_ms="
        f"{result.probe_published_unix_ms}"
    )
    print(
        "android_native_runtime_old_lease_until_unix_ms="
        f"{result.old_lease_until_unix_ms}"
    )
    print(f"android_native_runtime_old_epoch={result.old_epoch}")
    print(f"android_native_runtime_new_epoch={result.new_epoch}")
    print(f"android_native_runtime_revision={result.old_revision}->{result.new_revision}")
    print(f"android_native_runtime_profile_id={result.profile_id}")
    print(f"android_native_runtime_old_exact_work_uuid={result.old_exact_work_uuid}")
    print(f"android_native_runtime_wake_evidence_mode={result.wake_evidence_mode}")
    print(f"android_native_runtime_persistent_wake_kind={result.persistent_wake_kind}")
    print(
        "android_native_runtime_persistent_wake_work_uuid="
        f"{result.persistent_wake_work_uuid or 'absent'}"
    )
    print(
        "android_native_runtime_replacement_work_uuid="
        f"{result.replacement_work_uuid or 'absent'}"
    )
    print(
        "android_native_runtime_first_new_pid_worker_invoked_unix_ms="
        f"{result.first_new_pid_worker_invoked_unix_ms if result.first_new_pid_worker_invoked_unix_ms is not None else 'absent'}"
    )
    print(
        "android_native_runtime_jobscheduler_exact_uuid_linked="
        f"{str(result.jobscheduler_exact_uuid_linked).lower()}"
    )
    print(
        "android_native_runtime_deadline_watchdog_required="
        f"{str(result.deadline_watchdog_required).lower()}"
    )
    if result.deadline_watchdog_required:
        print(
            "android_native_runtime_deadline_invocation_recorded_unix_ms="
            f"{result.deadline_invocation_recorded_unix_ms}"
        )
        print(f"android_native_runtime_deadline_job_id={result.deadline_job_id}")
        print(f"android_native_runtime_deadline_slot={result.deadline_slot}")
        print(f"android_native_runtime_deadline_ordinal={result.deadline_ordinal}")
    print(
        "android_native_runtime_workmanager_suppressed_job_count="
        f"{result.workmanager_suppressed_job_count}"
    )
    print(
        "android_native_runtime_deadline_watchdog_suppressed_job_count="
        f"{result.deadline_watchdog_suppressed_job_count}"
    )
    print("android_native_runtime_main_activity_launched=false")
    print("android_native_runtime_debug_recover_broadcast=false")
    print("android_native_runtime_probe_bootstrap=false")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
