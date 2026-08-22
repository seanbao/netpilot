#!/usr/bin/env python3
"""Independent owned-UI criterion with original intent/SQLite ownership joins.

The existing strict runtime verifier is called first and its result is retained.
No old evidence, archive or acceptance result is modified. A distinct projection
may cover only an archive-bound owned Create/Delete chain between empty slots;
every new command must join this run's original intent/profile/session bytes. All remaining
strict configuration/authority/history/GC checks still run. This is neither an
upgrade pass nor full L4a/L4b acceptance. It never runs adb or restores old bytes.
"""
from __future__ import annotations

import argparse
import base64
import copy
import hashlib
import json
import os
from pathlib import Path
import re
import sqlite3
import struct
import tarfile
import tempfile

try:
    from scripts.android_preserved_ui_evidence import PreservedUiEvidenceError, validate_manifest
    from scripts.android_upgrade_retention import (
        RetentionError, archive_identity, digest, read_projection,
        unpack_private_snapshot, verify_runtime_retention,
    )
    from scripts.targetlab.verify_scoped_authority_fair20_report import Protocol, Rejected, b64, go_json, json_bytes
except ModuleNotFoundError:
    from android_preserved_ui_evidence import PreservedUiEvidenceError, validate_manifest
    from android_upgrade_retention import (
        RetentionError, archive_identity, digest, read_projection,
        unpack_private_snapshot, verify_runtime_retention,
    )
    from targetlab.verify_scoped_authority_fair20_report import Protocol, Rejected, b64, go_json, json_bytes

REVISION = re.compile(r"pti1_(?:empty|[0-9a-f]{32})")
ROOT = Path(__file__).resolve().parents[1]


class OwnedUiRetentionError(RuntimeError):
    pass


def need(condition, message):
    if not condition:
        raise OwnedUiRetentionError(message)


def varint(raw, pos):
    value = 0
    for shift in range(0, 70, 7):
        need(pos < len(raw), "empty intent protobuf is truncated")
        item = raw[pos]; pos += 1
        value |= (item & 127) << shift
        if item < 128:
            need(value < 1 << 64, "empty intent protobuf exceeds its integer bound")
            return value, pos
    raise OwnedUiRetentionError("empty intent protobuf integer is invalid")


def fields(raw):
    pos = 0; result = {}
    while pos < len(raw):
        tag, pos = varint(raw, pos)
        number, kind = tag >> 3, tag & 7
        need(number > 0 and number not in result, "empty intent protobuf field is duplicate or invalid")
        if kind == 0:
            value, pos = varint(raw, pos)
        else:
            need(kind == 2, "empty intent protobuf wire type is unsupported")
            length, pos = varint(raw, pos)
            need(length <= len(raw) - pos, "empty intent protobuf length is invalid")
            value = raw[pos:pos + length]; pos += length
        result[number] = (kind, value)
    return result


def empty_snapshot(raw):
    need(1 <= len(raw) <= 128, "typed empty intent snapshot size is invalid")
    value = fields(raw)
    need(set(value) == {1} and value[1][0] == 2,
         "intent is present or snapshot contains unreviewed fields")
    try:
        revision = value[1][1].decode("ascii")
    except UnicodeDecodeError:
        raise OwnedUiRetentionError("empty intent revision is invalid") from None
    need(REVISION.fullmatch(revision) is not None, "empty intent revision is not canonical")
    return revision


def document_projection(path):
    if not path.exists():
        return {"state": "absent"}
    need(path.is_file() and not path.is_symlink() and path.stat().st_size <= 16 * 1024 * 1024,
         "protected document is invalid")
    raw = path.read_bytes()
    return {"state": "present", "size_bytes": len(raw),
            "content_sha256": hashlib.sha256(raw).hexdigest()}


def intent_record(raw, protocol):
    need(40 <= len(raw) <= 40 * 1024, "captured intent envelope exceeds its bound")
    magic, length = struct.unpack(">II", raw[:8])
    need(magic == 0x4e505431 and length == len(raw) - 40 and
         raw[8:40] == hashlib.sha256(raw[40:]).digest(), "captured intent envelope integrity failed")
    record = protocol.decode("TargetOperationIntentDiskRecord", raw[40:])
    need(record.get("schema_version") == 1 and isinstance(record.get("snapshot"), dict),
         "captured intent schema or snapshot differs")
    # Keep exact nested semantic bytes for the Delete hash. Re-encoding a decoded
    # value could hide an unknown field or accidentally change an original hash.
    snapshot_raw = fields(raw[40:])[2][1]
    parts = fields(snapshot_raw)
    return record, parts.get(2, (None, None))[1]


