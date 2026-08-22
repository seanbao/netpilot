#!/usr/bin/env python3
"""Verify exact cross-process evidence for Android notification Stop cold delivery."""

from __future__ import annotations

import argparse
import hashlib
import json
from dataclasses import dataclass
from pathlib import Path
import re
import sys
from typing import Any


SCHEMA_VERSION = 4
SCENARIO = "notification_stop_process_death"
TOKEN = re.compile(r"[0-9a-f]{32}")
TARGET = re.compile(r"nst1:[0-9a-f]{64}")
LINEAGE = re.compile(r"h1:[0-9a-f]{32}")
SHA256 = re.compile(r"sha256:[0-9a-f]{64}")
LOGICAL_ID = re.compile(r"m1:[1-9][0-9]*:[1-9][0-9]*:[0-9a-f]{32}")
EFFECT_ID = re.compile(r"e1:[0-9a-f]{32}")
PROOF_ID = re.compile(r"p1:[0-9a-f]{32}")
CORE_LINEAGE = re.compile(r"s1:[0-9a-f]{32}")
BOOT_ID = re.compile(
    r"[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}"
)
DEFAULT_PROCESS = "app.netpilot.android"
DISPATCH_PROCESS = f"{DEFAULT_PROCESS}:notification_stop_dispatch"
PROBE_PROCESS = f"{DEFAULT_PROCESS}:notification_stop_probe"
START_CURSOR_DOMAIN = "android-host-start-session-v1"
RESTORE_CURSOR_DOMAIN = "android-host-native-runtime-restore-session-v1"


class NotificationStopProcessDeathVerificationError(RuntimeError):
    """Evidence cannot prove the destructive notification Stop contract."""


@dataclass(frozen=True)
class ProcessIdentity:
    pid: int
    start_ticks: int
    process_name: str
    boot_id: str


@dataclass(frozen=True)
class Verification:
    scenario_token: str
    old_pid: int
    dispatcher_pid: int
    receiver_pid: int
    reopen_pid: int
    logical_id: str
    convergence_kind: str
    boot_id: str


def _load(path: Path, label: str) -> dict[str, Any]:
    try:
        value = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, UnicodeDecodeError, json.JSONDecodeError) as error:
        raise NotificationStopProcessDeathVerificationError(
            f"cannot read {label} evidence {path}: {error}"
        ) from error
    if not isinstance(value, dict):
        raise NotificationStopProcessDeathVerificationError(f"{label} evidence is not an object")
    if value.get("schema_version") != SCHEMA_VERSION or value.get("scenario") != SCENARIO:
        raise NotificationStopProcessDeathVerificationError(
            f"{label} evidence has an invalid schema or scenario"
        )
    return value


def _object(value: Any, label: str) -> dict[str, Any]:
    if not isinstance(value, dict):
        raise NotificationStopProcessDeathVerificationError(f"{label} is not an object")
    return value


def _positive_int(value: Any, label: str) -> int:
    if not isinstance(value, int) or isinstance(value, bool) or value <= 0:
        raise NotificationStopProcessDeathVerificationError(f"{label} is not a positive integer")
    return value


def _nonnegative_int(value: Any, label: str) -> int:
    if not isinstance(value, int) or isinstance(value, bool) or value < 0:
        raise NotificationStopProcessDeathVerificationError(f"{label} is not non-negative")
    return value


def _matches(value: Any, pattern: re.Pattern[str], label: str) -> str:
    if not isinstance(value, str) or pattern.fullmatch(value) is None:
        raise NotificationStopProcessDeathVerificationError(f"{label} is not canonical")
    return value


def _equal(actual: Any, expected: Any, label: str) -> None:
    if actual != expected:
        raise NotificationStopProcessDeathVerificationError(
            f"{label} is {actual!r}, expected {expected!r}"
        )


def _true(value: Any, label: str) -> None:
    if value is not True:
        raise NotificationStopProcessDeathVerificationError(f"{label} is not true")


def _process(value: Any, label: str, expected_name: str) -> ProcessIdentity:
    process = _object(value, label)
    pid = _positive_int(process.get("pid"), f"{label}.pid")
    start_ticks = _positive_int(process.get("start_ticks"), f"{label}.start_ticks")
    _equal(process.get("process_name"), expected_name, f"{label}.process_name")
    boot_id = _matches(process.get("boot_id"), BOOT_ID, f"{label}.boot_id")
    return ProcessIdentity(pid, start_ticks, expected_name, boot_id)


def _tunnel(value: Any, label: str, *, require_active: bool = False) -> dict[str, Any]:
    tunnel = _object(value, label)
    _matches(tunnel.get("ref_token"), re.compile(r"[0-9a-f]{64}"), f"{label}.ref_token")
    _positive_int(tunnel.get("ref_generation"), f"{label}.ref_generation")
    _positive_int(tunnel.get("revision"), f"{label}.revision")
    _positive_int(tunnel.get("updated_unix_ms"), f"{label}.updated_unix_ms")
    if require_active:
        _equal(tunnel.get("phase"), "Active", f"{label}.phase")
    profile_id = tunnel.get("profile_id")
    if "profile_id" in tunnel and (not isinstance(profile_id, str) or not profile_id):
        raise NotificationStopProcessDeathVerificationError(f"{label}.profile_id is invalid")
    return tunnel


def _host(value: Any, label: str) -> dict[str, Any]:
    host = _object(value, label)
    _matches(host.get("lineage"), LINEAGE, f"{label}.lineage")
    _positive_int(host.get("generation"), f"{label}.generation")
    _nonnegative_int(host.get("command_count"), f"{label}.command_count")
    _nonnegative_int(host.get("dedupe_floor_unix_ms"), f"{label}.dedupe_floor_unix_ms")
    return host


def _same_logical_tunnel(left: dict[str, Any], right: dict[str, Any], label: str) -> None:
    for field in ("ref_token", "ref_generation"):
        _equal(right.get(field), left.get(field), f"{label}.{field}")
    for field in ("revision", "updated_unix_ms"):
        if right.get(field, 0) < left.get(field, 0):
            raise NotificationStopProcessDeathVerificationError(
                f"{label}.{field} regressed across the same logical tunnel"
            )


