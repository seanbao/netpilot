from __future__ import annotations

import copy
import json
import os
import re
import subprocess
import tempfile
import unittest
from pathlib import Path

from scripts.assert_android_native_runtime_process_death import (
    NativeRuntimeProcessDeathVerificationError,
    _require_no_deadline_jobs,
    _require_workmanager_recovery_slots,
    verify_native_runtime_process_death,
)


OLD_EPOCH = "pe1:" + "1" * 64
NEW_EPOCH = "pe1:" + "2" * 64
FINGERPRINT = "sha256:" + "a" * 64
NEW_FINGERPRINT = "sha256:" + "b" * 64
EFFECT_ID = "e1:" + "c" * 32
OLD_WORK_UUID = "11111111-1111-4111-8111-111111111111"
REPLACEMENT_WORK_UUID = "22222222-2222-4222-8222-222222222222"
PERIODIC_WORK_UUID = "33333333-3333-4333-8333-333333333333"
EXACT_SYSTEM_JOB_ID = 5
PERIODIC_SYSTEM_JOB_ID = 0
APP_UID = 10123
RECOVERY_TAG = "netpilot-durable-recovery"
EFFECT_TAG = f"netpilot-durable-recovery-effect:{EFFECT_ID}"
DEADLINE_A_JOB_ID = 1_313_865_985
DEADLINE_B_JOB_ID = 1_313_865_986
DEADLINE_TOKEN = "44444444-4444-4444-8444-444444444444"
DEADLINE_A_COMPONENT = (
    "app.netpilot.android/"
    "app.netpilot.android.AndroidPlatformDurableRecoveryDeadlineJobServiceA"
)
DEADLINE_B_COMPONENT = (
    "app.netpilot.android/"
    "app.netpilot.android.AndroidPlatformDurableRecoveryDeadlineJobServiceB"
)
WORKMANAGER_COMPONENT = (
    "app.netpilot.android/androidx.work.impl.background.systemjob.SystemJobService"
)
WORKMANAGER_WAKE_EVIDENCE_MODE = "workmanager_persistent"
DIRECT_DEADLINE_WAKE_EVIDENCE_MODE = "direct_deadline_isolated"
STICKY_AUTHORITY_WAKE_EVIDENCE_MODE = "sticky_authority_recovery"


def jobscheduler_job_block(snapshot: str, job_id: int) -> str:
    match = re.search(
        rf"(?ms)^  JOB [^\n]*/{job_id}:.*?(?=^  JOB |^Pending queue:|\Z)",
        snapshot,
    )
    if match is None:
        raise AssertionError(f"fixture JobScheduler snapshot has no job {job_id}")
    return match.group(0)


def without_jobscheduler_job(snapshot: str, job_id: int) -> str:
    return snapshot.replace(jobscheduler_job_block(snapshot, job_id), "")


def shell_function(source: str, name: str) -> str:
    return source.split(f"{name}() {{", 1)[1].split("\n}\n", 1)[0]


def shell_embedded_python(source: str, name: str) -> str:
    function_start = source.index(f"{name}() {{")
    heredoc_start = source.index("<<'PY'\n", function_start) + len("<<'PY'\n")
    heredoc_end = source.index("\nPY\n", heredoc_start)
    return source[heredoc_start:heredoc_end]


def owner(smart: bool) -> dict[str, object]:
    return {
        "session_token": "d" * 64,
        "session_generation": 1,
        "session_revision": 2,
        "artifact_sha256": "e" * 64,
        "artifact_size_bytes": 128,
        "smart_routing": smart,
    }


def receipt(epoch: str, attempt: int, revision: int, recovery: str | None) -> dict[str, object]:
    return {
        "key": {
            "effect_id": EFFECT_ID,
            "attempt": attempt,
            "claim_fingerprint": FINGERPRINT if attempt == 1 else NEW_FINGERPRINT,
            "kind": "reload_native_tunnel",
            "process_epoch": epoch,
            "service_generation": 1,
        },
        "origin": "service_dispatch",
        "phase": "succeeded",
        "resource_revision": revision,
        "recorded_unix_ms": (
            1_700_000_000_101 if attempt == 1 else 1_700_000_000_250
        ),
        "external_witness_id": f"witness-{attempt}",
        "outcome_owner": owner(False),
        "recovery_authorization_fingerprint": recovery,
    }


def fixture() -> tuple[dict[str, object], dict[str, object], dict[str, object]]:
    old = receipt(OLD_EPOCH, 1, 10, None)
    new = receipt(NEW_EPOCH, 2, 20, "sha256:" + "f" * 64)
    seed = {
        "schema_version": 1,
        "scenario": "native_runtime_process_death",
        "wake_evidence_mode": WORKMANAGER_WAKE_EVIDENCE_MODE,
        "seed_pid": 77,
        "profile_id": "profile-native-death",
    }
    freeze = {
        "schema_version": 1,
        "ok": True,
        "scenario": "native_runtime_process_death",
        "wake_evidence_mode": WORKMANAGER_WAKE_EVIDENCE_MODE,
        "freeze_phase": "frozen",
        "frozen_unix_ms": 1_700_000_000_110,
        "old_pid": 101,
        "old_process_epoch": OLD_EPOCH,
        "reload_logical_id": "m1:1:2:" + "a" * 32,
        "old_host_effect_state": "claimed",
        "old_attempt": 1,
        "old_lease_owner": "android-durable-host:" + OLD_EPOCH,
        "old_lease_until_unix_ms": 1_700_000_060_000,
        "old_resource_revision": 10,
        "old_runtime_lifecycle": "foreground_ready",
        "old_runtime_stable": True,
        "old_observed_owner": owner(False),
        "old_receipt": old,
        "old_commit_fence_fingerprint": "sha256:" + "9" * 64,
        "workmanager": {
            "effect_id": EFFECT_ID,
            "exact_unique_work_name": f"netpilot-durable-recovery-effect-v1:{EFFECT_ID}",
            "exact_effect_work_infos": [
                {
                    "uuid": OLD_WORK_UUID,
                    "state": "running",
                    "run_attempt_count": 1,
                    "tags": [
                        "app.netpilot.android.AndroidPlatformDurableRecoveryWakeWorker",
                        RECOVERY_TAG,
                        EFFECT_TAG,
                    ],
                    "periodic": False,
                    "generation": 0,
                    "next_schedule_time_millis": 1_700_000_000_000,
                }
            ],
            "periodic_unique_work_name": "netpilot-durable-recovery-safety-net-v1",
            "periodic_safety_net_work_infos": [
                {
                    "uuid": PERIODIC_WORK_UUID,
                    "state": "enqueued",
                    "run_attempt_count": 0,
                    "tags": [
                        "app.netpilot.android.AndroidPlatformDurableRecoveryWakeWorker",
                        RECOVERY_TAG,
                        "netpilot-durable-recovery-safety-net",
                    ],
                    "periodic": True,
                    "generation": 0,
                    "next_schedule_time_millis": 1_700_000_900_000,
                    "repeat_interval_millis": 900_000,
                    "flex_interval_millis": 300_000,
                }
            ],
            "required_system_jobs": {
                "namespace": "androidx.work.systemjobscheduler",
                "exact": {
                    "work_uuid": OLD_WORK_UUID,
                    "generation": 0,
                    "job_id": EXACT_SYSTEM_JOB_ID,
                },
                "periodic": {
                    "work_uuid": PERIODIC_WORK_UUID,
                    "generation": 0,
                    "job_id": PERIODIC_SYSTEM_JOB_ID,
                },
            },
        },
    }
    checks = {
        "new_pid": True,
        "new_process_epoch": True,
        "runtime_epoch": True,
        "receipt_epoch": True,
        "receipt_key_rotated": True,
        "attempt_advanced": True,
        "lease_owner": True,
        "foreground_ready": True,
        "runtime_stable": True,
        "service_generation": True,
        "observed_owner": True,
        "terminal_receipt": True,
        "receipt_owner": True,
        "verified_recovery": True,
        "host_proof": True,
        "commit_fence": True,
        "revision_monotonic": True,
        "old_receipt_retained": True,
        "replacement_worker_invoked_in_new_pid": True,
        "service_running": True,
    }
    probe = {
        "schema_version": 1,
        "ok": True,
        "scenario": "native_runtime_process_death",
        "wake_evidence_mode": WORKMANAGER_WAKE_EVIDENCE_MODE,
        "profile_id": "profile-native-death",
        "old_pid": 101,
        "new_pid": 202,
        "probe_used_preexisting_composition": True,
        "probe_published_unix_ms": 1_700_000_000_400,
        "old_process_epoch": OLD_EPOCH,
        "new_process_epoch": NEW_EPOCH,
        "old_receipt": old,
        "new_receipt": new,
        "runtime": {
            "process_epoch": NEW_EPOCH,
            "process_started_unix_ms": 1_700_000_000_170,
            "service_generation": 1,
            "lifecycle": "foreground_ready",
            "resource_revision": 20,
            "stable": True,
            "observed_owner": owner(False),
            "updated_unix_ms": 1_700_000_000_250,
        },
        "host_effect": {
            "effect_id": EFFECT_ID,
            "kind": "reload_native_tunnel",
            "state": "succeeded",
            "attempt": 2,
            "lease_owner": "android-durable-host:" + NEW_EPOCH,
            "lease_until_unix_ms": 1_700_000_130_000,
            "last_proof_outcome": "succeeded",
            "last_proof_native_runtime_fence_fingerprint": "sha256:" + "8" * 64,
        },
        "commit_fence_fingerprint": "sha256:" + "8" * 64,
        "persistent_wake_kind": WORKMANAGER_WAKE_EVIDENCE_MODE,
        "persistent_wake_work_uuid": REPLACEMENT_WORK_UUID,
        "durable_recovery_worker_invocations": [
            {
                "recorded_unix_ms": 1_700_000_000_145,
                "pid": 202,
                "work_uuid": OLD_WORK_UUID,
                "run_attempt_count": 2,
                "tags": [RECOVERY_TAG, EFFECT_TAG],
                "target": {
                    "scope": "exact_effect",
                    "effect_id": EFFECT_ID,
                    "next_attempt": 1,
                    "lease_until_unix_ms": 1_700_000_060_000,
                },
            },
            {
                "recorded_unix_ms": 1_700_000_000_220,
                "pid": 202,
                "work_uuid": REPLACEMENT_WORK_UUID,
                "run_attempt_count": 0,
                "tags": [RECOVERY_TAG, EFFECT_TAG],
                "target": {
                    "scope": "exact_effect",
                    "effect_id": EFFECT_ID,
                    "next_attempt": 2,
                    "lease_until_unix_ms": 1_700_000_120_000,
                },
            },
        ],
        "durable_recovery_deadline_invocations": [
            {
                "recorded_unix_ms": 1_700_000_000_140,
                "pid": 202,
                "job_id": DEADLINE_A_JOB_ID,
                "slot": "a",
                "token": DEADLINE_TOKEN,
                "ordinal": 1,
                "rearm_confirmed": True,
            }
        ],
        "checks": checks,
        "status": {
            "status": "running",
            "service_active": True,
            "tun_active": True,
            "command_server_active": True,
        },
    }
    return seed, freeze, probe


