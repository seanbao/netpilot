#!/usr/bin/env python3
"""Classify a bounded Android START_STICKY non-redelivery observation.

This verifier is deliberately read-only.  It consumes evidence already
captured by the physical-device process-death gate and never invokes adb or
changes device state.  Passing this verifier does not prove product recovery;
it only proves that the captured run is safe to classify as an OEM/framework
redelivery compatibility limitation.
"""

from __future__ import annotations

import argparse
from dataclasses import dataclass
import json
from pathlib import Path
import re
import sys
from typing import Any


SCHEMA = "netpilot.android-sticky-redelivery-compatibility.v1"
SCENARIO = "native_runtime_process_death"
STICKY_WAKE_EVIDENCE_MODE = "sticky_authority_recovery"
FROZEN_PHASE = "frozen"
SERVICE_CLASS = "NetpilotVpnService"
QUEUE_SCHEMA = "netpilot.android-service-start-queue.v1"
CLASSIFICATION = "oem_redelivery_unavailable"
PRODUCT_GATE = "not_failed"

FREEZE_FILE = "freeze.json"
KILL_BOUNDARY_STATE_FILE = "old-process-state-at-kill-boundary.txt"
QUEUE_FILES = (
    "service-start-queue-before-kill.txt",
    "service-start-queue-after-quiesce.txt",
)
SERVICE_FILES = (
    "recovery-wait-20s-services.txt",
    "recovery-wait-40s-services.txt",
    "recovery-wait-final-services.txt",
)
PACKAGE_FILES = (
    "recovery-wait-20s-package.txt",
    "recovery-wait-40s-package.txt",
    "recovery-wait-final-package.txt",
)
PROCESS_TIMELINE_FILE = "process-timeline.txt"
LOGCAT_FILE = "continuous-filtered-logcat.txt"
CONTINUOUS_EVIDENCE_HEALTH_FILE = "continuous-evidence-health.txt"
SCHEDULER_ENVIRONMENT_FILE = "scheduler-environment-recovery-timeout.txt"
THERMAL_FILES = (
    "recovery-wait-20s-thermal.txt",
    "recovery-wait-40s-thermal.txt",
    "recovery-wait-final-thermal.txt",
)
JOBSCHEDULER_FILES = (
    "recovery-wait-20s-jobscheduler.txt",
    "recovery-wait-40s-jobscheduler.txt",
    "recovery-wait-final-jobscheduler.txt",
)
MINIMUM_CLASSIFIABLE_ABSENCE_MS = 175_000
MAX_TIMELINE_OBSERVATION_GAP_MS = 2_000
CONTINUOUS_EVIDENCE_SCHEMA = "netpilot.android-continuous-process-evidence.v1"

LIVE_PROCESS_STATES = {"R", "S", "D", "I", "W"}
NON_LIVE_PROCESS_STATES = {"T", "t", "Z", "X", "x", "missing"}
TIMELINE_OBSERVATION = re.compile(
    r"^observed_unix_ms=(?P<unix_ms>[1-9][0-9]*) "
    r"clock_status=(?P<clock_status>[0-9]+) "
    r"pidof=(?P<pid>absent|[1-9][0-9]*) "
    r"pidof_status=(?P<pidof_status>[0-9]+)$"
)
TIMELINE_PS_STATUS = re.compile(r"^ps_status=(?P<status>[0-9]+)$")
TIMELINE_PROCESS_ROW = re.compile(
    r"^\S+\s+(?P<pid>[1-9][0-9]*)\s+[0-9]+\s+\S+\s+(?P<name>\S+)\s*$"
)
SERVICE_RECORD_HEADER = re.compile(
    r"(?m)^\s*\*\s+ServiceRecord\{(?P<header>[^\n]*)\}\s*$"
)


class StickyRedeliveryCompatibilityError(RuntimeError):
    """Raised when evidence cannot support the bounded classification."""


@dataclass(frozen=True)
class StickyRedeliveryCompatibility:
    old_pid: int
    kill_boundary_process_state: str
    first_confirmed_absent_unix_ms: int
    last_confirmed_absent_unix_ms: int
    confirmed_absence_ms: int
    classification: str = CLASSIFICATION
    product_gate: str = PRODUCT_GATE