def _exact_cursor(left: dict[str, Any], right: dict[str, Any], label: str) -> None:
    for field in ("ref_token", "ref_generation", "revision", "updated_unix_ms"):
        _equal(right.get(field), left.get(field), f"{label}.{field}")


def _start_successor_tunnel(
    previous: dict[str, Any], successor: dict[str, Any], label: str
) -> None:
    if successor.get("ref_token") == previous.get("ref_token"):
        raise NotificationStopProcessDeathVerificationError(
            f"{label}.ref_token reused the pre-start capability"
        )
    _equal(
        successor.get("ref_generation"),
        previous.get("ref_generation", 0) + 1,
        f"{label}.ref_generation",
    )
    _equal(successor.get("revision"), 1, f"{label}.revision")
    if successor.get("updated_unix_ms", 0) <= previous.get("updated_unix_ms", 0):
        raise NotificationStopProcessDeathVerificationError(
            f"{label}.updated_unix_ms did not strictly advance across start"
        )


def _artifact(value: Any, label: str) -> dict[str, Any]:
    artifact = _object(value, label)
    _matches(artifact.get("sha256"), re.compile(r"[0-9a-f]{64}"), f"{label}.sha256")
    _positive_int(artifact.get("size_bytes"), f"{label}.size_bytes")
    _matches(
        artifact.get("source_state_lineage"),
        CORE_LINEAGE,
        f"{label}.source_state_lineage",
    )
    _positive_int(
        artifact.get("source_state_generation"), f"{label}.source_state_generation"
    )
    if not isinstance(artifact.get("smart_routing"), bool):
        raise NotificationStopProcessDeathVerificationError(
            f"{label}.smart_routing is not boolean"
        )
    return artifact


def _claim_fingerprint(
    *,
    effect_id: str,
    ordinal: int,
    logical_id: str,
    payload_fingerprint: str,
    command_created_unix_ms: int,
    command_expires_unix_ms: int,
    attempt: int,
    lease_owner: str,
    lease_until_unix_ms: int,
    predecessor: dict[str, Any],
    successor: dict[str, Any] | None,
    desired_artifact: dict[str, Any] | None,
    effect_kind: str,
) -> str:
    fields: list[str] = []

    def field(value: str | None) -> None:
        fields.append("-1:" if value is None else f"{len(value)}:{value}")

    def cursor(value: dict[str, Any] | None) -> None:
        if value is None:
            field(None)
            return
        field("cursor")
        field(str(value["ref_token"]))
        field(str(value["ref_generation"]))
        field(str(value["revision"]))
        field(str(value["updated_unix_ms"]))

    def artifact(value: dict[str, Any] | None) -> None:
        if value is None:
            field(None)
            return
        field("artifact")
        field(str(value["sha256"]))
        field(str(value["size_bytes"]))
        field(str(value["source_state_lineage"]))
        field(str(value["source_state_generation"]))
        field("1" if value["smart_routing"] else "0")

    field("android-host-effect-claim-v2")
    field(effect_id)
    field(str(ordinal))
    field(logical_id)
    field("OPERATION_START_TUNNEL")
    field(payload_fingerprint)
    field(str(command_created_unix_ms))
    field(str(command_expires_unix_ms))
    field(effect_kind)
    field(str(attempt))
    field(lease_owner)
    field(str(lease_until_unix_ms))
    cursor(predecessor)
    cursor(successor)
    artifact(desired_artifact)
    artifact(None)
    cursor(None)
    return "sha256:" + hashlib.sha256("".join(fields).encode("utf-8")).hexdigest()