class NativeRuntimeProcessDeathVerifierTest(unittest.TestCase):
    def verify(
        self,
        mutate=None,
        mutate_observation=None,
        mutate_jobscheduler=None,
        activity_log: str = "ActivityTaskManager: quiet",
        process_start_log: str | None = None,
        require_deadline_watchdog: bool = False,
        sticky_authority_recovery: bool = False,
        omit_isolation_inputs: bool = False,
    ):
        seed, freeze, probe = fixture()

        def configure_isolated_freeze(
            *,
            quiesce_workmanager: bool,
            preserve_workmanager_pair: bool = False,
            quiesce_deadline_watchdog: bool,
        ) -> None:
            freeze.update(
                {
                    "quiesce_ready_unix_ms": 1_700_000_000_105,
                    "quiesce_ready_elapsed_realtime_ms": 1_000,
                    "quiesce_action_requested_unix_ms": 1_700_000_000_107,
                    "quiesce_action_requested_elapsed_realtime_ms": 1_002,
                    "quiesced_unix_ms": 1_700_000_000_110,
                    "quiesced_elapsed_realtime_ms": 1_005,
                    "freeze_action_requested_unix_ms": 1_700_000_000_114,
                    "freeze_action_requested_elapsed_realtime_ms": 1_010,
                    "frozen_unix_ms": 1_700_000_000_115,
                    "frozen_elapsed_realtime_ms": 1_011,
                }
            )
            if quiesce_workmanager:
                freeze["workmanager"].pop("required_system_jobs", None)
                exact = copy.deepcopy(
                    freeze["workmanager"]["exact_effect_work_infos"][0]
                )
                periodic = copy.deepcopy(
                    freeze["workmanager"]["periodic_safety_net_work_infos"][0]
                )
                cancelled_exact = copy.deepcopy(exact)
                cancelled_exact["state"] = "cancelled"
                cancelled_periodic = copy.deepcopy(periodic)
                cancelled_periodic["state"] = "cancelled"
                freeze["workmanager_quiesce"] = {
                    "exact_uuid": OLD_WORK_UUID,
                    "periodic_uuid": PERIODIC_WORK_UUID,
                    "cancel_started_elapsed_realtime_ms": 1_003,
                    "cancel_completed_elapsed_realtime_ms": 1_004,
                    "before_tagged_work_infos": [exact, periodic],
                    "after_tagged_work_infos": [cancelled_exact, cancelled_periodic],
                }
            if preserve_workmanager_pair:
                exact = copy.deepcopy(
                    freeze["workmanager"]["exact_effect_work_infos"][0]
                )
                periodic = copy.deepcopy(
                    freeze["workmanager"]["periodic_safety_net_work_infos"][0]
                )
                freeze["workmanager_competing_quiesce"] = {
                    "exact_uuid": OLD_WORK_UUID,
                    "periodic_uuid": PERIODIC_WORK_UUID,
                    "cancel_started_elapsed_realtime_ms": 1_003,
                    "cancel_completed_elapsed_realtime_ms": 1_004,
                    "cancelled_competing_uuids": [],
                    "before_tagged_work_infos": [exact, periodic],
                    "after_tagged_work_infos": [exact, periodic],
                }
            if quiesce_deadline_watchdog:
                freeze["deadline_watchdog_quiesce"] = {
                    "before_pending_job_ids": [
                        DEADLINE_A_JOB_ID,
                        DEADLINE_B_JOB_ID,
                    ],
                    "cancelled_job_ids": [
                        DEADLINE_A_JOB_ID,
                        DEADLINE_B_JOB_ID,
                    ],
                    "after_pending_job_ids": [],
                    "cancel_started_elapsed_realtime_ms": 1_004,
                    "cancel_completed_elapsed_realtime_ms": 1_005,
                }

        if require_deadline_watchdog:
            for evidence in (seed, freeze, probe):
                evidence["wake_evidence_mode"] = DIRECT_DEADLINE_WAKE_EVIDENCE_MODE
            configure_isolated_freeze(
                quiesce_workmanager=True,
                quiesce_deadline_watchdog=False,
            )
            freeze["persistent_restart_suppression"] = {
                "schema_version": 1,
                "scenario": "native_runtime_process_death",
                "wake_evidence_mode": DIRECT_DEADLINE_WAKE_EVIDENCE_MODE,
                "suppressed_callback_count": 2,
                "production_mode": "sticky",
                "selected_mode": "not_sticky",
                "pid": 101,
                "recorded_unix_ms": 1_700_000_000_109,
                "recorded_elapsed_realtime_ms": 1_004,
            }
            probe["checks"].pop("frozen_persistent_worker_invoked_in_new_pid", None)
            probe["checks"].pop("replacement_worker_invoked_in_new_pid")
            probe["checks"].update(
                {
                    "direct_deadline_invoked_in_new_pid": True,
                    "terminal_before_any_new_pid_worker_invocation": True,
                }
            )
            probe["persistent_wake_kind"] = "direct_deadline"
            probe["persistent_wake_work_uuid"] = None
            probe["durable_recovery_worker_invocations"] = []
        elif sticky_authority_recovery:
            for evidence in (seed, freeze, probe):
                evidence["wake_evidence_mode"] = STICKY_AUTHORITY_WAKE_EVIDENCE_MODE
            configure_isolated_freeze(
                quiesce_workmanager=True,
                quiesce_deadline_watchdog=True,
            )
            probe["checks"].pop("frozen_persistent_worker_invoked_in_new_pid", None)
            probe["checks"].pop("replacement_worker_invoked_in_new_pid")
            probe["checks"].update(
                {
                    "verified_sticky_recovery_in_new_pid": True,
                    "sticky_recovery_preceded_terminal_receipt": True,
                }
            )
            callback = {
                "ordinal": 1,
                "pid": 202,
                "start_id": 4,
                "framework_flags": 0,
                "redelivered": False,
                "retry": False,
                "kind": "sticky_recovery",
                "recorded_unix_ms": 1_700_000_000_140,
                "recorded_elapsed_realtime_ms": 1_400,
            }
            probe["verified_service_start_callbacks"] = [callback]
            probe["sticky_recovery"] = copy.deepcopy(callback)
            probe["persistent_wake_kind"] = STICKY_AUTHORITY_WAKE_EVIDENCE_MODE
            probe["persistent_wake_work_uuid"] = None
        else:
            configure_isolated_freeze(
                quiesce_workmanager=False,
                preserve_workmanager_pair=True,
                quiesce_deadline_watchdog=True,
            )
            freeze["persistent_restart_suppression"] = {
                "schema_version": 1,
                "scenario": "native_runtime_process_death",
                "wake_evidence_mode": WORKMANAGER_WAKE_EVIDENCE_MODE,
                "suppressed_callback_count": 2,
                "production_mode": "sticky",
                "selected_mode": "not_sticky",
                "pid": 101,
                "recorded_unix_ms": 1_700_000_000_109,
                "recorded_elapsed_realtime_ms": 1_004,
            }
        process_observation = {
            "schema_version": 1,
            "wake_source": (
                "direct_deadline_jobscheduler"
                if require_deadline_watchdog
                else "os_persistent_recovery"
            ),
            "wake_evidence_mode": (
                DIRECT_DEADLINE_WAKE_EVIDENCE_MODE
                if require_deadline_watchdog
                else WORKMANAGER_WAKE_EVIDENCE_MODE
            ),
            "app_uid": APP_UID,
            "old_pid": 101,
            "new_pid": 202,
            "kill_requested_unix_ms": 1_700_000_000_120,
            "old_pid_exit_observed_unix_ms": 1_700_000_000_130,
            "new_pid_observed_unix_ms": 1_700_000_000_200,
            "first_probe_broadcast_unix_ms": 1_700_000_000_300,
            "probe_broadcast_count": 1,
            "debug_recover_broadcast_count": 0,
            "workmanager_quiesce_broadcast_unix_ms": 1_700_000_000_106,
            "workmanager_quiescence_confirmed_unix_ms": 1_700_000_000_111,
            "freeze_broadcast_unix_ms": 1_700_000_000_112,
        }
        if require_deadline_watchdog:
            process_observation.update(
                {
                    "deadline_invocation_recorded_unix_ms": 1_700_000_000_140,
                    "deadline_attribution_observed_unix_ms": 1_700_000_000_210,
                }
            )
        elif sticky_authority_recovery:
            process_observation.update(
                {
                    "wake_source": "android_start_sticky",
                    "wake_evidence_mode": STICKY_AUTHORITY_WAKE_EVIDENCE_MODE,
                    "sticky_recovery_recorded_unix_ms": 1_700_000_000_140,
                    "sticky_recovery_attribution_observed_unix_ms": 1_700_000_000_210,
                    "sticky_recovery_start_id": 4,
                    "sticky_recovery_framework_flags": 0,
                    "sticky_recovery_kind": "sticky_recovery",
                }
            )
        else:
            process_observation[
                "workmanager_system_job_attribution_observed_unix_ms"
            ] = 1_700_000_000_230
            process_observation["worker_attribution_observed_unix_ms"] = 1_700_000_000_250
        if mutate is not None:
            mutate(seed, freeze, probe)
        if mutate_observation is not None:
            mutate_observation(process_observation)
        def job_block(
            job_id: int,
            component: str,
            *,
            namespace: str | None = None,
            marker: str = "",
        ) -> str:
            identity = f"{namespace}:u0a123" if namespace is not None else "#u0a123"
            decorated = f"@{namespace}@{component}" if namespace is not None else component
            return (
                f"  JOB {identity}/{job_id}: abc1234 {decorated}\n"
                "    Source: uid=u0a123 user=0 pkg=app.netpilot.android\n"
                "    JobInfo:\n"
                f"      Service: {component}\n"
                f"      {marker}\n"
            )

        workmanager_namespace = "androidx.work.systemjobscheduler"
        workmanager_jobs = (
            job_block(
                PERIODIC_SYSTEM_JOB_ID,
                WORKMANAGER_COMPONENT,
                namespace=workmanager_namespace,
                marker="Extras: mParcelledData.dataSize=248",
            )
            + job_block(
                EXACT_SYSTEM_JOB_ID,
                WORKMANAGER_COMPONENT,
                namespace=workmanager_namespace,
                marker="Extras: mParcelledData.dataSize=248",
            )
        )
        direct_jobs = (
            job_block(DEADLINE_A_JOB_ID, DEADLINE_A_COMPONENT)
            + job_block(DEADLINE_B_JOB_ID, DEADLINE_B_COMPONENT)
        )
        jobscheduler = {
            "before": (
                f"netpilot_app_uid={APP_UID}\n"
                + workmanager_jobs
                + direct_jobs
            ),
            "quiesced": (
                f"netpilot_app_uid={APP_UID}\n"
                + direct_jobs
                + "Pending queue:\n"
                + "  None\n\n"
                + "Active jobs:\n"
                + "  None\n\n"
                + "Idle contexts (0):\n"
            ),
            "after": (
                f"netpilot_app_uid={APP_UID}\n"
                + job_block(
                    8,
                    WORKMANAGER_COMPONENT,
                    namespace=workmanager_namespace,
                    marker=f"EXTRA_WORK_SPEC_ID={REPLACEMENT_WORK_UUID}",
                )
                + direct_jobs
            ),
        }
        jobscheduler["deadline_preserved"] = jobscheduler["quiesced"]
        jobscheduler["workmanager_preserved"] = (
            f"netpilot_app_uid={APP_UID}\n"
            + workmanager_jobs
            + "Pending queue:\n"
            + "  None\n\n"
            + "Active jobs:\n"
            + "  None\n\n"
            + "Idle contexts (0):\n"
        )
        service_isolated = (
            f"netpilot_app_uid={APP_UID}\n"
            + "Pending queue:\n"
            + "  None\n\n"
            + "Active jobs:\n"
            + "  None\n\n"
            + "Idle contexts (0):\n"
        )
        isolated_snapshot = (
            service_isolated
            if sticky_authority_recovery
            else (
                jobscheduler["quiesced"]
                if require_deadline_watchdog
                else jobscheduler["workmanager_preserved"]
            )
        )
        jobscheduler["responsive1"] = isolated_snapshot
        jobscheduler["responsive2"] = isolated_snapshot
        jobscheduler["frozen"] = isolated_snapshot
        if mutate_jobscheduler is not None:
            mutate_jobscheduler(jobscheduler)
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            paths = []
            for name, value in (
                ("seed", seed),
                ("freeze", freeze),
                ("probe", probe),
                ("process-observation", process_observation),
            ):
                path = root / f"{name}.json"
                path.write_text(json.dumps(value), encoding="utf-8")
                paths.append(path)
            activity = root / "activity.log"
            activity.write_text(activity_log, encoding="utf-8")
            jobs_before = root / "jobscheduler-before.txt"
            jobs_before.write_text(jobscheduler["before"], encoding="utf-8")
            jobs_after = root / "jobscheduler-after.txt"
            jobs_after.write_text(jobscheduler["after"], encoding="utf-8")
            jobs_responsive_1 = root / "jobscheduler-after-quiesce-responsive-1.txt"
            jobs_responsive_1.write_text(jobscheduler["responsive1"], encoding="utf-8")
            jobs_responsive_2 = root / "jobscheduler-after-quiesce-responsive-2.txt"
            jobs_responsive_2.write_text(jobscheduler["responsive2"], encoding="utf-8")
            jobs_frozen = root / "jobscheduler-after-freeze.txt"
            jobs_frozen.write_text(jobscheduler["frozen"], encoding="utf-8")
            process_start = root / "process-start.log"
            if sticky_authority_recovery:
                process_start_component = "app.netpilot.android/.NetpilotVpnService"
                process_start_suffix = ""
            elif require_deadline_watchdog:
                process_start_component = DEADLINE_A_COMPONENT
                process_start_suffix = ""
            else:
                process_start_component = WORKMANAGER_COMPONENT
                process_start_suffix = (
                    "07-14 10:00:00.010 202 202 D WM-SystemJobService: "
                    "onStartJob for WorkGenerationalId("
                    f"workSpecId={OLD_WORK_UUID}, generation=0)\n"
                )
            process_start.write_text(
                process_start_log
                or (
                    "07-14 10:00:00.000 I ActivityManager: Start proc "
                    "202:app.netpilot.android/u0a123 for service {"
                    + process_start_component
                    + "}\n"
                    + process_start_suffix
                ),
                encoding="utf-8",
            )
            return verify_native_runtime_process_death(
                seed_path=paths[0],
                freeze_path=paths[1],
                probe_path=paths[2],
                process_observation_path=paths[3],
                activity_log_path=activity,
                jobscheduler_before_kill_path=jobs_before,
                jobscheduler_after_new_pid_path=jobs_after,
                old_pid=101,
                new_pid=202,
                require_deadline_watchdog=require_deadline_watchdog,
                require_workmanager_fallback=(
                    not require_deadline_watchdog and not sticky_authority_recovery
                ),
                jobscheduler_after_quiesce_responsive_1_path=(
                    jobs_responsive_1
                    if not omit_isolation_inputs
                    else None
                ),
                jobscheduler_after_quiesce_responsive_2_path=(
                    jobs_responsive_2
                    if not omit_isolation_inputs
                    else None
                ),
                jobscheduler_after_freeze_path=(
                    jobs_frozen
                    if not omit_isolation_inputs
                    else None
                ),
                process_start_log_path=(
                    process_start
                    if not omit_isolation_inputs
                    else None
                ),
            )

    def test_accepts_exact_cross_pid_epoch_receipt_and_host_fence(self) -> None:
        result = self.verify()
        self.assertEqual(OLD_EPOCH, result.old_epoch)
        self.assertEqual(NEW_EPOCH, result.new_epoch)
        self.assertEqual(10, result.old_revision)
        self.assertEqual(20, result.new_revision)
        self.assertEqual(1_700_000_000_200, result.new_pid_observed_unix_ms)
        self.assertEqual(
            1_700_000_000_170,
            result.composition_epoch_initialized_unix_ms,
        )
        self.assertEqual(
            1_700_000_000_230,
            result.persistent_wake_invoked_unix_ms,
        )
        self.assertEqual(
            1_700_000_000_220,
            result.replacement_invoked_unix_ms,
        )
        self.assertEqual(
            1_700_000_000_250,
            result.new_receipt_recorded_unix_ms,
        )
        self.assertEqual(1_700_000_000_400, result.probe_published_unix_ms)
        self.assertEqual(1_700_000_060_000, result.old_lease_until_unix_ms)
        self.assertLess(
            result.composition_epoch_initialized_unix_ms,
            result.new_pid_observed_unix_ms,
        )
        self.assertEqual(OLD_WORK_UUID, result.old_exact_work_uuid)
        self.assertEqual("system_job_service", result.persistent_wake_kind)
        self.assertEqual(OLD_WORK_UUID, result.persistent_wake_work_uuid)
        self.assertEqual(REPLACEMENT_WORK_UUID, result.replacement_work_uuid)
        self.assertTrue(result.jobscheduler_exact_uuid_linked)
        self.assertFalse(result.deadline_watchdog_required)
        self.assertIsNone(result.deadline_job_id)
        self.assertEqual(0, result.workmanager_suppressed_job_count)
        self.assertEqual(2, result.deadline_watchdog_suppressed_job_count)

    def test_accepts_verified_android_start_sticky_as_default_attribution(self) -> None:
        result = self.verify(sticky_authority_recovery=True)

        self.assertEqual(STICKY_AUTHORITY_WAKE_EVIDENCE_MODE, result.wake_evidence_mode)
        self.assertEqual(STICKY_AUTHORITY_WAKE_EVIDENCE_MODE, result.persistent_wake_kind)
        self.assertEqual(1_700_000_000_140, result.persistent_wake_invoked_unix_ms)
        self.assertEqual(4, result.sticky_recovery_start_id)
        self.assertEqual("sticky_recovery", result.sticky_recovery_kind)
        self.assertIsNone(result.persistent_wake_work_uuid)
        self.assertIsNone(result.replacement_invoked_unix_ms)
        self.assertEqual(2, result.workmanager_suppressed_job_count)
        self.assertEqual(2, result.deadline_watchdog_suppressed_job_count)

    def test_rejects_start_sticky_when_workmanager_created_the_new_pid(self) -> None:
        process_start = (
            "07-14 10:00:00.000 I ActivityManager: Start proc "
            "202:app.netpilot.android/u0a123 for service "
            "{app.netpilot.android/androidx.work.impl.background.systemjob.SystemJobService}\n"
        )

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "Worker/direct-deadline JobService",
        ):
            self.verify(
                sticky_authority_recovery=True,
                process_start_log=process_start,
            )

    def test_rejects_worker_invocation_before_sticky_recovery(self) -> None:
        def mutate(_seed, _freeze, probe):
            probe["durable_recovery_worker_invocations"][0]["recorded_unix_ms"] = (
                1_700_000_000_130
            )

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "invocation preceded START_STICKY recovery",
        ):
            self.verify(sticky_authority_recovery=True, mutate=mutate)

    def test_start_sticky_requires_zero_framework_flags(self) -> None:
        def mutate(_seed, _freeze, probe):
            selected = probe["sticky_recovery"]
            selected["framework_flags"] = 1
            selected["redelivered"] = True
            probe["verified_service_start_callbacks"][0] = copy.deepcopy(selected)

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "framework flags",
        ):
            self.verify(sticky_authority_recovery=True, mutate=mutate)

    def test_start_sticky_rejects_retry_callback(self) -> None:
        def mutate(_seed, _freeze, probe):
            selected = probe["sticky_recovery"]
            selected["framework_flags"] = 2
            selected["retry"] = True
            probe["verified_service_start_callbacks"][0] = copy.deepcopy(selected)

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "framework flags",
        ):
            self.verify(sticky_authority_recovery=True, mutate=mutate)

    def test_start_sticky_requires_exact_verified_callback_kind(self) -> None:
        def mutate(_seed, _freeze, probe):
            selected = probe["sticky_recovery"]
            selected["kind"] = "durable_recovery"
            probe["verified_service_start_callbacks"][0] = copy.deepcopy(selected)

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "recovery kind",
        ):
            self.verify(sticky_authority_recovery=True, mutate=mutate)

    def test_start_sticky_requires_exact_probe_selection(self) -> None:
        def mutate(_seed, _freeze, probe):
            probe["persistent_wake_kind"] = "absent"

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "probe persistent wake kind",
        ):
            self.verify(sticky_authority_recovery=True, mutate=mutate)

    def test_start_sticky_quiescence_cancels_additional_tagged_work(
        self,
    ) -> None:
        def mutate(_seed, freeze, _probe):
            quiesce = freeze["workmanager_quiesce"]
            additional = copy.deepcopy(quiesce["before_tagged_work_infos"][0])
            additional["uuid"] = REPLACEMENT_WORK_UUID
            additional["state"] = "enqueued"
            cancelled = copy.deepcopy(additional)
            cancelled["state"] = "cancelled"
            quiesce["before_tagged_work_infos"].append(additional)
            quiesce["after_tagged_work_infos"].append(cancelled)

        result = self.verify(sticky_authority_recovery=True, mutate=mutate)

        self.assertEqual(3, result.workmanager_suppressed_job_count)
        self.assertEqual(2, result.deadline_watchdog_suppressed_job_count)

    def test_start_sticky_requires_all_isolation_inputs(self) -> None:
        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "sticky_authority_recovery two-phase isolation verification is missing inputs",
        ):
            self.verify(
                sticky_authority_recovery=True,
                omit_isolation_inputs=True,
            )

    def test_start_sticky_rejects_workmanager_slot_during_quiescence(
        self,
    ) -> None:
        def mutate(jobscheduler):
            jobscheduler["responsive1"] = jobscheduler["before"]

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "still contains app SystemJobService jobs",
        ):
            self.verify(
                sticky_authority_recovery=True,
                mutate_jobscheduler=mutate,
            )

    def test_start_sticky_rejects_residual_direct_baton_after_freeze(
        self,
    ) -> None:
        def mutate(jobscheduler):
            jobscheduler["frozen"] = jobscheduler["deadline_preserved"]

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "still contains top-level deadline watchdog jobs",
        ):
            self.verify(
                sticky_authority_recovery=True,
                mutate_jobscheduler=mutate,
            )

    def test_start_sticky_rejects_reversed_isolation_timeline(self) -> None:
        def mutate(observation):
            observation["freeze_broadcast_unix_ms"] = 1_700_000_000_104

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "quiesce and freeze timeline",
        ):
            self.verify(
                sticky_authority_recovery=True,
                mutate_observation=mutate,
            )

    def test_start_sticky_requires_both_deadline_jobs_cancelled(self) -> None:
        def mutate(_seed, freeze, _probe):
            freeze["deadline_watchdog_quiesce"]["cancelled_job_ids"].pop()

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "deadline watchdog cancelled job IDs",
        ):
            self.verify(
                sticky_authority_recovery=True,
                mutate=mutate,
            )

    def test_accepts_forced_direct_deadline_watchdog_attribution(self) -> None:
        result = self.verify(require_deadline_watchdog=True)

        self.assertTrue(result.deadline_watchdog_required)
        self.assertEqual(1_700_000_000_140, result.deadline_invocation_recorded_unix_ms)
        self.assertEqual(DEADLINE_A_JOB_ID, result.deadline_job_id)
        self.assertEqual("a", result.deadline_slot)
        self.assertEqual(1, result.deadline_ordinal)
        self.assertEqual(2, result.workmanager_suppressed_job_count)
        self.assertEqual(0, result.deadline_watchdog_suppressed_job_count)
        self.assertEqual(DIRECT_DEADLINE_WAKE_EVIDENCE_MODE, result.wake_evidence_mode)
        self.assertEqual("direct_deadline", result.persistent_wake_kind)
        self.assertEqual(1_700_000_000_140, result.persistent_wake_invoked_unix_ms)
        self.assertIsNone(result.persistent_wake_work_uuid)
        self.assertIsNone(result.replacement_invoked_unix_ms)
        self.assertIsNone(result.replacement_work_uuid)
        self.assertIsNone(result.first_new_pid_worker_invoked_unix_ms)

    def test_forced_deadline_mode_requires_exact_old_pid_persistent_restart_suppression(
        self,
    ) -> None:
        mutations = (
            (
                "missing",
                lambda value: value.pop("persistent_restart_suppression"),
                "suppression must be an object",
            ),
            (
                "wrong-pid",
                lambda value: value["persistent_restart_suppression"].update(
                    {"pid": 999}
                ),
                "suppression old pid",
            ),
            (
                "wrong-production-mode",
                lambda value: value["persistent_restart_suppression"].update(
                    {"production_mode": "not_sticky"}
                ),
                "production_mode",
            ),
            (
                "after-freeze",
                lambda value: value["persistent_restart_suppression"].update(
                    {"recorded_unix_ms": value["frozen_unix_ms"] + 1}
                ),
                "recorded after freeze",
            ),
        )
        for label, change, error in mutations:
            with self.subTest(label=label):
                def mutate(_seed, freeze, _probe, change=change):
                    change(freeze)

                with self.assertRaisesRegex(
                    NativeRuntimeProcessDeathVerificationError,
                    error,
                ):
                    self.verify(mutate, require_deadline_watchdog=True)

    def test_sticky_mode_rejects_persistent_restart_suppression_evidence(self) -> None:
        def mutate(_seed, freeze, _probe):
            freeze["persistent_restart_suppression"] = {
                "schema_version": 1,
            }

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "unexpectedly contains",
        ):
            self.verify(
                mutate,
                sticky_authority_recovery=True,
            )

    def test_workmanager_mode_requires_exact_persistent_restart_suppression(
        self,
    ) -> None:
        mutations = (
            (
                "missing",
                lambda value: value.pop("persistent_restart_suppression"),
                "suppression must be an object",
            ),
            (
                "wrong-mode",
                lambda value: value["persistent_restart_suppression"].update(
                    {"wake_evidence_mode": DIRECT_DEADLINE_WAKE_EVIDENCE_MODE}
                ),
                "wake_evidence_mode",
            ),
            (
                "zero-callbacks",
                lambda value: value["persistent_restart_suppression"].update(
                    {"suppressed_callback_count": 0}
                ),
                "positive integer",
            ),
        )
        for label, change, error in mutations:
            with self.subTest(label=label):
                def mutate(_seed, freeze, _probe, change=change):
                    change(freeze)

                with self.assertRaisesRegex(
                    NativeRuntimeProcessDeathVerificationError,
                    error,
                ):
                    self.verify(mutate)

    def test_workmanager_mode_uses_two_phase_deadline_isolation(self) -> None:
        result = self.verify()

        self.assertEqual(0, result.workmanager_suppressed_job_count)
        self.assertEqual(2, result.deadline_watchdog_suppressed_job_count)

    def test_workmanager_mode_requires_all_two_phase_inputs(self) -> None:
        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "workmanager_persistent two-phase isolation verification is missing inputs",
        ):
            self.verify(omit_isolation_inputs=True)

    def test_workmanager_mode_requires_deadline_quiesce_evidence(self) -> None:
        def mutate(_seed, freeze, _probe):
            freeze.pop("deadline_watchdog_quiesce")

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "deadline watchdog quiesce evidence must be an object",
        ):
            self.verify(mutate)

    def test_workmanager_mode_requires_pair_isolation_evidence(self) -> None:
        def mutate(_seed, freeze, _probe):
            freeze.pop("workmanager_competing_quiesce")

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "competing quiesce evidence must be an object",
        ):
            self.verify(mutate)

    def test_workmanager_mode_cancels_only_additional_unfinished_work(self) -> None:
        def mutate(_seed, freeze, _probe):
            isolation = freeze["workmanager_competing_quiesce"]
            additional = copy.deepcopy(isolation["before_tagged_work_infos"][0])
            additional["uuid"] = REPLACEMENT_WORK_UUID
            additional["state"] = "enqueued"
            cancelled = copy.deepcopy(additional)
            cancelled["state"] = "cancelled"
            isolation["cancelled_competing_uuids"] = [REPLACEMENT_WORK_UUID]
            isolation["before_tagged_work_infos"].append(additional)
            isolation["after_tagged_work_infos"].append(cancelled)

        result = self.verify(mutate)

        self.assertEqual(1, result.workmanager_suppressed_job_count)

    def test_workmanager_mode_rejects_unisolated_additional_work(self) -> None:
        def mutate(_seed, freeze, _probe):
            isolation = freeze["workmanager_competing_quiesce"]
            additional = copy.deepcopy(isolation["before_tagged_work_infos"][0])
            additional["uuid"] = REPLACEMENT_WORK_UUID
            additional["state"] = "enqueued"
            isolation["before_tagged_work_infos"].append(additional)
            isolation["after_tagged_work_infos"].append(copy.deepcopy(additional))

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "cancelled competing UUIDs",
        ):
            self.verify(mutate)

    def test_workmanager_mode_preserves_exact_and_periodic_jobs_in_every_snapshot(
        self,
    ) -> None:
        def mutate(jobscheduler):
            jobscheduler["responsive2"] = without_jobscheduler_job(
                jobscheduler["responsive2"],
                5,
            )

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "must preserve exactly two WorkManager recovery jobs",
        ):
            self.verify(mutate_jobscheduler=mutate)

    def test_workmanager_mode_allows_the_preserved_exact_job_to_be_active(self) -> None:
        def mutate(jobscheduler):
            jobscheduler["responsive1"] = jobscheduler["responsive1"].replace(
                "Active jobs:\n  None\n",
                "Active jobs:\n"
                "  Slot #0: "
                f"{WORKMANAGER_COMPONENT} EXTRA_WORK_SPEC_ID={OLD_WORK_UUID}\n",
            )

        result = self.verify(mutate_jobscheduler=mutate)
        self.assertEqual(WORKMANAGER_WAKE_EVIDENCE_MODE, result.wake_evidence_mode)

    def test_workmanager_mode_rejects_residual_direct_deadline_job(self) -> None:
        def mutate(jobscheduler):
            jobscheduler["frozen"] = jobscheduler["before"]

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "still contains top-level deadline watchdog jobs",
        ):
            self.verify(mutate_jobscheduler=mutate)

    def test_workmanager_mode_rejects_reversed_two_phase_timeline(self) -> None:
        def mutate(observation):
            observation["freeze_broadcast_unix_ms"] = 1_700_000_000_104

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "competing-wake quiesce and freeze timeline",
        ):
            self.verify(mutate_observation=mutate)

    def test_forced_deadline_mode_cancels_exact_and_periodic_work(self) -> None:
        result = self.verify(require_deadline_watchdog=True)

        self.assertEqual(2, result.workmanager_suppressed_job_count)

    def test_forced_deadline_mode_requires_all_explicit_evidence_inputs(self) -> None:
        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "direct_deadline_isolated two-phase isolation verification is missing inputs",
        ):
            self.verify(
                require_deadline_watchdog=True,
                omit_isolation_inputs=True,
            )

    def test_forced_deadline_mode_rejects_unexpected_unfinished_tagged_work(self) -> None:
        def mutate(_seed, freeze, _probe):
            replacement = copy.deepcopy(
                freeze["workmanager_quiesce"]["before_tagged_work_infos"][0]
            )
            replacement["uuid"] = REPLACEMENT_WORK_UUID
            replacement["state"] = "enqueued"
            freeze["workmanager_quiesce"]["before_tagged_work_infos"].append(replacement)

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "additional .* WorkInfo is not cancelled",
        ):
            self.verify(mutate, require_deadline_watchdog=True)

    def test_forced_deadline_mode_rejects_periodic_work_not_cancelled(self) -> None:
        def mutate(_seed, freeze, _probe):
            after = freeze["workmanager_quiesce"]["after_tagged_work_infos"]
            next(info for info in after if info["uuid"] == PERIODIC_WORK_UUID)["state"] = "enqueued"

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "periodic WorkInfo is not cancelled",
        ):
            self.verify(mutate, require_deadline_watchdog=True)

    def test_forced_deadline_mode_rejects_quiesce_exact_uuid_drift(self) -> None:
        def mutate(_seed, freeze, _probe):
            freeze["workmanager_quiesce"]["exact_uuid"] = REPLACEMENT_WORK_UUID

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "quiesce exact UUID",
        ):
            self.verify(mutate, require_deadline_watchdog=True)

    def test_forced_deadline_mode_rejects_duplicate_tagged_workinfo_uuid(self) -> None:
        def mutate(_seed, freeze, _probe):
            before = freeze["workmanager_quiesce"]["before_tagged_work_infos"]
            before.append(copy.deepcopy(before[0]))

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "contains duplicate UUIDs",
        ):
            self.verify(mutate, require_deadline_watchdog=True)

    def test_forced_deadline_mode_rejects_cancel_before_quiesce_request(self) -> None:
        def mutate(_seed, freeze, _probe):
            freeze["workmanager_quiesce"]["cancel_started_elapsed_realtime_ms"] = 1_001

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "monotonic cancellation timeline",
        ):
            self.verify(mutate, require_deadline_watchdog=True)

    def test_forced_deadline_mode_rejects_freeze_monotonic_time_before_quiesced(self) -> None:
        def mutate(_seed, freeze, _probe):
            freeze["freeze_action_requested_elapsed_realtime_ms"] = 1_004

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "application handshake monotonic timeline",
        ):
            self.verify(mutate, require_deadline_watchdog=True)

    def test_forced_deadline_mode_rejects_missing_recovery_tag_in_quiesce_evidence(self) -> None:
        def mutate(_seed, freeze, _probe):
            before = freeze["workmanager_quiesce"]["before_tagged_work_infos"]
            before[0]["tags"].remove(RECOVERY_TAG)

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "missing the recovery tag",
        ):
            self.verify(mutate, require_deadline_watchdog=True)

    def test_forced_deadline_mode_rejects_unknown_workinfo_state(self) -> None:
        def mutate(_seed, freeze, _probe):
            before = freeze["workmanager_quiesce"]["before_tagged_work_infos"]
            before[0]["state"] = "pausing"

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "state is invalid",
        ):
            self.verify(mutate, require_deadline_watchdog=True)

    def test_forced_deadline_mode_rejects_residual_system_job_service(self) -> None:
        def mutate(jobscheduler):
            jobscheduler["responsive2"] = jobscheduler["before"]

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "still contains app SystemJobService jobs",
        ):
            self.verify(
                require_deadline_watchdog=True,
                mutate_jobscheduler=mutate,
            )

    def test_forced_deadline_mode_rejects_real_active_system_job_service_slot(self) -> None:
        def mutate(jobscheduler):
            active = (
                "Active jobs:\n"
                "  Slot #0(ID=1611630): 1f24818 {androidx.work.systemjobscheduler} "
                "#u0a352/4 @androidx.work.systemjobscheduler@app.netpilot.android/"
                "androidx.work.impl.background.systemjob.SystemJobService\n"
                "Idle contexts (0):\n"
            )
            jobscheduler["frozen"] = jobscheduler["frozen"].replace(
                "Active jobs:\n  None\n\nIdle contexts (0):\n",
                active,
            )

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "still contains app SystemJobService jobs in Active jobs",
        ):
            self.verify(
                require_deadline_watchdog=True,
                mutate_jobscheduler=mutate,
            )

    def test_forced_deadline_mode_rejects_pending_system_job_service_slot(self) -> None:
        def mutate(jobscheduler):
            pending = (
                "Pending queue:\n"
                "  1f24818 {androidx.work.systemjobscheduler} #u0a352/4 "
                "@androidx.work.systemjobscheduler@app.netpilot.android/"
                "androidx.work.impl.background.systemjob.SystemJobService\n"
                "Active jobs:\n"
            )
            jobscheduler["responsive1"] = jobscheduler["responsive1"].replace(
                "Pending queue:\n  None\n\nActive jobs:\n",
                pending,
            )

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "still contains app SystemJobService jobs in Pending queue",
        ):
            self.verify(
                require_deadline_watchdog=True,
                mutate_jobscheduler=mutate,
            )

    def test_forced_deadline_mode_accepts_one_alternate_rolling_baton(self) -> None:
        def mutate(jobscheduler):
            jobscheduler["frozen"] = without_jobscheduler_job(
                jobscheduler["frozen"],
                DEADLINE_B_JOB_ID,
            )

        self.verify(
            require_deadline_watchdog=True,
            mutate_jobscheduler=mutate,
        )

    def test_forced_deadline_mode_accepts_b_only_when_b_wakes_the_new_pid(self) -> None:
        def mutate(_seed, _freeze, probe):
            invocation = probe["durable_recovery_deadline_invocations"][0]
            invocation.update(
                {
                    "job_id": DEADLINE_B_JOB_ID,
                    "slot": "b",
                    "ordinal": 2,
                }
            )

        def mutate_jobscheduler(jobscheduler):
            jobscheduler["frozen"] = without_jobscheduler_job(
                jobscheduler["frozen"],
                DEADLINE_A_JOB_ID,
            )

        self.verify(
            mutate=mutate,
            require_deadline_watchdog=True,
            mutate_jobscheduler=mutate_jobscheduler,
            process_start_log=(
                "07-14 10:00:00.000 I ActivityManager: Start proc "
                "202:app.netpilot.android/u0a123 for service "
                f"{{{DEADLINE_B_COMPONENT}}}\n"
            ),
        )

    def test_forced_deadline_mode_binds_new_pid_wake_to_frozen_baton(self) -> None:
        def mutate(jobscheduler):
            jobscheduler["frozen"] = without_jobscheduler_job(
                jobscheduler["frozen"],
                DEADLINE_A_JOB_ID,
            )

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "was not present in the frozen OS baton set",
        ):
            self.verify(
                require_deadline_watchdog=True,
                mutate_jobscheduler=mutate,
            )

    def test_forced_deadline_mode_requires_one_direct_baton_in_every_snapshot(self) -> None:
        def mutate(jobscheduler):
            for job_id in (DEADLINE_A_JOB_ID, DEADLINE_B_JOB_ID):
                jobscheduler["frozen"] = without_jobscheduler_job(
                    jobscheduler["frozen"],
                    job_id,
                )

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "contains no (?:parseable top-level jobs|top-level deadline watchdog job)",
        ):
            self.verify(
                require_deadline_watchdog=True,
                mutate_jobscheduler=mutate,
            )

    def test_deadline_job_id_is_scoped_to_its_verified_package_and_uid(self) -> None:
        def add_collision(snapshots):
            other = jobscheduler_job_block(snapshots["before"], DEADLINE_B_JOB_ID)
            other = other.replace("u0a123", "u0a456").replace(
                "app.netpilot.android/", "app.netpilot.android.other/"
            ).replace("pkg=app.netpilot.android", "pkg=app.netpilot.android.other")
            for key in ("before", "responsive1", "responsive2", "frozen"):
                snapshots[key] = snapshots[key].replace(
                    f"netpilot_app_uid={APP_UID}\n", f"netpilot_app_uid={APP_UID}\n" + other
                )

        for kwargs in (
            {},
            {"require_deadline_watchdog": True},
            {"sticky_authority_recovery": True},
        ):
            with self.subTest(mode=kwargs):
                self.verify(mutate_jobscheduler=add_collision, **kwargs)

    def test_deadline_job_owner_must_be_consistent_and_unambiguous(self) -> None:
        for change in (
            lambda block: block.replace("u0a123", "u0a456"),
            lambda block: block.replace("u0a123", "unrecognized"),
            lambda block: block.replace("Source: uid", "Source:uid"),
            lambda block: block.replace("uid=u0a123", "uid=u0a456"),
            lambda block: block.replace("user=0", "user=1"),
            lambda block: block.replace("pkg=app.netpilot.android", "pkg=other.app"),
            lambda block: block.replace("Service: app.netpilot.android/", "Service: other.app/"),
            lambda block: block.replace("Source:", "Missing:"),
            lambda block: block.replace("Service:", "Missing:"),
            lambda block: block + "    Service: other.app/.Other\n",
            lambda block: block + block,
            lambda block: block + f"netpilot_app_uid={APP_UID}\n",
        ):
            def mutate(snapshots):
                before = snapshots["frozen"]
                block = jobscheduler_job_block(before, DEADLINE_B_JOB_ID)
                snapshots["frozen"] = before.replace(block, change(block))

            with self.subTest(mutation=change):
                with self.assertRaises(NativeRuntimeProcessDeathVerificationError):
                    self.verify(require_deadline_watchdog=True, mutate_jobscheduler=mutate)

    def test_workmanager_checks_owner_across_all_required_snapshots(self) -> None:
        for key in ("before", "responsive1", "responsive2", "frozen", "after"):
            def mutate(snapshots):
                snapshots[key] = snapshots[key].replace("u0a123", "u0a456", 2)

            with self.subTest(snapshot=key):
                with self.assertRaisesRegex(NativeRuntimeProcessDeathVerificationError, "ownership"):
                    self.verify(mutate_jobscheduler=mutate)

    def test_foreign_workmanager_cannot_replace_one_owned_slot(self) -> None:
        def mutate(snapshots):
            block = jobscheduler_job_block(snapshots["frozen"], EXACT_SYSTEM_JOB_ID)
            foreign = block.replace("u0a123", "u0a456").replace(
                "app.netpilot.android", "other.app.netpilot.android"
            )
            snapshots["frozen"] = snapshots["frozen"].replace(block, foreign)

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError, "exactly two WorkManager"
        ):
            self.verify(mutate_jobscheduler=mutate)

    def test_forced_deadline_mode_rejects_wrong_top_level_slot_mapping(self) -> None:
        def mutate(jobscheduler):
            jobscheduler["responsive1"] = jobscheduler["responsive1"].replace(
                DEADLINE_A_COMPONENT,
                DEADLINE_B_COMPONENT,
            )

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "deadline job .* component",
        ):
            self.verify(
                require_deadline_watchdog=True,
                mutate_jobscheduler=mutate,
            )

    def test_forced_deadline_mode_rejects_namespaced_deadline_job(self) -> None:
        def mutate(jobscheduler):
            jobscheduler["responsive2"] = jobscheduler["responsive2"].replace(
                f"JOB #u0a123/{DEADLINE_A_JOB_ID}",
                f"JOB unexpected:u0a123/{DEADLINE_A_JOB_ID}",
            )

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "unexpectedly namespaced",
        ):
            self.verify(
                require_deadline_watchdog=True,
                mutate_jobscheduler=mutate,
            )

    def test_forced_deadline_mode_rejects_workmanager_activity_start_reason(self) -> None:
        process_start = (
            "I ActivityManager: Start proc 202:app.netpilot.android/u0a123 for service "
            f"{{{WORKMANAGER_COMPONENT}}}\n"
        )

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "ActivityManager start reason",
        ):
            self.verify(
                require_deadline_watchdog=True,
                process_start_log=process_start,
            )

    def test_forced_deadline_mode_rejects_non_exact_invocation_fields(self) -> None:
        def mutate(_seed, _freeze, probe):
            probe["durable_recovery_deadline_invocations"][0]["authority"] = "forbidden"

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            r"deadline invocation\[0\] fields are not exact",
        ):
            self.verify(mutate, require_deadline_watchdog=True)

    def test_forced_deadline_mode_accepts_short_activity_manager_component(self) -> None:
        short_component = (
            "app.netpilot.android/.AndroidPlatformDurableRecoveryDeadlineJobServiceA"
        )
        process_start = (
            "I/ActivityManager( 658): Start proc 202:app.netpilot.android/u0a123 "
            f"for service {{{short_component}}}\n"
        )

        result = self.verify(
            require_deadline_watchdog=True,
            process_start_log=process_start,
        )

        self.assertEqual("a", result.deadline_slot)

    def test_forced_deadline_mode_rejects_slot_job_id_mismatch(self) -> None:
        def mutate(_seed, _freeze, probe):
            probe["durable_recovery_deadline_invocations"][0]["job_id"] = (
                DEADLINE_B_JOB_ID
            )

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "slot/job mapping",
        ):
            self.verify(mutate, require_deadline_watchdog=True)

    def test_forced_deadline_mode_rejects_unconfirmed_rearm(self) -> None:
        def mutate(_seed, _freeze, probe):
            probe["durable_recovery_deadline_invocations"][0]["rearm_confirmed"] = False

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "rearm_confirmed",
        ):
            self.verify(mutate, require_deadline_watchdog=True)

    def test_forced_deadline_mode_rejects_unmatched_observed_invocation_time(self) -> None:
        def mutate_observation(observation):
            observation["deadline_invocation_recorded_unix_ms"] = 1_700_000_000_141

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "does not identify the first new-PID invocation",
        ):
            self.verify(
                require_deadline_watchdog=True,
                mutate_observation=mutate_observation,
            )

    def test_forced_deadline_mode_rejects_worker_at_or_before_terminal_receipt(self) -> None:
        def mutate(_seed, _freeze, probe):
            probe["durable_recovery_worker_invocations"] = [
                {
                    "recorded_unix_ms": 1_700_000_000_250,
                    "pid": 202,
                    "work_uuid": OLD_WORK_UUID,
                    "run_attempt_count": 2,
                    "tags": [RECOVERY_TAG, EFFECT_TAG],
                    "target": {
                        "scope": "exact_effect",
                        "effect_id": EFFECT_ID,
                        "next_attempt": 1,
                        "lease_until_unix_ms": 1_700_000_060_000,
                    },
                }
            ]

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "terminal receipt did not strictly precede every new-PID WorkManager",
        ):
            self.verify(
                mutate,
                require_deadline_watchdog=True,
            )

    def test_forced_deadline_mode_accepts_worker_strictly_after_terminal_receipt(self) -> None:
        def mutate(_seed, _freeze, probe):
            probe["durable_recovery_worker_invocations"] = [
                {
                    "recorded_unix_ms": 1_700_000_000_251,
                    "pid": 202,
                    "work_uuid": REPLACEMENT_WORK_UUID,
                    "run_attempt_count": 0,
                    "tags": [RECOVERY_TAG, EFFECT_TAG],
                    "target": {
                        "scope": "exact_effect",
                        "effect_id": EFFECT_ID,
                        "next_attempt": 2,
                        "lease_until_unix_ms": 1_700_000_120_000,
                    },
                }
            ]

        result = self.verify(mutate, require_deadline_watchdog=True)

        self.assertEqual(1_700_000_000_251, result.first_new_pid_worker_invoked_unix_ms)

    def test_forced_deadline_mode_rejects_quiescence_after_kill(self) -> None:
        def mutate_observation(observation):
            observation["workmanager_quiescence_confirmed_unix_ms"] = (
                observation["kill_requested_unix_ms"] + 1
            )

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "quiesce and freeze timeline",
        ):
            self.verify(
                require_deadline_watchdog=True,
                mutate_observation=mutate_observation,
            )

    def test_forced_deadline_mode_rejects_ready_only_freeze_evidence(self) -> None:
        def mutate(_seed, freeze, _probe):
            freeze["freeze_phase"] = "ready_for_quiesce"
            freeze.pop("freeze_action_requested_unix_ms")
            freeze.pop("frozen_unix_ms")

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "freeze phase",
        ):
            self.verify(mutate, require_deadline_watchdog=True)

    def test_forced_deadline_mode_rejects_freeze_action_before_quiescence_confirmation(self) -> None:
        def mutate(_seed, freeze, _probe):
            freeze["freeze_action_requested_unix_ms"] = 1_700_000_000_110

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "quiesce and freeze timeline",
        ):
            self.verify(mutate, require_deadline_watchdog=True)

    def test_accepts_composition_epoch_initialized_after_new_pid_observation(self) -> None:
        def mutate(_seed, _freeze, probe):
            probe["runtime"]["process_started_unix_ms"] = 1_700_000_000_210

        result = self.verify(mutate)

        self.assertGreater(
            result.composition_epoch_initialized_unix_ms,
            result.new_pid_observed_unix_ms,
        )
        self.assertLessEqual(
            result.composition_epoch_initialized_unix_ms,
            result.replacement_invoked_unix_ms,
        )

    def test_rejects_composition_epoch_initialized_before_kill(self) -> None:
        def mutate(_seed, _freeze, probe):
            probe["runtime"]["process_started_unix_ms"] = 1_700_000_000_119

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "composition epoch was initialized before the process kill",
        ):
            self.verify(mutate)

    def test_rejects_composition_epoch_initialized_after_replacement_worker(self) -> None:
        def mutate(_seed, _freeze, probe):
            probe["runtime"]["process_started_unix_ms"] = 1_700_000_000_221

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "replacement Worker ran before the new composition epoch",
        ):
            self.verify(mutate)

    def test_rejects_system_job_callback_for_another_work_spec(self) -> None:
        process_start = (
            "07-14 10:00:00.000 I ActivityManager: Start proc "
            "202:app.netpilot.android/u0a123 for service "
            f"{{{WORKMANAGER_COMPONENT}}}\n"
            "07-14 10:00:00.010 202 202 D WM-SystemJobService: "
            "onStartJob for WorkGenerationalId("
            f"workSpecId={REPLACEMENT_WORK_UUID}, generation=0)\n"
        )
        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "did not receive the frozen exact WorkSpec",
        ):
            self.verify(process_start_log=process_start)

    def test_rejects_recovery_receipt_before_replacement_worker(self) -> None:
        def mutate(_seed, _freeze, probe):
            probe["new_receipt"]["recorded_unix_ms"] = 1_700_000_000_219

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "recovery receipt predates its replacement Worker invocation",
        ):
            self.verify(mutate)

    def test_rejects_probe_publication_before_recovery_receipt(self) -> None:
        def mutate(_seed, _freeze, probe):
            probe["new_receipt"]["recorded_unix_ms"] = 1_700_000_000_350
            probe["runtime"]["updated_unix_ms"] = 1_700_000_000_350
            probe["probe_published_unix_ms"] = 1_700_000_000_340

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            r"probe publication predates the attempt\+1 recovery receipt",
        ):
            self.verify(mutate)

    def test_rejects_old_terminal_receipt_recorded_after_kill(self) -> None:
        def mutate(_seed, _freeze, _probe):
            _freeze["old_receipt"]["recorded_unix_ms"] = 1_700_000_000_121

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "old terminal receipt was recorded after the kill request",
        ):
            self.verify(mutate)

    def test_links_jobscheduler_through_published_system_id_when_uuid_is_not_printed(
        self,
    ) -> None:
        result = self.verify()

        self.assertTrue(result.jobscheduler_exact_uuid_linked)

    def test_rejects_published_exact_system_job_id_drift(self) -> None:
        def mutate(_seed, freeze, _probe):
            freeze["workmanager"]["required_system_jobs"]["exact"]["job_id"] = 99

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "exact WorkManager system job",
        ):
            self.verify(mutate)

    def test_rejects_non_unique_exact_work_info(self) -> None:
        def mutate(_seed, freeze, _probe):
            freeze["workmanager"]["exact_effect_work_infos"].append(
                copy.deepcopy(freeze["workmanager"]["exact_effect_work_infos"][0])
            )

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError, "WorkInfo must be unique"
        ):
            self.verify(mutate)

    def test_rejects_exact_work_that_converged_before_kill(self) -> None:
        def mutate(_seed, freeze, _probe):
            freeze["workmanager"]["exact_effect_work_infos"][0]["state"] = "succeeded"

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError, "WorkInfo is not armed"
        ):
            self.verify(mutate)

    def test_rejects_missing_periodic_safety_net(self) -> None:
        def mutate(_seed, freeze, _probe):
            freeze["workmanager"]["periodic_safety_net_work_infos"] = []

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError, "safety-net WorkInfo must be unique"
        ):
            self.verify(mutate)

    def test_ignores_unrelated_periodic_worker_after_system_job_attribution(self) -> None:
        def mutate(_seed, _freeze, probe):
            probe["durable_recovery_worker_invocations"][0] = {
                "recorded_unix_ms": 1_700_000_000_145,
                "pid": 202,
                "work_uuid": PERIODIC_WORK_UUID,
                "run_attempt_count": 1,
                "tags": [
                    RECOVERY_TAG,
                    "netpilot-durable-recovery-safety-net",
                ],
                "target": {"scope": "all_native_effects"},
            }

        result = self.verify(mutate)
        self.assertEqual("system_job_service", result.persistent_wake_kind)
        self.assertEqual(OLD_WORK_UUID, result.persistent_wake_work_uuid)
        self.assertEqual(REPLACEMENT_WORK_UUID, result.replacement_work_uuid)

    def test_accepts_reconciled_system_job_without_frozen_worker_do_work(self) -> None:
        def mutate(_seed, _freeze, probe):
            probe["durable_recovery_worker_invocations"] = [
                probe["durable_recovery_worker_invocations"][1]
            ]

        result = self.verify(mutate)

        self.assertEqual("system_job_service", result.persistent_wake_kind)
        self.assertEqual(OLD_WORK_UUID, result.persistent_wake_work_uuid)
        self.assertEqual(REPLACEMENT_WORK_UUID, result.replacement_work_uuid)

    def test_rejects_missing_attempt_plus_one_replacement_invocation(self) -> None:
        def mutate(_seed, _freeze, probe):
            probe["durable_recovery_worker_invocations"][1]["target"]["next_attempt"] = 3

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError, r"attempt\+1 replacement"
        ):
            self.verify(mutate)

    def test_rejects_worker_invocation_at_or_after_first_probe(self) -> None:
        def mutate(_seed, _freeze, probe):
            probe["durable_recovery_worker_invocations"][0][
                "recorded_unix_ms"
            ] = 1_700_000_000_300
            probe["durable_recovery_worker_invocations"][1][
                "recorded_unix_ms"
            ] = 1_700_000_000_300

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError, "preceded the first probe"
        ):
            self.verify(mutate)

    def test_rejects_pre_kill_jobscheduler_without_system_job_service(self) -> None:
        def mutate_jobscheduler(jobscheduler):
            jobscheduler["before"] = f"netpilot_app_uid={APP_UID}\nno jobs\n"

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError, "no app SystemJobService backing"
        ):
            self.verify(mutate_jobscheduler=mutate_jobscheduler)

    def test_rejects_jobscheduler_evidence_for_another_uid(self) -> None:
        def mutate_jobscheduler(jobscheduler):
            jobscheduler["before"] = jobscheduler["before"].replace(
                f"netpilot_app_uid={APP_UID}", "netpilot_app_uid=19999"
            )

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError, "not bound to the app uid"
        ):
            self.verify(mutate_jobscheduler=mutate_jobscheduler)

    def test_rejects_same_process_epoch(self) -> None:
        def mutate(_seed, _freeze, probe):
            probe["new_process_epoch"] = OLD_EPOCH
            probe["new_receipt"]["key"]["process_epoch"] = OLD_EPOCH
            probe["runtime"]["process_epoch"] = OLD_EPOCH

        with self.assertRaisesRegex(NativeRuntimeProcessDeathVerificationError, "did not rotate"):
            self.verify(mutate)

    def test_rejects_unverified_recovery_receipt(self) -> None:
        def mutate(_seed, _freeze, probe):
            probe["new_receipt"]["recovery_authorization_fingerprint"] = None

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError, "recovery authorization"
        ):
            self.verify(mutate)

    def test_rejects_recovery_that_waits_for_the_old_lease(self) -> None:
        def mutate(_seed, freeze, probe):
            probe["new_receipt"]["recorded_unix_ms"] = freeze["old_lease_until_unix_ms"]
            probe["runtime"]["process_started_unix_ms"] = (
                freeze["old_lease_until_unix_ms"] - 1
            )

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError, "before the old claim lease"
        ):
            self.verify(mutate)

    def test_rejects_new_pid_first_seen_after_the_old_lease(self) -> None:
        def mutate_observation(observation):
            observation["new_pid_observed_unix_ms"] = 1_700_000_060_000
            observation["worker_attribution_observed_unix_ms"] = 1_700_000_060_000
            observation["first_probe_broadcast_unix_ms"] = 1_700_000_060_001

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "new PID was not observed before",
        ):
            self.verify(mutate_observation=mutate_observation)

    def test_rejects_probe_before_autonomous_pid_observation(self) -> None:
        def mutate_observation(observation):
            observation["first_probe_broadcast_unix_ms"] = 1_700_000_000_150

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "autonomous PID observation",
        ):
            self.verify(mutate_observation=mutate_observation)

    def test_rejects_any_debug_recover_broadcast(self) -> None:
        def mutate_observation(observation):
            observation["debug_recover_broadcast_count"] = 1

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "debug recover broadcast count",
        ):
            self.verify(mutate_observation=mutate_observation)

    def test_rejects_probe_that_bootstrapped_the_composition(self) -> None:
        def mutate(_seed, _freeze, probe):
            probe["probe_used_preexisting_composition"] = False

        with self.assertRaisesRegex(
            NativeRuntimeProcessDeathVerificationError,
            "probe preexisting composition",
        ):
            self.verify(mutate)

    def test_rejects_host_fence_different_from_ledger(self) -> None:
        def mutate(_seed, _freeze, probe):
            probe["host_effect"]["last_proof_native_runtime_fence_fingerprint"] = (
                "sha256:" + "7" * 64
            )

        with self.assertRaisesRegex(NativeRuntimeProcessDeathVerificationError, "Host proof fence"):
            self.verify(mutate)

    def test_rejects_retry_for_a_different_effect(self) -> None:
        def mutate(_seed, _freeze, probe):
            replacement = "e1:" + "1" * 32
            probe["new_receipt"]["key"]["effect_id"] = replacement
            probe["host_effect"]["effect_id"] = replacement

        with self.assertRaisesRegex(NativeRuntimeProcessDeathVerificationError, "effect id"):
            self.verify(mutate)

    def test_rejects_recovery_that_publishes_a_different_owner(self) -> None:
        def mutate(_seed, _freeze, probe):
            changed = copy.deepcopy(probe["new_receipt"]["outcome_owner"])
            changed["artifact_sha256"] = "1" * 64
            probe["new_receipt"]["outcome_owner"] = changed
            probe["runtime"]["observed_owner"] = changed

        with self.assertRaisesRegex(NativeRuntimeProcessDeathVerificationError, "desired owner"):
            self.verify(mutate)

    def test_rejects_non_monotonic_runtime_revision(self) -> None:
        def mutate(_seed, _freeze, probe):
            probe["runtime"]["resource_revision"] = 10

        with self.assertRaisesRegex(NativeRuntimeProcessDeathVerificationError, "did not advance"):
            self.verify(mutate)

    def test_rejects_main_activity_launch(self) -> None:
        with self.assertRaisesRegex(NativeRuntimeProcessDeathVerificationError, "MainActivity"):
            self.verify(activity_log="START u0 app.netpilot.android/.MainActivity")


