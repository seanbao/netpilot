#!/usr/bin/env python3
"""Verify preserved target cases from their original captured data.

The complete verifier joins raw intents, archives, SQLite commands/effects and
native evidence. Expected intents are independent typed-store observations,
never reconstructed RequestEnvelope wire or execution permission. This file-only
verification does not run the device workload or establish full product acceptance.
"""
from __future__ import annotations

import hashlib
import base64
import importlib.util
import math
import os
import sqlite3
import sys
import copy
from contextlib import contextmanager
from dataclasses import dataclass
import json
from pathlib import Path
import re
import stat
import struct
import tempfile

from scripts.targetlab.verify_scoped_authority_fair20_report import Protocol, Rejected, go_json, wire
from scripts.android_upgrade_retention import (
    RetentionError, archive_identity, read_projection, unpack_private_snapshot, verify_runtime_retention,
)

ARCHIVE_CASE_MODES = ("temporary_ui", "persistent_ui", "temporary_api_expiry")
# All three branches are independently exercised with real-format synthetic
# SQLite/raw/native/Host joins; actual candidate/device evidence remains separate.
SUPPORTED_PRESERVED_TARGET_CASES = ARCHIVE_CASE_MODES
MAX_RECORD = 40*1024
REVISION = re.compile(r"pti1_[0-9a-f]{32}\Z")
INTENT_ID = re.compile(r"toi1_[0-9a-f]{32}\Z")
CONTENT_SHA = re.compile(r"sha256:[0-9a-f]{64}\Z")
MODES = {
    "temporary_ui": (
        ("verification", "RuntimeTargetVerificationBegin", None, None),
        ("temporary_route_apply", "PendingTemporaryTargetRouteApplyIntent", "ApplyRuntimeTemporaryTargetRouteRequest", 148),
        ("temporary_route_revoke", "PendingTemporaryTargetRouteRevokeIntent", "RevokeRuntimeTemporaryTargetRouteRequest", 149),
    ),
    "persistent_ui": (
        ("verification", "RuntimeTargetVerificationBegin", None, None),
        ("persistent_repair_apply", "PendingPersistentRepairApplyIntent", "ApplyRuntimePersistentRepairRequest", 152),
        ("persistent_repair_revoke", "PendingPersistentRepairRevokeIntent", "RevokeRuntimePersistentRepairRequest", 153),
    ),
}


class TargetRepairIntentError(ValueError):
    """Safe component error label, not decoded private user data."""


def need(value, label):
    if not value:
        raise TargetRepairIntentError(label)


def decode(protocol, name, raw):
    need(isinstance(raw, bytes) and len(raw) <= MAX_RECORD, "typed_message_bound")
    try:
        return protocol.decode(name, raw)
    except (Rejected, UnicodeError, ValueError, TypeError, KeyError) as error:
        raise TargetRepairIntentError("invalid_current_protobuf:"+str(error)) from None


def raw_field(raw, number):
    values = [(kind, value) for field, kind, value in wire(raw) if field == number]
    need(len(values) == 1 and values[0][0] == 2, "required_original_message_bytes_missing")
    return values[0][1]


def disk_record(protocol, raw):
    need(isinstance(raw, bytes) and 40 < len(raw) <= MAX_RECORD, "disk_record_bound")
    magic, size = struct.unpack(">II", raw[:8])
    need(magic == 0x4e505431 and size == len(raw)-40 and
         raw[8:40] == hashlib.sha256(raw[40:]).digest(), "disk_envelope_integrity")
    record = decode(protocol, "TargetOperationIntentDiskRecord", raw[40:])
    need(record.get("schema_version") == 1 and isinstance(record.get("snapshot"), dict), "disk_schema_snapshot")
    snapshot = record["snapshot"]
    revision = snapshot.get("revision")
    need(isinstance(revision, str) and REVISION.fullmatch(revision), "disk_revision")
    snapshot_raw = raw_field(raw[40:], 2)
    semantic = raw_field(snapshot_raw, 2) if "intent" in snapshot else None
    return record, semantic, snapshot_raw


def _empty_before(protocol, snapshot_raw, file_raw):
    snapshot = decode(protocol, "TargetOperationIntentSnapshot", snapshot_raw)
    need(set(snapshot) == {"revision"}, "before_slot_not_empty")
    revision = snapshot["revision"]
    if file_raw is None:
        need(revision == "pti1_empty", "absent_before_revision")
    else:
        record, semantic, nested = disk_record(protocol, file_raw)
        need(semantic is None and nested == snapshot_raw and set(record) == {
            "schema_version", "snapshot", "previous_revision", "deleted_intent_id", "deleted_intent_sha256"},
            "before_file_not_exact_empty_tombstone")
        need(REVISION.fullmatch(record["previous_revision"]) and record["previous_revision"] != revision and
             INTENT_ID.fullmatch(record["deleted_intent_id"]) and CONTENT_SHA.fullmatch(record["deleted_intent_sha256"]),
             "before_tombstone_metadata")
    need(revision == "pti1_empty" or REVISION.fullmatch(revision), "before_revision")
    return revision


def _pending_target(mode, pending, profile):
    if mode == "temporary_ui":
        scoped = pending.get("reviewed_scoped_context")
        legacy = pending.get("reviewed_scope")
        need((scoped is None) != (legacy is None), "temporary_target_context_ambiguous_or_missing")
        if scoped is not None:
            need(scoped.get("grant", {}).get("profile_id") == profile and
                 not any(key in pending for key in ("reviewed_scope", "reviewed_path")), "temporary_scoped_profile")
            return scoped.get("target")
        need("reviewed_scoped_context" not in pending, "temporary_target_context_ambiguous_or_missing")
        if "exact_target" in legacy:
            return legacy["exact_target"]
        return legacy.get("domain_and_verified_addresses", {}).get("target")
    scoped = pending.get("scoped")
    need(isinstance(scoped, dict) and "reviewed" not in pending and scoped.get("profile_id") == profile,
         "persistent_scoped_profile")
    return scoped.get("evidence", {}).get("target")


