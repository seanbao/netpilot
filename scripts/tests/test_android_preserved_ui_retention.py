import base64
import copy
import hashlib
import json
from pathlib import Path
import sqlite3
import struct
import tarfile
import tempfile
import unittest

from scripts.android_preserved_ui_retention import (
    OwnedUiRetentionError, document_projection, empty_snapshot, verify_owned_ui,
)
from scripts.android_upgrade_retention import RetentionError, archive_identity, verify_runtime_retention
from scripts.targetlab.verify_scoped_authority_fair20_report import Protocol, Rejected, go_json
from scripts.tests.test_android_upgrade_retention import create_snapshot, evidence


RUN = "1" * 32
APK = "a" * 64
OWNED = "synthetic-owned-profile"
ROOT = Path(__file__).resolve().parents[2]
PROTOCOL = Protocol((ROOT / "contracts/netpilot/v1/schema.pb").read_bytes())


def vi(value):
    result = bytearray()
    while value > 127:
        result.append(value & 127 | 128); value >>= 7
    result.append(value)
    return bytes(result)


def field(number, value):
    if isinstance(value, int):
        return vi(number << 3) + vi(value)
    if isinstance(value, str):
        value = value.encode()
    return vi(number << 3 | 2) + vi(len(value)) + value


def encode(name, value):
    rows = PROTOCOL.messages["netpilot.v1." + name]
    result = b""
    for number, row in sorted(rows.items()):
        if row["name"] not in value:
            continue
        item = value[row["name"]]
        if row["type"] == 11:
            item = encode(row["target"].removeprefix("netpilot.v1."), item)
        result += field(number, item)
    return result


def envelope(record):
    payload = encode("TargetOperationIntentDiskRecord", record)
    return struct.pack(">II", 0x4e505431, len(payload)) + hashlib.sha256(payload).digest() + payload


def tombstone(revision, previous, deleted="toi1_" + "b" * 32, sha="sha256:" + "c" * 64):
    return {"schema_version": 1, "snapshot": {"revision": revision}, "previous_revision": previous,
            "deleted_intent_id": deleted, "deleted_intent_sha256": sha}


def insert(db, table, values):
    db.execute('INSERT INTO "' + table + '" (' + ','.join(values) + ') VALUES (' + ','.join('?' for _ in values) + ')', tuple(values.values()))