def sqlite_rows(root, relative, table):
    path = root / relative
    need(path.is_file() and not path.is_symlink(), "required original command database is unavailable")
    with sqlite3.connect(path.as_uri() + "?mode=ro", uri=True) as db:
        db.row_factory = sqlite3.Row
        rows = [dict(row) for row in db.execute('SELECT * FROM "' + table + '" LIMIT 100001')]
    need(len(rows) <= 100000, "command evidence exceeds its bound")
    return rows


def checked_archive(archive, expected, manifest, prefix, protocol):
    need(archive.is_file() and not archive.is_symlink(), "private archive is unavailable")
    need(expected.get("private_archive") == archive_identity(archive), "private archive does not match its captured identity")
    with tempfile.TemporaryDirectory(prefix="netpilot-owned-ui-private-") as temporary:
        root = Path(temporary)
        unpack_private_snapshot(archive, root)
        actual = read_projection(root)
        need(all(key == "captured_unix_ms" or value == expected.get(key) for key, value in actual.items()),
             "private archive projection differs from the captured evidence")
        intent = root / "no_backup/netpilot-target-intent/intent.pb"
        draft = root / "no_backup/netpilot-rule-drafts/documents.pb"
        projection = document_projection(intent)
        need(projection == manifest.get(prefix + "TargetIntentFile"), "typed intent file is not bound to the actual archive")
        need(document_projection(draft) == manifest.get(prefix + "RuleDraftFile"),
             "rule draft file is not bound to the actual archive")
        try:
            snapshot = base64.b64decode(manifest[prefix + "TargetIntentSnapshot"], validate=True)
        except (KeyError, ValueError, TypeError):
            raise OwnedUiRetentionError("typed empty intent snapshot is missing or invalid") from None
        revision = empty_snapshot(snapshot)
        if projection["state"] == "absent":
            need(revision == "pti1_empty", "absent file does not match the typed empty slot")
        else:
            raw = intent.read_bytes()
            need(40 <= len(raw) <= 40 * 1024, "private intent envelope exceeds its bound")
            magic, length = struct.unpack(">II", raw[:8])
            need(magic == 0x4e505431 and length == len(raw) - 40 and
                 raw[8:40] == hashlib.sha256(raw[40:]).digest(), "private intent envelope integrity failed")
            record = fields(raw[40:])
            need(set(record) == {1, 2, 3, 4, 5} and record[1] == (0, 1) and record[2] == (2, snapshot),
                 "private intent is not the exact typed empty tombstone")
            need(record[3][0] == record[4][0] == record[5][0] == 2, "private intent tombstone types differ")
            try:
                previous, deleted, sha = (record[key][1].decode("ascii") for key in (3, 4, 5))
            except UnicodeDecodeError:
                raise OwnedUiRetentionError("private intent tombstone metadata is invalid") from None
            need(revision != "pti1_empty" and REVISION.fullmatch(previous) is not None and
                 previous not in ("pti1_empty", revision) and re.fullmatch(r"toi1_[0-9a-f]{32}", deleted) is not None and
                 re.fullmatch(r"sha256:[0-9a-f]{64}", sha) is not None,
                 "private intent tombstone metadata is not canonical")
        core_path = "no_backup/netpilot/netpilot-runtime-history.sqlite3"
        host_path = "no_backup/netpilot-platform-state-v1.db"
        captures = []
        if prefix == "final":
            entries = manifest.get("intentCaptureRecords")
            need(isinstance(entries, list) and len(entries) == 4, "passive original intent capture chain is incomplete")
            directory = root / "no_backup/preserved-ui" / manifest["run"]
            need(directory.is_dir() and not directory.is_symlink(), "original intent capture directory is unavailable")
            for index, entry in enumerate(entries):
                need(isinstance(entry, dict) and set(entry) == {"name", "sha256", "bytes"}, "original intent capture metadata differs")
                sha = entry.get("sha256")
                need(isinstance(sha, str) and re.fullmatch(r"[0-9a-f]{64}", sha) and
                     entry.get("name") == f"intent-capture-{index}-{sha}.pb", "original intent capture identity differs")
                path = directory / entry["name"]
                need(path.is_file() and not path.is_symlink() and path.stat().st_size <= 40 * 1024,
                     "original intent capture file is unavailable")
                raw = path.read_bytes()
                need(len(raw) == entry.get("bytes") and hashlib.sha256(raw).hexdigest() == sha,
                     "original intent capture bytes differ")
                captures.append(raw)
            need(set(path.name for path in directory.glob("intent-capture-*.pb")) == {entry["name"] for entry in entries},
                 "unreviewed original intent captures remain")
        return {"projection": projection, "revision": revision,
                "record": None if projection["state"] == "absent" else intent_record(intent.read_bytes(), protocol)[0],
                "raw": None if projection["state"] == "absent" else intent.read_bytes(), "captures": captures,
                "core": sqlite_rows(root, core_path, "core_mutation_journal") +
                        sqlite_rows(root, core_path, "core_mutation_journal_history"),
                "host": sqlite_rows(root, host_path, "host_commands"),
                "effects": sqlite_rows(root, host_path, "host_command_effects")}