def _validate_pending(protocol, mode, profile, target, definition, pending, expected):
    name, _, command_type, operation = definition
    need(pending == expected, "original_typed_pending_identity_changed")
    if name == "verification":
        need(pending.get("profile_id") == profile and pending.get("target") == target and
             isinstance(pending.get("ticket"), dict) and bool(pending["ticket"].get("verification_id")),
             "verification_profile_target_ticket")
        # Original native ticket/terminal joins are an explicit later layer.
        return {"kind": name, "begin": pending, "native_terminal_checked": False}
    command, ref = pending.get("command"), pending.get("mutation_ref")
    need(isinstance(command, dict) and command.get("profile_id") == profile and isinstance(ref, dict), "mutation_profile_ref")
    need(_pending_target(mode, pending, profile) == target, "mutation_reviewed_target")
    need(set(ref) == {"logical_id", "operation", "payload_fingerprint", "created_unix_ms", "expires_unix_ms"} and
         isinstance(ref["logical_id"], str) and 0 < len(ref["logical_id"]) <= 256 and
         ref["operation"] == operation and type(ref["created_unix_ms"]) is int and
         type(ref["expires_unix_ms"]) is int and 0 < ref["created_unix_ms"] < ref["expires_unix_ms"], "mutation_ref_identity")
    try:
        canonical = go_json(protocol.canonical_mutation(command_type, command), sort=True)
    except (Rejected, ValueError, KeyError, TypeError):
        raise TargetRepairIntentError("mutation_canonical_payload") from None
    need(ref["payload_fingerprint"] == "sha256:"+hashlib.sha256(canonical).hexdigest(), "mutation_payload_fingerprint")
    return {"kind": name, "command": command, "ref": ref, "canonical_payload_sha256": hashlib.sha256(canonical).hexdigest(),
            "sqlite_admission_and_terminal_checked": False}


def validate_raw_intent_chain(*, protocol: Protocol, mode: str, profile_id: str, target: dict,
                              before_snapshot: bytes, before_file: bytes | None,
                              captures: list[bytes], after_file: bytes,
                              expected_intents: tuple[bytes, bytes, bytes]) -> dict:
    """Validate only a raw6 chain against exact independent typed original Intent bytes.

    Target/ticket/ref observations still require independent fixture/native/
    SQLite joins in the unfinished overall verifier. Labels cannot replace raw.
    """
    need(type(protocol) is Protocol and protocol.fingerprint == "sha256:"+Protocol.SCHEMA_SHA,
         "exact_current_descriptor_reader_required")
    need(mode in MODES and isinstance(profile_id, str) and bool(profile_id), "mode_profile")
    need(isinstance(target, dict) and set(target) == {"kind", "value", "port", "protocol", "family"} and
         all(isinstance(target[key], str) and bool(target[key]) for key in ("kind", "value", "protocol", "family")) and
         type(target["port"]) is int and 0 < target["port"] <= 65535, "typed_target_identity")
    need(isinstance(captures, list) and len(captures) == 6 and
         isinstance(expected_intents, tuple) and len(expected_intents) == 3, "exact_six_raw_records_and_three_originals")
    revision = _empty_before(protocol, before_snapshot, before_file)
    need(captures[-1] == after_file, "final_raw_file_differs_from_last_capture")
    seen_revisions, seen_ids, operations, capture_ids = {revision}, set(), [], []
    for phase, definition in enumerate(MODES[mode]):
        expected_intent = decode(protocol, "TargetOperationIntent", expected_intents[phase])
        need(definition[0] in expected_intent, "expected_typed_original_mode")
        create_raw, delete_raw = captures[2*phase:2*phase+2]
        create, semantic, _ = disk_record(protocol, create_raw)
        need(set(create) == {"schema_version", "snapshot", "previous_revision"} and
             create["previous_revision"] == revision and create["snapshot"]["revision"] not in seen_revisions and semantic is not None,
             "create_previous_revision_or_shape")
        intent = create["snapshot"].get("intent")
        need(isinstance(intent, dict) and set(intent) <= {"intent_id", "created_unix_ms", "profile_display_name", definition[0]} and
             set(intent) >= {"intent_id", "created_unix_ms", definition[0]} and
             isinstance(intent["intent_id"], str) and INTENT_ID.fullmatch(intent["intent_id"]) and
             intent["intent_id"] not in seen_ids and type(intent["created_unix_ms"]) is int and intent["created_unix_ms"] > 0,
             "create_mode_operation_or_intent_identity")
        # Android's Delete hashes current.intent.toByteArray(). Require the actual
        # captured inner bytes to equal the independent typed-store serialization;
        # neither a re-encoded disk file nor a noncanonical raw/hash pair is accepted.
        need(semantic == expected_intents[phase], "original_typed_intent_bytes_changed")
        operations.append(_validate_pending(protocol, mode, profile_id, target, definition,
                                            intent[definition[0]], expected_intent[definition[0]]))
        seen_ids.add(intent["intent_id"])
        revision = create["snapshot"]["revision"]
        seen_revisions.add(revision)
        delete, deleted_semantic, _ = disk_record(protocol, delete_raw)
        need(set(delete) == {"schema_version", "snapshot", "previous_revision", "deleted_intent_id", "deleted_intent_sha256"} and
             set(delete["snapshot"]) == {"revision"} and deleted_semantic is None and
             delete["previous_revision"] == revision and delete["snapshot"]["revision"] not in seen_revisions,
             "delete_previous_revision_or_shape")
        need(delete["deleted_intent_id"] == intent["intent_id"] and
             delete["deleted_intent_sha256"] == "sha256:"+hashlib.sha256(semantic).hexdigest(), "delete_exact_original_ID_SHA")
        revision = delete["snapshot"]["revision"]
        seen_revisions.add(revision)
        capture_ids.extend({"ordinal": index, "sha256": hashlib.sha256(raw).hexdigest(), "size_bytes": len(raw)}
                           for index, raw in ((2*phase, create_raw), (2*phase+1, delete_raw)))
    return {"component": "six_original_target_repair_disk_intent_chain", "raw_chain_validated": True,
            "mode": mode, "profile_id": profile_id, "target": target, "capture_count": 6,
            "initial_revision": decode(protocol, "TargetOperationIntentSnapshot", before_snapshot)["revision"],
            "final_revision": revision, "descriptor_fingerprint": protocol.fingerprint,
            "independent_typed_intent_bytes_equal_original_disk_nested": True,
            "delete_hash_matches_typed_store_and_original_disk_bytes": True, "captures": capture_ids, "operations": operations,
            "native_terminal_checked": False, "SQLite_census_checked": False, "userdata_retention_checked": False,
            "whole_retention_pass": False}