class NativeRuntimeProcessDeathGateScriptContractTest(unittest.TestCase):
    def test_api29_workmanager_jobs_bind_by_persisted_job_id_without_namespace(self) -> None:
        snapshot = (
            f"netpilot_app_uid={APP_UID}\n"
            "  JOB #u0a123/4: exact app.netpilot.android/"
            "androidx.work.impl.background.systemjob.SystemJobService\n"
            "    Source: uid=u0a123 user=0 pkg=app.netpilot.android\n"
            "    Service: app.netpilot.android/"
            "androidx.work.impl.background.systemjob.SystemJobService\n"
            "  JOB #u0a123/0: periodic app.netpilot.android/"
            "androidx.work.impl.background.systemjob.SystemJobService\n"
            "    Source: uid=u0a123 user=0 pkg=app.netpilot.android\n"
            "    Service: app.netpilot.android/"
            "androidx.work.impl.background.systemjob.SystemJobService\n"
            "Pending queue:\n  None\n\n"
            "Active jobs:\n  None\n\n"
            "Concurrency:\n"
        )
        _require_workmanager_recovery_slots(
            snapshot,
            "API 29 WorkManager snapshot",
            namespace="androidx.work.systemjobscheduler",
            exact_job_id=4,
            periodic_job_id=0,
            device_api=29,
        )
        _require_no_deadline_jobs(
            snapshot,
            "API 29 WorkManager snapshot",
            device_api=29,
        )
        with self.assertRaises(NativeRuntimeProcessDeathVerificationError):
            _require_workmanager_recovery_slots(
                snapshot,
                "latest Android WorkManager snapshot",
                namespace="androidx.work.systemjobscheduler",
                exact_job_id=4,
                periodic_job_id=0,
                device_api=35,
            )

    def test_physical_acceptance_floor_is_api29_without_lowering_latest_android_builds(
        self,
    ) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )

        self.assertIn("MIN_SUPPORTED_DEVICE_API=29", source)
        self.assertIn("device_api < MIN_SUPPORTED_DEVICE_API", source)
        self.assertIn("targetSdk/compileSdk build", source)
        self.assertNotIn("requires API 35 or newer", source)

    def test_xiaomi_gate_requires_the_real_miui_autostart_permission(self) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        body = shell_function(source, "require_oem_autonomous_recovery_permission")
        self.assertIn('"$normalized" != "xiaomi"', body)
        self.assertIn('appops get "$PACKAGE_NAME" 10008', body)
        self.assertIn("MIUIOP\\(10008\\)", body)
        self.assertIn('OEM_AUTOSTART_REQUIREMENT="xiaomi_allowed"', body)
        restore = shell_function(
            source,
            "restore_oem_autonomous_recovery_permission_after_clear",
        )
        self.assertIn("OEM_AUTOSTART_BASELINE_CONFIRMED == 0", restore)
        self.assertIn('appops set "$PACKAGE_NAME" 10008 allow', restore)
        execution = source.split("pick_device\n", 1)[1]
        self.assertLess(
            execution.index("require_oem_autonomous_recovery_permission"),
            execution.index('log "Capturing Android/ColorOS autonomous recovery environment"'),
        )
        self.assertIn(
            "android_native_runtime_oem_autostart_requirement=%s",
            execution,
        )
        self.assertLess(
            execution.index('pm clear "$PACKAGE_NAME"'),
            execution.index(
                'restore_oem_autonomous_recovery_permission_after_clear "scenario-reset"'
            ),
        )
        self.assertIn(
            'restore_oem_autonomous_recovery_permission_after_clear "post-seed"',
            execution,
        )
        self.assertIn(
            'restore_oem_autonomous_recovery_permission_after_clear "kill-boundary"',
            execution,
        )
        sticky_classifier = shell_function(source, "wait_for_new_pid").split(
            '"$STICKY_REDELIVERY_COMPATIBILITY_CONTRACT"',
            1,
        )[1].split('>"$OUT_DIR/sticky-redelivery-compatibility.txt"', 1)[0]
        self.assertIn('--device-api "$device_api"', sticky_classifier)
        self.assertIn("for attempt in 1 2 3", restore)
        self.assertIn('xiaomi-autostart-$phase-attempt-$attempt-stable.txt', restore)
        self.assertGreaterEqual(restore.count("sleep 1"), 3)

    def test_process_death_reload_uses_the_unified_structural_core_mutation(self) -> None:
        root = Path(__file__).resolve().parents[2]
        probe = (
            root
            / "ui/flutter/android/app/src/debug/kotlin/app/netpilot/android/"
            "NativeRuntimeProcessDeathProbe.kt"
        ).read_text(encoding="utf-8")
        mutation = (
            root
            / "ui/flutter/android/app/src/debug/kotlin/app/netpilot/android/"
            "NativeRuntimeProcessDeathRoutingMutation.kt"
        ).read_text(encoding="utf-8")
        client = (
            root
            / "ui/flutter/android/app/src/androidTest/kotlin/app/netpilot/android/"
            "ProductionControlV1ConnectedTestClient.kt"
        ).read_text(encoding="utf-8")

        self.assertIn("stageStructuralReload(context", probe)
        self.assertNotIn("ApplyTunnelPreferencesRequest", probe)
        for marker in (
            "AndroidAdaptiveRoutingEffectRouter(",
            "UpsertCustomRoutingPolicyCommand.newBuilder()",
            ".setDynamicRulesEnabled(!policy.dynamicRulesEnabled)",
            "AndroidRuntimeMutationEffectResult.ArtifactConsequence",
            "AndroidCoreRuntimeCommitStageResult.Durable",
            "AndroidHostCommandOperation.ReconcileCoreRuntimeMutation",
        ):
            self.assertIn(marker, mutation)
        self.assertIn("adaptiveRoutingEffectRouter.route(commit)", client)
        self.assertNotIn("coreRuntimeCommitStager.stage(commit)", client)

    def test_gate_isolates_and_exactly_restores_the_configured_quick_settings_tile(
        self,
    ) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        query = shell_function(source, "query_quick_settings_tile_component_state")
        setter = shell_function(source, "set_quick_settings_tile_component_state")
        isolate = shell_function(source, "isolate_quick_settings_tile_wake")
        restore = shell_function(source, "restore_quick_settings_tile_wake")
        self.assertIn('"$QUERY_TILE_COMPONENT_STATE_ACTION"', query)
        self.assertIn('"$KILL_RECEIVER_COMPONENT"', query)
        self.assertIn('"$SET_TILE_COMPONENT_STATE_ACTION"', setter)
        self.assertIn('--ei netpilot_tile_component_state "$requested"', setter)
        self.assertIn("set_quick_settings_tile_component_state", isolate)
        self.assertIn('2 "$OUT_DIR/quick-settings-tile-disable.txt"', isolate)
        self.assertIn('"$QUICK_SETTINGS_TILE_ORIGINAL_STATE"', restore)
        self.assertNotIn("pm disable", isolate)
        self.assertIn('[[ "$restored" != "$QUICK_SETTINGS_TILE_ORIGINAL_STATE" ]]', restore)
        self.assertNotIn("cmd statusbar remove-tile", source)
        execution = source.split("pick_device\n", 1)[1]
        self.assertLess(
            execution.index("isolate_quick_settings_tile_wake"),
            execution.index('log "Seeding persisted Core profile/runtime data'),
        )
        exit_body = source.split("on_exit() {", 1)[1].split("trap on_exit EXIT", 1)[0]
        self.assertLess(
            exit_body.index("restore_quick_settings_tile_wake"),
            exit_body.index("collect_device_state"),
        )

    def test_default_gate_requires_empty_start_sticky_queue_before_kill(self) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        validator = root / "scripts/assert_android_service_start_queue.py"
        service = """
  * ServiceRecord{{abc u0 app.netpilot.android/.NetpilotVpnService c:app.netpilot.android}}
    startRequested=true delayedStop=false stopIfKilled=true callStart=true lastStartId=4
    startCommandResult={result}
    Delivered Starts:
    Bindings:
"""
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "services.txt"
            for result, expected in ((1, 0), (3, 1), (2, 1)):
                path.write_text(service.format(result=result), encoding="utf-8")
                completed = subprocess.run(
                    [
                        "python3",
                        str(validator),
                        "--input",
                        str(path),
                        "--require-empty",
                    ],
                    capture_output=True,
                    text=True,
                    check=False,
                )
                self.assertEqual(expected, completed.returncode, completed.stderr)

            for result, expected in ((2, 0), (1, 1), (3, 1)):
                path.write_text(service.format(result=result), encoding="utf-8")
                completed = subprocess.run(
                    [
                        "python3",
                        str(validator),
                        "--input",
                        str(path),
                        "--require-empty-not-sticky",
                    ],
                    capture_output=True,
                    text=True,
                    check=False,
                )
                self.assertEqual(expected, completed.returncode, completed.stderr)

            path.write_text(
                service.format(result=1).replace(
                    "    Bindings:",
                    "    #0 id=4 dur=-1s dxc=1\n"
                    "      intent=Intent { "
                    "act=app.netpilot.android.action.DISPATCH_DURABLE_NATIVE_EFFECT "
                    "cmp=app.netpilot.android/.NetpilotVpnService }\n"
                    "    Bindings:",
                ),
                encoding="utf-8",
            )
            completed = subprocess.run(
                [
                    "python3",
                    str(validator),
                    "--input",
                    str(path),
                    "--require-empty",
                ],
                capture_output=True,
                text=True,
                check=False,
            )
            self.assertEqual(1, completed.returncode, completed.stderr)

        execution = source.split("pick_device\n", 1)[1]
        queue_helper = shell_function(source, "require_service_start_queue")
        self.assertIn('python3 "$SERVICE_START_QUEUE_CONTRACT"', queue_helper)
        self.assertIn('--api-level "$device_api"', queue_helper)
        self.assertIn('"$policy" != "--require-empty"', queue_helper)
        self.assertIn('"$policy" != "--require-empty-not-sticky"', queue_helper)
        mode_selection = source.split(
            "if ((FORCE_WORKMANAGER_FALLBACK)); then",
            1,
        )[1].split("for timeout in", 1)[0]
        self.assertIn(
            'SERVICE_START_QUEUE_POLICY="--require-empty"',
            mode_selection,
        )
        self.assertIn(
            'SERVICE_START_QUEUE_POLICY="--require-empty-not-sticky"',
            mode_selection,
        )
        before_capture = execution.index(
            '>"$OUT_DIR/services-before-kill.txt"',
        )
        before_queue = execution.index(
            'require_service_start_queue \\\n'
            '    "$OUT_DIR/services-before-kill.txt"',
        )
        quiesced_capture = execution.index(
            '>"$OUT_DIR/services-after-quiesce.txt"',
        )
        quiesced_queue = execution.index(
            'require_service_start_queue \\\n'
            '    "$OUT_DIR/services-after-quiesce.txt"',
        )
        kill = execution.index(
            'require_process_kill_broadcast "$OLD_PID" '
            '"$OUT_DIR/kill-old-process-broadcast.log"'
        )
        thermal_recheck = execution.index(
            'log "Rechecking thermal environment at the process-death kill boundary"'
        )
        self.assertLess(before_capture, before_queue)
        self.assertLess(before_queue, kill)
        self.assertLess(quiesced_capture, quiesced_queue)
        self.assertLess(quiesced_queue, thermal_recheck)
        self.assertIn(
            '"$SERVICE_START_QUEUE_POLICY"',
            execution[quiesced_queue : quiesced_queue + 300],
        )
        isolated_quiesce = execution.split(
            'log "Requesting application-side competing-wake isolation',
            1,
        )[1].split(
            'log "Rechecking thermal environment at the process-death kill boundary"',
            1,
        )[0]
        self.assertIn('"$QUIESCE_ACTION"', isolated_quiesce)
        self.assertIn('capture_stable_responsive_quiescence "$OLD_PID"', isolated_quiesce)
        self.assertIn('"$FREEZE_ACTION"', isolated_quiesce)
        self.assertIn("wait_for_freeze 0", isolated_quiesce)
        self.assertIn('capture_frozen_quiescence "$OLD_PID"', isolated_quiesce)
        verifier = execution.split("verifier_args=(", 1)[1].split(")\nif ((", 1)[0]
        self.assertIn("--jobscheduler-after-quiesce-responsive-1", verifier)
        self.assertIn("--jobscheduler-after-quiesce-responsive-2", verifier)
        self.assertIn("--jobscheduler-after-freeze", verifier)
        self.assertIn("--process-start-log", verifier)
        self.assertIn('--device-api "$device_api"', verifier)
        self.assertNotIn("ISOLATE_WORKMANAGER_BEFORE_KILL", source)
        self.assertIn(
            'if [[ "$WAKE_EVIDENCE_MODE" != "$STICKY_AUTHORITY_WAKE_EVIDENCE_MODE" ]]',
            source,
        )

    def test_debug_probe_uses_one_two_phase_handshake_and_mode_isolation_matrix(
        self,
    ) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (
            root
            / "ui/flutter/android/app/src/debug/kotlin/app/netpilot/android/"
            "NativeRuntimeProcessDeathProbe.kt"
        ).read_text(encoding="utf-8")
        request = source.split(
            "fun requestScenario(",
            1,
        )[1].split(
            "fun prepareForcedRecoveryQuiesce",
            1,
        )[0]
        self.assertIn(
            "val handshake = NativeRuntimeProcessDeathForcedFreezeHandshake()",
            request,
        )
        self.assertNotIn("val handshake = when", request)
        policy = source.split(
            "internal object NativeRuntimeProcessDeathIsolationPolicy",
            1,
        )[1].split(
            "internal object NativeRuntimeProcessDeathStickyRecoveryEvidencePolicy",
            1,
        )[0]
        for expected in (
            "StickyAuthorityRecovery",
            "NativeRuntimeProcessDeathWorkManagerIsolation.CancelAll",
            "quiesceDeadlineWatchdog = true",
            "WorkManagerPersistent",
            "NativeRuntimeProcessDeathWorkManagerIsolation.PreserveRequiredPair",
            "DirectDeadlineIsolated",
            "quiesceDeadlineWatchdog = false",
        ):
            self.assertIn(expected, policy)
        isolated = source.split(
            "val isolationPlan =\n"
            "                                NativeRuntimeProcessDeathIsolationPolicy.plan(",
            1,
        )[1]
        self.assertIn("forcedHandshake.markReady()", isolated)
        self.assertIn("forcedHandshake.awaitQuiesceRequest(", isolated)
        self.assertIn("isolationPlan.workManagerIsolation", isolated)
        self.assertIn("if (isolationPlan.quiesceDeadlineWatchdog)", isolated)
        self.assertIn("quiesceRecoveryWorkManager(", isolated)
        self.assertIn("quiesceCompetingRecoveryWorkManager(", isolated)
        self.assertIn("quiesceDeadlineWatchdog(", isolated)
        self.assertIn('"workmanager_quiesce"', isolated)
        self.assertIn('"workmanager_competing_quiesce"', isolated)
        self.assertIn('"deadline_watchdog_quiesce"', isolated)
        self.assertIn("forcedHandshake.awaitFreezeRequest(", isolated)
        self.assertIn("revalidateQuiescedRecoveryWorkManager(", isolated)
        self.assertIn("revalidateIsolatedRecoveryWorkManagerPair(", isolated)
        self.assertIn("revalidateQuiescedDeadlineWatchdog(", isolated)
        self.assertIn("revalidateArmedDeadlineWatchdog(", isolated)
        self.assertLess(
            isolated.index("quiesceRecoveryWorkManager("),
            isolated.index(".put(\"freeze_phase\", FREEZE_PHASE_FROZEN)"),
        )

    def test_sticky_recovery_process_start_parser_rejects_jobservice_hosts(self) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        validator = shell_embedded_python(
            source,
            "wait_for_sticky_recovery_process_start",
        )
        prefix = (
            "07-18 20:00:00.000 I ActivityManager: Start proc "
            "202:app.netpilot.android/u0a123 for service "
        )
        cases = (
            ("vpn", prefix + "{app.netpilot.android/.NetpilotVpnService}\n", 0),
            (
                "workmanager",
                prefix
                + "{app.netpilot.android/androidx.work.impl.background.systemjob."
                "SystemJobService}\n",
                2,
            ),
            (
                "deadline-a",
                prefix
                + "{app.netpilot.android/.AndroidPlatformDurableRecoveryDeadlineJobServiceA}\n",
                2,
            ),
            ("absent", "ActivityManager: unrelated\n", 1),
        )
        with tempfile.TemporaryDirectory() as directory:
            temporary = Path(directory)
            for name, value, expected in cases:
                path = temporary / f"{name}.txt"
                path.write_text(value, encoding="utf-8")
                completed = subprocess.run(
                    ["python3", "-c", validator, str(path), "202", "app.netpilot.android"],
                    capture_output=True,
                    text=True,
                    check=False,
                )
                self.assertEqual(expected, completed.returncode, completed.stderr)

    def test_direct_deadline_process_start_parser_fails_fast_on_competing_host(
        self,
    ) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        validator = shell_embedded_python(source, "wait_for_deadline_process_start")
        prefix = (
            "07-20 11:07:32.920 I ActivityManager: Start proc "
            "3235:app.netpilot.android/u0a123 for service "
        )
        cases = (
            (
                "deadline-short-a",
                prefix
                + "{app.netpilot.android/"
                ".AndroidPlatformDurableRecoveryDeadlineJobServiceA}\n",
                0,
            ),
            (
                "deadline-full-b",
                prefix
                + "{app.netpilot.android/app.netpilot.android."
                "AndroidPlatformDurableRecoveryDeadlineJobServiceB}\n",
                0,
            ),
            (
                "sticky-service",
                prefix + "{app.netpilot.android/.NetpilotVpnService}\n",
                2,
            ),
            (
                "workmanager",
                prefix
                + "{app.netpilot.android/androidx.work.impl.background.systemjob."
                "SystemJobService}\n",
                2,
            ),
            ("absent", "ActivityManager: unrelated\n", 1),
        )
        with tempfile.TemporaryDirectory() as directory:
            temporary = Path(directory)
            for name, value, expected in cases:
                path = temporary / f"{name}.txt"
                path.write_text(value, encoding="utf-8")
                completed = subprocess.run(
                    [
                        "python3",
                        "-c",
                        validator,
                        str(path),
                        "3235",
                        "app.netpilot.android",
                    ],
                    capture_output=True,
                    text=True,
                    check=False,
                )
                self.assertEqual(expected, completed.returncode, completed.stderr)
        self.assertIn(
            'wait_for_deadline_process_start "$NEW_PID"',
            source.split('log "Waiting for an OS persistent wake', 1)[1],
        )

    def test_single_package_pid_distinguishes_absence_from_transport_loss(self) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        function_source = shell_function(source, "single_package_pid")
        shell_source = (
            "set -uo pipefail\n"
            "PACKAGE_NAME=app.netpilot.android\n"
            "ADB_TRANSPORT_UNAVAILABLE_STATUS=74\n"
            "adb_shell() { return 1; }\n"
            "selected_adb_device_online() { return \"$ONLINE_STATUS\"; }\n"
            "single_package_pid() {"
            + function_source
            + "\n}\n"
            "single_package_pid\n"
        )
        for name, online_status, expected_status in (
            ("online-absent", "0", 1),
            ("transport-lost", "1", 74),
        ):
            with self.subTest(name=name):
                result = subprocess.run(
                    ["bash", "-c", shell_source],
                    env={**os.environ, "ONLINE_STATUS": online_status},
                    capture_output=True,
                    text=True,
                    check=False,
                )
                self.assertEqual(expected_status, result.returncode, result.stderr)

    def test_single_package_pid_ignores_transient_run_as_process_by_uid(self) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        function_source = shell_function(source, "single_package_pid")
        result = subprocess.run(
            [
                "bash",
                "-c",
                "set -uo pipefail\n"
                "PACKAGE_NAME=app.netpilot.android\n"
                "APP_UID=10440\n"
                "ADB_TRANSPORT_UNAVAILABLE_STATUS=74\n"
                "adb_shell() {\n"
                "  if [[ \"$1\" == pidof ]]; then\n"
                "    printf '8350 7525\\n'\n"
                "    return 0\n"
                "  fi\n"
                "  if [[ \"$1 $2\" == 'cat /proc/8350/status' ]]; then\n"
                "    printf 'Name:\\tapp.netpilot.android\\nUid:\\t0\\t0\\t0\\t0\\n'\n"
                "    return 0\n"
                "  fi\n"
                "  if [[ \"$1 $2\" == 'cat /proc/7525/status' ]]; then\n"
                "    printf 'Name:\\tapp.netpilot.android\\nUid:\\t10440\\t10440\\t10440\\t10440\\n'\n"
                "    return 0\n"
                "  fi\n"
                "  return 91\n"
                "}\n"
                "selected_adb_device_online() { return 0; }\n"
                "single_package_pid() {"
                + function_source
                + "\n}\n"
                "single_package_pid\n",
            ],
            capture_output=True,
            text=True,
            check=False,
        )
        self.assertEqual(0, result.returncode, result.stderr)
        self.assertEqual("7525", result.stdout.strip())

    def test_single_package_pid_uid_filter_stays_fail_closed(self) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        function_source = shell_function(source, "single_package_pid")
        shell_source = (
            "set -uo pipefail\n"
            "PACKAGE_NAME=app.netpilot.android\n"
            "APP_UID=10440\n"
            "ADB_TRANSPORT_UNAVAILABLE_STATUS=74\n"
            "adb_shell() {\n"
            "  if [[ \"$1\" == pidof ]]; then\n"
            "    printf '%s\\n' \"$PIDOF_OUTPUT\"\n"
            "    return 0\n"
            "  fi\n"
            "  if [[ \"$1\" == cat ]]; then\n"
            "    pid=\"${2#/proc/}\"\n"
            "    pid=\"${pid%/status}\"\n"
            "    case \"$pid\" in\n"
            "      7001) printf 'Uid:\\t10440\\t10440\\t10440\\t10440\\n' ;;\n"
            "      7002) printf 'Uid:\\t10440\\t10440\\t10440\\t10440\\n' ;;\n"
            "      8001) printf 'Uid:\\t0\\t0\\t0\\t0\\n' ;;\n"
            "      9001) return 1 ;;\n"
            "      *) return 91 ;;\n"
            "    esac\n"
            "    return 0\n"
            "  fi\n"
            "  if [[ \"$1\" == test && \"$2\" == -d ]]; then\n"
            "    return 1\n"
            "  fi\n"
            "  return 92\n"
            "}\n"
            "selected_adb_device_online() { return \"$ONLINE_STATUS\"; }\n"
            "single_package_pid() {"
            + function_source
            + "\n}\n"
            "single_package_pid\n"
        )
        for name, output, online_status, expected_status in (
            ("two-app-processes", "7001 7002", "0", 2),
            ("foreign-process-only", "8001", "0", 1),
            ("vanished-helper", "9001", "0", 1),
            ("transport-lost-during-status-read", "9001", "1", 74),
        ):
            with self.subTest(name=name):
                result = subprocess.run(
                    ["bash", "-c", shell_source],
                    env={
                        **os.environ,
                        "PIDOF_OUTPUT": output,
                        "ONLINE_STATUS": online_status,
                    },
                    capture_output=True,
                    text=True,
                    check=False,
                )
                self.assertEqual(expected_status, result.returncode, result.stderr)

    def test_transport_failure_writes_atomic_first_failure_evidence(self) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        record = shell_function(source, "record_device_transport_failure")
        capture = shell_function(source, "capture_single_package_pid_allow_absent")
        with tempfile.TemporaryDirectory() as directory:
            result = subprocess.run(
                [
                    "bash",
                    "-c",
                    "set -uo pipefail\n"
                    "ADB_TRANSPORT_UNAVAILABLE_STATUS=74\n"
                    "PACKAGE_PID=\n"
                    "single_package_pid() { return 74; }\n"
                    "record_device_transport_failure() {"
                    + record
                    + "\n}\n"
                    "capture_single_package_pid_allow_absent() {"
                    + capture
                    + "\n}\n"
                    "capture_single_package_pid_allow_absent new-pid-wait\n"
                    "first=$?\n"
                    "capture_single_package_pid_allow_absent terminal-recovery-probe\n"
                    "second=$?\n"
                    "[[ \"$second\" == 74 ]] || exit 92\n"
                    "exit \"$first\"\n",
                ],
                env={**os.environ, "OUT_DIR": directory},
                capture_output=True,
                text=True,
                check=False,
            )
            self.assertEqual(74, result.returncode, result.stderr)
            evidence = Path(directory) / "device-transport-failure.txt"
            self.assertTrue(evidence.is_file())
            values = dict(
                line.split("=", 1)
                for line in evidence.read_text(encoding="utf-8").splitlines()
            )
            self.assertEqual(
                "netpilot.android-device-transport-failure.v1",
                values["schema"],
            )
            self.assertEqual("invalid", values["device_transport_observation"])
            self.assertEqual(
                "adb_transport_unavailable",
                values["device_transport_failure"],
            )
            self.assertEqual("new-pid-wait", values["device_transport_context"])
            self.assertTrue(values["device_transport_host_observed_at"])
            self.assertFalse((Path(directory) / ".device-transport-failure.tmp").exists())

    def test_pid_waits_propagate_transport_failure_without_sleeping(self) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        functions = {
            name: shell_function(source, name)
            for name in ("wait_for_pid_exit", "wait_for_new_pid")
        }
        for name in functions:
            with self.subTest(name=name):
                result = subprocess.run(
                    [
                        "bash",
                        "-c",
                        "set -uo pipefail\n"
                        "PACKAGE_PID=\n"
                        "RECOVERY_TIMEOUT_SECONDS=5\n"
                        "WAKE_EVIDENCE_MODE=workmanager_persistent\n"
                        "STICKY_AUTHORITY_WAKE_EVIDENCE_MODE=sticky_authority_recovery\n"
                        "OUT_DIR=/tmp/netpilot-transport-propagation-unused\n"
                        "KILL_REQUESTED_UNIX_MS=1700000000000\n"
                        "json_integer() { printf '1700000100000\\n'; }\n"
                        "device_unix_ms() { printf '1700000000000\\n'; }\n"
                        "capture_single_package_pid_allow_absent() { return 74; }\n"
                        "sleep() { exit 93; }\n"
                        f"{name}() {{"
                        + functions[name]
                        + "\n}\n"
                        + f"{name} 123\n",
                    ],
                    env=os.environ.copy(),
                    capture_output=True,
                    text=True,
                    check=False,
                )
                self.assertEqual(74, result.returncode, result.stderr)

    def test_exit_collection_uses_only_bounded_logcat_calls(self) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        collect = shell_function(source, "collect_device_state")
        self.assertNotIn("\n    adb_device ", collect)
        self.assertNotIn("\n    adb_shell ", collect)
        with tempfile.TemporaryDirectory() as directory:
            calls = Path(directory) / "calls.txt"
            result = subprocess.run(
                [
                    "bash",
                    "-c",
                    "set -uo pipefail\n"
                    "ADB_SERIAL=test-device\n"
                    "APP_UID=\n"
                    "PACKAGE_NAME=app.netpilot.android\n"
                    "capture_bounded_exit_adb_device() { "
                    "printf 'device:%s\\n' \"${*:3}\" >>\"$CALLS\"; : >\"$2\"; }\n"
                    "capture_bounded_exit_adb_shell() { "
                    "printf 'shell:%s\\n' \"${*:3}\" >>\"$CALLS\"; : >\"$2\"; }\n"
                    "capture_bounded_exit_jobscheduler() { exit 96; }\n"
                    "adb_device() { exit 97; }\n"
                    "adb_shell() { exit 98; }\n"
                    "collect_device_state() {"
                    + collect
                    + "\n}\n"
                    "collect_device_state\n",
                ],
                env={**os.environ, "OUT_DIR": directory, "CALLS": str(calls)},
                capture_output=True,
                text=True,
                check=False,
            )
            self.assertEqual(0, result.returncode, result.stderr)
            captured = calls.read_text(encoding="utf-8").splitlines()
            self.assertEqual(2, sum("logcat -d" in line for line in captured))

    def test_recovery_timeout_environment_capture_failure_is_propagated(self) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        wait = shell_function(source, "wait_for_new_pid")
        with tempfile.TemporaryDirectory() as directory:
            captured = Path(directory) / "captured"
            ready = Path(directory) / "ready"
            result = subprocess.run(
                [
                    "bash",
                    "-c",
                    "set -uo pipefail\n"
                    "RECOVERY_TIMEOUT_SECONDS=0\n"
                    "ADB_TRANSPORT_UNAVAILABLE_STATUS=74\n"
                    "WAKE_EVIDENCE_MODE=workmanager_persistent\n"
                    "STICKY_AUTHORITY_WAKE_EVIDENCE_MODE=sticky_authority_recovery\n"
                    "OUT_DIR=\"$EVIDENCE\"\n"
                    "KILL_REQUESTED_UNIX_MS=1700000000000\n"
                    "json_integer() { printf '1700000100000\\n'; }\n"
                    "device_unix_ms() { printf '1700000000000\\n'; }\n"
                    "capture_scheduler_environment() { : >\"$CAPTURED\"; return 74; }\n"
                    "require_scheduler_environment_ready() { : >\"$READY\"; return 0; }\n"
                    "wait_for_new_pid() {"
                    + wait
                    + "\n}\n"
                    "wait_for_new_pid 123\n",
                ],
                env={
                    **os.environ,
                    "CAPTURED": str(captured),
                    "READY": str(ready),
                    "EVIDENCE": directory,
                },
                capture_output=True,
                text=True,
                check=False,
            )
            self.assertEqual(74, result.returncode, result.stderr)
            self.assertTrue(captured.is_file())
            self.assertFalse(ready.exists())
            self.assertNotIn(
                "Timed out waiting for an autonomous recovery PID",
                result.stderr,
            )

    def test_cleanup_requires_process_service_and_jobs_to_be_absent(self) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        cleanup = shell_function(source, "cleanup_service")
        for marker in (
            'pidof "$PACKAGE_NAME"',
            "capture_bounded_exit_adb_shell",
            "capture_bounded_exit_jobscheduler",
            'cleanup-services.txt',
            'cleanup-jobscheduler.txt',
            'cleanup-jobscheduler-contract.txt',
        ):
            self.assertIn(marker, cleanup)
        self.assertLess(cleanup.index('pm clear "$PACKAGE_NAME"'), cleanup.index("pidof"))
        self.assertLess(cleanup.index("pidof"), cleanup.index("cleanup-services.txt"))
        self.assertLess(
            cleanup.index("cleanup-services.txt"),
            cleanup.index("cleanup-jobscheduler.txt"),
        )

        validator = shell_embedded_python(source, "cleanup_service")
        clean = """\
netpilot_app_uid=10123
Registered jobs:
Pending queue:
Active jobs:
Idle contexts (1):
"""
        registered = clean.replace(
            "Pending queue:",
            "  JOB #u0a123/42: app.netpilot.android/"
            ".AndroidPlatformDurableRecoveryDeadlineJobServiceA\nPending queue:",
        )
        active = clean.replace(
            "Active jobs:",
            "Active jobs:\n"
            "  #u0a123/42 from app.netpilot.android: "
            "app.netpilot.android/.AndroidPlatformDurableRecoveryDeadlineJobServiceA",
        )
        with tempfile.TemporaryDirectory() as directory:
            temporary = Path(directory)
            for name, value, expected in (
                ("clean", clean, 0),
                ("registered", registered, 1),
                ("active", active, 1),
                ("other_registered", registered.replace("app.netpilot.android/.",
                    "app.netpilot.android.foldcheck/app.netpilot.android."), 0),
                ("other_active", active.replace("app.netpilot.android:", "app.netpilot.android.foldcheck:")
                    .replace("app.netpilot.android/.", "app.netpilot.android.foldcheck/app.netpilot.android."), 0),
            ):
                path = temporary / f"{name}.txt"
                path.write_text(value, encoding="utf-8")
                completed = subprocess.run(
                    [
                        "python3",
                        "-c",
                        validator,
                        str(path),
                        "app.netpilot.android",
                        "35",
                    ],
                    capture_output=True,
                    text=True,
                    check=False,
                )
                self.assertEqual(expected, completed.returncode, completed.stderr)

        legacy_clean = """\
netpilot_app_uid=10123
Registered jobs:
Pending queue:
Active jobs:
Concurrency:
"""
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "api29-clean.txt"
            path.write_text(legacy_clean, encoding="utf-8")
            completed = subprocess.run(
                [
                    "python3",
                    "-c",
                    validator,
                    str(path),
                    "app.netpilot.android",
                    "29",
                ],
                capture_output=True,
                text=True,
                check=False,
            )
            self.assertEqual(0, completed.returncode, completed.stderr)

    def test_build_path_uses_ordered_main_then_test_installer(self) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        main = source.split("pick_device\n", 1)[1]
        installer = main.index('run_logged install-debug-test "$INSTALL_DEBUG_TEST"')
        app_verify = main.index("run_logged verify-installed-debug-apk")
        self.assertLess(installer, app_verify)
        install = main[installer:app_verify]
        install_arguments = main.split("install_arguments=(", 1)[1].split(")", 1)[0]
        self.assertIn('--serial "$ADB_SERIAL"', install_arguments)
        self.assertIn('--aar-abi "$aar_abi"', install_arguments)
        self.assertIn('--target-platform "$flutter_target"', install_arguments)
        self.assertIn('"${install_arguments[@]}"', install)
        self.assertIn("install_arguments+=(--split-per-abi)", source)
        self.assertNotIn("installDebug installDebugAndroidTest", source)

    def test_gate_hash_verifies_both_installed_apks_before_destructive_reset(
        self,
    ) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        self.assertIn(
            'DEBUG_X64_APK="$REPO_ROOT/ui/flutter/build/app/outputs/apk/debug/app-debug.apk"',
            source,
        )
        self.assertIn(
            'DEBUG_ARM64_APK="$REPO_ROOT/ui/flutter/build/app/outputs/apk/debug/'
            'app-arm64-v8a-debug.apk"',
            source,
        )
        self.assertIn(
            '"$REPO_ROOT/ui/flutter/build/app/outputs/apk/androidTest/debug/'
            'app-debug-androidTest.apk"',
            source,
        )
        main = source.split("pick_device\n", 1)[1]
        build_end = main.index("fi\n\nrun_logged verify-current-build-evidence")
        source_verify = main.index("run_logged verify-current-build-evidence")
        app_verify = main.index("run_logged verify-installed-debug-apk")
        test_verify = main.index("run_logged verify-installed-debug-android-test-apk")
        package_probe = main.index('if ! adb_shell pm path "$PACKAGE_NAME"')
        destructive_reset = main.index('adb_shell pm clear "$PACKAGE_NAME"')
        self.assertLess(build_end, source_verify)
        self.assertLess(source_verify, app_verify)
        self.assertLess(app_verify, test_verify)
        self.assertLess(test_verify, package_probe)
        self.assertLess(package_probe, destructive_reset)
        source_verification = main[source_verify:app_verify]
        self.assertIn('"$BUILD_EVIDENCE_TOOL"', source_verification)
        self.assertIn('"${build_evidence_arguments[@]}"', source_verification)
        verification = main[app_verify:package_probe]
        self.assertEqual(2, verification.count('"$INSTALLED_APK_CONTRACT"'))
        self.assertIn('--package "$PACKAGE_NAME"', verification)
        self.assertIn('--package "$TEST_PACKAGE_NAME"', verification)
        self.assertIn('--out "$OUT_DIR/installed-app-apk.txt"', verification)
        self.assertIn('--out "$OUT_DIR/installed-android-test-apk.txt"', verification)

    def test_arm64_gate_uses_the_split_apk_as_the_installed_artifact(self) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        arm64 = source.split("arm64-v8a)", 1)[1].split(";;", 1)[0]
        self.assertIn('debug_apk="$DEBUG_ARM64_APK"', arm64)
        self.assertIn("split_per_abi=1", arm64)
        app_verification = source.split(
            "run_logged verify-installed-debug-apk", 1
        )[1].split("run_logged verify-installed-debug-android-test-apk", 1)[0]
        self.assertIn('--apk "$debug_apk"', app_verification)

    def test_destructive_prerequisites_fail_closed_on_oem_clear_or_appop_failure(self) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        reset = source.split(
            'log "Resetting destructive test authority and Android process state"',
            1,
        )[1].split('log "Seeding persisted Core profile/runtime data', 1)[0]
        self.assertEqual(2, reset.count('grep -qxF "Success"'))
        self.assertIn("verify the device's USB-debugging security controls", reset)
        self.assertIn('appops set "$PACKAGE_NAME" ACTIVATE_VPN allow', reset)
        self.assertIn('appops get "$PACKAGE_NAME" ACTIVATE_VPN', reset)
        self.assertIn("ACTIVATE_VPN:[[:space:]]*allow", reset)
        self.assertNotIn("|| true", reset)

    def test_scheduler_environment_contract_uses_android_or_app_specific_thermal_blocks(
        self,
    ) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        validator = shell_embedded_python(source, "require_scheduler_environment_ready")
        ready_jobs = (
            "netpilot_app_uid=10559\n"
            "  JOB #u0a440/1: abc app.netpilot.android/.Recovery\n"
            "    Restricted due to: none.\n"
            "  JobScheduler.Temperature mTemperatureAllowtrue\n"
            "Pending queue:\n"
            "  None\n"
            "Active jobs:\n"
            "  N/A\n"
            "Idle contexts (0):\n"
        )
        cases = (
            ("ready", ready_jobs, "Thermal Status: 1\n", 0, "scheduler_environment=ready"),
            (
                "oem-global-advisory",
                ready_jobs.replace("mTemperatureAllowtrue", "mTemperatureAllowfalse"),
                "Thermal Status: 1\n",
                0,
                "scheduler_environment_warning=oem_jobscheduler_temperature_disallowed",
            ),
            (
                "android-moderate",
                ready_jobs,
                "Thermal Status: 2\n",
                1,
                "scheduler_environment=blocked",
            ),
            (
                "netpilot-job",
                ready_jobs.replace(
                    "Restricted due to: none.",
                    "Restricted due to: thermal.",
                ),
                "Thermal Status: 0\n",
                1,
                "scheduler_environment=blocked",
            ),
            (
                "incomplete-jobscheduler",
                "netpilot_app_uid=10559\nadb: incomplete output\n",
                "Thermal Status: 0\n",
                2,
                "scheduler_environment=evidence_invalid",
            ),
            (
                "incomplete-thermal",
                ready_jobs,
                "thermalservice: unavailable\n",
                2,
                "scheduler_environment=evidence_invalid",
            ),
        )
        with tempfile.TemporaryDirectory() as directory:
            temporary = Path(directory)
            for name, jobs, thermal, expected, expected_output in cases:
                jobs_path = temporary / f"{name}-jobs.txt"
                thermal_path = temporary / f"{name}-thermal.txt"
                jobs_path.write_text(jobs, encoding="utf-8")
                thermal_path.write_text(thermal, encoding="utf-8")
                result = subprocess.run(
                    [
                        "python3",
                        "-c",
                        validator,
                        str(jobs_path),
                        str(thermal_path),
                        "app.netpilot.android",
                        "35",
                    ],
                    capture_output=True,
                    text=True,
                    check=False,
                )
                self.assertEqual(expected, result.returncode, f"{name}: {result.stdout}")
                self.assertIn(expected_output, result.stdout, name)

    def test_kill_boundary_thermal_contract_allows_status_two_but_blocks_severe_or_app_restriction(
        self,
    ) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        wrapper = shell_function(source, "require_kill_boundary_thermal_ready")
        self.assertIn("environment_blocked_thermal=true:", wrapper)
        validator = shell_embedded_python(source, "require_kill_boundary_thermal_ready")
        ready_jobs = (
            "netpilot_app_uid=10559\n"
            "  JOB #u0a440/1: abc app.netpilot.android/.Recovery\n"
            "    Restricted due to: none.\n"
            "  JobScheduler.Temperature mTemperatureAllowfalse\n"
            "Pending queue:\n"
            "  None\n"
            "Active jobs:\n"
            "  N/A\n"
            "Idle contexts (0):\n"
        )
        unrelated_restriction = (
            "  JOB #u0a441/2: abc example.other/.Recovery\n"
            "    Restricted due to: thermal.\n"
        )
        cases = (
            ("status-two", ready_jobs, "Thermal Status: 2\n", 0, "false"),
            ("severe", ready_jobs, "Thermal Status: 3\n", 1, "true"),
            (
                "netpilot-job",
                ready_jobs.replace(
                    "Restricted due to: none.",
                    "Restricted due to: thermal.",
                ),
                "Thermal Status: 0\n",
                1,
                "true",
            ),
            (
                "unrelated-job",
                ready_jobs + unrelated_restriction,
                "Thermal Status: 0\n",
                0,
                "false",
            ),
            (
                "incomplete-jobscheduler",
                "netpilot_app_uid=10559\nadb: incomplete output\n",
                "Thermal Status: 0\n",
                2,
                "unknown",
            ),
            (
                "incomplete-thermal",
                ready_jobs,
                "thermalservice: unavailable\n",
                2,
                "unknown",
            ),
        )
        with tempfile.TemporaryDirectory() as directory:
            temporary = Path(directory)
            for name, jobs, thermal, expected, blocked in cases:
                jobs_path = temporary / f"{name}-jobs.txt"
                thermal_path = temporary / f"{name}-thermal.txt"
                jobs_path.write_text(jobs, encoding="utf-8")
                thermal_path.write_text(thermal, encoding="utf-8")
                result = subprocess.run(
                    [
                        "python3",
                        "-c",
                        validator,
                        str(jobs_path),
                        str(thermal_path),
                        "app.netpilot.android",
                        "35",
                    ],
                    capture_output=True,
                    text=True,
                    check=False,
                )
                self.assertEqual(expected, result.returncode, f"{name}: {result.stdout}")
                if blocked == "unknown":
                    self.assertIn("environment_evidence=evidence_invalid", result.stdout)
                else:
                    self.assertIn(
                        f"environment_blocked_thermal={blocked}",
                        result.stdout,
                    )

    def test_api29_scheduler_and_thermal_evidence_requires_legacy_cross_check(
        self,
    ) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        scheduler_validator = shell_embedded_python(
            source,
            "require_scheduler_environment_ready",
        )
        kill_validator = shell_embedded_python(
            source,
            "require_kill_boundary_thermal_ready",
        )
        jobs = (
            "netpilot_app_uid=10135\n"
            "  JOB #u0a135/1: abc app.netpilot.android/.Recovery\n"
            "    Restricted due to: none.\n"
            "    In thermal throttling?: false\n"
            "Pending queue:\n"
            "Active jobs:\n"
            "Concurrency:\n"
        )
        with tempfile.TemporaryDirectory() as directory:
            root_path = Path(directory)
            thermal = root_path / "thermal.txt"
            thermal.write_text("Thermal Status: -2147483648\n", encoding="utf-8")
            cases = (
                (
                    "safe",
                    jobs,
                    0,
                    "scheduler_environment_warning="
                    "android_thermal_status_unavailable_api29",
                ),
                (
                    "throttled",
                    jobs.replace(
                        "In thermal throttling?: false",
                        "In thermal throttling?: true",
                    ),
                    1,
                    "api29_jobscheduler_thermal_throttling",
                ),
                (
                    "missing-cross-check",
                    jobs.replace("    In thermal throttling?: false\n", ""),
                    2,
                    "api29_jobscheduler_thermal_state_not_proven_safe",
                ),
            )
            for name, jobs_text, expected, marker in cases:
                jobs_path = root_path / f"{name}-jobs.txt"
                jobs_path.write_text(jobs_text, encoding="utf-8")
                scheduler = subprocess.run(
                    [
                        "python3",
                        "-c",
                        scheduler_validator,
                        str(jobs_path),
                        str(thermal),
                        "app.netpilot.android",
                        "29",
                    ],
                    capture_output=True,
                    text=True,
                    check=False,
                )
                self.assertEqual(expected, scheduler.returncode, scheduler.stdout)
                self.assertIn(marker, scheduler.stdout)

            safe_jobs = root_path / "safe-jobs.txt"
            safe_jobs.write_text(jobs, encoding="utf-8")
            kill = subprocess.run(
                [
                    "python3",
                    "-c",
                    kill_validator,
                    str(safe_jobs),
                    str(thermal),
                    "app.netpilot.android",
                    "29",
                ],
                capture_output=True,
                text=True,
                check=False,
            )
            self.assertEqual(0, kill.returncode, kill.stdout)
            self.assertIn("environment_blocked_thermal=false", kill.stdout)

        execution = source.split("pick_device\n", 1)[1]
        ordered = (
            'capture_scheduler_environment "kill-boundary"',
            'require_kill_boundary_thermal_ready "kill-boundary"',
            'require_pid_live_unstopped_snapshot \\\n'
            '    "$OLD_PID" \\\n'
            '    "$OUT_DIR/old-process-state-at-kill-boundary.txt"',
            'require_process_kill_broadcast "$OLD_PID" '
            '"$OUT_DIR/kill-old-process-broadcast.log"',
        )
        positions = [execution.index(marker) for marker in ordered]
        self.assertEqual(positions, sorted(positions))

    def test_scheduler_environment_wrappers_propagate_evidence_invalid_status(
        self,
    ) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        cases = (
            (
                "require_scheduler_environment_ready",
                "scheduler-environment-invalid.txt",
                "scheduler_environment=evidence_invalid",
            ),
            (
                "require_kill_boundary_thermal_ready",
                "environment-invalid.txt",
                "environment_evidence=evidence_invalid",
            ),
        )
        for function_name, result_name, expected in cases:
            with self.subTest(function_name=function_name):
                function_source = shell_function(source, function_name)
                with tempfile.TemporaryDirectory() as directory:
                    evidence = Path(directory)
                    (evidence / "jobscheduler-invalid.txt").write_text(
                        "netpilot_app_uid=10559\nadb: incomplete output\n",
                        encoding="utf-8",
                    )
                    (evidence / "thermal-invalid.txt").write_text(
                        "thermalservice: unavailable\n",
                        encoding="utf-8",
                    )
                    result = subprocess.run(
                        [
                            "bash",
                            "-c",
                            "set -uo pipefail\n"
                            "PACKAGE_NAME=app.netpilot.android\n"
                            + f"{function_name}() {{"
                            + function_source
                            + "\n}\n"
                            + f"{function_name} invalid\n",
                        ],
                        env={**os.environ, "OUT_DIR": directory},
                        capture_output=True,
                        text=True,
                        check=False,
                    )
                    self.assertEqual(2, result.returncode, result.stderr)
                    self.assertIn(
                        expected,
                        (evidence / result_name).read_text(encoding="utf-8"),
                    )

    def test_kill_boundary_revalidates_live_unstopped_state_and_persists_the_snapshot(
        self,
    ) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        body = shell_function(source, "require_pid_live_unstopped_snapshot")
        self.assertIn('cat "/proc/$pid/status"', body)
        self.assertIn('"$state" == "T" || "$state" == "t"', body)
        self.assertIn('"$state" == "Z" || "$state" == "X" || "$state" == "x"', body)
        self.assertIn('"$uid_real" != "$APP_UID"', body)
        function_source = "require_pid_live_unstopped_snapshot() {" + body + "\n}\n"

        with tempfile.TemporaryDirectory() as directory:
            for state, expected_status in (
                ("S", 0),
                ("R", 0),
                ("D", 0),
                ("T", 1),
                ("t", 1),
                ("Z", 1),
                ("X", 1),
                ("x", 1),
                ("", 1),
            ):
                destination = Path(directory) / f"state-{state or 'missing'}.txt"
                result = subprocess.run(
                    [
                        "bash",
                        "-c",
                        'adb_shell() { printf "Name:\\tnetpilot\\n"; '
                        'if [[ -n "$STATE" ]]; then '
                        'printf "State:\\t%s (test)\\n" "$STATE"; fi; '
                        'printf "Uid:\\t10123\\t10123\\t10123\\t10123\\n"; }\n'
                        "PACKAGE_NAME=app.netpilot.android\nAPP_UID=10123\n"
                        + function_source
                        + 'require_pid_live_unstopped_snapshot 123 "$OUTPUT"',
                    ],
                    env={"STATE": state, "OUTPUT": str(destination)},
                    capture_output=True,
                    text=True,
                    check=False,
                )
                self.assertEqual(expected_status, result.returncode, result.stderr)
                self.assertTrue(destination.is_file())
                self.assertIn(f"observed_process_state={state or 'missing'}", destination.read_text())

            destination = Path(directory) / "wrong-uid.txt"
            wrong_uid = subprocess.run(
                [
                    "bash",
                    "-c",
                    'adb_shell() { printf "State:\\tS (sleeping)\\n"; '
                    'printf "Uid:\\t10124\\t10124\\t10124\\t10124\\n"; }\n'
                    "PACKAGE_NAME=app.netpilot.android\nAPP_UID=10123\n"
                    + function_source
                    + 'require_pid_live_unstopped_snapshot 123 "$OUTPUT"',
                ],
                env={"OUTPUT": str(destination)},
                capture_output=True,
                text=True,
                check=False,
            )
            self.assertEqual(1, wrong_uid.returncode, wrong_uid.stderr)
            self.assertIn("not owned exclusively", wrong_uid.stderr)

    def test_exact_kill_uses_independent_same_app_process_after_pid_revalidation(
        self,
    ) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        body = shell_function(source, "require_process_kill_broadcast")
        self.assertIn('require_old_pid_unchanged "$pid"', body)
        self.assertIn('"$KILL_RECEIVER_COMPONENT"', body)
        self.assertIn('--ei netpilot_old_pid "$pid"', body)
        self.assertNotIn("run-as", body)
        function_source = "require_process_kill_broadcast() {" + body + "\n}\n"

        with tempfile.TemporaryDirectory() as directory:
            destination = Path(directory) / "kill-broadcast.log"
            result = subprocess.run(
                [
                    "bash",
                    "-c",
                    "set -uo pipefail\n"
                    "require_old_pid_unchanged() { "
                    '[[ "$1" == "123" ]]; }\n'
                    "adb_shell() { "
                    "printf 'Broadcast completed: result=-1, "
                    'data="native_runtime_process_death_killed"\\n\'; }\n'
                    "KILL_ACTION=app.netpilot.android.DEBUG_NATIVE_RUNTIME_PROCESS_DEATH_KILL\n"
                    "KILL_RECEIVER_COMPONENT=app.netpilot.android/.NativeRuntimeProcessDeathKillReceiver\n"
                    + function_source
                    + 'require_process_kill_broadcast 123 "$OUTPUT"',
                ],
                env={"OUTPUT": str(destination)},
                capture_output=True,
                text=True,
                check=False,
            )
            self.assertEqual(0, result.returncode, result.stderr)
            self.assertIn(
                'data="native_runtime_process_death_killed"',
                destination.read_text(encoding="utf-8"),
            )

            invalid = subprocess.run(
                [
                    "bash",
                    "-c",
                    "KILL_ACTION=unused\nKILL_RECEIVER_COMPONENT=unused\n"
                    + function_source
                    + 'require_process_kill_broadcast invalid "$OUTPUT"',
                ],
                env={"OUTPUT": str(destination)},
                capture_output=True,
                text=True,
                check=False,
            )
            self.assertEqual(2, invalid.returncode)

    def test_gate_captures_continuous_process_and_deadline_evidence(self) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        continuous = shell_function(source, "start_continuous_process_evidence")
        observation = shell_function(source, "start_continuous_evidence_observation")
        freeze = shell_function(source, "freeze_continuous_process_evidence")
        wait = shell_function(source, "wait_for_new_pid")
        on_exit = source.split("on_exit() {", 1)[1].split("trap on_exit EXIT", 1)[0]
        execution = source.split("pick_device\n", 1)[1]

        self.assertIn("STICKY_COMPATIBILITY_RECOVERY_TIMEOUT_SECONDS=180", source)
        self.assertIn(
            'RECOVERY_TIMEOUT_SECONDS="${RECOVERY_TIMEOUT_SECONDS:-180}"',
            source,
        )
        self.assertIn(
            "RECOVERY_TIMEOUT_SECONDS < "
            "STICKY_COMPATIBILITY_RECOVERY_TIMEOUT_SECONDS",
            source,
        )
        self.assertIn("continuous-filtered-logcat.txt", continuous)
        self.assertIn("process-timeline.txt", continuous)
        self.assertIn("set -o pipefail", continuous)
        self.assertIn(
            "observed_unix_ms=%s clock_status=%s pidof=%s pidof_status=%s",
            continuous,
        )
        self.assertIn("ps -A -o USER,PID,PPID,STAT,NAME", continuous)
        self.assertIn('printf "ps_status=%s\\n"', continuous)
        self.assertIn("sleep 0.25", continuous)
        self.assertIn("emit_continuous_evidence_heartbeat start", observation)
        self.assertLess(
            observation.index("emit_continuous_evidence_heartbeat start"),
            observation.index("CONTINUOUS_EVIDENCE_START_OBSERVED=1"),
        )
        logcat_alive = freeze.index('kill -0 "$CONTINUOUS_LOGCAT_PID"')
        timeline_alive = freeze.index('kill -0 "$PID_TIMELINE_PID"')
        end_heartbeat = freeze.index("emit_continuous_evidence_heartbeat end")
        stop_collectors = freeze.index("stop_continuous_process_evidence")
        observation_end = freeze.index('observation_end_unix_ms="$(device_unix_ms)"')
        health = freeze.index('>"$OUT_DIR/continuous-evidence-health.txt"')
        self.assertLess(logcat_alive, end_heartbeat)
        self.assertLess(timeline_alive, end_heartbeat)
        self.assertLess(end_heartbeat, stop_collectors)
        self.assertLess(stop_collectors, observation_end)
        self.assertLess(observation_end, health)
        for field in (
            "schema=netpilot.android-continuous-process-evidence.v1",
            "continuous_evidence_token=%s",
            "continuous_logcat_alive_before_stop=true",
            "continuous_process_timeline_alive_before_stop=true",
            "continuous_evidence_start_heartbeat_observed=true",
            "continuous_evidence_end_heartbeat_observed=true",
            "continuous_evidence_observation_end_unix_ms=%s",
        ):
            self.assertIn(field, freeze)
        self.assertIn("capture_recovery_wait_checkpoint 20", wait)
        self.assertIn("capture_recovery_wait_checkpoint 40", wait)
        self.assertIn(
            'capture_recovery_wait_checkpoint "$RECOVERY_TIMEOUT_SECONDS"',
            wait,
        )
        final_capture = wait.index(
            'capture_recovery_wait_checkpoint "$RECOVERY_TIMEOUT_SECONDS"'
        )
        final_checkpoints = [
            wait.index(f'"$OUT_DIR/recovery-wait-final-{kind}.txt"')
            for kind in ("services", "package", "thermal", "jobscheduler")
        ]
        scheduler_capture = wait.index(
            'capture_scheduler_environment "recovery-timeout"'
        )
        scheduler_ready = wait.index(
            'require_scheduler_environment_ready "recovery-timeout"'
        )
        freeze_evidence = wait.index("freeze_continuous_process_evidence")
        classifier = wait.index('"$STICKY_REDELIVERY_COMPATIBILITY_CONTRACT"')
        self.assertEqual(
            [
                final_capture,
                *final_checkpoints,
                scheduler_capture,
                scheduler_ready,
                freeze_evidence,
                classifier,
            ],
            sorted(
                [
                    final_capture,
                    *final_checkpoints,
                    scheduler_capture,
                    scheduler_ready,
                    freeze_evidence,
                    classifier,
                ]
            ),
        )
        self.assertIn(
            'if [[ "$WAKE_EVIDENCE_MODE" == '
            '"$STICKY_AUTHORITY_WAKE_EVIDENCE_MODE" ]]',
            wait,
        )
        self.assertIn(
            'python3 \\\n'
            '            "$STICKY_REDELIVERY_COMPATIBILITY_CONTRACT"',
            wait,
        )
        self.assertIn("--minimum-absence-ms", wait)
        self.assertIn('>"$OUT_DIR/sticky-redelivery-compatibility.txt"', wait)
        self.assertIn("return 75", wait)
        self.assertIn("sleep 0.2", wait)
        self.assertIn('capture_scheduler_environment "recovery-timeout"', wait)
        self.assertIn('require_scheduler_environment_ready "recovery-timeout"', wait)
        self.assertIn("stop_continuous_process_evidence", on_exit)
        current_user = execution.index(
            'current_android_user="$(adb_shell am get-current-user'
        )
        destructive_reset = execution.index('adb_shell pm clear "$PACKAGE_NAME"')
        self.assertIn(
            '>"$OUT_DIR/current-android-user.txt"',
            execution[current_user:destructive_reset],
        )
        self.assertIn(
            'if [[ "$current_android_user" != "0" ]]',
            execution[current_user:destructive_reset],
        )
        self.assertLess(current_user, destructive_reset)
        self.assertLess(
            execution.index("require_scheduler_environment_ready \"preflight\""),
            execution.index('adb_shell pm clear "$PACKAGE_NAME"'),
        )
        self.assertLess(
            execution.index('adb_device logcat -c'),
            execution.index("start_continuous_process_evidence"),
        )
        self.assertLess(
            execution.index('capture_jobscheduler "$OUT_DIR/jobscheduler-before-kill.txt"'),
            execution.index('require_scheduler_environment_ready "before-kill"'),
        )
        self.assertLess(
            execution.index('require_scheduler_environment_ready "before-kill"'),
            execution.index('log "Killing repository-fenced live old process'),
        )

    def test_workmanager_pid_wait_stops_at_old_lease_and_classifies_at_cutoff(
        self,
    ) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        wait = shell_function(source, "wait_for_new_pid")
        compatibility = shell_function(
            source,
            "write_workmanager_redispatch_compatibility_unavailable",
        )
        with tempfile.TemporaryDirectory() as directory:
            slept = Path(directory) / "slept.txt"
            result = subprocess.run(
                [
                    "bash",
                    "-c",
                    "set -uo pipefail\n"
                    "PACKAGE_PID=\n"
                    "NEW_PID=\n"
                    "NEW_PID_OBSERVED_UNIX_MS=\n"
                    "RECOVERY_TIMEOUT_SECONDS=5\n"
                    "ADB_TRANSPORT_UNAVAILABLE_STATUS=74\n"
                    "WORKMANAGER_COMPATIBILITY_EXIT_STATUS=76\n"
                    "WAKE_EVIDENCE_MODE=workmanager_persistent\n"
                    "WORKMANAGER_WAKE_EVIDENCE_MODE=workmanager_persistent\n"
                    "STICKY_AUTHORITY_WAKE_EVIDENCE_MODE=sticky_authority_recovery\n"
                    "FORCE_WORKMANAGER_FALLBACK=1\n"
                    "KILL_REQUESTED_UNIX_MS=1700000000000\n"
                    "SECONDS=100\n"
                    "capture_single_package_pid_allow_absent() { PACKAGE_PID=; }\n"
                    "capture_recovery_wait_checkpoint() { return 91; }\n"
                    "capture_scheduler_environment() { return 0; }\n"
                    "require_scheduler_environment_ready() { "
                    "printf 'scheduler_environment=ready\\n' "
                    ">\"$OUT_DIR/scheduler-environment-recovery-timeout.txt\"; }\n"
                    "json_integer() { printf '1700000000000\\n'; }\n"
                    "device_unix_ms() { printf '1700000000000\\n'; }\n"
                    "sleep() { printf 'slept\\n' >>\"$SLEPT\"; "
                    "SECONDS=$((SECONDS + 1)); }\n"
                    "write_workmanager_redispatch_compatibility_unavailable() {"
                    + compatibility
                    + "\n}\n"
                    "wait_for_new_pid() {"
                    + wait
                    + "\n}\n"
                    "wait_for_new_pid 123\n",
                ],
                env={
                    **os.environ,
                    "OUT_DIR": directory,
                    "SLEPT": str(slept),
                },
                capture_output=True,
                text=True,
                check=False,
            )
            self.assertEqual(76, result.returncode, result.stderr)
            self.assertFalse(slept.exists(), result.stderr)
            cutoff = Path(directory) / "recovery-wait-cutoff.txt"
            self.assertTrue(cutoff.is_file())
            values = dict(
                line.split("=", 1)
                for line in cutoff.read_text(encoding="utf-8").splitlines()
            )
            self.assertEqual(
                "netpilot.android-autonomous-recovery-cutoff.v1",
                values["schema"],
            )
            self.assertEqual("old_lease_deadline", values["recovery_wait_cutoff_kind"])
            self.assertEqual(
                "1700000000000",
                values["old_lease_until_unix_ms"],
            )
            self.assertEqual("no_fresh_pid", values["recovery_wait_result"])
            self.assertEqual(
                "autonomous_recovery_missing",
                values["recovery_wait_classification"],
            )
            self.assertEqual(
                [
                    "schema=netpilot.android-workmanager-redispatch-compatibility.v1",
                    "android_workmanager_redispatch_compatibility="
                    "oem_redispatch_unavailable",
                    "android_workmanager_redispatch_product_gate=not_failed",
                ],
                (
                    Path(directory) / "workmanager-redispatch-compatibility.txt"
                ).read_text(encoding="utf-8").splitlines(),
            )

    def test_workmanager_compatibility_classifier_rejects_non_exact_cutoff(
        self,
    ) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        compatibility = shell_function(
            source,
            "write_workmanager_redispatch_compatibility_unavailable",
        )
        exact_cutoff = [
            "schema=netpilot.android-autonomous-recovery-cutoff.v1",
            "wake_evidence_mode=workmanager_persistent",
            "recovery_wait_cutoff_kind=old_lease_deadline",
            "recovery_wait_cutoff_unix_ms=1700000005000",
            "recovery_wait_cutoff_observed_unix_ms=1700000005001",
            "old_lease_until_unix_ms=1700000005000",
            "recovery_wait_result=no_fresh_pid",
            "recovery_wait_classification=autonomous_recovery_missing",
        ]
        cases = (
            (
                "exact-ready",
                exact_cutoff,
                ["scheduler_environment=ready"],
                0,
            ),
            (
                "direct-mode",
                [
                    *exact_cutoff[:1],
                    "wake_evidence_mode=direct_deadline_isolated",
                    *exact_cutoff[2:],
                ],
                ["scheduler_environment=ready"],
                1,
            ),
            (
                "environment-blocked",
                exact_cutoff,
                [
                    "scheduler_environment=blocked",
                    "scheduler_environment_kind=thermal",
                ],
                1,
            ),
            (
                "evidence-invalid",
                [
                    *exact_cutoff[:-1],
                    "recovery_wait_classification=evidence_invalid",
                ],
                ["scheduler_environment=ready"],
                1,
            ),
            (
                "late-pid",
                [
                    *exact_cutoff[:6],
                    "recovery_wait_result=late_fresh_pid",
                    "recovery_wait_late_pid=456",
                    exact_cutoff[-1],
                ],
                ["scheduler_environment=ready"],
                1,
            ),
            (
                "cutoff-not-reached",
                [
                    *exact_cutoff[:4],
                    "recovery_wait_cutoff_observed_unix_ms=1700000004999",
                    *exact_cutoff[5:],
                ],
                ["scheduler_environment=ready"],
                1,
            ),
        )
        with tempfile.TemporaryDirectory() as directory:
            temporary = Path(directory)
            for name, cutoff_lines, environment_lines, expected_status in cases:
                with self.subTest(name=name):
                    evidence = temporary / name
                    evidence.mkdir()
                    (evidence / "recovery-wait-cutoff.txt").write_text(
                        "\n".join(cutoff_lines) + "\n",
                        encoding="utf-8",
                    )
                    (evidence / "scheduler-environment-recovery-timeout.txt").write_text(
                        "\n".join(environment_lines) + "\n",
                        encoding="utf-8",
                    )
                    result = subprocess.run(
                        [
                            "bash",
                            "-c",
                            "set -uo pipefail\n"
                            "FORCE_WORKMANAGER_FALLBACK=1\n"
                            "WAKE_EVIDENCE_MODE=workmanager_persistent\n"
                            "WORKMANAGER_WAKE_EVIDENCE_MODE=workmanager_persistent\n"
                            "write_workmanager_redispatch_compatibility_unavailable() {"
                            + compatibility
                            + "\n}\n"
                            "write_workmanager_redispatch_compatibility_unavailable\n",
                        ],
                        env={**os.environ, "OUT_DIR": str(evidence)},
                        text=True,
                        stdout=subprocess.PIPE,
                        stderr=subprocess.PIPE,
                        check=False,
                    )
                    self.assertEqual(expected_status, result.returncode, result.stderr)
                    classification = (
                        evidence / "workmanager-redispatch-compatibility.txt"
                    )
                    self.assertEqual(expected_status == 0, classification.is_file())

    def test_sticky_timeout_below_the_compatibility_window_fails_before_adb(
        self,
    ) -> None:
        root = Path(__file__).resolve().parents[2]
        script = root / "scripts/android-native-runtime-process-death-gate.sh"
        with tempfile.TemporaryDirectory() as directory:
            temporary = Path(directory)
            sdk = temporary / "synthetic-sdk"
            platform_tools = sdk / "platform-tools"
            platform_tools.mkdir(parents=True)
            marker = temporary / "adb-was-called"
            fake_adb = platform_tools / "adb"
            fake_adb.write_text(
                '#!/bin/sh\nprintf called >> "$NETPILOT_TEST_ADB_MARKER"\nexit 97\n',
                encoding="utf-8",
            )
            fake_adb.chmod(0o755)
            evidence = temporary / "evidence"
            result = subprocess.run(
                [
                    "bash",
                    str(script),
                    "--serial",
                    "must-not-be-contacted",
                    "--destructive-test-device",
                    "must-not-be-contacted",
                    "--out",
                    str(evidence),
                    "--skip-build",
                    "--sticky-authority-recovery",
                    "--recovery-timeout",
                    "179",
                ],
                cwd=root,
                env={
                    **os.environ,
                    "ANDROID_HOME": str(sdk),
                    "ANDROID_SDK_ROOT": str(sdk),
                    "ANDROID_NDK_HOME": str(temporary / "no-ndk"),
                    "FLUTTER_HOME": str(temporary / "no-flutter"),
                    "NETPILOT_TOOLCHAINS": str(temporary / "no-toolchains"),
                    "NETPILOT_TEST_ADB_MARKER": str(marker),
                },
                text=True,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                check=False,
            )
            self.assertFalse(marker.exists(), "invalid timeout must not invoke even synthetic adb")
            self.assertFalse(evidence.exists(), "invalid timeout must fail before creating evidence")
        self.assertEqual(2, result.returncode)
        self.assertIn(
            "requires a recovery timeout of at least 180s",
            result.stderr,
        )
        self.assertNotIn("must-not-be-contacted", result.stdout)

    def test_default_exit_clears_durable_state_and_surfaces_cleanup_failure(self) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        cleanup = source.split("cleanup_service() {", 1)[1].split("on_exit() {", 1)[0]
        self.assertIn('am broadcast -W -a "$CLEANUP_ACTION"', cleanup)
        self.assertIn("capture_bounded_exit_adb_shell", cleanup)
        self.assertIn('am force-stop "$TEST_PACKAGE_NAME"', cleanup)
        self.assertIn('am force-stop "$PACKAGE_NAME"', cleanup)
        self.assertIn('pm clear "$PACKAGE_NAME"', cleanup)
        self.assertIn('pm clear "$TEST_PACKAGE_NAME"', cleanup)
        self.assertEqual(2, cleanup.count('grep -qxF "Success"'))
        self.assertIn('ACTIVATE_VPN default', cleanup)
        on_exit = source.split("on_exit() {", 1)[1].split("trap on_exit EXIT", 1)[0]
        self.assertIn("cleanup_service || cleanup_status=$?", on_exit)
        self.assertIn(
            "cleanup_status != 0 && (status == 0 || status == 75 || status == 76)",
            on_exit,
        )
        self.assertIn('exit "$status"', on_exit)

    def test_shell_quiescence_validator_isolates_competing_wake_sources_by_mode(
        self,
    ) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        # Exercise the real shell argument order and sibling module lookup.
        name = "validate_quiesced_jobscheduler"
        validator = name + "() {" + shell_function(source, name) + '\n}\n' + name + ' "$1"'

        def validate(path, mode, api=35, uid=APP_UID):
            return subprocess.run(
                ["bash", "-euo", "pipefail", "-c", validator, "validator", str(path)],
                cwd=path.parent,
                env={
                    **os.environ,
                    "PACKAGE_NAME": "app.netpilot.android",
                    "WAKE_EVIDENCE_MODE": mode,
                    "device_api": str(api),
                    "OUT_DIR": str(path.parent),
                    "SCRIPT_DIR": str(root / "scripts"),
                    "APP_UID": str(uid),
                },
                capture_output=True,
                text=True,
                check=False,
            )

        def slot(job_id: int, component: str) -> str:
            short = component.replace("/app.netpilot.android.", "/.")
            return (
                f"  JOB #u0a123/{job_id}: abc {short}\n"
                "    Source: uid=u0a123 user=0 pkg=app.netpilot.android\n"
                f"    Service: {component}\n"
            )

        a = slot(DEADLINE_A_JOB_ID, DEADLINE_A_COMPONENT)
        b = slot(DEADLINE_B_JOB_ID, DEADLINE_B_COMPONENT)
        direct = a + b
        other = b.replace("u0a123", "u0a456").replace(
            "app.netpilot.android/.", "app.netpilot.android/app.netpilot.android."
        ).replace("app.netpilot.android/", "app.netpilot.android.other/").replace(
            "pkg=app.netpilot.android", "pkg=app.netpilot.android.other"
        )
        clean = (
            f"netpilot_app_uid={APP_UID}\n"
            + direct
            + "Pending queue:\n"
            + "  None\n\n"
            + "Active jobs:\n"
            + "  None\n\n"
            + "Idle contexts (0):\n"
        )
        active = clean.replace(
            "Active jobs:\n  None\n",
            (
                "Active jobs:\n"
                "  Slot #0(ID=1): abc {androidx.work.systemjobscheduler} #u0a352/4 "
                f"@androidx.work.systemjobscheduler@{WORKMANAGER_COMPONENT}\n"
            ),
        )
        a_only = clean.replace(b, "")
        no_direct = a_only.replace(a, "")
        sticky_active_workmanager = no_direct.replace(
            "Active jobs:\n  None\n",
            (
                "Active jobs:\n"
                "  Slot #0(ID=1): abc {androidx.work.systemjobscheduler} #u0a352/4 "
                f"@androidx.work.systemjobscheduler@{WORKMANAGER_COMPONENT}\n"
            ),
        )
        def work_slot(identifier):
            namespace = "androidx.work.systemjobscheduler"
            return (
                f"  JOB {namespace}:#u0a123/{identifier}: job "
                f"#tag#@{namespace}@{WORKMANAGER_COMPONENT}\n"
                "    Source: uid=u0a123 user=0 pkg=app.netpilot.android\n"
                f"    Service: {WORKMANAGER_COMPONENT}\n"
                "    Extras: mParcelledData.dataSize=248\n"
            )

        workmanager_jobs = work_slot(4) + work_slot(5)
        foreign_work = work_slot(5).replace("u0a123", "u0a456").replace(
            "app.netpilot.android", "other.app.netpilot.android"
        )
        workmanager_isolated = no_direct.replace(
            f"netpilot_app_uid={APP_UID}\n",
            f"netpilot_app_uid={APP_UID}\n" + workmanager_jobs,
        )
        workmanager_with_direct = clean.replace(
            f"netpilot_app_uid={APP_UID}\n",
            f"netpilot_app_uid={APP_UID}\n" + workmanager_jobs,
        )
        workmanager_missing_periodic = workmanager_isolated.replace(work_slot(5), "")
        unrelated_trailing_controller = clean.replace(
            "Pending queue:\n",
            (
                "  JOB #u999a681/67: unrelated "
                "com.tencent.mm/androidx.work.impl.background.systemjob.SystemJobService\n"
                "    Source: uid=u999a681 user=999 pkg=com.tencent.mm\n\n"
                "FlexibilityController:\n"
                f"  observed component={WORKMANAGER_COMPONENT}\n"
                "Pending queue:\n"
            ),
        )
        with tempfile.TemporaryDirectory() as directory:
            temp = Path(directory)
            quiesced = temp / "quiesced.json"
            quiesced.write_text(
                json.dumps(
                    {
                        "workmanager": {
                            "exact_effect_work_infos": [
                                {"uuid": OLD_WORK_UUID, "generation": 0}
                            ],
                            "periodic_safety_net_work_infos": [
                                {"uuid": PERIODIC_WORK_UUID, "generation": 0}
                            ],
                            "required_system_jobs": {
                                "namespace": "androidx.work.systemjobscheduler",
                                "exact": {
                                    "work_uuid": OLD_WORK_UUID,
                                    "generation": 0,
                                    "job_id": 4,
                                },
                                "periodic": {
                                    "work_uuid": PERIODIC_WORK_UUID,
                                    "generation": 0,
                                    "job_id": 5,
                                },
                            },
                        }
                    }
                ),
                encoding="utf-8",
            )
            for name, snapshot, mode, expected in (
                ("direct-clean", clean, DIRECT_DEADLINE_WAKE_EVIDENCE_MODE, 0),
                ("direct-collision", other + clean, DIRECT_DEADLINE_WAKE_EVIDENCE_MODE, 0),
                ("foreign-only", other + no_direct, DIRECT_DEADLINE_WAKE_EVIDENCE_MODE, 1),
                ("foreign-sticky", other + no_direct, STICKY_AUTHORITY_WAKE_EVIDENCE_MODE, 0),
                ("foreign-work", other + workmanager_isolated, WORKMANAGER_WAKE_EVIDENCE_MODE, 0),
                ("duplicate-local", b + clean, DIRECT_DEADLINE_WAKE_EVIDENCE_MODE, 1),
                (
                    "compact-service-cannot-hide-remaining-work",
                    workmanager_isolated.replace("Service: ", "Service:"),
                    STICKY_AUTHORITY_WAKE_EVIDENCE_MODE,
                    1,
                ),
                (
                    "workmanager-other-package",
                    foreign_work + workmanager_isolated,
                    WORKMANAGER_WAKE_EVIDENCE_MODE,
                    0,
                ),
                (
                    "workmanager-other-cannot-replace-periodic",
                    foreign_work + workmanager_missing_periodic,
                    WORKMANAGER_WAKE_EVIDENCE_MODE,
                    1,
                ),
                (
                    "workmanager-wrong-owner",
                    workmanager_isolated.replace("u0a123", "u0a456"),
                    WORKMANAGER_WAKE_EVIDENCE_MODE,
                    1,
                ),
                (
                    "other-pending-component",
                    sticky_active_workmanager.replace("app.netpilot.android/", "other.app.netpilot.android/"),
                    STICKY_AUTHORITY_WAKE_EVIDENCE_MODE,
                    0,
                ),
                (
                    "mismatched",
                    other.replace("uid=u0a456", "uid=u0a123") + clean,
                    DIRECT_DEADLINE_WAKE_EVIDENCE_MODE,
                    1,
                ),
                (
                    "pending-deadline",
                    no_direct.replace(
                        "Pending queue:",
                        "Pending queue:\n  app.netpilot.android/.AndroidPlatformDurableRecoveryDeadlineJobServiceB",
                    ),
                    STICKY_AUTHORITY_WAKE_EVIDENCE_MODE,
                    1,
                ),
                (
                    "decimal-uid",
                    clean.replace("u0a123", str(APP_UID)),
                    DIRECT_DEADLINE_WAKE_EVIDENCE_MODE,
                    0,
                ),
                (
                    "direct-unrelated-trailing-controller",
                    unrelated_trailing_controller,
                    DIRECT_DEADLINE_WAKE_EVIDENCE_MODE,
                    0,
                ),
                ("direct-a-only", a_only, DIRECT_DEADLINE_WAKE_EVIDENCE_MODE, 0),
                ("direct-active", active, DIRECT_DEADLINE_WAKE_EVIDENCE_MODE, 1),
                ("direct-absent", no_direct, DIRECT_DEADLINE_WAKE_EVIDENCE_MODE, 1),
                (
                    "sticky-isolated",
                    no_direct,
                    STICKY_AUTHORITY_WAKE_EVIDENCE_MODE,
                    0,
                ),
                (
                    "sticky-direct",
                    clean,
                    STICKY_AUTHORITY_WAKE_EVIDENCE_MODE,
                    1,
                ),
                (
                    "sticky-workmanager",
                    sticky_active_workmanager,
                    STICKY_AUTHORITY_WAKE_EVIDENCE_MODE,
                    1,
                ),
                (
                    "workmanager-isolated",
                    workmanager_isolated,
                    WORKMANAGER_WAKE_EVIDENCE_MODE,
                    0,
                ),
                (
                    "workmanager-direct",
                    workmanager_with_direct,
                    WORKMANAGER_WAKE_EVIDENCE_MODE,
                    1,
                ),
                (
                    "workmanager-missing-periodic",
                    workmanager_missing_periodic,
                    WORKMANAGER_WAKE_EVIDENCE_MODE,
                    1,
                ),
            ):
                path = temp / f"{name}.txt"
                path.write_text(snapshot, encoding="utf-8")
                result = validate(path, mode)
                if expected == 0:
                    self.assertEqual(0, result.returncode, result.stderr)
                else:
                    self.assertNotEqual(0, result.returncode)

            api29 = temp / "direct-api29.txt"
            api29.write_text(
                clean.replace("Idle contexts (0):", "Concurrency:"),
                encoding="utf-8",
            )
            api29_result = validate(api29, DIRECT_DEADLINE_WAKE_EVIDENCE_MODE, api=29)
            self.assertNotEqual(
                0, validate(api29, DIRECT_DEADLINE_WAKE_EVIDENCE_MODE, api=29, uid=APP_UID + 1).returncode
            )
            self.assertEqual(0, api29_result.returncode, api29_result.stderr)

            api29_workmanager = temp / "workmanager-api29.txt"
            api29_workmanager.write_text(
                workmanager_isolated
                .replace("Idle contexts (0):", "Concurrency:")
                .replace("androidx.work.systemjobscheduler:#u0a123/4", "#u0a123/4")
                .replace("androidx.work.systemjobscheduler:#u0a123/5", "#u0a123/5")
                .replace("#tag#@androidx.work.systemjobscheduler@", ""),
                encoding="utf-8",
            )
            api29_workmanager_result = validate(api29_workmanager, WORKMANAGER_WAKE_EVIDENCE_MODE, api=29)
            self.assertEqual(
                0,
                api29_workmanager_result.returncode,
                api29_workmanager_result.stderr,
            )

    def test_forced_shell_uses_application_quiesce_then_freeze_without_os_cancellation(
        self,
    ) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        self.assertNotIn("cmd jobscheduler stop", source)
        self.assertNotIn("cmd jobscheduler cancel", source)
        self.assertNotIn("run_workmanager_plan_action", source)
        self.assertNotIn("workmanager-cancel-plan", source)
        responsive = shell_function(source, "capture_stable_responsive_quiescence")
        self.assertEqual(2, responsive.count("capture_jobscheduler"))
        self.assertEqual(2, responsive.count("validate_quiesced_jobscheduler"))
        frozen = shell_function(source, "capture_frozen_quiescence")
        self.assertEqual(1, frozen.count("capture_jobscheduler"))
        self.assertEqual(1, frozen.count("validate_quiesced_jobscheduler"))
        pid_guard = shell_function(source, "require_old_pid_unchanged")
        self.assertIn("capture_single_package_pid_allow_absent", pid_guard)
        self.assertIn('[[ -z "$current_pid" ]]', pid_guard)
        self.assertIn('[[ "$current_pid" != "$expected_pid" ]]', pid_guard)

        guard_source = "require_old_pid_unchanged() {" + pid_guard + "\n}\n"
        for current_pid, expected_status in (("123", 0), ("456", 1), ("", 1)):
            result = subprocess.run(
                [
                    "bash",
                    "-c",
                    "capture_single_package_pid_allow_absent() { "
                    "PACKAGE_PID=\"$CURRENT_PID\"; return 0; }\n"
                    + guard_source
                    + "require_old_pid_unchanged 123",
                ],
                env={"CURRENT_PID": current_pid},
                capture_output=True,
                text=True,
                check=False,
            )
            self.assertEqual(expected_status, result.returncode, result.stderr)

        main = source.split("pick_device\n", 1)[1]
        ordered = (
            "wait_for_quiesce_ready",
            'capture_jobscheduler "$OUT_DIR/jobscheduler-before-kill.txt"',
            '"$QUIESCE_ACTION"',
            "wait_for_quiesced",
            'capture_stable_responsive_quiescence "$OLD_PID"',
            '"$FREEZE_ACTION"',
            "wait_for_freeze 0",
            'capture_frozen_quiescence "$OLD_PID"',
            'require_pid_live_unstopped_snapshot \\\n'
            '    "$OLD_PID"',
            'log "Killing repository-fenced live old process',
        )
        positions = [main.index(value) for value in ordered]
        self.assertEqual(positions, sorted(positions))

    def test_seed_establishes_canonical_stopped_fence_through_production_typed_transitions(
        self,
    ) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (
            root
            / "ui/flutter/android/app/src/androidTest/kotlin/app/netpilot/android/"
            "NativeRuntimeProcessDeathSeedInstrumentedTest.kt"
        ).read_text(encoding="utf-8")
        body = source.split("fun seedPersistedRuntimeAndDurableTunnelRequest()", 1)[1].split(
            "private fun writeAtomically", 1
        )[0]
        ordered_markers = (
            "val production = ProductionControlV1ConnectedTestClient(context)",
            ".saveProfile(SOURCE_NAME, content)",
            "production.routingPolicyBundle(",
            "production.startTunnel(",
            "production.stopTunnel()",
            "AndroidTunnelSessionPhase.Stopped",
            "AndroidTunnelArtifactLifecyclePhase.Stopped",
            "lifecycle.cleanupOwners.isEmpty()",
            "lifecycleOwnership.executionOwner",
            "writeAtomically(",
        )
        positions = [body.index(marker) for marker in ordered_markers]
        self.assertEqual(positions, sorted(positions))
        self.assertNotIn("AndroidPlatformStateAuthority(", body)
        self.assertNotIn("AndroidPlatformStateFreshBootstrap", body)
        self.assertNotIn("repository.install", body)
        self.assertNotIn("runtime.upsertRuntimePolicy(", body)
        self.assertNotIn("runtime.createRule(", body)

    def test_gate_has_no_debug_recover_action_and_waits_for_pid_before_probe(self) -> None:
        root = Path(__file__).resolve().parents[2]
        script = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        self.assertNotIn("DEBUG_NATIVE_RUNTIME_PROCESS_DEATH_RECOVER", script)
        wait_for_pid = shell_function(script, "wait_for_new_pid")
        self.assertNotIn("PROBE_ACTION", wait_for_pid)
        self.assertNotIn("broadcast_action", wait_for_pid)
        attribution = shell_function(script, "wait_for_workmanager_attribution")
        self.assertNotIn("PROBE_ACTION", attribution)
        self.assertNotIn("broadcast_action", attribution)
        sticky_attribution = shell_function(
            script,
            "wait_for_sticky_recovery_attribution",
        )
        sticky_process_start = shell_function(
            script,
            "wait_for_sticky_recovery_process_start",
        )
        self.assertNotIn("PROBE_ACTION", sticky_process_start)
        self.assertNotIn("broadcast_action", sticky_process_start)
        self.assertIn("ActivityManager:I", sticky_process_start)
        self.assertIn("NetpilotVpnService", sticky_process_start)
        self.assertNotIn("PROBE_ACTION", sticky_attribution)
        self.assertNotIn("broadcast_action", sticky_attribution)
        self.assertIn("netpilot_verified_service_start", sticky_attribution)
        self.assertIn('value["flags"] == 0', sticky_attribution)
        self.assertIn('value["redelivered"]', sticky_attribution)
        self.assertIn('value["retry"]', sticky_attribution)
        self.assertIn('value["kind"] == "sticky_recovery"', sticky_attribution)
        recovery = shell_function(script, "wait_for_recovery")
        self.assertLess(
            recovery.index(
                'capture_single_package_pid_allow_absent '
                '"terminal-recovery-probe"'
            ),
            recovery.index('broadcast_action "$PROBE_ACTION"'),
        )
        execution = script.split('log "Submitting production typed Host Start and Reload"', 1)[1]
        self.assertLess(
            execution.index('capture_jobscheduler "$OUT_DIR/jobscheduler-before-kill.txt"'),
            execution.index(
                'require_process_kill_broadcast "$OLD_PID" '
                '"$OUT_DIR/kill-old-process-broadcast.log"'
            ),
        )
        self.assertLess(
            execution.index('wait_for_new_pid "$OLD_PID"'),
            execution.index('wait_for_deadline_attribution "$NEW_PID"'),
        )
        self.assertIn('wait_for_sticky_recovery_attribution "$NEW_PID"', execution)
        self.assertLess(
            execution.index('wait_for_sticky_recovery_process_start "$NEW_PID"'),
            execution.index('wait_for_sticky_recovery_attribution "$NEW_PID"'),
        )
        self.assertIn("if ((FORCE_WORKMANAGER_FALLBACK)); then", execution)
        self.assertLess(
            execution.index('wait_for_deadline_attribution "$NEW_PID"'),
            execution.index('wait_for_recovery "$NEW_PID"'),
        )
        self.assertIn("--jobscheduler-before-kill", execution)
        self.assertIn("--jobscheduler-after-new-pid", execution)
        self.assertIn(
            "--jobscheduler-after-quiesce-responsive-1",
            execution,
        )
        self.assertIn("--jobscheduler-after-quiesce-responsive-2", execution)
        self.assertIn("--jobscheduler-after-freeze", execution)

        freeze_wait = shell_function(script, "wait_for_freeze")
        self.assertLess(
            freeze_wait.index('read_private_json "$FREEZE_DEVICE_PATH"'),
            freeze_wait.index('adb_shell am unfreeze "$PACKAGE_NAME"'),
        )
        forced_order = (
            "wait_for_quiesce_ready",
            'capture_jobscheduler "$OUT_DIR/jobscheduler-before-kill.txt"',
            '"$QUIESCE_ACTION"',
            "wait_for_quiesced",
            'capture_stable_responsive_quiescence "$OLD_PID"',
            '"$FREEZE_ACTION"',
            "wait_for_freeze 0",
            'capture_frozen_quiescence "$OLD_PID"',
            'require_pid_live_unstopped_snapshot \\\n'
            '    "$OLD_PID"',
            'require_process_kill_broadcast "$OLD_PID" '
            '"$OUT_DIR/kill-old-process-broadcast.log"',
        )
        positions = [execution.index(marker) for marker in forced_order]
        self.assertEqual(positions, sorted(positions))
        self.assertNotIn("wait_for_freeze 1", execution)
        for post_kill_wait in (
            wait_for_pid,
            attribution,
            sticky_attribution,
            recovery,
        ):
            self.assertNotIn("am unfreeze", post_kill_wait)

    def test_debug_probe_uses_only_an_already_acquired_composition(self) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (
            root
            / "ui/flutter/android/app/src/debug/kotlin/app/netpilot/android/"
            "NativeRuntimeProcessDeathProbe.kt"
        ).read_text(encoding="utf-8")
        body = source.split("fun collectRecoveryEvidence", 1)[1].split(
            "fun publishRecoveryEvidence", 1
        )[0]
        self.assertIn("acquiredOrNull()", body)
        self.assertNotIn(".acquire(", body)

    def test_debug_start_broadcast_only_arms_the_strict_freeze_scenario(self) -> None:
        root = Path(__file__).resolve().parents[2]
        receiver = (
            root
            / "ui/flutter/android/app/src/debug/kotlin/app/netpilot/android/"
            "NativeRuntimeProcessDeathProbeReceiver.kt"
        ).read_text(encoding="utf-8")
        start_body = receiver.split("private fun nativeRuntimeStart", 1)[1].split(
            "private fun nativeRuntimeProbe", 1
        )[0]
        self.assertIn(
            "NativeRuntimeProcessDeathProbe.requestScenario(context, wakeEvidenceMode)",
            start_body,
        )
        self.assertIn("EXTRA_WAKE_EVIDENCE_MODE", start_body)
        self.assertIn('"native_runtime_process_death_requested"', start_body)
        self.assertNotIn("awaitForegroundOwnership", start_body)
        self.assertNotIn("goAsync()", start_body)

        freeze_body = receiver.split("private fun nativeRuntimeFreeze", 1)[1].split(
            "private fun nativeRuntimeProbe", 1
        )[0]
        self.assertIn("prepareForcedFreezeAfterQuiesce()", freeze_body)
        self.assertIn("Handler(Looper.getMainLooper()).post(releaseAfterReceiverReturn)", freeze_body)
        self.assertIn('"native_runtime_process_death_freeze_requested"', freeze_body)
        self.assertNotIn("Os.kill", freeze_body)

        quiesce_body = receiver.split("private fun nativeRuntimeQuiesce", 1)[1].split(
            "private fun nativeRuntimeStart", 1
        )[0]
        self.assertIn("prepareForcedRecoveryQuiesce()", quiesce_body)
        self.assertIn('"native_runtime_process_death_quiesce_requested"', quiesce_body)

        probe = (
            root
            / "ui/flutter/android/app/src/debug/kotlin/app/netpilot/android/"
            "NativeRuntimeProcessDeathProbe.kt"
        ).read_text(encoding="utf-8")
        self.assertIn("private const val START_TIMEOUT_MS = 120_000L", probe)
        self.assertIn("private const val RELOAD_TIMEOUT_MS = 120_000L", probe)
        wait_for_authority = probe.split("private fun waitForAuthority", 1)[1].split(
            "private fun requireSeed", 1
        )[0]
        self.assertIn("SystemClock.elapsedRealtime() + timeoutMs", wait_for_authority)
        self.assertNotIn("System.currentTimeMillis()", wait_for_authority)
        reload_fence = probe.split("private fun freezeTerminalBeforeHostCommit", 1)[1].split(
            "private fun waitForAuthority", 1
        )[0]
        self.assertIn(
            "SystemClock.elapsedRealtime() + RELOAD_TIMEOUT_MS",
            reload_fence,
        )
        self.assertIn("NativeRuntimeProcessDeathTerminalFence.parkForever", reload_fence)
        self.assertNotIn("Os.kill(Process.myPid(), OsConstants.SIGSTOP)", reload_fence)
        scenario = probe.split("private fun runScenario", 1)[1].split(
            "private fun submitStart", 1
        )[0]
        for marker in (
            "AndroidHostCommandState.Committed",
            "AndroidTunnelSessionPhase.Active",
            "AndroidHostCommandEffectState.Succeeded",
            "AndroidPlatformNativeRuntimeDurableLifecycle.ForegroundReady",
            "runtime.stable",
            "runtime.observedOwner != null",
        ):
            self.assertIn(marker, scenario)

        gate = (root / "scripts/android-native-runtime-process-death-gate.sh").read_text(
            encoding="utf-8"
        )
        self.assertIn('ARM_TIMEOUT_SECONDS="${ARM_TIMEOUT_SECONDS:-180}"', gate)
        self.assertIn("Default: 180.", gate)
        execution = gate.split('log "Submitting production typed Host Start and Reload"', 1)[1]
        mode_selection = gate.split(
            "if ((FORCE_WORKMANAGER_FALLBACK)); then",
            1,
        )[1].split(
            'if [[ "$WAKE_EVIDENCE_MODE" != "$WORKMANAGER_WAKE_EVIDENCE_MODE" ]]',
            1,
        )[0]
        self.assertIn(
            'WAKE_EVIDENCE_MODE="$STICKY_AUTHORITY_WAKE_EVIDENCE_MODE"',
            mode_selection,
        )
        self.assertIn(
            "else\n    FORCE_STICKY_AUTHORITY_RECOVERY=1\n"
            '    WAKE_EVIDENCE_MODE="$STICKY_AUTHORITY_WAKE_EVIDENCE_MODE"',
            mode_selection,
        )
        self.assertIn("--sticky-authority-recovery", gate)
        self.assertIn("default release gate", gate)
        self.assertIn('--es "$WAKE_EVIDENCE_MODE_EXTRA" "$WAKE_EVIDENCE_MODE"', execution)
        self.assertLess(
            execution.index("require_broadcast_result"),
            execution.index('read_private_json "$SEED_DEVICE_PATH" "$OUT_DIR/seed.json"'),
        )
        self.assertLess(
            execution.index("require_broadcast_result"),
            execution.index("wait_for_freeze"),
        )

    def test_exact_worker_stays_active_across_the_live_claim_instead_of_backing_off(self) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (
            root
            / "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "AndroidPlatformDurableRecoveryWake.kt"
        ).read_text(encoding="utf-8")
        worker = source.split("class AndroidPlatformDurableRecoveryWakeWorker", 1)[1]
        self.assertIn("AndroidPlatformLiveRecoveryWakeCoordinator(", worker)
        self.assertIn("awaitLiveProcessExactWakeDecision", worker)
        self.assertNotIn(
            "AndroidPlatformLiveRecoveryWakeDecision.YieldToLiveProcess -> return Result.retry()",
            worker,
        )

    def test_native_worker_transfers_cold_recovery_to_an_acknowledged_foreground_service(self) -> None:
        root = Path(__file__).resolve().parents[2]
        wake = (
            root
            / "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "AndroidPlatformDurableRecoveryWake.kt"
        ).read_text(encoding="utf-8")
        worker = wake.split("class AndroidPlatformDurableRecoveryWakeWorker", 1)[1]
        native_body = worker.split("private fun reconcileDecisionCacheExpiry", 1)[0]
        for marker in (
            "AndroidDurableRecoveryForegroundTakeoverClient(",
            "AndroidPlatformNativeServiceIntentCodec.createRecovery(",
            "request.generation",
            "applicationContext.startForegroundService(intent)",
            "launchAndAwaitAcknowledgementSession()",
            "client.awaitRecoveryPass(",
            "AndroidDurableRecoveryForegroundPassOutcome.Completed",
            "resultAfterRecoveryPass(target)",
        ):
            self.assertIn(marker, native_body)
        self.assertNotIn("AndroidNetpilotPlatformStateProcessRuntime.acquire(", native_body)
        self.assertNotIn("recoverDurableAuthorityNow", native_body)
        self.assertNotIn("ensureIdleNativeRuntimeRecoveryObligation", native_body)

        post_pass = native_body.split("private fun resultAfterRecoveryPass", 1)[1].split(
            "private fun reconcileDecisionCacheExpiry", 1
        )[0]
        for marker in (
            "AndroidNetpilotPlatformStateProcessRuntime.acquiredOrNull()",
            "snapshotAuthority()",
            "durableRecoveryObligations()",
            "AndroidPlatformDurableRecoveryWakePostPassPolicy.decide(target, obligations)",
            "AndroidPlatformDurableRecoveryWakePostPassDecision.Converged",
            "AndroidPlatformDurableRecoveryWakePostPassDecision.Retry",
            "AndroidPlatformDurableRecoveryWakePostPassDecision.InvalidTarget",
        ):
            self.assertIn(marker, post_pass)

        service = (
            root
            / "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/NetpilotVpnService.kt"
        ).read_text(encoding="utf-8")
        ingress = service.split("override fun onStartCommand", 1)[1].split(
            "private data class DurableServiceStartCommand", 1
        )[0]
        recovery = service.split("private fun handleDurableRecoveryOnActor", 1)[1].split(
            "private fun joinDurableRecoveryOnActor", 1
        )[0]
        self.assertLess(
            recovery.index("durableRecoveryStartOwner.snapshot(startSession)"),
            recovery.index("acquireDurableServiceComposition(startId)"),
        )
        self.assertLess(
            recovery.index("acquireDurableServiceComposition(startId)"),
            recovery.index("reserveInitialActor(startSession)"),
        )
        self.assertLess(
            recovery.index("reserveInitialActor(startSession)"),
            recovery.index("dispatchDurableRecoveryPreAttachTick(attempt, actorToken)"),
        )
        pre_attach = service.split(
            "private fun runDurableRecoveryPreAttachTickOnActor", 1
        )[1].split("private fun scheduleDurableRecoveryPreAttachTick", 1)[0]
        takeover_ack = pre_attach.index(
            "acknowledgeRecoveryTakeoverEstablished(requestGeneration)"
        )
        self.assertLess(
            pre_attach.index("durableRecoveryStartOwner.beginActor(actorToken)"),
            takeover_ack,
        )
        self.assertLess(
            takeover_ack,
            pre_attach.index("isCurrentDurableRecoveryRunning(attempt, runningLease)"),
        )
        joined = service.split("private fun joinDurableRecoveryOnActor", 1)[1].split(
            "class DurableRecoveryAttempt", 1
        )[0]
        self.assertIn("durableRecoveryStartOwner.acknowledgeJoined(startSession)", joined)
        self.assertIn("acknowledgeRecoveryTakeoverEstablished(requestGeneration)", joined)
        self.assertNotIn("dispatchDurableRecoveryPreAttachTick(", joined)
        self.assertNotIn("acknowledgeRecoveryTakeoverEstablished(", ingress)

    def test_only_immediate_exact_recovery_work_is_expedited(self) -> None:
        root = Path(__file__).resolve().parents[2]
        source = (
            root
            / "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
            "AndroidPlatformDurableRecoveryWake.kt"
        ).read_text(encoding="utf-8")
        policy = source.split(
            "internal object AndroidPlatformDurableRecoveryWakeExpeditedPolicy", 1
        )[1].split("/** Builds the complete", 1)[0]
        for marker in (
            "sdkInt >= Build.VERSION_CODES.S",
            "OneTimePurpose.ExactEffect",
            "request.initialDelayMs == 0L",
        ):
            self.assertIn(marker, policy)
        self.assertIn(
            "builder.setExpedited(OutOfQuotaPolicy.RUN_AS_NON_EXPEDITED_WORK_REQUEST)",
            source,
        )


if __name__ == "__main__":
    unittest.main()