def original_capture_chain(before, after, manifest, protocol):
    revision = before["revision"]; pending = None; commands = []
    seen_revisions = {revision}
    for raw in after["captures"]:
        record, semantic = intent_record(raw, protocol)
        snapshot = record["snapshot"]
        next_revision = snapshot.get("revision")
        need(record.get("previous_revision") == revision and isinstance(next_revision, str) and
             REVISION.fullmatch(next_revision) and next_revision not in seen_revisions,
             "original intent revision chain has a missing or foreign transition")
        seen_revisions.add(next_revision)
        intent = snapshot.get("intent")
        if intent is not None:
            need(pending is None and semantic is not None and
                 not record.get("deleted_intent_id") and not record.get("deleted_intent_sha256"),
                 "original intent Create does not match an empty predecessor")
            need(set(intent) <= {"intent_id", "created_unix_ms", "profile_display_name", "enhancement_grant_confirm", "enhancement_grant_revoke"} and
                 re.fullmatch(r"toi1_[0-9a-f]{32}", intent.get("intent_id", "")) and
                 type(intent.get("created_unix_ms")) is int and intent["created_unix_ms"] > 0,
                 "captured intent is not a canonical owned grant operation")
            names = [key for key in ("enhancement_grant_confirm", "enhancement_grant_revoke") if key in intent]
            need(len(names) == 1, "captured intent has no reviewed grant command")
            name = names[0]; operation = "confirm_enhancement_grant" if name.endswith("confirm") else "revoke_enhancement_grant"
            value = intent[name]; command, ref = value.get("command"), value.get("mutation_ref")
            need(isinstance(command, dict) and command.get("profile_id") == manifest["ownedProfile"] and
                 isinstance(ref, dict) and ref.get("operation") == (159 if name.endswith("confirm") else 160),
                 "captured intent belongs to a foreign profile or operation")
            commands.append((operation, command, ref))
            pending = (intent["intent_id"], "sha256:" + hashlib.sha256(semantic).hexdigest())
        else:
            need(pending is not None and (record.get("deleted_intent_id"), record.get("deleted_intent_sha256")) == pending,
                 "empty tombstone does not delete the exact captured original intent")
            pending = None
        revision = next_revision
    need(pending is None and revision == after["revision"] and
         after["captures"][-1] == after["raw"] and
         [value[0] for value in commands] == ["confirm_enhancement_grant", "revoke_enhancement_grant"],
         "original capture chain does not reach the actual final empty tombstone")
    return commands


def raw_bytes(value):
    need(isinstance(value, (str, bytes)), "original canonical command bytes are missing")
    return value.encode("utf-8") if isinstance(value, str) else value