class TargetRepairArchiveError(ValueError):
    pass


def archive_need(value, label):
    if not value:
        raise TargetRepairArchiveError(label)


def _json_document(raw):
    def pairs(rows):
        value = {}
        for key, item in rows:
            archive_need(key not in value, "duplicate_json_key")
            value[key] = item
        return value
    def nonfinite(_):
        raise TargetRepairArchiveError("nonfinite_json_value")
    archive_need(isinstance(raw, bytes) and 0 < len(raw) <= 16*1024*1024, "bounded_json_bytes_required")
    try:
        value = json.loads(raw, object_pairs_hook=pairs, parse_constant=nonfinite)
    except (ValueError, UnicodeError) as error:
        if isinstance(error, TargetRepairArchiveError):
            raise
        raise TargetRepairArchiveError("invalid_json_document") from None
    archive_need(isinstance(value, dict), "json_object_required")
    return value


def _byte_identity(raw):
    return {"sha256": hashlib.sha256(raw).hexdigest(), "size_bytes": len(raw)}


@dataclass(frozen=True)
class CheckedTargetRepairArchives:
    before: dict
    after: dict
    before_root: Path
    after_root: Path
    producer_manifest: dict
    identity_receipt: dict


@contextmanager
def checked_target_repair_archives(*, index_raw: bytes, producer_raw: bytes,
                                   before_json_raw: bytes, after_json_raw: bytes,
                                   before_archive: Path, after_archive: Path,
                                   run: str, mode: str, apk_sha256: str, serial: str):
    """Only raw index/archive/projection identity. It does not prove capture coherence.

    Explicit file paths come from the caller; no path or command is followed
    from the producer manifest. Original capture times remain used by strict GC.
    """
    index = _json_document(index_raw)
    producer = _json_document(producer_raw)
    expected_fields = {"schema", "run", "mode", "serial", "appApkSha256", "producerManifest",
                       "beforeProjection", "afterProjection", "beforeArchive", "afterArchive"}
    archive_need(set(index) == expected_fields and index["schema"] == "netpilot.target-repair-archive-index.v1",
                 "exact_archive_index_schema_required")
    archive_need(re.fullmatch(r"[0-9a-f]{32}", run) and mode in ARCHIVE_CASE_MODES and
                 re.fullmatch(r"[0-9a-f]{64}", apk_sha256) and isinstance(serial, str) and bool(serial), "expected_run_mode_artifact_device")
    archive_need((index["run"], index["mode"], index["appApkSha256"], index["serial"]) == (run, mode, apk_sha256, serial),
                 "index_identity_differs_from_explicit_expected_inputs")
    archive_need(producer.get("schema") == "netpilot.preserved-target-repair.manifest.v1" and
                 producer.get("run") == run and producer.get("mode") == mode, "original_producer_run_or_mode_differs")
    for name, raw in (("producerManifest", producer_raw), ("beforeProjection", before_json_raw), ("afterProjection", after_json_raw)):
        archive_need(index[name] == _byte_identity(raw), "index_original_document_identity_changed")
    archives = (Path(before_archive), Path(after_archive))
    archive_need(archives[0].resolve() != archives[1].resolve(), "distinct_before_after_archive_paths_required")
    actual_archive_ids = []
    for name, path in zip(("beforeArchive", "afterArchive"), archives):
        info = path.lstat()
        archive_need(stat.S_ISREG(info.st_mode) and not path.is_symlink(), "regular_private_archive_required")
        identity = archive_identity(path)
        archive_need(index[name] == identity, "index_original_archive_identity_changed")
        actual_archive_ids.append(identity)
    before, after = _json_document(before_json_raw), _json_document(after_json_raw)
    with tempfile.TemporaryDirectory(prefix="netpilot-target-repair-original-archives-") as directory:
        roots = (Path(directory)/"before", Path(directory)/"after")
        for root, path, saved, identity in zip(roots, archives, (before, after), actual_archive_ids):
            root.mkdir()
            unpack_private_snapshot(path, root)
            actual = read_projection(root)
            archive_need(set(saved) == set(actual) | {"serial", "installed_apk_sha256", "private_archive"},
                         "saved_projection_fields_missing_or_unreviewed")
            archive_need(saved["serial"] == serial and saved["installed_apk_sha256"] == apk_sha256 and
                         saved["private_archive"] == identity and type(saved["captured_unix_ms"]) is int and
                         saved["captured_unix_ms"] > 0, "saved_projection_capture_binding_differs")
            archive_need(all(key == "captured_unix_ms" or saved[key] == value for key, value in actual.items()),
                         "original_archive_projection_differs_from_saved_JSON")
        # Recheck original archive bytes before exposing their independently read data.
        archive_need([archive_identity(path) for path in archives] == actual_archive_ids, "private_archives_changed_during_readback")
        receipt = {"component": "target_repair_archive_index_identity", "original_archive_index_validated": True,
                   "producer_manifest_sha256": _byte_identity(producer_raw)["sha256"],
                   "before_archive": actual_archive_ids[0], "after_archive": actual_archive_ids[1],
                   "capture_coherence_proved": False, "SQLite_command_census_checked": False,
                   "whole_retention_pass": False}
        yield CheckedTargetRepairArchives(before, after, roots[0], roots[1], producer, receipt)


