from __future__ import annotations

import copy
import hashlib
import json
from pathlib import Path
import tempfile
import unittest

from scripts.assert_android_notification_stop_process_death import (
    NotificationStopProcessDeathVerificationError,
    verify,
)


BOOT_ID = "12345678-1234-1234-1234-123456789abc"
TOKEN = "a" * 32
LINEAGE = "h1:" + "c" * 32
LOGICAL_ID = "m1:1350:301350:" + "d" * 32
START_LOGICAL_ID = "m1:1110:2592001110:" + "7" * 32
START_DOMAIN = "android-host-start-session-v1"
START_TOKEN = hashlib.sha256(
    f"{START_DOMAIN}\0{START_LOGICAL_ID}".encode()
).hexdigest()
RESTORE_DOMAIN = "android-host-native-runtime-restore-session-v1"


def derive_target() -> str:
    fields = (
        "netpilot-notification-stop-target-v1",
        LINEAGE,
        START_TOKEN,
        "9",
    )
    canonical = "".join(f"{len(value)}:{value}" for value in fields)
    return "nst1:" + hashlib.sha256(canonical.encode("utf-8")).hexdigest()


TARGET = derive_target()


def process(pid: int, start_ticks: int, name: str) -> dict[str, object]:
    return {
        "pid": pid,
        "start_ticks": start_ticks,
        "process_name": name,
        "boot_id": BOOT_ID,
    }


def host(generation: int, commands: int) -> dict[str, object]:
    return {
        "lineage": LINEAGE,
        "generation": generation,
        "command_count": commands,
        "dedupe_floor_unix_ms": 0,
    }


def tunnel() -> dict[str, object]:
    return {
        "ref_token": START_TOKEN,
        "ref_generation": 9,
        "revision": 1,
        "updated_unix_ms": 1500,
        "phase": "Active",
        "profile_id": "profile-1",
    }


def bootstrap_tunnel() -> dict[str, object]:
    return {
        "ref_token": "b" * 64,
        "ref_generation": 8,
        "revision": 7,
        "updated_unix_ms": 1100,
        "phase": "Stopped",
    }


def restore_token(logical_id: str) -> str:
    return hashlib.sha256(f"{RESTORE_DOMAIN}\0{logical_id}".encode()).hexdigest()


def artifact() -> dict[str, object]:
    return {
        "sha256": "6" * 64,
        "size_bytes": 4096,
        "source_state_lineage": "s1:" + "5" * 32,
        "source_state_generation": 4,
        "smart_routing": False,
    }


def claim_fingerprint(
    effect_id: str,
    ordinal: int,
    attempt: int,
    predecessor: dict[str, object],
    successor: dict[str, object] | None,
    descriptor: dict[str, object] | None,
    lease_owner: str,
    lease_until_unix_ms: int,
    effect_kind: str,
) -> str:
    values: list[str] = []

    def field(value: object | None) -> None:
        if value is None:
            values.append("-1:")
        else:
            text = str(value)
            values.append(f"{len(text)}:{text}")

    def cursor(value: dict[str, object] | None) -> None:
        if value is None:
            field(None)
            return
        field("cursor")
        for key in ("ref_token", "ref_generation", "revision", "updated_unix_ms"):
            field(value[key])

    def descriptor_value(value: dict[str, object] | None) -> None:
        if value is None:
            field(None)
            return
        field("artifact")
        for key in (
            "sha256",
            "size_bytes",
            "source_state_lineage",
            "source_state_generation",
        ):
            field(value[key])
        field("1" if value["smart_routing"] else "0")

    for value in (
        "android-host-effect-claim-v2",
        effect_id,
        ordinal,
        START_LOGICAL_ID,
        "OPERATION_START_TUNNEL",
        "sha256:" + hashlib.sha256(b'{"start":"stopped"}').hexdigest(),
        1110,
        2592001110,
        effect_kind,
        attempt,
        lease_owner,
        lease_until_unix_ms,
    ):
        field(value)
    cursor(predecessor)
    cursor(successor)
    descriptor_value(descriptor)
    descriptor_value(None)
    cursor(None)
    return "sha256:" + hashlib.sha256("".join(values).encode()).hexdigest()


def start_cursor() -> dict[str, object]:
    value = tunnel()
    value.pop("phase")
    value.pop("profile_id")
    value["ref_token"] = START_TOKEN
    return value