@dataclass
class TimelineObservationEvidence:
    unix_ms: int
    pidof: str
    pidof_status: int
    package_process_rows: list[tuple[int, str]]
    ps_status: int | None = None

    def package_pids(self) -> set[int]:
        values = {pid for pid, _ in self.package_process_rows}
        if self.pidof != "absent":
            values.add(int(self.pidof))
        return values


@dataclass(frozen=True)
class ContinuousEvidenceHealth:
    token: str
    observation_end_unix_ms: int


def _read_text(evidence_dir: Path, filename: str) -> str:
    path = evidence_dir / filename
    try:
        value = path.read_text(encoding="utf-8")
    except (OSError, UnicodeError) as error:
        raise StickyRedeliveryCompatibilityError(
            f"cannot read required evidence {path}: {error}"
        ) from error
    if not value:
        raise StickyRedeliveryCompatibilityError(
            f"required evidence {path} is empty"
        )
    return value


def _load_json_object(evidence_dir: Path, filename: str) -> dict[str, Any]:
    path = evidence_dir / filename
    text = _read_text(evidence_dir, filename)

    def reject_duplicate_keys(
        pairs: list[tuple[str, Any]],
    ) -> dict[str, Any]:
        value: dict[str, Any] = {}
        for key, item in pairs:
            if key in value:
                raise StickyRedeliveryCompatibilityError(
                    f"required evidence {path} contains duplicate JSON key "
                    f"{key!r}"
                )
            value[key] = item
        return value

    try:
        value = json.loads(text, object_pairs_hook=reject_duplicate_keys)
    except json.JSONDecodeError as error:
        raise StickyRedeliveryCompatibilityError(
            f"required evidence {path} is not valid JSON: {error}"
        ) from error
    if not isinstance(value, dict):
        raise StickyRedeliveryCompatibilityError(
            f"required evidence {path} must be a JSON object"
        )
    return value


def _require_equal(actual: Any, expected: Any, label: str) -> None:
    if actual != expected:
        raise StickyRedeliveryCompatibilityError(
            f"{label} is {actual!r}, expected {expected!r}"
        )


def _verify_freeze(evidence_dir: Path, old_pid: int) -> None:
    freeze = _load_json_object(evidence_dir, FREEZE_FILE)
    if (
        isinstance(freeze.get("schema_version"), bool)
        or not isinstance(freeze.get("schema_version"), int)
        or freeze.get("schema_version") != 1
    ):
        raise StickyRedeliveryCompatibilityError(
            "freeze schema_version must be integer 1"
        )
    if freeze.get("ok") is not True:
        raise StickyRedeliveryCompatibilityError("freeze ok must be boolean true")
    _require_equal(freeze.get("scenario"), SCENARIO, "freeze scenario")
    _require_equal(
        freeze.get("wake_evidence_mode"),
        STICKY_WAKE_EVIDENCE_MODE,
        "freeze wake_evidence_mode",
    )
    _require_equal(freeze.get("freeze_phase"), FROZEN_PHASE, "freeze phase")
    frozen_pid = freeze.get("old_pid")
    if (
        isinstance(frozen_pid, bool)
        or not isinstance(frozen_pid, int)
        or frozen_pid != old_pid
    ):
        raise StickyRedeliveryCompatibilityError(
            f"freeze old_pid is {frozen_pid!r}, expected integer {old_pid}"
        )


def _verify_kill_boundary_state(evidence_dir: Path, old_pid: int) -> str:
    text = _read_text(evidence_dir, KILL_BOUNDARY_STATE_FILE)
    observed_matches = re.findall(
        r"(?m)^observed_process_state=(\S+)\s*$",
        text,
    )
    if len(observed_matches) != 1:
        raise StickyRedeliveryCompatibilityError(
            "kill-boundary evidence must contain exactly one "
            "observed_process_state"
        )
    observed = observed_matches[0]
    if observed in NON_LIVE_PROCESS_STATES or observed not in LIVE_PROCESS_STATES:
        raise StickyRedeliveryCompatibilityError(
            f"kill-boundary process state is not a known live unstopped state: "
            f"{observed!r}"
        )

    status_state_matches = re.findall(r"(?m)^State:\s+(\S+)(?:\s|$)", text)
    if status_state_matches != [observed]:
        raise StickyRedeliveryCompatibilityError(
            "kill-boundary /proc status state does not exactly match the "
            "observed process state"
        )
    status_pid_matches = re.findall(r"(?m)^Pid:\s+([1-9][0-9]*)\s*$", text)
    if status_pid_matches != [str(old_pid)]:
        raise StickyRedeliveryCompatibilityError(
            "kill-boundary /proc status does not identify the exact old pid"
        )
    return observed