def _arm_start_provenance(
    value: Any,
    *,
    bootstrap_tunnel: dict[str, Any],
    seed_tunnel: dict[str, Any],
) -> None:
    arm_start = _object(value, "seed.arm_start")
    _equal(arm_start.get("domain"), START_CURSOR_DOMAIN, "seed.arm_start.domain")
    predecessor = _tunnel(
        arm_start.get("predecessor_cursor"), "seed.arm_start.predecessor_cursor"
    )
    successor = _tunnel(arm_start.get("successor_cursor"), "seed.arm_start.successor_cursor")
    _exact_cursor(bootstrap_tunnel, predecessor, "seed.arm_start predecessor")

    command = _object(arm_start.get("command"), "seed.arm_start.command")
    logical_id = _matches(
        command.get("logical_id"), LOGICAL_ID, "seed.arm_start.command.logical_id"
    )
    _equal(
        command.get("operation"),
        "StartTunnel",
        "seed.arm_start.command.operation",
    )
    expected_token = hashlib.sha256(
        f"{START_CURSOR_DOMAIN}\0{logical_id}".encode("utf-8")
    ).hexdigest()
    _equal(
        successor.get("ref_token"),
        expected_token,
        "seed.arm_start successor derived token",
    )
    _exact_cursor(seed_tunnel, successor, "seed.arm_start successor")
    _start_successor_tunnel(predecessor, successor, "seed.arm_start successor")

    payload_fingerprint = _matches(
        command.get("payload_fingerprint"),
        SHA256,
        "seed.arm_start.command.payload_fingerprint",
    )
    canonical_payload = command.get("canonical_payload")
    if not isinstance(canonical_payload, str) or not canonical_payload:
        raise NotificationStopProcessDeathVerificationError(
            "seed.arm_start.command.canonical_payload is invalid"
        )
    _equal(
        payload_fingerprint,
        "sha256:" + hashlib.sha256(canonical_payload.encode("utf-8")).hexdigest(),
        "seed.arm_start.command payload fingerprint",
    )
    created = _positive_int(command.get("created_unix_ms"), "seed.arm_start.command.created_unix_ms")
    expires = _positive_int(command.get("expires_unix_ms"), "seed.arm_start.command.expires_unix_ms")
    logical_parts = logical_id.split(":")
    _equal(created, int(logical_parts[1]), "seed.arm_start.command logical creation time")
    _equal(expires, int(logical_parts[2]), "seed.arm_start.command logical expiry time")
    if expires <= created:
        raise NotificationStopProcessDeathVerificationError(
            "seed.arm_start.command expires before creation"
        )
    _positive_int(command.get("updated_unix_ms"), "seed.arm_start.command.updated_unix_ms")
    _positive_int(command.get("terminal_unix_ms"), "seed.arm_start.command.terminal_unix_ms")
    _equal(command.get("phase"), "Settled", "seed.arm_start.command.phase")
    _equal(command.get("state"), "Committed", "seed.arm_start.command.state")
    command_target = _tunnel(
        command.get("target_tunnel"), "seed.arm_start.command.target_tunnel"
    )
    _exact_cursor(successor, command_target, "seed.arm_start command successor")

    preparation = _object(
        arm_start.get("preparation_effect"),
        "seed.arm_start.preparation_effect",
    )
    preparation_id = _matches(
        preparation.get("effect_id"),
        EFFECT_ID,
        "seed.arm_start.preparation_effect.effect_id",
    )
    expected_preparation_id = "e1:" + hashlib.sha256(
        f"android-host-effect-v1\0{logical_id}:1".encode("utf-8")
    ).hexdigest()[:32]
    _equal(
        preparation_id,
        expected_preparation_id,
        "seed.arm_start.preparation_effect derived identity",
    )
    preparation_ordinal = _positive_int(
        preparation.get("ordinal"),
        "seed.arm_start.preparation_effect.ordinal",
    )
    _equal(preparation_ordinal, 1, "seed.arm_start.preparation_effect.ordinal")
    _equal(
        preparation.get("command_logical_id"),
        logical_id,
        "seed.arm_start.preparation_effect.command_logical_id",
    )
    _equal(
        preparation.get("kind"),
        "PrepareStartArtifact",
        "seed.arm_start.preparation_effect.kind",
    )
    _equal(
        preparation.get("state"),
        "Succeeded",
        "seed.arm_start.preparation_effect.state",
    )
    preparation_attempt = _positive_int(
        preparation.get("attempt"),
        "seed.arm_start.preparation_effect.attempt",
    )
    preparation_lease_owner = preparation.get("lease_owner")
    if not isinstance(preparation_lease_owner, str) or not preparation_lease_owner:
        raise NotificationStopProcessDeathVerificationError(
            "seed.arm_start.preparation_effect.lease_owner is invalid"
        )
    preparation_lease_until = _positive_int(
        preparation.get("lease_until_unix_ms"),
        "seed.arm_start.preparation_effect.lease_until_unix_ms",
    )
    _positive_int(
        preparation.get("created_unix_ms"),
        "seed.arm_start.preparation_effect.created_unix_ms",
    )
    _positive_int(
        preparation.get("updated_unix_ms"),
        "seed.arm_start.preparation_effect.updated_unix_ms",
    )
    _positive_int(
        preparation.get("terminal_unix_ms"),
        "seed.arm_start.preparation_effect.terminal_unix_ms",
    )
    preparation_target = _tunnel(
        preparation.get("target_tunnel"),
        "seed.arm_start.preparation_effect.target_tunnel",
    )
    _exact_cursor(
        predecessor,
        preparation_target,
        "seed.arm_start preparation predecessor",
    )
    preparation_proof = _object(
        preparation.get("last_proof"),
        "seed.arm_start.preparation_effect.last_proof",
    )
    preparation_proof_id = _matches(
        preparation_proof.get("proof_id"),
        PROOF_ID,
        "seed.arm_start.preparation_effect.last_proof.proof_id",
    )
    expected_preparation_proof_id = "p1:" + hashlib.sha256(
        (
            "android-host-effect-proof-v1\0"
            f"{preparation_id}:{preparation_attempt}:succeeded"
        ).encode("utf-8")
    ).hexdigest()[:32]
    _equal(
        preparation_proof_id,
        expected_preparation_proof_id,
        "seed.arm_start.preparation_effect.last_proof derived identity",
    )
    _equal(
        preparation_proof.get("outcome"),
        "Succeeded",
        "seed.arm_start.preparation_effect.last_proof.outcome",
    )
    _positive_int(
        preparation_proof.get("observed_unix_ms"),
        "seed.arm_start.preparation_effect.last_proof.observed_unix_ms",
    )
    preparation_claim_fingerprint = _matches(
        preparation_proof.get("claim_fingerprint"),
        SHA256,
        "seed.arm_start.preparation_effect.last_proof.claim_fingerprint",
    )
    _equal(
        preparation_claim_fingerprint,
        _claim_fingerprint(
            effect_id=preparation_id,
            ordinal=preparation_ordinal,
            logical_id=logical_id,
            payload_fingerprint=payload_fingerprint,
            command_created_unix_ms=created,
            command_expires_unix_ms=expires,
            attempt=preparation_attempt,
            lease_owner=preparation_lease_owner,
            lease_until_unix_ms=preparation_lease_until,
            predecessor=predecessor,
            successor=None,
            desired_artifact=None,
            effect_kind="prepare_start_artifact",
        ),
        "seed.arm_start.preparation_effect.last_proof derived claim fingerprint",
    )
    preparation_witness = preparation_proof.get("external_witness_id")
    if not isinstance(preparation_witness, str) or not preparation_witness:
        raise NotificationStopProcessDeathVerificationError(
            "seed.arm_start.preparation_effect.last_proof.external_witness_id is invalid"
        )
    preparation_artifact = _artifact(
        preparation_proof.get("desired_artifact"),
        "seed.arm_start.preparation_effect.last_proof.desired_artifact",
    )

    effect = _object(arm_start.get("effect"), "seed.arm_start.effect")
    effect_id = _matches(
        effect.get("effect_id"), EFFECT_ID, "seed.arm_start.effect.effect_id"
    )
    expected_effect_id = "e1:" + hashlib.sha256(
        f"android-host-effect-v1\0{logical_id}:2".encode("utf-8")
    ).hexdigest()[:32]
    _equal(effect_id, expected_effect_id, "seed.arm_start.effect derived identity")
    ordinal = _positive_int(effect.get("ordinal"), "seed.arm_start.effect.ordinal")
    _equal(ordinal, 2, "seed.arm_start.effect.ordinal")
    _equal(
        effect.get("command_logical_id"), logical_id, "seed.arm_start.effect.command_logical_id"
    )
    _equal(effect.get("kind"), "StartNativeTunnel", "seed.arm_start.effect.kind")
    _equal(effect.get("state"), "Succeeded", "seed.arm_start.effect.state")
    attempt = _positive_int(effect.get("attempt"), "seed.arm_start.effect.attempt")
    lease_owner = effect.get("lease_owner")
    if not isinstance(lease_owner, str) or not lease_owner:
        raise NotificationStopProcessDeathVerificationError(
            "seed.arm_start.effect.lease_owner is invalid"
        )
    lease_until = _positive_int(
        effect.get("lease_until_unix_ms"), "seed.arm_start.effect.lease_until_unix_ms"
    )
    _positive_int(effect.get("created_unix_ms"), "seed.arm_start.effect.created_unix_ms")
    _positive_int(effect.get("updated_unix_ms"), "seed.arm_start.effect.updated_unix_ms")
    _positive_int(effect.get("terminal_unix_ms"), "seed.arm_start.effect.terminal_unix_ms")
    effect_target = _tunnel(
        effect.get("target_tunnel"), "seed.arm_start.effect.target_tunnel"
    )
    effect_desired = _tunnel(
        effect.get("desired_tunnel"), "seed.arm_start.effect.desired_tunnel"
    )
    _exact_cursor(predecessor, effect_target, "seed.arm_start effect predecessor")
    _exact_cursor(successor, effect_desired, "seed.arm_start effect successor")
    desired_artifact = _artifact(
        effect.get("desired_artifact"), "seed.arm_start.effect.desired_artifact"
    )

    proof = _object(effect.get("last_proof"), "seed.arm_start.effect.last_proof")
    proof_id = _matches(
        proof.get("proof_id"), PROOF_ID, "seed.arm_start.effect.last_proof.proof_id"
    )
    expected_proof_id = "p1:" + hashlib.sha256(
        f"android-host-effect-proof-v1\0{effect_id}:{attempt}:succeeded".encode("utf-8")
    ).hexdigest()[:32]
    _equal(
        proof_id,
        expected_proof_id,
        "seed.arm_start.effect.last_proof derived identity",
    )
    _equal(
        proof.get("outcome"), "Succeeded", "seed.arm_start.effect.last_proof.outcome"
    )
    _positive_int(
        proof.get("observed_unix_ms"), "seed.arm_start.effect.last_proof.observed_unix_ms"
    )
    claim_fingerprint = _matches(
        proof.get("claim_fingerprint"), SHA256, "seed.arm_start.effect.last_proof.claim_fingerprint"
    )
    _equal(
        claim_fingerprint,
        _claim_fingerprint(
            effect_id=effect_id,
            ordinal=ordinal,
            logical_id=logical_id,
            payload_fingerprint=payload_fingerprint,
            command_created_unix_ms=created,
            command_expires_unix_ms=expires,
            attempt=attempt,
            lease_owner=lease_owner,
            lease_until_unix_ms=lease_until,
            predecessor=predecessor,
            successor=successor,
            desired_artifact=desired_artifact,
            effect_kind="start_native_tunnel",
        ),
        "seed.arm_start.effect.last_proof derived claim fingerprint",
    )
    _matches(
        proof.get("native_runtime_fence_fingerprint"),
        SHA256,
        "seed.arm_start.effect.last_proof.native_runtime_fence_fingerprint",
    )
    witness = proof.get("external_witness_id")
    if not isinstance(witness, str) or not witness:
        raise NotificationStopProcessDeathVerificationError(
            "seed.arm_start.effect.last_proof.external_witness_id is invalid"
        )
    proof_artifact = _artifact(
        proof.get("desired_artifact"),
        "seed.arm_start.effect.last_proof.desired_artifact",
    )
    _equal(proof_artifact, desired_artifact, "seed.arm_start proof artifact")
    _equal(
        preparation_artifact,
        desired_artifact,
        "seed.arm_start preparation artifact",
    )

    stable = _object(arm_start.get("stable_owner"), "seed.arm_start.stable_owner")
    _equal(stable.get("phase"), "Stable", "seed.arm_start.stable_owner.phase")
    _positive_int(stable.get("epoch"), "seed.arm_start.stable_owner.epoch")
    stable_tunnel = _tunnel(stable.get("tunnel"), "seed.arm_start.stable_owner.tunnel")
    _exact_cursor(successor, stable_tunnel, "seed.arm_start stable successor")
    stable_artifact = _artifact(
        stable.get("artifact"), "seed.arm_start.stable_owner.artifact"
    )
    _equal(stable_artifact, desired_artifact, "seed.arm_start stable artifact")