def original_strict_leaf_diagnostics(before: dict, after: dict, apk_sha256: str) -> dict:
    """Retain the unmodified strict result and unmask other protection failures.

    The second call is DIAGNOSTIC ONLY: it cannot grant a pending-intent waiver.
    The overall verifier must first join all original raw6/commands/
    fixture/native evidence before using any independently reviewed projection.
    """
    def strict_result(old, new):
        try:
            verify_runtime_retention(old, new, apk_sha256)
            return {"status": "passed"}
        except RetentionError as error:
            return {"status": "failed", "failure": str(error)}
        except (KeyError, TypeError, ValueError):
            return {"status": "failed", "failure": "strict_input_shape_invalid"}
    original = strict_result(before, after)
    old, new = copy.deepcopy(before), copy.deepcopy(after)
    exact_configuration = (isinstance(before.get("protected_configuration"), dict) and
                           isinstance(after.get("protected_configuration"), dict) and
                           bool(before["protected_configuration"]) and before["protected_configuration"] == after["protected_configuration"])
    exact_cardinality = all(key in before and key in after and type(before[key]) is int and
                            type(after[key]) is int and before[key] == after[key] for key in ("profile_count", "rule_count"))
    if (not isinstance(old.get("private_documents"), dict) or not isinstance(new.get("private_documents"), dict) or
            "target_intent" not in old["private_documents"] or "target_intent" not in new["private_documents"]):
        unmasked = {"status": "failed", "failure": "original_private_document_projection_missing"}
    else:
        # Leave draft/private siblings entirely unchanged; no absent->zero materialization exception.
        new["private_documents"]["target_intent"] = copy.deepcopy(old["private_documents"]["target_intent"])
        unmasked = strict_result(old, new)
    return {"component": "original_strict_protection_diagnostics", "original_strict_runtime_retention": original,
            "diagnostic_non_intent_original_strict": unmasked, "exact_configuration_and_selection": exact_configuration,
            "exact_final_profile_rule_cardinality": exact_cardinality,
            "private_intent_transition_authorized": False, "SQLite_command_census_checked": False,
            "whole_retention_pass": False}


class TargetRepairWholeError(ValueError):
    pass


def whole_need(value, label):
    if not value:
        raise TargetRepairWholeError(label)


def verify_preserved_target_case(*, case: str, repo_root: Path, binding: dict, out_dir: Path,
                                 before_projection: Path, after_projection: Path,
                                 before_archive: Path, after_archive: Path,
                                 workload_log: Path, actual_report: Path, peer_directory: Path) -> dict:
    whole_need(case in SUPPORTED_PRESERVED_TARGET_CASES, "whole_case_support_not_yet_sealed")
    return _verify_preserved_target_case_impl(case=case, repo_root=repo_root, binding=binding, out_dir=out_dir,
        before_projection=before_projection, after_projection=after_projection, before_archive=before_archive,
        after_archive=after_archive, workload_log=workload_log, actual_report=actual_report, peer_directory=peer_directory)