def canonical_payload(value, *, host=False):
    raw = raw_bytes(value)
    need(1 <= len(raw) <= 65536, "canonical command payload exceeds its bound")
    decoded = json_bytes(raw)
    need(isinstance(decoded, dict), "canonical command payload is not an object")
    # Both producers retain Go-compatible lexical order and escaping.
    encoded = go_json(decoded, sort=True)
    need(raw == encoded, "original command payload is not canonical")
    return decoded, hashlib.sha256(raw).hexdigest()


def joined_core_commands(before, after, manifest, commands):
    original = {row["logical_id"] for row in before["core"]}
    added = [row for row in after["core"] if row["logical_id"] not in original]
    need(added, "run-owned Core journal evidence is missing")
    owned = manifest["ownedProfile"]; run = manifest["run"]
    group = "PreservedUi-" + run
    yaml = f"mode: rule\nproxy-groups:\n  - name: {group}\n    type: select\n    proxies: [DIRECT]\nrules:\n  - MATCH,{group}\n".encode()
    fixture_sha = "sha256:" + hashlib.sha256(yaml).hexdigest()
    source = "netpilot-ui-" + run
    document_name = source + ".yaml"
    need(manifest.get("fixtureSha") == fixture_sha and manifest.get("documentName") == document_name and
         manifest.get("ownedProfileSourceName", source) == source and
         manifest.get("documentExpectedBytes") == len(yaml), "run-owned import source or full YAML hash differs")
    by_id = {}
    for row in added:
        payload, sha = canonical_payload(row["payload"])
        need(row.get("payload_sha256") == sha and row.get("fingerprint") == "sha256:" + sha,
             "new Core command payload hash differs")
        op = row["operation"]
        need(op in ("save_profile", "delete_profile", "confirm_enhancement_grant", "revoke_enhancement_grant"),
             "a new Core command is outside the owned UI scenario")
        if op == "save_profile":
            need(set(payload) <= {"content_descriptor", "source_name", "initial_routing_policy"} and
                 payload.get("source_name") == source and
                 payload.get("content_descriptor") == {"content_sha256": fixture_sha, "content_size_bytes": len(yaml)},
                 "new save is not the exact run-owned import")
            if "initial_routing_policy" in payload:
                need(payload["initial_routing_policy"] == {"built_in": {
                    "expected_profile_content_sha256": fixture_sha,
                    "ref": {"id": "smart-balanced-v1", "version": 2}}},
                     "run-owned import carries an unreviewed initial policy")
        else:
            need(payload.get("profile_id") == owned, "a new Core command belongs to a foreign profile")
            if op == "delete_profile":
                need(set(payload) == {"profile_id", "owner"} and isinstance(payload.get("owner"), dict),
                     "owned deletion has no catalog CAS proof")
                owner = payload["owner"]; summary = owner.get("summary", {})
                need(owner.get("catalog_active_profile_id") == owned and summary.get("id") == owned and
                     summary.get("source_name") == source and summary.get("content_sha256") == fixture_sha and
                     summary.get("content_size_bytes") == len(yaml), "owned deletion catalog/source proof differs")
        by_id.setdefault(row["logical_id"], []).append((row, payload))
    need({rows[0][0]["operation"] for rows in by_id.values()} ==
         {"save_profile", "delete_profile", "confirm_enhancement_grant", "revoke_enhancement_grant"} and len(by_id) == 4,
         "run-owned Core command set is incomplete or contains extra identities")
    for rows in by_id.values():
        need(any(row["state"] == "committed" for row, _ in rows), "a run-owned Core command has no committed receipt")
        for row, _ in rows:
            if row["state"] == "committed":
                result = raw_bytes(row["result"])
                need(row.get("result_sha256") == hashlib.sha256(result).hexdigest(), "owned Core receipt bytes differ")
                decoded = json_bytes(result)
                if row["operation"] == "save_profile":
                    need(decoded.get("profile_id") == owned, "run-owned import receipt names a foreign profile")
    for operation, command, ref in commands:
        rows = by_id.get(ref.get("logical_id"), [])
        need(rows, "captured original grant command has no SQLite admission")
        for row, payload in rows:
            need(row["operation"] == operation and payload == command and
                 row.get("fingerprint") == ref.get("payload_fingerprint") and
                 row.get("created_unix_ms") == ref.get("created_unix_ms") and
                 row.get("expires_unix_ms") == ref.get("expires_unix_ms"),
                 "captured original intent differs from its exact SQLite command identity")
    return len(by_id)