def _parse_key_value_contract(text: str, label: str) -> dict[str, str]:
    values: dict[str, str] = {}
    for line_number, line in enumerate(text.splitlines(), start=1):
        if not line:
            continue
        if line.count("=") != 1:
            raise StickyRedeliveryCompatibilityError(
                f"{label} line {line_number} is not one key=value pair"
            )
        key, value = line.split("=", 1)
        if not key or not value or re.fullmatch(r"[a-z0-9_]+", key) is None:
            raise StickyRedeliveryCompatibilityError(
                f"{label} line {line_number} is malformed"
            )
        if key in values:
            raise StickyRedeliveryCompatibilityError(
                f"{label} contains duplicate key {key!r}"
            )
        values[key] = value
    return values


def _verify_queue_contract(
    evidence_dir: Path,
    filename: str,
    package: str,
) -> None:
    values = _parse_key_value_contract(
        _read_text(evidence_dir, filename),
        filename,
    )
    expected = {
        "schema": QUEUE_SCHEMA,
        "service_start_queue_contract": "passed",
        "service_start_queue_read_only": "true",
        "service_start_queue_component": f"{package}/.{SERVICE_CLASS}",
        "service_start_queue_policy": "empty_sticky",
        "service_start_queue_explicit_require_empty": "true",
        "service_start_queue_explicit_require_empty_not_sticky": "false",
        "service_start_queue_start_command_result": "1",
        "service_start_queue_start_mode": "sticky",
        "service_start_queue_delivered_start_count": "0",
        "service_start_queue_delivered_start_ids": "none",
        "service_start_queue_dxc_values": "none",
        "service_start_queue_action_kinds": "none",
        "service_start_queue_intent_actions": "none",
    }
    if values != expected:
        missing = sorted(set(expected) - set(values))
        extra = sorted(set(values) - set(expected))
        mismatched = sorted(
            key
            for key in set(expected) & set(values)
            if expected[key] != values[key]
        )
        raise StickyRedeliveryCompatibilityError(
            f"{filename} is not the exact empty START_STICKY queue contract; "
            f"missing={missing}, extra={extra}, mismatched={mismatched}"
        )


def _target_service_block(snapshot: str, package: str, label: str) -> str:
    headers = list(SERVICE_RECORD_HEADER.finditer(snapshot))
    target = re.compile(
        rf"(?:^|\s)u0\s+{re.escape(package)}/"
        rf"(?:\.|{re.escape(package)}\.){SERVICE_CLASS}(?=\s|$)"
    )
    candidates: list[str] = []
    for index, match in enumerate(headers):
        if target.search(match.group("header")) is None:
            continue
        end = headers[index + 1].start() if index + 1 < len(headers) else len(snapshot)
        candidates.append(snapshot[match.start() : end])
    if len(candidates) != 1:
        raise StickyRedeliveryCompatibilityError(
            f"{label} must contain exactly one user-0 {package}/.{SERVICE_CLASS} "
            f"ServiceRecord, found {len(candidates)}"
        )
    return candidates[0]


def _one_service_value(block: str, key: str, label: str) -> str:
    matches = re.findall(
        rf"(?m)^\s*{re.escape(key)}=(\S+)(?:\s|$)",
        block,
    )
    if len(matches) != 1:
        raise StickyRedeliveryCompatibilityError(
            f"{label} must contain exactly one parseable {key}, "
            f"found {len(matches)}"
        )
    return matches[0]


def _one_inline_service_value(block: str, key: str, label: str) -> str:
    matches = re.findall(
        rf"(?<![A-Za-z0-9_]){re.escape(key)}=(\S+?)(?=\s|$)",
        block,
    )
    if len(matches) != 1:
        raise StickyRedeliveryCompatibilityError(
            f"{label} must contain exactly one parseable {key}, "
            f"found {len(matches)}"
        )
    return matches[0]