def arm_start_provenance() -> dict[str, object]:
    predecessor = bootstrap_tunnel()
    predecessor.pop("phase")
    successor = start_cursor()
    descriptor = artifact()
    preparation_id = "e1:" + hashlib.sha256(
        f"android-host-effect-v1\0{START_LOGICAL_ID}:1".encode()
    ).hexdigest()[:32]
    preparation_lease_owner = "core-process:start-test"
    preparation_lease_until_unix_ms = 1400
    preparation_proof_id = "p1:" + hashlib.sha256(
        f"android-host-effect-proof-v1\0{preparation_id}:1:succeeded".encode()
    ).hexdigest()[:32]
    effect_id = "e1:" + hashlib.sha256(
        f"android-host-effect-v1\0{START_LOGICAL_ID}:2".encode()
    ).hexdigest()[:32]
    lease_owner = "native-process:start-test"
    lease_until_unix_ms = 1800
    proof_id = "p1:" + hashlib.sha256(
        f"android-host-effect-proof-v1\0{effect_id}:1:succeeded".encode()
    ).hexdigest()[:32]
    return {
        "domain": START_DOMAIN,
        "predecessor_cursor": predecessor,
        "successor_cursor": copy.deepcopy(successor),
        "command": {
            "logical_id": START_LOGICAL_ID,
            "operation": "StartTunnel",
            "payload_fingerprint": "sha256:"
            + hashlib.sha256(b'{"start":"stopped"}').hexdigest(),
            "canonical_payload": '{"start":"stopped"}',
            "created_unix_ms": 1110,
            "expires_unix_ms": 2592001110,
            "updated_unix_ms": 1490,
            "terminal_unix_ms": 1490,
            "phase": "Settled",
            "state": "Committed",
            "target_tunnel": copy.deepcopy(successor),
        },
        "preparation_effect": {
            "effect_id": preparation_id,
            "ordinal": 1,
            "command_logical_id": START_LOGICAL_ID,
            "kind": "PrepareStartArtifact",
            "state": "Succeeded",
            "attempt": 1,
            "lease_owner": preparation_lease_owner,
            "lease_until_unix_ms": preparation_lease_until_unix_ms,
            "created_unix_ms": 1120,
            "updated_unix_ms": 1390,
            "terminal_unix_ms": 1390,
            "target_tunnel": copy.deepcopy(predecessor),
            "last_proof": {
                "proof_id": preparation_proof_id,
                "outcome": "Succeeded",
                "observed_unix_ms": 1380,
                "claim_fingerprint": claim_fingerprint(
                    preparation_id,
                    1,
                    1,
                    predecessor,
                    None,
                    None,
                    preparation_lease_owner,
                    preparation_lease_until_unix_ms,
                    "prepare_start_artifact",
                ),
                "external_witness_id": "core:start-artifact",
                "desired_artifact": copy.deepcopy(descriptor),
            },
        },
        "effect": {
            "effect_id": effect_id,
            "ordinal": 2,
            "command_logical_id": START_LOGICAL_ID,
            "kind": "StartNativeTunnel",
            "state": "Succeeded",
            "attempt": 1,
            "lease_owner": lease_owner,
            "lease_until_unix_ms": lease_until_unix_ms,
            "created_unix_ms": 1120,
            "updated_unix_ms": 1480,
            "terminal_unix_ms": 1480,
            "target_tunnel": copy.deepcopy(predecessor),
            "desired_tunnel": copy.deepcopy(successor),
            "desired_artifact": copy.deepcopy(descriptor),
            "last_proof": {
                "proof_id": proof_id,
                "outcome": "Succeeded",
                "observed_unix_ms": 1470,
                "claim_fingerprint": claim_fingerprint(
                    effect_id,
                    2,
                    1,
                    predecessor,
                    successor,
                    descriptor,
                    lease_owner,
                    lease_until_unix_ms,
                    "start_native_tunnel",
                ),
                "native_runtime_fence_fingerprint": "sha256:" + "b" * 64,
                "external_witness_id": "runtime:start-success",
                "desired_artifact": copy.deepcopy(descriptor),
            },
        },
        "stable_owner": {
            "phase": "Stable",
            "epoch": 8,
            "tunnel": copy.deepcopy(successor),
            "artifact": copy.deepcopy(descriptor),
        },
    }