def _derive_target(host_lineage: str, target: dict[str, Any]) -> str:
    fields = (
        "netpilot-notification-stop-target-v1",
        host_lineage,
        target["ref_token"],
        str(target["ref_generation"]),
    )
    canonical = "".join(f"{len(value)}:{value}" for value in fields)
    return "nst1:" + hashlib.sha256(canonical.encode("utf-8")).hexdigest()


def _command(
    value: Any,
    label: str,
    *,
    logical_id: str,
    expected_reason: str,
) -> dict[str, Any]:
    command = _object(value, label)
    _equal(command.get("logical_id"), logical_id, f"{label}.logical_id")
    _equal(command.get("operation"), "StopTunnel", f"{label}.operation")
    payload_fingerprint = _matches(
        command.get("payload_fingerprint"), SHA256, f"{label}.payload_fingerprint"
    )
    canonical_payload = command.get("canonical_payload")
    if not isinstance(canonical_payload, str) or not canonical_payload:
        raise NotificationStopProcessDeathVerificationError(
            f"{label}.canonical_payload is invalid"
        )
    try:
        payload = json.loads(canonical_payload)
    except json.JSONDecodeError as error:
        raise NotificationStopProcessDeathVerificationError(
            f"{label}.canonical_payload is not JSON"
        ) from error
    if not isinstance(payload, dict):
        raise NotificationStopProcessDeathVerificationError(
            f"{label}.canonical_payload is not an object"
        )
    normalized_payload = json.dumps(
        payload,
        ensure_ascii=False,
        separators=(",", ":"),
        sort_keys=True,
    )
    _equal(canonical_payload, normalized_payload, f"{label}.canonical_payload")
    _equal(
        payload_fingerprint,
        "sha256:" + hashlib.sha256(canonical_payload.encode("utf-8")).hexdigest(),
        f"{label}.payload_fingerprint",
    )
    if set(payload) != {"expected_host_state_version", "expected_tunnel", "reason"}:
        raise NotificationStopProcessDeathVerificationError(
            f"{label}.canonical_payload fields are not the exact Stop contract"
        )
    _equal(payload.get("reason"), expected_reason, f"{label}.canonical_payload.reason")
    expected_host = _object(
        payload.get("expected_host_state_version"),
        f"{label}.canonical_payload.expected_host_state_version",
    )
    _matches(
        expected_host.get("lineage"),
        LINEAGE,
        f"{label}.canonical_payload.expected_host_state_version.lineage",
    )
    _positive_int(
        expected_host.get("generation"),
        f"{label}.canonical_payload.expected_host_state_version.generation",
    )
    created = _positive_int(command.get("created_unix_ms"), f"{label}.created_unix_ms")
    expires = _positive_int(command.get("expires_unix_ms"), f"{label}.expires_unix_ms")
    if expires <= created:
        raise NotificationStopProcessDeathVerificationError(f"{label} expires before creation")
    _positive_int(command.get("updated_unix_ms"), f"{label}.updated_unix_ms")
    if not isinstance(command.get("phase"), str) or not command["phase"]:
        raise NotificationStopProcessDeathVerificationError(f"{label}.phase is invalid")
    if not isinstance(command.get("state"), str) or not command["state"]:
        raise NotificationStopProcessDeathVerificationError(f"{label}.state is invalid")
    target = _tunnel(command.get("target_tunnel"), f"{label}.target_tunnel")
    expected_tunnel = _object(
        payload.get("expected_tunnel"),
        f"{label}.canonical_payload.expected_tunnel",
    )
    expected_ref = _object(
        expected_tunnel.get("ref"),
        f"{label}.canonical_payload.expected_tunnel.ref",
    )
    _equal(
        expected_ref.get("opaque_id"),
        target["ref_token"],
        f"{label}.canonical_payload.expected_tunnel.ref.opaque_id",
    )
    _equal(
        expected_ref.get("generation"),
        target["ref_generation"],
        f"{label}.canonical_payload.expected_tunnel.ref.generation",
    )
    _equal(
        expected_tunnel.get("revision"),
        target["revision"],
        f"{label}.canonical_payload.expected_tunnel.revision",
    )
    _equal(
        expected_tunnel.get("updated_unix_ms"),
        target["updated_unix_ms"],
        f"{label}.canonical_payload.expected_tunnel.updated_unix_ms",
    )
    return command