def _verify_service_snapshot(
    evidence_dir: Path,
    filename: str,
    package: str,
    *,
    device_api: int,
    allow_absent: bool,
) -> None:
    snapshot = _read_text(evidence_dir, filename)
    if (
        device_api == 29
        and allow_absent
        and SERVICE_CLASS not in snapshot
        and snapshot.strip().endswith("(nothing)")
    ):
        return
    block = _target_service_block(snapshot, package, filename)
    _require_equal(_one_service_value(block, "app", filename), "null", f"{filename} app")
    required_inline = [
        ("startRequested", "true"),
        ("delayedStop", "false"),
        ("stopIfKilled", "false"),
        ("callStart", "true"),
    ]
    for key, expected in required_inline:
        _require_equal(
            _one_inline_service_value(block, key, filename),
            expected,
            f"{filename} {key}",
        )
    last_start_id = _one_inline_service_value(block, "lastStartId", filename)
    if re.fullmatch(r"[1-9][0-9]*", last_start_id) is None:
        raise StickyRedeliveryCompatibilityError(
            f"{filename} lastStartId is not positive: {last_start_id!r}"
        )
    if device_api == 29:
        start_results = re.findall(
            r"(?m)^\s*startCommandResult=(\S+)(?:\s|$)",
            block,
        )
        if len(start_results) > 1 or (start_results and start_results != ["1"]):
            raise StickyRedeliveryCompatibilityError(
                f"{filename} has an ambiguous legacy startCommandResult"
            )
    else:
        _require_equal(
            _one_service_value(block, "startCommandResult", filename),
            "1",
            f"{filename} startCommandResult",
        )
    oem_restart_counts = re.findall(
        r"(?<![A-Za-z0-9_])restartReschedulingCount=([0-9]+)(?=[,\s]|$)",
        block,
    )
    if len(oem_restart_counts) > 1 or (
        oem_restart_counts and oem_restart_counts != ["0"]
    ):
        raise StickyRedeliveryCompatibilityError(
            f"{filename} has a nonzero or ambiguous OEM restart schedule"
        )
    if re.search(r"(?m)^\s*restartCount=[0-9]+(?:\s|$)", block) is not None:
        raise StickyRedeliveryCompatibilityError(
            f"{filename} has an AOSP Service restart schedule"
        )


def _target_package_block(snapshot: str, package: str, label: str) -> str:
    pattern = re.compile(
        rf"(?m)^\s*Package \[{re.escape(package)}\] \([^)]+\):\s*$"
    )
    matches = list(pattern.finditer(snapshot))
    if len(matches) != 1:
        raise StickyRedeliveryCompatibilityError(
            f"{label} must contain exactly one Package [{package}] block"
        )
    remaining = snapshot[matches[0].end() :]
    next_package = re.search(
        r"(?m)^\s*Package \[[^\]]+\] \([^)]+\):\s*$",
        remaining,
    )
    next_top_level_section = re.search(r"(?m)^\S[^\n]*$", remaining)
    candidate_ends = [
        boundary.start()
        for boundary in (next_package, next_top_level_section)
        if boundary is not None
    ]
    end = matches[0].end() + min(candidate_ends) if candidate_ends else len(snapshot)
    return snapshot[matches[0].start() : end]


def _verify_package_snapshot(
    evidence_dir: Path,
    filename: str,
    package: str,
) -> None:
    block = _target_package_block(
        _read_text(evidence_dir, filename),
        package,
        filename,
    )
    user_lines = re.findall(r"(?m)^\s*User 0:\s+([^\n]+)$", block)
    if len(user_lines) != 1:
        raise StickyRedeliveryCompatibilityError(
            f"{filename} must contain exactly one parseable User 0 package row"
        )
    token_pairs = re.findall(
        r"(?:^|\s)([A-Za-z][A-Za-z0-9]*)=([^\s]+)",
        user_lines[0],
    )
    token_names = [key for key, _ in token_pairs]
    if len(token_names) != len(set(token_names)):
        raise StickyRedeliveryCompatibilityError(
            f"{filename} User 0 package row contains duplicate keys"
        )
    tokens = dict(token_pairs)
    _require_equal(tokens.get("installed"), "true", f"{filename} User 0 installed")
    _require_equal(tokens.get("stopped"), "false", f"{filename} User 0 stopped")