def owned_status(manifest, key, protocol):
    status = protocol.decode("TunnelStatusResponse", b64(manifest.get(key), 65536))
    lifecycle = status.get("lifecycle", {})
    cursor = lifecycle.get("session", {}).get("session")
    version = lifecycle.get("host_state_version")
    need(lifecycle.get("profile_id") == manifest["ownedProfile"] and isinstance(cursor, dict) and
         isinstance(version, dict) and cursor.get("ref", {}).get("opaque_id") and
         type(cursor.get("ref", {}).get("generation")) is int and cursor["ref"]["generation"] > 0,
         "actual owned tunnel/session typed proof is missing")
    return cursor, version


def joined_host_commands(before, after, manifest, protocol):
    original = {row["logical_id"] for row in before["host"]}
    added = [row for row in after["host"] if row["logical_id"] not in original]
    need(len(added) == 2 and {row["operation"] for row in added} == {"OPERATION_START_TUNNEL", "OPERATION_STOP_TUNNEL"},
         "run-owned Host command set is incomplete or contains a foreign command")
    running, _ = owned_status(manifest, "ownedRunningStatus", protocol)
    stopped, stop_version = owned_status(manifest, "ownedUiStopStatus", protocol)
    need(running["ref"] == stopped["ref"], "UI Stop does not target the originally owned running session")
    for row in added:
        payload, sha = canonical_payload(row["canonical_payload"], host=True)
        need(row.get("payload_fingerprint") == "sha256:" + sha and row.get("state") == "committed",
             "owned Host command hash or committed receipt differs")
        if row["operation"] == "OPERATION_START_TUNNEL":
            need(set(payload) <= {"expected_host_state_version", "expected_tunnel", "profile_id", "smart_routing"} and
                 payload.get("profile_id") == manifest["ownedProfile"], "new Host Start belongs to a foreign profile")
            effects = [effect for effect in after["effects"] if effect.get("command_logical_id") == row["logical_id"] and
                       effect.get("kind") == "start_native_tunnel" and effect.get("state") == "succeeded"]
            need(effects and all((effect.get("desired_token"), effect.get("desired_generation")) ==
                 (running["ref"]["opaque_id"], running["ref"]["generation"]) for effect in effects),
                 "owned Start lacks its original native effect/session join")
        else:
            need(payload == {"expected_host_state_version": stop_version, "expected_tunnel": stopped,
                             "reason": "TUNNEL_STOP_REASON_USER"}, "UI Stop does not use its exact captured owner CAS")
            need((row.get("target_token"), row.get("target_generation"), row.get("target_revision"), row.get("target_updated_unix_ms")) ==
                 (stopped["ref"]["opaque_id"], stopped["ref"]["generation"], stopped.get("revision"), stopped.get("updated_unix_ms")),
                 "UI Stop durable target differs from its canonical captured cursor")
    new_effects = [row for row in after["effects"] if row["effect_id"] not in {old["effect_id"] for old in before["effects"]}]
    need(new_effects and all(row.get("command_logical_id") in {command["logical_id"] for command in added} for row in new_effects),
         "a new Host effect belongs to a command outside this owned scenario")
    return len(added)