def sync_stop_payload(
    value: dict[str, object],
    reason: str = "TUNNEL_STOP_REASON_USER",
) -> None:
    target = value["target_tunnel"]
    payload = {
        "expected_host_state_version": {
            "generation": 10,
            "lineage": LINEAGE,
        },
        "expected_tunnel": {
            "ref": {
                "generation": target["ref_generation"],
                "opaque_id": target["ref_token"],
            },
            "revision": target["revision"],
            "updated_unix_ms": target["updated_unix_ms"],
        },
        "reason": reason,
    }
    canonical = json.dumps(payload, separators=(",", ":"), sort_keys=True)
    value["canonical_payload"] = canonical
    value["payload_fingerprint"] = (
        "sha256:" + hashlib.sha256(canonical.encode("utf-8")).hexdigest()
    )


def command(
    phase: str = "Dispatched",
    state: str = "Running",
    reason: str = "TUNNEL_STOP_REASON_USER",
) -> dict[str, object]:
    target = tunnel()
    target.pop("phase")
    target.pop("profile_id")
    value = {
        "logical_id": LOGICAL_ID,
        "operation": "StopTunnel",
        "created_unix_ms": 1350,
        "expires_unix_ms": 301350,
        "updated_unix_ms": 2100,
        "terminal_unix_ms": None,
        "phase": phase,
        "state": state,
        "target_tunnel": target,
    }
    sync_stop_payload(value, reason)
    return value


def evidence() -> dict[str, dict[str, object]]:
    bootstrap = {
        "schema_version": 4,
        "scenario": "notification_stop_process_death",
        "recorded_unix_ms": 1000,
        "recorded_elapsed_ms": 100,
        "process": process(100, 1000, "app.netpilot.android"),
        "profile_id": "profile-1",
        "host": host(10, 1),
        "tunnel": bootstrap_tunnel(),
    }
    seed = {
        "schema_version": 4,
        "scenario": "notification_stop_process_death",
        "scenario_token": TOKEN,
        "armed_unix_ms": 1200,
        "armed_elapsed_ms": 200,
        "process": process(101, 2000, "app.netpilot.android"),
        "host": host(10, 1),
        "tunnel": tunnel(),
        "arm_start": arm_start_provenance(),
        "target": TARGET,
        "notification_id": 42044,
        "receipt_hash": "sha256:" + "1" * 64,
        "action_creator_package": "app.netpilot.android",
        "action_is_broadcast": True,
        "action_is_immutable": True,
        "action_found_with_no_create": True,
    }
    seed["tunnel"]["ref_token"] = START_TOKEN
    dispatch = {
        "schema_version": 4,
        "scenario": "notification_stop_process_death",
        "scenario_token": TOKEN,
        "target": TARGET,
        "fixture_process": process(
            102, 3000, "app.netpilot.android:notification_stop_dispatch"
        ),
        "old_process": copy.deepcopy(seed["process"]),
        "resolved_existing_framework_action": True,
        "kill_signal": "SIGKILL",
        "package_force_stopped": False,
        "kill_requested_unix_ms": 1300,
        "kill_requested_elapsed_ms": 300,
        "kill_observed_unix_ms": 1310,
        "kill_observed_elapsed_ms": 310,
        "activity_manager_exit_observed_unix_ms": 1316,
        "activity_manager_exit_observed_elapsed_ms": 316,
        "activity_manager_exit_source": "historical_exit_info",
        "activity_manager_exit_recorded_unix_ms": 1315,
        "activity_manager_exit_reason": 2,
        "activity_manager_exit_status": 9,
        "send_requested_unix_ms": 1320,
        "send_requested_elapsed_ms": 320,
        "send_returned_unix_ms": 1330,
        "send_returned_elapsed_ms": 350,
        "one_shot_consumed": True,
        "one_shot_consumed_elapsed_ms": 360,
    }
    receiver = {
        "schema_version": 4,
        "scenario": "notification_stop_process_death",
        "scenario_token": TOKEN,
        "target": TARGET,
        "process": process(103, 4000, "app.netpilot.android"),
        "process_initialized_unix_ms": 1321,
        "process_initialized_elapsed_ms": 321,
        "receiver_ingress_unix_ms": 1322,
        "receiver_ingress_elapsed_ms": 322,
        "terminal_unix_ms": 1400,
        "terminal_elapsed_ms": 340,
        "terminal": {
            "kind": "Staged",
            "observed_kind": "Staged",
            "logical_id": LOGICAL_ID,
            "service_start_id": 1,
            "service_owner_generation": 1,
        },
        "host": host(11, 2),
        "command": command(),
        "rebind_chain": [],
    }
    reopen = {
        "schema_version": 4,
        "scenario": "notification_stop_process_death",
        "scenario_token": TOKEN,
        "recorded_unix_ms": 1500,
        "recorded_elapsed_ms": 500,
        "process": process(104, 5000, "app.netpilot.android:notification_stop_probe"),
        "receiver_process_confirmed_dead": True,
        "receiver_process": copy.deepcopy(receiver["process"]),
        "receiver_kill_signal": "SIGKILL",
        "receiver_kill_requested_unix_ms": 1450,
        "receiver_kill_requested_elapsed_ms": 450,
        "receiver_kill_observed_unix_ms": 1460,
        "receiver_kill_observed_elapsed_ms": 460,
        "logical_id": LOGICAL_ID,
        "host": host(12, 2),
        "command": command(phase="Settled", state="Committed"),
        "rebind_chain": [],
        "corrupt_tunnel_snapshot_present": False,
        "tunnel_phase": "Stopped",
    }
    return {
        "bootstrap": bootstrap,
        "seed": seed,
        "dispatch": dispatch,
        "receiver": receiver,
        "reopen": reopen,
    }