def _verify_scheduler_environment(
    evidence_dir: Path,
    package: str,
    device_api: int,
) -> None:
    environment = _parse_key_value_contract(
        _read_text(evidence_dir, SCHEDULER_ENVIRONMENT_FILE),
        SCHEDULER_ENVIRONMENT_FILE,
    )
    if environment.get("scheduler_environment") != "ready":
        raise StickyRedeliveryCompatibilityError(
            "recovery-timeout scheduler environment is not ready"
        )
    if set(environment) - {
        "scheduler_environment",
        "scheduler_environment_warning",
    }:
        raise StickyRedeliveryCompatibilityError(
            "recovery-timeout scheduler environment has unexpected fields"
        )
    warning = environment.get("scheduler_environment_warning")
    unavailable_api29 = (
        device_api == 29
        and warning == "android_thermal_status_unavailable_api29"
    )
    if warning is not None and not unavailable_api29:
        raise StickyRedeliveryCompatibilityError(
            "recovery-timeout scheduler warning is not valid for this Android API"
        )

    for filename, jobs_filename in zip(
        THERMAL_FILES,
        JOBSCHEDULER_FILES,
        strict=True,
    ):
        thermal = _read_text(evidence_dir, filename)
        statuses = re.findall(
            r"(?m)^\s*Thermal Status:\s*(-?[0-9]+)\s*$",
            thermal,
        )
        if len(statuses) != 1:
            raise StickyRedeliveryCompatibilityError(
                f"{filename} does not prove an unrestricted thermal status"
            )
        thermal_status = int(statuses[0])
        if thermal_status == -2_147_483_648:
            if not unavailable_api29:
                raise StickyRedeliveryCompatibilityError(
                    f"{filename} uses the API 29 unavailable sentinel without its warning"
                )
            jobs = _read_text(evidence_dir, jobs_filename)
            throttling = re.findall(
                r"(?m)^\s*In thermal throttling\?:\s*(true|false)\s*$",
                jobs,
            )
            if throttling != ["false"]:
                raise StickyRedeliveryCompatibilityError(
                    f"{jobs_filename} does not prove thermal throttling is false"
                )
        elif thermal_status < 0 or thermal_status >= 2:
            raise StickyRedeliveryCompatibilityError(
                f"{filename} does not prove an unrestricted thermal status"
            )

    for filename in JOBSCHEDULER_FILES:
        jobs = _read_text(evidence_dir, filename)
        if (
            re.search(r"(?m)^netpilot_app_uid=[1-9][0-9]*$", jobs) is None
            or "Pending queue:" not in jobs
            or "Active jobs:" not in jobs
        ):
            raise StickyRedeliveryCompatibilityError(
                f"{filename} is not a complete JobScheduler checkpoint"
            )
        for block in re.split(r"(?m)(?=^  JOB )", jobs):
            first = block.splitlines()[0] if block else ""
            if (
                package in first
                and "Restricted due to: thermal." in block
            ):
                raise StickyRedeliveryCompatibilityError(
                    f"{filename} reports a thermally restricted NetPilot job"
                )


def _verify_continuous_evidence_health(
    evidence_dir: Path,
) -> ContinuousEvidenceHealth:
    values = _parse_key_value_contract(
        _read_text(evidence_dir, CONTINUOUS_EVIDENCE_HEALTH_FILE),
        CONTINUOUS_EVIDENCE_HEALTH_FILE,
    )
    expected_keys = {
        "schema",
        "continuous_evidence_token",
        "continuous_logcat_alive_before_stop",
        "continuous_process_timeline_alive_before_stop",
        "continuous_evidence_start_heartbeat_observed",
        "continuous_evidence_end_heartbeat_observed",
        "continuous_evidence_observation_end_unix_ms",
    }
    if set(values) != expected_keys:
        raise StickyRedeliveryCompatibilityError(
            "continuous evidence health fields are not exact"
        )
    _require_equal(
        values["schema"],
        CONTINUOUS_EVIDENCE_SCHEMA,
        "continuous evidence health schema",
    )
    for key in (
        "continuous_logcat_alive_before_stop",
        "continuous_process_timeline_alive_before_stop",
        "continuous_evidence_start_heartbeat_observed",
        "continuous_evidence_end_heartbeat_observed",
    ):
        _require_equal(values[key], "true", key)
    token = values["continuous_evidence_token"]
    if re.fullmatch(r"cep1:[0-9a-f]{32}", token) is None:
        raise StickyRedeliveryCompatibilityError(
            "continuous evidence token is not canonical"
        )
    raw_end = values["continuous_evidence_observation_end_unix_ms"]
    if re.fullmatch(r"[1-9][0-9]*", raw_end) is None:
        raise StickyRedeliveryCompatibilityError(
            "continuous evidence observation end is not a positive timestamp"
        )
    return ContinuousEvidenceHealth(
        token=token,
        observation_end_unix_ms=int(raw_end),
    )