def verify_owned_ui(before, after, manifest, run, apk_sha256, before_archive, after_archive):
    try:
        receipt = validate_manifest(manifest, run)
    except PreservedUiEvidenceError as failure:
        raise OwnedUiRetentionError(str(failure)) from None
    need(manifest.get("group") == "PreservedUi-" + run and
         isinstance(manifest.get("ownedProfile"), str) and bool(manifest["ownedProfile"]),
         "owned UI profile/group identity is incomplete")
    need(before.get("profile_count") == after.get("profile_count") == len(manifest["originalProfiles"]),
         "owned UI did not restore the exact original profile cardinality")
    need(before.get("protected_configuration") == after.get("protected_configuration"),
         "owned UI changed an original profile, policy, rule, app scope or selection")
    configuration = before["protected_configuration"]
    need(digest(manifest.get("originalActive")) == configuration.get("last_profile_sha256") and
         digest(manifest["ownedProfile"]) not in configuration.get("profiles", {}),
         "run-owned profile is not distinct from the original selection/directory")
    try:
        verify_runtime_retention(before, after, apk_sha256)
        strict = "passed"
    except RetentionError as failure:
        need(str(failure) == "upgrade did not retain private_documents", "strict retention failed outside the empty-slot criterion")
        strict = "failed_private_documents"
    protocol = Protocol((ROOT / "contracts/netpilot/v1/schema.pb").read_bytes())
    need(manifest.get("controlSchemaFingerprint") == protocol.fingerprint,
         "owned UI proof is not bound to the current source descriptor")
    old_intent = checked_archive(before_archive, before, manifest, "original", protocol)
    new_intent = checked_archive(after_archive, after, manifest, "final", protocol)
    commands = original_capture_chain(old_intent, new_intent, manifest, protocol)
    core_count = joined_core_commands(old_intent, new_intent, manifest, commands)
    host_count = joined_host_commands(old_intent, new_intent, manifest, protocol)
    need(manifest.get("originalRuleDraftFile") == manifest.get("finalRuleDraftFile"), "original rule draft bytes changed")
    old_documents, new_documents = before["private_documents"], after["private_documents"]
    need(set(old_documents) == set(new_documents) and "target_intent" in old_documents and
         all(old_documents[key] == new_documents[key] for key in old_documents if key != "target_intent"),
         "a protected document outside the empty intent slot changed")
    # This is a separate, evidence-bound semantic projection. Original captures
    # and the strict failure above stay untouched and are reported independently.
    projected_before, projected_after = copy.deepcopy(before), copy.deepcopy(after)
    for value in (projected_before, projected_after):
        value["private_documents"]["target_intent"] = {"owned_ui_verified_empty_slot": True}
    verify_runtime_retention(projected_before, projected_after, apk_sha256)
    return {**receipt, "criterion": "netpilot.owned-ui-original-command-join.v2", "owned_ui_retention": "passed",
            "original_strict_runtime_retention": strict,
            "empty_intent_file_changed": old_intent["projection"] != new_intent["projection"],
            "actual_private_archives_and_typed_empty_snapshots_verified": True,
            "original_intent_create_delete_bytes_and_sqlite_commands_joined": True,
            "new_owned_core_commands": core_count, "new_owned_host_commands": host_count,
            "upgrade_acceptance": False, "full_l4a_l4b_acceptance": False}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("before", "after", "manifest", "before-archive", "after-archive", "app-apk", "strict-out", "out"):
        parser.add_argument("--" + name, type=Path, required=True)
    parser.add_argument("--run", required=True)
    args = parser.parse_args()
    try:
        need(not args.out.exists() and not args.out.is_symlink() and
             not args.strict_out.exists() and not args.strict_out.is_symlink(), "receipt output already exists")
        before, after = json.loads(args.before.read_text()), json.loads(args.after.read_text())
        apk_sha256 = hashlib.sha256(args.app_apk.read_bytes()).hexdigest()
        strict_receipt = {"strict_runtime_retention": "passed", "original_evidence_modified": False}
        try:
            verify_runtime_retention(before, after, apk_sha256)
        except RetentionError as failure:
            strict_receipt.update(strict_runtime_retention="failed", failure=str(failure))
        fd = os.open(args.strict_out, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
        with os.fdopen(fd, "w") as stream:
            json.dump(strict_receipt, stream, indent=2); stream.write("\n")
        receipt = verify_owned_ui(before, after,
            json.loads(args.manifest.read_text()), args.run, apk_sha256,
            args.before_archive, args.after_archive)
        fd = os.open(args.out, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
        with os.fdopen(fd, "w") as stream:
            json.dump(receipt, stream, indent=2); stream.write("\n")
        print(json.dumps(receipt, sort_keys=True))
        return 0
    except (OwnedUiRetentionError, RetentionError, Rejected, OSError, ValueError, KeyError, TypeError, sqlite3.Error, tarfile.TarError) as failure:
        detail = str(failure) if isinstance(failure, (OwnedUiRetentionError, RetentionError)) else type(failure).__name__
        print("owned UI retention failed: " + detail, file=os.sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