class AndroidPreservedUiRetentionTest(unittest.TestCase):
    def fixture(self, directory):
        root = Path(directory)
        original = tombstone("pti1_" + "d" * 32, "pti1_" + "e" * 32)
        group = "PreservedUi-" + RUN
        yaml = f"mode: rule\nproxy-groups:\n  - name: {group}\n    type: select\n    proxies: [DIRECT]\nrules:\n  - MATCH,{group}\n".encode()
        fixture_sha = "sha256:" + hashlib.sha256(yaml).hexdigest()
        source_name = "netpilot-ui-" + RUN
        confirm = {"expected_collection_revision": "sha256:" + "1" * 64,
                   "expected_slot_revision": "sha256:" + "2" * 64, "profile_id": OWNED,
                   "review_id": "egrp1:review", "review_sha256": "sha256:" + "3" * 64}
        revoke = {"expected_collection_revision": "sha256:" + "4" * 64,
                  "expected_record_revision": 1, "expected_record_sha256": "sha256:" + "5" * 64,
                  "expected_slot_revision": "sha256:" + "6" * 64, "profile_id": OWNED, "record_id": "owned-grant"}
        refs = []; records = []; revision = original["snapshot"]["revision"]
        for index, (name, command, operation) in enumerate((("enhancement_grant_confirm", confirm, 159), ("enhancement_grant_revoke", revoke, 160))):
            ref = {"logical_id": "synthetic-grant-" + str(index), "operation": operation,
                   "payload_fingerprint": "sha256:" + hashlib.sha256(go_json(command, sort=True)).hexdigest(),
                   "created_unix_ms": 100 + index, "expires_unix_ms": 1000 + index}
            refs.append(ref)
            intent = {"intent_id": "toi1_" + str(index + 1) * 32, "created_unix_ms": 100 + index,
                      "profile_display_name": source_name, name: {"command": command, "mutation_ref": ref}}
            created = {"schema_version": 1, "previous_revision": revision,
                       "snapshot": {"revision": "pti1_" + str(index * 2 + 1) * 32, "intent": intent}}
            deleted = tombstone("pti1_" + str(index * 2 + 2) * 32, created["snapshot"]["revision"],
                                intent["intent_id"], "sha256:" + hashlib.sha256(encode("TargetOperationIntent", intent)).hexdigest())
            records += [envelope(created), envelope(deleted)]
            revision = deleted["snapshot"]["revision"]
        cursor = {"ref": {"opaque_id": "owned-session-token", "generation": 7}, "revision": 12, "updated_unix_ms": 250}
        version = {"generation": 15, "lineage": "host-lineage"}
        status = {"lifecycle": {"profile_id": OWNED, "session": {"session": cursor}, "host_state_version": version}}
        manifest = {"schema": "preserved-ui-v1", "run": RUN, "cleanupVerified": True,
                    "cleanupFailedSteps": [], "fullNativeResourceGateAccepted": False,
                    "originalProfiles": ["synthetic-original-profile"], "originalActive": "p",
                    "ownedProfile": OWNED, "group": group, "controlSchemaFingerprint": PROTOCOL.fingerprint,
                    "fixtureSha": fixture_sha, "ownedProfileSourceName": source_name,
                    "documentName": source_name + ".yaml", "documentExpectedBytes": len(yaml),
                    "ownedRunningStatus": base64.b64encode(encode("TunnelStatusResponse", status)).decode(),
                    "ownedUiStopStatus": base64.b64encode(encode("TunnelStatusResponse", status)).decode()}
        states = []
        for label, raw in (("before", envelope(original)), ("after", records[-1])):
            source = root / label
            create_snapshot(source)
            intent = source / "no_backup/netpilot-target-intent/intent.pb"
            intent.write_bytes(raw)
            if label == "after":
                captures = source / "no_backup/preserved-ui" / RUN
                captures.mkdir(parents=True)
                entries = []
                for index, record in enumerate(records):
                    sha = hashlib.sha256(record).hexdigest(); name = f"intent-capture-{index}-{sha}.pb"
                    (captures / name).write_bytes(record)
                    entries.append({"name": name, "sha256": sha, "bytes": len(record)})
                manifest["intentCaptureRecords"] = entries
                core_path = source / "no_backup/netpilot/netpilot-runtime-history.sqlite3"
                with sqlite3.connect(core_path) as db:
                    commands = [("save", "save_profile", {"content_descriptor": {"content_sha256": fixture_sha, "content_size_bytes": len(yaml)},
                                 "source_name": source_name, "initial_routing_policy": {"built_in": {
                                 "expected_profile_content_sha256": fixture_sha, "ref": {"id": "smart-balanced-v1", "version": 2}}}}, {"profile_id": OWNED}),
                                (refs[0]["logical_id"], "confirm_enhancement_grant", confirm, {"state": "active"}),
                                (refs[1]["logical_id"], "revoke_enhancement_grant", revoke, {"state": "revoked"}),
                                ("delete", "delete_profile", {"profile_id": OWNED, "owner": {"catalog_active_profile_id": OWNED,
                                 "summary": {"id": OWNED, "source_name": source_name, "content_sha256": fixture_sha, "content_size_bytes": len(yaml)}}}, {})]
                    for logical_id, op, payload, result in commands:
                        body = go_json(payload, sort=True); receipt = go_json(result)
                        reference = next((ref for ref in refs if ref["logical_id"] == logical_id), {"created_unix_ms": 100, "expires_unix_ms": 1000})
                        insert(db, "core_mutation_journal", {"logical_id": logical_id, "operation": op,
                            "fingerprint": "sha256:" + hashlib.sha256(body).hexdigest(), "payload_sha256": hashlib.sha256(body).hexdigest(),
                            "payload": body, "state": "committed", "created_unix_ms": reference["created_unix_ms"],
                            "expires_unix_ms": reference["expires_unix_ms"], "result": receipt, "result_sha256": hashlib.sha256(receipt).hexdigest()})
                with sqlite3.connect(source / "no_backup/netpilot-platform-state-v1.db") as db:
                    for column, kind in (("target_token", "TEXT"), ("target_generation", "INTEGER"), ("target_revision", "INTEGER"), ("target_updated_unix_ms", "INTEGER")):
                        db.execute(f"ALTER TABLE host_commands ADD COLUMN {column} {kind}")
                    for column, kind in (("desired_token", "TEXT"), ("desired_generation", "INTEGER")):
                        db.execute(f"ALTER TABLE host_command_effects ADD COLUMN {column} {kind}")
                    start = {"profile_id": OWNED, "expected_host_state_version": version, "expected_tunnel": {"absent": True}}
                    stop = {"expected_host_state_version": version, "expected_tunnel": cursor, "reason": "TUNNEL_STOP_REASON_USER"}
                    for logical_id, op, command in (("owned-start", "OPERATION_START_TUNNEL", start), ("owned-stop", "OPERATION_STOP_TUNNEL", stop)):
                        body = go_json(command, sort=True)
                        row = {"logical_id": logical_id, "operation": op, "payload_fingerprint": "sha256:" + hashlib.sha256(body).hexdigest(),
                               "canonical_payload": body, "state": "committed", "created_unix_ms": 100, "expires_unix_ms": 1000}
                        if logical_id == "owned-stop":
                            row.update(target_token=cursor["ref"]["opaque_id"], target_generation=7, target_revision=12, target_updated_unix_ms=250)
                        insert(db, "host_commands", row)
                    insert(db, "host_command_effects", {"effect_id": "owned-effect", "command_logical_id": "owned-start",
                        "kind": "start_native_tunnel", "state": "succeeded", "attempt": 1,
                        "desired_token": cursor["ref"]["opaque_id"], "desired_generation": 7})
            prefix = "original" if label == "before" else "final"
            manifest[prefix + "TargetIntentSnapshot"] = base64.b64encode(field(1, (original if label == "before" else deleted)["snapshot"]["revision"])).decode()
            manifest[prefix + "TargetIntentFile"] = document_projection(intent)
            manifest[prefix + "RuleDraftFile"] = document_projection(source / "no_backup/netpilot-rule-drafts/documents.pb")
            states.append(self.archive(root, label))
        return states[0][0], states[1][0], manifest, states[0][1], states[1][1]

    def archive(self, root, label):
        source = root / label
        value = evidence(source, APK)
        archive = root / (label + ".tar")
        with tarfile.open(archive, "w") as output:
            output.add(source / "no_backup", arcname="no_backup")
        value["private_archive"] = archive_identity(archive)
        return value, archive

    def test_separate_criterion_joins_original_bytes_and_commands_without_relabeling_or_mutating(self):
        with tempfile.TemporaryDirectory() as directory:
            before, after, manifest, old, new = self.fixture(directory)
            originals = copy.deepcopy((before, after))
            with self.assertRaisesRegex(RetentionError, "private_documents"):
                verify_runtime_retention(before, after, APK)
            receipt = verify_owned_ui(before, after, manifest, RUN, APK, old, new)
            self.assertEqual("passed", receipt["owned_ui_retention"])
            self.assertEqual("failed_private_documents", receipt["original_strict_runtime_retention"])
            self.assertEqual(4, receipt["new_owned_core_commands"])
            self.assertEqual(2, receipt["new_owned_host_commands"])
            self.assertFalse(receipt["full_l4a_l4b_acceptance"])
            self.assertEqual(originals, (before, after))

    def test_owned_profile_stem_differs_from_document_name_and_legacy_manifest_remains_exact(self):
        with tempfile.TemporaryDirectory() as directory:
            before, after, manifest, old, new = self.fixture(directory)
            self.assertNotEqual(manifest["ownedProfileSourceName"], manifest["documentName"])
            self.assertEqual(manifest["ownedProfileSourceName"] + ".yaml", manifest["documentName"])
            self.assertEqual(49, len(manifest["documentName"]))
            legacy = {key: value for key, value in manifest.items() if key != "ownedProfileSourceName"}
            self.assertEqual("passed", verify_owned_ui(before, after, legacy, RUN, APK, old, new)["owned_ui_retention"])
            for change in ({"ownedProfileSourceName": "foreign-profile-name"},
                           {"documentName": "netpilot-ui-" + RUN + "-foreign.yaml"}):
                with self.subTest(change=change), self.assertRaises(OwnedUiRetentionError):
                    verify_owned_ui(before, after, {**legacy, **change}, RUN, APK, old, new)

    def test_save_and_delete_payload_names_must_bind_exact_owned_stem(self):
        for operation in ("save_profile", "delete_profile"):
            with self.subTest(operation=operation), tempfile.TemporaryDirectory() as directory:
                before, after, manifest, old, new = self.fixture(directory)
                root = Path(directory)
                with sqlite3.connect(root / "after/no_backup/netpilot/netpilot-runtime-history.sqlite3") as db:
                    rows = db.execute("SELECT logical_id,payload FROM core_mutation_journal WHERE operation=?", (operation,)).fetchall()
                    self.assertTrue(rows)
                    for logical_id, payload in rows:
                        command = json.loads(payload)
                        if operation == "save_profile":
                            command["source_name"] = "foreign-profile-name"
                        else:
                            command["owner"]["summary"]["source_name"] = "foreign-profile-name"
                        raw = go_json(command, sort=True)
                        sha = hashlib.sha256(raw).hexdigest()
                        db.execute("UPDATE core_mutation_journal SET payload=?,payload_sha256=?,fingerprint=? WHERE logical_id=?",
                                   (raw, sha, "sha256:" + sha, logical_id))
                after, new = self.archive(root, "after")
                with self.assertRaises(OwnedUiRetentionError):
                    verify_owned_ui(before, after, manifest, RUN, APK, old, new)

    def test_live_intent_unknown_fields_and_duplicate_revision_cannot_be_exempted(self):
        raw = field(1, b"pti1_empty")
        for changed in (raw + field(2, b""), raw + field(3, b"unreviewed"), raw + field(1, b"pti1_empty")):
            with self.subTest(changed=changed), self.assertRaises(OwnedUiRetentionError):
                empty_snapshot(changed)

    def test_manifest_tampering_foreign_profile_and_missing_capture_fail_closed(self):
        with tempfile.TemporaryDirectory() as directory:
            before, after, original, old, new = self.fixture(directory)
            for change in ({"finalTargetIntentFile": {"state": "absent"}},
                           {"finalTargetIntentSnapshot": base64.b64encode(field(1, b"pti1_empty")).decode()},
                           {"ownedProfile": "p"}, {"originalActive": "another-original"},
                           {"cleanupVerified": False}, {"intentCaptureRecords": original["intentCaptureRecords"][1:]},
                           {"controlSchemaFingerprint": "sha256:" + "0" * 64}):
                with self.subTest(change=change), self.assertRaises((OwnedUiRetentionError, RetentionError)):
                    verify_owned_ui(before, after, {**original, **change}, RUN, APK, old, new)

    def test_foreign_new_core_or_host_command_and_changed_raw_capture_are_rejected(self):
        for kind in ("core", "host", "capture", "tombstone"):
            with self.subTest(kind=kind), tempfile.TemporaryDirectory() as directory:
                before, after, manifest, old, new = self.fixture(directory)
                root = Path(directory)
                if kind == "capture":
                    path = root / "after/no_backup/preserved-ui" / RUN / manifest["intentCaptureRecords"][0]["name"]
                    path.write_bytes(path.read_bytes()[:-1] + b"X")
                elif kind == "tombstone":
                    # A structurally valid canonical empty tombstone is insufficient:
                    # its Delete ID/hash must join the actual captured Create.
                    raw = envelope(tombstone("pti1_" + "4" * 32, "pti1_" + "3" * 32))
                    path = root / "after/no_backup/netpilot-target-intent/intent.pb"; path.write_bytes(raw)
                    manifest["finalTargetIntentFile"] = document_projection(path)
                else:
                    relative = "no_backup/netpilot/netpilot-runtime-history.sqlite3" if kind == "core" else "no_backup/netpilot-platform-state-v1.db"
                    with sqlite3.connect(root / "after" / relative) as db:
                        if kind == "core":
                            payload = go_json({"profile_id": "foreign-profile"}, sort=True); sha = hashlib.sha256(payload).hexdigest()
                            insert(db, "core_mutation_journal", {"logical_id": "foreign", "operation": "delete_profile", "fingerprint": "sha256:" + sha,
                                "payload_sha256": sha, "payload": payload, "state": "rejected_terminal"})
                        else:
                            payload = go_json({"profile_id": "foreign-profile"}, sort=True)
                            insert(db, "host_commands", {"logical_id": "foreign", "operation": "OPERATION_START_TUNNEL", "canonical_payload": payload, "state": "committed"})
                after, new = self.archive(root, "after")
                with self.assertRaises((OwnedUiRetentionError, RetentionError, Rejected)):
                    verify_owned_ui(before, after, manifest, RUN, APK, old, new)

    def test_other_protected_documents_and_original_configuration_remain_strict(self):
        with tempfile.TemporaryDirectory() as directory:
            before, after, manifest, old, new = self.fixture(directory)
            changed = copy.deepcopy(after)
            changed["private_documents"]["rule_documents"]["sentinel_sha256"] = "changed"
            with self.assertRaises((OwnedUiRetentionError, RetentionError)):
                verify_owned_ui(before, changed, manifest, RUN, APK, old, new)

    def test_coherent_foreign_intent_missing_journal_and_latest_stop_cannot_replace_original_proof(self):
        for kind in ("foreign-intent", "missing-core", "changed-ref", "latest-stop"):
            with self.subTest(kind=kind), tempfile.TemporaryDirectory() as directory:
                before, after, manifest, old, new = self.fixture(directory)
                root = Path(directory)
                if kind == "foreign-intent":
                    directory_path = root / "after/no_backup/preserved-ui" / RUN
                    raw = [(directory_path / entry["name"]).read_bytes() for entry in manifest["intentCaptureRecords"]]
                    create = PROTOCOL.decode("TargetOperationIntentDiskRecord", raw[0][40:])
                    intent = create["snapshot"]["intent"]
                    intent["enhancement_grant_confirm"]["command"]["profile_id"] = "foreign-profile"
                    delete = PROTOCOL.decode("TargetOperationIntentDiskRecord", raw[1][40:])
                    delete["deleted_intent_sha256"] = "sha256:" + hashlib.sha256(encode("TargetOperationIntent", intent)).hexdigest()
                    raw[:2] = [envelope(create), envelope(delete)]
                    for entry in manifest["intentCaptureRecords"]:
                        (directory_path / entry["name"]).unlink()
                    entries = []
                    for index, item in enumerate(raw):
                        sha = hashlib.sha256(item).hexdigest(); name = f"intent-capture-{index}-{sha}.pb"
                        (directory_path / name).write_bytes(item)
                        entries.append({"name": name, "sha256": sha, "bytes": len(item)})
                    manifest["intentCaptureRecords"] = entries
                elif kind == "latest-stop":
                    with sqlite3.connect(root / "after/no_backup/netpilot-platform-state-v1.db") as db:
                        payload = json.loads(db.execute("SELECT canonical_payload FROM host_commands WHERE logical_id='owned-stop'").fetchone()[0])
                        payload["expected_host_state_version"]["generation"] += 1
                        raw = go_json(payload, sort=True)
                        db.execute("UPDATE host_commands SET canonical_payload=?,payload_fingerprint=? WHERE logical_id='owned-stop'",
                                   (raw, "sha256:" + hashlib.sha256(raw).hexdigest()))
                else:
                    with sqlite3.connect(root / "after/no_backup/netpilot/netpilot-runtime-history.sqlite3") as db:
                        if kind == "missing-core":
                            db.execute("DELETE FROM core_mutation_journal WHERE logical_id='synthetic-grant-0'")
                        else:
                            db.execute("UPDATE core_mutation_journal SET created_unix_ms=created_unix_ms+1 WHERE logical_id='synthetic-grant-0'")
                after, new = self.archive(root, "after")
                with self.assertRaises((OwnedUiRetentionError, RetentionError, Rejected)):
                    verify_owned_ui(before, after, manifest, RUN, APK, old, new)
            changed = copy.deepcopy(after)
            changed["protected_configuration"]["last_profile_sha256"] = "changed"
            with self.assertRaises(OwnedUiRetentionError):
                verify_owned_ui(before, changed, manifest, RUN, APK, old, new)


if __name__ == "__main__":
    unittest.main()