def _verify_process_timeline(
    evidence_dir: Path,
    package: str,
    old_pid: int,
    minimum_absence_ms: int,
    observation_end_unix_ms: int,
) -> tuple[int, int, int]:
    text = _read_text(evidence_dir, PROCESS_TIMELINE_FILE)
    observations: list[TimelineObservationEvidence] = []
    malformed_observation_lines: list[int] = []
    for line_number, line in enumerate(text.splitlines(), start=1):
        if not line:
            continue
        if line.startswith("observed_unix_ms="):
            if observations and observations[-1].ps_status is None:
                raise StickyRedeliveryCompatibilityError(
                    "process timeline observation is missing its ps status "
                    f"before line {line_number}"
                )
            match = TIMELINE_OBSERVATION.fullmatch(line)
            if match is None:
                malformed_observation_lines.append(line_number)
                continue
            if int(match.group("clock_status")) != 0:
                raise StickyRedeliveryCompatibilityError(
                    f"process timeline clock failed at line {line_number}"
                )
            pidof = match.group("pid")
            pidof_status = int(match.group("pidof_status"))
            if (pidof == "absent" and pidof_status not in {0, 1}) or (
                pidof != "absent" and pidof_status != 0
            ):
                raise StickyRedeliveryCompatibilityError(
                    f"process timeline pidof status is inconsistent at line "
                    f"{line_number}"
                )
            observations.append(
                TimelineObservationEvidence(
                    unix_ms=int(match.group("unix_ms")),
                    pidof=pidof,
                    pidof_status=pidof_status,
                    package_process_rows=[],
                )
            )
            continue
        ps_status = TIMELINE_PS_STATUS.fullmatch(line)
        if ps_status is not None:
            if not observations or observations[-1].ps_status is not None:
                raise StickyRedeliveryCompatibilityError(
                    f"process timeline has an unbound or duplicate ps status "
                    f"at line {line_number}"
                )
            observations[-1].ps_status = int(ps_status.group("status"))
            continue
        process_row = TIMELINE_PROCESS_ROW.fullmatch(line)
        if (
            process_row is None
            or not observations
            or observations[-1].ps_status is not None
        ):
            raise StickyRedeliveryCompatibilityError(
                f"process timeline line {line_number} is not a canonical "
                "observation, ps row, or ps status"
            )
        process_name = process_row.group("name")
        if process_name == package or process_name.startswith(f"{package}:"):
            observations[-1].package_process_rows.append(
                (int(process_row.group("pid")), process_name)
            )
    if malformed_observation_lines:
        raise StickyRedeliveryCompatibilityError(
            "process timeline contains malformed observation lines: "
            f"{malformed_observation_lines}"
        )
    if observations and observations[-1].ps_status is None:
        if observations[-1].package_pids():
            raise StickyRedeliveryCompatibilityError(
                "trailing incomplete process observation still shows a "
                "package pid"
            )
        observations.pop()
    if len(observations) < 3:
        raise StickyRedeliveryCompatibilityError(
            "process timeline must contain at least three observations"
        )
    for index, observation in enumerate(observations):
        if observation.ps_status != 0:
            raise StickyRedeliveryCompatibilityError(
                f"process timeline ps command did not succeed at observation "
                f"{index}: {observation.ps_status!r}"
            )
    timestamps = [observation.unix_ms for observation in observations]
    if any(current <= previous for previous, current in zip(timestamps, timestamps[1:])):
        raise StickyRedeliveryCompatibilityError(
            "process timeline observation timestamps are not strictly increasing"
        )

    old_indexes = [
        index
        for index, observation in enumerate(observations)
        if old_pid in observation.package_pids()
    ]
    if not old_indexes:
        raise StickyRedeliveryCompatibilityError(
            "process timeline never observes the exact old pid through pidof or ps"
        )
    after_old = observations[old_indexes[-1] + 1 :]
    if len(after_old) < 2:
        raise StickyRedeliveryCompatibilityError(
            "process timeline has fewer than two observations after the old pid"
        )
    continuity_observations = [
        observations[old_indexes[-1]],
        *after_old,
    ]
    largest_gap_ms = max(
        current.unix_ms - previous.unix_ms
        for previous, current in zip(
            continuity_observations,
            continuity_observations[1:],
        )
    )
    if largest_gap_ms > MAX_TIMELINE_OBSERVATION_GAP_MS:
        raise StickyRedeliveryCompatibilityError(
            "process timeline is not continuous after the old pid: "
            f"largest observation gap {largest_gap_ms}ms exceeds "
            f"{MAX_TIMELINE_OBSERVATION_GAP_MS}ms"
        )
    replacements = [
        sorted(observation.package_pids())
        for observation in after_old
        if observation.package_pids()
    ]
    if replacements:
        raise StickyRedeliveryCompatibilityError(
            "process timeline observes a process after the old pid: "
            f"{replacements[0]!r}"
        )
    first_absent_unix_ms = after_old[0].unix_ms
    last_absent_unix_ms = after_old[-1].unix_ms
    confirmed_absence_ms = last_absent_unix_ms - first_absent_unix_ms
    if confirmed_absence_ms < minimum_absence_ms:
        raise StickyRedeliveryCompatibilityError(
            "confirmed no-process observation window is too short: "
            f"{confirmed_absence_ms}ms < {minimum_absence_ms}ms"
        )
    observation_end_lag_ms = observation_end_unix_ms - last_absent_unix_ms
    if (
        observation_end_lag_ms < 0
        or observation_end_lag_ms > MAX_TIMELINE_OBSERVATION_GAP_MS
    ):
        raise StickyRedeliveryCompatibilityError(
            "process timeline does not reach the frozen observation end: "
            f"lag={observation_end_lag_ms}ms"
        )
    return first_absent_unix_ms, last_absent_unix_ms, confirmed_absence_ms