def _verify_preserved_target_case_impl(*, case: str, repo_root: Path, binding: dict, out_dir: Path,
                                      before_projection: Path, after_projection: Path,
                                      before_archive: Path, after_archive: Path,
                                      workload_log: Path, actual_report: Path, peer_directory: Path) -> dict:
    """Only original bound inputs and complete computed joins can award this case.

    No device, mutation, replay, producer callback or subprocess is invoked.
    The public readiness list is exercised through all three complete branches.
    """
    whole_need(case in ARCHIVE_CASE_MODES, "unsupported_target_case")
    from scripts.android_preserved_target_repair_core import validate_core_census
    try:
        from scripts.android_preserved_target_repair_host import validate_target_repair_host
        from scripts.android_preserved_target_repair_native import validate_target_repair_native
    except ImportError:
        raise TargetRepairWholeError("required_Host_native_join_modules_unavailable") from None
    root = Path(repo_root).resolve(); output = Path(out_dir).resolve()
    whole_need(root.is_dir() and output.is_dir() and not Path(out_dir).is_symlink(), "real_repo_and_case_output_required")
    tracked = {}

    def original(path, maximum=16*1024*1024):
        path = Path(path)
        info = path.lstat()
        whole_need(stat.S_ISREG(info.st_mode) and not path.is_symlink() and path == path.resolve() and
                   0 <= info.st_size <= maximum, "bounded_regular_original_required")
        data = path.read_bytes(); after = path.lstat()
        stamp = lambda s: (s.st_dev, s.st_ino, s.st_size, s.st_mtime_ns, s.st_ctime_ns)
        whole_need(stamp(info) == stamp(after) and len(data) == info.st_size, "original_changed_during_read")
        identity = _byte_identity(data)
        if str(path) in tracked:
            whole_need(tracked[str(path)] == identity, "one_original_path_changed")
        tracked[str(path)] = identity
        return data

    def bound(reference, maximum=16*1024*1024):
        whole_need(isinstance(reference, dict) and set(reference) == {"path", "sha256"}, "exact_reviewed_binding_ref")
        data = original(Path(reference["path"]), maximum)
        whole_need(hashlib.sha256(data).hexdigest() == reference["sha256"], "reviewed_binding_file_changed")
        return data

    whole_need(binding.get("schema") == "netpilot.preserved-target-case-binding.v1", "whole_binding_schema")
    candidate = binding["candidate"]; run = binding["run"]
    whole_need(type(candidate["version"]) is int and candidate["version"] > 8190 and re.fullmatch(r"[0-9a-f]{32}", run), "new_candidate_and_evidence_run_required")
    for key in ("app", "helper", "aar", "build", "freeze"):
        bound(candidate[key], 512*1024*1024 if key in ("app", "helper", "aar") else 16*1024*1024)
    whole_need(candidate["helper"]["sha256"] != "215821a30600722342b8aa8cce725ed43d9163420d77088d9e9e1b959afee024", "held8190_helper_not_reusable")
    freeze = _json_document(bound(candidate["freeze"]))
    whole_need(freeze.get("source_edits_frozen") is True and freeze["actual_version_code"] == candidate["version"] and
               freeze["android_canonical_source_v2"] == candidate["sourceV2"], "actual_new_source_freeze_binding")
    whole_need(Path(binding["wholeVerifier"]["path"]).resolve() == Path(__file__).resolve(), "actual_reviewed_whole_module_required")
    bound(binding["wholeVerifier"])
    spec = _json_document(bound(binding["sourceCases"]))
    source_case = spec["cases"][case]
    fixture_raw = bound(binding["fixture"], 256*1024); fixture = _json_document(fixture_raw)
    lab_run = fixture["manifest"]["run_id"]
    whole_need(re.fullmatch(r"[0-9a-f]{16}", lab_run) and all(fixture.get(key) == value for key, value in source_case["fixture"].items()), "actual_case_fixture_differs")
    peer = Path(peer_directory).resolve()
    whole_need(peer == Path(binding["peerDirectory"]).resolve(), "actual_owned_peer_directory_required")
    peer_manifest = _json_document(original(peer/"manifest.json", 256*1024))
    calibration = _json_document(original(peer/"calibration.json")); cleanup = _json_document(original(peer/"cleanup.json"))
    whole_need(peer_manifest == fixture["manifest"] and calibration.get("run_id") == cleanup.get("run_id") == lab_run and
               calibration.get("passed") is True and cleanup.get("fixture_closed") is True, "actual_closed_calibrated_same_peer_required")
    # Invoke only the already-reviewed pure host readback guard, never run/make.
    guard_path = Path(binding["host"]["guard"]["path"]); bound(binding["host"]["guard"])
    guard_spec = importlib.util.spec_from_file_location("netpilot_target_case_bound_host_guard", guard_path)
    whole_need(guard_spec is not None and guard_spec.loader is not None, "reviewed_host_guard_import")
    guard = importlib.util.module_from_spec(guard_spec); sys.modules[guard_spec.name] = guard; guard_spec.loader.exec_module(guard)
    host = guard.verify_host_success(binding["host"]["successSha256"])
    whole_need(host["source_sha256"] == candidate["sourceV2"] and host["freeze_sha256"] == candidate["freeze"]["sha256"], "same_new_source_complete_host_required")
    before_raw = original(Path(before_projection)); after_raw = original(Path(after_projection))
    before, after = _json_document(before_raw), _json_document(after_raw)
    log_raw = original(Path(workload_log), 4*1024*1024); report_raw = original(Path(actual_report), 8*1024*1024)
    report = _json_document(report_raw); text = log_raw.decode("utf-8")
    whole_need(len(re.findall(r"(?m)^OK \(1 test\)\r?$", text)) == 1 and len(re.findall(r"(?m)^INSTRUMENTATION_CODE: -1\r?$", text)) == 1 and
               not any(marker in text for marker in ("FAILURES!!!", "INSTRUMENTATION_FAILED", "INSTRUMENTATION_ABORTED", "AssumptionViolatedException")), "original_complete_workload_not_passed")
    whole_need(text.splitlines().count("INSTRUMENTATION_STATUS: netpilot_target_report_sha256="+hashlib.sha256(report_raw).hexdigest()) == 1 and
               text.splitlines().count("INSTRUMENTATION_STATUS: netpilot_target_report_path=targetlab/"+lab_run+"/android-report.json") == 1,
               "original_workload_report_hash_and_path_required")
    whole_need(report.get("run_id") == lab_run and report.get("fixture_sha256") == hashlib.sha256(fixture_raw).hexdigest() and
               report.get("engine_condition") == source_case["engine_condition"] and report.get("passed") is True and
               report.get("temporary_profile_deleted") is True and not report.get("original_was_running"), "actual_case_or_owned_cleanup_differs")
    private = output/".private"; whole_need(private.is_dir() and not private.is_symlink(), "original_private_case_directory_required")
    before_index_raw = original(private/"before-capture-index.json"); after_index_raw = original(private/"after-capture-index.json")
    capture_before, capture_after = _json_document(before_index_raw), _json_document(after_index_raw)
    archive_ids = [archive_identity(Path(path)) for path in (before_archive, after_archive)]
    for phase, item, projected, archive in (("before", capture_before, before_raw, archive_ids[0]), ("after", capture_after, after_raw, archive_ids[1])):
        fields = {"schema", "phase", "run", "case", "sourceV2", "appApkSha256", "projection", "archive"} | ({"beforeIndex"} if phase == "after" else set())
        whole_need(set(item) == fields and item["schema"] == "netpilot.preserved-target-capture-index.v1" and
                   (item["phase"], item["run"], item["case"], item["sourceV2"], item["appApkSha256"]) ==
                   (phase, run, case, candidate["sourceV2"], candidate["app"]["sha256"]) and
                   item["projection"] == _byte_identity(projected) and item["archive"] == archive, "original_capture_index_binding_differs")
    whole_need(capture_after["beforeIndex"] == _byte_identity(before_index_raw), "after_capture_does_not_bind_original_before_index")
    descriptor = original(root/"contracts/netpilot/v1/schema.pb", 2*1024*1024); protocol = Protocol(descriptor)
    # Read the producer ONLY from its fixed actual after-archive path; no live file or supplied boolean can substitute.
    with tempfile.TemporaryDirectory(prefix="netpilot-target-manifest-locator-") as temporary:
        locator = Path(temporary); unpack_private_snapshot(Path(after_archive), locator)
        producer_raw = (locator/"no_backup/preserved-target-repair"/run/"manifest.json").read_bytes()
    index = {"schema": "netpilot.target-repair-archive-index.v1", "run": run, "mode": case, "serial": before["serial"],
             "appApkSha256": candidate["app"]["sha256"], "producerManifest": _byte_identity(producer_raw),
             "beforeProjection": _byte_identity(before_raw), "afterProjection": _byte_identity(after_raw),
             "beforeArchive": archive_ids[0], "afterArchive": archive_ids[1]}
    with checked_target_repair_archives(index_raw=json.dumps(index).encode(), producer_raw=producer_raw,
            before_json_raw=before_raw, after_json_raw=after_raw, before_archive=Path(before_archive), after_archive=Path(after_archive),
            run=run, mode=case, apk_sha256=candidate["app"]["sha256"], serial=before["serial"]) as pair:
        directory = pair.after_root/"no_backup/preserved-target-repair"/run
        whole_need(not (pair.before_root/"no_backup/preserved-target-repair"/run).exists() and
                   (directory/"manifest.json").read_bytes() == producer_raw, "producer_not_original_new_run_after_TAR_bytes")
        manifest = pair.producer_manifest
        whole_need(manifest["targetLabRun"] == lab_run and manifest["controlSchemaFingerprint"] == protocol.fingerprint,
                   "actual_producer_lab_or_descriptor_differs")
        used = {}

        def read_file(reference, origin):
            whole_need(isinstance(reference, dict) and set(reference) == {"name", "sha256", "bytes", "origin"} and
                       reference["origin"] == origin and re.fullmatch(r"[A-Za-z0-9_.-]+", reference["name"]) and
                       reference["name"] not in (".", ".."), "exact_original_evidence_reference_required")
            path = directory/reference["name"]; data = path.read_bytes()
            whole_need(path.is_file() and not path.is_symlink() and path.resolve().parent == directory.resolve() and
                       type(reference["bytes"]) is int and len(data) == reference["bytes"] <= 2*1024*1024 and
                       hashlib.sha256(data).hexdigest() == reference["sha256"], "actual_after_TAR_original_file_identity_differs")
            used[reference["name"]] = _byte_identity(data)
            return data

        def typed(reference, type_name, origin):
            return decode(protocol, type_name, read_file(reference, origin))

        whole_need(read_file(manifest["fixtureOriginal"], "actual-loaded-fixture-file-bytes") == fixture_raw and
                   read_file(manifest["finalOuterReport"], "actual-final-outer-report-file-bytes") == report_raw,
                   "actual_after_TAR_fixture_or_final_outer_report_differs")

        def actual_disk(reference):
            if reference == {"state": "absent"}:
                return None
            whole_need(reference.get("state") == "present", "actual_disk_state_required")
            return read_file({key: value for key, value in reference.items() if key != "state"}, "original-disk-envelope")

        def private_bytes(tree, relative):
            path = tree/"no_backup"/relative
            if not path.exists():
                return None
            whole_need(path.is_file() and not path.is_symlink(), "protected_private_file_invalid")
            return path.read_bytes()

        def sentinel(data):
            return {"state": "absent"} if data is None else {"state": "present", "size_bytes": len(data), "content_sha256": hashlib.sha256(data).hexdigest()}

        baseline = manifest["baseline"]
        catalog = typed(baseline["catalog"], "ListProfilesResponse", "production-typed-catalog-read")
        preferences = typed(baseline["preferences"], "UiPreferences", "production-typed-preferences-read")
        before_snapshot = read_file(baseline["intentSnapshot"], "independent-intent-store-read")
        before_intent = actual_disk(baseline["intentFile"]); after_intent = actual_disk(manifest["afterIntentFile"])
        whole_need(before_intent == private_bytes(pair.before_root, "netpilot-target-intent/intent.pb") and
                   after_intent == private_bytes(pair.after_root, "netpilot-target-intent/intent.pb"), "raw_intent_originals_not_bound_to_actual_archive_pair")
        whole_need(baseline["ruleDraftFile"] == sentinel(private_bytes(pair.before_root, "netpilot-rule-drafts/documents.pb")) ==
                   manifest["finalRuleDraftFile"] == sentinel(private_bytes(pair.after_root, "netpilot-rule-drafts/documents.pb")),
                   "original_draft_bytes_or_absence_changed")
        whole_need(manifest.get("afterIntentSnapshotKnown") is True, "original_final_typed_pending_snapshot_missing")
        after_snapshot = read_file(manifest["afterIntentSnapshot"], "independent-intent-store-read")
        _empty_before(protocol, before_snapshot, before_intent); _empty_before(protocol, after_snapshot, after_intent)
        fixture_data = manifest["ownedFixture"]; profile = fixture_data["profileId"]
        whole_need(profile not in {entry["id"] for entry in catalog.get("profiles", [])} and
                   profile == report["temporary_profile_id"], "owned_profile_not_new_or_report_foreign")
        original_ids = [entry["id"] for entry in catalog.get("profiles", [])]
        whole_need(len(original_ids) == len(set(original_ids)) == before["profile_count"] and
                   {hashlib.sha256(json.dumps(value, separators=(",", ":")).encode()).hexdigest() for value in original_ids} ==
                   set(before["protected_configuration"]["profiles"]), "complete_original_catalog_not_bound_to_before_archive")
        whole_need(catalog.get("active_profile_id") and hashlib.sha256(json.dumps(catalog["active_profile_id"], separators=(",", ":")).encode()).hexdigest() ==
                   before["protected_configuration"]["last_profile_sha256"], "producer_baseline_selection_not_original_archive")
        yaml_bytes = read_file(fixture_data["yaml"], "actual-test-fixture-input")
        target = typed(manifest["typedTarget"], "RuntimeTargetIdentity", "actual-fixture-target")
        whole_need(target == {"kind": "domain", "value": fixture["public_probe"]["host"], "port": 443, "protocol": "tcp", "family": "any"}, "actual_fixture_target_differs")
        flow = _json_document(read_file(manifest["flowObserverReport"], "actual-flow-observer-report-not-original-wire"))
        whole_need(flow == report[source_case["result_key"]], "original_flow_report_differs_from_workload_hashed_report")
        retained = _json_document(read_file(manifest["testClientRetainedExchanges"], "actual-retained-test-client-exchanges"))
        whole_need(all(retained.get(key, []) == flow.get(key, []) for key in ("exchanges", "scoped_preparation_exchanges")), "retained_original_exchanges_not_actual_flow")
        typed_intents = []
        captures = []
        if case != "temporary_api_expiry":
            whole_need(manifest.get("rawIntentCaptureRequired") is True and set(manifest["uiOriginals"]) == {"verification", "apply", "revoke"}, "UI_raw_capture_and_independent_originals_required")
            originals = tuple(read_file(manifest["uiOriginals"][key], "independent-intent-store-read") for key in ("verification", "apply", "revoke"))
            typed_intents = [decode(protocol, "TargetOperationIntent", raw) for raw in originals]
            entries = manifest["intentCaptureRecords"]
            whole_need(isinstance(entries, list) and len(entries) == 6, "exact_six_original_disk_files_required")
            for ordinal, reference in enumerate(entries):
                whole_need(reference.get("ordinal") == ordinal, "original_disk_capture_order_differs")
                captures.append(read_file({key: value for key, value in reference.items() if key != "ordinal"}, "original-disk-envelope"))
            raw_fact = validate_raw_intent_chain(protocol=protocol, mode=case, profile_id=profile, target=target,
                before_snapshot=before_snapshot, before_file=before_intent, captures=captures, after_file=after_intent, expected_intents=originals)
            whole_need(raw_fact["final_revision"] == decode(protocol, "TargetOperationIntentSnapshot", after_snapshot)["revision"], "final_typed_revision_differs_from_original_disk_chain")
        else:
            whole_need(manifest.get("rawIntentCaptureRequired") is False and manifest["intentCaptureRecords"] == [] and manifest["uiOriginals"] == {} and
                       before_snapshot == after_snapshot and before_intent == after_intent, "API_expiry_changed_original_pending_or_invented_UI_chain")
            raw_fact = {"API_original_pending_bytes_and_typed_revision_unchanged": True}
        whole_need({p.name for p in directory.glob("intent-capture-*.pb")} == {ref["name"] for ref in manifest["intentCaptureRecords"]}, "unreviewed_original_disk_capture_present")
        diagnostics = original_strict_leaf_diagnostics(pair.before, pair.after, candidate["app"]["sha256"])
        attempt = Path(tempfile.mkdtemp(prefix="target-whole-attempt-", dir=private))
        strict_file = attempt/"original-strict-result.json"
        fd = os.open(strict_file, os.O_WRONLY|os.O_CREAT|os.O_EXCL|os.O_NOFOLLOW, 0o600)
        with os.fdopen(fd, "w") as stream:
            json.dump(diagnostics, stream, sort_keys=True, indent=2); stream.write("\n"); stream.flush(); os.fsync(stream.fileno())
        core = validate_core_census(protocol=protocol, before_root=pair.before_root, after_root=pair.after_root,
            manifest=manifest, read_file=read_file, profile_id=profile, yaml_bytes=yaml_bytes,
            typed_intents=typed_intents, retained_exchanges=retained)
        with sqlite3.connect((pair.after_root/"no_backup/netpilot/netpilot-runtime-history.sqlite3").as_uri()+"?mode=ro", uri=True) as db:
            current_lineage, current_generation = db.execute("SELECT lineage,generation FROM core_state_meta WHERE singleton=1").fetchone()
        whole_need(all(item["state_version"]["lineage"] == current_lineage and item["state_version"]["generation"] <= current_generation
                       for item in core["mutations"].values()), "new_Core_terminal_not_in_actual_current_Core_lineage")
        host_fact = validate_target_repair_host(protocol=protocol, before_root=pair.before_root, after_root=pair.after_root,
            outer_report=report, profile_id=profile, fixture_content_sha256=core["fixture_content_sha256"], runtime_config=core["runtime_config"],
            preferences=preferences, target_lab_run=lab_run, core_facts=core)
        whole_need(host_fact.get("Host_census_validated") is True and host_fact.get("NativeReceiptSQL_checked") is True and
                   host_fact.get("currentNativeState_bound") is True, "complete_Host_native_receipt_SQL_join_required")
        native = validate_target_repair_native(protocol=protocol, mode=case, profile_id=profile, target=target, fixture=fixture,
            outer_report=report, flow_report=flow, typed_intents=typed_intents, expected_native_owner=host_fact["expected_native_owner"])
        whole_need(native.get("native_business_checked") is True and native.get("mode") == case, "complete_native_business_join_required")
        core_records = [item["result"] for item in core["mutations"].values() if item["operation"] in
                        ("apply_runtime_temporary_target_route", "apply_runtime_persistent_repair")]
        native_records = native["records"]
        whole_need(len(core_records) == len(native_records) and len({item["record_id"] for item in core_records}) == len(core_records), "native_Core_owned_record_set_differs")
        for item in native_records:
            matches = [row for row in core_records if row.get("record_id") == item["record_id"]]
            whole_need(len(matches) == 1 and matches[0].get("record_sha256") == item["record_sha256"] and
                       matches[0].get("record_revision") == item["original_record_revision"], "native_record_not_original_Core_Apply_terminal")
            revokes = [row for row in core["mutations"].values() if row["operation"] in
                       ("revoke_runtime_temporary_target_route", "revoke_runtime_persistent_repair") and
                       row["command"].get("record_id") == item["record_id"]]
            if revokes:
                whole_need(len(revokes) == 1 and revokes[0]["result"].get("record_id") == item["record_id"] and
                           revokes[0]["result"].get("record_sha256") == item["record_sha256"] and
                           revokes[0]["result"].get("record_revision") == item["record_revision"] and
                           revokes[0]["command"].get("expected_record_sha256") == item["record_sha256"],
                           "native_final_record_not_original_Core_Revoke_terminal")
            else:
                whole_need(case == "temporary_api_expiry" and item["record_id"] == flow["expiry_timing"]["record_id"],
                           "original_owned_record_has_no_exact_Revoke_or_proved_expiry")
        consumed = list(native.get("record_source_facts_for_independent_SQL_join", []))
        if "ui_original_scoped_context_protobuf_base64" in flow:
            context = decode(protocol, "RuntimeTemporaryTargetScopedContext", base64.b64decode(flow["ui_original_scoped_context_protobuf_base64"], validate=True))
            consumed.append({"grant": context["grant"]})
        whole_need(consumed, "original_setup_consent_source_not_recorded")
        confirms = [row for row in core["mutations"].values() if row["operation"] == "confirm_enhancement_grant"]
        grant_revokes = [row for row in core["mutations"].values() if row["operation"] == "revoke_enhancement_grant"]
        for source in consumed:
            grant = source["grant"]
            actual = [row for row in confirms if row["result"].get("record_id") == grant["record_id"]]
            whole_need(len(actual) == 1 and actual[0]["result"].get("record_sha256") == grant["record_sha256"] and
                       actual[0]["result"].get("revision") == grant["record_revision"] and grant["profile_id"] == profile and
                       grant["profile_content_sha256"] == core["fixture_content_sha256"] and
                       grant["configuration_revision"] == core["runtime_config"]["configuration_revision"],
                       "native_consumed_grant_not_original_Core_confirmed_source")
        for confirmed in confirms:
            record = confirmed["result"]
            revoked = [row for row in grant_revokes if row["command"].get("record_id") == record.get("record_id")]
            whole_need(len(revoked) == 1 and revoked[0]["command"].get("expected_record_sha256") == record.get("record_sha256") and
                       revoked[0]["command"].get("expected_record_revision") == record.get("revision") and
                       revoked[0]["result"].get("record_id") == record.get("record_id"), "owned_setup_grant_cleanup_not_original_Core_ref")
        whole_need(diagnostics["diagnostic_non_intent_original_strict"]["status"] == "passed" and
                   diagnostics["exact_configuration_and_selection"] and diagnostics["exact_final_profile_rule_cardinality"], "original_userdata_protection_failed")
        original_strict = diagnostics["original_strict_runtime_retention"]
        if case == "temporary_api_expiry":
            whole_need(original_strict["status"] == "passed", "API_expiry_requires_unmodified_original_strict_pass")
        else:
            whole_need(original_strict == {"status": "passed"} or original_strict == {"status": "failed", "failure": "upgrade did not retain private_documents"}, "strict_failure_outside_proved_UI_intent_transition")
        whole_need([archive_identity(Path(path)) for path in (before_archive, after_archive)] == archive_ids, "original_archives_changed_before_whole_return")
        for name, identity in used.items():
            whole_need(_byte_identity((directory/name).read_bytes()) == identity, "original_after_TAR_member_changed")
    for name, identity in tracked.items():
        whole_need(_byte_identity(Path(name).read_bytes()) == identity, "whole_input_changed_before_final_verdict")
    receipt = {"schema": "netpilot.preserved-target-whole-case.v1", "whole_retention_pass": True,
            "case": case, "run": run, "targetLabRun": lab_run, "sourceV2": candidate["sourceV2"],
            "appApkSha256": candidate["app"]["sha256"], "helperApkSha256": candidate["helper"]["sha256"],
            "original_strict_runtime_retention": original_strict, "originalUserdataProtected": True,
            "rawIntent": raw_fact, "Core": core, "Host": host_fact, "native": native,
            "beforeArchive": archive_ids[0], "afterArchive": archive_ids[1],
            "captureIndexChainValidated": True, "allOriginalInputIdentitiesRechecked": True,
            "upgrade_acceptance": False, "full_matrix_or_Stable_release_acceptance": False}
    # Facts may contain actual protobuf bytes. Preserve their explicit byte identity
    # in the receipt instead of failing later or silently coercing them to strings.
    def json_fact(value):
        if isinstance(value, bytes):
            return {"evidence_type": "bytes", "base64": base64.b64encode(value).decode(),
                    "sha256": hashlib.sha256(value).hexdigest(), "size_bytes": len(value)}
        if isinstance(value, dict):
            whole_need(all(isinstance(key, str) for key in value), "receipt_has_nonstring_key")
            return {key: json_fact(item) for key, item in value.items()}
        if isinstance(value, (list, tuple)):
            return [json_fact(item) for item in value]
        whole_need(value is None or type(value) in (bool, int, float, str), "receipt_has_unsupported_value")
        whole_need(type(value) is not float or math.isfinite(value), "receipt_has_nonfinite_value")
        return value
    receipt = json_fact(receipt)
    json.dumps(receipt, allow_nan=False)
    return receipt