def add_cold_restore_rebind(
    documents: dict[str, dict[str, object]],
) -> None:
    predecessor = copy.deepcopy(documents["seed"]["tunnel"])
    predecessor.pop("phase")
    predecessor.pop("profile_id")
    logical_id = "m1:1335:2592001335:" + "8" * 32
    successor = {
        "ref_token": restore_token(logical_id),
        "ref_generation": predecessor["ref_generation"] + 1,
        "revision": 1,
        "updated_unix_ms": predecessor["updated_unix_ms"] + 1,
    }
    effect_id = "e1:" + hashlib.sha256(
        f"android-host-effect-v1\0{logical_id}:1".encode()
    ).hexdigest()[:32]
    edge = {
        "command": {
            "logical_id": logical_id,
            "operation": "RestoreNativeRuntime",
            "payload_fingerprint": "sha256:" + "9" * 64,
            "created_unix_ms": 1335,
            "expires_unix_ms": 2592001335,
            "updated_unix_ms": 1336,
            "terminal_unix_ms": 1336,
            "phase": "Settled",
            "state": "Committed",
            "target_tunnel": copy.deepcopy(predecessor),
        },
        "effect": {
            "effect_id": effect_id,
            "ordinal": 1,
            "command_logical_id": logical_id,
            "kind": "StartNativeTunnel",
            "state": "Cancelled",
            "target_tunnel": copy.deepcopy(predecessor),
            "desired_tunnel": copy.deepcopy(successor),
        },
    }
    for name in ("receiver", "reopen"):
        documents[name]["command"]["target_tunnel"] = copy.deepcopy(successor)
        sync_stop_payload(documents[name]["command"])
        documents[name]["rebind_chain"] = [copy.deepcopy(edge)]