def _verify_logcat(
    evidence_dir: Path,
    package: str,
    old_pid: int,
    continuous_evidence_token: str,
) -> None:
    text = _read_text(evidence_dir, LOGCAT_FILE)
    start_heartbeat = (
        "app.netpilot continuous_evidence phase=start "
        f"token={continuous_evidence_token}"
    )
    end_heartbeat = (
        "app.netpilot continuous_evidence phase=end "
        f"token={continuous_evidence_token}"
    )
    start_positions = [
        match.start()
        for match in re.finditer(re.escape(start_heartbeat), text)
    ]
    end_positions = [
        match.start()
        for match in re.finditer(re.escape(end_heartbeat), text)
    ]
    if len(start_positions) != 1 or len(end_positions) != 1:
        raise StickyRedeliveryCompatibilityError(
            "continuous logcat does not contain exactly one matching start "
            "and end heartbeat"
        )
    death_pattern = re.compile(
        rf"(?m)^.*\bActivityManager: Process {re.escape(package)} "
        rf"\(pid {old_pid}\) has died:[^\n]*$"
    )
    deaths = list(death_pattern.finditer(text))
    if len(deaths) != 1:
        raise StickyRedeliveryCompatibilityError(
            "logcat must contain exactly one ActivityManager death record for "
            "the exact package and old pid"
        )
    if not (
        start_positions[0] < deaths[0].start() < end_positions[0]
    ):
        raise StickyRedeliveryCompatibilityError(
            "continuous logcat heartbeat/death ordering is invalid"
        )
    before_death = text[start_positions[0] : deaths[0].start()]
    old_start_pattern = re.compile(
        rf"\bActivityManager: Start proc {old_pid}:"
        rf"{re.escape(package)}(?=[/:\s])"
    )
    if old_start_pattern.search(before_death) is None:
        raise StickyRedeliveryCompatibilityError(
            "continuous logcat does not prove the old package process start "
            "between its start heartbeat and death"
        )
    after_death = text[deaths[0].end() : end_positions[0]]
    new_process_pattern = re.compile(
        rf"\bActivityManager: Start proc [1-9][0-9]*:"
        rf"{re.escape(package)}(?=[/:\s])"
    )
    if new_process_pattern.search(after_death) is not None:
        raise StickyRedeliveryCompatibilityError(
            "logcat records a new package process after the old-pid death"
        )
    if "netpilot_verified_service_start" in after_death:
        raise StickyRedeliveryCompatibilityError(
            "logcat records a verified Service start callback after the "
            "old-pid death"
        )