def _restore_rebind_chain(
    value: Any,
    label: str,
    *,
    armed_target: dict[str, Any],
    command_target: dict[str, Any],
    host_lineage: str,
    expected_locator: str,
) -> list[dict[str, Any]]:
    if not isinstance(value, list):
        raise NotificationStopProcessDeathVerificationError(f"{label} is not an array")
    _equal(
        _derive_target(host_lineage, armed_target),
        expected_locator,
        f"{label}.armed_locator",
    )
    current = armed_target
    if not value:
        _same_logical_tunnel(current, command_target, f"{label}.direct_target")
        return value

    seen_refs: set[tuple[str, int]] = set()
    for index, raw_edge in enumerate(value):
        edge_label = f"{label}[{index}]"
        edge = _object(raw_edge, edge_label)
        if set(edge) != {"command", "effect"}:
            raise NotificationStopProcessDeathVerificationError(
                f"{edge_label} does not contain exactly command and effect"
            )
        command = _object(edge.get("command"), f"{edge_label}.command")
        logical_id = _matches(
            command.get("logical_id"), LOGICAL_ID, f"{edge_label}.command.logical_id"
        )
        _equal(
            command.get("operation"),
            "RestoreNativeRuntime",
            f"{edge_label}.command.operation",
        )
        predecessor = _tunnel(
            command.get("target_tunnel"), f"{edge_label}.command.target_tunnel"
        )
        _same_logical_tunnel(current, predecessor, f"{edge_label}.predecessor")
        ref = (predecessor["ref_token"], predecessor["ref_generation"])
        if ref in seen_refs:
            raise NotificationStopProcessDeathVerificationError(
                f"{edge_label} repeats a Restore predecessor"
            )
        seen_refs.add(ref)

        effect = _object(edge.get("effect"), f"{edge_label}.effect")
        effect_id = _matches(
            effect.get("effect_id"), EFFECT_ID, f"{edge_label}.effect.effect_id"
        )
        expected_effect_id = "e1:" + hashlib.sha256(
            f"android-host-effect-v1\0{logical_id}:1".encode("utf-8")
        ).hexdigest()[:32]
        _equal(effect_id, expected_effect_id, f"{edge_label}.effect.derived_identity")
        _equal(effect.get("ordinal"), 1, f"{edge_label}.effect.ordinal")
        _equal(
            effect.get("command_logical_id"),
            logical_id,
            f"{edge_label}.effect.command_logical_id",
        )
        _equal(effect.get("kind"), "StartNativeTunnel", f"{edge_label}.effect.kind")
        if not isinstance(effect.get("state"), str) or not effect["state"]:
            raise NotificationStopProcessDeathVerificationError(
                f"{edge_label}.effect.state is invalid"
            )
        effect_predecessor = _tunnel(
            effect.get("target_tunnel"), f"{edge_label}.effect.target_tunnel"
        )
        _exact_cursor(predecessor, effect_predecessor, f"{edge_label}.effect.predecessor")
        successor = _tunnel(
            effect.get("desired_tunnel"), f"{edge_label}.effect.desired_tunnel"
        )
        expected_token = hashlib.sha256(
            f"{RESTORE_CURSOR_DOMAIN}\0{logical_id}".encode("utf-8")
        ).hexdigest()
        _equal(successor.get("ref_token"), expected_token, f"{edge_label}.successor.ref_token")
        _equal(
            successor.get("ref_generation"),
            predecessor["ref_generation"] + 1,
            f"{edge_label}.successor.ref_generation",
        )
        _equal(successor.get("revision"), 1, f"{edge_label}.successor.revision")
        if successor["updated_unix_ms"] <= predecessor["updated_unix_ms"]:
            raise NotificationStopProcessDeathVerificationError(
                f"{edge_label}.successor did not strictly advance"
            )
        current = successor

    _exact_cursor(current, command_target, f"{label}.command_target")
    return value