class AndroidNotificationStopProcessDeathVerifierTest(unittest.TestCase):
    def test_accepts_exact_five_process_sigkill_pending_intent_and_sqlite_reopen(self) -> None:
        result = self._verify(evidence())

        self.assertEqual(101, result.old_pid)
        self.assertEqual(102, result.dispatcher_pid)
        self.assertEqual(103, result.receiver_pid)
        self.assertEqual(104, result.reopen_pid)
        self.assertEqual(LOGICAL_ID, result.logical_id)
        self.assertEqual("notification_stop", result.convergence_kind)

    def test_accepts_owner_free_stop_already_committed_by_cold_receiver(self) -> None:
        documents = evidence()
        documents["receiver"]["terminal"]["kind"] = "Committed"
        documents["receiver"]["terminal"]["observed_kind"] = "Committed"
        documents["receiver"]["command"] = command(
            phase="Settled",
            state="Committed",
        )

        result = self._verify(documents)

        self.assertEqual(LOGICAL_ID, result.logical_id)

    def test_accepts_exact_ownership_loss_stop_that_won_the_cold_race(self) -> None:
        documents = evidence()
        documents["receiver"]["terminal"]["kind"] = "OwnershipLossStopWonRace"
        documents["receiver"]["terminal"]["observed_kind"] = "NoActiveTunnel"
        documents["receiver"]["command"] = command(
            reason="TUNNEL_STOP_REASON_RECOVERY",
        )
        documents["reopen"]["command"] = command(
            phase="Settled",
            state="Committed",
            reason="TUNNEL_STOP_REASON_RECOVERY",
        )

        result = self._verify(documents)

        self.assertEqual(LOGICAL_ID, result.logical_id)
        self.assertEqual("ownership_loss_stop", result.convergence_kind)

    def test_rejects_generic_no_active_or_wrong_reason_for_ownership_loss(self) -> None:
        generic = evidence()
        generic["receiver"]["terminal"]["kind"] = "NoActiveTunnel"
        generic["receiver"]["terminal"]["observed_kind"] = "NoActiveTunnel"
        with self.assertRaisesRegex(
            NotificationStopProcessDeathVerificationError,
            "proved notification or ownership-loss Stop",
        ):
            self._verify(generic)

        wrong_reason = evidence()
        wrong_reason["receiver"]["terminal"]["kind"] = "OwnershipLossStopWonRace"
        wrong_reason["receiver"]["terminal"]["observed_kind"] = "NoActiveTunnel"
        with self.assertRaisesRegex(
            NotificationStopProcessDeathVerificationError,
            "RECOVERY",
        ):
            self._verify(wrong_reason)

    def test_accepts_pre_api30_running_process_absence_evidence(self) -> None:
        documents = evidence()
        dispatch = documents["dispatch"]
        dispatch["activity_manager_exit_source"] = "running_app_processes"
        dispatch["activity_manager_exit_recorded_unix_ms"] = None
        dispatch["activity_manager_exit_reason"] = None
        dispatch["activity_manager_exit_status"] = None

        result = self._verify(documents)

        self.assertEqual(LOGICAL_ID, result.logical_id)

    def test_rejects_missing_early_or_non_sigkill_activity_manager_exit(self) -> None:
        mutations = (
            ("activity_manager_exit_source", None),
            ("activity_manager_exit_observed_elapsed_ms", 309),
            ("activity_manager_exit_recorded_unix_ms", 1299),
            ("activity_manager_exit_reason", 10),
            ("activity_manager_exit_status", 15),
        )
        for field, value in mutations:
            with self.subTest(field=field):
                documents = evidence()
                documents["dispatch"][field] = value
                with self.assertRaises(NotificationStopProcessDeathVerificationError):
                    self._verify(documents)

    def test_accepts_recovery_successor_then_same_tunnel_revision_refresh(self) -> None:
        documents = evidence()
        for name in ("receiver", "reopen"):
            target = documents[name]["command"]["target_tunnel"]
            target["revision"] = 13
            target["updated_unix_ms"] = 1700
            sync_stop_payload(documents[name]["command"])

        result = self._verify(documents)

        self.assertEqual(TARGET, documents["seed"]["target"])
        self.assertEqual(LOGICAL_ID, result.logical_id)

    def test_accepts_exact_cold_restore_rebind_before_current_cursor_stop(self) -> None:
        documents = evidence()
        add_cold_restore_rebind(documents)

        result = self._verify(documents)

        self.assertEqual(LOGICAL_ID, result.logical_id)

    def test_rejects_cold_rebind_with_non_restore_edge_or_forged_successor(self) -> None:
        for mutation in ("kind", "successor"):
            with self.subTest(mutation=mutation):
                documents = evidence()
                add_cold_restore_rebind(documents)
                edge = documents["receiver"]["rebind_chain"][0]
                if mutation == "kind":
                    edge["effect"]["kind"] = "ReloadNativeTunnel"
                else:
                    edge["effect"]["desired_tunnel"]["ref_token"] = "f" * 64
                with self.assertRaises(NotificationStopProcessDeathVerificationError):
                    self._verify(documents)

    def test_accepts_start_success_after_a_later_exact_claim_attempt(self) -> None:
        documents = evidence()
        arm_start = documents["seed"]["arm_start"]
        effect = arm_start["effect"]
        proof = effect["last_proof"]
        effect["attempt"] = 2
        proof["proof_id"] = "p1:" + hashlib.sha256(
            f"android-host-effect-proof-v1\0{effect['effect_id']}:2:succeeded".encode()
        ).hexdigest()[:32]
        proof["claim_fingerprint"] = claim_fingerprint(
            effect["effect_id"],
            2,
            2,
            arm_start["predecessor_cursor"],
            arm_start["successor_cursor"],
            effect["desired_artifact"],
            effect["lease_owner"],
            effect["lease_until_unix_ms"],
            "start_native_tunnel",
        )

        result = self._verify(documents)

        self.assertEqual(LOGICAL_ID, result.logical_id)

    def test_rejects_non_start_or_broken_arm_start_provenance(self) -> None:
        for path, value, message in (
            (("command", "operation"), "ReconcileCoreRuntimeSnapshot", "StartTunnel"),
            (("command", "operation"), "StopTunnel", "StartTunnel"),
            (("command", "target_tunnel", "ref_token"), "1" * 64, "successor"),
            (("effect", "desired_tunnel", "ref_generation"), 10, "successor"),
            (("effect", "state"), "Claimed", "Succeeded"),
            (("preparation_effect", "kind"), "PrepareTunnelPreferencesArtifact", "PrepareStartArtifact"),
            (("stable_owner", "phase"), "Applying", "Stable"),
        ):
            with self.subTest(path=path):
                documents = evidence()
                target = documents["seed"]["arm_start"]
                for field in path[:-1]:
                    target = target[field]
                target[path[-1]] = value
                with self.assertRaisesRegex(
                    NotificationStopProcessDeathVerificationError,
                    message,
                ):
                    self._verify(documents)

    def test_rejects_start_token_payload_or_proof_field_drift(self) -> None:
        mutations = (
            (("successor_cursor", "ref_token"), "2" * 64, "derived token"),
            (("command", "canonical_payload"), '{"start":"changed"}', "fingerprint"),
            (("effect", "effect_id"), "e1:" + "4" * 32, "derived identity"),
            (("effect", "last_proof", "proof_id"), "p1:" + "4" * 32, "derived identity"),
            (("effect", "lease_owner"), "native-process:drifted", "claim fingerprint"),
            (("effect", "last_proof", "claim_fingerprint"), "sha256:" + "4" * 64, "claim fingerprint"),
            (("effect", "last_proof", "outcome"), "FailedTerminal", "Succeeded"),
            (("effect", "last_proof", "desired_artifact", "sha256"), "3" * 64, "artifact"),
            (("stable_owner", "artifact", "smart_routing"), True, "artifact"),
        )
        for path, value, message in mutations:
            with self.subTest(path=path):
                documents = evidence()
                target = documents["seed"]["arm_start"]
                for field in path[:-1]:
                    target = target[field]
                target[path[-1]] = value
                with self.assertRaisesRegex(
                    NotificationStopProcessDeathVerificationError,
                    message,
                ):
                    self._verify(documents)

    def test_rejects_non_strict_start_update_time(self) -> None:
        documents = evidence()
        documents["seed"]["tunnel"]["updated_unix_ms"] = documents["bootstrap"]["tunnel"][
            "updated_unix_ms"
        ]
        documents["seed"]["arm_start"]["successor_cursor"]["updated_unix_ms"] = 1100
        documents["seed"]["arm_start"]["effect"]["desired_tunnel"]["updated_unix_ms"] = 1100
        documents["seed"]["arm_start"]["stable_owner"]["tunnel"]["updated_unix_ms"] = 1100
        with self.assertRaisesRegex(
            NotificationStopProcessDeathVerificationError,
            "strictly advance",
        ):
            self._verify(documents)

    def test_rejects_reused_or_non_successor_bootstrap_tunnel_identity(self) -> None:
        reused = evidence()
        reused["seed"]["tunnel"]["ref_token"] = reused["bootstrap"]["tunnel"][
            "ref_token"
        ]
        with self.assertRaisesRegex(
            NotificationStopProcessDeathVerificationError, "pre-start capability"
        ):
            self._verify(reused)

        skipped = evidence()
        skipped["seed"]["tunnel"]["ref_generation"] = 10
        with self.assertRaisesRegex(
            NotificationStopProcessDeathVerificationError, "ref_generation"
        ):
            self._verify(skipped)

        stale_revision = evidence()
        stale_revision["seed"]["tunnel"]["revision"] = 2
        with self.assertRaisesRegex(
            NotificationStopProcessDeathVerificationError, "revision"
        ):
            self._verify(stale_revision)

    def test_rejects_same_process_receiver_and_pre_send_process_initialization(self) -> None:
        same = evidence()
        same["receiver"]["process"] = copy.deepcopy(same["seed"]["process"])
        same["reopen"]["receiver_process"] = copy.deepcopy(same["seed"]["process"])
        with self.assertRaisesRegex(
            NotificationStopProcessDeathVerificationError, "process instances|distinct PIDs"
        ):
            self._verify(same)

        early = evidence()
        early["receiver"]["process_initialized_elapsed_ms"] = 319
        with self.assertRaisesRegex(
            NotificationStopProcessDeathVerificationError, "initialized by"
        ):
            self._verify(early)

    def test_rejects_force_stop_direct_or_recreated_pending_intent_evidence(self) -> None:
        for field, value in (
            ("package_force_stopped", True),
            ("resolved_existing_framework_action", False),
            ("one_shot_consumed", False),
        ):
            with self.subTest(field=field):
                documents = evidence()
                documents["dispatch"][field] = value
                with self.assertRaises(NotificationStopProcessDeathVerificationError):
                    self._verify(documents)

    def test_rejects_non_stop_or_non_durable_terminal_and_target_drift(self) -> None:
        wrong_operation = evidence()
        wrong_operation["receiver"]["command"]["operation"] = "StartTunnel"
        with self.assertRaisesRegex(NotificationStopProcessDeathVerificationError, "StopTunnel"):
            self._verify(wrong_operation)

        non_durable = evidence()
        non_durable["receiver"]["terminal"]["kind"] = "Failed"
        with self.assertRaisesRegex(
            NotificationStopProcessDeathVerificationError,
            "proved notification or ownership-loss Stop",
        ):
            self._verify(non_durable)

        target_drift = evidence()
        target_drift["reopen"]["command"]["target_tunnel"]["ref_generation"] = 10
        with self.assertRaisesRegex(
            NotificationStopProcessDeathVerificationError,
            "generation",
        ):
            self._verify(target_drift)

    def test_rejects_missing_second_death_and_fresh_reopen_proof(self) -> None:
        alive = evidence()
        alive["reopen"]["receiver_process_confirmed_dead"] = False
        with self.assertRaisesRegex(NotificationStopProcessDeathVerificationError, "confirmed_dead"):
            self._verify(alive)

        wrong_signal = evidence()
        wrong_signal["reopen"]["receiver_kill_signal"] = "SIGTERM"
        with self.assertRaisesRegex(NotificationStopProcessDeathVerificationError, "kill_signal"):
            self._verify(wrong_signal)

        reversed_kill = evidence()
        reversed_kill["reopen"]["receiver_kill_observed_elapsed_ms"] = 449
        with self.assertRaisesRegex(NotificationStopProcessDeathVerificationError, "predates"):
            self._verify(reversed_kill)

        lost = evidence()
        lost["reopen"]["logical_id"] = "m1:2001:302001:" + "9" * 32
        with self.assertRaisesRegex(NotificationStopProcessDeathVerificationError, "logical_id"):
            self._verify(lost)

    def test_rejects_reopen_before_stop_command_settles_or_tunnel_stops(self) -> None:
        unsettled = evidence()
        unsettled["reopen"]["command"]["phase"] = "Dispatched"
        with self.assertRaisesRegex(NotificationStopProcessDeathVerificationError, "phase"):
            self._verify(unsettled)

        uncommitted = evidence()
        uncommitted["reopen"]["command"]["state"] = "Running"
        with self.assertRaisesRegex(NotificationStopProcessDeathVerificationError, "state"):
            self._verify(uncommitted)

        active = evidence()
        active["reopen"]["tunnel_phase"] = "Active"
        with self.assertRaisesRegex(NotificationStopProcessDeathVerificationError, "tunnel_phase"):
            self._verify(active)

    def _verify(self, documents: dict[str, dict[str, object]]):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            paths: dict[str, Path] = {}
            for name, document in documents.items():
                path = root / f"{name}.json"
                path.write_text(json.dumps(document), encoding="utf-8")
                paths[name] = path
            return verify(
                paths["bootstrap"],
                paths["seed"],
                paths["dispatch"],
                paths["receiver"],
                paths["reopen"],
            )


if __name__ == "__main__":
    unittest.main()