def verify_sticky_redelivery_compatibility(
    evidence_dir: Path,
    package: str,
    old_pid: int,
    minimum_absence_ms: int,
    device_api: int = 35,
) -> StickyRedeliveryCompatibility:
    if (
        not package
        or re.fullmatch(
            r"[a-zA-Z][a-zA-Z0-9_]*(?:\.[a-zA-Z0-9_]+)+",
            package,
        )
        is None
    ):
        raise StickyRedeliveryCompatibilityError(
            f"package is not a canonical Android package name: {package!r}"
        )
    if isinstance(device_api, bool) or device_api < 29:
        raise StickyRedeliveryCompatibilityError(
            f"device API must be at least 29: {device_api!r}"
        )
    if (
        isinstance(old_pid, bool)
        or not isinstance(old_pid, int)
        or old_pid <= 0
    ):
        raise StickyRedeliveryCompatibilityError("old pid must be positive")
    if (
        isinstance(minimum_absence_ms, bool)
        or not isinstance(minimum_absence_ms, int)
        or minimum_absence_ms < MINIMUM_CLASSIFIABLE_ABSENCE_MS
    ):
        raise StickyRedeliveryCompatibilityError(
            "minimum absence must be at least "
            f"{MINIMUM_CLASSIFIABLE_ABSENCE_MS}ms"
        )
    if not evidence_dir.is_dir():
        raise StickyRedeliveryCompatibilityError(
            f"evidence directory does not exist: {evidence_dir}"
        )

    _verify_freeze(evidence_dir, old_pid)
    kill_boundary_process_state = _verify_kill_boundary_state(evidence_dir, old_pid)
    for filename in QUEUE_FILES:
        _verify_queue_contract(evidence_dir, filename, package)
    for filename in SERVICE_FILES:
        _verify_service_snapshot(
            evidence_dir,
            filename,
            package,
            device_api=device_api,
            allow_absent=filename == "recovery-wait-final-services.txt",
        )
    for filename in PACKAGE_FILES:
        _verify_package_snapshot(evidence_dir, filename, package)
    _verify_scheduler_environment(evidence_dir, package, device_api)
    continuous_health = _verify_continuous_evidence_health(evidence_dir)
    first_absent, last_absent, confirmed_absence = _verify_process_timeline(
        evidence_dir,
        package,
        old_pid,
        minimum_absence_ms,
        continuous_health.observation_end_unix_ms,
    )
    _verify_logcat(
        evidence_dir,
        package,
        old_pid,
        continuous_health.token,
    )
    return StickyRedeliveryCompatibility(
        old_pid=old_pid,
        kill_boundary_process_state=kill_boundary_process_state,
        first_confirmed_absent_unix_ms=first_absent,
        last_confirmed_absent_unix_ms=last_absent,
        confirmed_absence_ms=confirmed_absence,
    )


def render_evidence(result: StickyRedeliveryCompatibility) -> str:
    return "\n".join(
        (
            f"schema={SCHEMA}",
            f"android_sticky_redelivery_compatibility={result.classification}",
            f"android_sticky_redelivery_product_gate={result.product_gate}",
            "",
        )
    )


def _positive_integer(raw: str) -> int:
    try:
        value = int(raw)
    except ValueError as error:
        raise argparse.ArgumentTypeError("must be an integer") from error
    if value <= 0:
        raise argparse.ArgumentTypeError("must be positive")
    return value


def _parse_args(argv: list[str]) -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description=(
            "Classify a bounded physical-device START_STICKY non-redelivery "
            "observation without treating it as product recovery."
        )
    )
    parser.add_argument("--evidence-dir", required=True, type=Path)
    parser.add_argument("--package", required=True)
    parser.add_argument("--old-pid", required=True, type=_positive_integer)
    parser.add_argument(
        "--minimum-absence-ms",
        required=True,
        type=_positive_integer,
    )
    parser.add_argument("--device-api", type=_positive_integer, default=35)
    return parser.parse_args(argv)


def main(argv: list[str] | None = None) -> int:
    args = _parse_args(sys.argv[1:] if argv is None else argv)
    try:
        result = verify_sticky_redelivery_compatibility(
            args.evidence_dir,
            args.package,
            args.old_pid,
            args.minimum_absence_ms,
            args.device_api,
        )
    except StickyRedeliveryCompatibilityError as error:
        print(
            f"Android sticky-redelivery compatibility evidence failed: {error}",
            file=sys.stderr,
        )
        return 1
    sys.stdout.write(render_evidence(result))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