def verify(
    bootstrap_path: Path,
    seed_path: Path,
    dispatch_path: Path,
    receiver_path: Path,
    reopen_path: Path,
) -> Verification:
    bootstrap = _load(bootstrap_path, "bootstrap")
    seed = _load(seed_path, "seed")
    dispatch = _load(dispatch_path, "dispatch")
    receiver = _load(receiver_path, "receiver")
    reopen = _load(reopen_path, "reopen")

    bootstrap_process = _process(bootstrap.get("process"), "bootstrap.process", DEFAULT_PROCESS)
    seed_process = _process(seed.get("process"), "seed.process", DEFAULT_PROCESS)
    dispatch_process = _process(
        dispatch.get("fixture_process"), "dispatch.fixture_process", DISPATCH_PROCESS
    )
    receiver_process = _process(receiver.get("process"), "receiver.process", DEFAULT_PROCESS)
    reopen_process = _process(reopen.get("process"), "reopen.process", PROBE_PROCESS)
    identities = {
        (process.pid, process.start_ticks)
        for process in (
            bootstrap_process,
            seed_process,
            dispatch_process,
            receiver_process,
            reopen_process,
        )
    }
    if len(identities) != 5:
        raise NotificationStopProcessDeathVerificationError(
            "bootstrap, arm, dispatcher, cold receiver, and reopen are not five process instances"
        )
    runtime_pids = {
        seed_process.pid,
        dispatch_process.pid,
        receiver_process.pid,
        reopen_process.pid,
    }
    if len(runtime_pids) != 4:
        raise NotificationStopProcessDeathVerificationError(
            "arm, dispatcher, cold receiver, and reopen do not have distinct PIDs"
        )
    boot_ids = {
        process.boot_id
        for process in (
            bootstrap_process,
            seed_process,
            dispatch_process,
            receiver_process,
            reopen_process,
        )
    }
    if len(boot_ids) != 1:
        raise NotificationStopProcessDeathVerificationError("device rebooted across gate evidence")

    bootstrap_recorded = _positive_int(
        bootstrap.get("recorded_elapsed_ms"), "bootstrap.recorded_elapsed_ms"
    )
    armed_elapsed = _positive_int(seed.get("armed_elapsed_ms"), "seed.armed_elapsed_ms")
    armed_unix = _positive_int(seed.get("armed_unix_ms"), "seed.armed_unix_ms")
    if armed_elapsed <= bootstrap_recorded:
        raise NotificationStopProcessDeathVerificationError(
            "notification arm did not follow the instrumentation bootstrap"
        )
    bootstrap_tunnel = _tunnel(bootstrap.get("tunnel"), "bootstrap.tunnel")
    _equal(bootstrap_tunnel.get("phase"), "Stopped", "bootstrap.tunnel.phase")
    seed_tunnel = _tunnel(seed.get("tunnel"), "seed.tunnel", require_active=True)
    _start_successor_tunnel(bootstrap_tunnel, seed_tunnel, "seed start successor")
    _equal(seed_tunnel.get("profile_id"), bootstrap.get("profile_id"), "seed profile")
    bootstrap_host = _host(bootstrap.get("host"), "bootstrap.host")
    seed_host = _host(seed.get("host"), "seed.host")
    _equal(seed_host.get("lineage"), bootstrap_host.get("lineage"), "seed host lineage")
    if seed_host["generation"] < bootstrap_host["generation"]:
        raise NotificationStopProcessDeathVerificationError("started Host generation regressed")
    _arm_start_provenance(
        seed.get("arm_start"),
        bootstrap_tunnel=bootstrap_tunnel,
        seed_tunnel=seed_tunnel,
    )

    token = _matches(seed.get("scenario_token"), TOKEN, "seed.scenario_token")
    for label, document in (("dispatch", dispatch), ("receiver", receiver), ("reopen", reopen)):
        _equal(document.get("scenario_token"), token, f"{label}.scenario_token")
    target = _matches(seed.get("target"), TARGET, "seed.target")
    _equal(dispatch.get("target"), target, "dispatch.target")
    _equal(receiver.get("target"), target, "receiver.target")
    _true(seed.get("action_found_with_no_create"), "seed.action_found_with_no_create")
    _true(seed.get("action_is_broadcast"), "seed.action_is_broadcast")
    _true(seed.get("action_is_immutable"), "seed.action_is_immutable")
    _equal(seed.get("action_creator_package"), DEFAULT_PROCESS, "seed.action_creator_package")
    _matches(seed.get("receipt_hash"), SHA256, "seed.receipt_hash")

    dispatch_old = _process(dispatch.get("old_process"), "dispatch.old_process", DEFAULT_PROCESS)
    _equal(dispatch_old, seed_process, "dispatch old process")
    _true(
        dispatch.get("resolved_existing_framework_action"),
        "dispatch.resolved_existing_framework_action",
    )
    _equal(dispatch.get("kill_signal"), "SIGKILL", "dispatch.kill_signal")
    _equal(dispatch.get("package_force_stopped"), False, "dispatch.package_force_stopped")
    _true(dispatch.get("one_shot_consumed"), "dispatch.one_shot_consumed")

    kill_requested = _positive_int(
        dispatch.get("kill_requested_elapsed_ms"), "dispatch.kill_requested_elapsed_ms"
    )
    kill_requested_unix = _positive_int(
        dispatch.get("kill_requested_unix_ms"), "dispatch.kill_requested_unix_ms"
    )
    if kill_requested_unix < armed_unix:
        raise NotificationStopProcessDeathVerificationError(
            "exact process kill predates the notification arm"
        )
    kill_observed = _positive_int(
        dispatch.get("kill_observed_elapsed_ms"), "dispatch.kill_observed_elapsed_ms"
    )
    activity_manager_exit_observed = _positive_int(
        dispatch.get("activity_manager_exit_observed_elapsed_ms"),
        "dispatch.activity_manager_exit_observed_elapsed_ms",
    )
    activity_manager_exit_observed_unix = _positive_int(
        dispatch.get("activity_manager_exit_observed_unix_ms"),
        "dispatch.activity_manager_exit_observed_unix_ms",
    )
    activity_manager_exit_source = dispatch.get("activity_manager_exit_source")
    if activity_manager_exit_source == "historical_exit_info":
        activity_manager_exit_recorded_unix = _positive_int(
            dispatch.get("activity_manager_exit_recorded_unix_ms"),
            "dispatch.activity_manager_exit_recorded_unix_ms",
        )
        _equal(
            dispatch.get("activity_manager_exit_reason"),
            2,
            "dispatch.activity_manager_exit_reason",
        )
        _equal(
            dispatch.get("activity_manager_exit_status"),
            9,
            "dispatch.activity_manager_exit_status",
        )
        if not (
            kill_requested_unix
            <= activity_manager_exit_recorded_unix
            <= activity_manager_exit_observed_unix
        ):
            raise NotificationStopProcessDeathVerificationError(
                "ActivityManager historical exit evidence is outside the exact kill window"
            )
    elif activity_manager_exit_source == "running_app_processes":
        for field in (
            "activity_manager_exit_recorded_unix_ms",
            "activity_manager_exit_reason",
            "activity_manager_exit_status",
        ):
            _equal(dispatch.get(field), None, f"dispatch.{field}")
    else:
        raise NotificationStopProcessDeathVerificationError(
            "dispatch.activity_manager_exit_source is unsupported"
        )
    send_requested = _positive_int(
        dispatch.get("send_requested_elapsed_ms"), "dispatch.send_requested_elapsed_ms"
    )
    send_returned = _positive_int(
        dispatch.get("send_returned_elapsed_ms"), "dispatch.send_returned_elapsed_ms"
    )
    consumed = _positive_int(
        dispatch.get("one_shot_consumed_elapsed_ms"),
        "dispatch.one_shot_consumed_elapsed_ms",
    )
    if not (
        armed_elapsed
        <= kill_requested
        <= kill_observed
        <= activity_manager_exit_observed
        <= send_requested
        <= send_returned
        <= consumed
    ):
        raise NotificationStopProcessDeathVerificationError(
            "kill, kernel exit, ActivityManager exit, PendingIntent send, and one-shot "
            "consumption are out of order"
        )

    initialized = _positive_int(
        receiver.get("process_initialized_elapsed_ms"),
        "receiver.process_initialized_elapsed_ms",
    )
    ingress = _positive_int(
        receiver.get("receiver_ingress_elapsed_ms"), "receiver.receiver_ingress_elapsed_ms"
    )
    terminal_elapsed = _positive_int(
        receiver.get("terminal_elapsed_ms"), "receiver.terminal_elapsed_ms"
    )
    terminal_unix = _positive_int(receiver.get("terminal_unix_ms"), "receiver.terminal_unix_ms")
    if initialized < send_requested or not initialized <= ingress <= terminal_elapsed:
        raise NotificationStopProcessDeathVerificationError(
            "receiver process was not initialized by the post-kill PendingIntent send"
        )
    terminal = _object(receiver.get("terminal"), "receiver.terminal")
    terminal_kind = terminal.get("kind")
    if terminal_kind in {"Staged", "Committed"}:
        convergence_kind = "notification_stop"
        observed_kind = terminal_kind
        expected_reason = "TUNNEL_STOP_REASON_USER"
    elif terminal_kind == "OwnershipLossStopWonRace":
        convergence_kind = "ownership_loss_stop"
        observed_kind = "NoActiveTunnel"
        expected_reason = "TUNNEL_STOP_REASON_RECOVERY"
    else:
        raise NotificationStopProcessDeathVerificationError(
            "receiver.terminal.kind is not a proved notification or ownership-loss Stop"
        )
    _equal(
        terminal.get("observed_kind"),
        observed_kind,
        "receiver.terminal.observed_kind",
    )
    logical_id = _matches(terminal.get("logical_id"), LOGICAL_ID, "receiver.terminal.logical_id")
    _positive_int(terminal.get("service_start_id"), "receiver.terminal.service_start_id")
    _positive_int(
        terminal.get("service_owner_generation"),
        "receiver.terminal.service_owner_generation",
    )
    receiver_command = _command(
        receiver.get("command"),
        "receiver.command",
        logical_id=logical_id,
        expected_reason=expected_reason,
    )
    if terminal_kind == "Committed":
        _equal(receiver_command.get("phase"), "Settled", "receiver.command.phase")
        _equal(receiver_command.get("state"), "Committed", "receiver.command.state")
    receiver_command_target = _tunnel(
        receiver_command.get("target_tunnel"), "receiver.command.target_tunnel"
    )
    receiver_rebind_chain = _restore_rebind_chain(
        receiver.get("rebind_chain"),
        "receiver.rebind_chain",
        armed_target=seed_tunnel,
        command_target=receiver_command_target,
        host_lineage=seed_host["lineage"],
        expected_locator=target,
    )
    logical_parts = logical_id.split(":")
    _equal(
        int(logical_parts[1]),
        receiver_command.get("created_unix_ms"),
        "receiver command logical creation time",
    )
    _equal(
        int(logical_parts[2]),
        receiver_command.get("expires_unix_ms"),
        "receiver command logical expiry time",
    )
    if not kill_requested_unix <= receiver_command["created_unix_ms"] <= terminal_unix:
        raise NotificationStopProcessDeathVerificationError(
            "durable Stop creation is outside the post-kill receiver interval"
        )
    receiver_host = _host(receiver.get("host"), "receiver.host")
    _equal(receiver_host.get("lineage"), seed_host.get("lineage"), "receiver host lineage")
    if receiver_host["generation"] <= seed_host["generation"]:
        raise NotificationStopProcessDeathVerificationError(
            "durable Stop did not advance Host Authority"
        )

    _true(reopen.get("receiver_process_confirmed_dead"), "reopen.receiver_process_confirmed_dead")
    reopen_receiver = _process(
        reopen.get("receiver_process"), "reopen.receiver_process", DEFAULT_PROCESS
    )
    _equal(reopen_receiver, receiver_process, "reopen killed receiver process")
    _equal(reopen.get("receiver_kill_signal"), "SIGKILL", "reopen.receiver_kill_signal")
    receiver_kill_requested = _positive_int(
        reopen.get("receiver_kill_requested_elapsed_ms"),
        "reopen.receiver_kill_requested_elapsed_ms",
    )
    receiver_kill_observed = _positive_int(
        reopen.get("receiver_kill_observed_elapsed_ms"),
        "reopen.receiver_kill_observed_elapsed_ms",
    )
    if receiver_kill_observed < receiver_kill_requested:
        raise NotificationStopProcessDeathVerificationError(
            "reopen receiver SIGKILL observation predates its request"
        )
    _equal(reopen.get("logical_id"), logical_id, "reopen.logical_id")
    reopen_recorded = _positive_int(reopen.get("recorded_elapsed_ms"), "reopen.recorded_elapsed_ms")
    if reopen_recorded <= terminal_elapsed:
        raise NotificationStopProcessDeathVerificationError(
            "fresh SQLite reopen did not follow the cold receiver terminal"
        )
    _equal(
        reopen.get("corrupt_tunnel_snapshot_present"),
        False,
        "reopen.corrupt_tunnel_snapshot_present",
    )
    reopen_command = _command(
        reopen.get("command"),
        "reopen.command",
        logical_id=logical_id,
        expected_reason=expected_reason,
    )
    reopen_command_target = _tunnel(
        reopen_command.get("target_tunnel"), "reopen.command.target_tunnel"
    )
    reopen_rebind_chain = _restore_rebind_chain(
        reopen.get("rebind_chain"),
        "reopen.rebind_chain",
        armed_target=seed_tunnel,
        command_target=reopen_command_target,
        host_lineage=seed_host["lineage"],
        expected_locator=target,
    )
    _equal(reopen_rebind_chain, receiver_rebind_chain, "reopen.rebind_chain")
    _equal(reopen_command.get("phase"), "Settled", "reopen.command.phase")
    _equal(reopen_command.get("state"), "Committed", "reopen.command.state")
    _equal(reopen.get("tunnel_phase"), "Stopped", "reopen.tunnel_phase")
    for field in (
        "logical_id",
        "operation",
        "payload_fingerprint",
        "canonical_payload",
        "created_unix_ms",
        "expires_unix_ms",
    ):
        _equal(reopen_command.get(field), receiver_command.get(field), f"reopen.command.{field}")
    _equal(
        reopen_command.get("target_tunnel"),
        receiver_command.get("target_tunnel"),
        "reopen.command.target_tunnel",
    )
    reopen_host = _host(reopen.get("host"), "reopen.host")
    _equal(reopen_host.get("lineage"), receiver_host.get("lineage"), "reopen host lineage")
    if reopen_host["generation"] < receiver_host["generation"]:
        raise NotificationStopProcessDeathVerificationError("fresh SQLite Host generation regressed")

    return Verification(
        scenario_token=token,
        old_pid=seed_process.pid,
        dispatcher_pid=dispatch_process.pid,
        receiver_pid=receiver_process.pid,
        reopen_pid=reopen_process.pid,
        logical_id=logical_id,
        convergence_kind=convergence_kind,
        boot_id=boot_ids.pop(),
    )


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser()
    parser.add_argument("--bootstrap", type=Path, required=True)
    parser.add_argument("--seed", type=Path, required=True)
    parser.add_argument("--dispatch", type=Path, required=True)
    parser.add_argument("--receiver", type=Path, required=True)
    parser.add_argument("--reopen", type=Path, required=True)
    return parser.parse_args()


def main() -> int:
    args = parse_args()
    try:
        result = verify(
            args.bootstrap,
            args.seed,
            args.dispatch,
            args.receiver,
            args.reopen,
        )
    except NotificationStopProcessDeathVerificationError as error:
        print(f"android notification Stop process-death contract: {error}", file=sys.stderr)
        return 1
    print("android_notification_stop_process_death=passed")
    print(f"android_notification_stop_scenario_token={result.scenario_token}")
    print(f"android_notification_stop_old_pid={result.old_pid}")
    print(f"android_notification_stop_dispatcher_pid={result.dispatcher_pid}")
    print(f"android_notification_stop_receiver_pid={result.receiver_pid}")
    print(f"android_notification_stop_reopen_pid={result.reopen_pid}")
    print(f"android_notification_stop_logical_id={result.logical_id}")
    print(f"android_notification_stop_convergence_kind={result.convergence_kind}")
    print(f"android_notification_stop_boot_id={result.boot_id}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
